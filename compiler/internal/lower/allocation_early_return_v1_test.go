package lower

import (
	"testing"

	"tetra_language/compiler/internal/allocplan"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/plir"
)

const lowerEarlyReturnSourceV1 = `
func branch(size: Int, early: Bool) -> Int uses alloc, mem:
    let bytes: []u8 = core.make_u8(size)
    if early:
        return bytes.len
    return bytes.len + 1

func main() -> Int:
    return 0
`

func TestCanonicalEarlyReturnRejectsChangedCleanupPlan(t *testing.T) {
	for _, mutation := range []string{"missing", "duplicate-source", "wrong-source"} {
		t.Run(mutation, func(t *testing.T) {
			checked, state := t06CheckedAndState(t, lowerEarlyReturnSourceV1, allocplan.Options{})
			canonicalReleaseScheduleForTest(t, checked, state)
			for i := range state.Plan.Functions {
				fn := &state.Plan.Functions[i]
				if fn.Name != "branch" {
					continue
				}
				var drops []int
				for j, release := range fn.Releases {
					if release.Role == plir.ReleaseUseDrop {
						drops = append(drops, j)
					}
				}
				if len(drops) != 2 {
					t.Fatalf("drop count = %d", len(drops))
				}
				switch mutation {
				case "missing":
					j := drops[1]
					fn.Releases = append(fn.Releases[:j], fn.Releases[j+1:]...)
				case "duplicate-source":
					fn.Releases[drops[1]].ActionSource = fn.Releases[drops[0]].ActionSource
				case "wrong-source":
					fn.Releases[drops[1]].ActionSource = "return@unproved"
				}
			}
			// Exercise schedule identity checks directly, without depending on a
			// stale plan digest to reject the mutation first.
			if _, err := buildCanonicalReleaseProgram(checked, state.PLIR, state.Plan); err == nil {
				t.Fatal("accepted a cleanup plan that does not cover both proved returns")
			}
		})
	}
}

func TestCanonicalEarlyReturnRejectsMissingIRCleanup(t *testing.T) {
	checked, state := t06CheckedAndState(t, lowerEarlyReturnSourceV1, allocplan.Options{})
	schedule := canonicalReleaseScheduleForTest(t, checked, state)
	result, err := lowerWithVerifiedPlan(checked, state.Plan, Options{
		Target: "linux-x64", CanonicalReleaseLowering: true,
		PhysicalOwnerTokenABI: true, InheritedMemoryCallABIV3: true,
	}, schedule)
	if err != nil {
		t.Fatal(err)
	}
	fn := findIRFuncByName(t, result.Program.Funcs, "branch")
	if err := schedule.function("branch").validateIR(fn); err != nil {
		t.Fatal(err)
	}
	drops := 0
	for _, instr := range fn.Instrs {
		if instr.Kind == ir.IRDropOwned {
			drops++
		}
	}
	if drops != 2 {
		t.Fatalf("drop call sites = %d", drops)
	}
	for _, kind := range []ir.IRInstrKind{ir.IRDropOwned, ir.IRReleaseAllocation} {
		changed := fn
		changed.Instrs = append([]ir.IRInstr(nil), fn.Instrs...)
		index := firstInstrKindIndex(changed, kind)
		if index < 0 {
			t.Fatalf("missing %v", kind)
		}
		changed.Instrs = append(changed.Instrs[:index], changed.Instrs[index+1:]...)
		if err := schedule.function("branch").validateIR(changed); err == nil {
			t.Fatalf("accepted removed %v at the first terminal", kind)
		}
	}
}
