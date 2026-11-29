//go:build linux

package mutate

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"tetra_language/tools/internal/verify"
	"tetra_language/tools/internal/verify/admission"
	verifyexec "tetra_language/tools/internal/verify/exec"
)

type observedWatchExecutor struct {
	jobs  chan verifyexec.Job
	inner verifyexec.Executor
}

func (e observedWatchExecutor) Run(ctx context.Context,
	job verifyexec.Job) (verifyexec.Outcome, error) {
	e.jobs <- job
	return e.inner.Run(ctx, job)
}

func TestWatchPublicationAndRealRequest(t *testing.T) {
	for _, preempt := range []bool{false, true} {
		name := "publication"
		if preempt {
			name = "real_request"
		}
		t.Run(name, func(t *testing.T) {
			options, dir := fixture(t)
			live := filepath.Join(dir, "live")
			for _, name := range []string{".cache/work", ".cache/gocache", ".cache/gotmp"} {
				if err := os.MkdirAll(filepath.Join(live, name), 0o700); err != nil {
					t.Fatal(err)
				}
			}
			env := replaceEnv(options.Env, "GOCACHE", filepath.Join(live, ".cache/gocache"))
			env = replaceEnv(env, "GOTMPDIR", filepath.Join(live, ".cache/gotmp"))
			env = replaceEnv(env, "PWD", "/wrong-live-root")
			admitter, err := admission.New(admission.Config{
				StateDir:  filepath.Join(live, ".cache/legacy/verify-admission"),
				LegacyDir: filepath.Join(live, ".cache/legacy")})
			if err != nil {
				t.Fatal(err)
			}
			if reason := admitter.Limitation(); reason != "" {
				t.Skip("scope admission unavailable: " + reason)
			}
			ready, canceled := make(chan struct{}), make(chan struct{})
			finish := make(chan struct{})
			published, jobs := make(chan Prepared, 1), make(chan verifyexec.Job, 1)
			events := make(chan string, 4)
			var releases atomic.Int32
			ctx, cancel := context.WithCancel(context.Background())
			done := make(chan error, 1)
			go func() {
				done <- Watch(ctx, WatchOptions{LiveRoot: live,
					WorkDir: filepath.Join(live, ".cache/work"), RunKey: "watch-supervision",
					Tests: []Test{{Package: "./fixture", Name: "TestChanged"}}, Env: env,
					Services: verify.Services{Executor: observedWatchExecutor{jobs: jobs, inner: admitter}},
					PreemptContext: func(ctx context.Context) (<-chan struct{}, error) {
						return admitter.RealRequestSignal(ctx, "")
					},
					Acquire: func(context.Context) (WatchLease, error) {
						return WatchLease{Source: options.Source, Release: func() error {
							releases.Add(1)
							return nil
						}}, nil
					},
					Publish: func(ctx context.Context, p Prepared) error {
						published <- p
						if preempt {
							<-ctx.Done()
							close(canceled)
							<-finish // Model an unresponsive publisher after cancellation.
							return ctx.Err()
						}
						return nil
					},
					Ready: func() { close(ready) }, OnEvent: func(s string) { events <- s },
				})
			}()
			defer cancel()
			<-ready
			temp := filepath.Join(live, ".cache/save")
			if err := os.WriteFile(temp, []byte("// save\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.Rename(temp, filepath.Join(live, "save.go")); err != nil {
				t.Fatal(err)
			}
			var prepared Prepared
			select {
			case prepared = <-published:
			case err := <-done:
				t.Fatalf("watch stopped before publication: %v", err)
			case <-time.After(60 * time.Second):
				t.Fatal("watch did not publish")
			}
			job := <-jobs
			if job.Dir != options.Source.Root || !containsEnv(job.Env, "PWD="+job.Dir) {
				t.Fatalf("job directory and PWD differ: %s %v", job.Dir, job.Env)
			}
			if releases.Load() != 1 || prepared.EnvironmentKey != EnvironmentKey(job.Env) {
				t.Fatalf("publication retained a slot or used the wrong environment: %d", releases.Load())
			}
			t.Logf("published one compiled package with PWD=%s; slot released once", job.Dir)
			if preempt {
				request, err := admitter.RegisterRealRequest("watch-publication-test")
				if err != nil {
					t.Fatal(err)
				}
				defer request.Close()
				select {
				case <-canceled:
				case <-time.After(5 * time.Second):
					t.Fatal("real request did not cancel publication")
				}
				realCtx, stopReal := context.WithTimeout(context.Background(), 30*time.Second)
				defer stopReal()
				out, err := admitter.Run(realCtx, verifyexec.Job{RunKey: "watch-real-request",
					Class: "interactive", Argv: []string{"/bin/true"}, Dir: live, Env: env,
					CompilerWeight: 1, MemoryMiB: 1})
				if err != nil || out.ExitCode != 0 {
					t.Fatalf("real request did not run while publication was blocked: %+v %v", out, err)
				}
				t.Log("registered interactive request completed while publication was blocked")
				select {
				case event := <-events:
					if event != "real request canceled publication" {
						t.Fatalf("unexpected watch event: %s", event)
					}
				case <-time.After(5 * time.Second):
					t.Fatal("watch did not yield")
				}
				close(finish)
			}
			if err := prepared.Release(); err != nil {
				t.Fatal(err)
			}
			if err := prepared.Release(); err != nil || releases.Load() != 1 {
				t.Fatalf("release was not exactly once: %d, %v", releases.Load(), err)
			}
			cancel()
			select {
			case err := <-done:
				if !errors.Is(err, context.Canceled) {
					t.Fatal(err)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("watch did not stop")
			}
		})
	}
}

func containsEnv(env []string, want string) bool {
	for _, item := range env {
		if item == want {
			return true
		}
	}
	return false
}

type fakeWatchExecutor struct{}

func (fakeWatchExecutor) Run(_ context.Context, job verifyexec.Job) (verifyexec.Outcome, error) {
	for i, arg := range job.Argv {
		if arg == "-o" && i+1 < len(job.Argv) {
			return verifyexec.Outcome{}, os.WriteFile(job.Argv[i+1], []byte("binary"), 0o600)
		}
	}
	return verifyexec.Outcome{}, errors.New("missing output path")
}

func TestWatchPublicationDiesWithOwner(t *testing.T) {
	if os.Getenv("TETRA_WATCH_OWNER_HELPER") == "1" {
		var source Source
		if err := json.Unmarshal([]byte(os.Getenv("TETRA_WATCH_SOURCE")), &source); err != nil {
			os.Exit(3)
		}
		live := os.Getenv("TETRA_WATCH_LIVE")
		env := replaceEnv(os.Environ(), "GOCACHE", filepath.Join(live, ".cache/gocache"))
		env = replaceEnv(env, "GOTMPDIR", filepath.Join(live, ".cache/gotmp"))
		err := Watch(context.Background(), WatchOptions{LiveRoot: live,
			WorkDir: filepath.Join(live, ".cache/work"), RunKey: "watch-owner-death",
			Tests: []Test{{Package: "./fixture", Name: "TestChanged"}}, Env: env,
			Services: verify.Services{Executor: fakeWatchExecutor{}},
			Preempt:  func() <-chan struct{} { return make(chan struct{}) },
			Acquire: func(context.Context) (WatchLease, error) {
				return WatchLease{Source: source, Release: func() error {
					return os.WriteFile(filepath.Join(live, ".cache/released"), []byte("1"), 0o600)
				}}, nil
			},
			Publish: func(ctx context.Context, _ Prepared) error {
				fmt.Println("publishing")
				<-ctx.Done()
				return os.WriteFile(filepath.Join(live, ".cache/after-owner"), []byte("1"), 0o600)
			},
			Ready: func() {
				path := filepath.Join(live, ".cache/save")
				_ = os.WriteFile(path, []byte("save"), 0o600)
				_ = os.Rename(path, filepath.Join(live, "save.go"))
			},
		})
		fmt.Fprintln(os.Stderr, err)
		os.Exit(4)
	}
	options, dir := fixture(t)
	live := filepath.Join(dir, "owner-live")
	for _, name := range []string{".cache/work", ".cache/gocache", ".cache/gotmp"} {
		if err := os.MkdirAll(filepath.Join(live, name), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	source, err := json.Marshal(options.Source)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestWatchPublicationDiesWithOwner$")
	cmd.Env = append(os.Environ(), "TETRA_WATCH_OWNER_HELPER=1", "TETRA_WATCH_LIVE="+live,
		"TETRA_WATCH_SOURCE="+string(source))
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cmd.Process.Kill(); _ = cmd.Wait() }()
	line := make(chan string, 1)
	go func() { value, _ := bufio.NewReader(out).ReadString('\n'); line <- value }()
	select {
	case value := <-line:
		if strings.TrimSpace(value) != "publishing" {
			t.Fatalf("owner did not start publication: %q", value)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("owner did not start publication")
	}
	if _, err := os.Stat(filepath.Join(live, ".cache/released")); err != nil {
		t.Fatalf("slot was not released before publication: %v", err)
	}
	if err := cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = cmd.Wait()
	if _, err := os.Stat(filepath.Join(live, ".cache/after-owner")); !os.IsNotExist(err) {
		t.Fatalf("publication ran after its owner died: %v", err)
	}
}

type stdoutWatchExecutor struct{ inner verifyexec.Executor }

func (e stdoutWatchExecutor) Run(ctx context.Context,
	job verifyexec.Job) (verifyexec.Outcome, error) {
	job.Stdout = os.Stdout
	return e.inner.Run(ctx, job)
}

func TestWatchBuildDiesWithOwner(t *testing.T) {
	if os.Getenv("TETRA_WATCH_JOB_HELPER") == "1" {
		var source Source
		if err := json.Unmarshal([]byte(os.Getenv("TETRA_WATCH_SOURCE")), &source); err != nil {
			os.Exit(3)
		}
		live := os.Getenv("TETRA_WATCH_LIVE")
		env := replaceEnv(os.Environ(), "GOCACHE", filepath.Join(live, ".cache/gocache"))
		env = replaceEnv(env, "GOTMPDIR", filepath.Join(live, ".cache/gotmp"))
		env = replaceEnv(env, "PATH", filepath.Join(live, ".cache/bin")+":/usr/bin:/bin")
		admitter, err := admission.New(admission.Config{
			StateDir:  filepath.Join(live, ".cache/legacy/verify-admission"),
			LegacyDir: filepath.Join(live, ".cache/legacy")})
		if err != nil || admitter.Limitation() != "" {
			fmt.Fprintln(os.Stderr, "scope admission unavailable:", err)
			os.Exit(3)
		}
		err = Watch(context.Background(), WatchOptions{LiveRoot: live,
			WorkDir: filepath.Join(live, ".cache/work"), RunKey: "watch-build-owner-death",
			Tests: []Test{{Package: "./fixture", Name: "TestChanged"}}, Env: env,
			Services: verify.Services{Executor: stdoutWatchExecutor{inner: admitter}},
			Preempt:  func() <-chan struct{} { return make(chan struct{}) },
			Acquire: func(context.Context) (WatchLease, error) {
				return WatchLease{Source: source, Release: func() error { return nil }}, nil
			},
			Publish: func(context.Context, Prepared) error { return nil },
			Ready: func() {
				path := filepath.Join(live, ".cache/save")
				_ = os.WriteFile(path, []byte("save"), 0o600)
				_ = os.Rename(path, filepath.Join(live, "save.go"))
			},
		})
		fmt.Fprintln(os.Stderr, err)
		os.Exit(4)
	}
	options, dir := fixture(t)
	live := filepath.Join(dir, "owner-job-live")
	for _, name := range []string{".cache/work", ".cache/gocache", ".cache/gotmp", ".cache/bin"} {
		if err := os.MkdirAll(filepath.Join(live, name), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	admitter, err := admission.New(admission.Config{
		StateDir:  filepath.Join(live, ".cache/legacy/verify-admission"),
		LegacyDir: filepath.Join(live, ".cache/legacy")})
	if err != nil {
		t.Fatal(err)
	}
	if reason := admitter.Limitation(); reason != "" {
		t.Skip("scope admission unavailable: " + reason)
	}
	fifo := filepath.Join(live, ".cache/block")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Fatal(err)
	}
	stub := "#!/bin/sh\n/bin/cat \"$TETRA_WATCH_FIFO\" &\nchild=$!\n" +
		"printf 'worker %s child %s\\n' \"$$\" \"$child\"\nwait \"$child\"\n"
	if err := os.WriteFile(filepath.Join(live, ".cache/bin/go"), []byte(stub), 0o700); err != nil {
		t.Fatal(err)
	}
	source, err := json.Marshal(options.Source)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestWatchBuildDiesWithOwner$")
	cmd.Env = append(os.Environ(), "TETRA_WATCH_JOB_HELPER=1", "TETRA_WATCH_LIVE="+live,
		"TETRA_WATCH_FIFO="+fifo, "TETRA_WATCH_SOURCE="+string(source))
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cmd.Process.Kill(); _ = cmd.Wait() }()
	line := make(chan string, 1)
	go func() { value, _ := bufio.NewReader(out).ReadString('\n'); line <- value }()
	var pid, descendant int
	select {
	case value := <-line:
		parts := strings.Fields(value)
		if len(parts) != 4 || parts[0] != "worker" || parts[2] != "child" {
			t.Fatalf("watch did not start its build: %q", value)
		}
		pid, err = strconv.Atoi(parts[1])
		if err != nil || pid <= 1 {
			t.Fatalf("invalid build PID: %q", value)
		}
		descendant, err = strconv.Atoi(parts[3])
		if err != nil || descendant <= 1 {
			t.Fatalf("invalid build child PID: %q", value)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("watch did not start its build")
	}
	pidfd, err := unix.PidfdOpen(pid, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(pidfd)
	childFD, err := unix.PidfdOpen(descendant, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(childFD)
	if err := cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = cmd.Wait()
	for _, fd := range []int{pidfd, childFD} {
		fds := []unix.PollFd{{Fd: int32(fd), Events: unix.POLLIN}}
		ready, err := unix.Poll(fds, 5000)
		if err != nil || ready != 1 {
			_ = syscall.Kill(-pid, syscall.SIGKILL)
			t.Fatalf("watch build survived its owner: ready=%d error=%v", ready, err)
		}
	}
	// Scope keepers write metrics before releasing their inherited slot locks.
	// Wait for those locks before the fixture removes their state directory.
	for i := 1; i <= 4; i++ {
		path := filepath.Join(live, ".cache/legacy", fmt.Sprintf("slot%d", i))
		file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
		if err != nil {
			t.Fatal(err)
		}
		if err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX); err != nil {
			file.Close()
			t.Fatal(err)
		}
		_ = syscall.Flock(int(file.Fd()), syscall.LOCK_UN)
		_ = file.Close()
	}
	t.Log("the admitted build and its child exited after the watch owner was killed")
}
