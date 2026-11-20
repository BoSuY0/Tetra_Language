package plir

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/releasecontract"
)

type CollectionOptionalMoveOutV4 struct {
	InitialPutID         string                         `json:"initial_put_id"`
	BackingBindingID     string                         `json:"backing_binding_id"`
	BackingTokenID       string                         `json:"backing_token_id"`
	Slot                 int32                          `json:"slot"`
	ResidentBindingID    string                         `json:"resident_binding_id"`
	ResidentTokenID      string                         `json:"resident_token_id"`
	MemberBindingID      string                         `json:"member_binding_id"`
	MemberTokenID        string                         `json:"member_token_id"`
	MemberDescriptor     string                         `json:"member_descriptor"`
	TakenBindingID       string                         `json:"taken_binding_id"`
	TakenTokenID         string                         `json:"taken_token_id"`
	LeafPath             string                         `json:"leaf_path"`
	ObservationGuardID   string                         `json:"observation_guard_id,omitempty"`
	ObservationProjectID string                         `json:"observation_project_id,omitempty"`
	Choice               CollectionOptionalTakeChoiceV4 `json:"choice,omitzero"`
}

func nominalOptionalTakeAtV4(fn Function) int {
	switch len(fn.Ops) {
	case 14:
		return 9
	case 20, 25:
		return 15
	default:
		return 6
	}
}

func (b *builder) bindNominalOptionalMoveOutV4(fn *Function) error {
	shape := b.nominalOptionalV4
	if !fn.ExplicitMemoryRuntimeV2 || shape.Take == nil {
		return nil
	}
	row, valid := deriveNominalOptionalMoveOutV4(
		*fn, releaseDescriptorsInPool(b.releasePool), b.releaseBindingByID,
	)
	takeAt := nominalOptionalTakeAtV4(*fn)
	if !valid || fn.Ops[takeAt].Source != sourceString(shape.Take.Value.(*frontend.IndexExpr).At) ||
		!slices.Equal(fn.Ops[takeAt].Outputs, []string{"local:" + shape.Take.Name}) {
		return fmt.Errorf("plir: %s lacks its checked nominal resident move-out", fn.Name)
	}
	if shape.Branch != nil {
		if takeAt != 9 || fn.Ops[1].Source != sourceString(shape.Branch.At) ||
			fn.Ops[6].Source != sourceString(shape.Puts[0].At) ||
			fn.Ops[8].Source != sourceString(shape.Puts[1].At) {
			return fmt.Errorf("plir: %s lacks its checked nominal take predecessors", fn.Name)
		}
	} else if takeAt == 9 || fn.Ops[5].Source != sourceString(shape.Initialization[0].Put.At) {
		return fmt.Errorf("plir: %s lacks its checked nominal take put", fn.Name)
	}
	if (shape.TakeChoice != nil) != (row.Choice.GuardID != "") ||
		shape.TakeChoice != nil && fn.Ops[takeAt-1].Source != sourceString(shape.TakeIndex.At) {
		return fmt.Errorf("plir: %s lacks its checked bounded nominal take", fn.Name)
	}
	if obs := shape.TakenObservation; obs != nil {
		at := len(fn.Ops) - 3
		if row.ObservationGuardID == "" || fn.Ops[at].Source != sourceString(obs.Guard.At) ||
			fn.Ops[at+1].Source != sourceString(obs.Assign.At) {
			return fmt.Errorf("plir: %s lacks its checked taken-local observation", fn.Name)
		}
	}
	if shape.Refills {
		at := nominalOptionalRefillAtV4(*fn)
		refill, ok := deriveNominalOptionalRefillV4(*fn, at, row, b.releaseBindingByID)
		last := shape.Initialization[len(shape.Initialization)-1]
		if !ok || fn.Ops[at].Source != sourceString(last.Put.At) {
			return fmt.Errorf("plir: %s lacks its checked nominal refill", fn.Name)
		}
		fn.Ops[at].CollectionElementStoreV2.RefillV4 = &refill
	}
	fn.Ops[takeAt].CollectionOptionalMoveOutV4 = &row
	return nil
}

func verifyNominalOptionalMoveOutV4(
	fn Function, descriptors map[string]releasecontract.ReleaseDescriptorV1,
	bindings map[string]ReleaseBindingV1,
) error {
	for i, op := range fn.Ops {
		take := false
		if op.Kind == OpIndexLoad {
			for _, use := range op.ReleaseUses {
				binding := bindings[use.BindingID]
				descriptor := descriptors[binding.DescriptorID]
				if use.Role == ReleaseUseProduce &&
					descriptor.Layout.Kind == releasecontract.ReleaseLayoutOptional {
					_, take = optionalRootNominalDescriptorV4(binding, descriptor, descriptors)
					if take {
						break
					}
				}
			}
		}
		if !take && op.CollectionOptionalMoveOutV4 == nil {
			continue
		}
		row, valid := deriveNominalOptionalMoveOutV4(fn, descriptors, bindings)
		if i != nominalOptionalTakeAtV4(fn) || !valid || op.CollectionOptionalMoveOutV4 == nil ||
			*op.CollectionOptionalMoveOutV4 != row {
			return fmt.Errorf("plir verifier: %s nominal take lacks exact resident move-out", fn.Name)
		}
		if at := nominalOptionalRefillAtV4(fn); at >= 0 {
			want, ok := deriveNominalOptionalRefillV4(fn, at, row, bindings)
			if !ok || fn.Ops[at].CollectionElementStoreV2.RefillV4 == nil ||
				*fn.Ops[at].CollectionElementStoreV2.RefillV4 != want {
				return fmt.Errorf("plir verifier: %s nominal refill lacks exact move-out", fn.Name)
			}
		}
	}
	return nil
}

func deriveNominalOptionalMoveOutV4(
	fn Function, descriptors map[string]releasecontract.ReleaseDescriptorV1,
	bindings map[string]ReleaseBindingV1,
) (CollectionOptionalMoveOutV4, bool) {
	var row CollectionOptionalMoveOutV4
	bindingCount := 4
	takeAt := nominalOptionalTakeAtV4(fn)
	bounded, conditional := takeAt == 15, takeAt == 9
	callAt := 1
	if conditional {
		bindingCount, callAt = 5, 2
	}
	if len(fn.Ops) == 16 || bounded {
		bindingCount = 6
	}
	if bounded && nominalOptionalRefillAtV4(fn) >= 0 {
		bindingCount = 8
	}
	if !fn.ExplicitMemoryRuntimeV2 || len(bindings) != bindingCount || len(fn.CleanupPlan) != 2 ||
		len(fn.Ops) != 8 && len(fn.Ops) != 11 && len(fn.Ops) != 16 && !bounded && !conditional {
		return row, false
	}
	makeOp, call, birth := fn.Ops[0], fn.Ops[callAt], fn.Ops[callAt+3]
	put, take, ret := fn.Ops[callAt+4], fn.Ops[takeAt], fn.Ops[len(fn.Ops)-1]
	if makeOp.Kind != OpAllocIntent || call.Kind != OpCall ||
		call.CallDispatch != CallDispatchDirect || len(call.Inputs) != 0 ||
		fn.Ops[callAt+1].Kind != OpAggregate || fn.Ops[callAt+2].Kind != OpAggregate ||
		len(fn.Ops[callAt+1].ReleaseUses) != 0 || len(fn.Ops[callAt+2].ReleaseUses) != 0 ||
		!OptionalRootInitialNominalMemberV4(birth) || len(birth.ReleaseUses) != 2 ||
		take.Kind != OpIndexLoad || take.Note != "collection_optional_take_v4 stride:48" ||
		take.CollectionElementReadV2 != nil || len(take.Inputs) != 2 ||
		ret.Kind != OpReturn || len(ret.Inputs) != 1 || len(ret.ReleaseUses) != 0 ||
		len(makeOp.ReleaseUses) != 1 || len(call.ReleaseUses) != 1 || len(take.ReleaseUses) != 1 {
		return row, false
	}
	produced := func(op Operation, use ReleaseUseV1) (ReleaseBindingV1, bool) {
		binding := bindings[use.BindingID]
		return binding, use.Role == ReleaseUseProduce && use.DescriptorID == binding.DescriptorID &&
			binding.BirthID == op.ID+":output:0" && len(binding.Tokens) == 1
	}
	backing, made := produced(makeOp, makeOp.ReleaseUses[0])
	member, returned := produced(call, call.ReleaseUses[0])
	taken, moved := produced(take, take.ReleaseUses[0])
	resident := bindings[birth.ReleaseUses[1].BindingID]
	memberDescriptor, nominal := optionalRootNominalDescriptorV4(
		resident, descriptors[resident.DescriptorID], descriptors,
	)
	if !made || !returned || !moved || !nominal || !nominalOptionalPutProofV4(
		fn, put, resident, bindings,
	) || put.CollectionElementStoreV2.DescriptorID != backing.DescriptorID ||
		put.CollectionElementStoreV2.RetirementV4 != nil ||
		put.CollectionElementStoreV2.RefillV4 != nil ||
		take.Inputs[0] != put.Inputs[0] || !bounded && take.Inputs[1] != put.Inputs[1] ||
		!releaseOperationValueMatches(backing.ValueID, take.Inputs[0]) ||
		birth.ReleaseUses[0].Role != ReleaseUseTransfer ||
		birth.ReleaseUses[0].BindingID != member.ID ||
		birth.ReleaseUses[1].Role != ReleaseUseProduce ||
		member.DescriptorID != memberDescriptor || taken.DescriptorID != resident.DescriptorID ||
		taken.TypeName != resident.TypeName ||
		!slices.Equal(makeOp.Outputs, []string{backing.ValueID}) ||
		!slices.Equal(take.Outputs, []string{taken.ValueID}) ||
		backing.Tokens[0].Allocation.Kind != releasecontract.ReleaseAllocationIntent ||
		backing.Tokens[0].Allocation.AllocationValueID != backing.ValueID ||
		member.Tokens[0].Allocation.Kind != releasecontract.ReleaseAllocationInherited ||
		taken.Tokens[0].Allocation.Kind != releasecontract.ReleaseAllocationInherited ||
		taken.Tokens[0].LeafPath != resident.Tokens[0].LeafPath {
		return row, false
	}
	slot, err := strconv.ParseInt(put.Inputs[1], 10, 32)
	if err != nil || slot < 0 || strconv.FormatInt(slot, 10) != put.Inputs[1] {
		return row, false
	}
	guardID, projectID, valid := nominalOptionalTakenExitV4(fn, taken)
	if !valid {
		return row, false
	}
	var extent int64
	if !slices.ContainsFunc(fn.Values, func(value Value) bool {
		if value.ID == backing.ValueID && value.Alloc != nil {
			extent = value.Alloc.LengthConst
		}
		return value.ID == backing.ValueID && value.Alloc != nil &&
			value.Alloc.Builtin == "core.collection_new" && value.Alloc.LengthConstKnown &&
			slot < int64(value.Alloc.LengthConst)
	}) {
		return row, false
	}
	for i, binding := range [2]ReleaseBindingV1{taken, backing} {
		cleanup := fn.CleanupPlan[i]
		if cleanup.Order != i || cleanup.Kind != cleanupKindOwnedValue ||
			cleanup.Source != "return@"+ret.Source ||
			!releaseOperationValueMatches(binding.ValueID, cleanup.OwnerPath) ||
			cleanup.ReleaseBindingID != binding.ID ||
			cleanup.ReleaseDescriptorID != binding.DescriptorID ||
			!slices.Equal(cleanup.GuardIDs,
				descriptorScopedReleaseGuardIDs(binding.DescriptorID, descriptors)) {
			return row, false
		}
		if guardID != "" && (cleanup.Block != ret.Block || cleanup.AfterOp != ret.ID) {
			return row, false
		}
	}
	row = CollectionOptionalMoveOutV4{
		InitialPutID: put.ID, BackingBindingID: backing.ID,
		BackingTokenID: backing.Tokens[0].TokenValueID, Slot: int32(slot),
		ResidentBindingID: resident.ID, ResidentTokenID: resident.Tokens[0].TokenValueID,
		MemberBindingID: member.ID, MemberTokenID: member.Tokens[0].TokenValueID,
		MemberDescriptor: memberDescriptor, TakenBindingID: taken.ID,
		TakenTokenID: taken.Tokens[0].TokenValueID, LeafPath: taken.Tokens[0].LeafPath,
		ObservationGuardID: guardID, ObservationProjectID: projectID,
	}
	if bounded {
		row.Choice, valid = deriveNominalOptionalTakeChoiceV4(fn, row, bindings, extent)
	}
	if conditional {
		valid = nominalOptionalConditionalTakePredecessorsV4(fn, bindings, resident, put)
	}
	return row, valid
}

func nominalOptionalBlockOpsV4(block BasicBlock, ops []Operation) bool {
	if len(block.Ops) != len(ops) {
		return false
	}
	for i, op := range ops {
		if block.Ops[i] != op.ID || block.ID != op.Block {
			return false
		}
	}
	return true
}

func nominalOptionalConditionalTakePredecessorsV4(
	fn Function, bindings map[string]ReleaseBindingV1, resident ReleaseBindingV1, present Operation,
) bool {
	guard, birth, put := fn.Ops[1], fn.Ops[7], fn.Ops[8]
	if fn.Summary == nil || !slices.Equal(fn.Summary.ParamTypes, []string{"bool"}) ||
		len(fn.Summary.ParamNames) != 1 || guard.Kind != OpGuard ||
		!slices.Equal(guard.Inputs, fn.Summary.ParamNames) ||
		len(guard.Outputs) != 0 || len(guard.ReleaseUses) != 0 ||
		birth.Note != optionalRootEmptySlotV2 || !optionalRootSlotAssignProofV2(fn, birth, bindings) {
		return false
	}
	empty := bindings[birth.ReleaseUses[0].BindingID]
	if empty.ID == resident.ID || empty.TypeName != resident.TypeName ||
		empty.DescriptorID != resident.DescriptorID ||
		!nominalOptionalPutProofV4(fn, put, empty, bindings) ||
		put.CollectionElementStoreV2.Stride != 48 || put.CollectionElementStoreV2.RefillV4 != nil ||
		put.CollectionElementStoreV2.RetirementV4 != nil ||
		!slices.Equal(put.Inputs[:2], present.Inputs[:2]) {
		return false
	}
	entry, then, join, other := fn.Blocks[0], fn.Blocks[1], fn.Blocks[2], fn.Blocks[3]
	return entry.Entry && !entry.Exit && !then.Entry && !then.Exit && !other.Entry && !other.Exit &&
		then.Kind == "if_then" && other.Kind == "if_else" && join.Kind == "if_join" &&
		then.Source == guard.Source && other.Source == guard.Source && join.Source == guard.Source &&
		len(entry.Succs) == 2 && slices.Contains(entry.Succs, then.ID) &&
		slices.Contains(entry.Succs, other.ID) && slices.Equal(then.Succs, []string{join.ID}) &&
		slices.Equal(other.Succs, []string{join.ID}) &&
		nominalOptionalBlockOpsV4(entry, fn.Ops[:2]) &&
		nominalOptionalBlockOpsV4(then, fn.Ops[2:7]) &&
		nominalOptionalBlockOpsV4(other, fn.Ops[7:9])
}

func nominalOptionalTakenExitV4(fn Function, taken ReleaseBindingV1) (string, string, bool) {
	if len(fn.Ops) == 8 {
		_, err := strconv.ParseInt(fn.Ops[7].Inputs[0], 10, 32)
		return "", "", err == nil && len(fn.Blocks) == 1 &&
			fn.Blocks[0].Entry && fn.Blocks[0].Exit && len(fn.Blocks[0].Succs) == 0 &&
			nominalOptionalBlockOpsV4(fn.Blocks[0], fn.Ops)
	}
	entryAt, entryStart, armAt := 0, 0, 1
	switch nominalOptionalTakeAtV4(fn) {
	case 9:
		entryAt, entryStart, armAt = 2, 9, 4
	case 15:
		entryAt, entryStart, armAt = 2, 14, 3
	}
	if len(fn.Blocks) != armAt+2 {
		return "", "", false
	}
	at := len(fn.Ops) - 4
	init, guard, project, ret := fn.Ops[at], fn.Ops[at+1], fn.Ops[at+2], fn.Ops[at+3]
	if init.Kind != OpAssign || len(init.Inputs) != 1 || len(init.Outputs) != 1 ||
		guard.Kind != OpGuard || len(guard.Outputs) != 1 || len(guard.Inputs) != 1 ||
		!releaseOperationValueMatches(taken.ValueID, guard.Inputs[0]) || guard.Note != guard.Inputs[0] ||
		project.Kind != OpAssign || len(project.Inputs) != 1 ||
		!slices.Equal(project.Outputs, init.Outputs) || !slices.Equal(ret.Inputs, init.Outputs) ||
		len(init.ReleaseUses)+len(guard.ReleaseUses)+len(project.ReleaseUses) != 0 {
		return "", "", false
	}
	fallback, err := strconv.ParseInt(init.Inputs[0], 10, 32)
	binder := guard.Outputs[0]
	member := strings.TrimPrefix(taken.Tokens[0].LeafPath, "value/")
	if err != nil || fallback < 0 || binder == "" || strings.Contains(binder, ".") ||
		project.Inputs[0] != binder+"."+member+".len" || binder == init.Outputs[0] ||
		releaseOperationValueMatches(taken.ValueID, binder) ||
		releaseOperationValueMatches(taken.ValueID, init.Outputs[0]) {
		return "", "", false
	}
	entry, then, join := fn.Blocks[entryAt], fn.Blocks[armAt], fn.Blocks[armAt+1]
	valid := entry.Entry == (entryAt == 0) && !entry.Exit &&
		!then.Entry && !then.Exit && !join.Entry && join.Exit &&
		then.Kind == "if_let_then" && join.Kind == "if_let_join" &&
		then.Source == guard.Source && join.Source == guard.Source &&
		slices.Equal(entry.Succs, []string{join.ID, then.ID}) &&
		slices.Equal(then.Succs, []string{join.ID}) && len(join.Succs) == 0 &&
		nominalOptionalBlockOpsV4(entry, fn.Ops[entryStart:at+2]) &&
		nominalOptionalBlockOpsV4(then, fn.Ops[at+2:at+3]) &&
		nominalOptionalBlockOpsV4(join, fn.Ops[at+3:])
	return guard.ID, project.ID, valid
}
