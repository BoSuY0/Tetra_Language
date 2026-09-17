package plir

import (
	"fmt"
	"strings"

	"tetra_language/compiler/internal/semantics"
)

func hasRawOwnerEntryV1(fn Function) bool {
	if fn.ReleaseUnsupported != nil || fn.Summary != nil &&
		(fn.Summary.ReturnReleaseDescriptor != nil || fn.Summary.ThrowReleaseDescriptor != nil) {
		return false
	}
	for _, op := range fn.Ops {
		if op.Kind == OpCall && op.RawCall == nil && op.CallTarget != "core.cap_mem" &&
			op.CallTarget != "core.memrt_allocator" && op.CallTarget != "core.allocate_raw" &&
			op.CallTarget != "core.free_raw" && op.CallTarget != "core.borrow_raw" &&
			!semantics.IsMemoryRawScalarAccessV1(op.CallTarget) {
			return false // Other call boundaries need their own ownership proof.
		}
	}
	if fn.Summary != nil {
		for i, name := range fn.Summary.ParamTypes {
			if (name == "raw.Allocator" || name == "raw.Allocation") &&
				i < len(fn.Summary.ParamOwnership) && fn.Summary.ParamOwnership[i] == "consume" {
				return true
			}
		}
	}
	for _, binding := range fn.ReleaseBindings {
		if strings.HasPrefix(binding.BirthID, "entry:") &&
			(binding.TypeName == "raw.Allocator" || binding.TypeName == "raw.Allocation") {
			return true
		}
	}
	return false
}

func rawOwnerEntryBindingsV1(fn Function, bindings map[string]ReleaseBindingV1) ([]string, error) {
	var entries []string
	seen := map[string]bool{}
	if summary := fn.Summary; summary != nil {
		if err := validateFunctionSummarySemanticContract(fn.Name, summary); err != nil {
			return nil, err
		}
		for index, ownership := range summary.ParamOwnership {
			if ownership != "consume" {
				continue
			}
			if index >= len(summary.ParamNames) || index >= len(summary.ParamTypes) ||
				index >= len(summary.ParamReleaseDescriptors) {
				return nil, fmt.Errorf("incomplete raw entry signature")
			}
			name, typeName := summary.ParamNames[index], summary.ParamTypes[index]
			if (typeName != "raw.Allocator" && typeName != "raw.Allocation") ||
				!semantics.MemoryRawReleaseReferenceMatchesV1(
					typeName, summary.ParamReleaseDescriptors[index],
				) {
				return nil, fmt.Errorf("unsupported raw entry ownership")
			}
			id := fmt.Sprintf("binding:%s:param:%d", fn.Name, index)
			binding := bindings[id]
			if binding.ID == "" || binding.ValueID != "param:"+name ||
				binding.BirthID != "entry:param:"+name || binding.TypeName != typeName ||
				binding.DescriptorID != summary.ParamReleaseDescriptors[index].DescriptorID {
				return nil, fmt.Errorf("raw entry binding differs from its parameter")
			}
			entries = append(entries, id)
			seen[id] = true
		}
	}
	for id, binding := range bindings {
		if strings.HasPrefix(binding.BirthID, "entry:") && !seen[id] {
			return nil, fmt.Errorf("unbound raw entry authority")
		}
	}
	return entries, nil
}
