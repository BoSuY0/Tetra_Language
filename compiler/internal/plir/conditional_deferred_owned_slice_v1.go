package plir

import (
	"fmt"
	"reflect"
	"sort"
	"strings"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

const conditionalDeferredGuardPrefixV1 = "conditional-defer:"
const conditionalDeferredExitPrefixV1 = "conditional-defer-exit:"

type conditionalDeferredRegistrationV1 struct {
	shape   semantics.ConditionalDeferredOwnedSliceV1
	binding ReleaseBindingV1
}

func (b *builder) registerConditionalDeferredOwnedSliceV1(stmt *frontend.DeferStmt) bool {
	shape, closed := semantics.CheckedConditionalDeferredOwnedSliceV1(b.fn, stmt)
	if !closed {
		return false
	}
	binding, bound := b.releaseBindingForValue(shape.Owner)
	if !bound || !plirOwnedAllocationSliceType(binding.TypeName) || len(binding.DropFlags) != 0 {
		b.setReleaseError(
			"plir: closed deferred owner %s has no unconditional slice binding",
			shape.Owner,
		)
		return true
	}
	if b.conditionalDeferredSourcesV1 == nil {
		b.conditionalDeferredSourcesV1 = map[string]conditionalDeferredRegistrationV1{}
	}
	source := sourceString(stmt.At)
	if _, duplicate := b.conditionalDeferredSourcesV1[source]; duplicate {
		b.setReleaseError("plir: ambiguous conditional defer at %s", source)
		return true
	}
	b.conditionalDeferredSourcesV1[source] = conditionalDeferredRegistrationV1{
		shape:   shape,
		binding: binding,
	}
	return true
}

func conditionalDeferredConditionInputV1(shape semantics.ConditionalDeferredOwnedSliceV1) string {
	if name, ok := shape.Branch.Cond.(*frontend.IdentExpr); ok {
		return name.Name
	}
	if literal, ok := shape.Branch.Cond.(*frontend.BoolLitExpr); ok && literal.Value {
		return "bool:true"
	}
	return "bool:false"
}

type conditionalDeferredPointV1 struct {
	block string
	after string
}

// The planner preserves registration order. Only exits with a closed deferred
// branch are split, and every cleanup at that exact point keeps its order.
func (b *builder) materializeConditionalDeferredOwnedSlicesV1(actions []CleanupAction) error {
	groups := map[conditionalDeferredPointV1][]int{}
	conditional := map[conditionalDeferredPointV1]bool{}
	var order []conditionalDeferredPointV1
	for index, action := range actions {
		if action.ReleaseBindingID == "" {
			continue
		}
		point := conditionalDeferredPointV1{action.Block, action.AfterOp}
		if _, exists := groups[point]; !exists {
			order = append(order, point)
		}
		groups[point] = append(groups[point], index)
		conditional[point] = conditional[point] || action.DeferredSource != ""
	}
	for _, point := range order {
		if !conditional[point] {
			continue
		}
		if err := b.materializeConditionalDeferredPointV1(point, groups[point], actions); err != nil {
			return err
		}
	}
	return nil
}

func (b *builder) materializeConditionalDeferredPointV1(
	point conditionalDeferredPointV1,
	indices []int,
	actions []CleanupAction,
) error {
	// An earlier lexical cleanup may have split this block and moved a later
	// exit into its continuation. Operation identity is the stable anchor.
	if point.after != "" {
		for _, op := range b.ops {
			if op.ID == point.after {
				point.block = op.Block
				break
			}
		}
	}
	blockIndex, exists := b.blockIndex[point.block]
	if !exists || len(indices) == 0 {
		return fmt.Errorf("plir: conditional deferred cleanup has no exact exit point")
	}
	original := b.blocks[blockIndex]
	split := 0
	terminal := ""
	if point.after != "" {
		split = -1
		for index, id := range original.Ops {
			if id == point.after {
				split = index + 1
				break
			}
		}
		if split < 0 {
			return fmt.Errorf("plir: conditional deferred exit operation is absent")
		}
		for _, op := range b.ops {
			if op.ID == point.after && (op.Kind == OpReturn || op.Kind == OpThrow) {
				terminal = op.ID
				split--
			}
		}
	}
	first := actions[indices[0]]
	registration, found := b.conditionalDeferredSourcesV1[first.DeferredSource]
	if !found {
		for _, index := range indices {
			if candidate, ok := b.conditionalDeferredSourcesV1[actions[index].DeferredSource]; ok {
				registration, found = candidate, true
				break
			}
		}
	}
	if !found {
		return fmt.Errorf("plir: conditional deferred source is absent")
	}
	shape := registration.shape
	continuation := b.newBlock("defer_continue", shape.Branch.At, false)
	continuationIndex := b.blockIndex[continuation]
	b.blocks[continuationIndex].Source = original.Source
	b.blocks[continuationIndex].Ops = append([]string(nil), original.Ops[split:]...)
	b.blocks[continuationIndex].Succs = append([]string(nil), original.Succs...)
	b.blocks[continuationIndex].Exit = original.Exit
	b.blocks[blockIndex].Ops = append([]string(nil), original.Ops[:split]...)
	b.blocks[blockIndex].Succs = nil
	b.blocks[blockIndex].Exit = false
	for _, successor := range original.Succs {
		row := &b.blocks[b.blockIndex[successor]]
		for index, predecessor := range row.Preds {
			if predecessor == original.ID {
				row.Preds[index] = continuation
			}
		}
		sort.Strings(row.Preds)
	}
	moved := map[string]bool{}
	for index := range b.ops {
		if containsString(b.blocks[continuationIndex].Ops, b.ops[index].ID) {
			b.ops[index].Block = continuation
			moved[b.ops[index].ID] = true
		}
	}
	for index := range actions {
		if actions[index].Block == original.ID && moved[actions[index].AfterOp] {
			actions[index].Block = continuation
		}
	}
	for index := range b.proofUses {
		if moved[b.proofUses[index].OpID] {
			b.proofUses[index].Block = continuation
		}
	}
	for index := range b.proofGuards {
		if moved[b.proofGuards[index].OpID] {
			b.proofGuards[index].Block = continuation
		}
	}
	if terminal != "" {
		if err := b.stageConditionalDeferredExitInputsV1(
			terminal,
			original.ID,
			indices,
			actions,
		); err != nil {
			return err
		}
	}
	current := original.ID
	for ordinal := 0; ordinal < len(indices); ordinal++ {
		index := indices[ordinal]
		action := &actions[index]
		if action.DeferredSource == "" {
			step := b.newBlock("defer_cleanup", shape.Branch.At, false)
			b.addEdge(current, step)
			action.Block, action.AfterOp = step, ""
			current = step
			continue
		}
		if ordinal+1 >= len(indices) {
			return fmt.Errorf("plir: conditional deferred cleanup has an incomplete pair")
		}
		other := &actions[indices[ordinal+1]]
		pairRegistration, known := b.conditionalDeferredSourcesV1[action.DeferredSource]
		if !known || action.DeferredArm != "then" || other.DeferredArm != "else" ||
			other.DeferredSource != action.DeferredSource || other.Source != action.Source ||
			other.ReleaseBindingID != action.ReleaseBindingID ||
			other.ReleaseDescriptorID != action.ReleaseDescriptorID ||
			other.Order != action.Order+1 {
			return fmt.Errorf("plir: conditional deferred cleanup alternatives disagree")
		}
		pairShape := pairRegistration.shape
		guard := b.addOperation(Operation{
			Kind:   OpGuard,
			Block:  current,
			Source: sourceString(pairShape.Branch.At),
			Inputs: []string{conditionalDeferredConditionInputV1(pairShape)},
			Note: conditionalDeferredGuardNoteV1(
				action.DeferredSource,
				action.Source,
				point.after,
				continuation,
			),
		})
		thenBlock := b.newBlock("defer_then", pairShape.Branch.At, false)
		elseBlock := b.newBlock("defer_else", pairShape.Branch.At, false)
		joinBlock := b.newBlock("defer_join", pairShape.Branch.At, false)
		b.addEdge(current, thenBlock)
		b.addEdge(current, elseBlock)
		b.addEdge(thenBlock, joinBlock)
		b.addEdge(elseBlock, joinBlock)
		action.Block, action.AfterOp, action.DeferredConditionOp = thenBlock, "", guard.ID
		other.Block, other.AfterOp, other.DeferredConditionOp = elseBlock, "", guard.ID
		current = joinBlock
		ordinal++
	}
	b.addEdge(current, continuation)
	if b.current == original.ID {
		b.current = continuation
	}
	return nil
}

// Return/throw expressions are evaluated before defers in lowerBlock. A scalar
// read written as a terminal input must therefore be represented as a copy
// before the new cleanup CFG. Transfer inputs retain their original binding.
func (b *builder) stageConditionalDeferredExitInputsV1(
	terminalID string,
	block string,
	indices []int,
	actions []CleanupAction,
) error {
	terminalIndex := -1
	for index, op := range b.ops {
		if op.ID == terminalID {
			terminalIndex = index
			break
		}
	}
	if terminalIndex < 0 {
		return fmt.Errorf("plir: conditional deferred terminal is absent")
	}
	terminal := b.ops[terminalIndex]
	typeName := b.fn.ReturnType
	if terminal.Kind == OpThrow {
		typeName = b.fn.ThrowsType
	}
	for index, input := range terminal.Inputs {
		transfer := false
		for _, use := range terminal.ReleaseUses {
			binding := b.releaseBindingByID[use.BindingID]
			transfer = transfer || use.Role == ReleaseUseTransfer &&
				releaseOperationValueMatches(binding.ValueID, input)
		}
		readsCleanupOwner := false
		for _, actionIndex := range indices {
			binding := b.releaseBindingByID[actions[actionIndex].ReleaseBindingID]
			readsCleanupOwner = readsCleanupOwner ||
				releaseDataflowInputReadsV1(binding.ValueID, []string{input})
		}
		if transfer || !readsCleanupOwner {
			continue
		}
		if index != 0 {
			return fmt.Errorf("plir: conditional deferred exit cannot stage an implicit owner input")
		}
		if typeName == "" || plirOwnedAllocationSliceType(typeName) || typeName == "island" {
			return fmt.Errorf("plir: conditional deferred exit cannot stage an owner or unknown value")
		}
		staged := valueID(ValueLocal, fmt.Sprintf("$deferred_exit_%s_%d", terminal.ID, index))
		stage := b.addOperation(Operation{
			Kind: OpAssign, Block: block, Source: terminal.Source,
			Inputs: []string{input}, Outputs: []string{staged},
			Note: fmt.Sprintf("%s%s:%d", conditionalDeferredExitPrefixV1, terminal.ID, index),
		})
		b.addValue(Value{ID: staged, Kind: ValueLocal, Type: typeName,
			Lifetime: Lifetime{Birth: stage.ID, Death: terminal.ID, Owner: staged}})
		b.ops[terminalIndex].Inputs[index] = staged
		b.ops[terminalIndex].DeferredExitOriginalV1 = input
		b.ops[terminalIndex].DeferredExitStagedV1 = staged
		b.ops[terminalIndex].DeferredExitStageOpV1 = stage.ID
	}
	return nil
}

// The structural gate is shared with the mandatory checked-source bridge.
func conditionalDeferredShapeV1(fn Function) (
	map[string]BasicBlock, map[string]Operation, map[string][]CleanupAction,
	map[string]conditionalDeferredCleanupGroupV1, error,
) {
	blocks, ops, err := verifyCFG(fn)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	pairs := map[string][]CleanupAction{}
	for _, action := range fn.CleanupPlan {
		marked := action.DeferredSource != "" || action.DeferredArm != "" ||
			action.DeferredConditionOp != ""
		if !marked {
			continue
		}
		if action.Kind != cleanupKindDeferredOwned || action.DeferredSource == "" ||
			action.DeferredConditionOp == "" || action.AfterOp != "" ||
			action.ReleaseBindingID == "" || action.ReleaseDescriptorID == "" || len(action.GuardIDs) != 0 {
			return nil, nil, nil, nil, fmt.Errorf(
				"plir verifier: %s incomplete conditional deferred cleanup",
				fn.Name,
			)
		}
		pairs[action.DeferredConditionOp] = append(pairs[action.DeferredConditionOp], action)
	}
	for guardID, pair := range pairs {
		if len(pair) != 2 {
			return nil, nil, nil, nil, fmt.Errorf(
				"plir verifier: %s conditional deferred cleanup needs two alternatives",
				fn.Name,
			)
		}
		left, right := pair[0], pair[1]
		guard, found := ops[guardID]
		thenBlock, thenFound := blocks[left.Block]
		elseBlock, elseFound := blocks[right.Block]
		guardBlock := blocks[guard.Block]
		if !found || guard.Kind != OpGuard || len(guard.Inputs) != 1 || len(guard.Outputs) != 0 ||
			len(guard.ReleaseUses) != 0 ||
			left.DeferredArm != "then" || right.DeferredArm != "else" ||
			left.DeferredSource != right.DeferredSource || left.Source != right.Source ||
			left.OwnerPath == "" || left.OwnerPath != right.OwnerPath ||
			left.ReleaseBindingID != right.ReleaseBindingID ||
			left.ReleaseDescriptorID != right.ReleaseDescriptorID || right.Order != left.Order+1 ||
			!thenFound || !elseFound || thenBlock.Kind != "defer_then" || elseBlock.Kind != "defer_else" ||
			thenBlock.Source != guard.Source || elseBlock.Source != guard.Source ||
			len(thenBlock.Ops) != 0 || len(elseBlock.Ops) != 0 ||
			!equalStrings(thenBlock.Preds, []string{guard.Block}) ||
			!equalStrings(elseBlock.Preds, []string{guard.Block}) ||
			len(guardBlock.Succs) != 2 || !containsString(guardBlock.Succs, left.Block) ||
			!containsString(guardBlock.Succs, right.Block) ||
			len(guardBlock.Ops) == 0 || guardBlock.Ops[len(guardBlock.Ops)-1] != guard.ID ||
			len(thenBlock.Succs) != 1 || !equalStrings(thenBlock.Succs, elseBlock.Succs) {
			return nil, nil, nil, nil, fmt.Errorf(
				"plir verifier: %s conditional deferred cleanup is not an exact branch",
				fn.Name,
			)
		}
		join := blocks[thenBlock.Succs[0]]
		if join.Kind != "defer_join" || len(join.Preds) != 2 ||
			!containsString(join.Preds, left.Block) || !containsString(join.Preds, right.Block) {
			return nil, nil, nil, nil, fmt.Errorf(
				"plir verifier: %s conditional deferred cleanup has an invalid join",
				fn.Name,
			)
		}
		input := guard.Inputs[0]
		if input != "bool:true" && input != "bool:false" {
			boolean := false
			for _, value := range fn.Values {
				boolean = boolean || value.Type == "bool" && releaseOperationValueMatches(value.ID, input)
			}
			if !boolean {
				return nil, nil, nil, nil, fmt.Errorf(
					"plir verifier: %s conditional deferred condition is not a Bool value",
					fn.Name,
				)
			}
		}
	}
	groups, err := conditionalDeferredCleanupGroupsV1(fn, blocks, ops, pairs)
	return blocks, ops, pairs, groups, err
}

// VerifyConditionalDeferredOwnedSlicesV1 retains the exact alternative shape.
// The ordinary release fixed point still proves one release on every path.
func VerifyConditionalDeferredOwnedSlicesV1(fn Function) error {
	blocks, ops, pairs, groups, err := conditionalDeferredShapeV1(fn)
	if err != nil {
		return err
	}
	if err := conditionalDeferredCleanupActionCorridorsV1(fn, blocks, ops, pairs, groups); err != nil {
		return err
	}
	stages := map[string]bool{}
	for _, terminal := range fn.Ops {
		if terminal.DeferredExitOriginalV1 == "" && terminal.DeferredExitStagedV1 == "" &&
			terminal.DeferredExitStageOpV1 == "" {
			continue
		}
		if terminal.Kind != OpReturn && terminal.Kind != OpThrow || len(pairs) == 0 || fn.Summary == nil {
			return fmt.Errorf("plir verifier: %s invalid conditional deferred exit snapshot", fn.Name)
		}
		typeName := fn.Summary.ReturnType
		if terminal.Kind == OpThrow {
			typeName = fn.Summary.ThrowsType
		}
		indices := map[int]bool{}
		for _, input := range []DeferredExitInputV1{{Index: 0, Original: terminal.DeferredExitOriginalV1,
			Staged: terminal.DeferredExitStagedV1, StageOp: terminal.DeferredExitStageOpV1}} {
			stage, found := ops[input.StageOp]
			if !found ||
				indices[input.Index] ||
				stages[stage.ID] ||
				input.Index < 0 ||
				input.Index >= len(terminal.Inputs) ||
				input.Original == "" || terminal.Inputs[input.Index] != input.Staged ||
				input.Staged != valueID(
					ValueLocal,
					fmt.Sprintf("$deferred_exit_%s_%d", terminal.ID, input.Index),
				) ||
				stage.Kind != OpAssign || stage.Source != terminal.Source || len(stage.ReleaseUses) != 0 ||
				stage.DeferredExitOriginalV1 != "" || stage.DeferredExitStagedV1 != "" ||
				stage.DeferredExitStageOpV1 != "" ||
				!equalStrings(stage.Inputs, []string{input.Original}) ||
				!equalStrings(stage.Outputs, []string{input.Staged}) ||
				stage.Note != fmt.Sprintf(
					"%s%s:%d",
					conditionalDeferredExitPrefixV1,
					terminal.ID,
					input.Index,
				) ||
				!conditionalDeferredBlockDominatesV1(blocks, stage.Block, terminal.Block) {
				return fmt.Errorf(
					"plir verifier: %s conditional deferred exit snapshot is not an exact copy",
					fn.Name,
				)
			}
			known := false
			for _, value := range fn.Values {
				known = known || value.ID == input.Staged && value.Kind == ValueLocal &&
					value.Type == typeName &&
					typeName != "" &&
					!plirOwnedAllocationSliceType(typeName) &&
					typeName != "island" &&
					value.Lifetime.Birth == stage.ID &&
					value.Lifetime.Death == terminal.ID &&
					value.Lifetime.Owner == input.Staged
			}
			if !known {
				return fmt.Errorf(
					"plir verifier: %s conditional deferred exit copy has no scalar value",
					fn.Name,
				)
			}
			for _, binding := range fn.ReleaseBindings {
				if releaseOperationValueMatches(binding.ValueID, input.Staged) {
					return fmt.Errorf("plir verifier: %s exit copy cannot mint a release binding", fn.Name)
				}
			}
			current := groups[terminal.Block]
			if current.terminal != terminal.ID {
				return fmt.Errorf("plir verifier: %s exit copy has no current cleanup group", fn.Name)
			}
			for _, actionIndex := range current.actions {
				action := fn.CleanupPlan[actionIndex]
				if !conditionalDeferredBlockDominatesV1(blocks, stage.Block, action.Block) {
					return fmt.Errorf("plir verifier: %s exit value is copied after deferred cleanup", fn.Name)
				}
			}
			for _, guardID := range current.guards {
				guard := ops[guardID]
				if !conditionalDeferredBlockDominatesV1(blocks, stage.Block, guard.Block) ||
					stage.Block == guard.Block &&
						!conditionalDeferredOperationBeforeV1(blocks[stage.Block], stage.ID, guard.ID) {
					return fmt.Errorf("plir verifier: %s exit value is copied after deferred cleanup", fn.Name)
				}
			}
			indices[input.Index], stages[stage.ID] = true, true
		}
	}
	for _, op := range fn.Ops {
		if strings.HasPrefix(op.Note, conditionalDeferredGuardPrefixV1) && len(pairs[op.ID]) != 2 ||
			strings.HasPrefix(op.Note, conditionalDeferredExitPrefixV1) && !stages[op.ID] {
			return fmt.Errorf("plir verifier: %s orphan conditional deferred operation", fn.Name)
		}
	}
	return nil
}

func conditionalDeferredBlockDominatesV1(
	blocks map[string]BasicBlock,
	ancestor, target string,
) bool {
	if ancestor == "" || target == "" {
		return false
	}
	seen := map[string]bool{}
	var avoids func(string) bool
	avoids = func(id string) bool {
		if id == ancestor || seen[id] {
			return false
		}
		seen[id] = true
		block, known := blocks[id]
		if !known || block.Entry || len(block.Preds) == 0 {
			return true
		}
		for _, predecessor := range block.Preds {
			if avoids(predecessor) {
				return true
			}
		}
		return false
	}
	return !avoids(target)
}

func conditionalDeferredOperationBeforeV1(block BasicBlock, before, after string) bool {
	found := false
	for _, id := range block.Ops {
		if id == after {
			return found
		}
		found = found || id == before
	}
	return false
}

type conditionalDeferredCleanupGroupV1 struct {
	source       string
	after        string
	root         string
	continuation string
	terminal     string
	guards       []string
	actions      []int
	nodes        map[string]bool
}

// This tuple is a structural link. The checked-source walk below separately
// authenticates the occurrence, including lexical exits without a snapshot.
func conditionalDeferredGuardNoteV1(deferred, source, after, continuation string) string {
	return fmt.Sprintf(
		"%s%q %q %q %q",
		conditionalDeferredGuardPrefixV1,
		deferred,
		source,
		after,
		continuation,
	)
}

func conditionalDeferredGuardTupleV1(note string) (string, string, string, string, bool) {
	var deferred, source, after, continuation string
	if !strings.HasPrefix(note, conditionalDeferredGuardPrefixV1) {
		return "", "", "", "", false
	}
	count, err := fmt.Sscanf(strings.TrimPrefix(note, conditionalDeferredGuardPrefixV1),
		"%q %q %q %q", &deferred, &source, &after, &continuation)
	return deferred, source, after, continuation, count == 4 && err == nil &&
		note == conditionalDeferredGuardNoteV1(deferred, source, after, continuation)
}

// A propagated try error has no success value, snapshot or other operation
// metadata. Both ordinary and split outcome gates use this exact terminal.
func conditionalDeferredTryThrowV1(terminal Operation, source string) bool {
	return reflect.DeepEqual(terminal, Operation{
		ID: terminal.ID, Kind: OpThrow, Block: terminal.Block,
		Source: source, Inputs: []string{"$try_error"},
	})
}

func conditionalDeferredCleanupGroupsV1(
	fn Function,
	blocks map[string]BasicBlock,
	ops map[string]Operation,
	pairs map[string][]CleanupAction,
) (map[string]conditionalDeferredCleanupGroupV1, error) {
	groups := map[string]conditionalDeferredCleanupGroupV1{}
	joinGuard := map[string]string{}
	for guard, pair := range pairs {
		join := blocks[pair[0].Block].Succs[0]
		if joinGuard[join] != "" {
			return nil, fmt.Errorf("plir verifier: %s shared conditional deferred join", fn.Name)
		}
		joinGuard[join] = guard
	}
	for guardID, pair := range pairs {
		guard := ops[guardID]
		deferred, source, after, continuation, exact := conditionalDeferredGuardTupleV1(guard.Note)
		if !exact || deferred != pair[0].DeferredSource || source != pair[0].Source {
			return nil, fmt.Errorf("plir verifier: %s conditional deferred exit link disagrees", fn.Name)
		}
		root := guard.Block
		seen := map[string]bool{}
		for {
			if seen[root] {
				return nil, fmt.Errorf("plir verifier: %s cyclic conditional cleanup entry", fn.Name)
			}
			seen[root] = true
			block := blocks[root]
			switch block.Kind {
			case "defer_join":
				previous := joinGuard[root]
				if previous == "" {
					return nil, fmt.Errorf("plir verifier: %s unpaired conditional cleanup entry", fn.Name)
				}
				root = ops[previous].Block
			case "defer_cleanup":
				if len(block.Preds) != 1 {
					return nil, fmt.Errorf("plir verifier: %s ambiguous direct cleanup entry", fn.Name)
				}
				root = block.Preds[0]
			default:
				goto entryFound
			}
		}
	entryFound:
		nodes := map[string]bool{}
		at := blocks[pair[0].Block].Succs[0]
		for {
			if nodes[at] {
				return nil, fmt.Errorf("plir verifier: %s cyclic conditional cleanup continuation", fn.Name)
			}
			nodes[at] = true
			block, known := blocks[at]
			if !known {
				return nil, fmt.Errorf("plir verifier: %s missing conditional cleanup continuation", fn.Name)
			}
			if block.Kind == "defer_continue" {
				if at != continuation || len(block.Preds) != 1 || block.Source != blocks[root].Source {
					return nil, fmt.Errorf("plir verifier: %s conditional cleanup continuation disagrees", fn.Name)
				}
				break
			}
			if block.Kind != "defer_join" && block.Kind != "defer_cleanup" {
				return nil, fmt.Errorf("plir verifier: %s conditional cleanup crosses a source block", fn.Name)
			}
			if len(block.Ops) == 0 && len(block.Succs) == 1 {
				at = block.Succs[0]
				continue
			}
			if len(block.Ops) == 1 {
				next := pairs[block.Ops[0]]
				if len(next) == 2 && ops[block.Ops[0]].Block == at {
					at = blocks[next[0].Block].Succs[0]
					continue
				}
			}
			return nil, fmt.Errorf(
				"plir verifier: %s unexpected operation in conditional cleanup corridor",
				fn.Name,
			)
		}
		group, exists := groups[continuation]
		if exists && (group.source != source || group.after != after || group.root != root) {
			return nil, fmt.Errorf("plir verifier: %s conditional cleanup group links disagree", fn.Name)
		}
		group.source, group.after, group.root, group.continuation = source, after, root, continuation
		group.guards = append(group.guards, guardID)
		groups[continuation] = group
	}
	for continuation, group := range groups {
		kind, source, separated := strings.Cut(group.source, "@")
		if !separated || source == "" {
			return nil, fmt.Errorf("plir verifier: %s conditional cleanup has no exit source", fn.Name)
		}
		if kind == "try_error" {
			root, terminalBlock := blocks[group.root], blocks[continuation]
			if group.after != "" || root.Kind != "try_error" || root.Source != source ||
				root.Entry || len(root.Preds) != 1 || terminalBlock.Entry ||
				len(terminalBlock.Ops) != 1 || len(terminalBlock.Succs) != 0 {
				return nil, fmt.Errorf(
					"plir verifier: %s conditional try error occurrence is not exact",
					fn.Name,
				)
			}
			if len(root.Ops) > 1 || len(root.Ops) == 1 &&
				(!containsString(group.guards, root.Ops[0]) || len(pairs[root.Ops[0]]) != 2) {
				return nil, fmt.Errorf(
					"plir verifier: %s conditional try error root is not pure cleanup",
					fn.Name,
				)
			}
			terminal := ops[terminalBlock.Ops[0]]
			if !conditionalDeferredTryThrowV1(terminal, source) {
				return nil, fmt.Errorf("plir verifier: %s forged conditional try error terminal", fn.Name)
			}
			group.terminal = terminal.ID
		} else if kind == "return" || kind == "throw" {
			block := blocks[continuation]
			if len(block.Ops) != 1 || len(block.Succs) != 0 {
				return nil, fmt.Errorf(
					"plir verifier: %s conditional terminal continuation is not exact",
					fn.Name,
				)
			}
			terminal := ops[block.Ops[0]]
			if string(terminal.Kind) != kind || terminal.Source != source || terminal.ID != group.after {
				return nil, fmt.Errorf("plir verifier: %s conditional terminal source disagrees", fn.Name)
			}
			group.terminal = terminal.ID
		} else {
			if kind != "block" && kind != "break" && kind != "continue" {
				return nil, fmt.Errorf("plir verifier: %s unsupported conditional exit kind", fn.Name)
			}
			var original []string
			for _, id := range blocks[group.root].Ops {
				op := ops[id]
				if !strings.HasPrefix(op.Note, conditionalDeferredGuardPrefixV1) &&
					!strings.HasPrefix(op.Note, conditionalDeferredExitPrefixV1) {
					original = append(original, id)
				}
			}
			if group.after == "" && len(original) != 0 ||
				group.after != "" && (len(original) == 0 || original[len(original)-1] != group.after) {
				return nil, fmt.Errorf("plir verifier: %s conditional lexical anchor disagrees", fn.Name)
			}
		}
		// Collect the whole current group, including ordinary direct defers
		// and automatic cleanup. Never include an earlier lexical corridor.
		nodes, err := conditionalDeferredCleanupCorridorV1(fn, blocks, ops, pairs, group)
		if err != nil {
			return nil, err
		}
		group.nodes = nodes
		for index, action := range fn.CleanupPlan {
			if !nodes[action.Block] {
				continue
			}
			if action.Source != group.source || action.AfterOp != "" || action.ReleaseBindingID == "" {
				return nil, fmt.Errorf(
					"plir verifier: %s conditional cleanup group contains another exit",
					fn.Name,
				)
			}
			group.actions = append(group.actions, index)
		}
		if len(group.actions) < 2 {
			return nil, fmt.Errorf("plir verifier: %s empty conditional cleanup group", fn.Name)
		}
		groups[continuation] = group
	}
	return groups, nil
}

// Authenticate every generated edge, including direct steps before and after
// a diamond. Ordinary source roots keep their AST-owned incoming edges, which
// the checked-source walk authenticates separately.
func conditionalDeferredCleanupCorridorV1(
	fn Function,
	blocks map[string]BasicBlock,
	ops map[string]Operation,
	pairs map[string][]CleanupAction,
	group conditionalDeferredCleanupGroupV1,
) (map[string]bool, error) {
	fail := func() (map[string]bool, error) {
		return nil, fmt.Errorf(
			"plir verifier: %s conditional cleanup corridor has an inexact entrance or edge",
			fn.Name,
		)
	}
	nodes := map[string]bool{}
	guards := map[string]bool{}
	directSource := ""
	for _, action := range fn.CleanupPlan {
		if action.Source == group.source && action.DeferredArm == "then" &&
			containsString(group.guards, action.DeferredConditionOp) {
			directSource = ops[action.DeferredConditionOp].Source
			break
		}
	}
	if directSource == "" || blocks[group.root].Exit {
		return fail()
	}
	current := group.root
	for {
		block, found := blocks[current]
		if !found || nodes[current] {
			return fail()
		}
		nodes[current] = true
		guardID := ""
		if len(block.Ops) != 0 {
			last := block.Ops[len(block.Ops)-1]
			if len(pairs[last]) == 2 {
				guardID = last
			}
		}
		if current != group.root &&
			(block.Entry || block.Exit || len(block.Ops) != 0 &&
				(guardID == "" || !equalStrings(block.Ops, []string{guardID}))) {
			return fail()
		}
		if guardID != "" {
			pair := pairs[guardID]
			guard := ops[guardID]
			if !containsString(group.guards, guardID) || guards[guardID] || guard.Block != current ||
				len(block.Succs) != 2 || !containsString(block.Succs, pair[0].Block) ||
				!containsString(block.Succs, pair[1].Block) {
				return fail()
			}
			guards[guardID] = true
			left, right := blocks[pair[0].Block], blocks[pair[1].Block]
			if nodes[left.ID] || nodes[right.ID] || left.Entry || left.Exit || right.Entry || right.Exit ||
				!equalStrings(left.Preds, []string{current}) || !equalStrings(right.Preds, []string{current}) ||
				len(left.Succs) != 1 || !equalStrings(left.Succs, right.Succs) {
				return fail()
			}
			nodes[left.ID], nodes[right.ID] = true, true
			join := blocks[left.Succs[0]]
			if join.Kind != "defer_join" || join.Source != guard.Source || join.Entry || join.Exit ||
				len(join.Preds) != 2 || !containsString(join.Preds, left.ID) ||
				!containsString(join.Preds, right.ID) {
				return fail()
			}
			current = join.ID
			continue
		}
		if len(block.Succs) != 1 {
			return fail()
		}
		next := blocks[block.Succs[0]]
		if !equalStrings(next.Preds, []string{current}) || next.Entry {
			return fail()
		}
		if next.ID == group.continuation {
			if next.Kind != "defer_continue" || len(guards) != len(group.guards) {
				return fail()
			}
			// Actions never execute in the original source root or first
			// continuation. Keep only the generated cleanup nodes.
			delete(nodes, group.root)
			return nodes, nil
		}
		if next.Kind != "defer_cleanup" || next.Source != directSource || next.Exit {
			return fail()
		}
		current = next.ID
	}
}

// Cleanup actions execute at block entry. Require their exact ordered
// placement, including a direct step that also contains the next Bool guard.
// The source walk checks the registered LIFO multiset before calling this gate.
func conditionalDeferredCleanupActionCorridorsV1(
	fn Function,
	blocks map[string]BasicBlock,
	ops map[string]Operation,
	pairs map[string][]CleanupAction,
	groups map[string]conditionalDeferredCleanupGroupV1,
) error {
	fail := func() error {
		return fmt.Errorf(
			"plir verifier: %s conditional cleanup actions do not match the exact corridor",
			fn.Name,
		)
	}
	for _, group := range groups {
		byBlock := map[string][]int{}
		for _, index := range group.actions {
			action := fn.CleanupPlan[index]
			byBlock[action.Block] = append(byBlock[action.Block], index)
		}
		var ordered []int
		current := group.root
		for {
			block := blocks[current]
			at := byBlock[current]
			if block.Kind == "defer_cleanup" {
				if len(at) != 1 || fn.CleanupPlan[at[0]].DeferredSource != "" {
					return fail()
				}
				ordered = append(ordered, at[0])
			} else if len(at) != 0 {
				return fail()
			}
			guardID := ""
			if len(block.Ops) != 0 {
				last := block.Ops[len(block.Ops)-1]
				if len(pairs[last]) == 2 {
					guardID = last
				}
			}
			if guardID != "" {
				pair := pairs[guardID]
				for _, action := range pair {
					arm := byBlock[action.Block]
					if len(arm) != 1 || fn.CleanupPlan[arm[0]].DeferredConditionOp != guardID {
						return fail()
					}
					ordered = append(ordered, arm[0])
				}
				current = blocks[pair[0].Block].Succs[0]
				continue
			}
			next := block.Succs[0] // The exact finite corridor was checked first.
			if next == group.continuation {
				break
			}
			current = next
		}
		if len(ordered) != len(group.actions) {
			return fail()
		}
		for index := range ordered {
			if ordered[index] != group.actions[index] {
				return fail()
			}
		}
	}
	return nil
}

// CheckedFunctionHasConditionalDeferredOwnedSliceV1 selects the required
// source bridge even if untrusted PLIR removed every optional marker.
func CheckedFunctionHasConditionalDeferredOwnedSliceV1(checked semantics.CheckedFunc) bool {
	var has func([]frontend.Stmt) bool
	has = func(body []frontend.Stmt) bool {
		for _, stmt := range body {
			switch value := stmt.(type) {
			case *frontend.DeferStmt:
				if _, closed := semantics.CheckedConditionalDeferredOwnedSliceV1(checked, value); closed {
					return true
				}
			case *frontend.IfStmt:
				if has(value.Then) || has(value.Else) {
					return true
				}
			case *frontend.IfLetStmt:
				if has(value.Then) || has(value.Else) {
					return true
				}
			case *frontend.MatchStmt:
				for _, arm := range value.Cases {
					if has(arm.Body) {
						return true
					}
				}
			case *frontend.WhileStmt:
				if has(value.Body) {
					return true
				}
			case *frontend.ForRangeStmt:
				if has(value.Body) {
					return true
				}
			case *frontend.IslandStmt:
				if has(value.Body) {
					return true
				}
			case *frontend.UnsafeStmt:
				if has(value.Body) {
					return true
				}
			}
		}
		return false
	}
	return checked.Decl != nil && has(checked.Decl.Body)
}

// ConditionalDeferredSourceContextV1 owns one genuine same-call context.
// Its private canonical state cannot be supplied by candidate PLIR.
type ConditionalDeferredSourceContextV1 struct {
	canonical *canonicalBuilderContextV1
}

func NewConditionalDeferredSourceContextV1(
	source *semantics.CheckedProgram,
) (*ConditionalDeferredSourceContextV1, error) {
	canonical, err := newCanonicalBuilderContextV1(source)
	if err != nil {
		return nil, err
	}
	return &ConditionalDeferredSourceContextV1{canonical: canonical}, nil
}

func conditionalDeferredOriginalFunctionV1(
	source *semantics.CheckedProgram, checked semantics.CheckedFunc, fn Function,
) (semantics.CheckedFunc, error) {
	if source == nil || checked.Decl == nil {
		return semantics.CheckedFunc{}, fmt.Errorf(
			"plir: conditional deferred cleanup has no genuine checked function signature or source context",
		)
	}
	var original semantics.CheckedFunc
	matches, names := 0, 0
	for _, candidate := range source.Funcs {
		if candidate.Name != checked.Name || candidate.Module != checked.Module {
			continue
		}
		names++
		if candidate.Decl == checked.Decl {
			original, matches = candidate, matches+1
		}
	}
	if matches != 1 || names != 1 || original.Decl == nil ||
		fn.Name != original.Name || fn.Module != original.Module {
		return semantics.CheckedFunc{}, fmt.Errorf(
			"plir: conditional deferred cleanup has no unique original checked Decl/name/module",
		)
	}
	return original, nil
}

// One canonical function is replayed. No public program build, verifier,
// lower entry, candidate-derived source subset or previous cache is involved.
func replayCanonicalCheckedFunctionV1(
	context *ConditionalDeferredSourceContextV1, checked semantics.CheckedFunc, fn Function,
) (semantics.CheckedFunc, Function, error) {
	original, err := conditionalDeferredOriginalFunctionV1(context.canonical.checked, checked, fn)
	if err != nil {
		return semantics.CheckedFunc{}, Function{}, err
	}
	loopCandidate, checkedLoopCandidate :=
		semantics.CheckedLoopCurrentOwnerCandidateV1(original, context.canonical.checked.Types)
	reference, err := context.canonical.buildFunctionV1(original, loopCandidate, checkedLoopCandidate)
	if err != nil {
		return semantics.CheckedFunc{}, Function{}, err
	}
	if reference.ReleaseUnsupported != nil {
		return semantics.CheckedFunc{}, Function{}, fmt.Errorf(
			"plir: %s conditional deferred cleanup source replay is quarantined",
			original.Name,
		)
	}
	return original, reference, nil
}

func conditionalDeferredSourceCleanupIdentityV1(fn, reference Function) error {
	identityError := func() error {
		return fmt.Errorf(
			"plir: %s conditional deferred cleanup source cleanup inventory identity disagrees with "+
				"required-site multiset or complete checked LIFO group",
			fn.Name,
		)
	}
	if len(fn.CleanupPlan) != len(reference.CleanupPlan) {
		return identityError()
	}
	for index, expected := range reference.CleanupPlan {
		action := fn.CleanupPlan[index]
		if action.Kind != expected.Kind || action.OwnerPath != expected.OwnerPath ||
			action.Source != expected.Source || action.Order != expected.Order ||
			action.ReleaseBindingID != expected.ReleaseBindingID ||
			action.ReleaseDescriptorID != expected.ReleaseDescriptorID ||
			!equalStrings(action.GuardIDs, expected.GuardIDs) ||
			action.DeferredSource != expected.DeferredSource || action.DeferredArm != expected.DeferredArm {
			return identityError()
		}
	}
	return nil
}

// Trusted pair Orders identify a genuine current exit. Its complete bound
// inventory is projected before candidate placement is considered. Legacy
// non-binding rows keep full identity checks but are not split members.
func conditionalDeferredSourceCleanupInventoryV1(
	fn, reference Function, groups map[string]conditionalDeferredCleanupGroupV1,
) (map[string]conditionalDeferredCleanupGroupV1, map[string]ReleaseBindingV1, error) {
	_, _, _, referenceGroups, err := conditionalDeferredShapeV1(reference)
	if err != nil {
		return nil, nil, err
	}
	if len(groups) != len(referenceGroups) {
		return nil, nil, fmt.Errorf(
			"plir: %s conditional deferred cleanup required-site multiset differs from source replay",
			fn.Name,
		)
	}
	byOrder := map[int]string{}
	for occurrence, group := range referenceGroups {
		for _, index := range group.actions {
			action := reference.CleanupPlan[index]
			if action.DeferredSource != "" {
				if byOrder[action.Order] != "" {
					return nil, nil, fmt.Errorf(
						"plir: %s conditional deferred cleanup source replay has ambiguous pair orders",
						fn.Name,
					)
				}
				byOrder[action.Order] = occurrence
			}
		}
	}
	bindings := map[string]ReleaseBindingV1{}
	for _, binding := range reference.ReleaseBindings {
		bindings[binding.ID] = binding
	}
	consumed := map[string]bool{}
	for continuation, group := range groups {
		occurrence := ""
		for _, action := range fn.CleanupPlan {
			if action.DeferredSource == "" || !containsString(group.guards, action.DeferredConditionOp) {
				continue
			}
			expected := byOrder[action.Order]
			if expected == "" || occurrence != "" && occurrence != expected {
				return nil, nil, fmt.Errorf(
					"plir: %s conditional deferred cleanup pair is outside its source occurrence",
					fn.Name,
				)
			}
			occurrence = expected
		}
		trusted, found := referenceGroups[occurrence]
		if !found || consumed[occurrence] || trusted.source != group.source {
			return nil, nil, fmt.Errorf(
				"plir: %s conditional deferred cleanup required-site multiset differs from source replay",
				fn.Name,
			)
		}
		var required []int
		for index, action := range reference.CleanupPlan {
			if action.Source == trusted.source && action.ReleaseBindingID != "" {
				required = append(required, index)
			}
		}
		if len(required) != len(trusted.actions) {
			return nil, nil, fmt.Errorf(
				"plir: %s conditional deferred cleanup source replay has ambiguous exit inventory",
				fn.Name,
			)
		}
		for offset, index := range required {
			if trusted.actions[offset] != index {
				return nil, nil, fmt.Errorf(
					"plir: %s conditional deferred cleanup source replay has inexact exit inventory",
					fn.Name,
				)
			}
			actual := fn.CleanupPlan[index]
			if !group.nodes[actual.Block] || actual.AfterOp != "" ||
				actual.DeferredSource != "" && !containsString(group.guards, actual.DeferredConditionOp) {
				return nil, nil, fmt.Errorf(
					"plir: %s conditional deferred cleanup source cleanup inventory escaped its exact corridor",
					fn.Name,
				)
			}
			if bindings[actual.ReleaseBindingID].ValueID == "" {
				return nil, nil, fmt.Errorf(
					"plir: %s conditional deferred cleanup source replay has no current binding",
					fn.Name,
				)
			}
		}
		if len(required) != len(group.actions) {
			return nil, nil, fmt.Errorf(
				"plir: %s conditional deferred cleanup source cleanup inventory escaped its exact corridor",
				fn.Name,
			)
		}
		for index := range required {
			if group.actions[index] != required[index] {
				return nil, nil, fmt.Errorf(
					"plir: %s conditional deferred cleanup source cleanup inventory has inexact placement/order",
					fn.Name,
				)
			}
		}
		group.actions = required
		groups[continuation] = group
		consumed[occurrence] = true
	}
	return groups, bindings, nil
}

// CheckedConditionalDeferredOwnedSliceSourcesV1 authenticates every source
// action before placement. Source occurrences and required scalar reads are
// independent of candidate labels and optional snapshot/orphan metadata.
func CheckedConditionalDeferredOwnedSliceSourcesV1(
	checked semantics.CheckedFunc,
	fn Function,
	source *semantics.CheckedProgram,
	prepared ...*ConditionalDeferredSourceContextV1,
) (map[string]semantics.ConditionalDeferredOwnedSliceV1, error) {
	if source != nil {
		original, err := conditionalDeferredOriginalFunctionV1(source, checked, fn)
		if err != nil {
			return nil, err
		}
		checked = original
	}
	if !CheckedFunctionHasConditionalDeferredOwnedSliceV1(checked) {
		for _, action := range fn.CleanupPlan {
			if action.DeferredSource != "" || action.DeferredArm != "" || action.DeferredConditionOp != "" {
				return nil, fmt.Errorf(
					"plir: %s conditional cleanup required-site multiset has no checked registration",
					fn.Name,
				)
			}
		}
		for _, op := range fn.Ops {
			if strings.HasPrefix(op.Note, conditionalDeferredGuardPrefixV1) ||
				strings.HasPrefix(op.Note, conditionalDeferredExitPrefixV1) {
				return nil, fmt.Errorf(
					"plir: %s conditional cleanup required-site multiset has no checked registration",
					fn.Name,
				)
			}
		}
		if err := VerifyConditionalDeferredOwnedSlicesV1(fn); err != nil {
			return nil, err
		}
		return map[string]semantics.ConditionalDeferredOwnedSliceV1{}, nil
	}
	original, err := conditionalDeferredOriginalFunctionV1(source, checked, fn)
	if err != nil {
		return nil, err
	}
	checked = original
	if source.Types == nil {
		return nil, fmt.Errorf(
			"plir: %s conditional deferred cleanup has no genuine checked Types",
			fn.Name,
		)
	}
	if _, found := source.FuncSigs[checked.Name]; !found {
		return nil, fmt.Errorf(
			"plir: %s conditional deferred cleanup has no genuine checked function signature",
			fn.Name,
		)
	}
	if len(prepared) > 1 {
		return nil, fmt.Errorf(
			"plir: %s conditional deferred cleanup has ambiguous source contexts",
			fn.Name,
		)
	}
	var context *ConditionalDeferredSourceContextV1
	if len(prepared) == 1 {
		context = prepared[0]
		if context == nil || context.canonical == nil || context.canonical.checked != source {
			return nil, fmt.Errorf(
				"plir: %s conditional deferred cleanup context is not its genuine checked source",
				fn.Name,
			)
		}
	} else {
		context, err = NewConditionalDeferredSourceContextV1(source)
		if err != nil {
			return nil, err
		}
	}
	var reference Function
	checked, reference, err = replayCanonicalCheckedFunctionV1(context, checked, fn)
	if err != nil {
		return nil, err
	}
	if err := conditionalDeferredSourceCleanupIdentityV1(fn, reference); err != nil {
		return nil, err
	}
	blocks, ops, _, groups, err := conditionalDeferredShapeV1(fn)
	if err != nil {
		return nil, err
	}
	groups, sourceBindings, err := conditionalDeferredSourceCleanupInventoryV1(fn, reference, groups)
	if err != nil {
		return nil, err
	}
	walk := conditionalDeferredSourceWalkV1{
		checked: checked, fn: fn, types: source.Types, funcs: source.FuncSigs, blocks: blocks, ops: ops,
		groups: groups, sourceBindings: sourceBindings, reference: reference,
		tryOccurrences: map[string]bool{}, tryAnchors: map[string]bool{},
		consumed: map[string]bool{}, edges: map[string]map[string]bool{},
		sources: map[string]semantics.ConditionalDeferredOwnedSliceV1{},
	}
	entry := ""
	for _, block := range fn.Blocks {
		if block.Entry {
			if entry != "" || block.Source != sourceString(checked.Decl.Pos) {
				return nil, fmt.Errorf("plir: %s ambiguous checked entry", fn.Name)
			}
			entry = block.ID
		}
	}
	if entry == "" {
		return nil, fmt.Errorf("plir: %s missing checked entry", fn.Name)
	}
	for _, group := range groups {
		for node := range group.nodes {
			for _, next := range blocks[node].Succs {
				walk.edge(node, next)
			}
		}
		for _, next := range blocks[group.root].Succs {
			walk.edge(group.root, next)
		}
	}
	walk.block(checked.Decl.Body, checked.Decl.Pos, releaseCleanupPointV1{block: entry}, nil, nil)
	if walk.err != nil {
		return nil, walk.err
	}
	tryCount := 0
	for _, block := range reference.Blocks {
		if block.Kind == "try_error" {
			tryCount++
		}
	}
	if len(walk.tryOccurrences) != tryCount {
		return nil, fmt.Errorf(
			"plir: %s conditional cleanup checked try occurrence multiset disagrees",
			fn.Name,
		)
	}
	if len(walk.consumed) != len(groups) {
		return nil, fmt.Errorf("plir: %s conditional cleanup required-site multiset disagrees", fn.Name)
	}
	if err := walk.verifyAnchors(); err != nil {
		return nil, err
	}
	if err := VerifyConditionalDeferredOwnedSlicesV1(fn); err != nil {
		return nil, err
	}
	return walk.sources, nil
}

type conditionalDeferredCheckedActionV1 struct {
	owner    string
	deferred string
	arm      string
}

type conditionalDeferredCheckedLoopV1 struct {
	deferStart int
	header     string
	after      string
}

type conditionalDeferredSourceWalkV1 struct {
	checked        semantics.CheckedFunc
	fn             Function
	types          map[string]*semantics.TypeInfo
	funcs          map[string]semantics.FuncSig
	edges          map[string]map[string]bool
	blocks         map[string]BasicBlock
	ops            map[string]Operation
	groups         map[string]conditionalDeferredCleanupGroupV1
	reference      Function
	tryOccurrences map[string]bool
	tryAnchors     map[string]bool
	sourceBindings map[string]ReleaseBindingV1
	consumed       map[string]bool
	sources        map[string]semantics.ConditionalDeferredOwnedSliceV1
	err            error
}

func (w *conditionalDeferredSourceWalkV1) fail(detail string) {
	if w.err == nil {
		w.err = fmt.Errorf("plir: %s conditional deferred cleanup %s", w.fn.Name, detail)
	}
}

func (w *conditionalDeferredSourceWalkV1) namedBlock(kind string, pos frontend.Position) string {
	id := ""
	for _, block := range w.fn.Blocks {
		if block.Kind != kind || block.Source != sourceString(pos) {
			continue
		}
		if id != "" {
			w.fail("has an ambiguous checked CFG block")
			return ""
		}
		id = block.ID
	}
	if id == "" {
		w.fail("has no checked CFG block")
	}
	return id
}

// Original operations retain their IDs when cleanup splitting moves them.
// Generated guards/copies are excluded from the source walk's point anchor.
func (w *conditionalDeferredSourceWalkV1) advance(
	point releaseCleanupPointV1, pos frontend.Position,
) releaseCleanupPointV1 {
	var last Operation
	for _, op := range w.fn.Ops {
		if op.Source == sourceString(pos) && op.Kind != OpReturn && op.Kind != OpThrow &&
			!strings.HasPrefix(op.Note, conditionalDeferredGuardPrefixV1) &&
			!strings.HasPrefix(op.Note, conditionalDeferredExitPrefixV1) {
			last = op
		}
	}
	if last.ID == "" {
		return point
	}
	if last.Block != point.block ||
		point.after != "" && point.after != last.ID &&
			!conditionalDeferredOperationBeforeV1(w.blocks[point.block], point.after, last.ID) {
		w.fail("operation is outside its checked scope/branch occurrence")
		return point
	}
	return releaseCleanupPointV1{block: last.Block, after: last.ID}
}

func (w *conditionalDeferredSourceWalkV1) edge(from, to string) {
	if from == "" || to == "" || !containsString(w.blocks[from].Succs, to) {
		w.fail("continuation is outside its checked CFG edge")
		return
	}
	if w.edges[from] == nil {
		w.edges[from] = map[string]bool{}
	}
	w.edges[from][to] = true
}

func (w *conditionalDeferredSourceWalkV1) verifyAnchors() error {
	anchors := map[string]bool{}
	for anchor := range w.tryAnchors {
		anchors[anchor] = true
	}
	for _, group := range w.groups {
		anchors[group.root], anchors[group.continuation] = true, true
	}
	for anchor := range anchors {
		var predecessors, successors []string
		for from, edges := range w.edges {
			if edges[anchor] {
				predecessors = append(predecessors, from)
			}
		}
		for to := range w.edges[anchor] {
			successors = append(successors, to)
		}
		sort.Strings(predecessors)
		sort.Strings(successors)
		actualPreds := append([]string(nil), w.blocks[anchor].Preds...)
		actualSuccs := append([]string(nil), w.blocks[anchor].Succs...)
		sort.Strings(actualPreds)
		sort.Strings(actualSuccs)
		if !equalStrings(predecessors, actualPreds) || !equalStrings(successors, actualSuccs) {
			return fmt.Errorf(
				"plir: %s conditional deferred cleanup checked source anchor has an inexact entrance or edge",
				w.fn.Name,
			)
		}
	}
	return nil
}

// Use the genuine checked signature, just as the builder does. PLIR block
// presence or its self-declared summary cannot select an inout fallthrough.
func (w *conditionalDeferredSourceWalkV1) ownsInoutRelease() bool {
	if !w.checked.CanonicalAggregateReleaseV1 || w.checked.Decl == nil {
		return false
	}
	sig, found := w.funcs[w.checked.Name]
	if !found {
		w.fail("has no genuine checked function signature")
		return false
	}
	for index := range w.checked.Decl.Params {
		if semantics.InoutOwnedReleaseWritebackV1(sig, index) {
			return true
		}
	}
	return false
}

func (w *conditionalDeferredSourceWalkV1) register(
	stmt *frontend.DeferStmt, active []conditionalDeferredCheckedActionV1,
) []conditionalDeferredCheckedActionV1 {
	active = append([]conditionalDeferredCheckedActionV1(nil), active...)
	if shape, closed := semantics.CheckedConditionalDeferredOwnedSliceV1(w.checked, stmt); closed {
		source := sourceString(stmt.At)
		if _, duplicate := w.sources[source]; duplicate {
			w.fail("has an ambiguous checked registration")
		}
		w.sources[source] = shape
		return append(active, conditionalDeferredCheckedActionV1{owner: shape.Owner, deferred: source})
	}
	var direct []conditionalDeferredCheckedActionV1
	for _, nested := range stmt.Body {
		drop, ok := nested.(*frontend.DropStmt)
		if !ok {
			w.fail("has an unsupported checked deferred body")
			return active
		}
		paths := w.checked.AggregateDropOwners[drop]
		if len(paths) == 0 {
			path := drop.OwnerPath
			if path == "" {
				path = exprPath(drop.Value)
			}
			paths = []string{path}
		}
		for _, path := range paths {
			if path == "" {
				w.fail("has no checked direct owner")
				return active
			}
			direct = append(direct, conditionalDeferredCheckedActionV1{owner: path})
		}
	}
	for index := len(direct) - 1; index >= 0; index-- {
		active = append(active, direct[index])
	}
	return active
}

func conditionalDeferredCheckedOrderV1(active []conditionalDeferredCheckedActionV1) (
	[]conditionalDeferredCheckedActionV1, bool,
) {
	var order []conditionalDeferredCheckedActionV1
	conditional := false
	for index := len(active) - 1; index >= 0; index-- {
		action := active[index]
		if action.deferred == "" {
			order = append(order, action)
			continue
		}
		conditional = true
		action.arm = "then"
		order = append(order, action)
		action.arm = "else"
		order = append(order, action)
	}
	return order, conditional
}

func (w *conditionalDeferredSourceWalkV1) site(
	kind string, pos frontend.Position, point releaseCleanupPointV1,
	active []conditionalDeferredCheckedActionV1, expression frontend.Expr, terminalID, target string,
) releaseCleanupPointV1 {
	order, conditional := conditionalDeferredCheckedOrderV1(active)
	if !conditional {
		return point
	}
	source := kind + "@" + sourceString(pos)
	anchor := point.after
	if terminalID != "" {
		anchor = terminalID
	}
	var group conditionalDeferredCleanupGroupV1
	for _, candidate := range w.groups {
		if candidate.source != source || candidate.root != point.block || candidate.after != anchor {
			continue
		}
		if group.continuation != "" || w.consumed[candidate.continuation] {
			w.fail("has a duplicated checked exit occurrence")
			return point
		}
		group = candidate
	}
	if group.continuation == "" {
		w.fail("required-site multiset does not match its checked exit occurrence")
		return point
	}
	var deferred []CleanupAction
	for _, index := range group.actions {
		action := w.fn.CleanupPlan[index]
		if action.Kind == cleanupKindDeferredOwned {
			deferred = append(deferred, action)
		}
	}
	if len(deferred) != len(order) {
		w.fail("does not retain its complete checked LIFO group")
		return point
	}
	for index, expected := range order {
		action := deferred[index]
		if action.OwnerPath != expected.owner || action.DeferredSource != expected.deferred ||
			action.DeferredArm != expected.arm {
			w.fail("does not retain its complete checked LIFO group")
			return point
		}
		if expected.deferred == "" {
			continue
		}
		shape := w.sources[expected.deferred]
		guard := w.ops[action.DeferredConditionOp]
		if guard.Source != sourceString(shape.Branch.At) ||
			!equalStrings(guard.Inputs, []string{conditionalDeferredConditionInputV1(shape)}) {
			w.fail("does not match checked source")
			return point
		}
	}
	if terminalID != "" {
		if group.terminal != terminalID {
			w.fail("terminal is outside its checked exit occurrence")
			return point
		}
		w.exitInput(group, w.ops[terminalID], expression)
	} else if target != "" {
		continuation := w.blocks[group.continuation]
		if len(continuation.Ops) != 0 || !equalStrings(continuation.Succs, []string{target}) {
			w.fail("loop exit is outside its checked loop frame")
			return point
		}
	}
	w.consumed[group.continuation] = true
	return releaseCleanupPointV1{block: group.continuation}
}

func (w *conditionalDeferredSourceWalkV1) exitInput(
	group conditionalDeferredCleanupGroupV1, terminal Operation, expression frontend.Expr,
) {
	expected := exprPath(expression)
	if len(terminal.Inputs) == 0 {
		w.fail("terminal has no checked expression input")
		return
	}
	// Match the builder's actual result binding. An owned call may produce
	// alloc_intent:$return/$throw, rather than a ValueLocal result.
	if attempt, directTry := expression.(*frontend.TryExpr); directTry {
		// An adopted aggregate may carry its result on leaf outputs, not
		// the written $return root. The genuine replay terminal is the
		// authority after the exact call/outcome occurrence was consumed.
		var expectedTerminal Operation
		for _, op := range w.reference.Ops {
			if op.ID == terminal.ID {
				expectedTerminal = op
			}
		}
		if !w.tryOccurrences[sourceString(attempt.At)] || len(expectedTerminal.Inputs) == 0 ||
			!reflect.DeepEqual(terminal, expectedTerminal) {
			w.fail("try exit result does not match its checked terminal transfer")
			return
		}
		expected = expectedTerminal.Inputs[0]
	} else if call, wrapped := wrappedCallExpr(expression); wrapped {
		expected = w.callExitInput(group, terminal, call, expected)
		if w.err != nil {
			return
		}
	}
	required := false
	for _, index := range group.actions {
		binding, found := w.sourceBindings[w.fn.CleanupPlan[index].ReleaseBindingID]
		if !found {
			w.fail("has no current cleanup binding")
			return
		}
		required = required || releaseDataflowInputReadsV1(binding.ValueID, []string{expected})
	}
	marked := terminal.DeferredExitOriginalV1 != "" || terminal.DeferredExitStagedV1 != "" ||
		terminal.DeferredExitStageOpV1 != ""
	if required {
		if terminal.DeferredExitOriginalV1 == "" || terminal.DeferredExitStagedV1 == "" ||
			terminal.DeferredExitStageOpV1 == "" {
			w.fail("omits a required checked exit snapshot")
			return
		}
		if terminal.DeferredExitOriginalV1 != expected {
			w.fail("exit copy does not match checked expression")
		}
	} else if marked || terminal.Inputs[0] != expected {
		w.fail("terminal does not match checked expression")
	}
}

func (w *conditionalDeferredSourceWalkV1) callExitInput(
	group conditionalDeferredCleanupGroupV1,
	terminal Operation,
	call *frontend.CallExpr,
	written string,
) string {
	name := "$return"
	if terminal.Kind == OpThrow {
		name = "$throw"
	}
	resolved := call.Name
	if builtin, found := semantics.ResolveBuiltinAlias(resolved); found {
		resolved = builtin
	}
	sourceBuilder := &builder{fn: w.checked, funcs: w.funcs}
	sig, _ := sourceBuilder.funcSigForReleaseCall(call, resolved)
	ref := sig.ReturnReleaseDescriptor
	if ref != nil {
		if ref.Kind != releasecontract.DescriptorRefConcrete || ref.DescriptorID == "" {
			w.fail("owned exit result has no concrete checked descriptor")
			return written
		}
		var result ReleaseBindingV1
		for _, producer := range w.fn.Ops {
			if producer.Source != sourceString(call.At) ||
				!conditionalDeferredBlockDominatesV1(w.blocks, producer.Block, group.root) {
				continue
			}
			for ordinal, output := range producer.Outputs {
				if !releaseOperationValueMatches(output, name) {
					continue
				}
				for _, binding := range w.fn.ReleaseBindings {
					if binding.FunctionID != w.fn.Name || binding.ValueID != output ||
						binding.DescriptorID != ref.DescriptorID ||
						binding.BirthID != fmt.Sprintf("%s:output:%d", producer.ID, ordinal) {
						continue
					}
					produced := 0
					for _, use := range producer.ReleaseUses {
						if use.Role == ReleaseUseProduce && use.BindingID == binding.ID &&
							use.DescriptorID == binding.DescriptorID {
							produced++
						}
					}
					if produced != 1 || result.ID != "" {
						w.fail("owned exit result has no exact checked producer/binding")
						return written
					}
					result = binding
				}
			}
		}
		if result.ID == "" {
			w.fail("owned exit result has no exact checked producer/binding")
			return written
		}
		transfers := 0
		for _, use := range terminal.ReleaseUses {
			if use.Role == ReleaseUseTransfer && use.BindingID == result.ID &&
				use.DescriptorID == result.DescriptorID {
				transfers++
			}
		}
		if transfers != 1 {
			w.fail("owned exit result has no exact checked transfer")
		}
		return result.ValueID
	}
	// The ordinary builder retains a nonempty written path for an unbound
	// result. Only its empty-path fallback uses local:$return/$throw.
	if written == "" {
		result := valueID(ValueLocal, name)
		producers := 0
		for _, producer := range w.fn.Ops {
			if producer.Source == sourceString(call.At) && containsString(producer.Outputs, result) &&
				conditionalDeferredBlockDominatesV1(w.blocks, producer.Block, group.root) {
				producers++
			}
		}
		if producers != 1 {
			w.fail("exit result has no exact checked producer")
		}
		return result
	}
	return written
}

func (w *conditionalDeferredSourceWalkV1) terminal(
	kind OperationKind,
	pos frontend.Position,
) Operation {
	var terminal Operation
	for _, op := range w.fn.Ops {
		if op.Kind != kind || op.Source != sourceString(pos) {
			continue
		}
		if terminal.ID != "" {
			w.fail("has an ambiguous checked terminal")
			return Operation{}
		}
		terminal = op
	}
	if terminal.ID == "" {
		w.fail("has no checked terminal")
	}
	return terminal
}

func (w *conditionalDeferredSourceWalkV1) block(
	body []frontend.Stmt, pos frontend.Position, point releaseCleanupPointV1,
	active []conditionalDeferredCheckedActionV1, loop *conditionalDeferredCheckedLoopV1,
) (releaseCleanupPointV1, bool) {
	start := len(active)
	active = append([]conditionalDeferredCheckedActionV1(nil), active...)
	stopped := false
	for _, stmt := range body {
		if w.err != nil || stopped {
			break
		}
		point, active, stopped = w.statement(stmt, point, active, loop)
	}
	if !stopped && w.err == nil {
		if len(body) != 0 {
			pos = body[0].Pos()
		}
		point = w.site("block", pos, point, active[start:], nil, "", "")
	}
	return point, stopped
}

func (w *conditionalDeferredSourceWalkV1) branches(
	kind string, pos frontend.Position, then, otherwise []frontend.Stmt,
	point releaseCleanupPointV1, active []conditionalDeferredCheckedActionV1,
	loop *conditionalDeferredCheckedLoopV1,
) (releaseCleanupPointV1, bool) {
	point = w.advance(point, pos)
	thenID := w.namedBlock(kind+"_then", pos)
	join := w.namedBlock(kind+"_join", pos)
	w.edge(point.block, thenID)
	thenEnd, thenStopped := w.block(then, pos, releaseCleanupPointV1{block: thenID}, active, loop)
	if !thenStopped {
		w.edge(thenEnd.block, join)
	}
	elseStopped := false
	hasElse := len(otherwise) != 0 || kind == "if" && w.ownsInoutRelease()
	if hasElse {
		elseID := w.namedBlock(kind+"_else", pos)
		w.edge(point.block, elseID)
		elseEnd, stopped := w.block(otherwise, pos, releaseCleanupPointV1{block: elseID}, active, loop)
		elseStopped = stopped
		if !stopped {
			w.edge(elseEnd.block, join)
		}
	} else {
		w.edge(point.block, join)
	}
	return releaseCleanupPointV1{block: join}, hasElse && thenStopped && elseStopped
}

func (w *conditionalDeferredSourceWalkV1) statement(
	stmt frontend.Stmt, point releaseCleanupPointV1, active []conditionalDeferredCheckedActionV1,
	loop *conditionalDeferredCheckedLoopV1,
) (releaseCleanupPointV1, []conditionalDeferredCheckedActionV1, bool) {
	switch value := stmt.(type) {
	case *frontend.DeferStmt:
		return point, w.register(value, active), false
	case *frontend.ReturnStmt:
		point = w.expression(value.Value, point, active)
		terminal := w.terminal(OpReturn, value.At)
		_, conditional := conditionalDeferredCheckedOrderV1(active)
		if !conditional && terminal.Block != point.block {
			w.fail("return is outside its checked scope/branch occurrence")
		}
		point = w.site("return", value.At, point, active, value.Value, terminal.ID, "")
		return point, active, true
	case *frontend.ThrowStmt:
		point = w.expression(value.Value, point, active)
		terminal := w.terminal(OpThrow, value.At)
		_, conditional := conditionalDeferredCheckedOrderV1(active)
		if !conditional && terminal.Block != point.block {
			w.fail("throw is outside its checked scope/branch occurrence")
		}
		point = w.site("throw", value.At, point, active, value.Value, terminal.ID, "")
		return point, active, true
	case *frontend.LetStmt:
		point = w.expression(value.Value, point, active)
	case *frontend.AssignStmt:
		point = w.expression(value.Value, point, active)
	case *frontend.ExprStmt:
		point = w.expression(value.Expr, point, active)
	case *frontend.PrintStmt:
		point = w.expression(value.Value, point, active)
	case *frontend.FreeStmt:
		point = w.expression(value.Value, point, active)
	case *frontend.DropStmt:
		point = w.expression(value.Value, point, active)
	case *frontend.IfStmt:
		point = w.expression(value.Cond, point, active)
		end, stopped := w.branches("if", value.At, value.Then, value.Else, point, active, loop)
		return end, active, stopped
	case *frontend.IfLetStmt:
		point = w.expression(value.Value, point, active)
		end, stopped := w.branches("if_let", value.At, value.Then, value.Else, point, active, loop)
		return end, active, stopped
	case *frontend.MatchStmt:
		point = w.expression(value.Value, point, active)
		join := w.namedBlock("match_join", value.At)
		closed := semantics.MatchStatementIsClosedV1(value, w.types, w.checked.Module, w.checked.Imports)
		allStopped := closed && len(value.Cases) != 0
		for index, arm := range value.Cases {
			if index != 0 {
				point = releaseCleanupPointV1{block: w.namedBlock("match_test", arm.At)}
			}
			point = w.expression(arm.Guard, point, active)
			body := w.namedBlock("match_case", arm.At)
			w.edge(point.block, body)
			end, stopped := w.block(arm.Body, arm.At, releaseCleanupPointV1{block: body}, active, loop)
			allStopped = allStopped && stopped
			if !stopped {
				w.edge(end.block, join)
			}
			if index+1 < len(value.Cases) {
				w.edge(point.block, w.namedBlock("match_test", value.Cases[index+1].At))
			} else if !closed && w.ownsInoutRelease() {
				fall := w.namedBlock("match_else", value.At)
				w.edge(point.block, fall)
				w.edge(fall, join)
			} else if !closed {
				w.edge(point.block, join)
			}
		}
		if len(value.Cases) == 0 {
			w.edge(point.block, join)
		}
		return releaseCleanupPointV1{block: join}, active, allStopped
	case *frontend.WhileStmt:
		header := w.namedBlock("while_header", value.At)
		body := w.namedBlock("while_body", value.At)
		after := w.namedBlock("while_after", value.At)
		w.edge(point.block, header)
		test := w.expression(value.Cond, releaseCleanupPointV1{block: header}, active)
		w.edge(test.block, body)
		w.edge(test.block, after)
		bodyEnd, stopped := w.block(value.Body, value.At, releaseCleanupPointV1{block: body}, active,
			&conditionalDeferredCheckedLoopV1{deferStart: len(active), header: header, after: after})
		if !stopped {
			w.edge(bodyEnd.block, header)
		}
		return releaseCleanupPointV1{block: after}, active, false
	case *frontend.ForRangeStmt:
		point = w.expression(value.Start, point, active)
		point = w.expression(value.End, point, active)
		point = w.expression(value.Iterable, point, active)
		header := w.namedBlock("for_header", value.At)
		body := w.namedBlock("for_body", value.At)
		after := w.namedBlock("for_after", value.At)
		w.edge(point.block, header)
		w.edge(header, body)
		w.edge(header, after)
		bodyEnd, stopped := w.block(value.Body, value.At, releaseCleanupPointV1{block: body}, active,
			&conditionalDeferredCheckedLoopV1{deferStart: len(active), header: header, after: after})
		if !stopped {
			w.edge(bodyEnd.block, header)
		}
		return releaseCleanupPointV1{block: after}, active, false
	case *frontend.BreakStmt:
		if loop != nil {
			end := w.site("break", value.At, point, active[loop.deferStart:], nil, "", loop.after)
			w.edge(end.block, loop.after)
			return end, active, true
		}
	case *frontend.ContinueStmt:
		if loop != nil {
			end := w.site("continue", value.At, point, active[loop.deferStart:], nil, "", loop.header)
			w.edge(end.block, loop.header)
			return end, active, true
		}
	case *frontend.UnsafeStmt:
		point = w.advance(point, value.At)
		end, stopped := w.block(value.Body, value.At, point, active, loop)
		return end, active, stopped
	case *frontend.IslandStmt:
		point = w.expression(value.Size, point, active)
		end, stopped := w.block(value.Body, value.At, point, active, loop)
		return end, active, stopped
	}
	return w.advance(point, stmt.Pos()), active, false
}

func (w *conditionalDeferredSourceWalkV1) expression(
	expression frontend.Expr, point releaseCleanupPointV1, active []conditionalDeferredCheckedActionV1,
) releaseCleanupPointV1 {
	if expression == nil || w.err != nil {
		return point
	}
	switch value := expression.(type) {
	case *frontend.CallExpr:
		for _, arg := range value.Args {
			point = w.expression(arg, point, active)
		}
	case *frontend.BinaryExpr:
		point = w.expression(value.Left, point, active)
		if value.Op == frontend.TokenAmpAmp || value.Op == frontend.TokenPipePipe {
			kind := "and"
			if value.Op == frontend.TokenPipePipe {
				kind = "or"
			}
			rhs := w.namedBlock(kind+"_rhs", value.At)
			join := w.namedBlock(kind+"_join", value.At)
			w.edge(point.block, rhs)
			w.edge(point.block, join)
			end := w.expression(value.Right, releaseCleanupPointV1{block: rhs}, active)
			w.edge(end.block, join)
			return releaseCleanupPointV1{block: join}
		}
		point = w.expression(value.Right, point, active)
	case *frontend.UnaryExpr:
		point = w.expression(value.X, point, active)
	case *frontend.TryExpr:
		point = w.expression(value.X, point, active)
		return w.tryOutcome(value, point, active)
	case *frontend.AwaitExpr:
		point = w.expression(value.X, point, active)
	case *frontend.IndexExpr:
		point = w.expression(value.Base, point, active)
		point = w.expression(value.Index, point, active)
	case *frontend.FieldAccessExpr:
		point = w.expression(value.Base, point, active)
	case *frontend.StructLitExpr:
		for _, field := range value.Fields {
			point = w.expression(field.Value, point, active)
		}
	case *frontend.MatchExpr:
		// Each arm can end at a nested expression join. Mirror the
		// canonical builder's real endpoints and its checked closedness.
		point = w.expression(value.Value, point, active)
		join := w.namedBlock("match_join", value.At)
		closed := semantics.MatchExpressionIsClosedV1(value, w.types, w.checked.Module, w.checked.Imports)
		for index, arm := range value.Cases {
			if index != 0 {
				point = releaseCleanupPointV1{block: w.namedBlock("match_test", arm.At)}
			}
			point = w.expression(arm.Guard, point, active)
			body := w.namedBlock("match_case", arm.At)
			w.edge(point.block, body)
			if index+1 < len(value.Cases) {
				w.edge(point.block, w.namedBlock("match_test", value.Cases[index+1].At))
			} else if !closed {
				w.edge(point.block, join)
			}
			end := w.expression(arm.Value, releaseCleanupPointV1{block: body}, active)
			w.edge(end.block, join)
		}
		if len(value.Cases) == 0 {
			w.edge(point.block, join)
		}
		return releaseCleanupPointV1{block: join}
	case *frontend.CatchExpr:
		point = w.expression(value.Call, point, active)
		join := w.namedBlock("catch_join", value.At)
		closed := semantics.CatchExpressionIsClosedV1(value, w.types, w.checked.Module, w.checked.Imports)
		// A returning callee reaches the join without entering an error arm.
		// The error path still begins at the first genuine catch test.
		w.edge(point.block, join)
		test := w.namedBlock("catch_test", value.At)
		w.edge(point.block, test)
		point = releaseCleanupPointV1{block: test}
		for index, arm := range value.Cases {
			if index != 0 {
				point = releaseCleanupPointV1{block: w.namedBlock("catch_test", arm.At)}
			}
			point = w.expression(arm.Guard, point, active)
			body := w.namedBlock("catch_case", arm.At)
			w.edge(point.block, body)
			if index+1 < len(value.Cases) {
				w.edge(point.block, w.namedBlock("catch_test", value.Cases[index+1].At))
			} else if !closed {
				w.edge(point.block, join)
			}
			end := w.expression(arm.Value, releaseCleanupPointV1{block: body}, active)
			w.edge(end.block, join)
		}
		if len(value.Cases) == 0 {
			w.edge(point.block, join)
		}
		return releaseCleanupPointV1{block: join}
	}
	return w.advance(point, expression.Pos())
}

// The actual checked TryExpr selects a fresh replay occurrence. Candidate
// block presence, source labels and self-declared call summaries grant no
// authority. Authenticate the complete direct call and both original edges.
func (w *conditionalDeferredSourceWalkV1) tryOutcome(
	expression *frontend.TryExpr, point releaseCleanupPointV1,
	active []conditionalDeferredCheckedActionV1,
) releaseCleanupPointV1 {
	if w.err != nil {
		return point
	}
	source := sourceString(expression.At)
	var expectedError BasicBlock
	for _, block := range w.reference.Blocks {
		if block.Kind == "try_error" && block.Source == source {
			if expectedError.ID != "" {
				w.fail("has an ambiguous checked try occurrence")
				return point
			}
			expectedError = block
		}
	}
	if expectedError.ID == "" {
		// Preserve the existing raw/unsupported lane. It cannot manufacture
		// aggregate outcome blocks or an authenticated conditional exit.
		for _, block := range w.fn.Blocks {
			if (block.Kind == "try_error" || block.Kind == "try_success") && block.Source == source {
				w.fail("has no genuine checked try occurrence")
				return point
			}
		}
		w.site("try_error", expression.At, point, active, nil, "", "")
		return point
	}
	call, direct := expression.X.(*frontend.CallExpr)
	if !direct || call == nil || len(expectedError.Preds) != 1 || w.tryOccurrences[source] {
		w.fail("has no unique direct checked try occurrence")
		return point
	}
	sourceBuilder := &builder{fn: w.checked, funcs: w.funcs}
	sig, found := sourceBuilder.funcSigForReleaseCall(call, call.Name)
	if !found || sig.ThrowsType == "" {
		w.fail("has no genuine checked throwing signature")
		return point
	}
	var expectedParent BasicBlock
	for _, block := range w.reference.Blocks {
		if block.ID == expectedError.Preds[0] {
			expectedParent = block
		}
	}
	if len(expectedParent.Ops) == 0 {
		w.fail("has no genuine checked try call")
		return point
	}
	var expectedCall Operation
	for _, op := range w.reference.Ops {
		if op.ID == expectedParent.Ops[len(expectedParent.Ops)-1] {
			expectedCall = op
		}
	}
	if expectedCall.Kind != OpCall || expectedCall.Source != sourceString(call.At) ||
		expectedCall.CallDispatch != CallDispatchDirect || expectedCall.CallNoUnwind ||
		expectedCall.CallTarget == "" ||
		point.block != expectedCall.Block ||
		point.after != expectedCall.ID ||
		!reflect.DeepEqual(w.ops[expectedCall.ID], expectedCall) {
		w.fail("try call does not match its genuine checked occurrence/signature")
		return point
	}
	// Replay includes finalized result descriptors, leaves, births and value
	// lifetimes. Keep those identities; error labels cannot move a birth.
	for _, use := range expectedCall.ReleaseUses {
		if use.Role != ReleaseUseProduce {
			continue
		}
		var expected, actual []ReleaseBindingV1
		for _, binding := range w.reference.ReleaseBindings {
			if binding.ID == use.BindingID {
				expected = append(expected, binding)
			}
		}
		for _, binding := range w.fn.ReleaseBindings {
			if binding.ID == use.BindingID {
				actual = append(actual, binding)
			}
		}
		if len(expected) != 1 || !reflect.DeepEqual(actual, expected) {
			w.fail("try result binding does not match its checked success birth")
			return point
		}
	}
	for _, output := range expectedCall.Outputs {
		var expected, actual []Value
		for _, value := range w.reference.Values {
			if value.ID == output {
				expected = append(expected, value)
			}
		}
		for _, value := range w.fn.Values {
			if value.ID == output {
				actual = append(actual, value)
			}
		}
		if !reflect.DeepEqual(actual, expected) {
			w.fail("try result value does not match its checked success birth")
			return point
		}
	}
	errorBlock := w.namedBlock("try_error", expression.At)
	success := w.namedBlock("try_success", expression.At)
	if errorBlock != expectedError.ID || errorBlock == "" || success == "" ||
		!equalStrings(w.blocks[errorBlock].Preds, []string{point.block}) ||
		!equalStrings(w.blocks[success].Preds, []string{point.block}) ||
		len(w.blocks[point.block].Succs) != 2 {
		w.fail("try outcomes do not match their checked source edges")
		return point
	}
	var expectedSuccess string
	for _, block := range w.reference.Blocks {
		if block.Kind == "try_success" && block.Source == source {
			expectedSuccess = block.ID
		}
	}
	if success != expectedSuccess {
		w.fail("try success does not match its checked source occurrence")
		return point
	}
	w.edge(point.block, errorBlock)
	w.edge(point.block, success)
	w.tryAnchors[point.block], w.tryAnchors[errorBlock], w.tryAnchors[success] = true, true, true
	end := w.site(
		"try_error",
		expression.At,
		releaseCleanupPointV1{block: errorBlock},
		active,
		nil,
		"",
		"",
	)
	if w.err != nil {
		return point
	}
	terminalBlock := w.blocks[end.block]
	if len(terminalBlock.Ops) != 1 || len(terminalBlock.Succs) != 0 ||
		!conditionalDeferredTryThrowV1(w.ops[terminalBlock.Ops[0]], source) {
		w.fail("try propagation is outside its exact checked error terminal")
		return point
	}
	// The pure corridor gate already forbids inserted operations. Also bind
	// the original throw ID to the genuine source replay occurrence.
	var expectedThrow Operation
	for _, op := range w.reference.Ops {
		if op.Kind == OpThrow && op.Source == source && conditionalDeferredTryThrowV1(op, source) {
			if expectedThrow.ID != "" {
				w.fail("has an ambiguous checked try terminal")
				return point
			}
			expectedThrow = op
		}
	}
	if expectedThrow.ID == "" || !reflect.DeepEqual(w.ops[terminalBlock.Ops[0]], expectedThrow) {
		w.fail("try propagation does not match its checked terminal occurrence")
		return point
	}
	w.tryOccurrences[source] = true
	return releaseCleanupPointV1{block: success}
}

// The source planner visits every nested arm expression for try_error sites.
// This traversal deliberately does not assert that an unsplit error edge can
// serve as a conditional cleanup corridor.
func (w *conditionalDeferredSourceWalkV1) expressionTrySites(
	expression frontend.Expr, active []conditionalDeferredCheckedActionV1,
) {
	if expression == nil {
		return
	}
	switch value := expression.(type) {
	case *frontend.TryExpr:
		w.expressionTrySites(value.X, active)
		_, conditional := conditionalDeferredCheckedOrderV1(active)
		if conditional {
			w.fail("has an unfinished source-bound try_error exit")
		}
	case *frontend.CallExpr:
		for _, arg := range value.Args {
			w.expressionTrySites(arg, active)
		}
	case *frontend.BinaryExpr:
		w.expressionTrySites(value.Left, active)
		w.expressionTrySites(value.Right, active)
	case *frontend.UnaryExpr:
		w.expressionTrySites(value.X, active)
	case *frontend.AwaitExpr:
		w.expressionTrySites(value.X, active)
	case *frontend.IndexExpr:
		w.expressionTrySites(value.Base, active)
		w.expressionTrySites(value.Index, active)
	case *frontend.FieldAccessExpr:
		w.expressionTrySites(value.Base, active)
	case *frontend.StructLitExpr:
		for _, field := range value.Fields {
			w.expressionTrySites(field.Value, active)
		}
	case *frontend.MatchExpr:
		w.expressionTrySites(value.Value, active)
		for _, arm := range value.Cases {
			w.expressionTrySites(arm.Guard, active)
			w.expressionTrySites(arm.Value, active)
		}
	case *frontend.CatchExpr:
		w.expressionTrySites(value.Call, active)
		for _, arm := range value.Cases {
			w.expressionTrySites(arm.Guard, active)
			w.expressionTrySites(arm.Value, active)
		}
	}
}
