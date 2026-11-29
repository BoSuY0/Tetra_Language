package runtimeabi

import (
	"encoding/binary"
	"strings"
	"testing"
)

func asyncStringViewStaticFixtureV4(t *testing.T) (
	AsyncStringViewCarrierLayoutV4,
	[]byte,
	[]byte,
	AsyncStringViewEnvironmentV4,
) {
	t.Helper()
	layout := AsyncStringViewCanonicalLayoutsV4()[0]
	value := AsyncStringViewValueV4{
		Some:    true,
		Pointer: 0x10100,
		Length:  42,
		Proof:   AsyncStringViewProofV4{Kind: AsyncStringViewStaticV4},
	}
	carrier, err := EncodeAsyncStringViewCarrierV4(layout, value)
	if err != nil {
		t.Fatal(err)
	}
	row := EncodeAsyncStringViewLeaseRowV4(AsyncStringViewLeaseRowV4{
		Kind:               AsyncStringViewStaticV4,
		SourcePointer:      0x10100,
		SourceLogicalBytes: 42,
	})
	env := AsyncStringViewEnvironmentV4{
		Static: AsyncStringViewStaticMappingV4{Base: 0x10000, Bytes: 0x1000},
	}
	return layout, carrier, row[:], env
}

func asyncStringViewParentFixtureV4(
	t *testing.T,
	layout AsyncStringViewCarrierLayoutV4,
) ([]byte, []byte, AsyncStringViewEnvironmentV4) {
	t.Helper()
	value := AsyncStringViewValueV4{
		Some:    true,
		Pointer: 0x20000,
		Length:  16,
		Proof: AsyncStringViewProofV4{
			Kind:            AsyncStringViewParentRetainedV4,
			LeaseHandle:     0x91,
			LeaseGeneration: 5,
		},
	}
	carrier, err := EncodeAsyncStringViewCarrierV4(layout, value)
	if err != nil {
		t.Fatal(err)
	}
	row := EncodeAsyncStringViewLeaseRowV4(AsyncStringViewLeaseRowV4{
		Kind:                  AsyncStringViewParentRetainedV4,
		LeaseHandle:           0x91,
		LeaseGeneration:       5,
		ParentOwnerHandle:     7,
		ParentOwnerGeneration: 3,
		SourceAllocationToken: 0x51,
		SourcePointer:         0x20000,
		SourceLogicalBytes:    16,
	})
	env := AsyncStringViewEnvironmentV4{
		Static: AsyncStringViewStaticMappingV4{Base: 0x10000, Bytes: 0x1000},
		Parents: []AsyncStringViewParentOwnerV4{
			{Handle: 6, Generation: 1, AllocationToken: 0x50, Pointer: 0x30000, LogicalBytes: 8},
			{Handle: 7, Generation: 3, AllocationToken: 0x51, Pointer: 0x20000, LogicalBytes: 16},
		},
	}
	return carrier, row[:], env
}

func TestAsyncStringViewCarrierV4LayoutsExact(t *testing.T) {
	type field struct {
		path   string
		role   AsyncStringViewFieldRoleV4
		offset uint32
		size   uint32
		guard  string
	}
	view := func(leaf string, proof uint32, guard string) []field {
		return []field{
			{leaf + ".ptr", AsyncStringViewFieldPointerV4, 0, 8, guard},
			{leaf + ".len", AsyncStringViewFieldLengthV4, 8, 8, guard},
			{leaf + ".view", AsyncStringViewFieldProofV4, proof, 24, guard},
		}
	}
	optional := view("$?", 24, "$.tag")
	want := []struct {
		kind   AsyncStringViewCarrierKindV4
		size   uint32
		slots  uint32
		leaf   string
		fields []field
	}{
		{AsyncStringViewCarrierDirectV4, 40, 2, "$", view("$", 16, "")},
		{AsyncStringViewCarrierBoxV4, 40, 2, "$.text", view("$.text", 16, "")},
		{AsyncStringViewCarrierGenericV4, 40, 2, "$", view("$", 16, "")},
		{AsyncStringViewCarrierGenericBoxV4, 40, 2, "$.value", view("$.value", 16, "")},
		{AsyncStringViewCarrierOptionalV4, 48, 3, "$?", []field{
			optional[0], optional[1], {"$.tag", AsyncStringViewFieldTagV4, 16, 8, ""}, optional[2],
		}},
	}
	layouts := AsyncStringViewCanonicalLayoutsV4()
	if len(layouts) != len(want) {
		t.Fatalf("canonical layouts = %d, want %d", len(layouts), len(want))
	}
	digests := map[string]bool{}
	for index, layout := range layouts {
		row := want[index]
		if layout.Kind != row.kind || layout.Size != row.size || layout.Align != 8 ||
			layout.SourceSlots != row.slots || layout.ViewLeaves != 1 || layout.OwnedLeaves != 0 ||
			layout.AffineLeaves != 0 || layout.LeafPath != row.leaf || layout.Release != "none" {
			t.Fatalf("layout %d = %+v", index, layout)
		}
		if layout.Size != 8*layout.SourceSlots+24*layout.ViewLeaves {
			t.Fatalf("layout %s breaks carrier_bytes=8*S+24*V", layout.Kind)
		}
		if len(layout.Fields) != len(row.fields) {
			t.Fatalf("layout %s fields = %+v", layout.Kind, layout.Fields)
		}
		for position, got := range layout.Fields {
			expect := row.fields[position]
			if got.Path != expect.path || got.Role != expect.role || got.Offset != expect.offset ||
				got.Size != expect.size || got.Guard != expect.guard {
				t.Fatalf("layout %s field %d = %+v, want %+v", layout.Kind, position, got, expect)
			}
		}
		if err := ValidateAsyncStringViewCarrierLayoutV4(layout); err != nil {
			t.Fatal(err)
		}
		if digests[layout.Digest] || layout.DigestBytes() == ([32]byte{}) {
			t.Fatalf("layout %s digest is not a distinct identity", layout.Kind)
		}
		digests[layout.Digest] = true
	}

	proof := EncodeAsyncStringViewProofV4(AsyncStringViewProofV4{
		Kind: AsyncStringViewParentRetainedV4, LeaseHandle: 0x0102, LeaseGeneration: 0x0304,
	})
	if binary.LittleEndian.Uint32(proof[0:]) != 2 || binary.LittleEndian.Uint32(proof[4:]) != 0 ||
		binary.LittleEndian.Uint64(proof[8:]) != 0x0102 ||
		binary.LittleEndian.Uint64(proof[16:]) != 0x0304 {
		t.Fatalf("ViewProofV4 bytes = %x", proof)
	}
	row := EncodeAsyncStringViewLeaseRowV4(AsyncStringViewLeaseRowV4{
		Kind: 2, LeaseHandle: 1, LeaseGeneration: 2, ParentOwnerHandle: 3,
		ParentOwnerGeneration: 4, SourceAllocationToken: 5, SourcePointer: 6, SourceLogicalBytes: 7,
	})
	for index, offset := range []int{8, 16, 24, 32, 40, 48, 56} {
		if binary.LittleEndian.Uint64(row[offset:]) != uint64(index+1) {
			t.Fatalf("lease row word at %d = %x", offset, row)
		}
	}
	if decoded, err := DecodeAsyncStringViewLeaseRowV4(row[:]); err != nil ||
		decoded.SourceLogicalBytes != 7 {
		t.Fatalf("lease row round trip = %+v, %v", decoded, err)
	}

	layout, carrier, rows, env := asyncStringViewStaticFixtureV4(t)
	if err := ValidateAsyncStringViewCarrierV4(layout, carrier, rows, env); err != nil {
		t.Fatalf("static carrier: %v", err)
	}
	for _, parentLayout := range []AsyncStringViewCarrierLayoutV4{layouts[0], layouts[4]} {
		carrier, rows, env := asyncStringViewParentFixtureV4(t, parentLayout)
		if err := ValidateAsyncStringViewCarrierV4(parentLayout, carrier, rows, env); err != nil {
			t.Fatalf("parent %s carrier: %v", parentLayout.Kind, err)
		}
		value, err := DecodeAsyncStringViewCarrierV4(parentLayout, carrier)
		if err != nil || !value.Some || value.Pointer != 0x20000 || value.Length != 16 ||
			value.Proof.LeaseHandle != 0x91 {
			t.Fatalf("parent %s decode = %+v, %v", parentLayout.Kind, value, err)
		}
	}
	none, err := EncodeAsyncStringViewCarrierV4(layouts[4], AsyncStringViewValueV4{})
	if err != nil || len(none) != 48 {
		t.Fatalf("none carrier = %x, %v", none, err)
	}
	if err := ValidateAsyncStringViewCarrierV4(layouts[4], none, nil, env); err != nil {
		t.Fatalf("none carrier: %v", err)
	}

	projection := AsyncStringViewCarrierContractProjectionV4()
	for _, line := range []string{
		"status=UNSELECTED_CONTRACT\n",
		"string_view=pointer_u64,length_u64,view_proof24\n",
		"view_kinds=static1,parent_retained2\n",
		"lease_row_bytes=64\n",
		"ownership=none\n",
		"selection=none\n",
	} {
		if !strings.Contains(projection, line) {
			t.Fatalf("projection lacks %q:\n%s", line, projection)
		}
	}
	if !strings.HasPrefix(AsyncStringViewCarrierContractDigestV4(), "async-string-view-carrier:") {
		t.Fatal("contract digest prefix")
	}
}

func TestAsyncStringViewCarrierV4RejectsEveryMutation(t *testing.T) {
	counts := map[string][2]int{}
	expect := func(group string, err error) {
		count := counts[group]
		count[1]++
		if err != nil {
			count[0]++
		} else {
			t.Errorf("%s mutation %d was accepted", group, count[1])
		}
		counts[group] = count
	}
	layouts := AsyncStringViewCanonicalLayoutsV4()

	// Layout identity: every mutation fails with the stale digest and again
	// after the digest is restamped, so the exact rebuild is what rejects it.
	for _, base := range layouts {
		mutate := func(change func(*AsyncStringViewCarrierLayoutV4)) {
			layout := base
			layout.Fields = append([]AsyncStringViewCarrierFieldV4(nil), base.Fields...)
			layout.LeaseOps = append([]string(nil), base.LeaseOps...)
			change(&layout)
			expect("layout_stale_digest", ValidateAsyncStringViewCarrierLayoutV4(layout))
			layout.Digest = asyncStringViewLayoutDigestV4(layout)
			expect("layout_restamped", ValidateAsyncStringViewCarrierLayoutV4(layout))
		}
		for index := range base.Fields {
			mutate(func(l *AsyncStringViewCarrierLayoutV4) { l.Fields[index].Offset += 8 })
			mutate(func(l *AsyncStringViewCarrierLayoutV4) { l.Fields[index].Size++ })
			mutate(func(l *AsyncStringViewCarrierLayoutV4) { l.Fields[index].Path += "x" })
			mutate(func(l *AsyncStringViewCarrierLayoutV4) { l.Fields[index].Role += "x" })
			mutate(func(l *AsyncStringViewCarrierLayoutV4) { l.Fields[index].Guard += "g" })
		}
		mutate(func(l *AsyncStringViewCarrierLayoutV4) { l.Fields = l.Fields[1:] })
		mutate(func(l *AsyncStringViewCarrierLayoutV4) {
			l.Fields[0], l.Fields[1] = l.Fields[1], l.Fields[0]
		})
		mutate(func(l *AsyncStringViewCarrierLayoutV4) { l.Size += 8 })
		mutate(func(l *AsyncStringViewCarrierLayoutV4) { l.Align = 4 })
		mutate(func(l *AsyncStringViewCarrierLayoutV4) { l.SourceSlots++ })
		mutate(func(l *AsyncStringViewCarrierLayoutV4) { l.OwnedLeaves = 1 })
		mutate(func(l *AsyncStringViewCarrierLayoutV4) { l.ViewLeaves = 2 })
		mutate(func(l *AsyncStringViewCarrierLayoutV4) { l.AffineLeaves = 1 })
		mutate(func(l *AsyncStringViewCarrierLayoutV4) { l.Schema += "x" })
		mutate(func(l *AsyncStringViewCarrierLayoutV4) { l.TypeName += "x" })
		mutate(func(l *AsyncStringViewCarrierLayoutV4) { l.FieldName += "x" })
		mutate(func(l *AsyncStringViewCarrierLayoutV4) { l.TypeDigest += "0" })
		mutate(func(l *AsyncStringViewCarrierLayoutV4) { l.LeafPath += "x" })
		mutate(func(l *AsyncStringViewCarrierLayoutV4) { l.Release = "free" })
		mutate(func(l *AsyncStringViewCarrierLayoutV4) { l.LeaseOps = l.LeaseOps[1:] })
		mutate(func(l *AsyncStringViewCarrierLayoutV4) {
			l.LeaseOps[0], l.LeaseOps[1] = l.LeaseOps[1], l.LeaseOps[0]
		})
		mutate(func(l *AsyncStringViewCarrierLayoutV4) { l.Kind += "x" })
		for _, other := range layouts {
			if other.Kind != base.Kind {
				mutate(func(l *AsyncStringViewCarrierLayoutV4) { l.Kind = other.Kind })
			}
		}
	}

	flip := func(raw []byte, bit int) []byte {
		out := append([]byte(nil), raw...)
		out[bit/8] ^= 1 << (bit % 8)
		return out
	}
	staticLayout, staticCarrier, staticRow, staticEnv := asyncStringViewStaticFixtureV4(t)
	parentCarrier, parentRow, parentEnv := asyncStringViewParentFixtureV4(t, layouts[0])
	optionalCarrier, optionalRow, optionalEnv := asyncStringViewParentFixtureV4(t, layouts[4])
	type fixture struct {
		name    string
		layout  AsyncStringViewCarrierLayoutV4
		carrier []byte
		row     []byte
		env     AsyncStringViewEnvironmentV4
	}
	fixtures := []fixture{
		{"static", staticLayout, staticCarrier, staticRow, staticEnv},
		{"parent", layouts[0], parentCarrier, parentRow, parentEnv},
		{"optional", layouts[4], optionalCarrier, optionalRow, optionalEnv},
	}
	for _, f := range fixtures {
		if err := ValidateAsyncStringViewCarrierV4(f.layout, f.carrier, f.row, f.env); err != nil {
			t.Fatalf("%s fixture: %v", f.name, err)
		}
		proof := f.layout.proofOffset()
		for bit := 0; bit < 8*AsyncStringViewProofBytesV4; bit++ {
			expect(f.name+"_proof_bit", ValidateAsyncStringViewCarrierV4(f.layout,
				flip(f.carrier, 8*proof+bit), f.row, f.env))
		}
		for bit := 0; bit < 8*AsyncStringViewLeaseRowBytesV4; bit++ {
			expect(f.name+"_lease_row_bit", ValidateAsyncStringViewCarrierV4(f.layout,
				f.carrier, flip(f.row, bit), f.env))
		}
		for bit := 0; bit < 64; bit++ {
			expect(f.name+"_pointer_bit", ValidateAsyncStringViewCarrierV4(f.layout,
				flip(f.carrier, bit), f.row, f.env))
		}
		length := binary.LittleEndian.Uint64(f.carrier[8:])
		for bit := 0; bit < 64; bit++ {
			// A parent view may shrink to an inner view of its parent, so only
			// the length flips that grow it are mutations there.
			if f.name != "static" && length&(1<<bit) != 0 {
				continue
			}
			expect(f.name+"_length_bit", ValidateAsyncStringViewCarrierV4(f.layout,
				flip(f.carrier, 64+bit), f.row, f.env))
		}
		expect(f.name+"_rows", ValidateAsyncStringViewCarrierV4(f.layout, f.carrier, nil, f.env))
		expect(f.name+"_rows", ValidateAsyncStringViewCarrierV4(f.layout, f.carrier,
			append(append([]byte(nil), f.row...), f.row...), f.env))
		expect(f.name+"_rows", ValidateAsyncStringViewCarrierV4(f.layout, f.carrier,
			f.row[:63], f.env))
		expect(f.name+"_size", ValidateAsyncStringViewCarrierV4(f.layout, f.carrier[:len(
			f.carrier)-1], f.row, f.env))
		expect(f.name+"_size", ValidateAsyncStringViewCarrierV4(f.layout,
			append(append([]byte(nil), f.carrier...), 0), f.row, f.env))
	}
	for bit := 0; bit < 64; bit++ {
		expect("optional_tag_bit", ValidateAsyncStringViewCarrierV4(layouts[4],
			flip(optionalCarrier, 128+bit), optionalRow, optionalEnv))
	}
	none, err := EncodeAsyncStringViewCarrierV4(layouts[4], AsyncStringViewValueV4{})
	if err != nil {
		t.Fatal(err)
	}
	for index := range none {
		raw := append([]byte(nil), none...)
		raw[index] = 1
		expect("none_inactive_byte", ValidateAsyncStringViewCarrierV4(layouts[4], raw, nil,
			optionalEnv))
	}
	expect("none_inactive_byte", ValidateAsyncStringViewCarrierV4(layouts[4], none,
		optionalRow, optionalEnv))

	// Named section-9 refusals.
	stale := parentEnv
	stale.Parents = append([]AsyncStringViewParentOwnerV4(nil), parentEnv.Parents...)
	stale.Parents[1].Generation++
	expect("stale_parent", ValidateAsyncStringViewCarrierV4(layouts[0], parentCarrier,
		parentRow, stale))
	released := parentEnv
	released.Parents = parentEnv.Parents[:1]
	expect("early_parent_release", ValidateAsyncStringViewCarrierV4(layouts[0], parentCarrier,
		parentRow, released))
	duplicate := parentEnv
	duplicate.Parents = append(append([]AsyncStringViewParentOwnerV4(nil), parentEnv.Parents...),
		parentEnv.Parents[1])
	expect("duplicate_parent", ValidateAsyncStringViewCarrierV4(layouts[0], parentCarrier,
		parentRow, duplicate))
	moved := staticEnv
	moved.Static.Base = 0x40000
	expect("static_range_substitution", ValidateAsyncStringViewCarrierV4(staticLayout,
		staticCarrier, staticRow, moved))
	expect("static_range_substitution", ValidateAsyncStringViewCarrierV4(staticLayout,
		staticCarrier, staticRow, AsyncStringViewEnvironmentV4{}))
	relabeled := asyncStringViewRelabelStaticV4(parentCarrier, layouts[0].proofOffset())
	staticRowForParent := EncodeAsyncStringViewLeaseRowV4(AsyncStringViewLeaseRowV4{
		Kind: AsyncStringViewStaticV4, SourcePointer: 0x20000, SourceLogicalBytes: 16,
	})
	expect("static_range_substitution", ValidateAsyncStringViewCarrierV4(layouts[0], relabeled,
		staticRowForParent[:], parentEnv))
	for _, value := range []AsyncStringViewValueV4{
		{Some: true, Pointer: 1, Length: AsyncStringViewMaxLengthV4 + 1,
			Proof: AsyncStringViewProofV4{Kind: AsyncStringViewStaticV4}},
		{Some: true, Pointer: 1, Length: 1, Proof: AsyncStringViewProofV4{Kind: 3}},
		{Some: true, Pointer: 1, Length: 1,
			Proof: AsyncStringViewProofV4{Kind: AsyncStringViewParentRetainedV4, LeaseHandle: 1}},
		{Some: false, Pointer: 1},
	} {
		_, err := EncodeAsyncStringViewCarrierV4(layouts[4], value)
		expect("encode", err)
	}
	_, err = EncodeAsyncStringViewCarrierV4(layouts[0], AsyncStringViewValueV4{})
	expect("encode", err)
	nullPointer := append([]byte(nil), staticCarrier...)
	binary.LittleEndian.PutUint64(nullPointer[0:], 0)
	expect("null_pointer", ValidateAsyncStringViewCarrierV4(staticLayout, nullPointer,
		staticRow, staticEnv))
	overflow := append([]byte(nil), staticCarrier...)
	binary.LittleEndian.PutUint64(overflow[0:], ^uint64(0))
	overflowRow := EncodeAsyncStringViewLeaseRowV4(AsyncStringViewLeaseRowV4{
		Kind: AsyncStringViewStaticV4, SourcePointer: ^uint64(0), SourceLogicalBytes: 42,
	})
	expect("range_overflow", ValidateAsyncStringViewCarrierV4(staticLayout, overflow,
		overflowRow[:], staticEnv))
	for _, kind := range []AsyncStringViewCarrierKindV4{"", "string_owned", "optional_box"} {
		_, err := NewAsyncStringViewCarrierLayoutV4(kind, "String", "")
		expect("layout_constructor", err)
	}
	for _, name := range []string{"", "a b", "a,b", "a\nb", "a;b"} {
		_, err := NewAsyncStringViewCarrierLayoutV4(AsyncStringViewCarrierDirectV4, name, "")
		expect("layout_constructor", err)
	}
	_, err = NewAsyncStringViewCarrierLayoutV4(AsyncStringViewCarrierBoxV4, "StringBox", "")
	expect("layout_constructor", err)
	_, err = NewAsyncStringViewCarrierLayoutV4(AsyncStringViewCarrierDirectV4, "String", "text")
	expect("layout_constructor", err)

	total, rejected := 0, 0
	for group, count := range counts {
		total += count[1]
		rejected += count[0]
		t.Logf("mutation group %s: %d/%d rejected", group, count[0], count[1])
	}
	t.Logf("mutations rejected: %d/%d", rejected, total)
	if rejected != total || total < 2500 {
		t.Fatalf("rejected %d of %d mutations", rejected, total)
	}
}

func asyncStringViewRelabelStaticV4(carrier []byte, proof int) []byte {
	out := append([]byte(nil), carrier...)
	staticProof := EncodeAsyncStringViewProofV4(AsyncStringViewProofV4{
		Kind: AsyncStringViewStaticV4,
	})
	copy(out[proof:], staticProof[:])
	return out
}
