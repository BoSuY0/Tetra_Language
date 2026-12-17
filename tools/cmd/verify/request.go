package main

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"tetra_language/tools/internal/verify/ledger"
	"tetra_language/tools/internal/verify/preflight"
	"tetra_language/tools/internal/verify/selector"
	"tetra_language/tools/internal/verify/slot"
	"tetra_language/tools/internal/verify/trust"
)

type refused struct{ message string }

func (r *refused) Error() string { return r.message }

// The measured 51.41 s request spent about 42.5 s outside its 8.9 s jobs.
// Charge 43 s for capture, admission, publication, and other request setup.
const requestSetupEstimate = 43 * time.Second

func selected(root string, opts options) ([]selector.Test, slot.Manifest, error) {
	m, err := slot.ReadManifest(root)
	if err != nil {
		return nil, m, fmt.Errorf("read slot manifest: %w", err)
	}
	tests, err := selector.Select(root, opts.Selectors)
	if err != nil {
		var r *selector.Refusal
		if errors.As(err, &r) {
			return nil, m, &refused{err.Error()}
		}
		return nil, m, err
	}
	return tests, namedSlotManifest(m, opts, tests), nil
}

func namedSlotManifest(m slot.Manifest, opts options, tests []selector.Test) slot.Manifest {
	graph := opts.GraphInputs
	for _, test := range tests {
		graph = graph || preflight.UsesKnowledgeGraph(test)
	}
	if !graph {
		return m
	}
	ignored := append([]string{}, m.IgnoredInputs...)
	full := make([]string, 0, len(m.FullIgnoredInputs))
	for _, name := range m.FullIgnoredInputs {
		switch name {
		case ".codegraph", "graphify-out/graph.json", ".codegraph-tool":
			ignored = append(ignored, name)
		default:
			full = append(full, name)
		}
	}
	m.IgnoredInputs, m.FullIgnoredInputs = ignored, full
	return m
}

func checkRequest(root string, opts options) (
	[]selector.Test, slot.Manifest, map[string]liveOnlyEntry, []string, error,
) {
	tests, m, liveOnly, warnings, err := checkInputs(root, opts)
	if err == nil {
		runnable, _ := excludeLiveOnly(tests, liveOnly)
		if _, err = requestTimings(root, runnable, m, opts); err != nil {
			return nil, m, liveOnly, nil, err
		}
	}
	return tests, m, liveOnly, warnings, err
}

func checkInputs(root string, opts options) (
	[]selector.Test, slot.Manifest, map[string]liveOnlyEntry, []string, error,
) {
	tests, m, err := selected(root, opts)
	if err != nil {
		return nil, m, nil, nil, err
	}
	sealed, err := canUseSlot(root)
	if err != nil {
		return nil, m, nil, nil, err
	}
	if opts.NoRetainPass && !sealed {
		return nil, m, nil, nil, &refused{noRetainPassNeedsSlot}
	}
	if opts.QuickRun != nil && (!sealed || !sameTests(opts.QuickRun.Tests, tests)) {
		return nil, m, nil, nil,
			&refused{"advisory quick requires a sealed slot and the exact inferred test IDs"}
	}
	runnable := tests
	var liveOnly map[string]liveOnlyEntry
	if sealed {
		liveOnly, err = readLiveOnly(root)
		if err != nil {
			return nil, m, nil, nil, fmt.Errorf("read live-only inventory: %w", err)
		}
		runnable, _ = excludeLiveOnly(tests, liveOnly)
		// Live-only selections do not build a slot or launch a Go process.
		if len(runnable) == 0 && len(tests) != 0 && opts.QuickRun == nil {
			return tests, m, liveOnly, nil, nil
		}
		if opts.QuickRun != nil && len(runnable) != len(tests) {
			return nil, m, nil, nil, &refused{"an inferred test requires live-only inputs"}
		}
	}
	check := preflight.Check
	if opts.QuickRun != nil && len(runnable) != 0 {
		if _, reviewed := quickModuleScopes[runnable[0].Package]; reviewed {
			check = preflight.CheckGoOnly
		}
	}
	failures := check(context.Background(), root, runnable, m)
	var warnings []string
	if sealed && opts.QuickRun == nil && hasTrustFailure(failures) {
		lock := filepath.Join(root, ".cache/memory-w3-20261011/locks/trust.lock")
		plan, planErr := trust.Inspect(root, lock)
		if planErr == nil {
			failures, warnings = classifyStaleTrust(failures, plan)
		}
	}
	if len(failures) != 0 {
		return nil, m, liveOnly, warnings,
			fmt.Errorf("preflight failed:\n%s", strings.Join(failures, "\n"))
	}
	return tests, m, liveOnly, warnings, nil
}

func hasTrustFailure(failures []string) bool {
	for _, failure := range failures {
		if strings.HasPrefix(failure, "RTM2008 trust inventory differs: ") {
			return true
		}
	}
	return false
}

// Only a named mismatch also observed by Inspect is eligible for derivation.
// Malformed inventories, missing inputs and unknown projections remain errors.
func classifyStaleTrust(failures []string, plan trust.Plan) (remaining, warnings []string) {
	const prefix = "RTM2008 trust inventory differs: "
	const suffix = "; regenerate the trust inventory under its shared lock"
	changed := map[string]bool{}
	for _, path := range plan.ChangedInputs {
		changed[path] = true
	}
	for _, failure := range failures {
		message := strings.TrimSuffix(strings.TrimPrefix(failure, prefix), suffix)
		path := strings.TrimSuffix(message, " differs")
		if path == "projection helper" {
			path = "scripts/tools/rtm_v1_projection_v3.py"
		} else {
			path = strings.TrimPrefix(path, "repo/")
		}
		if strings.HasPrefix(failure, prefix) && strings.HasSuffix(message, " differs") && changed[path] {
			warnings = append(warnings, "RTM2008 trust inventory: "+message+
				"; trust needed by the named jobs will be derived in the sealed slot")
		} else {
			remaining = append(remaining, failure)
		}
	}
	return remaining, warnings
}

func budget(root string, tests []selector.Test, m slot.Manifest, limit time.Duration) error {
	_, err := requestTimings(root, tests, m, options{Budget: limit})
	return err
}

type jobTimes struct {
	tests    map[string]time.Duration
	packages map[string]time.Duration
	overhead map[string]time.Duration
}

func requestTimings(root string, tests []selector.Test, m slot.Manifest, opts options) (
	jobTimes, error,
) {
	tier := runSoakTier()
	history, err := ledger.ReadTimings(filepath.Join(root, ".cache/verify/history.jsonl"), tier)
	if err != nil {
		return jobTimes{}, fmt.Errorf("read duration ledger: %w", err)
	}
	times := jobTimes{tests: history.Tests, packages: make(map[string]time.Duration),
		overhead: history.Overhead}
	for id, d := range history.Tests {
		if i := strings.LastIndexByte(id, '/'); i >= 0 {
			times.packages[id[:i]] = max(times.packages[id[:i]], d)
		}
	}
	jobs, err := opts.planJobs(tests, m)
	if err != nil {
		return times, &refused{err.Error()}
	}
	estimate := requestSetupEstimate + times.schedule(jobs)
	if estimate <= opts.Budget {
		return times, nil
	}
	lines := make([]string, 0, len(tests))
	for _, t := range tests {
		d, label := times.cost(t)
		form := ""
		if t.Package == "./compiler/tests/memory" {
			form = "; " + soakBudgetDescription(tier)
		}
		lines = append(lines, fmt.Sprintf("  %s: %s (%s)%s",
			t.ID(), d.Round(time.Millisecond), label, form))
	}
	return times, &refused{fmt.Sprintf("estimated %s exceeds budget %s (including %s setup):\n%s\n"+
		"Raise --budget or name fewer tests.", estimate.Round(time.Millisecond), opts.Budget,
		requestSetupEstimate, strings.Join(lines, "\n"))}
}

func (h jobTimes) cost(t selector.Test) (time.Duration, string) {
	if d, ok := h.tests[t.ID()]; ok {
		if d == 0 {
			return 10 * time.Millisecond, "passed below timer resolution"
		}
		return d, "measured"
	}
	return max(30*time.Second, h.packages[t.Package]), "unknown, package estimate"
}

// schedule orders the actual execution groups and estimates the last worker's finish.
// A parent test already includes time spent in its subtests.
func (h jobTimes) schedule(jobs []job) time.Duration {
	for i, j := range jobs {
		selected := make(map[string]bool, len(j.tests))
		for _, t := range j.tests {
			selected[t.Name] = true
		}
		var total time.Duration
		for _, t := range j.tests {
			parent, _, sub := strings.Cut(t.Name, "/")
			if sub && selected[parent] {
				continue
			}
			d, _ := h.cost(t)
			total += d
		}
		overhead, known := h.overhead[j.packagePath]
		if !known {
			overhead = time.Second
		}
		jobs[i].estimate = total + overhead
	}
	// makeJobs supplies a deterministic tie order.
	sort.SliceStable(jobs, func(i, j int) bool { return jobs[i].estimate > jobs[j].estimate })
	var lanes [quickWorkers]time.Duration
	for _, j := range jobs {
		min := 0
		for i := 1; i < len(lanes); i++ {
			if lanes[i] < lanes[min] {
				min = i
			}
		}
		lanes[min] += j.estimate
	}
	var longest time.Duration
	for _, d := range lanes {
		if d > longest {
			longest = d
		}
	}
	return longest
}
