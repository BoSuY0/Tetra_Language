package linker

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"testing"

	"tetra_language/compiler/internal/buildruntime/memrt"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/linker/linkcore"
	"tetra_language/compiler/internal/runtimeobjecttrust"
)

func runtimeTrustLinkProviderFixtureV1(t *testing.T) *tobj.Object {
	t.Helper()
	provider, err := memrt.BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatalf("BuildLinuxX64V2FullObject: %v", err)
	}
	return provider
}

func runtimeTrustLinkObjectsV1(t *testing.T, objects ...*tobj.Object) []*tobj.Object {
	t.Helper()
	withProvider := make([]*tobj.Object, 0, len(objects)+1)
	withProvider = append(withProvider, objects...)
	return append(withProvider, runtimeTrustLinkProviderFixtureV1(t))
}

func TestRuntimeObjectManifestV1LifecycleRecordsAreExactAndProfileClosed(t *testing.T) {
	tests := []struct {
		name               string
		profile            runtimeobjecttrust.ProfileV1
		ordinaryBits       tobj.ObjectRequirementV1
		wantBound          uint64
		wantPresent        uint64
		wantIslandDigests  bool
		wantCombinedDigest bool
	}{
		{name: "standalone", profile: runtimeobjecttrust.ProfileStandalone},
		{
			name: "standalone-island", profile: runtimeobjecttrust.ProfileStandalone,
			ordinaryBits: tobj.ObjectRequirementIslandBackingV1,
			wantBound:    0x4, wantPresent: 0x8, wantIslandDigests: true,
		},
		{
			name: "kernel-combined", profile: runtimeobjecttrust.ProfileKernelCombined,
			ordinaryBits: tobj.ObjectRequirementKernelMemrtV1,
			wantBound:    0x0e, wantPresent: 0x1c,
			wantIslandDigests: true, wantCombinedDigest: true,
		},
		{
			name:    "kernel-combined-downstream-owners-unpublished",
			profile: runtimeobjecttrust.ProfileKernelCombined,
			ordinaryBits: tobj.ObjectRequirementActorRuntimeIntegratedV1 |
				tobj.ObjectRequirementOwnerSurfaceRenderV1,
			wantBound: 0x0e, wantPresent: 0x1c,
			wantIslandDigests: true, wantCombinedDigest: true,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ordinary, err := tobj.NewObjectRequirementProfileV1("linux-x64", test.ordinaryBits)
			if err != nil {
				t.Fatalf("ordinary profile: %v", err)
			}
			plan, err := linkcore.PrepareRuntimeTrustPlanV1(
				test.profile,
				runtimeTrustLinkProviderFixtureV1(t),
			)
			if err != nil {
				t.Fatalf("runtime trust plan: %v", err)
			}
			roots, err := plan.RequirementRootsV1()
			if err != nil {
				t.Fatalf("runtime trust roots: %v", err)
			}
			profiles := append([]tobj.ObjectRequirementProfileV1{ordinary}, roots...)
			union, err := tobj.MergeObjectRequirementProfilesV1(profiles...)
			if err != nil {
				t.Fatalf("final union: %v", err)
			}
			records, err := BuildRuntimeLifecycleRecordsV1(test.profile, ordinary, union)
			if err != nil {
				t.Fatalf("BuildRuntimeLifecycleRecordsV1: %v", err)
			}
			if len(records.ProfileBytes) != 256 || len(records.ConfigurationBytes) != 512 {
				t.Fatalf(
					"record extents = %d/%d, want 256/512",
					len(records.ProfileBytes),
					len(records.ConfigurationBytes),
				)
			}
			if got := binary.LittleEndian.Uint32(records.ProfileBytes[0:4]); got != 1 {
				t.Fatalf("profile ABI = %d, want 1", got)
			}
			if got := binary.LittleEndian.Uint32(records.ProfileBytes[4:8]); got != 256 {
				t.Fatalf("profile bytes = %d, want 256", got)
			}
			if got := binary.LittleEndian.Uint32(records.ProfileBytes[8:12]); got != uint32(
				test.profile,
			) {
				t.Fatalf("profile ID = %d, want %d", got, test.profile)
			}
			if got := binary.LittleEndian.Uint32(records.ProfileBytes[208:212]); uint64(
				got,
			) != test.wantBound {
				t.Fatalf("profile bound mask = %#x, want %#x", got, test.wantBound)
			}
			if got := binary.LittleEndian.Uint32(records.ProfileBytes[212:216]); uint64(
				got,
			) != test.wantPresent {
				t.Fatalf("profile present mask = %#x, want %#x", got, test.wantPresent)
			}
			if got := binary.LittleEndian.Uint64(records.ConfigurationBytes[480:488]); got != test.wantPresent {
				t.Fatalf("configuration present mask = %#x, want %#x", got, test.wantPresent)
			}
			if got := binary.LittleEndian.Uint64(records.ConfigurationBytes[488:496]); got != test.wantBound {
				t.Fatalf("configuration bound mask = %#x, want %#x", got, test.wantBound)
			}
			if got := binary.LittleEndian.Uint64(records.ConfigurationBytes[496:504]); got != 525376 {
				t.Fatalf("plan logical bytes = %d, want 525376", got)
			}
			if got := binary.LittleEndian.Uint64(records.ConfigurationBytes[504:512]); got != 528384 {
				t.Fatalf("plan page extent = %d, want 528384", got)
			}
			if test.wantIslandDigests != !bytes.Equal(
				records.ConfigurationBytes[272:336],
				make([]byte, 64),
			) {
				t.Fatalf(
					"island digest presence = %t, want %t",
					!bytes.Equal(records.ConfigurationBytes[272:336], make([]byte, 64)),
					test.wantIslandDigests,
				)
			}
			if test.wantCombinedDigest != !bytes.Equal(
				records.ProfileBytes[112:144],
				make([]byte, 32),
			) {
				t.Fatalf(
					"combined digest presence = %t, want %t",
					!bytes.Equal(records.ProfileBytes[112:144], make([]byte, 32)),
					test.wantCombinedDigest,
				)
			}
			if got := sha256.Sum256(records.ProfileBytes); got != records.ProfileDigest {
				t.Fatalf("profile digest = %x, recomputed %x", records.ProfileDigest, got)
			}
			if got := sha256.Sum256(records.ConfigurationBytes); got != records.ConfigurationDigest {
				t.Fatalf(
					"configuration digest = %x, recomputed %x",
					records.ConfigurationDigest,
					got,
				)
			}
		})
	}
}

func TestRuntimeObjectManifestV1LifecycleRecordsRejectProfileSubstitution(t *testing.T) {
	ordinary, err := tobj.NewObjectRequirementProfileV1(
		"linux-x64",
		tobj.ObjectRequirementKernelMemrtV1,
	)
	if err != nil {
		t.Fatalf("ordinary profile: %v", err)
	}
	if _, err := BuildRuntimeLifecycleRecordsV1(
		runtimeobjecttrust.ProfileStandalone,
		ordinary,
		ordinary,
	); err == nil {
		t.Fatal("standalone profile accepted a kernel-combined ordinary closure")
	}

	baseline, err := tobj.NewObjectRequirementProfileV1("linux-x64", 0)
	if err != nil {
		t.Fatalf("baseline profile: %v", err)
	}
	if _, err := BuildRuntimeLifecycleRecordsV1(
		runtimeobjecttrust.ProfileKernelCombined,
		baseline,
		baseline,
	); err == nil {
		t.Fatal("kernel-combined profile accepted a standalone ordinary closure")
	}
}
