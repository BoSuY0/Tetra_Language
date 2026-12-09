package runtimeobjecttrust

import (
	"strings"
	"testing"
)

func TestRuntimeObjectManifestV1EmbeddedTrustRootsVerifyAtStartup(t *testing.T) {
	for target := TargetLinuxX64; target <= TargetWasm32Web; target++ {
		bundle, err := EmbeddedBundleForTargetV1(target)
		if err != nil {
			t.Fatalf("target %d: %v", target, err)
		}
		if bundle.Manifest.Target != target || len(bundle.ManifestBytes) < ManifestHeaderBytesV1 {
			t.Fatalf("target %d bundle = %#v", target, bundle)
		}
		if target == TargetLinuxX64 {
			if len(bundle.Manifest.Entries) != 4 || len(bundle.Declarations) != 4 {
				t.Fatalf(
					"Linux bundle cardinality = %d/%d",
					len(bundle.Manifest.Entries),
					len(bundle.Declarations),
				)
			}
		} else if len(bundle.Manifest.Entries) != 0 || len(bundle.Declarations) != 0 {
			t.Fatalf("denial target %d carries positive authority", target)
		}
	}
}

func TestRuntimeObjectManifestV1EmbeddedBundleReturnsDefensiveCopies(t *testing.T) {
	first, err := EmbeddedBundleForTargetV1(TargetLinuxX64)
	if err != nil {
		t.Fatal(err)
	}
	first.ManifestBytes[0] ^= 0xff
	first.Declarations[0].ObjectTableImage[0] ^= 0xff
	second, err := EmbeddedBundleForTargetV1(TargetLinuxX64)
	if err != nil {
		t.Fatal(err)
	}
	if second.ManifestBytes[0] != 'T' ||
		second.Declarations[0].ObjectTableImage[0] == first.Declarations[0].ObjectTableImage[0] {
		t.Fatal("caller mutation reached the startup-verified trust root")
	}
}

func TestRuntimeObjectManifestV1DenialTargetsRejectExplicitLifecyclePrivilege(t *testing.T) {
	if err := RequireLifecyclePrivilegeV1(TargetLinuxX64); err != nil {
		t.Fatalf("linux lifecycle privilege: %v", err)
	}
	for _, target := range []TargetIDV1{
		TargetMacOSX64,
		TargetWindowsX64,
		TargetWasm32WASI,
		TargetWasm32Web,
	} {
		if err := RequireLifecyclePrivilegeV1(target); err == nil ||
			!strings.Contains(err.Error(), "RTM1011") {
			t.Fatalf("target %s lifecycle denial = %v", TargetNameV1(target), err)
		}
	}
}
