package execkernel

import (
	"bytes"
	"encoding/binary"
	"testing"

	"tetra_language/compiler/internal/buildruntime/trustedunits"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

func TestActorDeadlineOwnerBindV3ClosedConstruction(t *testing.T) {
	identity, bindings := actorRetainedCatalogsForTestV2(t)
	c, err := BuildActorDeadlineOwnerBindNativeCandidateV3(identity, bindings)
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateActorDeadlineOwnerBindNativeCandidateV3(c, identity, bindings); err != nil {
		t.Fatal(err)
	}
	o, err := c.ObjectV3()
	if err != nil {
		t.Fatal(err)
	}
	s := c.EntrySitesV3()
	if len(o.Data) != 0 || o.BSSBytes != 0 || string(o.RData) != actorDeadlineOwnerBindPrefixV3 ||
		s.EntryOffset != 0 ||
		s.IncomingReturnSymbol != ActorDeadlineOwnerBindIncomingReturnSymbolV3 ||
		binary.LittleEndian.Uint64(
			o.Code[s.ExpectedContinuationImmediate:s.ExpectedContinuationImmediate+8],
		) != 0 {
		t.Fatal("private no-Data binder introduced prebound authority")
	}
	entry := 0
	returned := map[string]uint32{}
	for _, symbol := range o.Symbols {
		if symbol.Name == ActorDeadlineOwnerBindSymbolV3 {
			entry++
			if !symbol.HasSignature || symbol.ParamSlots != 0 || symbol.ReturnSlots != 1 ||
				symbol.Section != tobj.SymbolSectionCodeV1 {
				t.Fatal("binder is not a real noarg status entry")
			}
		}
		returned[symbol.Name] = symbol.Offset
	}
	if entry != 1 {
		t.Fatal("exact Kernel binder absent")
	}
	contract, abi := trustedunits.ActorLifecycleCoordinatorOwnerLiveWitnessGetterDigestsV3()
	for index, call := range s.Calls {
		want := ActorDeadlineOwnerBindLiveBeginReturnSymbolV3
		if index == 1 {
			want = ActorDeadlineOwnerBindLiveEndReturnSymbolV3
		}
		if call.TargetSymbol != trustedunits.ActorLifecycleCoordinatorOwnerLiveWitnessGetterSymbolV3 ||
			call.ReturnSymbol != want ||
			call.ContractDigest != contract ||
			call.CallABIDigest != abi ||
			o.Code[call.CallDisplacement-1] != 0xe8 ||
			binary.LittleEndian.Uint32(o.Code[call.CallDisplacement:call.CallDisplacement+4]) != 0 ||
			binary.LittleEndian.Uint64(
				o.Code[call.ExpectedTargetImmediate:call.ExpectedTargetImmediate+8],
			) != 0 ||
			returned[want] != call.CallDisplacement+4 {
			t.Fatal("fresh live getter is not an actual fixed zero-gated E8")
		}
	}
	if _, ok := returned[ActorDeadlineOwnerBindIncomingReturnSymbolV3]; ok {
		t.Fatal("binder fabricated its issuer's caller continuation")
	}
	for _, reloc := range o.Relocs {
		if reloc.Kind == tobj.RelocCallRel32 || reloc.Kind == tobj.RelocBSSDisp32 {
			t.Fatal("binder added an arbitrary external call or BSS origin")
		}
	}
	if _, err := BuildActorDeadlineOwnerBindNativeCandidateV3(nil, bindings); err == nil {
		t.Fatal("missing identity accepted")
	}
	if ValidateActorDeadlineOwnerBindNativeCandidateV3(nil, identity, bindings) == nil {
		t.Fatal("missing candidate accepted")
	}
}

func TestActorDeadlineOwnerBindV3OriginsBeforeDataAndNoFrameInput(t *testing.T) {
	identity, bindings := actorRetainedCatalogsForTestV2(t)
	c, err := BuildActorDeadlineOwnerBindNativeCandidateV3(identity, bindings)
	if err != nil {
		t.Fatal(err)
	}
	o, err := c.ObjectV3()
	if err != nil {
		t.Fatal(err)
	}
	s := c.EntrySitesV3()
	if s.TargetPreflightEndOffset >= s.DataPreflightEndOffset ||
		s.DataPreflightEndOffset >= s.Calls[0].ExpectedTargetImmediate ||
		s.Calls[0].CallDisplacement >= s.FirstMappingReadOffset ||
		s.FirstMappingReadOffset >= s.ScopeOwnerDigestCallDisplacement {
		t.Fatal("partial target construction can read native Data or a VMA first")
	}
	// Decode the two actual future-target reads in the finite prefix. They
	// must point to this emitter's exact zero MOVABS, not caller Data markers.
	prefix := o.Code[:s.TargetPreflightEndOffset]
	seen := 0
	for at := 0; at+7 <= len(prefix); at++ {
		if !bytes.Equal(prefix[at:at+3], []byte{0x4c, 0x8b, 0x1d}) {
			continue
		}
		target := int64(at+7) + int64(int32(binary.LittleEndian.Uint32(prefix[at+3:at+7])))
		if seen >= len(s.Calls) || target != int64(s.Calls[seen].ExpectedTargetImmediate) {
			t.Fatal("preflight uses an unowned expected-target field")
		}
		seen++
	}
	if seen != 2 {
		t.Fatal("both future getter gates are not preflighted")
	}
	// No R12 or captured frame pointer is an input. Actual pointer relocations
	// name only the fixed issued source/Global/witness origins and own prefix.
	allowed := map[string]bool{
		actorRuntimeEntrySourceV3:            true,
		actorChildrenCoordinatorSourceV3:     true,
		actorDeadlineOwnerIssuerSourceV3:     true,
		"__tetra_kernel_runtime_global_v1":   true,
		ActorRetainedMainSourceSymbolV2:      true,
		actorLifecycleWitnessDataV3:          true,
		actorDeadlineOwnerBindPrefixSymbolV3: true,
	}
	for kind := 1; kind <= 6; kind++ {
		allowed["__rtm_actor_child_source_0"+string(rune('0'+kind))+"_v3"] = true
	}
	for _, reloc := range o.Relocs {
		if !allowed[reloc.Name] || reloc.Addend != 0 {
			t.Fatal("caller-selected native source or range")
		}
	}
	if !bytes.Equal(
		o.Code[s.NormalEpilogueOffset:s.NormalEpilogueOffset+3],
		[]byte{0x48, 0x81, 0xc4},
	) ||
		binary.LittleEndian.Uint32(
			o.Code[s.NormalEpilogueOffset+3:s.NormalEpilogueOffset+7],
		) != actorDeadlineOwnerBindScratchBytesV3 ||
		!bytes.Equal(
			o.Code[s.NormalEpilogueOffset+7:s.NormalEpilogueOffset+15],
			[]byte{0x41, 0x5e, 0x41, 0x5d, 0x41, 0x5c, 0x5b, 0x5d},
		) {
		t.Fatal("refusal does not retain normal stack and saved registers")
	}
}

func TestActorDeadlineOwnerBindV3ConditionalNodeAndRetainedProtocols(t *testing.T) {
	identity, bindings := actorRetainedCatalogsForTestV2(t)
	c, err := BuildActorDeadlineOwnerBindNativeCandidateV3(identity, bindings)
	if err != nil {
		t.Fatal(err)
	}
	o, err := c.ObjectV3()
	if err != nil {
		t.Fatal(err)
	}
	s := c.EntrySitesV3()
	if s.ScopeOwnerDigestCallDisplacement >= s.ScopeOwnerDigestVerifiedOffset ||
		s.ScopeOwnerDigestVerifiedOffset != s.ScopeCensusOffset ||
		s.InitialNodeCensusEndOffset >= s.NodeClaimCASOffset ||
		s.NodeClaimCASOffset >= s.NodeOwnerStoreOffset ||
		s.NodeOwnerStoreOffset >= s.Calls[1].ExpectedTargetImmediate ||
		s.Calls[1].CallDisplacement >= s.FinalNodeCensusOffset ||
		s.FinalNodeCensusOffset >= s.NodePublishCASOffset ||
		s.NodePublishCASOffset >= s.FinalPublicationRecheckOffset {
		t.Fatal("mutable scope access, claim or fresh final recheck order differs")
	}
	actorDeadlineOwnerBindAssertDigestBoundaryForTestV3(t, o.Code, s)
	for _, test := range []struct {
		at   uint32
		want uint64
	}{{s.NodeClaimExpectedImmediate, 0x100}, {s.NodeClaimValueImmediate, 0x201},
		{s.NodePublishExpectedImmediate, 0x201}, {s.NodePublishValueImmediate, 0x202}} {
		if binary.LittleEndian.Uint64(o.Code[test.at:test.at+8]) != test.want {
			t.Fatal("first native bind changed or wrapped the frozen epoch")
		}
	}
	for _, at := range []uint32{s.NodeClaimCASOffset, s.NodePublishCASOffset} {
		if !bytes.Equal(o.Code[at:at+7], []byte{0xf0, 0x49, 0x0f, 0xb1, 0x0e, 0x0f, 0x85}) {
			t.Fatal("node bind is not full conditional CAS with immediate refusal")
		}
	}
	if !bytes.Equal(
		o.Code[s.NodeOwnerStoreOffset:s.NodeOwnerStoreOffset+3],
		[]byte{0x49, 0x89, 0x86},
	) ||
		binary.LittleEndian.Uint32(o.Code[s.NodeOwnerStoreOffset+3:s.NodeOwnerStoreOffset+7]) != 120 {
		t.Fatal("claimed node does not store exact full owner at120")
	}
	image := actorDeadlineColdImageV3()
	node := image[actorDeadlineCoordinatorNodeOffsetV3 : actorDeadlineCoordinatorNodeOffsetV3+128]
	if binary.LittleEndian.Uint64(node[0:8]) != 0x100 || binary.LittleEndian.Uint64(node[8:16]) != 4 ||
		binary.LittleEndian.Uint64(
			node[48:56],
		) != 4 || binary.LittleEndian.Uint64(node[88:96]) != 1<<16 ||
		binary.LittleEndian.Uint64(node[120:128]) != 0 {
		t.Fatal("actual source06 virgin node differs")
	}
	layout := runtimeabi.ExecutionKernelLayoutDigestBytesV1()
	if !bytes.Equal(image[56:88], layout[:]) {
		t.Fatal("actual service digest range differs")
	}
	if len(c.initialNodeRefusalBranches) == 0 {
		t.Fatal("real cold node census has no branch inventory")
	}
	for _, at := range c.initialNodeRefusalBranches {
		if at < s.InitialNodeCensusOffset || at+4 > s.InitialNodeCensusEndOffset {
			t.Fatal("census record is not from its actual block")
		}
	}
	if binary.LittleEndian.Uint32(
		o.Code[s.RefusalReturnOffset+1:s.RefusalReturnOffset+5],
	) != uint32(
		runtimeabi.ExecStatusBusyV1,
	) {
		t.Fatal("partial claim does not remain BUSY")
	}
}

// The digest-verified end and the mutable-census start are the same emitted
// boundary. Decode the complete intervening digest/full-owner checks and the
// first root24 read. Equality cannot hide an unchecked read or a bypass.
func actorDeadlineOwnerBindAssertDigestBoundaryForTestV3(
	t *testing.T,
	code []byte,
	s ActorDeadlineOwnerBindNativeSitesV3,
) {
	t.Helper()
	if s.ScopeOwnerDigestVerifiedOffset != s.ScopeCensusOffset ||
		s.ScopeCensusOffset >= s.InitialNodeCensusOffset ||
		s.InitialNodeCensusOffset >= s.InitialNodeCensusEndOffset ||
		s.InitialNodeCensusEndOffset >= s.NodeClaimCASOffset {
		t.Fatal("the source-recorded adjacent boundary can bypass node census/claim")
	}
	cursor := s.ScopeOwnerDigestCallDisplacement + 4
	exact := func(want []byte) {
		t.Helper()
		if uint64(cursor)+uint64(len(want)) > uint64(len(code)) ||
			!bytes.Equal(code[cursor:cursor+uint32(len(want))], want) {
			t.Fatalf("actual digest/scope instruction differs at %d", cursor)
		}
		cursor += uint32(len(want))
	}
	refusal := func() {
		t.Helper()
		exact([]byte{0x0f, 0x85})
		if cursor+4 > uint32(len(code)) ||
			int64(
				cursor+4,
			)+int64(
				int32(binary.LittleEndian.Uint32(code[cursor:cursor+4])),
			) != int64(
				s.RefusalReturnOffset,
			) {
			t.Fatal("digest/full-owner mismatch can continue into mutable scope state")
		}
		cursor += 4
	}
	load := func(op []byte, offset uint32) {
		exact(binary.LittleEndian.AppendUint32(append([]byte(nil), op...), offset))
	}
	equal := func() { exact([]byte{0x48, 0x39, 0xd0}); refusal() }
	word := func(offset uint32, value uint64, wide bool) {
		op := []byte{0x48, 0x8b, 0x85}
		if !wide {
			op = []byte{0x8b, 0x85}
		}
		load(op, offset)
		exact(binary.LittleEndian.AppendUint64([]byte{0x48, 0xba}, value))
		equal()
	}
	// The real local SHA status is checked before all four digest words.
	exact([]byte{0x48, 0x85, 0xc0})
	refusal()
	load([]byte{0x48, 0x8b, 0xac, 0x24}, 232)
	load([]byte{0x48, 0x8b, 0x9c, 0x24}, 112)
	for offset := uint32(0); offset < 32; offset += 8 {
		load([]byte{0x48, 0x8b, 0x85}, 192+offset)
		load([]byte{0x48, 0x8b, 0x94, 0x24}, actorDeadlineOwnerBindDigestV3+offset)
		equal()
		load([]byte{0x48, 0x8b, 0x83}, 80+offset)
		load([]byte{0x48, 0x8b, 0x95}, 192+offset)
		equal()
	}
	// The exact ACTIVE scope identity, NONPOINTER4097, full generation and
	// coordinator kind must all pass before the mutable root/list census.
	load([]byte{0x48, 0x8b, 0xac, 0x24}, 232)
	word(0, 0x10002, true)
	word(8, 4097, true)
	load([]byte{0x48, 0x8b, 0x85}, 16)
	load([]byte{0x48, 0x8b, 0x94, 0x24}, 224)
	equal()
	word(120, 3, false)
	if cursor != s.ScopeOwnerDigestVerifiedOffset {
		t.Fatal("verified boundary is detached from the real conditional full-owner tail")
	}
	// The next instruction derives the real Scope owner base. The following
	// read is its first mutable root field at24, followed by refusal on nonzero.
	load([]byte{0x48, 0x8b, 0xac, 0x24}, 232)
	word(24, 0, true)
	if cursor > s.InitialNodeCensusOffset {
		t.Fatal("root24 census is not before the native node claim")
	}
}

func TestActorDeadlineOwnerBindV3TLSBeforeRuntimeRead(t *testing.T) {
	identity, bindings := actorRetainedCatalogsForTestV2(t)
	c, err := BuildActorDeadlineOwnerBindNativeCandidateV3(identity, bindings)
	if err != nil {
		t.Fatal(err)
	}
	o, err := c.ObjectV3()
	if err != nil {
		t.Fatal(err)
	}
	s := c.EntrySitesV3()
	if s.Calls[0].CallDisplacement >= s.TLSOriginReadOffset ||
		s.TLSOriginReadOffset >= s.TLSRangeCheckStartOffset ||
		s.TLSRangeCheckStartOffset >= s.TLSRangeCheckEndOffset ||
		s.TLSRangeCheckEndOffset != s.TLSFirstReadOffset ||
		s.TLSFirstReadOffset >= s.TLSContextEndOffset ||
		s.TLSContextEndOffset >= s.FirstMappingReadOffset {
		t.Fatal("the complete attached TLS proof does not dominate the first Runtime mapping read")
	}
	// The only TLS range input is binding40 in the canonical owned Global.
	// Actual frame/R12/issuer fields cannot select the range checked below.
	wantOrigin := []byte{0x4d, 0x8b, 0x98}
	wantOrigin = binary.LittleEndian.AppendUint32(wantOrigin, 40)
	if !bytes.Equal(o.Code[s.TLSOriginReadOffset:s.TLSRangeCheckStartOffset], wantOrigin) ||
		binary.LittleEndian.Uint64(
			o.Code[s.TLSUpperBoundImmediate:s.TLSUpperBoundImmediate+8],
		) != uint64(
			1,
		)<<47 ||
		!bytes.Equal(
			o.Code[s.TLSUpperBoundImmediate+8:s.TLSUpperBoundImmediate+13],
			[]byte{0x48, 0x39, 0xd0, 0x0f, 0x87},
		) ||
		!bytes.Equal(
			o.Code[s.TLSFirstReadOffset:s.TLSFirstReadOffset+7],
			[]byte{0x49, 0x8b, 0x83, 0, 0, 0, 0},
		) {
		t.Fatal("actual TLS origin, canonical exclusive-end check or first dereference differs")
	}
	target := func(at uint32) int64 {
		return int64(at+4) + int64(
			int32(binary.LittleEndian.Uint32(o.Code[at:at+4])),
		)
	}
	for index, at := range s.TLSRangeRefusalDisplacements {
		want := []byte{0x0f, []byte{0x84, 0x85, 0x82, 0x87}[index]}
		if at < s.TLSRangeCheckStartOffset+2 || at+4 > s.TLSRangeCheckEndOffset ||
			!bytes.Equal(o.Code[at-2:at], want) || target(at) != int64(s.RefusalReturnOffset) {
			t.Fatal("zero, alignment, overflow or canonical TLS failure can reach a dependent read")
		}
	}
	expected := []actorDeadlineOwnerBindSpanV3{
		{96, 128},
		{104, 64},
		{112, 128},
		{120, runtimeabi.KernelRuntimeGlobalBytesV1},
		{
			128,
			896,
		},
		{136, 128},
		{184, actorDeadlineOwnerBindScratchBytesV3 + actorDeadlineOwnerBindSHAStackBytesV3 + 48},
	}
	for kind := 1; kind <= 6; kind++ {
		size := uint32(128)
		if kind == 6 {
			size = 192
		}
		expected = append(expected, actorDeadlineOwnerBindSpanV3{int32((kind - 1) * 8), size})
	}
	expected = append(
		expected,
		actorDeadlineOwnerBindSpanV3{144, 4096},
		actorDeadlineOwnerBindSpanV3{152, 3670016},
	)
	for kind := runtimeabi.MemoryActorChildKindV1(1); kind <= 6; kind++ {
		b, _ := bindings.BindingV2(kind)
		expected = append(
			expected,
			actorDeadlineOwnerBindSpanV3{48 + int32(kind-1)*8, uint32(b.ParentDescriptor.Extent)},
		)
	}
	if len(expected) != len(s.TLSAliasChecks) {
		t.Fatal("an owned Data/stack/VMA TLS alias range is missing")
	}
	previous := s.TLSRangeRefusalDisplacements[3] + 4
	for index, check := range s.TLSAliasChecks {
		flow := check.Flow
		if check.OtherStackSlot != expected[index].slot ||
			check.OtherBytes != expected[index].bytes ||
			check.OtherLoadOffset != previous ||
			flow.CompareOffset != check.OtherLoadOffset+8 ||
			flow.BelowDisplacement != flow.CompareOffset+5 ||
			flow.AboveOverlapRefusalDisplacement != flow.BelowDisplacement+18 ||
			flow.DoneDisplacement != flow.AboveOverlapRefusalDisplacement+5 ||
			flow.BelowOffset != flow.DoneDisplacement+4 ||
			flow.BelowOverlapRefusalDisplacement != flow.BelowOffset+14 ||
			flow.EndOffset != flow.BelowOverlapRefusalDisplacement+4 ||
			flow.EndOffset > s.TLSFirstReadOffset {
			t.Fatal("actual finite alias CFG omits or bypasses a complete owned range")
		}
		load := []byte{0x4c, 0x8b, 0xb4, 0x24}
		load = binary.LittleEndian.AppendUint32(load, uint32(check.OtherStackSlot))
		above := []byte{0x4c, 0x89, 0xf0, 0x48, 0x05}
		above = binary.LittleEndian.AppendUint32(above, check.OtherBytes)
		above = append(above, 0x49, 0x39, 0xc3, 0x0f, 0x82)
		below := []byte{0x4c, 0x89, 0xd8, 0x48, 0x05}
		below = binary.LittleEndian.AppendUint32(below, runtimeabi.MemrtTLSSlotBytesV1)
		below = append(below, 0x49, 0x39, 0xc6, 0x0f, 0x82)
		if !bytes.Equal(o.Code[check.OtherLoadOffset:flow.CompareOffset], load) ||
			!bytes.Equal(
				o.Code[flow.CompareOffset:flow.BelowDisplacement],
				[]byte{0x4d, 0x39, 0xf3, 0x0f, 0x82},
			) ||
			!bytes.Equal(o.Code[flow.BelowDisplacement+4:flow.AboveOverlapRefusalDisplacement], above) ||
			!bytes.Equal(
				o.Code[flow.BelowOffset:flow.BelowOverlapRefusalDisplacement],
				below,
			) || o.Code[flow.DoneDisplacement-1] != 0xe9 ||
			target(
				flow.BelowDisplacement,
			) != int64(
				flow.BelowOffset,
			) || target(flow.DoneDisplacement) != int64(flow.EndOffset) ||
			target(
				flow.AboveOverlapRefusalDisplacement,
			) != int64(
				s.RefusalReturnOffset,
			) || target(flow.BelowOverlapRefusalDisplacement) != int64(s.RefusalReturnOffset) {
			t.Fatal("an actual alias branch can skip another range or reach the Runtime read after overlap")
		}
		previous = flow.EndOffset
	}
	if previous != s.TLSRangeCheckEndOffset {
		t.Fatal("last alias range is not immediately before the first TLS read")
	}
	// The first mapping clause is the real whole Runtime-row copy, after all
	// preflight and TLS field reads. Source-owned scalars are not that VMA.
	runtimeRead := []byte{0x48, 0x8b, 0xb4, 0x24}
	runtimeRead = binary.LittleEndian.AppendUint32(runtimeRead, 232)
	if !bytes.Equal(o.Code[s.FirstMappingReadOffset:s.FirstMappingReadOffset+8], runtimeRead) {
		t.Fatal("first mapping record is detached from actual Runtime read")
	}
}

func TestActorDeadlineOwnerBindV3DetachedViewsAndReplay(t *testing.T) {
	identity, bindings := actorRetainedCatalogsForTestV2(t)
	c, err := BuildActorDeadlineOwnerBindNativeCandidateV3(identity, bindings)
	if err != nil {
		t.Fatal(err)
	}
	o, err := c.ObjectV3()
	if err != nil {
		t.Fatal(err)
	}
	o.Code[0] ^= 1
	o.RData[0] ^= 1
	fresh, err := c.ObjectV3()
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(o.Code, fresh.Code) || bytes.Equal(o.RData, fresh.RData) {
		t.Fatal("returned object aliases owner")
	}
	s := c.EntrySitesV3()
	s.Calls[0].ExpectedTargetImmediate++
	if s == c.EntrySitesV3() {
		t.Fatal("returned call record aliases owner")
	}
	for _, edit := range []func(*ActorDeadlineOwnerBindNativeCandidateV3){
		func(v *ActorDeadlineOwnerBindNativeCandidateV3) { v.sites.ExpectedContinuationImmediate++ },
		func(v *ActorDeadlineOwnerBindNativeCandidateV3) { v.sites.Calls[0].CallDisplacement++ },
		func(v *ActorDeadlineOwnerBindNativeCandidateV3) { v.sites.Calls[1].ContractDigest[0] ^= 1 },
		func(v *ActorDeadlineOwnerBindNativeCandidateV3) { v.sites.NodeClaimCASOffset++ },
		func(v *ActorDeadlineOwnerBindNativeCandidateV3) { v.sites.NodeOwnerStoreOffset++ },
		func(v *ActorDeadlineOwnerBindNativeCandidateV3) { v.sites.TLSOriginReadOffset++ },
		func(v *ActorDeadlineOwnerBindNativeCandidateV3) { v.sites.TLSAliasChecks[20].Flow.EndOffset++ },
		func(v *ActorDeadlineOwnerBindNativeCandidateV3) {
			v.initialNodeRefusalBranches = append([]uint32(nil), v.initialNodeRefusalBranches...)
			v.initialNodeRefusalBranches[0]++
		},
		func(v *ActorDeadlineOwnerBindNativeCandidateV3) { v.identityDigest[0] ^= 1 },
		func(v *ActorDeadlineOwnerBindNativeCandidateV3) { v.wire[0] ^= 1 },
	} {
		changed := *c
		changed.wire = append([]byte(nil), c.wire...)
		edit(&changed)
		if ValidateActorDeadlineOwnerBindNativeCandidateV3(&changed, identity, bindings) == nil {
			t.Fatal("unreplayed binder accepted")
		}
	}
}
