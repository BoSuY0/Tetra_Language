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

// The D4-P8 sets 12-17 legacy affine handle certificate of
// async_task_typed_carriers_successor_v4.md section 7. It is checked-source
// evidence over the P1 refusal ASYNCV3P1108 only. It admits no source,
// selects no runtime, and lifts neither ASYNCV2001 nor ASYNCV1001.
const (
	AsyncAffineHandleLifetimeSchemaV4 = "tetra.async-affine-handle-lifetime-certificate.v4"

	AsyncAffineRefusalPredecessorV4  = "ASYNCV4P8001"
	AsyncAffineRefusalFullV1V4       = "ASYNCV4P8002"
	AsyncAffineRefusalShapeV4        = "ASYNCV4P8003"
	AsyncAffineRefusalLayoutV4       = "ASYNCV4P8004"
	AsyncAffineRefusalGenericArgV4   = "ASYNCV4P8005"
	AsyncAffineRefusalCopiedClaimV4  = "ASYNCV4P8006"
	AsyncAffineRefusalErrorTypeV4    = "ASYNCV4P8007"
	AsyncAffineRefusalNoAffineLeafV4 = "ASYNCV4P8008"
	AsyncAffineRefusalPointerV4      = "ASYNCV4P8009"
)

// AsyncAffineHandleLifetimeRefusalV4 is a typed refusal. PredecessorCode is
// the P1 refusal it keeps, when the refusal comes from the predecessor.
type AsyncAffineHandleLifetimeRefusalV4 struct {
	Code            string
	FunctionID      string
	Source          string
	Subject         string
	Reason          string
	PredecessorCode string
}

func (r *AsyncAffineHandleLifetimeRefusalV4) Error() string {
	return fmt.Sprintf(
		"%s: %s async affine handle certificate for %q refused at %s: %s",
		r.Source,
		r.Code,
		r.FunctionID,
		r.Subject,
		r.Reason,
	)
}

type AsyncAffineHandleLifetimeCertificateV4 struct {
	Schema                 string                                `json:"schema"`
	Status                 string                                `json:"status"`
	Selection              string                                `json:"selection"`
	CarrierContract        string                                `json:"carrier_contract"`
	FunctionID             string                                `json:"function_id"`
	Module                 string                                `json:"module,omitempty"`
	PredecessorSchema      string                                `json:"predecessor_schema"`
	PredecessorRefusal     string                                `json:"predecessor_refusal"`
	SourceBodyDigest       string                                `json:"source_body_digest"`
	FunctionContractDigest string                                `json:"function_contract_digest"`
	RequiresMemoryDomain   bool                                  `json:"requires_memory_domain"`
	LogicalCallABIDigest   string                                `json:"logical_call_abi_digest"`
	GenericArgs            []string                              `json:"generic_args,omitempty"`
	Result                 runtimeabi.AsyncAffineCarrierLayoutV4 `json:"result"`
	Error                  *runtimeabi.AsyncAffineErrorLayoutV4  `json:"error,omitempty"`
	ResultDescriptor       string                                `json:"result_descriptor"`
	FrameValues            []AsyncAffineFrameValueV4             `json:"frame_values"`
	AwaitSites             []AsyncAffineAwaitSiteV4              `json:"await_sites"`
	Digest                 string                                `json:"digest"`
}

// AsyncAffineFrameValueV4 is one parameter or local kept in the Task frame.
// An affine value has its carrier layout and its single source use count.
type AsyncAffineFrameValueV4 struct {
	Name     string                                 `json:"name"`
	Origin   string                                 `json:"origin"`
	TypeName string                                 `json:"type_name"`
	Kind     string                                 `json:"kind"`
	Uses     int                                    `json:"uses"`
	Layout   *runtimeabi.AsyncAffineCarrierLayoutV4 `json:"layout,omitempty"`
}

// AsyncAffineAwaitSiteV4 binds one await to the carriers of its target Task.
type AsyncAffineAwaitSiteV4 struct {
	NodeID                 string                                `json:"node_id"`
	Source                 string                                `json:"source"`
	Target                 string                                `json:"target"`
	TargetFunctionContract string                                `json:"target_function_contract"`
	Result                 runtimeabi.AsyncAffineCarrierLayoutV4 `json:"result"`
	Error                  *runtimeabi.AsyncAffineErrorLayoutV4  `json:"error,omitempty"`
}

// Throwing reports whether the certified function has a checked error carrier.
func (c AsyncAffineHandleLifetimeCertificateV4) Throwing() bool {
	return c.Error != nil
}

// AffineFrameValues returns the frame values that hold an affine leaf, in
// frame order.
func (c AsyncAffineHandleLifetimeCertificateV4) AffineFrameValues() []AsyncAffineFrameValueV4 {
	var out []AsyncAffineFrameValueV4
	for _, value := range c.FrameValues {
		if value.Layout != nil {
			out = append(out, value)
		}
	}
	return out
}

// BuildAsyncAffineHandleLifetimeCertificateV4 certifies one checked Task of
// sets 12-17 whose result is one legacy task.i32, actor, or task.group leaf
// directly, in an optional, in a one-field Box, in a monomorphized generic,
// or in a one-payload enum. Every frame value is such a carrier, Int, or Bool.
// A full-v1 Task, TaskScope, or typed Actor reference is refused.
func BuildAsyncAffineHandleLifetimeCertificateV4(
	checked *CheckedProgram,
	functionID string,
) (AsyncAffineHandleLifetimeCertificateV4, error) {
	none := AsyncAffineHandleLifetimeCertificateV4{}
	if checked == nil {
		return none, fmt.Errorf("async affine handle v4: checked program is nil")
	}
	_, err := BuildAsyncNativeAdmissionCertificateV3(checked, functionID)
	if err == nil {
		fn, _ := asyncNativeCheckedFunctionV3(checked, functionID)
		return none, &AsyncAffineHandleLifetimeRefusalV4{
			Code:       AsyncAffineRefusalPredecessorV4,
			FunctionID: functionID,
			Source:     frontend.FormatPos(fn.Decl.Pos),
			Subject:    "function",
			Reason:     "the v3 scalar certificate already covers this Task",
		}
	}
	var predecessor *AsyncNativeAdmissionRefusalV3
	if !errors.As(err, &predecessor) {
		return none, fmt.Errorf("async affine handle v4: predecessor: %w", err)
	}
	if predecessor.Code != "ASYNCV3P1108" {
		return none, &AsyncAffineHandleLifetimeRefusalV4{
			Code:            AsyncAffineRefusalPredecessorV4,
			FunctionID:      predecessor.FunctionID,
			Source:          predecessor.Source,
			Subject:         "predecessor",
			Reason:          predecessor.Reason,
			PredecessorCode: predecessor.Code,
		}
	}

	fn, _ := asyncNativeCheckedFunctionV3(checked, functionID)
	sig := checked.FuncSigs[functionID]
	classifier := asyncAffineClassifierV4{
		checked:    checked,
		functionID: functionID,
		module:     fn.Module,
		source:     frontend.FormatPos(fn.Decl.Pos),
	}
	genericArgs, refusal := classifier.genericArgs(functionID)
	if refusal != nil {
		return none, refusal
	}
	result, failure, refusal := classifier.signature("result", sig, genericArgs)
	if refusal != nil {
		return none, refusal
	}
	frame, refusal := classifier.frameValues(fn, sig, genericArgs)
	if refusal != nil {
		return none, refusal
	}

	contractDigest, err := FunctionContractDigest(functionID, sig)
	if err != nil {
		return none, fmt.Errorf("async affine handle v4: function %q contract: %w",
			functionID, err)
	}
	requiresMemory := asyncNativeEffectsRequireMemoryV3(sig.Effects)
	logicalDigest, err := callabi.DeriveLogicalCallABIDigestV3(
		callabi.LogicalCallABIRequestV3{
			FunctionContractDigest: contractDigest,
			RequiresMemDomain:      requiresMemory,
		},
	)
	if err != nil {
		return none, fmt.Errorf("async affine handle v4: function %q logical CallABI: %w",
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
		return none, fmt.Errorf("async affine handle v4: function %q source identity: %w",
			functionID, err)
	}
	awaits := make([]AsyncAffineAwaitSiteV4, 0, len(collector.awaits))
	for _, site := range collector.awaits {
		targetSig, ok := checked.FuncSigs[site.Target]
		if !ok {
			return none, classifier.refuse(AsyncAffineRefusalPredecessorV4,
				"await:"+site.Target, "await target has no checked signature")
		}
		targetArgs, refusal := classifier.genericArgs(site.Target)
		if refusal != nil {
			return none, refusal
		}
		for index, typeName := range targetSig.ParamTypes {
			subject := fmt.Sprintf("await:%s:param:%d", site.Target, index)
			_, _, refusal := classifier.frameKind(subject, typeName, targetArgs)
			if refusal != nil {
				return none, refusal
			}
		}
		targetResult, targetFailure, refusal := classifier.signature(
			"await:"+site.Target, targetSig, targetArgs)
		if refusal != nil {
			return none, refusal
		}
		awaits = append(awaits, AsyncAffineAwaitSiteV4{
			NodeID:                 site.NodeID,
			Source:                 site.Source,
			Target:                 site.Target,
			TargetFunctionContract: site.TargetFunctionContract,
			Result:                 targetResult,
			Error:                  targetFailure,
		})
	}
	descriptor := runtimeabi.AsyncAffineDescriptorDigestV4(result)
	certificate := AsyncAffineHandleLifetimeCertificateV4{
		Schema:                 AsyncAffineHandleLifetimeSchemaV4,
		Status:                 runtimeabi.AsyncAffineHandleStatusV4,
		Selection:              runtimeabi.AsyncAffineHandleSelectionV4,
		CarrierContract:        runtimeabi.AsyncAffineHandleContractDigestV4(),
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
		ResultDescriptor:       hex.EncodeToString(descriptor[:]),
		FrameValues:            frame,
		AwaitSites:             awaits,
	}
	certificate.Digest, err = asyncAffineHandleCertificateDigestV4(certificate)
	if err != nil {
		return none, err
	}
	return certificate, nil
}

// ValidateAsyncAffineHandleLifetimeCertificateV4 rejects every certificate
// that is not the exact replay of checked source.
func ValidateAsyncAffineHandleLifetimeCertificateV4(
	checked *CheckedProgram,
	certificate AsyncAffineHandleLifetimeCertificateV4,
) error {
	if certificate.Schema != AsyncAffineHandleLifetimeSchemaV4 ||
		certificate.Status != runtimeabi.AsyncAffineHandleStatusV4 ||
		certificate.Selection != runtimeabi.AsyncAffineHandleSelectionV4 {
		return fmt.Errorf("async affine handle v4: schema, status, or selection mismatch")
	}
	digest, err := asyncAffineHandleCertificateDigestV4(certificate)
	if err != nil {
		return err
	}
	if certificate.Digest != digest {
		return fmt.Errorf("async affine handle v4: certificate digest mismatch")
	}
	if err := runtimeabi.ValidateAsyncAffineCarrierLayoutV4(certificate.Result); err != nil {
		return err
	}
	if certificate.Error != nil {
		if err := runtimeabi.ValidateAsyncAffineErrorLayoutV4(*certificate.Error); err != nil {
			return err
		}
	}
	rebuilt, err := BuildAsyncAffineHandleLifetimeCertificateV4(checked, certificate.FunctionID)
	if err != nil {
		return fmt.Errorf("async affine handle v4: source replay: %w", err)
	}
	if !reflect.DeepEqual(certificate, rebuilt) {
		return fmt.Errorf("async affine handle v4: certificate does not match checked source")
	}
	return nil
}

// CheckAsyncAffineHandleResultV4 validates one result carrier image of a
// certified Task against the legacy row that owns its right. It rejects a
// kind substitution, a stale legacy row, a copied or foreign claim, and a
// live task.i32 with a spawn error.
func CheckAsyncAffineHandleResultV4(
	certificate AsyncAffineHandleLifetimeCertificateV4,
	raw []byte,
	row *runtimeabi.AsyncAffineLegacyRowV4,
) (runtimeabi.AsyncAffineCarrierValueV4, error) {
	value, err := runtimeabi.DecodeAsyncAffineCarrierV4(certificate.Result, raw)
	if err != nil {
		return runtimeabi.AsyncAffineCarrierValueV4{}, err
	}
	if err := runtimeabi.ValidateAsyncAffineLegacyRowV4(certificate.Result, value,
		row); err != nil {
		return runtimeabi.AsyncAffineCarrierValueV4{}, err
	}
	return value, nil
}

func asyncAffineHandleCertificateDigestV4(
	certificate AsyncAffineHandleLifetimeCertificateV4,
) (string, error) {
	certificate.Digest = ""
	raw, err := json.Marshal(certificate)
	if err != nil {
		return "", fmt.Errorf("async affine handle v4: encode certificate: %w", err)
	}
	sum := sha256.Sum256(raw)
	return "async-affine-handle-cert:sha256:" + hex.EncodeToString(sum[:]), nil
}

type asyncAffineClassifierV4 struct {
	checked    *CheckedProgram
	functionID string
	module     string
	source     string
}

func (c asyncAffineClassifierV4) refuse(
	code string,
	subject string,
	reason string,
) *AsyncAffineHandleLifetimeRefusalV4 {
	return &AsyncAffineHandleLifetimeRefusalV4{
		Code:       code,
		FunctionID: c.functionID,
		Source:     c.source,
		Subject:    subject,
		Reason:     reason,
	}
}

// genericArgs returns the checked type arguments of a monomorphized generic
// instance. Every argument must be one legacy affine handle type.
func (c asyncAffineClassifierV4) genericArgs(
	functionID string,
) ([]string, *AsyncAffineHandleLifetimeRefusalV4) {
	for index := strings.Index(functionID, "__"); index > 0; {
		base := functionID[:index]
		if template, ok := c.checked.FuncSigs[base]; ok && template.Generic {
			args, ok := asyncScalarDecodeGenericArgsV4(functionID[index+2:], c.checked.Types)
			if !ok || len(args) != template.GenericArity {
				return nil, c.refuse(AsyncAffineRefusalGenericArgV4, "generic:"+functionID,
					"generic instance arguments cannot be decoded")
			}
			for _, arg := range args {
				if _, ok := runtimeabi.AsyncAffineKindForTypeV4(arg); !ok {
					return nil, c.refuse(AsyncAffineRefusalGenericArgV4, "generic:"+functionID,
						fmt.Sprintf("type argument %q is not a legacy affine handle", arg))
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

func (c asyncAffineClassifierV4) signature(
	subject string,
	sig FuncSig,
	genericArgs []string,
) (
	runtimeabi.AsyncAffineCarrierLayoutV4,
	*runtimeabi.AsyncAffineErrorLayoutV4,
	*AsyncAffineHandleLifetimeRefusalV4,
) {
	if sig.ReturnOwnership == "borrow" || sig.ReturnOwnership == "inout" {
		return runtimeabi.AsyncAffineCarrierLayoutV4{}, nil, c.refuse(
			AsyncAffineRefusalPointerV4, subject+":return",
			"a "+sig.ReturnOwnership+" result is not an affine carrier")
	}
	result, refusal := c.carrier(subject+":return", sig.ReturnType, genericArgs)
	if refusal != nil {
		return runtimeabi.AsyncAffineCarrierLayoutV4{}, nil, refusal
	}
	if sig.ThrowsType == "" {
		return result, nil, nil
	}
	failure, refusal := c.errorCarrier(subject+":throws", sig.ThrowsType)
	if refusal != nil {
		return runtimeabi.AsyncAffineCarrierLayoutV4{}, nil, refusal
	}
	return result, &failure, nil
}

// frameKind classifies one frame or argument value: an affine carrier, Int,
// or Bool.
func (c asyncAffineClassifierV4) frameKind(
	subject string,
	typeName string,
	genericArgs []string,
) (string, *runtimeabi.AsyncAffineCarrierLayoutV4, *AsyncAffineHandleLifetimeRefusalV4) {
	if refusal := c.fullV1(subject, typeName); refusal != nil {
		return "", nil, refusal
	}
	if info := c.checked.Types[typeName]; typeName == "i32" ||
		(info != nil && info.Kind == TypeI32 && typeName != "task.group") {
		return "int", nil, nil
	}
	if info := c.checked.Types[typeName]; typeName == "bool" ||
		(info != nil && info.Kind == TypeBool) {
		return "bool", nil, nil
	}
	layout, refusal := c.carrier(subject, typeName, genericArgs)
	if refusal != nil {
		return "", nil, refusal
	}
	return "affine", &layout, nil
}

func (c asyncAffineClassifierV4) frameValues(
	fn CheckedFunc,
	sig FuncSig,
	genericArgs []string,
) ([]AsyncAffineFrameValueV4, *AsyncAffineHandleLifetimeRefusalV4) {
	values := map[string]AsyncAffineFrameValueV4{}
	for index, name := range sig.ParamNames {
		ownership := ""
		if index < len(sig.ParamOwnership) {
			ownership = sig.ParamOwnership[index]
		}
		if ownership == "inout" || ownership == "borrow" {
			return nil, c.refuse(AsyncAffineRefusalPointerV4, "param:"+name,
				"a "+ownership+" parameter cannot move an affine right into a Task")
		}
		typeName := ""
		if index < len(sig.ParamTypes) {
			typeName = sig.ParamTypes[index]
		}
		values[name] = AsyncAffineFrameValueV4{Name: name, Origin: "param", TypeName: typeName}
	}
	for name, local := range fn.Locals {
		if _, param := values[name]; param || local.TypeName == "" {
			continue
		}
		values[name] = AsyncAffineFrameValueV4{Name: name, Origin: "local",
			TypeName: local.TypeName}
	}
	names := make([]string, 0, len(values))
	for name := range values {
		names = append(names, name)
	}
	sort.Strings(names)
	uses, looped := asyncAffineIdentUsesV4(fn.Decl.Body)
	frame := make([]AsyncAffineFrameValueV4, 0, len(names))
	for _, name := range names {
		value := values[name]
		subject := value.Origin + ":" + name
		kind, layout, refusal := c.frameKind(subject, value.TypeName, genericArgs)
		if refusal != nil {
			return nil, refusal
		}
		value.Kind, value.Layout = kind, layout
		if layout != nil {
			value.Uses = uses[name]
			if value.Uses > 1 || looped[name] {
				return nil, c.refuse(AsyncAffineRefusalCopiedClaimV4, subject,
					fmt.Sprintf("affine value is read %d times or inside a loop; a "+
						"second read would copy its claim", value.Uses))
			}
		}
		frame = append(frame, value)
	}
	return frame, nil
}

// fullV1 refuses a full-v1 Task, TaskScope, ActorRef, or other compiler-owned
// opaque actor/task type, including one registered under a legacy name.
func (c asyncAffineClassifierV4) fullV1(
	subject string,
	typeName string,
) *AsyncAffineHandleLifetimeRefusalV4 {
	base := typeName
	if open := strings.IndexByte(typeName, '<'); open > 0 {
		base = typeName[:open]
	}
	switch base {
	case "Task", "TaskScope", "ActorRef", "TaskEntry", "ActorEntry":
		return c.refuse(AsyncAffineRefusalFullV1V4, subject,
			fmt.Sprintf("full-v1 %q cannot substitute a legacy affine handle", typeName))
	}
	info := c.checked.Types[typeName]
	if info != nil && (info.Kind == TypeOpaque || info.ScopeSubordinate ||
		info.HiddenLifetimeParams != 0) {
		return c.refuse(AsyncAffineRefusalFullV1V4, subject,
			fmt.Sprintf("%q is a full-v1 opaque handle, not a legacy layout", typeName))
	}
	return nil
}

// legacyLeaf checks that typeName is one of the three legacy handle types with
// its exact legacy checked layout.
func (c asyncAffineClassifierV4) legacyLeaf(
	subject string,
	typeName string,
) (runtimeabi.AsyncAffineKindV4, bool, *AsyncAffineHandleLifetimeRefusalV4) {
	kind, ok := runtimeabi.AsyncAffineKindForTypeV4(typeName)
	if !ok {
		return 0, false, nil
	}
	if refusal := c.fullV1(subject, typeName); refusal != nil {
		return 0, false, refusal
	}
	info := c.checked.Types[typeName]
	want := map[runtimeabi.AsyncAffineKindV4]TypeKind{
		runtimeabi.AsyncAffineKindLegacyTaskI32V4:   TypeStruct,
		runtimeabi.AsyncAffineKindActorV4:           TypeActor,
		runtimeabi.AsyncAffineKindLegacyTaskGroupV4: TypeI32,
	}[kind]
	if info == nil || info.Kind != want || info.Affine ||
		info.SlotCount != int(runtimeabi.AsyncAffineLegacySlotsV4(kind)) {
		return 0, false, c.refuse(AsyncAffineRefusalLayoutV4, subject,
			fmt.Sprintf("checked %q is not its legacy %d-slot layout", typeName,
				runtimeabi.AsyncAffineLegacySlotsV4(kind)))
	}
	if kind == runtimeabi.AsyncAffineKindLegacyTaskI32V4 &&
		(len(info.Fields) != 2 || info.Fields[0].Name != "value" || info.Fields[0].Offset != 0 ||
			info.Fields[1].Name != "error" || info.Fields[1].Offset != 1) {
		return 0, false, c.refuse(AsyncAffineRefusalLayoutV4, subject,
			"checked task.i32 is not handle@0, spawn error@8")
	}
	return kind, true, nil
}

// carrier classifies one value type that must hold exactly one legacy affine
// leaf. A type equal to a generic argument is a monomorphized T carrier.
func (c asyncAffineClassifierV4) carrier(
	subject string,
	typeName string,
	genericArgs []string,
) (runtimeabi.AsyncAffineCarrierLayoutV4, *AsyncAffineHandleLifetimeRefusalV4) {
	none := runtimeabi.AsyncAffineCarrierLayoutV4{}
	if refusal := c.fullV1(subject, typeName); refusal != nil {
		return none, refusal
	}
	build := func(
		kind runtimeabi.AsyncAffineKindV4,
		wrapper runtimeabi.AsyncAffineWrapperV4,
		field string,
		cases uint32,
		ordinal uint32,
	) (runtimeabi.AsyncAffineCarrierLayoutV4, *AsyncAffineHandleLifetimeRefusalV4) {
		layout, err := runtimeabi.NewAsyncAffineCarrierLayoutV4(kind, wrapper, typeName, field,
			cases, ordinal)
		if err != nil {
			return none, c.refuse(AsyncAffineRefusalLayoutV4, subject, err.Error())
		}
		return layout, nil
	}
	kind, leaf, refusal := c.legacyLeaf(subject, typeName)
	if refusal != nil {
		return none, refusal
	}
	if leaf {
		wrapper := runtimeabi.AsyncAffineWrapperDirectV4
		for _, arg := range genericArgs {
			if arg == typeName {
				wrapper = runtimeabi.AsyncAffineWrapperGenericV4
			}
		}
		return build(kind, wrapper, "", 0, 0)
	}
	info := c.checked.Types[typeName]
	if info == nil {
		if typeName == "i32" || typeName == "bool" {
			return none, c.refuse(AsyncAffineRefusalNoAffineLeafV4, subject,
				fmt.Sprintf("%q holds no legacy affine leaf", typeName))
		}
		return none, c.refuse(AsyncAffineRefusalShapeV4, subject,
			fmt.Sprintf("type %q is outside sets 12-17", typeName))
	}
	switch info.Kind {
	case TypeOptional:
		kind, leaf, refusal := c.legacyLeaf(subject, info.ElemType)
		if refusal != nil {
			return none, refusal
		}
		if !leaf {
			return none, c.refuse(AsyncAffineRefusalShapeV4, subject,
				fmt.Sprintf("optional %q holds no legacy affine leaf", typeName))
		}
		if info.SlotCount != int(runtimeabi.AsyncAffineLegacySlotsV4(kind))+1 {
			return none, c.refuse(AsyncAffineRefusalLayoutV4, subject,
				"checked optional is not payload slots then one tag slot")
		}
		return build(kind, runtimeabi.AsyncAffineWrapperOptionalV4, "", 0, 0)
	case TypeStruct:
		if len(info.Fields) != 1 {
			return none, c.refuse(AsyncAffineRefusalShapeV4, subject,
				fmt.Sprintf("struct %q is not a one-field Box", typeName))
		}
		field := info.Fields[0]
		kind, leaf, refusal := c.legacyLeaf(subject, field.TypeName)
		if refusal != nil {
			return none, refusal
		}
		if !leaf {
			return none, c.refuse(AsyncAffineRefusalShapeV4, subject,
				fmt.Sprintf("Box field type %q is not a legacy affine handle", field.TypeName))
		}
		slots := int(runtimeabi.AsyncAffineLegacySlotsV4(kind))
		if field.Offset != 0 || field.SlotCount != slots || info.SlotCount != slots {
			return none, c.refuse(AsyncAffineRefusalLayoutV4, subject,
				"checked Box field offsets or slots are not the legacy span")
		}
		wrapper := runtimeabi.AsyncAffineWrapperBoxV4
		if base, rest, found := strings.Cut(typeName, "__"); found && base != "" {
			args, ok := decodeGenericInstanceArgsV1(rest, c.checked.Types, c.module)
			want := aggregateTypeDisplayV1(field.TypeName, c.checked.Types, c.module)
			if !ok || len(args) != 1 || args[0] != want {
				return none, c.refuse(AsyncAffineRefusalGenericArgV4, subject,
					fmt.Sprintf("generic instance %q is not Box<T> over its field", typeName))
			}
			wrapper = runtimeabi.AsyncAffineWrapperGenericV4
		}
		return build(kind, wrapper, field.Name, 0, 0)
	case TypeEnum:
		return c.enumCarrier(subject, typeName, info, build)
	case TypeI32, TypeBool:
		return none, c.refuse(AsyncAffineRefusalNoAffineLeafV4, subject,
			fmt.Sprintf("%q holds no legacy affine leaf", typeName))
	default:
		return none, c.refuse(AsyncAffineRefusalShapeV4, subject,
			fmt.Sprintf("type %q is outside sets 12-17", typeName))
	}
}

func (c asyncAffineClassifierV4) enumCarrier(
	subject string,
	typeName string,
	info *TypeInfo,
	build func(
		runtimeabi.AsyncAffineKindV4,
		runtimeabi.AsyncAffineWrapperV4,
		string,
		uint32,
		uint32,
	) (runtimeabi.AsyncAffineCarrierLayoutV4, *AsyncAffineHandleLifetimeRefusalV4),
) (runtimeabi.AsyncAffineCarrierLayoutV4, *AsyncAffineHandleLifetimeRefusalV4) {
	none := runtimeabi.AsyncAffineCarrierLayoutV4{}
	payloadCase, payloadOrdinal := "", -1
	var kind runtimeabi.AsyncAffineKindV4
	for index, enumCase := range info.EnumCases {
		if int(enumCase.Ordinal) != index {
			return none, c.refuse(AsyncAffineRefusalLayoutV4, subject,
				fmt.Sprintf("checked case %q ordinal is not its order", enumCase.Name))
		}
		if len(enumCase.PayloadTypes) == 0 {
			continue
		}
		if len(enumCase.PayloadTypes) != 1 || payloadOrdinal >= 0 {
			return none, c.refuse(AsyncAffineRefusalShapeV4, subject,
				fmt.Sprintf("enum %q is not a one-payload handle enum", typeName))
		}
		caseKind, leaf, refusal := c.legacyLeaf(subject, enumCase.PayloadTypes[0])
		if refusal != nil {
			return none, refusal
		}
		if !leaf {
			return none, c.refuse(AsyncAffineRefusalShapeV4, subject,
				fmt.Sprintf("case %q payload is not a legacy affine handle", enumCase.Name))
		}
		slots := int(runtimeabi.AsyncAffineLegacySlotsV4(caseKind))
		if len(enumCase.PayloadSlots) != 1 || enumCase.PayloadSlots[0] != slots {
			return none, c.refuse(AsyncAffineRefusalLayoutV4, subject,
				fmt.Sprintf("checked case %q payload is not the legacy span", enumCase.Name))
		}
		kind, payloadCase, payloadOrdinal = caseKind, enumCase.Name, index
	}
	if payloadOrdinal < 0 {
		return none, c.refuse(AsyncAffineRefusalNoAffineLeafV4, subject,
			fmt.Sprintf("enum %q holds no legacy affine leaf", typeName))
	}
	if info.SlotCount != 1+int(runtimeabi.AsyncAffineLegacySlotsV4(kind)) {
		return none, c.refuse(AsyncAffineRefusalLayoutV4, subject,
			"checked enum is not one ordinal slot then the payload")
	}
	return build(kind, runtimeabi.AsyncAffineWrapperEnumV4, payloadCase,
		uint32(len(info.EnumCases)), uint32(payloadOrdinal))
}

// errorCarrier admits only a no-payload checked error enum whose ordinals are
// its case order.
func (c asyncAffineClassifierV4) errorCarrier(
	subject string,
	typeName string,
) (runtimeabi.AsyncAffineErrorLayoutV4, *AsyncAffineHandleLifetimeRefusalV4) {
	none := runtimeabi.AsyncAffineErrorLayoutV4{}
	info := c.checked.Types[typeName]
	if info == nil || info.Kind != TypeEnum || len(info.EnumCases) == 0 {
		return none, c.refuse(AsyncAffineRefusalErrorTypeV4, subject,
			fmt.Sprintf("checked error %q is not a no-payload enum", typeName))
	}
	for index, enumCase := range info.EnumCases {
		if len(enumCase.PayloadTypes) != 0 || int(enumCase.Ordinal) != index {
			return none, c.refuse(AsyncAffineRefusalErrorTypeV4, subject,
				fmt.Sprintf("checked error case %q has a payload or moved ordinal",
					enumCase.Name))
		}
	}
	layout, err := runtimeabi.NewAsyncAffineErrorLayoutV4(typeName,
		uint32(len(info.EnumCases)))
	if err != nil {
		return none, c.refuse(AsyncAffineRefusalLayoutV4, subject, err.Error())
	}
	return layout, nil
}

// asyncAffineIdentUsesV4 counts identifier reads in body, and marks every name
// read inside a while or for loop body.
func asyncAffineIdentUsesV4(body []frontend.Stmt) (map[string]int, map[string]bool) {
	uses, looped := map[string]int{}, map[string]bool{}
	seen := map[uintptr]bool{}
	var walk func(value reflect.Value, loop bool)
	walk = func(value reflect.Value, loop bool) {
		switch value.Kind() {
		case reflect.Interface:
			if !value.IsNil() {
				walk(value.Elem(), loop)
			}
		case reflect.Pointer:
			if value.IsNil() || seen[value.Pointer()] {
				return
			}
			seen[value.Pointer()] = true
			switch node := value.Interface().(type) {
			case *frontend.IdentExpr:
				uses[node.Name]++
				if loop {
					looped[node.Name] = true
				}
				return
			case *frontend.WhileStmt, *frontend.ForRangeStmt:
				loop = true
			}
			walk(value.Elem(), loop)
		case reflect.Struct:
			for index := 0; index < value.NumField(); index++ {
				if value.Type().Field(index).IsExported() {
					walk(value.Field(index), loop)
				}
			}
		case reflect.Slice, reflect.Array:
			for index := 0; index < value.Len(); index++ {
				walk(value.Index(index), loop)
			}
		case reflect.Map:
			iter := value.MapRange()
			for iter.Next() {
				walk(iter.Value(), loop)
			}
		}
	}
	walk(reflect.ValueOf(body), false)
	return uses, looped
}
