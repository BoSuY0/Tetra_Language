package plir

import (
	"fmt"
	"reflect"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/semantics"
)

// RawCallV3 binds each named input to a checked local callee parameter. The
// program verifier also matches this contract to the actual callee definition.
type RawCallV3 struct {
	Summary *FunctionSummary `json:"summary"`
}

func (b *builder) attachRawOwnerCallV3(index int, call *frontend.CallExpr) {
	if !b.canonicalRawTrySourceV1() || !semantics.IsMemoryRawOwnerCallV3(call, b.funcs) {
		return
	}
	summary, err := FunctionSummaryFromFuncSig(call.Name, b.funcs[call.Name])
	if err != nil {
		b.setReleaseError("plir: raw owner callee contract: %v", err)
		return
	}
	b.ops[index].RawCall = &RawCallV3{Summary: summary}
}

func verifyRawOwnerCallV3(
	op Operation, bindings map[string]ReleaseBindingV1, values map[string]Value, live []string,
	caller *FunctionSummary,
) ([]string, error) {
	fail := func() ([]string, error) {
		return nil, fmt.Errorf("invalid raw owner call contract or inputs")
	}
	if op.RawCall == nil || op.RawCall.Summary == nil || op.Kind != OpCall ||
		op.CallDispatch != CallDispatchDirect || op.CallOutcome != nil || op.RawMatch != nil {
		return fail()
	}
	summary := op.RawCall.Summary
	if validateFunctionSummarySemanticContract(op.CallTarget, summary) != nil ||
		!semantics.MemoryRawOwnerCallContractV3(*summary.SemanticContract, true) ||
		len(op.Inputs) != len(summary.ParamTypes) || len(op.Outputs) != 1 ||
		values[op.Outputs[0]].Type != summary.ReturnType {
		return fail()
	}
	var consumed []string
	seen := map[string]bool{}
	for index, input := range op.Inputs {
		var value Value
		for _, candidate := range values {
			if releaseOperationValueMatches(candidate.ID, input) {
				if value.ID != "" {
					return fail()
				}
				value = candidate
			}
		}
		if value.ID == "" || value.Type != summary.ParamTypes[index] {
			return fail()
		}
		var owner ReleaseBindingV1
		for _, binding := range bindings {
			if releaseOperationValueMatches(binding.ValueID, input) {
				if owner.ID != "" || !containsString(live, binding.ID) {
					return fail()
				}
				owner = binding
			}
		}
		if summary.ParamOwnership[index] != "consume" {
			if owner.ID != "" && (owner.TypeName != "raw.Allocator" ||
				summary.ParamOwnership[index] != "borrow") {
				return fail()
			}
			if owner.ID == "" && value.Type == "raw.Allocator" &&
				!rawCallBorrowedEntryV3(value, caller) {
				return fail()
			}
			continue
		}
		if owner.ID == "" || seen[owner.ID] || owner.TypeName != summary.ParamTypes[index] ||
			owner.DescriptorID != summary.ParamReleaseDescriptors[index].DescriptorID {
			return fail()
		}
		seen[owner.ID] = true
		consumed = append(consumed, owner.ID)
	}
	if len(consumed) != len(op.ReleaseUses) {
		return fail()
	}
	for index, id := range consumed {
		mentions := 0
		for _, input := range op.Inputs {
			if releaseOperationValueMatches(bindings[id].ValueID, input) {
				mentions++
			}
		}
		if mentions != 1 {
			return fail()
		}
		use := op.ReleaseUses[index]
		if use.Role != ReleaseUseConsume || use.BindingID != id ||
			use.DescriptorID != bindings[id].DescriptorID || use.LeafPath != "" || len(use.GuardIDs) != 0 {
			return fail()
		}
	}
	return consumed, nil
}

func rawCallBorrowedEntryV3(value Value, summary *FunctionSummary) bool {
	if summary == nil {
		return false
	}
	for i, name := range summary.ParamNames {
		if value.ID == "param:"+name && i < len(summary.ParamTypes) &&
			i < len(summary.ParamOwnership) && summary.ParamTypes[i] == "raw.Allocator" &&
			summary.ParamOwnership[i] == "borrow" {
			return true
		}
	}
	return false
}

func verifyRawOwnerCallTargetsV3(prog *Program) error {
	functions := map[string]Function{}
	for _, fn := range prog.Funcs {
		functions[fn.Name] = fn
	}
	for _, fn := range prog.Funcs {
		for _, op := range fn.Ops {
			callee, exists := functions[op.CallTarget]
			if op.RawCall == nil {
				if op.Kind == OpCall && exists && fn.ReleaseUnsupported == nil &&
					hasRawOwnerEntryV1(callee) &&
					ReleaseLifecycleHasCanonicalRawTryV1(callee, prog.ReleaseDescriptorPool) {
					return fmt.Errorf("plir: raw ownership call %s lacks its contract", op.CallTarget)
				}
				continue
			}
			if !exists || callee.Summary == nil || op.RawCall.Summary == nil ||
				!reflect.DeepEqual(callee.Summary, op.RawCall.Summary) ||
				!ReleaseLifecycleHasCanonicalRawTryV1(fn, prog.ReleaseDescriptorPool) ||
				!ReleaseLifecycleHasCanonicalRawTryV1(callee, prog.ReleaseDescriptorPool) {
				return fmt.Errorf("plir: raw call %s has no matching local ownership proof", op.CallTarget)
			}
		}
	}
	return nil
}
