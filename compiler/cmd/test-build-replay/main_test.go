package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	compiler "tetra_language/compiler"
	"tetra_language/compiler/internal/entryledger"
)

func TestOutputsCompareFullError(t *testing.T) {
	message := strings.Repeat("a", 100)
	base := entryledger.Entry{Error: message + "x", OutputDigests: map[string]string{"stats": "1"}}
	for _, test := range []struct {
		name  string
		other entryledger.Entry
		equal bool
	}{
		{"same", base, true},
		{"long error suffix", entryledger.Entry{
			Error: message + "y", OutputDigests: base.OutputDigests,
		}, false},
		{"stats", entryledger.Entry{
			Error: base.Error, OutputDigests: map[string]string{"stats": "2"},
		}, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := outputsEqual(base, test.other); got != test.equal {
				t.Fatalf("outputsEqual = %v, want %v", got, test.equal)
			}
		})
	}
}

func TestEmptyLedgerIsRefused(t *testing.T) {
	path := filepath.Join(t.TempDir(), "empty.jsonl")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := run(path, ".", 1); err == nil || !strings.Contains(err.Error(), "empty entry ledger") {
		t.Fatalf("empty ledger error = %v", err)
	}
}

func TestReplayRefusesIncompleteSnapshots(t *testing.T) {
	base := entryledger.Entry{Schema: entryledger.Schema, Entry: "BuildFileWithStatsOpt",
		Build: &entryledger.BuildInput{
			InputPath: "main.tetra", Source: []byte("func main() -> Int:\n    return 1\n"),
		}}
	for _, test := range []struct {
		name    string
		mutate  func(*entryledger.Entry)
		refused bool
	}{
		{"simple shadow", func(*entryledger.Entry) {}, false},
		{"unknown schema", func(e *entryledger.Entry) { e.Schema = "unknown" }, true},
		{"unknown entry", func(e *entryledger.Entry) { e.Entry = "unknown" }, true},
		{"incremental build", func(e *entryledger.Entry) {
			e.Entry = "IncrementalBuildSession.BuildFileWithStatsOpt"
		}, false},
		{"constructor without state", func(e *entryledger.Entry) {
			e.Entry = "NewIncrementalBuildSession"
		}, true},
		{"constructor with state", func(e *entryledger.Entry) {
			e.Entry = "NewIncrementalBuildSession"
			e.OutputDigests = map[string]string{"incremental_session": strings.Repeat("a", 64)}
			e.Build.Files = []entryledger.InputFile{{Class: "compiler"}}
		}, false},
		{"missing source", func(e *entryledger.Entry) { e.Build.Source = nil }, true},
		{"explicit selection", func(e *entryledger.Entry) { e.Build.Explicit = true }, true},
		{"external input", func(e *entryledger.Entry) { e.Build.Options.RuntimeObjectPath = "x" }, true},
		{"module", func(e *entryledger.Entry) { e.Build.Source = []byte("module app.main\n") }, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			entry := base
			build := *base.Build
			entry.Build = &build
			test.mutate(&entry)
			if got := replayRefusal(entry) != ""; got != test.refused {
				t.Fatalf("refused = %v, want %v", got, test.refused)
			}
		})
	}
}

func TestWriteIRDiff(t *testing.T) {
	for _, test := range []struct {
		name string
		a, b entryledger.Entry
		want string
	}{
		{"missing", entryledger.Entry{}, entryledger.Entry{}, "IR unavailable"},
		{"same", entryledger.Entry{IR: json.RawMessage(`{"a":1}`)},
			entryledger.Entry{IR: json.RawMessage(`{"a":1}`)}, "unchanged"},
		{"changed", entryledger.Entry{IR: json.RawMessage(`{"a":1}`)},
			entryledger.Entry{IR: json.RawMessage(`{"a":2}`)}, "+++ replay IR"},
	} {
		t.Run(test.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "diff")
			if err := writeIRDiff(path, test.a, test.b); err != nil {
				t.Fatal(err)
			}
			raw, err := os.ReadFile(path)
			if err != nil || !strings.Contains(string(raw), test.want) {
				t.Fatalf("diff = %q, error = %v", raw, err)
			}
		})
	}
}

func TestShadowReplayReportsChangedUnrecordableBuild(t *testing.T) {
	dir := t.TempDir()
	cache, err := filepath.Abs("../../../.cache")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(cache, 0o700); err != nil {
		t.Fatal(err)
	}
	work, err := os.MkdirTemp(cache, "test-build-replay-test-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(work) })
	entry := entryledger.Entry{
		Schema: entryledger.Schema, Test: "TestExample", Entry: "BuildFileWithStatsOpt",
		Unrecordable: true, Reason: "input closure not attested", Error: strings.Repeat("x", 100),
		OutputDigests: map[string]string{"error": "different"},
		Build: &entryledger.BuildInput{InputPath: "main.tetra", Target: "linux-x64",
			Source:  []byte("func main() -> Int:\n    return missing\n"),
			Options: compiler.BuildOptions{Jobs: 1}},
	}
	raw, err := json.Marshal(entry)
	if err != nil {
		t.Fatal(err)
	}
	ledger := filepath.Join(dir, "baseline.jsonl")
	if err := os.WriteFile(ledger, append(raw, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TETRA_TEST_ENTRY_LEDGER", "")
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	old := os.Stdout
	os.Stdout = w
	runErr := run(ledger, work, 2)
	os.Stdout = old
	_ = w.Close()
	var output report
	decodeErr := json.NewDecoder(r).Decode(&output)
	_ = r.Close()
	if runErr != nil || decodeErr != nil || len(output.Tests) != 1 ||
		len(output.Tests[0].Entries) != 1 {
		t.Fatalf("report = %+v, run error = %v, decode error = %v", output, runErr, decodeErr)
	}
	got := output.Tests[0].Entries[0]
	if got.Status != "changed" || !got.Unrecordable || got.IRDiff == "" {
		t.Fatalf("replay result = %+v", got)
	}
	if _, err := os.Stat(got.IRDiff); err != nil {
		t.Fatal(err)
	}
}
