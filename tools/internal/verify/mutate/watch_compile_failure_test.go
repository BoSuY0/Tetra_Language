//go:build linux

package mutate

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"tetra_language/tools/internal/verify"
	"tetra_language/tools/internal/verify/admission"
	verifyexec "tetra_language/tools/internal/verify/exec"
	"tetra_language/tools/internal/verify/slot"
)

func TestWatchQueuedCompileFailureOrdering(t *testing.T) {
	compile := watchCompileFailure{errors.New("watch build ./p failed (exit 1): syntax error")}
	for _, tc := range []struct {
		name string
		err  error
		want bool
	}{
		{"compile failure", compile, true},
		{"cleanup added to compile failure", errors.Join(compile, os.ErrPermission), false},
		{"admission failure", watchBuildFault{os.ErrPermission}, false},
		{"scope uncertain", errors.Join(context.Canceled, admission.ErrScopeUncertain), false},
		{"timeout", context.DeadlineExceeded, false},
	} {
		for _, saveFirst := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/save_first=%t", tc.name, saveFirst), func(t *testing.T) {
				done := make(chan watchBuildResult, 1)
				done <- watchBuildResult{err: tc.err}
				saves := make(chan struct{}, 1)
				saves <- struct{}{}
				ctx, cancel := context.WithCancelCause(context.Background())
				defer cancel(nil)
				var outcome watchBuildResult
				if saveFirst {
					<-saves
					outcome = reapWatchBuildForSave(done, cancel, func(msg string) { t.Fatal(msg) })
				} else {
					outcome = <-done
				}
				if context.Cause(ctx) != nil || outcome.err != tc.err {
					t.Fatalf("queued result was changed: %v, cause %v", outcome.err, context.Cause(ctx))
				}
				if got := supersededWatchCompile(outcome.err, saveFirst, saves); got != tc.want {
					t.Fatalf("superseded = %t, want %t", got, tc.want)
				}
				if !saveFirst && !tc.want && len(saves) != 1 {
					t.Fatal("a fatal result consumed the save")
				}
			})
		}
	}
	if supersededWatchCompile(compile, false, make(chan struct{}, 1)) {
		t.Fatal("a compile failure with no pending save was discarded")
	}
}

type watchFailureExecutor func(context.Context, verifyexec.Job) (verifyexec.Outcome, error)

func (executor watchFailureExecutor) Run(
	ctx context.Context, job verifyexec.Job,
) (verifyexec.Outcome, error) {
	return executor(ctx, job)
}

func TestWatchBuildClassifiesCompileFailures(t *testing.T) {
	root, image := newWatchBurstImage(t)
	for _, tc := range []struct {
		name, marker              string
		out                       verifyexec.Outcome
		runErr, releaseErr        error
		cancelOnReturn            bool
		wantCompile, wantRunFault bool
	}{
		{name: "ordinary", marker: "1", out: verifyexec.Outcome{ExitCode: 1}, wantCompile: true},
		{name: "ordinary after save", marker: "1", out: verifyexec.Outcome{ExitCode: 1},
			cancelOnReturn: true, wantCompile: true},
		{name: "no marker", out: verifyexec.Outcome{ExitCode: 1}, wantRunFault: true},
		{name: "exec failure", marker: "10", out: verifyexec.Outcome{ExitCode: 1}, wantRunFault: true},
		{name: "supervisor failure after save", out: verifyexec.Outcome{ExitCode: 125},
			cancelOnReturn: true, wantRunFault: true},
		{name: "compile plus cleanup", marker: "1", out: verifyexec.Outcome{ExitCode: 1},
			releaseErr: os.ErrPermission, wantRunFault: true},
		{name: "cancellation plus cleanup", runErr: context.Canceled, releaseErr: os.ErrPermission,
			cancelOnReturn: true, wantRunFault: true},
		{name: "plain cancellation", runErr: context.Canceled, cancelOnReturn: true},
		{name: "admission failure", marker: "1", out: verifyexec.Outcome{ExitCode: 1},
			runErr: os.ErrPermission, cancelOnReturn: true, wantRunFault: true},
		{name: "timeout", runErr: context.DeadlineExceeded, wantRunFault: true},
		{name: "budget exceeded", marker: "1",
			out:          verifyexec.Outcome{ExitCode: 1, CPUBudgetExceeded: true},
			wantRunFault: true},
		{name: "scope uncertain", runErr: admission.ErrScopeUncertain},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancelCause(context.Background())
			defer cancel(nil)
			work, err := os.MkdirTemp(root, "work-")
			if err != nil {
				t.Fatal(err)
			}
			releases := 0
			_, err = buildWatch(ctx, WatchOptions{WorkDir: work, RunKey: "watch-compile-failure",
				Tests: []Test{{Package: "./p", Name: "TestEdit"}},
				Acquire: func(context.Context) (WatchLease, error) {
					return WatchLease{
						Source:  Source{Root: image, Image: slot.Image{Sealed: true, Digest: "image"}},
						Release: func() error { releases++; return tc.releaseErr }}, nil
				},
				Services: verify.Services{Executor: watchFailureExecutor(func(_ context.Context,
					job verifyexec.Job,
				) (verifyexec.Outcome, error) {
					if len(job.InheritedFiles) != 2 {
						t.Fatalf("expected an owner pipe and a status pipe; got %d descriptors",
							len(job.InheritedFiles),
						)
					}
					if _, err := io.WriteString(job.InheritedFiles[1], tc.marker); err != nil {
						t.Fatal(err)
					}
					if _, err := io.WriteString(job.Stderr, "syntax error\n"); err != nil {
						t.Fatal(err)
					}
					if tc.cancelOnReturn {
						cancel(errNewSave)
					}
					return tc.out, tc.runErr
				})},
			})
			_, compile := err.(watchCompileFailure)
			var fault watchBuildFault
			if err == nil || compile != tc.wantCompile || errors.As(err, &fault) != tc.wantRunFault {
				t.Fatalf("build error = %v, compile failure = %t, typed fault = %t",
					err, compile, errors.As(err, &fault),
				)
			}
			if tc.out.ExitCode != 0 && tc.runErr == nil && !strings.HasPrefix(err.Error(),
				fmt.Sprintf("watch build ./p failed (exit %d): syntax error\n", tc.out.ExitCode)) {
				t.Fatalf("build diagnostic changed: %v", err)
			}
			if tc.releaseErr != nil && !errors.Is(err, tc.releaseErr) {
				t.Fatalf("cleanup diagnostic was lost: %v", err)
			}
			if tc.runErr == context.Canceled && tc.releaseErr != nil && errors.Is(err, context.Canceled) {
				t.Fatalf("save cancellation would hide the cleanup diagnostic: %v", err)
			}
			if tc.runErr == admission.ErrScopeUncertain {
				if releases != 0 || !errors.Is(err, tc.runErr) {
					t.Fatalf("uncertain scope returned %v and released the slot %d times", err, releases)
				}
			} else if releases != 1 {
				t.Fatalf("released slot %d times, want 1", releases)
			}
		})
	}
}

func TestWatchSupervisorMarksOnlySuccessfulExec(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		want bool
	}{
		{"launched command exits 1 with status descriptor closed", []string{"/bin/sh", "-c",
			"test ! -e /proc/self/fd/4 && exit 1; exit 2"}, true},
		{"exec fails and Python exits 1", []string{t.TempDir()}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ownerRead, ownerWrite, err := os.Pipe()
			if err != nil {
				t.Fatal(err)
			}
			defer ownerRead.Close()
			defer ownerWrite.Close()
			statusRead, statusWrite, err := os.Pipe()
			if err != nil {
				t.Fatal(err)
			}
			defer statusRead.Close()
			defer statusWrite.Close()
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			args := append([]string{"-c", watchBuildSupervisor, "3", "4"}, tc.args...)
			cmd := exec.CommandContext(ctx, "/usr/bin/python3", args...)
			cmd.ExtraFiles = []*os.File{ownerRead, statusWrite}
			output, err := cmd.CombinedOutput()
			_ = statusWrite.Close()
			var exit *exec.ExitError
			if !errors.As(err, &exit) || exit.ExitCode() != 1 || ctx.Err() != nil {
				t.Fatalf("expected exit 1, got %v: %s", err, output)
			}
			if got := watchGoStarted(statusRead); got != tc.want {
				t.Fatalf("exec status = %t, want %t; diagnostic %s", got, tc.want, output)
			}
		})
	}
}

func TestWatchReportsStaleCompilerDiagnosticAndBuildsNewSave(t *testing.T) {
	root, image := newWatchBurstImage(t)
	watcher := &saveWatcher{saves: make(chan struct{}, 1), errs: make(chan error, 1)}
	started, published, done := make(chan struct{}), make(chan string, 2), make(chan error, 1)
	events := make(chan string, 4)
	var builds, releases atomic.Int32
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	go func() {
		done <- watchSaves(ctx, WatchOptions{WorkDir: root, RunKey: "watch-compile-failure",
			Tests: []Test{{Package: "./p", Name: "TestEdit"}},
			Preempt: func() <-chan struct{} {
				return make(chan struct{})
			},
			Acquire: func(context.Context) (WatchLease, error) {
				return WatchLease{Source: Source{Root: image, Image: slot.Image{Sealed: true, Digest: "image"}},
					Release: func() error { releases.Add(1); return nil }}, nil
			},
			Publish: func(_ context.Context, p Prepared) error {
				raw, err := os.ReadFile(p.Binaries["./p"].Path)
				if err == nil {
					published <- string(raw)
				}
				return err
			},
			OnEvent: func(message string) { events <- message },
			Services: verify.Services{Executor: watchFailureExecutor(func(attempt context.Context,
				job verifyexec.Job,
			) (verifyexec.Outcome, error) {
				if builds.Add(1) == 1 {
					close(started)
					<-attempt.Done()
					if _, err := io.WriteString(job.InheritedFiles[1], "1"); err != nil {
						return verifyexec.Outcome{}, err
					}
					if _, err := io.WriteString(job.Stderr, "syntax error\n"); err != nil {
						return verifyexec.Outcome{}, err
					}
					return verifyexec.Outcome{ExitCode: 1}, nil
				}
				return fakeWatchExecutor{}.Run(attempt, job)
			})},
		}, watcher)
	}()
	watcher.saves <- struct{}{}
	waitWatchFixture(t, ctx, started)
	watcher.saves <- struct{}{}
	if got := waitWatchFixture(t, ctx, events); got != "new save canceled the previous build" {
		t.Fatal(got)
	}
	if got := waitWatchFixture(t, ctx, events); got !=
		"watch build ./p failed (exit 1): syntax error\n" {
		t.Fatalf("diagnostic = %q", got)
	}
	if got := waitWatchFixture(t, ctx, published); got != "binary" {
		t.Fatalf("published %q, want only replacement binary", got)
	}
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) || builds.Load() != 2 || releases.Load() != 2 {
		t.Fatalf("watch returned %v after %d builds and %d releases", err, builds.Load(), releases.Load())
	}
	if entries, err := filepath.Glob(filepath.Join(root, "watch-*")); err != nil || len(entries) != 0 {
		t.Fatalf("watch left attempt files: %v, %v", entries, err)
	}
}

func TestWatchGoStatusDoesNotWaitForWriter(t *testing.T) {
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	defer writer.Close()
	if _, err := io.WriteString(writer, "1"); err != nil {
		t.Fatal(err)
	}
	done := make(chan bool, 1)
	go func() { done <- watchGoStarted(reader) }()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if waitWatchFixture(t, ctx, done) {
		t.Fatal("a marker with a live writer was accepted")
	}
}
