package lower

import (
	"strings"

	"tetra_language/compiler/internal/callabi"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

// The extra assignment input names the same allocation as the payload view.
// It is evidence for the transfer, not a second source. The verifier still
// proves the source is live, the target generation is born, and each terminal.
func canonicalPayloadAliasMoveBirthV4(
	checked semantics.CheckedFunc, prog plir.Function,
	op plir.Operation, target canonicalReleaseBinding,
) bool {
	if !checked.ExplicitMemoryRuntimeV2 || op.Kind != plir.OpAssign || len(op.Inputs) != 2 ||
		len(op.Outputs) != 1 || op.Outputs[0] != target.localName || target.composite ||
		target.binding.BirthID != op.ID+":output:0" || len(op.ReleaseUses) != 2 {
		return false
	}
	var source releasecontract.ReleaseBindingV1
	transferred, produced := false, false
	for _, use := range op.ReleaseUses {
		switch use.Role {
		case plir.ReleaseUseTransfer:
			if transferred {
				return false
			}
			transferred = true
			for _, binding := range prog.ReleaseBindings {
				if binding.ID == use.BindingID {
					source = binding
				}
			}
		case plir.ReleaseUseProduce:
			if produced || use.BindingID != target.binding.ID {
				return false
			}
			produced = true
		default:
			return false
		}
	}
	if !transferred || !produced || source.ID == "" || op.Inputs[1] != source.ValueID ||
		source.TypeName != target.binding.TypeName ||
		source.DescriptorID != target.binding.DescriptorID ||
		len(source.Tokens) != 1 || len(target.binding.Tokens) != 1 || len(source.DropFlags) != 0 ||
		source.Tokens[0].Allocation != target.binding.Tokens[0].Allocation {
		return false
	}
	for _, view := range prog.Values {
		if view.ID == "view:"+op.Inputs[0] && view.Kind == plir.ValueView &&
			view.Borrow == plir.BorrowImm && view.Escape == plir.EscapeNoEscape &&
			view.Lifetime.Owner == source.ValueID && view.Type == source.TypeName {
			return true
		}
	}
	return false
}

func checkedOptionalConsumeReturnEntryV4(
	checked semantics.CheckedFunc, binding releasecontract.ReleaseBindingV1,
	descriptor releasecontract.ReleaseDescriptorV1, source *semantics.CheckedProgram,
) bool {
	if source == nil || descriptor.Layout.Kind != releasecontract.ReleaseLayoutOptional ||
		descriptor.Layout.Arity != 1 || len(binding.Tokens) != 1 ||
		binding.Tokens[0].LeafPath != "value" || len(binding.DropFlags) != 0 {
		return false
	}
	root, id, proved := semantics.CheckedOptionalConsumeReturnV4(
		checked, source.FuncSigs, source.Types,
	)
	return proved && binding.FunctionID == checked.Name && binding.ValueID == "param:"+root &&
		binding.BirthID == "entry:param:"+root && binding.DescriptorID == id &&
		binding.TypeName == checked.Locals[root].TypeName
}

func checkedOptionalConsumeReturnCallV4(
	caller semantics.CheckedFunc, op plir.Operation, binding canonicalReleaseBinding,
	source *semantics.CheckedProgram,
) (string, bool) {
	if source == nil || !caller.ExplicitMemoryRuntimeV2 || !binding.composite || binding.entry ||
		op.Kind != plir.OpCall || op.CallDispatch != plir.CallDispatchDirect || len(op.Inputs) != 1 ||
		(op.Inputs[0] != binding.localName && op.Inputs[0] != binding.binding.ValueID) ||
		len(binding.binding.Tokens) != 1 || binding.binding.Tokens[0].LeafPath != "value" ||
		len(binding.binding.DropFlags) != 0 {
		return "", false
	}
	for _, fn := range source.Funcs {
		if fn.Name != op.CallTarget {
			continue
		}
		root, id, proved := semantics.CheckedOptionalConsumeReturnV4(fn, source.FuncSigs, source.Types)
		return "value", proved && binding.binding.TypeName == fn.Locals[root].TypeName &&
			binding.binding.DescriptorID == id
	}
	return "", false
}

// The parameter's existing physical ABI token is also its return token.
// Resolve it from the authenticated whole-root binding, not a scratch alias.
func (l *lowerer) optionalConsumeReturnEntryTokenV4(root, path string) (int, bool) {
	f := l.canonicalRelease
	if f == nil || f.sourceCheckedProgramV1 == nil || path != "value" {
		return l.optionalPayloadReturnEntryTokenV12(root, path)
	}
	var checked semantics.CheckedFunc
	for _, fn := range f.sourceCheckedProgramV1.Funcs {
		if fn.Name == f.name {
			checked = fn
		}
	}
	name, descriptor, proved := semantics.CheckedOptionalConsumeReturnV4(
		checked, f.sourceCheckedProgramV1.FuncSigs, f.types,
	)
	if !proved || root != name {
		return l.optionalPayloadReturnEntryTokenV12(root, path)
	}
	count, token := 0, 0
	for _, binding := range f.bindings {
		if !binding.entry || !binding.composite || binding.localName != root ||
			binding.binding.DescriptorID != descriptor || len(binding.leaves) != 1 {
			continue
		}
		leaf := binding.leaves[0]
		local, found := f.tokenLocals[leaf.tokenValueID]
		if !found || local < 0 || leaf.tokenLocal != local || leaf.path != path ||
			leaf.storage != canonicalReleaseStorageAllocation || leaf.slots != 2 {
			return 0, false
		}
		count++
		token = local
	}
	return token, count == 1
}

func (l *lowerer) optionalPayloadReturnEntryTokenV12(root, path string) (int, bool) {
	f := l.canonicalRelease
	if f == nil || f.sourceCheckedProgramV1 == nil || root == "" || path == "" {
		return 0, false
	}
	checked, found := optionalPayloadCheckedFunctionV12(f)
	if !found {
		return 0, false
	}
	proof, proved := semantics.CheckedOptionalPayloadReturnV12(
		checked,
		f.sourceCheckedProgramV1.FuncSigs,
		f.types,
		f.sourceCheckedProgramV1.ReleaseDescriptors,
	)
	leafPath, mapped := optionalPayloadSourceLeafPathV12(path)
	if !proved || !mapped || root != proof.ParameterName {
		return 0, false
	}
	_, token, exact := optionalPayloadEntryLeafV12(f, checked, proof, leafPath)
	return token, exact
}

// A whole optional returns its three source slots followed by its existing
// physical token. Check every stack input and the exact source entry proof.
func (f *canonicalReleaseFunction) optionalConsumeReturnMatchesV4(
	fn ir.IRFunc, index int, binding canonicalReleaseBinding, ref ir.IRReleasePlanRefV1,
) bool {
	if f != nil && f.sourceCheckedProgramV1 != nil && binding.entry && binding.composite &&
		binding.slots == 3 && len(binding.leaves) == 1 && fn.ReturnSlots == 4 &&
		index >= 0 && index < len(fn.Instrs) && fn.Instrs[index].Kind == ir.IRReturn &&
		!fn.Instrs[index].HasOwnerToken && releaseSource(fn.Instrs[index].Pos) == ref.ActionSource {
		proved := false
		for _, checked := range f.sourceCheckedProgramV1.Funcs {
			if checked.Name == f.name {
				proved = checkedOptionalConsumeReturnEntryV4(
					checked, binding.binding, f.descriptors[binding.binding.DescriptorID],
					f.sourceCheckedProgramV1,
				)
			}
		}
		leaf := binding.leaves[0]
		if proved && leaf.path == "value" && leaf.slots == 2 && leaf.tokenLocal >= 0 &&
			canonicalIslandInputSlotLocalV2(fn, index, leaf.tokenLocal, 0) {
			valid := true
			for slot := 0; slot < 3; slot++ {
				valid = valid && canonicalIslandInputSlotLocalV2(
					fn, index, binding.local+slot, 3-slot,
				)
			}
			if valid {
				return true
			}
		}
	}
	return f.optionalPayloadReturnMatchesV12(fn, index, binding, ref)
}

func (f *canonicalReleaseFunction) optionalPayloadReturnMatchesV12(
	fn ir.IRFunc,
	index int,
	binding canonicalReleaseBinding,
	ref ir.IRReleasePlanRefV1,
) bool {
	if f == nil || f.sourceCheckedProgramV1 == nil || !binding.entry ||
		index < 0 || index >= len(fn.Instrs) || fn.Instrs[index].Kind != ir.IRReturn ||
		releaseSource(fn.Instrs[index].Pos) != ref.ActionSource {
		return false
	}
	checked, found := optionalPayloadCheckedFunctionV12(f)
	if !found {
		return false
	}
	proof, proved := semantics.CheckedOptionalPayloadReturnV12(
		checked,
		f.sourceCheckedProgramV1.FuncSigs,
		f.types,
		f.sourceCheckedProgramV1.ReleaseDescriptors,
	)
	if !proved || !semantics.OptionalPayloadReturnSiteV12(proof, fn.Instrs[index].Pos) {
		return false
	}
	sig := f.sourceCheckedProgramV1.FuncSigs[f.name]
	abi, err := deriveLinuxX64OwnerTokenLoweringABI(
		f.name,
		sig,
		f.types,
		f.sourceCheckedProgramV1.ReleaseDescriptors,
		"linux-x64",
		true,
	)
	result := f.types[proof.ReturnType]
	payload := f.types[proof.ParameterType]
	rootLocal, rootFound := checked.Locals[proof.ParameterName]
	rootBase, rootExact := optionalPayloadEntryRootBaseV12(f, checked, proof)
	if err != nil || abi == nil || result == nil || payload == nil ||
		result.Kind != semantics.TypeOptional || result.ElemType != proof.ParameterType ||
		result.SlotCount != payload.SlotCount+1 ||
		fn.ReturnSlots != abi.contract.ResultSlotCount || !rootFound || !rootExact ||
		rootLocal.TypeName != proof.ParameterType || rootBase < 0 ||
		rootLocal.SlotCount != payload.SlotCount {
		return false
	}
	seenTokens := map[string]bool{}
	wantTokens := 0
	currentBinding := false
	for _, slot := range abi.contract.ResultSlots {
		depth := fn.ReturnSlots - 1 - slot.Slot
		switch slot.Kind {
		case callabi.LinuxX64SlotResultValueV2:
			if slot.Slot < payload.SlotCount {
				if !canonicalIslandInputSlotLocalV2(
					fn, index, rootBase+slot.Slot, depth,
				) {
					return false
				}
				continue
			}
			if slot.Slot != payload.SlotCount {
				return false
			}
			one := int32(1)
			if !canonicalIslandInputOriginV2(fn, index, -1, depth, &one) {
				return false
			}
		case callabi.LinuxX64SlotResultTokenV2:
			if slot.Token == nil {
				return false
			}
			path := strings.ReplaceAll(slot.Token.LeafPath, "/", ".")
			leafPath, mapped := optionalPayloadSourceLeafPathV12(path)
			leafBinding, token, exact := optionalPayloadEntryLeafV12(
				f, checked, proof, leafPath,
			)
			if !mapped || !exact || seenTokens[leafPath] ||
				!canonicalIslandInputSlotLocalV2(fn, index, token, depth) {
				return false
			}
			seenTokens[leafPath] = true
			wantTokens++
			currentBinding = currentBinding || leafBinding.binding.ID == binding.binding.ID
		default:
			return false
		}
	}
	return len(seenTokens) == wantTokens && wantTokens != 0 && currentBinding
}

func optionalPayloadCheckedFunctionV12(
	f *canonicalReleaseFunction,
) (semantics.CheckedFunc, bool) {
	if f == nil || f.sourceCheckedProgramV1 == nil {
		return semantics.CheckedFunc{}, false
	}
	var checked semantics.CheckedFunc
	matches := 0
	for _, candidate := range f.sourceCheckedProgramV1.Funcs {
		if candidate.Name == f.name {
			checked = candidate
			matches++
		}
	}
	return checked, matches == 1
}

func optionalPayloadSourceLeafPathV12(path string) (string, bool) {
	path = strings.ReplaceAll(path, "/", ".")
	if path == "value" {
		return "", true
	}
	if strings.HasPrefix(path, "value.") && len(path) > len("value.") {
		return strings.TrimPrefix(path, "value."), true
	}
	return "", false
}

func optionalPayloadBindingLeafTokenV12(
	f *canonicalReleaseFunction,
	binding canonicalReleaseBinding,
	path string,
) (int, bool) {
	if f == nil {
		return 0, false
	}
	if !binding.composite {
		token, found := f.tokenLocals[binding.tokenValueID]
		return token, found && path == "" &&
			binding.storage == canonicalReleaseStorageAllocation && token >= 0
	}
	leaf, found := heapSumReleaseLeafV12(binding, path)
	return leaf.tokenLocal, found && leaf.storage == canonicalReleaseStorageAllocation &&
		leaf.tokenLocal >= 0 && f.tokenLocals[leaf.tokenValueID] == leaf.tokenLocal
}

func optionalPayloadEntryLeafV12(
	f *canonicalReleaseFunction,
	checked semantics.CheckedFunc,
	proof semantics.OptionalPayloadReturnProofV12,
	path string,
) (canonicalReleaseBinding, int, bool) {
	if f == nil || checked.Decl == nil || proof.ParameterName == "" ||
		proof.ParameterType == "" || proof.ParameterDescriptorID == "" {
		return canonicalReleaseBinding{}, 0, false
	}
	rootLocal, found := checked.Locals[proof.ParameterName]
	if !found || rootLocal.TypeName != proof.ParameterType || rootLocal.Base < 0 {
		return canonicalReleaseBinding{}, 0, false
	}
	var matched canonicalReleaseBinding
	token, matches := 0, 0
	for _, binding := range f.bindings {
		if !binding.entry || binding.localName != proof.ParameterName ||
			binding.binding.TypeName != proof.ParameterType ||
			binding.binding.DescriptorID != proof.ParameterDescriptorID ||
			binding.local < 0 || binding.slots != rootLocal.SlotCount {
			continue
		}
		candidate, exact := optionalPayloadBindingLeafTokenV12(f, binding, path)
		if !exact {
			return canonicalReleaseBinding{}, 0, false
		}
		matched, token, matches = binding, candidate, matches+1
	}
	if matches != 0 {
		return matched, token, matches == 1
	}

	leaves, supported := semantics.OwnedReleaseGuardedLeavesV2(
		proof.ParameterType, f.types,
	)
	var leaf semantics.OwnedGuardedReleaseLeafV2
	leafMatches := 0
	for _, candidate := range leaves {
		if candidate.Path == path && canonicalOwnedAllocationStorageType(candidate.TypeName) {
			leaf, leafMatches = candidate, leafMatches+1
		}
	}
	if !supported || leafMatches != 1 {
		return canonicalReleaseBinding{}, 0, false
	}
	_, guards, descriptorID, descriptorMatch := canonicalGuardedParamDescriptorPathV2(
		proof.ParameterDescriptorID, path, f.descriptors,
	)
	if !descriptorMatch || !optionalPayloadDescriptorGuardsMatchV12(guards, leaf.Guards) {
		return canonicalReleaseBinding{}, 0, false
	}
	localName := proof.ParameterName
	if path != "" {
		localName += "." + path
	}
	for _, binding := range f.bindings {
		if !binding.entry || binding.composite ||
			binding.storage != canonicalReleaseStorageAllocation ||
			binding.localName != localName || binding.local < 0 ||
			binding.binding.ValueID != "param:"+localName ||
			binding.binding.BirthID != "entry:param:"+localName ||
			binding.binding.TypeName != leaf.TypeName ||
			binding.binding.DescriptorID != descriptorID || len(binding.binding.DropFlags) != 0 {
			continue
		}
		candidate, exact := optionalPayloadBindingLeafTokenV12(f, binding, "")
		if !exact {
			return canonicalReleaseBinding{}, 0, false
		}
		matched, token, matches = binding, candidate, matches+1
	}
	return matched, token, matches == 1
}

func optionalPayloadEntryRootBaseV12(
	f *canonicalReleaseFunction,
	checked semantics.CheckedFunc,
	proof semantics.OptionalPayloadReturnProofV12,
) (int, bool) {
	leaves, supported := semantics.OwnedReleaseGuardedLeavesV2(
		proof.ParameterType, f.types,
	)
	if !supported || len(leaves) == 0 {
		return 0, false
	}
	base, matched := 0, false
	paths := map[string]bool{}
	for _, leaf := range leaves {
		if !canonicalOwnedAllocationStorageType(leaf.TypeName) || paths[leaf.Path] {
			return 0, false
		}
		paths[leaf.Path] = true
		binding, _, exact := optionalPayloadEntryLeafV12(f, checked, proof, leaf.Path)
		if !exact {
			return 0, false
		}
		candidate := binding.local - leaf.Offset
		if binding.localName == proof.ParameterName &&
			binding.binding.TypeName == proof.ParameterType {
			candidate = binding.local
		}
		if candidate < 0 || matched && candidate != base {
			return 0, false
		}
		base, matched = candidate, true
	}
	return base, matched
}

func optionalPayloadDescriptorGuardsMatchV12(
	descriptor []releasecontract.ReleaseGuardV1,
	checked []semantics.OwnedReleaseGuardV2,
) bool {
	if len(descriptor) != len(checked) {
		return false
	}
	for index, guard := range descriptor {
		want := checked[index]
		if guard.Kind != want.Kind {
			return false
		}
		switch guard.Kind {
		case releasecontract.ReleaseGuardOptionalPresent:
			if guard.ValuePath != "value" || guard.ExpectedOrdinal != nil {
				return false
			}
		case releasecontract.ReleaseGuardEnumTagEq:
			if guard.ValuePath != "tag" || guard.ExpectedOrdinal == nil ||
				*guard.ExpectedOrdinal != want.ExpectedOrdinal {
				return false
			}
		default:
			return false
		}
	}
	return true
}

func (l *lowerer) optionalPayloadInactiveReturnV12(expr frontend.Expr, path string) bool {
	if _, absent := expr.(*frontend.NoneLitExpr); !absent || l == nil ||
		l.canonicalRelease == nil {
		return false
	}
	f := l.canonicalRelease
	checked, found := optionalPayloadCheckedFunctionV12(f)
	if !found {
		return false
	}
	proof, proved := semantics.CheckedOptionalPayloadReturnV12(
		checked,
		f.sourceCheckedProgramV1.FuncSigs,
		f.types,
		f.sourceCheckedProgramV1.ReleaseDescriptors,
	)
	leafPath, mapped := optionalPayloadSourceLeafPathV12(path)
	if !proved || !mapped || l.returnType != proof.ReturnType {
		return false
	}
	_, _, exact := optionalPayloadEntryLeafV12(f, checked, proof, leafPath)
	return exact
}

func (l *lowerer) emitOptionalPayloadRootLetV4(
	stmt *frontend.LetStmt, id string, site optionalRootSlotSiteV2,
) error {
	f := l.canonicalRelease
	local := l.locals[site.root]
	slots, err := l.lowerExprAs(stmt.Value, local.TypeName)
	if err != nil {
		return err
	}
	if slots <= 0 || slots != f.bindings[site.produce].slots {
		return canonicalReleaseUnsupported(f.name, "optional initial payload layout")
	}
	staged := l.allocScratchSlots(slots)
	for slot := slots - 1; slot >= 0; slot-- {
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: staged + slot, Pos: stmt.At})
	}
	source := releaseSource(stmt.At)
	transfers := f.transferBySource[source]
	if len(transfers) != 1 || transfers[0].BindingID != site.transfer {
		return canonicalReleaseUnsupported(f.name, "optional initial payload exact transfer")
	}
	from := f.bindings[site.transfer]
	produce, to, err := l.takeOptionalRootProduceV2(site, stmt.At)
	if err != nil {
		return err
	}
	pairs, paired := f.optionalRootTokenPairsV16(from, to, site.memberPath)
	if !paired {
		return canonicalReleaseUnsupported(f.name, "optional initial payload distinct token")
	}
	l.emitOptionalRootTokenPairsV17(pairs, transfers[0], produce, stmt.At)
	l.emitOptionalRootSlotCopyV16(staged, to, optionalRootPairedSlotCopyV16(from, to), stmt.At)
	site.payloadBase = staged
	f.optionalRootSlotsV2[id] = site
	delete(f.transferBySource, source)
	l.publishOptionalRootTokensV16(site.root, to)
	return nil
}
