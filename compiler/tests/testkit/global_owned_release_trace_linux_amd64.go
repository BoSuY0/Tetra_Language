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
	"sync"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"tetra_language/compiler/runtime/runtimeabi"
	"tetra_language/internal/evidencestop"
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
	// A watched trace is taken only for a run it followed to a passing end.
	// Every other run is traced again at each syscall, and that trace decides
	// alone, so a failure is always found and worded by the syscall trace.
	result, declined := globalNativeWatchedTraceV7(t, path, peakRSS != nil)
	if declined == "" && !result.balanced(wantExit, wantBirths) {
		declined = "the watched run did not pass"
	}
	if declined != "" {
		if declined != globalNativeWatchNoGainV7 && !globalNativeWatchUnavailableV7.Load() {
			t.Logf("watched release trace declined (%s); the syscall trace decides", declined)
		}
		result = globalNativeSyscallTraceV7(t, path, peakRSS != nil)
	}
	if peakRSS != nil {
		*peakRSS = max(*peakRSS, result.peakRSS)
	}
	result.requireBalanced(t, wantExit, wantBirths)
	if peakRSS != nil {
		t.Logf("exact native smaps peak Rss=%d Pss=%d KiB", *peakRSS, result.peakPSS)
	}
}

func (result *globalNativeTraceResultV7) requireBalanced(t *testing.T, wantExit int,
	wantBirths uint64,
) {
	t.Helper()
	if result.exit != wantExit || len(result.out) != 0 || len(result.errorOut) != 0 {
		t.Fatalf("global native result exit=%d stdout=%q stderr=%q, want exit=%d",
			result.exit, result.out, result.errorOut, wantExit)
	}
	if !result.balanced(wantExit, wantBirths) {
		t.Fatalf("global provider release trace = %+v seen=%t, want %d balanced owners",
			result.last, result.seen, wantBirths)
	}
	t.Logf("global provider births=%d releases=%d live_count=0 live_bytes=0 exit=%d",
		result.last.births, result.last.releases, result.exit)
}

// globalNativeTraceResultV7 is what one trace of one run observed.
type globalNativeTraceResultV7 struct {
	last                          globalRootNativeSnapshotV7
	seen                          bool
	exit                          int
	out, errorOut                 []byte
	peakRSS, peakPSS, peakHugeKiB int64
	rssSamples                    int
}

// balanced reports whether the run ended silently with the wanted exit status
// and every one of the wanted owners born, dropped and released.
func (result *globalNativeTraceResultV7) balanced(wantExit int, wantBirths uint64) bool {
	last := result.last
	return result.exit == wantExit && len(result.out) == 0 && len(result.errorOut) == 0 &&
		result.seen && last.births == wantBirths && last.releases == wantBirths &&
		last.dropBegin == wantBirths && last.dropComplete == wantBirths &&
		last.liveCount == 0 && last.liveBytes == 0
}

// globalNativeTraceChildV7 is one traced child with its own output files and
// its own 30-second stall limit.
type globalNativeTraceChildV7 struct {
	process        *os.Process
	stdout, stderr *os.File
	timer          *time.Timer
	// finished records that the trace has already reaped the child.
	finished bool
}

// startGlobalNativeTraceV7 starts program as a ptrace child of the calling
// thread, which must stay locked to its goroutine until stop returns.
func startGlobalNativeTraceV7(t *testing.T, program string) (*globalNativeTraceChildV7, error) {
	t.Helper()
	dir := t.TempDir()
	stdout, err := os.CreateTemp(dir, "stdout-")
	if err != nil {
		t.Fatal(err)
	}
	stderr, err := os.CreateTemp(dir, "stderr-")
	if err != nil {
		stdout.Close()
		t.Fatal(err)
	}
	process, err := evidencestop.RetryLaunch(func() (*os.Process, error) {
		return os.StartProcess(program, []string{program}, &os.ProcAttr{
			Env: os.Environ(), Files: []*os.File{os.Stdin, stdout, stderr},
			Sys: &syscall.SysProcAttr{Ptrace: true},
		})
	})
	if err != nil {
		stdout.Close()
		stderr.Close()
		return nil, err
	}
	return &globalNativeTraceChildV7{
		process: process, stdout: stdout, stderr: stderr,
		timer: time.AfterFunc(30*time.Second, func() { _ = process.Kill() }),
	}, nil
}

func (child *globalNativeTraceChildV7) stop() {
	child.timer.Stop()
	if !child.finished {
		_ = child.process.Kill()
		var status syscall.WaitStatus
		_, _ = syscall.Wait4(child.process.Pid, &status, 0, nil)
	}
	_ = child.process.Release()
	child.stdout.Close()
	child.stderr.Close()
}

func (child *globalNativeTraceChildV7) output(t *testing.T) (out, errorOut []byte) {
	t.Helper()
	out, err := readNativeOutput(child.stdout)
	if err != nil {
		t.Fatal(err)
	}
	errorOut, err = readNativeOutput(child.stderr)
	if err != nil {
		t.Fatal(err)
	}
	return out, errorOut
}

// globalNativeTraceStateV7 holds what a trace keeps between the stops of one
// freshly executed subject. Both kinds of trace measure a stop with it, so a
// stop they both visit is measured in one way.
type globalNativeTraceStateV7 struct {
	t       *testing.T
	pid     int
	mem     *os.File
	wantRSS bool
	// The trace keeps its resident totals file open and reads into one buffer:
	// opening the proc file again at each stop cost more than reading it.
	resident    nativeResidentReaderV10c
	simpleImage bool
	// Every stop reads the whole root into this one buffer.
	data   []byte
	root   uint64
	result globalNativeTraceResultV7
}

// observeGlobalNativeSubjectV7 caps the subject, which is stopped after its
// exec and before its first instruction, and takes the first resident sample.
func observeGlobalNativeSubjectV7(t *testing.T, pid int, wantRSS bool) *globalNativeTraceStateV7 {
	t.Helper()
	limit := syscall.Rlimit{Cur: 1_600_000 * 1024, Max: 1_600_000 * 1024}
	_, _, errno := syscall.Syscall6(syscall.SYS_PRLIMIT64, uintptr(pid),
		syscall.RLIMIT_AS, uintptr(unsafe.Pointer(&limit)), 0, 0, 0)
	if errno != 0 {
		t.Fatal(errno)
	}
	mem, err := os.Open(fmt.Sprintf("/proc/%d/mem", pid))
	if err != nil {
		t.Fatal(err)
	}
	trace := &globalNativeTraceStateV7{
		t: t, pid: pid, mem: mem, wantRSS: wantRSS, simpleImage: true,
		data: make([]byte, 16_384),
	}
	trace.result.exit = -1
	trace.sampleRSS()
	return trace
}

func (trace *globalNativeTraceStateV7) close() {
	trace.mem.Close()
	trace.resident.close()
}

func (trace *globalNativeTraceStateV7) sampleRSS() {
	if trace.wantRSS {
		next := trace.resident.snapshot(trace.t, trace.pid)
		trace.result.peakRSS = max(trace.result.peakRSS, next.RSS)
		trace.result.peakPSS = max(trace.result.peakPSS, next.PSS)
		trace.result.peakHugeKiB = max(trace.result.peakHugeKiB, next.AnonHuge)
		trace.result.rssSamples++
	}
}

// sampleSyscallRSS measures the resident set at one edge of the syscall in
// regs. Both edges of a memory syscall are measured unless the kernel proves
// that the sample cannot exceed the kept ones. seccompStop tells that the stop
// is the filter's report of the call's entry and not a syscall stop.
func (trace *globalNativeTraceStateV7) sampleSyscallRSS(regs syscall.PtraceRegs, seccompStop bool) {
	if !trace.wantRSS {
		return
	}
	checkpoint := nativeRSSMemorySyscallV10c(regs.Orig_rax)
	if regs.Orig_rax == syscall.SYS_EXECVE || regs.Orig_rax == 322 { // execveat
		// The open totals file names the address space it was opened on.
		trace.resident.forget(trace.pid)
	}
	switch regs.Orig_rax {
	case syscall.SYS_CLONE, syscall.SYS_FORK, syscall.SYS_VFORK,
		syscall.SYS_MLOCK, syscall.SYS_MLOCKALL, 325, 435: // mlock2, clone3
		// A second thread or a future lock keeps both edges from here on.
		trace.simpleImage = false
	}
	if regs.Orig_rax == syscall.SYS_MMAP && !nativeRSSNonGrowingCallV10c(regs) {
		// An unproven mapping may have its own residency or locking rules.
		trace.simpleImage = false
	}
	if checkpoint && trace.simpleImage && nativeRSSNonGrowingCallV10c(regs) &&
		trace.redundantStop(regs, seccompStop) {
		// The kernel proves a return that cannot have grown the resident
		// set past its measured entry, or an entry that cannot change it.
		// Neither sample can exceed the kept ones. The exact observer
		// drops the same samples on the same evidence.
		checkpoint = false
	}
	if checkpoint {
		trace.sampleRSS()
	}
}

func (trace *globalNativeTraceStateV7) redundantStop(
	regs syscall.PtraceRegs, seccompStop bool,
) bool {
	var report nativeRSSStopReportV10c
	report.read(trace.pid)
	if !seccompStop {
		return report.redundant(trace.t, trace.pid, regs, trace.simpleImage)
	}
	// At the filter's stop the kernel reports the call as
	// PTRACE_SYSCALL_INFO_SECCOMP = 3: the number and the six arguments of an
	// entry report, then the filter's 4-byte value, 84 bytes in all. The entry
	// proof reads only the part the two reports share.
	if report.errno != 0 || report.size < 84 || report.info.Op != 3 {
		return false // Unknown evidence never skips a sample.
	}
	report.info.Op = 1
	return nativeRSSProvenResidentNeutralEntryV10c(regs, report.info, report.size, trace.simpleImage)
}

// sampleRoot reads the provider's process counters at a stop. Until the root is
// found it looks for it. sampled reports that an authenticated root was read.
// decreased reports that births or releases fell below the last sample, which
// is then kept.
func (trace *globalNativeTraceStateV7) sampleRoot() (sampled, decreased bool) {
	if trace.root == 0 {
		trace.root = findGlobalNativeRootV7(trace.t, trace.pid, trace.mem)
	}
	data := trace.data
	if trace.root == 0 || !globalNativeRootReadV7(trace.pid, trace.mem, trace.root, data) ||
		!globalNativeRootAuthenticatedV7(data) {
		return false, false
	}
	counter := func(id runtimeabi.MemoryTelemetryV4CounterID) uint64 {
		offset := globalNativeRootCounterOffsetV7(id)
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
	last := trace.result.last
	if next.births < last.births || next.releases < last.releases {
		return true, true
	}
	trace.result.last, trace.result.seen = next, true
	return true, false
}

// globalNativeRootCounterOffsetV7 is the offset of a telemetry counter in the root.
func globalNativeRootCounterOffsetV7(id runtimeabi.MemoryTelemetryV4CounterID) int {
	return 456 + (int(id)-1)*8
}

// globalNativeSyscallTraceV7 stops the subject at both edges of every syscall
// and reads the counters at each stop.
func globalNativeSyscallTraceV7(t *testing.T, path string, wantRSS bool) globalNativeTraceResultV7 {
	t.Helper()
	return runGlobalNativeSyscallTraceV7(t, path, wantRSS, nil)
}

type globalNativeCombinedTraceV7 struct {
	island *islandTraceStateV2
}

func runGlobalNativeSyscallTraceV7(t *testing.T, path string, wantRSS bool,
	combined *globalNativeCombinedTraceV7,
) globalNativeTraceResultV7 {
	t.Helper()
	child, err := startGlobalNativeTraceV7(t, path)
	if err != nil {
		t.Fatal(err)
	}
	defer child.stop()
	pid := child.process.Pid
	var status syscall.WaitStatus
	if _, err := syscall.Wait4(pid, &status, 0, nil); err != nil {
		t.Fatal(err)
	}
	if !status.Stopped() || status.StopSignal() != syscall.SIGTRAP {
		t.Fatalf("global trace did not stop at exec: %v", status)
	}
	if err := syscall.PtraceSetOptions(pid, syscall.PTRACE_O_TRACESYSGOOD); err != nil {
		t.Fatal(err)
	}
	trace := observeGlobalNativeSubjectV7(t, pid, wantRSS)
	defer trace.close()
	// Long RSS runs can take hundreds of thousands of ptrace stops. Allow
	// progress to extend the watchdog, but bound even a busy syscall loop.
	var stops int
	limit := time.Now().Add(5 * time.Minute)
	signal := 0
	for {
		if err := syscall.PtraceSyscall(pid, signal); err != nil {
			t.Fatal(err)
		}
		if _, err := syscall.Wait4(pid, &status, 0, nil); err != nil {
			t.Fatal(err)
		}
		if status.Exited() || status.Signaled() {
			child.finished = true
			trace.result.exit = status.ExitStatus()
			if status.Signaled() {
				trace.result.exit = -int(status.Signal())
			}
			break
		}
		syscallStop := status.StopSignal() == syscall.Signal(int(syscall.SIGTRAP)|0x80)
		signal = 0
		if !syscallStop {
			if wantRSS {
				// A signal stop may follow an exec this trace did not see as a syscall.
				trace.resident.forget(pid)
				trace.sampleRSS()
			}
			if status.StopSignal() != syscall.SIGSTOP && status.StopSignal() != syscall.SIGTRAP {
				signal = int(status.StopSignal())
			}
			continue
		}
		if wantRSS {
			var regs syscall.PtraceRegs
			if err := syscall.PtraceGetRegs(pid, &regs); err != nil {
				t.Fatalf("global trace registers: %v", err)
			}
			if combined != nil {
				// A release fixture is one image on one thread. Reject a
				// change of topology before there is any unobserved execution.
				switch regs.Orig_rax {
				case syscall.SYS_EXECVE, syscall.SYS_CLONE, syscall.SYS_FORK,
					syscall.SYS_VFORK, 322, 435: // execveat, clone3
					t.Fatalf("combined release and RSS trace cannot follow syscall %d",
						regs.Orig_rax)
				}
				if combined.island != nil {
					combined.island.observe(t, pid, regs)
				}
			}
			trace.sampleSyscallRSS(regs, false)
		}
		stops++
		if stops%4096 == 0 {
			if remaining := time.Until(limit); remaining > 0 {
				child.timer.Reset(min(30*time.Second, remaining))
			}
		}
		if _, decreased := trace.sampleRoot(); decreased {
			t.Fatal("provider process counters decreased during the trace")
		}
	}
	trace.result.out, trace.result.errorOut = child.output(t)
	return trace.result
}

// globalNativeRootReadV7 reads the whole root of the stopped child at address
// root into data. One process_vm_readv call copies it straight from the child's
// pages, without the bounce page and second copy of a /proc/<pid>/mem read. Only
// a call that returns the whole root is accepted. In every other case the read
// through mem decides, as it did before this fast path existed.
func globalNativeRootReadV7(pid int, mem *os.File, root uint64, data []byte) bool {
	type span struct{ base, length uintptr }
	local := span{uintptr(unsafe.Pointer(unsafe.SliceData(data))), uintptr(len(data))}
	remote := span{uintptr(root), uintptr(len(data))}
	const processVMReadv = 310 // amd64; the frozen syscall package has no name for it
	count, _, errno := syscall.Syscall6(processVMReadv, uintptr(pid),
		uintptr(unsafe.Pointer(&local)), 1, uintptr(unsafe.Pointer(&remote)), 1, 0)
	runtime.KeepAlive(data)
	if errno == 0 && count == uintptr(len(data)) {
		return true
	}
	read, err := mem.ReadAt(data, int64(root))
	return err == nil && read == len(data)
}

func globalNativeRootAuthenticatedV7(data []byte) bool {
	if len(data) != 16_384 || binary.LittleEndian.Uint32(data[:4]) != 2 ||
		binary.LittleEndian.Uint32(data[4:8]) != 16_384 ||
		binary.LittleEndian.Uint64(data[16:24]) == 0 ||
		binary.LittleEndian.Uint64(data[120:128]) == 0 {
		return false
	}
	want := globalNativeRootDigestsV7()
	return bytes.Equal(data[24:56], want.provider[:]) &&
		bytes.Equal(data[11864:11896], want.layout[:])
}

// globalNativeRootDigestsV7 holds the two digests an authenticated root must
// carry. Both are pure functions of this binary's contract tables, and a trace
// checks the root at every syscall stop, so they are computed once per process.
var globalNativeRootDigestsV7 = sync.OnceValue(func() (want struct{ provider, layout [32]byte }) {
	want.provider = runtimeabi.MemoryRuntimeV2FullProviderDigest()
	want.layout = runtimeabi.MemoryRuntimeProcessRootLayoutDigest()
	return want
})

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
