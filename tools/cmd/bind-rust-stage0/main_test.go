package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestBindRustStage0ExactDescriptorProfile(t *testing.T) {
	root := t.TempDir()
	stage0, err := os.ReadFile("testdata/rust-1.97.1-stage0")
	if err != nil {
		t.Fatal(err)
	}
	stage0Path := filepath.Join(root, "src", "stage0")
	if err := os.MkdirAll(filepath.Dir(stage0Path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(stage0Path, stage0, 0o644); err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(stage0)
	manifest := map[string]any{
		"source_tree_id": strings.Repeat("1", 64),
		"stage0_row": map[string]any{"path": "src/stage0", "bytes": 54643,
			"sha256": hex.EncodeToString(digest[:])},
	}
	manifestBytes, _ := json.Marshal(manifest)
	result := runHelper(t, root, manifestBytes, hex.EncodeToString(digest[:]))
	if result.err != nil {
		t.Fatalf("command failed: %v stderr=%s", result.err, result.stderr)
	}
	var binding map[string]any
	if err := json.Unmarshal(result.binding, &binding); err != nil {
		t.Fatal(err)
	}
	if binding["compiler_version"] != "1.96.0" || binding["stage0_bytes"] != float64(54643) {
		t.Fatalf("unexpected binding: %#v", binding)
	}
	if binding["binding_id"] == "" {
		t.Fatal("binding_id is absent")
	}
	if len(result.receipt) != 0 {
		t.Fatalf("success wrote failure receipt: %q", result.receipt)
	}
}

func TestBindRustStage0DigestMismatchFailsWithoutBinding(t *testing.T) {
	root := t.TempDir()
	stage0 := make([]byte, 54643)
	if err := os.MkdirAll(filepath.Join(root, "src"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "src", "stage0"), stage0, 0o644); err != nil {
		t.Fatal(err)
	}
	manifestBytes := []byte(`{"source_tree_id":"1111111111111111111111111111111111111111111111111111111111111111","stage0_row":{"path":"src/stage0","bytes":54643,"sha256":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}}`)
	result := runHelper(t, root, manifestBytes, strings.Repeat("a", 64))
	if result.err == nil {
		t.Fatal("digest mismatch accepted")
	}
	if len(result.binding) != 0 {
		t.Fatalf("failure wrote binding: %q", result.binding)
	}
	var receipt map[string]any
	if err := json.Unmarshal(result.receipt, &receipt); err != nil {
		t.Fatalf("failure receipt: %v (%q)", err, result.receipt)
	}
	if receipt["failure_class"] != "RUST_STAGE0_MISMATCH" {
		t.Fatalf("receipt: %#v", receipt)
	}
	if receipt["decision_id"] != "TD-010F-A8-PRODUCT-CAPSULE-V10" {
		t.Fatalf("failure receipt has stale authority: %#v", receipt)
	}
}

type helperResult struct {
	binding, receipt []byte
	stderr           string
	err              error
}

func runHelper(t *testing.T, root string, manifest []byte, digest string) helperResult {
	t.Helper()
	dir, err := os.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	mf, err := os.CreateTemp(t.TempDir(), "manifest")
	if err != nil {
		t.Fatal(err)
	}
	defer mf.Close()
	if _, err := mf.Write(manifest); err != nil {
		t.Fatal(err)
	}
	if _, err := mf.Seek(0, 0); err != nil {
		t.Fatal(err)
	}
	df, err := os.CreateTemp(t.TempDir(), "digest")
	if err != nil {
		t.Fatal(err)
	}
	defer df.Close()
	if _, err := df.WriteString(digest); err != nil {
		t.Fatal(err)
	}
	if _, err := df.Seek(0, 0); err != nil {
		t.Fatal(err)
	}
	bf, err := os.CreateTemp(t.TempDir(), "binding")
	if err != nil {
		t.Fatal(err)
	}
	defer bf.Close()
	rf, err := os.CreateTemp(t.TempDir(), "receipt")
	if err != nil {
		t.Fatal(err)
	}
	defer rf.Close()
	command := exec.Command(os.Args[0], "-test.run=TestBindRustStage0Helper", "--",
		"--source-tree-fd=3", "--tree-manifest-fd=4", "--relative-path=src/stage0",
		"--expected-bytes=54643", "--expected-sha256-fd=5", "--binding-fd=6", "--receipt-fd=7")
	command.Env = append(os.Environ(), "TETRA_BIND_STAGE0_HELPER=1")
	command.ExtraFiles = []*os.File{dir, mf, df, bf, rf}
	var stderr strings.Builder
	command.Stderr = &stderr
	err = command.Run()
	binding, _ := os.ReadFile(bf.Name())
	receipt, _ := os.ReadFile(rf.Name())
	return helperResult{binding: binding, receipt: receipt, stderr: stderr.String(), err: err}
}

func TestBindRustStage0Helper(t *testing.T) {
	if os.Getenv("TETRA_BIND_STAGE0_HELPER") != "1" {
		return
	}
	separator := 0
	for i, arg := range os.Args {
		if arg == "--" {
			separator = i + 1
			break
		}
	}
	if err := run(os.Args[separator:]); err != nil {
		os.Stderr.WriteString(err.Error())
		os.Exit(1)
	}
	os.Exit(0)
}
