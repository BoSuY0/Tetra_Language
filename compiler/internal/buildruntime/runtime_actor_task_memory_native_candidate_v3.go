package buildruntime

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"reflect"
	"sort"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/buildruntime/execkernel"
	"tetra_language/compiler/internal/buildruntime/memrt"
	"tetra_language/compiler/internal/buildruntime/trustedunits"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

const (
	NativeOriginLocationTrustedV3                uint32 = 1
	NativeOriginLocationOrdinaryV3               uint32 = 2
	NativeOriginPatchMovAbs64V3                  uint32 = 1
	NativeOriginPatchLEARIPRel32V3               uint32 = 2
	NativeOriginPatchCallRel32V3                 uint32 = 3
	NativeOriginTargetEntryContinuationV3        uint32 = 1
	NativeOriginTargetSourceContinuationV3       uint32 = 2
	NativeOriginTargetCodeSymbolV3               uint32 = 3
	NativeOriginTargetDataSymbolV3               uint32 = 4
	NativeOriginEntryEnterV3                     uint32 = 1
	NativeOriginEntryBridgeV3                    uint32 = 2
	NativeOriginEntryCaptureV3                   uint32 = 3
	NativeOriginEntryChildrenV3                  uint32 = 4
	NativeOriginEntryBindV3                      uint32 = 5
	ActorChildrenInitializeNativeSymbolV3               = "__rtm_actor_children_initialize_native_v3"
	ActorChildrenCoordinatorSourceSymbolV3              = "__rtm_actor_children_coordinator_source_v3"
	ActorChildrenEntryExpectedReturnGateSymbolV3        = "__rtm_actor_children_entry_expected_" +
		"return_gate_v3"
	ActorRetainedNativeFatalMainSymbolV3 = "__rtm_actor_retained_native_fatal_main_v3"
)

const nativeOriginBindingContractPreimageV2 = "schema=tetra.runtime-object.native-origin-binding." +
	"successor.v2\n" +
	"target=linux-x64\ntransform_version=2\nselection=unselected\n" +
	"v1=preserved-component-not-successor-authority\ninputs=fixed-replayed-constructors-only\n" +
	"origin_table=finite-constructor-owned-no-caller-rows\n" +
	"patch_kinds=movabs-u64,lea-riprel-i32,call-rel32-i32\n" +
	"target_kinds=actual-entry-call-continuation,source-call-continuation,source-code-symbol,source-" +
	"data-symbol\n" +
	"placeholders=zero\npatches=once-private-output\n" +
	"overlap=forbidden-with-origin-ordinary-and-rtm-sites\n" +
	"arithmetic=checked-full-u64-and-signed-i32\n" +
	"call_origin=recorded-e8-and-exact-decoded-final-target\n" +
	"source_identity=full-wire-sections-table-declaration-sites-and-closure\n" +
	"final_code=all-changes-audited-all-other-bytes-identical\n" +
	"roles=unchanged\nsyscalls=unchanged\nrw_data=not-native-sealed\n" +
	"missing_proof=refuse\nadmission=absent\n"

func NativeOriginBindingContractDigestV2() [32]byte {
	return sha256.Sum256([]byte(nativeOriginBindingContractPreimageV2))
}

// These detached descriptors describe the finite source construction. They do
// not contain an address, a permit, a selected plan, or a patch operation.
type NativeOriginLocationV3 struct{ Kind, Index uint32 }

type NativeOriginSiteV3 struct {
	Source                 NativeOriginLocationV3
	InstructionOffset      uint32
	PatchOffset            uint32
	PatchKind              uint32
	InstructionTemplate    []byte
	TargetKind             uint32
	Target                 NativeOriginLocationV3
	TargetSymbol           string
	TargetAddend           uint32
	EntryContinuation      uint32
	ContinuationCallOffset uint32
	Callee                 NativeOriginLocationV3
	CalleeSymbol           string
}

// The ordinary inventory is fixed. Kernel keeps its authentic RuntimeGlobal,
// retained-main, deadline and reactor Data. Original full Memory is a separate
// exclusion/requirements input, never an ordinary duplicate provider object.
const (
	actorNativeKernelCoreObjectV3 uint32 = iota
	actorNativeKernelNativeIOObjectV3
	actorNativeRuntimeOwnerObjectV3
	actorNativeChildrenCoordinatorObjectV3
	actorNativeChild01ObjectV3
	actorNativeChild02ObjectV3
	actorNativeChild03ObjectV3
	actorNativeChild04ObjectV3
	actorNativeChild05ObjectV3
	actorNativeChild06ObjectV3
	actorNativeRetainedMainObjectV3
	actorNativeReactorObjectV3
	actorNativeTerminalObjectV3
	actorNativeDeadlineOwnerObjectV3
	actorNativeImageResourceObjectV3
	actorNativeMaintenanceObjectV3
	actorNativeOrdinaryCountV3
)

// The authentic maintenance constructor has two source-owned21-byte root
// loads. Three real entry CALLs share its typed binder. This complete record
// describes the pre-authentication semantic-equivalent source transform.
type ActorNativeMaintenanceRootTransformSiteV3 struct {
	InstructionOffset, DisplacementOffset     uint32
	SourceInstruction, TransformedInstruction [21]byte
	TargetSymbol                              string
}

// RuntimeActorTaskMemoryNativeCandidateV3 can be created only by the fixed
// constructor below. Every accessor replays the entire source construction and
// returns an alias-broken copy. No caller object, site list, target map, source
// address, full generation, or provenance assertion is accepted.
type RuntimeActorTaskMemoryNativeCandidateV3 struct {
	identity                      *runtimeabi.ActorTaskMemoryIdentityCatalogV2
	bindings                      *runtimeabi.MemoryActorChildBindingCatalogV2
	identityDigest, bindingDigest [32]byte
	fullWire                      []byte
	fragmentWires                 [][]byte
	sourceWires                   [][]byte
	objectWires                   [][]byte
	units                         []trustedunits.RuntimeTrustedUnitV1
	sites                         []NativeOriginSiteV3
	maintenanceRoots              []ActorNativeMaintenanceRootTransformSiteV3
	constructorDigest             [32]byte
}

func BuildRuntimeActorTaskMemoryNativeCandidateV3(
	identity *runtimeabi.ActorTaskMemoryIdentityCatalogV2,
	bindings *runtimeabi.MemoryActorChildBindingCatalogV2,
) (*RuntimeActorTaskMemoryNativeCandidateV3, error) {
	return buildRuntimeActorTaskMemoryNativeCandidateV3(identity, bindings)
}

func (candidate *RuntimeActorTaskMemoryNativeCandidateV3) VerifyV3() error {
	if candidate == nil {
		return fmt.Errorf("Actor native candidate v3: absent")
	}
	want, err := buildRuntimeActorTaskMemoryNativeCandidateV3(candidate.identity, candidate.bindings)
	if err != nil {
		return err
	}
	if candidate.identityDigest != want.identityDigest ||
		candidate.bindingDigest != want.bindingDigest ||
		!bytes.Equal(candidate.fullWire, want.fullWire) ||
		!reflect.DeepEqual(candidate.fragmentWires, want.fragmentWires) ||
		!reflect.DeepEqual(candidate.sourceWires, want.sourceWires) ||
		!reflect.DeepEqual(candidate.objectWires, want.objectWires) ||
		!reflect.DeepEqual(candidate.units, want.units) ||
		!reflect.DeepEqual(candidate.sites, want.sites) ||
		!reflect.DeepEqual(candidate.maintenanceRoots, want.maintenanceRoots) ||
		candidate.constructorDigest != want.constructorDigest {
		return fmt.Errorf("Actor native candidate v3: complete source replay changed")
	}
	return nil
}

func (
	candidate *RuntimeActorTaskMemoryNativeCandidateV3,
) OriginalFullMemoryV3() (*tobj.Object, error) {
	if err := candidate.VerifyV3(); err != nil {
		return nil, err
	}
	return tobj.ParseObject(append([]byte(nil), candidate.fullWire...))
}

func (candidate *RuntimeActorTaskMemoryNativeCandidateV3) ObjectsV3() ([]*tobj.Object, error) {
	if err := candidate.VerifyV3(); err != nil {
		return nil, err
	}
	return actorNativeParseWiresV3(candidate.objectWires)
}

func (
	candidate *RuntimeActorTaskMemoryNativeCandidateV3,
) SourceObjectsV3() ([]*tobj.Object, error) {
	if err := candidate.VerifyV3(); err != nil {
		return nil, err
	}
	return actorNativeParseWiresV3(candidate.sourceWires)
}

func (
	candidate *RuntimeActorTaskMemoryNativeCandidateV3,
) TrustedUnitsV3() ([]trustedunits.RuntimeTrustedUnitV1, error) {
	if err := candidate.VerifyV3(); err != nil {
		return nil, err
	}
	return actorNativeCloneUnitsV3(candidate.units)
}

func (
	candidate *RuntimeActorTaskMemoryNativeCandidateV3,
) NativeOriginSitesV3() ([]NativeOriginSiteV3, error) {
	if err := candidate.VerifyV3(); err != nil {
		return nil, err
	}
	return actorNativeCopySitesV3(candidate.sites), nil
}

func (
	candidate *RuntimeActorTaskMemoryNativeCandidateV3,
) MaintenanceRootTransformSitesV3() ([]ActorNativeMaintenanceRootTransformSiteV3, error) {
	if err := candidate.VerifyV3(); err != nil {
		return nil, err
	}
	return append([]ActorNativeMaintenanceRootTransformSiteV3(nil), candidate.maintenanceRoots...), nil
}

// This digest includes the actual Memory fragment source wires as well as the
// source/placement wires, units and sites. It is ordinary replay-bound data.
// Only the generator root and private linker invocation can issue authority.
func (candidate *RuntimeActorTaskMemoryNativeCandidateV3) ConstructorDigestV3() ([32]byte, error) {
	if err := candidate.VerifyV3(); err != nil {
		return [32]byte{}, err
	}
	return candidate.constructorDigest, nil
}

// ReplayedV3 returns a fresh opaque construction. A detached object or site
// report cannot be used to create this value.
func (
	candidate *RuntimeActorTaskMemoryNativeCandidateV3,
) ReplayedV3() (*RuntimeActorTaskMemoryNativeCandidateV3, error) {
	if err := candidate.VerifyV3(); err != nil {
		return nil, err
	}
	return buildRuntimeActorTaskMemoryNativeCandidateV3(candidate.identity, candidate.bindings)
}

// This is descriptive stack geometry from the fixed source constructor. It
// does not attest to a stack pointer or authorize an incoming native CALL.
type ActorChildrenCoordinatorReactorStartSiteV3 struct {
	Source                                                      NativeOriginLocationV3
	CallInstructionOffset, CallDisplacementOffset, ReturnOffset uint32
	CoordinatorStackBytes, RetainedFrameDelta                   uint32
	ReturnSymbol, CalleeSymbol                                  string
}

// Scalar observations from the actual fixed coordinator emitter. They name
// existing E8 fields and the real committed-phase CAS. They grant no origin or
// runtime state and accept no caller object, phase, pointer, or offset list.
type ActorChildrenCoordinatorProtocolSiteV3 struct {
	Source                             NativeOriginLocationV3
	Prepare06CallDisplacementOffset    uint32
	StartCallDisplacementOffset        uint32
	Finalize06CallDisplacementOffset   uint32
	CommitCallDisplacementOffset       uint32
	CommittedPhaseInstructionOffset    uint32
	ReaderBindCallDisplacementOffset   uint32
	StartupDrainCallDisplacementOffset uint32
	StartupJoinCallDisplacementOffset  uint32
	FailureReturnEpilogueOffset        uint32
	FatalStatusInstructionOffset       uint32
	FatalReturnJumpDisplacementOffset  uint32
	AbortCallDisplacementOffsets       [6]uint32
}

func ActorChildrenCoordinatorProtocolSitesV3(
	identity *runtimeabi.ActorTaskMemoryIdentityCatalogV2,
	bindings *runtimeabi.MemoryActorChildBindingCatalogV2,
) (ActorChildrenCoordinatorProtocolSiteV3, error) {
	_, site, err := buildActorChildrenCoordinatorWithSitesNativeV3(identity, bindings)
	return site, err
}

func (
	candidate *RuntimeActorTaskMemoryNativeCandidateV3,
) ChildrenCoordinatorReactorStartV3() (ActorChildrenCoordinatorReactorStartSiteV3, error) {
	if err := candidate.VerifyV3(); err != nil {
		return ActorChildrenCoordinatorReactorStartSiteV3{}, err
	}
	object, err := tobj.ParseObject(candidate.sourceWires[actorNativeChildrenCoordinatorObjectV3])
	if err != nil {
		return ActorChildrenCoordinatorReactorStartSiteV3{}, err
	}
	if !bytes.HasPrefix(object.Code, []byte{0x55, 0x53, 0x41, 0x54, 0x41, 0x55, 0x41, 0x56, 0xfc}) {
		return ActorChildrenCoordinatorReactorStartSiteV3{}, fmt.Errorf(
			"Actor native candidate v3: coordinator stack constructor changed",
		)
	}
	returned, err := actorNativeUniqueSymbolV3(
		object,
		"__rtm_actor_reactor_start_return_v3",
		tobj.SymbolSectionCodeV1,
	)
	if err != nil {
		return ActorChildrenCoordinatorReactorStartSiteV3{}, err
	}
	if returned.Offset < 5 {
		return ActorChildrenCoordinatorReactorStartSiteV3{}, fmt.Errorf(
			"Actor native candidate v3: reactor return lacks its source CALL",
		)
	}
	field := returned.Offset - 4
	matches := 0
	for _, relocation := range object.Relocs {
		if relocation.Kind == tobj.RelocCallRel32 && relocation.At == field &&
			relocation.Name == "__tetra_actor_reactor_fd_owner_start_candidate_v3" &&
			relocation.Addend == 0 {
			matches++
		}
	}
	if matches != 1 {
		return ActorChildrenCoordinatorReactorStartSiteV3{}, fmt.Errorf(
			"Actor native candidate v3: reactor source CALL changed",
		)
	}
	if _, _, err := actorNativeTemplateV3(
		object.Code,
		field,
		NativeOriginPatchCallRel32V3,
	); err != nil {
		return ActorChildrenCoordinatorReactorStartSiteV3{}, err
	}
	return ActorChildrenCoordinatorReactorStartSiteV3{
		Source:                 NativeOriginLocationV3{2, actorNativeChildrenCoordinatorObjectV3},
		CallInstructionOffset:  field - 1,
		CallDisplacementOffset: field,
		ReturnOffset:           returned.Offset,
		CoordinatorStackBytes:  40,
		RetainedFrameDelta:     48,
		ReturnSymbol:           returned.Name,
		CalleeSymbol:           "__tetra_actor_reactor_fd_owner_start_candidate_v3",
	}, nil
}

func actorNativeParseWiresV3(wires [][]byte) ([]*tobj.Object, error) {
	objects := make([]*tobj.Object, len(wires))
	for index, wire := range wires {
		object, err := tobj.ParseObject(append([]byte(nil), wire...))
		if err != nil {
			return nil, err
		}
		objects[index] = object
	}
	return objects, nil
}

func actorNativeCloneUnitsV3(
	units []trustedunits.RuntimeTrustedUnitV1,
) ([]trustedunits.RuntimeTrustedUnitV1, error) {
	copyUnits := make([]trustedunits.RuntimeTrustedUnitV1, len(units))
	for index, unit := range units {
		wire, err := tobj.MarshalObject(unit.Object)
		if err != nil {
			return nil, err
		}
		unit.Object, err = tobj.ParseObject(wire)
		if err != nil {
			return nil, err
		}
		unit.Sites = append([]trustedunits.RuntimeTrustedSiteV1(nil), unit.Sites...)
		unit.ClosedTargets = append(
			[]trustedunits.RuntimeTrustedClosedTargetV1(nil),
			unit.ClosedTargets...)
		copyUnits[index] = unit
	}
	return copyUnits, nil
}

func actorNativeCopySitesV3(sites []NativeOriginSiteV3) []NativeOriginSiteV3 {
	copySites := append([]NativeOriginSiteV3(nil), sites...)
	for index := range copySites {
		copySites[index].InstructionTemplate = append([]byte(nil), sites[index].InstructionTemplate...)
	}
	return copySites
}

func actorNativeCatalogsV3(identity *runtimeabi.ActorTaskMemoryIdentityCatalogV2,
	bindings *runtimeabi.MemoryActorChildBindingCatalogV2) ([32]byte, error) {
	if err := identity.VerifyV2(); err != nil {
		return [32]byte{}, err
	}
	if err := bindings.VerifyV2(); err != nil {
		return [32]byte{}, err
	}
	for kind :=
		runtimeabi.MemoryActorChildSidecarV1; kind <= runtimeabi.MemoryActorChildDeadlineV1; kind++ {
		binding, found := bindings.BindingV2(kind)
		parent, exists := runtimeabi.MemoryActorChildDescriptorForKindV1(kind)
		if !found || !exists || binding.ParentDescriptor != parent ||
			binding.IdentityCatalogDigest != identity.DigestV2() ||
			binding.Source.SuccessorDigest == ([32]byte{}) {
			return [32]byte{}, fmt.Errorf(
				"Actor native candidate v3: exact approved six-binding join absent",
			)
		}
	}
	leaf, found := identity.LeafV2(runtimeabi.ActorTaskMemoryIntegratedV2)
	if !found || leaf.SuccessorDigest == ([32]byte{}) {
		return [32]byte{}, fmt.Errorf("Actor native candidate v3: IntegratedV2 absent")
	}
	return leaf.SuccessorDigest, nil
}

func buildRuntimeActorTaskMemoryNativeCandidateV3(
	identity *runtimeabi.ActorTaskMemoryIdentityCatalogV2,
	bindings *runtimeabi.MemoryActorChildBindingCatalogV2,
) (*RuntimeActorTaskMemoryNativeCandidateV3, error) {
	if _, err := actorNativeCatalogsV3(identity, bindings); err != nil {
		return nil, err
	}
	full, err := memrt.BuildLinuxX64V2FullObject()
	if err != nil {
		return nil, err
	}
	base, err := trustedunits.BuildActorTaskMemoryNativeProviderBaseV3(full)
	if err != nil {
		return nil, err
	}
	baseline, err := trustedunits.BuildRuntimeTrustedUnitsV1(full)
	if err != nil {
		return nil, err
	}
	if len(baseline) != 4 {
		return nil, fmt.Errorf("Actor native candidate v3: four original role units absent")
	}
	child, err := memrt.BuildLinuxX64ActorChildNativeCandidateV2(identity, bindings)
	if err != nil {
		return nil, err
	}
	owner, err := memrt.BuildLinuxX64ActorOwnerNativeCandidateV2(identity, bindings)
	if err != nil {
		return nil, err
	}
	stack, err := memrt.BuildLinuxX64KernelNormalStackCloneOwnerCandidateV2(identity, bindings)
	if err != nil {
		return nil, err
	}
	witness, err := trustedunits.BuildActorLifecycleWitnessNativeCandidateV3()
	if err != nil {
		return nil, err
	}
	coordinator, err := witness.SourceUnitV3()
	if err != nil {
		return nil, err
	}
	kernel, err := execkernel.BuildLinuxX64ObjectsV1(nil)
	if err != nil {
		return nil, err
	}
	if len(kernel) != 2 {
		return nil, fmt.Errorf("Actor native candidate v3: exact empty-registry Kernel pair absent")
	}
	runtimeOwner, err := trustedunits.BuildActorRuntimeOwnerNativeSuccessorV3(identity)
	if err != nil {
		return nil, err
	}
	childrenCoordinator, err := buildActorChildrenCoordinatorNativeV3(identity, bindings)
	if err != nil {
		return nil, err
	}
	actorSources, err := trustedunits.BuildActorTaskChildSourcesNativeCandidateV3(identity, bindings)
	if err != nil {
		return nil, err
	}
	if len(actorSources) != 4 {
		return nil, fmt.Errorf("Actor native candidate v3: source01..04 absent")
	}
	kernelScope, err := trustedunits.BuildActorKernelScopeSourceSuccessorV3(identity, bindings)
	if err != nil {
		return nil, err
	}
	deadline, err := execkernel.BuildActorDeadlineSourceNativeCandidateV3(identity, bindings)
	if err != nil {
		return nil, err
	}
	deadlineObject, err := deadline.ObjectV3()
	if err != nil {
		return nil, err
	}
	retained, err := execkernel.BuildActorRetainedMainOwnerCandidateV2(identity, bindings)
	if err != nil {
		return nil, err
	}
	retainedObject, err := retained.ObjectV2()
	if err != nil {
		return nil, err
	}
	reactor, err := execkernel.BuildActorReactorFDOwnerNativeCandidateV3()
	if err != nil {
		return nil, err
	}
	terminal, err := trustedunits.BuildActorTaskTerminalProducerCandidateV3(identity, bindings)
	if err != nil {
		return nil, err
	}
	deadlineOwner, err := execkernel.BuildActorDeadlineInternalOwnerNativeCandidateV2(identity)
	if err != nil {
		return nil, err
	}
	if err := execkernel.ValidateActorDeadlineInternalOwnerNativeCandidateV2(
		deadlineOwner,
		identity,
	); err != nil {
		return nil, err
	}
	deadlineOwnerObject, err := deadlineOwner.ObjectV2()
	if err != nil {
		return nil, err
	}
	imageResource, err := BuildActorTaskMemoryRuntimeImageResourceSourceV3()
	if err != nil {
		return nil, err
	}
	imageResourceObject, err := imageResource.ObjectV3()
	if err != nil {
		return nil, err
	}
	maintenance, err := memrt.BuildLinuxX64MaintenanceObject()
	if err != nil {
		return nil, err
	}
	if err := memrt.ValidateMaintenanceObject(maintenance); err != nil {
		return nil, err
	}
	ordinary := append(
		[]*tobj.Object{kernel[0], kernel[1], runtimeOwner, childrenCoordinator},
		actorSources...)
	ordinary = append(
		ordinary,
		kernelScope,
		deadlineObject,
		retainedObject,
		reactor,
		terminal,
		deadlineOwnerObject,
		imageResourceObject,
		maintenance,
	)
	if len(ordinary) != int(actorNativeOrdinaryCountV3) {
		return nil, fmt.Errorf("Actor native candidate v3: ordinary source inventory drift")
	}
	fragments := []*tobj.Object{child, owner, stack}
	if err := memrt.ValidateLinuxX64ActorChildNativeCandidateV2(
		identity,
		bindings,
		child,
	); err != nil {
		return nil, err
	}
	if err := memrt.ValidateLinuxX64ActorOwnerNativeCandidateV2(
		identity,
		bindings,
		owner,
	); err != nil {
		return nil, err
	}
	if err := memrt.ValidateLinuxX64KernelNormalStackCloneOwnerCandidateV2(
		identity,
		bindings,
		stack,
	); err != nil {
		return nil, err
	}
	if err := execkernel.ValidateActorRetainedMainOwnerCandidateV2(
		retained,
		identity,
		bindings,
	); err != nil {
		return nil, err
	}
	if err := execkernel.ValidateActorDeadlineSourceNativeCandidateV3(
		deadline,
		identity,
		bindings,
	); err != nil {
		return nil, err
	}
	provider, pending, err := actorNativeProviderV3(base, fragments)
	if err != nil {
		return nil, err
	}
	units := []trustedunits.RuntimeTrustedUnitV1{baseline[0], provider, baseline[2], coordinator}
	objects, err := actorNativeDetachObjectsV3(ordinary)
	if err != nil {
		return nil, err
	}
	maintenanceRoots, err := actorNativeTransformMaintenanceV3(
		maintenance,
		objects[actorNativeMaintenanceObjectV3],
	)
	if err != nil {
		return nil, err
	}
	// Padding is part of the authenticated unbound placement wire. It does not
	// change the authentic source record extent or grant a Data alignment ABI.
	// The private final plan must still prove every actual64-aligned placement.
	for index, object := range objects {
		if index < 2 {
			continue
		}
		if len(object.Data) > 0 {
			n := (len(object.Data) + 63) &^ 63
			object.Data = append(object.Data, make([]byte, n-len(object.Data))...)
		}
	}
	index, err := actorNativeIndexSymbolsV3(units, objects)
	if err != nil {
		return nil, err
	}
	if err := actorNativeRegisterPendingProviderCallsV3(index, pending); err != nil {
		return nil, err
	}
	rootSlot, err := actorNativeUniqueSymbolV3(
		units[1].Object,
		runtimeabi.MemoryActorChildRootSlotV1Symbol,
		tobj.SymbolSectionDataV1,
	)
	if err != nil {
		return nil, err
	}
	if rootSlot.Offset != 0 || len(units[1].Object.Data) < 8 {
		return nil, fmt.Errorf("Actor native v3: exact issued root pointer slot geometry changed")
	}
	if err := actorNativeRegisterDedicatedCallsV3(
		index,
		deadline,
		retained,
		deadlineOwner,
	); err != nil {
		return nil, err
	}
	sites := make([]NativeOriginSiteV3, 0, 256)
	for _, row := range pending {
		site, err := actorNativeSiteFromRelocV3(row.location, row.relocation, units[1].Object, index)
		if err != nil {
			return nil, err
		}
		sites = append(sites, site)
	}
	for i, object := range objects {
		if i < 2 {
			continue
		}
		kept := make([]tobj.Reloc, 0, len(object.Relocs))
		for _, relocation := range object.Relocs {
			if relocation.Kind == tobj.RelocRDataDisp32 || relocation.Kind == tobj.RelocBSSDisp32 {
				kept = append(kept, relocation)
				continue
			}
			if relocation.Kind == tobj.RelocDataDisp32 && relocation.Name == "" {
				// The actual reactor owns Data0. Resolve only its constructor's
				// anonymous own-Data edge, before table/wire hashing. No name or
				// offset supplied by a caller can establish a different owner.
				if uint32(i) != actorNativeReactorObjectV3 {
					return nil, fmt.Errorf("Actor native candidate v3: anonymous native Data owner is not fixed")
				}
				own, err := actorNativeUniqueSymbolV3(
					object,
					execkernel.ActorReactorFDOwnerSourceSymbolV3,
					tobj.SymbolSectionDataV1,
				)
				if err != nil {
					return nil, err
				}
				if own.Offset != 0 {
					return nil, fmt.Errorf("Actor native candidate v3: authentic reactor source Data0 moved")
				}
				relocation.Name = own.Name
			}
			if relocation.Kind != tobj.RelocCallRel32 && relocation.Kind != tobj.RelocDataDisp32 &&
				relocation.Kind != tobj.RelocFuncAddrDisp32 {
				return nil, fmt.Errorf(
					"Actor native candidate v3: unsupported native source relocation kind%d",
					relocation.Kind,
				)
			}
			loc := NativeOriginLocationV3{NativeOriginLocationOrdinaryV3, uint32(i)}
			site, err := actorNativeSiteFromRelocV3(loc, relocation, object, index)
			if err != nil {
				return nil, err
			}
			sites = append(sites, site)
		}
		object.Relocs = kept
	}
	// The bridge and child coordinator gates are constructor-owned dedicated
	// zero LEAs. Their positions are named by those constructors, not searched.
	bridgeGate, err := trustedunits.ActorRuntimeOwnerNativeEntryGateV3(identity)
	if err != nil {
		return nil, err
	}
	if err := actorNativeAddEntryGateV3(
		&sites,
		NativeOriginLocationV3{2, actorNativeRuntimeOwnerObjectV3},
		objects[actorNativeRuntimeOwnerObjectV3],
		bridgeGate.InstructionOffset,
		bridgeGate.DisplacementOffset,
		NativeOriginPatchLEARIPRel32V3,
		NativeOriginEntryBridgeV3,
		index,
	); err != nil {
		return nil, err
	}
	childrenGate, err := actorNativeUniqueSymbolV3(
		objects[actorNativeChildrenCoordinatorObjectV3],
		ActorChildrenEntryExpectedReturnGateSymbolV3,
		tobj.SymbolSectionCodeV1,
	)
	if err != nil {
		return nil, err
	}
	if err := actorNativeAddEntryGateV3(
		&sites,
		NativeOriginLocationV3{2, actorNativeChildrenCoordinatorObjectV3},
		objects[actorNativeChildrenCoordinatorObjectV3],
		childrenGate.Offset,
		childrenGate.Offset+3,
		NativeOriginPatchLEARIPRel32V3,
		NativeOriginEntryChildrenV3,
		index,
	); err != nil {
		return nil, err
	}
	enterImmediate, err := witness.EntryContinuationImmediateOffsetV3()
	if err != nil {
		return nil, err
	}
	if err := actorNativeAddEntryGateV3(
		&sites,
		NativeOriginLocationV3{1, 3},
		units[3].Object,
		enterImmediate-2,
		enterImmediate,
		NativeOriginPatchMovAbs64V3,
		NativeOriginEntryEnterV3,
		index,
	); err != nil {
		return nil, err
	}
	retainedSites := retained.EntrySitesV2()
	if len(retainedSites) != 2 {
		return nil, fmt.Errorf("Actor native candidate v3: exact retained entry site pair absent")
	}
	for i, row := range retainedSites {
		entry := NativeOriginEntryCaptureV3
		if i == 1 {
			entry = NativeOriginEntryBindV3
		}
		getter := trustedunits.ActorLifecycleWitnessGetterSymbolV3
		if i == 1 {
			getter = trustedunits.ActorLifecycleAttachedBindWitnessGetterSymbolV3
		}
		if row.GetterFrameDelta != 88 || row.GetterSymbol != getter {
			return nil, fmt.Errorf("Actor native candidate v3: retained getter phase/ABI drift")
		}
		loc := NativeOriginLocationV3{2, actorNativeRetainedMainObjectV3}
		o := objects[actorNativeRetainedMainObjectV3]
		if err := actorNativeAddEntryGateV3(
			&sites,
			loc,
			o,
			row.ExpectedContinuationImmediate-2,
			row.ExpectedContinuationImmediate,
			NativeOriginPatchMovAbs64V3,
			entry,
			index,
		); err != nil {
			return nil, err
		}
		if err := actorNativeAddSymbolGateV3(
			&sites,
			loc,
			o,
			row.ExpectedGetterImmediate-2,
			row.ExpectedGetterImmediate,
			NativeOriginPatchMovAbs64V3,
			index,
			getter,
			0,
		); err != nil {
			return nil, err
		}
		if err := actorNativeAddSymbolGateV3(
			&sites,
			loc,
			o,
			row.GetterCallDisplacement-1,
			row.GetterCallDisplacement,
			NativeOriginPatchCallRel32V3,
			index,
			getter,
			0,
		); err != nil {
			return nil, err
		}
		getterImmediate, err := witness.GetterCaptureContinuationImmediateOffsetV3()
		if i == 1 {
			getterImmediate, err = witness.AttachedBindGetterContinuationImmediateOffsetV3()
		}
		if err != nil {
			return nil, err
		}
		if err := actorNativeAddContinuationGateV3(
			&sites,
			NativeOriginLocationV3{1, 3},
			units[3].Object,
			getterImmediate-2,
			getterImmediate,
			NativeOriginPatchMovAbs64V3,
			loc,
			row.GetterCallDisplacement,
			index,
			getter,
		); err != nil {
			return nil, err
		}
	}
	// The legacy preattach-bind88 gate has no native binding row. Both new
	// attached getters consume this one source-owned RX KernelGlobal field.
	globalImmediate, err := witness.AttachedKernelGlobalImmediateOffsetV3()
	if err != nil {
		return nil, err
	}
	if err := actorNativeAddAttachedKernelGlobalGateV3(
		&sites,
		units[3].Object,
		globalImmediate,
		index,
	); err != nil {
		return nil, err
	}
	if err := actorNativeDeadlineGatesV3(&sites, deadline, objects, index); err != nil {
		return nil, err
	}
	if err := actorNativeReactorGatesV3(&sites, objects, index); err != nil {
		return nil, err
	}
	if err := actorNativeDeadlineOwnerGatesV3(
		&sites,
		deadlineOwner,
		witness,
		units,
		objects,
		index,
	); err != nil {
		return nil, err
	}
	if err := actorNativeImageResourceGatesV3(&sites, imageResource, objects, index); err != nil {
		return nil, err
	}
	if err := actorNativeSortValidateSitesV3(sites, units, objects); err != nil {
		return nil, err
	}
	fullWire, err := tobj.MarshalObject(full)
	if err != nil {
		return nil, err
	}
	fragmentWires, err := actorNativeObjectWiresV3(fragments)
	if err != nil {
		return nil, err
	}
	sourceWires, err := actorNativeObjectWiresV3(ordinary)
	if err != nil {
		return nil, err
	}
	objectWires, err := actorNativeObjectWiresV3(objects)
	if err != nil {
		return nil, err
	}
	candidate := &RuntimeActorTaskMemoryNativeCandidateV3{
		identity:         identity,
		bindings:         bindings,
		identityDigest:   identity.DigestV2(),
		bindingDigest:    bindings.DigestV2(),
		fullWire:         fullWire,
		fragmentWires:    fragmentWires,
		sourceWires:      sourceWires,
		objectWires:      objectWires,
		units:            units,
		sites:            sites,
		maintenanceRoots: maintenanceRoots,
	}
	candidate.constructorDigest, err = actorNativeConstructorDigestV3(candidate)
	if err != nil {
		return nil, err
	}
	return candidate, nil
}

func actorNativeDetachObjectsV3(objects []*tobj.Object) ([]*tobj.Object, error) {
	wires, err := actorNativeObjectWiresV3(objects)
	if err != nil {
		return nil, err
	}
	return actorNativeParseWiresV3(wires)
}
func actorNativeObjectWiresV3(objects []*tobj.Object) ([][]byte, error) {
	wires := make([][]byte, len(objects))
	for index, object := range objects {
		wire, err := tobj.MarshalObject(object)
		if err != nil {
			return nil, err
		}
		wires[index] = wire
	}
	return wires, nil
}

func actorNativeConstructorDigestV3(
	candidate *RuntimeActorTaskMemoryNativeCandidateV3,
) ([32]byte, error) {
	preimage := []byte("tetra.actor-task.memory-native-candidate.constructor.v3\n")
	contract := NativeOriginBindingContractDigestV2()
	preimage = append(preimage, contract[:]...)
	preimage = append(preimage, candidate.identityDigest[:]...)
	preimage = append(preimage, candidate.bindingDigest[:]...)
	put := func(body []byte) {
		preimage = binary.LittleEndian.AppendUint64(preimage, uint64(len(body)))
		preimage = append(preimage, body...)
	}
	put(candidate.fullWire)
	for _, set := range [][][]byte{
		candidate.fragmentWires,
		candidate.sourceWires,
		candidate.objectWires,
	} {
		preimage = binary.LittleEndian.AppendUint32(preimage, uint32(len(set)))
		for _, wire := range set {
			put(wire)
		}
	}
	for _, unit := range candidate.units {
		body, err := json.Marshal(unit)
		if err != nil {
			return [32]byte{}, err
		}
		put(body)
	}
	body, err := json.Marshal(candidate.sites)
	if err != nil {
		return [32]byte{}, err
	}
	put(body)
	body, err = json.Marshal(candidate.maintenanceRoots)
	if err != nil {
		return [32]byte{}, err
	}
	put(body)
	return sha256.Sum256(preimage), nil
}

// Rewrite only the exact replayed maintenance root instructions, before new
// wire authentication. LEA(slot)+MOV[slot] reads the same issued root pointer
// as the selected path's MOV-RIP rewrite. Native binding patches only this
// virgin LEA field with the existing finite Data vocabulary. No caller input
// can select a root, site, instruction, role, or maintenance body.
func actorNativeTransformMaintenanceV3(
	source, output *tobj.Object,
) ([]ActorNativeMaintenanceRootTransformSiteV3, error) {
	if source == nil || output == nil {
		return nil, fmt.Errorf("Actor native maintenance v3: authentic source absent")
	}
	if err := memrt.ValidateMaintenanceObject(source); err != nil {
		return nil, err
	}
	want, err := memrt.BuildLinuxX64MaintenanceObject()
	if err != nil {
		return nil, err
	}
	wantWire, err := tobj.MarshalObject(want)
	if err != nil {
		return nil, err
	}
	sourceWire, err := tobj.MarshalObject(source)
	if err != nil {
		return nil, err
	}
	outputWire, err := tobj.MarshalObject(output)
	if err != nil {
		return nil, err
	}
	if !bytes.Equal(sourceWire, wantWire) || !bytes.Equal(outputWire, sourceWire) {
		return nil, fmt.Errorf("Actor native maintenance v3: complete input constructor changed")
	}
	contracts := runtimeabi.MemoryRuntimeMaintenanceSymbolContractsV1()
	if len(contracts) != 2 || len(source.Symbols) != 2 ||
		runtimeabi.MemoryRuntimePrivateProcessRootLoadBytesV1 != 21 {
		return nil, fmt.Errorf("Actor native maintenance v3: fixed two-contract root source changed")
	}
	canonical := runtimeabi.MemoryRuntimePrivateProcessRootLoadV1()
	var records []ActorNativeMaintenanceRootTransformSiteV3
	for i, relocation := range source.Relocs {
		if relocation.Kind != tobj.RelocDataDisp32 ||
			relocation.Name != runtimeabi.MemoryRuntimePrivateProcessRootRelocationV1 {
			continue
		}
		if relocation.Addend != 0 || relocation.At < 3 ||
			uint64(relocation.At-3)+21 > uint64(len(source.Code)) {
			return nil, fmt.Errorf("Actor native maintenance v3: exact private-root source field changed")
		}
		start := relocation.At - 3
		if !bytes.Equal(source.Code[start:start+21], canonical) {
			return nil, fmt.Errorf("Actor native maintenance v3: entire authored root source changed")
		}
		row := ActorNativeMaintenanceRootTransformSiteV3{
			InstructionOffset:  start,
			DisplacementOffset: relocation.At,
			TargetSymbol:       runtimeabi.MemoryActorChildRootSlotV1Symbol,
		}
		copy(row.SourceInstruction[:], canonical)
		copy(row.TransformedInstruction[:], []byte{0x48, 0x8d, 0x3d, 0, 0, 0, 0, 0x48, 0x8b, 0x3f})
		for offset := 10; offset < 21; offset++ {
			row.TransformedInstruction[offset] = 0x90
		}
		copy(output.Code[start:start+21], row.TransformedInstruction[:])
		output.Relocs[i].Name = row.TargetSymbol
		records = append(records, row)
	}
	if len(records) != len(contracts) {
		return nil, fmt.Errorf("Actor native maintenance v3: actual two private-root sites absent")
	}
	// Verify complete unchanged-byte and relocation closure before returning
	// the pre-authenticated output. The original remains byte-for-byte retained.
	reversed, err := actorNativeDetachObjectsV3([]*tobj.Object{output})
	if err != nil {
		return nil, err
	}
	for _, row := range records {
		copy(reversed[0].Code[row.InstructionOffset:row.InstructionOffset+21], row.SourceInstruction[:])
	}
	for i, relocation := range source.Relocs {
		reversed[0].Relocs[i] = relocation
	}
	reversedWire, err := tobj.MarshalObject(reversed[0])
	if err != nil {
		return nil, err
	}
	if !bytes.Equal(reversedWire, sourceWire) {
		return nil, fmt.Errorf("Actor native maintenance v3: non-root source byte changed")
	}
	return records, nil
}

type actorNativePendingRelocationV3 struct {
	location   NativeOriginLocationV3
	relocation tobj.Reloc
}

// Only the three fixed Memory constructors reach this function. It does not
// expose a fragment or merger API. Local Code edges are resolved and audited
// before the new manifest is hashed. Cross-unit origins stay zero and move to
// the explicit successor table; they are never declared provider LOCAL.
func actorNativeProviderV3(
	base trustedunits.RuntimeTrustedUnitV1,
	fragments []*tobj.Object,
) (trustedunits.RuntimeTrustedUnitV1, []actorNativePendingRelocationV3, error) {
	if base.Role != 1 || base.Profile != 2 || base.GeneratorVersion != 3 || base.Object == nil ||
		len(fragments) != 3 {
		return trustedunits.RuntimeTrustedUnitV1{}, nil, fmt.Errorf(
			"Actor native provider v3: fixed Memory source set absent",
		)
	}
	units, err := actorNativeCloneUnitsV3([]trustedunits.RuntimeTrustedUnitV1{base})
	if err != nil {
		return trustedunits.RuntimeTrustedUnitV1{}, nil, err
	}
	unit := units[0]
	object := unit.Object
	type placed struct {
		code, data, rdata uint32
		object            *tobj.Object
	}
	placements := make([]placed, 3)
	ledgerNames := []string{
		"__memrt_actor_child_native_ledger_candidate_v2",
		"",
		"__memrt_kernel_normal_stack_clone_owner_ledger_candidate_v2",
	}
	for i, fragment := range fragments {
		if fragment == nil || fragment.Target != "linux-x64" || fragment.RequirementProfile == nil ||
			len(
				fragment.Code,
			) == 0 ||
			(i == 1 && len(fragment.Data) != 0) ||
			(i != 1 && len(fragment.Data) == 0) ||
			fragment.BSSBytes != 536576 ||
			fragment.BSSAlign != 4096 {
			return trustedunits.RuntimeTrustedUnitV1{}, nil, fmt.Errorf(
				"Actor native provider v3: genuine Memory fragment%d geometry changed",
				i,
			)
		}
		cb, err := actorNativeAppendBaseV3(len(object.Code), len(fragment.Code), 16)
		if err != nil {
			return trustedunits.RuntimeTrustedUnitV1{}, nil, err
		}
		db := uint32(len(object.Data))
		if len(fragment.Data) > 0 {
			db, err = actorNativeAppendBaseV3(len(object.Data), len(fragment.Data), 64)
			if err != nil {
				return trustedunits.RuntimeTrustedUnitV1{}, nil, err
			}
		}
		rb := uint32(len(object.RData))
		if len(fragment.RData) > 0 {
			alignment, err := tobj.SectionAlignment(fragment.RDataAlign)
			if err != nil {
				return trustedunits.RuntimeTrustedUnitV1{}, nil, err
			}
			rb, err = actorNativeAppendBaseV3(len(object.RData), len(fragment.RData), alignment)
			if err != nil {
				return trustedunits.RuntimeTrustedUnitV1{}, nil, err
			}
		}
		object.Code = actorNativeAppendSectionV3(object.Code, cb, fragment.Code)
		if len(fragment.Data) > 0 {
			object.Data = actorNativeAppendSectionV3(object.Data, db, fragment.Data)
		}
		if len(fragment.RData) > 0 {
			object.RData = actorNativeAppendSectionV3(object.RData, rb, fragment.RData)
		}
		placements[i] = placed{cb, db, rb, fragment}
		for _, symbol := range fragment.Symbols {
			switch symbol.Section {
			case tobj.SymbolSectionCodeV1:
				symbol.Offset += cb
				if symbol.HasSignature {
					symbol.HasCallABIDigest = true
					symbol.CallABIDigest = actorNativeMemoryCallABIV3(symbol)
				}
			case tobj.SymbolSectionDataV1:
				symbol.Offset += db
			case tobj.SymbolSectionRDataV1:
				symbol.Offset += rb
			default:
				return trustedunits.RuntimeTrustedUnitV1{}, nil, fmt.Errorf(
					"Actor native provider v3: unsupported Memory symbol section",
				)
			}
			if err := actorNativeAppendUniqueSymbolV3(object, symbol); err != nil {
				return trustedunits.RuntimeTrustedUnitV1{}, nil, err
			}
		}
		// Anonymous own Data is given a fixed local name. If the authentic
		// producer already emits that name, its exact offset must agree.
		if ledgerNames[i] == "" {
			continue
		}
		if symbol, found := actorNativeFindSymbolV3(object, ledgerNames[i]); found {
			if symbol.Section != tobj.SymbolSectionDataV1 || symbol.Offset != db {
				return trustedunits.RuntimeTrustedUnitV1{}, nil, fmt.Errorf(
					"Actor native provider v3: own ledger identity drift",
				)
			}
		} else if err := actorNativeAppendUniqueSymbolV3(
			object,
			tobj.Symbol{Name: ledgerNames[i], Section: tobj.SymbolSectionDataV1, Offset: db},
		); err != nil {
			return trustedunits.RuntimeTrustedUnitV1{}, nil, err
		}
	}
	// These are aliases of the genuine wrapped provider root slot, not new
	// zero slots. Every private service still reads the actual issued root.
	root, err := actorNativeUniqueSymbolV3(
		object,
		runtimeabi.MemoryActorChildRootSlotV1Symbol,
		tobj.SymbolSectionDataV1,
	)
	if err != nil {
		return trustedunits.RuntimeTrustedUnitV1{}, nil, err
	}
	if root.Offset != 0 {
		return trustedunits.RuntimeTrustedUnitV1{}, nil, fmt.Errorf(
			"Actor native provider v3: canonical root slot moved",
		)
	}
	if err := actorNativeAppendUniqueSymbolV3(
		object,
		tobj.Symbol{
			Name:    memrt.KernelNormalStackCloneOwnerRootSlotSymbolV2,
			Section: tobj.SymbolSectionDataV1,
			Offset:  root.Offset,
		},
	); err != nil {
		return trustedunits.RuntimeTrustedUnitV1{}, nil, err
	}
	var pending []actorNativePendingRelocationV3
	for i, p := range placements {
		for _, source := range p.object.Relocs {
			if uint64(source.At)+4 > uint64(len(p.object.Code)) ||
				!bytes.Equal(p.object.Code[source.At:source.At+4], []byte{0, 0, 0, 0}) {
				return trustedunits.RuntimeTrustedUnitV1{}, nil, fmt.Errorf(
					"Actor native provider v3: Memory relocation field is not virgin",
				)
			}
			relocation := source
			relocation.At += p.code
			if relocation.Kind == tobj.RelocBSSDisp32 {
				if relocation.Name != "" || relocation.Addend != 0 || relocation.At < 3 ||
					!bytes.Equal(object.Code[relocation.At-3:relocation.At], []byte{0x4c, 0x8d, 0x1d}) {
					return trustedunits.RuntimeTrustedUnitV1{}, nil, fmt.Errorf(
						"Actor native provider v3: authentic Memory authority-base site drift",
					)
				}
				unit.Sites = append(
					unit.Sites,
					trustedunits.RuntimeTrustedSiteV1{
						PatchKind: RuntimeTrustedPatchLEAR11V1,
						InstructionOffset: uint64(
							relocation.At - 3,
						),
						PatchOffset:        uint64(relocation.At),
						PatchWidth:         4,
						TargetKind:         3,
						InstructionBytes:   7,
						DisplacementOffset: 3,
						AccessClass:        12,
						AccessBytes:        256,
					},
				)
				continue
			}
			if relocation.Kind == tobj.RelocDataDisp32 && relocation.Name == "" {
				if ledgerNames[i] == "" {
					return trustedunits.RuntimeTrustedUnitV1{}, nil, fmt.Errorf(
						"Actor native provider v3: owner has no anonymous ledger",
					)
				}
				relocation.Name = ledgerNames[i]
			}
			if relocation.Kind == tobj.RelocRDataDisp32 && relocation.Name == "" {
				return trustedunits.RuntimeTrustedUnitV1{}, nil, fmt.Errorf(
					"Actor native provider v3: anonymous Memory RData needs a fixed owned symbol",
				)
			}
			local, found := actorNativeFindSymbolV3(object, relocation.Name)
			if found &&
				(relocation.Kind == tobj.RelocCallRel32 || relocation.Kind == tobj.RelocFuncAddrDisp32) {
				// Whole-source replay fixes contract-field presence. The authentic
				// hidden SHA helper has an ABI and deliberately has no contract
				// field; this constructor must not invent one.
				if local.Section != tobj.SymbolSectionCodeV1 ||
					(relocation.Kind == tobj.RelocCallRel32 && (!local.HasSignature || !local.HasCallABIDigest)) {
					return trustedunits.RuntimeTrustedUnitV1{}, nil, fmt.Errorf(
						"Actor native provider v3: private local Code target lacks its actual ABI",
					)
				}
				if uint64(local.Offset)+uint64(relocation.Addend) >= uint64(len(object.Code)) {
					return trustedunits.RuntimeTrustedUnitV1{}, nil, fmt.Errorf(
						"Actor native provider v3: private Code target outside actual extent",
					)
				}
				if _, _, err := actorNativeTemplateV3(
					object.Code,
					relocation.At,
					actorNativePatchForRelocV3(relocation.Kind),
				); err != nil {
					return trustedunits.RuntimeTrustedUnitV1{}, nil, err
				}
				if err := actorNativeWriteLocalRel32V3(
					object.Code,
					relocation.At,
					local.Offset+relocation.Addend,
				); err != nil {
					return trustedunits.RuntimeTrustedUnitV1{}, nil, err
				}
				continue
			}
			if found &&
				(relocation.Kind == tobj.RelocDataDisp32 || relocation.Kind == tobj.RelocRDataDisp32) {
				section := tobj.SymbolSectionDataV1
				mask := uint32(1 << 7)
				use := uint32(4)
				extent := len(object.Data)
				if relocation.Kind == tobj.RelocRDataDisp32 {
					section = tobj.SymbolSectionRDataV1
					mask = 1 << 6
					use = 4
					extent = len(object.RData)
				}
				if local.Section != section ||
					uint64(local.Offset)+uint64(relocation.Addend) >= uint64(extent) {
					return trustedunits.RuntimeTrustedUnitV1{}, nil, fmt.Errorf(
						"Actor native provider v3: private local Data target outside actual extent",
					)
				}
				object.Relocs = append(object.Relocs, relocation)
				actorNativeAddClosedDataV3(&unit, relocation.Name, mask, use)
				continue
			}
			if relocation.Kind != tobj.RelocFuncAddrDisp32 && relocation.Kind != tobj.RelocDataDisp32 &&
				relocation.Kind != tobj.RelocCallRel32 {
				return trustedunits.RuntimeTrustedUnitV1{}, nil, fmt.Errorf(
					"Actor native provider v3: unsupported external Memory relocation",
				)
			}
			pending = append(
				pending,
				actorNativePendingRelocationV3{NativeOriginLocationV3{1, 1}, relocation},
			)
		}
	}
	sort.Slice(
		unit.Sites,
		func(a, b int) bool { return unit.Sites[a].PatchOffset < unit.Sites[b].PatchOffset },
	)
	for i := range unit.Sites {
		unit.Sites[i].SiteOrdinal = uint32(i)
		if i > 0 &&
			unit.Sites[i].PatchOffset < unit.Sites[i-1].PatchOffset+uint64(unit.Sites[i-1].PatchWidth) {
			return trustedunits.RuntimeTrustedUnitV1{}, nil, fmt.Errorf(
				"Actor native provider v3: overlapping protected Memory fields",
			)
		}
	}
	sort.Slice(unit.ClosedTargets, func(a, b int) bool {
		if unit.ClosedTargets[a].Namespace != unit.ClosedTargets[b].Namespace {
			return unit.ClosedTargets[a].Namespace < unit.ClosedTargets[b].Namespace
		}
		return unit.ClosedTargets[a].Name < unit.ClosedTargets[b].Name
	})
	unit.GeneratorVersion = 3
	object.CompilerVersion = "tetra-runtime-trusted-actor-task-memory-native-candidate-v3"
	if _, err := tobj.MarshalObject(object); err != nil {
		return trustedunits.RuntimeTrustedUnitV1{}, nil, err
	}
	return unit, pending, nil
}

func actorNativeAppendBaseV3(prefix, suffix, alignment int) (uint32, error) {
	if prefix < 0 || suffix <= 0 || alignment <= 0 || alignment&(alignment-1) != 0 {
		return 0, fmt.Errorf("Actor native candidate v3: invalid section extent")
	}
	base := (uint64(prefix) + uint64(alignment-1)) &^ uint64(alignment-1)
	if base+uint64(suffix) > math.MaxInt32 {
		return 0, fmt.Errorf("Actor native candidate v3: section exceeds signed rel32 extent")
	}
	return uint32(base), nil
}
func actorNativeAppendSectionV3(prefix []byte, base uint32, suffix []byte) []byte {
	prefix = append(prefix, make([]byte, int(base)-len(prefix))...)
	return append(prefix, suffix...)
}
func actorNativeMemoryCallABIV3(symbol tobj.Symbol) [32]byte {
	return sha256.Sum256(
		[]byte(
			fmt.Sprintf(
				"schema=tetra.runtime-trusted.memrt-sysv-call-abi.v1\ntarget=linux-x64\nname=%s\nparam_slots="+
					"%d\nreturn_slots=%d\ncalling_convention=sysv-amd64\n",
				symbol.Name,
				symbol.ParamSlots,
				symbol.ReturnSlots,
			),
		),
	)
}

func actorNativeAddClosedDataV3(
	unit *trustedunits.RuntimeTrustedUnitV1,
	name string,
	mask, use uint32,
) {
	for i, target := range unit.ClosedTargets {
		if target.Namespace == 1 && target.Name == name {
			unit.ClosedTargets[i].RelocKindMask |= mask
			unit.ClosedTargets[i].UseMask |= use
			return
		}
	}
	unit.ClosedTargets = append(
		unit.ClosedTargets,
		trustedunits.RuntimeTrustedClosedTargetV1{
			Namespace:     1,
			RelocKindMask: mask,
			Name:          name,
			UseMask:       use,
		},
	)
}
func actorNativeFindSymbolV3(object *tobj.Object, name string) (tobj.Symbol, bool) {
	var found tobj.Symbol
	count := 0
	for _, symbol := range object.Symbols {
		if symbol.Name == name {
			found = symbol
			count++
		}
	}
	return found, count == 1
}

func actorNativeUniqueSymbolV3(
	object *tobj.Object,
	name string,
	section tobj.SymbolSectionV1,
) (tobj.Symbol, error) {
	symbol, found := actorNativeFindSymbolV3(object, name)
	if !found || symbol.Section != section {
		return tobj.Symbol{}, fmt.Errorf("Actor native candidate v3: unique owned symbol%q absent", name)
	}
	extent := len(object.Code)
	if section == tobj.SymbolSectionDataV1 {
		extent = len(object.Data)
	} else if section == tobj.SymbolSectionRDataV1 {
		extent = len(object.RData)
	}
	if uint64(symbol.Offset) >= uint64(extent) {
		return tobj.Symbol{}, fmt.Errorf(
			"Actor native candidate v3: owned symbol%q outside section",
			name,
		)
	}
	return symbol, nil
}
func actorNativeAppendUniqueSymbolV3(object *tobj.Object, symbol tobj.Symbol) error {
	for _, old := range object.Symbols {
		if old.Name == symbol.Name {
			return fmt.Errorf("Actor native candidate v3: duplicate owned symbol%q", symbol.Name)
		}
	}
	object.Symbols = append(object.Symbols, symbol)
	return nil
}
func actorNativeWriteLocalRel32V3(code []byte, at, target uint32) error {
	if uint64(at)+4 > uint64(len(code)) || uint64(target) >= uint64(len(code)) ||
		!bytes.Equal(code[at:at+4], []byte{0, 0, 0, 0}) {
		return fmt.Errorf("Actor native candidate v3: local Code field/target changed")
	}
	delta := int64(target) - int64(at) - 4
	if delta < math.MinInt32 || delta > math.MaxInt32 {
		return fmt.Errorf("Actor native candidate v3: local Code target exceeds signed rel32")
	}
	binary.LittleEndian.PutUint32(code[at:at+4], uint32(int32(delta)))
	if int64(at)+4+int64(int32(binary.LittleEndian.Uint32(code[at:at+4]))) != int64(target) {
		return fmt.Errorf("Actor native candidate v3: decoded local Code target changed")
	}
	return nil
}

type actorNativeOwnedSymbolV3 struct {
	location NativeOriginLocationV3
	symbol   tobj.Symbol
}
type actorNativeCallKeyV3 struct {
	location NativeOriginLocationV3
	field    uint32
}
type actorNativeSymbolIndexV3 struct {
	objects map[NativeOriginLocationV3]*tobj.Object
	symbols map[string]actorNativeOwnedSymbolV3
	calls   map[actorNativeCallKeyV3]actorNativeOwnedSymbolV3
}

func actorNativeIndexSymbolsV3(
	units []trustedunits.RuntimeTrustedUnitV1,
	objects []*tobj.Object,
) (*actorNativeSymbolIndexV3, error) {
	index := &actorNativeSymbolIndexV3{
		objects: make(map[NativeOriginLocationV3]*tobj.Object),
		symbols: make(map[string]actorNativeOwnedSymbolV3),
		calls:   make(map[actorNativeCallKeyV3]actorNativeOwnedSymbolV3),
	}
	// Only the exact KernelCombined pair participates. Standalone slots remain
	// frozen components and cannot become targets in this successor image.
	for _, i := range []uint32{1, 3} {
		index.objects[NativeOriginLocationV3{1, i}] = units[i].Object
	}
	for i, object := range objects {
		index.objects[NativeOriginLocationV3{2, uint32(i)}] = object
	}
	for loc, object := range index.objects {
		for _, symbol := range object.Symbols {
			if _, exists := index.symbols[symbol.Name]; exists {
				return nil, fmt.Errorf(
					"Actor native candidate v3: cross-source duplicate target%q",
					symbol.Name,
				)
			}
			if _, err := actorNativeUniqueSymbolV3(object, symbol.Name, symbol.Section); err != nil {
				return nil, err
			}
			index.symbols[symbol.Name] = actorNativeOwnedSymbolV3{loc, symbol}
		}
	}
	for loc, object := range index.objects {
		for _, relocation := range object.Relocs {
			if relocation.Kind == tobj.RelocCallRel32 {
				if _, found := index.symbols[relocation.Name]; !found {
					// Existing core/native-I/O calls outside the fixed private source set
					// remain predecessor ordinary edges; they cannot supply an origin.
					if loc.Kind == 2 && loc.Index < 2 {
						continue
					}
					return nil, fmt.Errorf("Actor native candidate v3: exact callee%q absent", relocation.Name)
				}
				if relocation.Addend != 0 {
					return nil, fmt.Errorf("Actor native candidate v3: source CALL addend is not canonical")
				}
				if err := actorNativeRegisterCallV3(index, loc, relocation.At, relocation.Name); err != nil {
					return nil, err
				}
			}
		}
	}
	return index, nil
}

func actorNativeRegisterCallV3(
	index *actorNativeSymbolIndexV3,
	loc NativeOriginLocationV3,
	field uint32,
	name string,
) error {
	object, found := index.objects[loc]
	callee, present := index.symbols[name]
	if !found || !present || callee.symbol.Section != tobj.SymbolSectionCodeV1 ||
		!callee.symbol.HasSignature ||
		field == 0 ||
		uint64(field)+4 > uint64(len(object.Code)) ||
		object.Code[field-1] != 0xe8 ||
		!bytes.Equal(object.Code[field:field+4], []byte{0, 0, 0, 0}) {
		return fmt.Errorf("Actor native candidate v3: recorded source E8/callee changed")
	}
	key := actorNativeCallKeyV3{loc, field}
	if _, exists := index.calls[key]; exists {
		return fmt.Errorf("Actor native candidate v3: duplicate recorded source CALL")
	}
	index.calls[key] = callee
	return nil
}

// The provider merge retains genuine external CALLs as pending native sites,
// rather than ordinary relocations. Register their actual virgin E8 fields
// before any source continuation can refer to them. Only the fixed private
// constructor supplies pending here; no public API accepts these records.
func actorNativeRegisterPendingProviderCallsV3(
	index *actorNativeSymbolIndexV3,
	pending []actorNativePendingRelocationV3,
) error {
	if index == nil {
		return fmt.Errorf("Actor native v3: pending provider CALL index absent")
	}
	for _, row := range pending {
		switch row.relocation.Kind {
		case tobj.RelocDataDisp32, tobj.RelocFuncAddrDisp32:
			// Their source-owned native sites follow the existing separate path.
			continue
		case tobj.RelocCallRel32:
			if row.location != (NativeOriginLocationV3{NativeOriginLocationTrustedV3, 1}) ||
				row.relocation.Addend != 0 {
				return fmt.Errorf("Actor native v3: pending provider CALL source/addend changed")
			}
			callee, found := index.symbols[row.relocation.Name]
			if !found || callee.symbol.Name != row.relocation.Name {
				return fmt.Errorf("Actor native v3: pending provider CALL exact callee absent")
			}
			if err := actorNativeRegisterCallV3(
				index,
				row.location,
				row.relocation.At,
				row.relocation.Name,
			); err != nil {
				return fmt.Errorf(
					"Actor native v3: pending provider CALL %q at %d: %w",
					row.relocation.Name,
					row.relocation.At,
					err,
				)
			}
		default:
			return fmt.Errorf("Actor native v3: pending provider relocation kind is not closed")
		}
	}
	return nil
}

func actorNativeRegisterDedicatedCallsV3(
	index *actorNativeSymbolIndexV3,
	deadline *execkernel.ActorDeadlineSourceNativeCandidateV3,
	retained *execkernel.ActorRetainedMainOwnerCandidateV2,
	owner *execkernel.ActorDeadlineInternalOwnerNativeCandidateV2,
) error {
	for _, row := range retained.EntrySitesV2() {
		if err := actorNativeRegisterCallV3(
			index,
			NativeOriginLocationV3{2, actorNativeRetainedMainObjectV3},
			row.GetterCallDisplacement,
			row.GetterSymbol,
		); err != nil {
			return err
		}
	}
	for _, row := range deadline.EntrySitesV3() {
		for _, call := range actorNativeDeadlineCallsV3(row) {
			if call.field != 0 {
				if err := actorNativeRegisterCallV3(
					index,
					NativeOriginLocationV3{2, actorNativeChild06ObjectV3},
					call.field,
					call.name,
				); err != nil {
					return err
				}
			}
		}
	}
	for _, row := range owner.EntrySitesV2() {
		for _, call := range row.Calls {
			if err := actorNativeRegisterCallV3(
				index,
				NativeOriginLocationV3{
					NativeOriginLocationOrdinaryV3,
					actorNativeDeadlineOwnerObjectV3,
				},
				call.CallDisplacement,
				call.TargetSymbol,
			); err != nil {
				return err
			}
		}
	}
	return nil
}

func actorNativePatchForRelocV3(kind tobj.RelocKind) uint32 {
	if kind == tobj.RelocCallRel32 {
		return NativeOriginPatchCallRel32V3
	}
	return NativeOriginPatchLEARIPRel32V3
}

// No byte search finds an instruction. The constructor's recorded field fixes
// the one instruction prefix, width and exact zero template to be checked.
func actorNativeTemplateV3(code []byte, field, kind uint32) (uint32, []byte, error) {
	var start, length, width uint32
	switch kind {
	case NativeOriginPatchMovAbs64V3:
		if field < 2 {
			return 0, nil, fmt.Errorf("Actor native v3: MOVABS field lacks prefix")
		}
		start, length, width = field-2, 10, 8
	case NativeOriginPatchLEARIPRel32V3:
		if field < 3 {
			return 0, nil, fmt.Errorf("Actor native v3: LEA field lacks prefix")
		}
		start, length, width = field-3, 7, 4
	case NativeOriginPatchCallRel32V3:
		if field < 1 {
			return 0, nil, fmt.Errorf("Actor native v3: E8 field lacks prefix")
		}
		start, length, width = field-1, 5, 4
	default:
		return 0, nil, fmt.Errorf("Actor native v3: patch kind is not closed")
	}
	if uint64(start)+uint64(length) > uint64(len(code)) {
		return 0, nil, fmt.Errorf("Actor native v3: field outside Code")
	}
	if !bytes.Equal(code[field:field+width], make([]byte, width)) {
		return 0, nil, fmt.Errorf("Actor native v3: native field is not zero")
	}
	opcode := code[start : start+length]
	if kind == NativeOriginPatchCallRel32V3 && opcode[0] != 0xe8 {
		return 0, nil, fmt.Errorf("Actor native v3: native field lacks E8")
	}
	if kind == NativeOriginPatchLEARIPRel32V3 &&
		(opcode[0] != 0x48 && opcode[0] != 0x4c || opcode[1] != 0x8d || opcode[2]&0xc7 != 0x05) {
		return 0, nil, fmt.Errorf("Actor native v3: native field lacks exact RIP LEA")
	}
	if kind == NativeOriginPatchMovAbs64V3 &&
		(opcode[0] != 0x48 && opcode[0] != 0x49 || opcode[1] < 0xb8 || opcode[1] > 0xbf) {
		return 0, nil, fmt.Errorf("Actor native v3: native field lacks exact MOVABS")
	}
	return start, append([]byte(nil), opcode...), nil
}

func actorNativeSiteFromRelocV3(
	loc NativeOriginLocationV3,
	relocation tobj.Reloc,
	object *tobj.Object,
	index *actorNativeSymbolIndexV3,
) (NativeOriginSiteV3, error) {
	kind := actorNativePatchForRelocV3(relocation.Kind)
	instruction, template, err := actorNativeTemplateV3(object.Code, relocation.At, kind)
	if err != nil {
		return NativeOriginSiteV3{}, err
	}
	site := NativeOriginSiteV3{
		Source:              loc,
		InstructionOffset:   instruction,
		PatchOffset:         relocation.At,
		PatchKind:           kind,
		InstructionTemplate: template,
	}
	target, found := index.symbols[relocation.Name]
	if !found {
		return NativeOriginSiteV3{}, fmt.Errorf("Actor native v3: exact target%q absent", relocation.Name)
	}
	site.Target = target.location
	site.TargetSymbol = target.symbol.Name
	site.TargetAddend = relocation.Addend
	switch relocation.Kind {
	case tobj.RelocDataDisp32:
		if target.symbol.Section != tobj.SymbolSectionDataV1 {
			return NativeOriginSiteV3{}, fmt.Errorf("Actor native v3: source Data target changed section")
		}
		site.TargetKind = NativeOriginTargetDataSymbolV3
	case tobj.RelocCallRel32, tobj.RelocFuncAddrDisp32:
		if target.symbol.Section != tobj.SymbolSectionCodeV1 {
			return NativeOriginSiteV3{}, fmt.Errorf("Actor native v3: source Code target changed section")
		}
		site.TargetKind = NativeOriginTargetCodeSymbolV3
		if relocation.Kind == tobj.RelocCallRel32 &&
			(!target.symbol.HasSignature || relocation.Addend != 0) {
			return NativeOriginSiteV3{}, fmt.Errorf("Actor native v3: CALL target ABI/addend absent")
		}
		if relocation.Kind == tobj.RelocFuncAddrDisp32 && relocation.Addend == 0 &&
			target.symbol.Offset >= 4 {
			if callee, present := index.calls[actorNativeCallKeyV3{
				target.location,
				target.symbol.Offset - 4,
			}]; present {
				site.TargetKind = NativeOriginTargetSourceContinuationV3
				site.TargetSymbol = ""
				site.ContinuationCallOffset = target.symbol.Offset - 4
				site.Callee = callee.location
				site.CalleeSymbol = callee.symbol.Name
			}
		}
	default:
		return NativeOriginSiteV3{}, fmt.Errorf("Actor native v3: native relocation kind is not closed")
	}
	return site, nil
}

func actorNativeEntryCalleeIdentityV3(entry uint32) (NativeOriginLocationV3, string, error) {
	switch entry {
	case NativeOriginEntryEnterV3:
		return NativeOriginLocationV3{
			NativeOriginLocationTrustedV3,
			3,
		}, "__rtm_lifecycle_coordinator_entry_v1", nil
	case NativeOriginEntryBridgeV3:
		return NativeOriginLocationV3{
			NativeOriginLocationOrdinaryV3,
			actorNativeRuntimeOwnerObjectV3,
		}, trustedunits.ActorRuntimeEntryBridgeSymbolV3, nil
	case NativeOriginEntryCaptureV3:
		return NativeOriginLocationV3{
			NativeOriginLocationOrdinaryV3,
			actorNativeRetainedMainObjectV3,
		}, execkernel.ActorRetainedMainCaptureSymbolV2, nil
	case NativeOriginEntryChildrenV3:
		return NativeOriginLocationV3{
			NativeOriginLocationOrdinaryV3,
			actorNativeChildrenCoordinatorObjectV3,
		}, ActorChildrenInitializeNativeSymbolV3, nil
	case NativeOriginEntryBindV3:
		return NativeOriginLocationV3{
			NativeOriginLocationOrdinaryV3,
			actorNativeRetainedMainObjectV3,
		}, execkernel.ActorRetainedMainBindChildrenSymbolV2, nil
	default:
		return NativeOriginLocationV3{}, "", fmt.Errorf(
			"Actor native v3: actual-entry callee enum is not closed",
		)
	}
}

func actorNativeAddEntryGateV3(
	sites *[]NativeOriginSiteV3,
	loc NativeOriginLocationV3,
	object *tobj.Object,
	instruction, field, kind, entry uint32,
	index *actorNativeSymbolIndexV3,
) error {
	at, template, err := actorNativeTemplateV3(object.Code, field, kind)
	if err != nil {
		return err
	}
	if instruction != at {
		return fmt.Errorf("Actor native v3: recorded gate instruction changed")
	}
	calleeLocation, calleeName, err := actorNativeEntryCalleeIdentityV3(entry)
	if err != nil {
		return err
	}
	callee, found := index.symbols[calleeName]
	if !found || callee.location != calleeLocation ||
		callee.symbol.Section != tobj.SymbolSectionCodeV1 ||
		!callee.symbol.HasSignature {
		return fmt.Errorf(
			"Actor native v3: actual-entry callee is absent from authentic source: %s",
			calleeName,
		)
	}
	*sites = append(
		*sites,
		NativeOriginSiteV3{
			Source:              loc,
			InstructionOffset:   at,
			PatchOffset:         field,
			PatchKind:           kind,
			InstructionTemplate: template,
			TargetKind:          NativeOriginTargetEntryContinuationV3,
			EntryContinuation:   entry,
			Callee:              calleeLocation,
			CalleeSymbol:        calleeName,
		},
	)
	return nil
}

func actorNativeAddSymbolGateV3(
	sites *[]NativeOriginSiteV3,
	loc NativeOriginLocationV3,
	object *tobj.Object,
	instruction, field, kind uint32,
	index *actorNativeSymbolIndexV3,
	name string,
	addend uint32,
) error {
	at, template, err := actorNativeTemplateV3(object.Code, field, kind)
	if err != nil {
		return err
	}
	target, found := index.symbols[name]
	if at != instruction || !found || target.symbol.Section != tobj.SymbolSectionCodeV1 ||
		addend != 0 {
		return fmt.Errorf("Actor native v3: recorded callee gate changed")
	}
	*sites = append(
		*sites,
		NativeOriginSiteV3{
			Source:              loc,
			InstructionOffset:   at,
			PatchOffset:         field,
			PatchKind:           kind,
			InstructionTemplate: template,
			TargetKind:          NativeOriginTargetCodeSymbolV3,
			Target:              target.location,
			TargetSymbol:        name,
			TargetAddend:        addend,
		},
	)
	return nil
}

func actorNativeAddDataSymbolGateV3(
	sites *[]NativeOriginSiteV3,
	loc NativeOriginLocationV3,
	object *tobj.Object,
	field uint32,
	index *actorNativeSymbolIndexV3,
	name string,
	targetLocation NativeOriginLocationV3,
) error {
	at, template, err := actorNativeTemplateV3(object.Code, field, NativeOriginPatchMovAbs64V3)
	if err != nil {
		return err
	}
	target, found := index.symbols[name]
	if !found || target.location != targetLocation ||
		target.symbol.Section != tobj.SymbolSectionDataV1 ||
		target.symbol.Offset != 0 {
		return fmt.Errorf("Actor native v3: source-owned native Data gate target changed")
	}
	*sites = append(
		*sites,
		NativeOriginSiteV3{
			Source:              loc,
			InstructionOffset:   at,
			PatchOffset:         field,
			PatchKind:           NativeOriginPatchMovAbs64V3,
			InstructionTemplate: template,
			TargetKind:          NativeOriginTargetDataSymbolV3,
			Target:              target.location,
			TargetSymbol:        name,
		},
	)
	return nil
}

func actorNativeAddAttachedKernelGlobalGateV3(
	sites *[]NativeOriginSiteV3,
	object *tobj.Object,
	field uint32,
	index *actorNativeSymbolIndexV3,
) error {
	at, template, err := actorNativeTemplateV3(object.Code, field, NativeOriginPatchMovAbs64V3)
	if err != nil {
		return err
	}
	const name = "__tetra_kernel_runtime_global_v1"
	target, found := index.symbols[name]
	if !found ||
		target.location != (NativeOriginLocationV3{
			NativeOriginLocationOrdinaryV3,
			actorNativeKernelCoreObjectV3,
		}) ||
		target.symbol.Section != tobj.SymbolSectionDataV1 ||
		target.symbol.Offset != 0 {
		return fmt.Errorf("Actor native v3: attached getter KernelGlobal native Data origin changed")
	}
	*sites = append(
		*sites,
		NativeOriginSiteV3{
			Source:              NativeOriginLocationV3{NativeOriginLocationTrustedV3, 3},
			InstructionOffset:   at,
			PatchOffset:         field,
			PatchKind:           NativeOriginPatchMovAbs64V3,
			InstructionTemplate: template,
			TargetKind:          NativeOriginTargetDataSymbolV3,
			Target:              target.location,
			TargetSymbol:        name,
		},
	)
	return nil
}

func actorNativeAddContinuationGateV3(
	sites *[]NativeOriginSiteV3,
	loc NativeOriginLocationV3,
	object *tobj.Object,
	instruction, field, kind uint32,
	target NativeOriginLocationV3,
	callField uint32,
	index *actorNativeSymbolIndexV3,
	calleeName string,
) error {
	at, template, err := actorNativeTemplateV3(object.Code, field, kind)
	if err != nil {
		return err
	}
	callee, found := index.calls[actorNativeCallKeyV3{target, callField}]
	if at != instruction || !found || callee.symbol.Name != calleeName {
		return fmt.Errorf("Actor native v3: recorded continuation gate changed")
	}
	*sites = append(
		*sites,
		NativeOriginSiteV3{
			Source:                 loc,
			InstructionOffset:      at,
			PatchOffset:            field,
			PatchKind:              kind,
			InstructionTemplate:    template,
			TargetKind:             NativeOriginTargetSourceContinuationV3,
			Target:                 target,
			ContinuationCallOffset: callField,
			Callee:                 callee.location,
			CalleeSymbol:           callee.symbol.Name,
		},
	)
	return nil
}

type actorNativeDeadlineCallV3 struct {
	immediate, field uint32
	name             string
}

func actorNativeDeadlineCallsV3(
	row execkernel.ActorDeadlineSourceEntrySiteV3,
) []actorNativeDeadlineCallV3 {
	return []actorNativeDeadlineCallV3{
		{
			row.ExpectedMemoryCreateImmediate,
			row.MemoryCreateCallDisplacement,
			memrt.ActorChildNativeCreateSymbolV2,
		},
		{
			row.ExpectedFDVerifyImmediate,
			row.FDVerifyCallDisplacement,
			"__tetra_actor_reactor_fd_owned_verify_candidate_v3",
		},
		{
			row.ExpectedFDCapabilityGetterImmediate,
			row.FDCapabilityGetterCallDisplacement,
			"__tetra_actor_reactor_fd_capability_table_get_candidate_v3",
		},
		{
			row.ExpectedFDRegistrationGetterImmediate,
			row.FDRegistrationGetterCallDisplacement,
			"__tetra_actor_reactor_fd_registration_table_get_candidate_v3",
		},
		{
			row.ExpectedFDVerifyRecheckImmediate,
			row.FDVerifyRecheckCallDisplacement,
			"__tetra_actor_reactor_fd_owned_verify_candidate_v3",
		},
		{
			row.ExpectedMemoryMarkImmediate,
			row.MemoryMarkCallDisplacement,
			memrt.ActorChildNativeMarkSymbolV2,
		},
	}
}

func actorNativeDeadlineGatesV3(
	sites *[]NativeOriginSiteV3,
	deadline *execkernel.ActorDeadlineSourceNativeCandidateV3,
	objects []*tobj.Object,
	index *actorNativeSymbolIndexV3,
) error {
	rows := deadline.EntrySitesV3()
	if len(rows) != 3 {
		return fmt.Errorf("Actor native v3: exact deadline source gates absent")
	}
	returns := []string{
		"__rtm_actor_source_create_return_06_v3",
		"__rtm_actor_source_prepare_return_06_v3",
		"__rtm_actor_source_initialize_return_06_v3",
	}
	loc := NativeOriginLocationV3{2, actorNativeChild06ObjectV3}
	object := objects[actorNativeChild06ObjectV3]
	for i, row := range rows {
		ret, found := index.symbols[returns[i]]
		if !found ||
			ret.location != (NativeOriginLocationV3{2, actorNativeChildrenCoordinatorObjectV3}) ||
			ret.symbol.Offset < 4 {
			return fmt.Errorf("Actor native v3: exact deadline coordinator CALL absent")
		}
		if err := actorNativeAddContinuationGateV3(
			sites,
			loc,
			object,
			row.ExpectedContinuationImmediate-2,
			row.ExpectedContinuationImmediate,
			NativeOriginPatchMovAbs64V3,
			ret.location,
			ret.symbol.Offset-4,
			index,
			row.EntrySymbol,
		); err != nil {
			return err
		}
		for _, call := range actorNativeDeadlineCallsV3(row) {
			if call.immediate == 0 && call.field == 0 {
				continue
			}
			if call.immediate == 0 || call.field == 0 {
				return fmt.Errorf("Actor native v3: partial deadline callee gate")
			}
			if err := actorNativeAddSymbolGateV3(
				sites,
				loc,
				object,
				call.immediate-2,
				call.immediate,
				NativeOriginPatchMovAbs64V3,
				index,
				call.name,
				0,
			); err != nil {
				return err
			}
			if err := actorNativeAddSymbolGateV3(
				sites,
				loc,
				object,
				call.field-1,
				call.field,
				NativeOriginPatchCallRel32V3,
				index,
				call.name,
				0,
			); err != nil {
				return err
			}
		}
	}
	return nil
}

// The reactor constructor records every incoming continuation and lower-owner
// target. These fields remain zero until the private successor transform binds
// the exact source CALLs. Ordinary BSS LEAs remain ordinary placement edges.
func actorNativeReactorGatesV3(
	sites *[]NativeOriginSiteV3,
	objects []*tobj.Object,
	index *actorNativeSymbolIndexV3,
) error {
	view, err := execkernel.ActorReactorFDOwnerNativeCandidateSitesV3()
	if err != nil {
		return err
	}
	loc := NativeOriginLocationV3{NativeOriginLocationOrdinaryV3, actorNativeReactorObjectV3}
	object := objects[actorNativeReactorObjectV3]
	for _, gate := range []struct {
		field            int
		returned, callee string
	}{
		{
			view.StartContinuationImmediateAt,
			"__rtm_actor_reactor_start_return_v3",
			execkernel.ActorReactorFDOwnerStartSymbolV3,
		},
		{
			view.BindChildrenContinuationImmediateAt,
			"__rtm_actor_reactor_bind_children_return_v3",
			execkernel.ActorReactorFDOwnerBindChildrenSymbolV3,
		},
		{
			view.StartupDrainContinuationImmediateAt,
			"__rtm_actor_reactor_startup_drain_return_v3",
			execkernel.ActorReactorStartupDrainSymbolV3,
		},
		{
			view.StartupJoinContinuationImmediateAt,
			"__rtm_actor_reactor_startup_join_return_v3",
			execkernel.ActorReactorStartupJoinSymbolV3,
		},
	} {
		field, err := actorNativeRecordedOffsetV3(gate.field, 2)
		if err != nil {
			return err
		}
		returned, found := index.symbols[gate.returned]
		if !found ||
			returned.location != (NativeOriginLocationV3{
				NativeOriginLocationOrdinaryV3,
				actorNativeChildrenCoordinatorObjectV3,
			}) ||
			returned.symbol.Offset < 4 {
			return fmt.Errorf("Actor native v3: exact reactor coordinator continuation absent")
		}
		if err := actorNativeAddContinuationGateV3(
			sites,
			loc,
			object,
			field-2,
			field,
			NativeOriginPatchMovAbs64V3,
			returned.location,
			returned.symbol.Offset-4,
			index,
			gate.callee,
		); err != nil {
			return err
		}
	}
	if len(view.MemoryCalls) != len(view.MemoryTargetImmediateAt) ||
		len(view.OwnerCalls) != len(view.OwnerTargetImmediateAt) {
		return fmt.Errorf("Actor native v3: reactor lower-owner gate inventory differs")
	}
	for group, edges := range [][]execkernel.ActorReactorNativeCallSiteV3{
		view.MemoryCalls,
		view.OwnerCalls,
	} {
		fields := view.MemoryTargetImmediateAt
		if group == 1 {
			fields = view.OwnerTargetImmediateAt
		}
		for i, edge := range edges {
			if edge.ExpectedTargetImmediateAt != fields[i] {
				return fmt.Errorf("Actor native v3: reactor lower-owner site order differs")
			}
			field, err := actorNativeRecordedOffsetV3(edge.ExpectedTargetImmediateAt, 2)
			if err != nil {
				return err
			}
			call, err := actorNativeRecordedOffsetV3(edge.CallDisplacementAt, 1)
			if err != nil {
				return err
			}
			callee, found := index.calls[actorNativeCallKeyV3{loc, call}]
			returned, present := index.symbols[edge.ReturnSymbol]
			if !found || callee.symbol.Name != edge.TargetSymbol || !callee.symbol.HasSignature ||
				callee.symbol.ParamSlots != 0 ||
				callee.symbol.ReturnSlots != 1 ||
				!present ||
				returned.location != loc ||
				returned.symbol.HasSignature ||
				returned.symbol.Offset != call+4 {
				return fmt.Errorf("Actor native v3: reactor lower-owner exact E8/return/ABI differs")
			}
			if err := actorNativeAddSymbolGateV3(
				sites,
				loc,
				object,
				field-2,
				field,
				NativeOriginPatchMovAbs64V3,
				index,
				edge.TargetSymbol,
				0,
			); err != nil {
				return err
			}
		}
	}
	for _, group := range []struct {
		immediates, leas []int
		name             string
		target           NativeOriginLocationV3
	}{
		{
			view.MainGlobalTargetImmediateAt,
			view.MainGlobalLEADisplacementAt,
			"__tetra_kernel_runtime_global_v1",
			NativeOriginLocationV3{NativeOriginLocationOrdinaryV3, actorNativeKernelCoreObjectV3},
		},
		{
			view.MainWitnessTargetImmediateAt,
			view.MainWitnessLEADisplacementAt,
			"__rtm_actor_lifecycle_enter_witness_v3",
			NativeOriginLocationV3{NativeOriginLocationTrustedV3, 3},
		},
	} {
		if len(group.immediates) == 0 || len(group.immediates) != len(group.leas) {
			return fmt.Errorf("Actor native v3: attached reactor Data gate pair absent")
		}
		for i, raw := range group.immediates {
			field, err := actorNativeRecordedOffsetV3(raw, 2)
			if err != nil {
				return err
			}
			lea, err := actorNativeRecordedOffsetV3(group.leas[i], 3)
			if err != nil {
				return err
			}
			matches := 0
			for _, site := range *sites {
				if site.Source == loc && site.PatchOffset == lea &&
					site.PatchKind == NativeOriginPatchLEARIPRel32V3 &&
					site.TargetKind == NativeOriginTargetDataSymbolV3 &&
					site.Target == group.target &&
					site.TargetSymbol == group.name &&
					site.TargetAddend == 0 {
					matches++
				}
			}
			if matches != 1 {
				return fmt.Errorf("Actor native v3: attached reactor named Data LEA differs")
			}
			if err := actorNativeAddDataSymbolGateV3(
				sites,
				loc,
				object,
				field,
				index,
				group.name,
				group.target,
			); err != nil {
				return err
			}
		}
	}
	for _, raw := range view.OwnedBSSLEADisplacementAt {
		field, err := actorNativeRecordedOffsetV3(raw, 3)
		if err != nil {
			return err
		}
		if _, _, err := actorNativeTemplateV3(
			object.Code,
			field,
			NativeOriginPatchLEARIPRel32V3,
		); err != nil {
			return err
		}
		count := 0
		for _, relocation := range object.Relocs {
			if relocation.Kind == tobj.RelocBSSDisp32 && relocation.At == field && relocation.Name == "" &&
				relocation.Addend == 0 {
				count++
			}
		}
		if count != 1 {
			return fmt.Errorf("Actor native v3: reactor own-BSS placement edge differs")
		}
	}
	if len(view.OwnedBSSLEADisplacementAt) == 0 {
		return fmt.Errorf("Actor native v3: reactor owned image placement absent")
	}
	return nil
}

func actorNativeDeadlineOwnerGatesV3(
	sites *[]NativeOriginSiteV3,
	owner *execkernel.ActorDeadlineInternalOwnerNativeCandidateV2,
	witness *trustedunits.ActorLifecycleWitnessNativeCandidateV3,
	units []trustedunits.RuntimeTrustedUnitV1,
	objects []*tobj.Object,
	index *actorNativeSymbolIndexV3,
) error {
	rows := owner.EntrySitesV2()
	if len(rows) != 7 {
		return fmt.Errorf("Actor native v3: private Deadline owner entry set absent")
	}
	loc := NativeOriginLocationV3{NativeOriginLocationOrdinaryV3, actorNativeDeadlineOwnerObjectV3}
	object := objects[actorNativeDeadlineOwnerObjectV3]
	witnessCalls := 0
	for i, row := range rows {
		returned, found := index.symbols[row.IncomingReturnSymbol]
		caller := NativeOriginLocationV3{NativeOriginLocationOrdinaryV3, actorNativeReactorObjectV3}
		if i == 6 {
			caller = NativeOriginLocationV3{NativeOriginLocationTrustedV3, 1}
		}
		if !found || returned.location != caller || returned.symbol.HasSignature ||
			returned.symbol.Offset < 4 {
			return fmt.Errorf("Actor native v3: private Deadline owner actual incoming CALL absent")
		}
		if err := actorNativeAddContinuationGateV3(
			sites,
			loc,
			object,
			row.ExpectedContinuationImmediate-2,
			row.ExpectedContinuationImmediate,
			NativeOriginPatchMovAbs64V3,
			caller,
			returned.symbol.Offset-4,
			index,
			row.EntrySymbol,
		); err != nil {
			return err
		}
		if i == 0 {
			if row.FrameDelta != 104 || row.GetterFrameDelta != 184 ||
				row.ExpectedReactorStartContinuationImmediate == 0 ||
				row.ExpectedEntryChildrenContinuationImmediate == 0 {
				return fmt.Errorf("Actor native v3: private Deadline owner actual entry stack chain changed")
			}
			start, found := index.symbols["__rtm_actor_reactor_start_return_v3"]
			if !found ||
				start.location != (NativeOriginLocationV3{
					NativeOriginLocationOrdinaryV3,
					actorNativeChildrenCoordinatorObjectV3,
				}) ||
				start.symbol.Offset < 4 {
				return fmt.Errorf("Actor native v3: private Deadline owner reactor start origin absent")
			}
			field := row.ExpectedReactorStartContinuationImmediate
			if err := actorNativeAddContinuationGateV3(
				sites,
				loc,
				object,
				field-2,
				field,
				NativeOriginPatchMovAbs64V3,
				start.location,
				start.symbol.Offset-4,
				index,
				execkernel.ActorReactorFDOwnerStartSymbolV3,
			); err != nil {
				return err
			}
			field = row.ExpectedEntryChildrenContinuationImmediate
			if err := actorNativeAddEntryGateV3(
				sites,
				loc,
				object,
				field-2,
				field,
				NativeOriginPatchMovAbs64V3,
				NativeOriginEntryChildrenV3,
				index,
			); err != nil {
				return err
			}
		} else if row.FrameDelta != 0 ||
			row.GetterFrameDelta != 0 ||
			row.ExpectedReactorStartContinuationImmediate != 0 ||
			row.ExpectedEntryChildrenContinuationImmediate != 0 {
			return fmt.Errorf("Actor native v3: private Deadline owner undeclared entry stack gate")
		}
		for _, call := range row.Calls {
			if err := actorNativeAddSymbolGateV3(
				sites,
				loc,
				object,
				call.ExpectedTargetImmediate-2,
				call.ExpectedTargetImmediate,
				NativeOriginPatchMovAbs64V3,
				index,
				call.TargetSymbol,
				0,
			); err != nil {
				return err
			}
			if err := actorNativeAddSymbolGateV3(
				sites,
				loc,
				object,
				call.CallDisplacement-1,
				call.CallDisplacement,
				NativeOriginPatchCallRel32V3,
				index,
				call.TargetSymbol,
				0,
			); err != nil {
				return err
			}
			if call.TargetSymbol == trustedunits.ActorLifecycleDeadlineOwnerWitnessGetterSymbolV3 {
				if i != 0 {
					return fmt.Errorf("Actor native v3: private Deadline live witness caller changed")
				}
				field, err := witness.DeadlineOwnerGetterContinuationImmediateOffsetV3()
				if err != nil {
					return err
				}
				if err := actorNativeAddContinuationGateV3(
					sites,
					NativeOriginLocationV3{NativeOriginLocationTrustedV3, 3},
					units[3].Object,
					field-2,
					field,
					NativeOriginPatchMovAbs64V3,
					loc,
					call.CallDisplacement,
					index,
					call.TargetSymbol,
				); err != nil {
					return err
				}
				witnessCalls++
			}
		}
	}
	if witnessCalls != 1 {
		return fmt.Errorf("Actor native v3: private Deadline live witness184 CALL absent")
	}
	return nil
}

func actorNativeImageResourceGatesV3(
	sites *[]NativeOriginSiteV3,
	source *ActorTaskMemoryRuntimeImageResourceSourceV3,
	objects []*tobj.Object,
	index *actorNativeSymbolIndexV3,
) error {
	rows, err := source.EntrySitesV3()
	if err != nil {
		return err
	}
	if len(rows) != 1 {
		return fmt.Errorf("Actor native v3: exact static image getter source absent")
	}
	returned, found := index.symbols[ActorRuntimeImageResourceMemoryReturnSymbolV3]
	caller := NativeOriginLocationV3{NativeOriginLocationTrustedV3, 1}
	if !found || returned.location != caller || returned.symbol.HasSignature ||
		returned.symbol.Offset < 4 {
		return fmt.Errorf("Actor native v3: actual Memory static image getter CALL absent")
	}
	field := rows[0].ExpectedContinuationImmediateOffset
	loc := NativeOriginLocationV3{NativeOriginLocationOrdinaryV3, actorNativeImageResourceObjectV3}
	return actorNativeAddContinuationGateV3(
		sites,
		loc,
		objects[actorNativeImageResourceObjectV3],
		field-2,
		field,
		NativeOriginPatchMovAbs64V3,
		caller,
		returned.symbol.Offset-4,
		index,
		ActorRuntimeImageResourceGetterSymbolV3,
	)
}

func actorNativeRecordedOffsetV3(raw int, prefix uint32) (uint32, error) {
	if raw < 0 || uint64(raw) > math.MaxUint32 || uint64(raw) < uint64(prefix) {
		return 0, fmt.Errorf("Actor native v3: constructor-recorded offset exceeds field bounds")
	}
	return uint32(raw), nil
}

// Validation is separate from table construction. It verifies the concrete
// zero instructions, ownership, extents, target ABI and all disjoint fields.
// Its inputs stay private; an exported descriptor copy cannot enter this path.
func actorNativeSortValidateSitesV3(
	sites []NativeOriginSiteV3,
	units []trustedunits.RuntimeTrustedUnitV1,
	objects []*tobj.Object,
) error {
	sort.Slice(sites, func(a, b int) bool {
		left, right := sites[a], sites[b]
		if left.Source.Kind != right.Source.Kind {
			return left.Source.Kind < right.Source.Kind
		}
		if left.Source.Index != right.Source.Index {
			return left.Source.Index < right.Source.Index
		}
		return left.PatchOffset < right.PatchOffset
	})
	get := func(loc NativeOriginLocationV3) (*tobj.Object, error) {
		switch loc.Kind {
		case 1:
			if (loc.Index != 1 && loc.Index != 3) || int(loc.Index) >= len(units) {
				return nil, fmt.Errorf("Actor native v3: trusted native location outside exact pair")
			}
			return units[loc.Index].Object, nil
		case 2:
			if int(loc.Index) >= len(objects) {
				return nil, fmt.Errorf("Actor native v3: ordinary native location outside fixed inventory")
			}
			return objects[loc.Index], nil
		default:
			return nil, fmt.Errorf("Actor native v3: unknown native location kind")
		}
	}
	zero := NativeOriginLocationV3{}
	for i, site := range sites {
		source, err := get(site.Source)
		if err != nil {
			return err
		}
		at, template, err := actorNativeTemplateV3(source.Code, site.PatchOffset, site.PatchKind)
		if err != nil {
			return err
		}
		if site.InstructionOffset != at || !bytes.Equal(template, site.InstructionTemplate) {
			return fmt.Errorf("Actor native v3: exact constructor instruction template changed")
		}
		width := uint64(4)
		if site.PatchKind == NativeOriginPatchMovAbs64V3 {
			width = 8
		}
		if i > 0 && site.Source == sites[i-1].Source {
			previousWidth := uint64(4)
			if sites[i-1].PatchKind == NativeOriginPatchMovAbs64V3 {
				previousWidth = 8
			}
			if uint64(site.PatchOffset) < uint64(sites[i-1].PatchOffset)+previousWidth {
				return fmt.Errorf("Actor native v3: duplicate/overlapping native-origin field")
			}
		}
		for _, relocation := range source.Relocs {
			if relocation.Kind == tobj.RelocDataFuncDisp32 || relocation.Kind == tobj.RelocDataFuncAbs64 ||
				relocation.Kind == tobj.RelocDataDataAbs64 {
				continue
			}
			if actorNativeRangesOverlapV3(uint64(site.PatchOffset), width, uint64(relocation.At), 4) {
				return fmt.Errorf("Actor native v3: native-origin field overlaps ordinary relocation")
			}
		}
		if site.Source.Kind == 1 {
			for _, field := range units[site.Source.Index].Sites {
				if actorNativeRangesOverlapV3(
					uint64(site.PatchOffset),
					width,
					field.PatchOffset,
					uint64(field.PatchWidth),
				) {
					return fmt.Errorf("Actor native v3: native-origin field overlaps protected field")
				}
			}
		}
		switch site.TargetKind {
		case NativeOriginTargetEntryContinuationV3:
			calleeLocation, calleeName, err := actorNativeEntryCalleeIdentityV3(site.EntryContinuation)
			if err != nil {
				return err
			}
			if site.Target != zero || site.TargetSymbol != "" || site.TargetAddend != 0 ||
				site.ContinuationCallOffset != 0 ||
				site.Callee != calleeLocation ||
				site.CalleeSymbol != calleeName ||
				site.PatchKind == NativeOriginPatchCallRel32V3 {
				return fmt.Errorf("Actor native v3: actual-entry gate callee fields are not canonical")
			}
			callee, err := get(site.Callee)
			if err != nil {
				return err
			}
			symbol, err := actorNativeUniqueSymbolV3(callee, site.CalleeSymbol, tobj.SymbolSectionCodeV1)
			if err != nil {
				return err
			}
			if !symbol.HasSignature || uint64(symbol.Offset) >= uint64(len(callee.Code)) {
				return fmt.Errorf("Actor native v3: actual-entry gate callee ABI/extent changed")
			}
		case NativeOriginTargetCodeSymbolV3, NativeOriginTargetDataSymbolV3:
			if site.EntryContinuation != 0 || site.ContinuationCallOffset != 0 || site.Callee != zero ||
				site.CalleeSymbol != "" ||
				site.TargetSymbol == "" {
				return fmt.Errorf("Actor native v3: Code/Data target fields are not canonical")
			}
			target, err := get(site.Target)
			if err != nil {
				return err
			}
			section := tobj.SymbolSectionCodeV1
			extent := len(target.Code)
			if site.TargetKind == NativeOriginTargetDataSymbolV3 {
				section = tobj.SymbolSectionDataV1
				extent = len(target.Data)
				if site.PatchKind == NativeOriginPatchCallRel32V3 {
					return fmt.Errorf("Actor native v3: Data is not a CALL target")
				}
			}
			symbol, err := actorNativeUniqueSymbolV3(target, site.TargetSymbol, section)
			if err != nil {
				return err
			}
			if uint64(symbol.Offset)+uint64(site.TargetAddend) >= uint64(extent) {
				return fmt.Errorf("Actor native v3: target addend outside actual section")
			}
			if site.PatchKind == NativeOriginPatchCallRel32V3 &&
				(!symbol.HasSignature || site.TargetAddend != 0) {
				return fmt.Errorf("Actor native v3: exact CALL target ABI/addend changed")
			}
		case NativeOriginTargetSourceContinuationV3:
			if site.EntryContinuation != 0 || site.TargetSymbol != "" || site.TargetAddend != 0 ||
				site.CalleeSymbol == "" ||
				site.PatchKind == NativeOriginPatchCallRel32V3 {
				return fmt.Errorf("Actor native v3: source continuation fields are not canonical")
			}
			target, err := get(site.Target)
			if err != nil {
				return err
			}
			field := site.ContinuationCallOffset
			if _, _, err := actorNativeTemplateV3(
				target.Code,
				field,
				NativeOriginPatchCallRel32V3,
			); err != nil {
				return err
			}
			callee, err := get(site.Callee)
			if err != nil {
				return err
			}
			symbol, err := actorNativeUniqueSymbolV3(callee, site.CalleeSymbol, tobj.SymbolSectionCodeV1)
			if err != nil {
				return err
			}
			if !symbol.HasSignature {
				return fmt.Errorf("Actor native v3: source continuation callee ABI absent")
			}
			matches := 0
			for _, call := range sites {
				if call.Source == site.Target && call.PatchOffset == field &&
					call.PatchKind == NativeOriginPatchCallRel32V3 &&
					call.TargetKind == NativeOriginTargetCodeSymbolV3 &&
					call.Target == site.Callee &&
					call.TargetSymbol == site.CalleeSymbol &&
					call.TargetAddend == 0 {
					matches++
				}
			}
			for _, call := range target.Relocs {
				if call.Kind == tobj.RelocCallRel32 && call.At == field && call.Name == site.CalleeSymbol &&
					call.Addend == 0 {
					matches++
				}
			}
			if matches != 1 {
				return fmt.Errorf("Actor native v3: source continuation lacks one exact actual E8 target")
			}
		default:
			return fmt.Errorf("Actor native v3: native target kind is not closed")
		}
	}
	return nil
}
func actorNativeRangesOverlapV3(a, an, b, bn uint64) bool { return a < b+bn && b < a+an }

// The coordinator owns all transaction states. Sources never perform local
// abort. Before a reactor CALL can possibly clone, only reverse06..01 abort is
// allowed. After that CALL, cleanup must pass actual cold drain, acquire join,
// private owner retirement and protected Memory admission before reverse abort.
// Any missing proof remains fatal with mappings and charges retained.
func buildActorChildrenCoordinatorNativeV3(identity *runtimeabi.ActorTaskMemoryIdentityCatalogV2,
	bindings *runtimeabi.MemoryActorChildBindingCatalogV2) (*tobj.Object, error) {
	object, _, err := buildActorChildrenCoordinatorWithSitesNativeV3(identity, bindings)
	return object, err
}

func buildActorChildrenCoordinatorWithSitesNativeV3(
	identity *runtimeabi.ActorTaskMemoryIdentityCatalogV2,
	bindings *runtimeabi.MemoryActorChildBindingCatalogV2,
) (*tobj.Object, ActorChildrenCoordinatorProtocolSiteV3, error) {
	root, err := actorNativeCatalogsV3(identity, bindings)
	if err != nil {
		return nil, ActorChildrenCoordinatorProtocolSiteV3{}, err
	}
	profile, err := tobj.NewObjectRequirementProfileV1(
		"linux-x64",
		tobj.ObjectRequirementKernelMemrtV1|tobj.ObjectRequirementOwnerActorTaskV1,
	)
	if err != nil {
		return nil, ActorChildrenCoordinatorProtocolSiteV3{}, err
	}
	object := &tobj.Object{
		Target:             "linux-x64",
		Module:             "__tetra_actor_children_coordinator_native_v3",
		CompilerVersion:    "tetra-actor-children-coordinator-native-v3",
		RequirementProfile: &profile,
		Data:               make([]byte, 64),
	}
	c := &actorNativeCoordinatorEmitterV3{e: &x64.Emitter{}, object: object, root: root}
	e := c.e
	e.Emit(0x55, 0x53, 0x41, 0x54, 0x41, 0x55, 0x41, 0x56, 0xfc)
	e.MovRaxFromRspDisp(40)
	gate := uint32(len(e.Buf))
	e.Emit(0x48, 0x8d, 0x15, 0, 0, 0, 0)
	e.CmpRaxRdx()
	c.refuse = append(c.refuse, e.JnzRel32())
	e.Emit(0x80, 0x78, 0xfb, 0xe8)
	c.refuse = append(c.refuse, e.JnzRel32())
	e.Emit(0x48, 0x63, 0x48, 0xfc, 0x48, 0x01, 0xc1)
	c.named(2, ActorChildrenInitializeNativeSymbolV3, true)
	e.Emit(0x48, 0x39, 0xd1)
	c.refuse = append(c.refuse, e.JnzRel32())
	e.Emit(0x4c, 0x8d, 0x64, 0x24, 48, 0x49, 0xf7, 0xc4, 0x3f, 0, 0, 0)
	c.refuse = append(c.refuse, e.JnzRel32())
	attached, err := trustedunits.EmitActorCoordinatorAttachedMainGuardV3(e)
	if err != nil {
		return nil, ActorChildrenCoordinatorProtocolSiteV3{}, err
	}
	object.Relocs = append(object.Relocs, attached.Relocations...)
	c.refuse = append(c.refuse, attached.RefusalBranches...)
	c.named(3, ActorChildrenCoordinatorSourceSymbolV3, false)
	c.named(13, trustedunits.ActorRuntimeEntrySourceSymbolV3, false)
	c.context()
	for offset := int32(0); offset < 64; offset += 8 {
		c.word(3, offset, 0, false)
	}
	c.phase(0, 1)
	for _, pair := range []struct{ bridge, own int32 }{{40, 8}, {48, 16}, {56, 24}} {
		c.load(0, 13, pair.bridge)
		c.store(3, pair.own, 0)
	}
	for word := 0; word < 4; word++ {
		e.MovRaxImm64(binary.LittleEndian.Uint64(root[8*word:]))
		c.store(3, int32(32+8*word), 0)
	}
	for kind := 1; kind <= 6; kind++ {
		c.call(
			fmt.Sprintf("__rtm_actor_child_source_create_%02d_v3", kind),
			fmt.Sprintf("__rtm_actor_source_create_return_%02d_v3", kind),
		)
		e.TestRaxRax()
		c.abort = append(c.abort, e.JnzRel32())
		c.source(kind, 2, false)
	}
	c.phase(1, 2)
	for kind := 1; kind <= 5; kind++ {
		c.call(
			fmt.Sprintf("__rtm_actor_child_source_initialize_%02d_v3", kind),
			fmt.Sprintf("__rtm_actor_source_initialize_return_%02d_v3", kind),
		)
		e.TestRaxRax()
		c.abort = append(c.abort, e.JnzRel32())
		c.source(kind, 3, false)
	}
	c.protocol.Prepare06CallDisplacementOffset = c.call(
		"__rtm_actor_child_source_prepare_06_v3",
		"__rtm_actor_source_prepare_return_06_v3",
	)
	e.TestRaxRax()
	c.abort = append(c.abort, e.JnzRel32())
	c.source(6, 2, false)
	// Crossing this CALL forbids the generic reverse-abort path. Even a
	// nonzero return can follow an armed or possible-positive clone.
	c.protocol.StartCallDisplacementOffset = c.call(
		"__tetra_actor_reactor_fd_owner_start_candidate_v3",
		"__rtm_actor_reactor_start_return_v3",
	)
	e.TestRaxRax()
	c.startup = append(c.startup, e.JnzRel32())
	c.protocol.Finalize06CallDisplacementOffset = c.call(
		"__rtm_actor_child_source_finalize_06_v3",
		"__rtm_actor_source_initialize_return_06_v3",
	)
	e.TestRaxRax()
	c.startup = append(c.startup, e.JnzRel32())
	beforeSource := len(c.abort)
	c.source(6, 3, false)
	c.startup = append(c.startup, c.abort[beforeSource:]...)
	c.abort = c.abort[:beforeSource]
	c.phase(2, 3)
	c.load(7, 3, 16)
	c.load(6, 3, 24)
	c.load(2, 3, 8)
	c.protocol.CommitCallDisplacementOffset = c.call(
		memrt.ActorChildNativeCommitSymbolV2,
		"__rtm_actor_children_commit_return_v3",
	)
	e.TestRaxRax()
	c.startup = append(c.startup, e.JnzRel32())
	c.protocol.CommittedPhaseInstructionOffset = c.phase(3, 4)
	c.protocol.ReaderBindCallDisplacementOffset = c.call(
		"__tetra_actor_reactor_fd_owner_bind_children_candidate_v3",
		"__rtm_actor_reactor_bind_children_return_v3",
	)
	e.TestRaxRax()
	c.fatal = append(c.fatal, e.JnzRel32())
	e.XorEaxEax()
	success := e.JmpRel32()
	startupAt := len(e.Buf)
	// Source controls stay CREATED/INITIALIZED while cold shutdown runs. The
	// actual Memory reclaim below the reactor join must prove OPEN1, masks,
	// virgin readers/copies, complete FD census and private owner retirement.
	// A possible-positive clone or normal-stack join alone is insufficient.
	c.load(0, 3, 0)
	e.CmpRaxImm32(2)
	startupFromInit := e.JzRel32()
	e.CmpRaxImm32(3)
	c.fatal = append(c.fatal, e.JnzRel32())
	c.phase(3, 5)
	startupFromExposure := e.JmpRel32()
	startupInitAt := len(e.Buf)
	c.phase(2, 5)
	startupDrainAt := len(e.Buf)
	c.protocol.StartupDrainCallDisplacementOffset = c.call(
		"__tetra_actor_reactor_fd_owner_startup_drain_candidate_v3",
		"__rtm_actor_reactor_startup_drain_return_v3",
	)
	e.TestRaxRax()
	c.fatal = append(c.fatal, e.JnzRel32())
	c.protocol.StartupJoinCallDisplacementOffset = c.call(
		"__tetra_actor_reactor_fd_owner_startup_join_candidate_v3",
		"__rtm_actor_reactor_startup_join_return_v3",
	)
	e.TestRaxRax()
	c.fatal = append(c.fatal, e.JnzRel32())
	startupToAbortRows := e.JmpRel32()
	abortAt := len(e.Buf)
	// The phase can be CREATE_PASS or INITIALIZE_PASS. No possible-clone
	// branch reaches this block. The Memory receiver independently enforces
	// exact pending masks and its native clone-owner ledger lifetime guard.
	c.load(0, 3, 0)
	e.CmpRaxImm32(1)
	fromCreate := e.JzRel32()
	e.CmpRaxImm32(2)
	c.fatal = append(c.fatal, e.JnzRel32())
	c.phase(2, 5)
	fromInit := e.JmpRel32()
	createAbortAt := len(e.Buf)
	c.phase(1, 5)
	abortRowsAt := len(e.Buf)
	for kind := 6; kind >= 1; kind-- {
		c.named(14, fmt.Sprintf("__rtm_actor_child_source_%02d_v3", kind), false)
		c.load(0, 14, 64)
		e.CmpRaxImm32(2)
		created := e.JzRel32()
		e.CmpRaxImm32(3)
		initialized := e.JzRel32()
		e.CmpRaxImm32(0)
		virgin := e.JzRel32()
		e.CmpRaxImm32(1)
		claiming := e.JzRel32()
		e.CmpRaxImm32(6)
		failed := e.JzRel32()
		c.fatal = append(c.fatal, e.JmpRel32())
		abortOneAt := len(e.Buf)
		c.e.MovEdxImm32(4)
		c.e.Emit(0xf0, 0x49, 0x0f, 0xb1, 0x56, 64)
		c.fatal = append(c.fatal, e.JnzRel32())
		c.load(7, 14, 24)
		c.protocol.AbortCallDisplacementOffsets[kind-1] = c.call(
			memrt.ActorChildNativeAbortSymbolV2,
			fmt.Sprintf("__rtm_actor_child_coordinator_abort_return_%02d_v3", kind),
		)
		e.TestRaxRax()
		c.fatal = append(c.fatal, e.JnzRel32())
		e.MovEaxImm32(4)
		e.MovEdxImm32(5)
		e.Emit(0xf0, 0x49, 0x0f, 0xb1, 0x56, 64)
		c.fatal = append(c.fatal, e.JnzRel32())
		nextAt := len(e.Buf)
		for _, at := range []int{created, initialized} {
			if err := x64.PatchRel32(e.Buf, at, abortOneAt); err != nil {
				return nil, ActorChildrenCoordinatorProtocolSiteV3{}, err
			}
		}
		for _, at := range []int{virgin, claiming, failed} {
			if err := x64.PatchRel32(e.Buf, at, nextAt); err != nil {
				return nil, ActorChildrenCoordinatorProtocolSiteV3{}, err
			}
		}
	}
	c.phase(5, 6)
	failureAt := len(e.Buf)
	e.MovEaxImm32(1)
	returnAt := len(e.Buf)
	c.protocol.FailureReturnEpilogueOffset = uint32(returnAt)
	e.Emit(0x41, 0x5e, 0x41, 0x5d, 0x41, 0x5c, 0x5b, 0x5d, 0xc3)
	// The real entry checks this nonzero result before any retained bind or
	// continuation and reaches its existing exit_group231 fence. Preserve the
	// exact CALL/RET shadow-stack chain. This is no cleanup or join success.
	fatalAt := len(e.Buf)
	c.protocol.FatalStatusInstructionOffset = uint32(fatalAt)
	e.MovEaxImm32(1)
	fatalReturn := e.JmpRel32()
	c.protocol.FatalReturnJumpDisplacementOffset = uint32(fatalReturn)
	for _, at := range c.refuse {
		if err := x64.PatchRel32(e.Buf, at, failureAt); err != nil {
			return nil, ActorChildrenCoordinatorProtocolSiteV3{}, err
		}
	}
	for _, at := range c.abort {
		if err := x64.PatchRel32(e.Buf, at, abortAt); err != nil {
			return nil, ActorChildrenCoordinatorProtocolSiteV3{}, err
		}
	}
	for _, at := range c.startup {
		if err := x64.PatchRel32(e.Buf, at, startupAt); err != nil {
			return nil, ActorChildrenCoordinatorProtocolSiteV3{}, err
		}
	}
	for _, at := range c.fatal {
		if err := x64.PatchRel32(e.Buf, at, fatalAt); err != nil {
			return nil, ActorChildrenCoordinatorProtocolSiteV3{}, err
		}
	}
	for _, p := range []struct{ at, to int }{
		{success, returnAt},
		{fatalReturn, returnAt},
		{fromCreate, createAbortAt},
		{fromInit, abortRowsAt},
		{startupFromInit, startupInitAt},
		{startupFromExposure, startupDrainAt},
		{startupToAbortRows, abortRowsAt},
	} {
		if err := x64.PatchRel32(e.Buf, p.at, p.to); err != nil {
			return nil, ActorChildrenCoordinatorProtocolSiteV3{}, err
		}
	}
	mainAt := len(e.Buf)
	e.Emit(0x0f, 0x0b)
	object.Code = e.Buf
	object.Symbols = append(
		object.Symbols,
		tobj.Symbol{
			Name:         ActorChildrenInitializeNativeSymbolV3,
			Section:      tobj.SymbolSectionCodeV1,
			HasSignature: true,
			ReturnSlots:  1,
		},
		tobj.Symbol{
			Name:         ActorRetainedNativeFatalMainSymbolV3,
			Section:      tobj.SymbolSectionCodeV1,
			Offset:       uint32(mainAt),
			HasSignature: true,
			ReturnSlots:  1,
		},
		tobj.Symbol{
			Name:    ActorChildrenEntryExpectedReturnGateSymbolV3,
			Section: tobj.SymbolSectionCodeV1,
			Offset:  gate,
		},
		tobj.Symbol{Name: ActorChildrenCoordinatorSourceSymbolV3, Section: tobj.SymbolSectionDataV1},
	)
	c.protocol.Source = NativeOriginLocationV3{
		NativeOriginLocationOrdinaryV3,
		actorNativeChildrenCoordinatorObjectV3,
	}
	if _, err := tobj.MarshalObject(object); err != nil {
		return nil, ActorChildrenCoordinatorProtocolSiteV3{}, err
	}
	return object, c.protocol, nil
}

type actorNativeCoordinatorEmitterV3 struct {
	e                             *x64.Emitter
	object                        *tobj.Object
	root                          [32]byte
	protocol                      ActorChildrenCoordinatorProtocolSiteV3
	refuse, abort, startup, fatal []int
}

func (c *actorNativeCoordinatorEmitterV3) load(reg, base byte, offset int32) {
	c.mem(0x8b, reg, base, offset)
}
func (c *actorNativeCoordinatorEmitterV3) store(base byte, offset int32, reg byte) {
	c.mem(0x89, reg, base, offset)
}
func (c *actorNativeCoordinatorEmitterV3) mem(op, reg, base byte, offset int32) {
	rex := byte(0x48)
	if reg >= 8 {
		rex |= 4
	}
	if base >= 8 {
		rex |= 1
	}
	c.e.Emit(rex, op, 0x80|(reg&7)<<3|(base&7))
	if base&7 == 4 {
		c.e.Emit(0x24)
	}
	c.e.Buf = binary.LittleEndian.AppendUint32(c.e.Buf, uint32(offset))
}
func (c *actorNativeCoordinatorEmitterV3) named(reg byte, name string, code bool) {
	rex := byte(0x48)
	if reg >= 8 {
		rex |= 4
	}
	c.e.Emit(rex, 0x8d, 0x05|(reg&7)<<3, 0, 0, 0, 0)
	kind := tobj.RelocDataDisp32
	if code {
		kind = tobj.RelocFuncAddrDisp32
	}
	c.object.Relocs = append(
		c.object.Relocs,
		tobj.Reloc{Kind: kind, At: uint32(len(c.e.Buf) - 4), Name: name},
	)
}
func (c *actorNativeCoordinatorEmitterV3) call(name, returned string) uint32 {
	c.e.Emit(0xe8, 0, 0, 0, 0)
	c.object.Relocs = append(
		c.object.Relocs,
		tobj.Reloc{Kind: tobj.RelocCallRel32, At: uint32(len(c.e.Buf) - 4), Name: name},
	)
	c.object.Symbols = append(
		c.object.Symbols,
		tobj.Symbol{Name: returned, Section: tobj.SymbolSectionCodeV1, Offset: uint32(len(c.e.Buf))},
	)
	return uint32(len(c.e.Buf) - 4)
}
func (c *actorNativeCoordinatorEmitterV3) word(base byte, offset int32, value uint64, fatal bool) {
	c.load(0, base, offset)
	c.e.MovRdxImm64(value)
	c.e.CmpRaxRdx()
	at := c.e.JnzRel32()
	if fatal {
		c.fatal = append(c.fatal, at)
	} else {
		c.refuse = append(c.refuse, at)
	}
}

func (c *actorNativeCoordinatorEmitterV3) same(
	base byte,
	offset int32,
	other byte,
	otherOffset int32,
	fatal bool,
) {
	c.load(0, base, offset)
	c.load(2, other, otherOffset)
	c.e.CmpRaxRdx()
	at := c.e.JnzRel32()
	if fatal {
		c.fatal = append(c.fatal, at)
	} else {
		c.refuse = append(c.refuse, at)
	}
}
func (c *actorNativeCoordinatorEmitterV3) phase(old, next uint32) uint32 {
	at := uint32(len(c.e.Buf))
	c.e.MovEaxImm32(old)
	c.e.MovEdxImm32(next)
	c.e.Emit(0xf0, 0x48, 0x0f, 0xb1, 0x13)
	c.fatal = append(c.fatal, c.e.JnzRel32())
	return at
}
func (c *actorNativeCoordinatorEmitterV3) context() {
	c.word(13, 0, 2, false)
	for _, pair := range []struct{ bridge, frame int32 }{{32, 600}, {64, 0}, {72, 8}} {
		c.same(13, pair.bridge, 12, pair.frame, false)
	}
	c.load(0, 13, 32)
	c.e.TestRaxRax()
	c.refuse = append(c.refuse, c.e.JzRel32())
	c.e.Emit(0x48, 0xa9, 0xff, 0x0f, 0, 0)
	c.refuse = append(c.refuse, c.e.JnzRel32())
	c.e.AddRaxImm32(128)
	c.refuse = append(c.refuse, c.e.JbRel32())
	c.e.Emit(0x49, 0x89, 0xc6)
	c.word(14, 0, 2<<32|2, false)
	for _, pair := range []struct{ row, bridge int32 }{{8, 40}, {16, 48}, {24, 56}} {
		c.same(14, pair.row, 13, pair.bridge, false)
		c.load(0, 14, pair.row)
		c.e.TestRaxRax()
		c.refuse = append(c.refuse, c.e.JzRel32())
	}
	for word := 0; word < 4; word++ {
		c.word(14, int32(32+8*word), binary.LittleEndian.Uint64(c.root[8*word:]), false)
	}
	c.word(13, 112, 0, false)
	c.word(13, 120, 0, false)
	c.word(13, 0, 2, false)
}
func (c *actorNativeCoordinatorEmitterV3) source(kind int, state uint64, fatal bool) {
	before := len(c.refuse)
	c.named(14, fmt.Sprintf("__rtm_actor_child_source_%02d_v3", kind), false)
	c.word(14, 64, state, false)
	c.same(14, 72, 3, 8, false)
	c.same(14, 32, 3, 16, false)
	c.same(14, 40, 3, 24, false)
	c.word(14, 112, 0, false)
	c.word(14, 120, 0, false)
	if fatal {
		c.fatal = append(c.fatal, c.refuse[before:]...)
	} else {
		c.abort = append(c.abort, c.refuse[before:]...)
	}
	c.refuse = c.refuse[:before]
}
