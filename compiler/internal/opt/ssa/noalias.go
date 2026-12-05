package ssa

import (
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/ssair"
)

type sliceLocation struct {
	slot  int
	index ssair.NativeValue
	width int
}

// reuseDisjointSliceLoads forwards a previous load across a store through a
// different verified inout parameter. Header writes, calls, unknown memory
// operations, atomics, and barriers invalidate the forwarding table.
func reuseDisjointSliceLoads(fn *ssair.NativeFunction) {
	params := fn.Source.Body.NoAliasSliceParams
	if len(params) < 2 {
		return
	}
	active := make(map[int]bool, len(params))
	for _, slot := range params {
		active[slot] = true
	}
	for _, raw := range fn.Source.Body.Instrs {
		if raw.Kind == ir.IRLocalAddr || raw.HasMemoryRawBounds {
			return
		}
		if raw.Kind == ir.IRStoreLocal {
			delete(active, raw.Local)
			delete(active, raw.Local-1)
		}
	}
	if len(active) < 2 {
		return
	}
	for i := range fn.Blocks {
		b := &fn.Blocks[i]
		locals := make(map[ssair.NativeValue]int)
		available := make(map[sliceLocation]ssair.NativeValue)
		alias := make(map[ssair.NativeValue]ssair.NativeValue)
		resolve := func(v ssair.NativeValue) ssair.NativeValue {
			if prior := alias[v]; prior != 0 {
				return prior
			}
			return v
		}
		out := b.Instructions[:0]
		for _, op := range b.Instructions {
			for j, v := range op.Uses {
				op.Uses[j] = resolve(v)
			}
			raw := fn.Encoding(&op)
			width, isStore := indexWidth(raw.Kind)
			base, length := -1, -1
			if width != 0 {
				// Locals are stored as slot plus one so an absent entry
				// cannot be mistaken for parameter slot zero.
				base, length = locals[op.Uses[0]]-1, locals[op.Uses[1]]-1
			}
			switch {
			case raw.Kind == ir.IRLoadLocal:
				locals[op.Defs[0]] = raw.Local + 1
			case width != 0 && active[base] && length == base+1:
				if isStore {
					for prior := range available {
						if prior.slot == base {
							delete(available, prior)
						}
					}
				} else {
					key := sliceLocation{base, op.Uses[2], width}
					if value := available[key]; value != 0 {
						alias[op.Defs[0]] = value
						fn.Changed = true
						continue
					}
					available[key] = op.Defs[0]
				}
			case op.Effect != ssair.EffectNone && raw.Kind != ir.IRStoreLocal:
				clear(available)
			}
			out = append(out, op)
		}
		b.Instructions = out
		for e := range b.Edges {
			for j, v := range b.Edges[e].Args {
				b.Edges[e].Args[j] = resolve(v)
			}
		}
	}
}

func indexWidth(kind ir.IRInstrKind) (int, bool) {
	switch kind {
	case ir.IRIndexLoadI32, ir.IRIndexLoadI32Unchecked, ir.IRIndexStoreI32:
		return 4, kind == ir.IRIndexStoreI32
	case ir.IRIndexLoadU16, ir.IRIndexLoadU16Unchecked, ir.IRIndexStoreU16:
		return 2, kind == ir.IRIndexStoreU16
	case ir.IRIndexLoadU8, ir.IRIndexLoadU8Unchecked, ir.IRIndexStoreU8:
		return 1, kind == ir.IRIndexStoreU8
	default:
		return 0, false
	}
}
