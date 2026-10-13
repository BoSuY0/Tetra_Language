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

const ActorChildrenCoordinatorSourceSymbolV3 = "__rtm_actor_children_coordinator_source_v3"

// This constructor owns the four Actor layouts. Kernel owns kinds 5 and 6.
// The catalog establishes content identity only. Actual Memory calls, complete
// mapping initialization, exact incoming CALLs and same-image source Data are
// emitted here. Final protected entry placement remains a separate obligation.
func BuildActorTaskChildSourcesNativeCandidateV3(
	identity *runtimeabi.ActorTaskMemoryIdentityCatalogV2,
	bindings *runtimeabi.MemoryActorChildBindingCatalogV2,
) ([]*tobj.Object, error) {
	root, err := actorChildNativeCatalogsV3(identity, bindings)
	if err != nil {
		return nil, err
	}
	result := make([]*tobj.Object, 0, 4)
	for kind :=
		runtimeabi.MemoryActorChildSidecarV1; kind <= runtimeabi.MemoryActorChildSystemEventV1; kind++ {
		binding, _ := bindings.BindingV2(kind)
		plan, err := actorChildNativePlanV3(identity, binding)
		if err != nil {
			return nil, err
		}
		object, err := buildActorChildNativeSourceV3(root, binding, plan, bindings)
		if err != nil {
			return nil, err
		}
		result = append(result, object)
	}
	return result, nil
}

func ValidateActorTaskChildSourcesNativeCandidateV3(
	identity *runtimeabi.ActorTaskMemoryIdentityCatalogV2,
	bindings *runtimeabi.MemoryActorChildBindingCatalogV2,
	objects []*tobj.Object,
) error {
	want, err := BuildActorTaskChildSourcesNativeCandidateV3(identity, bindings)
	if err != nil {
		return err
	}
	if len(objects) != len(want) {
		return fmt.Errorf("Actor native sources v3: exact four source objects required")
	}
	for index := range want {
		if err := actorNativeExactObjectV3(objects[index], want[index]); err != nil {
			return fmt.Errorf("Actor native source %d: %w", index+1, err)
		}
	}
	return nil
}

func actorChildNativeCatalogsV3(
	identity *runtimeabi.ActorTaskMemoryIdentityCatalogV2,
	bindings *runtimeabi.MemoryActorChildBindingCatalogV2,
) ([32]byte, error) {
	if err := identity.VerifyV2(); err != nil {
		return [32]byte{}, err
	}
	if err := bindings.VerifyV2(); err != nil {
		return [32]byte{}, err
	}
	for kind :=
		runtimeabi.MemoryActorChildSidecarV1; kind <= runtimeabi.MemoryActorChildDeadlineV1; kind++ {
		binding, ok := bindings.BindingV2(kind)
		parent, exists := runtimeabi.MemoryActorChildDescriptorForKindV1(kind)
		if !ok || !exists || binding.ParentDescriptor != parent ||
			binding.IdentityCatalogDigest != identity.DigestV2() ||
			binding.Source.SuccessorDigest == ([32]byte{}) {
			return [32]byte{}, fmt.Errorf("Actor native sources v3: exact catalog join absent")
		}
	}
	root, ok := identity.LeafV2(runtimeabi.ActorTaskMemoryIntegratedV2)
	if !ok || root.SuccessorDigest == ([32]byte{}) {
		return [32]byte{}, fmt.Errorf("Actor native sources v3: IntegratedV2 source absent")
	}
	return root.SuccessorDigest, nil
}

func actorNativeExactObjectV3(got, want *tobj.Object) error {
	if got == nil || want == nil {
		return fmt.Errorf("native source object absent")
	}
	actual, err := tobj.MarshalObject(got)
	if err != nil {
		return err
	}
	expected, err := tobj.MarshalObject(want)
	if err != nil {
		return err
	}
	if !bytes.Equal(actual, expected) {
		return fmt.Errorf("native source differs from complete fixed constructor")
	}
	return nil
}

// All plans below are private compiler literals. No API accepts a plan,
// initializer, source address, return address or provenance assertion.
type actorNativeWordV3 struct {
	offset int32
	value  uint64
	from   uint8 // 0 literal; 1 own source; 2 mapping base; 3 child base; 4 registry control
}

type actorNativeRegionV3 struct {
	offset int32
	count  uint32
	stride int32
	words  []actorNativeWordV3
}

func actorChildNativePlanV3(
	identity *runtimeabi.ActorTaskMemoryIdentityCatalogV2,
	binding runtimeabi.MemoryActorChildBindingV2,
) ([]actorNativeRegionV3, error) {
	var plan []actorNativeRegionV3
	literal := func(offset int32, value uint64) actorNativeWordV3 {
		return actorNativeWordV3{offset: offset, value: value}
	}
	switch binding.ParentDescriptor.Kind {
	case runtimeabi.MemoryActorChildSidecarV1:
		plan = []actorNativeRegionV3{{0, 4096, 64,
			[]actorNativeWordV3{literal(0, 1), {offset: 8, value: 16, from: 1}}}}
	case runtimeabi.MemoryActorChildStructuredV1:
		base, ok := identity.LeafV2(runtimeabi.ActorTaskMemoryBaseV2)
		if !ok {
			return nil, fmt.Errorf("Actor source v3: Runtime base leaf absent")
		}
		header := []actorNativeWordV3{
			{offset: 0, value: 72, from: 4}, {offset: 8, value: 72, from: 1},
			{offset: 16, value: 4096, from: 2}, {offset: 24, value: 1052928, from: 2},
			{offset: 32, value: 43006208, from: 2}, {offset: 40, value: 43792640, from: 2},
			literal(48, 46153728), {offset: 56, value: 32, from: 1},
			{offset: 64, value: 40, from: 1}, {offset: 72, value: 5, from: 3},
			literal(80, 2113536), {offset: 88, value: 6, from: 3}, literal(96, 548864),
			literal(104, uint64(32)<<32|4097), literal(112, uint64(256)<<32|131104),
			literal(120, uint64(4096)<<32|320), literal(128, uint64(576)<<32|192),
			literal(136, 4096),
		}
		for _, field := range []struct {
			offset int32
			value  string
		}{
			{144, "0fd516062ea487887cfbf2e5482d90b27158c43478272b373cc4b391edb09bb9"},
			{240, ""}, {272, ""},
			{304, "95c141978ce84dbd869dcfd70cbd4a3ed28e6786d759e7e4e8890b832ebd0b20"},
		} {
			var digest [32]byte
			switch field.offset {
			case 240:
				digest = runtimeabi.ExecutionKernelLayoutDigestBytesV1()
			case 272:
				digest = runtimeabi.MemoryRuntimeV2FullProviderDigest()
			default:
				raw, err := hex.DecodeString(field.value)
				if err != nil || len(raw) != 32 {
					return nil, fmt.Errorf("Actor source v3: exact static digest invalid")
				}
				copy(digest[:], raw)
			}
			for word := 0; word < 4; word++ {
				header = append(
					header,
					literal(field.offset+int32(8*word), binary.LittleEndian.Uint64(digest[8*word:])),
				)
			}
		}
		for _, field := range []struct {
			offset int32
			digest [32]byte
		}{
			{176, binding.Source.SuccessorDigest}, {208, base.SuccessorDigest},
		} {
			for word := 0; word < 4; word++ {
				header = append(
					header,
					literal(field.offset+int32(8*word), binary.LittleEndian.Uint64(field.digest[8*word:])),
				)
			}
		}
		// Keep constructor words ordered. This is fixed construction, not input
		// normalization: the complete plan must cover all 46,153,728 bytes.
		for i := 1; i < len(header); i++ {
			for j := i; j > 0 && header[j].offset < header[j-1].offset; j-- {
				header[j], header[j-1] = header[j-1], header[j]
			}
		}
		plan = []actorNativeRegionV3{
			{0, 1, 4096, header}, {4096, 4097, 256, nil},
			{1052928, 131104, 320, []actorNativeWordV3{literal(0, 1<<8), literal(8, 1)}},
			{43006208, 4096, 192, nil}, {43792640, 4097, 576, nil},
			{46152512, 1, 1216, nil},
		}
	case runtimeabi.MemoryActorChildRelationsV1:
		plan = []actorNativeRegionV3{
			{0, 1, 23592960, nil},
			{23592960, 32768, 128, []actorNativeWordV3{literal(0, 1<<32|0x10), literal(112, ^uint64(0))}},
			{27787264, 131072, 128, []actorNativeWordV3{literal(0, 1<<32|0x20), literal(80, ^uint64(0))}},
			{
				44564480,
				32768,
				128,
				[]actorNativeWordV3{literal(0, 1<<32|0x30), literal(80, uint64(^uint32(0)))},
			},
			{48758784, 262144, 32, []actorNativeWordV3{literal(0, 1<<32)}},
			{57147392, 65536, 64, []actorNativeWordV3{literal(0, 1<<32)}},
			{61341696, 4096, 192, []actorNativeWordV3{literal(0, 1<<32)}},
			{62128128, 8192, 8, nil},
			{62193664, 1024, 256, []actorNativeWordV3{literal(176, 1)}},
			{62455808, 1, 3145728, nil},
			{65601536, 1, 64, nil},
		}
		// Each allocator hierarchy has all valid leaves available and one
		// summary bit per nonzero child word. The last summary word is exact.
		for _, region := range []actorNativeRegionV3{
			{65601600, 4096, 8, []actorNativeWordV3{literal(0, ^uint64(0))}},
			{65634368, 64, 8, []actorNativeWordV3{literal(0, ^uint64(0))}},
			{65634880, 1, 64, []actorNativeWordV3{literal(0, ^uint64(0))}},
			{65634944, 2048, 8, []actorNativeWordV3{literal(0, ^uint64(0))}},
			{65651328, 32, 8, []actorNativeWordV3{literal(0, ^uint64(0))}},
			{65651584, 1, 64, []actorNativeWordV3{literal(0, 0xffffffff)}},
			{65651648, 512, 8, []actorNativeWordV3{literal(0, ^uint64(0))}},
			{
				65655744,
				1,
				64,
				[]actorNativeWordV3{
					literal(0, ^uint64(0)),
					literal(8, ^uint64(0)),
					literal(16, ^uint64(0)),
					literal(24, ^uint64(0)),
					literal(32, ^uint64(0)),
					literal(40, ^uint64(0)),
					literal(48, ^uint64(0)),
					literal(56, ^uint64(0)),
				},
			},
			{65655808, 512, 8, []actorNativeWordV3{literal(0, ^uint64(0))}},
			{
				65659904,
				1,
				64,
				[]actorNativeWordV3{
					literal(0, ^uint64(0)),
					literal(8, ^uint64(0)),
					literal(16, ^uint64(0)),
					literal(24, ^uint64(0)),
					literal(32, ^uint64(0)),
					literal(40, ^uint64(0)),
					literal(48, ^uint64(0)),
					literal(56, ^uint64(0)),
				},
			},
			{65659968, 64, 8, []actorNativeWordV3{literal(0, ^uint64(0))}},
			{65660480, 1, 64, []actorNativeWordV3{literal(0, ^uint64(0))}},
			{65660544, 16, 8, []actorNativeWordV3{literal(0, ^uint64(0))}},
			{65660672, 1, 64, []actorNativeWordV3{literal(0, 0xffff)}},
			{65660736, 1, 6336 + 1441792, nil},
		} {
			plan = append(plan, region)
		}
	case runtimeabi.MemoryActorChildSystemEventV1:
		plan = []actorNativeRegionV3{{0, 1, 16777216, nil}}
	default:
		return nil, fmt.Errorf("Actor source v3: Kernel source is not Actor-owned")
	}
	var end uint64
	for _, region := range plan {
		if uint64(region.offset) != end || region.count == 0 || region.stride <= 0 ||
			region.stride%8 != 0 {
			return nil, fmt.Errorf("Actor source v3: incomplete or overlapping fixed mapping plan")
		}
		previous := int32(-8)
		for _, word := range region.words {
			if word.offset <= previous || word.offset < 0 || word.offset%8 != 0 ||
				word.offset+8 > region.stride ||
				word.from > 4 {
				return nil, fmt.Errorf("Actor source v3: malformed fixed initializer word")
			}
			previous = word.offset
		}
		end += uint64(region.count) * uint64(region.stride)
	}
	if end != binding.ParentDescriptor.Extent {
		return nil, fmt.Errorf(
			"Actor source v3: full mapping coverage is %d, expected %d",
			end,
			binding.ParentDescriptor.Extent,
		)
	}
	return plan, nil
}

type actorNativeSourceEmitterV3 struct {
	e        *x64.Emitter
	object   *tobj.Object
	kind     runtimeabi.MemoryActorChildKindV1
	binding  runtimeabi.MemoryActorChildBindingV2
	root     [32]byte
	rejected []int
	corrupt  []int
}

func actorChildSourceNameV3(part string, kind runtimeabi.MemoryActorChildKindV1) string {
	return fmt.Sprintf("__rtm_actor_child_%s_%02d_v3", part, kind)
}

func buildActorChildNativeSourceV3(
	root [32]byte,
	binding runtimeabi.MemoryActorChildBindingV2,
	plan []actorNativeRegionV3,
	bindings *runtimeabi.MemoryActorChildBindingCatalogV2,
) (*tobj.Object, error) {
	profile, err := tobj.NewObjectRequirementProfileV1("linux-x64",
		tobj.ObjectRequirementKernelMemrtV1|tobj.ObjectRequirementOwnerActorTaskV1)
	if err != nil {
		return nil, err
	}
	object := &tobj.Object{Target: "linux-x64",
		Module:          fmt.Sprintf("__tetra_actor_child_source_%02d_v3", binding.ParentDescriptor.Kind),
		CompilerVersion: "tetra-actor-child-native-source-candidate-v3", RequirementProfile: &profile,
		Data: make([]byte, runtimeabi.ActorChildSourceRecordBytesV2)}
	c := actorNativeSourceEmitterV3{e: &x64.Emitter{}, object: object,
		kind: binding.ParentDescriptor.Kind, binding: binding, root: root}
	create := len(c.e.Buf)
	if err := c.createV3(); err != nil {
		return nil, err
	}
	initialize := len(c.e.Buf)
	if err := c.initializeV3(plan, bindings); err != nil {
		return nil, err
	}
	object.Symbols = append(
		object.Symbols,
		tobj.Symbol{
			Name:         actorChildSourceNameV3("source_create", c.kind),
			Section:      tobj.SymbolSectionCodeV1,
			Offset:       uint32(create),
			HasSignature: true,
			ReturnSlots:  1,
		},
		tobj.Symbol{
			Name:         actorChildSourceNameV3("source_initialize", c.kind),
			Section:      tobj.SymbolSectionCodeV1,
			Offset:       uint32(initialize),
			HasSignature: true,
			ReturnSlots:  1,
		},
		tobj.Symbol{Name: actorChildSourceNameV3("source", c.kind), Section: tobj.SymbolSectionDataV1},
	)
	object.Code = c.e.Buf
	if _, err := tobj.MarshalObject(object); err != nil {
		return nil, err
	}
	return object, nil
}

func (c *actorNativeSourceEmitterV3) leaV3(register byte, name string, code bool) {
	// Only the closed callers below choose register and target names.
	c.e.Emit(0x48|((register>>3)&1)<<2, 0x8d, 0x05|((register&7)<<3), 0, 0, 0, 0)
	kind := tobj.RelocDataDisp32
	if code {
		kind = tobj.RelocFuncAddrDisp32
	}
	c.object.Relocs = append(
		c.object.Relocs,
		tobj.Reloc{Kind: kind, At: uint32(len(c.e.Buf) - 4), Name: name},
	)
}

func (c *actorNativeSourceEmitterV3) callV3(target, returned string) {
	at := c.e.CallRel32()
	c.object.Relocs = append(
		c.object.Relocs,
		tobj.Reloc{Kind: tobj.RelocCallRel32, At: uint32(at), Name: target},
	)
	c.object.Symbols = append(c.object.Symbols, tobj.Symbol{Name: returned,
		Section: tobj.SymbolSectionCodeV1, Offset: uint32(at + 4)})
}

func (c *actorNativeSourceEmitterV3) prologueV3(part string, phase uint64) error {
	e := c.e
	c.rejected, c.corrupt = nil, nil
	e.Emit(0x55, 0x53, 0x41, 0x54, 0x41, 0x55, 0x41, 0x56) // five saved registers
	e.Emit(0xfc)
	// Authenticate the real E8 edge, not a return-address marker alone.
	e.MovRaxFromRspDisp(40)
	c.leaV3(2, fmt.Sprintf("__rtm_actor_source_%s_return_%02d_v3", part, c.kind), true)
	e.CmpRaxRdx()
	c.rejected = append(c.rejected, e.JnzRel32())
	e.Emit(0x80, 0x78, 0xfb, 0xe8)
	c.rejected = append(c.rejected, e.JnzRel32())
	e.Emit(0x48, 0x63, 0x48, 0xfc, 0x48, 0x01, 0xc1)
	c.leaV3(2, actorChildSourceNameV3("source_"+part, c.kind), true)
	e.Emit(0x48, 0x39, 0xd1)
	c.rejected = append(c.rejected, e.JnzRel32())
	// The actual source/coordinator chain yields frame RSP+96. The helper
	// emits the attached-main checks only after this exact incoming E8 guard.
	attached, err := EmitActorChildAttachedMainGuardV3(e)
	if err != nil {
		return err
	}
	c.object.Relocs = append(c.object.Relocs, attached.Relocations...)
	c.rejected = append(c.rejected, attached.RefusalBranches...)
	c.leaV3(3, actorChildSourceNameV3("source", c.kind), false)
	c.leaV3(12, ActorRuntimeEntrySourceSymbolV3, false)
	c.leaV3(5, ActorChildrenCoordinatorSourceSymbolV3, false)
	for _, opcode := range [][]byte{
		{0x48, 0xf7, 0xc3, 0x3f, 0, 0, 0},
		{0x49, 0xf7, 0xc4, 0x3f, 0, 0, 0},
		{0x48, 0xf7, 0xc5, 0x3f, 0, 0, 0},
	} {
		e.Emit(opcode...)
		c.rejected = append(c.rejected, e.JnzRel32())
	}
	e.Emit(0x48, 0x89, 0xef)
	c.requireLiteralV3(0, phase, false)
	for _, field := range []struct{ coordinator, bridge int32 }{{8, 40}, {16, 48}, {24, 56}} {
		e.MovRaxFromRdiDisp(field.coordinator)
		e.Emit(0x49, 0x8b, 0x94, 0x24)
		actorChildSourceDispV2(e, field.bridge)
		e.CmpRaxRdx()
		c.rejected = append(c.rejected, e.JnzRel32())
	}
	for word := 0; word < 4; word++ {
		c.requireLiteralV3(int32(32+word*8), binary.LittleEndian.Uint64(c.root[8*word:]), false)
	}
	c.checkBridgeV3()
	return nil
}

func (c *actorNativeSourceEmitterV3) requireLiteralV3(offset int32, expected uint64, fatal bool) {
	c.e.MovRaxFromRdiDisp(offset)
	c.e.MovRdxImm64(expected)
	c.e.CmpRaxRdx()
	if fatal {
		c.corrupt = append(c.corrupt, c.e.JnzRel32())
	} else {
		c.rejected = append(c.rejected, c.e.JnzRel32())
	}
}

func (c *actorNativeSourceEmitterV3) checkBridgeV3() {
	e := c.e
	e.Emit(0x4c, 0x89, 0xe7)
	c.requireLiteralV3(0, 2, false)
	c.requireLiteralV3(16, 3670016, false)
	c.requireLiteralV3(24, 1, false)
	shape, _ := runtimeabi.MemoryTypedOwnerArenaDescriptorForClassV2(
		runtimeabi.MemoryTypedOwnerResolverActorTaskV2,
		1,
	)
	for word := 0; word < 4; word++ {
		c.requireLiteralV3(
			int32(80+8*word),
			binary.LittleEndian.Uint64(shape.LayoutDigest[8*word:]),
			false,
		)
	}
	for _, offset := range []int32{112, 120} {
		c.requireLiteralV3(offset, 0, false)
	}
	for _, offset := range []int32{8, 32} {
		e.MovRaxFromRdiDisp(offset)
		e.TestRaxRax()
		c.rejected = append(c.rejected, e.JzRel32())
		e.Emit(0x48, 0xa9, 0xff, 0x0f, 0, 0)
		c.rejected = append(c.rejected, e.JnzRel32())
	}
	e.MovRaxFromRdiDisp(40)
	e.TestRaxRax()
	c.rejected = append(c.rejected, e.JzRel32())
	e.MovRaxFromRdiDisp(32)
	e.AddRaxImm32(128)
	c.rejected = append(c.rejected, e.JbRel32())
	e.MovRdiRax()
	c.requireLiteralV3(0, 2<<32|2, false)
	for _, field := range []struct{ row, bridge int32 }{{8, 40}, {16, 48}, {24, 56}} {
		e.MovRaxFromRdiDisp(field.row)
		e.Emit(0x49, 0x8b, 0x94, 0x24)
		actorChildSourceDispV2(e, field.bridge)
		e.CmpRaxRdx()
		c.rejected = append(c.rejected, e.JnzRel32())
	}
	for word := 0; word < 4; word++ {
		c.requireLiteralV3(int32(32+8*word), binary.LittleEndian.Uint64(c.root[8*word:]), false)
	}
}

func (c *actorNativeSourceEmitterV3) sourceTupleV3(
	kind runtimeabi.MemoryActorChildKindV1,
	binding runtimeabi.MemoryActorChildBindingV2,
) {
	e := c.e
	c.leaV3(14, actorChildSourceNameV3("source", kind), false)
	e.Emit(0x4c, 0x89, 0xf7)
	c.requireLiteralV3(8, binding.ParentDescriptor.Extent, false)
	for _, field := range []struct {
		offset   int32
		expected uint32
	}{
		{48, uint32(kind)}, {52, binding.ParentDescriptor.GroupRank},
		{56, binding.ParentDescriptor.EntryKind}, {60, 0},
	} {
		e.MovEaxFromRdiDisp(field.offset)
		e.CmpEaxImm32(int32(field.expected))
		c.rejected = append(c.rejected, e.JnzRel32())
	}
	for _, field := range []struct{ out, bridge int32 }{{32, 48}, {40, 56}, {72, 40}} {
		e.MovRaxFromRdiDisp(field.out)
		e.Emit(0x49, 0x8b, 0x94, 0x24)
		actorChildSourceDispV2(e, field.bridge)
		e.CmpRaxRdx()
		c.rejected = append(c.rejected, e.JnzRel32())
	}
	for word := 0; word < 4; word++ {
		c.requireLiteralV3(
			int32(80+8*word),
			binary.LittleEndian.Uint64(binding.Source.SuccessorDigest[8*word:]),
			false,
		)
	}
	c.requireLiteralV3(112, 0, false)
	c.requireLiteralV3(120, 0, false)
	e.MovRaxFromRdiDisp(0)
	e.TestRaxRax()
	c.rejected = append(c.rejected, e.JzRel32())
	e.Emit(0x48, 0xa9, 0xff, 0x0f, 0, 0)
	c.rejected = append(c.rejected, e.JnzRel32())
	e.AddRaxImm32(int32(binding.ParentDescriptor.Extent))
	c.rejected = append(c.rejected, e.JbRel32())
	e.MovRaxFromRdiDisp(16)
	e.TestRaxRax()
	c.rejected = append(c.rejected, e.JzRel32())
	e.MovRdxImm64(^uint64(0) >> 3)
	e.CmpRaxRdx()
	c.rejected = append(c.rejected, e.JaRel32())
	e.Emit(0x48, 0xc1, 0xe0, 3, 0x48, 0x83, 0xc8, byte(kind))
	e.MovRdxFromRdiDisp(24)
	e.CmpRaxRdx()
	c.rejected = append(c.rejected, e.JnzRel32())
}

func (c *actorNativeSourceEmitterV3) storeOwnV3(offset int32) {
	c.e.Emit(0x48, 0x89, 0x83)
	actorChildSourceDispV2(c.e, offset)
}

func (c *actorNativeSourceEmitterV3) stateV3(old, next uint32) {
	c.e.MovEaxImm32(old)
	c.e.MovEdxImm32(next)
	c.e.Emit(0xf0, 0x48, 0x0f, 0xb1, 0x93)
	actorChildSourceDispV2(c.e, 64)
	c.corrupt = append(c.corrupt, c.e.JnzRel32())
}

func (c *actorNativeSourceEmitterV3) createV3() error {
	e := c.e
	if err := c.prologueV3("create", 1); err != nil {
		return err
	}
	e.Emit(0x48, 0x89, 0xdf)
	for offset := int32(0); offset < 128; offset += 8 {
		c.requireLiteralV3(offset, 0, false)
	}
	c.stateV3(0, 1)
	e.Emit(0x49, 0x8b, 0xbc, 0x24)
	actorChildSourceDispV2(e, 48)
	e.Emit(0x49, 0x8b, 0xb4, 0x24)
	actorChildSourceDispV2(e, 56)
	e.Emit(0x49, 0x8b, 0x94, 0x24)
	actorChildSourceDispV2(e, 40)
	e.MovEcxImm32(uint32(c.kind))
	e.Emit(0x49, 0x89, 0xd8)
	c.callV3("__rtm_actor_child_create_v2", actorChildSourceNameV3("create_return", c.kind))
	e.TestRaxRax()
	failed := e.JnzRel32()
	e.Emit(0x49, 0x8b, 0x84, 0x24)
	actorChildSourceDispV2(e, 40)
	c.storeOwnV3(72)
	for word := 0; word < 4; word++ {
		e.MovRaxImm64(binary.LittleEndian.Uint64(c.binding.Source.SuccessorDigest[8*word:]))
		c.storeOwnV3(int32(80 + 8*word))
	}
	before := len(c.rejected)
	c.sourceTupleV3(c.kind, c.binding)
	c.corrupt = append(c.corrupt, c.rejected[before:]...)
	c.rejected = c.rejected[:before]
	c.stateV3(1, 2)
	e.XorEaxEax()
	success := e.JmpRel32()
	failedAt := len(e.Buf)
	e.Emit(0x48, 0x89, 0xdf)
	for offset := int32(0); offset < 64; offset += 8 {
		c.requireLiteralV3(offset, 0, true)
	}
	c.stateV3(1, 6)
	failure := len(e.Buf)
	e.MovEaxImm32(1)
	returned := len(e.Buf)
	e.Emit(0x41, 0x5e, 0x41, 0x5d, 0x41, 0x5c, 0x5b, 0x5d, 0xc3)
	trap := len(e.Buf)
	e.Emit(0x0f, 0x0b)
	return c.finishV3(failure, trap, []struct{ from, to int }{{failed, failedAt}, {success, returned}})
}

func (c *actorNativeSourceEmitterV3) initializeV3(
	plan []actorNativeRegionV3,
	bindings *runtimeabi.MemoryActorChildBindingCatalogV2,
) error {
	e := c.e
	if err := c.prologueV3("initialize", 2); err != nil {
		return err
	}
	c.sourceTupleV3(c.kind, c.binding)
	e.Emit(0x48, 0x89, 0xdf)
	c.requireLiteralV3(64, 2, false)
	if c.kind == runtimeabi.MemoryActorChildStructuredV1 {
		for _, kind := range []runtimeabi.MemoryActorChildKindV1{5, 6} {
			binding, _ := bindings.BindingV2(kind)
			c.sourceTupleV3(kind, binding)
			c.requireLiteralV3(64, 2, false)
		}
		e.Emit(0x48, 0x89, 0xdf)
		e.MovRaxFromRdiDisp(72)
		e.MovRdxImm64(1<<48 - 1)
		e.CmpRaxRdx()
		c.rejected = append(c.rejected, e.JaRel32())
	}
	// The authenticated composite producer must still have every virgin slot
	// generation. It is the sole source of the sidecar slot incarnation.
	if c.kind == runtimeabi.MemoryActorChildSidecarV1 {
		e.Emit(0x49, 0x8b, 0xbc, 0x24)
		actorChildSourceDispV2(e, 8)
		e.MovEcxImm32(4096)
		loop := len(e.Buf)
		e.MovRaxFromRdiDisp(0)
		e.CmpRaxImm32(1)
		c.rejected = append(c.rejected, e.JnzRel32())
		e.AddRdiImm32(896)
		e.Emit(0xff, 0xc9)
		if err := x64.PatchRel32(e.Buf, e.JnzRel32(), loop); err != nil {
			return err
		}
	}
	e.Emit(0x4c, 0x8b, 0x2b) // r13 is the actual Memory-produced mapping base
	e.Emit(0x4c, 0x89, 0xef)
	e.MovEcxImm32(uint32(c.binding.ParentDescriptor.Extent / 8))
	e.XorEaxEax()
	e.Emit(0xf3, 0x48, 0xaf)
	c.rejected = append(c.rejected, e.JnzRel32())
	for _, region := range plan {
		if err := c.regionV3(region, false); err != nil {
			return err
		}
	}
	// This census reads every qword, including all untouched reserved bytes.
	for _, region := range plan {
		if err := c.regionV3(region, true); err != nil {
			return err
		}
	}
	c.checkBridgeV3()
	e.Emit(0x48, 0x89, 0xdf)
	e.MovRaxFromRdiDisp(24)
	e.MovRdiRax()
	c.callV3("__rtm_actor_child_mark_initialized_v2", actorChildSourceNameV3("mark_return", c.kind))
	e.TestRaxRax()
	c.rejected = append(c.rejected, e.JnzRel32())
	// A successful Memory mark has consumed the operation. Any source/root
	// corruption after that point is fatal; it cannot look like an init abort.
	before := len(c.rejected)
	c.checkBridgeV3()
	c.sourceTupleV3(c.kind, c.binding)
	c.corrupt = append(c.corrupt, c.rejected[before:]...)
	c.rejected = c.rejected[:before]
	c.stateV3(2, 3)
	e.XorEaxEax()
	success := e.JmpRel32()
	failure := len(e.Buf)
	e.MovEaxImm32(1) // CREATED2 remains for sole reverse coordinator abort
	returned := len(e.Buf)
	e.Emit(0x41, 0x5e, 0x41, 0x5d, 0x41, 0x5c, 0x5b, 0x5d, 0xc3)
	trap := len(e.Buf)
	e.Emit(0x0f, 0x0b)
	return c.finishV3(failure, trap, []struct{ from, to int }{{success, returned}})
}

func (c *actorNativeSourceEmitterV3) expectedWordV3(word actorNativeWordV3) {
	e := c.e
	switch word.from {
	case 0:
		e.MovRdxImm64(word.value)
	case 1, 4:
		e.Emit(0x48, 0x8b, 0x93)
		actorChildSourceDispV2(e, int32(word.value))
		if word.from == 4 {
			e.Emit(0x48, 0xc1, 0xe2, 16, 0x48, 0x83, 0xca, 2)
		}
	case 2:
		e.Emit(0x4c, 0x89, 0xea, 0x48, 0x81, 0xc2)
		actorChildSourceDispV2(e, int32(word.value))
	case 3:
		c.leaV3(2, actorChildSourceNameV3("source", runtimeabi.MemoryActorChildKindV1(word.value)), false)
		e.Emit(0x48, 0x8b, 0x12)
	}
}

func (c *actorNativeSourceEmitterV3) regionV3(region actorNativeRegionV3, census bool) error {
	e := c.e
	if !census && len(region.words) == 0 {
		return nil
	}
	e.Emit(0x49, 0x8d, 0xbd)
	actorChildSourceDispV2(e, region.offset)
	e.Emit(0x41, 0xb9)
	actorChildSourceDispV2(e, int32(region.count))
	loop := len(e.Buf)
	cursor := int32(0)
	zero := func(end int32) {
		if end == cursor {
			return
		}
		e.MovEcxImm32(uint32((end - cursor) / 8))
		e.XorEaxEax()
		e.Emit(0xf3, 0x48, 0xaf)
		c.rejected = append(c.rejected, e.JnzRel32())
		cursor = end
	}
	for _, word := range region.words {
		if census {
			zero(word.offset)
			e.MovRaxFromRdiDisp(0)
			c.expectedWordV3(word)
			e.CmpRaxRdx()
			c.rejected = append(c.rejected, e.JnzRel32())
			e.AddRdiImm32(8)
			cursor += 8
		} else {
			c.expectedWordV3(word)
			e.MovMem64RdiDispRdx(word.offset)
		}
	}
	if census {
		zero(region.stride)
	} else {
		e.AddRdiImm32(region.stride)
	}
	e.Emit(0x41, 0xff, 0xc9)
	return x64.PatchRel32(e.Buf, e.JnzRel32(), loop)
}

func (c *actorNativeSourceEmitterV3) finishV3(
	failure, trap int,
	edges []struct{ from, to int },
) error {
	for _, at := range c.rejected {
		if err := x64.PatchRel32(c.e.Buf, at, failure); err != nil {
			return err
		}
	}
	for _, at := range c.corrupt {
		if err := x64.PatchRel32(c.e.Buf, at, trap); err != nil {
			return err
		}
	}
	for _, edge := range edges {
		if err := x64.PatchRel32(c.e.Buf, edge.from, edge.to); err != nil {
			return err
		}
	}
	return nil
}
