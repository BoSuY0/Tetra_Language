package entryledger_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	compiler "tetra_language/compiler"
	"tetra_language/compiler/internal/entryledger"
)

func TestIncrementalRecordingPreservesNormalBuild(t *testing.T) {
	dir := t.TempDir()
	input, output := filepath.Join(dir, "main.tetra"), filepath.Join(dir, "program")
	ledger := filepath.Join(dir, "entries.jsonl")
	if err := os.WriteFile(input, []byte("func main() -> Int:\n    return 17\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	options := compiler.BuildOptions{Jobs: 1, MemoryRuntimePolicy: compiler.MemoryRuntimeLegacy}
	t.Setenv("TETRA_TEST_ENTRY_LEDGER", "")
	if _, err := compiler.NewIncrementalBuildSession().BuildFileWithStatsOpt(
		input, output, "linux-x64", options); err != nil {
		t.Fatal(err)
	}
	baseline, err := compiler.NewIncrementalBuildSession().BuildFileWithStatsOpt(
		input, output, "linux-x64", options)
	if err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("TETRA_TEST_ENTRY_LEDGER", ledger)
	session := compiler.NewIncrementalBuildSession()
	observed, err := session.BuildFileWithStatsOpt(input, output, "linux-x64", options)
	if err != nil {
		t.Fatal(err)
	}
	after, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	baselineJSON, err := json.Marshal(baseline)
	if err != nil {
		t.Fatal(err)
	}
	observedJSON, err := json.Marshal(observed)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Fatal("recording changed executable bytes")
	}
	if !bytes.Equal(baselineJSON, observedJSON) {
		var left, right map[string]any
		_ = json.Unmarshal(baselineJSON, &left)
		_ = json.Unmarshal(observedJSON, &right)
		for key := range left {
			if !reflect.DeepEqual(left[key], right[key]) {
				t.Logf("stats field %s: baseline=%v recorded=%v", key, left[key], right[key])
			}
		}
		t.Fatal("recording changed serialized build stats")
	}
	if _, err := session.BuildFileWithStatsOpt(input, output, "linux-x64", options); err != nil {
		t.Fatal(err)
	}
	entries := readLedgerEntries(t, ledger)
	if len(entries) != 3 {
		t.Fatalf("got %d entries, want constructor and two builds", len(entries))
	}
	if entries[0].Entry != "NewIncrementalBuildSession" || entries[0].Build == nil ||
		entries[0].OutputDigests["incremental_session"] == "" {
		t.Fatalf("constructor snapshot = %+v", entries[0])
	}
	if entries[1].Entry != "IncrementalBuildSession.BuildFileWithStatsOpt" ||
		entries[1].Build == nil || entries[1].OutputDigests["executable"] != entryledger.Digest(after) ||
		strings.Contains(entries[1].Reason, "incremental session") {
		t.Fatalf("first build snapshot = %+v", entries[1])
	}
	if entries[2].Entry != entries[1].Entry ||
		!strings.Contains(entries[2].Reason, "incremental session is untracked or previously used") {
		t.Fatalf("reused session was not refused: %+v", entries[2])
	}
}
