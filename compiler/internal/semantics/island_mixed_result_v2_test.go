package semantics

import (
	"strings"
	"testing"
)

func TestIslandMixedConditionalOwnershipV2(t *testing.T) {
	for _, test := range []struct{ name, action, want string }{
		{"copy", "let moved: Owner = value\n        drop(moved)", ""},
		{"copy-source", "let moved: Owner = value\n        drop(value)", "consumed value"},
		{"double-drop", "drop(value)\n        drop(value)", "consumed value"},
		{"copy-double-drop", "let moved: Owner = value\n        drop(moved)\n        drop(moved)",
			"consumed value"},
		{"borrowed-heap", `match value:
        case Owner.held(arena, bytes):
            drop(value)
            return bytes[0]
        case Owner.empty:
            return 0`, "consumed value"},
		{"borrowed-island", `match value:
        case Owner.held(arena, bytes):
            let view: []u8 = core.island_make_u8(arena, 1)
            drop(value)
            return view[0]
        case Owner.empty:
            return 0`, "consumed value"},
	} {
		t.Run(test.name, func(t *testing.T) {
			checked, err := checkIslandAggregateSourceV2(t, `enum Owner:
    case empty
    case held(island, []u8)
func create(flag: Bool) -> Owner
uses alloc, islands, mem:
    unsafe:
        if flag:
            return Owner.held(core.island_new(64), make_u8(8))
        return Owner.empty
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let value: Owner = create(true)
        `+test.action+`
        return 0
`)
			if test.want == "" {
				if err != nil {
					t.Fatal(err)
				}
				if sig := checked.FuncSigs["create"]; sig.ReturnReleaseDescriptor == nil ||
					sig.ReleaseLifecycleUnsupported != "" {
					t.Fatalf("mixed result lacks checked authority: %+v", sig)
				}
			} else if err == nil || !strings.Contains(err.Error(), test.want) &&
				!strings.Contains(err.Error(), "dropped resource") {
				t.Fatalf("mixed ownership = %v, want %q", err, test.want)
			}
		})
	}
}
