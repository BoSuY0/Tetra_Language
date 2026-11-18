//go:build linux

package trust

import (
	"context"
	"errors"
	"testing"
	"time"

	"tetra_language/tools/internal/verify/admission"
	verifyexec "tetra_language/tools/internal/verify/exec"
)

type trustExecutor struct {
	jobs []verifyexec.Job
	wait time.Duration
	err  error
}

func (e *trustExecutor) Run(_ context.Context, job verifyexec.Job) (verifyexec.Outcome, error) {
	e.jobs = append(e.jobs, job)
	return verifyexec.Outcome{QueueWait: e.wait}, e.err
}

func TestDeriverUsesColdScopedExecutor(t *testing.T) {
	e := &trustExecutor{}
	d := Deriver{Executor: e, Class: "cold", RunKey: "watch"}
	if err := d.generate(context.Background(), "/slot", [][]string{{"go", "run", "x"}},
		[]string{"A=B"}); err != nil {
		t.Fatal(err)
	}
	if len(e.jobs) != 1 || e.jobs[0].Class != "cold" || e.jobs[0].RunKey != "watch" ||
		e.jobs[0].Dir != "/slot" || e.jobs[0].CompilerWeight != 1 {
		t.Fatalf("unexpected trust job: %+v", e.jobs)
	}
	// The admission wait of each step is reported apart from its whole time.
	e.wait = 3 * time.Second
	var steps, queued []time.Duration
	commands := [][]string{{"go", "run", "x"}, {"go", "run", "y"}}
	if err := d.generateTimed(context.Background(), "/slot", commands, nil, &steps,
		&queued); err != nil || len(steps) != 2 || len(queued) != 2 || queued[0] != e.wait ||
		queued[1] != e.wait {
		t.Fatalf("steps=%v queued=%v error=%v", steps, queued, err)
	}
	e.err = admission.ErrScopeUncertain
	err := d.generate(context.Background(), "/slot", [][]string{{"go"}}, nil)
	if !errors.Is(err, admission.ErrScopeUncertain) {
		t.Fatalf("scope uncertainty lost: %v", err)
	}
}
