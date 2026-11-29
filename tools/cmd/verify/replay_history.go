package main

import (
	"math"
	"os"
	"path/filepath"

	"tetra_language/tools/internal/verify/ledger"
)

type replayHistory struct {
	fresh  map[string]float64
	cost   map[string]float64
	worker float64
}

// readReplayHistory preserves the newest valid value for each kind of evidence.
func readReplayHistory(root, current string) replayHistory {
	history := replayHistory{fresh: make(map[string]float64), cost: make(map[string]float64)}
	entries, err := os.ReadDir(filepath.Join(root, ".cache/verify/runs"))
	if err != nil {
		return history
	}
	for i := len(entries) - 1; i >= 0; i-- {
		id := entries[i].Name()
		if !entries[i].IsDir() || id == current {
			continue
		}
		path, err := runDir(root, id)
		if err != nil {
			continue
		}
		summary, err := ledger.ReadSummary(path)
		receipt := summary.Receipt
		if err != nil || receipt.Run != id || !receipt.Sealed {
			continue
		}
		freshEligible := receipt.Status == "passed" || receipt.Status == "failed"
		if freshEligible && receipt.CheckClass != "quick" {
			freshEligible = summary.FullResult
		}
		var results []ledger.Result
		if freshEligible {
			results, err = summary.Results()
			freshEligible = err == nil
		}
		if freshEligible {
			thisRun := make(map[string]float64)
			for _, result := range results {
				if result.Proof != "" || (result.Status != "passed" && result.Status != "failed") {
					continue
				}
				if _, exists := history.fresh[result.ID]; exists {
					continue
				}
				if _, duplicate := thisRun[result.ID]; duplicate {
					thisRun[result.ID] = 0
				} else if validReplaySeconds(result.Seconds) {
					thisRun[result.ID] = result.Seconds
				} else {
					thisRun[result.ID] = 0
				}
			}
			for test, seconds := range thisRun {
				history.fresh[test] = seconds
			}
		}
		if receipt.Status != "passed" {
			continue
		}
		events, err := summary.Events()
		if err != nil {
			continue
		}
		measured, estimated := make(map[string]float64), make(map[string]float64)
		var worker float64
		for _, event := range events {
			if event.Status != "passed" || !validReplaySeconds(event.Seconds) {
				continue
			}
			switch {
			case event.Kind == "replay_measurement" && event.Detail == "worker-excluded-v1":
				measured[event.Test] = event.Seconds
			case event.Kind == "replay_estimate" && event.Detail == "baseline-validation-v1":
				estimated[event.Test] = event.Seconds
			case event.Kind == "replay_worker":
				worker = event.Seconds
			}
		}
		for test, seconds := range measured {
			if _, found := history.cost[test]; !found {
				history.cost[test] = seconds
			}
		}
		for test, seconds := range estimated {
			if _, found := history.cost[test]; !found {
				history.cost[test] = seconds
			}
		}
		if history.worker == 0 {
			history.worker = worker
		}
	}
	return history
}

func validReplaySeconds(seconds float64) bool {
	return seconds > 0 && !math.IsNaN(seconds) && !math.IsInf(seconds, 0)
}
