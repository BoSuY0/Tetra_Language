package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"tetra_language/tools/internal/verify/evidence"
	"tetra_language/tools/internal/verify/ledger"
	"tetra_language/tools/internal/verify/proof"
	"tetra_language/tools/internal/verify/slot"
)

func TestReplayHistoryIndexMatchesLegacyLookups(t *testing.T) {
	root := t.TempDir()
	const test = "./p/TestOne"
	for i, tc := range []struct {
		status string
		sealed bool
		cost   float64
	}{
		{"passed", true, 4.5},
		{"passed", false, 3},
		{"failed", true, 2},
	} {
		id := fmt.Sprintf("20261109T01020%d-0123456789abcdef", i+1)
		dir := filepath.Join(root, ".cache/verify/runs", id)
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		log, err := ledger.Open(filepath.Join(dir, "ledger.jsonl"))
		if err != nil {
			t.Fatal(err)
		}
		for _, event := range []ledger.Event{
			{Kind: "replay_estimate", Test: test, Status: "passed",
				Detail: "baseline-validation-v1", Seconds: tc.cost + 1},
			{Kind: "replay_measurement", Test: test, Status: "passed",
				Detail: "worker-excluded-v1", Seconds: tc.cost},
			{Kind: "replay_worker", Status: "passed", Seconds: tc.cost * 2},
			{Kind: "end", Status: tc.status},
		} {
			if err := log.Append(event); err != nil {
				t.Fatal(err)
			}
		}
		if err := log.Close(); err != nil {
			t.Fatal(err)
		}
		r := ledger.Receipt{Schema: "tetra.verify.receipt.v1", Run: id, Status: tc.status,
			CheckClass: "quick", Sealed: tc.sealed,
			Results: []ledger.Result{{ID: test, Status: tc.status, Seconds: tc.cost * 10}}}
		if err := ledger.WriteReceipt(dir, r); err != nil {
			t.Fatal(err)
		}
		action := "pass"
		if tc.status == "failed" {
			action = "fail"
		}
		line := fmt.Sprintf("{\"Action\":%q,\"Package\":\"tetra_language/p\",\"Test\":\"TestOne\"}\n",
			action)
		if err := os.WriteFile(filepath.Join(dir, "results.jsonl"), []byte(line), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	// The first pass validates every run in full; the second reads the stored
	// summaries of the two sealed runs and must give the same answers.
	var first []replayHistory
	for pass := 0; pass < 2; pass++ {
		storedBefore, fullBefore := ledger.SummaryReads()
		for i, current := range []string{"", "20261109T010203-0123456789abcdef"} {
			index := readReplayHistory(root, current)
			if index.fresh[test] != replayFreshSeconds(root, current, test) ||
				index.cost[test] != replayMeasuredCost(root, current, test) ||
				index.worker != replayWorkerMeasuredCost(root, current) {
				t.Fatalf("index differs from legacy lookups: %+v", index)
			}
			if pass == 0 {
				first = append(first, index)
			} else if !reflect.DeepEqual(index, first[i]) {
				t.Fatalf("summary walk differs from the full read: %+v, %+v", index, first[i])
			}
		}
		storedAfter, fullAfter := ledger.SummaryReads()
		stored, full := storedAfter-storedBefore, fullAfter-fullBefore
		if pass == 1 && (stored == 0 || full >= stored) {
			t.Fatalf("second pass: stored=%d full=%d", stored, full)
		}
	}
	if first[0].fresh[test] != 20 || first[0].cost[test] != 4.5 || first[0].worker != 9 {
		t.Fatalf("history values: %+v", first[0])
	}
	for i, wantSummary := range []bool{true, false, true} {
		id := fmt.Sprintf("20261109T01020%d-0123456789abcdef", i+1)
		_, err := os.Lstat(filepath.Join(root, ".cache/verify/runs", id, "history-summary.json"))
		if (err == nil) != wantSummary {
			t.Fatalf("run %s summary present=%t, want %t", id, err == nil, wantSummary)
		}
	}
}

func TestReplayConsultSkipsHistoryWhenNotReady(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "ledger.jsonl")
	log, err := ledger.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	replay := shadowReplay{root: root, image: slot.Image{Sealed: true}, log: log}
	_, detail := replay.consult(context.Background(), "./p/TestOne", evidence.Pass{},
		proof.TestEvidence{})
	if err := log.Close(); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if replay.historyWalked || replay.consultCount != 1 || replay.consultDuration <= 0 ||
		strings.Contains(string(raw), "replay_history_walk") ||
		!strings.Contains(detail, "times were not looked up") {
		t.Fatalf("not-ready consult walked history or omitted its reason: %s", detail)
	}
}
