package lower

import (
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"

	"tetra_language/compiler/internal/allocplan"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/runtimeabi"
	"tetra_language/compiler/internal/semantics"
)

type canonicalReleaseProgram struct {
	functions       map[string]*canonicalReleaseFunction
	legacyFunctions map[string]bool
}

type canonicalReleaseFunction struct {
	name                       string
	bindings                   map[string]canonicalReleaseBinding
	expected                   map[string]allocplan.ReleasePlanV1
	operations                 map[string]plir.Operation
	produceBySource            map[string][]allocplan.ReleasePlanV1
	consumeBySource            map[string][]allocplan.ReleasePlanV1
	dropBySource               map[string][]allocplan.ReleasePlanV1
	transferBySource           map[string][]allocplan.ReleasePlanV1
	cleanupBySource            map[string][]allocplan.ReleasePlanV1
	conditionalCleanupByPlanV1 map[string]conditionalDeferredCleanupPlanV1
	conditionalDeferSourcesV1  map[string]semantics.ConditionalDeferredOwnedSliceV1
	tokenLocals                map[string]int
	dropStateLocals            map[string]int
	types                      map[string]*semantics.TypeInfo
	sourceCheckedProgramV1     *semantics.CheckedProgram
	optionalSourceFunctionV19  *semantics.CheckedFunc
	optionalSourceIndexedV19   bool
	conditionalSourceContextV1 *plir.ConditionalDeferredSourceContextV1
	descriptors                map[string]releasecontract.ReleaseDescriptorV1
	aliases                    map[string]string
	aliasLeaves                map[string]string
	consumeLeafByPlan          map[string]string
	leafPlanSites              map[int]canonicalReleaseLeafPlanSiteV1
	guardedCallTransports      map[int]ir.IRGuardedConsumeTransportV2
	guardedParamClosedBody     bool
	guardedView                *guardedConsumedViewShapeV2
	guardedViewV3              *guardedConsumedViewShapeV3
	loopCurrentOwnerV1         *allocplan.LoopCurrentOwnerPhiPlanV1
	loopCurrentSourceV1        semantics.LoopCurrentOwnerCandidateV1
	loopCurrentReleaseABIV1    string
	asyncFramesBySource        map[string]plir.AsyncSuspendPointV1
	closedRawLifecycle         bool
	sourceBody                 []frontend.Stmt
	deferredReleaseReplayV2    bool
	sendTypedIRProofsV2        map[string]sendTypedIRProofV2
	optionalRootSlotsV2        map[string]optionalRootSlotSiteV2
	globalOwnedImageStringsV12 map[string]globalOwnedImageStringSiteV12
	globalOwnedImageRootsV12   map[string]bool
	heapEnumReturnChainsV12    map[string]heapEnumReturnChainProofV12

	collectionNestedSitesV7  map[int]collectionNestedSiteV7
	collectionFieldLayoutsV1 map[string]semantics.CollectionElementLayoutV1
	collectionEnumSitesV7    map[int]collectionEnumSiteV7
	collectionEnumBirthsV7   map[string]collectionEnumBirthProofV7

	heapEnumReplacementsV10c map[string]heapEnumReplacementProofV10c

	reinitAfterMoveSitesV16 map[string]reinitAfterMoveSiteV16
}

type canonicalReleaseStorage uint8

const (
	canonicalReleaseStorageIsland canonicalReleaseStorage = iota + 1
	canonicalReleaseStorageAllocation
	canonicalReleaseStorageRawAllocator
	canonicalReleaseStorageRawAllocation
	canonicalReleaseStorageRawFreeResult
)

type canonicalReleaseBinding struct {
	binding               releasecontract.ReleaseBindingV1
	localName             string
	local                 int
	slots                 int
	entry                 bool
	storage               canonicalReleaseStorage
	tokenValueID          string
	leaves                []canonicalReleaseLeaf
	composite             bool
	islandGuards          []canonicalReleaseLeafGuard
	islandRootTypeName    string
	islandInactiveOrdinal int32
	hasIslandInactiveCase bool
	heapResultGuards      []canonicalReleaseLeafGuard
	heapResultRoot        int
	heapResultSource      string
	guardedParam          *canonicalGuardedParamEntryV2
	guardedRootLocal      int
	guardedIRGuards       []ir.IRIslandResultGuardV2
}

type canonicalAssignmentRelease struct {
	dropRef                    ir.IRReleasePlanRefV1
	transferRef                ir.IRReleasePlanRefV1
	produceRef                 ir.IRReleasePlanRefV1
	dropTokenLocal             int
	transferTokenLocal         int
	produceTokenLocal          int
	bindingLocal               int
	collectionOverwriteDropsV9 bool
	closureOverwriteDropsV10   bool
	// reinitAfterMoveV16 marks a checked reinit of a consumed target: the
	// assignment moves the source token and releases no old owner.
	reinitAfterMoveV16 bool
}

func (f *canonicalReleaseFunction) shiftValueLocalsForCallABIV3(
	logicalParamSlots int,
	totalHidden int,
	sourceShift int,
) {
	if f == nil || totalHidden <= 0 && sourceShift <= 0 {
		return
	}
	for id, binding := range f.bindings {
		if binding.local < 0 {
			continue
		}
		if binding.local < logicalParamSlots {
			binding.local += sourceShift
		} else {
			binding.local += totalHidden
		}
		f.bindings[id] = binding
	}
}

func canonicalReleaseStorageForDescriptor(
	descriptor releasecontract.ReleaseDescriptorV1,
) (canonicalReleaseStorage, bool) {
	if len(descriptor.Children) != 0 || len(descriptor.Guards) != 0 {
		return 0, false
	}
	switch {
	case descriptor.Layout.Kind == releasecontract.ReleaseLayoutIsland &&
		descriptor.OwnershipClass == releasecontract.ReleaseSemanticOwned &&
		descriptor.Action.Kind == releasecontract.ReleaseActionIsland:
		return canonicalReleaseStorageIsland, true
	case descriptor.Layout.Kind == releasecontract.ReleaseLayoutAllocation &&
		descriptor.OwnershipClass == releasecontract.ReleaseSemanticOwned &&
		descriptor.Action.Kind == releasecontract.ReleaseActionAllocation:
		return canonicalReleaseStorageAllocation, true
	case descriptor.Layout.Kind == releasecontract.ReleaseLayoutRuntime &&
		descriptor.OwnershipClass == releasecontract.ReleaseRuntimeOwned &&
		descriptor.Action.Kind == releasecontract.ReleaseActionRuntimeBuiltin &&
		descriptor.Action.RuntimeActionID == "raw.Allocator.zeroize.v1":
		return canonicalReleaseStorageRawAllocator, true
	case descriptor.Layout.Kind == releasecontract.ReleaseLayoutRuntime &&
		descriptor.OwnershipClass == releasecontract.ReleaseRuntimeOwned &&
		descriptor.Action.Kind == releasecontract.ReleaseActionRuntimeBuiltin &&
		descriptor.Action.RuntimeActionID == "raw.Allocation.drop.v1":
		return canonicalReleaseStorageRawAllocation, true
	default:
		return 0, false
	}
}

func canonicalOwnedSliceType(typeName string) bool {
	return strings.HasPrefix(typeName, "[]")
}

// canonicalOwnedAllocationStorageType names the two-slot values an allocation
// token can own. A String has a slice's layout; it owns its bytes only when its
// binding says so, so it stays out of the legacy boundary owner types.
func canonicalOwnedAllocationStorageType(typeName string) bool {
	return canonicalOwnedSliceType(typeName) || typeName == "str"
}

func buildCanonicalReleaseProgram(
	checked *semantics.CheckedProgram,
	prog *plir.Program,
	plan *allocplan.Plan,
) (*canonicalReleaseProgram, error) {
	return buildCanonicalReleaseProgramWithOptions(checked, prog, plan, false)
}

func buildCanonicalReleaseProgramWithOptions(
	checked *semantics.CheckedProgram,
	prog *plir.Program,
	plan *allocplan.Plan,
	allowIsolatedLegacy bool,
) (*canonicalReleaseProgram, error) {
	result := &canonicalReleaseProgram{
		functions:       make(map[string]*canonicalReleaseFunction, len(checked.Funcs)),
		legacyFunctions: make(map[string]bool),
	}
	collectionFieldLayouts, err := plir.CheckedCollectionFieldCleanupLayoutsV1(checked, prog)
	if err != nil {
		return nil, err
	}
	checkedByName := make(map[string]semantics.CheckedFunc, len(checked.Funcs))
	for _, fn := range checked.Funcs {
		checkedByName[fn.Name] = fn
	}
	plirByName := make(map[string]plir.Function, len(prog.Funcs))
	for _, fn := range prog.Funcs {
		if _, duplicate := plirByName[fn.Name]; duplicate {
			return nil, fmt.Errorf("lower: duplicate PLIR function %q", fn.Name)
		}
		plirByName[fn.Name] = fn
	}
	plansByName := make(map[string]allocplan.FunctionPlan, len(plan.Functions))
	for _, fn := range plan.Functions {
		if _, duplicate := plansByName[fn.Name]; duplicate {
			return nil, fmt.Errorf("lower: duplicate allocation plan function %q", fn.Name)
		}
		plansByName[fn.Name] = fn
		if _, exists := plirByName[fn.Name]; !exists && fn.ReleaseUnsupported != nil {
			return nil, fmt.Errorf(
				"lower: %s release lifecycle marker exists only in allocation plan",
				fn.Name,
			)
		}
	}
	for _, fn := range prog.Funcs {
		planned := plansByName[fn.Name]
		if !releaseUnsupportedMarkersEqual(
			fn.ReleaseUnsupported,
			planned.ReleaseUnsupported,
		) {
			return nil, fmt.Errorf(
				"lower: %s PLIR/allocation-plan release lifecycle marker mismatch",
				fn.Name,
			)
		}
		if fn.ReleaseUnsupported == nil {
			continue
		}
		if err := plir.ValidateReleaseLifecycleUnsupportedV1(
			fn.ReleaseUnsupported,
		); err != nil {
			return nil, fmt.Errorf(
				"lower: %s invalid release lifecycle marker: %w",
				fn.Name,
				err,
			)
		}
		checkedFn, exists := checkedByName[fn.Name]
		if allowIsolatedLegacy && exists &&
			isolatedLegacyReleaseFunctionAllowed(
				checkedFn,
				fn,
				fn.ReleaseUnsupported,
				checked.FuncSigs,
			) {
			result.legacyFunctions[fn.Name] = true
			continue
		}
		return nil, canonicalReleaseUnsupported(
			fn.Name,
			fn.ReleaseUnsupported.Reason,
		)
	}
	if allowIsolatedLegacy {
		for _, fn := range checked.Funcs {
			if result.legacyFunctions[fn.Name] || fn.Decl == nil ||
				!releaseStmtsContainScopedIsland(fn.Decl.Body) {
				continue
			}
			plirFn, ok := plirByName[fn.Name]
			if ok && isolatedLegacyReleaseFunctionAllowed(
				fn,
				plirFn,
				nil,
				checked.FuncSigs,
			) {
				result.legacyFunctions[fn.Name] = true
			}
		}
		if err := validateIsolatedLegacyReleaseBoundaries(
			prog,
			result.legacyFunctions,
			checked.FuncSigs,
		); err != nil {
			return nil, err
		}
	}
	programDescriptors := make(
		map[string]releasecontract.ReleaseDescriptorV1,
		len(plan.ReleaseDescriptorPool.Descriptors),
	)
	for _, descriptor := range plan.ReleaseDescriptorPool.Descriptors {
		programDescriptors[descriptor.ID] = descriptor
	}
	usedDescriptors := map[string]bool{}
	for _, fn := range prog.Funcs {
		for _, binding := range fn.ReleaseBindings {
			usedDescriptors[binding.DescriptorID] = true
		}
	}
	for _, descriptor := range plan.ReleaseDescriptorPool.Descriptors {
		if !usedDescriptors[descriptor.ID] && canonicalUnusedCompositeDescriptorV1(
			descriptor.ID, programDescriptors, map[string]bool{},
		) {
			continue
		}
		if !canonicalReleaseDescriptorSupported(
			descriptor.ID,
			programDescriptors,
			map[string]bool{},
		) {
			return nil, canonicalReleaseUnsupported(
				"program",
				"non-island release descriptor contract",
			)
		}
		if !descriptor.EarlyReleaseSafe &&
			!canonicalActorStateReleaseDescriptorSupportedV2(descriptor) {
			return nil, canonicalReleaseUnsupported(
				"program",
				"early-release-unsafe descriptor",
			)
		}
	}
	// One genuine same-call context serves all admitted conditional functions.
	var conditionalSourceContext *plir.ConditionalDeferredSourceContextV1
	for _, fn := range checked.Funcs {
		if !result.legacyFunctions[fn.Name] &&
			plir.CheckedFunctionHasConditionalDeferredOwnedSliceV1(fn) {
			var err error
			conditionalSourceContext, err = plir.NewConditionalDeferredSourceContextV1(checked)
			if err != nil {
				return nil, err
			}
			break
		}
	}
	for _, fn := range checked.Funcs {
		if result.legacyFunctions[fn.Name] {
			continue
		}
		plirFn, ok := plirByName[fn.Name]
		if !ok {
			return nil, fmt.Errorf(
				"lower: canonical release lowering missing PLIR function %q",
				fn.Name,
			)
		}
		planned, ok := plansByName[fn.Name]
		if !ok {
			planned = allocplan.FunctionPlan{Name: fn.Name}
		}
		releaseFn, err := buildCanonicalReleaseFunctionWithSourceV1(
			fn,
			plirFn,
			planned,
			plan,
			checked.Types,
			checked,
			conditionalSourceContext,
			prog,
		)
		if err != nil {
			return nil, err
		}
		releaseFn.collectionFieldLayoutsV1 = collectionFieldLayouts
		result.functions[fn.Name] = releaseFn
	}
	return result, nil
}

func isolatedLegacyReleaseFunctionAllowed(
	checked semantics.CheckedFunc,
	prog plir.Function,
	marker *plir.ReleaseUnsupportedV1,
	funcs map[string]semantics.FuncSig,
) bool {
	if checked.Async || marker != nil &&
		marker.Reason != plir.ReleaseLifecycleUnsupportedControlFlowReasonV1 {
		return false
	}
	sig, ok := funcs[checked.Name]
	if !ok || checked.Decl == nil ||
		!releaseStmtsContainScopedIsland(checked.Decl.Body) ||
		releaseSignatureTransfersOwner(sig) ||
		checkedFunctionHasLegacyHeapRelease(prog) ||
		checkedFunctionHasRawMemoryLifecycle(checked, prog) {
		return false
	}
	return true
}

func checkedFunctionHasLegacyHeapRelease(prog plir.Function) bool {
	for _, op := range prog.Ops {
		if op.Kind == plir.OpAllocIntent &&
			!strings.HasPrefix(op.Note, "island_make<") {
			return true
		}
		switch op.CallTarget {
		case "core.make_u8", "core.make_u16", "core.make_i32", "core.make_bool",
			"core.__alloc_bytes_internal":
			return true
		}
	}
	return false
}

func checkedFunctionHasRawMemoryLifecycle(
	checked semantics.CheckedFunc,
	prog plir.Function,
) bool {
	for _, local := range checked.Locals {
		if rawMemoryOwnerType(local.TypeName) {
			return true
		}
	}
	for _, binding := range prog.ReleaseBindings {
		if rawMemoryOwnerType(binding.TypeName) {
			return true
		}
	}
	for _, op := range prog.Ops {
		switch op.CallTarget {
		case "core.memrt_allocator", "core.allocate_raw", "core.borrow_raw", "core.free_raw":
			return true
		}
	}
	return false
}

func rawMemoryOwnerType(typeName string) bool {
	switch strings.TrimSpace(typeName) {
	case "raw.Allocator", "raw.Allocation", "raw.FreeResult":
		return true
	default:
		return false
	}
}

func releaseSignatureTransfersOwner(sig semantics.FuncSig) bool {
	for index, ownership := range sig.ParamOwnership {
		ownership = strings.ToLower(strings.TrimSpace(ownership))
		if ownership != "consume" && ownership != "inout" {
			continue
		}
		typeName := ""
		if index < len(sig.ParamTypes) {
			typeName = sig.ParamTypes[index]
		}
		hasDescriptor := index < len(sig.ParamReleaseDescriptors) &&
			sig.ParamReleaseDescriptors[index] != nil
		if hasDescriptor || releaseBoundaryOwnerType(typeName) {
			return true
		}
	}
	returnOwnership := strings.ToLower(strings.TrimSpace(sig.ReturnOwnership))
	if returnOwnership != "borrow" &&
		(sig.ReturnReleaseDescriptor != nil ||
			releaseBoundaryOwnerType(sig.ReturnType)) {
		return true
	}
	return sig.ThrowReleaseDescriptor != nil ||
		releaseBoundaryOwnerType(sig.ThrowsType)
}

func releaseBoundaryOwnerType(typeName string) bool {
	typeName = strings.TrimSpace(typeName)
	return typeName == "island" || canonicalOwnedSliceType(typeName) ||
		rawMemoryOwnerType(typeName)
}

func validateIsolatedLegacyReleaseBoundaries(
	prog *plir.Program,
	legacy map[string]bool,
	funcs map[string]semantics.FuncSig,
) error {
	for _, fn := range prog.Funcs {
		callerLegacy := legacy[fn.Name]
		for _, op := range fn.Ops {
			if op.Kind != plir.OpCall {
				continue
			}
			target, known := funcs[op.CallTarget]
			if !known {
				if callerLegacy && len(op.ReleaseUses) != 0 {
					return canonicalReleaseUnsupported(
						fn.Name,
						"isolated legacy release call boundary",
					)
				}
				continue
			}
			if callerLegacy == legacy[op.CallTarget] ||
				!releaseSignatureTransfersOwner(target) {
				continue
			}
			return canonicalReleaseUnsupported(
				fn.Name,
				"isolated legacy owner-transfer boundary",
			)
		}
	}
	return nil
}

func releaseStmtsContainScopedIsland(stmts []frontend.Stmt) bool {
	for _, stmt := range stmts {
		switch value := stmt.(type) {
		case *frontend.IslandStmt:
			return true
		case *frontend.IfStmt:
			if releaseStmtsContainScopedIsland(value.Then) ||
				releaseStmtsContainScopedIsland(value.Else) {
				return true
			}
		case *frontend.IfLetStmt:
			if releaseStmtsContainScopedIsland(value.Then) ||
				releaseStmtsContainScopedIsland(value.Else) {
				return true
			}
		case *frontend.WhileStmt:
			if releaseStmtsContainScopedIsland(value.Body) {
				return true
			}
		case *frontend.ForRangeStmt:
			if releaseStmtsContainScopedIsland(value.Body) {
				return true
			}
		case *frontend.MatchStmt:
			for _, matchCase := range value.Cases {
				if releaseStmtsContainScopedIsland(matchCase.Body) {
					return true
				}
			}
		case *frontend.UnsafeStmt:
			if releaseStmtsContainScopedIsland(value.Body) {
				return true
			}
		case *frontend.DeferStmt:
			if releaseStmtsContainScopedIsland(value.Body) {
				return true
			}
		}
	}
	return false
}

func canonicalReleaseDescriptorSupported(
	id string,
	descriptors map[string]releasecontract.ReleaseDescriptorV1,
	active map[string]bool,
) bool {
	descriptor, ok := descriptors[id]
	if !ok || active[id] {
		return false
	}
	if canonicalActorStateReleaseDescriptorSupportedV2(descriptor) {
		return true
	}
	if canonicalActorSendableReleaseDescriptorSupportedV1(descriptor) {
		return true
	}
	if _, leaf := canonicalReleaseStorageForDescriptor(descriptor); leaf {
		return true
	}
	if descriptor.Action.Kind != releasecontract.ReleaseActionChildren {
		return false
	}
	if descriptor.Layout.Kind == releasecontract.ReleaseLayoutEnum {
		if canonicalRawFreeResultDescriptorSupported(descriptor, descriptors) {
			return true
		}
		return canonicalGuardedSumReleaseDescriptorSupported(
			descriptor,
			releasecontract.ReleaseGuardEnumTagEq,
			descriptors,
			active,
		)
	}
	if descriptor.Layout.Kind == releasecontract.ReleaseLayoutOptional {
		return canonicalGuardedSumReleaseDescriptorSupported(
			descriptor,
			releasecontract.ReleaseGuardOptionalPresent,
			descriptors,
			active,
		)
	}
	if descriptor.Layout.Kind != releasecontract.ReleaseLayoutStruct {
		return false
	}
	for _, guard := range descriptor.Guards {
		if guard.Kind != releasecontract.ReleaseGuardDropFlagSet {
			return false
		}
	}
	active[id] = true
	defer delete(active, id)
	for _, child := range descriptor.Children {
		if child.Repeat != nil || child.TypeParamIndex != nil {
			return false
		}
		for _, guard := range child.Guards {
			if guard.Kind != releasecontract.ReleaseGuardDropFlagSet {
				return false
			}
		}
		if !canonicalReleaseDescriptorSupported(
			child.DescriptorID,
			descriptors,
			active,
		) {
			return false
		}
	}
	return len(descriptor.Children) != 0
}

func canonicalGuardedSumReleaseDescriptorSupported(
	descriptor releasecontract.ReleaseDescriptorV1,
	guardKind releasecontract.ReleaseGuardKind,
	descriptors map[string]releasecontract.ReleaseDescriptorV1,
	active map[string]bool,
) bool {
	if descriptor.OwnershipClass != releasecontract.ReleaseSemanticOwned ||
		len(descriptor.Guards) != 0 || len(descriptor.Children) == 0 {
		return false
	}
	active[descriptor.ID] = true
	defer delete(active, descriptor.ID)
	for _, child := range descriptor.Children {
		if child.Repeat != nil || child.TypeParamIndex != nil || len(child.Guards) != 1 ||
			child.Guards[0].Kind != guardKind {
			return false
		}
		guard := child.Guards[0]
		switch guardKind {
		case releasecontract.ReleaseGuardEnumTagEq:
			if guard.ValuePath != "tag" || guard.ExpectedOrdinal == nil ||
				*guard.ExpectedOrdinal < 0 || guard.FlagID != "" {
				return false
			}
		case releasecontract.ReleaseGuardOptionalPresent:
			if guard.ValuePath != "value" || guard.ExpectedOrdinal != nil ||
				guard.FlagID != "" {
				return false
			}
		default:
			return false
		}
		if !canonicalReleaseDescriptorSupported(
			child.DescriptorID,
			descriptors,
			active,
		) {
			return false
		}
	}
	return true
}

func canonicalActorStateReleaseDescriptorSupportedV2(
	descriptor releasecontract.ReleaseDescriptorV1,
) bool {
	return descriptor.OwnershipClass == releasecontract.ReleaseRuntimeOwned &&
		descriptor.Layout.Kind == releasecontract.ReleaseLayoutRuntime &&
		descriptor.Action.Kind == releasecontract.ReleaseActionRuntimeBuiltin &&
		descriptor.Action.RuntimeActionID == "actor.state.direct-drop.v1" &&
		len(descriptor.Children) == 0 && len(descriptor.Guards) == 0
}

func canonicalActorSendableReleaseDescriptorSupportedV1(
	descriptor releasecontract.ReleaseDescriptorV1,
) bool {
	return descriptor.OwnershipClass == releasecontract.ReleaseRuntimeOwned &&
		descriptor.Layout.Kind == releasecontract.ReleaseLayoutRuntime &&
		descriptor.Action.Kind == releasecontract.ReleaseActionRuntimeBuiltin &&
		descriptor.Action.RuntimeActionID == runtimeabi.ActorSendableDirectDropActionV1 &&
		descriptor.EarlyReleaseSafe && len(descriptor.Children) == 0 &&
		len(descriptor.Guards) == 0
}

func canonicalRawFreeResultDescriptorSupported(
	descriptor releasecontract.ReleaseDescriptorV1,
	descriptors map[string]releasecontract.ReleaseDescriptorV1,
) bool {
	if descriptor.OwnershipClass != releasecontract.ReleaseSemanticOwned ||
		len(descriptor.Guards) != 0 || len(descriptor.Children) != 1 {
		return false
	}
	child := descriptor.Children[0]
	if child.Path != "$case1.payload0" || child.DescriptorID == "" ||
		child.TypeParamIndex != nil || child.Repeat != nil || len(child.Guards) != 1 {
		return false
	}
	guard := child.Guards[0]
	if guard.ID != "raw.FreeResult.rejected" ||
		guard.Kind != releasecontract.ReleaseGuardEnumTagEq ||
		guard.ValuePath != "tag" || guard.ExpectedOrdinal == nil ||
		*guard.ExpectedOrdinal != 1 || guard.FlagID != "" {
		return false
	}
	leaf, ok := descriptors[child.DescriptorID]
	if !ok {
		return false
	}
	storage, supported := canonicalReleaseStorageForDescriptor(leaf)
	return supported && storage == canonicalReleaseStorageRawAllocation
}

func releaseUnsupportedMarkersEqual(
	left *plir.ReleaseUnsupportedV1,
	right *plir.ReleaseUnsupportedV1,
) bool {
	if left == nil || right == nil {
		return left == nil && right == nil
	}
	return left.Schema == right.Schema &&
		left.Reason == right.Reason &&
		left.FunctionID == right.FunctionID &&
		left.ContractDigest == right.ContractDigest &&
		left.Digest == right.Digest
}

// canonicalReleaseAggregateFieldStorage resolves a dotted release binding name
// to the storage the field occupies inside its aggregate local, presented as
// the LocalInfo the binding validation below expects.
//
// Only struct fields are walked, and only from a plain local root. An optional
// or enum payload path reaches storage whose liveness is conditional, so the
// straight-line release plan cannot prove a single birth and a single terminal
// for it; those keep the release quarantine instead of being resolved here.
// canonicalReleaseAdoptedAggregateBirthV1 recognises the one birth that does
// not name its allocation as the whole result of an operation: a call that
// returns an aggregate the callee allocated.
//
// Every other birth produces the allocation itself, so the op has one output
// and it is the bound value. Here the op produces the aggregate, and the
// allocation is one field inside it. The call carries both -- the aggregate
// first, then the field the claim is anchored on -- because the caller has no
// local of its own for an allocation born in the callee, and the field path is
// the only name the release plan can retire it under.
//
// The shape is checked rather than assumed: two outputs, the second exactly
// the bound value, and the bound local a field of the aggregate the first
// output names. A call with any other output list is not this birth.
func canonicalReleaseAdoptedAggregateBirthV1(
	op plir.Operation,
	binding canonicalReleaseBinding,
) bool {
	if op.Kind != plir.OpCall || len(op.Outputs) < 2 {
		return false
	}
	found := false
	for _, output := range op.Outputs[1:] {
		found = found || output == binding.binding.ValueID
	}
	if !found {
		return false
	}
	// Inout results occupy their argument's leaf storage, independently of
	// the ordinary result. The verified call consumes the previous claim.
	for _, input := range op.Inputs {
		_, path, _ := strings.Cut(input, ":")
		if path == binding.localName {
			for _, use := range op.ReleaseUses {
				if use.Role == plir.ReleaseUseConsume {
					return true
				}
			}
		}
	}
	_, aggregate, ok := strings.Cut(op.Outputs[0], ":")
	if !ok || aggregate == "" {
		return false
	}
	return strings.HasPrefix(binding.localName, aggregate+".")
}

// canonicalReleaseOptionalMoveBirthV1 recognises an assignment that wraps a
// local owner in an optional. The assignment writes the optional root and
// carries its leading value slots as the second output for the release plan.
func canonicalReleaseOptionalMoveBirthV1(
	op plir.Operation,
	binding canonicalReleaseBinding,
) bool {
	if op.Kind != plir.OpAssign || len(op.Outputs) < 2 {
		return false
	}
	root, _, nested := strings.Cut(binding.localName, ".")
	if !nested || root == "" || op.Outputs[0] != root {
		return false
	}
	for _, output := range op.Outputs[1:] {
		if output == binding.binding.ValueID {
			return true
		}
	}
	return false
}

func canonicalReleaseAggregateFieldStorage(
	checked semantics.CheckedFunc,
	types map[string]*semantics.TypeInfo,
	path string,
) (semantics.LocalInfo, bool) {
	parts := strings.Split(path, ".")
	for index := range parts {
		parts[index], _, _ = strings.Cut(parts[index], "$overwrite")
	}
	if len(parts) < 2 {
		return semantics.LocalInfo{}, false
	}
	root, ok := checked.Locals[parts[0]]
	if !ok {
		return semantics.LocalInfo{}, false
	}
	base := root.Base
	typeName := root.TypeName
	for index := 1; index < len(parts); index++ {
		fieldName := parts[index]
		info, ok := types[typeName]
		if !ok || info == nil {
			return semantics.LocalInfo{}, false
		}
		// An optional keeps its value in its leading slots, ahead of the
		// presence flag.
		if info.Kind == semantics.TypeOptional && fieldName == "value" {
			typeName = info.ElemType
			continue
		}
		// An enum payload "<case>.<index>" sits after the tag slot, behind
		// the earlier payloads of its case.
		if info.Kind == semantics.TypeEnum {
			caseInfo, found := info.CaseMap[fieldName]
			if !found || index+1 >= len(parts) {
				return semantics.LocalInfo{}, false
			}
			payload, err := strconv.Atoi(parts[index+1])
			if err != nil || payload < 0 || payload >= len(caseInfo.PayloadTypes) ||
				len(caseInfo.PayloadSlots) != len(caseInfo.PayloadTypes) {
				return semantics.LocalInfo{}, false
			}
			base++
			for _, slots := range caseInfo.PayloadSlots[:payload] {
				base += slots
			}
			typeName = caseInfo.PayloadTypes[payload]
			index++
			continue
		}
		if info.Kind != semantics.TypeStruct {
			return semantics.LocalInfo{}, false
		}
		field, ok := info.FieldMap[fieldName]
		if !ok {
			return semantics.LocalInfo{}, false
		}
		base += field.Offset
		typeName = field.TypeName
	}
	info, ok := types[typeName]
	if !ok || info == nil {
		return semantics.LocalInfo{}, false
	}
	return semantics.LocalInfo{
		Base:      base,
		SlotCount: info.SlotCount,
		TypeName:  typeName,
		Mutable:   root.Mutable,
	}, true
}

func buildCanonicalReleaseFunction(
	checked semantics.CheckedFunc,
	prog plir.Function,
	planned allocplan.FunctionPlan,
	plan *allocplan.Plan,
	types map[string]*semantics.TypeInfo,
	fullProgram ...*plir.Program,
) (*canonicalReleaseFunction, error) {
	// Preserve isolated existing callers. Production and conditional-defer
	// fixtures use the source-aware entry below with the genuine checked program.
	return buildCanonicalReleaseFunctionWithSourceV1(
		checked, prog, planned, plan, types, nil, nil, fullProgram...,
	)
}

func buildCanonicalReleaseFunctionWithSourceV1(
	checked semantics.CheckedFunc,
	prog plir.Function,
	planned allocplan.FunctionPlan,
	plan *allocplan.Plan,
	types map[string]*semantics.TypeInfo,
	source *semantics.CheckedProgram,
	sourceContext *plir.ConditionalDeferredSourceContextV1,
	fullProgram ...*plir.Program,
) (*canonicalReleaseFunction, error) {
	if source != nil {
		types = source.Types
	}
	result := &canonicalReleaseFunction{
		aliases:                    make(map[string]string),
		aliasLeaves:                make(map[string]string),
		consumeLeafByPlan:          make(map[string]string),
		guardedCallTransports:      make(map[int]ir.IRGuardedConsumeTransportV2),
		name:                       checked.Name,
		bindings:                   make(map[string]canonicalReleaseBinding),
		expected:                   make(map[string]allocplan.ReleasePlanV1),
		produceBySource:            make(map[string][]allocplan.ReleasePlanV1),
		consumeBySource:            make(map[string][]allocplan.ReleasePlanV1),
		dropBySource:               make(map[string][]allocplan.ReleasePlanV1),
		transferBySource:           make(map[string][]allocplan.ReleasePlanV1),
		cleanupBySource:            make(map[string][]allocplan.ReleasePlanV1),
		tokenLocals:                make(map[string]int),
		dropStateLocals:            make(map[string]int),
		types:                      types,
		sourceCheckedProgramV1:     source,
		conditionalSourceContextV1: sourceContext,
		asyncFramesBySource:        make(map[string]plir.AsyncSuspendPointV1),
		closedRawLifecycle:         plir.ReleaseLifecycleIsClosedMemoryRawV1(prog),
		heapEnumReturnChainsV12:    make(map[string]heapEnumReturnChainProofV12),
	}
	result.indexCollectionOptionalSourceV19()
	if checked.Decl != nil {
		result.sourceBody = checked.Decl.Body
	}
	result.deferredReleaseReplayV2 = canonicalDeferredReleaseReplayV2(checked, prog)
	for _, op := range prog.Ops {
		if op.AsyncSuspendPoint != nil {
			result.asyncFramesBySource[op.Source] = *op.AsyncSuspendPoint
		}
	}
	releaseRelevant := len(planned.ReleaseBindings) != 0 || len(planned.Releases) != 0
	if !releaseRelevant {
		for _, local := range checked.Locals {
			if local.TypeName == "island" {
				releaseRelevant = true
				break
			}
		}
	}
	closedRawLifecycle := plir.ReleaseLifecycleIsClosedMemoryRawV1(prog)
	for _, value := range prog.Values {
		if value.Kind == plir.ValueView {
			_, name, _ := strings.Cut(value.ID, ":")
			_, owner, _ := strings.Cut(value.Lifetime.Owner, ":")
			result.aliases[name] = owner
			_, provenance, _ := strings.Cut(value.Provenance.Root, ":")
			if strings.HasPrefix(provenance, owner+".") {
				result.aliasLeaves[name] = strings.TrimPrefix(provenance, owner+".")
			}
		}
	}
	descriptors := make(
		map[string]releasecontract.ReleaseDescriptorV1,
		len(plan.ReleaseDescriptorPool.Descriptors),
	)
	for _, descriptor := range plan.ReleaseDescriptorPool.Descriptors {
		descriptors[descriptor.ID] = descriptor
	}
	var loopProgram *plir.Program
	if len(fullProgram) == 1 {
		loopProgram = fullProgram[0]
	}
	loopCurrentOwner, err := loopCurrentOwnerSourceForLoweringV1(
		checked, prog, loopProgram, plan, types,
	)
	if err != nil {
		return nil, err
	}
	result.loopCurrentOwnerV1 = loopCurrentOwner
	if loopCurrentOwner != nil {
		result.loopCurrentSourceV1, _ = semantics.CheckedLoopCurrentOwnerCandidateV1(
			checked, types,
		)
		result.loopCurrentReleaseABIV1 = plan.ReleaseABI
		if err := loopCurrentOwnerPlannedActionsV1(
			prog, planned, loopCurrentOwner.Source,
		); err != nil {
			return nil, err
		}
	}
	dataflowLifecycle := plir.ReleaseLifecycleHasCanonicalGuardedDataflowReleaseV1(
		prog,
		descriptors,
	)
	if releaseRelevant && !plir.ReleaseLifecycleIsStraightLineV1(prog) &&
		!closedRawLifecycle && !dataflowLifecycle {
		return nil, canonicalReleaseUnsupported(
			checked.Name,
			"CFG release lifecycle",
		)
	}
	if len(planned.ReleaseBindings) == 0 && len(planned.Releases) == 0 {
		return result, nil
	}
	result.descriptors = descriptors
	guardedParamPresent := false
	for _, binding := range planned.ReleaseBindings {
		descriptor, ok := descriptors[binding.DescriptorID]
		if !ok {
			return nil, fmt.Errorf(
				"lower: canonical release lowering %s unknown descriptor %q",
				checked.Name,
				binding.DescriptorID,
			)
		}
		storage, leafStorage := canonicalReleaseStorageForDescriptor(descriptor)
		composite := (descriptor.Layout.Kind == releasecontract.ReleaseLayoutStruct ||
			descriptor.Layout.Kind == releasecontract.ReleaseLayoutEnum ||
			descriptor.Layout.Kind == releasecontract.ReleaseLayoutOptional) &&
			descriptor.Action.Kind == releasecontract.ReleaseActionChildren
		if composite && binding.TypeName == "raw.FreeResult" {
			storage = canonicalReleaseStorageRawFreeResult
		}
		if !leafStorage && !composite {
			return nil, canonicalReleaseUnsupported(
				checked.Name,
				"non-leaf release descriptor",
			)
		}
		if !descriptor.EarlyReleaseSafe {
			return nil, canonicalReleaseUnsupported(
				checked.Name,
				"early-release-unsafe island descriptor",
			)
		}
		if len(binding.DropFlags) != 0 && !composite {
			return nil, canonicalReleaseUnsupported(
				checked.Name,
				"release drop flags",
			)
		}
		kind, name, ok := strings.Cut(binding.ValueID, ":")
		if !ok || name == "" {
			return nil, canonicalReleaseUnsupported(
				checked.Name,
				"non-local release binding",
			)
		}
		localName := name
		var heapEnumReturnChain heapEnumReturnChainProofV12
		local, ok := checked.Locals[localName]
		if !ok && (kind == "alloc_intent" || kind == "local") {
			if base, synthetic := canonicalOverwriteAllocationLocal(name); synthetic {
				localName = base
				local, ok = checked.Locals[localName]
				if !ok {
					local, ok = canonicalReleaseAggregateFieldStorage(checked, types, base)
				}
			}
		}
		if !ok {
			// An allocation born straight into an aggregate field has no local
			// of its own, but it does have storage: the aggregate's base plus
			// the field offset, for the field's own slot count. That storage is
			// the owner the plan retires, so resolve the path to it.
			if resolved, found := canonicalReleaseAggregateFieldStorage(
				checked,
				types,
				name,
			); found {
				localName = name
				local = resolved
				ok = true
			}
		}
		if !ok && (kind == "local" || kind == "alloc_intent") &&
			(name == "$return" || name == "$throw" ||
				strings.HasPrefix(name, "$return.") || strings.HasPrefix(name, "$throw.")) {
			returnSlots := 0
			switch {
			case canonicalOwnedAllocationStorageType(binding.TypeName):
				returnSlots = 2
			case binding.TypeName == "island":
				returnSlots = 1
			case binding.TypeName == "raw.Allocator":
				returnSlots = 2
			case binding.TypeName == "raw.Allocation":
				returnSlots = 5
			case binding.TypeName == "raw.FreeResult":
				returnSlots = 6
			}
			if returnSlots == 0 {
				proof, proved := checkedHeapEnumReturnChainProofV12(
					checked,
					prog,
					planned,
					binding,
					descriptor,
					types,
					descriptors,
					source,
				)
				if proved {
					returnSlots = proof.sourceSlots
					heapEnumReturnChain = proof
				}
			}
			if returnSlots != 0 {
				local = semantics.LocalInfo{
					Base:      -1,
					SlotCount: returnSlots,
					TypeName:  binding.TypeName,
				}
				ok = true
			}
		}
		if !ok {
			return nil, fmt.Errorf(
				"lower: canonical release lowering %s unknown local release binding %q",
				checked.Name,
				binding.ValueID,
			)
		}
		if canonicalNestedIslandActiveStagedBindingV2(prog, binding) {
			// This direct producer owns a distinct scratch capability until the
			// old target is released. The assignment helper supplies its slot.
			local.Base = -1
			localName = name
		}
		entry := strings.HasPrefix(binding.BirthID, "entry:param:")
		if entry && kind != "param" || !entry && kind == "param" {
			return nil, canonicalReleaseUnsupported(
				checked.Name,
				"binding birth shape",
			)
		}
		if entry {
			root, _, nested := strings.Cut(name, ".")
			if nested {
				if parent, found := checked.Locals[root]; found {
					if info := types[parent.TypeName]; info != nil &&
						(info.Kind == semantics.TypeEnum || info.Kind == semantics.TypeOptional) {
						guardedParamPresent = true
					}
				}
			}
		}
		var guardedParam *canonicalGuardedParamEntryV2
		if entry && guardedParamPresent {
			candidate, applicable, proofErr := canonicalNestedConsumedParamEntryV2(
				checked, prog, binding, types, descriptors,
			)
			if proofErr != nil {
				return nil, proofErr
			}
			if applicable {
				rootLocal := checked.Locals[candidate.rootName]
				if local.Base != rootLocal.Base+candidate.leafOffset ||
					local.TypeName != binding.TypeName ||
					binding.TypeName == "island" && local.SlotCount != 1 ||
					canonicalOwnedAllocationStorageType(binding.TypeName) && local.SlotCount != 2 {
					return nil, canonicalReleaseUnsupported(
						checked.Name, "guarded consumed parameter storage mismatch",
					)
				}
				guardedParam = &candidate
			}
		}
		tokenValueID := ""
		switch storage {
		case canonicalReleaseStorageIsland:
			if len(binding.Tokens) != 0 {
				return nil, canonicalReleaseUnsupported(
					checked.Name,
					"release tokens",
				)
			}
			if (kind != "param" && kind != "local") ||
				local.TypeName != "island" || local.SlotCount != 1 ||
				len(binding.Tokens) != 0 {
				return nil, canonicalReleaseUnsupported(
					checked.Name,
					"non-island local binding",
				)
			}
		case canonicalReleaseStorageAllocation:
			validKind := entry && kind == "param" ||
				!entry && (kind == "alloc_intent" || kind == "local")
			if !validKind || !canonicalOwnedAllocationStorageType(local.TypeName) ||
				local.SlotCount != 2 || len(binding.Tokens) != 1 ||
				binding.Tokens[0].LeafPath != "" ||
				binding.Tokens[0].TokenValueID == "" {
				return nil, canonicalReleaseUnsupported(
					checked.Name,
					"owned allocation token binding",
				)
			}
			tokenValueID = binding.Tokens[0].TokenValueID
		case canonicalReleaseStorageRawAllocator:
			validKind := entry && kind == "param" ||
				!entry && (kind == "local" || kind == "alloc_intent")
			if !validKind || local.TypeName != "raw.Allocator" ||
				local.SlotCount != 2 || len(binding.Tokens) != 0 ||
				len(binding.DropFlags) != 0 {
				return nil, canonicalReleaseUnsupported(
					checked.Name,
					"raw allocator release binding",
				)
			}
		case canonicalReleaseStorageRawAllocation:
			validKind := entry && kind == "param" ||
				!entry && (kind == "local" || kind == "alloc_intent")
			if !validKind || local.TypeName != "raw.Allocation" ||
				local.SlotCount != 5 || len(binding.Tokens) != 0 ||
				len(binding.DropFlags) != 0 {
				return nil, canonicalReleaseUnsupported(
					checked.Name,
					"raw allocation release binding",
				)
			}
		case canonicalReleaseStorageRawFreeResult:
			if entry || kind != "local" || local.TypeName != "raw.FreeResult" ||
				local.SlotCount != 6 || len(binding.Tokens) != 0 ||
				len(binding.DropFlags) != 0 {
				return nil, canonicalReleaseUnsupported(
					checked.Name,
					"raw owner-return release binding",
				)
			}
		default:
			guardedSumLocal := !entry && kind == "local" &&
				(descriptor.Layout.Kind == releasecontract.ReleaseLayoutEnum ||
					descriptor.Layout.Kind == releasecontract.ReleaseLayoutOptional ||
					checkedClosureCollectionRecordTakeV12(
						checked, prog, binding, descriptor, types, descriptors,
					) ||
					checkedClosureAggregateResultV10(checked, prog, binding, descriptor, source)) &&
				len(binding.DropFlags) == 0
			compositeEntry := entry && kind == "param" && (len(binding.DropFlags) != 0 ||
				checkedErasedClosureConsumeEntryV8(checked, binding, descriptor, source) ||
				checkedHeapSumEntryV10c(checked, binding, descriptor, source) ||
				checkedSingleSumPayloadEntryV3(checked, binding, descriptor, types) ||
				checkedSingleOptionalConsumeEntryV3(checked, binding, descriptor, source) ||
				checkedOptionalConsumeReturnEntryV4(checked, binding, descriptor, source) ||
				checkedGuardedStructConsumeEntryV13(checked, binding, descriptor, source) ||
				checkedInoutGuardedEnumEntryV13(checked, binding, descriptor, source))
			if !composite || (!guardedSumLocal && !compositeEntry) ||
				local.TypeName != binding.TypeName || local.SlotCount <= 0 ||
				len(binding.Tokens) == 0 {
				return nil, canonicalReleaseUnsupported(
					checked.Name,
					"composite entry release binding",
				)
			}
		}
		result.bindings[binding.ID] = canonicalReleaseBinding{
			binding:      binding,
			localName:    localName,
			local:        local.Base,
			slots:        local.SlotCount,
			entry:        entry,
			storage:      storage,
			tokenValueID: tokenValueID,
			composite:    composite,
			guardedParam: guardedParam,
		}
		if heapEnumReturnChain.bindingID != "" {
			result.heapEnumReturnChainsV12[binding.ID] = heapEnumReturnChain
		}
	}

	opByID := make(map[string]plir.Operation, len(prog.Ops))
	for _, op := range prog.Ops {
		opByID[op.ID] = op
	}
	result.operations = opByID
	result.optionalRootSlotsV2 = optionalRootSlotSourceSitesV2(checked, prog)
	result.globalOwnedImageStringsV12 = globalOwnedImageStringSourceSitesV12(checked, prog)
	result.globalOwnedImageRootsV12 = globalOwnedImageStringRootsV12(source)
	produceCounts := make(map[string]int)
	terminalCounts := make(map[string]int)
	for _, release := range planned.Releases {
		binding, ok := result.bindings[release.BindingID]
		if !ok {
			return nil, fmt.Errorf(
				"lower: canonical release lowering %s unknown binding %q",
				checked.Name,
				release.BindingID,
			)
		}
		if len(release.GuardIDs) != 0 && !binding.composite &&
			loopCurrentOwner == nil {
			return nil, canonicalReleaseUnsupported(
				checked.Name,
				"release guards",
			)
		}
		if binding.storage == canonicalReleaseStorageIsland &&
			len(release.Tokens) != 0 {
			return nil, canonicalReleaseUnsupported(checked.Name, "island release tokens")
		}
		if binding.storage == canonicalReleaseStorageAllocation &&
			(len(release.Tokens) != 1 ||
				release.Tokens[0].TokenValueID != binding.tokenValueID ||
				release.Tokens[0].LeafPath != "") {
			return nil, canonicalReleaseUnsupported(
				checked.Name,
				"owned allocation release token plan",
			)
		}
		if binding.composite &&
			(len(release.Tokens) != len(binding.binding.Tokens) ||
				len(release.DropFlags) != len(binding.binding.DropFlags)) {
			return nil, canonicalReleaseUnsupported(
				checked.Name,
				"composite release metadata plan",
			)
		}
		if len(release.DropFlags) != 0 && !binding.composite {
			return nil, canonicalReleaseUnsupported(
				checked.Name,
				"release drop flags",
			)
		}
		result.expected[release.ID] = release
		switch release.Role {
		case plir.ReleaseUseProduce:
			descriptor := descriptors[binding.binding.DescriptorID]
			guardedSum := descriptor.Layout.Kind == releasecontract.ReleaseLayoutEnum ||
				descriptor.Layout.Kind == releasecontract.ReleaseLayoutOptional ||
				checkedClosureCollectionRecordTakeV12(
					checked, prog, binding.binding, descriptor, types, descriptors,
				) ||
				checkedClosureAggregateResultV10(checked, prog, binding.binding, descriptor, source)
			if binding.composite && binding.storage != canonicalReleaseStorageRawFreeResult &&
				!guardedSum {
				return nil, canonicalReleaseUnsupported(
					checked.Name,
					"non-entry composite produce",
				)
			}
			if binding.entry {
				return nil, canonicalReleaseUnsupported(
					checked.Name,
					"entry binding produce",
				)
			}
			op, ok := opByID[release.ActionID]
			validBirth := ok && releaseOperationOutputsValueV1(
				op.Outputs,
				binding.binding.ValueID,
			)
			if ok && op.Kind == plir.OpAssign {
				validBirth = len(op.Outputs) == 1 &&
					op.Outputs[0] == binding.localName
				if !validBirth {
					validBirth = canonicalReleaseOptionalMoveBirthV1(op, binding) ||
						checkedOwnedStringOptionalFieldBirthV10(checked, prog, types, op, binding)
				}
			}
			if ok && !validBirth {
				validBirth = canonicalReleaseAdoptedAggregateBirthV1(
					op,
					binding,
				)
			}
			switch binding.storage {
			case canonicalReleaseStorageIsland:
				// The verified output binding carries the Island descriptor.
				// Pure affine pass-through calls need no hidden Memory lanes.
				validBirth = validBirth && (op.Kind == plir.OpCall &&
					op.CallTarget != "" ||
					canonicalNestedIslandActiveMoveBirthV2(prog, op, binding.binding) ||
					canonicalIslandCollectionTakeBirthV12(checked, op, binding.binding))
			case canonicalReleaseStorageAllocation:
				validBirth = validBirth &&
					(op.Kind == plir.OpAllocIntent || op.Kind == plir.OpCall ||
						op.Kind == plir.OpCatchResult && plir.OwnedSliceCatchResultBirthV2(prog, op) ||
						op.Kind == plir.OpHeapStructCatchResultV4 &&
							plir.HeapStructCatchResultBirthV4(prog, op) ||
						op.Kind == plir.OpIndexLoad ||
						op.Kind == plir.OpAssign && (len(op.Inputs) == 1 ||
							canonicalPayloadAliasMoveBirthV4(checked, prog, op, binding)))
			case canonicalReleaseStorageRawAllocator,
				canonicalReleaseStorageRawAllocation,
				canonicalReleaseStorageRawFreeResult:
				validBirth = validBirth && op.Kind == plir.OpCall
			}
			if !validBirth {
				return nil, canonicalReleaseUnsupported(
					checked.Name,
					"owned return or non-direct release birth",
				)
			}
			produceCounts[release.BindingID]++
			result.produceBySource[release.ActionSource] = append(
				result.produceBySource[release.ActionSource],
				release,
			)
		case plir.ReleaseUseDrop:
			terminalCounts[release.BindingID]++
			if strings.HasPrefix(release.ActionID, "cleanup:") {
				result.cleanupBySource[release.ActionSource] = append(
					result.cleanupBySource[release.ActionSource],
					release,
				)
				continue
			}
			op, ok := opByID[release.ActionID]
			if !ok || op.Kind != plir.OpRelease {
				return nil, canonicalReleaseUnsupported(
					checked.Name,
					"non-release drop action",
				)
			}
			result.dropBySource[release.ActionSource] = append(
				result.dropBySource[release.ActionSource],
				release,
			)
		case plir.ReleaseUseConsume:
			if binding.composite {
				op, ok := opByID[release.ActionID]
				leafPath, leafOK := canonicalCompositeConsumeLeafV1(
					op,
					binding,
					result.aliases,
					result.aliasLeaves,
				)
				if !leafOK {
					leafPath, leafOK = checkedWholeSingleOptionalConsumeV3(
						checked, op, binding, source, descriptors,
					)
				}
				if !leafOK {
					leafPath, leafOK = checkedOptionalConsumeReturnCallV4(checked, op, binding, source)
				}
				if !leafOK {
					leafPath, leafOK = checkedWholeErasedClosureConsumeV10(
						checked, op, binding, source, descriptors, fullProgram...,
					)
				}
				if !leafOK {
					leafPath, leafOK = checkedWholeHeapSumConsumeV10c(
						checked, op, binding, source, descriptors, fullProgram...,
					)
				}
				if wholeSendTypedConsumeV2(op, binding) {
					leafPath, leafOK = sendTypedWholeConsumeV2, true
				}
				if !ok || op.Kind != plir.OpCall || !leafOK {
					return nil, canonicalReleaseUnsupported(
						checked.Name,
						"composite call consume",
					)
				}
				result.consumeLeafByPlan[release.ID] = leafPath
				terminalCounts[release.BindingID]++
				result.consumeBySource[release.ActionSource] = append(
					result.consumeBySource[release.ActionSource],
					release,
				)
				continue
			}
			op, ok := opByID[release.ActionID]
			if !ok || op.Kind != plir.OpCall {
				return nil, canonicalReleaseUnsupported(
					checked.Name,
					"non-call consume action",
				)
			}
			terminalCounts[release.BindingID]++
			result.consumeBySource[release.ActionSource] = append(
				result.consumeBySource[release.ActionSource],
				release,
			)
		case plir.ReleaseUseTransfer:
			if binding.composite {
				descriptor := descriptors[binding.binding.DescriptorID]
				guardedSum := descriptor.Layout.Kind == releasecontract.ReleaseLayoutEnum ||
					descriptor.Layout.Kind == releasecontract.ReleaseLayoutOptional ||
					closureCollectionRecordBindingV12(
						binding.binding, descriptor, types, descriptors,
					)
				op, ok := opByID[release.ActionID]
				if !guardedSum || !ok || (op.Kind != plir.OpReturn &&
					op.Kind != plir.OpThrow && op.Kind != plir.OpAssign &&
					!result.collectionOptionalTransferSourceV4(checked, op, binding) &&
					!result.collectionEnumTransferSourceV7(checked, op, binding)) {
					return nil, canonicalReleaseUnsupported(
						checked.Name,
						"composite transfer",
					)
				}
				terminalCounts[release.BindingID]++
				result.transferBySource[release.ActionSource] = append(
					result.transferBySource[release.ActionSource],
					release,
				)
				continue
			}
			op, ok := opByID[release.ActionID]
			loopIncoming := loopCurrentOwner != nil &&
				(op.ID == loopCurrentOwner.Source.Incoming[0].TransferOpID ||
					op.ID == loopCurrentOwner.Source.Incoming[1].TransferOpID) &&
				op.Kind == plir.OpAggregate
			if !ok || (op.Kind != plir.OpReturn && op.Kind != plir.OpThrow &&
				op.Kind != plir.OpAssign && op.Kind != plir.OpIndexStore &&
				!loopIncoming) {
				return nil, canonicalReleaseUnsupported(
					checked.Name,
					"non-return transfer action",
				)
			}
			terminalCounts[release.BindingID]++
			result.transferBySource[release.ActionSource] = append(
				result.transferBySource[release.ActionSource],
				release,
			)
		default:
			return nil, fmt.Errorf(
				"lower: canonical release lowering %s unsupported release role %q",
				checked.Name,
				release.Role,
			)
		}
	}
	for id, binding := range result.bindings {
		if loopCurrentOwner != nil {
			wantProduce, wantTerminal, found := loopCurrentOwnerBindingCountsV1(
				loopCurrentOwner.Source, id,
			)
			if !found || produceCounts[id] != wantProduce ||
				terminalCounts[id] != wantTerminal {
				return nil, canonicalReleaseUnsupported(
					checked.Name, "loop current owner path release counts",
				)
			}
			continue
		}
		wantProduce := 1
		if binding.entry {
			wantProduce = 0
		}
		terminalOK := terminalCounts[id] == 1
		if closedRawLifecycle && canonicalReleaseStorageIsRawV1(binding.storage) &&
			terminalCounts[id] > 0 {
			terminalOK = true
		}
		// The CFG proof establishes one terminal use per path, independently
		// of the number of sites in the source.
		if dataflowLifecycle {
			// A join names one static generation of a canonical owner slot.
			// Every generation shares its token storage, and the CFG proof
			// checks their combined lifecycle. A terminal at that join therefore
			// closes whichever generation actually reached it.
			_, owner, _ := strings.Cut(binding.binding.ValueID, ":")
			for otherID, other := range result.bindings {
				_, otherOwner, _ := strings.Cut(other.binding.ValueID, ":")
				if owner == otherOwner && binding.binding.TypeName == other.binding.TypeName &&
					binding.binding.DescriptorID == other.binding.DescriptorID &&
					len(other.binding.DropFlags) == 0 && terminalCounts[otherID] > 0 {
					terminalOK = true
				}
			}
		}
		if produceCounts[id] != wantProduce || !terminalOK {
			return nil, canonicalReleaseUnsupported(
				checked.Name,
				"non-linear binding lifecycle",
			)
		}
	}
	for source := range result.cleanupBySource {
		sort.SliceStable(result.cleanupBySource[source], func(i, j int) bool {
			return cleanupReleaseOrder(result.cleanupBySource[source][i]) <
				cleanupReleaseOrder(result.cleanupBySource[source][j])
		})
	}
	if guardedParamPresent {
		view := guardedConsumedViewShapeFromCheckedV2(
			checked,
			result.bindings,
			types,
			planned.Allocations,
		)
		viewV3 := guardedConsumedViewShapeFromCheckedV3(
			checked, result.bindings, types, planned.Allocations, plan.GuardedConsumeViewCFGV3,
		)
		if !canonicalGuardedConsumedParamBodyV2(checked, result.bindings, types) &&
			view == nil && viewV3 == nil {
			return nil, canonicalReleaseUnsupported(
				checked.Name, "guarded consumed parameter lacks entry and cleanup proof",
			)
		}
		result.guardedParamClosedBody = true
		result.guardedView = view
		result.guardedViewV3 = viewV3
	}
	if err := result.bindConditionalDeferredCleanupPlansV1(checked, prog, planned); err != nil {
		return nil, err
	}
	return result, nil
}

func canonicalCompositeConsumeLeafV1(
	op plir.Operation,
	binding canonicalReleaseBinding,
	aliases map[string]string,
	aliasLeaves map[string]string,
) (string, bool) {
	if !binding.composite || op.Kind != plir.OpCall {
		return "", false
	}
	for _, input := range op.Inputs {
		if aliases[input] != binding.localName {
			continue
		}
		leafPath := aliasLeaves[input]
		if leafPath == "" {
			continue
		}
		for _, token := range binding.binding.Tokens {
			if token.LeafPath == leafPath {
				return leafPath, true
			}
		}
	}
	return "", false
}

func canonicalReleaseStorageIsRawV1(storage canonicalReleaseStorage) bool {
	switch storage {
	case canonicalReleaseStorageRawAllocator,
		canonicalReleaseStorageRawAllocation,
		canonicalReleaseStorageRawFreeResult:
		return true
	default:
		return false
	}
}

func canonicalOverwriteAllocationLocal(name string) (string, bool) {
	marker := strings.LastIndex(name, "$overwrite")
	if marker <= 0 || marker+len("$overwrite") == len(name) {
		return "", false
	}
	for _, ch := range name[marker+len("$overwrite"):] {
		if ch < '0' || ch > '9' {
			return "", false
		}
	}
	return name[:marker], true
}

func canonicalReleaseUnsupported(function string, feature string) error {
	return fmt.Errorf(
		"lower: canonical release lowering %s unsupported %s",
		function,
		feature,
	)
}

func releaseOperationOutputsValueV1(outputs []string, value string) bool {
	for _, output := range outputs {
		if output == value {
			return true
		}
	}
	return false
}

func cleanupReleaseOrder(release allocplan.ReleasePlanV1) int {
	value := strings.TrimPrefix(release.ActionID, "cleanup:")
	order, err := strconv.Atoi(value)
	if err != nil {
		return int(^uint(0) >> 1)
	}
	return order
}

func releasePlanIRRef(release allocplan.ReleasePlanV1) ir.IRReleasePlanRefV1 {
	return ir.IRReleasePlanRefV1{
		PlanID:           release.ID,
		PlanDigest:       release.Digest,
		ActionID:         release.ActionID,
		ActionSource:     release.ActionSource,
		Role:             string(release.Role),
		BindingID:        release.BindingID,
		BindingDigest:    release.BindingDigest,
		DescriptorID:     release.DescriptorID,
		DescriptorAction: string(release.DescriptorAction.Kind),
		EarlyReleaseSafe: release.EarlyReleaseSafe,
	}
}

func releaseSource(pos frontend.Position) string {
	if pos.File == "" && pos.Line == 0 && pos.Col == 0 {
		return ""
	}
	return frontend.FormatPos(pos)
}

func (f *canonicalReleaseFunction) bindAsyncFrameV1(
	point *ir.IRAsyncSuspendPointV1,
	source string,
) error {
	if f == nil || point == nil {
		return nil
	}
	planned, ok := f.asyncFramesBySource[source]
	if !ok {
		return canonicalReleaseUnsupported(f.name, "missing async cleanup frame")
	}
	point.LogicalFrameLayoutDigest = planned.FrameLayoutDigest
	point.CleanupDigest = planned.CleanupDigest
	point.ResumeEdgeID = planned.ResumeEdgeID
	point.CancelEdgeID = planned.CancelEdgeID
	point.DestroyEdgeID = planned.DestroyEdgeID
	point.TerminalPolicy = planned.TerminalPolicy
	for _, binding := range planned.ReleaseBindings {
		frame := ir.IRAsyncFrameReleaseBindingV1{
			BindingID:        binding.BindingID,
			ValueID:          binding.ValueID,
			DescriptorID:     binding.DescriptorID,
			Role:             binding.Role,
			TokenIsLiveState: binding.TokenIsLiveState,
		}
		for _, tokenValueID := range binding.TokenValueIDs {
			local, found := f.tokenLocals[tokenValueID]
			if !found {
				return canonicalReleaseUnsupported(
					f.name,
					"async frame token local",
				)
			}
			frame.TokenLocals = append(frame.TokenLocals, local)
		}
		for _, stateValueID := range binding.LiveStateValueIDs {
			local, found := f.dropStateLocals[stateValueID]
			if !found {
				return canonicalReleaseUnsupported(
					f.name,
					"async frame live-state local",
				)
			}
			frame.LiveStateLocals = append(frame.LiveStateLocals, local)
		}
		point.ReleaseBindings = append(point.ReleaseBindings, frame)
	}
	digest, err := ir.AsyncPhysicalFrameLayoutDigestV1(*point)
	if err != nil {
		return fmt.Errorf("lower: async frame layout: %w", err)
	}
	point.PhysicalFrameLayoutDigest = digest
	return nil
}

func releaseCleanupSource(edge string, pos frontend.Position) string {
	source := strings.TrimSpace(edge)
	if formatted := releaseSource(pos); formatted != "" {
		source += "@" + formatted
	}
	return source
}

func (p *canonicalReleaseProgram) function(
	name string,
) *canonicalReleaseFunction {
	if p == nil {
		return nil
	}
	return p.functions[name]
}

func (p *canonicalReleaseProgram) usesLegacy(name string) bool {
	return p != nil && p.legacyFunctions[name]
}

func (f *canonicalReleaseFunction) takeProduce(
	pos frontend.Position,
) (ir.IRReleasePlanRefV1, error) {
	if f == nil {
		return ir.IRReleasePlanRefV1{}, nil
	}
	source := releaseSource(pos)
	releases := f.produceBySource[source]
	if len(releases) == 0 {
		return ir.IRReleasePlanRefV1{}, canonicalReleaseUnsupported(
			f.name,
			"unplanned release birth",
		)
	}
	release := releases[0]
	f.produceBySource[source] = releases[1:]
	return releasePlanIRRef(release), nil
}

func (l *lowerer) canonicalAllocationBirthInstr(
	kind ir.IRInstrKind,
	name string,
	pos frontend.Position,
) (ir.IRInstr, error) {
	ref, err := l.canonicalRelease.takeProduce(pos)
	if err != nil {
		return ir.IRInstr{}, err
	}
	instr := ir.IRInstr{Kind: kind, Name: name, Pos: pos}
	if ref.PlanID == "" {
		return instr, nil
	}
	binding, tokenLocal, ok := l.canonicalRelease.bindingForRef(ref)
	if !ok || binding.storage != canonicalReleaseStorageAllocation {
		return ir.IRInstr{}, canonicalReleaseUnsupported(
			l.canonicalRelease.name,
			"allocation birth token local",
		)
	}
	instr.LayoutID = "layout:owned-allocation:v2"
	instr.OwnershipDomain = ir.IROwnershipDomainHeap
	instr.ReleaseKind = ir.IRReleaseKindWorkerSpanHeapV2
	instr.ReleasePlan = ref
	instr.OwnerTokenLocal = tokenLocal
	instr.HasOwnerToken = true
	if l.memoryDomainLocal >= 0 || l.allocatorAuthorityLocal >= 0 {
		if l.memoryDomainLocal < 0 || l.allocatorAuthorityLocal < 0 {
			return ir.IRInstr{}, canonicalReleaseUnsupported(
				l.canonicalRelease.name,
				"partial memory v2 allocation binding",
			)
		}
		instr.RequiresMemDomain = true
		instr.MemoryDomainLocal = l.memoryDomainLocal
		instr.AllocatorAuthorityLocal = l.allocatorAuthorityLocal
	}
	l.islandSliceOwnerTokens[binding.localName] = tokenLocal
	return instr, nil
}

func (f *canonicalReleaseFunction) takeExplicitDrop(
	owner string,
	pos frontend.Position,
) (ir.IRReleasePlanRefV1, error) {
	if f == nil {
		return ir.IRReleasePlanRefV1{}, nil
	}
	if ref, handled, err := f.takeDeferredExplicitDropV2(owner, pos); handled {
		return ref, err
	}
	source := releaseSource(pos)
	releases := f.dropBySource[source]
	if len(releases) == 0 {
		return ir.IRReleasePlanRefV1{}, canonicalReleaseUnsupported(
			f.name,
			"unplanned drop",
		)
	}
	match := -1
	for index, release := range releases {
		binding := f.bindings[release.BindingID]
		ownerAlias := f.aliases[owner] == binding.localName || f.closedRawLifecycle &&
			binding.storage == canonicalReleaseStorageRawFreeResult && owner != ""
		if owner == "" || owner != binding.localName && !ownerAlias {
			continue
		}
		if match >= 0 {
			return ir.IRReleasePlanRefV1{}, fmt.Errorf(
				"lower: canonical release lowering %s drop owner %q has ambiguous bindings",
				f.name,
				owner,
			)
		}
		match = index
	}
	if match < 0 {
		return ir.IRReleasePlanRefV1{}, fmt.Errorf(
			"lower: canonical release lowering %s drop owner %q mismatches planned bindings",
			f.name,
			owner,
		)
	}
	release := releases[match]
	f.dropBySource[source] = append(releases[:match], releases[match+1:]...)
	return releasePlanIRRef(release), nil
}

func (f *canonicalReleaseFunction) takeCallPlans(
	pos frontend.Position,
) (
	ir.IRReleasePlanRefV1,
	ir.IRReleasePlanRefV1,
	int,
	bool,
	error,
) {
	if f == nil {
		return ir.IRReleasePlanRefV1{}, ir.IRReleasePlanRefV1{}, 0, false, nil
	}
	source := releaseSource(pos)
	consumes := f.consumeBySource[source]
	produces := f.produceBySource[source]
	consumeRef := ir.IRReleasePlanRefV1{}
	if len(consumes) > 0 {
		consumeRef = releasePlanIRRef(consumes[0])
		f.consumeBySource[source] = consumes[1:]
	}
	produceRef := ir.IRReleasePlanRefV1{}
	produceTokenLocal := 0
	hasProduceToken := false
	if len(produces) > 0 {
		produceRef = releasePlanIRRef(produces[0])
		binding, tokenLocal, ok := f.bindingForRef(produceRef)
		if !ok {
			return ir.IRReleasePlanRefV1{}, ir.IRReleasePlanRefV1{}, 0, false,
				canonicalReleaseUnsupported(f.name, "call result token local")
		}
		switch binding.storage {
		case canonicalReleaseStorageAllocation:
			produceTokenLocal = tokenLocal
			hasProduceToken = true
		case canonicalReleaseStorageIsland, canonicalReleaseStorageRawAllocator,
			canonicalReleaseStorageRawAllocation,
			canonicalReleaseStorageRawFreeResult:
			// Island capabilities and runtime-owned raw records carry their own
			// authority and have no semantic allocation-token sidecar.
		default:
			if !binding.composite {
				return ir.IRReleasePlanRefV1{}, ir.IRReleasePlanRefV1{}, 0, false,
					canonicalReleaseUnsupported(f.name, "call result storage")
			}
			// Composite result tokens are captured one leaf at a time from the
			// authenticated CallABI result lanes.
		}
		f.produceBySource[source] = produces[1:]
	}
	return consumeRef, produceRef, produceTokenLocal, hasProduceToken, nil
}

func (f *canonicalReleaseFunction) takeTransfer(
	owner string,
	pos frontend.Position,
) (ir.IRReleasePlanRefV1, error) {
	if f == nil {
		return ir.IRReleasePlanRefV1{}, nil
	}
	source := releaseSource(pos)
	releases := f.transferBySource[source]
	if len(releases) == 0 {
		return ir.IRReleasePlanRefV1{}, nil
	}
	release := releases[0]
	binding := f.bindings[release.BindingID]
	if owner != "" && owner != binding.localName &&
		!strings.HasPrefix(binding.localName, owner+".") &&
		!f.aggregateAliasesBindingV1(owner, binding.localName) {
		return ir.IRReleasePlanRefV1{}, fmt.Errorf(
			"lower: canonical release lowering %s transfer owner %q mismatches binding %q",
			f.name,
			owner,
			binding.localName,
		)
	}
	f.transferBySource[source] = releases[1:]
	return releasePlanIRRef(release), nil
}

func (f *canonicalReleaseFunction) takeAssignmentRelease(
	targetOwner string,
	sourceOwner string,
	pos frontend.Position,
) (canonicalAssignmentRelease, error) {
	if f == nil {
		return canonicalAssignmentRelease{}, nil
	}
	source := releaseSource(pos)
	drops := f.dropBySource[source]
	transfers := f.transferBySource[source]
	produces := f.produceBySource[source]
	if strings.Contains(targetOwner, ".") {
		return f.takeThrowingHeapFieldAssignmentV4(targetOwner, pos)
	}
	if len(produces) > 0 && strings.HasPrefix(
		f.bindings[produces[0].BindingID].localName, targetOwner+".",
	) {
		return canonicalAssignmentRelease{}, nil
	}
	for _, produce := range produces {
		binding := f.bindings[produce.BindingID]
		if binding.composite {
			return canonicalAssignmentRelease{}, nil
		}
	}
	for _, transfer := range transfers {
		if f.bindings[transfer.BindingID].composite {
			return canonicalAssignmentRelease{}, nil
		}
	}
	if len(drops) == 0 && len(transfers) == 0 && len(produces) == 0 {
		return canonicalAssignmentRelease{}, nil
	}
	if f.onlyOwnerLeafDropsV1(targetOwner, drops) && len(transfers) == 0 && len(produces) == 0 {
		// A sum overwrite whose new case holds no leaves only retires the
		// old leaves; emitOwnerLeafDropsV1 lowers them after the RHS.
		return canonicalAssignmentRelease{}, nil
	}
	if len(transfers) == 0 && len(produces) == 0 &&
		f.closureAggregateOverwriteDropsV10(targetOwner, pos, drops) {
		return canonicalAssignmentRelease{closureOverwriteDropsV10: true}, nil
	}
	if len(transfers) == 0 && len(produces) == 0 &&
		f.collectionOverwriteDropsV9(targetOwner, pos, drops) {
		return canonicalAssignmentRelease{collectionOverwriteDropsV9: true}, nil
	}
	if release, ok := f.takeReinitAfterMoveReleaseV16(
		targetOwner, sourceOwner, source, drops, transfers, produces,
	); ok {
		return release, nil
	}
	if targetOwner == "" || len(drops) != 1 || len(transfers) != 1 ||
		len(produces) != 1 {
		return canonicalAssignmentRelease{}, canonicalReleaseUnsupported(
			f.name,
			"non-leaf assignment release",
		)
	}
	dropBinding := f.bindings[drops[0].BindingID]
	transferBinding := f.bindings[transfers[0].BindingID]
	produceBinding := f.bindings[produces[0].BindingID]
	expectedTransferOwner := targetOwner
	if sourceOwner != "" {
		expectedTransferOwner = sourceOwner
	}
	if dropBinding.storage != canonicalReleaseStorageAllocation ||
		transferBinding.storage != canonicalReleaseStorageAllocation ||
		produceBinding.storage != canonicalReleaseStorageAllocation ||
		dropBinding.localName != targetOwner ||
		transferBinding.localName != expectedTransferOwner ||
		produceBinding.localName != targetOwner ||
		dropBinding.local != produceBinding.local {
		return canonicalAssignmentRelease{}, canonicalReleaseUnsupported(
			f.name,
			"assignment release binding",
		)
	}
	dropTokenLocal, dropOK := f.tokenLocals[dropBinding.tokenValueID]
	transferTokenLocal, transferOK := f.tokenLocals[transferBinding.tokenValueID]
	produceTokenLocal, produceOK := f.tokenLocals[produceBinding.tokenValueID]
	if !dropOK || !transferOK || !produceOK {
		return canonicalAssignmentRelease{}, canonicalReleaseUnsupported(
			f.name,
			"assignment release token local",
		)
	}
	f.dropBySource[source] = drops[1:]
	f.transferBySource[source] = transfers[1:]
	f.produceBySource[source] = produces[1:]
	return canonicalAssignmentRelease{
		dropRef:            releasePlanIRRef(drops[0]),
		transferRef:        releasePlanIRRef(transfers[0]),
		produceRef:         releasePlanIRRef(produces[0]),
		dropTokenLocal:     dropTokenLocal,
		transferTokenLocal: transferTokenLocal,
		produceTokenLocal:  produceTokenLocal,
		bindingLocal:       produceBinding.local,
	}, nil
}

func (f *canonicalReleaseFunction) installTokenLocals(l *lowerer) error {
	if f == nil {
		return nil
	}
	if l == nil {
		return fmt.Errorf("lower: canonical release lowering missing lowerer")
	}
	values := make([]string, 0, len(f.bindings))
	seen := make(map[string]struct{}, len(f.bindings))
	for _, binding := range f.bindings {
		if binding.composite {
			for _, token := range binding.binding.Tokens {
				if binding.entry {
					if _, ok := f.tokenLocals[token.TokenValueID]; !ok {
						return canonicalReleaseUnsupported(
							f.name,
							"composite parameter physical token local",
						)
					}
					continue
				}
				if _, duplicate := seen[token.TokenValueID]; duplicate {
					continue
				}
				seen[token.TokenValueID] = struct{}{}
				values = append(values, token.TokenValueID)
			}
			continue
		}
		if binding.tokenValueID == "" {
			continue
		}
		if binding.entry {
			tokenLocal, ok := f.tokenLocals[binding.tokenValueID]
			if !ok {
				return canonicalReleaseUnsupported(
					f.name,
					"owned parameter physical token local",
				)
			}
			f.tokenLocals[binding.tokenValueID] = tokenLocal
			continue
		}
		if _, duplicate := seen[binding.tokenValueID]; duplicate {
			continue
		}
		seen[binding.tokenValueID] = struct{}{}
		values = append(values, binding.tokenValueID)
	}
	sort.Strings(values)
	for _, valueID := range values {
		f.tokenLocals[valueID] = l.allocScratchSlots(1)
	}
	// Rebinding an owner changes its token in the same physical slot. In a
	// loop, either birth can reach a release site. RHS temporaries have their
	// own value names and keep separate tokens until the assignment completes.
	storageTokens := map[string]int{}
	bindings := make([]canonicalReleaseBinding, 0, len(f.bindings))
	for _, binding := range f.bindings {
		bindings = append(bindings, binding)
	}
	sort.Slice(bindings, func(i, j int) bool {
		if bindings[i].entry != bindings[j].entry {
			return bindings[i].entry
		}
		return bindings[i].binding.ID < bindings[j].binding.ID
	})
	for _, binding := range bindings {
		_, owner, _ := strings.Cut(binding.binding.ValueID, ":")
		if binding.composite {
			for _, tokenBinding := range binding.binding.Tokens {
				key := owner + "\x00" + tokenBinding.LeafPath
				if token, found := storageTokens[key]; found {
					f.tokenLocals[tokenBinding.TokenValueID] = token
				} else {
					storageTokens[key] = f.tokenLocals[tokenBinding.TokenValueID]
				}
			}
			continue
		}
		if binding.tokenValueID == "" {
			continue
		}
		if token, found := storageTokens[owner]; found {
			f.tokenLocals[binding.tokenValueID] = token
		} else {
			storageTokens[owner] = f.tokenLocals[binding.tokenValueID]
		}
	}
	f.registerGuardedStructMovedEnumTokensV13(l)
	f.shareInoutGuardedEnumWritebackTokensV13()
	for id, binding := range f.bindings {
		if !binding.composite || binding.entry {
			continue
		}
		if leaves, handled, err := f.heapEnumReturnChainLeavesV12(binding); handled {
			if err != nil {
				return err
			}
			binding.leaves = leaves
			f.bindings[id] = binding
			continue
		}
		leaves, err := resolveCanonicalStructReleaseLeaves(
			binding.binding,
			binding.local,
			f.types,
			f.descriptors,
			f.tokenLocals,
			f.dropStateLocals,
		)
		if err != nil {
			return fmt.Errorf(
				"lower: canonical release lowering %s resolve composite: %w",
				f.name,
				err,
			)
		}
		binding.leaves = leaves
		f.bindings[id] = binding
	}
	return f.bindNestedConsumedParamEntriesV2(l)
}

// ownsTokenLocal reports whether a function local is the owner token of one of
// this plan's release bindings.
//
// Such a local is the plan's own state. The plan installs it at the
// allocation's birth and retires it at the matching drop or cleanup, and the
// runtime rejects a release whose token is zero or malformed. Anything that
// writes to it behind the plan's back therefore turns a planned release into a
// fatal MEMRT2003 at run time, so the trackers that keep their own scratch
// tokens have to be able to tell the plan's locals apart from their own.
// ownerTokenLocalForAggregateFieldV1 names the token local the plan holds for
// the one owned field inside an aggregate.
//
// The plan takes that local out of islandSliceOwnerTokens as soon as the
// aggregate is bound: the sweep over the new local's subtree hands the claim
// to the plan, which is what keeps the two trackers from writing one slot. So
// a call that consumes the aggregate cannot find the token where island owner
// queries look, and has to ask the plan instead -- which answers by the field
// path it bound the claim under.
//
// Exactly one such binding is the shape both halves of the sink admit. None
// means this local carries no claim, and more than one means a shape no proof
// has spoken for; both are refused rather than guessed at.
func (f *canonicalReleaseFunction) ownerTokenLocalForAggregateFieldV1(
	path string,
) (int, bool) {
	if f == nil || path == "" {
		return 0, false
	}
	prefix := path + "."
	found := 0
	local := 0
	for _, binding := range f.bindings {
		if !strings.HasPrefix(binding.localName, prefix) {
			continue
		}
		tokenLocal, ok := f.tokenLocals[binding.tokenValueID]
		if !ok {
			return 0, false
		}
		found++
		local = tokenLocal
	}
	if found != 1 {
		return 0, false
	}
	return local, true
}

func (f *canonicalReleaseFunction) ownsTokenLocal(tokenLocal int) bool {
	if f == nil || tokenLocal < 0 {
		return false
	}
	for _, candidate := range f.tokenLocals {
		if candidate == tokenLocal {
			return true
		}
	}
	for _, binding := range f.bindings {
		for _, leaf := range binding.leaves {
			if leaf.tokenLocal == tokenLocal {
				return true
			}
		}
	}
	return false
}

func (f *canonicalReleaseFunction) bindingForRef(
	ref ir.IRReleasePlanRefV1,
) (canonicalReleaseBinding, int, bool) {
	if f == nil || ref.BindingID == "" {
		return canonicalReleaseBinding{}, 0, false
	}
	binding, ok := f.bindings[ref.BindingID]
	if !ok {
		return canonicalReleaseBinding{}, 0, false
	}
	if binding.storage != canonicalReleaseStorageAllocation {
		return binding, 0, true
	}
	tokenLocal, ok := f.tokenLocals[binding.tokenValueID]
	return binding, tokenLocal, ok
}

func (f *canonicalReleaseFunction) compositeConsumeLeafForRef(
	ref ir.IRReleasePlanRefV1,
) (canonicalReleaseLeaf, bool) {
	if f == nil || ref.PlanID == "" {
		return canonicalReleaseLeaf{}, false
	}
	path := f.consumeLeafByPlan[ref.PlanID]
	binding, ok := f.bindings[ref.BindingID]
	if !ok || !binding.composite || path == "" {
		return canonicalReleaseLeaf{}, false
	}
	return heapSumReleaseLeafV12(binding, path)
}

func (f *canonicalReleaseFunction) cleanup(
	edge string,
	pos frontend.Position,
) []allocplan.ReleasePlanV1 {
	if f == nil {
		return nil
	}
	source := releaseCleanupSource(edge, pos)
	releases := f.cleanupBySource[source]
	delete(f.cleanupBySource, source)
	return releases
}

func (f *canonicalReleaseFunction) appendOwnedParams(
	out []ir.IROwnedParam,
) []ir.IROwnedParam {
	if f == nil {
		return out
	}
	bindings := make([]canonicalReleaseBinding, 0, len(f.bindings))
	for _, binding := range f.bindings {
		if binding.entry {
			bindings = append(bindings, binding)
		}
	}
	sort.Slice(bindings, func(i, j int) bool {
		if bindings[i].local != bindings[j].local {
			return bindings[i].local < bindings[j].local
		}
		return bindings[i].binding.ID < bindings[j].binding.ID
	})
	for _, binding := range bindings {
		if binding.composite {
			for _, leaf := range binding.leaves {
				out = append(out, ir.IROwnedParam{
					Local:           leaf.local,
					LayoutID:        "layout:owned-allocation:v2",
					OwnershipDomain: ir.IROwnershipDomainHeap,
					ReleaseKind:     ir.IRReleaseKindWorkerSpanHeapV2,
					ReleaseBinding: ir.IRReleaseBindingRefV1{
						BindingID:     binding.binding.ID,
						BindingDigest: binding.binding.Digest,
						DescriptorID:  binding.binding.DescriptorID,
						LeafPath:      leaf.path,
					},
					OwnerTokenLocal: leaf.tokenLocal,
					HasOwnerToken:   true,
				})
			}
			continue
		}
		param := ir.IROwnedParam{
			Local: binding.local,
			ReleaseBinding: ir.IRReleaseBindingRefV1{
				BindingID:     binding.binding.ID,
				BindingDigest: binding.binding.Digest,
				DescriptorID:  binding.binding.DescriptorID,
			},
		}
		if binding.guardedParam != nil {
			param.GuardedRootLocal = binding.guardedRootLocal
			param.GuardedRootDescriptor = binding.guardedParam.rootDescriptorID
			param.GuardedParamIndex = binding.guardedParam.paramIndex
			param.Guards = slices.Clone(binding.guardedIRGuards)
		}
		switch binding.storage {
		case canonicalReleaseStorageIsland:
			param.LayoutID = "layout:island:v1"
			param.OwnershipDomain = ir.IROwnershipDomainIsland
			param.ReleaseKind = ir.IRReleaseKindIslandMappingV1
		case canonicalReleaseStorageAllocation:
			param.LayoutID = "layout:owned-allocation:v2"
			param.OwnershipDomain = ir.IROwnershipDomainHeap
			param.ReleaseKind = ir.IRReleaseKindWorkerSpanHeapV2
			param.OwnerTokenLocal = f.tokenLocals[binding.tokenValueID]
			param.HasOwnerToken = true
		case canonicalReleaseStorageRawAllocator:
			param.LayoutID = "layout:raw-allocator:v1"
			param.OwnershipDomain = ir.IROwnershipDomainHeap
			param.ReleaseKind = ir.IRReleaseKindMemoryRuntimeV2
		case canonicalReleaseStorageRawAllocation:
			param.LayoutID = "layout:memory-raw-allocation:v1"
			param.OwnershipDomain = ir.IROwnershipDomainHeap
			param.ReleaseKind = ir.IRReleaseKindMemoryRuntimeV2
		}
		out = append(out, param)
	}
	return out
}

func (f *canonicalReleaseFunction) validateIR(fn ir.IRFunc) error {
	if f == nil {
		return nil
	}
	if err := f.validateIslandCollectionIRV12(fn); err != nil {
		return err
	}
	if err := f.validateReinitAfterMoveIRV16(fn); err != nil {
		return err
	}
	if err := f.validateHeapEnumReplacementsV10c(fn); err != nil {
		return err
	}
	if err := f.validateCollectionOptionalIRV4(fn); err != nil {
		return err
	}
	if err := f.validateCollectionNestedIRV7(fn); err != nil {
		return err
	}
	if err := f.validateCollectionEnumIRV7(fn); err != nil {
		return err
	}
	if f.loopCurrentOwnerV1 != nil {
		return f.validateLoopCurrentOwnerIRV1(fn)
	}
	for index, instr := range fn.Instrs {
		want, expected := f.guardedCallTransports[index]
		got := instr.GuardedConsumeTransportV2
		if instr.HasGuardedConsumeTransportV2 != expected ||
			expected && (instr.Kind != ir.IRCall ||
				got.CallIndex != want.CallIndex ||
				got.ParamIndex != want.ParamIndex ||
				got.SourceRootName != want.SourceRootName ||
				got.SourceRootType != want.SourceRootType ||
				got.SourceRootLocal != want.SourceRootLocal ||
				got.SourceLoadIndex != want.SourceLoadIndex ||
				got.RootSlots != want.RootSlots ||
				got.ArgRootSlot != want.ArgRootSlot ||
				got.RootDescriptor != want.RootDescriptor ||
				!slices.Equal(got.Tokens, want.Tokens) ||
				!ir.VerifyGuardedConsumeTransportV2(fn, index, got)) {
			return canonicalReleaseUnsupported(f.name,
				"guarded consumed call source witness changed")
		}
	}
	for index := range f.guardedCallTransports {
		if index < 0 || index >= len(fn.Instrs) {
			return canonicalReleaseUnsupported(f.name,
				"guarded consumed call source witness missing")
		}
	}
	entryBindings := make(map[string]canonicalReleaseBinding)
	type compositeEntryLeaf struct {
		binding canonicalReleaseBinding
		leaf    canonicalReleaseLeaf
	}
	compositeEntries := make(map[int]compositeEntryLeaf)
	for _, binding := range f.bindings {
		if binding.entry {
			if binding.composite {
				for _, leaf := range binding.leaves {
					compositeEntries[leaf.local] = compositeEntryLeaf{
						binding: binding,
						leaf:    leaf,
					}
				}
			} else {
				entryBindings[binding.binding.ID] = binding
			}
		}
	}
	if len(fn.OwnedParams) != len(entryBindings)+len(compositeEntries) {
		return fmt.Errorf(
			"lower: canonical release lowering %s owned param count mismatch",
			fn.Name,
		)
	}
	seenEntries := make(map[string]bool, len(entryBindings))
	for _, param := range fn.OwnedParams {
		if composite, ok := compositeEntries[param.Local]; ok {
			valid := param.ReleaseBinding == (ir.IRReleaseBindingRefV1{
				BindingID:     composite.binding.binding.ID,
				BindingDigest: composite.binding.binding.Digest,
				DescriptorID:  composite.binding.binding.DescriptorID,
				LeafPath:      composite.leaf.path,
			}) && param.LayoutID == "layout:owned-allocation:v2" &&
				param.OwnershipDomain == ir.IROwnershipDomainHeap &&
				param.ReleaseKind == ir.IRReleaseKindWorkerSpanHeapV2 &&
				param.HasOwnerToken &&
				param.OwnerTokenLocal == composite.leaf.tokenLocal
			if !valid {
				return fmt.Errorf(
					"lower: canonical release lowering %s composite owned param mismatch",
					fn.Name,
				)
			}
			continue
		}
		binding, ok := entryBindings[param.ReleaseBinding.BindingID]
		valid := ok && !seenEntries[param.ReleaseBinding.BindingID] &&
			param.Local == binding.local &&
			param.ReleaseBinding == (ir.IRReleaseBindingRefV1{
				BindingID:     binding.binding.ID,
				BindingDigest: binding.binding.Digest,
				DescriptorID:  binding.binding.DescriptorID,
			})
		if ok {
			seenEntries[param.ReleaseBinding.BindingID] = true
		}
		if binding.guardedParam != nil {
			valid = valid && param.GuardedRootLocal == binding.guardedRootLocal &&
				param.GuardedRootDescriptor == binding.guardedParam.rootDescriptorID &&
				param.GuardedParamIndex == binding.guardedParam.paramIndex &&
				slices.Equal(param.Guards, binding.guardedIRGuards)
		} else {
			valid = valid && param.GuardedRootDescriptor == "" && len(param.Guards) == 0
		}
		if valid && binding.storage == canonicalReleaseStorageIsland {
			valid = param.LayoutID == "layout:island:v1" &&
				param.OwnershipDomain == ir.IROwnershipDomainIsland &&
				param.ReleaseKind == ir.IRReleaseKindIslandMappingV1 &&
				!param.HasOwnerToken
		}
		if valid && binding.storage == canonicalReleaseStorageAllocation {
			tokenLocal, tokenOK := f.tokenLocals[binding.tokenValueID]
			valid = tokenOK && param.LayoutID == "layout:owned-allocation:v2" &&
				param.OwnershipDomain == ir.IROwnershipDomainHeap &&
				param.ReleaseKind == ir.IRReleaseKindWorkerSpanHeapV2 &&
				param.HasOwnerToken && param.OwnerTokenLocal == tokenLocal
		}
		if valid && binding.storage == canonicalReleaseStorageRawAllocator {
			valid = param.LayoutID == "layout:raw-allocator:v1" &&
				param.OwnershipDomain == ir.IROwnershipDomainHeap &&
				param.ReleaseKind == ir.IRReleaseKindMemoryRuntimeV2 &&
				!param.HasOwnerToken
		}
		if valid && binding.storage == canonicalReleaseStorageRawAllocation {
			valid = param.LayoutID == "layout:memory-raw-allocation:v1" &&
				param.OwnershipDomain == ir.IROwnershipDomainHeap &&
				param.ReleaseKind == ir.IRReleaseKindMemoryRuntimeV2 &&
				!param.HasOwnerToken
		}
		if !valid {
			return fmt.Errorf(
				"lower: canonical release lowering %s owned param binding mismatch",
				fn.Name,
			)
		}
	}
	type counts struct {
		produce  int
		consume  int
		drop     int
		release  int
		transfer int
	}
	actual := make(map[string]counts, len(f.expected))
	for index, instr := range fn.Instrs {
		original := instr
		if !f.islandResultPlansMatchV2(index, instr) {
			return canonicalReleaseUnsupported(f.name, "Island result slot authority changed")
		}
		type extraPlan struct {
			ref   ir.IRReleasePlanRefV1
			role  plir.ReleaseUseRole
			token *int
			leaf  bool
		}
		extras := []extraPlan{
			{ref: instr.ReleaseConsumePlan, role: plir.ReleaseUseConsume},
			{ref: instr.ReleaseProducePlan, role: plir.ReleaseUseProduce},
			{ref: instr.ReleaseTransferPlan, role: plir.ReleaseUseTransfer},
		}
		site := f.leafPlanSites[index]
		if len(site.leaves) != 0 && (site.kind != instr.Kind || site.name != instr.Name ||
			site.source != releaseSource(instr.Pos) || site.callABI != instr.CallABIDigest) {
			return canonicalReleaseUnsupported(f.name, "leaf plan instruction mismatch")
		}
		for _, leaf := range site.leaves {
			token := leaf.TokenLocal
			extra := extraPlan{ref: leaf.Plan, role: plir.ReleaseUseRole(leaf.Plan.Role), leaf: true}
			if f.bindings[leaf.Plan.BindingID].storage != canonicalReleaseStorageIsland {
				extra.token = &token
			}
			extras = append(extras, extra)
		}
		for _, extra := range extras {
			instr = original
			if extra.leaf {
				// Primary token fields describe the primary owner only. An
				// additional Island carries its capability without a sidecar.
				instr.HasOwnerToken = false
				instr.HasConsumeOwnerToken = false
			}
			if extra.token != nil {
				instr.HasOwnerToken = true
				instr.OwnerTokenLocal = *extra.token
				instr.HasConsumeOwnerToken = true
				instr.ConsumeOwnerTokenLocal = *extra.token
				f.decorateErasedClosureExtraConsumeV10(&instr, extra.ref)
			}
			if extra.ref == (ir.IRReleasePlanRefV1{}) {
				continue
			}
			release, ok := f.expected[extra.ref.PlanID]
			kindOK := extra.role == plir.ReleaseUseConsume &&
				(instr.Kind == ir.IRCall || instr.Kind == ir.IRMemoryRawFreeV1 ||
					instr.Kind == ir.IRIslandReset) ||
				extra.role == plir.ReleaseUseProduce &&
					(instr.Kind == ir.IRCall || instr.Kind == ir.IRStoreLocal ||
						instr.Kind == ir.IRCollectionTakeV1 ||
						instr.Kind == ir.IRMemoryRawAllocatorV1 ||
						instr.Kind == ir.IRMemoryRawAllocateV1 ||
						instr.Kind == ir.IRMemoryRawFreeV1 || instr.Kind == ir.IRIslandReset) ||
				extra.role == plir.ReleaseUseTransfer &&
					(instr.Kind == ir.IRReturn || instr.Kind == ir.IRLoadLocal ||
						instr.Kind == ir.IRCollectionPutV1)
			if !ok || extra.ref != releasePlanIRRef(release) ||
				release.Role != extra.role || !kindOK {
				return fmt.Errorf(
					"lower: canonical release lowering %s instr %d transfer ref mismatch",
					fn.Name,
					index,
				)
			}
			count := actual[extra.ref.PlanID]
			switch extra.role {
			case plir.ReleaseUseProduce:
				binding, tokenLocal, tokenOK := f.bindingForRef(extra.ref)
				validProduce := tokenOK &&
					binding.storage == canonicalReleaseStorageAllocation &&
					instr.HasOwnerToken && instr.OwnerTokenLocal == tokenLocal &&
					(instr.Kind != ir.IRStoreLocal || instr.Local == tokenLocal)
				if binding.storage == canonicalReleaseStorageIsland {
					validProduce = !instr.HasOwnerToken &&
						(f.islandCallMatchesV2(fn, index, instr, release) &&
							f.islandProduceMatchesV2(fn, index, binding, extra.ref) ||
							instr.Kind == ir.IRStoreLocal && index > 0 &&
								f.nestedIslandActiveMoveAtV2(fn, index-1))
				}
				if len(binding.heapResultGuards) != 0 {
					validProduce = validProduce && f.conditionalHeapResultProducedV2(fn, index, binding)
				}
				if canonicalReleaseStorageIsRawV1(binding.storage) {
					validKind := binding.storage == canonicalReleaseStorageRawAllocator &&
						instr.Kind == ir.IRMemoryRawAllocatorV1 ||
						binding.storage == canonicalReleaseStorageRawAllocation &&
							instr.Kind == ir.IRMemoryRawAllocateV1 ||
						binding.storage == canonicalReleaseStorageRawFreeResult &&
							instr.Kind == ir.IRMemoryRawFreeV1
					validProduce = validKind && !instr.HasOwnerToken &&
						canonicalReleaseBindingRangeStoredAfter(fn, index, binding)
				}
				if binding.composite && instr.Kind == ir.IRCall {
					validProduce = !instr.HasOwnerToken &&
						canonicalCompositeResultTokensStoredAfter(fn, index, binding)
					validProduce = validProduce || !instr.HasOwnerToken &&
						f.throwingHeapSumFrameStoredV12(fn, index, binding)
					validProduce = validProduce || !instr.HasOwnerToken &&
						f.throwingSingleHeapSumStoredV3(fn, index, binding)
					validProduce = validProduce || !instr.HasOwnerToken &&
						f.throwingOptionalCatchStoredV14(fn, index, binding)
					validProduce = validProduce || f.matchesSendTypedIRProofV2(
						fn, index, extra.ref, plir.ReleaseUseProduce)
				}
				if binding.composite && instr.Kind == ir.IRStoreLocal && index > 0 {
					transferRef := fn.Instrs[index-1].ReleaseTransferPlan
					transfer, found := f.expected[transferRef.PlanID]
					from := f.bindings[transfer.BindingID]
					validProduce = found && transfer.Role == plir.ReleaseUseTransfer &&
						canonicalCompositeTokenMoveAt(fn, index-1, from, binding)
				}
				validProduce = validProduce || f.optionalRootProduceAtV2(fn, index, binding, extra.ref)
				validProduce = validProduce ||
					f.globalOwnedImageStringProduceAtV12(fn, index, binding, extra.ref)
				validProduce = validProduce || f.collectionEnumBirthAtV7(fn, index, binding, extra.ref)
				validProduce = validProduce || f.collectionEnumTakeAtV8(fn, index, binding, extra.ref)
				validProduce = validProduce || f.islandCollectionPlanAtV12(
					fn, index, binding, extra.ref, plir.ReleaseUseProduce,
				)
				validProduce = validProduce || f.collectionOptionalPlanAtV4(
					fn, index, binding, extra.ref, plir.ReleaseUseProduce,
				)
				if handled, proved := f.throwingHeapStructCatchStoredV4(fn, index, binding); handled {
					validProduce = validProduce && proved
				}
				if !validProduce {
					return fmt.Errorf(
						"lower: canonical release lowering %s call produce token mismatch",
						fn.Name,
					)
				}
				if instr.Kind == ir.IRStoreLocal &&
					!f.globalOwnedImageStringProduceAtV12(fn, index, binding, extra.ref) &&
					!f.optionalRootProduceAtV2(fn, index, binding, extra.ref) &&
					!f.collectionEnumBirthAtV7(fn, index, binding, extra.ref) {
					if index == 0 {
						return fmt.Errorf(
							"lower: canonical release lowering %s assignment produce lacks transfer",
							fn.Name,
						)
					}
					transferRef := fn.Instrs[index-1].ReleaseTransferPlan
					if transferRef.PlanID == "" ||
						transferRef.ActionID != extra.ref.ActionID ||
						transferRef.ActionSource != extra.ref.ActionSource {
						return fmt.Errorf(
							"lower: canonical release lowering %s assignment produce/transfer mismatch",
							fn.Name,
						)
					}
				}
				count.produce++
			case plir.ReleaseUseConsume:
				binding, tokenLocal, tokenOK := f.bindingForRef(extra.ref)
				validToken := binding.storage == canonicalReleaseStorageIsland &&
					!instr.HasConsumeOwnerToken && f.islandCallMatchesV2(fn, index, instr, release)
				if binding.storage == canonicalReleaseStorageAllocation {
					validToken = tokenOK && instr.HasConsumeOwnerToken &&
						instr.ConsumeOwnerTokenLocal == tokenLocal
				}
				if binding.storage == canonicalReleaseStorageRawAllocation {
					validToken = instr.Kind == ir.IRMemoryRawFreeV1 &&
						!instr.HasConsumeOwnerToken
				}
				if handled, valid := f.heapEnumConstructorCallTokensV12(
					fn, index, extra.ref,
				); handled {
					validToken = validToken && valid
				}
				if binding.composite {
					leaf, leafOK := f.compositeConsumeLeafForRef(extra.ref)
					validToken = leafOK && instr.Kind == ir.IRCall &&
						instr.HasConsumeOwnerToken &&
						instr.ConsumeOwnerTokenLocal == leaf.tokenLocal &&
						instr.ReleaseLeafPath == leaf.path &&
						instr.ReleaseLeafDescriptor == leaf.descriptorID
					validToken = validToken || f.matchesSendTypedIRProofV2(
						fn, index, extra.ref, plir.ReleaseUseConsume)
					if whole, valid := f.erasedClosureWholeCallTokensV10(fn, index, extra.ref); whole {
						validToken = validToken && valid
					}
					if whole, valid := f.heapSumWholeCallTokensV10c(fn, index, extra.ref); whole {
						validToken = validToken && valid
					}
				}
				if f.operations[extra.ref.ActionID].SendTypedOwnedV2 != nil {
					validToken = validToken && f.matchesSendTypedIRProofV2(
						fn, index, extra.ref, plir.ReleaseUseConsume)
				}
				if !validToken {
					return fmt.Errorf(
						"lower: canonical release lowering %s call consume token mismatch",
						fn.Name,
					)
				}
				count.consume++
			case plir.ReleaseUseTransfer:
				binding, tokenLocal, tokenOK := f.bindingForRef(extra.ref)
				if instr.Kind == ir.IRCollectionPutV1 &&
					!f.collectionOptionalPlanAtV4(
						fn, index, binding, extra.ref, plir.ReleaseUseTransfer,
					) &&
					!f.collectionEnumPlanAtV7(fn, index, binding, extra.ref) &&
					!f.islandCollectionPlanAtV12(
						fn, index, binding, extra.ref, plir.ReleaseUseTransfer,
					) &&
					(!tokenOK || binding.storage != canonicalReleaseStorageAllocation ||
						!instr.HasOwnerToken || instr.OwnerTokenLocal != tokenLocal) {
					return fmt.Errorf(
						"lower: canonical release lowering %s collection transfer token mismatch",
						fn.Name,
					)
				}
				if instr.Kind == ir.IRLoadLocal &&
					binding.composite {
					if index+1 >= len(fn.Instrs) {
						return fmt.Errorf(
							"lower: canonical release lowering %s composite transfer lacks produce",
							fn.Name,
						)
					}
					produceRef := fn.Instrs[index+1].ReleaseProducePlan
					produce, found := f.expected[produceRef.PlanID]
					to := f.bindings[produce.BindingID]
					if !found || produce.Role != plir.ReleaseUseProduce ||
						!canonicalCompositeTokenMoveAt(fn, index, binding, to) &&
							!f.optionalRootCompositeTransferAtV16(fn, index, binding) {
						return fmt.Errorf(
							"lower: canonical release lowering %s composite transfer token mismatch",
							fn.Name,
						)
					}
				} else if instr.Kind == ir.IRLoadLocal &&
					binding.storage == canonicalReleaseStorageIsland &&
					!f.nestedIslandActiveMoveAtV2(fn, index) {
					return fmt.Errorf(
						"lower: canonical release lowering %s active Island transfer mismatch",
						fn.Name,
					)
				} else if instr.Kind == ir.IRLoadLocal &&
					binding.storage != canonicalReleaseStorageIsland &&
					(!tokenOK || binding.storage != canonicalReleaseStorageAllocation ||
						!instr.HasOwnerToken || instr.OwnerTokenLocal != tokenLocal ||
						instr.Local != tokenLocal) {
					return fmt.Errorf(
						"lower: canonical release lowering %s assignment transfer token mismatch",
						fn.Name,
					)
				}
				if instr.Kind == ir.IRReturn {
					validToken := binding.storage == canonicalReleaseStorageIsland &&
						!instr.HasOwnerToken && f.islandReturnMatchesV2(fn, index, binding, extra.ref)
					if binding.storage == canonicalReleaseStorageAllocation {
						validToken = tokenOK && instr.HasOwnerToken &&
							instr.OwnerTokenLocal == tokenLocal
					}
					if handled, valid := f.heapEnumConstructorReturnMatchesV12(
						fn, index, binding, extra.ref,
					); handled {
						validToken = validToken && valid
					}
					if canonicalReleaseStorageIsRawV1(binding.storage) {
						validToken = !instr.HasOwnerToken
					}
					if !validToken {
						validToken = f.singleSumPayloadReturnMatchesV3(fn, index, binding, extra.ref)
					}
					if !validToken {
						validToken = f.optionalConsumeReturnMatchesV4(fn, index, binding, extra.ref)
					}
					if !validToken {
						validToken = f.instantiatedOwnedConstructorReturnMatchesV12(
							fn, index, binding, extra.ref,
						)
					}
					if !validToken {
						validToken = f.heapSumForwardReturnV10c(fn, index, binding, extra.ref)
					}
					if !validToken {
						validToken = f.heapEnumReturnChainReturnMatchesV12(
							fn, index, binding, extra.ref,
						)
					}
					if !validToken {
						return fmt.Errorf(
							"lower: canonical release lowering %s return transfer token mismatch",
							fn.Name,
						)
					}
				}
				if instr.Kind == ir.IRLoadLocal &&
					!f.collectionEnumBirthTransferAtV8(fn, index, extra.ref) {
					if index+1 >= len(fn.Instrs) {
						return fmt.Errorf(
							"lower: canonical release lowering %s assignment transfer lacks produce",
							fn.Name,
						)
					}
					produceRef := fn.Instrs[index+1].ReleaseProducePlan
					if produceRef.PlanID == "" ||
						produceRef.ActionID != extra.ref.ActionID ||
						produceRef.ActionSource != extra.ref.ActionSource {
						return fmt.Errorf(
							"lower: canonical release lowering %s assignment transfer/produce mismatch",
							fn.Name,
						)
					}
				}
				count.transfer++
			}
			actual[extra.ref.PlanID] = count
		}
		instr = original
		if instr.Kind == ir.IRIslandReset && !f.islandResetMatchesV2(fn, index) {
			return canonicalReleaseUnsupported(f.name, "island reset owner-return mismatch")
		}
		ref := instr.ReleasePlan
		if ref == (ir.IRReleasePlanRefV1{}) {
			switch instr.Kind {
			case ir.IRIslandNew, ir.IRMakeSliceU8, ir.IRMakeSliceU16,
				ir.IRMakeSliceI32, ir.IRCollectionMakeV1, ir.IRDropOwned, ir.IRIslandFree,
				ir.IRReleaseAllocation, ir.IRMemoryRawAllocatorDropV1,
				ir.IRMemoryRawDropV1:
				feature := "unannotated owned IR"
				if instr.Kind == ir.IRIslandNew || instr.Kind == ir.IRIslandFree ||
					(instr.Kind == ir.IRDropOwned &&
						instr.OwnershipDomain == ir.IROwnershipDomainIsland) {
					feature = "unannotated island IR"
				}
				return fmt.Errorf(
					"lower: canonical release lowering %s %s at %d",
					fn.Name,
					feature,
					index,
				)
			}
			switch instr.Kind {
			case ir.IRMemoryRawAllocatorV1, ir.IRMemoryRawAllocateV1:
				if instr.ReleaseProducePlan.PlanID == "" {
					return fmt.Errorf(
						"lower: canonical release lowering %s unannotated raw produce IR at %d",
						fn.Name,
						index,
					)
				}
			case ir.IRMemoryRawFreeV1:
				if instr.ReleaseConsumePlan.PlanID == "" ||
					instr.ReleaseProducePlan.PlanID == "" {
					return fmt.Errorf(
						"lower: canonical release lowering %s unannotated raw owner-return IR at %d",
						fn.Name,
						index,
					)
				}
			}
			continue
		}
		release, ok := f.expected[ref.PlanID]
		if !ok || ref != releasePlanIRRef(release) {
			return fmt.Errorf(
				"lower: canonical release lowering %s instr %d release ref mismatch",
				fn.Name,
				index,
			)
		}
		count := actual[ref.PlanID]
		switch release.Role {
		case plir.ReleaseUseProduce:
			binding := f.bindings[release.BindingID]
			validProduce := false
			switch binding.storage {
			case canonicalReleaseStorageIsland:
				validProduce = instr.Kind == ir.IRIslandNew &&
					f.islandCallMatchesV2(fn, index, instr, release) &&
					(canonicalIslandValueStoredAfterV2(fn, index, binding) ||
						f.islandOptionalReplacementStoredV2(fn, index, binding))
			case canonicalReleaseStorageAllocation:
				_, tokenLocal, tokenOK := f.bindingForRef(ref)
				storesBinding := binding.local == -1 &&
					(binding.localName == "$return" || binding.localName == "$throw" ||
						strings.HasPrefix(binding.localName, "$return.") ||
						strings.HasPrefix(binding.localName, "$throw."))
				if !storesBinding {
					storesBinding = index+2 < len(fn.Instrs) &&
						fn.Instrs[index+1].Kind == ir.IRStoreLocal &&
						fn.Instrs[index+1].Local == binding.local+1 &&
						fn.Instrs[index+2].Kind == ir.IRStoreLocal &&
						fn.Instrs[index+2].Local == binding.local
				}
				if !storesBinding {
					storesBinding = canonicalReleaseBindingStoredAfter(
						fn,
						index,
						binding,
					)
				}
				if !storesBinding {
					storesBinding = f.optionalRootBuiltinBirthAtV18(fn, index, binding)
				}
				validProduce = tokenOK && instr.HasOwnerToken &&
					instr.OwnerTokenLocal == tokenLocal &&
					instr.OwnershipDomain == ir.IROwnershipDomainHeap &&
					instr.ReleaseKind == ir.IRReleaseKindWorkerSpanHeapV2 &&
					(instr.Kind == ir.IRMakeSliceU8 ||
						instr.Kind == ir.IRMakeSliceU16 ||
						instr.Kind == ir.IRMakeSliceI32 ||
						instr.Kind == ir.IRCollectionMakeV1) &&
					storesBinding
			}
			if !validProduce {
				return fmt.Errorf(
					"lower: canonical release lowering %s produce local mismatch",
					fn.Name,
				)
			}
			count.produce++
		case plir.ReleaseUseDrop:
			binding := f.bindings[release.BindingID]
			if len(binding.leaves) != 0 {
				leaf, leafOK := canonicalReleaseLeafForPath(
					binding.leaves,
					instr.ReleaseLeafPath,
				)
				if leafOK && (instr.Kind == ir.IRDropOwned || instr.Kind == ir.IRMemoryRawDropV1) &&
					!canonicalReleaseLeafGuardedAtV1(fn, index, leaf) {
					return canonicalReleaseUnsupported(f.name, "composite leaf guard mismatch")
				}
				metadataOK := leafOK &&
					instr.ReleaseLeafDescriptor == leaf.descriptorID &&
					instr.HasOwnerToken &&
					instr.OwnerTokenLocal == leaf.tokenLocal
				if binding.storage == canonicalReleaseStorageRawFreeResult {
					metadataOK = leafOK &&
						leaf.storage == canonicalReleaseStorageRawAllocation &&
						instr.Kind == ir.IRMemoryRawDropV1 &&
						instr.ReleaseLeafDescriptor == leaf.descriptorID &&
						!instr.HasOwnerToken &&
						canonicalReleaseRangeLoadedBefore(
							fn,
							index,
							leaf.local,
							leaf.slots,
						)
					if !metadataOK {
						return fmt.Errorf(
							"lower: canonical release lowering %s raw composite leaf mismatch",
							fn.Name,
						)
					}
					count.drop++
					count.release++
					actual[ref.PlanID] = count
					continue
				}
				switch instr.Kind {
				case ir.IRDropOwned:
					metadataOK = metadataOK && index > 0 &&
						fn.Instrs[index-1].Kind == ir.IRLoadLocal &&
						fn.Instrs[index-1].Local == leaf.local &&
						index+1 < len(fn.Instrs) &&
						fn.Instrs[index+1].Kind == ir.IRReleaseAllocation &&
						fn.Instrs[index+1].ReleasePlan == ref &&
						fn.Instrs[index+1].ReleaseLeafPath == leaf.path &&
						fn.Instrs[index+1].ReleaseLeafDescriptor == leaf.descriptorID
					if metadataOK {
						count.drop++
					}
				case ir.IRReleaseAllocation:
					metadataOK = metadataOK && index > 0 &&
						fn.Instrs[index-1].Kind == ir.IRDropOwned &&
						fn.Instrs[index-1].ReleasePlan == ref &&
						fn.Instrs[index-1].ReleaseLeafPath == leaf.path &&
						fn.Instrs[index-1].ReleaseLeafDescriptor == leaf.descriptorID
					if metadataOK {
						count.release++
					}
				default:
					metadataOK = false
				}
				if !metadataOK {
					return fmt.Errorf(
						"lower: canonical release lowering %s composite leaf mismatch",
						fn.Name,
					)
				}
				actual[ref.PlanID] = count
				continue
			}
			switch instr.Kind {
			case ir.IRMemoryRawAllocatorDropV1:
				if binding.storage != canonicalReleaseStorageRawAllocator ||
					!canonicalReleaseRangeLoadedBefore(fn, index, binding.local, 2) {
					return fmt.Errorf(
						"lower: canonical release lowering %s raw allocator drop mismatch",
						fn.Name,
					)
				}
				count.drop++
				count.release++
			case ir.IRMemoryRawDropV1:
				if binding.storage != canonicalReleaseStorageRawAllocation ||
					!canonicalReleaseRangeLoadedBefore(fn, index, binding.local, 5) {
					return fmt.Errorf(
						"lower: canonical release lowering %s raw allocation drop mismatch",
						fn.Name,
					)
				}
				count.drop++
				count.release++
			case ir.IRDropOwned:
				guardedCleanup := true
				if binding.guardedParam != nil {
					guardedCleanup = strings.HasPrefix(release.ActionID, "cleanup:")
					if guardedCleanup && f.guardedViewV3 != nil {
						guardedCleanup = f.guardedConsumedViewPhysicalV3(fn, index, binding)
					} else if guardedCleanup {
						guardedCleanup = f.guardedConsumedParamCleanupPhysicalV2(fn, index, binding)
					}
				}
				if binding.guardedParam != nil &&
					!guardedCleanup {
					return canonicalReleaseUnsupported(f.name, "guarded consumed parameter cleanup origin")
				}
				viewCleanup := binding.guardedParam != nil && f.guardedView != nil &&
					instr.ReleasePlan.PlanID == f.guardedView.viewDropPlanID
				viewCleanup = viewCleanup || binding.guardedParam != nil &&
					f.guardedViewV3 != nil && binding.binding.ID == f.guardedViewV3.islandBinding &&
					guardedCleanup
				if len(binding.islandGuards) != 0 && !viewCleanup && !canonicalReleaseLeafGuardedAtV1(
					fn, index, canonicalReleaseLeaf{guards: binding.islandGuards}) {
					return canonicalReleaseUnsupported(f.name, "conditional Island guard mismatch")
				}
				if binding.storage == canonicalReleaseStorageIsland &&
					strings.HasPrefix(release.ActionID, "cleanup:") {
					_, early, err := f.nestedIslandActiveFutureDropV2(binding)
					if err != nil || early && !f.nestedIslandActiveEarlyCleanupStoredV2(fn, index, binding) {
						return canonicalReleaseUnsupported(f.name, "nested Island active early cleanup origin")
					}
				}
				if op, found := f.operations[release.ActionID]; found &&
					op.Note == "owned overwrite drops previous value after RHS evaluation" &&
					binding.storage == canonicalReleaseStorageIsland {
					if f.islandOptionalReplacementDroppedV2(fn, index, binding) {
						// Both old-presence paths store the complete direct optional RHS.
					} else if f.islandFieldReplacementStoredV2(fn, index, binding) {
						// The new direct birth stays on the stack until this field is freed.
					} else if f.islandTryReplacementDroppedV2(fn, index, binding) {
						// The success-only result is stored after this predecessor is freed.
					} else if f.hasNestedIslandActiveRootMarkerV2(op, binding) {
						if !f.nestedIslandActiveOverwriteStoredV2(fn, index, binding) {
							return canonicalReleaseUnsupported(
								f.name,
								"nested Island active staging, transfer, or guard store",
							)
						}
					} else {
						none := f.nestedIslandNoneOverwriteStoredV2(fn, index, binding)
						inactive := f.nestedIslandInactiveOverwriteStoredV2(fn, index, binding)
						if none == inactive ||
							!f.nestedIslandZeroRebindMatchesIRV2(op, binding, none) {
							return canonicalReleaseUnsupported(
								f.name,
								"nested Island old producer, zero-owner rebind, or guard store",
							)
						}
					}
				}
				if len(binding.heapResultGuards) != 0 && !canonicalReleaseLeafGuardedAtV1(
					fn, index, canonicalReleaseLeaf{guards: binding.heapResultGuards}) {
					return canonicalReleaseUnsupported(f.name, "conditional heap guard mismatch")
				}
				if err := f.verifyStructOptionalFieldDropV3(fn, index, binding); err != nil {
					return err
				}
				validLoad := index > 0 &&
					fn.Instrs[index-1].Kind == ir.IRLoadLocal &&
					fn.Instrs[index-1].Local == binding.local
				if binding.storage == canonicalReleaseStorageIsland && !validLoad {
					// A field can name the same capability as its lexical owner.
					// Prove the physical copy on every predecessor; annotations
					// alone cannot authorize a different owner's drop.
					validLoad = canonicalIslandInputLocalV2(fn, index, binding.local)
					if !validLoad {
						validLoad = f.islandAliasInputLocalV10(fn, index, binding.local)
					}
				}
				if binding.storage == canonicalReleaseStorageAllocation {
					_, tokenLocal, tokenOK := f.bindingForRef(ref)
					validLoad = tokenOK && instr.HasOwnerToken &&
						instr.OwnerTokenLocal == tokenLocal
					if strings.HasPrefix(release.ActionID, "cleanup:") || len(binding.heapResultGuards) != 0 {
						validLoad = validLoad && index > 0 &&
							fn.Instrs[index-1].Kind == ir.IRLoadLocal &&
							fn.Instrs[index-1].Local == binding.local
					} else {
						validLoad = validLoad && index >= 3 &&
							fn.Instrs[index-3].Kind == ir.IRLoadLocal &&
							fn.Instrs[index-3].Local == binding.local &&
							fn.Instrs[index-2].Kind == ir.IRLoadLocal &&
							fn.Instrs[index-2].Local == binding.local+1 &&
							fn.Instrs[index-1].Kind == ir.IRStoreLocal
					}
					if f.globalOwnedImageRootsV12[binding.localName] &&
						!f.globalOwnedImageStringDropAtV12(fn, index, binding, ref) {
						return canonicalReleaseUnsupported(
							f.name, "global image String inactive release guard",
						)
					}
				}
				if !validLoad {
					return fmt.Errorf(
						"lower: canonical release lowering %s drop local mismatch",
						fn.Name,
					)
				}
				pairKind := ir.IRIslandFree
				if binding.storage == canonicalReleaseStorageAllocation {
					pairKind = ir.IRReleaseAllocation
				}
				if index+1 >= len(fn.Instrs) ||
					fn.Instrs[index+1].Kind != pairKind ||
					fn.Instrs[index+1].ReleasePlan != ref {
					return fmt.Errorf(
						"lower: canonical release lowering %s drop pair mismatch",
						fn.Name,
					)
				}
				count.drop++
			case ir.IRIslandFree, ir.IRReleaseAllocation:
				tokenPairOK := true
				if binding.storage == canonicalReleaseStorageAllocation {
					_, tokenLocal, tokenOK := f.bindingForRef(ref)
					tokenPairOK = tokenOK && instr.HasOwnerToken &&
						instr.OwnerTokenLocal == tokenLocal
				}
				if index == 0 || fn.Instrs[index-1].Kind != ir.IRDropOwned ||
					fn.Instrs[index-1].ReleasePlan != ref ||
					!tokenPairOK ||
					(binding.storage == canonicalReleaseStorageIsland &&
						instr.Kind != ir.IRIslandFree) ||
					(binding.storage == canonicalReleaseStorageAllocation &&
						instr.Kind != ir.IRReleaseAllocation) {
					return fmt.Errorf(
						"lower: canonical release lowering %s release pair mismatch",
						fn.Name,
					)
				}
				count.release++
			default:
				return fmt.Errorf(
					"lower: canonical release lowering %s drop ref on wrong IR kind",
					fn.Name,
				)
			}
		}
		actual[ref.PlanID] = count
	}
	expectedIDs := make([]string, 0, len(f.expected))
	for id := range f.expected {
		expectedIDs = append(expectedIDs, id)
	}
	sort.Strings(expectedIDs)
	for _, id := range expectedIDs {
		release := f.expected[id]
		count := actual[id]
		if release.Role == plir.ReleaseUseProduce && count.produce != 1 {
			return fmt.Errorf(
				"lower: canonical release lowering %s produce %q missing from IR",
				fn.Name,
				id,
			)
		}
		if release.Role == plir.ReleaseUseConsume && count.consume != 1 {
			return fmt.Errorf(
				"lower: canonical release lowering %s consume %q missing from IR",
				fn.Name,
				id,
			)
		}
		wantDrops := 1
		if binding := f.bindings[release.BindingID]; len(binding.leaves) != 0 {
			wantDrops = len(binding.leaves)
		}
		if release.Role == plir.ReleaseUseDrop &&
			(count.drop != wantDrops || count.release != wantDrops) {
			return fmt.Errorf(
				"lower: canonical release lowering %s drop %q incomplete in IR",
				fn.Name,
				id,
			)
		}
		if release.Role == plir.ReleaseUseTransfer && count.transfer != 1 {
			return fmt.Errorf(
				"lower: canonical release lowering %s transfer %q missing from IR",
				fn.Name,
				id,
			)
		}
	}
	return f.verifyThrowingHeapFieldCommitsV4(fn)
}

func canonicalReleaseLeafForPath(
	leaves []canonicalReleaseLeaf,
	path string,
) (canonicalReleaseLeaf, bool) {
	for _, leaf := range leaves {
		if leaf.path == path {
			return leaf, true
		}
	}
	return canonicalReleaseLeaf{}, false
}

func canonicalReleaseBindingStoredAfter(
	fn ir.IRFunc,
	birthIndex int,
	binding canonicalReleaseBinding,
) bool {
	for index := birthIndex + 1; index+1 < len(fn.Instrs); index++ {
		if fn.Instrs[index].Kind == ir.IRStoreLocal &&
			fn.Instrs[index].Local == binding.local+1 &&
			fn.Instrs[index+1].Kind == ir.IRStoreLocal &&
			fn.Instrs[index+1].Local == binding.local {
			return true
		}
		if fn.Instrs[index].Kind == ir.IRReturn ||
			(fn.Instrs[index].ReleasePlan.Role == string(plir.ReleaseUseProduce) &&
				fn.Instrs[index].ReleasePlan.BindingID == binding.binding.ID) {
			return false
		}
	}
	return false
}

func canonicalReleaseBindingRangeStoredAfter(
	fn ir.IRFunc,
	birthIndex int,
	binding canonicalReleaseBinding,
) bool {
	if birthIndex < 0 || binding.slots <= 0 {
		return false
	}
	if binding.local < 0 {
		if binding.localName != "$return" {
			return false
		}
		for index := birthIndex + 1; index < len(fn.Instrs); index++ {
			instr := fn.Instrs[index]
			if instr.Kind == ir.IRReturn &&
				instr.ReleaseTransferPlan.BindingID == binding.binding.ID {
				return true
			}
		}
		return false
	}
	for start := birthIndex + 1; start+binding.slots <= len(fn.Instrs); start++ {
		matches := true
		for offset := 0; offset < binding.slots; offset++ {
			instr := fn.Instrs[start+offset]
			if instr.Kind != ir.IRStoreLocal ||
				instr.Local != binding.local+binding.slots-1-offset {
				matches = false
				break
			}
		}
		if matches {
			return true
		}
	}
	return false
}

func canonicalCompositeResultTokensStoredAfter(
	fn ir.IRFunc,
	callIndex int,
	binding canonicalReleaseBinding,
) bool {
	if callIndex < 0 || len(binding.leaves) == 0 ||
		callIndex+len(binding.leaves) >= len(fn.Instrs) {
		return false
	}
	want := make(map[int]bool, len(binding.leaves))
	for _, leaf := range binding.leaves {
		if leaf.tokenLocal < 0 || want[leaf.tokenLocal] {
			return false
		}
		want[leaf.tokenLocal] = true
	}
	for index := callIndex + 1; index <= callIndex+len(binding.leaves); index++ {
		instr := fn.Instrs[index]
		if instr.Kind != ir.IRStoreLocal || !want[instr.Local] {
			return false
		}
		delete(want, instr.Local)
	}
	return len(want) == 0
}

func canonicalCompositeTokenMoveAt(
	fn ir.IRFunc,
	loadIndex int,
	from canonicalReleaseBinding,
	to canonicalReleaseBinding,
) bool {
	if loadIndex < 0 || !from.composite || !to.composite ||
		from.binding.DescriptorID != to.binding.DescriptorID ||
		len(from.leaves) == 0 || len(from.leaves) != len(to.leaves) ||
		loadIndex+2*len(from.leaves) > len(fn.Instrs) {
		return false
	}
	toByPath := make(map[string]canonicalReleaseLeaf, len(to.leaves))
	for _, leaf := range to.leaves {
		toByPath[leaf.path] = leaf
	}
	for leafIndex, source := range from.leaves {
		target, found := toByPath[source.path]
		if !found || source.descriptorID != target.descriptorID {
			return false
		}
		load := fn.Instrs[loadIndex+2*leafIndex]
		store := fn.Instrs[loadIndex+2*leafIndex+1]
		if load.Kind != ir.IRLoadLocal || load.Local != source.tokenLocal ||
			store.Kind != ir.IRStoreLocal || store.Local != target.tokenLocal {
			return false
		}
		if leafIndex == 0 {
			if load.ReleaseLeafPath != source.path ||
				load.ReleaseLeafDescriptor != source.descriptorID ||
				!load.HasOwnerToken || load.OwnerTokenLocal != source.tokenLocal ||
				store.ReleaseLeafPath != target.path ||
				store.ReleaseLeafDescriptor != target.descriptorID ||
				!store.HasOwnerToken || store.OwnerTokenLocal != target.tokenLocal {
				return false
			}
			continue
		}
		if load.ReleaseTransferPlan.PlanID != "" || store.ReleaseProducePlan.PlanID != "" {
			return false
		}
	}
	return true
}

func canonicalReleaseRangeLoadedBefore(
	fn ir.IRFunc,
	instrIndex int,
	base int,
	slots int,
) bool {
	if instrIndex < slots || base < 0 || slots <= 0 {
		return false
	}
	start := instrIndex - slots
	for offset := 0; offset < slots; offset++ {
		instr := fn.Instrs[start+offset]
		if instr.Kind != ir.IRLoadLocal || instr.Local != base+offset {
			return false
		}
	}
	return true
}

func canonicalIslandReleaseInstr(
	kind ir.IRInstrKind,
	ref ir.IRReleasePlanRefV1,
	pos frontend.Position,
) ir.IRInstr {
	return ir.IRInstr{
		Kind:            kind,
		LayoutID:        "layout:island:v1",
		OwnershipDomain: ir.IROwnershipDomainIsland,
		ReleaseKind:     ir.IRReleaseKindIslandMappingV1,
		ReleasePlan:     ref,
		Pos:             pos,
	}
}

func (l *lowerer) canonicalAllocationReleaseInstr(
	kind ir.IRInstrKind,
	ref ir.IRReleasePlanRefV1,
	tokenLocal int,
	pos frontend.Position,
) ir.IRInstr {
	instr := ir.IRInstr{
		Kind:            kind,
		LayoutID:        "layout:owned-allocation:v2",
		OwnershipDomain: ir.IROwnershipDomainHeap,
		ReleaseKind:     ir.IRReleaseKindWorkerSpanHeapV2,
		ReleasePlan:     ref,
		OwnerTokenLocal: tokenLocal,
		HasOwnerToken:   true,
		Pos:             pos,
	}
	if l != nil && l.memoryDomainLocal >= 0 && l.allocatorAuthorityLocal >= 0 {
		instr.RequiresMemDomain = true
		instr.MemoryDomainLocal = l.memoryDomainLocal
		instr.AllocatorAuthorityLocal = l.allocatorAuthorityLocal
	}
	l.annotateCollectionDropV1(&instr, ref)
	return instr
}

func (l *lowerer) emitCanonicalRawReleaseDrop(
	binding canonicalReleaseBinding,
	ref ir.IRReleasePlanRefV1,
	owner string,
	pos frontend.Position,
) error {
	if l == nil || ref.PlanID == "" || ref.Role != string(plir.ReleaseUseDrop) {
		return fmt.Errorf("lower: invalid raw Memory release emission")
	}
	emitRange := func(base int, slots int) error {
		if base < 0 || slots <= 0 {
			return canonicalReleaseUnsupported(
				l.canonicalRelease.name,
				"raw Memory release local",
			)
		}
		for slot := 0; slot < slots; slot++ {
			l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: base + slot, Pos: pos})
		}
		return nil
	}
	zeroRange := func(base int, slots int) {
		for slot := 0; slot < slots; slot++ {
			l.emit(ir.IRInstr{Kind: ir.IRConstI64, Imm64: 0, Pos: pos})
			l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: base + slot, Pos: pos})
		}
	}

	switch binding.storage {
	case canonicalReleaseStorageRawAllocator:
		if err := emitRange(binding.local, 2); err != nil {
			return err
		}
		l.emit(ir.IRInstr{
			Kind:        ir.IRMemoryRawAllocatorDropV1,
			ReleasePlan: ref,
			Pos:         pos,
		})
		zeroRange(binding.local, 2)
	case canonicalReleaseStorageRawAllocation:
		if err := emitRange(binding.local, 5); err != nil {
			return err
		}
		l.emit(ir.IRInstr{
			Kind:        ir.IRMemoryRawDropV1,
			ReleasePlan: ref,
			Pos:         pos,
		})
		zeroRange(binding.local, 5)
	case canonicalReleaseStorageRawFreeResult:
		if len(binding.leaves) != 1 ||
			binding.leaves[0].storage != canonicalReleaseStorageRawAllocation ||
			binding.leaves[0].slots != 5 {
			return canonicalReleaseUnsupported(
				l.canonicalRelease.name,
				"raw owner-return release leaf",
			)
		}
		leaf := binding.leaves[0]
		skipLabel := l.newLabel()
		if err := l.emitCanonicalReleaseLeafGuards(leaf, skipLabel, pos); err != nil {
			return err
		}
		if err := emitRange(leaf.local, leaf.slots); err != nil {
			return err
		}
		l.emit(ir.IRInstr{
			Kind:                  ir.IRMemoryRawDropV1,
			ReleasePlan:           ref,
			ReleaseLeafPath:       leaf.path,
			ReleaseLeafDescriptor: leaf.descriptorID,
			Pos:                   pos,
		})
		l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: skipLabel, Pos: pos})
		zeroRange(binding.local, binding.slots)
		if owner != "" && owner != binding.localName {
			if alias, ok := l.locals[owner]; ok && alias.TypeName == "raw.Allocation" &&
				alias.SlotCount == 5 {
				zeroRange(alias.Base, alias.SlotCount)
			} else {
				return canonicalReleaseUnsupported(
					l.canonicalRelease.name,
					"raw owner-return alias local",
				)
			}
		}
	default:
		return canonicalReleaseUnsupported(
			l.canonicalRelease.name,
			"raw Memory release storage",
		)
	}
	return nil
}

func (l *lowerer) emitCanonicalCompositeAllocationDrop(
	binding canonicalReleaseBinding,
	ref ir.IRReleasePlanRefV1,
	pos frontend.Position,
) error {
	if l == nil || l.canonicalRelease == nil {
		return fmt.Errorf("lower: missing composite allocation release context")
	}
	if !binding.composite || len(binding.leaves) == 0 {
		return canonicalReleaseUnsupported(
			l.canonicalRelease.name,
			"composite allocation release leaves",
		)
	}
	for _, leaf := range binding.leaves {
		skipLabel := l.newLabel()
		if err := l.emitCanonicalReleaseLeafGuards(leaf, skipLabel, pos); err != nil {
			return err
		}
		l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: leaf.local, Pos: pos})
		dropInstr := l.canonicalAllocationReleaseInstr(
			ir.IRDropOwned,
			ref,
			leaf.tokenLocal,
			pos,
		)
		dropInstr.ReleaseLeafPath = leaf.path
		dropInstr.ReleaseLeafDescriptor = leaf.descriptorID
		l.emit(dropInstr)
		releaseInstr := l.canonicalAllocationReleaseInstr(
			ir.IRReleaseAllocation,
			ref,
			leaf.tokenLocal,
			pos,
		)
		releaseInstr.ReleaseLeafPath = leaf.path
		releaseInstr.ReleaseLeafDescriptor = leaf.descriptorID
		l.emit(releaseInstr)
		l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: skipLabel, Pos: pos})
	}
	return nil
}

func (l *lowerer) emitCanonicalReleaseCleanup(
	edge string,
	pos frontend.Position,
) error {
	if l == nil || l.canonicalRelease == nil {
		return nil
	}
	// Canonical cleanup is an ownership obligation, not user work that may be
	// skipped after budget exhaustion. Keep each planned drop/release pair
	// contiguous. The image String V12 path branches only on its proved token.
	budgetEnabled := l.budgetEnabled
	l.budgetEnabled = false
	defer func() {
		l.budgetEnabled = budgetEnabled
	}()
	releases := l.canonicalRelease.cleanup(edge, pos)
	if err := l.canonicalRelease.verifyConditionalDeferredCleanupOrderV1(releases); err != nil {
		return err
	}
	for _, release := range releases {
		if conditional, marked := l.canonicalRelease.conditionalCleanupByPlanV1[release.ID]; marked {
			if conditional.arm == "then" {
				if err := l.emitConditionalDeferredOwnedSliceCleanupV1(release, conditional, pos); err != nil {
					return err
				}
			}
			continue
		}
		binding, ok := l.canonicalRelease.bindings[release.BindingID]
		if !ok {
			return fmt.Errorf(
				"lower: canonical release lowering %s cleanup unknown binding %q",
				l.canonicalRelease.name,
				release.BindingID,
			)
		}
		ref := releasePlanIRRef(release)
		if canonicalReleaseStorageIsRawV1(binding.storage) {
			if err := l.emitCanonicalRawReleaseDrop(
				binding,
				ref,
				binding.localName,
				pos,
			); err != nil {
				return err
			}
			continue
		}
		if len(binding.leaves) != 0 {
			if err := l.emitCanonicalCompositeAllocationDrop(binding, ref, pos); err != nil {
				return err
			}
			continue
		}
		if binding.storage == canonicalReleaseStorageIsland {
			var err error
			binding, err = l.bindNestedIslandActiveEarlyCleanupV2(binding)
			if err != nil {
				return err
			}
			if binding.guardedParam != nil {
				if l.canonicalRelease.guardedViewV3 != nil {
					if err := l.emitGuardedConsumedViewIslandDropV3(binding, ref, pos); err != nil {
						return err
					}
					continue
				}
				if l.canonicalRelease.guardedView != nil {
					if err := l.emitGuardedConsumedViewIslandDropV2(binding, ref, pos); err != nil {
						return err
					}
					continue
				}
				// The closed consumed-parameter body cannot create a scoped
				// slice. A token-lane comparison here would read the Island
				// payload before its optional and enum guards.
				if !l.canonicalRelease.guardedParamClosedBody ||
					len(l.islandSliceLocals) != 0 {
					return canonicalReleaseUnsupported(l.canonicalRelease.name,
						"guarded entry has island-scoped slice cleanup")
				}
			} else {
				owner := canonicalReleaseOwnerExprV1(binding.localName, pos)
				if err := l.emitClearIslandSliceLocalsForFreeExpr(owner, pos); err != nil {
					return err
				}
			}
			if err := l.emitConditionalIslandDropV2(binding, ref, pos); err != nil {
				return err
			}
			continue
		}
		if len(binding.heapResultGuards) != 0 {
			token, found := l.canonicalRelease.tokenLocals[binding.tokenValueID]
			if !found {
				return canonicalReleaseUnsupported(l.canonicalRelease.name, "conditional heap token local")
			}
			if err := l.emitConditionalHeapDropV2(binding, ref, token, pos); err != nil {
				return err
			}
			continue
		}
		if handled, err := l.emitStructOptionalFieldDropV3(binding, ref, pos); handled {
			if err != nil {
				return err
			}
			continue
		}
		switch binding.storage {
		case canonicalReleaseStorageIsland:
			l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: binding.local, Pos: pos})
			l.emit(canonicalIslandReleaseInstr(ir.IRDropOwned, ref, pos))
			l.emit(canonicalIslandReleaseInstr(ir.IRIslandFree, ref, pos))
		case canonicalReleaseStorageAllocation:
			tokenLocal, ok := l.canonicalRelease.tokenLocals[binding.tokenValueID]
			if !ok {
				return canonicalReleaseUnsupported(
					l.canonicalRelease.name,
					"cleanup token local",
				)
			}
			skip, guarded, err := l.beginGlobalOwnedImageStringReleaseV12(ref, tokenLocal, pos)
			if err != nil {
				return err
			}
			l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: binding.local, Pos: pos})
			l.emit(l.canonicalAllocationReleaseInstr(
				ir.IRDropOwned,
				ref,
				tokenLocal,
				pos,
			))
			l.emit(l.canonicalAllocationReleaseInstr(
				ir.IRReleaseAllocation,
				ref,
				tokenLocal,
				pos,
			))
			l.endGlobalOwnedImageStringReleaseV12(skip, guarded, pos)
		default:
			return canonicalReleaseUnsupported(
				l.canonicalRelease.name,
				"cleanup storage",
			)
		}
	}
	return nil
}
