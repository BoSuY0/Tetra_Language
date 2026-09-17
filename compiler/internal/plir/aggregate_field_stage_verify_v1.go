package plir

import (
	"fmt"
	"reflect"

	"tetra_language/compiler/internal/releasecontract"
)

// A stage keeps its allocation as an independent live binding until one later
// restoration, explicit retirement or cleanup claims it. Missing leaves get no tokens.
func verifyAggregateFieldStagesV1(
	fn Function, bindings map[string]ReleaseBindingV1,
	descriptors map[string]releasecontract.ReleaseDescriptorV1,
) error {
	stages := map[string]Operation{}
	positions := map[string]int{}
	claims := map[string]int{}
	for index, op := range fn.Ops {
		positions[op.ID] = index
		stage := op.AggregateFieldStage
		if stage == nil {
			continue
		}
		old, oldOK := bindings[stage.PreviousBindingID]
		next, nextOK := bindings[stage.ReplacementBindingID]
		if !releaseLifecycleIsStraightLine(fn) || op.Kind != OpAggregate ||
			len(op.Inputs) != 2 || len(op.Outputs) != 1 || len(op.ReleaseUses) != 0 ||
			len(op.AggregateConstructor) != 0 || len(op.AggregateTransfers) != 0 ||
			op.AggregateOrigin != "" || op.AggregateOverwriteOrigin != "" ||
			op.AggregateFieldRestore != nil || op.AggregateFieldReplacement != nil ||
			op.AggregateStageDrop != nil ||
			!oldOK || !nextOK || old.ID == next.ID || len(next.Tokens) != 1 ||
			next.Tokens[0].LeafPath != "" || op.Inputs[0] != old.ValueID ||
			op.Inputs[1] != next.ValueID || op.Outputs[0] != old.ValueID {
			return fmt.Errorf("plir: field stage %s lacks exact old/input ownership", op.ID)
		}
		dropped := false
		for _, prior := range fn.Ops[:index] {
			for _, use := range prior.ReleaseUses {
				dropped = dropped || prior.Kind == OpRelease && use.BindingID == old.ID &&
					use.Role == ReleaseUseDrop && use.LeafPath == stage.LeafPath
			}
		}
		if !dropped || stage.LeafPath == "" {
			return fmt.Errorf("plir: field stage %s does not replace a retired leaf", op.ID)
		}
		leaves := map[string]string{}
		if !unconditionalStructAllocationLeavesV1(old.DescriptorID, "", descriptors,
			leaves, map[string]bool{}) || leaves[stage.LeafPath] != next.DescriptorID {
			return fmt.Errorf("plir: field stage %s changes the leaf descriptor", op.ID)
		}
		stages[op.ID] = op
	}
	for index, op := range fn.Ops {
		if drop := op.AggregateStageDrop; drop != nil {
			stage, exists := stages[drop.Stage.OperationID]
			binding, bound := bindings[drop.Stage.BindingID]
			if !exists || !bound || positions[stage.ID] >= index ||
				stage.AggregateFieldStage.PreviousBindingID != drop.PreviousBindingID ||
				stage.AggregateFieldStage.ReplacementBindingID != drop.Stage.BindingID ||
				stage.AggregateFieldStage.LeafPath != drop.Stage.LeafPath ||
				op.Kind != OpRelease || len(op.Inputs) != 1 || op.Inputs[0] != binding.ValueID ||
				len(op.Outputs) != 0 || len(op.ReleaseUses) != 1 ||
				op.ReleaseUses[0].Role != ReleaseUseDrop ||
				op.ReleaseUses[0].BindingID != binding.ID ||
				op.ReleaseUses[0].DescriptorID != binding.DescriptorID ||
				op.ReleaseUses[0].LeafPath != "" || op.AggregateFieldStage != nil ||
				op.AggregateFieldRestore != nil || op.AggregateFieldReplacement != nil ||
				op.AggregateOrigin != "" || op.AggregateOverwriteOrigin != "" ||
				len(op.AggregateTransfers) != 0 || len(op.AggregateConstructor) != 0 {
				return fmt.Errorf("plir: staged drop %s lacks exact stage retirement", op.ID)
			}
			claims[stage.ID]++
		}
		restore := op.AggregateFieldRestore
		if restore == nil {
			continue
		}
		previous := ""
		for _, row := range restore.Stages {
			stage, exists := stages[row.OperationID]
			if !exists || positions[row.OperationID] >= index || row.LeafPath <= previous ||
				stage.AggregateFieldStage.PreviousBindingID != restore.PreviousBindingID ||
				stage.AggregateFieldStage.ReplacementBindingID != row.BindingID ||
				stage.AggregateFieldStage.LeafPath != row.LeafPath || row.LeafPath == restore.LeafPath {
				return fmt.Errorf("plir: restoration %s has an invalid preceding field stage", op.ID)
			}
			previous = row.LeafPath
			claims[row.OperationID]++
		}
	}
	coveredCleanup := map[int]bool{}
	for index, action := range fn.CleanupPlan {
		if len(action.AggregateFieldCleanup) == 0 {
			continue
		}
		for _, row := range action.AggregateFieldCleanup {
			stage, exists := stages[row.OperationID]
			if !exists || stage.AggregateFieldStage.PreviousBindingID != action.ReleaseBindingID ||
				stage.AggregateFieldStage.ReplacementBindingID != row.BindingID ||
				stage.AggregateFieldStage.LeafPath != row.LeafPath {
				return fmt.Errorf("plir: staged cleanup lacks its exact preceding stage")
			}
			claims[row.OperationID]++
		}
		expected, err := aggregateStageCleanupActionsV1(action, fn.Ops, bindings, descriptors)
		if err != nil {
			return err
		}
		start := index + 1 - len(expected)
		if start < 0 {
			return fmt.Errorf("plir: staged cleanup lacks its ordered leaf actions")
		}
		for offset := range expected {
			position := start + offset
			expected[offset].Order = position
			if coveredCleanup[position] || !reflect.DeepEqual(expected[offset], fn.CleanupPlan[position]) {
				return fmt.Errorf("plir: staged cleanup leaf order or exact source differs")
			}
			coveredCleanup[position] = true
		}
	}
	for index, action := range fn.CleanupPlan {
		if action.LeafPath != "" && !coveredCleanup[index] {
			return fmt.Errorf("plir: scoped cleanup lacks a verified staged root")
		}
	}
	for id := range stages {
		if claims[id] != 1 {
			return fmt.Errorf("plir: field stage %s lacks exactly one terminal", id)
		}
	}
	return verifyAggregateStageLifetimesV1(fn)
}

func verifyAggregateStageLifetimesV1(fn Function) error {
	type key struct{ root, leaf string }
	live := map[key]string{}
	retire := func(root string, stage AggregateRestoreStageV1) error {
		k := key{root, stage.LeafPath}
		if live[k] != stage.OperationID || stage.OperationID == "" {
			return fmt.Errorf("plir: stage terminal does not retire the current field generation")
		}
		delete(live, k)
		return nil
	}
	for _, op := range fn.Ops {
		if stage := op.AggregateFieldStage; stage != nil {
			k := key{stage.PreviousBindingID, stage.LeafPath}
			if live[k] != "" {
				return fmt.Errorf("plir: staged field overwritten without retirement")
			}
			live[k] = op.ID
		}
		if drop := op.AggregateStageDrop; drop != nil {
			if err := retire(drop.PreviousBindingID, drop.Stage); err != nil {
				return err
			}
		}
		if restore := op.AggregateFieldRestore; restore != nil {
			for _, stage := range restore.Stages {
				if err := retire(restore.PreviousBindingID, stage); err != nil {
					return err
				}
			}
		}
	}
	for _, action := range fn.CleanupPlan {
		for _, stage := range action.AggregateFieldCleanup {
			if err := retire(action.ReleaseBindingID, stage); err != nil {
				return err
			}
		}
	}
	if len(live) != 0 {
		return fmt.Errorf("plir: field stage lacks a terminal")
	}
	return nil
}
