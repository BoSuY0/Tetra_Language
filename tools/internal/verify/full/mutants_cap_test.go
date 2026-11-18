package full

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
	"tetra_language/tools/internal/verify/ledger"
	"tetra_language/tools/internal/verify/mutate"
	"tetra_language/tools/internal/verify/slot"
)

type lowHeadroomSlots struct{ stage string }

func (s lowHeadroomSlots) Acquire(context.Context, slot.Level) (SlotLease, error) {
	return nil, fmt.Errorf("%s: %w", s.stage, &slot.MetadataHeadroomError{Bytes: 1})
}

func TestFullSlotHeadroomRefusalWritesReceipt(t *testing.T) {
	for _, stage := range []string{"slot", "module cache"} {
		t.Run(stage, func(t *testing.T) {
			opts, plan, raw, _, _ := machineFixture(t)
			opts.Slots = lowHeadroomSlots{stage: stage}
			code, err := runPlan(context.Background(), opts,
				verify.Services{Executor: &fakeExecutor{}}, plan, raw)
			var low *slot.MetadataHeadroomError
			if code != 2 || !errors.As(err, &low) {
				t.Fatalf("code=%d error=%v", code, err)
			}
			runs, err := os.ReadDir(opts.RunDir)
			if err != nil || len(runs) != 1 {
				t.Fatalf("run directories=%v error=%v", runs, err)
			}
			receipt, err := ledger.ReadReceipt(filepath.Join(opts.RunDir, runs[0].Name()))
			if err != nil || receipt.Status != "incomplete" || len(receipt.Warnings) != 1 ||
				!strings.Contains(receipt.Warnings[0], "remove finished verify images") {
				t.Fatalf("receipt=%+v error=%v", receipt, err)
			}
		})
	}
}

func TestColdExperimentReportsCapWhenPreservationFails(t *testing.T) {
	for _, tc := range []struct {
		name  string
		limit time.Duration
		known bool
	}{
		{"requested cap", time.Nanosecond, true},
		{"no cap supplied", 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			opts, plan, raw, _, _ := machineFixture(t)
			if err := os.MkdirAll(filepath.Join(opts.Root, ".cache/v"), 0o700); err != nil {
				t.Fatal(err)
			}
			opts.Mutants = true
			called := false
			opts.Experiment = &ExperimentConfig{TimeLimit: tc.limit,
				Run: func(context.Context, ExperimentInput) (mutate.Report, bool, error) {
					called = true
					return mutate.Report{}, false, nil
				}}
			cold := func(ctx context.Context, options Options, services verify.Services) (int, error) {
				return runPlan(ctx, options, services, plan, raw)
			}
			code, err := runColdExperimentWith(context.Background(), opts,
				verify.Services{Executor: &fakeExecutor{}}, cold)
			if code != 2 || err == nil || !strings.Contains(err.Error(), "preserve cold image") || called {
				t.Fatalf("code=%d error=%v callback=%t", code, err, called)
			}
			anchor, err := latestAnyAnchor(opts.AnchorDir, opts.RunDir)
			if err != nil {
				t.Fatal(err)
			}
			record, err := ReadMutationReport(filepath.Join(opts.RunDir, anchor.Receipt.Run))
			if err != nil || record.Report.Timing == nil {
				t.Fatalf("mutation report: %+v, %v", record, err)
			}
			timing := record.Report.Timing
			if timing.CapKnown != tc.known || timing.CapSeconds != tc.limit.Seconds() ||
				(tc.known && timing.OverrunSeconds <= 0) || (!tc.known && timing.OverrunSeconds != 0) {
				t.Fatalf("timing=%+v elapsed=%v", timing, record.Report.Elapsed)
			}
		})
	}
}
