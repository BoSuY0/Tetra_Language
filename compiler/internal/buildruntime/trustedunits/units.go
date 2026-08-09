package trustedunits

import (
	"fmt"

	"tetra_language/compiler/internal/format/tobj"
)

const (
	RuntimeTrustedTargetLinuxX64V1 uint32 = 1

	RuntimeTrustedRoleProviderV1    uint32 = 1
	RuntimeTrustedRoleCoordinatorV1 uint32 = 2

	RuntimeTrustedProfileStandaloneV1     uint32 = 1
	RuntimeTrustedProfileKernelCombinedV1 uint32 = 2

	RuntimeTrustedPatchLEAR11V1 uint32 = 1
	RuntimeTrustedPatchCallV1   uint32 = 2
)

type RuntimeTrustedClosedTargetV1 struct {
	Namespace      uint32
	RelocKindMask  uint32
	Name           string
	UseMask        uint32
	ContractDigest [32]byte
	CallABIDigest  [32]byte
}

type RuntimeTrustedSiteV1 struct {
	SiteOrdinal        uint32
	PatchKind          uint32
	InstructionOffset  uint64
	PatchOffset        uint64
	PatchWidth         uint32
	TargetKind         uint32
	TargetOffset       uint64
	InstructionBytes   uint32
	DisplacementOffset uint32
	AccessClass        uint32
	AccessBytes        uint32
}

type RuntimeTrustedUnitV1 struct {
	Role                      uint32
	Profile                   uint32
	Target                    uint32
	GeneratorVersion          uint32
	Object                    *tobj.Object
	ClosedTargets             []RuntimeTrustedClosedTargetV1
	Sites                     []RuntimeTrustedSiteV1
	EvidenceStopSyscallOffset uint64
	FreezeHelperCodeOffset    uint64
}

// BuildRuntimeTrustedUnitsV1 emits the four finite, program-independent
// linux-x64 runtime units in canonical manifest order. It returns ordinary
// TOBJ values only; linkcore's unexported origin permit is still required to
// authenticate and place them.
func BuildRuntimeTrustedUnitsV1() ([]RuntimeTrustedUnitV1, error) {
	units := make([]RuntimeTrustedUnitV1, 0, 4)
	for _, role := range []uint32{RuntimeTrustedRoleProviderV1, RuntimeTrustedRoleCoordinatorV1} {
		for _, profile := range []uint32{
			RuntimeTrustedProfileStandaloneV1,
			RuntimeTrustedProfileKernelCombinedV1,
		} {
			unit, err := buildRuntimeTrustedUnitV1(role, profile)
			if err != nil {
				return nil, err
			}
			units = append(units, unit)
		}
	}
	return units, nil
}

func buildRuntimeTrustedUnitV1(role, profile uint32) (RuntimeTrustedUnitV1, error) {
	requirements, err := tobj.NewObjectRequirementProfileV1(
		"linux-x64",
		tobj.ObjectRequirementKernelMemrtV1,
	)
	if err != nil {
		return RuntimeTrustedUnitV1{}, err
	}
	unit := RuntimeTrustedUnitV1{
		Role: role, Profile: profile, Target: RuntimeTrustedTargetLinuxX64V1,
		GeneratorVersion: 1,
	}
	var code []byte
	sites := make([]RuntimeTrustedSiteV1, 0, 12)
	module, entryName := "", ""
	switch role {
	case RuntimeTrustedRoleProviderV1:
		module = "__memrt"
		entryName = "__rtm_memrt_provider_entry_v1"
		unit.FreezeHelperCodeOffset = 0
		appendRuntimeTrustedLEASiteV1(&code, &sites, 1, 0, 1, 4)
		appendRuntimeTrustedLEASiteV1(&code, &sites, 2, 0, 1, 4)
		appendRuntimeTrustedLEASiteV1(&code, &sites, 3, 0, 3, 8)
		appendRuntimeTrustedLEASiteV1(&code, &sites, 4, 0, 4, 192)
		appendRuntimeTrustedLEASiteV1(&code, &sites, 5, 0, 7, 128)
		appendRuntimeTrustedLEASiteV1(&code, &sites, 6, 0, 8, 525376)
		appendRuntimeTrustedLEASiteV1(&code, &sites, 6, 0, 9, 528384)
		appendRuntimeTrustedLEASiteV1(&code, &sites, 6, 0, 10, 528384)
	case RuntimeTrustedRoleCoordinatorV1:
		module = "__tetra_lifecycle_coordinator"
		entryName = "__rtm_lifecycle_coordinator_entry_v1"
		appendRuntimeTrustedCallSiteV1(&code, &sites, 0)
		appendRuntimeTrustedLEASiteV1(&code, &sites, 1, 0, 1, 4)
		appendRuntimeTrustedLEASiteV1(&code, &sites, 2, 0, 1, 4)
		appendRuntimeTrustedLEASiteV1(&code, &sites, 3, 192, 3, 8)
		appendRuntimeTrustedLEASiteV1(&code, &sites, 5, 128, 7, 832)
		appendRuntimeTrustedLEASiteV1(&code, &sites, 5, 960, 7, 384)
		appendRuntimeTrustedLEASiteV1(&code, &sites, 5, 0, 9, 4096)
		appendRuntimeTrustedLEASiteV1(&code, &sites, 5, 0, 10, 4096)
		appendRuntimeTrustedLEASiteV1(&code, &sites, 3, 0, 9, 4096)
		appendRuntimeTrustedLEASiteV1(&code, &sites, 3, 0, 10, 4096)
		if profile == RuntimeTrustedProfileKernelCombinedV1 {
			appendRuntimeEvidenceStopBlockV1(&code, &unit)
		}
	default:
		return RuntimeTrustedUnitV1{}, fmt.Errorf("runtime trusted unit v1: unknown role %d", role)
	}
	if profile != RuntimeTrustedProfileStandaloneV1 && profile != RuntimeTrustedProfileKernelCombinedV1 {
		return RuntimeTrustedUnitV1{}, fmt.Errorf("runtime trusted unit v1: unknown profile %d", profile)
	}
	code = append(code, 0x31, 0xc0, 0xc3) // xor eax,eax; ret
	unit.Sites = sites
	unit.Object = &tobj.Object{
		Target: "linux-x64", Module: module,
		CompilerVersion:    "tetra-runtime-trusted-unit-v1",
		RequirementProfile: &requirements,
		Code:               code,
		Symbols: []tobj.Symbol{{
			Name: entryName, Section: tobj.SymbolSectionCodeV1, Offset: 0,
		}},
	}
	if _, err := tobj.MarshalObject(unit.Object); err != nil {
		return RuntimeTrustedUnitV1{}, fmt.Errorf("runtime trusted unit v1: %w", err)
	}
	return unit, nil
}

func appendRuntimeTrustedLEASiteV1(
	code *[]byte,
	sites *[]RuntimeTrustedSiteV1,
	targetKind uint32,
	targetOffset uint64,
	accessClass uint32,
	accessBytes uint32,
) {
	instructionOffset := uint64(len(*code))
	*code = append(*code, 0x4c, 0x8d, 0x1d, 0, 0, 0, 0)
	*sites = append(*sites, RuntimeTrustedSiteV1{
		SiteOrdinal: uint32(len(*sites)), PatchKind: RuntimeTrustedPatchLEAR11V1,
		InstructionOffset: instructionOffset, PatchOffset: instructionOffset + 3,
		PatchWidth: 4, TargetKind: targetKind, TargetOffset: targetOffset,
		InstructionBytes: 7, DisplacementOffset: 3,
		AccessClass: accessClass, AccessBytes: accessBytes,
	})
	*code = append(*code, 0x4d, 0x31, 0xdb) // xor r11,r11: close the taint before the next site.
}

func appendRuntimeTrustedCallSiteV1(
	code *[]byte,
	sites *[]RuntimeTrustedSiteV1,
	targetOffset uint64,
) {
	instructionOffset := uint64(len(*code))
	*code = append(*code, 0xe8, 0, 0, 0, 0)
	*sites = append(*sites, RuntimeTrustedSiteV1{
		SiteOrdinal: uint32(len(*sites)), PatchKind: RuntimeTrustedPatchCallV1,
		InstructionOffset: instructionOffset, PatchOffset: instructionOffset + 1,
		PatchWidth: 4, TargetKind: 7, TargetOffset: targetOffset,
		InstructionBytes: 5, DisplacementOffset: 1,
		AccessClass: 11, AccessBytes: 0,
	})
}

func appendRuntimeEvidenceStopBlockV1(code *[]byte, unit *RuntimeTrustedUnitV1) {
	// getpid; keep main pid in edi.
	*code = append(*code, 0xb8, 39, 0, 0, 0, 0x0f, 0x05, 0x89, 0xc7)
	// gettid; keep the current (retained-main) tid in esi.
	*code = append(*code, 0xb8, 186, 0, 0, 0, 0x0f, 0x05, 0x89, 0xc6)
	// tgkill(main_pid, main_tid, SIGSTOP).
	*code = append(*code, 0xba, 19, 0, 0, 0, 0xb8, 234, 0, 0, 0)
	unit.EvidenceStopSyscallOffset = uint64(len(*code))
	*code = append(*code, 0x0f, 0x05)
}
