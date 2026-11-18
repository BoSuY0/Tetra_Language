package plir

import (
	"reflect"
	"strings"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/semantics"
)

const ownedStringEmptySuccessorV8 = "owned String checked empty successor v8"

// The compiler's overwrite staging local is separate storage. A later read of
// its aggregate ancestor reads the installed successor, not the staging local.
// Keep exact staging reads and saved views in the alias set. Require the exact
// token move earlier in this same block; all successor liveness checks remain.
func ownedStringSuccessorReadAliasesV8(
	fn Function, group map[string]bool, op Operation, active map[string]bool,
) map[string]bool {
	if !fn.ExplicitMemoryRuntimeV2 {
		return active
	}
	next := active
	for _, binding := range fn.ReleaseBindings {
		if !group[binding.ID] || binding.TypeName != "str" {
			continue
		}
		stage := releaseDataflowValuePathV1(binding.ValueID)
		storage, suffix, staged := strings.Cut(stage, "$overwrite")
		if !staged || suffix == "" || strings.Contains(suffix, ".") ||
			!strings.Contains(storage, ".") {
			continue
		}
		for alias := range active {
			if releaseDataflowValuePathV1(alias) != stage ||
				!ownedStringStageAncestorOnlyV8(stage, storage, op.Inputs) {
				continue
			}
			moved := ownedStringStageMovedBeforeV8(fn, binding.ID, storage, op)
			moved = moved || ownedStringStageStorageBornBeforeReadV10(fn, group, storage, op)
			if moved {
				copy := make(map[string]bool, len(next))
				for id := range next {
					if id != alias {
						copy[id] = true
					}
				}
				next = copy
			}
		}
	}
	return next
}

func ownedStringStageMovedBeforeV8(
	fn Function, bindingID, storage string, at Operation,
) bool {
	ops := make(map[string]Operation, len(fn.Ops))
	for _, op := range fn.Ops {
		ops[op.ID] = op
	}
	for _, block := range fn.Blocks {
		if block.ID != at.Block {
			continue
		}
		moved := false
		for _, id := range block.Ops {
			if id == at.ID {
				return moved
			}
			candidate := ops[id]
			if candidate.Kind != OpAssign || candidate.Block != at.Block ||
				len(candidate.ReleaseUses) != 2 ||
				candidate.ReleaseUses[0].BindingID != bindingID {
				continue
			}
			path, _, exact := ownedStringSuccessorMoveV8(fn, candidate)
			injectedPath, _, injected := ownedStringOptionalInjectionSuccessorV10(fn, candidate)
			moved = moved || exact && path == storage ||
				injected && injectedPath == storage+".value"
		}
	}
	return false
}

func ownedStringStageAncestorOnlyV8(stage, storage string, inputs []string) bool {
	ancestor := false
	for _, input := range inputs {
		path := releaseDataflowValuePathV1(input)
		if path == stage || strings.HasPrefix(path, stage+".") ||
			strings.Contains(input, stage) {
			return false
		}
		ancestor = ancestor || path != "" && strings.HasPrefix(storage, path+".")
	}
	return ancestor
}

func ownedStringHasSuccessorV8(fn Function, previous func(id string) Operation) bool {
	if !fn.ExplicitMemoryRuntimeV2 {
		return false
	}
	for _, op := range fn.Ops {
		if _, _, proved := ownedStringSuccessorMoveV8(fn, op); proved && op.Kind == OpAssign {
			return true
		}
		if _, proved := ownedStringEmptyProofV8(fn, op, previous(op.ID)); proved {
			return true
		}
	}
	return false
}

// A storage header follows a checked token move. A saved view has a different
// path and keeps its predecessor identity. The ordinary release lattice still
// checks both the transfer and the successor birth.
func ownedStringSuccessorAliasesV8(
	fn Function, group, aliases map[string]bool, op, previous Operation,
	active map[string]bool,
) map[string]bool {
	if !fn.ExplicitMemoryRuntimeV2 || op.Kind != OpAssign {
		return active
	}
	path, successor, proved := ownedStringSuccessorMoveV8(fn, op)
	if !proved {
		path, proved = ownedStringEmptyProofV8(fn, op, previous)
	}
	if !proved {
		return active
	}
	next := make(map[string]bool, len(active))
	for alias := range active {
		if releaseDataflowValuePathV1(alias) != path {
			next[alias] = true
		}
	}
	if group[successor] {
		for alias := range aliases {
			if releaseDataflowValuePathV1(alias) == path {
				next[alias] = true
			}
		}
	}
	return next
}

func ownedStringSuccessorMoveV8(fn Function, op Operation) (string, string, bool) {
	if path, successor, exact := ownedStringOptionalInjectionSuccessorV10(fn, op); exact {
		return path, successor, true
	}
	if !fn.ExplicitMemoryRuntimeV2 || op.Kind != OpAssign ||
		len(op.Inputs) != 1 || len(op.Outputs) != 1 || len(op.ReleaseUses) != 2 {
		return "", "", false
	}
	transfer, produce := op.ReleaseUses[0], op.ReleaseUses[1]
	if transfer.Role != ReleaseUseTransfer || produce.Role != ReleaseUseProduce ||
		transfer.BindingID == produce.BindingID || transfer.DescriptorID != produce.DescriptorID {
		return "", "", false
	}
	descriptor, err := semantics.OwnedAllocationDescriptorIDV1("str")
	if err != nil || produce.DescriptorID != descriptor {
		return "", "", false
	}
	var source, target ReleaseBindingV1
	for _, binding := range fn.ReleaseBindings {
		if binding.ID == transfer.BindingID {
			source = binding
		}
		if binding.ID == produce.BindingID {
			target = binding
		}
	}
	if !ownedStringExactTokenV8(source, descriptor) ||
		!ownedStringExactTokenV8(target, descriptor) || target.BirthID != op.ID+":output:0" ||
		source.FunctionID != fn.Name || target.FunctionID != fn.Name ||
		!releaseOperationValueMatches(source.ValueID, op.Inputs[0]) ||
		!releaseOperationValueMatches(target.ValueID, op.Outputs[0]) ||
		len(transfer.GuardIDs) != 0 || len(produce.GuardIDs) != 0 ||
		source.Tokens[0].TokenValueID == target.Tokens[0].TokenValueID ||
		!reflect.DeepEqual(source.Tokens[0].Allocation, target.Tokens[0].Allocation) {
		return "", "", false
	}
	return releaseDataflowValuePathV1(target.ValueID), target.ID, true
}

func ownedStringExactTokenV8(binding ReleaseBindingV1, descriptor string) bool {
	return binding.ID != "" && binding.TypeName == "str" &&
		binding.DescriptorID == descriptor && len(binding.Tokens) == 1 &&
		binding.Tokens[0].TokenValueID != "" && binding.Tokens[0].TokenOrdinal == 0 &&
		binding.Tokens[0].LeafPath == "" && len(binding.DropFlags) == 0
}

func ownedStringEmptyProofV8(fn Function, op, previous Operation) (string, bool) {
	if path, exact := ownedStringOptionalFieldEmptyProofV10(fn, op, previous); exact {
		return path, true
	}
	if !fn.ExplicitMemoryRuntimeV2 || op.Kind != OpAssign ||
		op.Note != ownedStringEmptySuccessorV8 || len(op.Inputs) != 1 ||
		op.Inputs[0] != "none" || len(op.Outputs) != 1 || len(op.ReleaseUses) != 0 ||
		previous.Kind != OpRelease || previous.Block != op.Block ||
		previous.Source != op.Source || len(previous.ReleaseUses) != 1 {
		return "", false
	}
	root := releaseDataflowValuePathV1(op.Outputs[0])
	if root == "" || strings.Contains(root, ".") {
		return "", false
	}
	use := previous.ReleaseUses[0]
	if use.Role != ReleaseUseDrop || len(use.GuardIDs) != 0 {
		return "", false
	}
	descriptor, err := semantics.OwnedAllocationDescriptorIDV1("str")
	if err != nil || use.DescriptorID != descriptor {
		return "", false
	}
	for _, binding := range fn.ReleaseBindings {
		if binding.ID == use.BindingID && ownedStringExactTokenV8(binding, descriptor) &&
			releaseDataflowValuePathV1(binding.ValueID) == root+".value" &&
			releaseDataflowInputReadsV1(binding.ValueID, previous.Inputs) {
			for _, value := range fn.Values {
				if releaseDataflowValuePathV1(value.ID) == root && value.Type == "str?" {
					return root + ".value", true
				}
			}
		}
	}
	return "", false
}

func (b *builder) recordOwnedStringEmptySuccessorV8(
	stmt *frontend.AssignStmt, target string,
) {
	if !b.fn.ExplicitMemoryRuntimeV2 || b.typeNameForValuePath(target) != "str?" {
		return
	}
	if _, none := stmt.Value.(*frontend.NoneLitExpr); !none || len(b.ops) == 0 {
		return
	}
	previous := b.ops[len(b.ops)-1]
	op := Operation{
		Kind: OpAssign, Block: b.current, Source: sourceString(stmt.At),
		Inputs: []string{"none"}, Outputs: []string{target}, Note: ownedStringEmptySuccessorV8,
	}
	fn := Function{ExplicitMemoryRuntimeV2: true}
	for _, binding := range b.releaseBindingByID {
		fn.ReleaseBindings = append(fn.ReleaseBindings, binding)
	}
	for _, value := range b.values {
		fn.Values = append(fn.Values, value)
	}
	if _, proved := ownedStringEmptyProofV8(fn, op, previous); proved {
		b.addOperation(op)
	}
}
