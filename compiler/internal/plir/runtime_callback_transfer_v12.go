package plir

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"

	"tetra_language/compiler/internal/callabi"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

const RuntimeCallbackTransferSchemaV12 = "tetra.plir.runtime-callback-transfer.v12"

// RuntimeCallbackTransferProofV12 binds one indirect callback consume to the
// caller's authenticated callable contract and exact aggregate release leaf.
// Target-set authentication remains a lowering obligation.
type RuntimeCallbackTransferProofV12 struct {
	Schema                 string `json:"schema"`
	FunctionID             string `json:"function_id"`
	FunctionContractDigest string `json:"function_contract_digest"`
	OperationID            string `json:"operation_id"`
	OperationSource        string `json:"operation_source"`
	CallableParamIndex     int    `json:"callable_param_index"`
	CallableName           string `json:"callable_name"`
	CallableContractDigest string `json:"callable_contract_digest"`
	SourceParamIndex       int    `json:"source_param_index"`
	SourceName             string `json:"source_name"`
	SourceType             string `json:"source_type"`
	RootDescriptorID       string `json:"root_descriptor_id"`
	LeafPath               string `json:"leaf_path"`
	LeafType               string `json:"leaf_type"`
	LeafDescriptorID       string `json:"leaf_descriptor_id"`
	BindingID              string `json:"binding_id"`
	BindingDigest          string `json:"binding_digest"`
	BindingValueID         string `json:"binding_value_id"`
	ProofDigest            string `json:"proof_digest"`
}

func runtimeCallbackTransferProofDigestV12(
	proof RuntimeCallbackTransferProofV12,
) (string, error) {
	proof.ProofDigest = ""
	data, err := json.Marshal(proof)
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256(data)
	return "runtime-callback-transfer:sha256:" + hex.EncodeToString(digest[:]), nil
}

func runtimeCallbackCallableDigestV12(
	params []string,
	ownership []string,
	result string,
	resultOwnership string,
	throws string,
	effects []string,
) (string, error) {
	return callabi.DeriveCallableTypeContractDigestV3(
		callabi.CallableTypeContractRequestV3{
			ParamTypes:      params,
			ParamOwnership:  ownership,
			ReturnType:      result,
			ReturnOwnership: resultOwnership,
			ThrowsType:      throws,
			Effects:         effects,
		},
	)
}

func (b *builder) attachRuntimeCallbackTransferV12(
	opIndex int,
	call *frontend.CallExpr,
) bool {
	if b == nil || call == nil || b.releaseErr != nil ||
		opIndex < 0 || opIndex >= len(b.ops) {
		return false
	}
	sig, found := b.funcs[b.fn.Name]
	if !found || len(call.Args) != 1 {
		return false
	}
	source, direct := call.Args[0].(*frontend.IdentExpr)
	if !direct {
		return false
	}
	fact, exact := semantics.RuntimeCallbackConsumeTransferV12(
		sig,
		call.Name,
		source.Name,
		b.types,
	)
	if !exact {
		return false
	}
	fail := func(reason string) bool {
		b.setReleaseError(
			"plir: function %s runtime callback transfer: %s",
			b.fn.Name,
			reason,
		)
		return true
	}
	if !b.fn.ExplicitMemoryRuntimeV2 || !b.fn.CanonicalAggregateReleaseV1 ||
		b.fn.Decl == nil || len(b.fn.Decl.Params) != 2 ||
		fact.CallableParamIndex < 0 || fact.CallableParamIndex >= len(b.fn.Decl.Params) ||
		fact.SourceParamIndex < 0 || fact.SourceParamIndex >= len(b.fn.Decl.Params) ||
		b.fn.Decl.Params[fact.CallableParamIndex].Name != call.Name ||
		b.fn.Decl.Params[fact.SourceParamIndex].Name != source.Name {
		return fail("checked parameter identity changed")
	}
	op := &b.ops[opIndex]
	if op.Kind != OpCall || op.CallDispatch != CallDispatchIndirect ||
		op.CallTarget != "" || op.Note != call.Name || len(op.Inputs) != 1 ||
		op.Inputs[0] != source.Name || len(op.ReleaseUses) != 0 {
		return fail("indirect call identity changed")
	}
	callable, found := b.fn.Locals[call.Name]
	if !found || !callable.FunctionTypeValue || callable.Mutable ||
		callable.FunctionValue != "" ||
		(callable.FunctionParamName != "" && callable.FunctionParamName != call.Name) ||
		callable.GenericFunctionValue || callable.FunctionHandleValue ||
		callable.FunctionEnumPayload || len(callable.FunctionCaptures) != 0 ||
		len(callable.FunctionEscapeCaptures) != 0 ||
		callable.FunctionTouchesMutableGlobals {
		return fail(fmt.Sprintf(
			("callable parameter is not unowned (symbol=%q parameter=%q mutable=%t " +
				"generic=%t handle=%t enum=%t captures=%d escape_captures=%d globals=%t)"),
			callable.FunctionValue,
			callable.FunctionParamName,
			callable.Mutable,
			callable.GenericFunctionValue,
			callable.FunctionHandleValue,
			callable.FunctionEnumPayload,
			len(callable.FunctionCaptures),
			len(callable.FunctionEscapeCaptures),
			callable.FunctionTouchesMutableGlobals,
		))
	}
	callableDigest, err := runtimeCallbackCallableDigestV12(
		callable.FunctionParamTypes,
		callable.FunctionParamOwnership,
		callable.FunctionReturnType,
		callable.FunctionReturnOwnership,
		callable.FunctionThrowsType,
		callable.FunctionEffects,
	)
	if err != nil {
		return fail("callable contract digest failed")
	}
	claims := b.aggregateParamReleaseClaimsV1(
		source.Name,
		fact.SourceType,
		fact.RootDescriptorID,
	)
	if b.releaseErr != nil {
		return true
	}
	if len(claims) != 1 || claims[0].path != source.Name+"."+fact.LeafPath ||
		claims[0].typeName != fact.LeafType ||
		claims[0].suffix != ":"+fact.LeafPath {
		return fail("aggregate leaf claim changed")
	}
	leafDescriptorID, err := semantics.OwnedAllocationDescriptorIDV1(fact.LeafType)
	if err != nil || claims[0].descriptorID != leafDescriptorID ||
		b.releaseDescriptorLeafIDV1(fact.RootDescriptorID, fact.LeafPath) != leafDescriptorID {
		return fail("aggregate leaf descriptor changed")
	}
	binding, live := b.releaseBindingForValue(claims[0].path)
	wantBindingID := fmt.Sprintf(
		"binding:%s:param:%d:%s",
		b.fn.Name,
		fact.SourceParamIndex,
		fact.LeafPath,
	)
	wantValueID := valueID(ValueParam, claims[0].path)
	if !live || binding.ID != wantBindingID || binding.FunctionID != b.fn.Name ||
		binding.ValueID != wantValueID ||
		binding.BirthID != "entry:param:"+claims[0].path ||
		binding.TypeName != fact.LeafType ||
		binding.DescriptorID != leafDescriptorID || binding.Digest == "" {
		return fail("source release binding changed")
	}
	use, live := b.terminalReleaseUseForValue(
		claims[0].path,
		ReleaseUseConsume,
		leafDescriptorID,
	)
	if !live {
		return fail("source release binding is not live")
	}
	b.carryConsumedAggregateFieldV1(
		opIndex,
		source.Name,
		claims[0].path,
		"",
		use,
	)
	op.ReleaseUses = append(op.ReleaseUses, use)
	proof := RuntimeCallbackTransferProofV12{
		Schema:                 RuntimeCallbackTransferSchemaV12,
		FunctionID:             b.fn.Name,
		FunctionContractDigest: sigContractDigestV12(b.fn.Name, sig),
		OperationID:            op.ID,
		OperationSource:        op.Source,
		CallableParamIndex:     fact.CallableParamIndex,
		CallableName:           call.Name,
		CallableContractDigest: callableDigest,
		SourceParamIndex:       fact.SourceParamIndex,
		SourceName:             source.Name,
		SourceType:             fact.SourceType,
		RootDescriptorID:       fact.RootDescriptorID,
		LeafPath:               fact.LeafPath,
		LeafType:               fact.LeafType,
		LeafDescriptorID:       leafDescriptorID,
		BindingID:              binding.ID,
		BindingDigest:          binding.Digest,
		BindingValueID:         binding.ValueID,
	}
	if proof.FunctionContractDigest == "" {
		return fail("function contract digest failed")
	}
	proof.ProofDigest, err = runtimeCallbackTransferProofDigestV12(proof)
	if err != nil {
		return fail("proof digest failed")
	}
	op.RuntimeCallbackTransferV12 = &proof
	return true
}

func (p *cleanupPlanBuilder) markRuntimeCallbackTransferV12(
	op Operation,
	use ReleaseUseV1,
	binding ReleaseBindingV1,
	state *cleanupPlanState,
) bool {
	if p == nil || p.builder == nil || state == nil ||
		!p.builder.fn.ExplicitMemoryRuntimeV2 ||
		!p.builder.fn.CanonicalAggregateReleaseV1 ||
		op.Kind != OpCall || op.CallDispatch != CallDispatchIndirect ||
		op.CallTarget != "" || use.Role != ReleaseUseConsume {
		return false
	}
	proof := op.RuntimeCallbackTransferV12
	if proof == nil || proof.Schema != RuntimeCallbackTransferSchemaV12 ||
		proof.FunctionID != p.builder.fn.Name || proof.OperationID != op.ID ||
		proof.OperationSource != op.Source || proof.BindingID != use.BindingID ||
		proof.BindingID != binding.ID || proof.BindingDigest != binding.Digest ||
		proof.BindingValueID != binding.ValueID ||
		proof.LeafDescriptorID != use.DescriptorID ||
		proof.LeafDescriptorID != binding.DescriptorID ||
		proof.BindingValueID != valueID(
			ValueParam,
			proof.SourceName+"."+proof.LeafPath,
		) || !releaseOperationValuesContain(binding.ValueID, op.Inputs) {
		return false
	}
	_, owner, found := strings.Cut(binding.ValueID, ":")
	if !found || owner == "" {
		return false
	}
	p.markTransferred(owner, state)
	return true
}

func sigContractDigestV12(name string, sig semantics.FuncSig) string {
	contract, err := semantics.ProjectFunctionContractV1(name, sig)
	if err != nil {
		return ""
	}
	return contract.Digest
}

func verifyRuntimeCallbackTransfersV12(
	fn Function,
	descriptors map[string]releasecontract.ReleaseDescriptorV1,
) error {
	for position := range fn.Ops {
		// An operation with no callback proof is read in place; only one that
		// carries a proof is copied for the checks below.
		op := &fn.Ops[position]
		if op.RuntimeCallbackTransferV12 == nil {
			if op.Kind == OpCall && op.CallDispatch == CallDispatchIndirect &&
				hasReleaseUseRoleV12(op.ReleaseUses, ReleaseUseConsume) {
				return fmt.Errorf(
					"plir verifier: %s indirect consume %q lacks runtime callback proof",
					fn.Name,
					op.ID,
				)
			}
			continue
		}
		if err := verifyRuntimeCallbackTransferV12(fn, *op, descriptors); err != nil {
			return err
		}
	}
	return nil
}

func hasReleaseUseRoleV12(uses []ReleaseUseV1, role ReleaseUseRole) bool {
	for _, use := range uses {
		if use.Role == role {
			return true
		}
	}
	return false
}

func verifyRuntimeCallbackTransferV12(
	fn Function,
	op Operation,
	descriptors map[string]releasecontract.ReleaseDescriptorV1,
) error {
	bad := func(reason string) error {
		return fmt.Errorf(
			"plir verifier: %s runtime callback transfer %q %s",
			fn.Name,
			op.ID,
			reason,
		)
	}
	proof := op.RuntimeCallbackTransferV12
	if proof == nil {
		return bad("is missing")
	}
	if proof.Schema != RuntimeCallbackTransferSchemaV12 ||
		proof.FunctionID != fn.Name || proof.OperationID != op.ID ||
		proof.OperationSource != op.Source || proof.ProofDigest == "" {
		return bad("has invalid identity")
	}
	wantDigest, err := runtimeCallbackTransferProofDigestV12(*proof)
	if err != nil || proof.ProofDigest != wantDigest {
		return bad("has invalid digest")
	}
	if !fn.ExplicitMemoryRuntimeV2 || fn.Summary == nil ||
		fn.Summary.SemanticContract == nil ||
		proof.FunctionContractDigest != fn.Summary.ContractDigest {
		return bad("is outside explicit V2 contract")
	}
	contract := fn.Summary.SemanticContract
	if contract.Digest != fn.Summary.ContractDigest || contract.Name != fn.Name ||
		contract.Generic || contract.Async || contract.Throws != nil ||
		contract.TouchesMutableGlobals || len(contract.Effects) != 0 ||
		contract.Result.Type != "i32" || contract.Result.Ownership != "owned" ||
		contract.Result.ReleaseDescriptor != nil ||
		contract.ReleaseLifecycleUnsupported != "" || len(contract.Params) != 2 {
		return bad("has changed function contract")
	}
	if proof.CallableParamIndex < 0 || proof.CallableParamIndex >= len(contract.Params) ||
		proof.SourceParamIndex < 0 || proof.SourceParamIndex >= len(contract.Params) ||
		proof.CallableParamIndex == proof.SourceParamIndex {
		return bad("has invalid parameter indexes")
	}
	callableParam := contract.Params[proof.CallableParamIndex]
	sourceParam := contract.Params[proof.SourceParamIndex]
	if callableParam.Name != proof.CallableName || callableParam.Callable == nil ||
		callableParam.ReleaseDescriptor != nil ||
		callableParam.Ownership != "owned" ||
		sourceParam.Name != proof.SourceName || sourceParam.Type != proof.SourceType ||
		sourceParam.Ownership != "consume" || sourceParam.Callable != nil ||
		sourceParam.ReleaseDescriptor == nil ||
		sourceParam.ReleaseDescriptor.Kind != releasecontract.DescriptorRefConcrete ||
		sourceParam.ReleaseDescriptor.DescriptorID != proof.RootDescriptorID {
		return bad("has changed parameter contract")
	}
	callable := callableParam.Callable
	if len(callable.ParamTypes) != 1 || len(callable.ParamOwnership) != 1 ||
		callable.ParamTypes[0] != proof.SourceType ||
		callable.ParamOwnership[0] != "consume" || callable.ReturnType != "i32" ||
		callable.ReturnOwnership != "owned" || callable.ThrowsType != "" ||
		len(callable.Effects) != 0 {
		return bad("has changed callable contract")
	}
	callableDigest, err := runtimeCallbackCallableDigestV12(
		callable.ParamTypes,
		callable.ParamOwnership,
		callable.ReturnType,
		runtimeCallbackCallABIOwnershipV12(callable.ReturnOwnership),
		callable.ThrowsType,
		callable.Effects,
	)
	if err != nil || callableDigest != proof.CallableContractDigest {
		return bad("has unauthenticated callable contract")
	}
	if proof.SourceName == "" || proof.LeafPath == "" ||
		strings.Contains(proof.LeafPath, ".") || proof.LeafType == "" ||
		proof.BindingID == "" || proof.BindingDigest == "" ||
		proof.BindingValueID == "" {
		return bad("has malformed release identity")
	}
	wantLeafDescriptor, err := semantics.OwnedAllocationDescriptorIDV1(proof.LeafType)
	if err != nil || proof.LeafDescriptorID != wantLeafDescriptor {
		return bad("has changed leaf descriptor")
	}
	if descriptors != nil && !runtimeCallbackDescriptorPathV12(
		proof.RootDescriptorID,
		proof.LeafPath,
		proof.LeafDescriptorID,
		descriptors,
	) {
		return bad("has invalid root-to-leaf descriptor path")
	}
	var binding *ReleaseBindingV1
	for index := range fn.ReleaseBindings {
		candidate := &fn.ReleaseBindings[index]
		if candidate.ID == proof.BindingID {
			if binding != nil {
				return bad("duplicates its source binding")
			}
			binding = candidate
		}
	}
	wantBindingID := fmt.Sprintf(
		"binding:%s:param:%d:%s",
		fn.Name,
		proof.SourceParamIndex,
		proof.LeafPath,
	)
	wantOwnerPath := proof.SourceName + "." + proof.LeafPath
	wantValueID := valueID(ValueParam, wantOwnerPath)
	if binding == nil || binding.ID != wantBindingID ||
		binding.Digest != proof.BindingDigest || binding.ValueID != proof.BindingValueID ||
		binding.ValueID != wantValueID || binding.FunctionID != fn.Name ||
		binding.BirthID != "entry:param:"+wantOwnerPath ||
		binding.TypeName != proof.LeafType ||
		binding.DescriptorID != proof.LeafDescriptorID {
		return bad("has substituted source binding")
	}
	if len(op.ReleaseUses) != 1 || op.ReleaseUses[0].Role != ReleaseUseConsume ||
		op.ReleaseUses[0].BindingID != binding.ID ||
		op.ReleaseUses[0].DescriptorID != binding.DescriptorID ||
		len(op.ReleaseUses[0].GuardIDs) != 0 {
		return bad("has changed consume authority")
	}
	if op.Kind != OpCall || op.CallDispatch != CallDispatchIndirect ||
		op.CallTarget != "" || op.Note != proof.CallableName || op.CallNoUnwind ||
		op.CallContractDigest != "" || op.RequiresMemDomain ||
		op.MemoryCallABIContract != "" || op.RequiresPrivacyContext ||
		op.PrivacyCallABIContract != "" || op.LogicalCallABIDigest != "" ||
		len(op.Inputs) != 2 || op.Inputs[0] != proof.SourceName ||
		op.Inputs[1] != binding.ValueID {
		return bad("has changed indirect operation")
	}
	values := make(map[string]Value, len(fn.Values))
	for _, value := range fn.Values {
		values[value.ID] = value
	}
	ownerValue, ownerFound := values[binding.ValueID]
	if !ownerFound || ownerValue.Kind != ValueParam || ownerValue.Type != proof.LeafType ||
		ownerValue.Provenance.Kind != ProvenanceParam ||
		ownerValue.Provenance.Root != wantOwnerPath {
		return bad("has changed release values")
	}
	return nil
}

func runtimeCallbackCallABIOwnershipV12(ownership string) string {
	if ownership == "owned" {
		return ""
	}
	return ownership
}

func runtimeCallbackDescriptorPathV12(
	rootID string,
	leafPath string,
	leafID string,
	descriptors map[string]releasecontract.ReleaseDescriptorV1,
) bool {
	root, found := descriptors[rootID]
	if !found || root.Action.Kind != releasecontract.ReleaseActionChildren ||
		len(root.Guards) != 0 || len(root.Children) != 1 {
		return false
	}
	child := root.Children[0]
	if child.Path != leafPath || child.DescriptorID != leafID ||
		child.TypeParamIndex != nil || len(child.Guards) != 0 {
		return false
	}
	leaf, found := descriptors[leafID]
	return found && leaf.Action.Kind == releasecontract.ReleaseActionAllocation &&
		leaf.Layout.Kind == releasecontract.ReleaseLayoutAllocation &&
		leaf.OwnershipClass == releasecontract.ReleaseSemanticOwned &&
		len(leaf.Children) == 0 && len(leaf.Guards) == 0
}
