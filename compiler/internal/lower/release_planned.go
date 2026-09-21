package lower

import (
	"fmt"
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
	name               string
	bindings           map[string]canonicalReleaseBinding
	expected           map[string]allocplan.ReleasePlanV1
	produceBySource    map[string][]allocplan.ReleasePlanV1
	consumeBySource    map[string][]allocplan.ReleasePlanV1
	dropBySource       map[string][]allocplan.ReleasePlanV1
	transferBySource   map[string][]allocplan.ReleasePlanV1
	cleanupBySource    map[string][]allocplan.ReleasePlanV1
	tokenLocals        map[string]int
	dropStateLocals    map[string]int
	types              map[string]*semantics.TypeInfo
	descriptors        map[string]releasecontract.ReleaseDescriptorV1
	closedRawLifecycle bool
	// branchDiamondLifecycle records that the PLIR branch proof accepted this
	// function, which is what allows a binding to carry one terminal use per
	// arm instead of exactly one for the whole function.
	branchDiamondLifecycle bool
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
	binding      releasecontract.ReleaseBindingV1
	localName    string
	local        int
	slots        int
	entry        bool
	storage      canonicalReleaseStorage
	tokenValueID string
	leaves       []canonicalReleaseLeaf
	composite    bool
}

type canonicalAssignmentRelease struct {
	dropRef            ir.IRReleasePlanRefV1
	transferRef        ir.IRReleasePlanRefV1
	produceRef         ir.IRReleasePlanRefV1
	dropTokenLocal     int
	transferTokenLocal int
	produceTokenLocal  int
	bindingLocal       int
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
	switch typeName {
	case "[]u8", "[]u16", "[]i32", "[]bool":
		return true
	default:
		return false
	}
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
	for _, descriptor := range plan.ReleaseDescriptorPool.Descriptors {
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
		releaseFn, err := buildCanonicalReleaseFunction(
			fn,
			plirFn,
			planned,
			plan,
			checked.Types,
		)
		if err != nil {
			return nil, err
		}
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
		return canonicalRawFreeResultDescriptorSupported(descriptor, descriptors)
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
	if op.Kind != plir.OpCall || len(op.Outputs) != 2 ||
		op.Outputs[1] != binding.binding.ValueID {
		return false
	}
	_, aggregate, ok := strings.Cut(op.Outputs[0], ":")
	if !ok || aggregate == "" {
		return false
	}
	return strings.HasPrefix(binding.localName, aggregate+".")
}

func canonicalReleaseAggregateFieldStorage(
	checked semantics.CheckedFunc,
	types map[string]*semantics.TypeInfo,
	path string,
) (semantics.LocalInfo, bool) {
	parts := strings.Split(path, ".")
	if len(parts) < 2 {
		return semantics.LocalInfo{}, false
	}
	root, ok := checked.Locals[parts[0]]
	if !ok {
		return semantics.LocalInfo{}, false
	}
	base := root.Base
	typeName := root.TypeName
	for _, fieldName := range parts[1:] {
		info, ok := types[typeName]
		if !ok || info == nil || info.Kind != semantics.TypeStruct {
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
) (*canonicalReleaseFunction, error) {
	result := &canonicalReleaseFunction{
		name:               checked.Name,
		bindings:           make(map[string]canonicalReleaseBinding),
		expected:           make(map[string]allocplan.ReleasePlanV1),
		produceBySource:    make(map[string][]allocplan.ReleasePlanV1),
		consumeBySource:    make(map[string][]allocplan.ReleasePlanV1),
		dropBySource:       make(map[string][]allocplan.ReleasePlanV1),
		transferBySource:   make(map[string][]allocplan.ReleasePlanV1),
		cleanupBySource:    make(map[string][]allocplan.ReleasePlanV1),
		tokenLocals:        make(map[string]int),
		dropStateLocals:    make(map[string]int),
		types:              types,
		closedRawLifecycle: plir.ReleaseLifecycleIsClosedMemoryRawV1(prog),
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
	loopLocalLifecycle := plir.ReleaseLifecycleHasCanonicalLoopLocalAllocationDropV1(prog)
	blockLocalLifecycle := plir.ReleaseLifecycleHasCanonicalBlockLocalReleaseV1(prog)
	branchDiamondLifecycle :=
		plir.ReleaseLifecycleHasCanonicalBranchDiamondReleaseV1(prog)
	cleanupOnlyLifecycle :=
		plir.ReleaseLifecycleHasCanonicalCleanupOnlyReleaseV1(prog)
	result.branchDiamondLifecycle = branchDiamondLifecycle
	if releaseRelevant && !plir.ReleaseLifecycleIsStraightLineV1(prog) &&
		!closedRawLifecycle && !loopLocalLifecycle && !blockLocalLifecycle &&
		!branchDiamondLifecycle && !cleanupOnlyLifecycle {
		return nil, canonicalReleaseUnsupported(
			checked.Name,
			"CFG release lifecycle",
		)
	}
	if len(planned.ReleaseBindings) == 0 && len(planned.Releases) == 0 {
		return result, nil
	}
	descriptors := make(
		map[string]releasecontract.ReleaseDescriptorV1,
		len(plan.ReleaseDescriptorPool.Descriptors),
	)
	for _, descriptor := range plan.ReleaseDescriptorPool.Descriptors {
		descriptors[descriptor.ID] = descriptor
	}
	result.descriptors = descriptors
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
			descriptor.Layout.Kind == releasecontract.ReleaseLayoutEnum) &&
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
		local, ok := checked.Locals[localName]
		if !ok && kind == "alloc_intent" {
			if base, synthetic := canonicalOverwriteAllocationLocal(name); synthetic {
				localName = base
				local, ok = checked.Locals[localName]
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
			(name == "$return" || name == "$throw") {
			returnSlots := 0
			switch {
			case canonicalOwnedSliceType(binding.TypeName):
				returnSlots = 2
			case binding.TypeName == "raw.Allocator":
				returnSlots = 2
			case binding.TypeName == "raw.Allocation":
				returnSlots = 5
			case binding.TypeName == "raw.FreeResult":
				returnSlots = 6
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
		entry := strings.HasPrefix(binding.BirthID, "entry:param:")
		if entry && kind != "param" || !entry && kind == "param" {
			return nil, canonicalReleaseUnsupported(
				checked.Name,
				"binding birth shape",
			)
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
			if !validKind || !canonicalOwnedSliceType(local.TypeName) ||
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
			if !composite || !entry || kind != "param" ||
				local.TypeName != binding.TypeName || local.SlotCount <= 0 ||
				len(binding.Tokens) == 0 || len(binding.DropFlags) == 0 {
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
		}
	}

	opByID := make(map[string]plir.Operation, len(prog.Ops))
	for _, op := range prog.Ops {
		opByID[op.ID] = op
	}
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
		if len(release.GuardIDs) != 0 && !binding.composite {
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
			if binding.composite &&
				binding.storage != canonicalReleaseStorageRawFreeResult {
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
			validBirth := ok && len(op.Outputs) == 1 &&
				op.Outputs[0] == binding.binding.ValueID
			if ok && op.Kind == plir.OpAssign {
				validBirth = len(op.Outputs) == 1 &&
					op.Outputs[0] == binding.localName
			}
			if ok && !validBirth {
				validBirth = canonicalReleaseAdoptedAggregateBirthV1(
					op,
					binding,
				)
			}
			switch binding.storage {
			case canonicalReleaseStorageIsland:
				validBirth = validBirth && op.Kind == plir.OpCall &&
					op.CallTarget == "core.island_new"
			case canonicalReleaseStorageAllocation:
				validBirth = validBirth &&
					(op.Kind == plir.OpAllocIntent || op.Kind == plir.OpCall ||
						op.Kind == plir.OpAssign && len(op.Inputs) == 1)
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
				return nil, canonicalReleaseUnsupported(
					checked.Name,
					"composite call consume",
				)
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
				return nil, canonicalReleaseUnsupported(
					checked.Name,
					"composite transfer",
				)
			}
			op, ok := opByID[release.ActionID]
			if !ok || (op.Kind != plir.OpReturn && op.Kind != plir.OpThrow &&
				op.Kind != plir.OpAssign) {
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
		wantProduce := 1
		if binding.entry {
			wantProduce = 0
		}
		terminalOK := terminalCounts[id] == 1
		if closedRawLifecycle && canonicalReleaseStorageIsRawV1(binding.storage) &&
			terminalCounts[id] > 0 {
			terminalOK = true
		}
		// One terminal use per binding is the straight-line rule: a single
		// place that ends the ownership, so the emitted code needs no state to
		// know whether the storage is still held. A branch diamond has one
		// terminal use per arm instead, and the counting rule cannot tell that
		// apart from the same drop written twice in a row.
		//
		// The branch proof can. It walks the CFG and accepts only when every
		// path out of the producing block reaches exactly one of the drops, so
		// more than one terminal use here still means exactly one at run time.
		// Only then is the count relaxed, and only to "at least one" -- zero
		// terminal uses is a leak under any proof.
		if branchDiamondLifecycle && terminalCounts[id] > 0 {
			terminalOK = true
		}
		// A cleanup-only lifecycle is the same relaxation for the same reason,
		// read off the cleanup plan instead of off drop operations. Its proof
		// matches the plan's actions against the function's exits one for one:
		// every exit carries an action for this binding, and no exit carries
		// two. So more than one terminal use here is one function exit each,
		// and exactly one of them runs.
		if cleanupOnlyLifecycle && terminalCounts[id] > 0 {
			terminalOK = true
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
	return result, nil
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
	source := releaseSource(pos)
	releases := f.dropBySource[source]
	if len(releases) == 0 {
		return ir.IRReleasePlanRefV1{}, canonicalReleaseUnsupported(
			f.name,
			"unplanned drop",
		)
	}
	release := releases[0]
	binding := f.bindings[release.BindingID]
	ownerAlias := f.closedRawLifecycle &&
		binding.storage == canonicalReleaseStorageRawFreeResult && owner != ""
	if owner == "" || owner != binding.localName && !ownerAlias {
		return ir.IRReleasePlanRefV1{}, fmt.Errorf(
			"lower: canonical release lowering %s drop owner %q mismatches binding %q",
			f.name,
			owner,
			binding.localName,
		)
	}
	f.dropBySource[source] = releases[1:]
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
	if len(consumes) > 1 || len(produces) > 1 {
		return ir.IRReleasePlanRefV1{}, ir.IRReleasePlanRefV1{}, 0, false,
			canonicalReleaseUnsupported(f.name, "multi-leaf call release")
	}
	consumeRef := ir.IRReleasePlanRefV1{}
	if len(consumes) == 1 {
		consumeRef = releasePlanIRRef(consumes[0])
		delete(f.consumeBySource, source)
	}
	produceRef := ir.IRReleasePlanRefV1{}
	produceTokenLocal := 0
	hasProduceToken := false
	if len(produces) == 1 {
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
		case canonicalReleaseStorageRawAllocator,
			canonicalReleaseStorageRawAllocation,
			canonicalReleaseStorageRawFreeResult:
			// Runtime-owned raw values carry authority in their exact physical
			// records and therefore have no semantic allocation-token sidecar.
		default:
			return ir.IRReleasePlanRefV1{}, ir.IRReleasePlanRefV1{}, 0, false,
				canonicalReleaseUnsupported(f.name, "call result storage")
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
	if len(releases) != 1 {
		return ir.IRReleasePlanRefV1{}, canonicalReleaseUnsupported(
			f.name,
			"multi-leaf return transfer",
		)
	}
	release := releases[0]
	binding := f.bindings[release.BindingID]
	if owner != "" && owner != binding.localName {
		return ir.IRReleasePlanRefV1{}, fmt.Errorf(
			"lower: canonical release lowering %s transfer owner %q mismatches binding %q",
			f.name,
			owner,
			binding.localName,
		)
	}
	delete(f.transferBySource, source)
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
	if len(drops) == 0 && len(transfers) == 0 && len(produces) == 0 {
		return canonicalAssignmentRelease{}, nil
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
	return nil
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
		return bindings[i].local < bindings[j].local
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
	entryBindings := make(map[int]canonicalReleaseBinding)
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
				entryBindings[binding.local] = binding
			}
		}
	}
	if len(fn.OwnedParams) != len(entryBindings)+len(compositeEntries) {
		return fmt.Errorf(
			"lower: canonical release lowering %s owned param count mismatch",
			fn.Name,
		)
	}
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
		binding, ok := entryBindings[param.Local]
		valid := ok && param.ReleaseBinding == (ir.IRReleaseBindingRefV1{
			BindingID:     binding.binding.ID,
			BindingDigest: binding.binding.Digest,
			DescriptorID:  binding.binding.DescriptorID,
		})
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
		for _, extra := range []struct {
			ref  ir.IRReleasePlanRefV1
			role plir.ReleaseUseRole
		}{
			{instr.ReleaseConsumePlan, plir.ReleaseUseConsume},
			{instr.ReleaseProducePlan, plir.ReleaseUseProduce},
			{instr.ReleaseTransferPlan, plir.ReleaseUseTransfer},
		} {
			if extra.ref == (ir.IRReleasePlanRefV1{}) {
				continue
			}
			release, ok := f.expected[extra.ref.PlanID]
			kindOK := extra.role == plir.ReleaseUseConsume &&
				(instr.Kind == ir.IRCall || instr.Kind == ir.IRMemoryRawFreeV1) ||
				extra.role == plir.ReleaseUseProduce &&
					(instr.Kind == ir.IRCall || instr.Kind == ir.IRStoreLocal ||
						instr.Kind == ir.IRMemoryRawAllocatorV1 ||
						instr.Kind == ir.IRMemoryRawAllocateV1 ||
						instr.Kind == ir.IRMemoryRawFreeV1) ||
				extra.role == plir.ReleaseUseTransfer &&
					(instr.Kind == ir.IRReturn || instr.Kind == ir.IRLoadLocal)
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
				if !validProduce {
					return fmt.Errorf(
						"lower: canonical release lowering %s call produce token mismatch",
						fn.Name,
					)
				}
				if instr.Kind == ir.IRStoreLocal {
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
					!instr.HasConsumeOwnerToken
				if binding.storage == canonicalReleaseStorageAllocation {
					validToken = tokenOK && instr.HasConsumeOwnerToken &&
						instr.ConsumeOwnerTokenLocal == tokenLocal
				}
				if binding.storage == canonicalReleaseStorageRawAllocation {
					validToken = instr.Kind == ir.IRMemoryRawFreeV1 &&
						!instr.HasConsumeOwnerToken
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
				if instr.Kind == ir.IRLoadLocal &&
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
						!instr.HasOwnerToken
					if binding.storage == canonicalReleaseStorageAllocation {
						validToken = tokenOK && instr.HasOwnerToken &&
							instr.OwnerTokenLocal == tokenLocal
					}
					if canonicalReleaseStorageIsRawV1(binding.storage) {
						validToken = !instr.HasOwnerToken
					}
					if !validToken {
						return fmt.Errorf(
							"lower: canonical release lowering %s return transfer token mismatch",
							fn.Name,
						)
					}
				}
				if instr.Kind == ir.IRLoadLocal {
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
		ref := instr.ReleasePlan
		if ref == (ir.IRReleasePlanRefV1{}) {
			switch instr.Kind {
			case ir.IRIslandNew, ir.IRMakeSliceU8, ir.IRMakeSliceU16,
				ir.IRMakeSliceI32, ir.IRDropOwned, ir.IRIslandFree,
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
					index+1 < len(fn.Instrs) &&
					fn.Instrs[index+1].Kind == ir.IRStoreLocal &&
					fn.Instrs[index+1].Local == binding.local
			case canonicalReleaseStorageAllocation:
				_, tokenLocal, tokenOK := f.bindingForRef(ref)
				storesBinding := binding.local == -1 &&
					(binding.localName == "$return" || binding.localName == "$throw")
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
				validProduce = tokenOK && instr.HasOwnerToken &&
					instr.OwnerTokenLocal == tokenLocal &&
					instr.OwnershipDomain == ir.IROwnershipDomainHeap &&
					instr.ReleaseKind == ir.IRReleaseKindWorkerSpanHeapV2 &&
					(instr.Kind == ir.IRMakeSliceU8 ||
						instr.Kind == ir.IRMakeSliceU16 ||
						instr.Kind == ir.IRMakeSliceI32) &&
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
				validLoad := index > 0 &&
					fn.Instrs[index-1].Kind == ir.IRLoadLocal &&
					fn.Instrs[index-1].Local == binding.local
				if binding.storage == canonicalReleaseStorageAllocation {
					_, tokenLocal, tokenOK := f.bindingForRef(ref)
					validLoad = tokenOK && instr.HasOwnerToken &&
						instr.OwnerTokenLocal == tokenLocal
					if strings.HasPrefix(release.ActionID, "cleanup:") {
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
	return nil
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
				index != birthIndex) {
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

func (l *lowerer) emitCanonicalReleaseCleanup(
	edge string,
	pos frontend.Position,
) error {
	if l == nil || l.canonicalRelease == nil {
		return nil
	}
	// Canonical cleanup is an ownership obligation, not user work that may be
	// skipped after budget exhaustion. Keep its planned drop/release pairs
	// contiguous and unconditionally executable.
	budgetEnabled := l.budgetEnabled
	l.budgetEnabled = false
	defer func() {
		l.budgetEnabled = budgetEnabled
	}()
	for _, release := range l.canonicalRelease.cleanup(edge, pos) {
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
			for _, leaf := range binding.leaves {
				skipLabel := l.newLabel()
				if err := l.emitCanonicalReleaseLeafGuards(
					leaf,
					skipLabel,
					pos,
				); err != nil {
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
			continue
		}
		l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: binding.local, Pos: pos})
		switch binding.storage {
		case canonicalReleaseStorageIsland:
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
		default:
			return canonicalReleaseUnsupported(
				l.canonicalRelease.name,
				"cleanup storage",
			)
		}
	}
	return nil
}
