package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"tetra_language/compiler/internal/entryledger"
)

func TestIncrementalWorkerDispatch(t *testing.T) {
	if os.Getenv("TETRA_INCREMENTAL_REPLAY_CHILD") == "1" {
		root, err := filepath.Abs("../../..")
		if err != nil {
			t.Fatal(err)
		}
		entry := entryledger.Entry{Entry: "NewIncrementalBuildSession",
			Build: &entryledger.BuildInput{ImageRoot: root}}
		raw, err := json.Marshal(entry)
		if err != nil {
			t.Fatal(err)
		}
		if err := runWorkerInput(append([]byte(workerControlHeader), raw...)); err != nil {
			t.Fatal(err)
		}
		return
	}
	ledger := filepath.Join(t.TempDir(), "entries.jsonl")
	cmd := exec.Command(os.Args[0], "-test.run=^TestIncrementalWorkerDispatch$")
	cmd.Env = append(os.Environ(), "TETRA_INCREMENTAL_REPLAY_CHILD=1",
		"TETRA_TEST_ENTRY_LEDGER="+ledger, "TETRA_TEST_ENTRY_TEST=./test/TestIncrementalWorkerDispatch")
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("worker dispatch: %v: %s", err, output)
	}
	rows, err := readLedger(ledger)
	if err != nil || len(rows) != 1 || rows[0].Entry != "NewIncrementalBuildSession" ||
		rows[0].Build == nil || rows[0].OutputDigests["incremental_session"] == "" {
		t.Fatalf("constructor records = %+v, %v", rows, err)
	}
}

func TestIncrementalWorkerMatchingEntry(t *testing.T) {
	const constructor = "NewIncrementalBuildSession"
	const build = "IncrementalBuildSession.BuildFileWithStatsOpt"
	makeEntry := func(name string) entryledger.Entry {
		return entryledger.Entry{Entry: name, Build: &entryledger.BuildInput{}}
	}
	for _, tc := range []struct {
		name string
		rows []entryledger.Entry
		want bool
	}{
		{"constructor and build", []entryledger.Entry{makeEntry(constructor), makeEntry(build)}, true},
		{"build only", []entryledger.Entry{makeEntry(build)}, false},
		{"two constructors", []entryledger.Entry{
			makeEntry(constructor), makeEntry(constructor), makeEntry(build)}, false},
		{"missing", []entryledger.Entry{makeEntry(constructor)}, false},
		{"duplicate", []entryledger.Entry{makeEntry(build), makeEntry(build)}, false},
		{"unexpected entry", []entryledger.Entry{makeEntry("Parse"), makeEntry(build)}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := matchingReplayEntry(tc.rows, build)
			if (err == nil) != tc.want || tc.want && (got == nil || got.Entry != build) {
				t.Fatalf("matching record = %+v, error = %v", got, err)
			}
		})
	}
}
