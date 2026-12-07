package lower

import (
	"slices"
	"strings"

	"tetra_language/compiler/internal/callabi"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/semantics"
)

// Return the token from the exact collection take, under the optional's
// payload path. The inout result still returns the separate backing tokens.
func (l *lowerer) managedBackingTakeResultToken(
	expr frontend.Expr, path string, pos frontend.Position,
) (int, bool) {
	f := l.canonicalRelease
	checked, found := optionalPayloadCheckedFunctionV12(f)
	if !found || !checked.ExplicitMemoryRuntimeV2 {
		return 0, false
	}
	funcs := f.sourceCheckedProgramV1.FuncSigs
	take, proved := semantics.ProveManagedBackingTake(
		checked.Decl, funcs[checked.Name], funcs, l.types, checked.Module, checked.Imports,
	)
	value, direct := expr.(*frontend.IdentExpr)
	leaf, mapped := optionalPayloadSourceLeafPathV12(path)
	if !proved || !checked.InoutOwnedSlicesV2[take.Parameter] || !direct || !mapped ||
		value.Name != take.Result || pos != take.ReturnAt {
		return 0, false
	}
	name := take.Result
	if leaf != "" {
		name += "." + leaf
	}
	local := -1
	for _, binding := range f.bindings {
		if binding.localName != name || binding.entry ||
			binding.storage != canonicalReleaseStorageAllocation {
			continue
		}
		if !f.managedBackingTakeBirth(binding, take) {
			continue
		}
		token, bound := f.tokenLocals[binding.tokenValueID]
		if !bound || token < 0 || local >= 0 {
			return 0, false
		}
		local = token
	}
	return local, local >= 0
}

func (f *canonicalReleaseFunction) managedBackingTakeBirth(
	binding canonicalReleaseBinding, take semantics.ManagedBackingTake,
) bool {
	birth, _, output := strings.Cut(binding.binding.BirthID, ":output:")
	op, known := f.operations[birth]
	return output && known && op.Kind == plir.OpIndexLoad &&
		op.Source == releaseSource(take.Index.At)
}

func (l *lowerer) managedBackingTakeWritebackToken(
	call *frontend.CallExpr, path string,
) (int, error) {
	f := l.canonicalRelease
	token := -1
	for _, plan := range f.expected {
		if plan.Role != plir.ReleaseUseProduce || plan.ActionSource != releaseSource(call.At) {
			continue
		}
		binding, local, found := f.bindingForRef(releasePlanIRRef(plan))
		if !found || binding.localName != path || binding.storage != canonicalReleaseStorageAllocation {
			continue
		}
		if token >= 0 {
			return 0, lowerUnsupportedError(call.At, "ambiguous backing writeback token")
		}
		token = local
	}
	if token < 0 {
		return 0, lowerUnsupportedError(call.At, "missing backing writeback token")
	}
	return token, nil
}

func (f *canonicalReleaseFunction) managedBackingTakeReturnMatches(
	fn ir.IRFunc, index int, binding canonicalReleaseBinding, ref ir.IRReleasePlanRefV1,
) (bool, bool) {
	checked, found := optionalPayloadCheckedFunctionV12(f)
	if !found || !checked.ExplicitMemoryRuntimeV2 {
		return false, false
	}
	funcs := f.sourceCheckedProgramV1.FuncSigs
	sig := funcs[checked.Name]
	take, proved := semantics.ProveManagedBackingTake(
		checked.Decl, sig, funcs, f.types, checked.Module, checked.Imports,
	)
	if !proved || !checked.InoutOwnedSlicesV2[take.Parameter] {
		return false, false
	}
	abi, err := deriveLinuxX64OwnerTokenLoweringABI(checked.Name, sig, f.types,
		f.sourceCheckedProgramV1.ReleaseDescriptors, "linux-x64", true)
	if err != nil || abi == nil || abi.contract.Digest != fn.CallABIDigest ||
		fn.ReturnSlots != abi.contract.ResultSlotCount ||
		releaseSource(fn.Instrs[index].Pos) != ref.ActionSource {
		return true, false
	}
	present := int32(0)
	if take.ReturnAt == fn.Instrs[index].Pos {
		present = 1
	}
	if !canonicalIslandInputOriginV2(fn, index, -1, fn.ReturnSlots-sig.ReturnSlots, &present) {
		return true, false
	}
	token, bound := f.tokenLocals[binding.tokenValueID]
	if !bound || binding.storage != canonicalReleaseStorageAllocation {
		return true, false
	}
	root := checked.Decl.Params[take.Parameter].Name
	matches := 0
	for _, slot := range abi.contract.ResultSlots {
		if slot.Token == nil {
			continue
		}
		depth := fn.ReturnSlots - 1 - slot.Slot
		switch slot.Kind {
		case callabi.LinuxX64SlotInoutTokenV2:
			if slot.Token.ParamIndex != take.Parameter {
				continue
			}
			field := slot.Token.LeafPath
			owner := root + "." + field
			var held bool
			switch field {
			case take.Backing.Name:
				held = f.managedBackingTakeOwner(binding, take, owner)
			case take.Directory.Name:
				held = field != "" && binding.entry && binding.localName == owner
			}
			if held &&
				canonicalIslandInputSlotLocalV2(fn, index, token, depth) {
				matches++
			}
		case callabi.LinuxX64SlotResultTokenV2:
			if present == 0 {
				if !canonicalIslandInputOriginV2(fn, index, -1, depth, &present) {
					return true, false
				}
				continue
			}
			leaf, mapped := optionalPayloadSourceLeafPathV12(slot.Token.LeafPath)
			name := joinIslandSlicePath(take.Result, leaf)
			if mapped && binding.localName == name && f.managedBackingTakeBirth(binding, take) &&
				canonicalIslandInputSlotLocalV2(fn, index, token, depth) {
				matches++
			}
		}
	}
	return true, matches == 1
}

func (f *canonicalReleaseFunction) managedBackingTakeOwner(
	binding canonicalReleaseBinding, take semantics.ManagedBackingTake, owner string,
) bool {
	if binding.localName != owner {
		return false
	}
	if binding.entry {
		return true
	}
	if take.Edit == nil {
		return false
	}
	birth, _, output := strings.Cut(binding.binding.BirthID, ":output:")
	op, known := f.operations[birth]
	if !output || !known || op.Kind != plir.OpCall || op.CallTarget != take.Edit.Name ||
		op.Source != releaseSource(take.Edit.At) {
		return false
	}
	// The sparse editor must return the same claim it took at entry. PLIR
	// checks which of the entry and edited tokens is live on each return.
	for _, use := range op.ReleaseUses {
		if use.Role != plir.ReleaseUseConsume {
			continue
		}
		input := f.bindings[use.BindingID]
		return input.entry && input.localName == owner &&
			input.binding.DescriptorID == binding.binding.DescriptorID
	}
	return false
}

// Check the physical result capture from the distinct output lanes.
// The scratch spill preserves the ABI slot indexes even when the call uses
// a hidden result buffer. Neither binding may adopt the other's token.
func (f *canonicalReleaseFunction) managedBackingTakeCallStored(
	fn ir.IRFunc, index int, binding canonicalReleaseBinding, ref ir.IRReleasePlanRefV1,
) (bool, bool) {
	instr := fn.Instrs[index]
	if instr.Kind != ir.IRCall || f.sourceCheckedProgramV1 == nil {
		return false, false
	}
	sig := f.sourceCheckedProgramV1.FuncSigs[instr.Name]
	param, field, take := semantics.ManagedBackingTakeResult(sig, f.types)
	if !take {
		return false, false
	}
	writebackTypes := map[string]string{field.Name: field.TypeName}
	if sig.ManagedBackingDirectory != "" {
		writebackTypes[sig.ManagedBackingDirectory] = "[]i32"
	}
	op := f.operations[ref.ActionID]
	abi, err := deriveLinuxX64OwnerTokenLoweringABI(instr.Name, sig, f.types,
		f.sourceCheckedProgramV1.ReleaseDescriptors, "linux-x64", true)
	if err != nil || abi == nil || abi.contract.Digest != instr.CallABIDigest ||
		op.Kind != plir.OpCall || op.CallTarget != instr.Name ||
		len(op.Outputs) != 1+len(writebackTypes) ||
		op.Source != releaseSource(instr.Pos) || sig.ReturnReleaseDescriptor == nil {
		return true, false
	}
	var result canonicalReleaseBinding
	inputs := make(map[string]canonicalReleaseBinding, len(writebackTypes))
	outputs := make(map[string]canonicalReleaseBinding, len(writebackTypes))
	root := ""
	for _, use := range op.ReleaseUses {
		candidate := f.bindings[use.BindingID]
		switch use.Role {
		case plir.ReleaseUseProduce:
			if candidate.binding.ValueID == op.Outputs[0] {
				result = candidate
			} else if slices.Contains(op.Outputs[1:], candidate.binding.ValueID) {
				outputs[candidate.localName] = candidate
				if prefix, matched := strings.CutSuffix(candidate.localName, "."+field.Name); matched {
					root = prefix
				}
			}
		case plir.ReleaseUseConsume:
			inputs[candidate.localName] = candidate
		}
	}
	if !result.composite || len(result.leaves) == 0 || root == "" ||
		result.binding.DescriptorID != sig.ReturnReleaseDescriptor.DescriptorID ||
		len(inputs) != len(writebackTypes) || len(outputs) != len(writebackTypes) {
		return true, false
	}
	next := index + 1
	count := abi.contract.ResultSlotCount
	if count == 0 || count != instr.RetSlots || next+count > len(fn.Instrs) {
		return true, false
	}
	base := fn.Instrs[next].Local - count + 1
	if base < 0 || base+count > fn.LocalSlots {
		return true, false
	}
	for _, token := range f.tokenLocals {
		if token >= base && token < base+count {
			return true, false
		}
	}
	for slot := count - 1; slot >= 0; slot-- {
		store := fn.Instrs[next]
		if store.Kind != ir.IRStoreLocal || store.Local != base+slot {
			return true, false
		}
		next++
	}
	pair := func(source, target int) bool {
		if next+1 >= len(fn.Instrs) {
			return false
		}
		load, store := fn.Instrs[next], fn.Instrs[next+1]
		next += 2
		return load.Kind == ir.IRLoadLocal && load.Local == source &&
			store.Kind == ir.IRStoreLocal && store.Local == target
	}
	leaves := 0
	for slot := count - 1; slot >= 0; slot-- {
		lane := abi.contract.ResultSlots[slot]
		if lane.Kind != callabi.LinuxX64SlotResultTokenV2 {
			continue
		}
		if lane.Token == nil {
			return true, false
		}
		path := strings.ReplaceAll(lane.Token.LeafPath, "/", ".")
		leaf, found := heapSumReleaseLeafV12(result, path)
		if !found || !pair(base+slot, leaf.tokenLocal) {
			return true, false
		}
		leaves++
	}
	if leaves != len(result.leaves) {
		return true, false
	}
	checkedBinding := binding.binding.ID == result.binding.ID
	for _, lane := range abi.contract.ResultSlots {
		if lane.Kind != callabi.LinuxX64SlotInoutTokenV2 {
			continue
		}
		if lane.Token == nil || lane.Token.ParamIndex != param {
			return true, false
		}
		name := lane.Token.LeafPath
		typeName, expected := writebackTypes[name]
		path := root + "." + name
		input, hasInput := inputs[path]
		backing, hasOutput := outputs[path]
		old, held := f.tokenLocals[input.tokenValueID]
		newToken, returned := f.tokenLocals[backing.tokenValueID]
		if !expected || !hasInput || !hasOutput || backing.binding.TypeName != typeName ||
			input.binding.TypeName != typeName ||
			input.binding.DescriptorID != backing.binding.DescriptorID ||
			!held || !returned || !pair(base+lane.Slot, old) ||
			old != newToken && !pair(old, newToken) {
			return true, false
		}
		delete(writebackTypes, name)
		checkedBinding = checkedBinding || binding.binding.ID == backing.binding.ID
	}
	return true, len(writebackTypes) == 0 && checkedBinding
}
