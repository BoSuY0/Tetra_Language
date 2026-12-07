package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestValidatorAcceptsRepositorySurfaceTextCore(t *testing.T) {
	root := filepath.Clean(filepath.Join("..", "..", ".."))
	report, err := validateRepository(root)
	if err != nil {
		t.Fatal(err)
	}
	if report.Schema != "tetra.surface.text-core-validation.v1" ||
		report.TextProfileSHA256 != activeTextProfileSHA256 {
		t.Fatalf("unexpected report: %+v", report)
	}
	if report.IntrinsicCount != 20 || report.TetraTestCount < 7 {
		t.Fatalf("incomplete source closure: %+v", report)
	}
	for _, path := range []string{
		"compiler/internal/surfacetext/rope_cow_v1.go",
		"compiler/internal/surfacetext/unicode17_tables_v1.go",
		"compiler/internal/surfacetext/document_v1_test.go",
		"compiler/internal/surfacetext/text_governor_v1_test.go",
		"compiler/internal/surfacetext/cmd/generate-unicode17-v1/main.go",
		"compiler/tests/frontend/format_test.go",
	} {
		if report.ImplementationSHA256[path] == "" {
			t.Fatalf("implementation inventory omitted %s", path)
		}
	}
}

func TestValidatorRejectsRopeAndUnicodeImplementationMutation(t *testing.T) {
	root := filepath.Clean(filepath.Join("..", "..", ".."))
	tests := []struct {
		path string
		old  string
		new  string
	}{
		{
			path: "compiler/internal/surfacetext/rope_cow_v1.go",
			old:  "rebalanceAfterDeleteV1",
			new:  "rebalanceAfterDeleteV0",
		},
		{
			path: "compiler/internal/surfacetext/unicode17_tables_v1.go",
			old:  "Unicode 17.0.0",
			new:  "Unicode 16.0.0",
		},
		{
			path: "compiler/internal/surfacetext/document_v1.go",
			old:  "func (document *DocumentV1) validateStagedPublicationV1(",
			new:  "func (document *DocumentV1) validateStagedPublicationV0(",
		},
	}
	for _, test := range tests {
		t.Run(filepath.Base(test.path), func(t *testing.T) {
			fixture := t.TempDir()
			if err := copyValidationInputs(root, fixture); err != nil {
				t.Fatal(err)
			}
			raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(test.path)))
			if err != nil {
				t.Fatal(err)
			}
			mutated := bytes.Replace(raw, []byte(test.old), []byte(test.new), 1)
			if bytes.Equal(mutated, raw) {
				t.Fatalf("fixture did not contain %q", test.old)
			}
			path := filepath.Join(fixture, filepath.FromSlash(test.path))
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, mutated, 0o644); err != nil {
				t.Fatal(err)
			}
			if _, err := validateRepository(fixture); err == nil {
				t.Fatalf("validator accepted mutation in %s", test.path)
			}
		})
	}
}

func TestValidatorRejectsSourceAPIBodyAndDigestMutation(t *testing.T) {
	root := filepath.Clean(filepath.Join("..", "..", ".."))
	fixture := t.TempDir()
	if err := copyValidationInputs(root, fixture); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(fixture, "packages/tetra-surface/lib/core/widgets/text_editor.tetra")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	mutated := bytes.Replace(raw, []byte("privacy\n"), []byte("privacy:\n    return 0\n"), 1)
	if bytes.Equal(mutated, raw) {
		t.Fatal("fixture did not contain intrinsic privacy clause")
	}
	if err := os.WriteFile(path, mutated, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := validateRepository(fixture); err == nil {
		t.Fatal("intrinsic wrapper body was accepted")
	}
}

func TestValidatorRejectsForbiddenPairAndMutableRopeTerms(t *testing.T) {
	root := filepath.Clean(filepath.Join("..", "..", ".."))
	fixture := t.TempDir()
	if err := copyValidationInputs(root, fixture); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(fixture, "compiler", "internal", "surfacetext", "document_v1.go")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	raw = append(raw, []byte("\n// callerPair mutableRopeBytes\n")...)
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := validateRepository(fixture); err == nil {
		t.Fatal("forbidden allocator or mutable rope authority was accepted")
	}
}
