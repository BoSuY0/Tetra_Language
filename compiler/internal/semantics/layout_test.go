package semantics

import (
	"strings"
	"testing"
	"tetra_language/compiler/internal/frontend"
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
