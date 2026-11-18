package main

import (
	"path/filepath"
	"testing"
	"time"

	"tetra_language/tools/internal/verify/admission"
)

func TestHeavySlots(t *testing.T) {
	for _, tc := range []struct {
		input string
		want  int
		valid bool
	}{
		{"", 1, true}, {"1", 1, true}, {"4", 4, true}, {"0", 0, false},
		{"5", 0, false}, {"invalid", 0, false},
	} {
		got, err := parseSlots(tc.input)
		if (err == nil) != tc.valid || got != tc.want {
			t.Fatalf("parseSlots(%q) = %d, %v", tc.input, got, err)
		}
	}
}

func TestHeavyAppendEvents(t *testing.T) {
	dir := t.TempDir()
	started := time.Unix(100, 0).UTC()
	base := event{Schema: "tetra.heavy.event.v1", ID: "one", Slots: 1, Session: "test"}
	for i, kind := range []string{"enqueue", "start", "end"} {
		e := base
		e.Event, e.Time = kind, started.Add(time.Duration(i)*time.Second)
		if err := appendEvent(dir, e); err != nil {
			t.Fatal(err)
		}
	}
	summary, err := admission.SummarizeHeavy(filepath.Join(dir, "heavy.events.jsonl"))
	if err != nil || summary.Starts != 1 || summary.Ends != 1 || summary.QueueP95 != time.Second {
		t.Fatalf("summary = %+v, %v", summary, err)
	}
}
