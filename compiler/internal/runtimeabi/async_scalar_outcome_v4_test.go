package runtimeabi

import (
	"crypto/sha256"
	"encoding/binary"
	"strings"
	"testing"
)

const asyncScalarOutcomeContractDigestPinV4 = "async-scalar-outcome:sha256:" +
	"43ff81b8c405325ccbd0114f00234bfdfa8d9df392b35e318c007a77370465be"

func TestAsyncScalarOutcomeV4LayoutsExact(t *testing.T) {
	type field struct {
		path   string
		offset uint32
		role   AsyncScalarFieldRoleV4
		guard  string
	}
	want := []struct {
		kind   AsyncScalarCarrierKindV4
		size   uint32
		fields []field
	}{
		{AsyncScalarCarrierIntV4, 8, []field{{"$", 0, AsyncScalarFieldIntV4, ""}}},
		{AsyncScalarCarrierErrorEnumV4, 8, []field{{"$", 0, AsyncScalarFieldOrdinalV4, ""}}},
		{AsyncScalarCarrierOptionalIntV4, 16, []field{
			{"$.some", 0, AsyncScalarFieldIntV4, "$.tag"},
			{"$.tag", 8, AsyncScalarFieldTagV4, ""},
		}},
		{AsyncScalarCarrierBoxIntV4, 8, []field{{"$.value", 0, AsyncScalarFieldIntV4, ""}}},
		{AsyncScalarCarrierBoxOptionalIntV4, 16, []field{
			{"$.value.some", 0, AsyncScalarFieldIntV4, "$.value.tag"},
			{"$.value.tag", 8, AsyncScalarFieldTagV4, ""},
		}},
		{AsyncScalarCarrierGenericOptionalIntV4, 16, []field{
			{"$.some", 0, AsyncScalarFieldIntV4, "$.tag"},
			{"$.tag", 8, AsyncScalarFieldTagV4, ""},
		}},
		{AsyncScalarCarrierGenericIntV4, 8, []field{{"$", 0, AsyncScalarFieldIntV4, ""}}},
	}
	layouts := AsyncScalarCanonicalLayoutsV4()
	if len(layouts) != len(want) {
		t.Fatalf("layouts = %d, want %d", len(layouts), len(want))
	}
	digests := map[string]bool{}
	for i, layout := range layouts {
		row := want[i]
		if err := ValidateAsyncScalarCarrierLayoutV4(layout); err != nil {
			t.Fatalf("%s: %v", row.kind, err)
		}
		if layout.Kind != row.kind || layout.Size != row.size || layout.Align != 8 ||
			layout.SourceSlots != row.size/8 || layout.OwnedLeaves != 0 ||
			layout.ViewLeaves != 0 || layout.AffineLeaves != 0 {
			t.Fatalf("%s: layout = %+v", row.kind, layout)
		}
		if len(layout.Fields) != len(row.fields) {
			t.Fatalf("%s: fields = %+v", row.kind, layout.Fields)
		}
		for j, got := range layout.Fields {
			exp := row.fields[j]
			if got.Path != exp.path || got.Offset != exp.offset || got.Role != exp.role ||
				got.Guard != exp.guard {
				t.Fatalf("%s field %d = %+v, want %+v", row.kind, j, got, exp)
			}
		}
		if digests[layout.Digest] {
			t.Fatalf("%s: duplicate layout digest", row.kind)
		}
		digests[layout.Digest] = true
		if layout.DigestBytes() == ([32]byte{}) {
			t.Fatalf("%s: zero digest bytes", row.kind)
		}
	}
	optional := mustAsyncScalarLayoutV4(t, AsyncScalarCarrierOptionalIntV4, "i32?", 0)
	raw, err := EncodeAsyncScalarCarrierV4(optional, AsyncScalarCarrierValueV4{
		Int: -7, Some: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if binary.LittleEndian.Uint64(raw[0:]) != 0xfffffff9 ||
		binary.LittleEndian.Uint64(raw[8:]) != 1 {
		t.Fatalf("Int? some(-7) bytes = %x", raw)
	}
	none, err := EncodeAsyncScalarCarrierV4(optional, AsyncScalarCarrierValueV4{})
	if err != nil || string(none) != string(make([]byte, 16)) {
		t.Fatalf("Int? none bytes = %x, %v", none, err)
	}
	if value, err := DecodeAsyncScalarCarrierV4(optional, raw); err != nil ||
		value != (AsyncScalarCarrierValueV4{Int: -7, Some: true}) {
		t.Fatalf("decode = %+v, %v", value, err)
	}
	for outcome, wantPresence := range map[AsyncScalarOutcomeV4][2]bool{
		AsyncScalarOutcomeSuccessV4:            {true, false},
		AsyncScalarOutcomeSourceFailedV4:       {false, true},
		AsyncScalarOutcomeConstructionFailedV4: {false, false},
		AsyncScalarOutcomeCancelledV4:          {false, false},
	} {
		result, failure, err := AsyncScalarOutcomeCarrierPresenceV4(outcome)
		if err != nil || [2]bool{result, failure} != wantPresence {
			t.Fatalf("presence(%d) = %v %v %v", outcome, result, failure, err)
		}
	}
	if _, _, err := AsyncScalarOutcomeCarrierPresenceV4(5); err == nil {
		t.Fatal("presence accepted outcome 5")
	}
	if got := AsyncScalarOutcomeContractDigestV4(); got != asyncScalarOutcomeContractDigestPinV4 {
		t.Fatalf("contract digest = %s\nprojection:\n%s", got,
			AsyncScalarOutcomeContractProjectionV4())
	}
	if AsyncScalarOutcomeStatusV4 != "UNSELECTED_CONTRACT" ||
		AsyncScalarOutcomeSelectionV4 != "NONE" {
		t.Fatal("scalar outcome contract is not unselected")
	}
}

func mustAsyncScalarLayoutV4(
	t *testing.T,
	kind AsyncScalarCarrierKindV4,
	typeName string,
	caseCount uint32,
) AsyncScalarCarrierLayoutV4 {
	t.Helper()
	layout, err := NewAsyncScalarCarrierLayoutV4(kind, typeName, caseCount)
	if err != nil {
		t.Fatal(err)
	}
	return layout
}

func asyncScalarContractV4(t *testing.T, kind AsyncScalarCarrierKindV4,
	throwing bool) AsyncScalarCandidateContractV4 {
	t.Helper()
	contract := AsyncScalarCandidateContractV4{
		Result:           mustAsyncScalarLayoutV4(t, kind, "i32?", 0),
		ResultDescriptor: sha256.Sum256([]byte("result")),
	}
	if throwing {
		failure := mustAsyncScalarLayoutV4(t, AsyncScalarCarrierErrorEnumV4, "AsyncErr", 2)
		contract.Error = &failure
		contract.ErrorDescriptor = sha256.Sum256([]byte("error"))
	}
	return contract
}

type asyncScalarMutationV4 struct {
	name   string
	family string
	mutate func([]byte) []byte
}

func asyncScalarPut32V4(offset int, value uint32) func([]byte) []byte {
	return func(raw []byte) []byte {
		binary.LittleEndian.PutUint32(raw[offset:], value)
		return raw
	}
}

func asyncScalarPut64V4(offset int, value uint64) func([]byte) []byte {
	return func(raw []byte) []byte {
		binary.LittleEndian.PutUint64(raw[offset:], value)
		return raw
	}
}

func asyncScalarFlipV4(offset int) func([]byte) []byte {
	return func(raw []byte) []byte {
		raw[offset] ^= 0x01
		return raw
	}
}

func TestAsyncScalarOutcomeV4RejectsEveryMutation(t *testing.T) {
	counts := map[string]int{}
	contract := asyncScalarContractV4(t, AsyncScalarCarrierOptionalIntV4, true)
	success, err := EncodeAsyncScalarCandidateV4(contract, AsyncScalarCandidateV4{
		Outcome: AsyncScalarOutcomeSuccessV4, OwnerHandle: 3, TaskGeneration: 9,
		Carrier: mustAsyncScalarCarrierV4(t, contract.Result, AsyncScalarCarrierValueV4{}),
	})
	if err != nil {
		t.Fatal(err)
	}
	failed, err := EncodeAsyncScalarCandidateV4(contract, AsyncScalarCandidateV4{
		Outcome: AsyncScalarOutcomeSourceFailedV4, OwnerHandle: 3, TaskGeneration: 9,
		Carrier: mustAsyncScalarCarrierV4(t, *contract.Error,
			AsyncScalarCarrierValueV4{Ordinal: 1}),
	})
	if err != nil {
		t.Fatal(err)
	}
	cancelled, err := EncodeAsyncScalarCandidateV4(contract, AsyncScalarCandidateV4{
		Outcome: AsyncScalarOutcomeCancelledV4, OwnerHandle: 3, TaskGeneration: 9,
		Detail: 0x10,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(success) != 224 || len(failed) != 216 || len(cancelled) != 208 {
		t.Fatalf("candidate sizes = %d %d %d", len(success), len(failed), len(cancelled))
	}
	carrierMutations := []asyncScalarMutationV4{
		{"abi", "header", asyncScalarPut32V4(AsyncScalarCandidateABIOffsetV4, 3)},
		{"header_bytes", "header",
			asyncScalarPut32V4(AsyncScalarCandidateHeaderBytesOffsetV4, 200)},
		{"outcome_unknown", "header", asyncScalarPut32V4(AsyncScalarCandidateOutcomeOffsetV4, 5)},
		{"outcome_zero", "header", asyncScalarPut32V4(AsyncScalarCandidateOutcomeOffsetV4, 0)},
		{"outcome_cancel_relabel", "header",
			asyncScalarPut32V4(AsyncScalarCandidateOutcomeOffsetV4, 4)},
		{"owner_zero", "header", asyncScalarPut64V4(AsyncScalarCandidateOwnerHandleOffsetV4, 0)},
		{"generation_zero", "header",
			asyncScalarPut64V4(AsyncScalarCandidateTaskGenerationOffsetV4, 0)},
		{"detail_nonzero", "header", asyncScalarPut64V4(AsyncScalarCandidateDetailOffsetV4, 1)},
		{"carrier_offset", "offset",
			asyncScalarPut32V4(AsyncScalarCandidateCarrierOffsetOffsetV4, 216)},
		{"transfer_offset", "offset",
			asyncScalarPut32V4(AsyncScalarCandidateTransferRowOffsetV4, 208)},
		{"lease_offset", "offset", asyncScalarPut32V4(AsyncScalarCandidateLeaseRowOffsetV4, 0)},
		{"transfer_count", "offset",
			asyncScalarPut32V4(AsyncScalarCandidateTransferCountOffsetV4, 1)},
		{"lease_count", "offset", asyncScalarPut32V4(AsyncScalarCandidateLeaseCountOffsetV4, 1)},
		{"carrier_bytes", "size", asyncScalarPut32V4(AsyncScalarCandidateCarrierBytesOffsetV4, 24)},
		{"total_bytes", "size", asyncScalarPut64V4(AsyncScalarCandidateTotalBytesOffsetV4, 208)},
		{"truncated", "size", func(raw []byte) []byte { return raw[:len(raw)-8] }},
		{"trailing", "size", func(raw []byte) []byte { return append(raw, make([]byte, 8)...) }},
		{"short_header", "size", func(raw []byte) []byte { return raw[:100] }},
		{"reserved32", "reserved", asyncScalarPut32V4(AsyncScalarCandidateReserved32OffsetV4, 1)},
		{"reserved64", "reserved", asyncScalarPut64V4(AsyncScalarCandidateReserved64OffsetV4, 1)},
		{"result_descriptor", "digest",
			asyncScalarFlipV4(AsyncScalarCandidateResultDescriptorOffsetV4)},
		{"error_descriptor", "digest",
			asyncScalarFlipV4(AsyncScalarCandidateErrorDescriptorOffsetV4 + 31)},
		{"transfer_plan", "digest", asyncScalarFlipV4(AsyncScalarCandidateTransferPlanOffsetV4)},
		{"carrier_layout", "digest",
			asyncScalarFlipV4(AsyncScalarCandidateCarrierLayoutOffsetV4 + 7)},
	}
	successOnly := []asyncScalarMutationV4{
		{"tag_two", "tag", asyncScalarPut64V4(216, 2)},
		{"tag_high", "tag", asyncScalarPut64V4(216, 1<<40)},
		{"none_payload", "inactive_byte", asyncScalarPut64V4(208, 5)},
		{"none_payload_high", "inactive_byte", asyncScalarFlipV4(215)},
		{"payload_high_bits", "inactive_byte", func(raw []byte) []byte {
			binary.LittleEndian.PutUint64(raw[208:], 1<<32|1)
			binary.LittleEndian.PutUint64(raw[216:], 1)
			return raw
		}},
	}
	failedOnly := []asyncScalarMutationV4{
		{"ordinal_out_of_range", "tag", asyncScalarPut64V4(208, 2)},
		{"ordinal_high_bits", "inactive_byte", asyncScalarFlipV4(212)},
		{"failure_as_success", "header",
			asyncScalarPut32V4(AsyncScalarCandidateOutcomeOffsetV4, 1)},
	}
	cancelMutations := []asyncScalarMutationV4{
		{"cancel_detail_zero", "header", asyncScalarPut64V4(AsyncScalarCandidateDetailOffsetV4, 0)},
		{"cancel_layout_digest", "digest",
			asyncScalarFlipV4(AsyncScalarCandidateCarrierLayoutOffsetV4)},
		{"cancel_transfer_plan", "digest",
			asyncScalarFlipV4(AsyncScalarCandidateTransferPlanOffsetV4 + 3)},
		{"cancel_carrier_offset", "offset",
			asyncScalarPut32V4(AsyncScalarCandidateCarrierOffsetOffsetV4, 208)},
		{"cancel_carrier_bytes", "size",
			asyncScalarPut32V4(AsyncScalarCandidateCarrierBytesOffsetV4, 16)},
		{"cancel_total", "size", asyncScalarPut64V4(AsyncScalarCandidateTotalBytesOffsetV4, 224)},
		{"cancel_trailing", "size", func(raw []byte) []byte {
			return append(raw, make([]byte, 16)...)
		}},
		{"cancel_reserved64", "reserved",
			asyncScalarPut64V4(AsyncScalarCandidateReserved64OffsetV4, 1)},
		{"cancel_as_success", "header", asyncScalarPut32V4(AsyncScalarCandidateOutcomeOffsetV4, 1)},
	}
	run := func(base []byte, mutations []asyncScalarMutationV4, label string) {
		for _, mutation := range mutations {
			raw := mutation.mutate(append([]byte(nil), base...))
			if _, err := ValidateAsyncScalarCandidateV4(contract, raw); err == nil {
				t.Fatalf("%s/%s accepted", label, mutation.name)
			}
			counts[mutation.family]++
		}
	}
	run(success, carrierMutations, "success")
	run(success, successOnly, "success")
	run(failed, carrierMutations, "source_failed")
	run(failed, failedOnly, "source_failed")
	run(cancelled, cancelMutations, "cancelled")
	nonthrowing := asyncScalarContractV4(t, AsyncScalarCarrierOptionalIntV4, false)
	if _, err := ValidateAsyncScalarCandidateV4(nonthrowing, failed); err == nil {
		t.Fatal("nonthrowing contract accepted source_failed")
	}
	counts["digest"]++

	layoutMutations := map[string]func(*AsyncScalarCarrierLayoutV4){
		"offset":   func(l *AsyncScalarCarrierLayoutV4) { l.Fields[1].Offset = 4 },
		"size":     func(l *AsyncScalarCarrierLayoutV4) { l.Size = 24 },
		"align":    func(l *AsyncScalarCarrierLayoutV4) { l.Align = 4 },
		"slots":    func(l *AsyncScalarCarrierLayoutV4) { l.SourceSlots = 1 },
		"tag_role": func(l *AsyncScalarCarrierLayoutV4) { l.Fields[1].Role = "int_i32" },
		"tag_first": func(l *AsyncScalarCarrierLayoutV4) {
			l.Fields[0], l.Fields[1] = l.Fields[1], l.Fields[0]
		},
		"guard":         func(l *AsyncScalarCarrierLayoutV4) { l.Fields[0].Guard = "" },
		"owned_sidecar": func(l *AsyncScalarCarrierLayoutV4) { l.OwnedLeaves = 1 },
		"view_sidecar":  func(l *AsyncScalarCarrierLayoutV4) { l.ViewLeaves = 1 },
		"affine":        func(l *AsyncScalarCarrierLayoutV4) { l.AffineLeaves = 1 },
		"case_count":    func(l *AsyncScalarCarrierLayoutV4) { l.CaseCount = 1 },
		"schema":        func(l *AsyncScalarCarrierLayoutV4) { l.Schema = "v3" },
		"kind": func(l *AsyncScalarCarrierLayoutV4) {
			l.Kind = AsyncScalarCarrierBoxOptionalIntV4
		},
		"digest": func(l *AsyncScalarCarrierLayoutV4) { l.Digest = strings.Repeat("0", 64) },
		"extra_field": func(l *AsyncScalarCarrierLayoutV4) {
			l.Fields = append(l.Fields, AsyncScalarCarrierFieldV4{Path: "$.pad", Offset: 16})
		},
	}
	for name, mutate := range layoutMutations {
		layout := mustAsyncScalarLayoutV4(t, AsyncScalarCarrierOptionalIntV4, "i32?", 0)
		layout.Fields = append([]AsyncScalarCarrierFieldV4(nil), layout.Fields...)
		mutate(&layout)
		if err := ValidateAsyncScalarCarrierLayoutV4(layout); err == nil {
			t.Fatalf("layout mutation %s accepted", name)
		}
		counts["layout"]++
	}
	contractMutations := map[string]func(*AsyncScalarCandidateContractV4){
		"zero_result_descriptor": func(c *AsyncScalarCandidateContractV4) {
			c.ResultDescriptor = [32]byte{}
		},
		"zero_error_descriptor": func(c *AsyncScalarCandidateContractV4) {
			c.ErrorDescriptor = [32]byte{}
		},
		"nonthrowing_error_descriptor": func(c *AsyncScalarCandidateContractV4) {
			c.Error = nil
		},
		"error_not_enum": func(c *AsyncScalarCandidateContractV4) {
			layout := c.Result
			c.Error = &layout
		},
		"result_is_enum": func(c *AsyncScalarCandidateContractV4) { c.Result = *c.Error },
	}
	for name, mutate := range contractMutations {
		c := asyncScalarContractV4(t, AsyncScalarCarrierOptionalIntV4, true)
		mutate(&c)
		if err := ValidateAsyncScalarCandidateContractV4(c); err == nil {
			t.Fatalf("contract mutation %s accepted", name)
		}
		counts["contract"]++
	}
	encodeRefusals := []AsyncScalarCandidateV4{
		{Outcome: AsyncScalarOutcomeCancelledV4, OwnerHandle: 1, TaskGeneration: 1,
			Detail: 1, Carrier: make([]byte, 16)},
		{Outcome: AsyncScalarOutcomeSuccessV4, OwnerHandle: 1, TaskGeneration: 1,
			Carrier: make([]byte, 8)},
		{Outcome: AsyncScalarOutcomeConstructionFailedV4, OwnerHandle: 1, TaskGeneration: 1},
	}
	for i, candidate := range encodeRefusals {
		if _, err := EncodeAsyncScalarCandidateV4(contract, candidate); err == nil {
			t.Fatalf("encode refusal %d accepted", i)
		}
		counts["encode"]++
	}
	intLayout := mustAsyncScalarLayoutV4(t, AsyncScalarCarrierIntV4, "i32", 0)
	if _, err := EncodeAsyncScalarCarrierV4(intLayout,
		AsyncScalarCarrierValueV4{Some: true}); err == nil {
		t.Fatal("Int carrier accepted an optional tag")
	}
	if _, err := EncodeAsyncScalarCarrierV4(contract.Result,
		AsyncScalarCarrierValueV4{Int: 4}); err == nil {
		t.Fatal("none carrier accepted a payload")
	}
	counts["encode"] += 2
	total := 0
	for _, family := range []string{"header", "offset", "size", "tag", "inactive_byte",
		"reserved", "digest", "layout", "contract", "encode"} {
		if counts[family] == 0 {
			t.Fatalf("mutation family %s has no case", family)
		}
		total += counts[family]
		t.Logf("mutation family %s rejected %d/%d", family, counts[family], counts[family])
	}
	t.Logf("runtimeabi mutations rejected %d/%d", total, total)
}

func mustAsyncScalarCarrierV4(
	t *testing.T,
	layout AsyncScalarCarrierLayoutV4,
	value AsyncScalarCarrierValueV4,
) []byte {
	t.Helper()
	raw, err := EncodeAsyncScalarCarrierV4(layout, value)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}
