//go:build linux

package mutate

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"tetra_language/tools/internal/verify"
	verifyexec "tetra_language/tools/internal/verify/exec"
	"tetra_language/tools/internal/verify/slot"
)

type fixturePreSeal struct{}

func (fixturePreSeal) Prepare(context.Context, string) error { return nil }

func fixture(t *testing.T) (Options, string) {
	t.Helper()
	base, root := os.Getenv("TETRA_MUTATION_TEST_DIR"), os.Getenv("TETRA_MUTATION_REPO")
	if base == "" || root == "" {
		t.Skip("set TETRA_MUTATION_TEST_DIR and TETRA_MUTATION_REPO for Btrfs integration")
	}
	dir, err := os.MkdirTemp(base, "integration-")
	if err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(dir, "sealed")
	btrfs := func(args ...string) {
		t.Helper()
		if out, err := exec.Command("btrfs", args...).CombinedOutput(); err != nil {
			t.Fatalf("btrfs %v: %v: %s", args, err, out)
		}
	}
	btrfs("subvolume", "create", source)
	for _, scratch := range []string{".cache", ".tetra_cache"} {
		btrfs("subvolume", "create", filepath.Join(source, scratch))
	}
	t.Cleanup(func() {
		mutants, _ := filepath.Glob(filepath.Join(dir, "mutant-*", "image"))
		for _, image := range mutants {
			manifest, err := slot.ReadManifest(image)
			if err != nil {
				t.Error(err)
				continue
			}
			if err := slot.Cleanup(context.Background(), image, manifest.Scratch); err != nil {
				t.Error(err)
			}
			_ = os.Remove(filepath.Dir(image))
		}
		err := slot.Cleanup(context.Background(), source, []string{".cache", ".tetra_cache"})
		if err != nil {
			t.Error(err)
		}
		if err := os.RemoveAll(dir); err != nil {
			t.Error(err)
		}
	})
	if err := os.Mkdir(filepath.Join(source, "fixture"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(source, "scripts/ci"), 0o755); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"go.mod":         "module example.com/fixture\n\ngo 1.25\n",
		".cache/.ignore": "fixture exception\n",
		"scripts/ci/verify-slot-manifest.json": `{"schema":"tetra.verify.slot-manifest.v1",` +
			`"scratch":[".cache",".tetra_cache"],"writable_input_exceptions":[".cache/.ignore"]}`,
		"fixture/code.go": "package fixture\nfunc Changed(x int) int {\n" +
			"if x < 3 { return 1 }\nreturn 0\n}\nfunc Other() int { return 42 }\n",
		"fixture/code_test.go": "package fixture\nimport (\"testing\"; \"time\")\n" +
			"func TestChanged(t *testing.T) { if Changed(3) != 0 { t.Fatal(\"changed\") } }\n" +
			"func TestOther(t *testing.T) { if Other() != 42 { t.Fatal(\"other\") } }\n" +
			"func TestSlow(t *testing.T) { time.Sleep(3 * time.Second) }\n",
	}
	for path, contents := range files {
		if err := os.WriteFile(filepath.Join(source, path), []byte(contents), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	btrfs("property", "set", "-ts", source, "ro", "true")
	env := replaceEnv(os.Environ(), "GOWORK", "off")
	sum := sha256.Sum256([]byte("fixture exception\n"))
	image := slot.Image{Sealed: true, Digest: "fixture", Exceptions: map[string]slot.ExceptionState{
		".cache/.ignore": {Exists: true, Mode: 0o600, Digest: "sha256:" + hex.EncodeToString(sum[:])},
	}}
	options := Options{Source: Source{Root: source, Image: image},
		LiveRoot: root, WorkDir: dir, Changes: []Change{{Path: "fixture/code.go", Lines: []int{3}}},
		Services: verify.Services{Executor: verifyexec.Direct{}}, PreSeal: fixturePreSeal{}, Env: env,
		Preempt: make(chan struct{}), RunKey: "integration"}
	return options, dir
}

func replaceEnv(env []string, key, value string) []string {
	var result []string
	for _, item := range env {
		if !strings.HasPrefix(item, key+"=") {
			result = append(result, item)
		}
	}
	return append(result, key+"="+value)
}

func TestMutationPrivateImagesAndRealNamedTests(t *testing.T) {
	options, _ := fixture(t)
	changed := Test{Package: "./fixture", Name: "TestChanged"}
	other := Test{Package: "./fixture", Name: "TestOther", New: true, Estimate: time.Second}
	for _, test := range []Test{changed, other} {
		status, detail, err := runTest(context.Background(), options, options.Source.Root, test)
		if err != nil || status != "passed" {
			t.Fatalf("baseline %s: %s %s %v", test.ID(), status, detail, err)
		}
	}
	options.Tests, options.Passed = []Test{other}, map[string]bool{other.ID(): true}
	start := time.Now()
	report, err := Run(context.Background(), options)
	if err != nil || len(report.Trials) != 3 {
		t.Fatalf("run = %+v, %v", report, err)
	}
	for _, trial := range report.Trials {
		if trial.Status != "survived" || trial.Screen != "not screened" || trial.RetainedAt != "" {
			t.Fatalf("expected real survivor: %+v", trial)
		}
	}
	if !strings.Contains(report.Strength(), "survived") {
		t.Fatal(report.Strength())
	}
	t.Logf("survivor: %s; elapsed %s", report.Strength(), time.Since(start))
	options.Tests, options.Passed = []Test{changed, other}, map[string]bool{
		changed.ID(): true, other.ID(): true}
	options.TimeLimit = 30 * time.Second
	announced := ""
	matrix, err := Matrix(context.Background(), MatrixOptions{Options: options, MaxMutants: 2,
		NewTestBudget: 500 * time.Millisecond, Announce: func(cost string) { announced = cost }})
	if err != nil || len(matrix.Trials) != 2 || !matrix.CapReached || matrix.TimedOut ||
		announced == "" || !strings.HasPrefix(matrix.Budget, "exceeded") {
		t.Fatalf("matrix = %+v, %v", matrix, err)
	}
	for _, trial := range matrix.Trials {
		if trial.Status != "caught" || len(trial.CaughtBy) != 1 || trial.CaughtBy[0] != changed.ID() {
			t.Fatalf("matrix trial = %+v", trial)
		}
	}
	if len(matrix.NoUnique) != 1 || matrix.NoUnique[0] != other.ID() {
		t.Fatalf("matrix uniqueness = %v", matrix.NoUnique)
	}
	t.Logf("matrix: %s; %s; elapsed %s; no unique: %v", announced, matrix.Budget,
		matrix.Elapsed, matrix.NoUnique)
	original, err := os.ReadFile(filepath.Join(options.Source.Root, "fixture/code.go"))
	if err != nil || !strings.Contains(string(original), "x < 3") {
		t.Fatalf("sealed source changed: %q, %v", original, err)
	}
}

type blockingExecutor struct{ started chan struct{} }

func (b blockingExecutor) Run(ctx context.Context, _ verifyexec.Job) (verifyexec.Outcome, error) {
	close(b.started)
	<-ctx.Done()
	return verifyexec.Outcome{}, ctx.Err()
}

func TestWatchCompileBudgetStopsBuildAndReleasesSlot(t *testing.T) {
	options, work := fixture(t)
	started := make(chan struct{})
	options.Services.Executor = blockingExecutor{started: started}
	released := false
	ctx, stop := context.WithTimeout(context.Background(), 3*time.Second)
	defer stop()
	_, err := buildWatch(ctx, WatchOptions{WorkDir: work, Services: options.Services,
		Env: options.Env, Tests: []Test{{Package: "./fixture", Name: "TestSlow"}},
		CompileBudget: 50 * time.Millisecond,
		Acquire: func(context.Context) (WatchLease, error) {
			return WatchLease{Source: options.Source, Release: func() error {
				released = true
				return nil
			}}, nil
		}})
	if !errors.Is(err, context.DeadlineExceeded) || ctx.Err() != nil || !released {
		t.Fatalf("compile deadline: error=%v outer=%v released=%v", err, ctx.Err(), released)
	}
	select {
	case <-started:
	default:
		t.Fatal("build never reached the executor")
	}
}

func TestQueuedRequestAbandonsMutation(t *testing.T) {
	options, _ := fixture(t)
	test := Test{Package: "./fixture", Name: "TestOther"}
	options.Tests, options.Passed = []Test{test}, map[string]bool{test.ID(): true}
	queued, started := make(chan struct{}), make(chan struct{})
	options.Preempt = queued
	options.Services.Executor = blockingExecutor{started: started}
	done := make(chan Report, 1)
	errs := make(chan error, 1)
	go func() {
		report, err := Run(context.Background(), options)
		done <- report
		errs <- err
	}()
	select {
	case <-started:
	case report := <-done:
		t.Fatalf("mutation stopped before the executor started: %+v, %v", report, <-errs)
	case <-time.After(20 * time.Second):
		t.Fatal("mutation did not reach the executor")
	}
	start := time.Now()
	close(queued)
	report := <-done
	latency := time.Since(start)
	if err := <-errs; err != nil || !report.Abandoned || len(report.Trials) != 1 ||
		report.Trials[0].Status != "abandoned" {
		t.Fatalf("abandonment = %+v, %v", report, err)
	}
	if report.Trials[0].RetainedAt == "" {
		t.Fatal("executor error did not preserve the potentially active private image")
	}
	t.Logf("queue to abandonment: %s", latency)
}

type isolationExecutor struct {
	t     *testing.T
	roots map[string]bool
}

func (e isolationExecutor) Run(_ context.Context, job verifyexec.Job) (verifyexec.Outcome, error) {
	e.t.Helper()
	if e.roots[job.Dir] {
		e.t.Error("mutants reused a private image")
	}
	e.roots[job.Dir] = true
	code := filepath.Join(job.Dir, "fixture/code.go")
	if err := os.WriteFile(code, []byte("modified"), 0o600); err == nil {
		e.t.Error("mutant source was writable")
	}
	for _, scratch := range []string{".cache", ".tetra_cache"} {
		path := filepath.Join(job.Dir, scratch, "scratch")
		if err := os.WriteFile(path, []byte("ok"), 0o600); err != nil {
			e.t.Errorf("private scratch is not writable: %v", err)
		}
	}
	_, _ = fmt.Fprintln(job.Stdout, `{"Action":"pass","Test":"TestOther"}`)
	return verifyexec.Outcome{}, nil
}

func TestMutantImagesAreSealedAndSeparate(t *testing.T) {
	options, _ := fixture(t)
	test := Test{Package: "./fixture", Name: "TestOther"}
	options.Tests, options.Passed = []Test{test}, map[string]bool{test.ID(): true}
	executor := isolationExecutor{t: t, roots: make(map[string]bool)}
	options.Services.Executor = executor
	report, err := Run(context.Background(), options)
	if err != nil || len(report.Trials) != 3 || len(executor.roots) != 3 {
		t.Fatalf("private images = %+v, %v", report, err)
	}
	for _, trial := range report.Trials {
		if trial.Status != "survived" || trial.RetainedAt != "" {
			t.Fatalf("private image trial = %+v", trial)
		}
	}
}

func TestMatrixDeadlineCancelsActiveJob(t *testing.T) {
	options, _ := fixture(t)
	test := Test{Package: "./fixture", Name: "TestOther"}
	options.Tests, options.Passed = []Test{test}, map[string]bool{test.ID(): true}
	options.TimeLimit = time.Second
	started := make(chan struct{})
	options.Services.Executor = blockingExecutor{started: started}
	announced := ""
	report, err := Matrix(context.Background(), MatrixOptions{Options: options,
		MaxMutants: 2, NewTestBudget: time.Second, Announce: func(cost string) { announced = cost }})
	select {
	case <-started:
	default:
		t.Fatal("deadline expired before the executor started")
	}
	if err != nil || !report.TimedOut || report.Abandoned || announced == "" ||
		len(report.Trials) != 1 || report.Trials[0].Status != "incomplete" {
		t.Fatalf("deadline result = %+v, %v", report, err)
	}
	t.Logf("matrix cap %s, observed total %s", options.TimeLimit, report.Elapsed)
}

func TestSaveWatcherDetectsSaveAndStops(t *testing.T) {
	root := t.TempDir()
	w, err := newSaveWatcher(root)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "changed.go")
	if err := os.WriteFile(path, []byte("package p\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	select {
	case <-w.saves:
	case err := <-w.errs:
		t.Fatal(err)
	case <-time.After(3 * time.Second):
		t.Fatal("save was not observed")
	}
	done := make(chan struct{})
	go func() { w.close(); close(done) }()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("save watcher did not stop")
	}
}

func TestWatchCompilesWithoutRunningTests(t *testing.T) {
	options, dir := fixture(t)
	live := filepath.Join(dir, "live")
	for _, name := range []string{".cache/work", ".cache/gocache", ".cache/gotmp"} {
		if err := os.MkdirAll(filepath.Join(live, name), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	env := replaceEnv(options.Env, "GOCACHE", filepath.Join(live, ".cache/gocache"))
	env = replaceEnv(env, "GOTMPDIR", filepath.Join(live, ".cache/gotmp"))
	ready, published := make(chan struct{}), make(chan Prepared, 1)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	released := make(chan struct{}, 1)
	done := make(chan error, 1)
	go func() {
		done <- Watch(ctx, WatchOptions{LiveRoot: live, WorkDir: filepath.Join(live, ".cache/work"),
			RunKey: "watch-test", Tests: []Test{{Package: "./fixture", Name: "TestChanged"}},
			Services: options.Services, Env: env, Preempt: func() <-chan struct{} {
				return make(chan struct{})
			}, Acquire: func(context.Context) (WatchLease, error) {
				return WatchLease{Source: options.Source, Release: func() error {
					select {
					case released <- struct{}{}:
					default:
					}
					return nil
				}}, nil
			}, Publish: func(_ context.Context, p Prepared) error { published <- p; return nil },
			Ready: func() { close(ready) }})
	}()
	<-ready
	if err := os.WriteFile(filepath.Join(live, "save.go"), []byte("package p\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	select {
	case p := <-published:
		binary := p.Binaries["./fixture"]
		if binary.Path == "" || binary.SHA256 == "" ||
			p.EnvironmentKey != EnvironmentKey(watchEnvironment(env, p.Source.Root)) {
			t.Fatalf("prepared binary = %+v", p)
		}
		if err := p.Release(); err != nil {
			t.Fatal(err)
		}
		<-released
	case err := <-done:
		t.Fatalf("watch stopped early: %v", err)
	case <-time.After(60 * time.Second):
		t.Fatal("watch did not publish")
	}
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("watch did not stop")
	}
}

func TestWatchSkipsCaptureWhenRealRequestIsPending(t *testing.T) {
	live := t.TempDir()
	for _, name := range []string{".cache/work", ".cache/gocache", ".cache/gotmp"} {
		if err := os.MkdirAll(filepath.Join(live, name), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	env := replaceEnv(os.Environ(), "GOCACHE", filepath.Join(live, ".cache/gocache"))
	env = replaceEnv(env, "GOTMPDIR", filepath.Join(live, ".cache/gotmp"))
	ready, skipped, acquired := make(chan struct{}), make(chan struct{}, 1), make(chan struct{}, 1)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		done <- Watch(ctx, WatchOptions{LiveRoot: live, WorkDir: filepath.Join(live, ".cache/work"),
			RunKey: "watch-preemption", Tests: []Test{{Package: "./fixture", Name: "TestChanged"}},
			Services: verify.Services{Executor: verifyexec.Direct{}}, Env: env,
			PreemptContext: func(context.Context) (<-chan struct{}, error) {
				closed := make(chan struct{})
				close(closed)
				return closed, nil
			},
			Acquire: func(context.Context) (WatchLease, error) {
				acquired <- struct{}{}
				return WatchLease{}, errors.New("must not acquire")
			},
			Publish: func(context.Context, Prepared) error { return nil },
			Ready:   func() { close(ready) }, OnEvent: func(string) {
				select {
				case skipped <- struct{}{}:
				default:
				}
			},
		})
	}()
	<-ready
	if err := os.WriteFile(filepath.Join(live, "save.go"), []byte("package p\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	select {
	case <-skipped:
	case err := <-done:
		t.Fatalf("watch ended before preemption: %v", err)
	case <-time.After(3 * time.Second):
		t.Fatal("watch did not observe the pending request")
	}
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatalf("stop watch: %v", err)
	}
	select {
	case <-acquired:
		t.Fatal("capture began with a pending real request")
	default:
	}
}
