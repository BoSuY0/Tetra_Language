package plir

import (
	"fmt"
	"sort"
	"strings"
	"tetra_language/compiler/ir/callabi"
	"tetra_language/compiler/runtime/runtimeabi"
)

func VerifyFunction(fn Function) error {
	if err := verifyCollectionElementReadsV2(fn); err != nil {
		return err
	}
	if err := verifyIslandCollectionTransportsV12(fn); err != nil {
		return err
	}
	if err := verifyCollectionElementStoresV2(fn); err != nil {
		return err
	}
	if err := verifyReleaseUnsupportedMarker(fn); err != nil {
		return err
	}
	if err := verifyFunctionSummaryGenericArity(fn); err != nil {
		return err
	}
	if fn.Summary != nil && plirOwnedAllocationSliceType(fn.Summary.ThrowsType) &&
		fn.Summary.ThrowReleaseDescriptor == nil {
		return fmt.Errorf(
			"plir verifier: %s owned allocation slice throw is missing authenticated release metadata",
			fn.Name,
		)
	}
	values := map[string]Value{}
	for _, value := range fn.Values {
		if value.ID == "" {
			return fmt.Errorf("plir verifier: %s has value with empty id", fn.Name)
		}
		if _, exists := values[value.ID]; exists {
			return fmt.Errorf("plir verifier: %s duplicate value %q", fn.Name, value.ID)
		}
		if value.Type == "" {
			return fmt.Errorf(
				"plir verifier: %s value %q has empty type",
				fn.Name,
				value.ID,
			)
		}
		if value.Kind == ValueAllocIntent {
			if value.Alloc == nil {
				return fmt.Errorf(
					"plir verifier: %s alloc intent %q has nil alloc metadata",
					fn.Name,
					value.ID,
				)
			}
			if value.Alloc.ElementType == "" || value.Alloc.ElementSize <= 0 {
				return fmt.Errorf(
					"plir verifier: %s alloc intent %q has invalid element metadata",
					fn.Name,
					value.ID,
				)
			}
			if value.Alloc.LengthExpr == "" {
				return fmt.Errorf(
					"plir verifier: %s alloc intent %q has empty length expression",
					fn.Name,
					value.ID,
				)
			}
			if value.Alloc.ZeroGuardStatus == "" ||
				value.Alloc.NegativeGuardStatus == "" ||
				value.Alloc.OverflowGuardStatus == "" {
				return fmt.Errorf(
					"plir verifier: %s alloc intent %q missing allocation length guard status",
					fn.Name,
					value.ID,
				)
			}
		}
		values[value.ID] = value
	}
	for position := range fn.Ops {
		op := &fn.Ops[position]
		if err := verifyOperationMemoryCallABI(fn.Name, op); err != nil {
			return err
		}
		if err := verifyOperationAsyncSuspendPointV1(&fn, op); err != nil {
			return err
		}
		if op.Kind != OpCall || op.CallDispatch != CallDispatchIndirect {
			continue
		}
		for _, output := range op.Outputs {
			value, ok := values[output]
			if ok && plirOwnedAllocationSliceType(value.Type) &&
				value.Borrow == BorrowNone {
				return fmt.Errorf(
					("plir verifier: %s indirect call returns owned allocation " +
						"slice %q without authenticated function-type release ABI"),
					fn.Name,
					value.Type,
				)
			}
		}
	}
	if err := verifyCleanupPlan(fn); err != nil {
		return err
	}
	blocks, ops, err := verifyCFGPositions(fn)
	if err != nil {
		return err
	}
	proofGuards, err := verifyProofWiring(fn, blocks, ops)
	if err != nil {
		return err
	}
	proofTerms, err := verifyProofTerms(fn, proofGuards)
	if err != nil {
		return err
	}
	rangeProofs := map[string]bool{}
	indexFactsByProof := map[string][]Fact{}
	for _, fact := range fn.RangeFacts {
		if fact.Value == "" {
			return fmt.Errorf("plir verifier: %s range fact has empty value", fn.Name)
		}
		if fact.Source == "" {
			return fmt.Errorf(
				"plir verifier: %s range fact for %q requires source",
				fn.Name,
				fact.Value,
			)
		}
		if fact.Lower.Kind == BoundConst && fact.Upper.Kind == BoundConst &&
			fact.Lower.Const > fact.Upper.Const {
			return fmt.Errorf(
				"plir verifier: %s range fact for %q lower bound exceeds upper bound",
				fn.Name,
				fact.Value,
			)
		}
		if fact.ProofID != "" {
			if _, ok := proofGuards[fact.ProofID]; !ok {
				return fmt.Errorf(
					"plir verifier: %s range fact for %q references unknown proof id %q",
					fn.Name,
					fact.Value,
					fact.ProofID,
				)
			}
			if term, ok := proofTerms[fact.ProofID]; ok && term.Kind == "bounds_check" &&
				(term.IndexValueID != fact.Value || (fact.Lower.Kind == BoundConst && fact.Lower.Const < 0)) {
				return fmt.Errorf("plir verifier: %s range fact for %q does not authorize proof %q",
					fn.Name, fact.Value, fact.ProofID)
			}
			rangeProofs[fact.ProofID] = true
		}
	}
	for _, fact := range fn.Facts {
		if fact.ID == "" {
			return fmt.Errorf("plir verifier: %s has fact with empty id", fn.Name)
		}
		value, hasValue := values[fact.ValueID]
		if fact.ValueID != "" && !hasValue {
			return fmt.Errorf(
				"plir verifier: %s fact %q references unknown value %q",
				fn.Name,
				fact.ID,
				fact.ValueID,
			)
		}
		if fact.IslandID != "" {
			if fact.Epoch <= 0 {
				return fmt.Errorf(
					"plir verifier: %s fact %q island_id requires positive epoch",
					fn.Name,
					fact.ID,
				)
			}
			if fact.BaseID == "" {
				return fmt.Errorf(
					"plir verifier: %s fact %q island_id requires base_id",
					fn.Name,
					fact.ID,
				)
			}
			if hasValue && value.Provenance.Kind != ProvenanceIsland {
				return fmt.Errorf(
					"plir verifier: %s fact %q island_id contradicts non-island value %q",
					fn.Name,
					fact.ID,
					fact.ValueID,
				)
			}
		}
		if fact.Epoch > 0 && fact.IslandID == "" {
			return fmt.Errorf(
				"plir verifier: %s fact %q epoch requires island_id",
				fn.Name,
				fact.ID,
			)
		}
		switch fact.Kind {
		case FactLenStable:
			if !hasValue {
				return fmt.Errorf(
					"plir verifier: %s fact %q len_stable requires a value",
					fn.Name,
					fact.ID,
				)
			}
			if value.Provenance.Kind == ProvenanceUnknown ||
				value.Provenance.Kind == "" {
				return fmt.Errorf(
					"plir verifier: %s fact %q len_stable requires known provenance for %q",
					fn.Name,
					fact.ID,
					fact.ValueID,
				)
			}
		case FactIndexInRange:
			if !hasValue {
				return fmt.Errorf(
					"plir verifier: %s fact %q index_in_range requires an index value",
					fn.Name,
					fact.ID,
				)
			}
			if fact.Range == "" {
				return fmt.Errorf(
					"plir verifier: %s fact %q index_in_range requires a range",
					fn.Name,
					fact.ID,
				)
			}
			if fact.ProofID == "" {
				return fmt.Errorf(
					"plir verifier: %s fact %q index_in_range requires proof id",
					fn.Name,
					fact.ID,
				)
			}
			if _, ok := proofGuards[fact.ProofID]; !ok {
				return fmt.Errorf(
					"plir verifier: %s fact %q index_in_range references unknown proof id %q",
					fn.Name,
					fact.ID,
					fact.ProofID,
				)
			}
			rangeProofs[fact.ProofID] = true
			indexFactsByProof[fact.ProofID] = append(
				indexFactsByProof[fact.ProofID],
				fact,
			)
		case FactProvenanceKnown:
			if !hasValue {
				return fmt.Errorf(
					"plir verifier: %s fact %q provenance_known requires a value",
					fn.Name,
					fact.ID,
				)
			}
			if value.Provenance.Kind == ProvenanceUnknown ||
				value.Provenance.Kind == "" {
				return fmt.Errorf(
					"plir verifier: %s fact %q provenance_known contradicts unknown provenance for %q",
					fn.Name,
					fact.ID,
					fact.ValueID,
				)
			}
		case FactProvenanceUnknown:
			if !hasValue {
				return fmt.Errorf(
					"plir verifier: %s fact %q provenance_unknown requires a value",
					fn.Name,
					fact.ID,
				)
			}
			if value.Provenance.Kind != ProvenanceUnknown &&
				value.Provenance.Kind != ProvenanceExternal {
				return fmt.Errorf(
					"plir verifier: %s fact %q provenance_unknown contradicts known provenance for %q",
					fn.Name,
					fact.ID,
					fact.ValueID,
				)
			}
		case FactNoAlias:
			if !hasValue {
				return fmt.Errorf(
					"plir verifier: %s fact %q no_alias requires a value",
					fn.Name,
					fact.ID,
				)
			}
			if value.Borrow != BorrowMut {
				return fmt.Errorf(
					"plir verifier: %s fact %q no_alias requires mutable borrow for %q",
					fn.Name,
					fact.ID,
					fact.ValueID,
				)
			}
			if value.Kind != ValueParam || value.Provenance.Kind != ProvenanceParam {
				return fmt.Errorf(
					"plir verifier: %s fact %q no_alias requires parameter provenance for %q",
					fn.Name,
					fact.ID,
					fact.ValueID,
				)
			}
			if value.Lifetime.Birth == "" || value.Lifetime.Death == "" ||
				value.Lifetime.Owner == "" {
				return fmt.Errorf(
					"plir verifier: %s fact %q no_alias requires bounded lifetime for %q",
					fn.Name,
					fact.ID,
					fact.ValueID,
				)
			}
		case FactDerivedWindow:
			if !hasValue {
				return fmt.Errorf(
					"plir verifier: %s fact %q derived_window requires a value",
					fn.Name,
					fact.ID,
				)
			}
			if fact.Range == "" {
				return fmt.Errorf(
					"plir verifier: %s fact %q derived_window requires a range",
					fn.Name,
					fact.ID,
				)
			}
			if fact.Source == "" {
				return fmt.Errorf(
					"plir verifier: %s fact %q derived_window requires source",
					fn.Name,
					fact.ID,
				)
			}
		case FactMoved:
			if !hasValue {
				return fmt.Errorf(
					"plir verifier: %s fact %q moved requires a value",
					fn.Name,
					fact.ID,
				)
			}
			if strings.TrimSpace(fact.Source) == "" {
				return fmt.Errorf(
					"plir verifier: %s fact %q moved requires source",
					fn.Name,
					fact.ID,
				)
			}
			if strings.TrimSpace(fact.Reason) == "" {
				return fmt.Errorf(
					"plir verifier: %s fact %q moved requires reason",
					fn.Name,
					fact.ID,
				)
			}
			if value.Borrow == BorrowImm || value.Borrow == BorrowMut {
				return fmt.Errorf(
					"plir verifier: %s fact %q moved contradicts borrowed value %q",
					fn.Name,
					fact.ID,
					fact.ValueID,
				)
			}
		case FactIslandEpochAdvanced:
			if fact.IslandID == "" || fact.Epoch <= 0 || fact.BaseID == "" {
				return fmt.Errorf(
					("plir verifier: %s fact %q island_epoch_advanced requires island_" +
						"id, positive epoch, and base_id"),
					fn.Name,
					fact.ID,
				)
			}
			if strings.TrimSpace(fact.Source) == "" {
				return fmt.Errorf(
					"plir verifier: %s fact %q island_epoch_advanced requires source",
					fn.Name,
					fact.ID,
				)
			}
			if strings.TrimSpace(fact.Reason) == "" {
				return fmt.Errorf(
					"plir verifier: %s fact %q island_epoch_advanced requires reason",
					fn.Name,
					fact.ID,
				)
			}
		}
	}
	for _, use := range fn.ProofUses {
		if !rangeProofs[use.ProofID] {
			return fmt.Errorf(
				"plir verifier: %s proof use %q has no explicit range proof fact",
				fn.Name,
				use.ProofID,
			)
		}
		if _, ok := proofTerms[use.ProofID]; !ok {
			return fmt.Errorf(
				"plir verifier: %s proof use %q has no typed proof term",
				fn.Name,
				use.ProofID,
			)
		}
	}
	for _, term := range fn.ProofTerms {
		if term.Kind != "bounds_check" {
			continue
		}
		if !typedProofTermMatchesIndexFact(term, indexFactsByProof[term.ID]) {
			return fmt.Errorf(
				("plir verifier: %s typed proof term %q subject base/index/range " +
					"does not match index_in_range fact"),
				fn.Name,
				term.ID,
			)
		}
	}
	if err := verifyFunctionFactConsistency(fn, values); err != nil {
		return err
	}
	if err := verifyFunctionSummaryCompleteness(fn, values); err != nil {
		return err
	}
	if err := validateFunctionSummarySemanticContract(fn.Name, fn.Summary); err != nil {
		return fmt.Errorf("plir verifier: %w", err)
	}
	return nil
}

func verifyOperationMemoryCallABI(functionName string, op *Operation) error {
	if op.CallNoUnwind && (op.Kind != OpCall || op.CallDispatch != CallDispatchDirect ||
		op.CallTarget == "") {
		return fmt.Errorf("plir verifier: %s invalid non-unwinding call at %s", functionName, op.ID)
	}
	if !op.RequiresMemDomain && !op.RequiresPrivacyContext {
		if op.CallContractDigest != "" || op.MemoryCallABIContract != "" ||
			op.PrivacyCallABIContract != "" || op.LogicalCallABIDigest != "" {
			return fmt.Errorf(
				"plir verifier: %s operation %q carries partial CallABI metadata",
				functionName,
				op.ID,
			)
		}
		return nil
	}
	if op.Kind != OpCall {
		return fmt.Errorf(
			"plir verifier: %s non-call operation %q requires a memory domain",
			functionName,
			op.ID,
		)
	}
	if op.CallDispatch == CallDispatchExternal {
		return fmt.Errorf(
			"plir verifier: %s external authority-bearing call %q is forbidden by CallABI v3",
			functionName,
			op.ID,
		)
	}
	if op.RequiresMemDomain &&
		op.MemoryCallABIContract != callabi.MemoryCallABIContractDigestV3 {
		return fmt.Errorf(
			"plir verifier: %s call %q Memory CallABI %q, want %q",
			functionName,
			op.ID,
			op.MemoryCallABIContract,
			callabi.MemoryCallABIContractDigestV3,
		)
	}
	if !op.RequiresMemDomain && op.MemoryCallABIContract != "" {
		return fmt.Errorf(
			"plir verifier: %s call %q has Memory metadata without Memory authority",
			functionName,
			op.ID,
		)
	}
	if op.RequiresPrivacyContext &&
		op.PrivacyCallABIContract != callabi.PrivacyCallABIContractDigestV1 {
		return fmt.Errorf(
			"plir verifier: %s call %q privacy CallABI %q, want %q",
			functionName,
			op.ID,
			op.PrivacyCallABIContract,
			callabi.PrivacyCallABIContractDigestV1,
		)
	}
	if !op.RequiresPrivacyContext && op.PrivacyCallABIContract != "" {
		return fmt.Errorf(
			"plir verifier: %s call %q has privacy metadata without privacy authority",
			functionName,
			op.ID,
		)
	}
	expected, err := callabi.DeriveLogicalCallABIDigestV3(
		callabi.LogicalCallABIRequestV3{
			FunctionContractDigest: op.CallContractDigest,
			RequiresMemDomain:      op.RequiresMemDomain,
			RequiresPrivacyContext: op.RequiresPrivacyContext,
		},
	)
	if err != nil {
		return fmt.Errorf(
			"plir verifier: %s call %q semantic contract identity: %w",
			functionName,
			op.ID,
			err,
		)
	}
	if op.LogicalCallABIDigest != expected {
		return fmt.Errorf(
			"plir verifier: %s call %q logical CallABI digest %q, want %q",
			functionName,
			op.ID,
			op.LogicalCallABIDigest,
			expected,
		)
	}
	return nil
}

func verifyOperationAsyncSuspendPointV1(fn *Function, op *Operation) error {
	point := op.AsyncSuspendPoint
	if point == nil {
		return nil
	}
	if op.Kind != OpCall || point.Schema != AsyncSuspendPointSchemaV1 ||
		point.ResumeOwnerSource != AsyncResumeOwnerSourceV1 {
		return fmt.Errorf(
			"plir verifier: %s operation %q has a noncanonical async suspend point",
			fn.Name,
			op.ID,
		)
	}
	if fn.Summary == nil || !fn.Summary.Async {
		return fmt.Errorf(
			("plir verifier: %s operation %q has async suspend metadata " +
				"outside an async function"),
			fn.Name,
			op.ID,
		)
	}
	if point.FrameStoresMemoryBinding {
		return fmt.Errorf(
			("plir verifier: %s operation %q async suspend frame stores " +
				"a forgeable Memory binding"),
			fn.Name,
			op.ID,
		)
	}
	if err := verifyAsyncCleanupFrameV1(*fn, *op); err != nil {
		return err
	}
	if fn.Summary.RequiresMemDomain {
		if !point.ResumeReacquiresMemoryBinding ||
			point.MemoryProviderDigest != runtimeabi.MemoryRuntimeV2FullProviderDigestHex ||
			point.CallerLogicalCallABIDigest != fn.Summary.LogicalCallABIDigest ||
			point.AwaitedLogicalCallABIDigest != op.LogicalCallABIDigest {
			return fmt.Errorf(
				("plir verifier: %s operation %q async suspend point has stale " +
					"or substituted identity"),
				fn.Name,
				op.ID,
			)
		}
		return nil
	}
	if point.ResumeReacquiresMemoryBinding || point.MemoryProviderDigest != "" ||
		point.CallerLogicalCallABIDigest != "" || point.AwaitedLogicalCallABIDigest != "" {
		return fmt.Errorf(
			("plir verifier: %s operation %q async suspend point has " +
				"partial Memory identity"),
			fn.Name,
			op.ID,
		)
	}
	return nil
}

func verifyAsyncCleanupFrameV1(fn Function, op Operation) error {
	point := op.AsyncSuspendPoint
	if point == nil {
		return nil
	}
	if point.CleanupDigest != fn.CleanupDigest ||
		point.ResumeEdgeID != op.ID+":resume" ||
		point.CancelEdgeID != op.ID+":cancel" ||
		point.DestroyEdgeID != op.ID+":destroy" ||
		point.TerminalPolicy != AsyncFrameTerminalPolicyV1 {
		return fmt.Errorf(
			"plir verifier: %s operation %q has incomplete async cleanup edges",
			fn.Name,
			op.ID,
		)
	}
	digest, err := AsyncFrameLayoutDigestV1(*point)
	if err != nil || digest != point.FrameLayoutDigest {
		return fmt.Errorf(
			"plir verifier: %s operation %q async frame layout digest mismatch",
			fn.Name,
			op.ID,
		)
	}
	bindingByID := make(map[string]ReleaseBindingV1, len(fn.ReleaseBindings))
	birthAt := map[string]int{}
	for _, binding := range fn.ReleaseBindings {
		bindingByID[binding.ID] = binding
		if strings.HasPrefix(binding.BirthID, "entry:param:") {
			birthAt[binding.ID] = -1
		}
	}
	opIndex := -1
	for index, candidate := range fn.Ops {
		for _, use := range candidate.ReleaseUses {
			if use.Role == ReleaseUseProduce {
				birthAt[use.BindingID] = index
			}
		}
		if candidate.ID == op.ID {
			opIndex = index
		}
	}
	if opIndex < 0 {
		return fmt.Errorf("plir verifier: %s missing async operation %q", fn.Name, op.ID)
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
	var expected []ReleaseBindingV1
	for _, binding := range fn.ReleaseBindings {
		born, known := birthAt[binding.ID]
		_, usedAtSuspend := roles[binding.ID]
		if !known && !usedAtSuspend || known && born > opIndex {
			continue
		}
		expected = append(expected, binding)
	}
	sort.Slice(expected, func(i, j int) bool { return expected[i].ID < expected[j].ID })
	if len(point.ReleaseBindings) != len(expected) {
		return fmt.Errorf(
			"plir verifier: %s operation %q async frame binding count mismatch",
			fn.Name,
			op.ID,
		)
	}
	for index, frameBinding := range point.ReleaseBindings {
		binding, ok := bindingByID[frameBinding.BindingID]
		if !ok || binding.ID != expected[index].ID ||
			frameBinding.ValueID != binding.ValueID ||
			frameBinding.DescriptorID != binding.DescriptorID {
			return fmt.Errorf(
				"plir verifier: %s operation %q has substituted async frame binding",
				fn.Name,
				op.ID,
			)
		}
		role := roles[binding.ID]
		if role == "" {
			role = AsyncFrameBindingCaptureV1
		}
		if frameBinding.Role != role ||
			!asyncFrameBindingSlotsMatchV1(binding, frameBinding) {
			return fmt.Errorf(
				"plir verifier: %s operation %q has incomplete async frame authority",
				fn.Name,
				op.ID,
			)
		}
	}
	return nil
}

func asyncFrameBindingSlotsMatchV1(
	binding ReleaseBindingV1,
	frame AsyncFrameReleaseBindingV1,
) bool {
	var tokens, live []string
	for _, token := range binding.Tokens {
		tokens = append(tokens, token.TokenValueID)
	}
	for _, flag := range binding.DropFlags {
		if flag.StateValueID != "" {
			live = append(live, flag.StateValueID)
		}
	}
	if len(tokens) != len(frame.TokenValueIDs) ||
		len(live) != len(frame.LiveStateValueIDs) ||
		frame.TokenIsLiveState != (len(live) == 0) {
		return false
	}
	for index := range tokens {
		if tokens[index] != frame.TokenValueIDs[index] {
			return false
		}
	}
	for index := range live {
		if live[index] != frame.LiveStateValueIDs[index] {
			return false
		}
	}
	return true
}

func verifyProgramCallABIIdentities(prog *Program) error {
	functions := make(map[string]Function, len(prog.Funcs))
	for _, fn := range prog.Funcs {
		functions[fn.Name] = fn
	}
	for _, caller := range prog.Funcs {
		for position := range caller.Ops {
			if caller.Ops[position].Kind != OpCall || caller.Ops[position].CallTarget == "" {
				continue
			}
			op := caller.Ops[position]
			target, known := functions[op.CallTarget]
			if !known || target.Summary == nil {
				continue
			}
			expected := target.Summary
			if op.CallNoUnwind && (expected.ThrowsType != "" || expected.Async) {
				return fmt.Errorf("plir verifier: %s call %s hides an unwind edge",
					caller.Name, op.ID)
			}
			if op.RequiresMemDomain != expected.RequiresMemDomain {
				return fmt.Errorf(
					"plir verifier: %s call %q requires_mem_domain does not match target %s",
					caller.Name,
					op.ID,
					target.Name,
				)
			}
			if op.RequiresPrivacyContext != expected.RequiresPrivacyContext {
				return fmt.Errorf(
					"plir verifier: %s call %q requires_privacy_context does not match target %s",
					caller.Name,
					op.ID,
					target.Name,
				)
			}
			if !expected.RequiresMemDomain && !expected.RequiresPrivacyContext {
				continue
			}
			memoryContract := ""
			if expected.RequiresMemDomain {
				memoryContract = expected.MemoryCallABIContract
			}
			privacyContract := ""
			if expected.RequiresPrivacyContext {
				privacyContract = expected.PrivacyCallABIContract
			}
			if op.CallContractDigest != expected.ContractDigest ||
				op.MemoryCallABIContract != memoryContract ||
				op.PrivacyCallABIContract != privacyContract ||
				op.LogicalCallABIDigest != expected.LogicalCallABIDigest {
				return fmt.Errorf(
					"plir verifier: %s call %q CallABI identity does not match target %s",
					caller.Name,
					op.ID,
					target.Name,
				)
			}
		}
	}
	return nil
}

// plirOwnedAllocationSliceType names the slice types an allocation is born
// into, and it must name exactly the set the checker names in
// ownedAllocationSliceType. The two are read by different halves of the same
// decision -- the checker decides which frames carry a claim, this file
// decides which of them the plan is allowed to leave unauthenticated -- so a
// type in one list and not the other is a hole rather than a difference of
// opinion. []bool was missing here while core.make_bool sat beside the other
// three in the allocation plan, the release materializer and the release
// proofs; the two refusals that read this predicate therefore let a []bool
// throw and a []bool indirect call through without release metadata.
func plirOwnedAllocationSliceType(typeName string) bool {
	switch typeName {
	case "[]u8", "[]u16", "[]i32", "[]bool":
		return true
	default:
		return false
	}
}

func verifyReleaseUnsupportedMarker(fn Function) error {
	if fn.ReleaseUnsupported == nil {
		if fn.Summary != nil && fn.Summary.ReleaseLifecycleUnsupported != "" {
			return fmt.Errorf(
				("plir verifier: %s function summary requires release lifecycle " +
					"unsupported marker"),
				fn.Name,
			)
		}
		return nil
	}
	if err := ValidateReleaseLifecycleUnsupportedV1(
		fn.ReleaseUnsupported,
	); err != nil {
		return fmt.Errorf(
			"plir verifier: %s invalid release lifecycle marker: %w",
			fn.Name,
			err,
		)
	}
	semanticMarker := fn.Summary != nil &&
		fn.Summary.ReleaseLifecycleUnsupported ==
			fn.ReleaseUnsupported.Reason
	if !semanticMarker {
		return fmt.Errorf(
			("plir verifier: %s release lifecycle marker is not authenticated " +
				"by the function summary"),
			fn.Name,
		)
	}
	if fn.ReleaseUnsupported.FunctionID != fn.Name ||
		fn.ReleaseUnsupported.ContractDigest != fn.Summary.ContractDigest {
		return fmt.Errorf(
			("plir verifier: %s release lifecycle marker is not bound to " +
				"the authenticated function contract"),
			fn.Name,
		)
	}
	switch fn.ReleaseUnsupported.Reason {
	case ReleaseLifecycleUnsupportedAggregateTransferReasonV1:
		if fn.Summary == nil ||
			fn.Summary.ReleaseLifecycleUnsupported !=
				fn.ReleaseUnsupported.Reason {
			return fmt.Errorf(
				("plir verifier: %s aggregate-transfer release lifecycle marker " +
					"does not match the authenticated function summary"),
				fn.Name,
			)
		}
	case ReleaseLifecycleUnsupportedControlFlowReasonV1:
		if fn.Summary != nil &&
			fn.Summary.ReleaseLifecycleUnsupported != "" &&
			fn.Summary.ReleaseLifecycleUnsupported !=
				fn.ReleaseUnsupported.Reason {
			return fmt.Errorf(
				("plir verifier: %s control-flow release lifecycle marker does " +
					"not match the authenticated function summary"),
				fn.Name,
			)
		}
	case ReleaseLifecycleUnsupportedCleanupFrameReasonV1:
		if fn.Summary == nil ||
			fn.Summary.ReleaseLifecycleUnsupported !=
				fn.ReleaseUnsupported.Reason {
			return fmt.Errorf(
				("plir verifier: %s cleanup-frame release lifecycle marker does " +
					"not match the authenticated function summary"),
				fn.Name,
			)
		}
	}
	if len(fn.ReleaseBindings) != 0 {
		return fmt.Errorf(
			("plir verifier: %s release lifecycle unsupported marker cannot " +
				"coexist with release bindings"),
			fn.Name,
		)
	}
	for _, op := range fn.Ops {
		if len(op.ReleaseUses) != 0 {
			return fmt.Errorf(
				("plir verifier: %s release lifecycle unsupported marker cannot " +
					"coexist with release uses"),
				fn.Name,
			)
		}
	}
	if len(fn.CleanupPlan) != 0 || fn.CleanupDigest != "" {
		return fmt.Errorf(
			("plir verifier: %s release lifecycle unsupported marker cannot " +
				"coexist with cleanup actions"),
			fn.Name,
		)
	}
	for _, value := range fn.Values {
		if value.Kind == ValueOwnerToken || value.Kind == ValueDropState {
			return fmt.Errorf(
				("plir verifier: %s release lifecycle unsupported marker cannot " +
					"coexist with hidden release values"),
				fn.Name,
			)
		}
	}
	return nil
}

func verifyFunctionSummaryGenericArity(fn Function) error {
	if fn.Summary == nil {
		return nil
	}
	if fn.Summary.GenericArity < 0 {
		return fmt.Errorf(
			"plir verifier: %s generic arity must be non-negative",
			fn.Name,
		)
	}
	if fn.Summary.Generic && fn.Summary.GenericArity == 0 {
		return fmt.Errorf(
			"plir verifier: %s generic function requires positive generic arity",
			fn.Name,
		)
	}
	if !fn.Summary.Generic && fn.Summary.GenericArity != 0 {
		return fmt.Errorf(
			"plir verifier: %s non-generic function requires generic arity 0",
			fn.Name,
		)
	}
	return nil
}

func verifyProofTerms(
	fn Function,
	guards map[string]ProofGuard,
) (map[string]ProofTerm, error) {
	terms := map[string]ProofTerm{}
	for _, term := range fn.ProofTerms {
		if strings.TrimSpace(term.ID) == "" {
			return nil, fmt.Errorf(
				"plir verifier: %s has typed proof term with empty id",
				fn.Name,
			)
		}
		if _, exists := terms[term.ID]; exists {
			return nil, fmt.Errorf(
				"plir verifier: %s duplicate typed proof term %q",
				fn.Name,
				term.ID,
			)
		}
		if _, ok := guards[term.ID]; !ok {
			return nil, fmt.Errorf(
				"plir verifier: %s typed proof term %q references unknown proof guard",
				fn.Name,
				term.ID,
			)
		}
		switch term.Kind {
		case "bounds_check":
			if strings.TrimSpace(term.SubjectBaseID) == "" {
				return nil, fmt.Errorf(
					"plir verifier: %s typed proof term %q requires subject base",
					fn.Name,
					term.ID,
				)
			}
			if strings.TrimSpace(term.IndexValueID) == "" {
				return nil, fmt.Errorf(
					"plir verifier: %s typed proof term %q requires index value",
					fn.Name,
					term.ID,
				)
			}
			if strings.TrimSpace(term.Operation) == "" {
				return nil, fmt.Errorf(
					"plir verifier: %s typed proof term %q requires operation",
					fn.Name,
					term.ID,
				)
			}
			if strings.TrimSpace(term.Range) == "" {
				return nil, fmt.Errorf(
					"plir verifier: %s typed proof term %q requires range",
					fn.Name,
					term.ID,
				)
			}
		default:
			return nil, fmt.Errorf(
				"plir verifier: %s typed proof term %q has unknown kind %q",
				fn.Name,
				term.ID,
				term.Kind,
			)
		}
		if term.Epoch > 0 && strings.TrimSpace(term.IslandID) == "" {
			return nil, fmt.Errorf(
				"plir verifier: %s typed proof term %q epoch requires island_id",
				fn.Name,
				term.ID,
			)
		}
		if strings.TrimSpace(term.IslandID) != "" &&
			(term.Epoch <= 0 || strings.TrimSpace(term.BaseID) == "") {
			return nil, fmt.Errorf(
				"plir verifier: %s typed proof term %q island proof requires positive epoch and base_id",
				fn.Name,
				term.ID,
			)
		}
		terms[term.ID] = term
	}
	return terms, nil
}

func typedProofTermMatchesIndexFact(term ProofTerm, facts []Fact) bool {
	for _, fact := range facts {
		if fact.ValueID != term.IndexValueID {
			continue
		}
		if fact.Range != term.Range {
			continue
		}
		if rangeSubjectBase(fact.Range) != term.SubjectBaseID {
			continue
		}
		return true
	}
	return false
}

func rangeSubjectBase(rangeText string) string {
	text := strings.TrimSpace(rangeText)
	if parts := strings.Split(text, ".."); len(parts) == 2 {
		return baseFromRangeUpper(parts[1])
	}
	if comma := strings.LastIndex(text, ","); comma >= 0 {
		upper := strings.TrimRight(strings.TrimSpace(text[comma+1:]), ")] ")
		return baseFromRangeUpper(upper)
	}
	return ""
}

func baseFromRangeUpper(upper string) string {
	upper = strings.TrimSpace(upper)
	if minus := strings.Index(upper, " - "); minus >= 0 {
		upper = strings.TrimSpace(upper[:minus])
	}
	upper = strings.TrimSuffix(upper, ".len")
	return strings.TrimSpace(upper)
}

func VerifyFunctionSummaryCompleteness(fn Function) error {
	values := map[string]Value{}
	for _, value := range fn.Values {
		if value.ID == "" {
			continue
		}
		values[value.ID] = value
	}
	return verifyFunctionSummaryCompleteness(fn, values)
}

// verifyCFG is verifyCFGPositions for a caller that reads the blocks and the
// operations themselves: it copies every one of them into the maps it returns.
func verifyCFG(fn Function) (map[string]BasicBlock, map[string]Operation, error) {
	if _, _, err := verifyCFGPositions(fn); err != nil {
		return nil, nil, err
	}
	blocks := make(map[string]BasicBlock, len(fn.Blocks))
	for _, block := range fn.Blocks {
		blocks[block.ID] = block
	}
	ops := make(map[string]Operation, len(fn.Ops))
	for _, op := range fn.Ops {
		ops[op.ID] = op
	}
	return blocks, ops, nil
}

// verifyCFGPositions checks that the blocks and operations of fn form one
// control-flow graph, and returns where each block ID is in fn.Blocks and each
// operation ID in fn.Ops. It copies neither a block nor an operation: every
// function of every program goes through it each time the program is
// verified.
func verifyCFGPositions(fn Function) (blocks, ops map[string]int, err error) {
	blocks = make(map[string]int, len(fn.Blocks))
	for position := range fn.Blocks {
		block := &fn.Blocks[position]
		if block.ID == "" {
			return nil, nil, fmt.Errorf(
				"plir verifier: %s has block with empty id",
				fn.Name,
			)
		}
		if _, exists := blocks[block.ID]; exists {
			return nil, nil, fmt.Errorf(
				"plir verifier: %s duplicate block %q",
				fn.Name,
				block.ID,
			)
		}
		blocks[block.ID] = position
	}
	ops = make(map[string]int, len(fn.Ops))
	for position := range fn.Ops {
		op := &fn.Ops[position]
		if op.ID == "" {
			return nil, nil, fmt.Errorf(
				"plir verifier: %s has operation with empty id",
				fn.Name,
			)
		}
		if _, exists := ops[op.ID]; exists {
			return nil, nil, fmt.Errorf(
				"plir verifier: %s duplicate operation %q",
				fn.Name,
				op.ID,
			)
		}
		if op.Block != "" {
			if _, ok := blocks[op.Block]; !ok {
				return nil, nil, fmt.Errorf(
					"plir verifier: %s operation %q references unknown block %q",
					fn.Name,
					op.ID,
					op.Block,
				)
			}
		}
		ops[op.ID] = position
	}
	// For each operation, by its position: one more than the position of the
	// block that lists it, and zero while no block does.
	opOwner := make([]int, len(fn.Ops))
	for position := range fn.Blocks {
		block := &fn.Blocks[position]
		for _, pred := range block.Preds {
			if _, ok := blocks[pred]; !ok {
				return nil, nil, fmt.Errorf(
					"plir verifier: %s block %q references unknown predecessor %q",
					fn.Name,
					block.ID,
					pred,
				)
			}
		}
		for _, succ := range block.Succs {
			if _, ok := blocks[succ]; !ok {
				return nil, nil, fmt.Errorf(
					"plir verifier: %s block %q references unknown successor %q",
					fn.Name,
					block.ID,
					succ,
				)
			}
		}
		for _, opID := range block.Ops {
			opPosition, ok := ops[opID]
			if !ok {
				return nil, nil, fmt.Errorf(
					"plir verifier: %s block %q references unknown operation %q",
					fn.Name,
					block.ID,
					opID,
				)
			}
			op := &fn.Ops[opPosition]
			if op.Block != "" && op.Block != block.ID {
				return nil, nil, fmt.Errorf(
					"plir verifier: %s block %q contains operation %q assigned to block %q",
					fn.Name,
					block.ID,
					opID,
					op.Block,
				)
			}
			// An operation is a member of exactly one block. Two blocks
			// listing the same operation would let a path-sensitive proof read
			// the same effect as happening on two different paths.
			if owner := opOwner[opPosition]; owner != 0 {
				return nil, nil, fmt.Errorf(
					"plir verifier: %s operation %q is listed by blocks %q and %q",
					fn.Name,
					opID,
					fn.Blocks[owner-1].ID,
					block.ID,
				)
			}
			opOwner[opPosition] = position + 1
		}
	}
	if err := verifyCFGStructure(fn, blocks); err != nil {
		return nil, nil, err
	}
	return blocks, ops, nil
}

// verifyCFGStructure checks the properties every path-sensitive PLIR proof
// reads off the CFG without re-deriving them: that the edge relation agrees
// with itself, that the function has one entry, and that no reachable block
// hides in a disconnected region.
//
// blocks holds the position in fn.Blocks of every block ID, and every
// predecessor and successor is one of those IDs: verifyCFGPositions has
// checked both.
func verifyCFGStructure(fn Function, blocks map[string]int) error {
	if len(fn.Blocks) == 0 {
		return nil
	}
	for position := range fn.Blocks {
		block := &fn.Blocks[position]
		for _, succ := range block.Succs {
			if !containsString(fn.Blocks[blocks[succ]].Preds, block.ID) {
				return fmt.Errorf(
					("plir verifier: %s block %q lists successor %q that does not " +
						"list it as a predecessor"),
					fn.Name,
					block.ID,
					succ,
				)
			}
		}
		for _, pred := range block.Preds {
			if !containsString(fn.Blocks[blocks[pred]].Succs, block.ID) {
				return fmt.Errorf(
					("plir verifier: %s block %q lists predecessor %q that does not " +
						"list it as a successor"),
					fn.Name,
					block.ID,
					pred,
				)
			}
		}
	}
	entry := -1
	for position := range fn.Blocks {
		if !fn.Blocks[position].Entry {
			continue
		}
		if entry >= 0 {
			return fmt.Errorf(
				"plir verifier: %s has entry blocks %q and %q, want exactly one",
				fn.Name,
				fn.Blocks[entry].ID,
				fn.Blocks[position].ID,
			)
		}
		entry = position
	}
	if entry < 0 {
		return fmt.Errorf("plir verifier: %s has no entry block", fn.Name)
	}
	if preds := fn.Blocks[entry].Preds; len(preds) != 0 {
		return fmt.Errorf(
			"plir verifier: %s entry block %q has predecessor %q",
			fn.Name,
			fn.Blocks[entry].ID,
			preds[0],
		)
	}
	// reached marks, by position, the blocks the entry reaches, and then also
	// the blocks a dead continuation reaches. pending is the worklist of both
	// walks.
	reached := make([]bool, len(fn.Blocks))
	pending := make([]int, 0, len(fn.Blocks))
	reached[entry] = true
	pending = reachCFGBlocks(fn, blocks, reached, append(pending, entry))
	// Blocks the entry cannot reach are admitted only as dead continuations.
	// The builder materializes a join block before it walks the branches, so
	// an if whose branches all return leaves that join -- and anything the
	// source wrote after it -- with no path from entry. Such a region always
	// starts at a block with no predecessors. A region that has no such root
	// is instead a cycle disconnected from entry, which no builder path can
	// emit and which pred/succ symmetry alone does not catch.
	for position := range fn.Blocks {
		if !reached[position] && len(fn.Blocks[position].Preds) == 0 {
			reached[position] = true
			pending = append(pending, position)
		}
	}
	reachCFGBlocks(fn, blocks, reached, pending)
	for position := range fn.Blocks {
		if reached[position] {
			continue
		}
		return fmt.Errorf(
			("plir verifier: %s block %q is unreachable from entry block %q and " +
				"from every dead continuation"),
			fn.Name,
			fn.Blocks[position].ID,
			fn.Blocks[entry].ID,
		)
	}
	return nil
}

// reachCFGBlocks marks every block that the pending blocks reach through
// successors and that is not marked yet. The pending blocks are marked by the
// caller. It returns the emptied worklist.
func reachCFGBlocks(fn Function, blocks map[string]int, reached []bool, pending []int) []int {
	for len(pending) != 0 {
		position := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		for _, succ := range fn.Blocks[position].Succs {
			next := blocks[succ]
			if reached[next] {
				continue
			}
			reached[next] = true
			pending = append(pending, next)
		}
	}
	return pending
}

// blocks and ops are the positions verifyCFGPositions returns; only the IDs
// they know are read.
func verifyProofWiring(
	fn Function,
	blocks map[string]int,
	ops map[string]int,
) (map[string]ProofGuard, error) {
	guards := map[string]ProofGuard{}
	for _, guard := range fn.ProofGuards {
		if guard.ID == "" {
			return nil, fmt.Errorf(
				"plir verifier: %s has proof guard with empty id",
				fn.Name,
			)
		}
		if _, exists := guards[guard.ID]; exists {
			return nil, fmt.Errorf(
				"plir verifier: %s duplicate proof id %q",
				fn.Name,
				guard.ID,
			)
		}
		if guard.Block == "" {
			return nil, fmt.Errorf(
				"plir verifier: %s proof guard %q missing block",
				fn.Name,
				guard.ID,
			)
		}
		if _, ok := blocks[guard.Block]; !ok {
			return nil, fmt.Errorf(
				"plir verifier: %s proof guard %q references unknown block %q",
				fn.Name,
				guard.ID,
				guard.Block,
			)
		}
		if guard.OpID != "" {
			if _, ok := ops[guard.OpID]; !ok {
				return nil, fmt.Errorf(
					"plir verifier: %s proof guard %q references unknown operation %q",
					fn.Name,
					guard.ID,
					guard.OpID,
				)
			}
		}
		guards[guard.ID] = guard
	}
	var dominators dominatorMatrix
	if len(fn.ProofUses) != 0 {
		dominators = computeDominatorMatrix(fn)
	}
	for _, use := range fn.ProofUses {
		guard, ok := guards[use.ProofID]
		if !ok {
			return nil, fmt.Errorf(
				"plir verifier: %s proof use references unknown proof id %q",
				fn.Name,
				use.ProofID,
			)
		}
		if use.Block == "" {
			return nil, fmt.Errorf(
				"plir verifier: %s proof use %q missing block",
				fn.Name,
				use.ProofID,
			)
		}
		if _, ok := blocks[use.Block]; !ok {
			return nil, fmt.Errorf(
				"plir verifier: %s proof use %q references unknown block %q",
				fn.Name,
				use.ProofID,
				use.Block,
			)
		}
		if use.OpID != "" {
			at, ok := ops[use.OpID]
			if !ok {
				return nil, fmt.Errorf(
					"plir verifier: %s proof use %q references unknown operation %q",
					fn.Name,
					use.ProofID,
					use.OpID,
				)
			}
			if use.UseKind == "bounds_check" {
				operation := &fn.Ops[at]
				// ForSlice represents its guard and the body load as one operation.
				edgeUse := operation.Kind == OpForSlice && guard.OpID == use.OpID &&
					guard.Block == use.Block && dominators.dominates(operation.Block, use.Block)
				if operation.Block != "" && operation.Block != use.Block && !edgeUse {
					return nil, fmt.Errorf("plir verifier: %s proof use %q is in the wrong block",
						fn.Name, use.ProofID)
				}
				if guardAt, ok := ops[guard.OpID]; ok && fn.Ops[guardAt].Block == use.Block && guardAt > at {
					return nil, fmt.Errorf("plir verifier: %s proof use %q precedes its guard",
						fn.Name, use.ProofID)
				}
			}
		}
		if !dominators.dominates(guard.Block, use.Block) {
			return nil, fmt.Errorf(
				"plir verifier: %s proof id %q guard block %q does not dominate use block %q",
				fn.Name,
				use.ProofID,
				guard.Block,
				use.Block,
			)
		}
	}
	return guards, nil
}

func verifyFunctionFactConsistency(fn Function, values map[string]Value) error {
	provenanceKnown := map[string]string{}
	provenanceUnknown := map[string]string{}
	noEscape := map[string]string{}
	regionAlive := map[string]string{}
	owned := map[string]string{}
	moved := map[string]string{}
	borrowed := map[string]Fact{}
	noAlias := map[string]Fact{}
	for _, fact := range fn.Facts {
		value, hasValue := values[fact.ValueID]
		switch fact.Kind {
		case FactOwned:
			owned[fact.ValueID] = fact.ID
			if hasValue && value.Borrow != BorrowNone {
				return fmt.Errorf(
					"plir verifier: %s fact %q owned contradicts borrowed value %q",
					fn.Name,
					fact.ID,
					fact.ValueID,
				)
			}
		case FactBorrowedImm, FactBorrowedMut:
			borrowed[fact.ValueID] = fact
			if previous := moved[fact.ValueID]; previous != "" {
				return fmt.Errorf(
					"plir verifier: %s fact %q %s contradicts moved fact %q for %q",
					fn.Name,
					fact.ID,
					fact.Kind.String(),
					previous,
					fact.ValueID,
				)
			}
			if hasValue && value.Borrow == BorrowNone {
				return fmt.Errorf(
					"plir verifier: %s fact %q %s contradicts non-borrowed value %q",
					fn.Name,
					fact.ID,
					fact.Kind.String(),
					fact.ValueID,
				)
			}
		case FactNoEscape:
			noEscape[fact.ValueID] = fact.ID
			if previous := moved[fact.ValueID]; previous != "" {
				return fmt.Errorf(
					"plir verifier: %s fact %q no_escape contradicts moved fact %q for %q",
					fn.Name,
					fact.ID,
					previous,
					fact.ValueID,
				)
			}
			if hasValue && value.Escape != "" && value.Escape != EscapeNoEscape {
				return fmt.Errorf(
					"plir verifier: %s fact %q no_escape contradicts escaping value %q",
					fn.Name,
					fact.ID,
					fact.ValueID,
				)
			}
		case FactMoved:
			moved[fact.ValueID] = fact.ID
			if previous := borrowed[fact.ValueID]; previous.ID != "" {
				return fmt.Errorf(
					"plir verifier: %s fact %q moved contradicts %s fact %q for %q",
					fn.Name,
					fact.ID,
					previous.Kind.String(),
					previous.ID,
					fact.ValueID,
				)
			}
			if previous := noEscape[fact.ValueID]; previous != "" {
				return fmt.Errorf(
					"plir verifier: %s fact %q moved contradicts no_escape fact %q for %q",
					fn.Name,
					fact.ID,
					previous,
					fact.ValueID,
				)
			}
		case FactRegionAlive:
			regionAlive[fact.ValueID] = fact.ID
		case FactNoAlias:
			noAlias[fact.ValueID] = fact
		case FactNoHeapAllocation:
			if hasValue && (value.Kind == ValueAllocIntent || value.Alloc != nil) {
				return fmt.Errorf(
					"plir verifier: %s fact %q no_heap_allocation contradicts allocation intent %q",
					fn.Name,
					fact.ID,
					fact.ValueID,
				)
			}
		case FactProvenanceKnown:
			if previous := provenanceUnknown[fact.ValueID]; previous != "" {
				return fmt.Errorf(
					"plir verifier: %s fact %q provenance_known contradicts provenance_unknown fact %q for %q",
					fn.Name,
					fact.ID,
					previous,
					fact.ValueID,
				)
			}
			provenanceKnown[fact.ValueID] = fact.ID
		case FactProvenanceUnknown:
			if previous := provenanceKnown[fact.ValueID]; previous != "" {
				return fmt.Errorf(
					"plir verifier: %s fact %q provenance_known contradicts provenance_unknown fact %q for %q",
					fn.Name,
					previous,
					fact.ID,
					fact.ValueID,
				)
			}
			provenanceUnknown[fact.ValueID] = fact.ID
		}
	}
	for valueID, fact := range noAlias {
		if borrowed[valueID].Kind != FactBorrowedMut {
			return fmt.Errorf(
				"plir verifier: %s fact %q no_alias requires borrowed_mut fact for %q",
				fn.Name,
				fact.ID,
				valueID,
			)
		}
		if regionAlive[valueID] == "" {
			return fmt.Errorf(
				"plir verifier: %s fact %q no_alias requires region_alive fact for %q",
				fn.Name,
				fact.ID,
				valueID,
			)
		}
		if provenanceKnown[valueID] == "" {
			return fmt.Errorf(
				"plir verifier: %s fact %q no_alias requires provenance_known fact for %q",
				fn.Name,
				fact.ID,
				valueID,
			)
		}
	}
	for valueID, fact := range borrowed {
		if value := values[valueID]; value.Kind != ValueParam {
			if noEscape[valueID] == "" {
				return fmt.Errorf(
					"plir verifier: %s fact %q %s requires no_escape fact for %q",
					fn.Name,
					fact.ID,
					fact.Kind.String(),
					valueID,
				)
			}
		}
	}
	for _, value := range values {
		if value.Kind != ValueAllocIntent || value.Alloc == nil ||
			!isCopyAllocBuiltin(value.Alloc.Builtin) {
			continue
		}
		if owned[value.ID] == "" {
			return fmt.Errorf(
				"plir verifier: %s copy allocation intent requires owned fact for %q",
				fn.Name,
				value.ID,
			)
		}
	}
	return nil
}

func isCopyAllocBuiltin(name string) bool {
	return name == "core.string_copy" ||
		(strings.HasPrefix(name, "core.slice_copy_") && !strings.HasPrefix(name, "core.slice_copy_into_"))
}

func verifyFunctionSummaryCompleteness(fn Function, values map[string]Value) error {
	if err := verifyInoutSliceOwnerSummary(fn); err != nil {
		return err
	}
	if err := verifyReturnOwnerSummary(fn); err != nil {
		return err
	}
	moduleBoundary := strings.TrimSpace(fn.Module) != "" ||
		(fn.Summary != nil && fn.Summary.Public)
	if !moduleBoundary {
		return nil
	}
	if fn.Summary == nil {
		if functionHasSummaryObligation(fn, values) {
			return fmt.Errorf(
				("plir verifier: %s summary completeness: module-boundary memory-" +
					"bearing function requires FunctionSummary"),
				fn.Name,
			)
		}
		return nil
	}
	if err := verifySummaryParameterMetadata(fn, values); err != nil {
		return err
	}
	if fn.ReleaseUnsupported != nil {
		// Quarantined functions intentionally expose no release binding or
		// transfer use. Their authenticated marker makes the path unlowerable,
		// so normal-path return ownership cannot be reconstructed from PLIR.
		return nil
	}
	if err := verifySummaryReturnMetadata(fn, values); err != nil {
		return err
	}
	return nil
}

func verifyReturnOwnerSummary(fn Function) error {
	if fn.Summary == nil || len(fn.Summary.ReturnOwnerSummary) == 0 {
		return nil
	}
	paramCount := len(fn.Summary.ParamTypes)
	paths := make([]string, 0, len(fn.Summary.ReturnOwnerSummary))
	for path := range fn.Summary.ReturnOwnerSummary {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	for _, path := range paths {
		if err := verifyOwnerSummaryPath(fn.Name, "return_owner_summary", path); err != nil {
			return err
		}
		seen := map[ResourceProvenance]struct{}{}
		for _, provenance := range fn.Summary.ReturnOwnerSummary[path] {
			if provenance.ParamIndex < 0 || provenance.ParamIndex >= paramCount {
				return fmt.Errorf(
					("plir verifier: %s return_owner_summary[%q] has invalid " +
						"source parameter %d"),
					fn.Name,
					path,
					provenance.ParamIndex,
				)
			}
			if err := verifyOwnerSummaryPath(
				fn.Name,
				"return_owner_summary",
				provenance.ParamPath,
			); err != nil {
				return err
			}
			if _, duplicate := seen[provenance]; duplicate {
				return fmt.Errorf(
					("plir verifier: %s return_owner_summary[%q] contains " +
						"duplicate provenance %#v"),
					fn.Name,
					path,
					provenance,
				)
			}
			seen[provenance] = struct{}{}
		}
	}
	return nil
}
