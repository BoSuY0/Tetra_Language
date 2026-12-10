package machine

import (
	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/ir/ssair"
)

// NativeFunction is the input to instruction selection. Virtual registers use
// the SSA value numbers. Memory tokens are erased after fixing the order of
// the target operations; they do not occupy physical registers.
type NativeFunction struct {
	Body      ir.IRFunc
	Types     []ssair.Type
	Blocks    []NativeBlock
	Ops       []NativeInstruction
	Changed   bool
	HotLocals []int
}

type NativeBlock struct {
	Start, End int
	StackIn    int
	Reachable  bool
	Params     []ssair.NativeValue
	Edges      []ssair.NativeEdge
}

type NativeInstruction struct {
	Encoding         *ir.IRInstr
	Uses, Defs       []ssair.NativeValue
	Effect           ssair.NativeEffect
	Source           int
	TailSelf         bool
	Fallthrough      bool
	IndexCheckReused bool
}

func NativeFromSSA(fn ssair.NativeFunction) NativeFunction {
	out := NativeFunction{
		Body:      fn.Source.Body,
		Types:     fn.Types,
		Blocks:    make([]NativeBlock, 0, len(fn.Blocks)),
		Ops:       make([]NativeInstruction, 0, len(fn.Source.Body.Instrs)),
		Changed:   fn.Changed,
		HotLocals: fn.HotLocals,
	}
	for i, b := range fn.Blocks {
		start := len(out.Ops)
		for j := range b.Instructions {
			instr := &b.Instructions[j]
			out.Ops = append(out.Ops, NativeInstruction{
				Encoding: fn.Encoding(instr),
				Uses:     instr.Uses, Defs: instr.Defs, Effect: instr.Effect,
				Source: instr.Source, TailSelf: instr.TailSelf,
				Fallthrough: instr.Fallthrough, IndexCheckReused: instr.IndexCheckedBy != 0,
			})
		}
		out.Blocks = append(out.Blocks, NativeBlock{
			Start: start, End: len(out.Ops), StackIn: fn.Source.Blocks[i].StackIn,
			Reachable: fn.Source.Blocks[i].Reachable, Params: b.Inputs, Edges: b.Edges,
		})
	}
	return out
}
