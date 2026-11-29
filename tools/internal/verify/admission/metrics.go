//go:build linux

package admission

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"time"

	"tetra_language/internal/strictjson"
)

// HeavySummary reports observed starts and queue waits. Unknown trust impact
// remains separate from confirmed doomed starts.
type HeavySummary struct {
	Starts, Ends, Unfinished   int
	StaleInputStarts           int
	ConfirmedDoomedStale       int
	UnknownDoomedStale         int
	MemoryBelowThresholdStarts int
	UnknownMemoryStarts        int
	MemoryWaits                int
	QueueSamples               int
	QueueP95                   time.Duration
	EditEventsDuringRuns       int
	RunsWithAnObservedEdit     int
}

type heavyEvent struct {
	Schema               string    `json:"schema"`
	ID                   string    `json:"id"`
	Event                string    `json:"event"`
	Time                 time.Time `json:"time"`
	BlockedResource      string    `json:"blocked_resource"`
	V1InputStatus        string    `json:"v1_input_status"`
	DoomedStaleTrust     *bool     `json:"doomed_stale_trust"`
	MemoryBelowThreshold *bool     `json:"memory_below_threshold"`
}

type heavyInterval struct {
	enqueued, started, ended time.Time
}

// SummarizeHeavy rejects a truncated or malformed record. Edit events are
// optional observations written by an edit collector using the same schema.
func SummarizeHeavy(path string) (HeavySummary, error) {
	var summary HeavySummary
	f, err := os.Open(path)
	if err != nil {
		return summary, err
	}
	defer f.Close()
	r := bufio.NewReader(f)
	runs := map[string]*heavyInterval{}
	var edits []time.Time
	for line := 1; ; line++ {
		raw, err := r.ReadBytes('\n')
		if errors.Is(err, io.EOF) && len(raw) == 0 {
			break
		}
		if err != nil {
			return HeavySummary{}, fmt.Errorf("partial heavy ledger at line %d: %w", line, err)
		}
		var event heavyEvent
		err = strictjson.DecodeExtensible(raw, &event, strictjson.UnlimitedLimits())
		if err != nil || event.Schema != "tetra.heavy.event.v1" ||
			event.Event == "" || event.Time.IsZero() {
			return HeavySummary{}, fmt.Errorf("invalid heavy ledger line %d", line)
		}
		if event.Event == "edit" {
			edits = append(edits, event.Time)
			continue
		}
		if event.ID == "" {
			return HeavySummary{}, fmt.Errorf("heavy ledger line %d has no request ID", line)
		}
		run := runs[event.ID]
		if run == nil {
			run = &heavyInterval{}
			runs[event.ID] = run
		}
		switch event.Event {
		case "enqueue":
			if !run.enqueued.IsZero() {
				return HeavySummary{}, fmt.Errorf("duplicate enqueue at line %d", line)
			}
			run.enqueued = event.Time
		case "wait":
			if event.BlockedResource == "memory" || event.BlockedResource == "memory pressure" {
				summary.MemoryWaits++
			}
		case "start":
			if !run.started.IsZero() {
				return HeavySummary{}, fmt.Errorf("duplicate start at line %d", line)
			}
			run.started = event.Time
			summary.Starts++
			if event.V1InputStatus == "stale" {
				summary.StaleInputStarts++
			}
			if event.DoomedStaleTrust == nil && event.V1InputStatus != "fresh" {
				summary.UnknownDoomedStale++
			} else if event.DoomedStaleTrust != nil && *event.DoomedStaleTrust {
				summary.ConfirmedDoomedStale++
			}
			if event.MemoryBelowThreshold == nil {
				summary.UnknownMemoryStarts++
			} else if *event.MemoryBelowThreshold {
				summary.MemoryBelowThresholdStarts++
			}
		case "end":
			if !run.ended.IsZero() {
				return HeavySummary{}, fmt.Errorf("duplicate end at line %d", line)
			}
			run.ended = event.Time
			summary.Ends++
		default:
			return HeavySummary{}, fmt.Errorf("unknown heavy ledger event at line %d", line)
		}
	}
	var waits []time.Duration
	for _, run := range runs {
		if !run.started.IsZero() && run.ended.IsZero() {
			summary.Unfinished++
		}
		if !run.enqueued.IsZero() && !run.started.IsZero() {
			if run.started.Before(run.enqueued) {
				return HeavySummary{}, errors.New("heavy ledger has a negative queue time")
			}
			waits = append(waits, run.started.Sub(run.enqueued))
		}
		if !run.started.IsZero() && !run.ended.IsZero() {
			if run.ended.Before(run.started) {
				return HeavySummary{}, errors.New("heavy ledger has a negative run time")
			}
			edited := false
			for _, at := range edits {
				if !at.Before(run.started) && !at.After(run.ended) {
					summary.EditEventsDuringRuns++
					edited = true
				}
			}
			if edited {
				summary.RunsWithAnObservedEdit++
			}
		}
	}
	sort.Slice(waits, func(i, j int) bool { return waits[i] < waits[j] })
	summary.QueueSamples = len(waits)
	if len(waits) > 0 {
		summary.QueueP95 = waits[(95*len(waits)+99)/100-1]
	}
	return summary, nil
}
