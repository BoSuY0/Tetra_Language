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

// Privileged target kinds and access classes, mirroring the runtime object
// trust manifest vocabulary the linker validates these sites against.
const (
	runtimeTrustedTargetLifecycleProfileV1      uint32 = 1
	runtimeTrustedTargetTeardownConfigurationV1 uint32 = 2
	runtimeTrustedTargetLifecycleAuthorityV1    uint32 = 3
	runtimeTrustedTargetLifecycleMutableV1      uint32 = 4
	runtimeTrustedTargetLifecycleEvidenceV1     uint32 = 5
	runtimeTrustedTargetTeardownPlanV1          uint32 = 6

	runtimeTrustedAccessImmutableHashReadV1    uint32 = 2
	runtimeTrustedAccessAuthorityFieldAtomicV1 uint32 = 3
	runtimeTrustedAccessMutableBootstrapRWV1   uint32 = 4
	runtimeTrustedAccessEvidenceRecordRWV1     uint32 = 7
	runtimeTrustedAccessPlanBuildRWV1          uint32 = 8
	runtimeTrustedAccessWholeVMAMprotectReadV1 uint32 = 10
	runtimeTrustedAccessAuthorityRecordBaseV1  uint32 = 12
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
func BuildRuntimeTrustedUnitsV1(provider *tobj.Object) ([]RuntimeTrustedUnitV1, error) {
	if provider == nil {
		return nil, fmt.Errorf("runtime trusted unit v1: Memory provider is absent")
	}
	units := make([]RuntimeTrustedUnitV1, 0, 4)
	for _, role := range []uint32{RuntimeTrustedRoleProviderV1, RuntimeTrustedRoleCoordinatorV1} {
		for _, profile := range []uint32{
			RuntimeTrustedProfileStandaloneV1,
			RuntimeTrustedProfileKernelCombinedV1,
		} {
			unit, err := buildRuntimeTrustedUnitV1(role, profile, provider)
			if err != nil {
				return nil, err
			}
			units = append(units, unit)
		}
	}
	return units, nil
}

func buildRuntimeTrustedUnitV1(
	role, profile uint32,
	provider *tobj.Object,
) (RuntimeTrustedUnitV1, error) {
	return buildRuntimeTrustedUnitWithActorTaskV2(role, profile, provider, false)
}

// BuildRuntimeTrustedUnitsActorTaskV2 emits an explicit, program-independent
// KernelCombined successor pair. Generator version 2 identifies new producer
// Code; it does not change the closed RTM-v1 wire format or select these units.
// Its coordinator permits initialization against the four-owner profile but
// deliberately denies shutdown until the six Actor group receipts, mapping
// teardown and kind-32 joins have a native implementation and an authenticated
// linker route. It is not a usable Actor runtime pair yet.
func BuildRuntimeTrustedUnitsActorTaskV2(provider *tobj.Object) ([]RuntimeTrustedUnitV1, error) {
	if provider == nil {
		return nil, fmt.Errorf("Actor/Task runtime trusted unit: Memory provider is absent")
	}
	units := make([]RuntimeTrustedUnitV1, 0, 2)
	for _, role := range []uint32{RuntimeTrustedRoleProviderV1, RuntimeTrustedRoleCoordinatorV1} {
		unit, err := buildRuntimeTrustedUnitWithActorTaskV2(
			role, RuntimeTrustedProfileKernelCombinedV1, provider, true,
		)
		if err != nil {
			return nil, err
		}
		units = append(units, unit)
	}
	return units, nil
}

func buildRuntimeTrustedUnitWithActorTaskV2(
	role, profile uint32,
	provider *tobj.Object,
	actorTaskV2 bool,
) (RuntimeTrustedUnitV1, error) {
	if actorTaskV2 && profile != RuntimeTrustedProfileKernelCombinedV1 {
		return RuntimeTrustedUnitV1{}, fmt.Errorf("Actor/Task trusted unit requires KernelCombined")
	}
	requirementBits := tobj.ObjectRequirementKernelMemrtV1
	if actorTaskV2 {
		requirementBits |= tobj.ObjectRequirementOwnerActorTaskV1
	}
	requirements, err := tobj.NewObjectRequirementProfileV1(
		"linux-x64",
		requirementBits,
	)
	if err != nil {
		return RuntimeTrustedUnitV1{}, err
	}
	unit := RuntimeTrustedUnitV1{
		Role: role, Profile: profile, Target: RuntimeTrustedTargetLinuxX64V1,
		GeneratorVersion: 1,
	}
	if actorTaskV2 {
		unit.GeneratorVersion = 2
	}
	var code []byte
	var rdata []byte
	var data []byte
	var symbols []tobj.Symbol
	var relocs []tobj.Reloc
	var closedTargets []RuntimeTrustedClosedTargetV1
	sites := make([]RuntimeTrustedSiteV1, 0, 12)
	module, entryName := "", ""
	switch role {
	case RuntimeTrustedRoleProviderV1:
		module = "__memrt"
		entryName = "__rtm_memrt_provider_entry_v1"
		// The full Memory provider owns the freeze transaction. Its own
		// __tetra_memrt_freeze_teardown_plan_v5 is the private freeze helper the
		// coordinator calls, so this lane carries no second implementation.
		code, rdata, data, symbols, relocs, sites, closedTargets, err =
			buildRuntimeTrustedMemrtProviderWithActorTaskV2(
				profile,
				provider,
				nil,
				sites,
				nil,
				&requirements,
				&unit,
				actorTaskV2,
			)
		if err != nil {
			return RuntimeTrustedUnitV1{}, err
		}
	case RuntimeTrustedRoleCoordinatorV1:
		module = "__tetra_lifecycle_coordinator"
		entryName = "__rtm_lifecycle_coordinator_entry_v1"
		code, rdata, data, symbols, relocs, sites, closedTargets, err =
			buildRuntimeTrustedLifecycleCoordinatorWithActorTaskV2(
				profile, &requirements, &unit, actorTaskV2,
			)
		if err != nil {
			return RuntimeTrustedUnitV1{}, err
		}
	default:
		return RuntimeTrustedUnitV1{}, fmt.Errorf("runtime trusted unit v1: unknown role %d", role)
	}
	if profile != RuntimeTrustedProfileStandaloneV1 &&
		profile != RuntimeTrustedProfileKernelCombinedV1 {
		return RuntimeTrustedUnitV1{}, fmt.Errorf(
			"runtime trusted unit v1: unknown profile %d",
			profile,
		)
	}
	unit.Sites = sites
	unit.ClosedTargets = closedTargets
	if len(symbols) == 0 {
		symbols = []tobj.Symbol{{
			Name: entryName, Section: tobj.SymbolSectionCodeV1, Offset: 0,
		}}
	}
	unit.Object = &tobj.Object{
		Target: "linux-x64", Module: module,
		CompilerVersion:    "tetra-runtime-trusted-unit-v1",
		RequirementProfile: &requirements,
		Code:               code, RData: rdata, Data: data,
		Symbols: symbols, Relocs: relocs,
	}
	if actorTaskV2 {
		unit.Object.CompilerVersion = "tetra-runtime-trusted-unit-actor-task-v2"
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
