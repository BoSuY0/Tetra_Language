package semantics

import (
	"strings"
	"testing"
	"tetra_language/compiler/frontend/module"
	"tetra_language/compiler/frontend/syntax"
)

func aggregateOverwriteStepV15(t *testing.T, source string, explicitV2 bool) FuncSig {
	t.Helper()
	file, err := frontend.ParseFile([]byte(source), "main.tetra")
	if err != nil {
		t.Fatal(err)
	}
	checked, err := CheckWorldOpt(&module.World{
		EntryModule: file.Module, Files: []*frontend.FileAST{file},
		ByModule: map[string]*frontend.FileAST{file.Module: file},
	}, CheckOptions{RequireMain: true, CanonicalAggregateReleaseV1: true,
		ExplicitMemoryRuntimeV2: explicitV2})
	if err != nil {
		t.Fatal(err)
	}
	for name, sig := range checked.FuncSigs {
		if name == "step" || strings.HasSuffix(name, ".step") {
			return sig
		}
	}
	t.Fatal("step not checked")
	return FuncSig{}
}

const aggregateOverwriteMainV15 = `func main() -> Int uses alloc, mem:
    return step(0)
`

// A struct whose only heap leaf sits under an optional field and a String
// local reassigned from a two-local concatenation are fresh owners on the
// explicit V2 lane.
func TestAggregateOverwriteV15AdmitsOptionalFieldAndConcat(t *testing.T) {
	for _, row := range []struct{ name, source string }{
		{"optional_field", `struct Slot:
    value: []u8?
func step(i: Int) -> Int uses alloc, mem:
    let slot: Slot = Slot(value: core.make_u8(8))
    if let v = slot.value:
        return v.len - 8
    return 1
`},
		{"generic_optional_field", `struct Slot<T>:
    value: T?
func step(i: Int) -> Int uses alloc, mem:
    let slot: Slot<[]u8> = Slot<[]u8>(value: core.make_u8(8))
    if let v = slot.value:
        return v.len - 8
    return 1
`},
		{"string_concat_reassign", `func step(i: Int) -> Int uses alloc, mem:
    var acc: String = "a".copy()
    let piece: String = "b".copy()
    acc = acc + piece
    return acc.len - 2
`},
	} {
		t.Run(row.name, func(t *testing.T) {
			sig := aggregateOverwriteStepV15(t, row.source+aggregateOverwriteMainV15, true)
			if sig.ReleaseLifecycleUnsupported != "" {
				t.Fatalf("explicit v2 release lifecycle unsupported: %s",
					sig.ReleaseLifecycleUnsupported)
			}
		})
	}
}

// The optional-field birth is a V2-only proof: the previous-default lane
// keeps its aggregate transfer refusal.
func TestAggregateOverwriteV15OptionalFieldStaysRefusedOffV2(t *testing.T) {
	sig := aggregateOverwriteStepV15(t, `struct Slot:
    value: []u8?
func step(i: Int) -> Int uses alloc, mem:
    let slot: Slot = Slot(value: core.make_u8(8))
    if let v = slot.value:
        return v.len - 8
    return 1
`+aggregateOverwriteMainV15, false)
	if !strings.Contains(sig.ReleaseLifecycleUnsupported, "aggregate transfer") {
		t.Fatalf("default release lifecycle unsupported = %q, want aggregate transfer",
			sig.ReleaseLifecycleUnsupported)
	}
}

const aggregateOverwriteCallTypesV15 = `struct Box:
    data: []u8
enum Wrapped:
    case box(Box)
    case empty
struct Slot:
    value: Wrapped
func fresh() -> Wrapped uses alloc, mem:
    return Wrapped.box(Box(data: core.make_u8(32)))
`

const aggregateOverwriteCallMatchV15 = `    match slot.value:
    case Wrapped.box(b):
        return b.data.len - 32
    case Wrapped.empty:
        return 3
`

// A guarded enum field born and replaced only by calls keeps one call root
// per write. Once any write gives the field a payload-less case, a case
// constructor or a local, a later call replacement has no release proof, in
// straight-line order and across loop iterations alike.
func TestAggregateOverwriteV15CallReplacementNeedsCallOnlyWrites(t *testing.T) {
	for _, row := range []struct {
		name, writes string
		admitted     bool
	}{
		{"call_call_call", `    slot.value = fresh()
    slot.value = fresh()
`, true},
		{"call_empty_call", `    slot.value = Wrapped.empty
    slot.value = fresh()
`, false},
		{"call_ctor_call", `    slot.value = Wrapped.box(Box(data: core.make_u8(32)))
    slot.value = fresh()
`, false},
		{"call_local_call", `    let w: Wrapped = Wrapped.empty
    slot.value = w
    slot.value = fresh()
`, false},
		{"loop_call_then_empty", `    var k: Int = 0
    while k < 3:
        slot.value = fresh()
        slot.value = Wrapped.empty
        k = k + 1
    slot.value = fresh()
`, false},
	} {
		t.Run(row.name, func(t *testing.T) {
			source := aggregateOverwriteCallTypesV15 +
				"func step(i: Int) -> Int uses alloc, mem:\n" +
				"    var slot: Slot = Slot(value: fresh())\n" +
				row.writes + aggregateOverwriteCallMatchV15 + aggregateOverwriteMainV15
			got := aggregateOverwriteStepV15(t, source, true).ReleaseLifecycleUnsupported
			if row.admitted && got != "" {
				t.Fatalf("explicit v2 release lifecycle unsupported: %s", got)
			}
			if !row.admitted && !strings.Contains(got, "aggregate transfer") {
				t.Fatalf("release lifecycle unsupported = %q, want aggregate transfer", got)
			}
		})
	}
}

// A mutable optional-field struct local is not an exact constructor owner on
// explicit V2: a later field write replaces a leaf the constructor proof names.
func TestAggregateOverwriteV15MutableOptionalFieldStaysRefused(t *testing.T) {
	for _, rhs := range []string{"none", "core.make_u8(4)"} {
		t.Run(rhs, func(t *testing.T) {
			sig := aggregateOverwriteStepV15(t, `struct Slot:
    value: []u8?
func step(i: Int) -> Int uses alloc, mem:
    var slot: Slot = Slot(value: core.make_u8(8))
    slot.value = `+rhs+`
    return 0
`+aggregateOverwriteMainV15, true)
			if !strings.Contains(sig.ReleaseLifecycleUnsupported, "aggregate transfer") {
				t.Fatalf("v2 release lifecycle unsupported = %q, want aggregate transfer",
					sig.ReleaseLifecycleUnsupported)
			}
		})
	}
}

// A guarded enum field whose case-leaf births all precede its call writes,
// each as a top-level statement, admits the call replacement. A leaf birth
// after a call root, or a write nested in a branch or a loop, keeps the v15
// refusal.
func TestAggregateOverwriteV16OrderedCallReplacement(t *testing.T) {
	const ctorV16 = "Wrapped.box(Box(data: core.make_u8(16)))"
	for _, row := range []struct {
		name, literal, writes string
		admitted              bool
	}{
		{"ctor_call", ctorV16, `    slot.value = fresh()
`, true},
		{"ctor_empty_call", ctorV16, `    slot.value = Wrapped.empty
    slot.value = fresh()
`, true},
		{"empty_call", "Wrapped.empty", `    slot.value = fresh()
`, true},
		{"ctor_call_empty", ctorV16, `    slot.value = fresh()
    slot.value = Wrapped.empty
`, false},
		{"call_empty_call", "fresh()", `    slot.value = Wrapped.empty
    slot.value = fresh()
`, false},
		{"ctor_branch_call", ctorV16, `    if i > 0:
        slot.value = fresh()
`, false},
		{"ctor_loop_call", ctorV16, `    var k: Int = 0
    while k < 2:
        slot.value = fresh()
        k = k + 1
`, false},
	} {
		t.Run(row.name, func(t *testing.T) {
			source := aggregateOverwriteCallTypesV15 +
				"func step(i: Int) -> Int uses alloc, mem:\n" +
				"    var slot: Slot = Slot(value: " + row.literal + ")\n" +
				row.writes + aggregateOverwriteCallMatchV15 + aggregateOverwriteMainV15
			got := aggregateOverwriteStepV15(t, source, true).ReleaseLifecycleUnsupported
			if row.admitted && got != "" {
				t.Fatalf("explicit v2 release lifecycle unsupported: %s", got)
			}
			if !row.admitted && !strings.Contains(got, "aggregate transfer") {
				t.Fatalf("release lifecycle unsupported = %q, want aggregate transfer", got)
			}
		})
	}
}
