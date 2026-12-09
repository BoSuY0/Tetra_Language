package semantics

import (
	"strings"
	"testing"
)

func TestNestedIslandStraightLineActiveChainV3(t *testing.T) {
	const source = `enum Inner:
    case empty
    case held(island)
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        var value: Inner? = Inner.held(core.island_new(64))
        value = Inner.held(core.island_new(128))
        value = Inner.held(core.island_new(256))
        return 0
`
	for _, test := range []struct{ name, source string }{
		{"held-last", source},
		{"held-first", strings.Replace(source,
			"    case empty\n    case held(island)",
			"    case held(island)\n    case empty", 1)},
	} {
		t.Run(test.name, func(t *testing.T) {
			checked, err := checkIslandAggregateSourceV2(t, test.source)
			if err != nil {
				t.Fatal(err)
			}
			if unsupported := checked.FuncSigs["main"].ReleaseLifecycleUnsupported; unsupported != "" {
				t.Fatalf("direct generation chain remains unsupported: %s", unsupported)
			}
		})
	}
}

func TestNestedIslandStraightLineActiveGenerationFoldV4(t *testing.T) {
	const three = `enum Inner:
    case empty
    case held(island)
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        var value: Inner? = Inner.held(core.island_new(64))
        value = Inner.held(core.island_new(128))
        value = Inner.held(core.island_new(256))
        value = Inner.held(core.island_new(512))
        return 0
`
	five := strings.Replace(three, "        return 0\n",
		"        value = Inner.held(core.island_new(1024))\n"+
			"        value = Inner.held(core.island_new(2048))\n        return 0\n", 1)
	for _, test := range []struct{ name, source string }{
		{"three-held-last", three}, {"five-held-last", five},
		{"three-held-first", strings.Replace(three,
			"    case empty\n    case held(island)",
			"    case held(island)\n    case empty", 1)},
		{"five-held-first", strings.Replace(five,
			"    case empty\n    case held(island)",
			"    case held(island)\n    case empty", 1)},
	} {
		t.Run(test.name, func(t *testing.T) {
			checked, err := checkIslandAggregateSourceV2(t, test.source)
			if err != nil {
				t.Fatal(err)
			}
			if unsupported := checked.FuncSigs["main"].ReleaseLifecycleUnsupported; unsupported != "" {
				t.Fatalf("finite direct generation chain unsupported: %s", unsupported)
			}
		})
	}
}

func TestNestedIslandDirectActiveOverwriteBoundaryV2(t *testing.T) {
	const prefix = `enum Inner:
    case empty
    case held(island)
func main() -> Int
uses alloc, islands, mem:
    unsafe:
`
	for _, test := range []struct {
		name  string
		body  string
		admit bool
	}{
		{"direct-once", `var value: Inner? = Inner.held(core.island_new(64))
        value = Inner.held(core.island_new(128))`, true},
		{"second-active-overwrite", `var value: Inner? = Inner.held(core.island_new(64))
        value = Inner.held(core.island_new(128))
        value = Inner.held(core.island_new(256))`, true},
		{"third-active-overwrite", `var value: Inner? = Inner.held(core.island_new(64))
        value = Inner.held(core.island_new(128))
        value = Inner.held(core.island_new(256))
        value = Inner.held(core.island_new(512))`, true},
		{"intervening-after-second", `var value: Inner? = Inner.held(core.island_new(64))
        value = Inner.held(core.island_new(128))
        value = Inner.held(core.island_new(256))
        let unrelated: Int = 7
        value = Inner.held(core.island_new(512))`, false},
		{"intervening-after-third", `var value: Inner? = Inner.held(core.island_new(64))
        value = Inner.held(core.island_new(128))
        value = Inner.held(core.island_new(256))
        value = Inner.held(core.island_new(512))
        let unrelated: Int = 7
        value = Inner.held(core.island_new(1024))`, false},
		{"intervening-scalar", `var value: Inner? = Inner.held(core.island_new(64))
        value = Inner.held(core.island_new(128))
        let unrelated: Int = 7
        value = Inner.held(core.island_new(256))`, false},
		{"intervening-branch", `var value: Inner? = Inner.held(core.island_new(64))
        value = Inner.held(core.island_new(128))
        if false:
            return 7
        value = Inner.held(core.island_new(256))`, false},
		{"intervening-owner-copy", `var value: Inner? = Inner.held(core.island_new(64))
        value = Inner.held(core.island_new(128))
        let saved: Inner? = value
        value = Inner.held(core.island_new(256))`, false},
		{"old-none", `var value: Inner? = none
        value = Inner.held(core.island_new(128))`, false},
		{"aliased-origin", `let original: Inner? = Inner.held(core.island_new(64))
        var value: Inner? = original
        value = Inner.held(core.island_new(128))`, false},
		{"called-rhs", `var value: Inner? = Inner.held(core.island_new(64))
        value = make()`, false},
		{"nonliteral-size", `var value: Inner? = Inner.held(core.island_new(64))
        let size: Int = 128
        value = Inner.held(core.island_new(size))`, false},
		{"loop-carried", `var value: Inner? = Inner.held(core.island_new(64))
        var index: Int = 0
        while index < 1:
            value = Inner.held(core.island_new(128))
            index = index + 1`, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			body := test.body
			source := prefix + "        " + body + "\n        return 0\n"
			if test.name == "called-rhs" {
				source = `enum Inner:
    case empty
    case held(island)
func make() -> Inner
uses alloc, islands, mem:
    unsafe:
        return Inner.held(core.island_new(128))
` + source[len("enum Inner:\n    case empty\n    case held(island)\n"):]
			}
			checked, err := checkIslandAggregateSourceV2(t, source)
			if err != nil {
				if test.admit {
					t.Fatal(err)
				}
				return
			}
			admitted := checked.FuncSigs["main"].ReleaseLifecycleUnsupported == ""
			if admitted != test.admit {
				t.Fatalf("direct active admission = %t, want %t", admitted, test.admit)
			}
		})
	}
}
