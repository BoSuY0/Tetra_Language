package runtimeabi

import (
	"bytes"
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func asyncInoutTestDigestV4(t *testing.T, text string) [AsyncInoutLeaseDigestBytesV4]byte {
	t.Helper()
	digest, err := AsyncInoutDigestBytesV4(text)
	if err != nil {
		t.Fatal(err)
	}
	return digest
}

func asyncInoutTestLeaseV4(t *testing.T, state uint32) AsyncInoutParentLeaseV4 {
	t.Helper()
	lease := AsyncInoutParentLeaseV4{
		State:                  state,
		Flags:                  AsyncInoutLeaseFlagScalarV4,
		LeaseHandle:            0x1001,
		LeaseGeneration:        7,
		ParentFrameHandle:      0x2001,
		ParentFrameGeneration:  3,
		ChildFrameHandle:       0x2002,
		ChildFrameGeneration:   5,
		ParentSlotAddress:      0x7000_0040,
		ParentSlotBytes:        8,
		ParentSlotGeneration:   11,
		SourceSlotDigest:       asyncInoutTestDigestV4(t, AsyncInoutLeaseDigestTextV4("slot")),
		ValueLayoutDigest:      asyncInoutTestDigestV4(t, AsyncInoutScalarValueLayoutDigestV4()),
		OwnerTokenLayoutDigest: asyncInoutTestDigestV4(t, AsyncInoutNoOwnerTokensDigestV4()),
		TaskIdentityDigest:     asyncInoutTestDigestV4(t, AsyncInoutLeaseDigestTextV4("task")),
	}
	if state >= AsyncInoutLeaseStateCommittingV4 {
		lease.CommitSequence = 1
	}
	return lease
}

func asyncInoutTestSlotV4(t *testing.T, lease AsyncInoutParentLeaseV4) AsyncInoutFrameSlotV4 {
	t.Helper()
	return AsyncInoutFrameSlotV4{
		LeaseHandle:       lease.LeaseHandle,
		LeaseGeneration:   lease.LeaseGeneration,
		ValueBytes:        8,
		ValueAlignment:    8,
		Flags:             AsyncInoutSlotFlagInitializedV4,
		PayloadOffset:     128,
		TokenOffset:       136,
		SourceSlotDigest:  lease.SourceSlotDigest,
		ValueLayoutDigest: lease.ValueLayoutDigest,
		CleanupPlanDigest: asyncInoutTestDigestV4(t, AsyncInoutLeaseDigestTextV4("cleanup")),
		Value:             AsyncInoutScalarShadowV4(-7),
	}
}

func TestAsyncInoutLeaseV4LayoutsExact(t *testing.T) {
	for _, table := range []struct {
		name   string
		fields []AsyncInoutLeaseLayoutFieldV4
		size   int
	}{
		{"parent lease", AsyncInoutParentLeaseFieldsV4(), AsyncInoutParentLeaseSizeV4},
		{"frame slot header", AsyncInoutFrameSlotHeaderFieldsV4(), AsyncInoutFrameSlotHeaderSizeV4},
	} {
		next := 0
		for _, field := range table.fields {
			if field.Offset != next || field.Offset%min(field.Size, 8) != 0 {
				t.Fatalf("%s field %s at %d, want %d", table.name, field.Name, field.Offset, next)
			}
			next += field.Size
		}
		if next != table.size || next%AsyncInoutLeaseAlignV4 != 0 {
			t.Fatalf("%s ends at %d, want %d", table.name, next, table.size)
		}
	}
	want := map[string]int{
		"state": 0, "flags": 4, "lease_handle": 8, "lease_generation": 16,
		"parent_frame_handle": 24, "parent_frame_generation": 32, "child_frame_handle": 40,
		"child_frame_generation": 48, "parent_slot_address": 56, "parent_slot_bytes": 64,
		"parent_slot_generation": 72, "commit_sequence": 80, "reserved_zero": 88,
		"source_slot_digest": 96, "value_layout_digest": 128,
		"owner_token_layout_digest": 160, "task_identity_digest": 192,
	}
	for _, field := range AsyncInoutParentLeaseFieldsV4() {
		if want[field.Name] != field.Offset {
			t.Fatalf("lease %s at %d, want %d", field.Name, field.Offset, want[field.Name])
		}
		delete(want, field.Name)
	}
	slotWant := map[string]int{
		"lease_handle": 0, "lease_generation": 8, "value_bytes": 16, "owner_token_count": 20,
		"value_alignment": 22, "flags": 23, "payload_offset": 24, "token_offset": 28,
		"source_slot_digest": 32, "value_layout_digest": 64, "cleanup_plan_digest": 96,
	}
	for _, field := range AsyncInoutFrameSlotHeaderFieldsV4() {
		if slotWant[field.Name] != field.Offset {
			t.Fatalf("slot %s at %d, want %d", field.Name, field.Offset, slotWant[field.Name])
		}
		delete(slotWant, field.Name)
	}
	if len(want) != 0 || len(slotWant) != 0 {
		t.Fatalf("missing fields %v %v", want, slotWant)
	}

	lease := asyncInoutTestLeaseV4(t, AsyncInoutLeaseStateCommittedV4)
	raw, err := EncodeAsyncInoutParentLeaseV4(lease)
	if err != nil {
		t.Fatal(err)
	}
	words := map[int]uint64{
		8: 0x1001, 16: 7, 24: 0x2001, 32: 3, 40: 0x2002, 48: 5, 56: 0x7000_0040, 64: 8,
		72: 11, 80: 1, 88: 0,
	}
	if len(raw) != 224 || binary.LittleEndian.Uint32(raw) != 4 ||
		binary.LittleEndian.Uint32(raw[4:]) != 1 {
		t.Fatalf("lease header bytes differ: %x", raw[:8])
	}
	for offset, value := range words {
		if got := binary.LittleEndian.Uint64(raw[offset:]); got != value {
			t.Fatalf("lease word at %d = %#x, want %#x", offset, got, value)
		}
	}
	for offset, digest := range map[int][32]byte{
		96: lease.SourceSlotDigest, 128: lease.ValueLayoutDigest,
		160: lease.OwnerTokenLayoutDigest, 192: lease.TaskIdentityDigest,
	} {
		if !bytes.Equal(raw[offset:offset+32], digest[:]) {
			t.Fatalf("lease digest at %d differs", offset)
		}
	}
	decoded, err := DecodeAsyncInoutParentLeaseV4(raw)
	if err != nil || decoded != lease {
		t.Fatalf("lease round trip: %v", err)
	}

	active := asyncInoutTestLeaseV4(t, AsyncInoutLeaseStateActiveV4)
	slot := asyncInoutTestSlotV4(t, active)
	slotRaw, err := EncodeAsyncInoutFrameSlotV4(slot)
	if err != nil {
		t.Fatal(err)
	}
	if len(slotRaw) != AsyncInoutScalarSlotBytesV4 || AsyncInoutScalarSlotBytesV4 != 136 {
		t.Fatalf("set-18 slot is %d bytes, want 136", len(slotRaw))
	}
	if binary.LittleEndian.Uint32(slotRaw[16:]) != 8 || slotRaw[22] != 8 || slotRaw[23] != 1 ||
		binary.LittleEndian.Uint32(slotRaw[24:]) != 128 ||
		binary.LittleEndian.Uint32(slotRaw[28:]) != 136 ||
		binary.LittleEndian.Uint16(slotRaw[20:]) != 0 {
		t.Fatalf("set-18 slot header differs: %x", slotRaw[16:32])
	}
	if binary.LittleEndian.Uint32(slotRaw[128:]) != uint32(0xfffffff9) ||
		binary.LittleEndian.Uint32(slotRaw[132:]) != 0 {
		t.Fatalf("set-18 shadow Int differs: %x", slotRaw[128:])
	}
	if !bytes.Equal(slotRaw[32:64], slot.SourceSlotDigest[:]) ||
		!bytes.Equal(slotRaw[64:96], slot.ValueLayoutDigest[:]) ||
		!bytes.Equal(slotRaw[96:128], slot.CleanupPlanDigest[:]) {
		t.Fatal("set-18 slot digests differ")
	}
	decodedSlot, err := DecodeAsyncInoutFrameSlotV4(slotRaw)
	if err != nil || !bytes.Equal(decodedSlot.Value, slot.Value) ||
		decodedSlot.TokenOffset != 136 {
		t.Fatalf("slot round trip: %v", err)
	}
	if err := ValidateAsyncInoutLeaseSlotPairV4(active, slot); err != nil {
		t.Fatal(err)
	}
	if total, err := AsyncInoutFrameSlotTotalBytesV4(8, 0); err != nil || total != 136 {
		t.Fatalf("set-18 total = %d, %v", total, err)
	}
	for valueBytes, offset := range map[uint32]uint32{0: 128, 1: 136, 8: 136, 9: 144, 16: 144} {
		if got, err := AsyncInoutFrameSlotTokenOffsetV4(valueBytes); err != nil || got != offset {
			t.Fatalf("token_offset(%d) = %d, %v; want %d", valueBytes, got, err, offset)
		}
	}
	if total, err := AsyncInoutFrameSlotTotalBytesV4(8, 3); err != nil || total != 160 {
		t.Fatalf("token tail total = %d, %v", total, err)
	}

	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	doc, err := os.ReadFile(filepath.Join(root,
		"docs/architecture/async_inout_suspension_successor_v4.md"))
	if err != nil {
		t.Fatal(err)
	}
	_, block, ok := strings.Cut(string(doc), "## Exact projection\n")
	if ok {
		_, block, ok = strings.Cut(block, "```text\n")
	}
	if ok {
		block, _, ok = strings.Cut(block, "```\n")
	}
	if !ok || block != AsyncInoutLeaseProjectionV4 {
		t.Fatalf("projection differs from the contract:\n%s", block)
	}
	if AsyncInoutLeaseProjectionDigestV4() != asyncInoutLeaseDigestV4([]byte(block)) ||
		!strings.HasSuffix(block, "selection=NONE\n") || strings.HasSuffix(block, "\n\n") {
		t.Fatal("projection digest or final LF differs")
	}
	t.Logf("lease 224 bytes, slot header 128, set-18 slot 136, projection %s",
		AsyncInoutLeaseProjectionDigestV4())
}

func TestAsyncInoutLeaseV4RejectsEveryMutation(t *testing.T) {
	counts := map[string]int{}
	reject := func(group, name string, err error) {
		t.Helper()
		if err == nil {
			t.Errorf("%s %s mutation was accepted", group, name)
			return
		}
		counts[group]++
	}
	active := asyncInoutTestLeaseV4(t, AsyncInoutLeaseStateActiveV4)
	committed := asyncInoutTestLeaseV4(t, AsyncInoutLeaseStateCommittedV4)
	for _, lease := range []AsyncInoutParentLeaseV4{active, committed} {
		if err := ValidateAsyncInoutParentLeaseV4(lease); err != nil {
			t.Fatal(err)
		}
	}

	// Every field to an invalid value.
	type L = AsyncInoutParentLeaseV4
	mutations := map[string]func(*L){
		"state_unknown":              func(l *L) { l.State = 9 },
		"state_empty":                func(l *L) { l.State = 0 },
		"lease_handle":               func(l *L) { l.LeaseHandle = 0 },
		"lease_generation_zero":      func(l *L) { l.LeaseGeneration = 0 },
		"lease_generation_wrap":      func(l *L) { l.LeaseGeneration = math.MaxUint64 },
		"parent_frame_handle":        func(l *L) { l.ParentFrameHandle = 0 },
		"parent_frame_generation":    func(l *L) { l.ParentFrameGeneration = 0 },
		"parent_frame_gen_wrap":      func(l *L) { l.ParentFrameGeneration = math.MaxUint64 },
		"child_frame_handle":         func(l *L) { l.ChildFrameHandle = 0 },
		"child_frame_alias":          func(l *L) { l.ChildFrameHandle = l.ParentFrameHandle },
		"child_frame_generation":     func(l *L) { l.ChildFrameGeneration = 0 },
		"child_frame_gen_wrap":       func(l *L) { l.ChildFrameGeneration = math.MaxUint64 },
		"parent_slot_address_zero":   func(l *L) { l.ParentSlotAddress = 0 },
		"parent_slot_address_odd":    func(l *L) { l.ParentSlotAddress += 4 },
		"parent_slot_address_wrap":   func(l *L) { l.ParentSlotAddress = math.MaxUint64 - 7 },
		"parent_slot_bytes_zero":     func(l *L) { l.ParentSlotBytes = 0 },
		"parent_slot_bytes_partial":  func(l *L) { l.ParentSlotBytes = 4 },
		"parent_slot_bytes_wide":     func(l *L) { l.ParentSlotBytes = 16 },
		"parent_slot_generation":     func(l *L) { l.ParentSlotGeneration = 0 },
		"parent_slot_gen_wrap":       func(l *L) { l.ParentSlotGeneration = math.MaxUint64 },
		"commit_sequence_unclaimed":  func(l *L) { l.CommitSequence = 1 },
		"reserved_zero":              func(l *L) { l.ReservedZero = 1 },
		"reserved_zero_high":         func(l *L) { l.ReservedZero = 1 << 63 },
		"source_slot_digest":         func(l *L) { l.SourceSlotDigest = [32]byte{} },
		"value_layout_digest_zero":   func(l *L) { l.ValueLayoutDigest = [32]byte{} },
		"value_layout_digest_other":  func(l *L) { l.ValueLayoutDigest[0] ^= 1 },
		"owner_token_digest_zero":    func(l *L) { l.OwnerTokenLayoutDigest = [32]byte{} },
		"owner_token_digest_other":   func(l *L) { l.OwnerTokenLayoutDigest[31] ^= 1 },
		"task_identity_digest":       func(l *L) { l.TaskIdentityDigest = [32]byte{} },
		"flags_zero":                 func(l *L) { l.Flags = 0 },
		"flags_unknown_high":         func(l *L) { l.Flags = 1 << 31 },
		"commit_sequence_on_prepare": func(l *L) { l.State, l.CommitSequence = 1, 9 },
	}
	for name, mutate := range mutations {
		lease := active
		mutate(&lease)
		reject("field", name, ValidateAsyncInoutParentLeaseV4(lease))
		if _, err := EncodeAsyncInoutParentLeaseV4(lease); err == nil {
			t.Errorf("encode accepted %s", name)
		}
	}
	for _, mutate := range []func(*AsyncInoutParentLeaseV4){
		func(l *AsyncInoutParentLeaseV4) { l.CommitSequence = 0 },
		func(l *AsyncInoutParentLeaseV4) { l.CommitSequence = math.MaxUint64 },
	} {
		for state := AsyncInoutLeaseStateCommittingV4; state <= AsyncInoutLeaseStateClosedV4; state++ {
			lease := committed
			lease.State = state
			if err := ValidateAsyncInoutParentLeaseV4(lease); err != nil {
				t.Fatalf("claimed state %d: %v", state, err)
			}
			mutate(&lease)
			reject("commit_sequence", "zero_or_wrap", ValidateAsyncInoutParentLeaseV4(lease))
		}
	}

	// Every flag bit and combination of the three named bits, plus every
	// unknown bit.
	for flags := uint32(0); flags < 8; flags++ {
		lease := active
		lease.Flags = flags
		err := ValidateAsyncInoutParentLeaseV4(lease)
		if flags == AsyncInoutLeaseFlagScalarV4 {
			if err != nil {
				t.Fatalf("SCALAR refused: %v", err)
			}
			continue
		}
		reject("flags", "combination", err)
	}
	for bit := 3; bit < 32; bit++ {
		lease := active
		lease.Flags = AsyncInoutLeaseFlagScalarV4 | uint32(1)<<bit
		reject("flags", "unknown_bit", ValidateAsyncInoutParentLeaseV4(lease))
	}

	// Every byte of the encoded lease: decode refuses or resume refuses.
	raw, err := EncodeAsyncInoutParentLeaseV4(active)
	if err != nil {
		t.Fatal(err)
	}
	for index := range raw {
		for _, mask := range []byte{0x01, 0x80, 0xff} {
			forged := append([]byte(nil), raw...)
			forged[index] ^= mask
			observed, err := DecodeAsyncInoutParentLeaseV4(forged)
			if err == nil {
				err = ValidateAsyncInoutLeaseResumeV4(active, observed)
			}
			reject("byte", "flip", err)
		}
	}
	for _, size := range []int{0, 223, 225, 256} {
		_, err := DecodeAsyncInoutParentLeaseV4(make([]byte, size))
		reject("length", "lease", err)
	}
	if err := ValidateAsyncInoutLeaseResumeV4(active, active); err != nil {
		t.Fatal(err)
	}
	for name, mutate := range map[string]func(*AsyncInoutParentLeaseV4){
		"lease":  func(l *AsyncInoutParentLeaseV4) { l.LeaseGeneration++ },
		"parent": func(l *AsyncInoutParentLeaseV4) { l.ParentFrameGeneration++ },
		"child":  func(l *AsyncInoutParentLeaseV4) { l.ChildFrameGeneration++ },
		"slot":   func(l *AsyncInoutParentLeaseV4) { l.ParentSlotGeneration++ },
		"addr":   func(l *AsyncInoutParentLeaseV4) { l.ParentSlotAddress += 8 },
		"task":   func(l *AsyncInoutParentLeaseV4) { l.TaskIdentityDigest[3] ^= 1 },
		"source": func(l *AsyncInoutParentLeaseV4) { l.SourceSlotDigest[3] ^= 1 },
	} {
		observed := active
		mutate(&observed)
		reject("stale", name, ValidateAsyncInoutLeaseResumeV4(active, observed))
	}

	// All 81 state pairs: exactly the nine contract edges are legal.
	legal := 0
	for from := uint32(0); from <= 8; from++ {
		for to := uint32(0); to <= 8; to++ {
			err := ValidateAsyncInoutLeaseTransitionV4(from, to)
			if asyncInoutLeaseEdgesV4()[[2]uint32{from, to}] {
				if err != nil {
					t.Fatalf("legal edge %d->%d refused", from, to)
				}
				legal++
				continue
			}
			reject("state_pair", "illegal", err)
		}
	}
	if legal != 9 {
		t.Fatalf("legal edges = %d, want 9", legal)
	}
	reject("state_pair", "unknown", ValidateAsyncInoutLeaseTransitionV4(8, 9))

	// Frame slot fields, flags, value, and lengths.
	slot := asyncInoutTestSlotV4(t, active)
	slotMutations := map[string]func(*AsyncInoutFrameSlotV4){
		"lease_handle":     func(s *AsyncInoutFrameSlotV4) { s.LeaseHandle = 0 },
		"lease_generation": func(s *AsyncInoutFrameSlotV4) { s.LeaseGeneration = 0 },
		"generation_wrap":  func(s *AsyncInoutFrameSlotV4) { s.LeaseGeneration = math.MaxUint64 },
		"value_bytes":      func(s *AsyncInoutFrameSlotV4) { s.ValueBytes = 4 },
		"owner_tokens":     func(s *AsyncInoutFrameSlotV4) { s.OwnerTokenCount = 1 },
		"owner_token_tail": func(s *AsyncInoutFrameSlotV4) { s.OwnerTokens = []uint64{1} },
		"alignment":        func(s *AsyncInoutFrameSlotV4) { s.ValueAlignment = 4 },
		"payload_offset":   func(s *AsyncInoutFrameSlotV4) { s.PayloadOffset = 136 },
		"token_offset":     func(s *AsyncInoutFrameSlotV4) { s.TokenOffset = 128 },
		"token_offset_far": func(s *AsyncInoutFrameSlotV4) { s.TokenOffset = 144 },
		"source_digest":    func(s *AsyncInoutFrameSlotV4) { s.SourceSlotDigest = [32]byte{} },
		"value_digest":     func(s *AsyncInoutFrameSlotV4) { s.ValueLayoutDigest[1] ^= 1 },
		"cleanup_digest":   func(s *AsyncInoutFrameSlotV4) { s.CleanupPlanDigest = [32]byte{} },
		"value_high_half":  func(s *AsyncInoutFrameSlotV4) { s.Value = []byte{1, 0, 0, 0, 0, 0, 0, 1} },
		"value_partial":    func(s *AsyncInoutFrameSlotV4) { s.Value = []byte{1, 0, 0, 0} },
	}
	for name, mutate := range slotMutations {
		forged := slot
		mutate(&forged)
		reject("slot_field", name, ValidateAsyncInoutFrameSlotV4(forged))
	}
	for flags := 0; flags < 256; flags++ {
		forged := slot
		forged.Flags = uint8(flags)
		err := ValidateAsyncInoutFrameSlotV4(forged)
		if flags == 1 || flags == 3 {
			if err != nil {
				t.Fatalf("slot flags %d refused: %v", flags, err)
			}
			continue
		}
		reject("slot_flags", "bits", err)
	}
	for name, mutate := range map[string]func(*AsyncInoutFrameSlotV4){
		"handle":     func(s *AsyncInoutFrameSlotV4) { s.LeaseHandle++ },
		"generation": func(s *AsyncInoutFrameSlotV4) { s.LeaseGeneration++ },
		"sibling":    func(s *AsyncInoutFrameSlotV4) { s.SourceSlotDigest[0] ^= 1 },
	} {
		forged := slot
		mutate(&forged)
		reject("pair", name, ValidateAsyncInoutLeaseSlotPairV4(active, forged))
	}
	for _, state := range []uint32{1, 4, 6, 7, 8} {
		lease := committed
		lease.State = state
		if state == 1 {
			lease.CommitSequence = 0
		}
		reject("pair", "state", ValidateAsyncInoutLeaseSlotPairV4(lease, slot))
	}
	slotRaw, err := EncodeAsyncInoutFrameSlotV4(slot)
	if err != nil {
		t.Fatal(err)
	}
	for index := 0; index < 128; index++ {
		forged := append([]byte(nil), slotRaw...)
		forged[index] ^= 0x80
		decoded, err := DecodeAsyncInoutFrameSlotV4(forged)
		if err == nil {
			err = ValidateAsyncInoutLeaseSlotPairV4(active, decoded)
		}
		if err == nil && index >= 96 {
			// cleanup_plan_digest is bound by the plan, not by the lease.
			continue
		}
		reject("slot_byte", "flip", err)
	}
	for _, size := range []int{0, 127, 128, 135, 137, 144} {
		_, err := DecodeAsyncInoutFrameSlotV4(append(slotRaw, make([]byte, 16)...)[:size])
		reject("length", "slot", err)
	}
	// A declared token_offset other than align8(128+value_bytes) refuses
	// before any owner-token read, for every token count and offset.
	for tokens := uint16(0); tokens <= 4; tokens++ {
		sized := append([]byte(nil), slotRaw...)
		sized = append(sized, make([]byte, int(tokens)*AsyncInoutOwnerTokenLaneBytesV4)...)
		binary.LittleEndian.PutUint16(sized[AsyncInoutSlotTokenCountOffsetV4:], tokens)
		for offset := uint32(0); offset <= uint32(len(sized))+8; offset++ {
			if tokens == 0 && offset == AsyncInoutScalarSlotBytesV4 {
				continue
			}
			forged := append([]byte(nil), sized...)
			binary.LittleEndian.PutUint32(forged[AsyncInoutSlotTokenOffsetV4:], offset)
			_, err := DecodeAsyncInoutFrameSlotV4(forged)
			reject("token_offset", "declared", err)
		}
	}
	forged := append([]byte(nil), slotRaw...)
	forged[132] = 1
	_, err = DecodeAsyncInoutFrameSlotV4(forged)
	reject("slot_value", "high_half", err)

	// token_offset overflow.
	for _, valueBytes := range []uint32{math.MaxUint32, math.MaxUint32 - 127, math.MaxUint32 - 128} {
		_, err := AsyncInoutFrameSlotTokenOffsetV4(valueBytes)
		reject("token_offset", "overflow", err)
	}
	if _, err := AsyncInoutFrameSlotTokenOffsetV4(math.MaxUint32 - 135); err != nil {
		t.Fatalf("largest aligned token_offset refused: %v", err)
	}
	_, err = AsyncInoutFrameSlotTotalBytesV4(math.MaxUint32-135, math.MaxUint16)
	reject("token_offset", "total_overflow", err)
	_, err = AsyncInoutDigestBytesV4("sha256:00")
	reject("digest", "text", err)
	if counts["state_pair"] != 73 || counts["flags"] != 36 || counts["slot_flags"] != 254 {
		t.Fatalf("mutation counts differ: %v", counts)
	}
	total := 0
	for _, count := range counts {
		total += count
	}
	t.Logf("refused %d mutations: %v", total, counts)
}

func TestAsyncInoutLeaseV4TransitionsExactlyOnce(t *testing.T) {
	cleanup := asyncInoutTestDigestV4(t, AsyncInoutLeaseDigestTextV4("cleanup"))
	prepared := func(
		registry *AsyncInoutLeaseRegistryV4,
		generation uint64,
	) *AsyncInoutLeaseTransactionV4 {
		t.Helper()
		lease := asyncInoutTestLeaseV4(t, AsyncInoutLeaseStatePreparedV4)
		lease.LeaseGeneration = generation
		txn, err := registry.Prepare(lease, AsyncInoutScalarShadowV4(5), cleanup)
		if err != nil {
			t.Fatal(err)
		}
		if err := txn.Commit(); err != nil {
			t.Fatal(err)
		}
		return txn
	}
	refusals := 0
	refuse := func(name string, err error) {
		t.Helper()
		if err == nil {
			t.Errorf("%s was accepted", name)
			return
		}
		refusals++
	}

	registry := NewAsyncInoutLeaseRegistryV4(0)
	success := prepared(registry, 1)
	if value, err := success.ReadShadow(); err != nil || value != 5 {
		t.Fatalf("initial shadow = %d, %v", value, err)
	}
	if err := success.WriteShadow(42); err != nil {
		t.Fatal(err)
	}
	if got, _ := AsyncInoutScalarValueV4(success.Parent); got != 5 {
		t.Fatal("a shadow write reached the parent slot before arbitration")
	}
	refuse("early parent release", success.ReleaseParent())
	if err := success.Succeed(); err != nil {
		t.Fatal(err)
	}
	if got, _ := AsyncInoutScalarValueV4(success.Parent); got != 42 || success.Writebacks != 1 {
		t.Fatalf("writeback = %d after %d stores", got, success.Writebacks)
	}
	if success.Lease.CommitSequence != 1 || success.Slot.Value != nil {
		t.Fatal("commit sequence or shadow clear differs")
	}
	refuse("double commit", success.Succeed())
	refuse("abort after commit", success.Abort())
	refuse("shadow write after commit", success.WriteShadow(1))
	if err := success.Close(); err != nil {
		t.Fatal(err)
	}
	if success.Lease.State != AsyncInoutLeaseStateClosedV4 || success.Lease.CommitSequence != 1 {
		t.Fatal("close changed the sequence or missed CLOSED")
	}
	refuse("post-close read", func() error { _, err := success.ReadShadow(); return err }())
	refuse("post-close write", success.WriteShadow(2))
	refuse("post-close commit", success.Succeed())
	refuse("post-close abort", success.Abort())
	refuse("double close", success.Close())
	if err := success.ReleaseParent(); err != nil {
		t.Fatal(err)
	}
	refuse("double parent release", success.ReleaseParent())

	abort := prepared(registry, 2)
	if err := abort.WriteShadow(99); err != nil {
		t.Fatal(err)
	}
	if err := abort.Abort(); err != nil {
		t.Fatal(err)
	}
	if got, _ := AsyncInoutScalarValueV4(abort.Parent); got != 5 || abort.Writebacks != 0 ||
		abort.Lease.CommitSequence != 2 {
		t.Fatalf("aborted parent = %d, writebacks %d", got, abort.Writebacks)
	}
	refuse("double abort", abort.Abort())
	refuse("commit after abort", abort.Succeed())
	refuse("release before close", abort.ReleaseParent())
	if err := abort.Close(); err != nil {
		t.Fatal(err)
	}
	if err := abort.ReleaseParent(); err != nil {
		t.Fatal(err)
	}

	lease := asyncInoutTestLeaseV4(t, AsyncInoutLeaseStatePreparedV4)
	for _, generation := range []uint64{1, 2} {
		lease.LeaseGeneration = generation
		_, err := registry.Prepare(lease, AsyncInoutScalarShadowV4(5), cleanup)
		refuse("lease-generation reuse", err)
	}
	lease.LeaseGeneration = math.MaxUint64
	_, err := registry.Prepare(lease, AsyncInoutScalarShadowV4(5), cleanup)
	refuse("generation wrap", err)
	lease.LeaseGeneration = 3
	_, err = registry.Prepare(lease, []byte{1, 0, 0, 0, 0, 0, 0, 1}, cleanup)
	refuse("parent high half", err)
	_, err = registry.Prepare(lease, AsyncInoutScalarShadowV4(5), [32]byte{})
	refuse("zero cleanup digest", err)
	active := lease
	active.State = AsyncInoutLeaseStateActiveV4
	_, err = registry.Prepare(active, AsyncInoutScalarShadowV4(5), cleanup)
	refuse("prepare from ACTIVE", err)
	unprepared, err := registry.Prepare(lease, AsyncInoutScalarShadowV4(5), cleanup)
	if err != nil {
		t.Fatal(err)
	}
	refuse("claim before commit", unprepared.Succeed())
	refuse("shadow write before commit", unprepared.WriteShadow(1))
	if err := unprepared.Commit(); err != nil {
		t.Fatal(err)
	}
	refuse("double commit publication", unprepared.Commit())

	exhausted := NewAsyncInoutLeaseRegistryV4(math.MaxUint64 - 1)
	last := prepared(exhausted, 1)
	refuse("commit_sequence exhaustion", last.Succeed())
	refuse("abort_sequence exhaustion", last.Abort())
	if last.Lease.State != AsyncInoutLeaseStateActiveV4 || last.Writebacks != 0 {
		t.Fatal("an exhausted claim changed state")
	}
	if refusals != 24 {
		t.Fatalf("refused %d transitions, want 24", refusals)
	}
	t.Logf("refused %d exactly-once violations", refusals)
}
