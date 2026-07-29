package buildnative

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/format/tobj"
)

func TestCompilerOwnedSurfaceV2AssetsObjectHasExactExportsAndNoImports(t *testing.T) {
	object, err := BuildCompilerOwnedSurfaceV2AssetsObject()
	if err != nil {
		t.Fatalf("BuildCompilerOwnedSurfaceV2AssetsObject: %v", err)
	}
	if object.Target != "linux-x64" || object.Module != "__surface_v2_assets_rt" {
		t.Fatalf("asset object identity = target %q module %q", object.Target, object.Module)
	}
	exports := make(map[string]tobj.Symbol, len(object.Symbols))
	for _, symbol := range object.Symbols {
		if strings.HasPrefix(symbol.Name, "__tetra_surface_v2_asset_") {
			exports[symbol.Name] = symbol
		}
	}
	if len(exports) != len(compilerOwnedSurfaceV2AssetsSignatures) {
		t.Fatalf("Surface v2 asset exports = %#v", exports)
	}
	for name, expected := range compilerOwnedSurfaceV2AssetsSignatures {
		symbol, ok := exports[name]
		if !ok || !symbol.HasSignature || symbol.ParamSlots != expected.ParamSlots || symbol.ReturnSlots != expected.ReturnSlots {
			t.Fatalf("asset export %q = %#v", name, symbol)
		}
	}
	for _, relocation := range object.Relocs {
		if relocation.Kind == tobj.RelocImportCallRel32 {
			t.Fatalf("compiler-owned static asset object imports %q", relocation.Name)
		}
	}
	if len(object.Data) == 0 {
		t.Fatal("generated asset object has no decoder tables")
	}
}
