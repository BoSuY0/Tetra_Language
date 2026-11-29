//go:build linux

package mutate

import (
	"context"
	"testing"
	"time"
)

type delayedMutationSetup struct{}

func (delayedMutationSetup) Prepare(ctx context.Context, _ string) error {
	<-ctx.Done()
	time.Sleep(20 * time.Millisecond)
	return ctx.Err()
}

func TestMutationTimingReportsSetupOverrun(t *testing.T) {
	opts, _ := fixture(t)
	test := Test{Package: "./fixture", Name: "TestOther"}
	opts.Tests, opts.Passed = []Test{test}, map[string]bool{test.ID(): true}
	opts.TimeLimit = 200 * time.Millisecond
	opts.PreSeal = delayedMutationSetup{}
	report, err := Run(context.Background(), opts)
	if err != nil || !report.TimedOut || report.Timing == nil {
		t.Fatalf("timed out setup: report=%+v error=%v", report, err)
	}
	if report.Timing.CapSeconds != 0.2 || report.Timing.SetupSeconds < 0.2 ||
		report.Timing.OverrunSeconds <= 0 {
		t.Fatalf("setup overrun was not reported: %+v", report.Timing)
	}
}
