package trustedunits

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"math"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

// BuildActorTaskMemoryNativeProviderBaseV3 emits the real four-owner provider
// gates, then corrects the one raw internal trim CALL before authentication.
// The complete pinned full source and regenerated V2 predecessor are retained;
// no predecessor output changes and no API accepts a supplied PC or target.
// This is a source preimage only. The closed V3 native-origin root and exact
// linker role permit must still authenticate it before any execution.
func BuildActorTaskMemoryNativeProviderBaseV3(full *tobj.Object) (RuntimeTrustedUnitV1, error) {
	if full == nil {
		return RuntimeTrustedUnitV1{}, fmt.Errorf("Actor native provider v3: full source absent")
	}
	sourceWire, err := tobj.MarshalObject(full)
	if err != nil {
		return RuntimeTrustedUnitV1{}, err
	}
	source, err := tobj.ParseObject(sourceWire)
	if err != nil {
		return RuntimeTrustedUnitV1{}, err
	}
	projection := *source
	projection.CodegenCacheVariant, projection.EmittedISARequirement = "", ""
	projectedWire, err := tobj.MarshalObject(&projection)
	if err != nil || sha256.Sum256(projectedWire) != standaloneStaticFullProviderProjectionV2 {
		return RuntimeTrustedUnitV1{}, fmt.Errorf(
			"Actor native provider v3: complete full source payload drifted",
		)
	}
	pair, err := BuildRuntimeTrustedUnitsActorTaskV2(source)
	if err != nil || len(pair) != 2 {
		return RuntimeTrustedUnitV1{}, fmt.Errorf(
			"Actor native provider v3: genuine V2 pair absent: %v",
			err,
		)
	}
	predecessor := pair[0]
	if predecessor.Role != RuntimeTrustedRoleProviderV1 ||
		predecessor.Profile != RuntimeTrustedProfileKernelCombinedV1 ||
		predecessor.GeneratorVersion != 2 || predecessor.Object == nil {
		return RuntimeTrustedUnitV1{}, fmt.Errorf("Actor native provider v3: predecessor role changed")
	}
	oldWire, err := tobj.MarshalObject(predecessor.Object)
	if err != nil {
		return RuntimeTrustedUnitV1{}, err
	}
	object, err := tobj.ParseObject(oldWire)
	if err != nil {
		return RuntimeTrustedUnitV1{}, err
	}
	const field = 90
	if len(source.Code) < field+4 || len(object.Code) < field+4 ||
		!bytes.Equal(source.Code[field-1:field+4], []byte{0xe8, 0x4d, 0x4d, 0x03, 0x00}) ||
		!bytes.Equal(object.Code[field-1:field+4], source.Code[field-1:field+4]) {
		return RuntimeTrustedUnitV1{}, fmt.Errorf(
			"Actor native provider v3: exact source trim E8 field changed",
		)
	}
	find := func(o *tobj.Object) (tobj.Symbol, error) {
		var found tobj.Symbol
		count := 0
		for _, symbol := range o.Symbols {
			if symbol.Name == runtimeabi.MemoryRuntimeTrimV2Symbol {
				count++
				found = symbol
			}
		}
		if count != 1 || found.Section != tobj.SymbolSectionCodeV1 || !found.HasSignature ||
			!found.HasContractDigest || int(found.Offset) >= len(o.Code) {
			return tobj.Symbol{}, fmt.Errorf("Actor native provider v3: exact native trim symbol absent")
		}
		return found, nil
	}
	original, err := find(source)
	if err != nil {
		return RuntimeTrustedUnitV1{}, err
	}
	placed, err := find(object)
	if err != nil {
		return RuntimeTrustedUnitV1{}, err
	}
	if int64(field+4)+int64(
		int32(binary.LittleEndian.Uint32(source.Code[field:field+4])),
	) != int64(original.Offset) ||
		original.ParamSlots != placed.ParamSlots || original.ReturnSlots != placed.ReturnSlots ||
		original.ContractDigest != placed.ContractDigest {
		return RuntimeTrustedUnitV1{}, fmt.Errorf(
			"Actor native provider v3: source CALL no longer names actual trim constructor",
		)
	}
	for _, relocation := range object.Relocs {
		if relocation.At < field+4 && field < int(relocation.At)+4 {
			return RuntimeTrustedUnitV1{}, fmt.Errorf(
				"Actor native provider v3: trim field overlaps ordinary patch",
			)
		}
	}
	for _, site := range predecessor.Sites {
		if site.PatchOffset < field+4 && field < int(site.PatchOffset+uint64(site.PatchWidth)) {
			return RuntimeTrustedUnitV1{}, fmt.Errorf(
				"Actor native provider v3: trim field overlaps privileged patch",
			)
		}
	}
	delta := int64(placed.Offset) - int64(field+4)
	if delta < math.MinInt32 || delta > math.MaxInt32 {
		return RuntimeTrustedUnitV1{}, fmt.Errorf(
			"Actor native provider v3: trim target exceeds signed rel32",
		)
	}
	binary.LittleEndian.PutUint32(object.Code[field:field+4], uint32(int32(delta)))
	if int64(
		field+4,
	)+int64(
		int32(binary.LittleEndian.Uint32(object.Code[field:field+4])),
	) != int64(
		placed.Offset,
	) ||
		!bytes.Equal(object.Code[:field], predecessor.Object.Code[:field]) ||
		!bytes.Equal(object.Code[field+4:], predecessor.Object.Code[field+4:]) {
		return RuntimeTrustedUnitV1{}, fmt.Errorf(
			"Actor native provider v3: internal correction changed unrelated Code",
		)
	}
	unchanged, err := tobj.MarshalObject(predecessor.Object)
	if err != nil || !bytes.Equal(unchanged, oldWire) {
		return RuntimeTrustedUnitV1{}, fmt.Errorf("Actor native provider v3: predecessor mutated")
	}
	predecessor.Object = object
	predecessor.Object.CompilerVersion = "tetra-runtime-trusted-actor-task-memory-native-provider-" +
		"base-v3"
	predecessor.GeneratorVersion = 3
	predecessor.ClosedTargets = append(
		[]RuntimeTrustedClosedTargetV1(nil),
		predecessor.ClosedTargets...)
	predecessor.Sites = append([]RuntimeTrustedSiteV1(nil), predecessor.Sites...)
	return predecessor, nil
}

const (
	ActorRuntimeEntryBridgeSymbolV3             = "__rtm_actor_runtime_entry_bridge_v3"
	ActorRuntimeEntrySourceSymbolV3             = "__rtm_actor_runtime_entry_source_v3"
	ActorRuntimeRootBootstrapSymbolV3           = "__rtm_actor_runtime_root_bootstrap_v3"
	ActorTaskOwnerBootstrapSymbolV3             = "__rtm_actor_task_owner_bootstrap_v3"
	ActorTaskOwnerBindDescriptorSymbolV3        = "__rtm_actor_task_owner_bind_descriptor_v3"
	ActorRuntimeEntryExpectedReturnGateSymbolV3 = "__rtm_actor_runtime_entry_bridge_expected_return_" +
		"gate_v3"
)

// The gate is emitted unbound. Only a sealed, constructor-bound entry plan
// may patch its rel32 to the actual retained-entry CALL continuation. It is
// deliberately absent from ordinary object relocations and grants no permit.
type ActorRuntimeOwnerEntryGateV3 struct {
	InstructionOffset  uint32
	DisplacementOffset uint32
}

func BuildActorRuntimeOwnerNativeSuccessorV3(
	identity *runtimeabi.ActorTaskMemoryIdentityCatalogV2,
) (*tobj.Object, error) {
	if err := identity.VerifyV2(); err != nil {
		return nil, err
	}
	root, ok := identity.LeafV2(runtimeabi.ActorTaskMemoryIntegratedV2)
	if !ok || root.SuccessorDigest == ([32]byte{}) {
		return nil, fmt.Errorf("Actor Runtime native v3: exact IntegratedV2 leaf absent")
	}
	shape, ok := runtimeabi.MemoryTypedOwnerArenaDescriptorForClassV2(
		runtimeabi.MemoryTypedOwnerResolverActorTaskV2,
		1,
	)
	if !ok || shape.ArenaBytes != 3670016 || shape.RowBytes != 896 || shape.RowCount != 4096 ||
		shape.GenerationOffset != 0 || shape.StateOffset != 8 || shape.DomainOffset != 464 ||
		shape.AuthorityOffset != 472 || runtimeabi.RuntimeDomainOwnerSlotBytesV1 != 64 ||
		runtimeabi.MemoryTypedOwnerRuntimeMappingBytesV2 != 4096 {
		return nil, fmt.Errorf("Actor Runtime native v3: frozen geometry changed")
	}
	profile, err := tobj.NewObjectRequirementProfileV1("linux-x64",
		tobj.ObjectRequirementKernelMemrtV1|tobj.ObjectRequirementOwnerActorTaskV1)
	if err != nil {
		return nil, err
	}
	object := &tobj.Object{
		Target:             "linux-x64",
		Module:             "__tetra_actor_runtime_owner_native_successor_v3",
		CompilerVersion:    "tetra-actor-runtime-owner-native-successor-v3",
		RequirementProfile: &profile,
		Data:               make([]byte, 224),
	}
	c := actorNativeSourceEmitterV3{e: &x64.Emitter{}, object: object, root: root.SuccessorDigest}
	bridgeAt := len(c.e.Buf)
	if err := actorRuntimeNativeBridgeV3(&c, shape); err != nil {
		return nil, err
	}
	rootAt := len(c.e.Buf)
	if err := actorRuntimeNativeRootV3(&c); err != nil {
		return nil, err
	}
	compositeAt := len(c.e.Buf)
	if err := actorRuntimeNativeCompositeV3(&c, shape); err != nil {
		return nil, err
	}
	object.Symbols = append(object.Symbols,
		tobj.Symbol{Name: ActorRuntimeEntryBridgeSymbolV3, Section: tobj.SymbolSectionCodeV1,
			Offset: uint32(bridgeAt), HasSignature: true, ParamSlots: 1, ReturnSlots: 1},
		tobj.Symbol{Name: ActorRuntimeRootBootstrapSymbolV3, Section: tobj.SymbolSectionCodeV1,
			Offset: uint32(rootAt), HasSignature: true, ReturnSlots: 1},
		tobj.Symbol{Name: ActorTaskOwnerBootstrapSymbolV3, Section: tobj.SymbolSectionCodeV1,
			Offset: uint32(compositeAt), HasSignature: true, ReturnSlots: 1},
		tobj.Symbol{Name: ActorRuntimeEntrySourceSymbolV3, Section: tobj.SymbolSectionDataV1},
		tobj.Symbol{
			Name:    ActorTaskOwnerBindDescriptorSymbolV3,
			Section: tobj.SymbolSectionDataV1,
			Offset:  128,
		},
	)
	object.Code = c.e.Buf
	if _, err := tobj.MarshalObject(object); err != nil {
		return nil, err
	}
	return object, nil
}

func ValidateActorRuntimeOwnerNativeSuccessorV3(
	identity *runtimeabi.ActorTaskMemoryIdentityCatalogV2,
	object *tobj.Object,
) error {
	want, err := BuildActorRuntimeOwnerNativeSuccessorV3(identity)
	if err != nil {
		return err
	}
	return actorNativeExactObjectV3(object, want)
}

func ActorRuntimeOwnerNativeEntryGateV3(
	identity *runtimeabi.ActorTaskMemoryIdentityCatalogV2,
) (ActorRuntimeOwnerEntryGateV3, error) {
	object, err := BuildActorRuntimeOwnerNativeSuccessorV3(identity)
	if err != nil {
		return ActorRuntimeOwnerEntryGateV3{}, err
	}
	var gate ActorRuntimeOwnerEntryGateV3
	count := 0
	for _, symbol := range object.Symbols {
		if symbol.Name == ActorRuntimeEntryExpectedReturnGateSymbolV3 {
			count++
			gate = ActorRuntimeOwnerEntryGateV3{symbol.Offset, symbol.Offset + 3}
		}
	}
	if count != 1 {
		return ActorRuntimeOwnerEntryGateV3{}, fmt.Errorf(
			"Actor native v3: exact unbound entry gate absent",
		)
	}
	return gate, nil
}

func actorRuntimeNativeBeginV3(
	c *actorNativeSourceEmitterV3,
	own, returned string,
	frameBytes int32,
) {
	e := c.e
	c.rejected, c.corrupt = nil, nil
	e.Emit(0x55, 0x53, 0x41, 0x54, 0x41, 0x55, 0x41, 0x56)
	if frameBytes != 0 {
		e.SubRspImm32(frameBytes)
	}
	e.Emit(0xfc, 0x4d, 0x85, 0xff)
	c.rejected = append(c.rejected, e.JnzRel32())
	e.MovRaxFromRspDisp(40 + frameBytes)
	if returned == "" {
		gate := len(e.Buf)
		e.Emit(0x48, 0x8d, 0x15, 0, 0, 0, 0)
		c.object.Symbols = append(c.object.Symbols, tobj.Symbol{
			Name:    ActorRuntimeEntryExpectedReturnGateSymbolV3,
			Section: tobj.SymbolSectionCodeV1,
			Offset:  uint32(gate),
		})
	} else {
		c.leaV3(2, returned, true)
	}
	e.CmpRaxRdx()
	c.rejected = append(c.rejected, e.JnzRel32())
	e.Emit(0x80, 0x78, 0xfb, 0xe8)
	c.rejected = append(c.rejected, e.JnzRel32())
	e.Emit(0x48, 0x63, 0x48, 0xfc, 0x48, 0x01, 0xc1)
	c.leaV3(2, own, true)
	e.Emit(0x48, 0x39, 0xd1)
	c.rejected = append(c.rejected, e.JnzRel32())
	c.leaV3(3, ActorRuntimeEntrySourceSymbolV3, false)
	e.Emit(0x48, 0xf7, 0xc3, 0x3f, 0, 0, 0)
	c.rejected = append(c.rejected, e.JnzRel32())
}

func actorRuntimeNativeOwnRaxV3(c *actorNativeSourceEmitterV3, offset int32) {
	c.e.Emit(0x48, 0x8b, 0x83)
	actorChildSourceDispV2(c.e, offset)
}

func actorRuntimeNativeMovRcxV3(e *x64.Emitter, value uint64) {
	e.Emit(0x48, 0xb9)
	e.Buf = binary.LittleEndian.AppendUint64(e.Buf, value)
}

func actorRuntimeNativeOwnStateV3(c *actorNativeSourceEmitterV3, old, next uint32) {
	c.e.MovEaxImm32(old)
	c.e.MovEdxImm32(next)
	c.e.Emit(0xf0, 0x48, 0x0f, 0xb1, 0x13)
	c.corrupt = append(c.corrupt, c.e.JnzRel32())
}

func actorRuntimeNativeReturnV3(c *actorNativeSourceEmitterV3, frameBytes int32) int {
	returned := len(c.e.Buf)
	if frameBytes != 0 {
		c.e.AddRspImm32(frameBytes)
	}
	c.e.Emit(0x41, 0x5e, 0x41, 0x5d, 0x41, 0x5c, 0x5b, 0x5d, 0xc3)
	return returned
}

func actorRuntimeNativeRowV3(c *actorNativeSourceEmitterV3, state uint64) {
	e := c.e
	actorRuntimeNativeOwnRaxV3(c, 32)
	e.AddRaxImm32(128)
	c.rejected = append(c.rejected, e.JbRel32())
	e.MovRdiRax()
	c.requireLiteralV3(0, 2<<32|state, false)
	for _, field := range []struct{ row, source int32 }{{8, 40}, {16, 48}, {24, 56}} {
		e.MovRaxFromRdiDisp(field.row)
		e.Emit(0x48, 0x8b, 0x93)
		actorChildSourceDispV2(e, field.source)
		e.CmpRaxRdx()
		c.rejected = append(c.rejected, e.JnzRel32())
	}
	for word := 0; word < 4; word++ {
		c.requireLiteralV3(int32(32+8*word), binary.LittleEndian.Uint64(c.root[8*word:]), false)
	}
}

func actorRuntimeNativeBridgeV3(
	c *actorNativeSourceEmitterV3,
	shape runtimeabi.MemoryTypedOwnerArenaDescriptorV2,
) error {
	e := c.e
	actorRuntimeNativeBeginV3(c, ActorRuntimeEntryBridgeSymbolV3, "", 0)
	// The only accepted argument is the actual retained frame immediately
	// above this CALL's saved RIP. A matching numeric pair is insufficient.
	e.Emit(0x48, 0x8d, 0x44, 0x24, 48)
	e.CmpRaxRdi()
	c.rejected = append(c.rejected, e.JnzRel32())
	e.Emit(0x49, 0x89, 0xfc, 0x49, 0xf7, 0xc4, 0x3f, 0, 0, 0)
	c.rejected = append(c.rejected, e.JnzRel32())
	e.Emit(0x48, 0x89, 0xdf)
	for offset := int32(0); offset < 128; offset += 8 {
		c.requireLiteralV3(offset, 0, false)
	}
	actorRuntimeNativeOwnStateV3(c, 0, 1)
	e.Emit(0x4c, 0x89, 0xe7)
	for _, field := range []struct{ frame, source int32 }{{0, 64}, {8, 72}, {600, 32}} {
		e.MovRaxFromRdiDisp(field.frame)
		e.TestRaxRax()
		c.corrupt = append(c.corrupt, e.JzRel32())
		c.storeOwnV3(field.source)
	}
	e.MovRaxFromRdiDisp(568)
	e.TestRaxRax()
	c.corrupt = append(c.corrupt, e.JzRel32())
	e.Emit(0x49, 0x89, 0xc6)
	e.MovRdiRax()
	c.requireLiteralV3(144, 0x0e, true)
	actorRuntimeNativeOwnRaxV3(c, 32)
	e.Emit(0x48, 0xa9, 0xff, 0x0f, 0, 0)
	c.corrupt = append(c.corrupt, e.JnzRel32())
	e.AddRaxImm32(4096)
	c.corrupt = append(c.corrupt, e.JbRel32())
	actorRuntimeNativeOwnRaxV3(c, 32)
	e.MovRdiRax()
	c.requireLiteralV3(0, 2, true)
	c.requireLiteralV3(8, 1, true)
	for _, offset := range []int32{16, 24} {
		e.MovRaxFromRdiDisp(offset)
		e.TestRaxRax()
		c.corrupt = append(c.corrupt, e.JzRel32())
	}
	// This is the constructor's first and only handle-3 incarnation, not an
	// input generation. The native root claims the virgin row before issue.
	e.MovRaxImm64(1)
	c.storeOwnV3(40)
	c.callV3(ActorRuntimeRootBootstrapSymbolV3, "__rtm_actor_runtime_root_bootstrap_return_v3")
	e.TestRaxRax()
	rootFailed := e.JzRel32()
	before := len(c.rejected)
	actorRuntimeNativeRowV3(c, 2)
	c.corrupt = append(c.corrupt, c.rejected[before:]...)
	c.rejected = c.rejected[:before]
	actorRuntimeNativeOwnRaxV3(c, 8)
	e.TestRaxRax()
	c.corrupt = append(c.corrupt, e.JzRel32())
	for word := 0; word < 4; word++ {
		e.MovRaxImm64(binary.LittleEndian.Uint64(shape.LayoutDigest[8*word:]))
		c.storeOwnV3(int32(80 + 8*word))
	}
	e.Emit(0x4c, 0x89, 0xf7)
	e.MovRaxImm64(0x0f)
	e.MovMem64RdiDispRax(144)
	actorRuntimeNativeOwnStateV3(c, 1, 2)
	e.XorEaxEax()
	success := e.JmpRel32()
	rootFailureAt := len(e.Buf)
	// Root rollback retains its failed source image. It never republishes it.
	e.Emit(0x48, 0x89, 0xdf)
	c.requireLiteralV3(0, 3, true)
	failure := len(e.Buf)
	e.MovEaxImm32(1)
	returned := actorRuntimeNativeReturnV3(c, 0)
	trap := len(e.Buf)
	e.Emit(0x0f, 0x0b)
	return c.finishV3(
		failure,
		trap,
		[]struct{ from, to int }{{rootFailed, rootFailureAt}, {success, returned}},
	)
}

func actorRuntimeNativeRootV3(c *actorNativeSourceEmitterV3) error {
	e := c.e
	actorRuntimeNativeBeginV3(
		c,
		ActorRuntimeRootBootstrapSymbolV3,
		"__rtm_actor_runtime_root_bootstrap_return_v3",
		32,
	)
	e.Emit(0x48, 0x89, 0xdf)
	c.requireLiteralV3(0, 1, false)
	c.requireLiteralV3(40, 1, false)
	for _, offset := range []int32{8, 16, 24, 48, 56, 80, 88, 96, 104, 112, 120} {
		c.requireLiteralV3(offset, 0, false)
	}
	actorRuntimeNativeOwnRaxV3(c, 32)
	e.AddRaxImm32(128)
	c.rejected = append(c.rejected, e.JbRel32())
	e.MovRdiRax()
	c.requireLiteralV3(0, 2<<32, false)
	for offset := int32(8); offset < 64; offset += 8 {
		c.requireLiteralV3(offset, 0, false)
	}
	e.MovRaxImm64(2 << 32)
	actorRuntimeNativeMovRcxV3(e, 2<<32|1)
	e.Emit(0xf0, 0x48, 0x0f, 0xb1, 0x0f)
	c.rejected = append(c.rejected, e.JnzRel32())
	actorRuntimeNativeOwnRaxV3(c, 40)
	e.MovMem64RdiDispRax(8)
	for word := 0; word < 4; word++ {
		e.MovRaxImm64(binary.LittleEndian.Uint64(c.root[8*word:]))
		e.MovMem64RdiDispRax(int32(32 + 8*word))
	}
	actorRuntimeNativeOwnRaxV3(c, 64)
	e.MovRdiRax()
	actorRuntimeNativeOwnRaxV3(c, 72)
	e.MovRsiRax()
	e.MovEdxImm32(uint32(runtimeabi.MemoryDomainExternalV2))
	e.MovEcxImm32(uint32(runtimeabi.MemoryDomainOwnerRuntimeV2))
	e.MovR8dImm32(3)
	e.Emit(0x4c, 0x8b, 0x8b)
	actorChildSourceDispV2(e, 40)
	e.MovRaxImm64(536870912)
	e.MovMem64RspDispRax(0)
	e.Emit(0x48, 0x8d, 0x43, 48)
	e.MovMem64RspDispRax(8)
	c.callV3("__rtm_actor_runtime_domain_open_v3", "__rtm_actor_runtime_domain_open_return_v3")
	e.TestRaxRax()
	openFailed := e.JnzRel32()
	actorRuntimeNativeOwnRaxV3(c, 32)
	e.AddRaxImm32(128)
	e.MovRdiRax()
	for _, field := range []struct{ source, row int32 }{{48, 16}, {56, 24}} {
		actorRuntimeNativeOwnRaxV3(c, field.source)
		e.TestRaxRax()
		c.corrupt = append(c.corrupt, e.JzRel32())
		e.MovMem64RdiDispRax(field.row)
	}
	e.MovRaxImm64(2<<32 | 1)
	actorRuntimeNativeMovRcxV3(e, 2<<32|2)
	e.Emit(0xf0, 0x48, 0x0f, 0xb1, 0x0f)
	c.corrupt = append(c.corrupt, e.JnzRel32())
	c.callV3(ActorTaskOwnerBootstrapSymbolV3, "__rtm_actor_task_owner_bootstrap_return_v3")
	e.TestRaxRax()
	ownerFailed := e.JzRel32()
	success := e.JmpRel32()
	ownerFailureAt := len(e.Buf)
	actorRuntimeNativeOwnRaxV3(c, 32)
	e.AddRaxImm32(128)
	e.MovRdiRax()
	e.MovRaxImm64(2<<32 | 2)
	actorRuntimeNativeMovRcxV3(e, 2<<32|3)
	e.Emit(0xf0, 0x48, 0x0f, 0xb1, 0x0f)
	c.corrupt = append(c.corrupt, e.JnzRel32())
	actorRuntimeNativeOwnRaxV3(c, 48)
	e.MovRdiRax()
	actorRuntimeNativeOwnRaxV3(c, 56)
	e.MovRsiRax()
	e.MovEdxImm32(uint32(runtimeabi.MemoryDomainOwnerRuntimeV2))
	e.MovEcxImm32(3)
	e.Emit(0x4c, 0x8b, 0x83)
	actorChildSourceDispV2(e, 40)
	c.callV3("__rtm_actor_runtime_domain_close_v3", "__rtm_actor_runtime_domain_close_return_v3")
	e.TestRaxRax()
	c.corrupt = append(c.corrupt, e.JnzRel32())
	actorRuntimeNativeOwnRaxV3(c, 32)
	e.AddRaxImm32(128)
	e.MovRdiRax()
	e.XorEaxEax()
	e.MovMem64RdiDispRax(16)
	e.MovMem64RdiDispRax(24)
	c.storeOwnV3(48)
	c.storeOwnV3(56)
	closed := e.JmpRel32()
	openFailureAt := len(e.Buf)
	e.Emit(0x48, 0x89, 0xdf)
	c.requireLiteralV3(48, 0, true)
	c.requireLiteralV3(56, 0, true)
	actorRuntimeNativeOwnRaxV3(c, 32)
	e.AddRaxImm32(128)
	e.MovRdiRax()
	e.MovRaxImm64(2<<32 | 1)
	actorRuntimeNativeMovRcxV3(e, 2<<32|4)
	e.Emit(0xf0, 0x48, 0x0f, 0xb1, 0x0f)
	c.corrupt = append(c.corrupt, e.JnzRel32())
	rolledBack := len(e.Buf)
	actorRuntimeNativeOwnStateV3(c, 1, 3)
	failure := len(e.Buf)
	e.XorEaxEax()
	returned := actorRuntimeNativeReturnV3(c, 32)
	trap := len(e.Buf)
	e.Emit(0x0f, 0x0b)
	return c.finishV3(failure, trap, []struct{ from, to int }{
		{
			openFailed,
			openFailureAt,
		},
		{ownerFailed, ownerFailureAt},
		{closed, rolledBack},
		{success, returned},
	})
}

func actorRuntimeNativeCompositeV3(
	c *actorNativeSourceEmitterV3,
	shape runtimeabi.MemoryTypedOwnerArenaDescriptorV2,
) error {
	e := c.e
	actorRuntimeNativeBeginV3(
		c,
		ActorTaskOwnerBootstrapSymbolV3,
		"__rtm_actor_task_owner_bootstrap_return_v3",
		0,
	)
	e.Emit(0x48, 0x89, 0xdf)
	c.requireLiteralV3(0, 1, false)
	c.requireLiteralV3(8, 0, false)
	c.requireLiteralV3(16, 0, false)
	c.requireLiteralV3(24, 0, false)
	actorRuntimeNativeRowV3(c, 2)
	e.Emit(0x31, 0xff)
	e.MovEsiImm32(shape.ArenaBytes)
	e.MovEdxImm32(3)
	e.MovR10dImm32(0x22)
	e.Emit(0x49, 0xc7, 0xc0, 0xff, 0xff, 0xff, 0xff, 0x45, 0x31, 0xc9)
	e.MovEaxImm32(9)
	e.Syscall()
	e.TestRaxRax()
	mmapFailed := e.JlRel32()
	e.Emit(0x49, 0x89, 0xc5)
	e.TestRaxRax()
	cleanup := []int{e.JzRel32()}
	e.Emit(0x48, 0xa9, 0xff, 0x0f, 0, 0)
	cleanup = append(cleanup, e.JnzRel32())
	e.AddRaxImm32(int32(shape.ArenaBytes))
	cleanup = append(cleanup, e.JbRel32())
	e.Emit(0x4c, 0x89, 0xef)
	e.MovEcxImm32(shape.ArenaBytes / 8)
	e.XorEaxEax()
	e.Emit(0xf3, 0x48, 0xaf)
	cleanup = append(cleanup, e.JnzRel32())
	plan := actorNativeRegionV3{0, 4096, 896, []actorNativeWordV3{
		{offset: 0, value: 1}, {offset: 8, value: 0x10000},
		{offset: 96, value: 0x10}, {offset: 360, value: 0x100}, {offset: 512, value: 1},
	}}
	if err := c.regionV3(plan, false); err != nil {
		return err
	}
	before := len(c.rejected)
	if err := c.regionV3(plan, true); err != nil {
		return err
	}
	cleanup = append(cleanup, c.rejected[before:]...)
	c.rejected = c.rejected[:before]
	e.Emit(0x4c, 0x89, 0xe8)
	c.storeOwnV3(8)
	e.MovRaxImm64(uint64(shape.ArenaBytes))
	c.storeOwnV3(16)
	e.MovRaxImm64(1)
	c.storeOwnV3(24)
	// Publish the unchanged physical composite shape only after the complete
	// mapping census. The genuine binder checks these words before publication.
	for word := 0; word < 4; word++ {
		e.MovRaxImm64(binary.LittleEndian.Uint64(shape.LayoutDigest[8*word:]))
		c.storeOwnV3(int32(80 + 8*word))
	}
	c.leaV3(12, ActorTaskOwnerBindDescriptorSymbolV3, false)
	e.Emit(0x4c, 0x89, 0xe7)
	for offset := int32(0); offset < 96; offset += 8 {
		c.requireLiteralV3(offset, 0, true)
	}
	fields := [12]uint64{
		uint64(
			runtimeabi.MemoryTypedOwnerDirectoryEntryBytesV2,
		)<<32 | uint64(
			runtimeabi.MemoryTypedOwnerDirectoryABIVersionV2,
		),
		uint64(shape.OwnerKindMask)<<32 | uint64(shape.ResolverClass),
		0,
		0,
		uint64(shape.RowBytes)<<32 | uint64(shape.ArenaBytes),
		uint64(shape.StateOffset)<<32 | uint64(shape.RowCount),
		uint64(shape.DomainOffset)<<32 | uint64(shape.GenerationOffset),
		uint64(shape.ResolverProfile)<<32 | uint64(shape.AuthorityOffset),
	}
	for word := 0; word < 4; word++ {
		fields[8+word] = binary.LittleEndian.Uint64(shape.LayoutDigest[8*word:])
	}
	for word, value := range fields {
		switch word {
		case 2:
			e.Emit(0x4c, 0x89, 0xe8)
		case 3:
			actorRuntimeNativeOwnRaxV3(c, 40)
		default:
			e.MovRaxImm64(value)
		}
		e.MovMem64RdiDispRax(int32(word * 8))
	}
	e.MovEsiImm32(96)
	c.callV3("__rtm_actor_task_typed_owner_bind_v3", "__rtm_actor_task_typed_owner_bind_return_v3")
	e.TestRaxRax()
	cleanup = append(cleanup, e.JnzRel32())
	e.Emit(0x4c, 0x89, 0xe8)
	success := e.JmpRel32()
	cleanupAt := len(e.Buf)
	e.Emit(0x4c, 0x89, 0xef)
	e.MovEsiImm32(shape.ArenaBytes)
	e.MovEaxImm32(11)
	e.Syscall()
	e.TestRaxRax()
	c.corrupt = append(c.corrupt, e.JnzRel32())
	e.XorEaxEax()
	for _, offset := range []int32{8, 16, 24} {
		c.storeOwnV3(offset)
	}
	failure := len(e.Buf)
	e.XorEaxEax()
	returned := actorRuntimeNativeReturnV3(c, 0)
	trap := len(e.Buf)
	e.Emit(0x0f, 0x0b)
	for _, at := range cleanup {
		if err := x64.PatchRel32(e.Buf, at, cleanupAt); err != nil {
			return err
		}
	}
	return c.finishV3(
		failure,
		trap,
		[]struct{ from, to int }{{mmapFailed, failure}, {success, returned}},
	)
}
