package lower

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/allocplan"
	"tetra_language/compiler/ir/callabi"
	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/ir/plir"
	"tetra_language/compiler/ir/releasecontract"
	"tetra_language/compiler/sema/semantics"
)

// An unused composite can describe guarded storage without requesting its
// lowering. Every child must still be a supported, authenticated leaf shape.
func canonicalUnusedCompositeDescriptorV1(
	id string, descriptors map[string]releasecontract.ReleaseDescriptorV1, active map[string]bool,
) bool {
	descriptor, found := descriptors[id]
	if !found || active[id] || descriptor.ID == "" || !descriptor.EarlyReleaseSafe {
		return false
	}
	if _, leaf := canonicalReleaseStorageForDescriptor(descriptor); leaf {
		return true
	}
	if descriptor.Action.Kind != releasecontract.ReleaseActionChildren {
		return false
	}
	switch descriptor.Layout.Kind {
	case releasecontract.ReleaseLayoutStruct, releasecontract.ReleaseLayoutEnum,
		releasecontract.ReleaseLayoutOptional, releasecontract.ReleaseLayoutArray:
	default:
		return false
	}
	active[id] = true
	defer delete(active, id)
	for _, child := range descriptor.Children {
		if !canonicalUnusedCompositeDescriptorV1(child.DescriptorID, descriptors, active) {
			return false
		}
	}
	return len(descriptor.Children) != 0
}

func (f *canonicalReleaseFunction) aggregateAliasesBindingV1(root, owner string) bool {
	for path, source := range f.aliases {
		if source == owner && (path == root || strings.HasPrefix(path, root+".")) {
			return true
		}
	}
	return false
}

// Extra heap proofs stay in lowering; the physical call ABI transports each
// heap leaf's token. Island results retain a separate physical slot mapping.
type canonicalReleaseLeafPlanV1 struct {
	Plan       ir.IRReleasePlanRefV1
	TokenLocal int
}

type canonicalReleaseLeafPlanSiteV1 struct {
	kind                  ir.IRInstrKind
	name, source, callABI string
	logicalCallABI        string
	requiresMemDomain     bool
	argSlots, retSlots    int
	leaves                []canonicalReleaseLeafPlanV1
	islandResults         []ir.IRIslandResultPlanV2
	islandResultRootLocal int
	islandResultRootKnown bool
}

func (f *canonicalReleaseFunction) shiftLeafPlanSitesV1(start, offset int) {
	if f == nil || offset == 0 || len(f.leafPlanSites) == 0 {
		return
	}
	shifted := make(map[int]canonicalReleaseLeafPlanSiteV1, len(f.leafPlanSites))
	for index, site := range f.leafPlanSites {
		if index < start {
			shifted[index] = site
			continue
		}
		shifted[index+offset] = site
	}
	f.leafPlanSites = shifted
}

// takeRemainingCallLeafPlansV1 hands a call site every produce and consume
// plan left at its source once takeCallPlans took the primary pair. The call
// site binds them to its own instruction, so no other instruction emitted at
// the same source position can pick them up.
func (f *canonicalReleaseFunction) takeRemainingCallLeafPlansV1(
	pos frontend.Position,
) []allocplan.ReleasePlanV1 {
	if f == nil {
		return nil
	}
	source := releaseSource(pos)
	plans := append([]allocplan.ReleasePlanV1(nil), f.produceBySource[source]...)
	plans = append(plans, f.consumeBySource[source]...)
	delete(f.produceBySource, source)
	delete(f.consumeBySource, source)
	return plans
}

// takeRemainingTransferLeafPlansV1 is the return and throw counterpart: every
// transfer left at the exit's source after takeTransfer took the primary one.
func (f *canonicalReleaseFunction) takeRemainingTransferLeafPlansV1(
	pos frontend.Position,
) []allocplan.ReleasePlanV1 {
	if f == nil {
		return nil
	}
	source := releaseSource(pos)
	plans := f.transferBySource[source]
	delete(f.transferBySource, source)
	return plans
}

// bindLeafPlanSiteV1 records the extra leaf plans of the instruction about to
// be emitted at index. validateIR checks the site against that instruction.
func (f *canonicalReleaseFunction) bindLeafPlanSiteV1(
	instr ir.IRInstr, index int, plans []allocplan.ReleasePlanV1,
) {
	if f == nil || len(plans) == 0 &&
		len(instr.IslandResultPlansV2) == 0 &&
		instr.ReleaseConsumePlan.DescriptorAction != string(releasecontract.ReleaseActionIsland) &&
		instr.ReleaseProducePlan.DescriptorAction != string(releasecontract.ReleaseActionIsland) {
		return
	}
	source := releaseSource(instr.Pos)
	site := canonicalReleaseLeafPlanSiteV1{
		kind: instr.Kind, name: instr.Name, source: source, callABI: instr.CallABIDigest,
		logicalCallABI: instr.LogicalCallABIDigest, requiresMemDomain: instr.RequiresMemDomain,
		argSlots: instr.ArgSlots, retSlots: instr.RetSlots,
		islandResults: ir.CloneIslandResultPlansV2(instr.IslandResultPlansV2),
	}
	for _, plan := range plans {
		binding := f.bindings[plan.BindingID]
		site.leaves = append(site.leaves, canonicalReleaseLeafPlanV1{
			Plan:       releasePlanIRRef(plan),
			TokenLocal: f.erasedClosureExtraTokenV10(plan, f.tokenLocals[binding.tokenValueID]),
		})
	}
	if f.leafPlanSites == nil {
		f.leafPlanSites = make(map[int]canonicalReleaseLeafPlanSiteV1)
	}
	f.leafPlanSites[index] = site
}

// Each leaf move has its own assignment action and token pair. The value
// slots are copied by the ordinary aggregate assignment lowering.
func (l *lowerer) emitAggregateLeafMovesV1(pos frontend.Position) error {
	f := l.canonicalRelease
	if f == nil {
		return nil
	}
	source := releaseSource(pos)
	transfers := f.transferBySource[source]
	produces := f.produceBySource[source]
	if len(transfers) == 0 && len(produces) == 0 {
		return nil
	}
	if len(transfers) != len(produces) {
		return canonicalReleaseUnsupported(f.name, "aggregate move authority count")
	}
	if err := l.emitAggregateOverwriteDropsV1(pos); err != nil {
		return err
	}
	for _, transfer := range transfers {
		var produce allocplan.ReleasePlanV1
		for _, candidate := range produces {
			if candidate.ActionID == transfer.ActionID {
				produce = candidate
			}
		}
		if produce.BindingID == "" {
			return canonicalReleaseUnsupported(f.name, "aggregate move authority pair")
		}
		from := f.bindings[transfer.BindingID]
		to := f.bindings[produce.BindingID]
		if from.composite || to.composite {
			if !from.composite || !to.composite ||
				from.binding.DescriptorID != to.binding.DescriptorID {
				return canonicalReleaseUnsupported(f.name, "composite move binding")
			}
			if err := l.emitCompositeTokenMoveV1(from, to, transfer, produce, pos); err != nil {
				return err
			}
			continue
		}
		fromToken := f.tokenLocals[from.tokenValueID]
		toToken := f.tokenLocals[to.tokenValueID]
		if len(from.heapResultGuards) != 0 {
			if from.binding.DescriptorID != to.binding.DescriptorID {
				return canonicalReleaseUnsupported(f.name, "conditional heap move descriptor")
			}
			to.heapResultGuards = append([]canonicalReleaseLeafGuard(nil), from.heapResultGuards...)
			to.heapResultRoot, to.heapResultSource = from.heapResultRoot, transfer.BindingID
			f.bindings[produce.BindingID] = to
		}
		l.emit(ir.IRInstr{
			Kind: ir.IRLoadLocal, Local: fromToken, Pos: pos,
			ReleaseTransferPlan: releasePlanIRRef(transfer),
			OwnerTokenLocal:     fromToken, HasOwnerToken: true,
		})
		l.emit(ir.IRInstr{
			Kind: ir.IRStoreLocal, Local: toToken, Pos: pos,
			ReleaseProducePlan: releasePlanIRRef(produce),
			OwnerTokenLocal:    toToken, HasOwnerToken: true,
		})
		l.islandSliceOwnerTokens[to.localName] = toToken
	}
	delete(f.transferBySource, source)
	delete(f.produceBySource, source)
	return nil
}

func (l *lowerer) emitCompositeTokenMoveV1(
	from canonicalReleaseBinding,
	to canonicalReleaseBinding,
	transfer allocplan.ReleasePlanV1,
	produce allocplan.ReleasePlanV1,
	pos frontend.Position,
) error {
	if len(from.leaves) == 0 || len(from.leaves) != len(to.leaves) {
		return canonicalReleaseUnsupported(l.canonicalRelease.name, "composite move leaves")
	}
	toByPath := make(map[string]canonicalReleaseLeaf, len(to.leaves))
	for _, leaf := range to.leaves {
		toByPath[leaf.path] = leaf
	}
	for index, source := range from.leaves {
		target, ok := toByPath[source.path]
		if !ok || source.descriptorID != target.descriptorID ||
			source.tokenLocal < 0 || target.tokenLocal < 0 {
			return canonicalReleaseUnsupported(
				l.canonicalRelease.name,
				"composite move leaf identity",
			)
		}
		load := ir.IRInstr{Kind: ir.IRLoadLocal, Local: source.tokenLocal, Pos: pos}
		store := ir.IRInstr{Kind: ir.IRStoreLocal, Local: target.tokenLocal, Pos: pos}
		if index == 0 {
			load.ReleaseTransferPlan = releasePlanIRRef(transfer)
			load.ReleaseLeafPath = source.path
			load.ReleaseLeafDescriptor = source.descriptorID
			load.OwnerTokenLocal = source.tokenLocal
			load.HasOwnerToken = true
			store.ReleaseProducePlan = releasePlanIRRef(produce)
			store.ReleaseLeafPath = target.path
			store.ReleaseLeafDescriptor = target.descriptorID
			store.OwnerTokenLocal = target.tokenLocal
			store.HasOwnerToken = true
		}
		l.emit(load)
		l.emit(store)
		l.islandSliceOwnerTokens[joinIslandSlicePath(to.localName, target.path)] =
			target.tokenLocal
	}
	return nil
}

func (f *canonicalReleaseFunction) onlyOwnerLeafDropsV1(
	owner string, drops []allocplan.ReleasePlanV1,
) bool {
	if f == nil || owner == "" || len(drops) == 0 {
		return false
	}
	for _, drop := range drops {
		binding := f.bindings[drop.BindingID]
		if !strings.HasPrefix(binding.localName, owner+".") &&
			(binding.localName != owner || !binding.composite) {
			return false
		}
	}
	return true
}

// emitOwnerLeafDropsV1 retires the leaves an overwritten owner still holds
// when the assignment moves no authority into it. A composite root that owns
// the whole value, such as a call result held by a guarded enum field, drops
// its leaves under their case guards while the old value is still stored.
func (l *lowerer) emitOwnerLeafDropsV1(owner string, pos frontend.Position) error {
	f := l.canonicalRelease
	if f != nil && f.onlyOwnerLeafDropsV1(owner, f.dropBySource[releaseSource(pos)]) {
		return l.emitAggregateOverwriteDropsV1(pos)
	}
	return nil
}

func (l *lowerer) emitAggregateOverwriteDropsV1(pos frontend.Position) error {
	f := l.canonicalRelease
	if f == nil {
		return nil
	}
	source := releaseSource(pos)
	for _, drop := range f.dropBySource[source] {
		binding := f.bindings[drop.BindingID]
		if binding.composite {
			if err := l.emitCanonicalCompositeAllocationDrop(
				binding,
				releasePlanIRRef(drop),
				pos,
			); err != nil {
				return err
			}
			continue
		}
		if binding.storage == canonicalReleaseStorageIsland {
			var err error
			binding, err = l.bindNestedIslandNoneOverwriteV2(drop, binding)
			if err != nil {
				return err
			}
			owner := canonicalReleaseOwnerExprV1(binding.localName, pos)
			if err := l.emitClearIslandSliceLocalsForFreeExpr(owner, pos); err != nil {
				return err
			}
			if err := l.emitConditionalIslandDropV2(
				binding, releasePlanIRRef(drop), pos,
			); err != nil {
				return err
			}
			continue
		}
		token := f.tokenLocals[binding.tokenValueID]
		l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: binding.local, Pos: pos})
		l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: binding.local + 1, Pos: pos})
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: l.ensureDiscardLocal(), Pos: pos})
		l.emit(l.canonicalAllocationReleaseInstr(
			ir.IRDropOwned, releasePlanIRRef(drop), token, pos,
		))
		l.emit(l.canonicalAllocationReleaseInstr(
			ir.IRReleaseAllocation, releasePlanIRRef(drop), token, pos,
		))
	}
	delete(f.dropBySource, source)
	return nil
}

func (l *lowerer) aggregateLeafOwnerTokenV1(expr frontend.Expr, path string) (int, bool) {
	path = strings.ReplaceAll(path, "/", ".")
	if token, proved := l.instantiatedOwnedConstructorReturnTokenV12(expr, path); proved {
		return token, true
	}
	if token, proved := l.throwingHeapSumFrameReturnTokenV12(expr, path); proved {
		return token, true
	}
	if token, proved := l.heapEnumConstructorReturnTokenV12(expr, path); proved {
		return token, true
	}
	if token, proved := l.collectionEnumReturnTokenV10(expr, path); proved {
		return token, true
	}
	if token, proved := l.erasedClosureConstructorTokenV10(expr, path); proved {
		return token, true
	}
	if token, proved := l.erasedClosureCompositeTokenV10(expr, path); proved {
		return token, true
	}
	if token, proved := l.closureResultCarrierTokenV14(expr, path); proved {
		return token, true
	}
	if tried, ok := expr.(*frontend.TryExpr); ok {
		return l.aggregateLeafOwnerTokenV1(tried.X, path)
	}
	if path == "" {
		return l.islandSliceOwnerTokenForExpr(expr)
	}
	if literal, ok := expr.(*frontend.StructLitExpr); ok {
		field, rest, _ := strings.Cut(path, ".")
		for _, init := range literal.Fields {
			if init.Name == field {
				return l.aggregateLeafOwnerTokenV1(init.Value, rest)
			}
		}
	}
	if call, ok := expr.(*frontend.CallExpr); ok {
		token, found := l.callResultLeafOwnerTokens[call][path]
		if found {
			return token, true
		}
		if token, found := l.nestedOptionalEnumReturnTokenV2(call, path); found {
			return token, true
		}
	}
	if root, ok := islandLocalPath(expr); ok {
		if token, proved := l.heapSumEntryTokenV10c(root, path); proved {
			return token, true
		}
		if token, proved := l.heapEnumConstructorLeafTokenV12(root, path); proved {
			return token, true
		}
		if token, proved := l.optionalConsumeReturnEntryTokenV4(root, path); proved {
			return token, true
		}
		name := root + "." + path
		if token, found := l.islandSliceOwnerTokens[name]; found {
			return token, true
		}
		if l.canonicalRelease != nil {
			for _, binding := range l.canonicalRelease.bindings {
				if binding.localName == name && binding.tokenValueID != "" {
					return l.canonicalRelease.tokenLocals[binding.tokenValueID], true
				}
			}
		}
	}
	return 0, false
}

// A checked optional injection of an enum constructor can transfer one
// named slice payload. Match the physical leaf path to the exact case and
// payload, then keep the source local's authenticated token identity.
func (l *lowerer) nestedOptionalEnumReturnTokenV2(
	call *frontend.CallExpr, path string,
) (int, bool) {
	if l == nil || call == nil || l.canonicalRelease == nil {
		return 0, false
	}
	optional := l.types[l.returnType]
	if optional == nil || optional.Kind != semantics.TypeOptional {
		return 0, false
	}
	outer, nested, found := strings.Cut(path, ".")
	if !found || outer != "value" {
		return 0, false
	}
	enumName, variant, found := l.resolveEnumCaseConstructor(call)
	if !found || enumName != optional.ElemType ||
		len(call.Args) != len(variant.PayloadTypes) ||
		len(variant.PayloadSlots) != len(variant.PayloadTypes) {
		return 0, false
	}
	caseName, payload, found := strings.Cut(nested, ".")
	if !found || caseName != variant.Name || strings.Contains(payload, ".") {
		return 0, false
	}
	index, err := strconv.Atoi(payload)
	if err != nil || index < 0 || index >= len(call.Args) ||
		!canonicalOwnedSliceType(variant.PayloadTypes[index]) ||
		variant.PayloadSlots[index] != 2 {
		return 0, false
	}
	leaves, supported := semantics.OwnedReleaseGuardedLeavesV2(l.returnType, l.types)
	matchedLeaf, nestedIsland := false, false
	for _, leaf := range leaves {
		nestedIsland = nestedIsland || leaf.TypeName == "island" && len(leaf.Guards) > 1
		matchedLeaf = matchedLeaf || leaf.Path == path &&
			leaf.TypeName == variant.PayloadTypes[index] && len(leaf.Guards) == 2 &&
			leaf.Guards[0].Kind == releasecontract.ReleaseGuardOptionalPresent &&
			leaf.Guards[1].Kind == releasecontract.ReleaseGuardEnumTagEq &&
			leaf.Guards[1].ExpectedOrdinal == variant.Ordinal
	}
	if !supported || !nestedIsland || !matchedLeaf {
		return 0, false
	}
	source, named := islandLocalPath(call.Args[index])
	if !named || source == "" {
		return 0, false
	}
	token, found := l.islandSliceOwnerTokens[source]
	if !found {
		return 0, false
	}
	matches := 0
	for _, binding := range l.canonicalRelease.bindings {
		if binding.localName != source ||
			binding.storage != canonicalReleaseStorageAllocation ||
			binding.binding.TypeName != variant.PayloadTypes[index] ||
			binding.tokenValueID == "" {
			continue
		}
		if boundToken, bound := l.canonicalRelease.tokenLocals[binding.tokenValueID]; bound &&
			boundToken == token {
			matches++
		}
	}
	return token, matches == 1
}

// A producer's result tokens belong to the returned leaves, even when those
// leaves have no island provenance. Rebind them after the destination subtree
// is cleared, so a later aggregate alias transports the same authority.
func (l *lowerer) bindAggregateCallLeafTokensV1(
	path string, call *frontend.CallExpr,
) (bool, error) {
	if !l.physicalOwnerTokenEnabled {
		return false, nil
	}
	tokens := l.callResultLeafOwnerTokens[call]
	if len(tokens) == 0 {
		return false, nil
	}
	paths := make([]string, 0, len(tokens))
	for leaf := range tokens {
		paths = append(paths, leaf)
	}
	sort.Strings(paths)
	throwing := l.funcs[call.Name].ThrowsType != ""
	for _, leaf := range paths {
		destinationPath := joinIslandSlicePath(path, leaf)
		destination := -1
		tokenID := ""
		if l.canonicalRelease != nil {
			for _, plan := range l.canonicalRelease.expected {
				if plan.Role != plir.ReleaseUseProduce ||
					plan.ActionSource != releaseSource(call.At) {
					continue
				}
				binding := l.canonicalRelease.bindings[plan.BindingID]
				candidateID := ""
				if binding.composite && canonicalCallResultRootMatchesV1(binding.localName, path) {
					canonicalLeaf, found := heapSumReleaseLeafV12(binding, leaf)
					if !found {
						canonicalLeaf, found = l.throwingHeapSumFrameReleaseLeafV12(
							binding, call, leaf,
						)
					}
					if found {
						candidateID = canonicalLeaf.tokenValueID
					}
				} else if binding.storage == canonicalReleaseStorageAllocation &&
					binding.tokenValueID != "" {
					if binding.localName == destinationPath {
						candidateID = binding.tokenValueID
					} else if leaf != "" && strings.HasSuffix(binding.localName, "."+leaf) {
						root := strings.TrimSuffix(binding.localName, "."+leaf)
						if canonicalCallResultRootMatchesV1(root, path) {
							candidateID = binding.tokenValueID
						}
					}
				}
				if candidateID == "" {
					continue
				}
				local, found := l.canonicalRelease.tokenLocals[candidateID]
				if !found || (tokenID != "" && tokenID != candidateID) ||
					(destination >= 0 && destination != local) {
					return true, fmt.Errorf(
						"%s: aggregate call result leaf authority is ambiguous or missing",
						frontend.FormatPos(call.At),
					)
				}
				tokenID = candidateID
				destination = local
			}
		}
		if destination < 0 {
			if throwing {
				return true, fmt.Errorf(
					"%s: aggregate call result leaf has no release binding",
					frontend.FormatPos(call.At),
				)
			}
			destination = l.ensureIslandSliceOwnerToken(destinationPath, call.At)
		} else {
			l.islandSliceOwnerTokens[destinationPath] = destination
		}
		l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: tokens[leaf], Pos: call.At})
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: destination, Pos: call.At})
	}
	return true, nil
}

func canonicalCallResultRootMatchesV1(planned, destination string) bool {
	if planned == destination {
		return true
	}
	suffix, found := strings.CutPrefix(planned, destination+"$overwrite")
	if !found || suffix == "" {
		return false
	}
	generation, err := strconv.ParseUint(suffix, 10, 64)
	return err == nil && generation != 0
}

// This exact consumed sum has only one possible owned payload leaf. Its
// discriminant authenticates cleanup; no independent partial-root state is
// needed. Each active arm returns that owner through its checked binder.
func checkedSingleSumPayloadEntryV3(
	checked semantics.CheckedFunc, binding releasecontract.ReleaseBindingV1,
	descriptor releasecontract.ReleaseDescriptorV1, types map[string]*semantics.TypeInfo,
) bool {
	if !checked.ExplicitMemoryRuntimeV2 || checked.Decl == nil || checked.Async ||
		checked.ThrowsType != "" || len(checked.Decl.Params) != 1 || len(checked.Decl.Body) != 1 ||
		len(binding.Tokens) != 1 || len(binding.DropFlags) != 0 ||
		descriptor.Layout.Kind != releasecontract.ReleaseLayoutEnum {
		return false
	}
	param := checked.Decl.Params[0]
	if param.Ownership != "consume" || binding.FunctionID != checked.Name ||
		binding.ValueID != "param:"+param.Name || binding.BirthID != "entry:param:"+param.Name {
		return false
	}
	leaves, supported := semantics.OwnedReleaseSumLeavesV2(binding.TypeName, types)
	if !supported || len(leaves) != 1 || !canonicalOwnedSliceType(leaves[0].TypeName) ||
		checked.ReturnType != leaves[0].TypeName ||
		strings.ReplaceAll(binding.Tokens[0].LeafPath, "/", ".") != leaves[0].Path {
		return false
	}
	match, matched := checked.Decl.Body[0].(*frontend.MatchStmt)
	if !matched {
		return false
	}
	root, named := match.Value.(*frontend.IdentExpr)
	if !named || root.Name != param.Name {
		return false
	}
	active := 0
	for index := range match.Cases {
		arm := &match.Cases[index]
		if len(arm.Body) != 1 || arm.Guard != nil {
			return false
		}
		ret, returned := arm.Body[0].(*frontend.ReturnStmt)
		if !returned {
			return false
		}
		fact := checked.SumPayloadMatchMovesV3[arm]
		if fact == nil {
			continue // An inactive variant has no owned payload binder.
		}
		payload, named := ret.Value.(*frontend.IdentExpr)
		if !named || fact.Scrutinee != param.Name || !fact.WholeRootClaim ||
			!fact.PartiallyConsumed || fact.ActiveLeafCount != 1 || len(fact.BinderLeaves) != 1 ||
			fact.BinderLeaves[payload.Name] != param.Name+"."+leaves[0].Path {
			return false
		}
		active++
	}
	return active == 1
}

func checkedSingleOptionalConsumeEntryV3(
	checked semantics.CheckedFunc, binding releasecontract.ReleaseBindingV1,
	descriptor releasecontract.ReleaseDescriptorV1, source *semantics.CheckedProgram,
) bool {
	if source == nil || descriptor.Layout.Kind != releasecontract.ReleaseLayoutOptional ||
		descriptor.Layout.Arity != 1 || len(binding.Tokens) != 1 ||
		binding.Tokens[0].LeafPath != "value" || len(binding.DropFlags) != 0 {
		return false
	}
	proof, proved := semantics.CheckedSingleOptionalPayloadConsumeV3(
		checked, source.FuncSigs, source.Types,
	)
	return proved && binding.FunctionID == checked.Name &&
		binding.ValueID == "param:"+proof.Root && binding.BirthID == "entry:param:"+proof.Root &&
		binding.TypeName == proof.RootType && binding.DescriptorID == proof.RootDescriptor
}

func checkedWholeSingleOptionalConsumeV3(
	caller semantics.CheckedFunc, op plir.Operation, binding canonicalReleaseBinding,
	source *semantics.CheckedProgram, descriptors map[string]releasecontract.ReleaseDescriptorV1,
) (string, bool) {
	if source == nil || !caller.ExplicitMemoryRuntimeV2 || !binding.composite || binding.entry ||
		op.Kind != plir.OpCall || op.CallDispatch != plir.CallDispatchDirect ||
		op.CallTarget == "" || len(op.Inputs) != 1 || len(binding.binding.Tokens) != 1 ||
		binding.binding.Tokens[0].LeafPath != "value" || len(binding.binding.DropFlags) != 0 ||
		(op.Inputs[0] != binding.localName && op.Inputs[0] != binding.binding.ValueID) {
		return "", false
	}
	root, found := descriptors[binding.binding.DescriptorID]
	if !found || root.Layout.Kind != releasecontract.ReleaseLayoutOptional || root.Layout.Arity != 1 ||
		root.Action.Kind != releasecontract.ReleaseActionChildren || len(root.Children) != 1 ||
		root.Children[0].Path != "value" || root.Children[0].TypeParamIndex != nil ||
		root.Children[0].Repeat != nil || len(root.Children[0].Guards) != 1 ||
		root.Children[0].Guards[0].Kind != releasecontract.ReleaseGuardOptionalPresent ||
		root.Children[0].Guards[0].ValuePath != "value" ||
		root.Children[0].Guards[0].ExpectedOrdinal != nil {
		return "", false
	}
	leaf, found := descriptors[root.Children[0].DescriptorID]
	if !found || leaf.Layout.Kind != releasecontract.ReleaseLayoutAllocation ||
		leaf.Layout.Arity != 0 ||
		leaf.Action.Kind != releasecontract.ReleaseActionAllocation || len(leaf.Children) != 0 ||
		len(leaf.Guards) != 0 || !leaf.EarlyReleaseSafe {
		return "", false
	}
	for _, target := range source.Funcs {
		if target.Name != op.CallTarget {
			continue
		}
		proof, proved := semantics.CheckedSingleOptionalPayloadConsumeV3(
			target, source.FuncSigs, source.Types,
		)
		return "value", proved && binding.binding.TypeName == proof.RootType &&
			binding.binding.DescriptorID == proof.RootDescriptor &&
			leaf.ID == proof.LeafDescriptor
	}
	return "", false
}

// The guarded entry already has a physical leaf token. This exact if-let
// copies the root value, not a slice injection; keep that same token identity
// for its payload binder instead of creating an unauthenticated scratch token.
func (l *lowerer) rememberCheckedSingleOptionalPayloadV3(
	stmt *frontend.IfLetStmt, value semantics.LocalInfo,
) (bool, error) {
	f := l.canonicalRelease
	if f == nil || f.sourceCheckedProgramV1 == nil || !l.physicalOwnerTokenEnabled {
		return false, nil
	}
	for _, checked := range f.sourceCheckedProgramV1.Funcs {
		if checked.Name != f.name {
			continue
		}
		proof, proved := semantics.CheckedSingleOptionalPayloadConsumeV3(
			checked, f.sourceCheckedProgramV1.FuncSigs, f.types)
		if !proved || proof.Branch != stmt {
			return false, nil
		}
		checkedValue, found := checked.Locals[stmt.ValueLocal]
		if !found || value.TypeName != checkedValue.TypeName ||
			value.SlotCount != checkedValue.SlotCount || value.TypeName != proof.RootType ||
			value.SlotCount != 3 || stmt.ValueLocal == "" {
			return true, canonicalReleaseUnsupported(f.name, "checked optional payload root layout")
		}
		matches := 0
		tokenLocal := -1
		for _, binding := range f.bindings {
			if !binding.entry || !binding.composite || binding.localName != proof.Root ||
				binding.binding.ValueID != "param:"+proof.Root ||
				binding.binding.BirthID != "entry:param:"+proof.Root ||
				binding.binding.DescriptorID != proof.RootDescriptor || len(binding.leaves) != 1 {
				continue
			}
			leaf := binding.leaves[0]
			local, bound := f.tokenLocals[leaf.tokenValueID]
			if !bound || leaf.path != "value" || leaf.descriptorID != proof.LeafDescriptor ||
				leaf.storage != canonicalReleaseStorageAllocation || leaf.slots != 2 ||
				leaf.local != binding.local || leaf.tokenLocal < 0 || leaf.tokenLocal != local {
				return true, canonicalReleaseUnsupported(f.name, "checked optional payload leaf token")
			}
			matches++
			tokenLocal = local
		}
		if matches != 1 {
			return true, canonicalReleaseUnsupported(f.name, "checked optional payload entry authority")
		}
		l.islandSliceOwnerTokens[proof.Root+".value"] = tokenLocal
		l.islandSliceOwnerTokens[stmt.ValueLocal+".value"] = tokenLocal
		l.islandSliceOwnerTokens[proof.Binder] = tokenLocal
		return true, nil
	}
	return false, nil
}

func (f *canonicalReleaseFunction) singleSumPayloadReturnLeafV3(
	owner string, binding canonicalReleaseBinding,
) (canonicalReleaseLeaf, bool) {
	if f == nil || f.sourceCheckedProgramV1 == nil || !binding.composite || !binding.entry ||
		len(binding.leaves) != 1 || f.aliases[owner] != binding.localName ||
		f.aliasLeaves[owner] != binding.leaves[0].path {
		return canonicalReleaseLeaf{}, false
	}
	for _, checked := range f.sourceCheckedProgramV1.Funcs {
		if checked.Name == f.name && checkedSingleSumPayloadEntryV3(checked, binding.binding,
			f.descriptors[binding.binding.DescriptorID], f.types) {
			leaf := binding.leaves[0]
			if leaf.storage != canonicalReleaseStorageAllocation || leaf.slots != 2 ||
				leaf.tokenLocal < 0 || leaf.tokenLocal != f.tokenLocals[leaf.tokenValueID] {
				return canonicalReleaseLeaf{}, false
			}
			return leaf, true
		}
	}
	return canonicalReleaseLeaf{}, false
}

func (l *lowerer) checkedSumPayloadReturnBindingV3(
	owner string, binding canonicalReleaseBinding,
) (canonicalReleaseBinding, int, bool) {
	leaf, proved := l.canonicalRelease.singleSumPayloadReturnLeafV3(owner, binding)
	if !proved {
		return canonicalReleaseBinding{}, 0, false
	}
	payload := binding
	payload.local, payload.slots = leaf.local, leaf.slots
	payload.binding.TypeName = l.returnType
	return payload, leaf.tokenLocal, true
}

func (f *canonicalReleaseFunction) singleSumPayloadReturnMatchesV3(
	fn ir.IRFunc, index int, binding canonicalReleaseBinding, ref ir.IRReleasePlanRefV1,
) bool {
	if f == nil || index < 0 || index >= len(fn.Instrs) || fn.ReturnSlots != 3 ||
		ref.ActionSource != releaseSource(fn.Instrs[index].Pos) ||
		f.sourceCheckedProgramV1 == nil {
		return false
	}
	for _, checked := range f.sourceCheckedProgramV1.Funcs {
		if checked.Name != f.name || checked.Decl == nil {
			continue
		}
		for _, stmt := range checked.Decl.Body {
			match, matched := stmt.(*frontend.MatchStmt)
			if !matched {
				continue
			}
			for _, arm := range match.Cases {
				if len(arm.Body) != 1 {
					continue
				}
				ret, returned := arm.Body[0].(*frontend.ReturnStmt)
				if !returned || releaseSource(ret.At) != ref.ActionSource {
					continue
				}
				owner, named := ret.Value.(*frontend.IdentExpr)
				if !named {
					return false
				}
				leaf, proved := f.singleSumPayloadReturnLeafV3(owner.Name, binding)
				return proved && fn.Instrs[index].Kind == ir.IRReturn &&
					fn.Instrs[index].HasOwnerToken && fn.Instrs[index].OwnerTokenLocal == leaf.tokenLocal &&
					canonicalIslandInputSlotLocalV2(fn, index, leaf.local, 2) &&
					canonicalIslandInputSlotLocalV2(fn, index, leaf.local+1, 1) &&
					canonicalIslandInputSlotLocalV2(fn, index, leaf.tokenLocal, 0)
			}
		}
	}
	return false
}

func (f *canonicalReleaseFunction) structOptionalFieldGuardsV3(
	binding canonicalReleaseBinding,
) ([]canonicalReleaseLeafGuard, bool) {
	if f == nil || f.sourceCheckedProgramV1 == nil || binding.composite || binding.entry ||
		binding.storage != canonicalReleaseStorageAllocation {
		return nil, false
	}
	for _, checked := range f.sourceCheckedProgramV1.Funcs {
		if checked.Name != f.name {
			continue
		}
		source, proved := semantics.CheckedStructOptionalFieldSourceV3(checked,
			f.sourceCheckedProgramV1.FuncSigs, f.types)
		if !proved || binding.localName != source.Local+"."+source.Leaf.Path ||
			binding.binding.TypeName != source.Leaf.TypeName {
			return nil, false
		}
		if binding.slots != 2 || source.Leaf.Offset < 0 || binding.local < source.Leaf.Offset {
			return nil, false
		}
		rootBase := binding.local - source.Leaf.Offset
		var guards []canonicalReleaseLeafGuard
		for _, guard := range source.Leaf.Guards {
			guards = append(guards, canonicalReleaseLeafGuard{
				kind: guard.Kind, valueLocal: rootBase + guard.Offset,
				expectedOrdinal: guard.ExpectedOrdinal,
			})
		}
		return guards, len(guards) != 0
	}
	return nil, false
}

func (l *lowerer) emitStructOptionalFieldDropV3(
	binding canonicalReleaseBinding, ref ir.IRReleasePlanRefV1, pos frontend.Position,
) (bool, error) {
	guards, proved := l.canonicalRelease.structOptionalFieldGuardsV3(binding)
	if !proved {
		return false, nil
	}
	token, found := l.canonicalRelease.tokenLocals[binding.tokenValueID]
	if !found {
		return true, canonicalReleaseUnsupported(l.canonicalRelease.name, "optional field token local")
	}
	skip := l.newLabel()
	if err := l.emitCanonicalReleaseLeafGuards(
		canonicalReleaseLeaf{guards: guards}, skip, pos,
	); err != nil {
		return true, err
	}
	l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: binding.local, Pos: pos})
	l.emit(l.canonicalAllocationReleaseInstr(ir.IRDropOwned, ref, token, pos))
	l.emit(l.canonicalAllocationReleaseInstr(ir.IRReleaseAllocation, ref, token, pos))
	l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: skip, Pos: pos})
	return true, nil
}

func (f *canonicalReleaseFunction) verifyStructOptionalFieldDropV3(
	fn ir.IRFunc, index int, binding canonicalReleaseBinding,
) error {
	guards, proved := f.structOptionalFieldGuardsV3(binding)
	if proved && !canonicalReleaseLeafGuardedAtV1(fn, index, canonicalReleaseLeaf{guards: guards}) {
		return canonicalReleaseUnsupported(f.name, "optional struct field guard mismatch")
	}
	return nil
}

func (l *lowerer) captureAggregateCallTokensV1(
	call *frontend.CallExpr, abi *linuxX64OwnerTokenLoweringABI,
) (bool, error) {
	if !l.physicalOwnerTokenEnabled || abi == nil || abi.contract.Throws {
		return false, nil
	}
	var paths []string
	for _, slot := range abi.contract.ResultSlots {
		if slot.Kind == callabi.LinuxX64SlotResultTokenV2 && slot.Token != nil {
			paths = append(paths, strings.ReplaceAll(slot.Token.LeafPath, "/", "."))
		}
	}
	hasInout := false
	for _, slot := range abi.contract.ResultSlots {
		hasInout = hasInout || slot.Kind == callabi.LinuxX64SlotInoutValueV2
	}
	if !hasInout && (len(paths) == 0 || len(paths) == 1 && paths[0] == "") {
		return false, nil
	}
	if l.callResultLeafOwnerTokens == nil {
		l.callResultLeafOwnerTokens = map[*frontend.CallExpr]map[string]int{}
	}
	if l.callResultLeafOwnerTokens[call] != nil {
		return true, nil
	}
	tokens := map[string]int{}
	resultBase := -1
	if hasInout {
		resultBase = l.allocScratchSlots(abi.contract.ResultSlotCount)
		for i := abi.contract.ResultSlotCount - 1; i >= 0; i-- {
			l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: resultBase + i, Pos: call.At})
		}
	}
	var produceFlat map[string]canonicalReleaseBinding
	var producePlans []allocplan.ReleasePlanV1
	if l.canonicalRelease != nil {
		source := releaseSource(call.At)
		produceFlat = canonicalProduceLeafBindingsV1(l.canonicalRelease, source, paths)
		producePlans = sortedProducePlansForSourceV1(l.canonicalRelease, source)
	}
	for i := len(paths) - 1; i >= 0; i-- {
		path := paths[i]
		local := -1
		if l.canonicalRelease != nil {
			if binding, ok := produceFlat[path]; ok {
				local = l.canonicalRelease.tokenLocals[binding.tokenValueID]
				l.islandSliceOwnerTokens[binding.localName] = local
			} else {
				for _, plan := range producePlans {
					binding := l.canonicalRelease.bindings[plan.BindingID]
					for _, token := range binding.binding.Tokens {
						if strings.ReplaceAll(token.LeafPath, "/", ".") != path {
							continue
						}
						local = l.canonicalRelease.tokenLocals[token.TokenValueID]
						l.islandSliceOwnerTokens[joinIslandSlicePath(binding.localName, path)] = local
					}
				}
			}
		}
		if local < 0 {
			local = l.allocScratchSlots(1)
		}
		if hasInout {
			for _, slot := range abi.contract.ResultSlots {
				if slot.Kind == callabi.LinuxX64SlotResultTokenV2 && slot.Token != nil &&
					strings.ReplaceAll(slot.Token.LeafPath, "/", ".") == path {
					l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Pos: call.At,
						Local: resultBase + slot.Slot})
				}
			}
		}
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: local, Pos: call.At})
		tokens[path] = local
	}
	l.callResultLeafOwnerTokens[call] = tokens
	if len(paths) == 1 {
		l.callResultOwnerTokens[call] = tokens[paths[0]]
	}
	if hasInout {
		for _, slot := range abi.contract.ResultSlots {
			if slot.Kind == callabi.LinuxX64SlotInoutTokenV2 && slot.Token != nil {
				index := slot.Token.ParamIndex
				if index < 0 || index >= len(call.Args) {
					return true, fmt.Errorf("lower: invalid inout leaf parameter index")
				}
				local, found := l.aggregateLeafOwnerTokenV1(call.Args[index], slot.Token.LeafPath)
				if !found {
					return true, fmt.Errorf("lower: missing inout leaf authority")
				}
				l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: resultBase + slot.Slot, Pos: call.At})
				l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: local, Pos: call.At})
				if l.canonicalRelease != nil &&
					semantics.InoutOwnedReleaseWritebackV1(l.funcs[call.Name], index) {
					root, _ := islandLocalPath(call.Args[index])
					path := joinIslandSlicePath(root,
						strings.ReplaceAll(slot.Token.LeafPath, "/", "."))
					if _, _, take := semantics.ManagedBackingTakeResult(l.funcs[call.Name], l.types); take {
						token, err := l.managedBackingTakeWritebackToken(call, path)
						if err != nil {
							return true, err
						}
						if token != local {
							l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: local, Pos: call.At})
							l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: token, Pos: call.At})
						}
						continue
					}
					for _, binding := range l.canonicalRelease.bindings {
						if binding.localName != path {
							continue
						}
						token := l.canonicalRelease.tokenLocals[binding.tokenValueID]
						if token != local {
							l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: local, Pos: call.At})
							l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: token, Pos: call.At})
						}
					}
				}
			}
		}
		for _, slot := range abi.contract.ResultSlots {
			if slot.Kind == callabi.LinuxX64SlotResultValueV2 ||
				slot.Kind == callabi.LinuxX64SlotInoutValueV2 {
				l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: resultBase + slot.Slot, Pos: call.At})
			}
		}
	}
	return true, nil
}

func sortedProducePlansForSourceV1(
	f *canonicalReleaseFunction, source string,
) []allocplan.ReleasePlanV1 {
	var plans []allocplan.ReleasePlanV1
	for _, plan := range f.expected {
		if plan.Role == plir.ReleaseUseProduce && plan.ActionSource == source {
			plans = append(plans, plan)
		}
	}
	sort.Slice(plans, func(i, j int) bool {
		if plans[i].BindingID != plans[j].BindingID {
			return plans[i].BindingID < plans[j].BindingID
		}
		return plans[i].ID < plans[j].ID
	})
	return plans
}

func stripProduceRootV1(localName, root string) (string, bool) {
	if root == "" {
		return localName, localName != ""
	}
	leaf, ok := strings.CutPrefix(localName, root+".")
	return leaf, ok && leaf != ""
}

// canonicalProduceLeafBindingsV1 resolves each flat produced allocation leaf
// at source to its exact leaf path in paths. Raw suffix matching collides when
// an aggregate contains both "shadow_cache.words" and
// "headless_surface.shadow_cache.words".
func canonicalProduceLeafBindingsV1(
	f *canonicalReleaseFunction, source string, paths []string,
) map[string]canonicalReleaseBinding {
	if f == nil || len(paths) == 0 {
		return nil
	}
	pathSet := make(map[string]bool, len(paths))
	for _, path := range paths {
		if path != "" {
			pathSet[path] = true
		}
	}
	if len(pathSet) == 0 {
		return nil
	}
	plans := sortedProducePlansForSourceV1(f, source)
	var flat []canonicalReleaseBinding
	seenBinding := map[string]bool{}
	for _, plan := range plans {
		if seenBinding[plan.BindingID] {
			continue
		}
		binding := f.bindings[plan.BindingID]
		if binding.storage != canonicalReleaseStorageAllocation || binding.tokenValueID == "" {
			continue
		}
		seenBinding[plan.BindingID] = true
		flat = append(flat, binding)
	}
	if len(flat) == 0 {
		return nil
	}
	sort.Slice(flat, func(i, j int) bool {
		if flat[i].localName != flat[j].localName {
			return flat[i].localName < flat[j].localName
		}
		return flat[i].tokenValueID < flat[j].tokenValueID
	})
	rootSet := map[string]bool{}
	for _, binding := range flat {
		for path := range pathSet {
			if binding.localName == path {
				rootSet[""] = true
			} else if strings.HasSuffix(binding.localName, "."+path) {
				rootSet[strings.TrimSuffix(binding.localName, "."+path)] = true
			}
		}
	}
	if len(rootSet) == 0 {
		return nil
	}
	roots := make([]string, 0, len(rootSet))
	for root := range rootSet {
		roots = append(roots, root)
	}
	sort.Strings(roots)
	bestRoot := ""
	bestScore := -1
	for _, root := range roots {
		score := 0
		for _, binding := range flat {
			if leaf, ok := stripProduceRootV1(binding.localName, root); ok && pathSet[leaf] {
				score++
			}
		}
		if score > bestScore ||
			(score == bestScore && (len(root) < len(bestRoot) ||
				(len(root) == len(bestRoot) && root < bestRoot))) {
			bestScore = score
			bestRoot = root
		}
	}
	if bestScore <= 0 {
		return nil
	}
	matched := make(map[string]canonicalReleaseBinding, bestScore)
	for _, binding := range flat {
		if leaf, ok := stripProduceRootV1(binding.localName, bestRoot); ok && pathSet[leaf] {
			matched[leaf] = binding
		}
	}
	return matched
}

func (l *lowerer) emitAggregateReturnTokensV1(
	expr frontend.Expr, pos frontend.Position,
) (bool, error) {
	return l.emitAggregateExitTokensV1(
		expr, pos, callabi.LinuxX64SlotResultTokenV2,
	)
}

func (l *lowerer) emitAggregateExitTokensV1(
	expr frontend.Expr, pos frontend.Position,
	kind callabi.LinuxX64ReturnSlotKindV2,
) (bool, error) {
	if l.physicalOwnerTokenABI == nil {
		return false, nil
	}
	var paths []string
	for _, slot := range l.physicalOwnerTokenABI.contract.ResultSlots {
		if slot.Kind == kind && slot.Token != nil {
			paths = append(paths, strings.ReplaceAll(slot.Token.LeafPath, "/", "."))
		}
	}
	if len(paths) == 0 || len(paths) == 1 && paths[0] == "" {
		return false, nil
	}
	root := "$return"
	if kind == callabi.LinuxX64SlotErrorTokenV2 {
		root = "$throw"
	}
	if tried, ok := expr.(*frontend.TryExpr); ok && l.canonicalRelease != nil {
		if call, direct := tried.X.(*frontend.CallExpr); direct {
			// The try has reached its success edge. Publish each returned
			// leaf's physical token to this call's exact release binding.
			if _, err := l.bindAggregateCallLeafTokensV1(root, call); err != nil {
				return true, err
			}
		}
	}
	seen := map[int]bool{}
	for _, path := range paths {
		if kind == callabi.LinuxX64SlotResultTokenV2 &&
			(l.conditionalHeapLeafInactiveV2(expr, l.returnType, path) ||
				l.optionalPayloadInactiveReturnV12(expr, path)) {
			l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: 0, Pos: pos})
			continue
		}
		local, found := l.aggregateLeafOwnerTokenV1(expr, path)
		if !found && kind == callabi.LinuxX64SlotResultTokenV2 {
			local, found = l.managedBackingTakeResultToken(expr, path, pos)
		}
		if !found && l.canonicalRelease != nil {
			for _, binding := range l.canonicalRelease.bindings {
				if binding.localName == root+"."+path {
					local = l.canonicalRelease.tokenLocals[binding.tokenValueID]
					found = true
				}
			}
		}
		if !found {
			return true, fmt.Errorf("%s: missing return authority for %s",
				frontend.FormatPos(pos), path)
		}
		if seen[local] {
			return true, fmt.Errorf(
				"%s: release lifecycle unsupported: aggregate transfer (aliased return leaves)",
				frontend.FormatPos(pos),
			)
		}
		seen[local] = true
		l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: local, Pos: pos})
	}
	return true, nil
}
