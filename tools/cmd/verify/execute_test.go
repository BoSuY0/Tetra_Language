package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"tetra_language/tools/internal/verify"
	"tetra_language/tools/internal/verify/admission"
	"tetra_language/tools/internal/verify/answer"
	verifyexec "tetra_language/tools/internal/verify/exec"
	"tetra_language/tools/internal/verify/ledger"
	"tetra_language/tools/internal/verify/selector"
	"tetra_language/tools/internal/verify/slot"
)

func TestMakeJobsKeepsPinGroupTogether(t *testing.T) {
	tests := []selector.Test{
		{Package: "./p", File: "p/pin_test.go", Name: "TestOne"},
		{Package: "./p", File: "p/pin_more_test.go", Name: "TestTwo"},
		{Package: "./p", File: "p/other_test.go", Name: "TestThree"},
	}
	m := slot.Manifest{PinGroups: []slot.PinGroup{{Package: "./p", FilePattern: "p/pin*_test.go"}}}
	jobs, err := makeJobs(tests, m)
	if err != nil || len(jobs) != 2 {
		t.Fatalf("jobs=%+v error=%v", jobs, err)
	}
	for _, job := range jobs {
		if len(job.tests) == 2 && job.pattern != "^(TestOne|TestTwo)$" {
			t.Fatalf("pin pattern = %q", job.pattern)
		}
	}
}

func TestNamedCompilerParallelismReservesSlotsAndKeepsRecordIsolated(t *testing.T) {
	tests := []selector.Test{{Package: "./compiler/internal/buildruntime/memrt", Name: "TestA"}}
	for _, tc := range []struct {
		options options
		weight  int
		arg     string
	}{{options{}, 2, "-p=2"}, {options{Record: true}, 1, "-p=1"}} {
		jobs, err := tc.options.planJobs(tests, slot.Manifest{})
		if err != nil || len(jobs) != 1 {
			t.Fatalf("jobs=%+v, error=%v", jobs, err)
		}
		if jobs[0].compilerWeight() != tc.weight || namedJobArgv(jobs[0])[4] != tc.arg {
			t.Fatalf("admission does not match Go parallelism: %v", namedJobArgv(jobs[0]))
		}
	}
}

func TestNamedJobsGroupPackageWithoutWideningSubtestSelection(t *testing.T) {
	tests := []selector.Test{
		{Package: "./p", Name: "TestA"},
		{Package: "./p", Name: "TestA/child"},
		{Package: "./p", Name: "TestB"},
		{Package: "./p", Name: "TestC/only"},
		{Package: "./q", Name: "TestD"},
	}
	jobs, err := (options{}).planJobs(tests, slot.Manifest{})
	if err != nil || len(jobs) != 3 {
		t.Fatalf("jobs=%+v error=%v", jobs, err)
	}
	want := map[string]int{"^(TestA|TestB)$": 3, "^(TestC)$/^(only)$": 1, "^(TestD)$": 1}
	for _, j := range jobs {
		if want[j.pattern] != len(j.tests) {
			t.Fatalf("unexpected pattern or requested tests: %+v", j)
		}
		delete(want, j.pattern)
	}
	if len(want) != 0 {
		t.Fatalf("missing patterns: %v", want)
	}
	jobs, err = (options{Record: true}).planJobs(tests, slot.Manifest{})
	if err != nil || len(jobs) != 4 {
		t.Fatalf("recording execution changed: %+v, %v", jobs, err)
	}
}

type fakeExecutor struct {
	output string
	code   int
	err    error
}

type failFastExecutor struct{}

type uncertainExecutor struct{}

func (uncertainExecutor) Run(_ context.Context, job verifyexec.Job) (verifyexec.Outcome, error) {
	if len(job.Argv) == 0 || job.Argv[0] != "go" {
		return verifyexec.Outcome{}, fmt.Errorf("unexpected wrapper: %v", job.Argv)
	}
	_, _ = fmt.Fprintln(job.Stdout, `{"Action":"pass","Package":"tetra_language/p","Test":"TestOne"}`)
	return verifyexec.Outcome{QueueWait: 125 * time.Millisecond},
		fmt.Errorf("scope: %w", admission.ErrScopeUncertain)
}

func (failFastExecutor) Run(ctx context.Context, job verifyexec.Job) (verifyexec.Outcome, error) {
	if strings.Contains(strings.Join(job.Argv, " "), "Test00") {
		_, _ = fmt.Fprintln(job.Stdout, `{"Action":"fail","Package":"tetra_language/p","Test":"Test00"}`)
		return verifyexec.Outcome{ExitCode: 1}, nil
	}
	<-ctx.Done()
	return verifyexec.Outcome{ExitCode: -1}, ctx.Err()
}

func (f fakeExecutor) Run(_ context.Context, job verifyexec.Job) (verifyexec.Outcome, error) {
	_, _ = fmt.Fprint(job.Stdout, f.output)
	return verifyexec.Outcome{ExitCode: f.code, StartedAt: time.Now(), EndedAt: time.Now()}, f.err
}

func TestExecuteRequiresTerminalTestResults(t *testing.T) {
	for _, tc := range []struct {
		name, event, want string
		code              int
		err               error
		count             int
	}{
		{"pass", `{"Action":"pass","Package":"tetra_language/p","Test":"TestOne","Elapsed":0.1}` +
			"\n", "passed", 0, nil, 1},
		{"no test", "", "incomplete", 0, nil, 1},
		{"skip", `{"Action":"skip","Package":"tetra_language/p","Test":"TestOne"}` + "\n",
			"incomplete", 0, nil, 1},
		{"failure", `{"Action":"fail","Package":"tetra_language/p","Test":"TestOne"}` + "\n",
			"failed", 1, nil, 1},
		{"build failure", "", "incomplete", 1, nil, 1},
		{"deadline", "", "incomplete", -1, context.DeadlineExceeded, 1},
		{"skipped subtest", `{"Action":"skip","Package":"tetra_language/p","Test":"TestOne/child"}` +
			"\n" + `{"Action":"pass","Package":"tetra_language/p","Test":"TestOne"}` + "\n",
			"incomplete", 0, nil, 2},
		{"passing subtest", `{"Action":"pass","Package":"tetra_language/p","Test":"TestOne/child"}` +
			"\n" + `{"Action":"pass","Package":"tetra_language/p","Test":"TestOne"}` + "\n",
			"passed", 0, nil, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			log, err := ledger.Open(filepath.Join(root, "ledger.jsonl"))
			if err != nil {
				t.Fatal(err)
			}
			defer log.Close()
			old := services
			services = verify.Services{Executor: fakeExecutor{tc.event, tc.code, tc.err}}
			defer func() { services = old }()
			one := selector.Test{Package: "./p", Name: "TestOne", File: "p/p_test.go"}
			jobs, err := makeJobs([]selector.Test{one}, slot.Manifest{})
			if err != nil {
				t.Fatal(err)
			}
			status, results, runErr := execute(context.Background(), spec{Root: root, ID: "test",
				Options: options{NoWait: true}}, root, &reservedSlot{path: root, number: 1}, jobs, log)
			if status != tc.want || len(results) != tc.count || runErr != nil {
				t.Fatalf("status=%s results=%+v error=%v", status, results, runErr)
			}
		})
	}
}

func TestExecutePropagatesUncertainScopeAndQueueTime(t *testing.T) {
	root := t.TempDir()
	log, err := ledger.Open(filepath.Join(root, "ledger.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	defer log.Close()
	old := services
	services = verify.Services{Executor: uncertainExecutor{}}
	t.Cleanup(func() { services = old })
	test := selector.Test{Package: "./p", Name: "TestOne"}
	jobs, err := makeJobs([]selector.Test{test}, slot.Manifest{})
	if err != nil {
		t.Fatal(err)
	}
	status, results, err := execute(context.Background(), spec{Root: root,
		Options: options{NoWait: true}}, root, &reservedSlot{path: root, number: 1}, jobs, log)
	if status != "incomplete" || len(results) != 1 || !errors.Is(err, admission.ErrScopeUncertain) {
		t.Fatalf("status=%s results=%+v error=%v", status, results, err)
	}
	raw, err := os.ReadFile(filepath.Join(root, "ledger.jsonl"))
	if err != nil || !strings.Contains(string(raw), `"queue_wait_seconds":0.125`) {
		t.Fatalf("queue wait not recorded: %s, %v", raw, err)
	}
}

func TestFailureDigestFollowsDurableResultEvent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "results.jsonl")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	stream := &resultStream{f: f}
	var failures []answer.Failure
	stream.digest = answer.NewStream(path, func(failure answer.Failure) {
		raw, err := os.ReadFile(path)
		if err != nil || !strings.Contains(string(raw), `"Action":"fail"`) {
			t.Errorf("failure emitted before its event was written: %s, %v", raw, err)
		}
		failures = append(failures, failure)
	})
	stream.write([]byte(`{"Action":"output","Package":"tetra_language/p",` +
		`"Test":"TestOne","Output":"broken detail\n"}` + "\n" +
		`{"Action":"fail","Package":"tetra_language/p","Test":"TestOne"}` + "\n"))
	if stream.firstErr != nil || len(failures) != 1 || failures[0].Summary != "broken detail" {
		t.Fatalf("failure=%+v error=%v", failures, stream.firstErr)
	}
}

func TestOptionsAndRunIDValidation(t *testing.T) {
	opts, err := parseOptions([]string{"TestOne", "--budget=3s", "--fail-fast", "--no-wait",
		"--fresh"})
	if err != nil || opts.Budget != 3*time.Second || !opts.FailFast || !opts.NoWait || !opts.Fresh {
		t.Fatalf("options=%+v error=%v", opts, err)
	}
	if _, err = parseOptions([]string{"--budget=0s", "TestOne"}); err == nil {
		t.Fatal("zero budget accepted")
	}
	if _, err = runDir("/example", "../escape"); err == nil {
		t.Fatal("unsafe run ID accepted")
	}
	own, err := parseOptions([]string{"TestOne", "--own", "compiler/a.go", "--own=compiler/b.go"})
	if err != nil || len(own.OwnPaths) != 2 || own.OwnPaths[0] != "compiler/a.go" ||
		own.OwnPaths[1] != "compiler/b.go" {
		t.Fatalf("owned options=%+v error=%v", own, err)
	}
	if _, err := parseOptions([]string{"TestOne", "--own"}); err == nil {
		t.Fatal("missing owned path was accepted")
	}
}

func TestFailFastStopsRemainingNamedTests(t *testing.T) {
	root := t.TempDir()
	log, err := ledger.Open(filepath.Join(root, "ledger.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	defer log.Close()
	old := services
	services = verify.Services{Executor: failFastExecutor{}}
	defer func() { services = old }()
	var tests []selector.Test
	for n := 0; n < 20; n++ {
		tests = append(tests, selector.Test{Package: "./p", Name: fmt.Sprintf("Test%02d", n)})
	}
	jobs, err := makeJobs(tests, slot.Manifest{})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	req := spec{Root: root, Options: options{NoWait: true, FailFast: true}}
	status, results, runErr := execute(ctx, req, root, &reservedSlot{path: root, number: 1}, jobs, log)
	if status != "failed" || len(results) != len(tests) || runErr != nil {
		t.Fatalf("status=%s results=%d error=%v", status, len(results), runErr)
	}
	stopped := 0
	for _, result := range results {
		if result.Status == "incomplete" {
			stopped++
		}
	}
	if stopped == 0 {
		t.Fatal("fail-fast did not stop remaining tests")
	}
}
