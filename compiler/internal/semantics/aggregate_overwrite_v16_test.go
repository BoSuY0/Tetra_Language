package semantics

import (
	"strings"
	"testing"
)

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
