package driver

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/tests/testkit"
	"tetra_language/internal/evidencestop"
	"time"
)

// Keep tests with subsecond watchdogs outside Go's parallel fixture pool.
// The watchdog covers strict Memory teardown as well as application execution.
func buildAndRunWithOptionsTimeout(
	t *testing.T,
	src string,
	opt BuildOptions,
	timeout time.Duration,
) (string, int, bool) {
	t.Helper()

	tmp := t.TempDir()
	srcPath := filepath.Join(tmp, "main.tetra")
	outPath := filepath.Join(tmp, "app")

	if err := os.WriteFile(srcPath, []byte(src), 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}
	if _, err := BuildFileWithStatsOpt(srcPath, outPath, "linux-x64", opt); err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := verifyELF(outPath); err != nil {
		t.Fatalf("verify ELF: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, outPath)
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	var deadlineKill atomic.Bool
	kill := cmd.Cancel
	cmd.Cancel = func() error {
		err := kill()
		if err == nil {
			deadlineKill.Store(true)
		}
		return err
	}
	err := testkit.RunCommandContinuingEvidenceStops(cmd)
	if nativeTestRunTimedOut(err, deadlineKill.Load()) {
		return out.String(), -1, true
	}
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			return out.String(), exitErr.ProcessState.ExitCode(), false
		}
		t.Fatalf("run binary: %v", err)
	}
	return out.String(), cmd.ProcessState.ExitCode(), false
}

func nativeTestRunTimedOut(err error, deadlineKill bool) bool {
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	// The evidence-stop helper can finish after the deadline even if the child already exited.
	// Keep a normal exit result and distinguish a deadline kill from other signals.
	var exit *exec.ExitError
	if !deadlineKill || !errors.As(err, &exit) {
		return false
	}
	status, ok := exit.Sys().(syscall.WaitStatus)
	return ok && status.Signal() == syscall.SIGKILL
}

func TestNativeTestRunKeepsExitAfterDeadline(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(context.Background(), 0)
	defer cancel()
	if nativeTestRunTimedOut(nil, false) {
		t.Fatal("a completed run was counted as timed out")
	}
	err := exec.Command("sh", "-c", "exit 21").Run()
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 21 || nativeTestRunTimedOut(err, true) {
		t.Fatalf("a normal exit was lost after the deadline: %v", err)
	}
	err = exec.CommandContext(ctx, os.Args[0]).Run()
	if !nativeTestRunTimedOut(err, false) {
		t.Fatalf("a launch prevented by its deadline was accepted: %v", err)
	}
	err = exec.Command("sh", "-c", "kill -KILL $$").Run()
	if !nativeTestRunTimedOut(err, true) || nativeTestRunTimedOut(err, false) {
		t.Fatalf("a deadline kill and an unrelated kill were not distinguished: %v", err)
	}
}

func runBinaryOrSkipUnsupportedTarget(t *testing.T, path string) (string, int) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	var out bytes.Buffer
	_, err := evidencestop.RetryLaunch(func() (struct{}, error) {
		out.Reset()
		cmd := exec.CommandContext(ctx, path)
		cmd.Stdout = &out
		cmd.Stderr = &out
		return struct{}{}, testkit.RunCommandContinuingEvidenceStops(cmd)
	})
	if err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			t.Fatalf("target binary timed out after 2s: %s output=%q", path, out.String())
		}
		if exitErr, ok := err.(*exec.ExitError); ok {
			if status, ok := exitErr.Sys().(syscall.WaitStatus); ok && status.Signaled() &&
				status.Signal() == syscall.SIGSYS {
				t.Skipf(
					("host kernel rejected target binary %s with SIGSYS; target " +
						"execution is unsupported in this environment"),
					path,
				)
			}
			return out.String(), exitErr.ProcessState.ExitCode()
		}
		text := err.Error() + " " + out.String()
		if strings.Contains(text, "exec format error") ||
			strings.Contains(text, "no such file or directory") {
			t.Skipf("host cannot execute target binary %s: %v", path, err)
		}
		t.Fatalf("run binary: %v", err)
	}
	return out.String(), 0
}

func findIRFunc(t *testing.T, funcs []IRFunc, name string) IRFunc {
	t.Helper()
	for _, fn := range funcs {
		if fn.Name == name {
			return fn
		}
	}
	t.Fatalf("missing IR function %q", name)
	return IRFunc{}
}

func lowerCheckedForBackendReport(t *testing.T, checked *CheckedProgram, target string) *IRProgram {
	t.Helper()
	state, err := buildMemoryStateForTarget(checked, target)
	if err != nil {
		t.Fatalf("buildMemoryStateForTarget(%s): %v", target, err)
	}
	result, err := lowerMemoryStateForBuild(checked, state, target, BuildOptions{}, nil)
	if err != nil {
		t.Fatalf("lowerMemoryStateForBuild(%s): %v", target, err)
	}
	return result.Program
}

func hasIRCall(fn IRFunc, name string) bool {
	for _, instr := range fn.Instrs {
		if instr.Kind == ir.IRCall && instr.Name == name {
			return true
		}
	}
	return false
}

func hasString(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

func hasPrefix(values []string, prefix string) bool {
	for _, value := range values {
		if strings.HasPrefix(value, prefix) {
			return true
		}
	}
	return false
}

func hasIRFuncPrefix(funcs []IRFunc, prefix string) bool {
	for _, fn := range funcs {
		if strings.HasPrefix(fn.Name, prefix) {
			return true
		}
	}
	return false
}
