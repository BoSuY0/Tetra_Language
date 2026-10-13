package allocplan

import (
	"encoding/json"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/semantics"
)

const guardedViewCFGPlanSourceV3 = `enum Inner:
    case empty
    case held(island, []u8)
enum Failure:
    case bad
func take(value: consume Inner?, fail: bool) -> Int throws Failure
uses alloc, islands, mem:
    unsafe:
        if let inner = value:
            match inner:
            case Inner.held(owner, heap):
                var first: []u8 = core.island_make_u8(owner, 1)
                var second: []u8 = core.island_make_u8(owner, 1)
                first[0] = 3
                second[0] = 4
                if fail:
                    throw Failure.bad
                return second[0]
            case Inner.empty:
                return 0
        return 0
func main() -> Int:
    return 0
`

func guardedViewCFGPlanProgramV3(t *testing.T) *plir.Program {
	t.Helper()
	file, err := frontend.ParseFile([]byte(guardedViewCFGPlanSourceV3), "guarded-cfg-plan.tetra")
	if err != nil {
		t.Fatal(err)
	}
	world := &module.World{EntryModule: file.Module, Files: []*frontend.FileAST{file},
		ByModule: map[string]*frontend.FileAST{file.Module: file}}
	checked, err := semantics.CheckWorldOpt(world, semantics.CheckOptions{
		RequireMain: true, CanonicalAggregateReleaseV1: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	prog, err := plir.FromCheckedProgram(checked)
	if err != nil {
		t.Fatal(err)
	}
	return prog
}

func TestGuardedConsumeViewCFGPlanReplayV3(t *testing.T) {
	prog := guardedViewCFGPlanProgramV3(t)
	rows, err := guardedConsumeViewCFGRowsV3(prog)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].Source.Function != "take" {
		t.Fatalf("checked source rows = %+v", rows)
	}
	plan := &Plan{GuardedConsumeViewCFGV3: rows}
	if err := verifyGuardedConsumeViewCFGRowsV3(rows); err != nil {
		t.Fatal(err)
	}
	if err := verifyGuardedConsumeViewCFGForPLIRV3(plan, prog); err != nil {
		t.Fatal(err)
	}
	throwIndex := -1
	for index, terminal := range rows[0].Source.Terminals {
		if terminal.Kind == plir.OpThrow {
			throwIndex = index
		}
	}
	if throwIndex < 0 || rows[0].Source.Terminals[throwIndex].ThrowCase == nil {
		t.Fatal("checked throw case missing from plan row")
	}
	throwClone := ClonePlan(plan)
	throwClone.GuardedConsumeViewCFGV3[0].Source.Terminals[throwIndex].ThrowCase.Ordinal = 1
	if rows[0].Source.Terminals[throwIndex].ThrowCase.Ordinal != 0 {
		t.Fatal("plan clone aliases checked throw case")
	}
	if err := verifyGuardedConsumeViewCFGRowsV3(throwClone.GuardedConsumeViewCFGV3); err == nil {
		t.Fatal("changed checked throw ordinal kept plan digest")
	}
	throwClone.GuardedConsumeViewCFGV3[0], err = finalizeGuardedConsumeViewCFGV3(
		throwClone.GuardedConsumeViewCFGV3[0])
	if err != nil {
		t.Fatal(err)
	}
	if err := verifyGuardedConsumeViewCFGForPLIRV3(throwClone, prog); err == nil {
		t.Fatal("redigested wrong throw case passed PLIR replay")
	}
	cloned := ClonePlan(plan)
	cloned.GuardedConsumeViewCFGV3[0].Source.Terminals[0].LiveViewSets[0][0] = "forged"
	if plan.GuardedConsumeViewCFGV3[0].Source.Terminals[0].LiveViewSets[0][0] == "forged" {
		t.Fatal("clone aliases checked live-view set")
	}
	if err := verifyGuardedConsumeViewCFGRowsV3(cloned.GuardedConsumeViewCFGV3); err == nil {
		t.Fatal("changed live-view set kept its digest")
	}
	cloned = ClonePlan(plan)
	cloned.GuardedConsumeViewCFGV3[0].Source.Views[0].Source = "forged.tetra:9:1"
	if err := verifyGuardedConsumeViewCFGForPLIRV3(cloned, prog); err == nil {
		t.Fatal("changed checked allocation site passed replay")
	}
	cloned = ClonePlan(plan)
	cloned.GuardedConsumeViewCFGV3[0].Source.PatternAlias.CaseOrdinal ^= 1
	if plan.GuardedConsumeViewCFGV3[0].Source.PatternAlias.CaseOrdinal ==
		cloned.GuardedConsumeViewCFGV3[0].Source.PatternAlias.CaseOrdinal {
		t.Fatal("clone changed original checked enum ordinal")
	}
	if err := verifyGuardedConsumeViewCFGRowsV3(cloned.GuardedConsumeViewCFGV3); err == nil {
		t.Fatal("changed checked enum ordinal kept V3 row digest")
	}
	cloned.GuardedConsumeViewCFGV3[0], err = finalizeGuardedConsumeViewCFGV3(
		cloned.GuardedConsumeViewCFGV3[0],
	)
	if err != nil {
		t.Fatal(err)
	}
	if err := verifyGuardedConsumeViewCFGForPLIRV3(cloned, prog); err == nil {
		t.Fatal("redigested forged enum ordinal passed checked PLIR replay")
	}
}

func TestGuardedConsumeViewCFGNoRowOmittedV3(t *testing.T) {
	data, err := json.Marshal(&Plan{})
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"guarded_consume_view_cfg_v3", "guarded_consume_sources_v2"} {
		if string(data) == key || containsGuardedViewKeyV3(data, key) {
			t.Fatalf("empty plan wrote optional row %q: %s", key, data)
		}
	}
	if ClonePlan(&Plan{}).GuardedConsumeViewCFGV3 != nil {
		t.Fatal("empty clone created a synthetic V3 row slice")
	}
}

func containsGuardedViewKeyV3(data []byte, key string) bool {
	var values map[string]json.RawMessage
	if json.Unmarshal(data, &values) != nil {
		return true
	}
	_, found := values[key]
	return found
}
