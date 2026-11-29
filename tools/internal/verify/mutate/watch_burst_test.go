//go:build linux

package mutate

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"tetra_language/tools/internal/verify"
	"tetra_language/tools/internal/verify/admission"
	verifyexec "tetra_language/tools/internal/verify/exec"
	"tetra_language/tools/internal/verify/slot"
)

type watchBurstExecutor struct {
	started            chan struct{}
	compiled, canceled atomic.Int32
	finished           atomic.Int32
	active             atomic.Int64
}

func (e *watchBurstExecutor) Run(
	ctx context.Context, job verifyexec.Job,
) (verifyexec.Outcome, error) {
	started := time.Now()
	defer func() { e.active.Add(int64(time.Since(started))) }()
	e.compiled.Add(1)
	select {
	case e.started <- struct{}{}:
	default:
	}
	timer := time.NewTimer(120 * time.Millisecond)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		e.canceled.Add(1)
		return verifyexec.Outcome{}, ctx.Err()
	case <-timer.C:
	}
	ei := slices.Index(job.Argv, "-o")
	if ei < 0 || ei+1 >= len(job.Argv) {
		return verifyexec.Outcome{}, errors.New("compile output missing")
	}
	e.finished.Add(1)
	return verifyexec.Outcome{}, os.WriteFile(job.Argv[ei+1], []byte("stand-in compile"), 0o600)
}

func newWatchBurstImage(t *testing.T) (root, image string) {
	t.Helper()
	if os.Getenv("TETRA_WATCH_BURST_FIXTURE") != "1" {
		t.Skip("run on a private Btrfs fixture")
	}
	root = t.TempDir()
	image = filepath.Join(root, "image")
	command := func(args ...string) {
		t.Helper()
		if output, err := exec.Command("btrfs", args...).CombinedOutput(); err != nil {
			t.Fatalf("btrfs %v: %v: %s", args, err, output)
		}
	}
	command("subvolume", "create", image)
	t.Cleanup(func() {
		if err := slot.Cleanup(context.Background(), image, nil); err != nil {
			t.Error(err)
		}
	})
	if err := os.MkdirAll(filepath.Join(image, "scripts/ci"), 0o700); err != nil {
		t.Fatal(err)
	}
	manifest := `{"schema":"tetra.verify.slot-manifest.v1","scratch":[]}`
	if err := os.WriteFile(
		filepath.Join(image, "scripts/ci/verify-slot-manifest.json"), []byte(manifest), 0o600,
	); err != nil {
		t.Fatal(err)
	}
	command("property", "set", "-ts", image, "ro", "true")
	return root, image
}

func TestWatchSaveBurstMeasurement(t *testing.T) {
	root, image := newWatchBurstImage(t)
	for _, scenario := range []string{"isolated", "atomic", "lone", "rapid"} {
		t.Run(scenario, func(t *testing.T) {
			live := filepath.Join(root, scenario)
			work := filepath.Join(live, ".cache", "work")
			goCache, goTmp := filepath.Join(live, ".cache/gocache"), filepath.Join(live, ".cache/gotmp")
			for _, path := range []string{work, goCache, goTmp} {
				if err := os.MkdirAll(path, 0o700); err != nil {
					t.Fatal(err)
				}
			}
			first, second := filepath.Join(live, "first.go"), filepath.Join(live, "second.go")
			write := func(path, data string) {
				t.Helper()
				if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			write(first, "initial-one")
			write(second, "initial-two")
			executor := &watchBurstExecutor{started: make(chan struct{}, 32)}
			var attempts, superseded atomic.Int32
			type publishMark struct {
				generation string
				at         time.Time
			}
			published := make(chan publishMark, 16)
			ready := make(chan struct{})
			done := make(chan error, 1)
			ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
			defer cancel()
			go func() {
				done <- Watch(ctx, WatchOptions{LiveRoot: live, WorkDir: work,
					RunKey: "watch-burst-measurement", Tests: []Test{{Package: "./fixture", Name: "TestEdit"}},
					Services: verify.Services{Executor: executor},
					Env:      []string{"GOCACHE=" + goCache, "GOTMPDIR=" + goTmp},
					Preempt:  func() <-chan struct{} { return make(chan struct{}) },
					Ready:    func() { close(ready) },
					OnEvent: func(message string) {
						if message == "new save canceled the previous build" {
							superseded.Add(1)
						}
					},
					Acquire: func(context.Context) (WatchLease, error) {
						attempts.Add(1)
						a, aErr := os.ReadFile(first)
						b, bErr := os.ReadFile(second)
						if err := errors.Join(aErr, bErr); err != nil {
							return WatchLease{}, err
						}
						return WatchLease{Source: Source{Root: image,
							Image: slot.Image{Sealed: true, Digest: string(a) + "|" + string(b)}},
							Release: func() error { return nil }}, nil
					},
					Publish: func(_ context.Context, p Prepared) error {
						published <- publishMark{p.Source.Image.Digest, time.Now()}
						return nil
					},
				})
			}()
			select {
			case <-ready:
			case err := <-done:
				t.Fatalf("watch did not become ready: %v", err)
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			}
			lastEdit := time.Now()
			want := "final-one|initial-two"
			switch scenario {
			case "isolated":
				write(first, "final-one")
			case "atomic":
				temp := filepath.Join(live, ".first.go.editor")
				write(temp, "final-one")
				lastEdit = time.Now()
				if err := os.Rename(temp, first); err != nil {
					t.Fatal(err)
				}
			case "lone", "rapid":
				write(first, "first-attempt")
				select {
				case <-executor.started:
				case err := <-done:
					t.Fatalf("first compile did not start: %v", err)
				case <-ctx.Done():
					t.Fatal(ctx.Err())
				}
				count := 1
				if scenario == "rapid" {
					count = 6
				}
				for i := 0; i < count; i++ {
					time.Sleep(25 * time.Millisecond)
					lastEdit = time.Now()
					path := first
					if i%2 == 1 {
						path = second
					}
					write(path, fmt.Sprintf("generation-%d", i))
				}
				want = "generation-0|initial-two"
				if scenario == "rapid" {
					want = "generation-4|generation-5"
				}
			}
			var result publishMark
			select {
			case result = <-published:
			case err := <-done:
				t.Fatalf("watch did not publish the final save: %v", err)
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			}
			cancel()
			if err := <-done; !errors.Is(err, context.Canceled) || result.generation != want {
				t.Fatalf("got %q, want %q, watch error %v", result.generation, want, err)
			}
			t.Logf("scenario=%s acquire=%d compiler_started=%d compiler_canceled=%d "+
				"superseded=%d finished=%d active=%s final_edit_to_publish=%s",
				scenario, attempts.Load(), executor.compiled.Load(),
				executor.canceled.Load(), superseded.Load(),
				executor.finished.Load(), time.Duration(executor.active.Load()), result.at.Sub(lastEdit))
		})
	}
}

func TestWatchDrainsOnlySavesAlreadyPendingAtRestart(t *testing.T) {
	root, image := newWatchBurstImage(t)
	for _, scenario := range []string{"one save", "save while reaping", "save after restart"} {
		t.Run(scenario, func(t *testing.T) {
			live := filepath.Join(root, scenario)
			work := filepath.Join(live, ".cache/work")
			if err := os.MkdirAll(work, 0o700); err != nil {
				t.Fatal(err)
			}
			first, second := filepath.Join(live, "first.go"), filepath.Join(live, "second.go")
			write := func(path, generation string) {
				t.Helper()
				if err := os.WriteFile(path, []byte(generation), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			write(first, "A1")
			write(second, "B1")
			watcher := &saveWatcher{saves: make(chan struct{}, 1), errs: make(chan error, 1)}
			ready, reaping, reaped := make(chan struct{}), make(chan struct{}), make(chan struct{})
			started, published := make(chan string, 8), make(chan string, 8)
			jobs := make(chan verifyexec.Job, 8)
			done := make(chan error, 1)
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			var captures atomic.Int32
			go func() {
				done <- watchSaves(ctx, WatchOptions{WorkDir: work, RunKey: "watch-restart-fixture",
					Tests: []Test{{Package: "./fixture", Name: "TestEdit"}},
					Services: verify.Services{
						Executor: observedWatchExecutor{jobs: jobs, inner: fakeWatchExecutor{}},
					},
					Ready:   func() { close(ready) },
					Preempt: func() <-chan struct{} { return make(chan struct{}) },
					Acquire: func(attempt context.Context) (WatchLease, error) {
						n := captures.Add(1)
						a, aErr := os.ReadFile(first)
						b, bErr := os.ReadFile(second)
						if err := errors.Join(aErr, bErr); err != nil {
							return WatchLease{}, err
						}
						generation := string(a) + "|" + string(b)
						started <- generation
						if n == 1 || (n == 2 && scenario == "save after restart") {
							<-attempt.Done()
							if n == 1 {
								close(reaping)
								select {
								case <-reaped:
								case <-ctx.Done():
								}
							}
							return WatchLease{}, attempt.Err()
						}
						return WatchLease{Source: Source{Root: image,
							Image: slot.Image{Sealed: true, Digest: generation}},
							Release: func() error { return nil }}, nil
					},
					Publish: func(_ context.Context, p Prepared) error {
						published <- p.Source.Image.Digest
						return nil
					},
				}, watcher)
			}()
			t.Cleanup(func() {
				cancel()
				if err := <-done; !errors.Is(err, context.Canceled) {
					t.Error(err)
				}
			})
			waitWatchFixture(t, ctx, ready)
			watcher.saves <- struct{}{}
			if gen := waitWatchFixture(t, ctx, started); gen != "A1|B1" {
				t.Fatal(gen)
			}
			write(first, "A2")
			watcher.saves <- struct{}{}
			waitWatchFixture(t, ctx, reaping)
			if scenario == "save while reaping" {
				write(second, "B2")
				watcher.saves <- struct{}{}
			}
			close(reaped)
			if scenario == "save after restart" {
				if gen := waitWatchFixture(t, ctx, started); gen != "A2|B1" {
					t.Fatal(gen)
				}
				write(second, "B2")
				watcher.saves <- struct{}{}
			}
			want, wantCaptures := "A2|B1", int32(2)
			if scenario != "one save" {
				want = "A2|B2"
			}
			if scenario == "save after restart" {
				wantCaptures = 3
			}
			gen := waitWatchFixture(t, ctx, published)
			var generations []string
			for len(started) > 0 {
				generations = append(generations, <-started)
			}
			t.Logf("captures=%d superseded=%d compiles=%d final=%q",
				captures.Load(), captures.Load()-1, len(jobs), gen,
			)
			if gen != want || captures.Load() != wantCaptures || len(jobs) != 1 ||
				!slices.Equal(generations, []string{want}) || len(published) != 0 {
				t.Fatalf("captured generations %q; want one final capture %q", generations, want)
			}
		})
	}
}

func TestWatchRetainsStopsWhileReaping(t *testing.T) {
	for _, want := range []error{
		os.ErrPermission, context.Canceled, admission.ErrScopeUncertain, errPreempted,
	} {
		t.Run(want.Error(), func(t *testing.T) {
			watcher := &saveWatcher{saves: make(chan struct{}, 1), errs: make(chan error, 1)}
			started, reaping, reaped := make(chan struct{}), make(chan struct{}), make(chan struct{})
			preempt, skipped := make(chan struct{}), make(chan struct{}, 2)
			done := make(chan error, 1)
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			var captures atomic.Int32
			go func() {
				done <- watchSaves(ctx, WatchOptions{
					Preempt: func() <-chan struct{} { return preempt },
					Acquire: func(attempt context.Context) (WatchLease, error) {
						if captures.Add(1) != 1 {
							return WatchLease{}, errors.New("unexpected new capture")
						}
						close(started)
						<-attempt.Done()
						close(reaping)
						select {
						case <-reaped:
						case <-ctx.Done():
						}
						if want == admission.ErrScopeUncertain {
							return WatchLease{}, errors.Join(attempt.Err(), want)
						}
						return WatchLease{}, attempt.Err()
					},
					OnEvent: func(message string) {
						if message == "real request pending; save skipped" {
							skipped <- struct{}{}
						}
					},
				}, watcher)
			}()
			watcher.saves <- struct{}{}
			waitWatchFixture(t, ctx, started)
			watcher.saves <- struct{}{}
			waitWatchFixture(t, ctx, reaping)
			watcher.saves <- struct{}{}
			switch want {
			case os.ErrPermission:
				watcher.errs <- want
			case context.Canceled:
				cancel()
			case errPreempted:
				close(preempt)
			}
			close(reaped)
			wantResult := want
			if want == errPreempted {
				// The real request still skips the save that initiated the restart
				// and the later save already waiting in the queue.
				waitWatchFixture(t, ctx, skipped)
				waitWatchFixture(t, ctx, skipped)
				cancel()
				wantResult = context.Canceled
			}
			if err := <-done; !errors.Is(err, wantResult) || captures.Load() != 1 {
				t.Fatalf("watch error %v, want %v; captures=%d", err, wantResult, captures.Load())
			}
		})
	}
}

func waitWatchFixture[T any](t *testing.T, ctx context.Context, event <-chan T) T {
	t.Helper()
	select {
	case value := <-event:
		return value
	case <-ctx.Done():
		t.Fatal(ctx.Err())
		var zero T
		return zero
	}
}
