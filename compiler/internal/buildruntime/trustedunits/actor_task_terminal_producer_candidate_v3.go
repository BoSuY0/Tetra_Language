package trustedunits

import (
	"bytes"
	"encoding/binary"
	"fmt"

	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

const (
	ActorTaskTerminalNativeSymbolV3  = "__rtm_actor_task_terminal_native_v3"
	ActorTaskTerminalScratchSymbolV3 = "__rtm_actor_terminal_scratch_v3"
	actorTerminalBridgeV3            = "__rtm_actor_runtime_entry_source_v3"
	actorTerminalCoordinatorV3       = "__rtm_actor_children_coordinator_source_v3"
	actorTerminalScratchBytesV3      = 16_384
	actorTerminalSourceScratchV3     = 6592
	actorTerminalCensusScratchV3     = 10688
	actorTerminalHashWorkingV3       = 10816
	// Memory owns content hashes at working offsets0..191. These six partial
	// census results and the streaming context occupy distinct private bytes.
	actorTerminalCensusResultsV3   = actorTerminalHashWorkingV3 + 192
	actorTerminalStreamContextV3   = actorTerminalHashWorkingV3 + 384
	actorTerminalStreamBytesV3     = 512
	actorTerminalStreamUsedV3      = 416
	actorTerminalStreamTotalV3     = 424
	actorTerminalStreamPhaseV3     = 432
	actorTerminalScanFrameV3       = 1240
	actorTerminalSourceCopiesV3    = 192
	actorTerminalBridgeCopyV3      = 960
	actorTerminalCoordinatorCopyV3 = 1088
	actorTerminalUserLimitV3       = uint64(1) << 47
	actorTerminalCensusDomainV3    = "tetra.actor.census.v1\x00"
)

type actorTerminalPredicateV3 uint8

const (
	actorTerminalSidecarV3 actorTerminalPredicateV3 = iota
	actorTerminalSystemEventV3
	actorTerminalScopeBindingV3
	actorTerminalDeadlineNodeV3
	actorTerminalDeadlineHeapV3
	actorTerminalDeadlineHeaderV3
)

type actorTerminalRangeV3 struct {
	child                 int
	rank, entry           uint32
	offset, count, stride uint32
	predicate             actorTerminalPredicateV3
}

// These are source ranges, not inventory or group receipts. Rank5 has exactly
// 41,234 logical records. The two unmap receipts remain absent. Rank1 sidecar
// and rank3 event predicates do not discharge either complete group.
func actorTerminalRangesV3() [6]actorTerminalRangeV3 {
	return [6]actorTerminalRangeV3{
		{1, 1, 3, 0, 4096, 64, actorTerminalSidecarV3},
		{4, 3, 10, 0, 262144, 64, actorTerminalSystemEventV3},
		{5, 5, 3, 0, 33024, 64, actorTerminalScopeBindingV3},
		{6, 5, 4, 4096, 4097, 128, actorTerminalDeadlineNodeV3},
		{6, 5, 5, 528512, 4112, 4, actorTerminalDeadlineHeapV3},
		{6, 5, 6, 0, 1, 4096, actorTerminalDeadlineHeaderV3},
	}
}

type actorTerminalIdentityV3 struct {
	child [6]runtimeabi.MemoryActorChildDescriptorV1

	source                                                    [6][32]byte
	core, scope, relations, kernelScope, runtime, actorLayout [32]byte
	kernelActor                                               [32]byte
}

func actorTerminalIdentityForV3(identity *runtimeabi.ActorTaskMemoryIdentityCatalogV2,
	bindings *runtimeabi.MemoryActorChildBindingCatalogV2,
) (actorTerminalIdentityV3, error) {
	var result actorTerminalIdentityV3
	if err := identity.VerifyV2(); err != nil {
		return result, err
	}
	if err := bindings.VerifyV2(); err != nil {
		return result, err
	}
	for kind := 1; kind <= 6; kind++ {
		parent, present := runtimeabi.MemoryActorChildDescriptorForKindV1(
			runtimeabi.MemoryActorChildKindV1(kind),
		)
		binding, ok := bindings.BindingV2(runtimeabi.MemoryActorChildKindV1(kind))
		if !present || !ok || parent != binding.ParentDescriptor ||
			binding.IdentityCatalogDigest != identity.DigestV2() ||
			binding.Source.SuccessorDigest == ([32]byte{}) ||
			binding.TerminalSuccessorDigest == ([32]byte{}) {
			return result, fmt.Errorf("Actor terminal v3: exact six binding/catalog joins required")
		}
		result.child[kind-1], result.source[kind-1] = parent, binding.Source.SuccessorDigest
	}
	for _, leaf := range []struct {
		id  runtimeabi.ActorTaskMemoryIdentityIDV2
		out *[32]byte
	}{
		{runtimeabi.ActorTaskMemoryTerminalCoreV2, &result.core},
		{runtimeabi.ActorTaskMemoryTerminalScopeV2, &result.scope},
		{runtimeabi.ActorTaskMemoryTerminalRelationsV2, &result.relations},
		{runtimeabi.ActorTaskMemoryTerminalKernelScopeV2, &result.kernelScope},
		{runtimeabi.ActorTaskMemoryIntegratedV2, &result.runtime},
	} {
		value, ok := identity.LeafV2(leaf.id)
		if !ok || value.SuccessorDigest == ([32]byte{}) {
			return result, fmt.Errorf("Actor terminal v3: exact successor leaf absent")
		}
		*leaf.out = value.SuccessorDigest
	}
	kernelActor, err := actorTerminalKernelActorIdentityV3(identity)
	if err != nil {
		return result, err
	}
	result.kernelActor = kernelActor
	shape, ok := runtimeabi.MemoryTypedOwnerArenaDescriptorForClassV2(
		runtimeabi.MemoryTypedOwnerResolverActorTaskV2,
		1,
	)
	parentRuntime, exists := runtimeabi.MemoryRuntimeOwnerContractDigestV2(3)
	if !ok || !exists || shape.ArenaBytes != 3670016 || shape.RowBytes != 896 ||
		shape.RowCount != 4096 || shape.LayoutDigest == ([32]byte{}) || result.runtime == parentRuntime ||
		result.source[4] != runtimeabi.ExecutionKernelCombinedDigestBytesV1() ||
		result.source[5] != runtimeabi.ExecutionKernelCombinedDigestBytesV1() {
		return result, fmt.Errorf("Actor terminal v3: native owner/source geometry differs")
	}
	result.actorLayout = shape.LayoutDigest
	for _, r := range actorTerminalRangesV3() {
		if _, err := actorTerminalRangeEndV3(r, result.child[r.child-1].Extent); err != nil {
			return result, err
		}
	}
	return result, nil
}

func actorTerminalRangeEndV3(r actorTerminalRangeV3, extent uint64) (uint64, error) {
	if r.child < 1 || r.child > 6 || r.rank == 0 || r.entry == 0 || r.count == 0 ||
		r.stride == 0 || r.stride > 4096 || r.offset%r.stride != 0 {
		return 0, fmt.Errorf("Actor terminal v3: source range geometry invalid")
	}
	bytes := uint64(r.count) * uint64(r.stride)
	end := uint64(r.offset) + bytes
	if end < bytes || end > extent {
		return 0, fmt.Errorf("Actor terminal v3: source range exceeds owned mapping")
	}
	return end, nil
}

// This detached input is an arithmetic/byte fixture only. It contains no
// joined flag, ownership claim or terminal phase. Production uses exact named
// Data relocations and must first obtain genuine frozen native-owner authority.
type actorTerminalGeometryFixtureV3 struct {
	sources                                           [6][128]byte
	sourceAddress                                     [6]uint64
	bridge                                            [128]byte
	coordinator                                       [64]byte
	runtimeRow                                        [64]byte
	bridgeAddress, coordinatorAddress, scratchAddress uint64
}

func actorTerminalGeometryValidV3(
	f actorTerminalGeometryFixtureV3,
	closed actorTerminalIdentityV3,
) bool {
	word := func(row []byte, at int) uint64 { return binary.LittleEndian.Uint64(row[at:]) }
	type span struct{ base, extent uint64 }
	valid := func(s span, alignment uint64) bool {
		return s.base != 0 && s.base%alignment == 0 && s.extent != 0 &&
			s.base+s.extent >= s.base && s.base+s.extent <= actorTerminalUserLimitV3
	}
	disjoint := func(a, b span) bool { return a.base+a.extent <= b.base || b.base+b.extent <= a.base }
	zero := func(row []byte) bool {
		for _, v := range row {
			if v != 0 {
				return false
			}
		}
		return true
	}
	if word(f.bridge[:], 0) != 2 || word(f.bridge[:], 16) != 3670016 || word(f.bridge[:], 24) == 0 ||
		word(f.bridge[:], 40) == 0 || word(f.bridge[:], 40) == ^uint64(0) || word(f.bridge[:], 48) == 0 ||
		word(f.bridge[:], 56) == 0 || word(f.bridge[:], 64) == 0 || word(f.bridge[:], 72) == 0 ||
		!bytes.Equal(
			f.bridge[80:112],
			closed.actorLayout[:],
		) || !zero(f.bridge[112:]) || word(f.coordinator[:], 0) != 4 ||
		word(
			f.coordinator[:],
			8,
		) != word(
			f.bridge[:],
			40,
		) || word(f.coordinator[:], 16) != word(f.bridge[:], 48) ||
		word(
			f.coordinator[:],
			24,
		) != word(
			f.bridge[:],
			56,
		) || !bytes.Equal(f.coordinator[32:], closed.runtime[:]) ||
		word(
			f.runtimeRow[:],
			0,
		) != uint64(
			2,
		)<<32|2 || word(f.runtimeRow[:], 8) != word(f.bridge[:], 40) ||
		word(
			f.runtimeRow[:],
			16,
		) != word(
			f.bridge[:],
			48,
		) || word(f.runtimeRow[:], 24) != word(f.bridge[:], 56) ||
		!bytes.Equal(f.runtimeRow[32:], closed.runtime[:]) {
		return false
	}
	data := []span{
		{f.bridgeAddress, 128},
		{f.coordinatorAddress, 64},
		{f.scratchAddress, actorTerminalScratchBytesV3},
	}
	for _, address := range f.sourceAddress {
		data = append(data, span{address, 128})
	}
	for first, a := range data {
		if !valid(a, 64) {
			return false
		}
		for _, b := range data[:first] {
			if !disjoint(a, b) {
				return false
			}
		}
	}
	mappings := []span{{word(f.bridge[:], 8), 3670016}, {word(f.bridge[:], 32), 4096}}
	for kind := 0; kind < 6; kind++ {
		r := f.sources[kind][:]
		generation := word(r, 16)
		if word(r, 8) != closed.child[kind].Extent || generation == 0 || generation > ^uint64(0)>>3 ||
			word(r, 24) != generation<<3|uint64(kind+1) || word(r, 32) != word(f.bridge[:], 48) ||
			word(
				r,
				40,
			) != word(
				f.bridge[:],
				56,
			) || word(r, 48) != uint64(kind+1)|uint64(closed.child[kind].GroupRank)<<32 ||
			word(
				r,
				56,
			) != uint64(
				closed.child[kind].EntryKind,
			) || word(r, 64) != 3 || word(r, 72) != word(f.bridge[:], 40) ||
			!bytes.Equal(r[80:112], closed.source[kind][:]) || !zero(r[112:]) {
			return false
		}
		mappings = append(mappings, span{word(r, 0), word(r, 8)})
	}
	for first, a := range mappings {
		if !valid(a, 4096) {
			return false
		}
		for _, b := range mappings[:first] {
			if !disjoint(a, b) {
				return false
			}
		}
		for _, b := range data {
			if !disjoint(a, b) {
				return false
			}
		}
	}
	return true
}

// BuildActorTaskTerminalProducerCandidateV3 emits an unselected ordinary source.
// Its public noarg entry returns BUSY before any source read. No genuine native
// joined/drained/frozen getter exists yet, and no API binds a substitute getter,
// caller flag or origin list. The complete source replay preserves that gate.
//
// The body materially implements exact owned-range preflight, native endpoint
// predicates, stable source copies and bounded SHA-256 census streaming. Its
// private scan result means only that those byte predicates were satisfied. It
// grants no join, immutable seal, inventory, group, unmap or charge authority.
// The other rank1/2/3/4/6 endpoints and all six receipt chains remain mandatory.
// V1/V2 contracts and selected coordinator/provider units are unchanged.
func BuildActorTaskTerminalProducerCandidateV3(
	identity *runtimeabi.ActorTaskMemoryIdentityCatalogV2,
	bindings *runtimeabi.MemoryActorChildBindingCatalogV2,
) (*tobj.Object, error) {
	closed, err := actorTerminalIdentityForV3(identity, bindings)
	if err != nil {
		return nil, err
	}
	code, err := buildActorTerminalCodeV3(closed)
	if err != nil {
		return nil, err
	}
	profile, err := tobj.NewObjectRequirementProfileV1("linux-x64",
		tobj.ObjectRequirementKernelMemrtV1|tobj.ObjectRequirementOwnerActorTaskV1)
	if err != nil {
		return nil, err
	}
	object := &tobj.Object{
		Target: "linux-x64", Module: "__tetra_actor_task_terminal_candidate_v3",
		CompilerVersion: "tetra-actor-task-terminal-candidate-v3", RequirementProfile: &profile,
		Code: code.g.code, Data: make([]byte, actorTerminalScratchBytesV3),
		Symbols: append([]tobj.Symbol{
			{
				Name:         ActorTaskTerminalNativeSymbolV3,
				Section:      tobj.SymbolSectionCodeV1,
				HasSignature: true,
				ReturnSlots:  1,
			},
			{Name: ActorTaskTerminalScratchSymbolV3, Section: tobj.SymbolSectionDataV1},
		}, code.symbols...), Relocs: code.relocs,
	}
	if _, err := tobj.MarshalObject(object); err != nil {
		return nil, err
	}
	return object, nil
}

func ValidateActorTaskTerminalProducerCandidateV3(
	object *tobj.Object,
	identity *runtimeabi.ActorTaskMemoryIdentityCatalogV2,
	bindings *runtimeabi.MemoryActorChildBindingCatalogV2,
) error {
	if object == nil {
		return fmt.Errorf("Actor terminal v3: source object absent")
	}
	want, err := BuildActorTaskTerminalProducerCandidateV3(identity, bindings)
	if err != nil {
		return err
	}
	actual, err := tobj.MarshalObject(object)
	if err != nil {
		return err
	}
	expected, err := tobj.MarshalObject(want)
	if err != nil {
		return err
	}
	if !bytes.Equal(actual, expected) {
		return fmt.Errorf("Actor terminal v3: complete source replay differs")
	}
	return nil
}

// These pure byte predicates describe native endpoint requirements. They do
// not authenticate mapping origins, ownership, join, FD close or immutability.
// In particular, a fresh READY deadline image is not a terminal service.
func actorTerminalRowValidV3(
	kind actorTerminalPredicateV3,
	row []byte,
	mappingGeneration uint64,
) bool {
	word := func(at int) uint64 { return binary.LittleEndian.Uint64(row[at:]) }
	zero := func(first, end int) bool {
		for _, value := range row[first:end] {
			if value != 0 {
				return false
			}
		}
		return true
	}
	control := func(value uint64, state, retired uint64, shift uint) bool {
		generation := value >> shift
		if generation == 0 {
			return false
		}
		if shift == 16 && value&0xff00 != 0 {
			return false
		}
		return value&0xff == state || (value&0xff == retired && generation == ^uint64(0)>>shift)
	}
	switch kind {
	case actorTerminalSidecarV3:
		// The source tuple owns the sidecar arena mapping generation. Each row
		// owns distinct full slot and map-instance generations; real reuse
		// checked-increments those rows without remapping this child arena.
		// Exact row values enter the source hash. Their native lineage still
		// requires the absent authentic frozen-owner publication.
		return len(row) == 64 && mappingGeneration != 0 && word(0) != 0 &&
			word(8) != 0 && zero(16, 56) && (word(56) == 0 || word(56) == 5)
	case actorTerminalSystemEventV3:
		return len(row) == 64 && zero(0, 64)
	case actorTerminalScopeBindingV3:
		return len(row) == 64 && control(word(0), 0, 6, 16) && zero(8, 64)
	case actorTerminalDeadlineHeapV3:
		return len(row) == 4 && zero(0, 4)
	case actorTerminalDeadlineNodeV3:
		if len(row) != 128 || !control(word(0), 0, 5, 8) || word(8)>>2 == 0 ||
			word(8)&2 != 0 || word(8) != word(48) || !zero(16, 48) || !zero(56, 88) ||
			!control(word(88), 0, 5, 16) || !zero(96, 120) {
			return false
		}
		// UNBOUND drops owner identity. Epoch-exhausted RETIRED retains the
		// consumed owner evidence. A caller-provided owner generation is absent.
		return (word(0)&0xff == 0 && word(120) == 0) || (word(0)&0xff == 5 && word(120) != 0)
	case actorTerminalDeadlineHeaderV3:
		layout := runtimeabi.ExecutionKernelLayoutDigestBytesV1()
		return len(row) == 4096 && word(0)&0xffff == 4 && word(0)>>16 != 0 &&
			zero(8, 40) && word(40) != 0 && zero(48, 56) && bytes.Equal(row[56:88], layout[:]) &&
			zero(88, 1144) && word(1144) == uint64(0x00080800)<<32|0xffffffff && zero(1152, 1160) &&
			word(1160) != 0 && word(1160) == word(1168) && control(word(1176), 0, 2, 16) && zero(1184, 4096)
	}
	return false
}

type actorTerminalCodeV3 struct {
	g                                           *runtimeTrustedGateEmitterV1
	relocs                                      []tobj.Reloc
	symbols                                     []tobj.Symbol
	scan, streamInit, streamUpdate, streamFinal int
	predicates                                  [6]int
	serial                                      int
}

func (c *actorTerminalCodeV3) emitter() runtimeTrustedSHA256X64EmitterV1 {
	return runtimeTrustedSHA256X64EmitterV1{gate: c.g}
}

func (c *actorTerminalCodeV3) unique(prefix string) string {
	c.serial++
	return fmt.Sprintf("%s_%d", prefix, c.serial)
}

func (c *actorTerminalCodeV3) data(reg int, name string) {
	x := c.emitter()
	x.rex(true, reg, 0, 5)
	c.g.code = append(c.g.code, 0x8d)
	x.modRM(0, reg, 5)
	c.g.code = append(c.g.code, 0, 0, 0, 0)
	c.relocs = append(
		c.relocs,
		tobj.Reloc{Kind: tobj.RelocDataDisp32, At: uint32(len(c.g.code) - 4), Name: name},
	)
}

func actorTerminalSaveV3(x runtimeTrustedSHA256X64EmitterV1) {
	for _, reg := range []int{5, 3, 12, 13, 14, 15} {
		x.push(reg)
	}
}

func actorTerminalReturnV3(x runtimeTrustedSHA256X64EmitterV1, frame int) {
	if frame != 0 {
		x.add64Imm32(4, frame)
	}
	for _, reg := range []int{15, 14, 13, 12, 3, 5} {
		x.pop(reg)
	}
	x.gate.code = append(x.gate.code, 0xc3)
}

func actorTerminalEqualLiteralV3(
	x runtimeTrustedSHA256X64EmitterV1,
	reg int,
	value uint64,
	bad string,
) {
	appendRuntimeTrustedMov64ImmV1(x, 2, value)
	appendRuntimeTrustedCmp64V1(x, reg, 2)
	x.gate.jne(bad)
}

func actorTerminalZeroWordsV3(
	x runtimeTrustedSHA256X64EmitterV1,
	base, first, end int,
	bad string,
) {
	for at := first; at < end; at += 8 {
		x.load64(0, base, at)
		x.cmp64Imm8(0, 0)
		x.gate.jne(bad)
	}
}

func actorTerminalControlV3(x runtimeTrustedSHA256X64EmitterV1, base, at int, shift uint8,
	ordinary, retired uint64, bad, suffix string,
) {
	g := x.gate
	x.load64(0, base, at)
	x.mov64(8, 0)
	x.groupImm32(true, 4, 8, 0xffff)
	if shift == 8 {
		x.groupImm32(true, 4, 8, 0xff)
	}
	x.shift64Imm8(0, 5, shift)
	x.cmp64Imm8(0, 0)
	g.je(bad)
	appendRuntimeTrustedMov64ImmV1(x, 2, ordinary)
	appendRuntimeTrustedCmp64V1(x, 8, 2)
	g.je("control_ok_" + suffix)
	actorTerminalEqualLiteralV3(x, 8, retired, bad)
	actorTerminalEqualLiteralV3(x, 0, ^uint64(0)>>shift, bad)
	g.label("control_ok_" + suffix)
}

// Private fixture ABI: RDI points to exactly one readable source row. RSI is
// the nonzero full child arena generation for sidecar only, already checked
// in the complete source preflight. It is not the per-row map-instance
// generation. EAX0 means byte-valid,
// EAX1 invalid. These leaf helpers do not have TOBJ symbols or authority APIs.
func buildActorTerminalPredicateV3(kind actorTerminalPredicateV3) ([]byte, error) {
	g := &runtimeTrustedGateEmitterV1{labels: make(map[string]int)}
	x := runtimeTrustedSHA256X64EmitterV1{gate: g}
	bad := "row_invalid"
	switch kind {
	case actorTerminalSidecarV3:
		x.load64(0, 7, 0)
		x.cmp64Imm8(0, 0)
		g.je(bad)
		x.cmp64Imm8(6, 0)
		g.je(bad)
		x.load64(0, 7, 8)
		x.cmp64Imm8(0, 0)
		g.je(bad)
		actorTerminalZeroWordsV3(x, 7, 16, 56, bad)
		x.load64(0, 7, 56)
		x.cmp64Imm8(0, 0)
		g.je("row_valid")
		actorTerminalEqualLiteralV3(x, 0, 5, bad)
	case actorTerminalSystemEventV3:
		actorTerminalZeroWordsV3(x, 7, 0, 64, bad)
	case actorTerminalScopeBindingV3:
		actorTerminalControlV3(x, 7, 0, 16, 0, 6, bad, "scope")
		actorTerminalZeroWordsV3(x, 7, 8, 64, bad)
	case actorTerminalDeadlineHeapV3:
		x.load32(0, 7, 0)
		x.cmp64Imm8(0, 0)
		g.jne(bad)
	case actorTerminalDeadlineNodeV3:
		actorTerminalControlV3(x, 7, 0, 8, 0, 5, bad, "node")
		x.load64(0, 7, 8)
		x.mov64(8, 0)
		x.shift64Imm8(8, 5, 2)
		x.cmp64Imm8(8, 0)
		g.je(bad)
		x.mov64(8, 0)
		x.groupImm32(true, 4, 8, 2)
		x.cmp64Imm8(8, 0)
		g.jne(bad)
		x.load64(2, 7, 48)
		appendRuntimeTrustedCmp64V1(x, 0, 2)
		g.jne(bad)
		actorTerminalZeroWordsV3(x, 7, 16, 48, bad)
		actorTerminalZeroWordsV3(x, 7, 56, 88, bad)
		actorTerminalControlV3(x, 7, 88, 16, 0, 5, bad, "completion")
		actorTerminalZeroWordsV3(x, 7, 96, 120, bad)
		x.load64(0, 7, 0)
		x.groupImm32(true, 4, 0, 0xff)
		x.load64(2, 7, 120)
		x.cmp64Imm8(0, 0)
		g.jne("node_retained")
		x.cmp64Imm8(2, 0)
		g.jne(bad)
		g.jmp("row_valid")
		g.label("node_retained")
		x.cmp64Imm8(2, 0)
		g.je(bad)
	case actorTerminalDeadlineHeaderV3:
		x.load64(0, 7, 0)
		x.mov64(8, 0)
		x.groupImm32(true, 4, 8, 0xffff)
		actorTerminalEqualLiteralV3(x, 8, 4, bad)
		x.shift64Imm8(0, 5, 16)
		x.cmp64Imm8(0, 0)
		g.je(bad)
		actorTerminalZeroWordsV3(x, 7, 8, 40, bad)
		x.load64(0, 7, 40)
		x.cmp64Imm8(0, 0)
		g.je(bad)
		actorTerminalZeroWordsV3(x, 7, 48, 56, bad)
		layout := runtimeabi.ExecutionKernelLayoutDigestBytesV1()
		for at := 0; at < 32; at += 8 {
			x.load64(0, 7, 56+at)
			actorTerminalEqualLiteralV3(x, 0, binary.LittleEndian.Uint64(layout[at:]), bad)
		}
		actorTerminalZeroWordsV3(x, 7, 88, 1144, bad)
		x.load64(0, 7, 1144)
		actorTerminalEqualLiteralV3(x, 0, uint64(0x00080800)<<32|0xffffffff, bad)
		actorTerminalZeroWordsV3(x, 7, 1152, 1160, bad)
		x.load64(0, 7, 1160)
		x.cmp64Imm8(0, 0)
		g.je(bad)
		x.load64(2, 7, 1168)
		appendRuntimeTrustedCmp64V1(x, 0, 2)
		g.jne(bad)
		actorTerminalControlV3(x, 7, 1176, 16, 0, 2, bad, "drain")
		actorTerminalZeroWordsV3(x, 7, 1184, 4096, bad)
	default:
		return nil, fmt.Errorf("Actor terminal v3: unknown predicate")
	}
	g.label("row_valid")
	x.xor32(0, 0)
	g.code = append(g.code, 0xc3)
	g.label(bad)
	x.mov32Imm(0, 1)
	g.code = append(g.code, 0xc3)
	if err := g.patch(); err != nil {
		return nil, err
	}
	return g.code, nil
}

func buildActorTerminalCodeV3(closed actorTerminalIdentityV3) (*actorTerminalCodeV3, error) {
	c := &actorTerminalCodeV3{g: &runtimeTrustedGateEmitterV1{labels: make(map[string]int)}}
	x, g := c.emitter(), c.g
	// Zero is deliberate absence, not an unbound origin authority field. No
	// constructor exposes a binder. Even a nonzero mutation still hits BUSY.
	appendRuntimeTrustedMov64ImmV1(x, 0, 0)
	x.cmp64Imm8(0, 0)
	g.je("entry_busy")
	g.jmp("entry_busy")
	c.scan = len(g.code)
	g.label("scan_owned")
	c.emitScanV3(closed)
	for kind := actorTerminalSidecarV3; kind <= actorTerminalDeadlineHeaderV3; kind++ {
		body, err := buildActorTerminalPredicateV3(kind)
		if err != nil {
			return nil, err
		}
		c.predicates[kind] = len(g.code)
		g.label(fmt.Sprintf("predicate_%d", kind))
		g.code = append(g.code, body...)
	}
	sha, err := buildRuntimeTrustedSHA256V1()
	if err != nil {
		return nil, err
	}
	g.label("row_sha")
	g.code = append(g.code, sha...)
	c.emitStreamV3()
	c.emitLogicalCensusHelpersV3(closed)
	c.emitKernelActorCensusHelpersV3(closed)
	// Actual receiver edges close its fixed incoming labels. They are behind
	// explicit refusal, not fake return labels. This tail writes no receipt,
	// calls no raw syscall, and can never publish a group or terminal success.
	g.label("terminal_operations_missing_proof")
	actorTerminalSaveV3(x)
	x.sub64Imm32(4, 8)
	for kind := 1; kind <= 6; kind++ {
		for _, operation := range []struct{ name, target string }{
			{"prepare", "__rtm_actor_child_prepare_v2"},
			{"unmap", "__rtm_actor_child_unmap_once_v2"},
			{"release", "__rtm_actor_child_release_charge_v2"},
		} {
			c.data(3, fmt.Sprintf("__rtm_actor_child_source_%02d_v3", kind))
			c.data(13, ActorTaskTerminalScratchSymbolV3)
			x.load64(7, 3, 24)
			if operation.name == "prepare" {
				// No authentic lifecycle generation exists here: do not substitute
				// a Runtime/mapping generation. This unreachable call passes0.
				x.xor32(6, 6)
				x.mov64(2, 3)
				x.lea64(1, 13, actorTerminalHashWorkingV3+32*(kind-1))
			} else if operation.name == "release" {
				x.lea64(6, 13, 4736+128*(kind-1))
				x.lea64(2, 13, actorTerminalHashWorkingV3+32*(kind-1))
			}
			g.code = append(g.code, 0xe8, 0, 0, 0, 0)
			c.relocs = append(
				c.relocs,
				tobj.Reloc{Kind: tobj.RelocCallRel32, At: uint32(len(g.code) - 4), Name: operation.target},
			)
			c.symbols = append(
				c.symbols,
				tobj.Symbol{Name: fmt.Sprintf("__rtm_actor_child_%s_return_%02d_v3", operation.name, kind),
					Section: tobj.SymbolSectionCodeV1, Offset: uint32(len(g.code))},
			)
			// Every failure returns BUSY; no retry or release fallthrough.
			x.cmp64Imm8(0, 0)
			g.jne("operations_busy")
		}
	}
	g.label("operations_busy")
	x.mov32Imm(0, uint32(runtimeabi.MemoryRuntimeV2StatusBusy))
	actorTerminalReturnV3(x, 8)
	g.label("entry_busy")
	x.mov32Imm(0, uint32(runtimeabi.MemoryRuntimeV2StatusBusy))
	g.code = append(g.code, 0xc3)
	if err := g.patch(); err != nil {
		return nil, err
	}
	return c, nil
}

// span and separate are checked arithmetic, not proof that pages are mapped.
// A genuine closed image and frozen-owner getter must supply that authority.
func (c *actorTerminalCodeV3) span(reg, bytes, alignment int, bad string) {
	x, g := c.emitter(), c.g
	x.cmp64Imm8(reg, 0)
	g.je(bad)
	x.mov64(8, reg)
	x.groupImm32(true, 4, 8, uint32(alignment-1))
	x.cmp64Imm8(8, 0)
	g.jne(bad)
	x.mov64(8, reg)
	x.add64Imm32(8, bytes)
	g.jb(bad)
	appendRuntimeTrustedMov64ImmV1(x, 9, actorTerminalUserLimitV3)
	appendRuntimeTrustedCmp64V1(x, 8, 9)
	g.ja(bad)
}

func (c *actorTerminalCodeV3) separate(baseA, sizeA, baseB, sizeB int, bad string) {
	x, g := c.emitter(), c.g
	x.load64(0, 5, baseA)
	x.load64(2, 5, baseB)
	x.mov64(8, 0)
	x.add64Imm32(8, sizeA)
	g.jb(bad)
	x.mov64(9, 2)
	x.add64Imm32(9, sizeB)
	g.jb(bad)
	done, second := c.unique("separate_done"), c.unique("separate_second")
	appendRuntimeTrustedCmp64V1(x, 0, 9)
	g.jb(second)
	g.jmp(done)
	g.label(second)
	appendRuntimeTrustedCmp64V1(x, 2, 8)
	g.jb(bad)
	g.label(done)
}

func (c *actorTerminalCodeV3) copyAndCompare(
	liveSlot, copyOffset, bytes int,
	copy bool,
	bad string,
) {
	x, g := c.emitter(), c.g
	x.load64(6, 5, liveSlot)
	x.lea64(7, 5, copyOffset)
	x.mov32Imm(1, uint32(bytes/8))
	if copy {
		g.code = append(g.code, 0xf3, 0x48, 0xa5)
	}
	x.load64(6, 5, liveSlot)
	x.lea64(7, 5, copyOffset)
	x.mov32Imm(1, uint32(bytes/8))
	g.code = append(g.code, 0xf3, 0x48, 0xa7)
	g.jne(bad)
}

func (c *actorTerminalCodeV3) emitScanV3(closed actorTerminalIdentityV3) {
	x, g := c.emitter(), c.g
	bad := "scan_invalid"
	actorTerminalSaveV3(x)
	x.sub64Imm32(4, actorTerminalScanFrameV3)
	x.mov64(5, 4)
	g.code = append(g.code, 0xfc)
	for kind := 1; kind <= 6; kind++ {
		c.data(0, fmt.Sprintf("__rtm_actor_child_source_%02d_v3", kind))
		c.span(0, 128, 64, bad)
		x.store64(5, (kind-1)*8, 0)
	}
	c.data(0, actorTerminalBridgeV3)
	c.span(0, 128, 64, bad)
	x.store64(5, 96, 0)
	c.data(0, actorTerminalCoordinatorV3)
	c.span(0, 64, 64, bad)
	x.store64(5, 104, 0)
	c.data(13, ActorTaskTerminalScratchSymbolV3)
	c.span(13, actorTerminalScratchBytesV3, 64, bad)
	x.store64(5, 176, 13)
	// Include this frame and the maximum private SHA call depth in arithmetic
	// alias checks. Actual retained-stack ownership remains a Kernel obligation.
	x.mov64(0, 5)
	x.sub64Imm32(0, 544)
	g.jb(bad)
	c.span(0, actorTerminalScanFrameV3+600, 8, bad)
	x.store64(5, 184, 0)
	data := []struct{ slot, bytes int }{
		{96, 128},
		{104, 64},
		{176, actorTerminalScratchBytesV3},
		{184, actorTerminalScanFrameV3 + 600},
	}
	for kind := 0; kind < 6; kind++ {
		data = append(data, struct{ slot, bytes int }{kind * 8, 128})
	}
	for first := range data {
		for second := 0; second < first; second++ {
			c.separate(data[first].slot, data[first].bytes, data[second].slot, data[second].bytes, bad)
		}
	}
	c.copyAndCompare(96, actorTerminalBridgeCopyV3, 128, true, bad)
	c.copyAndCompare(104, actorTerminalCoordinatorCopyV3, 64, true, bad)
	x.lea64(3, 5, actorTerminalBridgeCopyV3)
	x.load64(0, 3, 0)
	actorTerminalEqualLiteralV3(x, 0, 2, bad)
	x.load64(0, 3, 16)
	actorTerminalEqualLiteralV3(x, 0, 3670016, bad)
	for _, pair := range []struct{ bridge, slot int }{
		{8, 112},
		{32, 120},
		{24, 128},
		{40, 136},
		{48, 144},
		{56, 152},
	} {
		x.load64(0, 3, pair.bridge)
		x.cmp64Imm8(0, 0)
		g.je(bad)
		x.store64(5, pair.slot, 0)
	}
	x.load64(0, 5, 136)
	appendRuntimeTrustedMov64ImmV1(x, 2, ^uint64(0))
	appendRuntimeTrustedCmp64V1(x, 0, 2)
	g.je(bad)
	for _, at := range []int{64, 72} {
		x.load64(0, 3, at)
		x.cmp64Imm8(0, 0)
		g.je(bad)
	}
	for at := 0; at < 32; at += 8 {
		x.load64(0, 3, 80+at)
		actorTerminalEqualLiteralV3(x, 0, binary.LittleEndian.Uint64(closed.actorLayout[at:]), bad)
	}
	actorTerminalZeroWordsV3(x, 3, 112, 128, bad)
	x.lea64(3, 5, actorTerminalCoordinatorCopyV3)
	x.load64(0, 3, 0)
	actorTerminalEqualLiteralV3(x, 0, 4, bad)
	for _, field := range []struct{ at, slot int }{{8, 136}, {16, 144}, {24, 152}} {
		x.load64(0, 3, field.at)
		x.load64(2, 5, field.slot)
		appendRuntimeTrustedCmp64V1(x, 0, 2)
		g.jne(bad)
	}
	for at := 0; at < 32; at += 8 {
		x.load64(0, 3, 32+at)
		actorTerminalEqualLiteralV3(x, 0, binary.LittleEndian.Uint64(closed.runtime[at:]), bad)
	}
	for kind := 0; kind < 6; kind++ {
		c.copyAndCompare(kind*8, actorTerminalSourceCopiesV3+kind*128, 128, true, bad)
		x.lea64(3, 5, actorTerminalSourceCopiesV3+kind*128)
		x.load64(0, 3, 0)
		c.span(0, int(closed.child[kind].Extent), 4096, bad)
		x.store64(5, 48+kind*8, 0)
		x.load64(0, 3, 8)
		actorTerminalEqualLiteralV3(x, 0, closed.child[kind].Extent, bad)
		x.load64(0, 3, 16)
		x.cmp64Imm8(0, 0)
		g.je(bad)
		appendRuntimeTrustedMov64ImmV1(x, 2, ^uint64(0)>>3)
		appendRuntimeTrustedCmp64V1(x, 0, 2)
		g.ja(bad)
		x.shift64Imm8(0, 4, 3)
		x.groupImm32(true, 1, 0, uint32(kind+1))
		x.load64(2, 3, 24)
		appendRuntimeTrustedCmp64V1(x, 0, 2)
		g.jne(bad)
		for _, field := range []struct{ at, slot int }{{32, 144}, {40, 152}, {72, 136}} {
			x.load64(0, 3, field.at)
			x.load64(2, 5, field.slot)
			appendRuntimeTrustedCmp64V1(x, 0, 2)
			g.jne(bad)
		}
		x.load64(0, 3, 48)
		actorTerminalEqualLiteralV3(x, 0, uint64(kind+1)|uint64(closed.child[kind].GroupRank)<<32, bad)
		x.load64(0, 3, 56)
		actorTerminalEqualLiteralV3(x, 0, uint64(closed.child[kind].EntryKind), bad)
		x.load64(0, 3, 64)
		actorTerminalEqualLiteralV3(x, 0, 3, bad)
		for at := 0; at < 32; at += 8 {
			x.load64(0, 3, 80+at)
			actorTerminalEqualLiteralV3(x, 0, binary.LittleEndian.Uint64(closed.source[kind][at:]), bad)
		}
		actorTerminalZeroWordsV3(x, 3, 112, 128, bad)
	}
	for _, parent := range []struct{ slot, bytes int }{{112, 3670016}, {120, 4096}} {
		x.load64(0, 5, parent.slot)
		c.span(0, parent.bytes, 4096, bad)
	}
	mappings := []struct{ slot, bytes int }{{112, 3670016}, {120, 4096}}
	for kind := 0; kind < 6; kind++ {
		mappings = append(
			mappings,
			struct{ slot, bytes int }{48 + 8*kind, int(closed.child[kind].Extent)},
		)
	}
	// Finish ALL numeric bounds/alias checks before the first VMA read.
	for first := range mappings {
		for second := 0; second < first; second++ {
			c.separate(
				mappings[first].slot,
				mappings[first].bytes,
				mappings[second].slot,
				mappings[second].bytes,
				bad,
			)
		}
		for _, own := range data {
			c.separate(mappings[first].slot, mappings[first].bytes, own.slot, own.bytes, bad)
		}
	}
	x.load64(0, 5, 120)
	x.add64Imm32(0, 128)
	x.store64(5, 1216, 0)
	c.copyAndCompare(1216, 1152, 64, true, bad)
	x.lea64(3, 5, 1152)
	x.load64(0, 3, 0)
	actorTerminalEqualLiteralV3(x, 0, uint64(2)<<32|2, bad)
	for _, field := range []struct{ at, slot int }{{8, 136}, {16, 144}, {24, 152}} {
		x.load64(0, 3, field.at)
		x.load64(2, 5, field.slot)
		appendRuntimeTrustedCmp64V1(x, 0, 2)
		g.jne(bad)
	}
	for at := 0; at < 32; at += 8 {
		x.load64(0, 3, 32+at)
		actorTerminalEqualLiteralV3(x, 0, binary.LittleEndian.Uint64(closed.runtime[at:]), bad)
	}
	for index, r := range actorTerminalRangesV3() {
		c.emitRangeCensusV3(index, r, closed)
	}
	c.emitLogicalCensusScanV3()
	// The deadline tail is outside logical rows and must be fully zero too.
	x.load64(7, 5, 48+5*8)
	x.add64Imm32(7, 544960)
	x.xor32(0, 0)
	x.mov32Imm(1, 3904/8)
	g.code = append(g.code, 0xf3, 0x48, 0xaf)
	g.jne(bad)
	for kind := 0; kind < 6; kind++ {
		c.copyAndCompare(kind*8, actorTerminalSourceCopiesV3+kind*128, 128, false, bad)
	}
	c.copyAndCompare(96, actorTerminalBridgeCopyV3, 128, false, bad)
	c.copyAndCompare(104, actorTerminalCoordinatorCopyV3, 64, false, bad)
	c.copyAndCompare(1216, 1152, 64, false, bad)
	x.xor32(0, 0)
	g.jmp("scan_return")
	g.label(bad)
	x.mov32Imm(0, 1)
	g.label("scan_return")
	actorTerminalReturnV3(x, actorTerminalScanFrameV3)
}

func (c *actorTerminalCodeV3) emitRangeCensusV3(
	index int,
	r actorTerminalRangeV3,
	closed actorTerminalIdentityV3,
) {
	x, g := c.emitter(), c.g
	bad := "scan_invalid"
	x.lea64(7, 13, actorTerminalStreamContextV3)
	g.call("stream_init")
	x.cmp64Imm8(0, 0)
	g.jne(bad)
	prefix := make([]byte, len(actorTerminalCensusDomainV3)+16)
	copy(prefix, actorTerminalCensusDomainV3)
	binary.LittleEndian.PutUint32(prefix[len(actorTerminalCensusDomainV3):], r.rank)
	binary.LittleEndian.PutUint32(prefix[len(actorTerminalCensusDomainV3)+4:], r.entry)
	binary.LittleEndian.PutUint64(prefix[len(actorTerminalCensusDomainV3)+8:], uint64(r.count))
	for at := 0; at < len(prefix); at += 8 {
		var word [8]byte
		copy(word[:], prefix[at:])
		appendRuntimeTrustedMov64ImmV1(x, 0, binary.LittleEndian.Uint64(word[:]))
		x.store64(13, actorTerminalSourceScratchV3+at, 0)
	}
	x.lea64(7, 13, actorTerminalStreamContextV3)
	x.lea64(6, 13, actorTerminalSourceScratchV3)
	x.mov32Imm(2, uint32(len(prefix)))
	g.call("stream_update")
	x.cmp64Imm8(0, 0)
	g.jne(bad)
	x.load64(0, 5, 48+(r.child-1)*8)
	x.add64Imm32(0, int(r.offset))
	g.jb(bad)
	x.store64(5, 160, 0)
	x.xor32(0, 0)
	x.store64(5, 168, 0)
	loop := c.unique("census_row")
	g.label(loop)
	x.load64(6, 5, 160)
	x.lea64(7, 13, actorTerminalSourceScratchV3)
	x.mov32Imm(1, r.stride)
	g.code = append(g.code, 0xf3, 0xa4)
	x.lea64(7, 13, actorTerminalSourceScratchV3)
	x.load64(6, 5, actorTerminalSourceCopiesV3+(r.child-1)*128+16)
	g.call(fmt.Sprintf("predicate_%d", r.predicate))
	x.cmp64Imm8(0, 0)
	g.jne(bad)
	x.lea64(7, 13, actorTerminalCensusScratchV3)
	x.xor32(0, 0)
	x.mov32Imm(1, 16)
	g.code = append(g.code, 0xf3, 0x48, 0xab)
	for _, field := range []struct {
		at    int
		value uint64
	}{
		{0, uint64(128)<<32 | 1}, {8, uint64(r.entry)<<32 | uint64(r.rank)}, {
			24,
			uint64(r.entry)<<32 | uint64(r.stride),
		},
	} {
		appendRuntimeTrustedMov64ImmV1(x, 0, field.value)
		x.store64(13, actorTerminalCensusScratchV3+field.at, 0)
	}
	x.load64(0, 5, 168)
	x.store64(13, actorTerminalCensusScratchV3+16, 0)
	x.load64(0, 5, 128)
	x.store64(13, actorTerminalCensusScratchV3+96, 0)
	group := closed.kernelScope
	if r.rank == 1 {
		group = closed.core
	}
	if r.rank == 3 {
		group = closed.relations
	}
	for at := 0; at < 32; at += 8 {
		appendRuntimeTrustedMov64ImmV1(x, 0, binary.LittleEndian.Uint64(group[at:]))
		x.store64(13, actorTerminalCensusScratchV3+32+at, 0)
	}
	x.lea64(7, 13, actorTerminalSourceScratchV3)
	x.mov32Imm(6, r.stride)
	x.lea64(2, 13, actorTerminalCensusScratchV3+64)
	g.call("row_sha")
	x.cmp64Imm8(0, 0)
	g.jne(bad)
	// Hash the exact stable copy, then compare ALL source bytes again.
	x.load64(6, 5, 160)
	x.lea64(7, 13, actorTerminalSourceScratchV3)
	x.mov32Imm(1, r.stride)
	g.code = append(g.code, 0xf3, 0xa6)
	g.jne(bad)
	x.lea64(7, 13, actorTerminalStreamContextV3)
	x.lea64(6, 13, actorTerminalCensusScratchV3)
	x.mov32Imm(2, 128)
	g.call("stream_update")
	x.cmp64Imm8(0, 0)
	g.jne(bad)
	x.load64(0, 5, 160)
	x.add64Imm32(0, int(r.stride))
	g.jb(bad)
	x.store64(5, 160, 0)
	x.load64(0, 5, 168)
	x.add64Imm32(0, 1)
	x.store64(5, 168, 0)
	appendRuntimeTrustedMov64ImmV1(x, 2, uint64(r.count))
	appendRuntimeTrustedCmp64V1(x, 0, 2)
	g.jb(loop)
	g.jne(bad)
	x.lea64(7, 13, actorTerminalStreamContextV3)
	x.lea64(6, 13, actorTerminalCensusResultsV3+32*index)
	g.call("stream_final")
	x.cmp64Imm8(0, 0)
	g.jne(bad)
}

// Incremental SHA owns one fixed512-byte state. No descriptor vector, complete
// census copy or unbounded allocation is used. Only private same-body callers
// may use it in production. Its arithmetic checks do not grant page authority.
func (c *actorTerminalCodeV3) emitStreamV3() {
	x, g := c.emitter(), c.g
	c.streamInit = len(g.code)
	g.label("stream_init")
	c.span(7, actorTerminalStreamBytesV3, 8, "stream_init_invalid")
	x.mov64(10, 7)
	x.xor32(0, 0)
	x.mov32Imm(1, actorTerminalStreamBytesV3/8)
	g.code = append(g.code, 0xfc, 0xf3, 0x48, 0xab)
	for index, value := range runtimeTrustedSHA256InitialV1 {
		x.mov32Imm(0, value)
		x.store32(10, runtimeTrustedSHA256StateOffsetV1+index*4, 0)
	}
	x.mov32Imm(0, 1)
	x.store64(10, actorTerminalStreamPhaseV3, 0)
	x.xor32(0, 0)
	g.code = append(g.code, 0xc3)
	g.label("stream_init_invalid")
	x.mov32Imm(0, 1)
	g.code = append(g.code, 0xc3)
	c.streamUpdate = len(g.code)
	g.label("stream_update")
	actorTerminalSaveV3(x)
	x.sub64Imm32(4, 8)
	x.mov64(5, 7)
	x.mov64(12, 6)
	x.mov64(13, 2)
	c.streamPreflightV3("stream_update_invalid")
	// Reject input/context aliases and wrapping/noncanonical source extents
	// before any source byte is read. Empty updates permit a null source.
	x.cmp64Imm8(13, 0)
	g.je("stream_update_done")
	x.cmp64Imm8(12, 0)
	g.je("stream_update_invalid")
	x.mov64(8, 12)
	emitSHASegmentsRegisterV1(x, 0x01, 8, 13)
	g.jb("stream_update_invalid")
	appendRuntimeTrustedMov64ImmV1(x, 9, actorTerminalUserLimitV3)
	appendRuntimeTrustedCmp64V1(x, 8, 9)
	g.ja("stream_update_invalid")
	x.mov64(9, 5)
	x.add64Imm32(9, actorTerminalStreamBytesV3)
	appendRuntimeTrustedCmp64V1(x, 12, 9)
	g.jb("stream_update_overlap")
	g.jmp("stream_update_sum")
	g.label("stream_update_overlap")
	appendRuntimeTrustedCmp64V1(x, 5, 8)
	g.jb("stream_update_invalid")
	g.label("stream_update_sum")
	x.load64(0, 5, actorTerminalStreamTotalV3)
	emitSHASegmentsRegisterV1(x, 0x01, 0, 13)
	g.jb("stream_update_invalid")
	appendRuntimeTrustedMov64ImmV1(x, 2, (uint64(1)<<61)-1)
	appendRuntimeTrustedCmp64V1(x, 0, 2)
	g.ja("stream_update_invalid")
	x.store64(5, actorTerminalStreamTotalV3, 0)
	g.label("stream_consume")
	x.cmp64Imm8(13, 0)
	g.je("stream_update_done")
	x.load64(8, 5, actorTerminalStreamUsedV3)
	x.cmp64Imm8(8, 0)
	g.jne("stream_partial")
	x.cmp64Imm8(13, 64)
	g.jb("stream_partial")
	g.call("stream_compress")
	x.add64Imm32(12, 64)
	x.sub64Imm32(13, 64)
	g.jmp("stream_consume")
	g.label("stream_partial")
	x.mov32Imm(1, 64)
	emitSHASegmentsRegisterV1(x, 0x29, 1, 8)
	appendRuntimeTrustedCmp64V1(x, 1, 13)
	g.jb("stream_copy_count")
	x.mov64(1, 13)
	g.label("stream_copy_count")
	x.mov64(14, 1)
	x.mov64(6, 12)
	x.lea64(7, 5, runtimeTrustedSHA256PaddingOffsetV1)
	emitSHASegmentsRegisterV1(x, 0x01, 7, 8)
	g.code = append(g.code, 0xfc, 0xf3, 0xa4)
	x.mov64(12, 6)
	emitSHASegmentsRegisterV1(x, 0x29, 13, 14)
	emitSHASegmentsRegisterV1(x, 0x01, 8, 14)
	x.store64(5, actorTerminalStreamUsedV3, 8)
	x.cmp64Imm8(8, 64)
	g.jne("stream_consume")
	x.mov64(14, 12)
	x.lea64(12, 5, runtimeTrustedSHA256PaddingOffsetV1)
	// Compression clobbers R14. Preserve the next source in the fixed slot.
	x.store64(4, 0, 14)
	g.call("stream_compress")
	x.load64(12, 4, 0)
	x.xor32(0, 0)
	x.store64(5, actorTerminalStreamUsedV3, 0)
	g.jmp("stream_consume")
	g.label("stream_update_done")
	x.xor32(0, 0)
	g.jmp("stream_update_return")
	g.label("stream_update_invalid")
	x.mov32Imm(0, 1)
	g.label("stream_update_return")
	actorTerminalReturnV3(x, 8)
	c.streamFinal = len(g.code)
	g.label("stream_final")
	actorTerminalSaveV3(x)
	x.sub64Imm32(4, 8)
	x.mov64(5, 7)
	x.store64(4, 0, 6)
	c.streamPreflightV3("stream_final_invalid")
	x.load64(10, 4, 0)
	c.span(10, 32, 1, "stream_final_invalid")
	x.mov64(8, 5)
	x.add64Imm32(8, actorTerminalStreamBytesV3)
	appendRuntimeTrustedCmp64V1(x, 10, 8)
	g.jb("stream_final_overlap")
	g.jmp("stream_pad")
	g.label("stream_final_overlap")
	x.mov64(8, 10)
	x.add64Imm32(8, 32)
	appendRuntimeTrustedCmp64V1(x, 5, 8)
	g.jb("stream_final_invalid")
	g.label("stream_pad")
	x.load64(13, 5, actorTerminalStreamUsedV3)
	x.lea64(7, 5, runtimeTrustedSHA256PaddingOffsetV1)
	emitSHASegmentsRegisterV1(x, 0x01, 7, 13)
	x.mov32Imm(1, 128)
	emitSHASegmentsRegisterV1(x, 0x29, 1, 13)
	x.xor32(0, 0)
	g.code = append(g.code, 0xfc, 0xf3, 0xaa)
	x.lea64(7, 5, runtimeTrustedSHA256PaddingOffsetV1)
	emitSHASegmentsRegisterV1(x, 0x01, 7, 13)
	g.code = append(g.code, 0xc6, 0x07, 0x80)
	x.load64(0, 5, actorTerminalStreamTotalV3)
	x.shift64Imm8(0, 4, 3)
	x.bswap64(0)
	x.cmp64Imm8(13, 55)
	g.ja("stream_pad_two")
	x.store64(5, runtimeTrustedSHA256PaddingOffsetV1+56, 0)
	x.lea64(12, 5, runtimeTrustedSHA256PaddingOffsetV1)
	g.call("stream_compress")
	g.jmp("stream_output")
	g.label("stream_pad_two")
	x.store64(5, runtimeTrustedSHA256PaddingOffsetV1+120, 0)
	x.lea64(12, 5, runtimeTrustedSHA256PaddingOffsetV1)
	g.call("stream_compress")
	x.add64Imm32(12, 64)
	g.call("stream_compress")
	g.label("stream_output")
	x.load64(12, 4, 0)
	for index := range runtimeTrustedSHA256InitialV1 {
		x.load32(0, 5, runtimeTrustedSHA256StateOffsetV1+index*4)
		x.bswap32(0)
		x.store32(12, index*4, 0)
	}
	x.mov32Imm(0, 2)
	x.store64(5, actorTerminalStreamPhaseV3, 0)
	x.xor32(0, 0)
	g.jmp("stream_final_return")
	g.label("stream_final_invalid")
	x.mov32Imm(0, 1)
	g.label("stream_final_return")
	actorTerminalReturnV3(x, 8)
	g.label("stream_compress")
	x.emitBlockV1(12, 5)
	g.code = append(g.code, 0xc3)
}

func (c *actorTerminalCodeV3) streamPreflightV3(bad string) {
	x, g := c.emitter(), c.g
	c.span(5, actorTerminalStreamBytesV3, 8, bad)
	x.load64(0, 5, actorTerminalStreamPhaseV3)
	actorTerminalEqualLiteralV3(x, 0, 1, bad)
	x.load64(8, 5, actorTerminalStreamUsedV3)
	x.cmp64Imm8(8, 63)
	g.ja(bad)
	x.load64(0, 5, actorTerminalStreamTotalV3)
	appendRuntimeTrustedMov64ImmV1(x, 2, (uint64(1)<<61)-1)
	appendRuntimeTrustedCmp64V1(x, 0, 2)
	g.ja(bad)
	x.groupImm32(true, 4, 0, 63)
	appendRuntimeTrustedCmp64V1(x, 0, 8)
	g.jne(bad)
}
