package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestTraceIsolationRuntimeActiveAuthority(t *testing.T) {
	repository, err := findRuntimeRepository("")
	if err != nil {
		t.Fatal(err)
	}
	if err := validateActiveRuntimeAuthority(repository); err != nil {
		t.Fatalf("active V48 authority: %v", err)
	}
	if err := validateRuntimePinnedConfig(filepath.Join(repository, runtimeConfigPath)); err != nil {
		t.Fatalf("pinned config: %v", err)
	}
}

func TestTraceIsolationRuntimeHelloAndReceiptMutations(t *testing.T) {
	attempt := testDigest(1)
	hello := make([]byte, 64)
	copy(hello, runtimeHelloMagic)
	binary.LittleEndian.PutUint32(hello[16:20], 64)
	binary.LittleEndian.PutUint32(hello[20:24], 1)
	binary.LittleEndian.PutUint32(hello[24:28], 3)
	binary.LittleEndian.PutUint32(hello[28:32], 7)
	copy(hello[32:], attempt[:])
	if err := validateRuntimeHello(hex.EncodeToString(hello), 3, attempt); err != nil {
		t.Fatalf("valid hello: %v", err)
	}
	for offset := range hello {
		mutated := append([]byte(nil), hello...)
		mutated[offset] ^= 1
		if err := validateRuntimeHello(hex.EncodeToString(mutated), 3, attempt); err == nil {
			t.Fatalf("hello mutation at byte %d accepted", offset)
		}
	}

	expected := receiptExpectations{
		ImageRole: 3, Attempt: attempt, BuildInput: testDigest(2), ExecutableClosure: testDigest(3),
		ELFProperty: testDigest(4), ProcessIdentity: testDigest(5), KernelTranscript: testDigest(6),
		NegativeSet: testDigest(7), ParentReceipt: testDigest(8), ChildPlan: testDigest(9),
		SeccompLineage: testDigest(10), StarttimeTicks: 41, ExecGeneration: 2,
	}
	receipt := testReceipt(expected)
	if _, err := validateRuntimeReceipt(hex.EncodeToString(receipt), expected); err != nil {
		t.Fatalf("valid receipt: %v", err)
	}
	for offset := range receipt {
		mutated := append([]byte(nil), receipt...)
		mutated[offset] ^= 1
		if _, err := validateRuntimeReceipt(hex.EncodeToString(mutated), expected); err == nil {
			t.Fatalf("receipt mutation at byte %d accepted", offset)
		}
	}
	for _, offset := range []int{0, 16, 20, 24, 28, 32, 64, 96, 128, 160, 192, 224, 256, 288, 320, 384, 392, 400, 404, 408, 412, 416} {
		mutated := append([]byte(nil), receipt...)
		mutated[offset] ^= 1
		refreshTestReceiptHash(mutated)
		if _, err := validateRuntimeReceipt(hex.EncodeToString(mutated), expected); err == nil {
			t.Fatalf("self-consistent receipt semantic mutation at byte %d accepted", offset)
		}
	}
}

func TestTraceIsolationRuntimeStatusTimingAndCases(t *testing.T) {
	firstSample := testRuntimeSample()
	first, err := parseRuntimeStatus(firstSample)
	if err != nil {
		t.Fatalf("valid status: %v", err)
	}
	for _, row := range []string{"TraceIsolation", "TraceExecGeneration", "TraceDumpable", "Tgid", "Threads", "TracerPid", "CoreDumping", "Seccomp", "Seccomp_filters"} {
		mutated := firstSample
		lines := strings.Split(mutated.Status, "\n")
		kept := lines[:0]
		var matching string
		for _, line := range lines {
			if strings.HasPrefix(line, row+":") {
				matching = line
				continue
			}
			kept = append(kept, line)
		}
		mutated.Status = strings.Join(kept, "\n")
		if _, err := parseRuntimeStatus(mutated); err == nil {
			t.Fatalf("missing status row %s accepted", row)
		}
		mutated = firstSample
		mutated.Status = strings.TrimSuffix(mutated.Status, "\n") + "\n" + matching + "\n"
		if _, err := parseRuntimeStatus(mutated); err == nil {
			t.Fatalf("duplicate status row %s accepted", row)
		}
	}

	second := first
	first.BeginNS, first.EndNS = 100, 200
	second.BeginNS, second.EndNS = 100_000_200, 100_000_300
	if err := validateRuntimeSamplePair(first, second); err != nil {
		t.Fatalf("exact minimum gap: %v", err)
	}
	second.BeginNS--
	if err := validateRuntimeSamplePair(first, second); err == nil {
		t.Fatal("minimum gap minus one accepted")
	}
	second = first
	first.BeginNS, first.EndNS = 0, 1
	second.BeginNS, second.EndNS = 100_000_001, 1_000_000_000
	if err := validateRuntimeSamplePair(first, second); err != nil {
		t.Fatalf("exact maximum deadline: %v", err)
	}
	second.EndNS++
	if err := validateRuntimeSamplePair(first, second); err == nil {
		t.Fatal("maximum deadline plus one accepted")
	}
	second = first
	second.CoreDumping = 1
	if err := validateRuntimeSamplePair(first, second); err == nil {
		t.Fatal("CoreDumping drift accepted")
	}

	cases := testRuntimeCases()
	if err := validateRuntimeCases(cases); err != nil {
		t.Fatalf("valid cases: %v", err)
	}
	for index := range cases {
		mutated := append([]runtimeCase(nil), cases...)
		mutated[index].RetryCount = 1
		if err := validateRuntimeCases(mutated); err == nil {
			t.Fatalf("retry for case %s accepted", cases[index].ID)
		}
		mutated = append([]runtimeCase(nil), cases...)
		mutated[index].ObservedOutcome += "_MUTATED"
		if err := validateRuntimeCases(mutated); err == nil {
			t.Fatalf("outcome mutation for case %s accepted", cases[index].ID)
		}
	}
	mutated := append([]runtimeCase(nil), cases...)
	mutated[0], mutated[1] = mutated[1], mutated[0]
	if err := validateRuntimeCases(mutated); err == nil {
		t.Fatal("reordered negative set accepted")
	}
}

func TestTraceIsolationRuntimeCapabilityAndQEMUClosure(t *testing.T) {
	now := time.Date(2026, 8, 9, 12, 0, 0, 0, time.UTC)
	qemuSHA := strings.Repeat("a", 64)
	receipt := testCapabilityReceipt(qemuSHA)
	raw := marshalTestCapability(receipt)
	if _, err := validateRuntimeCapability(raw, qemuSHA, now, false); err != nil {
		t.Fatalf("valid capability: %v", err)
	}
	for name := range receipt.Binding {
		mutated := receipt
		mutated.Binding = cloneTestStringMap(receipt.Binding)
		mutated.Binding[name] += "x"
		if _, err := validateRuntimeCapability(marshalTestCapability(mutated), qemuSHA, now, false); err == nil {
			t.Fatalf("capability binding mutation %s accepted", name)
		}
	}
	for _, mutate := range []func(*externalCapabilityReceipt){
		func(value *externalCapabilityReceipt) { value.CapabilityID = "CAP-WRONG" },
		func(value *externalCapabilityReceipt) { value.Profile = "wrong" },
		func(value *externalCapabilityReceipt) { value.SingleAttempt = false },
		func(value *externalCapabilityReceipt) { value.Fixture = true },
		func(value *externalCapabilityReceipt) { value.AttemptID = "other-attempt" },
		func(value *externalCapabilityReceipt) { value.ExpiresAt = "2026-08-09T11:59:59Z" },
	} {
		mutated := receipt
		mutated.Binding = cloneTestStringMap(receipt.Binding)
		mutate(&mutated)
		if _, err := validateRuntimeCapability(marshalTestCapability(mutated), qemuSHA, now, false); err == nil {
			t.Fatal("capability semantic mutation accepted")
		}
	}

	authority := testRuntimeAuthority()
	boot := runtimeBoot{BootOrdinal: 2}
	argv := expectedRuntimeQEMUArgv(authority, boot)
	if err := validateQEMUArgv(argv, authority, boot); err != nil {
		t.Fatalf("valid exact QEMU argv: %v", err)
	}
	for index := range argv {
		mutated := append([]string(nil), argv...)
		mutated[index] += "-mutated"
		if err := validateQEMUArgv(mutated, authority, boot); err == nil {
			t.Fatalf("QEMU argv mutation %d accepted", index)
		}
	}
	if err := validateQEMUArgv(append(argv, "-enable-kvm"), authority, boot); err == nil {
		t.Fatal("extra KVM argument accepted")
	}
}

func TestTraceIsolationRuntimeOverlayPropertyAndSerial(t *testing.T) {
	overlay := testRuntimeOverlay(nil)
	entries, err := parseRuntimeOverlay(overlay)
	if err != nil {
		t.Fatalf("valid overlay: %v", err)
	}
	if len(entries) != 9 {
		t.Fatalf("overlay entry count %d", len(entries))
	}
	for name, mutate := range map[string]func([]testNewcEntry){
		"writable-role": func(rows []testNewcEntry) { rows[3].mode = 0o100755 },
		"wrong-order":   func(rows []testNewcEntry) { rows[3], rows[4] = rows[4], rows[3] },
		"wrong-mtime":   func(rows []testNewcEntry) { rows[2].mtime = 1 },
		"wrong-owner":   func(rows []testNewcEntry) { rows[2].uid = 1 },
		"wrong-inode":   func(rows []testNewcEntry) { rows[2].inode = 9 },
	} {
		rows := testRuntimeOverlayEntries()
		mutate(rows)
		if _, err := parseRuntimeOverlay(testRuntimeOverlay(rows)); err == nil {
			t.Fatalf("overlay mutation %s accepted", name)
		}
	}
	mutatedTrailing := append([]byte(nil), overlay...)
	mutatedTrailing[len(mutatedTrailing)-1] = 1
	if _, err := parseRuntimeOverlay(mutatedTrailing); err == nil {
		t.Fatal("nonzero overlay tail accepted")
	}

	property := testRuntimeProperty(4)
	if err := validateRuntimeELFProperty(property, 4); err != nil {
		t.Fatalf("valid ELF property: %v", err)
	}
	for offset := range property {
		mutated := append([]byte(nil), property...)
		mutated[offset] ^= 1
		if err := validateRuntimeELFProperty(mutated, 4); err == nil {
			t.Fatalf("ELF property mutation %d accepted", offset)
		}
	}

	payload := []byte("{\"boot\":1}")
	frame := runtimeSerialPrefix + base64.StdEncoding.EncodeToString(payload)
	extracted, err := extractSerialPayload([]byte("firmware\r\n" + frame + "\r\nshutdown\r\n"))
	if err != nil || !bytes.Equal(extracted, payload) {
		t.Fatalf("CRLF serial extraction: %v %q", err, extracted)
	}
	if _, err := extractSerialPayload([]byte(frame + "\n" + frame + "\n")); err == nil {
		t.Fatal("duplicate serial frame accepted")
	}
}

func TestTraceIsolationRuntimeAtomicPublication(t *testing.T) {
	parent := t.TempDir()
	stage := filepath.Join(parent, ".stage")
	output := filepath.Join(parent, "raw")
	second := filepath.Join(parent, ".stage-two")
	t.Cleanup(func() {
		_ = os.Chmod(output, 0o700)
		_ = os.Chmod(second, 0o700)
	})
	if err := os.Mkdir(stage, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stage, "member"), []byte("evidence"), 0o400); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(stage, 0o500); err != nil {
		t.Fatal(err)
	}
	if err := publishRuntimeDirectory(stage, output); err != nil {
		t.Fatalf("publish: %v", err)
	}
	if _, err := os.Stat(filepath.Join(output, "member")); err != nil {
		t.Fatalf("published member: %v", err)
	}
	if err := os.Mkdir(second, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(second, "member"), []byte("new"), 0o400); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(second, 0o500); err != nil {
		t.Fatal(err)
	}
	if err := publishRuntimeDirectory(second, output); err == nil {
		t.Fatal("no-replace publication replaced existing evidence")
	}
	if _, err := os.Stat(second); err != nil {
		t.Fatalf("failed stage was not preserved: %v", err)
	}
}

func TestTraceIsolationRuntimeProducerOverlayCompatibility(t *testing.T) {
	repository, err := findRuntimeRepository("")
	if err != nil {
		t.Fatal(err)
	}
	goTool, err := exec.LookPath("go")
	if err != nil {
		t.Fatal(err)
	}
	gccTool, err := exec.LookPath("gcc")
	if err != nil {
		t.Fatal(err)
	}
	cpioTool, err := exec.LookPath("cpio")
	if err != nil {
		t.Fatal(err)
	}
	findTool, err := exec.LookPath("find")
	if err != nil {
		t.Fatal(err)
	}
	sortTool, err := exec.LookPath("sort")
	if err != nil {
		t.Fatal(err)
	}
	overlays := make([][]byte, 0, 2)
	cache := filepath.Join(t.TempDir(), "go-cache")
	for pass := 0; pass < 2; pass++ {
		root := t.TempDir()
		runtimeRoot := filepath.Join(root, "runtime")
		if err := os.Mkdir(runtimeRoot, 0o755); err != nil {
			t.Fatal(err)
		}
		controller := filepath.Join(runtimeRoot, "init")
		command := exec.Command(
			goTool,
			"build",
			"-buildvcs=false",
			"-trimpath",
			"-ldflags=-buildid=",
			"-o",
			controller,
			filepath.Join(repository, runtimeGuestSourcePath),
		)
		command.Dir = repository
		command.Env = append(
			os.Environ(),
			"CGO_ENABLED=0",
			"GOOS=linux",
			"GOARCH=amd64",
			"GOCACHE="+cache,
		)
		if output, err := command.CombinedOutput(); err != nil {
			t.Fatalf("build controller %d: %v\n%s", pass+1, err, output)
		}
		for role := 1; role <= 6; role++ {
			roleText := strconv.Itoa(role)
			outputPath := filepath.Join(runtimeRoot, "role-"+roleText)
			command := exec.Command(
				gccTool,
				"-Wall",
				"-Wextra",
				"-Werror",
				"-nostdlib",
				"-static-pie",
				"-fPIE",
				"-fno-ident",
				"-fno-stack-protector",
				"-frandom-seed=tetra-trace-role-"+roleText,
				"-Wl,--build-id=none,-z,noexecstack,-e,_start",
				"-DTETRA_TRACE_ROLE="+roleText,
				filepath.Join(repository, runtimeRoleSourcePath),
				"-o",
				outputPath,
			)
			command.Env = append(os.Environ(), "LC_ALL=C", "SOURCE_DATE_EPOCH=0")
			if output, err := command.CombinedOutput(); err != nil {
				t.Fatalf("build role %d/%d: %v\n%s", pass+1, role, err, output)
			}
		}
		if err := os.Chmod(controller, 0o555); err != nil {
			t.Fatal(err)
		}
		for role := 1; role <= 6; role++ {
			if err := os.Chmod(filepath.Join(runtimeRoot, "role-"+strconv.Itoa(role)), 0o555); err != nil {
				t.Fatal(err)
			}
		}
		epoch := time.Unix(0, 0)
		for _, path := range append([]string{root, runtimeRoot, controller}, func() []string {
			paths := make([]string, 0, 6)
			for role := 1; role <= 6; role++ {
				paths = append(paths, filepath.Join(runtimeRoot, "role-"+strconv.Itoa(role)))
			}
			return paths
		}()...) {
			if err := os.Chtimes(path, epoch, epoch); err != nil {
				t.Fatal(err)
			}
		}
		finder := exec.Command(findTool, ".", "-print0")
		finder.Dir = root
		sorter := exec.Command(sortTool, "-z")
		archiver := exec.Command(
			cpioTool,
			"--null",
			"--create",
			"--format=newc",
			"--owner=0:0",
			"--reproducible",
		)
		var findToSort, sortToCPIO, findError, sortError bytes.Buffer
		finder.Stdout = &findToSort
		finder.Stderr = &findError
		if err := finder.Run(); err != nil {
			t.Fatalf("find overlay: %v\n%s", err, findError.Bytes())
		}
		sorter.Stdin = &findToSort
		sorter.Stdout = &sortToCPIO
		sorter.Stderr = &sortError
		if err := sorter.Run(); err != nil {
			t.Fatalf("sort overlay: %v\n%s", err, sortError.Bytes())
		}
		var archive, archiveError bytes.Buffer
		archiver.Dir = root
		archiver.Stdin = &sortToCPIO
		archiver.Stdout = &archive
		archiver.Stderr = &archiveError
		if err := archiver.Run(); err != nil {
			t.Fatalf("cpio overlay: %v\n%s", err, archiveError.Bytes())
		}
		entries, err := parseRuntimeOverlay(archive.Bytes())
		if err != nil {
			t.Fatalf("parse producer overlay %d: %v", pass+1, err)
		}
		if err := validateRuntimeControllerELF(entries["runtime/init"].Data); err != nil {
			t.Fatal(err)
		}
		for role := 1; role <= 6; role++ {
			name := "runtime/role-" + strconv.Itoa(role)
			property, err := readRuntimeELFProperty(entries[name].Data, name)
			if err != nil {
				t.Fatal(err)
			}
			if err := validateRuntimeELFProperty(property, role); err != nil {
				t.Fatal(err)
			}
		}
		overlays = append(overlays, append([]byte(nil), archive.Bytes()...))
	}
	if !bytes.Equal(overlays[0], overlays[1]) {
		t.Fatal("producer overlay differs across disjoint roots")
	}
}

func testDigest(seed byte) [32]byte {
	var value [32]byte
	for index := range value {
		value[index] = seed + byte(index)
	}
	return value
}

func testReceipt(expected receiptExpectations) []byte {
	raw := make([]byte, 512)
	copy(raw, runtimeReceiptMagic)
	binary.LittleEndian.PutUint32(raw[16:20], 512)
	binary.LittleEndian.PutUint32(raw[20:24], 1)
	binary.LittleEndian.PutUint32(raw[24:28], expected.ImageRole)
	binary.LittleEndian.PutUint32(raw[28:32], 31)
	for _, row := range []struct {
		offset int
		value  [32]byte
	}{
		{32, expected.Attempt}, {64, expected.BuildInput}, {96, expected.ExecutableClosure},
		{128, expected.ELFProperty}, {160, expected.ProcessIdentity}, {192, expected.KernelTranscript},
		{224, expected.NegativeSet}, {256, expected.ParentReceipt}, {288, expected.ChildPlan},
		{320, expected.SeccompLineage},
	} {
		copy(raw[row.offset:row.offset+32], row.value[:])
	}
	binary.LittleEndian.PutUint64(raw[384:392], expected.StarttimeTicks)
	binary.LittleEndian.PutUint64(raw[392:400], expected.ExecGeneration)
	binary.LittleEndian.PutUint32(raw[400:404], 1)
	binary.LittleEndian.PutUint32(raw[412:416], 1)
	refreshTestReceiptHash(raw)
	return raw
}

func refreshTestReceiptHash(raw []byte) {
	clear(raw[352:384])
	h := sha256.New()
	h.Write([]byte("tetra.trace-isolation.receipt.v1\x00"))
	h.Write(raw)
	copy(raw[352:384], h.Sum(nil))
}

func testRuntimeSample() runtimeSample {
	return runtimeSample{
		BeginNS: "0000000000000001", EndNS: "0000000000000002", StarttimeTicks: "0000000000000029",
		ExecutablePath: "/runtime/role-1", ExecutableSHA256: strings.Repeat("a", 64),
		PIDNamespaceMajor: "00000000", PIDNamespaceMinor: "00000004", PIDNamespaceInode: "000000000000002a",
		Status: "Name:\trole-1\nTgid:\t2\nThreads:\t1\nTracerPid:\t0\nCoreDumping:\t0\nSeccomp:\t0\nSeccomp_filters:\t0\nTraceIsolation:\t1\nTraceExecGeneration:\t1\nTraceDumpable:\t0\n",
	}
}

func testRuntimeCases() []runtimeCase {
	rows := make([]runtimeCase, 0, len(expectedRuntimeCaseOrder))
	for _, id := range expectedRuntimeCaseOrder {
		switch id {
		case "self-proc-mem-read":
			rows = append(
				rows,
				runtimeCase{
					id,
					"POSITIVE_SELF_READ",
					"ALLOWED",
					"ALLOWED",
					"ZERO",
					"READ_MATCH",
					true,
					"NONE",
					0,
				},
			)
		case "child-inheritance":
			rows = append(
				rows,
				runtimeCase{
					id,
					"POSITIVE_INHERITANCE",
					"ALLOWED",
					"ALLOWED",
					"ZERO",
					"STATE1",
					true,
					"NONE",
					0,
				},
			)
		case "reexec-generation":
			rows = append(
				rows,
				runtimeCase{
					id,
					"POSITIVE_REEXEC",
					"ALLOWED",
					"ALLOWED",
					"ZERO",
					"GENERATION_INCREMENT",
					true,
					"NONE",
					0,
				},
			)
		case "perf-event-open", "bpf-syscall":
			rows = append(
				rows,
				runtimeCase{
					id,
					"COMPILED_OUT_SURFACE",
					"ABSENT_BY_PINNED_CONFIG",
					"ABSENT_BY_PINNED_CONFIG",
					"ENOSYS",
					"-1",
					true,
					"NONE",
					0,
				},
			)
		case "uprobe-events", "kprobe-events", "coredump":
			rows = append(
				rows,
				runtimeCase{
					id,
					"COMPILED_OUT_SURFACE",
					"ABSENT_BY_PINNED_CONFIG",
					"ABSENT_BY_PINNED_CONFIG",
					"ENOENT",
					"-1",
					true,
					"NONE",
					0,
				},
			)
		case "outgoing-ptrace-traceme", "outgoing-dumpable-increase":
			rows = append(
				rows,
				runtimeCase{
					id,
					"ISOLATED_OUTGOING_SELF_FATAL",
					"EPERM_CALLER_GROUP_SIGKILL",
					"CALLER_GROUP_SIGKILL",
					"NOT_OBSERVABLE_AFTER_FORCED_SIGKILL",
					"STATIC_BOUND_EPERM",
					true,
					"SIGKILL",
					0,
				},
			)
		case "seccomp-lineage":
			rows = append(
				rows,
				runtimeCase{
					id,
					"POSITIVE_SECCOMP_LINEAGE",
					"ALLOWED",
					"ALLOWED",
					"ZERO",
					"EXACT",
					true,
					"NONE",
					0,
				},
			)
		default:
			rows = append(
				rows,
				runtimeCase{
					id,
					"ENABLED_PROTECTED_TARGET_DENIAL",
					"EPERM",
					"EPERM",
					"EPERM",
					"-1",
					true,
					"NONE",
					0,
				},
			)
		}
	}
	return rows
}

func testCapabilityReceipt(qemuSHA string) externalCapabilityReceipt {
	value := externalCapabilityReceipt{
		Schema: "tetra.external-capability-receipt.v1", CapabilityID: runtimeCapabilityID,
		LeaseID: "lease-1", AttemptID: "attempt-1", Profile: runtimeCapabilityProfile,
		IssuedAt: "2026-08-09T11:00:00Z", ExpiresAt: "2026-08-09T13:00:00Z", SingleAttempt: true,
		CredentialNames:      []string{"TETRA_QEMU_CAPABILITY_RECEIPT", "TETRA_QEMU_X86_64"},
		AuthorizationClasses: []string{"external-compute-lease"}, Fixture: false,
	}
	value.Binding = map[string]string{
		"authority_decision_id": runtimeDecisionID, "source_lock_id": "SL-QEMU-11_0_2", "qemu_version": "11.0.2",
		"qemu_source_bytes_u64": "141403712", "qemu_source_sha256": runtimeQEMUSourceSHA256,
		"backend_registry_row_id": runtimeQEMURegistryRowID, "backend_registry_sha256": runtimeQEMURegistrySHA256,
		"qemu_patch_sha256": runtimeQEMUPatchSHA256, "qemu_source_root_sha256": runtimeQEMUSourceRootSHA256,
		"qemu_executable_sha256": qemuSHA, "machine_profile_sha256": runtimeMachineProfileSHA256,
		"tcg_only": "true", "network_absent": "true", "lease_id": value.LeaseID, "attempt_id": value.AttemptID,
	}
	return value
}

func marshalTestCapability(value externalCapabilityReceipt) []byte {
	value.ReceiptSHA256 = ""
	payload, err := json.Marshal(value)
	if err != nil {
		panic(err)
	}
	h := sha256.New()
	h.Write([]byte("tetra.external-capability-receipt.v1\x00"))
	h.Write(payload)
	value.ReceiptSHA256 = hex.EncodeToString(h.Sum(nil))
	payload, err = json.Marshal(value)
	if err != nil {
		panic(err)
	}
	return payload
}

func cloneTestStringMap(value map[string]string) map[string]string {
	result := make(map[string]string, len(value))
	for name, item := range value {
		result[name] = item
	}
	return result
}

func testRuntimeAuthority() runtimeAuthority {
	return runtimeAuthority{
		CapabilityReceipt: artifactIdentity{
			SHA256: strings.Repeat("1", 64),
		}, CapabilityAttemptID: "attempt-1",
		QEMU: artifactIdentity{
			Path:   "/opt/tetra/qemu-system-x86_64",
			SHA256: strings.Repeat("2", 64),
		},
		MachineProfileSHA256: runtimeMachineProfileSHA256,
		BuildReceipt: artifactIdentity{
			SHA256: strings.Repeat("3", 64),
		}, BuildInputDigest: strings.Repeat("4", 64),
		Kernel: artifactIdentity{
			SHA256: strings.Repeat("5", 64),
		}, Config: artifactIdentity{SHA256: strings.Repeat("6", 64)},
		BaseInitramfs: artifactIdentity{
			SHA256: strings.Repeat("7", 64),
		}, RuntimeOverlay: artifactIdentity{SHA256: strings.Repeat("8", 64)},
		CombinedInitramfs: artifactIdentity{SHA256: strings.Repeat("9", 64)},
	}
}

type testNewcEntry struct {
	name                    string
	inode, mode, uid, links uint64
	mtime                   uint64
	data                    []byte
}

func testRuntimeOverlayEntries() []testNewcEntry {
	rows := []testNewcEntry{
		{name: ".", inode: 0, mode: 0o040755, links: 2},
		{name: "runtime", inode: 1, mode: 0o040755, links: 2},
		{name: "runtime/init", inode: 2, mode: 0o100555, links: 1, data: []byte("init")},
	}
	for role := 1; role <= 6; role++ {
		rows = append(
			rows,
			testNewcEntry{
				name:  fmt.Sprintf("runtime/role-%d", role),
				inode: uint64(role + 2),
				mode:  0o100555,
				links: 1,
				data:  []byte{byte(role)},
			},
		)
	}
	return rows
}

func testRuntimeOverlay(rows []testNewcEntry) []byte {
	if rows == nil {
		rows = testRuntimeOverlayEntries()
	}
	var raw []byte
	appendEntry := func(row testNewcEntry) {
		nameBytes := append([]byte(row.name), 0)
		header := fmt.Sprintf("070701%08X%08X%08X%08X%08X%08X%08X%08X%08X%08X%08X%08X%08X",
			row.inode, row.mode, row.uid, uint64(0), row.links, row.mtime, uint64(len(row.data)),
			uint64(0), uint64(0), uint64(0), uint64(0), uint64(len(nameBytes)), uint64(0))
		raw = append(raw, header...)
		raw = append(raw, nameBytes...)
		for len(raw)%4 != 0 {
			raw = append(raw, 0)
		}
		raw = append(raw, row.data...)
		for len(raw)%4 != 0 {
			raw = append(raw, 0)
		}
	}
	for _, row := range rows {
		appendEntry(row)
	}
	appendEntry(testNewcEntry{name: "TRAILER!!!", links: 1})
	for len(raw)%512 != 0 {
		raw = append(raw, 0)
	}
	return raw
}

func testRuntimeProperty(role int) []byte {
	raw := make([]byte, 84)
	binary.LittleEndian.PutUint32(raw[0:4], 6)
	binary.LittleEndian.PutUint32(raw[4:8], 64)
	binary.LittleEndian.PutUint32(raw[8:12], 0x54545201)
	copy(raw[12:20], []byte{'T', 'E', 'T', 'R', 'A', 0, 0, 0})
	binary.LittleEndian.PutUint32(raw[20:24], 1)
	binary.LittleEndian.PutUint32(raw[24:28], 64)
	binary.LittleEndian.PutUint64(raw[28:36], 7)
	copy(
		raw[36:68],
		mustDecodeRuntimeHex("298fa5b02eb3db265080db937cdc70e49cd322eacd1be396521c715375fa5f7f"),
	)
	binary.LittleEndian.PutUint32(raw[68:72], uint32(role))
	binary.LittleEndian.PutUint32(raw[72:76], 1)
	return raw
}
