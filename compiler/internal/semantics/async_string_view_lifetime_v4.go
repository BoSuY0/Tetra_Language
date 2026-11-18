package semantics

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"

	"tetra_language/compiler/internal/callabi"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/runtimeabi"
)

// The D4-P7 String-view lifetime certificate of
// async_task_typed_carriers_successor_v4.md section 6 for sets 10 and 11. It is
// checked-source evidence over the P1 refusal ASYNCV3P1107 only. A static view
// needs no lease. A parent view births one checked lease and retains the parent
// frame and its dependency chain until every reader and the lease end. The
// certificate admits no source, selects no runtime, and lifts neither
// ASYNCV2001 nor ASYNCV1001.
const (
	AsyncStringViewLifetimeSchemaV4 = "tetra.async-string-view-lifetime-certificate.v4"

	AsyncStringViewRefusalPredecessorV4   = "ASYNCV4P7001"
	AsyncStringViewRefusalScalarRouteV4   = "ASYNCV4P7002"
	AsyncStringViewRefusalCarrierV4       = "ASYNCV4P7003"
	AsyncStringViewRefusalInventedOwnerV4 = "ASYNCV4P7004"
	AsyncStringViewRefusalCallerLocalV4   = "ASYNCV4P7005"
	AsyncStringViewRefusalRawPointerV4    = "ASYNCV4P7006"
	AsyncStringViewRefusalNearbyFrameV4   = "ASYNCV4P7007"
	AsyncStringViewRefusalMatchingBytesV4 = "ASYNCV4P7008"
	AsyncStringViewRefusalEarlyReleaseV4  = "ASYNCV4P7009"
	AsyncStringViewRefusalUnprovenV4      = "ASYNCV4P7010"
	AsyncStringViewRefusalMixedV4         = "ASYNCV4P7011"
	AsyncStringViewRefusalEscapeV4        = "ASYNCV4P7012"
	AsyncStringViewRefusalGenericArgV4    = "ASYNCV4P7013"
	AsyncStringViewRefusalReaderV4        = "ASYNCV4P7014"
	AsyncStringViewRefusalErrorTypeV4     = "ASYNCV4P7015"
	AsyncStringViewRefusalCertificateV4   = "ASYNCV4P7016"

	// AsyncStringViewProofStaticLiteralV4 is a view of an immutable String
	// literal in the static mapping.
	AsyncStringViewProofStaticLiteralV4 = "static_literal"
	// AsyncStringViewProofParentParamV4 is a view of a String parameter that
	// the awaiting frame retains.
	AsyncStringViewProofParentParamV4 = "parent_param"
)

// AsyncStringViewLifetimeRefusalV4 is a typed refusal. PredecessorCode is the
// P1 refusal it maps, when the refusal comes from the predecessor certificate.
type AsyncStringViewLifetimeRefusalV4 struct {
	Code            string
	FunctionID      string
	Source          string
	Subject         string
	Reason          string
	PredecessorCode string
}

func (r *AsyncStringViewLifetimeRefusalV4) Error() string {
	return fmt.Sprintf("%s: %s async String-view lifetime certificate for %q refused at %s: %s",
		r.Source, r.Code, r.FunctionID, r.Subject, r.Reason)
}

type AsyncStringViewLifetimeCertificateV4 struct {
	Schema                 string                         `json:"schema"`
	Status                 string                         `json:"status"`
	Selection              string                         `json:"selection"`
	CarrierContract        string                         `json:"carrier_contract"`
	FunctionID             string                         `json:"function_id"`
	Module                 string                         `json:"module,omitempty"`
	PredecessorSchema      string                         `json:"predecessor_schema"`
	PredecessorRefusal     string                         `json:"predecessor_refusal"`
	SourceBodyDigest       string                         `json:"source_body_digest"`
	FunctionContractDigest string                         `json:"function_contract_digest"`
	RequiresMemoryDomain   bool                           `json:"requires_memory_domain"`
	LogicalCallABIDigest   string                         `json:"logical_call_abi_digest"`
	Error                  *AsyncStringViewErrorCarrierV4 `json:"error,omitempty"`
	AwaitSites             []AsyncStringViewAwaitSiteV4   `json:"await_sites"`
	Digest                 string                         `json:"digest"`
}

// AsyncStringViewProofSourceV4 is the lifetime proof of one view. TargetParam
// is the target parameter that carries the view, or -1 for a target literal.
type AsyncStringViewProofSourceV4 struct {
	Kind        string `json:"kind"`
	Parent      string `json:"parent,omitempty"`
	TargetParam int    `json:"target_param"`
	Source      string `json:"source"`
}

// AsyncStringViewAwaitSiteV4 binds one await to its String-view carrier, its
// lifetime proof, its lease, its readers, and the retained chain.
type AsyncStringViewAwaitSiteV4 struct {
	NodeID                 string                                    `json:"node_id"`
	Source                 string                                    `json:"source"`
	GuardIDs               []string                                  `json:"guard_ids,omitempty"`
	Target                 string                                    `json:"target"`
	TargetFunctionContract string                                    `json:"target_contract"`
	GenericArgs            []string                                  `json:"generic_args,omitempty"`
	TryAwait               bool                                      `json:"try_await"`
	Carrier                runtimeabi.AsyncStringViewCarrierLayoutV4 `json:"carrier"`
	Error                  *AsyncStringViewErrorCarrierV4            `json:"error,omitempty"`
	ViewKind               runtimeabi.AsyncStringViewKindV4          `json:"view_kind"`
	Proof                  AsyncStringViewProofSourceV4              `json:"proof"`
	LeaseID                string                                    `json:"lease_id,omitempty"`
	LeaseBirths            int                                       `json:"lease_births"`
	Readers                []string                                  `json:"readers"`
	RetainedChain          []string                                  `json:"chain,omitempty"`
}

// Throwing reports whether the certified function has a checked error carrier.
func (c AsyncStringViewLifetimeCertificateV4) Throwing() bool {
	return c.Error != nil
}

// BuildAsyncStringViewLifetimeCertificateV4 certifies one checked set-10 or
// set-11 Task whose every await yields a String-view carrier with a static or
// retained-parent lifetime proof. Every other shape is refused.
func BuildAsyncStringViewLifetimeCertificateV4(
	checked *CheckedProgram,
	functionID string,
) (AsyncStringViewLifetimeCertificateV4, error) {
	var none AsyncStringViewLifetimeCertificateV4
	if checked == nil {
		return none, fmt.Errorf("async string view lifetime v4: checked program is nil")
	}
	_, err := BuildAsyncNativeAdmissionCertificateV3(checked, functionID)
	if err == nil {
		fn, _ := asyncNativeCheckedFunctionV3(checked, functionID)
		return none, &AsyncStringViewLifetimeRefusalV4{
			Code:       AsyncStringViewRefusalScalarRouteV4,
			FunctionID: functionID,
			Source:     frontend.FormatPos(fn.Decl.Pos),
			Subject:    "function",
			Reason:     "the v3 scalar certificate already covers this Task",
		}
	}
	var predecessor *AsyncNativeAdmissionRefusalV3
	if !errors.As(err, &predecessor) {
		return none, fmt.Errorf("async string view lifetime v4: predecessor: %w", err)
	}
	if predecessor.Code != "ASYNCV3P1107" {
		return none, asyncStringViewPredecessorRefusalV4(predecessor)
	}

	fn, _ := asyncNativeCheckedFunctionV3(checked, functionID)
	sig := checked.FuncSigs[functionID]
	contractDigest, err := FunctionContractDigest(functionID, sig)
	if err != nil {
		return none, fmt.Errorf("async string view lifetime v4: function %q contract: %w",
			functionID, err)
	}
	requiresMemory := asyncNativeEffectsRequireMemoryV3(sig.Effects)
	logicalDigest, err := callabi.DeriveLogicalCallABIDigestV3(callabi.LogicalCallABIRequestV3{
		FunctionContractDigest: contractDigest,
		RequiresMemDomain:      requiresMemory,
	})
	if err != nil {
		return none, fmt.Errorf("async string view lifetime v4: function %q logical CallABI: %w",
			functionID, err)
	}
	collector := asyncNativeSourceCollectorV3{
		checked:          checked,
		fn:               fn,
		sig:              sig,
		descriptorByType: asyncNativeDescriptorByTypeV3(checked.FuncSigs),
	}
	collector.recordEntryFacts()
	if err := collector.walkStmts(fn.Decl.Body, nil); err != nil {
		return none, err
	}
	bodyDigest, err := asyncNativeSourceBodyDigestV3(fn.Decl.Body, collector.nodeKinds)
	if err != nil {
		return none, fmt.Errorf("async string view lifetime v4: function %q source identity: %w",
			functionID, err)
	}

	b := asyncStringViewBuilderV4{
		checked:    checked,
		functionID: functionID,
		source:     frontend.FormatPos(fn.Decl.Pos),
	}
	if refusal := b.unsafeBody("function", fn.Decl.Body); refusal != nil {
		return none, refusal
	}
	var rootError *AsyncStringViewErrorCarrierV4
	if sig.ThrowsType != "" {
		layout, refusal := b.errorCarrier("error", sig.ThrowsType)
		if refusal != nil {
			return none, refusal
		}
		rootError = &layout
	}
	rootParams := map[string]int{}
	for index, param := range fn.Decl.Params {
		if index < len(sig.ParamTypes) && sig.ParamTypes[index] == "str" {
			rootParams[param.Name] = index
		}
	}
	bindings := b.readerBindings(fn.Decl.Body)
	sites := make([]AsyncStringViewAwaitSiteV4, 0, len(collector.awaits))
	for _, await := range collector.awaits {
		site, refusal := b.awaitSite(await, bindings, rootParams, fn.Decl.Body)
		if refusal != nil {
			return none, refusal
		}
		sites = append(sites, site)
	}
	if len(sites) == 0 {
		return none, b.refuse(AsyncStringViewRefusalReaderV4, "function",
			"function has no String-view await site")
	}

	certificate := AsyncStringViewLifetimeCertificateV4{
		Schema:                 AsyncStringViewLifetimeSchemaV4,
		Status:                 runtimeabi.AsyncStringViewCarrierStatusV4,
		Selection:              runtimeabi.AsyncStringViewCarrierSelectionV4,
		CarrierContract:        runtimeabi.AsyncStringViewCarrierContractDigestV4(),
		FunctionID:             functionID,
		Module:                 fn.Module,
		PredecessorSchema:      AsyncNativeAdmissionSchemaV3,
		PredecessorRefusal:     predecessor.Code,
		SourceBodyDigest:       bodyDigest,
		FunctionContractDigest: contractDigest,
		RequiresMemoryDomain:   requiresMemory,
		LogicalCallABIDigest:   logicalDigest,
		Error:                  rootError,
		AwaitSites:             sites,
	}
	certificate.Digest, err = asyncStringViewLifetimeDigestV4(certificate)
	if err != nil {
		return none, err
	}
	return certificate, nil
}

// ValidateAsyncStringViewLifetimeCertificateV4 rejects every certificate that
// is not the exact replay of checked source. A proof that names a caller
// local, a raw pointer, a nearby frame, matching bytes, or an owned String is
// refused with its own code before the replay.
func ValidateAsyncStringViewLifetimeCertificateV4(
	checked *CheckedProgram,
	certificate AsyncStringViewLifetimeCertificateV4,
) error {
	refuse := func(code, subject, reason string) error {
		return &AsyncStringViewLifetimeRefusalV4{
			Code:       code,
			FunctionID: certificate.FunctionID,
			Source:     "certificate",
			Subject:    subject,
			Reason:     reason,
		}
	}
	if certificate.Schema != AsyncStringViewLifetimeSchemaV4 ||
		certificate.Status != runtimeabi.AsyncStringViewCarrierStatusV4 ||
		certificate.Selection != runtimeabi.AsyncStringViewCarrierSelectionV4 ||
		certificate.CarrierContract != runtimeabi.AsyncStringViewCarrierContractDigestV4() {
		return refuse(AsyncStringViewRefusalCertificateV4, "header",
			"schema, status, selection, or carrier contract mismatch")
	}
	digest, err := asyncStringViewLifetimeDigestV4(certificate)
	if err != nil {
		return err
	}
	if certificate.Digest != digest {
		return refuse(AsyncStringViewRefusalCertificateV4, "digest", "certificate digest mismatch")
	}
	for _, site := range certificate.AwaitSites {
		subject := "await:" + site.NodeID
		if err := runtimeabi.ValidateAsyncStringViewCarrierLayoutV4(site.Carrier); err != nil {
			return refuse(AsyncStringViewRefusalCarrierV4, subject, err.Error())
		}
		if code, reason := asyncStringViewCheckProofV4(certificate.FunctionID, site); code != "" {
			return refuse(code, subject, reason)
		}
	}
	rebuilt, err := BuildAsyncStringViewLifetimeCertificateV4(checked, certificate.FunctionID)
	if err != nil {
		return fmt.Errorf("async string view lifetime v4: source replay: %w", err)
	}
	if !reflect.DeepEqual(certificate, rebuilt) {
		return refuse(AsyncStringViewRefusalCertificateV4, "replay",
			"certificate does not match checked source")
	}
	return nil
}

// asyncStringViewCheckProofV4 is the closed proof rule of section 6.
func asyncStringViewCheckProofV4(
	functionID string,
	site AsyncStringViewAwaitSiteV4,
) (string, string) {
	switch site.Proof.Kind {
	case AsyncStringViewProofStaticLiteralV4:
		if site.ViewKind != runtimeabi.AsyncStringViewStaticV4 || site.Proof.Parent != "" {
			return AsyncStringViewRefusalUnprovenV4, "static proof is not a static view"
		}
		if site.LeaseID != "" || site.LeaseBirths != 0 || len(site.RetainedChain) != 0 {
			return AsyncStringViewRefusalUnprovenV4, "static view births or retains a lease"
		}
	case AsyncStringViewProofParentParamV4:
		if site.ViewKind != runtimeabi.AsyncStringViewParentRetainedV4 ||
			site.Proof.Parent == "" || site.Proof.TargetParam < 0 {
			return AsyncStringViewRefusalUnprovenV4, "parent proof is not a parent view"
		}
		if site.LeaseID != asyncStringViewLeaseIDV4(site.NodeID) || site.LeaseBirths != 1 {
			return AsyncStringViewRefusalUnprovenV4,
				"parent view does not birth exactly one checked lease"
		}
		if !reflect.DeepEqual(site.RetainedChain,
			asyncStringViewRetainedChainV4(functionID, site.Proof.Parent)) {
			return AsyncStringViewRefusalEarlyReleaseV4,
				"parent frame and dependency chain are not retained until the lease ends"
		}
	case "caller_local":
		return AsyncStringViewRefusalCallerLocalV4, "a caller local is not a lifetime proof"
	case "raw_pointer":
		return AsyncStringViewRefusalRawPointerV4, "a raw pointer is not a lifetime proof"
	case "nearby_frame":
		return AsyncStringViewRefusalNearbyFrameV4, "a nearby stack frame is not a lifetime proof"
	case "matching_bytes":
		return AsyncStringViewRefusalMatchingBytesV4, "matching bytes are not a lifetime proof"
	case "owned_string":
		return AsyncStringViewRefusalInventedOwnerV4,
			"an owned String cannot be relabeled as a view"
	default:
		return AsyncStringViewRefusalUnprovenV4,
			fmt.Sprintf("proof kind %q is not a lifetime proof", site.Proof.Kind)
	}
	if len(site.Readers) == 0 {
		return AsyncStringViewRefusalReaderV4, "view has no reader binding"
	}
	if site.Carrier.OwnedLeaves != 0 {
		return AsyncStringViewRefusalInventedOwnerV4, "String view carrier names an owned leaf"
	}
	return "", ""
}

func asyncStringViewLeaseIDV4(nodeID string) string {
	return "lease:" + nodeID
}

func asyncStringViewRetainedChainV4(functionID, parent string) []string {
	return []string{"frame:" + functionID, "param:" + parent}
}

func asyncStringViewLifetimeDigestV4(
	certificate AsyncStringViewLifetimeCertificateV4,
) (string, error) {
	certificate.Digest = ""
	raw, err := json.Marshal(certificate)
	if err != nil {
		return "", fmt.Errorf("async string view lifetime v4: encode certificate: %w", err)
	}
	sum := sha256.Sum256(raw)
	return "async-string-view-lifetime-cert:sha256:" + hex.EncodeToString(sum[:]), nil
}

// asyncStringViewPredecessorRefusalV4 maps a P1 refusal other than P1107 to
// the P7 family that still refuses it, and keeps the P1 code.
func asyncStringViewPredecessorRefusalV4(
	predecessor *AsyncNativeAdmissionRefusalV3,
) *AsyncStringViewLifetimeRefusalV4 {
	code := AsyncStringViewRefusalPredecessorV4
	switch predecessor.Code {
	case "ASYNCV3P1105", "ASYNCV3P1106":
		code = AsyncStringViewRefusalCarrierV4
	case "ASYNCV3P1109", "ASYNCV3P1110":
		code = AsyncStringViewRefusalRawPointerV4
	}
	return &AsyncStringViewLifetimeRefusalV4{
		Code:            code,
		FunctionID:      predecessor.FunctionID,
		Source:          predecessor.Source,
		Subject:         "predecessor",
		Reason:          predecessor.Reason,
		PredecessorCode: predecessor.Code,
	}
}

type asyncStringViewBuilderV4 struct {
	checked    *CheckedProgram
	functionID string
	source     string
}

func (b asyncStringViewBuilderV4) refuse(
	code string,
	subject string,
	reason string,
) *AsyncStringViewLifetimeRefusalV4 {
	return &AsyncStringViewLifetimeRefusalV4{
		Code:       code,
		FunctionID: b.functionID,
		Source:     b.source,
		Subject:    subject,
		Reason:     reason,
	}
}

// asyncStringViewBindingV4 is the `let name: T = [try] await call(...)` that
// first reads one await site.
type asyncStringViewBindingV4 struct {
	name string
	try  bool
	call *frontend.CallExpr
}

func asyncStringViewEachStmtV4(stmts []frontend.Stmt, visit func(frontend.Stmt)) {
	for _, stmt := range stmts {
		visit(stmt)
		switch value := stmt.(type) {
		case *frontend.IfStmt:
			asyncStringViewEachStmtV4(value.Then, visit)
			asyncStringViewEachStmtV4(value.Else, visit)
		case *frontend.IfLetStmt:
			asyncStringViewEachStmtV4(value.Then, visit)
			asyncStringViewEachStmtV4(value.Else, visit)
		case *frontend.WhileStmt:
			asyncStringViewEachStmtV4(value.Body, visit)
		case *frontend.ForRangeStmt:
			asyncStringViewEachStmtV4(value.Body, visit)
		case *frontend.DeferStmt:
			asyncStringViewEachStmtV4(value.Body, visit)
		case *frontend.UnsafeStmt:
			asyncStringViewEachStmtV4(value.Body, visit)
		case *frontend.IslandStmt:
			asyncStringViewEachStmtV4(value.Body, visit)
		case *frontend.MatchStmt:
			for _, matchCase := range value.Cases {
				asyncStringViewEachStmtV4(matchCase.Body, visit)
			}
		}
	}
}

// unsafeBody refuses an unsafe block: inside it a raw pointer could stand in
// for a lifetime proof.
func (b asyncStringViewBuilderV4) unsafeBody(
	subject string,
	body []frontend.Stmt,
) *AsyncStringViewLifetimeRefusalV4 {
	var refusal *AsyncStringViewLifetimeRefusalV4
	asyncStringViewEachStmtV4(body, func(stmt frontend.Stmt) {
		if _, ok := stmt.(*frontend.UnsafeStmt); ok && refusal == nil {
			refusal = b.refuse(AsyncStringViewRefusalRawPointerV4, subject,
				"an unsafe block is not a lifetime proof")
		}
	})
	return refusal
}

func (b asyncStringViewBuilderV4) readerBindings(
	body []frontend.Stmt,
) map[string]asyncStringViewBindingV4 {
	bindings := map[string]asyncStringViewBindingV4{}
	asyncStringViewEachStmtV4(body, func(stmt frontend.Stmt) {
		let, ok := stmt.(*frontend.LetStmt)
		if !ok {
			return
		}
		value, try := let.Value, false
		if tried, ok := value.(*frontend.TryExpr); ok {
			value, try = tried.X, true
		}
		await, ok := value.(*frontend.AwaitExpr)
		if !ok {
			return
		}
		call, ok := await.X.(*frontend.CallExpr)
		if !ok {
			return
		}
		bindings[frontend.FormatPos(await.At)] = asyncStringViewBindingV4{
			name: let.Name,
			try:  try,
			call: call,
		}
	})
	return bindings
}

func (b asyncStringViewBuilderV4) awaitSite(
	await AsyncNativeAwaitSiteV3,
	bindings map[string]asyncStringViewBindingV4,
	rootParams map[string]int,
	body []frontend.Stmt,
) (AsyncStringViewAwaitSiteV4, *AsyncStringViewLifetimeRefusalV4) {
	var none AsyncStringViewAwaitSiteV4
	subject := "await:" + await.NodeID
	binding, ok := bindings[await.Source]
	if !ok {
		return none, b.refuse(AsyncStringViewRefusalReaderV4, subject,
			"the view is not bound by one `let` reader")
	}
	targetSig, ok := b.checked.FuncSigs[await.Target]
	targetFn, found := asyncNativeCheckedFunctionV3(b.checked, await.Target)
	if !ok || !found || targetFn.Decl == nil {
		return none, b.refuse(AsyncStringViewRefusalPredecessorV4, subject,
			"await target has no checked source")
	}
	genericArgs, refusal := b.genericArgs(subject, await.Target)
	if refusal != nil {
		return none, refusal
	}
	carrier, refusal := b.carrier(subject, targetSig.ReturnType, genericArgs)
	if refusal != nil {
		return none, refusal
	}
	var failure *AsyncStringViewErrorCarrierV4
	if targetSig.ThrowsType != "" {
		layout, refusal := b.errorCarrier(subject+":error", targetSig.ThrowsType)
		if refusal != nil {
			return none, refusal
		}
		failure = &layout
	}
	if (failure != nil) != binding.try {
		return none, b.refuse(AsyncStringViewRefusalReaderV4, subject,
			"a throwing view is not read by exactly one `try await`")
	}
	if refusal := b.unsafeBody(subject+":target", targetFn.Decl.Body); refusal != nil {
		return none, refusal
	}
	origin, refusal := b.targetOrigin(subject, targetFn, carrier)
	if refusal != nil {
		return none, refusal
	}
	proof := AsyncStringViewProofSourceV4{
		Kind:        AsyncStringViewProofStaticLiteralV4,
		TargetParam: origin.param,
		Source:      origin.source,
	}
	if origin.param >= 0 {
		arg, ok := asyncStringViewArgumentV4(binding.call, targetFn.Decl.Params, origin.param)
		if !ok {
			return none, b.refuse(AsyncStringViewRefusalUnprovenV4, subject,
				"the view argument cannot be matched to its target parameter")
		}
		proof, refusal = b.callerProof(subject, arg, origin.param, rootParams)
		if refusal != nil {
			return none, refusal
		}
	}
	site := AsyncStringViewAwaitSiteV4{
		NodeID:                 await.NodeID,
		Source:                 await.Source,
		GuardIDs:               cloneStringsV3(await.GuardIDs),
		Target:                 await.Target,
		TargetFunctionContract: await.TargetFunctionContract,
		GenericArgs:            genericArgs,
		TryAwait:               binding.try,
		Carrier:                carrier,
		Error:                  failure,
		ViewKind:               runtimeabi.AsyncStringViewStaticV4,
		Proof:                  proof,
		Readers:                asyncStringViewReadersV4(body, binding.name),
	}
	if proof.Kind == AsyncStringViewProofParentParamV4 {
		site.ViewKind = runtimeabi.AsyncStringViewParentRetainedV4
		site.LeaseID = asyncStringViewLeaseIDV4(await.NodeID)
		site.LeaseBirths = 1
		site.RetainedChain = asyncStringViewRetainedChainV4(b.functionID, proof.Parent)
		if refusal := b.parentReleased(subject, body, proof.Parent); refusal != nil {
			return none, refusal
		}
	}
	if refusal := b.readerEscapes(subject, body, site.Readers); refusal != nil {
		return none, refusal
	}
	return site, nil
}

// genericArgs returns the checked type arguments of a monomorphized generic
// target. Every argument must be String.
func (b asyncStringViewBuilderV4) genericArgs(
	subject string,
	functionID string,
) ([]string, *AsyncStringViewLifetimeRefusalV4) {
	for index := strings.Index(functionID, "__"); index > 0; {
		base := functionID[:index]
		if template, ok := b.checked.FuncSigs[base]; ok && template.Generic {
			args, ok := asyncScalarDecodeGenericArgsV4(functionID[index+2:], b.checked.Types)
			if !ok || len(args) != template.GenericArity {
				return nil, b.refuse(AsyncStringViewRefusalGenericArgV4, subject,
					"generic instance arguments cannot be decoded")
			}
			for _, arg := range args {
				if arg != "str" {
					return nil, b.refuse(AsyncStringViewRefusalGenericArgV4, subject,
						fmt.Sprintf("type argument %q is not String", arg))
				}
			}
			return args, nil
		}
		next := strings.Index(functionID[index+2:], "__")
		if next < 0 {
			break
		}
		index += 2 + next
	}
	return nil, nil
}

// carrier classifies the checked result type of one await target.
func (b asyncStringViewBuilderV4) carrier(
	subject string,
	typeName string,
	genericArgs []string,
) (runtimeabi.AsyncStringViewCarrierLayoutV4, *AsyncStringViewLifetimeRefusalV4) {
	generic := len(genericArgs) != 0
	kind, field := runtimeabi.AsyncStringViewCarrierKindV4(""), ""
	switch {
	case typeName == "str" && generic:
		kind = runtimeabi.AsyncStringViewCarrierGenericV4
	case typeName == "str":
		kind = runtimeabi.AsyncStringViewCarrierDirectV4
	case typeName == "str?" && !generic:
		kind = runtimeabi.AsyncStringViewCarrierOptionalV4
	default:
		info := b.checked.Types[typeName]
		if info != nil && info.Kind == TypeStruct && info.SlotCount == 2 &&
			len(info.Fields) == 1 && info.Fields[0].TypeName == "str" &&
			info.Fields[0].Offset == 0 && info.Fields[0].SlotCount == 2 {
			kind, field = runtimeabi.AsyncStringViewCarrierBoxV4, info.Fields[0].Name
			if generic {
				kind = runtimeabi.AsyncStringViewCarrierGenericBoxV4
			}
		}
	}
	if kind == "" {
		return runtimeabi.AsyncStringViewCarrierLayoutV4{}, b.refuse(
			AsyncStringViewRefusalCarrierV4, subject,
			fmt.Sprintf("result %q is not a section-6 String-view carrier", typeName))
	}
	layout, err := runtimeabi.NewAsyncStringViewCarrierLayoutV4(kind, typeName, field)
	if err != nil {
		return runtimeabi.AsyncStringViewCarrierLayoutV4{}, b.refuse(
			AsyncStringViewRefusalCarrierV4, subject, err.Error())
	}
	return layout, nil
}

// AsyncStringViewErrorCarrierV4 names the checked no-payload error enum of a
// throwing site. ScalarLayout is the digest of its existing v4 scalar error
// carrier layout, which this contract reuses unchanged.
type AsyncStringViewErrorCarrierV4 struct {
	TypeName     string `json:"type_name"`
	CaseCount    uint32 `json:"case_count"`
	Size         uint32 `json:"size"`
	ScalarLayout string `json:"scalar_layout"`
}

func (b asyncStringViewBuilderV4) errorCarrier(
	subject string,
	typeName string,
) (AsyncStringViewErrorCarrierV4, *AsyncStringViewLifetimeRefusalV4) {
	classifier := asyncScalarClassifierV4{
		checked:    b.checked,
		functionID: b.functionID,
		source:     b.source,
	}
	layout, refusal := classifier.errorCarrier(subject, typeName)
	if refusal != nil {
		return AsyncStringViewErrorCarrierV4{}, b.refuse(
			AsyncStringViewRefusalErrorTypeV4, subject, refusal.Reason)
	}
	return AsyncStringViewErrorCarrierV4{
		TypeName:     layout.TypeName,
		CaseCount:    layout.CaseCount,
		Size:         layout.Size,
		ScalarLayout: layout.Digest,
	}, nil
}

// asyncStringViewOriginV4 is where a target's returned view comes from: one
// target parameter, or a String literal when param is -1.
type asyncStringViewOriginV4 struct {
	param  int
	none   bool
	source string
}

// targetOrigin proves that every returned view of the target is one of its
// own parameters or a String literal. A call, concatenation, child await, or
// mutable local births or borrows something else and is refused.
func (b asyncStringViewBuilderV4) targetOrigin(
	subject string,
	target CheckedFunc,
	carrier runtimeabi.AsyncStringViewCarrierLayoutV4,
) (asyncStringViewOriginV4, *AsyncStringViewLifetimeRefusalV4) {
	params := map[string]int{}
	for index, param := range target.Decl.Params {
		params[param.Name] = index
	}
	lets := map[string]frontend.Expr{}
	unstable := map[string]bool{}
	var returns []frontend.Expr
	asyncStringViewEachStmtV4(target.Decl.Body, func(stmt frontend.Stmt) {
		switch value := stmt.(type) {
		case *frontend.LetStmt:
			if _, seen := lets[value.Name]; seen || value.Mutable {
				unstable[value.Name] = true
			}
			lets[value.Name] = value.Value
		case *frontend.AssignStmt:
			if ident, ok := value.Target.(*frontend.IdentExpr); ok {
				unstable[ident.Name] = true
			}
		case *frontend.ReturnStmt:
			returns = append(returns, value.Value)
		}
	})
	var resolve func(expr frontend.Expr, depth int) (
		asyncStringViewOriginV4, *AsyncStringViewLifetimeRefusalV4)
	resolve = func(expr frontend.Expr, depth int) (
		asyncStringViewOriginV4, *AsyncStringViewLifetimeRefusalV4) {
		if depth > 32 {
			return asyncStringViewOriginV4{}, b.refuse(AsyncStringViewRefusalUnprovenV4, subject,
				"view provenance is too deep")
		}
		switch value := expr.(type) {
		case *frontend.StringLitExpr:
			return asyncStringViewOriginV4{param: -1, source: frontend.FormatPos(value.At)}, nil
		case *frontend.NoneLitExpr:
			if carrier.Kind == runtimeabi.AsyncStringViewCarrierOptionalV4 {
				return asyncStringViewOriginV4{param: -1, none: true}, nil
			}
		case *frontend.IdentExpr:
			if unstable[value.Name] {
				return asyncStringViewOriginV4{}, b.refuse(AsyncStringViewRefusalUnprovenV4,
					subject, fmt.Sprintf("local %q has no single immutable provenance",
						value.Name))
			}
			if index, ok := params[value.Name]; ok {
				return asyncStringViewOriginV4{param: index,
					source: frontend.FormatPos(value.At)}, nil
			}
			if init, ok := lets[value.Name]; ok && init != nil {
				return resolve(init, depth+1)
			}
		case *frontend.CallExpr:
			if b.boxConstructor(value, carrier) {
				return resolve(value.Args[0], depth+1)
			}
			return asyncStringViewOriginV4{}, b.refuse(AsyncStringViewRefusalInventedOwnerV4,
				subject, fmt.Sprintf("call %q result is an owned String, not a view",
					value.Name))
		case *frontend.StructLitExpr:
			if asyncStringViewBoxedV4(carrier) && len(value.Fields) == 1 &&
				value.Fields[0].Name == carrier.FieldName {
				return resolve(value.Fields[0].Value, depth+1)
			}
		case *frontend.BinaryExpr:
			return asyncStringViewOriginV4{}, b.refuse(AsyncStringViewRefusalInventedOwnerV4,
				subject, "a computed String is owned, not a view")
		case *frontend.AwaitExpr:
			return asyncStringViewOriginV4{}, b.refuse(AsyncStringViewRefusalNearbyFrameV4,
				subject, "a view read from a child Task frame is not this Task's parent")
		case *frontend.TryExpr:
			if _, ok := value.X.(*frontend.AwaitExpr); ok {
				return resolve(value.X, depth+1)
			}
			return asyncStringViewOriginV4{}, b.refuse(AsyncStringViewRefusalInventedOwnerV4,
				subject, "a tried call result is an owned String, not a view")
		case *frontend.UnaryExpr:
			return asyncStringViewOriginV4{}, b.refuse(AsyncStringViewRefusalRawPointerV4,
				subject, "an operator result is not a lifetime proof")
		}
		return asyncStringViewOriginV4{}, b.refuse(AsyncStringViewRefusalUnprovenV4, subject,
			fmt.Sprintf("returned %T has no lifetime proof", expr))
	}
	var origin *asyncStringViewOriginV4
	for _, expr := range returns {
		got, refusal := resolve(expr, 0)
		if refusal != nil {
			return asyncStringViewOriginV4{}, refusal
		}
		if got.none {
			continue
		}
		if origin == nil {
			origin = &got
			continue
		}
		if origin.param != got.param {
			return asyncStringViewOriginV4{}, b.refuse(AsyncStringViewRefusalMixedV4, subject,
				"returned views have different lifetime proofs")
		}
	}
	if origin == nil {
		return asyncStringViewOriginV4{}, b.refuse(AsyncStringViewRefusalUnprovenV4, subject,
			"the target returns no String view")
	}
	if origin.param >= 0 {
		origin.source = ""
	}
	return *origin, nil
}

func asyncStringViewBoxedV4(carrier runtimeabi.AsyncStringViewCarrierLayoutV4) bool {
	return carrier.Kind == runtimeabi.AsyncStringViewCarrierBoxV4 ||
		carrier.Kind == runtimeabi.AsyncStringViewCarrierGenericBoxV4
}

// boxConstructor reports whether call is the one-field struct construction of
// the Box carrier rather than a named function.
func (b asyncStringViewBuilderV4) boxConstructor(
	call *frontend.CallExpr,
	carrier runtimeabi.AsyncStringViewCarrierLayoutV4,
) bool {
	if !asyncStringViewBoxedV4(carrier) || len(call.Args) != 1 {
		return false
	}
	if len(call.ArgLabels) == 1 && call.ArgLabels[0] != "" &&
		call.ArgLabels[0] != carrier.FieldName {
		return false
	}
	if _, ok := b.checked.FuncSigs[call.Name]; ok {
		return false
	}
	if call.ResolvedType != "" && call.ResolvedType != carrier.TypeName {
		return false
	}
	name := call.Name
	if open := strings.IndexByte(name, '<'); open > 0 {
		name = name[:open]
	}
	short := carrier.TypeName[strings.LastIndexByte(carrier.TypeName, '.')+1:]
	return short == name || strings.HasPrefix(short, name+"__")
}

func asyncStringViewArgumentV4(
	call *frontend.CallExpr,
	params []frontend.ParamDecl,
	index int,
) (frontend.Expr, bool) {
	if index >= len(params) {
		return nil, false
	}
	if len(call.ArgLabels) == len(call.Args) {
		for position, label := range call.ArgLabels {
			if label != "" && label == params[index].Name {
				return call.Args[position], true
			}
		}
	}
	if index < len(call.Args) && (index >= len(call.ArgLabels) || call.ArgLabels[index] == "" ||
		call.ArgLabels[index] == params[index].Name) {
		return call.Args[index], true
	}
	return nil, false
}

// callerProof proves the awaiting frame's argument for the view parameter. A
// literal is static. A String parameter of the awaiting Task is retained by its
// frame. Nothing else is a lifetime proof.
func (b asyncStringViewBuilderV4) callerProof(
	subject string,
	arg frontend.Expr,
	targetParam int,
	rootParams map[string]int,
) (AsyncStringViewProofSourceV4, *AsyncStringViewLifetimeRefusalV4) {
	proof := AsyncStringViewProofSourceV4{
		TargetParam: targetParam,
		Source:      frontend.FormatPos(arg.Pos()),
	}
	switch value := arg.(type) {
	case *frontend.StringLitExpr:
		proof.Kind = AsyncStringViewProofStaticLiteralV4
		return proof, nil
	case *frontend.IdentExpr:
		if _, ok := rootParams[value.Name]; ok {
			proof.Kind = AsyncStringViewProofParentParamV4
			proof.Parent = value.Name
			return proof, nil
		}
		return proof, b.refuse(AsyncStringViewRefusalCallerLocalV4, subject,
			fmt.Sprintf("caller local %q is not a lifetime proof", value.Name))
	case *frontend.AwaitExpr, *frontend.TryExpr:
		return proof, b.refuse(AsyncStringViewRefusalNearbyFrameV4, subject,
			"a view from a nearby Task frame is not a lifetime proof")
	case *frontend.CallExpr, *frontend.BinaryExpr:
		return proof, b.refuse(AsyncStringViewRefusalInventedOwnerV4, subject,
			"an owned String cannot be relabeled as a view")
	case *frontend.UnaryExpr:
		return proof, b.refuse(AsyncStringViewRefusalRawPointerV4, subject,
			"an operator result is not a lifetime proof")
	}
	return proof, b.refuse(AsyncStringViewRefusalUnprovenV4, subject,
		fmt.Sprintf("argument %T has no lifetime proof", arg))
}

// asyncStringViewReadersV4 returns the reader binding and every local that
// aliases it, in source order.
func asyncStringViewReadersV4(body []frontend.Stmt, binding string) []string {
	readers := []string{binding}
	reads := map[string]bool{binding: true}
	add := func(name string, value frontend.Expr) {
		ident, ok := value.(*frontend.IdentExpr)
		if ok && reads[ident.Name] && !reads[name] && name != "" {
			reads[name] = true
			readers = append(readers, name)
		}
	}
	asyncStringViewEachStmtV4(body, func(stmt frontend.Stmt) {
		switch value := stmt.(type) {
		case *frontend.LetStmt:
			add(value.Name, value.Value)
		case *frontend.IfLetStmt:
			add(value.Name, value.Value)
		}
	})
	return readers
}

// parentReleased refuses any source that ends or replaces the retained parent
// inside the awaiting Task: the parent must outlive every reader and lease.
func (b asyncStringViewBuilderV4) parentReleased(
	subject string,
	body []frontend.Stmt,
	parent string,
) *AsyncStringViewLifetimeRefusalV4 {
	released := false
	names := func(expr frontend.Expr) bool {
		ident, ok := expr.(*frontend.IdentExpr)
		return ok && ident.Name == parent
	}
	asyncStringViewEachStmtV4(body, func(stmt frontend.Stmt) {
		switch value := stmt.(type) {
		case *frontend.AssignStmt:
			released = released || names(value.Target)
		case *frontend.DropStmt:
			released = released || names(value.Value)
		case *frontend.FreeStmt:
			released = released || names(value.Value)
		case *frontend.LetStmt:
			released = released || value.Name == parent
		case *frontend.IfLetStmt:
			released = released || value.Name == parent
		}
	})
	if released {
		return b.refuse(AsyncStringViewRefusalEarlyReleaseV4, subject,
			fmt.Sprintf("retained parent %q is released or replaced before its lease ends",
				parent))
	}
	return nil
}

// readerEscapes refuses a reader that leaves the awaiting frame: a returned,
// assigned, or awaited reader would outlive its lease.
func (b asyncStringViewBuilderV4) readerEscapes(
	subject string,
	body []frontend.Stmt,
	readers []string,
) *AsyncStringViewLifetimeRefusalV4 {
	reads := map[string]bool{}
	for _, reader := range readers {
		reads[reader] = true
	}
	escapes := func(expr frontend.Expr) bool {
		if tried, ok := expr.(*frontend.TryExpr); ok {
			expr = tried.X
		}
		if await, ok := expr.(*frontend.AwaitExpr); ok {
			if call, ok := await.X.(*frontend.CallExpr); ok {
				for _, arg := range call.Args {
					if ident, ok := arg.(*frontend.IdentExpr); ok && reads[ident.Name] {
						return true
					}
				}
			}
			return false
		}
		ident, ok := expr.(*frontend.IdentExpr)
		return ok && reads[ident.Name]
	}
	escaped := false
	asyncStringViewEachStmtV4(body, func(stmt frontend.Stmt) {
		switch value := stmt.(type) {
		case *frontend.ReturnStmt:
			escaped = escaped || escapes(value.Value)
		case *frontend.AssignStmt:
			escaped = escaped || escapes(value.Value)
		case *frontend.ExprStmt:
			escaped = escaped || escapes(value.Expr)
		case *frontend.LetStmt:
			if _, ok := value.Value.(*frontend.IdentExpr); !ok {
				escaped = escaped || escapes(value.Value)
			}
		}
	})
	if escaped {
		return b.refuse(AsyncStringViewRefusalEscapeV4, subject,
			"a view reader escapes the awaiting frame before its lease ends")
	}
	return nil
}
