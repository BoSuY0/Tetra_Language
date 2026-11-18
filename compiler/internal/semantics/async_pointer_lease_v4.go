package semantics

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/runtimeabi"
)

// This file owns the unselected D4-P9 pointer suspension lease certificate of
// docs/architecture/async_pointer_borrow_successor_v4.md. It certifies only a
// root that P1 refuses with ASYNCV3P1109, whose single await passes one root
// ptr parameter to a child that returns that pointer, or one checked constant
// core.ptr_add derivation of it, through a direct, generic, optional, or
// one-case enum carrier. No production compiler path calls it.

const (
	AsyncPointerLeaseCertificateSchemaV4 = "tetra.async-pointer-lease-certificate.v4"
	AsyncPointerLeasePredecessorCodeV4   = "ASYNCV3P1109"
	AsyncPointerLeaseInoutPredecessorV4  = "ASYNCV3P1110"

	AsyncPointerLeaseRefusalPredecessorV4       = "ASYNCV4P9001"
	AsyncPointerLeaseRefusalScopeV4             = "ASYNCV4P9002"
	AsyncPointerLeaseRefusalInoutPrerequisiteV4 = "ASYNCV4P9003"
	AsyncPointerLeaseRefusalSourceV4            = "ASYNCV4P9004"
	AsyncPointerLeaseRefusalDerivationV4        = "ASYNCV4P9005"
	AsyncPointerLeaseRefusalBoundsV4            = "ASYNCV4P9006"
	AsyncPointerLeaseRefusalEscapeV4            = "ASYNCV4P9007"
	AsyncPointerLeaseRefusalCapabilityStorageV4 = "ASYNCV4P9008"
	AsyncPointerLeaseRefusalSecondLeaseV4       = "ASYNCV4P9009"
	AsyncPointerLeaseRefusalCarrierV4           = "ASYNCV4P9010"
	AsyncPointerLeaseRefusalParentReleaseV4     = "ASYNCV4P9011"

	AsyncPointerLeaseParentOwnerRuleV4 = "retained_until_terminal_lease_close"
	AsyncPointerLeaseAllocationBindV4  = "allocation_base:u64,usable_bytes:u64," +
		"allocation_token:u64"
	AsyncPointerLeaseIdentityBindV4 = "parent_frame_generation,child_frame_generation," +
		"task_identity"
	AsyncPointerLeaseReleasePlanV4    = "parent_release_after_lease_closed"
	AsyncPointerLeaseResumePairV4     = "REACQUIRE_EXACT_TASK_PAIR_BEFORE_USER_CODE"
	AsyncPointerLeaseCapabilityRuleV4 = "entry_param_rematerialized_per_segment"
	AsyncPointerLeaseUseDeriveV4      = "derive"
	AsyncPointerLeaseUseReadV4        = "read"
	AsyncPointerLeaseUseWriteV4       = "write"
	AsyncPointerLeaseUseWrapperV4     = "wrapper"
	AsyncPointerLeaseUseResultV4      = "result"
	AsyncPointerLeaseUseTerminalV4    = "terminal"
	asyncPointerLeaseConstantLimitV4  = uint64(1) << 32
	asyncPointerLeaseAddressLimitV4   = uint64(1) << 47
)

// AsyncPointerLeaseRefusalV4 is the stable P9 refusal.
type AsyncPointerLeaseRefusalV4 struct {
	Code            string `json:"code"`
	FunctionID      string `json:"function_id"`
	Source          string `json:"source"`
	Subject         string `json:"subject"`
	Reason          string `json:"reason"`
	PredecessorCode string `json:"predecessor_code,omitempty"`
}

func (r *AsyncPointerLeaseRefusalV4) Error() string {
	return fmt.Sprintf("%s: %s async pointer lease v4 for %q refused at %s: %s",
		r.Source, r.Code, r.FunctionID, r.Subject, r.Reason)
}

// AsyncPointerLeaseUseV4 is one checked use of the leased pointer.
type AsyncPointerLeaseUseV4 struct {
	Kind        string `json:"kind"`
	Source      string `json:"source"`
	Name        string `json:"name"`
	AccessStart uint64 `json:"access_start"`
	Width       uint64 `json:"width"`
}

// AsyncPointerLeaseCertificateV4 binds the eight contract facts.
type AsyncPointerLeaseCertificateV4 struct {
	Schema                   string `json:"schema"`
	Status                   string `json:"status"`
	Selection                string `json:"selection"`
	ContractProjectionDigest string `json:"contract_projection_digest"`
	PredecessorCode          string `json:"predecessor_code"`

	// Fact 1: function, body, await, continuation, and frame layout.
	FunctionID               string `json:"function_id"`
	Module                   string `json:"module"`
	SourceBodyDigest         string `json:"source_body_digest"`
	FunctionContractDigest   string `json:"function_contract_digest"`
	AwaitNodeID              string `json:"await_node_id"`
	AwaitSource              string `json:"await_source"`
	ContinuationID           string `json:"continuation_id"`
	ContinuationLayoutDigest string `json:"continuation_layout_digest"`
	Target                   string `json:"target"`
	TargetSourceBodyDigest   string `json:"target_source_body_digest"`
	TargetFunctionContract   string `json:"target_function_contract"`
	TargetThrows             bool   `json:"target_throws"`

	// Fact 2: source parameter and flattened slot.
	SourceParamName  string `json:"source_param_name"`
	SourceParamIndex int    `json:"source_param_index"`
	SourceFlatSlot   int    `json:"source_flat_slot"`
	TargetParamIndex int    `json:"target_param_index"`

	// Fact 3: parent owner and runtime allocation identity.
	ParentOwnerRule   string `json:"parent_owner_rule"`
	AllocationBinding string `json:"allocation_binding"`
	SourceLeafDigest  string `json:"source_leaf_digest"`

	// Fact 4: checked offset and exclusive limit.
	OffsetBytes          uint64 `json:"offset_bytes"`
	LimitOffsetExclusive uint64 `json:"limit_offset_exclusive"`
	RequiredUsableBytes  uint64 `json:"required_usable_bytes"`
	AccessFlags          uint32 `json:"access_flags"`

	// Fact 5: every read, write, derivation, wrapper, result, and terminal use.
	ResultBinding string                   `json:"result_binding"`
	Uses          []AsyncPointerLeaseUseV4 `json:"uses"`

	// Fact 6: frame generations and Task identity.
	IdentityBinding string `json:"identity_binding"`
	ResumePair      string `json:"resume_pair"`
	CapabilityRule  string `json:"capability_rule"`
	CapabilityParam string `json:"capability_param"`

	// Fact 7: release plan.
	ReleasePlan string `json:"release_plan"`

	// Fact 8: outer typed-carrier layout.
	Carrier runtimeabi.AsyncPointerCarrierLayoutV4 `json:"carrier"`

	Digest string `json:"digest"`
}

// BuildAsyncPointerLeaseCertificateV4 certifies one P9 root or refuses it.
func BuildAsyncPointerLeaseCertificateV4(
	checked *CheckedProgram,
	functionID string,
) (AsyncPointerLeaseCertificateV4, *AsyncPointerLeaseRefusalV4) {
	builder := asyncPointerLeaseBuilderV4{checked: checked, functionID: functionID}
	return builder.build()
}

// ValidateAsyncPointerLeaseCertificateV4 checks the header, digest, closed
// bounds rule, and exact replay from the checked program.
func ValidateAsyncPointerLeaseCertificateV4(
	checked *CheckedProgram,
	certificate AsyncPointerLeaseCertificateV4,
) error {
	if err := VerifyAsyncPointerLeaseCertificateIntegrityV4(certificate); err != nil {
		return err
	}
	rebuilt, refusal := BuildAsyncPointerLeaseCertificateV4(checked, certificate.FunctionID)
	if refusal != nil {
		return fmt.Errorf("async pointer lease v4: replay refused: %w", refusal)
	}
	if !reflect.DeepEqual(rebuilt, certificate) {
		return errors.New("async pointer lease v4: certificate differs from exact replay")
	}
	return nil
}

// VerifyAsyncPointerLeaseCertificateIntegrityV4 checks the header, recomputes
// the certificate digest, and checks the closed bounds rule without a checked
// program. It is not admission authority: only the exact replay of
// ValidateAsyncPointerLeaseCertificateV4 binds a certificate to source.
func VerifyAsyncPointerLeaseCertificateIntegrityV4(
	certificate AsyncPointerLeaseCertificateV4,
) error {
	switch {
	case certificate.Schema != AsyncPointerLeaseCertificateSchemaV4:
		return errors.New("async pointer lease v4: schema differs")
	case certificate.Status != runtimeabi.AsyncPointerLeaseStatusV4:
		return errors.New("async pointer lease v4: status differs")
	case certificate.Selection != runtimeabi.AsyncPointerLeaseSelectionV4:
		return errors.New("async pointer lease v4: selection differs")
	case certificate.ContractProjectionDigest != runtimeabi.AsyncPointerLeaseProjectionDigestV4():
		return errors.New("async pointer lease v4: contract projection digest differs")
	case certificate.PredecessorCode != AsyncPointerLeasePredecessorCodeV4:
		return errors.New("async pointer lease v4: predecessor code differs")
	}
	digest, err := asyncPointerLeaseCertificateDigestV4(certificate)
	if err != nil {
		return err
	}
	if digest != certificate.Digest {
		return errors.New("async pointer lease v4: certificate digest differs")
	}
	return asyncPointerLeaseClosedRuleV4(certificate)
}

func asyncPointerLeaseClosedRuleV4(certificate AsyncPointerLeaseCertificateV4) error {
	if err := runtimeabi.ValidateAsyncPointerCarrierLayoutV4(certificate.Carrier); err != nil {
		return err
	}
	switch {
	case certificate.OffsetBytes >= certificate.LimitOffsetExclusive:
		return errors.New("async pointer lease v4: offset is not below the limit")
	case certificate.RequiredUsableBytes != certificate.LimitOffsetExclusive:
		return errors.New("async pointer lease v4: required usable bytes differ from the limit")
	case certificate.LimitOffsetExclusive > asyncPointerLeaseAddressLimitV4:
		return errors.New("async pointer lease v4: limit exceeds the address bound")
	case certificate.AccessFlags&runtimeabi.AsyncPointerLeaseFlagResultTransferV4 == 0 ||
		certificate.AccessFlags&^runtimeabi.AsyncPointerLeaseFlagMaskV4 != 0:
		return errors.New("async pointer lease v4: access flags are malformed")
	case certificate.SourceParamIndex < 0 || certificate.SourceFlatSlot < 0 ||
		certificate.TargetParamIndex < 0:
		return errors.New("async pointer lease v4: source indexes are negative")
	}
	flags, limit, accesses := uint32(0), uint64(0), 0
	for _, use := range certificate.Uses {
		if use.Kind != AsyncPointerLeaseUseReadV4 && use.Kind != AsyncPointerLeaseUseWriteV4 {
			continue
		}
		accesses++
		// Checked arithmetic: Width <= limit first, so limit-Width cannot wrap and
		// AccessStart+Width below cannot overflow.
		if use.Width == 0 || use.Width > certificate.LimitOffsetExclusive ||
			use.AccessStart < certificate.OffsetBytes ||
			use.AccessStart > certificate.LimitOffsetExclusive-use.Width {
			return errors.New("async pointer lease v4: access violates the bounds rule")
		}
		limit = max(limit, use.AccessStart+use.Width)
		if use.Kind == AsyncPointerLeaseUseReadV4 {
			flags |= runtimeabi.AsyncPointerLeaseFlagReadV4
		} else {
			flags |= runtimeabi.AsyncPointerLeaseFlagWriteV4
		}
	}
	if accesses == 0 || limit != certificate.LimitOffsetExclusive ||
		flags|runtimeabi.AsyncPointerLeaseFlagResultTransferV4 != certificate.AccessFlags {
		return errors.New("async pointer lease v4: uses do not prove the exact bounds")
	}
	return nil
}

type asyncPointerLeaseBuilderV4 struct {
	checked    *CheckedProgram
	functionID string
	source     string
}

func (b *asyncPointerLeaseBuilderV4) refuse(
	code string,
	subject string,
	reason string,
) *AsyncPointerLeaseRefusalV4 {
	return &AsyncPointerLeaseRefusalV4{
		Code:       code,
		FunctionID: b.functionID,
		Source:     b.source,
		Subject:    subject,
		Reason:     reason,
	}
}

func (b *asyncPointerLeaseBuilderV4) build() (
	AsyncPointerLeaseCertificateV4,
	*AsyncPointerLeaseRefusalV4,
) {
	none := AsyncPointerLeaseCertificateV4{}
	if b.checked == nil {
		return none, b.refuse(AsyncPointerLeaseRefusalPredecessorV4, "checked",
			"checked program is nil")
	}
	if refusal := b.predecessor(); refusal != nil {
		return none, refusal
	}
	fn, ok := asyncNativeCheckedFunctionV3(b.checked, b.functionID)
	if !ok || fn.Decl == nil {
		return none, b.refuse(AsyncPointerLeaseRefusalPredecessorV4, "function",
			"checked named source body is unavailable")
	}
	b.source = frontend.FormatPos(fn.Decl.Pos)
	sig := b.checked.FuncSigs[b.functionID]
	contractDigest, err := FunctionContractDigest(b.functionID, sig)
	if err != nil {
		return none, b.refuse(AsyncPointerLeaseRefusalPredecessorV4, "contract", err.Error())
	}
	collector := asyncNativeSourceCollectorV3{
		checked:          b.checked,
		fn:               fn,
		sig:              sig,
		descriptorByType: asyncNativeDescriptorByTypeV3(b.checked.FuncSigs),
	}
	collector.recordEntryFacts()
	if err := collector.walkStmts(fn.Decl.Body, nil); err != nil {
		return none, b.refuse(AsyncPointerLeaseRefusalPredecessorV4, "collector", err.Error())
	}
	if len(collector.awaits) != 1 {
		return none, b.refuse(AsyncPointerLeaseRefusalSecondLeaseV4, "await",
			fmt.Sprintf("%d suspension points need more than one pointer lease",
				len(collector.awaits)))
	}
	await := collector.awaits[0]
	bodyDigest, err := asyncNativeSourceBodyDigestV3(fn.Decl.Body, collector.nodeKinds)
	if err != nil {
		return none, b.refuse(AsyncPointerLeaseRefusalPredecessorV4, "body", err.Error())
	}

	root := asyncPointerLeaseRootV4{builder: b, sig: sig, target: await.Target}
	if refusal := root.bindParams(); refusal != nil {
		return none, refusal
	}
	if refusal := root.findAwait(fn.Decl.Body); refusal != nil {
		return none, refusal
	}
	if refusal := root.bindTarget(); refusal != nil {
		return none, refusal
	}
	if refusal := root.walk(fn.Decl.Body); refusal != nil {
		return none, refusal
	}
	if refusal := root.bounds(); refusal != nil {
		return none, refusal
	}

	certificate := AsyncPointerLeaseCertificateV4{
		Schema:                   AsyncPointerLeaseCertificateSchemaV4,
		Status:                   runtimeabi.AsyncPointerLeaseStatusV4,
		Selection:                runtimeabi.AsyncPointerLeaseSelectionV4,
		ContractProjectionDigest: runtimeabi.AsyncPointerLeaseProjectionDigestV4(),
		PredecessorCode:          AsyncPointerLeasePredecessorCodeV4,
		FunctionID:               b.functionID,
		Module:                   fn.Module,
		SourceBodyDigest:         bodyDigest,
		FunctionContractDigest:   contractDigest,
		AwaitNodeID:              await.NodeID,
		AwaitSource:              await.Source,
		ContinuationID:           b.functionID + "#resume:" + await.NodeID,
		Target:                   await.Target,
		TargetSourceBodyDigest:   await.TargetSourceBodyDigest,
		TargetFunctionContract:   await.TargetFunctionContract,
		TargetThrows:             root.targetSig.ThrowsType != "",
		SourceParamName:          sig.ParamNames[root.sourceIndex],
		SourceParamIndex:         root.sourceIndex,
		SourceFlatSlot:           root.sourceSlot,
		TargetParamIndex:         root.targetIndex,
		ParentOwnerRule:          AsyncPointerLeaseParentOwnerRuleV4,
		AllocationBinding:        AsyncPointerLeaseAllocationBindV4,
		OffsetBytes:              root.derivation,
		LimitOffsetExclusive:     root.limit,
		RequiredUsableBytes:      root.limit,
		AccessFlags:              root.flags,
		ResultBinding:            root.resultName,
		Uses:                     root.uses,
		IdentityBinding:          AsyncPointerLeaseIdentityBindV4,
		ResumePair:               AsyncPointerLeaseResumePairV4,
		CapabilityRule:           AsyncPointerLeaseCapabilityRuleV4,
		CapabilityParam:          root.capabilityName,
		ReleasePlan:              AsyncPointerLeaseReleasePlanV4,
		Carrier:                  root.carrier,
	}
	certificate.ContinuationLayoutDigest = runtimeabi.AsyncPointerLeaseDigestTextV4(
		"continuation", certificate.ContinuationID, certificate.Carrier.Digest,
		"frame_leaf=AsyncPointerFrameLeafV4_size96_align8",
		"parent_lease=AsyncPointerParentLeaseV4_size192_align8",
	)
	certificate.SourceLeafDigest = runtimeabi.AsyncPointerLeaseDigestTextV4(
		"source_leaf", b.functionID, certificate.SourceParamName,
		fmt.Sprint(certificate.SourceParamIndex), fmt.Sprint(certificate.SourceFlatSlot),
		certificate.Target, certificate.TargetSourceBodyDigest,
		fmt.Sprint(certificate.OffsetBytes), fmt.Sprint(certificate.LimitOffsetExclusive),
	)
	certificate.Digest, err = asyncPointerLeaseCertificateDigestV4(certificate)
	if err != nil {
		return none, b.refuse(AsyncPointerLeaseRefusalPredecessorV4, "digest", err.Error())
	}
	return certificate, nil
}

// predecessor admits only an ASYNCV3P1109 root. Set 18 refuses with P1110 and
// stays a prerequisite until the inout successor also proves relay_sum.
func (b *asyncPointerLeaseBuilderV4) predecessor() *AsyncPointerLeaseRefusalV4 {
	_, err := BuildAsyncNativeAdmissionCertificateV3(b.checked, b.functionID)
	if err == nil {
		return b.refuse(AsyncPointerLeaseRefusalScopeV4, "predecessor",
			"P1 admits the root without a pointer lease")
	}
	var predecessor *AsyncNativeAdmissionRefusalV3
	if !errors.As(err, &predecessor) {
		return b.refuse(AsyncPointerLeaseRefusalPredecessorV4, "predecessor", err.Error())
	}
	b.source = predecessor.Source
	code, reason := AsyncPointerLeaseRefusalPredecessorV4, predecessor.Reason
	switch predecessor.Code {
	case AsyncPointerLeasePredecessorCodeV4:
		return nil
	case AsyncPointerLeaseInoutPredecessorV4:
		code = AsyncPointerLeaseRefusalInoutPrerequisiteV4
		reason = "corpus_prerequisite_only=18: the inout successor must also prove the root"
	case "ASYNCV3P1003", "ASYNCV3P1104":
		code = AsyncPointerLeaseRefusalScopeV4
	}
	refusal := b.refuse(code, "predecessor", reason)
	refusal.PredecessorCode = predecessor.Code
	return refusal
}

type asyncPointerLeaseRootV4 struct {
	builder        *asyncPointerLeaseBuilderV4
	sig            FuncSig
	target         string
	targetSig      FuncSig
	sourceIndex    int
	sourceSlot     int
	targetIndex    int
	capabilityName string
	ptrParams      map[string]int
	capParams      map[string]bool
	awaitLet       *frontend.LetStmt
	awaitCall      *frontend.CallExpr
	resultName     string
	carrier        runtimeabi.AsyncPointerCarrierLayoutV4
	routeCase      string
	derivation     uint64
	pointers       map[string]uint64
	wrapped        string
	uses           []AsyncPointerLeaseUseV4
	limit          uint64
	flags          uint32
}

func (r *asyncPointerLeaseRootV4) refuse(code, subject, reason string) *AsyncPointerLeaseRefusalV4 {
	return r.builder.refuse(code, subject, reason)
}

func (r *asyncPointerLeaseRootV4) bindParams() *AsyncPointerLeaseRefusalV4 {
	r.ptrParams, r.capParams, r.pointers = map[string]int{}, map[string]bool{}, map[string]uint64{}
	r.sourceIndex = -1
	for index, name := range r.sig.ParamNames {
		if index >= len(r.sig.ParamTypes) {
			return r.refuse(AsyncPointerLeaseRefusalSourceV4, "param:"+name,
				"parameter type is unavailable")
		}
		switch typeName := r.sig.ParamTypes[index]; {
		case typeName == "ptr":
			r.ptrParams[name] = index
		case typeName == "cap.mem":
			r.capParams[name] = true
		case asyncPointerLeaseMentionsPointerV4(r.builder.checked, typeName):
			return r.refuse(AsyncPointerLeaseRefusalCarrierV4, "param:"+name,
				"a wrapped pointer parameter has no P9 source proof")
		}
		if index < len(r.sig.ParamOwnership) && r.sig.ParamOwnership[index] != "" &&
			r.sig.ParamOwnership[index] != "borrow" && r.sig.ParamTypes[index] == "ptr" {
			return r.refuse(AsyncPointerLeaseRefusalSourceV4, "param:"+name,
				"pointer parameter ownership "+r.sig.ParamOwnership[index]+" is not a borrow")
		}
	}
	if len(r.ptrParams) == 0 {
		return r.refuse(AsyncPointerLeaseRefusalScopeV4, "params", "root has no ptr parameter")
	}
	return nil
}

func (r *asyncPointerLeaseRootV4) findAwait(body []frontend.Stmt) *AsyncPointerLeaseRefusalV4 {
	for _, stmt := range body {
		let, ok := stmt.(*frontend.LetStmt)
		if !ok {
			continue
		}
		value := let.Value
		if try, ok := value.(*frontend.TryExpr); ok {
			value = try.X
		}
		await, ok := value.(*frontend.AwaitExpr)
		if !ok {
			continue
		}
		call, ok := await.X.(*frontend.CallExpr)
		if !ok {
			return r.refuse(AsyncPointerLeaseRefusalCarrierV4, "await",
				fmt.Sprintf("await operand %T is not a direct call", await.X))
		}
		if let.Mutable {
			return r.refuse(AsyncPointerLeaseRefusalEscapeV4, "await:"+let.Name,
				"a mutable pointer result binding can be overwritten")
		}
		r.awaitLet, r.awaitCall, r.resultName = let, call, let.Name
		return nil
	}
	return r.refuse(AsyncPointerLeaseRefusalCarrierV4, "await",
		"the suspension is not one top-level immutable let binding")
}

// bindTarget proves the child carrier, the source argument, and the exact
// constant derivation the child returns.
func (r *asyncPointerLeaseRootV4) bindTarget() *AsyncPointerLeaseRefusalV4 {
	checked := r.builder.checked
	sig, ok := checked.FuncSigs[r.target]
	if !ok {
		return r.refuse(AsyncPointerLeaseRefusalDerivationV4, "target:"+r.target,
			"await target has no checked signature")
	}
	r.targetSig = sig
	kind := ""
	switch info := checked.Types[sig.ReturnType]; {
	case sig.ReturnType == "ptr" && asyncPointerLeaseGenericInstanceV4(checked, r.target):
		kind = runtimeabi.AsyncPointerCarrierGenericV4
	case sig.ReturnType == "ptr":
		kind = runtimeabi.AsyncPointerCarrierDirectV4
	case info != nil && info.Kind == TypeOptional && info.ElemType == "ptr":
		kind = runtimeabi.AsyncPointerCarrierOptionalV4
	case info != nil && info.Kind == TypeEnum:
		if r.routeCase = asyncPointerLeaseRouteCaseV4(info); r.routeCase != "" {
			kind = runtimeabi.AsyncPointerCarrierRouteV4
		}
	}
	if kind == "" {
		return r.refuse(AsyncPointerLeaseRefusalCarrierV4, "result:"+sig.ReturnType,
			"await result is not one direct, generic, optional, or one-case pointer carrier")
	}
	if sig.ThrowsType != "" {
		info := checked.Types[sig.ThrowsType]
		if info == nil || info.Kind != TypeEnum ||
			asyncPointerLeaseMentionsPointerV4(checked, sig.ThrowsType) {
			return r.refuse(AsyncPointerLeaseRefusalCarrierV4, "throws:"+sig.ThrowsType,
				"typed failure is not a pointer-free enum")
		}
	}
	carrier, err := runtimeabi.AsyncPointerCarrierLayoutForV4(kind)
	if err != nil {
		return r.refuse(AsyncPointerLeaseRefusalCarrierV4, "carrier", err.Error())
	}
	r.carrier = carrier

	if len(r.awaitCall.Args) != len(sig.ParamTypes) || len(sig.ParamNames) != len(sig.ParamTypes) {
		return r.refuse(AsyncPointerLeaseRefusalSourceV4, "await:arguments",
			"await argument count differs from the target signature")
	}
	constants := map[string]uint64{}
	r.targetIndex = -1
	for index, arg := range r.awaitCall.Args {
		name, typeName := sig.ParamNames[index], sig.ParamTypes[index]
		ident, isIdent := arg.(*frontend.IdentExpr)
		switch {
		case typeName == "ptr":
			if r.targetIndex >= 0 {
				return r.refuse(AsyncPointerLeaseRefusalSecondLeaseV4, "await:"+name,
					"a second pointer argument needs a second lease")
			}
			if !isIdent {
				return r.refuse(AsyncPointerLeaseRefusalSourceV4, "await:"+name,
					fmt.Sprintf("pointer argument %T is not a root ptr parameter", arg))
			}
			source, ok := r.ptrParams[ident.Name]
			if !ok {
				return r.refuse(AsyncPointerLeaseRefusalSourceV4, "await:"+name,
					"pointer argument "+ident.Name+" is not a root ptr parameter")
			}
			r.targetIndex, r.sourceIndex = index, source
		case typeName == "cap.mem":
			if !isIdent || !r.capParams[ident.Name] {
				return r.refuse(AsyncPointerLeaseRefusalCapabilityStorageV4, "await:"+name,
					"cap.mem argument is not the root entry capability")
			}
			if r.capabilityName != "" && r.capabilityName != ident.Name {
				return r.refuse(AsyncPointerLeaseRefusalCapabilityStorageV4, "await:"+name,
					"two cap.mem authorities reach the child")
			}
			r.capabilityName = ident.Name
		case asyncPointerLeaseMentionsPointerV4(checked, typeName):
			return r.refuse(AsyncPointerLeaseRefusalSecondLeaseV4, "await:"+name,
				"a wrapped pointer argument needs a second lease")
		default:
			if refusal := r.noTracked(arg, "await:"+name); refusal != nil {
				return refusal
			}
			if number, ok := arg.(*frontend.NumberExpr); ok {
				constants[name] = number.Literal.MagnitudeU64
			}
		}
	}
	if r.targetIndex < 0 {
		return r.refuse(AsyncPointerLeaseRefusalScopeV4, "await",
			"no root pointer reaches the child")
	}
	r.sourceSlot = 0
	for index := 0; index < r.sourceIndex; index++ {
		r.sourceSlot += asyncPointerLeaseSlotCountV4(checked, r.sig.ParamTypes[index])
	}
	targetFn, ok := asyncNativeCheckedFunctionV3(checked, r.target)
	if !ok || targetFn.Decl == nil {
		return r.refuse(AsyncPointerLeaseRefusalDerivationV4, "target:"+r.target,
			"await target body is unavailable")
	}
	proof := asyncPointerLeaseTargetV4{
		root:      r,
		pointer:   sig.ParamNames[r.targetIndex],
		capParams: map[string]bool{},
		constants: constants,
		locals:    map[string]uint64{},
		offsets:   map[uint64]bool{},
	}
	for index, typeName := range sig.ParamTypes {
		if typeName == "cap.mem" {
			proof.capParams[sig.ParamNames[index]] = true
		}
	}
	if refusal := proof.walk(targetFn.Decl.Body); refusal != nil {
		return refusal
	}
	if len(proof.offsets) != 1 {
		return r.refuse(AsyncPointerLeaseRefusalDerivationV4, "target:"+r.target,
			fmt.Sprintf("child returns %d distinct pointer derivations, want one",
				len(proof.offsets)))
	}
	for offset := range proof.offsets {
		r.derivation = offset
	}
	r.uses = append(r.uses, AsyncPointerLeaseUseV4{
		Kind: AsyncPointerLeaseUseDeriveV4, Source: proof.returnSource,
		Name: proof.pointer, AccessStart: r.derivation,
	})
	r.uses = append(r.uses, AsyncPointerLeaseUseV4{
		Kind: AsyncPointerLeaseUseResultV4, Source: frontend.FormatPos(r.awaitLet.At),
		Name: r.resultName, AccessStart: r.derivation,
	})
	return nil
}

type asyncPointerLeaseTargetV4 struct {
	root         *asyncPointerLeaseRootV4
	pointer      string
	capParams    map[string]bool
	constants    map[string]uint64
	locals       map[string]uint64
	offsets      map[uint64]bool
	returnSource string
}

func (p *asyncPointerLeaseTargetV4) refuse(subject, reason string) *AsyncPointerLeaseRefusalV4 {
	return p.root.refuse(AsyncPointerLeaseRefusalDerivationV4, "target:"+subject, reason)
}

// walk visits reachable child statements. Statements after a terminating
// statement are unreachable and contribute no pointer path.
func (p *asyncPointerLeaseTargetV4) walk(stmts []frontend.Stmt) *AsyncPointerLeaseRefusalV4 {
	for _, stmt := range stmts {
		switch stmt := stmt.(type) {
		case *frontend.ThrowStmt:
			if p.mentions(stmt.Value) {
				return p.refuse("throw", "typed failure carries the pointer")
			}
		case *frontend.IfStmt:
			if p.mentions(stmt.Cond) {
				return p.refuse("if", "condition observes the pointer")
			}
			if refusal := p.walk(stmt.Then); refusal != nil {
				return refusal
			}
			if refusal := p.walk(stmt.Else); refusal != nil {
				return refusal
			}
		case *frontend.UnsafeStmt:
			if refusal := p.walk(stmt.Body); refusal != nil {
				return refusal
			}
		case *frontend.LetStmt:
			if stmt.Mutable {
				return p.refuse(stmt.Name, "mutable child local")
			}
			if !p.mentions(stmt.Value) {
				continue
			}
			offset, refusal := p.derive(stmt.Value)
			if refusal != nil {
				return refusal
			}
			p.locals[stmt.Name] = offset
		case *frontend.ReturnStmt:
			offset, refusal := p.result(stmt.Value)
			if refusal != nil {
				return refusal
			}
			p.offsets[offset] = true
			if p.returnSource == "" {
				p.returnSource = frontend.FormatPos(stmt.At)
			}
		default:
			return p.refuse(fmt.Sprintf("%T", stmt), "child statement is outside the P9 proof")
		}
		if asyncPointerLeaseTerminatesV4(stmt) {
			return nil
		}
	}
	return nil
}

func (p *asyncPointerLeaseTargetV4) result(
	value frontend.Expr,
) (uint64, *AsyncPointerLeaseRefusalV4) {
	root := p.root
	if call, ok := value.(*frontend.CallExpr); ok &&
		root.carrier.Kind == runtimeabi.AsyncPointerCarrierRouteV4 &&
		strings.HasSuffix(call.Name, "."+root.routeCase) && len(call.Args) == 1 {
		return p.derive(call.Args[0])
	}
	return p.derive(value)
}

func (p *asyncPointerLeaseTargetV4) derive(
	value frontend.Expr,
) (uint64, *AsyncPointerLeaseRefusalV4) {
	switch value := value.(type) {
	case *frontend.IdentExpr:
		if value.Name == p.pointer {
			return 0, nil
		}
		if offset, ok := p.locals[value.Name]; ok {
			return offset, nil
		}
		return 0, p.refuse(value.Name, "returned value is not derived from the leased pointer")
	case *frontend.CallExpr:
		if value.Name != "core.ptr_add" || len(value.Args) != 3 {
			return 0, p.refuse(value.Name, "child pointer is not a checked core.ptr_add")
		}
		base, refusal := p.derive(value.Args[0])
		if refusal != nil {
			return 0, refusal
		}
		step, ok := asyncPointerLeaseConstantV4(value.Args[1], p.constants)
		if !ok {
			return 0, p.root.refuse(AsyncPointerLeaseRefusalBoundsV4, "target:ptr_add",
				"child derivation offset is not a nonnegative checked constant")
		}
		capability, ok := value.Args[2].(*frontend.IdentExpr)
		if !ok || !p.capParams[capability.Name] {
			return 0, p.root.refuse(AsyncPointerLeaseRefusalCapabilityStorageV4,
				"target:ptr_add", "child derivation uses no entry cap.mem")
		}
		return asyncPointerLeaseAddV4(p.root, base, step)
	}
	return 0, p.refuse(fmt.Sprintf("%T", value), "child result is not a pointer derivation")
}

func (p *asyncPointerLeaseTargetV4) mentions(expr frontend.Expr) bool {
	found := false
	asyncPointerLeaseIdentsV4(expr, func(name string) {
		if name == p.pointer || p.locals[name] != 0 || p.hasLocal(name) {
			found = true
		}
	})
	return found
}

func (p *asyncPointerLeaseTargetV4) hasLocal(name string) bool {
	_, ok := p.locals[name]
	return ok
}

// walk proves every root use of the leased pointer after the await.
func (r *asyncPointerLeaseRootV4) walk(stmts []frontend.Stmt) *AsyncPointerLeaseRefusalV4 {
	for _, stmt := range stmts {
		if refusal := r.stmt(stmt); refusal != nil {
			return refusal
		}
		if asyncPointerLeaseTerminatesV4(stmt) {
			return nil
		}
	}
	return nil
}

func (r *asyncPointerLeaseRootV4) stmt(stmt frontend.Stmt) *AsyncPointerLeaseRefusalV4 {
	switch stmt := stmt.(type) {
	case *frontend.LetStmt:
		if stmt == r.awaitLet {
			r.bindResult(stmt.Name)
			return nil
		}
		return r.let(stmt)
	case *frontend.ReturnStmt:
		if stmt.Value == nil {
			return nil
		}
		call, ok := stmt.Value.(*frontend.CallExpr)
		if ok && asyncPointerLeaseWidthV4(call.Name) > 0 {
			if refusal := r.access(call); refusal != nil {
				return refusal
			}
			r.uses = append(r.uses, AsyncPointerLeaseUseV4{
				Kind: AsyncPointerLeaseUseTerminalV4, Source: frontend.FormatPos(stmt.At),
				Name: "return",
			})
			return nil
		}
		return r.noTracked(stmt.Value, "return")
	case *frontend.ExprStmt:
		call, ok := stmt.Expr.(*frontend.CallExpr)
		if ok && asyncPointerLeaseWidthV4(call.Name) > 0 {
			return r.access(call)
		}
		return r.noTracked(stmt.Expr, "expr")
	case *frontend.UnsafeStmt:
		return r.walk(stmt.Body)
	case *frontend.IfStmt:
		if refusal := r.noTracked(stmt.Cond, "if"); refusal != nil {
			return refusal
		}
		if refusal := r.walk(stmt.Then); refusal != nil {
			return refusal
		}
		return r.walk(stmt.Else)
	case *frontend.IfLetStmt:
		return r.ifLet(stmt)
	case *frontend.MatchStmt:
		return r.match(stmt)
	case *frontend.ThrowStmt:
		return r.noTracked(stmt.Value, "throw")
	case *frontend.DropStmt:
		return r.release(stmt.Value, "drop")
	case *frontend.FreeStmt:
		return r.release(stmt.Value, "free")
	case *frontend.AssignStmt:
		if refusal := r.release(stmt.Target, "assign"); refusal != nil {
			return refusal
		}
		return r.noTracked(stmt.Value, "assign")
	}
	if asyncPointerLeaseStmtMentionsV4(stmt, r.tracked) {
		return r.refuse(AsyncPointerLeaseRefusalEscapeV4, fmt.Sprintf("%T", stmt),
			"statement kind is outside the P9 pointer proof")
	}
	return nil
}

func (r *asyncPointerLeaseRootV4) bindResult(name string) {
	switch r.carrier.Kind {
	case runtimeabi.AsyncPointerCarrierOptionalV4, runtimeabi.AsyncPointerCarrierRouteV4:
		r.wrapped = name
	default:
		r.pointers[name] = r.derivation
	}
}

func (r *asyncPointerLeaseRootV4) let(stmt *frontend.LetStmt) *AsyncPointerLeaseRefusalV4 {
	if stmt.Type.Name == "cap.mem" || asyncPointerLeaseStoresCapV4(stmt.Value, r.capParams) {
		return r.refuse(AsyncPointerLeaseRefusalCapabilityStorageV4, "let:"+stmt.Name,
			"a cap.mem value would be stored in the async frame")
	}
	call, ok := stmt.Value.(*frontend.CallExpr)
	if ok && call.Name == "core.ptr_add" && len(call.Args) == 3 {
		base, isPointer := r.pointerArg(call.Args[0])
		if isPointer {
			if stmt.Mutable {
				return r.refuse(AsyncPointerLeaseRefusalEscapeV4, "let:"+stmt.Name,
					"a mutable derived pointer can be overwritten")
			}
			step, ok := asyncPointerLeaseConstantV4(call.Args[1], nil)
			if !ok {
				return r.refuse(AsyncPointerLeaseRefusalBoundsV4, "let:"+stmt.Name,
					"derivation offset is not a nonnegative checked constant")
			}
			if refusal := r.capArg(call.Args[2], "let:"+stmt.Name); refusal != nil {
				return refusal
			}
			offset, refusal := asyncPointerLeaseAddV4(r, base, step)
			if refusal != nil {
				return refusal
			}
			r.pointers[stmt.Name] = offset
			r.uses = append(r.uses, AsyncPointerLeaseUseV4{
				Kind: AsyncPointerLeaseUseDeriveV4, Source: frontend.FormatPos(stmt.At),
				Name: stmt.Name, AccessStart: offset,
			})
			return nil
		}
	}
	if ok && asyncPointerLeaseWidthV4(call.Name) > 0 {
		return r.access(call)
	}
	return r.noTracked(stmt.Value, "let:"+stmt.Name)
}

func (r *asyncPointerLeaseRootV4) ifLet(stmt *frontend.IfLetStmt) *AsyncPointerLeaseRefusalV4 {
	ident, ok := stmt.Value.(*frontend.IdentExpr)
	if !ok || ident.Name != r.wrapped ||
		r.carrier.Kind != runtimeabi.AsyncPointerCarrierOptionalV4 {
		if refusal := r.noTracked(stmt.Value, "if_let"); refusal != nil {
			return refusal
		}
		if refusal := r.walk(stmt.Then); refusal != nil {
			return refusal
		}
		return r.walk(stmt.Else)
	}
	name := stmt.Name
	if some, ok := stmt.Pattern.(*frontend.SomePatternExpr); ok && some.Name != "" {
		name = some.Name
	}
	if name == "" {
		return r.refuse(AsyncPointerLeaseRefusalCarrierV4, "if_let",
			"optional pointer unwrap binds no name")
	}
	r.pointers[name] = r.derivation
	r.uses = append(r.uses, AsyncPointerLeaseUseV4{
		Kind: AsyncPointerLeaseUseWrapperV4, Source: frontend.FormatPos(stmt.At),
		Name: name, AccessStart: r.derivation,
	})
	if refusal := r.walk(stmt.Then); refusal != nil {
		return refusal
	}
	delete(r.pointers, name)
	return r.walk(stmt.Else)
}

func (r *asyncPointerLeaseRootV4) match(stmt *frontend.MatchStmt) *AsyncPointerLeaseRefusalV4 {
	ident, ok := stmt.Value.(*frontend.IdentExpr)
	if !ok || ident.Name != r.wrapped || r.carrier.Kind != runtimeabi.AsyncPointerCarrierRouteV4 {
		if refusal := r.noTracked(stmt.Value, "match"); refusal != nil {
			return refusal
		}
		for _, matchCase := range stmt.Cases {
			if refusal := r.walk(matchCase.Body); refusal != nil {
				return refusal
			}
		}
		return nil
	}
	for _, matchCase := range stmt.Cases {
		if matchCase.Guard != nil && r.mentionsTracked(matchCase.Guard) {
			return r.refuse(AsyncPointerLeaseRefusalEscapeV4, "match:guard",
				"match guard observes the pointer")
		}
		pattern, _ := matchCase.Pattern.(*frontend.EnumCasePatternExpr)
		bound := ""
		if pattern != nil && pattern.CaseName == r.routeCase {
			if len(pattern.Bindings) != 1 || pattern.Bindings[0] == "" ||
				pattern.Bindings[0] == "_" {
				return r.refuse(AsyncPointerLeaseRefusalCarrierV4, "match:"+r.routeCase,
					"pointer route case does not bind exactly one pointer")
			}
			bound = pattern.Bindings[0]
			r.pointers[bound] = r.derivation
			r.uses = append(r.uses, AsyncPointerLeaseUseV4{
				Kind: AsyncPointerLeaseUseWrapperV4, Source: frontend.FormatPos(matchCase.At),
				Name: bound, AccessStart: r.derivation,
			})
		}
		if refusal := r.walk(matchCase.Body); refusal != nil {
			return refusal
		}
		if bound != "" {
			delete(r.pointers, bound)
		}
	}
	return nil
}

// access records one checked load or store and refuses any other operand.
func (r *asyncPointerLeaseRootV4) access(call *frontend.CallExpr) *AsyncPointerLeaseRefusalV4 {
	width := asyncPointerLeaseWidthV4(call.Name)
	store := strings.HasPrefix(call.Name, "core.store_")
	want := 2
	if store {
		want = 3
	}
	if len(call.Args) != want {
		return r.refuse(AsyncPointerLeaseRefusalBoundsV4, call.Name, "access arity differs")
	}
	start, ok := r.pointerArg(call.Args[0])
	if !ok {
		if r.mentionsTracked(call.Args[0]) {
			return r.refuse(AsyncPointerLeaseRefusalSourceV4, call.Name,
				"access pointer is not a proved lease derivation")
		}
		return r.noTracked(call, call.Name)
	}
	if store {
		if refusal := r.noTracked(call.Args[1], call.Name); refusal != nil {
			return refusal
		}
	}
	if refusal := r.capArg(call.Args[want-1], call.Name); refusal != nil {
		return refusal
	}
	if start > asyncPointerLeaseAddressLimitV4-width {
		return r.refuse(AsyncPointerLeaseRefusalBoundsV4, call.Name,
			"access start plus width overflows the address bound")
	}
	kind := AsyncPointerLeaseUseReadV4
	if store {
		kind = AsyncPointerLeaseUseWriteV4
	}
	name := ""
	if ident, ok := call.Args[0].(*frontend.IdentExpr); ok {
		name = ident.Name
	}
	r.uses = append(r.uses, AsyncPointerLeaseUseV4{
		Kind: kind, Source: frontend.FormatPos(call.At), Name: name,
		AccessStart: start, Width: width,
	})
	return nil
}

func (r *asyncPointerLeaseRootV4) pointerArg(expr frontend.Expr) (uint64, bool) {
	ident, ok := expr.(*frontend.IdentExpr)
	if !ok {
		return 0, false
	}
	offset, ok := r.pointers[ident.Name]
	return offset, ok
}

func (r *asyncPointerLeaseRootV4) capArg(
	expr frontend.Expr,
	subject string,
) *AsyncPointerLeaseRefusalV4 {
	ident, ok := expr.(*frontend.IdentExpr)
	if !ok || !r.capParams[ident.Name] {
		return r.refuse(AsyncPointerLeaseRefusalCapabilityStorageV4, subject,
			"pointer access is not authorized by the entry cap.mem parameter")
	}
	if r.capabilityName == "" {
		r.capabilityName = ident.Name
	}
	if r.capabilityName != ident.Name {
		return r.refuse(AsyncPointerLeaseRefusalCapabilityStorageV4, subject,
			"two cap.mem authorities reach the leased pointer")
	}
	return nil
}

func (r *asyncPointerLeaseRootV4) release(
	expr frontend.Expr,
	subject string,
) *AsyncPointerLeaseRefusalV4 {
	if r.mentionsTracked(expr) {
		return r.refuse(AsyncPointerLeaseRefusalParentReleaseV4, subject,
			"the leased allocation or pointer is released or overwritten while the lease is active")
	}
	return nil
}

func (r *asyncPointerLeaseRootV4) tracked(name string) bool {
	if _, ok := r.pointers[name]; ok {
		return true
	}
	if _, ok := r.ptrParams[name]; ok {
		return true
	}
	return name != "" && name == r.wrapped
}

func (r *asyncPointerLeaseRootV4) mentionsTracked(expr frontend.Expr) bool {
	found := false
	asyncPointerLeaseIdentsV4(expr, func(name string) {
		if r.tracked(name) {
			found = true
		}
	})
	return found
}

// noTracked refuses any escape of a leased pointer, wrapper, or source
// parameter, and any capability use outside a checked access.
func (r *asyncPointerLeaseRootV4) noTracked(
	expr frontend.Expr,
	subject string,
) *AsyncPointerLeaseRefusalV4 {
	if expr == nil {
		return nil
	}
	var refusal *AsyncPointerLeaseRefusalV4
	asyncPointerLeaseIdentsV4(expr, func(name string) {
		switch {
		case refusal != nil:
		case r.tracked(name):
			code := AsyncPointerLeaseRefusalEscapeV4
			if _, ok := r.ptrParams[name]; ok {
				code = AsyncPointerLeaseRefusalSecondLeaseV4
			}
			refusal = r.refuse(code, subject,
				"pointer "+name+" escapes or aliases outside a checked lease use")
		case r.capParams[name]:
			refusal = r.refuse(AsyncPointerLeaseRefusalCapabilityStorageV4, subject,
				"cap.mem "+name+" is used outside a checked pointer access")
		}
	})
	if refusal == nil && asyncPointerLeaseHasOpaqueV4(expr) {
		refusal = r.refuse(AsyncPointerLeaseRefusalEscapeV4, subject,
			"a closure or ambient capability can capture the pointer")
	}
	return refusal
}

func (r *asyncPointerLeaseRootV4) bounds() *AsyncPointerLeaseRefusalV4 {
	r.limit, r.flags = 0, runtimeabi.AsyncPointerLeaseFlagResultTransferV4
	for _, use := range r.uses {
		switch use.Kind {
		case AsyncPointerLeaseUseReadV4:
			r.flags |= runtimeabi.AsyncPointerLeaseFlagReadV4
		case AsyncPointerLeaseUseWriteV4:
			r.flags |= runtimeabi.AsyncPointerLeaseFlagWriteV4
		default:
			continue
		}
		if use.AccessStart < r.derivation {
			return r.refuse(AsyncPointerLeaseRefusalBoundsV4, use.Source,
				"access starts below the leased offset")
		}
		r.limit = max(r.limit, use.AccessStart+use.Width)
	}
	if r.limit == 0 {
		return r.refuse(AsyncPointerLeaseRefusalBoundsV4, "uses",
			"the leased pointer has no checked access, so its bounds are missing")
	}
	return nil
}

func asyncPointerLeaseAddV4(
	r *asyncPointerLeaseRootV4,
	base uint64,
	step uint64,
) (uint64, *AsyncPointerLeaseRefusalV4) {
	if step > asyncPointerLeaseConstantLimitV4 || base > asyncPointerLeaseAddressLimitV4-step {
		return 0, r.refuse(AsyncPointerLeaseRefusalBoundsV4, "ptr_add",
			"derivation offset overflows the checked address bound")
	}
	return base + step, nil
}

func asyncPointerLeaseConstantV4(expr frontend.Expr, constants map[string]uint64) (uint64, bool) {
	switch expr := expr.(type) {
	case *frontend.NumberExpr:
		value := expr.Literal.MagnitudeU64
		return value, value <= asyncPointerLeaseConstantLimitV4
	case *frontend.IdentExpr:
		value, ok := constants[expr.Name]
		return value, ok && value <= asyncPointerLeaseConstantLimitV4
	}
	return 0, false
}

func asyncPointerLeaseWidthV4(name string) uint64 {
	switch name {
	case "core.load_u8", "core.store_u8":
		return 1
	case "core.load_i32", "core.store_i32":
		return 4
	}
	return 0
}

func asyncPointerLeaseGenericInstanceV4(checked *CheckedProgram, functionID string) bool {
	index := strings.Index(functionID, "__")
	if index <= 0 {
		return false
	}
	template, ok := checked.FuncSigs[functionID[:index]]
	return ok && template.Generic
}

// asyncPointerLeaseRouteCaseV4 returns the payload case of a two-case enum
// whose ordinal-0 case carries exactly one ptr and whose other case is empty.
func asyncPointerLeaseRouteCaseV4(info *TypeInfo) string {
	if len(info.EnumCases) != 2 {
		return ""
	}
	first, second := info.EnumCases[0], info.EnumCases[1]
	if len(first.PayloadTypes) != 1 || first.PayloadTypes[0] != "ptr" ||
		len(second.PayloadTypes) != 0 {
		return ""
	}
	return first.Name
}

func asyncPointerLeaseMentionsPointerV4(checked *CheckedProgram, typeName string) bool {
	seen := map[string]bool{}
	var visit func(string) bool
	visit = func(name string) bool {
		if name == "ptr" || strings.HasPrefix(name, "raw.") || name == "cap.mem" {
			return true
		}
		if seen[name] {
			return false
		}
		seen[name] = true
		info := checked.Types[name]
		if info == nil {
			return false
		}
		if info.Kind == TypePtr || (info.ElemType != "" && visit(info.ElemType)) {
			return true
		}
		for _, field := range info.Fields {
			if visit(field.TypeName) {
				return true
			}
		}
		for _, enumCase := range info.EnumCases {
			for _, payload := range enumCase.PayloadTypes {
				if visit(payload) {
					return true
				}
			}
		}
		return false
	}
	return visit(typeName)
}

func asyncPointerLeaseSlotCountV4(checked *CheckedProgram, typeName string) int {
	if info := checked.Types[typeName]; info != nil && info.SlotCount > 0 {
		return info.SlotCount
	}
	return 1
}

// asyncPointerLeaseStoresCapV4 reports a let that would keep the entry
// capability, or an ambient one, as a frame-resident value.
func asyncPointerLeaseStoresCapV4(expr frontend.Expr, caps map[string]bool) bool {
	switch expr := expr.(type) {
	case *frontend.IdentExpr:
		return caps[expr.Name]
	case *frontend.CallExpr:
		return expr.Name == "core.cap_mem"
	}
	return false
}

func asyncPointerLeaseTerminatesV4(stmt frontend.Stmt) bool {
	switch stmt := stmt.(type) {
	case *frontend.ReturnStmt, *frontend.ThrowStmt:
		return true
	case *frontend.UnsafeStmt:
		return asyncPointerLeaseBlockTerminatesV4(stmt.Body)
	case *frontend.IfStmt:
		return len(stmt.Else) > 0 && asyncPointerLeaseBlockTerminatesV4(stmt.Then) &&
			asyncPointerLeaseBlockTerminatesV4(stmt.Else)
	}
	return false
}

func asyncPointerLeaseBlockTerminatesV4(stmts []frontend.Stmt) bool {
	for _, stmt := range stmts {
		if asyncPointerLeaseTerminatesV4(stmt) {
			return true
		}
	}
	return false
}

// asyncPointerLeaseHasOpaqueV4 reports closures and ambient capability calls,
// which the identifier walk cannot see through.
func asyncPointerLeaseHasOpaqueV4(expr frontend.Expr) bool {
	found := false
	var visit func(frontend.Expr)
	visit = func(expr frontend.Expr) {
		switch expr := expr.(type) {
		case *frontend.ClosureExpr:
			found = true
		case *frontend.CallExpr:
			if expr.Name == "core.cap_mem" || expr.Name == "core.load_ptr" {
				found = true
			}
			for _, arg := range expr.Args {
				visit(arg)
			}
		case *frontend.TryExpr:
			visit(expr.X)
		case *frontend.AwaitExpr:
			visit(expr.X)
		case *frontend.BinaryExpr:
			visit(expr.Left)
			visit(expr.Right)
		case *frontend.UnaryExpr:
			visit(expr.X)
		}
	}
	visit(expr)
	return found
}

// asyncPointerLeaseIdentsV4 visits every identifier an expression can read.
func asyncPointerLeaseIdentsV4(expr frontend.Expr, visit func(string)) {
	switch expr := expr.(type) {
	case nil:
	case *frontend.IdentExpr:
		visit(expr.Name)
	case *frontend.CallExpr:
		for _, arg := range expr.Args {
			asyncPointerLeaseIdentsV4(arg, visit)
		}
	case *frontend.BinaryExpr:
		asyncPointerLeaseIdentsV4(expr.Left, visit)
		asyncPointerLeaseIdentsV4(expr.Right, visit)
	case *frontend.UnaryExpr:
		asyncPointerLeaseIdentsV4(expr.X, visit)
	case *frontend.TryExpr:
		asyncPointerLeaseIdentsV4(expr.X, visit)
	case *frontend.AwaitExpr:
		asyncPointerLeaseIdentsV4(expr.X, visit)
	case *frontend.FieldAccessExpr:
		asyncPointerLeaseIdentsV4(expr.Base, visit)
	case *frontend.IndexExpr:
		asyncPointerLeaseIdentsV4(expr.Base, visit)
		asyncPointerLeaseIdentsV4(expr.Index, visit)
	case *frontend.StructLitExpr:
		for _, field := range expr.Fields {
			asyncPointerLeaseIdentsV4(field.Value, visit)
		}
	case *frontend.MatchExpr:
		asyncPointerLeaseIdentsV4(expr.Value, visit)
		for _, matchCase := range expr.Cases {
			asyncPointerLeaseIdentsV4(matchCase.Guard, visit)
			asyncPointerLeaseIdentsV4(matchCase.Value, visit)
		}
	case *frontend.CatchExpr:
		asyncPointerLeaseIdentsV4(expr.Call, visit)
		for _, catchCase := range expr.Cases {
			asyncPointerLeaseIdentsV4(catchCase.Guard, visit)
			asyncPointerLeaseIdentsV4(catchCase.Value, visit)
		}
	case *frontend.ClosureExpr:
		for _, capture := range expr.Captures {
			visit(capture.Name)
		}
	}
}

// asyncPointerLeaseStmtMentionsV4 reports whether an unsupported statement
// kind reads a tracked name anywhere in its body.
func asyncPointerLeaseStmtMentionsV4(stmt frontend.Stmt, tracked func(string) bool) bool {
	found := false
	visitExpr := func(expr frontend.Expr) {
		asyncPointerLeaseIdentsV4(expr, func(name string) {
			if tracked(name) {
				found = true
			}
		})
	}
	var visit func([]frontend.Stmt)
	visitOne := func(stmt frontend.Stmt) {
		switch stmt := stmt.(type) {
		case *frontend.WhileStmt:
			visitExpr(stmt.Cond)
			visit(stmt.Body)
		case *frontend.ForRangeStmt:
			visitExpr(stmt.Start)
			visitExpr(stmt.End)
			visitExpr(stmt.Iterable)
			visit(stmt.Body)
		case *frontend.DeferStmt:
			visit(stmt.Body)
		case *frontend.IslandStmt:
			visitExpr(stmt.Size)
			visit(stmt.Body)
		case *frontend.PrintStmt:
			visitExpr(stmt.Value)
		case *frontend.ExpectStmt:
			visitExpr(stmt.Cond)
		case *frontend.LetStmt:
			visitExpr(stmt.Value)
		case *frontend.ReturnStmt:
			visitExpr(stmt.Value)
		case *frontend.ExprStmt:
			visitExpr(stmt.Expr)
		case *frontend.AssignStmt:
			visitExpr(stmt.Target)
			visitExpr(stmt.Value)
		case *frontend.IfStmt:
			visitExpr(stmt.Cond)
			visit(stmt.Then)
			visit(stmt.Else)
		case *frontend.UnsafeStmt:
			visit(stmt.Body)
		case *frontend.BreakStmt, *frontend.ContinueStmt:
		default:
			found = true
		}
	}
	visit = func(stmts []frontend.Stmt) {
		for _, stmt := range stmts {
			visitOne(stmt)
		}
	}
	visitOne(stmt)
	return found
}

func asyncPointerLeaseCertificateDigestV4(
	certificate AsyncPointerLeaseCertificateV4,
) (string, error) {
	certificate.Digest = ""
	raw, err := json.Marshal(certificate)
	if err != nil {
		return "", fmt.Errorf("async pointer lease v4: certificate digest: %w", err)
	}
	return runtimeabi.AsyncPointerLeaseDigestTextV4(string(raw)), nil
}
