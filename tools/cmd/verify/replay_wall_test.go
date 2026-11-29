//go:build linux

package main

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"tetra_language/tools/internal/verify/evidence"
	"tetra_language/tools/internal/verify/ledger"
	"tetra_language/tools/internal/verify/maps"
	"tetra_language/tools/internal/verify/proof"
	"tetra_language/tools/internal/verify/selector"
	"tetra_language/tools/internal/verify/slot"
)

func TestReplaysAreChosenOnlyWhenTheyShortenTheAnswer(t *testing.T) {
	for _, tc := range []struct {
		name          string
		fresh         map[string]float64
		candidates    []replayChoice
		want          []string
		without, with float64
	}{
		// One long test: 27 s of worker build and 10 s of replay against 107 s.
		{"one long test", map[string]float64{"A": 107}, []replayChoice{{"A", 107, 10}},
			[]string{"A"}, 107, 37},
		// Measured on 2026-11-10: six tests that run four at a time finish sooner fresh.
		{"parallel list", map[string]float64{"A": 41.8, "B": 42.9, "C": 43.5, "D": 31.5,
			"E": 31, "F": 20}, []replayChoice{{"A", 41.8, 11}, {"B", 42.9, 8.8},
			{"C", 43.5, 8.2}, {"D", 31.5, 10.2}}, nil, 52.675, 52.675},
		{"only the long one", map[string]float64{"A": 300, "B": 10, "C": 10, "D": 10, "E": 10,
			"F": 10}, []replayChoice{{"A", 300, 10}, {"B", 10, 9}, {"C", 10, 9}},
			[]string{"A"}, 300, 49.5},
		{"gain under the margin", map[string]float64{"A": 40}, []replayChoice{{"A", 40, 9}},
			nil, 40, 40},
		{"no candidate", map[string]float64{"A": 40}, nil, nil, 40, 40},
	} {
		chosen, without, with := chooseReplays(tc.fresh, tc.candidates, 27)
		var got []string
		for test := range chosen {
			got = append(got, test)
		}
		sort.Strings(got)
		if !reflect.DeepEqual(got, tc.want) || math.Abs(without-tc.without) > 1e-9 ||
			math.Abs(with-tc.with) > 1e-9 {
			t.Fatalf("%s: chose %v, %.3f without, %.3f with", tc.name, got, without, with)
		}
	}
	if wall := freshWall([]float64{10, 10, 10, 10, 10, 10}); wall != 15 {
		t.Fatalf("six equal tests on four workers: %.3f", wall)
	}
}

func TestReplayPlanDeclinesProvenTestsWithoutReadingHistory(t *testing.T) {
	root := t.TempDir()
	log, err := ledger.Open(filepath.Join(root, "ledger.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	defer log.Close()
	replay := shadowReplay{root: root, image: slot.Image{Sealed: true}, log: log}
	tests := map[string]bool{"./p/TestProven": true, "./p/TestUnready": true}
	replay.planWall(tests, map[string]evidence.Pass{}, map[string]proof.TestEvidence{},
		func(test string) bool { return test == "./p/TestProven" })
	if len(replay.declined) != 1 || replay.declined["./p/TestProven"] == "" ||
		replay.historyWalked {
		t.Fatalf("declined %v, history walked %t", replay.declined, replay.historyWalked)
	}
}

func TestReplayPlanDeclinesReadyTestsWhenWorkerMakesReplaySlower(t *testing.T) {
	root := t.TempDir()
	const previous = "20261109T010203-0123456789abcdef"
	dir, err := runDir(root, previous)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "replay"), 0o700); err != nil {
		t.Fatal(err)
	}
	priorLog, err := ledger.Open(filepath.Join(dir, "ledger.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	defer priorLog.Close()
	appendEvent := func(event ledger.Event) {
		t.Helper()
		if err := priorLog.Append(event); err != nil {
			t.Fatal(err)
		}
	}
	detail := func(value any) string {
		t.Helper()
		b, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	// Readiness verifies binding and bytes, without executing these artifacts.
	artifacts := make(map[string]replayArtifact)
	for _, name := range []string{"entry.jsonl", "validator", "validation.json"} {
		path, data := "replay/"+name, []byte(name)
		if err := os.WriteFile(filepath.Join(dir, path), data, 0o600); err != nil {
			t.Fatal(err)
		}
		artifact := replayArtifact{Path: path, SHA256: evidence.Digest(data)}
		artifacts[name] = artifact
		appendEvent(ledger.Event{Kind: "replay_artifact", Detail: detail(artifact)})
	}
	image := slot.Image{Sealed: true, Digest: "sha256:" + evidence.Digest([]byte("image"))}
	imageFacts := proof.ImageEvidence{NonCompiler: "same", CompilerNonGo: "same",
		Inputs: maps.InputSet{Complete: true, Digest: "same"}}
	tests := map[string]bool{}
	passes := map[string]evidence.Pass{}
	bound := map[string]proof.TestEvidence{}
	receipt := ledger.Receipt{Schema: "tetra.verify.receipt.v1", Run: previous, Status: "passed",
		CheckClass: "quick", Sealed: true, Image: image.Digest}
	var results strings.Builder
	for _, name := range []string{"TestOne", "TestTwo"} {
		test := selector.Test{Package: "./p", Name: name}
		id := test.ID()
		tests[id] = true
		baseline := replayBaseline{Schema: "tetra.verify.replay-baseline.v1", Run: previous,
			Test: id, Image: image.Digest, RecordedImage: image.Digest,
			Ledger: artifacts["entry.jsonl"], Validator: artifacts["validator"],
			Validation: artifacts["validation.json"]}
		passes[id] = evidence.Pass{RunID: previous, Passed: true, LedgerDigest: baseline.Ledger.SHA256,
			Binding: evidence.Binding{Test: test, ImageDigest: image.Digest}}
		bound[id] = proof.TestEvidence{Previous: proof.PreviousPass{ImageEvidence: imageFacts},
			Current: imageFacts, ProcessClassKnown: true, ProcessScanImage: image.Digest}
		appendEvent(ledger.Event{Kind: "replay_baseline", Test: id, Detail: detail(baseline)})
		appendEvent(ledger.Event{Kind: "replay_measurement", Test: id, Status: "passed",
			Detail: "worker-excluded-v1", Seconds: 10})
		receipt.Results = append(receipt.Results, ledger.Result{ID: id, Status: "passed", Seconds: 40})
		results.WriteString(detail(testEvent{Action: "pass", Package: "tetra_language/p", Test: name}))
		results.WriteByte('\n')
	}
	appendEvent(ledger.Event{Kind: "replay_worker", Status: "passed", Seconds: 25})
	appendEvent(ledger.Event{Kind: "end", Status: "passed"})
	if err := os.WriteFile(filepath.Join(dir, "results.jsonl"),
		[]byte(results.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := ledger.WriteReceipt(dir, receipt); err != nil {
		t.Fatal(err)
	}
	log, err := ledger.Open(filepath.Join(root, "current.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	defer log.Close()
	executor := &replayFixtureExecutor{t: t}
	replay := shadowReplay{root: root, image: image, log: log, executor: executor}

	replay.planWall(tests, passes, bound, nil)
	for id := range tests {
		if !strings.HasPrefix(replay.declined[id], "replay would not shorten this run") {
			t.Fatalf("expected the 45 s replay plan to lose to 40 s fresh: declined %v", replay.declined)
		}
	}

	// Omitting worker setup makes the same two replays win in 20 s.
	replay.history.worker = 0
	replay.planWall(tests, passes, bound, nil)
	if len(replay.declined) != 0 || executor.calls != 0 {
		t.Fatalf("without worker time: declined %v, jobs started %d", replay.declined, executor.calls)
	}
}
