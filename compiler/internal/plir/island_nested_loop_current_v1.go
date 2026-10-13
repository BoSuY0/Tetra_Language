package plir

import (
	"fmt"
	"sort"
	"strings"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

const LoopCurrentOwnerPhiSchemaV1 = "tetra.plir.loop-current-owner-phi.v1"

// LoopCurrentOwnerPhiV1 is a source-bound, predecessor-indexed logical owner.
// It describes proof authority only; it emits no capability copy or runtime
// operation. A present row is not yet physical admission.
type LoopCurrentOwnerPhiV1 struct {
	LiteralV2                    *LiteralIslandLoopSourceV2 `json:"literal_v2,omitempty"`
	Schema                       string                     `json:"schema"`
	Module                       string                     `json:"module"`
	FunctionID                   string                     `json:"function_id"`
	WhileSource                  string                     `json:"while_source"`
	InitialSource                string                     `json:"initial_source"`
	InitialConstructorSource     string                     `json:"initial_constructor_source"`
	InitialProduceSource         string                     `json:"initial_produce_source"`
	InitialBytes                 int32                      `json:"initial_bytes"`
	ProducerContractDigest       string                     `json:"producer_contract_digest"`
	ProducerLogicalCallABIDigest string                     `json:"producer_logical_call_abi_digest"`
	IndexLocal                   string                     `json:"index_local"`
	LimitParam                   string                     `json:"limit_param"`
	RootName                     string                     `json:"root_name"`
	RootType                     string                     `json:"root_type"`
	RootValueID                  string                     `json:"root_value_id"`
	LeafValueID                  string                     `json:"leaf_value_id"`
	LeafPath                     string                     `json:"leaf_path"`
	EnumType                     string                     `json:"enum_type"`
	HeldOrdinal                  int32                      `json:"held_ordinal"`
	DescriptorID                 string                     `json:"descriptor_id"`
	GuardIDs                     []string                   `json:"guard_ids"`
	PreheaderBlock               string                     `json:"preheader_block"`
	HeaderBlock                  string                     `json:"header_block"`
	GuardOpID                    string                     `json:"guard_op_id"`
	BodyBlock                    string                     `json:"body_block"`
	LatchBlock                   string                     `json:"latch_block"`
	AfterBlock                   string                     `json:"after_block"`
	CurrentBindingID             string                     `json:"current_binding_id"`
	CurrentBirthID               string                     `json:"current_birth_id"`
	CurrentBindingDigest         string                     `json:"current_binding_digest"`

	Incoming          []LoopCurrentOwnerPhiIncomingV1 `json:"incoming"`
	Transition        LoopCurrentOwnerPhiTransitionV1 `json:"transition"`
	ExitReturnOpID    string                          `json:"exit_return_op_id"`
	ExitCleanupSource string                          `json:"exit_cleanup_source"`
}

// Incoming is ordered: entry first, then the only permitted backedge.
type LoopCurrentOwnerPhiIncomingV1 struct {
	Kind          string `json:"kind"`
	PredBlock     string `json:"pred_block"`
	TransferOpID  string `json:"transfer_op_id"`
	BindingID     string `json:"binding_id"`
	BindingDigest string `json:"binding_digest"`
	BirthID       string `json:"birth_id"`
	ProduceOpID   string `json:"produce_op_id"`
	ActionSource  string `json:"action_source"`
}

type LoopCurrentOwnerPhiTransitionV1 struct {
	AssignSource        string `json:"assign_source"`
	ConstructorSource   string `json:"constructor_source"`
	ProduceSource       string `json:"produce_source"`
	FreshBytes          int32  `json:"fresh_bytes"`
	FreshProduceOpID    string `json:"fresh_produce_op_id"`
	FreshBindingID      string `json:"fresh_binding_id"`
	OldDropOpID         string `json:"old_drop_op_id"`
	TransferProduceOpID string `json:"transfer_produce_op_id"`
	TargetBindingID     string `json:"target_binding_id"`
	RootRebindOpID      string `json:"root_rebind_op_id"`
}

func CloneLoopCurrentOwnerPhiV1(in LoopCurrentOwnerPhiV1) LoopCurrentOwnerPhiV1 {
	out := in
	out.LiteralV2 = cloneLiteralIslandLoopSourceV2(in.LiteralV2)
	if in.GuardIDs != nil {
		out.GuardIDs = append([]string{}, in.GuardIDs...)
	}
	if in.Incoming != nil {
		out.Incoming = append([]LoopCurrentOwnerPhiIncomingV1{}, in.Incoming...)
	}
	return out
}

const (
	loopCurrentEntryTransferNoteV1    = "loop-current checked entry transfer"
	loopCurrentBackedgeTransferNoteV1 = "loop-current checked backedge transfer"
)

func (b *builder) checkedLoopCurrentOwnerCandidateV1(
	stmt *frontend.WhileStmt,
) (semantics.LoopCurrentOwnerCandidateV1, bool) {
	if b == nil || stmt == nil || b.loopCurrentOwnerPhiV1 != nil {
		return semantics.LoopCurrentOwnerCandidateV1{}, false
	}
	candidate, exact := semantics.CheckedLoopCurrentOwnerCandidateV1(b.fn, b.types)
	return candidate, exact && candidate.While == stmt
}

func (b *builder) beginLoopCurrentOwnerPhiV1(
	candidate semantics.LoopCurrentOwnerCandidateV1, preheader string,
) error {
	if candidate.LiteralV2 != nil {
		return b.beginLiteralIslandLoopPhiV2(candidate, preheader)
	}
	if b.current != preheader || b.loopCurrentOwnerPhiV1 != nil ||
		candidate.While == nil || candidate.RootName == "" {
		return fmt.Errorf("invalid checked preheader")
	}
	leaves, supported := semantics.OwnedReleaseSumLeavesV2(candidate.RootType, b.types)
	if !supported || len(leaves) != 1 || leaves[0].TypeName != "island" ||
		leaves[0].Path == "" {
		return fmt.Errorf("checked root has no unique Island leaf")
	}
	leafPath := candidate.RootName + "." + leaves[0].Path
	initial, found := b.releaseBindingForValue(leafPath)
	if !found || initial.TypeName != "island" ||
		initial.ValueID != valueID(ValueLocal, leafPath) ||
		b.releaseBindingByValue[leafPath] != initial.ID ||
		len(b.releaseBindings) != 1 {
		return fmt.Errorf("initial owner has no unique direct birth")
	}
	initialProduce, ok := loopCurrentBirthProduceV1(initial, b.ops, preheader)
	producerSummary, producerChecked := loopCurrentIslandProducerSummaryV1(b.funcs)
	initialConstructorSource, initialProducerSource, initialBytes, checked :=
		loopCurrentIslandNewFactV1(candidate.Initial.Value)
	if !ok || !checked || initialProduce.Source != initialProducerSource ||
		!producerChecked || !loopCurrentProducerCallV1(initialProduce,
		producerSummary.ContractDigest, producerSummary.LogicalCallABIDigest) ||
		!equalStrings(initialProduce.Inputs, []string{fmt.Sprint(initialBytes)}) {
		return fmt.Errorf("initial owner birth does not match checked constructor")
	}
	use, found := b.terminalReleaseUseForValue(
		leafPath, ReleaseUseTransfer, initial.DescriptorID,
	)
	if !found {
		return fmt.Errorf("initial owner has no exact transfer use")
	}
	whileSource := sourceString(candidate.While.At)
	entryTransfer := b.addOperation(Operation{
		Kind: OpAggregate, Source: "loop_entry@" + whileSource,
		Inputs: []string{initial.ValueID}, Note: loopCurrentEntryTransferNoteV1,
		ReleaseUses: []ReleaseUseV1{use},
	})
	birthID := "loop_phi:" + whileSource
	phi := releasecontract.ReleaseBindingV1{
		ID:         "binding:" + b.fn.Name + ":" + birthID,
		FunctionID: b.fn.Name, ValueID: initial.ValueID,
		BirthID: birthID, TypeName: "island", DescriptorID: initial.DescriptorID,
		Tokens: releaseInheritedTokenBindings(b.releasePool, initial.DescriptorID,
			"owner-token:"+birthID),
	}
	finalized, err := releasecontract.FinalizeReleaseBindingV1(phi, b.releasePool)
	if err != nil {
		return fmt.Errorf("current binding: %w", err)
	}
	delete(b.releaseBindingByValue, leafPath)
	delete(b.releaseBindingByValue, initial.ValueID)
	if err := b.addCallResultReleaseValues(finalized, leafPath, Operation{
		Kind: OpAggregate, Source: whileSource,
	}); err != nil {
		return err
	}
	if err := b.registerReleaseBinding(finalized, leafPath); err != nil {
		return err
	}
	b.appendReleaseBirth(leafPath, finalized.ID)
	row := LoopCurrentOwnerPhiV1{
		Schema: LoopCurrentOwnerPhiSchemaV1,
		Module: b.fn.Module, FunctionID: b.fn.Name,
		WhileSource: whileSource, InitialSource: initialConstructorSource,
		InitialConstructorSource: initialConstructorSource,
		InitialProduceSource:     initialProducerSource, InitialBytes: initialBytes,
		ProducerContractDigest:       producerSummary.ContractDigest,
		ProducerLogicalCallABIDigest: producerSummary.LogicalCallABIDigest,
		IndexLocal:                   candidate.IndexName, LimitParam: candidate.LimitName,
		RootName: candidate.RootName, RootType: candidate.RootType,
		RootValueID: valueID(ValueLocal, candidate.RootName),
		LeafValueID: initial.ValueID, LeafPath: leaves[0].Path,
		EnumType: candidate.EnumType, HeldOrdinal: candidate.HeldOrdinal,
		DescriptorID:     initial.DescriptorID,
		GuardIDs:         releaseDescriptorGuardIDs(b.releasePool, initial.DescriptorID),
		PreheaderBlock:   preheader,
		CurrentBindingID: finalized.ID, CurrentBirthID: birthID,
		CurrentBindingDigest: finalized.Digest,
		Incoming: []LoopCurrentOwnerPhiIncomingV1{{
			Kind: "entry", PredBlock: preheader,
			TransferOpID: entryTransfer.ID,
			BindingID:    initial.ID, BindingDigest: initial.Digest,
			BirthID: initial.BirthID, ProduceOpID: initialProduce.ID,
			ActionSource: entryTransfer.Source,
		}},
		ExitCleanupSource: "return@" + sourceString(candidate.Exit.At),
	}
	b.loopCurrentOwnerPhiV1 = &row
	return nil
}

func loopCurrentIslandNewFactV1(expr frontend.Expr) (string, string, int32, bool) {
	if call, bare := expr.(*frontend.CallExpr); bare && call.Name == "core.island_new" {
		site, bytes, exact := literalIslandLoopBirthFactV2(expr)
		return sourceString(site.Constructor), sourceString(site.Producer), bytes, exact
	}
	constructor, ok := expr.(*frontend.CallExpr)
	if !ok || len(constructor.Args) != 1 {
		return "", "", 0, false
	}
	producer, ok := constructor.Args[0].(*frontend.CallExpr)
	if !ok || producer.Name != "core.island_new" || len(producer.Args) != 1 {
		return "", "", 0, false
	}
	number, ok := producer.Args[0].(*frontend.NumberExpr)
	if !ok {
		return "", "", 0, false
	}
	bytes, valid := number.Int32Value()
	if !valid || bytes <= 0 {
		return "", "", 0, false
	}
	return sourceString(constructor.At), sourceString(producer.At), bytes, true
}

func loopCurrentIslandProducerSummaryV1(
	funcs map[string]semantics.FuncSig,
) (*FunctionSummary, bool) {
	sig, found := funcs["core.island_new"]
	if !found {
		return nil, false
	}
	summary, err := FunctionSummaryFromFuncSig("core.island_new", sig)
	if err != nil || summary == nil ||
		!equalStrings(summary.ParamTypes, []string{"i32"}) ||
		summary.ReturnType != "island" || !summary.RequiresMemDomain ||
		summary.ContractDigest == "" || summary.LogicalCallABIDigest == "" ||
		summary.MemoryCallABIContract != MemoryCallABIContractV3 {
		return nil, false
	}
	return summary, true
}

func loopCurrentProducerCallV1(op Operation, contractDigest, logicalDigest string) bool {
	return op.Kind == OpCall && op.CallDispatch == CallDispatchDirect &&
		op.CallTarget == "core.island_new" && !op.CallNoUnwind &&
		op.RequiresMemDomain && contractDigest != "" && logicalDigest != "" &&
		op.CallContractDigest == contractDigest &&
		op.MemoryCallABIContract == MemoryCallABIContractV3 &&
		op.LogicalCallABIDigest == logicalDigest &&
		len(op.CallArgDirectLocalsV2) == 0 &&
		op.GuardedViewOwnerDefinitionV3 == "" && op.GuardedThrowCaseV3 == nil &&
		op.AsyncSuspendPoint == nil
}

func loopCurrentBirthProduceV1(
	binding ReleaseBindingV1, ops []Operation, block string,
) (Operation, bool) {
	for _, op := range ops {
		if op.Block != block || op.Kind != OpCall ||
			!releaseOperationValuesContain(binding.ValueID, op.Outputs) ||
			binding.BirthID != op.ID+":output:0" ||
			len(op.ReleaseUses) != 1 ||
			op.ReleaseUses[0].Role != ReleaseUseProduce ||
			op.ReleaseUses[0].BindingID != binding.ID ||
			op.Note != "core.island_new" {
			continue
		}
		return op, true
	}
	return Operation{}, false
}

func (b *builder) finishLoopCurrentOwnerBodyV1(
	candidate semantics.LoopCurrentOwnerCandidateV1,
) error {
	if candidate.LiteralV2 != nil {
		return b.finishLiteralIslandLoopBodyV2(candidate)
	}
	row := b.loopCurrentOwnerPhiV1
	if row == nil || b.current != row.BodyBlock || len(row.Incoming) != 1 {
		return fmt.Errorf("body changed the checked single-backedge CFG")
	}
	block := b.blocks[b.blockIndex[b.current]]
	if len(block.Ops) != 7 {
		return fmt.Errorf("body has extra or omitted operations")
	}
	ops := make([]Operation, len(block.Ops))
	for index, id := range block.Ops {
		for _, op := range b.ops {
			if op.ID == id {
				ops[index] = op
				break
			}
		}
		if ops[index].ID != id {
			return fmt.Errorf("body operation membership is incomplete")
		}
	}
	fresh, oldDrop, move, marker, increment := ops[0], ops[3], ops[4], ops[5], ops[6]
	constructorSource, producerSource, bytes, checked :=
		loopCurrentIslandNewFactV1(candidate.Replacement.Value)
	if fresh.Kind != OpCall || fresh.Note != "core.island_new" ||
		!checked || fresh.Source != producerSource ||
		!loopCurrentProducerCallV1(fresh,
			row.ProducerContractDigest, row.ProducerLogicalCallABIDigest) ||
		!equalStrings(fresh.Inputs, []string{fmt.Sprint(bytes)}) ||
		len(fresh.ReleaseUses) != 1 || fresh.ReleaseUses[0].Role != ReleaseUseProduce ||
		oldDrop.Kind != OpRelease || len(oldDrop.ReleaseUses) != 1 ||
		oldDrop.ReleaseUses[0].Role != ReleaseUseDrop ||
		oldDrop.ReleaseUses[0].BindingID != row.CurrentBindingID ||
		move.Kind != OpAssign || len(move.ReleaseUses) != 2 ||
		move.ReleaseUses[0].Role != ReleaseUseTransfer ||
		move.ReleaseUses[1].Role != ReleaseUseProduce ||
		marker.Kind != OpAssign || marker.Note != nestedIslandActiveRootRebindNoteV2 ||
		increment.Kind != OpAssign || increment.Source != sourceString(candidate.Increment.At) {
		return fmt.Errorf("body lacks ordered fresh/drop/transfer/rebind/increment")
	}
	staged := b.releaseBindingByID[move.ReleaseUses[0].BindingID]
	target := b.releaseBindingByID[move.ReleaseUses[1].BindingID]
	if staged.ID == "" || target.ID == "" ||
		fresh.ReleaseUses[0].BindingID != staged.ID ||
		staged.DescriptorID != row.DescriptorID ||
		target.DescriptorID != row.DescriptorID ||
		target.ValueID != row.LeafValueID ||
		b.releaseBindingByValue[candidate.RootName+"."+row.LeafPath] != target.ID ||
		len(b.releaseBindings) != 4 {
		return fmt.Errorf("body release bindings do not form one generation move")
	}
	use, found := b.terminalReleaseUseForValue(
		candidate.RootName+"."+row.LeafPath,
		ReleaseUseTransfer, target.DescriptorID,
	)
	if !found {
		return fmt.Errorf("fresh generation has no backedge transfer")
	}
	backedge := b.addOperation(Operation{
		Kind: OpAggregate, Source: "loop_backedge@" + row.WhileSource,
		Inputs: []string{target.ValueID}, Note: loopCurrentBackedgeTransferNoteV1,
		ReleaseUses: []ReleaseUseV1{use},
	})
	row.LatchBlock = b.current
	row.Incoming = append(row.Incoming, LoopCurrentOwnerPhiIncomingV1{
		Kind: "backedge", PredBlock: b.current,
		TransferOpID: backedge.ID,
		BindingID:    target.ID, BindingDigest: target.Digest,
		BirthID: target.BirthID, ProduceOpID: move.ID,
		ActionSource: backedge.Source,
	})
	row.Transition = LoopCurrentOwnerPhiTransitionV1{
		AssignSource:      sourceString(candidate.Replacement.At),
		ConstructorSource: constructorSource, ProduceSource: producerSource,
		FreshBytes:       bytes,
		FreshProduceOpID: fresh.ID, FreshBindingID: staged.ID,
		OldDropOpID: oldDrop.ID, TransferProduceOpID: move.ID,
		TargetBindingID: target.ID, RootRebindOpID: marker.ID,
	}
	return nil
}

func (b *builder) restoreLoopCurrentOwnerAfterV1() {
	row := b.loopCurrentOwnerPhiV1
	if row == nil {
		return
	}
	path := row.RootName + "." + row.LeafPath
	if row.LiteralV2 != nil {
		path = literalIslandLoopLeafV2(row.RootName, row.LeafPath)
	}
	b.releaseBindingByValue[path] = row.CurrentBindingID
	b.releaseBindingByValue[row.LeafValueID] = row.CurrentBindingID
}

// verifyLoopCurrentOwnerPhiV1 is a separate path-state proof. The ordinary
// release-group lattice cannot represent a static header binding whose live
// incarnation arrives from either a zero-iteration entry or a backedge.
// Every accepted block and release site is enumerated. No other CFG shape,
// alias, view, branch, or side entry can borrow this exception.
func verifyLoopCurrentOwnerPhiV1(
	fn Function, descriptors map[string]releasecontract.ReleaseDescriptorV1,
) error {
	if len(fn.LoopCurrentOwnerPhisV1) == 1 && fn.LoopCurrentOwnerPhisV1[0].LiteralV2 != nil {
		return VerifyLiteralIslandLoopPhiV2(fn, descriptors)
	}
	if len(fn.LoopCurrentOwnerPhisV1) != 1 || len(fn.Blocks) != 4 ||
		len(fn.ReleaseBindings) != 4 || fn.ReleaseUnsupported != nil {
		return fmt.Errorf("plir loop current: %s requires one closed four-block phi", fn.Name)
	}
	row := fn.LoopCurrentOwnerPhisV1[0]
	if row.Schema != LoopCurrentOwnerPhiSchemaV1 || row.Module != fn.Module ||
		row.FunctionID != fn.Name || row.WhileSource == "" ||
		row.InitialSource == "" ||
		row.InitialSource != row.InitialConstructorSource ||
		row.InitialProduceSource == "" || row.InitialBytes <= 0 ||
		row.ProducerContractDigest == "" ||
		row.ProducerLogicalCallABIDigest == "" ||
		row.Transition.ConstructorSource == "" ||
		row.Transition.ProduceSource == "" ||
		row.Transition.FreshBytes <= 0 ||
		row.IndexLocal == "" || row.LimitParam == "" ||
		row.RootName == "" || row.RootType == "" || row.LeafPath == "" ||
		row.EnumType == "" || row.HeldOrdinal < 0 || row.HeldOrdinal > 1 ||
		row.DescriptorID == "" || row.RootValueID != valueID(ValueLocal, row.RootName) ||
		row.LeafValueID != valueID(ValueLocal, row.RootName+"."+row.LeafPath) ||
		row.CurrentBirthID != "loop_phi:"+row.WhileSource ||
		row.CurrentBindingID != "binding:"+fn.Name+":"+row.CurrentBirthID ||
		row.ExitCleanupSource == "" || row.ExitReturnOpID == "" {
		return fmt.Errorf("plir loop current: %s invalid checked identity", fn.Name)
	}
	if descriptors != nil {
		if _, ok := descriptors[row.DescriptorID]; !ok ||
			!equalStrings(row.GuardIDs,
				descriptorScopedReleaseGuardIDs(row.DescriptorID, descriptors)) ||
			!loopCurrentHeldDescriptorV1(row, descriptors) {
			return fmt.Errorf("plir loop current: %s descriptor/guards differ", fn.Name)
		}
	}
	if len(row.Incoming) != 2 || row.Incoming[0].Kind != "entry" ||
		row.Incoming[1].Kind != "backedge" ||
		row.Incoming[0].PredBlock != row.PreheaderBlock ||
		row.Incoming[1].PredBlock != row.LatchBlock ||
		row.LatchBlock != row.BodyBlock ||
		row.Incoming[0].BindingID == row.Incoming[1].BindingID ||
		row.CurrentBindingID == row.Incoming[0].BindingID ||
		row.CurrentBindingID == row.Incoming[1].BindingID {
		return fmt.Errorf("plir loop current: %s forged incoming generations", fn.Name)
	}
	blocks, ops, err := verifyCFG(fn)
	if err != nil {
		return err
	}
	if err := releaseDataflowOperationMembershipV1(fn, blocks); err != nil {
		return err
	}
	entry, header, body, after := blocks[row.PreheaderBlock], blocks[row.HeaderBlock],
		blocks[row.BodyBlock], blocks[row.AfterBlock]
	if entry.ID == "" || !entry.Entry || entry.Kind != "entry" ||
		header.ID == "" || header.Kind != "while_header" ||
		body.ID == "" || body.Kind != "while_body" ||
		after.ID == "" || after.Kind != "while_after" || !after.Exit ||
		header.Source != row.WhileSource || body.Source != row.WhileSource ||
		after.Source != row.WhileSource ||
		!equalStrings(entry.Succs, []string{header.ID}) ||
		!equalStrings(header.Preds, []string{entry.ID, body.ID}) &&
			!equalStrings(header.Preds, []string{body.ID, entry.ID}) ||
		!equalStrings(header.Succs, []string{body.ID, after.ID}) &&
			!equalStrings(header.Succs, []string{after.ID, body.ID}) ||
		!equalStrings(body.Preds, []string{header.ID}) ||
		!equalStrings(body.Succs, []string{header.ID}) ||
		!equalStrings(after.Preds, []string{header.ID}) || len(after.Succs) != 0 ||
		len(entry.Ops) != 6 || len(header.Ops) != 1 ||
		len(body.Ops) != 8 || len(after.Ops) != 1 || len(fn.Ops) != 16 {
		return fmt.Errorf("plir loop current: %s CFG has a missing or extra path", fn.Name)
	}
	if fn.Blocks[0].ID != entry.ID || fn.Blocks[1].ID != header.ID ||
		fn.Blocks[2].ID != body.ID || fn.Blocks[3].ID != after.ID {
		return fmt.Errorf("plir loop current: %s block execution order differs", fn.Name)
	}
	operationIndex := 0
	for _, block := range []BasicBlock{entry, header, body, after} {
		for _, id := range block.Ops {
			if fn.Ops[operationIndex].ID != id ||
				fn.Ops[operationIndex].Block != block.ID {
				return fmt.Errorf("plir loop current: %s operation execution order differs", fn.Name)
			}
			operationIndex++
		}
	}
	values := map[string]Value{}
	for _, value := range fn.Values {
		values[value.ID] = value
	}
	if values[row.RootValueID].Type != row.RootType ||
		values[valueID(ValueLocal, row.IndexLocal)].Type != "i32" ||
		values[valueID(ValueParam, row.LimitParam)].Type != "i32" {
		return fmt.Errorf("plir loop current: %s root/index/limit type differs", fn.Name)
	}
	bindings := map[string]ReleaseBindingV1{}
	for _, binding := range fn.ReleaseBindings {
		if bindings[binding.ID].ID != "" || binding.TypeName != "island" ||
			binding.DescriptorID != row.DescriptorID {
			return fmt.Errorf("plir loop current: %s duplicate or foreign binding", fn.Name)
		}
		bindings[binding.ID] = binding
	}
	initial := bindings[row.Incoming[0].BindingID]
	current := bindings[row.CurrentBindingID]
	staged := bindings[row.Transition.FreshBindingID]
	target := bindings[row.Incoming[1].BindingID]
	if initial.ID == "" || current.ID == "" || staged.ID == "" || target.ID == "" ||
		target.ID != row.Transition.TargetBindingID ||
		initial.ValueID != row.LeafValueID || current.ValueID != row.LeafValueID ||
		target.ValueID != row.LeafValueID || staged.ValueID == row.LeafValueID ||
		!strings.HasPrefix(staged.ValueID, "local:"+row.RootName+"$overwrite") ||
		!strings.HasSuffix(staged.ValueID, "."+row.LeafPath) ||
		current.BirthID != row.CurrentBirthID ||
		current.Digest != row.CurrentBindingDigest ||
		initial.BirthID != row.Incoming[0].BirthID ||
		initial.Digest != row.Incoming[0].BindingDigest ||
		target.BirthID != row.Incoming[1].BirthID ||
		target.Digest != row.Incoming[1].BindingDigest ||
		initial.ID == staged.ID || initial.ID == target.ID ||
		staged.ID == target.ID || staged.ID == current.ID {
		return fmt.Errorf("plir loop current: %s incoming/current binding mismatch", fn.Name)
	}
	for _, token := range current.Tokens {
		if token.Allocation.Kind != releasecontract.ReleaseAllocationInherited ||
			token.TokenValueID == "" {
			return fmt.Errorf("plir loop current: %s current token is not logical", fn.Name)
		}
	}
	for _, binding := range []ReleaseBindingV1{initial, staged, target} {
		for _, token := range binding.Tokens {
			for _, currentToken := range current.Tokens {
				if token.TokenValueID == currentToken.TokenValueID {
					return fmt.Errorf("plir loop current: %s reused a physical token", fn.Name)
				}
			}
		}
	}
	e := loopCurrentBlockOpsV1(entry, ops)
	h := loopCurrentBlockOpsV1(header, ops)
	b := loopCurrentBlockOpsV1(body, ops)
	a := loopCurrentBlockOpsV1(after, ops)
	if e[0].Kind != OpUnsafe || len(e[0].Inputs) != 0 ||
		len(e[0].Outputs) != 0 || len(e[0].ReleaseUses) != 0 ||
		!loopCurrentProducerCallV1(e[1], row.ProducerContractDigest,
			row.ProducerLogicalCallABIDigest) ||
		e[1].Source != row.InitialProduceSource ||
		!equalStrings(e[1].Inputs, []string{fmt.Sprint(row.InitialBytes)}) ||
		!equalStrings(e[1].Outputs, []string{row.LeafValueID}) ||
		e[1].ID != row.Incoming[0].ProduceOpID || e[1].Note != "core.island_new" ||
		!loopCurrentOneUseV1(e[1], ReleaseUseProduce, initial, row.GuardIDs) ||
		initial.BirthID != e[1].ID+":output:0" ||
		!releaseOperationValuesContain(initial.ValueID, e[1].Outputs) ||
		e[2].Kind != OpAggregate || e[2].Note != "sum aggregate" ||
		e[2].Source != row.InitialSource ||
		!equalStrings(e[2].Inputs, []string{row.RootName + "." + row.LeafPath}) ||
		!equalStrings(e[2].Outputs, []string{row.RootName + ".value"}) ||
		len(e[2].ReleaseUses) != 0 ||
		e[3].Kind != OpAggregate || e[3].Note != "sum aggregate" ||
		e[3].Source != row.InitialSource ||
		!equalStrings(e[3].Inputs, e[2].Outputs) ||
		!equalStrings(e[3].Outputs, []string{row.RootName}) ||
		len(e[3].ReleaseUses) != 0 ||
		e[4].Kind != OpAssign || !equalStrings(e[4].Inputs, []string{"0"}) ||
		!equalStrings(e[4].Outputs, []string{row.IndexLocal}) ||
		len(e[4].ReleaseUses) != 0 ||
		e[5].ID != row.Incoming[0].TransferOpID ||
		e[5].Kind != OpAggregate || e[5].Note != loopCurrentEntryTransferNoteV1 ||
		e[5].Source != row.Incoming[0].ActionSource ||
		!equalStrings(e[5].Inputs, []string{row.LeafValueID}) ||
		len(e[5].Outputs) != 0 ||
		!loopCurrentOneUseV1(e[5], ReleaseUseTransfer, initial, row.GuardIDs) ||
		h[0].ID != row.GuardOpID || h[0].Kind != OpGuard ||
		h[0].Source != row.WhileSource ||
		!equalStrings(h[0].Inputs, []string{row.IndexLocal + " < " + row.LimitParam}) ||
		len(h[0].ReleaseUses) != 0 {
		return fmt.Errorf("plir loop current: %s entry/guard predecessor proof differs", fn.Name)
	}
	stagedRoot := strings.TrimSuffix(strings.TrimPrefix(staged.ValueID, "local:"),
		"."+row.LeafPath)
	if b[0].ID != row.Transition.FreshProduceOpID ||
		!loopCurrentProducerCallV1(b[0], row.ProducerContractDigest,
			row.ProducerLogicalCallABIDigest) ||
		b[0].Note != "core.island_new" ||
		b[0].Source != row.Transition.ProduceSource ||
		!equalStrings(b[0].Inputs, []string{fmt.Sprint(row.Transition.FreshBytes)}) ||
		!equalStrings(b[0].Outputs, []string{staged.ValueID}) ||
		!loopCurrentOneUseV1(b[0], ReleaseUseProduce, staged, row.GuardIDs) ||
		staged.BirthID != b[0].ID+":output:0" ||
		!releaseOperationValuesContain(staged.ValueID, b[0].Outputs) ||
		b[1].Kind != OpAggregate || b[1].Note != "sum aggregate" ||
		b[1].Source != row.Transition.ConstructorSource ||
		!equalStrings(b[1].Inputs, []string{stagedRoot + "." + row.LeafPath}) ||
		!equalStrings(b[1].Outputs, []string{stagedRoot + ".value"}) ||
		len(b[1].ReleaseUses) != 0 ||
		b[2].Kind != OpAggregate || b[2].Note != "sum aggregate" ||
		b[2].Source != row.Transition.ConstructorSource ||
		!equalStrings(b[2].Inputs, b[1].Outputs) ||
		!equalStrings(b[2].Outputs, []string{stagedRoot}) ||
		len(b[2].ReleaseUses) != 0 ||
		b[3].ID != row.Transition.OldDropOpID || b[3].Kind != OpRelease ||
		b[3].Source != row.Transition.AssignSource ||
		!equalStrings(b[3].Inputs, []string{row.LeafValueID}) ||
		!loopCurrentOneUseV1(b[3], ReleaseUseDrop, current, row.GuardIDs) ||
		b[4].ID != row.Transition.TransferProduceOpID || b[4].Kind != OpAssign ||
		b[4].Source != row.Transition.AssignSource ||
		!equalStrings(b[4].Inputs, []string{stagedRoot + "." + row.LeafPath}) ||
		!equalStrings(b[4].Outputs, []string{row.RootName + "." + row.LeafPath}) ||
		len(b[4].ReleaseUses) != 2 ||
		!loopCurrentUseV1(b[4].ReleaseUses[0], ReleaseUseTransfer, staged, row.GuardIDs) ||
		!loopCurrentUseV1(b[4].ReleaseUses[1], ReleaseUseProduce, target, row.GuardIDs) ||
		target.BirthID != b[4].ID+":output:0" ||
		b[5].ID != row.Transition.RootRebindOpID || b[5].Kind != OpAssign ||
		b[5].Note != nestedIslandActiveRootRebindNoteV2 ||
		b[5].Source != row.Transition.AssignSource ||
		!equalStrings(b[5].Inputs, []string{fmt.Sprintf(
			"active_sum:enum:%s.held:%d", row.EnumType, row.HeldOrdinal)}) ||
		!equalStrings(b[5].Outputs, []string{row.RootName}) ||
		len(b[5].ReleaseUses) != 0 ||
		b[6].Kind != OpAssign ||
		!equalStrings(b[6].Inputs, []string{row.IndexLocal + " + 1"}) ||
		!equalStrings(b[6].Outputs, []string{row.IndexLocal}) ||
		len(b[6].ReleaseUses) != 0 ||
		b[7].ID != row.Incoming[1].TransferOpID ||
		b[7].Kind != OpAggregate || b[7].Note != loopCurrentBackedgeTransferNoteV1 ||
		b[7].Source != row.Incoming[1].ActionSource ||
		!equalStrings(b[7].Inputs, []string{row.LeafValueID}) ||
		len(b[7].Outputs) != 0 ||
		!loopCurrentOneUseV1(b[7], ReleaseUseTransfer, target, row.GuardIDs) ||
		b[4].ID != row.Incoming[1].ProduceOpID {
		return fmt.Errorf(
			"plir loop current: %s backedge does not retire the current generation",
			fn.Name,
		)
	}
	if a[0].ID != row.ExitReturnOpID || a[0].Kind != OpReturn ||
		row.ExitCleanupSource != "return@"+a[0].Source ||
		!equalStrings(a[0].Inputs, []string{row.IndexLocal}) ||
		len(a[0].ReleaseUses) != 0 || len(fn.CleanupPlan) != 1 {
		return fmt.Errorf("plir loop current: %s zero-iteration exit differs", fn.Name)
	}
	cleanup := fn.CleanupPlan[0]
	if cleanup.Kind != cleanupKindOwnedValue ||
		cleanup.OwnerPath != row.RootName+"."+row.LeafPath ||
		cleanup.Source != row.ExitCleanupSource || cleanup.Block != after.ID ||
		cleanup.AfterOp != a[0].ID || cleanup.ReleaseBindingID != current.ID ||
		cleanup.ReleaseDescriptorID != row.DescriptorID ||
		!equalStrings(cleanup.GuardIDs, row.GuardIDs) {
		return fmt.Errorf("plir loop current: %s exit cleanup lacks the current owner", fn.Name)
	}
	return nil
}

// The marker ordinal must come from the checked optional -> held enum guard,
// not from the row or the marker alone. The leaf descriptor is the same one
// used by every incoming/current binding and release action.
func loopCurrentHeldDescriptorV1(
	row LoopCurrentOwnerPhiV1,
	descriptors map[string]releasecontract.ReleaseDescriptorV1,
) bool {
	if row.RootType != row.EnumType+"?" || row.LeafPath != "value.held.0" {
		return false
	}
	optionalShape := releaseDataflowSumShapeIDV2(
		releasecontract.ReleaseLayoutOptional, row.RootType, 1,
	)
	enumShape := releaseDataflowSumShapeIDV2(
		releasecontract.ReleaseLayoutEnum, row.EnumType, 2,
	)
	leaf, found := descriptors[row.DescriptorID]
	if !found || leaf.Layout.Kind != releasecontract.ReleaseLayoutIsland ||
		leaf.Action.Kind != releasecontract.ReleaseActionIsland {
		return false
	}
	matches := 0
	for _, optional := range descriptors {
		if optional.Layout.Kind != releasecontract.ReleaseLayoutOptional ||
			optional.Layout.ShapeID != optionalShape || optional.Layout.Arity != 1 ||
			optional.Action.Kind != releasecontract.ReleaseActionChildren ||
			len(optional.Children) != 1 {
			continue
		}
		present := optional.Children[0]
		if present.Path != "value" || len(present.Guards) != 1 ||
			present.Guards[0].Kind != releasecontract.ReleaseGuardOptionalPresent ||
			present.Guards[0].ValuePath != "value" || present.Guards[0].ID == "" {
			continue
		}
		enum, found := descriptors[present.DescriptorID]
		if !found || enum.Layout.Kind != releasecontract.ReleaseLayoutEnum ||
			enum.Layout.ShapeID != enumShape || enum.Layout.Arity != 2 ||
			enum.Action.Kind != releasecontract.ReleaseActionChildren ||
			len(enum.Children) != 1 {
			continue
		}
		held := enum.Children[0]
		if held.Path != "held.0" || held.DescriptorID != row.DescriptorID ||
			len(held.Guards) != 1 ||
			held.Guards[0].Kind != releasecontract.ReleaseGuardEnumTagEq ||
			held.Guards[0].ValuePath != "tag" || held.Guards[0].ID == "" ||
			held.Guards[0].ExpectedOrdinal == nil ||
			*held.Guards[0].ExpectedOrdinal != row.HeldOrdinal {
			continue
		}
		matches++
	}
	return matches == 1
}

func loopCurrentBlockOpsV1(block BasicBlock, operations map[string]Operation) []Operation {
	out := make([]Operation, len(block.Ops))
	for index, id := range block.Ops {
		out[index] = operations[id]
	}
	return out
}

func loopCurrentOneUseV1(
	op Operation, role ReleaseUseRole, binding ReleaseBindingV1, guards []string,
) bool {
	return len(op.ReleaseUses) == 1 &&
		loopCurrentUseV1(op.ReleaseUses[0], role, binding, guards)
}

func loopCurrentUseV1(
	use ReleaseUseV1, role ReleaseUseRole, binding ReleaseBindingV1, guards []string,
) bool {
	return use.Role == role && use.BindingID == binding.ID &&
		use.DescriptorID == binding.DescriptorID &&
		equalStrings(use.GuardIDs, guards)
}

// CheckedLoopCurrentOwnerPhisV1 gives the planner verified rows in canonical
// function order. This verifies logical path identity only. It does not admit
// physical lowering or native output.
func CheckedLoopCurrentOwnerPhisV1(prog *Program) ([]LoopCurrentOwnerPhiV1, error) {
	if prog == nil {
		return nil, fmt.Errorf("plir loop current: missing program")
	}
	var rows []LoopCurrentOwnerPhiV1
	descriptors := make(map[string]releasecontract.ReleaseDescriptorV1,
		len(prog.ReleaseDescriptorPool.Descriptors))
	for _, descriptor := range prog.ReleaseDescriptorPool.Descriptors {
		if descriptor.ID == "" || descriptors[descriptor.ID].ID != "" {
			return nil, fmt.Errorf("plir loop current: duplicate release descriptor")
		}
		descriptors[descriptor.ID] = descriptor
	}
	seen := map[string]bool{}
	for _, fn := range prog.Funcs {
		if len(fn.LoopCurrentOwnerPhisV1) == 0 {
			continue
		}
		if err := verifyLoopCurrentOwnerPhiV1(fn, descriptors); err != nil {
			return nil, err
		}
		row := fn.LoopCurrentOwnerPhisV1[0]
		key := row.Module + "\x00" + row.FunctionID + "\x00" + row.WhileSource
		if seen[key] {
			return nil, fmt.Errorf("plir loop current: duplicate checked row %s", fn.Name)
		}
		seen[key] = true
		rows = append(rows, CloneLoopCurrentOwnerPhiV1(row))
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Module != rows[j].Module {
			return rows[i].Module < rows[j].Module
		}
		if rows[i].FunctionID != rows[j].FunctionID {
			return rows[i].FunctionID < rows[j].FunctionID
		}
		return rows[i].WhileSource < rows[j].WhileSource
	})
	if len(rows) != 0 {
		if err := VerifyProgram(prog); err != nil {
			return nil, err
		}
	}
	return rows, nil
}
