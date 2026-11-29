package runtimeabi

import (
	"encoding/binary"
	"fmt"
	"strings"
	"testing"
)

type asyncCollectionRowV4 struct {
	kind     AsyncCollectionCarrierKindV4
	typeName string
	leaf     string
	size     uint32
	fields   string
}

func asyncCollectionTableV4() []asyncCollectionRowV4 {
	return []asyncCollectionRowV4{
		{AsyncCollectionOwnedSliceU8V4, "[]u8", "", 24,
			"value.ptr:0:8 value.len:8:8 value:16:8"},
		{AsyncCollectionOwnedSliceI32V4, "[]i32", "", 24,
			"value.ptr:0:8 value.len:8:8 value:16:8"},
		{AsyncCollectionOwnedSliceU16V4, "[]u16", "", 24,
			"value.ptr:0:8 value.len:8:8 value:16:8"},
		{AsyncCollectionOptionalSliceI32V4, "[]i32?", "", 32,
			"value.some.ptr:0:8 value.some.len:8:8 value.tag:16:8 value.some:24:8"},
		{AsyncCollectionBoxSliceI32V4, "lib.async_slice_lanes.I32SliceBox", "values", 24,
			"value.values.ptr:0:8 value.values.len:8:8 value.values:16:8"},
		{AsyncCollectionBoxSliceI32V4, "lib.async_slice_shapes.Box__T__5b__5d_i32", "value", 24,
			"value.value.ptr:0:8 value.value.len:8:8 value.value:16:8"},
		{AsyncCollectionGenericSliceI32V4, "[]i32", "", 24,
			"value.ptr:0:8 value.len:8:8 value:16:8"},
		{AsyncCollectionSliceRouteV4, "lib.async_slice_shapes.SliceRoute", "raw", 32,
			"value.ordinal:0:8 value.raw.0.ptr:8:8 value.raw.0.len:16:8 value.raw.0:24:8"},
		{AsyncCollectionBorrowedSliceBoolV4, "[]bool", "", 40,
			"value.ptr:0:8 value.len:8:8 value:16:24"},
	}
}

func asyncCollectionFieldsTextV4(layout AsyncCollectionCarrierLayoutV4) string {
	parts := make([]string, 0, len(layout.Fields))
	for _, field := range layout.Fields {
		parts = append(parts, field.Path+":"+itoaV4(field.Offset)+":"+itoaV4(field.Size))
	}
	return strings.Join(parts, " ")
}

func itoaV4(v uint32) string {
	if v == 0 {
		return "0"
	}
	var buf [10]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	return string(buf[i:])
}

func TestAsyncCollectionCarrierV4LayoutsExact(t *testing.T) {
	table := asyncCollectionTableV4()
	canonical := AsyncCollectionCanonicalLayoutsV4()
	if len(canonical) != len(table) {
		t.Fatalf("canonical layouts = %d, want %d", len(canonical), len(table))
	}
	digests := map[string]bool{}
	for i, row := range table {
		layout, err := NewAsyncCollectionCarrierLayoutV4(row.kind, row.typeName, row.leaf)
		if err != nil {
			t.Fatalf("%s: %v", row.kind, err)
		}
		if err := ValidateAsyncCollectionCarrierLayoutV4(layout); err != nil {
			t.Fatalf("%s: %v", row.kind, err)
		}
		if layout.Size != row.size || layout.Align != 8 {
			t.Fatalf("%s size/align = %d/%d, want %d/8", row.kind, layout.Size, layout.Align,
				row.size)
		}
		formula := 8*layout.SourceSlots + 8*layout.OwnedLeaves + 24*layout.ViewLeaves +
			24*layout.AffineLeaves
		if formula != row.size || layout.AffineLeaves != 0 {
			t.Fatalf("%s formula = %d, want %d", row.kind, formula, row.size)
		}
		if got := asyncCollectionFieldsTextV4(layout); got != row.fields {
			t.Fatalf("%s fields = %q, want %q", row.kind, got, row.fields)
		}
		if layout.Status != "UNSELECTED_CONTRACT" || layout.Selection != "NONE" {
			t.Fatalf("%s status/selection = %s/%s", row.kind, layout.Status, layout.Selection)
		}
		if canonical[i].Digest != layout.Digest {
			t.Fatalf("%s canonical digest differs", row.kind)
		}
		if digests[layout.Digest] {
			t.Fatalf("%s digest is not unique", row.kind)
		}
		digests[layout.Digest] = true
	}
	borrowed := canonical[len(canonical)-1]
	if borrowed.Ownership != "borrow" || borrowed.OwnedLeaves != 0 || borrowed.ViewLeaves != 1 {
		t.Fatalf("borrowed []bool sidecars = %+v", borrowed)
	}
	if AsyncCollectionViewProofBytesV4 != 24 || AsyncCollectionLeaseRowBytesV4 != 64 ||
		AsyncCollectionLeaseSourceLogicalOffsetV4 != 56 || AsyncCollectionMaxLengthV4 != 1<<31-1 ||
		AsyncCollectionMaxLogicalBytesV4 != 8388608 {
		t.Fatalf("view proof or lease row constants differ")
	}
	if !strings.HasPrefix(AsyncCollectionCarrierContractDigestV4(),
		"async-collection-contract:sha256:") {
		t.Fatalf("contract digest prefix differs")
	}
	if AsyncCollectionCarrierContractDigestV4() != AsyncCollectionCarrierContractDigestV4() {
		t.Fatalf("contract digest is not stable")
	}
	for _, bad := range []struct {
		kind AsyncCollectionCarrierKindV4
		name string
		leaf string
	}{
		{"owned_slice_u32", "[]u32", ""},
		{AsyncCollectionOwnedSliceI32V4, "[]u16", ""},
		{AsyncCollectionOwnedSliceI32V4, "[]i32", "x"},
		{AsyncCollectionBoxSliceI32V4, "[]i32", "values"},
		{AsyncCollectionBoxSliceI32V4, "lib.m.Box", ""},
		{AsyncCollectionSliceRouteV4, "lib.m.Route?", "raw"},
		{AsyncCollectionBorrowedSliceBoolV4, "[]u8", ""},
	} {
		_, err := NewAsyncCollectionCarrierLayoutV4(bad.kind, bad.name, bad.leaf)
		if AsyncCollectionCarrierCodeV4(err) != AsyncCollectionCodeKindV4 {
			t.Fatalf("%s %s %q: err = %v", bad.kind, bad.name, bad.leaf, err)
		}
	}
}

func asyncCollectionLayoutV4(
	t *testing.T,
	kind AsyncCollectionCarrierKindV4,
) AsyncCollectionCarrierLayoutV4 {
	t.Helper()
	for _, layout := range AsyncCollectionCanonicalLayoutsV4() {
		if layout.Kind == kind {
			return layout
		}
	}
	t.Fatalf("no layout %s", kind)
	return AsyncCollectionCarrierLayoutV4{}
}

func asyncCollectionGoodValueV4(
	layout AsyncCollectionCarrierLayoutV4,
) AsyncCollectionCarrierValueV4 {
	value := AsyncCollectionCarrierValueV4{Active: true, Pointer: 0x10000, Length: 3, Token: 77}
	if layout.ViewLeaves == 1 {
		value.Token = 0
		value.View = AsyncCollectionViewProofV4{Kind: 2, LeaseHandle: 9, LeaseGeneration: 4}
	}
	return value
}

func TestAsyncCollectionCarrierV4RejectsEveryMutation(t *testing.T) {
	type mutation struct {
		name string
		code string
		run  func() error
	}
	var cases []mutation
	add := func(name, code string, run func() error) {
		cases = append(cases, mutation{name, code, run})
	}
	for _, base := range AsyncCollectionCanonicalLayoutsV4() {
		base := base
		label := string(base.Kind) + ":" + base.TypeName
		layoutCase := func(name, code string, edit func(*AsyncCollectionCarrierLayoutV4)) {
			add(label+"/"+name, code, func() error {
				layout := base
				layout.Fields = append([]AsyncCollectionCarrierFieldV4(nil), base.Fields...)
				edit(&layout)
				return ValidateAsyncCollectionCarrierLayoutV4(layout)
			})
		}
		for i := range base.Fields {
			i := i
			layoutCase("offset"+itoaV4(uint32(i)), AsyncCollectionCodeFieldV4,
				func(l *AsyncCollectionCarrierLayoutV4) { l.Fields[i].Offset += 8 })
			layoutCase("field_size"+itoaV4(uint32(i)), AsyncCollectionCodeFieldV4,
				func(l *AsyncCollectionCarrierLayoutV4) { l.Fields[i].Size += 8 })
			layoutCase("guard"+itoaV4(uint32(i)), AsyncCollectionCodeFieldV4,
				func(l *AsyncCollectionCarrierLayoutV4) { l.Fields[i].GuardValue ^= 1 })
		}
		layoutCase("size", AsyncCollectionCodeSizeV4,
			func(l *AsyncCollectionCarrierLayoutV4) { l.Size += 8 })
		layoutCase("align", AsyncCollectionCodeSizeV4,
			func(l *AsyncCollectionCarrierLayoutV4) { l.Align = 4 })
		layoutCase("sidecar_count", AsyncCollectionCodeSizeV4,
			func(l *AsyncCollectionCarrierLayoutV4) { l.OwnedLeaves++ })
		layoutCase("affine_leaf", AsyncCollectionCodeSizeV4,
			func(l *AsyncCollectionCarrierLayoutV4) { l.AffineLeaves = 1; l.Size += 24 })
		layoutCase("elem_bytes", AsyncCollectionCodeKindV4,
			func(l *AsyncCollectionCarrierLayoutV4) { l.ElemBytes = 8 })
		layoutCase("ownership", AsyncCollectionCodeKindV4,
			func(l *AsyncCollectionCarrierLayoutV4) { l.Ownership = "shared" })
		layoutCase("status", AsyncCollectionCodeContractV4,
			func(l *AsyncCollectionCarrierLayoutV4) { l.Status = "SELECTED" })
		layoutCase("selection", AsyncCollectionCodeContractV4,
			func(l *AsyncCollectionCarrierLayoutV4) { l.Selection = "DEFAULT" })
		layoutCase("digest", AsyncCollectionCodeDigestV4,
			func(l *AsyncCollectionCarrierLayoutV4) { l.Digest = strings.Repeat("0", 64) })

		good := asyncCollectionGoodValueV4(base)
		encoded, err := EncodeAsyncCollectionCarrierV4(base, good)
		if err != nil {
			t.Fatalf("%s encode: %v", label, err)
		}
		if decoded, err := DecodeAsyncCollectionCarrierV4(base, encoded); err != nil ||
			decoded != good {
			t.Fatalf("%s round trip = %+v, %v", label, decoded, err)
		}
		byteCase := func(name, code string, edit func([]byte) []byte) {
			add(label+"/"+name, code, func() error {
				raw := edit(append([]byte(nil), encoded...))
				_, err := DecodeAsyncCollectionCarrierV4(base, raw)
				return err
			})
		}
		put := func(raw []byte, offset uint32, v uint64) []byte {
			binary.LittleEndian.PutUint64(raw[offset:], v)
			return raw
		}
		ptr, _ := asyncCollectionFieldV4(base, AsyncCollectionFieldPointerV4)
		length, _ := asyncCollectionFieldV4(base, AsyncCollectionFieldLengthV4)
		byteCase("short_span", AsyncCollectionCodeSpanV4,
			func(r []byte) []byte { return r[:len(r)-1] })
		byteCase("long_span", AsyncCollectionCodeSpanV4,
			func(r []byte) []byte { return append(r, 0) })
		byteCase("length_high_bits", AsyncCollectionCodeLengthV4,
			func(r []byte) []byte { return put(r, length.Offset, 1<<32|3) })
		byteCase("length_int32_max", AsyncCollectionCodeLengthV4,
			func(r []byte) []byte { return put(r, length.Offset, 1<<31) })
		byteCase("logical_limit", AsyncCollectionCodeLengthV4, func(r []byte) []byte {
			return put(r, length.Offset, AsyncCollectionMaxLogicalBytesV4/uint64(base.ElemBytes)+1)
		})
		byteCase("pointer_zero", AsyncCollectionCodePointerV4,
			func(r []byte) []byte { return put(r, ptr.Offset, 0) })
		if base.ElemBytes > 1 {
			byteCase("pointer_misaligned", AsyncCollectionCodePointerV4,
				func(r []byte) []byte { return put(r, ptr.Offset, 0x10001) })
		}
		if token, ok := asyncCollectionFieldV4(base, AsyncCollectionFieldTokenV4); ok {
			byteCase("token_zero", AsyncCollectionCodeTokenV4,
				func(r []byte) []byte { return put(r, token.Offset, 0) })
		}
		if tag, ok := asyncCollectionFieldV4(base, AsyncCollectionFieldTagV4); ok {
			byteCase("tag_two", AsyncCollectionCodeGuardV4,
				func(r []byte) []byte { return put(r, tag.Offset, 2) })
			byteCase("tag_high_bits", AsyncCollectionCodeGuardV4,
				func(r []byte) []byte { return put(r, tag.Offset, 1<<32|1) })
			for _, field := range base.Fields {
				if field.Guard == "" {
					continue
				}
				field := field
				byteCase("inactive_byte_"+field.Path, AsyncCollectionCodeInactiveV4,
					func(r []byte) []byte {
						out := make([]byte, len(r))
						out[field.Offset+field.Size-1] = 1
						return out
					})
			}
		}
		if ord, ok := asyncCollectionFieldV4(base, AsyncCollectionFieldOrdinalV4); ok {
			byteCase("ordinal_range", AsyncCollectionCodeGuardV4,
				func(r []byte) []byte { return put(r, ord.Offset, 2) })
			byteCase("ordinal_high_bits", AsyncCollectionCodeGuardV4,
				func(r []byte) []byte { return put(r, ord.Offset, 1<<32) })
			for _, field := range base.Fields {
				if field.Guard == "" {
					continue
				}
				field := field
				byteCase("inactive_byte_"+field.Path, AsyncCollectionCodeInactiveV4,
					func(r []byte) []byte {
						out := make([]byte, len(r))
						out[ord.Offset] = 1
						out[field.Offset] = 0x80
						return out
					})
			}
		}
		if view, ok := asyncCollectionFieldV4(base, AsyncCollectionFieldViewProofV4); ok {
			byteCase("view_kind_zero", AsyncCollectionCodeViewProofV4, func(r []byte) []byte {
				binary.LittleEndian.PutUint32(r[view.Offset:], 0)
				return r
			})
			byteCase("view_kind_three", AsyncCollectionCodeViewProofV4, func(r []byte) []byte {
				binary.LittleEndian.PutUint32(r[view.Offset:], 3)
				return r
			})
			byteCase("view_static", AsyncCollectionCodeViewProofV4, func(r []byte) []byte {
				binary.LittleEndian.PutUint32(r[view.Offset:], 1)
				return r
			})
			byteCase("view_static_no_lease", AsyncCollectionCodeViewProofV4,
				func(r []byte) []byte {
					binary.LittleEndian.PutUint32(r[view.Offset:], 1)
					put(r, view.Offset+8, 0)
					return put(r, view.Offset+16, 0)
				})
			byteCase("view_handle_zero", AsyncCollectionCodeViewProofV4,
				func(r []byte) []byte { return put(r, view.Offset+8, 0) })
			byteCase("view_generation_zero", AsyncCollectionCodeViewProofV4,
				func(r []byte) []byte { return put(r, view.Offset+16, 0) })
			byteCase("view_reserved", AsyncCollectionCodeReservedV4, func(r []byte) []byte {
				binary.LittleEndian.PutUint32(r[view.Offset+4:], 1)
				return r
			})
		}
		if base.ViewLeaves == 0 {
			set7 := AsyncSliceU8TransferEntryV3{Token: 77, Pointer: 0x10000, Domain: 5,
				Authority: 6, Logical: 3 * uint64(base.ElemBytes)}
			row := AsyncCollectionTransferRowV4(set7)
			decoded, err := DecodeAsyncCollectionTransferRowV4(
				EncodeAsyncCollectionTransferRowV4(row))
			if err != nil || decoded != row {
				t.Fatalf("%s transfer row round trip: %+v, %v", label, decoded, err)
			}
			if err := ValidateAsyncCollectionTransferRowV4(base, good, row); err != nil {
				t.Fatalf("%s transfer row: %v", label, err)
			}
			rowCase := func(name string, edit func(*AsyncCollectionTransferRowV4)) {
				add(label+"/transfer_"+name, AsyncCollectionCodeTransferV4, func() error {
					mutated := row
					edit(&mutated)
					return ValidateAsyncCollectionTransferRowV4(base, good, mutated)
				})
			}
			rowCase("replacement_token", func(r *AsyncCollectionTransferRowV4) { r.Token++ })
			rowCase("interior_pointer", func(r *AsyncCollectionTransferRowV4) { r.Pointer += 4 })
			rowCase("logical", func(r *AsyncCollectionTransferRowV4) { r.Logical++ })
			rowCase("forged_domain", func(r *AsyncCollectionTransferRowV4) { r.Domain = 0 })
			rowCase("forged_authority", func(r *AsyncCollectionTransferRowV4) { r.Authority = 0 })
			rowCase("interior_flag", func(r *AsyncCollectionTransferRowV4) { r.Flags = 1 })
			rowCase("envelope_flag", func(r *AsyncCollectionTransferRowV4) { r.Flags = 2 })
		}
	}

	boolLayout := asyncCollectionLayoutV4(t, AsyncCollectionBorrowedSliceBoolV4)
	boolValue := asyncCollectionGoodValueV4(boolLayout)
	lease := AsyncCollectionLeaseRowV4{Kind: 2, LeaseHandle: 9, LeaseGeneration: 4,
		ParentOwnerHandle: 1, ParentOwnerGeneration: 2, SourceToken: 31,
		SourcePointer: 0x10000, SourceLogicalBytes: 16}
	if err := ValidateAsyncCollectionLeaseRowV4(boolLayout, boolValue, lease); err != nil {
		t.Fatalf("lease row: %v", err)
	}
	if decoded, err := DecodeAsyncCollectionLeaseRowV4(
		EncodeAsyncCollectionLeaseRowV4(lease)); err != nil || decoded != lease {
		t.Fatalf("lease row round trip = %+v, %v", decoded, err)
	}
	leaseCase := func(name string, edit func(*AsyncCollectionLeaseRowV4)) {
		add("lease_"+name, AsyncCollectionCodeLeaseRowV4, func() error {
			row := lease
			edit(&row)
			return ValidateAsyncCollectionLeaseRowV4(boolLayout, boolValue, row)
		})
	}
	leaseCase("kind_static", func(r *AsyncCollectionLeaseRowV4) { r.Kind = 1 })
	leaseCase("handle", func(r *AsyncCollectionLeaseRowV4) { r.LeaseHandle++ })
	leaseCase("generation", func(r *AsyncCollectionLeaseRowV4) { r.LeaseGeneration++ })
	leaseCase("parent_zero", func(r *AsyncCollectionLeaseRowV4) { r.ParentOwnerHandle = 0 })
	leaseCase("parent_generation_zero",
		func(r *AsyncCollectionLeaseRowV4) { r.ParentOwnerGeneration = 0 })
	leaseCase("source_token_zero", func(r *AsyncCollectionLeaseRowV4) { r.SourceToken = 0 })
	leaseCase("range_before", func(r *AsyncCollectionLeaseRowV4) { r.SourcePointer += 1 })
	leaseCase("range_after", func(r *AsyncCollectionLeaseRowV4) { r.SourceLogicalBytes = 2 })
	leaseCase("range_wrap", func(r *AsyncCollectionLeaseRowV4) {
		r.SourceLogicalBytes = ^uint64(0)
	})
	add("lease_reserved", AsyncCollectionCodeReservedV4, func() error {
		raw := EncodeAsyncCollectionLeaseRowV4(lease)
		raw[AsyncCollectionLeaseReservedOffsetV4] = 1
		_, err := DecodeAsyncCollectionLeaseRowV4(raw)
		return err
	})
	add("lease_short", AsyncCollectionCodeSpanV4, func() error {
		_, err := DecodeAsyncCollectionLeaseRowV4(make([]byte, 63))
		return err
	})
	ownedI32 := asyncCollectionLayoutV4(t, AsyncCollectionOwnedSliceI32V4)
	add("owned_lease_row", AsyncCollectionCodeLeaseRowV4, func() error {
		return ValidateAsyncCollectionLeaseRowV4(ownedI32, asyncCollectionGoodValueV4(ownedI32),
			lease)
	})
	add("borrowed_transfer_row", AsyncCollectionCodeTransferV4, func() error {
		return ValidateAsyncCollectionTransferRowV4(boolLayout, boolValue,
			AsyncCollectionTransferRowV4{Token: 1, Pointer: 0x10000, Domain: 1, Authority: 1,
				Logical: 3})
	})
	for _, size := range []int{0, TaskResultTransportV2EntryBytes - 1,
		TaskResultTransportV2EntryBytes + 1} {
		add(fmt.Sprintf("transfer_row_bytes_%d", size), AsyncCollectionCodeTransferV4,
			func() error {
				_, err := DecodeAsyncCollectionTransferRowV4(make([]byte, size))
				return err
			})
	}
	add("borrowed_token", AsyncCollectionCodeTokenV4, func() error {
		value := boolValue
		value.Token = 5
		_, err := EncodeAsyncCollectionCarrierV4(boolLayout, value)
		return err
	})
	add("owned_view_proof", AsyncCollectionCodeViewProofV4, func() error {
		value := asyncCollectionGoodValueV4(ownedI32)
		value.View.Kind = 2
		_, err := EncodeAsyncCollectionCarrierV4(ownedI32, value)
		return err
	})
	add("owned_inactive", AsyncCollectionCodeGuardV4, func() error {
		_, err := EncodeAsyncCollectionCarrierV4(ownedI32, AsyncCollectionCarrierValueV4{})
		return err
	})
	optional := asyncCollectionLayoutV4(t, AsyncCollectionOptionalSliceI32V4)
	add("none_with_token", AsyncCollectionCodeInactiveV4, func() error {
		_, err := EncodeAsyncCollectionCarrierV4(optional, AsyncCollectionCarrierValueV4{Token: 4})
		return err
	})
	route := asyncCollectionLayoutV4(t, AsyncCollectionSliceRouteV4)
	add("route_empty_active", AsyncCollectionCodeGuardV4, func() error {
		value := asyncCollectionGoodValueV4(route)
		value.Ordinal = 1
		_, err := EncodeAsyncCollectionCarrierV4(route, value)
		return err
	})
	add("unknown_kind", AsyncCollectionCodeKindV4, func() error {
		layout := ownedI32
		layout.Kind = "owned_slice_u32"
		return ValidateAsyncCollectionCarrierLayoutV4(layout)
	})

	byCode := map[string]int{}
	for _, tc := range cases {
		err := tc.run()
		if err == nil {
			t.Fatalf("%s: mutation accepted", tc.name)
		}
		if got := AsyncCollectionCarrierCodeV4(err); got != tc.code {
			t.Fatalf("%s: code = %q (%v), want %s", tc.name, got, err, tc.code)
		}
		byCode[tc.code]++
	}
	// Inactive optional and route values round-trip exactly as zero payloads.
	for _, tc := range []struct {
		layout AsyncCollectionCarrierLayoutV4
		value  AsyncCollectionCarrierValueV4
	}{
		{optional, AsyncCollectionCarrierValueV4{}},
		{route, AsyncCollectionCarrierValueV4{Ordinal: 1}},
		{ownedI32, AsyncCollectionCarrierValueV4{Active: true, Pointer: 0x10000, Token: 8}},
	} {
		raw, err := EncodeAsyncCollectionCarrierV4(tc.layout, tc.value)
		if err != nil {
			t.Fatalf("%s encode %+v: %v", tc.layout.Kind, tc.value, err)
		}
		got, err := DecodeAsyncCollectionCarrierV4(tc.layout, raw)
		if err != nil || got != tc.value {
			t.Fatalf("%s decode = %+v, %v", tc.layout.Kind, got, err)
		}
	}
	t.Logf("rejected %d of %d mutations; by code %v", len(cases), len(cases), byCode)
}
