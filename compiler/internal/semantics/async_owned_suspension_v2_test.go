package semantics

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
)

func checkAsyncOwnedSourceV2(source string, canonical, explicit bool) error {
	file, err := frontend.ParseFile([]byte(source), "async-owned-v2.tetra")
	if err != nil {
		return err
	}
	_, err = CheckWorldOpt(&module.World{
		EntryModule: file.Module,
		Files:       []*frontend.FileAST{file},
		ByModule:    map[string]*frontend.FileAST{file.Module: file},
	}, CheckOptions{
		RequireMain:                 true,
		CanonicalAggregateReleaseV1: canonical,
		ExplicitMemoryRuntimeV2:     explicit,
	})
	return err
}

func TestAsyncOwnedSuspensionSourceBoundaryV2(t *testing.T) {
	prefix := `enum E:
    case failed
async func step() -> Int:
    return 0
`
	suffix := `func main() -> Int:
    return 0
`
	for _, test := range []struct {
		name, source string
	}{
		{"live_slice", `async func work() -> Int uses alloc, mem:
    let xs: []u8 = make_u8(64)
    let n: Int = await step()
    return xs.len - 64 + n
`},
		{"consumed_parameter", `async func work(xs: consume []u8) -> Int uses alloc, mem:
    let n: Int = await step()
    return xs.len + n
`},
		{"awaited_result", `async func make_async() -> []u8 uses alloc, mem:
    return make_u8(64)
async func work() -> Int uses alloc, mem:
    let xs: []u8 = await make_async()
    return xs.len - 64
`},
		{"transferred_argument", `async func sink(xs: consume []u8) -> Int uses alloc, mem:
    return xs.len - 64
async func work() -> Int uses alloc, mem:
    let xs: []u8 = make_u8(64)
    return await sink(xs)
`},
		{"failure", `async func fail() -> Int throws E:
    throw E.failed
async func work() -> Int throws E uses alloc, mem:
    let xs: []u8 = make_u8(64)
    let n: Int = try await fail()
    return xs.len - 64 + n
`},
		{"loop_1000", `async func work() -> Int uses alloc, mem:
    var i: Int = 0
    while i < 1000:
        let xs: []u8 = make_u8(64)
        let n: Int = await step()
        if xs.len + n != 64:
            return 1
        drop(xs)
        i = i + 1
    return 0
`},
		{"branch", `async func work(flag: Bool) -> Int:
    if flag:
        return await step()
    else:
        return 0
`},
		{"call_argument", `func add(value: Int) -> Int:
    return value + 1
async func work() -> Int:
    return add(await step())
`},
		{"borrowed_argument", `async func inspect(xs: borrow []u8) -> Int:
    return xs.len
async func work() -> Int uses alloc, mem:
    let xs: []u8 = make_u8(64)
    return await inspect(xs.borrow())
`},
		{"borrow_used_before_await", `async func work(xs: borrow []u8) -> Int:
    let before: Int = xs.len
    return before + await step()
`},
		{"static_string", `async func work() -> Int:
    let text: String = "static"
    let n: Int = await step()
    return text.len + n
`},
		{"scalar", `async func work() -> Int:
    return await step()
`},
	} {
		for _, lane := range []struct {
			name                string
			canonical, explicit bool
		}{
			{"default", false, false},
			{"auto_canonical", true, false},
			{"explicit_v2", true, true},
		} {
			t.Run(test.name+"/"+lane.name, func(t *testing.T) {
				err := checkAsyncOwnedSourceV2(
					prefix+test.source+suffix, lane.canonical, lane.explicit,
				)
				if !lane.explicit {
					if err != nil {
						t.Fatalf("unchanged lane check: %v", err)
					}
					return
				}
				if err == nil {
					t.Fatal("explicit v2 admitted async without native authority")
				}
				for _, proof := range []string{
					"ASYNCV2001", "explicit --memory-runtime-v2",
					"protected P68 continuation leaf", "authenticated WorkerLocal Task owner",
					"native suspension frame", "completion, failure and cancellation cleanup",
					"native terminal join", "final-image permit",
				} {
					if !strings.Contains(err.Error(), proof) {
						t.Fatalf("check=%v; missing proof diagnostic %q", err, proof)
					}
				}
			})
		}
	}
}

func TestAsyncOwnedSuspensionPreservesEarlierDiagnosticsV2(t *testing.T) {
	for _, test := range []struct {
		name, source, want string
	}{
		{"borrowed_parameter", `async func step() -> Int:
    return 0
async func work(xs: borrow []u8) -> Int:
    let view: []u8 = xs.borrow()
    let n: Int = await step()
    return view.len + n
func main() -> Int:
    return 0
`, "cannot be used after await suspension"},
		{"borrowed_parameter_try", `enum E:
    case failed
async func step() -> Int throws E:
    return 0
async func work(xs: borrow []u8) -> Int throws E:
    let view: []u8 = xs.borrow()
    let n: Int = try await step()
    return view.len + n
func main() -> Int:
    return 0
`, "cannot be used after await suspension"},
		{"borrow_of_frame_owner", `async func step() -> Int:
    return 0
async func work() -> Int uses alloc, mem:
    let xs: []u8 = make_u8(64)
    let view: []u8 = xs.borrow()
    let n: Int = await step()
    return view.len - 64 + n
func main() -> Int:
    return 0
`, "cannot be used after await suspension"},
		{"await_outside_async", `async func step() -> Int:
    return 0
func main() -> Int:
    return await step()
`, "await is only allowed in async functions"},
		{"bare_async_call", `async func step() -> Int:
    return 0
async func work() -> Int:
    return step()
func main() -> Int:
    return 0
`, "requires await"},
		{"task_spawn", `async func worker() -> Int:
    return 42
func main() -> Int uses runtime:
    let task: task.i32 = core.task_spawn_i32("worker")
    return core.task_join_i32(task)
`, "task_spawn_i32 target must be synchronous"},
		{"async_main", `async func main() -> Int:
    return 0
`, "main must not be async"},
	} {
		for _, explicit := range []bool{false, true} {
			lane := "default"
			if explicit {
				lane = "explicit_v2"
			}
			t.Run(test.name+"/"+lane, func(t *testing.T) {
				err := checkAsyncOwnedSourceV2(test.source, explicit, explicit)
				if err == nil || !strings.Contains(err.Error(), test.want) ||
					strings.Contains(err.Error(), "ASYNCV2001") {
					t.Fatalf("check=%v; want original diagnostic %q", err, test.want)
				}
			})
		}
	}
}

func TestAsyncOwnedSuspensionLeavesNonsuspendingSourceUnchangedV2(t *testing.T) {
	for _, source := range []string{
		`async func unused() -> Int:
    return 42
func main() -> Int:
    return 0
`,
		`func main() -> Int uses alloc, mem:
    let xs: []u8 = make_u8(64)
    return xs.len - 64
`,
	} {
		for _, explicit := range []bool{false, true} {
			if err := checkAsyncOwnedSourceV2(source, explicit, explicit); err != nil {
				t.Fatalf("nonsuspending source changed: %v", err)
			}
		}
	}
}

func TestAsyncOwnedSuspensionWalkRefusesNestedAndUnknownFormsV2(t *testing.T) {
	await := &frontend.AwaitExpr{At: frontend.Position{Line: 7, Col: 4}}
	body := []frontend.Stmt{&frontend.ReturnStmt{Value: await}}
	for _, test := range []struct {
		name string
		stmt frontend.Stmt
	}{
		{"assignment_target", &frontend.AssignStmt{Target: await}},
		{"compound_assignment", &frontend.AssignStmt{CompoundValue: await}},
		{"if_condition", &frontend.IfStmt{Cond: await}},
		{"if_else", &frontend.IfStmt{Else: body}},
		{"if_let_else", &frontend.IfLetStmt{Else: body}},
		{"while_condition", &frontend.WhileStmt{Cond: await}},
		{"while_body", &frontend.WhileStmt{Body: body}},
		{"range_end", &frontend.ForRangeStmt{End: await}},
		{"range_iterable", &frontend.ForRangeStmt{Iterable: await}},
		{"range_body", &frontend.ForRangeStmt{Body: body}},
		{"match_guard", &frontend.MatchStmt{
			Cases: []frontend.MatchCase{{Guard: await}},
		}},
		{"match_body", &frontend.MatchStmt{
			Cases: []frontend.MatchCase{{Body: body}},
		}},
		{"defer", &frontend.DeferStmt{Body: body}},
		{"unsafe", &frontend.UnsafeStmt{Body: body}},
		{"island_size", &frontend.IslandStmt{Size: await}},
		{"island_body", &frontend.IslandStmt{Body: body}},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := checkAsyncSuspensionStmtsV2("work", []frontend.Stmt{test.stmt})
			if err == nil || !strings.Contains(err.Error(), "ASYNCV2001") ||
				!strings.Contains(err.Error(), "line 7:4") {
				t.Fatalf("nested statement admitted or lost source position: %v", err)
			}
		})
	}
	for _, test := range []struct {
		name string
		expr frontend.Expr
	}{
		{"try", &frontend.TryExpr{X: await}},
		{"unary", &frontend.UnaryExpr{X: await}},
		{"binary_right", &frontend.BinaryExpr{Right: await}},
		{"call_argument", &frontend.CallExpr{Args: []frontend.Expr{await}}},
		{"struct_field", &frontend.StructLitExpr{
			Fields: []frontend.StructFieldInit{{Value: await}},
		}},
		{"field_base", &frontend.FieldAccessExpr{Base: await}},
		{"index_offset", &frontend.IndexExpr{Index: await}},
		{"match_value", &frontend.MatchExpr{Value: await}},
		{"match_arm", &frontend.MatchExpr{
			Cases: []frontend.MatchExprCase{{Value: await}},
		}},
		{"catch_call", &frontend.CatchExpr{Call: await}},
		{"catch_arm", &frontend.CatchExpr{
			Cases: []frontend.CatchExprCase{{Value: await}},
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := checkAsyncSuspensionExprV2("work", test.expr)
			if err == nil || !strings.Contains(err.Error(), "ASYNCV2001") {
				t.Fatalf("nested expression admitted: %v", err)
			}
		})
	}
	t.Run("unknown_statement", func(t *testing.T) {
		unknown := &struct{ frontend.Stmt }{}
		err := checkAsyncSuspensionStmtsV2("work", []frontend.Stmt{unknown})
		if err == nil || !strings.Contains(err.Error(), "ASYNCV2002") {
			t.Fatalf("unknown statement admitted: %v", err)
		}
	})
	t.Run("unknown_expression", func(t *testing.T) {
		unknown := &struct{ frontend.Expr }{}
		err := checkAsyncSuspensionExprV2("work", unknown)
		if err == nil || !strings.Contains(err.Error(), "ASYNCV2002") {
			t.Fatalf("unknown expression admitted: %v", err)
		}
	})
}
