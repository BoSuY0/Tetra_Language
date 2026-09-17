package main

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"tetra_language/tools/internal/memorycontractpreimage"
)

func TestRunValidatesCanonicalDocuments(t *testing.T) {
	root := repositoryRoot(t)
	var stdout, stderr bytes.Buffer
	code := run([]string{
		"-memory", filepath.Join(root, memorycontractpreimage.DefaultMemoryLanguagePath),
		"-execution", filepath.Join(root, memorycontractpreimage.DefaultExecutionKernelPath),
	}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("run() code = %d, stderr = %q", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "validated 21 Memory contract preimages") {
		t.Fatalf("run() stdout = %q", stdout.String())
	}
	if stderr.Len() != 0 {
		t.Fatalf("run() stderr = %q", stderr.String())
	}
}

func TestRunRejectsOversizedDocumentBeforeVerification(t *testing.T) {
	overSized := filepath.Join(t.TempDir(), "oversized.md")
	raw := bytes.Repeat([]byte{'x'}, memorycontractpreimage.MaxDocumentBytes+1)
	if err := os.WriteFile(overSized, raw, 0o600); err != nil {
		t.Fatalf("write oversized fixture: %v", err)
	}
	root := repositoryRoot(t)
	var stdout, stderr bytes.Buffer
	code := run([]string{
		"-memory", overSized,
		"-execution", filepath.Join(root, memorycontractpreimage.DefaultExecutionKernelPath),
	}, &stdout, &stderr)
	if code != 2 {
		t.Fatalf("run() code = %d, want 2; stderr = %q", code, stderr.String())
	}
	if !strings.Contains(stderr.String(), "exceeds") {
		t.Fatalf("run() stderr = %q", stderr.String())
	}
	if stdout.Len() != 0 {
		t.Fatalf("run() stdout = %q", stdout.String())
	}
}

func TestRunRejectsNonRegularDocument(t *testing.T) {
	nonRegular := t.TempDir()
	root := repositoryRoot(t)
	var stdout, stderr bytes.Buffer
	code := run([]string{
		"-memory", nonRegular,
		"-execution", filepath.Join(root, memorycontractpreimage.DefaultExecutionKernelPath),
	}, &stdout, &stderr)
	if code != 2 {
		t.Fatalf("run() code = %d, want 2; stderr = %q", code, stderr.String())
	}
	if !strings.Contains(stderr.String(), "non-regular") {
		t.Fatalf("run() stderr = %q", stderr.String())
	}
}

func repositoryRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller() failed")
	}
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", "..", ".."))
}
