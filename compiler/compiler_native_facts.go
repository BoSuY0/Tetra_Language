package compiler

import (
	"sort"
	"strings"

	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/semantics"
)

// bindNativeNoAlias translates verified PLIR parameter identities to physical
// slice base slots. Only values exclusive for the entire call are admitted.
// The caller must first verify the PLIR program and lowering.
func bindNativeNoAlias(
	checked *semantics.CheckedProgram, proofs *plir.Program, program *ir.IRProgram,
	protected map[string]bool,
) {
	facts := make(map[string][]string)
	for _, fn := range proofs.Funcs {
		for _, f := range fn.Facts {
			if f.Kind != plir.FactNoAlias {
				continue
			}
			name, ok := strings.CutPrefix(f.ValueID, "param:")
			if ok {
				facts[fn.Name] = append(facts[fn.Name], name)
			}
		}
	}
	if len(facts) == 0 {
		return
	}
	byName := make(map[string]*ir.IRFunc, len(program.Funcs))
	for i := range program.Funcs {
		fn := &program.Funcs[i]
		if protected[fn.Name] {
			continue
		}
		byName[fn.Name], fn.NoAliasSliceParams = fn, nil
	}
	for i := range checked.Funcs {
		decl := &checked.Funcs[i]
		fn := byName[decl.Name]
		if fn == nil || decl.Decl == nil || len(facts[decl.Name]) < 2 {
			continue
		}
		for _, name := range facts[decl.Name] {
			local, ok := decl.Locals[name]
			if !ok || local.SlotCount != 2 || !strings.HasPrefix(local.TypeName, "[]") {
				continue
			}
			slot := local.Base + fn.SourceValueBaseLocal
			if slot >= 0 && slot+1 < fn.ParamSlots {
				fn.NoAliasSliceParams = append(fn.NoAliasSliceParams, slot)
			}
		}
		sort.Ints(fn.NoAliasSliceParams)
	}
}
