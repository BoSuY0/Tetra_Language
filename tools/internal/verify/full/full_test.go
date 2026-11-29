package full

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"tetra_language/tools/internal/verify"
	verifyexec "tetra_language/tools/internal/verify/exec"
	"tetra_language/tools/internal/verify/slot"
)

type forbiddenExecutor struct{}

func (forbiddenExecutor) Run(context.Context, verifyexec.Job) (verifyexec.Outcome, error) {
	panic("an incomplete full run must not start a job")
}

type forbiddenProof struct{}

func (forbiddenProof) Skip(context.Context, string) (string, error) {
	panic("an incomplete full run must not accept a proof")
}

func TestFullWithoutInputsNeverStartsJobsOrAcceptsProofs(t *testing.T) {
	for _, tc := range []struct {
		name    string
		opts    Options
		code    int
		words   []string
		wantErr bool
	}{
		{"ordinary", Options{}, 4, []string{"No usable cold anchor", "--cold", "sharded pass"}, false},
		{"cold", Options{Cold: true}, 2, []string{"sharded pass"}, true},
		{"cold with mutants", Options{Cold: true, Mutants: true}, 4,
			[]string{"sharded pass", "Incomplete"}, false},
		{"release", Options{Release: true}, 4, []string{"fresh release gate"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var output bytes.Buffer
			tc.opts.Output = &output
			code, err := Run(context.Background(), tc.opts,
				verify.Services{Executor: forbiddenExecutor{}, Narrower: forbiddenProof{}})
			if (err != nil) != tc.wantErr || code != tc.code {
				t.Fatalf("code=%d, error=%v; want %d", code, err, tc.code)
			}
			for _, word := range tc.words {
				if !strings.Contains(output.String(), word) {
					t.Fatalf("output %q is missing %q", output.String(), word)
				}
			}
			if tc.opts.Cold && !strings.HasPrefix(output.String(), coldCost(tc.opts.Root)) {
				t.Fatalf("cost was not stated first: %q", output.String())
			}
		})
	}
}

func TestColdCostUsesInventoryAndReportsMissingEstimate(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "scripts/ci")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "test-tiers.json")
	for _, tc := range []struct {
		data, want string
	}{
		{`{"cold_estimate":"provisional one","extra":true}`, "provisional one"},
		{`{"cold_estimate":"provisional two"}`, "provisional two"},
		{`{"cold_estimate":`, "estimate unavailable"},
	} {
		if err := os.WriteFile(path, []byte(tc.data), 0o600); err != nil {
			t.Fatal(err)
		}
		if got := coldCost(root); !strings.Contains(got, tc.want) {
			t.Fatalf("cost=%q want %q", got, tc.want)
		}
	}
}

type observingColdSlots struct {
	output   *bytes.Buffer
	deadline time.Time
	printed  bool
}

func (s *observingColdSlots) Acquire(ctx context.Context, _ slot.Level) (SlotLease, error) {
	s.deadline, _ = ctx.Deadline()
	output := s.output.String()
	s.printed = strings.Contains(output, "Cold run estimate:") &&
		strings.Contains(output, "cold.sharded-historical-soaks:") &&
		strings.Contains(output, "cold.function-maps: only with --maps:") &&
		strings.Contains(output, "setup and cleanup")
	return nil, errors.New("stop before acquiring a slot")
}

func TestColdEstimatePrecedesSlotAndLimitsWholeRun(t *testing.T) {
	root, _ := readTestInventory(t)
	for _, earlier := range []bool{false, true} {
		t.Run(map[bool]string{false: "whole-run limit", true: "parent deadline"}[earlier],
			func(t *testing.T) {
				ctx := context.Background()
				if earlier {
					var cancel context.CancelFunc
					ctx, cancel = context.WithTimeout(ctx, time.Minute)
					defer cancel()
				}
				var output bytes.Buffer
				slots := &observingColdSlots{output: &output}
				base := t.TempDir()
				opts := Options{Cold: true, SkipMaps: true, Root: root, Output: &output, Slots: slots,
					AnchorDir: filepath.Join(base, "anchors"), RunDir: filepath.Join(base, "runs"),
					Maps: &fakeMaps{}, VerifyImage: func(context.Context, SlotLease) error { return nil }}
				code, err := Run(ctx, opts, verify.Services{Executor: forbiddenExecutor{}})
				if code != 2 || err == nil || !slots.printed || slots.deadline.IsZero() {
					t.Fatalf("code=%d error=%v printed=%t deadline=%v output=%q", code, err,
						slots.printed, slots.deadline, output.String())
				}
				maximum := coldRunWallLimit
				if earlier {
					maximum = time.Minute
				}
				if remaining := time.Until(slots.deadline); remaining > maximum ||
					remaining < maximum-5*time.Second {
					t.Fatalf("deadline after %v; want approximately %v", remaining, maximum)
				}
			})
	}
}
