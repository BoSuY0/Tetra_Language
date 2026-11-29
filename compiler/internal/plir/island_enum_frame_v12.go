package plir

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

func (b *builder) namedNestedIslandConsumedSourceV12(
	call *frontend.CallExpr,
	target string,
	dispatch CallDispatch,
) bool {
	if b == nil || call == nil || dispatch != CallDispatchDirect ||
		target != call.Name || len(call.Args) != 1 {
		return false
	}
	sig, found := b.funcs[target]
	root, named := call.Args[0].(*frontend.IdentExpr)
	if !found || !named || root == nil || len(sig.ParamTypes) != 1 ||
		len(sig.ParamOwnership) != 1 || sig.ParamOwnership[0] != "consume" ||
		sig.ReturnType != "i32" || sig.ReturnReleaseDescriptor != nil ||
		sig.ThrowsType != "" || sig.Async {
		return false
	}
	return semantics.IslandEnumNamedNestedConsumedSourceV12(
		b.fn, call, root.Name, sig.ParamTypes[0], b.types,
	)
}

// CheckedNamedNestedIslandConsumedParamProofV12 admits the one non-explicit
// parameter proof used by the closed Auto Island route. A checked caller row
// must still bind this proof to one exact named nested construction.
func CheckedNamedNestedIslandConsumedParamProofV12(
	fn Function,
	paramIndex int,
	descriptors map[string]releasecontract.ReleaseDescriptorV1,
) (IslandConsumedParamProofV2, error) {
	proof, err := storedIslandConsumedParamProofV12(fn, paramIndex)
	if err != nil || fn.ExplicitMemoryRuntimeV2 ||
		!namedNestedIslandParamProofShapeV12(fn, proof, descriptors) {
		return proof, fmt.Errorf(
			"consumed Island source: missing named nested checked parameter",
		)
	}
	return CloneIslandConsumedParamProofV2(proof), nil
}

func storedIslandConsumedParamProofV12(
	fn Function,
	paramIndex int,
) (IslandConsumedParamProofV2, error) {
	var proof IslandConsumedParamProofV2
	matches := 0
	for _, candidate := range fn.IslandConsumedParamsV2 {
		if candidate.ParamIndex == paramIndex {
			proof, matches = candidate, matches+1
		}
	}
	if matches != 1 {
		return proof, fmt.Errorf("consumed Island source: parameter proof is not unique")
	}
	return proof, nil
}

func namedNestedIslandParamProofShapeV12(
	fn Function,
	proof IslandConsumedParamProofV2,
	descriptors map[string]releasecontract.ReleaseDescriptorV1,
) bool {
	if fn.Summary == nil || fn.ReleaseUnsupported != nil || fn.Summary.Generic ||
		fn.Summary.Async || fn.Summary.ThrowsType != "" ||
		fn.Summary.ReturnType != "i32" || fn.Summary.ReturnReleaseDescriptor != nil ||
		fn.Summary.ThrowReleaseDescriptor != nil || len(fn.Summary.Effects) != 0 ||
		fn.Summary.TouchesMutableGlobals || len(fn.Summary.ParamNames) != 1 ||
		len(fn.Summary.ParamTypes) != 1 || len(fn.Summary.ParamOwnership) != 1 ||
		len(fn.Summary.ParamReleaseDescriptors) != 1 ||
		fn.Summary.ParamOwnership[0] != "consume" || proof.ParamIndex != 0 ||
		proof.RootName != fn.Summary.ParamNames[0] ||
		proof.RootType != fn.Summary.ParamTypes[0] || proof.RootOffset != 0 ||
		proof.RootSlots != 3 || len(proof.Leaves) != 1 ||
		fn.Summary.ParamReleaseDescriptors[0] == nil ||
		fn.Summary.ParamReleaseDescriptors[0].Kind != releasecontract.DescriptorRefConcrete ||
		proof.RootDescriptor != fn.Summary.ParamReleaseDescriptors[0].DescriptorID ||
		len(fn.ReleaseBindings) != 1 || len(fn.Ops) != 1 ||
		fn.Ops[0].Kind != OpReturn || !slices.Equal(fn.Ops[0].Inputs, []string{"0"}) ||
		VerifyIslandConsumedParamProofV2(proof, descriptors) != nil {
		return false
	}
	leaf := proof.Leaves[0]
	parts := strings.Split(leaf.Path, ".")
	if leaf.TypeName != "island" || leaf.Offset != 2 || leaf.Slots != 1 ||
		len(parts) != 4 || parts[0] == "" || parts[1] != "0" ||
		parts[2] == "" || parts[3] != "0" || len(leaf.Guards) != 2 ||
		leaf.Guards[0].Kind != releasecontract.ReleaseGuardEnumTagEq ||
		leaf.Guards[0].Path != "" || leaf.Guards[0].Offset != 0 ||
		leaf.Guards[1].Kind != releasecontract.ReleaseGuardEnumTagEq ||
		leaf.Guards[1].Path != parts[0]+".0" || leaf.Guards[1].Offset != 1 {
		return false
	}
	root := descriptors[proof.RootDescriptor]
	if root.Layout.Kind != releasecontract.ReleaseLayoutEnum ||
		root.Layout.Arity != 2 || root.Action.Kind != releasecontract.ReleaseActionChildren ||
		len(root.Children) != 1 || root.Children[0].Path != parts[0]+".0" {
		return false
	}
	inner := descriptors[root.Children[0].DescriptorID]
	island := descriptors[leaf.DescriptorID]
	if inner.Layout.Kind != releasecontract.ReleaseLayoutEnum ||
		inner.Layout.Arity != 2 || inner.Action.Kind != releasecontract.ReleaseActionChildren ||
		len(inner.Children) != 1 || inner.Children[0].Path != parts[2]+".0" ||
		inner.Children[0].DescriptorID != leaf.DescriptorID ||
		island.Layout.Kind != releasecontract.ReleaseLayoutIsland ||
		island.Action.Kind != releasecontract.ReleaseActionIsland {
		return false
	}
	binding := fn.ReleaseBindings[0]
	return binding.ID == leaf.BindingID && binding.Digest == leaf.BindingDigest &&
		binding.FunctionID == fn.Name && binding.ValueID == leaf.ValueID &&
		binding.BirthID == leaf.BirthID && binding.TypeName == leaf.TypeName &&
		binding.DescriptorID == leaf.DescriptorID && len(binding.Tokens) == 0 &&
		len(binding.DropFlags) == 0
}

// CheckedNamedNestedIslandSourceV12 verifies the exact PLIR transport from
// one Island birth through two immutable enum constructors to one direct call.
func CheckedNamedNestedIslandSourceV12(
	caller Function,
	callee Function,
	call Operation,
	pool releasecontract.ReleaseDescriptorPoolV1,
) (IslandConsumedParamProofV2, releasecontract.ReleaseBindingV1, error) {
	refuse := func(
		reason string,
	) (IslandConsumedParamProofV2, releasecontract.ReleaseBindingV1, error) {
		return IslandConsumedParamProofV2{}, releasecontract.ReleaseBindingV1{},
			fmt.Errorf("named nested Island source: checked construction mismatch: %s", reason)
	}
	descriptors := make(map[string]releasecontract.ReleaseDescriptorV1, len(pool.Descriptors))
	for _, descriptor := range pool.Descriptors {
		if descriptor.ID == "" || descriptors[descriptor.ID].ID != "" {
			return refuse("descriptor pool")
		}
		descriptors[descriptor.ID] = descriptor
	}
	var proof IslandConsumedParamProofV2
	var err error
	if callee.ExplicitMemoryRuntimeV2 {
		proof, err = CheckedIslandConsumedParamProofV2(callee, 0, descriptors)
	} else {
		proof, err = CheckedNamedNestedIslandConsumedParamProofV12(callee, 0, descriptors)
	}
	if err != nil {
		return refuse("callee proof: " + err.Error())
	}
	if !namedNestedIslandParamProofShapeV12(callee, proof, descriptors) {
		return refuse("callee shape")
	}
	sourceRoot := ""
	if len(call.CallArgDirectLocalsV2) == 1 {
		sourceRoot = call.CallArgDirectLocalsV2[0]
	}
	if !call.NamedNestedIslandV12 || caller.ReleaseUnsupported != nil ||
		call.Kind != OpCall || call.CallDispatch != CallDispatchDirect ||
		call.CallNoUnwind || call.CallTarget != callee.Name || call.Source == "" ||
		call.GuardedCallExplicitV2 != caller.ExplicitMemoryRuntimeV2 ||
		sourceRoot == "" || strings.ContainsAny(sourceRoot, ".:/\\ \t\n\r") ||
		len(call.Outputs) != 1 || len(caller.ReleaseBindings) != 1 {
		return refuse(fmt.Sprintf(
			"call shape marker=%t unsupported=%t kind=%s dispatch=%s no-unwind=%t target=%q/%q "+
				"source=%q explicit=%t/%t roots=%v/%q outputs=%d bindings=%d",
			call.NamedNestedIslandV12, caller.ReleaseUnsupported != nil, call.Kind,
			call.CallDispatch, call.CallNoUnwind, call.CallTarget, callee.Name,
			call.Source, call.GuardedCallExplicitV2, caller.ExplicitMemoryRuntimeV2,
			call.CallArgDirectLocalsV2, sourceRoot, len(call.Outputs),
			len(caller.ReleaseBindings),
		))
	}
	rootID := valueID(ValueLocal, sourceRoot)
	rootMatches := 0
	for _, value := range caller.Values {
		if value.ID == rootID {
			if value.Kind != ValueLocal || value.Type != proof.RootType || value.Mutable ||
				value.Provenance.Kind != ProvenanceStack {
				return refuse("root value")
			}
			rootMatches++
		}
	}
	if rootMatches != 1 || len(call.ReleaseUses) != 1 ||
		call.ReleaseUses[0].Role != ReleaseUseConsume ||
		call.ReleaseUses[0].DescriptorID != proof.Leaves[0].DescriptorID {
		return refuse("consume use")
	}
	use := call.ReleaseUses[0]
	binding := caller.ReleaseBindings[0]
	if binding.ID != use.BindingID || binding.FunctionID != caller.Name ||
		binding.TypeName != "island" || binding.DescriptorID != use.DescriptorID ||
		len(binding.Tokens) != 0 || len(binding.DropFlags) != 0 ||
		releasecontract.ValidateReleaseBindingV1(binding, pool) != nil ||
		!strings.HasPrefix(binding.ValueID, "local:") ||
		binding.ValueID == rootID+"."+proof.Leaves[0].Path {
		return refuse("caller binding")
	}
	innerLeaf := strings.TrimPrefix(binding.ValueID, "local:")
	innerName, _, split := strings.Cut(innerLeaf, ".")
	if !split || innerName == "" || strings.ContainsAny(innerName, ":/\\ \t\n\r") ||
		binding.BirthID == "" {
		return refuse("inner binding path")
	}
	projected := sourceRoot + "." + proof.Leaves[0].Path
	if !slices.Equal(call.Inputs, []string{sourceRoot, binding.ValueID}) ||
		!checkedNamedNestedIslandValuesV12(caller, binding, projected) {
		return refuse("caller values or inputs")
	}
	birthIndex, innerIndex, assignIndex, outerIndex, callIndex := -1, -1, -1, -1, -1
	bindingUses := 0
	for index, op := range caller.Ops {
		for _, candidate := range op.ReleaseUses {
			if candidate.BindingID == binding.ID {
				bindingUses++
			}
		}
		switch {
		case op.ID+":output:0" == binding.BirthID:
			if birthIndex >= 0 || op.Kind != OpCall || op.CallDispatch != CallDispatchDirect ||
				op.CallTarget != "core.island_new" || !op.RequiresMemDomain ||
				!slices.Equal(op.Outputs, []string{binding.ValueID}) ||
				len(op.Inputs) != 1 || len(op.ReleaseUses) != 1 ||
				op.ReleaseUses[0].Role != ReleaseUseProduce ||
				op.ReleaseUses[0].BindingID != binding.ID ||
				op.ReleaseUses[0].DescriptorID != binding.DescriptorID {
				return refuse("Island birth")
			}
			size, parseErr := strconv.ParseInt(op.Inputs[0], 10, 32)
			if parseErr != nil || size <= 0 {
				return refuse("Island birth size")
			}
			birthIndex = index
		case op.Kind == OpAggregate &&
			slices.Equal(op.Inputs, []string{innerLeaf}) &&
			slices.Equal(op.Outputs, []string{innerName}):
			if innerIndex >= 0 {
				return refuse("inner aggregate ambiguity")
			}
			innerIndex = index
		case op.Kind == OpAssign &&
			slices.Equal(op.Inputs, []string{innerLeaf}) &&
			slices.Equal(op.Outputs, []string{projected}):
			if assignIndex >= 0 {
				return refuse("assignment ambiguity")
			}
			assignIndex = index
		case op.Kind == OpAggregate &&
			slices.Equal(op.Inputs, []string{innerName}) &&
			slices.Equal(op.Outputs, []string{sourceRoot}):
			if outerIndex >= 0 {
				return refuse("outer aggregate ambiguity")
			}
			outerIndex = index
		case op.ID == call.ID:
			if callIndex >= 0 || op.ID == "" || op.Source != call.Source ||
				op.CallTarget != call.CallTarget {
				return refuse("call ambiguity")
			}
			callIndex = index
		}
	}
	if birthIndex < 0 || innerIndex <= birthIndex || assignIndex <= innerIndex ||
		outerIndex <= assignIndex || callIndex <= outerIndex || bindingUses != 2 ||
		caller.Ops[birthIndex].Block != call.Block ||
		caller.Ops[innerIndex].Block != call.Block ||
		caller.Ops[assignIndex].Block != call.Block ||
		caller.Ops[outerIndex].Block != call.Block {
		return refuse("operation sequence")
	}
	return CloneIslandConsumedParamProofV2(proof), binding, nil
}

func checkedNamedNestedIslandValuesV12(
	caller Function,
	binding releasecontract.ReleaseBindingV1,
	projected string,
) bool {
	bindingValue, projectedValue, viewValue := 0, 0, 0
	for _, value := range caller.Values {
		switch value.ID {
		case binding.ValueID:
			if value.Kind != ValueLocal || value.Type != "island" ||
				value.Provenance.Kind != ProvenanceIsland ||
				value.Provenance.Root != strings.TrimPrefix(binding.ValueID, "local:") ||
				value.Lifetime.Birth != binding.BirthID || value.Borrow != BorrowMove ||
				value.Escape != EscapeNoEscape {
				return false
			}
			bindingValue++
		case valueID(ValueLocal, projected):
			if value.Kind != ValueLocal || value.Type != "island" ||
				value.Provenance.Kind != ProvenanceStack {
				return false
			}
			projectedValue++
		case valueID(ValueView, projected):
			if value.Kind != ValueView || value.Type != "island" ||
				value.Provenance.Kind != ProvenanceStack ||
				value.Provenance.Root != binding.ValueID || value.Borrow != BorrowImm ||
				value.Escape != EscapeNoEscape {
				return false
			}
			viewValue++
		}
	}
	return bindingValue == 1 && projectedValue == 1 && viewValue == 1
}

func verifyNamedNestedIslandSourcesV12(prog *Program) error {
	functions := make(map[string]Function, len(prog.Funcs))
	for _, fn := range prog.Funcs {
		functions[fn.Name] = fn
	}
	for _, caller := range prog.Funcs {
		for position := range caller.Ops {
			if !caller.Ops[position].NamedNestedIslandV12 {
				continue
			}
			call := caller.Ops[position]
			callee, found := functions[call.CallTarget]
			if !found {
				return fmt.Errorf(
					"plir verifier: %s named nested Island call %q has no direct target",
					caller.Name,
					call.ID,
				)
			}
			if _, _, err := CheckedNamedNestedIslandSourceV12(
				caller, callee, call, prog.ReleaseDescriptorPool,
			); err != nil {
				return fmt.Errorf(
					"plir verifier: %s named nested Island call %q mismatch: %w",
					caller.Name,
					call.ID,
					err,
				)
			}
		}
	}
	return nil
}
