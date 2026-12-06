package goshard

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	verifyexec "tetra_language/tools/internal/verify/exec"
)

func TestSoakSwapMeasurement(t *testing.T) {
	for _, tc := range []struct {
		name        string
		before      swapCounters
		after       swapCounters
		readErr     error
		wantOutcome string
		wantReason  string
	}{
		{"stable", swapCounters{In: 10, Out: 5}, swapCounters{In: 10, Out: 5}, nil, "pass", ""},
		{"swap in", swapCounters{In: 10, Out: 5}, swapCounters{In: 11, Out: 5}, nil,
			"not_measured", "pswpin 10 -> 11"},
		{"swap out", swapCounters{In: 10, Out: 5}, swapCounters{In: 10, Out: 6}, nil,
			"not_measured", "pswpout 5 -> 6"},
		{"unavailable", swapCounters{}, swapCounters{}, errors.New("unavailable"),
			"not_measured", "unavailable"},
		{"counter reset", swapCounters{In: 10}, swapCounters{In: 1}, nil,
			"not_measured", "backwards"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result := jobResult{Tests: []testResult{{Name: "TestSoak", Outcome: "pass"},
				{Name: "TestFailure", Outcome: "fail"}}}
			err := invalidateSwappedSoak(&result, tc.before, tc.after, tc.readErr, nil)
			if result.Tests[0].Outcome != tc.wantOutcome || result.Tests[1].Outcome != "fail" {
				t.Fatalf("test outcomes: %+v", result.Tests)
			}
			if tc.wantReason == "" && (err != nil || result.Err != nil) {
				t.Fatalf("stable swap counters rejected: %v", err)
			}
			if tc.wantReason != "" && (err == nil || result.Err == nil ||
				!strings.Contains(err.Error(), tc.wantReason)) {
				t.Fatalf("expected not measured (%s), got %v", tc.wantReason, err)
			}
		})
	}
}

func TestSwapInDoesNotStopOrdinaryShard(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "shards"), 0o755); err != nil {
		t.Fatal(err)
	}
	binary := filepath.Join(root, "test-binary")
	data := "#!/bin/sh\nprintf '=== RUN   TestOrdinary\\n--- PASS: TestOrdinary (0.00s)\\nPASS\\n'\n"
	if err := os.WriteFile(binary, []byte(data), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name                      string
		soak, scoped, development bool
		outcome                   string
		calls                     int
	}{
		{"ordinary", false, true, false, "pass", 0},
		{"machine counters", true, false, false, "not_measured", 2},
		{"job counters", true, true, false, "pass", 0},
		{"prebuilt development soak", true, true, true, "pass", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			weight := 1
			if tc.development {
				weight = 0
			}
			scope := &testSoakScope{t: t, weight: weight}
			opts := Options{
				Timeout: time.Minute, Stream: io.Discard, Development: tc.development,
				Env: envWith(os.Environ(), map[string]string{"TETRA_MEMORY_SOAK_TIER": "light"}),
				swapState: func() (swapCounters, error) {
					calls++
					return swapCounters{In: uint64(calls)}, nil
				},
			}
			if tc.scoped {
				opts.soakExecutor = scope
			}
			result := runShard(context.Background(), root, opts,
				shard{Package: goPackage{ImportPath: "example/" + tc.name, Dir: root}, RSSMiB: 512,
					Binary: binary, Names: []string{"TestOrdinary"}, Soak: tc.soak})
			measured := tc.outcome == "pass"
			if calls != tc.calls || (result.Err == nil) != measured || len(result.Failures) != 0 ||
				scope.called != (tc.soak && tc.scoped) || len(result.Tests) != 1 ||
				result.Tests[0].Outcome != tc.outcome {
				t.Fatalf("%s shard: machine calls=%d scoped=%v result=%+v",
					tc.name, calls, scope.called, result)
			}
		})
	}
}

type testSoakScope struct {
	t      *testing.T
	called bool
	weight int
}

func (e *testSoakScope) Run(ctx context.Context, job verifyexec.Job) (verifyexec.Outcome, error) {
	e.called = true
	if !job.NoSwap || job.Class != "cold" || job.CompilerWeight != e.weight {
		e.t.Fatalf("soak scope did not request swap isolation: %+v", job)
	}
	outcome, err := (verifyexec.Direct{}).Run(ctx, job)
	outcome.SwapAccounted = true
	return outcome, err
}
