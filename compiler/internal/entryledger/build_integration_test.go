package entryledger_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	compiler "tetra_language/compiler"
	"tetra_language/compiler/internal/entryledger"
)

func TestRecordingDoesNotChangeExecutable(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native Linux x64 build")
	}
	dir := t.TempDir()
	input := filepath.Join(dir, "main.tetra")
	output := filepath.Join(dir, "program")
	ledger := filepath.Join(dir, "entries.jsonl")
	if err := os.WriteFile(input, []byte("func main() -> Int:\n    return 17\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	opt := compiler.BuildOptions{Jobs: 1, MemoryRuntimePolicy: compiler.MemoryRuntimeLegacy}
	t.Setenv("TETRA_TEST_ENTRY_LEDGER", "")
	if _, err := compiler.BuildFileWithStatsOpt(input, output, "linux-x64", opt); err != nil {
		t.Fatal(err)
	}
	baselineStats, err := compiler.BuildFileWithStatsOpt(input, output, "linux-x64", opt)
	if err != nil {
		t.Fatal(err)
	}
	baselineJSON, err := json.Marshal(baselineStats)
	if err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("TETRA_TEST_ENTRY_LEDGER", ledger)
	stats, err := compiler.BuildFileWithStatsOpt(input, output, "linux-x64", opt)
	if err != nil {
		t.Fatal(err)
	}
	after, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Fatal("recording changed executable bytes")
	}
	raw, err := os.ReadFile(ledger)
	if err != nil {
		t.Fatal(err)
	}
	var observed entryledger.Entry
	for _, line := range bytes.Split(bytes.TrimSpace(raw), []byte("\n")) {
		var entry entryledger.Entry
		if err := json.Unmarshal(line, &entry); err != nil {
			t.Fatal(err)
		}
		if entry.Entry == "BuildFileWithStatsOpt" {
			observed = entry
		}
	}
	serialized, err := json.Marshal(stats)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(baselineJSON, serialized) {
		t.Fatal("recording changed serialized build stats")
	}
	if observed.OutputDigests["executable"] != entryledger.Digest(after) ||
		observed.OutputDigests["build_stats"] != entryledger.Digest(serialized) ||
		len(observed.IR) == 0 || !observed.Unrecordable || strings.TrimSpace(observed.Reason) == "" {
		t.Fatalf("invalid build observation: %+v", observed)
	}
}
