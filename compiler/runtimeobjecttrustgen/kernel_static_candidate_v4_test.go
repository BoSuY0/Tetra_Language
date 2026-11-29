package runtimeobjecttrustgen

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"reflect"
	"testing"

	"tetra_language/compiler/internal/buildruntime/memrt"
	"tetra_language/compiler/internal/buildruntime/trustedunits"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeobjecttrust"
)

func kernelStaticCandidateInputsV4(t *testing.T) (
	KernelStaticCandidateBundleV4, []trustedunits.RuntimeTrustedUnitV1,
	[]trustedunits.RuntimeTrustedUnitV1, runtimeobjecttrust.EmbeddedBundleV1,
) {
	t.Helper()
	root := repositoryRootForGeneratorTest(t)
	standaloneStaticSourceViewTestV2(t, root)
	candidate, err := BuildKernelStaticCandidateBundleV4(root)
	if err != nil {
		t.Fatal(err)
	}
	provider, err := memrt.BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatal(err)
	}
	baseline, err := trustedunits.BuildRuntimeTrustedUnitsV1(provider)
	if err != nil {
		t.Fatal(err)
	}
	produced, err := trustedunits.BuildRuntimeTrustedUnitsKernelStaticCandidateV7(provider)
	if err != nil {
		t.Fatal(err)
	}
	frozen, err := runtimeobjecttrust.EmbeddedBundleForTargetV1(runtimeobjecttrust.TargetLinuxX64)
	if err != nil {
		t.Fatal(err)
	}
	return candidate, baseline, produced, frozen
}

func TestKernelStaticCandidateV4BindsOnlyCorrectedNonActorKernelEntry(t *testing.T) {
	candidate, baseline, produced, frozen := kernelStaticCandidateInputsV4(t)
	if err := validateKernelStaticCandidateV4(
		candidate,
		candidate.Closure,
		baseline,
		produced,
		frozen,
	); err != nil {
		t.Fatal(err)
	}
	var candidateSource bool
	for _, record := range candidate.Closure.ProducerRecords {
		if record.Path == "repo/compiler/runtimeobjecttrustgen/kernel_static_candidate_v4.go" {
			candidateSource = true
		}
	}
	if !candidateSource {
		t.Fatal("candidate constructor source is absent from the audited producer closure")
	}
	manifest, err := runtimeobjecttrust.ParseManifestV1(candidate.Bundle.LinuxManifestBytes)
	if err != nil {
		t.Fatal(err)
	}
	if len(manifest.Entries) != 4 || len(manifest.Sites) != len(frozen.Manifest.Sites) ||
		manifest.Entries[1].GeneratorVersion != 7 ||
		manifest.Entries[1].Profile != runtimeobjecttrust.ProfileKernelCombined ||
		manifest.Entries[1].RequirementBits&uint64(kernelStaticForbiddenActorBitsV4) != 0 {
		t.Fatal("candidate selected an unexpected role, profile, or Actor requirement")
	}
	for _, index := range []int{0, 2, 3} {
		if manifest.Entries[index] != frozen.Manifest.Entries[index] {
			t.Fatalf("frozen V1 entry %d changed", index)
		}
	}
	for _, index := range []int{0, 2, 3} {
		oldWire, err := tobj.MarshalObject(baseline[index].Object)
		if err != nil {
			t.Fatal(err)
		}
		newWire, err := tobj.MarshalObject(candidate.Bundle.Units[index].Object)
		if err != nil || !bytes.Equal(newWire, oldWire) {
			t.Fatalf("frozen V1 unit %d changed: %v", index, err)
		}
	}
	before := baseline[1].Object.Code
	after := candidate.Bundle.Units[1].Object.Code
	if len(before) != 278142 || len(after) != len(before) ||
		!bytes.Equal(before[:90], after[:90]) || !bytes.Equal(before[94:], after[94:]) ||
		!bytes.Equal(before[89:94], []byte{0xe8, 0xa4, 0x43, 0x03, 0x00}) ||
		!bytes.Equal(after[89:94], []byte{0xe8, 0x15, 0x8f, 0x03, 0x00}) {
		t.Fatal("candidate did not retain the exact one-field Kernel repair")
	}
	if got := 94 + int(int32(binary.LittleEndian.Uint32(after[90:94]))); got != 233331 {
		t.Fatalf("corrected Kernel trim target %d, want 233331", got)
	}
	oldEntry := frozen.Manifest.Entries[1]
	newEntry := manifest.Entries[1]
	if newEntry.CodeDigest != sha256.Sum256(after) ||
		oldEntry.CodeDigest == newEntry.CodeDigest ||
		oldEntry.DeclarationDigest == newEntry.DeclarationDigest ||
		newEntry.OrdinaryRelocDigest != oldEntry.OrdinaryRelocDigest ||
		newEntry.PrivilegedSiteDigest != oldEntry.PrivilegedSiteDigest {
		t.Fatal("manifest did not bind the corrected Code and unchanged relocation inventory")
	}
	if bytes.Equal(candidate.Bundle.LinuxManifestBytes, frozen.ManifestBytes) ||
		candidate.Bundle.GeneratorSourceDigest == ([32]byte{}) ||
		candidate.Bundle.LinuxManifest.ProducerSetDigest == frozen.Manifest.ProducerSetDigest {
		t.Fatal("candidate reused the selected V1 source or manifest identity")
	}
}

func cloneKernelStaticCandidateV4(
	t *testing.T,
	source KernelStaticCandidateBundleV4,
) KernelStaticCandidateBundleV4 {
	return KernelStaticCandidateBundleV4(
		cloneKernelStaticCandidateV3(t, KernelStaticCandidateBundleV3(source)),
	)
}

func TestKernelStaticCandidateV4RejectsSourceRootAndUnitSubstitutions(t *testing.T) {
	candidate, baseline, produced, frozen := kernelStaticCandidateInputsV4(t)
	unchanged := cloneKernelStaticCandidateV4(t, candidate)
	if err := validateKernelStaticCandidateV4(
		unchanged, candidate.Closure, baseline, produced, frozen,
	); err != nil {
		t.Fatalf("unchanged clone failed the unselected identity check: %v", err)
	}
	tests := []struct {
		name   string
		change func(*KernelStaticCandidateBundleV4)
	}{
		{
			"source-closure",
			func(c *KernelStaticCandidateBundleV4) { c.Closure.ProducerRecords[0].Digest[0] ^= 1 },
		},
		{
			"producer-record",
			func(c *KernelStaticCandidateBundleV4) { c.Bundle.ProducerRecords[0].Digest[0] ^= 1 },
		},
		{
			"linker-record",
			func(c *KernelStaticCandidateBundleV4) { c.Bundle.LinkerRecords[0].Digest[0] ^= 1 },
		},
		{
			"producer-domain",
			func(c *KernelStaticCandidateBundleV4) { c.Bundle.LinuxManifest.ProducerSetDigest[0] ^= 1 },
		},
		{"extra-root", func(c *KernelStaticCandidateBundleV4) {
			c.Bundle.ProducerSetDigests[runtimeobjecttrust.TargetWindowsX64] = [32]byte{1}
		}},
		{
			"v1-entry",
			func(c *KernelStaticCandidateBundleV4) { c.Bundle.LinuxManifest.Entries[2].CodeDigest[0] ^= 1 },
		},
		{"cross-profile", func(c *KernelStaticCandidateBundleV4) {
			c.Bundle.LinuxManifest.Entries[1].Profile = runtimeobjecttrust.ProfileStandalone
		}},
		{"declaration", func(c *KernelStaticCandidateBundleV4) { c.Bundle.DeclarationBytes[1][0] ^= 1 }},
		{"declaration-role", func(c *KernelStaticCandidateBundleV4) {
			c.Bundle.Declarations[1].Role = runtimeobjecttrust.RoleLifecycleCoordinator
		}},
		{
			"privileged-site",
			func(c *KernelStaticCandidateBundleV4) { c.Bundle.LinuxManifest.Sites[0].PatchOffset++ },
		},
		{"actor-requirement", func(c *KernelStaticCandidateBundleV4) {
			c.Bundle.Units[1].Object.RequirementProfile.Requirements |=
				tobj.ObjectRequirementOwnerActorTaskV1
		}},
		{"v8-suffix", func(c *KernelStaticCandidateBundleV4) {
			c.Bundle.Units[1].Object.Code = append(c.Bundle.Units[1].Object.Code, 0x90)
		}},
		{
			"extra-call-change",
			func(c *KernelStaticCandidateBundleV4) { c.Bundle.Units[1].Object.Code[213066] ^= 1 },
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			changed := cloneKernelStaticCandidateV4(t, candidate)
			test.change(&changed)
			if err := validateKernelStaticCandidateV4(
				changed,
				candidate.Closure,
				baseline,
				produced,
				frozen,
			); err == nil {
				t.Fatal("substituted candidate passed the unselected identity check")
			}
		})
	}
	if !reflect.DeepEqual(candidate.Bundle.Units, produced) {
		t.Fatal("mutations changed the retained original candidate")
	}
}

// This is the actual changed predecessor in the legacy V3 digest domain.
// It is not a positive V3 fixture. Each legacy mutation must produce an earlier
// refusal than its known V5 identity refusal. V4 mutations use a valid root.
func kernelStaticChangedPredecessorInputsV3(t *testing.T, root string) (
	KernelStaticCandidateBundleV3, []trustedunits.RuntimeTrustedUnitV1,
	[]trustedunits.RuntimeTrustedUnitV1, runtimeobjecttrust.EmbeddedBundleV1,
) {
	t.Helper()
	current, err := BuildKernelStaticCandidateBundleV4(root)
	if err != nil {
		t.Fatal(err)
	}
	provider, err := memrt.BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatal(err)
	}
	baseline, err := trustedunits.BuildRuntimeTrustedUnitsV1(provider)
	if err != nil {
		t.Fatal(err)
	}
	frozen, err := runtimeobjecttrust.EmbeddedBundleForTargetV1(runtimeobjecttrust.TargetLinuxX64)
	if err != nil {
		t.Fatal(err)
	}
	legacy := KernelStaticCandidateBundleV3(current)
	producer, generator, err := kernelStaticProducerDigestV3(legacy.Bundle.ProducerRecords)
	if err != nil {
		t.Fatal(err)
	}
	linker, err := kernelStaticLinkerDigestV3(legacy.Bundle.LinkerRecords)
	if err != nil {
		t.Fatal(err)
	}
	legacy.Bundle.ProducerSetDigests = map[runtimeobjecttrust.TargetIDV1][32]byte{
		runtimeobjecttrust.TargetLinuxX64: producer,
	}
	legacy.Bundle.GeneratorSourceDigest, legacy.Bundle.LinkerSourceDigest = generator, linker
	manifest, declarations, declarationBytes, err := buildLinuxManifestV1(
		legacy.Bundle, legacy.Bundle.Units,
	)
	if err != nil {
		t.Fatal(err)
	}
	legacy.Bundle.LinuxManifest,
		legacy.Bundle.Declarations,
		legacy.Bundle.DeclarationBytes = manifest, declarations, declarationBytes
	legacy.Bundle.LinuxManifestBytes, err = runtimeobjecttrust.MarshalManifestV1(manifest)
	if err != nil {
		t.Fatal(err)
	}
	produced := legacy.Bundle.Units
	if err := validateKernelStaticCandidateV3(
		legacy, legacy.Closure, baseline, produced, frozen,
	); err == nil ||
		err.Error() != "kernel static V3: V5 provider identity or closed targets changed" {
		t.Fatalf("frozen V3 changed-predecessor refusal = %v", err)
	}
	return legacy, baseline, produced, frozen
}
