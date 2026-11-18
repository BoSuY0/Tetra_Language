package evidence

import (
	"testing"

	"tetra_language/tools/internal/verify/proof"
)

func TestShadowPersistenceAndComparison(t *testing.T) {
	for _, tc := range []struct {
		name       string
		fresh      FreshResult
		compared   int
		difference int
	}{
		{"equal", FreshResult{Completed: true, Passed: true, OutputDigest: Digest([]byte("old")),
			Seconds: 2}, 1, 0},
		{"output changed", FreshResult{Completed: true, Passed: true,
			OutputDigest: Digest([]byte("new")), Seconds: 2}, 1, 0},
		{"test failed", FreshResult{Completed: true, Seconds: 2}, 1, 1},
		{"missing digest", FreshResult{Completed: true, Passed: true, Seconds: 2}, 1, 0},
		{"interrupted", FreshResult{Seconds: 2}, 0, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store, _ := NewStore(t.TempDir())
			id := "./compiler/example/TestExample"
			shadow := Shadow{Schema: "tetra.verify.shadow.v1", RunID: "run", TestID: id,
				PreviousOutput: Digest([]byte("old")), Decisions: []proof.Decision{
					{Test: id, Rule: proof.ExactRepeat, WouldSkip: true},
					{Test: id, Rule: proof.Unreached},
				}}
			if err := store.WriteShadow(shadow); err != nil {
				t.Fatal(err)
			}
			comparison, err := store.CompareShadow("run", id, tc.fresh)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := store.ReadComparison("run", id); err != nil {
				t.Fatal(err)
			}
			summary, err := Summarize([]ShadowComparison{comparison})
			if err != nil || summary[0].Candidates != 1 || summary[0].Compared != tc.compared ||
				summary[0].Differences != tc.difference || summary[1].Candidates != 0 {
				t.Fatalf("summary = %+v, %v", summary, err)
			}
			freshRuns := 0
			if tc.fresh.Completed {
				freshRuns = 1
			}
			if summary[0].FreshRuns != freshRuns || summary[1].FreshRuns != freshRuns {
				t.Fatalf("fresh runs = %+v", summary)
			}
			if _, err := store.CompareShadow("run", id, tc.fresh); err == nil {
				t.Fatal("overwrote comparison")
			}
		})
	}
}

func TestShadowRejectsEnforcementAndWrongTest(t *testing.T) {
	store, _ := NewStore(t.TempDir())
	id := "./compiler/example/TestExample"
	shadow := Shadow{Schema: "tetra.verify.shadow.v1", RunID: "run", TestID: id,
		PreviousOutput: Digest([]byte("old")), Decisions: []proof.Decision{
			{Test: id, Rule: proof.ExactRepeat, WouldSkip: true, Enforced: true},
		}}
	if err := store.WriteShadow(shadow); err == nil {
		t.Fatal("accepted enforced decision")
	}
	shadow.Decisions[0].Enforced = false
	shadow.Decisions[0].Test = "./other/TestExample"
	if err := store.WriteShadow(shadow); err == nil {
		t.Fatal("accepted another test's decision")
	}
}
