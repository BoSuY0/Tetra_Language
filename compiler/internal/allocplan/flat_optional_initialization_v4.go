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
	params := 0
	if shape.TakeChoice != nil || shape.Observation != nil && shape.Observation.Choice != nil {
		params = 1
	}
	firstWrites := len(shape.Initialization)
	if shape.Refill != nil {
		firstWrites--
	}
	if makeCall.Name != "core.collection_new" || checked.ParamSlots != params ||
		checked.Locals[root].TypeName != rootType ||
		length <= 0 || firstWrites < 1 || int64(firstWrites) > int64(length) {
		return flatOptionalCaptureV4{}, false, nil
	}
	sig := program.FuncSigs[checked.Name]
	abi, err := physicalabi.DeriveLinuxX64FunctionV3WithReleaseDescriptors(
		checked.Name, sig, program.Types, program.ReleaseDescriptors,
	)
	if err != nil || !flatOptionalMemoryOnlyABIV4(abi, params, 1, 0) ||
		params == 1 && !flatOptionalBoolParamABIV4(sig, abi) {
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
	cleanups := 1
	if shape.Take != nil {
		cleanups++
	}
	if len(ops) < 4 || len(fn.CleanupPlan) != cleanups ||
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
	cleanup := fn.CleanupPlan[cleanups-1]
	if !ok || backing.ValueID != "alloc_intent:"+root ||
		backing.Tokens[0].Allocation.Kind != releasecontract.ReleaseAllocationIntent ||
		backing.Tokens[0].Allocation.AllocationValueID != backing.ValueID ||
		cleanup.OwnerPath != root || cleanup.ReleaseBindingID != backing.ID ||
		cleanup.ReleaseDescriptorID != backing.DescriptorID ||
		cleanup.Source != "return@"+returnOp.Source {
		return row, false, disagree
	}
	row.steps = make([]flatOptionalStepV4, 0, len(shape.Initialization))
	at, takeAt, choiceAt := 1, -1, -1
	advanceTake := func() bool {
		if choice := shape.TakeChoice; choice != nil {
			if !flatOptionalReadChoicePLIRV4(checked, fn, choice, at) {
				return false
			}
			choiceAt, at = at, at+4
		}
		takeAt, at = at, at+1
		return takeAt < len(ops)
	}
	for i, site := range shape.Initialization {
		refill := shape.Refill != nil && i == firstWrites
		if refill && !advanceTake() {
			return row, false, disagree
		}
		putIndex := strconv.Itoa(int(site.Index))
		if refill && shape.TakeChoice != nil {
			putIndex = shape.TakeIndex.Name
		}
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
			(fact.RefillV4 != nil) != refill ||
			fact.CollectionType != rootType || fact.DescriptorID != backingDescriptor ||
			fact.Stride != 48 || !slices.Equal(fact.LeafDescriptorIDs, []string{slotDescriptor}) ||
			len(put.Inputs) != 3 || put.Inputs[0] != root ||
			put.Inputs[1] != putIndex ||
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
		if refill && (absent || !row.bindRefillV4(fact.RefillV4, ops[takeAt].ID, member, guarded)) {
			return row, false, disagree
		}
		row.steps = append(row.steps, step)
		at += 2
	}
	if take := shape.Take; take != nil {
		if takeAt < 0 && !advanceTake() {
			return row, false, disagree
		}
		tail := 1
		if shape.TakenObservation != nil {
			tail += 3
		}
		if len(ops) != at+tail {
			return row, false, disagree
		}
		op, cleanup := ops[takeAt], fn.CleanupPlan[0]
		read := take.Value.(*frontend.IndexExpr)
		fact := op.CollectionOptionalMoveOutV4
		if fact == nil || op.Source != frontend.FormatPos(read.At) ||
			len(op.ReleaseUses) != 1 || fact.BackingBindingID != backing.ID ||
			fact.BackingTokenID != backing.Tokens[0].TokenValueID ||
			fact.MemberDescriptor != row.leafDescriptor || fact.LeafPath != row.leafPath {
			return row, false, disagree
		}
		taken, ok := bind(op.ReleaseUses[0], slotDescriptor, element)
		if !ok || taken.ID != fact.TakenBindingID ||
			taken.ValueID != "local:"+take.Name ||
			taken.Tokens[0].TokenValueID != fact.TakenTokenID ||
			cleanup.OwnerPath != take.Name || cleanup.ReleaseBindingID != taken.ID ||
			cleanup.ReleaseDescriptorID != slotDescriptor || cleanup.Source != "return@"+returnOp.Source {
			return row, false, disagree
		}
		row.takeSite = flatOptionalTakeSiteV4{id: op.ID, source: op.Source, takenBindingID: taken.ID}
		initial := fact.InitialAlternative()
		alternatives := []plir.CollectionOptionalTakeAlternativeV4{initial}
		if choice := shape.TakeChoice; choice != nil {
			frozen := checked.Locals[shape.TakeIndex.Name]
			snapshot := ops[choiceAt+3]
			if fact.Choice.GuardID != ops[choiceAt+1].ID || fact.Choice.IndexID != snapshot.ID ||
				frozen.Mutable || frozen.TypeName != "i32" || frozen.SlotCount != 1 ||
				snapshot.Source != frontend.FormatPos(shape.TakeIndex.At) ||
				!slices.Equal(snapshot.Outputs, []string{shape.TakeIndex.Name}) {
				return row, false, disagree
			}
			row.takeSite.choiceGuard = frontend.FormatPos(choice.Guard.At)
			alternatives = fact.Choice.Alternatives[:]
			if !slices.Contains(alternatives, initial) {
				return row, false, disagree
			}
		} else if fact.Choice.GuardID != "" {
			return row, false, disagree
		}
		for i, alternative := range alternatives {
			stepAt := slices.IndexFunc(row.steps[:firstWrites], func(step flatOptionalStepV4) bool {
				return ops[step.birthAt+1].ID == alternative.PutID && step.slot == alternative.Slot
			})
			if stepAt < 0 {
				return row, false, disagree
			}
			step := row.steps[stepAt]
			resident := byID[row.locals.Bindings[step.guardedAt]]
			if alternative.ResidentBindingID != resident.ID ||
				alternative.ResidentTokenID != resident.Tokens[0].TokenValueID {
				return row, false, disagree
			}
			if step.memberAt < 0 {
				if alternative == initial || alternative.MemberBindingID != "" ||
					alternative.MemberTokenID != "" {
					return row, false, disagree
				}
			} else {
				member := byID[row.locals.Bindings[step.memberAt]]
				if alternative.MemberBindingID != member.ID ||
					alternative.MemberTokenID != member.Tokens[0].TokenValueID {
					return row, false, disagree
				}
			}
			target := flatOptionalReadTargetV4{index: alternative.Slot, step: stepAt}
			if choice := shape.TakeChoice; choice != nil {
				if alternative.Slot != choice.Slots[i] {
					return row, false, disagree
				}
				source := choice.Local.Value.Pos()
				if i == 0 {
					source = choice.Assign.Value.Pos()
				}
				target.source = frontend.FormatPos(source)
			}
			row.takeSite.targets[i] = target
		}
		if !row.bindTakenObservationV4(checked, shape, ops[at:at+tail-1], *fact) {
			return row, false, disagree
		}
	}
	if len(row.locals.Bindings) != len(fn.ReleaseBindings) {
		return row, false, disagree
	}
	if observation := shape.Observation; observation != nil {
		choice := observation.Choice
		expectedBlocks := 3
		indices := []int32{observation.Index}
		if choice != nil {
			expectedBlocks = 5
			indices = choice.Slots[:]
		}
		var steps [2]int
		for i, index := range indices {
			steps[i] = slices.IndexFunc(row.steps, func(step flatOptionalStepV4) bool {
				return step.slot == index
			})
			if steps[i] < 0 {
				return row, false, disagree
			}
		}
		if len(fn.Blocks) != expectedBlocks {
			return row, false, disagree
		}
		entry := fn.Blocks[0]
		if choice != nil {
			if !flatOptionalReadChoicePLIRV4(checked, fn, choice, at) {
				return row, false, errors.New("checked nominal index choice disagrees with verified join")
			}
			entry, at = fn.Blocks[2], at+3
		}
		if !flatOptionalObservationPLIRV4(checked, fn, shape, backing, entry, at) {
			return row, false, errors.New("checked nominal observation disagrees with verified read")
		}
		row.bindObservationV4(observation, steps[0])
		if choice != nil {
			row.read.choiceGuard = frontend.FormatPos(choice.Guard.At)
			row.read.targets[0].source = frontend.FormatPos(choice.Assign.Value.Pos())
			row.read.targets[1] = flatOptionalReadTargetV4{
				source: frontend.FormatPos(choice.Local.Value.Pos()),
				index:  choice.Slots[1], step: steps[1],
			}
		}
	} else if shape.TakenObservation == nil {
		if at != len(ops)-1 || len(fn.Blocks) != 1 {
			return row, false, disagree
		}
		block := fn.Blocks[0]
		if !block.Entry || !block.Exit || len(block.Succs) != 0 ||
			!flatOptionalBlockOpsV4(block, ops) {
			return row, false, disagree
		}
		if shape.Take != nil {
			result, literal := flatOptionalConstV4(ret.Value)
			if !literal || !slices.Equal(returnOp.Inputs, []string{strconv.Itoa(int(result))}) {
				return row, false, disagree
			}
			row.result = result
		} else {
			tail, _ := flatOptionalConstV4(ret.Value.(*frontend.BinaryExpr).Right)
			row.result = length - tail
		}
	}
	return row, true, nil
}

func (row *flatOptionalCaptureV4) bindRefillV4(
	ref *plir.CollectionOptionalRefillV4, takeID string, member, resident plir.ReleaseBindingV1,
) bool {
	if ref == nil || ref.TakeID != takeID || ref.MemberBindingID != member.ID ||
		ref.ResidentBindingID != resident.ID || len(member.Tokens) != 1 || len(resident.Tokens) != 1 ||
		ref.MemberTokenID != member.Tokens[0].TokenValueID ||
		ref.ResidentTokenID != resident.Tokens[0].TokenValueID {
		return false
	}
	row.refill = *ref
	return true
}

func (row *flatOptionalCaptureV4) bindConditionalRefillV4(
	checked *semantics.CheckedFunc, frames map[string]*semantics.CheckedFunc,
	program *semantics.CheckedProgram, site semantics.NominalOptionalInitializationV4,
	ops []plir.Operation, at int, byID map[string]plir.ReleaseBindingV1,
) bool {
	producer, contract, ok := flatOptionalProducerSourceV4(
		site.Producer, checked, frames, program, true,
	)
	take, call, birth, put := ops[at-1], ops[at], ops[at+3], ops[at+4]
	fact := put.CollectionElementStoreV2
	name, absent, marked := plir.OptionalRootSlotOperationV2(birth)
	if !ok || call.Kind != plir.OpCall || call.CallDispatch != plir.CallDispatchDirect ||
		call.CallTarget != producer.callee || call.Source != frontend.FormatPos(site.Producer.At) ||
		call.CallContractDigest != contract || call.LogicalCallABIDigest != producer.abi ||
		len(call.ReleaseUses) != 1 || call.ReleaseUses[0].Role != plir.ReleaseUseProduce ||
		!marked || absent || name != site.Local.Name ||
		birth.Source != frontend.FormatPos(site.Local.At) ||
		len(birth.ReleaseUses) != 2 || birth.ReleaseUses[1].Role != plir.ReleaseUseProduce ||
		put.Source != frontend.FormatPos(site.Put.At) || fact == nil ||
		site.Index != row.takeSite.targets[0].index {
		return false
	}
	member, resident := byID[call.ReleaseUses[0].BindingID], byID[birth.ReleaseUses[1].BindingID]
	if member.DescriptorID != row.leafDescriptor || member.ID == resident.ID ||
		slices.Contains(row.locals.Bindings, member.ID) ||
		slices.Contains(row.locals.Bindings, resident.ID) ||
		!row.bindRefillV4(fact.RefillV4, take.ID, member, resident) {
		return false
	}
	row.steps = append(row.steps, flatOptionalStepV4{
		slot: site.Index, callAt: at, birthAt: at + 3, producer: producer,
		memberAt: len(row.locals.Bindings), guardedAt: len(row.locals.Bindings) + 1,
	})
	row.locals.Bindings = append(row.locals.Bindings, member.ID, resident.ID)
	return true
}

func (row *flatOptionalCaptureV4) bindTakenObservationV4(
	checked *semantics.CheckedFunc, shape semantics.NominalOptionalCollectionV4,
	ops []plir.Operation, fact plir.CollectionOptionalMoveOutV4,
) bool {
	obs := shape.TakenObservation
	if obs == nil {
		return fact.ObservationGuardID == "" && fact.ObservationProjectID == ""
	}
	init, guard, project := ops[0], ops[1], ops[2]
	binder := checked.Locals[obs.Guard.Name]
	if binder.TypeName+"?" != shape.OptionalType || binder.SlotCount != 2 ||
		binder.Mutable || checked.Locals[obs.Guard.ValueLocal].TypeName != shape.OptionalType ||
		checked.Locals[obs.Result.Name].TypeName != "i32" ||
		init.Source != frontend.FormatPos(obs.Result.At) ||
		!slices.Equal(init.Inputs, []string{strconv.Itoa(int(obs.Default))}) ||
		!slices.Equal(init.Outputs, []string{obs.Result.Name}) ||
		guard.Source != frontend.FormatPos(obs.Guard.At) ||
		!slices.Equal(guard.Outputs, []string{obs.Guard.Name}) ||
		guard.ID != fact.ObservationGuardID || project.ID != fact.ObservationProjectID ||
		project.Source != frontend.FormatPos(obs.Assign.At) {
		return false
	}
	row.takenGuard, row.takenProjection = guard.Source, frontend.FormatPos(obs.Projection.At)
	row.takenDefault, row.takenDefaultAt = obs.Default, frontend.FormatPos(obs.Result.Value.Pos())
	return true
}

func (row *flatOptionalCaptureV4) bindObservationV4(
	obs *semantics.NominalOptionalObservationV4, step int,
) {
	row.read = flatOptionalReadV4{
		source: frontend.FormatPos(obs.Read.At), guard: frontend.FormatPos(obs.Guard.At),
		defaultSource: frontend.FormatPos(obs.Result.Value.Pos()), defaultValue: obs.Default,
		targets: [2]flatOptionalReadTargetV4{{index: row.steps[step].slot, step: step}},
	}
}

func flatOptionalReadChoicePLIRV4(
	checked *semantics.CheckedFunc, fn plir.Function, choice *semantics.NominalOptionalReadChoiceV4,
	at int,
) bool {
	local := checked.Locals[choice.Local.Name]
	if len(fn.Ops) < at+3 || len(fn.Blocks) < 3 ||
		local.TypeName != "i32" || local.SlotCount != 1 || !local.Mutable ||
		len(checked.Decl.Params) != 1 || choice.Slots[0] == choice.Slots[1] {
		return false
	}
	init, guard, assign := fn.Ops[at], fn.Ops[at+1], fn.Ops[at+2]
	source := frontend.FormatPos(choice.Guard.At)
	matchAssignment := func(op plir.Operation, slot int32, pos frontend.Position) bool {
		return op.Kind == plir.OpAssign && op.Source == frontend.FormatPos(pos) &&
			slices.Equal(op.Inputs, []string{strconv.Itoa(int(slot))}) &&
			slices.Equal(op.Outputs, []string{choice.Local.Name}) && len(op.ReleaseUses) == 0
	}
	if !matchAssignment(init, choice.Slots[1], choice.Local.At) ||
		!matchAssignment(assign, choice.Slots[0], choice.Assign.At) ||
		guard.Kind != plir.OpGuard || guard.Source != source ||
		!slices.Equal(guard.Inputs, []string{checked.Decl.Params[0].Name}) ||
		len(guard.Outputs) != 0 || len(guard.ReleaseUses) != 0 {
		return false
	}
	entry, then, join := fn.Blocks[0], fn.Blocks[1], fn.Blocks[2]
	return entry.Entry && !entry.Exit && !then.Entry && !then.Exit && !join.Entry && !join.Exit &&
		then.Kind == "if_then" && join.Kind == "if_join" &&
		then.Source == source && join.Source == source &&
		slices.Equal(entry.Succs, []string{join.ID, then.ID}) &&
		slices.Equal(then.Succs, []string{join.ID}) &&
		flatOptionalBlockOpsV4(entry, fn.Ops[:at+2]) &&
		flatOptionalBlockOpsV4(then, fn.Ops[at+2:at+3])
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
	index := strconv.Itoa(int(obs.Index))
	if obs.Choice != nil {
		index = obs.Choice.Local.Name
	}
	fact := read.CollectionElementReadV2
	if init.Kind != plir.OpAssign || init.Source != frontend.FormatPos(obs.Result.At) ||
		!slices.Equal(init.Inputs, []string{strconv.Itoa(int(obs.Default))}) ||
		!slices.Equal(init.Outputs, result) || len(init.ReleaseUses) != 0 ||
		read.Kind != plir.OpIndexLoad || read.Source != frontend.FormatPos(obs.Read.At) ||
		fact == nil || fact.CollectionType != backing.TypeName ||
		fact.DescriptorID != backing.DescriptorID ||
		!slices.Equal(read.Inputs, []string{shape.Root.Name, index}) ||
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
	if shape.Branch != nil || obs.Choice != nil {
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
