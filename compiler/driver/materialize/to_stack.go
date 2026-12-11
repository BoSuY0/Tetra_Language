package materialize

import (
	"fmt"
	"slices"
	"strings"

	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/ir/tsir"
)

func signatures(p tsir.Program) map[string][]tsir.Type {
	out := make(map[string][]tsir.Type, len(p.Functions))
	for _, f := range p.Functions {
		out[f.Name] = f.ReturnTypes()
	}
	return out
}

func stackKind(kind tsir.Type) ir.IRScalarKindV1 {
	if kind == tsir.I64 {
		return ir.IRScalarI64V1
	}
	return ir.IRScalarI32V1
}

func resultTypes(in tsir.Instr, results map[string][]tsir.Type, homes []valueHome) []tsir.Type {
	switch in.Op {
	case tsir.ConstWide:
		return []tsir.Type{tsir.I64}
	case tsir.Scalar:
		sig, _ := in.Numeric.Op.Check(in.Numeric.Kind, in.Numeric.Aux)
		return []tsir.Type{tsir.Carrier(sig.Result)}
	case tsir.Call:
		return results[in.Name]
	case tsir.Write:
		return nil
	case tsir.NewBuffer:
		return []tsir.Type{in.Buffer}
	case tsir.LiteralBuffer:
		return []tsir.Type{tsir.ReadBytes}
	case tsir.WindowBuffer:
		return []tsir.Type{homes[in.Args[0]-1].kind.ReadOnly()}
	case tsir.WriteBuffer, tsir.DropBuffer:
		return nil
	default:
		return []tsir.Type{tsir.I32}
	}
}

type valueHome struct {
	base, bound int // bound is -1 for a scalar or a void reference slot.
	kind        tsir.Type
}

func physicalSlots(types []tsir.Type) int {
	n := len(types)
	for _, kind := range types {
		if kind.IsBuffer() {
			n++
		}
	}
	return n
}

// Values in different blocks share stack slots of the same width. An edge
// loads all arguments before it writes any destination slot.
func stackHomes(
	f tsir.Function, results map[string][]tsir.Type,
) ([][]valueHome, []ir.IRScalarKindV1) {
	var lanes [tsir.I64 + 1][]int
	var kinds []ir.IRScalarKindV1
	for _, kind := range f.Params {
		lane := kind
		if kind.IsBuffer() {
			lane = tsir.I32
		}
		lanes[lane] = append(lanes[lane], len(kinds))
		kinds = append(kinds, stackKind(kind))
		if kind.IsBuffer() {
			lanes[tsir.I32] = append(lanes[tsir.I32], len(kinds))
			kinds = append(kinds, ir.IRScalarI32V1)
		}
	}
	homes := make([][]valueHome, len(f.Blocks))
	for i, block := range f.Blocks {
		var used [tsir.I64 + 1]int
		lane := func(kind tsir.Type) int {
			index := used[kind]
			if index == len(lanes[kind]) {
				lanes[kind] = append(lanes[kind], len(kinds))
				kinds = append(kinds, stackKind(kind))
			}
			used[kind]++
			return lanes[kind][index]
		}
		allocate := func(kind tsir.Type) {
			home := valueHome{kind: kind, bound: -1}
			if kind.IsBuffer() {
				home.base, home.bound = lane(tsir.I32), lane(tsir.I32)
			} else {
				home.base = lane(kind)
			}
			homes[i] = append(homes[i], home)
		}
		for _, kind := range block.Params {
			allocate(kind)
		}
		for _, in := range block.Code {
			layout := resultTypes(in, results, homes[i])
			if len(layout) == 0 {
				homes[i] = append(homes[i], valueHome{base: -1, bound: -1})
			}
			for _, kind := range layout {
				allocate(kind)
			}
		}
	}
	return homes, kinds
}

const maxFrameSlots = 3072

func toStack(f tsir.Function, results map[string][]tsir.Type, target string) (ir.IRFunc, error) {
	returns := f.ReturnTypes()
	fn := ir.IRFunc{
		Name: f.Name, ParamSlots: physicalSlots(f.Params), ReturnSlots: physicalSlots(returns),
	}
	homes, kinds := stackHomes(f, results)
	fn.LocalScalarKinds = kinds
	fn.LocalSlots = len(fn.LocalScalarKinds)
	if fn.LocalSlots > maxFrameSlots {
		return fn, fmt.Errorf("TSIR: %q exceeds the portable frame limit", f.Name)
	}
	fn.ParamScalarKinds = slices.Clone(fn.LocalScalarKinds[:fn.ParamSlots])
	for _, kind := range returns {
		fn.ReturnScalarKinds = append(fn.ReturnScalarKinds, stackKind(kind))
		if kind.IsBuffer() {
			fn.ReturnScalarKinds = append(fn.ReturnScalarKinds, ir.IRScalarI32V1)
		}
	}

	emit := func(in ir.IRInstr) { fn.Instrs = append(fn.Instrs, in) }
	label := func(kind ir.IRInstrKind, label int) { emit(ir.IRInstr{Kind: kind, Label: label}) }
	mem := bufferEmitter{
		emit: emit, trap: 2 * len(f.Blocks), wasm: strings.HasPrefix(target, "wasm32-"),
	}
	nextLabel := mem.trap
	newLabel := func() int { nextLabel++; return nextLabel }
	store := func(home valueHome) {
		if home.bound >= 0 {
			emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: home.bound})
		}
		emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: home.base})
	}
	for i, block := range f.Blocks {
		if i != 0 {
			label(ir.IRLabel, i)
		}
		load := func(r tsir.Ref) {
			home := homes[i][r-1]
			mem.load(home.base)
			if home.bound >= 0 {
				mem.load(home.bound)
			}
		}
		value := len(block.Params)
		for _, in := range block.Code {
			n := len(resultTypes(in, results, homes[i]))
			if in.Op == tsir.SurfaceExchange || in.Op == tsir.SurfaceWait {
				if err := emitSurfaceExchange(in, homes[i], target, newLabel, emit); err != nil {
					return fn, err
				}
			} else if !mem.lower(in, homes[i]) {
				for _, arg := range in.Args {
					load(arg)
				}
				switch in.Op {
				case tsir.Const:
					emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: in.Int})
				case tsir.ConstUnsigned:
					emit(ir.IRInstr{Kind: ir.IRConstU32, Imm64: in.Bits})
				case tsir.ConstWide:
					emit(ir.IRInstr{Kind: ir.IRConstI64, Imm64: in.Bits})
				case tsir.Scalar:
					s := in.Numeric
					emit(ir.ScalarInstruction(s.Op, s.Kind, s.Aux, frontend.Position{}))
				case tsir.LiteralBuffer:
					emit(ir.IRInstr{Kind: ir.IRStrLit, Str: []byte(in.Text)})
				case tsir.Write:
					emit(ir.IRInstr{Kind: ir.IRStrLit, Str: []byte(in.Text)})
					emit(ir.IRInstr{Kind: ir.IRWrite})
				case tsir.Call:
					slots := len(in.Args)
					for _, r := range in.Args {
						if homes[i][r-1].bound >= 0 {
							slots++
						}
					}
					emit(ir.IRInstr{
						Kind: ir.IRCall, Name: in.Name,
						ArgSlots: slots, RetSlots: physicalSlots(results[in.Name]),
					})
				default:
					emit(ir.IRInstr{Kind: scalarOps[in.Op]})
				}
			}
			for j := n - 1; j >= 0; j-- {
				store(homes[i][value+j])
			}
			value += max(n, 1)
		}
		edge := func(e tsir.Edge) {
			for _, r := range e.Args {
				load(r)
			}
			for j := len(e.Args) - 1; j >= 0; j-- {
				store(homes[e.Block][j])
			}
			label(ir.IRJmp, int(e.Block))
		}
		if block.End.Value != 0 {
			load(block.End.Value)
		}
		switch block.End.Kind {
		case tsir.Return:
			emit(ir.IRInstr{Kind: ir.IRReturn})
		case tsir.ReturnMany:
			for _, r := range block.End.Values {
				load(r)
			}
			emit(ir.IRInstr{Kind: ir.IRReturn})
		case tsir.Jump:
			edge(block.End.Next)
		case tsir.Branch:
			zero := len(f.Blocks) + i
			label(ir.IRJmpIfZero, zero)
			edge(block.End.Next)
			label(ir.IRLabel, zero)
			edge(block.End.Zero)
		}
	}
	if mem.checked {
		label(ir.IRLabel, mem.trap)
		emit(ir.IRInstr{Kind: ir.IRTrap})
	}
	return fn, nil
}

func lowerProgram(p tsir.Program, target string) (*ir.IRProgram, error) {
	results := signatures(p)
	out := &ir.IRProgram{MainName: p.Main}
	for _, f := range p.Functions {
		fn, err := toStack(f, results, target)
		if err != nil {
			return nil, err
		}
		if fn.Name == p.Main {
			out.MainIndex = len(out.Funcs)
		}
		out.Funcs = append(out.Funcs, fn)
	}
	return out, nil
}
