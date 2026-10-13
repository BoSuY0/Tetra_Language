package validation

import (
	"maps"

	"tetra_language/compiler/internal/ir"
)

// Dead scalar constants do not distinguish ownership paths. Keep every owner
// and slice tag, even in a dead local: ordinary lifetime checks still need them.
func pruneConditionalIslandScalarsV2(state *islandLifetimeState, live map[int]bool) {
	for slot, tag := range state.locals {
		if _, constant := islandI32ConstValue(tag); constant && !live[slot] {
			state.locals[slot] = ""
		}
	}
}

// The caller rejects local-address instructions before using this analysis.
// Loads and stores therefore account for all tracked scalar-local identities.
func conditionalIslandScalarLivenessV2(fn ir.IRFunc, labels map[int]int) []map[int]bool {
	live := make([]map[int]bool, len(fn.Instrs))
	changed := true
	for changed {
		changed = false
		for i := len(fn.Instrs) - 1; i >= 0; i-- {
			instr := fn.Instrs[i]
			values := map[int]bool{}
			add := func(next int) {
				if next >= 0 && next < len(live) {
					maps.Copy(values, live[next])
				}
			}
			if instr.Kind != ir.IRReturn && instr.Kind != ir.IRJmp {
				add(i + 1)
			}
			if instr.Kind == ir.IRJmp || instr.Kind == ir.IRJmpIfZero {
				add(labels[instr.Label])
			}
			if instr.Kind == ir.IRStoreLocal {
				delete(values, instr.Local)
			}
			if instr.Kind == ir.IRLoadLocal {
				values[instr.Local] = true
			}
			if !maps.Equal(live[i], values) {
				live[i], changed = values, true
			}
		}
	}
	return live
}
