package allocplan

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"tetra_language/compiler/internal/callabi"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/physicalabi"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
	"tetra_language/compiler/internal/semantics/world"
)

var ErrFlatOptionalCaptureV4 = errors.New("flat optional collection capture")

type FlatOptionalCaptureLocalsV4 struct {
	Function string
	Bindings []string
	Backing  int
	Taken    int
	Tokens   []int
}

type flatOptionalProducerV4 struct {
	callee, abi, physicalABI string
	size                     int32
	allocate, handoff        ir.IRReleasePlanRefV1
	member, move             ir.IRReleasePlanRefV1
}

type flatOptionalActionV4 struct {
	ref         *ir.IRReleasePlanRefV1
	plan        *FunctionPlan
	id, binding string
	role        plir.ReleaseUseRole
	token       string
}

type flatOptionalActionKeyV4 struct {
	id, binding string
	role        plir.ReleaseUseRole
}

type flatOptionalStepV4 struct {
	slot                int32
	callAt, birthAt     int
	memberAt, guardedAt int
	producer            flatOptionalProducerV4
	birth, put          ir.IRReleasePlanRefV1
	transitions         [2]flatOptionalSlotTransitionV4
}

type flatOptionalReadV4 struct {
	source, guard, defaultSource, choiceGuard string
	defaultValue                              int32
	targets                                   [2]flatOptionalReadTargetV4
}

type flatOptionalReadTargetV4 struct {
	source string
	index  int32
	step   int
}

type flatOptionalTakeSiteV4 struct {
	id, source, takenBindingID, choiceGuard string
	targets                                 [2]flatOptionalReadTargetV4
}

type flatOptionalCaptureV4 struct {
	function          string
	callerABI         string
	callerPhysicalABI string
	conditional       bool
	retirement        plir.CollectionOptionalRetirementV4
	length            int32
	result            int32
	leafPath          string
	leafDescriptor    string
	steps             []flatOptionalStepV4
	read              flatOptionalReadV4
	takeSite          flatOptionalTakeSiteV4
	refill            plir.CollectionOptionalRefillV4
	takenGuard        string
	takenProjection   string
	takenDefaultAt    string
	takenDefault      int32
	take, takenDrop   ir.IRReleasePlanRefV1
	terminalSlots     [2]flatOptionalSlotsV4
	layout            ir.CollectionOptionalLeafV4
	make              ir.IRReleasePlanRefV1
	drop              ir.IRReleasePlanRefV1
	locals            FlatOptionalCaptureLocalsV4
	mapped            bool
}

func (p *Plan) FlatOptionalCaptureBindingsV4(function string) ([]string, bool) {
	for _, row := range p.flatOptionalCapturesV4 {
		if row.function == function {
			return slices.Clone(row.locals.Bindings), true
		}
	}
	return nil, false
}

func (p *Plan) HasFlatOptionalCapturesV4() bool {
	return p != nil && len(p.flatOptionalCapturesV4) != 0
}

func (p *Plan) BindFlatOptionalCapturesV4(checked *semantics.CheckedProgram, prog *plir.Program) error {
	if p == nil || checked == nil || prog == nil {
		return flatOptionalErrorV4("", "missing verified executable plan")
	}
	if !hasOptionalCaptureLayoutV4(checked.Types) {
		return nil
	}
	frames := make(map[string]*semantics.CheckedFunc, len(checked.Funcs))
	required := map[string]bool{}
	for i := range checked.Funcs {
		fn := &checked.Funcs[i]
		frames[fn.Name] = fn
		for _, local := range fn.Locals {
			if semantics.IsNominalOptionalCollectionV4(checked.Types[local.TypeName]) {
				required[fn.Name] = true
				break
			}
		}
	}
	verified := make(map[string]*plir.Function, len(prog.Funcs))
	plans := make(map[string]*FunctionPlan, len(p.Functions))
	for i := range p.Functions {
		plans[p.Functions[i].Name] = &p.Functions[i]
	}
	releases := map[*FunctionPlan]map[flatOptionalActionKeyV4]*ReleasePlanV1{}
	for i := range prog.Funcs {
		fn := &prog.Funcs[i]
		verified[fn.Name] = fn
	}
	for _, fn := range prog.Funcs {
		row, applicable, err := flatOptionalCaptureSourceV4(frames[fn.Name], frames, checked, fn)
		if err != nil {
			return flatOptionalErrorV4(fn.Name, err.Error())
		}
		if !applicable {
			continue
		}
		planned := plans[fn.Name]
		if planned == nil {
			return flatOptionalErrorV4(fn.Name, "missing function release plan")
		}
		cleanup := "cleanup:" + strconv.Itoa(fn.CleanupPlan[len(fn.CleanupPlan)-1].Order)
		bindings := row.locals.Bindings
		tokens := make(map[string]string, len(fn.ReleaseBindings))
		for _, binding := range fn.ReleaseBindings {
			if len(binding.Tokens) == 1 {
				tokens[binding.ID] = binding.Tokens[0].TokenValueID
			}
		}
		actions := []flatOptionalActionV4{
			{&row.make, planned, fn.Ops[0].ID, row.locals.Bindings[0], plir.ReleaseUseProduce, ""},
			{&row.drop, planned, cleanup, row.locals.Bindings[0], plir.ReleaseUseDrop, ""},
		}
		for i := range row.steps {
			step := &row.steps[i]
			site, id := step.birthAt, bindings[step.guardedAt]
			actions = append(actions,
				flatOptionalActionV4{&step.birth, planned, fn.Ops[site].ID, id, plir.ReleaseUseProduce, ""},
				flatOptionalActionV4{&step.put, planned, fn.Ops[site+1].ID,
					id, plir.ReleaseUseTransfer, tokens[id]},
			)
			member := &step.producer
			if member.callee == "" {
				continue
			}
			producer := verified[member.callee]
			producerPlan := plans[member.callee]
			allocation, valid := flatOptionalProducerAllocationV4(producer)
			if !valid || producerPlan == nil {
				return flatOptionalErrorV4(fn.Name, "missing fresh member return plan")
			}
			id = bindings[step.memberAt]
			actions = append(actions,
				flatOptionalActionV4{&member.allocate, producerPlan, producer.Ops[0].ID,
					allocation.ID, plir.ReleaseUseProduce, ""},
				flatOptionalActionV4{&member.handoff, producerPlan, producer.Ops[1].ID,
					allocation.ID, plir.ReleaseUseTransfer, ""},
				flatOptionalActionV4{&member.member, planned, fn.Ops[step.callAt].ID,
					id, plir.ReleaseUseProduce, tokens[id]},
				flatOptionalActionV4{&member.move, planned, fn.Ops[site].ID, id, plir.ReleaseUseTransfer, ""},
			)
		}
		if site := row.takeSite; site.id != "" {
			actions[1].token = tokens[bindings[0]]
			token := tokens[site.takenBindingID]
			actions = append(actions,
				flatOptionalActionV4{&row.take, planned, site.id,
					site.takenBindingID, plir.ReleaseUseProduce, token},
				flatOptionalActionV4{&row.takenDrop, planned,
					"cleanup:" + strconv.Itoa(fn.CleanupPlan[0].Order),
					site.takenBindingID, plir.ReleaseUseDrop, token},
			)
		}
		for _, action := range actions {
			index := releases[action.plan]
			if index == nil {
				index = make(map[flatOptionalActionKeyV4]*ReleasePlanV1, len(action.plan.Releases))
				for i := range action.plan.Releases {
					release := &action.plan.Releases[i]
					key := flatOptionalActionKeyV4{release.ActionID, release.BindingID, release.Role}
					if _, duplicate := index[key]; duplicate {
						index[key] = nil
					} else {
						index[key] = release
					}
				}
				releases[action.plan] = index
			}
			release, ok := index[flatOptionalActionKeyV4{action.id, action.binding, action.role}]
			if !ok || release == nil || release.ID == "" {
				return flatOptionalErrorV4(fn.Name, "missing planned action")
			}
			if action.token != "" &&
				(len(release.Tokens) != 1 || release.Tokens[0].TokenValueID != action.token) {
				return flatOptionalErrorV4(fn.Name, "planned capture lost its token chain")
			}
			*action.ref = release.IRRefV1()
		}
		for _, step := range row.steps {
			member := step.producer
			if member.callee != "" && (member.allocate.DescriptorID != member.member.DescriptorID ||
				member.allocate.DescriptorID == row.make.DescriptorID ||
				member.member.DescriptorID != row.leafDescriptor) {
				return flatOptionalErrorV4(fn.Name, "member and backing descriptors disagree")
			}
		}
		if !row.bindSlotTransitionsV4() {
			return flatOptionalErrorV4(fn.Name, "inconsistent planned slot transitions")
		}
		p.flatOptionalCapturesV4 = append(p.flatOptionalCapturesV4, row)
		if row.leafPath != "value" {
			delete(required, fn.Name)
		}
	}
	for _, fn := range checked.Funcs {
		if required[fn.Name] {
			return flatOptionalErrorV4(fn.Name, "nominal collection requires its executable capture")
		}
	}
	return nil
}

func hasOptionalCaptureLayoutV4(types map[string]*semantics.TypeInfo) bool {
	info := types["[]([]u8?)"]
	if info != nil && info.CollectionElement != nil && info.CollectionElement.OptionalV4 != nil {
		return true
	}
	for _, info := range types {
		if semantics.IsNominalOptionalCollectionV4(info) {
			return true
		}
	}
	return false
}

func (row flatOptionalCaptureV4) operationOffsets() (call, first, second int) {
	call, first = 1, 3
	if row.leafPath != "value" {
		first++
	}
	if row.conditional {
		call++
		first++
	}
	second = first + 2
	if row.steps[1].producer.callee != "" {
		second += 3
	}
	return call, first, second
}

func flatOptionalProducerAllocationV4(fn *plir.Function) (plir.ReleaseBindingV1, bool) {
	if fn == nil || len(fn.Ops) != 2 || len(fn.ReleaseBindings) != 1 || len(fn.CleanupPlan) != 0 {
		return plir.ReleaseBindingV1{}, false
	}
	alloc := fn.ReleaseBindings[0]
	birth, ret := fn.Ops[0], fn.Ops[1]
	return alloc, birth.Kind == plir.OpAllocIntent && ret.Kind == plir.OpReturn &&
		alloc.TypeName == "[]u8" && len(alloc.Tokens) == 1 &&
		alloc.Tokens[0].Allocation.Kind == releasecontract.ReleaseAllocationIntent &&
		alloc.Tokens[0].Allocation.AllocationValueID == alloc.ValueID &&
		len(birth.ReleaseUses) == 1 && len(ret.ReleaseUses) == 1
}

func flatOptionalCaptureSourceV4(
	checked *semantics.CheckedFunc, frames map[string]*semantics.CheckedFunc,
	program *semantics.CheckedProgram, fn plir.Function,
) (flatOptionalCaptureV4, bool, error) {
	var row flatOptionalCaptureV4
	if checked == nil || checked.Decl == nil || !checked.ExplicitMemoryRuntimeV2 ||
		!checked.CanonicalAggregateReleaseV1 || checked.Async || checked.ThrowsType != "" ||
		checked.ReturnType != "i32" || checked.Decl.Closure {
		return row, false, nil
	}
	nominal, isNominal := semantics.NominalOptionalCollectionSourceV4(
		checked.Decl, program.Types, checked.Module, checked.Imports,
	)
	if isNominal && nominal.Initialization != nil {
		return flatOptionalInitializationSourceV4(checked, frames, program, fn, nominal)
	}
	row.steps = []flatOptionalStepV4{{memberAt: 1, guardedAt: 2}, {memberAt: 4, guardedAt: 3}}
	row.locals.Bindings = make([]string, 5)
	rootType, element := "[]([]u8?)", "[]u8?"
	row.leafPath = "value"
	var root, present, empty *frontend.LetStmt
	var ret *frontend.ReturnStmt
	var puts [2]*frontend.AssignStmt
	params := 0
	if isNominal {
		rootType, element = nominal.CollectionType, nominal.OptionalType
		root, present, empty = nominal.Root, nominal.Present, nominal.Second
		ret, puts = nominal.Return, nominal.Puts
		row.leafPath += "/" + nominal.Member
		row.conditional = nominal.Branch != nil
		if row.conditional {
			params = 1
		}
	} else {
		body := checked.Decl.Body
		if len(checked.Decl.Params) != 0 || len(body) != 6 {
			return row, false, nil
		}
		root, _ = body[0].(*frontend.LetStmt)
		present, _ = body[1].(*frontend.LetStmt)
		empty, _ = body[3].(*frontend.LetStmt)
		ret, _ = body[5].(*frontend.ReturnStmt)
		puts[0], _ = body[2].(*frontend.AssignStmt)
		puts[1], _ = body[4].(*frontend.AssignStmt)
	}
	if root == nil || present == nil || empty == nil || ret == nil ||
		present.Mutable || empty.Mutable || checked.ParamSlots != params ||
		checked.Locals[root.Name].TypeName != rootType ||
		checked.Locals[present.Name].TypeName != element ||
		checked.Locals[empty.Name].TypeName != element {
		return row, false, nil
	}
	makeCall, makeOK := root.Value.(*frontend.CallExpr)
	call, callOK := present.Value.(*frontend.CallExpr)
	if isNominal {
		call, callOK = nominal.Producer, true
	}
	_, none := empty.Value.(*frontend.NoneLitExpr)
	hasIncoming := nominal.SecondProducer != nil
	if !makeOK || makeCall.Name != "core.collection_new" || len(makeCall.Args) != 1 ||
		!callOK || len(call.Args) != 0 || none == hasIncoming {
		return row, false, nil
	}
	length, lengthOK := flatOptionalConstV4(makeCall.Args[0])
	if !lengthOK || length < 2 && !row.conditional && !nominal.Retires || length > 2147483647/48 {
		return row, false, nil
	}
	observation, takenObservation := nominal.Observation, nominal.TakenObservation
	if observation == nil && takenObservation == nil {
		sub, subtract := ret.Value.(*frontend.BinaryExpr)
		if !subtract || sub.Op != frontend.TokenMinus {
			return row, false, nil
		}
		field, fieldOK := sub.Left.(*frontend.FieldAccessExpr)
		tail, tailOK := flatOptionalConstV4(sub.Right)
		if !fieldOK || field.Field != "len" || !flatOptionalNameV4(field.Base, root.Name) || !tailOK {
			return row, false, nil
		}
		row.result = length - tail
	} else if !row.conditional || hasIncoming || length != 1 {
		return row, false, nil
	}
	for i, source := range [2]string{present.Name, empty.Name} {
		put := puts[i]
		if put == nil || !flatOptionalNameV4(put.Value, source) {
			return row, false, nil
		}
		index, ok := put.Target.(*frontend.IndexExpr)
		if !ok || !flatOptionalNameV4(index.Base, root.Name) {
			return row, false, nil
		}
		slot, ok := flatOptionalConstV4(index.Index)
		if !ok || slot < 0 || slot >= length {
			return row, false, nil
		}
		row.steps[i].slot = slot
	}
	if (row.steps[0].slot == row.steps[1].slot) != (row.conditional || nominal.Retires) {
		return row, false, nil
	}
	var contracts [2]string
	for i, producer := range [2]*frontend.CallExpr{call, nominal.SecondProducer} {
		if producer == nil {
			continue
		}
		var ok bool
		row.steps[i].producer, contracts[i], ok =
			flatOptionalProducerSourceV4(producer, checked, frames, program, isNominal)
		if !ok {
			return row, false, nil
		}
	}

	sig := program.FuncSigs[checked.Name]
	callerABI, err := physicalabi.DeriveLinuxX64FunctionV3WithReleaseDescriptors(
		checked.Name, sig, program.Types, program.ReleaseDescriptors,
	)
	if err != nil || !flatOptionalMemoryOnlyABIV4(callerABI, params, 1, 0) {
		return row, false, nil
	}
	if row.conditional && !flatOptionalBoolParamABIV4(sig, callerABI) {
		return row, false, nil
	}
	if row.conditional || nominal.Retires || hasIncoming {
		row.callerABI, row.callerPhysicalABI = callerABI.LogicalDigest, callerABI.Digest
	}
	disagree := errors.New("checked source disagrees with verified release capture")
	ops := fn.Ops
	callAt, first, second := row.operationOffsets()
	row.steps[0].callAt, row.steps[0].birthAt = callAt, first
	row.steps[1].callAt, row.steps[1].birthAt = first+2, second
	bindingCount := 4
	if hasIncoming {
		bindingCount++
	}
	tailAt, returnAt := second+2, second+2
	cleanups := 1
	if observation != nil || takenObservation != nil {
		returnAt += 4
	}
	if takenObservation != nil {
		bindingCount++
		cleanups++
	}
	if nominal.Refill != nil {
		returnAt += 5
		bindingCount += 2
	}
	if len(ops) != returnAt+1 {
		return row, false, disagree
	}
	var initJoin plir.BasicBlock
	if row.conditional {
		var ok bool
		initJoin, ok = conditionalOptionalCaptureCFGV4(
			fn, nominal, checked.Decl.Params[0].Name, first,
		)
		if !ok {
			return row, false, disagree
		}
	} else if len(fn.Blocks) != 1 || len(fn.Blocks[0].Ops) != len(ops) ||
		!fn.Blocks[0].Entry || !fn.Blocks[0].Exit {
		return row, false, disagree
	} else {
		for i, op := range ops {
			if op.ID != fn.Blocks[0].Ops[i] {
				return row, false, disagree
			}
		}
	}
	if !row.bindLayoutV4(program.Types[rootType], element, isNominal) {
		return row, false, disagree
	}
	if ops[0].Kind != plir.OpAllocIntent || ops[returnAt].Kind != plir.OpReturn ||
		fn.Summary == nil || fn.Summary.ContractDigest != callerABI.LogicalFunctionContractDigest ||
		len(fn.CleanupPlan) != cleanups || len(fn.ReleaseBindings) != bindingCount {
		return row, false, disagree
	}
	for i, site := range [2]int{callAt, first + 2} {
		producer := row.steps[i].producer
		if producer.callee == "" {
			continue
		}
		callOp := ops[site]
		if callOp.Kind != plir.OpCall || callOp.CallDispatch != plir.CallDispatchDirect ||
			callOp.CallTarget != producer.callee || len(callOp.Inputs) != 0 ||
			ops[site+1].Kind != plir.OpAggregate ||
			isNominal && ops[site+2].Kind != plir.OpAggregate ||
			callOp.CallContractDigest != contracts[i] || callOp.LogicalCallABIDigest != producer.abi {
			return row, false, disagree
		}
	}
	birthOps := [5]int{0, callAt, first, second, -1}
	if hasIncoming {
		birthOps[4] = first + 2
	}
	for i, at := range birthOps {
		if at < 0 {
			continue
		}
		op := ops[at]
		for _, use := range op.ReleaseUses {
			if use.Role == plir.ReleaseUseProduce {
				row.locals.Bindings[i] = use.BindingID
			}
		}
		if row.locals.Bindings[i] == "" {
			return row, false, disagree
		}
	}
	for i, site := range [2]int{first, second} {
		birth, put := ops[site], ops[site+1]
		name, absent, marked := plir.OptionalRootSlotOperationV2(birth)
		want := [2]string{present.Name, empty.Name}[i]
		if !marked || absent != (i == 1 && !hasIncoming) || name != want ||
			plir.OptionalRootInitialNominalMemberV4(birth) != (isNominal && !absent) ||
			put.Kind != plir.OpIndexStore || put.CollectionElementStoreV2 == nil ||
			len(put.Inputs) != 3 || put.Inputs[0] != root.Name ||
			put.Inputs[1] != strconv.Itoa(int(row.steps[i].slot)) ||
			strings.TrimPrefix(put.Inputs[2], "local:") != want ||
			len(put.ReleaseUses) != 1 || put.ReleaseUses[0].Role != plir.ReleaseUseTransfer ||
			put.ReleaseUses[0].BindingID != row.locals.Bindings[2+i] {
			return row, false, disagree
		}
		occ := put.CollectionElementStoreV2.RetirementV4
		if (occ != nil) != (i == 1 && nominal.Retires) {
			return row, false, disagree
		}
		if occ != nil {
			row.retirement = *occ
		}
	}
	byID := make(map[string]plir.ReleaseBindingV1, bindingCount)
	for _, binding := range fn.ReleaseBindings {
		byID[binding.ID] = binding
	}
	backing, member := byID[row.locals.Bindings[0]], byID[row.locals.Bindings[1]]
	row.leafDescriptor = member.DescriptorID
	backingCleanup := fn.CleanupPlan[cleanups-1]
	if len(backing.Tokens) != 1 || backing.TypeName != rootType ||
		backing.Tokens[0].Allocation.Kind != releasecontract.ReleaseAllocationIntent ||
		backing.Tokens[0].Allocation.AllocationValueID != backing.ValueID ||
		backing.ValueID != "alloc_intent:"+root.Name ||
		len(member.Tokens) != 1 || member.TypeName != "[]u8" ||
		member.Tokens[0].Allocation.Kind != releasecontract.ReleaseAllocationInherited ||
		member.Tokens[0].TokenValueID == backing.Tokens[0].TokenValueID ||
		backingCleanup.OwnerPath != root.Name ||
		backingCleanup.ReleaseBindingID != backing.ID ||
		backingCleanup.ReleaseDescriptorID != backing.DescriptorID ||
		(row.conditional || nominal.Retires || hasIncoming) &&
			backingCleanup.Source != "return@"+ops[returnAt].Source {
		return row, false, disagree
	}
	if len(ops[first].ReleaseUses) != 2 || ops[first].ReleaseUses[0].Role != plir.ReleaseUseTransfer ||
		ops[first].ReleaseUses[0].BindingID != member.ID ||
		!hasIncoming && len(ops[second].ReleaseUses) != 1 {
		return row, false, disagree
	}
	resident := byID[row.locals.Bindings[2]]
	incoming, newResident := byID[row.locals.Bindings[4]], byID[row.locals.Bindings[3]]
	if hasIncoming {
		move := ops[second].ReleaseUses
		if len(incoming.Tokens) != 1 || incoming.ID == member.ID ||
			incoming.DescriptorID != member.DescriptorID ||
			incoming.Tokens[0].Allocation.Kind != releasecontract.ReleaseAllocationInherited ||
			incoming.Tokens[0].TokenValueID == member.Tokens[0].TokenValueID ||
			incoming.Tokens[0].TokenValueID == backing.Tokens[0].TokenValueID ||
			len(resident.Tokens) != 1 || len(newResident.Tokens) != 1 ||
			newResident.ID == resident.ID || len(move) != 2 ||
			move[0].Role != plir.ReleaseUseTransfer || move[0].BindingID != incoming.ID {
			return row, false, disagree
		}
	}
	if nominal.Retires {
		if len(resident.Tokens) != 1 {
			return row, false, disagree
		}
		want := plir.CollectionOptionalRetirementV4{
			InitialPutID: ops[first+1].ID, BackingBindingID: backing.ID, Slot: row.steps[0].slot,
			ResidentBindingID: resident.ID, ResidentTokenID: resident.Tokens[0].TokenValueID,
			LeafPath:        row.leafPath,
			MemberBindingID: member.ID, MemberTokenID: member.Tokens[0].TokenValueID,
			MemberDescriptor: member.DescriptorID,
		}
		if hasIncoming {
			want.IncomingCallID, want.IncomingBindingID = ops[first+2].ID, incoming.ID
			want.IncomingTokenID = incoming.Tokens[0].TokenValueID
			want.NewResidentID, want.NewResidentTokenID = newResident.ID, newResident.Tokens[0].TokenValueID
		}
		if row.retirement != want {
			return row, false, disagree
		}
	}
	if observation != nil {
		if row.steps[0].slot != observation.Index ||
			!flatOptionalObservationPLIRV4(checked, fn, nominal, backing, initJoin, tailAt) {
			return row, false, errors.New("checked conditional observation disagrees with verified read")
		}
		row.bindObservationV4(observation, 0)
	}
	if takenObservation != nil {
		op, cleanup := ops[tailAt], fn.CleanupPlan[0]
		fact := op.CollectionOptionalMoveOutV4
		read := nominal.Take.Value.(*frontend.IndexExpr)
		if fact == nil || fact.Choice.GuardID != "" || len(op.ReleaseUses) != 1 ||
			op.Source != frontend.FormatPos(read.At) || fact.InitialPutID != ops[first+1].ID ||
			fact.Slot != row.steps[0].slot || fact.Slot != row.steps[1].slot ||
			fact.BackingBindingID != backing.ID || fact.BackingTokenID != backing.Tokens[0].TokenValueID ||
			fact.MemberBindingID != member.ID || fact.MemberTokenID != member.Tokens[0].TokenValueID ||
			fact.MemberDescriptor != row.leafDescriptor || fact.LeafPath != row.leafPath ||
			fact.ResidentBindingID != resident.ID || len(resident.Tokens) != 1 ||
			fact.ResidentTokenID != resident.Tokens[0].TokenValueID {
			return row, false, disagree
		}
		use := op.ReleaseUses[0]
		taken := byID[use.BindingID]
		if use.Role != plir.ReleaseUseProduce || taken.ID != fact.TakenBindingID ||
			taken.TypeName != element || taken.ValueID != "local:"+nominal.Take.Name ||
			len(taken.Tokens) != 1 || taken.Tokens[0].TokenValueID != fact.TakenTokenID ||
			cleanup.OwnerPath != nominal.Take.Name || cleanup.ReleaseBindingID != taken.ID ||
			cleanup.ReleaseDescriptorID != taken.DescriptorID ||
			cleanup.Source != "return@"+ops[returnAt].Source ||
			!row.bindTakenObservationV4(checked, nominal, ops[returnAt-3:returnAt], *fact) ||
			takenObservation.Default == row.steps[0].producer.size {
			return row, false, disagree
		}
		row.locals.Bindings = append(row.locals.Bindings, taken.ID)
		row.takeSite = flatOptionalTakeSiteV4{
			id: op.ID, source: op.Source, takenBindingID: taken.ID,
			choiceGuard: frontend.FormatPos(nominal.Branch.At),
			targets: [2]flatOptionalReadTargetV4{
				{index: fact.Slot, step: 0}, {index: fact.Slot, step: 1},
			},
		}
		row.takenDefault = takenObservation.Default
		row.takenDefaultAt = frontend.FormatPos(takenObservation.Result.Value.Pos())
		if refill := nominal.Refill; refill != nil {
			if !row.bindConditionalRefillV4(checked, frames, program, *refill, ops, tailAt+1, byID) {
				return row, false, disagree
			}
			fresh := row.steps[len(row.steps)-1].producer.size
			if fresh == row.steps[0].producer.size || fresh == row.takenDefault {
				return row, false, disagree
			}
		}
	}
	row.function = fn.Name
	row.locals.Function, row.length = fn.Name, length
	return row, true, nil
}

func (row *flatOptionalCaptureV4) bindLayoutV4(
	info *semantics.TypeInfo, element string, nominal bool,
) bool {
	if info == nil || nominal && (!semantics.IsNominalOptionalCollectionV4(info) ||
		info.Kind != semantics.TypeSlice || info.ElemType != element) {
		return false
	}
	layout := info.CollectionElement
	if layout == nil || layout.OptionalV4 == nil || len(layout.OptionalV4.Leaves) != 1 ||
		layout.ValueBytes != 24 || layout.Stride != 48 {
		return false
	}
	leaf := layout.OptionalV4.Leaves[0]
	if leaf.Path != row.leafPath || leaf.TypeName != "[]u8" || leaf.ValueOffset != 0 ||
		layout.OptionalV4.TagOffset != 16 || layout.OptionalV4.FilledOffset != 24 ||
		leaf.TokenOffset != 32 || leaf.LiveOffset != 40 ||
		leaf.TagOffset != 16 || leaf.PresentValue != 1 {
		return false
	}
	row.layout = ir.CollectionOptionalLeafV4{
		ValueOffset: leaf.ValueOffset, TokenOffset: leaf.TokenOffset, LiveOffset: leaf.LiveOffset,
		TagOffset: leaf.TagOffset, PresentValue: leaf.PresentValue,
	}
	return true
}

func flatOptionalProducerSourceV4(
	call *frontend.CallExpr, caller *semantics.CheckedFunc, frames map[string]*semantics.CheckedFunc,
	program *semantics.CheckedProgram, nominal bool,
) (flatOptionalProducerV4, string, bool) {
	var producer flatOptionalProducerV4
	name, err := world.ResolveKnownCallName(call.Name, func(name string) bool {
		return frames[name] != nil
	}, caller.Module, caller.Imports, call.At)
	callee := frames[name]
	if err != nil || callee == nil || callee.Module != caller.Module || callee.Decl == nil ||
		callee.Async || callee.ThrowsType != "" || callee.Decl.Closure ||
		nominal && len(callee.Decl.TypeParams) != 0 ||
		callee.ParamSlots != 0 || len(callee.Decl.Params) != 0 ||
		len(callee.Decl.Body) != 1 || callee.ReturnType != "[]u8" {
		return producer, "", false
	}
	if nominal && (len(callee.Decl.Uses) != 2 ||
		!slices.Contains(callee.Decl.Uses, "alloc") || !slices.Contains(callee.Decl.Uses, "mem")) {
		return producer, "", false
	}
	returned, direct := callee.Decl.Body[0].(*frontend.ReturnStmt)
	if !direct {
		return producer, "", false
	}
	allocator, direct := returned.Value.(*frontend.CallExpr)
	if !direct || allocator.Name != "core.make_u8" || len(allocator.Args) != 1 {
		return producer, "", false
	}
	size, ok := flatOptionalConstV4(allocator.Args[0])
	if !ok || size <= 0 {
		return producer, "", false
	}
	abi, err := physicalabi.DeriveLinuxX64FunctionV3WithReleaseDescriptors(
		callee.Name, program.FuncSigs[callee.Name], program.Types, program.ReleaseDescriptors,
	)
	if err != nil || !flatOptionalMemoryOnlyABIV4(abi, 0, 2, 1) {
		return producer, "", false
	}
	return flatOptionalProducerV4{
		callee: name, abi: abi.LogicalDigest, physicalABI: abi.Digest, size: size,
	}, abi.LogicalFunctionContractDigest, true
}

func conditionalOptionalCaptureCFGV4(
	fn plir.Function, shape semantics.NominalOptionalCollectionV4, condition string, first int,
) (plir.BasicBlock, bool) {
	var entry, present, absent, join plir.BasicBlock
	reading := shape.Observation != nil || shape.TakenObservation != nil
	if (!reading && len(fn.Blocks) != 4) || (reading && len(fn.Blocks) != 6) {
		return join, false
	}
	ops := fn.Ops
	guard := ops[1]
	branchSource := frontend.FormatPos(shape.Branch.At)
	if guard.Kind != plir.OpGuard || guard.Source != branchSource ||
		!slices.Equal(guard.Inputs, []string{condition}) ||
		ops[first+1].Source != frontend.FormatPos(shape.Puts[0].At) ||
		ops[first+3].Source != frontend.FormatPos(shape.Puts[1].At) ||
		ops[len(ops)-1].Source != frontend.FormatPos(shape.Return.At) {
		return join, false
	}
	for _, block := range fn.Blocks {
		switch {
		case block.Entry:
			entry = block
		case block.Kind == "if_then":
			present = block
		case block.Kind == "if_else":
			absent = block
		case block.Kind == "if_join":
			join = block
		}
	}
	if entry.ID == "" || present.ID == "" || absent.ID == "" || join.ID == "" ||
		entry.Exit || present.Exit || absent.Exit || join.Exit == reading ||
		present.Source != branchSource || absent.Source != branchSource ||
		join.Source != branchSource ||
		len(entry.Succs) != 2 || !slices.Contains(entry.Succs, present.ID) ||
		!slices.Contains(entry.Succs, absent.ID) ||
		!slices.Equal(present.Succs, []string{join.ID}) ||
		!slices.Equal(absent.Succs, []string{join.ID}) {
		return join, false
	}
	return join, flatOptionalBlockOpsV4(entry, ops[:2]) &&
		flatOptionalBlockOpsV4(present, ops[2:first+2]) &&
		flatOptionalBlockOpsV4(absent, ops[first+2:first+4]) &&
		(reading || len(join.Succs) == 0 && flatOptionalBlockOpsV4(join, ops[first+4:]))
}

func flatOptionalMemoryOnlyABIV4(abi *callabi.LinuxX64CallABIV3, params, values, tokens int) bool {
	return abi != nil && abi.RequiresMemDomain && abi.MemoryDomainSlot == 0 &&
		abi.AllocatorAuthoritySlot == 1 && !abi.RequiresPrivacyContext &&
		len(abi.RawPointerBounds) == 0 && len(abi.ParamTokenSlots) == 0 &&
		abi.SourceParamCount == params && abi.ParamValueSlots == params &&
		abi.PhysicalParamSlots == callabi.LinuxX64MemoryBindingSlotCountV3+params &&
		abi.SourceValueBaseSlot == callabi.LinuxX64MemoryBindingSlotCountV3 &&
		abi.SRetFrame == nil && !abi.Throws && abi.InoutValueSlots == 0 &&
		abi.ResultValueSlots == values && abi.ResultSlotCount == values+tokens &&
		len(abi.OwnerTokens.Lanes) == tokens
}

func flatOptionalBoolParamABIV4(sig semantics.FuncSig, abi *callabi.LinuxX64CallABIV3) bool {
	return slices.Equal(sig.ParamTypes, []string{"bool"}) &&
		slices.Equal(abi.ParamLayouts, []callabi.LinuxX64ParamLayoutV2{
			{Mode: callabi.LinuxX64ParamInputV2, InputValueSlots: 1},
		})
}

func flatOptionalConstV4(expr frontend.Expr) (int32, bool) {
	if number, ok := expr.(*frontend.NumberExpr); ok {
		return number.Int32Value()
	}
	return 0, false
}

func flatOptionalNameV4(expr frontend.Expr, name string) bool {
	ident, ok := expr.(*frontend.IdentExpr)
	return ok && ident.Name == name
}

func flatOptionalErrorV4(function, reason string) error {
	return fmt.Errorf("%w %q: %s", ErrFlatOptionalCaptureV4, function, reason)
}
