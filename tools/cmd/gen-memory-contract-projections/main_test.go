package main

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"tetra_language/tools/internal/memorycontractpreimage"
	"tetra_language/tools/internal/memorycontractprojection"
)

func TestRunDefaultsToReadOnly(t *testing.T) {
	root := repositoryRoot(t)
	var stdout, stderr bytes.Buffer
	code := run([]string{
		"-memory", filepath.Join(root, memorycontractpreimage.DefaultMemoryLanguagePath),
		"-execution", filepath.Join(root, memorycontractpreimage.DefaultExecutionKernelPath),
	}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("run() code = %d, stderr = %q", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "read-only, no files written") {
		t.Fatalf("run() stdout = %q", stdout.String())
	}
	if stderr.Len() != 0 {
		t.Fatalf("run() stderr = %q", stderr.String())
	}
}

func TestRunStagesOnlyIntoFreshDirectory(t *testing.T) {
	root := repositoryRoot(t)
	outputDir := filepath.Join(t.TempDir(), "projections")
	var stdout, stderr bytes.Buffer
	code := run([]string{
		"-memory", filepath.Join(root, memorycontractpreimage.DefaultMemoryLanguagePath),
		"-execution", filepath.Join(root, memorycontractpreimage.DefaultExecutionKernelPath),
		"-output-dir", outputDir,
	}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("run() code = %d, stderr = %q", code, stderr.String())
	}
	entries, err := os.ReadDir(outputDir)
	if err != nil {
		t.Fatalf("ReadDir(output): %v", err)
	}
	if got, want := len(entries), 7; got != want {
		t.Fatalf("staged file count = %d, want %d", got, want)
	}
	memory, err := os.ReadFile(filepath.Join(root, memorycontractpreimage.DefaultMemoryLanguagePath))
	if err != nil {
		t.Fatalf("read memory document: %v", err)
	}
	execution, err := os.ReadFile(filepath.Join(
		root,
		memorycontractpreimage.DefaultExecutionKernelPath,
	))
	if err != nil {
		t.Fatalf("read execution document: %v", err)
	}
	artifacts, err := memorycontractprojection.Generate(memory, execution)
	if err != nil {
		t.Fatalf("Generate(): %v", err)
	}
	if err := memorycontractprojection.ValidateArtifactDirectory(artifacts, outputDir); err != nil {
		t.Fatalf("ValidateArtifactDirectory(): %v", err)
	}
}

func TestRunRejectsExistingOutputDirectoryWithoutOverwrite(t *testing.T) {
	root := repositoryRoot(t)
	outputDir := t.TempDir()
	sentinel := filepath.Join(outputDir, "sentinel")
	if err := os.WriteFile(sentinel, []byte("keep"), 0o600); err != nil {
		t.Fatalf("write sentinel: %v", err)
	}
	var stdout, stderr bytes.Buffer
	code := run([]string{
		"-memory", filepath.Join(root, memorycontractpreimage.DefaultMemoryLanguagePath),
		"-execution", filepath.Join(root, memorycontractpreimage.DefaultExecutionKernelPath),
		"-output-dir", outputDir,
	}, &stdout, &stderr)
	if code != 2 {
		t.Fatalf("run() code = %d, want 2; stderr = %q", code, stderr.String())
	}
	got, err := os.ReadFile(sentinel)
	if err != nil {
		t.Fatalf("read sentinel: %v", err)
	}
	if string(got) != "keep" {
		t.Fatalf("sentinel changed to %q", got)
	}
}

func TestRunCheckDirRejectsMissingOutput(t *testing.T) {
	root := repositoryRoot(t)
	outputDir := filepath.Join(t.TempDir(), "projections")
	var stdout, stderr bytes.Buffer
	stageCode := run([]string{
		"-memory", filepath.Join(root, memorycontractpreimage.DefaultMemoryLanguagePath),
		"-execution", filepath.Join(root, memorycontractpreimage.DefaultExecutionKernelPath),
		"-output-dir", outputDir,
	}, &stdout, &stderr)
	if stageCode != 0 {
		t.Fatalf("stage run() code = %d, stderr = %q", stageCode, stderr.String())
	}
	if err := os.Remove(filepath.Join(outputDir, "memrt-lifecycle-binding.v1.json")); err != nil {
		t.Fatalf("remove fixture output: %v", err)
	}
	stdout.Reset()
	stderr.Reset()
	checkCode := run([]string{
		"-memory", filepath.Join(root, memorycontractpreimage.DefaultMemoryLanguagePath),
		"-execution", filepath.Join(root, memorycontractpreimage.DefaultExecutionKernelPath),
		"-check-dir", outputDir,
	}, &stdout, &stderr)
	if checkCode != 2 || !strings.Contains(stderr.String(), "missing artifact") {
		t.Fatalf("check run() code = %d, stderr = %q", checkCode, stderr.String())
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

func TestRunGoOutputThenCheckGo(t *testing.T) {
	root := repositoryRoot(t)
	documents := []string{
		"-memory", filepath.Join(root, memorycontractpreimage.DefaultMemoryLanguagePath),
		"-execution", filepath.Join(root, memorycontractpreimage.DefaultExecutionKernelPath),
	}
	output := filepath.Join(t.TempDir(), "gen", "memory_runtime_v2_contract_gen.go")
	var stdout, stderr bytes.Buffer
	code := run(append(append([]string{}, documents...), "-go-output", output), &stdout, &stderr)
	if code != 0 || !strings.Contains(stdout.String(), "staged generated runtimeabi") {
		t.Fatalf("run(-go-output) code = %d, stdout = %q, stderr = %q",
			code, stdout.String(), stderr.String())
	}
	staged, err := os.ReadFile(output)
	if err != nil {
		t.Fatalf("read staged table: %v", err)
	}
	product, err := os.ReadFile(filepath.Join(
		root, filepath.FromSlash(memorycontractprojection.RuntimeABIGoPath),
	))
	if err != nil {
		t.Fatalf("read product table: %v", err)
	}
	if !bytes.Equal(staged, product) {
		t.Fatal("staged table differs from the placed product table")
	}
	stdout.Reset()
	stderr.Reset()
	code = run(append(append([]string{}, documents...), "-go-output", output), &stdout, &stderr)
	if code != 2 || !strings.Contains(stderr.String(), "exist") {
		t.Fatalf("second run(-go-output) code = %d, stderr = %q", code, stderr.String())
	}
	stdout.Reset()
	stderr.Reset()
	code = run(append(append([]string{}, documents...), "-check-go", output), &stdout, &stderr)
	if code != 0 || !strings.Contains(stdout.String(), "validated generated runtimeabi") {
		t.Fatalf("run(-check-go) code = %d, stdout = %q, stderr = %q",
			code, stdout.String(), stderr.String())
	}
	if err := os.WriteFile(output, append(staged, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}
	stdout.Reset()
	stderr.Reset()
	code = run(append(append([]string{}, documents...), "-check-go", output), &stdout, &stderr)
	if code != 2 || !strings.Contains(stderr.String(), "validation failed") {
		t.Fatalf("run(-check-go drifted) code = %d, stderr = %q", code, stderr.String())
	}
	stdout.Reset()
	stderr.Reset()
	code = run(append(append([]string{}, documents...),
		"-go-output", output, "-check-go", output), &stdout, &stderr)
	if code != 2 || !strings.Contains(stderr.String(), "cannot be used together") {
		t.Fatalf("run(both go flags) code = %d, stderr = %q", code, stderr.String())
	}
}
