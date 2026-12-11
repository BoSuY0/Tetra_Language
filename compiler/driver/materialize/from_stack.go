package materialize

import (
	"fmt"
	"slices"

	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/ir/scalar"
	"tetra_language/compiler/ir/tsir"
)

type stackBlock struct {
	first, end int
	next, zero int
}

func splitStack(code []ir.IRInstr) ([]stackBlock, error) {
	var blocks []stackBlock
	labels := map[int]int{}
	start := 0
	for i, in := range code {
		if in.Kind == ir.IRLabel {
			if i > start {
				blocks = append(blocks, stackBlock{first: start, end: i})
			}
			if _, ok := labels[in.Label]; ok {
				return nil, fmt.Errorf("duplicate stack label")
			}
			labels[in.Label] = len(blocks)
			start = i
		}
		switch in.Kind {
		case ir.IRReturn, ir.IRJmp, ir.IRJmpIfZero:
			blocks = append(blocks, stackBlock{first: start, end: i + 1})
			start = i + 1
		}
	}
	if start < len(code) {
		blocks = append(blocks, stackBlock{first: start, end: len(code)})
	}
	if len(blocks) == 0 || len(blocks) >= tsir.MaxBlocks {
		return nil, fmt.Errorf("invalid stack block count")
	}
	for i := range blocks {
		b := &blocks[i]
		b.next, b.zero = -1, -1
		in := code[b.end-1]
		switch in.Kind {
		case ir.IRReturn:
		case ir.IRJmp, ir.IRJmpIfZero:
			target, ok := labels[in.Label]
			if !ok {
				return nil, fmt.Errorf("unknown stack label")
			}
			b.next = target
			if in.Kind == ir.IRJmpIfZero {
				b.next, b.zero = i+1, target
			}
		default:
			b.next = i + 1
		}
	}
	return blocks, nil
}

func fromStack(
	src ir.IRFunc, out tsir.Function, sigs map[string]tsir.Function,
) (tsir.Function, error) {
	if src.LocalSlots < src.ParamSlots || src.LocalSlots > tsir.MaxParams ||
		src.ParamSlots != len(out.Params) || src.ReturnSlots != resultSlots(out.Result) ||
		len(src.OwnedParams) != 0 || src.RequiresMemDomain || src.RequiresPrivacyContext {
		return out, fmt.Errorf("signature or local layout is not portable")
	}
	blocks, err := splitStack(src.Instrs)
	if err != nil {
		return out, err
	}
	if len(blocks) == 1 && blocks[0].next == -1 {
		b := newStackBuilder(out.Params, src.LocalSlots)
		b.initializeLocals(src.ParamSlots)
		err := b.lowerBlock(src.Instrs, blocks[0], out, sigs, nil)
		out.Blocks = []tsir.Block{b.block}
		return out, err
	}

	// Discard unreachable fallthrough blocks that the source lowerer may
	// leave after a return. Number live blocks in source order.
	ids, err := liveBlocks(blocks)
	if err != nil {
		return out, err
	}
	entry := newStackBuilder(out.Params, src.LocalSlots)
	entry.initializeLocals(src.ParamSlots)
	entry.block.End = tsir.Terminator{Kind: tsir.Jump, Next: entry.edge(1)}
	out.Blocks = append(out.Blocks, entry.block)
	types := make([]tsir.Type, src.LocalSlots)
	for i := range types {
		types[i] = tsir.I32
	}
	for i, row := range blocks {
		if ids[i] == 0 {
			continue
		}
		b := newStackBuilder(types, src.LocalSlots)
		if err := b.lowerBlock(src.Instrs, row, out, sigs, ids); err != nil {
			return out, err
		}
		out.Blocks = append(out.Blocks, b.block)
	}
	return out, nil
}

func liveBlocks(blocks []stackBlock) ([]uint32, error) {
	seen := make([]bool, len(blocks))
	seen[0] = true
	queue := []int{0}
	for i := 0; i < len(queue); i++ {
		for _, target := range []int{blocks[queue[i]].next, blocks[queue[i]].zero} {
			if target >= len(blocks) {
				return nil, fmt.Errorf("function falls through")
			}
			if target >= 0 && !seen[target] {
				seen[target] = true
				queue = append(queue, target)
			}
		}
	}
	ids := make([]uint32, len(blocks))
	var id uint32
	for i, live := range seen {
		if live {
			id++
			ids[i] = id
		}
	}
	return ids, nil
}

type stackBuilder struct {
	block  tsir.Block
	locals []tsir.Ref
	stack  []tsir.Ref
}

func newStackBuilder(params []tsir.Type, locals int) *stackBuilder {
	b := &stackBuilder{
		block: tsir.Block{Params: params}, locals: make([]tsir.Ref, locals),
	}
	for i := range params {
		b.locals[i] = tsir.Ref(i + 1)
	}
	return b
}

func (b *stackBuilder) initializeLocals(params int) {
	if params < len(b.locals) {
		zero := b.emit(tsir.Instr{Op: tsir.Const})
		for i := params; i < len(b.locals); i++ {
			b.locals[i] = zero
		}
	}
}

func (b *stackBuilder) emit(in tsir.Instr) tsir.Ref {
	b.block.Code = append(b.block.Code, in)
	return tsir.Ref(len(b.block.Params) + len(b.block.Code))
}

func (b *stackBuilder) edge(id uint32) tsir.Edge {
	return tsir.Edge{Block: id, Args: slices.Clone(b.locals)}
}

func (b *stackBuilder) pop(n int) ([]tsir.Ref, error) {
	if n < 0 || len(b.stack) < n {
		return nil, fmt.Errorf("invalid operand stack")
	}
	i := len(b.stack) - n
	values := slices.Clone(b.stack[i:])
	b.stack = b.stack[:i]
	return values, nil
}

func (b *stackBuilder) lowerBlock(
	code []ir.IRInstr, row stackBlock, fn tsir.Function,
	sigs map[string]tsir.Function, ids []uint32,
) error {
	for at := row.first; at < row.end; at++ {
		in := code[at]
		switch in.Kind {
		case ir.IRLabel, ir.IRJmp:
		case ir.IRJmpIfZero:
			a, err := b.pop(1)
			if err != nil {
				return err
			}
			b.block.End = tsir.Terminator{
				Kind: tsir.Branch, Value: a[0], Next: b.edge(ids[row.next]),
				Zero: b.edge(ids[row.zero]),
			}
		case ir.IRReturn:
			a, err := b.pop(resultSlots(fn.Result))
			if err != nil {
				return err
			}
			b.block.End.Kind = tsir.Return
			if len(a) != 0 {
				b.block.End.Value = a[0]
			}
		case ir.IRStrLit:
			if at+1 >= row.end || code[at+1].Kind != ir.IRWrite {
				return fmt.Errorf("only direct stdout literals are portable")
			}
			b.emit(tsir.Instr{Op: tsir.Write, Text: string(in.Str)})
			at++
		default:
			if err := b.instruction(in, sigs); err != nil {
				return err
			}
		}
	}
	if len(b.stack) != 0 {
		return fmt.Errorf("portable blocks require an empty operand stack at edges")
	}
	if b.block.End.Kind == 0 {
		b.block.End = tsir.Terminator{Kind: tsir.Jump, Next: b.edge(ids[row.next])}
	}
	return nil
}

func (b *stackBuilder) instruction(in ir.IRInstr, sigs map[string]tsir.Function) error {
	push := func(v tsir.Ref) { b.stack = append(b.stack, v) }
	switch in.Kind {
	case ir.IRConstI32:
		push(b.emit(tsir.Instr{Op: tsir.Const, Int: in.Imm}))
	case ir.IRLoadLocal, ir.IRStoreLocal:
		if in.Local < 0 || in.Local >= len(b.locals) {
			return fmt.Errorf("invalid local")
		}
		if in.Kind == ir.IRLoadLocal {
			push(b.locals[in.Local])
		} else {
			a, err := b.pop(1)
			if err != nil {
				return err
			}
			b.locals[in.Local] = a[0]
		}
	case ir.IRCall:
		callee, ok := sigs[in.Name]
		n := len(callee.Params)
		if !ok || in.ArgSlots != n || in.RetSlots != resultSlots(callee.Result) ||
			in.CABI != nil || in.RequiresMemDomain || in.HasAsyncSuspendPoint {
			return fmt.Errorf("unsupported call to %q", in.Name)
		}
		a, err := b.pop(n)
		if err != nil {
			return err
		}
		r := b.emit(tsir.Instr{Op: tsir.Call, Name: in.Name, Args: a})
		if callee.Result != tsir.Void {
			push(r)
		}
	default:
		op, n := portableScalar(in)
		if n == 0 {
			return fmt.Errorf("unsupported lowered instruction %d", in.Kind)
		}
		a, err := b.pop(n)
		if err != nil {
			return err
		}
		push(b.emit(tsir.Instr{Op: op, Args: a}))
	}
	return nil
}

func resultSlots(t tsir.Type) int {
	if t == tsir.Void {
		return 0
	}
	return 1
}

var scalarOps = [...]ir.IRInstrKind{
	tsir.Add: ir.IRAddI32, tsir.Sub: ir.IRSubI32, tsir.Mul: ir.IRMulI32,
	tsir.Div: ir.IRDivI32, tsir.Mod: ir.IRModI32, tsir.Neg: ir.IRNegI32,
	tsir.Eq: ir.IRCmpEqI32, tsir.Ne: ir.IRCmpNeI32, tsir.Lt: ir.IRCmpLtI32,
	tsir.Le: ir.IRCmpLeI32, tsir.Gt: ir.IRCmpGtI32, tsir.Ge: ir.IRCmpGeI32,
}

func portableScalar(in ir.IRInstr) (tsir.Op, int) {
	var info ir.ScalarInstructionInfo
	if in.Kind == ir.IRScalar {
		info, _ = ir.DecodeScalar(&in)
	}
	for op := tsir.Add; op <= tsir.Ge; op++ {
		legacy := scalarOps[op]
		match := in.Kind == legacy
		if in.Kind == ir.IRScalar && info.Kind == scalar.I32 {
			expected, ok := ir.LegacyIntegerOperation(legacy)
			match = ok && expected.Op == info.Op
		}
		if match {
			if op == tsir.Neg {
				return op, 1
			}
			return op, 2
		}
	}
	return 0, 0
}
