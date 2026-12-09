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
	"tetra_language/compiler/ir/format/tobj"
	"tetra_language/compiler/runtime/buildruntime/execkernel"
	"tetra_language/compiler/runtime/buildruntime/memrt"
	"tetra_language/compiler/runtime/buildruntime/trustedunits"
	"tetra_language/compiler/runtime/runtimeabi"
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
