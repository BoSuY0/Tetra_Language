package semantics

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
)

const aggregateFieldReinitSourceV1 = `
struct Pair:
    first: []u8
    second: []u8
func main() -> Int uses alloc, mem:
    let first: []u8 = core.make_u8(3)
    let second: []u8 = core.make_u8(5)
    var pair = Pair(first: first, second: second)
    let replacement: []u8 = core.make_u8(7)
    pair.first = replacement
    return pair.first.len + pair.second.len - 12
`

func TestAggregateFieldReinitRetiresOnlyPreviousAllocation(t *testing.T) {
	for name, tail := range map[string]string{
		"fresh-field":  "return pair.first.len - 7",
		"fresh-alias":  "return replacement.len - 7",
		"live-sibling": "return pair.second.len - 5",
		"old-alias":    "return first.len",
		"drop-fresh":   "drop(pair.first)\n    return pair.second.len - 5",
	} {
		t.Run(name, func(t *testing.T) {
			source := strings.Replace(aggregateFieldReinitSourceV1,
				"return pair.first.len + pair.second.len - 12", tail, 1)
			_, err := checkActorStaticABISource(t, source)
			if name == "old-alias" || name == "fresh-alias" {
				if err == nil || !strings.Contains(err.Error(), "consumed value") {
					t.Fatalf("previous allocation alias was not retired: %v", err)
				}
			} else if err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestAggregateFieldReinitPreservesPartialStateAndAliases(t *testing.T) {
	for name, row := range map[string]struct{ before, assignment, tail, want string }{
		"restore-dropped-field": {"drop(pair.first)", "pair.first = replacement",
			"drop(pair)\n    return 0", ""},
		"restore-after-whole-drop": {"drop(pair)", "pair.first = replacement",
			"return pair.first.len - 7", ""},
		"remaining-field-consumed": {"drop(pair)", "pair.first = replacement",
			"return pair.second.len", "consumed value"},
		"partial-root-unavailable": {"drop(pair)", "pair.first = replacement",
			"drop(pair)\n    return 0", "consumed value"},
		"restore-all-fields": {"drop(pair)", "pair.first = replacement",
			"let sibling: []u8 = core.make_u8(11)\n    pair.second = sibling\n" +
				"    drop(pair)\n    return 0", ""},
		"live-sibling-after-partial": {"drop(pair.first)", "pair.first = replacement",
			"return pair.second.len - 5", ""},
		"direct-allocation": {"", "pair.first = core.make_u8(7)",
			"drop(pair)\n    return 0", ""},
		"self-assignment": {"", "pair.first = pair.first", "drop(pair)\n    return 0", ""},
		"self-keeps-old-alias": {"", "pair.first = pair.first",
			"drop(pair.first)\n    return first.len", "consumed value"},
		"sibling-overlap": {"", "pair.first = pair.second", "return 0", "aliases a sibling"},
		"borrowed-view": {"let view = pair.first.borrow()", "pair.first = replacement",
			"return view.len", "consumed"},
		"repeated": {"", "pair.first = replacement",
			"let next: []u8 = core.make_u8(13)\n    pair.first = next\n    drop(pair)\n    return 0", ""},
		"view-of-repeated-field": {"", "pair.first = replacement",
			"let view = pair.first.borrow()\n    let next: []u8 = core.make_u8(13)\n" +
				"    pair.first = next\n    return view.len", "consumed"},
	} {
		t.Run(name, func(t *testing.T) {
			source := aggregateFieldReinitSourceV1
			if row.before != "" {
				source = strings.Replace(source, "    let replacement:",
					"    "+row.before+"\n    let replacement:", 1)
			}
			source = strings.Replace(source, "pair.first = replacement", row.assignment, 1)
			source = strings.Replace(source, "return pair.first.len + pair.second.len - 12", row.tail, 1)
			_, err := checkActorStaticABISource(t, source)
			if row.want == "" {
				if err != nil {
					t.Fatal(err)
				}
			} else if err == nil || !strings.Contains(err.Error(), row.want) {
				t.Fatalf("expected %q, got %v", row.want, err)
			}
		})
	}
}

func TestAggregateFieldReinitNestedTypesAndEffect(t *testing.T) {
	for _, element := range []string{"u8", "u16", "i32"} {
		t.Run(element, func(t *testing.T) {
			source := strings.ReplaceAll(aggregateFieldReinitSourceV1, "u8", element)
			source = "struct Wrapper:\n    value: Pair\n" + source
			source = strings.Replace(source, "var pair = Pair(first: first, second: second)",
				"var pair = Wrapper(value: Pair(first: first, second: second))", 1)
			source = strings.ReplaceAll(source, "pair.first", "pair.value.first")
			source = strings.ReplaceAll(source, "pair.second", "pair.value.second")
			if _, err := checkActorStaticABISource(t, source); err != nil {
				t.Fatal(err)
			}
		})
	}
	source := strings.Replace(aggregateFieldReinitSourceV1, "uses alloc, mem", "uses alloc", 1)
	if _, err := checkActorStaticABISource(t, source); err == nil ||
		!strings.Contains(err.Error(), "effect 'mem'") {
		t.Fatalf("field overwrite omitted its destruction effect: %v", err)
	}
}

func TestAggregateFieldReinitNativeRequirementSurvivesClone(t *testing.T) {
	checked, err := checkActorStaticABISource(t, aggregateFieldReinitSourceV1)
	if err != nil {
		t.Fatal(err)
	}
	assignments := 0
	for _, fn := range checked.Funcs {
		for _, stmt := range cloneStmts(fn.Decl.Body, map[string]string{}) {
			if assignment, ok := stmt.(*frontend.AssignStmt); ok {
				if !assignment.AllocationFieldWriteV1 {
					t.Fatal("cloning erased the native field-generation requirement")
				}
				assignments++
			}
		}
	}
	if assignments != 1 {
		t.Fatalf("expected one checked field assignment, got %d", assignments)
	}
}
