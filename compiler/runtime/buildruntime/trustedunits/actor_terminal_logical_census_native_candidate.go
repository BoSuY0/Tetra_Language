package trustedunits

import (
	"encoding/binary"
	"fmt"
)

// These private helpers are byte-census candidates. They have no TOBJ entry,
// caller binder, lifecycle getter or production selection. The public terminal
// entry still refuses before its first source read. Numeric span checks do not
// prove a native join or whole-VMA PROT_READ. A closed successor must supply
// both before these helpers can become evidence producers.
type actorTerminalLogicalRangeV3 struct {
	rank, entry         uint32
	sourceSlot, offset  int
	count, stride       uint32
	mappingGenerationAt int
	predicate           string
}

func actorTerminalLogicalRangesV3() []actorTerminalLogicalRangeV3 {
	core := []actorTerminalLogicalRangeV3{
		{1, 4, 112, 0, 4096, 896, 128, "composite"},
		{1, 5, 112, 0, 4096, 896, 128, "composite"},
		{1, 6, 112, 0, 4096, 896, 128, "composite"},
	}
	core = append(core, actorTerminalRelationsRangesV3()...)
	return append(core, actorTerminalScopeRangesV3()...)
}

func actorTerminalLogicalLabelV3(r actorTerminalLogicalRangeV3) string {
	return fmt.Sprintf("logical_census_%d_%d", r.rank, r.entry)
}

func actorTerminalInventoryOffsetV3(rank, entry uint32) int {
	starts := [...]int{0, 0, 7, 12, 22, 28, 34}
	return (starts[rank] + int(entry) - 1) * 128
}

// Validate fields independently. The frozen composite contract forbids a
// whole-record zero, copy, compare or CAS. Retained controls are not zeroed.
func actorTerminalCompositeValidV3(row []byte) bool {
	if len(row) != 896 {
		return false
	}
	word := func(at int) uint64 { return binary.LittleEndian.Uint64(row[at:]) }
	lifecycle := word(8)
	if word(0) == 0 || lifecycle>>16 == 0 || (lifecycle&0xffff != 0 && lifecycle&0xffff != 9) ||
		word(96)>>4 == 0 || word(96)&15 != 0 || word(360)>>8 == 0 || word(360)&255 != 0 ||
		word(512) == 0 {
		return false
	}
	for _, span := range [][2]int{{16, 96}, {104, 360}, {368, 512}, {520, 640}, {648, 896}} {
		for _, value := range row[span[0]:span[1]] {
			if value != 0 {
				return false
			}
		}
	}
	owner := word(640)
	return owner&255 == 0 || (owner == ^uint64(255)|15 && lifecycle&0xffff == 9)
}

func (c *actorTerminalCodeV3) emitCompositePredicateV3() {
	x, g := c.emitter(), c.g
	g.label("logical_row_composite")
	bad := "logical_composite_invalid"
	x.load64(0, 7, 0)
	x.cmp64Imm8(0, 0)
	g.je(bad)
	for _, field := range []struct {
		at    int
		shift uint8
	}{{8, 16}, {96, 4}, {360, 8}} {
		x.load64(0, 7, field.at)
		x.mov64(8, 0)
		x.shift64Imm8(0, 5, field.shift)
		x.cmp64Imm8(0, 0)
		g.je(bad)
		x.groupImm32(true, 4, 8, (1<<field.shift)-1)
		if field.at == 8 {
			x.mov64(9, 8)
			x.cmp64Imm8(8, 9)
			g.je("logical_composite_lifecycle_ok")
		}
		x.cmp64Imm8(8, 0)
		g.jne(bad)
		if field.at == 8 {
			g.label("logical_composite_lifecycle_ok")
		}
	}
	for _, span := range [][2]int{{16, 96}, {104, 360}, {368, 512}, {520, 640}, {648, 896}} {
		actorTerminalZeroWordsV3(x, 7, span[0], span[1], bad)
	}
	x.load64(0, 7, 512)
	x.cmp64Imm8(0, 0)
	g.je(bad)
	x.load64(0, 7, 640)
	x.mov64(8, 0)
	x.groupImm32(true, 4, 8, 255)
	x.cmp64Imm8(8, 0)
	g.je("logical_composite_valid")
	actorTerminalEqualLiteralV3(x, 0, ^uint64(255)|15, bad)
	x.cmp64Imm8(9, 9)
	g.jne(bad)
	g.label("logical_composite_valid")
	x.xor32(0, 0)
	g.code = append(g.code, 0xc3)
	g.label(bad)
	x.mov32Imm(0, 1)
	g.code = append(g.code, 0xc3)
}

func (c *actorTerminalCodeV3) emitLogicalCensusHelpersV3(closed actorTerminalIdentityV3) {
	c.emitCompositePredicateV3()
	c.emitRelationPredicatesV3()
	c.emitScopePredicatesV3()
	for _, r := range actorTerminalLogicalRangesV3() {
		group := closed.core
		if r.rank == 3 {
			group = closed.relations
		}
		if r.rank == 2 {
			group = closed.scope
		}
		if r.rank == 5 {
			group = closed.kernelScope
		}
		c.emitLogicalCensusV3(r, group)
	}
}

// The existing scan owns its exact bridge/source copies. This hook uses their
// verified pointers and generations; it supplies no substitute authority.
func (c *actorTerminalCodeV3) emitLogicalCensusScanV3() {
	x, g := c.emitter(), c.g
	for _, r := range actorTerminalLogicalRangesV3() {
		x.load64(7, 5, r.sourceSlot)
		x.add64Imm32(7, r.offset)
		g.jb("scan_invalid")
		x.mov64(6, 13)
		x.load64(2, 5, 128)
		x.load64(1, 5, r.mappingGenerationAt)
		g.call(actorTerminalLogicalLabelV3(r))
		x.cmp64Imm8(0, 0)
		g.jne("scan_invalid")
	}
}

// Private fixture ABI: (source, scratch16384, parent_generation,
// source_mapping_generation). Fixed physical counts are constructor-owned.
// It stages one LOGICAL_CENSUS entry, never a group, unmap or charge receipt.
// Failed scans leave terminal_state zero. A finalized entry cannot be reused.
func (c *actorTerminalCodeV3) emitLogicalCensusV3(r actorTerminalLogicalRangeV3, group [32]byte) {
	x, g := c.emitter(), c.g
	label := actorTerminalLogicalLabelV3(r)
	bad, done, loop := label+"_invalid", label+"_return", label+"_row"
	const frame = 56
	entryAt := actorTerminalInventoryOffsetV3(r.rank, r.entry)
	g.label(label)
	actorTerminalSaveV3(x)
	x.sub64Imm32(4, frame)
	x.mov64(5, 4)
	x.store64(5, 0, 7)
	x.store64(5, 8, 6)
	x.store64(5, 16, 2)
	x.store64(5, 24, 1)
	x.cmp64Imm8(2, 0)
	g.je(bad)
	x.cmp64Imm8(1, 0)
	g.je(bad)
	c.span(7, int(r.count)*int(r.stride), 8, bad)
	c.span(6, actorTerminalScratchBytesV3, 64, bad)
	x.mov64(0, 5)
	x.sub64Imm32(0, 544)
	g.jb(bad)
	x.store64(5, 48, 0)
	c.span(0, frame+600, 8, bad)
	c.separate(0, int(r.count)*int(r.stride), 8, actorTerminalScratchBytesV3, bad)
	c.separate(0, int(r.count)*int(r.stride), 48, frame+600, bad)
	c.separate(8, actorTerminalScratchBytesV3, 48, frame+600, bad)
	x.load64(13, 5, 8)
	x.load32(0, 13, entryAt+124)
	x.cmp64Imm8(0, 0)
	g.jne(bad)
	for at := 0; at < 128; at += 8 {
		x.xor32(0, 0)
		x.store64(13, entryAt+at, 0)
	}
	x.lea64(7, 13, actorTerminalStreamContextV3)
	g.call("stream_init")
	x.cmp64Imm8(0, 0)
	g.jne(bad)
	prefix := []byte(actorTerminalCensusDomainV3)
	prefix = binary.LittleEndian.AppendUint32(prefix, r.rank)
	prefix = binary.LittleEndian.AppendUint32(prefix, r.entry)
	prefix = binary.LittleEndian.AppendUint64(prefix, uint64(r.count))
	c.logicalStoreBytesV3(actorTerminalSourceScratchV3, prefix)
	x.lea64(7, 13, actorTerminalStreamContextV3)
	x.lea64(6, 13, actorTerminalSourceScratchV3)
	x.mov32Imm(2, uint32(len(prefix)))
	g.call("stream_update")
	x.cmp64Imm8(0, 0)
	g.jne(bad)
	x.load64(0, 5, 0)
	x.store64(5, 32, 0)
	x.xor32(0, 0)
	x.store64(5, 40, 0)
	g.label(loop)
	c.logicalPredicateCallV3(r, bad)
	for at := 0; at < 128; at += 8 {
		x.xor32(0, 0)
		x.store64(13, actorTerminalCensusScratchV3+at, 0)
	}
	for _, field := range []struct {
		at    int
		value uint64
	}{
		{0, uint64(128)<<32 | 1}, {8, uint64(r.entry)<<32 | uint64(r.rank)},
		{24, uint64(r.entry)<<32 | uint64(r.stride)},
	} {
		appendRuntimeTrustedMov64ImmV1(x, 0, field.value)
		x.store64(13, actorTerminalCensusScratchV3+field.at, 0)
	}
	x.load64(0, 5, 40)
	x.store64(13, actorTerminalCensusScratchV3+16, 0)
	x.load64(0, 5, 16)
	x.store64(13, actorTerminalCensusScratchV3+96, 0)
	c.logicalStoreBytesV3(actorTerminalCensusScratchV3+32, group[:])
	// SHA reads the immutable source directly. It does not copy, compare or
	// clear a composite record. The endpoint fields are checked again afterward.
	x.load64(7, 5, 32)
	x.mov32Imm(6, r.stride)
	x.lea64(2, 13, actorTerminalCensusScratchV3+64)
	g.call("row_sha")
	x.cmp64Imm8(0, 0)
	g.jne(bad)
	c.logicalPredicateCallV3(r, bad)
	x.lea64(7, 13, actorTerminalStreamContextV3)
	x.lea64(6, 13, actorTerminalCensusScratchV3)
	x.mov32Imm(2, 128)
	g.call("stream_update")
	x.cmp64Imm8(0, 0)
	g.jne(bad)
	x.load64(0, 5, 32)
	x.add64Imm32(0, int(r.stride))
	g.jb(bad)
	x.store64(5, 32, 0)
	x.load64(0, 5, 40)
	x.add64Imm32(0, 1)
	x.store64(5, 40, 0)
	appendRuntimeTrustedMov64ImmV1(x, 2, uint64(r.count))
	appendRuntimeTrustedCmp64V1(x, 0, 2)
	g.jb(loop)
	g.jne(bad)
	x.lea64(7, 13, actorTerminalStreamContextV3)
	x.lea64(6, 13, entryAt+80)
	g.call("stream_final")
	x.cmp64Imm8(0, 0)
	g.jne(bad)
	for _, field := range []struct {
		at    int
		value uint64
	}{
		{0, uint64(128)<<32 | 1}, {8, uint64(r.entry)<<32 | uint64(r.rank)},
		{16, uint64(4) << 32}, {40, uint64(r.count)},
	} {
		appendRuntimeTrustedMov64ImmV1(x, 0, field.value)
		x.store64(13, entryAt+field.at, 0)
	}
	x.load64(0, 5, 16)
	x.store64(13, entryAt+24, 0)
	c.logicalStoreBytesV3(entryAt+48, group[:])
	x.mov32Imm(0, 1)
	x.store32(13, entryAt+124, 0)
	x.xor32(0, 0)
	g.jmp(done)
	g.label(bad)
	x.mov32Imm(0, 1)
	g.label(done)
	actorTerminalReturnV3(x, frame)
}

func (c *actorTerminalCodeV3) logicalPredicateCallV3(r actorTerminalLogicalRangeV3, bad string) {
	x, g := c.emitter(), c.g
	x.load64(7, 5, 32)
	x.load64(6, 5, 24)
	x.load64(2, 5, 40)
	g.call("logical_row_" + r.predicate)
	x.cmp64Imm8(0, 0)
	g.jne(bad)
}

func (c *actorTerminalCodeV3) logicalStoreBytesV3(at int, raw []byte) {
	x := c.emitter()
	for n := 0; n < len(raw); n += 8 {
		var word [8]byte
		copy(word[:], raw[n:])
		appendRuntimeTrustedMov64ImmV1(x, 0, binary.LittleEndian.Uint64(word[:]))
		x.store64(13, at+n, 0)
	}
}
