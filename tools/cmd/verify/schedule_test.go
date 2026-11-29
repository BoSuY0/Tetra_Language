package main

import (
	"path/filepath"
	"testing"
	"time"

	"tetra_language/tools/internal/verify/ledger"
	"tetra_language/tools/internal/verify/selector"
	"tetra_language/tools/internal/verify/slot"
)

func TestQuickScheduleRunsLongestGroupFirstWithoutDoubleCounting(t *testing.T) {
	const pkg = "./fixture"
	var tests []selector.Test
	h := jobTimes{tests: map[string]time.Duration{}}
	for i, name := range []string{"TestA", "TestB", "TestC", "TestD", "TestZ", "TestZ/child"} {
		test := selector.Test{Package: pkg, Name: name}
		tests = append(tests, test)
		h.tests[test.ID()] = []time.Duration{2, 2, 2, 2, 10, 8}[i] * time.Second
	}
	jobs, err := makeJobs(tests, slot.Manifest{})
	if err != nil {
		t.Fatal(err)
	}
	if cost := h.schedule(jobs); cost != 11*time.Second || len(jobs) != 5 ||
		jobs[0].tests[0].Name != "TestZ" || len(jobs[0].tests) != 2 ||
		jobs[1].tests[0].Name != "TestA" {
		t.Fatalf("estimate=%s jobs=%+v", cost, jobs)
	}
}

func TestQuickBudgetDistinguishesFastUnknownAndOtherPackages(t *testing.T) {
	root := t.TempDir()
	t.Setenv(soakTierVariable, "light")
	for id, seconds := range map[string]float64{"./p/TestFast": 0, "./q/TestSlow": 121} {
		err := ledger.RecordHistory(filepath.Join(root, ".cache/verify/history.jsonl"),
			ledger.Event{Kind: "test_end", Test: id, Status: "passed",
				SoakForm: "light", Seconds: seconds})
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		pkg, name string
		limit     time.Duration
		fits      bool
	}{
		{"./p", "TestFast", 2 * time.Second, true},
		{"./p", "TestUnknown", time.Second, false},
		{"./p", "TestUnknown", 31 * time.Second, true},
		{"./q", "TestUnknown", 30 * time.Second, false},
	} {
		err := budget(root, []selector.Test{{Package: tc.pkg, Name: tc.name}},
			slot.Manifest{}, requestSetupEstimate+tc.limit)
		if (err == nil) != tc.fits {
			t.Fatalf("%s/%s budget %s: %v", tc.pkg, tc.name, tc.limit, err)
		}
	}
}
