package semantics

import (
	"strings"
	"testing"
	"tetra_language/compiler/frontend/syntax"
)

func TestDefaultRawLayoutReducesPaddingAndPreservesLogicalSlots(t *testing.T) {
	parse, err := frontend.Parse([]byte(`
struct Compact:
    first: u8
    value: u64
    last: u8
repr(C) struct ABI:
    first: u8
    value: u64
    last: u8
func main() -> Int:
    return 0
`))
	if err != nil {
		t.Fatal(err)
	}
	checked, err := Check(parse)
	if err != nil {
		t.Fatal(err)
	}
	compact, err := LayoutOf("Compact", checked.Types)
	if err != nil {
		t.Fatal(err)
	}
	abi, err := LayoutOf("ABI", checked.Types)
	if err != nil {
		t.Fatal(err)
	}
	if compact.Size != 16 || abi.Size != 24 || compact.Fields[0].ByteOffset != 8 ||
		compact.Fields[1].ByteOffset != 0 || compact.Fields[1].SlotOffset != 1 ||
		abi.Fields[1].ByteOffset != 8 {
		t.Fatalf("compact=%+v, C ABI=%+v", compact, abi)
	}
}

func TestRawBoolSumsUseOneByteOutsideLockedLayouts(t *testing.T) {
	parse, err := frontend.Parse([]byte(`
enum ValueFirst:
    case value(Bool)
    case empty
enum EmptyFirst:
    case empty
    case value(Bool)
repr(u8) enum Stable:
    case empty
    case value(Bool)
struct Record:
    flag: Bool?
    next: u8
repr(C) struct Locked:
    record: Record
func main() -> Int:
    return 0
`))
	if err != nil {
		t.Fatal(err)
	}
	checked, err := Check(parse)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		typeName string
		bytes    int
	}{
		{"bool?", 1}, {"ValueFirst", 1}, {"EmptyFirst", 1},
		{"Stable", 2}, {"Record", 2}, {"Locked", 3},
	} {
		layout, err := LayoutOf(tc.typeName, checked.Types)
		if err != nil || layout.Size != tc.bytes || layout.Align != 1 {
			t.Errorf("%s layout = %+v, %v; want size %d and alignment 1",
				tc.typeName, layout, err, tc.bytes)
		}
	}
}

func TestRawPointerOptionalTypesHaveDistinctPayloads(t *testing.T) {
	parsed, err := frontend.Parse([]byte(`
typealias Address = *const u8
typealias MaybeAddress = Address?
func via_alias(x: MaybeAddress) -> Int:
    return 0
func direct(x: *const u8?) -> Int:
    return 0
func pointee(x: *mut MaybeAddress) -> Int:
    return 0
func tuple_value(x: (*const u8,)?) -> Int:
    return 0
func pointed_tuple(x: *mut (u8?,)) -> Int:
    return 0
func main() -> Int:
    return 0
`))
	if err != nil {
		t.Fatal(err)
	}
	checked, err := Check(parsed)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		fn, payload string
		kind        TypeKind
		size        int
	}{
		{"via_alias", "*const u8", TypeOptional, 16},
		{"direct", "*const u8", TypeOptional, 16},
		{"pointee", "(*const u8)?", TypePtr, 8},
		{"tuple_value", "(*const u8,)", TypeOptional, 16},
		{"pointed_tuple", "(u8?,)", TypePtr, 8},
	} {
		name := checked.FuncSigs[tc.fn].ParamTypes[0]
		info, err := ensureTypeInfo(name, checked.Types)
		size, layoutErr := LayoutOf(name, checked.Types)
		if err != nil || layoutErr != nil || info.Kind != tc.kind ||
			info.ElemType != tc.payload || size.Size != tc.size {
			t.Errorf("%s: %q is %+v, bytes=%d (%v, %v)", tc.fn, name, info, size.Size,
				err, layoutErr)
		}
	}
}

func TestRawLayoutBoundaries(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want string
	}{
		{"cast needs unsafe", `
func main() -> Int:
    let p = 0usize as *const u16
    return 0
`, "raw pointer casts require an unsafe block"},
		{"read needs unsafe", `
func load(p: *const u16) -> u16:
    return p.read()
func main() -> Int:
    return 0
`, "raw pointer read requires an unsafe block"},
		{"const cannot write", `
func store(p: *const u16):
    unsafe:
        p.write(1u16)
func main() -> Int:
    return 0
`, "cannot write through a *const pointer"},
		{"unknown pointee", `
func accept(p: *const Missing):
    return
func main() -> Int:
    return 0
`, "invalid pointee"},
		{"union projection needs unsafe", `
union Number:
    low: u8
    word: u16
func get(n: Number) -> u8:
    return n.low
func main() -> Int:
    return 0
`, "union field access requires an unsafe block"},
		{"unaligned repr", `
repr(align(3)) struct Sample:
    byte: u8
func main() -> Int:
    return 0
`, "requires a power of two"},
		{"transparent needs one field", `
repr(transparent) struct Sample:
    low: u8
    high: u8
func main() -> Int:
    return 0
`, "exactly one field"},
		{"pack range exceeds word", `
func main() -> Int:
    return pack_bits(0u8, 1u8, 7, 2) as Int
`, "exceeds 8-bit storage"},
		{"packed constant too large", `
func main() -> Int:
    return pack_bits(0u8, 16u8, 4, 4) as Int
`, "does not fit in 4 bits"},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			parse, err := frontend.Parse([]byte(test.src))
			if err == nil {
				_, err = Check(parse)
			}
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("error = %v, want %q", err, test.want)
			}
		})
	}
}
