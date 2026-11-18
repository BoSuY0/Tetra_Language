package ledger

import (
	"path/filepath"
	"testing"
	"time"
)

func TestCostsSeparateSoakFormsAndOrdinaryRuns(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.jsonl")
	events := []Event{
		{Kind: "test_end", Test: "p/Old", Status: "passed", Seconds: 86},
		{Kind: "test_end", Test: "p/Fast", Status: "passed", Seconds: 3, SoakForm: "light"},
		{Kind: "test_end", Test: "p/Fast", Status: "passed", Seconds: 2, SoakForm: "light"},
		{Kind: "test_end", Test: "p/Short", Status: "passed", Seconds: 12, SoakForm: "short"},
		{Kind: "recorded_pass", Test: "p/Fast", Seconds: 200, SoakForm: "light"},
		{Kind: "mutation", Test: "p/Fast", Seconds: 300, SoakForm: "light"},
		{Kind: "test_end", Test: "p/Fast", Status: "incomplete", Seconds: 400, SoakForm: "light"},
	}
	for _, event := range events {
		if err := RecordHistory(path, event); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		form, test string
		known      time.Duration
		unknown    time.Duration
	}{
		{"", "p/Old", 86 * time.Second, 86 * time.Second},
		{"light", "p/Fast", 3 * time.Second, 3 * time.Second},
		{"short", "p/Short", 12 * time.Second, 12 * time.Second},
		{"unseen", "p/Fast", 0, 30 * time.Second},
	} {
		t.Run(soakTestName(tc.form), func(t *testing.T) {
			costs, unknown, err := Costs(path, tc.form)
			if err != nil || costs[tc.test] != tc.known || unknown != tc.unknown {
				t.Fatalf("costs=%v unknown=%s error=%v", costs, unknown, err)
			}
		})
	}
}

func soakTestName(form string) string {
	if form == "" {
		return "historical"
	}
	return form
}
