//go:build linux && amd64

package testkit

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

// NativeResidentV10c contains page-table resident totals, in KiB.
type NativeResidentV10c struct {
	RSS, PSS, AnonHuge int64
}

// NativeResidentPeakV10c reports only the executable's post-exec address space.
type NativeResidentPeakV10c struct {
	NativeResidentV10c
	Samples        int
	Stdout, Stderr []byte
	terminal       nativeExactTerminalV10c
}

func nativeSmapsASCIISpaceV10c(ch byte) bool {
	return ch == ' ' || ch >= '\t' && ch <= '\r'
}

// Keep the ASCII proc format allocation-free. The fallback retains Fields'
// Unicode whitespace rules for unusual mapping names and parser fixtures.
func nativeSmapsFieldsV10c(line string) ([5]string, int) {
	var fields [5]string
	count := 0
	for at := 0; at < len(line); {
		if line[at] >= 0x80 {
			all := strings.Fields(line)
			copy(fields[:], all)
			return fields, len(all)
		}
		if nativeSmapsASCIISpaceV10c(line[at]) {
			at++
			continue
		}
		start := at
		for at < len(line) && !nativeSmapsASCIISpaceV10c(line[at]) {
			if line[at] >= 0x80 {
				all := strings.Fields(line)
				copy(fields[:], all)
				return fields, len(all)
			}
			at++
		}
		if count < len(fields) {
			fields[count] = line[start:at]
		}
		count++
	}
	return fields, count
}

// The first ASCII field alone identifies unused lines. A non-ASCII byte
// before its boundary needs the original Unicode field rules.
func nativeSmapsMaybeResidentLineV10c(line string) bool {
	start := 0
	for start < len(line) && nativeSmapsASCIISpaceV10c(line[start]) {
		start++
	}
	end := start
	for end < len(line) && !nativeSmapsASCIISpaceV10c(line[end]) {
		if line[end] >= 0x80 || line[end] == '-' {
			// Keep every possible mapping, including malformed ones.
			return true
		}
		end++
	}
	switch line[start:end] {
	case "Rss:", "Pss:", "AnonHugePages:":
		return true
	}
	return false
}

func parseNativeSmapsV10c(data string) (NativeResidentV10c, error) {
	var total NativeResidentV10c
	mappings, rssSeen, pssSeen, hugeSeen := 0, false, false, false
	var lastEnd uint64
	for data != "" {
		line, rest, _ := strings.Cut(data, "\n")
		data = rest
		if !nativeSmapsMaybeResidentLineV10c(line) {
			continue
		}
		fields, count := nativeSmapsFieldsV10c(line)
		if count == 0 {
			continue
		}
		first, last, rangeSeen := strings.Cut(fields[0], "-")
		if rangeSeen && !strings.Contains(last, "-") {
			start, startErr := strconv.ParseUint(first, 16, 64)
			end, endErr := strconv.ParseUint(last, 16, 64)
			if startErr != nil || endErr != nil || end <= start || count < 5 {
				return total, fmt.Errorf("native smaps has an invalid mapping")
			}
			if mappings != 0 && start < lastEnd {
				return total, fmt.Errorf("native smaps mappings overlap or repeat")
			}
			lastEnd = end
			if mappings != 0 && (!rssSeen || !pssSeen) {
				return total, fmt.Errorf("native smaps mapping lacks Rss or Pss")
			}
			mappings++
			rssSeen, pssSeen = false, false
			hugeSeen = false
			continue
		}
		var target *int64
		switch fields[0] {
		case "Rss:":
			if rssSeen {
				return total, fmt.Errorf("native smaps has duplicate Rss")
			}
			rssSeen, target = true, &total.RSS
		case "Pss:":
			if pssSeen {
				return total, fmt.Errorf("native smaps has duplicate Pss")
			}
			pssSeen, target = true, &total.PSS
		case "AnonHugePages:":
			if hugeSeen {
				return total, fmt.Errorf("native smaps has duplicate AnonHugePages")
			}
			hugeSeen = true
			target = &total.AnonHuge
		default:
			continue
		}
		if mappings == 0 || count != 3 || fields[2] != "kB" {
			return total, fmt.Errorf("native smaps has invalid resident fields or units")
		}
		value, err := strconv.ParseInt(fields[1], 10, 64)
		if err != nil || value < 0 || *target > math.MaxInt64-value {
			return total, fmt.Errorf("native smaps has an invalid resident value")
		}
		*target += value
	}
	if mappings == 0 || !rssSeen || !pssSeen {
		return total, fmt.Errorf("native smaps lacks complete resident totals")
	}
	return total, nil
}

// Each trace owns its proc files and read buffer. Start each positional read
// at zero so seq_file recomputes totals at the same stopped checkpoint.
// Linux smaps_rollup uses single_open, so a short read into our buffer that
// matches the complete learned record needs no second syscall to confirm EOF.
// Unrecognized records and the multi-record smaps fallback still read to EOF.
type nativeResidentReaderV10c struct {
	files  map[int]nativeResidentFileV10c
	buffer []byte
	layout nativeRollupLayoutV10c
}

type nativeResidentFileV10c struct {
	file   *os.File
	rollup bool
}

func (reader *nativeResidentReaderV10c) forget(pid int) {
	if proc := reader.files[pid]; proc.file != nil {
		_ = proc.file.Close()
		delete(reader.files, pid)
	}
}

func (reader *nativeResidentReaderV10c) close() {
	for pid := range reader.files {
		reader.forget(pid)
	}
}

func (reader *nativeResidentReaderV10c) snapshot(t *testing.T, pid int) NativeResidentV10c {
	if reader.files == nil {
		reader.files = make(map[int]nativeResidentFileV10c)
	}
	proc := reader.files[pid]
	if proc.file == nil {
		var err error
		proc.file, err = os.Open(fmt.Sprintf("/proc/%d/smaps_rollup", pid))
		proc.rollup = err == nil
		if os.IsNotExist(err) {
			proc.file, err = os.Open(fmt.Sprintf("/proc/%d/smaps", pid))
		}
		if err != nil {
			t.Helper()
			t.Fatal(err)
		}
		reader.files[pid] = proc
	}
	data := reader.buffer[:0]
	for {
		if len(data) == cap(data) {
			next := make([]byte, len(data), max(4096, cap(data)*2))
			copy(next, data)
			data = next
		}
		n, err := syscall.Pread(int(proc.file.Fd()), data[len(data):cap(data)], int64(len(data)))
		if err == syscall.EINTR {
			continue
		}
		if err != nil {
			t.Helper()
			t.Fatal(err)
		}
		if n == 0 {
			break
		}
		data = data[:len(data)+n]
		if proc.rollup && len(data) == n && n < cap(data) {
			text := unsafe.String(unsafe.SliceData(data), n)
			if total, ok := reader.layout.parse(text); ok {
				reader.buffer = data[:0]
				return total
			}
		}
	}
	reader.buffer = data[:0]
	// The parser returns only numeric totals and does not retain this string.
	// No other thread uses this trace's buffer before the next stopped sample.
	text := unsafe.String(unsafe.SliceData(data), len(data))
	if total, ok := reader.layout.parse(text); ok {
		return total
	}
	total, err := parseNativeSmapsV10c(text)
	if err != nil {
		t.Helper()
		t.Fatal(err)
	}
	reader.layout.learn(text)
	return total
}

// NativeResidentSnapshotV10c must be called while the native child is stopped.
// Rss is the bound's measure. Pss and AnonHugePages are separate diagnostics.
func NativeResidentSnapshotV10c(t *testing.T, pid int) NativeResidentV10c {
	t.Helper()
	// smaps_rollup is the kernel's page-table sum of all smaps mappings. It
	// avoids formatting every VMA at each stopped syscall; it is not VmRSS.
	data, err := os.ReadFile(fmt.Sprintf("/proc/%d/smaps_rollup", pid))
	if os.IsNotExist(err) {
		data, err = os.ReadFile(fmt.Sprintf("/proc/%d/smaps", pid))
	}
	if err != nil {
		t.Fatal(err)
	}
	total, err := parseNativeSmapsV10c(string(data))
	if err != nil {
		t.Fatal(err)
	}
	return total
}

type nativeRSSSyscallInfoV10c struct {
	Op       uint8
	Reserved uint8
	Flags    uint16
	Arch     uint32
	IP, SP   uint64
	Data     [8]uint64
}

func nativeRSSNonGrowingCallV10c(regs syscall.PtraceRegs) bool {
	switch regs.Orig_rax {
	case syscall.SYS_MUNMAP:
		return true
	case syscall.SYS_MADVISE:
		return regs.Rdx == syscall.MADV_DONTNEED
	case syscall.SYS_MPROTECT:
		return regs.Rdx == syscall.PROT_NONE || regs.Rdx == syscall.PROT_READ|syscall.PROT_WRITE
	case syscall.SYS_MMAP:
		// Anonymous private maps cannot fault pages without POPULATE, LOCKED,
		// HUGETLB or a previous MCL_FUTURE. MAP_FIXED may only remove pages.
		flags := regs.R10 == 0x22 || regs.R10 == 0x32
		fd := regs.R8 == ^uint64(0) || regs.R8 == 0xffffffff
		prot := regs.Rdx == syscall.PROT_NONE || regs.Rdx == syscall.PROT_READ|syscall.PROT_WRITE
		return flags && fd && prot && regs.R9 == 0
	}
	return false
}

func nativeRSSProvenNonGrowingExitV10c(regs syscall.PtraceRegs,
	info nativeRSSSyscallInfoV10c, size uintptr, simpleImage bool,
) bool {
	// Linux ptrace_syscall_info: EXIT=2, AUDIT_ARCH_X86_64=0xc000003e.
	// The complete exit payload occupies 33 bytes, including is_error.
	if !simpleImage || size < 33 || info.Op != 2 || info.Arch != 0xc000003e ||
		info.Data[0] != regs.Rax || byte(info.Data[1]) != 0 || !nativeRSSNonGrowingCallV10c(regs) {
		return false
	}
	if regs.Orig_rax == syscall.SYS_MMAP {
		return int64(regs.Rax) >= 0
	}
	return regs.Rax == 0
}

func nativeRSSProvenResidentNeutralEntryV10c(regs syscall.PtraceRegs,
	info nativeRSSSyscallInfoV10c, size uintptr, simpleImage bool,
) bool {
	if !simpleImage || size < 80 || info.Op != 1 || info.Arch != 0xc000003e ||
		!nativeRSSNonGrowingCallV10c(regs) {
		return false
	}
	// A non-fixed, non-populated anonymous map changes only virtual space.
	// PROT_NONE changes permission, not residency. Neither can hide growth
	// before the next discard, explicit stop or exit snapshot.
	neutral := regs.Orig_rax == syscall.SYS_MMAP && regs.R10 == 0x22 ||
		regs.Orig_rax == syscall.SYS_MPROTECT && regs.Rdx == syscall.PROT_NONE
	return neutral && info.Data[0] == regs.Orig_rax && info.Data[1] == regs.Rdi &&
		info.Data[2] == regs.Rsi && info.Data[3] == regs.Rdx && info.Data[4] == regs.R10 &&
		info.Data[5] == regs.R8 && info.Data[6] == regs.R9
}

// One wait event owns this report. The kernel record cannot change until the
// observer resumes the thread. A failed read remains retryable at this stop.
type nativeRSSStopReportV10c struct {
	info   nativeRSSSyscallInfoV10c
	size   uintptr
	errno  syscall.Errno
	loaded bool
}

func (r *nativeRSSStopReportV10c) read(pid int) {
	if r.loaded {
		return
	}
	r.info = nativeRSSSyscallInfoV10c{}
	const getSyscallInfo = 0x420e
	r.size, _, r.errno = syscall.Syscall6(syscall.SYS_PTRACE, getSyscallInfo,
		uintptr(pid), unsafe.Sizeof(r.info), uintptr(unsafe.Pointer(&r.info)), 0, 0)
	r.loaded = r.errno == 0
}

// A complete Linux seccomp event already contains the syscall number and all
// six arguments. It has no return value. Never use these inputs as independent
// register evidence to suppress a sample or to process a syscall exit.
func (r *nativeRSSStopReportV10c) entryInputs() (syscall.PtraceRegs, bool) {
	if !r.loaded || r.errno != 0 || r.size < 84 || r.info.Op != 3 || r.info.Arch != 0xc000003e {
		return syscall.PtraceRegs{}, false
	}
	a := &r.info.Data
	return syscall.PtraceRegs{Orig_rax: a[0], Rdi: a[1], Rsi: a[2], Rdx: a[3],
		R10: a[4], R8: a[5], R9: a[6]}, true
}

func (r *nativeRSSStopReportV10c) redundant(
	t *testing.T, pid int, regs syscall.PtraceRegs, simpleImage bool,
) bool {
	if r.errno == syscall.EIO || r.errno == syscall.EINVAL {
		// Older kernels retain both samples. Unknown evidence never skips one.
		return false
	}
	if r.errno != 0 {
		t.Helper()
		t.Fatalf("native RSS syscall evidence for %d: %v", pid, r.errno)
	}
	return nativeRSSProvenNonGrowingExitV10c(regs, r.info, r.size, simpleImage) ||
		nativeRSSProvenResidentNeutralEntryV10c(regs, r.info, r.size, simpleImage)
}

// NativeRSSCheckpointV10c selects both syscall edges before storage can vanish.
// Explicit native checkpoints are also measured. No timer poll can miss a short
// allocate/touch/discard interval between these stopped checkpoints.
func NativeRSSCheckpointV10c(t *testing.T, pid int, status syscall.WaitStatus) bool {
	t.Helper()
	if status.StopSignal() != syscall.Signal(int(syscall.SIGTRAP)|0x80) {
		return true
	}
	var regs syscall.PtraceRegs
	if err := syscall.PtraceGetRegs(pid, &regs); err != nil {
		t.Fatalf("native RSS checkpoint registers for %d: %v", pid, err)
	}
	return nativeRSSMemorySyscallV10c(regs.Orig_rax)
}

// RequireNativeExactRSSV10c retains the caller's cap and deadline. A zero cap or
// deadline retains the old helper's uncapped or untimed behavior, respectively.
// The fresh child stops after exec, before its first native instruction.
func RequireNativeExactRSSV10c(t *testing.T, path string,
	virtualKiB int64, deadline time.Duration,
) NativeResidentPeakV10c {
	t.Helper()
	started := time.Now()
	peak, observed := requireNativeExactRSSV10c(t, path, virtualKiB, deadline, true)
	if !observed {
		if deadline > 0 {
			deadline -= time.Since(started)
			if deadline <= 0 {
				t.Fatal("native RSS deadline expired before observer fallback")
			}
		}
		peak, observed = requireNativeExactRSSV10c(t, path, virtualKiB, deadline, false)
		if !observed {
			t.Fatal("direct native RSS observer did not run")
		}
	}
	return peak
}

func requireNativeExactRSSV10c(t *testing.T, path string,
	virtualKiB int64, deadline time.Duration, filtered bool,
) (NativeResidentPeakV10c, bool) {
	t.Helper()
	if virtualKiB < 0 || virtualKiB > math.MaxInt64/1024 {
		t.Fatal("native RSS virtual limit out of range")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	dir := t.TempDir()
	stdin, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	defer stdin.Close()
	stdout, err := os.CreateTemp(dir, "native-stdout-")
	if err != nil {
		t.Fatal(err)
	}
	defer stdout.Close()
	stderr, err := os.CreateTemp(dir, "native-stderr-")
	if err != nil {
		t.Fatal(err)
	}
	defer stderr.Close()
	startPath := path
	argument := path
	var subjectFile os.FileInfo
	if filtered {
		path, err = filepath.Abs(path)
		if err != nil {
			t.Fatal(err)
		}
		path, err = filepath.EvalSymlinks(path)
		if err != nil {
			t.Fatal(err)
		}
		subjectFile, err = os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		startPath = nativeRSSFilterLauncherV10c(t, path, argument)
	}
	process, err := os.StartProcess(startPath, []string{startPath}, &os.ProcAttr{
		Env: os.Environ(), Files: []*os.File{stdin, stdout, stderr},
		Sys: &syscall.SysProcAttr{Ptrace: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer process.Release()
	finished := false
	var timedOut atomic.Bool
	tids := map[int]bool{process.Pid: true}
	pendingChildren := make(map[int]syscall.WaitStatus)
	creating := make(map[int]bool)
	threadGroups := map[int]int{process.Pid: process.Pid}
	groups := map[int]*os.Process{process.Pid: process}
	var groupMu sync.Mutex
	killGroups := func() {
		groupMu.Lock()
		defer groupMu.Unlock()
		for _, group := range groups {
			_ = group.Kill()
		}
	}
	defer func() {
		if !finished {
			for tid := range pendingChildren {
				// These auto-attached stops belong to this tracer's in-flight
				// creation. Cleanup does not admit them as observed subjects.
				_ = syscall.PtraceCont(tid, int(syscall.SIGKILL))
				tids[tid] = true
			}
			for tid := range tids {
				// A failure may have consumed an EXIT stop before it could resume.
				// Release every owned ptrace stop before draining terminal waits.
				_ = syscall.PtraceCont(tid, int(syscall.SIGKILL))
			}
			killGroups()
			for len(tids) != 0 {
				var status syscall.WaitStatus
				tid, err := syscall.Wait4(-1, &status, syscall.WALL|syscall.WNOTHREAD, nil)
				if err == syscall.EINTR {
					continue
				}
				if err != nil {
					break
				}
				if status.Exited() || status.Signaled() {
					delete(tids, tid)
				} else if status.Stopped() {
					// Drain exit-event stops so a failed trace cannot leave a child.
					_ = syscall.PtraceCont(tid, int(syscall.SIGKILL))
				}
			}
		}
		for _, group := range groups {
			if group != process {
				_ = group.Release()
			}
		}
	}()
	var timer *time.Timer
	if deadline != 0 {
		timer = time.AfterFunc(deadline, func() {
			timedOut.Store(true)
			killGroups()
		})
		defer timer.Stop()
	}
	var status syscall.WaitStatus
	if _, err := syscall.Wait4(process.Pid, &status, 0, nil); err != nil {
		t.Fatal(err)
	}
	if !status.Stopped() || status.StopSignal() != syscall.SIGTRAP {
		t.Fatalf("native RSS child did not stop after exec: %v", status)
	}
	applyCap := func() {
		if virtualKiB == 0 {
			return
		}
		limit := syscall.Rlimit{Cur: uint64(virtualKiB * 1024), Max: uint64(virtualKiB * 1024)}
		_, _, errno := syscall.Syscall6(syscall.SYS_PRLIMIT64, uintptr(process.Pid),
			syscall.RLIMIT_AS, uintptr(unsafe.Pointer(&limit)), 0, 0, 0)
		if errno != 0 {
			t.Fatal(errno)
		}
	}
	const exitKill = 0x00100000
	const traceSeccomp = 0x80
	options := syscall.PTRACE_O_TRACESYSGOOD | syscall.PTRACE_O_TRACECLONE |
		syscall.PTRACE_O_TRACEEXIT | exitKill
	if filtered {
		options |= syscall.PTRACE_O_TRACEEXEC | traceSeccomp |
			syscall.PTRACE_O_TRACEFORK | syscall.PTRACE_O_TRACEVFORK
	}
	if err := syscall.PtraceSetOptions(process.Pid, options); err != nil {
		t.Fatal(err)
	}
	var peak NativeResidentPeakV10c
	var reader nativeResidentReaderV10c
	defer reader.close()
	sample := func(tid int) {
		next := reader.snapshot(t, tid)
		peak.RSS = max(peak.RSS, next.RSS)
		peak.PSS = max(peak.PSS, next.PSS)
		peak.AnonHuge = max(peak.AnonHuge, next.AnonHuge)
		peak.Samples++
	}
	subjectStarted, fast := !filtered, filtered
	if subjectStarted {
		applyCap()
		sample(process.Pid)
	}
	resume := func(tid, signal int, syscallExit bool) error {
		if !subjectStarted || fast && !syscallExit {
			return syscall.PtraceCont(tid, signal)
		}
		return syscall.PtraceSyscall(tid, signal)
	}
	if err := resume(process.Pid, 0, false); err != nil {
		t.Fatal(err)
	}
	exit := -1
	exited := false
	exitingGroups := make(map[int]bool)
	simpleImage := true
	type queuedStop struct {
		tid    int
		status syscall.WaitStatus
	}
	var queued []queuedStop
	recordTerminal := func(tid int, terminal syscall.WaitStatus) {
		reader.forget(tid)
		delete(tids, tid)
		groupID := threadGroups[tid]
		delete(threadGroups, tid)
		groupLive := false
		for _, otherGroup := range threadGroups {
			groupLive = groupLive || otherGroup == groupID
		}
		if !groupLive {
			delete(exitingGroups, groupID)
			groupMu.Lock()
			group := groups[groupID]
			delete(groups, groupID)
			groupMu.Unlock()
			if group != nil && group != process {
				_ = group.Release()
			}
		}
		if tid == process.Pid {
			exited = terminal.Exited()
			exit = terminal.ExitStatus()
			if terminal.Signaled() {
				exit = -int(terminal.Signal())
			}
		}
	}
	for len(tids) != 0 {
		var tid int
		var err error
		if len(queued) != 0 {
			tid, status = queued[0].tid, queued[0].status
			queued = queued[1:]
		} else {
			tid, err = syscall.Wait4(-1, &status, syscall.WALL|syscall.WNOTHREAD, nil)
		}
		if err == syscall.EINTR {
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		if !tids[tid] {
			if status.Stopped() && status.StopSignal() == syscall.SIGSTOP && len(creating) != 0 {
				if _, duplicate := pendingChildren[tid]; duplicate {
					t.Fatalf("duplicate unbound native RSS child stop: %d", tid)
				}
				// Linux can report the child's initial stop before the parent's
				// creation event. Keep it stopped until that event binds its PID.
				pendingChildren[tid] = status
				continue
			}
			t.Fatalf("native RSS received a wait event for untracked thread %d", tid)
		}
		if status.Exited() || status.Signaled() {
			recordTerminal(tid, status)
			continue
		}
		if !status.Stopped() {
			t.Fatalf("unexpected native RSS wait status: %v", status)
		}
		if status.TrapCause() == syscall.PTRACE_EVENT_CLONE ||
			status.TrapCause() == syscall.PTRACE_EVENT_FORK ||
			status.TrapCause() == syscall.PTRACE_EVENT_VFORK {
			child, err := syscall.PtraceGetEventMsg(tid)
			if err != nil {
				t.Fatal(err)
			}
			tids[int(child)] = true
			delete(creating, tid)
			if childStatus, pending := pendingChildren[int(child)]; pending {
				queued = append(queued, queuedStop{int(child), childStatus})
				delete(pendingChildren, int(child))
			}
			statusData, err := os.ReadFile(fmt.Sprintf("/proc/%d/status", child))
			if err != nil {
				t.Fatal(err)
			}
			groupID := 0
			for _, line := range strings.Split(string(statusData), "\n") {
				if strings.HasPrefix(line, "Tgid:") {
					groupID, err = strconv.Atoi(strings.TrimSpace(strings.TrimPrefix(line, "Tgid:")))
					if err != nil || groupID <= 0 {
						t.Fatal("native RSS child lacks a valid thread group")
					}
				}
			}
			if groupID == 0 {
				t.Fatal("native RSS child lacks a thread group")
			}
			threadGroups[int(child)] = groupID
			groupMu.Lock()
			if groups[groupID] == nil {
				group, findErr := os.FindProcess(groupID)
				if findErr != nil {
					groupMu.Unlock()
					t.Fatal(findErr)
				}
				groups[groupID] = group
			}
			groupMu.Unlock()
		}
		const seccompEvent = 7
		if filtered && status.TrapCause() == syscall.PTRACE_EVENT_EXEC {
			reader.forget(tid)
			if !subjectStarted {
				actual, err := os.Stat(fmt.Sprintf("/proc/%d/exe", tid))
				if err != nil || !os.SameFile(subjectFile, actual) {
					t.Fatalf("native RSS exec did not load its original subject: %v", err)
				}
				subjectStarted = true
				applyCap()
			}
		}
		if tid == process.Pid && subjectStarted && status.TrapCause() == syscall.PTRACE_EVENT_EXIT &&
			os.Getenv("TETRA_MEMORY_SOAK_CALIBRATE") == "1" {
			hwm, err := nativeVmHWMV19(tid)
			if err != nil {
				t.Fatalf("calibration VmHWM: %v", err)
			}
			t.Logf("calibration VmHWM=%d KiB exact_peak=%d KiB", hwm, peak.RSS)
		}
		groupID := threadGroups[tid]
		groupExit := exitingGroups[groupID]
		checkpoint, exiting, syscallExit := subjectStarted && !groupExit, false, false
		syscallStop := status.StopSignal() == syscall.Signal(int(syscall.SIGTRAP)|0x80) ||
			status.TrapCause() == seccompEvent
		if subjectStarted && !groupExit && syscallStop {
			var regs syscall.PtraceRegs
			var report nativeRSSStopReportV10c
			eventInputs := false
			if fast && status.TrapCause() == seccompEvent {
				report.read(tid)
				regs, eventInputs = report.entryInputs()
			}
			if !eventInputs {
				if err := syscall.PtraceGetRegs(tid, &regs); err != nil {
					t.Fatalf("native RSS syscall registers for %d: %v", tid, err)
				}
			}
			checkpoint = nativeRSSMemorySyscallV10c(regs.Orig_rax)
			exiting = regs.Orig_rax == syscall.SYS_EXIT_GROUP
			switch regs.Orig_rax {
			case syscall.SYS_CLONE, syscall.SYS_FORK, syscall.SYS_VFORK, 435:
				report.read(tid)
				if report.errno == 0 && report.info.Arch == 0xc000003e {
					if report.info.Op == 1 && report.size >= 80 || report.info.Op == 3 && report.size >= 84 {
						creating[tid] = true
					} else if report.info.Op == 2 && report.size >= 33 {
						delete(creating, tid)
					}
				}
			}
			if fast {
				report.read(tid)
				if status.TrapCause() == seccompEvent {
					if report.errno != 0 || report.size < 84 || report.info.Op != 3 {
						fast = false
					} else if report.info.Arch != 0xc000003e {
						t.Fatal("native RSS observer requires an x86-64 syscall ABI")
					}
					// Stop once more at this selected syscall's return, then
					// continue past unrelated calls without ptrace context switches.
					syscallExit = !exiting
				} else if report.errno != 0 || report.size < 33 || report.info.Op != 2 {
					// An older ordering retains the complete per-syscall path.
					fast = false
				}
			}
			switch regs.Orig_rax {
			case syscall.SYS_CLONE, syscall.SYS_FORK, syscall.SYS_VFORK,
				syscall.SYS_MLOCK, syscall.SYS_MLOCKALL, 325, 435: // mlock2, clone3
				// Any creation or future-lock attempt keeps both edges thereafter.
				if simpleImage {
					t.Logf("native RSS retains all checkpoints after syscall %d", regs.Orig_rax)
				}
				simpleImage = false
				// Concurrent subjects retain the existing full trace, including
				// both memory edges and every explicit thread stop.
			}
			if regs.Orig_rax == syscall.SYS_MMAP && !nativeRSSNonGrowingCallV10c(regs) {
				// An unproven mapping may have special residency or locking rules.
				if simpleImage {
					t.Logf("native RSS retains all checkpoints: mmap prot=%#x flags=%#x fd=%#x off=%#x",
						regs.Rdx, regs.R10, regs.R8, regs.R9)
				}
				simpleImage = false
			}
			if !eventInputs && checkpoint && simpleImage && len(tids) == 1 &&
				nativeRSSNonGrowingCallV10c(regs) {
				report.read(tid)
				// Keep every destructive entry and every edge without proof.
				checkpoint = !report.redundant(t, tid, regs, simpleImage)
			}
		}
		if checkpoint {
			sample(tid)
		}
		// The final sample precedes exit_group. It never returns to user code.
		// Drain its sibling exit events without reading already-dead registers.
		if exiting {
			exitingGroups[groupID] = true
			groupExit = true
		}
		signal := 0
		if status.StopSignal() != syscall.Signal(int(syscall.SIGTRAP)|0x80) &&
			status.StopSignal() != syscall.SIGSTOP && status.StopSignal() != syscall.SIGTRAP {
			signal = int(status.StopSignal())
		}
		if err := resume(tid, signal, syscallExit); err != nil {
			if err == syscall.ESRCH && groupExit {
				// exit_group can terminate a sibling after its stop was queued.
				// Accept only a real terminal wait result, never a lost live stop.
				var terminal syscall.WaitStatus
				seenExitEvent := false
				for {
					_, waitErr := syscall.Wait4(tid, &terminal, syscall.WALL, nil)
					if waitErr == syscall.EINTR {
						continue
					}
					if waitErr == nil && terminal.Stopped() &&
						terminal.TrapCause() == syscall.PTRACE_EVENT_EXIT && !seenExitEvent {
						// The kernel can queue EXIT before delivering the terminal
						// group-exit wait. It is not a terminal receipt by itself.
						seenExitEvent = true
						resumeErr := syscall.PtraceCont(tid, 0)
						if resumeErr != nil && resumeErr != syscall.ESRCH {
							t.Fatalf("native RSS exit-event resume for %d: %v", tid, resumeErr)
						}
						continue
					}
					if waitErr != nil || (!terminal.Exited() && !terminal.Signaled()) {
						t.Fatalf("native RSS exit-group reap for %d: status=%v error=%v",
							tid, terminal, waitErr)
					}
					break
				}
				recordTerminal(tid, terminal)
				continue
			}
			t.Fatalf("native RSS resume for %d: %v", tid, err)
		}
	}
	if len(pendingChildren) != 0 {
		t.Fatal("native RSS child stop lacks an authenticated parent creation event")
	}
	finished = true
	if timer != nil {
		timer.Stop()
	}
	if timedOut.Load() {
		t.Fatal("native RSS deadline expired")
	}
	peak.Stdout, err = readNativeOutput(stdout)
	if err != nil {
		t.Fatal(err)
	}
	peak.Stderr, err = readNativeOutput(stderr)
	if err != nil {
		t.Fatal(err)
	}
	if !subjectStarted && filtered && exit == 125 && len(peak.Stdout) == 0 &&
		string(peak.Stderr) == nativeRSSFilterUnavailableV10c {
		t.Log("native RSS filter unavailable; using the complete per-syscall observer")
		return peak, false
	}
	if !subjectStarted {
		t.Fatalf("native RSS observer did not exec its subject: exit=%d stderr=%q", exit, peak.Stderr)
	}
	if exit != 0 {
		t.Fatalf("isolated native run: exit=%d stdout=%q stderr=%q",
			exit, peak.Stdout, peak.Stderr)
	}
	if peak.Samples < 2 || peak.RSS <= 0 {
		t.Fatalf("native image had insufficient RSS samples: %d, peak=%d",
			peak.Samples, peak.RSS)
	}
	peak.terminal = nativeExactTerminalV10c{
		exited: exited, exitCode: exit, selectedPath: path, filteredSameFile: filtered,
	}
	t.Logf("exact native smaps Rss=%d Pss=%d AnonHugePages=%d KiB (%d samples)",
		peak.RSS, peak.PSS, peak.AnonHuge, peak.Samples)
	return peak, true
}
