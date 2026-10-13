package semantics

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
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

func (s *cleanupOnlyReleaseScanV1) declare(let *frontend.LetStmt) bool {
	// A name that shadows an owner would give the cleanup plan two allocations
	// under one path, and this walk keeps one set for the whole function.
	if s.owners[let.Name] {
		return false
	}
	switch s.classifyLocal(let.Type) {
	case cleanupOnlyLocalRefusedV1:
		return false
	case cleanupOnlyLocalOrdinaryV1:
		if !s.exprIsSafe(let.Value) {
			return false
		}
		s.locals[let.Name] = true
		return true
	case cleanupOnlyLocalReceivedV1:
		return s.declareReceived(let)
	}
	// An owner must be born at the top level of the body, so that the scope it
	// lives in is the function body and the edges leaving that scope are the
	// function's own exits. An owner born in a loop body or an arm leaves
	// through a block edge instead, which this carve-out does not prove.
	if s.depth != 0 {
		return false
	}
	// An owner must be born by an allocation. Any other initialiser received
	// storage from somewhere else, which is a transfer into this frame and not
	// a birth the cleanup plan owns.
	if !blockLocalBirthIsAllocationV1(let.Value) || !s.exprIsSafe(let.Value) {
		return false
	}
	s.owners[let.Name] = true
	s.locals[let.Name] = true
	s.count++
	return true
}

func (s *cleanupOnlyReleaseScanV1) declareReceived(
	let *frontend.LetStmt,
) bool {
	if s.carriesReceivedStruct(let) {
		s.locals[let.Name] = true
		s.received[let.Name] = true
		return true
	}
	call, isCall := let.Value.(*frontend.CallExpr)
	if !isCall || !s.callIsSafe(call) {
		return false
	}
	s.locals[let.Name] = true
	s.received[let.Name] = true
	return true
}

func (s *cleanupOnlyReleaseScanV1) exprIsSafe(expr frontend.Expr) bool {
	switch value := expr.(type) {
	case nil:
		return true
	case *frontend.IdentExpr:
		// A bare owner read anywhere but the positions named below is the
		// owner itself travelling, not a scalar copied out of it. A received
		// struct travels the same way, because one of its fields aliases an
		// owner: the two mentions of it this carve-out admits are as the base
		// of a field read, which the FieldAccessExpr arm below handles before
		// the base reaches here, and as a whole argument to a callee that does
		// not consume it, which callIsSafe handles before its arguments reach
		// here.
		return !s.owners[value.Name] && !s.received[value.Name]
	case *frontend.NumberExpr, *frontend.StringLitExpr,
		*frontend.BoolLitExpr, *frontend.NoneLitExpr:
		return true
	case *frontend.BinaryExpr:
		if value.Op == frontend.TokenAmpAmp ||
			value.Op == frontend.TokenPipePipe {
			return s.conditionalIsSafe(value.Left) &&
				s.conditionalIsSafe(value.Right)
		}
		return s.exprIsSafe(value.Left) && s.exprIsSafe(value.Right)
	case *frontend.UnaryExpr:
		return s.exprIsSafe(value.X)
	case *frontend.IndexExpr:
		// Reading or writing one element of an owner is the read this
		// carve-out exists to allow; the index is a separate value.
		if !s.isOwnerName(value.Base) && !s.exprIsSafe(value.Base) {
			return false
		}
		return s.exprIsSafe(value.Index)
	case *frontend.FieldAccessExpr:
		return s.isOwnerName(value.Base) ||
			s.isReceivedName(value.Base) ||
			s.exprIsSafe(value.Base)
	case *frontend.StructLitExpr:
		for _, field := range value.Fields {
			if !s.exprIsSafe(field.Value) {
				return false
			}
		}
		return true
	case *frontend.CallExpr:
		return s.callIsSafe(value)
	case *frontend.MatchExpr:
		// A match expression transfers control, but it always comes back: its
		// arms are expressions, so none of them can return, throw, break or
		// continue on its own.
		if !s.exprIsSafe(value.Value) {
			return false
		}
		for index := range value.Cases {
			matchCase := &value.Cases[index]
			if !s.conditionalIsSafe(matchCase.Guard) ||
				!s.conditionalIsSafe(matchCase.Value) {
				return false
			}
		}
		return true
	case *frontend.CatchExpr:
		// The arms are exhaustive over exactly the callee's declared `throws`
		// type, so the throw is handled here and control reaches the next
		// statement on both paths. Everything around the call is judged
		// normally, because the catch does not cover it.
		if s.owners[value.ErrorLocal] || s.owners[value.ResultLocal] {
			return false
		}
		call, isCall := value.Call.(*frontend.CallExpr)
		if !isCall || !s.callIsSafe(call) {
			return false
		}
		for index := range value.Cases {
			catchCase := &value.Cases[index]
			if !s.conditionalIsSafe(catchCase.Guard) ||
				!s.conditionalIsSafe(catchCase.Value) {
				return false
			}
		}
		return true
	default:
		return false
	}
}

func functionHasCanonicalCleanupOnlyReleaseLifecycleV1(
	fn *frontend.FuncDecl,
	sig FuncSig,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) bool {
	if fn == nil || sig.Async ||
		releaseLifecycleCrossesFunctionSignatureV1(sig, types) {
		return false
	}
	scan := &cleanupOnlyReleaseScanV1{
		funcs:    funcs,
		types:    types,
		module:   module,
		imports:  imports,
		owners:   map[string]bool{},
		locals:   map[string]bool{},
		received: map[string]bool{},
	}
	for _, param := range fn.Params {
		scan.locals[param.Name] = true
	}
	if !scan.run(fn.Body) {
		return false
	}
	// A function with no owner at all is not this shape, and must keep
	// whatever decision the other gates would have reached for it.
	return scan.count != 0
}

func (s *cleanupOnlyReleaseScanV1) isOwnerName(expr frontend.Expr) bool {
	ident, isIdent := expr.(*frontend.IdentExpr)
	return isIdent && s.owners[ident.Name]
}

func (s *cleanupOnlyReleaseScanV1) isReceivedName(expr frontend.Expr) bool {
	ident, isIdent := expr.(*frontend.IdentExpr)
	return isIdent && s.received[ident.Name]
}

func (s *cleanupOnlyReleaseScanV1) rangeHeaderIsReadOnly(
	loop *frontend.ForRangeStmt,
) bool {
	if !s.exprIsSafe(loop.Start) || !s.exprIsSafe(loop.End) {
		return false
	}
	if loop.Iterable == nil {
		return true
	}
	for name := range s.owners {
		if loopLocalExprIsBareNameV1(loop.Iterable, name) {
			return blockLocalExprIsInertV1(loop.Iterable)
		}
	}
	return s.exprIsSafe(loop.Iterable)
}

func (s *cleanupOnlyReleaseScanV1) run(stmts []frontend.Stmt) bool {
	for _, stmt := range stmts {
		switch value := stmt.(type) {
		case *frontend.LetStmt:
			if !s.declare(value) {
				return false
			}
		case *frontend.AssignStmt:
			// An owner is never the target. Reassigning one strands the
			// allocation it held, which is the leak the cleanup plan's own
			// owner list cannot express and the matrix records as such.
			if target, isIdent := value.Target.(*frontend.IdentExpr); isIdent &&
				(s.owners[target.Name] || s.received[target.Name]) {
				return false
			}
			if !s.exprIsSafe(value.Target) ||
				!s.exprIsSafe(value.Value) ||
				!s.exprIsSafe(value.CompoundValue) {
				return false
			}
		case *frontend.PrintStmt:
			if !s.exprIsSafe(value.Value) {
				return false
			}
		case *frontend.ExprStmt:
			if !s.exprIsSafe(value.Expr) {
				return false
			}
		case *frontend.ReturnStmt:
			// `return a[0] - 7` reads an element and returns a scalar, and
			// PLIR's exprPath sees no path in it, so the cleanup edge for the
			// return frees every owner as usual. `return a` does have a path,
			// and is refused here as well as by the signature rule above.
			if !s.exprIsSafe(value.Value) {
				return false
			}
		case *frontend.ThrowStmt:
			if !s.exprIsSafe(value.Value) {
				return false
			}
		case *frontend.BreakStmt, *frontend.ContinueStmt:
			// Both leave a scope, and both are edges the cleanup plan already
			// emits an owned action on, from the loop's own owner mark.
		case *frontend.IfStmt:
			if !s.exprIsSafe(value.Cond) ||
				!s.runNested(value.Then) || !s.runNested(value.Else) {
				return false
			}
		case *frontend.IfLetStmt:
			if !s.admitsUnwrap(value) {
				return false
			}
		case *frontend.MatchStmt:
			if !s.exprIsSafe(value.Value) {
				return false
			}
			for index := range value.Cases {
				matchCase := &value.Cases[index]
				if !s.exprIsSafe(matchCase.Guard) ||
					!s.runNested(matchCase.Body) {
					return false
				}
			}
		case *frontend.WhileStmt:
			if !s.exprIsSafe(value.Cond) || !s.runNested(value.Body) {
				return false
			}
		case *frontend.ForRangeStmt:
			if !s.rangeHeaderIsReadOnly(value) || !s.runNested(value.Body) {
				return false
			}
		default:
			// A statement shape this walker does not name may do anything at
			// all with an owner, so it is refused rather than assumed inert.
			// `drop`, `free` and island statements reach this arm, and that is
			// the whole boundary of the predicate.
			return false
		}
	}
	return true
}

func (s *cleanupOnlyReleaseScanV1) runNested(stmts []frontend.Stmt) bool {
	s.depth++
	ok := s.run(stmts)
	s.depth--
	return ok
}

// The twenty-fourth slice widened the pass-through three times, and each
// widening was measured against `lib.core.i18n.catalog_build` before it was
// written. That function is the corpus row the slice exists for, and it needed
// all three: it branches per locale, it never writes a struct literal at all,
// and it fills the catalogue by handing it to `catalog_append` seven times.
//
// Nothing about the argument changed. This frame allocates nothing, so it
// holds no release to skip, and the slices it was handed leave inside the
// value it returns. Whichever path runs, exactly one aggregate goes out and it
// carries exactly the parameters that came in.
//
// The tables below pin the three widenings and, more importantly, the edges
// they stopped at.

// aggregateBranchingCatalogV1 is the catalogue shape reduced to what the proof
// reads: a flat struct over two parameters, a producer that packs them, and a
// filler that writes through the aggregate without taking it anywhere.
const aggregateBranchingCatalogV1 = `
struct Cat:
    words: []i32
    bytes: []u8
    count: Int

func cat_empty(words: []i32, bytes: []u8, tag: Int) -> Cat:
    return Cat(words: words, bytes: bytes, count: tag)

func cat_append(cat: inout Cat, key: Int) -> Int:
    cat.count = cat.count + key
    return cat.count
`

func checkPriorAggregateParameterTransferAcceptsABranchingPassThrough(t *testing.T) {
	for _, test := range []struct {
		name   string
		fn     string
		source string
	}{
		{
			// The first widening on its own: two returns, two literals,
			// one path. Measured: this program builds on both lanes and
			// exits zero.
			name: "two returns of two literals",
			fn:   "pack",
			source: aggregateParameterTransferPairV1 + `
func pack(a: []i32, b: []u8, n: Int) -> Pair:
    if n < 1:
        return Pair(a: a, b: b, n: 0)
    return Pair(a: a, b: b, n: n)
`,
		},
		{
			// The second thing a branch needs: a condition that reads a
			// source. `catalog_build` asks `records.len < ...` before it
			// chooses. A field read moves nothing.
			name: "a condition reading a source field",
			fn:   "pack",
			source: aggregateParameterTransferPairV1 + `
func pack(a: []i32, b: []u8) -> Pair:
    if b.len < 1:
        return Pair(a: a, b: b, n: 0)
    return Pair(a: a, b: b, n: 1)
`,
		},
		{
			// An element read is no wider than a field read here: both
			// leave the slice where it is.
			name: "a condition reading a source element",
			fn:   "pack",
			source: aggregateParameterTransferPairV1 + `
func pack(a: []i32, b: []u8) -> Pair:
    if b[0] == 7:
        return Pair(a: a, b: b, n: 1)
    return Pair(a: a, b: b, n: 0)
`,
		},
		{
			// An `else` arm is walked like a `then` arm.
			name: "a branch with both arms returning",
			fn:   "pack",
			source: aggregateParameterTransferPairV1 + `
func pack(a: []i32, b: []u8, n: Int) -> Pair:
    if n < 1:
        return Pair(a: a, b: b, n: 0)
    else:
        return Pair(a: a, b: b, n: n)
`,
		},
		{
			// Nesting is not a new rule; it falls out of walking arms with
			// the same admits.
			name: "nested branches",
			fn:   "pack",
			source: aggregateParameterTransferPairV1 + `
func pack(a: []i32, b: []u8, n: Int) -> Pair:
    if n < 1:
        if b.len < 1:
            return Pair(a: a, b: b, n: 0)
        return Pair(a: a, b: b, n: 1)
    return Pair(a: a, b: b, n: n)
`,
		},
		{
			// The second widening: the aggregate arrives from a call and is
			// returned. This frame writes no literal of its own.
			name: "a producer call bound and returned",
			fn:   "build",
			source: aggregateBranchingCatalogV1 + `
func build(words: []i32, bytes: []u8) -> Cat:
    var cat: Cat = cat_empty(words, bytes, 7)
    return cat
`,
		},
		{
			// The same producer call standing in the return itself.
			name: "a producer call returned directly",
			fn:   "build",
			source: aggregateBranchingCatalogV1 + `
func build(words: []i32, bytes: []u8) -> Cat:
    return cat_empty(words, bytes, 7)
`,
		},
		{
			// Both widenings together, which is the reduced `catalog_build`:
			// a producer call, a branch on a source read, and a second
			// producer call on the other path.
			name: "a branch between two producer calls",
			fn:   "build",
			source: aggregateBranchingCatalogV1 + `
func build(words: []i32, bytes: []u8) -> Cat:
    var cat: Cat = cat_empty(words, bytes, 7)
    if bytes.len < 96:
        return cat_empty(words, bytes, 0)
    return cat
`,
		},
		{
			// The third widening: the aggregate handed to a filler that
			// writes through it and hands nothing out. `catalog_append` is
			// `inout`, which is not `consume`, so the aggregate is still
			// this frame's when the return comes.
			name: "the aggregate handed to an inout filler",
			fn:   "build",
			source: aggregateBranchingCatalogV1 + `
func build(words: []i32, bytes: []u8) -> Cat:
    var cat: Cat = cat_empty(words, bytes, 7)
    if bytes.len < 96:
        return cat_empty(words, bytes, 0)
    let _first: Int = cat_append(cat, 1)
    let _second: Int = cat_append(cat, 2)
    return cat
`,
		},
		{
			// A `while` counting in front of the literal, the twin of
			// the counting `for` above. Nothing inside it may mention
			// a source, so both slices are still in hand when the
			// literal takes them.
			name: "a while loop counting before the literal",
			fn:   "pack",
			source: aggregateParameterTransferPairV1 + `
func pack(a: []i32, b: []u8, n: Int) -> Pair:
    var i: Int = 0
    while i < n:
        i = i + 1
    return Pair(a: a, b: b, n: i)
`,
		},
		{
			// lib.core.text.model_init, the shape 24 corpus rows stop
			// at: the struct bound to a local, a scalar written into
			// one of its own fields on a giving-up path, and a header
			// zeroed inside the allocation it carries.
			name: "a scalar field and an element written through the local",
			fn:   "pack",
			source: aggregateParameterTransferPairV1 + `
func pack(a: []i32, b: []u8, n: Int) -> Pair:
    var pair: Pair = Pair(a: a, b: b, n: n)
    if n <= 0:
        pair.n = -1
        return pair
    var i: Int = 0
    while i < 4:
        pair.a[i] = 0
        i = i + 1
    return pair
`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			if !aggregateParameterTransferHolds(t, test.source, test.fn) {
				t.Fatal("the predicate refused a shape this slice admits")
			}
		})
	}
}

// Where each widening stops. Every row was measured before it was written.
//
// Three shapes that would belong here have no row, because the checker refuses
// them before any release proof runs, and a table row for them would pass for
// the wrong reason. Each was measured:
//
//   - a producer that takes a source as `borrow` and packs it -- "aggregate
//     'Cat' contains borrowed slice field 'bytes' that cannot escape through
//     owned return". The predicate refuses it a second time so the two never
//     disagree, which is the whole reason the `borrow` check is written into
//     admitsProducerCall.
//   - the aggregate handed to a `consume` parameter and then returned --
//     "cannot use consumed value 'cat.bytes'". Same relationship: the
//     predicate refuses it too, and the checker gets there first.
//   - an index store through a source parameter -- "cannot assign to val 'b'".
//     A source is not a variable, so the read-only carve-out for conditions
//     could not have been widened into a write even by accident.
//
// One parser limitation surfaced while writing these and is unrelated to the
// slice: `for i in 0..<n:` with an identifier upper bound does not parse
// ("expected :, got =" on the following line). A literal bound does. Every
// counting loop in these tables therefore counts to a literal.
func checkPriorAggregateParameterTransferRefusesAWiderPassThrough(t *testing.T) {
	for _, test := range []struct {
		name   string
		source string
		fn     string
	}{
		{
			// A bare source in a condition is a mention that could move it,
			// and it is refused wherever it stands. Only a read through it
			// is admitted.
			name: "a bare source inside a condition",
			fn:   "pack",
			source: aggregateParameterTransferPairV1 + `
func width(b: []u8) -> Int:
    return b.len

func pack(a: []i32, b: []u8) -> Pair:
    if width(b) < 1:
        return Pair(a: a, b: b, n: 0)
    return Pair(a: a, b: b, n: 1)
`,
		},
		{
			// Installing an allocation born here into an owned field
			// would strand the slice the field held and put a local
			// allocation inside a struct that escapes -- the measured
			// segfault this whole proof is drawn around.
			//
			// admitsAssign carries a field-type guard for it, and that
			// guard is redundant today: isInert refuses the value
			// first, because a call whose result carries an owned
			// allocation slice is not an inert value. Removing the
			// guard alone leaves this row passing; removing the guard
			// *and* the value rule flips it, which is how the row was
			// shown not to be vacuous. The guard stays because it is
			// the rule the argument rests on, not because anything
			// reaches it.
			name: "an allocation installed into an owned field",
			fn:   "pack",
			source: aggregateParameterTransferPairV1 + `
func pack(a: []i32, b: []u8) -> Pair
uses alloc, mem:
    var pair: Pair = Pair(a: a, b: b, n: 0)
    pair.a = core.make_i32(4)
    return pair
`,
		},
		{
			// Reading back through the local would be as harmless as
			// writing into it, but nothing measured asks for it, so it
			// keeps this row until something does.
			name: "a scalar field read back through the local",
			fn:   "pack",
			source: aggregateParameterTransferPairV1 + `
func pack(a: []i32, b: []u8, n: Int) -> Pair:
    var pair: Pair = Pair(a: a, b: b, n: n)
    let seen: Int = pair.n
    if seen < 0:
        return pair
    return pair
`,
		},
		{
			// A return inside a `while` is refused for the reason a
			// return inside a counting loop is: the struct would be
			// carried out on some iterations only.
			name: "a return inside a while loop",
			fn:   "pack",
			source: aggregateParameterTransferPairV1 + `
func pack(a: []i32, b: []u8, n: Int) -> Pair:
    var i: Int = 0
    while i < n:
        i = i + 1
        return Pair(a: a, b: b, n: i)
    return Pair(a: a, b: b, n: 0)
`,
		},
		{
			// A return inside a counting loop stays refused: the loop may
			// run zero times, so the struct is built on some paths only.
			name: "a return inside a counting loop",
			fn:   "pack",
			source: aggregateParameterTransferPairV1 + `
func pack(a: []i32, b: []u8, n: Int) -> Pair:
    var seen: Int = 0
    for i in 0..<3:
        seen = seen + i
        return Pair(a: a, b: b, n: seen)
    return Pair(a: a, b: b, n: 0)
`,
		},
		{
			// The producer has to take every source. One left behind would
			// be this frame's to account for, which is a different proof.
			name: "a producer call missing a source",
			fn:   "build",
			source: aggregateBranchingCatalogV1 + `
func cat_half(words: []i32, tag: Int) -> Cat
uses alloc, mem:
    return Cat(words: words, bytes: core.make_u8(1), count: tag)

func build(words: []i32, bytes: []u8) -> Cat
uses alloc, mem:
    return cat_half(words, 7)
`,
		},
		{
			// Two release-bearing locals of the return type. Only one may be
			// the aggregate this frame speaks for.
			name: "two aggregate locals",
			fn:   "build",
			source: aggregateBranchingCatalogV1 + `
func build(words: []i32, bytes: []u8) -> Cat:
    var first: Cat = cat_empty(words, bytes, 7)
    var second: Cat = cat_empty(words, bytes, 8)
    return second
`,
		},
		{
			// A callee that hands the aggregate back inside another
			// allocation-bearing value could repack the slices into a second
			// escaping struct, which this proof knows nothing about.
			name: "the aggregate handed to a repacking callee",
			fn:   "build",
			source: aggregateBranchingCatalogV1 + `
func cat_again(cat: inout Cat) -> Cat:
    return Cat(words: cat.words, bytes: cat.bytes, count: 0)

func build(words: []i32, bytes: []u8) -> Cat:
    var cat: Cat = cat_empty(words, bytes, 7)
    let _copy: Cat = cat_again(cat)
    return cat
`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			if aggregateParameterTransferHolds(t, test.source, test.fn) {
				t.Fatal("the predicate admitted a shape it cannot prove")
			}
		})
	}
}

// aggregateConsumeSinkHolds asks the sink proof about one function of a
// program the checker has already accepted.
//
// The whole program is checked, not just the one declaration, because the
// proof reads signatures other than its own: whether a callee consumes what
// it is handed is a question about that callee's signature, and a proof
// answered from a half-built table would not be the one the checker runs.
func aggregateConsumeSinkHolds(
	t *testing.T,
	source string,
	name string,
) bool {
	t.Helper()
	fn, checked := cleanupOnlyFuncDecl(
		t,
		source+aggregateParameterTransferMainV1,
		name,
	)
	sig, ok := checked.FuncSigs[fn.Name]
	if !ok {
		t.Fatalf("no signature for %q", fn.Name)
	}
	return functionHasCanonicalAggregateConsumeSinkV1(
		fn.Decl,
		sig,
		checked.FuncSigs,
		checked.Types,
		fn.Module,
		fn.Imports,
	)
}

func checkPriorAggregateConsumeSinkAcceptsAHandedOverStruct(t *testing.T) {
	for _, test := range []struct {
		name   string
		source string
	}{
		{
			// `lib.core.surface.present` in miniature, and the shape the
			// whole slice is for: the struct arrives by `consume`, the frame
			// reads it, and the allocation inside it dies with the frame.
			name: "a consumed struct read through its fields",
			source: aggregateParameterTransferBoxV1 + `
func present(box: consume Box) -> Int:
    return box.words[0] + box.count
`,
		},
		{
			// Reading the scalar field alone is still the same shape. The
			// allocation is never named here, and it is still this frame's to
			// release at the exit.
			name: "a consumed struct read through its scalar field only",
			source: aggregateParameterTransferBoxV1 + `
func present(box: consume Box) -> Int:
    return box.count
`,
		},
		{
			// A scalar local off a field is an ordinary read, and several
			// exits are not in play: the frame still has exactly one.
			name: "a scalar local bound from a field",
			source: aggregateParameterTransferBoxV1 + `
func present(box: consume Box) -> Int:
    let first: Int = box.words[0]
    let total: Int = first + box.count
    return total
`,
		},
		{
			// The owned field may stand whole as an argument to a callee that
			// leaves it here. That is a read through a helper, and the claim
			// does not move: it is still retired at this frame's exit.
			name: "the owned field is handed to a borrowing callee",
			source: aggregateParameterTransferBoxV1 + `
func peek(words: borrow []i32) -> Int:
    return words[0]

func present(box: consume Box) -> Int:
    return peek(box.words)
`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			if !aggregateConsumeSinkHolds(t, test.source, "present") {
				t.Fatal("predicate refused a consumed struct")
			}
		})
	}
}

// TestAggregateConsumeSinkRefusals covers the shapes this proof is what
// refuses. Three of its documented refusals are not rows here because the
// checker stops those programs before any release proof runs: handing the
// owned field to a second consumer and dropping it both need owned allocation
// authority the field does not have, and returning it wants `-> borrow` or a
// copy. Those branches stay in the proof as the closed door they are, but a
// row for them would measure the checker rather than the proof.
func checkPriorAggregateConsumeSinkRefusals(t *testing.T) {
	for _, test := range []struct {
		name   string
		source string
	}{
		{
			// A borrowed struct was never transferred, so this frame owes it
			// no release and the non-owning frame proof is the one that
			// speaks for it.
			name: "the struct is borrowed rather than consumed",
			source: aggregateParameterTransferBoxV1 + `
func present(box: borrow Box) -> Int:
    return box.count
`,
		},
		{
			// Two owned allocation slices inside one value, and a signature
			// carries one release descriptor per parameter -- so there would
			// be nothing to name the second claim with.
			name: "the struct carries two owned fields",
			source: aggregateParameterTransferPairV1 + `
func present(pair: consume Pair) -> Int:
    return pair.a[0] + pair.n
`,
		},
		{
			// Binding the owned field to a local of its own gives the
			// allocation a second name, and the plan retires one of them.
			name: "the owned field is bound to a local",
			source: aggregateParameterTransferBoxV1 + `
func present(box: consume Box) -> Int:
    let words: []i32 = box.words
    return words[0]
`,
		},
		{
			// Branching gives the frame more than one exit, and which one
			// released the allocation is a coverage question this proof does
			// not answer.
			name: "the frame branches",
			source: aggregateParameterTransferBoxV1 + `
func present(box: consume Box) -> Int:
    if box.count > 0:
        return box.words[0]
    return 0
`,
		},
		{
			// An allocation of the frame's own is a second claim with a
			// lifetime of its own, which this proof does not track.
			name: "the frame allocates as well",
			source: aggregateParameterTransferBoxV1 + `
func present(box: consume Box) -> Int
uses alloc, mem:
    var mine: []i32 = core.make_i32(2)
    return box.count + mine[0]
`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			if aggregateConsumeSinkHolds(t, test.source, "present") {
				t.Fatal("predicate accepted a shape outside the carve-out")
			}
		})
	}
}

// The twenty-third slice let an enum be the aggregate. Until it, this proof
// only knew the struct: a set of named fields, one of them holding the owned
// allocation slice, all of them present at once. An enum holds one case at a
// time, so the allocation is reachable only through the arm that matched it,
// and the name it is reachable under is invented by that arm.
//
// That is the whole of the difference, and it splits into two obligations the
// tables below pin separately. The construction has to be narrow enough that
// there is exactly one place the allocation can be: one case carrying exactly
// one owned slice, filled from a local this scan already follows. And the
// `match` has to bind that payload under a name no other rule has claimed, so
// the read-only walk can hold the binding to the same element-read bar an
// aggregate field is held to.
//
// A `match` is control flow, so every program here is also judged by the rule
// the twentieth slice wrote: with control flow present the body is admitted
// only in the shape the PLIR cleanup-only verifier can follow too. That is why
// `payload[i]` is an acceptance row below and `payload.len` is a refusal.

// aggregateEnumStoreV1 is the enum every program here is about: one case
// carrying the allocation, one case carrying nothing.
const aggregateEnumStoreV1 = `
enum Buffer:
    case bytes([]u8)
    case empty
`

func checkPriorAggregateReleaseLifecycleAcceptsAnEnumPayload(t *testing.T) {
	for _, test := range []struct {
		name   string
		source string
	}{
		{
			// examples/microservices/memory/slices/
			// memory_slice_enum_service.tetra reduced to its shape, and the
			// corpus row this slice exists for. Measured: this program
			// builds on both lanes and exits zero.
			name: "the payload read through the arm binding",
			source: aggregateEnumStoreV1 + `
func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(3)
    raw[0] = 7
    raw[1] = 14
    raw[2] = 21
    let box: Buffer = Buffer.bytes(raw)
    match box:
    case Buffer.bytes(payload):
        let total: Int = payload[0] + payload[1] + payload[2]
        if total == 42:
            return 0
        return total
    case Buffer.empty:
        return 99
`,
		},
		{
			// The arm may bind the payload and never read it. The binding
			// still has to be judged, because a name that reaches no read
			// here could reach one in a later statement.
			name: "the arm binding never read",
			source: aggregateEnumStoreV1 + `
func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(3)
    raw[0] = 7
    let box: Buffer = Buffer.bytes(raw)
    match box:
    case Buffer.bytes(payload):
        return 0
    case Buffer.empty:
        return 99
`,
		},
		{
			// No `match` at all. The enum is built and dropped by the plan,
			// which is the flat case the fifteenth slice proved for a struct.
			name: "the enum built and never matched",
			source: aggregateEnumStoreV1 + `
func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(3)
    raw[0] = 7
    let box: Buffer = Buffer.bytes(raw)
    return 0
`,
		},
		{
			// A default arm binds nothing, so there is no alias to judge.
			name: "a default arm beside the owned case",
			source: aggregateEnumStoreV1 + `
func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(3)
    raw[0] = 7
    let box: Buffer = Buffer.bytes(raw)
    match box:
    case Buffer.bytes(payload):
        return payload[0] - 7
    case _:
        return 99
`,
		},
		{
			// The `match` may sit under a branch. The twentieth slice already
			// admitted nesting; this row only confirms the new arm does not
			// undo it.
			name: "the match nested in a branch",
			source: aggregateEnumStoreV1 + `
func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(3)
    raw[0] = 7
    let box: Buffer = Buffer.bytes(raw)
    if raw.len == 3:
        match box:
        case Buffer.bytes(payload):
            return payload[0] - 7
        case Buffer.empty:
            return 98
    return 99
`,
		},
		{
			// The carrying case need not be written first. The scan finds it
			// by what it carries, not by its ordinal.
			name: "the owned case declared second",
			source: `
enum Buffer:
    case empty
    case bytes([]u8)
` + `
func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(3)
    raw[0] = 7
    let box: Buffer = Buffer.bytes(raw)
    match box:
    case Buffer.empty:
        return 99
    case Buffer.bytes(payload):
        return payload[0] - 7
`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			if !aggregateControlFlowHolds(t, test.source) {
				t.Fatal("the predicate refused a shape this slice admits")
			}
		})
	}
}

// Each refusal below was measured against the compiler before it became a row:
// every one of these programs is still quarantined as `aggregate transfer` on
// the v2 lane, so nothing here is a refusal this table invented.
//
// One shape is missing on purpose. A store through the arm binding --
// `payload[0] = 9` -- never reaches any release proof: the checker refuses it
// first with "cannot assign to val 'payload'", because a match binding is not a
// variable. There is no program to put in this table for it.
func checkPriorAggregateReleaseLifecycleRefusesAWiderEnumPayload(t *testing.T) {
	for _, test := range []struct {
		name   string
		source string
	}{
		{
			// Two cases carrying an allocation means two places the owner
			// could be, and the arm that did not match holds the other. This
			// scan follows one payload, so it follows none of these.
			name: "two cases carrying an allocation",
			source: `
enum Buffer:
    case first([]u8)
    case second([]u8)

func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(3)
    raw[0] = 7
    let box: Buffer = Buffer.first(raw)
    match box:
    case Buffer.first(payload):
        return payload[0] - 7
    case Buffer.second(other):
        return 99
`,
		},
		{
			// One case, two payloads: the arm binds two names and only one of
			// them is the owner. Telling them apart is a rule this scan does
			// not have.
			name: "one case carrying two allocations",
			source: `
enum Buffer:
    case pair([]u8, []u8)
    case empty

func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(3)
    var two: []u8 = core.make_u8(3)
    raw[0] = 7
    let box: Buffer = Buffer.pair(raw, two)
    match box:
    case Buffer.pair(a, b):
        return a[0] - 7
    case Buffer.empty:
        return 99
`,
		},
		{
			// A payload that merely contains an owned slice is a second
			// aggregate inside the first. The arm would bind the struct, not
			// the allocation, and the element read would be two hops deep.
			name: "a payload that only contains an allocation",
			source: `
struct Inner:
    bytes: []u8

enum Buffer:
    case wrapped(Inner)
    case empty

func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(3)
    raw[0] = 7
    let inner: Inner = Inner(bytes: raw)
    let box: Buffer = Buffer.wrapped(inner)
    match box:
    case Buffer.wrapped(w):
        return 0
    case Buffer.empty:
        return 99
`,
		},
		{
			// The payload has to come from a local this scan already follows.
			// An allocation made in the argument position is born and handed
			// over in one step, with no name to plan a release against.
			name: "the payload filled by a call",
			source: aggregateEnumStoreV1 + `
func main() -> Int
uses alloc, mem:
    let box: Buffer = Buffer.bytes(core.make_u8(3))
    match box:
    case Buffer.bytes(payload):
        return payload[0]
    case Buffer.empty:
        return 99
`,
		},
		{
			// `payload.len` is a field read, which is wider than an element
			// read: it reaches the verifier as a path rooted at a name PLIR
			// cannot follow. With control flow present the narrow shape is
			// the only one admitted.
			name: "a wide read through the arm binding",
			source: aggregateEnumStoreV1 + `
func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(3)
    raw[0] = 7
    let box: Buffer = Buffer.bytes(raw)
    match box:
    case Buffer.bytes(payload):
        return payload.len - 3
    case Buffer.empty:
        return 99
`,
		},
		{
			// Handing the binding to a callee moves the whole slice across a
			// call boundary. Whether the callee keeps it is a question the
			// aggregate scan answers for a struct field and not for an arm
			// binding, so the binding is refused outright.
			name: "the arm binding handed to a callee",
			source: aggregateEnumStoreV1 + `
func first(view: []u8) -> Int:
    return view[0]

func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(3)
    raw[0] = 7
    let box: Buffer = Buffer.bytes(raw)
    match box:
    case Buffer.bytes(payload):
        return first(payload) - 7
    case Buffer.empty:
        return 99
`,
		},
		{
			// An arm on a case other than the carrying one may test, but not
			// bind: a name bound there is a payload of a different shape, and
			// this scan has no rule for it.
			name: "an arm that binds on another case",
			source: `
enum Buffer:
    case bytes([]u8)
    case n(Int)

func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(3)
    raw[0] = 7
    let box: Buffer = Buffer.bytes(raw)
    match box:
    case Buffer.bytes(payload):
        return payload[0] - 7
    case Buffer.n(v):
        return v
`,
		},
		{
			// A second name for the payload is a second alias, and the plan
			// releases the owner once. The bare mention on the right of the
			// `let` is what the read-only walk refuses.
			name: "the arm binding aliased into a local",
			source: aggregateEnumStoreV1 + `
func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(3)
    raw[0] = 7
    let box: Buffer = Buffer.bytes(raw)
    match box:
    case Buffer.bytes(payload):
        let alias: []u8 = payload
        return alias[0] - 7
    case Buffer.empty:
        return 99
`,
		},
		{
			// An explicit `drop` beside a planned release is the shape the
			// twentieth slice already refused for a struct, and an enum
			// changes nothing about it: the owner would be freed twice.
			name: "an explicit drop beside the match",
			source: aggregateEnumStoreV1 + `
func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(3)
    raw[0] = 7
    let box: Buffer = Buffer.bytes(raw)
    match box:
    case Buffer.bytes(payload):
        drop(raw)
        return payload[0] - 7
    case Buffer.empty:
        return 99
`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			if aggregateControlFlowHolds(t, test.source) {
				t.Fatal("the predicate admitted a shape it cannot prove")
			}
		})
	}
}

// An enum that carries no allocation is not an aggregate at all, and this proof
// has nothing to say about it. Measured: the program below builds on both lanes
// anyway, because the owner beside the enum is an ordinary top-level owner and
// the cleanup-only proof is what carries it. The row is here so that boundary
// is written down rather than guessed at: the `match` arm binding `v` is not a
// payload this scan tracks, and the enum local is not one either.
func checkPriorAggregateReleaseLifecycleLeavesAPayloadFreeEnumToCleanupOnly(t *testing.T) {
	const source = `
enum Tag:
    case n(Int)
    case empty

func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(3)
    raw[0] = 7
    let t: Tag = Tag.n(3)
    match t:
    case Tag.n(v):
        return raw[0] + v - 10
    case Tag.empty:
        return 99
`
	if aggregateControlFlowHolds(t, source) {
		t.Fatal("the aggregate proof claimed a function with no aggregate")
	}
	if !cleanupOnlyHolds(t, source) {
		t.Fatal("no proof carries the owner, yet the program builds")
	}
}

// The aggregate escape is the one transfer the sibling proofs could not
// speak for: an allocation born in this frame, packed into a flat struct
// and handed back inside it. Every other aggregate proof rests on the
// allocation having been born somewhere else, so none of them could say
// what happens to a claim this frame created and then gave away.
//
// The tables below pin both halves of that claim. What is admitted is a
// frame whose every allocation leaves inside the returned literal, so the
// frame keeps no release at all; what is refused is every shape where the
// frame would still hold one, or where a second claimant could appear.
//
// `lib.core.surface.begin_frame` is the corpus site, and the first row of
// the acceptance table is that function with its scalars cut away.

// aggregateEscapeMainV1 gives every program below an entry point. None of
// these tests says anything about it.
const aggregateEscapeMainV1 = `
func main() -> Int:
    return 0
`

// aggregateEscapeBoxV1 is the returned aggregate: one owned allocation
// slice field, which is the shape a single return release descriptor can
// describe.
const aggregateEscapeBoxV1 = `
struct Box:
    bytes: []u8
`

// aggregateEscapeHolds asks the proof the way the seed asks it.
func aggregateEscapeHolds(t *testing.T, source, name string) bool {
	t.Helper()
	fn, checked := cleanupOnlyFuncDecl(
		t,
		source+aggregateEscapeMainV1,
		name,
	)
	sig, ok := checked.FuncSigs[fn.Name]
	if !ok {
		t.Fatalf("no signature for %q", fn.Name)
	}
	return functionHasCanonicalAggregateEscapeV1(
		fn.Decl,
		sig,
		checked.FuncSigs,
		checked.Types,
		fn.Module,
		fn.Imports,
	)
}

func checkPriorAggregateEscapeAdmitsTheAllocationItHandsOut(t *testing.T) {
	for _, test := range []struct {
		name   string
		target string
		source string
	}{
		{
			// lib.core.surface.begin_frame with its scalar fields
			// cut away: allocate, fill, pack, return. Measured:
			// this exact program builds and exits zero on both
			// lanes.
			name:   "an allocation bound to a local and packed out",
			target: "make_box",
			source: aggregateEscapeBoxV1 + `
func make_box() -> Box
uses alloc, mem:
    var raw: []u8 = core.make_u8(2)
    raw[0] = 42
    return Box(bytes: raw)
`,
		},
		{
			// The scalar fields put back. They carry no claim, so
			// they are judged only on mentioning no allocation.
			name:   "a scalar field beside the owned one",
			target: "make_box",
			source: `
struct Box:
    bytes: []u8
    n: Int

func make_box() -> Box
uses alloc, mem:
    var raw: []u8 = core.make_u8(2)
    raw[0] = 42
    return Box(bytes: raw, n: 2)
`,
		},
		{
			// A borrowed slice parameter carries no claim in, and
			// cannot reach the owned field, so reading one is as
			// harmless as reading a scalar.
			name:   "a borrowed slice parameter read along the way",
			target: "sized",
			source: aggregateEscapeBoxV1 + `
func sized(xs: borrow []u8) -> Box
uses alloc, mem:
    let width: Int = xs[0] + 1
    var raw: []u8 = core.make_u8(width)
    raw[0] = xs[0]
    return Box(bytes: raw)
`,
		},
		{
			// An aggregate parameter holding nothing owned is a
			// plain value; begin_frame takes its Surface this way.
			name:   "a borrowed aggregate holding no allocation",
			target: "frame_of",
			source: `
struct Screen:
    width: Int
    height: Int

struct Box:
    bytes: []u8
    stride: Int

func frame_of(screen: borrow Screen) -> Box
uses alloc, mem:
    let stride: Int = screen.width * 4
    var raw: []u8 = core.make_u8(stride * screen.height)
    raw[0] = 0
    return Box(bytes: raw, stride: stride)
`,
		},
		{
			// lib.core.block.tree_init: clamp the argument, then
			// allocate on the path that always runs and hand the
			// result out at the one exit. The branch holds neither
			// the birth nor the exit, which is the whole condition.
			name:   "a guard before the allocation",
			target: "make_box",
			source: aggregateEscapeBoxV1 + `
func make_box(capacity: Int) -> Box
uses alloc, mem:
    var safe: Int = capacity
    if safe < 0:
        safe = 0
    var raw: []u8 = core.make_u8(safe)
    return Box(bytes: raw)
`,
		},
		{
			// An arm that fills the allocation moves nothing. The
			// owner is the same one on both edges out of the join.
			name:   "a branch filling the allocation",
			target: "make_box",
			source: aggregateEscapeBoxV1 + `
func make_box(flag: Bool) -> Box
uses alloc, mem:
    var raw: []u8 = core.make_u8(2)
    if flag:
        raw[0] = 42
    return Box(bytes: raw)
`,
		},
		{
			// The same for a loop, which is the ordinary way an
			// allocation gets filled before it is handed out.
			name:   "a loop filling the allocation",
			target: "make_box",
			source: aggregateEscapeBoxV1 + `
func make_box() -> Box
uses alloc, mem:
    var raw: []u8 = core.make_u8(2)
    var index: Int = 0
    while index < 2:
        raw[index] = 1
        index = index + 1
    return Box(bytes: raw)
`,
		},
		{
			// A for range over something that is not the owner is
			// control flow the walk steps through, nothing more.
			name:   "a for range over a borrowed slice",
			target: "make_box",
			source: aggregateEscapeBoxV1 + `
func make_box(src: borrow []u8) -> Box
uses alloc, mem:
    var raw: []u8 = core.make_u8(2)
    var total: Int = 0
    for v in src:
        total = total + v
    raw[0] = total
    return Box(bytes: raw)
`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			if !aggregateEscapeHolds(t, test.source, test.target) {
				t.Fatalf("aggregate escape refused")
			}
		})
	}
}

func checkPriorAggregateEscapeRefusesEverythingElse(t *testing.T) {
	for _, test := range []struct {
		name   string
		target string
		source string
	}{
		{
			// A second allocation stays behind, so the frame does
			// hold a release -- the one thing this proof says it
			// has none of.
			name:   "an allocation the return does not carry out",
			target: "make_box",
			source: aggregateEscapeBoxV1 + `
func make_box() -> Box
uses alloc, mem:
    var raw: []u8 = core.make_u8(2)
    var scratch: []u8 = core.make_u8(2)
    scratch[0] = 1
    raw[0] = 42
    return Box(bytes: raw)
`,
		},
		{
			// The escape is recorded at exits, and a literal bound
			// to a local moves its owners one statement earlier
			// than that. This spelling stays quarantined.
			name:   "the literal bound to a local first",
			target: "make_box",
			source: aggregateEscapeBoxV1 + `
func make_box() -> Box
uses alloc, mem:
    var raw: []u8 = core.make_u8(2)
    raw[0] = 42
    let box: Box = Box(bytes: raw)
    return box
`,
		},
		{
			// Two exits handing out two different allocations is
			// what the nested guard is for. The accounting is
			// flow-insensitive, so it sees two births and two
			// escapes and balances, while at run time each path
			// leaks whichever one it did not carry.
			name:   "two exits each handing out its own allocation",
			target: "make_box",
			source: aggregateEscapeBoxV1 + `
func make_box(flag: Bool) -> Box
uses alloc, mem:
    var a: []u8 = core.make_u8(2)
    var b: []u8 = core.make_u8(4)
    if flag:
        return Box(bytes: a)
    return Box(bytes: b)
`,
		},
		{
			// The same two exits over one allocation. The escaped
			// bookkeeping refuses this one as well, by seeing the
			// second hand-off of a value already handed out.
			name:   "an exit inside a branch",
			target: "make_box",
			source: aggregateEscapeBoxV1 + `
func make_box(flag: Bool) -> Box
uses alloc, mem:
    var raw: []u8 = core.make_u8(2)
    if flag:
        return Box(bytes: raw)
    return Box(bytes: raw)
`,
		},
		{
			// A birth inside a loop happens once per iteration and
			// leaves every allocation but the last with nothing
			// that ends it. Measured: a local born in an arm or a
			// body is out of scope after it ("identifier 'raw' is
			// out of scope"), so no such birth can reach the exit,
			// and the escaped bookkeeping refuses this shape too.
			name:   "a birth inside a loop",
			target: "make_box",
			source: aggregateEscapeBoxV1 + `
func make_box() -> Box
uses alloc, mem:
    var raw: []u8 = core.make_u8(2)
    var index: Int = 0
    while index < 2:
        var scratch: []u8 = core.make_u8(2)
        index = index + 1
    return Box(bytes: raw)
`,
		},
		{
			// Iterating the owner hands the loop a view of it, and
			// what that view may do is a separate argument from
			// the one this proof makes.
			name:   "a for range over the born allocation",
			target: "make_box",
			source: aggregateEscapeBoxV1 + `
func make_box() -> Box
uses alloc, mem:
    var raw: []u8 = core.make_u8(2)
    var total: Int = 0
    for v in raw:
        total = total + v
    return Box(bytes: raw)
`,
		},
		{
			// A frame that releases and transfers the same
			// allocation is two claimants on one owner.
			name:   "a drop of a second allocation",
			target: "make_box",
			source: aggregateEscapeBoxV1 + `
func make_box() -> Box
uses alloc, mem:
    var scratch: []u8 = core.make_u8(2)
    drop(scratch)
    var raw: []u8 = core.make_u8(2)
    raw[0] = 42
    return Box(bytes: raw)
`,
		},
		{
			// An owned slice parameter arrives with a claim this
			// frame would have to answer for. That is the
			// parameter transfer proof's shape, not this one.
			name:   "an owned slice parameter",
			target: "wrap",
			source: aggregateEscapeBoxV1 + `
func wrap(xs: []u8) -> Box
uses alloc, mem:
    var raw: []u8 = core.make_u8(2)
    raw[0] = xs[0]
    return Box(bytes: raw)
`,
		},
		{
			// An aggregate carrying owned slices arrives whole and
			// is a different proof again.
			name:   "an aggregate parameter carrying an allocation",
			target: "rebox",
			source: aggregateEscapeBoxV1 + `
func rebox(other: borrow Box) -> Box
uses alloc, mem:
    var raw: []u8 = core.make_u8(2)
    raw[0] = other.bytes[0]
    return Box(bytes: raw)
`,
		},
		{
			// A signature carries one return release descriptor,
			// so a frame handing back two allocations inside one
			// value has nothing to name the second with.
			name:   "two owned fields in the returned struct",
			target: "make_pair",
			source: `
struct Pair:
    left: []u8
    right: []u8

func make_pair() -> Pair
uses alloc, mem:
    var a: []u8 = core.make_u8(2)
    var b: []u8 = core.make_u8(2)
    a[0] = 1
    b[0] = 2
    return Pair(left: a, right: b)
`,
		},
		{
			// Every born local has exactly one use that moves it:
			// the field it fills. A read leaves a second mention
			// the escape cannot account for.
			name:   "the born allocation read before it leaves",
			target: "make_box",
			source: `
struct Box:
    bytes: []u8
    n: Int

func make_box() -> Box
uses alloc, mem:
    var raw: []u8 = core.make_u8(2)
    raw[0] = 42
    let first: Int = raw[0]
    return Box(bytes: raw, n: first)
`,
		},
		{
			// A builtin allocation written straight into the field
			// has no local to name it, and the cleanup plan records
			// the escape by retiring the owner a field names.
			// Measured: this program fails lowering with
			// "unplanned release birth".
			name:   "a builtin allocation in the field position",
			target: "make_box",
			source: aggregateEscapeBoxV1 + `
func make_box() -> Box
uses alloc, mem:
    return Box(bytes: core.make_u8(2))
`,
		},
		{
			// A transferring helper in the field position is the
			// same gap, and fails lowering with the aggregate
			// transfer quarantine itself.
			name:   "a transferring helper in the field position",
			target: "make_box",
			source: aggregateEscapeBoxV1 + `
func make_raw() -> []u8
uses alloc, mem:
    var raw: []u8 = core.make_u8(2)
    raw[0] = 42
    return raw

func make_box() -> Box
uses alloc, mem:
    return Box(bytes: make_raw())
`,
		},
		{
			// Nothing was born here, so there is no claim to hand
			// over and no reason for this carve-out to speak.
			name:   "a struct built out of scalars only",
			target: "span_of",
			source: `
struct Span:
    lo: Int
    hi: Int

func span_of(width: Int) -> Span:
    return Span(lo: 0, hi: width)
`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			if aggregateEscapeHolds(t, test.source, test.target) {
				t.Fatalf("aggregate escape admitted")
			}
		})
	}
}

// The seed and the checker have to agree, because the seed decides what the
// signature advertises and the checker decides whether the body may be
// lowered. A frame admitted by the checker whose signature advertises no
// claim is the one shape that must never exist: its callers cannot adopt
// what it hands out, so they stay quarantined and the build fails with no
// diagnostic naming the cause.
func checkPriorAggregateEscapeQuarantineFollowsTheSeededDescriptor(t *testing.T) {
	for _, test := range []struct {
		name   string
		target string
		source string
		want   bool
	}{
		{
			name:   "the admitted producer advertises its claim",
			target: "make_box",
			want:   true,
			source: aggregateEscapeBoxV1 + `
func make_box() -> Box
uses alloc, mem:
    var raw: []u8 = core.make_u8(2)
    raw[0] = 42
    return Box(bytes: raw)
`,
		},
		{
			name:   "a returned local advertises its leaves",
			target: "make_box",
			want:   true,
			source: aggregateEscapeBoxV1 + `
func make_box() -> Box
uses alloc, mem:
    var raw: []u8 = core.make_u8(2)
    raw[0] = 42
    let box: Box = Box(bytes: raw)
    return box
`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			fn, checked := cleanupOnlyFuncDecl(
				t,
				test.source+aggregateEscapeMainV1,
				test.target,
			)
			sig, ok := checked.FuncSigs[fn.Name]
			if !ok {
				t.Fatalf("no signature for %q", fn.Name)
			}
			if got := sig.ReturnReleaseDescriptor != nil; got != test.want {
				t.Fatalf("return release descriptor present = %v, want %v",
					got, test.want)
			}
			cleared := functionCanUseReleaseDataflowV1(
				fn.Decl,
				sig,
				checked.FuncSigs,
				checked.Types,
				fn.Module,
				fn.Imports,
				false,
			)
			if cleared != test.want {
				t.Fatalf("quarantine cleared = %v, want %v",
					cleared, test.want)
			}
		})
	}
}

// AggregateEscapeOwnedFieldV1 is read by PLIR as well as by this package: it
// is what names the field a caller adopts its claim under. One owned field
// is the whole contract, so a struct with none and a struct with two are
// both answered the same way.
func checkPriorAggregateEscapeOwnedFieldNamesTheSingleOwnedField(t *testing.T) {
	_, checked := cleanupOnlyFuncDecl(t, `
struct Box:
    bytes: []u8
    n: Int

struct Pair:
    left: []u8
    right: []u8

struct Span:
    lo: Int
    hi: Int
`+aggregateEscapeMainV1, "main")
	for _, test := range []struct {
		typeName  string
		wantField string
		wantType  string
		wantOK    bool
	}{
		{typeName: "Box", wantField: "bytes", wantType: "[]u8", wantOK: true},
		{typeName: "Pair"},
		{typeName: "Span"},
		{typeName: "Int"},
	} {
		t.Run(test.typeName, func(t *testing.T) {
			field, fieldType, ok := AggregateEscapeOwnedFieldV1(
				test.typeName,
				checked.Types,
			)
			if ok != test.wantOK || field != test.wantField ||
				fieldType != test.wantType {
				t.Fatalf("got (%q, %q, %v), want (%q, %q, %v)",
					field, fieldType, ok,
					test.wantField, test.wantType, test.wantOK)
			}
		})
	}
}

// The twenty-second slice: the struct a frame received from a call is put into
// an optional and opened again with `if let`.
//
// The twenty-first slice did this one level in -- an optional *field* inside a
// struct the frame built. This is the same coercion one level out, over the
// whole struct, and it is the shape the three generic box services in the
// corpus are written in:
//
//	let box: Box<[]bool> = wrap(flags)
//	let maybe: Box<[]bool>? = box
//	if let returned = maybe:
//	    ... returned.value[0] ...
//
// Two proofs have to admit it, because the frame both receives an aggregate
// and branches. functionHasCanonicalAggregateCallResultReadV1 clears the
// aggregate marker and functionHasCanonicalCleanupOnlyReleaseLifecycleV1
// clears the control-flow one; a frame that satisfies only one of them is
// still quarantined, which is why both tables below exist.
//
// The load-bearing fact in both is that the optional adds a tag and no
// storage. The carrier names what the struct names, the unwrapped local names
// it again, and the allocation underneath all three is still the one the
// call already spent this frame's owner on. So there is one allocation and
// one release, and what each proof has to enforce is only that none of the
// three names travels anywhere the frame cannot follow.

// aggregateOptionalCarrierPackV1 is the producing half: a pass-through that
// packs an owner into a struct, so every `step` below receives one rather than
// building it.
const aggregateOptionalCarrierPackV1 = aggregateParameterTransferBoxV1 + `
func pack(words: []i32, count: Int) -> Box:
    return Box(words: words, count: count)

func read(box: Box) -> Int:
    return box.count
`

// The receiving half of the aggregate marker: the carrier and the unwrap are
// admitted, and the arm's local reads like the struct it stands for.
func checkPriorAggregateCallResultReadAcceptsAnOptionalCarrier(t *testing.T) {
	for _, test := range []struct {
		name   string
		source string
	}{
		{
			// The corpus shape, with the element read in a condition the
			// way the box services write it.
			name: "the struct carried and unwrapped",
			source: aggregateOptionalCarrierPackV1 + `
func step(n: Int) -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(4)
    words[0] = n
    let box: Box = pack(words, 1)
    let maybe: Box? = box
    if let returned = maybe:
        if returned.words[0] == 7:
            return 0
        return returned.words[0]
    return 99
`,
		},
		{
			// An else arm beside the unwrap. Neither arm can change what
			// the frame owns, because neither may name the owner at all.
			name: "an else arm beside the unwrap",
			source: aggregateOptionalCarrierPackV1 + `
func step(n: Int) -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(4)
    words[0] = n
    let box: Box = pack(words, 1)
    let maybe: Box? = box
    if let returned = maybe:
        return returned.words[0]
    else:
        return 99
`,
		},
		{
			// A scalar local inside the arm is neither a carrier nor an
			// aggregate, so it adds nothing this proof accounts for.
			name: "a scalar local inside the arm",
			source: aggregateOptionalCarrierPackV1 + `
func step(n: Int) -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(4)
    words[0] = n
    let box: Box = pack(words, 1)
    let maybe: Box? = box
    if let returned = maybe:
        let seen: Int = returned.words[0]
        return seen
    return 99
`,
		},
		{
			// The binding handed whole to a callee that does not consume
			// it. Recording the binding in `aggregates` is what puts it
			// under that rule: an unrecorded one would have read as an
			// ordinary local and been passed to a consuming callee too.
			name: "the binding handed to a reader",
			source: aggregateOptionalCarrierPackV1 + `
func step(n: Int) -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(4)
    words[0] = n
    let box: Box = pack(words, 1)
    let maybe: Box? = box
    if let returned = maybe:
        return read(returned)
    return 99
`,
		},
		{
			// A scalar field of the unwrapped local. The binding reads
			// exactly as the aggregate it stands for does -- through a
			// field, and no other way.
			name: "a scalar field of the binding",
			source: aggregateOptionalCarrierPackV1 + `
func step(n: Int) -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(4)
    words[0] = n
    let box: Box = pack(words, 1)
    let maybe: Box? = box
    if let returned = maybe:
        return returned.count
    return 99
`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			if !aggregateCallResultReadHolds(t, test.source, "step") {
				t.Fatal("the call result proof refused a carried struct")
			}
		})
	}
}

func checkPriorAggregateCallResultReadRefusesAWiderCarrier(t *testing.T) {
	for _, test := range []struct {
		name   string
		source string
	}{
		{
			// The optional stands over the owner itself. The tag would sit
			// between the release plan and the birth it anchors on, and the
			// plan retires the name on the right of a `let` whose value is
			// a bare identifier, so the owner would lose its release.
			name: "an optional over the owner",
			source: aggregateOptionalCarrierPackV1 + `
func step(n: Int) -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(4)
    words[0] = n
    let maybe: []i32? = words
    if let held = maybe:
        return held[0]
    return 99
`,
		},
		{
			// An unwrap of something this scan never recorded as a carrier.
			// The binding would be an alias the proof cannot account for,
			// so the whole frame stays behind the marker.
			name: "an unwrap of an untracked optional",
			source: aggregateOptionalCarrierPackV1 + `
func step(n: Int, maybe: Int?) -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(4)
    words[0] = n
    let box: Box = pack(words, 1)
    if let seen = maybe:
        return box.words[0] + seen
    return 99
`,
		},
		{
			// The carrier mentioned as a whole value rather than opened.
			// A second name for the struct is a second path to the
			// allocation, which is what this proof refuses everywhere.
			name: "the carrier read as a whole value",
			source: aggregateOptionalCarrierPackV1 + `
func step(n: Int) -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(4)
    words[0] = n
    let box: Box = pack(words, 1)
    let maybe: Box? = box
    let again: Box? = maybe
    if let returned = again:
        return returned.words[0]
    return 99
`,
		},
		{
			// The binding built into a second struct. A second aggregate
			// over the same allocation is a second path to it.
			name: "the binding built into a second struct",
			source: aggregateOptionalCarrierPackV1 + `
func step(n: Int) -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(4)
    words[0] = n
    let box: Box = pack(words, 1)
    let maybe: Box? = box
    if let returned = maybe:
        let again: Box = Box(words: returned.words, count: 1)
        return again.words[0]
    return 99
`,
		},
		// There is no row here for a binding that shadows the aggregate it
		// stands for: the checker refuses `if let box = maybe` beside a
		// `let box` with "duplicate local 'box'" before any release proof
		// runs. The shadow guard in admitsUnwrap is therefore unreachable
		// from source and stands only against a malformed tree.
	} {
		t.Run(test.name, func(t *testing.T) {
			if aggregateCallResultReadHolds(t, test.source, "step") {
				t.Fatal("the call result proof accepted a wider carrier")
			}
		})
	}
}

// cleanupOnlyCarrierBoxV1 is the cleanup-only side's producing half, written
// against that file's own fixture so the two tables stay independent.
const cleanupOnlyCarrierBoxV1 = cleanupOnlyReceivedBoxV1 + `
func count(box: Box) -> Int:
    return box.value.len
`

// The control-flow half. The same programs have to clear this gate too, and
// what it adds is that the arm's local is held to the received rules rather
// than read as an ordinary scalar.
func checkPriorCleanupOnlyPredicateAcceptsAnOptionalCarrier(t *testing.T) {
	for _, test := range []struct {
		name   string
		source string
	}{
		{
			name: "the struct carried and unwrapped",
			source: cleanupOnlyCarrierBoxV1 + `
func main() -> Int
uses alloc, mem:
    var xs: []u8 = core.make_u8(4)
    xs[0] = 7
    let box: Box = wrap(xs)
    let maybe: Box? = box
    if let returned = maybe:
        if returned.value[0] == 7:
            return 0
        return 1
    return 99
`,
		},
		{
			name: "an else arm beside the unwrap",
			source: cleanupOnlyCarrierBoxV1 + `
func main() -> Int
uses alloc, mem:
    var xs: []u8 = core.make_u8(4)
    xs[0] = 7
    let box: Box = wrap(xs)
    let maybe: Box? = box
    if let returned = maybe:
        return returned.value[0] - 7
    else:
        return 99
`,
		},
		{
			// The binding handed whole to a callee that does not consume
			// it. A non-consuming parameter moves nothing, so the plan's
			// one release at the exits is still the right one -- the same
			// rule the received struct itself already travels under.
			name: "the binding handed to a reader",
			source: cleanupOnlyCarrierBoxV1 + `
func main() -> Int
uses alloc, mem:
    var xs: []u8 = core.make_u8(4)
    xs[0] = 7
    let box: Box = wrap(xs)
    let maybe: Box? = box
    if let returned = maybe:
        return count(returned) - 4
    return 99
`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			if !cleanupOnlyHolds(t, test.source) {
				t.Fatal("the cleanup-only proof refused a carried struct")
			}
		})
	}
}

func checkPriorCleanupOnlyPredicateRefusesAWiderCarrier(t *testing.T) {
	for _, test := range []struct {
		name   string
		source string
	}{
		{
			// An optional over the owner rather than over the received
			// struct, for the reason the sibling table already gives.
			name: "an optional over the owner",
			source: cleanupOnlyCarrierBoxV1 + `
func main() -> Int
uses alloc, mem:
    var xs: []u8 = core.make_u8(4)
    xs[0] = 7
    let maybe: []u8? = xs
    if let held = maybe:
        return held[0] - 7
    return 99
`,
		},
		{
			// The unwrapped local assigned over. Rebinding a name that
			// aliases the allocation strands what it held, which is the one
			// thing the received rules exist to refuse.
			name: "the binding assigned over",
			source: cleanupOnlyCarrierBoxV1 + `
func main() -> Int
uses alloc, mem:
    var xs: []u8 = core.make_u8(4)
    xs[0] = 7
    let box: Box = wrap(xs)
    var maybe: Box? = box
    if let returned = maybe:
        maybe = returned
        return returned.value[0] - 7
    return 99
`,
		},
		{
			// The binding built into a second struct. A second aggregate
			// over the same allocation is a second path to it, and this
			// proof never admits one.
			name: "the binding built into a second struct",
			source: cleanupOnlyCarrierBoxV1 + `
func main() -> Int
uses alloc, mem:
    var xs: []u8 = core.make_u8(4)
    xs[0] = 7
    let box: Box = wrap(xs)
    let maybe: Box? = box
    if let returned = maybe:
        let again: Box = Box(value: returned.value)
        return again.value[0] - 7
    return 99
`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			if cleanupOnlyHolds(t, test.source) {
				t.Fatal("the cleanup-only proof accepted a wider carrier")
			}
		})
	}
}

// The twenty-first slice let one wrapper stand between an aggregate field and
// the allocation in it: an optional.
//
// The measurement that scoped it is in the matrix note. Three probes, all
// refused before this slice and all correct on the default lane, separate the
// three things that could have been the obstacle: a struct with an optional
// field and no read of it at all was refused, so the read was not it; an
// `if let` over an `Int?` beside a live owner was already admitted, so the
// unwrap was not it; and `let maybe: []u8? = raw` with no struct anywhere was
// refused, so the aggregate was not it either. What was left is the coercion
// itself -- `typeContainsOwnedAllocationSlice` follows an optional into its
// element, `ownedAllocationSliceType("[]u8?")` is false, and the field read as
// a nested aggregate whose leaf has no alias.
//
// An optional does have an alias there, and that is the whole argument: it
// stores the same slice an unwrapped field stores, with a tag beside it, so a
// field declared `[]u8?` and filled from a local names that local's
// allocation exactly as `[]u8` would. The release plan's owner is unchanged.
//
// Two refusals pay for it, and both are measured rather than assumed. An
// allocation called straight into an optional field reaches lowering as
// `unplanned release birth` -- the plan looks for the stores that fill the
// binding under the field path, and the tag sits between -- so only a local
// may fill one. And the local an `if let` binds is held to the same
// element-read-only rule the field is, because PLIR cannot see that name at
// all: the guard the unwrap lowers to carries the field path and nothing else.

// aggregateOptionalStoreV1 is the struct these programs are about: one owned
// allocation slice behind one optional.
const aggregateOptionalStoreV1 = `
struct Buffer:
    bytes: []u8?
`

// aggregateOptionalHolds asks the predicate the way both gates ask it.
func aggregateOptionalHolds(t *testing.T, source string) bool {
	t.Helper()
	fn, checked := cleanupOnlyFuncDecl(t, source, "main")
	sig, ok := checked.FuncSigs[fn.Name]
	if !ok {
		t.Fatalf("no signature for %q", fn.Name)
	}
	return functionHasCanonicalAggregateOwnedSliceReleaseLifecycleV1(
		fn.Decl,
		sig,
		checked.Types,
		fn.Module,
		fn.Imports,
	)
}

func checkPriorAggregateReleaseLifecycleAcceptsAnOptionalField(t *testing.T) {
	for _, test := range []struct {
		name   string
		source string
	}{
		{
			// examples/microservices/memory/slices/
			// memory_slice_optional_service.tetra, the row this slice
			// exists for. Measured: this exact program builds and exits
			// zero on both lanes.
			name: "the payload read through if let",
			source: aggregateOptionalStoreV1 + `
func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(3)
    raw[0] = 10
    raw[1] = 11
    raw[2] = 21
    let box: Buffer = Buffer(bytes: raw)
    if let payload = box.bytes:
        let total: Int = payload[0] + payload[1] + payload[2]
        if total == 42:
            return 0
        return total
    return 99
`,
		},
		{
			// The optional never opened. The field is still a coercion, so
			// the marker is still raised and this proof is still the one
			// that has to clear it.
			name: "an optional field that is never read",
			source: aggregateOptionalStoreV1 + `
func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(3)
    raw[0] = 10
    let box: Buffer = Buffer(bytes: raw)
    let total: Int = 42
    if total == 42:
        return 0
    return total
`,
		},
		{
			// The else arm is an ordinary body, judged by the same rules.
			name: "an else arm beside the payload",
			source: aggregateOptionalStoreV1 + `
func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(3)
    raw[0] = 21
    raw[1] = 21
    raw[2] = 0
    let box: Buffer = Buffer(bytes: raw)
    if let payload = box.bytes:
        return payload[0] + payload[1] - 42
    return 99
`,
		},
		{
			// A scalar local declared inside the arm is not a tracked one,
			// so it stands where a source or an aggregate could not.
			name: "a scalar local inside the arm",
			source: aggregateOptionalStoreV1 + `
func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(3)
    raw[0] = 20
    raw[1] = 22
    raw[2] = 0
    let box: Buffer = Buffer(bytes: raw)
    if let payload = box.bytes:
        let half: Int = payload[0] + payload[1]
        if half == 42:
            return 0
        return half
    return 99
`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			if !aggregateOptionalHolds(t, test.source) {
				t.Fatalf("optional aggregate field refused: %s", test.name)
			}
		})
	}
}

func checkPriorAggregateReleaseLifecycleRefusesAWiderOptional(t *testing.T) {
	for _, test := range []struct {
		name   string
		source string
	}{
		{
			// Measured: admitting this one reaches lowering as `unplanned
			// release birth`, because the plan proves a birth by finding
			// the stores that fill the binding's own storage and an
			// optional field's storage carries a tag the search does not
			// cross. A local filling the same field is fine -- it carries
			// the birth itself -- which is the acceptance table above.
			name: "an allocation born straight into the optional field",
			source: aggregateOptionalStoreV1 + `
func main() -> Int
uses alloc, mem:
    let box: Buffer = Buffer(bytes: core.make_u8(3))
    let total: Int = 42
    if total == 42:
        return 0
    return total
`,
		},
		{
			// The binding is an alias of the allocation, and PLIR cannot
			// see its name: the guard the unwrap lowers to carries the
			// field path and nothing else. So it is held to element reads,
			// and a whole-name mention is refused here as it would be for
			// the field.
			name: "the payload handed to a call",
			source: aggregateOptionalStoreV1 + `
func sum(bytes: []u8) -> Int:
    return bytes[0]

func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(3)
    raw[0] = 42
    let box: Buffer = Buffer(bytes: raw)
    if let payload = box.bytes:
        return sum(payload) - 42
    return 99
`,
		},
		{
			// A bare field read of the binding -- its length -- is wider
			// than an element read, and PLIR sees it as a path rooted at a
			// name it cannot follow. It is refused for the same reason
			// `agg.field` beside control flow is.
			name: "the payload length read",
			source: aggregateOptionalStoreV1 + `
func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(3)
    raw[0] = 42
    let box: Buffer = Buffer(bytes: raw)
    if let payload = box.bytes:
        return payload[0] + payload.len - 45
    return 99
`,
		},
		// There is no row for a store through the binding. An `if let`
		// binds a `val`, so `payload[0] = 7` is refused by the checker
		// itself -- "cannot assign to val 'payload'" -- before any release
		// proof runs. The rule in admitsAssignTarget still stands through
		// namesTrackedLocal; nothing can reach it. The same finding shape
		// as the eighteenth slice's `spent` and the twentieth's `raw =
		// other`.
		{
			// An optional over anything but an owned allocation slice is
			// the nested aggregate the proof has always refused: its leaf
			// has no alias of its own.
			name: "an optional over a nested struct",
			source: `
struct Inner:
    bytes: []u8

struct Outer:
    inner: Inner?

func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(3)
    raw[0] = 42
    let inner: Inner = Inner(bytes: raw)
    let box: Outer = Outer(inner: inner)
    let total: Int = 42
    if total == 42:
        return 0
    return total
`,
		},
		{
			// Unwrapping something that is not an optional aggregate field
			// binds a name this proof has made no argument about.
			name: "an unwrap of a local rather than a field",
			source: aggregateOptionalStoreV1 + `
func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(3)
    raw[0] = 42
    let box: Buffer = Buffer(bytes: raw)
    let maybe: []u8? = box.bytes
    if let payload = maybe:
        return payload[0] - 42
    return 99
`,
		},
		{
			// A drop beside the unwrap is a release on one path and not the
			// other, and a cleanup-only function is by definition one with
			// no release operation in it.
			name: "a drop beside the unwrap",
			source: aggregateOptionalStoreV1 + `
func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(3)
    raw[0] = 42
    let box: Buffer = Buffer(bytes: raw)
    if let payload = box.bytes:
        let total: Int = payload[0]
        drop(raw)
        return total - 42
    return 99
`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			if aggregateOptionalHolds(t, test.source) {
				t.Fatalf("optional aggregate field admitted: %s", test.name)
			}
		})
	}
}

// The twentieth slice let a branch and a loop stand in a body this proof
// speaks for. Nothing about ownership changed: the owners are still born at
// the top level, still aliased into one struct each, and still released by the
// plan alone. What changed is that the statements between the birth and the
// exits may now steer.
//
// The relaxation carries a second obligation, and these tables pin it. With
// control flow present the function is proved a second time, in PLIR, by the
// cleanup-only verifier -- and that verifier reads operations. It can follow
// an element load through a struct field and nothing finer. So a body with
// control flow is admitted here only in the shape that verifier can also
// follow: `agg.field[i]` and nothing else, no `drop`, no aggregate inside a
// condition. Without control flow none of that applies, and the first two
// refusal rows below are acceptance rows again.

// aggregateControlFlowStoreV1 is the struct every program here is about: one
// owned allocation slice in one field.
const aggregateControlFlowStoreV1 = `
struct Window:
    bytes: []u8
`

// aggregateControlFlowHolds asks the predicate the way both gates ask it.
func aggregateControlFlowHolds(t *testing.T, source string) bool {
	t.Helper()
	fn, checked := cleanupOnlyFuncDecl(t, source, "main")
	sig, ok := checked.FuncSigs[fn.Name]
	if !ok {
		t.Fatalf("no signature for %q", fn.Name)
	}
	return functionHasCanonicalAggregateOwnedSliceReleaseLifecycleV1(
		fn.Decl,
		sig,
		checked.Types,
		fn.Module,
		fn.Imports,
	)
}

func checkPriorAggregateReleaseLifecycleAcceptsControlFlow(t *testing.T) {
	for _, test := range []struct {
		name   string
		source string
	}{
		{
			// examples/microservices/memory/slices/
			// memory_slice_struct_loop_service.tetra, the row this slice
			// exists for: a loop that fills the owner, the struct built
			// from it, a loop that reads it back through the field, and a
			// branch with an exit in each arm. Measured: this exact
			// program builds and exits zero on both lanes.
			name: "two loops and a branch",
			source: aggregateControlFlowStoreV1 + `
func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(4)
    var i: Int = 0
    while i < 4:
        raw[i] = i + 9
        i = i + 1
    let window: Window = Window(bytes: raw)
    var total: Int = 0
    var j: Int = 0
    while j < 4:
        total = total + window.bytes[j]
        j = j + 1
    if total == 42:
        return 0
    return total
`,
		},
		{
			// A branch alone, with the element read inside one arm.
			name: "a branch over the element read",
			source: aggregateControlFlowStoreV1 + `
func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(4)
    raw[0] = 7
    let window: Window = Window(bytes: raw)
    var total: Int = 0
    if raw[0] == 7:
        total = window.bytes[0]
    return total - 7
`,
		},
		{
			// A scalar local declared inside the loop is not a source and
			// not an aggregate, so it adds nothing this proof accounts for.
			name: "a scalar local inside the loop",
			source: aggregateControlFlowStoreV1 + `
func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(4)
    raw[0] = 7
    let window: Window = Window(bytes: raw)
    var total: Int = 0
    var j: Int = 0
    while j < 1:
        let seen: Int = window.bytes[j]
        total = total + seen
        j = j + 1
    return total - 7
`,
		},
		{
			// An element read inside a condition. Measured: the builder
			// emits a real index_load carrying the path
			// `in=[window.bytes 0]`, and the guard beside it then carries
			// no inputs and no note at all. So PLIR sees exactly the read
			// it sees anywhere else, and the element rule covers it. The
			// same holds for `if agg.field[i]` without a comparison, for
			// `while agg.field[i] > n`, and for an element read in either
			// operand of a short-circuit.
			name: "the aggregate element inside a condition",
			source: aggregateControlFlowStoreV1 + `
func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(4)
    raw[0] = 7
    let window: Window = Window(bytes: raw)
    var total: Int = 0
    if window.bytes[0] == 7:
        total = 7
    return total - 7
`,
		},
		{
			// No control flow, so the second obligation never arises: a
			// bare field read and an explicit drop are both admitted, as
			// they have been since the third slice.
			name: "a field read and a drop with no control flow",
			source: aggregateControlFlowStoreV1 + `
func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(4)
    raw[0] = 7
    let window: Window = Window(bytes: raw)
    let seen: Int = window.bytes.len
    drop(window)
    return seen - 4
`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			if !aggregateControlFlowHolds(t, test.source) {
				t.Fatal("the aggregate release proof refused")
			}
		})
	}
}

func checkPriorAggregateReleaseLifecycleRefusesWiderControlFlow(t *testing.T) {
	for _, test := range []struct {
		name   string
		source string
	}{
		{
			// A bare field read is wider than an element read, and PLIR
			// cannot tell it from any other mention of the struct. With a
			// branch in the body the two proofs have to agree, so this one
			// stops here.
			name: "a bare field read beside a branch",
			source: aggregateControlFlowStoreV1 + `
func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(4)
    raw[0] = 7
    let window: Window = Window(bytes: raw)
    var total: Int = window.bytes.len
    if total == 4:
        total = total + 3
    return total - 7
`,
		},
		{
			// A cleanup-only function is by definition one with no release
			// operation in it, so an explicit drop and control flow cannot
			// stand together.
			name: "an explicit drop beside a branch",
			source: aggregateControlFlowStoreV1 + `
func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(4)
    raw[0] = 7
    let window: Window = Window(bytes: raw)
    var total: Int = window.bytes[0]
    if total == 7:
        total = total + 1
    drop(window)
    return total - 8
`,
		},
		{
			// A guard carries its condition as source text only when the
			// condition holds nothing the builder has a path for. A bare
			// field read is such a condition: PLIR sees the struct
			// mentioned in a string it cannot take apart, so the two
			// proofs cannot agree on what was read and this one stops.
			name: "a bare field read inside a condition",
			source: aggregateControlFlowStoreV1 + `
func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(4)
    raw[0] = 7
    let window: Window = Window(bytes: raw)
    var total: Int = 0
    if window.bytes.len == 4:
        total = 7
    return total - 7
`,
		},
		{
			// An allocation born inside a loop lives for one iteration,
			// not for the frame. The loop-local carve-out owns that shape.
			name: "an allocation born inside the loop",
			source: aggregateControlFlowStoreV1 + `
func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(4)
    raw[0] = 7
    let window: Window = Window(bytes: raw)
    var j: Int = 0
    while j < 1:
        var extra: []u8 = core.make_u8(4)
        extra[0] = 1
        drop(extra)
        j = j + 1
    return window.bytes[0] - 7
`,
		},
		{
			// A release on some paths and not others. The top-level drop
			// this proof admits retires the owner on every path out; a
			// conditional one does not.
			name: "a drop inside a branch",
			source: aggregateControlFlowStoreV1 + `
func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(4)
    raw[0] = 7
    let window: Window = Window(bytes: raw)
    var total: Int = window.bytes[0]
    if total == 7:
        drop(window)
    return total - 7
`,
		},
		{
			// A write through the aggregate's own field. The field is an
			// alias of the source local, and proving a write through the
			// alias cannot outlive the owner is a separate argument this
			// proof has not made -- inside a loop exactly as outside one.
			//
			// There is no row here for writing *over* a source
			// (`raw = other`) inside a loop: the checker refuses that
			// program itself, with "cannot use consumed value 'other'",
			// before any release proof runs. The rule in
			// admitsAssignTarget still stands; nothing can reach it.
			name: "a write through the aggregate field inside the loop",
			source: aggregateControlFlowStoreV1 + `
func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(4)
    raw[0] = 7
    var window: Window = Window(bytes: raw)
    var j: Int = 0
    while j < 1:
        window.bytes[j] = 1
        j = j + 1
    return window.bytes[0] - 1
`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			if aggregateControlFlowHolds(t, test.source) {
				t.Fatal("the aggregate release proof admitted")
			}
		})
	}
}

// Lowering keys a release by the local that owns the allocation, so a drop
// written through an aggregate field must report that local rather than the
// field path. Reporting the field would leave the release unplanned.
func checkPriorAggregateFieldDropReportsCanonicalOwner(t *testing.T) {
	program, err := frontend.Parse([]byte(`
struct Pair:
    first: []u8
    second: []u8

func main() -> Int
uses alloc, mem:
    let first: []u8 = core.make_u8(19)
    let second: []u8 = core.make_u8(37)
    let pair: Pair = Pair(first: first, second: second)
    drop(pair.first)
    drop(pair.second)
    return 0
`))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if _, err := Check(program); err != nil {
		t.Fatalf("Check aggregate field drop: %v", err)
	}
	var owners []string
	for _, fn := range program.Funcs {
		for _, stmt := range fn.Body {
			if drop, ok := stmt.(*frontend.DropStmt); ok {
				owners = append(owners, drop.OwnerPath)
			}
		}
	}
	want := []string{"first", "second"}
	if len(owners) != len(want) {
		t.Fatalf("drop owners = %v, want %v", owners, want)
	}
	for index, owner := range owners {
		if owner != want[index] {
			t.Fatalf("drop owner %d = %q, want %q", index, owner, want[index])
		}
	}
}

// A slice that was never moved into an aggregate keeps its own name, so the
// resolution must not rewrite an owner that has no alias.
func checkPriorOwnedSliceDropWithoutAliasKeepsItsOwnName(t *testing.T) {
	program, err := frontend.Parse([]byte(`
func main() -> Int
uses alloc, mem:
    let bytes: []u8 = core.make_u8(19)
    drop(bytes)
    return 0
`))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if _, err := Check(program); err != nil {
		t.Fatalf("Check plain owned slice drop: %v", err)
	}
	for _, fn := range program.Funcs {
		for _, stmt := range fn.Body {
			drop, ok := stmt.(*frontend.DropStmt)
			if !ok {
				continue
			}
			if drop.OwnerPath != "bytes" {
				t.Fatalf("drop owner = %q, want \"bytes\"", drop.OwnerPath)
			}
		}
	}
}

// A function that packs owned allocation slices it was handed into a struct
// and returns it allocates nothing, writes nothing and releases nothing. The
// allocation was born in the caller's frame and goes back to the caller inside
// the struct, so there is no release in this frame to prove anything about.
//
// The boundary is the one measured fact that made this carve-out possible and
// keeps it narrow: an allocation born **here** and returned inside a struct is
// freed at the return and the caller reads freed memory -- a segmentation
// fault on linux-x64. These tables pin the line between the two.

// aggregateParameterTransferHolds asks the predicate about one named function
// the way the checker asks it.
func aggregateParameterTransferHolds(
	t *testing.T,
	source string,
	name string,
) bool {
	t.Helper()
	fn, checked := cleanupOnlyFuncDecl(
		t,
		source+aggregateParameterTransferMainV1,
		name,
	)
	sig, ok := checked.FuncSigs[fn.Name]
	if !ok {
		t.Fatalf("no signature for %q", fn.Name)
	}
	return functionHasCanonicalAggregateParameterTransferV1(
		fn.Decl,
		sig,
		checked.FuncSigs,
		checked.Types,
		fn.Module,
		fn.Imports,
	)
}

// Every program below needs an entry point to check; none of these tests says
// anything about it.
const aggregateParameterTransferMainV1 = `
func main() -> Int:
    return 0
`

const aggregateParameterTransferBoxV1 = `
struct Box:
    words: []i32
    count: Int
`

const aggregateParameterTransferPairV1 = `
struct Pair:
    a: []i32
    b: []u8
    n: Int
`

// The carriers whose allocation-bearing field is a nested aggregate rather
// than a slice. Only a producer call may fill one -- see
// admitsProducerCallOfType.
const aggregateParameterTransferRuntimeV1 = aggregateParameterTransferPairV1 + `
struct Runtime:
    scene: Pair
    width: Int
`

const aggregateParameterTransferHolderV1 = aggregateParameterTransferBoxV1 + `
struct Holder:
    box: Box
    width: Int
`

const aggregateParameterTransferMixedV1 = aggregateParameterTransferBoxV1 + `
struct Mixed:
    box: Box
    extra: []i32
    width: Int
`

func checkPriorAggregateParameterTransferAcceptsAPassThrough(t *testing.T) {
	for _, test := range []struct {
		name   string
		source string
	}{
		{
			// The shape the whole carve-out is for, and the shape
			// lib.core.assets.asset_store and lib.core.surface.i18n's
			// catalog_empty are written in.
			name: "the literal is the return value",
			source: aggregateParameterTransferBoxV1 + `
func pack(words: []i32) -> Box:
    return Box(words: words, count: 0)
`,
		},
		{
			// lib.core.text.buffer_init, and the shape 24 corpus rows
			// stopped at: the parameter fills the owned field and its
			// length fills a scalar one. The read copies an i32 out of
			// the slice header and aliases nothing.
			name: "a source length fills a scalar field",
			source: aggregateParameterTransferBoxV1 + `
func pack(words: []i32) -> Box:
    return Box(words: words, count: words.len)
`,
		},
		{
			// The length standing in an expression rather than alone.
			// Nothing about the read changes with the arithmetic.
			name: "a source length inside an expression",
			source: aggregateParameterTransferBoxV1 + `
func pack(words: []i32) -> Box:
    return Box(words: words, count: words.len - 1)
`,
		},
		{
			// The length read before the literal, in a statement of its
			// own. isInert judges the read the same wherever it stands.
			name: "a source length read into a local first",
			source: aggregateParameterTransferBoxV1 + `
func pack(words: []i32) -> Box:
    let capacity: Int = words.len
    return Box(words: words, count: capacity)
`,
		},
		{
			// The same function with the struct named first. The local is
			// allowed because it is bound once to the literal and returned
			// unchanged.
			name: "the literal is bound to a local first",
			source: aggregateParameterTransferBoxV1 + `
func pack(words: []i32) -> Box:
    let box: Box = Box(words: words, count: 0)
    return box
`,
		},
		{
			// Two owned fields from two parameters, and scalars around them.
			name: "two owned fields and a scalar",
			source: aggregateParameterTransferPairV1 + `
func pack(a: []i32, b: []u8, n: Int) -> Pair:
    return Pair(a: a, b: b, n: n)
`,
		},
		{
			// A scalar field computed from a scalar parameter is an ordinary
			// read and touches nothing the transfer rests on.
			name: "a computed scalar field",
			source: aggregateParameterTransferBoxV1 + `
func pack(words: []i32, n: Int) -> Box:
    return Box(words: words, count: n * 2 + 1)
`,
		},
		{
			// lib.core.collections.hash_map_from_slices: the pass-through
			// with a counting loop in front of it. Iterating a source
			// reads it and cannot move it, so both sources are still in
			// the frame's hands when the literal takes them.
			name: "a counting loop in front of the literal",
			source: aggregateParameterTransferBoxV1 + `
func pack(words: []i32) -> Box
uses mem:
    var count: Int = 0
    for word in words:
        count = count + 1
    return Box(words: words, count: count)
`,
		},
		{
			// A numeric loop names no source at all, which is the easy
			// half of the same rule.
			name: "a numeric loop in front of the literal",
			source: aggregateParameterTransferBoxV1 + `
func pack(words: []i32) -> Box:
    var count: Int = 0
    for i in 0..<3:
        count = count + i
    return Box(words: words, count: count)
`,
		},
		{
			// lib.core.scene.window_init, and the 23 corpus rows that
			// stop there. Both sources leave through a nested
			// aggregate field the callee packed, beside scalars that
			// mention neither. The extra hop changes nothing: this
			// frame still allocates nothing and still holds no
			// release to skip.
			name: "a producer call fills a nested field",
			source: aggregateParameterTransferRuntimeV1 + `
func pack_scene(a: []i32, b: []u8, n: Int) -> Pair:
    return Pair(a: a, b: b, n: n)

func pack(a: []i32, b: []u8, n: Int) -> Runtime:
    return Runtime(scene: pack_scene(a, b, n), width: 800)
`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			if !aggregateParameterTransferHolds(t, test.source, "pack") {
				t.Fatal("predicate refused a parameter transfer")
			}
		})
	}
}

// Two rows stood here until the twenty-fourth slice: "a second return" and
// "the frame branches", both refused because a second exit would need its own
// coverage argument. It got one -- every return is judged on its own and the
// checker already refuses a path that falls off the end -- so both shapes are
// acceptance rows now, in
// aggregate_branching_pass_through_v1_test.go. A return inside a counting loop
// is still refused, and that boundary moved there with them.
func checkPriorAggregateParameterTransferRefusesEveryOtherShape(t *testing.T) {
	for _, test := range []struct {
		name   string
		source string
	}{
		{
			// A literal cannot fill a nested field. What the callee
			// does with the sources is read off its signature, and a
			// struct written here has no signature to read.
			//
			// Two rules refuse this row and only one of them can be
			// mutated away at a time: letting the nested branch take
			// anything still leaves the sources uncounted, so the
			// literal-level accounting refuses it a second time.
			// Measured: deleting both together is what flips it.
			name: "a nested field filled by a literal",
			source: aggregateParameterTransferRuntimeV1 + `
func pack(a: []i32, b: []u8, n: Int) -> Runtime:
    return Runtime(scene: Pair(a: a, b: b, n: n), width: 800)
`,
		},
		{
			// A source the producer never takes. It arrived owned and
			// nothing hands it on, so this frame would owe it a
			// release -- the one thing the transfer argument rests on
			// not happening.
			name: "a source the producer never takes",
			source: aggregateParameterTransferHolderV1 + `
func pack_box(words: []i32) -> Box:
    return Box(words: words, count: 0)

func pack(words: []i32, extra: []u8) -> Holder:
    return Holder(box: pack_box(words), width: 1)
`,
		},
		{
			// The same slice handed to the producer and to a sibling
			// field. One allocation would reach the caller under two
			// names it then releases separately.
			name: "a source fills the producer and a sibling field",
			source: aggregateParameterTransferMixedV1 + `
func pack_box(words: []i32) -> Box:
    return Box(words: words, count: 0)

func pack(words: []i32) -> Mixed:
    return Mixed(box: pack_box(words), extra: words, width: 1)
`,
		},
		{
			// The measured segfault. The allocation is born here, so this
			// frame holds a release for it, and the plan runs that release at
			// the return the struct leaves by.
			name: "the allocation is born in this frame",
			source: aggregateParameterTransferBoxV1 + `
func pack() -> Box
uses alloc, mem:
    let words: []i32 = core.make_i32(4)
    return Box(words: words, count: 0)
`,
		},
		{
			// The same birth written inside the literal.
			name: "the allocation is born in the literal",
			source: aggregateParameterTransferBoxV1 + `
func pack(n: Int) -> Box
uses alloc, mem:
    return Box(words: core.make_i32(n), count: n)
`,
		},
		{
			// One parameter and one birth. The birth is enough on its own.
			name: "one parameter beside one birth",
			source: aggregateParameterTransferPairV1 + `
func pack(a: []i32, n: Int) -> Pair
uses alloc, mem:
    return Pair(a: a, b: core.make_u8(n), n: n)
`,
		},
		{
			// The slice header's other field. `ptr` is an address, and
			// handing an address out is an alias this argument does not
			// cover, so the field name is checked and not the base alone.
			// It has no struct field to fill -- `rawptr` is reserved for
			// the target layout and cannot be spelled in source -- so the
			// row reads it into a local, which the length row above proves
			// is admitted in that position.
			name: "a source pointer is read",
			source: aggregateParameterTransferBoxV1 + `
func pack(words: []i32) -> Box:
    let address = words.ptr
    return Box(words: words, count: 0)
`,
		},
		{
			// A source read a second time. The proof rests on each parameter
			// having exactly one claim-carrying use, the field it fills, and
			// `words.len` is admitted above because it carries nothing. An
			// element read carries nothing either, and stays refused all the
			// same: a subscript needs a bounds fact this proof does not carry,
			// the corpus does not ask for it, and one rule for every subscript
			// in the body is the cheaper thing to keep true.
			name: "a source is read as well as transferred",
			source: aggregateParameterTransferBoxV1 + `
func pack(words: []i32) -> Box:
    return Box(words: words, count: words[0])
`,
		},
		{
			// One parameter filling two fields would alias one allocation into
			// two owners.
			name: "one source fills two fields",
			source: `
struct Twin:
    a: []i32
    b: []i32

func pack(words: []i32) -> Twin:
    return Twin(a: words, b: words)
`,
		},
		{
			// An owned parameter left behind would have to be released by this
			// frame, which is a different proof.
			name: "an owned parameter is not transferred",
			source: aggregateParameterTransferBoxV1 + `
func pack(words: []i32, spare: []i32) -> Box:
    return Box(words: words, count: 0)
`,
		},
		{
			// A drop in the same frame is a second claimant, and the local it
			// needs is already the refused half of the boundary. There is no
			// row here for dropping a *source*: the checker refuses it
			// outright with "drop requires owned allocation authority", which
			// is the language saying a parameter is not this frame's to free.
			name: "a drop beside the transfer",
			source: aggregateParameterTransferBoxV1 + `
func pack(words: []i32) -> Box
uses alloc, mem:
    let spare: []i32 = core.make_i32(4)
    drop(spare)
    return Box(words: words, count: 0)
`,
		},
		{
			// A nested aggregate field carries no alias of its own.
			name: "a nested aggregate field",
			source: aggregateParameterTransferBoxV1 + `
struct Outer:
    inner: Box
    n: Int

func pack(inner: Box) -> Outer:
    return Outer(inner: inner, n: 0)
`,
		},
		{
			// A struct with no owned field is not what the quarantine was
			// raised for, so it is not this proof's to lift.
			name: "no owned field in the struct",
			source: `
struct Plain:
    n: Int

func pack(n: Int) -> Plain:
    return Plain(n: n)
`,
		},
		{
			// The literal has already taken the source, so the loop reads
			// through a binding that has moved.
			name: "the loop reads a source the literal took",
			source: aggregateParameterTransferBoxV1 + `
func pack(words: []i32) -> Box
uses mem:
    var count: Int = 0
    let box: Box = Box(words: words, count: 0)
    for word in words:
        count = count + 1
    return box
`,
		},
		{
			// A return inside the loop carries the struct out on some
			// iterations and not others. The single return this proof
			// counts on is the one at the end.
			name: "the return stands inside the loop",
			source: aggregateParameterTransferBoxV1 + `
func pack(words: []i32) -> Box
uses mem:
    for word in words:
        return Box(words: words, count: 1)
    return Box(words: words, count: 0)
`,
		},
		{
			// The body still has to be inert. A source named anywhere but
			// the iterable is a use this proof does not account for.
			name: "the loop body names a source",
			source: aggregateParameterTransferBoxV1 + `
func pack(words: []i32) -> Box
uses mem:
    var count: Int = 0
    for word in words:
        count = count + words[0]
    return Box(words: words, count: count)
`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			if aggregateParameterTransferHolds(t, test.source, "pack") {
				t.Fatal("predicate accepted a shape outside the carve-out")
			}
		})
	}
}

// aggregateCallResultReadHolds asks the receiving half about one named
// function.
func aggregateCallResultReadHolds(
	t *testing.T,
	source string,
	name string,
) bool {
	t.Helper()
	fn, checked := cleanupOnlyFuncDecl(
		t,
		source+aggregateParameterTransferMainV1,
		name,
	)
	sig, ok := checked.FuncSigs[fn.Name]
	if !ok {
		t.Fatalf("no signature for %q", fn.Name)
	}
	return functionHasCanonicalAggregateCallResultReadV1(
		fn.Decl,
		sig,
		checked.FuncSigs,
		checked.Types,
		fn.Module,
		fn.Imports,
	)
}

const aggregateCallResultPackV1 = aggregateParameterTransferBoxV1 + `
func pack(words: []i32, count: Int) -> Box:
    return Box(words: words, count: count)
`

// aggregateCallResultProduceV1 is the other way an aggregate reaches a frame:
// allocated by the callee and handed back inside the struct, so the claim
// arrives with it rather than staying behind under a name of this frame's.
const aggregateCallResultProduceV1 = aggregateParameterTransferBoxV1 + `
func produce() -> Box
uses alloc, mem:
    var words: []i32 = core.make_i32(4)
    words[0] = 7
    return Box(words: words, count: 1)
`

func checkPriorAggregateCallResultReadAcceptsAReceivedStruct(t *testing.T) {
	for _, test := range []struct {
		name   string
		source string
	}{
		{
			// `lib.core.surface.begin_frame` then `present`, in miniature:
			// the struct arrived carrying an allocation born in the callee,
			// and this frame hands it on to one that consumes it. The sink
			// proof is what says the other side takes the claim -- it seeds
			// the parameter release descriptor this reads -- so exactly one
			// frame ends up freeing the allocation. Measured: 2,000,000
			// hand-offs of a 4 KB allocation peak at 8,320 kB resident on the
			// v2 lane.
			name: "an adopted struct is handed to a proven consuming call",
			source: aggregateCallResultProduceV1 + `
func present(box: consume Box) -> Int:
    return box.count

func step() -> Int
uses alloc, mem:
    let box: Box = produce()
    return present(box)
`,
		},
		{
			// The shape measured under an address-space cap: allocate, write
			// through the owner, hand it over, read it back through the field.
			name: "an owner handed over and read back",
			source: aggregateCallResultPackV1 + `
func step(n: Int) -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(4)
    words[0] = n
    let box: Box = pack(words, 1)
    return box.words[0]
`,
		},
		{
			// No write before the hand-off, and the field read is the only
			// mention of the struct.
			name: "an owner handed over unwritten",
			source: aggregateCallResultPackV1 + `
func step() -> Int
uses alloc, mem:
    let words: []i32 = core.make_i32(4)
    let box: Box = pack(words, 1)
    return box.words[0] + box.count
`,
		},
		{
			// A branch after the hand-off is not this proof's business: the
			// checker raises its control-flow quarantine after this marker is
			// cleared, so whichever control-flow carve-out speaks for the
			// shape still has to. What this proof owes is that the transfer
			// stays single, and it does.
			name: "the frame branches after the hand-off",
			source: aggregateCallResultPackV1 + `
func step(n: Int) -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(4)
    words[0] = n
    let box: Box = pack(words, 1)
    let total: Int = box.words[0]
    if total == 42:
        return 0
    return total
`,
		},
		{
			// The hand-off itself may stand in an arm.
			name: "the hand-off stands in a branch arm",
			source: aggregateCallResultPackV1 + `
func step(n: Int) -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(4)
    if n > 0:
        let box: Box = pack(words, 1)
        return box.words[0]
    return 0
`,
		},
		{
			// The eighteenth slice. `pack` does not consume its parameter, so
			// the owner never moved and reading it afterwards reads the
			// allocation this frame still holds. Measured at 2,000,000 x 4 KB
			// under a 4 GB address-space cap: nothing leaks, nothing double
			// frees.
			name: "the owner is read after the hand-off",
			source: aggregateCallResultPackV1 + `
func step() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(4)
    let box: Box = pack(words, 1)
    return box.words[0] + words[0]
`,
		},
		{
			// A write through the same still-live binding, for the same
			// reason.
			name: "the owner is written after the hand-off",
			source: aggregateCallResultPackV1 + `
func step() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(4)
    let box: Box = pack(words, 1)
    words[0] = 7
    return box.words[0]
`,
		},
		{
			// Two aggregates naming one allocation is two aliases, not two
			// claims: the release is still the frame's single one. Also
			// measured under the cap.
			name: "one owner handed to two non-consuming calls",
			source: aggregateCallResultPackV1 + `
func step() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(4)
    let first: Box = pack(words, 1)
    let second: Box = pack(words, 2)
    return first.words[0] + second.words[0]
`,
		},
		{
			// A branch does not take an owner away that the hand-off left
			// alone.
			name: "the owner is read in a later branch arm",
			source: aggregateCallResultPackV1 + `
func step(n: Int) -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(4)
    let box: Box = pack(words, 1)
    if n > 0:
        return words[0]
    return box.words[0]
`,
		},
		{
			// One hand-off per arm, which the earlier conservatism refused
			// along with a genuine double hand-off. Neither moves anything.
			name: "a hand-off in both arms of a branch",
			source: aggregateCallResultPackV1 + `
func step(n: Int) -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(4)
    if n > 0:
        let first: Box = pack(words, 1)
        return first.words[0]
    else:
        let second: Box = pack(words, 2)
        return second.words[0]
`,
		},
		{
			// The aggregate itself handed to a reader. `total` takes it by
			// value and does not consume it, so the call reads through the
			// struct exactly as a field read here would.
			name: "the aggregate handed to a non-consuming reader",
			source: aggregateCallResultPackV1 + `
func total(box: Box) -> Int:
    return box.count

func step() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(4)
    let box: Box = pack(words, 1)
    return total(box) + box.words[0]
`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			if !aggregateCallResultReadHolds(t, test.source, "step") {
				t.Fatal("predicate refused a received struct")
			}
		})
	}
}

func checkPriorAggregateCallResultDataflowGeneralizesTransfers(t *testing.T) {
	for _, test := range []struct {
		name   string
		source string
	}{
		{
			// A `consume` parameter does move the struct, and with it the
			// release -- so the frame that receives it has to be one the sink
			// proof has spoken for, which is what a seeded parameter release
			// descriptor records. This callee branches, which that proof
			// refuses -- its release would then depend on which arm ran -- so
			// no descriptor is seeded and the hand-off has no one on the
			// other side of it.
			name: "the struct is passed to an unproven consuming call",
			source: aggregateCallResultProduceV1 + `
func widen(box: consume Box) -> Int:
    if box.count > 0:
        return box.count
    return 0

func step() -> Int
uses alloc, mem:
    let box: Box = produce()
    return widen(box)
`,
		},
		{
			// The callee is a proven sink, but the struct is this frame's own
			// owner passed through rather than an allocation adopted from the
			// callee: the claim is still on `words`, and there is nothing
			// bound at `box.words` to hand over.
			name: "an assembled struct is passed to a proven consuming call",
			source: aggregateCallResultPackV1 + `
func present(box: consume Box) -> Int:
    return box.count

func step() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(4)
    let box: Box = pack(words, 1)
    return present(box)
`,
		},
		{
			// Returning the struct is the producing half's shape, and its own
			// proof has to speak for the birth.
			name: "the struct is returned",
			source: aggregateCallResultPackV1 + `
func step() -> Box
uses alloc, mem:
    var words: []i32 = core.make_i32(4)
    let box: Box = pack(words, 1)
    return box
`,
		},
		{
			// A struct built in place rather than received is the sibling
			// proof's, not this one's.
			name: "the struct is built here",
			source: aggregateParameterTransferBoxV1 + `
func step() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(4)
    let box: Box = Box(words: words, count: 1)
    return box.words[0]
`,
		},
		{
			// A loop body hands the same owner over on every iteration.
			name: "the hand-off stands in a loop",
			source: aggregateCallResultPackV1 + `
func step(n: Int) -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(4)
    var i: Int = 0
    var total: Int = 0
    while i < n:
        let box: Box = pack(words, 1)
        total = total + box.words[0]
        i = i + 1
    return total
`,
		},
		{
			// No struct at all. Nothing here raised the quarantine.
			name: "no aggregate in the function",
			source: aggregateCallResultPackV1 + `
func step() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(4)
    words[0] = 7
    return words[0]
`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			fn, checked := cleanupOnlyFuncDecl(
				t, test.source+aggregateParameterTransferMainV1, "step",
			)
			if !CheckedFunctionCanUseReleaseDataflowV1(fn, checked.FuncSigs, checked.Types) {
				t.Fatal("dataflow gate rejected the aggregate lifecycle")
			}
		})
	}
}

// A frame that is handed an aggregate and owns nothing of its own holds no
// release at all: the allocation inside was born in the caller's frame, an
// aggregate parameter cannot be dropped here ("drop expects an owned value,
// got 'Store'"), and every way of acquiring one of this frame's own is
// refused below. An empty release plan is canonical by construction, which is
// the whole of this carve-out.
//
// Storing a scalar through the aggregate leaves the plan empty too, so the
// nineteenth slice admitted it. What stays refused is the store that decides
// which allocation the struct holds.
//
// The boundary these tables pin is the one the aggregate quarantine has always
// been about: a frame that *acquires* an allocation and puts it in a struct is
// a measured use-after-free on the canonical release lane, and stays refused.

// nonOwningAggregateHolds asks the predicate the way both gates ask it.
func nonOwningAggregateHolds(t *testing.T, source, name string) bool {
	t.Helper()
	fn, checked := cleanupOnlyFuncDecl(
		t,
		source+nonOwningAggregateMainV1,
		name,
	)
	sig, ok := checked.FuncSigs[fn.Name]
	if !ok {
		t.Fatalf("no signature for %q", fn.Name)
	}
	return functionHasCanonicalNonOwningAggregateFrameV1(
		fn.Decl,
		sig,
		checked.FuncSigs,
		checked.Types,
		fn.Module,
		fn.Imports,
	)
}

// Every program below needs an entry point; none of these tests says anything
// about it.
const nonOwningAggregateMainV1 = `
func main() -> Int:
    return 0
`

const nonOwningAggregateStoreV1 = `
struct Store:
    words: []i32
    count: Int
`

// A one-field carrier, so that a returned view names exactly one allocation
// and nothing has to be accounted for alongside it.
const nonOwningAggregatePropsV1 = `
struct Props:
    values: []i32
`

func checkPriorNonOwningAggregateFrameAcceptsAReader(t *testing.T) {
	for _, test := range []struct {
		name   string
		target string
		source string
	}{
		{
			// The smallest shape there is: one field read out and
			// returned as a scalar.
			name:   "a field read",
			target: "total",
			source: nonOwningAggregateStoreV1 + `
func total(store: Store) -> Int:
    return store.count
`,
		},
		{
			// lib.core.collections.hash_map_get_i32_i32_or, written
			// with one aggregate instead of two type parameters: a
			// loop over one field, a branch, an element read out of
			// another, and a scalar out.
			name:   "a loop, a branch and an element read",
			target: "find",
			source: nonOwningAggregateStoreV1 + `
func find(store: Store, needle: i32) -> Int
uses mem:
    var index: Int = 0
    for word in store.words:
        if index >= store.count:
            return -1
        if word == needle:
            return store.words[index]
        index = index + 1
    return -1
`,
		},
		{
			// lib.core.assets.asset_find: a borrowed aggregate handed
			// straight through to a helper that only reads it. The
			// hand-off is what markOwnedAllocationAggregateCoercion
			// used to quarantine the caller for.
			name:   "the aggregate handed to a borrowing helper",
			target: "find",
			source: nonOwningAggregateStoreV1 + `
func word_at(store: borrow Store, index: Int) -> i32:
    if index < 0 || index >= store.count:
        return 0
    return store.words[index]

func find(store: borrow Store, needle: i32) -> Int:
    var index: Int = 0
    while index < store.count:
        if word_at(store, index) == needle:
            return index
        index = index + 1
    return -1
`,
		},
		{
			// An `inout` parameter the frame never writes through is
			// a reader like any other.
			name:   "an inout aggregate that is only read",
			target: "peek",
			source: nonOwningAggregateStoreV1 + `
func peek(store: inout Store) -> Int:
    return store.count
`,
		},
		{
			// A scalar field written through an `inout` aggregate.
			// The store lands in a struct the caller owns and
			// creates nothing, so the empty plan stays empty.
			name:   "a scalar field written through the aggregate",
			target: "reset",
			source: nonOwningAggregateStoreV1 + `
func reset(store: inout Store) -> Int:
    store.count = 0
    return store.count
`,
		},
		{
			// An element written through the aggregate's owned
			// allocation slice field. Every such field is
			// []u8/[]u16/[]i32/[]bool, so the element is a scalar
			// and what is stored is a copy.
			name:   "an element written through the aggregate",
			target: "bump",
			source: nonOwningAggregateStoreV1 + `
func bump(store: inout Store) -> Int:
    store.words[0] = 7
    return store.count
`,
		},
		{
			// lib.core.assets.asset_declare in miniature, and the
			// row this slice exists for: a borrowed hand-off to a
			// reader -- the one thing that marked the frame -- then
			// both admitted stores. Measured: this exact shape
			// builds and exits zero on both lanes.
			name:   "a reader call and both stores",
			target: "put",
			source: nonOwningAggregateStoreV1 + `
func find(store: borrow Store, needle: i32) -> Int:
    var index: Int = 0
    while index < store.count:
        if store.words[index] == needle:
            return index
        index = index + 1
    return -1

func put(store: inout Store, value: i32) -> Int:
    let existing: Int = find(store, value)
    if existing >= 0:
        return existing
    store.words[store.count] = value
    store.count = store.count + 1
    return store.count
`,
		},
		{
			// lib.core.text.font_pack_append_ready_handle, the shape
			// 24 corpus rows stop at: a borrowed aggregate handed to
			// a reader -- which is what marks the frame -- and an
			// `inout` slice the answer is written into. The store is
			// the same scalar copy as through an aggregate's field.
			name:   "an inout slice written beside the aggregate",
			target: "append_ready",
			source: nonOwningAggregateStoreV1 + `
func find(store: borrow Store, needle: i32) -> Int
uses mem:
    var index: Int = 0
    while index < store.count:
        if store.words[index] == needle:
            return index
        index = index + 1
    return -1

func append_ready(
    store: borrow Store,
    needle: i32,
    out_handles: inout []i32,
    at: Int
) -> Int
uses mem:
    if at < 0 || at >= out_handles.len:
        return -1
    let index: Int = find(store, needle)
    if index < 0:
        return -2
    out_handles[at] = store.words[index]
    return 0
`,
		},
		{
			// Both reads a borrowed slice admits: an element, which
			// is a scalar, and `len`, which a slice declares
			// alongside `ptr` and nothing else.
			name:   "a borrowed slice read beside the aggregate",
			target: "total",
			source: nonOwningAggregateStoreV1 + `
func total(store: borrow Store, extra: borrow []i32) -> Int
uses mem:
    return store.count + extra[0] + extra.len
`,
		},
		{
			// The borrowed slice travelling on, the way the
			// aggregate already could. The callee borrows it, so
			// nothing is transferred here either.
			name:   "the borrowed slice handed to a borrowing helper",
			target: "total",
			source: nonOwningAggregateStoreV1 + `
func sum(values: borrow []i32, count: Int) -> Int
uses mem:
    var running: Int = 0
    var index: Int = 0
    while index < count && index < values.len:
        running = running + values[index]
        index = index + 1
    return running

func total(store: borrow Store, extra: borrow []i32) -> Int
uses mem:
    return sum(extra, store.count)
`,
		},
		{
			// lib.core.text.editable_text_input, the shape 24 corpus
			// rows stop at: a local struct that names the caller's
			// allocation a second time, is lent to a helper that
			// writes through it, and is read back into the caller's
			// aggregate. Nothing was allocated and nothing moved.
			name:   "a view over the inout aggregate",
			target: "edit",
			source: nonOwningAggregateStoreV1 + `
func fill(view: inout Store, extra: borrow []i32) -> Int
uses mem:
    if view.count >= view.words.len:
        return 0
    view.words[view.count] = extra[0]
    view.count = view.count + 1
    return 1

func edit(store: inout Store, extra: borrow []i32) -> Int
uses mem:
    var view: Store = Store(words: store.words, count: store.count)
    let written: Int = fill(view, extra)
    store.count = view.count
    return written
`,
		},
		{
			// The view answers to the same store rule its source
			// does: a scalar into its own field, a scalar into the
			// caller's allocation, and no allocation either way.
			name:   "the view written through directly",
			target: "edit",
			source: nonOwningAggregateStoreV1 + `
func edit(store: inout Store, seed: i32) -> Int
uses mem:
    var view: Store = Store(words: store.words, count: store.count)
    view.words[0] = seed
    view.count = view.count + 1
    store.count = view.count
    return view.count
`,
		},
		{
			// The other way an allocation may reach a view's field:
			// a borrowed slice parameter, whole. It was no more this
			// frame's to release inside the struct than outside it.
			name:   "a view built over the borrowed slice",
			target: "wrap",
			source: nonOwningAggregateStoreV1 + `
func wrap(store: borrow Store, extra: borrow []i32) -> Int
uses mem:
    let view: Store = Store(words: extra, count: store.count)
    return view.words[0] + view.count
`,
		},
		{
			// lib.core.text.insert_bytes, where the 24 rows above
			// land next: an inout aggregate written through, and a
			// cursor beside it that carries no allocation at all.
			// Storing into the cursor copies a scalar into a struct
			// with nothing but scalars in it.
			name:   "a scalar field of a plain struct parameter",
			target: "insert",
			source: nonOwningAggregateStoreV1 + `
struct Cursor:
    at: Int

func clamp(store: borrow Store, index: Int) -> Int:
    if index > store.count:
        return store.count
    return index

func insert(store: inout Store, cursor: inout Cursor, value: i32) -> Int
uses mem:
    let idx: Int = clamp(store, cursor.at)
    if idx >= store.words.len:
        return -1
    store.words[idx] = value
    store.count = store.count + 1
    cursor.at = idx + 1
    return 0
`,
		},
		{
			// The same store through a local. A struct built here
			// that carries no allocation was already admitted; being
			// allowed to write to it changes nothing about the
			// release plan, which is still empty.
			name:   "a scalar field of a local struct",
			target: "shift",
			source: nonOwningAggregateStoreV1 + `
struct Span:
    lo: Int
    hi: Int

func shift(store: Store) -> Int:
    var span: Span = Span(lo: 0, hi: store.count)
    span.lo = 1
    return span.hi - span.lo
`,
		},
		{
			// A plain value built here carries no allocation, so it
			// is none of this proof's business.
			name:   "a scalar struct built in the frame",
			target: "width",
			source: nonOwningAggregateStoreV1 + `
struct Span:
    lo: Int
    hi: Int

func width(store: Store) -> Int:
    let span: Span = Span(lo: 0, hi: store.count)
    return span.hi - span.lo
`,
		},
		{
			// The corpus shape, in miniature: scalar words written
			// through an `inout` slice and the frame ending with
			// that slice named inside the result. `ptr` and `len`
			// are copied; the allocation stays where the caller
			// left it and this frame releases nothing.
			name:   "the inout slice written and returned as a view",
			target: "make_props",
			source: nonOwningAggregatePropsV1 + `
func make_props(values: inout []i32, seed: Int) -> Props:
    var i: Int = 0
    while i < values.len:
        values[i] = seed + i
        i = i + 1
    return Props(values: values)
`,
		},
		{
			// The same view from two exits. Each is judged on its
			// own literal, both name the same borrowed source, and
			// neither one owes a release.
			name:   "the view returned from two exits",
			target: "make_props",
			source: nonOwningAggregatePropsV1 + `
func make_props(values: inout []i32, seed: Int) -> Props:
    if values.len == 0:
        return Props(values: values)
    values[0] = seed
    return Props(values: values)
`,
		},
		{
			// The source is a field of the inout aggregate rather
			// than a slice parameter: the same copy, one
			// indirection further in.
			name:   "the aggregate's field returned as a view",
			target: "snapshot",
			source: nonOwningAggregateStoreV1 +
				nonOwningAggregatePropsV1 + `
func snapshot(store: inout Store) -> Props:
    store.count = store.count + 1
    return Props(values: store.words)
`,
		},
		{
			// lib.core.scene.asset_at: the words are written through
			// the lent slice here and the struct is packed one frame
			// down, by a producer that cannot allocate and takes the
			// slice `inout`.
			name:   "the view built by a producer call",
			target: "at",
			source: nonOwningAggregatePropsV1 + `
func make_props(values: inout []i32) -> Props:
    return Props(values: values)

func at(values: inout []i32, seed: Int) -> Props
uses mem:
    var i: Int = 0
    while i < 4:
        values[i] = seed + i
        i = i + 1
    return make_props(values)
`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			if !nonOwningAggregateHolds(t, test.source, test.target) {
				t.Fatalf("non-owning aggregate frame refused")
			}
		})
	}
}

// One documented refusal is deliberately not a row below: handing a borrowed
// slice to a `consume` parameter. The checker stops that program before this
// predicate is asked -- "consume parameter of 'take' requires owned
// allocation authority for 'extra'; pass island/raw/borrowed slices through
// borrow or a region-specific API", measured on linux-x64 -- so a row would
// measure the checker rather than the proof. admitsCall refuses it anyway.
func checkPriorNonOwningAggregateFrameRefusesEverythingElse(t *testing.T) {
	for _, test := range []struct {
		name   string
		target string
		source string
	}{
		{
			// The aggregate leaves the frame, so something has to
			// account for the allocation on the way out. That is the
			// transfer proofs' question, not this one's.
			name:   "the aggregate is returned",
			target: "pass",
			source: nonOwningAggregateStoreV1 + `
func pass(store: Store) -> Store:
    return store
`,
		},
		{
			// A local of aggregate type is the frame taking one over.
			name:   "the aggregate is bound to a local",
			target: "copy_out",
			source: nonOwningAggregateStoreV1 + `
func copy_out(store: Store) -> Int:
    let held: Store = store
    return held.count
`,
		},
		{
			// An allocation born here is exactly what the quarantine
			// is for, however little the frame then does with it.
			name:   "the frame allocates",
			target: "grow",
			source: nonOwningAggregateStoreV1 + `
func grow(store: Store) -> Int
uses alloc, mem:
    var extra: []i32 = core.make_i32(4)
    extra[0] = store.count
    return extra[0]
`,
		},
		{
			// The store that decides which allocation the struct
			// holds: it strands the one the field held and adopts
			// another. A frame that owns nothing never does that.
			name:   "an aggregate field carrying an allocation is written",
			target: "swap_words",
			source: nonOwningAggregateStoreV1 + `
func swap_words(store: inout Store, other: Store) -> Int:
    store.words = other.words
    return store.count
`,
		},
		{
			// A store through a nested path. The struct at the end
			// of it is not one this scan tracked the type of, so
			// there is nothing to read the field's type off and no
			// argument to make.
			name:   "a field is written through a nested path",
			target: "shift",
			source: nonOwningAggregateStoreV1 + `
struct Span:
    lo: Int
    hi: Int

struct Pair:
    span: Span
    tag: Int

func shift(store: Store) -> Int:
    var pair: Pair = Pair(span: Span(lo: 0, hi: store.count), tag: 0)
    pair.span.lo = 1
    return pair.span.hi - pair.span.lo
`,
		},
		{
			// A bare mention that is neither a field read nor a call
			// argument. Taking an aggregate over is the frame
			// deciding which allocation it holds, which is the one
			// thing a reader never does.
			name:   "the aggregate is assigned over",
			target: "adopt",
			source: nonOwningAggregateStoreV1 + `
func adopt(store: inout Store, other: Store) -> Int:
    store = other
    return store.count
`,
		},
		{
			// An allocation born here, put straight into the
			// result. That is the shape the aggregate quarantine
			// exists for, and the frame being a reader otherwise
			// changes nothing about it.
			name:   "the returned view holds an allocation born here",
			target: "rebuild",
			source: nonOwningAggregatePropsV1 + `
func rebuild(values: inout []i32) -> Props
uses alloc, mem:
    return Props(values: core.make_i32(4))
`,
		},
		{
			// An optional carrying the view. The view rule reads
			// the declared fields of a struct, and an optional
			// declares none, so there is nothing to read the
			// sources off and no argument to make.
			//
			// A bare `-> []i32` never reaches the predicate at
			// all: the checker stops the program first with
			// "borrowed slice return requires '-> borrow []i32'
			// or '.copy()'", measured on linux-x64. The guard for
			// it in nonOwningAggregateReturnV1 stays as the
			// statement of intent it is.
			name:   "an optional view is returned",
			target: "maybe",
			source: nonOwningAggregatePropsV1 + `
func maybe(values: inout []i32) -> Props?:
    return Props(values: values)
`,
		},
		{
			// Nothing carries an allocation in, so there is nothing
			// for this proof to speak about. The frame is judged by
			// whichever carve-out its own shape belongs to.
			name:   "no aggregate parameter at all",
			target: "plain",
			source: nonOwningAggregateStoreV1 + `
func plain(count: Int) -> Int:
    return count + 1
`,
		},
		{
			// A view names an allocation this frame already holds.
			// One born here is the frame acquiring something, and
			// putting it in a struct is exactly what the aggregate
			// quarantine exists for.
			name:   "a local aggregate holds an allocation of its own",
			target: "edit",
			source: nonOwningAggregateStoreV1 + `
func edit(store: inout Store) -> Int
uses alloc, mem:
    let view: Store = Store(words: core.make_i32(4), count: store.count)
    return view.count
`,
		},
		{
			// The stricter call rule, reaching a view. A by-value
			// aggregate parameter is fine for a parameter this
			// frame's own caller settled; the view is this frame's
			// to account for, and handing it over by value is a
			// transfer it has no claim to make.
			name:   "the view fills a by-value parameter",
			target: "edit",
			source: nonOwningAggregateStoreV1 + `
func widen(view: Store) -> Int:
    return view.count

func edit(store: inout Store) -> Int:
    let view: Store = Store(words: store.words, count: store.count)
    return widen(view)
`,
		},
		{
			// Only the literal makes a view. A second local bound to
			// the first is a bare mention of something this frame
			// holds, refused for the same reason the aggregate
			// parameter itself may not be bound to a local.
			name:   "the view is bound to a second local",
			target: "edit",
			source: nonOwningAggregateStoreV1 + `
func edit(store: inout Store) -> Int:
    let view: Store = Store(words: store.words, count: store.count)
    let held: Store = view
    return held.count
`,
		},
		{
			// A view is no more allowed to decide which allocation a
			// struct holds than the aggregate parameter is. The
			// write would strand the one the caller handed in.
			name:   "the view's allocation field is written",
			target: "edit",
			source: nonOwningAggregateStoreV1 + `
func edit(store: inout Store, other: Store) -> Int:
    var view: Store = Store(words: store.words, count: store.count)
    view.words = other.words
    return view.count
`,
		},
		{
			// A by-value owned allocation slice parameter. Whether
			// this frame owes it a release is the transfer proofs'
			// question; a `borrow` or `inout` one is admitted above,
			// because that one was never transferred.
			name:   "a by-value owned slice parameter beside the aggregate",
			target: "mix",
			source: nonOwningAggregateStoreV1 + `
func mix(store: Store, extra: []i32) -> Int
uses mem:
    return store.count + extra[0]
`,
		},
		{
			// A local of slice type is the frame taking the
			// allocation over, exactly as a local of aggregate type
			// is. Measured: this program builds and runs today,
			// because nothing marks the frame -- the predicate is
			// still asked, and still has to say no.
			name:   "the borrowed slice is bound to a local",
			target: "hold",
			source: nonOwningAggregateStoreV1 + `
func hold(store: borrow Store, extra: inout []i32) -> Int
uses mem:
    let held: []i32 = extra
    return held[0]
`,
		},
		{
			// Deciding which allocation the caller's slice variable
			// holds strands the one it held, the same defect as
			// `store.words = other.words`.
			name:   "the borrowed slice is assigned over",
			target: "adopt",
			source: nonOwningAggregateStoreV1 + `
func adopt(store: borrow Store, extra: inout []i32, other: inout []i32) -> Int
uses mem:
    extra = other
    return extra[0]
`,
		},
		{
			// The row the stricter call rule exists for. Not-consumed
			// is enough for an aggregate, whose by-value parameter
			// takes a copy of the struct; a by-value slice parameter
			// is a transfer, and the checker lets an `inout`
			// argument fill one -- measured on linux-x64, where the
			// same call written with a `borrow` argument is refused
			// outright as "borrowed value derived from 'extra'
			// cannot be passed to non-borrow parameter".
			name:   "the borrowed slice fills a by-value parameter",
			target: "pass_on",
			source: nonOwningAggregateStoreV1 + `
func widen(values: []i32) -> Int
uses mem:
    return values.len

func pass_on(store: borrow Store, extra: inout []i32) -> Int
uses mem:
    return store.count + widen(extra)
`,
		},
		{
			// The producer claims the slice by value. Nothing goes
			// wrong today -- a by-value slice parameter arrives as a
			// `val`, so the producer can neither write through it nor
			// drop it -- but the signature says a transfer happened
			// and the caller still owns the allocation.
			name:   "the producer takes the slice by value",
			target: "at",
			source: nonOwningAggregatePropsV1 + `
func make_props(values: []i32) -> Props:
    return Props(values: values)

func at(values: inout []i32) -> Props:
    return make_props(values)
`,
		},
		{
			// The producer declares `alloc`, so the allocation the
			// result carries may be one it minted rather than the one
			// it was lent. Tetra propagates the effect through calls,
			// so a producer without it cannot allocate transitively.
			name:   "the producer may allocate",
			target: "at",
			source: nonOwningAggregatePropsV1 + `
func make_props(values: inout []i32, fresh: Int) -> Props
uses alloc, mem:
    if fresh > 0:
        return Props(values: core.make_i32(4))
    return Props(values: values)

func at(values: inout []i32) -> Props
uses alloc, mem:
    return make_props(values, 0)
`,
		},
		{
			// Nothing this frame was lent reaches the producer, so
			// whatever allocation comes back was sourced somewhere
			// the frame cannot see. Reading it out of the aggregate
			// inside the producer would be sound; proving that needs
			// the aggregate to count as a source, which it does not
			// yet.
			name:   "the producer is handed nothing from here",
			target: "at",
			source: nonOwningAggregateStoreV1 +
				nonOwningAggregatePropsV1 + `
func make_props(store: inout Store) -> Props:
    return Props(values: store.words)

func at(store: inout Store) -> Props:
    return make_props(store)
`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			if nonOwningAggregateHolds(t, test.source, test.target) {
				t.Fatalf("non-owning aggregate frame admitted")
			}
		})
	}
}

func TestAggregateSemanticRegressionShapesV1(t *testing.T) {
	for _, test := range []struct {
		name string
		run  func(*testing.T)
	}{
		{
			name: "AggregateParameterTransferAcceptsABranchingPassThrough",
			run:  checkPriorAggregateParameterTransferAcceptsABranchingPassThrough,
		},
		{
			name: "AggregateParameterTransferRefusesAWiderPassThrough",
			run:  checkPriorAggregateParameterTransferRefusesAWiderPassThrough,
		},
		{
			name: "AggregateConsumeSinkAcceptsAHandedOverStruct",
			run:  checkPriorAggregateConsumeSinkAcceptsAHandedOverStruct,
		},
		{
			name: "AggregateConsumeSinkRefusals",
			run:  checkPriorAggregateConsumeSinkRefusals,
		},
		{
			name: "AggregateReleaseLifecycleAcceptsAnEnumPayload",
			run:  checkPriorAggregateReleaseLifecycleAcceptsAnEnumPayload,
		},
		{
			name: "AggregateReleaseLifecycleRefusesAWiderEnumPayload",
			run:  checkPriorAggregateReleaseLifecycleRefusesAWiderEnumPayload,
		},
		{
			name: "AggregateReleaseLifecycleLeavesAPayloadFreeEnumToCleanupOnly",
			run:  checkPriorAggregateReleaseLifecycleLeavesAPayloadFreeEnumToCleanupOnly,
		},
		{
			name: "AggregateEscapeAdmitsTheAllocationItHandsOut",
			run:  checkPriorAggregateEscapeAdmitsTheAllocationItHandsOut,
		},
		{
			name: "AggregateEscapeRefusesEverythingElse",
			run:  checkPriorAggregateEscapeRefusesEverythingElse,
		},
		{
			name: "AggregateEscapeQuarantineFollowsTheSeededDescriptor",
			run:  checkPriorAggregateEscapeQuarantineFollowsTheSeededDescriptor,
		},
		{
			name: "AggregateEscapeOwnedFieldNamesTheSingleOwnedField",
			run:  checkPriorAggregateEscapeOwnedFieldNamesTheSingleOwnedField,
		},
		{
			name: "AggregateCallResultReadAcceptsAnOptionalCarrier",
			run:  checkPriorAggregateCallResultReadAcceptsAnOptionalCarrier,
		},
		{
			name: "AggregateCallResultReadRefusesAWiderCarrier",
			run:  checkPriorAggregateCallResultReadRefusesAWiderCarrier,
		},
		{
			name: "CleanupOnlyPredicateAcceptsAnOptionalCarrier",
			run:  checkPriorCleanupOnlyPredicateAcceptsAnOptionalCarrier,
		},
		{
			name: "CleanupOnlyPredicateRefusesAWiderCarrier",
			run:  checkPriorCleanupOnlyPredicateRefusesAWiderCarrier,
		},
		{
			name: "AggregateReleaseLifecycleAcceptsAnOptionalField",
			run:  checkPriorAggregateReleaseLifecycleAcceptsAnOptionalField,
		},
		{
			name: "AggregateReleaseLifecycleRefusesAWiderOptional",
			run:  checkPriorAggregateReleaseLifecycleRefusesAWiderOptional,
		},
		{
			name: "AggregateReleaseLifecycleAcceptsControlFlow",
			run:  checkPriorAggregateReleaseLifecycleAcceptsControlFlow,
		},
		{
			name: "AggregateReleaseLifecycleRefusesWiderControlFlow",
			run:  checkPriorAggregateReleaseLifecycleRefusesWiderControlFlow,
		},
		{
			name: "AggregateFieldDropReportsCanonicalOwner",
			run:  checkPriorAggregateFieldDropReportsCanonicalOwner,
		},
		{
			name: "OwnedSliceDropWithoutAliasKeepsItsOwnName",
			run:  checkPriorOwnedSliceDropWithoutAliasKeepsItsOwnName,
		},
		{
			name: "AggregateParameterTransferAcceptsAPassThrough",
			run:  checkPriorAggregateParameterTransferAcceptsAPassThrough,
		},
		{
			name: "AggregateParameterTransferRefusesEveryOtherShape",
			run:  checkPriorAggregateParameterTransferRefusesEveryOtherShape,
		},
		{
			name: "AggregateCallResultReadAcceptsAReceivedStruct",
			run:  checkPriorAggregateCallResultReadAcceptsAReceivedStruct,
		},
		{
			name: "AggregateCallResultDataflowGeneralizesTransfers",
			run:  checkPriorAggregateCallResultDataflowGeneralizesTransfers,
		},
		{
			name: "NonOwningAggregateFrameAcceptsAReader",
			run:  checkPriorNonOwningAggregateFrameAcceptsAReader,
		},
		{
			name: "NonOwningAggregateFrameRefusesEverythingElse",
			run:  checkPriorNonOwningAggregateFrameRefusesEverythingElse,
		},
	} {
		t.Run(test.name, test.run)
	}
}

// checkReleaseDataflowLaneV1 checks one program on the default lane, or on the
// canonical linux-x64 --memory-runtime-v2 lane when canonical is set.
func checkReleaseDataflowLaneV1(
	program *frontend.Program, canonical bool,
) (*CheckedProgram, error) {
	if !canonical {
		return Check(program)
	}
	file := &frontend.FileAST{
		Enums: program.Enums, Structs: program.Structs, Funcs: program.Funcs,
	}
	return CheckWorldOpt(&module.World{
		Files:    []*frontend.FileAST{file},
		ByModule: map[string]*frontend.FileAST{"": file},
	}, CheckOptions{RequireMain: true, CanonicalAggregateReleaseV1: true})
}
