package compiler_test

import (
	"testing"

	"tetra_language/compiler/internal/testkit"
)

const aggregateOwnedSlicePairPrologueV1 = `
struct Pair:
    first: []u8
    second: []u8

func main() -> Int
uses alloc, mem:
    let first: []u8 = core.make_u8(19)
    let second: []u8 = core.make_u8(37)
    let pair: Pair = Pair(first: first, second: second)
`

// Moving an owned allocation slice into an aggregate field must carry its
// release authority to the field path, so the field can be dropped by name.
// Without the transfer `drop` rejects the field for lack of authority and the
// allocation has no way to be released at all.
func TestAggregateOwnedSliceFieldCarriesReleaseAuthority(t *testing.T) {
	for name, tail := range map[string]string{
		"drop-first":   "    drop(pair.first)\n    return pair.second.len - 37\n",
		"drop-second":  "    drop(pair.second)\n    return pair.first.len - 19\n",
		"drop-both":    "    drop(pair.first)\n    drop(pair.second)\n    return 0\n",
		"drop-reverse": "    drop(pair.second)\n    drop(pair.first)\n    return 0\n",
	} {
		t.Run(name, func(t *testing.T) {
			testkit.RequireFileSemanticCheckOK(
				t,
				aggregateOwnedSlicePairPrologueV1+tail,
			)
		})
	}
}

// Construction alone does not consume the source local: main keeps it readable
// and covers the aggregate with the release quarantine. The release through the
// field is what must invalidate the alias.
func TestAggregateOwnedSliceFieldConstructionKeepsSourceReadable(t *testing.T) {
	testkit.RequireFileSemanticCheckOK(
		t,
		aggregateOwnedSlicePairPrologueV1+"    return first.len + pair.second.len - 56\n",
	)
}

// Releasing through the field must invalidate the source that named the same
// allocation, or the program could release it twice.
func TestAggregateOwnedSliceFieldDropInvalidatesSourceAlias(t *testing.T) {
	testkit.RequireFileSemanticCheckErrorContains(
		t,
		aggregateOwnedSlicePairPrologueV1+"    drop(pair.first)\n    return first.len\n",
		"first",
	)
}

// A field released once cannot be released or read again. The diagnostic names
// the canonical owner the alias resolves to, not the field path it was written
// as.
func TestAggregateOwnedSliceFieldRejectsUseAfterDrop(t *testing.T) {
	for name, tail := range map[string]string{
		"duplicate-drop": "    drop(pair.first)\n    drop(pair.first)\n    return 0\n",
		"read-after-drop": "    drop(pair.first)\n" +
			"    return pair.first.len\n",
	} {
		t.Run(name, func(t *testing.T) {
			testkit.RequireFileSemanticCheckErrorContains(
				t,
				aggregateOwnedSlicePairPrologueV1+tail,
				"cannot use consumed value",
			)
		})
	}
}
