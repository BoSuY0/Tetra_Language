package trustedunits

import (
	"encoding/binary"
	"fmt"
)

func actorTerminalScopeRangesV3() []actorTerminalLogicalRangeV3 {
	const generation = actorTerminalSourceCopiesV3 + 128 + 16
	return []actorTerminalLogicalRangeV3{
		{2, 2, 56, 4096, 4097, 256, generation, "scope_2"},
		{2, 3, 56, 1052928, 131104, 320, generation, "scope_3"},
		{2, 4, 56, 43006208, 4096, 192, generation, "scope_4"},
		{2, 5, 56, 43792640, 4097, 576, generation, "scope_5"},
		{5, 3, 80, 0, 33024, 64, actorTerminalSourceCopiesV3 + 4*128 + 16, "kernel_scope"},
		{5, 4, 88, 4096, 4097, 128, actorTerminalSourceCopiesV3 + 5*128 + 16, "deadline_node"},
		{5, 5, 88, 528512, 4112, 4, actorTerminalSourceCopiesV3 + 5*128 + 16, "deadline_heap"},
		{5, 6, 88, 0, 1, 4096, actorTerminalSourceCopiesV3 + 5*128 + 16, "deadline_header"},
	}
}

// The rank-2 frozen leaf requires CLOSED or RETIRED owners. Unlike the islands
// port, this candidate refuses EMPTY owners. Main's ordinary unbind currently
// ends in EMPTY; that lifecycle gap cannot be repaired by a census predicate.
// See actor_runtime_integrated_v1.md inventory 2/2 and
// actor_structured_scope_v1.md section 6.2. No complete group is produced here.
func actorTerminalScopeRowValidV3(entry uint32, row []byte, ordinal uint64) bool {
	sizes := map[uint32]int{2: 256, 3: 320, 4: 192, 5: 576}
	if sizes[entry] == 0 || len(row) != sizes[entry] {
		return false
	}
	word := func(at int) uint64 { return binary.LittleEndian.Uint64(row[at:]) }
	zero := func(first, end int) bool {
		for _, value := range row[first:end] {
			if value != 0 {
				return false
			}
		}
		return true
	}
	switch entry {
	case 2:
		if ordinal > 4096 || word(0)>>16 == 0 || word(0)&0xffff != 4 && word(0)&0xffff != 5 ||
			word(32)>>32 != 0 {
			return false
		}
		if ordinal != 4096 && word(0)&0xffff == 5 {
			return word(0) == ^uint64(0xffff)|5 && zero(8, 32) && zero(40, 256)
		}
		if word(8) != ordinal+1 || word(16) == 0 || word(24) != 0 || !zero(40, 120) ||
			!zero(128, 168) || !zero(176, 192) || !zero(224, 256) || zero(192, 224) {
			return false
		}
		if ordinal == 4096 {
			// Coordinator RETIRED is a fail-stop, not a terminal CLOSED endpoint.
			return word(0)&0xffff == 4 && word(120) == 3 && word(168)>>4 != 0 && word(168)&15 == 0
		}
		return (word(120) == 1 || word(120) == 2) && word(168) == 0
	case 3:
		return (word(0)&255 == 0 && word(0)>>8 != 0 || word(0) == ^uint64(255)|7) &&
			word(8) == word(0)>>8 && zero(16, 320)
	case 4:
		return (word(0)&4095 == 0 || word(0) == ^uint64(4095)|8) && zero(8, 192)
	case 5:
		return ordinal <= 4096 && zero(16, 576) &&
			(ordinal == 4096 && word(0) != 0 || ordinal < 4096 && zero(0, 16))
	}
	return false
}

func (c *actorTerminalCodeV3) emitScopePredicatesV3() {
	x, g := c.emitter(), c.g
	for entry := uint32(2); entry <= 5; entry++ {
		prefix := fmt.Sprintf("logical_scope_%d", entry)
		bad, valid := prefix+"_invalid", prefix+"_valid"
		g.label(fmt.Sprintf("logical_row_scope_%d", entry))
		switch entry {
		case 2:
			x.mov64(10, 2)
			x.groupImm32(true, 7, 10, 4096)
			g.ja(bad)
			x.load64(0, 7, 0)
			x.mov64(8, 0)
			x.shift64Imm8(8, 5, 16)
			x.cmp64Imm8(8, 0)
			g.je(bad)
			x.mov64(9, 0)
			x.groupImm32(true, 4, 9, 65535)
			x.cmp64Imm8(9, 4)
			g.je(prefix + "_closed")
			x.cmp64Imm8(9, 5)
			g.jne(bad)
			x.groupImm32(true, 7, 10, 4096)
			g.je(bad) // The coordinator must retain CLOSED until its mapping receipt.
			actorTerminalEqualLiteralV3(x, 0, ^uint64(0xffff)|5, bad)
			actorTerminalZeroWordsV3(x, 7, 8, 32, bad)
			actorTerminalZeroWordsV3(x, 7, 40, 256, bad)
			g.jmp(prefix + "_bitmap")
			g.label(prefix + "_closed")
			x.mov64(8, 10)
			x.add64Imm32(8, 1)
			x.load64(0, 7, 8)
			appendRuntimeTrustedCmp64V1(x, 0, 8)
			g.jne(bad)
			x.load64(0, 7, 16)
			x.cmp64Imm8(0, 0)
			g.je(bad)
			for _, span := range [][2]int{{24, 32}, {40, 120}, {128, 168}, {176, 192}, {224, 256}} {
				actorTerminalZeroWordsV3(x, 7, span[0], span[1], bad)
			}
			x.xor32(8, 8)
			for at := 192; at < 224; at += 8 {
				x.load64(0, 7, at)
				emitSHASegmentsRegisterV1(x, 0x09, 8, 0)
			}
			x.cmp64Imm8(8, 0)
			g.je(bad)
			x.groupImm32(true, 7, 10, 4096)
			g.je(prefix + "_coordinator")
			x.load64(0, 7, 120)
			x.cmp64Imm8(0, 1)
			g.je(prefix + "_ordinary_kind")
			actorTerminalEqualLiteralV3(x, 0, 2, bad)
			g.label(prefix + "_ordinary_kind")
			actorTerminalZeroWordsV3(x, 7, 168, 176, bad)
			g.jmp(prefix + "_bitmap")
			g.label(prefix + "_coordinator")
			x.load64(0, 7, 120)
			actorTerminalEqualLiteralV3(x, 0, 3, bad)
			x.load64(0, 7, 168)
			x.mov64(8, 0)
			x.groupImm32(true, 4, 8, 15)
			x.cmp64Imm8(8, 0)
			g.jne(bad)
			x.shift64Imm8(0, 5, 4)
			x.cmp64Imm8(0, 0)
			g.je(bad)
			g.label(prefix + "_bitmap")
			x.load64(0, 7, 32)
			x.shift64Imm8(0, 5, 32)
			x.cmp64Imm8(0, 0)
			g.jne(bad)
		case 3:
			actorTerminalControlV3(x, 7, 0, 8, 0, 7, bad, prefix)
			x.load64(0, 7, 0)
			x.shift64Imm8(0, 5, 8)
			x.load64(8, 7, 8)
			appendRuntimeTrustedCmp64V1(x, 0, 8)
			g.jne(bad)
			actorTerminalZeroWordsV3(x, 7, 16, 320, bad)
		case 4:
			x.load64(0, 7, 0)
			x.mov64(8, 0)
			x.groupImm32(true, 4, 8, 4095)
			x.cmp64Imm8(8, 0)
			g.je(prefix + "_empty")
			actorTerminalEqualLiteralV3(x, 0, ^uint64(4095)|8, bad)
			g.label(prefix + "_empty")
			actorTerminalZeroWordsV3(x, 7, 8, 192, bad)
		case 5:
			x.groupImm32(true, 7, 2, 4096)
			g.ja(bad)
			g.je(prefix + "_coordinator")
			actorTerminalZeroWordsV3(x, 7, 0, 16, bad)
			g.jmp(prefix + "_tail")
			g.label(prefix + "_coordinator")
			x.load64(0, 7, 0)
			x.cmp64Imm8(0, 0)
			g.je(bad)
			g.label(prefix + "_tail")
			actorTerminalZeroWordsV3(x, 7, 16, 576, bad)
		}
		g.label(valid)
		x.xor32(0, 0)
		g.code = append(g.code, 0xc3)
		g.label(bad)
		x.mov32Imm(0, 1)
		g.code = append(g.code, 0xc3)
	}
	for name, predicate := range map[string]actorTerminalPredicateV3{
		"kernel_scope": actorTerminalScopeBindingV3, "deadline_node": actorTerminalDeadlineNodeV3,
		"deadline_heap": actorTerminalDeadlineHeapV3, "deadline_header": actorTerminalDeadlineHeaderV3,
	} {
		g.labels["logical_row_"+name] = c.predicates[predicate]
	}
}
