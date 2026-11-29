package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/compiler/internal/entryledger"
)

func TestReplayWorkerJSONIngress(t *testing.T) {
	for _, test := range []struct {
		name string
		raw  string
		ok   bool
	}{
		{"unknown field", `{"entry":"BuildFileWithStatsOpt","future":true}`, true},
		{"malformed", `{"entry":`, false},
		{"duplicate key", `{"entry":"a","entry":"b"}`, false},
		{"trailing value", `{} {}`, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			entry, err := decodeWorkerEntry([]byte(test.raw))
			if (err == nil) != test.ok || (test.ok && entry.Entry != "BuildFileWithStatsOpt") {
				t.Fatalf("entry = %+v, error = %v", entry, err)
			}
		})
	}
}

func TestReplayLedgerJSONIngress(t *testing.T) {
	for _, test := range []struct {
		name string
		raw  string
		ok   bool
	}{
		{"unknown field", `{"entry":"BuildFileWithStatsOpt","future":true}`, true},
		{"malformed", `{"entry":`, false},
		{"duplicate key", `{"entry":"a","entry":"b"}`, false},
		{"trailing value", `{} {}`, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "ledger.jsonl")
			if err := os.WriteFile(path, []byte(test.raw+"\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			entries, err := readLedger(path)
			if (err == nil) != test.ok || (test.ok &&
				(len(entries) != 1 || entries[0].Entry != "BuildFileWithStatsOpt")) {
				t.Fatalf("entries = %+v, error = %v", entries, err)
			}
		})
	}
}

func TestReplayImageManifestJSONIngress(t *testing.T) {
	for _, test := range []struct {
		name string
		raw  string
		ok   bool
	}{
		{"unknown field", `{"schema":"tetra.verify.slot-manifest.v1","future":true}`, true},
		{"malformed", `{"schema":`, false},
		{"duplicate key", `{"schema":"x","schema":"tetra.verify.slot-manifest.v1"}`, false},
		{"trailing value", `{"schema":"tetra.verify.slot-manifest.v1"} {}`, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			dir := filepath.Join(root, "scripts", "ci")
			if err := os.MkdirAll(dir, 0o700); err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(dir, "verify-slot-manifest.json")
			if err := os.WriteFile(path, []byte(test.raw), 0o600); err != nil {
				t.Fatal(err)
			}
			_, err := fullImageIdentity(root)
			if (err == nil) != test.ok {
				t.Fatalf("image identity error = %v", err)
			}
		})
	}
}

func TestReplayValidationRecordJSONIngress(t *testing.T) {
	entry, record := verdictFixture(t)
	raw, err := json.Marshal(record)
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name string
		raw  string
		ok   bool
	}{
		{"valid with whitespace", " \n" + string(raw) + " \n", true},
		{"unknown field", strings.Replace(string(raw), "{", `{"future":true,`, 1), false},
		{"duplicate key", strings.Replace(string(raw), "{", `{"schema":"x",`, 1), false},
		{"trailing value", string(raw) + " {}", false},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := readValidationRecord(
				[]byte(test.raw), []entryledger.Entry{entry}, "ledger", "image", "validator",
			)
			if (err == nil) != test.ok {
				t.Fatalf("validation record error = %v", err)
			}
		})
	}
}

func TestValidatedReplayRejectsMissingReplayEntry(t *testing.T) {
	entry, record := verdictFixture(t)
	entry.Entry = ""
	raw, err := json.Marshal(entry)
	if err != nil {
		t.Fatal(err)
	}
	record.Entries[0].EntryDigest = entryledger.Digest(raw)
	raw, err = json.Marshal(record)
	if err != nil {
		t.Fatal(err)
	}
	_, err = readValidationRecord(raw, []entryledger.Entry{entry}, "ledger", "image", "validator")
	if err == nil || !strings.Contains(err.Error(), "not replayable") {
		t.Fatalf("missing replay entry error = %v", err)
	}
}
