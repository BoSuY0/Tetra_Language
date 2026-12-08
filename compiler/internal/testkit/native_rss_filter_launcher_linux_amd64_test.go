//go:build linux && amd64

package testkit

import (
	"os"
	"runtime"
	"syscall"
	"testing"
	"time"

	"tetra_language/compiler/internal/backend/x64"
)

func TestNativeRSSFilterLauncherRetriesBusySubject(t *testing.T) {
	e := &x64.Emitter{}
	e.MovEdiImm32(42)
	e.MovEaxImm32(syscall.SYS_EXIT_GROUP)
	e.Syscall()
	subject := writeNativeRSSFixtureV10c(t, e.Buf)
	writer, err := os.OpenFile(subject, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer writer.Close()
	launcher := nativeRSSFilterLauncherWithCallsV19(t, subject, subject, nil)

	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	process, err := startNativeLightSoakV19(launcher, &os.ProcAttr{
		Files: []*os.File{os.Stdin, os.Stdout, os.Stderr},
		Sys:   &syscall.SysProcAttr{Ptrace: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	reaped := false
	defer func() {
		if !reaped {
			_ = process.Kill()
			_, _ = process.Wait()
		}
		_ = process.Release()
	}()
	timer := time.AfterFunc(5*time.Second, func() { _ = process.Kill() })
	defer timer.Stop()
	wait := func() syscall.WaitStatus {
		for {
			var status syscall.WaitStatus
			_, err := syscall.Wait4(process.Pid, &status, 0, nil)
			if err == syscall.EINTR {
				continue
			}
			if err != nil {
				t.Fatal(err)
			}
			reaped = status.Exited() || status.Signaled()
			return status
		}
	}
	if status := wait(); !status.Stopped() || status.StopSignal() != syscall.SIGTRAP {
		t.Fatalf("launcher initial stop: %v", status)
	}
	options := syscall.PTRACE_O_TRACESYSGOOD | syscall.PTRACE_O_TRACEEXEC
	if err := syscall.PtraceSetOptions(process.Pid, options); err != nil {
		t.Fatal(err)
	}
	// Keep the writer open until the kernel returns ETXTBSY to the launcher.
	for {
		if err := syscall.PtraceSyscall(process.Pid, 0); err != nil {
			t.Fatal(err)
		}
		if status := wait(); !status.Stopped() || status.StopSignal() != syscall.SIGTRAP|0x80 {
			t.Fatalf("launcher did not reach the busy exec: %v", status)
		}
		var regs syscall.PtraceRegs
		if err := syscall.PtraceGetRegs(process.Pid, &regs); err != nil {
			t.Fatal(err)
		}
		if regs.Orig_rax == syscall.SYS_EXECVE && int64(regs.Rax) == -int64(syscall.ETXTBSY) {
			break
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if err := syscall.PtraceCont(process.Pid, 0); err != nil {
		t.Fatal(err)
	}
	if status := wait(); !status.Stopped() || status.TrapCause() != syscall.PTRACE_EVENT_EXEC {
		t.Fatalf("launcher did not exec again after the writer closed: %v", status)
	}
	if err := syscall.PtraceCont(process.Pid, 0); err != nil {
		t.Fatal(err)
	}
	if status := wait(); !status.Exited() || status.ExitStatus() != 42 {
		t.Fatalf("subject status: %v", status)
	}
}
