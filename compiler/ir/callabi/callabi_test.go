package callabi

import (
	"encoding/json"
	"math"
	"reflect"
	"strings"
	"testing"
	"tetra_language/compiler/ir/model"
)

func TestOwnerTokenABIContractCanonicalizesLanes(t *testing.T) {
	lanes := []OwnerTokenLaneV1{
		tokenLane(OwnerTokenLaneSiteErrorV1, OwnerTokenNoParamV1, "cause", OwnerTokenLaneAuthorityV1),
		tokenLane(OwnerTokenLaneSiteParamV1, 2, "", OwnerTokenLaneAuthorityV1),
		tokenLane(OwnerTokenLaneSiteInoutV1, 1, "view", OwnerTokenLaneProvenanceV1),
		tokenLane(OwnerTokenLaneSiteResultV1, OwnerTokenNoParamV1, "right", OwnerTokenLaneAuthorityV1),
		tokenLane(OwnerTokenLaneSiteParamV1, 0, "payload.tail", OwnerTokenLaneProvenanceV1),
	}
	original := append([]OwnerTokenLaneV1(nil), lanes...)

	contract, err := NewOwnerTokenABIContractV1(lanes)
	if err != nil {
		t.Fatalf("NewOwnerTokenABIContractV1: %v", err)
	}
	want := []OwnerTokenLaneV1{
		tokenLane(OwnerTokenLaneSiteParamV1, 0, "payload.tail", OwnerTokenLaneProvenanceV1),
		tokenLane(OwnerTokenLaneSiteParamV1, 2, "", OwnerTokenLaneAuthorityV1),
		tokenLane(OwnerTokenLaneSiteResultV1, OwnerTokenNoParamV1, "right", OwnerTokenLaneAuthorityV1),
		tokenLane(OwnerTokenLaneSiteInoutV1, 1, "view", OwnerTokenLaneProvenanceV1),
		tokenLane(OwnerTokenLaneSiteErrorV1, OwnerTokenNoParamV1, "cause", OwnerTokenLaneAuthorityV1),
	}
	if !reflect.DeepEqual(contract.Lanes, want) {
		t.Fatalf("canonical lanes = %#v, want %#v", contract.Lanes, want)
	}
	if !reflect.DeepEqual(lanes, original) {
		t.Fatalf("constructor mutated input lanes: %#v", lanes)
	}
	if contract.Schema != OwnerTokenABIContractSchemaV1 {
		t.Fatalf("schema = %q", contract.Schema)
	}
	if !strings.HasPrefix(contract.Digest, "sha256:") {
		t.Fatalf("digest = %q", contract.Digest)
	}
	if err := ValidateOwnerTokenABIContractV1(contract); err != nil {
		t.Fatalf("ValidateOwnerTokenABIContractV1: %v", err)
	}
}

func TestOwnerTokenABIContractDigestIgnoresInputOrder(t *testing.T) {
	leftLanes := []OwnerTokenLaneV1{
		tokenLane(OwnerTokenLaneSiteResultV1, OwnerTokenNoParamV1, "b", OwnerTokenLaneAuthorityV1),
		tokenLane(OwnerTokenLaneSiteParamV1, 0, "a", OwnerTokenLaneProvenanceV1),
	}
	rightLanes := []OwnerTokenLaneV1{leftLanes[1], leftLanes[0]}
	left, err := NewOwnerTokenABIContractV1(leftLanes)
	if err != nil {
		t.Fatalf("left contract: %v", err)
	}
	right, err := NewOwnerTokenABIContractV1(rightLanes)
	if err != nil {
		t.Fatalf("right contract: %v", err)
	}
	if left.Digest != right.Digest {
		t.Fatalf("order changed digest: %q != %q", left.Digest, right.Digest)
	}

	changedLanes := append([]OwnerTokenLaneV1(nil), leftLanes...)
	changedLanes[0].Kind = OwnerTokenLaneProvenanceV1
	changed, err := NewOwnerTokenABIContractV1(changedLanes)
	if err != nil {
		t.Fatalf("changed contract: %v", err)
	}
	if changed.Digest == left.Digest {
		t.Fatalf("lane kind did not change digest %q", left.Digest)
	}
}

func TestOwnerTokenABIContractRejectsInvalidLanes(t *testing.T) {
	tests := []struct {
		name string
		lane OwnerTokenLaneV1
		want string
	}{
		{
			name: "site",
			lane: tokenLane("other", 0, "", OwnerTokenLaneAuthorityV1),
			want: "site",
		},
		{
			name: "kind",
			lane: tokenLane(OwnerTokenLaneSiteParamV1, 0, "", "other"),
			want: "kind",
		},
		{
			name: "negative param",
			lane: tokenLane(OwnerTokenLaneSiteParamV1, -1, "", OwnerTokenLaneAuthorityV1),
			want: "param index",
		},
		{
			name: "result param",
			lane: tokenLane(OwnerTokenLaneSiteResultV1, 0, "", OwnerTokenLaneAuthorityV1),
			want: "no param",
		},
		{
			name: "path",
			lane: tokenLane(OwnerTokenLaneSiteParamV1, 0, ".field", OwnerTokenLaneAuthorityV1),
			want: "leaf path",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := NewOwnerTokenABIContractV1([]OwnerTokenLaneV1{tc.lane})
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want substring %q", err, tc.want)
			}
		})
	}
}

func TestOwnerTokenABIContractCarriesCanonicalDropStateWords(t *testing.T) {
	lanes := []OwnerTokenLaneV1{
		{
			Site:       OwnerTokenLaneSiteParamV1,
			ParamIndex: 0,
			Kind:       OwnerTokenLaneDropStateV1,
			StateWord:  1,
		},
		{
			Site:       OwnerTokenLaneSiteParamV1,
			ParamIndex: 0,
			Kind:       OwnerTokenLaneDropStateV1,
			StateWord:  0,
		},
	}
	contract, err := NewOwnerTokenABIContractV1(lanes)
	if err != nil {
		t.Fatalf("NewOwnerTokenABIContractV1: %v", err)
	}
	if len(contract.Lanes) != 2 ||
		contract.Lanes[0].StateWord != 0 ||
		contract.Lanes[1].StateWord != 1 {
		t.Fatalf("canonical drop-state lanes = %#v", contract.Lanes)
	}
	if err := ValidateOwnerTokenABIContractV1(contract); err != nil {
		t.Fatalf("ValidateOwnerTokenABIContractV1: %v", err)
	}

	invalid := lanes[0]
	invalid.LeafPath = "payload"
	if _, err := NewOwnerTokenABIContractV1([]OwnerTokenLaneV1{invalid}); err == nil ||
		!strings.Contains(err.Error(), "drop-state lane") {
		t.Fatalf("drop-state leaf-path error = %v", err)
	}
	invalid = tokenLane(
		OwnerTokenLaneSiteParamV1,
		0,
		"payload",
		OwnerTokenLaneAuthorityV1,
	)
	invalid.StateWord = 1
	if _, err := NewOwnerTokenABIContractV1([]OwnerTokenLaneV1{invalid}); err == nil ||
		!strings.Contains(err.Error(), "state word") {
		t.Fatalf("authority state-word error = %v", err)
	}
}

func TestOwnerTokenABIContractRejectsDuplicateAndTamperedContracts(t *testing.T) {
	lane := tokenLane(
		OwnerTokenLaneSiteParamV1,
		0,
		"payload",
		OwnerTokenLaneAuthorityV1,
	)
	_, err := NewOwnerTokenABIContractV1([]OwnerTokenLaneV1{lane, lane})
	if err == nil || !strings.Contains(err.Error(), "duplicate") {
		t.Fatalf("duplicate lane error = %v", err)
	}

	contract, err := NewOwnerTokenABIContractV1([]OwnerTokenLaneV1{lane})
	if err != nil {
		t.Fatalf("contract: %v", err)
	}
	contract.Digest = "sha256:tampered"
	if err := ValidateOwnerTokenABIContractV1(contract); err == nil ||
		!strings.Contains(err.Error(), "digest mismatch") {
		t.Fatalf("tampered digest error = %v", err)
	}
}

func TestLinuxX64CallABIV2DerivesRegisterBundleAndParamTokens(t *testing.T) {
	contract := mustTokenContract(t, []OwnerTokenLaneV1{
		tokenLane(OwnerTokenLaneSiteInoutV1, 1, "view", OwnerTokenLaneProvenanceV1),
		tokenLane(OwnerTokenLaneSiteResultV1, OwnerTokenNoParamV1, "item", OwnerTokenLaneAuthorityV1),
		tokenLane(OwnerTokenLaneSiteParamV1, 0, "", OwnerTokenLaneAuthorityV1),
	})
	abi, err := DeriveLinuxX64CallABIV2(LinuxX64CallABIRequestV2{
		ParamLayouts: []LinuxX64ParamLayoutV2{
			{Mode: LinuxX64ParamInputV2, InputValueSlots: 1},
			{
				Mode:            LinuxX64ParamInoutV2,
				InputValueSlots: 2,
				InoutValueSlots: 1,
			},
		},
		ParamValueSlots:  3,
		ResultValueSlots: 2,
		InoutValueSlots:  1,
		OwnerTokens:      contract,
	})
	if err != nil {
		t.Fatalf("DeriveLinuxX64CallABIV2: %v", err)
	}
	if abi.Transport != LinuxX64ReturnRegistersV2 {
		t.Fatalf("transport = %q", abi.Transport)
	}
	if abi.ResultSlotCount != 5 || abi.RegisterReturnSlots != 5 {
		t.Fatalf("return counts = %+v", abi)
	}
	if abi.PhysicalParamSlots != 5 {
		t.Fatalf("physical params = %d, want 5", abi.PhysicalParamSlots)
	}
	wantParamSlots := []int{3, 4}
	if got := tokenParamSlotIndexes(abi.ParamTokenSlots); !reflect.DeepEqual(got, wantParamSlots) {
		t.Fatalf("token param slots = %v, want %v", got, wantParamSlots)
	}
	if abi.ParamTokenSlots[1].Lane.Site != OwnerTokenLaneSiteInoutV1 {
		t.Fatalf("inout token is not present on input: %+v", abi.ParamTokenSlots)
	}
	wantKinds := []LinuxX64ReturnSlotKindV2{
		LinuxX64SlotResultValueV2,
		LinuxX64SlotResultValueV2,
		LinuxX64SlotResultTokenV2,
		LinuxX64SlotInoutValueV2,
		LinuxX64SlotInoutTokenV2,
	}
	if got := resultSlotKinds(abi.ResultSlots); !reflect.DeepEqual(got, wantKinds) {
		t.Fatalf("result kinds = %v, want %v", got, wantKinds)
	}
	if abi.StatusSlot != LinuxX64NoStatusSlotV2 || abi.SRetFrame != nil {
		t.Fatalf("nonthrow register ABI = %+v", abi)
	}
	if err := ValidateLinuxX64CallABIV2(abi); err != nil {
		t.Fatalf("ValidateLinuxX64CallABIV2: %v", err)
	}
}

func TestLinuxX64CallABIV2ThrowBundleIsStatusLast(t *testing.T) {
	contract := mustTokenContract(t, []OwnerTokenLaneV1{
		tokenLane(OwnerTokenLaneSiteErrorV1, OwnerTokenNoParamV1, "cause", OwnerTokenLaneAuthorityV1),
		tokenLane(OwnerTokenLaneSiteInoutV1, 0, "state", OwnerTokenLaneProvenanceV1),
		tokenLane(OwnerTokenLaneSiteResultV1, OwnerTokenNoParamV1, "value", OwnerTokenLaneAuthorityV1),
	})
	abi, err := DeriveLinuxX64CallABIV2(LinuxX64CallABIRequestV2{
		ParamLayouts: []LinuxX64ParamLayoutV2{
			{
				Mode:            LinuxX64ParamInoutV2,
				InoutValueSlots: 1,
			},
		},
		ResultValueSlots: 1,
		InoutValueSlots:  1,
		ErrorValueSlots:  2,
		Throws:           true,
		OwnerTokens:      contract,
	})
	if err != nil {
		t.Fatalf("DeriveLinuxX64CallABIV2: %v", err)
	}
	wantKinds := []LinuxX64ReturnSlotKindV2{
		LinuxX64SlotResultValueV2,
		LinuxX64SlotResultTokenV2,
		LinuxX64SlotInoutValueV2,
		LinuxX64SlotInoutTokenV2,
		LinuxX64SlotErrorValueV2,
		LinuxX64SlotErrorValueV2,
		LinuxX64SlotErrorTokenV2,
		LinuxX64SlotStatusV2,
	}
	if got := resultSlotKinds(abi.ResultSlots); !reflect.DeepEqual(got, wantKinds) {
		t.Fatalf("throw result kinds = %v, want %v", got, wantKinds)
	}
	if abi.StatusSlot != len(abi.ResultSlots)-1 {
		t.Fatalf("status slot = %d, want last", abi.StatusSlot)
	}
}

func TestLinuxX64CallABIV2UsesSRetAboveTenSlotsAlignedToSixteen(t *testing.T) {
	empty := mustTokenContract(t, nil)
	direct, err := DeriveLinuxX64CallABIV2(LinuxX64CallABIRequestV2{
		ResultValueSlots: LinuxX64RegisterReturnSlotLimitV2,
		OwnerTokens:      empty,
	})
	if err != nil {
		t.Fatalf("derive direct boundary: %v", err)
	}
	if direct.Transport != LinuxX64ReturnRegistersV2 {
		t.Fatalf("ten-slot transport = %q", direct.Transport)
	}

	contract := mustTokenContract(t, []OwnerTokenLaneV1{
		tokenLane(OwnerTokenLaneSiteParamV1, 0, "", OwnerTokenLaneAuthorityV1),
	})
	framed, err := DeriveLinuxX64CallABIV2(LinuxX64CallABIRequestV2{
		ParamLayouts: []LinuxX64ParamLayoutV2{
			{Mode: LinuxX64ParamInputV2, InputValueSlots: 2},
		},
		ParamValueSlots:  2,
		ResultValueSlots: LinuxX64RegisterReturnSlotLimitV2 + 1,
		OwnerTokens:      contract,
	})
	if err != nil {
		t.Fatalf("derive sret boundary: %v", err)
	}
	if framed.Transport != LinuxX64ReturnSRetFrameV2 {
		t.Fatalf("eleven-slot transport = %q", framed.Transport)
	}
	if framed.SRetFrame == nil {
		t.Fatal("missing sret frame")
	}
	frame := framed.SRetFrame
	if frame.Alignment != 16 || frame.PayloadBytes != 88 || frame.FrameBytes != 96 {
		t.Fatalf("sret frame = %+v", frame)
	}
	if frame.HiddenParamSlot != 0 || framed.PhysicalParamSlots != 4 {
		t.Fatalf("sret params = frame %+v ABI %+v", frame, framed)
	}
	if got := tokenParamSlotIndexes(framed.ParamTokenSlots); !reflect.DeepEqual(got, []int{3}) {
		t.Fatalf("shifted token param slots = %v, want [3]", got)
	}
	if framed.RegisterReturnSlots != 0 {
		t.Fatalf("sret register return slots = %d", framed.RegisterReturnSlots)
	}
}

func TestLinuxX64CallABIV2DigestDeterministicAndValidated(t *testing.T) {
	contract := mustTokenContract(t, []OwnerTokenLaneV1{
		tokenLane(OwnerTokenLaneSiteResultV1, OwnerTokenNoParamV1, "", OwnerTokenLaneAuthorityV1),
	})
	request := LinuxX64CallABIRequestV2{
		ParamLayouts: []LinuxX64ParamLayoutV2{
			{Mode: LinuxX64ParamInputV2, InputValueSlots: 1},
		},
		ParamValueSlots:  1,
		ResultValueSlots: 1,
		OwnerTokens:      contract,
	}
	left, err := DeriveLinuxX64CallABIV2(request)
	if err != nil {
		t.Fatalf("derive left: %v", err)
	}
	right, err := DeriveLinuxX64CallABIV2(request)
	if err != nil {
		t.Fatalf("derive right: %v", err)
	}
	if left.Digest != right.Digest || !strings.HasPrefix(left.Digest, "sha256:") {
		t.Fatalf("unstable ABI digests: %q and %q", left.Digest, right.Digest)
	}
	changed := request
	changed.ResultValueSlots++
	other, err := DeriveLinuxX64CallABIV2(changed)
	if err != nil {
		t.Fatalf("derive changed: %v", err)
	}
	if other.Digest == left.Digest {
		t.Fatalf("slot count did not change ABI digest %q", left.Digest)
	}
	left.StatusSlot = 0
	if err := ValidateLinuxX64CallABIV2(left); err == nil {
		t.Fatal("tampered ABI unexpectedly validated")
	}
}

func TestLinuxX64CallABIV2JSONRoundTripRemainsCanonical(t *testing.T) {
	empty := mustTokenContract(t, nil)
	abi, err := DeriveLinuxX64CallABIV2(LinuxX64CallABIRequestV2{
		OwnerTokens: empty,
	})
	if err != nil {
		t.Fatalf("derive empty ABI: %v", err)
	}
	raw, err := json.Marshal(abi)
	if err != nil {
		t.Fatalf("marshal ABI: %v", err)
	}
	var decoded LinuxX64CallABIV2
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("unmarshal ABI: %v", err)
	}
	if err := ValidateLinuxX64CallABIV2(decoded); err != nil {
		t.Fatalf("validate round-tripped ABI: %v", err)
	}
}

func TestLinuxX64CallABIV2RejectsHugeCountBeforeAllocation(
	t *testing.T,
) {
	empty := mustTokenContract(t, nil)
	defer func() {
		if recovered := recover(); recovered != nil {
			t.Fatalf("derive panicked instead of returning overflow: %v", recovered)
		}
	}()
	_, err := DeriveLinuxX64CallABIV2(LinuxX64CallABIRequestV2{
		ResultValueSlots: math.MaxInt,
		OwnerTokens:      empty,
	})
	if err == nil || !strings.Contains(err.Error(), "hard limit") {
		t.Fatalf("unrepresentable frame error = %v", err)
	}
}

func TestLinuxX64CallABIV2RejectsInvalidRequests(t *testing.T) {
	empty := mustTokenContract(t, nil)
	tests := []struct {
		name    string
		request LinuxX64CallABIRequestV2
		want    string
	}{
		{
			name: "negative slots",
			request: LinuxX64CallABIRequestV2{
				ParamValueSlots: -1,
				OwnerTokens:     empty,
			},
			want: "non-negative",
		},
		{
			name: "nonthrow error values",
			request: LinuxX64CallABIRequestV2{
				ErrorValueSlots: 1,
				OwnerTokens:     empty,
			},
			want: "nonthrow",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := DeriveLinuxX64CallABIV2(tc.request)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want substring %q", err, tc.want)
			}
		})
	}

	errorContract := mustTokenContract(t, []OwnerTokenLaneV1{
		tokenLane(OwnerTokenLaneSiteErrorV1, OwnerTokenNoParamV1, "", OwnerTokenLaneAuthorityV1),
	})
	_, err := DeriveLinuxX64CallABIV2(LinuxX64CallABIRequestV2{
		OwnerTokens: errorContract,
	})
	if err == nil || !strings.Contains(err.Error(), "nonthrow") {
		t.Fatalf("nonthrow error token error = %v", err)
	}
}

func TestLinuxX64CallABIV2RejectsOwnerTokenLaneOutsideSourceParams(
	t *testing.T,
) {
	contract := mustTokenContract(t, []OwnerTokenLaneV1{
		tokenLane(
			OwnerTokenLaneSiteParamV1,
			1,
			"payload",
			OwnerTokenLaneAuthorityV1,
		),
	})
	_, err := DeriveLinuxX64CallABIV2(LinuxX64CallABIRequestV2{
		ParamLayouts: []LinuxX64ParamLayoutV2{
			{
				Mode:            LinuxX64ParamInputV2,
				InputValueSlots: 1,
			},
		},
		ParamValueSlots: 1,
		OwnerTokens:     contract,
	})
	if err == nil || !strings.Contains(err.Error(), "source param count") {
		t.Fatalf("out-of-range lane error = %v", err)
	}
}

func TestLinuxX64CallABIV2RejectsOwnerTokenLaneAtWrongParamSite(
	t *testing.T,
) {
	tests := []struct {
		name string
		mode LinuxX64ParamModeV2
		site OwnerTokenLaneSiteV1
	}{
		{
			name: "param lane on inout",
			mode: LinuxX64ParamInoutV2,
			site: OwnerTokenLaneSiteParamV1,
		},
		{
			name: "inout lane on input",
			mode: LinuxX64ParamInputV2,
			site: OwnerTokenLaneSiteInoutV1,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			contract := mustTokenContract(t, []OwnerTokenLaneV1{
				tokenLane(tc.site, 0, "payload", OwnerTokenLaneAuthorityV1),
			})
			layout := LinuxX64ParamLayoutV2{
				Mode:            tc.mode,
				InputValueSlots: 1,
			}
			if tc.mode == LinuxX64ParamInoutV2 {
				layout.InoutValueSlots = 1
			}
			_, err := DeriveLinuxX64CallABIV2(LinuxX64CallABIRequestV2{
				ParamLayouts:    []LinuxX64ParamLayoutV2{layout},
				ParamValueSlots: 1,
				InoutValueSlots: layout.InoutValueSlots,
				OwnerTokens:     contract,
			})
			if err == nil || !strings.Contains(err.Error(), "param mode") {
				t.Fatalf("wrong-site lane error = %v", err)
			}
		})
	}
}

func TestLinuxX64CallABIV2ParamLayoutParticipatesInCanonicalDigest(
	t *testing.T,
) {
	empty := mustTokenContract(t, nil)
	left, err := DeriveLinuxX64CallABIV2(LinuxX64CallABIRequestV2{
		ParamLayouts: []LinuxX64ParamLayoutV2{
			{Mode: LinuxX64ParamInputV2, InputValueSlots: 1},
			{Mode: LinuxX64ParamInputV2, InputValueSlots: 2},
		},
		ParamValueSlots: 3,
		OwnerTokens:     empty,
	})
	if err != nil {
		t.Fatalf("derive left: %v", err)
	}
	right, err := DeriveLinuxX64CallABIV2(LinuxX64CallABIRequestV2{
		ParamLayouts: []LinuxX64ParamLayoutV2{
			{Mode: LinuxX64ParamInputV2, InputValueSlots: 2},
			{Mode: LinuxX64ParamInputV2, InputValueSlots: 1},
		},
		ParamValueSlots: 3,
		OwnerTokens:     empty,
	})
	if err != nil {
		t.Fatalf("derive right: %v", err)
	}
	if left.Digest == right.Digest {
		t.Fatalf("parameter layout did not change ABI digest %q", left.Digest)
	}
	if left.SourceParamCount != 2 || len(left.ParamLayouts) != 2 {
		t.Fatalf("source parameter metadata = %+v", left)
	}
}

func TestLinuxX64CallABIV2RejectsCountsAboveHardBoundsBeforeAllocation(
	t *testing.T,
) {
	empty := mustTokenContract(t, nil)
	tests := []struct {
		name    string
		request LinuxX64CallABIRequestV2
		want    string
	}{
		{
			name: "param values",
			request: LinuxX64CallABIRequestV2{
				ParamValueSlots: LinuxX64ParamValueSlotLimitV2 + 1,
				OwnerTokens:     empty,
			},
			want: "param value slots",
		},
		{
			name: "result values",
			request: LinuxX64CallABIRequestV2{
				ResultValueSlots: LinuxX64ResultValueSlotLimitV2 + 1,
				OwnerTokens:      empty,
			},
			want: "result value slots",
		},
		{
			name: "inout values",
			request: LinuxX64CallABIRequestV2{
				InoutValueSlots: LinuxX64InoutValueSlotLimitV2 + 1,
				OwnerTokens:     empty,
			},
			want: "inout value slots",
		},
		{
			name: "error values",
			request: LinuxX64CallABIRequestV2{
				ErrorValueSlots: LinuxX64ErrorValueSlotLimitV2 + 1,
				Throws:          true,
				OwnerTokens:     empty,
			},
			want: "error value slots",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := DeriveLinuxX64CallABIV2(tc.request)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("hard-bound error = %v, want %q", err, tc.want)
			}
		})
	}
}

func TestLinuxX64CallABIV2RejectsDerivedSlotBoundsBeforeAllocation(
	t *testing.T,
) {
	empty := mustTokenContract(t, nil)
	paramToken := mustTokenContract(t, []OwnerTokenLaneV1{
		tokenLane(OwnerTokenLaneSiteParamV1, 0, "", OwnerTokenLaneAuthorityV1),
	})
	tests := []struct {
		name    string
		request LinuxX64CallABIRequestV2
		want    string
	}{
		{
			name: "physical params",
			request: LinuxX64CallABIRequestV2{
				ParamLayouts: []LinuxX64ParamLayoutV2{
					{
						Mode:            LinuxX64ParamInputV2,
						InputValueSlots: LinuxX64PhysicalParamSlotLimitV2,
					},
				},
				ParamValueSlots: LinuxX64PhysicalParamSlotLimitV2,
				OwnerTokens:     paramToken,
			},
			want: "physical parameter slots",
		},
		{
			name: "physical results",
			request: LinuxX64CallABIRequestV2{
				ResultValueSlots: LinuxX64PhysicalResultSlotLimitV2,
				Throws:           true,
				OwnerTokens:      empty,
			},
			want: "physical result slots",
		},
		{
			name: "total physical slots",
			request: LinuxX64CallABIRequestV2{
				ParamLayouts: []LinuxX64ParamLayoutV2{
					{Mode: LinuxX64ParamInputV2, InputValueSlots: 40_000},
				},
				ParamValueSlots:  40_000,
				ResultValueSlots: 30_000,
				OwnerTokens:      empty,
			},
			want: "total physical slots",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := DeriveLinuxX64CallABIV2(tc.request)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("derived hard-bound error = %v, want %q", err, tc.want)
			}
		})
	}
}

func TestLinuxX64CallABIV2RejectsInconsistentParamLayouts(t *testing.T) {
	empty := mustTokenContract(t, nil)
	tests := []struct {
		name    string
		request LinuxX64CallABIRequestV2
		want    string
	}{
		{
			name: "input flatten mismatch",
			request: LinuxX64CallABIRequestV2{
				ParamLayouts: []LinuxX64ParamLayoutV2{
					{Mode: LinuxX64ParamInputV2, InputValueSlots: 1},
				},
				ParamValueSlots: 2,
				OwnerTokens:     empty,
			},
			want: "flatten to 1 input slots, want 2",
		},
		{
			name: "input carries inout slots",
			request: LinuxX64CallABIRequestV2{
				ParamLayouts: []LinuxX64ParamLayoutV2{
					{
						Mode:            LinuxX64ParamInputV2,
						InoutValueSlots: 1,
					},
				},
				InoutValueSlots: 1,
				OwnerTokens:     empty,
			},
			want: "input param 0 has inout value slots",
		},
		{
			name: "source param count",
			request: LinuxX64CallABIRequestV2{
				ParamLayouts: make(
					[]LinuxX64ParamLayoutV2,
					LinuxX64SourceParamLimitV2+1,
				),
				OwnerTokens: empty,
			},
			want: "source param count",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := DeriveLinuxX64CallABIV2(tc.request)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("param layout error = %v, want %q", err, tc.want)
			}
		})
	}
}

func TestOwnerTokenABIContractRejectsLaneCountAboveHardBound(t *testing.T) {
	contract := OwnerTokenABIContractV1{
		Schema: OwnerTokenABIContractSchemaV1,
		Lanes:  make([]OwnerTokenLaneV1, OwnerTokenLaneLimitV1+1),
	}
	if err := ValidateOwnerTokenABIContractV1(contract); err == nil ||
		!strings.Contains(err.Error(), "lane count") {
		t.Fatalf("owner-token lane bound error = %v", err)
	}
}

func tokenLane(
	site OwnerTokenLaneSiteV1,
	paramIndex int,
	leafPath string,
	kind OwnerTokenLaneKindV1,
) OwnerTokenLaneV1 {
	return OwnerTokenLaneV1{
		Site:       site,
		ParamIndex: paramIndex,
		LeafPath:   leafPath,
		Kind:       kind,
	}
}

func mustTokenContract(
	t *testing.T,
	lanes []OwnerTokenLaneV1,
) OwnerTokenABIContractV1 {
	t.Helper()
	contract, err := NewOwnerTokenABIContractV1(lanes)
	if err != nil {
		t.Fatalf("NewOwnerTokenABIContractV1: %v", err)
	}
	return contract
}

func tokenParamSlotIndexes(slots []LinuxX64ParamTokenSlotV2) []int {
	out := make([]int, len(slots))
	for i, slot := range slots {
		out[i] = slot.Slot
	}
	return out
}

func resultSlotKinds(slots []LinuxX64ReturnSlotV2) []LinuxX64ReturnSlotKindV2 {
	out := make([]LinuxX64ReturnSlotKindV2, len(slots))
	for i, slot := range slots {
		out[i] = slot.Kind
	}
	return out
}

const callABIV3TestFunctionDigest = "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

func emptyOwnerTokenContractV3Test(t *testing.T) OwnerTokenABIContractV1 {
	t.Helper()
	contract, err := NewOwnerTokenABIContractV1(nil)
	if err != nil {
		t.Fatalf("NewOwnerTokenABIContractV1: %v", err)
	}
	return contract
}

func TestCallableTypeContractV3IsCanonicalAndIdentitySensitive(t *testing.T) {
	request := CallableTypeContractRequestV3{
		ParamTypes:      []string{"i32", "Task<app.Error>"},
		ParamOwnership:  []string{"borrow", "consume"},
		ReturnType:      "TaskJoinResult<app.Error>",
		ReturnOwnership: "owned",
		ThrowsType:      "",
		Effects:         []string{"privacy", "mem"},
	}
	first, err := DeriveCallableTypeContractDigestV3(request)
	if err != nil {
		t.Fatalf("DeriveCallableTypeContractDigestV3: %v", err)
	}
	reordered := request
	reordered.Effects = []string{"mem", "privacy"}
	second, err := DeriveCallableTypeContractDigestV3(reordered)
	if err != nil {
		t.Fatalf("derive reordered callable: %v", err)
	}
	if first != second {
		t.Fatalf("canonical effect order changed callable identity: %q != %q", first, second)
	}
	changed := request
	changed.ParamOwnership = []string{"borrow", "borrow"}
	third, err := DeriveCallableTypeContractDigestV3(changed)
	if err != nil {
		t.Fatalf("derive changed callable: %v", err)
	}
	if third == first {
		t.Fatalf("callable ownership mutation did not change identity")
	}
	duplicateEffects := request
	duplicateEffects.Effects = []string{"mem", "mem"}
	if _, err := DeriveCallableTypeContractDigestV3(duplicateEffects); err == nil ||
		!strings.Contains(err.Error(), "canonical set") {
		t.Fatalf("duplicate callable effects error = %v", err)
	}
	missingOwnership := request
	missingOwnership.ParamOwnership = missingOwnership.ParamOwnership[:1]
	if _, err := DeriveCallableTypeContractDigestV3(missingOwnership); err == nil ||
		!strings.Contains(err.Error(), "length mismatch") {
		t.Fatalf("callable ownership length error = %v", err)
	}
}

func TestLinuxX64CallABIV3OrdersMemoryBindingAfterSRetBeforeSource(t *testing.T) {
	owners := emptyOwnerTokenContractV3Test(t)
	makeRequest := func(resultSlots int) LinuxX64CallABIRequestV3 {
		return LinuxX64CallABIRequestV3{
			ParamLayouts: []LinuxX64ParamLayoutV2{{
				Mode: LinuxX64ParamInputV2, InputValueSlots: 1,
			}},
			ParamValueSlots:               1,
			ResultValueSlots:              resultSlots,
			OwnerTokens:                   owners,
			RequiresMemDomain:             true,
			LogicalFunctionContractDigest: callABIV3TestFunctionDigest,
		}
	}
	direct, err := DeriveLinuxX64CallABIV3(makeRequest(1))
	if err != nil {
		t.Fatalf("derive register CallABI v3: %v", err)
	}
	if direct.SRetFrame != nil || direct.MemoryDomainSlot != 0 ||
		direct.AllocatorAuthoritySlot != 1 || direct.SourceValueBaseSlot != 2 ||
		direct.PhysicalParamSlots != 3 {
		t.Fatalf("register CallABI v3 hidden order = %#v", direct)
	}

	framed, err := DeriveLinuxX64CallABIV3(makeRequest(11))
	if err != nil {
		t.Fatalf("derive sret CallABI v3: %v", err)
	}
	if framed.SRetFrame == nil || framed.SRetFrame.HiddenParamSlot != 0 ||
		framed.MemoryDomainSlot != 1 || framed.AllocatorAuthoritySlot != 2 ||
		framed.SourceValueBaseSlot != 3 || framed.PhysicalParamSlots != 4 {
		t.Fatalf("sret CallABI v3 hidden order = %#v", framed)
	}
	if err := ValidateLinuxX64CallABIV3(framed); err != nil {
		t.Fatalf("ValidateLinuxX64CallABIV3: %v", err)
	}
}

func TestLinuxX64CallABIV3OrdersRawPointerBoundsBeforeSource(t *testing.T) {
	owners := emptyOwnerTokenContractV3Test(t)
	makeRequest := func(resultSlots int) LinuxX64CallABIRequestV3 {
		return LinuxX64CallABIRequestV3{
			ParamLayouts: []LinuxX64ParamLayoutV2{
				{Mode: LinuxX64ParamInputV2, InputValueSlots: 1},
				{Mode: LinuxX64ParamInputV2, InputValueSlots: 1},
			},
			ParamValueSlots:               2,
			ResultValueSlots:              resultSlots,
			OwnerTokens:                   owners,
			RequiresMemDomain:             true,
			RawPointerBoundsParams:        []int{0, 1},
			LogicalFunctionContractDigest: callABIV3TestFunctionDigest,
		}
	}
	direct, err := DeriveLinuxX64CallABIV3(makeRequest(1))
	if err != nil {
		t.Fatalf("derive raw-bounds CallABI v3: %v", err)
	}
	wantDirect := []LinuxX64RawPointerBoundsV3{
		{ParamIndex: 0, BaseSlot: 2, UsableSlot: 3},
		{ParamIndex: 1, BaseSlot: 4, UsableSlot: 5},
	}
	if !reflect.DeepEqual(direct.RawPointerBounds, wantDirect) ||
		direct.SourceValueBaseSlot != 6 || direct.PhysicalParamSlots != 8 {
		t.Fatalf("register raw-bounds CallABI v3 = %#v", direct)
	}

	framed, err := DeriveLinuxX64CallABIV3(makeRequest(11))
	if err != nil {
		t.Fatalf("derive sret raw-bounds CallABI v3: %v", err)
	}
	wantFramed := []LinuxX64RawPointerBoundsV3{
		{ParamIndex: 0, BaseSlot: 3, UsableSlot: 4},
		{ParamIndex: 1, BaseSlot: 5, UsableSlot: 6},
	}
	if !reflect.DeepEqual(framed.RawPointerBounds, wantFramed) ||
		framed.SourceValueBaseSlot != 7 || framed.PhysicalParamSlots != 9 {
		t.Fatalf("sret raw-bounds CallABI v3 = %#v", framed)
	}
	if err := ValidateLinuxX64CallABIV3(framed); err != nil {
		t.Fatalf("ValidateLinuxX64CallABIV3 raw bounds: %v", err)
	}
	tampered := framed
	tampered.RawPointerBounds = append(
		[]LinuxX64RawPointerBoundsV3(nil),
		framed.RawPointerBounds...,
	)
	tampered.RawPointerBounds[0].BaseSlot++
	if err := ValidateLinuxX64CallABIV3(tampered); err == nil {
		t.Fatal("raw pointer bounds slot tamper was accepted")
	}
}

func TestLinuxX64CallABIV3OrdersPrivacyAfterRawBoundsBeforeSource(t *testing.T) {
	owners := emptyOwnerTokenContractV3Test(t)
	makeRequest := func(resultSlots int) LinuxX64CallABIRequestV3 {
		return LinuxX64CallABIRequestV3{
			ParamLayouts: []LinuxX64ParamLayoutV2{{
				Mode: LinuxX64ParamInputV2, InputValueSlots: 1,
			}},
			ParamValueSlots:               1,
			ResultValueSlots:              resultSlots,
			OwnerTokens:                   owners,
			RequiresMemDomain:             true,
			RequiresPrivacyContext:        true,
			RawPointerBoundsParams:        []int{0},
			LogicalFunctionContractDigest: callABIV3TestFunctionDigest,
		}
	}
	direct, err := DeriveLinuxX64CallABIV3(makeRequest(1))
	if err != nil {
		t.Fatal(err)
	}
	if direct.PrivacyContextBaseSlot != 4 ||
		direct.PrivacyContextSlotCount != LinuxX64PrivacyContextSlotCountV3 ||
		direct.SourceValueBaseSlot != 12 || direct.PhysicalParamSlots != 13 ||
		direct.PrivacyCallABIContract != PrivacyCallABIContractDigestV1 {
		t.Fatalf("direct privacy CallABI = %#v", direct)
	}
	framed, err := DeriveLinuxX64CallABIV3(makeRequest(11))
	if err != nil {
		t.Fatal(err)
	}
	if framed.PrivacyContextBaseSlot != 5 || framed.SourceValueBaseSlot != 13 ||
		framed.PhysicalParamSlots != 14 {
		t.Fatalf("framed privacy CallABI = %#v", framed)
	}
	if err := ValidateLinuxX64CallABIV3(framed); err != nil {
		t.Fatalf("ValidateLinuxX64CallABIV3 privacy: %v", err)
	}
	tampered := framed
	tampered.PrivacyContextBaseSlot++
	if err := ValidateLinuxX64CallABIV3(tampered); err == nil {
		t.Fatal("privacy context slot substitution was accepted")
	}
}

func TestPrivacyCallContextV1AuthenticatesAllEightSlots(t *testing.T) {
	context := PrivacyCallContextV1{
		DescriptorHandle:       3<<32 | 5,
		RegistryHandle:         PrivacyRegistryHandleV1,
		RegistryGeneration:     3,
		Ordinal:                4,
		DescriptorDigestQwords: [4]uint64{1, 2, 3, 4},
	}
	if err := AuthenticatePrivacyCallContextV1(context, context); err != nil {
		t.Fatal(err)
	}
	for name, mutate := range map[string]func(*PrivacyCallContextV1){
		"descriptor": func(value *PrivacyCallContextV1) { value.DescriptorHandle++ },
		"registry":   func(value *PrivacyCallContextV1) { value.RegistryHandle++ },
		"generation": func(value *PrivacyCallContextV1) { value.RegistryGeneration++ },
		"ordinal":    func(value *PrivacyCallContextV1) { value.Ordinal++ },
		"digest":     func(value *PrivacyCallContextV1) { value.DescriptorDigestQwords[2]++ },
	} {
		t.Run(name, func(t *testing.T) {
			tampered := context
			mutate(&tampered)
			if err := AuthenticatePrivacyCallContextV1(context, tampered); err == nil {
				t.Fatal("tampered privacy context was accepted")
			}
		})
	}
}

func TestLinuxX64CallABIV3BindsRawPointerLeafIdentity(t *testing.T) {
	abi, err := DeriveLinuxX64CallABIV3(LinuxX64CallABIRequestV3{
		ParamLayouts: []LinuxX64ParamLayoutV2{{
			Mode: LinuxX64ParamInputV2, InputValueSlots: 3,
		}},
		ParamValueSlots:   3,
		OwnerTokens:       emptyOwnerTokenContractV3Test(t),
		RequiresMemDomain: true,
		RawPointerBoundsLeaves: []LinuxX64RawPointerParamV3{
			{ParamIndex: 0, ValueSlot: 1},
			{ParamIndex: 0, ValueSlot: 2},
		},
		LogicalFunctionContractDigest: callABIV3TestFunctionDigest,
	})
	if err != nil {
		t.Fatalf("derive raw pointer leaf CallABI v3: %v", err)
	}
	want := []LinuxX64RawPointerBoundsV3{
		{ParamIndex: 0, ValueSlot: 1, BaseSlot: 2, UsableSlot: 3},
		{ParamIndex: 0, ValueSlot: 2, BaseSlot: 4, UsableSlot: 5},
	}
	if !reflect.DeepEqual(abi.RawPointerBounds, want) {
		t.Fatalf("raw pointer leaf identities = %#v, want %#v", abi.RawPointerBounds, want)
	}
	tampered := abi
	tampered.RawPointerBounds = append(
		[]LinuxX64RawPointerBoundsV3(nil),
		abi.RawPointerBounds...,
	)
	tampered.RawPointerBounds[0].ValueSlot++
	if err := ValidateLinuxX64CallABIV3(tampered); err == nil {
		t.Fatal("raw pointer leaf identity tamper was accepted")
	}
}

func TestLinuxX64CallABIV3RejectsNoncanonicalRawPointerBoundsParams(t *testing.T) {
	request := LinuxX64CallABIRequestV3{
		ParamLayouts: []LinuxX64ParamLayoutV2{
			{Mode: LinuxX64ParamInputV2, InputValueSlots: 1},
			{Mode: LinuxX64ParamInputV2, InputValueSlots: 1},
		},
		ParamValueSlots:               2,
		OwnerTokens:                   emptyOwnerTokenContractV3Test(t),
		RequiresMemDomain:             true,
		RawPointerBoundsParams:        []int{1, 0},
		LogicalFunctionContractDigest: callABIV3TestFunctionDigest,
	}
	if _, err := DeriveLinuxX64CallABIV3(request); err == nil ||
		!strings.Contains(err.Error(), "canonical set") {
		t.Fatalf("noncanonical raw bounds parameter error = %v", err)
	}
	request.RawPointerBoundsParams = []int{2}
	if _, err := DeriveLinuxX64CallABIV3(request); err == nil ||
		!strings.Contains(err.Error(), "out of range") {
		t.Fatalf("out-of-range raw bounds parameter error = %v", err)
	}
	request.RawPointerBoundsParams = []int{0}
	request.RequiresMemDomain = false
	if _, err := DeriveLinuxX64CallABIV3(request); err == nil ||
		!strings.Contains(err.Error(), "require a memory domain") {
		t.Fatalf("unbound raw bounds parameter error = %v", err)
	}
}

func TestLinuxX64CallABIV3MemoryPairHonorsPhysicalSlotBound(t *testing.T) {
	owners := emptyOwnerTokenContractV3Test(t)
	request := LinuxX64CallABIRequestV3{
		ParamLayouts: []LinuxX64ParamLayoutV2{{
			Mode:            LinuxX64ParamInputV2,
			InputValueSlots: LinuxX64PhysicalParamSlotLimitV2 - 2,
		}},
		ParamValueSlots:               LinuxX64PhysicalParamSlotLimitV2 - 2,
		OwnerTokens:                   owners,
		RequiresMemDomain:             true,
		LogicalFunctionContractDigest: callABIV3TestFunctionDigest,
	}
	atLimit, err := DeriveLinuxX64CallABIV3(request)
	if err != nil {
		t.Fatalf("derive CallABI v3 at physical bound: %v", err)
	}
	if atLimit.PhysicalParamSlots != LinuxX64PhysicalParamSlotLimitV2 {
		t.Fatalf(
			"physical params = %d, want %d",
			atLimit.PhysicalParamSlots,
			LinuxX64PhysicalParamSlotLimitV2,
		)
	}
	request.ParamLayouts[0].InputValueSlots++
	request.ParamValueSlots++
	if _, err := DeriveLinuxX64CallABIV3(request); err == nil ||
		!strings.Contains(err.Error(), "physical parameter slots") ||
		!strings.Contains(err.Error(), "hard limit") {
		t.Fatalf("CallABI v3 physical bound error = %v", err)
	}
}

func TestLinuxX64CallABIV3RejectsLogicalAndPhysicalIdentityTamper(t *testing.T) {
	owners := emptyOwnerTokenContractV3Test(t)
	abi, err := DeriveLinuxX64CallABIV3(LinuxX64CallABIRequestV3{
		OwnerTokens:                   owners,
		RequiresMemDomain:             true,
		LogicalFunctionContractDigest: callABIV3TestFunctionDigest,
	})
	if err != nil {
		t.Fatalf("DeriveLinuxX64CallABIV3: %v", err)
	}
	withoutMemory, err := DeriveLogicalCallABIDigestV3(LogicalCallABIRequestV3{
		FunctionContractDigest: callABIV3TestFunctionDigest,
		RequiresMemDomain:      false,
	})
	if err != nil {
		t.Fatalf("DeriveLogicalCallABIDigestV3: %v", err)
	}
	if withoutMemory == abi.LogicalDigest || abi.LogicalDigest == abi.PhysicalDigest ||
		abi.Digest != abi.PhysicalDigest {
		t.Fatalf("CallABI v3 digest namespaces = %#v", abi)
	}

	tamperedLogical := abi
	tamperedLogical.LogicalDigest = withoutMemory
	if err := ValidateLinuxX64CallABIV3(tamperedLogical); err == nil {
		t.Fatalf("logical identity tamper was accepted")
	}
	tamperedPhysical := abi
	tamperedPhysical.PhysicalDigest = "sha256:" + strings.Repeat("0", 64)
	tamperedPhysical.Digest = tamperedPhysical.PhysicalDigest
	if err := ValidateLinuxX64CallABIV3(tamperedPhysical); err == nil {
		t.Fatalf("physical identity tamper was accepted")
	}
	if _, err := DeriveLogicalCallABIDigestV3(LogicalCallABIRequestV3{
		FunctionContractDigest: "not-a-digest",
	}); err == nil {
		t.Fatalf("malformed semantic function identity was accepted")
	}
}

func TestIRMemoryCallABIV3BindingRejectsIdentityAndSlotSubstitution(t *testing.T) {
	fn := ir.IRFunc{
		Name:                    "app.sum",
		ParamSlots:              4,
		RequiresCallABIDigest:   true,
		CallABIDigest:           "sha256:" + strings.Repeat("a", 64),
		LogicalCallABIDigest:    "sha256:" + strings.Repeat("b", 64),
		RequiresMemDomain:       true,
		MemoryDomainLocal:       0,
		AllocatorAuthorityLocal: 1,
		SourceValueBaseLocal:    2,
	}
	if base, err := IRFunctionSourceValueBaseV3(fn); err != nil || base != 2 {
		t.Fatalf("IR CallABI v3 source base = %d err=%v, want 2", base, err)
	}
	call := ir.IRInstr{
		Kind:                    ir.IRCall,
		Name:                    "app.consume",
		ArgSlots:                2,
		CallABIDigest:           "sha256:" + strings.Repeat("c", 64),
		LogicalCallABIDigest:    "sha256:" + strings.Repeat("d", 64),
		RequiresMemDomain:       true,
		MemoryDomainLocal:       0,
		AllocatorAuthorityLocal: 1,
	}
	if err := ValidateIRCallMemoryBindingV3(fn, call); err != nil {
		t.Fatalf("ValidateIRCallMemoryBindingV3: %v", err)
	}

	tamperedFn := fn
	tamperedFn.CallABIDigest = tamperedFn.LogicalCallABIDigest
	if _, err := IRFunctionSourceValueBaseV3(tamperedFn); err == nil {
		t.Fatalf("physical/logical function digest substitution was accepted")
	}
	tamperedFn = fn
	tamperedFn.MemoryDomainLocal, tamperedFn.AllocatorAuthorityLocal = 1, 0
	if _, err := IRFunctionSourceValueBaseV3(tamperedFn); err == nil {
		t.Fatalf("swapped function memory binding was accepted")
	}
	tamperedFn = fn
	tamperedFn.SourceValueBaseLocal = 3
	if _, err := IRFunctionSourceValueBaseV3(tamperedFn); err == nil {
		t.Fatalf("noncanonical hidden source prefix was accepted")
	}
	tamperedCall := call
	tamperedCall.CallABIDigest = tamperedCall.LogicalCallABIDigest
	if err := ValidateIRCallMemoryBindingV3(fn, tamperedCall); err == nil {
		t.Fatalf("physical/logical call digest substitution was accepted")
	}
	tamperedCall = call
	tamperedCall.AllocatorAuthorityLocal = 0
	if err := ValidateIRCallMemoryBindingV3(fn, tamperedCall); err == nil {
		t.Fatalf("call binding slot substitution was accepted")
	}
}
