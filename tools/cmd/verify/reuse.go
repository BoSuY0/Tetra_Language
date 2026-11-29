package main

import (
	"bufio"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"

	"tetra_language/tools/internal/verify/evidence"
	"tetra_language/tools/internal/verify/ledger"
	"tetra_language/tools/internal/verify/proof"
	"tetra_language/tools/internal/verify/selector"
)

type reuseEvent struct {
	Time        time.Time `json:"time"`
	Kind        string    `json:"kind"`
	Test        string    `json:"test,omitempty"`
	Detail      string    `json:"detail,omitempty"`
	Seconds     *float64  `json:"seconds,omitempty"`
	BaselineRun *string   `json:"baseline_run,omitempty"`
}

func measuredShadowDecision(test, baseline, detail string, started time.Time) reuseEvent {
	now := time.Now()
	seconds := now.Sub(started).Seconds()
	return reuseEvent{Time: now, Kind: "shadow_decision", Test: test, Detail: detail,
		Seconds: &seconds, BaselineRun: &baseline}
}

type reuseTiming struct {
	Samples int      `json:"samples"`
	Seconds *float64 `json:"seconds"`
}

func (m *reuseTiming) add(seconds float64) {
	if math.IsNaN(seconds) || math.IsInf(seconds, 0) {
		return
	}
	if m.Seconds == nil {
		m.Seconds = new(float64)
	}
	*m.Seconds += seconds
	m.Samples++
}

type reuseCounts struct {
	RecordedPasses      int         `json:"recorded_passes"`
	SingleRecordingCost reuseTiming `json:"single_test_recording_phase_wall"`
	BaselineConsults    int         `json:"baseline_consults"`
	EligibleConsults    int         `json:"eligible_consults"`
	ObservedSkips       int         `json:"observed_proof_skips"`
	ProofSkips          int         `json:"attributed_proof_skips"`
	Unattributed        int         `json:"unattributed_consults"`
	AvoidedTest         reuseTiming `json:"estimated_avoided_test_time"`
	SkipConsult         reuseTiming `json:"measured_skip_consult_time"`
	TestLessSkipConsult reuseTiming `json:"estimated_test_time_less_skip_consult"`
}

type reuseData struct {
	Schema             string                  `json:"schema"`
	RecordingRuns      int                     `json:"recording_runs"`
	RecordingRunWall   reuseTiming             `json:"recording_run_wall"`
	RecordingPhaseWall reuseTiming             `json:"recording_phase_wall"`
	Totals             reuseCounts             `json:"totals"`
	Tests              map[string]*reuseCounts `json:"tests"`
	Issues             []string                `json:"incomplete_history,omitempty"`
}

type reuseSource struct {
	ended             time.Time
	environment, soak string
	tests             map[string]float64
}

type reuseRequest struct {
	Root    string          `json:"root"`
	ID      string          `json:"id"`
	Options *options        `json:"options"`
	Tests   []selector.Test `json:"tests"`
}

func reuseReport(root string, args []string) int {
	if len(args) != 0 {
		fmt.Fprintln(os.Stderr, "usage: verify reuse")
		return 4
	}
	report, err := readReuseData(root)
	if err != nil {
		fmt.Fprintln(os.Stderr, "reuse:", err)
		return 2
	}
	return printJSON(report)
}

func readReuseData(root string) (reuseData, error) {
	report := reuseData{Schema: "tetra.verify.reuse.v1", Tests: map[string]*reuseCounts{}}
	dir := filepath.Join(root, ".cache/verify/runs")
	if err := canonicalOptionalDirectory(dir); err != nil {
		return report, err
	}
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return report, nil
	}
	if err != nil {
		return report, err
	}
	sources := map[string]reuseSource{}
	first := map[string]time.Time{}
	var requests []reuseRequest
	for _, entry := range entries {
		id := entry.Name()
		path, err := runDir(root, id)
		if !entry.IsDir() || err != nil {
			continue
		}
		req, err := readReuseRequest(path)
		if errors.Is(err, os.ErrNotExist) {
			// Full checks do not use the named-test request file.
			continue
		}
		if err != nil || req.ID != id || req.Root != root {
			report.Issues = append(report.Issues, id+": invalid named-test request")
			continue
		}
		if !req.Options.Record {
			if !req.Options.Fresh && !req.Options.Mutate {
				requests = append(requests, req)
			}
			continue
		}
		receipt, events, err := readReuseRun(path, id)
		if err != nil {
			report.Issues = append(report.Issues, id+": "+err.Error())
			continue
		}
		if events == nil {
			continue
		}
		report.RecordingRuns++
		if !receipt.Started.IsZero() && !receipt.Ended.Before(receipt.Started) {
			report.RecordingRunWall.add(receipt.Ended.Sub(receipt.Started).Seconds())
		}
		ends := events["record_end"]
		if len(ends) == 1 && measuredReuseSeconds(ends[0].Seconds) {
			seconds := *ends[0].Seconds
			report.RecordingPhaseWall.add(seconds)
			if len(req.Tests) == 1 {
				report.test(req.Tests[0].ID()).SingleRecordingCost.add(seconds)
				report.Totals.SingleRecordingCost.add(seconds)
			}
		}
		if receipt.Status != "passed" || receipt.Ended.IsZero() {
			continue
		}
		passes := reuseRecordedPasses(receipt, events["recorded_pass"])
		sources[id] = reuseSource{ended: receipt.Ended, environment: receipt.EnvironmentDigest,
			soak: receipt.SoakForm, tests: passes}
		for test := range passes {
			if first[test].IsZero() || receipt.Ended.Before(first[test]) {
				first[test] = receipt.Ended
			}
			report.test(test).RecordedPasses++
			report.Totals.RecordedPasses++
		}
	}
	for _, req := range requests {
		tests := map[string]bool{}
		for _, test := range req.Tests {
			id := test.ID()
			if !strings.Contains(test.Name, "/") && !first[id].IsZero() {
				tests[id] = true
			}
		}
		if len(tests) == 0 {
			continue
		}
		path, _ := runDir(root, req.ID)
		receipt, events, err := readReuseRun(path, req.ID)
		if err != nil {
			report.Issues = append(report.Issues, req.ID+": "+err.Error())
			continue
		}
		if events == nil || (receipt.Status != "passed" && receipt.Status != "failed") {
			continue
		}
		byTest := uniqueReuseEvents(events["shadow_decision"])
		for _, result := range receipt.Results {
			id := result.ID
			if !tests[id] || !first[id].Before(receipt.Started) ||
				(result.Status != "passed" && result.Status != "failed" && result.Status != "skipped") {
				continue
			}
			event, present := byTest[id]
			counts := []*reuseCounts{&report.Totals, report.Tests[id]}
			if result.Status == "skipped" && result.Proof != "" {
				for _, count := range counts {
					count.ObservedSkips++
				}
			}
			if !present || event.BaselineRun == nil {
				if present || result.Proof != "" {
					for _, count := range counts {
						count.Unattributed++
					}
				}
				continue
			}
			if *event.BaselineRun == "" {
				continue
			}
			source := sources[*event.BaselineRun]
			seconds, found := source.tests[id]
			if !found || !source.ended.Before(receipt.Started) {
				for _, count := range counts {
					count.Unattributed++
				}
				continue
			}
			comparable := source.environment != "" && source.environment == receipt.EnvironmentDigest &&
				source.soak == receipt.SoakForm && validReplaySeconds(seconds)
			for _, count := range counts {
				count.observe(result, event, seconds, comparable)
			}
		}
	}
	sort.Strings(report.Issues)
	return report, nil
}

func (r *reuseData) test(id string) *reuseCounts {
	if r.Tests[id] == nil {
		r.Tests[id] = &reuseCounts{}
	}
	return r.Tests[id]
}

func readReuseRequest(dir string) (reuseRequest, error) {
	file, err := openReuseFile(dir, "request.json")
	if err != nil {
		return reuseRequest{}, err
	}
	defer file.Close()
	const limit = 4 << 20
	info, err := file.Stat()
	if err != nil || info.Size() > limit {
		return reuseRequest{}, errors.New("request is too large or could not be read")
	}
	var request reuseRequest
	if err := decodeBoundedJSON(file, limit+1, &request, false); err != nil {
		return reuseRequest{}, err
	}
	if request.Options == nil {
		return reuseRequest{}, errors.New("missing request options")
	}
	return request, nil
}

func openReuseFile(dir, name string) (*os.File, error) {
	f, err := os.OpenFile(filepath.Join(dir, name), syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	if info, err := f.Stat(); err != nil || !info.Mode().IsRegular() {
		_ = f.Close()
		return nil, fmt.Errorf("%s is not a regular file", name)
	}
	return f, nil
}

func readReuseRun(dir, id string) (ledger.Receipt, map[string][]reuseEvent, error) {
	for _, name := range []string{"receipt.json", "ledger.jsonl", "results.jsonl"} {
		info, err := os.Lstat(filepath.Join(dir, name))
		if err == nil && !info.Mode().IsRegular() {
			return ledger.Receipt{}, nil, fmt.Errorf("%s is not a regular file", name)
		}
	}
	r, err := ledger.ReadReceipt(dir)
	if err != nil {
		return r, nil, err
	}
	if r.Run != id {
		return r, nil, errors.New("inconsistent receipt run ID")
	}
	if !r.Sealed || r.Image == "" || r.CheckClass != "quick" || r.SharedRun != "" {
		return r, nil, nil
	}
	f, err := openReuseFile(dir, "ledger.jsonl")
	if err != nil {
		return r, nil, err
	}
	defer f.Close()
	events := map[string][]reuseEvent{}
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 4096), 8<<20)
	for scanner.Scan() {
		var event reuseEvent
		if err := decodeJSON(scanner.Bytes(), &event); err != nil {
			return r, nil, err
		}
		switch event.Kind {
		case "record_end", "recorded_pass", "shadow_decision":
			events[event.Kind] = append(events[event.Kind], event)
		}
	}
	return r, events, scanner.Err()
}

func measuredReuseSeconds(seconds *float64) bool {
	return seconds != nil && *seconds >= 0 && !math.IsInf(*seconds, 0)
}

func uniqueReuseEvents(events []reuseEvent) map[string]reuseEvent {
	byTest := map[string]reuseEvent{}
	for _, event := range events {
		if _, exists := byTest[event.Test]; exists {
			byTest[event.Test] = reuseEvent{}
		} else {
			byTest[event.Test] = event
		}
	}
	return byTest
}

func reuseRecordedPasses(r ledger.Receipt, events []reuseEvent) map[string]float64 {
	byTest := uniqueReuseEvents(events)
	passes := map[string]float64{}
	for _, result := range r.Results {
		if result.Status != "passed" || result.Proof != "" {
			continue
		}
		var binding evidence.Binding
		if event := byTest[result.ID]; event.Kind != "" &&
			decodeJSON([]byte(event.Detail), &binding) == nil && binding.Test.ID() == result.ID &&
			binding.ImageDigest == r.Image && binding.ImageLevel == r.CaptureLevel {
			passes[result.ID] = result.Seconds
		}
	}
	return passes
}

func (c *reuseCounts) observe(result ledger.Result, event reuseEvent,
	seconds float64, comparable bool) {
	var decisions []proof.Decision
	if decodeJSON([]byte(event.Detail), &decisions) != nil {
		c.Unattributed++
		return
	}
	c.BaselineConsults++
	eligible, enforced := false, false
	for _, decision := range decisions {
		if decision.Test != result.ID || !decision.WouldSkip {
			continue
		}
		switch decision.Rule {
		case proof.ExactRepeat, proof.Unreached, proof.EqualOutput:
			eligible = true
			enforced = enforced || (decision.Enforced && string(decision.Rule) == result.Proof)
		}
	}
	if eligible {
		c.EligibleConsults++
	}
	if result.Status != "skipped" || !enforced {
		return
	}
	c.ProofSkips++
	if measuredReuseSeconds(event.Seconds) {
		c.SkipConsult.add(*event.Seconds)
	}
	if comparable {
		c.AvoidedTest.add(seconds)
		if measuredReuseSeconds(event.Seconds) {
			c.TestLessSkipConsult.add(seconds - *event.Seconds)
		}
	}
}
