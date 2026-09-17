package semantics

import (
	"strings"
	"testing"
)

func TestActorStaticABIConsumeStructChecksEveryGenerationLeaf(t *testing.T) {
	const source = `
struct Pair:
    first: []u8
    second: []u8
func dispose(value: consume Pair) -> Int uses mem:
    return 0
func main() -> Int uses alloc, mem:
    let first: []u8 = core.make_u8(3)
    let second: []u8 = core.make_u8(5)
    var pair = Pair(first: first, second: second)
    let before: Int = dispose(pair)
    let third: []u8 = core.make_u8(7)
    let fourth: []u8 = core.make_u8(11)
    pair = Pair(first: third, second: fourth)
    return dispose(pair)
`
	for name, change := range map[string]struct{ old, replacement string }{
		"valid":       {"", ""},
		"partial-old": {"    let before:", "    drop(pair.first)\n    let before:"},
		"partial-new": {"    return dispose(pair)", "    drop(pair.first)\n    return dispose(pair)"},
		"duplicate-new": {"    return dispose(pair)",
			"    let after: Int = dispose(pair)\n    return dispose(pair)"},
	} {
		t.Run(name, func(t *testing.T) {
			candidate := source
			if name != "valid" {
				candidate = strings.Replace(candidate, change.old, change.replacement, 1)
			}
			_, err := checkActorStaticABISource(t, candidate)
			if name == "valid" {
				if err != nil {
					t.Fatal(err)
				}
			} else if err == nil || !strings.Contains(err.Error(), "consumed value") {
				t.Fatalf("semantic generation check did not reject the consumed leaf: %v", err)
			}
		})
	}
}
