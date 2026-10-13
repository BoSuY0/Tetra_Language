package execkernel

import (
	"bytes"
	"encoding/binary"
	"fmt"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

const (
	ActorRetainedMainCaptureSymbolV2      = "__tetra_actor_retained_main_capture_candidate_v2"
	ActorRetainedMainBindChildrenSymbolV2 = "__tetra_actor_retained_main_bind_children_" +
		"candidate_v2"
	ActorRetainedMainSourceSymbolV2           = "__tetra_actor_retained_main_source_candidate_v2"
	ActorRetainedMainSourceBytesV2            = 896
	ActorRetainedMainCapturedV2               = 2
	ActorRetainedMainChildrenBoundV2          = 4
	ActorRetainedMainGetterFrameDeltaV2       = 88
	actorLifecycleWitnessDataV3               = "__rtm_actor_lifecycle_enter_witness_v3"
	actorLifecycleWitnessGetterV3             = "__rtm_actor_lifecycle_enter_witness_get_v3"
	actorLifecycleAttachedBindWitnessGetterV3 = "__rtm_actor_lifecycle_attached_bind_witness_get_v3"
	actorRuntimeEntrySourceV3                 = "__rtm_actor_runtime_entry_source_v3"
	actorChildrenCoordinatorSourceV3          = "__rtm_actor_children_coordinator_source_v3"
)

// ActorRetainedMainEntrySiteV2 describes fields emitted by this constructor.
// The native entry adapter must derive their values from its actual entry,
// issued LifecycleCoordinator and one-use RTM permit. This is not a patch API.
// A nonzero immediate alone is not authority. Unbound fields refuse natively.
type ActorRetainedMainEntrySiteV2 struct {
	EntryOffset                      uint32
	ExpectedContinuationImmediate    uint32
	ExpectedGetterImmediate          uint32
	GetterCallDisplacement           uint32
	GetterSymbol                     string
	GetterFrameDelta                 uint32
	PublicationValueImmediate        uint32
	PublicationCompareExchangeOffset uint32
	PublicationFrom                  uint64
	PublicationTo                    uint64
	CorruptionReturnOffset           uint32
	NormalEpilogueOffset             uint32
}

// ActorRetainedMainOwnerCandidateV2 is a closed, unselected construction.
// It publishes only pre-admission capture and six-child binding. It has no
// joined/drained state, syscall permission, READY transition or admission edge.
// Source Data remains RW; publication does not establish immutability or seals.
type ActorRetainedMainOwnerCandidateV2 struct {
	wire           []byte
	sites          [2]ActorRetainedMainEntrySiteV2
	identityDigest [32]byte
	bindingDigest  [32]byte
}

func (candidate *ActorRetainedMainOwnerCandidateV2) ObjectV2() (*tobj.Object, error) {
	if candidate == nil {
		return nil, fmt.Errorf("retained main: candidate absent")
	}
	return tobj.ParseObject(append([]byte(nil), candidate.wire...))
}

func (candidate *ActorRetainedMainOwnerCandidateV2) EntrySitesV2() []ActorRetainedMainEntrySiteV2 {
	if candidate == nil {
		return nil
	}
	return append([]ActorRetainedMainEntrySiteV2(nil), candidate.sites[:]...)
}

func BuildActorRetainedMainOwnerCandidateV2(
	identity *runtimeabi.ActorTaskMemoryIdentityCatalogV2,
	bindings *runtimeabi.MemoryActorChildBindingCatalogV2,
) (*ActorRetainedMainOwnerCandidateV2, error) {
	if err := actorRetainedVerifyCatalogsV2(identity, bindings); err != nil {
		return nil, err
	}
	leaf, ok := identity.LeafV2(runtimeabi.ActorTaskMemoryIntegratedV2)
	if !ok {
		return nil, fmt.Errorf("retained main: integrated successor absent")
	}
	shape, ok := runtimeabi.MemoryTypedOwnerArenaDescriptorForClassV2(
		runtimeabi.MemoryTypedOwnerResolverActorTaskV2, 1,
	)
	if !ok || shape.ArenaBytes != 3_670_016 || shape.RowBytes != 896 ||
		shape.RowCount != 4096 || runtimeabi.WorkerShadowMappingBytesV1 != 8192 {
		return nil, fmt.Errorf("retained main: frozen geometry changed")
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
		Module:             "__tetra_actor_retained_main_owner_candidate_v2",
		CompilerVersion:    "tetra-actor-retained-main-owner-candidate-v2",
		RequirementProfile: &profile,
		Data:               make([]byte, ActorRetainedMainSourceBytesV2),
		Symbols: []tobj.Symbol{
			{Name: ActorRetainedMainSourceSymbolV2, Section: tobj.SymbolSectionDataV1},
		},
	}
	asm := &actorRetainedAssemblerV2{e: &x64.Emitter{}, object: object}
	var sites [2]ActorRetainedMainEntrySiteV2
	for entry := 0; entry < 2; entry++ {
		bind := entry == 1
		name := ActorRetainedMainCaptureSymbolV2
		params := 1
		if bind {
			name = ActorRetainedMainBindChildrenSymbolV2
			params = 0
		}
		start := len(asm.e.Buf)
		object.Symbols = append(object.Symbols, tobj.Symbol{Name: name,
			Section: tobj.SymbolSectionCodeV1, Offset: uint32(start),
			HasSignature: true, ParamSlots: params, ReturnSlots: 1})
		sites[entry] = asm.entry(bind, leaf.SuccessorDigest, shape.LayoutDigest, bindings)
	}
	object.Code = asm.e.Buf
	wire, err := tobj.MarshalObject(object)
	if err != nil {
		return nil, fmt.Errorf("retained main: %w", err)
	}
	return &ActorRetainedMainOwnerCandidateV2{wire: wire, sites: sites,
		identityDigest: identity.DigestV2(), bindingDigest: bindings.DigestV2()}, nil
}

// Validation compares the complete source construction. It does not approve a
// placed/patched image. The linker-owned adapter separately closes real entry,
// getter E8, protected coordinator role and exact same-image Data placements.
func ValidateActorRetainedMainOwnerCandidateV2(candidate *ActorRetainedMainOwnerCandidateV2,
	identity *runtimeabi.ActorTaskMemoryIdentityCatalogV2,
	bindings *runtimeabi.MemoryActorChildBindingCatalogV2) error {
	if candidate == nil {
		return fmt.Errorf("retained main: candidate absent")
	}
	want, err := BuildActorRetainedMainOwnerCandidateV2(identity, bindings)
	if err != nil {
		return err
	}
	if !bytes.Equal(candidate.wire, want.wire) || candidate.sites != want.sites ||
		candidate.identityDigest != want.identityDigest || candidate.bindingDigest != want.bindingDigest {
		return fmt.Errorf("retained main: closed constructor differs")
	}
	return nil
}

func actorRetainedVerifyCatalogsV2(identity *runtimeabi.ActorTaskMemoryIdentityCatalogV2,
	bindings *runtimeabi.MemoryActorChildBindingCatalogV2) error {
	if err := identity.VerifyV2(); err != nil {
		return err
	}
	if err := bindings.VerifyV2(); err != nil {
		return err
	}
	for kind := runtimeabi.MemoryActorChildKindV1(1); kind <= 6; kind++ {
		binding, ok := bindings.BindingV2(kind)
		if !ok || binding.IdentityCatalogDigest != identity.DigestV2() ||
			binding.Source.SuccessorDigest == ([32]byte{}) {
			return fmt.Errorf("retained main: child %d catalog differs", kind)
		}
	}
	return nil
}

// Register numbers use the x64 encoding. Helpers always use full-width loads,
// comparisons and stores, except explicitly frozen u32 identity/ABI fields.
const (
	arRAXV2 = 0
	arRCXV2 = 1
	arRDXV2 = 2
	arRBXV2 = 3
	arRSPV2 = 4
	arRBPV2 = 5
	arRSIV2 = 6
	arRDIV2 = 7
	arR8V2  = 8
	arR9V2  = 9
	arR10V2 = 10
	arR11V2 = 11
	arR12V2 = 12
	arR13V2 = 13
	arR14V2 = 14
	arR15V2 = 15
)

type actorRetainedAssemblerV2 struct {
	e       *x64.Emitter
	object  *tobj.Object
	invalid []int
	trap    []int
}

func (a *actorRetainedAssemblerV2) u32(value uint32) {
	var raw [4]byte
	binary.LittleEndian.PutUint32(raw[:], value)
	a.e.Emit(raw[:]...)
}
func (a *actorRetainedAssemblerV2) mem(op byte, reg, base int, disp int32, wide bool) {
	rex := byte(0x40)
	if wide {
		rex |= 8
	}
	if reg >= 8 {
		rex |= 4
	}
	if base >= 8 {
		rex |= 1
	}
	if rex != 0x40 {
		a.e.Emit(rex)
	}
	a.e.Emit(op, byte(0x80|((reg&7)<<3)|(base&7)))
	if base&7 == 4 {
		a.e.Emit(0x24)
	}
	a.u32(uint32(disp))
}
func (a *actorRetainedAssemblerV2) load(reg, base int, disp int32) {
	a.mem(0x8b, reg, base, disp, true)
}
func (a *actorRetainedAssemblerV2) store(base int, disp int32, reg int) {
	a.mem(0x89, reg, base, disp, true)
}

func (a *actorRetainedAssemblerV2) lea(
	reg, base int,
	disp int32,
) {
	a.mem(0x8d, reg, base, disp, true)
}
func (a *actorRetainedAssemblerV2) rr(op byte, dst, src int) {
	rex := byte(0x48)
	if src >= 8 {
		rex |= 4
	}
	if dst >= 8 {
		rex |= 1
	}
	a.e.Emit(rex, op, byte(0xc0|((src&7)<<3)|(dst&7)))
}
func (a *actorRetainedAssemblerV2) mov(dst, src int) { a.rr(0x89, dst, src) }
func (a *actorRetainedAssemblerV2) cmp(lhs, rhs int) { a.rr(0x39, lhs, rhs) }
func (a *actorRetainedAssemblerV2) nonzero(reg int) {
	a.rr(0x85, reg, reg)
	a.invalid = append(a.invalid, a.e.JzRel32())
}
func (a *actorRetainedAssemblerV2) imm(reg int, value uint64) uint32 {
	rex := byte(0x48)
	if reg >= 8 {
		rex |= 1
	}
	a.e.Emit(rex, byte(0xb8|(reg&7)))
	at := uint32(len(a.e.Buf))
	var raw [8]byte
	binary.LittleEndian.PutUint64(raw[:], value)
	a.e.Emit(raw[:]...)
	return at
}
func (a *actorRetainedAssemblerV2) equal(lhs, rhs int) {
	a.cmp(lhs, rhs)
	a.invalid = append(a.invalid, a.e.JnzRel32())
}
func (a *actorRetainedAssemblerV2) word(base int, offset int32, value uint64) {
	a.load(arRAXV2, base, offset)
	a.imm(arRDXV2, value)
	a.equal(arRAXV2, arRDXV2)
}
func (a *actorRetainedAssemblerV2) same(base int, offset int32, other int, otherOffset int32) {
	a.load(arRAXV2, base, offset)
	a.load(arRDXV2, other, otherOffset)
	a.equal(arRAXV2, arRDXV2)
}
func (a *actorRetainedAssemblerV2) named(reg int, name string, addend uint32) {
	rex := byte(0x48)
	if reg >= 8 {
		rex |= 4
	}
	a.e.Emit(rex, 0x8d, byte(0x05|((reg&7)<<3)), 0, 0, 0, 0)
	a.object.Relocs = append(a.object.Relocs, tobj.Reloc{Kind: tobj.RelocDataDisp32,
		At: uint32(len(a.e.Buf) - 4), Name: name, Addend: addend})
}
func (a *actorRetainedAssemblerV2) aligned(reg int, mask uint32) {
	rex := byte(0x48)
	if reg >= 8 {
		rex |= 1
	}
	a.e.Emit(rex, 0xf7, byte(0xc0|(reg&7)))
	a.u32(mask)
	a.invalid = append(a.invalid, a.e.JnzRel32())
}
func (a *actorRetainedAssemblerV2) endChecked(reg int, bytes uint32) {
	a.mov(arRAXV2, reg)
	a.e.AddRaxImm32(int32(bytes))
	a.invalid = append(a.invalid, a.e.JbRel32())
}
func (a *actorRetainedAssemblerV2) digest(base int, offset int32, digest [32]byte) {
	for word := 0; word < 4; word++ {
		a.word(base, offset+int32(word*8), binary.LittleEndian.Uint64(digest[word*8:word*8+8]))
	}
}

func (a *actorRetainedAssemblerV2) entry(bind bool, integrated, physical [32]byte,
	bindings *runtimeabi.MemoryActorChildBindingCatalogV2) ActorRetainedMainEntrySiteV2 {
	a.invalid = nil
	a.trap = nil
	site := ActorRetainedMainEntrySiteV2{
		EntryOffset:      uint32(len(a.e.Buf)),
		GetterSymbol:     actorLifecycleWitnessGetterV3,
		GetterFrameDelta: ActorRetainedMainGetterFrameDeltaV2,
	}
	if bind {
		site.GetterSymbol = actorLifecycleAttachedBindWitnessGetterV3
	}
	// These gates precede every caller/frame/Data dereference. Expected RIP and
	// getter target are zero in the source object. Only the closed adapter can
	// bind them after authenticating the actual issued entry/RTM Code chain.
	site.ExpectedContinuationImmediate = a.imm(arR11V2, 0)
	a.nonzero(arR11V2)
	a.load(arRAXV2, arRSPV2, 0)
	a.equal(arRAXV2, arR11V2)
	a.incomingCallOrigin(site.EntryOffset)
	a.e.Emit(0x45, 0x31, 0xdb) // clear r11
	a.lea(arRAXV2, arRSPV2, 8)
	if !bind {
		a.equal(arRDIV2, arRAXV2)
	}
	a.aligned(arRAXV2, 63)
	preflight := append([]int(nil), a.invalid...)
	a.invalid = nil
	a.e.PushRbp()
	a.e.PushRbx()
	a.e.PushR12()
	a.e.PushR13()
	a.e.PushR14()
	a.e.Emit(0x48, 0x83, 0xec, 32, 0xfc)
	a.mov(arR12V2, arRAXV2)
	a.endChecked(arR12V2, 1152)
	// Decode the actual constructor-owned E8 before executing it. disp0 would
	// otherwise fall through into the instruction after CALL.
	site.ExpectedGetterImmediate = a.imm(arR11V2, 0)
	a.nonzero(arR11V2)
	a.e.Emit(0x4c, 0x8d, 0x15, 0, 0, 0, 0)
	returnLea := len(a.e.Buf) - 4
	a.e.Emit(0x49, 0x63, 0x42, 0xfc) // movsxd rax,dword [r10-4]
	a.rr(0x01, arRAXV2, arR10V2)
	a.equal(arRAXV2, arR11V2)
	a.e.Emit(0x45, 0x31, 0xdb)
	site.GetterCallDisplacement = uint32(a.e.CallRel32())
	_ = x64.PatchRel32(a.e.Buf, returnLea, int(site.GetterCallDisplacement)+4)
	a.nonzero(arRAXV2)
	a.named(arRDXV2, actorLifecycleWitnessDataV3, 0)
	a.equal(arRAXV2, arRDXV2)
	a.mov(arRBPV2, arRAXV2)
	a.aligned(arRBPV2, 63)
	a.word(arRBPV2, 0, 2)
	// An incoming-bound/getter-unbound object must refuse before touching its
	// unresolved own Data. The getter gate and actual call precede this lookup.
	a.named(arRBXV2, ActorRetainedMainSourceSymbolV2, 0)
	a.aligned(arRBXV2, 63)
	if bind {
		a.word(arRBXV2, 0, ActorRetainedMainCapturedV2)
		a.load(arRAXV2, arRBXV2, 8)
		a.equal(arRAXV2, arR12V2)
	}
	a.load(arRAXV2, arRBPV2, 40)
	a.equal(arRAXV2, arR12V2)
	a.same(arRBPV2, 48, arR12V2, 0)
	a.same(arRBPV2, 56, arR12V2, 8)
	for off := int32(72); off < 128; off += 8 {
		a.word(arRBPV2, off, 0)
	}
	a.load(arRAXV2, arRBPV2, 8)
	a.nonzero(arRAXV2)
	a.mov(arRDXV2, arRAXV2)
	a.e.Emit(0x48, 0x81, 0xe2, 0xff, 0xff, 0, 0)
	a.imm(arRAXV2, 3)
	a.equal(arRDXV2, arRAXV2)
	a.load(arRAXV2, arRBPV2, 8)
	a.e.Emit(0x48, 0xc1, 0xe8, 16)
	a.nonzero(arRAXV2)
	a.load(arRAXV2, arRBPV2, 16)
	a.nonzero(arRAXV2)
	a.mem(0x8b, arRAXV2, arRBPV2, 28, false)
	a.imm(arRDXV2, 2)
	a.equal(arRAXV2, arRDXV2)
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
	a.e.MovEdiImm32(0x1003)
	a.lea(arRSIV2, arRSPV2, 16)
	a.e.MovEaxImm32(158)
	a.e.Syscall()
	a.wordRegZero(arRAXV2)
	if bind {
		a.same(arRSPV2, 16, arR12V2, 40)
		a.load(arRAXV2, arR12V2, 40)
		a.nonzero(arRAXV2)
	} else {
		a.same(arRSPV2, 16, arR12V2, 24)
		a.word(arR12V2, 40, 0)
		a.wordRegZero(arR15V2)
	}
	// Kernel COLD and exact native RuntimeGlobal. Main binding/local addresses
	// derive from that Data origin; no caller addresses enter the source.
	a.named(arR10V2, executionKernelRuntimeGlobalSymbolV1, 0)
	a.sameRegFrame(arR10V2, 568)
	a.endChecked(arR10V2, runtimeabi.KernelRuntimeGlobalBytesV1)
	a.word32(arR10V2, 0, 0)
	a.word(arR10V2, 144, 15)
	a.store(arRSPV2, 0, arR10V2)
	a.lea(arR8V2, arR10V2, runtimeabi.KernelRuntimeGlobalWorkerBindingArenaOffsetV1)
	a.lea(arR9V2, arR10V2, runtimeabi.KernelRuntimeGlobalWorkerLocalArenaOffsetV1)
	a.load(arRAXV2, arR12V2, 128)
	a.equal(arRAXV2, arR8V2)
	a.load(arRAXV2, arR12V2, 136)
	a.equal(arRAXV2, arR9V2)
	a.load(arRAXV2, arR12V2, 144)
	a.equal(arRAXV2, arR10V2)
	bindingState := uint32(runtimeabi.WorkerBindingReservedV1)
	if bind {
		bindingState = uint32(runtimeabi.WorkerBindingReadyV1)
	}
	for _, row := range []struct {
		base  int
		off   int32
		value uint32
	}{
		{arR8V2, 0, 1}, {arR8V2, 4, 192}, {
			arR8V2,
			8,
			bindingState,
		}, {arR8V2, 12, 1}, {arR9V2, 76, 1}, {arR9V2, 80, 192},
	} {
		a.word32(row.base, row.off, row.value)
	}
	a.word(arR8V2, 24, 1)
	a.same(arR8V2, 32, arRBPV2, 32)
	a.load(arRAXV2, arR8V2, 56)
	a.equal(arRAXV2, arR9V2)
	a.load(arRAXV2, arR9V2, 0)
	a.equal(arRAXV2, arR9V2)
	a.load(arRAXV2, arR9V2, 8)
	a.equal(arRAXV2, arR10V2)
	a.load(arRAXV2, arR9V2, 16)
	a.equal(arRAXV2, arR8V2)
	a.word(arR9V2, 24, 1)
	if bind {
		a.attachedMain(arR12V2, arR10V2, arR8V2, arR9V2)
	}
	a.load(arRAXV2, arR12V2, 552)
	a.nonzero(arRAXV2)
	a.aligned(arRAXV2, 4095)
	a.store(arRSPV2, 8, arRAXV2)
	a.endChecked(arRAXV2, 8192)
	a.load(arR11V2, arRSPV2, 8)
	a.same(arR10V2, 48, arRSPV2, 8)
	a.word(arR10V2, 56, 8192)
	a.word(arR10V2, 64, 1)
	a.same(arR9V2, 176, arRSPV2, 8)
	a.word(arR11V2, 0, 1)
	a.word(arR11V2, 8, 1)
	a.same(arR11V2, 32, arR12V2, 560)
	a.word(arR11V2, 24, 2_097_152)
	a.word(arR11V2, 40, 0)
	a.word(arR11V2, 48, 1)
	a.word(arR11V2, 56, 3)
	a.same(arR9V2, 184, arR11V2, 48)
	// The new bridge source must agree with live Runtime row2 and the approved
	// IntegratedV2 leaf. Its processpair agrees with actual entry/witness.
	a.named(arR10V2, actorRuntimeEntrySourceV3, 0)
	a.word(arR10V2, 0, 2)
	a.same(arR10V2, 32, arR12V2, 600)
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
	a.same(arR10V2, 64, arR12V2, 0)
	a.same(arR10V2, 72, arR12V2, 8)
	a.load(arRAXV2, arR10V2, 8)
	a.nonzero(arRAXV2)
	a.aligned(arRAXV2, 4095)
	a.endChecked(arRAXV2, 3_670_016)
	a.word(arR10V2, 16, 3_670_016)
	a.word(arR10V2, 24, 1)
	a.digest(arR10V2, 80, physical)
	a.word(arR10V2, 112, 0)
	a.word(arR10V2, 120, 0)
	if bind {
		// Compare every retained header field to independently re-derived native
		// state. A writable publication snapshot cannot replace these checks.
		a.same(arRBXV2, 16, arRSPV2, 0)
		a.load(arRAXV2, arRBXV2, 24)
		a.equal(arRAXV2, arR8V2)
		a.load(arRAXV2, arRBXV2, 32)
		a.equal(arRAXV2, arR9V2)
		a.load(arRAXV2, arRBXV2, 40)
		a.equal(arRAXV2, arRBPV2)
		for _, field := range []struct{ to, from int32 }{{48, 8}, {56, 16}} {
			a.same(arRBXV2, field.to, arRBPV2, field.from)
		}
		a.load(arRAXV2, arRBXV2, 64)
		a.equal(arRAXV2, arR13V2)
		a.load(arRAXV2, arRBXV2, 72)
		a.equal(arRAXV2, arR14V2)
		a.same(arRBXV2, 80, arR12V2, 0)
		a.same(arRBXV2, 88, arR12V2, 8)
		a.same(arRBXV2, 96, arRSPV2, 8)
		a.load(arR11V2, arRSPV2, 8)
		a.same(arRBXV2, 104, arR11V2, 0)
		a.same(arRBXV2, 112, arR11V2, 48)
		a.load(arRAXV2, arRSPV2, 24)
		a.mov(arRDXV2, arRAXV2)
		a.e.Emit(0x48, 0xc1, 0xe2, 32)
		a.rr(0x09, arRAXV2, arRDXV2)
		a.load(arRDXV2, arRBXV2, 120)
		a.equal(arRAXV2, arRDXV2)
		site.PublicationFrom = 3
		site.PublicationTo = ActorRetainedMainChildrenBoundV2
		site.PublicationValueImmediate, site.PublicationCompareExchangeOffset = a.children(
			bindings,
			integrated,
		)
	} else {
		// Scan the entire owned record before the single publication claim.
		a.mov(arRDIV2, arRBXV2)
		a.e.MovEcxImm32(ActorRetainedMainSourceBytesV2 / 8)
		a.e.XorEaxEax()
		a.e.Emit(0xf3, 0x48, 0xaf)
		a.invalid = append(a.invalid, a.e.JnzRel32())
		a.claim(0, 1)
		a.store(arRBXV2, 8, arR12V2)
		a.load(arRAXV2, arRSPV2, 0)
		a.store(arRBXV2, 16, arRAXV2)
		a.store(arRBXV2, 24, arR8V2)
		a.store(arRBXV2, 32, arR9V2)
		a.store(arRBXV2, 40, arRBPV2)
		for _, field := range []struct{ to, from int32 }{{48, 8}, {56, 16}} {
			a.load(arRAXV2, arRBPV2, field.from)
			a.store(arRBXV2, field.to, arRAXV2)
		}
		a.store(arRBXV2, 64, arR13V2)
		a.store(arRBXV2, 72, arR14V2)
		for _, field := range []struct{ to, from int32 }{{80, 0}, {88, 8}} {
			a.load(arRAXV2, arR12V2, field.from)
			a.store(arRBXV2, field.to, arRAXV2)
		}
		a.load(arR11V2, arRSPV2, 8)
		a.store(arRBXV2, 96, arR11V2)
		for _, field := range []struct{ to, from int32 }{{104, 0}, {112, 48}} {
			a.load(arRAXV2, arR11V2, field.from)
			a.store(arRBXV2, field.to, arRAXV2)
		}
		a.load(arRAXV2, arRSPV2, 24)
		a.mov(arRDXV2, arRAXV2)
		a.e.Emit(0x48, 0xc1, 0xe2, 32)
		a.rr(0x09, arRAXV2, arRDXV2)
		a.store(arRBXV2, 120, arRAXV2)
		site.PublicationFrom = 1
		site.PublicationTo = ActorRetainedMainCapturedV2
		site.PublicationValueImmediate, site.PublicationCompareExchangeOffset = a.publish(
			1,
			ActorRetainedMainCapturedV2,
		)
	}
	a.e.XorEaxEax()
	success := a.e.JmpRel32()
	failure := len(a.e.Buf)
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
	preFailure := len(a.e.Buf)
	a.e.MovEaxImm32(uint32(runtimeabi.ExecStatusInvalidStateV1))
	a.e.Ret()
	// Refuse corrupted partial state through the intact normal stack/SHSTK.
	// The actual entry must test this status and fail the whole process.
	corruptFailure := len(a.e.Buf)
	site.CorruptionReturnOffset = uint32(corruptFailure)
	a.e.MovEaxImm32(uint32(runtimeabi.ExecStatusBusyV1))
	corruptReturn := a.e.JmpRel32()
	for _, at := range a.invalid {
		_ = x64.PatchRel32(a.e.Buf, at, failure)
	}
	for _, at := range preflight {
		_ = x64.PatchRel32(a.e.Buf, at, preFailure)
	}
	for _, at := range a.trap {
		_ = x64.PatchRel32(a.e.Buf, at, corruptFailure)
	}
	_ = x64.PatchRel32(a.e.Buf, corruptReturn, returnAt)
	_ = x64.PatchRel32(a.e.Buf, success, returnAt)
	return site
}

func (a *actorRetainedAssemblerV2) wordRegZero(reg int) {
	a.rr(0x85, reg, reg)
	a.invalid = append(a.invalid, a.e.JnzRel32())
}
func (a *actorRetainedAssemblerV2) loadFS(reg int, offset uint32) {
	rex := byte(0x48)
	if reg >= 8 {
		rex |= 4
	}
	a.e.Emit(0x64, rex, 0x8b, byte(0x04|((reg&7)<<3)), 0x25)
	a.u32(offset)
}

// The frame is reached only through a real entry CALL chain. The Global,
// binding and local registers are exact constructor-derived Data origins.
// This checks opaque Memory fields without reading its control at FS:56.
func (a *actorRetainedAssemblerV2) attachedMain(frame, global, binding, local int) {
	a.load(arRAXV2, frame, 40)
	a.nonzero(arRAXV2)
	a.load(arRDXV2, arRSPV2, 16)
	a.equal(arRAXV2, arRDXV2)
	a.equal(arR15V2, local)
	a.loadFS(arRAXV2, 0)
	a.load(arRDXV2, frame, 40)
	a.equal(arRAXV2, arRDXV2)
	a.loadFS(arRAXV2, 16)
	a.imm(arRDXV2, 1)
	a.equal(arRAXV2, arRDXV2)
	a.loadFS(arRAXV2, 24)
	a.load(arRDXV2, frame, 0)
	a.equal(arRAXV2, arRDXV2)
	a.loadFS(arRAXV2, 32)
	a.equal(arRAXV2, local)
	a.load(arRAXV2, binding, 40)
	a.nonzero(arRAXV2)
	a.load(arRDXV2, frame, 40)
	a.equal(arRAXV2, arRDXV2)
	a.word32(binding, 8, uint32(runtimeabi.WorkerBindingReadyV1))
	a.word(binding, 16, 0)
	a.word(binding, 24, 1)
	a.word(binding, 72, 1)
	a.word(binding, 184, 0)
	a.load(arRAXV2, binding, 56)
	a.equal(arRAXV2, local)
	a.same(binding, 64, frame, 0)
	a.same(local, 88, frame, 0)
	a.load(arRAXV2, local, 0)
	a.equal(arRAXV2, local)
	a.load(arRAXV2, local, 8)
	a.equal(arRAXV2, global)
	a.load(arRAXV2, local, 16)
	a.equal(arRAXV2, binding)
	a.word(local, 24, 1)
	a.word32(local, 84, 0)
	a.loadFS(arRAXV2, 8)
	a.nonzero(arRAXV2)
	a.load(arRDXV2, binding, 48)
	a.equal(arRAXV2, arRDXV2)
	a.load(arRDXV2, local, 56)
	a.equal(arRAXV2, arRDXV2)
	a.loadFS(arRAXV2, 368)
	a.nonzero(arRAXV2)
	a.load(arRDXV2, binding, 176)
	a.equal(arRAXV2, arRDXV2)
	a.word32(binding, 8, uint32(runtimeabi.WorkerBindingReadyV1))
}
func (a *actorRetainedAssemblerV2) incomingCallOrigin(entry uint32) {
	// RAX is the actual saved return. Both its exact bound origin and the
	// preceding RX E8 must identify this emitted entry, before frame access.
	a.e.Emit(0x80, 0x78, 0xfb, 0xe8)
	a.invalid = append(a.invalid, a.e.JnzRel32())
	a.e.Emit(0x48, 0x63, 0x50, 0xfc)
	a.rr(0x01, arRDXV2, arRAXV2)
	a.e.Emit(0x48, 0x8d, 0x0d, 0, 0, 0, 0)
	own := len(a.e.Buf) - 4
	_ = x64.PatchRel32(a.e.Buf, own, int(entry))
	a.equal(arRDXV2, arRCXV2)
}
func (a *actorRetainedAssemblerV2) sameRegFrame(reg int, offset int32) {
	a.load(arRAXV2, arR12V2, offset)
	a.equal(arRAXV2, reg)
}
func (a *actorRetainedAssemblerV2) word32(base int, offset int32, value uint32) {
	a.mem(0x8b, arRAXV2, base, offset, false)
	a.imm(arRDXV2, uint64(value))
	a.equal(arRAXV2, arRDXV2)
}
func (a *actorRetainedAssemblerV2) claim(from, to uint64) {
	a.imm(arRAXV2, from)
	a.imm(arRCXV2, to)
	a.e.Emit(0xf0, 0x48, 0x0f, 0xb1, 0x0b)
	a.invalid = append(a.invalid, a.e.JnzRel32())
}
func (a *actorRetainedAssemblerV2) publish(from, to uint64) (uint32, uint32) {
	// A changed phase must not publish a new phase before refusing. Compare
	// and exchange the whole word conditionally; its old value is never masked.
	a.imm(arRAXV2, from)
	immediate := a.imm(arRCXV2, to)
	exchange := uint32(len(a.e.Buf))
	a.e.Emit(0xf0, 0x48, 0x0f, 0xb1, 0x0b)
	a.trap = append(a.trap, a.e.JnzRel32())
	return immediate, exchange
}

func (a *actorRetainedAssemblerV2) children(
	bindings *runtimeabi.MemoryActorChildBindingCatalogV2,
	integrated [32]byte,
) (uint32, uint32) {
	a.committedChildrenCoordinator(integrated)
	for kind := runtimeabi.MemoryActorChildKindV1(1); kind <= 6; kind++ {
		binding, _ := bindings.BindingV2(kind)
		descriptor := binding.ParentDescriptor
		a.named(arR10V2, fmt.Sprintf("__rtm_actor_child_source_%02d_v3", kind), 0)
		a.initializedChildSource(arR10V2, kind, bindings)
		// Fixed output ranges must be distinct. This is an additional check;
		// the Memory-owned rows remain the allocation authority.
		for earlier := runtimeabi.MemoryActorChildKindV1(1); earlier < kind; earlier++ {
			prior, _ := bindings.BindingV2(earlier)
			a.named(arR11V2, fmt.Sprintf("__rtm_actor_child_source_%02d_v3", earlier), 0)
			a.load(arRAXV2, arR10V2, 0)
			a.load(arRDXV2, arR11V2, 0)
			a.cmp(arRAXV2, arRDXV2)
			below := a.e.JbRel32()
			a.mov(arRAXV2, arRDXV2)
			a.e.AddRaxImm32(int32(prior.ParentDescriptor.Extent))
			a.load(arRDXV2, arR10V2, 0)
			a.cmp(arRDXV2, arRAXV2)
			a.invalid = append(a.invalid, a.e.JbRel32())
			done := a.e.JmpRel32()
			belowAt := len(a.e.Buf)
			a.load(arRAXV2, arR10V2, 0)
			a.e.AddRaxImm32(int32(descriptor.Extent))
			a.load(arRDXV2, arR11V2, 0)
			a.cmp(arRDXV2, arRAXV2)
			a.invalid = append(a.invalid, a.e.JbRel32())
			_ = x64.PatchRel32(a.e.Buf, below, belowAt)
			_ = x64.PatchRel32(a.e.Buf, done, len(a.e.Buf))
		}
	}
	// All child source copies are virgin until the authenticated whole-set claim.
	a.lea(arRDIV2, arRBXV2, 128)
	a.e.MovEcxImm32(768 / 8)
	a.e.XorEaxEax()
	a.e.Emit(0xf3, 0x48, 0xaf)
	a.invalid = append(a.invalid, a.e.JnzRel32())
	a.claim(ActorRetainedMainCapturedV2, 3)
	for kind := 1; kind <= 6; kind++ {
		a.named(arRSIV2, fmt.Sprintf("__rtm_actor_child_source_%02d_v3", kind), 0)
		a.lea(arRDIV2, arRBXV2, int32(128+(kind-1)*128))
		a.e.MovEcxImm32(16)
		a.e.Emit(0xf3, 0x48, 0xa5)
	}
	// A phase-only recheck cannot authenticate a copied RW tuple. On x86-64,
	// ordinary aligned loads have acquire order. Revalidate every full copied
	// tuple, compare all128 bytes against its exact live source, then reread its
	// live control. Recheck the full coordinator and live Runtime after the last
	// comparison. This remains a pre-admission snapshot, not an immutable seal.
	for kind := runtimeabi.MemoryActorChildKindV1(1); kind <= 6; kind++ {
		a.lea(arR10V2, arRBXV2, int32(128+(int(kind)-1)*128))
		a.initializedChildSource(arR10V2, kind, bindings)
		a.named(arR11V2, fmt.Sprintf("__rtm_actor_child_source_%02d_v3", kind), 0)
		a.word(arR11V2, 64, 3)
		for off := int32(0); off < 128; off += 8 {
			a.same(arR10V2, off, arR11V2, off)
		}
		a.word(arR11V2, 64, 3)
	}
	a.committedChildrenCoordinator(integrated)
	a.word(arR13V2, 128, (2<<32)|2)
	a.load(arRAXV2, arR13V2, 136)
	a.equal(arRAXV2, arR14V2)
	a.digest(arR13V2, 160, integrated)
	for kind := 1; kind <= 6; kind++ {
		off := int32(128 + (kind-1)*128)
		a.same(arRBXV2, off+32, arR13V2, 144)
		a.same(arRBXV2, off+40, arR13V2, 152)
	}
	a.named(arR10V2, actorRuntimeEntrySourceV3, 0)
	a.word(arR10V2, 0, 2)
	a.load(arRAXV2, arR10V2, 32)
	a.equal(arRAXV2, arR13V2)
	a.same(arR10V2, 40, arR13V2, 136)
	a.same(arR10V2, 48, arR13V2, 144)
	a.same(arR10V2, 56, arR13V2, 152)
	a.word(arR13V2, 128, (2<<32)|2)
	return a.publish(3, ActorRetainedMainChildrenBoundV2)
}

func (a *actorRetainedAssemblerV2) committedChildrenCoordinator(integrated [32]byte) {
	a.named(arR10V2, actorChildrenCoordinatorSourceV3, 0)
	a.word(arR10V2, 0, 4)
	a.load(arRAXV2, arR10V2, 8)
	a.equal(arRAXV2, arR14V2)
	a.same(arR10V2, 16, arR13V2, 144)
	a.same(arR10V2, 24, arR13V2, 152)
	a.digest(arR10V2, 32, integrated)
	a.word(arR10V2, 0, 4)
}

func (a *actorRetainedAssemblerV2) initializedChildSource(
	base int,
	kind runtimeabi.MemoryActorChildKindV1,
	bindings *runtimeabi.MemoryActorChildBindingCatalogV2,
) {
	binding, _ := bindings.BindingV2(kind)
	descriptor := binding.ParentDescriptor
	a.word(base, 64, 3)
	a.word(base, 8, descriptor.Extent)
	a.load(arRAXV2, base, 0)
	a.nonzero(arRAXV2)
	a.aligned(arRAXV2, 4095)
	a.endChecked(arRAXV2, uint32(descriptor.Extent))
	generation := (uint64(1) << 32) | uint64(kind)
	a.word(base, 16, generation)
	a.word(base, 24, (generation<<3)|uint64(kind))
	a.same(base, 32, arR13V2, 144)
	a.same(base, 40, arR13V2, 152)
	a.word32(base, 48, uint32(kind))
	a.word32(base, 52, descriptor.GroupRank)
	a.word32(base, 56, descriptor.EntryKind)
	a.word32(base, 60, 0)
	a.load(arRAXV2, base, 72)
	a.equal(arRAXV2, arR14V2)
	a.digest(base, 80, binding.Source.SuccessorDigest)
	a.word(base, 112, 0)
	a.word(base, 120, 0)
	a.word(base, 64, 3)
}
