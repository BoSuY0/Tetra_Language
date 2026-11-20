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
		length: length, leafPath: "value/" + shape.Member,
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
	if len(ops) < 4 || len(fn.CleanupPlan) != 1 ||
		fn.Summary == nil || fn.Summary.ContractDigest != abi.LogicalFunctionContractDigest {
		return row, false, disagree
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
	if len(row.locals.Bindings) != len(fn.ReleaseBindings) {
		return row, false, disagree
	}
	if observation := shape.Observation; observation != nil {
		step := slices.IndexFunc(row.steps, func(step flatOptionalStepV4) bool {
			return step.slot == observation.Index
		})
		if len(fn.Blocks) != 3 || step < 0 ||
			!flatOptionalObservationPLIRV4(checked, fn, shape, backing, fn.Blocks[0], at) {
			return row, false, errors.New("checked nominal observation disagrees with verified read")
		}
		row.bindObservationV4(observation, step)
	} else {
		if at != len(ops)-1 || len(fn.Blocks) != 1 {
			return row, false, disagree
		}
		block := fn.Blocks[0]
		if !block.Entry || !block.Exit || len(block.Succs) != 0 ||
			!flatOptionalBlockOpsV4(block, ops) {
			return row, false, disagree
		}
		tail, _ := flatOptionalConstV4(ret.Value.(*frontend.BinaryExpr).Right)
		row.result = length - tail
	}
	return row, true, nil
}

func (row *flatOptionalCaptureV4) bindObservationV4(
	obs *semantics.NominalOptionalObservationV4, step int,
) {
	row.read = flatOptionalReadV4{
		source: frontend.FormatPos(obs.Read.At), guard: frontend.FormatPos(obs.Guard.At),
		defaultSource: frontend.FormatPos(obs.Result.Value.Pos()), index: obs.Index,
		defaultValue: obs.Default, step: step,
	}
	row.result = row.steps[step].producer.size
}

func flatOptionalObservationPLIRV4(
	checked *semantics.CheckedFunc, fn plir.Function, shape semantics.NominalOptionalCollectionV4,
	backing plir.ReleaseBindingV1, entry plir.BasicBlock, at int,
) bool {
	obs := shape.Observation
	binder := checked.Locals[obs.Guard.Name]
	if len(fn.Ops) != at+5 ||
		checked.Locals[obs.Result.Name].TypeName != "i32" ||
		checked.Locals[obs.Guard.ValueLocal].TypeName != shape.OptionalType ||
		binder.TypeName+"?" != shape.OptionalType || binder.SlotCount != 2 || binder.Mutable {
		return false
	}
	init, read, guard := fn.Ops[at], fn.Ops[at+1], fn.Ops[at+2]
	project, ret := fn.Ops[at+3], fn.Ops[at+4]
	result := []string{obs.Result.Name}
	fact := read.CollectionElementReadV2
	if init.Kind != plir.OpAssign || init.Source != frontend.FormatPos(obs.Result.At) ||
		!slices.Equal(init.Inputs, []string{strconv.Itoa(int(obs.Default))}) ||
		!slices.Equal(init.Outputs, result) || len(init.ReleaseUses) != 0 ||
		read.Kind != plir.OpIndexLoad || read.Source != frontend.FormatPos(obs.Read.At) ||
		fact == nil || fact.CollectionType != backing.TypeName ||
		fact.DescriptorID != backing.DescriptorID ||
		!slices.Equal(read.Inputs, []string{shape.Root.Name, strconv.Itoa(int(obs.Index))}) ||
		len(read.Outputs) != 0 || len(read.ReleaseUses) != 0 ||
		guard.Kind != plir.OpGuard || guard.Source != frontend.FormatPos(obs.Guard.At) ||
		!slices.Equal(guard.Inputs, []string{""}) ||
		len(guard.Outputs) != 0 || len(guard.ReleaseUses) != 0 ||
		project.Kind != plir.OpAssign || project.Source != frontend.FormatPos(obs.Assign.At) ||
		!slices.Equal(project.Inputs, []string{obs.Guard.Name + "." + shape.Member + ".len"}) ||
		!slices.Equal(project.Outputs, result) || len(project.ReleaseUses) != 0 ||
		!slices.Equal(ret.Inputs, result) || len(ret.ReleaseUses) != 0 {
		return false
	}
	entryStart := 0
	if shape.Branch != nil {
		entryStart = at
	}
	then, join := fn.Blocks[len(fn.Blocks)-2], fn.Blocks[len(fn.Blocks)-1]
	return entry.Entry == (entryStart == 0) && !entry.Exit &&
		!then.Entry && !then.Exit && !join.Entry && join.Exit &&
		then.Kind == "if_let_then" && join.Kind == "if_let_join" &&
		then.Source == guard.Source && join.Source == guard.Source &&
		slices.Equal(entry.Succs, []string{join.ID, then.ID}) &&
		slices.Equal(then.Succs, []string{join.ID}) && len(join.Succs) == 0 &&
		flatOptionalBlockOpsV4(entry, fn.Ops[entryStart:at+3]) &&
		flatOptionalBlockOpsV4(then, fn.Ops[at+3:at+4]) &&
		flatOptionalBlockOpsV4(join, fn.Ops[at+4:])
}

func flatOptionalBlockOpsV4(block plir.BasicBlock, ops []plir.Operation) bool {
	if len(block.Ops) != len(ops) {
		return false
	}
	for i, op := range ops {
		if op.ID != block.Ops[i] || op.Block != block.ID {
			return false
		}
	}
	return true
}
