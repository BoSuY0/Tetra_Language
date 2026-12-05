package memory_test

import (
	"runtime"
	"strings"
	"testing"

	"tetra_language/compiler/internal/testkit"
)

func TestReleaseLifecycleDataflowV1(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, test := range []struct {
		name, body, want string
	}{
		{"rewritten_core_borrow_condition", `
func step(n: Int) -> Int
uses alloc, mem:
    var xs: []u8 = core.make_u8(4)
    xs[0] = 7
    if core.slice_borrow_u8(xs)[0] == 0:
        return xs[0] - 7
    return xs[0] - 7

func main() -> Int
uses alloc, mem:
    return step(1)
`, ""},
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
`, ""},
		{"short_circuit_the_owner_read_in_a_short_circuit_while_condition", `
func main() -> Int
uses alloc, mem:
    var a: []u8 = core.make_u8(64)
    var i: Int = 0
    let ok: Bool = true
    a[0] = 7
    while ok && a[0] > 0:
        i = i + 1
        if i > 2:
            a[0] = 0
    drop(a)
    return 0
`, ""},
		{"short_circuit_the_owner_read_in_a_short_circuit_condition", `
func main() -> Int
uses alloc, mem:
    var a: []u8 = core.make_u8(64)
    let p: Bool = true
    a[0] = 7
    if p && a[0] == 7:
        a[1] = 9
    drop(a)
    return 0
`, ""},
		{"catch_a_bare_call_between_the_birth_and_the_release", `
func helper(x: Int) -> Int:
    return x + 1

func main() -> Int
uses alloc, mem:
    var a: []u8 = core.make_u8(64)
    a[0] = 7
    let n: Int = helper(3)
    a[1] = 9
    drop(a)
    if n == 4:
        return 0
    return 1
`, ""},
		{"catch_an_arm_hands_the_owner_to_a_call", catchThrowerSource + `
func sink(buf: []u8) -> Int:
    return buf[0]

func main() -> Int
uses alloc, mem:
    var a: []u8 = core.make_u8(64)
    a[0] = 7
    let n: Int = catch risky(false):
    case _:
        sink(a)
    drop(a)
    return n - 7
`, ""},
		{"match_expr_an_arm_hands_the_owner_to_a_call", `
func head(s: []u8) -> Int:
    return s[0]

func main() -> Int
uses alloc, mem:
    let t: Int = 1
    var a: []u8 = core.make_u8(64)
    a[0] = 7
    let n: Int = match t:
    case 1:
        head(a)
    case _:
        0
    drop(a)
    return n - 7
`, ""},
		{"match_expr_an_arm_calls_while_the_owner_is_live", `
func pick(t: Int) -> Int:
    return t + 1

func main() -> Int
uses alloc, mem:
    let t: Int = 1
    var a: []u8 = core.make_u8(64)
    a[0] = 7
    let n: Int = match t:
    case 1:
        pick(t)
    case _:
        0
    drop(a)
    return n - 2
`, ""},
		{"for_range_reassigned_every_iteration_and_released_once", `
func main() -> Int
uses alloc, mem:
    var total: Int = 0
    var a: []u8 = core.make_u8(64)
    for i in 0..<4:
        a = core.make_u8(64)
        a[0] = 3
        total = total + a[0]
    drop(a)
    return total - 12
`, ""},
		{"for_range_continue_skips_the_release", `
func main() -> Int
uses alloc, mem:
    var total: Int = 0
    for i in 0..<4:
        var a: []u8 = core.make_u8(64)
        a[0] = 3
        if i == 2:
            continue
        total = total + a[0]
        drop(a)
    return total - 9
`, ""},
		{"for_range_break_skips_the_release", `
func main() -> Int
uses alloc, mem:
    var total: Int = 0
    for i in 0..<4:
        var a: []u8 = core.make_u8(64)
        a[0] = 3
        if i == 2:
            break
        total = total + a[0]
        drop(a)
    return total - 6
`, ""},
		{"match_iflet_break_out_of_a_match_arm_before_the_release", `
enum Choice:
    case left
    case right

func main() -> Int
uses alloc, mem:
    var c: Choice = Choice.left
    var a: []u8 = core.make_u8(16)
    var index: Int = 0
    while index < 4:
        match c:
        case Choice.left:
            break
        case _:
            index = index + 1
    drop(a)
    return 0
`, ""},
		{"match_iflet_call_between_the_birth_and_the_match", `
enum Choice:
    case left
    case right

func touch(x: Int) -> Int:
    return x + 1

func main() -> Int
uses alloc, mem:
    var c: Choice = Choice.left
    var a: []u8 = core.make_u8(16)
    var k: Int = touch(1)
    match c:
    case Choice.left:
        drop(a)
    case _:
        drop(a)
    return 0
`, ""},
		{"match_iflet_birth_in_one_arm_released_after_the_match", `
enum Choice:
    case left
    case right

func main() -> Int
uses alloc, mem:
    var c: Choice = Choice.left
    match c:
    case Choice.left:
        var a: []u8 = core.make_u8(16)
        a[0] = 1
    case _:
        var b: Int = 1
    return 0
`, ""},
		{"branch_diamond_released_on_one_arm_only", `
func main() -> Int
uses alloc, mem:
    var flag: Bool = true
    var a: []u8 = core.make_u8(16)
    if flag:
        drop(a)
    return 0
`, "owned allocation 'a' is not released on every path"},
		{"branch_diamond_call_between_the_birth_and_the_arms", `
func touch(x: Int) -> Int:
    return x + 1

func main() -> Int
uses alloc, mem:
    var flag: Bool = true
    var a: []u8 = core.make_u8(16)
    var k: Int = touch(1)
    if flag:
        drop(a)
    else:
        drop(a)
    return 0
`, ""},
		{"branch_diamond_return_inside_a_loop_before_the_release", `
func main() -> Int
uses alloc, mem:
    var index: Int = 0
    var a: []u8 = core.make_u8(16)
    while index < 4:
        if index > 2:
            return 0
        index = index + 1
    drop(a)
    return 0
`, ""},
		{"branch_diamond_break_inside_a_loop_before_the_release", `
func main() -> Int
uses alloc, mem:
    var index: Int = 0
    var a: []u8 = core.make_u8(16)
    while index < 4:
        if index > 2:
            break
        index = index + 1
    drop(a)
    return 0
`, ""},
		{"cleanup_only_an_owner_born_inside_a_loop_body", `
func main() -> Int
uses alloc, mem:
    var i: Int = 0
    var total: Int = 0
    while i < 4:
        var a: []u8 = core.make_u8(4)
        a[0] = 1
        total = total + a[0]
        i = i + 1
    return total - 4
`, ""},
		{"cleanup_only_an_owner_returned_from_one_arm", `
func build(flag: Bool) -> []u8
uses alloc, mem:
    var xs: []u8 = core.make_u8(4)
    xs[0] = 7
    if flag:
        return xs
    return xs

func main() -> Int
uses alloc, mem:
    var xs: []u8 = build(true)
    var first: Int = xs[0]
    drop(xs)
    return first - 7
`, ""},
		{"cleanup_only_an_explicit_drop_beside_a_planned_one", `
func main() -> Int
uses alloc, mem:
    var flag: Bool = true
    var xs: []u8 = core.make_u8(4)
    var ys: []u8 = core.make_u8(4)
    xs[0] = 7
    ys[0] = 7
    var total: Int = 0
    if flag:
        total = xs[0] + ys[0]
    drop(ys)
    return total - 14
`, ""},
		{"block_local_call_between_birth_and_release", `
func touch(x: Int) -> Int:
    return x + 1

func main() -> Int
uses alloc, mem:
    var index: Int = 0
    while index < 4:
        if index > 1:
            var a: []u8 = core.make_u8(16)
            var k: Int = touch(index)
            drop(a)
        index = index + 1
    return 0
`, ""},
		{"block_local_owner_handed_to_a_callee", `
func sink(buf: []u8) -> Int:
    return 1

func main() -> Int
uses alloc, mem:
    var index: Int = 0
    while index < 4:
        if index > 1:
            var a: []u8 = core.make_u8(16)
            var k: Int = sink(a)
            drop(a)
        index = index + 1
    return 0
`, ""},
		{"block_local_birth_without_a_release", `
func main() -> Int
uses alloc, mem:
    var index: Int = 0
    while index < 4:
        if index > 1:
            var a: []u8 = core.make_u8(16)
            a[0] = 1
        index = index + 1
    return 0
`, ""},
		{"iterated_owner_the_owner_behind_a_call_as_the_iterable", `
func widen(a: []u8) -> borrow []u8:
    return a

func main() -> Int
uses alloc, mem:
    var xs: []u8 = core.make_u8(4)
    var total: Int = 0
    for v in widen(xs):
        total = total + v
    drop(xs)
    return total
`, ""},
		{"iterated_owner_the_owner_named_in_a_bound", `
func size(a: []u8) -> Int:
    return 2

func main() -> Int
uses alloc, mem:
    var xs: []u8 = core.make_u8(4)
    var total: Int = 0
    for i in 0..<size(xs):
        total = total + i
    drop(xs)
    return total - 1
`, ""},
		{"iterated_owner_a_break_inside_the_loop_over_the_owner", `
func main() -> Int
uses alloc, mem:
    var xs: []u8 = core.make_u8(4)
    xs[0] = 9
    var total: Int = 0
    for v in xs:
        total = total + v
        if total > 0:
            break
    drop(xs)
    return total - 9
`, ""},
		{"iterated_owner_a_return_inside_the_loop_over_the_owner", `
func main() -> Int
uses alloc, mem:
    var xs: []u8 = core.make_u8(4)
    var total: Int = 0
    for v in xs:
        total = total + v
        return total
    drop(xs)
    return total
`, ""},
		{"for_range_preheader_the_owner_read_inside_a_short_circuit_bound", `
func pick(b: Bool) -> Int:
    if b:
        return 3
    return 1

func main() -> Int
uses alloc, mem:
    let p: Bool = true
    var a: []u8 = core.make_u8(64)
    a[0] = 7
    var total: Int = 0
    for i in 0..<pick(p && a[0] > 0):
        total = total + 1
    drop(a)
    return total - 3
`, ""},
		{"for_range_preheader_the_owner_is_the_iterable_behind_a_branch", `
func pass(b: Bool, xs: borrow []u8) -> borrow []u8:
    if b:
        return xs
    return xs

func main() -> Int
uses alloc, mem:
    let p: Bool = true
    let q: Bool = true
    var xs: []u8 = core.make_u8(4)
    var total: Int = 0
    for v in pass(p && q, xs):
        var a: []u8 = core.make_u8(64)
        a[0] = 3
        total = total + a[0]
        drop(a)
    drop(xs)
    return total - 12
`, ""},
		{"loop_local_owner_passed_to_callee_inside_loop", `
func sink(b: []u8) -> Int:
    return b[0]

func main() -> Int
uses alloc, mem:
    var index: Int = 0
    var total: Int = 0
    while index < 4:
        var a: []u8 = core.make_u8(16)
        a[0] = 7
        total = total + sink(a)
        drop(a)
        index = index + 1
    return total - 28
`, ""},
		{"nested_control_flow_a_nested_arm_passes_the_owner_to_a_call", `
enum Kind:
    case small
    case big

func sink(buf: []u8) -> Int:
    return buf[0]

func main() -> Int
uses alloc, mem:
    let k: Kind = Kind.small
    let j: Kind = Kind.big
    var a: []u8 = core.make_u8(64)
    a[0] = 7
    let n: Int = match k:
    case Kind.small:
        match j:
        case Kind.small:
            1
        case Kind.big:
            sink(a)
    case Kind.big:
        9
    drop(a)
    return n - 7
`, ""},
		{"nested_control_flow_a_bare_call_in_a_nested_arm", `
enum Kind:
    case small
    case big

func helper(x: Int) -> Int:
    return x + 1

func main() -> Int
uses alloc, mem:
    let k: Kind = Kind.small
    let j: Kind = Kind.big
    var a: []u8 = core.make_u8(64)
    a[0] = 7
    let n: Int = match k:
    case Kind.small:
        match j:
        case Kind.small:
            1
        case Kind.big:
            helper(3)
    case Kind.big:
        9
    a[1] = 9
    drop(a)
    return n - 4
`, ""},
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
`, ""},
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
`, ""},
		{"double_release", `
    var a: []u8 = core.make_u8(4)
    if flag:
        drop(a)
    else:
        drop(a)
    drop(a)
    return 0
`, "owned allocation 'a' is released twice"},
		{"use_after_release", `
    var a: []u8 = core.make_u8(4)
    if flag:
        drop(a)
    else:
        drop(a)
    return a[0]
`, "owned allocation 'a' is used after release"},
		{"one_arm_leaks", `
    var a: []u8 = core.make_u8(4)
    if flag:
        drop(a)
    return 0
`, "owned allocation 'a' is not released on every path"},
		{"return_before_drop", `
    var a: []u8 = core.make_u8(4)
    while flag:
        return 0
    drop(a)
    return 0
`, ""},
		{"break_cleanup", `
    while flag:
        var a: []u8 = core.make_u8(4)
        if flag:
            break
        drop(a)
    return 0
`, ""},
		{"continue_cleanup", `
    while flag:
        var a: []u8 = core.make_u8(4)
        flag = false
        if flag == false:
            continue
        drop(a)
    return 0
`, ""},
		{"match_leak", `
    var a: []u8 = core.make_u8(4)
    match 1:
        case 1:
            drop(a)
        case _:
            var n: Int = 1
    return 0
`, "owned allocation 'a' is not released on every path"},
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
`, ""},
		{"overwrite_loop", `
    var a: []u8 = core.make_u8(4)
    var n: Int = 0
    while n < 4:
        a = core.make_u8(8)
        a[0] = n
        n = n + 1
    drop(a)
    return n - 4
`, ""},
		{"overwrite_cleanup", `
    var a: []u8 = core.make_u8(4)
    var n: Int = 0
    while n < 4:
        a = core.make_u8(8)
        n = n + 1
    return n - 4
`, ""},
		{"loop_cleanup", `
    var n: Int = 0
    var total: Int = 0
    while n < 4:
        var a: []u16 = core.make_u16(4)
        a[0] = 3
        total = total + a[0]
        n = n + 1
    return total - 12
`, ""},
		{"arm_cleanup", `
    var total: Int = 0
    if flag:
        var a: []i32 = core.make_i32(4)
        a[0] = 7
        total = a[0]
    return total - 7
`, ""},
		{"mixed_cleanup", `
    var a: []u8 = core.make_u8(4)
    var b: []u8 = core.make_u8(4)
    if flag:
        a[0] = 3
    drop(a)
    return 0
`, ""},
		{"short_circuit_reads", `
    var a: []u8 = core.make_u8(4)
    a[0] = 7
    if flag && a[0] == 7:
        flag = false
    while flag || a[0] != 7:
        return 1
    drop(a)
    return 0
`, ""},
		{"iterated_break", `
    var a: []u8 = core.make_u8(4)
    for v in a:
        break
    drop(a)
    return 0
`, ""},
		{"iterated_return", `
    var a: []u8 = core.make_u8(4)
    for v in a:
        return 0
    drop(a)
    return 0
`, ""},
		{"unused_loop_cleanup", `
    while flag:
        var a: []u8 = core.make_u8(4)
        flag = false
    return 0
`, ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			source := "func main() -> Int\nuses alloc, mem:\n" +
				"    var flag: Bool = true\n" + test.body
			if strings.HasPrefix(strings.TrimSpace(test.body), "func ") ||
				strings.HasPrefix(strings.TrimSpace(test.body), "enum ") ||
				strings.HasPrefix(strings.TrimSpace(test.body), "struct ") {
				source = test.body
			}
			path, err := buildBlockLocalSource(t, "dataflow", source)
			if test.want != "" {
				if err == nil || !strings.Contains(err.Error(), test.want) {
					t.Fatalf("build = %v, want %q", err, test.want)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if output, err := testkit.NativeCombinedOutput(path); err != nil {
				t.Fatalf("run = %v: %s", err, output)
			}
		})
	}
}
