package runtimeobjecttrustgen

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"reflect"
	"slices"
	"tetra_language/compiler/driver/version"
	"tetra_language/compiler/ir/format/tobj"
	"tetra_language/compiler/runtime/buildruntime/memrt"
	"tetra_language/compiler/runtime/buildruntime/trustedunits"
	"tetra_language/compiler/runtime/runtimeabi"
	"tetra_language/compiler/runtime/runtimeobjecttrust"
)

// KernelStaticCandidateBundleV3 is an in-memory, unselected root candidate.
// It cannot be installed by this package. In particular, the V2 source view
// below is only a candidate input audit; a future V3 generator must bind its
// own command, output overlay, and publication workflow before selection.
type KernelStaticCandidateBundleV3 struct {
	Bundle  BundleV1
	Closure StandaloneStaticClosureV2
}

const kernelStaticForbiddenActorBitsV3 = tobj.ObjectRequirementTaskResultV1 |
	tobj.ObjectRequirementOwnerActorTaskV1 |
	tobj.ObjectRequirementRuntimeHandle3V1 |
	tobj.ObjectRequirementRuntimeHandle4V1 |
	tobj.ObjectRequirementRuntimeHandle5V1 |
	tobj.ObjectRequirementStructuredScopeV1 |
	tobj.ObjectRequirementActorEntryABIV1 |
	tobj.ObjectRequirementActorRuntimeIntegratedV1

// BuildKernelStaticCandidateBundleV3 constructs a finite RTM-V1-schema
// candidate from the actual audited source view and the full Memory producer.
// Entry 1 alone uses the V5 Kernel trim correction. Entries 0, 2, and 3 are
// the exact compiled V1 entries, including their declarations and sites.
func BuildKernelStaticCandidateBundleV3(root string) (KernelStaticCandidateBundleV3, error) {
	closure, err := CollectStandaloneStaticClosureV2(root)
	if err != nil {
		return KernelStaticCandidateBundleV3{}, err
	}
	producerRecords, err := standaloneStaticMergeRecordsV2(
		closure.ProducerRecords, closure.ModuleRecords, []SourceRecordV1{closure.BuildRecord},
	)
	if err != nil {
		return KernelStaticCandidateBundleV3{}, err
	}
	linkerRecords, err := standaloneStaticMergeRecordsV2(
		closure.LinkerRecords, closure.ModuleRecords, []SourceRecordV1{closure.BuildRecord},
	)
	if err != nil {
		return KernelStaticCandidateBundleV3{}, err
	}
	producerDigest, generatorDigest, err := kernelStaticProducerDigestV3(producerRecords)
	if err != nil {
		return KernelStaticCandidateBundleV3{}, err
	}
	linkerDigest, err := kernelStaticLinkerDigestV3(linkerRecords)
	if err != nil {
		return KernelStaticCandidateBundleV3{}, err
	}
	goDigest, err := currentGoDistributionDigestV1()
	if err != nil {
		return KernelStaticCandidateBundleV3{}, err
	}
	registryDigest, err := tobj.ParseContractDigest(
		"sha256:" + tobj.ObjectContractRegistrySchemaDigestV1,
	)
	if err != nil {
		return KernelStaticCandidateBundleV3{}, err
	}
	provider, err := memrt.BuildLinuxX64V2FullObject()
	if err != nil {
		return KernelStaticCandidateBundleV3{}, err
	}
	baseline, err := trustedunits.BuildRuntimeTrustedUnitsV1(provider)
	if err != nil {
		return KernelStaticCandidateBundleV3{}, err
	}
	units, err := trustedunits.BuildRuntimeTrustedUnitsKernelStaticCandidateV5(provider)
	if err != nil {
		return KernelStaticCandidateBundleV3{}, err
	}
	bundle := BundleV1{
		Units:           units,
		ProducerRecords: producerRecords,
		LinkerRecords:   linkerRecords,
		ProducerSetDigests: map[runtimeobjecttrust.TargetIDV1][32]byte{
			runtimeobjecttrust.TargetLinuxX64: producerDigest,
		},
		GeneratorSourceDigest: generatorDigest,
		LinkerSourceDigest:    linkerDigest,
		GoDistributionDigest:  goDigest,
		RegistrySchemaDigest:  registryDigest,
	}
	manifest, declarations, declarationBytes, err := buildLinuxManifestV1(bundle, units)
	if err != nil {
		return KernelStaticCandidateBundleV3{}, err
	}
	manifestBytes, err := runtimeobjecttrust.MarshalManifestV1(manifest)
	if err != nil {
		return KernelStaticCandidateBundleV3{}, err
	}
	if _, err := runtimeobjecttrust.ParseManifestV1(manifestBytes); err != nil {
		return KernelStaticCandidateBundleV3{}, err
	}
	bundle.LinuxManifest = manifest
	bundle.LinuxManifestBytes = manifestBytes
	bundle.Declarations = declarations
	bundle.DeclarationBytes = declarationBytes
	candidate := KernelStaticCandidateBundleV3{Bundle: bundle, Closure: closure}
	frozen, err := runtimeobjecttrust.EmbeddedBundleForTargetV1(runtimeobjecttrust.TargetLinuxX64)
	if err != nil {
		return KernelStaticCandidateBundleV3{}, err
	}
	if err := validateKernelStaticCandidateV3(
		candidate,
		closure,
		baseline,
		units,
		frozen,
	); err != nil {
		return KernelStaticCandidateBundleV3{}, err
	}
	return candidate, nil
}

func kernelStaticProducerDigestV3(records []SourceRecordV1) ([32]byte, [32]byte, error) {
	encoded, err := encodeSourceRecordsV1(records)
	if err != nil {
		return [32]byte{}, [32]byte{}, err
	}
	if len(encoded) > 32<<20 || len(version.CompilerVersion) == 0 ||
		len(version.CompilerVersion) > 127 {
		return [32]byte{}, [32]byte{}, fmt.Errorf("kernel static V3: producer preimage is invalid")
	}
	preimage := append([]byte("tetra.runtime-object.kernel-static.candidate.producer-set.v3\n"),
		binary.LittleEndian.AppendUint32(nil, uint32(runtimeobjecttrust.TargetLinuxX64))...)
	preimage = binary.LittleEndian.AppendUint32(preimage, 3)
	preimage = binary.LittleEndian.AppendUint16(preimage, uint16(len(version.CompilerVersion)))
	preimage = append(preimage, version.CompilerVersion...)
	preimage = binary.LittleEndian.AppendUint32(preimage, uint32(len(records)))
	preimage = append(preimage, encoded...)
	return sha256.Sum256(preimage), sha256.Sum256(encoded), nil
}

func kernelStaticLinkerDigestV3(records []SourceRecordV1) ([32]byte, error) {
	encoded, err := encodeSourceRecordsV1(records)
	if err != nil || len(encoded) > 32<<20 {
		return [32]byte{}, fmt.Errorf("kernel static V3: linker source preimage is invalid: %v", err)
	}
	return sha256.Sum256(
		append([]byte("tetra.runtime-object.kernel-static.candidate.linker-source.v3\n"), encoded...),
	), nil
}

// validateKernelStaticCandidateV3 checks the candidate against inputs already
// obtained from the audited collector, actual producers, and compiled V1 root.
// Passing it is not a permit, a selected root, or final-image validation.
func validateKernelStaticCandidateV3(
	candidate KernelStaticCandidateBundleV3,
	closure StandaloneStaticClosureV2,
	baseline, produced []trustedunits.RuntimeTrustedUnitV1,
	frozen runtimeobjecttrust.EmbeddedBundleV1,
) error {
	b := candidate.Bundle
	if !reflect.DeepEqual(candidate.Closure, closure) ||
		len(b.Units) != 4 || len(b.Declarations) != 4 || len(b.DeclarationBytes) != 4 ||
		len(b.LinuxManifest.Entries) != 4 || len(baseline) != 4 || len(produced) != 4 ||
		len(frozen.Manifest.Entries) != 4 || len(frozen.Declarations) != 4 ||
		!reflect.DeepEqual(b.Units, produced) {
		return fmt.Errorf("kernel static V3: source closure or four-role inventory changed")
	}
	producerRecords, err := standaloneStaticMergeRecordsV2(
		closure.ProducerRecords, closure.ModuleRecords, []SourceRecordV1{closure.BuildRecord},
	)
	if err != nil || !slices.Equal(b.ProducerRecords, producerRecords) {
		return fmt.Errorf("kernel static V3: producer source closure changed: %v", err)
	}
	linkerRecords, err := standaloneStaticMergeRecordsV2(
		closure.LinkerRecords, closure.ModuleRecords, []SourceRecordV1{closure.BuildRecord},
	)
	if err != nil || !slices.Equal(b.LinkerRecords, linkerRecords) {
		return fmt.Errorf("kernel static V3: linker source closure changed: %v", err)
	}
	producerDigest, generatorDigest, err := kernelStaticProducerDigestV3(producerRecords)
	if err != nil || b.ProducerSetDigests[runtimeobjecttrust.TargetLinuxX64] != producerDigest ||
		b.GeneratorSourceDigest != generatorDigest ||
		b.LinuxManifest.ProducerSetDigest != producerDigest {
		return fmt.Errorf("kernel static V3: producer digest changed: %v", err)
	}
	linkerDigest, err := kernelStaticLinkerDigestV3(linkerRecords)
	if err != nil || b.LinkerSourceDigest != linkerDigest {
		return fmt.Errorf("kernel static V3: linker digest changed: %v", err)
	}
	goDigest, err := currentGoDistributionDigestV1()
	if err != nil || b.GoDistributionDigest != goDigest {
		return fmt.Errorf("kernel static V3: Go distribution identity changed: %v", err)
	}
	registryDigest, err := tobj.ParseContractDigest(
		"sha256:" + tobj.ObjectContractRegistrySchemaDigestV1,
	)
	if err != nil || b.RegistrySchemaDigest != registryDigest ||
		len(b.ProducerSetDigests) != 1 || len(b.DenialManifests) != 0 ||
		len(b.DenialManifestBytes) != 0 {
		return fmt.Errorf("kernel static V3: registry or extra root changed: %v", err)
	}
	rebuilt, rebuiltDeclarations, rebuiltBytes, err := buildLinuxManifestV1(b, produced)
	if err != nil || !reflect.DeepEqual(rebuilt, b.LinuxManifest) ||
		!reflect.DeepEqual(rebuiltDeclarations, b.Declarations) ||
		!reflect.DeepEqual(rebuiltBytes, b.DeclarationBytes) {
		return fmt.Errorf("kernel static V3: manifest or declaration is not producer-derived: %v", err)
	}
	manifestBytes, err := runtimeobjecttrust.MarshalManifestV1(b.LinuxManifest)
	if err != nil || !bytes.Equal(manifestBytes, b.LinuxManifestBytes) {
		return fmt.Errorf("kernel static V3: manifest bytes changed: %v", err)
	}
	if b.LinuxManifest.Target != runtimeobjecttrust.TargetLinuxX64 ||
		!slices.Equal(b.LinuxManifest.Sites, frozen.Manifest.Sites) {
		return fmt.Errorf("kernel static V3: target or privileged sites changed")
	}
	for i := range b.Units {
		unit := b.Units[i]
		entry := b.LinuxManifest.Entries[i]
		if unit.Object == nil || unit.Object.RequirementProfile == nil ||
			unit.Object.RequirementProfile.Requirements&kernelStaticForbiddenActorBitsV3 != 0 ||
			entry.RequirementBits&uint64(kernelStaticForbiddenActorBitsV3) != 0 ||
			entry.Role != runtimeobjecttrust.RoleV1(1+i/2) ||
			entry.Profile != runtimeobjecttrust.ProfileV1(1+i%2) ||
			entry.Target != runtimeobjecttrust.TargetLinuxX64 {
			return fmt.Errorf("kernel static V3: role, profile, or non-Actor requirement changed at %d", i)
		}
		wire, err := tobj.MarshalObject(unit.Object)
		if err != nil || entry.PreinjectionWireDigest != sha256.Sum256(wire) {
			return fmt.Errorf("kernel static V3: unit wire changed at %d: %v", i, err)
		}
		if sha256.Sum256(b.DeclarationBytes[i]) != entry.DeclarationDigest {
			return fmt.Errorf("kernel static V3: declaration bytes changed at %d", i)
		}
		declRaw, err := runtimeobjecttrust.MarshalDeclarationV1(b.Declarations[i])
		if err != nil || !bytes.Equal(declRaw, b.DeclarationBytes[i]) {
			return fmt.Errorf("kernel static V3: declaration changed at %d: %v", i, err)
		}
		if i != 1 {
			oldWire, err := tobj.MarshalObject(baseline[i].Object)
			if err != nil || !bytes.Equal(wire, oldWire) || unit.GeneratorVersion != 1 ||
				entry != frozen.Manifest.Entries[i] {
				return fmt.Errorf("kernel static V3: frozen V1 role %d changed: %v", i, err)
			}
			oldDecl, err := runtimeobjecttrust.MarshalDeclarationV1(frozen.Declarations[i])
			if err != nil || !bytes.Equal(oldDecl, b.DeclarationBytes[i]) {
				return fmt.Errorf("kernel static V3: frozen V1 declaration %d changed: %v", i, err)
			}
			continue
		}
		if unit.GeneratorVersion != 5 || entry.GeneratorVersion != 5 ||
			entry.Profile != runtimeobjecttrust.ProfileKernelCombined ||
			entry.RequirementBits != frozen.Manifest.Entries[i].RequirementBits ||
			entry.PrivilegedSiteCount != frozen.Manifest.Entries[i].PrivilegedSiteCount ||
			entry.OrdinaryRelocDigest != frozen.Manifest.Entries[i].OrdinaryRelocDigest ||
			entry.AllowedTargetSetDigest != frozen.Manifest.Entries[i].AllowedTargetSetDigest {
			return fmt.Errorf("kernel static V3: V5 provider identity or closed targets changed")
		}
		oldDecl := b.Declarations[i]
		oldDecl.GeneratorVersion = 1
		oldRaw, err := runtimeobjecttrust.MarshalDeclarationV1(oldDecl)
		frozenRaw, frozenErr := runtimeobjecttrust.MarshalDeclarationV1(frozen.Declarations[i])
		if err != nil || frozenErr != nil || !bytes.Equal(oldRaw, frozenRaw) {
			return fmt.Errorf("kernel static V3: Kernel declaration changed beyond version")
		}
		original := baseline[i].Object.Code
		corrected := unit.Object.Code
		if len(original) != len(corrected) || len(original) < 94 ||
			!bytes.Equal(original[:90], corrected[:90]) ||
			!bytes.Equal(original[94:], corrected[94:]) ||
			!bytes.Equal(original[89:94], []byte{0xe8, 0x23, 0x38, 0x03, 0x00}) ||
			!bytes.Equal(corrected[89:94], []byte{0xe8, 0x94, 0x83, 0x03, 0x00}) {
			return fmt.Errorf("kernel static V3: Kernel Code differs outside one trim CALL field")
		}
		const trimTarget = 230386
		if 94+int(int32(binary.LittleEndian.Uint32(corrected[90:94]))) != trimTarget {
			return fmt.Errorf("kernel static V3: corrected trim CALL target changed")
		}
		var symbols int
		for _, symbol := range unit.Object.Symbols {
			if symbol.Name == runtimeabi.MemoryRuntimeTrimV2Symbol &&
				symbol.Section == tobj.SymbolSectionCodeV1 && int(symbol.Offset) == trimTarget {
				symbols++
			}
		}
		if symbols != 1 {
			return fmt.Errorf("kernel static V3: corrected trim target is not one Code symbol")
		}
		want := frozen.Manifest.Entries[i]
		want.GeneratorVersion = entry.GeneratorVersion
		want.CodeDigest = entry.CodeDigest
		want.PreinjectionWireBytes = entry.PreinjectionWireBytes
		want.PreinjectionWireDigest = entry.PreinjectionWireDigest
		want.DeclarationDigest = entry.DeclarationDigest
		if want != entry {
			return fmt.Errorf("kernel static V3: Kernel manifest entry changed beyond V5 correction")
		}
	}
	return nil
}

// KernelStaticCandidateBundleV4 is an in-memory, unselected root candidate.
// It cannot be installed by this package. In particular, the V2 source view
// below is only a candidate input audit; a future V4 generator must bind its
// own command, output overlay, and publication workflow before selection.
type KernelStaticCandidateBundleV4 struct {
	Bundle  BundleV1
	Closure StandaloneStaticClosureV2
}

const kernelStaticForbiddenActorBitsV4 = tobj.ObjectRequirementTaskResultV1 |
	tobj.ObjectRequirementOwnerActorTaskV1 |
	tobj.ObjectRequirementRuntimeHandle3V1 |
	tobj.ObjectRequirementRuntimeHandle4V1 |
	tobj.ObjectRequirementRuntimeHandle5V1 |
	tobj.ObjectRequirementStructuredScopeV1 |
	tobj.ObjectRequirementActorEntryABIV1 |
	tobj.ObjectRequirementActorRuntimeIntegratedV1

// BuildKernelStaticCandidateBundleV4 constructs a finite RTM-V1-schema
// candidate from the actual audited source view and the full Memory producer.
// Entry 1 alone uses the V7 Kernel trim correction. Entries 0, 2, and 3 are
// the exact compiled V1 entries, including their declarations and sites.
func BuildKernelStaticCandidateBundleV4(root string) (KernelStaticCandidateBundleV4, error) {
	closure, err := CollectStandaloneStaticClosureV2(root)
	if err != nil {
		return KernelStaticCandidateBundleV4{}, err
	}
	producerRecords, err := standaloneStaticMergeRecordsV2(
		closure.ProducerRecords, closure.ModuleRecords, []SourceRecordV1{closure.BuildRecord},
	)
	if err != nil {
		return KernelStaticCandidateBundleV4{}, err
	}
	linkerRecords, err := standaloneStaticMergeRecordsV2(
		closure.LinkerRecords, closure.ModuleRecords, []SourceRecordV1{closure.BuildRecord},
	)
	if err != nil {
		return KernelStaticCandidateBundleV4{}, err
	}
	producerDigest, generatorDigest, err := kernelStaticProducerDigestV4(producerRecords)
	if err != nil {
		return KernelStaticCandidateBundleV4{}, err
	}
	linkerDigest, err := kernelStaticLinkerDigestV4(linkerRecords)
	if err != nil {
		return KernelStaticCandidateBundleV4{}, err
	}
	goDigest, err := currentGoDistributionDigestV1()
	if err != nil {
		return KernelStaticCandidateBundleV4{}, err
	}
	registryDigest, err := tobj.ParseContractDigest(
		"sha256:" + tobj.ObjectContractRegistrySchemaDigestV1,
	)
	if err != nil {
		return KernelStaticCandidateBundleV4{}, err
	}
	provider, err := memrt.BuildLinuxX64V2FullObject()
	if err != nil {
		return KernelStaticCandidateBundleV4{}, err
	}
	baseline, err := trustedunits.BuildRuntimeTrustedUnitsV1(provider)
	if err != nil {
		return KernelStaticCandidateBundleV4{}, err
	}
	units, err := trustedunits.BuildRuntimeTrustedUnitsKernelStaticCandidateV7(provider)
	if err != nil {
		return KernelStaticCandidateBundleV4{}, err
	}
	bundle := BundleV1{
		Units:           units,
		ProducerRecords: producerRecords,
		LinkerRecords:   linkerRecords,
		ProducerSetDigests: map[runtimeobjecttrust.TargetIDV1][32]byte{
			runtimeobjecttrust.TargetLinuxX64: producerDigest,
		},
		GeneratorSourceDigest: generatorDigest,
		LinkerSourceDigest:    linkerDigest,
		GoDistributionDigest:  goDigest,
		RegistrySchemaDigest:  registryDigest,
	}
	manifest, declarations, declarationBytes, err := buildLinuxManifestV1(bundle, units)
	if err != nil {
		return KernelStaticCandidateBundleV4{}, err
	}
	manifestBytes, err := runtimeobjecttrust.MarshalManifestV1(manifest)
	if err != nil {
		return KernelStaticCandidateBundleV4{}, err
	}
	if _, err := runtimeobjecttrust.ParseManifestV1(manifestBytes); err != nil {
		return KernelStaticCandidateBundleV4{}, err
	}
	bundle.LinuxManifest = manifest
	bundle.LinuxManifestBytes = manifestBytes
	bundle.Declarations = declarations
	bundle.DeclarationBytes = declarationBytes
	candidate := KernelStaticCandidateBundleV4{Bundle: bundle, Closure: closure}
	frozen, err := runtimeobjecttrust.EmbeddedBundleForTargetV1(runtimeobjecttrust.TargetLinuxX64)
	if err != nil {
		return KernelStaticCandidateBundleV4{}, err
	}
	if err := validateKernelStaticCandidateV4(
		candidate,
		closure,
		baseline,
		units,
		frozen,
	); err != nil {
		return KernelStaticCandidateBundleV4{}, err
	}
	return candidate, nil
}

func kernelStaticProducerDigestV4(records []SourceRecordV1) ([32]byte, [32]byte, error) {
	encoded, err := encodeSourceRecordsV1(records)
	if err != nil {
		return [32]byte{}, [32]byte{}, err
	}
	if len(encoded) > 32<<20 || len(version.CompilerVersion) == 0 ||
		len(version.CompilerVersion) > 127 {
		return [32]byte{}, [32]byte{}, fmt.Errorf("kernel static V4: producer preimage is invalid")
	}
	preimage := append([]byte("tetra.runtime-object.kernel-static.candidate.producer-set.v4\n"),
		binary.LittleEndian.AppendUint32(nil, uint32(runtimeobjecttrust.TargetLinuxX64))...)
	preimage = binary.LittleEndian.AppendUint32(preimage, 4)
	preimage = binary.LittleEndian.AppendUint16(preimage, uint16(len(version.CompilerVersion)))
	preimage = append(preimage, version.CompilerVersion...)
	preimage = binary.LittleEndian.AppendUint32(preimage, uint32(len(records)))
	preimage = append(preimage, encoded...)
	return sha256.Sum256(preimage), sha256.Sum256(encoded), nil
}

func kernelStaticLinkerDigestV4(records []SourceRecordV1) ([32]byte, error) {
	encoded, err := encodeSourceRecordsV1(records)
	if err != nil || len(encoded) > 32<<20 {
		return [32]byte{}, fmt.Errorf("kernel static V4: linker source preimage is invalid: %v", err)
	}
	return sha256.Sum256(
		append([]byte("tetra.runtime-object.kernel-static.candidate.linker-source.v4\n"), encoded...),
	), nil
}

// validateKernelStaticCandidateV4 checks the candidate against inputs already
// obtained from the audited collector, actual producers, and compiled V1 root.
// Passing it is not a permit, a selected root, or final-image validation.
func validateKernelStaticCandidateV4(
	candidate KernelStaticCandidateBundleV4,
	closure StandaloneStaticClosureV2,
	baseline, produced []trustedunits.RuntimeTrustedUnitV1,
	frozen runtimeobjecttrust.EmbeddedBundleV1,
) error {
	b := candidate.Bundle
	if !reflect.DeepEqual(candidate.Closure, closure) ||
		len(b.Units) != 4 || len(b.Declarations) != 4 || len(b.DeclarationBytes) != 4 ||
		len(b.LinuxManifest.Entries) != 4 || len(baseline) != 4 || len(produced) != 4 ||
		len(frozen.Manifest.Entries) != 4 || len(frozen.Declarations) != 4 ||
		!reflect.DeepEqual(b.Units, produced) {
		return fmt.Errorf("kernel static V4: source closure or four-role inventory changed")
	}
	producerRecords, err := standaloneStaticMergeRecordsV2(
		closure.ProducerRecords, closure.ModuleRecords, []SourceRecordV1{closure.BuildRecord},
	)
	if err != nil || !slices.Equal(b.ProducerRecords, producerRecords) {
		return fmt.Errorf("kernel static V4: producer source closure changed: %v", err)
	}
	linkerRecords, err := standaloneStaticMergeRecordsV2(
		closure.LinkerRecords, closure.ModuleRecords, []SourceRecordV1{closure.BuildRecord},
	)
	if err != nil || !slices.Equal(b.LinkerRecords, linkerRecords) {
		return fmt.Errorf("kernel static V4: linker source closure changed: %v", err)
	}
	producerDigest, generatorDigest, err := kernelStaticProducerDigestV4(producerRecords)
	if err != nil || b.ProducerSetDigests[runtimeobjecttrust.TargetLinuxX64] != producerDigest ||
		b.GeneratorSourceDigest != generatorDigest ||
		b.LinuxManifest.ProducerSetDigest != producerDigest {
		return fmt.Errorf("kernel static V4: producer digest changed: %v", err)
	}
	linkerDigest, err := kernelStaticLinkerDigestV4(linkerRecords)
	if err != nil || b.LinkerSourceDigest != linkerDigest {
		return fmt.Errorf("kernel static V4: linker digest changed: %v", err)
	}
	goDigest, err := currentGoDistributionDigestV1()
	if err != nil || b.GoDistributionDigest != goDigest {
		return fmt.Errorf("kernel static V4: Go distribution identity changed: %v", err)
	}
	registryDigest, err := tobj.ParseContractDigest(
		"sha256:" + tobj.ObjectContractRegistrySchemaDigestV1,
	)
	if err != nil || b.RegistrySchemaDigest != registryDigest ||
		len(b.ProducerSetDigests) != 1 || len(b.DenialManifests) != 0 ||
		len(b.DenialManifestBytes) != 0 {
		return fmt.Errorf("kernel static V4: registry or extra root changed: %v", err)
	}
	rebuilt, rebuiltDeclarations, rebuiltBytes, err := buildLinuxManifestV1(b, produced)
	if err != nil || !reflect.DeepEqual(rebuilt, b.LinuxManifest) ||
		!reflect.DeepEqual(rebuiltDeclarations, b.Declarations) ||
		!reflect.DeepEqual(rebuiltBytes, b.DeclarationBytes) {
		return fmt.Errorf("kernel static V4: manifest or declaration is not producer-derived: %v", err)
	}
	manifestBytes, err := runtimeobjecttrust.MarshalManifestV1(b.LinuxManifest)
	if err != nil || !bytes.Equal(manifestBytes, b.LinuxManifestBytes) {
		return fmt.Errorf("kernel static V4: manifest bytes changed: %v", err)
	}
	if b.LinuxManifest.Target != runtimeobjecttrust.TargetLinuxX64 ||
		!slices.Equal(b.LinuxManifest.Sites, frozen.Manifest.Sites) {
		return fmt.Errorf("kernel static V4: target or privileged sites changed")
	}
	for i := range b.Units {
		unit := b.Units[i]
		entry := b.LinuxManifest.Entries[i]
		if unit.Object == nil || unit.Object.RequirementProfile == nil ||
			unit.Object.RequirementProfile.Requirements&kernelStaticForbiddenActorBitsV4 != 0 ||
			entry.RequirementBits&uint64(kernelStaticForbiddenActorBitsV4) != 0 ||
			entry.Role != runtimeobjecttrust.RoleV1(1+i/2) ||
			entry.Profile != runtimeobjecttrust.ProfileV1(1+i%2) ||
			entry.Target != runtimeobjecttrust.TargetLinuxX64 {
			return fmt.Errorf("kernel static V4: role, profile, or non-Actor requirement changed at %d", i)
		}
		wire, err := tobj.MarshalObject(unit.Object)
		if err != nil || entry.PreinjectionWireDigest != sha256.Sum256(wire) {
			return fmt.Errorf("kernel static V4: unit wire changed at %d: %v", i, err)
		}
		if sha256.Sum256(b.DeclarationBytes[i]) != entry.DeclarationDigest {
			return fmt.Errorf("kernel static V4: declaration bytes changed at %d", i)
		}
		declRaw, err := runtimeobjecttrust.MarshalDeclarationV1(b.Declarations[i])
		if err != nil || !bytes.Equal(declRaw, b.DeclarationBytes[i]) {
			return fmt.Errorf("kernel static V4: declaration changed at %d: %v", i, err)
		}
		if i != 1 {
			oldWire, err := tobj.MarshalObject(baseline[i].Object)
			if err != nil || !bytes.Equal(wire, oldWire) || unit.GeneratorVersion != 1 ||
				entry != frozen.Manifest.Entries[i] {
				return fmt.Errorf("kernel static V4: frozen V1 role %d changed: %v", i, err)
			}
			oldDecl, err := runtimeobjecttrust.MarshalDeclarationV1(frozen.Declarations[i])
			if err != nil || !bytes.Equal(oldDecl, b.DeclarationBytes[i]) {
				return fmt.Errorf("kernel static V4: frozen V1 declaration %d changed: %v", i, err)
			}
			continue
		}
		if unit.GeneratorVersion != 7 || entry.GeneratorVersion != 7 ||
			entry.Profile != runtimeobjecttrust.ProfileKernelCombined ||
			entry.RequirementBits != frozen.Manifest.Entries[i].RequirementBits ||
			entry.PrivilegedSiteCount != frozen.Manifest.Entries[i].PrivilegedSiteCount ||
			entry.OrdinaryRelocDigest != frozen.Manifest.Entries[i].OrdinaryRelocDigest ||
			entry.AllowedTargetSetDigest != frozen.Manifest.Entries[i].AllowedTargetSetDigest {
			return fmt.Errorf("kernel static V4: V7 provider identity or closed targets changed")
		}
		oldDecl := b.Declarations[i]
		oldDecl.GeneratorVersion = 1
		oldRaw, err := runtimeobjecttrust.MarshalDeclarationV1(oldDecl)
		frozenRaw, frozenErr := runtimeobjecttrust.MarshalDeclarationV1(frozen.Declarations[i])
		if err != nil || frozenErr != nil || !bytes.Equal(oldRaw, frozenRaw) {
			return fmt.Errorf("kernel static V4: Kernel declaration changed beyond version")
		}
		original := baseline[i].Object.Code
		corrected := unit.Object.Code
		if len(original) != len(corrected) || len(original) < 94 ||
			!bytes.Equal(original[:90], corrected[:90]) ||
			!bytes.Equal(original[94:], corrected[94:]) ||
			!bytes.Equal(original[89:94], []byte{0xe8, 0x4d, 0x4d, 0x03, 0x00}) ||
			!bytes.Equal(corrected[89:94], []byte{0xe8, 0xbe, 0x98, 0x03, 0x00}) {
			return fmt.Errorf("kernel static V4: Kernel Code differs outside one trim CALL field")
		}
		const trimTarget = 235804
		if 94+int(int32(binary.LittleEndian.Uint32(corrected[90:94]))) != trimTarget {
			return fmt.Errorf("kernel static V4: corrected trim CALL target changed")
		}
		var symbols int
		for _, symbol := range unit.Object.Symbols {
			if symbol.Name == runtimeabi.MemoryRuntimeTrimV2Symbol &&
				symbol.Section == tobj.SymbolSectionCodeV1 && int(symbol.Offset) == trimTarget {
				symbols++
			}
		}
		if symbols != 1 {
			return fmt.Errorf("kernel static V4: corrected trim target is not one Code symbol")
		}
		want := frozen.Manifest.Entries[i]
		want.GeneratorVersion = entry.GeneratorVersion
		want.CodeDigest = entry.CodeDigest
		want.PreinjectionWireBytes = entry.PreinjectionWireBytes
		want.PreinjectionWireDigest = entry.PreinjectionWireDigest
		want.DeclarationDigest = entry.DeclarationDigest
		if want != entry {
			return fmt.Errorf("kernel static V4: Kernel manifest entry changed beyond V7 correction")
		}
	}
	return nil
}
