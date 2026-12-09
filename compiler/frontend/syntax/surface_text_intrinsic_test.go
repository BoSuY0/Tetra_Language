package frontend

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestSurfaceTextIntrinsicCanonicalModuleAndDescriptorV1(t *testing.T) {
	path := filepath.Join("../../..", "packages/tetra-surface/lib/core/widgets/text_editor.tetra")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	file, err := ParseFile(raw, path)
	if err != nil {
		t.Fatal(err)
	}
	if len(file.Funcs) != 20 {
		t.Fatalf("intrinsic function count = %d", len(file.Funcs))
	}
	for _, function := range file.Funcs {
		if function.SurfaceTextIntrinsic == "" || len(function.Body) != 0 {
			t.Fatalf("unsealed intrinsic function %+v", function)
		}
	}
}

func TestSurfaceTextIntrinsicRejectsDuplicateRegistryNameV1(t *testing.T) {
	path := filepath.Join("../../..", "packages/tetra-surface/lib/core/widgets/text_editor.tetra")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	mutated := bytes.Replace(
		raw,
		[]byte("core.surface_text_close_v1"),
		[]byte("core.surface_text_open_v1"),
		1,
	)
	expectSurfaceTextDiagnosticV1(t, mutated, path)
}

func TestSurfaceTextIntrinsicRejectsSignatureMutationV1(t *testing.T) {
	path := filepath.Join("../../..", "packages/tetra-surface/lib/core/widgets/text_editor.tetra")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	mutated := bytes.Replace(raw, []byte(") -> TextOpenResult"), []byte(") -> TextStateResult"), 1)
	expectSurfaceTextDiagnosticV1(t, mutated, path)
}

func expectSurfaceTextDiagnosticV1(t *testing.T, source []byte, path string) {
	t.Helper()
	_, err := ParseFile(source, path)
	if err == nil {
		t.Fatal("sealed Surface Text mutation was accepted")
	}
	var diagnostic *DiagnosticError
	if !errors.As(err, &diagnostic) || diagnostic.Info.Code != DiagnosticCodeSurfaceTextSealedV1 {
		t.Fatalf("diagnostic = %v", err)
	}
}
