//go:build linux && amd64

package nativepublication

import (
	"os"
	"testing"

	contract "tetra_language/tools/internal/nativebootstrapcontract"
)

func TestNextGenerationRejectsFilenameContentMismatch(t *testing.T) {
	root, err := os.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	rootFD := int(root.Fd())
	generation := map[string]any{
		"schema": contract.SchemaPrefix +
			"a8-product-publication-generation.v1.schema.json",
		"generation": 2,
		"capsule_id": hexID('1'),
		"binding_id": hexID('2'),
	}
	generation["generation_id"] = contract.Identity(
		"tetra.release.a8-product-publication-generation.v1",
		generation,
		"generation_id",
	)
	if _, err := InstallImmutable(
		rootFD, "00000000000000000001.v1.json",
		contract.Canonical(generation), 0o600,
	); err != nil {
		t.Fatal(err)
	}
	if _, err := nextGeneration(rootFD); err == nil {
		t.Fatal("generation filename/content mismatch was accepted")
	}
}
