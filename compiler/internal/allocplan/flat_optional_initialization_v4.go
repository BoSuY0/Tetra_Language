package allocplan

import (
	"errors"
	"slices"
	"strconv"
	"strings"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/physicalabi"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

func flatOptionalInitializationSourceV4(
	checked *semantics.CheckedFunc, frames map[string]*semantics.CheckedFunc,
	program *semantics.CheckedProgram, fn plir.Function, shape semantics.NominalOptionalCollectionV4,
) (flatOptionalCaptureV4, bool, error) {
	root, ret := shape.Root.Name, shape.Return
	rootType, element := shape.CollectionType, shape.OptionalType
	makeCall := shape.Root.Value.(*frontend.CallExpr)
	length, _ := flatOptionalConstV4(makeCall.Args[0])
	tail, _ := flatOptionalConstV4(ret.Value.(*frontend.BinaryExpr).Right)
	if makeCall.Name != "core.collection_new" || checked.ParamSlots != 0 ||
		checked.Locals[root].TypeName != rootType ||
		length <= 0 || len(shape.Initialization) == 0 ||
		int64(len(shape.Initialization)) > int64(length) {
		return flatOptionalCaptureV4{}, false, nil
	}
	abi, err := physicalabi.DeriveLinuxX64FunctionV3WithReleaseDescriptors(
		checked.Name, program.FuncSigs[checked.Name], program.Types, program.ReleaseDescriptors,
	)
	if err != nil || !flatOptionalMemoryOnlyABIV4(abi, 0, 1, 0) {
		return flatOptionalCaptureV4{}, false, nil
	}
	row := flatOptionalCaptureV4{
		function: fn.Name, callerABI: abi.LogicalDigest, callerPhysicalABI: abi.Digest,
		length: length, result: length - tail, leafPath: "value/" + shape.Member,
		locals: FlatOptionalCaptureLocalsV4{Function: fn.Name},
	}
	disagree := errors.New("checked initialization disagrees with verified release capture")
	info := program.Types[rootType]
	if !row.bindLayoutV4(info, element, true) {
		return row, false, disagree
	}
	row.leafDescriptor, err = semantics.OwnedAllocationDescriptorIDV1("[]u8")
	if err != nil {
		return row, false, err
	}
	descriptors := make(map[string]releasecontract.ReleaseDescriptorV1)
	for _, descriptor := range program.ReleaseDescriptors {
		descriptors[descriptor.ID] = descriptor
	}
	slotDescriptor, err := semantics.CollectionOptionalReleaseDescriptorV4(
		info.CollectionElement, program.Types, descriptors,
	)
	if err != nil {
		return row, false, err
	}
	ops := fn.Ops
	if len(ops) < 4 || len(fn.Blocks) != 1 || len(fn.CleanupPlan) != 1 ||
		fn.Summary == nil || fn.Summary.ContractDigest != abi.LogicalFunctionContractDigest {
		return row, false, disagree
	}
	block := fn.Blocks[0]
	if !block.Entry || !block.Exit || len(block.Ops) != len(ops) || len(block.Succs) != 0 {
		return row, false, disagree
	}
	for i, op := range ops {
		if op.ID != block.Ops[i] || op.Block != block.ID {
			return row, false, disagree
		}
	}
	byID := make(map[string]plir.ReleaseBindingV1, len(fn.ReleaseBindings))
	for _, binding := range fn.ReleaseBindings {
		byID[binding.ID] = binding
	}
	seenTokens := make(map[string]bool, len(byID))
	bind := func(use plir.ReleaseUseV1, descriptor, typ string) (plir.ReleaseBindingV1, bool) {
		binding := byID[use.BindingID]
		if use.Role != plir.ReleaseUseProduce || use.DescriptorID != descriptor ||
			binding.TypeName != typ || binding.DescriptorID != descriptor ||
			len(binding.Tokens) != 1 || len(binding.DropFlags) != 0 {
			return binding, false
		}
		token := binding.Tokens[0].TokenValueID
		if token == "" || seenTokens[token] {
			return binding, false
		}
		seenTokens[token] = true
		row.locals.Bindings = append(row.locals.Bindings, binding.ID)
		return binding, true
	}
	makeOp, returnOp := ops[0], ops[len(ops)-1]
	if makeOp.Kind != plir.OpAllocIntent || makeOp.Source != frontend.FormatPos(makeCall.At) ||
		len(makeOp.ReleaseUses) != 1 || returnOp.Kind != plir.OpReturn ||
		returnOp.Source != frontend.FormatPos(ret.At) || len(returnOp.ReleaseUses) != 0 {
		return row, false, disagree
	}
	backingDescriptor, err := semantics.OwnedAllocationDescriptorIDV1(rootType)
	if err != nil {
		return row, false, err
	}
	backing, ok := bind(makeOp.ReleaseUses[0], backingDescriptor, rootType)
	cleanup := fn.CleanupPlan[0]
	if !ok || backing.ValueID != "alloc_intent:"+root ||
		backing.Tokens[0].Allocation.Kind != releasecontract.ReleaseAllocationIntent ||
		backing.Tokens[0].Allocation.AllocationValueID != backing.ValueID ||
		cleanup.OwnerPath != root || cleanup.ReleaseBindingID != backing.ID ||
		cleanup.ReleaseDescriptorID != backing.DescriptorID ||
		cleanup.Source != "return@"+returnOp.Source {
		return row, false, disagree
	}
	row.steps = make([]flatOptionalStepV4, 0, len(shape.Initialization))
	at := 1
	for _, site := range shape.Initialization {
		step := flatOptionalStepV4{slot: site.Index, memberAt: -1}
		name := site.Local.Name
		absent := site.Producer == nil
		var member plir.ReleaseBindingV1
		if checked.Locals[name].TypeName != element {
			return row, false, disagree
		}
		if !absent {
			producer, contract, proven := flatOptionalProducerSourceV4(
				site.Producer, checked, frames, program, true,
			)
			if !proven {
				return row, false, nil
			}
			if at+5 > len(ops)-1 {
				return row, false, disagree
			}
			call := ops[at]
			if call.Kind != plir.OpCall || call.CallDispatch != plir.CallDispatchDirect ||
				call.Source != frontend.FormatPos(site.Producer.At) || call.CallTarget != producer.callee ||
				len(call.Inputs) != 0 || len(call.ReleaseUses) != 1 ||
				call.CallContractDigest != contract || call.LogicalCallABIDigest != producer.abi ||
				ops[at+1].Kind != plir.OpAggregate || ops[at+2].Kind != plir.OpAggregate ||
				len(ops[at+1].ReleaseUses) != 0 || len(ops[at+2].ReleaseUses) != 0 {
				return row, false, disagree
			}
			step.producer, step.callAt, step.memberAt = producer, at, len(row.locals.Bindings)
			member, ok = bind(call.ReleaseUses[0], row.leafDescriptor, "[]u8")
			if !ok || member.Tokens[0].Allocation.Kind != releasecontract.ReleaseAllocationInherited {
				return row, false, disagree
			}
			at += 3
		}
		if at+2 > len(ops)-1 {
			return row, false, disagree
		}
		step.birthAt, step.guardedAt = at, len(row.locals.Bindings)
		birth, put := ops[at], ops[at+1]
		bound, empty, marked := plir.OptionalRootSlotOperationV2(birth)
		fact := put.CollectionElementStoreV2
		if !marked || empty != absent || bound != name ||
			birth.Source != frontend.FormatPos(site.Local.At) ||
			plir.OptionalRootInitialNominalMemberV4(birth) == absent ||
			put.Kind != plir.OpIndexStore || put.Source != frontend.FormatPos(site.Put.At) ||
			fact == nil || fact.RetirementV4 != nil || fact.IslandV12 || fact.LeaflessV15 ||
			fact.CollectionType != rootType || fact.DescriptorID != backingDescriptor ||
			fact.Stride != 48 || !slices.Equal(fact.LeafDescriptorIDs, []string{slotDescriptor}) ||
			len(put.Inputs) != 3 || put.Inputs[0] != root ||
			put.Inputs[1] != strconv.Itoa(int(site.Index)) ||
			strings.TrimPrefix(put.Inputs[2], "local:") != name || len(put.ReleaseUses) != 1 {
			return row, false, disagree
		}
		uses := birth.ReleaseUses
		if !absent {
			if len(uses) != 2 || uses[0].Role != plir.ReleaseUseTransfer ||
				uses[0].BindingID != member.ID || uses[0].DescriptorID != member.DescriptorID {
				return row, false, disagree
			}
			uses = uses[1:]
		}
		if len(uses) != 1 {
			return row, false, disagree
		}
		guarded, ok := bind(uses[0], slotDescriptor, element)
		use := put.ReleaseUses[0]
		if !ok || guarded.ValueID != "local:"+name || guarded.Tokens[0].LeafPath != row.leafPath ||
			guarded.Tokens[0].Allocation.Kind != releasecontract.ReleaseAllocationInherited ||
			use.Role != plir.ReleaseUseTransfer ||
			use.BindingID != guarded.ID || use.DescriptorID != guarded.DescriptorID {
			return row, false, disagree
		}
		row.steps = append(row.steps, step)
		at += 2
	}
	if at != len(ops)-1 || len(row.locals.Bindings) != len(fn.ReleaseBindings) {
		return row, false, disagree
	}
	return row, true, nil
}
