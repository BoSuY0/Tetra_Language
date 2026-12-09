package runtimeabi

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func asyncPointerLeaseTestDigestV4(seed byte) [AsyncPointerLeaseDigestBytesV4]byte {
	var digest [AsyncPointerLeaseDigestBytesV4]byte
	for index := range digest {
		digest[index] = seed + byte(index)
	}
	return digest
}

func asyncPointerLeaseTestCommitV4() AsyncPointerLeaseCommitV4 {
	source := asyncPointerLeaseTestDigestV4(0x10)
	leaf := AsyncPointerFrameLeafV4{
		LeaseHandle:          0x1001,
		LeaseGeneration:      7,
		PointerValue:         0x7000_0004,
		AllocationBase:       0x7000_0000,
		UsableBytes:          12,
		AllocationToken:      0xa11c,
		OffsetBytes:          4,
		LimitOffsetExclusive: 8,
		SourceLeafDigest:     source,
	}
	lease := AsyncPointerParentLeaseV4{
		State:                    AsyncPointerLeaseStateActiveV4,
		AccessFlags:              AsyncPointerLeaseFlagReadV4,
		LeaseHandle:              leaf.LeaseHandle,
		LeaseGeneration:          leaf.LeaseGeneration,
		ParentFrameHandle:        0x2001,
		ParentFrameGeneration:    3,
		ChildFrameHandle:         0x2002,
		ChildFrameGeneration:     5,
		AllocationBase:           leaf.AllocationBase,
		UsableBytes:              leaf.UsableBytes,
		AllocationToken:          leaf.AllocationToken,
		SourceLeafDigest:         source,
		TaskIdentityDigest:       asyncPointerLeaseTestDigestV4(0x40),
		ContinuationLayoutDigest: asyncPointerLeaseTestDigestV4(0x70),
	}
	return AsyncPointerLeaseCommitV4{Leaf: leaf, Lease: lease}
}

func TestAsyncPointerLeaseV4LayoutsExact(t *testing.T) {
	for _, table := range []struct {
		name   string
		fields []AsyncPointerLeaseLayoutFieldV4
		size   int
	}{
		{"frame leaf", AsyncPointerFrameLeafFieldsV4(), AsyncPointerFrameLeafSizeV4},
		{"parent lease", AsyncPointerParentLeaseFieldsV4(), AsyncPointerParentLeaseSizeV4},
	} {
		next := 0
		for _, field := range table.fields {
			if field.Offset != next || field.Offset%4 != 0 {
				t.Fatalf("%s field %s at %d, want %d", table.name, field.Name, field.Offset, next)
			}
			next += field.Size
		}
		if next != table.size || next%AsyncPointerLeaseAlignV4 != 0 {
			t.Fatalf("%s ends at %d, want %d", table.name, next, table.size)
		}
	}
	if AsyncPointerFrameLeafSizeV4 != 96 || AsyncPointerParentLeaseSizeV4 != 192 {
		t.Fatal("record sizes changed")
	}
	commit := asyncPointerLeaseTestCommitV4()
	leafRaw, err := EncodeAsyncPointerFrameLeafV4(commit.Leaf)
	if err != nil {
		t.Fatal(err)
	}
	wantLeaf := []uint64{0x1001, 7, 0x7000_0004, 0x7000_0000, 12, 0xa11c, 4, 8}
	for index, want := range wantLeaf {
		if got := binary.LittleEndian.Uint64(leafRaw[index*8:]); got != want {
			t.Fatalf("leaf word %d = %#x, want %#x", index, got, want)
		}
	}
	if !bytes.Equal(leafRaw[64:], commit.Leaf.SourceLeafDigest[:]) {
		t.Fatal("leaf digest is not at offset 64")
	}
	leaseRaw, err := EncodeAsyncPointerParentLeaseV4(commit.Lease)
	if err != nil {
		t.Fatal(err)
	}
	if binary.LittleEndian.Uint32(leaseRaw[0:]) != 2 ||
		binary.LittleEndian.Uint32(leaseRaw[4:]) != 1 {
		t.Fatal("lease state or flags are misplaced")
	}
	wantLease := []uint64{0x1001, 7, 0x2001, 3, 0x2002, 5, 0x7000_0000, 12, 0xa11c, 0, 0}
	for index, want := range wantLease {
		if got := binary.LittleEndian.Uint64(leaseRaw[8+index*8:]); got != want {
			t.Fatalf("lease word %d = %#x, want %#x", index, got, want)
		}
	}
	if !bytes.Equal(leaseRaw[96:128], commit.Lease.SourceLeafDigest[:]) ||
		!bytes.Equal(leaseRaw[128:160], commit.Lease.TaskIdentityDigest[:]) ||
		!bytes.Equal(leaseRaw[160:192], commit.Lease.ContinuationLayoutDigest[:]) {
		t.Fatal("lease digests are misplaced")
	}
	leaf, err := DecodeAsyncPointerFrameLeafV4(leafRaw)
	if err != nil || leaf != commit.Leaf {
		t.Fatalf("leaf round trip = %+v, %v", leaf, err)
	}
	lease, err := DecodeAsyncPointerParentLeaseV4(leaseRaw)
	if err != nil || lease != commit.Lease {
		t.Fatalf("lease round trip = %+v, %v", lease, err)
	}
	if err := ValidateAsyncPointerLeaseResumeV4(commit, leafRaw, leaseRaw); err != nil {
		t.Fatal(err)
	}
	if err := ValidateAsyncPointerLeaseAccessV4(commit.Leaf, 4, 4); err != nil {
		t.Fatal(err)
	}
	if err := ValidateAsyncPointerParentLeaseV4(AsyncPointerParentLeaseV4{}); err != nil {
		t.Fatal(err)
	}

	for _, test := range []struct {
		kind    string
		size    int
		sidecar int
	}{
		{AsyncPointerCarrierDirectV4, 104, 8},
		{AsyncPointerCarrierGenericV4, 104, 8},
		{AsyncPointerCarrierOptionalV4, 112, 16},
		{AsyncPointerCarrierRouteV4, 112, 16},
	} {
		layout, err := AsyncPointerCarrierLayoutForV4(test.kind)
		if err != nil {
			t.Fatal(err)
		}
		if layout.Size != test.size || layout.SidecarOffset != test.sidecar || layout.Align != 8 {
			t.Fatalf("%s layout = %+v", test.kind, layout)
		}
		slots := make([]uint64, layout.SourceSlots)
		slots[layout.PointerSlot] = commit.Leaf.PointerValue
		if layout.TagSlot >= 0 {
			slots[layout.TagSlot] = layout.ActiveTag
		}
		raw, err := EncodeAsyncPointerCarrierV4(layout, slots, &commit.Leaf)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(raw[layout.SidecarOffset:], leafRaw) {
			t.Fatalf("%s sidecar is not the exact leaf", test.kind)
		}
		gotSlots, gotLeaf, err := DecodeAsyncPointerCarrierV4(layout, raw)
		if err != nil || !reflect.DeepEqual(gotSlots, slots) || *gotLeaf != commit.Leaf {
			t.Fatalf("%s carrier round trip failed: %v", test.kind, err)
		}
		if layout.TagSlot >= 0 {
			inactive := make([]uint64, layout.SourceSlots)
			inactive[layout.TagSlot] = 1 - layout.ActiveTag
			raw, err := EncodeAsyncPointerCarrierV4(layout, inactive, nil)
			if err != nil {
				t.Fatal(err)
			}
			if !asyncPointerAllZeroV4(raw[layout.SidecarOffset:]) {
				t.Fatalf("%s inactive sidecar is not zero", test.kind)
			}
		}
	}
	for _, test := range []struct{ s, o, v, a, p, want int }{
		{1, 0, 0, 0, 1, 104}, {2, 0, 0, 0, 1, 112}, {2, 1, 1, 1, 2, 264},
	} {
		got, err := AsyncPointerCarrierBytesV4(test.s, test.o, test.v, test.a, test.p)
		if err != nil || got != test.want {
			t.Fatalf("carrier bytes %+v = %d, %v", test, got, err)
		}
	}

	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	doc, err := os.ReadFile(filepath.Join(root,
		"docs/architecture/async_pointer_borrow_successor_v4.md"))
	if err != nil {
		t.Fatal(err)
	}
	_, after, ok := strings.Cut(string(doc), "## Exact projection\n")
	if !ok {
		t.Fatal("contract has no exact projection section")
	}
	_, block, ok := strings.Cut(after, "```text\n")
	if !ok {
		t.Fatal("contract projection has no text fence")
	}
	block, _, ok = strings.Cut(block, "```\n")
	if !ok || block != AsyncPointerLeaseProjectionV4 {
		t.Fatalf("projection differs from the contract block:\n%s", block)
	}
	if digest := AsyncPointerLeaseProjectionDigestV4(); !strings.HasPrefix(digest, "sha256:") ||
		len(digest) != len("sha256:")+64 {
		t.Fatalf("projection digest %q is malformed", digest)
	}
	if !strings.Contains(block, "selection=NONE\n") || AsyncPointerLeaseSelectionV4 != "NONE" ||
		AsyncPointerLeaseStatusV4 != "UNSELECTED_CONTRACT" {
		t.Fatal("contract selection changed")
	}
}

func TestAsyncPointerLeaseV4RejectsEveryMutation(t *testing.T) {
	commit := asyncPointerLeaseTestCommitV4()
	leafRaw, err := EncodeAsyncPointerFrameLeafV4(commit.Leaf)
	if err != nil {
		t.Fatal(err)
	}
	leaseRaw, err := EncodeAsyncPointerParentLeaseV4(commit.Lease)
	if err != nil {
		t.Fatal(err)
	}
	rejected := map[string]int{}
	reject := func(group string, name string, err error) {
		t.Helper()
		if err == nil {
			t.Fatalf("%s mutation %s was accepted", group, name)
		}
		rejected[group]++
	}

	// Every byte and every whole field of both records, checked at resume.
	for index := range leafRaw {
		mutated := bytes.Clone(leafRaw)
		mutated[index] ^= 0x01
		reject("leaf_byte", "byte", ValidateAsyncPointerLeaseResumeV4(commit, mutated, leaseRaw))
	}
	for index := range leaseRaw {
		mutated := bytes.Clone(leaseRaw)
		mutated[index] ^= 0x01
		reject("lease_byte", "byte", ValidateAsyncPointerLeaseResumeV4(commit, leafRaw, mutated))
	}
	for _, field := range AsyncPointerFrameLeafFieldsV4() {
		mutated := bytes.Clone(leafRaw)
		clear(mutated[field.Offset : field.Offset+field.Size])
		reject("leaf_field_zero", field.Name,
			ValidateAsyncPointerLeaseResumeV4(commit, mutated, leaseRaw))
	}
	for _, field := range AsyncPointerParentLeaseFieldsV4() {
		mutated := bytes.Clone(leaseRaw)
		for index := field.Offset; index < field.Offset+field.Size; index++ {
			mutated[index] ^= 0xff
		}
		reject("lease_field_flip", field.Name,
			ValidateAsyncPointerLeaseResumeV4(commit, leafRaw, mutated))
	}
	for _, size := range []int{0, 95, 97, 192} {
		raw := make([]byte, size)
		copy(raw, leafRaw)
		_, err := DecodeAsyncPointerFrameLeafV4(raw)
		reject("leaf_length", "length", err)
	}
	for _, size := range []int{0, 191, 193, 96} {
		raw := make([]byte, size)
		copy(raw, leaseRaw)
		_, err := DecodeAsyncPointerParentLeaseV4(raw)
		reject("lease_length", "length", err)
	}
	_, err = DecodeAsyncPointerFrameLeafV4(make([]byte, AsyncPointerFrameLeafSizeV4))
	reject("leaf_zero", "zero", err)

	// Mixed generation, stale allocation, and wrong identities on a valid pair.
	for name, mutate := range map[string]func(*AsyncPointerFrameLeafV4, *AsyncPointerParentLeaseV4){
		"mixed_generation": func(l *AsyncPointerFrameLeafV4, _ *AsyncPointerParentLeaseV4) {
			l.LeaseGeneration++
		},
		"stale_token": func(l *AsyncPointerFrameLeafV4, _ *AsyncPointerParentLeaseV4) {
			l.AllocationToken++
		},
		"wrong_handle": func(_ *AsyncPointerFrameLeafV4, p *AsyncPointerParentLeaseV4) {
			p.LeaseHandle++
		},
		"wrong_digest": func(l *AsyncPointerFrameLeafV4, _ *AsyncPointerParentLeaseV4) {
			l.SourceLeafDigest[0]++
		},
		"closed_state": func(_ *AsyncPointerFrameLeafV4, p *AsyncPointerParentLeaseV4) {
			p.State, p.ClaimSequence = AsyncPointerLeaseStateClosedV4, 1
		},
		"wrapping_generation": func(l *AsyncPointerFrameLeafV4, p *AsyncPointerParentLeaseV4) {
			l.LeaseGeneration, p.LeaseGeneration = ^uint64(0), ^uint64(0)
		},
		"child_aliases_parent": func(_ *AsyncPointerFrameLeafV4, p *AsyncPointerParentLeaseV4) {
			p.ChildFrameHandle = p.ParentFrameHandle
		},
		"unknown_flag": func(_ *AsyncPointerFrameLeafV4, p *AsyncPointerParentLeaseV4) {
			p.AccessFlags |= 8
		},
		"limit_past_usable": func(l *AsyncPointerFrameLeafV4, _ *AsyncPointerParentLeaseV4) {
			l.LimitOffsetExclusive = 13
		},
		"pointer_not_base_offset": func(l *AsyncPointerFrameLeafV4, _ *AsyncPointerParentLeaseV4) {
			l.PointerValue++
		},
		"offset_at_limit": func(l *AsyncPointerFrameLeafV4, _ *AsyncPointerParentLeaseV4) {
			l.OffsetBytes, l.PointerValue = 8, l.AllocationBase+8
		},
	} {
		leaf, lease := commit.Leaf, commit.Lease
		mutate(&leaf, &lease)
		reject("pair", name, ValidateAsyncPointerLeasePairV4(leaf, lease))
	}
	transferred := commit.Lease
	transferred.State, transferred.ClaimSequence = AsyncPointerLeaseStateTransferredV4, 1
	reject("pair", "transfer_without_result_flag", ValidateAsyncPointerParentLeaseV4(transferred))
	prepared := commit.Lease
	prepared.State, prepared.ClaimSequence = AsyncPointerLeaseStatePreparedV4, 1
	reject("pair", "prepared_with_claim", ValidateAsyncPointerParentLeaseV4(prepared))
	stale := commit
	stale.Lease.State = AsyncPointerLeaseStatePreparedV4
	reject("pair", "resume_from_prepared",
		ValidateAsyncPointerLeaseResumeV4(stale, leafRaw, leaseRaw))

	// Bounds: zero width, below offset, one past end, overflow, sibling range.
	for name, access := range map[string][2]uint64{
		"zero_width":  {4, 0},
		"below":       {3, 4},
		"one_past":    {5, 4},
		"at_limit":    {8, 1},
		"overflow":    {^uint64(0) - 1, 4},
		"sibling_low": {0, 4},
	} {
		reject("bounds", name, ValidateAsyncPointerLeaseAccessV4(commit.Leaf, access[0], access[1]))
	}

	// Every one of the 36 state edges except the six contract edges.
	allowed := 0
	for from := uint32(0); from <= 5; from++ {
		for to := uint32(0); to <= 5; to++ {
			err := ValidateAsyncPointerLeaseTransitionV4(from, to)
			if err == nil {
				allowed++
				continue
			}
			rejected["state_edge"]++
		}
	}
	reject("state_edge", "unknown_state", ValidateAsyncPointerLeaseTransitionV4(5, 6))
	if allowed != 6 {
		t.Fatalf("%d state edges allowed, want 6", allowed)
	}
	for bit := 3; bit < 32; bit++ {
		lease := commit.Lease
		lease.AccessFlags |= 1 << bit
		reject("flag_bit", "bit", ValidateAsyncPointerParentLeaseV4(lease))
	}

	// Carrier layouts and encodings.
	layout, err := AsyncPointerCarrierLayoutForV4(AsyncPointerCarrierOptionalV4)
	if err != nil {
		t.Fatal(err)
	}
	value := reflect.ValueOf(&layout).Elem()
	for index := 0; index < value.NumField(); index++ {
		mutated := layout
		field := reflect.ValueOf(&mutated).Elem().Field(index)
		switch field.Kind() {
		case reflect.String:
			field.SetString(field.String() + "x")
		case reflect.Int:
			field.SetInt(field.Int() + 1)
		case reflect.Uint64:
			field.SetUint(field.Uint() + 1)
		}
		reject("carrier_layout", value.Type().Field(index).Name,
			ValidateAsyncPointerCarrierLayoutV4(mutated))
	}
	_, err = AsyncPointerCarrierLayoutForV4("view_lease_ptr")
	reject("carrier_layout", "view_lease_substitution", err)
	_, err = AsyncPointerCarrierBytesV4(1, 0, 0, 0, 0)
	reject("carrier_layout", "no_pointer_leaf", err)
	good := []uint64{commit.Leaf.PointerValue, 1}
	raw, err := EncodeAsyncPointerCarrierV4(layout, good, &commit.Leaf)
	if err != nil {
		t.Fatal(err)
	}
	_, err = EncodeAsyncPointerCarrierV4(layout,
		[]uint64{commit.Leaf.PointerValue + 4, 1}, &commit.Leaf)
	reject("carrier_value", "pointer_slot_mismatch", err)
	_, err = EncodeAsyncPointerCarrierV4(layout, []uint64{0, 0}, &commit.Leaf)
	reject("carrier_value", "inactive_with_leaf", err)
	_, err = EncodeAsyncPointerCarrierV4(layout, []uint64{commit.Leaf.PointerValue, 1}, nil)
	reject("carrier_value", "active_without_leaf", err)
	_, err = EncodeAsyncPointerCarrierV4(layout, []uint64{commit.Leaf.PointerValue, 0}, nil)
	reject("carrier_value", "inactive_with_payload", err)
	_, err = EncodeAsyncPointerCarrierV4(layout,
		[]uint64{commit.Leaf.PointerValue, 2}, &commit.Leaf)
	reject("carrier_value", "unknown_tag", err)
	_, err = EncodeAsyncPointerCarrierV4(layout, []uint64{commit.Leaf.PointerValue}, &commit.Leaf)
	reject("carrier_value", "slot_count", err)
	for index := range raw {
		mutated := bytes.Clone(raw)
		mutated[index] ^= 0x01
		_, leaf, err := DecodeAsyncPointerCarrierV4(layout, mutated)
		if err == nil && leaf == nil {
			t.Fatalf("carrier byte %d mutation lost the live leaf silently", index)
		}
		if err == nil {
			err = ValidateAsyncPointerLeafAgainstCommitV4(commit, *leaf)
		}
		reject("carrier_byte", "byte", err)
	}
	_, _, err = DecodeAsyncPointerCarrierV4(layout, raw[:len(raw)-1])
	reject("carrier_value", "short_carrier", err)

	total := 0
	for _, count := range rejected {
		total += count
	}
	t.Logf("rejected %d mutations: %v", total, rejected)
}
