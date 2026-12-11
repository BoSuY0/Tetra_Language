package materialize

import (
	"fmt"

	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/ir/tsir"
)

func signatures(p tsir.Program) map[string]tsir.Type {
	out := make(map[string]tsir.Type, len(p.Functions))
	for _, f := range p.Functions {
		out[f.Name] = f.Result
	}
	return out
}

// Allocate disjoint homes for each block. Edge arguments are loaded first,
// so even a self-edge that permutes its parameters performs a parallel copy.
func toStack(f tsir.Function, results map[string]tsir.Type) (ir.IRFunc, error) {
	fn := ir.IRFunc{Name: f.Name, ParamSlots: len(f.Params), ReturnSlots: resultSlots(f.Result)}
	homes := make([]int, len(f.Blocks))
	for i, block := range f.Blocks {
		homes[i] = fn.LocalSlots
		fn.LocalSlots += len(block.Params) + len(block.Code)
	}
	if fn.LocalSlots > 3072 {
		return fn, fmt.Errorf("TSIR: %q exceeds the portable frame limit", f.Name)
	}

	emit := func(in ir.IRInstr) { fn.Instrs = append(fn.Instrs, in) }
	label := func(kind ir.IRInstrKind, label int) { emit(ir.IRInstr{Kind: kind, Label: label}) }
	for i, block := range f.Blocks {
		if i != 0 {
			label(ir.IRLabel, i)
		}
		load := func(r tsir.Ref) {
			emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: homes[i] + int(r) - 1})
		}
		for j, in := range block.Code {
			for _, arg := range in.Args {
				load(arg)
			}
			result := true
			switch in.Op {
			case tsir.Const:
				emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: in.Int})
			case tsir.Write:
				emit(ir.IRInstr{Kind: ir.IRStrLit, Str: []byte(in.Text)})
				emit(ir.IRInstr{Kind: ir.IRWrite})
				result = false
			case tsir.Call:
				slots := resultSlots(results[in.Name])
				emit(ir.IRInstr{
					Kind: ir.IRCall, Name: in.Name, ArgSlots: len(in.Args), RetSlots: slots,
				})
				result = slots != 0
			default:
				emit(ir.IRInstr{Kind: scalarOps[in.Op]})
			}
			if result {
				emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: homes[i] + len(block.Params) + j})
			}
		}
		edge := func(e tsir.Edge) {
			for _, r := range e.Args {
				load(r)
			}
			for j := len(e.Args) - 1; j >= 0; j-- {
				emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: homes[e.Block] + j})
			}
			label(ir.IRJmp, int(e.Block))
		}
		if block.End.Value != 0 {
			load(block.End.Value)
		}
		switch block.End.Kind {
		case tsir.Return:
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
	return fn, nil
}

func lowerProgram(p tsir.Program) (*ir.IRProgram, error) {
	results := signatures(p)
	out := &ir.IRProgram{MainName: p.Main}
	for _, f := range p.Functions {
		fn, err := toStack(f, results)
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
