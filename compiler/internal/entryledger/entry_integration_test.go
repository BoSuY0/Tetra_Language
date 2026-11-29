package entryledger_test

import (
	"bufio"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	compiler "tetra_language/compiler"
	"tetra_language/compiler/internal/entryledger"
)

func TestCompilerEntryHooks(t *testing.T) {
	dir := t.TempDir()
	ledger := filepath.Join(dir, "entries.jsonl")
	t.Setenv("TETRA_TEST_ENTRY_LEDGER", ledger)
	src := []byte("func main() -> Int:\n    return 17\n")
	program, err := compiler.Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	checked, err := compiler.Check(program)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = compiler.Lower(checked)
	_, _ = compiler.LowerModule(checked, "main")
	_, _ = compiler.BuildPLIR(checked)
	input := filepath.Join(dir, "main.tetra")
	if err := os.WriteFile(input, src, 0o600); err != nil {
		t.Fatal(err)
	}
	world, err := compiler.LoadWorld(input)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = compiler.CheckWorld(world)
	_, _ = compiler.CheckWorldOpt(world, compiler.CheckOptions{})
	_, _ = compiler.ReadObject(filepath.Join(dir, "missing.tobj"))
	session := compiler.NewIncrementalBuildSession()
	_, _ = session.BuildFileWithStatsOpt(
		input, filepath.Join(dir, "out"), "invalid", compiler.BuildOptions{},
	)
	seen := map[string]bool{}
	for _, entry := range readLedgerEntries(t, ledger) {
		if !entry.Unrecordable || entry.Reason == "" || entry.EnvDigest == "" {
			t.Fatalf("entry can be misused as a proof: %+v", entry)
		}
		seen[entry.Entry] = true
	}
	for _, name := range []string{
		"Parse", "Check", "Lower", "LowerModule", "BuildPLIR", "LoadWorld", "CheckWorld",
		"CheckWorldOpt", "ReadObject", "NewIncrementalBuildSession",
		"IncrementalBuildSession.BuildFileWithStatsOpt",
	} {
		if !seen[name] {
			t.Errorf("missing entry %q", name)
		}
	}
}

func TestChildCompilerAppendsToLedger(t *testing.T) {
	if os.Getenv("TETRA_LEDGER_TEST_CHILD") == "1" {
		_, _ = compiler.Parse([]byte("func main() -> Int:\n    return 1\n"))
		return
	}
	ledger := filepath.Join(t.TempDir(), "entries.jsonl")
	t.Setenv("TETRA_TEST_ENTRY_LEDGER", ledger)
	t.Setenv("TETRA_TEST_ENTRY_TEST", "TestChildCompilerAppendsToLedger")
	cmd := exec.Command(os.Args[0], "-test.run=^TestChildCompilerAppendsToLedger$")
	cmd.Env = append(os.Environ(), "TETRA_LEDGER_TEST_CHILD=1")
	if raw, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("child: %v\n%s", err, raw)
	}
	entries := readLedgerEntries(t, ledger)
	if len(entries) != 1 || entries[0].Entry != "Parse" ||
		entries[0].Test != "TestChildCompilerAppendsToLedger" {
		t.Fatalf("child entries = %+v", entries)
	}
}

func TestChildBuildAppendsExecutableDigest(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native Linux x64 build")
	}
	if os.Getenv("TETRA_LEDGER_BUILD_CHILD") == "1" {
		_, err := compiler.BuildFileWithStatsOpt(
			os.Getenv("TETRA_LEDGER_INPUT"), os.Getenv("TETRA_LEDGER_OUTPUT"), "linux-x64",
			compiler.BuildOptions{Jobs: 1, MemoryRuntimePolicy: compiler.MemoryRuntimeLegacy},
		)
		if err != nil {
			t.Fatal(err)
		}
		return
	}
	dir := t.TempDir()
	input, output, ledger := filepath.Join(dir, "main.tetra"), filepath.Join(dir, "program"),
		filepath.Join(dir, "entries.jsonl")
	if err := os.WriteFile(input, []byte("func main() -> Int:\n    return 17\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TETRA_TEST_ENTRY_LEDGER", ledger)
	t.Setenv("TETRA_TEST_ENTRY_TEST", "TestChildBuildAppendsExecutableDigest")
	cmd := exec.Command(os.Args[0], "-test.run=^TestChildBuildAppendsExecutableDigest$")
	cmd.Env = append(os.Environ(), "TETRA_LEDGER_BUILD_CHILD=1", "TETRA_LEDGER_INPUT="+input,
		"TETRA_LEDGER_OUTPUT="+output)
	if raw, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("child build: %v\n%s", err, raw)
	}
	for _, entry := range readLedgerEntries(t, ledger) {
		if entry.Entry == "BuildFileWithStatsOpt" && entry.OutputDigests["executable"] != "" &&
			entry.OutputDigests["build_stats"] != "" && entry.Unrecordable {
			return
		}
	}
	t.Fatal("child build did not append its executable and stats digests")
}

func readLedgerEntries(t *testing.T, path string) []entryledger.Entry {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var entries []entryledger.Entry
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 1024), 64*1024*1024)
	for scanner.Scan() {
		var entry entryledger.Entry
		if err := json.Unmarshal(scanner.Bytes(), &entry); err != nil {
			t.Fatal(err)
		}
		entries = append(entries, entry)
	}
	if err := scanner.Err(); err != nil {
		t.Fatal(err)
	}
	return entries
}
