//go:build linux && amd64

package testkit

import (
	"encoding/binary"
	"sync/atomic"
	"syscall"
	"testing"
	"unsafe"

	"tetra_language/compiler/internal/runtimeabi"
)

// A watched trace follows the same run as the syscall trace with far fewer
// stops. The syscall trace stops the subject at both edges of every syscall to
// read two counters that only the subject's own instructions change. The
// watched trace asks the processor for a stop at every write to those two
// counters, and a syscall filter lets the calls that cannot touch the counters
// run without a stop.
//
// The watched trace never fails a test and never passes a run it does not
// understand in full. It declines at the first event outside the short list
// below, and the caller then traces a fresh run at every syscall. So the
// syscall trace still decides every run the watched trace does not accept.
//
// A run the watched trace accepts is one the syscall trace accepts with the
// same counters and the same resident peak:
//
//   - The subject has one thread, receives no signal and starts no process, so
//     only its own instructions and its own syscalls write its memory.
//   - Every write of an instruction to either counter stops the subject right
//     after the write, and the counters are read there. A counter that differs
//     at a syscall stop from the stop before it was changed without a write
//     stop, and the trace declines. So the trace sees each value the counters
//     take, in order, and no syscall trace can see a decrease it did not see.
//   - A call the filter lets through writes or remaps only memory at or above
//     globalNativeWatchFloorV7, and the root lies below it. A trace that
//     measures the resident set lets through only a read of the thread pointer,
//     a call the syscall trace does not measure either.
//   - Every other call stops at both edges, as in the syscall trace, and is
//     measured by the same code.
//   - The syscall trace keeps the counters of the last syscall stop that shows
//     an authentic root. The watched trace requires an authentic root at every
//     stop, so that stop is the entry of the exit call. A subject may instead
//     unmap its root before it exits. The trace follows that only when the root
//     is authentic at one syscall edge and gone at the next, with both edges
//     stopped. From there it stops at every syscall edge, like the syscall
//     trace, and declines if the root comes back.
//
// A write stop costs as much as a syscall stop, so a subject that writes the
// counters more often than it makes unreported calls runs slower when watched.
// The trace therefore counts both from time to time and declines when it would
// not save a quarter of the stops. It counts while the subject stops at every
// syscall edge, so the count itself is a stretch of the syscall trace.

// globalNativeWatchFloorV7 is the lowest address a call may name to run without
// a stop. Stacks and kernel-placed mappings lie above it, images below it.
const globalNativeWatchFloorV7 = uint64(0x7000) << 32

// globalNativeWatchNoGainV7 is the reason of a watched trace that declined
// because it would stop the subject about as often as the syscall trace.
const globalNativeWatchNoGainV7 = "a free run would not save a quarter of the stops"

// globalNativeWatchUnavailableV7 is set once this host has refused a part of the
// watched trace. Later traces then go straight to the syscall trace.
var globalNativeWatchUnavailableV7 atomic.Bool

const (
	globalNativeSeccompStopV7 = 7 // PTRACE_EVENT_SECCOMP
	globalNativeArchPrctlV7   = 158
	globalNativeGettidV7      = 186
	globalNativeClockGetV7    = 228
	globalNativeExitGroupV7   = 231
)

// globalNativeWatchFilterV7 returns the seccomp program of a watched trace.
// Every call reports to the tracer except the ones proven here, from their
// arguments alone, to leave everything below the floor as it is.
func globalNativeWatchFilterV7(wantRSS bool) []byte {
	const (
		report = 0x7ff00000 // SECCOMP_RET_TRACE
		allow  = 0x7fff0000 // SECCOMP_RET_ALLOW
	)
	instruction := func(code uint16, jt, jf byte, value uint32) []byte {
		var bytes [8]byte
		binary.LittleEndian.PutUint16(bytes[:], code)
		bytes[2], bytes[3] = jt, jf
		binary.LittleEndian.PutUint32(bytes[4:], value)
		return bytes[:]
	}
	// seccomp_data holds each 64-bit argument as two 32-bit words from byte 16.
	low := func(argument int) uint32 { return uint32(16 + 8*argument) }
	high := func(argument int) uint32 { return uint32(20 + 8*argument) }
	// Each check loads one word and reports the call unless the word passes.
	check := func(jump uint16, word, value uint32) []byte {
		out := instruction(0x20, 0, 0, word) // LD word
		out = append(out, instruction(jump, 1, 0, value)...)
		return append(out, instruction(0x06, 0, 0, report)...)
	}
	equals := func(word, value uint32) []byte { return check(0x15, word, value) } // JEQ
	// A 64-bit value whose high word reaches the floor's lies at or above it.
	aboveFloor := func(argument int) []byte {
		return check(0x35, high(argument), uint32(globalNativeWatchFloorV7>>32)) // JGE
	}
	// The range of a call starts above the floor and is shorter than 4 GiB.
	rangeAboveFloor := [][]byte{aboveFloor(0), equals(high(1), 0)}
	program := instruction(0x20, 0, 0, 4)                             // LD seccomp_data.arch
	program = append(program, instruction(0x15, 1, 0, 0xc000003e)...) // JEQ AUDIT_ARCH_X86_64
	program = append(program, instruction(0x06, 0, 0, report)...)
	call := func(number uint32, checks ...[]byte) {
		var body []byte
		for _, next := range checks {
			body = append(body, next...)
		}
		body = append(body, instruction(0x06, 0, 0, allow)...)
		program = append(program, instruction(0x20, 0, 0, 0)...) // LD seccomp_data.nr
		program = append(program, instruction(0x15, 0, byte(len(body)/8), number)...)
		program = append(program, body...)
	}
	// arch_prctl(ARCH_GET_FS, address) stores the thread pointer at address.
	call(globalNativeArchPrctlV7, equals(low(0), 0x1003), equals(high(0), 0), aboveFloor(1))
	if !wantRSS {
		call(syscall.SYS_MPROTECT, rangeAboveFloor...)
		call(syscall.SYS_MUNMAP, rangeAboveFloor...)
		call(syscall.SYS_MADVISE, append(rangeAboveFloor,
			equals(low(2), syscall.MADV_DONTNEED), equals(high(2), 0))...)
		// A private anonymous mapping without MAP_FIXED replaces no mapping.
		call(syscall.SYS_MMAP, equals(low(3), syscall.MAP_PRIVATE|syscall.MAP_ANONYMOUS),
			equals(high(3), 0))
	}
	return append(program, instruction(0x06, 0, 0, report)...)
}

// globalNativeWatchKnownCallV7 lists the reported calls a watched trace follows.
// None of them starts a thread or a process, replaces the image, shares memory
// with another process or lets the kernel write the subject's memory later.
func globalNativeWatchKnownCallV7(regs syscall.PtraceRegs) bool {
	switch regs.Orig_rax {
	case syscall.SYS_MMAP:
		return regs.R10&syscall.MAP_ANONYMOUS != 0
	case syscall.SYS_MPROTECT, syscall.SYS_MUNMAP, syscall.SYS_MADVISE,
		globalNativeGettidV7, globalNativeClockGetV7, syscall.SYS_EXIT, globalNativeExitGroupV7:
		return true
	case globalNativeArchPrctlV7:
		return regs.Rdi >= 0x1001 && regs.Rdi <= 0x1004 // set or get the FS or GS base
	}
	return false
}

// globalNativeWatchedTraceV7 traces one run of path. An empty declined means
// that the run ended by an exit call and that result holds what the syscall
// trace reads from such a run. Otherwise result means nothing.
func globalNativeWatchedTraceV7(t *testing.T, path string, wantRSS bool,
) (result globalNativeTraceResultV7, declined string) {
	t.Helper()
	if globalNativeWatchUnavailableV7.Load() {
		return result, "this host refused an earlier watched trace"
	}
	unavailable := func(reason string) (globalNativeTraceResultV7, string) {
		globalNativeWatchUnavailableV7.Store(true)
		return globalNativeTraceResultV7{}, reason
	}
	// The launcher installs the filter and executes path under the same name
	// and environment as a direct start.
	launcher := nativeRSSFilterLauncherWithProgramV7(t, path, path,
		globalNativeWatchFilterV7(wantRSS))
	child, err := startGlobalNativeTraceV7(t, launcher)
	if err != nil {
		return unavailable("the filter launcher did not start")
	}
	defer child.stop()
	pid := child.process.Pid
	var status syscall.WaitStatus
	// wait reports whether the child stopped. A child that ended is reaped.
	wait := func() bool {
		if _, err := syscall.Wait4(pid, &status, 0, nil); err != nil {
			return false
		}
		child.finished = status.Exited() || status.Signaled()
		return status.Stopped()
	}
	seccompStop := func() bool {
		return status.StopSignal() == syscall.SIGTRAP && status.TrapCause() == globalNativeSeccompStopV7
	}
	syscallStop := func() bool {
		return status.StopSignal() == syscall.Signal(int(syscall.SIGTRAP)|0x80)
	}
	if !wait() || status.StopSignal() != syscall.SIGTRAP {
		return result, "the filter launcher did not stop at its exec"
	}
	const (
		exitKill     = 0x00100000
		traceSeccomp = 0x80
	)
	if err := syscall.PtraceSetOptions(pid, syscall.PTRACE_O_TRACESYSGOOD|
		syscall.PTRACE_O_TRACEEXEC|traceSeccomp|exitKill); err != nil {
		return unavailable("the kernel refused the trace options")
	}
	// The launcher runs to its exec of the subject. The filter reports that
	// exec first, and the kernel then stops the subject in its new image.
	for {
		if err := syscall.PtraceCont(pid, 0); err != nil {
			return result, "the filter launcher did not resume"
		}
		if !wait() {
			if status.Exited() && status.ExitStatus() == 125 {
				return unavailable("the kernel refused the syscall filter")
			}
			return result, "the filter launcher ended without the subject"
		}
		if status.StopSignal() == syscall.SIGTRAP && status.TrapCause() == syscall.PTRACE_EVENT_EXEC {
			break
		}
		if !seccompStop() {
			return result, "the filter launcher stopped unexpectedly"
		}
	}
	trace := observeGlobalNativeSubjectV7(t, pid, wantRSS)
	defer trace.close()
	// Until the root is found the subject stops at every syscall edge, and each
	// stop is measured as the syscall trace measures it. The first stop is the
	// return of the launcher's exec, which a direct start never shows.
	var regs syscall.PtraceRegs
	// inside records that the last syscall stop was the entry of a call that
	// has not returned yet. Entry and return stops take turns.
	inside := false
	for returned := false; ; {
		if err := syscall.PtraceSyscall(pid, 0); err != nil {
			return result, "the subject did not resume"
		}
		if !wait() {
			return result, "the subject ended before its root was found"
		}
		if seccompStop() {
			continue // The syscall stop before it has measured this entry.
		}
		if !syscallStop() || syscall.PtraceGetRegs(pid, &regs) != nil {
			return result, "the subject stopped outside a syscall before its root was found"
		}
		if !returned {
			if regs.Orig_rax != syscall.SYS_EXECVE {
				return result, "the subject did not start at the return of its exec"
			}
			returned = true
			continue
		}
		if !globalNativeWatchKnownCallV7(regs) {
			return result, "the subject made a call outside the watched list"
		}
		inside = !inside
		trace.sampleSyscallRSS(regs, false)
		sampled, decreased := trace.sampleRoot()
		if decreased {
			return result, "a counter decreased"
		}
		if sampled {
			break
		}
	}
	// The processor now reports every write to the births and the releases
	// counter. Debug registers 0 and 1 hold the two addresses. The control
	// register enables both for this thread as 8-byte write watches.
	if trace.root+uint64(len(trace.data)) > globalNativeWatchFloorV7 {
		return result, "the root lies above the watch floor"
	}
	const debugRegisters = 848 // offsetof(struct user, u_debugreg)
	for _, register := range []struct{ index, value uint64 }{
		{0, trace.root + uint64(globalNativeRootCounterOffsetV7(
			runtimeabi.MemoryTelemetryV4CounterAllocSuccess))},
		{1, trace.root + uint64(globalNativeRootCounterOffsetV7(
			runtimeabi.MemoryTelemetryV4CounterFreeComplete))},
		{7, 0x00990005},
	} {
		if _, _, errno := syscall.Syscall6(syscall.SYS_PTRACE, syscall.PTRACE_POKEUSR,
			uintptr(pid), uintptr(debugRegisters+8*register.index), uintptr(register.value),
			0, 0); errno != 0 {
			return unavailable("the kernel refused a write watch")
		}
	}
	// From here a census and a free run take turns. In a census the subject
	// stops at every syscall edge, as in the syscall trace, and the trace counts
	// how often a free run of the same stretch stops: twice per reported call
	// and once per counter write. The trace declines unless that saves a
	// quarter of the stops. In a free run a reported call stops at the filter,
	// where its entry is measured, and once more at its return. A census and a
	// free run both end between two calls, so no reported call loses an edge.
	// Once the root is gone every syscall edge stops until the end.
	const (
		censusStops = 256   // stops of one census
		freeStops   = 16384 // stops of a free run between two censuses
	)
	var edges, reports, writes int // counts of the running census
	every, free := true, 0         // every syscall edge stops; stops left of the free run
	returning, exiting, gone := false, false, false
	var entered uint64
	// exact records that the stop before this one was a syscall edge and that
	// the subject has passed no syscall edge since. It was one when the root
	// was found.
	exact := true
	exitCall := func(number uint64) bool {
		return number == syscall.SYS_EXIT || number == globalNativeExitGroupV7
	}
	for {
		resume := syscall.PtraceCont
		if every || returning {
			resume = syscall.PtraceSyscall
		}
		if err := resume(pid, 0); err != nil {
			return result, "the subject did not resume"
		}
		if !wait() {
			if !status.Exited() || !exiting {
				return result, "the subject ended without an exit call"
			}
			trace.result.exit = status.ExitStatus()
			break
		}
		if every && seccompStop() {
			reports++
			continue // The syscall stop before it has measured this entry.
		}
		if exiting {
			return result, "the subject ran on after its exit call"
		}
		edge, writeStop := false, false
		switch {
		case syscallStop() && (every || returning):
			if syscall.PtraceGetRegs(pid, &regs) != nil || !globalNativeWatchKnownCallV7(regs) ||
				returning && regs.Orig_rax != entered {
				return result, "the subject made a call outside the watched list"
			}
			trace.sampleSyscallRSS(regs, false)
			// An exit call never returns, so a stop that names one is its entry.
			edge, returning, exiting = true, false, exitCall(regs.Orig_rax)
			inside = every && !inside
			edges++
		case seccompStop() && !returning:
			if syscall.PtraceGetRegs(pid, &regs) != nil || !globalNativeWatchKnownCallV7(regs) {
				return result, "the subject made a call outside the watched list"
			}
			trace.sampleSyscallRSS(regs, true)
			edge, returning, exiting = true, true, exitCall(regs.Orig_rax)
			entered = regs.Orig_rax
		case status.StopSignal() == syscall.SIGTRAP && status.TrapCause() == 0 && !returning && !gone:
			// siginfo starts with si_signo, si_errno and si_code.
			var information [128]byte
			const getSignalInformation, hardwareBreakpoint = 0x4202, 4 // TRAP_HWBKPT
			if _, _, errno := syscall.Syscall6(syscall.SYS_PTRACE, getSignalInformation,
				uintptr(pid), 0, uintptr(unsafe.Pointer(&information)), 0, 0); errno != 0 ||
				binary.LittleEndian.Uint32(information[8:]) != hardwareBreakpoint {
				return result, "the subject stopped at a trap that is not a write watch"
			}
			writeStop = true
			writes++
		default:
			return result, "the subject stopped outside the watched list"
		}
		last := trace.result.last
		sampled, decreased := trace.sampleRoot()
		next := trace.result.last
		switch {
		case gone && sampled:
			return result, "the root came back"
		case gone:
			continue
		case !sampled && edge && exact:
			// The root went away between two syscall edges that both stopped,
			// so the edge before this one showed the last authentic root to
			// the syscall trace as well.
			gone, every = true, true
			continue
		case !sampled:
			return result, "the root went away out of sight"
		case decreased:
			return result, "a counter decreased"
		case !writeStop && (next.births != last.births || next.releases != last.releases):
			// A counter changed and the processor did not report the write.
			return unavailable("a counter changed without a write stop")
		}
		if every && !inside && edges+writes >= censusStops {
			// The syscall trace stops at each of the edges of this stretch.
			if 4*(2*reports+writes) > 3*edges {
				return result, globalNativeWatchNoGainV7
			}
			every, free = false, freeStops
		} else if !every && !returning {
			if free--; free <= 0 {
				every, edges, reports, writes = true, 0, 0, 0
			}
		}
		exact = edge && (every || returning)
	}
	trace.result.out, trace.result.errorOut = child.output(t)
	return trace.result, ""
}
