package lower

import (
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
)

func TestBudgetGuardScratchRestoreV2(t *testing.T) {
	for _, mutation := range []string{
		"none", "nonzero-clear", "foreign-clear", "wrong-reload", "wrong-spill", "wrong-charge",
	} {
		t.Run(mutation, func(t *testing.T) {
			l := lowerer{stackHeight: 2, localSlots: 3, budgetLocal: 2,
				budgetScratchBase: -1, budgetFailLabel: 7}
			l.emitBudgetGuardPreservingStack(frontend.Position{}, 1)
			if l.stackHeight != 2 || len(l.instrs) != 2+budgetGuardInstrs+6 {
				t.Fatalf("scratch restore changed stack shape: %d %+v", l.stackHeight, l.instrs)
			}
			start := 2 + budgetGuardInstrs
			for slot := 0; slot < 2; slot++ {
				at := start + slot*3
				if l.instrs[at].Kind != ir.IRLoadLocal ||
					l.instrs[at+1].Kind != ir.IRConstI32 || l.instrs[at+1].Imm != 0 ||
					l.instrs[at+2].Kind != ir.IRStoreLocal ||
					l.instrs[at+2].Local != l.instrs[at].Local {
					t.Fatal("scratch retains a restored value")
				}
			}
			switch mutation {
			case "nonzero-clear":
				l.instrs[start+1].Imm = 1
			case "foreign-clear":
				l.instrs[start+2].Local = l.budgetLocal
			case "wrong-reload":
				l.instrs[start].Local++
			case "wrong-spill":
				l.instrs[0].Local++
			case "wrong-charge":
				l.instrs[3].Imm = 0
			}
			fn := ir.IRFunc{Instrs: l.instrs}
			policy := ir.IRPolicy{BudgetLocal: l.budgetLocal, FailLabel: l.budgetFailLabel}
			got := matchesBudgetGuardBefore(fn, len(fn.Instrs), 2, policy, 1)
			if got != (mutation == "none") {
				t.Fatalf("guard accepted = %t", got)
			}
		})
	}
}

func TestBudgetScratchGrowthPreservesInterveningLocalsV2(t *testing.T) {
	l := lowerer{budgetScratchBase: -1}
	first := l.ensureBudgetScratchSlots(1)
	ownerToken := l.localSlots
	l.localSlots++
	second := l.ensureBudgetScratchSlots(2)
	if first != 0 || second <= ownerToken || l.localSlots != second+2 {
		t.Fatalf("scratch growth overlaps live local: first=%d token=%d second=%d total=%d",
			first, ownerToken, second, l.localSlots)
	}
	if again := l.ensureBudgetScratchSlots(1); again != second {
		t.Fatalf("sufficient scratch moved from %d to %d", second, again)
	}
	if grown := l.ensureBudgetScratchSlots(3); grown != second || l.localSlots != second+3 {
		t.Fatal("unoccupied scratch tail did not grow in place")
	}
}
