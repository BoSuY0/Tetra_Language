package runtimeabi

import (
	"bytes"
	"encoding/binary"
	"strings"
	"testing"
)

const asyncSliceU8LayoutDigestPinV3 = "async-slice-u8-carrier:sha256:" +
	"78c131923a94b39e003999362434800ed7ee77fc7227efdfaf4b6e0ef0c10778"

type (
	sliceCandV3  = AsyncSliceU8CandidateV3
	sliceRulesV3 = AsyncSliceU8OutcomeRulesV3
)

func asyncSliceU8SuccessV3(t *testing.T) AsyncSliceU8CandidateV3 {
	t.Helper()
	descriptor, plan, err := AsyncSliceU8DigestsV3()
	if err != nil {
		t.Fatal(err)
	}
	return AsyncSliceU8CandidateV3{
		Outcome:          AsyncSliceU8OutcomeSuccessV3,
		OwnerHandle:      7,
		Generation:       0x1122334455667788,
		ResultDescriptor: descriptor,
		TransferPlan:     plan,
		Carrier:          AsyncSliceU8CarrierV3{Pointer: 0x7f0000001000, Length: 3, Token: 0x51},
	}
}

func asyncSliceU8EnvelopeFixtureV3() AsyncSliceU8EnvelopeV3 {
	carrier := AsyncSliceU8CarrierV3{Pointer: 0x7f0000001000, Length: 3, Token: 0x51}
	return AsyncSliceU8EnvelopeV3{
		Generation: 0x1122334455667788,
		Entry: AsyncSliceU8TransferEntryV3{
			Token: carrier.Token, Pointer: carrier.Pointer, Domain: 0xd0, Authority: 0xa0,
			Logical: carrier.Length,
		},
		Carrier: carrier,
	}
}

func TestAsyncSliceU8CarrierV3LayoutExact(t *testing.T) {
	layout, err := NewAsyncSliceU8CarrierLayoutV3()
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateAsyncSliceU8CarrierLayoutV3(layout); err != nil {
		t.Fatal(err)
	}
	if layout.Digest != asyncSliceU8LayoutDigestPinV3 {
		t.Fatalf("layout digest = %s, want pinned %s", layout.Digest,
			asyncSliceU8LayoutDigestPinV3)
	}
	if layout.Status != "UNSELECTED_CONTRACT" || layout.Selection != "NONE" {
		t.Fatalf("layout status/selection = %s/%s", layout.Status, layout.Selection)
	}
	abi, err := BuildTaskOwnedEntryABIV2("[]u8")
	if err != nil {
		t.Fatal(err)
	}
	if layout.ResultDescriptorDigest != abi.ResultDescriptorDigest ||
		layout.TransferPlanDigest != abi.TransferPlanDigest {
		t.Fatal("layout digests are not the v2 owned []u8 entry digests")
	}
	if abi.EnvelopeBytes != AsyncSliceU8ReserveBytesV3 {
		t.Fatalf("v2 envelope = %d, want 136", abi.EnvelopeBytes)
	}
	envelope, err := TaskResultEnvelopeBytesV2(1, AsyncSliceU8CarrierBytesV3)
	if err != nil || envelope != AsyncSliceU8ReserveBytesV3 {
		t.Fatalf("v2 envelope bytes = %d, %v", envelope, err)
	}
	if TaskResultTransportV2SpanOffsetFor(1) != AsyncSliceU8EnvelopeResultOffsetV3 {
		t.Fatal("result span is not 112")
	}
	exact := []struct {
		name      string
		got, want int
	}{
		{"carrier", AsyncSliceU8CarrierBytesV3, 24},
		{"entry", AsyncSliceU8TransferEntryBytesV3, 48},
		{"reserve", AsyncSliceU8ReserveBytesV3, 136},
		{"candidate", AsyncSliceU8CandidateBytesV3, 128},
		{"tail", int(layout.TailBytes), 8},
		{"max", AsyncSliceU8CarrierMaxBytesV3, 8388608},
	}
	for _, row := range exact {
		if row.got != row.want {
			t.Fatalf("%s = %d, want %d", row.name, row.got, row.want)
		}
	}
	groups := []struct {
		name   string
		fields []AsyncSliceU8FieldV3
		total  uint32
	}{
		{"carrier", layout.CarrierFields, 24},
		{"entry", layout.EntryFields, 48},
		{"candidate", layout.CandidateFields, 136},
		{"envelope", layout.EnvelopeFields, 136},
	}
	for _, group := range groups {
		next := uint32(0)
		for _, field := range group.fields {
			if field.Offset != next {
				t.Fatalf("%s.%s offset = %d, want %d", group.name, field.Name,
					field.Offset, next)
			}
			next += field.Size
		}
		if next != group.total {
			t.Fatalf("%s covers %d bytes, want %d", group.name, next, group.total)
		}
	}

	candidate := asyncSliceU8SuccessV3(t)
	raw, err := EncodeAsyncSliceU8CandidateV3(candidate, AsyncSliceU8OutcomeRulesV3{})
	if err != nil {
		t.Fatal(err)
	}
	want := make([]byte, 136)
	le := binary.LittleEndian
	le.PutUint32(want[0:], 3)
	le.PutUint32(want[4:], 128)
	le.PutUint32(want[8:], 1)
	le.PutUint64(want[16:], 7)
	le.PutUint64(want[24:], 0x1122334455667788)
	copy(want[32:], candidate.ResultDescriptor[:])
	copy(want[64:], candidate.TransferPlan[:])
	le.PutUint64(want[96:], 0x7f0000001000)
	le.PutUint64(want[104:], 3)
	le.PutUint64(want[112:], 0x51)
	if !bytes.Equal(raw, want) {
		t.Fatalf("candidate bytes differ:\n got %x\nwant %x", raw, want)
	}
	decoded, err := DecodeAsyncSliceU8CandidateV3(raw, AsyncSliceU8OutcomeRulesV3{})
	if err != nil || decoded != candidate {
		t.Fatalf("candidate round trip = %+v, %v", decoded, err)
	}

	fixture := asyncSliceU8EnvelopeFixtureV3()
	rawEnvelope, err := EncodeAsyncSliceU8EnvelopeV3(fixture)
	if err != nil {
		t.Fatal(err)
	}
	wantEnvelope := make([]byte, 136)
	le.PutUint32(wantEnvelope[0:], 2)
	le.PutUint32(wantEnvelope[4:], 1)
	le.PutUint32(wantEnvelope[8:], 1)
	le.PutUint64(wantEnvelope[16:], 24)
	le.PutUint64(wantEnvelope[24:], 3)
	le.PutUint64(wantEnvelope[32:], 0x1122334455667788)
	le.PutUint64(wantEnvelope[40:], 112)
	le.PutUint64(wantEnvelope[64:], 0x51)
	le.PutUint64(wantEnvelope[72:], 0x7f0000001000)
	le.PutUint64(wantEnvelope[80:], 0xd0)
	le.PutUint64(wantEnvelope[88:], 0xa0)
	le.PutUint64(wantEnvelope[96:], 3)
	le.PutUint64(wantEnvelope[112:], 0x7f0000001000)
	le.PutUint64(wantEnvelope[120:], 3)
	le.PutUint64(wantEnvelope[128:], 0x51)
	if !bytes.Equal(rawEnvelope, wantEnvelope) {
		t.Fatalf("envelope bytes differ:\n got %x\nwant %x", rawEnvelope, wantEnvelope)
	}
	back, err := DecodeAsyncSliceU8EnvelopeV3(rawEnvelope)
	if err != nil || back != fixture {
		t.Fatalf("envelope round trip = %+v, %v", back, err)
	}
	carrierBytes, err := EncodeAsyncSliceU8CarrierV3(fixture.Carrier)
	if err != nil || !bytes.Equal(carrierBytes, wantEnvelope[112:]) {
		t.Fatalf("carrier bytes = %x, %v", carrierBytes, err)
	}

	nonsuccess := []struct {
		outcome AsyncSliceU8OutcomeV3
		detail  uint64
		rules   AsyncSliceU8OutcomeRulesV3
	}{
		{AsyncSliceU8OutcomeSourceFailedV3, 1, AsyncSliceU8OutcomeRulesV3{true, 2}},
		{AsyncSliceU8OutcomeConstructionFailedV3,
			PackMemoryRuntimeV2Status(MemoryRuntimeV2StatusResourceExhausted, 0),
			AsyncSliceU8OutcomeRulesV3{}},
		{AsyncSliceU8OutcomeConstructionFailedV3,
			PackMemoryRuntimeV2Status(MemoryRuntimeV2StatusBudgetExceeded, 0),
			AsyncSliceU8OutcomeRulesV3{}},
		{AsyncSliceU8OutcomeConstructionFailedV3,
			PackMemoryRuntimeV2Status(MemoryRuntimeV2StatusOSError, 12),
			AsyncSliceU8OutcomeRulesV3{}},
		{AsyncSliceU8OutcomeConstructionFailedV3,
			PackMemoryRuntimeV2Status(MemoryRuntimeV2StatusOSError, 1<<31-1),
			AsyncSliceU8OutcomeRulesV3{}},
	}
	for cause := TaskCancelRequestedV1; cause <= TaskCancelRuntimeShutdownV1; cause++ {
		nonsuccess = append(nonsuccess, struct {
			outcome AsyncSliceU8OutcomeV3
			detail  uint64
			rules   AsyncSliceU8OutcomeRulesV3
		}{AsyncSliceU8OutcomeCancelledV3, uint64(cause), AsyncSliceU8OutcomeRulesV3{}})
	}
	for _, row := range nonsuccess {
		value := candidate
		value.Outcome, value.Detail, value.Carrier = row.outcome, row.detail,
			AsyncSliceU8CarrierV3{}
		raw, err := EncodeAsyncSliceU8CandidateV3(value, row.rules)
		if err != nil {
			t.Fatalf("outcome %d: %v", row.outcome, err)
		}
		if !asyncSliceU8AllZeroV3(raw[96:120]) || !asyncSliceU8AllZeroV3(raw[128:]) {
			t.Fatalf("outcome %d writes a carrier or tail byte", row.outcome)
		}
	}
}

func TestAsyncSliceU8CarrierV3RejectsEveryMutation(t *testing.T) {
	counts := map[string]int{}
	expectReject := func(family, name string, err error) {
		t.Helper()
		if err == nil {
			t.Fatalf("%s mutation %s was accepted", family, name)
		}
		counts[family]++
	}
	layout, err := NewAsyncSliceU8CarrierLayoutV3()
	if err != nil {
		t.Fatal(err)
	}
	cloneLayout := func() AsyncSliceU8CarrierLayoutV3 {
		next := layout
		next.CarrierFields = append([]AsyncSliceU8FieldV3(nil), layout.CarrierFields...)
		next.EntryFields = append([]AsyncSliceU8FieldV3(nil), layout.EntryFields...)
		next.CandidateFields = append([]AsyncSliceU8FieldV3(nil), layout.CandidateFields...)
		next.EnvelopeFields = append([]AsyncSliceU8FieldV3(nil), layout.EnvelopeFields...)
		return next
	}
	fieldGroups := func(l *AsyncSliceU8CarrierLayoutV3) [][]AsyncSliceU8FieldV3 {
		return [][]AsyncSliceU8FieldV3{l.CarrierFields, l.EntryFields, l.CandidateFields,
			l.EnvelopeFields}
	}
	// Offset: every field offset, with and without a replayed digest.
	for g, group := range fieldGroups(&layout) {
		for i := range group {
			for _, resign := range []bool{false, true} {
				next := cloneLayout()
				fieldGroups(&next)[g][i].Offset += 8
				if resign {
					next.Digest = asyncSliceU8LayoutDigestV3(next)
				}
				expectReject("offset", group[i].Name,
					ValidateAsyncSliceU8CarrierLayoutV3(next))
			}
		}
	}
	// Size: every field size and every layout byte count.
	for g, group := range fieldGroups(&layout) {
		for i := range group {
			next := cloneLayout()
			fieldGroups(&next)[g][i].Size++
			next.Digest = asyncSliceU8LayoutDigestV3(next)
			expectReject("size", group[i].Name, ValidateAsyncSliceU8CarrierLayoutV3(next))
		}
	}
	for name, mutate := range map[string]func(*AsyncSliceU8CarrierLayoutV3){
		"carrier_bytes":   func(l *AsyncSliceU8CarrierLayoutV3) { l.CarrierBytes = 16 },
		"align":           func(l *AsyncSliceU8CarrierLayoutV3) { l.Align = 4 },
		"entry_bytes":     func(l *AsyncSliceU8CarrierLayoutV3) { l.EntryBytes = 40 },
		"entry_count":     func(l *AsyncSliceU8CarrierLayoutV3) { l.EntryCount = 2 },
		"reserve_bytes":   func(l *AsyncSliceU8CarrierLayoutV3) { l.ReserveBytes = 128 },
		"candidate_bytes": func(l *AsyncSliceU8CarrierLayoutV3) { l.CandidateBytes = 136 },
		"tail_bytes":      func(l *AsyncSliceU8CarrierLayoutV3) { l.TailBytes = 0 },
		"max_length":      func(l *AsyncSliceU8CarrierLayoutV3) { l.MaxLength++ },
		"field_dropped": func(l *AsyncSliceU8CarrierLayoutV3) {
			l.CandidateFields = l.CandidateFields[:len(l.CandidateFields)-1]
		},
	} {
		next := cloneLayout()
		mutate(&next)
		next.Digest = asyncSliceU8LayoutDigestV3(next)
		expectReject("size", name, ValidateAsyncSliceU8CarrierLayoutV3(next))
	}
	for _, size := range []int{0, 23, 25, 48} {
		_, err := DecodeAsyncSliceU8CarrierV3(make([]byte, size))
		expectReject("size", "carrier_buffer", err)
	}
	for _, size := range []int{0, 128, 135, 137, 144} {
		_, err := DecodeAsyncSliceU8CandidateV3(make([]byte, size), AsyncSliceU8OutcomeRulesV3{})
		expectReject("size", "candidate_buffer", err)
		_, err = DecodeAsyncSliceU8EnvelopeV3(make([]byte, size))
		expectReject("size", "envelope_buffer", err)
	}
	// Digest: layout digest, schema words and every candidate digest byte.
	for name, mutate := range map[string]func(*AsyncSliceU8CarrierLayoutV3){
		"digest_text":  func(l *AsyncSliceU8CarrierLayoutV3) { l.Digest += "0" },
		"digest_stale": func(l *AsyncSliceU8CarrierLayoutV3) { l.Schema += ".x" },
		"result_descriptor": func(l *AsyncSliceU8CarrierLayoutV3) {
			l.ResultDescriptorDigest += "0"
		},
		"transfer_plan": func(l *AsyncSliceU8CarrierLayoutV3) { l.TransferPlanDigest = "" },
	} {
		next := cloneLayout()
		mutate(&next)
		expectReject("digest", name, ValidateAsyncSliceU8CarrierLayoutV3(next))
	}
	for name, mutate := range map[string]func(*AsyncSliceU8CarrierLayoutV3){
		"status":    func(l *AsyncSliceU8CarrierLayoutV3) { l.Status = "SELECTED" },
		"selection": func(l *AsyncSliceU8CarrierLayoutV3) { l.Selection = "DEFAULT" },
		"type":      func(l *AsyncSliceU8CarrierLayoutV3) { l.TypeName = "[]i32" },
		"rule":      func(l *AsyncSliceU8CarrierLayoutV3) { l.EntryFields[5].Rule = "any" },
	} {
		next := cloneLayout()
		mutate(&next)
		next.Digest = asyncSliceU8LayoutDigestV3(next)
		expectReject("digest", name, ValidateAsyncSliceU8CarrierLayoutV3(next))
	}
	success := asyncSliceU8SuccessV3(t)
	rules := AsyncSliceU8OutcomeRulesV3{}
	raw, err := EncodeAsyncSliceU8CandidateV3(success, rules)
	if err != nil {
		t.Fatal(err)
	}
	for offset := 32; offset < 96; offset++ {
		next := append([]byte(nil), raw...)
		next[offset] ^= 0x01
		_, err := DecodeAsyncSliceU8CandidateV3(next, rules)
		expectReject("digest", "candidate_digest_byte", err)
	}
	// Reserve tail: every one of the final eight bytes.
	for offset := 128; offset < 136; offset++ {
		next := append([]byte(nil), raw...)
		next[offset] = 0x80
		_, err := DecodeAsyncSliceU8CandidateV3(next, rules)
		expectReject("tail", "reserve_tail_byte", err)
	}
	// Token: zero tokens, entry mismatches and envelope token bytes.
	{
		value := success
		value.Carrier.Token = 0
		_, err := EncodeAsyncSliceU8CandidateV3(value, rules)
		expectReject("token", "candidate_token_zero", err)
		next := append([]byte(nil), raw...)
		binary.LittleEndian.PutUint64(next[112:], 0)
		_, err = DecodeAsyncSliceU8CandidateV3(next, rules)
		expectReject("token", "decoded_token_zero", err)
		_, err = EncodeAsyncSliceU8CarrierV3(AsyncSliceU8CarrierV3{Pointer: 1, Length: 1})
		expectReject("token", "carrier_token_zero", err)
	}
	fixture := asyncSliceU8EnvelopeFixtureV3()
	rawEnvelope, err := EncodeAsyncSliceU8EnvelopeV3(fixture)
	if err != nil {
		t.Fatal(err)
	}
	for name, offset := range map[string]int{"entry_token": 64, "result_token": 128} {
		for bit := 0; bit < 8; bit++ {
			next := append([]byte(nil), rawEnvelope...)
			next[offset+bit] ^= 0x01
			_, err := DecodeAsyncSliceU8EnvelopeV3(next)
			expectReject("token", name, err)
		}
	}
	for name, mutate := range map[string]func(*AsyncSliceU8EnvelopeV3){
		"entry_token":   func(e *AsyncSliceU8EnvelopeV3) { e.Entry.Token++ },
		"carrier_token": func(e *AsyncSliceU8EnvelopeV3) { e.Carrier.Token++ },
		"both_zero": func(e *AsyncSliceU8EnvelopeV3) {
			e.Entry.Token, e.Carrier.Token = 0, 0
		},
	} {
		next := fixture
		mutate(&next)
		_, err := EncodeAsyncSliceU8EnvelopeV3(next)
		expectReject("token", name, err)
	}
	// Field values: candidate header and outcome rules.
	candidateMutations := map[string]func(*sliceCandV3, *sliceRulesV3){
		"owner_zero":     func(c *sliceCandV3, _ *sliceRulesV3) { c.OwnerHandle = 0 },
		"owner_overflow": func(c *sliceCandV3, _ *sliceRulesV3) { c.OwnerHandle = 4097 },
		"generation":     func(c *sliceCandV3, _ *sliceRulesV3) { c.Generation = 0 },
		"empty":          func(c *sliceCandV3, _ *sliceRulesV3) { c.Carrier.Length = 0 },
		"too_long":       func(c *sliceCandV3, _ *sliceRulesV3) { c.Carrier.Length = 8388609 },
		"pointer_zero":   func(c *sliceCandV3, _ *sliceRulesV3) { c.Carrier.Pointer = 0 },
		"pointer_wrap": func(c *sliceCandV3, _ *sliceRulesV3) {
			c.Carrier.Pointer = ^uint64(0)
		},
		"success_detail": func(c *sliceCandV3, _ *sliceRulesV3) { c.Detail = 1 },
		"outcome_zero":   func(c *sliceCandV3, _ *sliceRulesV3) { c.Outcome = 0 },
		"outcome_five":   func(c *sliceCandV3, _ *sliceRulesV3) { c.Outcome = 5 },
		"source_failed_nonthrowing": func(c *sliceCandV3, _ *sliceRulesV3) {
			c.Outcome, c.Carrier = AsyncSliceU8OutcomeSourceFailedV3, AsyncSliceU8CarrierV3{}
		},
		"source_failed_case": func(c *sliceCandV3, r *sliceRulesV3) {
			c.Outcome, c.Carrier, c.Detail = AsyncSliceU8OutcomeSourceFailedV3,
				AsyncSliceU8CarrierV3{}, 2
			*r = AsyncSliceU8OutcomeRulesV3{Throwing: true, ErrorCases: 2}
		},
		"source_failed_result": func(c *sliceCandV3, r *sliceRulesV3) {
			c.Outcome = AsyncSliceU8OutcomeSourceFailedV3
			*r = AsyncSliceU8OutcomeRulesV3{Throwing: true, ErrorCases: 2}
		},
		"rules_inconsistent": func(_ *sliceCandV3, r *sliceRulesV3) {
			*r = AsyncSliceU8OutcomeRulesV3{Throwing: true}
		},
		"construction_result": func(c *sliceCandV3, _ *sliceRulesV3) {
			c.Outcome, c.Detail = AsyncSliceU8OutcomeConstructionFailedV3,
				PackMemoryRuntimeV2Status(MemoryRuntimeV2StatusResourceExhausted, 0)
		},
		"construction_detail": func(c *sliceCandV3, _ *sliceRulesV3) {
			c.Outcome, c.Carrier = AsyncSliceU8OutcomeConstructionFailedV3,
				AsyncSliceU8CarrierV3{}
		},
		"cancel_result": func(c *sliceCandV3, _ *sliceRulesV3) {
			c.Outcome, c.Detail = AsyncSliceU8OutcomeCancelledV3, 1
		},
		"cancel_detail": func(c *sliceCandV3, _ *sliceRulesV3) {
			c.Outcome, c.Carrier = AsyncSliceU8OutcomeCancelledV3, AsyncSliceU8CarrierV3{}
		},
		"cancel_partial_token": func(c *sliceCandV3, _ *sliceRulesV3) {
			c.Outcome, c.Detail = AsyncSliceU8OutcomeCancelledV3, 1
			c.Carrier = AsyncSliceU8CarrierV3{Token: 9}
		},
	}
	// Closed detail sets: every out-of-set cancel cause and Memory status.
	for name, detail := range map[string]uint64{
		"cancel_cause_none":    uint64(TaskCancelNoneV1),
		"cancel_cause_8":       uint64(TaskCancelRuntimeShutdownV1) + 1,
		"cancel_cause_ffff":    0xffff,
		"cancel_cause_high":    1<<32 | uint64(TaskCancelRequestedV1),
		"cancel_cause_max":     ^uint64(0),
		"construction_ok":      PackMemoryRuntimeV2Status(MemoryRuntimeV2StatusOK, 0),
		"construction_invalid": PackMemoryRuntimeV2Status(MemoryRuntimeV2StatusInvalidArgument, 0),
		"construction_closed":  PackMemoryRuntimeV2Status(MemoryRuntimeV2StatusDomainClosed, 0),
		"construction_busy":    PackMemoryRuntimeV2Status(MemoryRuntimeV2StatusBusy, 0),
		"construction_stale":   PackMemoryRuntimeV2Status(MemoryRuntimeV2StatusStaleHandle, 0),
		"construction_exhausted_detail": PackMemoryRuntimeV2Status(
			MemoryRuntimeV2StatusResourceExhausted, 1),
		"construction_budget_detail": PackMemoryRuntimeV2Status(
			MemoryRuntimeV2StatusBudgetExceeded, 7),
		"construction_os_zero": PackMemoryRuntimeV2Status(MemoryRuntimeV2StatusOSError, 0),
		"construction_os_overflow": PackMemoryRuntimeV2Status(
			MemoryRuntimeV2StatusOSError, 1<<31),
		"construction_code_17": PackMemoryRuntimeV2Status(MemoryRuntimeV2StatusOSError+1, 0),
	} {
		outcome := AsyncSliceU8OutcomeConstructionFailedV3
		if strings.HasPrefix(name, "cancel_") {
			outcome = AsyncSliceU8OutcomeCancelledV3
		}
		candidateMutations[name] = func(c *sliceCandV3, _ *sliceRulesV3) {
			c.Outcome, c.Carrier, c.Detail = outcome, AsyncSliceU8CarrierV3{}, detail
		}
	}
	for name, mutate := range candidateMutations {
		value, valueRules := success, rules
		mutate(&value, &valueRules)
		_, err := EncodeAsyncSliceU8CandidateV3(value, valueRules)
		expectReject("field", name, err)
	}
	for name, offset := range map[string]int{"abi": 0, "candidate_bytes": 4, "reserved": 12} {
		next := append([]byte(nil), raw...)
		next[offset] ^= 0x01
		_, err := DecodeAsyncSliceU8CandidateV3(next, rules)
		expectReject("field", name, err)
	}
	// Envelope header and entry fields.
	envelopeBytes := map[string]int{"state": 0, "count": 4, "next": 8, "reserved": 12,
		"result_bytes": 16, "logical": 24, "span": 40, "domain": 80, "authority": 88,
		"entry_logical": 96, "flags": 104, "result_length": 120}
	for offset := 48; offset < 64; offset++ {
		envelopeBytes["header_tail_"+string(rune('a'+offset-48))] = offset
	}
	for name, offset := range envelopeBytes {
		next := append([]byte(nil), rawEnvelope...)
		switch name {
		case "domain", "authority":
			binary.LittleEndian.PutUint64(next[offset:], 0)
		default:
			next[offset] ^= 0x01
		}
		_, err := DecodeAsyncSliceU8EnvelopeV3(next)
		expectReject("field", "envelope_"+name, err)
	}
	for _, flags := range []uint64{1, 2, 3} {
		next := fixture
		next.Entry.Flags = flags
		_, err := EncodeAsyncSliceU8EnvelopeV3(next)
		expectReject("field", "entry_flags", err)
	}
	{
		next := fixture
		next.Generation = 0
		_, err := EncodeAsyncSliceU8EnvelopeV3(next)
		expectReject("field", "envelope_generation", err)
		next = fixture
		next.Entry.Pointer++
		_, err = EncodeAsyncSliceU8EnvelopeV3(next)
		expectReject("field", "entry_pointer", err)
	}
	for _, family := range []string{"offset", "size", "token", "tail", "digest", "field"} {
		if counts[family] == 0 {
			t.Fatalf("mutation family %s has no rejected case", family)
		}
	}
	total := 0
	for _, n := range counts {
		total += n
	}
	t.Logf("rejected mutations: offset=%d size=%d token=%d tail=%d digest=%d field=%d total=%d",
		counts["offset"], counts["size"], counts["token"], counts["tail"], counts["digest"],
		counts["field"], total)
}
