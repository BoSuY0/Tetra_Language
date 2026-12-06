package release_v10

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/tools/internal/memorycontractpreimage"
	"tetra_language/tools/internal/memorycontractprojection"
)

const (
	mcpPythonGenerator = "scripts/release/v1_0/gen_memory_contract_projections_v1.py"
	mcpPythonTest      = "tools/scriptstest/release_v10/" +
		"memory_contract_projections_v1_test.py"
	mcpProductDir = "docs/contracts/memory"
)

func mcpGoArtifacts(t *testing.T) []memorycontractprojection.Artifact {
	t.Helper()
	root := repoRoot(t)
	memory, err := os.ReadFile(filepath.Join(
		root, filepath.FromSlash(memorycontractpreimage.DefaultMemoryLanguagePath),
	))
	if err != nil {
		t.Fatalf("read memory document: %v", err)
	}
	execution, err := os.ReadFile(filepath.Join(
		root, filepath.FromSlash(memorycontractpreimage.DefaultExecutionKernelPath),
	))
	if err != nil {
		t.Fatalf("read execution document: %v", err)
	}
	artifacts, err := memorycontractprojection.Generate(memory, execution)
	if err != nil {
		t.Fatalf("Generate() error = %v", err)
	}
	if len(artifacts) != 7 {
		t.Fatalf("Generate() produced %d artifacts, want 7", len(artifacts))
	}
	return artifacts
}

func mcpRunPython(t *testing.T, args ...string) ([]byte, error) {
	t.Helper()
	root := repoRoot(t)
	script := filepath.Join(root, filepath.FromSlash(mcpPythonGenerator))
	argv := append([]string{"-B", script}, args...)
	cmd := exec.Command("python3", argv...)
	cmd.Dir = root
	return cmd.CombinedOutput()
}

// TestMemoryContractProjectionsTwoGeneratorsAgree proves that the Python
// generator, which never invokes Go, reproduces the Go generator's bytes and
// that each generator's validator accepts the other's staged output.
func TestMemoryContractProjectionsTwoGeneratorsAgree(t *testing.T) {
	t.Parallel()
	artifacts := mcpGoArtifacts(t)
	pythonDir := filepath.Join(t.TempDir(), "python")
	out, err := mcpRunPython(t, "--output-dir", pythonDir)
	if err != nil {
		t.Fatalf("python generator failed: %v\n%s", err, out)
	}
	if !strings.Contains(string(out), "staged 7 Memory contract projections") {
		t.Fatalf("python generator output = %q", out)
	}
	entries, err := os.ReadDir(pythonDir)
	if err != nil {
		t.Fatalf("ReadDir(python): %v", err)
	}
	if len(entries) != len(artifacts) {
		t.Fatalf("python staged %d files, want %d", len(entries), len(artifacts))
	}
	for _, artifact := range artifacts {
		raw, err := os.ReadFile(filepath.Join(pythonDir, artifact.Spec.Filename))
		if err != nil {
			t.Fatalf("python did not stage %s: %v", artifact.Spec.Filename, err)
		}
		if !bytes.Equal(raw, artifact.Bytes) {
			t.Fatalf("%s: python bytes differ from Go bytes", artifact.Spec.Filename)
		}
	}
	if err := memorycontractprojection.ValidateArtifactDirectory(artifacts, pythonDir); err != nil {
		t.Fatalf("Go validator rejected python output: %v", err)
	}

	goDir := filepath.Join(t.TempDir(), "go")
	if err := memorycontractprojection.StageArtifacts(goDir, artifacts); err != nil {
		t.Fatalf("StageArtifacts(go): %v", err)
	}
	out, err = mcpRunPython(t, "--check-dir", goDir)
	if err != nil {
		t.Fatalf("python validator rejected Go output: %v\n%s", err, out)
	}
	if !strings.Contains(string(out), "validated 7 Memory contract projections") {
		t.Fatalf("python validator output = %q", out)
	}
}

// TestMemoryContractProjectionsPythonRejectsDrift proves the Python validator
// checks bytes, not only shape, against Go-staged output.
func TestMemoryContractProjectionsPythonRejectsDrift(t *testing.T) {
	t.Parallel()
	artifacts := mcpGoArtifacts(t)
	goDir := filepath.Join(t.TempDir(), "go")
	if err := memorycontractprojection.StageArtifacts(goDir, artifacts); err != nil {
		t.Fatalf("StageArtifacts(go): %v", err)
	}
	target := filepath.Join(goDir, artifacts[0].Spec.Filename)
	drifted := bytes.Replace(
		artifacts[0].Bytes, []byte(`"schema_version":1`), []byte(`"schema_version":1.0`), 1,
	)
	if bytes.Equal(drifted, artifacts[0].Bytes) {
		t.Fatal("drift fixture did not change the artifact")
	}
	if err := os.WriteFile(target, drifted, 0o600); err != nil {
		t.Fatalf("write drift fixture: %v", err)
	}
	out, err := mcpRunPython(t, "--check-dir", goDir)
	if err == nil {
		t.Fatalf("python validator accepted drifted bytes:\n%s", out)
	}
	if !strings.Contains(string(out), "does not match source-derived bytes") {
		t.Fatalf("python validator output = %q", out)
	}
}

// TestMemoryContractProjectionsProductFilesMatchBothGenerators validates the
// declared product paths file by file, because the product directory also
// holds the separately shaped worker TLS control contract.
func TestMemoryContractProjectionsProductFilesMatchBothGenerators(t *testing.T) {
	t.Parallel()
	artifacts := mcpGoArtifacts(t)
	root := repoRoot(t)
	for _, artifact := range artifacts {
		path := filepath.Join(root, filepath.FromSlash(mcpProductDir), artifact.Spec.Filename)
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read product artifact %s: %v", artifact.Spec.Filename, err)
		}
		if !bytes.Equal(raw, artifact.Bytes) {
			t.Fatalf("%s: product bytes differ from source-derived bytes", artifact.Spec.Filename)
		}
		if err := memorycontractprojection.ValidateProjectionBytes(artifact.Spec, raw); err != nil {
			t.Fatalf("%s: product validation: %v", artifact.Spec.Filename, err)
		}
		want := "docs/contracts/memory/" + artifact.Spec.Filename
		if artifact.Spec.Locator != want {
			t.Fatalf("%s: locator = %q, want %q", artifact.Spec.Filename, artifact.Spec.Locator, want)
		}
	}
	productDir := filepath.Join(t.TempDir(), "product")
	if err := os.Mkdir(productDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	for _, artifact := range artifacts {
		src := filepath.Join(root, filepath.FromSlash(mcpProductDir), artifact.Spec.Filename)
		if err := copyFile(src, filepath.Join(productDir, artifact.Spec.Filename), 0o600); err != nil {
			t.Fatalf("copy %s: %v", artifact.Spec.Filename, err)
		}
	}
	out, err := mcpRunPython(t, "--check-dir", productDir)
	if err != nil {
		t.Fatalf("python validator rejected product files: %v\n%s", err, out)
	}
}

func TestMemoryContractProjectionsPythonUnitTests(t *testing.T) {
	root := repoRoot(t)
	cmd := exec.Command(
		"python3", "-B", "-m", "unittest", filepath.Join(root, filepath.FromSlash(mcpPythonTest)),
	)
	cmd.Dir = root
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("python unit tests failed: %v\n%s", err, out)
	}
}

func mcpReadDocuments(t *testing.T) ([]byte, []byte) {
	t.Helper()
	root := repoRoot(t)
	memory, err := os.ReadFile(filepath.Join(
		root, filepath.FromSlash(memorycontractpreimage.DefaultMemoryLanguagePath),
	))
	if err != nil {
		t.Fatalf("read memory document: %v", err)
	}
	execution, err := os.ReadFile(filepath.Join(
		root, filepath.FromSlash(memorycontractpreimage.DefaultExecutionKernelPath),
	))
	if err != nil {
		t.Fatalf("read execution document: %v", err)
	}
	return memory, execution
}

// TestMemoryContractProjectionsGoTableTwoGeneratorsAgree proves that the
// Python generator reproduces the generated runtimeabi contract table byte
// for byte, that the placed product file matches both generators, and that
// each generator's validator rejects a drifted table.
func TestMemoryContractProjectionsGoTableTwoGeneratorsAgree(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	memory, execution := mcpReadDocuments(t)
	goRaw, err := memorycontractprojection.GenerateRuntimeABIGo(memory, execution)
	if err != nil {
		t.Fatalf("GenerateRuntimeABIGo() error = %v", err)
	}
	productPath := filepath.Join(
		root, filepath.FromSlash(memorycontractprojection.RuntimeABIGoPath),
	)
	product, err := os.ReadFile(productPath)
	if err != nil {
		t.Fatalf("read product table: %v", err)
	}
	if !bytes.Equal(product, goRaw) {
		t.Fatalf("placed %s differs from the Go generator", productPath)
	}
	pyPath := filepath.Join(t.TempDir(), "python", "memory_runtime_v2_contract_gen.go")
	if out, err := mcpRunPython(t, "--go-output", pyPath); err != nil {
		t.Fatalf("python --go-output failed: %v\n%s", err, out)
	}
	pyRaw, err := os.ReadFile(pyPath)
	if err != nil {
		t.Fatalf("read python table: %v", err)
	}
	if !bytes.Equal(pyRaw, goRaw) {
		t.Fatalf("python generator table differs from the Go generator")
	}
	if err := memorycontractprojection.ValidateRuntimeABIGoFile(pyPath, goRaw); err != nil {
		t.Fatalf("Go validator rejected the Python table: %v", err)
	}
	goPath := filepath.Join(t.TempDir(), "go", "memory_runtime_v2_contract_gen.go")
	if err := memorycontractprojection.StageRuntimeABIGo(goPath, goRaw); err != nil {
		t.Fatalf("StageRuntimeABIGo() error = %v", err)
	}
	out, err := mcpRunPython(t, "--check-go", goPath)
	if err != nil || !strings.Contains(string(out), "validated generated runtimeabi") {
		t.Fatalf("python --check-go on the Go table: %v\n%s", err, out)
	}
	if out, err := mcpRunPython(t, "--check-go", productPath); err != nil {
		t.Fatalf("python --check-go on the product table: %v\n%s", err, out)
	}
	drifted := bytes.Replace(goRaw, []byte("DO NOT EDIT."), []byte("DO NOT EDIT!"), 1)
	if bytes.Equal(drifted, goRaw) {
		t.Fatal("drift fixture did not change the table")
	}
	driftPath := filepath.Join(t.TempDir(), "drift", "memory_runtime_v2_contract_gen.go")
	if err := memorycontractprojection.StageRuntimeABIGo(driftPath, drifted); err != nil {
		t.Fatalf("stage drifted table: %v", err)
	}
	if err := memorycontractprojection.ValidateRuntimeABIGoFile(driftPath, goRaw); err == nil {
		t.Fatal("Go validator accepted a drifted table")
	}
	if out, err := mcpRunPython(t, "--check-go", driftPath); err == nil {
		t.Fatalf("python --check-go accepted a drifted table:\n%s", out)
	}
}
