package plir

import (
	"fmt"
	"sort"
	"strings"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/releasecontract"
)

// Restoration replaces every retired leaf of a live composite binding.
// Sibling tokens move to a fresh binding; retired tokens never move.
type AggregateRestoreV1 struct {
	PreviousBindingID    string                    `json:"previous_binding_id"`
	ReplacementBindingID string                    `json:"replacement_binding_id"`
	LeafPath             string                    `json:"leaf_path"`
	Stages               []AggregateRestoreStageV1 `json:"stages,omitempty"`
}

type AggregateStageV1 struct {
	PreviousBindingID    string `json:"previous_binding_id"`
	ReplacementBindingID string `json:"replacement_binding_id"`
	LeafPath             string `json:"leaf_path"`
}

type AggregateRestoreStageV1 struct {
	OperationID string `json:"operation_id"`
	BindingID   string `json:"binding_id"`
	LeafPath    string `json:"leaf_path"`
}

func (b *builder) walkAggregateFieldRestoreV1(stmt *frontend.AssignStmt) bool {
	if !stmt.AllocationFieldWriteV1 || b.funcs[b.fn.Name].ReleaseLifecycleUnsupported != "" {
		return false
	}
	root, suffix, field := strings.Cut(exprPath(stmt.Target), ".")
	old, live := b.releaseBindingForValue(root)
	if !field || !live || b.fn.LocalReleaseDescriptors[root] == nil {
		return false
	}
	incoming, named := stmt.Value.(*frontend.IdentExpr)
	if !named {
		b.setReleaseError("plir: aggregate restoration requires a named owned slice")
		return true
	}
	next, available := b.releaseBindingForValue(incoming.Name)
	if !available || len(next.Tokens) != 1 || next.Tokens[0].LeafPath != "" {
		b.setReleaseError("plir: aggregate restoration lacks replacement allocation authority")
		return true
	}
	leaf := ""
	for _, part := range strings.Split(suffix, ".") {
		leaf = releasecontract.AppendReleasePathSegmentV1(leaf, part)
	}
	retired := map[string]bool{}
	for _, op := range b.ops {
		for _, use := range op.ReleaseUses {
			if use.BindingID == old.ID && use.Role == ReleaseUseDrop && use.LeafPath != "" {
				retired[use.LeafPath] = true
			}
		}
	}
	stages := b.aggregateFieldStages[old.ID]
	if !retired[leaf] || stages[leaf].OperationID != "" {
		b.setReleaseError("plir: aggregate restoration requires an unrestored retired leaf")
		return true
	}
	if len(stages)+1 < len(retired) {
		op := b.addOperation(Operation{
			Kind: OpAggregate, Source: sourceString(stmt.At),
			Inputs: []string{old.ValueID, next.ValueID}, Outputs: []string{old.ValueID},
			AggregateFieldStage: &AggregateStageV1{
				PreviousBindingID: old.ID, ReplacementBindingID: next.ID, LeafPath: leaf,
			},
			Note: "stage initialized field while remaining aggregate leaves are still retired",
		})
		if b.aggregateFieldStages == nil {
			b.aggregateFieldStages = map[string]map[string]AggregateRestoreStageV1{}
		}
		if stages == nil {
			stages = map[string]AggregateRestoreStageV1{}
			b.aggregateFieldStages[old.ID] = stages
		}
		stages[leaf] = AggregateRestoreStageV1{OperationID: op.ID, BindingID: next.ID, LeafPath: leaf}
		b.invalidateActiveProofForLocal(root)
		return true
	}
	oldUse, ok := b.terminalReleaseUseForValue(old.ValueID, ReleaseUseTransfer, old.DescriptorID)
	if !ok {
		return true
	}
	newUse, ok := b.terminalReleaseUseForValue(next.ValueID, ReleaseUseTransfer, next.DescriptorID)
	if !ok {
		return true
	}
	inputs := []string{old.ValueID, next.ValueID}
	uses := []ReleaseUseV1{oldUse, newUse}
	var staged []AggregateRestoreStageV1
	for _, stage := range stages {
		staged = append(staged, stage)
	}
	sort.Slice(staged, func(i, j int) bool { return staged[i].LeafPath < staged[j].LeafPath })
	for _, stage := range staged {
		binding := b.releaseBindingByID[stage.BindingID]
		use, ok := b.terminalReleaseUseForValue(binding.ValueID, ReleaseUseTransfer, binding.DescriptorID)
		if !ok {
			return true
		}
		inputs = append(inputs, binding.ValueID)
		uses = append(uses, use)
	}
	op := b.addOperation(Operation{
		Kind: OpAggregate, Source: sourceString(stmt.At),
		Inputs: inputs, Outputs: []string{old.ValueID},
		ReleaseUses: uses,
		AggregateFieldRestore: &AggregateRestoreV1{
			PreviousBindingID: old.ID, ReplacementBindingID: next.ID, LeafPath: leaf,
			Stages: staged,
		},
		Note: "restore retired leaves into a fresh complete aggregate generation",
	})
	index := len(b.ops) - 1
	binding := ReleaseBindingV1{
		ID: fmt.Sprintf("binding:%s:%s:output:0", b.fn.Name, op.ID), FunctionID: b.fn.Name,
		ValueID: old.ValueID, BirthID: op.ID + ":output:0", TypeName: old.TypeName,
		DescriptorID: old.DescriptorID,
		DropFlags:    releaseIncomingDropFlags(b.releasePool, old.DescriptorID, "aggregate-state:"+op.ID),
	}
	for ordinal, token := range old.Tokens {
		if token.LeafPath == leaf {
			token.Allocation = next.Tokens[0].Allocation
		} else if stage, exists := stages[token.LeafPath]; exists {
			token.Allocation = b.releaseBindingByID[stage.BindingID].Tokens[0].Allocation
		}
		token.TokenValueID = fmt.Sprintf("owner-token:%s:%d", op.ID, ordinal)
		binding.Tokens = append(binding.Tokens, token)
	}
	finalized, err := releasecontract.FinalizeReleaseBindingV1(binding, b.releasePool)
	if err == nil {
		err = b.addCallResultReleaseValues(finalized, root, op)
	}
	if err == nil {
		err = b.addLocalAggregateStateValuesV1(finalized, op)
	}
	if err == nil {
		err = b.registerReleaseBinding(finalized, root)
	}
	if err != nil {
		b.setReleaseError("plir: aggregate field restoration: %v", err)
		return true
	}
	b.appendReleaseBirth(root, finalized.ID)
	delete(b.aggregateFieldStages, old.ID)
	b.ops[index].ReleaseUses = append(b.ops[index].ReleaseUses, ReleaseUseV1{
		Role: ReleaseUseProduce, BindingID: finalized.ID, DescriptorID: finalized.DescriptorID,
		GuardIDs: releaseDescriptorGuardIDs(b.releasePool, finalized.DescriptorID),
	})
	b.invalidateActiveProofForLocal(root)
	return true
}

func (p *cleanupPlanBuilder) markAggregateFieldRestoreV1(
	stmt *frontend.AssignStmt, state *cleanupPlanState,
) {
	if !stmt.AllocationFieldWriteV1 || p.builder == nil || state == nil {
		return
	}
	for _, op := range p.builder.ops {
		change := op.AggregateFieldRestore
		if change == nil || op.Source != sourceString(stmt.At) {
			continue
		}
		if state.claimedBindings == nil {
			state.claimedBindings = map[string]bool{}
		}
		state.claimedBindings[change.PreviousBindingID] = true
		state.claimedBindings[change.ReplacementBindingID] = true
		for _, stage := range change.Stages {
			state.claimedBindings[stage.BindingID] = true
		}
		root, _, _ := strings.Cut(exprPath(stmt.Target), ".")
		if item, born := p.nextReleaseOwnerItem(root, op.Source); born {
			p.clearTransferred(root, state)
			state.owners = append(state.owners, item)
		}
	}
}
