//go:build linux && amd64

package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"

	"tetra_language/compiler/internal/entryledger"
)

func TestTraceFixture(t *testing.T) {
	markCompilerStart()
	mode := os.Getenv("TETRA_ORACLE_ENV_CONTROL")
	path := os.Getenv("TETRA_PARALLEL_ENTRY_INPUT")
	switch mode {
	case "file", "missing", "runtime-after", "ledger":
		fd, _ := syscall.Open(path, syscall.O_RDONLY, 0)
		if fd >= 0 {
			_ = syscall.Close(fd)
		}
	case "metadata":
		var stat syscall.Stat_t
		_ = syscall.Stat(path, &stat)
	case "directory":
		fd, _ := syscall.Open(path, syscall.O_RDONLY|syscall.O_DIRECTORY, 0)
		if fd >= 0 {
			_ = syscall.Close(fd)
		}
	case "child":
		_, _, _ = syscall.RawSyscall(syscall.SYS_FORK, 0, 0, 0)
	case "stdin":
		var input [1]byte
		_, _ = syscall.Read(0, input[:])
	case "mmap-stdin":
		_, _, _ = syscall.RawSyscall6(syscall.SYS_MMAP, 0, 4096,
			syscall.PROT_READ, syscall.MAP_PRIVATE, 0, 0)
	}
}

func TestTraceDriver(t *testing.T) {
	mode := os.Getenv("TETRA_ORACLE_ENV_CONTROL")
	if !strings.HasPrefix(mode, "driver-") {
		return
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestTraceFixture$")
	cmd.Env = []string{"PATH=/usr/bin",
		"TETRA_ORACLE_ENV_CONTROL=" + strings.TrimPrefix(mode, "driver-"),
		"TETRA_PARALLEL_ENTRY_INPUT=" + os.Getenv("TETRA_PARALLEL_ENTRY_INPUT")}
	cmd.Stdin = os.Stdin
	digest, err := entryledger.CompilerDigest()
	if err != nil {
		fmt.Println(err)
		return
	}
	policy := newTracePolicy(entryledger.Entry{Build: &entryledger.BuildInput{
		GoRuntimeVersion: runtime.Version(), Files: []entryledger.InputFile{{
			Class: "compiler", Path: "/proc/self/exe", Digest: digest,
		}},
	}})
	if mode == "driver-ledger" {
		policy.ledger = os.Getenv("TETRA_PARALLEL_ENTRY_INPUT")
	}
	if err := policy.checkRuntimeNamespace(); err != nil {
		fmt.Println(err)
		return
	}
	binary, err := os.Executable()
	if err != nil {
		fmt.Println(err)
		return
	}
	if err := policy.attestRuntimeSyscalls(binary); err != nil {
		fmt.Println(err)
		return
	}
	if err := traceCommand(cmd, policy); err != nil {
		fmt.Println(err)
		return
	}
	fmt.Printf("trace complete: thp=%t cgroup=%t mountinfo=%t\n",
		policy.runtimeReads["/sys/kernel/mm/transparent_hugepage/hpage_pmd_size"],
		policy.runtimeReads["/proc/self/cgroup"], policy.runtimeReads["/proc/self/mountinfo"])
}

func TestSyscallTracerRuntimeRequiresNamespace(t *testing.T) {
	policy := &tracePolicy{procRoot: "/proc"}
	if err := policy.checkRuntimeNamespace(); err == nil {
		t.Fatal("startup policy accepted an unverified namespace")
	}
}

func TestSyscallTracerStartupDependsOnRuntimeNotOldCompiler(t *testing.T) {
	for _, test := range []struct {
		version string
		want    bool
	}{{runtime.Version(), runtime.Version() == "go1.26.5-X:nodwarf5"}, {"go-next", false}} {
		policy := newTracePolicy(entryledger.Entry{Build: &entryledger.BuildInput{
			GoRuntimeVersion: test.version,
		}})
		if policy.runtimeEnabled != test.want {
			t.Fatalf("runtime %s: got %t, want %t", test.version, policy.runtimeEnabled, test.want)
		}
	}
}

func TestSyscallTracerNewbornExitRequiresObservedGroupExit(t *testing.T) {
	stop := syscall.WaitStatus(uint32(syscall.SIGSTOP)<<8 | 0x7f)
	for _, test := range []struct {
		name    string
		status  syscall.WaitStatus
		stopped bool
		exiting bool
		code    int
		want    string
	}{
		{"initial stop", stop, false, false, -1, "stop"},
		{"duplicate stop", stop, true, false, -1, "refuse"},
		{"exit before shutdown", 0, false, false, -1, "refuse"},
		{"exit at shutdown", 0, false, true, 0, "exit"},
		{"stopped then exit at shutdown", 0, true, true, 0, "exit"},
		{"wrong exit code", 1 << 8, false, true, 0, "refuse"},
		{"signal is refused", syscall.WaitStatus(syscall.SIGKILL), false, true, 0, "refuse"},
	} {
		t.Run(test.name, func(t *testing.T) {
			got := unknownTraceStatus(test.status, test.stopped, test.exiting, test.code)
			if got != test.want {
				t.Fatalf("got %q, want %q", got, test.want)
			}
		})
	}
}

func TestSyscallTracerHermeticControls(t *testing.T) {
	bwrap, err := exec.LookPath("bwrap")
	if err != nil {
		t.Skip("bwrap is unavailable")
	}
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	image, target := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(target, "outside"), []byte("host-only"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		mode string
		path string
		want string
	}{
		{"none", "", "trace complete"},
		{"file", filepath.Join(target, "outside"), "unrecorded file access"},
		{"metadata", filepath.Join(target, "outside"), "unrecorded metadata access"},
		{"directory", target, "unrecorded directory listing"},
		{"missing", filepath.Join(target, "absent"), "unrecorded file access or missing lookup"},
		{"child", "", "child process execution is not recorded"},
		{"stdin", "", "unrecorded input descriptor"},
		{"mmap-stdin", "", "unrecorded input descriptor"},
		{"ledger", filepath.Join(target, "control-ledger"), "recorder control file"},
		{"runtime-after", "/sys/kernel/mm/transparent_hugepage/hpage_pmd_size",
			"unrecorded file access"},
	} {
		t.Run(test.mode, func(t *testing.T) {
			outputDir := t.TempDir()
			paths := replayPaths{root: t.TempDir(), imageRoot: image,
				build: &entryledger.BuildInput{ImageRoot: image, WorkDir: image,
					Output: filepath.Join(outputDir, "out")}}
			args, err := paths.hermeticArgs(binary)
			if err != nil {
				t.Fatal(err)
			}
			values := []string{"PATH=/usr/bin", "TETRA_ORACLE_ENV_CONTROL=driver-" + test.mode,
				"TETRA_PARALLEL_ENTRY_INPUT=" + test.path}
			raw, err := json.Marshal(values)
			if err != nil {
				t.Fatal(err)
			}
			env, err := replayEnvironment(entryledger.Entry{EnvDigest: entryledger.Digest(raw),
				Build: &entryledger.BuildInput{}}, entryledger.EnvironmentSnapshot{
				Schema: entryledger.EnvironmentSchema, Values: values,
			})
			if err != nil {
				t.Fatal(err)
			}
			args = append(args, "--", binary, "-test.run=^TestTraceDriver$")
			cmd := exec.Command(bwrap, args...)
			cmd.Env = env
			result, err := cmd.CombinedOutput()
			if err != nil || !strings.Contains(string(result), test.want) ||
				(test.path != "" && !strings.Contains(string(result), test.path)) {
				t.Fatalf("hermetic trace = %s, error = %v, want %q", result, err, test.want)
			}
			if test.mode == "none" {
				if !strings.Contains(string(result), "thp=true cgroup=true mountinfo=false") {
					t.Fatalf("unexpected runtime startup trace: %s", result)
				}
				t.Logf("%s", strings.TrimSpace(string(result)))
			}
		})
	}
}

func TestSyscallTracerRejectsUnclassifiedKernelCalls(t *testing.T) {
	policy := newTracePolicy(entryledger.Entry{Build: &entryledger.BuildInput{}})
	for _, test := range []struct {
		name   string
		number uint64
	}{
		{"ptrace", syscall.SYS_PTRACE},
		{"openat2", 437},
		{"io_uring", 425},
		{"open_by_handle", 304},
		{"mount", syscall.SYS_MOUNT},
		{"new_xattr_at", 464},
		{"unknown", 999999},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := policy.check(0, syscall.PtraceRegs{Orig_rax: test.number})
			if err == nil || !strings.Contains(err.Error(), "unsupported syscall") {
				t.Fatalf("syscall %d was not refused: %v", test.number, err)
			}
		})
	}
}

func TestSyscallTracerRejectsChangedPathAtExit(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing-input")
	cmd := exec.Command("/bin/cat", path)
	cmd.SysProcAttr = &syscall.SysProcAttr{Ptrace: true}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	pid := cmd.Process.Pid
	defer func() {
		_ = syscall.Kill(pid, syscall.SIGKILL)
		var status syscall.WaitStatus
		_, _ = syscall.Wait4(pid, &status, 0, nil)
		_ = cmd.Process.Release()
	}()
	var status syscall.WaitStatus
	if _, err := syscall.Wait4(pid, &status, 0, nil); err != nil || !status.Stopped() {
		t.Fatalf("initial trace stop: %v, %v", status, err)
	}
	if err := syscall.PtraceSetOptions(pid, syscall.PTRACE_O_TRACESYSGOOD); err != nil {
		t.Fatal(err)
	}
	for range 10000 {
		if err := syscall.PtraceSyscall(pid, 0); err != nil {
			t.Fatal(err)
		}
		if _, err := syscall.Wait4(pid, &status, 0, nil); err != nil || !status.Stopped() {
			t.Fatalf("trace ended before target: %v, %v", status, err)
		}
		if status.StopSignal() != syscall.SIGTRAP|0x80 {
			continue
		}
		var regs syscall.PtraceRegs
		if err := syscall.PtraceGetRegs(pid, &regs); err != nil {
			t.Fatal(err)
		}
		if regs.Orig_rax != syscall.SYS_OPENAT || int64(regs.Rax) != -int64(syscall.ENOSYS) {
			continue
		}
		arg, ok, err := captureTraceArgument("/proc", pid, regs)
		if err != nil {
			t.Fatal(err)
		}
		if !ok || arg.path != path {
			continue
		}
		if err := syscall.PtraceSyscall(pid, 0); err != nil {
			t.Fatal(err)
		}
		if _, err := syscall.Wait4(pid, &status, 0, nil); err != nil || !status.Stopped() {
			t.Fatalf("missing target syscall exit: %v, %v", status, err)
		}
		if _, err := syscall.PtracePokeData(pid, arg.address, []byte{'X'}); err != nil {
			t.Fatal(err)
		}
		if err := arg.checkUnchanged("/proc", pid); err == nil ||
			!strings.Contains(err.Error(), "path arguments changed") {
			t.Fatalf("changed syscall argument was not refused: %v", err)
		}
		return
	}
	t.Fatal("target path syscall was not observed")
}
