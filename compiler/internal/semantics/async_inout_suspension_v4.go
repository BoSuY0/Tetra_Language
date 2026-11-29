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

// This file owns the unselected D4-P10 inout suspension certificate of
// docs/architecture/async_inout_suspension_successor_v4.md. It certifies only a
// root that P1 refuses with ASYNCV3P1110 and whose one direct inout Int slot is
// leased across top-level awaits whose children read raw pointer leaves. No
// production compiler path calls it.

const (
	AsyncInoutSuspensionCertificateSchemaV4 = "tetra.async-inout-suspension-certificate.v4"
	AsyncInoutSuspensionPredecessorCodeV4   = "ASYNCV3P1110"
	AsyncInoutSuspensionPointerRootCodeV4   = "ASYNCV3P1109"

	AsyncInoutSuspensionRefusalPredecessorV4  = "ASYNCV4P10001"
	AsyncInoutSuspensionRefusalScopeV4        = "ASYNCV4P10002"
	AsyncInoutSuspensionRefusalPointerRootsV4 = "ASYNCV4P10003"
	AsyncInoutSuspensionRefusalInoutTypeV4    = "ASYNCV4P10004"
	AsyncInoutSuspensionRefusalSecondInoutV4  = "ASYNCV4P10005"
	AsyncInoutSuspensionRefusalNestedInoutV4  = "ASYNCV4P10006"
	AsyncInoutSuspensionRefusalAccessV4       = "ASYNCV4P10007"
	AsyncInoutSuspensionRefusalWritebackV4    = "ASYNCV4P10008"
	AsyncInoutSuspensionRefusalCapabilityV4   = "ASYNCV4P10009"
	AsyncInoutSuspensionRefusalPointerLeafV4  = "ASYNCV4P10010"
	AsyncInoutSuspensionRefusalCarrierV4      = "ASYNCV4P10011"
	AsyncInoutSuspensionRefusalEscapeV4       = "ASYNCV4P10012"

	AsyncInoutSuspensionFrameBindingV4 = "parent_frame_handle,parent_frame_generation," +
		"parent_slot_generation"
	AsyncInoutSuspensionExclusionV4      = "CALLER_ACCESS_FORBIDDEN_WHILE_LEASE_ACTIVE"
	AsyncInoutSuspensionAliasProofV4     = "single_direct_inout_no_call_argument_no_capture"
	AsyncInoutSuspensionGenerationRuleV4 = "one_lease_one_child_frame_nonwrapping_generation"
	AsyncInoutSuspensionInitialCopyV4    = "copy_parent_scalar_then_ACTIVE_then_exclude_caller"
	AsyncInoutSuspensionSuccessRuleV4    = "ONE_VALIDATED_WRITEBACK_THEN_COMMITTED"
	AsyncInoutSuspensionAbortRuleV4      = "UNCHANGED_PARENT_SLOT_THEN_ABORTED"
	AsyncInoutSuspensionCancelRuleV4     = "ONE_CLAIM_COMMIT_OR_ABORT_NEVER_BOTH"
	AsyncInoutSuspensionUnwindEdgeV4     = "cancel_then_wait_lease_CLOSED_then_release_parent"
	AsyncInoutSuspensionParentReleaseV4  = "ONLY_AFTER_LEASE_CLOSED"
	AsyncInoutSuspensionCapabilityRuleV4 = "entry_param_rematerialized_per_segment"
	AsyncInoutSuspensionPointerLeaseV4   = "pointer_parent_lease_v4_size192_align8"

	// AsyncInoutSuspensionPointerReadFlagV4 is the read-only access flag value of
	// a predecessor pointer leaf; the P10 tests bind it to the P9 value.
	AsyncInoutSuspensionPointerReadFlagV4 uint32 = 1

	AsyncInoutShadowUseInitialV4 = "initial_copy"
	AsyncInoutShadowUseReadV4    = "read"
	AsyncInoutShadowUseWriteV4   = "write"
	AsyncInoutShadowUseReturnV4  = "return_read"

	asyncInoutSuspensionAddressLimitV4 = uint64(1) << 47
)

// AsyncInoutSuspensionChildFrameForbiddenV4 lists what the child frame never
// stores.
var AsyncInoutSuspensionChildFrameForbiddenV4 = []string{
	"parent_slot_address", "cap.mem", "memory_pair", "raw_allocator", "pointer_authority",
}

// AsyncInoutSuspensionRefusalV4 is the stable P10 refusal.
type AsyncInoutSuspensionRefusalV4 struct {
	Code            string `json:"code"`
	FunctionID      string `json:"function_id"`
	Source          string `json:"source"`
	Subject         string `json:"subject"`
	Reason          string `json:"reason"`
	PredecessorCode string `json:"predecessor_code,omitempty"`
}

func (r *AsyncInoutSuspensionRefusalV4) Error() string {
	return fmt.Sprintf("%s: %s async inout suspension v4 for %q refused at %s: %s",
		r.Source, r.Code, r.FunctionID, r.Subject, r.Reason)
}

// AsyncInoutAwaitV4 is one top-level suspension point of the leased call.
type AsyncInoutAwaitV4 struct {
	Ordinal                int    `json:"ordinal"`
	NodeID                 string `json:"node_id"`
	Source                 string `json:"source"`
	Target                 string `json:"target"`
	TargetSourceBodyDigest string `json:"target_source_body_digest"`
	TargetFunctionContract string `json:"target_function_contract"`
	ResultName             string `json:"result_name"`
	ContinuationID         string `json:"continuation_id"`
}

// AsyncInoutShadowUseV4 is one checked shadow read or write.
type AsyncInoutShadowUseV4 struct {
	Kind   string `json:"kind"`
	Source string `json:"source"`
	After  int    `json:"after_await"`
}

// AsyncInoutPointerAccessV4 is one checked child read of a pointer leaf.
type AsyncInoutPointerAccessV4 struct {
	Start uint64 `json:"start"`
	Width uint64 `json:"width"`
}

// AsyncInoutPointerLeafV4 is one pointer leaf the call needs. Its source leaf
// digest uses the P9 formula, so it equals the pointer successor's leaf.
type AsyncInoutPointerLeafV4 struct {
	ParamName              string                      `json:"param_name"`
	ParamIndex             int                         `json:"param_index"`
	FlatSlot               int                         `json:"flat_slot"`
	AwaitOrdinal           int                         `json:"await_ordinal"`
	Target                 string                      `json:"target"`
	TargetParamIndex       int                         `json:"target_param_index"`
	TargetSourceBodyDigest string                      `json:"target_source_body_digest"`
	OffsetBytes            uint64                      `json:"offset_bytes"`
	LimitOffsetExclusive   uint64                      `json:"limit_offset_exclusive"`
	RequiredUsableBytes    uint64                      `json:"required_usable_bytes"`
	AccessFlags            uint32                      `json:"access_flags"`
	Accesses               []AsyncInoutPointerAccessV4 `json:"accesses"`
	LeaseLayout            string                      `json:"lease_layout"`
	SourceLeafDigest       string                      `json:"source_leaf_digest"`
}

// AsyncInoutCallFactV4 is fact 1: caller, callee, body, awaits, continuation.
type AsyncInoutCallFactV4 struct {
	FunctionID               string              `json:"function_id"`
	Module                   string              `json:"module"`
	SourceBodyDigest         string              `json:"source_body_digest"`
	FunctionContractDigest   string              `json:"function_contract_digest"`
	Awaits                   []AsyncInoutAwaitV4 `json:"awaits"`
	ContinuationLayoutDigest string              `json:"continuation_layout_digest"`
}

// AsyncInoutSlotFactV4 is fact 2: parent slot, layout, frame and generation.
type AsyncInoutSlotFactV4 struct {
	ParamName         string `json:"param_name"`
	ParamIndex        int    `json:"param_index"`
	FlatSlot          int    `json:"flat_slot"`
	ValueType         string `json:"value_type"`
	ValueBytes        uint32 `json:"value_bytes"`
	ValueAlignment    uint8  `json:"value_alignment"`
	ValueLayoutDigest string `json:"value_layout_digest"`
	SourceSlotDigest  string `json:"source_slot_digest"`
	FrameBinding      string `json:"frame_binding"`
}

// AsyncInoutAccessFactV4 is fact 3: the read/write set and alias proof.
type AsyncInoutAccessFactV4 struct {
	Uses            []AsyncInoutShadowUseV4 `json:"uses"`
	CallerExclusion string                  `json:"caller_exclusion"`
	AliasProof      string                  `json:"alias_proof"`
	InoutParams     int                     `json:"inout_params"`
}

// AsyncInoutLeaseFactV4 is fact 4: one lease, one child frame, one generation.
type AsyncInoutLeaseFactV4 struct {
	LeaseLayout    string `json:"lease_layout"`
	LeaseFlags     uint32 `json:"lease_flags"`
	Leases         int    `json:"leases"`
	ChildFrames    int    `json:"child_frames"`
	GenerationRule string `json:"generation_rule"`
}

// AsyncInoutShadowFactV4 is fact 5: the initial copy and the shadow layout.
type AsyncInoutShadowFactV4 struct {
	FrameSlotLayout     string   `json:"frame_slot_layout"`
	ShadowLayout        string   `json:"shadow_layout"`
	FrameSlotBytes      int      `json:"frame_slot_bytes"`
	TokenOffset         uint32   `json:"token_offset"`
	OwnerTokenCount     uint16   `json:"owner_token_count"`
	InitialCopy         string   `json:"initial_copy"`
	ChildFrameForbidden []string `json:"child_frame_forbidden"`
	ShadowReads         int      `json:"shadow_reads"`
	ShadowWrites        int      `json:"shadow_writes"`
}

// AsyncInoutTerminalFactV4 is fact 6: one writeback site and one abort plan.
type AsyncInoutTerminalFactV4 struct {
	WritebackSource   string `json:"writeback_source"`
	WritebackSites    int    `json:"writeback_sites"`
	SuccessRule       string `json:"success_rule"`
	AbortRule         string `json:"abort_rule"`
	CancellationRule  string `json:"cancellation_rule"`
	CleanupPlanDigest string `json:"cleanup_plan_digest"`
}

// AsyncInoutUnwindFactV4 is fact 7: the parent unwind edge.
type AsyncInoutUnwindFactV4 struct {
	UnwindEdge    string `json:"unwind_edge"`
	ParentRelease string `json:"parent_release"`
}

// AsyncInoutCarrierFactV4 is fact 8: every pointer lease and typed carrier.
type AsyncInoutCarrierFactV4 struct {
	PointerLeaves      []AsyncInoutPointerLeafV4 `json:"pointer_leaves"`
	TypedCarrier       string                    `json:"typed_carrier"`
	TypedCarrierDigest string                    `json:"typed_carrier_digest"`
	CapabilityParam    string                    `json:"capability_param"`
	CapabilityRule     string                    `json:"capability_rule"`
}

// AsyncInoutSuspensionCertificateV4 binds the eight contract facts.
type AsyncInoutSuspensionCertificateV4 struct {
	Schema                   string `json:"schema"`
	Status                   string `json:"status"`
	Selection                string `json:"selection"`
	ContractProjectionDigest string `json:"contract_projection_digest"`
	PredecessorCode          string `json:"predecessor_code"`

	Call     AsyncInoutCallFactV4     `json:"call"`
	Slot     AsyncInoutSlotFactV4     `json:"slot"`
	Access   AsyncInoutAccessFactV4   `json:"access"`
	Lease    AsyncInoutLeaseFactV4    `json:"lease"`
	Shadow   AsyncInoutShadowFactV4   `json:"shadow"`
	Terminal AsyncInoutTerminalFactV4 `json:"terminal"`
	Unwind   AsyncInoutUnwindFactV4   `json:"unwind"`
	Carrier  AsyncInoutCarrierFactV4  `json:"carrier"`

	Digest string `json:"digest"`
}

// BuildAsyncInoutSuspensionCertificateV4 certifies one P10 root or refuses it.
func BuildAsyncInoutSuspensionCertificateV4(
	checked *CheckedProgram,
	functionID string,
) (AsyncInoutSuspensionCertificateV4, *AsyncInoutSuspensionRefusalV4) {
	builder := asyncInoutBuilderV4{checked: checked, functionID: functionID}
	return builder.build()
}

// ValidateAsyncInoutSuspensionCertificateV4 checks integrity and the exact
// replay from the checked program.
func ValidateAsyncInoutSuspensionCertificateV4(
	checked *CheckedProgram,
	certificate AsyncInoutSuspensionCertificateV4,
) error {
	if err := VerifyAsyncInoutSuspensionCertificateIntegrityV4(certificate); err != nil {
		return err
	}
	rebuilt, refusal := BuildAsyncInoutSuspensionCertificateV4(checked,
		certificate.Call.FunctionID)
	if refusal != nil {
		return fmt.Errorf("async inout suspension v4: replay refused: %w", refusal)
	}
	if !reflect.DeepEqual(rebuilt, certificate) {
		return errors.New("async inout suspension v4: certificate differs from exact replay")
	}
	return nil
}

// VerifyAsyncInoutSuspensionCertificateIntegrityV4 checks the header, digest,
// and closed rules without a checked program. It is not admission authority.
func VerifyAsyncInoutSuspensionCertificateIntegrityV4(
	certificate AsyncInoutSuspensionCertificateV4,
) error {
	switch {
	case certificate.Schema != AsyncInoutSuspensionCertificateSchemaV4:
		return errors.New("async inout suspension v4: schema differs")
	case certificate.Status != runtimeabi.AsyncInoutLeaseStatusV4:
		return errors.New("async inout suspension v4: status differs")
	case certificate.Selection != runtimeabi.AsyncInoutLeaseSelectionV4:
		return errors.New("async inout suspension v4: selection differs")
	case certificate.ContractProjectionDigest != runtimeabi.AsyncInoutLeaseProjectionDigestV4():
		return errors.New("async inout suspension v4: contract projection digest differs")
	case certificate.PredecessorCode != AsyncInoutSuspensionPredecessorCodeV4:
		return errors.New("async inout suspension v4: predecessor code differs")
	}
	digest, err := asyncInoutCertificateDigestV4(certificate)
	if err != nil {
		return err
	}
	if digest != certificate.Digest {
		return errors.New("async inout suspension v4: certificate digest differs")
	}
	return asyncInoutClosedRuleV4(certificate)
}

func asyncInoutClosedRuleV4(c AsyncInoutSuspensionCertificateV4) error {
	fail := func(reason string) error {
		return errors.New("async inout suspension v4: " + reason)
	}
	slotBytes, err := runtimeabi.AsyncInoutFrameSlotTotalBytesV4(c.Slot.ValueBytes,
		c.Shadow.OwnerTokenCount)
	if err != nil {
		return err
	}
	tokenOffset, err := runtimeabi.AsyncInoutFrameSlotTokenOffsetV4(c.Slot.ValueBytes)
	if err != nil {
		return err
	}
	switch {
	case c.Slot.ValueType != "Int" || c.Slot.ValueBytes != runtimeabi.AsyncInoutScalarValueBytesV4 ||
		c.Slot.ValueAlignment != runtimeabi.AsyncInoutScalarValueAlignmentV4 ||
		c.Slot.ValueLayoutDigest != runtimeabi.AsyncInoutScalarValueLayoutDigestV4():
		return fail("slot is not the admitted 8-byte Int")
	case c.Slot.ParamIndex < 0 || c.Slot.FlatSlot < 0 || c.Slot.ParamName == "":
		return fail("slot parameter identity is malformed")
	case c.Slot.FrameBinding != AsyncInoutSuspensionFrameBindingV4:
		return fail("slot frame binding differs")
	case c.Access.CallerExclusion != AsyncInoutSuspensionExclusionV4 ||
		c.Access.AliasProof != AsyncInoutSuspensionAliasProofV4 || c.Access.InoutParams != 1:
		return fail("access exclusion or alias proof differs")
	case c.Lease.LeaseLayout != runtimeabi.AsyncInoutParentLeaseLayoutTextV4 ||
		c.Lease.LeaseFlags != runtimeabi.AsyncInoutLeaseFlagScalarV4 ||
		c.Lease.Leases != 1 || c.Lease.ChildFrames != 1 ||
		c.Lease.GenerationRule != AsyncInoutSuspensionGenerationRuleV4:
		return fail("lease fact is not one SCALAR lease and one child frame")
	case c.Shadow.FrameSlotLayout != runtimeabi.AsyncInoutFrameSlotLayoutTextV4 ||
		c.Shadow.ShadowLayout != runtimeabi.AsyncInoutScalarShadowLayoutTextV4 ||
		c.Shadow.OwnerTokenCount != 0 || c.Shadow.FrameSlotBytes != slotBytes ||
		c.Shadow.FrameSlotBytes != runtimeabi.AsyncInoutScalarSlotBytesV4 ||
		c.Shadow.TokenOffset != tokenOffset ||
		c.Shadow.InitialCopy != AsyncInoutSuspensionInitialCopyV4 ||
		!reflect.DeepEqual(c.Shadow.ChildFrameForbidden,
			AsyncInoutSuspensionChildFrameForbiddenV4):
		return fail("shadow layout differs from the 136-byte scalar slot")
	case c.Terminal.WritebackSites != 1 || c.Shadow.ShadowWrites != 1 ||
		c.Terminal.WritebackSource == "" ||
		c.Terminal.SuccessRule != AsyncInoutSuspensionSuccessRuleV4 ||
		c.Terminal.AbortRule != AsyncInoutSuspensionAbortRuleV4 ||
		c.Terminal.CancellationRule != AsyncInoutSuspensionCancelRuleV4:
		return fail("terminal fact is not exactly one writeback and one abort plan")
	case c.Unwind.UnwindEdge != AsyncInoutSuspensionUnwindEdgeV4 ||
		c.Unwind.ParentRelease != AsyncInoutSuspensionParentReleaseV4:
		return fail("unwind edge differs")
	case c.Carrier.TypedCarrier != runtimeabi.AsyncInoutScalarCarrierLayoutTextV4 ||
		c.Carrier.TypedCarrierDigest != runtimeabi.AsyncInoutScalarCarrierDigestV4() ||
		c.Carrier.CapabilityRule != AsyncInoutSuspensionCapabilityRuleV4:
		return fail("typed carrier or capability rule differs")
	case len(c.Call.Awaits) == 0:
		return fail("call has no suspension point")
	}
	reads, writes, writeSource := 0, 0, ""
	for index, use := range c.Access.Uses {
		switch {
		case index == 0 && use.Kind != AsyncInoutShadowUseInitialV4:
			return fail("first shadow use is not the initial copy")
		case index > 0 && use.Kind == AsyncInoutShadowUseInitialV4:
			return fail("initial copy repeats")
		case index > 0 && use.After != len(c.Call.Awaits):
			return fail("shadow use precedes the last suspension point")
		case use.Kind == AsyncInoutShadowUseReadV4 || use.Kind == AsyncInoutShadowUseReturnV4:
			reads++
		case use.Kind == AsyncInoutShadowUseWriteV4:
			writes++
			writeSource = use.Source
		case use.Kind != AsyncInoutShadowUseInitialV4:
			return fail("unknown shadow use kind " + use.Kind)
		}
	}
	if len(c.Access.Uses) == 0 || reads != c.Shadow.ShadowReads || writes != 1 ||
		writeSource != c.Terminal.WritebackSource {
		return fail("shadow uses do not prove the exact read/write set")
	}
	seen := map[string]bool{}
	for index, await := range c.Call.Awaits {
		if await.Ordinal != index+1 || await.ContinuationID !=
			fmt.Sprintf("%s#resume:%s", c.Call.FunctionID, await.NodeID) {
			return fail("await ordinal or continuation differs")
		}
	}
	for _, leaf := range c.Carrier.PointerLeaves {
		if seen[leaf.ParamName] {
			return fail("pointer leaf " + leaf.ParamName + " has a second lease")
		}
		seen[leaf.ParamName] = true
		if err := asyncInoutLeafRuleV4(c.Call.FunctionID, leaf, len(c.Call.Awaits)); err != nil {
			return err
		}
	}
	return nil
}

func asyncInoutLeafRuleV4(functionID string, leaf AsyncInoutPointerLeafV4, awaits int) error {
	fail := func(reason string) error {
		return fmt.Errorf("async inout suspension v4: pointer leaf %s %s", leaf.ParamName, reason)
	}
	switch {
	case leaf.AwaitOrdinal < 1 || leaf.AwaitOrdinal > awaits:
		return fail("names no suspension point")
	case leaf.OffsetBytes >= leaf.LimitOffsetExclusive ||
		leaf.RequiredUsableBytes != leaf.LimitOffsetExclusive ||
		leaf.LimitOffsetExclusive > asyncInoutSuspensionAddressLimitV4:
		return fail("bounds are malformed")
	case leaf.AccessFlags != AsyncInoutSuspensionPointerReadFlagV4 ||
		leaf.LeaseLayout != AsyncInoutSuspensionPointerLeaseV4:
		return fail("is not one read-only pointer successor lease")
	case leaf.ParamIndex < 0 || leaf.FlatSlot < 0 || leaf.TargetParamIndex < 0:
		return fail("indexes are negative")
	case leaf.SourceLeafDigest != asyncInoutPointerLeafDigestV4(functionID, leaf):
		return fail("source leaf digest differs from the pointer successor formula")
	}
	limit := uint64(0)
	for _, access := range leaf.Accesses {
		if access.Width == 0 || access.Width > leaf.LimitOffsetExclusive ||
			access.Start < leaf.OffsetBytes ||
			access.Start > leaf.LimitOffsetExclusive-access.Width {
			return fail("access violates the bounds rule")
		}
		limit = max(limit, access.Start+access.Width)
	}
	if len(leaf.Accesses) == 0 || limit != leaf.LimitOffsetExclusive {
		return fail("accesses do not prove the exact limit")
	}
	return nil
}

// asyncInoutPointerLeafDigestV4 is the P9 source-leaf digest formula.
func asyncInoutPointerLeafDigestV4(functionID string, leaf AsyncInoutPointerLeafV4) string {
	return asyncInoutPointerLeafDigestPartsV4(functionID, leaf.ParamName, leaf.ParamIndex,
		leaf.FlatSlot, leaf.Target, leaf.TargetSourceBodyDigest, leaf.OffsetBytes,
		leaf.LimitOffsetExclusive)
}

func asyncInoutPointerLeafDigestPartsV4(
	functionID, paramName string,
	paramIndex, flatSlot int,
	target, targetSourceBodyDigest string,
	offset, limit uint64,
) string {
	return runtimeabi.AsyncInoutLeaseDigestTextV4("source_leaf", functionID, paramName,
		fmt.Sprint(paramIndex), fmt.Sprint(flatSlot), target, targetSourceBodyDigest,
		fmt.Sprint(offset), fmt.Sprint(limit))
}

type asyncInoutBuilderV4 struct {
	checked    *CheckedProgram
	functionID string
	source     string
}

func (b *asyncInoutBuilderV4) refuse(code, subject, reason string) *AsyncInoutSuspensionRefusalV4 {
	return &AsyncInoutSuspensionRefusalV4{
		Code:       code,
		FunctionID: b.functionID,
		Source:     b.source,
		Subject:    subject,
		Reason:     reason,
	}
}

func (b *asyncInoutBuilderV4) build() (
	AsyncInoutSuspensionCertificateV4,
	*AsyncInoutSuspensionRefusalV4,
) {
	none := AsyncInoutSuspensionCertificateV4{}
	if b.checked == nil {
		return none, b.refuse(AsyncInoutSuspensionRefusalPredecessorV4, "checked",
			"checked program is nil")
	}
	if refusal := b.predecessor(); refusal != nil {
		return none, refusal
	}
	fn, ok := asyncNativeCheckedFunctionV3(b.checked, b.functionID)
	if !ok || fn.Decl == nil {
		return none, b.refuse(AsyncInoutSuspensionRefusalPredecessorV4, "function",
			"checked named source body is unavailable")
	}
	b.source = frontend.FormatPos(fn.Decl.Pos)
	sig := b.checked.FuncSigs[b.functionID]
	contractDigest, err := FunctionContractDigest(b.functionID, sig)
	if err != nil {
		return none, b.refuse(AsyncInoutSuspensionRefusalPredecessorV4, "contract", err.Error())
	}
	collector := asyncNativeSourceCollectorV3{
		checked:          b.checked,
		fn:               fn,
		sig:              sig,
		descriptorByType: asyncNativeDescriptorByTypeV3(b.checked.FuncSigs),
	}
	collector.recordEntryFacts()
	if err := collector.walkStmts(fn.Decl.Body, nil); err != nil {
		return none, b.refuse(AsyncInoutSuspensionRefusalPredecessorV4, "collector", err.Error())
	}
	bodyDigest, err := asyncNativeSourceBodyDigestV3(fn.Decl.Body, collector.nodeKinds)
	if err != nil {
		return none, b.refuse(AsyncInoutSuspensionRefusalPredecessorV4, "body", err.Error())
	}
	root := asyncInoutRootV4{builder: b, sig: sig, awaitSites: collector.awaits}
	if refusal := root.bindParams(); refusal != nil {
		return none, refusal
	}
	if refusal := root.walk(fn.Decl.Body); refusal != nil {
		return none, refusal
	}

	certificate := AsyncInoutSuspensionCertificateV4{
		Schema:                   AsyncInoutSuspensionCertificateSchemaV4,
		Status:                   runtimeabi.AsyncInoutLeaseStatusV4,
		Selection:                runtimeabi.AsyncInoutLeaseSelectionV4,
		ContractProjectionDigest: runtimeabi.AsyncInoutLeaseProjectionDigestV4(),
		PredecessorCode:          AsyncInoutSuspensionPredecessorCodeV4,
	}
	certificate.Call = AsyncInoutCallFactV4{
		FunctionID:             b.functionID,
		Module:                 fn.Module,
		SourceBodyDigest:       bodyDigest,
		FunctionContractDigest: contractDigest,
		Awaits:                 root.awaits,
	}
	certificate.Slot = AsyncInoutSlotFactV4{
		ParamName:         root.inoutName,
		ParamIndex:        root.inoutIndex,
		FlatSlot:          root.inoutSlot,
		ValueType:         "Int",
		ValueBytes:        runtimeabi.AsyncInoutScalarValueBytesV4,
		ValueAlignment:    runtimeabi.AsyncInoutScalarValueAlignmentV4,
		ValueLayoutDigest: runtimeabi.AsyncInoutScalarValueLayoutDigestV4(),
		FrameBinding:      AsyncInoutSuspensionFrameBindingV4,
	}
	certificate.Slot.SourceSlotDigest = runtimeabi.AsyncInoutLeaseDigestTextV4("source_slot",
		b.functionID, root.inoutName, fmt.Sprint(root.inoutIndex), fmt.Sprint(root.inoutSlot),
		certificate.Slot.ValueType, certificate.Slot.ValueLayoutDigest, bodyDigest)
	certificate.Access = AsyncInoutAccessFactV4{
		Uses:            root.uses,
		CallerExclusion: AsyncInoutSuspensionExclusionV4,
		AliasProof:      AsyncInoutSuspensionAliasProofV4,
		InoutParams:     1,
	}
	certificate.Lease = AsyncInoutLeaseFactV4{
		LeaseLayout:    runtimeabi.AsyncInoutParentLeaseLayoutTextV4,
		LeaseFlags:     runtimeabi.AsyncInoutLeaseFlagScalarV4,
		Leases:         1,
		ChildFrames:    1,
		GenerationRule: AsyncInoutSuspensionGenerationRuleV4,
	}
	tokenOffset, _ := runtimeabi.AsyncInoutFrameSlotTokenOffsetV4(certificate.Slot.ValueBytes)
	certificate.Shadow = AsyncInoutShadowFactV4{
		FrameSlotLayout: runtimeabi.AsyncInoutFrameSlotLayoutTextV4,
		ShadowLayout:    runtimeabi.AsyncInoutScalarShadowLayoutTextV4,
		FrameSlotBytes:  runtimeabi.AsyncInoutScalarSlotBytesV4,
		TokenOffset:     tokenOffset,
		InitialCopy:     AsyncInoutSuspensionInitialCopyV4,
		ChildFrameForbidden: append([]string(nil),
			AsyncInoutSuspensionChildFrameForbiddenV4...),
		ShadowReads:  root.reads,
		ShadowWrites: root.writes,
	}
	for index := range root.leaves {
		root.leaves[index].SourceLeafDigest = asyncInoutPointerLeafDigestV4(b.functionID,
			root.leaves[index])
	}
	cleanupParts := []string{"cleanup_plan", certificate.Slot.SourceSlotDigest,
		"clear_shadow_before_CLOSED", "owner_token_count=0"}
	for _, leaf := range root.leaves {
		cleanupParts = append(cleanupParts, "pointer_leaf="+leaf.SourceLeafDigest)
	}
	certificate.Terminal = AsyncInoutTerminalFactV4{
		WritebackSource:   root.writeSource,
		WritebackSites:    root.writes,
		SuccessRule:       AsyncInoutSuspensionSuccessRuleV4,
		AbortRule:         AsyncInoutSuspensionAbortRuleV4,
		CancellationRule:  AsyncInoutSuspensionCancelRuleV4,
		CleanupPlanDigest: runtimeabi.AsyncInoutLeaseDigestTextV4(cleanupParts...),
	}
	certificate.Unwind = AsyncInoutUnwindFactV4{
		UnwindEdge:    AsyncInoutSuspensionUnwindEdgeV4,
		ParentRelease: AsyncInoutSuspensionParentReleaseV4,
	}
	certificate.Carrier = AsyncInoutCarrierFactV4{
		PointerLeaves:      root.leaves,
		TypedCarrier:       runtimeabi.AsyncInoutScalarCarrierLayoutTextV4,
		TypedCarrierDigest: runtimeabi.AsyncInoutScalarCarrierDigestV4(),
		CapabilityParam:    root.capName,
		CapabilityRule:     AsyncInoutSuspensionCapabilityRuleV4,
	}
	continuation := []string{"continuation", b.functionID}
	for _, await := range root.awaits {
		continuation = append(continuation, await.ContinuationID)
	}
	continuation = append(continuation,
		"parent_lease="+runtimeabi.AsyncInoutParentLeaseLayoutTextV4,
		"frame_slot="+runtimeabi.AsyncInoutFrameSlotLayoutTextV4,
		"carrier="+certificate.Carrier.TypedCarrierDigest)
	certificate.Call.ContinuationLayoutDigest = runtimeabi.AsyncInoutLeaseDigestTextV4(
		continuation...)
	certificate.Digest, err = asyncInoutCertificateDigestV4(certificate)
	if err != nil {
		return none, b.refuse(AsyncInoutSuspensionRefusalPredecessorV4, "digest", err.Error())
	}
	return certificate, nil
}

// predecessor admits only an ASYNCV3P1110 root. P9 pointer roots stay with the
// pointer successor and are never certified here.
func (b *asyncInoutBuilderV4) predecessor() *AsyncInoutSuspensionRefusalV4 {
	_, err := BuildAsyncNativeAdmissionCertificateV3(b.checked, b.functionID)
	if err == nil {
		return b.refuse(AsyncInoutSuspensionRefusalScopeV4, "predecessor",
			"P1 admits the root without an inout lease")
	}
	var predecessor *AsyncNativeAdmissionRefusalV3
	if !errors.As(err, &predecessor) {
		return b.refuse(AsyncInoutSuspensionRefusalPredecessorV4, "predecessor", err.Error())
	}
	b.source = predecessor.Source
	code, reason := AsyncInoutSuspensionRefusalPredecessorV4, predecessor.Reason
	switch predecessor.Code {
	case AsyncInoutSuspensionPredecessorCodeV4:
		return nil
	case AsyncInoutSuspensionPointerRootCodeV4:
		code = AsyncInoutSuspensionRefusalPointerRootsV4
		reason = "corpus_unchanged=19,20,21,22: the pointer successor owns the root"
	case "ASYNCV3P1003":
		code = AsyncInoutSuspensionRefusalScopeV4
		reason = "an inout call without a suspension point needs no lease"
	}
	refusal := b.refuse(code, "predecessor", reason)
	refusal.PredecessorCode = predecessor.Code
	return refusal
}

type asyncInoutRootV4 struct {
	builder     *asyncInoutBuilderV4
	sig         FuncSig
	awaitSites  []AsyncNativeAwaitSiteV3
	inoutName   string
	inoutIndex  int
	inoutSlot   int
	capName     string
	caps        map[string]bool
	ptrParams   map[string]int
	ptrSlots    map[string]int
	leased      map[string]bool
	awaitStmts  int
	awaits      []AsyncInoutAwaitV4
	leaves      []AsyncInoutPointerLeafV4
	uses        []AsyncInoutShadowUseV4
	reads       int
	writes      int
	writeSource string
	returned    bool
}

func (r *asyncInoutRootV4) refuse(code, subject, reason string) *AsyncInoutSuspensionRefusalV4 {
	return r.builder.refuse(code, subject, reason)
}

func (r *asyncInoutRootV4) bindParams() *AsyncInoutSuspensionRefusalV4 {
	checked := r.builder.checked
	r.caps, r.ptrParams, r.ptrSlots = map[string]bool{}, map[string]int{}, map[string]int{}
	r.leased, r.inoutIndex = map[string]bool{}, -1
	flat := 0
	for index, name := range r.sig.ParamNames {
		if index >= len(r.sig.ParamTypes) {
			return r.refuse(AsyncInoutSuspensionRefusalScopeV4, "param:"+name,
				"parameter type is unavailable")
		}
		typeName, ownership := r.sig.ParamTypes[index], ""
		if index < len(r.sig.ParamOwnership) {
			ownership = r.sig.ParamOwnership[index]
		}
		switch {
		case ownership == "inout" && r.inoutIndex >= 0:
			return r.refuse(AsyncInoutSuspensionRefusalSecondInoutV4, "param:"+name,
				"a second inout range needs a disjointness proof this version lacks")
		case ownership == "inout" && !asyncInoutIsIntV4(typeName):
			return r.refuse(AsyncInoutSuspensionRefusalInoutTypeV4, "param:"+name,
				"inout "+typeName+" needs a later successor with an exact shadow, "+
					"owner-token, cleanup, and rollback plan")
		case ownership == "inout":
			r.inoutName, r.inoutIndex, r.inoutSlot = name, index, flat
		case typeName == "ptr" && (ownership == "" || ownership == "borrow"):
			r.ptrParams[name], r.ptrSlots[name] = index, flat
		case typeName == "cap.mem":
			r.caps[name] = true
			r.capName = name
		case asyncInoutIsIntV4(typeName) && ownership == "":
		default:
			return r.refuse(AsyncInoutSuspensionRefusalScopeV4, "param:"+name,
				"parameter "+ownership+" "+typeName+" is outside the P10 shape")
		}
		flat += asyncPointerLeaseSlotCountV4(checked, typeName)
	}
	switch {
	case r.inoutIndex < 0:
		return r.refuse(AsyncInoutSuspensionRefusalScopeV4, "params", "root has no inout parameter")
	case len(r.caps) > 1:
		return r.refuse(AsyncInoutSuspensionRefusalCapabilityV4, "params",
			"more than one cap.mem parameter")
	case !asyncInoutIsIntV4(r.sig.ReturnType) || r.sig.ThrowsType != "":
		return r.refuse(AsyncInoutSuspensionRefusalCarrierV4, "return",
			"the result is not the canonical nonthrowing Int slot")
	}
	for _, site := range r.awaitSites {
		if site.TargetRequiresMemoryDomain && r.capName == "" {
			return r.refuse(AsyncInoutSuspensionRefusalCapabilityV4, "await:"+site.Target,
				"memory await target without an entry cap.mem parameter")
		}
	}
	if len(r.awaitSites) == 0 {
		return r.refuse(AsyncInoutSuspensionRefusalScopeV4, "await",
			"an inout call without a suspension point needs no lease")
	}
	return nil
}

func (r *asyncInoutRootV4) mentions(expr frontend.Expr, name string) bool {
	found := false
	asyncPointerLeaseIdentsV4(expr, func(ident string) {
		if ident == name {
			found = true
		}
	})
	return found
}

func (r *asyncInoutRootV4) mentionsPointer(expr frontend.Expr) string {
	found := ""
	asyncPointerLeaseIdentsV4(expr, func(ident string) {
		if _, ok := r.ptrParams[ident]; ok && found == "" {
			found = ident
		}
	})
	return found
}

func (r *asyncInoutRootV4) awaitCall(stmt frontend.Stmt) (*frontend.LetStmt, frontend.Expr) {
	let, ok := stmt.(*frontend.LetStmt)
	if !ok {
		return nil, nil
	}
	switch value := let.Value.(type) {
	case *frontend.AwaitExpr:
		return let, value.X
	case *frontend.TryExpr:
		if await, ok := value.X.(*frontend.AwaitExpr); ok {
			return let, await
		}
	}
	return nil, nil
}

// walk proves the exact top-level statement order: every await is a
// top-level immutable let, the slot is untouched before the last one, then
// exactly one plain writeback and one final return.
func (r *asyncInoutRootV4) walk(body []frontend.Stmt) *AsyncInoutSuspensionRefusalV4 {
	for _, stmt := range body {
		if let, _ := r.awaitCall(stmt); let != nil {
			r.awaitStmts++
		}
	}
	if r.awaitStmts != len(r.awaitSites) {
		return r.refuse(AsyncInoutSuspensionRefusalScopeV4, "await",
			"a suspension point is not one top-level let binding")
	}
	r.uses = []AsyncInoutShadowUseV4{{Kind: AsyncInoutShadowUseInitialV4,
		Source: r.builder.source}}
	seenAwaits := 0
	for index, stmt := range body {
		if r.returned {
			return r.refuse(AsyncInoutSuspensionRefusalScopeV4, "body",
				"statement after the final return")
		}
		if let, operand := r.awaitCall(stmt); let != nil {
			seenAwaits++
			if refusal := r.await(let, operand, seenAwaits); refusal != nil {
				return refusal
			}
			continue
		}
		if refusal := r.stmt(stmt, seenAwaits, index == len(body)-1); refusal != nil {
			return refusal
		}
	}
	if r.writes == 0 {
		return r.refuse(AsyncInoutSuspensionRefusalWritebackV4, "writeback",
			"the inout slot has no writeback site")
	}
	if !r.returned {
		return r.refuse(AsyncInoutSuspensionRefusalScopeV4, "return",
			"the root has no final top-level return")
	}
	return nil
}

func (r *asyncInoutRootV4) await(
	let *frontend.LetStmt,
	operand frontend.Expr,
	ordinal int,
) *AsyncInoutSuspensionRefusalV4 {
	site := r.awaitSites[ordinal-1]
	if _, ok := let.Value.(*frontend.TryExpr); ok {
		return r.refuse(AsyncInoutSuspensionRefusalCarrierV4, "await:"+let.Name,
			"a throwing await needs a typed error carrier this version lacks")
	}
	call, ok := operand.(*frontend.CallExpr)
	if !ok {
		return r.refuse(AsyncInoutSuspensionRefusalScopeV4, "await:"+let.Name,
			fmt.Sprintf("await operand %T is not a direct call", operand))
	}
	targetSig, ok := r.builder.checked.FuncSigs[site.Target]
	if !ok {
		return r.refuse(AsyncInoutSuspensionRefusalScopeV4, "await:"+site.Target,
			"await target has no checked signature")
	}
	for index, ownership := range targetSig.ParamOwnership {
		if ownership == "inout" {
			return r.refuse(AsyncInoutSuspensionRefusalNestedInoutV4,
				"await:"+site.Target+":param:"+fmt.Sprint(index),
				"a nested inout range has no exact shadow and rollback plan")
		}
	}
	if r.mentions(call, r.inoutName) {
		return r.refuse(AsyncInoutSuspensionRefusalAccessV4, "await:"+let.Name,
			AsyncInoutSuspensionExclusionV4+": the slot is read before suspension")
	}
	if let.Mutable {
		return r.refuse(AsyncInoutSuspensionRefusalEscapeV4, "await:"+let.Name,
			"a mutable await result binding can be overwritten")
	}
	if targetSig.ThrowsType != "" || !asyncInoutIsIntV4(targetSig.ReturnType) {
		return r.refuse(AsyncInoutSuspensionRefusalCarrierV4, "await:"+site.Target,
			"the child result is not the canonical nonthrowing Int slot")
	}
	constants := map[int]uint64{}
	leafParam, leafTarget := "", -1
	for index, arg := range call.Args {
		ident, isIdent := arg.(*frontend.IdentExpr)
		switch {
		case isIdent && r.caps[ident.Name]:
		case isIdent && r.ptrParams[ident.Name] >= 0 && r.isPtr(ident.Name):
			if leafParam != "" {
				return r.refuse(AsyncInoutSuspensionRefusalPointerLeafV4, "await:"+let.Name,
					"one await passes more than one pointer leaf")
			}
			if r.leased[ident.Name] {
				return r.refuse(AsyncInoutSuspensionRefusalPointerLeafV4, "leaf:"+ident.Name,
					"a second pointer lease on one parameter")
			}
			if index >= len(targetSig.ParamTypes) || targetSig.ParamTypes[index] != "ptr" {
				return r.refuse(AsyncInoutSuspensionRefusalPointerLeafV4, "leaf:"+ident.Name,
					"the pointer leaf does not reach a ptr child parameter")
			}
			leafParam, leafTarget = ident.Name, index
		default:
			value, ok := asyncPointerLeaseConstantV4(arg, nil)
			if !ok {
				return r.refuse(AsyncInoutSuspensionRefusalPointerLeafV4, "await:"+let.Name,
					fmt.Sprintf("await argument %d is not a ptr leaf, constant, or cap.mem",
						index))
			}
			constants[index] = value
		}
	}
	r.awaits = append(r.awaits, AsyncInoutAwaitV4{
		Ordinal:                ordinal,
		NodeID:                 site.NodeID,
		Source:                 site.Source,
		Target:                 site.Target,
		TargetSourceBodyDigest: site.TargetSourceBodyDigest,
		TargetFunctionContract: site.TargetFunctionContract,
		ResultName:             let.Name,
		ContinuationID:         r.builder.functionID + "#resume:" + site.NodeID,
	})
	if leafParam == "" {
		return nil
	}
	accesses, refusal := r.childAccesses(site.Target, targetSig, leafTarget, constants)
	if refusal != nil {
		return refusal
	}
	limit := uint64(0)
	for _, access := range accesses {
		limit = max(limit, access.Start+access.Width)
	}
	if limit > asyncInoutSuspensionAddressLimitV4 {
		return r.refuse(AsyncInoutSuspensionRefusalPointerLeafV4, "leaf:"+leafParam,
			"the leaf limit exceeds the address bound")
	}
	r.leased[leafParam] = true
	r.leaves = append(r.leaves, AsyncInoutPointerLeafV4{
		ParamName:              leafParam,
		ParamIndex:             r.ptrParams[leafParam],
		FlatSlot:               r.ptrSlots[leafParam],
		AwaitOrdinal:           ordinal,
		Target:                 site.Target,
		TargetParamIndex:       leafTarget,
		TargetSourceBodyDigest: site.TargetSourceBodyDigest,
		OffsetBytes:            0,
		LimitOffsetExclusive:   limit,
		RequiredUsableBytes:    limit,
		AccessFlags:            AsyncInoutSuspensionPointerReadFlagV4,
		Accesses:               accesses,
		LeaseLayout:            AsyncInoutSuspensionPointerLeaseV4,
	})
	return nil
}

// asyncInoutIsIntV4 accepts the source and checked spellings of Int.
func asyncInoutIsIntV4(typeName string) bool {
	return typeName == "Int" || typeName == "i32"
}

func (r *asyncInoutRootV4) isPtr(name string) bool {
	_, ok := r.ptrParams[name]
	return ok
}

// stmt classifies one non-await top-level statement.
func (r *asyncInoutRootV4) stmt(
	stmt frontend.Stmt,
	seenAwaits int,
	last bool,
) *AsyncInoutSuspensionRefusalV4 {
	tracked := func(name string) bool { return name == r.inoutName }
	beforeLast := seenAwaits < len(r.awaitSites)
	if name := r.stmtMentionsPointer(stmt); name != "" {
		return r.refuse(AsyncInoutSuspensionRefusalPointerLeafV4, "leaf:"+name,
			"the pointer leaf is used outside an await argument")
	}
	switch stmt := stmt.(type) {
	case *frontend.LetStmt:
		if asyncPointerLeaseStoresCapV4(stmt.Value, r.caps) {
			return r.refuse(AsyncInoutSuspensionRefusalCapabilityV4, "let:"+stmt.Name,
				"cap.mem would be stored in the child frame")
		}
		if asyncPointerLeaseHasOpaqueV4(stmt.Value) {
			return r.refuse(AsyncInoutSuspensionRefusalEscapeV4, "let:"+stmt.Name,
				"an opaque value can capture the inout slot")
		}
		if !r.mentions(stmt.Value, r.inoutName) {
			return nil
		}
		if beforeLast {
			return r.refuse(AsyncInoutSuspensionRefusalAccessV4, "let:"+stmt.Name,
				AsyncInoutSuspensionExclusionV4+": the slot is read while suspended")
		}
		r.addUse(AsyncInoutShadowUseReadV4, stmt.At, seenAwaits)
		return nil
	case *frontend.AssignStmt:
		ident, ok := stmt.Target.(*frontend.IdentExpr)
		if !ok || ident.Name != r.inoutName {
			if asyncPointerLeaseStmtMentionsV4(stmt, tracked) {
				return r.refuse(AsyncInoutSuspensionRefusalEscapeV4, "assign",
					"the inout slot flows into another assignment")
			}
			return r.refuse(AsyncInoutSuspensionRefusalScopeV4, "assign",
				"assignment outside the inout slot is outside the P10 shape")
		}
		switch {
		case beforeLast:
			return r.refuse(AsyncInoutSuspensionRefusalAccessV4, "assign:"+ident.Name,
				AsyncInoutSuspensionExclusionV4+": the slot is written while suspended")
		case stmt.Op != 0 || stmt.CompoundValue != nil:
			return r.refuse(AsyncInoutSuspensionRefusalWritebackV4, "assign:"+ident.Name,
				"a compound writeback reads the slot inside the store")
		case r.writes > 0:
			return r.refuse(AsyncInoutSuspensionRefusalWritebackV4, "assign:"+ident.Name,
				"a second writeback site")
		case r.mentions(stmt.Value, r.inoutName):
			return r.refuse(AsyncInoutSuspensionRefusalWritebackV4, "assign:"+ident.Name,
				"the writeback value reads the slot it replaces")
		case asyncPointerLeaseStoresCapV4(stmt.Value, r.caps) ||
			asyncPointerLeaseHasOpaqueV4(stmt.Value):
			return r.refuse(AsyncInoutSuspensionRefusalCapabilityV4, "assign:"+ident.Name,
				"the writeback value carries capability or opaque authority")
		}
		r.writes++
		r.writeSource = frontend.FormatPos(stmt.At)
		r.addUse(AsyncInoutShadowUseWriteV4, stmt.At, seenAwaits)
		return nil
	case *frontend.ReturnStmt:
		if !last {
			return r.refuse(AsyncInoutSuspensionRefusalScopeV4, "return",
				"a return before the end of the root")
		}
		if asyncPointerLeaseHasOpaqueV4(stmt.Value) ||
			asyncPointerLeaseStoresCapV4(stmt.Value, r.caps) {
			return r.refuse(AsyncInoutSuspensionRefusalEscapeV4, "return",
				"the result carries opaque or capability authority")
		}
		if r.mentions(stmt.Value, r.inoutName) {
			r.addUse(AsyncInoutShadowUseReturnV4, stmt.At, seenAwaits)
		}
		r.returned = true
		return nil
	}
	if asyncPointerLeaseStmtMentionsV4(stmt, tracked) {
		return r.refuse(AsyncInoutSuspensionRefusalEscapeV4, fmt.Sprintf("%T", stmt),
			"a nested or conditional statement reaches the inout slot")
	}
	return r.refuse(AsyncInoutSuspensionRefusalScopeV4, fmt.Sprintf("%T", stmt),
		"statement kind is outside the P10 shape")
}

func (r *asyncInoutRootV4) addUse(kind string, at frontend.Position, after int) {
	r.uses = append(r.uses, AsyncInoutShadowUseV4{Kind: kind, Source: frontend.FormatPos(at),
		After: after})
	if kind != AsyncInoutShadowUseWriteV4 {
		r.reads++
	}
}

func (r *asyncInoutRootV4) stmtMentionsPointer(stmt frontend.Stmt) string {
	found := ""
	asyncPointerLeaseStmtMentionsV4(stmt, func(name string) bool {
		if r.isPtr(name) && found == "" {
			found = name
		}
		return r.isPtr(name)
	})
	return found
}

// childAccesses proves that the child only reads the leaf through checked
// constant derivations, and returns every read.
func (r *asyncInoutRootV4) childAccesses(
	target string,
	sig FuncSig,
	leafIndex int,
	constants map[int]uint64,
) ([]AsyncInoutPointerAccessV4, *AsyncInoutSuspensionRefusalV4) {
	fn, ok := asyncNativeCheckedFunctionV3(r.builder.checked, target)
	if !ok || fn.Decl == nil || leafIndex >= len(sig.ParamNames) {
		return nil, r.refuse(AsyncInoutSuspensionRefusalPointerLeafV4, "target:"+target,
			"the child source body is unavailable")
	}
	walk := asyncInoutChildWalkV4{root: r, target: target,
		pointers: map[string]uint64{sig.ParamNames[leafIndex]: 0}, constants: map[string]uint64{}}
	for index, value := range constants {
		if index < len(sig.ParamNames) {
			walk.constants[sig.ParamNames[index]] = value
		}
	}
	if refusal := walk.stmts(fn.Decl.Body); refusal != nil {
		return nil, refusal
	}
	if len(walk.accesses) == 0 {
		return nil, r.refuse(AsyncInoutSuspensionRefusalPointerLeafV4, "target:"+target,
			"no checked child access proves the leaf bounds")
	}
	return walk.accesses, nil
}

type asyncInoutChildWalkV4 struct {
	root      *asyncInoutRootV4
	target    string
	pointers  map[string]uint64
	constants map[string]uint64
	accesses  []AsyncInoutPointerAccessV4
}

func (w *asyncInoutChildWalkV4) refuse(reason string) *AsyncInoutSuspensionRefusalV4 {
	return w.root.refuse(AsyncInoutSuspensionRefusalPointerLeafV4, "target:"+w.target, reason)
}

func (w *asyncInoutChildWalkV4) mentions(expr frontend.Expr) bool {
	found := false
	asyncPointerLeaseIdentsV4(expr, func(name string) {
		if _, ok := w.pointers[name]; ok {
			found = true
		}
	})
	return found
}

func (w *asyncInoutChildWalkV4) stmts(stmts []frontend.Stmt) *AsyncInoutSuspensionRefusalV4 {
	for _, stmt := range stmts {
		var value frontend.Expr
		name := ""
		switch stmt := stmt.(type) {
		case *frontend.UnsafeStmt:
			if refusal := w.stmts(stmt.Body); refusal != nil {
				return refusal
			}
			continue
		case *frontend.LetStmt:
			value, name = stmt.Value, stmt.Name
		case *frontend.ReturnStmt:
			value = stmt.Value
		case *frontend.ExprStmt:
			value = stmt.Expr
		default:
			if asyncPointerLeaseStmtMentionsV4(stmt, func(name string) bool {
				_, ok := w.pointers[name]
				return ok
			}) {
				return w.refuse(fmt.Sprintf("%T uses the leaf outside a checked access", stmt))
			}
			continue
		}
		if refusal := w.expr(value, name); refusal != nil {
			return refusal
		}
	}
	return nil
}

func (w *asyncInoutChildWalkV4) expr(
	value frontend.Expr,
	name string,
) *AsyncInoutSuspensionRefusalV4 {
	if _, ok := value.(*frontend.AwaitExpr); ok {
		return w.refuse("the child suspends again while holding the leaf")
	}
	call, ok := value.(*frontend.CallExpr)
	if !ok || !w.mentions(value) {
		if w.mentions(value) {
			return w.refuse("the leaf escapes the child through a non-access expression")
		}
		return nil
	}
	pointerArg := func() (uint64, bool) {
		if len(call.Args) == 0 {
			return 0, false
		}
		ident, ok := call.Args[0].(*frontend.IdentExpr)
		if !ok {
			return 0, false
		}
		offset, ok := w.pointers[ident.Name]
		return offset, ok
	}
	for _, arg := range call.Args[min(1, len(call.Args)):] {
		if w.mentions(arg) {
			return w.refuse("the leaf is passed as a non-pointer argument")
		}
	}
	switch {
	case call.Name == "core.ptr_add" && name != "" && len(call.Args) == 3:
		base, ok := pointerArg()
		offset, constant := asyncPointerLeaseConstantV4(call.Args[1], w.constants)
		if !ok || !constant {
			return w.refuse("the leaf derivation is not one checked constant offset")
		}
		w.pointers[name] = base + offset
		return nil
	case strings.HasPrefix(call.Name, "core.store_"):
		return w.refuse("a pointer write range needs an inout disjointness proof")
	case strings.HasPrefix(call.Name, "core.load_") && asyncPointerLeaseWidthV4(call.Name) > 0:
		start, ok := pointerArg()
		if !ok {
			return w.refuse("the access pointer is not a checked derivation")
		}
		w.accesses = append(w.accesses, AsyncInoutPointerAccessV4{Start: start,
			Width: asyncPointerLeaseWidthV4(call.Name)})
		return nil
	}
	return w.refuse("the leaf reaches call " + call.Name)
}

func asyncInoutCertificateDigestV4(
	certificate AsyncInoutSuspensionCertificateV4,
) (string, error) {
	certificate.Digest = ""
	raw, err := json.Marshal(certificate)
	if err != nil {
		return "", fmt.Errorf("async inout suspension v4: certificate digest: %w", err)
	}
	return runtimeabi.AsyncInoutLeaseDigestTextV4(string(raw)), nil
}
