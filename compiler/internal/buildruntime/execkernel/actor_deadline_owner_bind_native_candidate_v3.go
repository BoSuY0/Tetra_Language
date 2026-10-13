package execkernel

import (
	"bytes"
	"encoding/hex"
	"fmt"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/buildruntime/trustedunits"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

const (
	ActorDeadlineOwnerBindSymbolV3 = "__tetra_actor_deadline_coordinator_bind_" +
		"candidate_v3"
	ActorDeadlineOwnerBindIncomingReturnSymbolV3  = "__rtm_actor_coordinator_deadline_bind_return_v3"
	ActorDeadlineOwnerBindLiveBeginReturnSymbolV3 = "__tetra_actor_deadline_coordinator_bind_live_" +
		"begin_return_v3"
	ActorDeadlineOwnerBindLiveEndReturnSymbolV3 = "__tetra_actor_deadline_coordinator_bind_live_end_" +
		"return_v3"
	actorDeadlineOwnerIssuerSourceV3 = "__rtm_actor_coordinator_owner_generation_source_" +
		"candidate_v3"
	actorDeadlineOwnerBindPrefixSymbolV3 = "__tetra_actor_deadline_coordinator_bind_prefix_" +
		"candidate_v3"
	actorDeadlineOwnerBindPrefixV3             = "tetra.actor.scope-owner-contract.v1\x00"
	actorDeadlineOwnerBindScratchBytesV3       = 2048
	actorDeadlineOwnerBindSHAStackBytesV3      = 544
	actorDeadlineOwnerBindChildCopiesV3        = 256
	actorDeadlineOwnerBindBridgeCopyV3         = 1024
	actorDeadlineOwnerBindCoordinatorCopyV3    = 1152
	actorDeadlineOwnerBindRuntimeCopyV3        = 1216
	actorDeadlineOwnerBindIssuerCopyV3         = 1280
	actorDeadlineOwnerBindMessageV3            = 1536
	actorDeadlineOwnerBindDigestV3             = 1824
	actorDeadlineOwnerBindLifeControlV3        = 1856
	actorDeadlineOwnerBindRootGenerationV3     = 1864
	actorDeadlineOwnerBindMainIdentityV3       = 1872
	actorDeadlineOwnerBindKernelHandleV3       = 1880
	actorDeadlineCoordinatorScopeRowOffsetV3   = 1052672
	actorDeadlineCoordinatorScopeIndexOffsetV3 = 46151936
	actorDeadlineCoordinatorScopeRowsOffsetV3  = 42995968
	actorDeadlineCoordinatorNodeOffsetV3       = 528384
)

// These records come from the actual emitter and are replay checked with the
// whole wire. They are detached observations, not caller patch authority.
type ActorDeadlineOwnerBindCallSiteV3 struct {
	TargetSymbol            string
	ExpectedTargetImmediate uint32
	CallDisplacement        uint32
	ReturnSymbol            string
	ContractDigest          [32]byte
	CallABIDigest           [32]byte
}
type ActorDeadlineOwnerBindDisjointFlowV3 struct {
	CompareOffset                   uint32
	BelowDisplacement               uint32
	AboveOverlapRefusalDisplacement uint32
	DoneDisplacement                uint32
	BelowOffset                     uint32
	BelowOverlapRefusalDisplacement uint32
	EndOffset                       uint32
}
type ActorDeadlineOwnerBindTLSAliasSiteV3 struct {
	OtherStackSlot  int32
	OtherBytes      uint32
	OtherLoadOffset uint32
	Flow            ActorDeadlineOwnerBindDisjointFlowV3
}
type ActorDeadlineOwnerBindNativeSitesV3 struct {
	EntryOffset                      uint32
	IncomingReturnSymbol             string
	ExpectedContinuationImmediate    uint32
	TargetPreflightEndOffset         uint32
	DataPreflightEndOffset           uint32
	TLSOriginReadOffset              uint32
	TLSRangeCheckStartOffset         uint32
	TLSUpperBoundImmediate           uint32
	TLSRangeRefusalDisplacements     [4]uint32
	TLSAliasChecks                   [21]ActorDeadlineOwnerBindTLSAliasSiteV3
	TLSRangeCheckEndOffset           uint32
	TLSFirstReadOffset               uint32
	TLSContextEndOffset              uint32
	FirstMappingReadOffset           uint32
	Calls                            [2]ActorDeadlineOwnerBindCallSiteV3
	ScopeOwnerDigestCallDisplacement uint32
	ScopeOwnerDigestVerifiedOffset   uint32
	ScopeCensusOffset                uint32
	InitialNodeCensusOffset          uint32
	InitialNodeCensusEndOffset       uint32
	NodeClaimExpectedImmediate       uint32
	NodeClaimValueImmediate          uint32
	NodeClaimCASOffset               uint32
	NodeOwnerStoreOffset             uint32
	FinalLiveRecheckOffset           uint32
	FinalNodeCensusOffset            uint32
	NodePublishExpectedImmediate     uint32
	NodePublishValueImmediate        uint32
	NodePublishCASOffset             uint32
	FinalPublicationRecheckOffset    uint32
	RefusalReturnOffset              uint32
	NormalEpilogueOffset             uint32
}
type ActorDeadlineOwnerBindNativeCandidateV3 struct {
	wire                       []byte
	sites                      ActorDeadlineOwnerBindNativeSitesV3
	identityDigest             [32]byte
	bindingDigest              [32]byte
	initialNodeRefusalBranches []uint32
}

func (c *ActorDeadlineOwnerBindNativeCandidateV3) ObjectV3() (*tobj.Object, error) {
	if c == nil {
		return nil, fmt.Errorf("Deadline coordinator bind: source absent")
	}
	return tobj.ParseObject(append([]byte(nil), c.wire...))
}
func (
	c *ActorDeadlineOwnerBindNativeCandidateV3,
) EntrySitesV3() ActorDeadlineOwnerBindNativeSitesV3 {
	if c == nil {
		return ActorDeadlineOwnerBindNativeSitesV3{}
	}
	return c.sites
}

// This separate, unselected ordinary17 owns only the existing node bind for
// coordinator4096. The genuine ordinary16 issuer must already have claimed
// its own full64 generation and published the matching Scope ACTIVE identity.
// No frame, generation, tuple, node address or patch list is an input.
// Incoming/getter gates start at zero and refuse before any Data access.
// Source/role/placement and parent/transitive writer exclusion remain separate
// requirements of the closed native image. This leaf grants no join, terminal
// authority, READY transition, public admission or execution selection.
func BuildActorDeadlineOwnerBindNativeCandidateV3(
	identity *runtimeabi.ActorTaskMemoryIdentityCatalogV2,
	bindings *runtimeabi.MemoryActorChildBindingCatalogV2,
) (*ActorDeadlineOwnerBindNativeCandidateV3, error) {
	if err := actorRetainedVerifyCatalogsV2(identity, bindings); err != nil {
		return nil, err
	}
	shape, ok := runtimeabi.MemoryTypedOwnerArenaDescriptorForClassV2(
		runtimeabi.MemoryTypedOwnerResolverActorTaskV2,
		1,
	)
	if !ok || shape.ArenaBytes != 3670016 || shape.RowBytes != 896 || shape.RowCount != 4096 ||
		runtimeabi.KernelDeadlineServiceBytesV1 != 548864 ||
		runtimeabi.KernelDeadlineOwnerCountV1 != 4097 ||
		runtimeabi.KernelDeadlineOwnerNodeBytesV1 != 128 {
		return nil, fmt.Errorf("Deadline coordinator bind: frozen geometry differs")
	}
	structured, ok := bindings.BindingV2(runtimeabi.MemoryActorChildStructuredV1)
	if !ok || structured.ParentDescriptor.Extent != 46153728 {
		return nil, fmt.Errorf("Deadline coordinator bind: structured geometry differs")
	}
	leaf, _ := identity.LeafV2(runtimeabi.ActorTaskMemoryIntegratedV2)
	base, ok := identity.LeafV2(runtimeabi.ActorTaskMemoryBaseV2)
	if !ok {
		return nil, fmt.Errorf("Deadline coordinator bind: base identity absent")
	}
	var digests [6][32]byte
	for index, value := range map[int]string{0: runtimeabi.ActorRelationsSourceAPISHA256V1,
		5: "95c141978ce84dbd869dcfd70cbd4a3ed28e6786d759e7e4e8890b832ebd0b20"} {
		raw, err := hex.DecodeString(value)
		if err != nil || len(raw) != 32 {
			return nil, fmt.Errorf("Deadline coordinator bind: registry digest absent")
		}
		copy(digests[index][:], raw)
	}
	digests[1], digests[2] = structured.Source.SuccessorDigest, base.SuccessorDigest
	digests[3], digests[4] = runtimeabi.ExecutionKernelLayoutDigestBytesV1(),
		runtimeabi.MemoryRuntimeV2FullProviderDigest()
	contract, callABI := trustedunits.ActorLifecycleCoordinatorOwnerLiveWitnessGetterDigestsV3()
	if contract == ([32]byte{}) || callABI == ([32]byte{}) {
		return nil, fmt.Errorf("Deadline coordinator bind: live getter identity absent")
	}
	profile, err := tobj.NewObjectRequirementProfileV1(
		"linux-x64",
		tobj.ObjectRequirementKernelMemrtV1,
	)
	if err != nil {
		return nil, err
	}
	object := &tobj.Object{
		Target:             "linux-x64",
		Module:             "__tetra_actor_deadline_owner_bind_native_candidate_v3",
		CompilerVersion:    "tetra-actor-deadline-owner-bind-native-candidate-v3",
		RequirementProfile: &profile,
		RData:              []byte(actorDeadlineOwnerBindPrefixV3),
		RDataAlign:         8,
		Symbols: []tobj.Symbol{
			{
				Name:         ActorDeadlineOwnerBindSymbolV3,
				Section:      tobj.SymbolSectionCodeV1,
				HasSignature: true,
				ReturnSlots:  1,
			},
			{Name: actorDeadlineOwnerBindPrefixSymbolV3, Section: tobj.SymbolSectionRDataV1},
		},
	}
	a := &actorDeadlineOwnerBindAssemblerV3{
		actorRetainedAssemblerV2: actorRetainedAssemblerV2{e: &x64.Emitter{}, object: object},
		bindings:                 bindings,
		integrated:               leaf.SuccessorDigest,
		composite:                shape.LayoutDigest,
		registryDigests:          digests,
		getterContract:           contract,
		getterABI:                callABI,
	}
	a.emit()
	sha, err := trustedunits.BuildOwnedSHA256CodeV1()
	if err != nil {
		return nil, err
	}
	shaAt := len(a.e.Buf)
	a.e.Emit(sha...)
	if err := x64.PatchRel32(
		a.e.Buf,
		int(a.sites.ScopeOwnerDigestCallDisplacement),
		shaAt,
	); err != nil {
		return nil, err
	}
	for _, patch := range a.codePatches {
		target := a.sites.Calls[patch.call].ExpectedTargetImmediate
		if patch.returned {
			target = a.sites.Calls[patch.call].CallDisplacement + 4
		}
		if err := x64.PatchRel32(a.e.Buf, patch.at, int(target)); err != nil {
			return nil, err
		}
	}
	object.Code = a.e.Buf
	wire, err := tobj.MarshalObject(object)
	if err != nil {
		return nil, err
	}
	return &ActorDeadlineOwnerBindNativeCandidateV3{
		wire:                       wire,
		sites:                      a.sites,
		identityDigest:             identity.DigestV2(),
		bindingDigest:              bindings.DigestV2(),
		initialNodeRefusalBranches: append([]uint32(nil), a.initialNodeRefusalBranches...),
	}, nil
}
func ValidateActorDeadlineOwnerBindNativeCandidateV3(
	c *ActorDeadlineOwnerBindNativeCandidateV3,
	identity *runtimeabi.ActorTaskMemoryIdentityCatalogV2,
	bindings *runtimeabi.MemoryActorChildBindingCatalogV2,
) error {
	if c == nil {
		return fmt.Errorf("Deadline coordinator bind: source absent")
	}
	want, err := BuildActorDeadlineOwnerBindNativeCandidateV3(identity, bindings)
	if err != nil {
		return err
	}
	if !bytes.Equal(c.wire, want.wire) || c.sites != want.sites ||
		c.identityDigest != want.identityDigest ||
		c.bindingDigest != want.bindingDigest ||
		len(c.initialNodeRefusalBranches) != len(want.initialNodeRefusalBranches) {
		return fmt.Errorf("Deadline coordinator bind: source replay differs")
	}
	for i, at := range c.initialNodeRefusalBranches {
		if at != want.initialNodeRefusalBranches[i] {
			return fmt.Errorf("Deadline coordinator bind: native census inventory differs")
		}
	}
	return nil
}

type actorDeadlineOwnerBindCodePatchV3 struct {
	at, call int
	returned bool
}
type actorDeadlineOwnerBindSpanV3 struct {
	slot  int32
	bytes uint32
}
type actorDeadlineOwnerBindAssemblerV3 struct {
	actorRetainedAssemblerV2
	bindings                   *runtimeabi.MemoryActorChildBindingCatalogV2
	integrated, composite      [32]byte
	registryDigests            [6][32]byte
	getterContract, getterABI  [32]byte
	sites                      ActorDeadlineOwnerBindNativeSitesV3
	codePatches                []actorDeadlineOwnerBindCodePatchV3
	initialNodeRefusalBranches []uint32
}

func (a *actorDeadlineOwnerBindAssemblerV3) zero(base int, start, words int32) {
	for i := int32(0); i < words; i++ {
		a.word(base, start+8*i, 0)
	}
}
func (a *actorDeadlineOwnerBindAssemblerV3) span(reg int, bytes, alignment uint32) uint32 {
	a.nonzero(reg)
	a.aligned(reg, alignment-1)
	a.endChecked(reg, bytes)
	// Match the actual role getter's lower canonical userspace envelope.
	// The complete exclusive end must be representable before any dereference.
	upper := a.imm(arRDXV2, uint64(1)<<47)
	a.cmp(arRAXV2, arRDXV2)
	a.invalid = append(a.invalid, a.e.JaRel32())
	return upper
}

func (a *actorDeadlineOwnerBindAssemblerV3) disjoint(
	first int,
	firstBytes uint32,
	second int,
	secondBytes uint32,
) ActorDeadlineOwnerBindDisjointFlowV3 {
	flow := ActorDeadlineOwnerBindDisjointFlowV3{CompareOffset: uint32(len(a.e.Buf))}
	a.cmp(first, second)
	below := a.e.JbRel32()
	flow.BelowDisplacement = uint32(below)
	a.mov(arRAXV2, second)
	a.e.AddRaxImm32(int32(secondBytes))
	a.cmp(first, arRAXV2)
	bad := a.e.JbRel32()
	a.invalid = append(a.invalid, bad)
	flow.AboveOverlapRefusalDisplacement = uint32(bad)
	done := a.e.JmpRel32()
	flow.DoneDisplacement = uint32(done)
	flow.BelowOffset = uint32(len(a.e.Buf))
	_ = x64.PatchRel32(a.e.Buf, below, int(flow.BelowOffset))
	a.mov(arRAXV2, first)
	a.e.AddRaxImm32(int32(firstBytes))
	a.cmp(second, arRAXV2)
	bad = a.e.JbRel32()
	a.invalid = append(a.invalid, bad)
	flow.BelowOverlapRefusalDisplacement = uint32(bad)
	flow.EndOffset = uint32(len(a.e.Buf))
	_ = x64.PatchRel32(a.e.Buf, done, int(flow.EndOffset))
	return flow
}
func (a *actorDeadlineOwnerBindAssemblerV3) copy(slot, to int32, bytes uint32, initial bool) {
	if initial {
		a.load(arRSIV2, arRSPV2, slot)
		a.lea(arRDIV2, arRSPV2, to)
		a.e.MovEcxImm32(bytes / 8)
		a.e.Emit(0xf3, 0x48, 0xa5)
	}
	a.load(arRSIV2, arRSPV2, slot)
	a.lea(arRDIV2, arRSPV2, to)
	a.e.MovEcxImm32(bytes / 8)
	a.e.Emit(0xf3, 0x48, 0xa7)
	a.invalid = append(a.invalid, a.e.JnzRel32())
}
func (a *actorDeadlineOwnerBindAssemblerV3) expectTarget(call int) {
	// These reads are from this constructor's own RX Code, before Data. The
	// zero MOVABS and the actual E8 must both bind to the same issued getter.
	a.e.Emit(0x4c, 0x8b, 0x1d, 0, 0, 0, 0)
	a.codePatches = append(
		a.codePatches,
		actorDeadlineOwnerBindCodePatchV3{len(a.e.Buf) - 4, call, false},
	)
	a.nonzero(arR11V2)
	a.e.Emit(0x4c, 0x8d, 0x15, 0, 0, 0, 0)
	a.codePatches = append(
		a.codePatches,
		actorDeadlineOwnerBindCodePatchV3{len(a.e.Buf) - 4, call, true},
	)
	a.e.Emit(0x41, 0x80, 0x7a, 0xfb, 0xe8)
	a.invalid = append(a.invalid, a.e.JnzRel32())
	a.e.Emit(0x49, 0x63, 0x42, 0xfc)
	a.rr(0x01, arRAXV2, arR10V2)
	a.equal(arRAXV2, arR11V2)
}
func (a *actorDeadlineOwnerBindAssemblerV3) live(call int, returned string) {
	s := ActorDeadlineOwnerBindCallSiteV3{
		TargetSymbol:   trustedunits.ActorLifecycleCoordinatorOwnerLiveWitnessGetterSymbolV3,
		ReturnSymbol:   returned,
		ContractDigest: a.getterContract,
		CallABIDigest:  a.getterABI,
	}
	s.ExpectedTargetImmediate = a.imm(arR11V2, 0)
	a.nonzero(arR11V2)
	a.expectTarget(call)
	s.CallDisplacement = uint32(a.e.CallRel32())
	a.object.Symbols = append(
		a.object.Symbols,
		tobj.Symbol{Name: returned, Section: tobj.SymbolSectionCodeV1, Offset: s.CallDisplacement + 4},
	)
	a.sites.Calls[call] = s
	a.load(arR8V2, arRSPV2, 136)
	a.equal(arRAXV2, arR8V2)
}
func (a *actorDeadlineOwnerBindAssemblerV3) emit() {
	a.sites.IncomingReturnSymbol = ActorDeadlineOwnerBindIncomingReturnSymbolV3
	a.sites.ExpectedContinuationImmediate = a.imm(arR11V2, 0)
	a.nonzero(arR11V2)
	a.load(arRAXV2, arRSPV2, 0)
	a.equal(arRAXV2, arR11V2)
	a.incomingCallOrigin(0)
	preflight := append([]int(nil), a.invalid...)
	a.invalid = nil
	a.e.PushRbp()
	a.e.PushRbx()
	a.e.PushR12()
	a.e.PushR13()
	a.e.PushR14()
	a.e.Emit(0x48, 0x81, 0xec)
	a.u32(actorDeadlineOwnerBindScratchBytesV3)
	a.e.Emit(0xfc)
	// There is no assumed retained-frame delta after issuer SHA scratch.
	// R12 is preserved and never dereferenced as authority by this binder.
	a.expectTarget(0)
	a.expectTarget(1)
	a.sites.TargetPreflightEndOffset = uint32(len(a.e.Buf))
	a.pointers()
	a.live(0, ActorDeadlineOwnerBindLiveBeginReturnSymbolV3)
	a.witness(true)
	a.context(true)
	a.registry()
	a.issuer()
	a.ownerIdentity()
	a.ownerDigest()
	a.scopeCensus()
	a.freeScopes()
	a.load(arR14V2, arRSPV2, 248)
	a.sites.InitialNodeCensusOffset = uint32(len(a.e.Buf))
	first := len(a.invalid)
	a.node(0x100, false)
	a.sites.InitialNodeCensusEndOffset = uint32(len(a.e.Buf))
	for _, at := range a.invalid[first:] {
		a.initialNodeRefusalBranches = append(a.initialNodeRefusalBranches, uint32(at))
	}
	a.sites.NodeClaimExpectedImmediate = a.imm(arRAXV2, 0x100)
	a.sites.NodeClaimValueImmediate = a.imm(arRCXV2, 0x201)
	a.sites.NodeClaimCASOffset = uint32(len(a.e.Buf))
	a.e.Emit(0xf0, 0x49, 0x0f, 0xb1, 0x0e)
	a.invalid = append(a.invalid, a.e.JnzRel32())
	// A failed claim writes no owner/protocol field. Any failure after this
	// claim retains BINDING and its actual payload; no EMPTY/reissue rollback.
	a.node(0x201, false)
	a.issuer()
	a.ownerIdentity()
	a.load(arRAXV2, arRSPV2, 224)
	a.sites.NodeOwnerStoreOffset = uint32(len(a.e.Buf))
	a.store(arR14V2, 120, arRAXV2)
	a.node(0x201, true)
	a.sites.FinalLiveRecheckOffset = uint32(len(a.e.Buf))
	a.live(1, ActorDeadlineOwnerBindLiveEndReturnSymbolV3)
	// A fresh protected accessor does not seal RW tuples. Compare complete
	// live sources again and check all finite cold scope/index/node predicates.
	// Whole-image writer/no-reentry/alias proof remains a separate closed gate.
	a.witness(false)
	a.context(false)
	a.registry()
	a.issuer()
	a.ownerIdentity()
	a.ownerDigestMatch()
	a.scopeCensus()
	a.freeScopes()
	a.load(arR14V2, arRSPV2, 248)
	a.sites.FinalNodeCensusOffset = uint32(len(a.e.Buf))
	a.node(0x201, true)
	a.sites.NodePublishExpectedImmediate = a.imm(arRAXV2, 0x201)
	a.sites.NodePublishValueImmediate = a.imm(arRCXV2, 0x202)
	a.sites.NodePublishCASOffset = uint32(len(a.e.Buf))
	a.e.Emit(0xf0, 0x49, 0x0f, 0xb1, 0x0e)
	a.invalid = append(a.invalid, a.e.JnzRel32())
	a.sites.FinalPublicationRecheckOffset = uint32(len(a.e.Buf))
	a.node(0x202, true)
	a.issuer()
	a.ownerIdentity()
	a.witness(false)
	a.e.XorEaxEax()
	success := a.e.JmpRel32()
	failure := len(a.e.Buf)
	a.sites.RefusalReturnOffset = uint32(failure)
	a.e.MovEaxImm32(uint32(runtimeabi.ExecStatusBusyV1))
	returnAt := len(a.e.Buf)
	a.sites.NormalEpilogueOffset = uint32(returnAt)
	a.e.Emit(0x48, 0x81, 0xc4)
	a.u32(actorDeadlineOwnerBindScratchBytesV3)
	a.e.PopR14()
	a.e.PopR13()
	a.e.PopR12()
	a.e.PopRbx()
	a.e.PopRbp()
	a.e.Ret()
	preFailure := len(a.e.Buf)
	a.e.MovEaxImm32(uint32(runtimeabi.ExecStatusBusyV1))
	a.e.Ret()
	for _, at := range a.invalid {
		_ = x64.PatchRel32(a.e.Buf, at, failure)
	}
	for _, at := range preflight {
		_ = x64.PatchRel32(a.e.Buf, at, preFailure)
	}
	_ = x64.PatchRel32(a.e.Buf, success, returnAt)
}

func (a *actorDeadlineOwnerBindAssemblerV3) dataSpans() []actorDeadlineOwnerBindSpanV3 {
	spans := []actorDeadlineOwnerBindSpanV3{
		{96, 128},
		{104, 64},
		{112, 128},
		{120, runtimeabi.KernelRuntimeGlobalBytesV1},
		{128, 896},
		{136, 128},
		{184, actorDeadlineOwnerBindScratchBytesV3 + actorDeadlineOwnerBindSHAStackBytesV3 + 48},
	}
	for kind := 1; kind <= 6; kind++ {
		size := uint32(128)
		if kind == 6 {
			size = 192
		}
		spans = append(spans, actorDeadlineOwnerBindSpanV3{int32((kind - 1) * 8), size})
	}
	return spans
}
func (a *actorDeadlineOwnerBindAssemblerV3) pointers() {
	for kind := 1; kind <= 6; kind++ {
		a.named(arR8V2, fmt.Sprintf("__rtm_actor_child_source_%02d_v3", kind), 0)
		size := uint32(128)
		if kind == 6 {
			size = 192
		}
		a.span(arR8V2, size, 64)
		a.store(arRSPV2, int32((kind-1)*8), arR8V2)
	}
	for _, row := range []struct {
		slot int32
		size uint32
		name string
	}{{96, 128, actorRuntimeEntrySourceV3}, {104, 64, actorChildrenCoordinatorSourceV3},
		{112, 128, actorDeadlineOwnerIssuerSourceV3}, {
			120,
			runtimeabi.KernelRuntimeGlobalBytesV1,
			"__tetra_kernel_runtime_global_v1",
		},
		{128, 896, ActorRetainedMainSourceSymbolV2}, {136, 128, actorLifecycleWitnessDataV3}} {
		a.named(arR8V2, row.name, 0)
		a.span(arR8V2, row.size, 64)
		a.store(arRSPV2, row.slot, arR8V2)
	}
	a.mov(arR8V2, arRSPV2)
	a.e.Emit(0x49, 0x81, 0xe8)
	a.u32(actorDeadlineOwnerBindSHAStackBytesV3)
	a.invalid = append(a.invalid, a.e.JbRel32())
	a.span(arR8V2, actorDeadlineOwnerBindScratchBytesV3+actorDeadlineOwnerBindSHAStackBytesV3+48, 8)
	a.store(arRSPV2, 184, arR8V2)
	spans := a.dataSpans()
	for i, current := range spans {
		for _, earlier := range spans[:i] {
			a.load(arR8V2, arRSPV2, current.slot)
			a.load(arR9V2, arRSPV2, earlier.slot)
			a.disjoint(arR8V2, current.bytes, arR9V2, earlier.bytes)
		}
	}
	a.sites.DataPreflightEndOffset = uint32(len(a.e.Buf))
}
func (a *actorDeadlineOwnerBindAssemblerV3) witness(initial bool) {
	a.load(arR8V2, arRSPV2, 136)
	a.word(arR8V2, 0, 2)
	for _, field := range []struct{ off, slot int32 }{
		{8, actorDeadlineOwnerBindLifeControlV3},
		{16, actorDeadlineOwnerBindRootGenerationV3},
		{24, actorDeadlineOwnerBindMainIdentityV3},
		{32, actorDeadlineOwnerBindKernelHandleV3},
	} {
		a.load(arRAXV2, arR8V2, field.off)
		a.nonzero(arRAXV2)
		if initial {
			a.store(arRSPV2, field.slot, arRAXV2)
		} else {
			a.same(arR8V2, field.off, arRSPV2, field.slot)
		}
	}
	a.load(arRAXV2, arR8V2, 8)
	a.mov(arRDXV2, arRAXV2)
	a.e.Emit(0x48, 0xc1, 0xea, 16)
	a.nonzero(arRDXV2)
	a.e.Emit(0x48, 0x25, 0xff, 0xff, 0, 0)
	a.imm(arRDXV2, 3)
	a.equal(arRAXV2, arRDXV2)
	a.word32(arR8V2, 28, trustedunits.RuntimeTrustedProfileKernelCombinedV1)
	a.mem(0x8b, arRAXV2, arR8V2, 24, false)
	a.nonzero(arRAXV2)
	a.zero(arR8V2, 72, 7)
	a.word(arR8V2, 0, 2)
}
func (a *actorDeadlineOwnerBindAssemblerV3) context(initial bool) {
	for kind := 0; kind < 6; kind++ {
		a.copy(int32(kind*8), actorDeadlineOwnerBindChildCopiesV3+int32(kind*128), 128, initial)
	}
	a.copy(96, actorDeadlineOwnerBindBridgeCopyV3, 128, initial)
	a.copy(104, actorDeadlineOwnerBindCoordinatorCopyV3, 64, initial)
	a.copy(112, actorDeadlineOwnerBindIssuerCopyV3, 128, initial)
	a.lea(arR13V2, arRSPV2, actorDeadlineOwnerBindBridgeCopyV3)
	a.word(arR13V2, 0, 2)
	a.word(arR13V2, 16, 3670016)
	a.word(arR13V2, 24, 1)
	a.digest(arR13V2, 80, a.composite)
	a.word(arR13V2, 112, 0)
	a.word(arR13V2, 120, 0)
	for _, field := range []struct{ off, slot int32 }{{40, 192}, {48, 200}, {56, 208}} {
		a.load(arRAXV2, arR13V2, field.off)
		a.nonzero(arRAXV2)
		if initial {
			a.store(arRSPV2, field.slot, arRAXV2)
		} else {
			a.same(arR13V2, field.off, arRSPV2, field.slot)
		}
	}
	a.load(arRAXV2, arR13V2, 40)
	a.imm(arRDXV2, (uint64(1)<<48)-1)
	a.cmp(arRAXV2, arRDXV2)
	a.invalid = append(a.invalid, a.e.JaRel32())
	a.load(arR8V2, arRSPV2, 136)
	a.same(arR13V2, 64, arR8V2, 48)
	a.same(arR13V2, 72, arR8V2, 56)
	a.load(arR8V2, arR13V2, 32)
	a.span(arR8V2, 4096, 4096)
	if initial {
		a.store(arRSPV2, 144, arR8V2)
	} else {
		a.same(arR13V2, 32, arRSPV2, 144)
	}
	a.load(arR8V2, arR13V2, 8)
	a.span(arR8V2, 3670016, 4096)
	if initial {
		a.store(arRSPV2, 152, arR8V2)
	} else {
		a.same(arR13V2, 8, arRSPV2, 152)
	}
	a.lea(arR8V2, arRSPV2, actorDeadlineOwnerBindCoordinatorCopyV3)
	a.word(arR8V2, 0, 4)
	a.same(arR8V2, 8, arRSPV2, 192)
	a.same(arR8V2, 16, arRSPV2, 200)
	a.same(arR8V2, 24, arRSPV2, 208)
	a.digest(arR8V2, 32, a.integrated)
	for kind := runtimeabi.MemoryActorChildKindV1(1); kind <= 6; kind++ {
		binding, _ := a.bindings.BindingV2(kind)
		d := binding.ParentDescriptor
		a.lea(arR14V2, arRSPV2, actorDeadlineOwnerBindChildCopiesV3+int32(kind-1)*128)
		a.word(arR14V2, 8, d.Extent)
		a.word(arR14V2, 16, (uint64(1)<<32)|uint64(kind))
		a.word(arR14V2, 24, (((uint64(1)<<32)|uint64(kind))<<3)|uint64(kind))
		a.same(arR14V2, 32, arRSPV2, 200)
		a.same(arR14V2, 40, arRSPV2, 208)
		a.word(arR14V2, 48, uint64(d.GroupRank)<<32|uint64(d.Kind))
		a.word(arR14V2, 56, uint64(d.EntryKind))
		a.word(arR14V2, 64, 3)
		a.same(arR14V2, 72, arRSPV2, 192)
		a.digest(arR14V2, 80, binding.Source.SuccessorDigest)
		a.zero(arR14V2, 112, 2)
		a.load(arR8V2, arR14V2, 0)
		a.span(arR8V2, uint32(d.Extent), 4096)
		if initial {
			a.store(arRSPV2, 48+int32(kind-1)*8, arR8V2)
		} else {
			a.same(arR14V2, 0, arRSPV2, 48+int32(kind-1)*8)
		}
	}
	// Checked owned ranges precede every VMA read. Static Data, current stack,
	// Runtime, composite parent and all six mappings are pairwise disjoint.
	vm := []actorDeadlineOwnerBindSpanV3{{144, 4096}, {152, 3670016}}
	for kind := runtimeabi.MemoryActorChildKindV1(1); kind <= 6; kind++ {
		binding, _ := a.bindings.BindingV2(kind)
		vm = append(
			vm,
			actorDeadlineOwnerBindSpanV3{48 + int32(kind-1)*8, uint32(binding.ParentDescriptor.Extent)},
		)
	}
	data := a.dataSpans()
	for i, current := range vm {
		for _, earlier := range vm[:i] {
			a.load(arR8V2, arRSPV2, current.slot)
			a.load(arR9V2, arRSPV2, earlier.slot)
			a.disjoint(arR8V2, current.bytes, arR9V2, earlier.bytes)
		}
		for _, other := range data {
			a.load(arR8V2, arRSPV2, current.slot)
			a.load(arR9V2, arRSPV2, other.slot)
			a.disjoint(arR8V2, current.bytes, arR9V2, other.bytes)
		}
	}
	// TLS comes only from the actual owned canonical binding. Its complete
	// range, all Data/stack aliases and every VMA alias must be checked before
	// the first dependent Runtime read, including every final recheck path.
	a.attachedCapturedMain(initial)
	a.load(arR8V2, arRSPV2, 144)
	a.lea(arR8V2, arR8V2, 128)
	a.store(arRSPV2, 232, arR8V2)
	if initial {
		a.sites.FirstMappingReadOffset = uint32(len(a.e.Buf))
	}
	a.copy(232, actorDeadlineOwnerBindRuntimeCopyV3, 64, initial)
	a.lea(arR8V2, arRSPV2, actorDeadlineOwnerBindRuntimeCopyV3)
	a.word(arR8V2, 0, (uint64(2)<<32)|2)
	a.same(arR8V2, 8, arRSPV2, 192)
	a.same(arR8V2, 16, arRSPV2, 200)
	a.same(arR8V2, 24, arRSPV2, 208)
	a.digest(arR8V2, 32, a.integrated)
	a.attachedCapturedMain(false)
	// All initial full source copies are compared to their live exact origins
	// again after the VMA/header work. A phase-only snapshot is insufficient.
	for kind := 0; kind < 6; kind++ {
		a.copy(int32(kind*8), actorDeadlineOwnerBindChildCopiesV3+int32(kind*128), 128, false)
	}
	a.copy(96, actorDeadlineOwnerBindBridgeCopyV3, 128, false)
	a.copy(104, actorDeadlineOwnerBindCoordinatorCopyV3, 64, false)
	a.copy(112, actorDeadlineOwnerBindIssuerCopyV3, 128, false)
}
func (a *actorDeadlineOwnerBindAssemblerV3) attachedCapturedMain(initial bool) {
	a.load(arR10V2, arRSPV2, 120)
	a.word32(arR10V2, 0, 0)
	a.lea(arR8V2, arR10V2, runtimeabi.KernelRuntimeGlobalWorkerBindingArenaOffsetV1)
	a.store(arRSPV2, 160, arR8V2)
	a.lea(arR9V2, arR10V2, runtimeabi.KernelRuntimeGlobalWorkerLocalArenaOffsetV1)
	a.store(arRSPV2, 168, arR9V2)
	a.equal(arR15V2, arR9V2)
	for _, row := range []struct {
		base  int
		off   int32
		value uint32
	}{{arR8V2, 0, 1}, {arR8V2, 4, 192}, {arR8V2, 8, 4}, {arR8V2, 12, 1},
		{arR9V2, 76, 1}, {arR9V2, 80, 192}, {arR9V2, 84, 0}} {
		a.word32(row.base, row.off, row.value)
	}
	a.word(arR8V2, 16, 0)
	a.word(arR8V2, 24, 1)
	a.same(arR8V2, 32, arRSPV2, actorDeadlineOwnerBindKernelHandleV3)
	a.word(arR8V2, 72, 1)
	a.word(arR8V2, 184, 0)
	a.load(arRAXV2, arR8V2, 56)
	a.equal(arRAXV2, arR9V2)
	a.load(arRAXV2, arR9V2, 0)
	a.equal(arRAXV2, arR9V2)
	a.load(arRAXV2, arR9V2, 8)
	a.equal(arRAXV2, arR10V2)
	a.load(arRAXV2, arR9V2, 16)
	a.equal(arRAXV2, arR8V2)
	a.word(arR9V2, 24, 1)
	a.load(arR13V2, arRSPV2, 128)
	a.word(arR13V2, 0, 2)
	a.load(arRAXV2, arR13V2, 16)
	a.equal(arRAXV2, arR10V2)
	a.load(arRAXV2, arR13V2, 24)
	a.equal(arRAXV2, arR8V2)
	a.load(arRAXV2, arR13V2, 32)
	a.equal(arRAXV2, arR9V2)
	a.same(arR13V2, 40, arRSPV2, 136)
	a.same(arR13V2, 48, arRSPV2, actorDeadlineOwnerBindLifeControlV3)
	a.same(arR13V2, 56, arRSPV2, actorDeadlineOwnerBindRootGenerationV3)
	a.same(arR13V2, 64, arRSPV2, 144)
	a.same(arR13V2, 72, arRSPV2, 192)
	a.load(arR11V2, arRSPV2, 136)
	a.same(arR13V2, 80, arR11V2, 48)
	a.same(arR13V2, 88, arR11V2, 56)
	a.same(arR8V2, 64, arR13V2, 80)
	a.same(arR9V2, 88, arR13V2, 80)
	a.mem(0x8b, arRAXV2, arRSPV2, actorDeadlineOwnerBindMainIdentityV3, false)
	a.mov(arRDXV2, arRAXV2)
	a.e.Emit(0x48, 0xc1, 0xe2, 32)
	a.rr(0x09, arRAXV2, arRDXV2)
	a.load(arRDXV2, arR13V2, 120)
	a.equal(arRAXV2, arRDXV2)
	// The fresh role getter independently authenticates real FS/public TLS.
	// This binder compares its canonical rows without dereferencing frame8,
	// witness.frame40, Memory control56 or the caller's preserved R12.
	if initial {
		a.sites.TLSOriginReadOffset = uint32(len(a.e.Buf))
	}
	a.load(arR11V2, arR8V2, 40)
	first := len(a.invalid)
	if initial {
		a.sites.TLSRangeCheckStartOffset = uint32(len(a.e.Buf))
	}
	upper := a.span(arR11V2, runtimeabi.MemrtTLSSlotBytesV1, runtimeabi.MemrtTLSSlotAlignV1)
	if initial {
		a.sites.TLSUpperBoundImmediate = upper
		for index, at := range a.invalid[first:] {
			a.sites.TLSRangeRefusalDisplacements[index] = uint32(at)
		}
	}
	spans := a.dataSpans()
	vm := []actorDeadlineOwnerBindSpanV3{{144, 4096}, {152, 3670016}}
	for kind := runtimeabi.MemoryActorChildKindV1(1); kind <= 6; kind++ {
		binding, _ := a.bindings.BindingV2(kind)
		vm = append(
			vm,
			actorDeadlineOwnerBindSpanV3{48 + int32(kind-1)*8, uint32(binding.ParentDescriptor.Extent)},
		)
	}
	spans = append(spans, vm...)
	for index, span := range spans {
		loadAt := uint32(len(a.e.Buf))
		a.load(arR14V2, arRSPV2, span.slot)
		flow := a.disjoint(arR11V2, runtimeabi.MemrtTLSSlotBytesV1, arR14V2, span.bytes)
		if initial {
			a.sites.TLSAliasChecks[index] = ActorDeadlineOwnerBindTLSAliasSiteV3{
				span.slot,
				span.bytes,
				loadAt,
				flow,
			}
		}
	}
	if initial {
		a.sites.TLSRangeCheckEndOffset = uint32(len(a.e.Buf))
		a.sites.TLSFirstReadOffset = uint32(len(a.e.Buf))
	}
	a.load(arRAXV2, arR11V2, 0)
	a.equal(arRAXV2, arR11V2)
	a.word(arR11V2, 16, 1)
	a.same(arR11V2, 24, arR13V2, 80)
	a.load(arRAXV2, arR11V2, 32)
	a.equal(arRAXV2, arR9V2)
	a.same(arR11V2, 8, arR8V2, 48)
	a.same(arR11V2, 8, arR9V2, 56)
	a.same(arR11V2, 368, arR8V2, 176)
	a.load(arRAXV2, arR11V2, 8)
	a.nonzero(arRAXV2)
	a.load(arRAXV2, arR11V2, 368)
	a.nonzero(arRAXV2)
	a.load(arRAXV2, arR13V2, 96)
	a.nonzero(arRAXV2)
	a.same(arR10V2, 48, arR13V2, 96)
	a.word(arR10V2, 56, 8192)
	a.word(arR10V2, 64, 1)
	a.same(arR9V2, 176, arR13V2, 96)
	a.load(arRAXV2, arR13V2, 104)
	a.nonzero(arRAXV2)
	a.load(arRAXV2, arR13V2, 112)
	a.nonzero(arRAXV2)
	a.zero(arR13V2, 128, 96)
	a.word(arR13V2, 0, 2)
	a.word32(arR8V2, 8, 4)
	if initial {
		a.sites.TLSContextEndOffset = uint32(len(a.e.Buf))
	}
}
func (a *actorDeadlineOwnerBindAssemblerV3) registry() {
	a.load(arR13V2, arRSPV2, 56)
	a.load(arRAXV2, arR13V2, 0)
	a.mov(arRDXV2, arRAXV2)
	a.e.Emit(0x48, 0xc1, 0xea, 16)
	a.load(arR8V2, arRSPV2, 192)
	a.equal(arRDXV2, arR8V2)
	a.store(arRSPV2, 216, arRDXV2)
	a.mov(arRDXV2, arR8V2)
	a.e.Emit(0x48, 0xc1, 0xe2, 16, 0x48, 0x83, 0xca, 2)
	a.equal(arRAXV2, arRDXV2)
	a.same(arR13V2, 8, arRSPV2, 216)
	for _, field := range []struct{ off, delta int32 }{
		{16, 4096},
		{24, 1052928},
		{32, 43006208},
		{40, 43792640},
	} {
		a.lea(arRAXV2, arR13V2, field.delta)
		a.load(arRDXV2, arR13V2, field.off)
		a.equal(arRAXV2, arRDXV2)
	}
	for _, field := range []struct {
		off   int32
		value uint64
	}{{48, 46153728}, {80, 2113536}, {96, 548864}, {104, (uint64(32) << 32) | 4097},
		{
			112,
			(uint64(256) << 32) | 131104,
		}, {120, (uint64(4096) << 32) | 320}, {128, (uint64(576) << 32) | 192}, {136, 4096}} {
		a.word(arR13V2, field.off, field.value)
	}
	a.same(arR13V2, 56, arRSPV2, 200)
	a.same(arR13V2, 64, arRSPV2, 208)
	a.same(arR13V2, 72, arRSPV2, 80)
	a.same(arR13V2, 88, arRSPV2, 88)
	for index, digest := range a.registryDigests {
		a.digest(arR13V2, 144+int32(index*32), digest)
	}
	a.lea(arRDIV2, arR13V2, 336)
	a.e.MovEcxImm32(3760 / 8)
	a.e.XorEaxEax()
	a.e.Emit(0xf3, 0x48, 0xaf)
	a.invalid = append(a.invalid, a.e.JnzRel32())
	a.lea(arRAXV2, arR13V2, actorDeadlineCoordinatorScopeRowOffsetV3)
	a.store(arRSPV2, 232, arRAXV2)
	a.lea(arRAXV2, arR13V2, actorDeadlineCoordinatorScopeIndexOffsetV3)
	a.store(arRSPV2, 240, arRAXV2)
	a.load(arR8V2, arRSPV2, 88)
	a.word(arR8V2, 0, (uint64(1)<<16)|2)
	a.digest(arR8V2, 56, a.registryDigests[3])
	a.lea(arRAXV2, arR8V2, actorDeadlineCoordinatorNodeOffsetV3)
	a.store(arRSPV2, 248, arRAXV2)
	a.load(arRAXV2, arR13V2, 0)
	a.load(arRDXV2, arRSPV2, 216)
	a.e.Emit(0x48, 0xc1, 0xe2, 16, 0x48, 0x83, 0xca, 2)
	a.equal(arRAXV2, arRDXV2)
}
func (a *actorDeadlineOwnerBindAssemblerV3) issuer() {
	a.load(arRBXV2, arRSPV2, 112)
	a.word(arRBXV2, 0, 1)
	a.word(arRBXV2, 8, 1)
	a.load(arRAXV2, arRBXV2, 8)
	a.store(arRSPV2, 224, arRAXV2)
	for _, field := range []struct{ off, slot int32 }{
		{16, 216},
		{24, 192},
		{48, 200},
		{56, 208},
		{64, 56},
		{72, 88},
	} {
		a.same(arRBXV2, field.off, arRSPV2, field.slot)
	}
	a.same(arRBXV2, 32, arRSPV2, actorDeadlineOwnerBindChildCopiesV3+128+16)
	a.same(arRBXV2, 40, arRSPV2, actorDeadlineOwnerBindChildCopiesV3+5*128+16)
	a.zero(arRBXV2, 112, 2)
	a.lea(arR8V2, arRSPV2, actorDeadlineOwnerBindIssuerCopyV3)
	for off := int32(0); off < 128; off += 8 {
		a.same(arRBXV2, off, arR8V2, off)
	}
	a.word(arRBXV2, 0, 1)
	a.word(arRBXV2, 8, 1)
}
func (a *actorDeadlineOwnerBindAssemblerV3) ownerIdentity() {
	a.load(arRBPV2, arRSPV2, 232)
	a.word(arRBPV2, 0, (uint64(1)<<16)|2)
	a.word(arRBPV2, 8, 4097)
	a.same(arRBPV2, 16, arRSPV2, 224)
	a.word32(arRBPV2, 120, 3)
}
func (a *actorDeadlineOwnerBindAssemblerV3) ownerDigest() {
	a.e.Emit(0x48, 0x8d, 0x35, 0, 0, 0, 0)
	a.object.Relocs = append(
		a.object.Relocs,
		tobj.Reloc{
			Kind: tobj.RelocRDataDisp32,
			At:   uint32(len(a.e.Buf) - 4),
			Name: actorDeadlineOwnerBindPrefixSymbolV3,
		},
	)
	a.lea(arRDIV2, arRSPV2, actorDeadlineOwnerBindMessageV3)
	a.e.MovEcxImm32(uint32(len(actorDeadlineOwnerBindPrefixV3)))
	a.e.Emit(0xf3, 0xa4)
	start := int32(actorDeadlineOwnerBindMessageV3 + len(actorDeadlineOwnerBindPrefixV3))
	a.load(arRAXV2, arRSPV2, 216)
	a.store(arRSPV2, start, arRAXV2)
	for index, off := range []int32{8, 16} {
		a.load(arRAXV2, arRBPV2, off)
		a.store(arRSPV2, start+int32((index+1)*8), arRAXV2)
	}
	a.load(arRAXV2, arRBPV2, 0)
	a.e.Emit(0x48, 0xc1, 0xe8, 16)
	a.store(arRSPV2, start+24, arRAXV2)
	a.mem(0x8b, arRAXV2, arRBPV2, 120, false)
	a.store(arRSPV2, start+32, arRAXV2)
	a.load(arR8V2, arRSPV2, 56)
	a.lea(arRSIV2, arR8V2, 144)
	a.lea(arRDIV2, arRSPV2, start+40)
	a.e.MovEcxImm32(24)
	a.e.Emit(0xf3, 0x48, 0xa5)
	a.lea(arRDIV2, arRSPV2, actorDeadlineOwnerBindMessageV3)
	a.e.MovEsiImm32(uint32(len(actorDeadlineOwnerBindPrefixV3) + 40 + 192))
	a.lea(arRDXV2, arRSPV2, actorDeadlineOwnerBindDigestV3)
	a.sites.ScopeOwnerDigestCallDisplacement = uint32(a.e.CallRel32())
	a.wordRegZero(arRAXV2)
	a.ownerDigestMatch()
	a.sites.ScopeOwnerDigestVerifiedOffset = uint32(len(a.e.Buf))
}
func (a *actorDeadlineOwnerBindAssemblerV3) ownerDigestMatch() {
	a.load(arRBPV2, arRSPV2, 232)
	a.load(arRBXV2, arRSPV2, 112)
	for off := int32(0); off < 32; off += 8 {
		a.same(arRBPV2, 192+off, arRSPV2, actorDeadlineOwnerBindDigestV3+off)
		a.same(arRBXV2, 80+off, arRBPV2, 192+off)
	}
	a.ownerIdentity()
}
func (a *actorDeadlineOwnerBindAssemblerV3) scopeCensus() {
	if a.sites.ScopeCensusOffset == 0 {
		a.sites.ScopeCensusOffset = uint32(len(a.e.Buf))
	}
	// The immutable bind digest matched before mutable root/list/cursor/wait
	// and completion-index access. This is the genuine process-lifetime bind.
	a.load(arRBPV2, arRSPV2, 232)
	a.zero(arRBPV2, 24, 12)
	a.word32(arRBPV2, 124, 0)
	a.zero(arRBPV2, 128, 5)
	a.word(arRBPV2, 168, 16)
	a.zero(arRBPV2, 176, 2)
	a.zero(arRBPV2, 224, 4)
	a.load(arR8V2, arRSPV2, 240)
	a.same(arR8V2, 0, arRSPV2, 224)
	a.zero(arR8V2, 8, 71)
	a.ownerIdentity()
	a.word(arRBPV2, 168, 16)
}
func (a *actorDeadlineOwnerBindAssemblerV3) freeScopes() {
	a.load(arR8V2, arRSPV2, 56)
	a.lea(arRSIV2, arR8V2, actorDeadlineCoordinatorScopeRowsOffsetV3)
	a.e.MovEcxImm32(32)
	loop := len(a.e.Buf)
	a.word(arRSIV2, 0, 1<<8)
	a.word(arRSIV2, 8, 1)
	a.zero(arRSIV2, 16, 38)
	a.word(arRSIV2, 0, 1<<8)
	a.word(arRSIV2, 8, 1)
	a.lea(arRSIV2, arRSIV2, 320)
	a.e.Emit(0xff, 0xc9)
	again := a.e.JnzRel32()
	_ = x64.PatchRel32(a.e.Buf, again, loop)
}
func (a *actorDeadlineOwnerBindAssemblerV3) node(control uint64, owned bool) {
	a.load(arR14V2, arRSPV2, 248)
	a.word(arR14V2, 0, control)
	a.word(arR14V2, 8, 4)
	a.zero(arR14V2, 16, 4)
	a.word(arR14V2, 48, 4)
	a.zero(arR14V2, 56, 4)
	a.word(arR14V2, 88, 1<<16)
	a.zero(arR14V2, 96, 3)
	if owned {
		a.same(arR14V2, 120, arRSPV2, 224)
	} else {
		a.word(arR14V2, 120, 0)
	}
	a.word(arR14V2, 0, control)
	if owned {
		a.same(arR14V2, 120, arRSPV2, 224)
	} else {
		a.word(arR14V2, 120, 0)
	}
}
