package materialize

import (
	"fmt"
	"slices"

	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/ir/tsir"
)

func (b *stackBuilder) literalBuffer(text string) {
	span := b.emit(tsir.Instr{Op: tsir.LiteralBuffer, Text: text}, tsir.ReadBytes)
	count := b.emit(tsir.Instr{Op: tsir.Const, Int: int32(len(text))}, tsir.I32)
	b.stack = append(b.stack, span, count)
}

func (b *stackBuilder) makeBuffer(kind ir.IRInstrKind) error {
	owner := tsir.OwnedBytes
	switch kind {
	case ir.IRMakeSliceU16:
		owner = tsir.OwnedShorts
	case ir.IRMakeSliceI32:
		owner = tsir.OwnedWords
	}
	count, err := b.pop(1)
	if err != nil {
		return err
	}
	ref := b.emit(tsir.Instr{Op: tsir.NewBuffer, Buffer: owner, Args: count}, owner)
	// A source slice has a base and count. The base becomes an opaque
	// bounded operand, rather than a raw address that scalar ops can use.
	b.stack = append(b.stack, ref, count[0])
	return nil
}

func (b *stackBuilder) accessBuffer(kind ir.IRInstrKind) error {
	op, stride := tsir.ReadBuffer, 1
	switch kind {
	case ir.IRIndexLoadU16, ir.IRIndexLoadU16Unchecked:
		stride = 2
	case ir.IRIndexLoadI32, ir.IRIndexLoadI32Unchecked:
		stride = 4
	case ir.IRIndexStoreU8:
		op = tsir.WriteBuffer
	case ir.IRIndexStoreU16:
		op, stride = tsir.WriteBuffer, 2
	case ir.IRIndexStoreI32:
		op, stride = tsir.WriteBuffer, 4
	}
	n, result := 3, tsir.I32
	if op == tsir.WriteBuffer {
		n, result = 4, tsir.Void
	}
	args, err := b.pop(n)
	if err != nil {
		return err
	}
	if b.values[args[0]-1].ElementBytes() != stride {
		return fmt.Errorf("access requires a bounded buffer with %d-byte elements", stride)
	}
	ref := b.emit(tsir.Instr{Op: op, Args: args}, result)
	if result != tsir.Void {
		b.stack = append(b.stack, ref)
	}
	return nil
}

func (b *stackBuilder) windowBuffer(in ir.IRInstr) error {
	operands := 3
	if in.Kind == ir.IRSliceWindow {
		operands = 4
	}
	args, err := b.pop(operands)
	if err != nil {
		return err
	}
	kind := b.values[args[0]-1]
	if in.Imm < 0 || in.Imm > 2 || kind.ElementBytes() != 1<<uint(in.Imm) {
		return fmt.Errorf("view requires a bounded buffer with matching elements")
	}
	if in.Kind == ir.IRSlicePrefix {
		zero := b.emit(tsir.Instr{Op: tsir.Const}, tsir.I32)
		args = []tsir.Ref{args[0], args[1], zero, args[2]}
	} else if in.Kind == ir.IRSliceSuffix {
		count := b.emit(tsir.Instr{Op: tsir.Sub, Args: []tsir.Ref{args[1], args[2]}}, tsir.I32)
		args = append(args, count)
	}
	ref := b.emit(tsir.Instr{Op: tsir.WindowBuffer, Args: args}, kind.ReadOnly())
	b.stack = append(b.stack, ref, args[3])
	return nil
}

type localBits [maxFrameSlots / 64]uint64

func (s *localBits) mark(slot int) { s[slot/64] |= 1 << (slot % 64) }
func (s *localBits) has(slot int) bool {
	return s[slot/64]&(1<<(slot%64)) != 0
}

// Dead physical slots may still contain a consumed owner. Keep only live
// slots on a control-flow edge so that dead storage cannot manufacture an
// extra reference to that owner.
func liveLocals(
	code []ir.IRInstr, blocks []stackBlock, slots int, frozen []int,
) ([][]int, error) {
	uses, kills := make([]localBits, len(blocks)), make([]localBits, len(blocks))
	var retained localBits
	for _, slot := range frozen {
		if slot >= 0 {
			retained.mark(slot)
		}
	}
	for i, row := range blocks {
		uses[i] = retained
		for _, in := range code[row.first:row.end] {
			if in.Kind != ir.IRLoadLocal && in.Kind != ir.IRStoreLocal {
				continue
			}
			if in.Local < 0 || in.Local >= slots {
				return nil, fmt.Errorf("invalid local %d", in.Local)
			}
			if in.Kind == ir.IRStoreLocal {
				kills[i].mark(in.Local)
			} else if !kills[i].has(in.Local) {
				uses[i].mark(in.Local)
			}
		}
	}
	sets := slices.Clone(uses)
	words := (slots + 63) / 64
	for changed := true; changed; {
		changed = false
		for i := len(blocks) - 1; i >= 0; i-- {
			next := uses[i]
			for _, dst := range [...]int{blocks[i].next, blocks[i].zero} {
				if dst >= 0 && dst < len(blocks) {
					for w := range words {
						next[w] |= sets[dst][w] &^ kills[i][w]
					}
				}
			}
			if next != sets[i] {
				sets[i] = next
				changed = true
			}
		}
	}
	live := make([][]int, len(blocks))
	for i, set := range sets {
		for slot := range slots {
			if set.has(slot) {
				live[i] = append(live[i], slot)
			}
		}
	}
	return live, nil
}

// Keep the original wire layout for small scalar frames. Buffer owners and
// wide frames require sparse edges; both layouts use the same CFG traversal.
func blockLocals(
	code []ir.IRInstr, blocks []stackBlock, slots int, source sourceFunction,
) ([][]int, error) {
	sparse := slots > tsir.MaxParams || source.Uses&tsir.Alloc != 0 ||
		slices.ContainsFunc(source.Params, tsir.Type.IsBuffer)
	for i, in := range code {
		if in.Kind == ir.IRStrLit && (i+1 == len(code) || code[i+1].Kind != ir.IRWrite) {
			sparse = true
			break
		}
	}
	if sparse {
		return liveLocals(code, blocks, slots, source.returns)
	}
	all := make([]int, slots)
	for i := range all {
		all[i] = i
	}
	live := make([][]int, len(blocks))
	for i := range live {
		live[i] = all
	}
	return live, nil
}

func lowerStackCFG(
	code []ir.IRInstr, source sourceFunction, sigs map[string]sourceFunction,
	locals []tsir.Type, blocks []stackBlock,
) (tsir.Function, error) {
	out := source.Function
	ids, err := liveBlocks(blocks)
	if err != nil {
		return out, err
	}
	live, err := blockLocals(code, blocks, len(locals), source)
	if err != nil {
		return out, err
	}
	out.Blocks = make([]tsir.Block, slices.Max(ids)+1)
	types := make([][]tsir.Type, len(blocks))
	seen := make([]bool, len(blocks))
	var work []int
	edge := func(from *stackBuilder, dst int) (tsir.Edge, error) {
		result := tsir.Edge{Block: ids[dst]}
		for _, slot := range live[dst] {
			result.Args = append(result.Args, from.locals[slot])
		}
		result.Args = append(result.Args, from.stack...)
		if len(result.Args) > tsir.MaxParams {
			return result, fmt.Errorf("block %d needs %d live values (limit %d)",
				dst, len(result.Args), tsir.MaxParams)
		}
		args := make([]tsir.Type, len(result.Args))
		for i, r := range result.Args {
			if r == 0 {
				return result, fmt.Errorf("unavailable live value at block %d", dst)
			}
			args[i] = from.values[r-1]
		}
		if seen[dst] {
			if !slices.Equal(types[dst], args) {
				return result, fmt.Errorf("inconsistent buffer or scalar types at block %d", dst)
			}
		} else {
			seen[dst], types[dst] = true, args
			work = append(work, dst)
		}
		return result, nil
	}
	entry := newStackBuilder(out.Params, locals, nil, nil)
	entry.initializeLocals(len(out.Params))
	entry.block.End = tsir.Terminator{Kind: tsir.Jump}
	entry.block.End.Next, err = edge(entry, 0)
	if err != nil {
		return out, err
	}
	out.Blocks[0] = entry.block
	for at := 0; at < len(work); at++ {
		i := work[at]
		n := len(live[i])
		b := newStackBuilder(types[i][:n], locals, types[i][n:], live[i])
		row := blocks[i]
		if err := b.lowerBlock(code, row, source, sigs); err != nil {
			return out, err
		}
		if row.next >= 0 {
			b.block.End.Next, err = edge(b, row.next)
			if err != nil {
				return out, err
			}
		}
		if row.zero >= 0 {
			b.block.End.Zero, err = edge(b, row.zero)
			if err != nil {
				return out, err
			}
		}
		out.Blocks[ids[i]] = b.block
	}
	return out, nil
}
