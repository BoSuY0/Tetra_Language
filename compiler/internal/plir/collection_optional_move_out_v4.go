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

type nominalOptionalTakeLayoutV4 struct {
	callAt, otherAt, takeAt, refillAt, bindings int
	conditional, bounded, otherNone             bool
}

// Each admitted prefix writes one or two slots before the take. A present
// write uses five operations; a written none uses two.
func nominalOptionalTakeLayoutForV4(ops []Operation) (nominalOptionalTakeLayoutV4, bool) {
	layout := nominalOptionalTakeLayoutV4{callAt: 1, takeAt: 6, refillAt: -1, bindings: 4}
	switch len(ops) {
	case 8, 11, 16:
	case 14, 19:
		layout.callAt, layout.otherAt, layout.takeAt, layout.bindings = 2, 7, 9, 5
		layout.conditional = true
	case 17, 22:
		layout.otherAt, layout.takeAt, layout.bindings = 6, 12, 5
		layout.bounded, layout.otherNone = true, true
		if ops[1].Note == optionalRootEmptySlotV2 {
			layout.callAt, layout.otherAt = 3, 1
		}
	case 20, 25:
		layout.otherAt, layout.takeAt, layout.bindings = 6, 15, 6
		layout.bounded = true
	default:
		return nominalOptionalTakeLayoutV4{}, false
	}
	if len(ops) == layout.takeAt+10 {
		layout.refillAt = layout.takeAt + 5
		layout.bindings += 2
	}
	return layout, true
}

func (b *builder) bindNominalOptionalMoveOutV4(fn *Function) error {
	shape := b.nominalOptionalV4
	if !fn.ExplicitMemoryRuntimeV2 || shape.Take == nil {
		return nil
	}
	layout, known := nominalOptionalTakeLayoutForV4(fn.Ops)
	if !known {
		return fmt.Errorf("plir: %s lacks its checked nominal take layout", fn.Name)
	}
	row, valid := deriveNominalOptionalMoveOutV4(
		*fn, layout, releaseDescriptorsInPool(b.releasePool), b.releaseBindingByID,
	)
	takeAt := layout.takeAt
	if !valid || fn.Ops[takeAt].Source != sourceString(shape.Take.Value.(*frontend.IndexExpr).At) ||
		!slices.Equal(fn.Ops[takeAt].Outputs, []string{"local:" + shape.Take.Name}) {
		return fmt.Errorf("plir: %s lacks its checked nominal resident move-out", fn.Name)
	}
	if shape.Branch != nil {
		if !layout.conditional || fn.Ops[1].Source != sourceString(shape.Branch.At) ||
			fn.Ops[layout.callAt+4].Source != sourceString(shape.Puts[0].At) ||
			fn.Ops[layout.otherAt+1].Source != sourceString(shape.Puts[1].At) {
			return fmt.Errorf("plir: %s lacks its checked nominal take predecessors", fn.Name)
		}
	} else if layout.conditional || !layout.bounded &&
		fn.Ops[layout.callAt+4].Source != sourceString(shape.Initialization[0].Put.At) {
		return fmt.Errorf("plir: %s lacks its checked nominal take put", fn.Name)
	}
	if (shape.TakeChoice != nil) != layout.bounded {
		return fmt.Errorf("plir: %s lacks its checked bounded nominal take", fn.Name)
	}
	if choice := shape.TakeChoice; choice != nil {
		if len(shape.Initialization) < 2 || fn.Ops[takeAt-1].Source != sourceString(shape.TakeIndex.At) {
			return fmt.Errorf("plir: %s lacks its checked nominal take index", fn.Name)
		}
		for i, alternative := range row.Choice.Alternatives {
			site := shape.Initialization[0]
			if site.Index != choice.Slots[i] {
				site = shape.Initialization[1]
			}
			if site.Index != choice.Slots[i] || alternative.Slot != site.Index ||
				(alternative.MemberBindingID != "") != (site.Producer != nil) ||
				!slices.ContainsFunc(fn.Ops, func(op Operation) bool {
					return op.ID == alternative.PutID && op.Source == sourceString(site.Put.At)
				}) {
				return fmt.Errorf("plir: %s lacks its checked nominal take alternative", fn.Name)
			}
		}
	}
	if obs := shape.TakenObservation; obs != nil {
		at := len(fn.Ops) - 3
		if row.ObservationGuardID == "" || fn.Ops[at].Source != sourceString(obs.Guard.At) ||
			fn.Ops[at+1].Source != sourceString(obs.Assign.At) {
			return fmt.Errorf("plir: %s lacks its checked taken-local observation", fn.Name)
		}
	}
	if shape.Refill != nil {
		at := layout.refillAt
		refill, ok := deriveNominalOptionalRefillV4(*fn, layout, row, b.releaseBindingByID)
		if !ok || fn.Ops[at].Source != sourceString(shape.Refill.Put.At) {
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
	layout, known := nominalOptionalTakeLayoutForV4(fn.Ops)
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
		if !known || i != layout.takeAt || op.CollectionOptionalMoveOutV4 == nil {
			return fmt.Errorf("plir verifier: %s nominal take lacks exact resident move-out", fn.Name)
		}
		row, valid := deriveNominalOptionalMoveOutV4(fn, layout, descriptors, bindings)
		if !valid || *op.CollectionOptionalMoveOutV4 != row {
			return fmt.Errorf("plir verifier: %s nominal take lacks exact resident move-out", fn.Name)
		}
		if at := layout.refillAt; at >= 0 {
			want, ok := deriveNominalOptionalRefillV4(fn, layout, row, bindings)
			if !ok || fn.Ops[at].CollectionElementStoreV2.RefillV4 == nil ||
				*fn.Ops[at].CollectionElementStoreV2.RefillV4 != want {
				return fmt.Errorf("plir verifier: %s nominal refill lacks exact move-out", fn.Name)
			}
		}
	}
	return nil
}

func deriveNominalOptionalMoveOutV4(
	fn Function, layout nominalOptionalTakeLayoutV4,
	descriptors map[string]releasecontract.ReleaseDescriptorV1,
	bindings map[string]ReleaseBindingV1,
) (CollectionOptionalMoveOutV4, bool) {
	var row CollectionOptionalMoveOutV4
	if !fn.ExplicitMemoryRuntimeV2 || len(bindings) != layout.bindings || len(fn.CleanupPlan) != 2 {
		return row, false
	}
	callAt, takeAt := layout.callAt, layout.takeAt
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
		take.Inputs[0] != put.Inputs[0] || !layout.bounded && take.Inputs[1] != put.Inputs[1] ||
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
	guardID, projectID, valid := nominalOptionalTakenExitV4(fn, layout, taken)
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
	if layout.bounded {
		row.Choice, valid = deriveNominalOptionalTakeChoiceV4(fn, layout, row, bindings, extent)
	}
	if layout.conditional {
		valid = nominalOptionalConditionalTakePredecessorsV4(fn, layout, bindings, resident, put)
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
	fn Function, layout nominalOptionalTakeLayoutV4, bindings map[string]ReleaseBindingV1,
	resident ReleaseBindingV1, present Operation,
) bool {
	guard, birth, put := fn.Ops[1], fn.Ops[layout.otherAt], fn.Ops[layout.otherAt+1]
	if fn.Summary == nil || !slices.Equal(fn.Summary.ParamTypes, []string{"bool"}) ||
		len(fn.Summary.ParamNames) != 1 || guard.Kind != OpGuard ||
		!slices.Equal(guard.Inputs, fn.Summary.ParamNames) ||
		len(guard.Outputs) != 0 || len(guard.ReleaseUses) != 0 {
		return false
	}
	if _, ok := nominalOptionalEmptyPutV4(fn, birth, put, resident, bindings); !ok ||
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

func nominalOptionalEmptyPutV4(
	fn Function, birth, put Operation, present ReleaseBindingV1, bindings map[string]ReleaseBindingV1,
) (ReleaseBindingV1, bool) {
	if birth.Note != optionalRootEmptySlotV2 || !optionalRootSlotAssignProofV2(fn, birth, bindings) {
		return ReleaseBindingV1{}, false
	}
	empty := bindings[birth.ReleaseUses[0].BindingID]
	return empty, empty.ID != present.ID && empty.TypeName == present.TypeName &&
		empty.DescriptorID == present.DescriptorID && len(empty.Tokens) == 1 &&
		empty.Tokens[0].LeafPath == present.Tokens[0].LeafPath &&
		nominalOptionalPutProofV4(fn, put, empty, bindings) &&
		put.CollectionElementStoreV2.Stride == 48 && put.CollectionElementStoreV2.RefillV4 == nil &&
		put.CollectionElementStoreV2.RetirementV4 == nil
}

func nominalOptionalTakenExitV4(
	fn Function, layout nominalOptionalTakeLayoutV4, taken ReleaseBindingV1,
) (string, string, bool) {
	if len(fn.Ops) == 8 {
		_, err := strconv.ParseInt(fn.Ops[7].Inputs[0], 10, 32)
		return "", "", err == nil && len(fn.Blocks) == 1 &&
			fn.Blocks[0].Entry && fn.Blocks[0].Exit && len(fn.Blocks[0].Succs) == 0 &&
			nominalOptionalBlockOpsV4(fn.Blocks[0], fn.Ops)
	}
	entryAt, entryStart, armAt := 0, 0, 1
	switch {
	case layout.conditional:
		entryAt, entryStart, armAt = 2, layout.takeAt, 4
	case layout.bounded:
		entryAt, entryStart, armAt = 2, layout.takeAt-1, 3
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
