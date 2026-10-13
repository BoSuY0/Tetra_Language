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
	ActorDeadlineSourceDataSymbolV3         = "__rtm_actor_child_source_06_v3"
	ActorDeadlineSourceCreateSymbolV3       = "__rtm_actor_child_source_create_06_v3"
	ActorDeadlineSourceInitializeSymbolV3   = "__rtm_actor_child_source_initialize_06_v3"
	ActorDeadlineSourcePrepareSymbolV3      = "__rtm_actor_child_source_prepare_06_v3"
	ActorDeadlineSourceFinalizeSymbolV3     = "__rtm_actor_child_source_finalize_06_v3"
	ActorDeadlineColdImageSymbolV3          = "__tetra_actor_deadline_cold_image_candidate_v3"
	ActorDeadlinePreparedSymbolV3           = "__tetra_actor_deadline_prepared_candidate_v3"
	ActorDeadlineMemoryCreateReturnSymbolV3 = "__rtm_actor_child_create_return_06_v3"
	ActorDeadlineMemoryMarkReturnSymbolV3   = "__rtm_actor_child_mark_return_06_v3"
	ActorDeadlineColdServiceControlV3       = (uint64(1) << 16) | uint64(
		runtimeabi.KernelDeadlineInitializingV1,
	)
	ActorDeadlineColdNodeControlV3       = uint64(1) << 8
	ActorDeadlineColdRequestControlV3    = uint64(1) << 2
	ActorDeadlineColdCompletionControlV3 = uint64(1) << 16
	actorDeadlineMemoryCreateV2          = "__rtm_actor_child_create_v2"
	actorDeadlineMemoryMarkV2            = "__rtm_actor_child_mark_initialized_v2"
	actorDeadlineFDSourceV3              = "__tetra_actor_reactor_fd_owner_source_candidate_v3"
	actorDeadlineCloneSourceV3           = "__tetra_actor_reactor_clone_source_candidate_v3"
	actorDeadlineFDVerifyV3              = "__tetra_actor_reactor_fd_owned_verify_candidate_v3"
	actorDeadlineFDCapabilityGetterV3    = "__tetra_actor_reactor_fd_capability_table_get_candidate_v3"
	actorDeadlineFDRegistrationGetterV3  = "__tetra_actor_reactor_fd_registration_table_get_" +
		"candidate_v3"
)

type ActorDeadlineSourceEntrySiteV3 struct {
	EntrySymbol                           string
	EntryOffset                           uint32
	ExpectedContinuationImmediate         uint32
	ExpectedMemoryCreateImmediate         uint32
	MemoryCreateCallDisplacement          uint32
	ExpectedFDVerifyImmediate             uint32
	FDVerifyCallDisplacement              uint32
	ExpectedFDVerifyRecheckImmediate      uint32
	FDVerifyRecheckCallDisplacement       uint32
	ExpectedFDCapabilityGetterImmediate   uint32
	FDCapabilityGetterCallDisplacement    uint32
	ExpectedFDRegistrationGetterImmediate uint32
	FDRegistrationGetterCallDisplacement  uint32
	ExpectedMemoryMarkImmediate           uint32
	MemoryMarkCallDisplacement            uint32
	AttachedMainFacts                     trustedunits.ActorAttachedMainGuardFactsV3
	InternalFDControlImmediate            [2]uint32
	InternalFDControlCompareOffset        [2]uint32
	InternalFDControlRefusalDisplacement  [2]uint32
	InternalFDOwnerTokenImmediate         [2]uint32
	PublicationExpectedImmediate          uint32
	PublicationValueImmediate             uint32
	PublicationCASOffset                  uint32
	PublicationFrom                       uint64
	PublicationTo                         uint64
	RefusalReturnOffset                   uint32
	NormalEpilogueOffset                  uint32
}

// This cold prerequisite owns kind6 construction without fabricating reactor
// authority. Prepare initializes the complete frozen cold image. Finalize has
// a real, origin-gated mark06 E8 only after the authentic sole-reactor native
// verifier, owned table getters and full source/image rechecks succeed. These
// calls remain unbound in the source object. Missing producers/gates cannot
// publish READY, initialized FD handles or source INITIALIZED3. The canonical
// source/plan must bind actual Code/BSS, syscall, clone and alias authority.
type ActorDeadlineSourceNativeCandidateV3 struct {
	wire  []byte
	sites [3]ActorDeadlineSourceEntrySiteV3
}

func (candidate *ActorDeadlineSourceNativeCandidateV3) ObjectV3() (*tobj.Object, error) {
	if candidate == nil {
		return nil, fmt.Errorf("deadline source: candidate absent")
	}
	return tobj.ParseObject(append([]byte(nil), candidate.wire...))
}
func (
	candidate *ActorDeadlineSourceNativeCandidateV3,
) EntrySitesV3() []ActorDeadlineSourceEntrySiteV3 {
	if candidate == nil {
		return nil
	}
	return append([]ActorDeadlineSourceEntrySiteV3(nil), candidate.sites[:]...)
}

func BuildActorDeadlineSourceNativeCandidateV3(
	identity *runtimeabi.ActorTaskMemoryIdentityCatalogV2,
	bindings *runtimeabi.MemoryActorChildBindingCatalogV2,
) (*ActorDeadlineSourceNativeCandidateV3, error) {
	if err := actorRetainedVerifyCatalogsV2(identity, bindings); err != nil {
		return nil, err
	}
	binding, ok := bindings.BindingV2(runtimeabi.MemoryActorChildDeadlineV1)
	if !ok || binding.ParentDescriptor.Extent != 548864 || binding.ParentDescriptor.GroupRank != 5 ||
		binding.ParentDescriptor.EntryKind != 2 || runtimeabi.KernelDeadlineOwnerCountV1 != 4097 ||
		runtimeabi.KernelDeadlineOwnerNodeBytesV1 != 128 ||
		runtimeabi.KernelDeadlineHeapEntriesV1 != 4112 {
		return nil, fmt.Errorf("deadline source: frozen kind6 geometry differs")
	}
	leaf, _ := identity.LeafV2(runtimeabi.ActorTaskMemoryIntegratedV2)
	profile, err := tobj.NewObjectRequirementProfileV1(
		"linux-x64",
		tobj.ObjectRequirementKernelMemrtV1,
	)
	if err != nil {
		return nil, err
	}
	image := actorDeadlineColdImageV3()
	object := &tobj.Object{
		Target:             "linux-x64",
		Module:             "__tetra_actor_deadline_source_native_candidate_v3",
		CompilerVersion:    "tetra-actor-deadline-source-native-candidate-v3",
		RequirementProfile: &profile,
		Data:               make([]byte, 192),
		RData:              image,
		RDataAlign:         4096,
		Symbols: []tobj.Symbol{
			{Name: ActorDeadlineSourceDataSymbolV3, Section: tobj.SymbolSectionDataV1},
			{Name: ActorDeadlinePreparedSymbolV3, Section: tobj.SymbolSectionDataV1, Offset: 128},
			{Name: ActorDeadlineColdImageSymbolV3, Section: tobj.SymbolSectionRDataV1},
		},
	}
	a := &actorRetainedAssemblerV2{e: &x64.Emitter{}, object: object}
	var sites [3]ActorDeadlineSourceEntrySiteV3
	for operation := 0; operation < 3; operation++ {
		name := ActorDeadlineSourceCreateSymbolV3
		if operation == 1 {
			name = ActorDeadlineSourcePrepareSymbolV3
		}
		if operation == 2 {
			name = ActorDeadlineSourceFinalizeSymbolV3
		}
		site := ActorDeadlineSourceEntrySiteV3{EntrySymbol: name, EntryOffset: uint32(len(a.e.Buf))}
		object.Symbols = append(object.Symbols, tobj.Symbol{Name: name, Section: tobj.SymbolSectionCodeV1,
			Offset: site.EntryOffset, HasSignature: true, ReturnSlots: 1})
		if operation == 2 {
			object.Symbols = append(object.Symbols, tobj.Symbol{
				Name:         ActorDeadlineSourceInitializeSymbolV3,
				Section:      tobj.SymbolSectionCodeV1,
				Offset:       site.EntryOffset,
				HasSignature: true,
				ReturnSlots:  1,
			})
		}
		a.invalid = nil
		a.trap = nil
		site.ExpectedContinuationImmediate = a.imm(arR11V2, 0)
		a.nonzero(arR11V2)
		a.load(arRAXV2, arRSPV2, 0)
		a.equal(arRAXV2, arR11V2)
		a.incomingCallOrigin(site.EntryOffset)
		a.e.Emit(0x45, 0x31, 0xdb)
		preflight := append([]int(nil), a.invalid...)
		a.invalid = nil
		a.e.PushRbp()
		a.e.PushRbx()
		a.e.PushR12()
		a.e.PushR13()
		a.e.PushR14()
		a.e.Emit(0x48, 0x83, 0xec, 32, 0xfc)
		attached, err := trustedunits.EmitActorDeadlineAttachedMainGuardV3(a.e)
		if err != nil {
			return nil, err
		}
		object.Relocs = append(object.Relocs, attached.Relocations...)
		a.invalid = append(a.invalid, attached.RefusalBranches...)
		site.AttachedMainFacts = attached.Facts
		a.store(arRSPV2, 24, arR12V2)
		actorDeadlinePreflightV3(a, leaf.SuccessorDigest, operation)
		if operation == 0 {
			// Source output is exclusively written by the real charged Memory
			// child create. No base, generation or authority comes from arguments.
			a.mov(arRDIV2, arRBXV2)
			a.e.MovEcxImm32(128 / 8)
			a.e.XorEaxEax()
			a.e.Emit(0xf3, 0x48, 0xaf)
			a.invalid = append(a.invalid, a.e.JnzRel32())
			a.lea(arR11V2, arRBXV2, 64)
			a.e.XorEaxEax()
			a.imm(arRCXV2, 1)
			a.e.Emit(0xf0, 0x49, 0x0f, 0xb1, 0x0b)
			a.invalid = append(a.invalid, a.e.JnzRel32())
			a.load(arRDIV2, arR13V2, 144)
			a.load(arRSIV2, arR13V2, 152)
			a.mov(arRDXV2, arR14V2)
			a.imm(arRCXV2, 6)
			a.mov(arR8V2, arRBXV2)
			site.ExpectedMemoryCreateImmediate = a.imm(arR11V2, 0)
			a.nonzero(arR11V2)
			a.e.Emit(0x4c, 0x8d, 0x15, 0, 0, 0, 0)
			returnLea := len(a.e.Buf) - 4
			a.e.Emit(0x49, 0x63, 0x42, 0xfc)
			a.rr(0x01, arRAXV2, arR10V2)
			a.equal(arRAXV2, arR11V2)
			a.e.Emit(0x45, 0x31, 0xdb)
			site.MemoryCreateCallDisplacement = uint32(a.e.CallRel32())
			_ = x64.PatchRel32(a.e.Buf, returnLea, int(site.MemoryCreateCallDisplacement)+4)
			object.Symbols = append(
				object.Symbols,
				tobj.Symbol{Name: ActorDeadlineMemoryCreateReturnSymbolV3,
					Section: tobj.SymbolSectionCodeV1, Offset: site.MemoryCreateCallDisplacement + 4},
			)
			a.rr(0x85, arRAXV2, arRAXV2)
			failedCreate := a.e.JnzRel32()
			beforeTupleChecks := len(a.invalid)
			actorDeadlineTupleV3(a, binding.Source.SuccessorDigest, false)
			a.trap = append(a.trap, a.invalid[beforeTupleChecks:]...)
			a.invalid = a.invalid[:beforeTupleChecks]
			a.store(arRBXV2, 72, arR14V2)
			for word := 0; word < 4; word++ {
				a.imm(arRAXV2, binary.LittleEndian.Uint64(binding.Source.SuccessorDigest[word*8:word*8+8]))
				a.store(arRBXV2, int32(80+word*8), arRAXV2)
			}
			actorDeadlinePublishV3(a, &site, 64, 1, 2)
			a.e.XorEaxEax()
			complete := a.e.JmpRel32()
			failedAt := len(a.e.Buf)
			// A failed create must not have issued output. A dirty output cannot
			// be converted into an apparent uncharged failure.
			for off := int32(0); off < 64; off += 8 {
				a.load(arRAXV2, arRBXV2, off)
				a.rr(0x85, arRAXV2, arRAXV2)
				a.trap = append(a.trap, a.e.JnzRel32())
			}
			a.imm(arRAXV2, 6)
			a.store(arRBXV2, 64, arRAXV2)
			a.e.MovEaxImm32(uint32(runtimeabi.ExecStatusInvalidStateV1))
			_ = x64.PatchRel32(a.e.Buf, failedCreate, failedAt)
			_ = x64.PatchRel32(a.e.Buf, complete, len(a.e.Buf))
		} else {
			actorDeadlineTupleV3(a, binding.Source.SuccessorDigest, true)
			if operation == 1 {
				// Private prepare guard is one-use and separate from Memory's
				// CREATED source phase. Partial initialization still needs abort06.
				a.lea(arR11V2, arRBXV2, 128)
				for off := int32(0); off < 64; off += 8 {
					a.word(arR11V2, off, 0)
				}
				a.e.XorEaxEax()
				a.imm(arRCXV2, 1)
				a.e.Emit(0xf0, 0x49, 0x0f, 0xb1, 0x0b)
				a.invalid = append(a.invalid, a.e.JnzRel32())
				a.load(arR12V2, arRBXV2, 0)
				a.mov(arRDIV2, arR12V2)
				a.e.MovEcxImm32(548864 / 8)
				a.e.XorEaxEax()
				a.e.Emit(0xf3, 0x48, 0xaf)
				a.invalid = append(a.invalid, a.e.JnzRel32())
				a.e.Emit(0x48, 0x8d, 0x35, 0, 0, 0, 0)
				object.Relocs = append(
					object.Relocs,
					tobj.Reloc{
						Kind: tobj.RelocRDataDisp32,
						At:   uint32(len(a.e.Buf) - 4),
						Name: ActorDeadlineColdImageSymbolV3,
					},
				)
				a.mov(arRDIV2, arR12V2)
				a.e.MovEcxImm32(548864 / 8)
				a.e.Emit(0xf3, 0x48, 0xa5)
				actorDeadlinePublishV3(a, &site, 128, 1, 2)
				a.e.XorEaxEax()
			} else {
				actorDeadlineFinalizeV3(a, &site, leaf.SuccessorDigest, binding.Source.SuccessorDigest)
			}
		}
		success := a.e.JmpRel32()
		failureAt := len(a.e.Buf)
		site.RefusalReturnOffset = uint32(failureAt)
		a.e.MovEaxImm32(uint32(runtimeabi.ExecStatusInvalidStateV1))
		returnAt := len(a.e.Buf)
		site.NormalEpilogueOffset = uint32(returnAt)
		a.e.Emit(0x48, 0x83, 0xc4, 32)
		a.e.PopR14()
		a.e.PopR13()
		a.e.PopR12()
		a.e.PopRbx()
		a.e.PopRbp()
		a.e.Ret()
		preFailureAt := len(a.e.Buf)
		a.e.MovEaxImm32(uint32(runtimeabi.ExecStatusInvalidStateV1))
		a.e.Ret()
		for _, at := range a.invalid {
			_ = x64.PatchRel32(a.e.Buf, at, failureAt)
		}
		for _, at := range preflight {
			_ = x64.PatchRel32(a.e.Buf, at, preFailureAt)
		}
		// A corrupt/partial output stays owned. Return nonzero through the
		// normal epilogue so the actual post-start caller can fail the process.
		for _, at := range a.trap {
			_ = x64.PatchRel32(a.e.Buf, at, failureAt)
		}
		_ = x64.PatchRel32(a.e.Buf, success, returnAt)
		sites[operation] = site
	}
	object.Code = a.e.Buf
	wire, err := tobj.MarshalObject(object)
	if err != nil {
		return nil, fmt.Errorf("deadline source: %w", err)
	}
	return &ActorDeadlineSourceNativeCandidateV3{wire: wire, sites: sites}, nil
}

// Each noarg native FD call has a constructor-owned zero target. The closed
// source/plan binds only the actual generated reactor entry. Neither a caller
// function relocation nor a source table pointer can select this callee.
func actorDeadlineOwnedCallV3(a *actorRetainedAssemblerV2) (uint32, uint32) {
	expected := a.imm(arR11V2, 0)
	a.nonzero(arR11V2)
	a.e.Emit(0x4c, 0x8d, 0x15, 0, 0, 0, 0)
	returnLea := len(a.e.Buf) - 4
	a.e.Emit(0x49, 0x63, 0x42, 0xfc)
	a.rr(0x01, arRAXV2, arR10V2)
	a.equal(arRAXV2, arR11V2)
	a.e.Emit(0x45, 0x31, 0xdb)
	call := uint32(a.e.CallRel32())
	_ = x64.PatchRel32(a.e.Buf, returnLea, int(call)+4)
	return expected, call
}

func actorDeadlineFinalizeV3(
	a *actorRetainedAssemblerV2,
	site *ActorDeadlineSourceEntrySiteV3,
	integrated, layout [32]byte,
) {
	a.word(arRBXV2, 128, 2)
	site.ExpectedFDVerifyImmediate, site.FDVerifyCallDisplacement = actorDeadlineOwnedCallV3(a)
	a.wordRegZero(arRAXV2)
	site.ExpectedFDCapabilityGetterImmediate,
		site.FDCapabilityGetterCallDisplacement = actorDeadlineOwnedCallV3(
		a,
	)
	a.nonzero(arRAXV2)
	a.aligned(arRAXV2, 4095)
	a.store(arRSPV2, 0, arRAXV2)
	a.endChecked(arRAXV2, 8425472)
	site.ExpectedFDRegistrationGetterImmediate,
		site.FDRegistrationGetterCallDisplacement = actorDeadlineOwnedCallV3(
		a,
	)
	a.nonzero(arRAXV2)
	a.aligned(arRAXV2, 4095)
	a.store(arRSPV2, 8, arRAXV2)
	a.load(arRDXV2, arRSPV2, 0)
	a.lea(arRDXV2, arRDXV2, 4194304)
	a.equal(arRAXV2, arRDXV2)
	a.named(arRBPV2, actorDeadlineFDSourceV3, 0)
	a.word(arRBPV2, 0, 2)
	a.load(arRAXV2, arRBPV2, 8)
	a.equal(arRAXV2, arR14V2)
	a.same(arRBPV2, 96, arRSPV2, 0)
	a.same(arRBPV2, 104, arRSPV2, 8)
	a.word32(arRBPV2, 84, 0x80800)
	a.word32(arRBPV2, 88, 0x40000019)
	a.word32(arRBPV2, 92, 0)
	a.word(arRBPV2, 112, 0)
	a.word(arRBPV2, 120, 0)
	// The issuer and actual child proof are native-owned, full-width sources.
	// Their values are necessary checks; actual origin comes from the verified
	// source/plan and the preceding authentic native verifier, not these states.
	a.word(arRBPV2, 128, 2)
	a.word(arRBPV2, 136, 0x10000000000+1)
	a.word(arRBPV2, 144, 0x20000000000+1)
	a.load(arRAXV2, arRBPV2, 152)
	a.equal(arRAXV2, arR14V2)
	a.named(arR11V2, ActorRetainedMainSourceSymbolV2, 0)
	a.load(arRAXV2, arRBPV2, 160)
	a.equal(arRAXV2, arR11V2)
	a.same(arRBPV2, 176, arR11V2, 120)
	a.word(arRBPV2, 184, 0)
	a.load(arRAXV2, arR11V2, 96)
	a.lea(arRDXV2, arRAXV2, 4096)
	a.load(arRAXV2, arRBPV2, 168)
	a.equal(arRAXV2, arRDXV2)
	a.same(arRBPV2, 32, arRBPV2, 168)
	a.same(arRBPV2, 16, arRBPV2, 136)
	a.same(arRBPV2, 24, arRBPV2, 144)
	a.load(arR10V2, arRBPV2, 32)
	a.same(arR10V2, 0, arRBPV2, 16)
	a.word(arR10V2, 8, 0)
	a.word(arR10V2, 24, 262144)
	a.word(arR10V2, 40, 0)
	a.same(arR10V2, 48, arRBPV2, 24)
	a.word(arR10V2, 56, 3)
	a.named(arR10V2, actorDeadlineCloneSourceV3, 0)
	a.word(arR10V2, 0, 3)
	a.word(arR10V2, 48, 2)
	actorDeadlinePrivateOwnerV3(a)
	// Full handles and frozen slot/class/access/registration rows. The native
	// verifier computes each actual-domain SHA identity from the mandated
	// source-kind/callsite/generation/domain/class/flags/sequence preimage.
	for slot := 0; slot < 2; slot++ {
		handle := (uint64(1) << 32) | uint64(slot+1)
		fdOffset := int32(72 + slot*4)
		a.word(arRBPV2, int32(40+slot*16), handle)
		a.word(arRBPV2, int32(48+slot*16), handle)
		a.mem(0x8b, arRAXV2, arRBPV2, fdOffset, false)
		a.imm(arRDXV2, 0x80000000)
		a.cmp(arRAXV2, arRDXV2)
		a.invalid = append(a.invalid, a.e.JaeRel32())
		a.load(arR10V2, arRSPV2, 0)
		a.lea(arR10V2, arR10V2, int32(slot*64))
		// Internal READ registration holds no public descriptor reference.
		// execution_kernel_v1.md3317–3325 reserves that full-control reference
		// for normal descriptor prepare/CPU completion. The actual reactor
		// publishes OPEN(gen1,refs0), and refs1 is retained as a refusal.
		a.load(arRAXV2, arR10V2, 0)
		site.InternalFDControlImmediate[slot] = a.imm(arRDXV2, (uint64(1)<<32)|2)
		site.InternalFDControlCompareOffset[slot] = uint32(len(a.e.Buf))
		a.cmp(arRAXV2, arRDXV2)
		site.InternalFDControlRefusalDisplacement[slot] = uint32(a.e.JnzRel32())
		a.invalid = append(a.invalid, int(site.InternalFDControlRefusalDisplacement[slot]))
		a.mem(0x8b, arRAXV2, arR10V2, 8, false)
		a.mem(0x8b, arRDXV2, arRBPV2, fdOffset, false)
		a.equal(arRAXV2, arRDXV2)
		class, access, flags := uint32(8), uint32(3), uint32(1)
		if slot == 1 {
			class = 6
			access = 1
			flags = 2
		}
		a.word32(arR10V2, 12, class)
		a.word32(arR10V2, 16, access)
		a.word32(arR10V2, 20, flags)
		// This separate private token is deliberately invalid under the public
		// Kernel decoder. Its value alone is not authority; the exact issued
		// full192-byte owner and native FD verifier were checked above.
		a.load(arRAXV2, arR10V2, 24)
		site.InternalFDOwnerTokenImmediate[slot] = a.imm(
			arRDXV2,
			uint64(runtimeabi.KernelDeadlineInternalOwnerTokenValueV2),
		)
		a.equal(arRAXV2, arRDXV2)
		a.load(arR10V2, arRSPV2, 8)
		a.lea(arR10V2, arR10V2, int32(slot*64))
		a.word(arR10V2, 0, (uint64(1)<<32)|0x12)
		a.word(arR10V2, 8, handle)
		a.mem(0x8b, arRAXV2, arR10V2, 16, false)
		a.mem(0x8b, arRDXV2, arRBPV2, fdOffset, false)
		a.equal(arRAXV2, arRDXV2)
		a.word32(arR10V2, 20, 0x40000019)
		a.word(arR10V2, 24, 0)
		a.word(arR10V2, 32, 0)
		a.word32(arR10V2, 40, 0x40000019)
		a.word32(arR10V2, 44, 0)
		a.word(arR10V2, 48, handle)
		a.word(arR10V2, 56, 0)
	}
	// The live cold mapping must still be exactly the prepared immutable image.
	// No owner request, dirty/ready bit, completion, heap or tail byte may drift.
	a.load(arR12V2, arRBXV2, 0)
	a.store(arRSPV2, 16, arR12V2)
	a.mov(arRDIV2, arR12V2)
	a.e.Emit(0x48, 0x8d, 0x35, 0, 0, 0, 0)
	a.object.Relocs = append(a.object.Relocs, tobj.Reloc{Kind: tobj.RelocRDataDisp32,
		At: uint32(len(a.e.Buf) - 4), Name: ActorDeadlineColdImageSymbolV3})
	a.e.MovEcxImm32(548864 / 8)
	a.e.Emit(0xf3, 0x48, 0xa7)
	a.invalid = append(a.invalid, a.e.JnzRel32())
	// The cold-image census is long. Recheck every native owner/source word
	// before mutation; copied publication phases alone are not stability.
	site.ExpectedFDVerifyRecheckImmediate,
		site.FDVerifyRecheckCallDisplacement = actorDeadlineOwnedCallV3(
		a,
	)
	a.wordRegZero(arRAXV2)
	actorDeadlinePreflightV3(a, integrated, 2)
	actorDeadlineTupleV3(a, layout, true)
	a.same(arRBXV2, 0, arRSPV2, 16)
	a.load(arR12V2, arRSPV2, 16)
	a.named(arRBPV2, actorDeadlineFDSourceV3, 0)
	actorDeadlinePrivateOwnerV3(a)
	a.word(arRBPV2, 0, 2)
	a.same(arRBPV2, 8, arRBXV2, 72)
	a.named(arR10V2, actorDeadlineCloneSourceV3, 0)
	a.word(arR10V2, 0, 3)
	a.word(arR10V2, 48, 2)
	a.word(arR10V2, 56, 0)
	// Authenticate the actual future Memory E8 before any READY/header mutation.
	site.ExpectedMemoryMarkImmediate = a.imm(arR11V2, 0)
	a.nonzero(arR11V2)
	a.e.Emit(0x4c, 0x8d, 0x15, 0, 0, 0, 0)
	markLea := len(a.e.Buf) - 4
	a.e.Emit(0x49, 0x63, 0x42, 0xfc)
	a.rr(0x01, arRAXV2, arR10V2)
	a.equal(arRAXV2, arR11V2)
	a.e.Emit(0x45, 0x31, 0xdb)
	for _, field := range []struct{ to, from int32 }{{8, 56}, {16, 64}, {1128, 40}, {1136, 48}} {
		a.load(arRAXV2, arRBPV2, field.from)
		a.store(arR12V2, field.to, arRAXV2)
	}
	a.mem(0x8b, arRAXV2, arRBPV2, 72, false)
	a.mem(0x89, arRAXV2, arR12V2, 1144, false)
	a.imm(arRAXV2, ActorDeadlineColdServiceControlV3)
	a.imm(arRCXV2, (uint64(1)<<16)|2)
	a.e.Emit(0xf0, 0x49, 0x0f, 0xb1, 0x0c, 0x24)
	a.trap = append(a.trap, a.e.JnzRel32())
	a.load(arRDIV2, arRBXV2, 24)
	site.MemoryMarkCallDisplacement = uint32(a.e.CallRel32())
	_ = x64.PatchRel32(a.e.Buf, markLea, int(site.MemoryMarkCallDisplacement)+4)
	a.object.Symbols = append(
		a.object.Symbols,
		tobj.Symbol{Name: ActorDeadlineMemoryMarkReturnSymbolV3,
			Section: tobj.SymbolSectionCodeV1, Offset: site.MemoryMarkCallDisplacement + 4},
	)
	// An unsuccessful real mark retains CREATED2 and all owned resources. The
	// startup coordinator must obtain actual cold join before reverse abort.
	a.rr(0x85, arRAXV2, arRAXV2)
	refused := a.e.JnzRel32()
	actorDeadlinePublishV3(a, site, 64, 2, 3)
	a.e.XorEaxEax()
	_ = x64.PatchRel32(a.e.Buf, refused, len(a.e.Buf))
}

func actorDeadlinePublishV3(
	a *actorRetainedAssemblerV2,
	site *ActorDeadlineSourceEntrySiteV3,
	offset int32,
	from, to uint64,
) {
	a.lea(arR11V2, arRBXV2, offset)
	site.PublicationFrom = from
	site.PublicationTo = to
	site.PublicationExpectedImmediate = a.imm(arRAXV2, from)
	site.PublicationValueImmediate = a.imm(arRCXV2, to)
	site.PublicationCASOffset = uint32(len(a.e.Buf))
	// A mismatch preserves the old phase and all partial resources. No source
	// can publish success before checking the actual returned-old full word.
	a.e.Emit(0xf0, 0x49, 0x0f, 0xb1, 0x0b)
	a.trap = append(a.trap, a.e.JnzRel32())
}

func ValidateActorDeadlineSourceNativeCandidateV3(
	candidate *ActorDeadlineSourceNativeCandidateV3,
	identity *runtimeabi.ActorTaskMemoryIdentityCatalogV2,
	bindings *runtimeabi.MemoryActorChildBindingCatalogV2,
) error {
	if candidate == nil {
		return fmt.Errorf("deadline source: candidate absent")
	}
	want, err := BuildActorDeadlineSourceNativeCandidateV3(identity, bindings)
	if err != nil {
		return err
	}
	if !bytes.Equal(candidate.wire, want.wire) || candidate.sites != want.sites {
		return fmt.Errorf("deadline source: closed construction differs")
	}
	return nil
}

func actorDeadlinePreflightV3(a *actorRetainedAssemblerV2, integrated [32]byte, operation int) {
	a.named(arRBXV2, ActorDeadlineSourceDataSymbolV3, 0)
	a.aligned(arRBXV2, 63)
	a.named(arRBPV2, ActorRetainedMainSourceSymbolV2, 0)
	a.word(arRBPV2, 0, ActorRetainedMainCapturedV2)
	a.same(arRBPV2, 8, arRSPV2, 24)
	a.named(arR10V2, executionKernelRuntimeGlobalSymbolV1, 0)
	a.word32(arR10V2, 0, 0)
	// Compare the pointer directly; never dereference an RW supplied global.
	a.load(arRAXV2, arRBPV2, 16)
	a.equal(arRAXV2, arR10V2)
	a.named(arR10V2, actorRuntimeEntrySourceV3, 0)
	a.word(arR10V2, 0, 2)
	a.load(arR13V2, arR10V2, 32)
	a.nonzero(arR13V2)
	a.aligned(arR13V2, 4095)
	a.endChecked(arR13V2, 4096)
	a.word(arR13V2, 128, (2<<32)|2)
	a.digest(arR13V2, 160, integrated)
	a.same(arR13V2, 136, arR10V2, 40)
	a.load(arR14V2, arR13V2, 136)
	a.nonzero(arR14V2)
	a.same(arR13V2, 144, arR10V2, 48)
	a.same(arR13V2, 152, arR10V2, 56)
	a.load(arRAXV2, arRBPV2, 64)
	a.equal(arRAXV2, arR13V2)
	a.load(arRAXV2, arRBPV2, 72)
	a.equal(arRAXV2, arR14V2)
	a.same(arRBPV2, 80, arR10V2, 64)
	a.same(arRBPV2, 88, arR10V2, 72)
	a.named(arR10V2, actorChildrenCoordinatorSourceV3, 0)
	phase := uint64(1)
	if operation != 0 {
		phase = 2
	}
	a.word(arR10V2, 0, phase)
	a.load(arRAXV2, arR10V2, 8)
	a.equal(arRAXV2, arR14V2)
	a.same(arR10V2, 16, arR13V2, 144)
	a.same(arR10V2, 24, arR13V2, 152)
	a.digest(arR10V2, 32, integrated)
}

// This full source check consumes only exact constructor-owned native Data.
// It does not install the private owner or make an RW snapshot immutable.
func actorDeadlinePrivateOwnerV3(a *actorRetainedAssemblerV2) {
	a.named(arR10V2, ActorDeadlineInternalOwnerSourceSymbolV2, 0)
	a.aligned(arR10V2, 63)
	a.endChecked(arR10V2, 192)
	control, _ := runtimeabi.KernelDeadlineInternalOwnerControlV2(
		runtimeabi.KernelDeadlineInternalOwnerOpenV2,
	)
	a.word(arR10V2, 0, control)
	a.word(arR10V2, 8, uint64(runtimeabi.KernelDeadlineInternalOwnerTokenValueV2))
	a.word(arR10V2, 16, 1)
	a.word(arR10V2, 24, runtimeabi.KernelDeadlineInternalOwnerInstanceV2)
	a.named(arR11V2, ActorRetainedMainSourceSymbolV2, 0)
	a.word(arR11V2, 0, ActorRetainedMainCapturedV2)
	a.load(arRAXV2, arR10V2, 32)
	a.equal(arRAXV2, arR11V2)
	a.same(arR11V2, 8, arRSPV2, 24)
	a.same(arR10V2, 40, arR11V2, 16)
	a.same(arR10V2, 48, arR11V2, 48)
	a.same(arR10V2, 56, arR11V2, 56)
	a.load(arRAXV2, arR10V2, 64)
	a.equal(arRAXV2, arR13V2)
	a.load(arRAXV2, arR10V2, 72)
	a.equal(arRAXV2, arR14V2)
	a.same(arR10V2, 80, arR11V2, 120)
	a.lea(arRAXV2, arRBPV2, 128)
	a.load(arRDXV2, arR10V2, 88)
	a.equal(arRAXV2, arRDXV2)
	a.same(arR10V2, 96, arRBPV2, 16)
	a.same(arR10V2, 104, arRBPV2, 24)
	a.same(arR10V2, 112, arRBPV2, 32)
	a.word(arR10V2, 120, 2)
	for _, field := range []struct{ owner, fd int32 }{{128, 40}, {136, 48}, {144, 56}, {152, 64}} {
		a.same(arR10V2, field.owner, arRBPV2, field.fd)
	}
	a.digest(arR10V2, 160, runtimeabi.KernelDeadlineInternalOwnerContractDigestV2())
	a.word(arR10V2, 0, control)
}

func actorDeadlineTupleV3(a *actorRetainedAssemblerV2, layout [32]byte, created bool) {
	phase := uint64(1)
	if created {
		phase = 2
	}
	a.word(arRBXV2, 64, phase)
	a.word(arRBXV2, 8, 548864)
	generation := (uint64(1) << 32) | 6
	a.word(arRBXV2, 16, generation)
	a.word(arRBXV2, 24, (generation<<3)|6)
	a.load(arRAXV2, arRBXV2, 0)
	a.nonzero(arRAXV2)
	a.aligned(arRAXV2, 4095)
	a.endChecked(arRAXV2, 548864)
	a.same(arRBXV2, 32, arR13V2, 144)
	a.same(arRBXV2, 40, arR13V2, 152)
	a.word32(arRBXV2, 48, 6)
	a.word32(arRBXV2, 52, 5)
	a.word32(arRBXV2, 56, 2)
	a.word32(arRBXV2, 60, 0)
	if created {
		a.load(arRAXV2, arRBXV2, 72)
		a.equal(arRAXV2, arR14V2)
		a.digest(arRBXV2, 80, layout)
	}
	a.word(arRBXV2, 112, 0)
	a.word(arRBXV2, 120, 0)
}

func actorDeadlineColdImageV3() []byte {
	image := make([]byte, runtimeabi.KernelDeadlineServiceBytesV1)
	put := func(offset int, value uint64) {
		binary.LittleEndian.PutUint64(
			image[offset:offset+8],
			value,
		)
	}
	put(0, ActorDeadlineColdServiceControlV3)
	put(40, 1)
	layout := runtimeabi.ExecutionKernelLayoutDigestBytesV1()
	copy(image[56:88], layout[:])
	binary.LittleEndian.PutUint32(image[1144:1148], ^uint32(0)) // no raw FD exists in INITIALIZING
	binary.LittleEndian.PutUint32(image[1148:1152], runtimeabi.KernelDeadlineEventFDFlagsV1)
	put(1160, 1)
	put(1168, 1)
	put(1176, uint64(1)<<16)
	for ordinal := 0; ordinal < runtimeabi.KernelDeadlineOwnerCountV1; ordinal++ {
		base := runtimeabi.KernelDeadlineHeaderBytesV1 + ordinal*runtimeabi.KernelDeadlineOwnerNodeBytesV1
		put(base, ActorDeadlineColdNodeControlV3)
		put(base+8, ActorDeadlineColdRequestControlV3)
		put(base+48, ActorDeadlineColdRequestControlV3)
		put(base+88, ActorDeadlineColdCompletionControlV3)
	}
	return image
}
