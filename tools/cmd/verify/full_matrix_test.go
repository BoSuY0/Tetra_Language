//go:build linux

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	verifyexec "tetra_language/tools/internal/verify/exec"
	verifyfull "tetra_language/tools/internal/verify/full"
	"tetra_language/tools/internal/verify/ledger"
	"tetra_language/tools/internal/verify/mutate"
	"tetra_language/tools/internal/verify/proof"
)

type trustOutputExecutor struct{}

func (trustOutputExecutor) Run(_ context.Context, job verifyexec.Job) (verifyexec.Outcome, error) {
	_, _ = job.Stdout.Write([]byte("RTM"))
	_, _ = job.Stdout.Write([]byte("1011"))
	return verifyexec.Outcome{}, nil
}

func TestMutantTrustGeneratorOutputIsInvalid(t *testing.T) {
	var output bytes.Buffer
	executor := trustDiagnosticExecutor{inner: trustOutputExecutor{}}
	_, err := executor.Run(context.Background(), verifyexec.Job{Stdout: &output})
	var diagnostic *mutate.TrustDiagnosticError
	if !errors.As(err, &diagnostic) || diagnostic.Code != "RTM1011" ||
		output.String() != "RTM1011" {
		t.Fatalf("diagnostic=%v output=%q", err, output.String())
	}
}

type captureTrustJob struct{ job verifyexec.Job }

func (e *captureTrustJob) Run(_ context.Context, job verifyexec.Job) (verifyexec.Outcome, error) {
	e.job = job
	return verifyexec.Outcome{}, nil
}

func TestColdMutantTrustUsesPinnedInputs(t *testing.T) {
	inner := &captureTrustJob{}
	executor := coldTrustInputs{inner: inner, goRoot: "/sealed/go", module: "/sealed/modules",
		path: "/sealed/go/bin:/bin"}
	_, err := executor.Run(context.Background(), verifyexec.Job{Class: "cold",
		Env: []string{"GOROOT=/host/go", "GOMODCACHE=/host/modules", "PATH=/bin", "GOCACHE=/cache"}})
	if err != nil || environmentValue(inner.job.Env, "GOROOT") != "/sealed/go" ||
		environmentValue(inner.job.Env, "GOMODCACHE") != "/sealed/modules" ||
		environmentValue(inner.job.Env, "GOCACHE") != "/cache" {
		t.Fatalf("trust job = %+v, %v", inner.job, err)
	}
	if _, err := executor.Run(context.Background(), verifyexec.Job{Class: "interactive"}); err == nil {
		t.Fatal("accepted a non-cold trust job")
	}
}

func TestColdExperimentOptions(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		bad  bool
	}{
		{"mutants", []string{"--cold", "--mutants"}, false},
		{"matrix", []string{"--cold", "--detection-matrix"}, false},
		{"alias", []string{"--cold", "--matrix", "--max-mutants=4",
			"--mutation-time=2m", "--new-test-budget=15s"}, false},
		{"zero budget", []string{"--cold", "--matrix", "--new-test-budget=0s"}, false},
		{"mutants require cold", []string{"--mutants"}, true},
		{"matrix requires cold", []string{"--matrix"}, true},
		{"limits require an experiment", []string{"--cold", "--max-mutants=4"}, true},
		{"budget requires matrix", []string{"--cold", "--mutants", "--new-test-budget=2s"}, true},
		{"duplicate matrix", []string{"--cold", "--matrix", "--detection-matrix"}, true},
		{"zero time", []string{"--cold", "--matrix", "--mutation-time=0s"}, true},
		{"invalid count", []string{"--cold", "--mutants", "--max-mutants=-1"}, true},
		{"maps", []string{"--maps"}, false},
		{"cold maps", []string{"--cold", "--maps", "--allow-long"}, false},
		{"long run requires cold", []string{"--allow-long"}, true},
		{"duplicate maps", []string{"--cold", "--maps", "--maps"}, true},
		{"maps with a value", []string{"--cold", "--maps=1"}, true},
		{"cold Memory evidence", []string{"--cold", "--retain-memory-evidence"}, false},
		{"evidence requires cold", []string{"--retain-memory-evidence"}, true},
		{"evidence does not cover experiments", []string{"--cold", "--mutants",
			"--retain-memory-evidence"}, true},
		{"duplicate evidence", []string{"--cold", "--retain-memory-evidence",
			"--retain-memory-evidence"}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := parseColdExperiment(tc.args)
			if (err != nil) != tc.bad {
				t.Fatalf("args %v: %v", tc.args, err)
			}
		})
	}
	got, err := parseColdExperiment([]string{"--cold", "--matrix"})
	if err != nil || got.maxMutants != 20 || got.mutationTime != time.Hour ||
		got.budget != time.Minute || got.maps || got.allowLong {
		t.Fatalf("defaults = %+v, %v", got, err)
	}
	got, err = parseColdExperiment([]string{"--cold", "--allow-long", "--maps"})
	if err != nil || !got.cold || !got.maps || !got.allowLong {
		t.Fatalf("maps and long run = %+v, %v", got, err)
	}
	got, err = parseColdExperiment([]string{"--cold", "--retain-memory-evidence"})
	if err != nil || !got.cold || !got.memoryEvidence {
		t.Fatalf("Memory evidence opt-in = %+v, %v", got, err)
	}
}

type closureExecutor struct{ image string }

func (e closureExecutor) Run(_ context.Context,
	job verifyexec.Job) (verifyexec.Outcome, error) {
	if job.Class != "cold" || job.CompilerWeight != 1 || job.Dir != e.image {
		return verifyexec.Outcome{}, fmt.Errorf("unexpected closure job: %+v", job)
	}
	for _, pkg := range []listedPackage{
		{ImportPath: "example/a", Dir: filepath.Join(e.image, "a")},
		{ImportPath: "example/b", Dir: filepath.Join(e.image, "b"), Deps: []string{"example/a"}},
		{ImportPath: "example/b [example/b.test]", ForTest: "example/b",
			Dir: filepath.Join(e.image, "b"), Deps: []string{"example/a [example/b.test]"}},
	} {
		if err := json.NewEncoder(job.Stdout).Encode(pkg); err != nil {
			return verifyexec.Outcome{}, err
		}
	}
	return verifyexec.Outcome{}, nil
}

func TestColdMutationImportClosure(t *testing.T) {
	image := t.TempDir()
	tests := []mutate.Test{{Package: "./a", Name: "TestA"}, {Package: "./b", Name: "TestB"}}
	got, err := mutationImportClosure(context.Background(), closureExecutor{image}, "run", image,
		[]string{"PATH=/bin"}, tests)
	want := map[string][]string{"a": {"./a/TestA", "./b/TestB"}, "b": {"./b/TestB"}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("closure = %v, want %v; %v", got, want, err)
	}
}

func TestSplitMutationTestKeepsSubtestsInTheirPackage(t *testing.T) {
	pkg, name, ok := splitMutationTest("./p/TestParent/TestChild")
	if !ok || pkg != "./p" || name != "TestParent/TestChild" {
		t.Fatalf("split = %q %q %t", pkg, name, ok)
	}
	pkg, name, ok = splitMutationTest("./TestRoot")
	if !ok || pkg != "." || name != "TestRoot" {
		t.Fatalf("root split = %q %q %t", pkg, name, ok)
	}
	if strings.Contains(mutationCost([]mutate.Test{{Estimate: 0}},
		coldExperimentOptions{maxMutants: 1, mutationTime: time.Second}), "0s; time cap") {
		t.Fatal("missing measurements were treated as zero cost")
	}
}

func TestColdMutationBudgetUsesPreviousInventory(t *testing.T) {
	previous := &verifyfull.Anchor{Proof: proof.Anchor{Tests: map[string]proof.AnchorTest{
		"./p/TestOld": {Status: "passed"},
	}}}
	for _, tc := range []struct {
		name    string
		seconds float64
		budget  time.Duration
		want    string
	}{
		{"over", 0.25, 100 * time.Millisecond, "exceeded"},
		{"under", 0.25, time.Second, "within budget"},
		{"zero budget", 0.25, 0, "exceeded"},
		{"missing measurement", 0, time.Second, "unknown"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			receipt := ledger.Receipt{Results: []ledger.Result{
				{ID: "./p/TestOld", Status: "passed", Seconds: 200},
				{ID: "./p/TestNew", Status: "passed", Seconds: tc.seconds},
			}}
			tests, _, err := mutationTests(receipt, previous)
			if err != nil {
				t.Fatal(err)
			}
			if got := mutate.NewTestBudgetStatus(tests, tc.budget); !strings.HasPrefix(got, tc.want) {
				t.Fatalf("budget = %q, want %q", got, tc.want)
			}
		})
	}
}
