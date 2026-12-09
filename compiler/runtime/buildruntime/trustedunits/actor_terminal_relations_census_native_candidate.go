package trustedunits

import (
	"encoding/binary"
	"fmt"
)

func actorTerminalRelationsRangesV3() []actorTerminalLogicalRangeV3 {
	const metadataGeneration = actorTerminalSourceCopiesV3 + 2*128 + 16
	return []actorTerminalLogicalRangeV3{
		{3, 3, 64, 0, 4096, 128, metadataGeneration, "relation_3"},
		{3, 4, 64, 23592960, 32768, 128, metadataGeneration, "relation_4"},
		{3, 5, 64, 27787264, 131072, 128, metadataGeneration, "relation_5"},
		{3, 6, 64, 44564480, 32768, 128, metadataGeneration, "relation_6"},
		{3, 7, 64, 48758784, 262144, 32, metadataGeneration, "relation_7"},
		{3, 8, 64, 57147392, 65536, 64, metadataGeneration, "relation_8"},
		{3, 9, 64, 61341696, 4096, 192, metadataGeneration, "relation_9"},
		{3, 10, 72, 0, 262144, 64, actorTerminalSourceCopiesV3 + 3*128 + 16, "relation_10"},
	}
}

// These are source-byte endpoints, not proofs of bitmap conservation, remote
// closure, supervisor closure, native join or receipt publication. Those remain
// required before a rank-3 group can be produced. Every retained byte is hashed.
func actorTerminalRelationRowValidV3(entry uint32, row []byte) bool {
	sizes := map[uint32]int{3: 128, 4: 128, 5: 128, 6: 128, 7: 32, 8: 64, 9: 192, 10: 64}
	if sizes[entry] == 0 || len(row) != sizes[entry] {
		return false
	}
	word := func(at int) uint64 { return binary.LittleEndian.Uint64(row[at:]) }
	zero := func(first, end int) bool {
		for _, v := range row[first:end] {
			if v != 0 {
				return false
			}
		}
		return true
	}
	control := func(free, retired uint32) bool {
		return word(0)>>32 != 0 && (uint32(word(0)) == free ||
			word(0) == uint64(^uint32(0))<<32|uint64(retired))
	}
	switch entry {
	case 3:
		return zero(0, 128) || (word(0)>>32 != 0 && uint32(word(0)) == 2 &&
			word(8) != 0 && zero(16, 32) && word(32) != 0 && word(48) != 0 &&
			word(48)&63 == 0 && word(56)&^uint64(1) == 0 && word(64) != 0 &&
			word(72) != 0 && zero(80, 128))
	case 4, 5, 6:
		kind := (entry - 3) << 4
		if !control(kind, kind|7) {
			return false
		}
		indexAt, initial := 80, uint64(^uint32(0))
		if entry == 4 {
			indexAt, initial = 112, ^uint64(0)
		}
		if entry == 5 {
			initial = ^uint64(0)
		}
		// Main's native initializer retains NONE indexes. Its actual model
		// scrubbers clear them to zero. Accept only those exact terminal forms;
		// NONE is admitted solely in a generation-one FREE constructor row.
		return zero(8, indexAt) && zero(indexAt+8, 128) &&
			(word(indexAt) == 0 || (word(0) == uint64(1)<<32|uint64(kind) && word(indexAt) == initial))
	case 7:
		return control(0, 7) && zero(8, 32)
	case 8:
		if word(0)>>32 == 0 || !zero(56, 64) {
			return false
		}
		return (uint32(word(0)) == 0 && zero(8, 56)) || uint32(word(0)) == 3 ||
			word(0) == uint64(^uint32(0))<<32|4
	case 9:
		if word(0)>>32 == 0 || !zero(16, 32) || !zero(136, 160) || !zero(168, 192) {
			return false
		}
		return (uint32(word(0)) == 0 && zero(8, 192)) || uint32(word(0)) == 2 ||
			(uint32(word(0)) == 6 && word(8) == ^uint64(0))
	case 10:
		return zero(0, 64)
	}
	return false
}

func (c *actorTerminalCodeV3) logicalLow32ControlV3(free, retired uint32, bad, valid string) {
	x, g := c.emitter(), c.g
	x.load64(0, 7, 0)
	x.mov64(8, 0)
	x.shift64Imm8(8, 5, 32)
	x.cmp64Imm8(8, 0)
	g.je(bad)
	x.mov32(8, 0)
	appendRuntimeTrustedMov64ImmV1(x, 2, uint64(free))
	appendRuntimeTrustedCmp64V1(x, 8, 2)
	g.je(valid)
	actorTerminalEqualLiteralV3(x, 0, uint64(^uint32(0))<<32|uint64(retired), bad)
	g.label(valid)
}

func (c *actorTerminalCodeV3) emitRelationPredicatesV3() {
	x, g := c.emitter(), c.g
	for entry := uint32(3); entry <= 10; entry++ {
		prefix := fmt.Sprintf("logical_relation_%d", entry)
		bad, valid := prefix+"_invalid", prefix+"_valid"
		g.label(fmt.Sprintf("logical_row_relation_%d", entry))
		switch entry {
		case 3:
			x.xor32(8, 8)
			for at := 0; at < 128; at += 8 {
				x.load64(0, 7, at)
				emitSHASegmentsRegisterV1(x, 0x09, 8, 0)
			}
			x.cmp64Imm8(8, 0)
			g.je(valid)
			x.load64(0, 7, 0)
			x.mov64(8, 0)
			x.shift64Imm8(8, 5, 32)
			x.cmp64Imm8(8, 0)
			g.je(bad)
			x.mov32(0, 0)
			actorTerminalEqualLiteralV3(x, 0, 2, bad)
			for _, at := range []int{8, 32, 48, 64, 72} {
				x.load64(0, 7, at)
				x.cmp64Imm8(0, 0)
				g.je(bad)
			}
			x.load64(0, 7, 48)
			x.groupImm32(true, 4, 0, 63)
			x.cmp64Imm8(0, 0)
			g.jne(bad)
			x.load64(0, 7, 56)
			appendRuntimeTrustedMov64ImmV1(x, 2, ^uint64(1))
			emitSHASegmentsRegisterV1(x, 0x21, 0, 2)
			x.cmp64Imm8(0, 0)
			g.jne(bad)
			actorTerminalZeroWordsV3(x, 7, 16, 32, bad)
			actorTerminalZeroWordsV3(x, 7, 80, 128, bad)
		case 4, 5, 6:
			kind := (entry - 3) << 4
			c.logicalLow32ControlV3(kind, kind|7, bad, prefix+"_control_ok")
			indexAt, initial := 80, uint64(^uint32(0))
			if entry == 4 {
				indexAt, initial = 112, ^uint64(0)
			}
			if entry == 5 {
				initial = ^uint64(0)
			}
			actorTerminalZeroWordsV3(x, 7, 8, indexAt, bad)
			actorTerminalZeroWordsV3(x, 7, indexAt+8, 128, bad)
			x.load64(0, 7, indexAt)
			x.cmp64Imm8(0, 0)
			g.je(valid)
			actorTerminalEqualLiteralV3(x, 0, initial, bad)
			x.load64(0, 7, 0)
			actorTerminalEqualLiteralV3(x, 0, uint64(1)<<32|uint64(kind), bad)
		case 7:
			c.logicalLow32ControlV3(0, 7, bad, prefix+"_control_ok")
			actorTerminalZeroWordsV3(x, 7, 8, 32, bad)
		case 8, 9:
			x.load64(0, 7, 0)
			x.mov64(8, 0)
			x.shift64Imm8(8, 5, 32)
			x.cmp64Imm8(8, 0)
			g.je(bad)
			x.mov32(8, 0)
			if entry == 8 {
				actorTerminalZeroWordsV3(x, 7, 56, 64, bad)
			} else {
				for _, span := range [][2]int{{16, 32}, {136, 160}, {168, 192}} {
					actorTerminalZeroWordsV3(x, 7, span[0], span[1], bad)
				}
			}
			x.cmp64Imm8(8, 0)
			g.je(prefix + "_free")
			terminal, retired := uint64(3), uint64(4)
			if entry == 9 {
				terminal, retired = 2, 6
			}
			appendRuntimeTrustedMov64ImmV1(x, 2, terminal)
			appendRuntimeTrustedCmp64V1(x, 8, 2)
			g.je(valid)
			if entry == 9 {
				// Registry retirement exhausts the u64 binding generation,
				// not the control's retained u32 record generation (section 12).
				actorTerminalEqualLiteralV3(x, 8, 6, bad)
				x.load64(0, 7, 8)
				actorTerminalEqualLiteralV3(x, 0, ^uint64(0), bad)
				g.jmp(valid)
			}
			x.load64(0, 7, 0)
			actorTerminalEqualLiteralV3(x, 0, uint64(^uint32(0))<<32|retired, bad)
			g.jmp(valid)
			g.label(prefix + "_free")
			end := 64
			if entry == 9 {
				end = 192
			}
			actorTerminalZeroWordsV3(x, 7, 8, end, bad)
		case 10:
			actorTerminalZeroWordsV3(x, 7, 0, 64, bad)
		}
		g.label(valid)
		x.xor32(0, 0)
		g.code = append(g.code, 0xc3)
		g.label(bad)
		x.mov32Imm(0, 1)
		g.code = append(g.code, 0xc3)
	}
}
