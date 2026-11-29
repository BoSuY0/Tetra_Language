package answer

import (
	"fmt"
	"testing"
	"time"

	"tetra_language/tools/internal/verify/ledger"
)

func TestFailureMemoryUsesRecordedIdentity(t *testing.T) {
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	current := ledger.Receipt{Run: "current", Image: "same", EnvironmentDigest: "env",
		Started: base.Add(100 * time.Hour)}
	var history History
	for i := 0; i < 24; i++ {
		status := "passed"
		if i == 3 || i == 5 || i == 7 || i == 23 {
			status = "failed"
		}
		history.Runs = append(history.Runs, ledger.Receipt{
			Run: fmt.Sprint(i), Image: "same", EnvironmentDigest: "env",
			Ended:   base.Add(time.Duration(24-i) * time.Hour),
			Results: []ledger.Result{{ID: "pkg/Test", Status: status}},
		})
	}
	history.Runs = append(history.Runs,
		ledger.Receipt{Run: "different", Image: "changed", EnvironmentDigest: "env",
			Ended: base.Add(30 * time.Hour), Results: []ledger.Result{{ID: "pkg/Test", Status: "failed"}}},
		ledger.Receipt{Run: "skipped", Image: "same", EnvironmentDigest: "env",
			Ended: base.Add(31 * time.Hour), Results: []ledger.Result{{ID: "pkg/Test", Status: "skipped"}}})
	m := FailureMemory(history, current, "pkg/Test", 20)
	if !m.Known || m.Runs != 20 || m.Failures != 3 {
		t.Fatalf("wrong identity-bound memory: %+v", m)
	}
	current.EnvironmentDigest = ""
	if FailureMemory(history, current, "pkg/Test", 20).Known {
		t.Fatal("missing environment was treated as known")
	}
}

func TestRankRecordsSlowAndRepeatedExecutions(t *testing.T) {
	run := ledger.Receipt{Image: "image", EnvironmentDigest: "env", Results: []ledger.Result{
		{ID: "slow", Status: "passed", Seconds: 10},
		{ID: "fast", Status: "failed", Seconds: 1},
		{ID: "skip", Status: "skipped", Seconds: 100},
	}}
	ranking := Rank(History{Runs: []ledger.Receipt{run, run}})
	if len(ranking.Slow) != 2 || ranking.Slow[0].Test != "slow" ||
		len(ranking.Duplicates) != 2 || ranking.Duplicates[0].Runs != 2 {
		t.Fatalf("bad ranking: %+v", ranking)
	}
}

func TestSharedReceiptsDoNotCountAsFreshExecutions(t *testing.T) {
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	owner := ledger.Receipt{Run: "owner", Image: "image", EnvironmentDigest: "env",
		Ended: base, Results: []ledger.Result{{ID: "pkg/Test", Status: "failed", Seconds: 2}}}
	joined := owner
	joined.Run, joined.SharedRun = "joined", "owner"
	current := ledger.Receipt{Run: "current", Image: "image", EnvironmentDigest: "env",
		Started: base.Add(time.Hour)}
	history := History{Runs: []ledger.Receipt{owner, joined}}
	memory := FailureMemory(history, current, "pkg/Test", 20)
	if memory.Runs != 1 || memory.Failures != 1 {
		t.Fatalf("shared result counted twice: %+v", memory)
	}
	ranking := Rank(history)
	if len(ranking.Slow) != 1 || ranking.Slow[0].Runs != 1 || len(ranking.Duplicates) != 0 {
		t.Fatalf("shared result inflated ranking: %+v", ranking)
	}
}
