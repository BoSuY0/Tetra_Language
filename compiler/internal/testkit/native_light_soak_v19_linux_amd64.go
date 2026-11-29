//go:build linux && amd64

package testkit

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

const lightSoakMarkerV19 = "TETRA_SOAK_BOUNDARY_V19"

// RequireNativeLightSoakV19 observes one marked loop boundary and the kernel's
// approximate peak at exit. It does not claim the exact observer's coverage.
func RequireNativeLightSoakV19(t *testing.T, path string, virtualKiB, residentKiB int64,
	deadline time.Duration,
) {
	t.Helper()
	if virtualKiB < 0 || virtualKiB > math.MaxInt64/1024 || residentKiB < 0 {
		t.Fatal("light soak limit out of range")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	dir := t.TempDir()
	stdout, err := os.CreateTemp(dir, "stdout-")
	if err != nil {
		t.Fatal(err)
	}
	defer stdout.Close()
	stderr, err := os.CreateTemp(dir, "stderr-")
	if err != nil {
		t.Fatal(err)
	}
	defer stderr.Close()
	subject, err := filepath.Abs(path)
	if err != nil {
		t.Fatal(err)
	}
	subject, err = filepath.EvalSymlinks(subject)
	if err != nil {
		t.Fatal(err)
	}
	identity, err := os.Stat(subject)
	if err != nil {
		t.Fatal(err)
	}
	launcher := nativeRSSFilterLauncherWithCallsV19(t, subject, path, []uint32{
		syscall.SYS_WRITE, syscall.SYS_CLONE, syscall.SYS_FORK, syscall.SYS_VFORK, 435,
	})
	process, err := startNativeLightSoakV19(launcher, &os.ProcAttr{
		Env: os.Environ(), Files: []*os.File{os.Stdin, stdout, stderr},
		Sys: &syscall.SysProcAttr{Ptrace: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer process.Release()
	finished := false
	defer func() {
		if !finished {
			_ = process.Kill()
			_ = syscall.PtraceCont(process.Pid, int(syscall.SIGKILL))
			for {
				var status syscall.WaitStatus
				_, err := syscall.Wait4(process.Pid, &status, 0, nil)
				if err == syscall.EINTR {
					continue
				}
				if err != nil || status.Exited() || status.Signaled() {
					break
				}
				_ = syscall.PtraceCont(process.Pid, int(syscall.SIGKILL))
			}
		}
	}()
	var timedOut atomic.Bool
	if deadline > 0 {
		timer := time.AfterFunc(deadline, func() {
			timedOut.Store(true)
			_ = process.Kill()
		})
		defer timer.Stop()
	}
	var status syscall.WaitStatus
	if _, err := syscall.Wait4(process.Pid, &status, 0, nil); err != nil {
		t.Fatal(err)
	}
	if !status.Stopped() || status.StopSignal() != syscall.SIGTRAP {
		t.Fatalf("light soak launcher did not stop after exec: %v", status)
	}
	const traceSeccomp = 0x80
	const seccompEvent = 7
	const exitKill = 0x00100000
	options := syscall.PTRACE_O_TRACEEXEC | syscall.PTRACE_O_TRACEEXIT | traceSeccomp | exitKill
	if err := syscall.PtraceSetOptions(process.Pid, options); err != nil {
		t.Fatal(err)
	}
	started, sawBoundary, sawExit := false, false, false
	var liveCount, liveBytes uint64
	var hwm int64
	var exit int
	signal := 0
	for {
		if err := syscall.PtraceCont(process.Pid, signal); err != nil {
			t.Fatal(err)
		}
		for {
			_, err = syscall.Wait4(process.Pid, &status, 0, nil)
			if err != syscall.EINTR {
				break
			}
		}
		if err != nil {
			t.Fatal(err)
		}
		if status.Exited() || status.Signaled() {
			finished = true
			exit = status.ExitStatus()
			if status.Signaled() {
				exit = -int(status.Signal())
			}
			break
		}
		if !status.Stopped() {
			t.Fatalf("unexpected light soak wait status: %v", status)
		}
		signal = 0
		switch status.TrapCause() {
		case syscall.PTRACE_EVENT_EXEC:
			actual, statErr := os.Stat(fmt.Sprintf("/proc/%d/exe", process.Pid))
			if started || statErr != nil || !os.SameFile(identity, actual) {
				t.Fatalf("light soak exec did not load its only subject: %v", statErr)
			}
			started = true
			if virtualKiB != 0 {
				limit := syscall.Rlimit{Cur: uint64(virtualKiB * 1024), Max: uint64(virtualKiB * 1024)}
				_, _, errno := syscall.Syscall6(syscall.SYS_PRLIMIT64, uintptr(process.Pid),
					syscall.RLIMIT_AS, uintptr(unsafe.Pointer(&limit)), 0, 0, 0)
				if errno != 0 {
					t.Fatal(errno)
				}
			}
		case seccompEvent:
			var regs syscall.PtraceRegs
			if err := syscall.PtraceGetRegs(process.Pid, &regs); err != nil {
				t.Fatal(err)
			}
			if regs.Orig_rax != syscall.SYS_WRITE {
				t.Fatalf("light soak rejects child creation syscall %d", regs.Orig_rax)
			}
			if !started || regs.Rdi != 1 || regs.Rdx > 4096 {
				continue
			}
			mem, openErr := os.Open(fmt.Sprintf("/proc/%d/mem", process.Pid))
			if openErr != nil {
				t.Fatal(openErr)
			}
			written := make([]byte, int(regs.Rdx))
			_, readErr := mem.ReadAt(written, int64(regs.Rsi))
			if readErr != nil {
				mem.Close()
				t.Fatal(readErr)
			}
			if bytes.Contains(written, []byte(lightSoakMarkerV19)) {
				if sawBoundary {
					mem.Close()
					t.Fatal("light soak observed more than one boundary")
				}
				root := findGlobalNativeRootV7(t, process.Pid, mem)
				if root == 0 {
					mem.Close()
					t.Fatal("light soak did not find the authenticated memory root")
				}
				var data [16384]byte
				if _, err := mem.ReadAt(data[:], int64(root)); err != nil ||
					!globalNativeRootAuthenticatedV7(data[:]) {
					mem.Close()
					t.Fatalf("light soak could not read the authenticated memory root: %v", err)
				}
				liveCount = binary.LittleEndian.Uint64(data[136:144])
				liveBytes = binary.LittleEndian.Uint64(data[144:152])
				sawBoundary = true
			}
			mem.Close()
		case syscall.PTRACE_EVENT_EXIT:
			if started {
				hwm, err = nativeVmHWMV19(process.Pid)
				if err != nil {
					t.Fatal(err)
				}
				sawExit = true
			}
		default:
			if status.StopSignal() == syscall.SIGTRAP || status.StopSignal() == syscall.SIGSTOP {
				t.Fatalf("unexpected light soak trap: %v", status)
			}
			signal = int(status.StopSignal())
		}
	}
	if timedOut.Load() {
		t.Fatal("light soak deadline expired")
	}
	out, err := os.ReadFile(stdout.Name())
	if err != nil {
		t.Fatal(err)
	}
	errOut, err := os.ReadFile(stderr.Name())
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("light soak live_count=%d live_bytes=%d VmHWM=%d KiB exit=%d",
		liveCount, liveBytes, hwm, exit)
	if !started || !sawBoundary || !sawExit || hwm <= 0 || exit != 0 || len(errOut) != 0 ||
		(strings.TrimSuffix(string(out), "\n") != lightSoakMarkerV19) {
		t.Fatalf("light soak incomplete: started=%t boundary=%t exit_event=%t VmHWM=%d "+
			"exit=%d stdout=%q stderr=%q", started, sawBoundary, sawExit, hwm, exit, out, errOut)
	}
	if liveCount != 0 || liveBytes != 0 {
		t.Fatalf("light soak retained %d live allocations (%d bytes) at the loop boundary",
			liveCount, liveBytes)
	}
	if hwm > residentKiB {
		t.Fatalf("light soak VmHWM %d KiB, want at most %d KiB", hwm, residentKiB)
	}
}

// A simultaneous fork can briefly inherit a writer for a freshly built ELF.
// Use the same bounded ETXTBSY policy as the existing native binary helper.
func startNativeLightSoakV19(path string, attr *os.ProcAttr) (*os.Process, error) {
	for attempt := 0; ; attempt++ {
		process, err := os.StartProcess(path, []string{path}, attr)
		if !errors.Is(err, syscall.ETXTBSY) || attempt == binaryTextBusyRetryCount {
			return process, err
		}
		time.Sleep(binaryTextBusyRetryDelay)
	}
}

func nativeVmHWMV19(pid int) (int64, error) {
	data, err := os.ReadFile(fmt.Sprintf("/proc/%d/status", pid))
	if err != nil {
		return 0, err
	}
	return parseNativeVmHWMV19(data)
}

func parseNativeVmHWMV19(data []byte) (int64, error) {
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 3 && fields[0] == "VmHWM:" && fields[2] == "kB" {
			value, err := strconv.ParseInt(fields[1], 10, 64)
			if err == nil && value >= 0 {
				return value, nil
			}
			return 0, fmt.Errorf("invalid VmHWM: %q", line)
		}
	}
	return 0, fmt.Errorf("VmHWM missing or has invalid units")
}
