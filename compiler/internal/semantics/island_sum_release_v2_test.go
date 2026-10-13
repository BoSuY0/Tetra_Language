package semantics

import (
	"strings"
	"testing"
)

func TestIslandSumDropAuthorityV2(t *testing.T) {
	for _, test := range []struct{ name, body, want string }{
		{"enum", "let value: Owner = Owner.held(core.island_new(64))\n        drop(value)", ""},
		{"optional", "let value: island? = core.island_new(64)\n        drop(value)", ""},
		{"none", "let value: island? = none\n        drop(value)", ""},
		{"empty", "let value: Owner = Owner.empty\n        drop(value)", ""},
		{"enum-twice", `let value: Owner = Owner.held(core.island_new(64))
        drop(value)
        drop(value)`, "dropped resource"},
		{"optional-twice", `let value: island? = core.island_new(64)
        drop(value)
        drop(value)`, "dropped resource"},
		{"enum-borrow-after-drop", `let value: Owner = Owner.held(core.island_new(64))
        match value:
        case Owner.held(owner):
            let bytes: []u8 = core.island_make_u8(owner, 1)
            drop(value)
            return bytes[0]
        case Owner.empty:
            return 1`, "consumed value"},
		{"optional-borrow-after-drop", `let value: island? = core.island_new(64)
        if let owner = value:
            let bytes: []u8 = core.island_make_u8(owner, 1)
            drop(value)
            return bytes[0]`, "consumed value"},
		{"borrowed-payload", `let owner: island = core.island_new(64)
        let value: Owner = Owner.held(owner)
        drop(value)
        let bytes: []u8 = core.island_make_u8(owner, 1)`, "consumed value"},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := checkIslandAggregateSourceV2(t, `enum Owner:
    case empty
    case held(island)
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        `+test.body+`
        return 0
`)
			if test.want == "" {
				if err != nil {
					t.Fatal(err)
				}
			} else if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("ownership error = %v, want %q", err, test.want)
			}
		})
	}
}

func TestIslandSumOverwriteRemainsQuarantinedV2(t *testing.T) {
	checked, err := checkIslandAggregateSourceV2(t, `func main() -> Int
uses alloc, islands, mem:
    unsafe:
        var value: island? = core.island_new(64)
        value = core.island_new(64)
        return 0
`)
	if err != nil {
		t.Fatal(err)
	}
	if checked.FuncSigs["main"].ReleaseLifecycleUnsupported == "" {
		t.Fatal("Island replacement lacks its physical move proof")
	}
}

func TestIslandSumLeafLayoutV2(t *testing.T) {
	checked, err := checkIslandAggregateSourceV2(t, `struct Box:
    bytes: []u8
    owner: island
enum Owner:
    case empty
    case held(Int, Box, island)
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let value: Owner = Owner.held(9, Box(bytes: core.make_u8(3),
            owner: core.island_new(64)), core.island_new(64))
        return 0
`)
	if err != nil {
		t.Fatal(err)
	}
	leaves, ok := OwnedReleaseSumLeavesV2("Owner", checked.Types)
	if !ok || len(leaves) != 3 {
		t.Fatalf("leaves = %+v, supported=%t", leaves, ok)
	}
	for i, want := range []OwnedAllocationLeafV1{
		{Path: "held.1.bytes", TypeName: "[]u8", Offset: 2},
		{Path: "held.1.owner", TypeName: "island", Offset: 4},
		{Path: "held.2", TypeName: "island", Offset: 5},
	} {
		if leaves[i].OwnedAllocationLeafV1 != want || leaves[i].Case != "held" {
			t.Fatalf("leaf %d = %+v, want %+v in held", i, leaves[i], want)
		}
	}
	if _, ok := OwnedAllocationSumLeavesV1("Owner", checked.Types); ok {
		t.Fatal("legacy heap-only sum discovery admitted Island authority")
	}
}
