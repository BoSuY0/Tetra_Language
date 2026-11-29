package semantics

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"

	"tetra_language/compiler/internal/callabi"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/runtimeabi"
)

// The D4-P5 set-7 certificate: the owned []u8 Task result carrier of
// task_owned_result_native_source_successor_v3.md and the checked native
// borrow lease of async_native_admission_lifetime_successor_v3.md ("Borrow
// lifetime proof"). It is checked-source evidence over the P1 certificate. It
// admits no source, selects no runtime, and lifts neither ASYNCV2001 nor
// ASYNCV1001.
const (
	AsyncBorrowLeaseCertificateSchemaV3 = "tetra.async-borrow-lease-certificate.v3"

	AsyncBorrowLeaseRefusalPredecessorV3   = "ASYNCV3P5001"
	AsyncBorrowLeaseRefusalNoCarrierV3     = "ASYNCV3P5002"
	AsyncBorrowLeaseRefusalTypedV3         = "ASYNCV3P5003"
	AsyncBorrowLeaseRefusalViewV3          = "ASYNCV3P5004"
	AsyncBorrowLeaseRefusalCollectionV3    = "ASYNCV3P5005"
	AsyncBorrowLeaseRefusalAffineV3        = "ASYNCV3P5006"
	AsyncBorrowLeaseRefusalPointerV3       = "ASYNCV3P5007"
	AsyncBorrowLeaseRefusalEscapedV3       = "ASYNCV3P5008"
	AsyncBorrowLeaseRefusalConsumeV3       = "ASYNCV3P5009"
	AsyncBorrowLeaseRefusalInexactSourceV3 = "ASYNCV3P5010"
	AsyncBorrowLeaseRefusalStaleV3         = "ASYNCV3P5011"
	AsyncBorrowLeaseRefusalTokenV3         = "ASYNCV3P5012"
	AsyncBorrowLeaseRefusalFrameV3         = "ASYNCV3P5013"
	AsyncBorrowLeaseRefusalErrorTypeV3     = "ASYNCV3P5014"

	AsyncBorrowLeaseKindCallerFrameV3   = "caller_parent_frame"
	AsyncBorrowLeaseKindRetainedOwnerV3 = "retained_owner"

	AsyncBorrowLeaseResultOwnedU8V3 = "owned_slice_u8"
	AsyncBorrowLeaseResultScalarV3  = "scalar_int"
	AsyncBorrowLeaseResultUnitV3    = "unit"

	AsyncBorrowLeaseJoinMoveV3   = "move_token_no_birth"
	AsyncBorrowLeaseJoinScalarV3 = "scalar_copy"
	AsyncBorrowLeaseJoinUnitV3   = "unit"

	AsyncBorrowLeaseResumeCheckV3 = "same_token_generation"
	AsyncBorrowLeaseExtensionV3   = "none"
)

// AsyncBorrowLeaseForbiddenV3 lists what a live lease prevents.
var AsyncBorrowLeaseForbiddenV3 = []string{"consume", "release", "overwrite", "result_transfer"}

// AsyncBorrowLeaseRefusalV3 is a typed refusal. PredecessorCode is the P1
// refusal, when the P1 certificate refused the function.
type AsyncBorrowLeaseRefusalV3 struct {
	Code            string
	FunctionID      string
	Source          string
	Subject         string
	Reason          string
	PredecessorCode string
}

func (r *AsyncBorrowLeaseRefusalV3) Error() string {
	return fmt.Sprintf(
		"%s: %s async borrow lease certificate for %q refused at %s: %s",
		r.Source,
		r.Code,
		r.FunctionID,
		r.Subject,
		r.Reason,
	)
}

type AsyncBorrowLeaseCertificateV3 struct {
	Schema                 string                        `json:"schema"`
	Status                 string                        `json:"status"`
	Selection              string                        `json:"selection"`
	CarrierContract        string                        `json:"carrier_contract"`
	FunctionID             string                        `json:"function_id"`
	Module                 string                        `json:"module,omitempty"`
	PredecessorSchema      string                        `json:"predecessor_schema"`
	PredecessorRefusal     string                        `json:"predecessor_refusal,omitempty"`
	SourceBodyDigest       string                        `json:"source_body_digest"`
	FunctionContractDigest string                        `json:"function_contract_digest"`
	RequiresMemoryDomain   bool                          `json:"requires_memory_domain"`
	LogicalCallABIDigest   string                        `json:"logical_call_abi_digest"`
	Result                 string                        `json:"result"`
	Throws                 string                        `json:"throws,omitempty"`
	ErrorCases             uint64                        `json:"error_cases"`
	AwaitSites             []AsyncBorrowLeaseAwaitSiteV3 `json:"await_sites"`
	Leases                 []AsyncBorrowLeaseV3          `json:"leases"`
	Digest                 string                        `json:"digest"`
}

type AsyncBorrowLeaseAwaitSiteV3 struct {
	NodeID                 string   `json:"node_id"`
	Source                 string   `json:"source"`
	Target                 string   `json:"target"`
	TargetFunctionContract string   `json:"target_function_contract"`
	Result                 string   `json:"result"`
	Join                   string   `json:"join"`
	Throws                 string   `json:"throws,omitempty"`
	ErrorCases             uint64   `json:"error_cases"`
	LeaseIDs               []string `json:"lease_ids,omitempty"`
}

// AsyncBorrowLeaseV3 is one checked native lease. It ends when the await
// site resumes, never extends its owner, and gives birth to no owner.
type AsyncBorrowLeaseV3 struct {
	ID          string   `json:"id"`
	Kind        string   `json:"kind"`
	SourceID    string   `json:"source_id"`
	TypeName    string   `json:"type_name"`
	SiteID      string   `json:"site_id"`
	TargetParam int      `json:"target_param"`
	Frame       string   `json:"frame"`
	ResumeCheck string   `json:"resume_check"`
	Extension   string   `json:"extension"`
	Births      int      `json:"births"`
	Forbids     []string `json:"forbids"`
}

// Throwing reports whether the Task itself has a checked source_failed path.
func (c AsyncBorrowLeaseCertificateV3) Throwing() bool {
	return c.Throws != ""
}

// AsyncBorrowLeaseObservationV3 is one native lease observation.
type AsyncBorrowLeaseObservationV3 struct {
	LeaseID    string `json:"lease_id"`
	SiteID     string `json:"site_id"`
	Token      uint64 `json:"token"`
	Generation uint64 `json:"generation"`
	FrameLive  bool   `json:"frame_live"`
}

// CheckAsyncBorrowLeaseResumeV3 validates the same source token and
// generation on resume, at the same site, while the owning frame is live.
func CheckAsyncBorrowLeaseResumeV3(
	lease AsyncBorrowLeaseV3,
	acquired AsyncBorrowLeaseObservationV3,
	resumed AsyncBorrowLeaseObservationV3,
) error {
	refuse := func(code, reason string) error {
		return &AsyncBorrowLeaseRefusalV3{
			Code:    code,
			Source:  lease.SiteID,
			Subject: lease.ID,
			Reason:  reason,
		}
	}
	if lease.ResumeCheck != AsyncBorrowLeaseResumeCheckV3 ||
		lease.Extension != AsyncBorrowLeaseExtensionV3 || lease.Births != 0 {
		return refuse(AsyncBorrowLeaseRefusalFrameV3, "lease is not a checked native lease")
	}
	for _, observation := range []AsyncBorrowLeaseObservationV3{acquired, resumed} {
		if observation.LeaseID != lease.ID || observation.SiteID != lease.SiteID {
			return refuse(AsyncBorrowLeaseRefusalFrameV3, "observation is outside the lease site")
		}
		if !observation.FrameLive {
			return refuse(AsyncBorrowLeaseRefusalFrameV3, "owning frame is not retained")
		}
		if observation.Token == 0 {
			return refuse(AsyncBorrowLeaseRefusalTokenV3, "source token is zero")
		}
		if observation.Generation == 0 {
			return refuse(AsyncBorrowLeaseRefusalStaleV3, "source generation is zero")
		}
	}
	if resumed.Generation != acquired.Generation {
		return refuse(AsyncBorrowLeaseRefusalStaleV3, "source generation changed during lease")
	}
	if resumed.Token != acquired.Token {
		return refuse(AsyncBorrowLeaseRefusalTokenV3, "source token changed during lease")
	}
	return nil
}

func BuildAsyncBorrowLeaseCertificateV3(
	checked *CheckedProgram,
	functionID string,
) (AsyncBorrowLeaseCertificateV3, error) {
	if checked == nil {
		return AsyncBorrowLeaseCertificateV3{}, fmt.Errorf(
			"async borrow lease v3: checked program is nil")
	}
	predecessorCode := ""
	if _, err := BuildAsyncNativeAdmissionCertificateV3(checked, functionID); err != nil {
		var predecessor *AsyncNativeAdmissionRefusalV3
		if !errors.As(err, &predecessor) {
			return AsyncBorrowLeaseCertificateV3{}, fmt.Errorf(
				"async borrow lease v3: predecessor: %w", err)
		}
		if !asyncBorrowLeaseShapeCodeV3(predecessor.Code) {
			return AsyncBorrowLeaseCertificateV3{}, &AsyncBorrowLeaseRefusalV3{
				Code:            AsyncBorrowLeaseRefusalPredecessorV3,
				FunctionID:      functionID,
				Source:          predecessor.Source,
				Subject:         "predecessor",
				Reason:          predecessor.Reason,
				PredecessorCode: predecessor.Code,
			}
		}
		predecessorCode = predecessor.Code
	}
	fn, _ := asyncNativeCheckedFunctionV3(checked, functionID)
	sig := checked.FuncSigs[functionID]
	builder := asyncBorrowLeaseBuilderV3{
		checked:    checked,
		functionID: functionID,
		source:     frontend.FormatPos(fn.Decl.Pos),
		fn:         fn,
		sig:        sig,
	}
	contractDigest, err := FunctionContractDigest(functionID, sig)
	if err != nil {
		return AsyncBorrowLeaseCertificateV3{}, fmt.Errorf(
			"async borrow lease v3: function %q contract: %w", functionID, err)
	}
	requiresMemory := asyncNativeEffectsRequireMemoryV3(sig.Effects)
	logicalDigest, err := callabi.DeriveLogicalCallABIDigestV3(callabi.LogicalCallABIRequestV3{
		FunctionContractDigest: contractDigest,
		RequiresMemDomain:      requiresMemory,
	})
	if err != nil {
		return AsyncBorrowLeaseCertificateV3{}, fmt.Errorf(
			"async borrow lease v3: function %q logical CallABI: %w", functionID, err)
	}
	collector := asyncNativeSourceCollectorV3{
		checked:          checked,
		fn:               fn,
		sig:              sig,
		descriptorByType: asyncNativeDescriptorByTypeV3(checked.FuncSigs),
	}
	collector.recordEntryFacts()
	if err := collector.walkStmts(fn.Decl.Body, nil); err != nil {
		return AsyncBorrowLeaseCertificateV3{}, err
	}
	bodyDigest, err := asyncNativeSourceBodyDigestV3(fn.Decl.Body, collector.nodeKinds)
	if err != nil {
		return AsyncBorrowLeaseCertificateV3{}, fmt.Errorf(
			"async borrow lease v3: function %q source identity: %w", functionID, err)
	}
	if refusal := builder.scanTypes(collector.awaitTargets); refusal != nil {
		return AsyncBorrowLeaseCertificateV3{}, refusal
	}
	result, refusal := builder.resultKind("result", sig)
	if refusal != nil {
		return AsyncBorrowLeaseCertificateV3{}, refusal
	}
	errorCases, refusal := builder.errorCases("throws", sig.ThrowsType)
	if refusal != nil {
		return AsyncBorrowLeaseCertificateV3{}, refusal
	}
	sites := make([]AsyncBorrowLeaseAwaitSiteV3, 0, len(collector.awaits))
	siteBySource := map[string]int{}
	carrier := result == AsyncBorrowLeaseResultOwnedU8V3
	for _, site := range collector.awaits {
		targetSig, ok := checked.FuncSigs[site.Target]
		if !ok {
			return AsyncBorrowLeaseCertificateV3{}, builder.refuse(
				AsyncBorrowLeaseRefusalPredecessorV3, "await:"+site.Target,
				"await target has no checked signature")
		}
		subject := "await:" + site.Target
		targetResult, refusal := builder.resultKind(subject, targetSig)
		if refusal != nil {
			return AsyncBorrowLeaseCertificateV3{}, refusal
		}
		targetCases, refusal := builder.errorCases(subject+":throws", targetSig.ThrowsType)
		if refusal != nil {
			return AsyncBorrowLeaseCertificateV3{}, refusal
		}
		join := AsyncBorrowLeaseJoinScalarV3
		switch targetResult {
		case AsyncBorrowLeaseResultOwnedU8V3:
			join, carrier = AsyncBorrowLeaseJoinMoveV3, true
		case AsyncBorrowLeaseResultUnitV3:
			join = AsyncBorrowLeaseJoinUnitV3
		}
		if _, duplicate := siteBySource[site.Source]; duplicate {
			return AsyncBorrowLeaseCertificateV3{}, builder.refuse(
				AsyncBorrowLeaseRefusalFrameV3, site.NodeID, "await site source is not unique")
		}
		siteBySource[site.Source] = len(sites)
		sites = append(sites, AsyncBorrowLeaseAwaitSiteV3{
			NodeID:                 site.NodeID,
			Source:                 site.Source,
			Target:                 site.Target,
			TargetFunctionContract: site.TargetFunctionContract,
			Result:                 targetResult,
			Join:                   join,
			Throws:                 targetSig.ThrowsType,
			ErrorCases:             targetCases,
		})
	}
	owned := map[string]bool{}
	for _, fact := range collector.lifecycle {
		if fact.Kind == "birth" && fact.TypeName == "[]u8" {
			owned[fact.ValueID] = true
		}
	}
	walker := asyncBorrowLeaseWalkerV3{
		builder:      &builder,
		sites:        sites,
		siteBySource: siteBySource,
		owned:        owned,
	}
	walker.walkStmts(fn.Decl.Body, asyncBorrowLeaseContextV3{})
	if walker.refusal == nil {
		walker.checkUseAfterLease()
	}
	if walker.refusal != nil {
		return AsyncBorrowLeaseCertificateV3{}, walker.refusal
	}
	if len(walker.leases) != 0 {
		carrier = true
	}
	if !carrier {
		return AsyncBorrowLeaseCertificateV3{}, builder.refuse(
			AsyncBorrowLeaseRefusalNoCarrierV3, "function",
			"no owned []u8 result, owned []u8 join, or retained borrow lease")
	}
	layout, err := runtimeabi.NewAsyncSliceU8CarrierLayoutV3()
	if err != nil {
		return AsyncBorrowLeaseCertificateV3{}, err
	}
	certificate := AsyncBorrowLeaseCertificateV3{
		Schema:                 AsyncBorrowLeaseCertificateSchemaV3,
		Status:                 runtimeabi.AsyncSliceU8CarrierStatusV3,
		Selection:              runtimeabi.AsyncSliceU8CarrierSelectionV3,
		CarrierContract:        layout.Digest,
		FunctionID:             functionID,
		Module:                 fn.Module,
		PredecessorSchema:      AsyncNativeAdmissionSchemaV3,
		PredecessorRefusal:     predecessorCode,
		SourceBodyDigest:       bodyDigest,
		FunctionContractDigest: contractDigest,
		RequiresMemoryDomain:   requiresMemory,
		LogicalCallABIDigest:   logicalDigest,
		Result:                 result,
		Throws:                 sig.ThrowsType,
		ErrorCases:             errorCases,
		AwaitSites:             walker.sites,
		Leases:                 walker.leases,
	}
	certificate.Digest, err = asyncBorrowLeaseCertificateDigestV3(certificate)
	if err != nil {
		return AsyncBorrowLeaseCertificateV3{}, err
	}
	return certificate, nil
}

// ValidateAsyncBorrowLeaseCertificateV3 rejects every certificate that is not
// the exact replay of checked source.
func ValidateAsyncBorrowLeaseCertificateV3(
	checked *CheckedProgram,
	certificate AsyncBorrowLeaseCertificateV3,
) error {
	if certificate.Schema != AsyncBorrowLeaseCertificateSchemaV3 ||
		certificate.Status != runtimeabi.AsyncSliceU8CarrierStatusV3 ||
		certificate.Selection != runtimeabi.AsyncSliceU8CarrierSelectionV3 {
		return fmt.Errorf("async borrow lease v3: schema, status, or selection mismatch")
	}
	digest, err := asyncBorrowLeaseCertificateDigestV3(certificate)
	if err != nil {
		return err
	}
	if certificate.Digest != digest {
		return fmt.Errorf("async borrow lease v3: certificate digest mismatch")
	}
	rebuilt, err := BuildAsyncBorrowLeaseCertificateV3(checked, certificate.FunctionID)
	if err != nil {
		return fmt.Errorf("async borrow lease v3: source replay: %w", err)
	}
	if !reflect.DeepEqual(certificate, rebuilt) {
		return fmt.Errorf("async borrow lease v3: certificate does not match checked source")
	}
	return nil
}

func asyncBorrowLeaseCertificateDigestV3(
	certificate AsyncBorrowLeaseCertificateV3,
) (string, error) {
	certificate.Digest = ""
	raw, err := json.Marshal(certificate)
	if err != nil {
		return "", fmt.Errorf("async borrow lease v3: encode certificate: %w", err)
	}
	sum := sha256.Sum256(raw)
	return "async-borrow-lease-cert:sha256:" + hex.EncodeToString(sum[:]), nil
}

func asyncBorrowLeaseShapeCodeV3(code string) bool {
	switch code {
	case "ASYNCV3P1104", "ASYNCV3P1105", "ASYNCV3P1106", "ASYNCV3P1107", "ASYNCV3P1108",
		"ASYNCV3P1109", "ASYNCV3P1110":
		return true
	}
	return false
}

type asyncBorrowLeaseBuilderV3 struct {
	checked    *CheckedProgram
	functionID string
	source     string
	fn         CheckedFunc
	sig        FuncSig
}

func (b *asyncBorrowLeaseBuilderV3) refuse(
	code string,
	subject string,
	reason string,
) *AsyncBorrowLeaseRefusalV3 {
	return &AsyncBorrowLeaseRefusalV3{
		Code:       code,
		FunctionID: b.functionID,
		Source:     b.source,
		Subject:    subject,
		Reason:     reason,
	}
}

// scanTypes repeats the P1 shape scan and keeps only the set-7 leaves: Int,
// owned or borrowed non-nested []u8, and a checked no-payload error enum.
func (b *asyncBorrowLeaseBuilderV3) scanTypes(targets []string) *AsyncBorrowLeaseRefusalV3 {
	type leaf struct {
		subject   string
		typeName  string
		ownership string
	}
	best := asyncNativeShapeFeatureV3{}
	bestSubject := ""
	keep := func(subject string, feature asyncNativeShapeFeatureV3) {
		if feature.code != "ASYNCV3P1105" && feature.priority > best.priority {
			best, bestSubject = feature, subject
		}
	}
	consider := func(item leaf) {
		keep(item.subject, asyncNativeTypeFeatureV3(item.typeName, item.ownership, false,
			b.checked.Types, map[string]bool{}))
	}
	signature := func(prefix string, sig FuncSig) {
		if sig.Generic || sig.GenericArity != 0 {
			keep(prefix+":generic", asyncNativeTypedFeatureV3())
		}
		for index, typeName := range sig.ParamTypes {
			ownership := ""
			if index < len(sig.ParamOwnership) {
				ownership = sig.ParamOwnership[index]
			}
			consider(leaf{fmt.Sprintf("%s:param:%d", prefix, index), typeName, ownership})
		}
		consider(leaf{prefix + ":return", sig.ReturnType, sig.ReturnOwnership})
	}
	signature("function", b.sig)
	for _, name := range asyncBorrowLeaseSortedLocalsV3(b.fn.Locals) {
		consider(leaf{"local:" + name, b.fn.Locals[name].TypeName, ""})
	}
	for _, target := range targets {
		if targetSig, ok := b.checked.FuncSigs[target]; ok {
			signature("await:"+target, targetSig)
		}
	}
	if best.priority == 0 {
		return nil
	}
	code := AsyncBorrowLeaseRefusalTypedV3
	switch best.code {
	case "ASYNCV3P1106":
		code = AsyncBorrowLeaseRefusalCollectionV3
	case "ASYNCV3P1107":
		code = AsyncBorrowLeaseRefusalViewV3
	case "ASYNCV3P1108":
		code = AsyncBorrowLeaseRefusalAffineV3
	case "ASYNCV3P1109", "ASYNCV3P1110":
		code = AsyncBorrowLeaseRefusalPointerV3
	}
	refusal := b.refuse(code, bestSubject, best.reason)
	refusal.PredecessorCode = best.code
	return refusal
}

func asyncBorrowLeaseSortedLocalsV3(locals map[string]LocalInfo) []string {
	names := make([]string, 0, len(locals))
	for name := range locals {
		names = append(names, name)
	}
	for i := 1; i < len(names); i++ {
		for j := i; j > 0 && names[j] < names[j-1]; j-- {
			names[j], names[j-1] = names[j-1], names[j]
		}
	}
	return names
}

func (b *asyncBorrowLeaseBuilderV3) resultKind(
	subject string,
	sig FuncSig,
) (string, *AsyncBorrowLeaseRefusalV3) {
	switch sig.ReturnType {
	case "[]u8":
		if sig.ReturnOwnership == "borrow" {
			return "", b.refuse(AsyncBorrowLeaseRefusalEscapedV3, subject,
				"a borrowed []u8 result would extend a lease past its await")
		}
		return AsyncBorrowLeaseResultOwnedU8V3, nil
	case "Int", "i32":
		return AsyncBorrowLeaseResultScalarV3, nil
	case "", "void", "Unit":
		return AsyncBorrowLeaseResultUnitV3, nil
	}
	return "", b.refuse(AsyncBorrowLeaseRefusalTypedV3, subject,
		fmt.Sprintf("result %q is outside set 7", sig.ReturnType))
}

func (b *asyncBorrowLeaseBuilderV3) errorCases(
	subject string,
	typeName string,
) (uint64, *AsyncBorrowLeaseRefusalV3) {
	if typeName == "" {
		return 0, nil
	}
	info := b.checked.Types[typeName]
	if info == nil || info.Kind != TypeEnum || len(info.EnumCases) == 0 {
		return 0, b.refuse(AsyncBorrowLeaseRefusalErrorTypeV3, subject,
			fmt.Sprintf("checked error %q is not a no-payload enum", typeName))
	}
	for index, enumCase := range info.EnumCases {
		if len(enumCase.PayloadTypes) != 0 || int(enumCase.Ordinal) != index {
			return 0, b.refuse(AsyncBorrowLeaseRefusalErrorTypeV3, subject,
				fmt.Sprintf("checked error case %q is not a no-payload ordinal", enumCase.Name))
		}
	}
	return uint64(len(info.EnumCases)), nil
}

type asyncBorrowLeaseContextV3 struct {
	loop     bool
	deferred bool
	assign   string
}

type asyncBorrowLeaseUseV3 struct {
	name     string
	sequence int
}

type asyncBorrowLeaseWalkerV3 struct {
	builder      *asyncBorrowLeaseBuilderV3
	sites        []AsyncBorrowLeaseAwaitSiteV3
	siteBySource map[string]int
	owned        map[string]bool
	leases       []AsyncBorrowLeaseV3
	leaseEnds    []int
	uses         []asyncBorrowLeaseUseV3
	closures     int
	refusal      *AsyncBorrowLeaseRefusalV3
}

func (w *asyncBorrowLeaseWalkerV3) fail(code, subject, reason string) {
	if w.refusal == nil {
		w.refusal = w.builder.refuse(code, subject, reason)
	}
}

func (w *asyncBorrowLeaseWalkerV3) walkStmts(stmts []frontend.Stmt, ctx asyncBorrowLeaseContextV3) {
	for _, stmt := range stmts {
		w.walkStmt(stmt, ctx)
	}
}

func (w *asyncBorrowLeaseWalkerV3) walkStmt(stmt frontend.Stmt, ctx asyncBorrowLeaseContextV3) {
	if stmt == nil || w.refusal != nil {
		return
	}
	loop := ctx
	loop.loop = true
	switch value := stmt.(type) {
	case *frontend.LetStmt:
		w.walkExpr(value.Value, ctx)
	case *frontend.AssignStmt:
		w.walkExpr(value.Target, ctx)
		assign := ctx
		if ident, ok := value.Target.(*frontend.IdentExpr); ok {
			assign.assign = ident.Name
		}
		w.walkExpr(value.Value, assign)
		w.walkExpr(value.CompoundValue, ctx)
	case *frontend.ReturnStmt:
		w.walkExpr(value.Value, ctx)
	case *frontend.ThrowStmt:
		w.walkExpr(value.Value, ctx)
	case *frontend.PrintStmt:
		w.walkExpr(value.Value, ctx)
	case *frontend.ExprStmt:
		w.walkExpr(value.Expr, ctx)
	case *frontend.ExpectStmt:
		w.walkExpr(value.Cond, ctx)
	case *frontend.DropStmt:
		w.walkExpr(value.Value, ctx)
	case *frontend.FreeStmt:
		w.walkExpr(value.Value, ctx)
	case *frontend.IfStmt:
		w.walkExpr(value.Cond, ctx)
		w.walkStmts(value.Then, ctx)
		w.walkStmts(value.Else, ctx)
	case *frontend.IfLetStmt:
		w.walkExpr(value.Value, ctx)
		w.walkExpr(value.Pattern, ctx)
		w.walkStmts(value.Then, ctx)
		w.walkStmts(value.Else, ctx)
	case *frontend.WhileStmt:
		w.walkExpr(value.Cond, loop)
		w.walkStmts(value.Body, loop)
	case *frontend.ForRangeStmt:
		for _, expr := range []frontend.Expr{value.Start, value.End, value.Iterable} {
			w.walkExpr(expr, ctx)
		}
		w.walkStmts(value.Body, loop)
	case *frontend.MatchStmt:
		w.walkExpr(value.Value, ctx)
		for _, item := range value.Cases {
			w.walkExpr(item.Pattern, ctx)
			w.walkExpr(item.Guard, ctx)
			w.walkStmts(item.Body, ctx)
		}
	case *frontend.DeferStmt:
		deferred := ctx
		deferred.deferred = true
		w.walkStmts(value.Body, deferred)
	case *frontend.UnsafeStmt:
		w.walkStmts(value.Body, ctx)
	case *frontend.IslandStmt:
		w.walkExpr(value.Size, ctx)
		w.walkStmts(value.Body, ctx)
	case *frontend.BreakStmt, *frontend.ContinueStmt:
	default:
		w.fail(AsyncBorrowLeaseRefusalFrameV3, fmt.Sprintf("%T", stmt),
			"statement is outside the checked lease walk")
	}
}

func (w *asyncBorrowLeaseWalkerV3) use(name string) {
	w.uses = append(w.uses, asyncBorrowLeaseUseV3{name: name, sequence: len(w.uses)})
}

func (w *asyncBorrowLeaseWalkerV3) walkExpr(expr frontend.Expr, ctx asyncBorrowLeaseContextV3) {
	if expr == nil || w.refusal != nil {
		return
	}
	plain := ctx
	plain.assign = ""
	switch value := expr.(type) {
	case *frontend.IdentExpr:
		w.use(value.Name)
	case *frontend.NumberExpr, *frontend.StringLitExpr, *frontend.BoolLitExpr,
		*frontend.NoneLitExpr, *frontend.SomePatternExpr, *frontend.EnumCasePatternExpr:
	case *frontend.ClosureExpr:
		w.closures++
		for _, capture := range value.Captures {
			w.use(capture.Name)
		}
	case *frontend.AwaitExpr:
		w.walkAwait(value, ctx)
	case *frontend.TryExpr:
		w.walkExpr(value.X, ctx)
	case *frontend.UnaryExpr:
		w.walkExpr(value.X, plain)
	case *frontend.BinaryExpr:
		w.walkExpr(value.Left, plain)
		w.walkExpr(value.Right, plain)
	case *frontend.CallExpr:
		w.use(value.Name)
		for _, arg := range value.Args {
			w.walkExpr(arg, plain)
		}
	case *frontend.StructLitExpr:
		for _, field := range value.Fields {
			w.walkExpr(field.Value, plain)
		}
	case *frontend.FieldAccessExpr:
		w.walkExpr(value.Base, plain)
	case *frontend.IndexExpr:
		w.walkExpr(value.Base, plain)
		w.walkExpr(value.Index, plain)
	case *frontend.MatchExpr:
		w.walkExpr(value.Value, plain)
		for _, item := range value.Cases {
			for _, child := range []frontend.Expr{item.Pattern, item.Guard, item.Value} {
				w.walkExpr(child, plain)
			}
		}
	case *frontend.CatchExpr:
		w.walkExpr(value.Call, plain)
		for _, item := range value.Cases {
			for _, child := range []frontend.Expr{item.Pattern, item.Guard, item.Value} {
				w.walkExpr(child, plain)
			}
		}
	default:
		w.fail(AsyncBorrowLeaseRefusalFrameV3, fmt.Sprintf("%T", expr),
			"expression is outside the checked lease walk")
	}
}

func (w *asyncBorrowLeaseWalkerV3) walkAwait(
	await *frontend.AwaitExpr,
	ctx asyncBorrowLeaseContextV3,
) {
	call, ok := await.X.(*frontend.CallExpr)
	index, found := w.siteBySource[frontend.FormatPos(await.At)]
	if !ok || !found {
		w.fail(AsyncBorrowLeaseRefusalFrameV3, frontend.FormatPos(await.At),
			"await site is not a checked P1 await site")
		return
	}
	site := &w.sites[index]
	targetSig := w.builder.checked.FuncSigs[site.Target]
	plain := ctx
	plain.assign = ""
	for _, arg := range call.Args {
		w.walkExpr(arg, plain)
	}
	if w.refusal != nil {
		return
	}
	consumed := map[string]bool{}
	for param, arg := range call.Args {
		if asyncBorrowLeaseParamV3(targetSig, param) != "consume" {
			continue
		}
		if ident, ok := arg.(*frontend.IdentExpr); ok {
			consumed[ident.Name] = true
		}
	}
	for param, arg := range call.Args {
		if param >= len(targetSig.ParamTypes) || targetSig.ParamTypes[param] != "[]u8" ||
			asyncBorrowLeaseParamV3(targetSig, param) == "consume" {
			continue
		}
		subject := fmt.Sprintf("%s:param:%d", site.NodeID, param)
		if ctx.loop || ctx.deferred {
			w.fail(AsyncBorrowLeaseRefusalFrameV3, subject,
				"a lease in a loop or deferred body is not one frame site")
			return
		}
		ident, ok := arg.(*frontend.IdentExpr)
		if !ok {
			w.fail(AsyncBorrowLeaseRefusalInexactSourceV3, subject,
				"a field, index, call, or computed view is not an exact lease source")
			return
		}
		kind, sourceID, frame := w.leaseSource(ident.Name)
		if kind == "" {
			w.fail(AsyncBorrowLeaseRefusalInexactSourceV3, subject,
				fmt.Sprintf("view %q is not a direct caller parameter or retained owner",
					ident.Name))
			return
		}
		if consumed[ident.Name] {
			w.fail(AsyncBorrowLeaseRefusalConsumeV3, subject,
				fmt.Sprintf("the same await consumes leased source %q", ident.Name))
			return
		}
		if ctx.assign == ident.Name {
			w.fail(AsyncBorrowLeaseRefusalConsumeV3, subject,
				fmt.Sprintf("the await result overwrites leased source %q", ident.Name))
			return
		}
		lease := AsyncBorrowLeaseV3{
			ID:          fmt.Sprintf("lease:%04d", len(w.leases)),
			Kind:        kind,
			SourceID:    sourceID,
			TypeName:    "[]u8",
			SiteID:      site.NodeID,
			TargetParam: param,
			Frame:       frame,
			ResumeCheck: AsyncBorrowLeaseResumeCheckV3,
			Extension:   AsyncBorrowLeaseExtensionV3,
			Births:      0,
			Forbids:     append([]string(nil), AsyncBorrowLeaseForbiddenV3...),
		}
		w.leases = append(w.leases, lease)
		w.leaseEnds = append(w.leaseEnds, len(w.uses))
		site.LeaseIDs = append(site.LeaseIDs, lease.ID)
	}
}

func asyncBorrowLeaseParamV3(sig FuncSig, index int) string {
	if index < len(sig.ParamOwnership) {
		return sig.ParamOwnership[index]
	}
	return ""
}

// leaseSource names the exact source of one borrowed []u8 argument.
func (w *asyncBorrowLeaseWalkerV3) leaseSource(name string) (string, string, string) {
	sig := w.builder.sig
	for index, param := range sig.ParamNames {
		if param != name || index >= len(sig.ParamTypes) || sig.ParamTypes[index] != "[]u8" {
			continue
		}
		if asyncBorrowLeaseParamV3(sig, index) == "consume" {
			if w.owned["param:"+name] {
				return AsyncBorrowLeaseKindRetainedOwnerV3, "param:" + name, "task"
			}
			return "", "", ""
		}
		return AsyncBorrowLeaseKindCallerFrameV3, "param:" + name, "parent"
	}
	info, ok := w.builder.fn.Locals[name]
	if !ok || info.TypeName != "[]u8" {
		return "", "", ""
	}
	if w.owned["local:"+name] || w.owned["source:"+name] {
		return AsyncBorrowLeaseKindRetainedOwnerV3, "local:" + name, "task"
	}
	return "", "", ""
}

// checkUseAfterLease refuses a caller-frame lease whose source is read after
// its await resumes, and any closure in a lease-bearing body.
func (w *asyncBorrowLeaseWalkerV3) checkUseAfterLease() {
	if len(w.leases) != 0 && w.closures != 0 {
		w.fail(AsyncBorrowLeaseRefusalEscapedV3, "closure",
			"a closure may capture a leased source")
		return
	}
	for index, lease := range w.leases {
		if lease.Kind != AsyncBorrowLeaseKindCallerFrameV3 {
			continue
		}
		name := lease.SourceID[len("param:"):]
		for _, use := range w.uses[w.leaseEnds[index]:] {
			if use.name == name {
				w.fail(AsyncBorrowLeaseRefusalEscapedV3, lease.ID,
					fmt.Sprintf("caller view %q is read after its lease ends", name))
				return
			}
		}
	}
}
