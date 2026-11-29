//go:build linux

package mutate

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"

	"tetra_language/tools/internal/verify"
	"tetra_language/tools/internal/verify/admission"
	verifyexec "tetra_language/tools/internal/verify/exec"
	"tetra_language/tools/internal/verify/slot"
)

// WatchLease holds a sealed image until Release is called. Acquire must capture
// the current live image and reserve it, not return an old or mutable slot.
type WatchLease struct {
	Source  Source
	Release func() error
}

// Binary identifies a compiled test package by content.
type Binary struct {
	Path, SHA256 string
}

// Prepared describes a completed watch build. The slot is released before
// Publish starts, so these binaries are informational and cannot be reused.
// Release is idempotent; Watch calls it when publication ends or is canceled.
type Prepared struct {
	Source         Source
	Tests          []Test
	EnvironmentKey string
	Binaries       map[string]Binary
	Release        func() error
	releaseSlot    func() error
}

// WatchOptions supply the same Go environment and executor as verify run.
// Preempt must register with the machine-wide real-request queue on each call;
// it must return an already-closed channel when a real request is pending.
type WatchOptions struct {
	LiveRoot, WorkDir, RunKey string
	Tests                     []Test
	Services                  verify.Services
	Env                       []string
	MemoryMiB                 int
	CompileBudget             time.Duration
	Preempt                   func() <-chan struct{}
	PreemptContext            func(context.Context) (<-chan struct{}, error)
	Acquire                   func(context.Context) (WatchLease, error)
	// Publish must return when its context is canceled and must not start
	// detached work. Its binaries may be removed as soon as it is canceled.
	Publish func(context.Context, Prepared) error
	Ready   func()
	OnEvent func(string)
}

var errNewSave = errors.New("another save arrived")

type watchCompileFailure struct{ error }

// A fault in an in-flight attempt still matters after a new save cancels it.
type watchBuildFault struct{ error }

func (fault watchBuildFault) Unwrap() error { return fault.error }

type watchBuildResult struct {
	prepared Prepared
	err      error
}

// The monitor stays in the admitted scope. It kills the isolated build process
// group when either the watch owner closes the pipe or the build leader exits.
const watchBuildSupervisor = `
import os, select, signal, sys
fd = int(sys.argv[1])
status = int(sys.argv[2])
os.set_inheritable(status, False)
worker = os.getpid()
if os.getpgrp() != worker:
    os.setpgid(0, 0)
pidfd = os.pidfd_open(worker)
ready_r, ready_w = os.pipe()
monitor = os.fork()
if monitor == 0:
    os.close(status)
    os.close(ready_r)
    try:
        os.setsid()
        poll = select.poll()
        poll.register(fd, select.POLLIN | select.POLLHUP | select.POLLERR)
        poll.register(pidfd, select.POLLIN | select.POLLHUP | select.POLLERR)
        os.write(ready_w, b"1")
        os.close(ready_w)
        poll.poll()
        try:
            os.killpg(worker, signal.SIGKILL)
        except ProcessLookupError:
            pass
    finally:
        os._exit(0)
os.close(ready_w)
if os.read(ready_r, 1) != b"1":
    sys.exit(125)
os.close(ready_r)
os.close(pidfd)
os.close(fd)
os.write(status, b"1")
try:
    os.execvp(sys.argv[3], sys.argv[3:])
except BaseException:
    os.write(status, b"0")
    raise
`

// Watch is foreground-only. A save starts cold, preemptible compilation. A
// newer save cancels the old build. It never runs tests or writes receipts.
func Watch(ctx context.Context, options WatchOptions) error {
	if options.Services.Executor == nil || (options.Preempt == nil && options.PreemptContext == nil) ||
		options.Acquire == nil ||
		options.Publish == nil || options.RunKey == "" || options.MemoryMiB < 0 {
		return errors.New("watch needs a capacity executor, queue notification and image callbacks")
	}
	if err := validateTests(options.Tests, nil, false); err != nil {
		return err
	}
	if err := checkWorkDir(options.LiveRoot, options.WorkDir); err != nil {
		return err
	}
	if err := checkEnvironment(options.LiveRoot, options.Env); err != nil {
		return err
	}
	watcher, err := newSaveWatcher(options.LiveRoot)
	if err != nil {
		return err
	}
	defer watcher.close()
	return watchSaves(ctx, options, watcher)
}

func watchSaves(ctx context.Context, options WatchOptions, watcher *saveWatcher) error {
	if options.Ready != nil {
		options.Ready()
	}
	pending := false
	var publication <-chan error
	for {
		// A canceled publisher may still be returning. Do not start another one;
		// the publisher no longer owns a slot or a compiler capacity lease.
		if publication != nil {
			select {
			case err := <-publication:
				publication = nil
				if err != nil && !errors.Is(err, context.Canceled) {
					return err
				}
			case <-watcher.saves:
				pending = true
			case <-ctx.Done():
				return ctx.Err()
			case err := <-watcher.errs:
				return err
			}
			continue
		}
		if !pending {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case err := <-watcher.errs:
				return err
			case <-watcher.saves:
			}
		}
		restarting := pending
		pending = false
		buildCtx, cancel := context.WithCancelCause(ctx)
		var preempt <-chan struct{}
		if options.PreemptContext != nil {
			var err error
			preempt, err = options.PreemptContext(buildCtx)
			if err != nil {
				cancel(err)
				return err
			}
		} else {
			preempt = options.Preempt()
		}
		if preempt == nil {
			cancel(nil)
			return errors.New("watch queue notification is unavailable")
		}
		select {
		case <-preempt:
			if options.OnEvent != nil {
				options.OnEvent("real request pending; save skipped")
			}
			cancel(nil)
			continue
		default:
		}
		if restarting {
			select {
			case <-ctx.Done():
				cancel(ctx.Err())
				return ctx.Err()
			case err := <-watcher.errs:
				cancel(err)
				return err
			default:
			}
			// The next capture can see a save already queued during cleanup.
			// Leave later saves to cancel it through the normal path.
			select {
			case <-watcher.saves:
			default:
			}
		}
		done := make(chan watchBuildResult, 1)
		go func() {
			prepared, err := buildWatch(buildCtx, options)
			done <- watchBuildResult{prepared, err}
		}()
		var outcome watchBuildResult
		var stopErr error
		select {
		case outcome = <-done:
		case <-watcher.saves:
			pending = true
			outcome = reapWatchBuildForSave(done, cancel, options.OnEvent)
			if outcome.err == nil {
				cancel(errNewSave)
			}
		case <-preempt:
			if options.OnEvent != nil {
				options.OnEvent("real request canceled the build")
			}
			cancel(errPreempted)
			outcome = <-done
		case <-ctx.Done():
			cancel(ctx.Err())
			stopErr = ctx.Err()
			outcome = <-done
		case stopErr = <-watcher.errs:
			cancel(stopErr)
			outcome = <-done
		}
		cause := context.Cause(buildCtx)
		if errors.Is(outcome.err, admission.ErrScopeUncertain) {
			cancel(nil)
			return outcome.err
		}
		if stopErr != nil {
			cancel(nil)
			if outcome.prepared.Release != nil {
				stopErr = errors.Join(stopErr, outcome.prepared.Release())
			}
			return stopErr
		}
		if cause == errNewSave {
			var fault watchBuildFault
			if errors.As(outcome.err, &fault) {
				cancel(nil)
				return outcome.err
			}
		}
		if (cause == nil || cause == errNewSave) &&
			supersededWatchCompile(outcome.err, pending, watcher.saves) {
			pending = true
			cancel(errNewSave)
			if options.OnEvent != nil {
				options.OnEvent(outcome.err.Error())
			}
			continue
		}
		if cause != nil {
			cancel(nil)
			if outcome.prepared.Release != nil {
				if err := outcome.prepared.Release(); err != nil {
					return err
				}
			}
			continue
		}
		if outcome.err != nil {
			cancel(nil)
			return outcome.err
		}
		// A publisher must not hold a slot while a real request is waiting.
		if err := outcome.prepared.releaseSlot(); err != nil {
			cancel(nil)
			return errors.Join(err, outcome.prepared.Release())
		}
		// Keep the queue notification armed through publication.
		select {
		case <-watcher.saves:
			pending = true
			cancel(errNewSave)
		case <-preempt:
			cancel(errPreempted)
		case <-ctx.Done():
			stopErr = ctx.Err()
			cancel(stopErr)
		default:
			done := make(chan error, 1)
			go func() {
				err := options.Publish(buildCtx, outcome.prepared)
				done <- errors.Join(err, outcome.prepared.Release())
			}()
			select {
			case err := <-done:
				cancel(nil)
				if err != nil {
					return err
				}
				continue
			case <-watcher.saves:
				pending = true
				cancel(errNewSave)
			case <-preempt:
				cancel(errPreempted)
				if options.OnEvent != nil {
					options.OnEvent("real request canceled publication")
				}
			case <-ctx.Done():
				stopErr = ctx.Err()
				cancel(stopErr)
			case stopErr = <-watcher.errs:
				cancel(stopErr)
			}
			publication = done
		}
		if err := outcome.prepared.Release(); err != nil {
			return errors.Join(stopErr, err)
		}
		if stopErr != nil {
			return stopErr
		}
	}
}

func reapWatchBuildForSave(done <-chan watchBuildResult, cancel context.CancelCauseFunc,
	onEvent func(string),
) watchBuildResult {
	// A queued result is already final. A save must not hide its faults.
	select {
	case outcome := <-done:
		return outcome
	default:
	}
	if onEvent != nil {
		onEvent("new save canceled the previous build")
	}
	cancel(errNewSave)
	return <-done
}

func supersededWatchCompile(err error, pending bool, saves <-chan struct{}) bool {
	// A joined error also reports a fault and must never qualify.
	if _, ok := err.(watchCompileFailure); !ok {
		return false
	}
	if pending {
		return true
	}
	select {
	case <-saves:
		return true
	default:
		return false
	}
}

// EnvironmentKey does not expose environment values in the watch manifest.
func EnvironmentKey(env []string) string {
	ordered := append([]string(nil), env...)
	sort.Strings(ordered)
	raw, _ := json.Marshal(ordered)
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func buildWatch(ctx context.Context, options WatchOptions) (prepared Prepared, err error) {
	attemptCtx := ctx
	lease, err := options.Acquire(ctx)
	if err != nil {
		return prepared, err
	}
	if lease.Release == nil {
		return prepared, watchBuildFault{errors.New("watch image has no release callback")}
	}
	var dir string
	var slotOnce sync.Once
	var slotErr error
	releaseSlot := func() error {
		slotOnce.Do(func() { slotErr = lease.Release() })
		return slotErr
	}
	uncertain := false
	defer func() {
		if err == nil || uncertain {
			return
		}
		var removeErr error
		if dir != "" {
			removeErr = os.RemoveAll(dir)
		}
		if cleanupErr := errors.Join(removeErr, releaseSlot()); cleanupErr != nil {
			fault := watchBuildFault{cleanupErr}
			if err == context.Canceled && context.Cause(attemptCtx) == errNewSave {
				err = fault
			} else {
				err = errors.Join(err, fault)
			}
		}
	}()
	if err = checkSource(ctx, lease.Source); err != nil {
		return prepared, err
	}
	dir, err = os.MkdirTemp(options.WorkDir, "watch-")
	if err != nil {
		return prepared, watchBuildFault{err}
	}
	env := watchEnvironment(options.Env, lease.Source.Root)
	prepared = Prepared{Source: lease.Source, Tests: append([]Test(nil), options.Tests...),
		EnvironmentKey: EnvironmentKey(env), Binaries: map[string]Binary{}, releaseSlot: releaseSlot}
	var once sync.Once
	var releaseErr error
	prepared.Release = func() error {
		once.Do(func() { releaseErr = errors.Join(releaseSlot(), os.RemoveAll(dir)) })
		return releaseErr
	}
	if options.CompileBudget > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, options.CompileBudget)
		defer cancel()
	}
	for _, test := range options.Tests {
		if _, exists := prepared.Binaries[test.Package]; exists {
			continue
		}
		path := filepath.Join(dir, fmt.Sprintf("test-%d", len(prepared.Binaries)))
		var stderr limitedBuffer
		ownerRead, ownerWrite, pipeErr := os.Pipe()
		if pipeErr != nil {
			return Prepared{}, watchBuildFault{pipeErr}
		}
		statusRead, statusWrite, pipeErr := os.Pipe()
		if pipeErr != nil {
			_ = ownerRead.Close()
			_ = ownerWrite.Close()
			return Prepared{}, watchBuildFault{pipeErr}
		}
		stopPipe := context.AfterFunc(ctx, func() { _ = ownerWrite.Close() })
		job := verifyexec.Job{RunKey: options.RunKey, Name: "watch " + test.Package,
			Class: "cold", Argv: []string{"/usr/bin/python3", "-c", watchBuildSupervisor,
				"6", "7", "go", "test", "-c", "-p=1", "-o", path, test.Package},
			Dir: lease.Source.Root, Env: env, CompilerWeight: 1,
			MemoryMiB: options.MemoryMiB, Stderr: &stderr,
			InheritedFiles: []*os.File{ownerRead, statusWrite}}
		out, runErr := options.Services.Executor.Run(ctx, job)
		stopPipe()
		_ = ownerRead.Close()
		_ = ownerWrite.Close()
		_ = statusWrite.Close()
		goStarted := runErr == nil && out.ExitCode == 1 && watchGoStarted(statusRead)
		_ = statusRead.Close()
		if runErr != nil {
			if errors.Is(runErr, admission.ErrScopeUncertain) {
				uncertain = true
				return Prepared{}, fmt.Errorf("watch retained %s and image %s: %w",
					dir, lease.Source.Root, runErr)
			}
			if errors.Is(ctx.Err(), context.DeadlineExceeded) {
				return Prepared{}, watchBuildFault{errors.Join(runErr, fmt.Errorf("watch build %s: %w",
					test.Package, ctx.Err()))}
			}
			if runErr == context.Canceled {
				return Prepared{}, runErr
			}
			return Prepared{}, watchBuildFault{runErr}
		}
		if err := ctx.Err(); err != nil {
			if errors.Is(err, context.DeadlineExceeded) {
				return Prepared{}, watchBuildFault{err}
			}
			if context.Cause(ctx) != errNewSave || out.ExitCode <= 0 {
				return Prepared{}, err
			}
		}
		if out.ExitCode != 0 || stderr.truncated {
			failure := fmt.Errorf("watch build %s failed (exit %d): %s",
				test.Package, out.ExitCode, stderr.buf.String())
			if goStarted && !out.CPUBudgetExceeded && !stderr.truncated {
				return Prepared{}, watchCompileFailure{failure}
			}
			return Prepared{}, watchBuildFault{failure}
		}
		file, openErr := os.Open(path)
		if openErr != nil {
			return Prepared{}, watchBuildFault{openErr}
		}
		hash := sha256.New()
		_, hashErr := io.Copy(hash, file)
		closeErr := file.Close()
		if hashErr != nil || closeErr != nil {
			return Prepared{}, watchBuildFault{errors.Join(hashErr, closeErr)}
		}
		prepared.Binaries[test.Package] = Binary{Path: path, SHA256: hex.EncodeToString(hash.Sum(nil))}
	}
	if err = slot.CheckExceptions(lease.Source.Root, lease.Source.Image.Exceptions); err != nil {
		return Prepared{}, watchBuildFault{err}
	}
	return prepared, nil
}

func watchGoStarted(status *os.File) bool {
	// The marker is private to this attempt. A successful exec closes the
	// pipe; an exec error writes a second byte. Never wait for a writer.
	fd := int(status.Fd())
	if err := syscall.SetNonblock(fd, true); err != nil {
		return false
	}
	var marker [2]byte
	n, err := syscall.Read(fd, marker[:])
	if err != nil || n != 1 || marker[0] != '1' {
		return false
	}
	n, err = syscall.Read(fd, marker[:])
	return err == nil && n == 0
}

func watchEnvironment(env []string, slotRoot string) []string {
	result := make([]string, 0, len(env)+1)
	for _, item := range env {
		if !strings.HasPrefix(item, "PWD=") {
			result = append(result, item)
		}
	}
	return append(result, "PWD="+slotRoot)
}
