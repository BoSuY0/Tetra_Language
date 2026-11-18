//go:build linux

package mutate

import (
	"context"
	"errors"
	"testing"
	"time"

	"tetra_language/tools/internal/verify/admission"
	verifyexec "tetra_language/tools/internal/verify/exec"
)

func TestProductionQueuePreemptsRunningMutant(t *testing.T) {
	options, _ := fixture(t)
	executor, err := admission.New(admission.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if reason := executor.Limitation(); reason != "" {
		t.Skip("scope admission unavailable: " + reason)
	}
	test := Test{Package: "./fixture", Name: "TestSlow"}
	status, detail, err := runTest(context.Background(), options, options.Source.Root, test)
	if err != nil || status != "passed" {
		t.Fatalf("baseline: %s %s %v", status, detail, err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	preempt, err := executor.RealRequestSignal(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-preempt:
		t.Skip("another real request is already pending")
	default:
	}
	started := make(chan struct{})
	options.Tests, options.Passed = []Test{test}, map[string]bool{test.ID(): true}
	options.Preempt = preempt
	options.Services.Executor = observedExecutor{executor: executor, started: started}
	type result struct {
		report Report
		err    error
	}
	done := make(chan result, 1)
	go func() {
		report, err := Run(ctx, options)
		done <- result{report, err}
	}()
	select {
	case <-started:
	case result := <-done:
		t.Fatalf("mutant did not start: %+v, %v", result.report, result.err)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	realCtx, stopReal := context.WithCancel(ctx)
	realDone := make(chan error, 1)
	queuedAt := time.Now()
	go func() {
		_, err := executor.Run(realCtx, verifyexec.Job{RunKey: "production-preempt-test",
			Name: "interactive preemption test", Class: "interactive", Argv: []string{"/bin/true"},
			CompilerWeight: 4, MemoryMiB: 1, Dir: options.LiveRoot, Env: options.Env})
		realDone <- err
	}()
	var outcome result
	select {
	case outcome = <-done:
	case <-ctx.Done():
		stopReal()
		t.Fatal(ctx.Err())
	}
	latency := time.Since(queuedAt)
	stopReal()
	if err := <-realDone; !errors.Is(err, context.Canceled) {
		t.Fatalf("stop queued request: %v", err)
	}
	if outcome.err != nil || !outcome.report.Abandoned || len(outcome.report.Trials) != 1 ||
		outcome.report.Trials[0].Status != "abandoned" {
		t.Fatalf("production preemption: %+v, %v", outcome.report, outcome.err)
	}
	t.Logf("request start to canceled mutant: %s", latency)
}
