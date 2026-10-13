package lower

import (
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
		return 0, false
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
		return 0, false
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

// A whole optional returns its three source slots followed by its existing
// physical token. Check every stack input and the exact source entry proof.
func (f *canonicalReleaseFunction) optionalConsumeReturnMatchesV4(
	fn ir.IRFunc, index int, binding canonicalReleaseBinding, ref ir.IRReleasePlanRefV1,
) bool {
	if f == nil || f.sourceCheckedProgramV1 == nil || !binding.entry || !binding.composite ||
		binding.slots != 3 || len(binding.leaves) != 1 || fn.ReturnSlots != 4 ||
		index < 0 || index >= len(fn.Instrs) || fn.Instrs[index].Kind != ir.IRReturn ||
		fn.Instrs[index].HasOwnerToken || releaseSource(fn.Instrs[index].Pos) != ref.ActionSource {
		return false
	}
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
	if !proved || leaf.path != "value" || leaf.slots != 2 || leaf.tokenLocal < 0 ||
		!canonicalIslandInputSlotLocalV2(fn, index, leaf.tokenLocal, 0) {
		return false
	}
	for slot := 0; slot < 3; slot++ {
		if !canonicalIslandInputSlotLocalV2(fn, index, binding.local+slot, 3-slot) {
			return false
		}
	}
	return true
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
	if slots != 3 {
		return canonicalReleaseUnsupported(f.name, "optional initial payload layout")
	}
	staged := l.allocScratchSlots(3)
	for slot := 2; slot >= 0; slot-- {
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: staged + slot, Pos: stmt.At})
	}
	source := releaseSource(stmt.At)
	transfers := f.transferBySource[source]
	if len(transfers) != 1 || transfers[0].BindingID != site.transfer {
		return canonicalReleaseUnsupported(f.name, "optional initial payload exact transfer")
	}
	from := f.bindings[site.transfer]
	fromToken, tokenOK := f.tokenLocals[from.tokenValueID]
	produce, to, err := l.takeOptionalRootProduceV2(site, stmt.At)
	if err != nil {
		return err
	}
	leaf := to.leaves[0]
	if !tokenOK || from.composite || from.storage != canonicalReleaseStorageAllocation ||
		from.binding.DescriptorID != leaf.descriptorID || fromToken == leaf.tokenLocal {
		return canonicalReleaseUnsupported(f.name, "optional initial payload distinct token")
	}
	l.emit(ir.IRInstr{
		Kind: ir.IRLoadLocal, Local: fromToken, Pos: stmt.At,
		ReleaseTransferPlan: releasePlanIRRef(transfers[0]),
		OwnerTokenLocal:     fromToken, HasOwnerToken: true,
	})
	l.emit(ir.IRInstr{
		Kind: ir.IRStoreLocal, Local: leaf.tokenLocal, Pos: stmt.At,
		ReleaseProducePlan: releasePlanIRRef(produce), ReleaseLeafPath: leaf.path,
		ReleaseLeafDescriptor: leaf.descriptorID, OwnerTokenLocal: leaf.tokenLocal, HasOwnerToken: true,
	})
	for slot := 0; slot < 3; slot++ {
		l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: staged + slot, Pos: stmt.At})
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: to.local + slot, Pos: stmt.At})
	}
	site.payloadBase = staged
	f.optionalRootSlotsV2[id] = site
	delete(f.transferBySource, source)
	l.islandSliceOwnerTokens[site.root+".value"] = leaf.tokenLocal
	return nil
}
