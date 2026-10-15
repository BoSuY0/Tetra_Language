//go:build linux && amd64

package testkit

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"tetra_language/compiler/internal/runtimeabi"
)

type globalRootNativeSnapshotV7 struct {
	births, releases, dropBegin, dropComplete uint64
	liveCount, liveBytes                      uint64
}

// RequireGlobalOwnedNativeReleaseV7 reads the real provider's process counters
// while the child is stopped at syscalls. The root must carry the current
// provider and process-root layout digests. Legacy heap sidecars do not measure
// canonical V2 births. No runtime or executable bytes are changed by this trace.
func RequireGlobalOwnedNativeReleaseV7(t *testing.T, path string, wantExit int,
	wantBirths uint64,
) {
	t.Helper()
	requireGlobalOwnedNativeReleaseV7(t, path, wantExit, wantBirths, nil)
}

func requireGlobalOwnedNativeReleaseV7(t *testing.T, path string, wantExit int,
	wantBirths uint64, peakRSS *int64,
) {
	t.Helper()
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
	process, err := os.StartProcess(path, []string{path}, &os.ProcAttr{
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
			var status syscall.WaitStatus
			_, _ = syscall.Wait4(process.Pid, &status, 0, nil)
		}
	}()
	timer := time.AfterFunc(30*time.Second, func() { _ = process.Kill() })
	defer timer.Stop()
	var status syscall.WaitStatus
	if _, err := syscall.Wait4(process.Pid, &status, 0, nil); err != nil {
		t.Fatal(err)
	}
	if !status.Stopped() || status.StopSignal() != syscall.SIGTRAP {
		t.Fatalf("global trace did not stop at exec: %v", status)
	}
	limit := syscall.Rlimit{Cur: 1_600_000 * 1024, Max: 1_600_000 * 1024}
	_, _, errno := syscall.Syscall6(syscall.SYS_PRLIMIT64, uintptr(process.Pid),
		syscall.RLIMIT_AS, uintptr(unsafe.Pointer(&limit)), 0, 0, 0)
	if errno != 0 {
		t.Fatal(errno)
	}
	if err := syscall.PtraceSetOptions(process.Pid, syscall.PTRACE_O_TRACESYSGOOD); err != nil {
		t.Fatal(err)
	}
	mem, err := os.Open(fmt.Sprintf("/proc/%d/mem", process.Pid))
	if err != nil {
		t.Fatal(err)
	}
	defer mem.Close()
	var root uint64
	var last globalRootNativeSnapshotV7
	seen := false
	var peakPSS int64
	sampleRSS := func() {
		if peakRSS != nil {
			next := NativeResidentSnapshotV10c(t, process.Pid)
			*peakRSS = max(*peakRSS, next.RSS)
			peakPSS = max(peakPSS, next.PSS)
		}
	}
	sampleRSS()
	signal, exit := 0, -1
	for {
		if err := syscall.PtraceSyscall(process.Pid, signal); err != nil {
			t.Fatal(err)
		}
		if _, err := syscall.Wait4(process.Pid, &status, 0, nil); err != nil {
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
		if peakRSS != nil && NativeRSSCheckpointV10c(t, process.Pid, status) {
			sampleRSS()
		}
		signal = 0
		if status.StopSignal() != syscall.Signal(int(syscall.SIGTRAP)|0x80) {
			if status.StopSignal() != syscall.SIGSTOP && status.StopSignal() != syscall.SIGTRAP {
				signal = int(status.StopSignal())
			}
			continue
		}
		if root == 0 {
			root = findGlobalNativeRootV7(t, process.Pid, mem)
		}
		if root != 0 {
			data := make([]byte, 16_384)
			if count, err := mem.ReadAt(data, int64(root)); err == nil && count == len(data) &&
				globalNativeRootAuthenticatedV7(data) {
				counter := func(id runtimeabi.MemoryTelemetryV4CounterID) uint64 {
					offset := 456 + (int(id)-1)*8
					return binary.LittleEndian.Uint64(data[offset : offset+8])
				}
				next := globalRootNativeSnapshotV7{
					births:       counter(runtimeabi.MemoryTelemetryV4CounterAllocSuccess),
					releases:     counter(runtimeabi.MemoryTelemetryV4CounterFreeComplete),
					dropBegin:    counter(runtimeabi.MemoryTelemetryV4CounterDropBegin),
					dropComplete: counter(runtimeabi.MemoryTelemetryV4CounterDropComplete),
					liveCount:    binary.LittleEndian.Uint64(data[136:144]),
					liveBytes:    binary.LittleEndian.Uint64(data[144:152]),
				}
				if next.births < last.births || next.releases < last.releases {
					t.Fatal("provider process counters decreased during the trace")
				}
				last, seen = next, true
			}
		}
	}
	out, err := os.ReadFile(stdout.Name())
	if err != nil {
		t.Fatal(err)
	}
	errorOut, err := os.ReadFile(stderr.Name())
	if err != nil {
		t.Fatal(err)
	}
	if exit != wantExit || len(out) != 0 || len(errorOut) != 0 {
		t.Fatalf("global native result exit=%d stdout=%q stderr=%q, want exit=%d",
			exit, out, errorOut, wantExit)
	}
	if !seen || last.births != wantBirths || last.releases != wantBirths ||
		last.dropBegin != wantBirths || last.dropComplete != wantBirths ||
		last.liveCount != 0 || last.liveBytes != 0 {
		t.Fatalf("global provider release trace = %+v seen=%t, want %d balanced owners",
			last, seen, wantBirths)
	}
	t.Logf("global provider births=%d releases=%d live_count=0 live_bytes=0 exit=%d",
		last.births, last.releases, exit)
	if peakRSS != nil {
		t.Logf("exact native smaps peak Rss=%d Pss=%d KiB", *peakRSS, peakPSS)
	}
}

func globalNativeRootAuthenticatedV7(data []byte) bool {
	if len(data) != 16_384 || binary.LittleEndian.Uint32(data[:4]) != 2 ||
		binary.LittleEndian.Uint32(data[4:8]) != 16_384 ||
		binary.LittleEndian.Uint64(data[16:24]) == 0 ||
		binary.LittleEndian.Uint64(data[120:128]) == 0 {
		return false
	}
	provider := runtimeabi.MemoryRuntimeV2FullProviderDigest()
	if !bytes.Equal(data[24:56], provider[:]) {
		return false
	}
	layout := runtimeabi.MemoryRuntimeProcessRootLayoutDigest()
	return bytes.Equal(data[11864:11896], layout[:])
}

func findGlobalNativeRootV7(t *testing.T, pid int, mem *os.File) uint64 {
	t.Helper()
	maps, err := os.ReadFile(fmt.Sprintf("/proc/%d/maps", pid))
	if err != nil {
		t.Fatal(err)
	}
	var found uint64
	for _, line := range strings.Split(string(maps), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 || !strings.HasPrefix(fields[1], "rw") {
			continue
		}
		bounds := strings.Split(fields[0], "-")
		if len(bounds) != 2 {
			t.Fatal("invalid native mapping bounds")
		}
		start, startErr := strconv.ParseUint(bounds[0], 16, 64)
		end, endErr := strconv.ParseUint(bounds[1], 16, 64)
		if startErr != nil || endErr != nil || end < start {
			t.Fatal("invalid native mapping address")
		}
		if end-start > 8*1024*1024 {
			continue // Never scan reserved allocator arenas or a broad address space.
		}
		for at := start; at+16_384 <= end; at += 4096 {
			var header [8]byte
			if _, err := mem.ReadAt(header[:], int64(at)); err != nil ||
				binary.LittleEndian.Uint32(header[:4]) != 2 ||
				binary.LittleEndian.Uint32(header[4:]) != 16_384 {
				continue
			}
			data := make([]byte, 16_384)
			if _, err := mem.ReadAt(data, int64(at)); err == nil && globalNativeRootAuthenticatedV7(data) {
				if found != 0 {
					t.Fatal("more than one authenticated provider process root")
				}
				found = at
			}
		}
	}
	return found
}
