package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestManifestMatchesCanonicalV14PatchSet(t *testing.T) {
	root := filepath.Clean(filepath.Join("..", "..", ".."))
	rootFile, err := os.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer rootFile.Close()
	out, err := os.CreateTemp(t.TempDir(), "patch-set-*.json")
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	receipt, err := os.CreateTemp(t.TempDir(), "receipt-*.json")
	if err != nil {
		t.Fatal(err)
	}
	defer receipt.Close()

	if err := runHelper(rootFile, out, receipt); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(out.Name())
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile(filepath.Join(root, "docs", "release", "v1_0", "native-bootstrap-patch-set.v1.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("manifest differs from canonical V14 patch set: got %d bytes want %d", len(got), len(want))
	}
}

func TestManifestAcceptsReversedPatchCopy(t *testing.T) {
	root := t.TempDir()
	patchRoot := filepath.Join(root, patchRelativeRoot)
	if err := os.MkdirAll(patchRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	sourceRoot := filepath.Clean(filepath.Join("..", "..", ".."))
	for i := len(patchNames) - 1; i >= 0; i-- {
		name := patchNames[i]
		raw, err := os.ReadFile(filepath.Join(sourceRoot, patchRelativeRoot, name))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(patchRoot, name), raw, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	rootFile, err := os.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer rootFile.Close()
	rows, err := readPatchRows(int(rootFile.Fd()))
	if err != nil {
		t.Fatalf("read reversed patch copy: %v", err)
	}
	sourceFile, err := os.Open(sourceRoot)
	if err != nil {
		t.Fatal(err)
	}
	defer sourceFile.Close()
	want, err := readPatchRows(int(sourceFile.Fd()))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(canonical(rows), canonical(want)) {
		t.Fatal("reversed patch copy changed the manifest rows")
	}
}

func TestManifestRejectsExtraPatchWithoutPublishing(t *testing.T) {
	root := t.TempDir()
	patchRoot := filepath.Join(root, "tools", "native-bootstrap", "patches", "rust")
	if err := os.MkdirAll(patchRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	sourceRoot := filepath.Clean(filepath.Join("..", "..", ".."))
	for _, name := range patchNames {
		raw, err := os.ReadFile(filepath.Join(sourceRoot, patchRelativeRoot, name))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(patchRoot, name), raw, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(patchRoot, "unexpected.patch"), []byte("not admitted\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	rootFile, err := os.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer rootFile.Close()
	out, _ := os.CreateTemp(t.TempDir(), "patch-set-*.json")
	defer out.Close()
	receipt, _ := os.CreateTemp(t.TempDir(), "receipt-*.json")
	defer receipt.Close()

	if err := runHelper(rootFile, out, receipt); err == nil {
		t.Fatal("extra patch accepted")
	}
	if info, _ := out.Stat(); info.Size() != 0 {
		t.Fatalf("accepting output published on failure: %d bytes", info.Size())
	}
	if info, _ := receipt.Stat(); info.Size() == 0 {
		t.Fatal("failure receipt not written")
	}
}

func exactArgs() []string {
	return []string{
		"--repository-root-fd=3",
		"--decision-id=" + decisionID,
		"--patch-root=" + patchRelativeRoot,
		"--output-fd=4",
		"--receipt-fd=5",
		"--expected-count=3",
	}
}

func runHelper(root, out, receipt *os.File) error {
	command := exec.Command(os.Args[0], "-test.run=TestManifestHelperProcess", "--")
	command.Env = append(os.Environ(), "GO_WANT_MANIFEST_HELPER=1")
	command.ExtraFiles = []*os.File{root, out, receipt}
	return command.Run()
}

func TestManifestHelperProcess(t *testing.T) {
	if os.Getenv("GO_WANT_MANIFEST_HELPER") != "1" {
		return
	}
	if err := run(exactArgs()); err != nil {
		os.Exit(1)
	}
	os.Exit(0)
}
