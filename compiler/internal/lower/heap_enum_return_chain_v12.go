package lower

import (
	"slices"
	"strings"

	"tetra_language/compiler/internal/allocplan"
	"tetra_language/compiler/internal/callabi"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

// heapEnumReturnChainProofV12 authenticates a transfer-only carrier. The
// carrier has no persistent value local: its value lanes stay on the operand
// stack while its one owner-token lane is captured and returned.
type heapEnumReturnChainProofV12 struct {
	bindingID      string
	callTarget     string
	callSource     string
	returnSource   string
	callPlanID     string
	returnPlanID   string
	leafPath       string
	leafDescriptor string
	sourceSlots    int
	chainCallDepth int
}

func checkedHeapEnumReturnChainProofV12(
	checked semantics.CheckedFunc,
	prog plir.Function,
	planned allocplan.FunctionPlan,
	binding releasecontract.ReleaseBindingV1,
	descriptor releasecontract.ReleaseDescriptorV1,
	types map[string]*semantics.TypeInfo,
	descriptors map[string]releasecontract.ReleaseDescriptorV1,
	source *semantics.CheckedProgram,
) (heapEnumReturnChainProofV12, bool) {
	if source == nil || checked.Decl == nil || !checked.ExplicitMemoryRuntimeV2 ||
		checked.Async || checked.ThrowsType != "" || len(checked.Decl.Params) != 0 ||
		len(checked.Decl.Body) != 1 || checked.ReturnType != binding.TypeName ||
		checked.ReturnSlots <= 0 || prog.Name != checked.Name ||
		prog.ReleaseUnsupported != nil || planned.Name != checked.Name ||
		planned.ReleaseUnsupported != nil || len(planned.Allocations) != 0 ||
		len(planned.ReleaseBindings) != 1 || len(prog.ReleaseBindings) != 1 ||
		len(planned.Releases) != 2 || len(prog.Ops) != 2 ||
		binding.FunctionID != checked.Name || binding.ValueID != "local:$return" ||
		binding.TypeName != checked.ReturnType || binding.DescriptorID != descriptor.ID ||
		len(binding.Tokens) != 1 || len(binding.DropFlags) != 0 ||
		descriptor.Layout.Kind != releasecontract.ReleaseLayoutEnum ||
		descriptor.Action.Kind != releasecontract.ReleaseActionChildren ||
		!descriptor.EarlyReleaseSafe {
		return heapEnumReturnChainProofV12{}, false
	}
	info := types[binding.TypeName]
	leaves, supported := semantics.OwnedReleaseGuardedLeavesV2(binding.TypeName, types)
	if info == nil || info.Kind != semantics.TypeEnum ||
		info.SlotCount != checked.ReturnSlots || !supported || len(leaves) != 1 {
		return heapEnumReturnChainProofV12{}, false
	}
	leaf := leaves[0]
	token := binding.Tokens[0]
	leafPath := strings.ReplaceAll(leaf.Path, "/", ".")
	if leafPath == "" || leafPath != strings.ReplaceAll(token.LeafPath, "/", ".") ||
		!canonicalOwnedAllocationStorageType(leaf.TypeName) || len(leaf.Guards) != 1 ||
		leaf.Guards[0].Kind != releasecontract.ReleaseGuardEnumTagEq ||
		token.TokenOrdinal != 0 || token.TokenValueID == "" ||
		token.Allocation.Kind != releasecontract.ReleaseAllocationInherited ||
		token.Allocation.AllocationValueID != "" {
		return heapEnumReturnChainProofV12{}, false
	}
	lane, guards, leafDescriptor, exact := canonicalGuardedParamDescriptorPathV2(
		binding.DescriptorID,
		token.LeafPath,
		descriptors,
	)
	leafRelease := descriptors[leafDescriptor]
	leafStorage, leafSupported := canonicalReleaseStorageForDescriptor(leafRelease)
	if !exact || strings.ReplaceAll(lane, "/", ".") != leafPath ||
		len(guards) != 1 || guards[0].Kind != releasecontract.ReleaseGuardEnumTagEq ||
		guards[0].ValuePath != "tag" || guards[0].ExpectedOrdinal == nil ||
		*guards[0].ExpectedOrdinal != leaf.Guards[0].ExpectedOrdinal ||
		!leafSupported || leafStorage != canonicalReleaseStorageAllocation ||
		leafRelease.Action.Kind != releasecontract.ReleaseActionAllocation {
		return heapEnumReturnChainProofV12{}, false
	}
	ret, returned := checked.Decl.Body[0].(*frontend.ReturnStmt)
	call, called := ret.Value.(*frontend.CallExpr)
	if !returned || !called || len(call.Args) != 0 || call.Name == "" ||
		call.Name == checked.Name {
		return heapEnumReturnChainProofV12{}, false
	}
	callSource := releaseSource(call.At)
	returnSource := releaseSource(ret.At)
	callOp, returnOp := prog.Ops[0], prog.Ops[1]
	if callSource == "" || returnSource == "" || callOp.ID == "" || returnOp.ID == "" ||
		callOp.Kind != plir.OpCall || callOp.Block != "entry" ||
		callOp.Source != callSource || len(callOp.Inputs) != 0 ||
		len(callOp.Outputs) != 1 || callOp.Outputs[0] != binding.ValueID ||
		callOp.CallDispatch != plir.CallDispatchDirect || callOp.CallTarget != call.Name ||
		callOp.CallContractDigest == "" || !callOp.RequiresMemDomain ||
		callOp.MemoryCallABIContract == "" || callOp.LogicalCallABIDigest == "" ||
		callOp.Note != call.Name || returnOp.Kind != plir.OpReturn ||
		returnOp.Block != "entry" || returnOp.Source != returnSource ||
		len(returnOp.Inputs) != 1 || returnOp.Inputs[0] != binding.ValueID ||
		len(returnOp.Outputs) != 0 || binding.BirthID != callOp.ID+":output:0" ||
		binding.ID != "binding:"+checked.Name+":"+binding.BirthID {
		return heapEnumReturnChainProofV12{}, false
	}
	guardIDs, usesExact := heapEnumReturnChainUsesV12(
		callOp,
		returnOp,
		binding,
	)
	if !usesExact || len(guardIDs) != 1 {
		return heapEnumReturnChainProofV12{}, false
	}
	plirBinding := prog.ReleaseBindings[0]
	plannedBinding := planned.ReleaseBindings[0]
	if !heapEnumReturnChainBindingEqualV12(plirBinding, binding) ||
		!heapEnumReturnChainBindingEqualV12(plannedBinding, binding) ||
		!heapEnumReturnChainValuesV12(prog.Values, checked, binding, callSource) {
		return heapEnumReturnChainProofV12{}, false
	}
	produce, transfer, exact := heapEnumReturnChainPlansV12(
		planned,
		binding,
		callOp,
		returnOp,
		guardIDs,
	)
	if !exact {
		return heapEnumReturnChainProofV12{}, false
	}
	callerSig, callerFound := source.FuncSigs[checked.Name]
	calleeSig, calleeFound := source.FuncSigs[call.Name]
	if !callerFound || !calleeFound ||
		!heapEnumReturnChainSignatureV12(
			callerSig,
			binding.TypeName,
			binding.DescriptorID,
			checked.ReturnSlots,
		) ||
		!heapEnumReturnChainSignatureV12(
			calleeSig,
			binding.TypeName,
			binding.DescriptorID,
			checked.ReturnSlots,
		) {
		return heapEnumReturnChainProofV12{}, false
	}
	depth, rooted := heapEnumReturnChainRootedV12(
		source,
		call.Name,
		binding.TypeName,
		binding.DescriptorID,
		checked.ReturnSlots,
		leafPath,
		leaf.TypeName,
		map[string]bool{checked.Name: true},
	)
	if !rooted || depth <= 0 {
		return heapEnumReturnChainProofV12{}, false
	}
	return heapEnumReturnChainProofV12{
		bindingID:      binding.ID,
		callTarget:     call.Name,
		callSource:     callSource,
		returnSource:   returnSource,
		callPlanID:     produce.ID,
		returnPlanID:   transfer.ID,
		leafPath:       leafPath,
		leafDescriptor: leafDescriptor,
		sourceSlots:    checked.ReturnSlots,
		chainCallDepth: depth,
	}, true
}

func heapEnumReturnChainSignatureV12(
	sig semantics.FuncSig,
	typeName string,
	descriptorID string,
	sourceSlots int,
) bool {
	ref := sig.ReturnReleaseDescriptor
	return !sig.Generic && sig.ReleaseContractLocal &&
		sig.ReleaseLifecycleUnsupported == "" && !sig.Async && sig.ThrowsType == "" &&
		len(sig.ParamTypes) == 0 && sig.ParamSlots == 0 && sig.ReturnType == typeName &&
		sig.ReturnSlots == sourceSlots && ref != nil &&
		ref.Kind == releasecontract.DescriptorRefConcrete &&
		ref.DescriptorID == descriptorID
}

func heapEnumReturnChainRootedV12(
	source *semantics.CheckedProgram,
	name string,
	typeName string,
	descriptorID string,
	sourceSlots int,
	leafPath string,
	leafType string,
	active map[string]bool,
) (int, bool) {
	if source == nil || name == "" || active[name] {
		return 0, false
	}
	var checked semantics.CheckedFunc
	matches := 0
	for _, candidate := range source.Funcs {
		if candidate.Name == name {
			checked, matches = candidate, matches+1
		}
	}
	sig, found := source.FuncSigs[name]
	if matches != 1 || !found || checked.Decl == nil ||
		!checked.ExplicitMemoryRuntimeV2 || checked.Async || checked.ThrowsType != "" ||
		len(checked.Decl.Params) != 0 || len(checked.Decl.Body) != 1 ||
		checked.ReturnType != typeName || checked.ReturnSlots != sourceSlots ||
		!heapEnumReturnChainSignatureV12(sig, typeName, descriptorID, sourceSlots) {
		return 0, false
	}
	ret, returned := checked.Decl.Body[0].(*frontend.ReturnStmt)
	if !returned {
		return 0, false
	}
	constructor, constructed := semantics.HeapEnumConstructorProofForV12(
		checked.Decl,
		checked.ReturnType,
		ret.Value,
		source.Types,
		checked.Module,
		checked.Imports,
	)
	if constructed && heapEnumReturnChainConstructorRootV12(
		checked.ReturnType, source.Types, constructor,
	) {
		leaf, leafMatches := heapEnumConstructorProofLeafV12(constructor, leafPath)
		return 1, leafMatches == 1 && leaf.TypeName == leafType
	}
	call, called := ret.Value.(*frontend.CallExpr)
	if !called || len(call.Args) != 0 || call.Name == "" || call.Name == name {
		return 0, false
	}
	active[name] = true
	defer delete(active, name)
	depth, rooted := heapEnumReturnChainRootedV12(
		source,
		call.Name,
		typeName,
		descriptorID,
		sourceSlots,
		leafPath,
		leafType,
		active,
	)
	if !rooted {
		return 0, false
	}
	return depth + 1, true
}

func heapEnumReturnChainConstructorRootV12(
	typeName string,
	types map[string]*semantics.TypeInfo,
	proof semantics.HeapEnumConstructorProofV12,
) bool {
	leaves, supported := semantics.OwnedReleaseGuardedLeavesV2(typeName, types)
	if !supported || len(leaves) != 1 || len(proof.Leaves) != 1 ||
		len(leaves[0].Guards) == 0 {
		return false
	}
	leaf := proof.Leaves[0]
	return leaf.Value != nil && canonicalOwnedAllocationStorageType(leaf.TypeName) &&
		strings.ReplaceAll(leaf.Path, "/", ".") ==
			strings.ReplaceAll(leaves[0].Path, "/", ".") &&
		leaf.TypeName == leaves[0].TypeName
}

func heapEnumReturnChainUsesV12(
	call plir.Operation,
	ret plir.Operation,
	binding releasecontract.ReleaseBindingV1,
) ([]string, bool) {
	if len(call.ReleaseUses) != 1 || len(ret.ReleaseUses) != 1 {
		return nil, false
	}
	produce := call.ReleaseUses[0]
	transfer := ret.ReleaseUses[0]
	if produce.Role != plir.ReleaseUseProduce || transfer.Role != plir.ReleaseUseTransfer ||
		produce.BindingID != binding.ID || transfer.BindingID != binding.ID ||
		produce.DescriptorID != binding.DescriptorID ||
		transfer.DescriptorID != binding.DescriptorID || len(produce.GuardIDs) == 0 ||
		!slices.Equal(produce.GuardIDs, transfer.GuardIDs) {
		return nil, false
	}
	return append([]string(nil), produce.GuardIDs...), true
}

func heapEnumReturnChainBindingEqualV12(
	got releasecontract.ReleaseBindingV1,
	want releasecontract.ReleaseBindingV1,
) bool {
	if got.Schema != want.Schema || got.ID != want.ID || got.Digest != want.Digest ||
		got.FunctionID != want.FunctionID || got.ValueID != want.ValueID ||
		got.BirthID != want.BirthID || got.TypeName != want.TypeName ||
		got.DescriptorID != want.DescriptorID || len(got.Tokens) != 1 ||
		len(want.Tokens) != 1 || len(got.DropFlags) != 0 || len(want.DropFlags) != 0 {
		return false
	}
	return got.Tokens[0] == want.Tokens[0]
}

func heapEnumReturnChainValuesV12(
	values []plir.Value,
	checked semantics.CheckedFunc,
	binding releasecontract.ReleaseBindingV1,
	callSource string,
) bool {
	if len(values) != 2 {
		return false
	}
	value, token := values[0], values[1]
	wantToken := binding.Tokens[0].TokenValueID
	if value.ID != binding.ValueID {
		value, token = token, value
	}
	return value.ID == binding.ValueID && value.Kind == plir.ValueLocal &&
		value.Type == binding.TypeName && value.Source == callSource &&
		value.Region == "fn:"+checked.Name && value.Alloc == nil &&
		value.Provenance.Kind == plir.ProvenanceUnknown &&
		value.Provenance.Root == "$return" && value.Lifetime.Birth == binding.BirthID &&
		value.Lifetime.Death == "release" && value.Lifetime.Owner == "$return" &&
		value.Borrow == plir.BorrowMove && value.Escape == plir.EscapeNoEscape &&
		token.ID == wantToken && token.Kind == plir.ValueOwnerToken &&
		token.Type == "u64" && token.Source == callSource &&
		token.Region == "fn:"+checked.Name && token.Alloc == nil &&
		token.Provenance.Kind == plir.ProvenanceUnknown &&
		token.Provenance.Root == "owner-token:$return" &&
		token.Lifetime.Birth == binding.BirthID && token.Lifetime.Death == "release" &&
		token.Lifetime.Owner == binding.ValueID && token.Borrow == plir.BorrowMove &&
		token.Escape == plir.EscapeUnknown
}

func heapEnumReturnChainPlansV12(
	planned allocplan.FunctionPlan,
	binding releasecontract.ReleaseBindingV1,
	call plir.Operation,
	ret plir.Operation,
	guardIDs []string,
) (allocplan.ReleasePlanV1, allocplan.ReleasePlanV1, bool) {
	var produce, transfer allocplan.ReleasePlanV1
	produceCount, transferCount := 0, 0
	for _, plan := range planned.Releases {
		if !heapEnumReturnChainPlanV12(plan, binding, guardIDs) {
			return allocplan.ReleasePlanV1{}, allocplan.ReleasePlanV1{}, false
		}
		switch plan.Role {
		case plir.ReleaseUseProduce:
			produce, produceCount = plan, produceCount+1
		case plir.ReleaseUseTransfer:
			transfer, transferCount = plan, transferCount+1
		default:
			return allocplan.ReleasePlanV1{}, allocplan.ReleasePlanV1{}, false
		}
	}
	return produce, transfer, produceCount == 1 && transferCount == 1 &&
		produce.ActionID == call.ID && produce.ActionSource == call.Source &&
		transfer.ActionID == ret.ID && transfer.ActionSource == ret.Source
}

func heapEnumReturnChainPlanV12(
	plan allocplan.ReleasePlanV1,
	binding releasecontract.ReleaseBindingV1,
	guardIDs []string,
) bool {
	token := binding.Tokens[0]
	return plan.Schema != "" && plan.ID != "" && plan.Digest != "" &&
		plan.FunctionID == binding.FunctionID && plan.BindingID == binding.ID &&
		plan.BindingDigest == binding.Digest && plan.DescriptorID == binding.DescriptorID &&
		plan.DescriptorAction.Kind == releasecontract.ReleaseActionChildren &&
		plan.EarlyReleaseSafe && slices.Equal(plan.GuardIDs, guardIDs) &&
		len(plan.Tokens) == 1 && plan.Tokens[0].LeafPath == token.LeafPath &&
		plan.Tokens[0].TokenOrdinal == token.TokenOrdinal &&
		plan.Tokens[0].TokenValueID == token.TokenValueID &&
		plan.Tokens[0].AllocationKind == releasecontract.ReleaseAllocationInherited &&
		plan.Tokens[0].Allocation == nil && len(plan.DropFlags) == 0
}

func (f *canonicalReleaseFunction) heapEnumReturnChainLeavesV12(
	binding canonicalReleaseBinding,
) ([]canonicalReleaseLeaf, bool, error) {
	if f == nil {
		return nil, false, nil
	}
	proof, handled := f.heapEnumReturnChainsV12[binding.binding.ID]
	if !handled {
		return nil, false, nil
	}
	refuse := func(feature string) ([]canonicalReleaseLeaf, bool, error) {
		return nil, true, canonicalReleaseUnsupported(f.name, feature)
	}
	if proof.bindingID != binding.binding.ID || proof.callTarget == "" ||
		proof.callSource == "" || proof.returnSource == "" || proof.callPlanID == "" ||
		proof.returnPlanID == "" || proof.leafPath == "" || proof.leafDescriptor == "" ||
		proof.sourceSlots <= 0 || proof.chainCallDepth <= 0 || !binding.composite ||
		binding.entry || binding.localName != "$return" || binding.local != -1 ||
		binding.slots != proof.sourceSlots || len(binding.binding.Tokens) != 1 ||
		len(binding.binding.DropFlags) != 0 {
		return refuse("heap enum return-chain carrier changed")
	}
	token := binding.binding.Tokens[0]
	tokenLocal, found := f.tokenLocals[token.TokenValueID]
	descriptor := f.descriptors[proof.leafDescriptor]
	storage, supported := canonicalReleaseStorageForDescriptor(descriptor)
	if !found || tokenLocal < 0 ||
		strings.ReplaceAll(token.LeafPath, "/", ".") != proof.leafPath ||
		token.Allocation.Kind != releasecontract.ReleaseAllocationInherited ||
		!supported || storage != canonicalReleaseStorageAllocation {
		return refuse("heap enum return-chain leaf changed")
	}
	return []canonicalReleaseLeaf{{
		path:         proof.leafPath,
		descriptorID: proof.leafDescriptor,
		local:        -1,
		slots:        2,
		tokenValueID: token.TokenValueID,
		tokenLocal:   tokenLocal,
		storage:      canonicalReleaseStorageAllocation,
	}}, true, nil
}

func (f *canonicalReleaseFunction) heapEnumReturnChainReturnMatchesV12(
	fn ir.IRFunc,
	index int,
	binding canonicalReleaseBinding,
	ref ir.IRReleasePlanRefV1,
) bool {
	if f == nil || f.sourceCheckedProgramV1 == nil || index < 0 ||
		index >= len(fn.Instrs) {
		return false
	}
	proof, handled := f.heapEnumReturnChainsV12[binding.binding.ID]
	if !handled {
		return false
	}
	ret := fn.Instrs[index]
	if proof.bindingID != binding.binding.ID || fn.Name != f.name ||
		ret.Kind != ir.IRReturn || ret.ReleaseTransferPlan != ref ||
		ref.PlanID != proof.returnPlanID || ref.BindingID != proof.bindingID ||
		releaseSource(ret.Pos) != proof.returnSource || ret.HasOwnerToken ||
		len(binding.leaves) != 1 {
		return false
	}
	leaf := binding.leaves[0]
	if leaf.path != proof.leafPath || leaf.descriptorID != proof.leafDescriptor ||
		leaf.local != -1 || leaf.slots != 2 || leaf.tokenLocal < 0 ||
		leaf.tokenLocal != f.tokenLocals[leaf.tokenValueID] {
		return false
	}
	callerSig, callerFound := f.sourceCheckedProgramV1.FuncSigs[f.name]
	calleeSig, calleeFound := f.sourceCheckedProgramV1.FuncSigs[proof.callTarget]
	callerABI, callerErr := deriveLinuxX64OwnerTokenLoweringABI(
		f.name,
		callerSig,
		f.types,
		f.sourceCheckedProgramV1.ReleaseDescriptors,
		"linux-x64",
		true,
	)
	calleeABI, calleeErr := deriveLinuxX64OwnerTokenLoweringABI(
		proof.callTarget,
		calleeSig,
		f.types,
		f.sourceCheckedProgramV1.ReleaseDescriptors,
		"linux-x64",
		true,
	)
	if !callerFound || !calleeFound || callerErr != nil || calleeErr != nil ||
		callerABI == nil || calleeABI == nil ||
		!heapEnumReturnChainResultABIV12(callerABI, proof) ||
		!heapEnumReturnChainResultABIV12(calleeABI, proof) ||
		fn.ReturnSlots != callerABI.contract.ResultSlotCount ||
		fn.CallABIDigest != callerABI.contract.Digest ||
		fn.LogicalCallABIDigest != callerABI.contract.LogicalDigest ||
		fn.ParamSlots != physicalParamSlots(callerSig.ParamSlots, callerABI) {
		return false
	}
	callIndex := -1
	for candidate, instr := range fn.Instrs {
		if instr.ReleaseProducePlan.PlanID != proof.callPlanID {
			continue
		}
		if callIndex >= 0 {
			return false
		}
		callIndex = candidate
	}
	if callIndex < 0 || callIndex+3 != index {
		return false
	}
	call := fn.Instrs[callIndex]
	store := fn.Instrs[callIndex+1]
	load := fn.Instrs[callIndex+2]
	produce := f.expected[proof.callPlanID]
	if call.Kind != ir.IRCall || call.Name != proof.callTarget ||
		call.ReleaseProducePlan != releasePlanIRRef(produce) ||
		call.ReleaseConsumePlan != (ir.IRReleasePlanRefV1{}) ||
		call.ReleaseTransferPlan != (ir.IRReleasePlanRefV1{}) ||
		call.HasOwnerToken || call.HasConsumeOwnerToken ||
		call.ArgSlots != physicalParamSlots(calleeSig.ParamSlots, calleeABI) ||
		call.RetSlots != calleeABI.contract.ResultSlotCount ||
		call.CallABIDigest != calleeABI.contract.Digest ||
		call.LogicalCallABIDigest != calleeABI.contract.LogicalDigest ||
		call.RequiresMemDomain != calleeABI.contract.RequiresMemDomain ||
		releaseSource(call.Pos) != proof.callSource ||
		store.Kind != ir.IRStoreLocal || store.Local != leaf.tokenLocal ||
		releaseSource(store.Pos) != proof.callSource ||
		load.Kind != ir.IRLoadLocal || load.Local != leaf.tokenLocal ||
		releaseSource(load.Pos) != proof.returnSource {
		return false
	}
	return true
}

func heapEnumReturnChainResultABIV12(
	abi *linuxX64OwnerTokenLoweringABI,
	proof heapEnumReturnChainProofV12,
) bool {
	if abi == nil || abi.contract.Throws || !abi.contract.RequiresMemDomain ||
		abi.contract.RequiresPrivacyContext || abi.contract.ResultValueSlots != proof.sourceSlots ||
		abi.contract.InoutValueSlots != 0 || abi.contract.ErrorValueSlots != 0 ||
		abi.contract.ResultSlotCount != proof.sourceSlots+1 ||
		len(abi.contract.ResultSlots) != proof.sourceSlots+1 ||
		len(abi.contract.ParamTokenSlots) != 0 {
		return false
	}
	for index, slot := range abi.contract.ResultSlots {
		if slot.Slot != index {
			return false
		}
		if index < proof.sourceSlots {
			if slot.Kind != callabi.LinuxX64SlotResultValueV2 || slot.Token != nil {
				return false
			}
			continue
		}
		if slot.Kind != callabi.LinuxX64SlotResultTokenV2 || slot.Token == nil ||
			slot.Token.Site != callabi.OwnerTokenLaneSiteResultV1 ||
			slot.Token.ParamIndex != callabi.OwnerTokenNoParamV1 ||
			slot.Token.Kind != callabi.OwnerTokenLaneAuthorityV1 ||
			strings.ReplaceAll(slot.Token.LeafPath, "/", ".") != proof.leafPath {
			return false
		}
	}
	return true
}
