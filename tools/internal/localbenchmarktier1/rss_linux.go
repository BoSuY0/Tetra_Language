package localbenchmarktier1

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"syscall"
	"time"

	"tetra_language/tools/internal/rsstelemetry"
)

// Use only for the benchmark binary we start. At the kernel's exit checkpoint
// /proc still describes this executable, without any pre-exec launcher peak.
func runCommandWithRSS(
	timeout time.Duration, argv, env []string, program string,
) ([]byte, []byte, int, time.Duration, rsstelemetry.Sample, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	var stdout, stderr bytes.Buffer
	cmd.Env, cmd.Stdout, cmd.Stderr = env, &stdout, &stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{Ptrace: true}
	cmd.WaitDelay = timeout
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	start := time.Now()
	sample := rsstelemetry.Sample{
		Schema: rsstelemetry.Schema, Method: rsstelemetry.MethodLinuxExitRSS,
		Program: program, TargetOS: runtime.GOOS, TargetArch: runtime.GOARCH,
		StartedUnixNano: start.UnixNano(),
	}
	if err := cmd.Start(); err != nil {
		return nil, nil, -1, 0, sample, err
	}
	sample.PID = cmd.Process.Pid
	err := measureExit(&sample)
	if err != nil {
		// Resume any trace stop before reaping a failed measurement.
		_ = syscall.PtraceDetach(sample.PID)
		_ = cmd.Process.Kill()
	}
	waitErr := cmd.Wait()
	if ctx.Err() != nil {
		err = ctx.Err()
	} else if err == nil {
		err = waitErr
	}
	sample.FinishedUnixNano = time.Now().UnixNano()
	code := cmd.ProcessState.ExitCode()
	sample.ExitStatus = code
	if ctx.Err() == context.DeadlineExceeded {
		sample.ExitStatus = 124
	} else if code < 0 {
		sample.ExitStatus = 255
	}
	// Raw wait4 may include the parent image. Keep it only for diagnostics.
	if raw, _, unit, ok := rsstelemetry.ProcessStateMaxRSS(cmd.ProcessState); ok {
		sample.RUMaxRSSRaw, sample.RUMaxRSSUnit = raw, unit
	}
	return stdout.Bytes(), stderr.Bytes(), code, time.Since(start), sample, err
}

func measureExit(sample *rsstelemetry.Sample) error {
	pid := sample.PID
	initial := true
	for {
		var status syscall.WaitStatus
		_, err := syscall.Wait4(pid, &status, 0, nil)
		if err == syscall.EINTR {
			continue
		}
		if err != nil {
			return err
		}
		if !status.Stopped() {
			return fmt.Errorf("benchmark ended before its RSS checkpoint: %v", status)
		}
		signal := status.StopSignal()
		switch {
		case initial:
			if signal != syscall.SIGTRAP {
				return fmt.Errorf("unexpected benchmark startup signal %s", signal)
			}
			options := syscall.PTRACE_O_TRACEEXIT | syscall.PTRACE_O_TRACEEXEC
			if err := syscall.PtraceSetOptions(pid, options); err != nil {
				return err
			}
			initial = false
			signal = 0
		case status.TrapCause() == syscall.PTRACE_EVENT_EXEC:
			signal = 0
		case status.TrapCause() == syscall.PTRACE_EVENT_EXIT:
			raw, err := os.ReadFile(fmt.Sprintf("/proc/%d/status", pid))
			if err != nil {
				return err
			}
			rollup, _ := rsstelemetry.ReadProcessSmapsRollup(pid)
			if err := rsstelemetry.RecordExit(sample, raw, rollup); err != nil {
				return err
			}
			return syscall.PtraceDetach(pid)
		case signal == syscall.SIGSTOP:
			// Tetra can request an evidence checkpoint during shutdown.
			signal = 0
		}
		if err := syscall.PtraceCont(pid, int(signal)); err != nil {
			return err
		}
	}
}
