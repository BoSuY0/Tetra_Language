package callabi

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"reflect"
	"sort"
	"strings"
)

const (
	LinuxX64CallABISchemaV3       = "tetra.call-abi.linux-x64.v3"
	CallableTypeContractSchemaV3  = "tetra.call-abi.callable-type.v3"
	MemoryCallABIContractDigestV3 = "a3528d2dd68563f9976dc4e3c297a1fda5a92e360363bf220c5e" +
		"1ba337877064"
	LinuxX64NoMemoryBindingSlotV3    = -1
	LinuxX64MemoryBindingSlotCountV3 = 2
)

type MemoryDomainBindingV1 struct {
	DomainHandle       uint64 `json:"domain_handle"`
	AllocatorAuthority uint64 `json:"allocator_authority"`
}

func AuthenticateMemoryDomainBindingV1(
	expected MemoryDomainBindingV1,
	supplied MemoryDomainBindingV1,
	processRoot MemoryDomainBindingV1,
) error {
	if !validMemoryDomainBindingV1(expected) {
		return fmt.Errorf("callabi v3: expected MemoryDomainBindingV1 is not initialized")
	}
	if !validMemoryDomainBindingV1(supplied) {
		return fmt.Errorf("callabi v3: ABI_MISMATCH: missing memory domain binding")
	}
	if validMemoryDomainBindingV1(processRoot) && expected != processRoot &&
		supplied == processRoot {
		return fmt.Errorf("callabi v3: ABI_MISMATCH: process-root substitution")
	}
	if supplied != expected &&
		supplied.DomainHandle == expected.AllocatorAuthority &&
		supplied.AllocatorAuthority == expected.DomainHandle {
		return fmt.Errorf("callabi v3: ABI_MISMATCH: swapped memory binding slots")
	}
	if supplied.DomainHandle != expected.DomainHandle ||
		supplied.AllocatorAuthority != expected.AllocatorAuthority {
		return fmt.Errorf("callabi v3: ABI_MISMATCH: memory binding does not authenticate")
	}
	return nil
}

func validMemoryDomainBindingV1(binding MemoryDomainBindingV1) bool {
	return binding.DomainHandle != 0 && binding.AllocatorAuthority != 0
}

type LinuxX64CallABIRequestV3 struct {
	ParamLayouts                  []LinuxX64ParamLayoutV2
	ParamValueSlots               int
	ResultValueSlots              int
	InoutValueSlots               int
	ErrorValueSlots               int
	Throws                        bool
	OwnerTokens                   OwnerTokenABIContractV1
	RequiresMemDomain             bool
	RequiresPrivacyContext        bool
	RawPointerBoundsParams        []int
	RawPointerBoundsLeaves        []LinuxX64RawPointerParamV3
	LogicalFunctionContractDigest string
}

type LogicalCallABIRequestV3 struct {
	FunctionContractDigest string
	RequiresMemDomain      bool
	RequiresPrivacyContext bool
}

type CallableTypeContractRequestV3 struct {
	ParamTypes      []string
	ParamOwnership  []string
	ReturnType      string
	ReturnOwnership string
	ThrowsType      string
	Effects         []string
}

func DeriveCallableTypeContractDigestV3(
	request CallableTypeContractRequestV3,
) (string, error) {
	if len(request.ParamTypes) != len(request.ParamOwnership) {
		return "", fmt.Errorf(
			"callabi v3: callable parameter types/ownership length mismatch",
		)
	}
	params := make([]struct {
		Type      string `json:"type"`
		Ownership string `json:"ownership"`
	}, len(request.ParamTypes))
	for index := range request.ParamTypes {
		if strings.TrimSpace(request.ParamTypes[index]) == "" {
			return "", fmt.Errorf("callabi v3: callable parameter %d type is empty", index)
		}
		params[index].Type = request.ParamTypes[index]
		params[index].Ownership = request.ParamOwnership[index]
	}
	if strings.TrimSpace(request.ReturnType) == "" {
		return "", fmt.Errorf("callabi v3: callable return type is empty")
	}
	effects := append([]string(nil), request.Effects...)
	sort.Strings(effects)
	for index, effect := range effects {
		if strings.TrimSpace(effect) == "" ||
			(index > 0 && effects[index-1] == effect) {
			return "", fmt.Errorf("callabi v3: callable effects are not a canonical set")
		}
	}
	payload := struct {
		Schema          string   `json:"schema"`
		Params          any      `json:"params"`
		ReturnType      string   `json:"return_type"`
		ReturnOwnership string   `json:"return_ownership"`
		ThrowsType      string   `json:"throws_type"`
		Effects         []string `json:"effects"`
	}{
		Schema:          CallableTypeContractSchemaV3,
		Params:          params,
		ReturnType:      request.ReturnType,
		ReturnOwnership: request.ReturnOwnership,
		ThrowsType:      request.ThrowsType,
		Effects:         effects,
	}
	return callABIV3Digest("tetra.call-abi.callable-type-digest.v3", payload)
}

func DeriveLogicalCallABIDigestV3(request LogicalCallABIRequestV3) (string, error) {
	if !validCallABIV3SHA256Digest(request.FunctionContractDigest) {
		return "", fmt.Errorf("callabi v3: invalid semantic function contract digest")
	}
	payload := struct {
		Schema                   string `json:"schema"`
		FunctionContractDigest   string `json:"function_contract_digest"`
		MemoryCallABIContract    string `json:"memory_call_abi_contract"`
		RequiresMemDomain        bool   `json:"requires_mem_domain"`
		RequiresPrivacyContext   bool   `json:"requires_privacy_context,omitempty"`
		PrivacyCallABIContractV1 string `json:"privacy_call_abi_contract,omitempty"`
	}{
		Schema:                 "tetra.call-abi.logical.v3",
		FunctionContractDigest: request.FunctionContractDigest,
		MemoryCallABIContract:  MemoryCallABIContractDigestV3,
		RequiresMemDomain:      request.RequiresMemDomain,
		RequiresPrivacyContext: request.RequiresPrivacyContext,
	}
	if request.RequiresPrivacyContext {
		payload.PrivacyCallABIContractV1 = PrivacyCallABIContractDigestV1
	}
	return callABIV3Digest("tetra.call-abi.logical-digest.v3", payload)
}

type LinuxX64CallABIV3 struct {
	Schema                string `json:"schema"`
	MemoryCallABIContract string `json:"memory_call_abi_contract"`
	// line-length: ignore-next-line
	LogicalFunctionContractDigest string                       `json:"logical_function_contract_digest"`
	ParamLayouts                  []LinuxX64ParamLayoutV2      `json:"param_layouts,omitempty"`
	SourceParamCount              int                          `json:"source_param_count"`
	ParamValueSlots               int                          `json:"param_value_slots"`
	ResultValueSlots              int                          `json:"result_value_slots"`
	InoutValueSlots               int                          `json:"inout_value_slots"`
	ErrorValueSlots               int                          `json:"error_value_slots"`
	Throws                        bool                         `json:"throws"`
	RequiresMemDomain             bool                         `json:"requires_mem_domain"`
	MemoryDomainSlot              int                          `json:"memory_domain_slot"`
	AllocatorAuthoritySlot        int                          `json:"allocator_authority_slot"`
	RawPointerBounds              []LinuxX64RawPointerBoundsV3 `json:"raw_pointer_bounds,omitempty"`

	// The privacy context fields form their own block so their tags stay narrow.
	RequiresPrivacyContext  bool   `json:"requires_privacy_context,omitempty"`
	PrivacyCallABIContract  string `json:"privacy_call_abi_contract,omitempty"`
	PrivacyContextBaseSlot  int    `json:"privacy_context_base_slot,omitempty"`
	PrivacyContextSlotCount int    `json:"privacy_context_slot_count,omitempty"`

	SourceValueBaseSlot int                        `json:"source_value_base_slot"`
	OwnerTokens         OwnerTokenABIContractV1    `json:"owner_tokens"`
	ParamTokenSlots     []LinuxX64ParamTokenSlotV2 `json:"param_token_slots,omitempty"`
	PhysicalParamSlots  int                        `json:"physical_param_slots"`
	ResultSlots         []LinuxX64ReturnSlotV2     `json:"result_slots,omitempty"`
	ResultSlotCount     int                        `json:"result_slot_count"`
	StatusSlot          int                        `json:"status_slot"`
	Transport           LinuxX64ReturnTransportV2  `json:"transport"`
	RegisterReturnSlots int                        `json:"register_return_slots"`
	SRetFrame           *LinuxX64SRetFrameV2       `json:"sret_frame,omitempty"`
	LogicalDigest       string                     `json:"logical_digest"`
	PhysicalDigest      string                     `json:"physical_digest"`
	Digest              string                     `json:"digest"`
}

// LinuxX64RawPointerBoundsV3 identifies the immutable base/usable pair that
// accompanies one borrowed raw-pointer source parameter. The pair is a hidden
// physical prefix. It is not a source-visible value.
type LinuxX64RawPointerBoundsV3 struct {
	ParamIndex int `json:"param_index"`
	ValueSlot  int `json:"value_slot"`
	BaseSlot   int `json:"base_slot"`
	UsableSlot int `json:"usable_slot"`
}

// LinuxX64RawPointerParamV3 names one pointer leaf in a source parameter.
// ValueSlot is relative to that parameter's flattened source-value layout.
type LinuxX64RawPointerParamV3 struct {
	ParamIndex int `json:"param_index"`
	ValueSlot  int `json:"value_slot"`
}

func DeriveLinuxX64CallABIV3(
	request LinuxX64CallABIRequestV3,
) (LinuxX64CallABIV3, error) {
	logicalDigest, err := DeriveLogicalCallABIDigestV3(LogicalCallABIRequestV3{
		FunctionContractDigest: request.LogicalFunctionContractDigest,
		RequiresMemDomain:      request.RequiresMemDomain,
		RequiresPrivacyContext: request.RequiresPrivacyContext,
	})
	if err != nil {
		return LinuxX64CallABIV3{}, err
	}
	base, err := DeriveLinuxX64CallABIV2(LinuxX64CallABIRequestV2{
		ParamLayouts:     cloneLinuxX64ParamLayoutsV2(request.ParamLayouts),
		ParamValueSlots:  request.ParamValueSlots,
		ResultValueSlots: request.ResultValueSlots,
		InoutValueSlots:  request.InoutValueSlots,
		ErrorValueSlots:  request.ErrorValueSlots,
		Throws:           request.Throws,
		OwnerTokens:      cloneOwnerTokenContractV1(request.OwnerTokens),
	})
	if err != nil {
		return LinuxX64CallABIV3{}, fmt.Errorf(
			"%s",
			strings.ReplaceAll(err.Error(), "v2", "v3"),
		)
	}
	rawPointerBounds, err := requestedRawPointerBoundsV3(request)
	if err != nil {
		return LinuxX64CallABIV3{}, err
	}
	if err := validateRawPointerBoundsParamsV3(
		rawPointerBounds,
		request.ParamLayouts,
		request.RequiresMemDomain,
	); err != nil {
		return LinuxX64CallABIV3{}, err
	}

	hiddenSRet := 0
	if base.SRetFrame != nil {
		hiddenSRet = 1
	}
	memorySlots := 0
	if request.RequiresMemDomain {
		memorySlots = LinuxX64MemoryBindingSlotCountV3
	}
	rawPointerBoundsSlots := len(rawPointerBounds) * 2
	privacyContextSlots := 0
	if request.RequiresPrivacyContext {
		privacyContextSlots = LinuxX64PrivacyContextSlotCountV3
	}
	hiddenPrefixSlots, err := checkedLinuxX64BoundedSlotAddV2(
		memorySlots,
		rawPointerBoundsSlots,
		LinuxX64PhysicalParamSlotLimitV2,
		"hidden physical parameter slots",
	)
	if err != nil {
		return LinuxX64CallABIV3{}, fmt.Errorf(
			"%s",
			strings.ReplaceAll(err.Error(), "v2", "v3"),
		)
	}
	hiddenPrefixSlots, err = checkedLinuxX64BoundedSlotAddV2(
		hiddenPrefixSlots,
		privacyContextSlots,
		LinuxX64PhysicalParamSlotLimitV2,
		"hidden physical parameter slots",
	)
	if err != nil {
		return LinuxX64CallABIV3{}, fmt.Errorf(
			"%s",
			strings.ReplaceAll(err.Error(), "v2", "v3"),
		)
	}
	physicalParamSlots, err := checkedLinuxX64BoundedSlotAddV2(
		base.PhysicalParamSlots,
		hiddenPrefixSlots,
		LinuxX64PhysicalParamSlotLimitV2,
		"physical parameter slots",
	)
	if err != nil {
		return LinuxX64CallABIV3{}, fmt.Errorf(
			"%s",
			strings.ReplaceAll(err.Error(), "v2", "v3"),
		)
	}
	abi := LinuxX64CallABIV3{
		Schema:                        LinuxX64CallABISchemaV3,
		MemoryCallABIContract:         MemoryCallABIContractDigestV3,
		LogicalFunctionContractDigest: request.LogicalFunctionContractDigest,
		ParamLayouts:                  cloneLinuxX64ParamLayoutsV2(base.ParamLayouts),
		SourceParamCount:              base.SourceParamCount,
		ParamValueSlots:               base.ParamValueSlots,
		ResultValueSlots:              base.ResultValueSlots,
		InoutValueSlots:               base.InoutValueSlots,
		ErrorValueSlots:               base.ErrorValueSlots,
		Throws:                        base.Throws,
		RequiresMemDomain:             request.RequiresMemDomain,
		MemoryDomainSlot:              LinuxX64NoMemoryBindingSlotV3,
		AllocatorAuthoritySlot:        LinuxX64NoMemoryBindingSlotV3,
		RequiresPrivacyContext:        request.RequiresPrivacyContext,
		SourceValueBaseSlot:           hiddenSRet + hiddenPrefixSlots,
		OwnerTokens:                   cloneOwnerTokenContractV1(base.OwnerTokens),
		PhysicalParamSlots:            physicalParamSlots,
		ResultSlots:                   cloneLinuxX64ReturnSlotsV2(base.ResultSlots),
		ResultSlotCount:               base.ResultSlotCount,
		StatusSlot:                    base.StatusSlot,
		Transport:                     base.Transport,
		RegisterReturnSlots:           base.RegisterReturnSlots,
		SRetFrame:                     cloneLinuxX64SRetFrameV2(base.SRetFrame),
	}
	if request.RequiresMemDomain {
		abi.MemoryDomainSlot = hiddenSRet
		abi.AllocatorAuthoritySlot = hiddenSRet + 1
	}
	if request.RequiresPrivacyContext {
		abi.PrivacyCallABIContract = PrivacyCallABIContractDigestV1
		abi.PrivacyContextBaseSlot = hiddenSRet + memorySlots + rawPointerBoundsSlots
		abi.PrivacyContextSlotCount = LinuxX64PrivacyContextSlotCountV3
	}
	if len(rawPointerBounds) > 0 {
		abi.RawPointerBounds = make(
			[]LinuxX64RawPointerBoundsV3,
			len(rawPointerBounds),
		)
		baseSlot := hiddenSRet + memorySlots
		for index, param := range rawPointerBounds {
			abi.RawPointerBounds[index] = LinuxX64RawPointerBoundsV3{
				ParamIndex: param.ParamIndex,
				ValueSlot:  param.ValueSlot,
				BaseSlot:   baseSlot + index*2,
				UsableSlot: baseSlot + index*2 + 1,
			}
		}
	}
	if len(base.ParamTokenSlots) > 0 {
		abi.ParamTokenSlots = make([]LinuxX64ParamTokenSlotV2, len(base.ParamTokenSlots))
		for i, slot := range base.ParamTokenSlots {
			abi.ParamTokenSlots[i] = slot
			abi.ParamTokenSlots[i].Slot += hiddenPrefixSlots
		}
	}
	abi.LogicalDigest = logicalDigest
	physicalPayload := abi
	physicalPayload.LogicalDigest = ""
	physicalPayload.PhysicalDigest = ""
	physicalPayload.Digest = ""
	abi.PhysicalDigest, err = callABIV3Digest(
		"tetra.call-abi.physical-digest.linux-x64.v3",
		physicalPayload,
	)
	if err != nil {
		return LinuxX64CallABIV3{}, err
	}
	abi.Digest = abi.PhysicalDigest
	return abi, nil
}

func ValidateLinuxX64CallABIV3(abi LinuxX64CallABIV3) error {
	if abi.Schema != LinuxX64CallABISchemaV3 {
		return fmt.Errorf("callabi: linux-x64 v3 schema = %q", abi.Schema)
	}
	expected, err := DeriveLinuxX64CallABIV3(LinuxX64CallABIRequestV3{
		ParamLayouts:                  cloneLinuxX64ParamLayoutsV2(abi.ParamLayouts),
		ParamValueSlots:               abi.ParamValueSlots,
		ResultValueSlots:              abi.ResultValueSlots,
		InoutValueSlots:               abi.InoutValueSlots,
		ErrorValueSlots:               abi.ErrorValueSlots,
		Throws:                        abi.Throws,
		OwnerTokens:                   cloneOwnerTokenContractV1(abi.OwnerTokens),
		RequiresMemDomain:             abi.RequiresMemDomain,
		RequiresPrivacyContext:        abi.RequiresPrivacyContext,
		RawPointerBoundsLeaves:        rawPointerBoundsParamsV3(abi.RawPointerBounds),
		LogicalFunctionContractDigest: abi.LogicalFunctionContractDigest,
	})
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(abi, expected) {
		return fmt.Errorf("callabi: linux-x64 v3 contract is not canonical")
	}
	return nil
}

func validateRawPointerBoundsParamsV3(
	params []LinuxX64RawPointerParamV3,
	layouts []LinuxX64ParamLayoutV2,
	requiresMemDomain bool,
) error {
	if len(params) > 0 && !requiresMemDomain {
		return fmt.Errorf(
			"callabi v3: raw pointer bounds require a memory domain binding",
		)
	}
	for index, param := range params {
		if param.ParamIndex < 0 || param.ParamIndex >= len(layouts) {
			return fmt.Errorf(
				"callabi v3: raw pointer bounds parameter %d is out of range",
				param.ParamIndex,
			)
		}
		if param.ValueSlot < 0 {
			return fmt.Errorf(
				"callabi v3: raw pointer bounds value slot is negative",
			)
		}
		if index > 0 && !rawPointerParamLessV3(params[index-1], param) {
			return fmt.Errorf(
				"callabi v3: raw pointer bounds leaves are not a canonical set",
			)
		}
		layout := layouts[param.ParamIndex]
		if layout.Mode != LinuxX64ParamInputV2 ||
			param.ValueSlot >= layout.InputValueSlots {
			return fmt.Errorf(
				("callabi v3: raw pointer bounds parameter %d value slot %d " +
					"is not an input slot"),
				param.ParamIndex,
				param.ValueSlot,
			)
		}
	}
	return nil
}

func rawPointerBoundsParamsV3(
	bounds []LinuxX64RawPointerBoundsV3,
) []LinuxX64RawPointerParamV3 {
	if len(bounds) == 0 {
		return nil
	}
	params := make([]LinuxX64RawPointerParamV3, len(bounds))
	for index, binding := range bounds {
		params[index] = LinuxX64RawPointerParamV3{
			ParamIndex: binding.ParamIndex,
			ValueSlot:  binding.ValueSlot,
		}
	}
	return params
}

func requestedRawPointerBoundsV3(
	request LinuxX64CallABIRequestV3,
) ([]LinuxX64RawPointerParamV3, error) {
	if len(request.RawPointerBoundsParams) != 0 &&
		len(request.RawPointerBoundsLeaves) != 0 {
		return nil, fmt.Errorf(
			"callabi v3: raw pointer bounds use two request representations",
		)
	}
	if len(request.RawPointerBoundsLeaves) != 0 {
		return append(
			[]LinuxX64RawPointerParamV3(nil),
			request.RawPointerBoundsLeaves...,
		), nil
	}
	params := make(
		[]LinuxX64RawPointerParamV3,
		len(request.RawPointerBoundsParams),
	)
	for index, paramIndex := range request.RawPointerBoundsParams {
		params[index] = LinuxX64RawPointerParamV3{ParamIndex: paramIndex}
	}
	return params, nil
}

func rawPointerParamLessV3(
	left LinuxX64RawPointerParamV3,
	right LinuxX64RawPointerParamV3,
) bool {
	return left.ParamIndex < right.ParamIndex ||
		left.ParamIndex == right.ParamIndex && left.ValueSlot < right.ValueSlot
}

func ValidateExternalMemoryCallABIV3(external bool, effects []string) error {
	if !external {
		return nil
	}
	normalized := append([]string(nil), effects...)
	sort.Strings(normalized)
	for _, effect := range normalized {
		effect = strings.TrimSpace(effect)
		if effect == "mem" || effect == "privacy" {
			return fmt.Errorf(
				"@export function with normalized 'uses %s' is forbidden by CallABI v3",
				effect,
			)
		}
	}
	return nil
}

func callABIV3Digest(namespace string, value any) (string, error) {
	raw, err := json.Marshal(struct {
		Namespace string `json:"namespace"`
		Value     any    `json:"value"`
	}{Namespace: namespace, Value: value})
	if err != nil {
		return "", fmt.Errorf("callabi v3 digest payload: %w", err)
	}
	sum := sha256.Sum256(raw)
	return "sha256:" + hex.EncodeToString(sum[:]), nil
}

func validCallABIV3SHA256Digest(value string) bool {
	if !strings.HasPrefix(value, "sha256:") || len(value) != len("sha256:")+64 {
		return false
	}
	decoded, err := hex.DecodeString(strings.TrimPrefix(value, "sha256:"))
	return err == nil && len(decoded) == sha256.Size
}
