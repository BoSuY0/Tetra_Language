package full

import (
	"fmt"
	"reflect"
	"testing"
	"time"
)

type testWeights map[string]float64

func (w testWeights) Weight(id string) (float64, bool) {
	value, ok := w[id]
	return value, ok
}

func TestAuditSampleBoundsAndWeights(t *testing.T) {
	candidates := []AuditCandidate{
		{TestID: "a", Rule: "N3", EstimateSeconds: 10},
		{TestID: "b", Rule: "N3", EstimateSeconds: 10},
		{TestID: "unknown", Rule: "N3"},
	}
	first, err := drawAuditSample(candidates, testWeights{"a": 10}, 20, 31)
	if err != nil {
		t.Fatal(err)
	}
	second, err := drawAuditSample(candidates, testWeights{"a": 10}, 20, 31)
	if err != nil || !reflect.DeepEqual(first, second) || first.Seed != 31 ||
		first.EstimatedSeconds > 20 || len(first.Tests) == 0 {
		t.Fatalf("sample is not reproducible or exceeds budget: %+v, %v", first, err)
	}
	var highWeightSelected int
	for seed := uint64(1); seed <= 200; seed++ {
		sample, err := drawAuditSample(candidates[:2], testWeights{"a": 10}, 10, seed)
		if err != nil {
			t.Fatal(err)
		}
		if sample.Tests[0].TestID == "a" {
			highWeightSelected++
		}
	}
	if highWeightSelected < 150 {
		t.Fatalf("reach weight did not favor a: %d of 200", highWeightSelected)
	}
	for _, tc := range []struct {
		name       string
		candidates []AuditCandidate
		budget     float64
	}{
		{"zero budget", candidates, 0},
		{"duplicate", []AuditCandidate{candidates[0], candidates[0]}, 30},
		{"missing rule", []AuditCandidate{{TestID: "a"}}, 30},
		{"too expensive", []AuditCandidate{{TestID: "a", Rule: "N3", EstimateSeconds: 31}}, 30},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := drawAuditSample(tc.candidates, nil, tc.budget, 1); err == nil {
				t.Fatal("invalid audit was accepted")
			}
		})
	}
}

func TestAuditSampleSeededCatchRate(t *testing.T) {
	const trials = 1000
	var fakeProofs []AuditCandidate
	for i := 0; i < 100; i++ {
		fakeProofs = append(fakeProofs, AuditCandidate{
			TestID: fmt.Sprintf("test-%03d", i), Rule: "wrong-rule", EstimateSeconds: 5})
	}
	started := time.Now()
	wrongRuleCaught, wrongTestCaught := 0, 0
	for seed := uint64(1); seed <= trials; seed++ {
		sample, err := drawAuditSample(fakeProofs, nil, 30, seed)
		if err != nil || len(sample.Tests) != 6 {
			t.Fatalf("seed %d: %+v, %v", seed, sample, err)
		}
		// The first scenario makes every proof by the rule wrong; the second
		// makes only test-000 wrong. All test executions here are simulated.
		ruleMismatch, testMismatch := false, false
		for _, test := range sample.Tests {
			if test.Rule == "wrong-rule" {
				ruleMismatch = true
			}
			if test.TestID == "test-000" {
				testMismatch = true
			}
		}
		if ruleMismatch {
			wrongRuleCaught++
		}
		if testMismatch {
			wrongTestCaught++
		}
	}
	if wrongRuleCaught != trials || wrongTestCaught < 20 || wrongTestCaught > 120 {
		t.Fatalf("unexpected seeded catch counts: rule=%d test=%d", wrongRuleCaught, wrongTestCaught)
	}
	t.Logf("simulated audits=%d; wrong rule caught=%d; wrong test caught=%d; "+
		"selection time=%.6f s; each simulated audit selected 30 s of tests",
		trials, wrongRuleCaught, wrongTestCaught, time.Since(started).Seconds())
}
