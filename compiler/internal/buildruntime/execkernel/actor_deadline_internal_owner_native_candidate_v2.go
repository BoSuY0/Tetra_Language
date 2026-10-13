package execkernel

import (
	"bytes"
	"encoding/binary"
	"fmt"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/buildruntime/trustedunits"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

const (
	ActorDeadlineInternalOwnerSourceSymbolV2 = "__tetra_kernel_deadline_internal_owner_source_" +
		"candidate_v2"
	ActorDeadlineInternalOwnerCreateSymbolV2 = "__tetra_kernel_deadline_internal_owner_create_" +
		"candidate_v2"
	ActorDeadlineInternalOwnerControlAdmitSymbolV2 = "__tetra_kernel_deadline_internal_owner_" +
		"control_admit_candidate_v2"
	ActorDeadlineInternalOwnerTimerAdmitSymbolV2 = "__tetra_kernel_deadline_internal_owner_timer_" +
		"admit_candidate_v2"
	ActorDeadlineInternalOwnerVerifySymbolV2 = "__tetra_kernel_deadline_internal_owner_verify_" +
		"candidate_v2"
	ActorDeadlineInternalOwnerQuiesceSymbolV2 = "__tetra_kernel_deadline_internal_owner_quiesce_" +
		"candidate_v2"
	ActorDeadlineInternalOwnerRetireSymbolV2 = "__tetra_kernel_deadline_internal_owner_retire_" +
		"candidate_v2"
	ActorDeadlineInternalOwnerSourceGetSymbolV2 = "__tetra_kernel_deadline_internal_owner_source_" +
		"get_candidate_v2"
	actorDeadlineOwnerWitnessGetterV2     = "__rtm_actor_lifecycle_deadline_owner_witness_get_v3"
	actorDeadlineOwnerLiveGetterV2        = "__rtm_actor_lifecycle_deadline_live_witness_get_v3"
	actorDeadlineOwnerIdentityTemplatesV2 = "__tetra_kernel_deadline_internal_owner_identity_" +
		"templates_candidate_v2"
	actorDeadlineOwnerCreateFrameDeltaV2  = 104
	actorDeadlineOwnerWitnessFrameDeltaV2 = 184
)

// These offsets are emitted by this closed constructor. The replayed image
// builder must bind the actual E8 edges and issued role, not accept a caller
// patch list. Zero fields refuse before frame/Data access. Data remains RW.
type ActorDeadlineInternalOwnerCallSiteV2 struct {
	TargetSymbol            string
	ExpectedTargetImmediate uint32
	CallDisplacement        uint32
	ReturnSymbol            string
}
type ActorDeadlineInternalOwnerEntrySiteV2 struct {
	EntrySymbol                                string
	EntryOffset                                uint32
	IncomingReturnSymbol                       string
	ExpectedContinuationImmediate              uint32
	ExpectedReactorStartContinuationImmediate  uint32
	ExpectedEntryChildrenContinuationImmediate uint32
	FrameDelta                                 uint32
	GetterFrameDelta                           uint32
	RefusalReturnOffset                        uint32
	NormalEpilogueOffset                       uint32
	FinalPostGetterChecksOffset                uint32
	FinalSnapshotEndOffset                     uint32
	FinalTableCensusOffsets                    [2]uint32
	Calls                                      []ActorDeadlineInternalOwnerCallSiteV2
}
type ActorDeadlineInternalOwnerNativeCandidateV2 struct {
	wire           []byte
	sites          []ActorDeadlineInternalOwnerEntrySiteV2
	identityDigest [32]byte
}

func (c *ActorDeadlineInternalOwnerNativeCandidateV2) ObjectV2() (*tobj.Object, error) {
	if c == nil {
		return nil, fmt.Errorf("private Deadline owner: candidate absent")
	}
	return tobj.ParseObject(append([]byte(nil), c.wire...))
}
func (
	c *ActorDeadlineInternalOwnerNativeCandidateV2,
) EntrySitesV2() []ActorDeadlineInternalOwnerEntrySiteV2 {
	if c == nil {
		return nil
	}
	out := append([]ActorDeadlineInternalOwnerEntrySiteV2(nil), c.sites...)
	for i := range out {
		out[i].Calls = append([]ActorDeadlineInternalOwnerCallSiteV2(nil), out[i].Calls...)
	}
	return out
}

func BuildActorDeadlineInternalOwnerNativeCandidateV2(
	identity *runtimeabi.ActorTaskMemoryIdentityCatalogV2,
) (*ActorDeadlineInternalOwnerNativeCandidateV2, error) {
	if err := identity.VerifyV2(); err != nil {
		return nil, err
	}
	integrated, ok := identity.LeafV2(runtimeabi.ActorTaskMemoryIntegratedV2)
	if !ok {
		return nil, fmt.Errorf("private Deadline owner: integrated identity absent")
	}
	profile, err := tobj.NewObjectRequirementProfileV1(
		"linux-x64",
		tobj.ObjectRequirementKernelMemrtV1,
	)
	if err != nil {
		return nil, err
	}
	control := runtimeabi.KernelDeadlinePrivateFDIdentityTemplateV2(false)
	timer := runtimeabi.KernelDeadlinePrivateFDIdentityTemplateV2(true)
	object := &tobj.Object{
		Target:             "linux-x64",
		Module:             "__tetra_kernel_deadline_internal_owner_candidate_v2",
		CompilerVersion:    "tetra-kernel-deadline-internal-owner-candidate-v2",
		RequirementProfile: &profile,
		Data:               make([]byte, 192),
		RData:              append(append([]byte(nil), control[:]...), timer[:]...),
		RDataAlign:         64,
		Symbols: []tobj.Symbol{
			{Name: ActorDeadlineInternalOwnerSourceSymbolV2, Section: tobj.SymbolSectionDataV1},
			{Name: actorDeadlineOwnerIdentityTemplatesV2, Section: tobj.SymbolSectionRDataV1},
		},
	}
	a := &actorDeadlineOwnerAssemblerV2{
		actorRetainedAssemblerV2: actorRetainedAssemblerV2{e: &x64.Emitter{}, object: object},
		integrated:               integrated.SuccessorDigest,
	}
	entries := []struct{ symbol, ret string }{
		{
			ActorDeadlineInternalOwnerCreateSymbolV2,
			"__tetra_actor_reactor_deadline_owner_create_return_candidate_v3",
		},
		{
			ActorDeadlineInternalOwnerControlAdmitSymbolV2,
			"__tetra_actor_reactor_deadline_owner_control_admit_return_candidate_v3",
		},
		{
			ActorDeadlineInternalOwnerTimerAdmitSymbolV2,
			"__tetra_actor_reactor_deadline_owner_timer_admit_return_candidate_v3",
		},
		{
			ActorDeadlineInternalOwnerVerifySymbolV2,
			"__tetra_actor_reactor_deadline_owner_verify_return_candidate_v3",
		},
		{
			ActorDeadlineInternalOwnerQuiesceSymbolV2,
			"__tetra_actor_reactor_deadline_owner_quiesce_return_candidate_v3",
		},
		{
			ActorDeadlineInternalOwnerRetireSymbolV2,
			"__tetra_actor_reactor_deadline_owner_retire_return_candidate_v3",
		},
		{
			ActorDeadlineInternalOwnerSourceGetSymbolV2,
			"__memrt_kernel_deadline_internal_owner_get_return_candidate_v2",
		},
	}
	for i, entry := range entries {
		a.entry(i, entry.symbol, entry.ret)
	}
	sha, err := trustedunits.BuildOwnedSHA256CodeV1()
	if err != nil {
		return nil, err
	}
	shaAt := len(a.e.Buf)
	a.e.Emit(sha...)
	for _, at := range a.shaCalls {
		if err := x64.PatchRel32(a.e.Buf, at, shaAt); err != nil {
			return nil, err
		}
	}
	object.Code = a.e.Buf
	wire, err := tobj.MarshalObject(object)
	if err != nil {
		return nil, err
	}
	return &ActorDeadlineInternalOwnerNativeCandidateV2{
		wire:           wire,
		sites:          a.sites,
		identityDigest: identity.DigestV2(),
	}, nil
}

func ValidateActorDeadlineInternalOwnerNativeCandidateV2(
	c *ActorDeadlineInternalOwnerNativeCandidateV2,
	identity *runtimeabi.ActorTaskMemoryIdentityCatalogV2,
) error {
	if c == nil {
		return fmt.Errorf("private Deadline owner: candidate absent")
	}
	want, err := BuildActorDeadlineInternalOwnerNativeCandidateV2(identity)
	if err != nil {
		return err
	}
	if !bytes.Equal(c.wire, want.wire) || c.identityDigest != want.identityDigest ||
		len(c.sites) != len(want.sites) {
		return fmt.Errorf("private Deadline owner: construction differs")
	}
	for i, site := range c.sites {
		other := want.sites[i]
		left, right := site.Calls, other.Calls
		site.Calls = nil
		other.Calls = nil
		if site.EntrySymbol != other.EntrySymbol ||
			site.EntryOffset != other.EntryOffset ||
			site.IncomingReturnSymbol != other.IncomingReturnSymbol ||
			site.ExpectedContinuationImmediate != other.ExpectedContinuationImmediate ||
			site.ExpectedReactorStartContinuationImmediate !=
				other.ExpectedReactorStartContinuationImmediate ||
			site.ExpectedEntryChildrenContinuationImmediate !=
				other.ExpectedEntryChildrenContinuationImmediate ||
			site.FrameDelta != other.FrameDelta ||
			site.GetterFrameDelta != other.GetterFrameDelta ||
			site.RefusalReturnOffset != other.RefusalReturnOffset ||
			site.NormalEpilogueOffset != other.NormalEpilogueOffset ||
			site.FinalPostGetterChecksOffset != other.FinalPostGetterChecksOffset ||
			site.FinalSnapshotEndOffset != other.FinalSnapshotEndOffset ||
			site.FinalTableCensusOffsets != other.FinalTableCensusOffsets ||
			len(left) != len(right) {
			return fmt.Errorf("private Deadline owner: entry origin differs")
		}
		for j := range left {
			if left[j] != right[j] {
				return fmt.Errorf("private Deadline owner: call origin differs")
			}
		}
	}
	return nil
}

type actorDeadlineOwnerAssemblerV2 struct {
	actorRetainedAssemblerV2
	sites      []ActorDeadlineInternalOwnerEntrySiteV2
	shaCalls   []int
	integrated [32]byte
}

func (a *actorDeadlineOwnerAssemblerV2) codeAddress(reg int, name string) {
	rex := byte(0x48)
	if reg >= 8 {
		rex |= 4
	}
	a.e.Emit(rex, 0x8d, byte(0x05|((reg&7)<<3)), 0, 0, 0, 0)
	a.object.Relocs = append(
		a.object.Relocs,
		tobj.Reloc{Kind: tobj.RelocFuncAddrDisp32, At: uint32(len(a.e.Buf) - 4), Name: name},
	)
}
func (a *actorDeadlineOwnerAssemblerV2) rdataAddress(reg int, name string, addend uint32) {
	rex := byte(0x48)
	if reg >= 8 {
		rex |= 4
	}
	a.e.Emit(rex, 0x8d, byte(0x05|((reg&7)<<3)), 0, 0, 0, 0)
	a.object.Relocs = append(
		a.object.Relocs,
		tobj.Reloc{Kind: tobj.RelocRDataDisp32, At: uint32(len(a.e.Buf) - 4), Name: name, Addend: addend},
	)
}
func (a *actorDeadlineOwnerAssemblerV2) exactSavedCall(offset int32, callee string) uint32 {
	at := a.imm(arR11V2, 0)
	a.nonzero(arR11V2)
	a.load(arRAXV2, arRSPV2, offset)
	a.equal(arRAXV2, arR11V2)
	a.e.Emit(0x80, 0x78, 0xfb, 0xe8)
	a.invalid = append(a.invalid, a.e.JnzRel32())
	a.e.Emit(0x48, 0x63, 0x50, 0xfc)
	a.rr(0x01, arRDXV2, arRAXV2)
	a.codeAddress(arR10V2, callee)
	a.equal(arRDXV2, arR10V2)
	return at
}

func (a *actorDeadlineOwnerAssemblerV2) externalCall(
	site *ActorDeadlineInternalOwnerEntrySiteV2,
	target string,
) {
	call := ActorDeadlineInternalOwnerCallSiteV2{
		TargetSymbol:            target,
		ExpectedTargetImmediate: a.imm(arR11V2, 0),
	}
	a.nonzero(arR11V2)
	a.e.Emit(0x4c, 0x8d, 0x15, 0, 0, 0, 0)
	lea := len(a.e.Buf) - 4
	a.e.Emit(0x49, 0x63, 0x42, 0xfc)
	a.rr(0x01, arRAXV2, arR10V2)
	a.equal(arRAXV2, arR11V2)
	a.e.Emit(0x45, 0x31, 0xdb)
	call.CallDisplacement = uint32(a.e.CallRel32())
	_ = x64.PatchRel32(a.e.Buf, lea, int(call.CallDisplacement)+4)
	site.Calls = append(site.Calls, call)
}

func (a *actorDeadlineOwnerAssemblerV2) live(
	site *ActorDeadlineInternalOwnerEntrySiteV2,
	operation, stage string,
	hasOwner bool,
) {
	a.externalCall(site, actorDeadlineOwnerLiveGetterV2)
	a.nonzero(arRAXV2)
	last := &site.Calls[len(site.Calls)-1]
	last.ReturnSymbol =
		"__tetra_kernel_deadline_internal_owner_live_" + operation + "_" + stage + "_return_candidate_v2"
	a.object.Symbols = append(
		a.object.Symbols,
		tobj.Symbol{
			Name:    last.ReturnSymbol,
			Section: tobj.SymbolSectionCodeV1,
			Offset:  last.CallDisplacement + 4,
		},
	)
	a.named(arR10V2, actorLifecycleWitnessDataV3, 0)
	a.equal(arRAXV2, arR10V2)
	a.word(arR10V2, 0, 2)
	a.named(arR11V2, ActorRetainedMainSourceSymbolV2, 0)
	a.word(arR11V2, 0, 2)
	a.load(arRAXV2, arR11V2, 40)
	a.equal(arRAXV2, arR10V2)
	a.same(arR11V2, 48, arR10V2, 8)
	a.same(arR11V2, 56, arR10V2, 16)
	if hasOwner {
		a.same(arRBXV2, 48, arR10V2, 8)
		a.same(arRBXV2, 56, arR10V2, 16)
	}
	a.mem(0x8b, arRAXV2, arR10V2, 24, false)
	a.mov(arRDXV2, arRAXV2)
	a.e.Emit(0x48, 0xc1, 0xe2, 32)
	a.rr(0x09, arRAXV2, arRDXV2)
	a.load(arRDXV2, arR11V2, 120)
	a.equal(arRAXV2, arRDXV2)
	if hasOwner {
		a.load(arRDXV2, arRBXV2, 80)
		a.equal(arRAXV2, arRDXV2)
	}
	a.word(arR10V2, 0, 2)
}
func (a *actorDeadlineOwnerAssemblerV2) cas(offset int32, from, to uint64, fatal bool) {
	a.imm(arRAXV2, from)
	a.imm(arRCXV2, to)
	a.e.Emit(0xf0, 0x48, 0x0f, 0xb1, 0x8b)
	a.u32(uint32(offset))
	at := a.e.JnzRel32()
	if fatal {
		a.trap = append(a.trap, at)
	} else {
		a.invalid = append(a.invalid, at)
	}
}
func deadlineOwnerControlV2(phase runtimeabi.KernelDeadlineInternalOwnerPhaseV2) uint64 {
	value, _ := runtimeabi.KernelDeadlineInternalOwnerControlV2(phase)
	return value
}
func (a *actorDeadlineOwnerAssemblerV2) entry(index int, symbol, ret string) {
	a.invalid = nil
	a.trap = nil
	site := ActorDeadlineInternalOwnerEntrySiteV2{
		EntrySymbol:          symbol,
		EntryOffset:          uint32(len(a.e.Buf)),
		IncomingReturnSymbol: ret,
	}
	a.object.Symbols = append(
		a.object.Symbols,
		tobj.Symbol{
			Name:         symbol,
			Section:      tobj.SymbolSectionCodeV1,
			Offset:       site.EntryOffset,
			HasSignature: true,
			ParamSlots:   0,
			ReturnSlots:  1,
		},
	)
	site.ExpectedContinuationImmediate = a.imm(arR11V2, 0)
	a.nonzero(arR11V2)
	a.load(arRAXV2, arRSPV2, 0)
	a.equal(arRAXV2, arR11V2)
	a.incomingCallOrigin(site.EntryOffset)
	if index == 0 {
		site.FrameDelta = 104
		site.GetterFrameDelta = 184
		site.ExpectedReactorStartContinuationImmediate = a.exactSavedCall(
			48,
			ActorReactorFDOwnerStartSymbolV3,
		)
		site.ExpectedEntryChildrenContinuationImmediate = a.exactSavedCall(
			96,
			"__rtm_actor_children_initialize_native_v3",
		)
		a.lea(arRAXV2, arRSPV2, 104)
		a.aligned(arRAXV2, 63)
	}
	preflight := append([]int(nil), a.invalid...)
	a.invalid = nil
	scratch := int32(32)
	if index == 3 || index == 4 || index == 5 || index == 6 {
		scratch = 192
	}
	a.e.PushRbp()
	a.e.PushRbx()
	a.e.PushR12()
	a.e.PushR13()
	a.e.PushR14()
	a.e.Emit(0x48, 0x81, 0xec)
	a.u32(uint32(scratch))
	a.e.Emit(0xfc)
	if index == 0 {
		a.mov(arR12V2, arRAXV2)
		a.endChecked(arR12V2, 1152)
		a.externalCall(&site, actorDeadlineOwnerWitnessGetterV2)
		a.nonzero(arRAXV2)
		a.named(arRDXV2, actorLifecycleWitnessDataV3, 0)
		a.equal(arRAXV2, arRDXV2)
		a.mov(arRBPV2, arRAXV2)
		a.named(arRBXV2, ActorDeadlineInternalOwnerSourceSymbolV2, 0)
		a.aligned(arRBXV2, 63)
		a.create(&site)
	} else {
		a.named(arRBXV2, ActorDeadlineInternalOwnerSourceSymbolV2, 0)
		a.aligned(arRBXV2, 63)
		operation := []string{
			"create",
			"control_admit",
			"timer_admit",
			"verify",
			"quiesce",
			"retire",
			"source_get",
		}[index]
		a.live(&site, operation, "begin", true)
		switch index {
		case 1, 2:
			a.basic(runtimeabi.KernelDeadlineInternalOwnerOpenV2)
			a.child()
			a.live(&site, operation, "end", true)
			a.basic(runtimeabi.KernelDeadlineInternalOwnerOpenV2)
			a.child()
			a.cas(120, uint64(index-1), uint64(index), false)
		case 3:
			a.basic(runtimeabi.KernelDeadlineInternalOwnerOpenV2)
			a.verify(&site)
		case 4:
			a.quiesce(&site)
		case 5:
			a.basic(runtimeabi.KernelDeadlineInternalOwnerClosedV2)
			a.completed(&site, false)
			a.live(&site, "retire", "end", true)
			site.FinalPostGetterChecksOffset = uint32(len(a.e.Buf))
			a.basic(runtimeabi.KernelDeadlineInternalOwnerClosedV2)
			a.completed(&site, false)
			site.FinalSnapshotEndOffset = uint32(len(a.e.Buf))
			// This is the sole genuine main thread. Scrub after complete native
			// termination, then publish RETIRED with one conditional full CAS.
			// A failed CAS returns BUSY; no completed getter is issued.
			a.imm(arRAXV2, 0)
			for off := int32(128); off < 160; off += 8 {
				a.store(arRBXV2, off, arRAXV2)
			}
			a.cas(
				0,
				deadlineOwnerControlV2(runtimeabi.KernelDeadlineInternalOwnerClosedV2),
				deadlineOwnerControlV2(runtimeabi.KernelDeadlineInternalOwnerRetiredV2),
				false,
			)
		case 6:
			a.basic(runtimeabi.KernelDeadlineInternalOwnerRetiredV2)
			a.completed(&site, true)
			a.live(&site, "source_get", "end", true)
			site.FinalPostGetterChecksOffset = uint32(len(a.e.Buf))
			a.basic(runtimeabi.KernelDeadlineInternalOwnerRetiredV2)
			a.completed(&site, true)
			site.FinalSnapshotEndOffset = uint32(len(a.e.Buf))
		}
	}
	if index == 6 {
		a.mov(arRAXV2, arRBXV2)
	} else {
		a.e.XorEaxEax()
	}
	good := a.e.JmpRel32()
	failure := len(a.e.Buf)
	site.RefusalReturnOffset = uint32(failure)
	if index == 6 {
		a.e.XorEaxEax()
	} else {
		a.e.MovEaxImm32(uint32(runtimeabi.ExecStatusBusyV1))
	}
	returnAt := len(a.e.Buf)
	site.NormalEpilogueOffset = uint32(returnAt)
	a.e.Emit(0x48, 0x81, 0xc4)
	a.u32(uint32(scratch))
	a.e.PopR14()
	a.e.PopR13()
	a.e.PopR12()
	a.e.PopRbx()
	a.e.PopRbp()
	a.e.Ret()
	preFailure := len(a.e.Buf)
	if index == 6 {
		a.e.XorEaxEax()
	} else {
		a.e.MovEaxImm32(uint32(runtimeabi.ExecStatusBusyV1))
	}
	a.e.Ret()
	// Corrupt partial state retains all resources. Return through the intact
	// stack/SHSTK so the authenticated caller can fail the whole process.
	for _, at := range preflight {
		_ = x64.PatchRel32(a.e.Buf, at, preFailure)
	}
	for _, at := range a.invalid {
		_ = x64.PatchRel32(a.e.Buf, at, failure)
	}
	for _, at := range a.trap {
		_ = x64.PatchRel32(a.e.Buf, at, failure)
	}
	_ = x64.PatchRel32(a.e.Buf, good, returnAt)
	a.sites = append(a.sites, site)
}

func (a *actorDeadlineOwnerAssemblerV2) create(site *ActorDeadlineInternalOwnerEntrySiteV2) {
	a.word(arRBPV2, 0, 2)
	a.load(arRAXV2, arRBPV2, 40)
	a.equal(arRAXV2, arR12V2)
	a.same(arRBPV2, 48, arR12V2, 0)
	a.same(arRBPV2, 56, arR12V2, 8)
	for off := int32(72); off < 128; off += 8 {
		a.word(arRBPV2, off, 0)
	}
	a.named(arR14V2, ActorRetainedMainSourceSymbolV2, 0)
	a.word(arR14V2, 0, 2)
	a.load(arRAXV2, arR14V2, 8)
	a.equal(arRAXV2, arR12V2)
	a.load(arRAXV2, arR14V2, 40)
	a.equal(arRAXV2, arRBPV2)
	a.same(arR14V2, 48, arRBPV2, 8)
	a.same(arR14V2, 56, arRBPV2, 16)
	a.e.MovEaxImm32(39)
	a.e.Syscall()
	a.nonzero(arRAXV2)
	a.store(arRSPV2, 24, arRAXV2)
	a.same(arRSPV2, 24, arR12V2, 48)
	a.e.MovEaxImm32(186)
	a.e.Syscall()
	a.load(arRDXV2, arRSPV2, 24)
	a.equal(arRAXV2, arRDXV2)
	a.mem(0x8b, arRDXV2, arRBPV2, 24, false)
	a.equal(arRAXV2, arRDXV2)
	a.load(arRAXV2, arRSPV2, 24)
	a.mov(arRDXV2, arRAXV2)
	a.e.Emit(0x48, 0xc1, 0xe2, 32)
	a.rr(0x09, arRAXV2, arRDXV2)
	a.load(arRDXV2, arR14V2, 120)
	a.equal(arRAXV2, arRDXV2)
	a.e.MovEdiImm32(0x1003)
	a.lea(arRSIV2, arRSPV2, 16)
	a.e.MovEaxImm32(158)
	a.e.Syscall()
	a.wordRegZero(arRAXV2)
	a.same(arRSPV2, 16, arR12V2, 40)
	a.named(arR8V2, executionKernelRuntimeGlobalSymbolV1, 0)
	a.endChecked(arR8V2, runtimeabi.KernelRuntimeGlobalBytesV1)
	a.load(arRAXV2, arR12V2, 568)
	a.equal(arRAXV2, arR8V2)
	a.load(arRAXV2, arR14V2, 16)
	a.equal(arRAXV2, arR8V2)
	a.word(arR8V2, 0, 0)
	a.word(arR8V2, 144, 15)
	a.lea(arR10V2, arR8V2, runtimeabi.KernelRuntimeGlobalWorkerBindingArenaOffsetV1)
	a.lea(arR11V2, arR8V2, runtimeabi.KernelRuntimeGlobalWorkerLocalArenaOffsetV1)
	a.load(arRAXV2, arR12V2, 128)
	a.equal(arRAXV2, arR10V2)
	a.load(arRAXV2, arR12V2, 136)
	a.equal(arRAXV2, arR11V2)
	a.load(arRAXV2, arR12V2, 144)
	a.equal(arRAXV2, arR8V2)
	a.word32(arR10V2, 0, 1)
	a.word32(arR10V2, 4, 192)
	a.word32(arR10V2, 12, 1)
	a.word32(arR11V2, 76, 1)
	a.word32(arR11V2, 80, 192)
	a.same(arR10V2, 32, arRBPV2, 32)
	a.attachedMain(arR12V2, arR8V2, arR10V2, arR11V2)
	a.load(arR13V2, arR14V2, 64)
	a.nonzero(arR13V2)
	a.aligned(arR13V2, 4095)
	a.endChecked(arR13V2, 4096)
	a.same(arR14V2, 64, arR12V2, 600)
	a.word(arR13V2, 128, (2<<32)|2)
	a.digest(arR13V2, 160, a.integrated)
	a.same(arR14V2, 72, arR13V2, 136)
	a.load(arRAXV2, arR13V2, 144)
	a.store(arRSPV2, 0, arRAXV2)
	a.load(arRAXV2, arR13V2, 152)
	a.store(arRSPV2, 8, arRAXV2)
	a.load(arRAXV2, arR13V2, 136)
	a.nonzero(arRAXV2)
	a.named(arR10V2, actorRuntimeEntrySourceV3, 0)
	a.word(arR10V2, 0, 2)
	a.load(arRAXV2, arR10V2, 32)
	a.equal(arRAXV2, arR13V2)
	a.same(arR10V2, 40, arR13V2, 136)
	a.same(arR10V2, 48, arR13V2, 144)
	a.same(arR10V2, 56, arR13V2, 152)
	a.named(arR9V2, ActorReactorFDOwnerSourceSymbolV3, 128)
	a.word(arR9V2, 0, 2)
	a.word(arR9V2, 8, actorReactorActivationSeedV3+1)
	a.word(arR9V2, 16, actorReactorContextSeedV3+1)
	a.same(arR9V2, 24, arR14V2, 72)
	a.load(arRAXV2, arR9V2, 32)
	a.equal(arRAXV2, arR14V2)
	a.same(arR9V2, 48, arR14V2, 120)
	a.word(arR9V2, 56, 0)
	a.load(arR10V2, arR14V2, 96)
	a.same(arR14V2, 96, arR12V2, 552)
	a.same(arR8V2, 48, arR14V2, 96)
	a.word(arR8V2, 56, 8192)
	a.word(arR8V2, 64, 1)
	a.lea(arR10V2, arR10V2, 4096)
	a.load(arRAXV2, arR9V2, 40)
	a.equal(arRAXV2, arR10V2)
	for off := int32(0); off < 64; off += 8 {
		a.word(arR10V2, off, 0)
	}
	// Recheck the complete issued snapshot after every dependent read. These
	// are live source comparisons, not an immutable seal over named RW Data.
	a.load(arRAXV2, arRBPV2, 8)
	a.mov(arRDXV2, arRAXV2)
	a.e.Emit(0x48, 0x81, 0xe2, 0xff, 0xff, 0, 0)
	a.imm(arRAXV2, 3)
	a.equal(arRDXV2, arRAXV2)
	a.load(arRAXV2, arRBPV2, 8)
	a.e.Emit(0x48, 0xc1, 0xe8, 16)
	a.nonzero(arRAXV2)
	a.load(arRAXV2, arRBPV2, 16)
	a.nonzero(arRAXV2)
	a.word32(arRBPV2, 28, 2)
	a.same(arR14V2, 48, arRBPV2, 8)
	a.same(arR14V2, 56, arRBPV2, 16)
	a.load(arRAXV2, arRBPV2, 40)
	a.equal(arRAXV2, arR12V2)
	a.same(arRBPV2, 48, arR12V2, 0)
	a.same(arRBPV2, 56, arR12V2, 8)
	a.word(arR13V2, 128, (2<<32)|2)
	a.same(arR14V2, 72, arR13V2, 136)
	a.digest(arR13V2, 160, a.integrated)
	a.word(arRBPV2, 0, 2)
	a.live(site, "create", "end", false)
	// Refresh every live pair and issuer word after the fresh protected read.
	a.same(arR13V2, 144, arRSPV2, 0)
	a.same(arR13V2, 152, arRSPV2, 8)
	a.named(arR10V2, actorRuntimeEntrySourceV3, 0)
	a.word(arR10V2, 0, 2)
	a.load(arRAXV2, arR10V2, 32)
	a.equal(arRAXV2, arR13V2)
	a.same(arR10V2, 40, arR13V2, 136)
	a.same(arR10V2, 48, arR13V2, 144)
	a.same(arR10V2, 56, arR13V2, 152)
	a.same(arR10V2, 64, arR12V2, 0)
	a.same(arR10V2, 72, arR12V2, 8)
	a.word(arR10V2, 112, 0)
	a.word(arR10V2, 120, 0)
	a.named(arR8V2, executionKernelRuntimeGlobalSymbolV1, 0)
	a.word(arR8V2, 0, 0)
	a.named(arR9V2, ActorReactorFDOwnerSourceSymbolV3, 128)
	a.word(arR9V2, 0, 2)
	a.word(arR9V2, 8, actorReactorActivationSeedV3+1)
	a.word(arR9V2, 16, actorReactorContextSeedV3+1)
	a.same(arR9V2, 24, arR14V2, 72)
	a.load(arRAXV2, arR9V2, 32)
	a.equal(arRAXV2, arR14V2)
	a.same(arR9V2, 48, arR14V2, 120)
	a.word(arR9V2, 56, 0)
	a.load(arR10V2, arR14V2, 96)
	a.same(arR8V2, 48, arR14V2, 96)
	a.word(arR8V2, 56, 8192)
	a.word(arR8V2, 64, 1)
	a.lea(arR10V2, arR10V2, 4096)
	a.load(arRAXV2, arR9V2, 40)
	a.equal(arRAXV2, arR10V2)
	for off := int32(0); off < 64; off += 8 {
		a.word(arR10V2, off, 0)
	}
	a.word(arR13V2, 128, (2<<32)|2)
	a.same(arR14V2, 72, arR13V2, 136)
	a.digest(arR13V2, 160, a.integrated)
	a.mov(arRDIV2, arRBXV2)
	a.e.MovEcxImm32(24)
	a.e.XorEaxEax()
	a.e.Emit(0xf3, 0x48, 0xaf)
	a.invalid = append(a.invalid, a.e.JnzRel32())
	a.cas(0, 0, deadlineOwnerControlV2(runtimeabi.KernelDeadlineInternalOwnerCreatingV2), false)
	a.cas(24, 0, 1, true)
	a.imm(arRAXV2, uint64(runtimeabi.KernelDeadlineInternalOwnerTokenValueV2))
	a.store(arRBXV2, 8, arRAXV2)
	a.imm(arRAXV2, 1)
	a.store(arRBXV2, 16, arRAXV2)
	a.store(arRBXV2, 32, arR14V2)
	a.store(arRBXV2, 40, arR8V2)
	for _, field := range [][2]int32{{48, 48}, {56, 56}, {64, 64}, {72, 72}, {80, 120}} {
		a.load(arRAXV2, arR14V2, field[1])
		a.store(arRBXV2, field[0], arRAXV2)
	}
	a.store(arRBXV2, 88, arR9V2)
	a.load(arRAXV2, arR9V2, 8)
	a.store(arRBXV2, 96, arRAXV2)
	a.load(arRAXV2, arR9V2, 16)
	a.store(arRBXV2, 104, arRAXV2)
	a.store(arRBXV2, 112, arR10V2)
	digest := runtimeabi.KernelDeadlineInternalOwnerContractDigestV2()
	for word := 0; word < 4; word++ {
		a.imm(arRAXV2, binary.LittleEndian.Uint64(digest[word*8:word*8+8]))
		a.store(arRBXV2, 160+int32(word*8), arRAXV2)
	}
	a.cas(
		0,
		deadlineOwnerControlV2(runtimeabi.KernelDeadlineInternalOwnerCreatingV2),
		deadlineOwnerControlV2(runtimeabi.KernelDeadlineInternalOwnerOpenV2),
		true,
	)
}

func (a *actorDeadlineOwnerAssemblerV2) basic(phase runtimeabi.KernelDeadlineInternalOwnerPhaseV2) {
	a.word(arRBXV2, 0, deadlineOwnerControlV2(phase))
	a.word(arRBXV2, 8, uint64(runtimeabi.KernelDeadlineInternalOwnerTokenValueV2))
	a.word(arRBXV2, 16, 1)
	a.word(arRBXV2, 24, 1)
	a.digest(arRBXV2, 160, runtimeabi.KernelDeadlineInternalOwnerContractDigestV2())
	a.named(arR10V2, ActorRetainedMainSourceSymbolV2, 0)
	a.word(arR10V2, 0, 2)
	a.load(arRAXV2, arRBXV2, 32)
	a.equal(arRAXV2, arR10V2)
	for _, pair := range [][2]int32{{40, 16}, {48, 48}, {56, 56}, {64, 64}, {72, 72}, {80, 120}} {
		a.same(arRBXV2, pair[0], arR10V2, pair[1])
	}
	a.named(arR11V2, executionKernelRuntimeGlobalSymbolV1, 0)
	a.load(arRAXV2, arRBXV2, 40)
	a.equal(arRAXV2, arR11V2)
	a.word32(arR11V2, 0, 0)
	a.named(arR11V2, ActorReactorFDOwnerSourceSymbolV3, 128)
	a.load(arRAXV2, arRBXV2, 88)
	a.equal(arRAXV2, arR11V2)
	a.word(arR11V2, 0, 2)
	a.word(arR11V2, 8, actorReactorActivationSeedV3+1)
	a.word(arR11V2, 16, actorReactorContextSeedV3+1)
	for _, pair := range [][2]int32{{72, 24}, {96, 8}, {104, 16}, {112, 40}, {80, 48}} {
		a.same(arRBXV2, pair[0], arR11V2, pair[1])
	}
	a.word(arR11V2, 56, 0)
	a.load(arRAXV2, arR11V2, 32)
	a.equal(arRAXV2, arR10V2)
	a.load(arRAXV2, arR10V2, 96)
	a.e.AddRaxImm32(4096)
	a.load(arRDXV2, arRBXV2, 112)
	a.equal(arRAXV2, arRDXV2)
}
func (a *actorDeadlineOwnerAssemblerV2) child() {
	a.named(arR14V2, ActorReactorCloneSourceSymbolV3, 0)
	a.load(arRAXV2, arR14V2, 0)
	a.imm(arRDXV2, 2)
	a.cmp(arRAXV2, arRDXV2)
	armed := a.e.JzRel32()
	a.word(arR14V2, 0, 3)
	_ = x64.PatchRel32(a.e.Buf, armed, len(a.e.Buf))
	a.word(arR14V2, 48, 2)
	a.word(arR14V2, 56, 0)
	a.wordRegZero(arR15V2)
	a.e.MovEaxImm32(39)
	a.e.Syscall()
	a.mem(0x8b, arRDXV2, arRBXV2, 80, false)
	a.equal(arRAXV2, arRDXV2)
	a.e.MovEaxImm32(186)
	a.e.Syscall()
	a.mem(0x8b, arRDXV2, arR14V2, 20, false)
	a.equal(arRAXV2, arRDXV2)
	a.mem(0x8b, arRDXV2, arR14V2, 28, false)
	a.equal(arRAXV2, arRDXV2)
	a.mem(0x8b, arRDXV2, arRBXV2, 80, false)
	a.cmp(arRAXV2, arRDXV2)
	a.invalid = append(a.invalid, a.e.JzRel32())
	a.e.MovEdiImm32(0x1003)
	a.lea(arRSIV2, arRSPV2, 16)
	a.e.MovEaxImm32(158)
	a.e.Syscall()
	a.wordRegZero(arRAXV2)
	a.word(arRSPV2, 16, 0)
	a.load(arR10V2, arRBXV2, 112)
	a.same(arR10V2, 0, arRBXV2, 96)
	a.word(arR10V2, 8, 0)
	a.word(arR10V2, 24, 262144)
	a.word(arR10V2, 40, 0)
	a.same(arR10V2, 48, arRBXV2, 104)
	a.word(arR10V2, 56, 3)
	a.same(arR10V2, 32, arR14V2, 40)
	a.word(arR14V2, 160, (uint64(64)<<32)|1)
	a.word(arR14V2, 168, (uint64(64)<<32)|2)
	a.same(arR14V2, 176, arRBXV2, 96)
	a.same(arR14V2, 184, arRBXV2, 112)
	a.same(arR14V2, 192, arRBXV2, 104)
	a.word(arR14V2, 200, 0)
	a.word(arR14V2, 216, 262144)
}

// All external edges retain zero origin gates until the canonical issued
// image binds their exact source. These checks do not issue an RTM role,
// authenticate image placement, or prove that RW aliases are absent.
func (a *actorDeadlineOwnerAssemblerV2) phase(base int, offset int32, values ...uint64) {
	var accepted []int
	for _, value := range values {
		a.load(arRAXV2, base, offset)
		a.imm(arRDXV2, value)
		a.cmp(arRAXV2, arRDXV2)
		accepted = append(accepted, a.e.JzRel32())
	}
	a.invalid = append(a.invalid, a.e.JmpRel32())
	end := len(a.e.Buf)
	for _, at := range accepted {
		_ = x64.PatchRel32(a.e.Buf, at, end)
	}
}
func (a *actorDeadlineOwnerAssemblerV2) zeroWords(base int, offset int32, words uint32) {
	a.lea(arRDIV2, base, offset)
	a.e.XorEaxEax()
	a.e.MovEcxImm32(words)
	a.e.Emit(0xf3, 0x48, 0xaf)
	a.invalid = append(a.invalid, a.e.JnzRel32())
}
func (a *actorDeadlineOwnerAssemblerV2) positiveRawFD(base int, offset int32) {
	a.load(arRAXV2, base, offset)
	a.rr(0x85, arRAXV2, arRAXV2)
	a.invalid = append(a.invalid, a.e.JlRel32())
	a.imm(arRDXV2, 0x7fffffff)
	a.cmp(arRAXV2, arRDXV2)
	a.invalid = append(a.invalid, a.e.JaRel32())
}
func (a *actorDeadlineOwnerAssemblerV2) reactor() {
	a.named(arR14V2, ActorReactorFDOwnerSourceSymbolV3, 0)
	a.aligned(arR14V2, 63)
	a.endChecked(arR14V2, actorReactorFDDataBytesV3)
	for _, pair := range [][2]int32{{8, 72}, {16, 96}, {24, 104}, {32, 112}} {
		a.same(arR14V2, pair[0], arRBXV2, pair[1])
	}
	a.word(arR14V2, 84, uint64(actorReactorInternalReadMaskV3)<<32|0x80800)
	a.word32(arR14V2, 92, 0)
	a.word(arR14V2, 112, 0)
	a.word(arR14V2, 120, 0)
	a.word(arR14V2, 704, 0)
	a.word(arR14V2, 712, 2)
	a.word(arR14V2, 736, 2)
	a.word(arR14V2, 1888, 1)
	a.word(arR14V2, 1896, 2)
	a.word(arRBXV2, 120, 2)
}
func (a *actorDeadlineOwnerAssemblerV2) tables(site *ActorDeadlineInternalOwnerEntrySiteV2) {
	// The two noarg getters prove their own initialized, source-owned span.
	// Neither calls this owner verifier. Thus CLAIMING1 can be checked before
	// the child publishes FD_OWNED2, without a circular publication condition.
	a.externalCall(site, ActorReactorFDCapabilityTableGetSymbolV3)
	a.nonzero(arRAXV2)
	a.mov(arR13V2, arRAXV2)
	a.aligned(arR13V2, 4095)
	a.endChecked(arR13V2, ActorReactorFDPhysicalBytesV3)
	a.externalCall(site, ActorReactorFDRegistrationTableGetSymbolV3)
	a.nonzero(arRAXV2)
	a.mov(arRBPV2, arRAXV2)
	a.lea(arRAXV2, arR13V2, actorReactorRegistrationOffsetV3)
	a.equal(arRAXV2, arRBPV2)
	a.load(arRAXV2, arR14V2, 96)
	a.equal(arRAXV2, arR13V2)
	a.load(arRAXV2, arR14V2, 104)
	a.equal(arRAXV2, arRBPV2)
}

func (a *actorDeadlineOwnerAssemblerV2) freeRows(
	base int,
	offset int32,
	count uint32,
	stride int32,
	rawOffset int32,
	control uint64,
) {
	a.lea(arRDIV2, base, offset)
	a.e.MovEcxImm32(count)
	loop := len(a.e.Buf)
	a.word(arRDIV2, 0, control)
	for off := int32(8); off < stride; off += 8 {
		value := uint64(0)
		if off == rawOffset {
			value = uint64(^uint32(0))
		}
		a.word(arRDIV2, off, value)
	}
	a.lea(arRDIV2, arRDIV2, stride)
	a.e.Emit(0x48, 0xff, 0xc9)
	again := a.e.JnzRel32()
	_ = x64.PatchRel32(a.e.Buf, again, loop)
}
func (a *actorDeadlineOwnerAssemblerV2) tableCensus(closed bool) {
	start, count := int32(128), uint32(65534)
	if closed {
		for _, table := range []struct {
			base int
			raw  int32
		}{{arR13V2, 8}, {arRBPV2, 16}} {
			a.freeRows(table.base, 0, 2, 64, table.raw, 2<<32)
		}
	}
	a.freeRows(arR13V2, start, count, 64, 8, 1<<32)
	a.freeRows(arRBPV2, start, count, 64, 16, 1<<32)
	// Only the two actual private admission slots have advanced to FREE2.
	a.freeRows(arR13V2, actorReactorAdmissionOffsetV3, 2, 128, 48, 2<<32)
	a.freeRows(arR13V2, actorReactorAdmissionOffsetV3+256, 254, 128, 48, 1<<32)
	a.freeRows(arR13V2, actorReactorImportOffsetV3, 16, 128, -1, 1<<32)
	a.zeroWords(arR13V2, ActorReactorFDLogicalBytesV3, ActorReactorFDZeroTailBytesV3/8)
}
func (a *actorDeadlineOwnerAssemblerV2) openSlots() {
	for slot := 0; slot < 2; slot++ {
		off := int32(slot * 64)
		handle := uint64(0x100000001 + slot)
		class, access, flag := uint32(8), uint32(3), uint64(1)
		if slot == 1 {
			class, access, flag = 6, 1, 2
		}
		a.word(arR13V2, off, 0x100000002)
		a.word32(arR13V2, off+12, class)
		a.word(arR13V2, off+16, flag<<32|uint64(access))
		a.same(arR13V2, off+24, arRBXV2, 8)
		a.positiveRawFD(arR14V2, 1872+int32(slot*8))
		a.store(arRSPV2, 168, arRAXV2)
		a.mem(0x8b, arRAXV2, arR14V2, 72+int32(slot*4), false)
		a.load(arRDXV2, arRSPV2, 168)
		a.equal(arRAXV2, arRDXV2)
		a.mem(0x8b, arRAXV2, arR13V2, off+8, false)
		a.load(arRDXV2, arRSPV2, 168)
		a.equal(arRAXV2, arRDXV2)
		a.mem(0x8b, arRAXV2, arRBPV2, off+16, false)
		a.load(arRDXV2, arRSPV2, 168)
		a.equal(arRAXV2, arRDXV2)
		a.word(arRBPV2, off, 0x100000012)
		a.word(arRBPV2, off+8, handle)
		a.word32(arRBPV2, off+20, actorReactorInternalReadMaskV3)
		a.word(arRBPV2, off+24, 0)
		a.word(arRBPV2, off+32, 0)
		a.word(arRBPV2, off+40, uint64(actorReactorInternalReadMaskV3))
		a.word(arRBPV2, off+48, handle)
		a.word(arRBPV2, off+56, 0)
		a.word(arR14V2, 40+int32(slot*16), handle)
		a.word(arR14V2, 48+int32(slot*16), handle)
		a.word(arR14V2, 1792+int32(slot*16), 1)
		a.load(arRAXV2, arR14V2, 1800+int32(slot*16))
		a.rr(0x85, arRAXV2, arRAXV2)
		a.invalid = append(a.invalid, a.e.JlRel32())
		a.e.Emit(0x48, 0x25, 0, 8, 0, 0)
		a.imm(arRDXV2, 0x800)
		a.equal(arRAXV2, arRDXV2)
		a.word(arR14V2, 1912+int32(slot*8), 0)
	}
	a.word(arR14V2, 1824, ^uint64(10))
	a.word(arR14V2, 1832, 0)
	a.zeroWords(arR14V2, 856, 4)
	a.positiveRawFD(arR14V2, 1904)
	a.mem(0x8b, arRDXV2, arR14V2, 80, false)
	a.equal(arRAXV2, arRDXV2)
	// These are three distinct actual kernel resources, despite possible later
	// reuse of a raw number. Raw numbers never enter the identity preimage.
	for _, pair := range [][2]int32{{1872, 1880}, {1872, 1904}, {1880, 1904}} {
		a.load(arRAXV2, arR14V2, pair[0])
		a.load(arRDXV2, arR14V2, pair[1])
		a.cmp(arRAXV2, arRDXV2)
		a.invalid = append(a.invalid, a.e.JzRel32())
	}
}
func (a *actorDeadlineOwnerAssemblerV2) identity(slot int) {
	// Stage frozen bytes locally, then replace every issued value with a full
	// load from the actual owner or per-syscall observation before owned SHA.
	a.rdataAddress(arRSIV2, actorDeadlineOwnerIdentityTemplatesV2, uint32(slot*112))
	a.lea(arRDIV2, arRSPV2, 0)
	a.e.MovEcxImm32(14)
	a.e.Emit(0xf3, 0x48, 0xa5)
	a.load(arRAXV2, arR13V2, int32(slot*64))
	a.e.Emit(0x48, 0xc1, 0xe8, 32)
	a.imm(arRDXV2, 1)
	a.equal(arRAXV2, arRDXV2)
	a.mem(0x89, arRAXV2, arRSPV2, 8, false)
	a.load(arRAXV2, arRBXV2, 8)
	a.store(arRSPV2, 16, arRAXV2)
	a.load(arRAXV2, arR14V2, 1888+int32(slot*8))
	a.imm(arRDXV2, uint64(slot+1))
	a.equal(arRAXV2, arRDXV2)
	a.store(arRSPV2, 32, arRAXV2)
	a.load(arRAXV2, arRBXV2, 24)
	a.store(arRSPV2, 40, arRAXV2)
	a.lea(arRSIV2, arRBXV2, 160)
	a.lea(arRDIV2, arRSPV2, 48)
	a.e.MovEcxImm32(4)
	a.e.Emit(0xf3, 0x48, 0xa5)
	a.lea(arRDIV2, arRSPV2, 0)
	a.e.MovEsiImm32(112)
	a.lea(arRDXV2, arRSPV2, 128)
	a.shaCalls = append(a.shaCalls, a.e.CallRel32())
	a.wordRegZero(arRAXV2)
	a.lea(arRSIV2, arRSPV2, 128)
	a.lea(arRDIV2, arR13V2, int32(slot*64+32))
	a.e.MovEcxImm32(4)
	a.e.Emit(0xf3, 0x48, 0xa7)
	a.invalid = append(a.invalid, a.e.JnzRel32())
}
func (a *actorDeadlineOwnerAssemblerV2) verify(site *ActorDeadlineInternalOwnerEntrySiteV2) {
	a.reactor()
	a.phase(arR14V2, 0, 1, 2, 4)
	a.nativeCaller()
	a.tables(site)
	a.openSlots()
	a.tableCensus(false)
	a.identity(0)
	a.identity(1)
	for i := 0; i < 4; i++ {
		a.phase(arRBXV2, 128+int32(i*8), 0, uint64(0x100000001+i/2))
	}
	a.live(site, "verify", "end", true)
	site.FinalPostGetterChecksOffset = uint32(len(a.e.Buf))
	a.basic(runtimeabi.KernelDeadlineInternalOwnerOpenV2)
	a.nativeCaller()
	a.reactor()
	a.phase(arR14V2, 0, 1, 2, 4)
	a.openSlots()
	site.FinalTableCensusOffsets[0] = uint32(len(a.e.Buf))
	a.tableCensus(false)
	a.identity(0)
	a.identity(1)
	a.basic(runtimeabi.KernelDeadlineInternalOwnerOpenV2)
	a.nativeCaller()
	a.reactor()
	a.phase(arR14V2, 0, 1, 2, 4)
	a.openSlots()
	a.load(arRAXV2, arR14V2, 96)
	a.equal(arRAXV2, arR13V2)
	a.load(arRAXV2, arR14V2, 104)
	a.equal(arRAXV2, arRBPV2)
	for i := 0; i < 4; i++ {
		a.phase(arRBXV2, 128+int32(i*8), 0, uint64(0x100000001+i/2))
	}
	site.FinalSnapshotEndOffset = uint32(len(a.e.Buf))
	for i := 0; i < 4; i++ {
		a.imm(arRAXV2, uint64(0x100000001+i/2))
		a.store(arRBXV2, 128+int32(i*8), arRAXV2)
	}
	a.word(arRBXV2, 0, deadlineOwnerControlV2(runtimeabi.KernelDeadlineInternalOwnerOpenV2))
}
func (a *actorDeadlineOwnerAssemblerV2) drainRecord(complete bool) {
	phase := uint64(0)
	if complete {
		phase = 2
	}
	a.word(arR14V2, 896, phase)
	for _, pair := range [][2]int32{{904, 72}, {912, 96}, {920, 104}} {
		a.same(arR14V2, pair[0], arRBXV2, pair[1])
	}
	// Before phase2, syscall-result zeros are merely unwritten storage.
	// Only the complete native producer gives them their result meaning.
	for off := int32(928); off <= 968; off += 8 {
		a.word(arR14V2, off, 0)
	}
	for _, field := range []struct {
		off   int32
		value uint64
	}{
		{976, 0x100000001},
		{984, 0x100000002},
		{992, 0x100000001},
		{1000, 0x100000002},
		{1008, uint64(1)<<32 | uint64(actorReactorInternalReadMaskV3)},
		{1016, 2},
	} {
		a.word(arR14V2, field.off, field.value)
	}
}
func (a *actorDeadlineOwnerAssemblerV2) closedSource() {
	a.word(arR14V2, 0, 6)
	for off := int32(40); off <= 64; off += 8 {
		a.word(arR14V2, off, 0)
	}
	a.word(arR14V2, 72, ^uint64(0))
	a.word(arR14V2, 80, uint64(0x80800)<<32|uint64(^uint32(0)))
	a.drainRecord(true)
}
func (a *actorDeadlineOwnerAssemblerV2) quiesce(site *ActorDeadlineInternalOwnerEntrySiteV2) {
	a.named(arR14V2, ActorReactorFDOwnerSourceSymbolV3, 0)
	a.load(arRAXV2, arR14V2, 0)
	a.imm(arRDXV2, 5)
	a.cmp(arRAXV2, arRDXV2)
	pre := a.e.JzRel32()
	a.word(arR14V2, 0, 6)
	// The second invocation has the same exact shared E8, but it consumes only
	// source6 plus the actual published drain2 and every closed capacity row.
	a.basic(runtimeabi.KernelDeadlineInternalOwnerQuiescingV2)
	a.child()
	a.reactor()
	a.closedSource()
	a.tables(site)
	a.tableCensus(true)
	for i := 0; i < 4; i++ {
		a.word(arRBXV2, 128+int32(i*8), uint64(0x100000001+i/2))
	}
	a.basic(runtimeabi.KernelDeadlineInternalOwnerQuiescingV2)
	a.child()
	a.reactor()
	a.closedSource()
	a.tableCensus(true)
	a.imm(arRAXV2, deadlineOwnerControlV2(runtimeabi.KernelDeadlineInternalOwnerQuiescingV2))
	a.store(arRSPV2, 176, arRAXV2)
	a.imm(arRAXV2, deadlineOwnerControlV2(runtimeabi.KernelDeadlineInternalOwnerClosedV2))
	a.store(arRSPV2, 184, arRAXV2)
	done := a.e.JmpRel32()
	preEntry := len(a.e.Buf)
	_ = x64.PatchRel32(a.e.Buf, pre, preEntry)
	a.basic(runtimeabi.KernelDeadlineInternalOwnerOpenV2)
	a.child()
	a.reactor()
	a.word(arR14V2, 0, 5)
	a.drainRecord(false)
	a.tables(site)
	a.openSlots()
	a.tableCensus(false)
	a.identity(0)
	a.identity(1)
	for i := 0; i < 4; i++ {
		a.word(arRBXV2, 128+int32(i*8), uint64(0x100000001+i/2))
	}
	a.basic(runtimeabi.KernelDeadlineInternalOwnerOpenV2)
	a.child()
	a.reactor()
	a.word(arR14V2, 0, 5)
	a.drainRecord(false)
	a.openSlots()
	a.identity(0)
	a.identity(1)
	a.imm(arRAXV2, deadlineOwnerControlV2(runtimeabi.KernelDeadlineInternalOwnerOpenV2))
	a.store(arRSPV2, 176, arRAXV2)
	a.imm(arRAXV2, deadlineOwnerControlV2(runtimeabi.KernelDeadlineInternalOwnerQuiescingV2))
	a.store(arRSPV2, 184, arRAXV2)
	_ = x64.PatchRel32(a.e.Buf, done, len(a.e.Buf))
	// Both genuine child calls share one actual live getter E8 and one final
	// conditional transition. Their full expected phases were source-derived.
	a.live(site, "quiesce", "end", true)
	site.FinalPostGetterChecksOffset = uint32(len(a.e.Buf))
	// The live accessor does not attest these RW table/operation snapshots.
	// Repeat the complete source-selected branch after its protected recheck.
	// Actual writer exclusion remains an independent whole-image obligation.
	a.load(arRAXV2, arRSPV2, 176)
	a.imm(arRDXV2, deadlineOwnerControlV2(runtimeabi.KernelDeadlineInternalOwnerOpenV2))
	a.cmp(arRAXV2, arRDXV2)
	repeatOpen := a.e.JzRel32()
	a.word(arRSPV2, 176, deadlineOwnerControlV2(runtimeabi.KernelDeadlineInternalOwnerQuiescingV2))
	a.word(arRSPV2, 184, deadlineOwnerControlV2(runtimeabi.KernelDeadlineInternalOwnerClosedV2))
	a.basic(runtimeabi.KernelDeadlineInternalOwnerQuiescingV2)
	a.child()
	a.reactor()
	a.closedSource()
	site.FinalTableCensusOffsets[0] = uint32(len(a.e.Buf))
	a.tableCensus(true)
	for i := 0; i < 4; i++ {
		a.word(arRBXV2, 128+int32(i*8), uint64(0x100000001+i/2))
	}
	a.basic(runtimeabi.KernelDeadlineInternalOwnerQuiescingV2)
	a.child()
	a.reactor()
	a.closedSource()
	repeatDone := a.e.JmpRel32()
	_ = x64.PatchRel32(a.e.Buf, repeatOpen, len(a.e.Buf))
	a.word(arRSPV2, 184, deadlineOwnerControlV2(runtimeabi.KernelDeadlineInternalOwnerQuiescingV2))
	a.basic(runtimeabi.KernelDeadlineInternalOwnerOpenV2)
	a.child()
	a.reactor()
	a.word(arR14V2, 0, 5)
	a.drainRecord(false)
	a.openSlots()
	site.FinalTableCensusOffsets[1] = uint32(len(a.e.Buf))
	a.tableCensus(false)
	a.identity(0)
	a.identity(1)
	for i := 0; i < 4; i++ {
		a.word(arRBXV2, 128+int32(i*8), uint64(0x100000001+i/2))
	}
	a.basic(runtimeabi.KernelDeadlineInternalOwnerOpenV2)
	a.child()
	a.reactor()
	a.word(arR14V2, 0, 5)
	a.drainRecord(false)
	a.openSlots()
	_ = x64.PatchRel32(a.e.Buf, repeatDone, len(a.e.Buf))
	a.load(arRAXV2, arR14V2, 96)
	a.equal(arRAXV2, arR13V2)
	a.load(arRAXV2, arR14V2, 104)
	a.equal(arRAXV2, arRBPV2)
	a.load(arRAXV2, arRBXV2, 0)
	a.load(arRDXV2, arRSPV2, 176)
	a.equal(arRAXV2, arRDXV2)
	site.FinalSnapshotEndOffset = uint32(len(a.e.Buf))
	a.load(arRAXV2, arRSPV2, 176)
	a.load(arRCXV2, arRSPV2, 184)
	a.e.Emit(0xf0, 0x48, 0x0f, 0xb1, 0x0b)
	a.invalid = append(a.invalid, a.e.JnzRel32())
}
func (a *actorDeadlineOwnerAssemblerV2) actualMain() {
	a.e.MovEaxImm32(39)
	a.e.Syscall()
	a.mem(0x8b, arRDXV2, arRBXV2, 80, false)
	a.equal(arRAXV2, arRDXV2)
	a.e.MovEaxImm32(186)
	a.e.Syscall()
	a.mem(0x8b, arRDXV2, arRBXV2, 84, false)
	a.equal(arRAXV2, arRDXV2)
	a.mem(0x8b, arRDXV2, arRBXV2, 80, false)
	a.equal(arRAXV2, arRDXV2)
	// Post-create authority never comes from a retained RW frame pointer.
	// The live class3 getter already re-read protected state. Derive the actual
	// installed public TLS and canonical main rows directly from owned Global.
	a.named(arR12V2, ActorRetainedMainSourceSymbolV2, 0)
	a.word(arR12V2, 0, 2)
	a.named(arR10V2, executionKernelRuntimeGlobalSymbolV1, 0)
	a.endChecked(arR10V2, runtimeabi.KernelRuntimeGlobalBytesV1)
	a.load(arRAXV2, arRBXV2, 40)
	a.equal(arRAXV2, arR10V2)
	a.load(arRAXV2, arR12V2, 16)
	a.equal(arRAXV2, arR10V2)
	a.word(arR10V2, 0, 0)
	a.lea(arR8V2, arR10V2, runtimeabi.KernelRuntimeGlobalWorkerBindingArenaOffsetV1)
	a.lea(arR9V2, arR10V2, runtimeabi.KernelRuntimeGlobalWorkerLocalArenaOffsetV1)
	a.load(arRAXV2, arR12V2, 24)
	a.equal(arRAXV2, arR8V2)
	a.load(arRAXV2, arR12V2, 32)
	a.equal(arRAXV2, arR9V2)
	a.equal(arR15V2, arR9V2)
	a.word32(arR8V2, 0, 1)
	a.word32(arR8V2, 4, 192)
	a.word32(arR8V2, 12, 1)
	a.word32(arR9V2, 76, 1)
	a.word32(arR9V2, 80, 192)
	a.named(arR11V2, actorLifecycleWitnessDataV3, 0)
	a.word(arR11V2, 0, 2)
	a.same(arRBXV2, 48, arR11V2, 8)
	a.same(arRBXV2, 56, arR11V2, 16)
	a.same(arR8V2, 32, arR11V2, 32)
	a.same(arR11V2, 48, arR12V2, 80)
	a.same(arR11V2, 56, arR12V2, 88)
	a.e.MovEdiImm32(0x1003)
	a.lea(arRSIV2, arRSPV2, 16)
	a.e.MovEaxImm32(158)
	a.e.Syscall()
	a.wordRegZero(arRAXV2)
	a.load(arRAXV2, arRSPV2, 16)
	a.nonzero(arRAXV2)
	a.aligned(arRAXV2, 511)
	a.same(arR8V2, 40, arRSPV2, 16)
	a.word32(arR8V2, 8, 4)
	a.word(arR8V2, 16, 0)
	a.word(arR8V2, 24, 1)
	a.word(arR8V2, 72, 1)
	a.word(arR8V2, 184, 0)
	a.word32(arR9V2, 84, 0)
	a.load(arRAXV2, arR8V2, 56)
	a.equal(arRAXV2, arR9V2)
	a.same(arR8V2, 64, arR12V2, 80)
	a.same(arR9V2, 88, arR12V2, 80)
	a.load(arRAXV2, arR9V2, 0)
	a.equal(arRAXV2, arR9V2)
	a.load(arRAXV2, arR9V2, 8)
	a.equal(arRAXV2, arR10V2)
	a.load(arRAXV2, arR9V2, 16)
	a.equal(arRAXV2, arR8V2)
	a.word(arR9V2, 24, 1)
	for _, field := range []struct {
		fs   uint32
		base int
		off  int32
	}{
		{0, arRSPV2, 16},
		{16, arR9V2, 24},
		{24, arR12V2, 80},
		{32, arR9V2, 0},
		{8, arR8V2, 48},
		{8, arR9V2, 56},
		{368, arR8V2, 176},
	} {
		a.loadFS(arRAXV2, field.fs)
		a.nonzero(arRAXV2)
		a.load(arRDXV2, field.base, field.off)
		a.equal(arRAXV2, arRDXV2)
	}
	a.load(arRAXV2, arR12V2, 96)
	a.nonzero(arRAXV2)
	a.aligned(arRAXV2, 4095)
	a.endChecked(arRAXV2, 8192)
	a.same(arR10V2, 48, arR12V2, 96)
	a.word(arR10V2, 56, 8192)
	a.word(arR10V2, 64, 1)
	a.word32(arR8V2, 8, 4)
	a.word(arR10V2, 0, 0)
	a.named(arR11V2, actorLifecycleWitnessDataV3, 0)
	a.word(arR11V2, 0, 2)
	a.currentRuntime()
}

func (a *actorDeadlineOwnerAssemblerV2) currentRuntime() {
	// This main-only check may read the actual Runtime arena. The child path
	// must not call it: precommit child inputs stay Kernel-owned plus shadow.
	a.named(arR10V2, actorRuntimeEntrySourceV3, 0)
	a.word(arR10V2, 0, 2)
	a.load(arR8V2, arR10V2, 32)
	a.nonzero(arR8V2)
	a.aligned(arR8V2, 4095)
	a.endChecked(arR8V2, 4096)
	a.load(arRAXV2, arRBXV2, 64)
	a.equal(arRAXV2, arR8V2)
	a.word(arR8V2, 128, (2<<32)|2)
	a.same(arR8V2, 136, arRBXV2, 72)
	a.digest(arR8V2, 160, a.integrated)
	a.same(arR10V2, 40, arR8V2, 136)
	a.same(arR10V2, 48, arR8V2, 144)
	a.same(arR10V2, 56, arR8V2, 152)
	a.named(arR11V2, ActorRetainedMainSourceSymbolV2, 0)
	a.same(arR10V2, 64, arR11V2, 80)
	a.same(arR10V2, 72, arR11V2, 88)
	a.same(arR11V2, 64, arRBXV2, 64)
	a.same(arR11V2, 72, arR8V2, 136)
	a.word(arR10V2, 112, 0)
	a.word(arR10V2, 120, 0)
	a.word(arR8V2, 128, (2<<32)|2)
	a.digest(arR8V2, 160, a.integrated)
	a.word(arR10V2, 0, 2)
}
func (a *actorDeadlineOwnerAssemblerV2) nativeCaller() {
	// The fixed verifier E8 is used by the genuine child and retained parent.
	// Their identity policies stay separate. A nonzero R15 is not a proof.
	a.e.MovEaxImm32(186)
	a.e.Syscall()
	a.mem(0x8b, arRDXV2, arRBXV2, 84, false)
	a.cmp(arRAXV2, arRDXV2)
	parent := a.e.JzRel32()
	a.child()
	done := a.e.JmpRel32()
	_ = x64.PatchRel32(a.e.Buf, parent, len(a.e.Buf))
	a.actualMain()
	_ = x64.PatchRel32(a.e.Buf, done, len(a.e.Buf))
	a.reactor()
}

func (a *actorDeadlineOwnerAssemblerV2) completed(
	site *ActorDeadlineInternalOwnerEntrySiteV2,
	retired bool,
) {
	a.actualMain()
	a.reactor()
	a.closedSource()
	a.tables(site)
	if site.FinalPostGetterChecksOffset != 0 {
		site.FinalTableCensusOffsets[0] = uint32(len(a.e.Buf))
	}
	a.tableCensus(true)
	a.word(arR14V2, actorReactorCloneControlV3, 5)
	a.word(arR14V2, actorReactorChildProofV3, 2)
	a.word(arR14V2, actorReactorChildExitV3, 2)
	a.word32(arR14V2, actorReactorChildTIDV3, 0)
	a.positiveRawFD(arR14V2, actorReactorCloneResultV3)
	a.nonzero(arRAXV2)
	a.store(arRSPV2, 168, arRAXV2)
	for _, off := range []int32{
		actorReactorParentTIDV3,
		actorReactorBoundTIDV3,
		actorReactorProofTIDV3,
	} {
		a.mem(0x8b, arRAXV2, arR14V2, off, false)
		a.load(arRDXV2, arRSPV2, 168)
		a.equal(arRAXV2, arRDXV2)
	}
	a.mem(0x8b, arRAXV2, arR14V2, actorReactorProofTIDV3, false)
	a.mem(0x8b, arRDXV2, arRBXV2, 80, false)
	a.cmp(arRAXV2, arRDXV2)
	a.invalid = append(a.invalid, a.e.JzRel32())
	a.word(arR14V2, actorReactorStatusScratchV3, 1)
	a.word(arR14V2, actorReactorFSScratchV3, 0)
	a.word(arR14V2, actorReactorDisableResultV3, ^uint64(0))
	a.word(arR14V2, actorReactorWRSSResultV3, ^uint64(0))
	a.word(arR14V2, actorReactorCloneArgsV3, LinuxX64CloneFlagsV1)
	a.word(arR14V2, actorReactorCloneArgsV3+8, 0)
	a.lea(arRAXV2, arR14V2, actorReactorChildTIDV3)
	a.load(arRDXV2, arR14V2, actorReactorCloneArgsV3+16)
	a.equal(arRAXV2, arRDXV2)
	a.lea(arRAXV2, arR14V2, actorReactorParentTIDV3)
	a.load(arRDXV2, arR14V2, actorReactorCloneArgsV3+24)
	a.equal(arRAXV2, arRDXV2)
	a.word(arR14V2, actorReactorCloneArgsV3+32, 0)
	a.same(arR14V2, actorReactorCloneArgsV3+40, arR14V2, actorReactorLeaseCopyV3+16)
	a.word(arR14V2, actorReactorCloneArgsV3+48, 262144)
	for off := int32(56); off < 88; off += 8 {
		a.word(arR14V2, actorReactorCloneArgsV3+off, 0)
	}
	a.word(arR14V2, actorReactorThreadStartV3, (uint64(64)<<32)|1)
	a.word(arR14V2, actorReactorThreadStartV3+8, (uint64(64)<<32)|2)
	a.same(arR14V2, actorReactorThreadStartV3+16, arRBXV2, 96)
	a.same(arR14V2, actorReactorThreadStartV3+24, arRBXV2, 112)
	a.same(arR14V2, actorReactorThreadStartV3+32, arRBXV2, 104)
	a.word(arR14V2, actorReactorThreadStartV3+40, 0)
	a.same(arR14V2, actorReactorThreadStartV3+48, arR14V2, actorReactorLeaseCopyV3+16)
	a.word(arR14V2, actorReactorThreadStartV3+56, 262144)
	a.load(arRAXV2, arR14V2, actorReactorLeaseCopyV3)
	a.nonzero(arRAXV2)
	a.aligned(arRAXV2, 4095)
	a.endChecked(arRAXV2, 270336)
	a.word(arR14V2, actorReactorLeaseCopyV3+8, 270336)
	a.word(arR14V2, actorReactorLeaseCopyV3+24, 262144)
	a.word(arR14V2, actorReactorLeaseCopyV3+40, 64)
	a.word(arR14V2, actorReactorLeaseCopyV3+56, 0)
	a.load(arRAXV2, arR14V2, actorReactorLeaseCopyV3)
	a.e.AddRaxImm32(4096)
	a.load(arRDXV2, arR14V2, actorReactorLeaseCopyV3+16)
	a.equal(arRAXV2, arRDXV2)
	a.same(arR14V2, actorReactorLeaseCopyV3+32, arRBXV2, 96)
	a.same(arR14V2, actorReactorLeaseCopyV3+48, arRBXV2, 96)
	a.load(arRAXV2, arR14V2, actorReactorThreadStartV3+48)
	a.e.AddRaxImm32(262144)
	a.load(arRDXV2, arR14V2, actorReactorEntryRSPV3)
	a.equal(arRAXV2, arRDXV2)
	a.load(arRAXV2, arR14V2, actorReactorEntrySSPV3)
	a.nonzero(arRAXV2)
	a.aligned(arRAXV2, 7)
	a.load(arR11V2, arRBXV2, 112)
	a.same(arR11V2, 0, arRBXV2, 96)
	a.word(arR11V2, 8, 0)
	a.word(arR11V2, 56, 5)
	a.zeroWords(arR11V2, 16, 5)
	// No child mapping was ever acquired on this startup cleanup path.
	// Compare the complete producer-owned reader and copy records, not a flag.
	a.zeroWords(arR14V2, actorReactorReaderOffsetV3, 8)
	a.zeroWords(arR14V2, actorReactorChildCopiesOffsetV3, 768/8)
	a.lea(arR11V2, arR14V2, actorReactorJoinRecordV3)
	a.word(arR11V2, 0, 2)
	a.lea(arRAXV2, arR14V2, actorReactorChildTIDV3)
	a.load(arRDXV2, arR11V2, 8)
	a.equal(arRAXV2, arRDXV2)
	a.mem(0x8b, arRAXV2, arR11V2, 16, false)
	a.mem(0x8b, arRDXV2, arR14V2, actorReactorBoundTIDV3, false)
	a.equal(arRAXV2, arRDXV2)
	a.word32(arR11V2, 20, 0)
	a.phase(arR11V2, 24, 0, ^uint64(10), ^uint64(3))
	a.load(arRAXV2, arR11V2, 32)
	a.rr(0x85, arRAXV2, arRAXV2)
	waited := a.e.JnzRel32()
	a.word(arR11V2, 24, 0)
	_ = x64.PatchRel32(a.e.Buf, waited, len(a.e.Buf))
	a.word(arR11V2, 40, 0)
	a.word(arR11V2, 48, 2)
	a.word(arR11V2, 56, 4)
	a.same(arR11V2, 64, arRBXV2, 96)
	a.same(arR11V2, 72, arRBXV2, 104)
	a.same(arR11V2, 80, arR14V2, actorReactorLeaseCopyV3)
	a.word(arR11V2, 88, 270336)
	a.same(arR11V2, 96, arRBXV2, 96)
	a.same(arR11V2, 104, arRBXV2, 56)
	a.same(arR11V2, 112, arRBXV2, 80)
	a.word(arR11V2, 120, 0)
	a.word(arR11V2, 0, 2)
	a.lea(arR11V2, arR14V2, actorReactorStartupJoinedOffsetV3)
	a.word(arR11V2, 0, 2)
	for _, pair := range [][2]int32{{8, 72}, {16, 56}, {24, 96}, {32, 104}} {
		a.same(arR11V2, pair[0], arRBXV2, pair[1])
	}
	for _, pair := range [][2]int32{
		{40, actorReactorCloneOffsetV3},
		{48, actorReactorDrainOffsetV3},
		{56, actorReactorReaderOffsetV3},
	} {
		a.lea(arRAXV2, arR14V2, pair[1])
		a.load(arRDXV2, arR11V2, pair[0])
		a.equal(arRAXV2, arRDXV2)
	}
	a.word(arR11V2, 0, 2)
	for i := 0; i < 4; i++ {
		value := uint64(0x100000001 + i/2)
		if retired {
			value = 0
		}
		a.word(arRBXV2, 128+int32(i*8), value)
	}
	phase := runtimeabi.KernelDeadlineInternalOwnerClosedV2
	if retired {
		phase = runtimeabi.KernelDeadlineInternalOwnerRetiredV2
	}
	a.actualMain()
	a.basic(phase)
	a.reactor()
	a.closedSource()
	a.load(arRAXV2, arR14V2, 96)
	a.equal(arRAXV2, arR13V2)
	a.load(arRAXV2, arR14V2, 104)
	a.equal(arRAXV2, arRBPV2)
	a.word(arR14V2, actorReactorCloneControlV3, 5)
	a.word(arR14V2, actorReactorChildProofV3, 2)
	a.word(arR14V2, actorReactorChildExitV3, 2)
	a.word32(arR14V2, actorReactorChildTIDV3, 0)
	a.positiveRawFD(arR14V2, actorReactorCloneResultV3)
	a.nonzero(arRAXV2)
	a.store(arRSPV2, 168, arRAXV2)
	for _, off := range []int32{
		actorReactorParentTIDV3,
		actorReactorBoundTIDV3,
		actorReactorProofTIDV3,
	} {
		a.mem(0x8b, arRAXV2, arR14V2, off, false)
		a.load(arRDXV2, arRSPV2, 168)
		a.equal(arRAXV2, arRDXV2)
	}
	a.same(arR14V2, actorReactorLeaseCopyV3+32, arRBXV2, 96)
	a.same(arR14V2, actorReactorLeaseCopyV3+48, arRBXV2, 96)
	a.load(arR10V2, arRBXV2, 112)
	a.same(arR10V2, 0, arRBXV2, 96)
	a.word(arR10V2, 48, 0)
	a.word(arR10V2, 56, 5)
	for off := int32(8); off < 48; off += 8 {
		a.word(arR10V2, off, 0)
	}
	a.zeroWords(arR14V2, actorReactorReaderOffsetV3, 8)
	a.zeroWords(arR14V2, actorReactorChildCopiesOffsetV3, 768/8)
	a.lea(arR11V2, arR14V2, actorReactorJoinRecordV3)
	a.word(arR11V2, 0, 2)
	a.lea(arRAXV2, arR14V2, actorReactorChildTIDV3)
	a.load(arRDXV2, arR11V2, 8)
	a.equal(arRAXV2, arRDXV2)
	a.mem(0x8b, arRAXV2, arR11V2, 16, false)
	a.load(arRDXV2, arRSPV2, 168)
	a.equal(arRAXV2, arRDXV2)
	a.word32(arR11V2, 20, 0)
	a.phase(arR11V2, 24, 0, ^uint64(10), ^uint64(3))
	a.word(arR11V2, 40, 0)
	a.word(arR11V2, 48, 2)
	a.word(arR11V2, 56, 4)
	for _, pair := range [][2]int32{{64, 96}, {72, 104}, {96, 96}, {104, 56}, {112, 80}} {
		a.same(arR11V2, pair[0], arRBXV2, pair[1])
	}
	a.same(arR11V2, 80, arR14V2, actorReactorLeaseCopyV3)
	a.word(arR11V2, 88, 270336)
	a.word(arR11V2, 120, 0)
	a.word(arR11V2, 0, 2)
	a.lea(arR11V2, arR14V2, actorReactorStartupJoinedOffsetV3)
	a.word(arR11V2, 0, 2)
	for _, pair := range [][2]int32{{8, 72}, {16, 56}, {24, 96}, {32, 104}} {
		a.same(arR11V2, pair[0], arRBXV2, pair[1])
	}
	for _, pair := range [][2]int32{
		{40, actorReactorCloneOffsetV3},
		{48, actorReactorDrainOffsetV3},
		{56, actorReactorReaderOffsetV3},
	} {
		a.lea(arRAXV2, arR14V2, pair[1])
		a.load(arRDXV2, arR11V2, pair[0])
		a.equal(arRAXV2, arRDXV2)
	}
	for i := 0; i < 4; i++ {
		value := uint64(0x100000001 + i/2)
		if retired {
			value = 0
		}
		a.word(arRBXV2, 128+int32(i*8), value)
	}
	a.word(arR11V2, 0, 2)
	a.word(arRBXV2, 0, deadlineOwnerControlV2(phase))
}
