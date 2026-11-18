//go:build linux && amd64

package evidence

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestTraceGroupStop(t *testing.T) {
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if os.Getenv("TETRA_GROUP_TRACE_HELPER") == "" {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, binary, "-test.run=^TestTraceGroupStop$")
		cmd.Env = append(os.Environ(), "TETRA_GROUP_TRACE_HELPER=1")
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("dedicated tracer: %v: %s", err, output)
		}
		return
	}
	var output bytes.Buffer
	report, err := Trace([]string{binary, "-test.run=^TestTraceGroupStopTarget$"}, &output, &output)
	if err != nil || !report.Complete || report.ExitCode != 0 {
		t.Fatalf("group-stop trace: %+v; %v; %s", report, err, output.String())
	}
}

func TestTraceGroupStopProcStatus(t *testing.T) {
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if os.Getenv("TETRA_GROUP_PROC_HELPER") == "" {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, binary, "-test.run=^TestTraceGroupStopProcStatus$")
		cmd.Env = append(os.Environ(), "TETRA_GROUP_PROC_HELPER=1")
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("dedicated tracer: %v: %s", err, output)
		}
		return
	}
	args := []string{binary, "-test.run=^TestTraceGroupStopProcTarget$"}
	cmd := exec.Command(args[0], args[1:]...)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("untraced group stop: %v: %s", err, output)
	}
	var output bytes.Buffer
	report, err := Trace(args, &output, &output)
	if err == nil || report.Complete || !strings.Contains(err.Error(),
		"traced process status cannot match untraced execution") {
		t.Fatalf("group-stop refusal: %+v, %v, %s", report, err, output.String())
	}
}

func TestTraceGroupStopProcTarget(t *testing.T) {
	if os.Getenv("TETRA_GROUP_PROC_HELPER") == "" {
		return
	}
	if os.Getenv("TETRA_GROUP_PROC_CHILD") != "" {
		if err := syscall.Kill(os.Getpid(), syscall.SIGSTOP); err != nil {
			t.Fatal(err)
		}
		return
	}
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(binary, "-test.run=^TestTraceGroupStopProcTarget$")
	cmd.Env = append(os.Environ(), "TETRA_GROUP_PROC_CHILD=1")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer cmd.Process.Kill()
	var status syscall.WaitStatus
	if _, err := syscall.Wait4(cmd.Process.Pid, &status, syscall.WUNTRACED, nil); err != nil ||
		!status.Stopped() {
		t.Fatalf("wait for stopped child: %#x, %v", status, err)
	}
	data, err := os.ReadFile(fmt.Sprintf("/proc/%d/status", cmd.Process.Pid))
	if err != nil || !strings.Contains(string(data), "State:\tT ") {
		t.Fatalf("group stop status: %s, %v", data, err)
	}
	if err := cmd.Process.Signal(syscall.SIGCONT); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Wait(); err != nil {
		t.Fatal(err)
	}
}

func TestTraceGroupStopTarget(t *testing.T) {
	if os.Getenv("TETRA_GROUP_TRACE_HELPER") == "" {
		return
	}
	if os.Getenv("TETRA_GROUP_TRACE_CHILD") != "" {
		if err := syscall.Kill(os.Getpid(), syscall.SIGSTOP); err != nil {
			t.Fatal(err)
		}
		return
	}
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(binary, "-test.run=^TestTraceGroupStopTarget$")
	cmd.Env = append(os.Environ(), "TETRA_GROUP_TRACE_CHILD=1")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	var status syscall.WaitStatus
	var pid int
	for {
		pid, err = syscall.Wait4(cmd.Process.Pid, &status, syscall.WUNTRACED, nil)
		if err != syscall.EINTR {
			break
		}
	}
	if err != nil || pid != cmd.Process.Pid || !status.Stopped() ||
		status.StopSignal() != syscall.SIGSTOP {
		t.Fatalf("parent did not observe the child's stop: %d, %#x, %v", pid, status, err)
	}
	if err := syscall.Kill(pid, syscall.SIGCONT); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Wait(); err != nil {
		t.Fatal(err)
	}
}
