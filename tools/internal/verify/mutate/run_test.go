package mutate

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"tetra_language/tools/internal/verify"
	verifyexec "tetra_language/tools/internal/verify/exec"
)

type fakeExecutor struct {
	output string
	exit   int
	budget bool
	job    verifyexec.Job
}

func (f *fakeExecutor) Run(_ context.Context, job verifyexec.Job) (verifyexec.Outcome, error) {
	f.job = job
	_, _ = fmt.Fprint(job.Stdout, f.output)
	return verifyexec.Outcome{ExitCode: f.exit, CPUBudgetExceeded: f.budget}, nil
}

func TestRunTestRequiresNamedTerminalEvent(t *testing.T) {
	test := Test{Package: "./p", Name: "TestX/sub.name"}
	cases := []struct {
		name, output, want string
		exit               int
		budget             bool
	}{
		{"pass", `{"Action":"pass","Test":"TestX/sub.name"}` + "\n", "passed", 0, false},
		{"fail", `{"Action":"fail","Test":"TestX/sub.name"}` + "\n", "failed", 1, false},
		{"compile error", `{"Action":"fail","Package":"p"}` + "\n", "invalid", 1, false},
		{"not selected", `{"Action":"pass","Test":"TestOther"}` + "\n", "invalid", 0, false},
		{"future event fields", `{"Action":"pass","Test":"TestX/sub.name","Time":"now"}`,
			"passed", 0, false},
		{"torn line after pass", `{"Action":"pass","Test":"TestX/sub.name"}` + "\n" +
			`{"Action":`, "passed", 0, false},
		{"torn terminal line", `{"Action":"pass","Test":"TestX/sub.name"`, "invalid", 0, false},
		{"CPU budget", `{"Action":"fail","Test":"TestX/sub.name"}` + "\n", "invalid", 1, true},
		{"skipped child", `{"Action":"skip","Test":"TestX/sub.name/child"}` + "\n" +
			`{"Action":"pass","Test":"TestX/sub.name"}` + "\n", "invalid", 0, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			executor := &fakeExecutor{output: tc.output, exit: tc.exit, budget: tc.budget}
			options := Options{RunKey: "test", Services: verify.Services{Executor: executor}}
			got, _, err := runTest(context.Background(), options, "/image", test)
			if err != nil || got != tc.want {
				t.Fatalf("status = %q, %v", got, err)
			}
			if executor.job.Class != "cold" || executor.job.CompilerWeight != 1 ||
				executor.job.Argv[6] != `^TestX$/^sub\.name$` {
				t.Fatalf("job = %+v", executor.job)
			}
		})
	}
}

func TestMatrixAndStrengthAreInformational(t *testing.T) {
	tests := []Test{{Package: "./p", Name: "TestA", New: true, Estimate: 2 * time.Second},
		{Package: "./p", Name: "TestB"}, {Package: "./p", Name: "TestC"}}
	trials := []Trial{
		{Status: "caught", CaughtBy: []string{tests[0].ID()}},
		{Status: "caught", CaughtBy: []string{tests[0].ID(), tests[1].ID()}},
		{Status: "survived", Mutant: Mutant{Function: "F", Path: "p/f.go", Line: 4}},
	}
	got := noUnique(trials, tests)
	if len(got) != 2 || got[0] != tests[1].ID() || got[1] != tests[2].ID() {
		t.Fatalf("no unique catches = %v", got)
	}
	if got := budgetStatus(tests, time.Second); !strings.HasPrefix(got, "exceeded") {
		t.Fatal(got)
	}
	gotStrength := (Report{Trials: trials, Abandoned: true}).Strength()
	if !strings.Contains(gotStrength, "2 of 3") ||
		!strings.Contains(gotStrength, "F at p/f.go:4 survived") ||
		!strings.Contains(gotStrength, "abandoned") {
		t.Fatal(gotStrength)
	}
	trials = append(trials, Trial{Status: "invalid"})
	if noUnique(trials, tests) != nil {
		t.Fatal("incomplete matrix claimed a redundancy")
	}
}
