package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"tetra_language/tools/internal/verify/evidence"
	verifyfull "tetra_language/tools/internal/verify/full"
	"tetra_language/tools/internal/verify/ledger"
	"tetra_language/tools/internal/verify/proof"
	"tetra_language/tools/internal/verify/selector"
	"tetra_language/tools/internal/verify/slot"
)

const reuseTestID = "./p/TestLong"

func TestReuseReportAttributesSavingsToTheRecordedRun(t *testing.T) {
	root := t.TempDir()
	older := writeReuseFixture(t, root, 1, reuseFixture{opts: options{Record: true},
		fresh: 45, recorded: true, recordSeconds: reuseSeconds(60)})
	writeReuseFixture(t, root, 2, reuseFixture{decision: true, eligible: true, skipped: true})
	writeReuseFixture(t, root, 3, reuseFixture{opts: options{Fresh: true}, baseline: &older,
		decision: true, eligible: true, skipped: true, consult: reuseSeconds(1)})
	writeReuseFixture(t, root, 4, reuseFixture{opts: options{Mutate: true}, baseline: &older,
		decision: true, eligible: true, skipped: true, consult: reuseSeconds(2)})
	writeReuseFixture(t, root, 5, reuseFixture{baseline: &older, decision: true, eligible: true,
		skipped: true, consult: reuseSeconds(9)})
	writeReuseFixture(t, root, 6, reuseFixture{opts: options{Record: true},
		fresh: 150, recorded: true})
	writeReuseFixture(t, root, 7, reuseFixture{baseline: &older, decision: true, eligible: true,
		skipped: true, consult: reuseSeconds(50)})
	writeReuseFixture(t, root, 8, reuseFixture{baseline: &older, decision: true, eligible: true,
		skipped: true, consult: reuseSeconds(4), changedEnv: true})
	writeReuseFixture(t, root, 9, reuseFixture{baseline: &older, decision: true, eligible: true,
		fresh: 41, consult: reuseSeconds(6)})
	writeReuseFixture(t, root, 10, reuseFixture{baseline: &older, decision: true,
		fresh: 42, consult: reuseSeconds(1)})
	writeReuseFixture(t, root, 11, reuseFixture{baseline: &older, decision: true, eligible: true,
		fresh: 42, shared: older, consult: reuseSeconds(1)})
	writeReuseFixture(t, root, 12, reuseFixture{test: "TestUnrelated", irrelevant: true})

	got, err := readReuseData(root)
	if err != nil || len(got.Issues) != 0 || got.RecordingRuns != 2 || len(got.Tests) != 1 {
		t.Fatalf("reuse history: %+v, %v", got, err)
	}
	checkReuseTiming(t, got.RecordingRunWall, 2, 240)
	checkReuseTiming(t, got.RecordingPhaseWall, 1, 60)
	for _, counts := range []reuseCounts{got.Totals, *got.Tests[reuseTestID]} {
		if counts.RecordedPasses != 2 || counts.BaselineConsults != 5 ||
			counts.EligibleConsults != 4 || counts.ProofSkips != 3 || counts.Unattributed != 1 {
			t.Fatalf("reuse counts: %+v", counts)
		}
		checkReuseTiming(t, counts.AvoidedTest, 2, 90)
		if counts.ObservedSkips != 4 {
			t.Fatalf("lost a skip with unknown attribution: %+v", counts)
		}
		checkReuseTiming(t, counts.SingleRecordingCost, 1, 60)
		checkReuseTiming(t, counts.SkipConsult, 3, 63)
		checkReuseTiming(t, counts.TestLessSkipConsult, 2, 31)
	}
	dir, _ := runDir(root, older)
	if _, err := os.Lstat(filepath.Join(dir, "history-summary.json")); !os.IsNotExist(err) {
		t.Fatalf("report wrote a history summary: %v", err)
	}
}

func TestReuseReportSeparatesUnknownFromMeasuredZero(t *testing.T) {
	root := t.TempDir()
	empty, err := readReuseData(root)
	if err != nil {
		t.Fatal(err)
	}
	checkReuseTiming(t, empty.RecordingRunWall, 0, 0)
	checkReuseTiming(t, empty.Totals.TestLessSkipConsult, 0, 0)
	base := writeReuseFixture(t, root, 1, reuseFixture{opts: options{Record: true},
		fresh: 15, recorded: true, recordSeconds: reuseSeconds(0)})
	writeReuseFixture(t, root, 2, reuseFixture{baseline: &base, decision: true, eligible: true,
		skipped: true, consult: reuseSeconds(15)})
	writeReuseFixture(t, root, 3, reuseFixture{baseline: &base, decision: true, eligible: true,
		skipped: true})
	got, err := readReuseData(root)
	if err != nil || len(got.Issues) != 0 || got.Totals.ProofSkips != 2 {
		t.Fatalf("reuse history: %+v, %v", got, err)
	}
	checkReuseTiming(t, got.RecordingPhaseWall, 1, 0)
	checkReuseTiming(t, got.Totals.AvoidedTest, 2, 30)
	checkReuseTiming(t, got.Totals.SkipConsult, 1, 15)
	checkReuseTiming(t, got.Totals.TestLessSkipConsult, 1, 0)
}

func checkReuseTiming(t *testing.T, got reuseTiming, samples int, seconds float64) {
	t.Helper()
	if got.Samples != samples || (samples == 0 && got.Seconds != nil) ||
		(samples != 0 && (got.Seconds == nil || *got.Seconds != seconds)) {
		raw, _ := json.Marshal(got)
		t.Fatalf("timing %s; want %d samples totaling %v seconds", raw, samples, seconds)
	}
}

func reuseSeconds(n float64) *float64 { return &n }

type reuseFixture struct {
	opts                         options
	test, shared                 string
	fresh                        float64
	baseline                     *string
	consult, recordSeconds       *float64
	recorded, decision, eligible bool
	skipped, changedEnv          bool
	irrelevant                   bool
}

func writeReuseFixture(t *testing.T, root string, n int, f reuseFixture) string {
	t.Helper()
	started := time.Date(2026, 11, 18, 12, n*3, 0, 0, time.UTC)
	id := started.Format("20060102T150405") + "-0123456789abcdef"
	dir, _ := runDir(root, id)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	name := f.test
	if name == "" {
		name = "TestLong"
	}
	test := selector.Test{Package: "./p", Name: name}
	raw, err := json.Marshal(spec{Root: root, ID: id, Options: f.opts, Tests: []selector.Test{test}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "request.json"), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	if f.irrelevant {
		return id
	}
	receipt := ledger.Receipt{Schema: "tetra.verify.receipt.v1", Run: id, Status: "passed",
		CheckClass: "quick", Sealed: true, Image: fmt.Sprintf("image-%d", n),
		CaptureLevel: slot.Quick, Started: started, Ended: started.Add(2 * time.Minute),
		EnvironmentDigest: "same", SharedRun: f.shared}
	if f.changedEnv {
		receipt.EnvironmentDigest = "different"
	}
	result := ledger.Result{ID: test.ID(), Status: "passed", Seconds: f.fresh}
	var resultStream string
	if f.skipped {
		result.Status, result.Proof = "skipped", string(proof.EqualOutput)
		receipt.EnforcedRules = []string{result.Proof}
		audit := verifyfull.AuditStore{Dir: filepath.Join(root, ".cache/verify/full-audit")}
		if err := audit.RegisterUse(id, []proof.Rule{proof.EqualOutput}); err != nil {
			t.Fatal(err)
		}
	} else {
		resultStream = fmt.Sprintf("{\"Action\":\"pass\",\"Test\":%q,"+
			"\"Package\":\"tetra_language/p\"}\n", test.Name)
	}
	receipt.Results = []ledger.Result{result}
	resultsPath := filepath.Join(dir, "results.jsonl")
	if err := os.WriteFile(resultsPath, []byte(resultStream), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := ledger.WriteReceipt(dir, receipt); err != nil {
		t.Fatal(err)
	}
	log, err := ledger.Open(filepath.Join(dir, "ledger.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if f.recorded {
		binding, _ := json.Marshal(evidence.Binding{Test: test, ImageDigest: receipt.Image,
			ImageLevel: receipt.CaptureLevel})
		if err := log.Append(reuseEvent{Kind: "recorded_pass", Test: test.ID(),
			Detail: string(binding)}); err != nil {
			t.Fatal(err)
		}
	}
	if f.recordSeconds != nil {
		if err := log.Append(reuseEvent{Kind: "record_end", Seconds: f.recordSeconds}); err != nil {
			t.Fatal(err)
		}
	}
	if f.decision {
		decision, _ := json.Marshal([]proof.Decision{{Test: test.ID(), Rule: proof.EqualOutput,
			WouldSkip: f.eligible, Enforced: f.skipped}})
		if err := log.Append(reuseEvent{Kind: "shadow_decision", Test: test.ID(),
			BaselineRun: f.baseline, Detail: string(decision), Seconds: f.consult}); err != nil {
			t.Fatal(err)
		}
	}
	if err := log.Append(ledger.Event{Kind: "end", Status: receipt.Status}); err != nil {
		t.Fatal(err)
	}
	if err := log.Close(); err != nil {
		t.Fatal(err)
	}
	return id
}
