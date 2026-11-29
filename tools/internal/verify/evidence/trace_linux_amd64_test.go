//go:build linux && amd64

package evidence

import (
	"bytes"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"testing"
)

func TestTraceObservesExecutions(t *testing.T) {
	if os.Getenv("TETRA_TRACE_EXECUTIONS_PARENT") == "" {
		binary, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command(binary, "-test.run=^TestTraceObservesExecutions$")
		cmd.Env = append(os.Environ(), "TETRA_TRACE_EXECUTIONS_PARENT=1")
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("dedicated tracer: %v: %s", err, output)
		}
		return
	}
	var stdout, stderr bytes.Buffer
	report, err := Trace([]string{"/bin/sh", "-c", "/bin/true & wait"}, &stdout, &stderr)
	if err != nil {
		t.Fatalf("trace: %v; stderr %s", err, stderr.String())
	}
	if !report.Complete || report.ExitCode != 0 || len(report.Executions) != 2 {
		t.Fatalf("trace = %+v", report)
	}
}

func TestTracePreservesLauncherEnvironment(t *testing.T) {
	if os.Getenv("TETRA_TRACE_ENV_PARENT") == "" {
		binary, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command(binary, "-test.run=^TestTracePreservesLauncherEnvironment$")
		cmd.Env = append(os.Environ(), "TETRA_TRACE_ENV_PARENT=1")
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("dedicated tracer: %v: %s", err, output)
		}
		return
	}
	t.Setenv("TETRA_VERIFY_INTERNAL_LAUNCHER", "original value")
	t.Setenv("TETRA_VERIFY_ENV_FIXTURE", "1")
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	report, err := Trace([]string{binary, "-test.run=^TestTraceLauncherEnvironmentTarget$"},
		&stdout, &stderr)
	if err != nil || !report.Complete || report.ExitCode != 0 ||
		!strings.Contains(stdout.String(), "PASS") {
		t.Fatalf("launcher environment: report %+v, err %v, stdout %q, stderr %q",
			report, err, stdout.String(), stderr.String())
	}
}

func TestTraceLauncherEnvironmentTarget(t *testing.T) {
	if os.Getenv("TETRA_VERIFY_ENV_FIXTURE") == "" {
		return
	}
	if os.Getenv("TETRA_VERIFY_INTERNAL_LAUNCHER") != "original value" {
		t.Fatal("the launcher changed the test environment")
	}
	for _, assignment := range os.Environ() {
		if strings.HasPrefix(assignment, traceMarkerPrefix) {
			t.Fatal("the launcher marker reached the test")
		}
	}
}

func TestTraceGoThreads(t *testing.T) {
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if os.Getenv("TETRA_EVIDENCE_TRACE_ROOT") == "" {
		cmd := exec.Command(binary, "-test.run=^TestTraceGoThreads$", "-test.v")
		cmd.Env = append(os.Environ(), "TETRA_EVIDENCE_TRACE_ROOT=1", "TETRA_EVIDENCE_TRACE_HELPER=1")
		output, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("dedicated tracer: %v: %s", err, output)
		}
		return
	}
	var output bytes.Buffer
	report, err := Trace([]string{binary, "-test.run=^TestTraceGoThreadHelper$"}, &output, &output)
	if err != nil || !report.Complete || report.ExitCode != 0 || len(report.Executions) != 1 {
		t.Fatalf("Go trace = %+v, error %v, output %s", report, err, output.String())
	}
}

func TestTraceGoThreadHelper(t *testing.T) {
	if os.Getenv("TETRA_EVIDENCE_TRACE_HELPER") == "" {
		return
	}
	var group, ready sync.WaitGroup
	release := make(chan struct{})
	for i := 0; i < 32; i++ {
		group.Add(1)
		ready.Add(1)
		go func() {
			defer group.Done()
			runtime.LockOSThread()
			ready.Done()
			<-release
			runtime.UnlockOSThread()
		}()
	}
	ready.Wait()
	close(release)
	group.Wait()
}

func TestTraceRejectsRestrictedSyscalls(t *testing.T) {
	for _, number := range []uint64{syscall.SYS_PTRACE, sysSeccomp, syscall.SYS_SETUID,
		syscall.SYS_PRCTL, syscall.SYS_CAPSET} {
		if err := traceableSyscall(0, syscall.PtraceRegs{Orig_rax: number}); err == nil {
			t.Fatalf("accepted syscall %d", number)
		}
	}
}

func TestTraceRestrictedProcess(t *testing.T) {
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if os.Getenv("TETRA_EVIDENCE_RESTRICTED_TRACE") == "" {
		cmd := exec.Command(binary, "-test.run=^TestTraceRestrictedProcess$")
		cmd.Env = append(os.Environ(), "TETRA_EVIDENCE_RESTRICTED_TRACE=1")
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("dedicated tracer: %v: %s", err, output)
		}
		return
	}
	var output bytes.Buffer
	report, err := Trace([]string{binary, "-test.run=^TestTraceRestrictedTarget$"}, &output, &output)
	if err == nil || report.Complete || !strings.Contains(err.Error(), "ptrace was used by the test") {
		t.Fatalf("restricted trace = %+v, %v", report, err)
	}
}

func TestTraceRestrictedTarget(t *testing.T) {
	if os.Getenv("TETRA_EVIDENCE_RESTRICTED_TRACE") == "" {
		return
	}
	_, _, _ = syscall.RawSyscall(syscall.SYS_PTRACE, 0, 0, 0)
	t.Fatal("ptrace call was allowed to execute under the tracer")
}
