package semantics

import (
	"strings"
	"testing"
)

func TestIslandNestedSumMoveAndDropV2(t *testing.T) {
	const types = `enum Inner:
    case empty
    case held(island)
`
	for _, test := range []struct{ name, body, want string }{
		{"active", `let value: Inner? = Inner.held(core.island_new(64))
        drop(value)`, ""},
		{"inner-empty", `let value: Inner? = Inner.empty
        drop(value)`, ""},
		{"outer-empty", `let value: Inner? = none
        drop(value)`, ""},
		{"moved", `let value: Inner? = Inner.held(core.island_new(64))
        let moved: Inner? = value
        drop(moved)`, ""},
		{"drop-original-invalidates-copy", `let value: Inner? = Inner.held(core.island_new(64))
        let moved: Inner? = value
        drop(value)
        drop(moved)`, "dropped resource"},
		{"double-drop", `let value: Inner? = Inner.held(core.island_new(64))
        drop(value)
        drop(value)`, "dropped resource"},
		{"stale-inner-view", `let value: Inner? = Inner.held(core.island_new(64))
        if let inner = value:
            match inner:
            case Inner.held(owner):
                let bytes: []u8 = core.island_make_u8(owner, 1)
                drop(value)
                return bytes[0]
            case Inner.empty:
                return 0`, "consumed value"},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := checkIslandAggregateSourceV2(t, types+`func main() -> Int
uses alloc, islands, mem:
    unsafe:
        `+test.body+`
        return 0
`)
			if test.want == "" && err != nil || test.want != "" &&
				(err == nil || !strings.Contains(err.Error(), test.want)) {
				t.Fatalf("nested ownership = %v, want %q", err, test.want)
			}
		})
	}
}

func TestIslandNestedSumDirectNoneOverwriteV2(t *testing.T) {
	checked, err := checkIslandAggregateSourceV2(t, `enum Inner:
    case empty
    case held(island)
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        var value: Inner? = Inner.held(core.island_new(64))
        value = none
        return 0
`)
	if err != nil {
		t.Fatal(err)
	}
	if got := checked.FuncSigs["main"].ReleaseLifecycleUnsupported; got != "" {
		t.Fatalf("direct held-to-none stayed quarantined: %s", got)
	}
}

func TestIslandNestedSumCheckedInactiveOverwriteV2(t *testing.T) {
	checked, err := checkIslandAggregateSourceV2(t, `enum Inner:
    case empty
    case held(island)
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        var value: Inner? = Inner.held(core.island_new(64))
        value = Inner.empty
        value = Inner.empty
        return 0
`)
	if err != nil {
		t.Fatal(err)
	}
	if got := checked.FuncSigs["main"].ReleaseLifecycleUnsupported; got != "" {
		t.Fatalf("checked inactive case stayed quarantined: %s", got)
	}
}

func TestIslandNestedSumOtherOverwritesRemainQuarantinedV2(t *testing.T) {
	const prefix = `enum Inner:
    case empty
    case held(island)
func main() -> Int
uses alloc, islands, mem:
    unsafe:
`
	for _, test := range []struct{ name, body string }{
		{"aliased-origin", `let original: Inner? = Inner.held(core.island_new(64))
        var value: Inner? = original
        value = none`},
	} {
		t.Run(test.name, func(t *testing.T) {
			checked, err := checkIslandAggregateSourceV2(t,
				prefix+"        "+test.body+"\n        return 0\n")
			if err != nil {
				t.Fatal(err)
			}
			if checked.FuncSigs["main"].ReleaseLifecycleUnsupported == "" {
				t.Fatal("non-literal or unproved nested replacement escaped quarantine")
			}
		})
	}
}
