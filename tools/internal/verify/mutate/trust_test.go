//go:build linux

package mutate

import (
	"context"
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

type trustDiagnosticExecutor struct{ stdout, stderr string }

func (e trustDiagnosticExecutor) Run(_ context.Context,
	job verifyexec.Job) (verifyexec.Outcome, error) {
	_, _ = fmt.Fprint(job.Stdout, e.stdout)
	_, _ = fmt.Fprint(job.Stderr, e.stderr)
	return verifyexec.Outcome{ExitCode: 1}, nil
}

func TestTrustDiagnosticCannotCatchMutant(t *testing.T) {
	for _, code := range []string{"RTM1011", "RTM2008"} {
		for _, where := range []string{"stdout", "stderr"} {
			t.Run(code+"/"+where, func(t *testing.T) {
				e := trustDiagnosticExecutor{
					stdout: "{\"Action\":\"fail\",\"Test\":\"TestX\"}\n",
				}
				if where == "stdout" {
					e.stdout += "{\"Action\":\"output\",\"Output\":\"" + code + "\"}\n"
				} else {
					e.stderr = code
				}
				opts := Options{Services: verify.Services{Executor: e}}
				status, detail, err := runTest(context.Background(), opts, "/image",
					Test{Package: "./p", Name: "TestX"})
				if err != nil || status != "invalid" || !strings.Contains(detail, code) {
					t.Fatalf("got %q %q: %v", status, detail, err)
				}
			})
		}
	}
}

func TestTrustDiagnosticAcrossWritesAndOutputLimit(t *testing.T) {
	var output limitedBuffer
	_, _ = output.Write([]byte(strings.Repeat("x", 8<<20)))
	_, _ = output.Write([]byte("RTM"))
	_, _ = output.Write([]byte("2008"))
	if !output.truncated || output.trustCode != "RTM2008" {
		t.Fatalf("lost diagnostic after capture limit: %+v", output)
	}
}

type verifyMutantPreSeal struct {
	t    *testing.T
	path string
}

type failingTrustPreSeal struct{}

func (failingTrustPreSeal) Prepare(context.Context, string) error {
	return fmt.Errorf("generator: %w", &TrustDiagnosticError{Code: "RTM2008"})
}

func TestMutantTrustGeneratorDiagnosticIsInvalid(t *testing.T) {
	opts, _ := fixture(t)
	opts.PreSeal = failingTrustPreSeal{}
	test := Test{Package: "./fixture", Name: "TestOther"}
	opts.Tests, opts.Passed = []Test{test}, map[string]bool{test.ID(): true}
	mutants, _, err := Candidates(opts.Source.Root, opts.Changes, 1)
	if err != nil || len(mutants) != 1 {
		t.Fatalf("candidates: %v %v", mutants, err)
	}
	trial := try(context.Background(), opts, mutants[0], false)
	if trial.Status != "invalid" || !strings.Contains(trial.Detail, "RTM2008") ||
		trial.RetainedAt == "" {
		t.Fatalf("generator diagnostic: %+v", trial)
	}
}

func (p *verifyMutantPreSeal) Prepare(ctx context.Context, image string) error {
	p.path = image
	data, err := os.ReadFile(filepath.Join(image, "fixture/code.go"))
	if err != nil || !strings.Contains(string(data), "!(x < 3)") {
		return fmt.Errorf("pre-seal did not receive mutant bytes: %w", err)
	}
	value, err := exec.CommandContext(ctx, "btrfs", "property", "get", "-ts", image, "ro").Output()
	if err != nil || strings.TrimSpace(string(value)) != "ro=false" {
		return fmt.Errorf("mutant was sealed before trust: %s: %w", value, err)
	}
	return nil
}

func TestMutantPreparedBeforeSealInDirectSlot(t *testing.T) {
	opts, _ := fixture(t)
	prep := &verifyMutantPreSeal{t: t}
	opts.PreSeal = prep
	opts.SlotDir = filepath.Join(opts.LiveRoot, ".cache/v")
	t.Cleanup(func() {
		if prep.path != "" {
			if _, err := os.Stat(prep.path); err == nil {
				if err := slot.Cleanup(context.Background(), prep.path,
					[]string{".cache", ".tetra_cache"}); err != nil {
					t.Error(err)
				}
			}
		}
	})
	test := Test{Package: "./fixture", Name: "TestOther"}
	opts.Tests, opts.Passed = []Test{test}, map[string]bool{test.ID(): true}
	mutants, _, err := Candidates(opts.Source.Root, opts.Changes, 1)
	if err != nil || len(mutants) != 1 {
		t.Fatalf("candidates: %v %v", mutants, err)
	}
	trial := try(context.Background(), opts, mutants[0], false)
	if trial.Status != "survived" || prep.path == "" || trial.RetainedAt != "" {
		t.Fatalf("trial = %+v, slot %q", trial, prep.path)
	}
	if filepath.Dir(prep.path) != opts.SlotDir {
		t.Fatalf("slot %q is not a direct child of %q", prep.path, opts.SlotDir)
	}
}

func TestCopiedSourceIsSealedAndIndependent(t *testing.T) {
	opts, _ := fixture(t)
	copy, err := CopySource(context.Background(), opts.Source, opts.LiveRoot, opts.WorkDir,
		filepath.Join(opts.LiveRoot, ".cache/v"), fixturePreSeal{})
	if err != nil || copy == nil {
		t.Fatalf("source copy: %v", err)
	}
	t.Cleanup(func() {
		if err := copy.Discard(context.Background()); err != nil {
			t.Error(err)
		}
	})
	if err := checkSource(context.Background(), copy.Source); err != nil {
		t.Fatal(err)
	}
	original, err := os.ReadFile(filepath.Join(opts.Source.Root, "fixture/code.go"))
	if err != nil {
		t.Fatal(err)
	}
	cloned, err := os.ReadFile(filepath.Join(copy.Source.Root, "fixture/code.go"))
	if err != nil || string(original) != string(cloned) {
		t.Fatalf("copied source differs: %v", err)
	}
	path := filepath.Join(copy.Source.Root, "fixture/code.go")
	if err := os.WriteFile(path, []byte("bad"), 0); err == nil {
		t.Fatal("copied source is writable")
	}
}

func TestCopiedSourceRejectsSymbolicSlotDirectory(t *testing.T) {
	root := t.TempDir()
	cache := filepath.Join(root, ".cache")
	for _, name := range []string{"real", "work"} {
		if err := os.MkdirAll(filepath.Join(cache, name), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(filepath.Join(cache, "real"), filepath.Join(cache, "v")); err != nil {
		t.Fatal(err)
	}
	_, err := CopySource(context.Background(), Source{}, root, filepath.Join(cache, "work"),
		filepath.Join(cache, "v"), nil)
	if err == nil {
		t.Fatal("accepted a symbolic slot directory")
	}
}

type orderedTestExecutor struct{ tests []string }

func (e *orderedTestExecutor) Run(_ context.Context,
	job verifyexec.Job) (verifyexec.Outcome, error) {
	name := strings.Trim(job.Argv[6], "^$")
	e.tests = append(e.tests, name)
	_, _ = fmt.Fprintf(job.Stdout, "{\"Action\":\"pass\",\"Test\":%q}\n", name)
	return verifyexec.Outcome{}, nil
}

func TestMutantRunsOnlyReachingTestsShortestFirst(t *testing.T) {
	opts, _ := fixture(t)
	short := Test{Package: "./fixture", Name: "TestShort", Estimate: time.Second}
	long := Test{Package: "./fixture", Name: "TestLong", Estimate: 3 * time.Second}
	other := Test{Package: "./fixture", Name: "TestOther", Estimate: time.Millisecond}
	opts.Tests = []Test{long, other, short}
	opts.Passed = map[string]bool{short.ID(): true, long.ID(): true, other.ID(): true}
	opts.TestsByDir = map[string][]string{"fixture": {short.ID(), long.ID()}}
	executor := &orderedTestExecutor{}
	opts.Services.Executor = executor
	mutants, _, err := Candidates(opts.Source.Root, opts.Changes, 1)
	if err != nil || len(mutants) != 1 {
		t.Fatalf("candidates: %v %v", mutants, err)
	}
	trial := try(context.Background(), opts, mutants[0], true)
	if trial.Status != "survived" || strings.Join(executor.tests, ",") != "TestShort,TestLong" {
		t.Fatalf("trial = %+v, order = %v", trial, executor.tests)
	}
	opts.TestsByDir = map[string][]string{}
	trial = try(context.Background(), opts, mutants[0], true)
	if trial.Status != "incomplete" || len(trial.TestsRun) != 0 {
		t.Fatalf("unknown closure = %+v", trial)
	}
}

func TestParentPreemptionMarksTrialAbandoned(t *testing.T) {
	opts, _ := fixture(t)
	test := Test{Package: "./fixture", Name: "TestOther"}
	opts.Tests, opts.Passed = []Test{test}, map[string]bool{test.ID(): true}
	started := make(chan struct{})
	opts.Services.Executor = blockingExecutor{started: started}
	ctx, cancel := context.WithCancelCause(context.Background())
	defer cancel(nil)
	result := make(chan Report, 1)
	go func() {
		report, _ := Run(ctx, opts)
		result <- report
	}()
	select {
	case <-started:
	case <-time.After(20 * time.Second):
		t.Fatal("mutation did not start")
	}
	cancel(ErrPreempted)
	report := <-result
	if !report.Abandoned || len(report.Trials) != 1 || report.Trials[0].Status != "abandoned" {
		t.Fatalf("parent preemption = %+v", report)
	}
}
