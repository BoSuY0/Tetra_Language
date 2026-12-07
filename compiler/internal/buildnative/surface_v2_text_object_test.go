package buildnative

import (
	"bytes"
	"strings"
	"testing"

	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/surfacebundle"
)

func TestSurfaceV2FreeTypeModuleListCanBeIncludedRepeatedly(t *testing.T) {
	modules, err := surfacebundle.Read(
		"native/surface_v2_freetype_modules.h", compilerOwnedSurfaceV2TextModulesSHA256,
	)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(modules, []byte("#pragma once")) || bytes.Contains(modules, []byte("#ifndef")) {
		t.Fatal("FreeType module list must not have an include guard; ftinit.c includes it twice")
	}
	if got := bytes.Count(modules, []byte("FT_USE_MODULE")); got != 3 {
		t.Fatalf("FreeType module registrations = %d, want 3", got)
	}
}

func TestCompilerOwnedSurfaceV2TextObjectHasExactExportsAndNoImports(t *testing.T) {
	object, err := BuildCompilerOwnedSurfaceV2TextObject()
	if err != nil {
		t.Fatalf("BuildCompilerOwnedSurfaceV2TextObject: %v", err)
	}
	if object.Target != "linux-x64" || object.Module != "__surface_v2_text_rt" {
		t.Fatalf("text object identity = target %q module %q", object.Target, object.Module)
	}
	exports := make(map[string]tobj.Symbol, len(object.Symbols))
	for _, symbol := range object.Symbols {
		if strings.HasPrefix(symbol.Name, "__tetra_surface_v2_") {
			exports[symbol.Name] = symbol
		}
	}
	if len(exports) != len(compilerOwnedSurfaceV2TextSignatures) {
		t.Fatalf("Surface v2 text exports = %#v", exports)
	}
	for name, expected := range compilerOwnedSurfaceV2TextSignatures {
		symbol, ok := exports[name]
		if !ok || !symbol.HasSignature || symbol.ParamSlots != expected.ParamSlots ||
			symbol.ReturnSlots != expected.ReturnSlots {
			t.Fatalf("text export %q = %#v", name, symbol)
		}
	}
	for _, relocation := range object.Relocs {
		if relocation.Kind == tobj.RelocImportCallRel32 {
			t.Fatalf("compiler-owned static text object imports %q", relocation.Name)
		}
	}
	if len(object.Data) == 0 {
		t.Fatal("generated text object has no bounded font-handle state")
	}
	hasDataDisp := false
	hasDataAbs := false
	for _, relocation := range object.Relocs {
		switch relocation.Kind {
		case tobj.RelocDataDisp32:
			hasDataDisp = true
		case tobj.RelocDataAbs32:
			hasDataAbs = true
		}
	}
	if !hasDataDisp || !hasDataAbs {
		t.Fatalf("generated text object data relocations = disp:%v abs:%v", hasDataDisp, hasDataAbs)
	}
}

func TestCompilerOwnedSurfaceV2TextObjectExportsAllocatorSnapshot(t *testing.T) {
	const symbol = "__tetra_surface_v2_allocation_snapshot"
	signature, ok := compilerOwnedSurfaceV2TextSignatures[symbol]
	if !ok {
		t.Fatalf("compiler-owned text runtime omitted %s", symbol)
	}
	if signature.ParamSlots != 2 || signature.ReturnSlots != 1 {
		t.Fatalf("allocator snapshot signature = %#v", signature)
	}
	object, err := BuildCompilerOwnedSurfaceV2TextObject()
	if err != nil {
		t.Fatalf("BuildCompilerOwnedSurfaceV2TextObject: %v", err)
	}
	found := false
	for _, exported := range object.Symbols {
		if exported.Name == symbol && exported.HasSignature {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("compiler-owned text object omitted %s export", symbol)
	}
}
