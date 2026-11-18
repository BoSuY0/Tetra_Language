//go:build linux

package admission

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestHeavyMetricsAndPartialLedger(t *testing.T) {
	path := filepath.Join(t.TempDir(), "events.jsonl")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	t0 := time.Unix(100, 0).UTC()
	encode := json.NewEncoder(f)
	stale, low := true, false
	for _, event := range []heavyEvent{
		{Schema: "tetra.heavy.event.v1", ID: "a", Event: "enqueue", Time: t0},
		{Schema: "tetra.heavy.event.v1", ID: "a", Event: "wait", Time: t0,
			BlockedResource: "memory"},
		{Schema: "tetra.heavy.event.v1", ID: "a", Event: "wait", Time: t0,
			BlockedResource: "memory pressure"},
		{Schema: "tetra.heavy.event.v1", ID: "a", Event: "start", Time: t0.Add(time.Second),
			V1InputStatus: "stale", DoomedStaleTrust: &stale, MemoryBelowThreshold: &low},
		{Schema: "tetra.heavy.event.v1", Event: "edit", Time: t0.Add(2 * time.Second)},
		{Schema: "tetra.heavy.event.v1", ID: "a", Event: "end", Time: t0.Add(3 * time.Second)},
		{Schema: "tetra.heavy.event.v1", ID: "b", Event: "enqueue", Time: t0},
		{Schema: "tetra.heavy.event.v1", ID: "b", Event: "start", Time: t0.Add(2 * time.Second)},
	} {
		if err := encode.Encode(event); err != nil {
			t.Fatal(err)
		}
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	got, err := SummarizeHeavy(path)
	if err != nil || got.Starts != 2 || got.Ends != 1 || got.Unfinished != 1 ||
		got.StaleInputStarts != 1 || got.ConfirmedDoomedStale != 1 ||
		got.UnknownDoomedStale != 1 || got.MemoryWaits != 2 || got.QueueSamples != 2 ||
		got.QueueP95 != 2*time.Second || got.RunsWithAnObservedEdit != 1 {
		t.Fatalf("summary = %+v, %v", got, err)
	}
	f, err = os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString(`{"event":`); err != nil {
		t.Fatal(err)
	}
	f.Close()
	if _, err := SummarizeHeavy(path); err == nil {
		t.Fatal("partial ledger was accepted")
	}
}
