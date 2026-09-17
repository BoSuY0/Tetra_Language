package plir

import (
	"fmt"
	"reflect"
	"strings"
	"unicode"

	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

func hasRawTryMetadataV1(fn Function) bool {
	if hasRawOwnerEntryV1(fn) {
		return true
	}
	for _, op := range fn.Ops {
		if op.CallOutcome != nil || op.Kind == OpTryFailure || op.Kind == OpScopeExit ||
			op.RawMatch != nil || op.RawCall != nil || op.RawBorrow != nil || op.RawAccess != nil ||
			op.Kind == OpRawMatch || op.Kind == OpRawFreed {
			return true
		}
		if fn.ReleaseUnsupported == nil && op.Kind == OpCall && op.CallTarget == "core.allocate_raw" {
			return true
		}
	}
	return false
}

// ReleaseLifecycleHasCanonicalRawTryV1 proves path-local raw owner state.
// Allocation attempts publish their owner only on the success edge. Raw free
// retires its input and publishes a conditional wrapper before later edges.
// Failure and return release every live owner in reverse initialization order.
// Scope exits release a suffix; explicit drop may release any live owner.
// Joins, backedges, transfers and non-raw owners require a different proof.
func ReleaseLifecycleHasCanonicalRawTryV1(fn Function, pool ReleaseDescriptorPoolV1) bool {
	return verifyCanonicalRawTryReleaseV1(fn, pool) == nil
}

func verifyCanonicalRawTryReleaseV1(fn Function, pool ReleaseDescriptorPoolV1) error {
	fail := func(reason string) error {
		return fmt.Errorf("plir verifier: %s raw try lifecycle: %s", fn.Name, reason)
	}
	if fn.ReleaseUnsupported != nil || len(fn.ReleaseBindings) == 0 || !hasRawTryMetadataV1(fn) {
		return fail("missing exceptional ownership graph")
	}
	if fn.Summary != nil && ((fn.Summary.ThrowsType != "" &&
		fn.Summary.ThrowsType != "raw.AllocateError") ||
		fn.Summary.ReturnReleaseDescriptor != nil || fn.Summary.ThrowReleaseDescriptor != nil) {
		return fail("incompatible throwing function summary")
	}
	descriptors := releaseDescriptorsInPool(pool)
	bindings := map[string]ReleaseBindingV1{}
	for _, binding := range fn.ReleaseBindings {
		if err := releasecontract.ValidateReleaseBindingV1(binding, pool); err != nil {
			return err
		}
		if binding.FunctionID != fn.Name || bindings[binding.ID].ID != "" ||
			len(binding.Tokens) != 0 ||
			len(binding.DropFlags) != 0 ||
			(binding.TypeName != "raw.Allocator" && binding.TypeName != "raw.Allocation" &&
				binding.TypeName != "raw.FreeResult") ||
			!semantics.MemoryRawReleaseDescriptorMatchesV1(
				binding.TypeName, descriptors[binding.DescriptorID],
			) {
			return fail("noncanonical local owner")
		}
		bindings[binding.ID] = binding
	}
	blocks := map[string]BasicBlock{}
	entry := ""
	for _, block := range fn.Blocks {
		if block.ID == "" || blocks[block.ID].ID != "" || len(block.Ops) == 0 {
			return fail("invalid block identity")
		}
		blocks[block.ID] = block
		if block.Entry {
			if entry != "" || block.Kind != "entry" || len(block.Preds) != 0 {
				return fail("invalid entry")
			}
			entry = block.ID
		} else if len(block.Preds) != 1 ||
			(block.Kind != "try_success" && block.Kind != "try_failure" &&
				block.Kind != "raw_freed" && block.Kind != "raw_rejected") {
			return fail("join or unsupported block")
		}
	}
	if entry == "" {
		return fail("missing entry")
	}
	if err := verifyCanonicalLoopOperationMembership(fn, blocks); err != nil {
		return err
	}
	ops := map[string]Operation{}
	borrowDefinitions := map[string]string{}
	for _, op := range fn.Ops {
		plain := Operation{
			ID: op.ID, Kind: op.Kind, Block: op.Block, Source: op.Source,
			Inputs: op.Inputs, Outputs: op.Outputs, CallDispatch: op.CallDispatch,
			CallTarget: op.CallTarget, Note: op.Note, ReleaseUses: op.ReleaseUses,
			CallOutcome: op.CallOutcome, RawMatch: op.RawMatch, RawCall: op.RawCall,
			RawBorrow: op.RawBorrow, RawAccess: op.RawAccess,
		}
		if op.ID == "" || op.Source == "" || ops[op.ID].ID != "" || !reflect.DeepEqual(op, plain) {
			return fail("unknown operation metadata")
		}
		ops[op.ID] = op
		if op.RawBorrow != nil {
			if len(op.Outputs) != 1 || borrowDefinitions[op.Outputs[0]] != "" {
				return fail("duplicate or missing raw pointer identity")
			}
			borrowDefinitions[op.Outputs[0]] = op.ID
		}
		if (op.RawMatch != nil) != (op.Kind == OpRawMatch) ||
			op.RawMatch != nil && op.CallOutcome != nil {
			return fail("unbound raw match metadata")
		}
	}
	values := map[string]Value{}
	for _, value := range fn.Values {
		values[value.ID] = value
	}
	entries, err := rawOwnerEntryBindingsV1(fn, bindings)
	if err != nil {
		return fail(err.Error())
	}
	actions := map[string][]CleanupAction{}
	for index, action := range fn.CleanupPlan {
		binding := bindings[action.ReleaseBindingID]
		if action.Order != index || action.Kind != cleanupKindOwnedValue || binding.ID == "" ||
			action.Source == "" || action.ReleaseDescriptorID != binding.DescriptorID ||
			!releaseOperationValueMatches(binding.ValueID, action.OwnerPath) ||
			action.LeafPath != "" || len(action.GuardIDs) != 0 || len(action.AggregateFieldCleanup) != 0 {
			return fail("invalid cleanup action")
		}
		actions[action.Source] = append(actions[action.Source], action)
	}
	cleanupPoints := map[string]bool{}
	cleanup := func(source string, live []string, terminal bool) ([]string, error) {
		if cleanupPoints[source] {
			return nil, fail("duplicate cleanup point")
		}
		cleanupPoints[source] = true
		for _, action := range actions[source] {
			if len(live) == 0 || live[len(live)-1] != action.ReleaseBindingID {
				return nil, fail("cleanup is not the reverse live-owner suffix")
			}
			live = live[:len(live)-1]
		}
		delete(actions, source)
		if terminal && len(live) != 0 {
			return nil, fail("live owner reaches terminal")
		}
		return live, nil
	}
	visited, produced := map[string]bool{}, map[string]bool{}
	sameFrameOwners := map[string]bool{}
	for _, id := range entries {
		produced[id] = true
	}
	attempts, freedValues, ownerCalls := 0, 0, 0
	var walk func(string, []string, rawBorrowStateV1) error
	walk = func(id string, live []string, borrows rawBorrowStateV1) error {
		block, ok := blocks[id]
		if !ok || visited[id] {
			return fail("missing block, join or backedge")
		}
		visited[id] = true
		live = append([]string(nil), live...)
		borrows = borrows.clone()
		for index, opID := range block.Ops {
			op, exists := ops[opID]
			if !exists || op.Block != id {
				return fail("invalid operation membership")
			}
			last := index == len(block.Ops)-1
			handled, err := borrows.verify(op, bindings, values, live, borrowDefinitions)
			if handled || err != nil {
				if err != nil {
					return fail(err.Error())
				}
				if last {
					return fail("unterminated borrowed pointer operation")
				}
				continue
			}
			if op.RawCall != nil {
				consumed, err := verifyRawOwnerCallV3(op, bindings, values, live, fn.Summary)
				if err != nil {
					return fail(err.Error())
				}
				if last {
					return fail("unterminated raw owner call")
				}
				ownerCalls++
				for _, owner := range consumed {
					if sameFrameOwners[owner] {
						return fail("rejected owner cannot transfer from its originating call frame")
					}
					for i, id := range live {
						if id == owner {
							live = append(live[:i], live[i+1:]...)
							break
						}
					}
				}
				continue
			}
			var birth, consumed string
			for _, use := range op.ReleaseUses {
				binding := bindings[use.BindingID]
				if binding.ID == "" || use.DescriptorID != binding.DescriptorID ||
					use.LeafPath != "" || len(use.GuardIDs) != 0 {
					return fail("invalid release use")
				}
				switch use.Role {
				case ReleaseUseProduce:
					if op.Kind == OpRawFreed {
						if birth != "" || produced[binding.ID] || binding.TypeName != "raw.FreeResult" ||
							len(op.Outputs) != 1 || binding.ValueID != op.Outputs[0] ||
							binding.BirthID != op.ID+":output:0" ||
							values[op.Outputs[0]].Type != "raw.FreeResult" {
							return fail("invalid inactive wrapper birth")
						}
						produced[binding.ID], birth = true, binding.ID
						continue
					}
					if op.Kind == OpRawMatch {
						if birth != "" || produced[binding.ID] || binding.TypeName != "raw.Allocation" ||
							len(op.Outputs) != 2 || binding.ValueID != op.Outputs[0] ||
							binding.BirthID != op.ID+":output:0" ||
							values[op.Outputs[0]].Type != "raw.Allocation" ||
							values[op.Outputs[1]].Type != "raw.FreeError" {
							return fail("invalid rejected payload birth")
						}
						produced[binding.ID], birth = true, binding.ID
						sameFrameOwners[binding.ID] = true
						continue
					}
					wantTarget := "core.memrt_allocator"
					if binding.TypeName == "raw.Allocation" {
						wantTarget = "core.allocate_raw"
					} else if binding.TypeName == "raw.FreeResult" {
						wantTarget = "core.free_raw"
					}
					if birth != "" || produced[binding.ID] || op.Kind != OpCall ||
						op.CallTarget != wantTarget || op.CallDispatch != CallDispatchDirect ||
						len(op.Outputs) != 1 || exactReleaseOutputOrdinal(binding.ValueID, op.Outputs) != 0 ||
						binding.BirthID != op.ID+":output:0" ||
						(op.CallOutcome != nil) != (binding.TypeName == "raw.Allocation") {
						return fail("invalid conditional owner birth")
					}
					produced[binding.ID] = true
					birth = binding.ID
				case ReleaseUseConsume:
					if op.Kind == OpRawMatch {
						if consumed != "" || binding.TypeName != "raw.FreeResult" ||
							len(op.Inputs) != 1 || !releaseOperationValueMatches(binding.ValueID, op.Inputs[0]) ||
							!containsString(live, binding.ID) {
							return fail("invalid matched wrapper consumption")
						}
						consumed = binding.ID
						continue
					}
					if consumed != "" || op.Kind != OpCall || op.CallTarget != "core.free_raw" ||
						op.CallDispatch != CallDispatchDirect || op.CallOutcome != nil ||
						binding.TypeName != "raw.Allocation" || len(op.Inputs) != 2 ||
						!releaseOperationValueMatches(binding.ValueID, op.Inputs[0]) ||
						!containsString(live, binding.ID) {
						return fail("invalid raw free input consumption")
					}
					consumed = binding.ID
				case ReleaseUseDrop:
					if op.Kind != OpRelease || len(op.ReleaseUses) != 1 || len(op.Inputs) != 1 ||
						!releaseOperationValueMatches(binding.ValueID, op.Inputs[0]) {
						return fail("invalid explicit owner drop")
					}
					found := -1
					for i, active := range live {
						if active == binding.ID {
							found = i
						}
					}
					if found < 0 {
						return fail("drop before birth or after terminal")
					}
					live = append(live[:found], live[found+1:]...)
				default:
					return fail("unsupported ownership transfer")
				}
			}
			if err := verifyRawTryOwnerOperandsV1(op, bindings, live); err != nil {
				return fail(err.Error())
			}
			switch op.Kind {
			case OpRawFreed:
				if birth == "" || len(op.ReleaseUses) != 1 || len(op.Inputs) != 0 ||
					op.CallDispatch != "" || op.CallTarget != "" || op.Note != "" || op.CallOutcome != nil {
					return fail("invalid inactive constructor operation")
				}
				freedValues++
			case OpRawMatch:
				if consumed == "" || birth == "" || len(op.ReleaseUses) != 2 ||
					op.CallDispatch != "" || op.CallTarget != "" || op.Note != "" {
					return fail("raw match lacks its exact wrapper and returned payload")
				}
			case OpCall:
				if op.CallTarget != "core.cap_mem" && birth == "" {
					return fail("unknown raw lifecycle call")
				}
				if op.CallTarget == "core.free_raw" &&
					(consumed == "" || birth == "" || len(op.ReleaseUses) != 2 ||
						bindings[birth].TypeName != "raw.FreeResult") {
					return fail("raw free lacks its consumed input or conditional wrapper")
				}
			case OpRelease:
				if len(op.ReleaseUses) != 1 || len(op.Outputs) != 0 {
					return fail("unbound raw drop")
				}
			case OpAssign, OpAggregate, OpUnsafe:
				if len(op.ReleaseUses) != 0 {
					return fail("release metadata on ordinary operation")
				}
			case OpScopeExit, OpReturn, OpTryFailure:
				if len(op.ReleaseUses) != 0 || len(op.Outputs) != 0 {
					return fail("release metadata on cleanup point")
				}
				edge := "block"
				if op.Kind == OpReturn {
					edge = "return"
				} else if op.Kind == OpTryFailure {
					edge = "try"
				}
				var err error
				live, err = cleanup(edge+"@"+op.Source, live, op.Kind != OpScopeExit)
				if err != nil {
					return err
				}
				if op.Kind != OpScopeExit && (!last || !block.Exit || len(block.Succs) != 0) {
					return fail("nonterminal exceptional or return edge")
				}
			default:
				return fail("unsupported operation")
			}
			if outcome := op.CallOutcome; outcome != nil {
				if !last || block.Exit || op.Kind != OpCall || birth == "" ||
					outcome.TrySource == "" || outcome.SuccessBlock == outcome.FailureBlock ||
					!sameUniquePLIRIDs(block.Succs, []string{outcome.SuccessBlock, outcome.FailureBlock}) {
					return fail("invalid call outcome edges")
				}
				success, failure := blocks[outcome.SuccessBlock], blocks[outcome.FailureBlock]
				if success.Kind != "try_success" || failure.Kind != "try_failure" ||
					!sameUniquePLIRIDs(success.Preds, []string{id}) ||
					!sameUniquePLIRIDs(failure.Preds, []string{id}) || len(failure.Ops) != 1 ||
					ops[failure.Ops[0]].Kind != OpTryFailure ||
					ops[failure.Ops[0]].Source != outcome.TrySource {
					return fail("unbound exceptional terminal")
				}
				attempts++
				if err := walk(outcome.FailureBlock, live, borrows); err != nil {
					return err
				}
				return walk(outcome.SuccessBlock, append(live, birth), borrows)
			}
			if consumed != "" {
				for i, owner := range live {
					if owner == consumed {
						live = append(live[:i], live[i+1:]...)
						break
					}
				}
			}
			if match := op.RawMatch; match != nil {
				if !last || block.Exit || match.FreedBlock == match.RejectedBlock ||
					!sameUniquePLIRIDs(block.Succs, []string{match.FreedBlock, match.RejectedBlock}) {
					return fail("invalid raw match edges")
				}
				freed, rejected := blocks[match.FreedBlock], blocks[match.RejectedBlock]
				if freed.Kind != "raw_freed" || rejected.Kind != "raw_rejected" ||
					!sameUniquePLIRIDs(freed.Preds, []string{id}) ||
					!sameUniquePLIRIDs(rejected.Preds, []string{id}) {
					return fail("unbound raw match cases")
				}
				if err := walk(match.FreedBlock, live, borrows); err != nil {
					return err
				}
				return walk(match.RejectedBlock, append(live, birth), borrows)
			}
			if birth != "" {
				live = append(live, birth)
			}
			if last && op.Kind != OpReturn && op.Kind != OpTryFailure {
				return fail("block lacks a terminal or outcome split")
			}
		}
		return nil
	}
	if err := walk(entry, entries, rawBorrowStateV1{scopes: []string{"function"}}); err != nil {
		return err
	}
	if attempts+freedValues+ownerCalls+len(entries) == 0 || len(visited) != len(blocks) ||
		len(produced) != len(bindings) || len(actions) != 0 {
		return fail("unreachable or unused lifecycle metadata")
	}
	if attempts > 0 && fn.Summary != nil && fn.Summary.ThrowsType != "raw.AllocateError" {
		return fail("allocation attempt lacks its throwing function boundary")
	}
	return nil
}

func verifyRawTryOwnerOperandsV1(
	op Operation, bindings map[string]ReleaseBindingV1, live []string,
) error {
	for _, binding := range bindings {
		if rawTryOperandsMentionOwnerV1(binding.ValueID, op.Inputs) {
			if op.Kind == OpRelease {
				continue // Its exact drop was checked before removing the live owner.
			}
			argument := -1
			if op.Kind == OpCall && op.CallTarget == "core.allocate_raw" &&
				binding.TypeName == "raw.Allocator" && len(op.Inputs) >= 2 && len(op.Inputs) <= 3 {
				// callInputs omits an inline Layout literal, whose exprPath is
				// empty. The allocator still precedes the final capability input.
				argument = len(op.Inputs) - 2
			}
			if op.Kind == OpCall && op.CallTarget == "core.free_raw" &&
				binding.TypeName == "raw.Allocation" && len(op.Inputs) == 2 {
				argument = 0
			}
			if op.Kind == OpRawMatch && binding.TypeName == "raw.FreeResult" && len(op.Inputs) == 1 {
				argument = 0
			}
			if argument < 0 || !containsString(live, binding.ID) ||
				!releaseOperationValueMatches(binding.ValueID, op.Inputs[argument]) {
				return fmt.Errorf("owner escapes or is read outside its lifetime")
			}
			for i, input := range op.Inputs {
				if i != argument && rawTryOperandsMentionOwnerV1(binding.ValueID, []string{input}) {
					return fmt.Errorf("raw owner appears in an unproved argument")
				}
			}
		}
		if rawTryOperandsMentionOwnerV1(binding.ValueID, op.Outputs) {
			produces := 0
			for _, use := range op.ReleaseUses {
				if use.BindingID == binding.ID && use.Role == ReleaseUseProduce {
					produces++
				}
			}
			if (op.Kind != OpCall && op.Kind != OpRawMatch && op.Kind != OpRawFreed) || produces != 1 {
				return fmt.Errorf("owner has an unproved alias or assignment")
			}
		}
	}
	return nil
}

func rawTryOperandsMentionOwnerV1(owner string, operands []string) bool {
	for _, operand := range operands {
		for _, word := range strings.FieldsFunc(operand, func(r rune) bool {
			return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '_' && r != ':'
		}) {
			if releaseOperationValueMatches(owner, word) {
				return true
			}
		}
	}
	return false
}
