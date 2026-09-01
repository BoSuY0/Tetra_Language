package runtimeobjecttrustgen

import (
	"bytes"
	"encoding/hex"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeobjecttrust"
	"tetra_language/internal/strictjson"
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
		t.Fatalf(
			"positive cardinality = entries %d sites %d declarations %d",
			len(parsed.Entries),
			len(parsed.Sites),
			len(bundle.Declarations),
		)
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
	canonical, err := strictjson.Canonicalize(inventoryFirst)
	if err != nil {
		t.Fatalf("canonicalize inventory: %v", err)
	}
	if !bytes.Equal(inventoryFirst, canonical) {
		t.Fatal("inventory is not strict canonical JSON")
	}
}

func TestRuntimeObjectManifestV1TrackedJSONArtifactsAreStrictCanonical(t *testing.T) {
	root := repositoryRootForGeneratorTest(t)
	for _, relative := range []string{
		"docs/contracts/runtime/runtime-object-trust-manifest.v1.json",
		"docs/schemas/tetra.runtime-object-trust-evidence.v1.schema.json",
		"docs/schemas/tetra.runtime-object-trust-manifest.v1.schema.json",
	} {
		raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(relative)))
		if err != nil {
			t.Fatalf("read %s: %v", relative, err)
		}
		canonical, err := strictjson.Canonicalize(raw)
		if err != nil {
			t.Fatalf("canonicalize %s: %v", relative, err)
		}
		if !bytes.Equal(raw, canonical) {
			t.Fatalf("%s is not strict canonical JSON", relative)
		}
	}
}

func TestRuntimeObjectManifestV63SharedDigestCascadeIsAtomic(t *testing.T) {
	root := repositoryRootForGeneratorTest(t)
	bundle, err := BuildBundleV1(root)
	if err != nil {
		t.Fatalf("build bundle: %v", err)
	}
	want := map[tobj.ObjectContractKindV1]string{
		tobj.ObjectContractMemoryDomainOwnerV1:            "2dc4ba34e8a91e8ee9bd3776a72e08577696ee5cee88ed25447a65a57ec044d8",
		tobj.ObjectContractMemoryProcessRootV1:            "e4c96c549e46bbf59a11aa6b1dc043b6975c836cbea7608aa1bb320958c76260",
		tobj.ObjectContractRuntimeOwnerLayoutV1:           "2dc4ba34e8a91e8ee9bd3776a72e08577696ee5cee88ed25447a65a57ec044d8",
		tobj.ObjectContractMemrtKernelExtensionProviderV1: "b4cb3583d3293f9aea64528901734c39b9130dc00f06fd96a6054890a20b0e39",
		tobj.ObjectContractKernelCombinedV1:               "605110d7ae26d41787b439bdd8df62e41d66cc9df482970a61139d20758fecfa",
	}
	predecessor := map[tobj.ObjectContractKindV1]string{
		tobj.ObjectContractMemoryDomainOwnerV1:            "c5551d50ec52a00dc65061a69325e450d9b17918bd66bd817996b3818919396d",
		tobj.ObjectContractMemoryProcessRootV1:            "c0af2b45eb58f91707dfda21e31ccaa0f128fad658b0a2e3e3b585d0dfb6aa33",
		tobj.ObjectContractRuntimeOwnerLayoutV1:           "c5551d50ec52a00dc65061a69325e450d9b17918bd66bd817996b3818919396d",
		tobj.ObjectContractMemrtKernelExtensionProviderV1: "b2b37268d87a8bc0f9af0cf1624420a40edca650b3b8038e45f7f4ec38b590d9",
		tobj.ObjectContractKernelCombinedV1:               "377b5544bbb6d24e6ff783af57a438a0f72bd1795239c4cffea7d0d2bb5f03af",
	}
	if len(bundle.Declarations) != 4 {
		t.Fatalf("declaration count = %d, want 4", len(bundle.Declarations))
	}
	for declarationIndex, declaration := range bundle.Declarations {
		profile, err := tobj.ParseObjectContractTableBytesV1(
			"linux-x64",
			declaration.ObjectTableImage,
		)
		if err != nil {
			t.Fatalf("declaration %d object table: %v", declarationIndex, err)
		}
		for kind, wantHex := range want {
			rowIndex := -1
			for candidate := range profile.Rows {
				if profile.Rows[candidate].Kind == kind {
					rowIndex = candidate
					break
				}
			}
			if rowIndex < 0 {
				t.Fatalf("declaration %d omitted kind %d", declarationIndex, kind)
			}
			if got := hex.EncodeToString(profile.Rows[rowIndex].Digest[:]); got != wantHex {
				t.Fatalf(
					"declaration %d kind %d digest = %s, want V63 %s",
					declarationIndex,
					kind,
					got,
					wantHex,
				)
			}
			stale := append([]byte(nil), declaration.ObjectTableImage...)
			old, decodeErr := hex.DecodeString(predecessor[kind])
			if decodeErr != nil {
				t.Fatalf("decode predecessor kind %d: %v", kind, decodeErr)
			}
			copy(stale[16+rowIndex*40+8:16+rowIndex*40+40], old)
			if _, err := tobj.ParseObjectContractTableBytesV1("linux-x64", stale); err == nil {
				t.Fatalf("declaration %d accepted predecessor kind %d", declarationIndex, kind)
			}
		}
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
