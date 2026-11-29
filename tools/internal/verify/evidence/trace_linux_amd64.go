//go:build linux && amd64

package evidence

import (
	"debug/elf"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"

	"tetra_language/tools/internal/verify/maps"
)

const (
	traceExitKill = 0x00100000
	traceSeccomp  = 0x00000080
	eventSeccomp  = 7
	waitAll       = 0x40000000
	cloneThread   = 0x00010000
	cloneUntraced = 0x00800000
	sysClone3     = 435
	sysSeccomp    = 317
	sysExecveat   = 322
	sysSetns      = 308
	prSetVMA      = 0x53564d41
)

// Trace executes one already-built test binary under Linux ptrace. The tracer
// must be a dedicated process; its waits must not reap another component's child.
func Trace(argv []string, stdout, stderr io.Writer) (TraceReport, error) {
	return TraceWithOptions(argv, stdout, stderr, TraceOptions{Plain: true})
}

func TraceWithOptions(argv []string, stdout, stderr io.Writer,
	config TraceOptions) (TraceReport, error) {
	return traceWithOptions(argv, stdout, stderr, config, nil)
}

// The event hook lets tests exercise kernel event orders without changing the public API.
func traceWithOptions(argv []string, stdout, stderr io.Writer,
	config TraceOptions, eventHook func(traceWaitResult) bool) (TraceReport, error) {
	report := TraceReport{Schema: "tetra.verify.process-trace.v1", ExitCode: -1,
		Mode: "ptrace-syscall", ExcludedRoots: append([]string(nil), config.ExcludedRoots...)}
	if len(argv) == 0 || !filepathIsAbsolute(argv[0]) {
		return report, errors.New("trace requires an absolute test binary")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	options := syscall.PTRACE_O_TRACESYSGOOD | syscall.PTRACE_O_TRACECLONE |
		syscall.PTRACE_O_TRACEFORK | syscall.PTRACE_O_TRACEVFORK |
		syscall.PTRACE_O_TRACEEXEC | traceSeccomp | traceExitKill
	cmd, err := startSeized(argv, stdout, stderr, options, config.Plain)
	if err != nil {
		return report, err
	}
	defer cmd.Process.Release()
	root := cmd.Process.Pid
	known := map[int]bool{root: true}
	groups := map[int]int{root: root}
	detached := make(map[int]*detachedChild)
	deferred := make(map[int]syscall.WaitStatus)
	earlyExits := make(map[int]bool)
	complete := false
	done := make(chan struct{})
	var childWatchers sync.WaitGroup
	var waitFinished <-chan struct{}
	defer func() {
		close(done)
		if !complete {
			for _, child := range detached {
				_ = killDetached(child)
			}
			for pid := range known {
				_ = syscall.Kill(pid, syscall.SIGKILL)
			}
			for pid := range deferred {
				_ = syscall.Kill(pid, syscall.SIGKILL)
			}
		}
		childWatchers.Wait()
		if waitFinished != nil {
			<-waitFinished
		}
		for _, child := range detached {
			_ = child.pidfd.Close()
		}
	}()
	if err := syscall.PtraceSyscall(root, 0); err != nil {
		return report, err
	}
	waitRequests, waitResults, finished := traceWaitResults(done)
	waitFinished = finished
	childExits := make(chan detachedExit)
	free := make(map[int]*detachedChild)
	waitPending := false
	// A forked process that never execs can read without a separate test log.
	mustExec := make(map[int]bool)
	newborn := make(map[int]bool)
	pendingExec := make(map[int]bool)
	pendingPaths := make(map[int][]pathArgument)
	seenPaths := make(map[PathObservation]bool)
	type snapshotResult struct {
		value string
		err   error
		errno int
	}
	snapshots := make(map[string]snapshotResult)
	written, created := make(map[string]bool), make(map[string]bool)
	createdDirs := make(map[string]bool)
	scratchRoots := traceScratchRoots()
	createdFiles := make(map[string]os.FileInfo)
	var createdHandles []*os.File
	pinLimitReached := false
	defer func() {
		for _, handle := range createdHandles {
			_ = handle.Close()
		}
	}()
	var rootInfo os.FileInfo
	var rootDigest string
	var pathReasons []pathRefusal
	createdPath := func(path string) bool {
		for filepath.IsAbs(path) {
			if created[path] {
				return true
			}
			parent := filepath.Dir(path)
			if parent == path {
				break
			}
			path = parent
		}
		return false
	}
	dying := make(map[int]bool)
	waitExit := make(map[int]bool)
	launched, filtered, filterRunning := false, false, false
	recordPaths := func(pid int, paths []pathArgument, result int64) {
		if result >= 0 {
			var source, destination string
			for _, path := range paths {
				switch path.operation {
				case "create-file", "create-dir":
					createdInDirectory := hasCreatedDirectory(path.path, createdDirs)
					created[path.path] = true
					if path.operation == "create-dir" {
						createdDirs[path.path] = true
					}
					if path.operation == "create-file" && (path.exclusive || createdInDirectory) {
						if len(createdHandles) >= 8192 {
							pinLimitReached = true
						} else if info, handle := pinCreatedFile(pid, result, path.path); handle != nil {
							createdFiles[path.path] = info
							createdHandles = append(createdHandles, handle)
						}
					}
				case "rename-source":
					source = path.path
				case "rename-destination":
					destination = path.path
				}
			}
			if source != "" && destination != "" && createdPath(source) {
				created[destination] = true
			}
			if createdDirs[source] && destination != "" {
				createdDirs[destination] = true
			}
			if original := createdFiles[source]; original != nil && destination != "" {
				if info, err := os.Stat(destination); err == nil && os.SameFile(original, info) {
					createdFiles[destination] = info
				}
			}
		}
		items, reasons := tracePathResult(pid, paths, result)
		pathReasons = append(pathReasons, reasons...)
		for _, item := range items {
			if scratchRootSymlink(item, scratchRoots) {
				item.Operation = "symlink"
			} else if scratchRootObservation(item, scratchRoots) {
				continue
			}
			if maps.ExcludedPath(config.ImageRoot, item.Path, config.ExcludedRoots) {
				if len(detached) != 0 && item.Errno == 0 &&
					(item.Operation == "open" || item.Operation == "listing") &&
					!createdDirs[item.Path] && !hasCreatedDirectory(item.Path, createdDirs) &&
					!maps.ExcludedPath("", item.Path, nil) {
					report.InputReasons = appendTraceReason(report.InputReasons,
						"detached child may have written an input in excluded scratch")
				}
				continue
			}
			if item.Operation == "create-file" || item.Operation == "create-dir" ||
				item.Operation == "rename-source" || item.Operation == "rename-destination" {
				continue
			}
			if createdPath(item.Path) {
				continue
			}
			if item.Operation == "socket" {
				pathReasons = append(pathReasons,
					pathRefusal{item.Path, "named Unix socket path was used: " + item.Path})
				continue
			}
			if item.Operation == "xattr" {
				pathReasons = append(pathReasons,
					pathRefusal{item.Path, "extended attributes are not fingerprinted: " + item.Path})
				continue
			}
			if item.Operation == "write" || item.Operation == "open-write" {
				if item.Errno == 0 {
					written[item.Path] = true
				}
				continue
			}
			readWrite := item.Operation == "open-readwrite"
			if readWrite {
				if item.Errno == 0 {
					written[item.Path] = true
					pathReasons = append(pathReasons, pathRefusal{item.Path,
						"read-write descriptor may read a file written outside scratch"})
				}
				item.Operation = "open"
			}
			if item.Operation == "open" && item.Errno == 0 && !readWrite {
				if written[item.Path] {
					pathReasons = append(pathReasons, pathRefusal{item.Path,
						"read back a file it wrote outside scratch"})
				}
			}
			rel, relErr := filepath.Rel(config.ImageRoot, item.Path)
			inImage := config.ImageRoot != "" && relErr == nil && rel != ".." &&
				!strings.HasPrefix(rel, ".."+string(os.PathSeparator))
			if !item.Ignored && !inImage {
				snapshot, exists := snapshots[item.Path]
				if !exists {
					snapshot.value, snapshot.err = maps.SnapshotObserved(item.Path, item.Operation, item.Errno)
					snapshot.errno = item.Errno
					snapshots[item.Path] = snapshot
				} else if snapshot.errno != item.Errno {
					pathReasons = append(pathReasons, pathRefusal{item.Path,
						"mutable input produced different outcomes: " + item.Path})
				}
				if snapshot.err != nil {
					pathReasons = append(pathReasons, pathRefusal{item.Path, snapshot.err.Error()})
				} else {
					item.Snapshot = snapshot.value
				}
			}
			if seenPaths[item] {
				continue
			}
			if len(seenPaths) >= 100000 {
				report.InputReasons = appendTraceReason(report.InputReasons,
					"syscall path observation limit exceeded")
				continue
			}
			seenPaths[item] = true
			report.Paths = append(report.Paths, item)
		}
	}
	enter := func(pid int, regs syscall.PtraceRegs) error {
		if !launched && regs.Orig_rax != syscall.SYS_EXECVE {
			return nil
		}
		if regs.Orig_rax == syscall.SYS_PTRACE {
			if regs.Rdi == syscall.PTRACE_TRACEME {
				leader, err := processLeader(pid)
				if err != nil || !leader || pid == root {
					return errors.New("ptrace was used by the test: root or thread requested PTRACE_TRACEME")
				}
				if filtered || filterRunning {
					return errors.New("detached child cannot inherit a seccomp trace filter")
				}
				return detachForParent
			}
			child := detached[int(int32(regs.Rsi))]
			if regs.Rdi == syscall.PTRACE_ATTACH {
				return errors.New("ptrace was used by the test: PTRACE_ATTACH is not allowed")
			}
			if regs.Rdi == ptraceSeize {
				return errors.New("ptrace was used by the test: PTRACE_SEIZE is not allowed")
			}
			if child == nil {
				return errors.New("ptrace was used by the test: target is not a detached child")
			}
			// pidfds can become readable at PTRACE_EVENT_EXIT before the parent
			// resumes the final stop. That stop must still belong to this thread.
			if !detachedAlive(child) && !detachedStoppedBy(int(int32(regs.Rsi)), pid) {
				return errors.New("ptrace was used by the test: detached child identity expired")
			}
			if !child.named {
				child.named = true
				var reason string
				child.program, reason = identifyDetached(int(int32(regs.Rsi)), pid,
					rootInfo, rootDigest, createdFiles)
				child.trusted = reason == ""
				if reason != "" {
					report.InputReasons = appendTraceReason(report.InputReasons, reason)
				}
			}
			if detachedAlive(child) {
				free[pid] = child
				report.FreeRunIntervals++
			}
			return nil
		}
		if reason := traceInputRefusal(regs); reason != "" {
			report.InputReasons = appendTraceReason(report.InputReasons, reason)
		}
		if err := traceableSyscall(pid, regs); err != nil {
			return err
		}
		paths, err := tracePathArguments(pid, regs)
		if err != nil {
			report.InputReasons = appendTraceReason(report.InputReasons, err.Error())
		}
		for _, path := range paths {
			if strings.HasPrefix(path.path, "/proc/") && strings.HasSuffix(path.path, "/status") {
				middle := strings.TrimSuffix(strings.TrimPrefix(path.path, "/proc/"), "/status")
				if child, err := strconv.Atoi(middle); err == nil && known[child] {
					return errors.New("traced process status cannot match untraced execution")
				}
			}
		}
		if len(paths) != 0 {
			pendingPaths[pid] = paths
		}
		if regs.Orig_rax == syscall.SYS_EXECVE || regs.Orig_rax == sysExecveat {
			pendingExec[pid] = true
		}
		return nil
	}
	resume := func(pid, signal int) error {
		if free[pid] != nil || (filterRunning && !waitExit[pid]) {
			return syscall.PtraceCont(pid, signal)
		}
		return syscall.PtraceSyscall(pid, signal)
	}
	wakeForExit := func(exit detachedExit) error {
		if exit.err != nil {
			return fmt.Errorf("wait for detached child: %w", exit.err)
		}
		for thread, child := range free {
			if child != exit.child {
				continue
			}
			delete(free, thread)
			if err := ptraceRequest(ptraceInterrupt, thread, 0); err != nil &&
				err != syscall.EIO && err != syscall.ESRCH {
				return fmt.Errorf("interrupt detached child's tracer: %w", err)
			}
		}
		return nil
	}
	for {
		if len(known) == 0 && len(deferred) != 0 {
			return report, errors.New("traced child has no observed parent")
		}
		var next traceWaitResult
		select {
		case exit := <-childExits:
			if err := wakeForExit(exit); err != nil {
				return report, err
			}
			continue
		default:
		}
		gotEvent := false
		if !waitPending && len(detached) == 0 {
			next = waitTrace(false)
			if next.err == syscall.EINTR {
				continue
			}
			gotEvent = true
		} else if !waitPending {
			// Drain ready stops on the tracer thread before asking the waiter
			// to block. Only the waiter waits while a pidfd wake is pending.
			for attempt := 0; attempt < 4; attempt++ {
				next = waitTrace(true)
				if next.err == syscall.EINTR {
					continue
				}
				if next.err != nil || next.pid != 0 {
					gotEvent = true
					break
				}
			}
			if !gotEvent {
				waitRequests <- struct{}{}
				waitPending = true
			}
		}
		if !gotEvent {
			select {
			case exit := <-childExits:
				if err := wakeForExit(exit); err != nil {
					return report, err
				}
				continue
			case next = <-waitResults:
				waitPending = false
			}
		}
		pid, status, err := next.pid, next.status, next.err
		if err == syscall.ECHILD && len(known) == 0 && len(deferred) == 0 {
			break
		}
		if err == nil && pid == 0 {
			continue
		}
		if err != nil || pid <= 0 {
			return report, fmt.Errorf("incomplete process trace: %w", err)
		}
		if eventHook != nil && eventHook(next) {
			continue
		}
		if !known[pid] {
			if status.Exited() || status.Signaled() {
				if err := earlyThreadExit(pid, next, groups, earlyExits); err != nil {
					return report, err
				}
				delete(deferred, pid)
				continue
			}
			// Linux can report a new child's initial stop before its parent's
			// fork event. Hold it stopped until the event proves its identity.
			if _, duplicate := deferred[pid]; duplicate || !status.Stopped() ||
				int(uint32(status)>>16) != ptraceEventStop {
				return report, fmt.Errorf("unattributed traced process %d, status %#x", pid, status)
			}
			deferred[pid] = status
			continue
		}
		if status.Exited() || status.Signaled() {
			if mustExec[pid] {
				report.ForksWithoutExec++
			}
			delete(mustExec, pid)
			delete(pendingExec, pid)
			delete(known, pid)
			delete(groups, pid)
			delete(waitExit, pid)
			delete(free, pid)
			if len(pendingPaths[pid]) != 0 {
				report.InputReasons = appendTraceReason(report.InputReasons,
					"a path syscall did not reach an observed exit")
				delete(pendingPaths, pid)
			}
			if pid == root {
				if status.Exited() {
					report.ExitCode = status.ExitStatus()
				} else {
					report.ExitCode = 128 + int(status.Signal())
				}
			}
			continue
		}
		if !status.Stopped() {
			return report, errors.New("unknown process trace state")
		}
		if dying[pid] {
			return report, errors.New("a dying traced process stopped again")
		}
		signal := status.StopSignal()
		event := int(uint32(status) >> 16)
		if child := free[pid]; child != nil && (!detachedAlive(child) ||
			event == syscall.PTRACE_EVENT_FORK || event == syscall.PTRACE_EVENT_VFORK ||
			event == syscall.PTRACE_EVENT_CLONE || event == syscall.PTRACE_EVENT_EXEC) {
			delete(free, pid)
		}
		deliver := 0
		switch {
		case event == ptraceEventStop:
			if newborn[pid] {
				delete(newborn, pid)
				break
			}
			if signal == syscall.SIGSTOP || signal == syscall.SIGTSTP ||
				signal == syscall.SIGTTIN || signal == syscall.SIGTTOU {
				if err := ptraceRequest(ptraceListen, pid, 0); err != nil {
					return report, fmt.Errorf("listen for a group stop: %w", err)
				}
				continue
			}
			if signal != syscall.SIGTRAP {
				return report, errors.New("unknown seized process stop")
			}
		case signal == syscall.SIGTRAP|0x80:
			var regs syscall.PtraceRegs
			if err := syscall.PtraceGetRegs(pid, &regs); err != nil {
				if err == syscall.ESRCH {
					if len(pendingPaths[pid]) != 0 {
						report.InputReasons = appendTraceReason(report.InputReasons,
							"a thread exited during an observed path syscall")
						delete(pendingPaths, pid)
					}
					dying[pid] = true
					continue
				}
				return report, fmt.Errorf("read trace registers: %w", err)
			}
			phase, err := traceSyscallPhase(pid)
			if err != nil {
				if err == syscall.ESRCH {
					if len(pendingPaths[pid]) != 0 {
						report.InputReasons = appendTraceReason(report.InputReasons,
							"a thread exited during an observed path syscall")
						delete(pendingPaths, pid)
					}
					dying[pid] = true
					continue
				}
				return report, fmt.Errorf("read trace syscall phase: %w", err)
			}
			if phase == traceSyscallEntry {
				if err := enter(pid, regs); err != nil {
					if err != detachForParent {
						return report, err
					}
					if detached[pid] != nil {
						return report, errors.New("duplicate detached process identity")
					}
					if pinLimitReached {
						report.InputReasons = appendTraceReason(report.InputReasons,
							"created file identity limit exceeded")
					}
					child, err := newDetachedChild(pid)
					if err != nil {
						return report, err
					}
					detached[pid] = child
					if err := syscall.PtraceDetach(pid); err != nil {
						return report, fmt.Errorf("detach child for its parent: %w", err)
					}
					childWatchers.Add(1)
					go func() {
						defer childWatchers.Done()
						err := waitDetachedExit(child)
						select {
						case childExits <- detachedExit{child: child, err: err}:
						case <-done:
						}
					}()
					delete(known, pid)
					delete(groups, pid)
					delete(mustExec, pid)
					delete(pendingExec, pid)
					delete(pendingPaths, pid)
					delete(waitExit, pid)
					continue
				}
			} else {
				delete(waitExit, pid)
				if paths := pendingPaths[pid]; len(paths) != 0 {
					recordPaths(pid, paths, int64(regs.Rax))
					delete(pendingPaths, pid)
				}
				if pendingExec[pid] &&
					(regs.Orig_rax == syscall.SYS_EXECVE || regs.Orig_rax == sysExecveat) {
					delete(pendingExec, pid)
				}
				if filtered && launched && pid == root {
					filterRunning = true
				}
			}
		case signal == syscall.SIGTRAP && status.TrapCause() != 0:
			switch status.TrapCause() {
			case syscall.PTRACE_EVENT_FORK, syscall.PTRACE_EVENT_VFORK, syscall.PTRACE_EVENT_CLONE:
				child, err := syscall.PtraceGetEventMsg(pid)
				if err != nil || child == 0 {
					return report, errors.New("missing traced child identity")
				}
				id := int(child)
				if known[id] {
					return report, errors.New("duplicate traced child")
				}
				if earlyExits[id] {
					return report, fmt.Errorf("traced child %d may reuse an early-exit identity", id)
				}
				known[id], newborn[id] = true, true
				groups[id] = id
				if status.TrapCause() != syscall.PTRACE_EVENT_CLONE {
					mustExec[id] = true
				} else {
					thread, err := cloneIsThread(pid)
					if err != nil {
						return report, err
					}
					mustExec[id] = !thread
					if thread {
						groups[id] = groups[pid]
					}
				}
				if _, stopped := deferred[id]; stopped {
					delete(deferred, id)
					delete(newborn, id)
					if err := resume(id, 0); err != nil {
						if err == syscall.ESRCH {
							dying[id] = true
						} else {
							return report, fmt.Errorf("resume new traced process: %w", err)
						}
					}
				}
			case syscall.PTRACE_EVENT_EXEC:
				former, err := syscall.PtraceGetEventMsg(pid)
				if err != nil || int(former) != pid {
					return report, errors.New("exec changed the traced thread identity")
				}
				item, info, err := executableAt(pid)
				if err != nil {
					return report, err
				}
				report.Executions = append(report.Executions, item)
				if pid == root && len(report.Executions) == 1 {
					rootInfo, rootDigest = info, item.Digest
				}
				if _, exists := snapshots[item.Path]; !exists &&
					!maps.ExcludedPath(config.ImageRoot, item.Path, config.ExcludedRoots) &&
					!createdPath(item.Path) {
					rel, relErr := filepath.Rel(config.ImageRoot, item.Path)
					inImage := config.ImageRoot != "" && relErr == nil && rel != ".." &&
						!strings.HasPrefix(rel, ".."+string(os.PathSeparator))
					if !inImage {
						value, snapshotErr := maps.SnapshotExecutable(item.Path, info, item.Digest)
						snapshots[item.Path] = snapshotResult{value: value, err: snapshotErr}
					}
				}
				recordPaths(pid, []pathArgument{{operation: "execute", path: item.Path}}, 0)
				interpreter, err := executableInterpreter(pid)
				if err != nil {
					report.InputReasons = appendTraceReason(report.InputReasons, err.Error())
				} else if interpreter != "" {
					path, links, err := traceWalkPath("/", interpreter)
					if err != nil {
						report.InputReasons = appendTraceReason(report.InputReasons, err.Error())
					} else {
						recordPaths(pid, []pathArgument{{operation: "execute", path: path,
							links: links}}, 0)
					}
				}
				if pid == root {
					launched = true
				}
				delete(mustExec, pid)
				delete(pendingExec, pid)
			case eventSeccomp:
				filtered = true
				report.Mode = "seccomp"
				if filterRunning {
					if phase, err := traceSyscallPhase(pid); err != nil || phase != traceSyscallSeccomp {
						return report, fmt.Errorf("read seccomp syscall information: %v", err)
					}
					var regs syscall.PtraceRegs
					if err := syscall.PtraceGetRegs(pid, &regs); err != nil {
						return report, fmt.Errorf("read seccomp registers: %w", err)
					}
					if err := enter(pid, regs); err != nil {
						return report, err
					}
					waitExit[pid] = true
				}
			default:
				return report, errors.New("unexpected ptrace event")
			}
		default:
			deliver = int(signal)
		}
		if err := resume(pid, deliver); err != nil {
			if err == syscall.ESRCH {
				// Another thread can exit the process between a stop and resume.
				// Its exit still has to be observed before the trace is complete.
				dying[pid] = true
			} else {
				return report, fmt.Errorf("resume traced process: %w", err)
			}
		}
	}
	if report.ExitCode < 0 || len(report.Executions) == 0 {
		return report, errors.New("missing test exit status")
	}
	for _, child := range detached {
		if detachedAlive(child) {
			report.InputReasons = appendTraceReason(report.InputReasons,
				"detached child outlived the traced tree")
		}
		if err := killDetached(child); err != nil {
			return report, fmt.Errorf("stop detached child after test exit: %w", err)
		}
	}
	// Wait also drains the pipes created by exec.Cmd for non-file writers.
	_ = cmd.Wait()
	paths := report.Paths[:0]
	for _, item := range report.Paths {
		if !createdPath(item.Path) {
			paths = append(paths, item)
		}
	}
	report.Paths = paths
	for _, reason := range pathReasons {
		if !createdPath(reason.path) {
			report.InputReasons = appendTraceReason(report.InputReasons, reason.reason)
		}
	}
	for pid, child := range detached {
		if !child.named {
			child.program = Execution{PID: pid}
			report.InputReasons = appendTraceReason(report.InputReasons,
				"detached child program is unknown")
		}
		report.DetachedChildren = append(report.DetachedChildren, child.program)
	}
	sort.Slice(report.DetachedChildren, func(i, j int) bool {
		return report.DetachedChildren[i].PID < report.DetachedChildren[j].PID
	})
	if report.FreeRunIntervals != 0 {
		for path := range created {
			report.ScratchPaths = append(report.ScratchPaths, path)
		}
		sort.Strings(report.ScratchPaths)
	}
	complete = true
	report.Complete = len(detached) == 0
	report.CompleteExceptDetached = len(detached) != 0
	report.InputsComplete = report.Complete && len(report.InputReasons) == 0
	report.InputsCompleteExceptDetached = report.CompleteExceptDetached &&
		len(report.InputReasons) == 0
	return report, nil
}

func earlyThreadExit(pid int, next traceWaitResult, groups map[int]int,
	earlyExits map[int]bool) error {
	if earlyExits[pid] {
		return fmt.Errorf("unattributed traced process %d reused an early-exit identity", pid)
	}
	if next.groupErr != nil {
		return fmt.Errorf("unattributed traced process %d: cannot prove thread group: %w",
			pid, next.groupErr)
	}
	if next.tgid > 0 && next.tgid != pid {
		for _, group := range groups {
			if group == next.tgid {
				earlyExits[pid] = true
				return nil
			}
		}
	}
	return fmt.Errorf("unattributed traced process %d, status %#x: unknown thread group %d",
		pid, next.status, next.tgid)
}

func filepathIsAbsolute(path string) bool { return len(path) > 0 && path[0] == '/' }

func traceableSyscall(pid int, regs syscall.PtraceRegs) error {
	switch regs.Orig_rax {
	case syscall.SYS_PRCTL:
		// Go names anonymous memory mappings with PR_SET_VMA; it does not alter tracing.
		if (regs.Rdi == prSetVMA && regs.Rsi == 0) || regs.Rdi == 39 {
			return nil
		}
		return fmt.Errorf("test uses restricted prctl operation %d", regs.Rdi)
	case syscall.SYS_PTRACE:
		return errors.New("ptrace was used by the test")
	case sysSeccomp, syscall.SYS_SETUID,
		syscall.SYS_SETGID, syscall.SYS_SETREUID, syscall.SYS_SETREGID,
		syscall.SYS_SETRESUID, syscall.SYS_SETRESGID, syscall.SYS_SETFSUID,
		syscall.SYS_SETFSGID, syscall.SYS_SETGROUPS, syscall.SYS_CAPSET,
		syscall.SYS_UNSHARE, sysSetns:
		return fmt.Errorf("test uses restricted syscall %d (argument %d)", regs.Orig_rax, regs.Rdi)
	case syscall.SYS_CLONE, sysClone3:
		flags, err := cloneFlags(pid, regs)
		if err != nil || flags&cloneUntraced != 0 {
			return errors.New("clone may escape the process trace")
		}
		const namespaces = syscall.CLONE_NEWNS | syscall.CLONE_NEWUTS | syscall.CLONE_NEWIPC |
			syscall.CLONE_NEWUSER | syscall.CLONE_NEWPID | syscall.CLONE_NEWNET | syscall.CLONE_NEWCGROUP
		if flags&namespaces != 0 || (regs.Orig_rax == sysClone3 && flags&0x80 != 0) {
			return errors.New("namespace change was attempted")
		}
	}
	return nil
}

func cloneIsThread(pid int) (bool, error) {
	var regs syscall.PtraceRegs
	if err := syscall.PtraceGetRegs(pid, &regs); err != nil {
		return false, err
	}
	flags, err := cloneFlags(pid, regs)
	return flags&cloneThread != 0, err
}

func cloneFlags(pid int, regs syscall.PtraceRegs) (uint64, error) {
	if regs.Orig_rax == syscall.SYS_CLONE {
		return regs.Rdi, nil
	}
	if regs.Orig_rax == sysClone3 {
		var raw [8]byte
		if _, err := syscall.PtracePeekData(pid, uintptr(regs.Rdi), raw[:]); err != nil {
			return 0, err
		}
		var flags uint64
		for i := 7; i >= 0; i-- {
			flags = flags<<8 | uint64(raw[i])
		}
		return flags, nil
	}
	return 0, errors.New("unknown clone call")
}

func executableAt(pid int) (Execution, os.FileInfo, error) {
	path := fmt.Sprintf("/proc/%d/exe", pid)
	name, err := os.Readlink(path)
	if err != nil {
		return Execution{}, nil, fmt.Errorf("read executable identity: %w", err)
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode()&(os.ModeSetuid|os.ModeSetgid) != 0 {
		return Execution{}, nil, errors.New("unknown or privileged executable")
	}
	if _, err := syscall.Getxattr(path, "security.capability", nil); err == nil ||
		(err != syscall.ENODATA && err != syscall.ENOTSUP) {
		return Execution{}, nil, errors.New("executable capabilities are present or unknown")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return Execution{}, nil, fmt.Errorf("hash executable: %w", err)
	}
	return Execution{PID: pid, Path: name, Digest: Digest(data)}, info, nil
}

func executableInterpreter(pid int) (string, error) {
	file, err := elf.Open(fmt.Sprintf("/proc/%d/exe", pid))
	if err != nil {
		return "", fmt.Errorf("cannot inspect executable interpreter: %w", err)
	}
	defer file.Close()
	for _, program := range file.Progs {
		if program.Type != elf.PT_INTERP {
			continue
		}
		if program.Filesz == 0 || program.Filesz > 4096 {
			return "", errors.New("invalid executable interpreter path")
		}
		data, err := io.ReadAll(io.LimitReader(program.Open(), int64(program.Filesz)))
		if err != nil || len(data) != int(program.Filesz) || data[len(data)-1] != 0 {
			return "", errors.New("cannot read executable interpreter path")
		}
		path := strings.TrimSuffix(string(data), "\x00")
		if !filepathIsAbsolute(path) || strings.ContainsRune(path, '\x00') {
			return "", errors.New("invalid executable interpreter path")
		}
		return path, nil
	}
	return "", nil
}
