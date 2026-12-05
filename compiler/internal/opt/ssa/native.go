// Package ssa runs transformations on the executable SSA path.
package ssa

import (
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/optlevel"
	"tetra_language/compiler/internal/ssair"
)

type Options struct {
	Level   optlevel.Level
	Debug   bool
	Resolve func(string) (ir.IRFunc, bool)
}

// Prepare checks the executable SSA before target selection and refines phi
// types where every incoming edge agrees on a representation.
func Prepare(fn *ssair.NativeFunction, opt Options) error {
	if err := ssair.VerifyNative(fn); err != nil {
		return err
	}
	incoming := make([][]ssair.NativeEdge, len(fn.Blocks))
	for _, b := range fn.Blocks {
		for _, edge := range b.Edges {
			if len(edge.Args) > 0 {
				incoming[edge.To] = append(incoming[edge.To], edge)
			}
		}
	}
	for changed := true; changed; {
		changed = false
		for i, edges := range incoming {
			if len(edges) == 0 {
				continue
			}
			for j, v := range fn.Blocks[i].Inputs {
				if fn.Types[v] != ssair.TypeSlot {
					continue
				}
				typ := fn.Types[edges[0].Args[j]]
				if typ == ssair.TypeSlot {
					continue
				}
				agree := true
				for _, edge := range edges[1:] {
					if fn.Types[edge.Args[j]] != typ {
						agree = false
						break
					}
				}
				if agree {
					fn.Types[v] = typ
					changed = true
				}
			}
		}
	}
	level := opt.Level.Effective(false)
	if level == optlevel.O0 {
		return nil
	}
	if !opt.Debug {
		promoteAndNumber(fn, opt)
		if level.ReleasePasses() {
			reuseDisjointSliceLoads(fn)
		}
	}
	sparseConstants(fn, !opt.Debug)
	if level.ReleasePasses() {
		reduceStrength(fn)
		if !opt.Debug {
			hoistLoopInvariants(fn)
			numberDominatedValues(fn)
			markSelfTailCalls(fn)
		}
	}
	removeDeadValues(fn)
	if level.ReleasePasses() && !opt.Debug {
		limit := 4
		if level == optlevel.Os {
			limit = 2
		}
		preferHotLocals(fn, limit)
	}
	rethreadMemory(fn)
	if fn.Changed {
		return ssair.VerifyNative(fn)
	}
	return nil
}
