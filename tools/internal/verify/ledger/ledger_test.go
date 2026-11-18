package ledger

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestReceiptRequiresTerminalRecord(t *testing.T) {
	dir := t.TempDir()
	if _, err := ReadReceipt(dir); err == nil {
		t.Fatal("missing receipt accepted")
	}
	log, err := Open(filepath.Join(dir, "ledger.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if err = log.Append(Event{Kind: "end", Status: "incomplete"}); err != nil {
		t.Fatal(err)
	}
	if err = log.Close(); err != nil {
		t.Fatal(err)
	}
	r := Receipt{Schema: "tetra.verify.receipt.v1", Run: "one", Status: "incomplete"}
	if err := WriteReceipt(dir, r); err != nil {
		t.Fatal(err)
	}
	got, err := ReadReceipt(dir)
	if err != nil || got.Run != r.Run || got.Status != r.Status {
		t.Fatalf("%+v, %v", got, err)
	}
	ledgerFile, err := os.OpenFile(filepath.Join(dir, "ledger.jsonl"), os.O_WRONLY|os.O_APPEND, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = ledgerFile.WriteString("{"); err != nil {
		t.Fatal(err)
	}
	if err = ledgerFile.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err = ReadReceipt(dir); err == nil {
		t.Fatal("partial ledger accepted")
	}
	if err = os.WriteFile(filepath.Join(dir, "receipt.json"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err = ReadReceipt(dir); err == nil {
		t.Fatal("partial receipt accepted")
	}
}

func TestCostsUsesLargestUnknownClass(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.jsonl")
	event := Event{Kind: "test_end", Test: "p/TestSlow", Seconds: 60}
	if err := RecordHistory(path, event); err != nil {
		t.Fatal(err)
	}
	costs, unknown, err := Costs(path, "")
	if err != nil || costs["p/TestSlow"] != time.Minute || unknown != time.Minute {
		t.Fatalf("costs=%v unknown=%s err=%v", costs, unknown, err)
	}
}

func TestReceiptBindsQuickCandidateSidecar(t *testing.T) {
	dir := t.TempDir()
	log, err := Open(filepath.Join(dir, "ledger.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if err := log.Append(Event{Kind: "end", Status: "incomplete"}); err != nil {
		t.Fatal(err)
	}
	if err := log.Close(); err != nil {
		t.Fatal(err)
	}
	candidates := []string{"tracked.txt", "changed.go"}
	r := Receipt{Schema: "tetra.verify.receipt.v1", Run: "one", Status: "incomplete",
		QuickCandidates: &candidates}
	if err := WriteReceipt(dir, r); err != nil {
		t.Fatal(err)
	}
	got, err := ReadReceipt(dir)
	if err != nil || got.QuickCandidates == nil || len(*got.QuickCandidates) != 2 ||
		got.QuickCandidatesDigest == "" {
		t.Fatalf("receipt=%+v error=%v", got, err)
	}
	path := filepath.Join(dir, "quick-candidates.json")
	if err := os.WriteFile(path, []byte(`[]`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadReceipt(dir); err == nil {
		t.Fatal("changed quick-candidate list was accepted")
	}
}

func TestReceiptRejectsMissingTerminalResult(t *testing.T) {
	dir := t.TempDir()
	log, err := Open(filepath.Join(dir, "ledger.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if err = log.Append(Event{Kind: "end", Status: "passed"}); err != nil {
		t.Fatal(err)
	}
	if err = log.Close(); err != nil {
		t.Fatal(err)
	}
	receipt := Receipt{Schema: "tetra.verify.receipt.v1", Run: "one", Status: "passed",
		Results: []Result{{ID: "./p/TestOne", Status: "passed"}}}
	if err = WriteReceipt(dir, receipt); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "results.jsonl")
	if err = os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err = ReadReceipt(dir); err == nil {
		t.Fatal("missing test event was accepted")
	}
	line := `{"Action":"pass","Package":"tetra_language/p","Test":"TestOne"}` + "\n"
	if err = os.WriteFile(path, []byte(line), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err = ReadReceipt(dir); err != nil {
		t.Fatal(err)
	}
}

func TestReceiptAllProvenRequiresNamedEnforcedRules(t *testing.T) {
	for _, tc := range []struct {
		name    string
		results []Result
		rules   []string
		valid   bool
	}{
		{"all proven", []Result{{ID: "./p/TestOne", Status: "skipped", Proof: "N1 exact repeat"}},
			[]string{"N1 exact repeat"}, true},
		{"empty", nil, []string{"N1 exact repeat"}, false},
		{"missing proof", []Result{{ID: "./p/TestOne", Status: "skipped"}},
			[]string{"N1 exact repeat"}, false},
		{"missing enforced rule", []Result{{ID: "./p/TestOne", Status: "skipped",
			Proof: "N1 exact repeat"}}, nil, false},
		{"unknown proof", []Result{{ID: "./p/TestOne", Status: "skipped", Proof: "invented"}},
			[]string{"invented"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			log, err := Open(filepath.Join(dir, "ledger.jsonl"))
			if err != nil {
				t.Fatal(err)
			}
			if err := log.Append(Event{Kind: "end", Status: "passed"}); err != nil {
				t.Fatal(err)
			}
			if err := log.Close(); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "results.jsonl"), nil, 0o600); err != nil {
				t.Fatal(err)
			}
			receipt := Receipt{Schema: "tetra.verify.receipt.v1", Run: "one", Status: "passed",
				Results: tc.results, EnforcedRules: tc.rules}
			if err := WriteReceipt(dir, receipt); err != nil {
				t.Fatal(err)
			}
			_, err = ReadReceipt(dir)
			if (err == nil) != tc.valid {
				t.Fatalf("valid=%t, error=%v", tc.valid, err)
			}
		})
	}
}
