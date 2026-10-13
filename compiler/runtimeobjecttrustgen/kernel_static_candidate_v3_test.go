package runtimeobjecttrustgen

import (
	"bytes"
	"maps"
	"reflect"
	"slices"
	"testing"

	"tetra_language/compiler/internal/buildruntime/trustedunits"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeobjecttrust"
)

func kernelStaticCandidateInputsV3(t *testing.T) (
	KernelStaticCandidateBundleV3, []trustedunits.RuntimeTrustedUnitV1,
	[]trustedunits.RuntimeTrustedUnitV1, runtimeobjecttrust.EmbeddedBundleV1,
) {
	t.Helper()
	root := repositoryRootForGeneratorTest(t)
	standaloneStaticSourceViewTestV2(t, root)
	candidate, err := BuildKernelStaticCandidateBundleV3(root)
	if err == nil ||
		err.Error() != "kernel static candidate V5: predecessor unit 0 differs from frozen V1 wire" ||
		!reflect.DeepEqual(candidate, KernelStaticCandidateBundleV3{}) {
		t.Fatalf("frozen V3 changed-predecessor refusal = %v", err)
	}
	return kernelStaticChangedPredecessorInputsV3(t, root)
}

func TestKernelStaticCandidateV3BindsOnlyCorrectedNonActorKernelEntry(t *testing.T) {
	root := repositoryRootForGeneratorTest(t)
	standaloneStaticSourceViewTestV2(t, root)
	candidate, err := BuildKernelStaticCandidateBundleV3(root)
	if err == nil ||
		err.Error() != "kernel static candidate V5: predecessor unit 0 differs from frozen V1 wire" ||
		!reflect.DeepEqual(candidate, KernelStaticCandidateBundleV3{}) {
		t.Fatalf("frozen V3 changed-predecessor refusal = %v", err)
	}
}

func cloneKernelStaticCandidateV3(
	t *testing.T,
	source KernelStaticCandidateBundleV3,
) KernelStaticCandidateBundleV3 {
	t.Helper()
	clone := source
	clone.Bundle = source.Bundle
	clone.Bundle.Units = slices.Clone(source.Bundle.Units)
	for index := range clone.Bundle.Units {
		unit := &clone.Bundle.Units[index]
		unit.ClosedTargets = slices.Clone(unit.ClosedTargets)
		unit.Sites = slices.Clone(unit.Sites)
		if unit.Object == nil {
			continue
		}
		object := *unit.Object
		object.Code = bytes.Clone(object.Code)
		object.RData = bytes.Clone(object.RData)
		object.Data = bytes.Clone(object.Data)
		object.Symbols = slices.Clone(object.Symbols)
		object.Relocs = slices.Clone(object.Relocs)
		if object.RequirementProfile != nil {
			profile := *object.RequirementProfile
			profile.Rows = slices.Clone(profile.Rows)
			object.RequirementProfile = &profile
		}
		unit.Object = &object
	}
	clone.Bundle.ProducerRecords = slices.Clone(source.Bundle.ProducerRecords)
	clone.Bundle.LinkerRecords = slices.Clone(source.Bundle.LinkerRecords)
	clone.Bundle.ProducerSetDigests = maps.Clone(source.Bundle.ProducerSetDigests)
	clone.Bundle.LinuxManifest.Entries = slices.Clone(source.Bundle.LinuxManifest.Entries)
	clone.Bundle.LinuxManifest.Sites = slices.Clone(source.Bundle.LinuxManifest.Sites)
	clone.Bundle.LinuxManifestBytes = bytes.Clone(source.Bundle.LinuxManifestBytes)
	clone.Bundle.Declarations = slices.Clone(source.Bundle.Declarations)
	for index := range clone.Bundle.Declarations {
		declaration := &clone.Bundle.Declarations[index]
		declaration.ObjectTableImage = bytes.Clone(declaration.ObjectTableImage)
		declaration.ClosedTargets = slices.Clone(declaration.ClosedTargets)
	}
	clone.Bundle.DeclarationBytes = slices.Clone(source.Bundle.DeclarationBytes)
	for index := range clone.Bundle.DeclarationBytes {
		clone.Bundle.DeclarationBytes[index] = bytes.Clone(source.Bundle.DeclarationBytes[index])
	}
	clone.Bundle.DenialManifests = maps.Clone(source.Bundle.DenialManifests)
	for target, manifest := range clone.Bundle.DenialManifests {
		manifest.Entries = slices.Clone(manifest.Entries)
		manifest.Sites = slices.Clone(manifest.Sites)
		clone.Bundle.DenialManifests[target] = manifest
	}
	clone.Bundle.DenialManifestBytes = maps.Clone(source.Bundle.DenialManifestBytes)
	for target, raw := range clone.Bundle.DenialManifestBytes {
		clone.Bundle.DenialManifestBytes[target] = bytes.Clone(raw)
	}
	clone.Closure.ProducerRecords = slices.Clone(source.Closure.ProducerRecords)
	clone.Closure.LinkerRecords = slices.Clone(source.Closure.LinkerRecords)
	clone.Closure.ModuleRecords = slices.Clone(source.Closure.ModuleRecords)
	if !reflect.DeepEqual(clone, source) {
		t.Fatal("clone changed producer facts or nil/empty state")
	}
	return clone
}

func TestKernelStaticCandidateV3RejectsSourceRootAndUnitSubstitutions(t *testing.T) {
	candidate, baseline, produced, frozen := kernelStaticCandidateInputsV3(t)
	const predecessorRefusal = "kernel static V3: V5 provider identity or closed targets changed"
	unchanged := cloneKernelStaticCandidateV3(t, candidate)
	if err := validateKernelStaticCandidateV3(
		unchanged, candidate.Closure, baseline, produced, frozen,
	); err == nil || err.Error() != predecessorRefusal {
		t.Fatalf("unchanged clone refusal = %v, want %q", err, predecessorRefusal)
	}
	tests := []struct {
		name   string
		change func(*KernelStaticCandidateBundleV3)
	}{
		{
			"source-closure",
			func(c *KernelStaticCandidateBundleV3) { c.Closure.ProducerRecords[0].Digest[0] ^= 1 },
		},
		{
			"producer-record",
			func(c *KernelStaticCandidateBundleV3) { c.Bundle.ProducerRecords[0].Digest[0] ^= 1 },
		},
		{
			"linker-record",
			func(c *KernelStaticCandidateBundleV3) { c.Bundle.LinkerRecords[0].Digest[0] ^= 1 },
		},
		{
			"producer-domain",
			func(c *KernelStaticCandidateBundleV3) { c.Bundle.LinuxManifest.ProducerSetDigest[0] ^= 1 },
		},
		{"extra-root", func(c *KernelStaticCandidateBundleV3) {
			c.Bundle.ProducerSetDigests[runtimeobjecttrust.TargetWindowsX64] = [32]byte{1}
		}},
		{
			"v1-entry",
			func(c *KernelStaticCandidateBundleV3) { c.Bundle.LinuxManifest.Entries[2].CodeDigest[0] ^= 1 },
		},
		{"cross-profile", func(c *KernelStaticCandidateBundleV3) {
			c.Bundle.LinuxManifest.Entries[1].Profile = runtimeobjecttrust.ProfileStandalone
		}},
		{"declaration", func(c *KernelStaticCandidateBundleV3) { c.Bundle.DeclarationBytes[1][0] ^= 1 }},
		{"declaration-role", func(c *KernelStaticCandidateBundleV3) {
			c.Bundle.Declarations[1].Role = runtimeobjecttrust.RoleLifecycleCoordinator
		}},
		{
			"privileged-site",
			func(c *KernelStaticCandidateBundleV3) { c.Bundle.LinuxManifest.Sites[0].PatchOffset++ },
		},
		{"actor-requirement", func(c *KernelStaticCandidateBundleV3) {
			c.Bundle.Units[1].Object.RequirementProfile.Requirements |=
				tobj.ObjectRequirementOwnerActorTaskV1
		}},
		{"v6-suffix", func(c *KernelStaticCandidateBundleV3) {
			c.Bundle.Units[1].Object.Code = append(c.Bundle.Units[1].Object.Code, 0x90)
		}},
		{
			"extra-call-change",
			func(c *KernelStaticCandidateBundleV3) { c.Bundle.Units[1].Object.Code[211070] ^= 1 },
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			changed := cloneKernelStaticCandidateV3(t, candidate)
			test.change(&changed)
			err := validateKernelStaticCandidateV3(
				changed,
				candidate.Closure,
				baseline,
				produced,
				frozen,
			)
			if err == nil {
				t.Fatal("substituted candidate passed the unselected identity check")
			}
			if err.Error() == predecessorRefusal {
				t.Fatalf("mutation did not change the unmodified fixture's refusal: %v", err)
			}
		})
	}
	if !reflect.DeepEqual(candidate.Bundle.Units, produced) {
		t.Fatal("mutations changed the retained original candidate")
	}
}
