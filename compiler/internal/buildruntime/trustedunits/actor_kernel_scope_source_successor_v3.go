package trustedunits

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"fmt"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

const (
	ActorKernelScopeSourceCreateSymbolV3     = "__rtm_actor_child_source_create_05_v3"
	ActorKernelScopeSourceInitializeSymbolV3 = "__rtm_actor_child_source_initialize_05_v3"
	ActorKernelScopeSourceDataSymbolV3       = "__rtm_actor_child_source_05_v3"
	ActorKernelScopeSourceCreateReturnV3     = "__rtm_actor_child_create_return_05_v3"
	ActorKernelScopeSourceMarkReturnV3       = "__rtm_actor_child_mark_return_05_v3"

	actorKernelScopeSourceCreateCallerV3     = "__rtm_actor_source_create_return_05_v3"
	actorKernelScopeSourceInitializeCallerV3 = "__rtm_actor_source_initialize_return_05_v3"
	actorKernelScopeSourceBridgeDataV3       = "__rtm_actor_runtime_entry_source_v3"
	actorKernelScopeSourceCoordinatorDataV3  = "__rtm_actor_children_coordinator_source_v3"
	actorKernelScopeSourceMemoryCreateV3     = "__rtm_actor_child_create_v2"
	actorKernelScopeSourceMemoryMarkV3       = "__rtm_actor_child_mark_initialized_v2"
	actorKernelScopeSourceRowsV3             = 33_024
	actorKernelScopeSourceRowBytesV3         = 64
	actorKernelScopeSourceInitialControlV3   = uint64(1) << 16
)

type actorKernelScopeSourceIdentityV3 struct {
	parent       runtimeabi.MemoryActorChildDescriptorV1
	sourceLayout [32]byte
	runtime      [32]byte
}

// BuildActorKernelScopeSourceSuccessorV3 emits the unselected kind-5 source.
// Its two entries take no tuple or generation from a caller. The coordinator
// first creates all six real Memory mappings, then invokes each initializer.
// This initializer scans every virgin byte, initializes every FREE control,
// and rechecks every row before it calls Memory mark-initialized.
//
// The source requires the genuine IntegratedV2 bridge and coordinator. The
// fixed incoming E8 edges, source Data, Memory service, provider, placement and
// syscall authority must be closed by the canonical native image constructor.
// This object grants no runtime selection or terminal authority. V2 is unchanged.
func BuildActorKernelScopeSourceSuccessorV3(
	identity *runtimeabi.ActorTaskMemoryIdentityCatalogV2,
	bindings *runtimeabi.MemoryActorChildBindingCatalogV2,
) (*tobj.Object, error) {
	witness, err := actorKernelScopeSourceIdentityForV3(identity, bindings)
	if err != nil {
		return nil, err
	}
	shape, ok := runtimeabi.MemoryTypedOwnerArenaDescriptorForClassV2(
		runtimeabi.MemoryTypedOwnerResolverActorTaskV2, 1,
	)
	if !ok || shape.ArenaBytes != 3_670_016 || shape.RowBytes != 896 ||
		shape.RowCount != 4096 || shape.LayoutDigest == ([32]byte{}) ||
		runtimeabi.MemoryTypedOwnerRuntimeMappingBytesV2 != 4096 ||
		runtimeabi.ActorChildSourceRecordBytesV2 != 128 ||
		runtimeabi.ActorChildSourceAlignmentV2 != 64 {
		return nil, fmt.Errorf("Actor Kernel scope source v3: closed source geometry changed")
	}
	// Keep the immutable parent profile. It cannot serialize or select the
	// successor identities. The closed native candidate owns their separate join.
	profile, err := tobj.NewObjectRequirementProfileV1("linux-x64",
		tobj.ObjectRequirementKernelMemrtV1|tobj.ObjectRequirementOwnerActorTaskV1)
	if err != nil {
		return nil, err
	}
	c := actorChildSourceCodeV2{e: &x64.Emitter{}}
	var symbols []tobj.Symbol
	create, err := emitActorKernelScopeSourceCreateV3(&c, shape, witness, &symbols)
	if err != nil {
		return nil, err
	}
	initialize, err := emitActorKernelScopeSourceInitializeV3(&c, shape, witness, &symbols)
	if err != nil {
		return nil, err
	}
	symbols = append(symbols,
		tobj.Symbol{Name: ActorKernelScopeSourceCreateSymbolV3, Section: tobj.SymbolSectionCodeV1,
			Offset: uint32(create), HasSignature: true, ReturnSlots: 1},
		tobj.Symbol{Name: ActorKernelScopeSourceInitializeSymbolV3, Section: tobj.SymbolSectionCodeV1,
			Offset: uint32(initialize), HasSignature: true, ReturnSlots: 1},
		tobj.Symbol{Name: ActorKernelScopeSourceDataSymbolV3, Section: tobj.SymbolSectionDataV1},
	)
	object := &tobj.Object{
		Target: "linux-x64", Module: "__tetra_actor_kernel_scope_source_successor_v3",
		CompilerVersion:    "tetra-actor-kernel-scope-source-successor-v3",
		RequirementProfile: &profile, Code: c.e.Buf,
		Data:    make([]byte, runtimeabi.ActorChildSourceRecordBytesV2),
		Symbols: symbols, Relocs: c.relocs,
	}
	if _, err := tobj.MarshalObject(object); err != nil {
		return nil, fmt.Errorf("Actor Kernel scope source v3 object: %w", err)
	}
	return object, nil
}

func actorKernelScopeSourceIdentityForV3(
	identity *runtimeabi.ActorTaskMemoryIdentityCatalogV2,
	bindings *runtimeabi.MemoryActorChildBindingCatalogV2,
) (actorKernelScopeSourceIdentityV3, error) {
	if err := identity.VerifyV2(); err != nil {
		return actorKernelScopeSourceIdentityV3{}, err
	}
	if err := bindings.VerifyV2(); err != nil {
		return actorKernelScopeSourceIdentityV3{}, err
	}
	binding, ok := bindings.BindingV2(runtimeabi.MemoryActorChildKernelScopeV1)
	if !ok || binding.IdentityCatalogDigest != identity.DigestV2() {
		return actorKernelScopeSourceIdentityV3{}, fmt.Errorf(
			"Actor Kernel scope source v3: binding/catalog join differs",
		)
	}
	frozen, ok := runtimeabi.MemoryActorChildDescriptorForKindV1(
		runtimeabi.MemoryActorChildKernelScopeV1,
	)
	if !ok || binding.ParentDescriptor != frozen || frozen.Kind != 5 ||
		frozen.GroupRank != 5 || frozen.EntryKind != 1 ||
		frozen.Extent != actorKernelScopeSourceRowsV3*actorKernelScopeSourceRowBytesV3 ||
		binding.Source.Source.ID != 0 || binding.Source.Source.Schema != "tetra.exec.contract.v1" ||
		binding.LayoutAliasRule != "authored-source" ||
		binding.TerminalIdentity != runtimeabi.ActorTaskMemoryTerminalKernelScopeV2 ||
		binding.Source.Source.AuthoredSHA256 != hex.EncodeToString(frozen.LayoutDigest[:]) ||
		binding.Source.Source.ParentSHA256 != hex.EncodeToString(binding.Source.SuccessorDigest[:]) ||
		binding.Source.SuccessorDigest != runtimeabi.ExecutionKernelCombinedDigestBytesV1() ||
		binding.Source.SuccessorPreimage != binding.Source.ParentPreimage ||
		binding.ProofScope != runtimeabi.ActorTaskMemoryIdentityProofScopeV2 {
		return actorKernelScopeSourceIdentityV3{}, fmt.Errorf(
			"Actor Kernel scope source v3: exact Kernel content projection differs",
		)
	}
	root, ok := identity.LeafV2(runtimeabi.ActorTaskMemoryIntegratedV2)
	terminal, terminalOK := identity.LeafV2(runtimeabi.ActorTaskMemoryTerminalKernelScopeV2)
	parentRoot, parentOK := runtimeabi.MemoryRuntimeOwnerContractDigestV2(3)
	if !ok || !terminalOK || !parentOK || root.SuccessorDigest == ([32]byte{}) ||
		root.SuccessorDigest == parentRoot ||
		binding.TerminalSuccessorDigest != terminal.SuccessorDigest {
		return actorKernelScopeSourceIdentityV3{}, fmt.Errorf(
			"Actor Kernel scope source v3: genuine successor identities are absent",
		)
	}
	return actorKernelScopeSourceIdentityV3{
		frozen,
		binding.Source.SuccessorDigest,
		root.SuccessorDigest,
	}, nil
}

// ValidateActorKernelScopeSourceSuccessorV3 replays the complete wire. Matching
// bytes alone do not establish an incoming native call or final mapped origin.
func ValidateActorKernelScopeSourceSuccessorV3(candidate *tobj.Object,
	identity *runtimeabi.ActorTaskMemoryIdentityCatalogV2,
	bindings *runtimeabi.MemoryActorChildBindingCatalogV2,
) error {
	if candidate == nil {
		return fmt.Errorf("Actor Kernel scope source v3 is absent")
	}
	want, err := BuildActorKernelScopeSourceSuccessorV3(identity, bindings)
	if err != nil {
		return err
	}
	actual, err := tobj.MarshalObject(candidate)
	if err != nil {
		return err
	}
	expected, err := tobj.MarshalObject(want)
	if err != nil {
		return err
	}
	if !bytes.Equal(actual, expected) {
		return fmt.Errorf("Actor Kernel scope source v3 differs from its complete constructor")
	}
	return nil
}

func actorKernelScopeSourcePrologueV3(e *x64.Emitter) {
	// Five pushes align each SysV CALL and preserve every register owned here.
	e.PushRbp()
	e.PushRbx()
	e.PushR12()
	e.PushR13()
	e.PushR14()
	e.Emit(0xfc)
}

func actorKernelScopeSourceReturnV3(e *x64.Emitter) {
	e.PopR14()
	e.PopR13()
	e.PopR12()
	e.PopRbx()
	e.PopRbp()
	e.Ret()
}

func actorKernelScopeSourceNamedLEAV3(c *actorChildSourceCodeV2, prefix []byte,
	kind tobj.RelocKind, name string,
) {
	c.e.Emit(prefix...)
	c.e.Emit(0, 0, 0, 0)
	c.relocs = append(c.relocs, tobj.Reloc{Kind: kind, At: uint32(len(c.e.Buf) - 4), Name: name})
}

func actorKernelScopeSourceCallerV3(c *actorChildSourceCodeV2, caller, entry string) []int {
	e := c.e
	var bad []int
	// The original return is below the five preserved registers. Require the
	// exact coordinator continuation and its actual E8 target, not its name.
	e.Emit(0x4c, 0x8b, 0x54, 0x24, 40) // mov r10,[rsp+40]
	actorKernelScopeSourceNamedLEAV3(c, []byte{0x4c, 0x8d, 0x1d}, tobj.RelocFuncAddrDisp32, caller)
	e.Emit(0x4d, 0x39, 0xda) // cmp r10,r11
	bad = append(bad, e.JnzRel32())
	e.Emit(0x41, 0x80, 0x7a, 0xfb, 0xe8) // cmp byte [r10-5],E8
	bad = append(bad, e.JnzRel32())
	e.Emit(0x49, 0x63, 0x42, 0xfc) // movsxd rax,dword [r10-4]
	e.Emit(0x4c, 0x01, 0xd0)       // add rax,r10
	actorKernelScopeSourceNamedLEAV3(c, []byte{0x4c, 0x8d, 0x1d}, tobj.RelocFuncAddrDisp32, entry)
	e.Emit(0x4c, 0x39, 0xd8) // cmp rax,r11
	bad = append(bad, e.JnzRel32())
	return bad
}

func actorKernelScopeSourceContextV3(c *actorChildSourceCodeV2,
	shape runtimeabi.MemoryTypedOwnerArenaDescriptorV2,
	witness actorKernelScopeSourceIdentityV3, phase uint64,
) ([]int, error) {
	e := c.e
	// Each pass authenticates the actual unchanged incoming source E8 before
	// deriving its retained frame or reading attached-main context. Phase is a
	// constructor constant; it is never supplied by native caller metadata.
	var caller, entry string
	switch phase {
	case 1:
		caller, entry = actorKernelScopeSourceCreateCallerV3, ActorKernelScopeSourceCreateSymbolV3
	case 2:
		caller, entry = actorKernelScopeSourceInitializeCallerV3, ActorKernelScopeSourceInitializeSymbolV3
	default:
		return nil, fmt.Errorf("Actor Kernel scope source v3: source phase is not create or initialize")
	}
	bad := actorKernelScopeSourceCallerV3(c, caller, entry)
	attached, err := EmitActorChildAttachedMainGuardV3(e)
	if err != nil {
		return nil, err
	}
	c.relocs = append(c.relocs, attached.Relocations...)
	bad = append(bad, attached.RefusalBranches...)
	actorKernelScopeSourceNamedLEAV3(c, []byte{0x48, 0x8d, 0x1d}, tobj.RelocDataDisp32,
		ActorKernelScopeSourceDataSymbolV3)
	actorKernelScopeSourceNamedLEAV3(c, []byte{0x4c, 0x8d, 0x25}, tobj.RelocDataDisp32,
		actorKernelScopeSourceBridgeDataV3)
	actorKernelScopeSourceNamedLEAV3(c, []byte{0x4c, 0x8d, 0x35}, tobj.RelocDataDisp32,
		actorKernelScopeSourceCoordinatorDataV3)
	for _, instruction := range [][]byte{
		{0x48, 0x85, 0xdb}, {0x4d, 0x85, 0xe4}, {0x4d, 0x85, 0xf6},
	} {
		e.Emit(instruction...)
		bad = append(bad, e.JzRel32())
	}
	for _, instruction := range [][]byte{
		{0x48, 0xf7, 0xc3, 0x3f, 0, 0, 0},
		{0x49, 0xf7, 0xc4, 0x3f, 0, 0, 0},
		{0x49, 0xf7, 0xc6, 0x3f, 0, 0, 0},
	} {
		e.Emit(instruction...)
		bad = append(bad, e.JnzRel32())
	}
	e.Emit(0x48, 0x89, 0xd8)
	e.AddRaxImm32(runtimeabi.ActorChildSourceRecordBytesV2)
	bad = append(bad, e.JbRel32())
	for _, other := range []struct {
		instruction []byte
		bytes       int32
	}{
		{[]byte{0x4c, 0x89, 0xe0}, actorRuntimeEntrySourceBytesV2},
		{[]byte{0x4c, 0x89, 0xf0}, 64},
	} {
		e.Emit(other.instruction...)
		separate, err := actorChildSourceSeparateOwnV2(e, other.bytes)
		if err != nil {
			return nil, err
		}
		bad = append(bad, separate...)
	}
	for _, field := range []struct {
		offset int32
		value  uint64
	}{
		{0, 2}, {16, uint64(shape.ArenaBytes)},
	} {
		c.bridgeWordV2(field.offset)
		e.MovRdxImm64(field.value)
		e.CmpRaxRdx()
		bad = append(bad, e.JnzRel32())
	}
	for _, offset := range []int32{24, 40, 48, 56, 64, 72} {
		c.bridgeWordV2(offset)
		e.TestRaxRax()
		bad = append(bad, e.JzRel32())
	}
	c.bridgeWordV2(40)
	e.MovRdxImm64(^uint64(0))
	e.CmpRaxRdx()
	bad = append(bad, e.JzRel32())
	for word := 0; word < 4; word++ {
		c.bridgeWordV2(int32(80 + 8*word))
		e.MovRdxImm64(binary.LittleEndian.Uint64(shape.LayoutDigest[8*word:]))
		e.CmpRaxRdx()
		bad = append(bad, e.JnzRel32())
	}
	for _, offset := range []int32{112, 120} {
		c.bridgeWordV2(offset)
		e.TestRaxRax()
		bad = append(bad, e.JnzRel32())
	}
	for _, mapping := range []struct{ offset, bytes int32 }{
		{8, int32(shape.ArenaBytes)}, {32, runtimeabi.MemoryTypedOwnerRuntimeMappingBytesV2},
	} {
		c.bridgeWordV2(mapping.offset)
		e.TestRaxRax()
		bad = append(bad, e.JzRel32())
		e.Emit(0x48, 0xa9, 0xff, 0x0f, 0, 0)
		bad = append(bad, e.JnzRel32())
		separate, err := actorChildSourceSeparateOwnV2(e, mapping.bytes)
		if err != nil {
			return nil, err
		}
		bad = append(bad, separate...)
	}
	c.bridgeWordV2(32)
	e.AddRaxImm32(128)
	bad = append(bad, e.JbRel32())
	e.Emit(0x48, 0x89, 0xc5) // rbp: actual Runtime handle-3 row
	e.Emit(0x48, 0x89, 0xef)
	e.MovRaxFromRdiDisp(0)
	e.MovRdxImm64(uint64(2)<<32 | 2)
	e.CmpRaxRdx()
	bad = append(bad, e.JnzRel32())
	for _, field := range []struct{ row, bridge int32 }{{8, 40}, {16, 48}, {24, 56}} {
		e.Emit(0x48, 0x89, 0xef)
		e.MovRaxFromRdiDisp(field.row)
		e.Emit(0x4c, 0x89, 0xe7)
		e.MovRdxFromRdiDisp(field.bridge)
		e.CmpRaxRdx()
		bad = append(bad, e.JnzRel32())
	}
	for word := 0; word < 4; word++ {
		e.Emit(0x48, 0x89, 0xef)
		e.MovRaxFromRdiDisp(int32(32 + 8*word))
		e.MovRdxImm64(binary.LittleEndian.Uint64(witness.runtime[8*word:]))
		e.CmpRaxRdx()
		bad = append(bad, e.JnzRel32())
	}
	e.Emit(0x4c, 0x89, 0xf7)
	e.MovRaxFromRdiDisp(0)
	e.MovRdxImm64(phase)
	e.CmpRaxRdx()
	bad = append(bad, e.JnzRel32())
	for _, field := range []struct{ coordinator, bridge int32 }{{8, 40}, {16, 48}, {24, 56}} {
		e.Emit(0x4c, 0x89, 0xf7)
		e.MovRaxFromRdiDisp(field.coordinator)
		e.Emit(0x4c, 0x89, 0xe7)
		e.MovRdxFromRdiDisp(field.bridge)
		e.CmpRaxRdx()
		bad = append(bad, e.JnzRel32())
	}
	for word := 0; word < 4; word++ {
		e.Emit(0x4c, 0x89, 0xf7)
		e.MovRaxFromRdiDisp(int32(32 + 8*word))
		e.MovRdxImm64(binary.LittleEndian.Uint64(witness.runtime[8*word:]))
		e.CmpRaxRdx()
		bad = append(bad, e.JnzRel32())
	}
	return bad, nil
}

func actorKernelScopeSourceTupleV3(c *actorChildSourceCodeV2,
	witness actorKernelScopeSourceIdentityV3,
) ([]int, error) {
	e := c.e
	var bad []int
	c.ownWordV2(runtimeabi.MemoryActorChildOutBaseOffsetV1)
	e.TestRaxRax()
	bad = append(bad, e.JzRel32())
	e.Emit(0x48, 0xa9, 0xff, 0x0f, 0, 0)
	bad = append(bad, e.JnzRel32())
	e.Emit(0x49, 0x89, 0xc5) // r13: the actual Memory child mapping
	separate, err := actorChildSourceSeparateOwnV2(e, int32(witness.parent.Extent))
	if err != nil {
		return nil, err
	}
	bad = append(bad, separate...)
	c.ownWordV2(runtimeabi.MemoryActorChildOutExtentOffsetV1)
	e.MovRdxImm64(witness.parent.Extent)
	e.CmpRaxRdx()
	bad = append(bad, e.JnzRel32())
	c.ownWordV2(runtimeabi.MemoryActorChildOutMappingGenerationV1)
	e.TestRaxRax()
	bad = append(bad, e.JzRel32())
	e.MovRdxImm64(^uint64(0) >> 3)
	e.CmpRaxRdx()
	bad = append(bad, e.JaRel32())
	e.Emit(0x48, 0xc1, 0xe0, 0x03, 0x48, 0x83, 0xc8, 0x05)
	e.MovRdxRax()
	c.ownWordV2(runtimeabi.MemoryActorChildOutTokenOffsetV1)
	e.CmpRaxRdx()
	bad = append(bad, e.JnzRel32())
	for _, field := range []struct{ out, bridge int32 }{{32, 48}, {40, 56}} {
		c.ownWordV2(field.out)
		e.Emit(0x4c, 0x89, 0xe7)
		e.MovRdxFromRdiDisp(field.bridge)
		e.CmpRaxRdx()
		bad = append(bad, e.JnzRel32())
	}
	for _, field := range []struct {
		offset int32
		value  uint32
	}{
		{48, uint32(witness.parent.Kind)}, {52, witness.parent.GroupRank},
		{56, witness.parent.EntryKind}, {60, 0},
	} {
		e.Emit(0x48, 0x89, 0xdf)
		e.MovEaxFromRdiDisp(field.offset)
		e.CmpEaxImm32(int32(field.value))
		bad = append(bad, e.JnzRel32())
	}
	for _, offset := range []int32{112, 120} {
		c.ownWordV2(offset)
		e.TestRaxRax()
		bad = append(bad, e.JnzRel32())
	}
	return bad, nil
}

func actorKernelScopeSourceMetadataV3(c *actorChildSourceCodeV2,
	witness actorKernelScopeSourceIdentityV3,
) []int {
	e := c.e
	var bad []int
	c.ownWordV2(runtimeabi.ActorChildSourceOwnerGenerationOffsetV2)
	e.Emit(0x4c, 0x89, 0xe7)
	e.MovRdxFromRdiDisp(40)
	e.CmpRaxRdx()
	bad = append(bad, e.JnzRel32())
	for word := 0; word < 4; word++ {
		c.ownWordV2(int32(runtimeabi.ActorChildSourceLayoutDigestOffsetV2 + 8*word))
		e.MovRdxImm64(binary.LittleEndian.Uint64(witness.sourceLayout[8*word:]))
		e.CmpRaxRdx()
		bad = append(bad, e.JnzRel32())
	}
	for _, offset := range []int32{112, 120} {
		c.ownWordV2(offset)
		e.TestRaxRax()
		bad = append(bad, e.JnzRel32())
	}
	return bad
}

func actorKernelScopeSourceCallV3(c *actorChildSourceCodeV2,
	target, returned string, symbols *[]tobj.Symbol,
) {
	c.callV2(target)
	*symbols = append(*symbols, tobj.Symbol{Name: returned,
		Section: tobj.SymbolSectionCodeV1, Offset: uint32(len(c.e.Buf))})
}

func actorKernelScopeSourceCASV3(c *actorChildSourceCodeV2, expected, desired uint64) int {
	c.e.MovRaxImm64(expected)
	c.e.MovRdxImm64(desired)
	c.e.Emit(0xf0, 0x48, 0x0f, 0xb1, 0x93)
	actorChildSourceDispV2(c.e, runtimeabi.ActorChildSourceControlOffsetV2)
	return c.e.JnzRel32()
}

func emitActorKernelScopeSourceCreateV3(c *actorChildSourceCodeV2,
	shape runtimeabi.MemoryTypedOwnerArenaDescriptorV2, witness actorKernelScopeSourceIdentityV3,
	symbols *[]tobj.Symbol,
) (int, error) {
	e := c.e
	start := len(e.Buf)
	actorKernelScopeSourcePrologueV3(e)
	preclaim := actorKernelScopeSourceCallerV3(c, actorKernelScopeSourceCreateCallerV3,
		ActorKernelScopeSourceCreateSymbolV3)
	context, err := actorKernelScopeSourceContextV3(c, shape, witness, 1)
	if err != nil {
		return 0, err
	}
	preclaim = append(preclaim, context...)
	preclaim = append(preclaim, actorKernelScopeSourceCASV3(c, 0, 1))
	var rejected, corrupt []int
	for offset := int32(0); offset < runtimeabi.ActorChildSourceRecordBytesV2; offset += 8 {
		if offset == runtimeabi.ActorChildSourceControlOffsetV2 {
			continue
		}
		c.ownWordV2(offset)
		e.TestRaxRax()
		rejected = append(rejected, e.JnzRel32())
	}
	c.bridgeWordV2(40)
	e.MovRdxRax()
	c.bridgeWordV2(56)
	e.MovRsiRax()
	c.bridgeWordV2(48)
	e.MovRdiRax()
	e.MovEcxImm32(uint32(witness.parent.Kind))
	e.Emit(0x49, 0x89, 0xd8) // r8: exact own source output64
	actorKernelScopeSourceCallV3(c, actorKernelScopeSourceMemoryCreateV3,
		ActorKernelScopeSourceCreateReturnV3, symbols)
	e.TestRaxRax()
	createFailed := e.JnzRel32()
	tuple, err := actorKernelScopeSourceTupleV3(c, witness)
	if err != nil {
		return 0, err
	}
	corrupt = append(corrupt, tuple...)
	context, err = actorKernelScopeSourceContextV3(c, shape, witness, 1)
	if err != nil {
		return 0, err
	}
	corrupt = append(corrupt, context...)
	// Every acquired CREATED record must already be abortable. A later child
	// can fail before this source's initializer is reached.
	c.bridgeWordV2(40)
	c.storeOwnWordV2(runtimeabi.ActorChildSourceOwnerGenerationOffsetV2)
	for word := 0; word < 4; word++ {
		e.MovRaxImm64(binary.LittleEndian.Uint64(witness.sourceLayout[8*word:]))
		c.storeOwnWordV2(int32(runtimeabi.ActorChildSourceLayoutDigestOffsetV2 + 8*word))
	}
	corrupt = append(corrupt, actorKernelScopeSourceCASV3(c, 1, 2))
	e.XorEaxEax()
	success := e.JmpRel32()
	createFailedAt := len(e.Buf)
	for offset := int32(0); offset < runtimeabi.MemoryActorChildOutBytesV1; offset += 8 {
		c.ownWordV2(offset)
		e.TestRaxRax()
		corrupt = append(corrupt, e.JnzRel32())
	}
	rejectedAt := len(e.Buf)
	corrupt = append(corrupt, actorKernelScopeSourceCASV3(c, 1,
		uint64(runtimeabi.ActorChildSourceFailedV2)))
	failureAt := len(e.Buf)
	e.MovEaxImm32(1)
	returnAt := len(e.Buf)
	actorKernelScopeSourceReturnV3(e)
	trapAt := len(e.Buf)
	e.Emit(0x0f, 0x0b)
	for _, edges := range []struct {
		jumps  []int
		target int
	}{
		{preclaim, failureAt}, {rejected, rejectedAt}, {corrupt, trapAt},
		{[]int{createFailed}, createFailedAt}, {[]int{success}, returnAt},
	} {
		if err := actorChildSourcePatchManyV2(e, edges.jumps, edges.target); err != nil {
			return 0, err
		}
	}
	return start, nil
}

func emitActorKernelScopeSourceInitializeV3(c *actorChildSourceCodeV2,
	shape runtimeabi.MemoryTypedOwnerArenaDescriptorV2, witness actorKernelScopeSourceIdentityV3,
	symbols *[]tobj.Symbol,
) (int, error) {
	e := c.e
	start := len(e.Buf)
	actorKernelScopeSourcePrologueV3(e)
	bad := actorKernelScopeSourceCallerV3(c, actorKernelScopeSourceInitializeCallerV3,
		ActorKernelScopeSourceInitializeSymbolV3)
	context, err := actorKernelScopeSourceContextV3(c, shape, witness, 2)
	if err != nil {
		return 0, err
	}
	bad = append(bad, context...)
	c.ownWordV2(runtimeabi.ActorChildSourceControlOffsetV2)
	e.CmpRaxImm32(int32(runtimeabi.ActorChildSourceCreatedV2))
	bad = append(bad, e.JnzRel32())
	bad = append(bad, actorKernelScopeSourceMetadataV3(c, witness)...)
	tuple, err := actorKernelScopeSourceTupleV3(c, witness)
	if err != nil {
		return 0, err
	}
	bad = append(bad, tuple...)
	// This is the entire new mapping, not a sparse page witness.
	e.Emit(0x4c, 0x89, 0xef)
	e.MovEcxImm32(uint32(witness.parent.Extent / 8))
	e.XorEaxEax()
	e.Emit(0xf3, 0x48, 0xaf)
	bad = append(bad, e.JnzRel32())
	e.Emit(0x4c, 0x89, 0xef)
	e.MovEcxImm32(actorKernelScopeSourceRowsV3)
	e.MovRaxImm64(actorKernelScopeSourceInitialControlV3)
	initializeAt := len(e.Buf)
	e.Emit(0x48, 0x89, 0x07) // FREE and a real initialized row generation1
	e.AddRdiImm32(actorKernelScopeSourceRowBytesV3)
	e.Emit(0xff, 0xc9)
	initializeBack := e.JnzRel32()
	// Recheck every control and every payload qword before mark-initialized.
	e.Emit(0x4c, 0x89, 0xef)
	e.MovEcxImm32(actorKernelScopeSourceRowsV3)
	recheckAt := len(e.Buf)
	e.MovRaxFromRdiDisp(0)
	e.MovRdxImm64(actorKernelScopeSourceInitialControlV3)
	e.CmpRaxRdx()
	bad = append(bad, e.JnzRel32())
	for offset := int32(8); offset < actorKernelScopeSourceRowBytesV3; offset += 8 {
		e.MovRaxFromRdiDisp(offset)
		e.TestRaxRax()
		bad = append(bad, e.JnzRel32())
	}
	e.AddRdiImm32(actorKernelScopeSourceRowBytesV3)
	e.Emit(0xff, 0xc9)
	recheckBack := e.JnzRel32()
	context, err = actorKernelScopeSourceContextV3(c, shape, witness, 2)
	if err != nil {
		return 0, err
	}
	bad = append(bad, context...)
	bad = append(bad, actorKernelScopeSourceMetadataV3(c, witness)...)
	tuple, err = actorKernelScopeSourceTupleV3(c, witness)
	if err != nil {
		return 0, err
	}
	bad = append(bad, tuple...)
	c.ownWordV2(runtimeabi.ActorChildSourceControlOffsetV2)
	e.CmpRaxImm32(int32(runtimeabi.ActorChildSourceCreatedV2))
	bad = append(bad, e.JnzRel32())
	// Memory independently checks the actual row, own Data and this E8 return.
	// A failed mark leaves CREATED2; only the coordinator reverses all children.
	c.ownWordV2(runtimeabi.MemoryActorChildOutTokenOffsetV1)
	e.MovRdiRax()
	actorKernelScopeSourceCallV3(c, actorKernelScopeSourceMemoryMarkV3,
		ActorKernelScopeSourceMarkReturnV3, symbols)
	e.TestRaxRax()
	bad = append(bad, e.JnzRel32())
	corrupt := []int{actorKernelScopeSourceCASV3(c, 2, 3)}
	e.XorEaxEax()
	success := e.JmpRel32()
	failureAt := len(e.Buf)
	e.MovEaxImm32(1)
	returnAt := len(e.Buf)
	actorKernelScopeSourceReturnV3(e)
	trapAt := len(e.Buf)
	e.Emit(0x0f, 0x0b)
	for _, edges := range []struct {
		jumps  []int
		target int
	}{
		{bad, failureAt}, {corrupt, trapAt}, {[]int{success}, returnAt},
		{[]int{initializeBack}, initializeAt}, {[]int{recheckBack}, recheckAt},
	} {
		if err := actorChildSourcePatchManyV2(e, edges.jumps, edges.target); err != nil {
			return 0, err
		}
	}
	return start, nil
}
