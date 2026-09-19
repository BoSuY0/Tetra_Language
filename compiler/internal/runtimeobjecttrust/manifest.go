package runtimeobjecttrust

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"sort"
	"unicode/utf8"
)

const (
	ManifestHeaderBytesV1 = 192
	ManifestEntryBytesV1  = 448
	ManifestSiteBytesV1   = 112
	ObjectFormatIDV1      = 9
	HashAlgorithmSHA256V1 = 1

	maxManifestEntriesV1 = 4
	// The full Memory provider declares one privileged site per lifecycle
	// region load it makes, so the site capacity has to hold every region load
	// of both provider profiles beside the coordinator's per-field sites.
	maxManifestSitesV1 = 512

	// ManifestMaxBytesV1 is the capacity above expressed in wire bytes. It is
	// derived so the two can never disagree.
	ManifestMaxBytesV1 = ManifestHeaderBytesV1 +
		maxManifestEntriesV1*ManifestEntryBytesV1 +
		maxManifestSitesV1*ManifestSiteBytesV1
)

var manifestMagicV1 = [8]byte{'T', 'R', 'T', 'M', 'V', '1', 0, 0}

var ArchitectureContractDigestV1 = [32]byte{
	0x1f, 0x18, 0xf8, 0x35, 0x1d, 0x49, 0xe1, 0xc8,
	0x41, 0xca, 0xf6, 0x87, 0x0d, 0x60, 0x59, 0x01,
	0x36, 0x5b, 0x9e, 0xb2, 0x15, 0xa5, 0x02, 0x9f,
	0x9c, 0x69, 0x73, 0x07, 0x95, 0xd3, 0x93, 0x33,
}

var (
	LEATemplateDigestV1  = sha256.Sum256([]byte{0x4c, 0x8d, 0x1d, 0, 0, 0, 0})
	CallTemplateDigestV1 = sha256.Sum256([]byte{0xe8, 0, 0, 0, 0})
)

type TargetIDV1 uint32

const (
	TargetLinuxX64   TargetIDV1 = 1
	TargetMacOSX64   TargetIDV1 = 2
	TargetWindowsX64 TargetIDV1 = 3
	TargetWasm32WASI TargetIDV1 = 4
	TargetWasm32Web  TargetIDV1 = 5
)

type RoleV1 uint32

const (
	RoleMemrtProvider        RoleV1 = 1
	RoleLifecycleCoordinator RoleV1 = 2
)

type ProfileV1 uint32

const (
	ProfileStandalone     ProfileV1 = 1
	ProfileKernelCombined ProfileV1 = 2
)

type SourceSectionV1 uint32

const SourceSectionCodeV1 SourceSectionV1 = 1

type PatchKindV1 uint32

const (
	PatchX64LEAR11RIPRel32V1 PatchKindV1 = 1
	PatchX64CallRel32V1      PatchKindV1 = 2
)

type PrivilegedTargetKindV1 uint32

const (
	TargetLifecycleProfileV1        PrivilegedTargetKindV1 = 1
	TargetTeardownConfigurationV1   PrivilegedTargetKindV1 = 2
	TargetLifecycleAuthorityV1      PrivilegedTargetKindV1 = 3
	TargetLifecycleMutableV1        PrivilegedTargetKindV1 = 4
	TargetLifecycleEvidenceV1       PrivilegedTargetKindV1 = 5
	TargetTeardownPlanV1            PrivilegedTargetKindV1 = 6
	TargetPrivateFreezeHelperCodeV1 PrivilegedTargetKindV1 = 7
)

type RelocationFormulaV1 uint32

const FormulaSPlusAMinusPNextV1 RelocationFormulaV1 = 1

type AccessClassV1 uint32

const (
	AccessImmutableFieldReadV1      AccessClassV1 = 1
	AccessImmutableHashReadV1       AccessClassV1 = 2
	AccessAuthorityFieldAtomicV1    AccessClassV1 = 3
	AccessMutableBootstrapRWV1      AccessClassV1 = 4
	AccessMutableManifestRWV1       AccessClassV1 = 5
	AccessMutableManifestDigestRWV1 AccessClassV1 = 6
	AccessEvidenceRecordRWV1        AccessClassV1 = 7
	AccessPlanBuildRWV1             AccessClassV1 = 8
	AccessSealedContentHashReadV1   AccessClassV1 = 9
	AccessWholeVMAMprotectReadV1    AccessClassV1 = 10
	AccessFreezeTransactionCallV1   AccessClassV1 = 11
	AccessAuthorityRecordBaseV1     AccessClassV1 = 12
)

type ManifestV1 struct {
	Target                             TargetIDV1
	ToolchainContractDigest            [32]byte
	ArchitectureContractDigest         [32]byte
	ObjectContractRegistrySchemaDigest [32]byte
	ProducerSetDigest                  [32]byte
	Entries                            []ManifestEntryV1
	Sites                              []PrivilegedSiteV1
}

type ManifestEntryV1 struct {
	Role                      RoleV1
	Profile                   ProfileV1
	Target                    TargetIDV1
	Module                    string
	GeneratorVersion          uint32
	TransformVersion          uint32
	CodeBytes                 uint32
	RDataBytes                uint32
	DataBytes                 uint32
	ObjectTableImageBytes     uint32
	OrdinaryRelocCount        uint32
	PrivilegedSiteFirst       uint32
	PrivilegedSiteCount       uint32
	AllowedTargetCount        uint32
	RequirementBits           uint64
	PreinjectionWireBytes     uint64
	CanonicalRelocBytes       uint64
	CodeDigest                [32]byte
	RDataDigest               [32]byte
	DataDigest                [32]byte
	ObjectTableImageDigest    [32]byte
	OrdinaryRelocDigest       [32]byte
	PrivilegedSiteDigest      [32]byte
	PreinjectionWireDigest    [32]byte
	AllowedTargetSetDigest    [32]byte
	DeclarationDigest         [32]byte
	EvidenceStopSyscallOffset uint64
}

type PrivilegedSiteV1 struct {
	EntryIndex          uint32
	SiteOrdinal         uint32
	SourceSection       SourceSectionV1
	PatchKind           PatchKindV1
	InstructionOffset   uint64
	PatchOffset         uint64
	PatchWidth          uint32
	TargetKind          PrivilegedTargetKindV1
	TargetOffset        uint64
	Formula             RelocationFormulaV1
	InstructionBytes    uint32
	DisplacementOffset  uint32
	AccessClass         AccessClassV1
	AccessBytes         uint32
	InstructionTemplate [32]byte
}

type OrdinaryRelocationRowV1 struct {
	SourceSection    uint32
	Kind             uint32
	PatchOffset      uint64
	PatchWidth       uint32
	TargetNamespace  uint32
	TargetNameDigest [32]byte
	TargetOffset     uint64
}

type ClosedTargetV1 struct {
	Namespace      uint32
	RelocKindMask  uint32
	Name           string
	UseMask        uint32
	ContractDigest [32]byte
	CallABIDigest  [32]byte
}

type embeddedDeclarationRecordV1 struct {
	EntryIndex uint32
	Bytes      []byte
	Digest     [32]byte
}

func ModuleForRoleV1(role RoleV1) string {
	switch role {
	case RoleMemrtProvider:
		return "__memrt"
	case RoleLifecycleCoordinator:
		return "__tetra_lifecycle_coordinator"
	default:
		return ""
	}
}

func TargetNameV1(target TargetIDV1) string {
	switch target {
	case TargetLinuxX64:
		return "linux-x64"
	case TargetMacOSX64:
		return "macos-x64"
	case TargetWindowsX64:
		return "windows-x64"
	case TargetWasm32WASI:
		return "wasm32-wasi"
	case TargetWasm32Web:
		return "wasm32-web"
	default:
		return ""
	}
}

func ParseManifestV1(raw []byte) (ManifestV1, error) {
	if len(raw) < ManifestHeaderBytesV1 || len(raw) > ManifestMaxBytesV1 {
		return ManifestV1{}, malformedManifestV1(
			"manifest_bytes = %d, want %d..%d",
			len(raw), ManifestHeaderBytesV1, ManifestMaxBytesV1,
		)
	}
	if !bytes.Equal(raw[:8], manifestMagicV1[:]) {
		return ManifestV1{}, malformedManifestV1("magic mismatch")
	}
	if u32V1(raw, 8) != 1 {
		return ManifestV1{}, malformedManifestV1("abi = %d, want 1", u32V1(raw, 8))
	}
	if u32V1(raw, 12) != ManifestHeaderBytesV1 {
		return ManifestV1{}, malformedManifestV1("header_bytes mismatch")
	}
	manifestBytes := u32V1(raw, 16)
	entryCount := u32V1(raw, 20)
	siteCount := u32V1(raw, 28)
	if manifestBytes != uint32(len(raw)) {
		return ManifestV1{}, malformedManifestV1(
			"manifest_bytes = %d, actual %d", manifestBytes, len(raw),
		)
	}
	if entryCount > maxManifestEntriesV1 || siteCount > maxManifestSitesV1 {
		return ManifestV1{}, malformedManifestV1("entry or site count exceeds v1 limit")
	}
	if u32V1(raw, 24) != ManifestEntryBytesV1 ||
		u32V1(raw, 32) != ManifestSiteBytesV1 {
		return ManifestV1{}, malformedManifestV1("entry_bytes or site_bytes mismatch")
	}
	if u32V1(raw, 40) != ObjectFormatIDV1 ||
		u32V1(raw, 44) != HashAlgorithmSHA256V1 ||
		u32V1(raw, 48) != 0 || u32V1(raw, 52) != ManifestHeaderBytesV1 ||
		u32V1(raw, 56) != ManifestHeaderBytesV1+entryCount*ManifestEntryBytesV1 ||
		u32V1(raw, 60) != 0 {
		return ManifestV1{}, malformedManifestV1("fixed header or reserved field mismatch")
	}
	wantBytes := ManifestHeaderBytesV1 +
		int(entryCount)*ManifestEntryBytesV1 + int(siteCount)*ManifestSiteBytesV1
	if wantBytes != len(raw) {
		return ManifestV1{}, malformedManifestV1(
			"manifest_bytes formula = %d, actual %d", wantBytes, len(raw),
		)
	}
	manifest := ManifestV1{
		Target:                             TargetIDV1(u32V1(raw, 36)),
		ToolchainContractDigest:            digestV1(raw[64:96]),
		ArchitectureContractDigest:         digestV1(raw[96:128]),
		ObjectContractRegistrySchemaDigest: digestV1(raw[128:160]),
		ProducerSetDigest:                  digestV1(raw[160:192]),
		Entries:                            make([]ManifestEntryV1, entryCount),
		Sites:                              make([]PrivilegedSiteV1, siteCount),
	}
	for index := range manifest.Entries {
		offset := ManifestHeaderBytesV1 + index*ManifestEntryBytesV1
		entry, err := parseEntryV1(raw[offset : offset+ManifestEntryBytesV1])
		if err != nil {
			return ManifestV1{}, malformedManifestV1("entry %d: %v", index, err)
		}
		manifest.Entries[index] = entry
	}
	sitesOffset := ManifestHeaderBytesV1 + len(manifest.Entries)*ManifestEntryBytesV1
	for index := range manifest.Sites {
		offset := sitesOffset + index*ManifestSiteBytesV1
		site, err := parseSiteV1(raw[offset : offset+ManifestSiteBytesV1])
		if err != nil {
			return ManifestV1{}, malformedManifestV1("site %d: %v", index, err)
		}
		manifest.Sites[index] = site
	}
	if err := validateManifestV1(manifest); err != nil {
		return ManifestV1{}, err
	}
	return manifest, nil
}

func MarshalManifestV1(manifest ManifestV1) ([]byte, error) {
	manifest.Entries = append([]ManifestEntryV1(nil), manifest.Entries...)
	manifest.Sites = append([]PrivilegedSiteV1(nil), manifest.Sites...)
	if err := validateManifestV1(manifest); err != nil {
		return nil, err
	}
	manifestBytes := ManifestHeaderBytesV1 + len(manifest.Entries)*ManifestEntryBytesV1 +
		len(manifest.Sites)*ManifestSiteBytesV1
	raw := make([]byte, manifestBytes)
	copy(raw[:8], manifestMagicV1[:])
	put32V1(raw, 8, 1)
	put32V1(raw, 12, ManifestHeaderBytesV1)
	put32V1(raw, 16, uint32(manifestBytes))
	put32V1(raw, 20, uint32(len(manifest.Entries)))
	put32V1(raw, 24, ManifestEntryBytesV1)
	put32V1(raw, 28, uint32(len(manifest.Sites)))
	put32V1(raw, 32, ManifestSiteBytesV1)
	put32V1(raw, 36, uint32(manifest.Target))
	put32V1(raw, 40, ObjectFormatIDV1)
	put32V1(raw, 44, HashAlgorithmSHA256V1)
	put32V1(raw, 52, ManifestHeaderBytesV1)
	put32V1(
		raw, 56,
		uint32(ManifestHeaderBytesV1+len(manifest.Entries)*ManifestEntryBytesV1),
	)
	copy(raw[64:96], manifest.ToolchainContractDigest[:])
	copy(raw[96:128], manifest.ArchitectureContractDigest[:])
	copy(raw[128:160], manifest.ObjectContractRegistrySchemaDigest[:])
	copy(raw[160:192], manifest.ProducerSetDigest[:])
	for index, entry := range manifest.Entries {
		offset := ManifestHeaderBytesV1 + index*ManifestEntryBytesV1
		marshalEntryV1(raw[offset:offset+ManifestEntryBytesV1], entry)
	}
	sitesOffset := ManifestHeaderBytesV1 + len(manifest.Entries)*ManifestEntryBytesV1
	for index, site := range manifest.Sites {
		offset := sitesOffset + index*ManifestSiteBytesV1
		marshalSiteV1(raw[offset:offset+ManifestSiteBytesV1], site)
	}
	return raw, nil
}

func ManifestDigestV1(raw []byte) [32]byte {
	return sha256.Sum256(raw)
}

func OrdinaryRelocationDigestV1(rows []OrdinaryRelocationRowV1) [32]byte {
	preimage := make([]byte, 0, len("tetra.runtime-object.ordinary-relocs.v1\n")+4+len(rows)*64)
	preimage = append(preimage, "tetra.runtime-object.ordinary-relocs.v1\n"...)
	preimage = binary.LittleEndian.AppendUint32(preimage, uint32(len(rows)))
	for _, row := range rows {
		encoded := make([]byte, 64)
		put32V1(encoded, 0, row.SourceSection)
		put32V1(encoded, 4, row.Kind)
		put64V1(encoded, 8, row.PatchOffset)
		put32V1(encoded, 16, row.PatchWidth)
		put32V1(encoded, 20, row.TargetNamespace)
		copy(encoded[24:56], row.TargetNameDigest[:])
		put64V1(encoded, 56, row.TargetOffset)
		preimage = append(preimage, encoded...)
	}
	return sha256.Sum256(preimage)
}

func PrivilegedSiteDigestV1(sites []PrivilegedSiteV1) [32]byte {
	preimage := make(
		[]byte,
		0,
		len("tetra.runtime-object.privileged-sites.v1\n")+4+len(sites)*ManifestSiteBytesV1,
	)
	preimage = append(preimage, "tetra.runtime-object.privileged-sites.v1\n"...)
	preimage = binary.LittleEndian.AppendUint32(preimage, uint32(len(sites)))
	for _, site := range sites {
		encoded := make([]byte, ManifestSiteBytesV1)
		marshalSiteV1(encoded, site)
		preimage = append(preimage, encoded...)
	}
	return sha256.Sum256(preimage)
}

func ClosedTargetSetDigestV1(rows []ClosedTargetV1) [32]byte {
	preimage := make([]byte, 0, len("tetra.runtime-object.closed-targets.v1\n")+4+len(rows)*144)
	preimage = append(preimage, "tetra.runtime-object.closed-targets.v1\n"...)
	preimage = binary.LittleEndian.AppendUint32(preimage, uint32(len(rows)))
	for _, row := range rows {
		encoded := make([]byte, 144)
		put32V1(encoded, 0, row.Namespace)
		put32V1(encoded, 4, row.RelocKindMask)
		put32V1(encoded, 8, uint32(len(row.Name)))
		put32V1(encoded, 12, row.UseMask)
		copy(encoded[16:80], row.Name)
		copy(encoded[80:112], row.ContractDigest[:])
		copy(encoded[112:144], row.CallABIDigest[:])
		preimage = append(preimage, encoded...)
	}
	return sha256.Sum256(preimage)
}

func validateManifestV1(manifest ManifestV1) error {
	if TargetNameV1(manifest.Target) == "" {
		return malformedManifestV1("unknown target_id %d", manifest.Target)
	}
	for name, digest := range map[string][32]byte{
		"toolchain_contract_digest":              manifest.ToolchainContractDigest,
		"rtm_architecture_contract_digest":       manifest.ArchitectureContractDigest,
		"object_contract_registry_schema_digest": manifest.ObjectContractRegistrySchemaDigest,
		"producer_set_digest":                    manifest.ProducerSetDigest,
	} {
		if digest == ([32]byte{}) {
			return malformedManifestV1("%s is zero", name)
		}
	}
	if manifest.ArchitectureContractDigest != ArchitectureContractDigestV1 {
		return malformedManifestV1("rtm architecture contract digest mismatch")
	}
	if len(manifest.Entries) > maxManifestEntriesV1 || len(manifest.Sites) > maxManifestSitesV1 {
		return malformedManifestV1("entry or site count exceeds v1 limit")
	}
	if manifest.Target != TargetLinuxX64 {
		if len(manifest.Entries) != 0 || len(manifest.Sites) != 0 {
			return malformedManifestV1(
				"denial target %q must have zero entries and sites",
				TargetNameV1(manifest.Target),
			)
		}
		return nil
	}
	if len(manifest.Entries) != 4 {
		return malformedManifestV1("linux-x64 entry_count = %d, want 4", len(manifest.Entries))
	}
	if len(manifest.Sites) == 0 {
		return malformedManifestV1("linux-x64 site_count must be nonzero")
	}
	expectedRoles := [...]RoleV1{
		RoleMemrtProvider, RoleMemrtProvider,
		RoleLifecycleCoordinator, RoleLifecycleCoordinator,
	}
	expectedProfiles := [...]ProfileV1{
		ProfileStandalone, ProfileKernelCombined,
		ProfileStandalone, ProfileKernelCombined,
	}
	nextSite := uint32(0)
	for index, entry := range manifest.Entries {
		if entry.Role != expectedRoles[index] || entry.Profile != expectedProfiles[index] {
			return malformedManifestV1(
				"entry order %d = role/profile %d/%d, want %d/%d",
				index, entry.Role, entry.Profile,
				expectedRoles[index], expectedProfiles[index],
			)
		}
		if err := validateEntryV1(entry, manifest.Target); err != nil {
			return malformedManifestV1("entry %d: %v", index, err)
		}
		if entry.PrivilegedSiteFirst != nextSite {
			return malformedManifestV1("entry %d site partition is not gap-free", index)
		}
		nextSite += entry.PrivilegedSiteCount
		if nextSite > uint32(len(manifest.Sites)) {
			return malformedManifestV1("entry %d site partition exceeds manifest", index)
		}
		entrySites := manifest.Sites[entry.PrivilegedSiteFirst:nextSite]
		if entry.PrivilegedSiteDigest != PrivilegedSiteDigestV1(entrySites) {
			return malformedManifestV1("entry %d privileged site digest mismatch", index)
		}
		var previousPatchEnd uint64
		freezeCallCount := 0
		for siteOffset, site := range entrySites {
			if site.EntryIndex != uint32(index) {
				return malformedManifestV1("site entry index mismatch at entry %d", index)
			}
			if site.SiteOrdinal != uint32(siteOffset) {
				return malformedManifestV1("site ordinal mismatch at entry %d", index)
			}
			if err := validateSiteV1(site, entry); err != nil {
				return malformedManifestV1("entry %d site %d: %v", index, siteOffset, err)
			}
			if site.AccessClass == AccessFreezeTransactionCallV1 {
				freezeCallCount++
			}
			if siteOffset > 0 && site.PatchOffset < previousPatchEnd {
				return malformedManifestV1("entry %d sites overlap or descend", index)
			}
			previousPatchEnd = site.PatchOffset + uint64(site.PatchWidth)
		}
		if entry.Role == RoleMemrtProvider && freezeCallCount != 0 {
			return malformedManifestV1("entry %d provider has freeze-helper call", index)
		}
		if entry.Role == RoleLifecycleCoordinator && freezeCallCount != 1 {
			return malformedManifestV1(
				"entry %d coordinator freeze-helper call count = %d, want 1",
				index,
				freezeCallCount,
			)
		}
	}
	if nextSite != uint32(len(manifest.Sites)) {
		return malformedManifestV1("site partition does not cover global array")
	}
	return nil
}

func validateEntryV1(entry ManifestEntryV1, target TargetIDV1) error {
	if entry.Target != target || target != TargetLinuxX64 {
		return fmt.Errorf("target mismatch")
	}
	if entry.Module != ModuleForRoleV1(entry.Role) {
		return fmt.Errorf("module %q does not match role %d", entry.Module, entry.Role)
	}
	if !utf8.ValidString(entry.Module) || len(entry.Module) == 0 || len(entry.Module) > 63 ||
		bytes.IndexByte([]byte(entry.Module), 0) >= 0 {
		return fmt.Errorf("invalid module bytes")
	}
	if entry.Profile < ProfileStandalone || entry.Profile > ProfileKernelCombined {
		return fmt.Errorf("invalid profile %d", entry.Profile)
	}
	if entry.GeneratorVersion == 0 || entry.TransformVersion != 1 {
		return fmt.Errorf("invalid generator or transform version")
	}
	if entry.RequirementBits&^uint64((1<<18)-1) != 0 {
		return fmt.Errorf("unknown requirement bits")
	}
	if entry.CodeBytes == 0 || entry.CodeBytes > 32<<20 ||
		entry.RDataBytes > 16<<20 || entry.DataBytes > 16<<20 {
		return fmt.Errorf("section extent exceeds v1 bound")
	}
	if entry.ObjectTableImageBytes < 16 || entry.ObjectTableImageBytes > 2576 {
		return fmt.Errorf("object table image extent out of range")
	}
	if entry.OrdinaryRelocCount > 65536 ||
		entry.CanonicalRelocBytes != uint64(entry.OrdinaryRelocCount)*64 {
		return fmt.Errorf("canonical ordinary relocation extent mismatch")
	}
	if entry.PrivilegedSiteCount == 0 || entry.PrivilegedSiteCount > maxManifestSitesV1 ||
		entry.AllowedTargetCount > 64 {
		return fmt.Errorf("site or closed-target count out of range")
	}
	if entry.PreinjectionWireBytes == 0 || entry.PreinjectionWireBytes > 64<<20 {
		return fmt.Errorf("preinjection wire extent out of range")
	}
	for name, digest := range map[string][32]byte{
		"Code":            entry.CodeDigest,
		"RData":           entry.RDataDigest,
		"Data":            entry.DataDigest,
		"table":           entry.ObjectTableImageDigest,
		"ordinary reloc":  entry.OrdinaryRelocDigest,
		"privileged site": entry.PrivilegedSiteDigest,
		"wire":            entry.PreinjectionWireDigest,
		"closed target":   entry.AllowedTargetSetDigest,
		"declaration":     entry.DeclarationDigest,
	} {
		if digest == ([32]byte{}) {
			return fmt.Errorf("%s digest is zero", name)
		}
	}
	wantsStop := entry.Role == RoleLifecycleCoordinator &&
		entry.Profile == ProfileKernelCombined
	if wantsStop {
		if entry.EvidenceStopSyscallOffset == 0 ||
			entry.EvidenceStopSyscallOffset+2 > uint64(entry.CodeBytes) {
			return fmt.Errorf("combined coordinator stop syscall offset is invalid")
		}
	} else if entry.EvidenceStopSyscallOffset != 0 {
		return fmt.Errorf("unexpected stop syscall offset")
	}
	return nil
}

func validateSiteV1(site PrivilegedSiteV1, entry ManifestEntryV1) error {
	if site.SourceSection != SourceSectionCodeV1 ||
		site.PatchWidth != 4 || site.Formula != FormulaSPlusAMinusPNextV1 {
		return fmt.Errorf("source, patch width, or formula mismatch")
	}
	if site.InstructionOffset+uint64(site.InstructionBytes) > uint64(entry.CodeBytes) ||
		site.PatchOffset+uint64(site.PatchWidth) > uint64(entry.CodeBytes) {
		return fmt.Errorf("instruction or patch offset out of Code")
	}
	switch site.PatchKind {
	case PatchX64LEAR11RIPRel32V1:
		if site.InstructionBytes != 7 || site.DisplacementOffset != 3 ||
			site.PatchOffset != site.InstructionOffset+3 ||
			site.InstructionTemplate != LEATemplateDigestV1 ||
			site.AccessClass == AccessFreezeTransactionCallV1 {
			return fmt.Errorf("LEA instruction template mismatch")
		}
	case PatchX64CallRel32V1:
		if site.InstructionBytes != 5 || site.DisplacementOffset != 1 ||
			site.PatchOffset != site.InstructionOffset+1 ||
			site.InstructionTemplate != CallTemplateDigestV1 ||
			site.TargetKind != TargetPrivateFreezeHelperCodeV1 ||
			site.AccessClass != AccessFreezeTransactionCallV1 || site.AccessBytes != 0 {
			return fmt.Errorf("CALL instruction template mismatch")
		}
	default:
		return fmt.Errorf("unknown patch kind %d", site.PatchKind)
	}
	if site.TargetKind < TargetLifecycleProfileV1 ||
		site.TargetKind > TargetPrivateFreezeHelperCodeV1 {
		return fmt.Errorf("unknown privileged target %d", site.TargetKind)
	}
	if !validAccessTupleV1(site) {
		return fmt.Errorf(
			"invalid access tuple target=%d offset=%d class=%d bytes=%d",
			site.TargetKind, site.TargetOffset, site.AccessClass, site.AccessBytes,
		)
	}
	return nil
}

func validAccessTupleV1(site PrivilegedSiteV1) bool {
	offset, extent := site.TargetOffset, uint64(site.AccessBytes)
	switch site.AccessClass {
	case AccessImmutableFieldReadV1:
		if site.TargetKind == TargetLifecycleProfileV1 {
			return tupleInV1(offset, extent, profileFieldTuplesV1)
		}
		return site.TargetKind == TargetTeardownConfigurationV1 &&
			tupleInV1(offset, extent, configurationFieldTuplesV1)
	case AccessImmutableHashReadV1:
		return (site.TargetKind == TargetLifecycleProfileV1 && offset == 0 && extent == 256) ||
			(site.TargetKind == TargetTeardownConfigurationV1 && offset == 0 && extent == 512)
	case AccessAuthorityFieldAtomicV1:
		return site.TargetKind == TargetLifecycleAuthorityV1 &&
			tupleInV1(offset, extent, authorityFieldTuplesV1)
	case AccessAuthorityRecordBaseV1:
		// The Memory provider reaches the authority record through one base
		// register and base+displacement field accesses, so the site it
		// declares is the record itself rather than a single field. Only the
		// provider owns that shape; the coordinator still declares one site per
		// field it touches.
		return site.TargetKind == TargetLifecycleAuthorityV1 && offset == 0 &&
			extent == 256 && entryRoleForSiteV1(site.EntryIndex) == RoleMemrtProvider
	case AccessMutableBootstrapRWV1:
		return site.TargetKind == TargetLifecycleMutableV1 && offset == 0 && extent == 192
	case AccessMutableManifestRWV1:
		return site.TargetKind == TargetLifecycleMutableV1 && offset == 0 && extent == 160
	case AccessMutableManifestDigestRWV1:
		return site.TargetKind == TargetLifecycleMutableV1 && offset == 160 && extent == 32
	case AccessEvidenceRecordRWV1:
		if site.TargetKind != TargetLifecycleEvidenceV1 {
			return false
		}
		if entryRoleForSiteV1(site.EntryIndex) == RoleMemrtProvider {
			return offset == 0 && extent == 128
		}
		return (offset == 128 && extent == 832) || (offset == 960 && extent == 384)
	case AccessPlanBuildRWV1:
		return site.TargetKind == TargetTeardownPlanV1 && offset == 0 && extent == 525376 &&
			entryRoleForSiteV1(site.EntryIndex) == RoleMemrtProvider
	case AccessSealedContentHashReadV1:
		return (site.TargetKind == TargetLifecycleAuthorityV1 && offset == 0 && extent == 4096) ||
			(site.TargetKind == TargetLifecycleEvidenceV1 && offset == 0 && (extent == 1344 || extent == 4096)) ||
			(site.TargetKind == TargetTeardownPlanV1 && offset == 0 && (extent == 525376 || extent == 528384))
	case AccessWholeVMAMprotectReadV1:
		return (site.TargetKind == TargetLifecycleAuthorityV1 && offset == 0 && extent == 4096) ||
			(site.TargetKind == TargetLifecycleEvidenceV1 && offset == 0 && extent == 4096) ||
			(site.TargetKind == TargetTeardownPlanV1 && offset == 0 && extent == 528384)
	case AccessFreezeTransactionCallV1:
		return site.TargetKind == TargetPrivateFreezeHelperCodeV1 && extent == 0
	default:
		return false
	}
}

func entryRoleForSiteV1(entryIndex uint32) RoleV1 {
	if entryIndex < 2 {
		return RoleMemrtProvider
	}
	return RoleLifecycleCoordinator
}

type fieldTupleV1 struct {
	offset uint64
	bytes  uint64
}

func tupleInV1(offset, extent uint64, tuples []fieldTupleV1) bool {
	for _, tuple := range tuples {
		if tuple.offset == offset && tuple.bytes == extent {
			return true
		}
	}
	return false
}

var profileFieldTuplesV1 = []fieldTupleV1{
	{0, 4}, {4, 4}, {8, 4}, {12, 4}, {16, 32}, {48, 32}, {80, 32},
	{112, 32}, {144, 32}, {176, 32}, {208, 4}, {212, 4}, {216, 32}, {248, 8},
}

var configurationFieldTuplesV1 = []fieldTupleV1{
	{0, 4}, {4, 4}, {8, 4}, {12, 4}, {16, 32}, {48, 32}, {80, 32},
	{112, 32}, {144, 32}, {176, 32}, {208, 32}, {240, 32}, {272, 32},
	{304, 32}, {336, 32}, {368, 32}, {400, 32}, {432, 4}, {436, 4},
	{440, 4}, {444, 4}, {448, 4}, {452, 4}, {456, 4}, {460, 4},
	{464, 8}, {472, 8}, {480, 8}, {488, 8}, {496, 8}, {504, 8},
}

var authorityFieldTuplesV1 = []fieldTupleV1{
	{0, 8}, {192, 8}, {8, 8}, {16, 8}, {24, 4}, {28, 4}, {32, 8},
	{40, 8}, {48, 32}, {80, 32}, {112, 32}, {144, 32}, {176, 4},
	{180, 4}, {184, 4}, {188, 4}, {200, 4}, {204, 4}, {208, 8},
	{216, 4}, {220, 4}, {224, 8}, {232, 8}, {240, 4},
}

func parseEntryV1(raw []byte) (ManifestEntryV1, error) {
	if u32V1(raw, 12) != ObjectFormatIDV1 {
		return ManifestEntryV1{}, fmt.Errorf("object_format_id mismatch")
	}
	moduleBytes := u32V1(raw, 16)
	if moduleBytes == 0 || moduleBytes > 63 {
		return ManifestEntryV1{}, fmt.Errorf("module_name_bytes out of range")
	}
	if u32V1(raw, 28) != 0 {
		return ManifestEntryV1{}, fmt.Errorf("flags or reserved field is nonzero")
	}
	moduleField := raw[88:152]
	if !allZeroV1(moduleField[moduleBytes:]) {
		return ManifestEntryV1{}, fmt.Errorf("module padding is nonzero")
	}
	module := string(moduleField[:moduleBytes])
	return ManifestEntryV1{
		Role:                      RoleV1(u32V1(raw, 0)),
		Profile:                   ProfileV1(u32V1(raw, 4)),
		Target:                    TargetIDV1(u32V1(raw, 8)),
		Module:                    module,
		GeneratorVersion:          u32V1(raw, 20),
		TransformVersion:          u32V1(raw, 24),
		CodeBytes:                 u32V1(raw, 32),
		RDataBytes:                u32V1(raw, 36),
		DataBytes:                 u32V1(raw, 40),
		ObjectTableImageBytes:     u32V1(raw, 44),
		OrdinaryRelocCount:        u32V1(raw, 48),
		PrivilegedSiteFirst:       u32V1(raw, 52),
		PrivilegedSiteCount:       u32V1(raw, 56),
		AllowedTargetCount:        u32V1(raw, 60),
		RequirementBits:           u64V1(raw, 64),
		PreinjectionWireBytes:     u64V1(raw, 72),
		CanonicalRelocBytes:       u64V1(raw, 80),
		CodeDigest:                digestV1(raw[152:184]),
		RDataDigest:               digestV1(raw[184:216]),
		DataDigest:                digestV1(raw[216:248]),
		ObjectTableImageDigest:    digestV1(raw[248:280]),
		OrdinaryRelocDigest:       digestV1(raw[280:312]),
		PrivilegedSiteDigest:      digestV1(raw[312:344]),
		PreinjectionWireDigest:    digestV1(raw[344:376]),
		AllowedTargetSetDigest:    digestV1(raw[376:408]),
		DeclarationDigest:         digestV1(raw[408:440]),
		EvidenceStopSyscallOffset: u64V1(raw, 440),
	}, nil
}

func marshalEntryV1(raw []byte, entry ManifestEntryV1) {
	put32V1(raw, 0, uint32(entry.Role))
	put32V1(raw, 4, uint32(entry.Profile))
	put32V1(raw, 8, uint32(entry.Target))
	put32V1(raw, 12, ObjectFormatIDV1)
	put32V1(raw, 16, uint32(len(entry.Module)))
	put32V1(raw, 20, entry.GeneratorVersion)
	put32V1(raw, 24, entry.TransformVersion)
	put32V1(raw, 32, entry.CodeBytes)
	put32V1(raw, 36, entry.RDataBytes)
	put32V1(raw, 40, entry.DataBytes)
	put32V1(raw, 44, entry.ObjectTableImageBytes)
	put32V1(raw, 48, entry.OrdinaryRelocCount)
	put32V1(raw, 52, entry.PrivilegedSiteFirst)
	put32V1(raw, 56, entry.PrivilegedSiteCount)
	put32V1(raw, 60, entry.AllowedTargetCount)
	put64V1(raw, 64, entry.RequirementBits)
	put64V1(raw, 72, entry.PreinjectionWireBytes)
	put64V1(raw, 80, entry.CanonicalRelocBytes)
	copy(raw[88:152], entry.Module)
	copy(raw[152:184], entry.CodeDigest[:])
	copy(raw[184:216], entry.RDataDigest[:])
	copy(raw[216:248], entry.DataDigest[:])
	copy(raw[248:280], entry.ObjectTableImageDigest[:])
	copy(raw[280:312], entry.OrdinaryRelocDigest[:])
	copy(raw[312:344], entry.PrivilegedSiteDigest[:])
	copy(raw[344:376], entry.PreinjectionWireDigest[:])
	copy(raw[376:408], entry.AllowedTargetSetDigest[:])
	copy(raw[408:440], entry.DeclarationDigest[:])
	put64V1(raw, 440, entry.EvidenceStopSyscallOffset)
}

func parseSiteV1(raw []byte) (PrivilegedSiteV1, error) {
	if u32V1(raw, 64) != 0 || u64V1(raw, 104) != 0 {
		return PrivilegedSiteV1{}, fmt.Errorf("placeholder or reserved field is nonzero")
	}
	return PrivilegedSiteV1{
		EntryIndex:          u32V1(raw, 0),
		SiteOrdinal:         u32V1(raw, 4),
		SourceSection:       SourceSectionV1(u32V1(raw, 8)),
		PatchKind:           PatchKindV1(u32V1(raw, 12)),
		InstructionOffset:   u64V1(raw, 16),
		PatchOffset:         u64V1(raw, 24),
		PatchWidth:          u32V1(raw, 32),
		TargetKind:          PrivilegedTargetKindV1(u32V1(raw, 36)),
		TargetOffset:        u64V1(raw, 40),
		Formula:             RelocationFormulaV1(u32V1(raw, 48)),
		InstructionBytes:    u32V1(raw, 52),
		DisplacementOffset:  u32V1(raw, 56),
		AccessClass:         AccessClassV1(u32V1(raw, 60)),
		AccessBytes:         u32V1(raw, 68),
		InstructionTemplate: digestV1(raw[72:104]),
	}, nil
}

func marshalSiteV1(raw []byte, site PrivilegedSiteV1) {
	put32V1(raw, 0, site.EntryIndex)
	put32V1(raw, 4, site.SiteOrdinal)
	put32V1(raw, 8, uint32(site.SourceSection))
	put32V1(raw, 12, uint32(site.PatchKind))
	put64V1(raw, 16, site.InstructionOffset)
	put64V1(raw, 24, site.PatchOffset)
	put32V1(raw, 32, site.PatchWidth)
	put32V1(raw, 36, uint32(site.TargetKind))
	put64V1(raw, 40, site.TargetOffset)
	put32V1(raw, 48, uint32(site.Formula))
	put32V1(raw, 52, site.InstructionBytes)
	put32V1(raw, 56, site.DisplacementOffset)
	put32V1(raw, 60, uint32(site.AccessClass))
	put32V1(raw, 68, site.AccessBytes)
	copy(raw[72:104], site.InstructionTemplate[:])
}

func digestV1(raw []byte) [32]byte {
	var digest [32]byte
	copy(digest[:], raw)
	return digest
}

func allZeroV1(raw []byte) bool {
	for _, value := range raw {
		if value != 0 {
			return false
		}
	}
	return true
}

func malformedManifestV1(format string, arguments ...any) error {
	return fmt.Errorf("RTM1013 malformed_manifest: "+format, arguments...)
}

func u32V1(raw []byte, offset int) uint32 {
	return binary.LittleEndian.Uint32(raw[offset : offset+4])
}

func u64V1(raw []byte, offset int) uint64 {
	return binary.LittleEndian.Uint64(raw[offset : offset+8])
}

func put32V1(raw []byte, offset int, value uint32) {
	binary.LittleEndian.PutUint32(raw[offset:offset+4], value)
}

func put64V1(raw []byte, offset int, value uint64) {
	binary.LittleEndian.PutUint64(raw[offset:offset+8], value)
}

func canonicalClosedTargetsV1(rows []ClosedTargetV1) []ClosedTargetV1 {
	out := append([]ClosedTargetV1(nil), rows...)
	sort.Slice(out, func(i, j int) bool {
		if out[i].Namespace != out[j].Namespace {
			return out[i].Namespace < out[j].Namespace
		}
		if comparison := bytes.Compare([]byte(out[i].Name), []byte(out[j].Name)); comparison != 0 {
			return comparison < 0
		}
		if out[i].UseMask != out[j].UseMask {
			return out[i].UseMask < out[j].UseMask
		}
		return out[i].RelocKindMask < out[j].RelocKindMask
	})
	return out
}
