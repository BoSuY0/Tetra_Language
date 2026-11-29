//go:build linux

package main

import (
	"fmt"
	"sort"

	"tetra_language/tools/internal/verify/evidence"
	"tetra_language/tools/internal/verify/proof"
)

const (
	// freshJobWorkers is the size of the test job pool in execute.
	freshJobWorkers = 4
	// replayMinSaving is the estimated gain below which a replay is not worth its risk of
	// running longer than measured.
	replayMinSaving = 5.0
)

type replayChoice struct {
	test          string
	seconds, cost float64
}

// freshWall estimates how long the job pool needs for tests of these durations.
func freshWall(seconds []float64) float64 {
	var sum, longest float64
	for _, value := range seconds {
		sum += value
		longest = max(longest, value)
	}
	return max(longest, sum/freshJobWorkers)
}

// chooseReplays picks the replays that shorten the estimated answer. Fresh tests run several at
// a time, while replays run one after another behind one worker build. So a replay that is
// cheaper than its own test can still make the whole run slower. fresh holds the last fresh
// duration of every test that would run. The estimates are the answer without any replay and
// with the chosen ones.
func chooseReplays(fresh map[string]float64, candidates []replayChoice,
	worker float64) (map[string]bool, float64, float64) {
	sort.Slice(candidates, func(i, j int) bool {
		left := candidates[i].seconds - candidates[i].cost
		right := candidates[j].seconds - candidates[j].cost
		if left != right {
			return left > right
		}
		return candidates[i].test < candidates[j].test
	})
	wall := func(replayed int) float64 {
		skip := map[string]bool{}
		total := 0.0
		for _, candidate := range candidates[:replayed] {
			skip[candidate.test] = true
			total += candidate.cost
		}
		if replayed != 0 {
			total += worker
		}
		var rest []float64
		for test, seconds := range fresh {
			if !skip[test] {
				rest = append(rest, seconds)
			}
		}
		return total + freshWall(rest)
	}
	without := wall(0)
	best, bestWall := 0, without
	for replayed := 1; replayed <= len(candidates); replayed++ {
		if estimate := wall(replayed); estimate < bestWall {
			best, bestWall = replayed, estimate
		}
	}
	chosen := map[string]bool{}
	if without-bestWall < replayMinSaving {
		return chosen, without, without
	}
	for _, candidate := range candidates[:best] {
		chosen[candidate.test] = true
	}
	return chosen, without, bestWall
}

// planWall declines, before any consult, the replays that would not shorten the answer and the
// replays of tests that a rule without replay already proves.
func (r *shadowReplay) planWall(tests map[string]bool, passes map[string]evidence.Pass,
	bound map[string]proof.TestEvidence, proven func(string) bool) {
	r.declined = map[string]string{}
	fresh := map[string]float64{}
	var candidates []replayChoice
	var running []string
	for test := range tests {
		if proven != nil && proven(test) {
			r.declined[test] = "a rule without replay already proves this test"
			continue
		}
		running = append(running, test)
		state := r.readiness(test, passes[test], bound[test])
		if state.ready && state.cost > 0 && state.seconds > state.cost {
			candidates = append(candidates, replayChoice{test, state.seconds, state.cost})
		}
	}
	if len(candidates) == 0 {
		return
	}
	// A candidate exists, so the history was read.
	for _, test := range running {
		fresh[test] = r.history.fresh[test]
	}
	chosen, without, with := chooseReplays(fresh, candidates, r.history.worker)
	for _, candidate := range candidates {
		if !chosen[candidate.test] {
			r.declined[candidate.test] = fmt.Sprintf("replay would not shorten this run "+
				"(about %.0fs fresh, %.0fs with the useful replays)", without, with)
		}
	}
}
