//go:build linux

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"tetra_language/tools/internal/verify/evidence"
	verifyexec "tetra_language/tools/internal/verify/exec"
	verifyfull "tetra_language/tools/internal/verify/full"
	"tetra_language/tools/internal/verify/ledger"
	"tetra_language/tools/internal/verify/maps"
	"tetra_language/tools/internal/verify/proof"
	"tetra_language/tools/internal/verify/slot"
)

type mapFixtureLease struct {
	path  string
	image slot.Image
}

func (l mapFixtureLease) Path() string                        { return l.path }
func (l mapFixtureLease) Image() slot.Image                   { return l.image }
func (l mapFixtureLease) Release(context.Context, bool) error { return nil }

type mapFixtureExecutor struct {
	t          *testing.T
	jobs       []verifyexec.Job
	noNewPrivs string
	failRecord bool
}

var errMapFixtureRefused = errors.New("map executor refused job")

type mapBoundFixtureExecutor struct {
	inner    verifyexec.Executor
	mu       sync.Mutex
	jobs     int
	refuseAt int
	blockAt  int
	started  chan struct{}
	release  chan struct{}
	active   atomic.Int32
}

func (e *mapBoundFixtureExecutor) Run(ctx context.Context,
	job verifyexec.Job,
) (verifyexec.Outcome, error) {
	e.mu.Lock()
	e.jobs++
	index := e.jobs
	e.mu.Unlock()
	e.active.Add(1)
	defer e.active.Add(-1)
	if index == e.blockAt {
		close(e.started)
		<-e.release
		return verifyexec.Outcome{}, ctx.Err()
	}
	if index == e.refuseAt {
		return verifyexec.Outcome{}, errMapFixtureRefused
	}
	return e.inner.Run(ctx, job)
}

func (e *mapBoundFixtureExecutor) count() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.jobs
}

type mapUnexpectedExecutor struct{}

func (mapUnexpectedExecutor) Run(context.Context, verifyexec.Job) (verifyexec.Outcome, error) {
	return verifyexec.Outcome{}, errors.New("unbudgeted map executor was used")
}

type mapConcurrentFixture struct {
	started chan struct{}
	release chan struct{}
	active  atomic.Int32
	jobs    atomic.Int32
}

func (e *mapConcurrentFixture) Run(_ context.Context,
	job verifyexec.Job,
) (verifyexec.Outcome, error) {
	e.jobs.Add(1)
	e.active.Add(1)
	defer e.active.Add(-1)
	if job.Name == "blocked" {
		close(e.started)
		<-e.release
		return verifyexec.Outcome{}, nil
	}
	return verifyexec.Outcome{}, errMapFixtureRefused
}

func (e *mapFixtureExecutor) Run(_ context.Context,
	job verifyexec.Job) (verifyexec.Outcome, error) {
	e.t.Helper()
	e.jobs = append(e.jobs, job)
	if job.Class != "cold" || job.CompilerWeight != 1 || job.CPUBudgetSeconds <= 0 {
		e.t.Fatalf("map job lacks cold admission or a CPU budget: %+v", job)
	}
	started := time.Now()
	outcome := verifyexec.Outcome{StartedAt: started, EndedAt: started.Add(time.Second)}
	if job.Argv[0] == "/bin/sh" {
		status, err := os.ReadFile("/proc/self/status")
		if err != nil {
			e.t.Fatal(err)
		}
		values, err := mapAttributeFields(status)
		if err != nil {
			e.t.Fatal(err)
		}
		if e.noNewPrivs != "" {
			values["NoNewPrivs"] = e.noNewPrivs
		}
		for key, value := range values {
			_, _ = fmt.Fprintf(job.Stdout, "%s:\t%s\n", key, value)
		}
		for _, name := range []string{"user", "mnt", "pid"} {
			value, err := os.Readlink("/proc/self/ns/" + name)
			if err != nil {
				e.t.Fatal(err)
			}
			_, _ = fmt.Fprintf(job.Stdout, "NS_%s: %s\n", name, value)
		}
		return outcome, nil
	}
	if job.Argv[0] == "go" {
		if job.Argv[1] == "build" {
			outcome.ExitCode = 1 // The small fixture does not contain the tracer.
			return outcome, nil
		}
		for i, arg := range job.Argv {
			if arg == "-o" && i+1 < len(job.Argv) {
				if err := os.WriteFile(job.Argv[i+1], []byte("fixture binary"), 0o700); err != nil {
					e.t.Fatal(err)
				}
				return outcome, nil
			}
		}
		e.t.Fatal("test binary output is missing")
	}
	if len(job.Argv) < 5 || job.Argv[1] != "-test.run=^TestAlpha$" {
		e.t.Fatalf("recording expanded the requested test: %v", job.Argv)
	}
	if e.failRecord {
		outcome.ExitCode = 1
		_, _ = job.Stdout.Write([]byte("=== RUN   TestAlpha\n--- FAIL: TestAlpha (0.00s)\nFAIL\n"))
		return outcome, nil
	}
	for _, arg := range job.Argv {
		if path, ok := strings.CutPrefix(arg, "-test.testlogfile="); ok {
			if err := os.WriteFile(path, []byte("# test log\n"), 0o600); err != nil {
				e.t.Fatal(err)
			}
		}
	}
	_, _ = job.Stdout.Write([]byte("=== RUN   TestAlpha\n--- PASS: TestAlpha (0.00s)\nPASS\n"))
	return outcome, nil
}

func TestFullMapsRefuseChangedNoNewPrivs(t *testing.T) {
	status, err := os.ReadFile("/proc/self/status")
	if err != nil {
		t.Fatal(err)
	}
	parent, err := parseNoNewPrivs(status)
	if err != nil {
		t.Fatal(err)
	}
	child := "1"
	if parent == "1" {
		child = "0"
	}
	executor := &mapFixtureExecutor{t: t, noNewPrivs: child}
	allowed, err := mapProcessAttributes(context.Background(), executor, "run", t.TempDir(), nil)
	if err != nil || allowed || len(executor.jobs) != 1 {
		t.Fatalf("allowed=%t jobs=%d error=%v", allowed, len(executor.jobs), err)
	}
}

func TestRecordingExecutorsRefuseChangedGoTMPDIR(t *testing.T) {
	inner := &mapFixtureExecutor{t: t}
	job := verifyexec.Job{Class: "cold", Env: []string{"GOTMPDIR=/other"}}
	for _, executor := range []verifyexec.Executor{
		&measuredExecutor{inner: inner, goTmp: "/expected", hasGoTmp: true},
		coldMapExecutor{inner: inner, goTmp: "/expected", hasGoTmp: true},
	} {
		_, err := executor.Run(context.Background(), job)
		if !errors.Is(err, errRecordingGoTMPDIR) || len(inner.jobs) != 0 {
			t.Fatalf("jobs=%d error=%v", len(inner.jobs), err)
		}
	}
}

func TestRecordedMapResultKeepsLedgerReasonSeparate(t *testing.T) {
	for _, tc := range []struct {
		name     string
		recorded evidence.RecordResult
		complete bool
		saved    bool
		partial  bool
		reason   string
		ledger   string
	}{
		{"complete with missing ledger", evidence.RecordResult{Pass: &evidence.Pass{
			Inputs: maps.InputSet{Complete: true}}, LedgerReason: "entry ledger is empty"},
			true, true, false, "", "entry ledger is empty"},
		{"partial detached", evidence.RecordResult{Pass: &evidence.Pass{
			Inputs: maps.InputSet{CompleteExceptDetached: true}}},
			false, true, true,
			"partial: detached child; free-run syscalls and CLONE_UNTRACED are unobserved", ""},
		{"incomplete with missing ledger", evidence.RecordResult{Pass: &evidence.Pass{},
			Refusals: []string{"trace refused"}, LedgerReason: "entry ledger is empty"},
			false, true, false, "trace refused", "entry ledger is empty"},
		{"missing pass", evidence.RecordResult{}, false, false, false,
			"input observation and coverage are not complete", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := recordedMapResult("./sample/TestAlpha", tc.recorded)
			if got.Complete != tc.complete || got.Recorded != tc.saved || got.Partial != tc.partial ||
				got.Reason != tc.reason || got.LedgerReason != tc.ledger {
				t.Fatalf("map result=%+v", got)
			}
		})
	}
}

func TestFullMapsRecordFreshNamedTestInColdClass(t *testing.T) {
	for _, tc := range []struct {
		name       string
		fresh      bool
		failRecord bool
		refuse     bool
		cancel     bool
	}{
		{name: "cold"}, {name: "fresh", fresh: true},
		{name: "recording fails", failRecord: true},
		{name: "budget refuses", refuse: true}, {name: "cancel waits", cancel: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			if err := prepareJobHome(root); err != nil {
				t.Fatal(err)
			}
			imagePath := filepath.Join(root, ".cache/v/1")
			for _, dir := range []string{".git/objects", ".git/refs/heads"} {
				if err := os.MkdirAll(filepath.Join(imagePath, dir), 0o700); err != nil {
					t.Fatal(err)
				}
			}
			writeAcceptFile(t, imagePath, ".git/HEAD", "ref: refs/heads/main\n")
			writeAcceptFile(t, imagePath, ".git/config",
				"[core]\nrepositoryformatversion = 0\nbare = false\n")
			testSource := "package sample\nimport \"testing\"\n" +
				"func TestAlpha(t *testing.T) {}\nfunc TestSibling(t *testing.T) {}\n"
			manifest := `{"schema":"tetra.verify.script-inputs.v1","tests":{}}`
			files := map[string]string{"sample/value_test.go": testSource,
				"scripts/ci/test-exec-inputs.json": manifest}
			for path, body := range files {
				writeAcceptFile(t, imagePath, path, body)
			}
			writeAcceptIndex(t, imagePath, files)
			bin := filepath.Join(root, ".cache/bin")
			if err := os.MkdirAll(bin, 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(bin, "go"), []byte("fixture"), 0o700); err != nil {
				t.Fatal(err)
			}
			runPath := filepath.Join(root, ".cache/verify/runs", acceptRun)
			if err := os.MkdirAll(runPath, 0o700); err != nil {
				t.Fatal(err)
			}
			digest := evidence.Digest([]byte("image"))
			lease := mapFixtureLease{path: imagePath, image: slot.Image{Level: slot.Full,
				Sealed: true, Digest: "sha256:" + digest, GitTree: "tree"}}
			executor := &mapFixtureExecutor{t: t, failRecord: tc.failRecord}
			bound := &mapBoundFixtureExecutor{inner: executor}
			if tc.refuse {
				bound.refuseAt = 2
			}
			if tc.cancel {
				bound.blockAt = 1
				bound.started, bound.release = make(chan struct{}), make(chan struct{})
			}
			collector := &fullMaps{root: root, executor: mapUnexpectedExecutor{},
				classify: func(string) proof.TestClassification {
					return proof.TestClassification{Complete: true, Class: "ordinary"}
				}}
			if err := collector.BindMapExecutor(bound); err != nil {
				t.Fatal(err)
			}
			if err := collector.BindMapExecutor(bound); err == nil {
				t.Fatal("second map executor binding was accepted")
			}
			collector.SetFreshResults(map[string]ledger.Result{
				"./sample/TestAlpha": {Status: "passed", Seconds: 10},
			})
			if err := collector.BindMapRun(context.Background(), lease, acceptRun, runPath,
				[]string{"PATH=" + bin, "PWD=" + imagePath, "HOME=" + jobHome(root)}); err != nil {
				t.Fatal(err)
			}
			wrong := lease
			wrong.image.Digest = "sha256:" + evidence.Digest([]byte("other"))
			if _, err := collector.CollectFresh(context.Background(), wrong,
				[]string{"./sample/TestAlpha"}); err == nil || len(executor.jobs) != 0 {
				t.Fatal("changed lease was used")
			}
			var results []verifyfull.MapResult
			var resultsErr error
			if tc.cancel {
				ctx, cancel := context.WithCancel(context.Background())
				done := make(chan error, 1)
				go func() {
					_, err := collector.Collect(ctx, lease, []string{"./sample/TestAlpha"})
					done <- err
				}()
				<-bound.started
				cancel()
				select {
				case err := <-done:
					t.Fatalf("collector returned before the job stopped: %v", err)
				default:
				}
				close(bound.release)
				resultsErr = <-done
				if !errors.Is(resultsErr, context.Canceled) || bound.active.Load() != 0 ||
					bound.count() != 1 {
					t.Fatalf("cancel error=%v active=%d jobs=%d", resultsErr,
						bound.active.Load(), bound.count())
				}
				return
			} else if tc.fresh {
				results, resultsErr = collector.CollectFresh(context.Background(), lease,
					[]string{"./sample/TestAlpha"})
			} else {
				results, resultsErr = collector.Collect(context.Background(), lease,
					[]string{"./sample/TestAlpha"})
			}
			if tc.refuse {
				if !errors.Is(resultsErr, errMapFixtureRefused) || bound.count() != 2 ||
					bound.active.Load() != 0 {
					t.Fatalf("refusal error=%v jobs=%d active=%d", resultsErr,
						bound.count(), bound.active.Load())
				}
				return
			}
			if bound.count() != len(executor.jobs) || bound.active.Load() != 0 {
				t.Fatalf("bound jobs=%d inner jobs=%d active=%d", bound.count(),
					len(executor.jobs), bound.active.Load())
			}
			if resultsErr != nil || len(results) != 1 || results[0].Complete {
				t.Fatalf("maps=%+v error=%v", results, resultsErr)
			}
			if strings.Contains(results[0].Reason, errRecordingTMPDIR.Error()) {
				if len(executor.jobs) != 3 {
					t.Fatalf("unsafe recorder started a test job: %+v", executor.jobs)
				}
				return
			}
			if tc.failRecord {
				if !strings.Contains(results[0].Reason, "did not produce a fresh pass") {
					t.Fatalf("recording failure=%+v", results[0])
				}
				return
			}
			if !strings.Contains(results[0].Reason, "without input tracing") ||
				results[0].LedgerReason != "entry ledger is empty" {
				t.Fatalf("maps=%+v", results)
			}
			if resultsErr != nil || len(executor.jobs) != 4 {
				t.Fatalf("jobs=%d error=%v", len(executor.jobs), resultsErr)
			}
			data, err := os.ReadFile(filepath.Join(runPath, "ledger.jsonl"))
			if err != nil {
				t.Fatal(err)
			}
			var event ledger.Event
			if err := json.Unmarshal(data, &event); err != nil || event.Kind != "recorded_pass" ||
				event.Test != "./sample/TestAlpha" {
				t.Fatalf("event=%+v error=%v", event, err)
			}
			var binding evidence.Binding
			if err := json.Unmarshal([]byte(event.Detail), &binding); err != nil {
				t.Fatal(err)
			}
			store, _ := evidence.NewStore(root)
			pass, err := store.ReadPass(acceptRun, binding)
			if err != nil || pass.Inputs.Complete || pass.Binding.ImageDigest != lease.image.Digest {
				t.Fatalf("pass=%+v err=%v", pass, err)
			}
			if _, err := os.Stat(filepath.Join(runPath, "recorded", shortDigest(event.Test),
				"entry.jsonl")); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestColdRecordingClassification(t *testing.T) {
	for _, tc := range []struct {
		name   string
		class  proof.TestClassification
		reason string
	}{
		{"ordinary", proof.TestClassification{Complete: true, Class: "ordinary"}, ""},
		{"rss", proof.TestClassification{Complete: true, Class: "rss"}, ""},
		{"soak", proof.TestClassification{Complete: true, Class: "soak"}, ""},
		{"always", proof.TestClassification{Complete: true, Class: "always"}, "always-run"},
		{"unknown", proof.TestClassification{Reason: "unknown helper"}, "unknown helper"},
		{"bad class", proof.TestClassification{Complete: true, Class: "other"}, "unknown"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := coldClassificationReason(tc.class); !strings.Contains(got, tc.reason) ||
				(tc.reason == "" && got != "") {
				t.Fatalf("reason=%q, want %q", got, tc.reason)
			}
		})
	}
}

func TestSelectColdRecordingsUsesFreshTopLevelDuration(t *testing.T) {
	tests := []string{"short", "boundary", "long", "missing", "failed", "proved"}
	fresh := map[string]ledger.Result{
		"short":    {Status: "passed", Seconds: 9.999},
		"boundary": {Status: "passed", Seconds: 10},
		"long":     {Status: "passed", Seconds: 20},
		"failed":   {Status: "failed", Seconds: 20},
		"proved":   {Status: "passed", Proof: "N3", Seconds: 20},
	}
	selected, skipped := selectColdRecordings(tests, fresh)
	if len(selected) != 2 || selected[0] != "boundary" || selected[1] != "long" ||
		len(skipped) != 4 {
		t.Fatalf("selected=%v skipped=%+v", selected, skipped)
	}
	for _, result := range skipped {
		if !strings.Contains(result.Reason, "10 seconds") {
			t.Fatalf("skip reason=%+v", result)
		}
	}
}

func TestParallelMapRecordingsCapsConcurrency(t *testing.T) {
	var active, peak atomic.Int32
	started := make(chan struct{}, maxColdRecordings)
	release := make(chan struct{})
	done := make(chan []verifyfull.MapResult, 1)
	go func() {
		done <- parallelMapRecordings(8, func(i int) verifyfull.MapResult {
			current := active.Add(1)
			for previous := peak.Load(); current > previous; previous = peak.Load() {
				if peak.CompareAndSwap(previous, current) {
					break
				}
			}
			if i < maxColdRecordings {
				started <- struct{}{}
				<-release
			}
			active.Add(-1)
			return verifyfull.MapResult{Test: fmt.Sprint(i)}
		})
	}()
	for i := 0; i < maxColdRecordings; i++ {
		<-started
	}
	close(release)
	results := <-done
	if len(results) != 8 || peak.Load() != maxColdRecordings {
		t.Fatalf("results=%d peak=%d", len(results), peak.Load())
	}
}

func TestMapRefusalStopsSubmissionsAndJoinsActiveJobs(t *testing.T) {
	inner := &mapConcurrentFixture{started: make(chan struct{}), release: make(chan struct{})}
	executor := &mapSubmissionExecutor{inner: inner}
	refused := make(chan struct{})
	done := make(chan []verifyfull.MapResult, 1)
	go func() {
		done <- parallelMapRecordings(8, func(i int) verifyfull.MapResult {
			name := "later"
			switch i {
			case 0:
				name = "blocked"
			case 1:
				<-inner.started
				name = "refused"
			default:
				<-refused
			}
			_, err := executor.Run(context.Background(), verifyexec.Job{Name: name})
			if i == 1 {
				close(refused)
			}
			if i != 0 && !errors.Is(err, errMapFixtureRefused) {
				t.Errorf("job %d: expected refusal, got %v", i, err)
			}
			return verifyfull.MapResult{Test: fmt.Sprint(i)}
		})
	}()
	<-refused
	select {
	case <-done:
		t.Fatal("collector returned before the active job stopped")
	default:
	}
	close(inner.release)
	results := <-done
	if len(results) != 8 || inner.jobs.Load() != 2 || inner.active.Load() != 0 ||
		!errors.Is(executor.Err(), errMapFixtureRefused) {
		t.Fatalf("results=%d submitted=%d active=%d error=%v", len(results), inner.jobs.Load(),
			inner.active.Load(), executor.Err())
	}
}
