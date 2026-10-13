package plir

import (
	"fmt"
	"reflect"
	"strings"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

// LiteralIslandLoopSourceV2 binds the parameter-free literal grammar. A nil
// extension selects the unchanged V1 branch. No extension selects itself
// without the explicit policy in the checked function.
type LiteralIslandLoopSourceV2 struct {
	Limit          int32                             `json:"limit"`
	Initial        LiteralIslandLoopBirthSiteV2      `json:"initial"`
	IndexInitial   frontend.Position                 `json:"index_initial"`
	IndexZero      frontend.Position                 `json:"index_zero"`
	Condition      frontend.Position                 `json:"condition"`
	ConditionIndex frontend.Position                 `json:"condition_index"`
	ConditionLimit frontend.Position                 `json:"condition_limit"`
	Increment      frontend.Position                 `json:"increment"`
	IncrementExpr  frontend.Position                 `json:"increment_expr"`
	IncrementIndex frontend.Position                 `json:"increment_index"`
	IncrementOne   frontend.Position                 `json:"increment_one"`
	ExitValue      frontend.Position                 `json:"exit_value"`
	Sites          []LiteralIslandLoopBirthSiteV2    `json:"sites"`
	Transitions    []LoopCurrentOwnerPhiTransitionV1 `json:"transitions"`
}

type LiteralIslandLoopBirthSiteV2 struct {
	Assignment  frontend.Position `json:"assignment"`
	Constructor frontend.Position `json:"constructor"`
	Producer    frontend.Position `json:"producer"`
	Size        frontend.Position `json:"size"`
}

func literalIslandLoopBirthFactV2(expr frontend.Expr) (LiteralIslandLoopBirthSiteV2, int32, bool) {
	call, ok := expr.(*frontend.CallExpr)
	if !ok || len(call.Args) != 1 {
		return LiteralIslandLoopBirthSiteV2{}, 0, false
	}
	producer := call
	if call.Name != "core.island_new" {
		producer, ok = call.Args[0].(*frontend.CallExpr)
		if !ok {
			return LiteralIslandLoopBirthSiteV2{}, 0, false
		}
	}
	if producer.Name != "core.island_new" || len(producer.Args) != 1 {
		return LiteralIslandLoopBirthSiteV2{}, 0, false
	}
	number, ok := producer.Args[0].(*frontend.NumberExpr)
	if !ok {
		return LiteralIslandLoopBirthSiteV2{}, 0, false
	}
	bytes, valid := number.Int32Value()
	return LiteralIslandLoopBirthSiteV2{
		Constructor: call.At, Producer: producer.At, Size: number.At}, bytes, valid && bytes > 0
}

// LiteralIslandLoopSourceFromCheckedV2 is also replayed by lower against the
// actual checked AST. The pointers are never carried in frontend wire structs.
func LiteralIslandLoopSourceFromCheckedV2(
	candidate semantics.LoopCurrentOwnerCandidateV1) (LiteralIslandLoopSourceV2, bool) {
	if candidate.LiteralV2 == nil || len(candidate.LiteralV2.Replacements) < 1 ||
		len(candidate.
			LiteralV2.Replacements) > 2 || candidate.Initial == nil || candidate.IndexInitial == nil ||
		candidate.While == nil || candidate.Increment == nil || candidate.Exit == nil {
		return LiteralIslandLoopSourceV2{}, false
	}
	initial, _, ok := literalIslandLoopBirthFactV2(candidate.Initial.Value)
	if !ok {
		return LiteralIslandLoopSourceV2{}, false
	}
	initial.Assignment = candidate.Initial.At
	zero, zeroOK := candidate.IndexInitial.Value.(*frontend.NumberExpr)
	cond, condOK := candidate.While.Cond.(*frontend.BinaryExpr)
	inc, incOK := candidate.Increment.Value.(*frontend.BinaryExpr)
	exit, exitOK := candidate.Exit.Value.(*frontend.NumberExpr)
	if !zeroOK || !condOK || !incOK || !exitOK {
		return LiteralIslandLoopSourceV2{}, false
	}
	condIndex, condIndexOK := cond.Left.(*frontend.IdentExpr)
	condLimit, condLimitOK := cond.Right.(*frontend.NumberExpr)
	incIndex, incIndexOK := inc.Left.(*frontend.IdentExpr)
	incOne, incOneOK := inc.Right.(*frontend.NumberExpr)
	if !condIndexOK || !condLimitOK || !incIndexOK || !incOneOK {
		return LiteralIslandLoopSourceV2{}, false
	}
	out := LiteralIslandLoopSourceV2{Limit: candidate.LiteralV2.Limit, Initial: initial,
		IndexInitial: candidate.IndexInitial.At, IndexZero: zero.At,
		Condition: cond.At, ConditionIndex: condIndex.At, ConditionLimit: condLimit.At,
		Increment: candidate.Increment.At, IncrementExpr: inc.At, IncrementIndex: incIndex.At,
		IncrementOne: incOne.At, ExitValue: exit.At}
	for _, replacement := range candidate.LiteralV2.Replacements {
		if replacement == nil {
			return LiteralIslandLoopSourceV2{}, false
		}
		site, _, ok := literalIslandLoopBirthFactV2(replacement.Value)
		if !ok {
			return LiteralIslandLoopSourceV2{}, false
		}
		site.Assignment = replacement.At
		out.Sites = append(out.Sites, site)
	}
	return out, true
}

func literalIslandLoopLeafV2(root, path string) string {
	if path == "" {
		return root
	}
	return root + "." + path
}

func (b *builder) beginLiteralIslandLoopPhiV2(
	candidate semantics.LoopCurrentOwnerCandidateV1, preheader string) error {
	if !b.fn.ExplicitMemoryRuntimeV2 || b.current != preheader || b.loopCurrentOwnerPhiV1 != nil {
		return fmt.Errorf("literal Island loop lacks explicit checked preheader")
	}
	facts, ok := LiteralIslandLoopSourceFromCheckedV2(candidate)
	if !ok {
		return fmt.Errorf("literal Island loop lacks complete checked positions")
	}
	path := ""
	if candidate.RootType != "island" {
		leaves, ok := semantics.OwnedReleaseSumLeavesV2(candidate.RootType, b.types)
		if !ok || len(leaves) != 1 || leaves[0].TypeName != "island" || leaves[0].Path != "value.held.0" {
			return fmt.Errorf("literal Island loop lacks the exact guarded leaf")
		}
		path = leaves[0].Path
	}
	leaf := literalIslandLoopLeafV2(candidate.RootName, path)
	initial, found := b.releaseBindingForValue(leaf)
	producer, produced := loopCurrentBirthProduceV1(initial, b.ops, preheader)
	summary, authenticated := loopCurrentIslandProducerSummaryV1(b.funcs)
	_, bytes, direct := literalIslandLoopBirthFactV2(candidate.Initial.Value)
	if !found || len(b.releaseBindings) != 1 || initial.TypeName != "island" ||
		initial.ValueID != valueID(ValueLocal, leaf) || !produced || !authenticated || !direct ||
		producer.Source != sourceString(facts.Initial.Producer) ||
		!loopCurrentProducerCallV1(producer, summary.ContractDigest, summary.LogicalCallABIDigest) ||
		!equalStrings(producer.Inputs, []string{fmt.Sprint(bytes)}) {
		return fmt.Errorf("literal Island loop entry birth differs from checked source")
	}
	use, found := b.terminalReleaseUseForValue(leaf, ReleaseUseTransfer, initial.DescriptorID)
	if !found {
		return fmt.Errorf("literal Island loop entry transfer missing")
	}
	whileSource := sourceString(candidate.While.At)
	entry := b.addOperation(Operation{Kind: OpAggregate, Source: "loop_entry@" + whileSource,
		Inputs: []string{
			initial.ValueID}, Note: loopCurrentEntryTransferNoteV1, ReleaseUses: []ReleaseUseV1{use}})
	birth := "loop_phi:" + whileSource
	current, err := releasecontract.FinalizeReleaseBindingV1(releasecontract.ReleaseBindingV1{
		ID: "binding:" + b.fn.Name + ":" + birth, FunctionID: b.fn.Name, ValueID: initial.ValueID,
		BirthID: birth, TypeName: "island", DescriptorID: initial.DescriptorID,
	}, b.releasePool)
	if err != nil {
		return err
	}
	delete(b.releaseBindingByValue, leaf)
	delete(b.releaseBindingByValue, initial.ValueID)
	if err := b.addCallResultReleaseValues(
		current, leaf, Operation{Kind: OpAggregate, Source: whileSource}); err != nil {
		return err
	}
	if err := b.registerReleaseBinding(current, leaf); err != nil {
		return err
	}
	b.appendReleaseBirth(leaf, current.ID)
	row := LoopCurrentOwnerPhiV1{
		Schema: LoopCurrentOwnerPhiSchemaV1, Module: b.fn.Module, FunctionID: b.fn.Name,
		WhileSource: whileSource, InitialSource: sourceString(facts.Initial.Constructor),
		InitialConstructorSource: sourceString(
			facts.Initial.Constructor), InitialProduceSource: sourceString(facts.Initial.Producer),
		InitialBytes: bytes, ProducerContractDigest: summary.
				ContractDigest, ProducerLogicalCallABIDigest: summary.LogicalCallABIDigest,
		IndexLocal: candidate.IndexName, RootName: candidate.RootName, RootType: candidate.RootType,
		RootValueID: valueID(
			ValueLocal, candidate.RootName), LeafValueID: initial.ValueID, LeafPath: path,
		EnumType: candidate.
			EnumType, HeldOrdinal: candidate.HeldOrdinal, DescriptorID: initial.DescriptorID,
		GuardIDs: releaseDescriptorGuardIDs(
			b.releasePool, initial.DescriptorID), PreheaderBlock: preheader,
		CurrentBindingID: current.
			ID, CurrentBirthID: current.BirthID, CurrentBindingDigest: current.Digest,
		Incoming: []LoopCurrentOwnerPhiIncomingV1{{
			Kind: "entry", PredBlock: preheader, TransferOpID: entry.ID,
			BindingID: initial.ID, BindingDigest: initial.
					Digest, BirthID: initial.BirthID, ProduceOpID: producer.ID, ActionSource: entry.Source}},
		ExitCleanupSource: "return@" + sourceString(candidate.Exit.At), LiteralV2: &facts}
	b.loopCurrentOwnerPhiV1 = &row
	return nil
}

// Only a checked bare-Island loop uses this staging extension. Ordinary
// assignments retain their existing path and cannot acquire a phi by name.
func (b *builder) walkLiteralIslandLoopAssignmentV2(stmt *frontend.AssignStmt) bool {
	row := b.loopCurrentOwnerPhiV1
	if row ==
		nil || row.LiteralV2 == nil || row.RootType != "island" || !b.fn.ExplicitMemoryRuntimeV2 {
		return false
	}
	candidate, ok := semantics.CheckedLoopCurrentOwnerCandidateV1(b.fn, b.types)
	if !ok || candidate.LiteralV2 == nil {
		b.setReleaseError("plir: literal Island loop source disappeared")
		return true
	}
	matched := false
	for _, site := range candidate.LiteralV2.Replacements {
		if site == stmt {
			matched = true
		}
	}
	if !matched {
		return false
	}
	old, found := b.releaseBindingForValue(row.RootName)
	if !found || old.TypeName != "island" {
		b.setReleaseError("plir: literal Island loop lacks current owner")
		return true
	}
	staged := fmt.Sprintf("%s$overwrite%d", row.RootName, b.opSeq)
	b.walkExpr(stmt.Value, staged)
	if b.releaseErr != nil {
		return true
	}
	drop, found := b.terminalReleaseUseForValue(row.RootName, ReleaseUseDrop, old.DescriptorID)
	if !found {
		b.setReleaseError("plir: literal Island loop lacks old drop")
		return true
	}
	b.addOperation(Operation{
		Kind: OpRelease, Source: sourceString(stmt.At), Inputs: []string{old.ValueID},
		Note: ("owned overwrite drops previous value after RHS evaluatio" +
			"n"), ReleaseUses: []ReleaseUseV1{drop}})
	delete(b.releaseBindingByValue, row.RootName)
	index := b.recordLocalAssignmentPath(row.RootName, staged, stmt.At)
	b.attachNestedIslandActiveMoveV2(index, staged, row.RootName)
	return true
}

func (
	b *builder) finishLiteralIslandLoopBodyV2(candidate semantics.LoopCurrentOwnerCandidateV1) error {
	row := b.loopCurrentOwnerPhiV1
	if row == nil || row.LiteralV2 ==
		nil || candidate.LiteralV2 == nil || b.current != row.BodyBlock || len(row.Incoming) != 1 {
		return fmt.Errorf("literal Island loop changed its closed body")
	}
	block := b.blocks[b.blockIndex[b.current]]
	opsByID := map[string]Operation{}
	for _, op := range b.ops {
		opsByID[op.ID] = op
	}
	ops := loopCurrentBlockOpsV1(block, opsByID)
	stride := 3
	if row.RootType != "island" {
		stride = 6
	}
	if len(ops) != stride*len(candidate.LiteralV2.Replacements)+1 {
		return fmt.Errorf("literal Island loop has extra or omitted operations")
	}
	oldID := row.CurrentBindingID
	for i, replacement := range candidate.LiteralV2.Replacements {
		base := i * stride
		fresh, drop, move := ops[base], ops[base+stride-2], ops[base+stride-1]
		markerID := ""
		if stride == 6 {
			drop, move = ops[base+3], ops[base+4]
			markerID = ops[base+5].ID
		}
		site, bytes, valid := literalIslandLoopBirthFactV2(replacement.Value)
		if !valid ||
			len(fresh.ReleaseUses) != 1 || len(drop.ReleaseUses) != 1 || len(move.ReleaseUses) != 2 ||
			fresh.ReleaseUses[0].Role != ReleaseUseProduce || drop.ReleaseUses[0].Role != ReleaseUseDrop ||
			drop.ReleaseUses[0].BindingID != oldID || move.ReleaseUses[0].Role != ReleaseUseTransfer ||
			move.ReleaseUses[1].
				Role != ReleaseUseProduce || move.ReleaseUses[0].BindingID != fresh.ReleaseUses[0].BindingID {
			return fmt.Errorf("literal Island loop lacks ordered replacement %d", i)
		}
		row.LiteralV2.Transitions = append(row.LiteralV2.Transitions, LoopCurrentOwnerPhiTransitionV1{
			AssignSource:      sourceString(replacement.At),
			ConstructorSource: sourceString(site.Constructor), ProduceSource: sourceString(site.Producer),
			FreshBytes: bytes, FreshProduceOpID: fresh.ID, FreshBindingID: fresh.ReleaseUses[0].BindingID,
			OldDropOpID: drop.ID, TransferProduceOpID: move.
					ID, TargetBindingID: move.ReleaseUses[1].BindingID, RootRebindOpID: markerID})
		oldID = move.ReleaseUses[1].BindingID
	}
	leaf := literalIslandLoopLeafV2(row.RootName, row.LeafPath)
	last := b.releaseBindingByID[oldID]
	use, found := b.terminalReleaseUseForValue(leaf, ReleaseUseTransfer, row.DescriptorID)
	if !found || last.ID == "" || last.ValueID != row.LeafValueID {
		return fmt.Errorf("literal Island loop lacks final predecessor transfer")
	}
	back := b.addOperation(Operation{Kind: OpAggregate, Source: "loop_backedge@" + row.WhileSource,
		Inputs: []string{
			row.LeafValueID}, Note: loopCurrentBackedgeTransferNoteV1, ReleaseUses: []ReleaseUseV1{use}})
	row.LatchBlock = b.current
	row.Incoming = append(row.
		Incoming, LoopCurrentOwnerPhiIncomingV1{Kind: "backedge", PredBlock: b.current,
		TransferOpID: back.ID, BindingID: last.ID, BindingDigest: last.Digest, BirthID: last.BirthID,
		ProduceOpID: row.LiteralV2.
			Transitions[len(row.LiteralV2.Transitions)-1].TransferProduceOpID, ActionSource: back.Source})
	return nil
}

// VerifyLiteralIslandLoopPhiV2 is the exact logical replay. It is used by the
// planner and does not authorize an executable without the physical proof.
func VerifyLiteralIslandLoopPhiV2(
	fn Function, descriptors map[string]releasecontract.ReleaseDescriptorV1) error {
	bad := func(
		reason string) error {
		return fmt.Errorf("plir literal Island loop: %s: %s", fn.Name, reason)
	}
	if !fn.ExplicitMemoryRuntimeV2 ||
		len(fn.LoopCurrentOwnerPhisV1) != 1 || len(fn.Blocks) != 4 || fn.ReleaseUnsupported != nil {
		return bad("missing explicit closed source")
	}
	row := fn.LoopCurrentOwnerPhisV1[0]
	facts := row.LiteralV2
	if facts == nil || row.
		Schema != LoopCurrentOwnerPhiSchemaV1 || row.Module != fn.Module || row.FunctionID != fn.Name ||
		row.WhileSource == "" || row.InitialBytes <=
		0 || facts.Limit <= 0 || len(facts.Transitions) < 1 || len(facts.Transitions) > 2 ||
		len(facts.Sites) != len(facts.
			Transitions) || row.Transition != (LoopCurrentOwnerPhiTransitionV1{}) || row.LimitParam != "" ||
		row.RootName ==
			"" || row.IndexLocal == "" || row.RootName == row.IndexLocal || row.DescriptorID == "" ||
		row.RootValueID != valueID(ValueLocal, row.RootName) ||
		row.LeafValueID != valueID(ValueLocal, literalIslandLoopLeafV2(row.RootName, row.LeafPath)) ||
		row.InitialSource !=
			sourceString(facts.Initial.Constructor) || row.InitialConstructorSource != row.InitialSource ||
		row.InitialProduceSource != sourceString(
			facts.Initial.Producer) || row.InitialSource == "" || row.InitialProduceSource == "" ||
		row.CurrentBirthID != "loop_phi:"+
			row.WhileSource || row.CurrentBindingID != "binding:"+fn.Name+":"+row.CurrentBirthID ||
		row.ProducerContractDigest ==
			"" || row.ProducerLogicalCallABIDigest == "" || row.ExitReturnOpID == "" ||
		fn.Summary == nil || len(
		fn.Summary.ParamTypes) != 0 || fn.Summary.ReturnType != "i32" || fn.Summary.ThrowsType != "" ||
		!fn.Summary.RequiresMemDomain || fn.Summary.ContractDigest == "" {
		return bad("invalid checked identity")
	}
	bare := row.RootType == "island"
	if bare && (row.LeafPath != "" || row.EnumType != "" || row.HeldOrdinal != 0) ||
		!bare && (row.RootType != row.EnumType+"?" || row.
			LeafPath != "value.held.0" || row.EnumType == "" || row.HeldOrdinal < 0 || row.HeldOrdinal > 1) {
		return bad("unsupported exact root")
	}
	if descriptors != nil {
		leaf, found := descriptors[row.DescriptorID]
		if !found || leaf.Layout.Kind !=
			releasecontract.ReleaseLayoutIsland || leaf.Action.Kind != releasecontract.ReleaseActionIsland ||
			!equalStrings(row.GuardIDs, descriptorScopedReleaseGuardIDs(row.DescriptorID, descriptors)) ||
			bare && len(row.GuardIDs) != 0 || !bare && !loopCurrentHeldDescriptorV1(row, descriptors) {
			return bad("descriptor or ordered guards differ")
		}
	}
	blocks, ops, err := verifyCFG(fn)
	if err != nil {
		return err
	}
	if err := releaseDataflowOperationMembershipV1(fn, blocks); err != nil {
		return err
	}
	e, h, b, a :=
		blocks[row.PreheaderBlock], blocks[row.HeaderBlock], blocks[row.BodyBlock], blocks[row.AfterBlock]
	entryCount, stride := 6, 6
	if bare {
		entryCount, stride = 4, 3
	}
	bodyCount := stride*len(facts.Transitions) + 2
	if len(fn.Ops) != entryCount+1+bodyCount+
		1 || len(e.Ops) != entryCount || len(h.Ops) != 1 || len(b.Ops) != bodyCount || len(a.Ops) != 1 ||
		!e.Entry || e.Kind != "entry" ||
		h.Kind != "while_header" || b.Kind != "while_body" || a.Kind != "while_after" || !a.Exit ||
		h.Source != row.WhileSource || b.Source != row.WhileSource || a.Source != row.WhileSource ||
		!equalStrings(e.Succs, []string{h.ID}) || !sameLiteralLoopSetV2(h.Preds, []string{e.ID, b.ID}) ||
		!sameLiteralLoopSetV2(h.Succs, []string{b.ID, a.ID}) || !equalStrings(b.Preds, []string{h.ID}) ||
		!equalStrings(
			b.Succs, []string{h.ID}) || !equalStrings(a.Preds, []string{h.ID}) || len(a.Succs) != 0 ||
		row.LatchBlock != b.ID ||
		len(row.Incoming) != 2 || row.Incoming[0].Kind != "entry" || row.Incoming[1].Kind != "backedge" ||
		row.Incoming[0].PredBlock != e.ID || row.Incoming[1].PredBlock != b.ID {
		return bad("CFG or predecessor set differs")
	}
	operationIndex := 0
	for i, block := range []BasicBlock{e, h, b, a} {
		if fn.Blocks[i].ID != block.ID {
			return bad("block execution order differs")
		}
		for _, id := range block.Ops {
			if fn.Ops[operationIndex].ID != id || fn.Ops[operationIndex].Block != block.ID {
				return bad("operation execution order differs")
			}
			operationIndex++
		}
	}
	values := map[string]Value{}
	for _, v := range fn.Values {
		if values[v.ID].ID != "" {
			return bad("duplicate value")
		}
		values[v.ID] = v
	}
	if values[row.
		RootValueID].Type != row.RootType || values[valueID(ValueLocal, row.IndexLocal)].Type != "i32" {
		return bad("root or induction type differs")
	}
	bindings := map[string]ReleaseBindingV1{}
	if len(fn.ReleaseBindings) != 2+2*len(facts.Transitions) {
		return bad("binding set differs")
	}
	for _, binding := range fn.ReleaseBindings {
		if binding.ID == "" ||
			bindings[binding.ID].ID != "" || binding.FunctionID != fn.Name || binding.TypeName != "island" ||
			binding.
				DescriptorID != row.DescriptorID || len(binding.Tokens) != 0 || len(binding.DropFlags) != 0 {
			return bad("foreign or duplicate binding")
		}
		bindings[binding.ID] = binding
	}
	initial, current := bindings[row.Incoming[0].BindingID], bindings[row.CurrentBindingID]
	if initial.ID == "" || current.ID == "" || initial.
		ID == current.ID || initial.ValueID != row.LeafValueID || current.ValueID != row.LeafValueID ||
		initial.Digest != row.Incoming[0].BindingDigest || initial.BirthID != row.Incoming[0].BirthID ||
		current.BirthID != row.CurrentBirthID || current.Digest != row.CurrentBindingDigest {
		return bad("entry or current binding differs")
	}
	es, hs, bs, as := loopCurrentBlockOpsV1(e,
		ops), loopCurrentBlockOpsV1(h, ops), loopCurrentBlockOpsV1(b, ops), loopCurrentBlockOpsV1(a, ops)
	if es[0].Kind !=
		OpUnsafe || len(es[0].Inputs) != 0 || len(es[0].Outputs) != 0 || len(es[0].ReleaseUses) != 0 ||
		!literalLoopProducerV2(es[1], row.InitialProduceSource,
			row.InitialBytes, initial, row) || es[1].ID != row.Incoming[0].ProduceOpID {
		return bad("entry birth differs")
	}
	if !bare && !literalLoopSumOpsV2(es[2:4], row.InitialSource, row.RootName, row.LeafPath) {
		return bad("entry aggregate ancestry differs")
	}
	indexOp, entryTransfer := es[entryCount-2], es[entryCount-1]
	if indexOp.Kind != OpAssign || indexOp.
		Source != sourceString(facts.IndexInitial) || !equalStrings(indexOp.Inputs, []string{"0"}) ||
		!equalStrings(indexOp.Outputs, []string{row.IndexLocal}) || len(indexOp.ReleaseUses) != 0 ||
		!literalLoopIncomingV2(entryTransfer, row.Incoming[0],
			initial, row.GuardIDs, loopCurrentEntryTransferNoteV1, "loop_entry@"+row.WhileSource) ||
		hs[0].ID != row.GuardOpID ||
		hs[0].Kind != OpGuard || hs[0].Source != row.WhileSource || len(hs[0].ReleaseUses) != 0 ||
		!equalStrings(hs[0].Inputs, []string{fmt.Sprintf("%s < %d", row.IndexLocal, facts.Limit)}) {
		return bad("entry transfer or guard differs")
	}
	used := map[string]bool{initial.ID: true, current.ID: true}
	old := current
	for i, tr := range facts.Transitions {
		base := i * stride
		fresh, drop, move := bs[base], bs[base+stride-2], bs[base+stride-1]
		if !bare {
			drop, move = bs[base+3], bs[base+4]
		}
		site := facts.Sites[i]
		staged, target := bindings[tr.FreshBindingID], bindings[tr.TargetBindingID]
		stagedLeaf := strings.TrimPrefix(staged.ValueID, "local:")
		stagedRoot := stagedLeaf
		if !bare {
			stagedRoot = strings.TrimSuffix(stagedLeaf, "."+row.LeafPath)
		}
		if staged.
			ID == "" || target.ID == "" || staged.ID == target.ID || used[staged.ID] || used[target.ID] ||
			!strings.HasPrefix(stagedRoot,
				row.RootName+"$overwrite") || stagedLeaf != literalIslandLoopLeafV2(stagedRoot, row.LeafPath) ||
			target.ValueID !=
				row.LeafValueID || tr.FreshBytes <= 0 || tr.AssignSource != sourceString(site.Assignment) ||
			tr.ConstructorSource !=
				sourceString(site.Constructor) || tr.ProduceSource != sourceString(site.Producer) ||
			fresh.ID != tr.FreshProduceOpID ||
			!literalLoopProducerV2(fresh, tr.ProduceSource, tr.FreshBytes, staged, row) ||
			drop.ID != tr.OldDropOpID || drop.Kind != OpRelease || drop.Source != tr.AssignSource ||
			!equalStrings(drop.Inputs,
				[]string{row.LeafValueID}) || !loopCurrentOneUseV1(drop, ReleaseUseDrop, old, row.GuardIDs) ||
			move.ID != tr.TransferProduceOpID ||
			move.Kind != OpAssign || move.Source != tr.AssignSource || move.Note != "local assignment" ||
			!equalStrings(move.Inputs, []string{stagedLeaf}) ||
			!equalStrings(move.Outputs, []string{literalIslandLoopLeafV2(row.RootName, row.LeafPath)}) ||
			len(move.ReleaseUses) !=
				2 || !loopCurrentUseV1(move.ReleaseUses[0], ReleaseUseTransfer, staged, row.GuardIDs) ||
			!loopCurrentUseV1(move.ReleaseUses[1],
				ReleaseUseProduce, target, row.GuardIDs) || target.BirthID != move.ID+":output:0" {
			return bad(fmt.Sprintf("replacement %d generation chain differs", i))
		}
		if bare && tr.RootRebindOpID != "" {
			return bad("bare root has a foreign guard marker")
		}
		if !bare {
			marker := bs[base+5]
			if !literalLoopSumOpsV2(bs[base+
				1:base+3], tr.ConstructorSource, stagedRoot, row.LeafPath) || marker.ID != tr.RootRebindOpID ||
				marker.Kind != OpAssign || marker.Source != tr.AssignSource ||
				marker.Note != nestedIslandActiveRootRebindNoteV2 || len(marker.ReleaseUses) != 0 ||
				!equalStrings(marker.
					Inputs, []string{fmt.Sprintf("active_sum:enum:%s.held:%d", row.EnumType, row.HeldOrdinal)}) ||
				!equalStrings(marker.Outputs, []string{row.RootName}) {
				return bad("guarded root ancestry differs")
			}
		}
		used[staged.ID], used[target.ID] = true, true
		old = target
	}
	inc, back := bs[len(bs)-2], bs[len(bs)-1]
	if len(used) != len(bindings) || inc.
		Kind != OpAssign || inc.Source != sourceString(facts.Increment) || len(inc.ReleaseUses) != 0 ||
		!equalStrings(inc.Inputs,
			[]string{row.IndexLocal + " + 1"}) || !equalStrings(inc.Outputs, []string{row.IndexLocal}) ||
		row.Incoming[1].BindingID != old.
			ID || row.Incoming[1].BindingDigest != old.Digest || row.Incoming[1].BirthID != old.BirthID ||
		row.Incoming[1].ProduceOpID != facts.Transitions[len(facts.Transitions)-1].TransferProduceOpID ||
		!literalLoopIncomingV2(back, row.Incoming[1],
			old, row.GuardIDs, loopCurrentBackedgeTransferNoteV1, "loop_backedge@"+row.WhileSource) {
		return bad("final backedge transfer differs")
	}
	if as[0].ID !=
		row.ExitReturnOpID || as[0].Kind != OpReturn || row.ExitCleanupSource != "return@"+as[0].Source ||
		!equalStrings(
			as[0].Inputs, []string{"0"}) || len(as[0].ReleaseUses) != 0 || len(fn.CleanupPlan) != 1 {
		return bad("terminal return differs")
	}
	cleanup := fn.CleanupPlan[0]
	if cleanup.Kind != cleanupKindOwnedValue ||
		cleanup.OwnerPath != literalIslandLoopLeafV2(row.RootName, row.LeafPath) ||
		cleanup.Source != row.ExitCleanupSource || cleanup.Block != a.ID || cleanup.AfterOp != as[0].ID ||
		cleanup.ReleaseBindingID != current.ID ||
		cleanup.ReleaseDescriptorID != row.DescriptorID || !equalStrings(cleanup.GuardIDs, row.GuardIDs) {
		return bad(fmt.Sprintf("terminal cleanup differs: %+v, current %s", cleanup, current.ID))
	}
	return nil
}

func sameLiteralLoopSetV2(got, want []string) bool {
	return len(got) == 2 && len(want) == 2 && got[0] != got[1] &&
		(got[0] == want[0] && got[1] == want[1] || got[0] == want[1] && got[1] == want[0])
}
func literalLoopProducerV2(op Operation,
	source string, bytes int32, binding ReleaseBindingV1, row LoopCurrentOwnerPhiV1) bool {
	return loopCurrentProducerCallV1(op,
		row.ProducerContractDigest, row.ProducerLogicalCallABIDigest) && op.Note == "core.island_new" &&
		op.Source == source && equalStrings(
		op.Inputs, []string{fmt.Sprint(bytes)}) && equalStrings(op.Outputs, []string{binding.ValueID}) &&
		binding.
			BirthID == op.ID+":output:0" && loopCurrentOneUseV1(op, ReleaseUseProduce, binding, row.GuardIDs)
}
func literalLoopSumOpsV2(ops []Operation, source, root, path string) bool {
	return len(ops) == 2 && ops[0].Kind == OpAggregate &&
		ops[1].Kind == OpAggregate && ops[0].Note == "sum aggregate" && ops[1].Note == "sum aggregate" &&
		ops[0].Source == source &&
		ops[1].Source == source && len(ops[0].ReleaseUses) == 0 && len(ops[1].ReleaseUses) == 0 &&
		equalStrings(ops[0].Inputs,
			[]string{root + "." + path}) && equalStrings(ops[0].Outputs, []string{root + ".value"}) &&
		equalStrings(ops[1].Inputs, ops[0].Outputs) && equalStrings(ops[1].Outputs, []string{root})
}
func literalLoopIncomingV2(op Operation, in LoopCurrentOwnerPhiIncomingV1,
	binding ReleaseBindingV1, guards []string, note, source string) bool {
	return op.ID == in.TransferOpID &&
		op.Kind == OpAggregate && op.Note == note && op.Source == source && in.ActionSource == source &&
		equalStrings(op.Inputs, []string{binding.
			ValueID}) && len(op.Outputs) == 0 && loopCurrentOneUseV1(op, ReleaseUseTransfer, binding, guards)
}

func cloneLiteralIslandLoopSourceV2(in *LiteralIslandLoopSourceV2) *LiteralIslandLoopSourceV2 {
	if in == nil {
		return nil
	}
	out := *in
	out.Sites = append([]LiteralIslandLoopBirthSiteV2(nil), in.Sites...)
	out.Transitions = append([]LoopCurrentOwnerPhiTransitionV1(nil), in.Transitions...)
	return &out
}

func (b *builder) bindLiteralIslandLoopCleanupV2(actions []CleanupAction) ([]CleanupAction, error) {
	row := b.loopCurrentOwnerPhiV1
	if row == nil || row.LiteralV2 == nil || row.RootType != "island" {
		return actions, nil
	}
	if !b.fn.ExplicitMemoryRuntimeV2 || len(actions) != 1 || len(row.Incoming) != 2 {
		return nil, fmt.Errorf("plir: literal Island loop exit lacks exact bare cleanup")
	}
	cleanup := actions[0]
	if cleanup.Kind != cleanupKindOwnedValue ||
		cleanup.OwnerPath != row.RootName || cleanup.Source != row.ExitCleanupSource ||
		cleanup.Block != row.AfterBlock || cleanup.ReleaseBindingID != row.Incoming[0].BindingID ||
		cleanup.ReleaseDescriptorID !=
			row.DescriptorID || len(cleanup.GuardIDs) != 0 || cleanup.DeferredSource != "" {
		return nil, fmt.Errorf("plir: literal Island loop bare cleanup differs from checked entry")
	}
	current := b.releaseBindingByID[row.CurrentBindingID]
	if current.
		ID == "" || current.ValueID != row.LeafValueID || current.Digest != row.CurrentBindingDigest {
		return nil, fmt.Errorf("plir: literal Island loop current cleanup identity differs")
	}
	out := append([]CleanupAction(nil), actions...)
	out[0].ReleaseBindingID = current.ID
	return out, nil
}

// EqualLiteralIslandLoopCheckedSourceV2 ignores only logical operation IDs,
// which are proved separately by the complete PLIR replay.
func EqualLiteralIslandLoopCheckedSourceV2(
	candidate semantics.LoopCurrentOwnerCandidateV1, row LoopCurrentOwnerPhiV1) bool {
	want, ok := LiteralIslandLoopSourceFromCheckedV2(candidate)
	if !ok || row.LiteralV2 == nil {
		return false
	}
	actual := *cloneLiteralIslandLoopSourceV2(row.LiteralV2)
	actual.Transitions = nil
	if !reflect.DeepEqual(want, actual) {
		return false
	}
	if len(row.LiteralV2.Transitions) != len(candidate.LiteralV2.Replacements) {
		return false
	}
	for i, replacement := range candidate.LiteralV2.Replacements {
		_, bytes, ok := literalIslandLoopBirthFactV2(replacement.Value)
		if !ok || row.LiteralV2.Transitions[i].FreshBytes != bytes {
			return false
		}
	}
	_, bytes, ok := literalIslandLoopBirthFactV2(candidate.Initial.Value)
	return ok && row.InitialBytes == bytes
}
