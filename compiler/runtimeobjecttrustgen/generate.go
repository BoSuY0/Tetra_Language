package runtimeobjecttrustgen

import (
	"crypto/sha256"
	"fmt"

	"tetra_language/compiler/internal/buildruntime/memrt"
	buildruntime "tetra_language/compiler/internal/buildruntime/trustedunits"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeobjecttrust"
	"tetra_language/compiler/internal/version"
)

type BundleV1 struct {
	LinuxManifest      runtimeobjecttrust.ManifestV1
	LinuxManifestBytes []byte
	Declarations       []runtimeobjecttrust.RuntimeTrustDeclarationV1
	DeclarationBytes   [][]byte
	Units              []buildruntime.RuntimeTrustedUnitV1

	DenialManifests     map[runtimeobjecttrust.TargetIDV1]runtimeobjecttrust.ManifestV1
	DenialManifestBytes map[runtimeobjecttrust.TargetIDV1][]byte

	ProducerRecords       []SourceRecordV1
	LinkerRecords         []SourceRecordV1
	ProducerSetDigests    map[runtimeobjecttrust.TargetIDV1][32]byte
	GeneratorSourceDigest [32]byte
	LinkerSourceDigest    [32]byte
	GoDistributionDigest  [32]byte
	RegistrySchemaDigest  [32]byte
}

func BuildBundleV1(root string) (BundleV1, error) {
	producerRecords, err := collectSourceRecordsV1(
		root,
		"./compiler/runtimeobjecttrustgen",
		[]string{
			"compiler/cmd/generate-runtime-object-trust-manifest-internal/main.go",
			"docs/architecture/object_contract_digest_table_v1.md",
			"docs/architecture/runtime_object_trust_manifest_v1.md",
			"tools/cmd/generate-runtime-object-trust-manifest/main.go",
		},
	)
	if err != nil {
		return BundleV1{}, err
	}
	linkerRecords, err := linkerSourceRecordsV1(root)
	if err != nil {
		return BundleV1{}, err
	}
	linkerDigest, err := sourceClosureDigestV1(linkerRecords)
	if err != nil {
		return BundleV1{}, err
	}
	goDistributionDigest, err := currentGoDistributionDigestV1()
	if err != nil {
		return BundleV1{}, fmt.Errorf("runtime trust generator: Go distribution digest: %w", err)
	}
	registryDigest, err := tobj.ParseContractDigest(
		"sha256:" + tobj.ObjectContractRegistrySchemaDigestV1,
	)
	if err != nil {
		return BundleV1{}, fmt.Errorf("runtime trust generator: registry digest: %w", err)
	}
	bundle := BundleV1{
		DenialManifests: make(
			map[runtimeobjecttrust.TargetIDV1]runtimeobjecttrust.ManifestV1,
			4,
		),
		DenialManifestBytes:  make(map[runtimeobjecttrust.TargetIDV1][]byte, 4),
		ProducerRecords:      producerRecords,
		LinkerRecords:        linkerRecords,
		ProducerSetDigests:   make(map[runtimeobjecttrust.TargetIDV1][32]byte, 5),
		LinkerSourceDigest:   linkerDigest,
		GoDistributionDigest: goDistributionDigest,
		RegistrySchemaDigest: registryDigest,
	}
	for target := runtimeobjecttrust.TargetLinuxX64; target <= runtimeobjecttrust.TargetWasm32Web; target++ {
		producerDigest, sourceDigest, err := producerSetDigestV1(
			uint32(target),
			1,
			version.CompilerVersion,
			producerRecords,
		)
		if err != nil {
			return BundleV1{}, err
		}
		if target == runtimeobjecttrust.TargetLinuxX64 {
			bundle.GeneratorSourceDigest = sourceDigest
		}
		bundle.ProducerSetDigests[target] = producerDigest
	}
	provider, err := memrt.BuildLinuxX64V2FullObject()
	if err != nil {
		return BundleV1{}, fmt.Errorf("runtime trust generator: full Memory provider: %w", err)
	}
	units, err := buildruntime.BuildRuntimeTrustedUnitsV1(provider)
	if err != nil {
		return BundleV1{}, fmt.Errorf("runtime trust generator: trusted units: %w", err)
	}
	bundle.Units = units
	positive, declarations, declarationBytes, err := buildLinuxManifestV1(bundle, units)
	if err != nil {
		return BundleV1{}, err
	}
	positiveBytes, err := runtimeobjecttrust.MarshalManifestV1(positive)
	if err != nil {
		return BundleV1{}, err
	}
	if _, err := runtimeobjecttrust.ParseManifestV1(positiveBytes); err != nil {
		return BundleV1{}, err
	}
	bundle.LinuxManifest = positive
	bundle.LinuxManifestBytes = positiveBytes
	bundle.Declarations = declarations
	bundle.DeclarationBytes = declarationBytes
	for _, target := range []runtimeobjecttrust.TargetIDV1{
		runtimeobjecttrust.TargetMacOSX64,
		runtimeobjecttrust.TargetWindowsX64,
		runtimeobjecttrust.TargetWasm32WASI,
		runtimeobjecttrust.TargetWasm32Web,
	} {
		toolchainDigest, err := toolchainContractDigestV1(
			uint32(target),
			version.CompilerVersion,
			runtimeobjecttrust.ArchitectureContractDigestV1,
			registryDigest,
			bundle.ProducerSetDigests[target],
			linkerDigest,
			goDistributionDigest,
		)
		if err != nil {
			return BundleV1{}, err
		}
		manifest := runtimeobjecttrust.ManifestV1{
			Target:                             target,
			ToolchainContractDigest:            toolchainDigest,
			ArchitectureContractDigest:         runtimeobjecttrust.ArchitectureContractDigestV1,
			ObjectContractRegistrySchemaDigest: registryDigest,
			ProducerSetDigest:                  bundle.ProducerSetDigests[target],
		}
		raw, err := runtimeobjecttrust.MarshalManifestV1(manifest)
		if err != nil {
			return BundleV1{}, err
		}
		if _, err := runtimeobjecttrust.ParseManifestV1(raw); err != nil {
			return BundleV1{}, err
		}
		bundle.DenialManifests[target] = manifest
		bundle.DenialManifestBytes[target] = raw
	}
	return bundle, nil
}

func linkerSourceRecordsV1(root string) ([]SourceRecordV1, error) {
	return collectSourceRecordsV1(root, "./compiler/internal/linker", nil)
}

func buildLinuxManifestV1(
	bundle BundleV1,
	units []buildruntime.RuntimeTrustedUnitV1,
) (runtimeobjecttrust.ManifestV1, []runtimeobjecttrust.RuntimeTrustDeclarationV1, [][]byte, error) {
	if len(units) != 4 {
		return runtimeobjecttrust.ManifestV1{}, nil, nil, fmt.Errorf(
			"runtime trust generator: unit count %d, want 4",
			len(units),
		)
	}
	entries := make([]runtimeobjecttrust.ManifestEntryV1, len(units))
	declarations := make([]runtimeobjecttrust.RuntimeTrustDeclarationV1, len(units))
	declarationBytes := make([][]byte, len(units))
	var sites []runtimeobjecttrust.PrivilegedSiteV1
	for index, unit := range units {
		role := runtimeobjecttrust.RoleV1(unit.Role)
		profile := runtimeobjecttrust.ProfileV1(unit.Profile)
		target := runtimeobjecttrust.TargetIDV1(unit.Target)
		if unit.Object == nil || role != runtimeobjecttrust.RoleV1(1+index/2) ||
			profile != runtimeobjecttrust.ProfileV1(
				1+index%2,
			) || target != runtimeobjecttrust.TargetLinuxX64 {
			return runtimeobjecttrust.ManifestV1{}, nil, nil, fmt.Errorf(
				"runtime trust generator: unit %d canonical identity mismatch",
				index,
			)
		}
		wire, err := tobj.MarshalObject(unit.Object)
		if err != nil {
			return runtimeobjecttrust.ManifestV1{}, nil, nil, err
		}
		table, err := tobj.ObjectContractTableBytesV1(*unit.Object.RequirementProfile)
		if err != nil {
			return runtimeobjecttrust.ManifestV1{}, nil, nil, err
		}
		closedTargets := make([]runtimeobjecttrust.ClosedTargetV1, len(unit.ClosedTargets))
		for targetIndex, closed := range unit.ClosedTargets {
			closedTargets[targetIndex] = runtimeobjecttrust.ClosedTargetV1{
				Namespace: closed.Namespace, RelocKindMask: closed.RelocKindMask,
				Name: closed.Name, UseMask: closed.UseMask,
				ContractDigest: closed.ContractDigest, CallABIDigest: closed.CallABIDigest,
			}
		}
		declaration := runtimeobjecttrust.RuntimeTrustDeclarationV1{
			Role: role, Profile: profile, Target: target,
			GeneratorVersion: unit.GeneratorVersion,
			RequirementBits:  uint64(unit.Object.RequirementProfile.Requirements),
			ObjectTableImage: table,
			ClosedTargets:    closedTargets,
		}
		declarationRaw, err := runtimeobjecttrust.MarshalDeclarationV1(declaration)
		if err != nil {
			return runtimeobjecttrust.ManifestV1{}, nil, nil, err
		}
		declarations[index] = declaration
		declarationBytes[index] = declarationRaw
		entrySites := make([]runtimeobjecttrust.PrivilegedSiteV1, len(unit.Sites))
		for siteIndex, source := range unit.Sites {
			var template [32]byte
			switch source.PatchKind {
			case buildruntime.RuntimeTrustedPatchLEAR11V1:
				template = runtimeobjecttrust.LEATemplateDigestV1
			case buildruntime.RuntimeTrustedPatchCallV1:
				template = runtimeobjecttrust.CallTemplateDigestV1
			default:
				return runtimeobjecttrust.ManifestV1{}, nil, nil, fmt.Errorf(
					"runtime trust generator: unit %d site %d patch kind %d",
					index,
					siteIndex,
					source.PatchKind,
				)
			}
			entrySites[siteIndex] = runtimeobjecttrust.PrivilegedSiteV1{
				EntryIndex: uint32(index), SiteOrdinal: source.SiteOrdinal,
				SourceSection:     runtimeobjecttrust.SourceSectionCodeV1,
				PatchKind:         runtimeobjecttrust.PatchKindV1(source.PatchKind),
				InstructionOffset: source.InstructionOffset, PatchOffset: source.PatchOffset,
				PatchWidth:         source.PatchWidth,
				TargetKind:         runtimeobjecttrust.PrivilegedTargetKindV1(source.TargetKind),
				TargetOffset:       source.TargetOffset,
				Formula:            runtimeobjecttrust.FormulaSPlusAMinusPNextV1,
				InstructionBytes:   source.InstructionBytes,
				DisplacementOffset: source.DisplacementOffset,
				AccessClass:        runtimeobjecttrust.AccessClassV1(source.AccessClass),
				AccessBytes:        source.AccessBytes, InstructionTemplate: template,
			}
		}
		ordinaryRows, err := runtimeobjecttrust.CanonicalOrdinaryRelocationsV1(
			unit.Object,
			role,
			closedTargets,
		)
		if err != nil {
			return runtimeobjecttrust.ManifestV1{}, nil, nil, err
		}
		closedDigest, err := runtimeobjecttrust.ClosedTargetSetDigestCheckedV1(role, closedTargets)
		if err != nil {
			return runtimeobjecttrust.ManifestV1{}, nil, nil, err
		}
		entries[index] = runtimeobjecttrust.ManifestEntryV1{
			Role: role, Profile: profile, Target: target,
			Module: unit.Object.Module, GeneratorVersion: unit.GeneratorVersion,
			TransformVersion: 1,
			CodeBytes: uint32(
				len(unit.Object.Code),
			), RDataBytes: uint32(len(unit.Object.RData)),
			DataBytes: uint32(len(unit.Object.Data)), ObjectTableImageBytes: uint32(len(table)),
			OrdinaryRelocCount: uint32(len(ordinaryRows)), PrivilegedSiteFirst: uint32(len(sites)),
			PrivilegedSiteCount: uint32(
				len(entrySites),
			), AllowedTargetCount: uint32(len(closedTargets)),
			RequirementBits: uint64(unit.Object.RequirementProfile.Requirements),
			PreinjectionWireBytes: uint64(
				len(wire),
			), CanonicalRelocBytes: uint64(len(ordinaryRows) * 64),
			CodeDigest: sha256.Sum256(
				unit.Object.Code,
			), RDataDigest: sha256.Sum256(unit.Object.RData),
			DataDigest: sha256.Sum256(
				unit.Object.Data,
			), ObjectTableImageDigest: sha256.Sum256(table),
			OrdinaryRelocDigest:    runtimeobjecttrust.OrdinaryRelocationDigestV1(ordinaryRows),
			PrivilegedSiteDigest:   runtimeobjecttrust.PrivilegedSiteDigestV1(entrySites),
			PreinjectionWireDigest: sha256.Sum256(wire), AllowedTargetSetDigest: closedDigest,
			DeclarationDigest:         sha256.Sum256(declarationRaw),
			EvidenceStopSyscallOffset: unit.EvidenceStopSyscallOffset,
		}
		sites = append(sites, entrySites...)
	}
	toolchainDigest, err := toolchainContractDigestV1(
		uint32(runtimeobjecttrust.TargetLinuxX64),
		version.CompilerVersion,
		runtimeobjecttrust.ArchitectureContractDigestV1,
		bundle.RegistrySchemaDigest,
		bundle.ProducerSetDigests[runtimeobjecttrust.TargetLinuxX64],
		bundle.LinkerSourceDigest,
		bundle.GoDistributionDigest,
	)
	if err != nil {
		return runtimeobjecttrust.ManifestV1{}, nil, nil, err
	}
	manifest := runtimeobjecttrust.ManifestV1{
		Target:                             runtimeobjecttrust.TargetLinuxX64,
		ToolchainContractDigest:            toolchainDigest,
		ArchitectureContractDigest:         runtimeobjecttrust.ArchitectureContractDigestV1,
		ObjectContractRegistrySchemaDigest: bundle.RegistrySchemaDigest,
		ProducerSetDigest:                  bundle.ProducerSetDigests[runtimeobjecttrust.TargetLinuxX64],
		Entries:                            entries,
		Sites:                              sites,
	}
	return manifest, declarations, declarationBytes, nil
}
