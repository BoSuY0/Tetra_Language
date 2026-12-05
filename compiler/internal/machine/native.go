package machine

import (
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/ssair"
)

// NativeFunction is the input to instruction selection. Virtual registers use
// the SSA value numbers. Memory tokens are erased after fixing the order of
// the target operations; they do not occupy physical registers.
type NativeFunction struct {
	Body   ir.IRFunc
	Types  []ssair.Type
	Blocks []NativeBlock
	Ops    []NativeInstruction
}

type NativeBlock struct {
	Start, End int
	StackIn    int
	Reachable  bool
	Params     []ssair.NativeValue
	Edges      []ssair.NativeEdge
}

type NativeInstruction struct {
	Encoding   *ir.IRInstr
	Uses, Defs []ssair.NativeValue
	Effect     ssair.NativeEffect
}

func NativeFromSSA(fn ssair.NativeFunction) NativeFunction {
	out := NativeFunction{
		Body:   fn.Source.Body,
		Types:  fn.Types,
		Blocks: make([]NativeBlock, 0, len(fn.Blocks)),
		Ops:    make([]NativeInstruction, 0, len(fn.Source.Body.Instrs)),
	}
	for i, b := range fn.Blocks {
		start := len(out.Ops)
		for _, instr := range b.Instructions {
			out.Ops = append(out.Ops, NativeInstruction{
				Encoding: &fn.Source.Body.Instrs[instr.Source],
				Uses:     instr.Uses, Defs: instr.Defs, Effect: instr.Effect,
			})
		}
		out.Blocks = append(out.Blocks, NativeBlock{
			Start: start, End: len(out.Ops), StackIn: fn.Source.Blocks[i].StackIn,
			Reachable: fn.Source.Blocks[i].Reachable, Params: b.Inputs, Edges: b.Edges,
		})
	}
	return out
}
