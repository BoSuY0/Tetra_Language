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
		name    string
		soak    bool
		outcome string
		calls   int
	}{
		{"ordinary", false, "pass", 0},
		{"soak", true, "not_measured", 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			result := runShard(context.Background(), root, Options{
				Timeout: time.Minute, Stream: io.Discard,
				swapState: func() (swapCounters, error) {
					calls++
					return swapCounters{In: uint64(calls)}, nil
				},
			}, shard{Package: goPackage{ImportPath: "example/" + tc.name, Dir: root},
				Binary: binary, Names: []string{"TestOrdinary"}, Soak: tc.soak})
			if calls != tc.calls || (result.Err != nil) != tc.soak || len(result.Failures) != 0 ||
				len(result.Tests) != 1 || result.Tests[0].Outcome != tc.outcome {
				t.Fatalf("%s shard: calls=%d result=%+v", tc.name, calls, result)
			}
		})
	}
}
