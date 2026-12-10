package x64core

import (
	"fmt"

	"tetra_language/compiler/codegen/backend/x64"
	"tetra_language/compiler/codegen/machine"
	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/ir/ssair"
)

// A reduction can process multiple signed i32 elements at a time if it only reads
// unit-stride streams and updates its induction variable and accumulator.
// The scalar loop is retained for its tail and for cases that fail the
// runtime range guards. In particular, the guards cannot erase a scalar trap.
type nativeReduction struct {
	index, sum int
	limit      frameInput
	streams    [2]reductionStream
	second     ir.IRInstrKind
}

type reductionStream struct {
	base, length frameInput
	offset       frameInput
}

type frameInput struct {
	slot     int // -1 means immediate
	imm      int32
	external bool
	value    ssair.NativeValue
}

type reductionGraph struct {
	ops                   []machine.NativeInstruction
	defs                  []int // instruction index plus one
	firstUse, lastUse     []int
	start, bodyStart, end int
}

func nativeReductions(body *machine.NativeFunction) map[int]nativeReduction {
	if len(body.Blocks) < 3 {
		return nil
	}
	g := reductionGraph{
		ops: body.Ops, defs: make([]int, len(body.Types)),
		firstUse: make([]int, len(body.Types)), lastUse: make([]int, len(body.Types)),
	}
	record := func(v ssair.NativeValue, i int) {
		if g.firstUse[v] == 0 || i < g.firstUse[v] {
			g.firstUse[v] = i
		}
		g.lastUse[v] = max(g.lastUse[v], i)
	}
	for i, op := range body.Ops {
		if op.Encoding.Kind == ir.IRLocalAddr || op.Encoding.HasMemoryRawBounds {
			return nil
		}
		for _, v := range op.Defs {
			g.defs[v] = i + 1
		}
		for _, v := range op.Uses {
			record(v, i+1)
		}
	}
	for _, b := range body.Blocks {
		for _, edge := range b.Edges {
			for _, v := range edge.Args {
				record(v, b.End)
			}
		}
	}
	var out map[int]nativeReduction
	for b := 0; b+1 < len(body.Blocks); b++ {
		head, loop := body.Blocks[b], body.Blocks[b+1]
		if !head.Reachable || !loop.Reachable || head.End-head.Start < 2 ||
			loop.End-loop.Start < 2 || len(head.Params)+len(loop.Params) != 0 ||
			len(head.Edges) != 2 || head.Edges[1].To != b+1 ||
			len(loop.Edges) != 1 || loop.Edges[0].To != b {
			continue
		}
		if p, ok := g.reduction(head.Start, head.End, loop.End); ok {
			if out == nil {
				out = make(map[int]nativeReduction)
			}
			out[head.Start] = p
		}
	}
	return out
}

func (g reductionGraph) producer(v ssair.NativeValue) *machine.NativeInstruction {
	if i := g.defs[v]; i != 0 {
		return &g.ops[i-1]
	}
	return nil
}

func (g reductionGraph) input(v ssair.NativeValue) (frameInput, bool) {
	p := g.producer(v)
	if p != nil {
		switch p.Encoding.Kind {
		case ir.IRLoadLocal:
			return frameInput{slot: p.Encoding.Local, external: g.defs[v] <= g.start, value: v}, true
		case ir.IRConstI32:
			return frameInput{slot: -1, imm: p.Encoding.Imm}, true
		}
	}
	return frameInput{}, false
}

func (g reductionGraph) reduction(start, headEnd, end int) (nativeReduction, bool) {
	g.start, g.bodyStart, g.end = start, headEnd, end
	var p nativeReduction
	first, condition, back := g.ops[start], g.ops[headEnd-1], g.ops[end-1]
	if first.Encoding.Kind != ir.IRLabel || condition.Encoding.Kind != ir.IRJmpIfZero ||
		condition.Fallthrough || len(condition.Uses) != 1 ||
		back.Encoding.Kind != ir.IRJmp || back.Fallthrough ||
		first.Encoding.Label != back.Encoding.Label {
		return p, false
	}
	cmp := g.producer(condition.Uses[0])
	if cmp == nil || cmp.Encoding.Kind != ir.IRCmpLtI32 || g.defs[condition.Uses[0]] <= start {
		return p, false
	}
	index, ok := g.input(cmp.Uses[0])
	if !ok || index.slot < 0 || index.external {
		return p, false
	}
	p.index = index.slot
	p.limit, ok = g.input(cmp.Uses[1])
	if !ok || p.limit.slot == p.index {
		return p, false
	}
	var bump, total *machine.NativeInstruction
	loads := 0
	for i := start; i < end; i++ {
		op := &g.ops[i]
		for _, v := range op.Defs {
			// The scalar header still executes after the vector groups.
			// A definition from the skipped body must stay within the loop.
			if i >= headEnd && ((g.firstUse[v] != 0 && g.firstUse[v] <= start) ||
				g.lastUse[v] > end) {
				return p, false
			}
		}
		switch op.Encoding.Kind {
		case ir.IRLoadLocal:
			if (bump != nil && op.Encoding.Local == bump.Encoding.Local) ||
				(total != nil && op.Encoding.Local == total.Encoding.Local) {
				return p, false
			}
		case ir.IRIndexLoadI32, ir.IRIndexLoadI32Unchecked:
			if i < headEnd {
				return p, false
			}
			loads++
		case ir.IRConstI32, ir.IRLabel, ir.IRJmpIfZero, ir.IRJmp,
			ir.IRAddI32, ir.IRSubI32, ir.IRMulI32, ir.IRCmpLtI32:
		case ir.IRStoreLocal:
			if i < headEnd {
				return p, false
			}
			if op.Encoding.Local == p.index && bump == nil {
				bump = op
			} else if op.Encoding.Local != p.index && total == nil {
				total = op
			} else {
				return p, false
			}
		default:
			return p, false
		}
	}
	if bump == nil || total == nil || len(bump.Uses) != 1 || len(total.Uses) != 1 {
		return p, false
	}
	p.sum = total.Encoding.Local
	if p.limit.slot == p.sum {
		return p, false
	}
	for _, op := range g.ops {
		in := op.Encoding
		switch in.Kind {
		case ir.IRStackSliceU8, ir.IRStackSliceU16, ir.IRStackSliceI32:
			if (p.sum >= in.Local && p.sum-in.Local < in.ArgSlots) ||
				(p.index >= in.Local && p.index-in.Local < in.ArgSlots) {
				return p, false
			}
		}
	}
	next, acc := g.producer(bump.Uses[0]), g.producer(total.Uses[0])
	if next == nil || next.Encoding.Kind != ir.IRAddI32 ||
		acc == nil || acc.Encoding.Kind != ir.IRAddI32 {
		return p, false
	}
	in, left := g.input(next.Uses[0])
	step, right := g.input(next.Uses[1])
	sum, sumOK := g.input(acc.Uses[0])
	if !left || !right || in.external || in.slot != p.index || step.slot >= 0 || step.imm != 1 ||
		!sumOK || sum.external || sum.slot != p.sum {
		return p, false
	}
	term := acc.Uses[1]
	if p.streams[0], ok = g.stream(term, p.index, p.sum); ok {
		return p, loads == 1
	}
	expr := g.producer(term)
	if expr == nil || loads != 2 || len(expr.Uses) != 2 || expr.Uses[0] == expr.Uses[1] {
		return p, false
	}
	switch expr.Encoding.Kind {
	case ir.IRAddI32, ir.IRSubI32, ir.IRMulI32:
	default:
		return p, false
	}
	for i, value := range expr.Uses {
		p.streams[i], ok = g.stream(value, p.index, p.sum)
		if !ok {
			return p, false
		}
	}
	p.second = expr.Encoding.Kind
	return p, true
}

func (g reductionGraph) stream(value ssair.NativeValue, index, sum int) (reductionStream, bool) {
	out := reductionStream{offset: frameInput{slot: -1}}
	load := g.producer(value)
	if load == nil || (load.Encoding.Kind != ir.IRIndexLoadI32 &&
		load.Encoding.Kind != ir.IRIndexLoadI32Unchecked) ||
		g.defs[value] <= g.bodyStart || g.defs[value] > g.end {
		return out, false
	}
	base, b := g.input(load.Uses[0])
	length, l := g.input(load.Uses[1])
	// Even a malformed negative bound must take the scalar path.
	if !b || !l || base.slot < 0 || length.slot < 0 ||
		base.slot == index || base.slot == sum || length.slot == index || length.slot == sum {
		return out, false
	}
	out.base, out.length = base, length
	at := load.Uses[2]
	if input, ok := g.input(at); ok && input.slot == index && !input.external {
		return out, true
	}
	add := g.producer(at)
	if add == nil || add.Encoding.Kind != ir.IRAddI32 {
		return out, false
	}
	a, aOK := g.input(add.Uses[0])
	bias, bOK := g.input(add.Uses[1])
	if !aOK || !bOK {
		return out, false
	}
	if bias.slot == index {
		a, bias = bias, a
	}
	out.offset = bias
	return out, a.slot == index && !a.external && bias.slot != sum && bias.slot != index
}

func (f *nativeFrame) readInput(reg byte, in frameInput) {
	if in.slot < 0 {
		emitRegisterConstant(f.e, reg, uint64(uint32(in.imm)))
	} else if in.external {
		f.read(in.value, reg)
	} else if home := f.a.LocalHomes[in.slot]; home != "" {
		emitNativeMove(f.e, reg, nativeRegCode(home))
	} else {
		f.loadFrame(reg, in.slot)
	}
}

func (f *nativeFrame) writeInput(reg byte, slot int) {
	if home := f.a.LocalHomes[slot]; home != "" {
		emitNativeMove(f.e, nativeRegCode(home), reg)
	} else {
		f.storeFrame(reg, slot)
	}
}

func (f *nativeFrame) emitReduction(p nativeReduction, opt x64.CodegenOptions) error {
	e := f.e
	avx512, err := opt.AllowsIntelAVX512FCodegen()
	if err != nil {
		return err
	}
	avx2, err := opt.AllowsIntelAVX2Codegen()
	if err != nil {
		return err
	}
	lanes := byte(4)
	if avx512 {
		lanes = 16
	} else if avx2 {
		lanes = 8
	}
	f.readInput(nativeRCX, frameInput{slot: p.index})
	f.readInput(nativeRDX, p.limit)
	e.Emit(0x85, 0xc9) // test ecx, ecx
	fail := []int{scalarBranch(e, 0x88)}
	emitRegisterCompare(e, nativeRDX, nativeRCX, false)
	fail = append(fail, e.JleRel32())
	streamCount := 1
	if p.second != 0 {
		streamCount++
	}
	for i := 0; i < streamCount; i++ {
		s := p.streams[i]
		f.readInput(7, s.offset) // EDI: base offset
		f.readInput(6, s.length)
		e.Emit(0x85, 0xff) // test edi, edi
		fail = append(fail, scalarBranch(e, 0x88))
		e.Emit(0x85, 0xf6) // test esi, esi
		fail = append(fail, scalarBranch(e, 0x88))
		e.Emit(0x29, 0xfe) // sub esi, edi: remaining valid length
		emitRegisterCompare(e, nativeRDX, 6, false)
		fail = append(fail, e.JgRel32())
		register := i
		if lanes > 4 {
			register = 1 - i // The wide loop loads its first stream from r9.
		}
		f.readInput(byte(8+register), s.base)
		if s.offset.slot >= 0 || s.offset.imm != 0 {
			// lea r8/r9, [r8/r9+rdi*4]
			e.Emit(0x4d, 0x8d, byte(4|register<<3), byte(0xb8|register))
		}
	}
	// eax = (limit - index) rounded down to a whole vector.
	e.Emit(0x89, 0xd0, 0x29, 0xc8, 0x83, 0xe0, -lanes)
	fail = append(fail, e.JzRel32())
	e.Emit(0x01, 0xc8) // eax = end of the full vector groups
	if lanes > 4 {
		if err := emitWideReduction(e, lanes, p.second); err != nil {
			return err
		}
	} else if err := emitPortableReduction(e, streamCount, p.second); err != nil {
		return err
	}
	f.readInput(nativeRDX, frameInput{slot: p.sum})
	e.Emit(0x01, 0xd0) // add eax, edx
	f.writeInput(nativeRAX, p.sum)
	f.writeInput(nativeRCX, p.index)
	if lanes == 4 {
		for i := byte(0); i < 3; i++ {
			e.Emit(0xf3, 0x0f, 0x6f, 0x44|(i+2)<<3, 0x24, i*16)
		}
		e.AddRspImm32(48)
	}
	for _, at := range fail {
		if err := x64.PatchRel32(e.Buf, at, len(e.Buf)); err != nil {
			return fmt.Errorf("patch reduction guard: %w", err)
		}
	}
	return nil
}

func emitPortableReduction(e *x64.Emitter, streamCount int, second ir.IRInstrKind) error {
	// XMM0 and XMM1 are selection scratch. Save the extra vector registers
	// used by this operation so live float values keep their allocated homes.
	e.SubRspImm32(48)
	for i := byte(0); i < 3; i++ {
		e.Emit(0xf3, 0x0f, 0x7f, 0x44|(i+2)<<3, 0x24, i*16)
	}
	e.Emit(0x66, 0x0f, 0xef, 0xe4) // pxor xmm4, xmm4
	loop := len(e.Buf)
	e.Emit(0xf3, 0x41, 0x0f, 0x6f, 0x04, 0x88) // movdqu xmm0, [r8+rcx*4]
	if streamCount == 2 {
		e.Emit(0xf3, 0x41, 0x0f, 0x6f, 0x0c, 0x89) // movdqu xmm1, [r9+rcx*4]
		switch second {
		case ir.IRAddI32:
			e.Emit(0x66, 0x0f, 0xfe, 0xc1) // paddd xmm0, xmm1
		case ir.IRSubI32:
			e.Emit(0x66, 0x0f, 0xfa, 0xc1) // psubd xmm0, xmm1
		case ir.IRMulI32:
			e.Emit(0x66, 0x0f, 0x6f, 0xd0, 0x66, 0x0f, 0x6f, 0xd9)       // copy into xmm2, xmm3
			e.Emit(0x66, 0x0f, 0x73, 0xda, 4, 0x66, 0x0f, 0x73, 0xdb, 4) // shift odd lanes down
			e.Emit(0x66, 0x0f, 0xf4, 0xc1, 0x66, 0x0f, 0xf4, 0xd3)       // pmuludq even, odd
			// Pair sums are in the low dword of each qword.
			e.Emit(0x66, 0x0f, 0xfe, 0xc2)
		}
	}
	e.Emit(0x66, 0x0f, 0xfe, 0xe0) // paddd xmm4, xmm0
	e.AddEcxImm8(4)
	emitRegisterCompare(e, nativeRCX, nativeRAX, false)
	back := e.JnzRel32()
	if err := x64.PatchRel32(e.Buf, back, loop); err != nil {
		return err
	}
	e.Emit(0x66, 0x0f, 0x70, 0xc4, 0x4e, 0x66, 0x0f, 0xfe, 0xe0) // add high pair
	if second != ir.IRMulI32 {
		e.Emit(0x66, 0x0f, 0x70, 0xc4, 0xb1, 0x66, 0x0f, 0xfe, 0xe0) // add adjacent lane
	}
	e.Emit(0x66, 0x0f, 0x7e, 0xe0) // movd eax, xmm4
	return nil
}

// Only the two vector registers reserved for selection are live in this loop.
func emitWideReduction(e *x64.Emitter, lanes byte, second ir.IRInstrKind) error {
	if lanes == 16 {
		e.VpxordZmm1Zmm1Zmm1()
	} else {
		e.VpxorYmm1Ymm1Ymm1()
	}
	loop := len(e.Buf)
	if lanes == 16 {
		e.Vmovdqu32Zmm0FromR9RcxScale4()
		switch second {
		case ir.IRAddI32:
			e.VpadddZmm0Zmm0FromR8RcxScale4()
		case ir.IRSubI32:
			e.VpsubdZmm0Zmm0FromR8RcxScale4()
		case ir.IRMulI32:
			e.VpmulldZmm0Zmm0FromR8RcxScale4()
		}
		e.VpadddZmm1Zmm1Zmm0()
	} else {
		e.VmovdquYmm0FromR9RcxScale4()
		switch second {
		case ir.IRAddI32:
			e.VpadddYmm0Ymm0FromR8RcxScale4()
		case ir.IRSubI32:
			e.VpsubdYmm0Ymm0FromR8RcxScale4()
		case ir.IRMulI32:
			e.VpmulldYmm0Ymm0FromR8RcxScale4()
		}
		e.VpadddYmm1Ymm1Ymm0()
	}
	e.AddEcxImm8(lanes)
	emitRegisterCompare(e, nativeRCX, nativeRAX, false)
	back := e.JnzRel32()
	if err := x64.PatchRel32(e.Buf, back, loop); err != nil {
		return err
	}
	if lanes == 16 {
		e.Vextracti64x4Ymm0Zmm1High()
		e.VpadddYmm1Ymm1Ymm0()
	}
	e.Vextracti128Xmm0Ymm1High()
	e.VpadddXmm1Xmm1Xmm0()
	e.Vzeroupper()
	e.PshufdXmm0Xmm1Imm8(0x4e)
	e.PadddXmm1Xmm0()
	e.PshufdXmm0Xmm1Imm8(0xb1)
	e.PadddXmm1Xmm0()
	e.MovdEaxXmm1()
	return nil
}
