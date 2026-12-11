package materialize

import (
	"fmt"
	"slices"

	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/ir/scalar"
	"tetra_language/compiler/ir/tsir"
	"tetra_language/compiler/runtime/runtimeabi"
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
	src ir.IRFunc, source sourceFunction, sigs map[string]sourceFunction,
) (tsir.Function, error) {
	out := source.Function
	if src.LocalSlots < src.ParamSlots || src.LocalSlots > maxFrameSlots ||
		src.ParamSlots != len(out.Params) || src.ReturnSlots != len(source.returns) ||
		len(src.OwnedParams) != 0 || src.RequiresMemDomain || src.RequiresPrivacyContext ||
		src.RequiresCallABIDigest || src.Policy.HasBudget || src.Policy.HasConsent {
		return out, fmt.Errorf("signature or local layout is not portable")
	}
	blocks, err := splitStack(src.Instrs)
	if err != nil {
		return out, err
	}
	locals := make([]tsir.Type, src.LocalSlots)
	for slot := range locals {
		locals[slot] = tsir.I32
		if slot < len(src.LocalScalarKinds) && src.LocalScalarKinds[slot] == ir.IRScalarI64V1 {
			locals[slot] = tsir.I64
		}
	}
	copy(locals, out.Params)
	if len(blocks) == 1 && blocks[0].next == -1 {
		b := newStackBuilder(out.Params, locals, nil, nil)
		b.initializeLocals(src.ParamSlots)
		err := b.lowerBlock(src.Instrs, blocks[0], source, sigs)
		out.Blocks = []tsir.Block{b.block}
		return out, err
	}
	return lowerStackCFG(src.Instrs, source, sigs, locals, blocks)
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
	values []tsir.Type
	layout []tsir.Type
}

func newStackBuilder(params, locals, stack []tsir.Type, live []int) *stackBuilder {
	all := slices.Concat(params, stack)
	b := &stackBuilder{
		block: tsir.Block{Params: all}, locals: make([]tsir.Ref, len(locals)),
		values: slices.Clone(all), layout: locals,
	}
	for i := range stack {
		b.stack = append(b.stack, tsir.Ref(len(params)+i+1))
	}
	for i := range params {
		slot := i
		if live != nil {
			slot = live[i]
		}
		b.locals[slot] = tsir.Ref(i + 1)
	}
	return b
}

func (b *stackBuilder) initializeLocals(params int) {
	var zero [tsir.I64 + 1]tsir.Ref
	for i, kind := range b.layout[params:] {
		if zero[kind] == 0 {
			op := tsir.Const
			if kind == tsir.I64 {
				op = tsir.ConstWide
			}
			zero[kind] = b.emit(tsir.Instr{Op: op}, kind)
		}
		b.locals[params+i] = zero[kind]
	}
}

func (b *stackBuilder) emit(in tsir.Instr, kind tsir.Type) tsir.Ref {
	b.block.Code = append(b.block.Code, in)
	b.values = append(b.values, kind)
	return tsir.Ref(len(b.values))
}

func (b *stackBuilder) call(in tsir.Instr, callee sourceFunction) {
	returns := callee.ReturnTypes()
	first := tsir.Ref(len(b.values) + 1)
	if len(returns) == 0 {
		b.emit(in, tsir.Void)
	} else {
		b.block.Code = append(b.block.Code, in)
		b.values = append(b.values, returns...)
	}
	for _, slot := range callee.returns {
		if slot >= 0 {
			b.stack = append(b.stack, in.Args[slot])
		} else {
			b.stack = append(b.stack, first)
			first++
		}
	}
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
	code []ir.IRInstr, row stackBlock, fn sourceFunction, sigs map[string]sourceFunction,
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
			b.block.End = tsir.Terminator{Kind: tsir.Branch, Value: a[0]}
		case ir.IRReturn:
			values, err := b.pop(len(fn.returns))
			if err != nil || len(b.stack) != 0 {
				return fmt.Errorf("invalid operand stack at return")
			}
			a := values[:0]
			for i, slot := range fn.returns {
				if slot < 0 {
					a = append(a, values[i])
				} else if values[i] != b.locals[slot] {
					return fmt.Errorf("cannot rebind an inout buffer")
				}
			}
			b.block.End.Kind = tsir.Return
			if len(a) == 1 {
				b.block.End.Value = a[0]
			} else if len(a) > 1 {
				b.block.End.Kind, b.block.End.Values = tsir.ReturnMany, a
			}
		case ir.IRStrLit:
			text := string(in.Str)
			if at+1 < row.end && code[at+1].Kind == ir.IRWrite {
				b.emit(tsir.Instr{Op: tsir.Write, Text: text}, tsir.Void)
				at++
			} else {
				b.literalBuffer(text)
			}
		case ir.IRDropOwned:
			if at+1 >= row.end || code[at+1].Kind != ir.IRReleaseAllocation ||
				in.ReleaseKind != code[at+1].ReleaseKind || in.LayoutID != code[at+1].LayoutID {
				return fmt.Errorf("unsupported buffer release plan")
			}
			a, err := b.pop(1)
			if err != nil || !b.values[a[0]-1].IsOwner() {
				return fmt.Errorf("buffer release requires an owned buffer")
			}
			b.emit(tsir.Instr{Op: tsir.DropBuffer, Args: a}, tsir.Void)
			at++
		default:
			if err := b.instruction(in, fn, sigs); err != nil {
				return err
			}
		}
	}
	if b.block.End.Kind == 0 {
		b.block.End.Kind = tsir.Jump
	}
	return nil
}

func (b *stackBuilder) instruction(
	in ir.IRInstr, fn sourceFunction, sigs map[string]sourceFunction,
) error {
	push := func(v tsir.Ref) { b.stack = append(b.stack, v) }
	switch in.Kind {
	case ir.IRConstI32:
		push(b.emit(tsir.Instr{Op: tsir.Const, Int: in.Imm}, tsir.I32))
	case ir.IRConstU32:
		push(b.emit(tsir.Instr{Op: tsir.ConstUnsigned, Bits: in.Imm64}, tsir.I32))
	case ir.IRConstI64:
		push(b.emit(tsir.Instr{Op: tsir.ConstWide, Bits: in.Imm64}, tsir.I64))
	case ir.IRMakeSliceU8, ir.IRMakeSliceU16, ir.IRMakeSliceI32:
		return b.makeBuffer(in.Kind)
	case ir.IRSliceWindow, ir.IRSlicePrefix, ir.IRSliceSuffix:
		return b.windowBuffer(in)
	case ir.IRIndexLoadU8, ir.IRIndexLoadU16, ir.IRIndexLoadI32,
		ir.IRIndexLoadU8Unchecked, ir.IRIndexLoadU16Unchecked, ir.IRIndexLoadI32Unchecked,
		ir.IRIndexStoreU8, ir.IRIndexStoreU16, ir.IRIndexStoreI32:
		return b.accessBuffer(in.Kind)
	case ir.IRLoadLocal, ir.IRStoreLocal:
		if in.Local < 0 || in.Local >= len(b.locals) {
			return fmt.Errorf("invalid local")
		}
		if in.Kind == ir.IRLoadLocal {
			if b.locals[in.Local] == 0 {
				return fmt.Errorf("unavailable local %d", in.Local)
			}
			push(b.locals[in.Local])
		} else {
			a, err := b.pop(1)
			if err != nil {
				return err
			}
			if slices.Contains(fn.returns, in.Local) && a[0] != b.locals[in.Local] {
				return fmt.Errorf("cannot rebind an inout buffer")
			}
			if kind := b.values[a[0]-1]; kind != b.layout[in.Local] &&
				!(kind.IsBuffer() && b.layout[in.Local] == tsir.I32) {
				return fmt.Errorf("scalar width does not match local %d", in.Local)
			}
			b.locals[in.Local] = a[0]
		}
	case ir.IRCall:
		if in.Name == runtimeabi.SurfaceExchangeBuiltin || in.Name == runtimeabi.SurfaceWaitBuiltin {
			return b.surfaceExchange(in)
		}
		callee, ok := sigs[in.Name]
		n := len(callee.Params)
		if !ok || in.ArgSlots != n || in.RetSlots != len(callee.returns) ||
			in.CABI != nil || in.CAddress || in.RequiresMemDomain || in.RequiresPrivacyContext ||
			in.HasAsyncSuspendPoint {
			return fmt.Errorf("unsupported call to %q", in.Name)
		}
		a, err := b.pop(n)
		if err != nil {
			return err
		}
		b.call(tsir.Instr{Op: tsir.Call, Name: in.Name, Args: a}, callee)
	default:
		numeric, operands, result, err := portableOperation(in)
		if err != nil {
			return err
		}
		numeric.Args, err = b.pop(operands)
		if err != nil {
			return err
		}
		push(b.emit(numeric, result))
	}
	return nil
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
		var err error
		info, err = ir.DecodeScalar(&in)
		if err != nil {
			return 0, 0
		}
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

func portableOperation(in ir.IRInstr) (tsir.Instr, int, tsir.Type, error) {
	if op, operands := portableScalar(in); operands != 0 {
		return tsir.Instr{Op: op}, operands, tsir.I32, nil
	}
	info, ok := ir.LegacyIntegerOperation(in.Kind)
	switch in.Kind {
	case ir.IRScalar:
		var err error
		info, err = ir.DecodeScalar(&in)
		ok = err == nil
	case ir.IRI64FromI32:
		info, ok = ir.ScalarInstructionInfo{Op: scalar.Cast, Kind: scalar.I32, Other: scalar.I64}, true
	case ir.IRI64FromU32:
		info, ok = ir.ScalarInstructionInfo{Op: scalar.Cast, Kind: scalar.U32, Other: scalar.I64}, true
	}
	sig, checked := info.Op.Check(info.Kind, info.Other)
	if !ok || !checked {
		return tsir.Instr{}, 0, tsir.Void, fmt.Errorf("unsupported lowered instruction %d", in.Kind)
	}
	return tsir.Instr{Op: tsir.Scalar, Numeric: tsir.Numeric{
		Op: info.Op, Kind: info.Kind, Aux: info.Other,
	}}, sig.Arity, tsir.Carrier(sig.Result), nil
}
