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

// The D4-P4 set-6 scalar certificate of async_task_typed_carriers_successor_v4.md
// section 4. It is checked-source evidence over the P1 refusal ASYNCV3P1104
// only. It admits no source, selects no runtime, and lifts neither ASYNCV2001
// nor ASYNCV1001.
const (
	AsyncScalarOutcomeCertificateSchemaV4 = "tetra.async-scalar-outcome-certificate.v4"

	AsyncScalarRefusalPredecessorV4 = "ASYNCV4P4001"
	AsyncScalarRefusalScalarRouteV4 = "ASYNCV4P4002"
	AsyncScalarRefusalOwnedV4       = "ASYNCV4P4003"
	AsyncScalarRefusalViewV4        = "ASYNCV4P4004"
	AsyncScalarRefusalAffineV4      = "ASYNCV4P4005"
	AsyncScalarRefusalPointerV4     = "ASYNCV4P4006"
	AsyncScalarRefusalGenericArgV4  = "ASYNCV4P4007"
	AsyncScalarRefusalLayoutV4      = "ASYNCV4P4008"
	AsyncScalarRefusalShapeV4       = "ASYNCV4P4009"
	AsyncScalarRefusalErrorTypeV4   = "ASYNCV4P4010"
)

// AsyncScalarOutcomeRefusalV4 is a typed refusal. PredecessorCode is the P1
// refusal it maps, when the refusal comes from the predecessor certificate.
type AsyncScalarOutcomeRefusalV4 struct {
	Code            string
	FunctionID      string
	Source          string
	Subject         string
	Reason          string
	PredecessorCode string
}

func (r *AsyncScalarOutcomeRefusalV4) Error() string {
	return fmt.Sprintf(
		"%s: %s async scalar outcome certificate for %q refused at %s: %s",
		r.Source,
		r.Code,
		r.FunctionID,
		r.Subject,
		r.Reason,
	)
}

type AsyncScalarOutcomeCertificateV4 struct {
	Schema                 string                                 `json:"schema"`
	Status                 string                                 `json:"status"`
	Selection              string                                 `json:"selection"`
	CarrierContract        string                                 `json:"carrier_contract"`
	FunctionID             string                                 `json:"function_id"`
	Module                 string                                 `json:"module,omitempty"`
	PredecessorSchema      string                                 `json:"predecessor_schema"`
	PredecessorRefusal     string                                 `json:"predecessor_refusal"`
	SourceBodyDigest       string                                 `json:"source_body_digest"`
	FunctionContractDigest string                                 `json:"function_contract_digest"`
	RequiresMemoryDomain   bool                                   `json:"requires_memory_domain"`
	LogicalCallABIDigest   string                                 `json:"logical_call_abi_digest"`
	GenericArgs            []string                               `json:"generic_args,omitempty"`
	Result                 runtimeabi.AsyncScalarCarrierLayoutV4  `json:"result"`
	Error                  *runtimeabi.AsyncScalarCarrierLayoutV4 `json:"error,omitempty"`
	ResultDescriptor       string                                 `json:"result_descriptor"`
	ErrorDescriptor        string                                 `json:"error_descriptor"`
	FrameValues            []AsyncScalarFrameValueV4              `json:"frame_values"`
	AwaitSites             []AsyncScalarAwaitSiteV4               `json:"await_sites"`
	Digest                 string                                 `json:"digest"`
}

// AsyncScalarFrameValueV4 is one parameter or local kept in the Task frame.
type AsyncScalarFrameValueV4 struct {
	Name     string                              `json:"name"`
	Origin   string                              `json:"origin"`
	TypeName string                              `json:"type_name"`
	Kind     runtimeabi.AsyncScalarCarrierKindV4 `json:"kind"`
}

// AsyncScalarAwaitSiteV4 binds one await to the carriers of its target Task.
type AsyncScalarAwaitSiteV4 struct {
	NodeID                 string                                 `json:"node_id"`
	Source                 string                                 `json:"source"`
	Target                 string                                 `json:"target"`
	TargetFunctionContract string                                 `json:"target_function_contract"`
	Result                 runtimeabi.AsyncScalarCarrierLayoutV4  `json:"result"`
	Error                  *runtimeabi.AsyncScalarCarrierLayoutV4 `json:"error,omitempty"`
}

// Throwing reports whether the certified function has a checked error carrier.
func (c AsyncScalarOutcomeCertificateV4) Throwing() bool {
	return c.Error != nil
}

// CandidateContract returns the section-3 candidate contract of the Task.
func (c AsyncScalarOutcomeCertificateV4) CandidateContract() (
	runtimeabi.AsyncScalarCandidateContractV4,
	error,
) {
	contract := runtimeabi.AsyncScalarCandidateContractV4{
		Result:           c.Result,
		ResultDescriptor: runtimeabi.AsyncScalarDescriptorDigestV4("result", c.Result),
	}
	if c.Error != nil {
		layout := *c.Error
		contract.Error = &layout
		contract.ErrorDescriptor = runtimeabi.AsyncScalarDescriptorDigestV4("error", layout)
	}
	if err := runtimeabi.ValidateAsyncScalarCandidateContractV4(contract); err != nil {
		return runtimeabi.AsyncScalarCandidateContractV4{}, err
	}
	return contract, nil
}

// BuildAsyncScalarOutcomeCertificateV4 certifies one checked set-6 Task whose
// every frame value and carrier is Int, Int?, Box<Int>, Box<Int?>, T=Int,
// T=Int?, or a no-payload checked error enum. Every other shape is refused.
func BuildAsyncScalarOutcomeCertificateV4(
	checked *CheckedProgram,
	functionID string,
) (AsyncScalarOutcomeCertificateV4, error) {
	if checked == nil {
		return AsyncScalarOutcomeCertificateV4{}, fmt.Errorf(
			"async scalar outcome v4: checked program is nil",
		)
	}
	_, err := BuildAsyncNativeAdmissionCertificateV3(checked, functionID)
	if err == nil {
		fn, _ := asyncNativeCheckedFunctionV3(checked, functionID)
		return AsyncScalarOutcomeCertificateV4{}, &AsyncScalarOutcomeRefusalV4{
			Code:       AsyncScalarRefusalScalarRouteV4,
			FunctionID: functionID,
			Source:     frontend.FormatPos(fn.Decl.Pos),
			Subject:    "function",
			Reason:     "the v3 scalar certificate already covers this Task",
		}
	}
	var predecessor *AsyncNativeAdmissionRefusalV3
	if !errors.As(err, &predecessor) {
		return AsyncScalarOutcomeCertificateV4{}, fmt.Errorf(
			"async scalar outcome v4: predecessor: %w",
			err,
		)
	}
	if predecessor.Code != "ASYNCV3P1104" {
		return AsyncScalarOutcomeCertificateV4{}, asyncScalarPredecessorRefusalV4(predecessor)
	}

	fn, _ := asyncNativeCheckedFunctionV3(checked, functionID)
	sig := checked.FuncSigs[functionID]
	contractDigest, err := FunctionContractDigest(functionID, sig)
	if err != nil {
		return AsyncScalarOutcomeCertificateV4{}, fmt.Errorf(
			"async scalar outcome v4: function %q contract: %w",
			functionID,
			err,
		)
	}
	requiresMemory := asyncNativeEffectsRequireMemoryV3(sig.Effects)
	logicalDigest, err := callabi.DeriveLogicalCallABIDigestV3(
		callabi.LogicalCallABIRequestV3{
			FunctionContractDigest: contractDigest,
			RequiresMemDomain:      requiresMemory,
		},
	)
	if err != nil {
		return AsyncScalarOutcomeCertificateV4{}, fmt.Errorf(
			"async scalar outcome v4: function %q logical CallABI: %w",
			functionID,
			err,
		)
	}
	collector := asyncNativeSourceCollectorV3{
		checked:          checked,
		fn:               fn,
		sig:              sig,
		descriptorByType: asyncNativeDescriptorByTypeV3(checked.FuncSigs),
	}
	collector.recordEntryFacts()
	if err := collector.walkStmts(fn.Decl.Body, nil); err != nil {
		return AsyncScalarOutcomeCertificateV4{}, err
	}
	bodyDigest, err := asyncNativeSourceBodyDigestV3(fn.Decl.Body, collector.nodeKinds)
	if err != nil {
		return AsyncScalarOutcomeCertificateV4{}, fmt.Errorf(
			"async scalar outcome v4: function %q source identity: %w",
			functionID,
			err,
		)
	}

	classifier := asyncScalarClassifierV4{
		checked:    checked,
		functionID: functionID,
		source:     frontend.FormatPos(fn.Decl.Pos),
	}
	genericArgs, refusal := classifier.genericArgs(functionID)
	if refusal != nil {
		return AsyncScalarOutcomeCertificateV4{}, refusal
	}
	result, failure, refusal := classifier.signature("result", sig, genericArgs)
	if refusal != nil {
		return AsyncScalarOutcomeCertificateV4{}, refusal
	}
	frame, refusal := classifier.frameValues(fn, sig)
	if refusal != nil {
		return AsyncScalarOutcomeCertificateV4{}, refusal
	}
	awaits := make([]AsyncScalarAwaitSiteV4, 0, len(collector.awaits))
	for _, site := range collector.awaits {
		targetSig, ok := checked.FuncSigs[site.Target]
		if !ok {
			return AsyncScalarOutcomeCertificateV4{}, classifier.refuse(
				AsyncScalarRefusalPredecessorV4,
				"await:"+site.Target,
				"await target has no checked signature",
			)
		}
		targetArgs, refusal := classifier.genericArgs(site.Target)
		if refusal != nil {
			return AsyncScalarOutcomeCertificateV4{}, refusal
		}
		for index, typeName := range targetSig.ParamTypes {
			subject := fmt.Sprintf("await:%s:param:%d", site.Target, index)
			if _, refusal := classifier.carrier(subject, typeName, nil); refusal != nil {
				return AsyncScalarOutcomeCertificateV4{}, refusal
			}
		}
		targetResult, targetFailure, refusal := classifier.signature(
			"await:"+site.Target,
			targetSig,
			targetArgs,
		)
		if refusal != nil {
			return AsyncScalarOutcomeCertificateV4{}, refusal
		}
		awaits = append(awaits, AsyncScalarAwaitSiteV4{
			NodeID:                 site.NodeID,
			Source:                 site.Source,
			Target:                 site.Target,
			TargetFunctionContract: site.TargetFunctionContract,
			Result:                 targetResult,
			Error:                  targetFailure,
		})
	}

	certificate := AsyncScalarOutcomeCertificateV4{
		Schema:                 AsyncScalarOutcomeCertificateSchemaV4,
		Status:                 runtimeabi.AsyncScalarOutcomeStatusV4,
		Selection:              runtimeabi.AsyncScalarOutcomeSelectionV4,
		CarrierContract:        runtimeabi.AsyncScalarOutcomeContractDigestV4(),
		FunctionID:             functionID,
		Module:                 fn.Module,
		PredecessorSchema:      AsyncNativeAdmissionSchemaV3,
		PredecessorRefusal:     predecessor.Code,
		SourceBodyDigest:       bodyDigest,
		FunctionContractDigest: contractDigest,
		RequiresMemoryDomain:   requiresMemory,
		LogicalCallABIDigest:   logicalDigest,
		GenericArgs:            genericArgs,
		Result:                 result,
		Error:                  failure,
		FrameValues:            frame,
		AwaitSites:             awaits,
	}
	contract, err := certificate.CandidateContract()
	if err != nil {
		return AsyncScalarOutcomeCertificateV4{}, err
	}
	certificate.ResultDescriptor = hex.EncodeToString(contract.ResultDescriptor[:])
	certificate.ErrorDescriptor = hex.EncodeToString(contract.ErrorDescriptor[:])
	certificate.Digest, err = asyncScalarOutcomeCertificateDigestV4(certificate)
	if err != nil {
		return AsyncScalarOutcomeCertificateV4{}, err
	}
	return certificate, nil
}

// ValidateAsyncScalarOutcomeCertificateV4 rejects every certificate that is
// not the exact replay of checked source.
func ValidateAsyncScalarOutcomeCertificateV4(
	checked *CheckedProgram,
	certificate AsyncScalarOutcomeCertificateV4,
) error {
	if certificate.Schema != AsyncScalarOutcomeCertificateSchemaV4 ||
		certificate.Status != runtimeabi.AsyncScalarOutcomeStatusV4 ||
		certificate.Selection != runtimeabi.AsyncScalarOutcomeSelectionV4 {
		return fmt.Errorf("async scalar outcome v4: schema, status, or selection mismatch")
	}
	digest, err := asyncScalarOutcomeCertificateDigestV4(certificate)
	if err != nil {
		return err
	}
	if certificate.Digest != digest {
		return fmt.Errorf("async scalar outcome v4: certificate digest mismatch")
	}
	if err := runtimeabi.ValidateAsyncScalarCarrierLayoutV4(certificate.Result); err != nil {
		return err
	}
	if certificate.Error != nil {
		if err := runtimeabi.ValidateAsyncScalarCarrierLayoutV4(*certificate.Error); err != nil {
			return err
		}
	}
	rebuilt, err := BuildAsyncScalarOutcomeCertificateV4(checked, certificate.FunctionID)
	if err != nil {
		return fmt.Errorf("async scalar outcome v4: source replay: %w", err)
	}
	if !reflect.DeepEqual(certificate, rebuilt) {
		return fmt.Errorf("async scalar outcome v4: certificate does not match checked source")
	}
	return nil
}

func asyncScalarOutcomeCertificateDigestV4(
	certificate AsyncScalarOutcomeCertificateV4,
) (string, error) {
	certificate.Digest = ""
	raw, err := json.Marshal(certificate)
	if err != nil {
		return "", fmt.Errorf("async scalar outcome v4: encode certificate: %w", err)
	}
	sum := sha256.Sum256(raw)
	return "async-scalar-outcome-cert:sha256:" + hex.EncodeToString(sum[:]), nil
}

// asyncScalarPredecessorRefusalV4 maps a P1 refusal other than P1104 to the
// P4 family that still refuses it, and keeps the P1 code.
func asyncScalarPredecessorRefusalV4(
	predecessor *AsyncNativeAdmissionRefusalV3,
) *AsyncScalarOutcomeRefusalV4 {
	code, reason := AsyncScalarRefusalPredecessorV4, predecessor.Reason
	switch predecessor.Code {
	case "ASYNCV3P1105", "ASYNCV3P1107":
		code = AsyncScalarRefusalViewV4
	case "ASYNCV3P1106":
		code = AsyncScalarRefusalOwnedV4
	case "ASYNCV3P1108":
		code = AsyncScalarRefusalAffineV4
	case "ASYNCV3P1109", "ASYNCV3P1110":
		code = AsyncScalarRefusalPointerV4
	}
	return &AsyncScalarOutcomeRefusalV4{
		Code:            code,
		FunctionID:      predecessor.FunctionID,
		Source:          predecessor.Source,
		Subject:         "predecessor",
		Reason:          reason,
		PredecessorCode: predecessor.Code,
	}
}

type asyncScalarClassifierV4 struct {
	checked    *CheckedProgram
	functionID string
	source     string
}

func (c asyncScalarClassifierV4) refuse(
	code string,
	subject string,
	reason string,
) *AsyncScalarOutcomeRefusalV4 {
	return &AsyncScalarOutcomeRefusalV4{
		Code:       code,
		FunctionID: c.functionID,
		Source:     c.source,
		Subject:    subject,
		Reason:     reason,
	}
}

// genericArgs returns the checked type arguments of a monomorphized generic
// instance. Every argument must be Int or Int?.
func (c asyncScalarClassifierV4) genericArgs(
	functionID string,
) ([]string, *AsyncScalarOutcomeRefusalV4) {
	for index := strings.Index(functionID, "__"); index > 0; {
		base := functionID[:index]
		if template, ok := c.checked.FuncSigs[base]; ok && template.Generic {
			args, ok := asyncScalarDecodeGenericArgsV4(functionID[index+2:], c.checked.Types)
			if !ok || len(args) != template.GenericArity {
				return nil, c.refuse(
					AsyncScalarRefusalGenericArgV4,
					"generic:"+functionID,
					"generic instance arguments cannot be decoded",
				)
			}
			for _, arg := range args {
				if arg != "i32" && arg != "i32?" {
					return nil, c.refuse(
						AsyncScalarRefusalGenericArgV4,
						"generic:"+functionID,
						fmt.Sprintf("type argument %q is not Int or Int?", arg),
					)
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

// asyncScalarDecodeGenericArgsV4 decodes the "P_<arg>(__P_<arg>)*" tail of a
// generic instance into checked type names.
func asyncScalarDecodeGenericArgsV4(
	rest string,
	types map[string]*TypeInfo,
) ([]string, bool) {
	under := strings.IndexByte(rest, '_')
	if under <= 0 {
		return nil, false
	}
	body := rest[under+1:]
	for end := len(body); end > 0; end-- {
		tail := ""
		if end < len(body) {
			if !strings.HasPrefix(body[end:], "__") {
				continue
			}
			tail = body[end+2:]
		}
		arg, err := unsanitizeGenericType(body[:end])
		if err != nil {
			continue
		}
		if _, builtin := canonicalBuiltinType(arg); !builtin && types[arg] == nil {
			continue
		}
		if tail == "" {
			return []string{arg}, true
		}
		if more, ok := asyncScalarDecodeGenericArgsV4(tail, types); ok {
			return append([]string{arg}, more...), true
		}
	}
	return nil, false
}

func (c asyncScalarClassifierV4) signature(
	subject string,
	sig FuncSig,
	genericArgs []string,
) (
	runtimeabi.AsyncScalarCarrierLayoutV4,
	*runtimeabi.AsyncScalarCarrierLayoutV4,
	*AsyncScalarOutcomeRefusalV4,
) {
	result, refusal := c.carrier(subject+":return", sig.ReturnType, genericArgs)
	if refusal != nil {
		return runtimeabi.AsyncScalarCarrierLayoutV4{}, nil, refusal
	}
	if result.Kind == runtimeabi.AsyncScalarCarrierErrorEnumV4 {
		return runtimeabi.AsyncScalarCarrierLayoutV4{}, nil, c.refuse(
			AsyncScalarRefusalShapeV4,
			subject+":return",
			"an enum result is outside set 6",
		)
	}
	if sig.ThrowsType == "" {
		return result, nil, nil
	}
	failure, refusal := c.errorCarrier(subject+":throws", sig.ThrowsType)
	if refusal != nil {
		return runtimeabi.AsyncScalarCarrierLayoutV4{}, nil, refusal
	}
	return result, &failure, nil
}

func (c asyncScalarClassifierV4) frameValues(
	fn CheckedFunc,
	sig FuncSig,
) ([]AsyncScalarFrameValueV4, *AsyncScalarOutcomeRefusalV4) {
	values := map[string]AsyncScalarFrameValueV4{}
	for index, name := range sig.ParamNames {
		ownership := ""
		if index < len(sig.ParamOwnership) {
			ownership = sig.ParamOwnership[index]
		}
		if ownership == "inout" || ownership == "borrow" {
			return nil, c.refuse(
				AsyncScalarRefusalPointerV4,
				"param:"+name,
				"a "+ownership+" parameter is not a scalar frame value",
			)
		}
		typeName := ""
		if index < len(sig.ParamTypes) {
			typeName = sig.ParamTypes[index]
		}
		values[name] = AsyncScalarFrameValueV4{Name: name, Origin: "param", TypeName: typeName}
	}
	for name, local := range fn.Locals {
		if _, param := values[name]; param || local.TypeName == "" {
			continue
		}
		values[name] = AsyncScalarFrameValueV4{
			Name:     name,
			Origin:   "local",
			TypeName: local.TypeName,
		}
	}
	names := make([]string, 0, len(values))
	for name := range values {
		names = append(names, name)
	}
	sort.Strings(names)
	frame := make([]AsyncScalarFrameValueV4, 0, len(names))
	for _, name := range names {
		value := values[name]
		subject := value.Origin + ":" + name
		layout, refusal := c.carrier(subject, value.TypeName, nil)
		if refusal != nil && value.Origin == "local" && value.TypeName == c.throwsType() {
			layout, refusal = c.errorCarrier(subject, value.TypeName)
		}
		if refusal != nil {
			return nil, refusal
		}
		value.Kind = layout.Kind
		frame = append(frame, value)
	}
	return frame, nil
}

func (c asyncScalarClassifierV4) throwsType() string {
	return c.checked.FuncSigs[c.functionID].ThrowsType
}

// carrier classifies one value type. A type equal to a generic argument of
// the instance is a monomorphized T carrier.
func (c asyncScalarClassifierV4) carrier(
	subject string,
	typeName string,
	genericArgs []string,
) (runtimeabi.AsyncScalarCarrierLayoutV4, *AsyncScalarOutcomeRefusalV4) {
	kind, refusal := c.scalarKind(subject, typeName)
	if refusal != nil {
		return runtimeabi.AsyncScalarCarrierLayoutV4{}, refusal
	}
	for _, arg := range genericArgs {
		if arg != typeName {
			continue
		}
		switch kind {
		case runtimeabi.AsyncScalarCarrierIntV4:
			kind = runtimeabi.AsyncScalarCarrierGenericIntV4
		case runtimeabi.AsyncScalarCarrierOptionalIntV4:
			kind = runtimeabi.AsyncScalarCarrierGenericOptionalIntV4
		}
	}
	layout, err := runtimeabi.NewAsyncScalarCarrierLayoutV4(kind, typeName, 0)
	if err != nil {
		return runtimeabi.AsyncScalarCarrierLayoutV4{}, c.refuse(
			AsyncScalarRefusalLayoutV4,
			subject,
			err.Error(),
		)
	}
	return layout, nil
}

func (c asyncScalarClassifierV4) scalarKind(
	subject string,
	typeName string,
) (runtimeabi.AsyncScalarCarrierKindV4, *AsyncScalarOutcomeRefusalV4) {
	if typeName == "i32" {
		return runtimeabi.AsyncScalarCarrierIntV4, nil
	}
	if strings.HasPrefix(typeName, "[]") {
		return "", c.refuse(AsyncScalarRefusalOwnedV4, subject,
			"an owned slice needs the owned sidecar carrier successor (P6)")
	}
	info := c.checked.Types[typeName]
	if info == nil {
		return "", c.refuse(AsyncScalarRefusalShapeV4, subject,
			fmt.Sprintf("type %q is outside set 6", typeName))
	}
	switch info.Kind {
	case TypeSlice:
		return "", c.refuse(AsyncScalarRefusalOwnedV4, subject,
			"an owned slice needs the owned sidecar carrier successor (P6)")
	case TypeOptional:
		if info.ElemType != "i32" {
			return "", c.refuse(AsyncScalarRefusalShapeV4, subject,
				fmt.Sprintf("optional %q is outside set 6", typeName))
		}
		if info.SlotCount != 2 {
			return "", c.refuse(AsyncScalarRefusalLayoutV4, subject,
				"checked Int? does not use two source slots")
		}
		return runtimeabi.AsyncScalarCarrierOptionalIntV4, nil
	case TypeStruct:
		if len(info.Fields) != 1 || info.Fields[0].Name != "value" {
			return "", c.refuse(AsyncScalarRefusalShapeV4, subject,
				fmt.Sprintf("struct %q is not a one-field Box", typeName))
		}
		field := info.Fields[0]
		kind := runtimeabi.AsyncScalarCarrierKindV4("")
		slots := 0
		switch field.TypeName {
		case "i32":
			kind, slots = runtimeabi.AsyncScalarCarrierBoxIntV4, 1
		case "i32?":
			if optional := c.checked.Types["i32?"]; optional == nil ||
				optional.SlotCount != 2 {
				return "", c.refuse(AsyncScalarRefusalLayoutV4, subject,
					"checked Int? does not use two source slots")
			}
			kind, slots = runtimeabi.AsyncScalarCarrierBoxOptionalIntV4, 2
		default:
			return "", c.refuse(AsyncScalarRefusalShapeV4, subject,
				fmt.Sprintf("Box field type %q is outside set 6", field.TypeName))
		}
		if field.Offset != 0 || field.SlotCount != slots || info.SlotCount != slots {
			return "", c.refuse(AsyncScalarRefusalLayoutV4, subject,
				"checked Box field offsets or slots are not contiguous")
		}
		return kind, nil
	default:
		return "", c.refuse(AsyncScalarRefusalShapeV4, subject,
			fmt.Sprintf("type %q is outside set 6", typeName))
	}
}

// errorCarrier admits only a no-payload checked error enum whose ordinals are
// its case order.
func (c asyncScalarClassifierV4) errorCarrier(
	subject string,
	typeName string,
) (runtimeabi.AsyncScalarCarrierLayoutV4, *AsyncScalarOutcomeRefusalV4) {
	info := c.checked.Types[typeName]
	if info == nil || info.Kind != TypeEnum || len(info.EnumCases) == 0 {
		return runtimeabi.AsyncScalarCarrierLayoutV4{}, c.refuse(
			AsyncScalarRefusalErrorTypeV4,
			subject,
			fmt.Sprintf("checked error %q is not a no-payload enum", typeName),
		)
	}
	for index, enumCase := range info.EnumCases {
		if len(enumCase.PayloadTypes) != 0 {
			return runtimeabi.AsyncScalarCarrierLayoutV4{}, c.refuse(
				AsyncScalarRefusalErrorTypeV4,
				subject,
				fmt.Sprintf("checked error case %q has a payload", enumCase.Name),
			)
		}
		if int(enumCase.Ordinal) != index {
			return runtimeabi.AsyncScalarCarrierLayoutV4{}, c.refuse(
				AsyncScalarRefusalLayoutV4,
				subject,
				fmt.Sprintf("checked error case %q ordinal is not its order", enumCase.Name),
			)
		}
	}
	layout, err := runtimeabi.NewAsyncScalarCarrierLayoutV4(
		runtimeabi.AsyncScalarCarrierErrorEnumV4,
		typeName,
		uint32(len(info.EnumCases)),
	)
	if err != nil {
		return runtimeabi.AsyncScalarCarrierLayoutV4{}, c.refuse(
			AsyncScalarRefusalLayoutV4,
			subject,
			err.Error(),
		)
	}
	return layout, nil
}
