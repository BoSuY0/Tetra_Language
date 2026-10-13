package plir

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/semantics"
)

const loopCurrentOwnerSourceV1 = `enum Inner:
    case empty
    case held(island)
func step(limit: Int) -> Int
uses alloc, islands, mem:
    unsafe:
        var value: Inner? = Inner.held(core.island_new(64))
        var index: Int = 0
        while index < limit:
            value = Inner.held(core.island_new(128))
            index = index + 1
        return index
func main() -> Int
uses alloc, islands, mem:
    return step(0)
`

func checkedLoopCurrentProgramV1(t *testing.T, source string) *semantics.CheckedProgram {
	t.Helper()
	file, err := frontend.ParseFile([]byte(source), "loop-current-owner.tetra")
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
	return checked
}

func builtLoopCurrentProgramV1(t *testing.T, source string) (*semantics.CheckedProgram, *Program) {
	t.Helper()
	checked := checkedLoopCurrentProgramV1(t, source)
	prog, err := FromCheckedProgram(checked)
	if err != nil {
		t.Fatal(err)
	}
	if err := VerifyProgram(prog); err != nil {
		t.Fatal(err)
	}
	return checked, prog
}

func loopCurrentStepV1(t *testing.T, prog *Program) *Function {
	t.Helper()
	for index := range prog.Funcs {
		if prog.Funcs[index].Name == "step" {
			return &prog.Funcs[index]
		}
	}
	t.Fatal("missing step")
	return nil
}

func loopCurrentHeldFirstSourceV1() string {
	return strings.Replace(loopCurrentOwnerSourceV1,
		"case empty\n    case held(island)",
		"case held(island)\n    case empty", 1)
}

func TestLoopCurrentOwnerPLIRV1(t *testing.T) {
	for _, test := range []struct {
		name    string
		source  string
		ordinal int32
	}{
		{"held-last", loopCurrentOwnerSourceV1, 1},
		{"held-first", loopCurrentHeldFirstSourceV1(), 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, prog := builtLoopCurrentProgramV1(t, test.source)
			rows, err := CheckedLoopCurrentOwnerPhisV1(prog)
			if err != nil {
				t.Fatal(err)
			}
			fn := loopCurrentStepV1(t, prog)
			if len(rows) != 1 || len(fn.LoopCurrentOwnerPhisV1) != 1 ||
				rows[0].HeldOrdinal != test.ordinal || len(rows[0].Incoming) != 2 ||
				rows[0].Incoming[0].Kind != "entry" ||
				rows[0].Incoming[1].Kind != "backedge" ||
				rows[0].Incoming[0].BindingID == rows[0].Incoming[1].BindingID ||
				len(fn.CleanupPlan) != 1 ||
				fn.CleanupPlan[0].ReleaseBindingID != rows[0].CurrentBindingID {
				t.Fatal("zero-iteration entry, fresh backedge, or current exit cleanup differs")
			}
			copy := CloneLoopCurrentOwnerPhiV1(rows[0])
			copy.Incoming[0].BindingID = "forged"
			if rows[0].Incoming[0].BindingID == "forged" ||
				fn.LoopCurrentOwnerPhisV1[0].Incoming[0].BindingID == "forged" {
				t.Fatal("phi row clone aliases retained input")
			}
		})
	}
}

// These are checked CFG edges for a symbolic limit. This test does not execute
// the loop or prove physical release on either route.
func TestLoopCurrentOwnerZeroAndMultipleIterationEdgesV1(t *testing.T) {
	var first LoopCurrentOwnerPhiV1
	for _, test := range []struct{ name, call string }{
		{"zero-call", "step(0)"},
		{"three-call", "step(3)"},
	} {
		t.Run(test.name, func(t *testing.T) {
			source := strings.Replace(loopCurrentOwnerSourceV1, "step(0)", test.call, 1)
			_, prog := builtLoopCurrentProgramV1(t, source)
			fn := loopCurrentStepV1(t, prog)
			row := fn.LoopCurrentOwnerPhisV1[0]
			blocks := map[string]BasicBlock{}
			for _, block := range fn.Blocks {
				blocks[block.ID] = block
			}
			header := blocks[row.HeaderBlock]
			if !containsString(header.Succs, row.AfterBlock) ||
				!containsString(header.Succs, row.BodyBlock) ||
				!containsString(header.Preds, row.PreheaderBlock) ||
				!containsString(header.Preds, row.LatchBlock) ||
				fn.CleanupPlan[0].ReleaseBindingID != row.CurrentBindingID {
				t.Fatal("zero edge, backedge, or common current-owner exit is missing")
			}
			if first.Schema == "" {
				first = CloneLoopCurrentOwnerPhiV1(row)
			}
			if !reflect.DeepEqual(first, row) {
				t.Fatal("call-site iteration argument changed the checked loop-current row")
			}
		})
	}
}

func TestLoopCurrentOwnerCoherentWrongHeldOrdinalV1(t *testing.T) {
	for _, test := range []struct{ name, source string }{
		{"held-last", loopCurrentOwnerSourceV1},
		{"held-first", loopCurrentHeldFirstSourceV1()},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, prog := builtLoopCurrentProgramV1(t, test.source)
			fn := loopCurrentStepV1(t, prog)
			row := &fn.LoopCurrentOwnerPhisV1[0]
			row.HeldOrdinal = 1 - row.HeldOrdinal
			fn.Ops[12].Inputs = []string{fmt.Sprintf(
				"active_sum:enum:%s.held:%d", row.EnumType, row.HeldOrdinal,
			)}
			if err := VerifyProgram(prog); err == nil {
				t.Fatal("coherently forged held ordinal passed release-descriptor verification")
			}
		})
	}
}

func TestLoopCurrentOwnerPLIRMutationsV1(t *testing.T) {
	for _, test := range []struct {
		name   string
		change func(*Function)
	}{
		{"missing-row", func(fn *Function) { fn.LoopCurrentOwnerPhisV1 = nil }},
		{"duplicate-row", func(fn *Function) {
			fn.LoopCurrentOwnerPhisV1 = append(fn.LoopCurrentOwnerPhisV1, fn.LoopCurrentOwnerPhisV1[0])
		}},
		{"wrong-entry-binding", func(fn *Function) {
			fn.LoopCurrentOwnerPhisV1[0].Incoming[0].BindingID =
				fn.LoopCurrentOwnerPhisV1[0].Incoming[1].BindingID
		}},
		{
			"missing-backedge-predecessor",
			func(fn *Function) { fn.Blocks[1].Preds = fn.Blocks[1].Preds[:1] },
		},
		{"swapped-incoming-predecessors", func(fn *Function) {
			fn.LoopCurrentOwnerPhisV1[0].Incoming[0],
				fn.LoopCurrentOwnerPhisV1[0].Incoming[1] = fn.LoopCurrentOwnerPhisV1[0].Incoming[1],
				fn.LoopCurrentOwnerPhisV1[0].Incoming[0]
		}},
		{"duplicate-incoming-predecessor", func(fn *Function) {
			fn.LoopCurrentOwnerPhisV1[0].Incoming[1].PredBlock =
				fn.LoopCurrentOwnerPhisV1[0].Incoming[0].PredBlock
		}},
		{"wrong-backedge-transfer", func(fn *Function) {
			fn.LoopCurrentOwnerPhisV1[0].Incoming[1].TransferOpID =
				fn.LoopCurrentOwnerPhisV1[0].Incoming[0].TransferOpID
		}},
		{"wrong-guard", func(fn *Function) {
			fn.LoopCurrentOwnerPhisV1[0].GuardOpID = fn.LoopCurrentOwnerPhisV1[0].ExitReturnOpID
		}},
		{
			"forged-while-source",
			func(fn *Function) { fn.LoopCurrentOwnerPhisV1[0].WhileSource = "forged:1:1" },
		},
		{
			"forged-initial-source",
			func(fn *Function) { fn.LoopCurrentOwnerPhisV1[0].InitialSource = "forged:1:1" },
		},
		{
			"forged-current-birth",
			func(fn *Function) { fn.LoopCurrentOwnerPhisV1[0].CurrentBirthID = "loop_phi:forged" },
		},
		{
			"forged-current-digest",
			func(fn *Function) { fn.LoopCurrentOwnerPhisV1[0].CurrentBindingDigest = "forged" },
		},
		{
			"forged-entry-digest",
			func(fn *Function) { fn.LoopCurrentOwnerPhisV1[0].Incoming[0].BindingDigest = "forged" },
		},
		{"wrong-fresh-size", func(fn *Function) { fn.LoopCurrentOwnerPhisV1[0].Transition.FreshBytes++ }},
		{"entry-producer-retarget", func(fn *Function) { fn.Ops[1].CallTarget = "core.island_reset" }},
		{"body-producer-retarget", func(fn *Function) { fn.Ops[7].CallTarget = "core.island_reset" }},
		{"entry-producer-dispatch", func(fn *Function) { fn.Ops[1].CallDispatch = CallDispatchExternal }},
		{"body-producer-dispatch", func(fn *Function) { fn.Ops[7].CallDispatch = CallDispatchExternal }},
		{"wrong-source-site", func(fn *Function) { fn.Ops[7].Source = fn.Ops[1].Source }},
		{"forged-aggregate-alias", func(fn *Function) { fn.Ops[8].Outputs = []string{"value"} }},
		{"saved-entry-alias", func(fn *Function) { fn.Ops[5].Outputs = []string{"old"} }},
		{"wrong-old-generation", func(fn *Function) {
			fn.Ops[10].ReleaseUses[0].BindingID = fn.LoopCurrentOwnerPhisV1[0].Incoming[0].BindingID
		}},
		{"stale-entry-use-at-backedge", func(fn *Function) {
			fn.Ops[14].ReleaseUses[0].BindingID = fn.LoopCurrentOwnerPhisV1[0].Incoming[0].BindingID
		}},
		{"wrong-exit-owner", func(fn *Function) {
			fn.CleanupPlan[0].ReleaseBindingID = fn.LoopCurrentOwnerPhisV1[0].Incoming[0].BindingID
		}},
		{
			"extra-backedge-alias",
			func(fn *Function) { fn.Blocks[2].Ops = append(fn.Blocks[2].Ops, fn.Blocks[0].Ops[2]) },
		},
		{"reordered-operation-wire", func(fn *Function) { fn.Ops[7], fn.Ops[8] = fn.Ops[8], fn.Ops[7] }},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, prog := builtLoopCurrentProgramV1(t, loopCurrentOwnerSourceV1)
			test.change(loopCurrentStepV1(t, prog))
			if err := VerifyProgram(prog); err == nil {
				t.Fatal("forged loop-current program passed verification")
			}
		})
	}
}

func TestLoopCurrentOwnerIncrementalRebuildV1(t *testing.T) {
	checked, previous := builtLoopCurrentProgramV1(t, loopCurrentOwnerSourceV1)
	loopCurrentStepV1(t, previous).LoopCurrentOwnerPhisV1[0].Incoming[1].BindingID = "stale"
	rebuilt, err := FromCheckedProgramIncremental(checked, previous, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := VerifyProgram(rebuilt); err != nil {
		t.Fatal(err)
	}
	if loopCurrentStepV1(t, rebuilt).LoopCurrentOwnerPhisV1[0].Incoming[1].BindingID == "stale" {
		t.Fatal("incremental path reused a stale phi row")
	}
	ordinary := strings.Replace(loopCurrentOwnerSourceV1,
		`    unsafe:
        var value: Inner? = Inner.held(core.island_new(64))
        var index: Int = 0
        while index < limit:
            value = Inner.held(core.island_new(128))
            index = index + 1
        return index`, `    return limit`, 1)
	if ordinary == loopCurrentOwnerSourceV1 {
		t.Fatal("ordinary source was not changed")
	}
	checkedOrdinary := checkedLoopCurrentProgramV1(t, ordinary)
	if _, err := FromCheckedProgramIncremental(checkedOrdinary, previous, nil); err == nil {
		t.Fatal("cached phi survived a checked noncandidate function")
	}
}

func literalIslandLoopProgramV2(t *testing.T, bare bool, count int) *Program {
	t.Helper()
	typeName, value := "Inner?", "Inner.held(core.island_new(64))"
	if bare {
		typeName, value = "island", "core.island_new(64)"
	}
	source := "enum Inner:\n    case empty\n    case held(island)\n" +
		"func main() -> Int\nuses alloc, islands, mem:\n    unsafe:\n" +
		"        var owner: " + typeName + " = " + value + "\n" +
		"        var index: Int = 0\n        while index < 1000:\n" +
		strings.Repeat("            owner = "+value+"\n", count) +
		"            index = index + 1\n        return 0\n"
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
	prog, err := FromCheckedProgram(checked)
	if err != nil {
		t.Fatal(err)
	}
	if err := VerifyProgram(prog); err != nil {
		for _, fn := range prog.Funcs {
			t.Logf("ops=%+v bindings=%+v cleanup=%+v", fn.Ops, fn.ReleaseBindings, fn.CleanupPlan)
		}
		t.Fatal(err)
	}
	return prog
}

func TestLiteralIslandLoopPLIRV2(t *testing.T) {
	for _, bare := range []bool{false, true} {
		for _, count := range []int{1, 2} {
			t.Run(fmt.Sprintf("bare_%t/sites_%d", bare, count), func(t *testing.T) {
				prog := literalIslandLoopProgramV2(t, bare, count)
				rows, err := CheckedLoopCurrentOwnerPhisV1(prog)
				if err != nil ||
					len(rows) != 1 || rows[0].LiteralV2 == nil || len(rows[0].LiteralV2.Transitions) != count {
					t.Fatalf("rows=%+v error=%v", rows, err)
				}
				for _, test := range []struct {
					name   string
					change func(*Function)
				}{
					{"policy", func(fn *Function) { fn.ExplicitMemoryRuntimeV2 = false }},
					{"literal-bound", func(fn *Function) { fn.LoopCurrentOwnerPhisV1[0].LiteralV2.Limit++ }},
					{"initial-size", func(fn *Function) { fn.LoopCurrentOwnerPhisV1[0].InitialBytes++ }},
					{"first-size",
						func(fn *Function) { fn.LoopCurrentOwnerPhisV1[0].LiteralV2.Transitions[0].FreshBytes++ }},
					{"entry-predecessor", func(fn *Function) {
						fn.LoopCurrentOwnerPhisV1[0].Incoming[0].PredBlock = fn.LoopCurrentOwnerPhisV1[0].BodyBlock
					}},
					{"backedge-predecessor", func(fn *Function) {
						fn.
							LoopCurrentOwnerPhisV1[0].Incoming[1].PredBlock = fn.LoopCurrentOwnerPhisV1[0].PreheaderBlock
					}},
					{"entry-owner-at-first-drop", func(fn *Function) {
						row := fn.LoopCurrentOwnerPhisV1[0]
						id := row.LiteralV2.Transitions[0].OldDropOpID
						for i := range fn.Ops {
							if fn.Ops[i].ID == id {
								fn.Ops[i].ReleaseUses[0].BindingID = row.Incoming[0].BindingID
							}
						}
					}},
					{"wrong-exit-owner", func(fn *Function) {
						fn.CleanupPlan[0].ReleaseBindingID = fn.LoopCurrentOwnerPhisV1[0].Incoming[1].BindingID
					}},
					{"missing-first-transition",
						func(fn *Function) { fn.LoopCurrentOwnerPhisV1[0].LiteralV2.Transitions = nil }},
					{"stale-latch-owner", func(fn *Function) {
						row := &fn.LoopCurrentOwnerPhisV1[0]
						row.Incoming[1].BindingID = row.CurrentBindingID
					}},
				} {
					t.Run(test.name, func(t *testing.T) {
						copy := cloneProgramForLiteralLoopV2(t, prog)
						test.change(&copy.Funcs[0])
						if err := VerifyProgram(copy); err == nil {
							t.Fatal("mutated logical row admitted")
						}
					})
				}
			})
		}
	}
}

func cloneProgramForLiteralLoopV2(t *testing.T, prog *Program) *Program {
	t.Helper()
	copy := *prog
	copy.Funcs = append([]Function(nil), prog.Funcs...)
	for i := range copy.Funcs {
		fn := &copy.Funcs[i]
		fn.LoopCurrentOwnerPhisV1 =
			[]LoopCurrentOwnerPhiV1{CloneLoopCurrentOwnerPhiV1(fn.LoopCurrentOwnerPhisV1[0])}
		fn.Ops = append([]Operation(nil), fn.Ops...)
		for j := range fn.Ops {
			fn.Ops[j].ReleaseUses = append([]ReleaseUseV1(nil), fn.Ops[j].ReleaseUses...)
		}
		fn.CleanupPlan = append([]CleanupAction(nil), fn.CleanupPlan...)
	}
	return &copy
}
