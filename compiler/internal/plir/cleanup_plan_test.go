package plir

import (
	"reflect"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/semantics"
)

func TestDeterministicCleanupPlanTwoDefersLIFO(t *testing.T) {
	fn := cleanupPlanFunction(t, `
func main() -> Int
uses io:
    defer:
        print("first")
    defer:
        print("second")
    return 0
`)
	got := cleanupKindsOwners(fn.CleanupPlan)
	want := []string{
		"defer:defer:line 6:5",
		"defer:defer:line 4:5",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("cleanup order = %#v, want %#v", got, want)
	}
}

func TestDeterministicCleanupPlanDeferBeforeOwnedAllocation(t *testing.T) {
	fn := cleanupPlanFunction(t, `
func main() -> Int
uses alloc, mem, io:
    unsafe:
        let p: ptr = core.__alloc_bytes_internal(16)
        defer:
            print("cleanup")
        return 0
`)
	got := cleanupKindsOwners(fn.CleanupPlan)
	want := []string{
		"defer:defer:line 6:9",
		"owned_allocation:p",
	}
	if !reflect.DeepEqual(got[:2], want) {
		t.Fatalf("cleanup order = %#v, want prefix %#v", got, want)
	}
}

func TestDeterministicCleanupPlanDeferredOwnedDropsRunAtExitLIFO(t *testing.T) {
	prog := cleanupPlanCanonicalProgram(t, `
func main() -> Int
uses alloc, mem:
    let first: []u8 = core.make_u8(4)
    defer:
        drop(first)
    let before: Int = first.len
    let second: []u8 = core.make_u8(8)
    defer:
        drop(second)
    return before - 4
`)
	fn := cleanupFindFunction(t, prog, "main")
	for _, op := range fn.Ops {
		if op.Kind == OpRelease {
			t.Fatalf("deferred drop ran at registration: %#v", op)
		}
	}
	var got []string
	bindings := map[string]int{}
	for _, action := range fn.CleanupPlan {
		if !hasSourceEdge(action, "return@") {
			continue
		}
		if action.Kind == cleanupKindOwnedAllocation {
			t.Fatalf("deferred owner also has automatic cleanup: %#v", action)
		}
		if action.Kind != cleanupKindDeferredOwned {
			continue
		}
		got = append(got, action.OwnerPath)
		bindings[action.ReleaseBindingID]++
		if action.Block == "" || action.AfterOp == "" {
			t.Fatalf("deferred cleanup lacks an exit identity: %#v", action)
		}
	}
	want := []string{"second", "first"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("deferred cleanup order = %#v, want %#v", got, want)
	}
	for binding, count := range bindings {
		if binding == "" || count != 1 {
			t.Fatalf("deferred binding %q appears %d times", binding, count)
		}
	}
}

func TestDeterministicCleanupPlanReturnAndThrowEdges(t *testing.T) {
	prog := cleanupPlanProgram(t, `
enum E:
    case bad

func fail(flag: Bool) -> Int throws E
uses alloc, mem:
    unsafe:
        let p: ptr = core.__alloc_bytes_internal(16)
        if flag:
            throw E.bad
        return 1

func main() -> Int
uses alloc, mem:
    return catch fail(false):
    case E.bad:
        0
`)
	fn := cleanupFindFunction(t, prog, "fail")
	var returnOwned, throwOwned bool
	for _, action := range fn.CleanupPlan {
		if action.Kind != cleanupKindOwnedAllocation || action.OwnerPath != "p" {
			continue
		}
		if hasSourceEdge(action, "return@") {
			returnOwned = true
		}
		if hasSourceEdge(action, "throw@") {
			throwOwned = true
		}
	}
	if !returnOwned || !throwOwned {
		t.Fatalf("cleanup plan missing return/throw owned cleanup: %#v", fn.CleanupPlan)
	}
}

func TestDeterministicCleanupPlanBranchMatchLoopEarlyReturn(t *testing.T) {
	// Choice.three is named by no arm, so the statements below the match stay
	// reachable and every return below keeps its cleanup edge.
	fn := cleanupPlanFunction(t, `
enum Choice:
    case one
    case two
    case three

func main() -> Int
uses alloc, mem:
    unsafe:
        let p: ptr = core.__alloc_bytes_internal(16)
        if true:
            return 1
        match Choice.two:
        case Choice.one:
            return 2
        case Choice.two:
            return 3
        while true:
            return 4
        return 5
`)
	required := map[string]bool{
		"return@line 12:13": false,
		"return@line 15:13": false,
		"return@line 17:13": false,
		"return@line 19:13": false,
		"return@line 20:9":  false,
	}
	for _, action := range fn.CleanupPlan {
		if action.Kind != cleanupKindOwnedAllocation || action.OwnerPath != "p" {
			continue
		}
		for edge := range required {
			if hasSourceEdge(action, edge) {
				required[edge] = true
			}
		}
	}
	for edge, seen := range required {
		if !seen {
			t.Fatalf("cleanup plan missing edge %s: %#v", edge, fn.CleanupPlan)
		}
	}
}

// A match that always enters an arm, every arm of which returns, leaves nothing
// reachable below it. Planning a cleanup for a return that cannot run would let
// the frame free an allocation an arm has already handed back.
func TestDeterministicCleanupPlanClosedMatchEndsTheFunction(t *testing.T) {
	fn := cleanupPlanFunction(t, `
enum Choice:
    case one
    case two

func main() -> Int
uses alloc, mem:
    unsafe:
        let p: ptr = core.__alloc_bytes_internal(16)
        match Choice.two:
        case Choice.one:
            return 2
        case Choice.two:
            return 3
        return 5
`)
	planned := map[string]bool{}
	for _, action := range fn.CleanupPlan {
		if action.Kind != cleanupKindOwnedAllocation || action.OwnerPath != "p" {
			continue
		}
		for _, edge := range []string{
			"return@line 12:13",
			"return@line 14:13",
			"return@line 16:11",
		} {
			if hasSourceEdge(action, edge) {
				planned[edge] = true
			}
		}
	}
	if planned["return@line 16:11"] {
		t.Errorf("cleanup planned for an unreachable return: %#v", fn.CleanupPlan)
	}
	if !planned["return@line 12:13"] || !planned["return@line 14:13"] {
		t.Errorf("an arm return lost its cleanup: %#v", fn.CleanupPlan)
	}
}

func TestDeterministicCleanupPlanTransferredOwnershipNotCleaned(t *testing.T) {
	fn := cleanupPlanFunction(t, `
func sink(raw: consume ptr) -> Int:
    return 0

func main() -> Int
uses alloc, mem:
    unsafe:
        let p: ptr = core.__alloc_bytes_internal(16)
        return sink(p)
`)
	for _, action := range fn.CleanupPlan {
		if action.Kind == cleanupKindOwnedAllocation && action.OwnerPath == "p" {
			t.Fatalf(
				"transferred pointer p must not be cleaned by caller: %#v",
				fn.CleanupPlan,
			)
		}
	}
}

func TestDeterministicCleanupPlanDropMarksOwnerReleased(t *testing.T) {
	planner := cleanupPlanBuilder{}
	state := cleanupPlanState{
		owners: []cleanupPlanItem{{
			kind:      cleanupKindOwnedAllocation,
			ownerPath: "value",
			source:    "1:1",
		}},
		moved: map[string]bool{},
	}
	state = planner.walkStmt(
		&frontend.DropStmt{Value: &frontend.IdentExpr{Name: "value"}},
		state,
	)
	planner.emitCleanupEdge("return", frontend.Position{}, state, 0, 0, "")
	if len(planner.actions) != 0 {
		t.Fatalf("explicitly dropped owner was scheduled again: %#v", planner.actions)
	}
}

func TestDeterministicCleanupPlanImportedTransferredOwnershipNotCleaned(t *testing.T) {
	prog := cleanupPlanWorldProgram(t, map[string]string{
		"lib/sink.tetra": `
module lib.sink

pub func sink(raw: consume ptr) -> Int:
    return 0
`,
		"app/main.tetra": `
module app.main
import lib.sink as s

func main() -> Int
uses alloc, mem:
    unsafe:
        let p: ptr = core.__alloc_bytes_internal(16)
        return s.sink(p)
`,
	})
	fn := cleanupFindFunction(t, prog, "app.main.main")
	for _, action := range fn.CleanupPlan {
		if action.Kind == cleanupKindOwnedAllocation && action.OwnerPath == "p" {
			t.Fatalf(
				"imported consume transfer must not be cleaned by caller: %#v",
				fn.CleanupPlan,
			)
		}
	}
}

func TestDeterministicCleanupPlanStableDigest(t *testing.T) {
	src := `
func main() -> Int
uses alloc, mem:
    unsafe:
        let left: ptr = core.__alloc_bytes_internal(16)
        let right: ptr = core.__alloc_bytes_internal(32)
        return 0
`
	left := cleanupPlanFunction(t, src)
	right := cleanupPlanFunction(t, src)
	if left.CleanupDigest == "" {
		t.Fatalf("cleanup digest is empty for non-empty plan: %#v", left.CleanupPlan)
	}
	if left.CleanupDigest != right.CleanupDigest {
		t.Fatalf(
			"cleanup digest changed across repeated compiles: %q vs %q",
			left.CleanupDigest,
			right.CleanupDigest,
		)
	}
	if !reflect.DeepEqual(left.CleanupPlan, right.CleanupPlan) {
		t.Fatalf(
			"cleanup plan changed across repeated compiles:\nleft=%#v\nright=%#v",
			left.CleanupPlan,
			right.CleanupPlan,
		)
	}
}

func TestDeterministicCleanupPlanDigestChangesWhenOrderChanges(t *testing.T) {
	left := []CleanupAction{
		{
			Kind:      cleanupKindDefer,
			OwnerPath: "defer:line 1:1",
			Source:    "return@line 3:5",
			Order:     0,
		},
		{
			Kind:      cleanupKindOwnedAllocation,
			OwnerPath: "p",
			Source:    "return@line 3:5",
			Order:     1,
		},
	}
	right := []CleanupAction{
		{
			Kind:      cleanupKindOwnedAllocation,
			OwnerPath: "p",
			Source:    "return@line 3:5",
			Order:     0,
		},
		{
			Kind:      cleanupKindDefer,
			OwnerPath: "defer:line 1:1",
			Source:    "return@line 3:5",
			Order:     1,
		},
	}
	leftDigest, err := CleanupPlanDigest(left)
	if err != nil {
		t.Fatalf("CleanupPlanDigest(left): %v", err)
	}
	rightDigest, err := CleanupPlanDigest(right)
	if err != nil {
		t.Fatalf("CleanupPlanDigest(right): %v", err)
	}
	if leftDigest == rightDigest {
		t.Fatalf("cleanup digest did not change when order changed: %s", leftDigest)
	}
}

func TestDeterministicCleanupPlanVerifierRejectsDuplicateCleanup(t *testing.T) {
	actions := []CleanupAction{
		{
			Kind:      cleanupKindOwnedAllocation,
			OwnerPath: "p",
			Source:    "return@line 3:5",
			Order:     0,
		},
		{
			Kind:      cleanupKindOwnedAllocation,
			OwnerPath: "p",
			Source:    "return@line 3:5",
			Order:     1,
		},
	}
	digest, err := CleanupPlanDigest(actions)
	if err != nil {
		t.Fatalf("CleanupPlanDigest: %v", err)
	}
	err = verifyCleanupPlan(
		Function{Name: "bad", CleanupPlan: actions, CleanupDigest: digest},
	)
	if err == nil {
		t.Fatalf("verifyCleanupPlan accepted duplicate cleanup actions")
	}
}

func TestDeterministicCleanupPlanVerifierRejectsDigestMismatch(t *testing.T) {
	actions := []CleanupAction{
		{
			Kind:      cleanupKindOwnedAllocation,
			OwnerPath: "p",
			Source:    "return@line 3:5",
			Order:     0,
		},
	}
	err := verifyCleanupPlan(
		Function{
			Name:          "bad",
			CleanupPlan:   actions,
			CleanupDigest: "cleanup:sha256:bad",
		},
	)
	if err == nil {
		t.Fatalf("verifyCleanupPlan accepted cleanup digest mismatch")
	}
}

func cleanupPlanProgram(t *testing.T, src string) *Program {
	t.Helper()
	ast, err := frontend.Parse([]byte(src))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	checked, err := semantics.Check(ast)
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	prog, err := FromCheckedProgram(checked)
	if err != nil {
		t.Fatalf("FromCheckedProgram: %v", err)
	}
	if err := VerifyProgram(prog); err != nil {
		t.Fatalf("VerifyProgram: %v\n%s", err, FormatText(prog))
	}
	return prog
}

func cleanupPlanCanonicalProgram(t *testing.T, src string) *Program {
	t.Helper()
	ast, err := frontend.Parse([]byte(src))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	file := &frontend.FileAST{
		Enums: ast.Enums, Structs: ast.Structs, Funcs: ast.Funcs,
	}
	checked, err := semantics.CheckWorldOpt(&module.World{
		Files:    []*frontend.FileAST{file},
		ByModule: map[string]*frontend.FileAST{"": file},
	}, semantics.CheckOptions{
		RequireMain: true, CanonicalAggregateReleaseV1: true,
	})
	if err != nil {
		t.Fatalf("CheckWorldOpt: %v", err)
	}
	prog, err := FromCheckedProgram(checked)
	if err != nil {
		t.Fatalf("FromCheckedProgram: %v", err)
	}
	if err := VerifyProgram(prog); err != nil {
		t.Fatalf("VerifyProgram: %v\n%s", err, FormatText(prog))
	}
	return prog
}

func cleanupPlanWorldProgram(t *testing.T, files map[string]string) *Program {
	t.Helper()
	world := &module.World{
		Files:    make([]*frontend.FileAST, 0, len(files)),
		ByModule: map[string]*frontend.FileAST{},
	}
	for path, src := range files {
		file, err := frontend.ParseFile([]byte(src), path)
		if err != nil {
			t.Fatalf("ParseFile %s: %v", path, err)
		}
		if world.EntryModule == "" || file.Module == "app.main" {
			world.EntryModule = file.Module
		}
		world.Files = append(world.Files, file)
		world.ByModule[file.Module] = file
	}
	checked, err := semantics.CheckWorldOpt(
		world,
		semantics.CheckOptions{RequireMain: true},
	)
	if err != nil {
		t.Fatalf("CheckWorld: %v", err)
	}
	prog, err := FromCheckedProgram(checked)
	if err != nil {
		t.Fatalf("FromCheckedProgram: %v", err)
	}
	if err := VerifyProgram(prog); err != nil {
		t.Fatalf("VerifyProgram: %v\n%s", err, FormatText(prog))
	}
	return prog
}

func cleanupPlanFunction(t *testing.T, src string) Function {
	t.Helper()
	return cleanupFindFunction(t, cleanupPlanProgram(t, src), "main")
}

func cleanupFindFunction(t *testing.T, prog *Program, name string) Function {
	t.Helper()
	for _, fn := range prog.Funcs {
		if fn.Name == name {
			return fn
		}
	}
	t.Fatalf("missing function %s in %s", name, FormatText(prog))
	return Function{}
}

func cleanupKindsOwners(actions []CleanupAction) []string {
	out := make([]string, 0, len(actions))
	for _, action := range actions {
		out = append(out, action.Kind+":"+action.OwnerPath)
	}
	return out
}

func hasSourceEdge(action CleanupAction, prefix string) bool {
	return len(action.Source) >= len(prefix) && action.Source[:len(prefix)] == prefix
}
