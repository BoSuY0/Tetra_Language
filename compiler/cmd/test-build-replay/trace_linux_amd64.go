//go:build linux && amd64

package main

import (
	"bytes"
	"debug/elf"
	"debug/gosym"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"

	"tetra_language/compiler/driver/entryledger"
	"tetra_language/internal/compilergate"
)

const (
	traceExitKill = 0x00100000
	traceWaitAll  = 0x40000000
	cloneThread   = 0x00010000
	cloneUntraced = 0x00800000
	sysClone3     = 435
	compilerStart = 0x54455452
	compilerMark  = 0x41535452
	recorderEnter = 0x54455453
	recorderExit  = 0x54455445
	recorderMark  = 0x41524543
)

// These are the named Linux startup paths in the pinned Go 1.26.5 runtime.
// The cgroup limit files are unreachable because /proc/self/cgroup is absent.
// /dev/null is supplied for standard descriptors; every other path is absent.
var runtimeStartupInputs = map[string]bool{
	"/dev/null":            true,
	"/dev/urandom":         false,
	"/proc/self/auxv":      false,
	"/proc/self/cgroup":    false,
	"/proc/self/mountinfo": false,
	"/sys/kernel/mm/transparent_hugepage/hpage_pmd_size": false,
}

func markCompilerStart() {
	_, _, _ = syscall.RawSyscall(syscall.SYS_PRCTL, compilerStart, compilerMark, 0)
}

func runWorkerDescriptor() (bool, error) {
	var header [len(workerControlHeader)]byte
	n, err := syscall.Pread(3, header[:], 0)
	if err != nil || n != len(header) || (string(header[:]) != workerControlHeader &&
		string(header[:]) != compilergate.ReplayControlHeader) {
		return false, nil
	}
	if string(header[:]) == compilergate.ReplayControlHeader && !compilergate.ReplayEnabled() {
		return true, compilergate.ErrAdmission
	}
	f := os.NewFile(3, "test-replay-control")
	if f == nil {
		return true, errors.New("worker control descriptor unavailable")
	}
	defer f.Close()
	raw, err := io.ReadAll(f)
	if err != nil {
		return true, err
	}
	return true, runWorkerInput(raw)
}

// traceWorker runs in its own process so wait4(-1) cannot reap unrelated children.
func traceWorkerDescriptor(admitted bool) error {
	control := os.NewFile(3, "test-replay-control")
	if control == nil {
		return errors.New("trace input descriptor unavailable")
	}
	defer control.Close()
	raw, err := io.ReadAll(control)
	if err != nil {
		return fmt.Errorf("trace input unavailable: %w", err)
	}
	header := workerControlHeader
	if admitted {
		if !compilergate.ReplayEnabled() {
			return compilergate.ErrAdmission
		}
		header = compilergate.ReplayControlHeader
	}
	if !bytes.HasPrefix(raw, []byte(header)) {
		return errors.New("invalid trace input header")
	}
	entry, err := decodeWorkerEntry(raw[len(header):])
	if err != nil || entry.Build == nil || len(entry.Build.ProcessArgs) == 0 {
		return errors.New("invalid trace input")
	}
	binary, err := os.Executable()
	if err != nil {
		return err
	}
	policy := newTracePolicy(entry)
	if admitted {
		policy.replay, err = openReplayTrace(replayEntryHook(entry.Entry))
		if err != nil {
			return err
		}
		defer policy.replay.file.Close()
	}
	if !policy.runtimeEnabled {
		return errors.New("runtime startup identity is not attested")
	}
	if err := policy.checkRuntimeNamespace(); err != nil {
		return err
	}
	if err := policy.attestRuntimeSyscalls(binary); err != nil {
		return err
	}
	policy.ledger = os.Getenv("TETRA_TEST_ENTRY_LEDGER")
	if _, err := control.Seek(0, io.SeekStart); err != nil {
		return fmt.Errorf("rewind worker control descriptor: %w", err)
	}
	cmd := &exec.Cmd{Path: binary, Args: append([]string(nil), entry.Build.ProcessArgs...)}
	cmd.ExtraFiles = []*os.File{control}
	if policy.replay != nil {
		cmd.ExtraFiles = append(cmd.ExtraFiles, policy.replay.file)
	}
	cmd.Env = append(os.Environ(), "TETRA_TEST_REPLAY_WORKER=1")
	cmd.Stdin = os.Stdin
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	return traceCommand(cmd, policy)
}

func traceCommand(cmd *exec.Cmd, policy *tracePolicy) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	cmd.SysProcAttr = &syscall.SysProcAttr{Ptrace: true}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start syscall tracer: %w", err)
	}
	defer cmd.Process.Release()
	root := cmd.Process.Pid
	known := map[int]bool{root: true}
	deferred := make(map[int]syscall.WaitStatus)
	var history []string
	remember := func(event string) {
		history = append(history, event)
		if len(history) > 64 {
			history = history[len(history)-64:]
		}
	}
	complete := false
	defer func() {
		if !complete {
			for pid := range known {
				_ = syscall.Kill(pid, syscall.SIGKILL)
			}
			for pid := range deferred {
				_ = syscall.Kill(pid, syscall.SIGKILL)
			}
		}
	}()
	var status syscall.WaitStatus
	if pid, err := syscall.Wait4(root, &status, 0, nil); err != nil || pid != root ||
		!status.Stopped() || status.StopSignal() != syscall.SIGTRAP {
		return errors.New("syscall tracer did not observe the initial exec")
	}
	if policy.replay != nil {
		if err := policy.replay.file.Close(); err != nil {
			return compilergate.ErrAdmission
		}
		if err := policy.replay.verifyInitial(policy.procRoot, root); err != nil {
			return err
		}
	}
	options := syscall.PTRACE_O_TRACESYSGOOD | syscall.PTRACE_O_TRACECLONE |
		syscall.PTRACE_O_TRACEFORK | syscall.PTRACE_O_TRACEVFORK |
		syscall.PTRACE_O_TRACEEXEC | traceExitKill
	if err := syscall.PtraceSetOptions(root, options); err != nil {
		return fmt.Errorf("configure syscall tracer: %w", err)
	}
	if err := syscall.PtraceSyscall(root, 0); err != nil {
		return fmt.Errorf("start syscall tracing: %w", err)
	}
	newborn := make(map[int]bool)
	dying := make(map[int]bool)
	orphanExited := make(map[int]bool)
	pendingPath := make(map[int]traceArgument)
	pendingEventfd := make(map[int]bool)
	exitCode := -1
	groupExiting, groupExitCode := false, -1
	for len(known) != 0 || len(deferred) != 0 || groupExiting {
		if len(known) == 0 && !groupExiting {
			return errors.New("syscall tracer lost a child")
		}
		pid, err := syscall.Wait4(-1, &status, traceWaitAll, nil)
		if err == syscall.EINTR {
			continue
		}
		if err == syscall.ECHILD && groupExiting && len(known) == 0 && len(deferred) == 0 {
			break
		}
		if err != nil || pid <= 0 {
			return fmt.Errorf("incomplete syscall trace: %w", err)
		}
		if !status.Stopped() || status.StopSignal() != syscall.SIGTRAP|0x80 {
			remember(fmt.Sprintf("pid=%d status=%#x known=%t", pid, uint32(status), known[pid]))
		}
		if !known[pid] {
			_, stopped := deferred[pid]
			switch unknownTraceStatus(status, stopped, groupExiting, groupExitCode) {
			case "stop":
				deferred[pid] = status
				continue
			case "exit":
				if !orphanExited[pid] {
					delete(deferred, pid)
					orphanExited[pid] = true
					continue
				}
			}
			return fmt.Errorf("syscall tracer observed an unattributed child: pid=%d status=%#x; %s",
				pid, uint32(status), strings.Join(history, ", "))
		}
		if status.Exited() || status.Signaled() {
			delete(known, pid)
			delete(pendingPath, pid)
			delete(pendingEventfd, pid)
			if pid == root {
				if status.Exited() {
					exitCode = status.ExitStatus()
				} else {
					exitCode = 128 + int(status.Signal())
				}
			}
			continue
		}
		if !status.Stopped() || dying[pid] {
			return errors.New("unknown syscall tracer state")
		}
		signal := status.StopSignal()
		deliver := 0
		switch {
		case signal == syscall.SIGTRAP|0x80:
			var regs syscall.PtraceRegs
			if err := syscall.PtraceGetRegs(pid, &regs); err != nil {
				if err == syscall.ESRCH {
					dying[pid] = true
					continue
				}
				return fmt.Errorf("read syscall registers: %w", err)
			}
			if policy.replay != nil && policy.replay.pendingPID == pid {
				if err := policy.replay.complete(policy.procRoot, pid, regs); err != nil {
					return err
				}
			} else if pending, exists := pendingPath[pid]; exists {
				if err := pending.checkUnchanged(policy.procRoot, pid); err != nil {
					return err
				}
				if pending.cacheMiss && int64(regs.Rax) != -int64(syscall.ENOENT) {
					return errors.New("compiler cache lookup did not miss")
				}
				if pending.stageRoot != "" {
					if int64(regs.Rax) != 0 {
						return errors.New("compiler staging directory creation failed")
					}
					policy.stagingRoots[pending.stageRoot] = true
				}
				delete(pendingPath, pid)
			} else if pendingEventfd[pid] {
				if int64(regs.Rax) >= 0 {
					policy.eventfds[int(regs.Rax)] = true
				}
				delete(pendingEventfd, pid)
			} else if int64(regs.Rax) == -int64(syscall.ENOSYS) {
				pending, hasArgument, err := captureTraceArgument(policy.procRoot, pid, regs)
				if err != nil {
					return err
				}
				if err := policy.check(pid, regs); err != nil {
					return err
				}
				if regs.Orig_rax == syscall.SYS_EXIT_GROUP {
					code := int(regs.Rdi & 0xff)
					if groupExiting && code != groupExitCode {
						return errors.New("conflicting traced process exit status")
					}
					groupExiting, groupExitCode = true, code
				}
				if regs.Orig_rax == syscall.SYS_EVENTFD2 {
					pendingEventfd[pid] = true
				}
				if hasArgument {
					if (regs.Orig_rax == syscall.SYS_MKDIR || regs.Orig_rax == syscall.SYS_MKDIRAT) &&
						policy.isStageRoot(pid, regs.Rbp, pending.path) {
						pending.stageRoot = pending.path
					}
					if regs.Orig_rax == syscall.SYS_OPEN || regs.Orig_rax == syscall.SYS_OPENAT {
						pending.cacheMiss = policy.cacheMissAllowed(pid, regs.Rbp, pending.path)
					}
					if err := pending.checkUnchanged(policy.procRoot, pid); err != nil {
						return err
					}
					pendingPath[pid] = pending
				}
			}
		case signal == syscall.SIGTRAP && status.TrapCause() != 0:
			switch status.TrapCause() {
			case syscall.PTRACE_EVENT_CLONE:
				child, err := syscall.PtraceGetEventMsg(pid)
				if err != nil || child == 0 || known[int(child)] {
					return errors.New("syscall tracer lost a thread identity")
				}
				id := int(child)
				remember(fmt.Sprintf("clone parent=%d child=%d", pid, id))
				if orphanExited[id] {
					delete(orphanExited, id)
					break
				}
				known[id], newborn[id] = true, true
				if _, stopped := deferred[id]; stopped {
					delete(deferred, id)
					delete(newborn, id)
					if err := syscall.PtraceSyscall(id, 0); err != nil {
						if err != syscall.ESRCH {
							return fmt.Errorf("resume traced thread: %w", err)
						}
						dying[id] = true
					}
				}
			case syscall.PTRACE_EVENT_FORK, syscall.PTRACE_EVENT_VFORK, syscall.PTRACE_EVENT_EXEC:
				return errors.New("child process execution is not recorded")
			default:
				return errors.New("unexpected syscall trace event")
			}
		case signal == syscall.SIGSTOP:
			if !newborn[pid] {
				return errors.New("unexpected stopped tracee")
			}
			delete(newborn, pid)
		default:
			if _, pending := pendingPath[pid]; pending {
				return errors.New("signal interrupted a path lookup")
			}
			if policy.replay != nil && policy.replay.pendingPID == pid {
				return compilergate.ErrAdmission
			}
			deliver = int(signal)
		}
		if err := syscall.PtraceSyscall(pid, deliver); err != nil {
			if err != syscall.ESRCH {
				return fmt.Errorf("resume traced process: %w", err)
			}
			dying[pid] = true
		}
	}
	if exitCode != 0 {
		return fmt.Errorf("traced compiler exited with status %d", exitCode)
	}
	if policy.runtimeEnabled && !policy.compilerStarted {
		return errors.New("compiler start marker was not observed")
	}
	if policy.replay != nil && (policy.replay.stage != 4 || policy.replay.pendingPID != 0) {
		return compilergate.ErrAdmission
	}
	complete = true
	return nil
}

// A newborn thread is stopped before it can run. At exit_group the kernel can
// reap it before reporting its parent's clone event, including after its stop.
func unknownTraceStatus(status syscall.WaitStatus, stopped, exiting bool, code int) string {
	if status.Stopped() && status.StopSignal() == syscall.SIGSTOP && !stopped {
		return "stop"
	}
	if exiting && status.Exited() && status.ExitStatus() == code {
		return "exit"
	}
	return "refuse"
}

type tracePolicy struct {
	files           map[string]bool
	absent          map[string]bool
	present         map[string]bool
	globDirs        map[string]string
	ledger          string
	outputs         map[string]bool
	generated       map[string]bool
	runtimeEnabled  bool
	compilerStarted bool
	procRoot        string
	runtimeSyscalls []runtimeAddressRange
	runtimeReads    map[string]bool
	recorderThreads map[int]bool
	goFunctions     *gosym.Table
	cacheRoots      map[string]bool
	cacheScratch    string
	cacheDirWalks   map[string]bool
	stagingRoots    map[string]bool
	outputDir       string
	binaryPath      string
	eventfds        map[int]bool
	replay          *replayTraceFD
}

type runtimeAddressRange struct{ start, end uint64 }

func newTracePolicy(entry entryledger.Entry) *tracePolicy {
	build := entry.Build
	p := &tracePolicy{files: make(map[string]bool), absent: make(map[string]bool),
		present:  make(map[string]bool),
		globDirs: make(map[string]string),
		outputs:  make(map[string]bool), generated: make(map[string]bool),
		procRoot: "/proc", runtimeReads: make(map[string]bool), recorderThreads: make(map[int]bool),
		cacheRoots: make(map[string]bool), stagingRoots: make(map[string]bool),
		outputDir: filepath.Dir(build.Output), eventfds: make(map[int]bool)}
	if info, err := os.Stat("/traceproc/self"); err == nil && info.IsDir() {
		p.procRoot = "/traceproc"
	}
	// Startup inputs belong to the pinned runtime, not to the old compiler binary.
	p.runtimeEnabled = build.GoRuntimeVersion == "go1.26.5-X:nodwarf5" &&
		runtime.Version() == build.GoRuntimeVersion
	for name := range entry.OutputDigests {
		switch {
		case name == "executable":
			p.outputs[build.Output] = true
		case strings.HasPrefix(name, "sidecar:."):
			p.outputs[build.Output+strings.TrimPrefix(name, "sidecar:")] = true
		}
	}
	listingDirs := make(map[string]bool)
	for _, file := range build.Files {
		if file.Class != "listing" {
			continue
		}
		path := file.Path
		if file.Scope == "image" {
			path = filepath.Join(build.ImageRoot, filepath.FromSlash(path))
		}
		listingDirs[filepath.Dir(path)] = true
	}
	for _, file := range build.Files {
		path := file.Path
		if file.Class == "image" || file.Scope == "image" {
			path = filepath.Join(build.ImageRoot, filepath.FromSlash(path))
		}
		switch file.Class {
		case "image", "captured":
			p.files[filepath.Clean(path)] = true
		case "present":
			p.present[filepath.Clean(path)] = true
		case "absent":
			p.absent[filepath.Clean(path)] = true
			for parent := filepath.Dir(path); parent != "/"; parent = filepath.Dir(parent) {
				if filepath.Base(parent) == ".tetra_cache" {
					p.cacheRoots[parent] = true
					break
				}
			}
		case "glob-directory":
			if listingDirs[filepath.Clean(path)] {
				p.globDirs[filepath.Clean(path)] = file.Lookup
			}
		}
	}
	p.cacheDirWalks, p.cacheScratch = cacheDirWalks(build, os.Getenv)
	return p
}

// cacheDirWalks names the directories cache.cacheDir inspects to refuse symbolic links: the two
// verify redirect roots, each source root that owns a recorded cache path, and their parents.
// The namespace creates all of them itself, so the walk reads no host state.
func cacheDirWalks(
	build *entryledger.BuildInput, getenv func(string) string,
) (map[string]bool, string) {
	walks := make(map[string]bool)
	add := func(path string) {
		if !filepath.IsAbs(path) || filepath.Clean(path) != path {
			return
		}
		for ; path != "/"; path = filepath.Dir(path) {
			walks[path] = true
		}
	}
	image, scratch := getenv("TETRA_VERIFY_IMAGE_ROOT"), getenv("TETRA_VERIFY_CACHE_ROOT")
	if image == "" || scratch == "" {
		image, scratch = "", ""
	}
	add(image)
	add(scratch)
	const marker = "/.tetra_cache/"
	for _, file := range build.Files {
		path := file.Path
		if file.Class == "image" || file.Scope == "image" {
			path = filepath.Join(build.ImageRoot, filepath.FromSlash(path))
		}
		at := strings.Index(path, marker)
		if at <= 0 {
			continue
		}
		source := path[:at]
		if rel, ok := relativeWithin(scratch, source); ok {
			source = filepath.Join(image, rel)
		}
		add(source)
	}
	return walks, scratch
}

func (p *tracePolicy) checkRuntimeNamespace() error {
	if p.procRoot != "/traceproc" {
		return errors.New("runtime startup namespace is unavailable")
	}
	for path, supplied := range runtimeStartupInputs {
		info, err := os.Lstat(path)
		if supplied {
			if err != nil || info.Mode()&os.ModeCharDevice == 0 {
				return fmt.Errorf("runtime startup input is unavailable: %s", path)
			}
		} else if !os.IsNotExist(err) {
			return fmt.Errorf("runtime startup input is not absent: %s", path)
		}
	}
	return nil
}

func (p *tracePolicy) attestRuntimeSyscalls(path string) error {
	f, err := elf.Open(path)
	if err != nil {
		return fmt.Errorf("runtime syscall identity unavailable: %w", err)
	}
	defer f.Close()
	if f.Type != elf.ET_EXEC || f.Machine != elf.EM_X86_64 {
		return errors.New("runtime syscall address layout is unsupported")
	}
	text, pcln := f.Section(".text"), f.Section(".gopclntab")
	if text == nil || pcln == nil {
		return errors.New("runtime syscall symbols unavailable")
	}
	data, err := pcln.Data()
	if err != nil {
		return fmt.Errorf("runtime syscall symbols unavailable: %w", err)
	}
	table, err := gosym.NewTable(nil, gosym.NewLineTable(data, text.Addr))
	if err != nil {
		return fmt.Errorf("runtime syscall symbols unavailable: %w", err)
	}
	p.goFunctions = table
	p.binaryPath = path
	for _, name := range []string{"runtime.open", "internal/runtime/syscall/linux.Syscall6"} {
		fn := table.LookupFunc(name)
		if fn == nil || fn.Entry >= fn.End {
			return fmt.Errorf("runtime syscall symbol is missing: %s", name)
		}
		p.runtimeSyscalls = append(p.runtimeSyscalls, runtimeAddressRange{fn.Entry, fn.End})
	}
	return nil
}

func (p *tracePolicy) isRuntimeSyscall(pc uint64) bool {
	for _, r := range p.runtimeSyscalls {
		if pc >= r.start && pc < r.end {
			return true
		}
	}
	return false
}

type traceArgument struct {
	address   uintptr
	dir       int
	raw       string
	path      string
	clone3    bool
	cacheMiss bool
	stageRoot string
	extra     *traceArgument
}

func captureTraceArgument(root string, pid int, r syscall.PtraceRegs) (traceArgument, bool, error) {
	arg := traceArgument{dir: -100}
	switch r.Orig_rax {
	case syscall.SYS_OPEN, syscall.SYS_CREAT, syscall.SYS_STAT, syscall.SYS_LSTAT,
		syscall.SYS_ACCESS, syscall.SYS_READLINK, syscall.SYS_MKDIR, syscall.SYS_UNLINK,
		syscall.SYS_RMDIR:
		arg.address = uintptr(r.Rdi)
	case syscall.SYS_OPENAT, syscall.SYS_NEWFSTATAT, 332, 269, 439, syscall.SYS_READLINKAT,
		syscall.SYS_MKDIRAT, syscall.SYS_UNLINKAT:
		arg.address, arg.dir = uintptr(r.Rsi), int(int32(r.Rdi))
	case syscall.SYS_RENAME:
		arg.address = uintptr(r.Rdi)
		arg.extra = &traceArgument{dir: -100, address: uintptr(r.Rsi)}
	case syscall.SYS_RENAMEAT:
		arg.address, arg.dir = uintptr(r.Rsi), int(int32(r.Rdi))
		arg.extra = &traceArgument{dir: int(int32(r.Rdx)), address: uintptr(r.R10)}
	case sysClone3:
		arg.address, arg.clone3 = uintptr(r.Rdi), true
	default:
		return traceArgument{}, false, nil
	}
	if arg.clone3 {
		var raw [8]byte
		if r.Rsi < uint64(len(raw)) {
			return arg, true, errors.New("untraceable clone arguments")
		}
		if _, err := syscall.PtracePeekData(pid, arg.address, raw[:]); err != nil {
			return arg, true, errors.New("untraceable clone arguments")
		}
		arg.raw = string(raw[:])
		return arg, true, nil
	}
	var err error
	arg.raw, err = traceCString(pid, arg.address)
	if err != nil {
		return arg, true, err
	}
	arg.path, err = tracePath(root, pid, arg.dir, arg.address)
	if err == nil && arg.extra != nil {
		arg.extra.raw, err = traceCString(pid, arg.extra.address)
		if err == nil {
			arg.extra.path, err = tracePath(root, pid, arg.extra.dir, arg.extra.address)
		}
	}
	return arg, true, err
}

func (arg traceArgument) checkUnchanged(procRoot string, pid int) error {
	if arg.clone3 {
		var raw [8]byte
		if _, err := syscall.PtracePeekData(pid, arg.address, raw[:]); err != nil ||
			string(raw[:]) != arg.raw {
			return errors.New("syscall clone arguments changed during tracing")
		}
		return nil
	}
	raw, err := traceCString(pid, arg.address)
	if err != nil || raw != arg.raw {
		return errors.New("syscall path arguments changed during tracing")
	}
	path, err := tracePath(procRoot, pid, arg.dir, arg.address)
	if err != nil || path != arg.path {
		return errors.New("syscall path resolution changed during tracing")
	}
	if arg.extra != nil {
		return arg.extra.checkUnchanged(procRoot, pid)
	}
	return nil
}

// Unknown syscalls fail closed. The path-taking families in Linux's x86-64
// unistd_64.h are either checked below or rejected by the default branch.
func (p *tracePolicy) check(pid int, r syscall.PtraceRegs) error {
	if p.replay != nil {
		if handled, err := p.checkReplayFD(pid, r); handled {
			return err
		}
	}
	switch r.Orig_rax {
	case syscall.SYS_CLONE, sysClone3:
		flags := r.Rdi
		if r.Orig_rax == sysClone3 {
			var raw [8]byte
			if r.Rsi < uint64(len(raw)) {
				return errors.New("untraceable clone arguments")
			}
			if _, err := syscall.PtracePeekData(pid, uintptr(r.Rdi), raw[:]); err != nil {
				return errors.New("untraceable clone arguments")
			}
			flags = binary.LittleEndian.Uint64(raw[:])
		}
		if flags&cloneThread == 0 || flags&cloneUntraced != 0 {
			return errors.New("child process execution is not recorded")
		}
		return nil
	case syscall.SYS_FORK, syscall.SYS_VFORK, syscall.SYS_EXECVE, 322:
		return errors.New("child process execution is not recorded")
	case syscall.SYS_OPEN:
		return p.checkOpen(pid, -100, uintptr(r.Rdi), r.Rsi, r.Rip, r.Rbp)
	case syscall.SYS_CREAT:
		return p.checkOpen(pid, -100, uintptr(r.Rdi),
			syscall.O_WRONLY|syscall.O_CREAT|syscall.O_TRUNC, r.Rip, r.Rbp)
	case syscall.SYS_OPENAT:
		return p.checkOpen(pid, int(int32(r.Rdi)), uintptr(r.Rsi), r.Rdx, r.Rip, r.Rbp)
	case syscall.SYS_STAT, syscall.SYS_LSTAT, syscall.SYS_ACCESS:
		return p.checkPath(pid, -100, uintptr(r.Rdi), "metadata", r.Rbp)
	case syscall.SYS_NEWFSTATAT, 332, 269, 439:
		return p.checkPath(pid, int(int32(r.Rdi)), uintptr(r.Rsi), "metadata", r.Rbp)
	case syscall.SYS_FSTAT:
		return p.checkDescriptor(pid, int(r.Rdi), "metadata", r.Rbp)
	case syscall.SYS_GETDENTS, syscall.SYS_GETDENTS64:
		return p.checkDescriptor(pid, int(r.Rdi), "directory listing", r.Rbp)
	case syscall.SYS_READLINK:
		return p.checkPath(pid, -100, uintptr(r.Rdi), "symlink", r.Rbp)
	case syscall.SYS_READLINKAT:
		return p.checkPath(pid, int(int32(r.Rdi)), uintptr(r.Rsi), "symlink", r.Rbp)
	case syscall.SYS_MKDIR, syscall.SYS_UNLINK, syscall.SYS_RMDIR:
		return p.checkCacheWrite(pid, -100, uintptr(r.Rdi), r.Rbp, r.Orig_rax == syscall.SYS_MKDIR)
	case syscall.SYS_MKDIRAT, syscall.SYS_UNLINKAT:
		return p.checkCacheWrite(pid, int(int32(r.Rdi)), uintptr(r.Rsi), r.Rbp,
			r.Orig_rax == syscall.SYS_MKDIRAT)
	case syscall.SYS_RENAME:
		return p.checkCacheRename(pid, -100, uintptr(r.Rdi), -100, uintptr(r.Rsi), r.Rbp)
	case syscall.SYS_RENAMEAT:
		return p.checkCacheRename(pid, int(int32(r.Rdi)), uintptr(r.Rsi),
			int(int32(r.Rdx)), uintptr(r.R10), r.Rbp)
	case syscall.SYS_FCHMOD, syscall.SYS_FSYNC, syscall.SYS_FDATASYNC:
		path, err := os.Readlink(fmt.Sprintf("%s/%d/fd/%d", p.procRoot, pid, r.Rdi))
		if err != nil || !p.generated[path] {
			return errors.New("unrecorded output descriptor")
		}
		return nil
	case syscall.SYS_READ, syscall.SYS_PREAD64, syscall.SYS_READV:
		return p.checkReadDescriptor(pid, int(r.Rdi), r.Rbp)
	case 326: // copy_file_range
		source, sourceErr := os.Readlink(fmt.Sprintf("%s/%d/fd/%d", p.procRoot, pid, r.Rdi))
		dest, destErr := os.Readlink(fmt.Sprintf("%s/%d/fd/%d", p.procRoot, pid, r.Rdx))
		if sourceErr != nil || destErr != nil || !p.generated[source] || !p.generated[dest] ||
			!p.stageFunction(pid, r.Rbp) {
			return errors.New("unrecorded output copy")
		}
		return nil
	case syscall.SYS_PRCTL:
		if r.Rdi == compilerStart && r.Rsi == compilerMark {
			if !p.runtimeEnabled || p.compilerStarted {
				return errors.New("invalid compiler start marker")
			}
			p.compilerStarted = true
			return nil
		}
		if (r.Rdi == recorderEnter || r.Rdi == recorderExit) && r.Rsi == recorderMark {
			if !p.compilerStarted || p.recorderThreads[pid] == (r.Rdi == recorderEnter) {
				return errors.New("invalid recorder trace marker")
			}
			p.recorderThreads[pid] = r.Rdi == recorderEnter
			return nil
		}
		if r.Rdi == 0x53564d41 && r.Rsi == 0 {
			return nil
		}
		return fmt.Errorf("untraceable prctl operation: %d", r.Rdi)
	case syscall.SYS_MMAP:
		if r.R10&syscall.MAP_SHARED != 0 {
			return errors.New("shared memory may change syscall path arguments")
		}
		if r.R10&syscall.MAP_ANON == 0 {
			return p.checkReadDescriptor(pid, int(int32(r.R8)), r.Rbp)
		}
		return nil
	case syscall.SYS_WRITE, syscall.SYS_CLOSE, syscall.SYS_POLL,
		syscall.SYS_LSEEK, syscall.SYS_MPROTECT, syscall.SYS_MUNMAP,
		syscall.SYS_BRK, syscall.SYS_RT_SIGACTION, syscall.SYS_RT_SIGPROCMASK,
		syscall.SYS_RT_SIGRETURN, syscall.SYS_PWRITE64,
		syscall.SYS_WRITEV, syscall.SYS_PIPE, syscall.SYS_SCHED_YIELD,
		syscall.SYS_MREMAP, syscall.SYS_MSYNC, syscall.SYS_MINCORE, syscall.SYS_MADVISE,
		syscall.SYS_NANOSLEEP, syscall.SYS_GETPID, syscall.SYS_GETTID, syscall.SYS_TGKILL,
		syscall.SYS_FUTEX, syscall.SYS_CLOCK_GETTIME, syscall.SYS_GETTIMEOFDAY,
		syscall.SYS_SIGALTSTACK, syscall.SYS_ARCH_PRCTL, syscall.SYS_SET_TID_ADDRESS,
		syscall.SYS_SET_ROBUST_LIST, syscall.SYS_SCHED_GETAFFINITY, syscall.SYS_EXIT,
		syscall.SYS_EXIT_GROUP, syscall.SYS_EPOLL_CREATE1, syscall.SYS_EPOLL_CTL,
		syscall.SYS_EPOLL_PWAIT, syscall.SYS_PIPE2, syscall.SYS_EVENTFD2,
		syscall.SYS_GETUID, syscall.SYS_GETEUID, syscall.SYS_GETGID, syscall.SYS_GETEGID,
		syscall.SYS_GETPPID, syscall.SYS_GETCWD, syscall.SYS_UNAME, syscall.SYS_FCNTL,
		302, 318, 324, 334:
		return nil
	default:
		return fmt.Errorf("untraceable or unsupported syscall: %d", r.Orig_rax)
	}
}

func (p *tracePolicy) checkOpen(pid, dir int, address uintptr, flags, pc, frame uint64) error {
	path, err := tracePath(p.procRoot, pid, dir, address)
	if err != nil {
		return err
	}
	if p.recorderFile(path) && !p.recorderThreads[pid] {
		return fmt.Errorf("recorder control file is not a compiler input: %s", path)
	}
	if p.recorderThreads[pid] && p.globDirs[path] == "directory" &&
		flags&(syscall.O_WRONLY|syscall.O_RDWR|syscall.O_CREAT|syscall.O_TRUNC) == 0 &&
		p.inFunction(pid, frame,
			"tetra_language/compiler/driver/entryledger.(*Build).recordGlobDirectory") {
		return nil
	}
	if p.globDirs[path] == "directory" &&
		flags&(syscall.O_WRONLY|syscall.O_RDWR|syscall.O_CREAT|syscall.O_TRUNC) == 0 &&
		p.recordedGlobCall(pid, frame) {
		return nil
	}
	if flags&syscall.O_DIRECTORY != 0 {
		if p.stagePath(path) && p.stageFunction(pid, frame) {
			return nil
		}
		return fmt.Errorf("unrecorded directory listing: %s (stack=%s)", path,
			p.traceStack(pid, frame))
	}
	if _, named := runtimeStartupInputs[path]; named && p.runtimeEnabled && !p.compilerStarted &&
		p.isRuntimeSyscall(pc) {
		p.runtimeReads[path] = true
		return nil
	}
	if (path == "/proc/self/exe" || path == "/proc/thread-self/exe") &&
		!p.recorderThreads[pid] {
		return fmt.Errorf("compiler executable context is not attested: %s", path)
	}
	if flags&(syscall.O_WRONLY|syscall.O_RDWR|syscall.O_CREAT|syscall.O_TRUNC) != 0 {
		if (p.recorderThreads[pid] && (path == p.ledger || strings.HasPrefix(path,
			filepath.Join(filepath.Dir(p.ledger), "."+filepath.Base(p.ledger)+".environment-")))) ||
			p.outputs[path] || p.cacheWriteAllowed(pid, frame, path) ||
			p.elfTemporaryAllowed(pid, frame, path) || p.reportTemporaryAllowed(pid, frame, path) ||
			(p.stagePath(path) && p.stageFunction(pid, frame)) || p.publishTemporary(pid, frame, path) {
			p.generated[path] = true
			return nil
		}
		return fmt.Errorf("unrecorded write path: %s", path)
	}
	if p.files[path] || p.generated[path] ||
		(path == "/proc/self/exe" && p.recorderThreads[pid]) {
		return nil
	}
	if path == p.outputDir && p.stageFunction(pid, frame) && p.inFunction(pid, frame, "os.removeAll") {
		return nil
	}
	if p.absent[path] {
		return nil
	}
	if p.cacheMissAllowed(pid, frame, path) {
		return nil
	}
	return fmt.Errorf("unrecorded file access or missing lookup: %s (stack=%s)",
		path, p.traceStack(pid, frame))
}

func (p *tracePolicy) checkPath(pid, dir int, address uintptr, kind string, frame uint64) error {
	path, err := tracePath(p.procRoot, pid, dir, address)
	if err != nil {
		return err
	}
	if p.recorderFile(path) && !p.recorderThreads[pid] {
		return fmt.Errorf("recorder control file is not a compiler input: %s", path)
	}
	if kind == "symlink" && (path == "/proc/self/exe" || path == "/proc/thread-self/exe") {
		if p.recorderThreads[pid] {
			return nil
		}
		return fmt.Errorf("compiler executable context is not attested: %s", path)
	}
	if _, named := runtimeStartupInputs[path]; named && p.compilerStarted {
		return fmt.Errorf("unrecorded %s access: %s", kind, path)
	}
	if kind == "metadata" && p.globDirs[path] != "" &&
		p.recordedGlobCall(pid, frame) {
		return nil
	}
	if kind == "metadata" && p.present[path] &&
		(p.inFunction(pid, frame, "tetra_language/compiler/frontend/module.resolveModuleMatchesInRoot") ||
			p.inFunction(pid, frame, "tetra_language/compiler/frontend/module.resolveModulePathInRoot")) {
		return nil
	}
	if p.absent[path] || p.generated[path] {
		return nil
	}
	if p.recorderThreads[pid] {
		return nil
	}
	if p.stagePath(path) && p.stageFunction(pid, frame) {
		return nil
	}
	if path == p.outputDir && p.stageFunction(pid, frame) && p.inFunction(pid, frame, "os.removeAll") {
		return nil
	}
	if p.outputs[path] && p.stageFunction(pid, frame) {
		return nil
	}
	if kind == "metadata" && p.cacheMetadataAllowed(pid, frame, path) {
		return nil
	}
	if kind == "metadata" && p.cacheDirWalks[path] &&
		p.inFunction(pid, frame, "tetra_language/compiler/driver/cache.cacheDir") {
		return nil
	}
	if kind == "metadata" && p.outputs[path] && p.inFunction(pid, frame,
		"tetra_language/compiler/link/format/elf.writeExecutableFile") {
		return nil
	}
	if kind == "metadata" && p.outputs[path] && p.reportWriter(pid, frame) {
		return nil
	}
	return fmt.Errorf("unrecorded %s access: %s (compiler_started=%t stack=%s)",
		kind, path, p.compilerStarted, p.traceStack(pid, frame))
}

func (p *tracePolicy) traceStack(pid int, frame uint64) string {
	var names []string
	for range 32 {
		var raw [16]byte
		if frame == 0 {
			break
		}
		if _, err := syscall.PtracePeekData(pid, uintptr(frame), raw[:]); err != nil {
			break
		}
		next, pc := binary.LittleEndian.Uint64(raw[:8]), binary.LittleEndian.Uint64(raw[8:])
		if pc != 0 && p.goFunctions != nil {
			if fn := p.goFunctions.PCToFunc(pc - 1); fn != nil {
				names = append(names, fn.Name)
			}
		}
		if next <= frame || next-frame > 8*1024*1024 {
			break
		}
		frame = next
	}
	return strings.Join(names, ",")
}

func (p *tracePolicy) checkDescriptor(pid, fd int, kind string, frame uint64) error {
	if fd <= 2 && kind == "metadata" {
		return nil
	}
	path, err := os.Readlink(fmt.Sprintf("%s/%d/fd/%d", p.procRoot, pid, fd))
	if err != nil {
		return fmt.Errorf("untraceable %s descriptor: %d", kind, fd)
	}
	if p.stagePath(path) && p.stageFunction(pid, frame) {
		return nil
	}
	if p.recorderThreads[pid] && p.globDirs[path] == "directory" &&
		p.inFunction(pid, frame,
			"tetra_language/compiler/driver/entryledger.(*Build).recordGlobDirectory") {
		return nil
	}
	if p.globDirs[path] == "directory" &&
		(kind == "metadata" || kind == "directory listing") &&
		p.recordedGlobCall(pid, frame) {
		return nil
	}
	if kind == "metadata" && p.generated[path] {
		return nil
	}
	if kind == "metadata" && p.recorderThreads[pid] {
		return nil
	}
	if kind == "metadata" && p.files[path] && p.inFunction(pid, frame, "os.ReadFile") {
		return nil
	}
	return fmt.Errorf("unrecorded %s access: %s", kind, path)
}

func (p *tracePolicy) checkReadDescriptor(pid, fd int, frame uint64) error {
	if fd == 3 && (p.inFunctionSuffix(pid, frame, ".runWorkerDescriptor") ||
		(!p.compilerStarted && p.inFunctionSuffix(pid, frame, ".markReplayStart"))) {
		return nil
	}
	if fd <= 2 {
		return fmt.Errorf("unrecorded input descriptor: %d", fd)
	}
	path, err := os.Readlink(fmt.Sprintf("%s/%d/fd/%d", p.procRoot, pid, fd))
	if err != nil {
		return fmt.Errorf("untraceable input descriptor: %d", fd)
	}
	if p.recorderFile(path) && !p.recorderThreads[pid] {
		return fmt.Errorf("recorder control file is not a compiler input: %s", path)
	}
	if p.files[path] || (p.generated[path] && (path != p.ledger || p.recorderThreads[pid])) ||
		(p.recorderThreads[pid] && path == p.binaryPath) ||
		(path == "anon_inode:[eventfd]" && p.eventfds[fd]) {
		return nil
	}
	return fmt.Errorf("unrecorded input descriptor: %s", path)
}

func (p *tracePolicy) recorderFile(path string) bool {
	return p.ledger != "" && (path == p.ledger || strings.HasPrefix(path,
		filepath.Join(filepath.Dir(p.ledger), "."+filepath.Base(p.ledger)+".environment-")))
}

func (p *tracePolicy) recordedGlobCall(pid int, frame uint64) bool {
	return p.inFunction(pid, frame, "path/filepath.glob") &&
		p.inFunction(pid, frame, "tetra_language/compiler/driver/entryledger/capture.Glob")
}

// Go's os.ReadFile calls f.Stat only to size its read buffer. It does not
// return that metadata to the caller. A direct compiler f.Stat stays forbidden.
func (p *tracePolicy) inFunction(pid int, frame uint64, name string) bool {
	return p.inFunctionMatching(pid, frame, func(found string) bool { return found == name })
}

func (p *tracePolicy) inFunctionSuffix(pid int, frame uint64, suffix string) bool {
	return p.inFunctionMatching(pid, frame, func(found string) bool {
		return strings.HasSuffix(found, suffix)
	})
}

func (p *tracePolicy) inFunctionMatching(pid int, frame uint64, match func(string) bool) bool {
	if p.goFunctions == nil {
		return false
	}
	for range 64 {
		var raw [16]byte
		if frame == 0 {
			return false
		}
		if _, err := syscall.PtracePeekData(pid, uintptr(frame), raw[:]); err != nil {
			return false
		}
		next := binary.LittleEndian.Uint64(raw[:8])
		pc := binary.LittleEndian.Uint64(raw[8:])
		if pc != 0 {
			if fn := p.goFunctions.PCToFunc(pc - 1); fn != nil && match(fn.Name) {
				return true
			}
		}
		if next <= frame || next-frame > 8*1024*1024 {
			return false
		}
		frame = next
	}
	return false
}

func (p *tracePolicy) cacheWriteAllowed(pid int, frame uint64, path string) bool {
	for root := range p.cacheRoots {
		if _, ok := relativeWithin(root, path); ok && p.inFunction(pid, frame,
			"tetra_language/compiler/driver/cache.storeCachedObjectAtPath") {
			return true
		}
	}
	return false
}

func (p *tracePolicy) cacheMissAllowed(pid int, frame uint64, path string) bool {
	name := strings.TrimSuffix(filepath.Base(path), ".tobj")
	if len(name) != 64 || name == filepath.Base(path) || !validDigest(name) {
		return false
	}
	for root := range p.cacheRoots {
		if _, ok := relativeWithin(root, path); ok && p.inFunction(pid, frame,
			"tetra_language/compiler/driver/cache.loadCachedObjectAtPath") {
			return true
		}
	}
	return false
}

func (p *tracePolicy) cacheMetadataAllowed(pid int, frame uint64, path string) bool {
	if p.cacheWriteAllowed(pid, frame, path) {
		return true
	}
	for root := range p.cacheRoots {
		if path == filepath.Dir(root) && p.inFunction(pid, frame,
			"tetra_language/compiler/driver/cache.storeCachedObjectAtPath") {
			return true
		}
	}
	return p.cacheScratchParent(pid, frame, path)
}

// A redirected cache lives under the verify scratch root, where the directories above the cache
// root do not exist before the first store creates them.
func (p *tracePolicy) cacheScratchParent(pid int, frame uint64, path string) bool {
	if _, ok := relativeWithin(p.cacheScratch, path); !ok {
		return false
	}
	for root := range p.cacheRoots {
		if _, ok := relativeWithin(path, root); ok && p.inFunction(pid, frame,
			"tetra_language/compiler/driver/cache.storeCachedObjectAtPath") {
			return true
		}
	}
	return false
}

func (p *tracePolicy) elfTemporaryAllowed(pid int, frame uint64, path string) bool {
	if !strings.HasPrefix(filepath.Base(path), ".tetra-elf-") ||
		!p.inFunction(pid, frame, "tetra_language/compiler/link/format/elf.writeExecutableFile") {
		return false
	}
	if p.stagePath(path) && p.stageFunction(pid, frame) {
		return true
	}
	for output := range p.outputs {
		if filepath.Dir(path) == filepath.Dir(output) {
			return true
		}
	}
	return false
}

func (p *tracePolicy) reportWriter(pid int, frame uint64) bool {
	for _, name := range []string{"tetra_language/compiler/driver.writeReport",
		"tetra_language/compiler/driver.writeReportBytes",
		"tetra_language/compiler/driver/buildnative.writeAtomicNativeSidecarMode"} {
		if p.inFunction(pid, frame, name) {
			return true
		}
	}
	return false
}

func (p *tracePolicy) reportTemporaryAllowed(pid int, frame uint64, path string) bool {
	if !strings.HasSuffix(path, ".tmp") || !p.reportWriter(pid, frame) {
		return false
	}
	if p.stagePath(path) && p.stageFunction(pid, frame) {
		return true
	}
	for output := range p.outputs {
		if strings.HasPrefix(path, output+".") || strings.HasPrefix(path,
			filepath.Join(filepath.Dir(output), "."+filepath.Base(output)+".")) {
			return true
		}
	}
	return false
}

func (p *tracePolicy) checkCacheWrite(pid, dir int, addr uintptr, frame uint64, mkdir bool) error {
	path, err := tracePath(p.procRoot, pid, dir, addr)
	if err != nil {
		return err
	}
	if !p.cacheWriteAllowed(pid, frame, path) && !(mkdir && p.isStageRoot(pid, frame, path)) &&
		!(mkdir && p.cacheScratchParent(pid, frame, path)) &&
		!(p.stagePath(path) && p.stageFunction(pid, frame)) &&
		!(p.generated[path] && (p.elfTemporaryAllowed(pid, frame, path) ||
			p.reportTemporaryAllowed(pid, frame, path) || p.publishTemporary(pid, frame, path))) {
		return fmt.Errorf("unrecorded write path: %s", path)
	}
	return nil
}

func (p *tracePolicy) checkCacheRename(pid, oldDir int, oldAddress uintptr,
	newDir int, newAddress uintptr, frame uint64) error {
	oldPath, err := tracePath(p.procRoot, pid, oldDir, oldAddress)
	if err != nil {
		return err
	}
	newPath, err := tracePath(p.procRoot, pid, newDir, newAddress)
	if err != nil {
		return err
	}
	cache := p.cacheWriteAllowed(pid, frame, oldPath) && p.cacheWriteAllowed(pid, frame, newPath)
	elf := p.elfTemporaryAllowed(pid, frame, oldPath) && p.outputs[newPath]
	report := p.reportTemporaryAllowed(pid, frame, oldPath) && p.outputs[newPath]
	stage := p.stageFunction(pid, frame) &&
		(p.stagePath(oldPath) || p.publishTemporary(pid, frame, oldPath)) &&
		(p.stagePath(newPath) || p.outputs[newPath])
	if !p.generated[oldPath] || (!cache && !elf && !report && !stage) {
		return fmt.Errorf("unrecorded rename: %s to %s", oldPath, newPath)
	}
	p.generated[newPath] = true
	return nil
}

func (p *tracePolicy) stageFunction(pid int, frame uint64) bool {
	return p.inFunction(pid, frame, "tetra_language/compiler/driver.buildAutoMemoryRuntimeTransaction")
}

func (p *tracePolicy) isStageRoot(pid int, frame uint64, path string) bool {
	const prefix = ".tetra-v2-build-"
	name := filepath.Base(path)
	if filepath.Dir(path) != p.outputDir || !strings.HasPrefix(name, prefix) ||
		len(name) == len(prefix) || !p.stageFunction(pid, frame) {
		return false
	}
	for _, digit := range name[len(prefix):] {
		if digit < '0' || digit > '9' {
			return false
		}
	}
	return true
}

func (p *tracePolicy) stagePath(path string) bool {
	for root := range p.stagingRoots {
		if _, ok := relativeWithin(root, path); ok {
			return true
		}
	}
	return false
}

func (p *tracePolicy) publishTemporary(pid int, frame uint64, path string) bool {
	return filepath.Dir(path) == p.outputDir &&
		strings.HasPrefix(filepath.Base(path), ".tetra-publish-") &&
		p.inFunction(pid, frame, "tetra_language/compiler/driver.(*memoryDefaultPublicationV10).publish")
}

func tracePath(procRoot string, pid, dir int, address uintptr) (string, error) {
	name, err := traceCString(pid, address)
	if err != nil {
		return "", err
	}
	if filepath.IsAbs(name) {
		return filepath.Clean(name), nil
	}
	base := fmt.Sprintf("%s/%d/cwd", procRoot, pid)
	if dir != -100 {
		base = fmt.Sprintf("%s/%d/fd/%d", procRoot, pid, dir)
	}
	root, err := os.Readlink(base)
	if err != nil {
		return "", errors.New("untraceable relative syscall path")
	}
	return filepath.Join(root, name), nil
}

func traceCString(pid int, address uintptr) (string, error) {
	var path []byte
	for len(path) < 4096 {
		var word [8]byte
		if _, err := syscall.PtracePeekData(pid, address+uintptr(len(path)), word[:]); err != nil {
			return "", errors.New("untraceable syscall path")
		}
		for _, b := range word {
			if b == 0 {
				return string(path), nil
			}
			path = append(path, b)
		}
	}
	return "", errors.New("syscall path exceeds trace limit")
}
