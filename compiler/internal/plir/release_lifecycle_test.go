package plir

import (
	"reflect"
	"sort"
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/semantics"
)

const straightLineIslandLifecycleSource = `
func origin() -> island
uses alloc, islands, mem:
    unsafe:
        let value: island = core.island_new(16)
        return value

func relay(value: consume island) -> island:
    return value

func sink(value: consume island) -> Int:
    drop(value)
    return 0

func abandon(value: consume island) -> Int:
    return 0

func main() -> Int
uses alloc, islands, mem:
    let born: island = origin()
    let moved: island = relay(born)
    return sink(moved)
`

func TestStraightLineOwnedIslandLifecycleMaterializesEveryReleaseRole(t *testing.T) {
	prog := releaseLifecycleProgram(t, straightLineIslandLifecycleSource)

	origin := findPLIRFunction(t, prog, "origin")
	originBinding := releaseBindingForValue(t, origin, valueID(ValueLocal, "value"))
	requireReleaseRoleForBinding(t, origin, originBinding.ID, ReleaseUseProduce)
	requireReleaseRoleForBinding(t, origin, originBinding.ID, ReleaseUseTransfer)

	relay := findPLIRFunction(t, prog, "relay")
	relayBinding := releaseBindingForValue(t, relay, valueID(ValueParam, "value"))
	requireReleaseRoleForBinding(t, relay, relayBinding.ID, ReleaseUseTransfer)

	sink := findPLIRFunction(t, prog, "sink")
	sinkBinding := releaseBindingForValue(t, sink, valueID(ValueParam, "value"))
	requireReleaseRoleForBinding(t, sink, sinkBinding.ID, ReleaseUseDrop)

	mainFn := findPLIRFunction(t, prog, "main")
	born := releaseBindingForValue(t, mainFn, valueID(ValueLocal, "born"))
	moved := releaseBindingForValue(t, mainFn, valueID(ValueLocal, "moved"))
	requireReleaseRoleForBinding(t, mainFn, born.ID, ReleaseUseProduce)
	requireReleaseRoleForBinding(t, mainFn, born.ID, ReleaseUseConsume)
	requireReleaseRoleForBinding(t, mainFn, moved.ID, ReleaseUseProduce)
	requireReleaseRoleForBinding(t, mainFn, moved.ID, ReleaseUseConsume)

	for _, binding := range []ReleaseBindingV1{originBinding, born, moved} {
		if !strings.Contains(binding.BirthID, ":output:0") ||
			!strings.Contains(binding.ID, ":output:0") {
			t.Fatalf("call-result binding lacks operation/output identity: %#v", binding)
		}
	}
	if err := VerifyProgram(prog); err != nil {
		t.Fatalf("VerifyProgram: %v", err)
	}
}

func TestStraightLineOwnedIslandLifecycleAutomaticCleanupIsAuthenticatedLIFO(
	t *testing.T,
) {
	prog := releaseLifecycleProgram(t, `
func abandon(value: consume island) -> Int:
    return 0

func cleanup_two() -> Int
uses alloc, islands, mem:
    unsafe:
        let first: island = core.island_new(16)
        let second: island = core.island_new(32)
        return 0

func main() -> Int:
    return 0
`)

	abandon := findPLIRFunction(t, prog, "abandon")
	param := releaseBindingForValue(t, abandon, valueID(ValueParam, "value"))
	requireAuthenticatedCleanup(t, abandon, []string{param.ID})

	cleanup := findPLIRFunction(t, prog, "cleanup_two")
	first := releaseBindingForValue(t, cleanup, valueID(ValueLocal, "first"))
	second := releaseBindingForValue(t, cleanup, valueID(ValueLocal, "second"))
	requireAuthenticatedCleanup(t, cleanup, []string{second.ID, first.ID})
	if err := VerifyProgram(prog); err != nil {
		t.Fatalf("VerifyProgram: %v", err)
	}
}

func TestStraightLineOwnedIslandLifecycleDropRValueOwnsExactCallResult(t *testing.T) {
	prog := releaseLifecycleProgram(t, `
func origin() -> island
uses alloc, islands, mem:
    unsafe:
        let value: island = core.island_new(16)
        return value

func main() -> Int
uses alloc, islands, mem:
    drop(origin())
    return 0
`)
	mainFn := findPLIRFunction(t, prog, "main")
	if len(mainFn.ReleaseBindings) != 1 {
		t.Fatalf("rvalue bindings = %#v, want one", mainFn.ReleaseBindings)
	}
	binding := mainFn.ReleaseBindings[0]
	requireReleaseRoleForBinding(t, mainFn, binding.ID, ReleaseUseProduce)
	requireReleaseRoleForBinding(t, mainFn, binding.ID, ReleaseUseDrop)
	if len(authenticatedCleanupActions(mainFn)) != 0 {
		t.Fatalf("explicitly dropped rvalue received automatic cleanup: %#v", mainFn.CleanupPlan)
	}
	if err := VerifyProgram(prog); err != nil {
		t.Fatalf("VerifyProgram: %v", err)
	}
}

func TestStraightLineOwnedIslandLifecycleExcludesBorrowedAndRawValues(t *testing.T) {
	prog := releaseLifecycleProgram(t, `
func observe(value: borrow island) -> Int:
    return 0

func raw(value: consume ptr) -> Int:
    return 0

func main() -> Int:
    return 0
`)
	for _, name := range []string{"observe", "raw"} {
		fn := findPLIRFunction(t, prog, name)
		if len(fn.ReleaseBindings) != 0 || len(authenticatedCleanupActions(fn)) != 0 {
			t.Fatalf("%s received release lifecycle metadata: %#v", name, fn)
		}
	}
}

func TestStraightLineOwnedIslandLifecycleIsDeterministic(t *testing.T) {
	left := releaseLifecycleProgram(t, straightLineIslandLifecycleSource)
	right := releaseLifecycleProgram(t, straightLineIslandLifecycleSource)
	if !reflect.DeepEqual(releaseLifecycleProjection(left), releaseLifecycleProjection(right)) {
		t.Fatalf("release lifecycle changed across rebuilds\nleft=%#v\nright=%#v", left, right)
	}
}

func TestReleaseLifecycleMarksMatchCFGAsNonLinear(t *testing.T) {
	prog := releaseLifecycleProgram(t, `
enum Message:
    case region(island)

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let owner: island = core.island_new(16)
        let message: Message = Message.region(owner)
        match message:
        case Message.region(moved):
            drop(moved)
            return 0
    return 0
`)
	fn := findPLIRFunction(t, prog, "main")
	// The match materializes into arms and a join, so the lifecycle is not
	// straight-line by its CFG rather than by an opaque marker standing in for
	// one. An island released inside an arm is still not a shape any release
	// proof covers, so the function must carry no lifecycle metadata at all.
	if functionHasOperationKind(fn, OpControlFlowBoundary) {
		t.Fatalf("match CFG is still carried by a boundary marker: %#v", fn.Ops)
	}
	hasJoin := false
	for _, block := range fn.Blocks {
		hasJoin = hasJoin || block.Kind == "match_join"
	}
	if !hasJoin {
		t.Fatalf("match CFG has no materialized join: %#v", fn.Blocks)
	}
	if releaseLifecycleIsStraightLine(fn) {
		t.Fatalf("match was classified as straight-line lifecycle: %#v", fn)
	}
	if len(fn.ReleaseBindings) != 0 || len(authenticatedCleanupActions(fn)) != 0 {
		t.Fatalf("branching function exposed partial lifecycle metadata: %#v", fn)
	}
	for _, op := range fn.Ops {
		if len(op.ReleaseUses) != 0 {
			t.Fatalf("branching function exposed partial release uses: %#v", fn.Ops)
		}
	}
	if err := VerifyProgram(prog); err != nil {
		t.Fatalf("VerifyProgram must preserve branch cleanup edges: %v", err)
	}
}

func TestReleaseLifecycleRebindAutomaticallyCleansNewestLiveBirth(t *testing.T) {
	prog := releaseLifecycleProgram(t, `
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        var owner: island = core.island_new(16)
        let old: island = owner
        owner = core.island_new(32)
        drop(old)
        return 0
`)
	fn := findPLIRFunction(t, prog, "main")
	owners := releaseBindingsForValue(fn, valueID(ValueLocal, "owner"))
	if len(owners) != 2 {
		t.Fatalf("owner release versions = %#v, want two births", owners)
	}
	requireAuthenticatedCleanup(t, fn, []string{owners[1].ID})
	if err := VerifyProgram(prog); err != nil {
		t.Fatalf("VerifyProgram: %v", err)
	}
}

func TestReleaseLifecycleVersionsMutableOwnedResultRebind(t *testing.T) {
	prog := releaseLifecycleProgram(t, `
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        var owner: island = core.island_new(16)
        let old: island = owner
        owner = core.island_new(32)
        drop(owner)
        drop(old)
        return 0
`)
	fn := findPLIRFunction(t, prog, "main")
	owners := releaseBindingsForValue(fn, valueID(ValueLocal, "owner"))
	if len(owners) != 2 {
		t.Fatalf("owner release versions = %#v, want two births", owners)
	}
	old := releaseBindingForValue(t, fn, valueID(ValueLocal, "old"))
	requireReleaseRoleForBinding(t, fn, owners[0].ID, ReleaseUseProduce)
	requireReleaseRoleForBinding(t, fn, owners[0].ID, ReleaseUseTransfer)
	requireReleaseRoleForBinding(t, fn, old.ID, ReleaseUseProduce)
	requireReleaseRoleForBinding(t, fn, old.ID, ReleaseUseDrop)
	requireReleaseRoleForBinding(t, fn, owners[1].ID, ReleaseUseProduce)
	requireReleaseRoleForBinding(t, fn, owners[1].ID, ReleaseUseDrop)
	if actions := authenticatedCleanupActions(fn); len(actions) != 0 {
		t.Fatalf("fully terminated rebind received cleanup actions: %#v", actions)
	}
	if err := VerifyProgram(prog); err != nil {
		t.Fatalf("VerifyProgram: %v", err)
	}
}

func TestOwnedReturnTerminalReleaseUseFailsClosedWithoutLiveBinding(t *testing.T) {
	b := &builder{
		fn:                    semantics.CheckedFunc{Name: "owned_result"},
		releaseBindingByValue: map[string]string{},
		releaseBindingByID:    map[string]ReleaseBindingV1{},
	}
	if _, ok := b.terminalReleaseUseForValue(
		valueID(ValueLocal, "missing"),
		ReleaseUseTransfer,
		"release:expected",
	); ok {
		t.Fatal("missing owned result unexpectedly produced a terminal release use")
	}
	if b.releaseErr == nil || !strings.Contains(b.releaseErr.Error(), "without a live binding") {
		t.Fatalf("release error = %v, want fail-closed missing binding", b.releaseErr)
	}
}

func TestOwnedIslandDropFailsClosedAfterDescriptorBackedBindingIsTerminal(t *testing.T) {
	checked := checkedProgram(t, `
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let owner: island = core.island_new(16)
        drop(owner)
        return 0
`)
	var unsafe *frontend.UnsafeStmt
	for _, stmt := range checked.Funcs[0].Decl.Body {
		if candidate, ok := stmt.(*frontend.UnsafeStmt); ok {
			unsafe = candidate
			break
		}
	}
	if unsafe == nil || len(unsafe.Body) < 2 {
		t.Fatalf("checked fixture has no unsafe drop body: %#v", checked.Funcs[0].Decl.Body)
	}
	drop, ok := unsafe.Body[1].(*frontend.DropStmt)
	if !ok {
		t.Fatalf("checked fixture statement = %T, want drop", unsafe.Body[1])
	}
	unsafe.Body = append(
		unsafe.Body[:2],
		append([]frontend.Stmt{drop}, unsafe.Body[2:]...)...,
	)
	_, err := FromCheckedProgram(checked)
	if err == nil || !strings.Contains(err.Error(), "without a live binding") {
		t.Fatalf("FromCheckedProgram error = %v, want fail-closed owned drop", err)
	}
}

func TestVerifyProgramRejectsStraightLineReleaseLifecycleTampering(t *testing.T) {
	t.Run("duplicate terminal", func(t *testing.T) {
		prog := releaseLifecycleProgram(t, straightLineIslandLifecycleSource)
		fn := findPLIRFunctionIndex(t, prog, "sink")
		drop := firstReleaseUse(t, prog.Funcs[fn], ReleaseUseDrop)
		prog.Funcs[fn].Ops = append(prog.Funcs[fn].Ops, Operation{
			ID:     "tampered.drop",
			Kind:   OpRelease,
			Block:  "entry",
			Inputs: []string{"value"},
			ReleaseUses: []ReleaseUseV1{{
				Role:         ReleaseUseDrop,
				BindingID:    drop.BindingID,
				DescriptorID: drop.DescriptorID,
				GuardIDs:     append([]string(nil), drop.GuardIDs...),
			}},
		})
		err := VerifyProgram(prog)
		if err == nil || !strings.Contains(err.Error(), "after terminal") {
			t.Fatalf("VerifyProgram error = %v, want terminal reuse rejection", err)
		}
	})

	t.Run("missing terminal", func(t *testing.T) {
		prog := releaseLifecycleProgram(t, straightLineIslandLifecycleSource)
		fn := findPLIRFunctionIndex(t, prog, "sink")
		for index := range prog.Funcs[fn].Ops {
			prog.Funcs[fn].Ops[index].ReleaseUses = nil
		}
		err := VerifyProgram(prog)
		if err == nil || !strings.Contains(err.Error(), "missing terminal") {
			t.Fatalf("VerifyProgram error = %v, want missing terminal rejection", err)
		}
	})

	t.Run("missing produce", func(t *testing.T) {
		prog := releaseLifecycleProgram(t, straightLineIslandLifecycleSource)
		fn := findPLIRFunctionIndex(t, prog, "origin")
		for index := range prog.Funcs[fn].Ops {
			uses := prog.Funcs[fn].Ops[index].ReleaseUses[:0]
			for _, use := range prog.Funcs[fn].Ops[index].ReleaseUses {
				if use.Role != ReleaseUseProduce {
					uses = append(uses, use)
				}
			}
			prog.Funcs[fn].Ops[index].ReleaseUses = uses
		}
		err := VerifyProgram(prog)
		if err == nil || !strings.Contains(err.Error(), "missing produce") {
			t.Fatalf("VerifyProgram error = %v, want missing produce rejection", err)
		}
	})

	t.Run("produce relocated away from exact birth", func(t *testing.T) {
		prog := releaseLifecycleProgram(t, straightLineIslandLifecycleSource)
		fn := findPLIRFunctionIndex(t, prog, "origin")
		binding := prog.Funcs[fn].ReleaseBindings[0]
		produce := firstReleaseUse(t, prog.Funcs[fn], ReleaseUseProduce)
		birthIndex := -1
		for index := range prog.Funcs[fn].Ops {
			uses := prog.Funcs[fn].Ops[index].ReleaseUses[:0]
			for _, use := range prog.Funcs[fn].Ops[index].ReleaseUses {
				if use.Role != ReleaseUseProduce {
					uses = append(uses, use)
				} else {
					birthIndex = index
				}
			}
			prog.Funcs[fn].Ops[index].ReleaseUses = uses
		}
		if birthIndex < 0 {
			t.Fatal("origin has no produce operation")
		}
		tampered := Operation{
			ID:      "tampered.birth",
			Kind:    OpAssign,
			Block:   "entry",
			Inputs:  []string{"value"},
			Outputs: []string{binding.ValueID},
			ReleaseUses: []ReleaseUseV1{{
				Role:         ReleaseUseProduce,
				BindingID:    produce.BindingID,
				DescriptorID: produce.DescriptorID,
				GuardIDs:     append([]string(nil), produce.GuardIDs...),
			}},
		}
		ops := prog.Funcs[fn].Ops
		prog.Funcs[fn].Ops = append(
			ops[:birthIndex+1],
			append([]Operation{tampered}, ops[birthIndex+1:]...)...,
		)
		err := VerifyProgram(prog)
		if err == nil || !strings.Contains(err.Error(), "birth") {
			t.Fatalf("VerifyProgram error = %v, want exact birth rejection", err)
		}
	})
}

func releaseLifecycleProgram(t *testing.T, source string) *Program {
	t.Helper()
	prog, err := FromCheckedProgram(checkedProgram(t, source))
	if err != nil {
		t.Fatalf("FromCheckedProgram: %v", err)
	}
	return prog
}

func releaseBindingForValue(
	t *testing.T,
	fn Function,
	valueID string,
) ReleaseBindingV1 {
	t.Helper()
	for _, binding := range fn.ReleaseBindings {
		if binding.ValueID == valueID {
			return binding
		}
	}
	t.Fatalf("%s has no release binding for %q: %#v", fn.Name, valueID, fn.ReleaseBindings)
	return ReleaseBindingV1{}
}

func releaseBindingsForValue(fn Function, valueID string) []ReleaseBindingV1 {
	var out []ReleaseBindingV1
	for _, binding := range fn.ReleaseBindings {
		if binding.ValueID == valueID {
			out = append(out, binding)
		}
	}
	return out
}

func requireReleaseRoleForBinding(
	t *testing.T,
	fn Function,
	bindingID string,
	role ReleaseUseRole,
) {
	t.Helper()
	for _, op := range fn.Ops {
		for _, use := range op.ReleaseUses {
			if use.BindingID == bindingID && use.Role == role {
				return
			}
		}
	}
	t.Fatalf("%s binding %q has no %s use: %#v", fn.Name, bindingID, role, fn.Ops)
}

func requireAuthenticatedCleanup(t *testing.T, fn Function, bindingIDs []string) {
	t.Helper()
	actions := authenticatedCleanupActions(fn)
	got := make([]string, 0, len(actions))
	for _, action := range actions {
		got = append(got, action.ReleaseBindingID)
		if action.ReleaseDescriptorID == "" {
			t.Fatalf("unauthenticated cleanup action: %#v", action)
		}
	}
	if !reflect.DeepEqual(got, bindingIDs) {
		t.Fatalf("%s cleanup bindings = %v, want %v; actions=%#v", fn.Name, got, bindingIDs, actions)
	}
}

func authenticatedCleanupActions(fn Function) []CleanupAction {
	var out []CleanupAction
	for _, action := range fn.CleanupPlan {
		if action.ReleaseBindingID != "" {
			out = append(out, action)
		}
	}
	return out
}

func firstReleaseUse(t *testing.T, fn Function, role ReleaseUseRole) ReleaseUseV1 {
	t.Helper()
	for _, op := range fn.Ops {
		for _, use := range op.ReleaseUses {
			if use.Role == role {
				return use
			}
		}
	}
	t.Fatalf("%s has no %s release use", fn.Name, role)
	return ReleaseUseV1{}
}

func findPLIRFunctionIndex(t *testing.T, prog *Program, name string) int {
	t.Helper()
	for index := range prog.Funcs {
		if prog.Funcs[index].Name == name {
			return index
		}
	}
	t.Fatalf("missing PLIR function %q", name)
	return -1
}

func functionHasOperationKind(fn Function, kind OperationKind) bool {
	for _, op := range fn.Ops {
		if op.Kind == kind {
			return true
		}
	}
	return false
}

type releaseLifecycleProjectionRow struct {
	name     string
	bindings []ReleaseBindingV1
	uses     []ReleaseUseV1
	cleanup  []CleanupAction
}

func releaseLifecycleProjection(prog *Program) []releaseLifecycleProjectionRow {
	rows := make([]releaseLifecycleProjectionRow, 0, len(prog.Funcs))
	for _, fn := range prog.Funcs {
		row := releaseLifecycleProjectionRow{
			name:     fn.Name,
			bindings: append([]ReleaseBindingV1(nil), fn.ReleaseBindings...),
			cleanup:  append([]CleanupAction(nil), fn.CleanupPlan...),
		}
		for _, op := range fn.Ops {
			row.uses = append(row.uses, op.ReleaseUses...)
		}
		rows = append(rows, row)
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].name < rows[j].name })
	return rows
}
