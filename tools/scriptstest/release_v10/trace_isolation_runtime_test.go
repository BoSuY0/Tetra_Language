package release_v10

import (
	"bytes"
	"context"
	"crypto/sha256"
	"debug/elf"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"testing"
	"time"
)

const traceIsolationRuntimeRoot = "tools/scriptstest/release_v10/testdata/trace_isolation_runtime"

func TestTraceIsolationRuntimeOwnedClosureAndMutationCorpus(t *testing.T) {
	repository := repoRoot(t)
	owned := []string{
		"scripts/release/v1_0/boot-trace-isolation-kernel.sh",
		"tools/cmd/verify-trace-isolation-runtime/main.go",
		"tools/cmd/verify-trace-isolation-runtime/authority.go",
		"tools/cmd/verify-trace-isolation-runtime/cpio.go",
		"tools/cmd/verify-trace-isolation-runtime/io.go",
		"tools/cmd/verify-trace-isolation-runtime/receipt.go",
		"tools/cmd/verify-trace-isolation-runtime/types.go",
		"tools/cmd/verify-trace-isolation-runtime/verify.go",
		traceIsolationRuntimeRoot + "/trace_isolation_guest.go",
		traceIsolationRuntimeRoot + "/trace_isolation_role.c",
		traceIsolationRuntimeRoot + "/mutations.json",
	}
	for _, relative := range owned {
		info, err := os.Lstat(filepath.Join(repository, filepath.FromSlash(relative)))
		if err != nil {
			t.Errorf("owned output %s: %v", relative, err)
			continue
		}
		if !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 || info.Size() == 0 {
			t.Errorf("owned output %s is not a nonempty regular file", relative)
		}
	}

	var corpus struct {
		Schema    string `json:"schema"`
		CaseCount int    `json:"case_count"`
		Cases     []struct {
			ID            string `json:"id"`
			Class         string `json:"class"`
			Target        string `json:"target"`
			ExpectedError string `json:"expected_error"`
		} `json:"cases"`
	}
	raw, err := os.ReadFile(
		filepath.Join(repository, filepath.FromSlash(traceIsolationRuntimeRoot+"/mutations.json")),
	)
	if err != nil {
		t.Fatal(err)
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&corpus); err != nil {
		t.Fatalf("decode closed mutation corpus: %v", err)
	}
	if corpus.Schema != "tetra.security.trace-isolation-runtime-mutations.v1" ||
		corpus.CaseCount != 68 ||
		len(corpus.Cases) != corpus.CaseCount {
		t.Fatalf("mutation corpus identity/count mismatch: %+v", corpus)
	}
	seen := make(map[string]bool, len(corpus.Cases))
	classes := make(map[string]bool)
	for ordinal, row := range corpus.Cases {
		if row.ID == "" || row.Class == "" || row.Target == "" || row.ExpectedError == "" ||
			seen[row.ID] {
			t.Fatalf("mutation row %d is incomplete or duplicate: %+v", ordinal, row)
		}
		seen[row.ID] = true
		classes[row.Class] = true
	}
	for _, class := range []string{"RECEIPT", "SAMPLING", "FRESHNESS", "QEMU", "IMAGE", "OUTCOME", "LIFECYCLE"} {
		if !classes[class] {
			t.Errorf("mutation class %s absent", class)
		}
	}
	for _, id := range []string{
		"sample-gap-minus-one", "sample-deadline-plus-one", "sample-retry", "reuse-boot", "reuse-process", "reuse-receipt",
		"qemu-kvm", "qemu-network", "qemu-profile", "qemu-fixture", "qemu-expired", "qemu-cross-attempt",
		"compiled-out-success", "compiled-out-skip", "compiled-out-synthetic-eperm", "compiled-out-bpf-success", "base-initramfs-nonprefix",
		"controller-substitution", "role-substitution", "rdinit-fallback", "parent-digest", "child-plan",
		"seccomp-lineage", "early-capability-release", "old-mm-read", "protected-memory-write",
	} {
		if !seen[id] {
			t.Errorf("mandatory mutation %s absent", id)
		}
	}
}

func TestTraceIsolationRuntimeBootScriptIsFailClosed(t *testing.T) {
	path := filepath.Join(repoRoot(t), "scripts/release/v1_0/boot-trace-isolation-kernel.sh")
	command := exec.Command("bash", "-n", path)
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("bash -n: %v\n%s", err, output)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	for _, required := range []string{
		"exec {qemu_fd}<", "--qemu-opened", "--unshare-net", "-accel tcg,thread=single",
		"-serial stdio", "-nic none", "rdinit=/runtime/init", "--publish-stage",
		"runtime-overlay.cpio", "runtime-initramfs.cpio", "0555", "-Wall -Wextra -Werror",
		"authority-at-start.json", "lease remained valid for the whole campaign", "--fresh-boots must be exactly 2",
	} {
		if !strings.Contains(text, required) {
			t.Errorf("boot producer lacks %q", required)
		}
	}
	for _, forbidden := range []string{"-enable-kvm", "-serial file:", "qemu-system-x86_64=$(command -v", "mv -- \"${publish_stage}\""} {
		if strings.Contains(text, forbidden) {
			t.Errorf("boot producer contains forbidden path %q", forbidden)
		}
	}
	qemuValidation := strings.Index(text, "--prepare-authority")
	qemuExecution := strings.Index(text, "qemu_version=$(\"${qemu_fd_path}\" --version")
	if qemuValidation < 0 || qemuExecution < 0 || qemuValidation >= qemuExecution {
		t.Fatal("opened QEMU executes before the complete capability/authority verifier")
	}
}

func TestTraceIsolationRuntimeGuestAndRolesAreReproducible(t *testing.T) {
	repository := repoRoot(t)
	goTool, err := exec.LookPath("go")
	if err != nil {
		t.Fatal(err)
	}
	gccTool, err := exec.LookPath("gcc")
	if err != nil {
		t.Fatal(err)
	}
	roots := []string{t.TempDir(), t.TempDir()}
	guestOutputs := make([][]byte, 0, 2)
	roleOutputs := make([][][]byte, 2)
	for pass, root := range roots {
		guest := filepath.Join(root, "runtime-init")
		command := exec.Command(
			goTool,
			"build",
			"-buildvcs=false",
			"-trimpath",
			"-ldflags=-buildid=",
			"-o",
			guest,
			filepath.Join(
				repository,
				filepath.FromSlash(traceIsolationRuntimeRoot+"/trace_isolation_guest.go"),
			),
		)
		command.Dir = repository
		command.Env = append(
			os.Environ(),
			"CGO_ENABLED=0",
			"GOOS=linux",
			"GOARCH=amd64",
			"GOCACHE="+filepath.Join(root, "go-cache"),
		)
		if output, err := command.CombinedOutput(); err != nil {
			t.Fatalf("build guest pass %d: %v\n%s", pass+1, err, output)
		}
		guestRaw, err := os.ReadFile(guest)
		if err != nil {
			t.Fatal(err)
		}
		guestOutputs = append(guestOutputs, guestRaw)
		assertTraceRuntimeStaticELF(t, guest, false, 0)

		for role := 1; role <= 6; role++ {
			outputPath := filepath.Join(root, "role-"+string(rune('0'+role)))
			arguments := []string{
				"-Wall", "-Wextra", "-Werror", "-nostdlib", "-static-pie", "-fPIE", "-fno-ident", "-fno-stack-protector",
				"-frandom-seed=tetra-trace-role-" + string(rune('0'+role)),
				"-Wl,--build-id=none,-z,noexecstack,-e,_start", "-DTETRA_TRACE_ROLE=" + string(rune('0'+role)),
				filepath.Join(
					repository,
					filepath.FromSlash(traceIsolationRuntimeRoot+"/trace_isolation_role.c"),
				), "-o", outputPath,
			}
			command := exec.Command(gccTool, arguments...)
			command.Dir = repository
			command.Env = append(os.Environ(), "LC_ALL=C", "SOURCE_DATE_EPOCH=0")
			if output, err := command.CombinedOutput(); err != nil {
				t.Fatalf("build role %d pass %d: %v\n%s", role, pass+1, err, output)
			}
			roleRaw, err := os.ReadFile(outputPath)
			if err != nil {
				t.Fatal(err)
			}
			roleOutputs[pass] = append(roleOutputs[pass], roleRaw)
			assertTraceRuntimeStaticELF(t, outputPath, true, role)
		}
		if pass == 0 {
			testTraceRuntimeRoleProtocol(t, filepath.Join(root, "role-1"))
		}
	}
	if !bytes.Equal(guestOutputs[0], guestOutputs[1]) {
		t.Fatal("guest controller differs across disjoint builds")
	}
	for role := 0; role < 6; role++ {
		if !bytes.Equal(roleOutputs[0][role], roleOutputs[1][role]) {
			t.Fatalf("role %d differs across disjoint builds", role+1)
		}
	}
	unique := make(map[string]bool, 6)
	for _, raw := range roleOutputs[0] {
		unique[string(raw)] = true
	}
	if len(unique) != 6 {
		t.Fatalf("role image set has %d unique binaries, want 6", len(unique))
	}
}

func testTraceRuntimeRoleProtocol(t *testing.T, executable string) {
	t.Helper()
	fds, err := syscall.Socketpair(syscall.AF_UNIX, syscall.SOCK_STREAM, 0)
	if err != nil {
		t.Fatal(err)
	}
	parent := os.NewFile(uintptr(fds[0]), "role-protocol-parent")
	child := os.NewFile(uintptr(fds[1]), "role-protocol-child")
	defer parent.Close()
	attempt := sha256.Sum256([]byte("trace-runtime-role-protocol"))
	contextWithTimeout, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	command := exec.CommandContext(
		contextWithTimeout,
		executable,
		hex.EncodeToString(attempt[:]),
		"admit",
	)
	command.ExtraFiles = []*os.File{child}
	var diagnostics bytes.Buffer
	command.Stdout = &diagnostics
	command.Stderr = &diagnostics
	if err := command.Start(); err != nil {
		child.Close()
		t.Fatal(err)
	}
	child.Close()
	hello := make([]byte, 64)
	observation := make([]byte, 32)
	if _, err := io.ReadFull(parent, hello); err != nil {
		t.Fatalf("read role hello: %v: %s", err, diagnostics.Bytes())
	}
	if _, err := io.ReadFull(parent, observation); err != nil {
		t.Fatalf("read role observation: %v: %s", err, diagnostics.Bytes())
	}
	if string(hello[:16]) != "TETRATRACEHELLO1" || binary.LittleEndian.Uint32(hello[24:28]) != 1 ||
		!bytes.Equal(hello[32:], attempt[:]) || string(observation[:8]) != "TROLEOBS" {
		t.Fatal("role hello or self-observation protocol differs")
	}
	admission := make([]byte, 312)
	copy(admission, "TADMITV1")
	binary.LittleEndian.PutUint64(admission[296:304], 41)
	binary.LittleEndian.PutUint64(admission[304:312], 1)
	if _, err := parent.Write(admission); err != nil {
		t.Fatal(err)
	}
	receipt := make([]byte, 512)
	if _, err := io.ReadFull(parent, receipt); err != nil {
		t.Fatalf("read role receipt: %v", err)
	}
	if string(receipt[:15]) != "TETRATRACEISOV1" || receipt[15] != 0 ||
		binary.LittleEndian.Uint32(
			receipt[16:20],
		) != 512 || !bytes.Equal(receipt[32:64], attempt[:]) {
		t.Fatal("role receipt fixed fields differ")
	}
	declaredSelfHash := append([]byte(nil), receipt[352:384]...)
	clear(receipt[352:384])
	digest := sha256.New()
	digest.Write([]byte("tetra.trace-isolation.receipt.v1\x00"))
	digest.Write(receipt)
	if !bytes.Equal(declaredSelfHash, digest.Sum(nil)) {
		t.Fatal("role receipt self hash differs")
	}
	capabilityRead, capabilityWrite, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := capabilityWrite.Write(attempt[:]); err != nil {
		t.Fatal(err)
	}
	if err := capabilityWrite.Close(); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Sendmsg(int(parent.Fd()), []byte{'C'}, syscall.UnixRights(int(capabilityRead.Fd())), nil, 0); err != nil {
		capabilityRead.Close()
		t.Fatalf("transfer post-receipt capability: %v", err)
	}
	capabilityRead.Close()
	var acknowledgement [1]byte
	if _, err := io.ReadFull(parent, acknowledgement[:]); err != nil || acknowledgement[0] != 'A' {
		t.Fatalf("role capability acknowledgement: %v %q", err, acknowledgement)
	}
	if err := command.Wait(); err != nil {
		t.Fatalf("role protocol exit: %v: %s", err, diagnostics.Bytes())
	}
}

func TestTraceIsolationRuntimeGuestExercisesRealKernelBoundaries(t *testing.T) {
	repository := repoRoot(t)
	guestRaw, err := os.ReadFile(
		filepath.Join(
			repository,
			filepath.FromSlash(traceIsolationRuntimeRoot+"/trace_isolation_guest.go"),
		),
	)
	if err != nil {
		t.Fatal(err)
	}
	roleRaw, err := os.ReadFile(
		filepath.Join(
			repository,
			filepath.FromSlash(traceIsolationRuntimeRoot+"/trace_isolation_role.c"),
		),
	)
	if err != nil {
		t.Fatal(err)
	}
	guest := string(guestRaw)
	role := string(roleRaw)
	for _, required := range []string{
		"syscall.SYS_PTRACE", "process-vm-read", "process-vm-write", "process-madvise", "proc-mem-read",
		"pidfd-getfd", "kcmp", "perf-event-open", "bpf-syscall", "outgoing-ptrace-traceme", "outgoing-dumpable-increase",
		"clockMonotonic", "syscall.Sendmsg", "syscall.UnixRights", "NOT_OBSERVABLE_AFTER_FORCED_SIGKILL",
		"/proc/sys/kernel/random/boot_id", "/proc/filesystems", "tracefs", "TraceExecGeneration", "Seccomp_filters",
	} {
		if !strings.Contains(guest, required) {
			t.Errorf("guest controller lacks real boundary %q", required)
		}
	}
	for _, required := range []string{
		"CLONE_UNTRACED", "SYS_recvmsg", "SCM_RIGHTS", "TADMITV1", "TETRATRACEHELLO1",
		"/proc/self/mem", "oldmm", "SYS_ptrace", "PR_SET_DUMPABLE",
	} {
		if !strings.Contains(role, required) {
			t.Errorf("role fixture lacks real boundary %q", required)
		}
	}
	if strings.Contains(role, "mode,\"fatal-ptrace\")){ long result") ||
		strings.Contains(role, "mode,\"fatal-dumpable\")){ long result") {
		t.Fatal(
			"self-fatal runtime fixture fabricates an observable EPERM return after forced SIGKILL",
		)
	}
}

func assertTraceRuntimeStaticELF(t *testing.T, path string, protected bool, role int) {
	t.Helper()
	file, err := elf.Open(path)
	if err != nil {
		t.Fatalf("open ELF %s: %v", path, err)
	}
	defer file.Close()
	if file.Machine != elf.EM_X86_64 {
		t.Errorf("%s machine %s", path, file.Machine)
	}
	for _, program := range file.Progs {
		if program.Type == elf.PT_INTERP {
			t.Errorf("%s has a dynamic interpreter", path)
		}
	}
	if !protected {
		return
	}
	if file.Type != elf.ET_DYN {
		t.Errorf("protected role %d type %s, want static PIE ET_DYN", role, file.Type)
	}
	section := file.Section(".note.tetra.trace")
	if section == nil {
		t.Fatalf("protected role %d lacks trace note", role)
	}
	raw, err := section.Data()
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) != 84 || binary.LittleEndian.Uint32(raw[0:4]) != 6 || binary.LittleEndian.Uint32(raw[4:8]) != 64 ||
		binary.LittleEndian.Uint32(raw[8:12]) != 0x54545201 ||
		binary.LittleEndian.Uint32(raw[68:72]) != uint32(role) ||
		binary.LittleEndian.Uint32(raw[72:76]) != 1 ||
		!bytes.Equal(raw[76:], make([]byte, 8)) {
		t.Fatalf("protected role %d has invalid exact trace note", role)
	}
}

func TestTraceIsolationRuntimeMutationIDsAreCanonical(t *testing.T) {
	raw, err := os.ReadFile(
		filepath.Join(repoRoot(t), filepath.FromSlash(traceIsolationRuntimeRoot+"/mutations.json")),
	)
	if err != nil {
		t.Fatal(err)
	}
	var value struct {
		Cases []struct {
			ID string `json:"id"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(raw, &value); err != nil {
		t.Fatal(err)
	}
	ids := make([]string, 0, len(value.Cases))
	for _, row := range value.Cases {
		ids = append(ids, row.ID)
	}
	sorted := append([]string(nil), ids...)
	sort.Strings(sorted)
	if len(sorted) != 68 || sorted[0] == "" {
		t.Fatalf("canonical mutation identity set has %d rows", len(sorted))
	}
}
