package plir

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/sema/semantics"
)

func (b *builder) materializeAsyncCleanupFramesV1(cleanupDigest string) error {
	if b == nil {
		return nil
	}
	birthAt := map[string]int{}
	for _, binding := range b.releaseBindings {
		if strings.HasPrefix(binding.BirthID, "entry:param:") {
			birthAt[binding.ID] = -1
		}
	}
	for index, op := range b.ops {
		for _, use := range op.ReleaseUses {
			if use.Role == ReleaseUseProduce {
				birthAt[use.BindingID] = index
			}
		}
	}
	bindings := append([]ReleaseBindingV1(nil), b.releaseBindings...)
	sort.Slice(bindings, func(i, j int) bool { return bindings[i].ID < bindings[j].ID })
	for index := range b.ops {
		op := &b.ops[index]
		point := op.AsyncSuspendPoint
		if point == nil {
			continue
		}
		roles := map[string]string{}
		for _, use := range op.ReleaseUses {
			switch use.Role {
			case ReleaseUseProduce:
				roles[use.BindingID] = AsyncFrameBindingAdoptV1
			case ReleaseUseConsume, ReleaseUseTransfer:
				roles[use.BindingID] = AsyncFrameBindingTransferV1
			}
		}
		point.ReleaseBindings = nil
		for _, binding := range bindings {
			born, known := birthAt[binding.ID]
			role, usedAtSuspend := roles[binding.ID]
			if !known && !usedAtSuspend || known && born > index {
				continue
			}
			if role == "" {
				role = AsyncFrameBindingCaptureV1
			}
			frameBinding := AsyncFrameReleaseBindingV1{
				BindingID:    binding.ID,
				ValueID:      binding.ValueID,
				DescriptorID: binding.DescriptorID,
				Role:         role,
			}
			for _, token := range binding.Tokens {
				frameBinding.TokenValueIDs = append(
					frameBinding.TokenValueIDs,
					token.TokenValueID,
				)
			}
			for _, flag := range binding.DropFlags {
				if flag.StateValueID != "" {
					frameBinding.LiveStateValueIDs = append(
						frameBinding.LiveStateValueIDs,
						flag.StateValueID,
					)
				}
			}
			if len(frameBinding.LiveStateValueIDs) == 0 {
				frameBinding.TokenIsLiveState = true
			}
			point.ReleaseBindings = append(point.ReleaseBindings, frameBinding)
		}
		point.CleanupDigest = cleanupDigest
		point.ResumeEdgeID = op.ID + ":resume"
		point.CancelEdgeID = op.ID + ":cancel"
		point.DestroyEdgeID = op.ID + ":destroy"
		point.TerminalPolicy = AsyncFrameTerminalPolicyV1
		digest, err := AsyncFrameLayoutDigestV1(*point)
		if err != nil {
			return fmt.Errorf("plir: async frame layout %q: %w", op.ID, err)
		}
		point.FrameLayoutDigest = digest
	}
	return nil
}

func (b *builder) callDispatch(sourceName string, resolvedName string) (CallDispatch, string) {
	if local, ok := b.fn.Locals[sourceName]; ok &&
		(local.FunctionTypeValue || local.FunctionValue != "") {
		return CallDispatchIndirect, local.FunctionValue
	}
	if global, ok := b.globals[sourceName]; ok &&
		(global.FunctionTypeValue || global.FunctionValue != "") {
		return CallDispatchIndirect, global.FunctionValue
	}
	if _, ok := b.funcs[resolvedName]; ok {
		return CallDispatchDirect, resolvedName
	}
	return CallDispatchExternal, resolvedName
}

func (b *builder) ensureCallResultValue(
	targetName string,
	callName string,
	pos frontend.Position,
) string {
	id := valueID(ValueLocal, targetName)
	borrow := BorrowNone
	if local, ok := b.fn.Locals[callName]; ok &&
		local.FunctionReturnOwnership == "borrow" {
		borrow = BorrowImm
	}
	if global, ok := b.globals[callName]; ok &&
		global.FunctionReturnOwnership == "borrow" {
		borrow = BorrowImm
	}
	if existing, ok := b.values[id]; ok {
		if borrow != BorrowNone {
			existing.Borrow = borrow
			b.values[id] = existing
		}
		return id
	}
	typeName := ""
	if targetName == "$return" {
		typeName = b.fn.ReturnType
	} else if targetName == "$throw" {
		typeName = b.fn.ThrowsType
	}
	if typeName == "" {
		typeName = b.typeNameForValuePath(targetName)
	}
	if local, ok := b.fn.Locals[targetName]; ok && typeName == "" {
		typeName = local.TypeName
	}
	if local, ok := b.fn.Locals[callName]; ok && typeName == "" {
		typeName = local.FunctionReturnType
	}
	if global, ok := b.globals[callName]; ok && typeName == "" {
		typeName = global.FunctionReturnType
	}
	if sig, ok := b.funcs[callName]; ok && typeName == "" {
		typeName = sig.ReturnType
	}
	provenance := Provenance{Kind: ProvenanceUnknown, Root: targetName}
	if typeName == "island" {
		provenance = Provenance{Kind: ProvenanceIsland, Root: targetName}
	}
	b.addValue(Value{
		ID:         id,
		Kind:       ValueLocal,
		Type:       typeName,
		Source:     sourceString(pos),
		Region:     "fn:" + b.fn.Name,
		Provenance: provenance,
		Lifetime: Lifetime{
			Birth: sourceString(pos),
			Death: "release",
			Owner: targetName,
		},
		Borrow: borrow,
		Escape: EscapeNoEscape,
	})
	return id
}

// structLiteralAllocationFieldTargets names the owned allocation fields and
// canonical Island fields of a struct literal, including nested structs. Each
// birth or alias must retain the exact path of the storage it occupies.
//
// A field filled from a local inherits that local's release binding, so the
// field needs no target of its own. A field filled by a call has no local at
// all: walking the call with an empty target makes attachCallReleaseLifecycle
// return at its target guard, so the birth gets no binding and no produce use,
// and the release plan later has nothing to retire. The field path is the name
// of the storage the allocation lands in, so it is the name the binding is
// anchored on.
//
// A target alone grants no release authority. The call must still carry its
// checked descriptor, and the resulting lifecycle must pass the plan verifier.
func (b *builder) structLiteralAllocationFieldTargets(
	lit *frontend.StructLitExpr,
	targetName string,
) map[string]string {
	if b == nil || lit == nil || targetName == "" ||
		b.releaseLifecycleQuarantinedV1() {
		return nil
	}
	info, ok := b.types[b.typeNameForValuePath(targetName)]
	if !ok || info == nil || info.Kind != semantics.TypeStruct {
		return nil
	}
	var targets map[string]string
	for _, field := range lit.Fields {
		declared, found := info.FieldMap[field.Name]
		if !found {
			continue
		}
		if b.collectionFieldBirthV1(declared.TypeName, field.Value) {
			if targets == nil {
				targets = make(map[string]string, len(lit.Fields))
			}
			targets[field.Name] = targetName + "." + field.Name
			continue
		}
		leaves, supported := semantics.OwnedAllocationLeavesV1(declared.TypeName, b.types)
		sumLeaves, sumSupported := semantics.OwnedReleaseSumLeavesV2(declared.TypeName, b.types)
		if (!supported || len(leaves) == 0) &&
			(!b.fn.CanonicalAggregateReleaseV1 ||
				!b.structContainsIslandLeafV2(declared.TypeName, nil) &&
					(!sumSupported || len(sumLeaves) == 0)) {
			continue
		}
		switch field.Value.(type) {
		case *frontend.CallExpr, *frontend.StructLitExpr:
		default:
			continue
		}
		if targets == nil {
			targets = make(map[string]string, len(lit.Fields))
		}
		targets[field.Name] = targetName + "." + field.Name
	}
	return targets
}

// collectionFieldBirthV1 reports whether value is a core.collection_new call
// that fills a struct field of the checked collection type fieldType on the
// canonical lane of an explicit V2 memory runtime build. No local supplies
// such a collection, so its release binding is anchored on the field path,
// the same way an allocation builtin's result is born into a field.
func (b *builder) collectionFieldBirthV1(fieldType string, value frontend.Expr) bool {
	if b == nil || !b.fn.CanonicalAggregateReleaseV1 || !b.fn.ExplicitMemoryRuntimeV2 {
		return false
	}
	call, ok := value.(*frontend.CallExpr)
	if !ok || len(call.TypeArgs) != 1 {
		return false
	}
	name := call.Name
	if builtin, resolved := semantics.ResolveBuiltinAlias(name); resolved {
		name = builtin
	}
	if name != "core.collection_new" || "[]"+call.TypeArgs[0].Name != fieldType {
		return false
	}
	info := b.types[fieldType]
	return info != nil && info.Kind == semantics.TypeSlice &&
		info.CollectionElement != nil && len(info.CollectionElement.OwnedLeaves) != 0
}

// walkSumAggregateV1 walks a value bound into a canonical enum or optional
// local the way a struct literal is walked: each payload allocation is born
// straight into its leaf path, which is the storage the release binding is
// anchored on. An enum case constructor builds its case's payloads; any
// value other than none bound into an optional builds its value. The release
// dataflow boundary admits only these statically known births.
func (b *builder) walkSumAggregateV1(expr frontend.Expr, targetName string) bool {
	if b == nil || targetName == "" || !b.fn.CanonicalAggregateReleaseV1 ||
		b.releaseLifecycleQuarantinedV1() {
		return false
	}
	typeName := b.typeNameForValuePath(targetName)
	info, ok := b.types[typeName]
	if !ok || info == nil {
		return false
	}
	if _, supported := semantics.OwnedReleaseSumLeavesV2(typeName, b.types); !supported {
		return false
	}
	type payload struct {
		path, typeName string
		value          frontend.Expr
	}
	var payloads []payload
	var at frontend.Position
	switch info.Kind {
	case semantics.TypeEnum:
		call, isCall := expr.(*frontend.CallExpr)
		if !isCall {
			return false
		}
		enumType, caseInfo, found := plirEnumCaseConstructor(call, b.types)
		if !found || enumType != typeName || len(call.Args) != len(caseInfo.PayloadTypes) {
			return false
		}
		for index, arg := range call.Args {
			payloads = append(payloads, payload{
				fmt.Sprintf("%s.%s.%d", targetName, caseInfo.Name, index),
				caseInfo.PayloadTypes[index], arg,
			})
		}
		at = call.At
	case semantics.TypeOptional:
		switch value := expr.(type) {
		case *frontend.CallExpr:
			sig, callResolved := b.funcSigForReleaseCall(value, value.Name)
			if value.ResolvedType == typeName || callResolved && sig.ReturnType == typeName {
				return false
			}
			if value.ResolvedType != "" && value.ResolvedType != info.ElemType {
				return false
			}
		case *frontend.StructLitExpr:
		default:
			return false
		}
		payloads = append(payloads, payload{targetName + ".value", info.ElemType, expr})
		at = expr.Pos()
	default:
		return false
	}
	inputs := make([]string, 0, len(payloads))
	for _, item := range payloads {
		leaves, _ := semantics.OwnedReleaseLeavesV2(item.typeName, b.types)
		if len(leaves) == 0 {
			if nested, supported := semantics.OwnedReleaseGuardedLeavesV2(
				item.typeName,
				b.types,
			); supported {
				for _, leaf := range nested {
					leaves = append(leaves, leaf.OwnedAllocationLeafV1)
				}
			}
		}
		target := ""
		switch item.value.(type) {
		case *frontend.CallExpr, *frontend.StructLitExpr:
			if len(leaves) != 0 {
				target = item.path
			}
		}
		b.walkExpr(item.value, target)
		b.bindAggregateExpressionAliasesV1(item.path, item.value)
		input := exprPath(item.value)
		input = b.ownedStringAggregateInputV7(input, item.path)
		if target != "" {
			input = target
		}
		if input != "" {
			inputs = append(inputs, input)
		}
	}
	if len(inputs) != 0 {
		b.addOperation(Operation{
			Kind:    OpAggregate,
			Source:  sourceString(at),
			Inputs:  inputs,
			Outputs: []string{targetName},
			Note:    b.ownedStringAssemblyNoteV7(targetName, inputs, sumAggregateBirthNoteV1),
		})
	}
	return true
}

// releaseLifecycleQuarantinedV1 reports whether the checker refused to prove
// this function's release lifecycle.
//
// A quarantined function keeps no release state at all, so anchoring a binding
// inside one would only manufacture a conflict that the quarantine then hides
// - a field overwritten after construction, for instance, would bind the same
// value twice and fail as an internal inconsistency instead of reporting the
// documented refusal. Anchoring follows the proof.
func (b *builder) releaseLifecycleQuarantinedV1() bool {
	if b == nil {
		return false
	}
	sig, ok := b.funcs[b.fn.Name]
	return ok && sig.ReleaseLifecycleUnsupported != ""
}

// plirOwnedAllocationSliceFieldTypeV1 lists the slice types the semantics
// checker treats as owned allocations. It is deliberately spelled out here
// rather than shared with the verifier's narrower list: a field type this
// builder declined while the semantic predicate admitted it would lift the
// quarantine on a program whose birth never gets a binding, which is an
// internal consistency error rather than a documented refusal.
func plirOwnedAllocationSliceFieldTypeV1(typeName string) bool {
	switch typeName {
	case "[]u8", "[]u16", "[]i32", "[]bool":
		return true
	default:
		return false
	}
}

func (b *builder) typeNameForValuePath(path string) string {
	parts := strings.Split(path, ".")
	for index := range parts {
		parts[index], _, _ = strings.Cut(parts[index], "$overwrite")
	}
	if len(parts) == 0 || parts[0] == "" {
		return ""
	}
	typeName := ""
	if local, ok := b.fn.Locals[parts[0]]; ok {
		typeName = local.TypeName
	} else if parts[0] == "$return" {
		typeName = b.fn.ReturnType
	} else if parts[0] == "$throw" {
		typeName = b.fn.ThrowsType
	} else if global, ok := b.globals[parts[0]]; ok {
		typeName = global.TypeName
	}
	for index := 1; index < len(parts); index++ {
		fieldName := parts[index]
		info, ok := b.types[typeName]
		if !ok || info == nil {
			return ""
		}
		if info.Kind == semantics.TypeOptional && fieldName == "value" {
			typeName = info.ElemType
			continue
		}
		// An enum payload leaf is named "<case>.<index>", as the release
		// descriptor names it.
		if info.Kind == semantics.TypeEnum {
			caseInfo, found := info.CaseMap[fieldName]
			if !found || index+1 >= len(parts) {
				return ""
			}
			payload, err := strconv.Atoi(parts[index+1])
			if err != nil || payload < 0 || payload >= len(caseInfo.PayloadTypes) {
				return ""
			}
			typeName = caseInfo.PayloadTypes[payload]
			index++
			continue
		}
		field, ok := info.FieldMap[fieldName]
		if !ok {
			return ""
		}
		typeName = field.TypeName
	}
	return typeName
}

// optionalCallInjectionV1 separates an allocation result from the optional
// aggregate that contains it. The two values have different representations,
// so the allocation cannot be born directly into the optional local.
func (b *builder) optionalCallInjectionV1(
	expr frontend.Expr,
	targetName string,
) (string, bool) {
	if b.fn.CanonicalAggregateReleaseV1 {
		return "", false
	}
	call, ok := wrappedCallExpr(expr)
	if !ok {
		return "", false
	}
	input := callResultPath(call)
	if input == "" {
		return "", false
	}
	targetType := b.typeNameForValuePath(targetName)
	info, ok := b.types[targetType]
	if !ok || info == nil || info.Kind != semantics.TypeOptional {
		return "", false
	}
	name := call.Name
	if builtin, resolved := semantics.ResolveBuiltinAlias(name); resolved {
		name = builtin
	}
	resultType := call.ResolvedType
	if sig, exists := b.funcs[name]; exists {
		resultType = sig.ReturnType
	}
	if resultType == "" || resultType != info.ElemType {
		return "", false
	}
	return input, true
}

func (b *builder) recordLocalAssignment(
	name string,
	expr frontend.Expr,
	pos frontend.Position,
) int {
	return b.recordLocalAssignmentPath(name, exprPath(expr), pos)
}

func (b *builder) recordLocalAssignmentPath(
	name string,
	input string,
	pos frontend.Position,
) int {
	if name == "" {
		return -1
	}
	if input == "" || input == name {
		return -1
	}
	if strings.Contains(name, ".") {
		b.addAdoptedAggregateFieldValue(name, b.typeNameForValuePath(name),
			Operation{Source: sourceString(pos)})
	}
	opIndex := len(b.ops)
	b.addOperation(
		Operation{
			Kind:    OpAssign,
			Source:  sourceString(pos),
			Inputs:  []string{input},
			Outputs: []string{name},
			Note:    "local assignment",
		},
	)
	return opIndex
}

func (b *builder) walkOwnedReleaseOverwrite(
	stmt *frontend.AssignStmt,
	targetName string,
) bool {
	if b == nil || stmt == nil || targetName == "" ||
		exprPath(stmt.Value) == targetName {
		return false
	}
	old, live := b.releaseBindingForValue(targetName)
	if !live {
		return false
	}
	b.clearRawPointerMetadata(targetName)
	temporary := fmt.Sprintf("%s$overwrite%d", targetName, b.opSeq)
	rhsOpStart := len(b.ops)
	b.walkExpr(stmt.Value, temporary)
	if b.releaseErr != nil {
		return true
	}

	sourcePath := exprPath(stmt.Value)
	_, temporaryOwnsRelease := b.releaseBindingForValue(temporary)
	if temporaryOwnsRelease {
		sourcePath = temporary
	}
	_, sourceOwnsRelease := b.releaseBindingForValue(sourcePath)
	oldAfterRHS, oldStillLive := b.releaseBindingForValue(targetName)
	if !oldStillLive {
		if !b.rhsExactlyConsumesReleaseBinding(rhsOpStart, old) {
			b.setReleaseError(
				("plir: function %s owned overwrite of %q retired previous release " +
					"binding %q without an exact RHS consume"),
				b.fn.Name,
				targetName,
				old.ID,
			)
			return true
		}
		if !sourceOwnsRelease {
			b.setReleaseError(
				("plir: function %s owned overwrite of %q consumed its previous " +
					"release binding without an owned replacement"),
				b.fn.Name,
				targetName,
			)
			return true
		}
	} else {
		if oldAfterRHS.ID != old.ID {
			b.setReleaseError(
				"plir: function %s owned overwrite of %q changed its live binding during RHS evaluation",
				b.fn.Name,
				targetName,
			)
			return true
		}
		drop, ok := b.terminalReleaseUseForValue(
			targetName,
			ReleaseUseDrop,
			old.DescriptorID,
		)
		if !ok {
			return true
		}
		b.addOperation(Operation{
			Kind:        OpRelease,
			Source:      sourceString(stmt.At),
			Inputs:      []string{old.ValueID},
			Note:        "owned overwrite drops previous value after RHS evaluation",
			ReleaseUses: []ReleaseUseV1{drop},
		})
	}

	opIndex := b.recordLocalAssignmentPath(targetName, sourcePath, stmt.At)
	if sourceOwnsRelease {
		b.attachLocalMoveReleaseLifecycle(opIndex, sourcePath, targetName)
	}
	b.rememberLocalProofMetadata(targetName, stmt.Value)
	b.rememberAliasMetadata(targetName, stmt.Value)
	b.refreshOwnedStringStorageViewsV7(targetName)
	b.invalidateActiveProofForLocal(targetName)
	return true
}

func (b *builder) rhsExactlyConsumesReleaseBinding(
	opStart int,
	binding ReleaseBindingV1,
) bool {
	if b == nil || opStart < 0 || opStart > len(b.ops) || binding.ID == "" ||
		binding.DescriptorID == "" {
		return false
	}
	expectedGuards := releaseDescriptorGuardIDs(
		b.releasePool,
		binding.DescriptorID,
	)
	matches := 0
	for _, op := range b.ops[opStart:] {
		for _, use := range op.ReleaseUses {
			if use.BindingID != binding.ID {
				continue
			}
			if use.Role != ReleaseUseConsume ||
				use.DescriptorID != binding.DescriptorID ||
				!equalStrings(use.GuardIDs, expectedGuards) ||
				op.Kind != OpCall ||
				!releaseOperationValuesContain(binding.ValueID, op.Inputs) {
				return false
			}
			matches++
		}
	}
	return matches == 1
}

// matchExpressionIsClosedV1 is the builder's one route to the closedness
// answer for a match expression, for the same reason matchStatementIsClosedV1
// is for a statement: the CFG drawn here and the semantic carve-outs read
// beside it cannot be allowed to disagree about whether a match can fall past
// its last test.
func (b *builder) matchExpressionIsClosedV1(e *frontend.MatchExpr) bool {
	if b == nil {
		return false
	}
	return semantics.MatchExpressionIsClosedV1(
		e,
		b.types,
		b.fn.Module,
		b.fn.Imports,
	)
}

// walkMatchExprV1 materializes the CFG of a match expression.
//
// The shape is the one walkMatchStmt draws: the scrutinee is evaluated once in
// the block the match started in, each arm gets a test reached only after every
// earlier pattern failed, and every arm edges to one join. Two things differ,
// and both are consequences of an arm being an expression rather than a body.
// An arm cannot return, throw, break or continue, so every arm reaches the join
// and there is no reachability answer to report. And an arm declares nothing
// and releases nothing, so what this walker buys the release proofs is not a
// new place to look for a drop -- it is the removal of the opaque boundary that
// used to stand in for the whole construct and quarantined every function
// containing one.
//
// Arm values are walked with no target name, exactly as they were under the
// boundary. Naming the result local here would create release bindings where
// the builder previously created none, which is a separate change from drawing
// the CFG and does not belong in the same step.
//
// The state save, restore and merge are not optional once the arms are real
// blocks. Walked in source order in one block, the arms would retire a release
// binding on the first arm that used it and leave the rest describing a drop
// the plan never heard of; that is the bug releaseBindingsAtBranchV1 exists to
// prevent, and a branch is a branch whether it is spelled as a statement or as
// an expression.
func (b *builder) walkMatchExprV1(e *frontend.MatchExpr) {
	b.walkExpr(e.Value, e.ScrutineeLocal)
	joinBlock := b.newBlock("match_join", e.At, false)
	branchState := b.snapshotLocalProofState()
	branchRelease := b.snapshotReleaseBindingsV1()
	closed := b.matchExpressionIsClosedV1(e)
	armStates := []localProofState(nil)
	reaching := []releaseBindingsAtBranchV1(nil)
	testBlock := b.current
	for index := range e.Cases {
		matchCase := &e.Cases[index]
		// Each test is reached only after the tests above it failed, so it
		// starts from the state at the match and not from a sibling arm.
		b.current = testBlock
		b.restoreLocalProofState(branchState)
		b.restoreReleaseBindingsV1(branchRelease)
		b.walkExpr(matchCase.Guard, "")
		// A guard operation is the branch test itself, so it belongs only
		// where control can still go two ways. The last arm of a closed match
		// is not a test: everything that reached it enters it, which is why
		// its block gets no fall-through edge below.
		if index+1 < len(e.Cases) || !closed {
			b.addOperation(
				Operation{
					Kind:   OpGuard,
					Source: sourceString(matchCase.At),
					Inputs: []string{exprPath(e.Value)},
					Note:   exprPath(e.Value),
				},
			)
		}
		bodyBlock := b.newBlock("match_case", matchCase.At, false)
		b.addEdge(b.current, bodyBlock)
		nextTest := ""
		switch {
		case index+1 < len(e.Cases):
			nextTest = b.newBlock("match_test", e.Cases[index+1].At, false)
			b.addEdge(b.current, nextTest)
		case !closed:
			b.addEdge(b.current, joinBlock)
			armStates = append(armStates, branchState)
			reaching = append(reaching, branchRelease)
		}
		b.current = bodyBlock
		b.bindSumPatternReleaseAliasesV1(
			matchCase.Pattern,
			exprPath(e.Value),
			b.typeNameForValuePath(exprPath(e.Value)),
		)
		b.walkExpr(matchCase.Value, "")
		b.recordLocalAssignmentPath(
			e.ResultLocal,
			exprPath(matchCase.Value),
			matchCase.At,
		)
		b.addEdge(b.current, joinBlock)
		armStates = append(armStates, b.snapshotLocalProofState())
		reaching = append(reaching, b.snapshotReleaseBindingsV1())
		testBlock = nextTest
	}
	if len(e.Cases) == 0 {
		// A match with no arms tests nothing and falls straight through. The
		// checker refuses such a match expression as inexhaustive long before
		// this runs; drawing the honest edge costs nothing and keeps the walker
		// total.
		b.addEdge(testBlock, joinBlock)
		armStates = append(armStates, branchState)
		reaching = append(reaching, branchRelease)
	}
	b.current = joinBlock
	b.mergeLocalProofStatesV1(armStates, branchState)
	b.mergeReleaseBindingsV1(branchRelease, reaching)
}

func (b *builder) catchExpressionIsClosedV1(e *frontend.CatchExpr) bool {
	if b == nil {
		return false
	}
	return semantics.CatchExpressionIsClosedV1(
		e,
		b.types,
		b.fn.Module,
		b.fn.Imports,
	)
}

// walkCatchExprV1 materializes the CFG of a catch expression, the last
// construct the builder used to stand in for with an opaque boundary.
//
// The shape is a match chain with one extra edge in front of it. The call is
// walked where the catch is written, and the block it ends in has two
// successors: the join, taken when the callee returns normally and no arm runs
// at all, and the first arm test, taken when it throws. From there it is
// walkMatchExprV1's shape exactly -- a test per arm reached only after the arms
// above it refused, a body block per arm, and one join.
//
// That success edge is the whole structural difference, and it is the same
// shape an `if` with no `else` already draws: a path from the branch to the
// join carrying no operations. It is drawn unconditionally, because it does not
// depend on the arms; closedness decides only whether the last arm can also
// refuse, exactly as it does for a match.
//
// Nothing here makes a throw safe that was not safe before. What it makes
// visible is that a throw out of this call is *handled*: the semantic side can
// now let a call sit between an owner's birth and its release when the call is
// written inside an exhaustive catch, because both of the edges above reach the
// statement below. A bare call still draws no edges and is still refused.
//
// An owner one arm consumes is still live on the success edge, which runs no
// arm. Before the join merges the paths, releaseConditionalConsumeAtCatchJoinV1
// splits that edge and releases the owner there, and on each arm that keeps it,
// under the explicit-v2 gate the if join uses.
//
// The call and the arm values are walked with no target name, as they were
// under the boundary, for walkMatchExprV1's reason: naming e.ResultLocal here
// would create release bindings the builder did not create before, which is a
// separate change from drawing the CFG.
func (b *builder) walkCatchExprV1(e *frontend.CatchExpr) {
	b.walkExpr(e.Call, "")
	callBlock := b.current
	joinBlock := b.newBlock("catch_join", e.At, false)
	branchState := b.snapshotLocalProofState()
	branchRelease := b.snapshotReleaseBindingsV1()
	closed := b.catchExpressionIsClosedV1(e)
	// The success path contributes the state at the call, because it runs none
	// of the arms.
	armStates := []localProofState{branchState}
	reaching := []releaseBindingsAtBranchV1{branchRelease}
	b.addEdge(callBlock, joinBlock)
	testBlock := b.newBlock("catch_test", e.At, false)
	b.addEdge(callBlock, testBlock)
	caseArms := make([]conditionalConsumeArmV1, 0, len(e.Cases))
	for index := range e.Cases {
		catchCase := &e.Cases[index]
		// Each test is reached only after the tests above it failed, so it
		// starts from the state at the call and not from a sibling arm.
		b.current = testBlock
		b.restoreLocalProofState(branchState)
		b.restoreReleaseBindingsV1(branchRelease)
		b.walkExpr(catchCase.Guard, "")
		// A guard operation is the branch test itself, so it belongs only
		// where control can still go two ways. The last arm of an exhaustive
		// catch is not a test: every error that reached it enters it.
		if index+1 < len(e.Cases) || !closed {
			b.addOperation(
				Operation{
					Kind:   OpGuard,
					Source: sourceString(catchCase.At),
					Inputs: []string{e.ErrorLocal},
					Note:   e.ErrorLocal,
				},
			)
		}
		bodyBlock := b.newBlock("catch_case", catchCase.At, false)
		b.addEdge(b.current, bodyBlock)
		nextTest := ""
		switch {
		case index+1 < len(e.Cases):
			nextTest = b.newBlock("catch_test", e.Cases[index+1].At, false)
			b.addEdge(b.current, nextTest)
		case !closed:
			b.addEdge(b.current, joinBlock)
			armStates = append(armStates, branchState)
			reaching = append(reaching, branchRelease)
		}
		b.current = bodyBlock
		bodyStart := len(b.ops)
		b.walkExpr(catchCase.Value, "")
		b.addEdge(b.current, joinBlock)
		armStates = append(armStates, b.snapshotLocalProofState())
		armRelease := b.snapshotReleaseBindingsV1()
		reaching = append(reaching, armRelease)
		caseArms = append(caseArms, conditionalConsumeArmV1{
			state: armRelease, edge: "catch_case", site: sourceString(catchCase.At),
			opStart: bodyStart, opEnd: armRelease.ops,
		})
		testBlock = nextTest
	}
	if len(e.Cases) == 0 {
		// A catch with no arms handles nothing. The checker refuses one as
		// inexhaustive long before this runs; drawing the honest edge costs
		// nothing and keeps the walker total.
		b.addEdge(testBlock, joinBlock)
		armStates = append(armStates, branchState)
		reaching = append(reaching, branchRelease)
	}
	b.current = joinBlock
	b.releaseConditionalConsumeAtCatchJoinV1(e, callBlock, closed, branchRelease, caseArms)
	b.mergeLocalProofStatesV1(armStates, branchState)
	b.mergeReleaseBindingsV1(branchRelease, reaching)
}

// walkShortCircuitBinaryV1 materializes the branch `&&` and `||` compile to.
//
// Every other construct this builder learned to draw was opaque before it was
// drawn: a boundary operation stood where the CFG had no edges, and the
// quarantine refused anything behind it. Short-circuit is the opposite
// mistake, and the last one of its kind. Both operands were walked into one
// block, in order, with no edge between them -- a claim that the right operand
// always runs. Lowering has never agreed: it emits `IRJmpIfZero` over the left
// operand and jumps past the right one, so the right operand is conditional in
// the emitted code and was unconditional in the proof.
//
// Nothing was unsound in practice, because the release quarantine counts `&&`
// and `||` as control flow and refuses every function that reaches a release
// through one. That refusal was the mitigation for this gap, and drawing the
// edges is what lets it be narrowed to the operands that really carry
// something.
//
// The shape is the one an `if` with no `else` draws, and the one
// walkCatchExprV1 draws: the block the left operand ends in gets two
// successors -- the right operand's block, and the join. Which edge is the
// short circuit differs between the operators, `&&` skipping on false and `||`
// on true, but the CFG is the same either way, because the proofs ask whether
// every path releases exactly once and not which value took which path.
func (b *builder) walkShortCircuitBinaryV1(e *frontend.BinaryExpr) {
	b.walkExpr(e.Left, "")
	kind := "and"
	if e.Op == frontend.TokenPipePipe {
		kind = "or"
	}
	b.addOperation(
		Operation{
			Kind:   OpGuard,
			Source: sourceString(e.At),
			Inputs: []string{exprPath(e.Left)},
			Note:   exprPath(e.Left),
		},
	)
	// The left operand may itself have branched, so the test is wherever the
	// walk actually ended and not the block this call started in.
	testBlock := b.current
	rhsBlock := b.newBlock(kind+"_rhs", e.At, false)
	joinBlock := b.newBlock(kind+"_join", e.At, false)
	branchState := b.snapshotLocalProofState()
	branchRelease := b.snapshotReleaseBindingsV1()
	b.addEdge(testBlock, rhsBlock)
	// The short-circuit edge, taken when the left operand already decides the
	// result. It contributes the state at the test, because on that path the
	// right operand does not run at all.
	b.addEdge(testBlock, joinBlock)
	b.current = rhsBlock
	b.walkExpr(e.Right, "")
	b.addEdge(b.current, joinBlock)
	rhsState := b.snapshotLocalProofState()
	rhsRelease := b.snapshotReleaseBindingsV1()
	b.current = joinBlock
	b.mergeLocalProofStatesV1(
		[]localProofState{branchState, rhsState},
		branchState,
	)
	b.mergeReleaseBindingsV1(
		branchRelease,
		[]releaseBindingsAtBranchV1{branchRelease, rhsRelease},
	)
}

func (b *builder) addControlFlowBoundary(pos frontend.Position, note string) {
	b.addOperation(Operation{
		Kind:   OpControlFlowBoundary,
		Source: sourceString(pos),
		Note:   note,
	})
}

func (b *builder) recordGlobalStore(
	name string,
	expr frontend.Expr,
	pos frontend.Position,
) {
	if name == "" {
		return
	}
	input := exprPath(expr)
	if input == "" {
		return
	}
	op := Operation{
		Kind:    OpGlobalStore,
		Source:  sourceString(pos),
		Inputs:  []string{input},
		Outputs: []string{name},
		Note:    "global store",
	}
	b.addOperation(op)
}

func (b *builder) recordFieldAssignment(
	target *frontend.FieldAccessExpr,
	expr frontend.Expr,
	pos frontend.Position,
) {
	targetPath := exprPath(target)
	if targetPath == "" {
		return
	}
	input := exprPath(expr)
	inputs := []string{targetPath}
	if input != "" && input != targetPath {
		inputs = append([]string{input}, inputs...)
	}
	kind := OpAggregate
	note := "aggregate field assignment"
	root := targetPath
	if dot := strings.IndexByte(root, '.'); dot >= 0 {
		root = root[:dot]
	}
	if b.isGlobalName(root) {
		kind = OpGlobalStore
		note = "global field store"
	}
	b.addOperation(Operation{
		Kind:    kind,
		Source:  sourceString(pos),
		Inputs:  inputs,
		Outputs: []string{targetPath},
		Note:    note,
	})
}

func (b *builder) isGlobalName(name string) bool {
	if name == "" || b.globals == nil {
		return false
	}
	_, ok := b.globals[name]
	return ok
}

func (b *builder) recordBuiltinCall(
	name string,
	call *frontend.CallExpr,
	targetName string,
) bool {
	if rawMemoryLanguageBuiltinV1(name) {
		b.recordRawMemoryLanguageCallV1(name, call, targetName)
		return true
	}
	if name == "core.collection_new" {
		b.recordCollectionMakeV1(call, targetName)
		return true
	}
	if name == "core.__alloc_bytes_internal" {
		b.recordAllocBytesCall(name, call, targetName)
		return true
	}
	if name == "core.ptr_add" {
		b.recordRawPtrAddCall(name, call, targetName)
		return true
	}
	if rawMemoryAccessBuiltin(name) {
		b.recordRawMemoryAccessCall(name, call, targetName)
		return true
	}
	elem, ok := makeSliceElem(name)
	if ok {
		b.recordMakeSliceCall(name, elem, call, targetName)
		return true
	}
	elem, ok = rawSliceElem(name)
	if ok {
		b.recordRawSliceCall(name, elem, call, targetName)
		return true
	}
	elem, ok = sliceBorrowElem(name)
	if ok {
		b.recordBorrowCall(name, "[]"+elem, call, targetName)
		return true
	}
	if stringBorrowBuiltin(name) {
		b.recordBorrowCall(name, "str", call, targetName)
		return true
	}
	elem, ok = sliceCopyElem(name)
	if ok {
		b.recordCopyCall(name, "[]"+elem, elem, call, targetName)
		return true
	}
	if stringCopyBuiltin(name) {
		b.recordCopyCall(name, "str", "u8", call, targetName)
		return true
	}
	if name == "core.send_typed" {
		b.recordActorSendCall(name, call, targetName)
		return true
	}
	if name == "core.island_reset" {
		b.recordIslandResetCall(name, call, targetName)
		return true
	}
	if sliceCopyIntoBuiltin(name) || stringCopyIntoBuiltin(name) {
		b.recordCopyIntoCall(name, call)
		return true
	}
	if name == "core.slice_prefix" {
		b.recordSliceViewCall(name, call.ResolvedType, "prefix", call, targetName)
		return true
	}
	elem, method, ok := sliceViewElem(name)
	if ok {
		b.recordSliceViewCall(name, "[]"+elem, method, call, targetName)
		return true
	}
	valueType, method, ok := stringViewBuiltin(name)
	if ok {
		b.recordSliceViewCall(name, valueType, method, call, targetName)
		return true
	}
	return false
}

func (b *builder) recordCopyIntoCall(name string, call *frontend.CallExpr) {
	source := callArgPath(call, 0)
	destination := callArgPath(call, 1)
	overlap := b.copyIntoOverlapStatus(source, destination)
	note := fmt.Sprintf(
		("%s copies into caller-owned destination without allocation " +
			"source:%s destination:%s dest_capacity_check:normal_build overlap:%s"),
		name,
		source,
		destination,
		overlap,
	)
	op := b.addOperation(
		Operation{
			Kind:   OpCall,
			Source: sourceString(call.At),
			Inputs: callInputs(call.Args),
			Note:   note,
		},
	)
	b.addCopyLoopRangeProof(name, call, op)
}

func (b *builder) recordActorSendCall(
	name string,
	call *frontend.CallExpr,
	targetName string,
) {
	op := Operation{
		Kind:   OpActorSend,
		Source: sourceString(call.At),
		Inputs: callInputs(call.Args),
		Note:   name + " typed actor ownership transfer",
	}
	if targetName != "" {
		op.Outputs = []string{targetName}
	}
	b.addOperation(op)
	if len(call.Args) < 2 {
		return
	}
	b.recordTypedActorMovedFacts(call.Args[1], call.At)
}

func (b *builder) recordIslandResetCall(
	name string,
	call *frontend.CallExpr,
	targetName string,
) {
	inputs := callInputs(call.Args)
	outputs := []string(nil)
	if targetName != "" {
		outputs = []string{b.ensureCallResultValue(targetName, name, call.At)}
	}
	b.addOperation(Operation{
		Kind:    OpCall,
		Source:  sourceString(call.At),
		Inputs:  inputs,
		Outputs: outputs,
		Note:    name + " advances island token epoch and consumes the source token",
	})
	if len(call.Args) == 0 {
		return
	}
	source := callArgPath(call, 0)
	if source == "" || source == "?" {
		source = "island"
	}
	sourceToken := b.islandTokenForPath(source)
	nextToken := sourceToken
	nextToken.Epoch++
	if nextToken.Epoch <= 1 {
		nextToken.Epoch = 2
	}
	if targetName != "" {
		b.rememberIslandToken(targetName, nextToken)
	}
	if sourceID, ok := b.localOrParamValueIDForExpr(call.Args[0]); ok {
		b.addFact(Fact{
			Kind:    FactMoved,
			ValueID: sourceID,
			Region:  sourceToken.IslandID,
			Source:  name + " " + sourceString(call.At),
			Reason:  "island reset consumes the source token",
		})
	}
	b.addFact(Fact{
		Kind:     FactIslandEpochAdvanced,
		IslandID: sourceToken.IslandID,
		Epoch:    nextToken.Epoch,
		BaseID:   sourceToken.BaseID,
		Source:   name + " " + sourceString(call.At),
		Reason:   "island reset advances epoch and invalidates previous references",
	})
}

func (b *builder) rememberIslandToken(name string, token islandTokenState) {
	if name == "" || token.IslandID == "" {
		return
	}
	if token.Epoch <= 0 {
		token.Epoch = 1
	}
	if token.BaseID == "" {
		token.BaseID = "token:" + islandTokenRoot(token.IslandID)
	}
	b.islandTokens[name] = token
}

func (b *builder) rememberIslandTokenAlias(name string, expr frontend.Expr) {
	if name == "" {
		return
	}
	path := exprPath(expr)
	if path == "" {
		return
	}
	token, ok := b.islandTokens[path]
	if !ok {
		return
	}
	b.rememberIslandToken(name, token)
}

func (b *builder) islandTokenForPath(path string) islandTokenState {
	if token, ok := b.islandTokens[path]; ok && token.IslandID != "" {
		return token
	}
	if path == "" || path == "?" {
		path = "island"
	}
	return islandTokenState{
		IslandID: "island:" + path,
		Epoch:    1,
		BaseID:   "token:" + path,
	}
}

func islandTokenRoot(islandID string) string {
	return strings.TrimPrefix(islandID, "island:")
}

func (b *builder) recordTypedActorMovedFacts(
	expr frontend.Expr,
	pos frontend.Position,
) {
	msgCall, ok := expr.(*frontend.CallExpr)
	if !ok || msgCall == nil {
		return
	}
	_, caseInfo, ok := plirEnumCaseConstructor(msgCall, b.types)
	if !ok {
		return
	}
	ownerIDs := b.actorTransferOwnerValueIDs(msgCall, caseInfo)
	for i, payloadType := range caseInfo.PayloadTypes {
		if i >= len(msgCall.Args) {
			break
		}
		b.recordTypedActorMovedFactsForPayload(
			msgCall.Args[i],
			payloadType,
			ownerIDs,
			pos,
		)
	}
}

func (b *builder) actorTransferOwnerValueIDs(
	call *frontend.CallExpr,
	caseInfo semantics.EnumCaseInfo,
) []string {
	var owners []string
	for i, payloadType := range caseInfo.PayloadTypes {
		if i >= len(call.Args) {
			break
		}
		if plirTypeKind(payloadType, b.types) != semantics.TypeIsland {
			continue
		}
		if id, ok := b.localOrParamValueIDForExpr(call.Args[i]); ok {
			owners = append(owners, id)
		}
	}
	return owners
}

func (b *builder) recordTypedActorMovedFactsForPayload(
	expr frontend.Expr,
	typeName string,
	ownerIDs []string,
	pos frontend.Position,
) {
	switch plirTypeKind(typeName, b.types) {
	case semantics.TypeIsland:
		if id, ok := b.localOrParamValueIDForExpr(expr); ok {
			b.addTypedActorMovedFact(id, nil, pos)
		}
	case semantics.TypeSlice:
		if len(ownerIDs) == 0 || plirExprIsExplicitCopy(expr) {
			return
		}
		if id, ok := b.localOrParamValueIDForExpr(expr); ok {
			b.addTypedActorMovedFact(id, ownerIDs, pos)
		}
	case semantics.TypeStruct:
		lit, ok := expr.(*frontend.StructLitExpr)
		if !ok {
			return
		}
		info, ok := b.types[typeName]
		if !ok {
			return
		}
		byName := make(map[string]frontend.Expr, len(lit.Fields))
		for _, field := range lit.Fields {
			byName[field.Name] = field.Value
		}
		for _, field := range info.Fields {
			if value := byName[field.Name]; value != nil {
				b.recordTypedActorMovedFactsForPayload(
					value,
					field.TypeName,
					ownerIDs,
					pos,
				)
			}
		}
	case semantics.TypeEnum:
		call, ok := expr.(*frontend.CallExpr)
		if !ok || call == nil {
			return
		}
		_, caseInfo, ok := plirEnumCaseConstructor(call, b.types)
		if !ok {
			return
		}
		for i, payloadType := range caseInfo.PayloadTypes {
			if i >= len(call.Args) {
				break
			}
			b.recordTypedActorMovedFactsForPayload(
				call.Args[i],
				payloadType,
				ownerIDs,
				pos,
			)
		}
	}
}

func (b *builder) localOrParamValueIDForExpr(expr frontend.Expr) (string, bool) {
	path := exprPath(expr)
	if path == "" {
		return "", false
	}
	for _, kind := range []ValueKind{ValueLocal, ValueParam} {
		id := valueID(kind, path)
		if _, ok := b.values[id]; ok {
			return id, true
		}
	}
	return "", false
}

func (b *builder) addTypedActorMovedFact(
	valueID string,
	uses []string,
	pos frontend.Position,
) {
	if valueID == "" || b.hasFactForValue(FactMoved, valueID) {
		return
	}
	b.addFact(Fact{
		Kind:    FactMoved,
		ValueID: valueID,
		Region:  "actor_transfer",
		Source:  "core.send_typed " + sourceString(pos),
		Reason:  "typed actor ownership transfer moved payload",
		Uses:    append([]string(nil), uses...),
	})
}

func plirEnumCaseConstructor(
	call *frontend.CallExpr,
	types map[string]*semantics.TypeInfo,
) (string, semantics.EnumCaseInfo, bool) {
	if call == nil {
		return "", semantics.EnumCaseInfo{}, false
	}
	caseName := plirCallCaseName(call.Name)
	if call.ResolvedType != "" {
		if info, ok := types[call.ResolvedType]; ok && info.Kind == semantics.TypeEnum {
			if caseInfo, ok := info.CaseMap[caseName]; ok {
				return call.ResolvedType, caseInfo, true
			}
		}
	}
	for typeName, info := range types {
		if info == nil || info.Kind != semantics.TypeEnum {
			continue
		}
		if caseInfo, ok := info.CaseMap[caseName]; ok {
			return typeName, caseInfo, true
		}
	}
	return "", semantics.EnumCaseInfo{}, false
}

func plirCallCaseName(name string) string {
	if dot := strings.LastIndex(name, "."); dot >= 0 {
		return name[dot+1:]
	}
	return name
}

func plirTypeKind(
	typeName string,
	types map[string]*semantics.TypeInfo,
) semantics.TypeKind {
	if info, ok := types[typeName]; ok && info != nil {
		return info.Kind
	}
	return semantics.TypeKind(-1)
}

func plirExprIsExplicitCopy(expr frontend.Expr) bool {
	call, ok := expr.(*frontend.CallExpr)
	if !ok || call == nil {
		return false
	}
	name := call.Name
	if target, ok := semantics.ResolveBuiltinAlias(name); ok {
		name = target
	}
	return copyBuiltin(name)
}

// walkWholeAggregateDrop materializes a drop written against a whole aggregate
// as one release per allocation the aggregate still owns. The aggregate itself
// carries no release binding: its fields took their allocations from locals,
// and the checker resolved each of those to the owner named here.
func (b *builder) walkWholeAggregateDrop(
	stmt *frontend.DropStmt,
	owners []string,
) {
	for _, owner := range owners {
		input := owner
		if binding, found := b.releaseBindingForValue(owner); found &&
			!releaseOperationValueMatches(binding.ValueID, owner) {
			input = binding.ValueID
		}
		op := Operation{
			Kind:   OpRelease,
			Source: sourceString(stmt.At),
			Inputs: []string{input},
			Note:   "drop:owned owner=" + owner + " of=" + stmt.OwnerPath,
		}
		expectedDescriptor := b.requiredReleaseDescriptorForValue(owner)
		if b.releaseLifecycleHasControlFlow() {
			expectedDescriptor = ""
		}
		if use, ok := b.terminalReleaseUseForValue(
			owner,
			ReleaseUseDrop,
			expectedDescriptor,
		); ok {
			op.ReleaseUses = []ReleaseUseV1{use}
		}
		b.addOperation(op)
	}
}

// aggregateEscapeReleaseUses returns one transfer use for every live release
// binding a struct literal carries out of the frame at an exit.
//
// The single use an exit already emits is for the value the exit names, and a
// struct literal names none: `exprPath` answers with one path and a literal is
// built from several. Without these uses the binding for an allocation packed
// into the returned struct would reach the straight-line verifier produced and
// never terminated, which is the same gap the cleanup plan had on the other
// side -- there the exit freed the allocation it handed out, here the lifecycle
// simply never closed.
//
// The paths are returned beside the uses because the exit operation has to
// name them too: a transfer use is only valid on an operation that carries the
// bound value among its inputs, and until now the only input an exit had was
// the one path `exprPath` produced.
//
// A field value with no live binding contributes nothing, so a literal built
// out of scalars and borrows is unchanged. A literal nested in another is
// walked first, since it escapes with its parent.
func (b *builder) aggregateEscapeReleaseUses(
	expr frontend.Expr,
) ([]ReleaseUseV1, []string) {
	literal, isLiteral := expr.(*frontend.StructLitExpr)
	if b == nil {
		return nil, nil
	}
	if !isLiteral {
		if path := exprPath(expr); path != "" {
			return b.aggregatePathReleaseUsesV1(path)
		}
		return nil, nil
	}
	var uses []ReleaseUseV1
	var paths []string
	for _, field := range literal.Fields {
		nestedUses, nestedPaths := b.aggregateEscapeReleaseUses(field.Value)
		uses = append(uses, nestedUses...)
		paths = append(paths, nestedPaths...)
		path := exprPath(field.Value)
		if path == "" {
			continue
		}
		use, found := b.terminalReleaseUseForValue(
			path,
			ReleaseUseTransfer,
			"",
		)
		if !found {
			continue
		}
		uses = append(uses, use)
		paths = append(paths, path)
	}
	return uses, paths
}

func (b *builder) checkedGuardedThrowCaseV3(expr frontend.Expr) *GuardedThrowCaseV3 {
	value, ok := expr.(*frontend.FieldAccessExpr)
	if !ok || value.EnumType == "" || value.EnumType != b.fn.ThrowsType ||
		value.Field == "" {
		return nil
	}
	base, ok := value.Base.(*frontend.IdentExpr)
	if !ok || base.Name != value.EnumType {
		return nil
	}
	info := b.types[value.EnumType]
	if info == nil || info.Kind != semantics.TypeEnum {
		return nil
	}
	caseInfo, found := info.CaseMap[value.Field]
	if !found || caseInfo.Ordinal != value.EnumOrdinal ||
		len(caseInfo.PayloadTypes) != 0 {
		return nil
	}
	return &GuardedThrowCaseV3{
		Type: value.EnumType, Case: value.Field, Ordinal: value.EnumOrdinal,
	}
}
