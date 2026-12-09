package callabi

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"reflect"
	"sort"
	"strings"
)

const LinuxX64CallABISchemaV2 = "tetra.call-abi.linux-x64.v2"

const (
	LinuxX64RegisterReturnSlotLimitV2 = 10
	LinuxX64SRetFrameAlignmentV2      = 16
	LinuxX64SlotBytesV2               = 8
	LinuxX64NoStatusSlotV2            = -1
	LinuxX64SourceParamLimitV2        = 4 * 1024
	LinuxX64ParamValueSlotLimitV2     = 64 * 1024
	LinuxX64ResultValueSlotLimitV2    = 64 * 1024
	LinuxX64InoutValueSlotLimitV2     = 64 * 1024
	LinuxX64ErrorValueSlotLimitV2     = 64 * 1024
	LinuxX64PhysicalParamSlotLimitV2  = 64 * 1024
	LinuxX64PhysicalResultSlotLimitV2 = 64 * 1024
	LinuxX64TotalPhysicalSlotLimitV2  = 64 * 1024
)

type LinuxX64ParamModeV2 string

const (
	LinuxX64ParamInputV2 LinuxX64ParamModeV2 = "input"
	LinuxX64ParamInoutV2 LinuxX64ParamModeV2 = "inout"
)

type LinuxX64ParamLayoutV2 struct {
	Mode            LinuxX64ParamModeV2 `json:"mode"`
	InputValueSlots int                 `json:"input_value_slots"`
	InoutValueSlots int                 `json:"inout_value_slots"`
}

type LinuxX64ReturnTransportV2 string

const (
	LinuxX64ReturnRegistersV2 LinuxX64ReturnTransportV2 = "registers"
	LinuxX64ReturnSRetFrameV2 LinuxX64ReturnTransportV2 = "sret_frame"
)

type LinuxX64ReturnSlotKindV2 string

const (
	LinuxX64SlotResultValueV2 LinuxX64ReturnSlotKindV2 = "result_value"
	LinuxX64SlotResultTokenV2 LinuxX64ReturnSlotKindV2 = "result_token"
	LinuxX64SlotInoutValueV2  LinuxX64ReturnSlotKindV2 = "inout_value"
	LinuxX64SlotInoutTokenV2  LinuxX64ReturnSlotKindV2 = "inout_token"
	LinuxX64SlotErrorValueV2  LinuxX64ReturnSlotKindV2 = "error_value"
	LinuxX64SlotErrorTokenV2  LinuxX64ReturnSlotKindV2 = "error_token"
	LinuxX64SlotStatusV2      LinuxX64ReturnSlotKindV2 = "status"
)

type LinuxX64CallABIRequestV2 struct {
	ParamLayouts     []LinuxX64ParamLayoutV2
	ParamValueSlots  int
	ResultValueSlots int
	InoutValueSlots  int
	ErrorValueSlots  int
	Throws           bool
	OwnerTokens      OwnerTokenABIContractV1
}

type LinuxX64ParamTokenSlotV2 struct {
	Slot int              `json:"slot"`
	Lane OwnerTokenLaneV1 `json:"lane"`
}

type LinuxX64ReturnSlotV2 struct {
	Slot  int                      `json:"slot"`
	Kind  LinuxX64ReturnSlotKindV2 `json:"kind"`
	Token *OwnerTokenLaneV1        `json:"token,omitempty"`
}

type LinuxX64SRetFrameV2 struct {
	HiddenParamSlot int `json:"hidden_param_slot"`
	Alignment       int `json:"alignment"`
	PayloadBytes    int `json:"payload_bytes"`
	FrameBytes      int `json:"frame_bytes"`
}

type LinuxX64CallABIV2 struct {
	Schema              string                     `json:"schema"`
	ParamLayouts        []LinuxX64ParamLayoutV2    `json:"param_layouts,omitempty"`
	SourceParamCount    int                        `json:"source_param_count"`
	ParamValueSlots     int                        `json:"param_value_slots"`
	ResultValueSlots    int                        `json:"result_value_slots"`
	InoutValueSlots     int                        `json:"inout_value_slots"`
	ErrorValueSlots     int                        `json:"error_value_slots"`
	Throws              bool                       `json:"throws"`
	OwnerTokens         OwnerTokenABIContractV1    `json:"owner_tokens"`
	ParamTokenSlots     []LinuxX64ParamTokenSlotV2 `json:"param_token_slots,omitempty"`
	PhysicalParamSlots  int                        `json:"physical_param_slots"`
	ResultSlots         []LinuxX64ReturnSlotV2     `json:"result_slots,omitempty"`
	ResultSlotCount     int                        `json:"result_slot_count"`
	StatusSlot          int                        `json:"status_slot"`
	Transport           LinuxX64ReturnTransportV2  `json:"transport"`
	RegisterReturnSlots int                        `json:"register_return_slots"`
	SRetFrame           *LinuxX64SRetFrameV2       `json:"sret_frame,omitempty"`
	Digest              string                     `json:"digest"`
}

type linuxX64CallABIDigestPayloadV2 struct {
	Schema              string                     `json:"schema"`
	ParamLayouts        []LinuxX64ParamLayoutV2    `json:"param_layouts,omitempty"`
	SourceParamCount    int                        `json:"source_param_count"`
	ParamValueSlots     int                        `json:"param_value_slots"`
	ResultValueSlots    int                        `json:"result_value_slots"`
	InoutValueSlots     int                        `json:"inout_value_slots"`
	ErrorValueSlots     int                        `json:"error_value_slots"`
	Throws              bool                       `json:"throws"`
	OwnerTokens         OwnerTokenABIContractV1    `json:"owner_tokens"`
	ParamTokenSlots     []LinuxX64ParamTokenSlotV2 `json:"param_token_slots,omitempty"`
	PhysicalParamSlots  int                        `json:"physical_param_slots"`
	ResultSlots         []LinuxX64ReturnSlotV2     `json:"result_slots,omitempty"`
	ResultSlotCount     int                        `json:"result_slot_count"`
	StatusSlot          int                        `json:"status_slot"`
	Transport           LinuxX64ReturnTransportV2  `json:"transport"`
	RegisterReturnSlots int                        `json:"register_return_slots"`
	SRetFrame           *LinuxX64SRetFrameV2       `json:"sret_frame,omitempty"`
}

func DeriveLinuxX64CallABIV2(
	request LinuxX64CallABIRequestV2,
) (LinuxX64CallABIV2, error) {
	return deriveLinuxX64CallABIV2(request)
}

func ValidateLinuxX64CallABIV2(abi LinuxX64CallABIV2) error {
	if abi.Schema != LinuxX64CallABISchemaV2 {
		return fmt.Errorf("callabi: linux-x64 v2 schema = %q", abi.Schema)
	}
	expected, err := deriveLinuxX64CallABIV2(LinuxX64CallABIRequestV2{
		ParamLayouts:     cloneLinuxX64ParamLayoutsV2(abi.ParamLayouts),
		ParamValueSlots:  abi.ParamValueSlots,
		ResultValueSlots: abi.ResultValueSlots,
		InoutValueSlots:  abi.InoutValueSlots,
		ErrorValueSlots:  abi.ErrorValueSlots,
		Throws:           abi.Throws,
		OwnerTokens:      abi.OwnerTokens,
	})
	if err != nil {
		return err
	}
	if abi.Digest != expected.Digest {
		return fmt.Errorf("callabi: linux-x64 v2 digest mismatch")
	}
	if !reflect.DeepEqual(abi, expected) {
		return fmt.Errorf("callabi: linux-x64 v2 contract is not canonical")
	}
	return nil
}

func deriveLinuxX64CallABIV2(
	request LinuxX64CallABIRequestV2,
) (LinuxX64CallABIV2, error) {
	if err := validateLinuxX64CallABIRequestV2(request); err != nil {
		return LinuxX64CallABIV2{}, err
	}
	abi := LinuxX64CallABIV2{
		Schema:           LinuxX64CallABISchemaV2,
		ParamLayouts:     cloneLinuxX64ParamLayoutsV2(request.ParamLayouts),
		SourceParamCount: len(request.ParamLayouts),
		ParamValueSlots:  request.ParamValueSlots,
		ResultValueSlots: request.ResultValueSlots,
		InoutValueSlots:  request.InoutValueSlots,
		ErrorValueSlots:  request.ErrorValueSlots,
		Throws:           request.Throws,
		OwnerTokens:      cloneOwnerTokenContractV1(request.OwnerTokens),
		StatusSlot:       LinuxX64NoStatusSlotV2,
	}

	resultTokenLanes := ownerTokenLanesAtSiteV1(
		abi.OwnerTokens.Lanes,
		OwnerTokenLaneSiteResultV1,
	)
	inoutTokenLanes := ownerTokenLanesAtSiteV1(
		abi.OwnerTokens.Lanes,
		OwnerTokenLaneSiteInoutV1,
	)
	errorTokenLanes := ownerTokenLanesAtSiteV1(
		abi.OwnerTokens.Lanes,
		OwnerTokenLaneSiteErrorV1,
	)
	paramTokenLanes := ownerTokenInputLanesV1(abi.OwnerTokens.Lanes)
	total, err := linuxX64ResultSlotCountV2(
		request,
		len(resultTokenLanes),
		len(inoutTokenLanes),
		len(errorTokenLanes),
	)
	if err != nil {
		return LinuxX64CallABIV2{}, err
	}
	if err := validateLinuxX64DerivedSlotBoundsV2(
		request.ParamValueSlots,
		len(paramTokenLanes),
		total,
	); err != nil {
		return LinuxX64CallABIV2{}, err
	}
	if total > LinuxX64RegisterReturnSlotLimitV2 {
		if _, err := linuxX64SRetFrameV2(total); err != nil {
			return LinuxX64CallABIV2{}, err
		}
	}
	if total > 0 {
		abi.ResultSlots = make([]LinuxX64ReturnSlotV2, 0, total)
	}
	abi.ResultSlots = appendLinuxX64ValueSlotsV2(
		abi.ResultSlots,
		LinuxX64SlotResultValueV2,
		request.ResultValueSlots,
	)
	abi.ResultSlots = appendLinuxX64TokenSlotsV2(
		abi.ResultSlots,
		LinuxX64SlotResultTokenV2,
		resultTokenLanes,
	)
	abi.ResultSlots = appendLinuxX64ValueSlotsV2(
		abi.ResultSlots,
		LinuxX64SlotInoutValueV2,
		request.InoutValueSlots,
	)
	abi.ResultSlots = appendLinuxX64TokenSlotsV2(
		abi.ResultSlots,
		LinuxX64SlotInoutTokenV2,
		inoutTokenLanes,
	)
	if request.Throws {
		abi.ResultSlots = appendLinuxX64ValueSlotsV2(
			abi.ResultSlots,
			LinuxX64SlotErrorValueV2,
			request.ErrorValueSlots,
		)
		abi.ResultSlots = appendLinuxX64TokenSlotsV2(
			abi.ResultSlots,
			LinuxX64SlotErrorTokenV2,
			errorTokenLanes,
		)
		abi.StatusSlot = len(abi.ResultSlots)
		abi.ResultSlots = append(abi.ResultSlots, LinuxX64ReturnSlotV2{
			Slot: abi.StatusSlot,
			Kind: LinuxX64SlotStatusV2,
		})
	}
	abi.ResultSlotCount = len(abi.ResultSlots)
	if abi.ResultSlotCount != total {
		return LinuxX64CallABIV2{}, fmt.Errorf(
			"callabi: linux-x64 v2 internal result slot mismatch",
		)
	}
	if err := deriveLinuxX64TransportV2(&abi); err != nil {
		return LinuxX64CallABIV2{}, err
	}
	abi.Digest, err = linuxX64CallABIDigestV2(abi)
	if err != nil {
		return LinuxX64CallABIV2{}, err
	}
	return abi, nil
}

func validateLinuxX64CallABIRequestV2(request LinuxX64CallABIRequestV2) error {
	counts := []struct {
		name  string
		value int
		limit int
	}{
		{"param value slots", request.ParamValueSlots, LinuxX64ParamValueSlotLimitV2},
		{"result value slots", request.ResultValueSlots, LinuxX64ResultValueSlotLimitV2},
		{"inout value slots", request.InoutValueSlots, LinuxX64InoutValueSlotLimitV2},
		{"error value slots", request.ErrorValueSlots, LinuxX64ErrorValueSlotLimitV2},
	}
	for _, count := range counts {
		if count.value < 0 {
			return fmt.Errorf(
				"callabi: linux-x64 v2 slot counts must be non-negative",
			)
		}
		if count.value > count.limit {
			return fmt.Errorf(
				"callabi: linux-x64 v2 %s %d exceeds hard limit %d",
				count.name,
				count.value,
				count.limit,
			)
		}
	}
	if err := validateLinuxX64ParamLayoutsV2(request); err != nil {
		return err
	}
	if err := ValidateOwnerTokenABIContractV1(request.OwnerTokens); err != nil {
		return err
	}
	if err := validateLinuxX64OwnerTokenSitesV2(request); err != nil {
		return err
	}
	if request.Throws {
		return nil
	}
	if request.ErrorValueSlots != 0 || ownerTokenContractHasSiteV1(
		request.OwnerTokens,
		OwnerTokenLaneSiteErrorV1,
	) {
		return fmt.Errorf(
			"callabi: linux-x64 v2 nonthrow contract has error output",
		)
	}
	return nil
}

func validateLinuxX64ParamLayoutsV2(request LinuxX64CallABIRequestV2) error {
	if len(request.ParamLayouts) > LinuxX64SourceParamLimitV2 {
		return fmt.Errorf(
			"callabi: linux-x64 v2 source param count %d exceeds hard limit %d",
			len(request.ParamLayouts),
			LinuxX64SourceParamLimitV2,
		)
	}
	inputTotal := 0
	inoutTotal := 0
	for index, layout := range request.ParamLayouts {
		switch layout.Mode {
		case LinuxX64ParamInputV2, LinuxX64ParamInoutV2:
		default:
			return fmt.Errorf(
				"callabi: linux-x64 v2 param %d has unsupported mode %q",
				index,
				layout.Mode,
			)
		}
		if layout.InputValueSlots < 0 || layout.InoutValueSlots < 0 {
			return fmt.Errorf(
				"callabi: linux-x64 v2 param %d slot counts must be non-negative",
				index,
			)
		}
		if layout.Mode == LinuxX64ParamInputV2 && layout.InoutValueSlots != 0 {
			return fmt.Errorf(
				"callabi: linux-x64 v2 input param %d has inout value slots",
				index,
			)
		}
		var err error
		inputTotal, err = checkedLinuxX64BoundedSlotAddV2(
			inputTotal,
			layout.InputValueSlots,
			LinuxX64ParamValueSlotLimitV2,
			"param value slots",
		)
		if err != nil {
			return err
		}
		inoutTotal, err = checkedLinuxX64BoundedSlotAddV2(
			inoutTotal,
			layout.InoutValueSlots,
			LinuxX64InoutValueSlotLimitV2,
			"inout value slots",
		)
		if err != nil {
			return err
		}
	}
	if inputTotal != request.ParamValueSlots {
		return fmt.Errorf(
			"callabi: linux-x64 v2 param layouts flatten to %d input slots, want %d",
			inputTotal,
			request.ParamValueSlots,
		)
	}
	if inoutTotal != request.InoutValueSlots {
		return fmt.Errorf(
			"callabi: linux-x64 v2 param layouts flatten to %d inout slots, want %d",
			inoutTotal,
			request.InoutValueSlots,
		)
	}
	return nil
}

func validateLinuxX64OwnerTokenSitesV2(request LinuxX64CallABIRequestV2) error {
	for _, lane := range request.OwnerTokens.Lanes {
		var expected LinuxX64ParamModeV2
		switch lane.Site {
		case OwnerTokenLaneSiteParamV1:
			expected = LinuxX64ParamInputV2
		case OwnerTokenLaneSiteInoutV1:
			expected = LinuxX64ParamInoutV2
		default:
			continue
		}
		if lane.ParamIndex >= len(request.ParamLayouts) {
			return fmt.Errorf(
				"callabi: linux-x64 v2 owner token param index %d exceeds source param count %d",
				lane.ParamIndex,
				len(request.ParamLayouts),
			)
		}
		mode := request.ParamLayouts[lane.ParamIndex].Mode
		if mode != expected {
			return fmt.Errorf(
				"callabi: linux-x64 v2 owner token site %q requires param mode %q, got %q at index %d",
				lane.Site,
				expected,
				mode,
				lane.ParamIndex,
			)
		}
	}
	return nil
}

func linuxX64ResultSlotCountV2(
	request LinuxX64CallABIRequestV2,
	resultTokens int,
	inoutTokens int,
	errorTokens int,
) (int, error) {
	counts := []int{
		request.ResultValueSlots,
		resultTokens,
		request.InoutValueSlots,
		inoutTokens,
	}
	if request.Throws {
		counts = append(counts, request.ErrorValueSlots, errorTokens, 1)
	}
	total := 0
	for _, count := range counts {
		if count > math.MaxInt-total {
			return 0, fmt.Errorf("callabi: linux-x64 v2 result slot overflow")
		}
		total += count
	}
	if total > LinuxX64PhysicalResultSlotLimitV2 {
		return 0, fmt.Errorf(
			"callabi: linux-x64 v2 physical result slots %d exceeds hard limit %d",
			total,
			LinuxX64PhysicalResultSlotLimitV2,
		)
	}
	return total, nil
}

func validateLinuxX64DerivedSlotBoundsV2(
	paramValueSlots int,
	paramTokenSlots int,
	resultSlots int,
) error {
	hiddenSlots := 0
	if resultSlots > LinuxX64RegisterReturnSlotLimitV2 {
		hiddenSlots = 1
	}
	physicalParams, err := checkedLinuxX64BoundedSlotAddV2(
		paramValueSlots,
		paramTokenSlots,
		LinuxX64PhysicalParamSlotLimitV2,
		"physical parameter slots",
	)
	if err != nil {
		return err
	}
	physicalParams, err = checkedLinuxX64BoundedSlotAddV2(
		physicalParams,
		hiddenSlots,
		LinuxX64PhysicalParamSlotLimitV2,
		"physical parameter slots",
	)
	if err != nil {
		return err
	}
	_, err = checkedLinuxX64BoundedSlotAddV2(
		physicalParams,
		resultSlots,
		LinuxX64TotalPhysicalSlotLimitV2,
		"total physical slots",
	)
	return err
}

func deriveLinuxX64TransportV2(abi *LinuxX64CallABIV2) error {
	paramTokenLanes := ownerTokenInputLanesV1(abi.OwnerTokens.Lanes)
	hiddenSlots := 0
	if abi.ResultSlotCount <= LinuxX64RegisterReturnSlotLimitV2 {
		abi.Transport = LinuxX64ReturnRegistersV2
		abi.RegisterReturnSlots = abi.ResultSlotCount
	} else {
		abi.Transport = LinuxX64ReturnSRetFrameV2
		hiddenSlots = 1
		frame, err := linuxX64SRetFrameV2(abi.ResultSlotCount)
		if err != nil {
			return err
		}
		abi.SRetFrame = &frame
	}
	paramSlots, err := checkedLinuxX64BoundedSlotAddV2(
		abi.ParamValueSlots,
		len(paramTokenLanes),
		LinuxX64PhysicalParamSlotLimitV2,
		"physical parameter slots",
	)
	if err != nil {
		return err
	}
	paramSlots, err = checkedLinuxX64BoundedSlotAddV2(
		paramSlots,
		hiddenSlots,
		LinuxX64PhysicalParamSlotLimitV2,
		"physical parameter slots",
	)
	if err != nil {
		return err
	}
	abi.PhysicalParamSlots = paramSlots
	start := hiddenSlots + abi.ParamValueSlots
	if len(paramTokenLanes) > 0 {
		abi.ParamTokenSlots = make(
			[]LinuxX64ParamTokenSlotV2,
			len(paramTokenLanes),
		)
	}
	for i, lane := range paramTokenLanes {
		abi.ParamTokenSlots[i] = LinuxX64ParamTokenSlotV2{
			Slot: start + i,
			Lane: lane,
		}
	}
	return nil
}

func linuxX64SRetFrameV2(resultSlots int) (LinuxX64SRetFrameV2, error) {
	if resultSlots > math.MaxInt/LinuxX64SlotBytesV2 {
		return LinuxX64SRetFrameV2{}, fmt.Errorf(
			"callabi: linux-x64 v2 sret payload overflow",
		)
	}
	payloadBytes := resultSlots * LinuxX64SlotBytesV2
	if payloadBytes > math.MaxInt-(LinuxX64SRetFrameAlignmentV2-1) {
		return LinuxX64SRetFrameV2{}, fmt.Errorf(
			"callabi: linux-x64 v2 sret frame overflow",
		)
	}
	frameBytes := payloadBytes + LinuxX64SRetFrameAlignmentV2 - 1
	frameBytes -= frameBytes % LinuxX64SRetFrameAlignmentV2
	return LinuxX64SRetFrameV2{
		HiddenParamSlot: 0,
		Alignment:       LinuxX64SRetFrameAlignmentV2,
		PayloadBytes:    payloadBytes,
		FrameBytes:      frameBytes,
	}, nil
}

func checkedLinuxX64BoundedSlotAddV2(
	left int,
	right int,
	limit int,
	label string,
) (int, error) {
	if left < 0 || right < 0 || left > math.MaxInt-right {
		return 0, fmt.Errorf("callabi: linux-x64 v2 %s overflow", label)
	}
	total := left + right
	if total > limit {
		return 0, fmt.Errorf(
			"callabi: linux-x64 v2 %s %d exceeds hard limit %d",
			label,
			total,
			limit,
		)
	}
	return total, nil
}

func appendLinuxX64ValueSlotsV2(
	slots []LinuxX64ReturnSlotV2,
	kind LinuxX64ReturnSlotKindV2,
	count int,
) []LinuxX64ReturnSlotV2 {
	for i := 0; i < count; i++ {
		slots = append(slots, LinuxX64ReturnSlotV2{
			Slot: len(slots),
			Kind: kind,
		})
	}
	return slots
}

func appendLinuxX64TokenSlotsV2(
	slots []LinuxX64ReturnSlotV2,
	kind LinuxX64ReturnSlotKindV2,
	lanes []OwnerTokenLaneV1,
) []LinuxX64ReturnSlotV2 {
	for _, lane := range lanes {
		token := lane
		slots = append(slots, LinuxX64ReturnSlotV2{
			Slot:  len(slots),
			Kind:  kind,
			Token: &token,
		})
	}
	return slots
}

func ownerTokenLanesAtSiteV1(
	lanes []OwnerTokenLaneV1,
	site OwnerTokenLaneSiteV1,
) []OwnerTokenLaneV1 {
	out := make([]OwnerTokenLaneV1, 0)
	for _, lane := range lanes {
		if lane.Site == site {
			out = append(out, lane)
		}
	}
	return out
}

func ownerTokenInputLanesV1(lanes []OwnerTokenLaneV1) []OwnerTokenLaneV1 {
	out := make([]OwnerTokenLaneV1, 0)
	for _, lane := range lanes {
		if lane.Site == OwnerTokenLaneSiteParamV1 ||
			lane.Site == OwnerTokenLaneSiteInoutV1 {
			out = append(out, lane)
		}
	}
	return out
}

func ownerTokenContractHasSiteV1(
	contract OwnerTokenABIContractV1,
	site OwnerTokenLaneSiteV1,
) bool {
	for _, lane := range contract.Lanes {
		if lane.Site == site {
			return true
		}
	}
	return false
}

func cloneOwnerTokenContractV1(
	contract OwnerTokenABIContractV1,
) OwnerTokenABIContractV1 {
	contract.Lanes = append([]OwnerTokenLaneV1(nil), contract.Lanes...)
	return contract
}

func linuxX64CallABIDigestV2(abi LinuxX64CallABIV2) (string, error) {
	payload := linuxX64CallABIDigestPayloadV2{
		Schema:              LinuxX64CallABISchemaV2,
		ParamLayouts:        cloneLinuxX64ParamLayoutsV2(abi.ParamLayouts),
		SourceParamCount:    abi.SourceParamCount,
		ParamValueSlots:     abi.ParamValueSlots,
		ResultValueSlots:    abi.ResultValueSlots,
		InoutValueSlots:     abi.InoutValueSlots,
		ErrorValueSlots:     abi.ErrorValueSlots,
		Throws:              abi.Throws,
		OwnerTokens:         cloneOwnerTokenContractV1(abi.OwnerTokens),
		ParamTokenSlots:     append([]LinuxX64ParamTokenSlotV2(nil), abi.ParamTokenSlots...),
		PhysicalParamSlots:  abi.PhysicalParamSlots,
		ResultSlots:         cloneLinuxX64ReturnSlotsV2(abi.ResultSlots),
		ResultSlotCount:     abi.ResultSlotCount,
		StatusSlot:          abi.StatusSlot,
		Transport:           abi.Transport,
		RegisterReturnSlots: abi.RegisterReturnSlots,
		SRetFrame:           cloneLinuxX64SRetFrameV2(abi.SRetFrame),
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return "", fmt.Errorf("callabi: linux-x64 v2 digest payload: %w", err)
	}
	sum := sha256.Sum256(raw)
	return "sha256:" + hex.EncodeToString(sum[:]), nil
}

func cloneLinuxX64ParamLayoutsV2(
	layouts []LinuxX64ParamLayoutV2,
) []LinuxX64ParamLayoutV2 {
	return append([]LinuxX64ParamLayoutV2(nil), layouts...)
}

func cloneLinuxX64ReturnSlotsV2(
	slots []LinuxX64ReturnSlotV2,
) []LinuxX64ReturnSlotV2 {
	out := make([]LinuxX64ReturnSlotV2, len(slots))
	for i, slot := range slots {
		out[i] = slot
		if slot.Token != nil {
			token := *slot.Token
			out[i].Token = &token
		}
	}
	return out
}

func cloneLinuxX64SRetFrameV2(
	frame *LinuxX64SRetFrameV2,
) *LinuxX64SRetFrameV2 {
	if frame == nil {
		return nil
	}
	copy := *frame
	return &copy
}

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
