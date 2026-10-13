package lower

import (
	"strings"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/semantics"
)

// Restore each arm's exact alias before lowering it. The final PLIR view map
// alone cannot resolve a binder spelling reused by a later arm. The checked
// node identity, producer contract, original leaf binding and token must agree.
func (l *lowerer) bindIndependentHeapSumArmV3(arm *frontend.MatchCase) error {
	f := l.canonicalRelease
	if f == nil || f.sourceCheckedProgramV1 == nil || arm == nil {
		return nil
	}
	for _, fn := range f.sourceCheckedProgramV1.Funcs {
		if fn.Name != f.name || !fn.ExplicitMemoryRuntimeV2 {
			continue
		}
		fact := fn.SumPayloadMatchMovesV3[arm]
		if fact == nil || fact.WholeRootClaim || fact.ActiveLeafCount < 2 {
			return nil
		}
		root := fn.Locals[fact.Scrutinee]
		if _, supported := semantics.IndependentHeapSumResultLeavesV3(
			root.TypeName, f.types,
		); !supported {
			return nil
		}
		calledRoot := false
		for _, binding := range f.bindings {
			birth, _, found := strings.Cut(binding.binding.BirthID, ":output:")
			op := f.operations[birth]
			calledRoot = calledRoot || found && strings.HasPrefix(binding.localName, fact.Scrutinee+".") &&
				op.Kind == plir.OpCall && l.funcs[op.CallTarget].ReturnType == root.TypeName &&
				semantics.IndependentHeapSumProducerV3(l.funcs[op.CallTarget], f.types)
		}
		if !calledRoot {
			return nil // Constructor-local leaves retain their existing proof.
		}
		for name, source := range fact.BinderLeaves {
			matches := 0
			for _, binding := range f.bindings {
				if binding.localName != source || binding.composite || binding.entry {
					continue
				}
				birth, _, found := strings.Cut(binding.binding.BirthID, ":output:")
				op := f.operations[birth]
				if !found || op.Kind != plir.OpCall || op.CallDispatch != plir.CallDispatchDirect ||
					!semantics.IndependentHeapSumProducerV3(l.funcs[op.CallTarget], f.types) ||
					binding.binding.TypeName != fn.Locals[name].TypeName || binding.slots != 2 ||
					len(binding.heapResultGuards) != 1 || binding.tokenValueID == "" {
					return canonicalReleaseUnsupported(f.name, "independent sum arm binding identity")
				}
				token, present := f.tokenLocals[binding.tokenValueID]
				if !present || token < 0 {
					return canonicalReleaseUnsupported(f.name, "independent sum arm token identity")
				}
				f.aliases[name] = source
				delete(f.aliasLeaves, name)
				matches++
			}
			if matches != 1 {
				return canonicalReleaseUnsupported(f.name, "independent sum arm lacks one exact claim")
			}
		}
		return nil
	}
	return nil
}
