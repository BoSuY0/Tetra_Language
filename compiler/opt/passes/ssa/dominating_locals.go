package ssa

import (
	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/ir/ssair"
)

type localDefinition struct {
	value       ssair.NativeValue
	block, site int
}

// A local with one store acts like an SSA value if the store dominates every
// read. The store can run on every loop iteration; each read still sees the
// value for its own iteration.
func promoteDominatingLocals(fn *ssair.NativeFunction) {
	body := &fn.Source.Body
	if len(fn.Blocks) < 2 || len(body.OwnedParams) > 0 {
		return
	}
	locals, ok := localBlocks(fn)
	if !ok {
		return
	}
	definitions := make(map[int]localDefinition)
	for block, b := range fn.Blocks {
		for site := range b.Instructions {
			op := &b.Instructions[site]
			in := fn.Encoding(op)
			// Hidden frame operands and release witnesses must keep their slots.
			if !ir.UsesOnlyExplicitLocals(in, body) {
				return
			}
			if in.Kind != ir.IRStoreLocal || locals[in.Local] != -1 {
				continue
			}
			if _, seen := definitions[in.Local]; seen {
				definitions[in.Local] = localDefinition{}
			} else {
				definitions[in.Local] = localDefinition{value: op.Uses[0], block: block, site: site}
			}
		}
	}
	for slot, def := range definitions {
		if def.value == 0 {
			delete(definitions, slot)
		}
	}
	if len(definitions) == 0 {
		return
	}
	flow := ssair.AnalyzeNativeFlow(fn)
	for block, b := range fn.Blocks {
		for site := range b.Instructions {
			op := &b.Instructions[site]
			in := fn.Encoding(op)
			def, exists := definitions[in.Local]
			if in.Kind != ir.IRLoadLocal || !exists {
				continue
			}
			kind := fn.Types[op.Defs[0]]
			if flow.Immediate[def.block] < 0 || !flow.Dominates(def.block, block) ||
				def.block == block && def.site >= site ||
				kind != ssair.TypeSlot && kind != fn.Types[def.value] {
				delete(definitions, in.Local)
			}
		}
	}
	if len(definitions) == 0 {
		return
	}
	aliases := make([]ssair.NativeValue, len(fn.Types))
	for i := range fn.Blocks {
		b := &fn.Blocks[i]
		out := b.Instructions[:0]
		for _, op := range b.Instructions {
			in := fn.Encoding(&op)
			if def := definitions[in.Local]; def.value != 0 {
				switch in.Kind {
				case ir.IRLoadLocal:
					aliases[op.Defs[0]] = def.value
					continue
				case ir.IRStoreLocal:
					continue
				}
			}
			out = append(out, op)
		}
		b.Instructions = out
	}
	replaceNativeUses(fn, aliases)
}

func replaceNativeUses(fn *ssair.NativeFunction, aliases []ssair.NativeValue) {
	for i := range fn.Blocks {
		b := &fn.Blocks[i]
		for j := range b.Instructions {
			uses := b.Instructions[j].Uses
			for k, v := range uses {
				uses[k] = resolveNativeAlias(aliases, v)
			}
		}
		for j := range b.Edges {
			for k, v := range b.Edges[j].Args {
				b.Edges[j].Args[k] = resolveNativeAlias(aliases, v)
			}
		}
	}
	fn.Changed = true
}
