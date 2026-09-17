package lower

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"tetra_language/compiler/internal/allocplan"
	"tetra_language/compiler/internal/callabi"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

type canonicalReleaseProgram struct {
	functions map[string]*canonicalReleaseFunction
}

type canonicalReleaseFunction struct {
	inheritedABI               *callabi.LinuxX64CallABIV3
	inheritedSliceGroupsV3     map[string][]ir.IRInstr
	fieldRestoresV1            map[string]canonicalFieldRestoreV1
	fieldStagesV1              map[string]canonicalFieldRestoreV1
	stageDropsV1               map[string]canonicalFieldRestoreV1
	pendingFieldReplacementsV1 map[string]canonicalPendingFieldReplacementV1
	name                       string
	bindings                   map[string]canonicalReleaseBinding
	expected                   map[string]allocplan.ReleasePlanV1
	produceBySource            map[string][]allocplan.ReleasePlanV1
	consumeBySource            map[string][]allocplan.ReleasePlanV1
	dropBySource               map[string][]allocplan.ReleasePlanV1
	transferBySource           map[string][]allocplan.ReleasePlanV1
	cleanupBySource            map[string][]allocplan.ReleasePlanV1
	tokenLocals                map[string]int
	dropStateLocals            map[string]int
	types                      map[string]*semantics.TypeInfo
	descriptors                map[string]releasecontract.ReleaseDescriptorV1
	callMetadataV1             map[string]canonicalCallMetadataV1
	inactiveInoutV1            map[string][]canonicalInactiveInoutV1
	aggregateClaimsV1          map[string]*canonicalAggregateClaimV1
	aggregateClaimOrderV1      []string
	aggregateOverwriteDropsV1  map[string]bool
	cleanupGroupsV1            map[string][]ir.IRInstr
	rawTryV1                   bool
	rawTrySourceV1             map[string]string
	rawTryGroupsV1             map[string][]ir.IRInstr
	rawBorrowedLocalsV3        map[int]bool
	rawFreeGroupsV1            map[string]canonicalRawFreeGroupV1
	rawMatchOpsV1              map[string]plir.Operation
	rawMatchGroupsV1           map[string]canonicalRawMatchGroupV1
	rawFreedBindingsV1         map[string]bool
	rawCallOpsV3               map[string]plir.Operation
	rawCallGroupsV3            map[string]canonicalRawCallGroupV3
	rawLoanOpsV1               map[string]plir.Operation
	rawAccessOpsV1             map[string]plir.Operation
	rawLoansV1                 map[string]canonicalRawLoanV1
	rawLoanGroupsV1            map[string]canonicalRawLoanGroupV1
	rawLoanGroupOrderV1        []string

	aggregateOverwriteGroupsV1 map[string][]ir.IRInstr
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
	inline       bool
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

func canonicalReleaseStorageForDescriptor(
	descriptor releasecontract.ReleaseDescriptorV1,
) (canonicalReleaseStorage, bool) {
	if semantics.MemoryRawReleaseDescriptorMatchesV1("raw.Allocator", descriptor) {
		return canonicalReleaseStorageRawAllocator, true
	}
	if semantics.MemoryRawReleaseDescriptorMatchesV1("raw.Allocation", descriptor) {
		return canonicalReleaseStorageRawAllocation, true
	}
	if semantics.MemoryRawReleaseDescriptorMatchesV1("raw.FreeResult", descriptor) {
		return canonicalReleaseStorageRawFreeResult, true
	}
	if descriptor.OwnershipClass != releasecontract.ReleaseSemanticOwned ||
		len(descriptor.Children) != 0 || len(descriptor.Guards) != 0 {
		return 0, false
	}
	switch {
	case descriptor.Layout.Kind == releasecontract.ReleaseLayoutIsland &&
		descriptor.Action.Kind == releasecontract.ReleaseActionIsland:
		return canonicalReleaseStorageIsland, true
	case descriptor.Layout.Kind == releasecontract.ReleaseLayoutAllocation &&
		descriptor.Action.Kind == releasecontract.ReleaseActionAllocation:
		return canonicalReleaseStorageAllocation, true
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
	result := &canonicalReleaseProgram{
		functions: make(map[string]*canonicalReleaseFunction, len(checked.Funcs)),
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
		return nil, canonicalReleaseUnsupported(
			fn.Name,
			fn.ReleaseUnsupported.Reason,
		)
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
		if !descriptor.EarlyReleaseSafe {
			return nil, canonicalReleaseUnsupported(
				"program",
				"early-release-unsafe descriptor",
			)
		}
	}
	for _, fn := range checked.Funcs {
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
		if err := releaseFn.prepareInactiveInoutV1(plirFn, prog.ReleaseDescriptorPool,
			checked.FuncSigs); err != nil {
			return nil, err
		}
		result.functions[fn.Name] = releaseFn
	}
	return result, nil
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
	if _, leaf := canonicalReleaseStorageForDescriptor(descriptor); leaf {
		return true
	}
	if descriptor.Layout.Kind != releasecontract.ReleaseLayoutStruct ||
		descriptor.Action.Kind != releasecontract.ReleaseActionChildren {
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

func buildCanonicalReleaseFunction(
	checked semantics.CheckedFunc,
	prog plir.Function,
	planned allocplan.FunctionPlan,
	plan *allocplan.Plan,
	types map[string]*semantics.TypeInfo,
) (*canonicalReleaseFunction, error) {
	result := &canonicalReleaseFunction{
		name:             checked.Name,
		bindings:         make(map[string]canonicalReleaseBinding),
		expected:         make(map[string]allocplan.ReleasePlanV1),
		produceBySource:  make(map[string][]allocplan.ReleasePlanV1),
		consumeBySource:  make(map[string][]allocplan.ReleasePlanV1),
		dropBySource:     make(map[string][]allocplan.ReleasePlanV1),
		transferBySource: make(map[string][]allocplan.ReleasePlanV1),
		cleanupBySource:  make(map[string][]allocplan.ReleasePlanV1),
		tokenLocals:      make(map[string]int),
		dropStateLocals:  make(map[string]int),
		types:            types,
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
	if releaseRelevant && checked.Decl != nil {
		policy := runtimePolicyFromClauses(checked.Decl.SemanticClauses)
		if policy.hasBudget || policy.consentParam != "" {
			return nil, canonicalReleaseUnsupported(
				checked.Name,
				"synthetic policy failure edge",
			)
		}
	}
	earlyReturn := plir.ReleaseLifecycleHasCanonicalAllocationEarlyReturnV1(prog)
	rawTry := plir.ReleaseLifecycleHasCanonicalRawTryV1(prog, plan.ReleaseDescriptorPool)
	result.rawTryV1 = rawTry
	if rawTry {
		result.rawTrySourceV1 = map[string]string{}
		result.rawMatchOpsV1 = map[string]plir.Operation{}
		result.rawFreedBindingsV1 = map[string]bool{}
		result.rawCallOpsV3 = map[string]plir.Operation{}
		result.rawLoanOpsV1 = map[string]plir.Operation{}
		result.rawAccessOpsV1 = map[string]plir.Operation{}
		for _, op := range prog.Ops {
			if op.RawBorrow != nil {
				result.rawLoanOpsV1[op.Source] = op
			}
			if op.RawAccess != nil {
				result.rawAccessOpsV1[op.Source] = op
			}
			if op.RawCall != nil {
				result.rawCallOpsV3[op.Source] = op
			}
			if op.Kind == plir.OpRawFreed {
				for _, use := range op.ReleaseUses {
					result.rawFreedBindingsV1[use.BindingID] = true
				}
			}
			if op.CallOutcome != nil {
				result.rawTrySourceV1[op.Source] = op.CallOutcome.TrySource
			}
			if op.RawMatch != nil {
				result.rawMatchOpsV1[op.Source] = op
			}
		}
	}
	if releaseRelevant && !plir.ReleaseLifecycleIsStraightLineV1(prog) &&
		!plir.ReleaseLifecycleHasCanonicalLoopLocalAllocationDropV1(prog) &&
		!earlyReturn && !rawTry {
		return nil, canonicalReleaseUnsupported(
			checked.Name,
			"CFG release lifecycle",
		)
	}
	if len(planned.ReleaseBindings) == 0 && len(planned.Releases) == 0 {
		return result, nil
	}
	if checked.ThrowsType != "" && !rawTry {
		return nil, canonicalReleaseUnsupported(checked.Name, "throwing function")
	}
	descriptors := make(
		map[string]releasecontract.ReleaseDescriptorV1,
		len(plan.ReleaseDescriptorPool.Descriptors),
	)
	for _, descriptor := range plan.ReleaseDescriptorPool.Descriptors {
		descriptors[descriptor.ID] = descriptor
	}
	result.descriptors = descriptors
	if err := plir.VerifyReleaseAssignmentContinuityV1(prog); err != nil {
		return nil, err
	}
	if err := plir.VerifyAggregateFieldRestoresV1(prog, plan.ReleaseDescriptorPool); err != nil {
		return nil, err
	}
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
		composite := descriptor.Layout.Kind == releasecontract.ReleaseLayoutStruct &&
			descriptor.Action.Kind == releasecontract.ReleaseActionChildren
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
		inline := false
		if !ok && kind == "alloc_intent" &&
			canonicalInlineAllocationBindingV1(checked, prog, binding, result.types) {
			local = semantics.LocalInfo{Base: -1, SlotCount: 2, TypeName: binding.TypeName}
			ok, inline = true, true
		}
		if !ok && kind == "alloc_intent" {
			if base, synthetic := canonicalOverwriteAllocationLocal(name); synthetic {
				localName = base
				local, ok = checked.Locals[localName]
			}
		}
		if !ok {
			base, temporary, synthetic := canonicalSyntheticSliceLocalV3(checked, prog, binding)
			if synthetic {
				localName = base
				if temporary {
					local = semantics.LocalInfo{Base: -1, SlotCount: 2, TypeName: binding.TypeName}
					ok, inline = true, true
				} else {
					local, ok = checked.Locals[base]
				}
			}
		}
		if !ok && kind == "local" && name == "$return" &&
			canonicalOwnedSliceType(binding.TypeName) {
			local = semantics.LocalInfo{
				Base:      -1,
				SlotCount: 2,
				TypeName:  binding.TypeName,
			}
			ok = true
		}
		if !ok {
			return nil, canonicalReleaseUnsupported(
				checked.Name,
				"unknown local release binding",
			)
		}
		entry := strings.HasPrefix(binding.BirthID, "entry:param:")
		inout := canonicalInoutParameterV1(checked, localName)
		if entry && kind != "param" || !entry && kind == "param" && !inout {
			return nil, canonicalReleaseUnsupported(
				checked.Name,
				"binding birth shape",
			)
		}
		tokenValueID := ""
		switch storage {
		case canonicalReleaseStorageRawFreeResult:
			if !rawTry || entry || kind != "local" || local.TypeName != "raw.FreeResult" ||
				binding.TypeName != local.TypeName || local.SlotCount != 7 || len(binding.Tokens) != 0 {
				return nil, canonicalReleaseUnsupported(checked.Name, "raw free result local binding")
			}
		case canonicalReleaseStorageRawAllocation:
			if !rawTry || (entry && kind != "param" || !entry && kind != "local") ||
				local.TypeName != "raw.Allocation" ||
				binding.TypeName != local.TypeName || local.SlotCount != 5 || len(binding.Tokens) != 0 {
				return nil, canonicalReleaseUnsupported(checked.Name, "raw allocation local binding")
			}
		case canonicalReleaseStorageRawAllocator:
			if (entry && (!rawTry || kind != "param") || !entry && kind != "local") ||
				local.TypeName != "raw.Allocator" ||
				binding.TypeName != local.TypeName || local.SlotCount != 2 || len(binding.Tokens) != 0 {
				return nil, canonicalReleaseUnsupported(checked.Name, "raw allocator local binding")
			}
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
		default:
			if !composite || entry && kind != "param" ||
				!entry && kind != "local" && !(inout && kind == "param") ||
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
			inline:       inline,
		}
	}

	opByID := make(map[string]plir.Operation, len(prog.Ops))
	for _, op := range prog.Ops {
		opByID[op.ID] = op
	}
	produceCounts := make(map[string]int)
	terminalCounts := make(map[string]int)
	partialBindings := map[string]bool{}
	partialLeaves := map[string]bool{}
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
		if (binding.storage == canonicalReleaseStorageIsland ||
			binding.storage == canonicalReleaseStorageRawAllocator ||
			binding.storage == canonicalReleaseStorageRawAllocation ||
			binding.storage == canonicalReleaseStorageRawFreeResult) &&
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
		if release.LeafPath != "" {
			op, exists := opByID[release.ActionID]
			cleanup := strings.HasPrefix(release.ActionID, "cleanup:")
			if release.Role != plir.ReleaseUseDrop || !binding.composite || !exists && !cleanup {
				return nil, canonicalReleaseUnsupported(checked.Name, "partial drop lifecycle")
			}
			if !cleanup {
				if err := plir.VerifyLeafDropOperationV1(binding.binding, release.LeafPath, op); err != nil {
					return nil, err
				}
			}
			if err := releasecontract.ValidateLeafDropV1(
				binding.binding, release.LeafPath, descriptors); err != nil {
				return nil, err
			}
			key := release.BindingID + "\x00" + release.LeafPath
			if partialLeaves[key] {
				return nil, canonicalReleaseUnsupported(checked.Name, "duplicate partial drop")
			}
			partialLeaves[key], partialBindings[release.BindingID] = true, true
			if cleanup {
				result.cleanupBySource[release.ActionSource] = append(
					result.cleanupBySource[release.ActionSource], release)
				continue
			}
			result.dropBySource[release.ActionSource] = append(
				result.dropBySource[release.ActionSource], release)
			continue
		}
		switch release.Role {
		case plir.ReleaseUseProduce:
			if binding.composite {
				op, ok := opByID[release.ActionID]
				if ok && canonicalCompositeOutputV1(op, binding.binding) {
					produceCounts[release.BindingID]++
					result.produceBySource[release.ActionSource] = append(
						result.produceBySource[release.ActionSource], release)
					continue
				}
				if binding.entry || !ok || op.Kind != plir.OpAggregate ||
					len(op.AggregateTransfers) == 0 && op.AggregateFieldRestore == nil {
					return nil, canonicalReleaseUnsupported(checked.Name, "composite produce origin")
				}
				produceCounts[release.BindingID]++
				continue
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
			switch binding.storage {
			case canonicalReleaseStorageRawFreeResult:
				validBirth = validBirth && rawTry && (op.Kind == plir.OpRawFreed ||
					op.Kind == plir.OpCall && op.CallTarget == "core.free_raw" && op.CallOutcome == nil)
			case canonicalReleaseStorageRawAllocation:
				validBirth = rawTry && (validBirth && op.Kind == plir.OpCall &&
					op.CallTarget == "core.allocate_raw" && op.CallOutcome != nil ||
					op.Kind == plir.OpRawMatch && op.RawMatch != nil && len(op.Outputs) == 2 &&
						op.Outputs[0] == binding.binding.ValueID)
			case canonicalReleaseStorageRawAllocator:
				validBirth = validBirth && op.Kind == plir.OpCall &&
					op.CallTarget == "core.memrt_allocator"
			case canonicalReleaseStorageIsland:
				validBirth = validBirth && op.Kind == plir.OpCall &&
					op.CallTarget == "core.island_new"
			case canonicalReleaseStorageAllocation:
				validBirth = validBirth &&
					(op.Kind == plir.OpAllocIntent || op.Kind == plir.OpCall ||
						op.Kind == plir.OpAssign && len(op.Inputs) == 1)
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
			op, ok := opByID[release.ActionID]
			if !ok || (op.Kind != plir.OpCall && !(rawTry && op.Kind == plir.OpRawMatch &&
				binding.storage == canonicalReleaseStorageRawFreeResult)) {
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
			op, ok := opByID[release.ActionID]
			if ok && op.AggregateFieldRestore != nil {
				terminalCounts[release.BindingID]++
				continue // Exact restoration continuity was checked before admitting this plan.
			}
			if binding.composite && (!ok || op.Kind != plir.OpAssign &&
				!(op.Kind == plir.OpReturn && canonicalInoutParameterV1(checked, binding.localName))) {
				return nil, canonicalReleaseUnsupported(
					checked.Name,
					"composite transfer",
				)
			}
			if ok && op.Kind == plir.OpAggregate && len(op.AggregateTransfers) != 0 {
				terminalCounts[release.BindingID]++
				continue
			}
			if !ok || (op.Kind != plir.OpReturn && op.Kind != plir.OpAssign) {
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
	if err := result.prepareAggregateClaimsV1(prog, plan.ReleaseDescriptorPool); err != nil {
		return nil, err
	}
	if err := result.preparePendingFieldReplacementsV1(prog); err != nil {
		return nil, err
	}
	if err := result.prepareAggregateFieldRestoresV1(prog); err != nil {
		return nil, err
	}
	if err := result.prepareAggregateFieldStagesV1(prog); err != nil {
		return nil, err
	}
	if err := result.prepareAggregateStageDropsV1(prog); err != nil {
		return nil, err
	}
	for _, release := range planned.Releases {
		if result.isAggregateOverwriteDropV1(checked, release, opByID) {
			if result.aggregateOverwriteDropsV1 == nil {
				result.aggregateOverwriteDropsV1 = map[string]bool{}
			}
			result.aggregateOverwriteDropsV1[release.ID] = true
		}
		if release.Role == plir.ReleaseUseProduce &&
			(result.aggregateClaimsV1[release.BindingID] != nil ||
				canonicalCompositeOutputV1(opByID[release.ActionID],
					result.bindings[release.BindingID].binding)) {
			continue // A verified local birth is not an escape of a partial value.
		}
		if result.aggregateOverwriteDropsV1[release.ID] {
			continue // Implicit overwrite cleanup is not an explicit drop of a partial root.
		}
		if op := opByID[release.ActionID]; op.AggregateFieldRestore != nil &&
			release.Role == plir.ReleaseUseTransfer &&
			release.BindingID == op.AggregateFieldRestore.PreviousBindingID {
			continue // Only the replaced retired leaf is absent from the fresh complete binding.
		}
		if partialBindings[release.BindingID] && release.LeafPath == "" &&
			(release.Role != plir.ReleaseUseDrop || !strings.HasPrefix(release.ActionID, "cleanup:")) {
			return nil, canonicalReleaseUnsupported(checked.Name, "partial aggregate escape")
		}
	}
	for id, binding := range result.bindings {
		wantProduce := 1
		wantTerminals := 1
		if binding.entry {
			wantProduce = 0
		}
		if earlyReturn {
			// The independently verified CFG has two mutually exclusive returns.
			// Require the plan to retain exactly one drop at each proved terminal.
			wantTerminals = 2
			if len(result.cleanupBySource) != 2 {
				return nil, canonicalReleaseUnsupported(checked.Name, "early-return cleanup count")
			}
			for _, action := range prog.CleanupPlan {
				releases := result.cleanupBySource[action.Source]
				if len(releases) != 1 || releases[0].BindingID != id ||
					releases[0].Role != plir.ReleaseUseDrop {
					return nil, canonicalReleaseUnsupported(checked.Name, "early-return cleanup identity")
				}
			}
		}
		if rawTry {
			// Path soundness was independently checked above. Count the exact
			// source-bound actions only to detect a lost or duplicated plan entry.
			wantTerminals = 0
			for _, op := range prog.Ops {
				for _, use := range op.ReleaseUses {
					if use.BindingID == id &&
						(use.Role == plir.ReleaseUseDrop || use.Role == plir.ReleaseUseConsume) {
						wantTerminals++
					}
				}
			}
			for _, action := range prog.CleanupPlan {
				if action.ReleaseBindingID == id {
					wantTerminals++
				}
			}
		}
		if produceCounts[id] != wantProduce || terminalCounts[id] != wantTerminals {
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
		LeafPath:         release.LeafPath,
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
	if !binding.inline {
		l.islandSliceOwnerTokens[binding.localName] = tokenLocal
	}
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
	if release.LeafPath != "" {
		if err := plir.VerifyLeafDropOperationV1(binding.binding, release.LeafPath,
			plir.Operation{Kind: plir.OpRelease, Inputs: []string{owner}}); err != nil {
			return ir.IRReleasePlanRefV1{}, err
		}
		f.dropBySource[source] = releases[1:]
		return releasePlanIRRef(release), nil
	}
	if owner == "" || owner != binding.localName {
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
	[]ir.IRReleasePlanRefV1,
	ir.IRReleasePlanRefV1,
	int,
	bool,
	error,
) {
	if f == nil {
		return nil, ir.IRReleasePlanRefV1{}, 0, false, nil
	}
	source := releaseSource(pos)
	consumes := f.consumeBySource[source]
	produces := f.produceBySource[source]
	var scalarProduces []allocplan.ReleasePlanV1
	for _, produce := range produces {
		if !f.bindings[produce.BindingID].composite {
			scalarProduces = append(scalarProduces, produce)
		}
	}
	produces = scalarProduces
	if len(produces) > 1 {
		return nil, ir.IRReleasePlanRefV1{}, 0, false,
			canonicalReleaseUnsupported(f.name, "multi-leaf call release")
	}
	var consumeRefs []ir.IRReleasePlanRefV1
	for _, consume := range consumes {
		_, compositeMetadata := f.callMetadataV1[consume.ID]
		binding := f.bindings[consume.BindingID]
		rawCall := f.rawTryV1 && f.rawCallOpsV3[source].RawCall != nil &&
			(binding.storage == canonicalReleaseStorageRawAllocator ||
				binding.storage == canonicalReleaseStorageRawAllocation)
		if len(consumes) > 1 && !binding.composite && !compositeMetadata && !rawCall {
			return nil, ir.IRReleasePlanRefV1{}, 0, false,
				canonicalReleaseUnsupported(f.name, "mixed scalar/composite consuming call")
		}
		consumeRefs = append(consumeRefs, releasePlanIRRef(consume))
	}
	produceRef := ir.IRReleasePlanRefV1{}
	produceTokenLocal := 0
	hasProduceToken := false
	if len(produces) == 1 {
		produceRef = releasePlanIRRef(produces[0])
		binding, tokenLocal, ok := f.bindingForRef(produceRef)
		if !ok || binding.storage != canonicalReleaseStorageAllocation {
			return nil, ir.IRReleasePlanRefV1{}, 0, false,
				canonicalReleaseUnsupported(f.name, "call result token local")
		}
		produceTokenLocal = tokenLocal
		hasProduceToken = true
		remaining := f.produceBySource[source][:0]
		for _, plan := range f.produceBySource[source] {
			if plan.ID != produces[0].ID {
				remaining = append(remaining, plan)
			}
		}
		f.produceBySource[source] = remaining
	}
	delete(f.consumeBySource, source)
	return consumeRefs, produceRef, produceTokenLocal, hasProduceToken, nil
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
	var scalarTransfers, inoutTransfers []allocplan.ReleasePlanV1
	for _, release := range releases {
		if f.bindings[release.BindingID].composite {
			inoutTransfers = append(inoutTransfers, release)
		} else {
			scalarTransfers = append(scalarTransfers, release)
		}
	}
	releases = scalarTransfers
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
	f.transferBySource[source] = inoutTransfers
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
	if l.physicalOwnerTokenABI.hasInheritedMemoryBinding() {
		f.inheritedABI = l.physicalOwnerTokenABI.inheritedMemory
	}
	if err := f.installBorrowedRawLocalsV3(l); err != nil {
		return err
	}
	values := make([]string, 0, len(f.bindings))
	seen := make(map[string]struct{}, len(f.bindings))
	var inlineIDs []string
	for id, binding := range f.bindings {
		if binding.inline {
			inlineIDs = append(inlineIDs, id)
		}
	}
	sort.Strings(inlineIDs)
	for _, id := range inlineIDs {
		binding := f.bindings[id]
		binding.local = l.allocScratchSlots(binding.slots)
		f.bindings[id] = binding
	}
	for id, binding := range f.bindings {
		if !binding.entry {
			if local, ok := l.locals[binding.localName]; ok {
				binding.local, binding.slots = local.Base, local.SlotCount
				f.bindings[id] = binding
			}
		}
		if binding.composite && !binding.entry {
			for _, token := range binding.binding.Tokens {
				if _, duplicate := seen[token.TokenValueID]; !duplicate {
					seen[token.TokenValueID] = struct{}{}
					values = append(values, token.TokenValueID)
				}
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
	if err := f.installLocalAggregateStateV1(l); err != nil {
		return err
	}
	for id, binding := range f.bindings {
		if binding.entry || !binding.composite {
			continue
		}
		leaves, err := resolveCanonicalStructReleaseLeaves(binding.binding, binding.local,
			f.types, f.descriptors, f.tokenLocals, f.dropStateLocals)
		if err != nil {
			return err
		}
		binding.leaves = leaves
		f.bindings[id] = binding
	}
	return f.installRawLoanLocalsV1(l)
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
		case canonicalReleaseStorageRawAllocator, canonicalReleaseStorageRawAllocation:
			param.LayoutID = "layout:" + binding.binding.TypeName + ":v1"
			param.OwnershipDomain = ir.IROwnershipDomainRaw
			param.ReleaseKind = ir.IRReleaseKindRawAllocatorV1
			if binding.storage == canonicalReleaseStorageRawAllocation {
				param.ReleaseKind = ir.IRReleaseKindRawAllocationV1
			}
		case canonicalReleaseStorageAllocation:
			param.LayoutID = "layout:owned-allocation:v2"
			param.OwnershipDomain = ir.IROwnershipDomainHeap
			param.ReleaseKind = ir.IRReleaseKindWorkerSpanHeapV2
			param.OwnerTokenLocal = f.tokenLocals[binding.tokenValueID]
			param.HasOwnerToken = true
		}
		out = append(out, param)
	}
	return out
}

func (f *canonicalReleaseFunction) validateIR(fn ir.IRFunc) error {
	if f == nil {
		return nil
	}
	if f.inheritedABI != nil {
		abi := &linuxX64OwnerTokenLoweringABI{inheritedMemory: f.inheritedABI}
		if !fn.UsesInheritedMemoryBindingV3 || !fn.RequiresCallABIDigest ||
			fn.CallABIDigest != physicalCallABIDigest(abi) ||
			fn.ParamSlots != physicalParamSlots(0, abi) ||
			fn.ReturnSlots != physicalResultSlots(0, abi) ||
			fn.UsesCanonicalSRetV2 != (abi.implicitSRetSlotsV2() != 0) {
			return fmt.Errorf("lower: %s changed its source-bound inherited memory ABI", fn.Name)
		}
	}
	if _, err := f.verifyRawLoanGroupsV1(fn); err != nil {
		return err
	}
	for _, instr := range fn.Instrs {
		if instr.Kind == ir.IRStoreLocal && f.rawBorrowedLocalsV3[instr.Local] {
			return fmt.Errorf("lower: %s modifies a borrowed raw allocator parameter", fn.Name)
		}
	}
	if err := f.verifyAggregateOverwriteGroupsV1(fn); err != nil {
		return err
	}
	if f.rawTryV1 {
		if err := f.verifyRawOwnerIRCFGV1(fn); err != nil {
			return err
		}
	}
	entryBindings := make(map[int]canonicalReleaseBinding)
	inlineTokens := make(map[int]bool)
	type compositeEntryLeaf struct {
		binding canonicalReleaseBinding
		leaf    canonicalReleaseLeaf
	}
	compositeEntries := make(map[int]compositeEntryLeaf)
	for _, binding := range f.bindings {
		if binding.inline {
			tokenLocal, ok := f.tokenLocals[binding.tokenValueID]
			if !ok || tokenLocal < 0 {
				return fmt.Errorf("lower: inline allocation has no exact producer token local")
			}
			inlineTokens[tokenLocal] = true
		}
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
	seenOwnedParams := map[int]bool{}
	for _, param := range fn.OwnedParams {
		if seenOwnedParams[param.Local] {
			return fmt.Errorf("lower: %s has duplicate owned parameter metadata", fn.Name)
		}
		seenOwnedParams[param.Local] = true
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
		if valid && (binding.storage == canonicalReleaseStorageRawAllocator ||
			binding.storage == canonicalReleaseStorageRawAllocation) {
			kind := ir.IRReleaseKindRawAllocatorV1
			if binding.storage == canonicalReleaseStorageRawAllocation {
				kind = ir.IRReleaseKindRawAllocationV1
			}
			valid = param.LayoutID == "layout:"+binding.binding.TypeName+":v1" &&
				param.OwnershipDomain == ir.IROwnershipDomainRaw && param.ReleaseKind == kind &&
				!param.HasOwnerToken && param.OwnerTokenLocal == 0 && fn.UsesInheritedMemoryBindingV3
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
		if instr.Kind == ir.IRStoreLocal && inlineTokens[instr.Local] {
			return fmt.Errorf("lower: inline allocation producer token is immutable at %d", index)
		}
		extras := []struct {
			ref  ir.IRReleasePlanRefV1
			role plir.ReleaseUseRole
		}{
			{instr.ReleaseConsumePlan, plir.ReleaseUseConsume},
			{instr.ReleaseProducePlan, plir.ReleaseUseProduce},
			{instr.ReleaseTransferPlan, plir.ReleaseUseTransfer},
		}
		if len(instr.ReleaseConsumePlans) != 0 {
			if len(instr.ReleaseConsumePlans) < 2 ||
				instr.ReleaseConsumePlan != (ir.IRReleasePlanRefV1{}) {
				return fmt.Errorf("lower: ambiguous call consume plan representation at %d", index)
			}
			for _, ref := range instr.ReleaseConsumePlans {
				if ref == (ir.IRReleasePlanRefV1{}) {
					return fmt.Errorf("lower: empty call consume plan at %d", index)
				}
				extras = append(extras, struct {
					ref  ir.IRReleasePlanRefV1
					role plir.ReleaseUseRole
				}{ref, plir.ReleaseUseConsume})
			}
		}
		for _, extra := range extras {
			if extra.ref == (ir.IRReleasePlanRefV1{}) {
				continue
			}
			release, ok := f.expected[extra.ref.PlanID]
			kindOK := extra.role == plir.ReleaseUseConsume &&
				(instr.Kind == ir.IRCall || instr.Kind == ir.IRRawFreeV1 ||
					instr.Kind == ir.IRStoreLocal && f.canonicalRawMatchGroupValidV1(fn, index, extra.ref)) ||
				extra.role == plir.ReleaseUseProduce &&
					(instr.Kind == ir.IRCall || instr.Kind == ir.IRStoreLocal) ||
				extra.role == plir.ReleaseUseTransfer &&
					(instr.Kind == ir.IRReturn || instr.Kind == ir.IRLoadLocal ||
						f.validAggregateClaimTransferV1(fn, index, extra.ref))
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
				if binding.storage == canonicalReleaseStorageRawAllocation &&
					f.canonicalRawMatchGroupValidV1(fn, index, extra.ref) {
					count.produce++
					actual[extra.ref.PlanID] = count
					continue
				}
				if binding.composite && f.validCompositeLifecycleEventV1(fn, index, extra.ref) {
					count.produce++
					actual[extra.ref.PlanID] = count
					continue
				}
				if binding.composite && f.validAggregateClaimProduceV1(fn, index, extra.ref) {
					count.produce++
					actual[extra.ref.PlanID] = count
					continue
				}
				if !tokenOK || binding.storage != canonicalReleaseStorageAllocation ||
					!instr.HasOwnerToken || instr.OwnerTokenLocal != tokenLocal ||
					(instr.Kind == ir.IRStoreLocal && instr.Local != tokenLocal) {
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
				if (binding.storage == canonicalReleaseStorageRawAllocator ||
					binding.storage == canonicalReleaseStorageRawAllocation) &&
					f.canonicalRawCallGroupValidV3(fn, index, extra.ref.PlanID) {
					count.consume++
					actual[extra.ref.PlanID] = count
					continue
				}
				if binding.storage == canonicalReleaseStorageRawFreeResult &&
					f.canonicalRawMatchGroupValidV1(fn, index, extra.ref) {
					count.consume++
					actual[extra.ref.PlanID] = count
					continue
				}
				if instr.Kind == ir.IRRawFreeV1 {
					if binding.storage != canonicalReleaseStorageRawAllocation ||
						!f.canonicalRawFreeGroupValidV1(fn, index) {
						return fmt.Errorf("lower: raw free consume group mismatch in %s", fn.Name)
					}
					count.consume++
					actual[extra.ref.PlanID] = count
					continue
				}
				validToken := binding.storage == canonicalReleaseStorageIsland &&
					!instr.HasConsumeOwnerToken
				if binding.storage == canonicalReleaseStorageAllocation {
					validToken = tokenOK && instr.HasConsumeOwnerToken &&
						instr.ConsumeOwnerTokenLocal == tokenLocal
				}
				_, compositeMetadata := f.callMetadataV1[release.ID]
				if binding.composite || compositeMetadata {
					validToken = tokenOK && !instr.HasConsumeOwnerToken &&
						f.validCompositeCallMetadataV1(fn, index, release.ID)
				}
				if !validToken {
					return fmt.Errorf(
						"lower: canonical release lowering %s call consume token mismatch",
						fn.Name,
					)
				}
				count.consume++
			case plir.ReleaseUseTransfer:
				if f.validCompositeLifecycleEventV1(fn, index, extra.ref) {
					count.transfer++
					actual[extra.ref.PlanID] = count
					continue
				}
				if f.validAggregateClaimTransferV1(fn, index, extra.ref) {
					count.transfer++
					actual[extra.ref.PlanID] = count
					continue
				}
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
				ir.IRReleaseAllocation, ir.IRRawAllocatorV1, ir.IRRawAllocatorDropV1,
				ir.IRRawAllocateV1, ir.IRRawDropV1, ir.IRRawFreeV1:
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
			case canonicalReleaseStorageRawFreeResult:
				validProduce = f.canonicalRawFreeGroupValidV1(fn, index) ||
					canonicalRawFreedBirthValidV1(fn, index, binding, ref)
			case canonicalReleaseStorageRawAllocation:
				validProduce = f.canonicalRawAllocationBirthValidV1(fn, index, binding, ref)
			case canonicalReleaseStorageRawAllocator:
				validProduce = canonicalRawAllocatorBirthValidV1(fn, index, binding, ref)
			case canonicalReleaseStorageIsland:
				validProduce = instr.Kind == ir.IRIslandNew &&
					index+1 < len(fn.Instrs) &&
					fn.Instrs[index+1].Kind == ir.IRStoreLocal &&
					fn.Instrs[index+1].Local == binding.local
			case canonicalReleaseStorageAllocation:
				_, tokenLocal, tokenOK := f.bindingForRef(ref)
				storesBinding := index+2 < len(fn.Instrs) &&
					fn.Instrs[index+1].Kind == ir.IRStoreLocal &&
					fn.Instrs[index+1].Local == binding.local+1 &&
					fn.Instrs[index+2].Kind == ir.IRStoreLocal &&
					fn.Instrs[index+2].Local == binding.local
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
			if binding.storage == canonicalReleaseStorageRawFreeResult {
				_, _, conditional := f.rawFreeResultCleanupBoundsV1(fn, index)
				if !conditional && !f.canonicalRawFreedCleanupValidV1(fn, index) {
					return fmt.Errorf("lower: raw free result cleanup mismatch in %s", fn.Name)
				}
				count.drop++
				count.release++
				actual[ref.PlanID] = count
				continue
			}
			if binding.storage == canonicalReleaseStorageRawAllocator ||
				binding.storage == canonicalReleaseStorageRawAllocation {
				wantKind := ir.IRRawAllocatorDropV1
				if binding.storage == canonicalReleaseStorageRawAllocation {
					wantKind = ir.IRRawDropV1
				}
				if instr.Kind != wantKind ||
					!f.validCompositeCleanupGroupV1(fn, index, ref.PlanID) {
					return fmt.Errorf("lower: raw allocator cleanup group mismatch in %s", fn.Name)
				}
				count.drop++
				count.release++
				actual[ref.PlanID] = count
				continue
			}
			if len(binding.leaves) != 0 {
				leaf, leafOK := canonicalReleaseLeafForPath(
					binding.leaves,
					instr.ReleaseLeafPath,
				)
				metadataOK := leafOK &&
					(release.LeafPath == "" || release.LeafPath == instr.ReleaseLeafPath) &&
					instr.ReleaseLeafDescriptor == leaf.descriptorID &&
					instr.HasOwnerToken &&
					instr.OwnerTokenLocal == leaf.tokenLocal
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
				metadataOK = metadataOK && f.validCompositeCleanupGroupV1(fn, index, ref.PlanID)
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
			case ir.IRDropOwned:
				validLoad := index > 0 &&
					fn.Instrs[index-1].Kind == ir.IRLoadLocal &&
					fn.Instrs[index-1].Local == binding.local
				if binding.storage == canonicalReleaseStorageAllocation {
					_, tokenLocal, tokenOK := f.bindingForRef(ref)
					validLoad = tokenOK && instr.HasOwnerToken &&
						instr.OwnerTokenLocal == tokenLocal
					if strings.HasPrefix(release.ActionID, "cleanup:") ||
						index > 0 && fn.Instrs[index-1].Kind == ir.IRLoadLocal {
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
		if binding := f.bindings[release.BindingID]; len(binding.leaves) != 0 && release.LeafPath == "" {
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

func canonicalAllocationReleaseInstr(
	kind ir.IRInstrKind,
	ref ir.IRReleasePlanRefV1,
	tokenLocal int,
	pos frontend.Position,
) ir.IRInstr {
	return ir.IRInstr{
		Kind:            kind,
		LayoutID:        "layout:owned-allocation:v2",
		OwnershipDomain: ir.IROwnershipDomainHeap,
		ReleaseKind:     ir.IRReleaseKindWorkerSpanHeapV2,
		ReleasePlan:     ref,
		OwnerTokenLocal: tokenLocal,
		HasOwnerToken:   true,
		Pos:             pos,
	}
}

func (l *lowerer) emitCanonicalReleaseCleanup(
	edge string,
	pos frontend.Position,
) error {
	if l == nil || l.canonicalRelease == nil {
		return nil
	}
	if err := l.emitRawLoanCleanupV1(edge, pos); err != nil {
		return err
	}
	releases := l.canonicalRelease.cleanup(edge, pos)
	if err := l.emitCanonicalLocalAggregateClaimsV1(releases, pos); err != nil {
		return err
	}
	for _, release := range releases {
		binding, ok := l.canonicalRelease.bindings[release.BindingID]
		if !ok {
			return fmt.Errorf(
				"lower: canonical release lowering %s cleanup unknown binding %q",
				l.canonicalRelease.name,
				release.BindingID,
			)
		}
		ref := releasePlanIRRef(release)
		if release.LeafPath != "" {
			if err := l.emitCanonicalPartialDropV1(ref, pos); err != nil {
				return err
			}
			continue
		}
		if len(binding.leaves) != 0 {
			if err := l.emitCanonicalCompositeDropV1(binding, ref, pos); err != nil {
				return err
			}
			continue
		}
		if binding.storage == canonicalReleaseStorageRawFreeResult {
			if err := l.emitCanonicalRawFreeResultDropV1(binding, ref, pos); err != nil {
				return err
			}
			continue
		}
		if binding.storage == canonicalReleaseStorageRawAllocator {
			if err := l.emitCanonicalRawAllocatorDropV1(binding, ref, pos); err != nil {
				return err
			}
			continue
		}
		if binding.storage == canonicalReleaseStorageRawAllocation {
			if err := l.emitCanonicalRawAllocationDropV1(binding, ref, pos); err != nil {
				return err
			}
			continue
		}
		if binding.storage == canonicalReleaseStorageIsland {
			owner := &frontend.IdentExpr{Name: binding.localName, At: pos}
			if err := l.emitClearIslandSliceLocalsForFreeExpr(owner, pos); err != nil {
				return err
			}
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
			l.emit(canonicalAllocationReleaseInstr(
				ir.IRDropOwned,
				ref,
				tokenLocal,
				pos,
			))
			l.emit(canonicalAllocationReleaseInstr(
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
