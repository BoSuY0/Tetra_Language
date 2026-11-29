package ledger

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

// summaryFixture writes one valid run with a recorded pass and a replay cost.
func summaryFixture(t *testing.T, dir, run string, sealed bool) Receipt {
	t.Helper()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	log, err := Open(filepath.Join(dir, "ledger.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	for _, event := range []Event{
		{Kind: "start"},
		{Kind: "recorded_pass", Test: "./p/TestOne", Seconds: 1.5, Detail: `{"binding":1}`},
		{Kind: "shadow_decision", Test: "./p/TestOne", Detail: "[]"},
		{Kind: "replay_worker", Status: "passed", Seconds: 0.25},
		{Kind: "end", Status: "passed"},
	} {
		if err := log.Append(event); err != nil {
			t.Fatal(err)
		}
	}
	if err := log.Close(); err != nil {
		t.Fatal(err)
	}
	line := `{"Action":"pass","Package":"tetra_language/p","Test":"TestOne"}` + "\n"
	if err := os.WriteFile(filepath.Join(dir, "results.jsonl"), []byte(line), 0o600); err != nil {
		t.Fatal(err)
	}
	receipt := Receipt{Schema: "tetra.verify.receipt.v1", Run: run, Status: "passed",
		Sealed: sealed, Image: "sha256:image", CheckClass: "quick",
		Started: time.Unix(100, 0).UTC(), Ended: time.Unix(160, 0).UTC(),
		Results: []Result{{ID: "./p/TestOne", Status: "passed", Seconds: 1.25}}}
	if err := WriteReceipt(dir, receipt); err != nil {
		t.Fatal(err)
	}
	return receipt
}

// countSummaryReads returns counters relative to the moment of the call.
func countSummaryReads(t *testing.T) (stored, full func() int) {
	t.Helper()
	storedBase, fullBase := SummaryReads()
	return func() int { now, _ := SummaryReads(); return int(now - storedBase) },
		func() int { _, now := SummaryReads(); return int(now - fullBase) }
}

func summaryView(t *testing.T, s Summary) (Receipt, []Event) {
	t.Helper()
	receipt, err := s.FullReceipt()
	if err != nil {
		t.Fatal(err)
	}
	events, err := s.Events()
	if err != nil {
		t.Fatal(err)
	}
	return receipt, events
}

func TestSummaryIsUsedAndEqualsTheFullRead(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "one")
	summaryFixture(t, dir, "one", true)
	stored, full := countSummaryReads(t)
	first, err := ReadSummary(dir)
	if err != nil || first.Stored || full() != 1 {
		t.Fatalf("first read: stored=%t full=%d error=%v", first.Stored, full(), err)
	}
	second, err := ReadSummary(dir)
	if err != nil || !second.Stored || stored() != 1 || full() != 1 {
		t.Fatalf("second read: stored=%t counts=%d/%d error=%v", second.Stored, stored(), full(), err)
	}
	wantReceipt, wantEvents := summaryView(t, first)
	gotReceipt, gotEvents := summaryView(t, second)
	if !reflect.DeepEqual(gotReceipt, wantReceipt) || !reflect.DeepEqual(gotEvents, wantEvents) {
		t.Fatalf("stored view differs:\n%+v\n%+v\n%+v\n%+v", gotReceipt, wantReceipt,
			gotEvents, wantEvents)
	}
	direct, err := ReadReceipt(dir)
	if err != nil {
		t.Fatal(err)
	}
	direct.QuickCandidates = nil
	if !reflect.DeepEqual(gotReceipt, direct) {
		t.Fatalf("summary receipt differs from the full read:\n%+v\n%+v", gotReceipt, direct)
	}
	if len(gotEvents) != 2 || gotEvents[0].Kind != "recorded_pass" ||
		gotEvents[0].Seconds != 1.5 || gotEvents[1].Kind != "replay_worker" ||
		second.ResultCount != 1 || second.FullResult {
		t.Fatalf("summary content: %+v %+v", second, gotEvents)
	}
}

func TestSummaryTouchedCoveredFileForcesFullRead(t *testing.T) {
	for _, name := range []string{"receipt.json", "ledger.jsonl", "results.jsonl"} {
		t.Run(name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "one")
			summaryFixture(t, dir, "one", true)
			if _, err := ReadSummary(dir); err != nil {
				t.Fatal(err)
			}
			stored, full := countSummaryReads(t)
			path := filepath.Join(dir, name)
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			// Same bytes, same size, same mtime: only the change time differs.
			info, err := os.Stat(path)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, raw, 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.Chtimes(path, info.ModTime(), info.ModTime()); err != nil {
				t.Fatal(err)
			}
			if s, err := ReadSummary(dir); err != nil || s.Stored || full() != 1 || stored() != 0 {
				t.Fatalf("touched %s: stored=%t counts=%d/%d error=%v", name, s.Stored,
					stored(), full(), err)
			}
			if s, err := ReadSummary(dir); err != nil || !s.Stored {
				t.Fatalf("summary was not renewed: stored=%t error=%v", s.Stored, err)
			}
		})
	}
	t.Run("damaged ledger", func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), "one")
		summaryFixture(t, dir, "one", true)
		if _, err := ReadSummary(dir); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "ledger.jsonl"), []byte("{"), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := ReadSummary(dir); err == nil {
			t.Fatal("a stored summary hid a damaged ledger")
		}
	})
	t.Run("new sidecar", func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), "one")
		summaryFixture(t, dir, "one", true)
		if _, err := ReadSummary(dir); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "full.json"), []byte("{"), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := ReadSummary(dir); err == nil {
			t.Fatal("a stored summary hid an invalid full result")
		}
	})
}

func TestSummaryCorruptOrForeignIsIgnored(t *testing.T) {
	base := t.TempDir()
	dir, other := filepath.Join(base, "one"), filepath.Join(base, "two")
	summaryFixture(t, dir, "one", true)
	summaryFixture(t, other, "two", true)
	for _, path := range []string{dir, other} {
		if _, err := ReadSummary(path); err != nil {
			t.Fatal(err)
		}
	}
	good, err := os.ReadFile(filepath.Join(dir, summaryName))
	if err != nil {
		t.Fatal(err)
	}
	foreign, err := os.ReadFile(filepath.Join(other, summaryName))
	if err != nil {
		t.Fatal(err)
	}
	data, digest, _ := strings.Cut(string(good), "\n")
	var body map[string]any
	if err := json.Unmarshal([]byte(data), &body); err != nil {
		t.Fatal(err)
	}
	body["run"] = "two"
	renamed, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	renamedSum := sha256.Sum256(renamed)
	renamedDigest := "sha256:" + hex.EncodeToString(renamedSum[:]) + "\n"
	for name, content := range map[string][]byte{
		"foreign":         foreign,
		"truncated":       good[:len(good)/2],
		"edited body":     []byte(strings.Replace(data, `"passed"`, `"failed"`, 1) + "\n" + digest),
		"missing digest":  []byte(data + "\n"),
		"not JSON":        []byte("{\n"),
		"other run named": append(renamed, []byte("\n"+renamedDigest)...),
	} {
		t.Run(name, func(t *testing.T) {
			if err := os.WriteFile(filepath.Join(dir, summaryName), content, 0o600); err != nil {
				t.Fatal(err)
			}
			_, full := countSummaryReads(t)
			s, err := ReadSummary(dir)
			if err != nil || s.Stored || full() != 1 || s.Receipt.Run != "one" ||
				s.Receipt.Status != "passed" {
				t.Fatalf("bad summary was used: %+v full=%d error=%v", s.Receipt, full(), err)
			}
		})
	}
	if err := os.Remove(filepath.Join(dir, summaryName)); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(other, summaryName),
		filepath.Join(dir, summaryName)); err != nil {
		t.Fatal(err)
	}
	if s, err := ReadSummary(dir); err != nil || s.Stored || s.Receipt.Run != "one" {
		t.Fatalf("linked summary was used: %+v error=%v", s.Receipt, err)
	}
}

func TestSummaryIsNotStoredForUnsealedOrNonterminalRuns(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "one")
	summaryFixture(t, dir, "one", false)
	for i := 0; i < 2; i++ {
		s, err := ReadSummary(dir)
		if err != nil || s.Stored {
			t.Fatalf("unsealed read %d: stored=%t error=%v", i, s.Stored, err)
		}
		receipt, events := summaryView(t, s)
		if len(receipt.Results) != 1 || len(events) != 2 {
			t.Fatalf("unsealed view: %+v %+v", receipt, events)
		}
	}
	if _, err := os.Lstat(filepath.Join(dir, summaryName)); !os.IsNotExist(err) {
		t.Fatalf("unsealed run got a summary: %v", err)
	}
	running := filepath.Join(t.TempDir(), "two")
	receipt := summaryFixture(t, running, "two", true)
	receipt.Status = "running"
	if err := WriteReceipt(running, receipt); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadSummary(running); err == nil {
		t.Fatal("running receipt was accepted")
	}
	if _, err := os.Lstat(filepath.Join(running, summaryName)); !os.IsNotExist(err) {
		t.Fatalf("running run got a summary: %v", err)
	}
}

func TestSummaryKeepsLargeEventListsInTheLedger(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "one")
	summaryFixture(t, dir, "one", true)
	raw, err := os.ReadFile(filepath.Join(dir, "ledger.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.SplitAfter(strings.TrimSuffix(string(raw), "\n"), "\n")
	end := lines[len(lines)-1] + "\n"
	extra := `{"time":"2026-01-01T00:00:00Z","kind":"replay_estimate","test":"./p/TestOne",` +
		`"status":"passed","seconds":2,"detail":"baseline-validation-v1"}` + "\n"
	content := strings.Join(lines[:len(lines)-1], "") +
		strings.Repeat(extra, summaryInlineEvents) + end
	if err := os.WriteFile(filepath.Join(dir, "ledger.jsonl"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	first, err := ReadSummary(dir)
	if err != nil {
		t.Fatal(err)
	}
	second, err := ReadSummary(dir)
	if err != nil || !second.Stored || second.haveEvents {
		t.Fatalf("large run: stored=%t inline=%t error=%v", second.Stored, second.haveEvents, err)
	}
	_, want := summaryView(t, first)
	_, got := summaryView(t, second)
	if len(got) != summaryInlineEvents+2 || !reflect.DeepEqual(got, want) {
		t.Fatalf("ledger events: got %d, want %d", len(got), len(want))
	}
	if err := os.WriteFile(filepath.Join(dir, "ledger.jsonl"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := second.Events(); err == nil {
		t.Fatal("a rewritten ledger was read through an old summary")
	}
	if _, err := second.Results(); err != nil {
		t.Fatal(err)
	}
	receipt, err := ReadReceipt(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := WriteReceipt(dir, receipt); err != nil {
		t.Fatal(err)
	}
	if _, err := second.Results(); err == nil {
		t.Fatal("a rewritten receipt was read through an old summary")
	}
}

func TestSummaryRechecksProofAuditState(t *testing.T) {
	base := t.TempDir()
	dir := filepath.Join(base, "runs", "one")
	receipt := summaryFixture(t, dir, "one", true)
	receipt.Results = []Result{{ID: "./p/TestOne", Status: "skipped", Proof: "N1 exact repeat"}}
	receipt.EnforcedRules = []string{"N1 exact repeat"}
	if err := WriteReceipt(dir, receipt); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "results.jsonl"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	audit := filepath.Join(base, "full-audit")
	if err := os.MkdirAll(audit, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(audit, "audit.lock"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	state := func(content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(audit, "audit-state.json"), []byte(content),
			0o600); err != nil {
			t.Fatal(err)
		}
	}
	state(`{"schema":"tetra.verify.audit-state.v1","disabled":{},` +
		`"uses":{"one":["N1 exact repeat"]},"affected_receipts":{}}`)
	if s, err := ReadSummary(dir); err != nil || s.Stored {
		t.Fatalf("first proof read: stored=%t error=%v", s.Stored, err)
	}
	if s, err := ReadSummary(dir); err != nil || !s.Stored {
		t.Fatalf("second proof read: stored=%t error=%v", s.Stored, err)
	}
	state(`{"schema":"tetra.verify.audit-state.v1","disabled":{"N1 exact repeat":true},` +
		`"uses":{"one":["N1 exact repeat"]},"affected_receipts":{"one":["N1 exact repeat"]},` +
		`"regressions":[{"rule":"N1 exact repeat","run_id":"two","anchor_id":"a","test_id":"t",` +
		`"detail":"d","time":"2026-01-01T00:00:00Z"}]}`)
	if _, err := ReadSummary(dir); err == nil {
		t.Fatal("a stored summary accepted a receipt whose proof rule was disabled")
	}
	if _, err := ReadReceipt(dir); err == nil {
		t.Fatal("the full read accepted a receipt whose proof rule was disabled")
	}
}

func TestSummaryKeepsTheRefusalOfAnInvalidSealedRun(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "one")
	summaryFixture(t, dir, "one", true)
	results := filepath.Join(dir, "results.jsonl")
	good, err := os.ReadFile(results)
	if err != nil {
		t.Fatal(err)
	}
	bad := `{"Action":"fail","Package":"tetra_language/p","Test":"TestOne"}` + "\n"
	if err := os.WriteFile(results, []byte(bad), 0o600); err != nil {
		t.Fatal(err)
	}
	_, want := ReadReceipt(dir)
	if want == nil {
		t.Fatal("the full read accepted a passed receipt with a failed result")
	}
	stored, full := countSummaryReads(t)
	if _, err := ReadSummary(dir); err == nil || err.Error() != want.Error() || full() != 1 {
		t.Fatalf("first read: error=%v full=%d", err, full())
	}
	for i := 0; i < 2; i++ {
		s, err := ReadSummary(dir)
		if err == nil || err.Error() != want.Error() || s.Receipt.Run != "" {
			t.Fatalf("stored refusal: summary=%+v error=%v, want %v", s, err, want)
		}
	}
	if stored() != 2 || full() != 1 {
		t.Fatalf("stored=%d full=%d", stored(), full())
	}
	// The refusal covers only these file identities: a repaired run is read in full.
	if err := os.WriteFile(results, good, 0o600); err != nil {
		t.Fatal(err)
	}
	if s, err := ReadSummary(dir); err != nil || s.Stored || s.Receipt.Run != "one" {
		t.Fatalf("repaired run: stored=%t error=%v", s.Stored, err)
	}
	if s, err := ReadSummary(dir); err != nil || !s.Stored {
		t.Fatalf("repaired run summary: stored=%t error=%v", s.Stored, err)
	}
}

func TestSummaryDoesNotKeepOutsideOrUnsealedRefusals(t *testing.T) {
	for name, prepare := range map[string]func(t *testing.T, base, dir string){
		"audit state": func(t *testing.T, base, dir string) {
			receipt := summaryFixture(t, dir, "one", true)
			receipt.Results = []Result{{ID: "./p/TestOne", Status: "skipped",
				Proof: "N1 exact repeat"}}
			receipt.EnforcedRules = []string{"N1 exact repeat"}
			if err := WriteReceipt(dir, receipt); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "results.jsonl"), nil, 0o600); err != nil {
				t.Fatal(err)
			}
		},
		"missing ledger": func(t *testing.T, base, dir string) {
			summaryFixture(t, dir, "one", true)
			if err := os.Remove(filepath.Join(dir, "ledger.jsonl")); err != nil {
				t.Fatal(err)
			}
		},
		"unsealed": func(t *testing.T, base, dir string) {
			summaryFixture(t, dir, "one", false)
			bad := `{"Action":"fail","Package":"tetra_language/p","Test":"TestOne"}` + "\n"
			if err := os.WriteFile(filepath.Join(dir, "results.jsonl"), []byte(bad),
				0o600); err != nil {
				t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			base := t.TempDir()
			dir := filepath.Join(base, "runs", "one")
			prepare(t, base, dir)
			stored, full := countSummaryReads(t)
			for i := 0; i < 2; i++ {
				if _, err := ReadSummary(dir); err == nil {
					t.Fatal("an invalid run was accepted")
				}
			}
			if _, err := os.Lstat(filepath.Join(dir, summaryName)); !os.IsNotExist(err) {
				t.Fatalf("a refusal was stored: %v", err)
			}
			if stored() != 0 || full() != 2 {
				t.Fatalf("stored=%d full=%d", stored(), full())
			}
		})
	}
}
