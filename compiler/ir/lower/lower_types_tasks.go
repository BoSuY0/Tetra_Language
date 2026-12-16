package lower

import (
	"fmt"
	"sort"
	"strings"
	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/allocplan"
	lowertasks "tetra_language/compiler/ir/lower/tasks"
	"tetra_language/compiler/ir/model"
	corerangeproof "tetra_language/compiler/ir/rangeproof"
	"tetra_language/compiler/ir/releasecontract"
	"tetra_language/compiler/opt/layoutopt"
	"tetra_language/compiler/sema/semantics"
)

type lowerer struct {
	storageScratchKinds        map[int]ir.IRScalarKindV1
	instrs                     []ir.IRInstr
	functionName               string
	locals                     map[string]semantics.LocalInfo
	actorState                 map[string]semantics.ActorStateField
	globals                    map[string]semantics.GlobalInfo
	arrayColumns               map[string]layoutopt.ColumnLayout
	columnBytes                map[int]int
	columnarLocalUses          map[string]int
	scalarRecordLets           map[*frontend.LetStmt]*scalarRecordLet
	directBranchLowering       bool
	loopPrefixSpecialization   bool
	inWhilePrefix              bool
	types                      map[string]*semantics.TypeInfo
	releaseDescriptors         []releasecontract.ReleaseDescriptorV1
	funcs                      map[string]semantics.FuncSig
	imports                    map[string]string
	module                     string
	localSlots                 int
	returnType                 string
	throwsType                 string
	returnSlots                int
	abiReturnSlots             int
	inoutReturnLocals          []inoutReturnLocal
	throwSuccessSlots          int
	throwErrorSlots            int
	throwCompact               bool
	throwScratchBase           int
	budgetFailLabel            int
	privacyFailLabel           int
	privacyStatusLocal         int
	budgetEnabled              bool
	budgetLocal                int
	discardLocal               int
	copyViewBase               int
	budgetScratchBase          int
	budgetScratchSlots         int
	stagedTaskTarget           typedTaskStagedTarget
	callableParamTargets       map[string][]string
	dynamicDispatchTypes       map[string]string
	allocationPlan             map[string]allocplan.Allocation
	stackAllocationLowering    bool
	functionTempRegionLowering bool
	functionTempRegionEntered  bool
	ownedAllocDropLowering     bool
	canonicalRelease           *canonicalReleaseFunction
	surfaceInspectorEnabled    bool
	ownedCleanupScopeDepth     int
	ownedAllocCleanups         []ownedAllocCleanup
	ownedLocalScopeDepth       map[int]int
	movedOwnedLocals           map[int]int
	nonOwnedEnumLocalTags      map[int]int32
	ownedReturnSummaries       map[string]ownedReturnSummary
	ownedThrowSummaries        map[string]ownedThrowSummary
	rawPointerReturnParams     map[string]int
	ownedParams                []ir.IROwnedParam
	scalarSlices               map[string]scalarSliceLocal
	islandSliceLocals          map[string]string
	islandSliceOwnerTokens     map[string]int
	islandSliceTokenInits      []ir.IRInstr
	aggregateDropOwners        map[*frontend.DropStmt][]string
	futureWaitTypes            map[*frontend.AwaitExpr]string
	cOperations                map[*frontend.CallExpr]semantics.COperation

	surfaceTextTemplateOrdinalsV1 map[*frontend.CallExpr]uint32

	callResultOwnerTokens      map[*frontend.CallExpr]int
	collectionTakeOwnerTokens  map[*frontend.IndexExpr]int
	callResultLeafOwnerTokens  map[*frontend.CallExpr]map[string]int
	callErrorOwnerTokens       map[*frontend.CallExpr]int
	callResultMemoryRawBorrows map[*frontend.CallExpr]memoryRawBorrowBindingV1
	physicalOwnerTokenABI      *linuxX64OwnerTokenLoweringABI
	portableTodex              bool
	physicalOwnerTokenEnabled  bool
	explicitMemoryRuntimeV2    bool
	memoryDomainLocal          int
	allocatorAuthorityLocal    int
	privacyContextBaseLocal    int
	target                     string
	trackIslandSliceOwners     bool
	rawPtrOffsetLocals         map[int]rawPtrOffsetLocal
	rawPtrAllocationBytes      map[int]int64
	memoryRawBorrowLocals      map[int]memoryRawBorrowBindingV1
	preparedStringFields       map[string]bool
	islandLocalAliases         map[string]string
	zeroLocals                 map[string]bool
	constIntLocals             map[string]int64
	lenBoundLocals             map[string]string
	callBoundaryLenProof       corerangeproof.CallBoundaryLenProof
	helperSummaryProof         corerangeproof.HelperSummaryProof
	helperOffsetProof          corerangeproof.HelperOffsetProof
	stableIndexProofs          corerangeproof.StableIndexProofs
	externalSliceLocals        map[string]bool
	invalidSliceLocals         map[string]bool
	whileRangeProofs           []whileRangeProof
	stackHeight                int
	nextLabel                  int
	cleanupIslands             []islandCleanup
	cleanupIslandSliceLocals   [][]string
	deferFrames                []deferFrame
	scopeDropParams            []frontend.ParamDecl
	loopStack                  []loopLabels
	collectionContinue         *collectionContinueThread

	consumeArgTemporariesV2 *consumeArgTemporaryLoweringV2
	sendTypedOwnedV2        modelSendTypedOwnedCallsV2
}

type scalarSliceLocal struct {
	elemType    string
	length      int64
	elementBase int
}

type islandCleanup struct {
	base      int
	liveLocal int
	ownerPath string
}

type ownedAllocCleanup struct {
	local                       int
	scopeDepth                  int
	conditionalLocal            int
	hasConditionalLocal         bool
	hasConditionalTagExactValue bool
	conditionalTagExactValue    int32
	layoutID                    string
	domain                      ir.IROwnershipDomain
	releaseKind                 ir.IRReleaseKind
	releasePlan                 ir.IRReleasePlanRefV1
	ownerTokenLocal             int
	hasOwnerToken               bool
}

type catchRelayLocalCleanupPlan struct {
	cleanups []ownedAllocCleanup
	selected []int
}

type ownedAllocBranchState struct {
	cleanups         []ownedAllocCleanup
	localScopeDepth  map[int]int
	movedLocals      map[int]int
	nonOwnedEnumTags map[int]int32
}

func cloneOwnedAllocCleanups(in []ownedAllocCleanup) []ownedAllocCleanup {
	out := make([]ownedAllocCleanup, len(in))
	copy(out, in)
	return out
}

func cloneLowerIntMap(in map[int]int) map[int]int {
	out := make(map[int]int, len(in))
	for key, value := range in {
		out[key] = value
	}
	return out
}

func cloneLowerInt32Map(in map[int]int32) map[int]int32 {
	out := make(map[int]int32, len(in))
	for key, value := range in {
		out[key] = value
	}
	return out
}

func (l *lowerer) snapshotOwnedAllocBranchState() ownedAllocBranchState {
	return ownedAllocBranchState{
		cleanups:         cloneOwnedAllocCleanups(l.ownedAllocCleanups),
		localScopeDepth:  cloneLowerIntMap(l.ownedLocalScopeDepth),
		movedLocals:      cloneLowerIntMap(l.movedOwnedLocals),
		nonOwnedEnumTags: cloneLowerInt32Map(l.nonOwnedEnumLocalTags),
	}
}

func (l *lowerer) restoreOwnedAllocBranchState(state ownedAllocBranchState) {
	l.ownedAllocCleanups = cloneOwnedAllocCleanups(state.cleanups)
	l.ownedLocalScopeDepth = cloneLowerIntMap(state.localScopeDepth)
	l.movedOwnedLocals = cloneLowerIntMap(state.movedLocals)
	l.nonOwnedEnumLocalTags = cloneLowerInt32Map(state.nonOwnedEnumTags)
}

func (l *lowerer) mergeOwnedAllocBranchState(
	thenState ownedAllocBranchState,
	elseState ownedAllocBranchState,
) {
	l.restoreOwnedAllocBranchState(l.commonOwnedAllocBranchState(thenState, elseState))
}

func (l *lowerer) mergeOwnedAllocCaseStates(states []ownedAllocBranchState) {
	if len(states) == 0 {
		return
	}
	merged := states[0]
	for _, state := range states[1:] {
		merged = l.commonOwnedAllocBranchState(merged, state)
	}
	l.restoreOwnedAllocBranchState(merged)
}

func (l *lowerer) commonOwnedAllocBranchState(
	a ownedAllocBranchState,
	b ownedAllocBranchState,
) ownedAllocBranchState {
	commonCleanups := commonOwnedAllocCleanups(a.cleanups, b.cleanups)
	commonCleanups = append(
		commonCleanups,
		l.conditionalOwnedAllocCleanups(a.cleanups, b.cleanups, b.nonOwnedEnumTags)...)
	commonCleanups = append(
		commonCleanups,
		l.conditionalOwnedAllocCleanups(b.cleanups, a.cleanups, a.nonOwnedEnumTags)...)
	return ownedAllocBranchState{
		cleanups:         commonCleanups,
		localScopeDepth:  commonLowerIntMap(a.localScopeDepth, b.localScopeDepth),
		movedLocals:      commonLowerIntMap(a.movedLocals, b.movedLocals),
		nonOwnedEnumTags: commonLowerInt32Map(a.nonOwnedEnumTags, b.nonOwnedEnumTags),
	}
}

func (l *lowerer) conditionalOwnedAllocCleanups(
	ownedBranch []ownedAllocCleanup,
	otherBranch []ownedAllocCleanup,
	otherNonOwnedTags map[int]int32,
) []ownedAllocCleanup {
	out := []ownedAllocCleanup(nil)
	for _, cleanup := range ownedBranch {
		if containsOwnedAllocCleanup(otherBranch, cleanup) {
			continue
		}
		conditionalCleanup, ok := l.conditionalOwnedAllocCleanupForNonOwnedBranch(
			cleanup,
			otherNonOwnedTags,
		)
		if !ok {
			continue
		}
		out = append(out, conditionalCleanup)
	}
	return out
}

func containsOwnedAllocCleanup(
	cleanups []ownedAllocCleanup,
	target ownedAllocCleanup,
) bool {
	for _, cleanup := range cleanups {
		if cleanup == target {
			return true
		}
	}
	return false
}

func (l *lowerer) conditionalOwnedAllocCleanupForNonOwnedBranch(
	cleanup ownedAllocCleanup,
	otherNonOwnedTags map[int]int32,
) (ownedAllocCleanup, bool) {
	if cleanup.hasConditionalLocal {
		return ownedAllocCleanup{}, false
	}
	owner, ownedSlot, ok := l.enumLocalOwnerForOwnedSlot(cleanup.local)
	if !ok {
		return ownedAllocCleanup{}, false
	}
	tagSlot, ok := conditionalOwnedReturnGuardSlot(owner.TypeName, ownedSlot, l.types)
	if !ok {
		return ownedAllocCleanup{}, false
	}
	tagLocal := owner.Base + tagSlot
	nonOwnedTag, ok := otherNonOwnedTags[tagLocal]
	if !ok {
		return ownedAllocCleanup{}, false
	}
	ownedTag, ok := uniqueOwnedEnumTagValue(owner.TypeName, ownedSlot, l.types)
	if !ok || ownedTag == nonOwnedTag {
		return ownedAllocCleanup{}, false
	}
	cleanup.hasConditionalLocal = true
	cleanup.conditionalLocal = tagLocal
	cleanup.hasConditionalTagExactValue = true
	cleanup.conditionalTagExactValue = ownedTag
	return cleanup, true
}

func (l *lowerer) enumLocalOwnerForOwnedSlot(
	local int,
) (semantics.LocalInfo, int, bool) {
	if local < 0 {
		return semantics.LocalInfo{}, 0, false
	}
	names := make([]string, 0, len(l.locals))
	for name := range l.locals {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		info := l.locals[name]
		if local < info.Base || local >= info.Base+info.SlotCount {
			continue
		}
		ownedSlot, ok := ownedReturnStorageSlot(info.TypeName, l.types)
		if !ok || local-info.Base != ownedSlot {
			continue
		}
		if _, tagOK := uniqueOwnedEnumTagValue(info.TypeName, ownedSlot, l.types); !tagOK {
			continue
		}
		return info, ownedSlot, true
	}
	return semantics.LocalInfo{}, 0, false
}

func commonOwnedAllocCleanups(
	a []ownedAllocCleanup,
	b []ownedAllocCleanup,
) []ownedAllocCleanup {
	out := []ownedAllocCleanup(nil)
	used := make([]bool, len(b))
	for _, left := range a {
		for i, right := range b {
			if used[i] || left != right {
				continue
			}
			out = append(out, left)
			used[i] = true
			break
		}
	}
	return out
}

func commonLowerIntMap(a map[int]int, b map[int]int) map[int]int {
	out := map[int]int{}
	for key, left := range a {
		right, ok := b[key]
		if ok && right == left {
			out[key] = left
		}
	}
	return out
}

func commonLowerInt32Map(a map[int]int32, b map[int]int32) map[int]int32 {
	out := map[int]int32{}
	for key, left := range a {
		right, ok := b[key]
		if ok && right == left {
			out[key] = left
		}
	}
	return out
}

type ownedReturnSummary struct {
	returnSlot                  int
	conditional                 bool
	conditionalTagSlot          int
	hasConditionalTagExactValue bool
	conditionalTagExactValue    int32
	layoutID                    string
	domain                      ir.IROwnershipDomain
	releaseKind                 ir.IRReleaseKind
}

type ownedThrowSummary struct {
	errorSlot    int
	alwaysThrows bool
	layoutID     string
	domain       ir.IROwnershipDomain
	releaseKind  ir.IRReleaseKind
}

type whileRangeProof struct {
	indexName         string
	baseName          string
	proofID           string
	callBoundaryBases map[string]bool
	active            bool
}

type rawPtrOffsetLocal struct {
	BaseLocal    int
	OffsetLocal  int
	OffsetImm    int32
	HasOffsetImm bool
	BaseBytes    int64
	HasBaseBytes bool
}

type memoryRawBorrowBindingV1 struct {
	BaseLocal   int
	UsableLocal int
}

type typedTaskWrapper = lowertasks.Wrapper

type typedTaskStagedTarget = lowertasks.StagedTarget

type inoutReturnLocal struct {
	Base      int
	SlotCount int
}

type inoutWriteback struct {
	Base      int
	SlotCount int
	Global    bool
}

func collectInoutReturnLocals(fn semantics.CheckedFunc) ([]inoutReturnLocal, error) {
	locals := make([]inoutReturnLocal, 0)
	for _, param := range fn.Decl.Params {
		if param.Ownership != "inout" {
			continue
		}
		info, ok := fn.Locals[param.Name]
		if !ok {
			return nil, fmt.Errorf(
				"%s: inout parameter '%s' is missing lowering local metadata",
				frontend.FormatPos(param.At),
				param.Name,
			)
		}
		locals = append(
			locals,
			inoutReturnLocal{Base: info.Base, SlotCount: info.SlotCount},
		)
	}
	return locals, nil
}

func inoutReturnSlotCount(locals []inoutReturnLocal) int {
	total := 0
	for _, local := range locals {
		total += local.SlotCount
	}
	return total
}

func inoutWritebackSlotCount(writebacks []inoutWriteback) int {
	total := 0
	for _, writeback := range writebacks {
		total += writeback.SlotCount
	}
	return total
}

func typedTaskWrapperName(target, errorType string) string {
	return lowertasks.WrapperName(target, errorType)
}

func typedActorMessageTagBase(typeName string) int32 {
	return lowertasks.ActorMessageTagBase(typeName)
}

func collectTypedTaskWrappers(
	checked *semantics.CheckedProgram,
	module string,
) []typedTaskWrapper {
	return lowertasks.CollectWrappers(checked, module)
}

func collectStagedTypedTaskTargets(
	wrappers []typedTaskWrapper,
) map[string]typedTaskStagedTarget {
	return lowertasks.CollectStagedTargets(wrappers)
}

func lowerTypedTaskWrapper(wrapper typedTaskWrapper) (ir.IRFunc, error) {
	return lowertasks.LowerWrapper(wrapper, lowerUnsupportedError)
}

func lowerCallExprWithName(call *frontend.CallExpr, name string) *frontend.CallExpr {
	return lowertasks.CallExprWithName(call, name)
}

func lowerCallExprWithBuiltinAlias(call *frontend.CallExpr) *frontend.CallExpr {
	return lowertasks.CallExprWithBuiltinAlias(call)
}

// throwingLayout computes the slot layout for typed-error returns. The compact
// path is only valid when both success and error payloads fit in one slot.
func throwingLayout(
	returnType, throwsType string,
	types map[string]*semantics.TypeInfo,
) (int, int, bool, error) {
	return lowertasks.ThrowingLayout(returnType, throwsType, types)
}

func throwingReturnSlotCount(successSlots, errorSlots int) int {
	return lowertasks.ThrowingReturnSlotCount(successSlots, errorSlots)
}

type loopLabels struct {
	continueLabel   int
	breakLabel      int
	cleanupDepth    int
	ownedScopeDepth int
	deferDepth      int
}

type deferFrame struct {
	bodies   [][]frontend.Stmt
	releases allocplan.ScopeReleasePlan
}

func (l *lowerer) isDirectDeferredOwnedDropBodyV1(stmts []frontend.Stmt) bool {
	if l == nil || l.canonicalRelease == nil || len(stmts) == 0 {
		return false
	}
	for _, stmt := range stmts {
		drop, ok := stmt.(*frontend.DropStmt)
		if !ok {
			return false
		}
		owner := drop.OwnerPath
		if owner == "" {
			owner = simpleExprPath(drop.Value)
		}
		matched := false
		for _, binding := range l.canonicalRelease.bindings {
			if binding.storage != canonicalReleaseStorageAllocation {
				continue
			}
			if binding.localName == owner || strings.HasPrefix(binding.localName, owner+".") ||
				l.canonicalRelease.aliases[owner] == binding.localName {
				matched = true
				break
			}
		}
		if !matched {
			return false
		}
	}
	return true
}

func (l *lowerer) newLabel() int {
	id := l.nextLabel
	l.nextLabel++
	return id
}

func (l *lowerer) emit(instr ir.IRInstr) {
	if cost, ok := budgetChargeForInstr(instr.Kind); l.budgetEnabled &&
		l.budgetFailLabel >= 0 &&
		ok {
		l.emitBudgetGuardPreservingStack(instr.Pos, cost)
	}
	l.emitRaw(instr)
}

// emitWithLeafPlansV1 emits instr and binds the given extra leaf plans to
// exactly that instruction, after any budget guard emitted in front of it.
func (l *lowerer) emitWithLeafPlansV1(instr ir.IRInstr, plans []allocplan.ReleasePlanV1) {
	l.annotateIslandResultPlansV2(&instr, plans)
	l.annotateIslandTryResultStatusV2(&instr)
	if cost, ok := budgetChargeForInstr(instr.Kind); l.budgetEnabled &&
		l.budgetFailLabel >= 0 &&
		ok {
		l.emitBudgetGuardPreservingStack(instr.Pos, cost)
	}
	l.canonicalRelease.bindLeafPlanSiteV1(instr, len(l.instrs), plans)
	l.bindIslandResultRootV2(instr, len(l.instrs))
	l.bindConditionalHeapResultV2(instr, plans)
	l.emitRaw(instr)
}

func (l *lowerer) emitRaw(instr ir.IRInstr) {
	l.prepareCollectionNestedInstructionV7(&instr)
	l.prepareCollectionEnumInstructionV7(&instr)
	l.instrs = append(l.instrs, instr)
	pop, push, _ := stackEffect(instr)
	if l.stackHeight < pop {
		l.stackHeight = 0
	} else {
		l.stackHeight = l.stackHeight - pop + push
	}
	if instr.Kind == ir.IRReturn || instr.Kind == ir.IRTrap {
		l.stackHeight = 0
	}
}

func (l *lowerer) emitBudgetGuardPreservingStack(pos frontend.Position, cost int32) {
	depth := l.stackHeight
	if depth == 0 {
		l.emitBudgetGuard(pos, cost)
		return
	}
	base := l.ensureBudgetScratchSlots(depth)
	for slot := depth - 1; slot >= 0; slot-- {
		l.emitRaw(ir.IRInstr{Kind: ir.IRStoreLocal, Local: base + slot, Pos: pos})
	}
	l.emitBudgetGuard(pos, cost)
	for slot := 0; slot < depth; slot++ {
		l.emitRaw(ir.IRInstr{Kind: ir.IRLoadLocal, Local: base + slot, Pos: pos})
		// The restored stack now owns this temporary copy. A stale scratch
		// pointer must not extend an Island borrow past its lexical lifetime.
		l.emitRaw(ir.IRInstr{Kind: ir.IRConstI32, Imm: 0, Pos: pos})
		l.emitRaw(ir.IRInstr{Kind: ir.IRStoreLocal, Local: base + slot, Pos: pos})
	}
}

func (l *lowerer) ensureBudgetScratchSlots(slots int) int {
	if l.budgetScratchBase >= 0 && l.budgetScratchSlots >= slots {
		return l.budgetScratchBase
	}
	if l.budgetScratchBase >= 0 && l.budgetScratchBase+l.budgetScratchSlots == l.localSlots {
		l.localSlots += slots - l.budgetScratchSlots
		l.budgetScratchSlots = slots
		return l.budgetScratchBase
	}
	// Other lowering paths can allocate locals after the last scratch range.
	// Growing through them would overwrite owner tokens or other live values.
	l.budgetScratchBase = l.localSlots
	l.budgetScratchSlots = slots
	l.localSlots += slots
	return l.budgetScratchBase
}

func (l *lowerer) emitBudgetGuard(pos frontend.Position, cost int32) {
	if l.budgetLocal < 0 {
		return
	}
	l.emitRaw(ir.IRInstr{Kind: ir.IRLoadLocal, Local: l.budgetLocal, Pos: pos})
	l.emitRaw(ir.IRInstr{Kind: ir.IRConstI32, Imm: cost, Pos: pos})
	l.emitRaw(ir.IRInstr{Kind: ir.IRSubI32, Pos: pos})
	l.emitRaw(ir.IRInstr{Kind: ir.IRStoreLocal, Local: l.budgetLocal, Pos: pos})
	l.emitRaw(ir.IRInstr{Kind: ir.IRLoadLocal, Local: l.budgetLocal, Pos: pos})
	l.emitRaw(ir.IRInstr{Kind: ir.IRConstI32, Imm: 0, Pos: pos})
	l.emitRaw(ir.IRInstr{Kind: ir.IRCmpGeI32, Pos: pos})
	l.emitRaw(ir.IRInstr{Kind: ir.IRJmpIfZero, Label: l.budgetFailLabel, Pos: pos})
}

func (l *lowerer) emitCleanup(pos frontend.Position) {
	l.emitCleanupSince(0, pos)
}

func (l *lowerer) emitCleanupSince(start int, pos frontend.Position) {
	for i := len(l.cleanupIslands) - 1; i >= 0; i-- {
		if i < start {
			break
		}
		l.emitCleanupIslandAtIndex(i, pos)
	}
}

func (l *lowerer) emitCleanupRaw(pos frontend.Position) {
	l.emitCleanupRawSince(0, pos)
}

func (l *lowerer) emitCleanupRawSince(start int, pos frontend.Position) {
	for i := len(l.cleanupIslands) - 1; i >= 0; i-- {
		if i < start {
			break
		}
		l.emitCleanupIslandRawAtIndex(i, pos)
	}
}

func (l *lowerer) activeCleanupIslandIndex(ownerPath string) (int, bool) {
	if ownerPath == "" {
		return 0, false
	}
	canonical := l.canonicalIslandLocalName(ownerPath)
	for i := len(l.cleanupIslands) - 1; i >= 0; i-- {
		cleanup := l.cleanupIslands[i]
		if cleanup.liveLocal >= 0 &&
			l.canonicalIslandLocalName(cleanup.ownerPath) == canonical {
			return i, true
		}
	}
	return 0, false
}

func (l *lowerer) emitCleanupIslandAtIndex(index int, pos frontend.Position) {
	if index < 0 || index >= len(l.cleanupIslands) {
		return
	}
	cleanup := l.cleanupIslands[index]
	if cleanup.liveLocal < 0 {
		l.emitClearIslandScopedSliceLocalsAtCleanupIndex(index, pos)
		l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: cleanup.base, Pos: pos})
		l.emit(ir.IRInstr{Kind: ir.IRIslandFree, Pos: pos})
		return
	}
	skipLabel := l.newLabel()
	l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: cleanup.liveLocal, Pos: pos})
	l.emit(ir.IRInstr{Kind: ir.IRJmpIfZero, Label: skipLabel, Pos: pos})
	l.emitClearIslandScopedSliceLocalsAtCleanupIndex(index, pos)
	l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: cleanup.base, Pos: pos})
	l.emit(ir.IRInstr{Kind: ir.IRIslandFree, Pos: pos})
	l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: 0, Pos: pos})
	l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: cleanup.liveLocal, Pos: pos})
	l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: skipLabel, Pos: pos})
}

func (l *lowerer) emitCleanupIslandRawAtIndex(index int, pos frontend.Position) {
	if index < 0 || index >= len(l.cleanupIslands) {
		return
	}
	cleanup := l.cleanupIslands[index]
	if cleanup.liveLocal < 0 {
		l.emitClearIslandScopedSliceLocalsRawAtCleanupIndex(index, pos)
		l.emitRaw(ir.IRInstr{Kind: ir.IRLoadLocal, Local: cleanup.base, Pos: pos})
		l.emitRaw(ir.IRInstr{Kind: ir.IRIslandFree, Pos: pos})
		return
	}
	skipLabel := l.newLabel()
	l.emitRaw(ir.IRInstr{Kind: ir.IRLoadLocal, Local: cleanup.liveLocal, Pos: pos})
	l.emitRaw(ir.IRInstr{Kind: ir.IRJmpIfZero, Label: skipLabel, Pos: pos})
	l.emitClearIslandScopedSliceLocalsRawAtCleanupIndex(index, pos)
	l.emitRaw(ir.IRInstr{Kind: ir.IRLoadLocal, Local: cleanup.base, Pos: pos})
	l.emitRaw(ir.IRInstr{Kind: ir.IRIslandFree, Pos: pos})
	l.emitRaw(ir.IRInstr{Kind: ir.IRConstI32, Imm: 0, Pos: pos})
	l.emitRaw(ir.IRInstr{Kind: ir.IRStoreLocal, Local: cleanup.liveLocal, Pos: pos})
	l.emitRaw(ir.IRInstr{Kind: ir.IRLabel, Label: skipLabel, Pos: pos})
}

func (l *lowerer) emitClearIslandScopedSliceLocalsAtCleanupIndex(
	index int,
	pos frontend.Position,
) {
	if index < 0 || index >= len(l.cleanupIslandSliceLocals) {
		return
	}
	l.emitClearIslandScopedSliceLocals(l.cleanupIslandSliceLocals[index], pos)
}

func (l *lowerer) emitClearIslandScopedSliceLocalsRawAtCleanupIndex(
	index int,
	pos frontend.Position,
) {
	if index < 0 || index >= len(l.cleanupIslandSliceLocals) {
		return
	}
	l.emitClearIslandScopedSliceLocalsRaw(l.cleanupIslandSliceLocals[index], pos)
}

func (l *lowerer) emitClearIslandScopedSliceLocals(
	names []string,
	pos frontend.Position,
) {
	for _, path := range l.trackedIslandSlicePaths(names) {
		base, slotCount, typeName, ok := l.islandSliceLocalStorage(path)
		if !ok || slotCount < 2 || !isSliceLikeType(typeName) {
			continue
		}
		l.emitZeroSlots(slotCount, pos)
		for slot := slotCount - 1; slot >= 0; slot-- {
			l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: base + slot, Pos: pos})
		}
		if l.releasePlanOwnsIslandSliceToken(path) {
			continue
		}
		if tokenLocal, ok := l.islandSliceOwnerTokens[path]; ok {
			l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: 0, Pos: pos})
			l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: tokenLocal, Pos: pos})
		}
	}
}

func (l *lowerer) emitClearIslandScopedSliceLocalsRaw(
	names []string,
	pos frontend.Position,
) {
	for _, path := range l.trackedIslandSlicePaths(names) {
		base, slotCount, typeName, ok := l.islandSliceLocalStorage(path)
		if !ok || slotCount < 2 || !isSliceLikeType(typeName) {
			continue
		}
		l.emitZeroSlotsRaw(slotCount, pos)
		for slot := slotCount - 1; slot >= 0; slot-- {
			l.emitRaw(
				ir.IRInstr{Kind: ir.IRStoreLocal, Local: base + slot, Pos: pos},
			)
		}
		if l.releasePlanOwnsIslandSliceToken(path) {
			continue
		}
		if tokenLocal, ok := l.islandSliceOwnerTokens[path]; ok {
			l.emitRaw(ir.IRInstr{Kind: ir.IRConstI32, Imm: 0, Pos: pos})
			l.emitRaw(
				ir.IRInstr{Kind: ir.IRStoreLocal, Local: tokenLocal, Pos: pos},
			)
		}
	}
}

func (l *lowerer) rememberIslandSliceLocalForLet(
	name string,
	info semantics.LocalInfo,
	expr frontend.Expr,
) error {
	if l.islandSliceLocals == nil {
		return nil
	}
	sourceToken, hasSourceToken := l.islandSliceOwnerTokenForExpr(expr)
	destinationToken, hasDestinationToken := l.islandSliceOwnerTokens[name]
	if !hasSourceToken || !hasDestinationToken || sourceToken != destinationToken {
		l.clearIslandSliceLocalTree(name, expr.Pos())
	} else {
		for path := range l.islandSliceLocals {
			if path == name || strings.HasPrefix(path, name+".") {
				delete(l.islandSliceLocals, path)
			}
		}
	}
	return l.bindIslandSliceLocalTree(name, info.TypeName, expr)
}

func (l *lowerer) rememberCanonicalAssignedSliceLocal(
	name string,
	info semantics.LocalInfo,
	expr frontend.Expr,
) error {
	for path := range l.islandSliceLocals {
		if path == name || strings.HasPrefix(path, name+".") {
			delete(l.islandSliceLocals, path)
		}
	}
	return l.bindIslandSliceLocalTree(name, info.TypeName, expr)
}

// releasePlanOwnsIslandSliceToken reports whether the canonical release plan
// owns this tracker's current owner token for path, and drops the tracker's
// claim on the path when it does.
//
// The two trackers share one local on purpose: an owned allocation's produce
// token is published into islandSliceOwnerTokens so island owner queries find
// the same token the plan installed. Sharing is what keeps a physical and a
// canonical owner token equal where both exist, so a tracker write that carries
// a real owner is not the problem. Zeroing the shared local is, and only that:
// the plan installs the token at the allocation's birth and still owes a
// release through it, so a zero there hands the runtime a token the plan never
// wrote and it faults as MEMRT2003 at run time instead of failing the build.
//
// Dropping the claim is what makes the collision impossible rather than merely
// detected. The sweep that clears a subtree is immediately followed by the bind
// that re-establishes it, and with the claim gone that bind allocates this
// tracker a scratch slot of its own instead of reusing the plan's local.
func (l *lowerer) releasePlanOwnsIslandSliceToken(path string) bool {
	if l == nil {
		return false
	}
	tokenLocal, ok := l.islandSliceOwnerTokens[path]
	if !ok || !l.canonicalRelease.ownsTokenLocal(tokenLocal) {
		return false
	}
	delete(l.islandSliceOwnerTokens, path)
	return true
}

func (l *lowerer) clearIslandSliceLocalTree(
	prefix string,
	pos frontend.Position,
) {
	l.clearIslandSliceLocalTreeExcept(prefix, nil, pos)
}

func (l *lowerer) clearIslandSliceLocalTreeExcept(
	prefix string,
	retained map[string]bool,
	pos frontend.Position,
) {
	paths := make([]string, 0, len(l.islandSliceOwnerTokens))
	for path := range l.islandSliceOwnerTokens {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	for _, path := range paths {
		tokenLocal := l.islandSliceOwnerTokens[path]
		if retained[path] || (path != prefix && !strings.HasPrefix(path, prefix+".")) {
			continue
		}
		// Reachable as soon as a release binding is anchored at a dotted path:
		// the allocation is born into `agg.field`, and the very statement that
		// binds `agg` then sweeps its whole subtree.
		if l.releasePlanOwnsIslandSliceToken(path) {
			continue
		}
		l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: 0, Pos: pos})
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: tokenLocal, Pos: pos})
	}
	for path := range l.islandSliceLocals {
		if !retained[path] && (path == prefix || strings.HasPrefix(path, prefix+".")) {
			delete(l.islandSliceLocals, path)
		}
	}
}

func (l *lowerer) bindIslandSliceLocalTree(
	path string,
	typeName string,
	expr frontend.Expr,
) error {
	info, ok := l.types[typeName]
	if !ok || info == nil {
		return nil
	}
	switch e := expr.(type) {
	case *frontend.MatchExpr:
		if e.ResultLocal != "" {
			return l.copyIslandSliceLocalTree(path, e.ResultLocal, expr.Pos())
		}
	case *frontend.CatchExpr:
		if e.ResultLocal != "" {
			return l.copyIslandSliceLocalTree(path, e.ResultLocal, expr.Pos())
		}
	case *frontend.TryExpr:
		return l.bindIslandSliceLocalTree(path, typeName, e.X)
	case *frontend.AwaitExpr:
		return l.bindIslandSliceLocalTree(path, typeName, e.X)
	}
	if call, ok := expr.(*frontend.CallExpr); ok {
		handled, err := l.bindIslandSliceTreeFromCallSummary(path, typeName, call)
		if handled || err != nil {
			return err
		}
		if handled, err := l.bindThrowingClosureFrameCallTokensV12(
			path,
			typeName,
			call,
		); handled || err != nil {
			return err
		}
		if handled, err := l.bindAggregateCallLeafTokensV1(path, call); handled || err != nil {
			return err
		}
		owners, _, handled := l.functionTypedBorrowedSliceOwnerCandidates(call)
		if handled {
			if len(owners) > 1 {
				return fmt.Errorf(
					("%s: function-valued borrowed return has multiple possible " +
						"island owners; use a direct call with return provenance " +
						"or copy the result"),
					frontend.FormatPos(call.At),
				)
			}
			if len(owners) == 1 {
				for _, leaf := range islandSliceLeafPaths(
					typeName,
					l.types,
					"",
					map[string]bool{},
				) {
					dstPath := joinIslandSlicePath(path, leaf)
					l.islandSliceLocals[dstPath] =
						l.canonicalIslandLocalName(owners[0])
					if err := l.bindIslandSliceOwnerToken(dstPath, call); err != nil {
						return err
					}
				}
			}
			return nil
		}
	}
	if sourcePath, ok := islandLocalPath(expr); ok && info.Kind != semantics.TypeSlice {
		if info.Kind == semantics.TypeOptional &&
			!l.hasIslandSliceLocalTree(sourcePath+".$elem") {
			return l.bindIslandSliceLocalTree(path+".$elem", info.ElemType, expr)
		}
		return l.copyIslandSliceLocalTree(path, sourcePath, expr.Pos())
	}
	switch info.Kind {
	case semantics.TypeSlice:
		if owner := l.islandSliceOwnerForExpr(expr); owner != "" {
			l.islandSliceLocals[path] = l.canonicalIslandLocalName(owner)
		}
		return l.bindIslandSliceOwnerToken(path, expr)
	case semantics.TypeStruct:
		values := structFieldExprs(expr, info)
		for _, field := range info.Fields {
			value := values[field.Name]
			if value == nil {
				continue
			}
			if err := l.bindIslandSliceLocalTree(
				path+"."+field.Name,
				field.TypeName,
				value,
			); err != nil {
				return err
			}
		}
	case semantics.TypeEnum:
		call, ok := expr.(*frontend.CallExpr)
		if !ok {
			return nil
		}
		enumType, enumCase, ok := l.resolveEnumCaseConstructor(call)
		if !ok || enumType != typeName {
			return nil
		}
		for i, value := range call.Args {
			if i >= len(enumCase.PayloadTypes) {
				break
			}
			payloadPath := fmt.Sprintf(
				"%s.$case%d.payload%d",
				path,
				enumCase.Ordinal,
				i,
			)
			if err := l.bindIslandSliceLocalTree(
				payloadPath,
				enumCase.PayloadTypes[i],
				value,
			); err != nil {
				return err
			}
		}
	case semantics.TypeOptional:
		return l.bindIslandSliceLocalTree(
			path+".$elem",
			info.ElemType,
			expr,
		)
	}
	return nil
}

func (l *lowerer) bindIslandSliceTreeFromCallSummary(
	dst string,
	typeName string,
	call *frontend.CallExpr,
) (bool, error) {
	if call == nil {
		return false, nil
	}
	if local, ok := l.locals[call.Name]; ok && local.FunctionTypeValue {
		return false, nil
	}
	if global, ok := l.globals[call.Name]; ok && global.FunctionTypeValue {
		return false, nil
	}
	name := call.Name
	if target, ok := semantics.ResolveBuiltinAlias(name); ok {
		name = target
	}
	resolved, ok := resolvedCallableFunctionName(name, l.funcs)
	if !ok {
		return false, nil
	}
	sig := l.funcs[resolved]
	if sig.ReturnType != typeName || sig.ReturnOwnership != "borrow" {
		return false, nil
	}
	if l.explicitMemoryRuntimeV2 && semantics.ManagedBackingBorrowedElement(sig, l.types) {
		l.clearIslandSliceLocalTree(dst, call.At)
		return true, nil
	}
	if len(sig.ReturnOwnerSummary) > 0 {
		l.clearIslandSliceLocalTree(dst, call.At)
		leaves := make([]string, 0, len(sig.ReturnOwnerSummary))
		for leaf := range sig.ReturnOwnerSummary {
			leaves = append(leaves, leaf)
		}
		sort.Strings(leaves)
		for _, leaf := range leaves {
			provenances := sig.ReturnOwnerSummary[leaf]
			if len(provenances) != 1 {
				return true, conditionalBorrowedReturnOwnerTokenABIError(call.At, leaf)
			}
			provenance := provenances[0]
			if provenance.ParamIndex == semantics.SummaryParamNone {
				continue
			}
			if provenance.ParamIndex < 0 || provenance.ParamIndex >= len(call.Args) {
				return true, conditionalBorrowedReturnOwnerTokenABIError(call.At, leaf)
			}
			arg := call.Args[provenance.ParamIndex]
			dstPath := joinIslandSlicePath(dst, leaf)
			guards, err := l.islandSliceResultLeafGuards(dst, typeName, leaf, call.At)
			if err != nil {
				return true, err
			}
			sourcePath := ""
			if root, ok := islandLocalPath(arg); ok {
				sourcePath = joinIslandSlicePath(root, provenance.ParamPath)
			}
			if sourcePath != "" {
				if owner := l.islandSliceLocals[sourcePath]; owner != "" {
					l.islandSliceLocals[dstPath] = owner
				}
				if !l.trackIslandSliceOwners {
					continue
				}
				sourceToken, found := l.islandSliceOwnerTokens[sourcePath]
				if !found {
					sourceToken, found = l.erasedClosureBorrowTokenV10(sourcePath)
				}
				if !found {
					// A slice borrowed from an Island parameter inherits the
					// capability itself, not an allocation-token sidecar.
					base, slots, kind, stored := l.islandSliceLocalStorage(sourcePath)
					if stored && kind == "island" && slots == 1 {
						sourceToken, found = base, true
						l.islandSliceLocals[dstPath] = l.canonicalIslandLocalName(sourcePath)
					}
					if l.explicitMemoryRuntimeV2 && stored && slots == 2 && kind == typeName && leaf == "" {
						if _, managed := semantics.CollectionRecordWidth(kind, l.types); managed {
							// A borrowed heap backing needs only its header. Its caller retains
							// the release token, and the records contain no Island leaves.
							continue
						}
					}
				}
				if !found {
					return true, fmt.Errorf(
						"%s: missing borrowed owner token for '%s'",
						frontend.FormatPos(call.At),
						sourcePath,
					)
				}
				destToken := l.ensureIslandSliceOwnerToken(dstPath, call.At)
				skipLabel := l.emitIslandSliceOwnerGuards(guards, call.At)
				l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: sourceToken, Pos: call.At})
				l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: destToken, Pos: call.At})
				l.emitIslandSliceOwnerGuardEnd(skipLabel, call.At)
				continue
			}
			if provenance.ParamPath != "" {
				return true, conditionalBorrowedReturnOwnerTokenABIError(call.At, leaf)
			}
			if owner := l.islandSliceOwnerForExpr(arg); owner != "" {
				l.islandSliceLocals[dstPath] = l.canonicalIslandLocalName(owner)
			}
			skipLabel := l.emitIslandSliceOwnerGuards(guards, call.At)
			if err := l.bindIslandSliceOwnerToken(dstPath, arg); err != nil {
				return true, err
			}
			l.emitIslandSliceOwnerGuardEnd(skipLabel, call.At)
		}
		return true, nil
	}
	summary := make(semantics.ReturnRegionSummary, len(sig.ReturnRegionSummary)+1)
	for leaf, paramIndex := range sig.ReturnRegionSummary {
		summary[leaf] = paramIndex
	}
	if len(summary) == 0 && sig.ReturnRegionParam >= 0 {
		summary[""] = sig.ReturnRegionParam
	}
	if len(summary) == 0 {
		return false, nil
	}
	l.clearIslandSliceLocalTree(dst, call.At)
	leaves := make([]string, 0, len(summary))
	for leaf := range summary {
		leaves = append(leaves, leaf)
	}
	sort.Strings(leaves)
	for _, leaf := range leaves {
		paramIndex := summary[leaf]
		if paramIndex < 0 || paramIndex >= len(call.Args) {
			continue
		}
		dstLeaves := []string{leaf}
		if leaf == "" {
			dstLeaves = islandSliceLeafPaths(typeName, l.types, "", map[string]bool{})
			if len(dstLeaves) == 0 {
				dstLeaves = []string{""}
			}
		}
		for _, dstLeaf := range dstLeaves {
			dstPath := joinIslandSlicePath(dst, dstLeaf)
			sourcePath, exact := "", false
			if paramIndex < len(sig.ParamTypes) {
				sourcePath, exact = l.islandSliceSummarySourcePath(
					call.Args[paramIndex],
					sig.ParamTypes[paramIndex],
					dstLeaf,
				)
			}
			if exact {
				if owner := l.islandSliceLocals[sourcePath]; owner != "" {
					l.islandSliceLocals[dstPath] = owner
				}
				if !l.trackIslandSliceOwners {
					continue
				}
				destToken := l.ensureIslandSliceOwnerToken(dstPath, call.At)
				sourceToken, found := l.islandSliceOwnerTokens[sourcePath]
				if !found {
					return true, fmt.Errorf(
						"%s: missing borrowed aggregate owner token for '%s'",
						frontend.FormatPos(call.At),
						sourcePath,
					)
				}
				l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: sourceToken, Pos: call.At})
				l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: destToken, Pos: call.At})
				continue
			}
			owner := l.islandSliceOwnerForExpr(call.Args[paramIndex])
			if owner != "" {
				l.islandSliceLocals[dstPath] = l.canonicalIslandLocalName(owner)
			}
			if err := l.bindIslandSliceOwnerToken(dstPath, call.Args[paramIndex]); err != nil {
				return true, err
			}
		}
	}
	return true, nil
}

func conditionalBorrowedReturnOwnerTokenABIError(
	pos frontend.Position,
	leaf string,
) error {
	return fmt.Errorf(
		("%s: conditional borrowed return owner requires runtime owner-token " +
			"ABI for result leaf '%s'"),
		frontend.FormatPos(pos),
		leaf,
	)
}

type islandSliceOwnerGuard struct {
	local    int
	expected int32
}

func (l *lowerer) islandSliceResultLeafGuards(
	root string,
	typeName string,
	leaf string,
	pos frontend.Position,
) ([]islandSliceOwnerGuard, error) {
	base, _, storageType, ok := l.islandSliceLocalStorage(root)
	if !ok || storageType != typeName {
		return nil, fmt.Errorf(
			"%s: cannot resolve borrowed result storage for '%s'",
			frontend.FormatPos(pos),
			root,
		)
	}
	if leaf == "" {
		return nil, nil
	}
	parts := strings.Split(leaf, ".")
	guards := []islandSliceOwnerGuard{}
	for index := 0; index < len(parts); index++ {
		info, found := l.types[typeName]
		if !found || info == nil {
			return nil, conditionalBorrowedReturnOwnerTokenABIError(pos, leaf)
		}
		switch info.Kind {
		case semantics.TypeStruct:
			field, found := info.FieldMap[parts[index]]
			if !found {
				return nil, conditionalBorrowedReturnOwnerTokenABIError(pos, leaf)
			}
			base += field.Offset
			typeName = field.TypeName
		case semantics.TypeOptional:
			if parts[index] != "$elem" || info.SlotCount < 1 {
				return nil, conditionalBorrowedReturnOwnerTokenABIError(pos, leaf)
			}
			guards = append(guards, islandSliceOwnerGuard{
				local:    base + info.SlotCount - 1,
				expected: 1,
			})
			typeName = info.ElemType
		case semantics.TypeEnum:
			if index+1 >= len(parts) {
				return nil, conditionalBorrowedReturnOwnerTokenABIError(pos, leaf)
			}
			var ordinal int
			var payload int
			if _, err := fmt.Sscanf(parts[index], "$case%d", &ordinal); err != nil {
				return nil, conditionalBorrowedReturnOwnerTokenABIError(pos, leaf)
			}
			if _, err := fmt.Sscanf(parts[index+1], "payload%d", &payload); err != nil {
				return nil, conditionalBorrowedReturnOwnerTokenABIError(pos, leaf)
			}
			if ordinal < 0 || ordinal >= len(info.EnumCases) {
				return nil, conditionalBorrowedReturnOwnerTokenABIError(pos, leaf)
			}
			enumCase := info.EnumCases[ordinal]
			if payload < 0 || payload >= len(enumCase.PayloadTypes) {
				return nil, conditionalBorrowedReturnOwnerTokenABIError(pos, leaf)
			}
			guards = append(guards, islandSliceOwnerGuard{
				local:    base,
				expected: int32(ordinal),
			})
			base++
			for slot := 0; slot < payload; slot++ {
				base += enumCase.PayloadSlots[slot]
			}
			typeName = enumCase.PayloadTypes[payload]
			index++
		default:
			return nil, conditionalBorrowedReturnOwnerTokenABIError(pos, leaf)
		}
	}
	return guards, nil
}

func (l *lowerer) emitIslandSliceOwnerGuards(
	guards []islandSliceOwnerGuard,
	pos frontend.Position,
) int {
	if len(guards) == 0 {
		return -1
	}
	skipLabel := l.newLabel()
	for _, guard := range guards {
		l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: guard.local, Pos: pos})
		l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: guard.expected, Pos: pos})
		l.emit(ir.IRInstr{Kind: ir.IRCmpEqI32, Pos: pos})
		l.emit(ir.IRInstr{Kind: ir.IRJmpIfZero, Label: skipLabel, Pos: pos})
	}
	return skipLabel
}

func (l *lowerer) emitIslandSliceOwnerGuardEnd(
	skipLabel int,
	pos frontend.Position,
) {
	if skipLabel >= 0 {
		l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: skipLabel, Pos: pos})
	}
}

func (l *lowerer) islandSliceSummarySourcePath(
	expr frontend.Expr,
	typeName string,
	returnLeaf string,
) (string, bool) {
	root, ok := islandLocalPath(expr)
	if !ok {
		return "", false
	}
	leaves := islandSliceLeafPaths(typeName, l.types, "", map[string]bool{})
	if len(leaves) == 0 {
		return "", false
	}
	sourceLeaf := ""
	matched := false
	for _, leaf := range leaves {
		if leaf == returnLeaf {
			sourceLeaf = leaf
			matched = true
			break
		}
	}
	if !matched && len(leaves) == 1 {
		sourceLeaf = leaves[0]
		matched = true
	}
	if !matched {
		return "", false
	}
	return joinIslandSlicePath(root, sourceLeaf), true
}

func islandSliceLeafPaths(
	typeName string,
	types map[string]*semantics.TypeInfo,
	prefix string,
	visiting map[string]bool,
) []string {
	info, ok := types[typeName]
	if !ok || info == nil || visiting[typeName] {
		return nil
	}
	visiting[typeName] = true
	defer delete(visiting, typeName)
	switch info.Kind {
	case semantics.TypeSlice:
		return []string{prefix}
	case semantics.TypeStruct:
		paths := []string{}
		for _, field := range info.Fields {
			paths = append(
				paths,
				islandSliceLeafPaths(
					field.TypeName,
					types,
					joinIslandSlicePath(prefix, field.Name),
					visiting,
				)...,
			)
		}
		return paths
	case semantics.TypeEnum:
		paths := []string{}
		for _, enumCase := range info.EnumCases {
			for index, payloadType := range enumCase.PayloadTypes {
				leaf := fmt.Sprintf("$case%d.payload%d", enumCase.Ordinal, index)
				paths = append(
					paths,
					islandSliceLeafPaths(
						payloadType,
						types,
						joinIslandSlicePath(prefix, leaf),
						visiting,
					)...,
				)
			}
		}
		return paths
	case semantics.TypeOptional:
		return islandSliceLeafPaths(
			info.ElemType,
			types,
			joinIslandSlicePath(prefix, "$elem"),
			visiting,
		)
	default:
		return nil
	}
}

func joinIslandSlicePath(prefix string, leaf string) string {
	if prefix == "" {
		return leaf
	}
	if leaf == "" {
		return prefix
	}
	return prefix + "." + leaf
}

func structFieldExprs(
	expr frontend.Expr,
	info *semantics.TypeInfo,
) map[string]frontend.Expr {
	values := map[string]frontend.Expr{}
	switch e := expr.(type) {
	case *frontend.StructLitExpr:
		for _, field := range e.Fields {
			values[field.Name] = field.Value
		}
	case *frontend.CallExpr:
		for i, value := range e.Args {
			if i < len(e.ArgLabels) && e.ArgLabels[i] != "" {
				values[e.ArgLabels[i]] = value
				continue
			}
			if i < len(info.Fields) {
				values[info.Fields[i].Name] = value
			}
		}
	}
	return values
}

func (l *lowerer) copyIslandSliceLocalTree(
	dst string,
	src string,
	pos frontend.Position,
) error {
	paths := make([]string, 0, len(l.islandSliceLocals))
	seen := make(map[string]bool)
	for path := range l.islandSliceLocals {
		if path == src || strings.HasPrefix(path, src+".") {
			paths = append(paths, path)
			seen[path] = true
		}
	}
	// Allocation metadata has no island owner. Copy its leaves independently
	// of the island provenance map when the physical token ABI is enabled.
	if l.physicalOwnerTokenEnabled {
		for path := range l.islandSliceOwnerTokens {
			if !seen[path] && (path == src || strings.HasPrefix(path, src+".")) {
				paths = append(paths, path)
			}
		}
	}
	sort.Strings(paths)
	for _, path := range paths {
		dstPath := dst + strings.TrimPrefix(path, src)
		if owner, found := l.islandSliceLocals[path]; found {
			l.islandSliceLocals[dstPath] = owner
		}
		sourceToken, ok := l.islandSliceOwnerTokens[path]
		if !ok || !l.trackIslandSliceOwners {
			continue
		}
		destToken := l.ensureIslandSliceOwnerToken(dstPath, pos)
		l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: sourceToken, Pos: pos})
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: destToken, Pos: pos})
	}
	return nil
}

func (l *lowerer) bindPatternIslandSliceLocalTrees(
	pattern frontend.Expr,
	fallbackName string,
	scrutineePath string,
	scrutType string,
	pos frontend.Position,
) error {
	info, ok := l.types[scrutType]
	if !ok || info == nil || scrutineePath == "" {
		return nil
	}
	if pattern == nil {
		if fallbackName == "" || info.Kind != semantics.TypeOptional {
			return nil
		}
		return l.copyFirstIslandSliceLocalTree(
			fallbackName,
			[]string{scrutineePath + ".value", scrutineePath + ".$elem"},
			pos,
		)
	}
	switch p := pattern.(type) {
	case *frontend.SomePatternExpr:
		if info.Kind == semantics.TypeOptional {
			return l.copyFirstIslandSliceLocalTree(
				p.Name,
				[]string{scrutineePath + ".value", scrutineePath + ".$elem"},
				pos,
			)
		}
	case *frontend.EnumCasePatternExpr:
		if info.Kind != semantics.TypeEnum {
			return nil
		}
		ordinal := int(p.EnumOrdinal)
		if ordinal < 0 || ordinal >= len(info.EnumCases) {
			return fmt.Errorf(
				"%s: enum pattern ordinal %d is outside '%s'",
				frontend.FormatPos(pos),
				ordinal,
				scrutType,
			)
		}
		for index, binding := range p.Bindings {
			if index >= len(info.EnumCases[ordinal].PayloadTypes) {
				break
			}
			synthetic := fmt.Sprintf(
				"%s.$case%d.payload%d",
				scrutineePath,
				ordinal,
				index,
			)
			releasePath := fmt.Sprintf(
				"%s.%s.%d",
				scrutineePath,
				info.EnumCases[ordinal].Name,
				index,
			)
			if err := l.copyFirstIslandSliceLocalTree(
				binding,
				[]string{releasePath, synthetic},
				pos,
			); err != nil {
				return err
			}
		}
	}
	return nil
}

func (l *lowerer) copyFirstIslandSliceLocalTree(
	dst string,
	sources []string,
	pos frontend.Position,
) error {
	for _, source := range sources {
		if !l.hasIslandSliceLocalTree(source) {
			continue
		}
		return l.copyIslandSliceLocalTree(dst, source, pos)
	}
	return nil
}

func (l *lowerer) ensureIslandSliceOwnerToken(
	path string,
	pos frontend.Position,
) int {
	if !l.trackIslandSliceOwners {
		return -1
	}
	if tokenLocal, ok := l.islandSliceOwnerTokens[path]; ok {
		return tokenLocal
	}
	tokenLocal := l.allocScratchSlots(1)
	l.islandSliceOwnerTokens[path] = tokenLocal
	l.islandSliceTokenInits = append(
		l.islandSliceTokenInits,
		ir.IRInstr{Kind: ir.IRConstI32, Imm: 0, Pos: pos},
		ir.IRInstr{Kind: ir.IRStoreLocal, Local: tokenLocal, Pos: pos},
	)
	return tokenLocal
}

func (l *lowerer) bindIslandSliceOwnerToken(
	path string,
	expr frontend.Expr,
) error {
	if !l.trackIslandSliceOwners {
		return nil
	}
	pos := expr.Pos()
	tokenLocal := l.ensureIslandSliceOwnerToken(path, pos)
	if sourceToken, ok := l.islandSliceOwnerTokenForExpr(expr); ok {
		l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: sourceToken, Pos: pos})
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: tokenLocal, Pos: pos})
		return nil
	}
	owner := l.islandSliceOwnerForExpr(expr)
	if owner == "" || owner == ambiguousIslandSliceOwner {
		l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: 0, Pos: pos})
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: tokenLocal, Pos: pos})
		return nil
	}
	owner = l.canonicalIslandLocalName(owner)
	base, slots, typeName, ok := l.islandSliceLocalStorage(owner)
	if !ok || slots != 1 || typeName != "island" {
		return fmt.Errorf(
			"%s: cannot bind runtime island owner token for slice '%s' from '%s'",
			frontend.FormatPos(pos),
			path,
			owner,
		)
	}
	l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: base, Pos: pos})
	l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: tokenLocal, Pos: pos})
	return nil
}
