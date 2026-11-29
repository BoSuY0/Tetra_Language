//go:build linux

package mutate

import (
	"bytes"
	"context"
	"errors"
	"io"
	"sync"
	"testing"
	"time"

	"tetra_language/tools/internal/verify/admission"
	verifyexec "tetra_language/tools/internal/verify/exec"
)

type observedExecutor struct {
	executor verifyexec.Executor
	started  chan struct{}
}

func (e observedExecutor) Run(ctx context.Context, job verifyexec.Job) (verifyexec.Outcome, error) {
	job.Stdout = &observedOutput{dst: job.Stdout, started: e.started}
	return e.executor.Run(ctx, job)
}

type observedOutput struct {
	dst     io.Writer
	started chan struct{}
	data    bytes.Buffer
	once    sync.Once
}

func (w *observedOutput) Write(p []byte) (int, error) {
	_, _ = w.data.Write(p)
	if bytes.Contains(w.data.Bytes(), []byte(`"Action":"run"`)) &&
		bytes.Contains(w.data.Bytes(), []byte(`"Test":"TestSlow"`)) {
		w.once.Do(func() { close(w.started) })
	}
	return w.dst.Write(p)
}

// The interactive request is a real admission ticket. Its /bin/true command
// never starts: the parent test owns one of the four reserved slots.
func TestRealQueuedRequestAbandonsRunningMutant(t *testing.T) {
	options, _ := fixture(t)
	jobExecutor, err := admission.New(admission.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if reason := jobExecutor.Limitation(); reason != "" {
		t.Skip("cgroup admission unavailable: " + reason)
	}
	test := Test{Package: "./fixture", Name: "TestSlow"}
	status, detail, err := runTest(context.Background(), options, options.Source.Root, test)
	if err != nil || status != "passed" {
		t.Fatalf("baseline: %s %s %v", status, detail, err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	queued, started := make(chan struct{}), make(chan struct{})
	options.Tests, options.Passed = []Test{test}, map[string]bool{test.ID(): true}
	options.Preempt = queued
	options.Services.Executor = observedExecutor{executor: jobExecutor, started: started}
	type mutationResult struct {
		report Report
		err    error
	}
	done := make(chan mutationResult, 1)
	go func() {
		report, err := Run(ctx, options)
		done <- mutationResult{report, err}
	}()
	select {
	case <-started:
	case result := <-done:
		t.Fatalf("mutant did not start: %+v, %v", result.report, result.err)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	queuedAt := make(chan time.Time, 1)
	var once sync.Once
	realExecutor, err := admission.New(admission.Config{OnWait: func(wait admission.Wait) {
		once.Do(func() {
			queuedAt <- time.Now().Add(-wait.Age)
			close(queued)
		})
	}})
	if err != nil {
		t.Fatal(err)
	}
	realCtx, cancelReal := context.WithCancel(ctx)
	defer cancelReal()
	realDone := make(chan error, 1)
	go func() {
		_, err := realExecutor.Run(realCtx, verifyexec.Job{RunKey: "real-queue-measurement",
			Name: "queued real request", Class: "interactive", Argv: []string{"/bin/true"},
			CompilerWeight: 4, MemoryMiB: 1, Dir: options.LiveRoot, Env: options.Env})
		realDone <- err
	}()
	var since time.Time
	select {
	case since = <-queuedAt:
	case err := <-realDone:
		t.Fatalf("real request did not queue: %v", err)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	result := <-done
	latency := time.Since(since)
	cancelReal()
	if err := <-realDone; !errors.Is(err, context.Canceled) {
		t.Fatalf("cancel queued request: %v", err)
	}
	if result.err != nil || !result.report.Abandoned || len(result.report.Trials) != 1 ||
		result.report.Trials[0].Status != "abandoned" {
		t.Fatalf("real queue preemption: %+v, %v", result.report, result.err)
	}
	if result.report.Trials[0].Detail == "" {
		t.Fatal("canceled executor did not report its outcome")
	}
	t.Logf("real interactive queue to canceled cold test: %s; executor: %s", latency,
		result.report.Trials[0].Detail)
}
