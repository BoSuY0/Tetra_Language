package memrt

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"tetra_language/compiler/codegen/backend/x64"
	"tetra_language/compiler/ir/format/tobj"
	"tetra_language/compiler/runtime/runtimeabi"
)

// This is a distinct compiler-private successor. Its ledger256, phase meaning
// and source identity are not a V1 ledger. The public normal lease64, fixed
// reactor WorkerShadow row64 and guarded extent270336 remain unchanged.
const (
	KernelNormalStackCloneOwnerCreateSymbolV2 = "__memrt_kernel_normal_stack_create_" +
		"clone_owner_candidate_v2"
	KernelNormalStackCloneOwnerArmSymbolV2 = "__memrt_kernel_normal_stack_arm_clone_" +
		"owner_candidate_v2"
	KernelNormalStackCloneOwnerResultSymbolV2 = "__memrt_kernel_normal_stack_result_" +
		"clone_owner_candidate_v2"
	KernelNormalStackCloneOwnerAbortSymbolV2 = "__memrt_kernel_normal_stack_abort_" +
		"clone_owner_candidate_v2"
	KernelNormalStackCloneOwnerReclaimSymbolV2 = "__memrt_kernel_normal_stack_reclaim_" +
		"clone_owner_candidate_v2"
	KernelNormalStackCloneOwnerBindChildrenSymbolV2 = "__memrt_kernel_normal_stack_bind_" +
		"children_clone_owner_candidate_v2"
	KernelNormalStackCloneOwnerOutputSymbolV2 = "__memrt_kernel_normal_stack_output_" +
		"clone_owner_candidate_v2"
	KernelNormalStackCloneOwnerLedgerSymbolV2 = "__memrt_kernel_normal_stack_clone_" +
		"owner_ledger_candidate_v2"
	KernelNormalStackCloneOwnerRootSlotSymbolV2 = "__rtm_kernel_normal_stack_clone_owner_" +
		"root_slot_candidate_v2"
	KernelNormalStackCloneOwnerFDSourceSymbolV2 = "__tetra_actor_reactor_fd_owner_source_candidate_v3"
	KernelNormalStackCloneOwnerSourceSymbolV2   = "__tetra_actor_reactor_clone_source_candidate_v3"
	KernelNormalStackCloneOwnerCaptureSymbolV2  = "__tetra_actor_retained_main_source_candidate_v2"
	KernelNormalStackCloneOwnerReaderSymbolV2   = "__tetra_actor_reactor_mapping_reader_" +
		"source_candidate_v3"
	KernelNormalStackCloneOwnerStartupJoinedSymbolV2 = "__tetra_actor_reactor_startup_joined_" +
		"source_candidate_v3"
	KernelNormalStackCloneOwnerDrainSymbolV2 = "__tetra_actor_reactor_fd_drain_source_" +
		"candidate_v3"
	KernelNormalStackCloneOwnerInternalOwnerSymbolV2 = "__tetra_kernel_deadline_internal_" +
		"owner_source_candidate_v2"
	KernelNormalStackCloneOwnerInternalOwnerGetterSymbolV2 = "__tetra_kernel_deadline_internal_" +
		"owner_source_get_candidate_v2"
	KernelNormalStackCloneOwnerInternalOwnerReturnSymbolV2 = "__memrt_kernel_deadline_internal_" +
		"owner_get_return_candidate_v2"
	KernelNormalStackCloneOwnerImageResourceGetterSymbolV2 = "__rtm_actor_runtime_image_resource_" +
		"get_v3"
	KernelNormalStackCloneOwnerImageResourceReturnSymbolV2 = "__memrt_actor_runtime_image_resource_" +
		"get_return_candidate_v2"
	KernelNormalStackCloneOwnerLedgerBytesV2 = 256
	KernelNormalStackCloneOwnerDataBytesV2   = 320
)

const (
	cloneStackDomainLocalV2 int32 = -8 - 8*iota
	cloneStackAuthorityLocalV2
	cloneStackRowLocalV2
	cloneStackGenerationLocalV2
	cloneStackOutputLocalV2
	cloneStackRootLocalV2
	cloneStackLedgerLocalV2
	cloneStackFSLocalV2
	cloneStackBaseLocalV2
	cloneStackStatusLocalV2
	cloneStackLockedLocalV2
	cloneStackTokenLocalV2
	cloneStackMainTIDLocalV2
	cloneStackSourceLocalV2
	cloneStackIssuerLocalV2
	cloneStackCaptureLocalV2
	cloneStackFDSourceLocalV2
	cloneStackRuntimeGenerationLocalV2
	cloneStackContextGenerationLocalV2
	cloneStackShadowRowLocalV2
	cloneStackPIDTIDLocalV2
	cloneStackJoinLocalV2
	cloneStackRawResultLocalV2
	cloneStackDirectoryHeldLocalV2
	cloneStackOSErrorLocalV2
	cloneStackReaderSourceLocalV2
	cloneStackStartupSourceLocalV2
	cloneStackFDDrainLocalV2
)

// These locals follow the existing domainActor authentication frame. They are
// private to the distinct V2 emitter and do not change a public record.
const (
	cloneStackChildLedgerLocalV2      int32 = -680
	cloneStackChildRowLocalV2         int32 = -688
	cloneStackChildSourceLocalV2      int32 = -696
	cloneStackChildCopyLocalV2        int32 = -704
	cloneStackChildMaskLocalV2        int32 = -712
	cloneStackCapTableLocalV2         int32 = -720
	cloneStackRegTableLocalV2         int32 = -728
	cloneStackInternalOwnerLocalV2    int32 = -736
	cloneStackFinalFSLocalV2          int32 = -744
	cloneStackKernelGlobalLocalV2     int32 = -752
	cloneStackCaptureFrameLocalV2     int32 = -760
	cloneStackAuthorityControlLocalV2 int32 = -768
	cloneStackImageResourceLocalV2    int32 = -776
)

const cloneStackFrameBytesV2 = 896

const (
	cloneStackLedgerStateOffsetV2           int32 = 0
	cloneStackLedgerRootGenerationV2        int32 = 8
	cloneStackLedgerActivationV2            int32 = 16
	cloneStackLedgerTokenV2                 int32 = 24
	cloneStackLedgerMappingBaseV2           int32 = 32
	cloneStackLedgerMappingExtentV2         int32 = 40
	cloneStackLedgerProcessDomainV2         int32 = 48
	cloneStackLedgerProcessAuthorityV2      int32 = 56
	cloneStackLedgerMainTIDV2               int32 = 64
	cloneStackLedgerChargedBytesV2          int32 = 72
	cloneStackLedgerGuardBytesV2            int32 = 80
	cloneStackLedgerContextGenerationV2     int32 = 88
	cloneStackLedgerIssuerV2                int32 = 96
	cloneStackLedgerPositiveTIDV2           int32 = 104
	cloneStackLedgerRuntimeGenerationV2     int32 = 112
	cloneStackLedgerCloneSourceV2           int32 = 120
	cloneStackLedgerCaptureV2               int32 = 128
	cloneStackLedgerPIDTIDV2                int32 = 136
	cloneStackLedgerShadowRowV2             int32 = 144
	cloneStackLedgerJoinSourceV2            int32 = 152
	cloneStackLedgerRawCloneResultV2        int32 = 160
	cloneStackLedgerReaderBoundV2           int32 = 168
	cloneStackLedgerStartupJoinedV2         int32 = 176
	cloneStackLedgerStartupChildLedgerV2    int32 = 184
	cloneStackLedgerStartupChildDomainV2    int32 = 192
	cloneStackLedgerStartupChildAuthorityV2 int32 = 200
	cloneStackLedgerStartupChildMaskV2      int32 = 208
)

const (
	cloneStackEmptyV2                      uint64 = 0
	cloneStackLiveV2                       uint64 = 1
	cloneStackAbortInflightV2              uint64 = 2
	cloneStackArmedV2                      uint64 = 3
	cloneStackRunningV2                    uint64 = 4
	cloneStackFailedUnmapInflightV2        uint64 = 5
	cloneStackJoinedUnmapInflightV2        uint64 = 6
	cloneStackRetiredV2                    uint64 = 7
	cloneStackCreateInflightV2             uint64 = 8
	cloneStackIssuedActivationGenerationV2 uint64 = 0x0000010000000001
	cloneStackIssuedContextGenerationV2    uint64 = 0x0000020000000001
)

// These copied observations describe actual instructions emitted by this
// constructor. They grant no origin, role, permit or runtime authority.
type KernelNormalStackCloneOwnerReceiverCompareV2 struct {
	SourceSymbol       string
	SourceAddend       int32
	SourceOffset       int32
	LoadOffset         uint32
	LiteralOffset      uint32
	LiteralFieldOffset uint32
	CompareOffset      uint32
	LoadTemplate       [7]byte
	LiteralTemplate    [10]byte
	CompareTemplate    [3]byte
}

type KernelNormalStackCloneOwnerReceiverEntryV2 struct {
	Name       string
	CodeOffset uint32
	CodeBytes  uint32
	Capture    KernelNormalStackCloneOwnerReceiverCompareV2
	Activation KernelNormalStackCloneOwnerReceiverCompareV2
	Context    KernelNormalStackCloneOwnerReceiverCompareV2
	Final      KernelNormalStackCloneOwnerReceiverFinalV2
}

// Final records constructor-owned recheck and refusal instructions. It is a
// copied source observation, not synchronization, provenance or admission.
type KernelNormalStackCloneOwnerReceiverFinalV2 struct {
	BeginOffset, ChildSetOffset, ReaderOffset, RuntimeOffset            uint32
	CloneOffset, ShadowOffset, OwnerOffset, DrainOffset, ResourceOffset uint32

	FenceOffset, FenceTarget, NextMutationOffset uint32
	FenceTemplate                                [10]byte
	Capture                                      KernelNormalStackCloneOwnerReceiverCompareV2
	Activation                                   KernelNormalStackCloneOwnerReceiverCompareV2
	Context                                      KernelNormalStackCloneOwnerReceiverCompareV2
}

type kernelNormalStackCloneOwnerEmitterV2 struct {
	e                   *x64.Emitter
	relocs              *[]tobj.Reloc
	symbols             *[]tobj.Symbol
	end                 int
	operation           string
	returnName          string
	runtimeDigest       [32]byte
	childDescriptors    [runtimeabi.MemoryActorChildCountV1]runtimeabi.MemoryActorChildDescriptorV1
	internalOwnerDigest [32]byte
	imageOriginDigest   [32]byte
	imagePolicyDigest   [32]byte
	resourceKind        kernelNormalStackCloneOwnerResourceKindV3
	receiverSite        *KernelNormalStackCloneOwnerReceiverEntryV2
	dataKind            kernelNormalStackCloneOwnerDataKindV3
}

// BuildLinuxX64KernelNormalStackCloneOwnerCandidateV2 emits real charged mmap,
// guarded center protection, irreversible pre-clone ownership, native result
// admission, and retained-native-join-only release. The constructor remains
// unselected. The caller source and its syscall sites must come from the exact
// replayed reactor constructor in the same final image; a token or zero TID is
// never an exit proof. Reader publication and startup reclaim have final
// BUSY fences until actual whole-image writer/origin/accounting closure is
// bound. READY/runtime-drain admission remains closed.
func BuildLinuxX64KernelNormalStackCloneOwnerCandidateV2(
	identity *runtimeabi.ActorTaskMemoryIdentityCatalogV2,
	bindings *runtimeabi.MemoryActorChildBindingCatalogV2,
) (*tobj.Object, error) {
	object, _, err := buildLinuxX64KernelNormalStackCloneOwnerCandidateV2(identity, bindings)
	return object, err
}

// LinuxX64KernelNormalStackCloneOwnerReceiverSitesV2 replays the complete fixed
// constructor and validates its actual instruction templates and Code extents.
// The detached observations accept no caller site table or source object.
func LinuxX64KernelNormalStackCloneOwnerReceiverSitesV2(
	identity *runtimeabi.ActorTaskMemoryIdentityCatalogV2,
	bindings *runtimeabi.MemoryActorChildBindingCatalogV2,
) ([]KernelNormalStackCloneOwnerReceiverEntryV2, error) {
	_, sites, err := buildLinuxX64KernelNormalStackCloneOwnerCandidateV2(identity, bindings)
	if err != nil {
		return nil, err
	}
	return append([]KernelNormalStackCloneOwnerReceiverEntryV2(nil), sites...), nil
}

func buildLinuxX64KernelNormalStackCloneOwnerCandidateV2(
	identity *runtimeabi.ActorTaskMemoryIdentityCatalogV2,
	bindings *runtimeabi.MemoryActorChildBindingCatalogV2,
) (*tobj.Object, []KernelNormalStackCloneOwnerReceiverEntryV2, error) {
	return buildLinuxX64KernelNormalStackCloneOwnerForResourceV3(
		identity,
		bindings,
		cloneStackStaticImageResourceV2,
	)
}

// The two concrete constructors select a closed compiler-owned resource kind.
// No caller object, policy digest, getter, callback or runtime flag enters it.
func buildLinuxX64KernelNormalStackCloneOwnerForResourceV3(
	identity *runtimeabi.ActorTaskMemoryIdentityCatalogV2,
	bindings *runtimeabi.MemoryActorChildBindingCatalogV2,
	resourceKind kernelNormalStackCloneOwnerResourceKindV3,
) (*tobj.Object, []KernelNormalStackCloneOwnerReceiverEntryV2, error) {
	if !validKernelNormalStackCloneOwnerResourceKindV3(resourceKind) {
		return nil, nil, fmt.Errorf("clone stack: unknown compiler resource kind")
	}
	if err := identity.VerifyV2(); err != nil {
		return nil, nil, err
	}
	if err := bindings.VerifyV2(); err != nil {
		return nil, nil, err
	}
	integrated, ok := identity.LeafV2(runtimeabi.ActorTaskMemoryIntegratedV2)
	if !ok || integrated.SuccessorDigest == ([32]byte{}) {
		return nil, nil, fmt.Errorf("clone stack v2: successor Runtime identity absent")
	}
	internalOwnerDigest := runtimeabi.KernelDeadlineInternalOwnerContractDigestV2()
	// Fixed approved successor expectation only. The higher buildruntime
	// resource constructor independently replays its actual reactor wire.
	imageOriginDigest, err := tobj.ParseContractDigest("sha256:6ae06ffe9e5656df432392d5a2933949d89bfc3214b4f95a4eacdfbefeb5f2f5")
	if err != nil {
		return nil, nil, err
	}
	imagePolicyDigest := sha256.Sum256(
		[]byte("domain=domain:process\nplacement=static\ngrade=M2\nlifetime=image\ncredit=none\n"),
	)
	if resourceKind == cloneStackProcessImageResourceV3 {
		if err := verifyKernelNormalStackCloneOwnerProcessImageABIV3(); err != nil {
			return nil, nil, err
		}
		imageOriginDigest = runtimeabi.RuntimeProcessImageResourceNativeOriginDigestV2()
		imagePolicyDigest = runtimeabi.RuntimeProcessImageResourcePolicyDigestV2()
	}
	if internalOwnerDigest == ([32]byte{}) {
		return nil, nil, fmt.Errorf("clone stack v2: approved private Kernel owner contract absent")
	}
	var childDescriptors [runtimeabi.MemoryActorChildCountV1]runtimeabi.MemoryActorChildDescriptorV1
	for kind := runtimeabi.MemoryActorChildKindV1(1); kind <= 6; kind++ {
		binding, present := bindings.BindingV2(kind)
		parent, frozen := runtimeabi.MemoryActorChildDescriptorForKindV1(kind)
		if !present || !frozen || binding.ParentDescriptor != parent ||
			binding.IdentityCatalogDigest != identity.DigestV2() {
			return nil, nil, fmt.Errorf("clone stack v2: exact source catalog differs")
		}
		parent.LayoutDigest = binding.Source.SuccessorDigest
		childDescriptors[int(kind)-1] = parent
	}
	if runtimeabi.KernelNormalStackCandidateReactorRowV1 != 64 ||
		runtimeabi.KernelNormalStackCandidateLeaseBytesV1 != 64 ||
		runtimeabi.KernelNormalStackCandidateExtentV1 != 270336 ||
		runtimeabi.KernelNormalStackCandidateGuardBytesV1 != 8192 ||
		runtimeabi.KernelNormalStackCandidateUsableBytesV1 != 262144 {
		return nil, nil, fmt.Errorf("clone stack v2: unchanged public geometry differs")
	}
	profile, err := tobj.NewObjectRequirementProfileV1(
		"linux-x64",
		tobj.ObjectRequirementKernelMemrtV1,
	)
	if err != nil {
		return nil, nil, err
	}
	object := &tobj.Object{
		Target: "linux-x64", Module: "__memrt_kernel_normal_stack_clone_owner_candidate_v2",
		CompilerVersion:    "tetra-memrt-kernel-normal-stack-clone-owner-candidate-v2",
		RequirementProfile: &profile, Data: make([]byte, KernelNormalStackCloneOwnerDataBytesV2),
		BSSBytes: linuxX64MemoryLifecycleBSSBytes, BSSAlign: linuxX64MemoryLifecycleBSSAlign,
	}
	if resourceKind == cloneStackProcessImageResourceV3 {
		object.Module = "__memrt_kernel_normal_stack_clone_owner_process_image_candidate_v3"
		object.CompilerVersion = "tetra-memrt-kernel-normal-stack-clone-owner-process-image-candidate-v3"
	}
	e := &x64.Emitter{}
	var receiverSites []KernelNormalStackCloneOwnerReceiverEntryV2
	for _, operation := range []struct {
		name, ret string
		emit      func(*kernelNormalStackCloneOwnerEmitterV2)
	}{
		{
			KernelNormalStackCloneOwnerCreateSymbolV2,
			"__tetra_actor_reactor_stack_create_return_v3",
			(*kernelNormalStackCloneOwnerEmitterV2).emitCreateV2,
		},
		{
			KernelNormalStackCloneOwnerArmSymbolV2,
			"__tetra_actor_reactor_stack_arm_return_v3",
			(*kernelNormalStackCloneOwnerEmitterV2).emitArmV2,
		},
		{
			KernelNormalStackCloneOwnerResultSymbolV2,
			"__tetra_actor_reactor_stack_result_return_v3",
			(*kernelNormalStackCloneOwnerEmitterV2).emitResultV2,
		},
		{
			KernelNormalStackCloneOwnerAbortSymbolV2,
			"__tetra_actor_reactor_stack_abort_return_v3",
			(*kernelNormalStackCloneOwnerEmitterV2).emitAbortV2,
		},
		{
			kernelNormalStackCloneOwnerReclaimNameForResourceV3(resourceKind),
			"__tetra_actor_reactor_stack_reclaim_return_v3",
			(*kernelNormalStackCloneOwnerEmitterV2).emitReclaimV2,
		},
		{
			KernelNormalStackCloneOwnerBindChildrenSymbolV2,
			"__tetra_actor_reactor_stack_bind_children_return_v3",
			(*kernelNormalStackCloneOwnerEmitterV2).emitBindChildrenV2,
		},
	} {
		digest := sha256.Sum256([]byte(fmt.Sprintf(
			"tetra.memrt.kernel-normal-stack-clone-owner-private.v2\nname=%s\nparams=0\nreturns="+
				"1\nidentity=%x\nbindings=%x\ninternal-owner=%x\nledger=256\nlease=64\nreader168="+
				"oneway\nstartup176=all-six-no-borrow\ncapture=2\nactivation=%016x\ncontext=%016x\nfinal="+
				"locked-runtime-source-recheck\nbind=busy-until-writer-origin-closure\nreclaim=busy-until-"+
				"resource-origin-closure\nimage-resource=own-getter-static-row192-v3\n",
			operation.name,
			identity.DigestV2(),
			bindings.DigestV2(),
			internalOwnerDigest,
			cloneStackIssuedActivationGenerationV2,
			cloneStackIssuedContextGenerationV2,
		)))
		if resourceKind == cloneStackProcessImageResourceV3 &&
			operation.name == KernelNormalStackCloneOwnerProcessImageReclaimSymbolV3 {
			digest = kernelNormalStackCloneOwnerProcessImageReclaimDigestV3(
				identity,
				bindings,
				internalOwnerDigest,
			)
		}
		object.Symbols = append(object.Symbols, tobj.Symbol{
			Name:              operation.name,
			Section:           tobj.SymbolSectionCodeV1,
			Offset:            uint32(len(e.Buf)),
			HasSignature:      true,
			ParamSlots:        0,
			ReturnSlots:       1,
			HasContractDigest: true,
			ContractDigest:    digest,
		})
		receiverSite := KernelNormalStackCloneOwnerReceiverEntryV2{
			Name:       operation.name,
			CodeOffset: uint32(len(e.Buf)),
		}
		operation.emit(&kernelNormalStackCloneOwnerEmitterV2{
			e:                   e,
			relocs:              &object.Relocs,
			symbols:             &object.Symbols,
			operation:           operation.name,
			returnName:          operation.ret,
			runtimeDigest:       integrated.SuccessorDigest,
			childDescriptors:    childDescriptors,
			internalOwnerDigest: internalOwnerDigest,
			imageOriginDigest:   imageOriginDigest,
			imagePolicyDigest:   imagePolicyDigest,
			resourceKind:        resourceKind,
			receiverSite:        &receiverSite,
		})
		receiverSite.CodeBytes = uint32(len(e.Buf)) - receiverSite.CodeOffset
		receiverSites = append(receiverSites, receiverSite)
	}
	object.Symbols = append(object.Symbols, tobj.Symbol{
		Name: KernelNormalStackCloneOwnerLedgerSymbolV2, Section: tobj.SymbolSectionDataV1,
		Offset: 0,
	}, tobj.Symbol{
		Name: KernelNormalStackCloneOwnerOutputSymbolV2, Section: tobj.SymbolSectionDataV1,
		Offset: KernelNormalStackCloneOwnerLedgerBytesV2,
	})
	object.Code = e.Buf
	if _, err := tobj.MarshalObject(object); err != nil {
		return nil, nil, err
	}
	if err := validateKernelNormalStackCloneOwnerReceiverSitesForResourceV3(
		object,
		receiverSites,
		resourceKind,
	); err != nil {
		return nil, nil, err
	}
	return object, receiverSites, nil
}

func ValidateLinuxX64KernelNormalStackCloneOwnerCandidateV2(
	identity *runtimeabi.ActorTaskMemoryIdentityCatalogV2,
	bindings *runtimeabi.MemoryActorChildBindingCatalogV2,
	candidate *tobj.Object,
) error {
	if candidate == nil {
		return fmt.Errorf("clone stack v2: object absent")
	}
	want, err := BuildLinuxX64KernelNormalStackCloneOwnerCandidateV2(identity, bindings)
	if err != nil {
		return err
	}
	gotWire, err := tobj.MarshalObject(candidate)
	if err != nil {
		return err
	}
	wantWire, err := tobj.MarshalObject(want)
	if err != nil {
		return err
	}
	if !bytes.Equal(gotWire, wantWire) {
		return fmt.Errorf("clone stack v2: actual constructor differs")
	}
	return nil
}

// Only the separate partial fragment uses the genuine named shared owner.
// The complete constructors retain their exact unnamed Data0/addend256 LEAs.
type kernelNormalStackCloneOwnerDataKindV3 uint8

const (
	cloneStackOwnDataV2 kernelNormalStackCloneOwnerDataKindV3 = iota
	cloneStackSharedDataForPartialV3
)

func kernelNormalStackCloneOwnerDataReferenceV3(
	kind kernelNormalStackCloneOwnerDataKindV3,
	output bool,
) (string, uint32) {
	switch kind {
	case cloneStackOwnDataV2:
		if output {
			return "", KernelNormalStackCloneOwnerLedgerBytesV2
		}
		return "", 0
	case cloneStackSharedDataForPartialV3:
		if output {
			return KernelNormalStackCloneOwnerOutputSymbolV2, 0
		}
		return KernelNormalStackCloneOwnerLedgerSymbolV2, 0
	default:
		panic("clone stack: unknown compiler-owned Data kind")
	}
}

func (c *kernelNormalStackCloneOwnerEmitterV2) beginV2() {
	e := c.e
	e.PushRbp()
	e.MovRbpRsp()
	e.SubRspImm32(cloneStackFrameBytesV2)
	e.XorEaxEax()
	for _, local := range []int32{
		cloneStackRootLocalV2, cloneStackLedgerLocalV2, cloneStackBaseLocalV2,
		cloneStackLockedLocalV2, cloneStackFSLocalV2, cloneStackDirectoryHeldLocalV2,
	} {
		e.MovMem64RbpDispRax(local)
	}
	entry := e.JmpRel32()
	c.end = len(e.Buf)
	c.epilogueV2()
	patchMemoryRuntimeJump(e, entry, len(e.Buf))
	c.requireIncomingV2()
	emitMemoryRuntimeLifecycleGate(
		e,
		c.relocs,
		func(status runtimeabi.MemoryRuntimeV2StatusCode) { c.failV2(status) },
	)
	at := e.LeaRaxRipDisp()
	*c.relocs = append(*c.relocs, tobj.Reloc{Kind: tobj.RelocDataDisp32, At: uint32(at),
		Name: KernelNormalStackCloneOwnerRootSlotSymbolV2})
	e.Emit(0x48, 0x8b, 0x00)
	c.requireRaxNonzeroV2()
	e.Emit(0x48, 0xa9, 0xff, 0x0f, 0, 0)
	aligned := e.JzRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, aligned, len(e.Buf))
	e.MovMem64RbpDispRax(cloneStackRootLocalV2)
	at = e.LeaRaxRipDisp()
	ledgerName, ledgerAddend := kernelNormalStackCloneOwnerDataReferenceV3(c.dataKind, false)
	*c.relocs = append(
		*c.relocs,
		tobj.Reloc{Kind: tobj.RelocDataDisp32, At: uint32(at), Name: ledgerName, Addend: ledgerAddend},
	)
	e.MovMem64RbpDispRax(cloneStackLedgerLocalV2)
	at = e.LeaRaxRipDisp()
	outputName, outputAddend := kernelNormalStackCloneOwnerDataReferenceV3(c.dataKind, true)
	*c.relocs = append(
		*c.relocs,
		tobj.Reloc{Kind: tobj.RelocDataDisp32, At: uint32(at), Name: outputName, Addend: outputAddend},
	)
	e.MovMem64RbpDispRax(cloneStackOutputLocalV2)
	e.MovRaxImm64(runtimeabi.MemoryProcessRootDomainHandleV2)
	e.MovMem64RbpDispRax(cloneStackDomainLocalV2)
	e.MovRaxImm64(runtimeabi.MemoryProcessRootAllocatorAuthorityV1)
	e.MovMem64RbpDispRax(cloneStackAuthorityLocalV2)
	emitDomainDirectoryOperationAcquire(e, cloneStackRootLocalV2, c.end)
	emitDomainSetFlag(e, cloneStackDirectoryHeldLocalV2)
	emitWorkerAcquireRegistryLock(e, cloneStackRootLocalV2)
	emitDomainSetFlag(e, cloneStackLockedLocalV2)
	emitDomainRequireActiveLifecycle(e, cloneStackRootLocalV2, true, c.end, nil)
	c.authenticateProcessAndMainV2()
	c.requireNativeSourceV2()
}

func (c *kernelNormalStackCloneOwnerEmitterV2) requireIncomingV2() {
	e := c.e
	at := e.LeaRaxRipDisp()
	*c.relocs = append(
		*c.relocs,
		tobj.Reloc{Kind: tobj.RelocFuncAddrDisp32, At: uint32(at), Name: c.returnName},
	)
	e.MovRdxFromRbpDisp(8)
	e.CmpRaxRdx()
	matched := e.JzRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, matched, len(e.Buf))
	e.MovRdiFromRbpDisp(8)
	e.Emit(0x80, 0x7f, 0xfb, 0xe8)
	present := e.JzRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, present, len(e.Buf))
	e.Emit(0x48, 0x63, 0x4f, 0xfc, 0x48, 0x01, 0xf9)
	at = e.LeaRdxRipDisp()
	*c.relocs = append(
		*c.relocs,
		tobj.Reloc{Kind: tobj.RelocFuncAddrDisp32, At: uint32(at), Name: c.operation},
	)
	e.Emit(0x48, 0x39, 0xd1)
	target := e.JzRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, target, len(e.Buf))
}

func (c *kernelNormalStackCloneOwnerEmitterV2) requireNativeSourceV2() {
	e := c.e
	for _, source := range []struct {
		name   string
		addend int32
		local  int32
	}{
		{KernelNormalStackCloneOwnerFDSourceSymbolV2, 0, cloneStackFDSourceLocalV2},
		{KernelNormalStackCloneOwnerFDSourceSymbolV2, 128, cloneStackIssuerLocalV2},
		{KernelNormalStackCloneOwnerSourceSymbolV2, 0, cloneStackSourceLocalV2},
		{KernelNormalStackCloneOwnerCaptureSymbolV2, 0, cloneStackCaptureLocalV2},
		{KernelNormalStackCloneOwnerReaderSymbolV2, 0, cloneStackReaderSourceLocalV2},
		{KernelNormalStackCloneOwnerStartupJoinedSymbolV2, 0, cloneStackStartupSourceLocalV2},
		{KernelNormalStackCloneOwnerDrainSymbolV2, 0, cloneStackFDDrainLocalV2},
		{ActorChildNativeLedgerSymbolV2, 0, cloneStackChildLedgerLocalV2},
	} {
		at := e.LeaRaxRipDisp()
		*c.relocs = append(*c.relocs, tobj.Reloc{Kind: tobj.RelocDataDisp32, At: uint32(at),
			Name: source.name, Addend: actorNativeRelocDataAddendV2(source.addend)})
		e.MovMem64RbpDispRax(source.local)
		e.Emit(0x48, 0xa9, 0x3f, 0, 0, 0)
		aligned := e.JzRel32()
		c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
		patchMemoryRuntimeJump(e, aligned, len(e.Buf))
	}
	// These names must resolve to the exact same constructor-owned Data span.
	// A same-shaped row in unrelated writable storage is not this source.
	for _, source := range []struct{ offset, local int32 }{
		{192, cloneStackSourceLocalV2}, {896, cloneStackFDDrainLocalV2},
		{1984, cloneStackReaderSourceLocalV2}, {2048, cloneStackStartupSourceLocalV2},
	} {
		e.MovRaxFromRbpDisp(cloneStackFDSourceLocalV2)
		e.AddRaxImm32(source.offset)
		noOverflow := e.JaeRel32()
		c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
		patchMemoryRuntimeJump(e, noOverflow, len(e.Buf))
		c.requireRaxEqualsLocalV2(source.local)
	}
	e.MovRdiFromRbpDisp(cloneStackCaptureLocalV2)
	// The genuine reader bind follows sole commit but precedes the retained
	// main binder. All six operations consume CAPTURED2, never infer phase4.
	c.requireObservedReceiverLiteralV2(&c.receiverSite.Capture,
		KernelNormalStackCloneOwnerCaptureSymbolV2, 0, 0, 2)
	// No READY or synthetic teardown state can authorize this producer.
	e.MovRaxFromRdiDisp(8)
	c.requireRaxNonzeroV2()
	e.MovMem64RbpDispRax(cloneStackCaptureFrameLocalV2)
	e.MovRaxFromRdiDisp(48)
	c.requireRaxNonzeroV2()
	e.MovMem64RbpDispRax(cloneStackAuthorityControlLocalV2)
	e.MovRaxFromRdiDisp(16)
	c.requireRaxNonzeroV2()
	e.MovMem64RbpDispRax(cloneStackKernelGlobalLocalV2)
	e.MovRdiRax()
	e.MovRaxFromRdiDisp(0)
	c.requireRaxConstantV2(0) // genuine KernelGlobal COLD0
	e.MovRdiFromRbpDisp(cloneStackCaptureLocalV2)
	e.MovRaxFromRdiDisp(56)
	e.MovRdxFromRbpDisp(cloneStackRootLocalV2)
	e.Emit(0x48, 0x8b, 0x92)
	emitDomainUint32(e, uint32(linuxX64MemoryRootGenerationOffset))
	e.CmpRaxRdx()
	rootGeneration := e.JzRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, rootGeneration, len(e.Buf))
	for _, field := range []struct{ offset, local int32 }{
		{80, cloneStackDomainLocalV2}, {88, cloneStackAuthorityLocalV2},
	} {
		e.MovRaxFromRdiDisp(field.offset)
		c.requireRaxEqualsLocalV2(field.local)
	}
	e.MovRaxFromRdiDisp(72)
	c.requireRaxNonzeroV2()
	e.MovMem64RbpDispRax(cloneStackRuntimeGenerationLocalV2)
	e.MovRaxFromRdiDisp(96)
	c.requireRaxNonzeroV2()
	e.Emit(0x48, 0xa9, 0xff, 0x0f, 0, 0)
	mappingAligned := e.JzRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, mappingAligned, len(e.Buf))
	e.AddRaxImm32(runtimeabi.WorkerShadowReactorRowV1 * runtimeabi.WorkerShadowContextBytesV1)
	bounded := e.JaeRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, bounded, len(e.Buf))
	e.MovMem64RbpDispRax(cloneStackShadowRowLocalV2)
	e.MovRaxFromRdiDisp(120)
	e.MovMem64RbpDispRax(cloneStackPIDTIDLocalV2)
	e.Emit(0x48, 0xc1, 0xe8, 0x20) // captured TID
	c.requireRaxEqualsLocalV2(cloneStackMainTIDLocalV2)
	e.MovEaxImm32(39) // getpid; process identity is never supplied by a caller
	e.Syscall()
	e.MovRdiFromRbpDisp(cloneStackCaptureLocalV2)
	e.MovEdxFromRdiDisp(120)
	e.CmpRaxRdx()
	pid := e.JzRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, pid, len(e.Buf))
	e.MovRdiFromRbpDisp(cloneStackIssuerLocalV2)
	e.MovRaxFromRdiDisp(0)
	c.requireRaxConstantV2(2)
	for _, field := range []struct {
		offset, local int32
		value         uint64
		site          *KernelNormalStackCloneOwnerReceiverCompareV2
	}{
		{
			8,
			cloneStackGenerationLocalV2,
			cloneStackIssuedActivationGenerationV2,
			&c.receiverSite.Activation,
		},
		{
			16,
			cloneStackContextGenerationLocalV2,
			cloneStackIssuedContextGenerationV2,
			&c.receiverSite.Context,
		},
	} {
		c.requireObservedReceiverLiteralV2(field.site,
			KernelNormalStackCloneOwnerFDSourceSymbolV2, 128, field.offset, field.value)
		e.MovMem64RbpDispRax(field.local)
	}
	for _, field := range []struct{ offset, local int32 }{
		{24, cloneStackRuntimeGenerationLocalV2}, {32, cloneStackCaptureLocalV2},
		{40, cloneStackShadowRowLocalV2}, {48, cloneStackPIDTIDLocalV2},
	} {
		e.MovRaxFromRdiDisp(field.offset)
		c.requireRaxEqualsLocalV2(field.local)
	}
	e.MovRaxFromRdiDisp(56)
	c.requireRaxConstantV2(0)
	e.MovRaxFromRbpDisp(cloneStackGenerationLocalV2)
	e.MovMem64RbpDispRax(cloneStackTokenLocalV2)
	e.MovRaxFromRbpDisp(cloneStackSourceLocalV2)
	e.AddRaxImm32(256)
	e.MovMem64RbpDispRax(cloneStackJoinLocalV2)
	c.authenticateRuntimeV2()
}

func (c *kernelNormalStackCloneOwnerEmitterV2) authenticateRuntimeV2() {
	e := c.e
	e.MovRdiFromRbpDisp(cloneStackRootLocalV2)
	e.AddRdiImm32(linuxX64MemoryRootTypedOwnerDirectoryOffset)
	e.MovRaxRdi()
	e.MovMem64RbpDispRax(domainActorDirectory)
	start := e.JmpRel32()
	rejected := len(e.Buf)
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, start, len(e.Buf))
	emitActorRuntimeAuthentication(e, actorRuntimeAuthLocals{
		root: cloneStackRootLocalV2, directory: domainActorDirectory,
		generation: cloneStackRuntimeGenerationLocalV2,
		entry:      domainActorRuntimeEntry, row: domainActorRuntimeRow, domain: domainActorRuntimeDomain,
		authority: domainActorRuntimeAuthority, arena: domainActorRuntimeArena,
		slot: domainActorRuntimeSlot, ordinal: domainActorRuntimeOrdinal, failAt: rejected,
	}, func(kind tobj.ObjectContractKindV1, offset int32, invalid *[]int) {
		digest := c.runtimeDigest
		if kind == tobj.ObjectContractRuntimeOwnerLayoutV1 {
			shape, ok := runtimeabi.MemoryTypedOwnerArenaDescriptorForClassV2(
				runtimeabi.MemoryTypedOwnerResolverRuntimeV2,
				1,
			)
			if !ok {
				panic("clone stack v2: Runtime shape absent")
			}
			digest = shape.LayoutDigest
		} else if kind != tobj.ObjectContractActorRuntimeIntegratedV1 {
			panic("clone stack v2: unexpected Runtime contract")
		}
		emitDomainActorDigestLiteral(e, offset, digest, invalid)
	})
	e.MovRdiFromRbpDisp(domainActorRuntimeEntry)
	e.MovRaxFromRdiDisp(linuxX64MemoryTypedOwnerEntryArenaBaseOffset)
	e.MovRdiFromRbpDisp(cloneStackCaptureLocalV2)
	e.MovRdxFromRdiDisp(64)
	e.CmpRaxRdx()
	arena := e.JzRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, arena, len(e.Buf))
}

func (c *kernelNormalStackCloneOwnerEmitterV2) epilogueV2() {
	e := c.e
	e.MovMem64RbpDispRax(cloneStackStatusLocalV2)
	e.MovRaxFromRbpDisp(cloneStackLockedLocalV2)
	e.TestRaxRax()
	unlocked := e.JzRel32()
	emitWorkerReleaseRegistryLock(e, cloneStackRootLocalV2)
	patchMemoryRuntimeJump(e, unlocked, len(e.Buf))
	e.MovRaxFromRbpDisp(cloneStackDirectoryHeldLocalV2)
	e.TestRaxRax()
	released := e.JzRel32()
	emitDomainDirectoryOperationRelease(e, cloneStackRootLocalV2)
	patchMemoryRuntimeJump(e, released, len(e.Buf))
	e.MovRaxFromRbpDisp(cloneStackStatusLocalV2)
	e.Leave()
	e.Ret()
}

func (c *kernelNormalStackCloneOwnerEmitterV2) failV2(status runtimeabi.MemoryRuntimeV2StatusCode) {
	c.e.MovEaxImm32(uint32(status))
	patchMemoryRuntimeJump(c.e, c.e.JmpRel32(), c.end)
}

func (c *kernelNormalStackCloneOwnerEmitterV2) failOSV2() {
	// Preserve the actual negative syscall result across debit and unmap.
	c.e.MovRaxFromRbpDisp(cloneStackOSErrorLocalV2)
	c.e.Emit(0x48, 0xf7, 0xd8) // neg rax: positive errno detail
	c.e.ShlRaxImm8(32)
	c.e.Emit(0x48, 0x83, 0xc8, byte(runtimeabi.MemoryRuntimeV2StatusOSError))
	patchMemoryRuntimeJump(c.e, c.e.JmpRel32(), c.end)
}

func (c *kernelNormalStackCloneOwnerEmitterV2) fatalV2() {
	emitWorkerFatalDiagnostic(c.e, "KSTACK4001", func(code string) (string, bool) {
		return "kernel_normal_stack_clone_owner_state_error\n", code == "KSTACK4001"
	})
}

func (c *kernelNormalStackCloneOwnerEmitterV2) requireRaxNonzeroV2() {
	c.e.TestRaxRax()
	good := c.e.JnzRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(c.e, good, len(c.e.Buf))
}

func (c *kernelNormalStackCloneOwnerEmitterV2) requireRaxEqualsLocalV2(local int32) {
	e := c.e
	emitDomainMovRdxFromRbp(e, local)
	e.Emit(0x48, 0x39, 0xd0) // cmp rax,rdx
	good := e.JzRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, good, len(e.Buf))
}

func (c *kernelNormalStackCloneOwnerEmitterV2) requireRaxConstantV2(value uint64) {
	e := c.e
	emitDomainMovRdxImm64(e, value)
	e.Emit(0x48, 0x39, 0xd0)
	good := e.JzRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, good, len(e.Buf))
}

func (c *kernelNormalStackCloneOwnerEmitterV2) requireObservedReceiverLiteralV2(
	site *KernelNormalStackCloneOwnerReceiverCompareV2,
	source string, addend, offset int32, value uint64,
) {
	e := c.e
	site.SourceSymbol = source
	site.SourceAddend = addend
	site.SourceOffset = offset
	site.LoadOffset = uint32(len(e.Buf))
	e.MovRaxFromRdiDisp(offset)
	site.LiteralOffset = uint32(len(e.Buf))
	site.LiteralFieldOffset = site.LiteralOffset + 2
	emitDomainMovRdxImm64(e, value)
	site.CompareOffset = uint32(len(e.Buf))
	e.Emit(0x48, 0x39, 0xd0)
	copy(site.LoadTemplate[:], e.Buf[site.LoadOffset:site.LoadOffset+7])
	copy(site.LiteralTemplate[:], e.Buf[site.LiteralOffset:site.LiteralOffset+10])
	copy(site.CompareTemplate[:], e.Buf[site.CompareOffset:site.CompareOffset+3])
	matched := e.JzRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, matched, len(e.Buf))
}

// This private verifier checks facts captured during emission. It is not a
// caller-input API and cannot authenticate an arbitrary object or observation.
func validateKernelNormalStackCloneOwnerReceiverSitesV2(
	object *tobj.Object, sites []KernelNormalStackCloneOwnerReceiverEntryV2,
) error {
	return validateKernelNormalStackCloneOwnerReceiverSitesForResourceV3(
		object,
		sites,
		cloneStackStaticImageResourceV2,
	)
}

func validateKernelNormalStackCloneOwnerReceiverSitesForResourceV3(
	object *tobj.Object, sites []KernelNormalStackCloneOwnerReceiverEntryV2,
	resourceKind kernelNormalStackCloneOwnerResourceKindV3,
) error {
	if !validKernelNormalStackCloneOwnerResourceKindV3(resourceKind) {
		return fmt.Errorf("clone stack: unknown compiler receiver resource kind")
	}
	names := []string{
		KernelNormalStackCloneOwnerCreateSymbolV2,
		KernelNormalStackCloneOwnerArmSymbolV2,
		KernelNormalStackCloneOwnerResultSymbolV2,
		KernelNormalStackCloneOwnerAbortSymbolV2,
		kernelNormalStackCloneOwnerReclaimNameForResourceV3(
			resourceKind,
		),
		KernelNormalStackCloneOwnerBindChildrenSymbolV2,
	}
	if object == nil || len(sites) != len(names) {
		return fmt.Errorf("clone stack v2: receiver inventory differs")
	}
	for index, site := range sites {
		if site.Name != names[index] || site.CodeBytes == 0 ||
			uint64(site.CodeOffset)+uint64(site.CodeBytes) > uint64(len(object.Code)) {
			return fmt.Errorf("clone stack v2: receiver Code extent differs")
		}
		var entry *tobj.Symbol
		for symbolIndex := range object.Symbols {
			symbol := &object.Symbols[symbolIndex]
			if symbol.Name == site.Name {
				entry = symbol
				break
			}
		}
		if entry == nil || entry.Section != tobj.SymbolSectionCodeV1 || !entry.HasSignature ||
			entry.ParamSlots != 0 || entry.ReturnSlots != 1 || entry.Offset != site.CodeOffset {
			return fmt.Errorf("clone stack v2: receiver entry differs")
		}
		end := uint32(len(object.Code))
		for _, symbol := range object.Symbols {
			if symbol.Section == tobj.SymbolSectionCodeV1 && symbol.HasSignature &&
				symbol.Offset > site.CodeOffset && symbol.Offset < end {
				end = symbol.Offset
			}
		}
		if site.CodeBytes != end-site.CodeOffset {
			return fmt.Errorf("clone stack v2: receiver extent is not its actual function")
		}
		for _, comparison := range []struct {
			site           KernelNormalStackCloneOwnerReceiverCompareV2
			source         string
			addend, offset int32
			value          uint64
		}{
			{site.Capture, KernelNormalStackCloneOwnerCaptureSymbolV2, 0, 0, 2},
			{
				site.Activation,
				KernelNormalStackCloneOwnerFDSourceSymbolV2,
				128,
				8,
				cloneStackIssuedActivationGenerationV2,
			},
			{
				site.Context,
				KernelNormalStackCloneOwnerFDSourceSymbolV2,
				128,
				16,
				cloneStackIssuedContextGenerationV2,
			},
		} {
			if err := validateKernelNormalStackCloneOwnerReceiverCompareV2(
				object,
				site,
				end,
				comparison.site,
				comparison.source,
				comparison.addend,
				comparison.offset,
				comparison.value,
			); err != nil {
				return err
			}
		}
		if err := validateKernelNormalStackCloneOwnerReceiverFinalV2(
			object,
			site,
			end,
			index >= 4,
		); err != nil {
			return err
		}
	}
	return nil
}

func validateKernelNormalStackCloneOwnerReceiverCompareV2(
	object *tobj.Object,
	entry KernelNormalStackCloneOwnerReceiverEntryV2,
	end uint32,
	fact KernelNormalStackCloneOwnerReceiverCompareV2,
	source string,
	addend, offset int32,
	value uint64,
) error {
	if fact.SourceSymbol != source || fact.SourceAddend != addend ||
		fact.SourceOffset != offset || fact.LoadOffset < entry.CodeOffset ||
		uint64(fact.LoadOffset)+7 != uint64(fact.LiteralOffset) ||
		uint64(fact.LiteralOffset)+2 != uint64(fact.LiteralFieldOffset) ||
		uint64(fact.LiteralOffset)+10 != uint64(fact.CompareOffset) ||
		uint64(fact.CompareOffset)+3 > uint64(end) {
		return fmt.Errorf("clone stack v2: receiver compare site differs")
	}
	var load [7]byte
	load[0], load[1], load[2] = 0x48, 0x8b, 0x87
	binary.LittleEndian.PutUint32(load[3:], uint32(offset))
	var literal [10]byte
	literal[0], literal[1] = 0x48, 0xba
	binary.LittleEndian.PutUint64(literal[2:], value)
	compare := [3]byte{0x48, 0x39, 0xd0}
	if fact.LoadTemplate != load || fact.LiteralTemplate != literal ||
		fact.CompareTemplate != compare ||
		!bytes.Equal(object.Code[fact.LoadOffset:fact.LoadOffset+7], load[:]) ||
		!bytes.Equal(object.Code[fact.LiteralOffset:fact.LiteralOffset+10], literal[:]) ||
		!bytes.Equal(object.Code[fact.CompareOffset:fact.CompareOffset+3], compare[:]) {
		return fmt.Errorf("clone stack v2: receiver full-generation or phase template differs")
	}
	return nil
}

func validateKernelNormalStackCloneOwnerReceiverFinalV2(
	object *tobj.Object, entry KernelNormalStackCloneOwnerReceiverEntryV2, end uint32, required bool,
) error {
	final := entry.Final
	if !required {
		if final != (KernelNormalStackCloneOwnerReceiverFinalV2{}) {
			return fmt.Errorf("clone stack v2: unexpected final publication observation")
		}
		return nil
	}
	if final.BeginOffset < entry.CodeOffset || final.BeginOffset >= end ||
		final.ChildSetOffset != final.BeginOffset || final.ReaderOffset <= final.ChildSetOffset ||
		final.RuntimeOffset <= final.ReaderOffset || final.CloneOffset <= final.RuntimeOffset ||
		final.ShadowOffset <= final.CloneOffset || final.FenceOffset <= final.ShadowOffset ||
		uint64(final.FenceOffset)+10 != uint64(final.NextMutationOffset) ||
		final.NextMutationOffset >= end || final.FenceTarget < entry.CodeOffset ||
		final.FenceTarget >= final.BeginOffset {
		return fmt.Errorf("clone stack v2: final recheck/refusal ordering differs")
	}
	for _, at := range []uint32{final.DrainOffset, final.OwnerOffset, final.ResourceOffset} {
		if at != 0 && (at < final.BeginOffset || at >= final.FenceOffset) {
			return fmt.Errorf("clone stack v2: final owner/drain observation is outside recheck")
		}
	}
	if final.DrainOffset == 0 ||
		((entry.Name == KernelNormalStackCloneOwnerReclaimSymbolV2 ||
			entry.Name == KernelNormalStackCloneOwnerProcessImageReclaimSymbolV3) &&
			(final.OwnerOffset == 0 || final.ResourceOffset == 0)) ||
		(entry.Name == KernelNormalStackCloneOwnerBindChildrenSymbolV2 &&
			(final.OwnerOffset != 0 || final.ResourceOffset != 0)) {
		return fmt.Errorf("clone stack v2: final native source inventory differs")
	}
	for _, comparison := range []struct {
		fact           KernelNormalStackCloneOwnerReceiverCompareV2
		source         string
		addend, offset int32
		value          uint64
	}{
		{final.Capture, KernelNormalStackCloneOwnerCaptureSymbolV2, 0, 0, 2},
		{
			final.Activation,
			KernelNormalStackCloneOwnerFDSourceSymbolV2,
			128,
			8,
			cloneStackIssuedActivationGenerationV2,
		},
		{
			final.Context,
			KernelNormalStackCloneOwnerFDSourceSymbolV2,
			128,
			16,
			cloneStackIssuedContextGenerationV2,
		},
	} {
		if comparison.fact.LoadOffset < final.BeginOffset ||
			comparison.fact.CompareOffset >= final.RuntimeOffset {
			return fmt.Errorf("clone stack v2: final source comparison is outside protected recheck")
		}
		if err := validateKernelNormalStackCloneOwnerReceiverCompareV2(
			object,
			entry,
			end,
			comparison.fact,
			comparison.source,
			comparison.addend,
			comparison.offset,
			comparison.value,
		); err != nil {
			return err
		}
	}
	fence := object.Code[final.FenceOffset:final.NextMutationOffset]
	target := int64(final.NextMutationOffset) + int64(int32(binary.LittleEndian.Uint32(fence[6:10])))
	if !bytes.Equal(fence, final.FenceTemplate[:]) || fence[0] != 0xb8 ||
		binary.LittleEndian.Uint32(fence[1:5]) != uint32(runtimeabi.MemoryRuntimeV2StatusBusy) ||
		fence[5] != 0xe9 || target != int64(final.FenceTarget) {
		return fmt.Errorf("clone stack v2: final refusal no longer reaches its own epilogue")
	}
	var epilogue [7]byte
	epilogue[0], epilogue[1], epilogue[2] = 0x48, 0x89, 0x85
	statusLocal := cloneStackStatusLocalV2
	binary.LittleEndian.PutUint32(epilogue[3:], uint32(statusLocal))
	if uint64(final.FenceTarget)+7 > uint64(final.BeginOffset) ||
		!bytes.Equal(object.Code[final.FenceTarget:final.FenceTarget+7], epilogue[:]) {
		return fmt.Errorf("clone stack v2: final refusal target is not its own status epilogue")
	}
	for _, symbol := range object.Symbols {
		if symbol.Section == tobj.SymbolSectionCodeV1 &&
			symbol.Offset >= final.NextMutationOffset && symbol.Offset < end {
			return fmt.Errorf("clone stack v2: a public or interior source entry bypasses the final refusal")
		}
	}
	return nil
}

func (c *kernelNormalStackCloneOwnerEmitterV2) requireReadyRaxConstantV2(value uint64) {
	e := c.e
	e.MovRdxImm64(value)
	e.CmpRaxRdx()
	ready := e.JzRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusBusy)
	patchMemoryRuntimeJump(e, ready, len(e.Buf))
}

func (c *kernelNormalStackCloneOwnerEmitterV2) authenticateProcessAndMainV2() {
	e := c.e
	e.MovRdiFromRbpDisp(cloneStackRootLocalV2)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootProcessHandleOffset)
	c.requireRaxConstantV2(runtimeabi.MemoryProcessRootDomainHandleV2)
	e.MovRdiFromRbpDisp(cloneStackRootLocalV2)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootProcessAllocatorAuthorityOffset)
	c.requireRaxConstantV2(runtimeabi.MemoryProcessRootAllocatorAuthorityV1)
	e.MovRdiFromRbpDisp(cloneStackRootLocalV2)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootGenerationOffset)
	c.requireRaxNonzeroV2()
	e.MovRdiFromRbpDisp(cloneStackRootLocalV2)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootMaxLiveLogicalBytesOffset)
	c.requireRaxConstantV2(runtimeabi.MemoryDomainProcessLiveCapV2)
	e.MovRdiFromRbpDisp(cloneStackRootLocalV2)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootMaxLiveCountOffset)
	c.requireRaxConstantV2(linuxX64MemoryRootMaxLiveCount)
	e.MovRdiFromRbpDisp(cloneStackRootLocalV2)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootWorkerCountOffset)
	c.requireRaxConstantV2(1)
	// The private caller must be the attached main. A reactor has FS=0 and
	// can never pass this path or acquire Memory charge authority.
	emitWorkerArchGetFS(e, cloneStackFSLocalV2)
	fsOK := e.JgeRel32()
	e.MovMem64RbpDispRax(cloneStackOSErrorLocalV2)
	c.failOSV2()
	patchMemoryRuntimeJump(e, fsOK, len(e.Buf))
	e.MovRaxFromRbpDisp(cloneStackFSLocalV2)
	c.requireRaxNonzeroV2()
	e.MovRdiFromRbpDisp(cloneStackRootLocalV2)
	e.MovRdxFromRdiDisp(linuxX64MemoryRootWorkerArenaOffset)
	e.Emit(0x48, 0x39, 0xd0) // FS equals first/main worker slot
	mainSlot := e.JzRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusWorkerNotAttached)
	patchMemoryRuntimeJump(e, mainSlot, len(e.Buf))
	e.MovRdiRax()
	e.MovR8dImm32(1)
	emitWorkerValidateTLSControlAtRdi(
		e,
		func() { c.failV2(runtimeabi.MemoryRuntimeV2StatusWorkerNotAttached) },
	)
	e.MovEdxEax()
	e.Emit(0x81, 0xe2)
	emitWorkerUint32(e, int(linuxX64MemoryWorkerControlStateMask))
	e.CmpEdxImm32(int32(linuxX64MemoryWorkerStateActive))
	active := e.JzRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusWorkerNotAttached)
	patchMemoryRuntimeJump(e, active, len(e.Buf))
	e.MovRdiFromRbpDisp(cloneStackFSLocalV2)
	e.MovRaxFromRdiDisp(linuxX64MemoryWorkerSelfOffset)
	c.requireRaxEqualsLocalV2(cloneStackFSLocalV2)
	e.MovRdiFromRbpDisp(cloneStackFSLocalV2)
	e.MovRaxFromRdiDisp(linuxX64MemoryWorkerIDOffset)
	c.requireRaxConstantV2(1)
	e.MovRdiFromRbpDisp(cloneStackFSLocalV2)
	e.MovRaxFromRdiDisp(linuxX64MemoryWorkerDomainOffset)
	c.requireRaxConstantV2(runtimeabi.MemoryProcessRootDomainHandleV2)
	emitMemoryRuntimeLifecycleAuthorityToRax(e, c.relocs)
	e.MovRdiRax()
	e.MovEaxFromRdiDisp(linuxX64MemoryLifecycleAuthorityMainTIDOffset)
	c.requireRaxNonzeroV2()
	e.MovMem64RbpDispRax(cloneStackMainTIDLocalV2)
	e.MovEaxImm32(linuxSysGettid)
	e.Syscall()
	c.requireRaxEqualsLocalV2(cloneStackMainTIDLocalV2)
	// Validate the complete process authority record under the same lock.
	e.MovRdiFromRbpDisp(cloneStackRootLocalV2)
	e.AddRdiImm32(linuxX64MemoryRootProcessAuthorityRecordOffset)
	e.MovRaxFromRdiDisp(linuxX64MemoryAllocatorAuthorityDomainHandleOffset)
	c.requireRaxConstantV2(runtimeabi.MemoryProcessRootDomainHandleV2)
	invalid := emitAllocatorAuthorityIdentityChecks(
		e,
		cloneStackRootLocalV2,
		cloneStackAuthorityLocalV2,
	)
	valid := e.JmpRel32()
	for _, at := range invalid {
		patchMemoryRuntimeJump(e, at, len(e.Buf))
	}
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, valid, len(e.Buf))
}

func (c *kernelNormalStackCloneOwnerEmitterV2) preflightAndChargeV2() {
	e := c.e
	e.MovRdiFromRbpDisp(cloneStackRootLocalV2)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootLiveLogicalBytesOffset)
	e.MovRdxImm64(runtimeabi.KernelNormalStackCandidateExtentV1)
	e.AddRaxRdx()
	noOverflow := e.JaeRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusBudgetExceeded)
	patchMemoryRuntimeJump(e, noOverflow, len(e.Buf))
	e.MovRdiFromRbpDisp(cloneStackRootLocalV2)
	e.MovRdxFromRdiDisp(linuxX64MemoryRootMaxLiveLogicalBytesOffset)
	e.Emit(0x48, 0x39, 0xd0)
	within := emitAllocateJbeRel32(e)
	c.failV2(runtimeabi.MemoryRuntimeV2StatusBudgetExceeded)
	patchMemoryRuntimeJump(e, within, len(e.Buf))
	e.MovRdiFromRbpDisp(cloneStackRootLocalV2)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootLiveCountOffset)
	e.AddRaxImm32(1)
	countOK := e.JaeRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusResourceExhausted)
	patchMemoryRuntimeJump(e, countOK, len(e.Buf))
	e.MovRdxFromRdiDisp(linuxX64MemoryRootMaxLiveCountOffset)
	e.Emit(0x48, 0x39, 0xd0) // cmp rax,rdx
	countWithin := emitAllocateJbeRel32(e)
	c.failV2(runtimeabi.MemoryRuntimeV2StatusResourceExhausted)
	patchMemoryRuntimeJump(e, countWithin, len(e.Buf))
	e.MovMem64RdiDispRax(linuxX64MemoryRootLiveCountOffset)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootLiveLogicalBytesOffset)
	e.AddRaxImm32(int32(runtimeabi.KernelNormalStackCandidateExtentV1))
	e.MovMem64RdiDispRax(linuxX64MemoryRootLiveLogicalBytesOffset)
}

func (c *kernelNormalStackCloneOwnerEmitterV2) debitV2() {
	e := c.e
	e.MovRdiFromRbpDisp(cloneStackRootLocalV2)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootLiveLogicalBytesOffset)
	e.CmpRaxImm32(int32(runtimeabi.KernelNormalStackCandidateExtentV1))
	enough := e.JaeRel32()
	c.fatalV2()
	patchMemoryRuntimeJump(e, enough, len(e.Buf))
	e.SubRaxImm32(int32(runtimeabi.KernelNormalStackCandidateExtentV1))
	e.MovMem64RdiDispRax(linuxX64MemoryRootLiveLogicalBytesOffset)
	e.MovRaxFromRdiDisp(linuxX64MemoryRootLiveCountOffset)
	e.TestRaxRax()
	countPositive := e.JnzRel32()
	c.fatalV2()
	patchMemoryRuntimeJump(e, countPositive, len(e.Buf))
	e.SubRaxImm32(1)
	e.MovMem64RdiDispRax(linuxX64MemoryRootLiveCountOffset)
}

func (c *kernelNormalStackCloneOwnerEmitterV2) unmapOrFatalV2() {
	e := c.e
	e.MovRdiFromRbpDisp(cloneStackBaseLocalV2)
	e.MovEsiImm32(uint32(runtimeabi.KernelNormalStackCandidateExtentV1))
	e.MovEaxImm32(linuxSysMunmap)
	e.Syscall()
	e.TestRaxRax()
	unmapped := e.JzRel32()
	c.fatalV2() // exact VMA remains charged; never retry an ambiguous unmap
	patchMemoryRuntimeJump(e, unmapped, len(e.Buf))
}

func (c *kernelNormalStackCloneOwnerEmitterV2) emitCreateV2() {
	e := c.e
	c.beginV2()
	c.requireSourceStateV2(1) // canonical PREPARED1, no clone has been armed
	c.requireVirginShadowV2()
	c.requireChildSetV2(false, false)
	c.requireVirginReaderV2()
	e.MovRdiFromRbpDisp(cloneStackLedgerLocalV2)
	e.MovRaxFromRdiDisp(cloneStackLedgerStateOffsetV2)
	c.requireRaxConstantV2(cloneStackEmptyV2)
	for offset := int32(8); offset < KernelNormalStackCloneOwnerLedgerBytesV2; offset += 8 {
		e.MovRaxFromRdiDisp(offset)
		c.requireRaxConstantV2(0)
	}
	e.MovRdiFromRbpDisp(cloneStackOutputLocalV2)
	e.XorEaxEax()
	for offset := int32(0); offset < runtimeabi.KernelNormalStackCandidateLeaseBytesV1; offset += 8 {
		e.MovMem64RdiDispRax(offset)
	}
	c.preflightAndChargeV2()
	c.storeLedgerStateV2(cloneStackCreateInflightV2)
	// PROT_NONE from origin: neither guard is ever transiently writable.
	e.XorEaxEax()
	e.MovRdiRax()
	e.MovEsiImm32(uint32(runtimeabi.KernelNormalStackCandidateExtentV1))
	e.XorEdxEdx()
	e.MovR10dImm32(0x22) // MAP_PRIVATE|MAP_ANONYMOUS
	e.Emit(0x49, 0xc7, 0xc0, 0xff, 0xff, 0xff, 0xff)
	e.Emit(0x45, 0x31, 0xc9)
	e.MovEaxImm32(linuxSysMmap)
	e.Syscall()
	e.TestRaxRax()
	mapped := e.JgeRel32()
	e.MovMem64RbpDispRax(cloneStackOSErrorLocalV2)
	c.debitV2()
	c.storeLedgerStateV2(cloneStackRetiredV2)
	c.failOSV2()
	patchMemoryRuntimeJump(e, mapped, len(e.Buf))
	// The kernel must return one canonical page-aligned extent. If that
	// contract fails, retain the charge and stop rather than publish a bad
	// lease or attempt an unsafe unmap through a changed address.
	e.Emit(0x48, 0xa9, 0xff, 0x0f, 0, 0) // test rax,4095
	pageAligned := e.JzRel32()
	c.fatalV2()
	patchMemoryRuntimeJump(e, pageAligned, len(e.Buf))
	e.MovRdxImm64(^uint64(0) - runtimeabi.KernelNormalStackCandidateExtentV1)
	e.CmpRaxRdx()
	withinRange := emitAllocateJbeRel32(e)
	c.fatalV2()
	patchMemoryRuntimeJump(e, withinRange, len(e.Buf))
	e.MovMem64RbpDispRax(cloneStackBaseLocalV2)
	e.AddRaxImm32(int32(runtimeabi.KernelNormalStackCandidatePageBytesV1))
	e.MovRdiRax()
	e.MovEsiImm32(uint32(runtimeabi.KernelNormalStackCandidateUsableBytesV1))
	e.MovEdxImm32(3) // only the center becomes PROT_READ|PROT_WRITE
	e.MovEaxImm32(linuxSysMprotect)
	e.Syscall()
	e.TestRaxRax()
	protected := e.JzRel32()
	e.MovMem64RbpDispRax(cloneStackOSErrorLocalV2)
	c.unmapOrFatalV2()
	c.debitV2()
	c.storeLedgerStateV2(cloneStackRetiredV2)
	c.failOSV2()
	patchMemoryRuntimeJump(e, protected, len(e.Buf))
	// Store the complete source tuple, then publish LIVE last.
	e.MovRdiFromRbpDisp(cloneStackLedgerLocalV2)
	e.MovRaxFromRbpDisp(cloneStackRootLocalV2)
	e.Emit(0x48, 0x8b, 0x80) // mov rax,[rax+root_generation]
	emitDomainUint32(e, linuxX64MemoryRootGenerationOffset)
	e.MovMem64RdiDispRax(cloneStackLedgerRootGenerationV2)
	e.MovRaxFromRbpDisp(cloneStackGenerationLocalV2)
	e.MovMem64RdiDispRax(cloneStackLedgerActivationV2)
	e.MovMem64RdiDispRax(cloneStackLedgerTokenV2)
	e.MovRaxFromRbpDisp(cloneStackBaseLocalV2)
	e.MovMem64RdiDispRax(cloneStackLedgerMappingBaseV2)
	e.MovRaxImm64(runtimeabi.KernelNormalStackCandidateExtentV1)
	e.MovMem64RdiDispRax(cloneStackLedgerMappingExtentV2)
	e.MovRaxFromRbpDisp(cloneStackDomainLocalV2)
	e.MovMem64RdiDispRax(cloneStackLedgerProcessDomainV2)
	e.MovRaxFromRbpDisp(cloneStackAuthorityLocalV2)
	e.MovMem64RdiDispRax(cloneStackLedgerProcessAuthorityV2)
	e.MovRaxFromRbpDisp(cloneStackMainTIDLocalV2)
	e.MovMem64RdiDispRax(cloneStackLedgerMainTIDV2)
	e.MovRaxImm64(runtimeabi.KernelNormalStackCandidateExtentV1)
	e.MovMem64RdiDispRax(cloneStackLedgerChargedBytesV2)
	e.MovRaxImm64(runtimeabi.KernelNormalStackCandidateGuardBytesV1)
	e.MovMem64RdiDispRax(cloneStackLedgerGuardBytesV2)
	for _, field := range []struct{ offset, local int32 }{
		{cloneStackLedgerContextGenerationV2, cloneStackContextGenerationLocalV2},
		{cloneStackLedgerIssuerV2, cloneStackIssuerLocalV2},
		{cloneStackLedgerRuntimeGenerationV2, cloneStackRuntimeGenerationLocalV2},
		{cloneStackLedgerCloneSourceV2, cloneStackSourceLocalV2},
		{cloneStackLedgerCaptureV2, cloneStackCaptureLocalV2},
		{cloneStackLedgerPIDTIDV2, cloneStackPIDTIDLocalV2},
		{cloneStackLedgerShadowRowV2, cloneStackShadowRowLocalV2},
		{cloneStackLedgerJoinSourceV2, cloneStackJoinLocalV2},
	} {
		e.MovRaxFromRbpDisp(field.local)
		e.MovMem64RdiDispRax(field.offset)
	}
	e.MovRaxImm64(cloneStackLiveV2)
	e.MovMem64RdiDispRax(cloneStackLedgerStateOffsetV2)
	e.MovRdiFromRbpDisp(cloneStackOutputLocalV2)
	for _, field := range []struct {
		output int32
		local  int32
	}{
		{runtimeabi.KernelNormalStackCandidateMapBaseOffsetV1, cloneStackBaseLocalV2},
		{runtimeabi.KernelNormalStackCandidateGenerationOffsetV1, cloneStackGenerationLocalV2},
		{runtimeabi.KernelNormalStackCandidateTokenOffsetV1, cloneStackGenerationLocalV2},
	} {
		e.MovRaxFromRbpDisp(field.local)
		e.MovMem64RdiDispRax(field.output)
	}
	e.MovRaxImm64(runtimeabi.KernelNormalStackCandidateExtentV1)
	e.MovMem64RdiDispRax(runtimeabi.KernelNormalStackCandidateMapExtentOffsetV1)
	e.MovRaxFromRbpDisp(cloneStackBaseLocalV2)
	e.AddRaxImm32(int32(runtimeabi.KernelNormalStackCandidatePageBytesV1))
	e.MovMem64RdiDispRax(runtimeabi.KernelNormalStackCandidateUsableOffsetV1)
	e.MovRaxImm64(runtimeabi.KernelNormalStackCandidateUsableBytesV1)
	e.MovMem64RdiDispRax(runtimeabi.KernelNormalStackCandidateUsableSizeOffsetV1)
	e.MovRaxImm64(runtimeabi.KernelNormalStackCandidateReactorRowV1)
	e.MovMem64RdiDispRax(runtimeabi.KernelNormalStackCandidateRowOffsetV1)
	c.failV2(runtimeabi.MemoryRuntimeV2StatusOK)
}

func (c *kernelNormalStackCloneOwnerEmitterV2) requireSourceStateV2(state uint64) {
	c.e.MovRdiFromRbpDisp(cloneStackSourceLocalV2)
	c.e.MovRaxFromRdiDisp(0)
	c.requireRaxConstantV2(state)
}

func (c *kernelNormalStackCloneOwnerEmitterV2) requireVirginShadowV2() {
	e := c.e
	e.MovRdiFromRbpDisp(cloneStackShadowRowLocalV2)
	for offset := int32(0); offset < runtimeabi.WorkerShadowContextBytesV1; offset += 8 {
		e.MovRaxFromRdiDisp(offset)
		c.requireRaxConstantV2(0)
	}
	// The source publication before create is a claim, not a launch. The
	// entire clone record still has zero syscall, child, join and lease data.
	e.MovRdiFromRbpDisp(cloneStackSourceLocalV2)
	for offset := int32(8); offset < 512; offset += 8 {
		e.MovRaxFromRdiDisp(offset)
		c.requireRaxConstantV2(0)
	}
}

func (c *kernelNormalStackCloneOwnerEmitterV2) requirePreparedShadowV2() {
	e := c.e
	e.MovRdiFromRbpDisp(cloneStackShadowRowLocalV2)
	e.MovRaxFromRdiDisp(0)
	c.requireRaxEqualsLocalV2(cloneStackGenerationLocalV2)
	for offset := int32(8); offset < 56; offset += 8 {
		e.MovRaxFromRdiDisp(offset)
		c.requireRaxConstantV2(0)
	}
	e.MovRaxFromRdiDisp(56)
	c.requireRaxConstantV2(uint64(runtimeabi.WorkerShadowPreparingV1))
}

func (c *kernelNormalStackCloneOwnerEmitterV2) requireClosedShadowV2() {
	e := c.e
	e.MovRdiFromRbpDisp(cloneStackShadowRowLocalV2)
	e.MovRaxFromRdiDisp(0)
	c.requireRaxEqualsLocalV2(cloneStackGenerationLocalV2)
	// Auxiliary physical ID is zero. CLOSED also clears the complete shadow
	// payload, including context generation. Its full generation remains in
	// the constructor-owned issuer, ThreadStart and retained join record.
	for offset := int32(8); offset < 56; offset += 8 {
		e.MovRaxFromRdiDisp(offset)
		c.requireRaxConstantV2(0)
	}
	e.MovRaxFromRdiDisp(56)
	c.requireRaxConstantV2(uint64(runtimeabi.WorkerShadowClosedV1))
}

func (c *kernelNormalStackCloneOwnerEmitterV2) requireLedgerStateV2(state uint64) {
	c.e.MovRdiFromRbpDisp(cloneStackLedgerLocalV2)
	c.e.MovRaxFromRdiDisp(cloneStackLedgerStateOffsetV2)
	c.requireRaxConstantV2(state)
}

func (c *kernelNormalStackCloneOwnerEmitterV2) storeLedgerStateV2(state uint64) {
	c.e.MovRdiFromRbpDisp(cloneStackLedgerLocalV2)
	c.e.MovRaxImm64(state)
	c.e.MovMem64RdiDispRax(cloneStackLedgerStateOffsetV2)
}

func (c *kernelNormalStackCloneOwnerEmitterV2) requireLedgerTupleV2() {
	e := c.e
	e.MovRdiFromRbpDisp(cloneStackLedgerLocalV2)
	e.MovRaxFromRdiDisp(cloneStackLedgerRootGenerationV2)
	e.MovRdxFromRbpDisp(cloneStackRootLocalV2)
	e.Emit(0x48, 0x8b, 0x92)
	emitDomainUint32(e, uint32(linuxX64MemoryRootGenerationOffset))
	e.CmpRaxRdx()
	root := e.JzRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, root, len(e.Buf))
	for _, field := range []struct{ offset, local int32 }{
		{cloneStackLedgerActivationV2, cloneStackGenerationLocalV2},
		{cloneStackLedgerTokenV2, cloneStackTokenLocalV2},
		{cloneStackLedgerProcessDomainV2, cloneStackDomainLocalV2},
		{cloneStackLedgerProcessAuthorityV2, cloneStackAuthorityLocalV2},
		{cloneStackLedgerMainTIDV2, cloneStackMainTIDLocalV2},
		{cloneStackLedgerContextGenerationV2, cloneStackContextGenerationLocalV2},
		{cloneStackLedgerIssuerV2, cloneStackIssuerLocalV2},
		{cloneStackLedgerRuntimeGenerationV2, cloneStackRuntimeGenerationLocalV2},
		{cloneStackLedgerCloneSourceV2, cloneStackSourceLocalV2},
		{cloneStackLedgerCaptureV2, cloneStackCaptureLocalV2},
		{cloneStackLedgerPIDTIDV2, cloneStackPIDTIDLocalV2},
		{cloneStackLedgerShadowRowV2, cloneStackShadowRowLocalV2},
		{cloneStackLedgerJoinSourceV2, cloneStackJoinLocalV2},
	} {
		e.MovRaxFromRdiDisp(field.offset)
		c.requireRaxEqualsLocalV2(field.local)
	}
	for _, field := range []struct {
		offset int32
		value  uint64
	}{
		{cloneStackLedgerMappingExtentV2, runtimeabi.KernelNormalStackCandidateExtentV1},
		{cloneStackLedgerChargedBytesV2, runtimeabi.KernelNormalStackCandidateExtentV1},
		{cloneStackLedgerGuardBytesV2, runtimeabi.KernelNormalStackCandidateGuardBytesV1},
	} {
		e.MovRaxFromRdiDisp(field.offset)
		c.requireRaxConstantV2(field.value)
	}
	for offset := int32(216); offset < KernelNormalStackCloneOwnerLedgerBytesV2; offset += 8 {
		e.MovRaxFromRdiDisp(offset)
		c.requireRaxConstantV2(0)
	}
	e.MovRaxFromRdiDisp(cloneStackLedgerMappingBaseV2)
	c.requireRaxNonzeroV2()
	e.Emit(0x48, 0xa9, 0xff, 0x0f, 0, 0)
	aligned := e.JzRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, aligned, len(e.Buf))
	e.MovMem64RbpDispRax(cloneStackBaseLocalV2)
	e.AddRaxImm32(int32(runtimeabi.KernelNormalStackCandidateExtentV1))
	bounded := e.JaeRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, bounded, len(e.Buf))
	c.requireLeaseV2(cloneStackOutputLocalV2)
}

func (c *kernelNormalStackCloneOwnerEmitterV2) requireLeaseV2(local int32) {
	e := c.e
	e.MovRdiFromRbpDisp(local)
	for _, field := range []struct{ offset, local int32 }{
		{0, cloneStackBaseLocalV2}, {32, cloneStackGenerationLocalV2}, {48, cloneStackTokenLocalV2},
	} {
		e.MovRaxFromRdiDisp(field.offset)
		c.requireRaxEqualsLocalV2(field.local)
	}
	for _, field := range []struct {
		offset int32
		value  uint64
	}{
		{8, runtimeabi.KernelNormalStackCandidateExtentV1},
		{24, runtimeabi.KernelNormalStackCandidateUsableBytesV1},
		{40, runtimeabi.KernelNormalStackCandidateReactorRowV1}, {56, 0},
	} {
		e.MovRaxFromRdiDisp(field.offset)
		c.requireRaxConstantV2(field.value)
	}
	e.MovRaxFromRbpDisp(cloneStackBaseLocalV2)
	e.AddRaxImm32(int32(runtimeabi.KernelNormalStackCandidatePageBytesV1))
	e.MovRdxFromRdiDisp(16)
	e.CmpRaxRdx()
	usable := e.JzRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, usable, len(e.Buf))
}

func (c *kernelNormalStackCloneOwnerEmitterV2) requireNoCloneHistoryV2() {
	e := c.e
	e.MovRdiFromRbpDisp(cloneStackSourceLocalV2)
	for offset := int32(8); offset < 64; offset += 8 {
		e.MovRaxFromRdiDisp(offset)
		c.requireRaxConstantV2(0)
	}
	for offset := int32(256); offset < 384; offset += 8 {
		e.MovRaxFromRdiDisp(offset)
		c.requireRaxConstantV2(0)
	}
	for _, offset := range []int32{152, 448, 456, 464, 472, 480, 488, 496, 504} {
		e.MovRaxFromRdiDisp(offset)
		c.requireRaxConstantV2(0)
	}
}

func (c *kernelNormalStackCloneOwnerEmitterV2) requireStartAndCloneArgsV2() {
	e := c.e
	// The lease copy comes from the actual Memory create output.
	e.MovRaxFromRbpDisp(cloneStackSourceLocalV2)
	e.AddRaxImm32(384)
	e.MovMem64RbpDispRax(cloneStackRawResultLocalV2)
	c.requireLeaseV2(cloneStackRawResultLocalV2)
	e.MovRdiFromRbpDisp(cloneStackSourceLocalV2)
	for _, field := range []struct {
		offset int32
		value  uint64
	}{
		{64, 0x01bd0f00}, {72, 0}, {96, 0}, {120, 0}, {128, 0}, {136, 0}, {144, 0},
		{152, 0}, {
			160,
			uint64(runtimeabi.KernelThreadStartBytesV1)<<32 | runtimeabi.KernelThreadStartABIV1,
		},
		{
			168,
			uint64(runtimeabi.WorkerShadowReactorRowV1)<<32 | uint64(runtimeabi.KernelThreadClassReactorV1),
		},
		{200, 0}, {216, runtimeabi.KernelNormalStackCandidateUsableBytesV1},
	} {
		e.MovRaxFromRdiDisp(field.offset)
		c.requireRaxConstantV2(field.value)
	}
	for _, field := range []struct{ offset, local int32 }{
		{176, cloneStackGenerationLocalV2}, {184, cloneStackShadowRowLocalV2},
		{192, cloneStackContextGenerationLocalV2},
	} {
		e.MovRaxFromRdiDisp(field.offset)
		c.requireRaxEqualsLocalV2(field.local)
	}
	e.MovRaxFromRdiDisp(80)
	e.MovRdxFromRbpDisp(cloneStackSourceLocalV2)
	e.AddRdxImm32(20) // exact CHILD_SETTID|CHILD_CLEARTID address
	e.CmpRaxRdx()
	child := e.JzRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, child, len(e.Buf))
	e.MovRaxFromRdiDisp(88)
	e.MovRdxFromRbpDisp(cloneStackSourceLocalV2)
	e.AddRdxImm32(16) // different exact PARENT_SETTID address
	e.CmpRaxRdx()
	parent := e.JzRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, parent, len(e.Buf))
	e.MovRaxFromRbpDisp(cloneStackBaseLocalV2)
	e.AddRaxImm32(int32(runtimeabi.KernelNormalStackCandidatePageBytesV1))
	for _, offset := range []int32{104, 208} {
		e.MovRdxFromRdiDisp(offset)
		e.CmpRaxRdx()
		stack := e.JzRel32()
		c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
		patchMemoryRuntimeJump(e, stack, len(e.Buf))
	}
	e.MovRaxFromRdiDisp(112)
	c.requireRaxConstantV2(runtimeabi.KernelNormalStackCandidateUsableBytesV1)
}

// Exact syscall instructions are read from the immutable canonical constructor
// at the actual exported source site. The whole image must also replay the
// instruction and argument-producing body; this site is not a supplied offset.
func (c *kernelNormalStackCloneOwnerEmitterV2) requireSyscallSiteV2(name string, number uint32) {
	e := c.e
	at := e.LeaRaxRipDisp()
	*c.relocs = append(
		*c.relocs,
		tobj.Reloc{Kind: tobj.RelocFuncAddrDisp32, At: uint32(at), Name: name},
	)
	e.MovRdiRax()
	e.Emit(0x66, 0x81, 0x3f, 0x0f, 0x05) // cmp word [site],0x050f
	syscall := e.JzRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, syscall, len(e.Buf))
	e.Emit(0x80, 0x7f, 0xfb, 0xb8) // immediately preceding mov eax,number
	mov := e.JzRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, mov, len(e.Buf))
	e.MovEaxFromRdiDisp(-4)
	c.requireRaxConstantV2(uint64(number))
}

func (c *kernelNormalStackCloneOwnerEmitterV2) emitArmV2() {
	c.beginV2()
	c.requireLedgerStateV2(cloneStackLiveV2)
	c.requireLedgerTupleV2()
	c.requireUnboundLedgerV2()
	c.requireSourceStateV2(1)
	c.requirePreparedShadowV2()
	c.requireNoCloneHistoryV2()
	c.requireStartAndCloneArgsV2()
	c.requireSyscallSiteV2("__tetra_actor_reactor_clone_syscall_candidate_v3", 435)
	// The irreversible Memory state is published before the caller can reach
	// clone3. An interruption or rejected result cannot re-enable abort.
	c.storeLedgerStateV2(cloneStackArmedV2)
	c.failV2(runtimeabi.MemoryRuntimeV2StatusOK)
}

func (c *kernelNormalStackCloneOwnerEmitterV2) emitResultV2() {
	e := c.e
	c.beginV2()
	c.requireLedgerStateV2(cloneStackArmedV2)
	c.requireLedgerTupleV2()
	c.requireUnboundLedgerV2()
	c.requireStartAndCloneArgsV2()
	c.requireSyscallSiteV2("__tetra_actor_reactor_clone_syscall_candidate_v3", 435)
	e.MovRdiFromRbpDisp(cloneStackSourceLocalV2)
	e.MovRaxFromRdiDisp(8)
	e.MovMem64RbpDispRax(cloneStackRawResultLocalV2)
	e.TestRaxRax()
	negative := e.JlRel32()
	present := e.JnzRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle) // parent cannot return child zero
	patchMemoryRuntimeJump(e, present, len(e.Buf))
	e.CmpRaxImm32(0x7fffffff)
	bounded := emitAllocateJbeRel32(e)
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, bounded, len(e.Buf))
	c.requireSourceStateV2(3) // actual native positive clone return recorded
	e.MovRdiFromRbpDisp(cloneStackSourceLocalV2)
	for _, offset := range []int32{16, 24} {
		e.MovEaxFromRdiDisp(offset)
		c.requireRaxEqualsLocalV2(cloneStackRawResultLocalV2)
	}
	e.MovRdiFromRbpDisp(cloneStackLedgerLocalV2)
	e.MovRaxFromRbpDisp(cloneStackRawResultLocalV2)
	e.MovMem64RdiDispRax(cloneStackLedgerPositiveTIDV2)
	e.MovMem64RdiDispRax(cloneStackLedgerRawCloneResultV2)
	// Child proof can race this parent result. It is mandatory for eventual
	// retained join/reclaim, never a reason to abort a possible child here.
	c.storeLedgerStateV2(cloneStackRunningV2)
	c.failV2(runtimeabi.MemoryRuntimeV2StatusOK)

	patchMemoryRuntimeJump(e, negative, len(e.Buf))
	c.requireSourceStateV2(6)
	e.MovRaxFromRbpDisp(cloneStackRawResultLocalV2)
	e.Emit(0x48, 0x3d, 0x01, 0xf0, 0xff, 0xff) // cmp rax,-4095: exact syscall errno range
	errno := e.JaeRel32()
	c.failV2(runtimeabi.MemoryRuntimeV2StatusStaleHandle)
	patchMemoryRuntimeJump(e, errno, len(e.Buf))
	e.MovRdiFromRbpDisp(cloneStackSourceLocalV2)
	for offset := int32(16); offset < 64; offset += 8 {
		e.MovRaxFromRdiDisp(offset)
		c.requireRaxConstantV2(0)
	}
	c.requirePreparedShadowV2()
	c.preflightDebitV2()
	e.MovRdiFromRbpDisp(cloneStackLedgerLocalV2)
	e.MovRaxFromRbpDisp(cloneStackRawResultLocalV2)
	e.MovMem64RdiDispRax(cloneStackLedgerRawCloneResultV2)
	c.storeLedgerStateV2(cloneStackFailedUnmapInflightV2)
	c.unmapOrFatalV2()
	c.debitV2()
	c.retireOutputV2()
	// This OK is successful exact negative-result classification and cleanup.
	// The caller must still branch on its original negative clone result.
	c.failV2(runtimeabi.MemoryRuntimeV2StatusOK)
}
