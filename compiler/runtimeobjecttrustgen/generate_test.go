package runtimeobjecttrustgen

import (
	"bytes"
	"path/filepath"
	"runtime"
	"testing"

	"tetra_language/compiler/internal/runtimeobjecttrust"
)

func TestRuntimeObjectManifestV1BundleIsExactAndDeterministic(t *testing.T) {
	root := repositoryRootForGeneratorTest(t)
	bundle, err := BuildBundleV1(root)
	if err != nil {
		t.Fatalf("build bundle: %v", err)
	}
	parsed, err := runtimeobjecttrust.ParseManifestV1(bundle.LinuxManifestBytes)
	if err != nil {
		t.Fatalf("parse positive manifest: %v", err)
	}
	if len(parsed.Entries) != 4 || len(parsed.Sites) == 0 || len(bundle.Declarations) != 4 {
		t.Fatalf("positive cardinality = entries %d sites %d declarations %d", len(parsed.Entries), len(parsed.Sites), len(bundle.Declarations))
	}
	for _, target := range []runtimeobjecttrust.TargetIDV1{
		runtimeobjecttrust.TargetMacOSX64,
		runtimeobjecttrust.TargetWindowsX64,
		runtimeobjecttrust.TargetWasm32WASI,
		runtimeobjecttrust.TargetWasm32Web,
	} {
		raw := bundle.DenialManifestBytes[target]
		if len(raw) != runtimeobjecttrust.ManifestHeaderBytesV1 {
			t.Fatalf("denial target %d bytes = %d", target, len(raw))
		}
		if _, err := runtimeobjecttrust.ParseManifestV1(raw); err != nil {
			t.Fatalf("parse denial target %d: %v", target, err)
		}
	}
	linuxFirst, err := RenderLinuxGoV1(bundle)
	if err != nil {
		t.Fatal(err)
	}
	linuxSecond, err := RenderLinuxGoV1(bundle)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(linuxFirst, linuxSecond) {
		t.Fatal("Linux generated Go is not deterministic")
	}
	denialFirst, err := RenderDenialsGoV1(bundle)
	if err != nil {
		t.Fatal(err)
	}
	denialSecond, err := RenderDenialsGoV1(bundle)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(denialFirst, denialSecond) {
		t.Fatal("denial generated Go is not deterministic")
	}
	inventoryFirst, err := RenderInventoryV1(bundle)
	if err != nil {
		t.Fatal(err)
	}
	inventorySecond, err := RenderInventoryV1(bundle)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(inventoryFirst, inventorySecond) {
		t.Fatal("inventory is not deterministic")
	}
}

func repositoryRootForGeneratorTest(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime caller unavailable")
	}
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
}
