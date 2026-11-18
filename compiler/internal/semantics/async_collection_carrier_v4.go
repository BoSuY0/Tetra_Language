package semantics

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"sort"
	"strings"

	"tetra_language/compiler/internal/callabi"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/runtimeabi"
)

// The D4-P6 certificate of async_task_typed_carriers_successor_v4.md section 5
// for the set-8 and set-9 collection carriers. It is checked-source evidence
// over the P1 refusal ASYNCV3P1106 only. It admits no source, selects no
// runtime, and lifts neither ASYNCV2001 nor ASYNCV1001.
const (
	AsyncCollectionCertificateSchemaV4 = "tetra.async-collection-carrier-certificate.v4"

	AsyncCollectionRefusalPredecessorV4 = "ASYNCV4P6001"
	AsyncCollectionRefusalScalarRouteV4 = "ASYNCV4P6002"
	AsyncCollectionRefusalViewV4        = "ASYNCV4P6003"
	AsyncCollectionRefusalAffineV4      = "ASYNCV4P6004"
	AsyncCollectionRefusalPointerV4     = "ASYNCV4P6005"
	AsyncCollectionRefusalGenericArgV4  = "ASYNCV4P6006"
	AsyncCollectionRefusalLayoutV4      = "ASYNCV4P6007"
	AsyncCollectionRefusalShapeV4       = "ASYNCV4P6008"
	AsyncCollectionRefusalErrorTypeV4   = "ASYNCV4P6009"
	AsyncCollectionRefusalOwnershipV4   = "ASYNCV4P6010"
	AsyncCollectionRefusalAwaitV4       = "ASYNCV4P6011"
	AsyncCollectionRefusalBorrowedU8V4  = "ASYNCV4P6012"
)

// Frame value classes and argument transfers of a P6 Task.
const (
	AsyncCollectionClassScalarV4        = "scalar"
	AsyncCollectionClassErrorEnumV4     = "error_enum"
	AsyncCollectionClassBorrowedInputV4 = "borrowed_input"
	AsyncCollectionClassCarrierV4       = "carrier"

	AsyncCollectionTransferCopyV4  = "scalar_copy"
	AsyncCollectionTransferLeaseV4 = "parent_lease"
	AsyncCollectionTransferMoveV4  = "move_token"
)

// AsyncCollectionCarrierRefusalV4 is a typed refusal. PredecessorCode is the
// P1 refusal it maps, when the refusal comes from the predecessor certificate.
type AsyncCollectionCarrierRefusalV4 struct {
	Code            string
	FunctionID      string
	Source          string
	Subject         string
	Reason          string
	PredecessorCode string
}

func (r *AsyncCollectionCarrierRefusalV4) Error() string {
	return fmt.Sprintf(
		"%s: %s async collection carrier certificate for %q refused at %s: %s",
		r.Source, r.Code, r.FunctionID, r.Subject, r.Reason,
	)
}

// A short local name keeps the certificate fields within the line limit.
type asyncCollectionLayoutAliasV4 = runtimeabi.AsyncCollectionCarrierLayoutV4

// AsyncCollectionScalarSlotV4 pins one scalar outcome v4 layout, an i32 result
// or a no-payload checked error enum, by its exact fields and layout digest.
type AsyncCollectionScalarSlotV4 struct {
	Kind      string `json:"kind"`
	TypeName  string `json:"type_name"`
	Size      uint32 `json:"size"`
	Align     uint32 `json:"align"`
	CaseCount uint32 `json:"case_count"`
	Digest    string `json:"digest"`
}

type AsyncCollectionCarrierCertificateV4 struct {
	Schema                 string                        `json:"schema"`
	Status                 string                        `json:"status"`
	Selection              string                        `json:"selection"`
	CarrierContract        string                        `json:"carrier_contract"`
	FunctionID             string                        `json:"function_id"`
	Module                 string                        `json:"module,omitempty"`
	PredecessorSchema      string                        `json:"predecessor_schema"`
	PredecessorRefusal     string                        `json:"predecessor_refusal"`
	SourceBodyDigest       string                        `json:"source_body_digest"`
	FunctionContractDigest string                        `json:"function_contract_digest"`
	RequiresMemoryDomain   bool                          `json:"requires_memory_domain"`
	LogicalCallABIDigest   string                        `json:"logical_call_abi_digest"`
	GenericArgs            []string                      `json:"generic_args,omitempty"`
	ResultClass            string                        `json:"result_class"`
	ResultScalar           *AsyncCollectionScalarSlotV4  `json:"result_scalar,omitempty"`
	ResultCarrier          *asyncCollectionLayoutAliasV4 `json:"result_carrier,omitempty"`
	Error                  *AsyncCollectionScalarSlotV4  `json:"error,omitempty"`
	FrameValues            []AsyncCollectionFrameValueV4 `json:"frame_values"`
	AwaitSites             []AsyncCollectionAwaitSiteV4  `json:"await_sites"`
	Births                 int                           `json:"births"`
	Digest                 string                        `json:"digest"`
}

// AsyncCollectionFrameValueV4 is one parameter or local kept in the Task frame.
// Carrier is set only for an owned or borrowed collection carrier value.
type AsyncCollectionFrameValueV4 struct {
	Name      string                        `json:"name"`
	Origin    string                        `json:"origin"`
	TypeName  string                        `json:"type_name"`
	Ownership string                        `json:"ownership,omitempty"`
	Class     string                        `json:"class"`
	ElemType  string                        `json:"elem_type,omitempty"`
	Carrier   *asyncCollectionLayoutAliasV4 `json:"carrier,omitempty"`
}

// AsyncCollectionArgumentV4 is one argument edge of an await target.
type AsyncCollectionArgumentV4 struct {
	Index     int    `json:"index"`
	TypeName  string `json:"type_name"`
	Ownership string `json:"ownership,omitempty"`
	Transfer  string `json:"transfer"`
}

// AsyncCollectionAwaitSiteV4 binds one await to the carriers of its target.
// ResultTransfer is move_token for an owned carrier and parent_lease for the
// borrowed []bool carrier; neither is a birth. ResultSource is the proved
// origin of the one result resource: "argument:<i>" when every return of the
// target passes argument i through unchanged, or "fresh" when the target
// returns a new allocation and owns every consumed argument to its release.
type AsyncCollectionAwaitSiteV4 struct {
	NodeID                 string                       `json:"node_id"`
	Source                 string                       `json:"source"`
	Target                 string                       `json:"target"`
	TargetFunctionContract string                       `json:"target_function_contract"`
	GenericArgs            []string                     `json:"generic_args,omitempty"`
	Arguments              []AsyncCollectionArgumentV4  `json:"arguments"`
	Result                 asyncCollectionLayoutAliasV4 `json:"result"`
	Error                  *AsyncCollectionScalarSlotV4 `json:"error,omitempty"`
	ResultTransfer         string                       `json:"result_transfer"`
	ResultSource           string                       `json:"result_source"`
	ResultBirths           int                          `json:"result_births"`
}

// AsyncCollectionResultFreshV4 is the ResultSource of a target that returns a
// new allocation; AsyncCollectionResultArgumentPrefixV4 prefixes an argument.
const (
	AsyncCollectionResultFreshV4          = "fresh"
	AsyncCollectionResultArgumentPrefixV4 = "argument:"
)

// Throwing reports whether the certified function has a checked error carrier.
func (c AsyncCollectionCarrierCertificateV4) Throwing() bool {
	return c.Error != nil
}

// BuildAsyncCollectionCarrierCertificateV4 certifies one checked set-8 or
// set-9 Task whose every frame value and carrier is Int, Bool, a no-payload
// checked error, a borrowed []i32/[]u16/[]bool input, or one exact section-5
// carrier. Every other shape is refused with a stable ASYNCV4P6 code.
func BuildAsyncCollectionCarrierCertificateV4(
	checked *CheckedProgram,
	functionID string,
) (AsyncCollectionCarrierCertificateV4, error) {
	if checked == nil {
		return AsyncCollectionCarrierCertificateV4{}, fmt.Errorf(
			"async collection carrier v4: checked program is nil")
	}
	_, err := BuildAsyncNativeAdmissionCertificateV3(checked, functionID)
	if err == nil {
		fn, _ := asyncNativeCheckedFunctionV3(checked, functionID)
		return AsyncCollectionCarrierCertificateV4{}, &AsyncCollectionCarrierRefusalV4{
			Code:       AsyncCollectionRefusalScalarRouteV4,
			FunctionID: functionID,
			Source:     frontend.FormatPos(fn.Decl.Pos),
			Subject:    "function",
			Reason:     "the v3 scalar certificate already covers this Task",
		}
	}
	var predecessor *AsyncNativeAdmissionRefusalV3
	if !errors.As(err, &predecessor) {
		return AsyncCollectionCarrierCertificateV4{}, fmt.Errorf(
			"async collection carrier v4: predecessor: %w", err)
	}
	if predecessor.Code != "ASYNCV3P1106" {
		return AsyncCollectionCarrierCertificateV4{}, asyncCollectionPredecessorRefusalV4(
			predecessor)
	}

	fn, _ := asyncNativeCheckedFunctionV3(checked, functionID)
	sig := checked.FuncSigs[functionID]
	contractDigest, err := FunctionContractDigest(functionID, sig)
	if err != nil {
		return AsyncCollectionCarrierCertificateV4{}, fmt.Errorf(
			"async collection carrier v4: function %q contract: %w", functionID, err)
	}
	requiresMemory := asyncNativeEffectsRequireMemoryV3(sig.Effects)
	logicalDigest, err := callabi.DeriveLogicalCallABIDigestV3(callabi.LogicalCallABIRequestV3{
		FunctionContractDigest: contractDigest,
		RequiresMemDomain:      requiresMemory,
	})
	if err != nil {
		return AsyncCollectionCarrierCertificateV4{}, fmt.Errorf(
			"async collection carrier v4: function %q logical CallABI: %w", functionID, err)
	}
	collector := asyncNativeSourceCollectorV3{
		checked:          checked,
		fn:               fn,
		sig:              sig,
		descriptorByType: asyncNativeDescriptorByTypeV3(checked.FuncSigs),
	}
	collector.recordEntryFacts()
	if err := collector.walkStmts(fn.Decl.Body, nil); err != nil {
		return AsyncCollectionCarrierCertificateV4{}, err
	}
	bodyDigest, err := asyncNativeSourceBodyDigestV3(fn.Decl.Body, collector.nodeKinds)
	if err != nil {
		return AsyncCollectionCarrierCertificateV4{}, fmt.Errorf(
			"async collection carrier v4: function %q source identity: %w", functionID, err)
	}

	classifier := asyncCollectionClassifierV4{
		checked:    checked,
		functionID: functionID,
		source:     frontend.FormatPos(fn.Decl.Pos),
	}
	genericArgs, refusal := classifier.genericArgs(functionID)
	if refusal != nil {
		return AsyncCollectionCarrierCertificateV4{}, refusal
	}
	certificate := AsyncCollectionCarrierCertificateV4{
		Schema:                 AsyncCollectionCertificateSchemaV4,
		Status:                 runtimeabi.AsyncCollectionCarrierStatusV4,
		Selection:              runtimeabi.AsyncCollectionCarrierSelectionV4,
		CarrierContract:        runtimeabi.AsyncCollectionCarrierContractDigestV4(),
		FunctionID:             functionID,
		Module:                 fn.Module,
		PredecessorSchema:      AsyncNativeAdmissionSchemaV3,
		PredecessorRefusal:     predecessor.Code,
		SourceBodyDigest:       bodyDigest,
		FunctionContractDigest: contractDigest,
		RequiresMemoryDomain:   requiresMemory,
		LogicalCallABIDigest:   logicalDigest,
		GenericArgs:            genericArgs,
	}
	if refusal := classifier.taskResult(&certificate, sig, genericArgs); refusal != nil {
		return AsyncCollectionCarrierCertificateV4{}, refusal
	}
	if sig.ThrowsType != "" {
		failure, refusal := classifier.errorCarrier("result:throws", sig.ThrowsType)
		if refusal != nil {
			return AsyncCollectionCarrierCertificateV4{}, refusal
		}
		certificate.Error = failure
	}
	certificate.FrameValues, refusal = classifier.frameValues(fn, sig)
	if refusal != nil {
		return AsyncCollectionCarrierCertificateV4{}, refusal
	}
	certificate.AwaitSites = make([]AsyncCollectionAwaitSiteV4, 0, len(collector.awaits))
	for _, site := range collector.awaits {
		await, refusal := classifier.awaitSite(site)
		if refusal != nil {
			return AsyncCollectionCarrierCertificateV4{}, refusal
		}
		certificate.AwaitSites = append(certificate.AwaitSites, await)
	}
	if len(certificate.AwaitSites) == 0 {
		return AsyncCollectionCarrierCertificateV4{}, classifier.refuse(
			AsyncCollectionRefusalAwaitV4, "function", "the Task has no collection await")
	}
	certificate.Digest, err = asyncCollectionCertificateDigestV4(certificate)
	if err != nil {
		return AsyncCollectionCarrierCertificateV4{}, err
	}
	return certificate, nil
}

// ValidateAsyncCollectionCarrierCertificateV4 rejects every certificate that
// is not the exact replay of checked source.
func ValidateAsyncCollectionCarrierCertificateV4(
	checked *CheckedProgram,
	certificate AsyncCollectionCarrierCertificateV4,
) error {
	if certificate.Schema != AsyncCollectionCertificateSchemaV4 ||
		certificate.Status != runtimeabi.AsyncCollectionCarrierStatusV4 ||
		certificate.Selection != runtimeabi.AsyncCollectionCarrierSelectionV4 {
		return fmt.Errorf("async collection carrier v4: schema, status, or selection mismatch")
	}
	digest, err := asyncCollectionCertificateDigestV4(certificate)
	if err != nil {
		return err
	}
	if certificate.Digest != digest {
		return fmt.Errorf("async collection carrier v4: certificate digest mismatch")
	}
	if certificate.Births != 0 {
		return fmt.Errorf("async collection carrier v4: a consumer Task births no allocation")
	}
	if certificate.ResultCarrier != nil {
		if err := runtimeabi.ValidateAsyncCollectionCarrierLayoutV4(
			*certificate.ResultCarrier); err != nil {
			return err
		}
	}
	for _, value := range certificate.FrameValues {
		if value.Carrier != nil {
			err := runtimeabi.ValidateAsyncCollectionCarrierLayoutV4(*value.Carrier)
			if err != nil {
				return err
			}
		}
	}
	for _, site := range certificate.AwaitSites {
		if err := runtimeabi.ValidateAsyncCollectionCarrierLayoutV4(site.Result); err != nil {
			return err
		}
		if site.ResultBirths != 0 {
			return fmt.Errorf("async collection carrier v4: an await result move is a birth")
		}
	}
	rebuilt, err := BuildAsyncCollectionCarrierCertificateV4(checked, certificate.FunctionID)
	if err != nil {
		return fmt.Errorf("async collection carrier v4: source replay: %w", err)
	}
	if !reflect.DeepEqual(certificate, rebuilt) {
		return fmt.Errorf("async collection carrier v4: certificate does not match checked source")
	}
	return nil
}

func asyncCollectionCertificateDigestV4(
	certificate AsyncCollectionCarrierCertificateV4,
) (string, error) {
	certificate.Digest = ""
	raw, err := json.Marshal(certificate)
	if err != nil {
		return "", fmt.Errorf("async collection carrier v4: encode certificate: %w", err)
	}
	sum := sha256.Sum256(raw)
	return "async-collection-carrier-cert:sha256:" + hex.EncodeToString(sum[:]), nil
}

// asyncCollectionPredecessorRefusalV4 maps a P1 refusal other than P1106 to
// the P6 family that still refuses it, and keeps the P1 code.
func asyncCollectionPredecessorRefusalV4(
	predecessor *AsyncNativeAdmissionRefusalV3,
) *AsyncCollectionCarrierRefusalV4 {
	code := AsyncCollectionRefusalPredecessorV4
	switch predecessor.Code {
	case "ASYNCV3P1104":
		code = AsyncCollectionRefusalScalarRouteV4
	case "ASYNCV3P1105":
		code = AsyncCollectionRefusalBorrowedU8V4
	case "ASYNCV3P1107":
		code = AsyncCollectionRefusalViewV4
	case "ASYNCV3P1108":
		code = AsyncCollectionRefusalAffineV4
	case "ASYNCV3P1109", "ASYNCV3P1110":
		code = AsyncCollectionRefusalPointerV4
	}
	return &AsyncCollectionCarrierRefusalV4{
		Code:            code,
		FunctionID:      predecessor.FunctionID,
		Source:          predecessor.Source,
		Subject:         "predecessor",
		Reason:          predecessor.Reason,
		PredecessorCode: predecessor.Code,
	}
}

type asyncCollectionClassifierV4 struct {
	checked    *CheckedProgram
	functionID string
	source     string
}

func (c asyncCollectionClassifierV4) refuse(
	code string,
	subject string,
	reason string,
) *AsyncCollectionCarrierRefusalV4 {
	return &AsyncCollectionCarrierRefusalV4{
		Code:       code,
		FunctionID: c.functionID,
		Source:     c.source,
		Subject:    subject,
		Reason:     reason,
	}
}

// genericArgs returns the checked type arguments of a monomorphized generic
// instance. Every argument must be exactly []i32.
func (c asyncCollectionClassifierV4) genericArgs(
	functionID string,
) ([]string, *AsyncCollectionCarrierRefusalV4) {
	for index := strings.Index(functionID, "__"); index > 0; {
		base := functionID[:index]
		if template, ok := c.checked.FuncSigs[base]; ok && template.Generic {
			args, ok := asyncScalarDecodeGenericArgsV4(functionID[index+2:], c.checked.Types)
			if !ok || len(args) != template.GenericArity {
				return nil, c.refuse(AsyncCollectionRefusalGenericArgV4, "generic:"+functionID,
					"generic instance arguments cannot be decoded")
			}
			for _, arg := range args {
				if arg != "[]i32" {
					return nil, c.refuse(AsyncCollectionRefusalGenericArgV4,
						"generic:"+functionID, fmt.Sprintf("type argument %q is not []i32", arg))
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

func asyncCollectionScalarTypeV4(typeName string) bool {
	return typeName == "i32" || typeName == "Int" || typeName == "bool" || typeName == "Bool"
}

func (c asyncCollectionClassifierV4) taskResult(
	certificate *AsyncCollectionCarrierCertificateV4,
	sig FuncSig,
	genericArgs []string,
) *AsyncCollectionCarrierRefusalV4 {
	if sig.ReturnType == "i32" || sig.ReturnType == "Int" {
		layout, refusal := c.scalar().carrier("result:return", "i32", nil)
		if refusal != nil {
			return c.refuse(AsyncCollectionRefusalLayoutV4, "result:return", refusal.Reason)
		}
		certificate.ResultClass = AsyncCollectionClassScalarV4
		certificate.ResultScalar = &AsyncCollectionScalarSlotV4{
			Kind:      string(layout.Kind),
			TypeName:  layout.TypeName,
			Size:      layout.Size,
			Align:     layout.Align,
			CaseCount: layout.CaseCount,
			Digest:    layout.Digest,
		}
		return nil
	}
	layout, refusal := c.carrier("result:return", sig.ReturnType, sig.ReturnOwnership,
		genericArgs)
	if refusal != nil {
		return refusal
	}
	certificate.ResultClass = AsyncCollectionClassCarrierV4
	certificate.ResultCarrier = &layout
	return nil
}

func (c asyncCollectionClassifierV4) scalar() asyncScalarClassifierV4 {
	return asyncScalarClassifierV4{
		checked:    c.checked,
		functionID: c.functionID,
		source:     c.source,
	}
}

// errorCarrier admits a no-payload checked error enum. The shape checks run
// here; the scalar outcome v4 classifier then fixes the layout, and any refusal
// it still gives (a case ordinal that is not its order) is a layout refusal.
func (c asyncCollectionClassifierV4) errorCarrier(
	subject string,
	typeName string,
) (*AsyncCollectionScalarSlotV4, *AsyncCollectionCarrierRefusalV4) {
	info := c.checked.Types[typeName]
	if info == nil || info.Kind != TypeEnum || len(info.EnumCases) == 0 {
		return nil, c.refuse(AsyncCollectionRefusalErrorTypeV4, subject,
			fmt.Sprintf("checked error %q is not a no-payload enum", typeName))
	}
	for _, enumCase := range info.EnumCases {
		if len(enumCase.PayloadTypes) != 0 {
			return nil, c.refuse(AsyncCollectionRefusalErrorTypeV4, subject,
				fmt.Sprintf("checked error case %q has a payload", enumCase.Name))
		}
	}
	layout, refusal := c.scalar().errorCarrier(subject, typeName)
	if refusal != nil {
		return nil, c.refuse(AsyncCollectionRefusalLayoutV4, subject, refusal.Reason)
	}
	return &AsyncCollectionScalarSlotV4{
		Kind:      string(layout.Kind),
		TypeName:  layout.TypeName,
		Size:      layout.Size,
		Align:     layout.Align,
		CaseCount: layout.CaseCount,
		Digest:    layout.Digest,
	}, nil
}

func asyncCollectionBorrowV4(ownership string) bool {
	return ownership == "" || ownership == "borrow"
}

func (c asyncCollectionClassifierV4) frameValues(
	fn CheckedFunc,
	sig FuncSig,
) ([]AsyncCollectionFrameValueV4, *AsyncCollectionCarrierRefusalV4) {
	values := map[string]AsyncCollectionFrameValueV4{}
	for index, name := range sig.ParamNames {
		ownership, typeName := "", ""
		if index < len(sig.ParamOwnership) {
			ownership = sig.ParamOwnership[index]
		}
		if index < len(sig.ParamTypes) {
			typeName = sig.ParamTypes[index]
		}
		values[name] = AsyncCollectionFrameValueV4{
			Name: name, Origin: "param", TypeName: typeName, Ownership: ownership,
		}
	}
	for name, local := range fn.Locals {
		if _, param := values[name]; param || local.TypeName == "" {
			continue
		}
		values[name] = AsyncCollectionFrameValueV4{
			Name: name, Origin: "local", TypeName: local.TypeName,
		}
	}
	names := make([]string, 0, len(values))
	for name := range values {
		names = append(names, name)
	}
	sort.Strings(names)
	frame := make([]AsyncCollectionFrameValueV4, 0, len(names))
	for _, name := range names {
		value := values[name]
		subject := value.Origin + ":" + name
		switch {
		case value.Ownership == "inout":
			return nil, c.refuse(AsyncCollectionRefusalPointerV4, subject,
				"an inout parameter is not a P6 frame value")
		case asyncCollectionScalarTypeV4(value.TypeName):
			value.Class = AsyncCollectionClassScalarV4
		case value.Origin == "local" &&
			value.TypeName == c.checked.FuncSigs[c.functionID].ThrowsType:
			if _, refusal := c.errorCarrier(subject, value.TypeName); refusal != nil {
				return nil, refusal
			}
			value.Class = AsyncCollectionClassErrorEnumV4
		case value.Origin == "param" && asyncCollectionBorrowV4(value.Ownership):
			elem, refusal := c.borrowedInput(subject, value.TypeName)
			if refusal != nil {
				return nil, refusal
			}
			value.Class, value.ElemType = AsyncCollectionClassBorrowedInputV4, elem
		default:
			ownership := "owned"
			if value.Origin == "local" && value.TypeName == "[]bool" {
				// A []bool local holds only a borrowed await result.
				ownership = "borrow"
			}
			layout, refusal := c.carrier(subject, value.TypeName, ownership, nil)
			if refusal != nil {
				return nil, refusal
			}
			value.Class, value.ElemType, value.Carrier = AsyncCollectionClassCarrierV4,
				layout.ElemType, &layout
		}
		frame = append(frame, value)
	}
	if refusal := c.boolLocalsAreBorrowed(frame); refusal != nil {
		return nil, refusal
	}
	return frame, nil
}

// boolLocalsAreBorrowed refuses a []bool local unless an await of the Task
// returns a borrowed []bool and no owned []bool source exists in the frame.
func (c asyncCollectionClassifierV4) boolLocalsAreBorrowed(
	frame []AsyncCollectionFrameValueV4,
) *AsyncCollectionCarrierRefusalV4 {
	locals := false
	for _, value := range frame {
		if value.Origin == "local" && value.TypeName == "[]bool" {
			locals = true
		}
	}
	if !locals {
		return nil
	}
	fn, _ := asyncNativeCheckedFunctionV3(c.checked, c.functionID)
	collector := asyncNativeSourceCollectorV3{
		checked:          c.checked,
		fn:               fn,
		sig:              c.checked.FuncSigs[c.functionID],
		descriptorByType: asyncNativeDescriptorByTypeV3(c.checked.FuncSigs),
	}
	collector.recordEntryFacts()
	if err := collector.walkStmts(fn.Decl.Body, nil); err != nil {
		return c.refuse(AsyncCollectionRefusalPredecessorV4, "local:[]bool", err.Error())
	}
	for _, target := range collector.awaitTargets {
		sig := c.checked.FuncSigs[target]
		if sig.ReturnType == "[]bool" && sig.ReturnOwnership == "borrow" {
			return nil
		}
	}
	return c.refuse(AsyncCollectionRefusalOwnershipV4, "local:[]bool",
		"a []bool local is not a borrowed await result; an owned []bool is outside P6")
}

// borrowedInput admits a borrowed parameter of []i32, []u16, or []bool. Its
// parent lease is retained by the frame; it adds no token or transfer row.
func (c asyncCollectionClassifierV4) borrowedInput(
	subject string,
	typeName string,
) (string, *AsyncCollectionCarrierRefusalV4) {
	switch typeName {
	case "[]i32", "[]u16", "[]bool":
	case "[]u8":
		return "", c.refuse(AsyncCollectionRefusalBorrowedU8V4, subject,
			"a borrowed []u8 input is the P5 lease route")
	default:
		return "", c.refuse(AsyncCollectionRefusalShapeV4, subject,
			fmt.Sprintf("borrowed input %q is outside P6", typeName))
	}
	info := c.checked.Types[typeName]
	if info == nil || info.Kind != TypeSlice || info.SlotCount != 2 {
		return "", c.refuse(AsyncCollectionRefusalLayoutV4, subject,
			fmt.Sprintf("checked %s is not a two-slot slice", typeName))
	}
	return info.ElemType, nil
}

func (c asyncCollectionClassifierV4) awaitSite(
	site AsyncNativeAwaitSiteV3,
) (AsyncCollectionAwaitSiteV4, *AsyncCollectionCarrierRefusalV4) {
	subject := "await:" + site.Target
	targetSig, ok := c.checked.FuncSigs[site.Target]
	if !ok {
		return AsyncCollectionAwaitSiteV4{}, c.refuse(AsyncCollectionRefusalAwaitV4, subject,
			"await target has no checked signature")
	}
	targetArgs, refusal := c.genericArgs(site.Target)
	if refusal != nil {
		return AsyncCollectionAwaitSiteV4{}, refusal
	}
	out := AsyncCollectionAwaitSiteV4{
		NodeID:                 site.NodeID,
		Source:                 site.Source,
		Target:                 site.Target,
		TargetFunctionContract: site.TargetFunctionContract,
		GenericArgs:            targetArgs,
		Arguments:              make([]AsyncCollectionArgumentV4, 0, len(targetSig.ParamTypes)),
	}
	for index, typeName := range targetSig.ParamTypes {
		ownership := ""
		if index < len(targetSig.ParamOwnership) {
			ownership = targetSig.ParamOwnership[index]
		}
		argSubject := fmt.Sprintf("%s:param:%d", subject, index)
		argument := AsyncCollectionArgumentV4{Index: index, TypeName: typeName,
			Ownership: ownership}
		switch {
		case ownership == "inout":
			return AsyncCollectionAwaitSiteV4{}, c.refuse(AsyncCollectionRefusalPointerV4,
				argSubject, "an inout await argument is not a P6 edge")
		case asyncCollectionScalarTypeV4(typeName):
			argument.Transfer = AsyncCollectionTransferCopyV4
		case asyncCollectionBorrowV4(ownership):
			if _, refusal := c.borrowedInput(argSubject, typeName); refusal != nil {
				return AsyncCollectionAwaitSiteV4{}, refusal
			}
			argument.Transfer = AsyncCollectionTransferLeaseV4
		case ownership == "consume":
			layout, refusal := c.carrier(argSubject, typeName, "owned", targetArgs)
			if refusal != nil {
				return AsyncCollectionAwaitSiteV4{}, refusal
			}
			if layout.ViewLeaves != 0 {
				return AsyncCollectionAwaitSiteV4{}, c.refuse(AsyncCollectionRefusalOwnershipV4,
					argSubject, "a consumed argument must be an owned carrier")
			}
			argument.Transfer = AsyncCollectionTransferMoveV4
		default:
			return AsyncCollectionAwaitSiteV4{}, c.refuse(AsyncCollectionRefusalOwnershipV4,
				argSubject, fmt.Sprintf("argument ownership %q is outside P6", ownership))
		}
		out.Arguments = append(out.Arguments, argument)
	}
	if asyncCollectionScalarTypeV4(targetSig.ReturnType) {
		return AsyncCollectionAwaitSiteV4{}, c.refuse(AsyncCollectionRefusalAwaitV4,
			subject+":return", "a scalar await result belongs to the P4 route")
	}
	result, refusal := c.carrier(subject+":return", targetSig.ReturnType,
		targetSig.ReturnOwnership, targetArgs)
	if refusal != nil {
		return AsyncCollectionAwaitSiteV4{}, refusal
	}
	out.Result = result
	out.ResultTransfer = AsyncCollectionTransferMoveV4
	if result.ViewLeaves != 0 {
		out.ResultTransfer = AsyncCollectionTransferLeaseV4
	}
	if targetSig.ThrowsType != "" {
		failure, refusal := c.errorCarrier(subject+":throws", targetSig.ThrowsType)
		if refusal != nil {
			return AsyncCollectionAwaitSiteV4{}, refusal
		}
		out.Error = failure
	}
	out.ResultSource, refusal = c.resultSource(subject+":return", out)
	if refusal != nil {
		return AsyncCollectionAwaitSiteV4{}, refusal
	}
	return out, nil
}

// asyncCollectionSourceFlowV4 tracks, in source order, which names of an
// await target alias a collection argument unchanged (alias) and which may
// hold any part of one (tainted). Taint is never removed, so a rebinding or a
// shadowing name can only make the proof refuse.
type asyncCollectionSourceFlowV4 struct {
	checked *CheckedProgram
	alias   map[string]int
	tainted map[string]bool
	returns []string
	bad     string
}

// resultSource proves where the one result resource of an await comes from.
// An owned result is one consumed argument returned unchanged on every return,
// or a new allocation that no return passes a collection argument into. A
// borrowed []bool result is one borrowed []bool argument returned unchanged.
// Every other target, including mixed or unknown returns, is refused.
func (c asyncCollectionClassifierV4) resultSource(
	subject string,
	site AsyncCollectionAwaitSiteV4,
) (string, *AsyncCollectionCarrierRefusalV4) {
	fn, ok := asyncNativeCheckedFunctionV3(c.checked, site.Target)
	if !ok || fn.Decl == nil || len(fn.Decl.Params) != len(site.Arguments) {
		return "", c.refuse(AsyncCollectionRefusalOwnershipV4, subject,
			"await target has no checked body to prove the result source")
	}
	flow := asyncCollectionSourceFlowV4{
		checked: c.checked,
		alias:   map[string]int{},
		tainted: map[string]bool{},
	}
	for index, param := range fn.Decl.Params {
		if site.Arguments[index].Transfer == AsyncCollectionTransferCopyV4 {
			continue
		}
		flow.alias[param.Name] = index
		flow.tainted[param.Name] = true
	}
	flow.walk(fn.Decl.Body)
	if flow.bad != "" {
		return "", c.refuse(AsyncCollectionRefusalOwnershipV4, subject, flow.bad)
	}
	source := ""
	for _, got := range flow.returns {
		if got == "" || (source != "" && got != source) {
			return "", c.refuse(AsyncCollectionRefusalOwnershipV4, subject,
				"target returns do not prove one result source")
		}
		source = got
	}
	borrowed := site.Result.ViewLeaves != 0
	if source == AsyncCollectionResultFreshV4 && !borrowed {
		return source, nil
	}
	// A passed-through argument must be the result's own leaf: a consumed
	// []<elem> for an owned carrier, the same borrowed []bool for a view.
	want := AsyncCollectionTransferMoveV4
	if borrowed {
		want = AsyncCollectionTransferLeaseV4
	}
	for _, argument := range site.Arguments {
		if source == AsyncCollectionResultArgumentPrefixV4+fmt.Sprint(argument.Index) &&
			argument.Transfer == want && argument.TypeName == "[]"+site.Result.ElemType {
			return source, nil
		}
	}
	return "", c.refuse(AsyncCollectionRefusalOwnershipV4, subject,
		fmt.Sprintf("result source %q is not one %s argument", source, site.ResultTransfer))
}

func (f *asyncCollectionSourceFlowV4) walk(stmts []frontend.Stmt) {
	for _, stmt := range stmts {
		if f.bad != "" {
			return
		}
		switch value := stmt.(type) {
		case *frontend.LetStmt:
			f.bind(value.Name, value.Value)
		case *frontend.AssignStmt:
			if ident, ok := value.Target.(*frontend.IdentExpr); ok {
				f.bind(ident.Name, value.Value)
				if value.CompoundValue != nil && f.mentions(value.CompoundValue) {
					f.tainted[ident.Name] = true
				}
				continue
			}
			if f.mentions(value.Value) || f.mentions(value.CompoundValue) {
				f.bad = "a collection argument is stored through a field or index"
			}
		case *frontend.IfStmt:
			f.walk(value.Then)
			f.walk(value.Else)
		case *frontend.IfLetStmt:
			if f.mentions(value.Value) {
				f.taint(value.Name)
				f.taint(value.ValueLocal)
			}
			f.walk(value.Then)
			f.walk(value.Else)
		case *frontend.WhileStmt:
			f.walk(value.Body)
		case *frontend.ForRangeStmt:
			if f.mentions(value.Iterable) {
				f.taint(value.Name)
				f.taint(value.IterableLocal)
			}
			f.walk(value.Body)
		case *frontend.MatchStmt:
			tainted := f.mentions(value.Value)
			for _, arm := range value.Cases {
				if tainted {
					for _, name := range asyncCollectionIdentsV4(arm.Pattern) {
						f.taint(name)
					}
					f.taint(value.ScrutineeLocal)
				}
				f.walk(arm.Body)
			}
		case *frontend.ReturnStmt:
			f.returns = append(f.returns, f.classify(value.Value))
		case *frontend.ThrowStmt, *frontend.ExprStmt, *frontend.PrintStmt,
			*frontend.ExpectStmt, *frontend.DropStmt, *frontend.BreakStmt,
			*frontend.ContinueStmt:
		default:
			f.bad = fmt.Sprintf("statement %T is outside the result-source proof", stmt)
		}
	}
}

func (f *asyncCollectionSourceFlowV4) taint(name string) {
	if name != "" {
		delete(f.alias, name)
		f.tainted[name] = true
	}
}

// bind records name = value: an exact pass-through aliases the argument; any
// other value that mentions a tainted name, or a rebinding of a tainted name,
// leaves the name tainted without an alias.
func (f *asyncCollectionSourceFlowV4) bind(name string, value frontend.Expr) {
	index, through := f.passThrough(value)
	if through && !f.tainted[name] {
		f.alias[name] = index
		f.tainted[name] = true
		return
	}
	if current, ok := f.alias[name]; through && ok && current == index {
		return
	}
	if f.tainted[name] || f.mentions(value) {
		f.taint(name)
	}
}

// passThrough reports the argument an expression carries unchanged: an alias,
// a one-field struct literal of one, or a one-payload enum case of one.
func (f *asyncCollectionSourceFlowV4) passThrough(expr frontend.Expr) (int, bool) {
	switch value := expr.(type) {
	case *frontend.IdentExpr:
		index, ok := f.alias[value.Name]
		return index, ok
	case *frontend.StructLitExpr:
		if len(value.Fields) == 1 {
			return f.passThrough(value.Fields[0].Value)
		}
	case *frontend.CallExpr:
		info := f.checked.Types[value.ResolvedType]
		if len(value.Args) == 1 && value.ResolvedType != "" && info != nil &&
			info.Kind == TypeEnum {
			return f.passThrough(value.Args[0])
		}
	}
	return 0, false
}

// classify names the source of one return: an argument, "fresh", or "" when
// the expression is neither an exact pass-through nor provably new.
func (f *asyncCollectionSourceFlowV4) classify(expr frontend.Expr) string {
	if index, ok := f.passThrough(expr); ok {
		return AsyncCollectionResultArgumentPrefixV4 + fmt.Sprint(index)
	}
	if f.fresh(expr) {
		return AsyncCollectionResultFreshV4
	}
	return ""
}

// fresh holds for a core make/copy intrinsic (a new allocation that only
// borrows its arguments), for an aggregate whose every part is fresh, and for
// an expression that mentions no tainted name at all.
func (f *asyncCollectionSourceFlowV4) fresh(expr frontend.Expr) bool {
	if expr == nil {
		return false
	}
	switch value := expr.(type) {
	case *frontend.CallExpr:
		if strings.HasPrefix(value.Name, "core.make_") ||
			strings.HasPrefix(value.Name, "core.slice_copy_") {
			return true
		}
		info := f.checked.Types[value.ResolvedType]
		if value.ResolvedType != "" && info != nil && info.Kind == TypeEnum {
			for _, arg := range value.Args {
				if !f.fresh(arg) {
					return false
				}
			}
			return true
		}
	case *frontend.StructLitExpr:
		for _, field := range value.Fields {
			if !f.fresh(field.Value) {
				return false
			}
		}
		return true
	}
	return !f.mentions(expr)
}

// mentions reports whether an expression names a tainted value or contains
// a closure, which could capture one.
func (f *asyncCollectionSourceFlowV4) mentions(expr frontend.Expr) bool {
	if expr == nil {
		return false
	}
	found := false
	asyncCollectionVisitV4(reflect.ValueOf(expr), func(node reflect.Value) {
		switch value := node.Interface().(type) {
		case *frontend.IdentExpr:
			if f.tainted[value.Name] {
				found = true
			}
		case *frontend.ClosureExpr:
			found = true
		}
	})
	return found
}

func asyncCollectionIdentsV4(expr frontend.Expr) []string {
	names := []string{}
	if expr == nil {
		return names
	}
	asyncCollectionVisitV4(reflect.ValueOf(expr), func(node reflect.Value) {
		if ident, ok := node.Interface().(*frontend.IdentExpr); ok {
			names = append(names, ident.Name)
		}
	})
	return names
}

// asyncCollectionVisitV4 calls visit once on every pointer reachable from an
// expression tree through pointers, interfaces, slices, and struct fields.
func asyncCollectionVisitV4(root reflect.Value, visit func(reflect.Value)) {
	seen := map[uintptr]bool{}
	var walk func(reflect.Value)
	walk = func(node reflect.Value) {
		switch node.Kind() {
		case reflect.Interface:
			if !node.IsNil() {
				walk(node.Elem())
			}
		case reflect.Pointer:
			if node.IsNil() || !node.CanInterface() || seen[node.Pointer()] {
				return
			}
			seen[node.Pointer()] = true
			visit(node)
			walk(node.Elem())
		case reflect.Slice:
			for index := 0; index < node.Len(); index++ {
				walk(node.Index(index))
			}
		case reflect.Struct:
			for index := 0; index < node.NumField(); index++ {
				if node.Type().Field(index).IsExported() {
					walk(node.Field(index))
				}
			}
		}
	}
	walk(root)
}

// carrier classifies one owned or borrowed collection value type into an
// exact section-5 layout. A type equal to a generic argument of the instance
// is the monomorphized T=[]i32 carrier.
func (c asyncCollectionClassifierV4) carrier(
	subject string,
	typeName string,
	ownership string,
	genericArgs []string,
) (runtimeabi.AsyncCollectionCarrierLayoutV4, *AsyncCollectionCarrierRefusalV4) {
	kind, leaf, refusal := c.collectionKind(subject, typeName, ownership)
	if refusal != nil {
		return runtimeabi.AsyncCollectionCarrierLayoutV4{}, refusal
	}
	for _, arg := range genericArgs {
		if arg == typeName && kind == runtimeabi.AsyncCollectionOwnedSliceI32V4 {
			kind = runtimeabi.AsyncCollectionGenericSliceI32V4
		}
	}
	layout, err := runtimeabi.NewAsyncCollectionCarrierLayoutV4(kind, typeName, leaf)
	if err != nil {
		return runtimeabi.AsyncCollectionCarrierLayoutV4{}, c.refuse(
			AsyncCollectionRefusalLayoutV4, subject, err.Error())
	}
	return layout, nil
}

func (c asyncCollectionClassifierV4) slice(
	subject string,
	typeName string,
	elem string,
) *AsyncCollectionCarrierRefusalV4 {
	info := c.checked.Types[typeName]
	if info == nil || info.Kind != TypeSlice || info.ElemType != elem || info.SlotCount != 2 {
		return c.refuse(AsyncCollectionRefusalLayoutV4, subject,
			fmt.Sprintf("checked %s is not a two-slot %s slice", typeName, elem))
	}
	return nil
}

func (c asyncCollectionClassifierV4) collectionKind(
	subject string,
	typeName string,
	ownership string,
) (runtimeabi.AsyncCollectionCarrierKindV4, string, *AsyncCollectionCarrierRefusalV4) {
	owned := ownership == "" || ownership == "owned" || ownership == "consume"
	switch typeName {
	case "[]u8", "[]i32", "[]u16":
		if !owned {
			return "", "", c.refuse(AsyncCollectionRefusalOwnershipV4, subject,
				fmt.Sprintf("a borrowed %s result is outside P6", typeName))
		}
		elem := strings.TrimPrefix(typeName, "[]")
		if refusal := c.slice(subject, typeName, elem); refusal != nil {
			return "", "", refusal
		}
		kinds := map[string]runtimeabi.AsyncCollectionCarrierKindV4{
			"u8":  runtimeabi.AsyncCollectionOwnedSliceU8V4,
			"i32": runtimeabi.AsyncCollectionOwnedSliceI32V4,
			"u16": runtimeabi.AsyncCollectionOwnedSliceU16V4,
		}
		return kinds[elem], "", nil
	case "[]bool":
		if ownership != "borrow" {
			return "", "", c.refuse(AsyncCollectionRefusalOwnershipV4, subject,
				"an owned []bool carrier is outside P6; only a borrowed []bool view is")
		}
		if refusal := c.slice(subject, typeName, "bool"); refusal != nil {
			return "", "", refusal
		}
		return runtimeabi.AsyncCollectionBorrowedSliceBoolV4, "", nil
	}
	if !owned {
		return "", "", c.refuse(AsyncCollectionRefusalOwnershipV4, subject,
			fmt.Sprintf("a borrowed %s carrier is outside P6", typeName))
	}
	info := c.checked.Types[typeName]
	if info == nil {
		return "", "", c.refuse(AsyncCollectionRefusalShapeV4, subject,
			fmt.Sprintf("type %q is outside P6", typeName))
	}
	switch info.Kind {
	case TypeOptional:
		if typeName != "[]i32?" || info.ElemType != "[]i32" {
			return "", "", c.refuse(AsyncCollectionRefusalShapeV4, subject,
				fmt.Sprintf("optional %q is outside P6", typeName))
		}
		if refusal := c.slice(subject, "[]i32", "i32"); refusal != nil {
			return "", "", refusal
		}
		if info.SlotCount != 3 {
			return "", "", c.refuse(AsyncCollectionRefusalLayoutV4, subject,
				"checked []i32? does not use three source slots")
		}
		return runtimeabi.AsyncCollectionOptionalSliceI32V4, "", nil
	case TypeStruct:
		if len(info.Fields) != 1 || info.Fields[0].TypeName != "[]i32" {
			return "", "", c.refuse(AsyncCollectionRefusalShapeV4, subject,
				fmt.Sprintf("struct %q is not a one-field owned []i32 struct", typeName))
		}
		field := info.Fields[0]
		if refusal := c.slice(subject, "[]i32", "i32"); refusal != nil {
			return "", "", refusal
		}
		if field.Offset != 0 || field.SlotCount != 2 || info.SlotCount != 2 {
			return "", "", c.refuse(AsyncCollectionRefusalLayoutV4, subject,
				"checked one-field struct offsets or slots are not contiguous")
		}
		return runtimeabi.AsyncCollectionBoxSliceI32V4, field.Name, nil
	case TypeEnum:
		if typeName == c.checked.FuncSigs[c.functionID].ThrowsType {
			return "", "", c.refuse(AsyncCollectionRefusalShapeV4, subject,
				"a checked error enum is not a collection carrier")
		}
		if len(info.EnumCases) != 2 ||
			len(info.EnumCases[0].PayloadTypes) != 1 ||
			info.EnumCases[0].PayloadTypes[0] != "[]i32" ||
			len(info.EnumCases[1].PayloadTypes) != 0 {
			return "", "", c.refuse(AsyncCollectionRefusalShapeV4, subject,
				fmt.Sprintf("enum %q is not SliceRoute{raw([]i32), empty}", typeName))
		}
		first, second := info.EnumCases[0], info.EnumCases[1]
		if refusal := c.slice(subject, "[]i32", "i32"); refusal != nil {
			return "", "", refusal
		}
		if first.Ordinal != 0 || second.Ordinal != 1 || len(first.PayloadSlots) != 1 ||
			first.PayloadSlots[0] != 2 || info.SlotCount != 3 {
			return "", "", c.refuse(AsyncCollectionRefusalLayoutV4, subject,
				"checked SliceRoute ordinals or payload slots differ")
		}
		return runtimeabi.AsyncCollectionSliceRouteV4, first.Name, nil
	default:
		return "", "", c.refuse(AsyncCollectionRefusalShapeV4, subject,
			fmt.Sprintf("type %q is outside P6", typeName))
	}
}
