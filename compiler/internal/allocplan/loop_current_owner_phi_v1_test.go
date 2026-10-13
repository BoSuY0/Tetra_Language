package allocplan

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/semantics"
)

func loopCurrentOwnerPlanRowForTestV1(t *testing.T) LoopCurrentOwnerPhiPlanV1 {
	t.Helper()
	row, err := finalizeLoopCurrentOwnerPhiPlanV1(LoopCurrentOwnerPhiPlanV1{
		Schema: LoopCurrentOwnerPhiPlanSchemaV1,
		Source: plir.LoopCurrentOwnerPhiV1{
			Schema: plir.LoopCurrentOwnerPhiSchemaV1,
			Module: "app", FunctionID: "step", WhileSource: "app.tetra:9:1",
			CurrentBindingID: "current", GuardIDs: []string{"held"},
			Incoming: []plir.LoopCurrentOwnerPhiIncomingV1{
				{Kind: "entry", PredBlock: "preheader", BindingID: "g0"},
				{Kind: "backedge", PredBlock: "latch", BindingID: "g1"},
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	return row
}

func literalIslandLoopPlanFixtureV2(t *testing.T, bare bool, count int) (*Plan, *plir.Program) {
	t.Helper()
	typeName, value := "Inner?", "Inner.held(core.island_new(64))"
	if bare {
		typeName, value = "island", "core.island_new(64)"
	}
	source := ("enum Inner:\n    case empty\n    case held(island)\nfunc" +
		" main() -> Int\nuses alloc, islands, mem:\n    unsafe:\n") +
		"        var owner: " +
		typeName + " = " + value + "\n        var index: Int = 0\n        while index < 1000:\n" +
		strings.Repeat(
			"            owner = "+value+"\n", count) + "            index = index + 1\n        return 0\n"
	file, err := frontend.ParseFile([]byte(source), "literal-loop.tetra")
	if err != nil {
		t.Fatal(err)
	}
	checked, err := semantics.CheckWorldOpt(&module.World{EntryModule: file.Module,
		Files: []*frontend.FileAST{file}, ByModule: map[string]*frontend.FileAST{file.Module: file}},
		semantics.CheckOptions{
			RequireMain: true, CanonicalAggregateReleaseV1: true, ExplicitMemoryRuntimeV2: true})
	if err != nil {
		t.Fatal(err)
	}
	prog, err := plir.FromCheckedProgram(checked)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := loopCurrentOwnerPhiPlanRowsV1(prog)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 {
		t.Fatal("missing exact logical source row")
	}
	plan := &Plan{LoopCurrentOwnerPhisV1: rows,
		Functions: []FunctionPlan{{Name: "main", ReleaseBindings: prog.Funcs[0].ReleaseBindings}}}
	if err := VerifyLoopCurrentOwnerPhiForPLIRV1(plan, prog); err != nil {
		t.Fatal(err)
	}
	return plan, prog
}

func TestLiteralIslandLoopPlanReplayV2(t *testing.T) {
	for _, bare := range []bool{false, true} {
		for _, count := range []int{1, 2} {
			t.Run(fmt.Sprintf("bare_%t/sites_%d", bare, count), func(t *testing.T) {
				plan, prog := literalIslandLoopPlanFixtureV2(t, bare, count)
				for _, test := range []struct {
					name   string
					change func(*plir.LoopCurrentOwnerPhiV1)
				}{
					{"literal-bound", func(r *plir.LoopCurrentOwnerPhiV1) { r.LiteralV2.Limit++ }},
					{"site-capacity",
						func(r *plir.LoopCurrentOwnerPhiV1) { r.LiteralV2.Transitions[0].FreshBytes++ }},
					{"source-position", func(r *plir.LoopCurrentOwnerPhiV1) { r.LiteralV2.ConditionIndex.Col++ }},
					{"entry-predecessor",
						func(r *plir.LoopCurrentOwnerPhiV1) { r.Incoming[0].PredBlock = r.BodyBlock }},
					{"root-kind", func(r *plir.LoopCurrentOwnerPhiV1) { r.RootType = "other" }},
					{"entry-owner",
						func(r *plir.LoopCurrentOwnerPhiV1) { r.Incoming[0].BindingID = r.CurrentBindingID }},
					{"fresh-source", func(
						r *plir.LoopCurrentOwnerPhiV1) {
						r.LiteralV2.Transitions[0].ProduceSource = r.InitialProduceSource
					}},
					{"last-current",
						func(r *plir.LoopCurrentOwnerPhiV1) { r.Incoming[1].BindingID = r.CurrentBindingID }},
				} {
					t.Run(test.name, func(t *testing.T) {
						copy := ClonePlan(plan)
						test.change(&copy.LoopCurrentOwnerPhisV1[0].Source)
						row, err := finalizeLoopCurrentOwnerPhiPlanV1(copy.LoopCurrentOwnerPhisV1[0])
						if err != nil {
							return
						}
						copy.LoopCurrentOwnerPhisV1[0] = row
						if err := VerifyLoopCurrentOwnerPhiForPLIRV1(copy, prog); err == nil {
							t.Fatal("redigested source mutation passed complete PLIR replay")
						}
					})
				}
				copy := ClonePlan(plan)
				copy.LoopCurrentOwnerPhisV1[0].Source.LiteralV2.Sites[0].Producer.Col++
				if plan.LoopCurrentOwnerPhisV1[0].Source.LiteralV2.Sites[0].
					Producer.Col == copy.LoopCurrentOwnerPhisV1[0].Source.LiteralV2.Sites[0].Producer.Col {
					t.Fatal("literal source clone aliases checked positions")
				}
			})
		}
	}
}

func TestLoopCurrentOwnerPhiPlanV1CloneAndDigest(t *testing.T) {
	original := &Plan{LoopCurrentOwnerPhisV1: []LoopCurrentOwnerPhiPlanV1{
		loopCurrentOwnerPlanRowForTestV1(t),
	}}
	if err := verifyLoopCurrentOwnerPhiPlanRowsV1(original.LoopCurrentOwnerPhisV1); err != nil {
		t.Fatal(err)
	}
	copy := ClonePlan(original)
	copy.LoopCurrentOwnerPhisV1[0].Source.GuardIDs[0] = "forged"
	copy.LoopCurrentOwnerPhisV1[0].Source.Incoming[1].BindingID = "g0"
	if original.LoopCurrentOwnerPhisV1[0].Source.GuardIDs[0] != "held" ||
		original.LoopCurrentOwnerPhisV1[0].Source.Incoming[1].BindingID != "g1" {
		t.Fatal("Plan clone aliases source row")
	}
	if err := verifyLoopCurrentOwnerPhiPlanRowsV1(copy.LoopCurrentOwnerPhisV1); err == nil {
		t.Fatal("changed source row retained its digest")
	}
	copy.LoopCurrentOwnerPhisV1[0] = original.LoopCurrentOwnerPhisV1[0]
	copy.LoopCurrentOwnerPhisV1[0].Digest = strings.Repeat(
		"0",
		len(copy.LoopCurrentOwnerPhisV1[0].Digest),
	)
	if err := verifyLoopCurrentOwnerPhiPlanRowsV1(copy.LoopCurrentOwnerPhisV1); err == nil {
		t.Fatal("forged digest accepted")
	}
}

func TestLoopCurrentOwnerPhiPlanV1NoRowWireAndNameScope(t *testing.T) {
	plan := &Plan{}
	raw, err := json.Marshal(plan)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "loop_current_owner_phis_v1") {
		t.Fatalf("no-row Plan added loop field: %s", raw)
	}
	if ClonePlan(plan).LoopCurrentOwnerPhisV1 != nil {
		t.Fatal("nil no-row Plan became non-nil")
	}
	duplicateNames := &plir.Program{Funcs: []plir.Function{
		{Module: "one", Name: "step"}, {Module: "two", Name: "step"},
	}}
	if rows, err := loopCurrentOwnerPhiPlanRowsV1(duplicateNames); err != nil || rows != nil {
		t.Fatalf("no-row function names changed behavior: rows=%v err=%v", rows, err)
	}
	if err := requireUnambiguousLoopCurrentFunctionsV1(duplicateNames); err == nil {
		t.Fatal("phi-bearing name map would silently choose one module")
	}
}

func TestLoopCurrentOwnerPhiPlanV1RejectsUnmatchedRows(t *testing.T) {
	row := loopCurrentOwnerPlanRowForTestV1(t)
	plan := &Plan{LoopCurrentOwnerPhisV1: []LoopCurrentOwnerPhiPlanV1{row}}
	noRowProgram := &plir.Program{Funcs: []plir.Function{{Module: "app", Name: "step"}}}
	if err := VerifyLoopCurrentOwnerPhiForPLIRV1(plan, noRowProgram); err == nil {
		t.Fatal("Plan-only row passed source replay")
	}
	plan.LoopCurrentOwnerPhisV1 = nil
	withRowProgram := &plir.Program{Funcs: []plir.Function{{
		Module: "app", Name: "step",
		LoopCurrentOwnerPhisV1: []plir.LoopCurrentOwnerPhiV1{row.Source},
	}}}
	if err := VerifyLoopCurrentOwnerPhiForPLIRV1(plan, withRowProgram); err == nil {
		t.Fatal("PLIR-only row passed plan replay")
	}
	plan.LoopCurrentOwnerPhisV1 = []LoopCurrentOwnerPhiPlanV1{row, row}
	if err := verifyLoopCurrentOwnerPhiPlanRowsV1(plan.LoopCurrentOwnerPhisV1); err == nil {
		t.Fatal("duplicate Plan row passed canonical ordering")
	}
}
