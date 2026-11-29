package entryledger

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"tetra_language/compiler/internal/buildapi"
	"tetra_language/compiler/internal/entryledger/capture"
)

func TestLedgerDisabled(t *testing.T) {
	t.Setenv("TETRA_TEST_ENTRY_LEDGER", "")
	if BeginBuild("missing", "output", "linux-x64", buildapi.BuildOptions{}, false) != nil {
		t.Fatal("disabled recording created a build")
	}
	Unrecordable("Parse", "test")
}

func TestLedgerBuildIncludesFullOutputs(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "entries.jsonl")
	input := filepath.Join(dir, "main.tetra")
	output := filepath.Join(dir, "program")
	t.Setenv("TETRA_TEST_ENTRY_LEDGER", path)
	t.Setenv("TETRA_TEST_ENTRY_TEST", "TestExample/subtest")
	if err := os.WriteFile(input, []byte("source"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(output, []byte("executable"), 0o600); err != nil {
		t.Fatal(err)
	}
	build := BeginBuild(input, output, "linux-x64", buildapi.BuildOptions{}, false)
	CaptureIR(output, map[string]int{"function": 1}, map[string]string{"main": "digest"})
	message := strings.Repeat("diagnostic", 20)
	build.Finish(&buildapi.BuildStats{CompiledModules: []string{"main"}}, errors.New(message))
	entries := readEntries(t, path)
	if len(entries) != 1 {
		t.Fatalf("entries = %d, want 1", len(entries))
	}
	entry := entries[0]
	if entry.Test != "TestExample/subtest" || !entry.Unrecordable || entry.Reason == "" ||
		entry.Error != message || entry.InputDigest == "" || entry.EnvDigest == "" ||
		entry.RuntimeDigest == "" ||
		string(entry.Build.Source) != "source" ||
		entry.OutputDigests["executable"] != Digest([]byte("executable")) ||
		entry.OutputDigests["error"] != Digest([]byte(message)) ||
		entry.OutputDigests["build_stats"] != Digest(entry.Stats) ||
		entry.IRDigests["main"] != "digest" || string(entry.IR) != `{"function":1}` {
		t.Fatalf("incomplete build entry: %+v", entry)
	}
}

func TestLedgerConcurrentAppend(t *testing.T) {
	path := filepath.Join(t.TempDir(), "entries.jsonl")
	t.Setenv("TETRA_TEST_ENTRY_LEDGER", path)
	const count = 40
	var pending sync.WaitGroup
	for range count {
		pending.Add(1)
		go func() {
			defer pending.Done()
			Unrecordable("Parse", "AST is not replayable")
		}()
	}
	pending.Wait()
	entries := readEntries(t, path)
	if len(entries) != count {
		t.Fatalf("entries = %d, want %d", len(entries), count)
	}
	for _, entry := range entries {
		if entry.Schema != Schema || !entry.Unrecordable || entry.Reason == "" {
			t.Fatalf("invalid entry: %+v", entry)
		}
	}
}

func TestLedgerProcessArguments(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ledger")
	t.Setenv("TETRA_TEST_ENTRY_LEDGER", path)
	previous := os.Args
	t.Cleanup(func() { os.Args = previous })
	os.Args = []string{"original.test", "-test.run=TestBuild"}
	build := BeginBuild("input", "output", "linux-x64", buildapi.BuildOptions{}, false)
	os.Args[0] = "changed.test"
	build.Finish(nil, nil)
	entries := readEntries(t, path)
	if len(entries) != 1 || !slices.Equal(entries[0].Build.ProcessArgs,
		[]string{"original.test", "-test.run=TestBuild"}) ||
		!strings.Contains(entries[0].Reason, "process arguments changed during build") {
		t.Fatalf("process arguments were not captured and checked: %+v", entries)
	}
}

func TestLedgerClassifiesImageRead(t *testing.T) {
	dir := t.TempDir()
	ledger := filepath.Join(dir, "ledger")
	t.Setenv("TETRA_TEST_ENTRY_LEDGER", ledger)
	input, err := filepath.Abs("testdata/cacheprobe/main.go")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(input)
	if err != nil {
		t.Fatal(err)
	}
	build := BeginBuild(input, filepath.Join(dir, "out"), "invalid", buildapi.BuildOptions{}, false)
	capture.Read(input, raw, nil)
	build.Finish(nil, nil)
	entries := readEntries(t, ledger)
	if len(entries) != 1 {
		t.Fatalf("image capture count = %d", len(entries))
	}
	var file InputFile
	for _, candidate := range entries[0].Build.Files {
		if candidate.Class == "image" {
			file = candidate
		}
	}
	imagePath := "compiler/internal/entryledger/testdata/cacheprobe/main.go"
	if file.Class != "image" || file.Path != imagePath ||
		file.Digest != Digest(raw) || len(file.Bytes) != 0 ||
		string(entries[0].Build.Source) != string(raw) {
		t.Fatalf("image file = %+v", file)
	}
}

func TestLedgerCompilerIdentity(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ledger")
	t.Setenv("TETRA_TEST_ENTRY_LEDGER", path)
	build := BeginBuild("input", "output", "linux-x64", buildapi.BuildOptions{}, false)
	build.Finish(nil, nil)
	entries := readEntries(t, path)
	if len(entries) != 1 {
		t.Fatalf("entries = %d, want 1", len(entries))
	}
	digest, err := CompilerDigest()
	if err != nil {
		t.Fatal(err)
	}
	if strings.HasPrefix(digest, "process-") {
		if !strings.Contains(entries[0].Reason, "compiler executable identity unavailable") {
			t.Fatal("missing compiler identity must have a named reason")
		}
		return
	}
	for _, file := range entries[0].Build.Files {
		if file.Class == "compiler" && file.Path == "/proc/self/exe" && file.Digest == digest {
			return
		}
	}
	t.Fatal("compiler identity was not recorded")
}

func readEntries(t *testing.T, path string) []Entry {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var entries []Entry
	for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		var entry Entry
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			t.Fatal(err)
		}
		entries = append(entries, entry)
	}
	return entries
}
