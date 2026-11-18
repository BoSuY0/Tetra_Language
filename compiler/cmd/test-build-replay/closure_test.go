package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	compiler "tetra_language/compiler"
	"tetra_language/compiler/internal/entryledger"
)

func TestReplayMaterializesImageAndCapturedFiles(t *testing.T) {
	dir := t.TempDir()
	oldImage := filepath.Join(dir, "old-image")
	newImage := filepath.Join(dir, "new-image")
	captured := filepath.Join(dir, "external", "main.t4")
	if err := os.MkdirAll(filepath.Join(newImage, "lib"), 0o700); err != nil {
		t.Fatal(err)
	}
	imageFile := filepath.Join(newImage, "lib", "dep.t4")
	if err := os.WriteFile(imageFile, []byte("new"), 0o600); err != nil {
		t.Fatal(err)
	}
	build := &entryledger.BuildInput{ImageRoot: oldImage, InputPath: captured,
		Files: []entryledger.InputFile{
			{Class: "compiler", Path: "/proc/self/exe", Digest: strings.Repeat("a", 64)},
			{Class: "captured", Path: captured, Bytes: []byte("source"),
				Digest: entryledger.Digest([]byte("source"))},
			{Class: "image", Path: "lib/dep.t4", Digest: entryledger.Digest([]byte("old"))},
		}}
	paths := replayPaths{root: filepath.Join(dir, "replay"), imageRoot: newImage, build: build}
	if err := paths.materialize(); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{captured: "source", filepath.Join(oldImage, "lib/dep.t4"): "new"}
	for name, want := range files {
		got, err := os.ReadFile(paths.mapPath(name))
		if err != nil || string(got) != want {
			t.Fatalf("%s = %q, error %v", name, got, err)
		}
	}
	build.Files[1].Bytes = []byte("tampered")
	if err := paths.materialize(); err == nil || !strings.Contains(err.Error(), "digest differs") {
		t.Fatalf("tampered capture: %v", err)
	}
}

func TestReplayRefusesUnsafeOrMissingFiles(t *testing.T) {
	dir := t.TempDir()
	for _, test := range []struct {
		name string
		file entryledger.InputFile
	}{
		{"image traversal", entryledger.InputFile{Class: "image", Path: "../outside"}},
		{"unknown class", entryledger.InputFile{Class: "other", Path: "/input"}},
		{"invalid compiler identity", entryledger.InputFile{Class: "compiler", Path: "/bad"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			build := &entryledger.BuildInput{ImageRoot: "/image", Files: []entryledger.InputFile{test.file}}
			paths := replayPaths{root: filepath.Join(dir, test.name), imageRoot: dir, build: build}
			if err := paths.materialize(); err == nil {
				t.Fatal("unsafe input was accepted")
			}
		})
	}
	build := &entryledger.BuildInput{InputPath: "/missing", Files: []entryledger.InputFile{
		{Class: "captured", Path: "/other", Digest: entryledger.Digest(nil)},
	}}
	paths := replayPaths{root: filepath.Join(dir, "missing"), build: build}
	if err := paths.materialize(); err == nil || !strings.Contains(err.Error(), "not captured") {
		t.Fatalf("missing source: %v", err)
	}
}

func TestReplayFixedRootRequiresFreshDirectory(t *testing.T) {
	work := t.TempDir()
	requested := filepath.Join(work, "current")
	root, err := makeReplayRoot(work, requested)
	if err != nil || root != requested {
		t.Fatalf("create fixed root = %q, %v", root, err)
	}
	if _, err := makeReplayRoot(work, requested); err == nil {
		t.Fatal("existing replay directory was reused")
	}
	outside := filepath.Join(t.TempDir(), "elsewhere")
	if _, err := makeReplayRoot(work, outside); err == nil {
		t.Fatal("replay directory outside work-dir was accepted")
	}
}

func TestReplayDiagnosticNormalization(t *testing.T) {
	build := &entryledger.BuildInput{InputPath: "/tmp/test-one/app/main.t4"}
	baseline := entryledger.Entry{Build: build, Error: "/tmp/test-one/app/main.t4: error",
		OutputDigests: map[string]string{"error": "a", "stats": "same"}}
	paths := replayPaths{root: "/cache/replay", build: build}
	replayed := entryledger.Entry{Error: paths.mapPath(build.InputPath) + ": error",
		OutputDigests: map[string]string{"error": "b", "stats": "same"}}
	if !replayOutputsEqual(baseline, replayed, paths.root) {
		t.Fatal("matching diagnostics differed only by the captured root")
	}
	replayed.Error += " changed"
	if replayOutputsEqual(baseline, replayed, paths.root) {
		t.Fatal("different diagnostic was accepted")
	}
}

func TestReplayWorldClosure(t *testing.T) {
	dir := t.TempDir()
	ledger := filepath.Join(dir, "ledger")
	t.Setenv("TETRA_TEST_ENTRY_LEDGER", ledger)
	files := map[string]string{
		"app/main.t4": "module app.main\nimport engine.math as math\n" +
			"func main() -> Int:\n    return math.add_two(1)\n",
		"engine/math.t4": "module engine.math\n",
		"engine/math.parts/extra.t4": "module engine.math\n" +
			"func add_two(x: Int) -> Int:\n    return x + 2\n",
	}
	for path, source := range files {
		name := filepath.Join(dir, path)
		if err := os.MkdirAll(filepath.Dir(name), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(source), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	input, output := filepath.Join(dir, "app/main.t4"), filepath.Join(dir, "out")
	_, err := compiler.BuildFileWithStatsOpt(
		input, output, "linux-x64", compiler.BuildOptions{Jobs: 1},
	)
	if err != nil {
		t.Fatal(err)
	}
	entries, err := readLedger(ledger)
	if err != nil || len(entries) != 1 {
		t.Fatalf("entries = %d, error = %v", len(entries), err)
	}
	replayRoot := filepath.Join(dir, "replays")
	if err := os.Mkdir(replayRoot, 0o700); err != nil {
		t.Fatal(err)
	}
	got := replay(replayRoot, job{entry: entries[0]})
	if got.err != nil {
		t.Fatalf("replay: %v", got.err)
	}
	wantBytes, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	gotBytes, err := os.ReadFile(got.output)
	if err != nil || entryledger.Digest(wantBytes) != entryledger.Digest(gotBytes) {
		t.Fatalf("executable differs after replay; read error: %v", err)
	}
}
