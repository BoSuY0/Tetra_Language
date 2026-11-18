package runtimeabi

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"

	"tetra_language/compiler/internal/surfacetextabi"
)

const (
	SurfaceTextIntrinsicCertificateSchemaV1 = "tetra.surface-text.intrinsic-certificate.v1"
	SurfaceTextIntrinsicModuleV1            = "lib.core.widgets.text_editor"
	SurfaceTextPrivateCallSymbolV1          = "__tetra_surface_text_call_v1"
	SurfaceTextResultAbortSymbolV1          = "__tetra_surface_text_result_abort_v1"
	SurfaceTextSourceTargetV1               = "linux-x64"
	SurfaceTextSourceEntryABIV1             = "sysv:rdi,esi,rdx,ecx->eax"
	SurfaceTextMemoryCallABIContractV3      = "a3528d2dd68563f9976dc4e3c297a1f" +
		"da5a92e360363bf220c5e1ba337877064"

	SurfaceTextCallHeaderBytesV1   = 384
	SurfaceTextCallAlignmentV1     = 64
	SurfaceTextOpenMaxBytesV1      = 1_004_480
	SurfaceTextCallMaxBytesV1      = 1_048_832
	SurfaceTextResultHeaderBytesV1 = 256
	SurfaceTextResultStateBytesV1  = 192
	SurfaceTextResultPayloadV1     = 512
	SurfaceTextResultMaxBytesV1    = 1_048_832
)

const (
	SurfaceTextDispositionOpenV1         = "return_new_editor_only_on_opened"
	SurfaceTextDispositionCloseV1        = "consume_editor_on_every_arm"
	SurfaceTextDispositionStateV1        = "borrow_editor_copy_redaction_safe_state"
	SurfaceTextDispositionInoutV1        = "write_back_editor_after_validated_result"
	SurfaceTextDispositionCopyUTF8V1     = "atomic_copy_to_caller_destination"
	SurfaceTextDispositionLayoutStartV1  = "write_back_editor_mint_job_only_on_scheduled"
	SurfaceTextDispositionLayoutPollV1   = "write_back_editor_return_job_only_while_pending"
	SurfaceTextDispositionLayoutCancelV1 = "write_back_editor_consume_job_every_arm"
	SurfaceTextDispositionInputV1        = "write_back_editor_consume_event_every_arm"
	SurfaceTextDispositionClipboardV1    = "write_back_editor_consume_gesture_every_arm"
)

type SurfaceTextFunctionShapeV1 struct {
	Function        string
	Registry        string
	Public          bool
	ParamNames      []string
	ParamTypes      []string
	ParamOwnership  []string
	ParamSlots      []int
	ReturnType      string
	ReturnOwnership string
	ReturnSlots     int
	Effects         []string
}

type SurfaceTextParamSpanV1 struct {
	Index        int    `json:"index"`
	Name         string `json:"name"`
	Type         string `json:"type"`
	Ownership    string `json:"ownership"`
	Base         int    `json:"base"`
	Slots        int    `json:"slots"`
	CopiedInput  bool   `json:"copied_input"`
	AtomicOutput bool   `json:"atomic_output"`
}

type SurfaceTextIntrinsicCertificateV1 struct {
	Schema                      string                   `json:"schema"`
	Target                      string                   `json:"target"`
	Module                      string                   `json:"module"`
	Function                    string                   `json:"function"`
	Registry                    string                   `json:"registry"`
	Public                      bool                     `json:"public"`
	CallKind                    uint32                   `json:"call_kind"`
	Disposition                 string                   `json:"disposition"`
	Params                      []SurfaceTextParamSpanV1 `json:"params"`
	ParamSlots                  int                      `json:"param_slots"`
	ReturnType                  string                   `json:"return_type"`
	ReturnOwnership             string                   `json:"return_ownership"`
	ReturnSlots                 int                      `json:"return_slots"`
	Effects                     []string                 `json:"effects"`
	AtomicOutputParam           int                      `json:"atomic_output_param"`
	PrivateEntry                string                   `json:"private_entry"`
	ResultAbortEntry            string                   `json:"result_abort_entry"`
	EntryABI                    string                   `json:"entry_abi"`
	PhysicalParamCount          int                      `json:"physical_param_count"`
	PhysicalReturnCount         int                      `json:"physical_return_count"`
	CallHeaderBytes             int                      `json:"call_header_bytes"`
	CallAlignment               int                      `json:"call_alignment"`
	OpenCallMaxBytes            int                      `json:"open_call_max_bytes"`
	CallMaxBytes                int                      `json:"call_max_bytes"`
	ResultHeaderBytes           int                      `json:"result_header_bytes"`
	ResultStateBytes            int                      `json:"result_state_bytes"`
	ResultPayloadOffset         int                      `json:"result_payload_offset"`
	ResultMaxBytes              int                      `json:"result_max_bytes"`
	SourceAPIDigest             string                   `json:"source_api_digest"`
	SourceABIDigest             string                   `json:"source_abi_digest"`
	TextProfileDigest           string                   `json:"text_profile_digest"`
	MemoryCallABIContract       string                   `json:"memory_call_abi_contract"`
	MemoryDomainKind            uint64                   `json:"memory_domain_kind"`
	MemoryOwnerKind             uint64                   `json:"memory_owner_kind"`
	MemoryOwnerResolver         uint32                   `json:"memory_owner_resolver"`
	MemoryBudgetBytes           uint64                   `json:"memory_budget_bytes"`
	HiddenPrivacyDescriptor     bool                     `json:"hidden_privacy_descriptor"`
	CopiedOffsetOnlyCall        bool                     `json:"copied_offset_only_call"`
	CompleteResultValidation    bool                     `json:"complete_result_validation"`
	MalformedResultCallsAbort   bool                     `json:"malformed_result_calls_abort"`
	ProviderRequiredForEmission bool                     `json:"provider_required_for_emission"`
	Digest                      string                   `json:"digest"`
}

type surfaceTextExpectedParamV1 struct {
	name      string
	typeName  string
	ownership string
	slots     int
}

type surfaceTextIntrinsicContractV1 struct {
	function     string
	registry     string
	public       bool
	kind         uint32
	params       []surfaceTextExpectedParamV1
	returnType   string
	returnSlots  int
	effects      []string
	disposition  string
	copiedInputs []int
	atomicOutput int
}

const surfaceTextTypePrefixV1 = "lib.core.widgets.text_editor."

var surfaceTextMemoryEffectsV1 = []string{"alloc", "islands", "mem", "privacy"}
var surfaceTextCapabilityEffectsV1 = []string{
	"alloc", "capability", "io", "islands", "mem", "privacy",
}

func surfaceTextParamV1(name, typeName, ownership string, slots int) surfaceTextExpectedParamV1 {
	return surfaceTextExpectedParamV1{name, typeName, ownership, slots}
}

var surfaceTextIntrinsicContractsV1 = []surfaceTextIntrinsicContractV1{
	{"open", "core.surface_text_open_v1", true, 1, []surfaceTextExpectedParamV1{
		surfaceTextParamV1("window", "lib.core.surface.Surface", "borrow", 3),
		surfaceTextParamV1("initial_utf8", "[]u8", "borrow", 2),
		surfaceTextParamV1("config", surfaceTextTypePrefixV1+"TextEditorConfig", "", 6),
		surfaceTextParamV1("accessibility_name", "str", "borrow", 2),
	}, surfaceTextTypePrefixV1 + "TextOpenResult", 19, surfaceTextMemoryEffectsV1,
		SurfaceTextDispositionOpenV1, []int{1, 3}, -1},
	{"close", "core.surface_text_close_v1", true, 2, []surfaceTextExpectedParamV1{
		surfaceTextParamV1("editor", "text.editor", "consume", 1),
	}, surfaceTextTypePrefixV1 + "TextCloseResult", 3, surfaceTextCapabilityEffectsV1,
		SurfaceTextDispositionCloseV1, nil, -1},
	{"state", "core.surface_text_state_v1", true, 3, []surfaceTextExpectedParamV1{
		surfaceTextParamV1("editor", "text.editor", "borrow", 1),
	}, surfaceTextTypePrefixV1 + "TextStateResult", 18, []string{"privacy"},
		SurfaceTextDispositionStateV1, nil, -1},
	{"set_focus", "core.surface_text_focus_v1", true, 4, []surfaceTextExpectedParamV1{
		surfaceTextParamV1("editor", "text.editor", "inout", 1),
		surfaceTextParamV1("focused", "bool", "", 1),
	}, surfaceTextTypePrefixV1 + "TextMutationResult", 18, surfaceTextCapabilityEffectsV1,
		SurfaceTextDispositionInoutV1, nil, -1},
	{"set_selection", "core.surface_text_selection_v1", true, 5, []surfaceTextExpectedParamV1{
		surfaceTextParamV1("editor", "text.editor", "inout", 1),
		surfaceTextParamV1("selection", surfaceTextTypePrefixV1+"TextSelection", "", 7),
	}, surfaceTextTypePrefixV1 + "TextMutationResult", 18, surfaceTextMemoryEffectsV1,
		SurfaceTextDispositionInoutV1, nil, -1},
	{"move", "core.surface_text_move_v1", true, 6, []surfaceTextExpectedParamV1{
		surfaceTextParamV1("editor", "text.editor", "inout", 1),
		surfaceTextParamV1("motion", surfaceTextTypePrefixV1+"TextMotion", "", 1),
		surfaceTextParamV1("extend", "bool", "", 1),
	}, surfaceTextTypePrefixV1 + "TextMutationResult", 18, surfaceTextMemoryEffectsV1,
		SurfaceTextDispositionInoutV1, nil, -1},
	{"insert", "core.surface_text_mutate_v1#INSERT", true, 7, []surfaceTextExpectedParamV1{
		surfaceTextParamV1("editor", "text.editor", "inout", 1),
		surfaceTextParamV1("utf8", "[]u8", "borrow", 2),
	}, surfaceTextTypePrefixV1 + "TextMutationResult", 18, surfaceTextMemoryEffectsV1,
		SurfaceTextDispositionInoutV1, []int{1}, -1},
	{"replace", "core.surface_text_mutate_v1#REPLACE", true, 8, []surfaceTextExpectedParamV1{
		surfaceTextParamV1("editor", "text.editor", "inout", 1),
		surfaceTextParamV1("selection", surfaceTextTypePrefixV1+"TextSelection", "", 7),
		surfaceTextParamV1("utf8", "[]u8", "borrow", 2),
	}, surfaceTextTypePrefixV1 + "TextMutationResult", 18, surfaceTextMemoryEffectsV1,
		SurfaceTextDispositionInoutV1, []int{2}, -1},
	{
		"delete_backward", "core.surface_text_mutate_v1#DELETE_BACKWARD", true, 9,
		[]surfaceTextExpectedParamV1{
			surfaceTextParamV1("editor", "text.editor", "inout", 1),
		}, surfaceTextTypePrefixV1 + "TextMutationResult", 18, surfaceTextMemoryEffectsV1,
		SurfaceTextDispositionInoutV1, nil, -1,
	},
	{
		"delete_forward", "core.surface_text_mutate_v1#DELETE_FORWARD", true, 10,
		[]surfaceTextExpectedParamV1{
			surfaceTextParamV1("editor", "text.editor", "inout", 1),
		}, surfaceTextTypePrefixV1 + "TextMutationResult", 18, surfaceTextMemoryEffectsV1,
		SurfaceTextDispositionInoutV1, nil, -1,
	},
	{"undo", "core.surface_text_mutate_v1#UNDO", true, 11, []surfaceTextExpectedParamV1{
		surfaceTextParamV1("editor", "text.editor", "inout", 1),
	}, surfaceTextTypePrefixV1 + "TextMutationResult", 18, surfaceTextMemoryEffectsV1,
		SurfaceTextDispositionInoutV1, nil, -1},
	{"redo", "core.surface_text_mutate_v1#REDO", true, 12, []surfaceTextExpectedParamV1{
		surfaceTextParamV1("editor", "text.editor", "inout", 1),
	}, surfaceTextTypePrefixV1 + "TextMutationResult", 18, surfaceTextMemoryEffectsV1,
		SurfaceTextDispositionInoutV1, nil, -1},
	{"copy_utf8", "core.surface_text_copy_utf8_v1", true, 13, []surfaceTextExpectedParamV1{
		surfaceTextParamV1("editor", "text.editor", "borrow", 1),
		surfaceTextParamV1("selection", surfaceTextTypePrefixV1+"TextSelection", "", 7),
		surfaceTextParamV1("out", "[]u8", "inout", 2),
	}, surfaceTextTypePrefixV1 + "TextReadResult", 3, surfaceTextMemoryEffectsV1,
		SurfaceTextDispositionCopyUTF8V1, nil, 2},
	{"layout_start", "core.surface_text_layout_start_v1", true, 14, []surfaceTextExpectedParamV1{
		surfaceTextParamV1("editor", "text.editor", "inout", 1),
		surfaceTextParamV1("spec", surfaceTextTypePrefixV1+"TextLayoutSpec", "", 10),
	}, surfaceTextTypePrefixV1 + "TextLayoutStartResult", 3, surfaceTextMemoryEffectsV1,
		SurfaceTextDispositionLayoutStartV1, nil, -1},
	{"layout_poll", "core.surface_text_layout_poll_v1", true, 15, []surfaceTextExpectedParamV1{
		surfaceTextParamV1("editor", "text.editor", "inout", 1),
		surfaceTextParamV1("job", "text.layout_job", "consume", 1),
	}, surfaceTextTypePrefixV1 + "TextLayoutPollResult", 9, surfaceTextMemoryEffectsV1,
		SurfaceTextDispositionLayoutPollV1, nil, -1},
	{"layout_cancel", "core.surface_text_layout_cancel_v1", true, 16, []surfaceTextExpectedParamV1{
		surfaceTextParamV1("editor", "text.editor", "inout", 1),
		surfaceTextParamV1("job", "text.layout_job", "consume", 1),
	}, surfaceTextTypePrefixV1 + "TextMutationResult", 18, surfaceTextMemoryEffectsV1,
		SurfaceTextDispositionLayoutCancelV1, nil, -1},
	{"apply_input", "core.surface_text_input_apply_v1", false, 17, []surfaceTextExpectedParamV1{
		surfaceTextParamV1("editor", "text.editor", "inout", 1),
		surfaceTextParamV1("event", "text.input_event", "consume", 1),
	}, surfaceTextTypePrefixV1 + "TextInputResult", 18, surfaceTextCapabilityEffectsV1,
		SurfaceTextDispositionInputV1, nil, -1},
	{"clipboard_copy", "core.surface_text_clipboard_v1#COPY", true, 18, []surfaceTextExpectedParamV1{
		surfaceTextParamV1("editor", "text.editor", "inout", 1),
		surfaceTextParamV1("gesture", "surface.user_gesture", "consume", 1),
	}, surfaceTextTypePrefixV1 + "TextMutationResult", 18, surfaceTextCapabilityEffectsV1,
		SurfaceTextDispositionClipboardV1, nil, -1},
	{"clipboard_cut", "core.surface_text_clipboard_v1#CUT", true, 19, []surfaceTextExpectedParamV1{
		surfaceTextParamV1("editor", "text.editor", "inout", 1),
		surfaceTextParamV1("gesture", "surface.user_gesture", "consume", 1),
	}, surfaceTextTypePrefixV1 + "TextMutationResult", 18, surfaceTextCapabilityEffectsV1,
		SurfaceTextDispositionClipboardV1, nil, -1},
	{"clipboard_paste", "core.surface_text_clipboard_v1#PASTE", true, 20, []surfaceTextExpectedParamV1{
		surfaceTextParamV1("editor", "text.editor", "inout", 1),
		surfaceTextParamV1("gesture", "surface.user_gesture", "consume", 1),
	}, surfaceTextTypePrefixV1 + "TextMutationResult", 18, surfaceTextCapabilityEffectsV1,
		SurfaceTextDispositionClipboardV1, nil, -1},
}

func BindSurfaceTextIntrinsicCertificateV1(
	shape SurfaceTextFunctionShapeV1,
) (*SurfaceTextIntrinsicCertificateV1, error) {
	contract, ok := surfaceTextIntrinsicContractForFunctionV1(shape.Function)
	if !ok {
		return nil, fmt.Errorf(
			"Surface Text function %q is not in the closed intrinsic table",
			shape.Function,
		)
	}
	if err := validateSurfaceTextFunctionShapeV1(shape, contract); err != nil {
		return nil, err
	}
	copied := make(map[int]bool, len(contract.copiedInputs))
	for _, index := range contract.copiedInputs {
		copied[index] = true
	}
	spans := make([]SurfaceTextParamSpanV1, len(contract.params))
	base := 0
	for index, param := range contract.params {
		spans[index] = SurfaceTextParamSpanV1{
			Index:        index,
			Name:         param.name,
			Type:         param.typeName,
			Ownership:    param.ownership,
			Base:         base,
			Slots:        param.slots,
			CopiedInput:  copied[index],
			AtomicOutput: index == contract.atomicOutput,
		}
		base += param.slots
	}
	certificate := SurfaceTextIntrinsicCertificateV1{
		Schema:                      SurfaceTextIntrinsicCertificateSchemaV1,
		Target:                      SurfaceTextSourceTargetV1,
		Module:                      SurfaceTextIntrinsicModuleV1,
		Function:                    shape.Function,
		Registry:                    contract.registry,
		Public:                      contract.public,
		CallKind:                    contract.kind,
		Disposition:                 contract.disposition,
		Params:                      spans,
		ParamSlots:                  base,
		ReturnType:                  contract.returnType,
		ReturnOwnership:             "",
		ReturnSlots:                 contract.returnSlots,
		Effects:                     append([]string(nil), contract.effects...),
		AtomicOutputParam:           contract.atomicOutput,
		PrivateEntry:                SurfaceTextPrivateCallSymbolV1,
		ResultAbortEntry:            SurfaceTextResultAbortSymbolV1,
		EntryABI:                    SurfaceTextSourceEntryABIV1,
		PhysicalParamCount:          4,
		PhysicalReturnCount:         1,
		CallHeaderBytes:             SurfaceTextCallHeaderBytesV1,
		CallAlignment:               SurfaceTextCallAlignmentV1,
		OpenCallMaxBytes:            SurfaceTextOpenMaxBytesV1,
		CallMaxBytes:                SurfaceTextCallMaxBytesV1,
		ResultHeaderBytes:           SurfaceTextResultHeaderBytesV1,
		ResultStateBytes:            SurfaceTextResultStateBytesV1,
		ResultPayloadOffset:         SurfaceTextResultPayloadV1,
		ResultMaxBytes:              SurfaceTextResultMaxBytesV1,
		SourceAPIDigest:             surfacetextabi.TextSourceAPISHA256,
		SourceABIDigest:             surfacetextabi.TextSourceABISHA256,
		TextProfileDigest:           surfacetextabi.TextPreimageSHA256,
		MemoryCallABIContract:       SurfaceTextMemoryCallABIContractV3,
		MemoryDomainKind:            uint64(MemoryDomainSurfaceTextV2),
		MemoryOwnerKind:             uint64(MemoryDomainOwnerSurfaceTextV2),
		MemoryOwnerResolver:         uint32(MemoryTypedOwnerResolverSurfaceTextV2),
		MemoryBudgetBytes:           MemoryDomainBudgetSurfaceTextV2,
		HiddenPrivacyDescriptor:     true,
		CopiedOffsetOnlyCall:        true,
		CompleteResultValidation:    true,
		MalformedResultCallsAbort:   true,
		ProviderRequiredForEmission: true,
	}
	digest, err := surfaceTextIntrinsicCertificateDigestV1(certificate)
	if err != nil {
		return nil, err
	}
	certificate.Digest = digest
	return &certificate, nil
}

func ValidateSurfaceTextIntrinsicCertificateV1(
	certificate SurfaceTextIntrinsicCertificateV1,
) error {
	shape := SurfaceTextFunctionShapeV1{
		Function:        certificate.Function,
		Registry:        certificate.Registry,
		Public:          certificate.Public,
		ParamNames:      make([]string, len(certificate.Params)),
		ParamTypes:      make([]string, len(certificate.Params)),
		ParamOwnership:  make([]string, len(certificate.Params)),
		ParamSlots:      make([]int, len(certificate.Params)),
		ReturnType:      certificate.ReturnType,
		ReturnOwnership: certificate.ReturnOwnership,
		ReturnSlots:     certificate.ReturnSlots,
		Effects:         append([]string(nil), certificate.Effects...),
	}
	for index, span := range certificate.Params {
		shape.ParamNames[index] = span.Name
		shape.ParamTypes[index] = span.Type
		shape.ParamOwnership[index] = span.Ownership
		shape.ParamSlots[index] = span.Slots
	}
	expected, err := BindSurfaceTextIntrinsicCertificateV1(shape)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(certificate, *expected) {
		return fmt.Errorf(
			"Surface Text certificate %q does not match the closed lowering contract",
			certificate.Function,
		)
	}
	return nil
}

func ValidateSurfaceTextIntrinsicCertificateForShapeV1(
	certificate SurfaceTextIntrinsicCertificateV1,
	shape SurfaceTextFunctionShapeV1,
) error {
	if err := ValidateSurfaceTextIntrinsicCertificateV1(certificate); err != nil {
		return err
	}
	expected, err := BindSurfaceTextIntrinsicCertificateV1(shape)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(certificate, *expected) {
		return fmt.Errorf("Surface Text certificate does not match function %q", shape.Function)
	}
	return nil
}

func CloneSurfaceTextIntrinsicCertificateV1(
	certificate *SurfaceTextIntrinsicCertificateV1,
) *SurfaceTextIntrinsicCertificateV1 {
	if certificate == nil {
		return nil
	}
	out := *certificate
	out.Params = append([]SurfaceTextParamSpanV1(nil), certificate.Params...)
	out.Effects = append([]string(nil), certificate.Effects...)
	return &out
}

func SurfaceTextIntrinsicFunctionNamesV1() []string {
	names := make([]string, len(surfaceTextIntrinsicContractsV1))
	for index, contract := range surfaceTextIntrinsicContractsV1 {
		names[index] = SurfaceTextIntrinsicModuleV1 + "." + contract.function
	}
	return names
}

func IsSurfaceTextIntrinsicFunctionV1(function string) bool {
	_, ok := surfaceTextIntrinsicContractForFunctionV1(function)
	return ok
}

func surfaceTextIntrinsicContractForFunctionV1(
	function string,
) (surfaceTextIntrinsicContractV1, bool) {
	// Compare the name in two parts. Joining the module and the function name
	// would allocate a string per table entry on every verified instruction.
	name, ok := strings.CutPrefix(function, SurfaceTextIntrinsicModuleV1+".")
	if !ok {
		return surfaceTextIntrinsicContractV1{}, false
	}
	for _, contract := range surfaceTextIntrinsicContractsV1 {
		if name == contract.function {
			return contract, true
		}
	}
	return surfaceTextIntrinsicContractV1{}, false
}

func validateSurfaceTextFunctionShapeV1(
	shape SurfaceTextFunctionShapeV1,
	contract surfaceTextIntrinsicContractV1,
) error {
	if shape.Registry != contract.registry || shape.Public != contract.public ||
		shape.ReturnType != contract.returnType || shape.ReturnOwnership != "" ||
		shape.ReturnSlots != contract.returnSlots ||
		!reflect.DeepEqual(shape.Effects, contract.effects) ||
		len(shape.ParamNames) != len(contract.params) ||
		len(shape.ParamTypes) != len(contract.params) ||
		len(shape.ParamOwnership) != len(contract.params) ||
		len(shape.ParamSlots) != len(contract.params) {
		return fmt.Errorf("Surface Text function %q does not match its closed signature", shape.Function)
	}
	for index, param := range contract.params {
		if shape.ParamNames[index] != param.name || shape.ParamTypes[index] != param.typeName ||
			shape.ParamOwnership[index] != param.ownership || shape.ParamSlots[index] != param.slots {
			return fmt.Errorf(
				"Surface Text function %q parameter %d does not match its closed signature",
				shape.Function,
				index,
			)
		}
	}
	return nil
}

func surfaceTextIntrinsicCertificateDigestV1(
	certificate SurfaceTextIntrinsicCertificateV1,
) (string, error) {
	certificate.Digest = ""
	encoded, err := json.Marshal(certificate)
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256(encoded)
	return "sha256:" + hex.EncodeToString(digest[:]), nil
}
