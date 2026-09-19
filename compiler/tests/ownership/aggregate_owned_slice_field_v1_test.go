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

// Dropping the aggregate itself releases every owned field it still holds, so
// a caller need not name each field to close an aggregate it owns.
func TestAggregateWholeDropReleasesEveryOwnedField(t *testing.T) {
	testkit.RequireFileSemanticCheckOK(
		t,
		aggregateOwnedSlicePairPrologueV1+"    drop(pair)\n    return 0\n",
	)
}

// The whole-aggregate drop consumes the same allocations the field paths name,
// so nothing may be released or read through them afterwards.
func TestAggregateWholeDropConsumesFieldsAndSources(t *testing.T) {
	for name, tail := range map[string]string{
		"field-after-whole":  "    drop(pair)\n    drop(pair.first)\n    return 0\n",
		"read-after-whole":   "    drop(pair)\n    return pair.second.len\n",
		"source-after-whole": "    drop(pair)\n    return first.len\n",
		"whole-twice":        "    drop(pair)\n    drop(pair)\n    return 0\n",
	} {
		t.Run(name, func(t *testing.T) {
			testkit.RequireFileSemanticCheckErrorContains(
				t,
				aggregateOwnedSlicePairPrologueV1+tail,
				"consumed",
			)
		})
	}
}

// A partially released aggregate cannot be closed as a whole: the remaining
// fields would be released correctly but the released one twice.
func TestAggregateWholeDropRejectsPartiallyReleasedAggregate(t *testing.T) {
	testkit.RequireFileSemanticCheckErrorContains(
		t,
		aggregateOwnedSlicePairPrologueV1+"    drop(pair.first)\n    drop(pair)\n    return 0\n",
		"consumed",
	)
}

// An aggregate without any owned field is not a release target, so the old
// diagnostic must still reject it.
func TestAggregateWholeDropRejectsAggregateWithoutOwnedFields(t *testing.T) {
	testkit.RequireFileSemanticCheckErrorContains(t, `
struct Plain:
    count: Int

func main() -> Int:
    let plain: Plain = Plain(count: 1)
    drop(plain)
    return 0
`, "drop expects an owned value")
}

const aggregateOwnedSliceTwoPairsPrologueV1 = `
struct Pair:
    first: []u8
    second: []u8

func main() -> Int
uses alloc, mem:
    let first: []u8 = core.make_u8(19)
    let second: []u8 = core.make_u8(37)
    let a: Pair = Pair(first: first, second: second)
    let b: Pair = Pair(first: first, second: second)
`

// Two aggregates may name the same allocation through their own field paths.
// Releasing it through one path must invalidate every other path that reaches
// it, or the program could release one allocation twice.
func TestAggregateOwnedSliceFieldAliasesAcrossAggregates(t *testing.T) {
	for name, tail := range map[string]string{
		"same field of both aggregates": "    drop(a.first)\n    drop(b.first)\n    return 0\n",
		"source local then field":       "    drop(first)\n    drop(a.first)\n    return 0\n",
		"field then source local":       "    drop(a.first)\n    drop(first)\n    return 0\n",
		"read the source afterwards":    "    drop(a.first)\n    return first.len\n",
		"read the other aggregate":      "    drop(a.first)\n    return b.first.len\n",
	} {
		t.Run(name, func(t *testing.T) {
			testkit.RequireFileSemanticCheckErrorContains(
				t,
				aggregateOwnedSliceTwoPairsPrologueV1+tail,
				"cannot use consumed value",
			)
		})
	}
}

// Distinct allocations reached through distinct paths stay independent: closing
// one aggregate's field must not retire the allocation the other field holds.
func TestAggregateOwnedSliceFieldAliasesKeepDistinctAllocationsApart(t *testing.T) {
	testkit.RequireFileSemanticCheckOK(
		t,
		aggregateOwnedSliceTwoPairsPrologueV1+
			"    drop(a.first)\n    drop(b.second)\n    return 0\n",
	)
}

// A whole aggregate drop closes every allocation its fields hold, so every
// other path that reaches one of them — a sibling aggregate, a field, or the
// local the field took it from — must be invalid afterwards.
func TestAggregateWholeDropInvalidatesEveryAliasOfItsFields(t *testing.T) {
	for name, tail := range map[string]string{
		"the same aggregate again":     "    drop(a)\n    drop(a)\n    return 0\n",
		"a sibling aggregate whole":    "    drop(a)\n    drop(b)\n    return 0\n",
		"a sibling aggregate's field":  "    drop(a)\n    drop(b.second)\n    return 0\n",
		"a field of the dropped one":   "    drop(a)\n    drop(a.first)\n    return 0\n",
		"reading a source local":       "    drop(a)\n    return first.len\n",
		"reading a sibling's field":    "    drop(a)\n    return b.first.len\n",
		"a source local dropped first": "    drop(first)\n    drop(a)\n    return 0\n",
	} {
		t.Run(name, func(t *testing.T) {
			testkit.RequireFileSemanticCheckErrorContains(
				t,
				aggregateOwnedSliceTwoPairsPrologueV1+tail,
				"cannot use consumed value",
			)
		})
	}
}
