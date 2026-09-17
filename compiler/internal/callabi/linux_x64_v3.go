package callabi

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"reflect"
)

const LinuxX64CallABISchemaV3 = "tetra.call-abi.linux-x64.v3"

const LinuxX64MemoryBindingSlotCountV3 = 2

// This identifies the frozen section-7 rules. Digest on each derived contract
// additionally binds that function's concrete value and token layout.
const LinuxX64CallABIContractSHA256V3 = "b20981d996e1cae64c91e0fdb9a17f7aa" +
	"dcb07addae7e01eccc4990eaee9075e"

// UsesMemory must come from the function's normalized effect set. It does not
// depend on parameter types, allocation sites, or an ambient worker domain.
type LinuxX64CallABIRequestV3 struct {
	ParamLayouts     []LinuxX64ParamLayoutV2
	ParamValueSlots  int
	ResultValueSlots int
	InoutValueSlots  int
	ErrorValueSlots  int
	Throws           bool
	UsesMemory       bool
	OwnerTokens      OwnerTokenABIContractV1
}

type LinuxX64MemoryBindingSlotsV3 struct {
	DomainHandleSlot       int `json:"domain_handle_slot"`
	AllocatorAuthoritySlot int `json:"allocator_authority_slot"`
}

// LinuxX64CallABIV3 fixes the logical input order before target register/stack
// assignment: sret, optional complete memory binding, source values, then owner
// tokens. This describes slots, not authenticated runtime binding values.
type LinuxX64CallABIV3 struct {
	Schema               string                        `json:"schema"`
	ContractSHA256       string                        `json:"contract_sha256"`
	UsesMemory           bool                          `json:"uses_memory"`
	MemoryBinding        *LinuxX64MemoryBindingSlotsV3 `json:"memory_binding,omitempty"`
	SourceValueStartSlot int                           `json:"source_value_start_slot"`
	ParamLayouts         []LinuxX64ParamLayoutV2       `json:"param_layouts,omitempty"`
	SourceParamCount     int                           `json:"source_param_count"`
	ParamValueSlots      int                           `json:"param_value_slots"`
	ResultValueSlots     int                           `json:"result_value_slots"`
	InoutValueSlots      int                           `json:"inout_value_slots"`
	ErrorValueSlots      int                           `json:"error_value_slots"`
	Throws               bool                          `json:"throws"`
	OwnerTokens          OwnerTokenABIContractV1       `json:"owner_tokens"`
	ParamTokenSlots      []LinuxX64ParamTokenSlotV2    `json:"param_token_slots,omitempty"`
	PhysicalParamSlots   int                           `json:"physical_param_slots"`
	ResultSlots          []LinuxX64ReturnSlotV2        `json:"result_slots,omitempty"`
	ResultSlotCount      int                           `json:"result_slot_count"`
	StatusSlot           int                           `json:"status_slot"`
	Transport            LinuxX64ReturnTransportV2     `json:"transport"`
	RegisterReturnSlots  int                           `json:"register_return_slots"`
	SRetFrame            *LinuxX64SRetFrameV2          `json:"sret_frame,omitempty"`
	Digest               string                        `json:"digest,omitempty"`
}

func DeriveLinuxX64CallABIV3(request LinuxX64CallABIRequestV3) (LinuxX64CallABIV3, error) {
	// Reuse value/token classification, not an imported v2 object or its digest.
	// No v2 contract is an accepted input to this API.
	values, err := deriveLinuxX64CallABIV2(LinuxX64CallABIRequestV2{
		ParamLayouts:     request.ParamLayouts,
		ParamValueSlots:  request.ParamValueSlots,
		ResultValueSlots: request.ResultValueSlots,
		InoutValueSlots:  request.InoutValueSlots,
		ErrorValueSlots:  request.ErrorValueSlots,
		Throws:           request.Throws,
		OwnerTokens:      request.OwnerTokens,
	})
	if err != nil {
		return LinuxX64CallABIV3{}, fmt.Errorf("callabi: linux-x64 v3 value layout: %w", err)
	}
	abi := LinuxX64CallABIV3{
		Schema:              LinuxX64CallABISchemaV3,
		ContractSHA256:      LinuxX64CallABIContractSHA256V3,
		UsesMemory:          request.UsesMemory,
		ParamLayouts:        values.ParamLayouts,
		SourceParamCount:    values.SourceParamCount,
		ParamValueSlots:     values.ParamValueSlots,
		ResultValueSlots:    values.ResultValueSlots,
		InoutValueSlots:     values.InoutValueSlots,
		ErrorValueSlots:     values.ErrorValueSlots,
		Throws:              values.Throws,
		OwnerTokens:         values.OwnerTokens,
		ParamTokenSlots:     values.ParamTokenSlots,
		PhysicalParamSlots:  values.PhysicalParamSlots,
		ResultSlots:         values.ResultSlots,
		ResultSlotCount:     values.ResultSlotCount,
		StatusSlot:          values.StatusSlot,
		Transport:           values.Transport,
		RegisterReturnSlots: values.RegisterReturnSlots,
		SRetFrame:           values.SRetFrame,
	}
	if abi.SRetFrame != nil {
		abi.SourceValueStartSlot = 1
	}
	if request.UsesMemory {
		paramSlots, err := checkedLinuxX64BoundedSlotAddV2(
			abi.PhysicalParamSlots, LinuxX64MemoryBindingSlotCountV3,
			LinuxX64PhysicalParamSlotLimitV2, "v3 physical parameter slots",
		)
		if err != nil {
			return LinuxX64CallABIV3{}, err
		}
		if _, err := checkedLinuxX64BoundedSlotAddV2(
			paramSlots, abi.ResultSlotCount,
			LinuxX64TotalPhysicalSlotLimitV2, "v3 total physical slots",
		); err != nil {
			return LinuxX64CallABIV3{}, err
		}
		abi.MemoryBinding = &LinuxX64MemoryBindingSlotsV3{
			DomainHandleSlot:       abi.SourceValueStartSlot,
			AllocatorAuthoritySlot: abi.SourceValueStartSlot + 1,
		}
		abi.SourceValueStartSlot += LinuxX64MemoryBindingSlotCountV3
		abi.PhysicalParamSlots = paramSlots
		for i := range abi.ParamTokenSlots {
			abi.ParamTokenSlots[i].Slot += LinuxX64MemoryBindingSlotCountV3
		}
	}
	abi.Digest, err = linuxX64CallABIDigestV3(abi)
	if err != nil {
		return LinuxX64CallABIV3{}, err
	}
	return abi, nil
}

func ValidateLinuxX64CallABIV3(abi LinuxX64CallABIV3) error {
	if abi.Schema != LinuxX64CallABISchemaV3 {
		return fmt.Errorf("callabi: linux-x64 v3 schema = %q", abi.Schema)
	}
	expected, err := DeriveLinuxX64CallABIV3(LinuxX64CallABIRequestV3{
		ParamLayouts:     abi.ParamLayouts,
		ParamValueSlots:  abi.ParamValueSlots,
		ResultValueSlots: abi.ResultValueSlots,
		InoutValueSlots:  abi.InoutValueSlots,
		ErrorValueSlots:  abi.ErrorValueSlots,
		Throws:           abi.Throws,
		UsesMemory:       abi.UsesMemory,
		OwnerTokens:      abi.OwnerTokens,
	})
	if err != nil {
		return err
	}
	if abi.Digest != expected.Digest {
		return fmt.Errorf("callabi: linux-x64 v3 digest mismatch")
	}
	if !reflect.DeepEqual(abi, expected) {
		return fmt.Errorf("callabi: linux-x64 v3 contract is not canonical")
	}
	return nil
}

func linuxX64CallABIDigestV3(abi LinuxX64CallABIV3) (string, error) {
	// Include both hidden slot identities, their order, the normalized effect,
	// and all value/token transport details. The digest never hashes itself.
	abi.Digest = ""
	raw, err := json.Marshal(abi)
	if err != nil {
		return "", fmt.Errorf("callabi: linux-x64 v3 digest payload: %w", err)
	}
	sum := sha256.Sum256(raw)
	return "sha256:" + hex.EncodeToString(sum[:]), nil
}
