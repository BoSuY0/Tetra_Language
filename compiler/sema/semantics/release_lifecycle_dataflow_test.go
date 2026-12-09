package semantics

import (
	"strings"
	"testing"
	"tetra_language/compiler/frontend/syntax"
)

// Ownership leaks are diagnosed by PLIR. The semantic gate only excludes
// control flow whose ownership edges are not materialized there.
func TestReleaseLifecycleDataflowV1(t *testing.T) {
	for _, test := range []struct {
		name, body, want string
	}{
		{"conditional_inout_field_writeback", `
struct Box:
    bytes: []u8
func install(box: inout Box, bytes: []u8) -> Int:
    box.bytes = bytes
    return 0
func main() -> Int
uses alloc, mem:
    var box: Box = Box(bytes: core.make_u8(4))
    let replacement: []u8 = core.make_u8(8)
    if replacement.len == 8:
        let status: Int = install(box, replacement)
    return box.bytes.len
`, "quarantined"},
		{"fresh_external_leaf_writeback", `
struct Box:
    bytes: []u8
func install(box: inout Box) -> Int
uses alloc, mem:
    box.bytes = core.make_u8(8)
    return 0
func main() -> Int:
    return 0
`, "owned slice inout assignment to 'box.bytes' is unsupported until " +
			"inout token sidecars and overwrite cleanup are available"},
		{"fresh_nested_external_writeback", `
struct Box:
    bytes: []u8
struct State:
    box: Box
func install(state: inout State) -> Int
uses alloc, mem:
    state.box = Box(bytes: core.make_u8(8))
    return 0
func main() -> Int:
    return 0
`, "quarantined"},
		{"aggregate_leaf_double_release_v2", `
struct Box:
    bytes: []u8
func main() -> Int
uses alloc, mem:
    let box: Box = Box(bytes: core.make_u8(8))
    drop(box.bytes)
    drop(box.bytes)
    return 0
`, "owned allocation 'box.bytes' is released twice"},
		{"aggregate_leaf_use_after_release_v2", `
struct Box:
    bytes: []u8
func main() -> Int
uses alloc, mem:
    let box: Box = Box(bytes: core.make_u8(8))
    drop(box.bytes)
    return box.bytes.len
`, "owned allocation 'box.bytes' is used after release"},
		{"inout_field_parameter_alias_v2", `
struct Box:
    bytes: []u8
func install(box: inout Box, bytes: []u8) -> Int:
    box.bytes = bytes
    return 0
func main() -> Int:
    return 0
`, "accepted"},
		{"inout_field_parameter_alias_default_lane", `
struct Box:
    bytes: []u8
func install(box: inout Box, bytes: []u8) -> Int:
    box.bytes = bytes
    return 0
func main() -> Int:
    return 0
`, "quarantined"},
		{"guarded_aggregate_result", `
struct Box:
    bytes: []u8
func maybe(box: Box) -> Box?:
    return box
func main() -> Int:
    return 0
`, "quarantined"},
		{"nested_leaf_v2", `
struct Inner:
    bytes: []u8
struct Outer:
    inner: Inner
func main() -> Int
uses alloc, mem:
    var box: Outer = Outer(inner: Inner(bytes: core.make_u8(8)))
    if box.inner.bytes.len == 8:
        drop(box.inner.bytes)
    else:
        drop(box.inner.bytes)
    return 0
`, "accepted"},
		{"nested_leaf_default_lane", `
struct Inner:
    bytes: []u8
struct Outer:
    inner: Inner
func main() -> Int
uses alloc, mem:
    var box: Outer = Outer(inner: Inner(bytes: core.make_u8(8)))
    if box.inner.bytes.len == 8:
        drop(box.inner.bytes)
    else:
        drop(box.inner.bytes)
    return 0
`, "quarantined"},
		{"aggregate_move_v2", `
struct Box:
    bytes: []u8
func main() -> Int
uses alloc, mem:
    var box: Box = Box(bytes: core.make_u8(8))
    var moved: Box = box
    drop(moved)
    return 0
`, "accepted"},
		{"aggregate_move_default_lane", `
struct Box:
    bytes: []u8
func main() -> Int
uses alloc, mem:
    var box: Box = Box(bytes: core.make_u8(8))
    var moved: Box = box
    drop(moved)
    return 0
`, "quarantined"},
		{"entry_owner", `
func retire(a: consume []u8, flag: Bool) -> Int
uses mem:
    if flag:
        drop(a)
        return 0
    return a[0]

func main() -> Int
uses alloc, mem:
    var a: []u8 = core.make_u8(4)
    var b: []u8 = core.make_u8(4)
    b[0] = 7
    return retire(a, true) + retire(b, false) - 7
`, "accepted"},
		{"temporary_owned_iterable", `
    for value in make_i32(0 - 1):
        flag = false
    return 0
`, "accepted"},
		{"transfer_or_cleanup", `
func choose(flag: Bool) -> []u8
uses alloc, mem:
    var a: []u8 = core.make_u8(4)
    a[0] = 7
    if flag:
        return a
    return core.make_u8(8)

func main() -> Int
uses alloc, mem:
    var a: []u8 = choose(true)
    var b: []u8 = choose(false)
    var total: Int = a[0] + b.len
    drop(a)
    drop(b)
    return total - 15
`, "accepted"},
		{"both_scopes_cleanup", `
    var n: Int = 0
    while n < 4:
        if n % 2 == 0:
            var a: []u8 = core.make_u8(4)
            a[0] = 7
        else:
            var b: []u8 = core.make_u8(8)
            b[0] = 3
        n = n + 1
    return n - 4
`, "accepted"},
		{"double_release_v2", `
    var a: []u8 = core.make_u8(4)
    if flag:
        drop(a)
    else:
        drop(a)
    drop(a)
    return 0
`, "owned allocation 'a' is released twice"},
		{"use_after_release_v2", `
    var a: []u8 = core.make_u8(4)
    if flag:
        drop(a)
    else:
        drop(a)
    return a[0]
`, "owned allocation 'a' is used after release"},
		// The default lane keeps its consumed-value wording; only the
		// canonical lane names a released owned allocation.
		{"double_release_default_lane", `
    var a: []u8 = core.make_u8(4)
    if flag:
        drop(a)
    else:
        drop(a)
    drop(a)
    return 0
`, "cannot use consumed value 'a'"},
		{"use_after_release_default_lane", `
    var a: []u8 = core.make_u8(4)
    if flag:
        drop(a)
    else:
        drop(a)
    return a[0]
`, "cannot use consumed value 'a'"},
		// The canonical lane retires an overwritten local aggregate field
		// claim and iterates an owned rvalue; the default lane keeps both
		// shapes quarantined or refused (owned_slice_release_test.go).
		{"field_overwrite_old_owner_read_v2", `
struct Box:
    bytes: []u8
func main() -> Int
uses alloc, mem:
    let initial: []u8 = core.make_u8(1)
    var box: Box = Box(bytes: initial)
    let replacement: []u8 = core.make_u8(2)
    box.bytes = replacement
    return initial.len + replacement.len + box.bytes.len - 5
`, "owned allocation 'initial' is used after release"},
		{"field_overwrite_moved_source_read_v2", `
struct Box:
    bytes: []u8
func main() -> Int
uses alloc, mem:
    let initial: []u8 = core.make_u8(1)
    var box: Box = Box(bytes: initial.borrow())
    let replacement: []u8 = core.make_u8(2)
    box.bytes = replacement
    return initial.len + replacement.len + box.bytes.len - 5
`, "cannot use consumed value 'replacement'"},
		// Restored from the deleted escape and call-result proofs (R6): the
		// default lane still asks those proofs, which refuse both shapes.
		{"escape_refused_producer_default_lane", `
struct Box:
    bytes: []u8
func make_box() -> Box
uses alloc, mem:
    var raw: []u8 = core.make_u8(2)
    raw[0] = 42
    let box: Box = Box(bytes: raw)
    return box
func main() -> Int:
    return 0
`, "quarantined"},
		{"escape_refused_producer_v2", `
struct Box:
    bytes: []u8
func make_box() -> Box
uses alloc, mem:
    var raw: []u8 = core.make_u8(2)
    raw[0] = 42
    let box: Box = Box(bytes: raw)
    return box
func main() -> Int:
    return 0
`, "accepted"},
		{"call_result_unproven_consuming_call_default_lane", `
struct Box:
    words: []i32
    count: Int
func produce() -> Box
uses alloc, mem:
    var words: []i32 = core.make_i32(4)
    words[0] = 7
    return Box(words: words, count: 1)
func widen(box: consume Box) -> Int:
    if box.count > 0:
        return box.count
    return 0
func step() -> Int
uses alloc, mem:
    let box: Box = produce()
    return widen(box)
func main() -> Int:
    return 0
`, "quarantined"},
		{"call_result_unproven_consuming_call_v2", `
struct Box:
    words: []i32
    count: Int
func produce() -> Box
uses alloc, mem:
    var words: []i32 = core.make_i32(4)
    words[0] = 7
    return Box(words: words, count: 1)
func widen(box: consume Box) -> Int:
    if box.count > 0:
        return box.count
    return 0
func step() -> Int
uses alloc, mem:
    let box: Box = produce()
    return widen(box)
func main() -> Int:
    return 0
`, "accepted"},
		{"owned_iterable_rvalue_v2", `
    for value in core.make_u8(1):
        let observed: u8 = value
    return 0
`, "accepted"},
		{"owned_iterable_rvalue_default_lane", `
    for value in core.make_u8(1):
        let observed: u8 = value
    return 0
`, "owned allocation slice rvalue requires an ownership target"},
		{"one_arm_leaks", `
    var a: []u8 = core.make_u8(4)
    if flag:
        drop(a)
    return 0
`, "accepted"},
		{"return_before_drop", `
    var a: []u8 = core.make_u8(4)
    while flag:
        return 0
    drop(a)
    return 0
`, "accepted"},
		{"break_cleanup", `
    while flag:
        var a: []u8 = core.make_u8(4)
        if flag:
            break
        drop(a)
    return 0
`, "accepted"},
		{"continue_cleanup", `
    while flag:
        var a: []u8 = core.make_u8(4)
        flag = false
        if flag == false:
            continue
        drop(a)
    return 0
`, "accepted"},
		{"match_leak", `
    var a: []u8 = core.make_u8(4)
    match 1:
        case 1:
            drop(a)
        case _:
            var n: Int = 1
    return 0
`, "accepted"},
		{"match_break", `
    while flag:
        var a: []u8 = core.make_u8(4)
        match 1:
            case 1:
                break
            case _:
                drop(a)
        flag = false
    return 0
`, "accepted"},
		{"overwrite_loop", `
    var a: []u8 = core.make_u8(4)
    var n: Int = 0
    while n < 4:
        a = core.make_u8(8)
        a[0] = n
        n = n + 1
    drop(a)
    return n - 4
`, "accepted"},
		{"loop_cleanup", `
    var n: Int = 0
    var total: Int = 0
    while n < 4:
        var a: []u16 = core.make_u16(4)
        a[0] = 3
        total = total + a[0]
        n = n + 1
    return total - 12
`, "accepted"},
		{"arm_cleanup", `
    var total: Int = 0
    if flag:
        var a: []i32 = core.make_i32(4)
        a[0] = 7
        total = a[0]
    return total - 7
`, "accepted"},
		{"mixed_cleanup", `
    var a: []u8 = core.make_u8(4)
    var b: []u8 = core.make_u8(4)
    if flag:
        a[0] = 3
    drop(a)
    return 0
`, "accepted"},
		{"short_circuit_reads", `
    var a: []u8 = core.make_u8(4)
    a[0] = 7
    if flag && a[0] == 7:
        flag = false
    while flag || a[0] != 7:
        return 1
    drop(a)
    return 0
`, "accepted"},
		{"iterated_break", `
    var a: []u8 = core.make_u8(4)
    for v in a:
        break
    drop(a)
    return 0
`, "accepted"},
		{"iterated_return", `
    var a: []u8 = core.make_u8(4)
    for v in a:
        return 0
    drop(a)
    return 0
`, "accepted"},
		{"unused_loop_cleanup", `
    while flag:
        var a: []u8 = core.make_u8(4)
        flag = false
    return 0
`, "accepted"},
		{"indirect_call", `
func identity(flag: Bool) -> Bool:
    return flag

func main() -> Int
uses alloc, mem:
    var a: []u8 = core.make_u8(4)
    let callback: fn(Bool) -> Bool = identity
    if callback(true):
        drop(a)
    else:
        drop(a)
    return 0
`, "quarantined"},
		{"try_unwind", `
enum Failure:
    case failed

func risky() -> Int throws Failure:
    throw Failure.failed

func run() -> Int throws Failure
uses alloc, mem:
    var a: []u8 = core.make_u8(4)
    if a.len == 0:
        return 0
    let n: Int = try risky()
    drop(a)
    return n

func main() -> Int:
    return 0
`, "quarantined"},
		{"two_births_in_match", `
    var a: []u8 = match 1:
        case 1:
            core.make_u8(4)
        case _:
            core.make_u8(8)
    return 0
`, "quarantined"},
	} {
		t.Run(test.name, func(t *testing.T) {
			source := "func main() -> Int\nuses alloc, mem:\n" +
				"    var flag: Bool = true\n" + test.body
			if strings.HasPrefix(strings.TrimSpace(test.body), "func ") ||
				strings.HasPrefix(strings.TrimSpace(test.body), "struct ") ||
				strings.HasPrefix(strings.TrimSpace(test.body), "enum ") {
				source = test.body
			}
			program, err := frontend.Parse([]byte(source))
			if err != nil {
				t.Fatal(err)
			}
			checked, err := checkReleaseDataflowLaneV1(
				program, strings.HasSuffix(test.name, "_v2"),
			)
			if test.want != "accepted" && test.want != "quarantined" {
				if err == nil || !strings.Contains(err.Error(), test.want) {
					t.Fatalf("Check = %v, want %q", err, test.want)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			quarantined := false
			for _, sig := range checked.FuncSigs {
				quarantined = quarantined ||
					sig.ReleaseLifecycleUnsupported == ReleaseLifecycleUnsupportedControlFlowV1 ||
					sig.ReleaseLifecycleUnsupported == ReleaseLifecycleUnsupportedAggregateTransferV1
			}
			if quarantined != (test.want == "quarantined") {
				t.Fatalf("quarantined = %v, want %s", quarantined, test.want)
			}
		})
	}
}

func TestCalledSumReturnUsesReleaseDataflowV1(t *testing.T) {
	program, err := frontend.Parse([]byte(`func maybe(flag: Bool) -> []u8? uses alloc, mem:
    if flag:
        return make_u8(2)
    return none
func main() -> Int uses alloc, mem:
    let x: []u8? = maybe(true)
    if let y = x:
        return y.len - 2
    return 1
`))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	checked, err := checkReleaseDataflowLaneV1(program, true)
	if err != nil {
		t.Fatalf("CheckWorldOpt: %v", err)
	}
	for _, name := range []string{"maybe", "main"} {
		sig := checked.FuncSigs[name]
		if sig.ReleaseLifecycleUnsupported != "" {
			t.Errorf("%s release quarantine = %q", name, sig.ReleaseLifecycleUnsupported)
		}
	}
	for _, fn := range checked.Funcs {
		if fn.Name == "main" {
			if !CheckedFunctionCanUseReleaseDataflowV1(fn, checked.FuncSigs, checked.Types) {
				t.Error("main release dataflow boundary refused")
			}
			if functionNeedsAggregateDataflowQuarantineV1(
				fn.Decl,
				checked.FuncSigs,
				checked.Types,
				fn.Module,
				fn.Imports,
				true,
			) {
				t.Error("main aggregate dataflow quarantine remained")
			}
		}
	}
	if checked.FuncSigs["maybe"].ReturnReleaseDescriptor == nil {
		t.Error("maybe return release descriptor is absent")
	}
}

// These reference classifiers are test-only. They preserve the earlier AST
// closedness regression tables while production uses the PLIR dataflow proof.
func blockLocalExprIsInertV1(expr frontend.Expr) bool {
	switch value := expr.(type) {
	case nil:
		return true
	case *frontend.CatchExpr:
		// The one construct that may contain a call instead of being refused
		// for holding one. `e.ErrorType` is the callee's declared `throws`
		// type and the arms are exhaustive over exactly that type, so the
		// callee's throw is handled here and control reaches the statement
		// below on both paths.
		//
		// Everything around the call is judged normally, because the catch
		// does not cover it. The arguments are evaluated before the callee
		// runs, and an arm value is evaluated after it, in this frame -- a
		// `try`, or a second throwing call, written in either place would
		// still unwind past the release. Both reach the default arm below.
		//
		// Exhaustiveness is not re-tested here because it cannot fail: the
		// checker refuses a catch that is not exhaustive. The scan reaches
		// this statement through rejoiningControlFlowBarrierV1, which does
		// test it, and the PLIR builder draws a fall-through edge to the join
		// when it disagrees -- so a catch this walker were wrong about would
		// still be refused on the other side.
		call, isCall := value.Call.(*frontend.CallExpr)
		if !isCall {
			return false
		}
		for _, arg := range call.Args {
			if !blockLocalExprIsInertV1(arg) {
				return false
			}
		}
		for index := range value.Cases {
			catchCase := &value.Cases[index]
			if !blockLocalExprIsInertV1(catchCase.Guard) ||
				!blockLocalExprIsInertV1(catchCase.Value) {
				return false
			}
		}
		return true
	case *frontend.MatchExpr:
		// A match expression transfers control, but it always comes back: its
		// arms are expressions, so none of them can return, throw, break or
		// continue on its own. What can still unwind past a release is a call
		// written inside one, which is why every part is put to the same
		// question rather than the construct being waved through.
		if !blockLocalExprIsInertV1(value.Value) {
			return false
		}
		for index := range value.Cases {
			matchCase := &value.Cases[index]
			if !blockLocalExprIsInertV1(matchCase.Guard) ||
				!blockLocalExprIsInertV1(matchCase.Value) {
				return false
			}
		}
		return true
	case *frontend.IdentExpr, *frontend.NumberExpr, *frontend.StringLitExpr,
		*frontend.BoolLitExpr, *frontend.NoneLitExpr:
		return true
	case *frontend.BinaryExpr:
		return blockLocalExprIsInertV1(value.Left) &&
			blockLocalExprIsInertV1(value.Right)
	case *frontend.UnaryExpr:
		return blockLocalExprIsInertV1(value.X)
	case *frontend.IndexExpr:
		return blockLocalExprIsInertV1(value.Base) &&
			blockLocalExprIsInertV1(value.Index)
	case *frontend.FieldAccessExpr:
		return blockLocalExprIsInertV1(value.Base)
	case *frontend.StructLitExpr:
		for _, field := range value.Fields {
			if !blockLocalExprIsInertV1(field.Value) {
				return false
			}
		}
		return true
	default:
		return false
	}
}

type blockLocalReleaseScanV1 struct {
	types    map[string]*TypeInfo
	module   string
	imports  map[string]string
	declared map[string]bool
	owners   int
}

func blockLocalStmtIsInertV1(stmt frontend.Stmt, births map[string]int) bool {
	switch value := stmt.(type) {
	case *frontend.LetStmt:
		if _, isOwner := births[value.Name]; isOwner {
			return true
		}
		return blockLocalExprIsInertV1(value.Value)
	case *frontend.AssignStmt:
		return blockLocalExprIsInertV1(value.Target) &&
			blockLocalExprIsInertV1(value.Value) &&
			blockLocalExprIsInertV1(value.CompoundValue)
	case *frontend.PrintStmt:
		return blockLocalExprIsInertV1(value.Value)
	case *frontend.DropStmt:
		return blockLocalExprIsInertV1(value.Value)
	default:
		return false
	}
}

func blockLocalStmtMentionsNameV1(stmt frontend.Stmt, name string) bool {
	switch value := stmt.(type) {
	case *frontend.IfStmt:
		return loopLocalExprMentionsNameV1(value.Cond, name) ||
			blockLocalStmtsMentionNameV1(value.Then, name) ||
			blockLocalStmtsMentionNameV1(value.Else, name)
	case *frontend.IfLetStmt:
		// A payload that reuses the name shadows it inside the arms, so a read
		// there names a different value. Reporting it anyway only ever refuses
		// more, which is the safe direction for a mention question.
		return loopLocalExprMentionsNameV1(value.Value, name) ||
			blockLocalStmtsMentionNameV1(value.Then, name) ||
			blockLocalStmtsMentionNameV1(value.Else, name)
	case *frontend.MatchStmt:
		if loopLocalExprMentionsNameV1(value.Value, name) {
			return true
		}
		for index := range value.Cases {
			matchCase := &value.Cases[index]
			if loopLocalExprMentionsNameV1(matchCase.Guard, name) ||
				blockLocalStmtsMentionNameV1(matchCase.Body, name) {
				return true
			}
		}
		return false
	case *frontend.WhileStmt:
		return loopLocalExprMentionsNameV1(value.Cond, name) ||
			blockLocalStmtsMentionNameV1(value.Body, name)
	case *frontend.ForRangeStmt:
		// The loop variable shadows the name inside the body when the two
		// coincide, so a read there names a different value. Reporting it as a
		// mention anyway only ever refuses more, which is the safe direction.
		return loopLocalExprMentionsNameV1(value.Start, name) ||
			loopLocalExprMentionsNameV1(value.End, name) ||
			loopLocalExprMentionsNameV1(value.Iterable, name) ||
			blockLocalStmtsMentionNameV1(value.Body, name)
	case *frontend.BreakStmt, *frontend.ContinueStmt:
		return false
	default:
		return loopLocalStmtMentionsNameV1(stmt, name)
	}
}

func blockLocalStmtsMentionNameV1(stmts []frontend.Stmt, name string) bool {
	for _, stmt := range stmts {
		if blockLocalStmtMentionsNameV1(stmt, name) {
			return true
		}
	}
	return false
}

func (s *blockLocalReleaseScanV1) classifyLocal(
	ref frontend.TypeRef,
) (bool, bool) {
	name, err := resolveTypeName(&ref, s.module, s.imports)
	if err != nil || name == "" {
		return false, false
	}
	if ownedAllocationSliceType(name) {
		return true, true
	}
	if semanticTypeNeedsReleaseLifecycleV1(name, s.types) {
		return false, false
	}
	return false, true
}

func ifLetPayloadIsInertV1(stmt *frontend.IfLetStmt) bool {
	if stmt == nil {
		return false
	}
	if stmt.Name == "" {
		return true
	}
	return !stmtsDropNameV1(stmt.Then, stmt.Name) &&
		!stmtsDropNameV1(stmt.Else, stmt.Name)
}

func matchArmsAreProvableV1(stmt *frontend.MatchStmt) bool {
	if stmt == nil || releaseQuarantineExprContainsControlFlow(stmt.Value) {
		return false
	}
	for index := range stmt.Cases {
		matchCase := &stmt.Cases[index]
		if releaseQuarantineExprContainsControlFlow(matchCase.Guard) {
			return false
		}
		names, ok := matchCasePayloadNamesV1(matchCase)
		if !ok {
			return false
		}
		for _, name := range names {
			if stmtsDropNameV1(matchCase.Body, name) {
				return false
			}
		}
	}
	return true
}

func matchCasePayloadNamesV1(matchCase *frontend.MatchCase) ([]string, bool) {
	switch pattern := matchCase.Pattern.(type) {
	case nil:
		// A default arm binds nothing.
		return nil, true
	case *frontend.EnumCasePatternExpr:
		return pattern.Bindings, true
	case *frontend.SomePatternExpr:
		return []string{pattern.Name}, true
	case *frontend.NoneLitExpr, *frontend.IdentExpr, *frontend.NumberExpr,
		*frontend.StringLitExpr, *frontend.BoolLitExpr,
		*frontend.FieldAccessExpr:
		return nil, true
	default:
		return nil, false
	}
}

func (s *blockLocalReleaseScanV1) rejoiningControlFlowBarrierV1(
	stmt frontend.Stmt,
) bool {
	if !releaseQuarantineStmtControlFlowRejoinsV1(
		stmt,
		s.types,
		s.module,
		s.imports,
	) {
		return false
	}
	let, isLet := stmt.(*frontend.LetStmt)
	if !isLet {
		return true
	}
	owns, ok := s.classifyLocal(let.Type)
	return ok && !owns
}

func (s *blockLocalReleaseScanV1) run(stmts []frontend.Stmt) bool {
	births := map[string]int{}
	deaths := map[string]int{}
	barriers := make([]bool, len(stmts))
	for index, stmt := range stmts {
		switch value := stmt.(type) {
		case *frontend.IfStmt:
			barriers[index] = true
			// The condition is asked whether its control flow comes back, not
			// whether it has none. `if p && q:` evaluates q under a branch of
			// its own, and that branch joins before the `if` tests anything --
			// so the condition ends in one block, which is the only thing this
			// scan needs of it. A closure in either operand still answers no.
			//
			// The `while` condition below is asked the same question for the
			// same reason. A short circuit there splits the header and leaves
			// the loop's own guard in the short-circuit join, which is a
			// different block from the header -- and that turns out not to
			// matter to either loop proof, because both read the *body* as a
			// statement list and neither requires the test to be the header's
			// own operation.
			if !releaseQuarantineExprControlFlowRejoinsV1(
				value.Cond, s.types, s.module, s.imports,
			) || !s.run(value.Then) || !s.run(value.Else) {
				return false
			}
			continue
		case *frontend.IfLetStmt:
			barriers[index] = true
			if releaseQuarantineExprContainsControlFlow(value.Value) ||
				!ifLetPayloadIsInertV1(value) ||
				!s.run(value.Then) || !s.run(value.Else) {
				return false
			}
			continue
		case *frontend.MatchStmt:
			barriers[index] = true
			if !matchArmsAreProvableV1(value) {
				return false
			}
			for caseIndex := range value.Cases {
				if !s.run(value.Cases[caseIndex].Body) {
					return false
				}
			}
			continue
		case *frontend.WhileStmt:
			barriers[index] = true
			if !releaseQuarantineExprControlFlowRejoinsV1(
				value.Cond, s.types, s.module, s.imports,
			) || !s.run(value.Body) {
				return false
			}
			continue
		case *frontend.ForRangeStmt:
			// A range loop is a barrier for the same reason a while loop is:
			// its body runs an unknown number of times, so an owner born
			// before it and released after it is not one run of statements.
			// The body itself is such a run, and an owner born and released
			// inside it is what this predicate is here to admit.
			//
			// The bounds and the iterable are evaluated once, before the body,
			// and they are asked whether their control flow comes back rather
			// than whether they have none. A branch there splits the preheader
			// -- walkForRangeStmt reads `b.current` after walking them, so the
			// edge into the header is drawn from wherever that walk ended --
			// and a split preheader is still one run of statements arriving at
			// the loop. A closure in any of the three still answers no.
			barriers[index] = true
			if !releaseQuarantineExprControlFlowRejoinsV1(
				value.Start, s.types, s.module, s.imports,
			) || !releaseQuarantineExprControlFlowRejoinsV1(
				value.End, s.types, s.module, s.imports,
			) || !releaseQuarantineExprControlFlowRejoinsV1(
				value.Iterable, s.types, s.module, s.imports,
			) || !s.run(value.Body) {
				return false
			}
			continue
		case *frontend.ReturnStmt:
			barriers[index] = true
			if releaseQuarantineExprContainsControlFlow(value.Value) {
				return false
			}
			continue
		case *frontend.BreakStmt:
			barriers[index] = true
			continue
		case *frontend.ContinueStmt:
			barriers[index] = true
			continue
		}
		if !releaseQuarantineStmtIsStraightLineV1(stmt) {
			if !s.rejoiningControlFlowBarrierV1(stmt) {
				return false
			}
			// A closed match expression, or an exhaustive catch, splits the
			// block where it is evaluated, so this statement ends the current
			// run exactly as an `if` does. That is the whole of its effect
			// here: the arms of either are expressions, so no owner is born or
			// released inside one.
			barriers[index] = true
			continue
		}
		switch value := stmt.(type) {
		case *frontend.LetStmt:
			owns, ok := s.classifyLocal(value.Type)
			if !ok {
				return false
			}
			if !owns {
				continue
			}
			// The owner must be born by an allocation here. Any other
			// initialiser -- a call to a user function that returns an owned
			// slice, a copy handed over by another local -- means the storage
			// was created somewhere else and this run only received it. The
			// PLIR proof then finds a birth that is not an alloc_intent and
			// refuses, which surfaces as an internal consistency error rather
			// than as a diagnostic.
			if !blockLocalBirthIsAllocationV1(value.Value) {
				return false
			}
			// One name per function, not per run. Two sibling runs declaring
			// the same owner name would share one PLIR value identity, and the
			// proof there reasons about exactly one birth per owner.
			if s.declared[value.Name] {
				return false
			}
			s.declared[value.Name] = true
			births[value.Name] = index
			s.owners++
		case *frontend.DropStmt:
			name, isIdent := value.Value.(*frontend.IdentExpr)
			if !isIdent {
				return false
			}
			// Only a whole local counts. A field or element owner path closes
			// part of an aggregate, which the aggregate proof covers instead.
			if value.OwnerPath != "" && value.OwnerPath != name.Name {
				return false
			}
			if _, exists := deaths[name.Name]; exists {
				return false
			}
			deaths[name.Name] = index
		}
	}
	return s.runPairsEveryOwnerV1(stmts, births, deaths, barriers)
}

func (s *blockLocalReleaseScanV1) runPairsEveryOwnerV1(
	stmts []frontend.Stmt,
	births map[string]int,
	deaths map[string]int,
	barriers []bool,
) bool {
	// A release with no birth in this run closes an owner declared elsewhere,
	// so the pair straddles a control-flow edge this proof cannot speak for.
	for name := range deaths {
		if _, exists := births[name]; !exists {
			return false
		}
	}
	for name, birth := range births {
		death, exists := deaths[name]
		if !exists || death <= birth {
			return false
		}
		for index := birth + 1; index < death; index++ {
			if barriers[index] ||
				!blockLocalStmtIsInertV1(stmts[index], births) ||
				loopLocalStmtMentionsNameOutsideElementPathV1(stmts[index], name) {
				return false
			}
		}
		for index := death + 1; index < len(stmts); index++ {
			if blockLocalStmtMentionsNameV1(stmts[index], name) {
				return false
			}
		}
	}
	return true
}

func stmtDropsNameV1(stmt frontend.Stmt, name string) bool {
	switch value := stmt.(type) {
	case *frontend.DropStmt:
		if value.OwnerPath == name {
			return true
		}
		ident, isIdent := value.Value.(*frontend.IdentExpr)
		return isIdent && ident.Name == name
	case *frontend.LetStmt, *frontend.AssignStmt, *frontend.ExprStmt,
		*frontend.PrintStmt, *frontend.ReturnStmt, *frontend.ThrowStmt,
		*frontend.BreakStmt, *frontend.ContinueStmt:
		return false
	case *frontend.IfStmt:
		return stmtsDropNameV1(value.Then, name) ||
			stmtsDropNameV1(value.Else, name)
	case *frontend.IfLetStmt:
		return stmtsDropNameV1(value.Then, name) ||
			stmtsDropNameV1(value.Else, name)
	case *frontend.WhileStmt:
		return stmtsDropNameV1(value.Body, name)
	case *frontend.ForRangeStmt:
		return stmtsDropNameV1(value.Body, name)
	case *frontend.MatchStmt:
		for index := range value.Cases {
			if stmtsDropNameV1(value.Cases[index].Body, name) {
				return true
			}
		}
		return false
	default:
		return true
	}
}

func stmtsDropNameV1(stmts []frontend.Stmt, name string) bool {
	for _, stmt := range stmts {
		if stmtDropsNameV1(stmt, name) {
			return true
		}
	}
	return false
}

func branchDiamondExprMentionsNameV1(expr frontend.Expr, name string) bool {
	if expr == nil {
		return false
	}
	return loopLocalExprMentionsNameV1(expr, name)
}

type branchDiamondReleaseScanV1 struct {
	types    map[string]*TypeInfo
	module   string
	imports  map[string]string
	declared map[string]bool
	owners   int
}

func branchDiamondStmtIsInertV1(stmt frontend.Stmt) bool {
	if let, isLet := stmt.(*frontend.LetStmt); isLet {
		if blockLocalBirthIsAllocationV1(let.Value) {
			return true
		}
	}
	return blockLocalStmtIsInertV1(stmt, nil)
}

func (s *branchDiamondReleaseScanV1) classifyLocal(
	ref frontend.TypeRef,
) (bool, bool) {
	name, err := resolveTypeName(&ref, s.module, s.imports)
	if err != nil || name == "" {
		return false, false
	}
	if ownedAllocationSliceType(name) {
		return true, true
	}
	if semanticTypeNeedsReleaseLifecycleV1(name, s.types) {
		return false, false
	}
	return false, true
}

func (s *branchDiamondReleaseScanV1) closeOwnerAcrossArmsV1(
	guard frontend.Expr,
	thenStmts []frontend.Stmt,
	elseStmts []frontend.Stmt,
	name string,
	state ownerLivenessV1,
) (ownerLivenessV1, bool, bool) {
	// The guard may branch as long as it comes back -- a short circuit, or a
	// closed match written as a condition. What it may not do is mention the
	// owner, on either operand, because a short-circuited operand is a path
	// this walk would otherwise have to reason about separately.
	if !releaseQuarantineExprControlFlowRejoinsV1(
		guard, s.types, s.module, s.imports,
	) || loopLocalExprMentionsNameV1(guard, name) {
		return state, false, false
	}
	thenState, thenTerminated, ok := s.closeOwnerV1(thenStmts, name, state)
	if !ok {
		return state, false, false
	}
	elseState, elseTerminated, ok := s.closeOwnerV1(elseStmts, name, state)
	if !ok {
		return state, false, false
	}
	switch {
	case thenTerminated && elseTerminated:
		// Nothing reaches the join, so the statements after the `if` are
		// unreachable and the owner's fate was decided on both arms.
		return state, true, true
	case thenTerminated:
		return elseState, false, true
	case elseTerminated:
		return thenState, false, true
	case thenState == elseState:
		return thenState, false, true
	default:
		return state, false, false
	}
}

func (s *branchDiamondReleaseScanV1) closeOwnerAcrossMatchV1(
	stmt *frontend.MatchStmt,
	name string,
	state ownerLivenessV1,
) (ownerLivenessV1, bool, bool) {
	if !matchArmsAreProvableV1(stmt) ||
		loopLocalExprMentionsNameV1(stmt.Value, name) {
		return state, false, false
	}
	reaching := []ownerLivenessV1(nil)
	if !MatchStatementIsClosedV1(stmt, s.types, s.module, s.imports) {
		reaching = append(reaching, state)
	}
	for index := range stmt.Cases {
		matchCase := &stmt.Cases[index]
		if loopLocalExprMentionsNameV1(matchCase.Guard, name) {
			return state, false, false
		}
		armState, terminated, ok := s.closeOwnerV1(matchCase.Body, name, state)
		if !ok {
			return state, false, false
		}
		if terminated {
			continue
		}
		reaching = append(reaching, armState)
	}
	if len(reaching) == 0 {
		// Nothing reaches the join, so the statements after the match are
		// unreachable and the owner's fate was decided on every arm.
		return state, true, true
	}
	merged := reaching[0]
	for _, armState := range reaching[1:] {
		if armState != merged {
			return state, false, false
		}
	}
	return merged, false, true
}

func (s *branchDiamondReleaseScanV1) closeOwnerV1(
	stmts []frontend.Stmt,
	name string,
	state ownerLivenessV1,
) (ownerLivenessV1, bool, bool) {
	for _, stmt := range stmts {
		switch value := stmt.(type) {
		case *frontend.DropStmt:
			ident, isIdent := value.Value.(*frontend.IdentExpr)
			if !isIdent || ident.Name != name {
				// Another owner's release is inert for this one, and a release
				// through anything but a plain name closes part of an
				// aggregate, which the aggregate proof owns.
				if !branchDiamondStmtIsInertV1(stmt) {
					return state, false, false
				}
				continue
			}
			// Only a whole local counts, and only once per path.
			if value.OwnerPath != "" && value.OwnerPath != name {
				return state, false, false
			}
			if state == ownerClosedV1 {
				return state, false, false
			}
			state = ownerClosedV1
		case *frontend.ReturnStmt:
			if state != ownerClosedV1 ||
				releaseQuarantineExprContainsControlFlow(value.Value) ||
				branchDiamondExprMentionsNameV1(value.Value, name) {
				return state, false, false
			}
			return state, true, true
		case *frontend.BreakStmt, *frontend.ContinueStmt:
			// Leaving the loop early is a path like any other: it may not
			// carry the owner out, because nothing after the loop is part of
			// this shape.
			if state != ownerClosedV1 {
				return state, false, false
			}
			return state, true, true
		case *frontend.IfStmt:
			next, terminated, ok := s.closeOwnerAcrossArmsV1(
				value.Cond,
				value.Then,
				value.Else,
				name,
				state,
			)
			if !ok {
				return state, false, false
			}
			if terminated {
				return next, true, true
			}
			state = next
		case *frontend.IfLetStmt:
			// An if-let is a two-arm branch on whether the pattern matched, so
			// the owner merges across it exactly as it does across an `if`.
			// The payload guard is repeated here so that this walk answers for
			// the shape on its own rather than relying on the structural scan
			// having reached the same statement first.
			if !ifLetPayloadIsInertV1(value) {
				return state, false, false
			}
			next, terminated, ok := s.closeOwnerAcrossArmsV1(
				value.Value,
				value.Then,
				value.Else,
				name,
				state,
			)
			if !ok {
				return state, false, false
			}
			if terminated {
				return next, true, true
			}
			state = next
		case *frontend.MatchStmt:
			next, terminated, ok := s.closeOwnerAcrossMatchV1(value, name, state)
			if !ok {
				return state, false, false
			}
			if terminated {
				return next, true, true
			}
			state = next
		case *frontend.WhileStmt:
			// A loop runs its body an unknown number of times, so a release
			// inside one is not a release on a path -- it is a release per
			// iteration. The owner may only be read here, and only through an
			// element path while it is still held.
			if !releaseQuarantineExprControlFlowRejoinsV1(
				value.Cond, s.types, s.module, s.imports,
			) || loopLocalExprMentionsNameV1(value.Cond, name) {
				return state, false, false
			}
			if !s.loopBodyLeavesOwnerV1(value.Body, name, state) {
				return state, false, false
			}
		case *frontend.ForRangeStmt:
			// Same reasoning as the while loop above, over the three
			// expressions this construct evaluates before its body: each may
			// branch as long as it comes back.
			//
			// One of the three may name the owner, and only in one way: the
			// iterable, written as the owner's bare name. `for v in a:` is the
			// ordinary reason to allocate a buffer at all, and it is a read,
			// not a transfer. Three facts make it one. classifyLocal admits
			// only []u8, []u16, []i32 and []bool, so the loop variable is a
			// scalar copy of an element and cannot carry the buffer anywhere.
			// The builder takes a *view* of the iterable -- ensureViewValue,
			// with the len-stable fact whose reason is that the header is
			// copied into a hidden slice -- so the loop borrows for its
			// duration and the release below is still the only one. And the
			// body is walked by loopBodyLeavesOwnerV1 below, which refuses a
			// release or a hand-off inside it.
			//
			// Anything else keeps the old refusal. A bound naming the owner is
			// read once per loop rather than once per path, and an iterable
			// that is a call *taking* the owner hands it to a callee that may
			// hold it past the release.
			iterableIsOwnerV1 := loopLocalExprIsBareNameV1(value.Iterable, name)
			if iterableIsOwnerV1 && state == ownerClosedV1 {
				// Past the release the owner may not be read at all, and
				// iterating it is the plainest read there is.
				return state, false, false
			}
			if !releaseQuarantineExprControlFlowRejoinsV1(
				value.Start, s.types, s.module, s.imports,
			) || !releaseQuarantineExprControlFlowRejoinsV1(
				value.End, s.types, s.module, s.imports,
			) || !releaseQuarantineExprControlFlowRejoinsV1(
				value.Iterable, s.types, s.module, s.imports,
			) || loopLocalExprMentionsNameV1(value.Start, name) ||
				loopLocalExprMentionsNameV1(value.End, name) ||
				(!iterableIsOwnerV1 &&
					loopLocalExprMentionsNameV1(value.Iterable, name)) {
				return state, false, false
			}
			if !s.loopBodyLeavesOwnerV1(value.Body, name, state) {
				return state, false, false
			}
		default:
			if state == ownerClosedV1 {
				// Past the release there is no release left to skip, so a
				// statement that can leave the function is not this owner's
				// problem any more. What is still its problem is being read,
				// which by here is a use after release.
				if blockLocalStmtMentionsNameV1(stmt, name) {
					return state, false, false
				}
				continue
			}
			// Before the release the statement has to fall through to the
			// next one, or the release below it is skipped on that path. The
			// owner itself may only be reached through an element path.
			if !branchDiamondStmtIsInertV1(stmt) ||
				loopLocalStmtMentionsNameOutsideElementPathV1(stmt, name) {
				return state, false, false
			}
		}
	}
	return state, false, true
}

func (s *branchDiamondReleaseScanV1) loopBodyLeavesOwnerV1(
	stmts []frontend.Stmt,
	name string,
	state ownerLivenessV1,
) bool {
	next, terminated, ok := s.closeOwnerV1(stmts, name, state)
	return ok && !terminated && next == state
}

func loopLocalExprIsBareNameV1(expr frontend.Expr, name string) bool {
	ident, isIdent := expr.(*frontend.IdentExpr)
	return isIdent && ident.Name == name
}

const (
	ownerLiveV1 ownerLivenessV1 = iota
	ownerClosedV1
)

type ownerLivenessV1 uint8

func (s *branchDiamondReleaseScanV1) rejoiningControlFlowBarrierV1(
	stmt frontend.Stmt,
) bool {
	if !releaseQuarantineStmtControlFlowRejoinsV1(
		stmt,
		s.types,
		s.module,
		s.imports,
	) {
		return false
	}
	let, isLet := stmt.(*frontend.LetStmt)
	if !isLet {
		return true
	}
	owns, ok := s.classifyLocal(let.Type)
	return ok && !owns
}

func (s *branchDiamondReleaseScanV1) run(stmts []frontend.Stmt) bool {
	for index, stmt := range stmts {
		switch value := stmt.(type) {
		case *frontend.IfStmt:
			// Short-circuit control flow in the condition is admitted here for
			// the reason given in the block-local scan: it rejoins before the
			// branch is taken. The `while` condition below is admitted on the
			// same ground. A `for` range keeps the stricter question, because
			// its bounds and iterable are evaluated once in the preheader and
			// the proofs about what a range loop reads are written against
			// that single evaluation.
			if !releaseQuarantineExprControlFlowRejoinsV1(
				value.Cond, s.types, s.module, s.imports,
			) || !s.run(value.Then) || !s.run(value.Else) {
				return false
			}
			continue
		case *frontend.IfLetStmt:
			if releaseQuarantineExprContainsControlFlow(value.Value) ||
				!ifLetPayloadIsInertV1(value) ||
				!s.run(value.Then) || !s.run(value.Else) {
				return false
			}
			continue
		case *frontend.MatchStmt:
			if !matchArmsAreProvableV1(value) {
				return false
			}
			for caseIndex := range value.Cases {
				if !s.run(value.Cases[caseIndex].Body) {
					return false
				}
			}
			continue
		case *frontend.WhileStmt:
			if !releaseQuarantineExprControlFlowRejoinsV1(
				value.Cond, s.types, s.module, s.imports,
			) || !s.run(value.Body) {
				return false
			}
			continue
		case *frontend.ForRangeStmt:
			// The bounds and the iterable are evaluated once, before the body.
			// Each is asked whether its control flow comes back, which is the
			// same question this scan asks of a `while` condition and of every
			// other expression it reads: a branch that rejoins splits the
			// preheader and leaves one run of statements arriving at the loop.
			if !releaseQuarantineExprControlFlowRejoinsV1(
				value.Start, s.types, s.module, s.imports,
			) || !releaseQuarantineExprControlFlowRejoinsV1(
				value.End, s.types, s.module, s.imports,
			) || !releaseQuarantineExprControlFlowRejoinsV1(
				value.Iterable, s.types, s.module, s.imports,
			) || !s.run(value.Body) {
				return false
			}
			continue
		case *frontend.ReturnStmt:
			if releaseQuarantineExprContainsControlFlow(value.Value) {
				return false
			}
			continue
		case *frontend.BreakStmt, *frontend.ContinueStmt:
			continue
		}
		if !releaseQuarantineStmtIsStraightLineV1(stmt) {
			// The same relaxation the block-local scan makes: a statement
			// whose control flow all comes back -- a closed match expression,
			// an exhaustive catch -- is a branch this scan can read rather
			// than one it must refuse. It declares no owner, because
			// rejoiningControlFlowBarrierV1 refuses a declaration, so there is
			// nothing here for the ownership half to prove, and closeOwnerV1
			// judges the statement again for every owner already live.
			if !s.rejoiningControlFlowBarrierV1(stmt) {
				return false
			}
			continue
		}
		let, isLet := stmt.(*frontend.LetStmt)
		if !isLet {
			// A release of an owner born in an enclosing run is reached from
			// that run's own proof, so there is nothing to do for it here.
			continue
		}
		owns, ok := s.classifyLocal(let.Type)
		if !ok {
			return false
		}
		if !owns {
			continue
		}
		// The owner must be born by an allocation. Any other initialiser means
		// the storage was created elsewhere and this run only received it,
		// which the PLIR proof sees as a birth that is not an alloc_intent.
		if !blockLocalBirthIsAllocationV1(let.Value) {
			return false
		}
		// One name per function, not per run: two sibling runs declaring the
		// same owner name share one PLIR value identity, and the proof there
		// reasons about exactly one birth per owner.
		if s.declared[let.Name] {
			return false
		}
		s.declared[let.Name] = true
		s.owners++
		state, terminated, ok := s.closeOwnerV1(
			stmts[index+1:],
			let.Name,
			ownerLiveV1,
		)
		if !ok {
			return false
		}
		// Falling off the end of the run with the owner still held is a leak
		// on that path. Having left the run through a terminator is not: the
		// terminator itself refused to pass a live owner.
		if !terminated && state != ownerClosedV1 {
			return false
		}
	}
	return true
}

func CheckedFunctionHasCanonicalCleanupOnlyReleaseLifecycleV1(
	fn CheckedFunc,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
) bool {
	if fn.Decl == nil {
		return false
	}
	sig, ok := funcs[fn.Name]
	if !ok {
		return false
	}
	return functionHasCanonicalCleanupOnlyReleaseLifecycleV1(
		fn.Decl,
		sig,
		funcs,
		types,
		fn.Module,
		fn.Imports,
	)
}

func (s *cleanupOnlyReleaseScanV1) admitsUnwrap(
	stmt *frontend.IfLetStmt,
) bool {
	if s.isReceivedName(stmt.Value) {
		if stmt.Name == "" || stmt.Pattern != nil ||
			s.owners[stmt.Name] || s.received[stmt.Name] {
			return false
		}
		s.locals[stmt.Name] = true
		s.received[stmt.Name] = true
	} else if !s.exprIsSafe(stmt.Value) {
		return false
	}
	if !s.runNested(stmt.Then) {
		return false
	}
	return s.runNested(stmt.Else)
}

func (s *cleanupOnlyReleaseScanV1) callIsSafe(call *frontend.CallExpr) bool {
	if call == nil || call.Name == "" || s.locals[call.Name] {
		return false
	}
	lowered := s.calleeIsLoweredBuiltin(call)
	for index, arg := range call.Args {
		if s.isOwnerName(arg) {
			if lowered {
				return false
			}
			continue
		}
		if s.isReceivedName(arg) {
			if lowered || !s.calleeKeepsArgument(call, index) {
				return false
			}
			continue
		}
		if !s.exprIsSafe(arg) {
			return false
		}
	}
	return true
}

func (s *cleanupOnlyReleaseScanV1) calleeIsLoweredBuiltin(
	call *frontend.CallExpr,
) bool {
	resolved, err := resolveCallName(call.Name, s.module, s.imports, call.At)
	if err != nil {
		return true
	}
	if !strings.HasPrefix(resolved, "core.") {
		return false
	}
	return !coreBuiltinStaysACallV1(resolved)
}

func (s *cleanupOnlyReleaseScanV1) calleeKeepsArgument(
	call *frontend.CallExpr,
	index int,
) bool {
	name, err := resolveCheckedCallName(
		call.Name, s.funcs, s.module, s.imports, call.At,
	)
	if err != nil {
		return false
	}
	sig, found := s.funcs[name]
	if !found {
		return false
	}
	return semanticNormalizeOwnership(
		semanticStringAt(sig.ParamOwnership, index),
	) != "consume"
}

func (s *cleanupOnlyReleaseScanV1) carriesReceivedStruct(
	let *frontend.LetStmt,
) bool {
	name, err := resolveTypeName(&let.Type, s.module, s.imports)
	if err != nil || name == "" {
		return false
	}
	info := s.types[name]
	if info == nil || info.Kind != TypeOptional || info.ElemType == "" {
		return false
	}
	ident, named := let.Value.(*frontend.IdentExpr)
	return named && s.received[ident.Name] && !s.owners[ident.Name]
}

func (s *cleanupOnlyReleaseScanV1) classifyLocal(
	ref frontend.TypeRef,
) cleanupOnlyLocalKindV1 {
	name, err := resolveTypeName(&ref, s.module, s.imports)
	if err != nil || name == "" {
		return cleanupOnlyLocalRefusedV1
	}
	if ownedAllocationSliceType(name) {
		return cleanupOnlyLocalOwnerV1
	}
	if semanticTypeNeedsReleaseLifecycleV1(name, s.types) {
		return cleanupOnlyLocalReceivedV1
	}
	return cleanupOnlyLocalOrdinaryV1
}

func cleanupOnlyExprHoldsACallV1(expr frontend.Expr) bool {
	switch value := expr.(type) {
	case *frontend.CallExpr, *frontend.CatchExpr:
		return true
	case *frontend.BinaryExpr:
		return cleanupOnlyExprHoldsACallV1(value.Left) ||
			cleanupOnlyExprHoldsACallV1(value.Right)
	case *frontend.UnaryExpr:
		return cleanupOnlyExprHoldsACallV1(value.X)
	case *frontend.IndexExpr:
		return cleanupOnlyExprHoldsACallV1(value.Base) ||
			cleanupOnlyExprHoldsACallV1(value.Index)
	case *frontend.FieldAccessExpr:
		return cleanupOnlyExprHoldsACallV1(value.Base)
	case *frontend.StructLitExpr:
		for _, field := range value.Fields {
			if cleanupOnlyExprHoldsACallV1(field.Value) {
				return true
			}
		}
		return false
	case *frontend.MatchExpr:
		if cleanupOnlyExprHoldsACallV1(value.Value) {
			return true
		}
		for index := range value.Cases {
			matchCase := &value.Cases[index]
			if cleanupOnlyExprHoldsACallV1(matchCase.Guard) ||
				cleanupOnlyExprHoldsACallV1(matchCase.Value) {
				return true
			}
		}
		return false
	default:
		return false
	}
}

type cleanupOnlyLocalKindV1 int

const (
	cleanupOnlyLocalRefusedV1 cleanupOnlyLocalKindV1 = iota
	cleanupOnlyLocalOrdinaryV1
	cleanupOnlyLocalOwnerV1
	cleanupOnlyLocalReceivedV1
)

type cleanupOnlyReleaseScanV1 struct {
	funcs   map[string]FuncSig
	types   map[string]*TypeInfo
	module  string
	imports map[string]string
	owners  map[string]bool
	locals  map[string]bool
	// received holds locals bound to a struct a call returned, whose fields
	// may alias an owner this frame still holds. See declareReceived.
	received map[string]bool
	count    int
	depth    int
}

func (s *cleanupOnlyReleaseScanV1) conditionalIsSafe(
	expr frontend.Expr,
) bool {
	return !cleanupOnlyExprHoldsACallV1(expr) && s.exprIsSafe(expr)
}
