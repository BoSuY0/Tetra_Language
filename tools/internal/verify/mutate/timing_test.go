package mutate

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestMutationTimingReportsCapAndPhases(t *testing.T) {
	report, err := Run(context.Background(), Options{TimeLimit: time.Second})
	if err == nil || report.Timing == nil {
		t.Fatalf("invalid experiment must retain its timing: report=%+v error=%v", report, err)
	}
	if !report.Timing.CapKnown || report.Timing.CapSeconds != 1 || report.Timing.SetupSeconds < 0 ||
		report.Timing.TrialSeconds != 0 || report.Timing.CleanupSeconds != 0 ||
		report.Timing.OverrunSeconds != 0 {
		t.Fatalf("unexpected timing: %+v", report.Timing)
	}
	raw, err := json.Marshal(report)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"setup_seconds", "trial_seconds", "cleanup_seconds",
		"cap_seconds", "cap_known", "overrun_seconds"} {
		if !strings.Contains(string(raw), `"`+name+`"`) {
			t.Errorf("report omits %s: %s", name, raw)
		}
	}
	for _, text := range []string{"setup", "trial", "cleanup", "cap", "overrun",
		"not kernel-enforced"} {
		if !strings.Contains(report.Strength(), text) {
			t.Errorf("summary omits %q: %s", text, report.Strength())
		}
	}
	legacy, err := json.Marshal(Report{})
	if err != nil || strings.Contains(string(legacy), `"Timing"`) {
		t.Fatalf("legacy report encoding changed: %s, %v", legacy, err)
	}
	unknown := (Report{Timing: &Timing{}}).Strength()
	if !strings.Contains(unknown, "cap and overrun unknown") {
		t.Fatalf("unknown cap was not disclosed: %s", unknown)
	}
}
