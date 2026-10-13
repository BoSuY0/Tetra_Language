package plir

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/semantics"
)

const guardedConsumedViewThrowSourceV3 = `enum Inner:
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

func TestGuardedConsumedViewCheckedCFGV3(t *testing.T) {
	prog := dataflowBlockLocalProgram(t, guardedConsumedViewThrowSourceV3, true)
	rows, err := CheckedGuardedConsumedViewCFGV3(prog)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].Function != "take" ||
		len(rows[0].Views) != 2 || len(rows[0].Terminals) != 4 ||
		rows[0].PatternAlias.OwnerLocal != "owner" ||
		rows[0].PatternAlias.PayloadPath != "value.held.0" {
		t.Fatalf("checked CFG rows = %+v", rows)
	}
	for _, fn := range prog.Funcs {
		if fn.Name != "take" {
			continue
		}
		for _, view := range rows[0].Views {
			matched := 0
			for _, op := range fn.Ops {
				if op.ID != view.Operation {
					continue
				}
				matched++
				if op.GuardedViewOwnerDefinitionV3 != rows[0].PatternAlias.OwnerDefinitionV3 {
					t.Fatalf("view %q lost its exact scoped owner: %+v", view.Name, op)
				}
			}
			if matched != 1 {
				t.Fatalf("view %q has %d producer operations", view.Name, matched)
			}
		}
	}
	for _, terminal := range rows[0].Terminals {
		if len(terminal.CleanupBindings) != 2 || len(terminal.LiveViewSets) != 1 {
			t.Fatalf("terminal obligation = %+v", terminal)
		}
		if terminal.Kind == OpThrow && (len(terminal.LiveViewSets[0]) != 2 ||
			terminal.ThrowCase == nil || terminal.ThrowCase.Type != "Failure" ||
			terminal.ThrowCase.Case != "bad" || terminal.ThrowCase.Ordinal != 0) {
			t.Fatalf("throw lost checked case or both live views: %+v", terminal)
		} else if terminal.Kind == OpReturn && terminal.ThrowCase != nil {
			t.Fatalf("normal return acquired throw authority: %+v", terminal)
		}
	}
	for _, block := range rows[0].ReachableBlocks {
		if strings.HasPrefix(block, "match_join:") {
			t.Fatalf("synthetic unreachable join became reachable: %+v", rows[0])
		}
	}
}

func TestGuardedConsumedViewOneViewKeepsPriorPLIRWireV3(t *testing.T) {
	source := strings.Replace(guardedConsumedViewThrowSourceV3,
		"                var second: []u8 = core.island_make_u8(owner, 1)\n", "", 1)
	source = strings.Replace(source, "                second[0] = 4\n", "", 1)
	source = strings.Replace(source, "return second[0]", "return first[0]", 1)
	prog := dataflowBlockLocalProgram(t, source, true)
	for _, fn := range prog.Funcs {
		if fn.Name != "take" {
			continue
		}
		if len(fn.GuardedViewPatternAliasesV3) != 0 {
			t.Fatal("one-view V2 function acquired V3 aliases")
		}
		for _, op := range fn.Ops {
			if op.GuardedViewOwnerDefinitionV3 != "" || op.GuardedThrowCaseV3 != nil {
				t.Fatalf("one-view V2 operation acquired V3 wire: %+v", op)
			}
		}
	}
}

func TestGuardedConsumedViewCheckedCFGMutationsV3(t *testing.T) {
	for _, tc := range []struct {
		name string
		edit func(*Function)
		want string
	}{
		{"reachable-synthetic-join", func(fn *Function) {
			for index := range fn.Blocks {
				if strings.HasPrefix(fn.Blocks[index].ID, "match_test:") {
					fn.Blocks[index].Succs = append(fn.Blocks[index].Succs, "match_join:2")
				}
				if fn.Blocks[index].ID == "match_join:2" {
					fn.Blocks[index].Preds = append(fn.Blocks[index].Preds, "match_test:4")
				}
			}
		}, ""},
		{"backedge", func(fn *Function) {
			for index := range fn.Blocks {
				if fn.Blocks[index].ID == "if_then:5" {
					fn.Blocks[index].Succs = append(fn.Blocks[index].Succs, "match_case:3")
				}
				if fn.Blocks[index].ID == "match_case:3" {
					fn.Blocks[index].Preds = append(fn.Blocks[index].Preds, "if_then:5")
				}
			}
		}, ""},
		{"missing-throw-cleanup", func(fn *Function) {
			for index, action := range fn.CleanupPlan {
				if strings.HasPrefix(action.Source, "throw@") {
					fn.CleanupPlan = append(fn.CleanupPlan[:index], fn.CleanupPlan[index+1:]...)
					return
				}
			}
		}, ""},
		{"missing-checked-throw-case", func(fn *Function) {
			for index := range fn.Ops {
				if fn.Ops[index].Kind == OpThrow {
					fn.Ops[index].GuardedThrowCaseV3 = nil
					return
				}
			}
		}, "checked throw case"},
		{"foreign-checked-throw-type", func(fn *Function) {
			for index := range fn.Ops {
				if fn.Ops[index].Kind == OpThrow {
					fn.Ops[index].GuardedThrowCaseV3.Type = "Other"
					return
				}
			}
		}, "checked throw case"},
		{"foreign-checked-throw-case", func(fn *Function) {
			for index := range fn.Ops {
				if fn.Ops[index].Kind == OpThrow {
					fn.Ops[index].GuardedThrowCaseV3.Case = "other"
					return
				}
			}
		}, "checked throw case"},
		{"wrong-view-source", func(fn *Function) {
			for index := range fn.Ops {
				if fn.Ops[index].Kind == OpAllocIntent {
					fn.Ops[index].Source = "forged.tetra:99:1"
					return
				}
			}
		}, ""},
		{"wrong-owner", func(fn *Function) {
			fn.Values = append(
				fn.Values,
				Value{ID: valueID(ValueLocal, "other"), Kind: ValueLocal, Type: "island"},
			)
			for index := range fn.Ops {
				if fn.Ops[index].Kind == OpAllocIntent {
					fn.Ops[index].Inputs[0] = "other"
				}
			}
		}, "checked pattern owner"},
		{"wrong-root", func(fn *Function) { fn.GuardedViewPatternAliasesV3[0].RootParam = "other" }, ""},
		{"wrong-case", func(fn *Function) { fn.GuardedViewPatternAliasesV3[0].CaseOrdinal ^= 1 }, ""},
		{
			"wrong-path",
			func(fn *Function) { fn.GuardedViewPatternAliasesV3[0].PayloadPath = "value.empty.0" },
			"",
		},
		{
			"wrong-binder",
			func(fn *Function) { fn.GuardedViewPatternAliasesV3[0].OwnerLocal = "heap" },
			"",
		},
		{"wrong-owner-definition", func(fn *Function) {
			for index := range fn.Ops {
				if fn.Ops[index].Kind == OpAllocIntent {
					fn.Ops[index].GuardedViewOwnerDefinitionV3 = guardedViewDefinitionIDV3(
						"enum_payload", fn.Module, fn.Name, "shadowed-owner.tetra:1:1", "owner", 0)
					return
				}
			}
		}, "different scoped pattern owner"},
		{"wrong-optional-definition", func(fn *Function) {
			fn.GuardedViewPatternAliasesV3[0].OptionalDefinitionV3 = "shadowed-optional"
		}, ""},
		{"wrong-root-definition", func(fn *Function) {
			fn.GuardedViewPatternAliasesV3[0].RootDefinitionV3 = "shadowed-root"
		}, ""},
		{
			"wrong-case-block",
			func(fn *Function) { fn.GuardedViewPatternAliasesV3[0].CaseBlock = "match_case:7" },
			"",
		},
		{"orphan-view-birth", func(fn *Function) {
			for _, op := range fn.Ops {
				if op.Kind != OpAllocIntent {
					continue
				}
				for index := range fn.Blocks {
					if fn.Blocks[index].ID != op.Block {
						continue
					}
					for slot, id := range fn.Blocks[index].Ops {
						if id == op.ID {
							fn.Blocks[index].Ops = append(fn.Blocks[index].Ops[:slot], fn.Blocks[index].Ops[slot+1:]...)
							return
						}
					}
				}
			}
		}, "unexecuted or duplicate view birth"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			prog := dataflowBlockLocalProgram(t, guardedConsumedViewThrowSourceV3, true)
			for index := range prog.Funcs {
				if prog.Funcs[index].Name == "take" {
					tc.edit(&prog.Funcs[index])
				}
			}
			_, err := CheckedGuardedConsumedViewCFGV3(prog)
			if err == nil {
				t.Fatal("forged CFG or cleanup was accepted")
			}
			if tc.want != "" && !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("wrong refusal %q, want %q", err, tc.want)
			}
		})
	}
}

func TestGuardedConsumedViewCheckedCFGRejectsSeparateOwnerSourceV3(t *testing.T) {
	source := strings.Replace(guardedConsumedViewThrowSourceV3,
		"    unsafe:\n        if let inner = value:",
		"    unsafe:\n        let extra: island = core.island_new(64)\n        if let inner = value:", 1)
	source = strings.ReplaceAll(
		source,
		"core.island_make_u8(owner, 1)",
		"core.island_make_u8(extra, 1)",
	)
	file, err := frontend.ParseFile([]byte(source), "separate-owner.tetra")
	if err != nil {
		t.Fatal(err)
	}
	world := &module.World{EntryModule: file.Module, Files: []*frontend.FileAST{file},
		ByModule: map[string]*frontend.FileAST{file.Module: file}}
	checked, err := semantics.CheckWorldOpt(world, semantics.CheckOptions{
		RequireMain: true, CanonicalAggregateReleaseV1: true,
	})
	if err != nil {
		t.Fatalf("wrong-owner source must be valid: %v", err)
	}
	prog, err := FromCheckedProgram(checked)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := CheckedGuardedConsumedViewCFGV3(prog); err == nil ||
		!strings.Contains(err.Error(), "checked pattern owner") {
		t.Fatalf("separate Island owner was not refused at checked PLIR lineage: %v", err)
	}
}

func TestGuardedConsumedViewCheckedCFGRejectsShadowedPatternOwnerV3(t *testing.T) {
	const source = `enum Inner:
    case empty
    case held(island, []u8)
enum Failure:
    case bad
func take(value: consume Inner?, other: Inner, fail: bool) -> Int throws Failure
uses alloc, islands, mem:
    unsafe:
        if let inner = value:
            match inner:
            case Inner.held(owner, heap):
                match other:
                case Inner.held(owner, other_heap):
                    var first: []u8 = core.island_make_u8(owner, 1)
                    var second: []u8 = core.island_make_u8(owner, 1)
                    first[0] = 3
                    second[0] = 4
                    if fail:
                        throw Failure.bad
                    return second[0]
                case Inner.empty:
                    return 0
            case Inner.empty:
                return 0
        return 0
func main() -> Int:
    return 0
`
	file, err := frontend.ParseFile([]byte(source), "shadowed-owner.tetra")
	if err != nil {
		t.Fatal(err)
	}
	world := &module.World{EntryModule: file.Module, Files: []*frontend.FileAST{file},
		ByModule: map[string]*frontend.FileAST{file.Module: file}}
	checked, err := semantics.CheckWorldOpt(world, semantics.CheckOptions{
		RequireMain: true, CanonicalAggregateReleaseV1: true,
	})
	if err != nil {
		t.Fatalf("shadowed owner source must be valid: %v", err)
	}
	prog, err := FromCheckedProgram(checked)
	if err != nil {
		t.Fatal(err)
	}
	var takeDecl *frontend.FuncDecl
	for _, fn := range checked.Funcs {
		if fn.Name == "take" {
			takeDecl = fn.Decl
		}
	}
	definitions, closed := guardedViewSourceDefinitionsV3(takeDecl)
	if !closed || len(definitions["owner"]) != 2 {
		t.Fatalf("checked source did not expose both scoped owner definitions: %+v", definitions["owner"])
	}
	for _, fn := range prog.Funcs {
		if fn.Name != "take" {
			continue
		}
		if fn.ReleaseUnsupported == nil || len(fn.GuardedViewPatternAliasesV3) != 0 {
			t.Fatalf("shadow source unexpectedly gained V3 authority: %+v", fn)
		}
	}
	rows, err := CheckedGuardedConsumedViewCFGV3(prog)
	if err != nil || len(rows) != 0 {
		t.Fatalf("quarantined shadow source produced a V3 row: %+v, %v", rows, err)
	}
}

func TestGuardedConsumedViewCheckedCFGBothCaseOrdersV3(t *testing.T) {
	heldLast := strings.Replace(
		guardedConsumedViewThrowSourceV3,
		"case Inner.held(owner, heap):",
		"case Inner.empty:\n                return 0\n            case Inner.held(owner, heap):",
		1,
	)
	heldLast = strings.Replace(heldLast,
		"            case Inner.empty:\n                return 0\n        return 0",
		"        return 0", 1)
	heldZero := strings.Replace(guardedConsumedViewThrowSourceV3,
		"    case empty\n    case held(island, []u8)",
		"    case held(island, []u8)\n    case empty", 1)
	heldZeroLast := strings.Replace(heldLast,
		"    case empty\n    case held(island, []u8)",
		"    case held(island, []u8)\n    case empty", 1)
	for _, tc := range []struct {
		name, source string
		ordinal      int32
		tested       bool
	}{
		{"held-first", guardedConsumedViewThrowSourceV3, 1, true},
		{"held-last", heldLast, 1, false},
		{"held-zero-first", heldZero, 0, true},
		{"held-zero-last", heldZeroLast, 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			prog := dataflowBlockLocalProgram(t, tc.source, true)
			rows, err := CheckedGuardedConsumedViewCFGV3(prog)
			if err != nil {
				t.Fatal(err)
			}
			if len(rows) != 1 || rows[0].PatternAlias.CaseOrdinal != tc.ordinal ||
				(rows[0].PatternAlias.CaseTestOperation != "") != tc.tested {
				t.Fatalf("case-order lineage = %+v", rows)
			}
		})
	}
}
