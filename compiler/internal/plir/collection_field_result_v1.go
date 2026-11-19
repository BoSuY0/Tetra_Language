package plir

import (
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"tetra_language/compiler/internal/callabi"
	"tetra_language/compiler/internal/physicalabi"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

type collectionFieldResultProofV1 struct {
	field, resultValue, backingDescriptor, elementDescriptor string
	calleeBinding, calleeReturn, calleeToken                 string
	callerBinding, callerCall, callerToken, callerReturn     string
	valueSlot, tokenSlot                                     int
	layout                                                   semantics.CollectionElementLayoutV1
}

func collectionFieldResultFieldV1(
	name string, types map[string]*semantics.TypeInfo,
) (semantics.FieldInfo, bool) {
	info := types[name]
	if info == nil || info.Kind != semantics.TypeStruct || len(info.Fields) != 1 {
		return semantics.FieldInfo{}, false
	}
	field := info.Fields[0]
	collection := types[field.TypeName]
	return field, collection != nil && collection.Kind == semantics.TypeSlice &&
		plirOwnedAllocationSliceType(collection.ElemType)
}

func CheckedCollectionFieldCleanupLayoutsV1(
	checked *semantics.CheckedProgram, prog *Program,
) (map[string]semantics.CollectionElementLayoutV1, error) {
	var layouts map[string]semantics.CollectionElementLayoutV1
	for _, fn := range checked.Funcs {
		sig := checked.FuncSigs[fn.Name]
		if !fn.CanonicalAggregateReleaseV1 || sig.ReturnReleaseDescriptor == nil ||
			sig.ReturnOwnership == "borrow" {
			continue
		}
		if _, result := collectionFieldResultFieldV1(sig.ReturnType, checked.Types); !result {
			continue
		}
		caller := ""
		for _, frame := range prog.Funcs {
			for _, op := range frame.Ops {
				if op.Kind != OpCall {
					continue
				}
				if op.CallDispatch == CallDispatchIndirect {
					return nil, fmt.Errorf("collection field result: indirect call in candidate program")
				}
				if op.CallTarget != fn.Name {
					continue
				}
				if caller != "" {
					return nil, fmt.Errorf("collection field result: multiple callers of %s", fn.Name)
				}
				caller = frame.Name
			}
		}
		proof, err := deriveCollectionFieldProofV1(checked, prog, caller, fn.Name)
		if err != nil {
			return nil, err
		}
		if layouts == nil {
			layouts = map[string]semantics.CollectionElementLayoutV1{}
		}
		layouts[proof.callerBinding] = proof.layout
	}
	return layouts, nil
}

func verifyCollectionFieldProofV1(
	checked *semantics.CheckedProgram, prog *Program, caller, callee string,
	proof collectionFieldResultProofV1,
) error {
	expected, err := deriveCollectionFieldProofV1(checked, prog, caller, callee)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(proof, expected) {
		return fmt.Errorf("collection field result: inconsistent field/layout/owner/slot proof")
	}
	return nil
}

func deriveCollectionFieldProofV1(
	checked *semantics.CheckedProgram, prog *Program, callerName, calleeName string,
) (collectionFieldResultProofV1, error) {
	fail := func(reason string) (collectionFieldResultProofV1, error) {
		return collectionFieldResultProofV1{}, fmt.Errorf("collection field result: %s", reason)
	}
	callerSig := checked.FuncSigs[callerName]
	calleeSig := checked.FuncSigs[calleeName]
	caller := collectionFieldFunctionV1(prog, callerName)
	callee := collectionFieldFunctionV1(prog, calleeName)
	if caller == nil || callee == nil || caller.Name == callee.Name ||
		caller.Module != callee.Module || !collectionFieldClosedFrameV1(caller, callerSig) ||
		!collectionFieldClosedFrameV1(callee, calleeSig) || callerSig.ReturnType != "i32" {
		return fail("expected local straight-line caller and callee")
	}
	contract, err := semantics.DeriveCollectionFieldResultContractV1(
		calleeSig.ReturnType, checked.Types,
	)
	if err != nil {
		return fail(err.Error())
	}
	calleeSig.ReturnReleaseDescriptor = contract.ResultRelease.Root
	expectedSummary, err := FunctionSummaryFromFuncSig(callee.Name, calleeSig)
	if err != nil || !reflect.DeepEqual(callee.Summary, expectedSummary) {
		return fail("callee result descriptor or logical signature disagrees")
	}
	field := contract.Field
	backing := contract.BackingDescriptorID
	if len(callee.Ops) != 4 || len(callee.ReleaseBindings) != 1 || len(callee.CleanupPlan) != 0 {
		return fail("callee must hand off its only live owner without a local cleanup")
	}
	birth, assign, pack, exit := callee.Ops[0], callee.Ops[1], callee.Ops[2], callee.Ops[3]
	from := callee.ReleaseBindings[0]
	fromToken, ok := collectionFieldTokenV1(from, backing, field.TypeName)
	fromPath, fromLocal := strings.CutPrefix(from.ValueID, "local:")
	if !ok || !fromLocal || len(birth.Outputs) != 1 ||
		!collectionFieldDirectBirthV1(birth, from, 0) ||
		!collectionFieldUseV1(exit, ReleaseUseTransfer, from) ||
		exit.Kind != OpReturn || len(exit.Inputs) != 2 || exit.Inputs[1] != from.ValueID ||
		!collectionFieldLocalNameV1(fromPath) || !collectionFieldLocalNameV1(exit.Inputs[0]) {
		return fail("callee does not retire the exact inherited backing at return")
	}
	resultPath := exit.Inputs[0]
	packedField := resultPath + "." + field.Name
	if assign.Kind != OpAssign || !equalStrings(assign.Inputs, []string{fromPath}) ||
		!equalStrings(assign.Outputs, []string{packedField}) || len(assign.ReleaseUses) != 0 ||
		pack.Kind != OpAggregate || !equalStrings(pack.Inputs, []string{fromPath}) ||
		!equalStrings(pack.Outputs, []string{resultPath}) || len(pack.ReleaseUses) != 0 ||
		!collectionFieldValueV1(callee, "local:"+resultPath, calleeSig.ReturnType, "") ||
		!collectionFieldValueV1(callee, "view:"+packedField, field.TypeName, from.ValueID) {
		return fail("returned field is not the exact packed backing owner")
	}
	producer := collectionFieldFunctionV1(prog, birth.CallTarget)
	producerSig := checked.FuncSigs[birth.CallTarget]
	if producer == nil || producer.Module != callee.Module ||
		!collectionFieldClosedFrameV1(producer, producerSig) ||
		producerSig.ReturnType != field.TypeName || !collectionFieldConcreteRefV1(
		producerSig.ReturnReleaseDescriptor, backing,
	) || !collectionFieldConcreteRefV1(producer.Summary.ReturnReleaseDescriptor, backing) {
		return fail("backing does not come from its exact direct collection producer")
	}
	count, err := verifyCollectionFieldProducerV1(checked, prog, producer, contract)
	if err != nil {
		return fail(err.Error())
	}
	if len(caller.Ops) != 3 || len(caller.ReleaseBindings) != 1 || len(caller.CleanupPlan) != 1 {
		return fail("caller must adopt exactly once with exactly one exit cleanup")
	}
	call, read, terminal := caller.Ops[0], caller.Ops[1], caller.Ops[2]
	to := caller.ReleaseBindings[0]
	toToken, ok := collectionFieldTokenV1(to, backing, field.TypeName)
	if !ok || !collectionFieldDirectBirthV1(call, to, 1) || call.CallTarget != callee.Name ||
		len(call.Outputs) != 2 || len(read.Inputs) != 2 || read.Kind != OpIndexLoad ||
		len(read.ReleaseUses) != 0 || len(read.Outputs) != 0 ||
		len(terminal.ReleaseUses) != 0 || terminal.Kind != OpReturn {
		return fail("caller does not adopt and observe the exact direct result")
	}
	root, ok := strings.CutPrefix(call.Outputs[0], "local:")
	fieldPath := root + "." + field.Name
	index, indexErr := strconv.ParseInt(read.Inputs[1], 10, 64)
	cleanup := caller.CleanupPlan[0]
	if !ok || !collectionFieldLocalNameV1(root) ||
		!collectionFieldValueV1(caller, call.Outputs[0], calleeSig.ReturnType, "") ||
		to.ValueID != "local:"+fieldPath ||
		!collectionFieldValueV1(caller, to.ValueID, field.TypeName, fieldPath) ||
		read.Inputs[0] != fieldPath || indexErr != nil || index < 0 || index >= count ||
		cleanup.Kind != cleanupKindOwnedValue || cleanup.OwnerPath != fieldPath ||
		cleanup.ReleaseBindingID != to.ID || cleanup.ReleaseDescriptorID != backing ||
		cleanup.Source != "return@"+terminal.Source || len(cleanup.GuardIDs) != 0 ||
		cleanup.Order != 0 || cleanup.Block != "" || cleanup.AfterOp != "" {
		return fail("caller cleanup does not close the adopted field at its one exit")
	}
	for _, fn := range prog.Funcs {
		for _, op := range fn.Ops {
			if op.Kind == OpCall && op.CallTarget == callee.Name &&
				(fn.Name != caller.Name || op.ID != call.ID) {
				return fail("another call to the aggregate producer")
			}
		}
	}
	abi, err := physicalabi.DeriveLinuxX64FunctionV3WithReleaseDescriptors(
		callee.Name, calleeSig, checked.Types, prog.ReleaseDescriptorPool.Descriptors,
	)
	if err != nil || abi == nil || abi.ResultValueSlots != field.SlotCount ||
		len(abi.ResultSlots) != field.SlotCount+1 || abi.LogicalDigest != call.LogicalCallABIDigest {
		return fail("missing exact Linux x64 result slots")
	}
	for index := range field.SlotCount {
		slot := abi.ResultSlots[index]
		if slot.Kind != callabi.LinuxX64SlotResultValueV2 || slot.Slot != field.Offset+index {
			return fail("returned header is not in the field's ABI slots")
		}
	}
	token := abi.ResultSlots[field.SlotCount]
	if token.Kind != callabi.LinuxX64SlotResultTokenV2 || token.Token == nil ||
		token.Token.Kind != callabi.OwnerTokenLaneAuthorityV1 || token.Token.LeafPath != field.Name {
		return fail("returned owner is not in the field's ABI token slot")
	}
	if err := VerifyProgram(prog); err != nil {
		return fail(err.Error())
	}
	return collectionFieldResultProofV1{
		field: field.Name, resultValue: call.Outputs[0],
		backingDescriptor: backing, elementDescriptor: contract.ElementDescriptorID,
		calleeBinding: from.ID, calleeReturn: exit.ID, calleeToken: fromToken,
		callerBinding: to.ID, callerCall: call.ID, callerToken: toToken, callerReturn: terminal.ID,
		valueSlot: field.Offset, tokenSlot: token.Slot, layout: contract.ElementLayout,
	}, nil
}

func verifyCollectionFieldProducerV1(
	checked *semantics.CheckedProgram, prog *Program, fn *Function,
	contract semantics.CollectionFieldResultContractV1,
) (int64, error) {
	fail := func(message string) (int64, error) { return 0, fmt.Errorf("%s", message) }
	if len(fn.Ops) < 4 || len(fn.CleanupPlan) != 0 {
		return fail("producer must initialize every element and transfer its backing")
	}
	makeOp, ret := fn.Ops[0], fn.Ops[len(fn.Ops)-1]
	backing := collectionFieldBindingV1(fn, makeOp, ReleaseUseProduce)
	if backing == nil || makeOp.Kind != OpAllocIntent ||
		backing.DescriptorID != contract.BackingDescriptorID ||
		backing.TypeName != contract.Field.TypeName || len(makeOp.Outputs) != 1 ||
		makeOp.Outputs[0] != backing.ValueID || !collectionFieldAllocationV1(*backing) ||
		ret.Kind != OpReturn ||
		!collectionFieldUseV1(ret, ReleaseUseTransfer, *backing) ||
		!equalStrings(ret.Inputs, []string{releaseDataflowValuePathV1(backing.ValueID)}) {
		return fail("producer does not transfer the initialized backing")
	}
	value := slices.IndexFunc(fn.Values, func(v Value) bool { return v.ID == backing.ValueID })
	if value < 0 {
		return fail("producer backing allocation is missing")
	}
	intent := fn.Values[value].Alloc
	elementType := contract.ElementLayout.OwnedLeaves[0].TypeName
	if intent == nil || intent.Builtin != "core.collection_new" || !intent.LengthConstKnown ||
		intent.LengthConst <= 0 || intent.LengthConst != int64((len(fn.Ops)-2)/2) ||
		(len(fn.Ops)-2)%2 != 0 || len(fn.ReleaseBindings) != int(intent.LengthConst)+1 ||
		intent.ElementType != elementType || intent.ElementSize != int(contract.ElementLayout.Stride) {
		return fail("producer backing length or element layout is not exact")
	}
	seen := make(map[int64]bool)
	for pos := 1; pos < len(fn.Ops)-1; pos += 2 {
		born, store := fn.Ops[pos], fn.Ops[pos+1]
		element := collectionFieldBindingV1(fn, born, ReleaseUseProduce)
		if element == nil || element.TypeName != elementType ||
			element.DescriptorID != contract.ElementDescriptorID ||
			len(born.Outputs) != 1 || born.Outputs[0] != element.ValueID ||
			store.Kind != OpIndexStore || len(store.Inputs) != 3 || len(store.Outputs) != 0 ||
			store.Note != fmt.Sprintf("collection_put stride:%d leaves:1", contract.ElementLayout.Stride) ||
			!collectionFieldUseV1(store, ReleaseUseTransfer, *element) ||
			store.Inputs[0] != releaseDataflowValuePathV1(backing.ValueID) ||
			store.Inputs[2] != element.ValueID {
			return fail("element store does not take exactly one freshly produced owner")
		}
		switch born.Kind {
		case OpAllocIntent:
			if !collectionFieldAllocationV1(*element) {
				return fail("element allocation lacks its original authority")
			}
		case OpCall:
			source := collectionFieldFunctionV1(prog, born.CallTarget)
			sig := checked.FuncSigs[born.CallTarget]
			if source == nil || source.Module != fn.Module || !collectionFieldLocalSignatureV1(sig) ||
				!collectionFieldDirectBirthV1(born, *element, 0) ||
				sig.ReturnType != elementType ||
				!collectionFieldConcreteRefV1(sig.ReturnReleaseDescriptor, element.DescriptorID) ||
				!collectionFieldElementTransferV1(source, sig, *element) {
				return fail("element is not from its direct owned allocation producer")
			}
		default:
			return fail("element birth is neither an allocation nor a direct call")
		}
		index, err := strconv.ParseInt(store.Inputs[1], 10, 64)
		if err != nil || index < 0 || index >= intent.LengthConst || seen[index] {
			return fail("producer has a missing, repeated or foreign element index")
		}
		seen[index] = true
	}
	return intent.LengthConst, nil
}

func collectionFieldElementTransferV1(
	fn *Function, sig semantics.FuncSig, element ReleaseBindingV1,
) bool {
	expected, err := FunctionSummaryFromFuncSig(fn.Name, sig)
	if err != nil || !reflect.DeepEqual(fn.Summary, expected) || fn.ReleaseUnsupported != nil ||
		len(fn.ReleaseBindings) != 1 || len(fn.CleanupPlan) != 0 || len(fn.Ops) == 0 {
		return false
	}
	binding := fn.ReleaseBindings[0]
	birth, ret := fn.Ops[0], fn.Ops[len(fn.Ops)-1]
	return binding.DescriptorID == element.DescriptorID && binding.TypeName == element.TypeName &&
		collectionFieldAllocationV1(binding) && birth.Kind == OpAllocIntent &&
		collectionFieldUseV1(birth, ReleaseUseProduce, binding) &&
		ret.Kind == OpReturn && collectionFieldUseV1(ret, ReleaseUseTransfer, binding) &&
		equalStrings(ret.Inputs, []string{releaseDataflowValuePathV1(binding.ValueID)})
}

func collectionFieldAllocationV1(binding ReleaseBindingV1) bool {
	return len(binding.Tokens) == 1 && len(binding.DropFlags) == 0 &&
		binding.Tokens[0].Allocation.Kind == releasecontract.ReleaseAllocationIntent &&
		binding.Tokens[0].Allocation.AllocationValueID == binding.ValueID
}

func collectionFieldFunctionV1(prog *Program, name string) *Function {
	for index := range prog.Funcs {
		if prog.Funcs[index].Name == name {
			return &prog.Funcs[index]
		}
	}
	return nil
}

func collectionFieldLocalSignatureV1(sig semantics.FuncSig) bool {
	return sig.ReleaseContractLocal && !sig.Async && !sig.Generic && sig.ThrowsType == "" &&
		sig.ReturnOwnership != "borrow" && len(sig.ParamTypes) == 0 &&
		sig.ReleaseLifecycleUnsupported == ""
}

func collectionFieldClosedFrameV1(fn *Function, sig semantics.FuncSig) bool {
	return collectionFieldLocalSignatureV1(sig) && fn.Summary != nil &&
		fn.ReleaseUnsupported == nil && !fn.Summary.TouchesMutableGlobals &&
		releaseLifecycleIsStraightLine(*fn)
}

func collectionFieldConcreteRefV1(ref *ReleaseDescriptorRefV1, id string) bool {
	return ref != nil && ref.Kind == releasecontract.DescriptorRefConcrete &&
		ref.TypeParamIndex == nil && ref.DescriptorID == id
}

func collectionFieldDirectBirthV1(op Operation, binding ReleaseBindingV1, ordinal int) bool {
	return op.Kind == OpCall && op.CallDispatch == CallDispatchDirect &&
		len(op.Inputs) == 0 && ordinal < len(op.Outputs) && op.Outputs[ordinal] == binding.ValueID &&
		binding.BirthID == fmt.Sprintf("%s:output:%d", op.ID, ordinal) &&
		collectionFieldUseV1(op, ReleaseUseProduce, binding)
}

func collectionFieldUseV1(op Operation, role ReleaseUseRole, binding ReleaseBindingV1) bool {
	return len(op.ReleaseUses) == 1 && op.ReleaseUses[0].Role == role &&
		op.ReleaseUses[0].BindingID == binding.ID &&
		op.ReleaseUses[0].DescriptorID == binding.DescriptorID && len(op.ReleaseUses[0].GuardIDs) == 0
}

func collectionFieldBindingV1(
	fn *Function, op Operation, role ReleaseUseRole,
) *ReleaseBindingV1 {
	for index := range fn.ReleaseBindings {
		if collectionFieldUseV1(op, role, fn.ReleaseBindings[index]) {
			return &fn.ReleaseBindings[index]
		}
	}
	return nil
}

func collectionFieldTokenV1(binding ReleaseBindingV1, descriptor, typ string) (string, bool) {
	if binding.DescriptorID != descriptor || binding.TypeName != typ ||
		len(binding.Tokens) != 1 || len(binding.DropFlags) != 0 {
		return "", false
	}
	token := binding.Tokens[0]
	return token.TokenValueID, token.TokenValueID != "" && token.LeafPath == "" &&
		token.TokenOrdinal == 0 && token.Allocation.Kind == releasecontract.ReleaseAllocationInherited
}

func collectionFieldValueV1(fn *Function, id, typ, owner string) bool {
	return slices.ContainsFunc(fn.Values, func(v Value) bool {
		return v.ID == id && v.Type == typ && (owner == "" || v.Lifetime.Owner == owner)
	})
}

func collectionFieldLocalNameV1(name string) bool {
	return name != "" && !strings.ContainsAny(name, ".:$@ /\\\t\n")
}
