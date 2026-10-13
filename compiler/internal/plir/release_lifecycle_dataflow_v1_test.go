package plir

import (
	"encoding/json"
	"slices"
	"sort"
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/semantics"
)

func TestReleaseLifecycleDataflowV1(t *testing.T) {
	for _, test := range []struct {
		name, source, function, want string
		because                      string
		canonical                    bool
		change                       func(*testing.T, Function) Function
		mutate                       func(*testing.T, *Function)
		fixture                      Function
	}{
		{name: "consumed inout join", canonical: true, function: "install",
			source: dataflowConsumedInoutJoinV1},
		{name: "consumed inout join missing cleanup", canonical: true, function: "install",
			source: dataflowConsumedInoutJoinV1,
			mutate: func(t *testing.T, fn *Function) {
				count := len(fn.CleanupPlan)
				fn.CleanupPlan = slices.DeleteFunc(fn.CleanupPlan, func(action CleanupAction) bool {
					return strings.HasPrefix(action.Source, "if_else@")
				})
				if len(fn.CleanupPlan) != count-1 {
					t.Fatal("missing branch cleanup action")
				}
			}, want: "owned allocation 'replacement' is not released on every path"},
		{name: "fresh inout join", canonical: true, function: "replace", source: `struct Box:
    bytes: []u8
func replace(box: inout Box, flag: Bool) -> Int
uses alloc, mem:
    if flag:
        box.bytes = core.make_u8(8)
    return 0
func run(flag: Bool) -> Int
uses alloc, mem:
    var box: Box = Box(bytes: core.make_u8(4))
    var i: Int = 0
    while i < 4:
        let status: Int = replace(box, flag)
        i = i + 1
    if flag:
        return box.bytes.len - 8
    return box.bytes.len - 4
func main() -> Int
uses alloc, mem:
    return run(true) + run(false)
`},
		{name: "fresh inout caller loop", canonical: true, function: "run", source: `struct Box:
    bytes: []u8
func replace(box: inout Box, flag: Bool) -> Int
uses alloc, mem:
    if flag:
        box.bytes = core.make_u8(8)
    return 0
func run(flag: Bool) -> Int
uses alloc, mem:
    var box: Box = Box(bytes: core.make_u8(4))
    var i: Int = 0
    while i < 4:
        let status: Int = replace(box, flag)
        i = i + 1
    if flag:
        return box.bytes.len - 8
    return box.bytes.len - 4
func main() -> Int
uses alloc, mem:
    return run(true) + run(false)
`},
		{name: "generic returned implicit cleanup", source: `struct Box<T>:
    value: T
func wrap<T>(value: consume T) -> Box<T>:
    return Box<T>(value: value)
func main() -> Int
uses alloc, mem:
    let seed: []u8 = core.make_u8(2)
    let box: Box<[]u8> = wrap(seed)
    return box.value.len - 2
`},
		{name: "generic returned missing cleanup", source: `struct Box<T>:
    value: T
func wrap<T>(value: consume T) -> Box<T>:
    return Box<T>(value: value)
func main() -> Int
uses alloc, mem:
    let seed: []u8 = core.make_u8(2)
    let box: Box<[]u8> = wrap(seed)
    return box.value.len - 2
`,
			mutate: func(t *testing.T, fn *Function) {
				fn.CleanupPlan = nil
			}, want: "owned allocation 'box.value' is not released on every path"},
		{name: "saved aggregate alias after inout replacement", canonical: true, source: `
struct Box:
    bytes: []u8
func install(box: inout Box, bytes: []u8) -> Int:
    box.bytes = bytes
    return 0
func main() -> Int
uses alloc, mem:
    var box: Box = Box(bytes: core.make_u8(4))
    let saved: Box = Box(bytes: box.bytes)
    let replacement: []u8 = core.make_u8(8)
    let status: Int = install(box, replacement)
    return status
`, mutate: func(t *testing.T, fn *Function) {
			for i := range fn.Ops {
				if fn.Ops[i].Kind == OpReturn {
					fn.Ops[i].Inputs = []string{"saved.bytes.len"}
				}
			}
		}, want: "owned allocation 'box.bytes' is used after release"},
		{name: "outer owner replaced by alias at block exit", canonical: true, source: `
struct Box:
    bytes: []u8
func main() -> Int
uses alloc, mem:
    let replacement: []u8 = core.make_u8(8)
    var box: Box = Box(bytes: core.make_u8(4))
    if replacement.len == 8:
        box.bytes = replacement
        return 0
    return 1
`},
		{name: "borrowed initialization before owned birth", fixture: canonicalLoopOwnerProbeV1(
			"[]u8", []Operation{{ID: "initialize", Kind: OpAssign,
				Inputs: []string{"borrowed"}, Outputs: []string{"a"}}}, nil, nil, nil)},
		{name: "live owner overwritten without release", fixture: canonicalLoopOwnerProbeV1(
			"[]u8", nil, []Operation{{ID: "overwrite", Kind: OpAssign,
				Inputs: []string{"borrowed"}, Outputs: []string{"a"}}}, nil, nil),
			want: "owned allocation 'a' is not released on every path"},
		{name: "aggregate leaf leak", canonical: true, source: dataflowAggregateLeafProgramV1,
			mutate: func(t *testing.T, fn *Function) {
				fn.CleanupPlan = nil
			}, want: "owned allocation 'box.bytes' is not released on every path"},
		{name: "aggregate leaf double cleanup", canonical: true, source: dataflowAggregateLeafProgramV1,
			mutate: func(t *testing.T, fn *Function) {
				if len(fn.CleanupPlan) == 0 {
					t.Fatal("missing leaf cleanup")
				}
				fn.CleanupPlan = append(fn.CleanupPlan, fn.CleanupPlan[0])
			}, want: "owned allocation 'box.bytes' is released twice"},
		{name: "aggregate leaf use after release", canonical: true, source: `
struct Box:
    bytes: []u8
func main() -> Int
uses alloc, mem:
    let box: Box = Box(bytes: core.make_u8(8))
    if box.bytes.len == 8:
        drop(box.bytes)
    else:
        drop(box.bytes)
    return 0
`, mutate: func(t *testing.T, fn *Function) {
			for i := range fn.Ops {
				if fn.Ops[i].Kind == OpReturn {
					fn.Ops[i].Inputs = []string{"box.bytes.len"}
				}
			}
		}, want: "owned allocation 'box.bytes' is used after release"},
		{name: "entry aggregate return from loop", canonical: true, function: "relay", source: `
struct Box:
    bytes: []u8
func relay(box: consume Box, flag: Bool) -> Box:
    while flag:
        return box
    return box
func main() -> Int:
    return 0
`},
		{name: "nested aggregate leaves", canonical: true, source: `
struct Pair:
    bytes: []u8
    words: []i32
struct Nest:
    inner: Pair
func main() -> Int
uses alloc, mem:
    var n: Nest = Nest(inner: Pair(bytes: core.make_u8(8), words: core.make_i32(8)))
    if n.inner.bytes.len == 8:
        drop(n)
    else:
        drop(n)
    return 0
`},
		{name: "adopt and transfer composite", canonical: true, function: "wrap", source: `
struct Tree:
    storage: []i32
struct Wrap:
    tree: Tree
func make() -> Tree
uses alloc, mem:
    return Tree(storage: core.make_i32(8))
func wrap(flag: Bool) -> Wrap
uses alloc, mem:
    var tree: Tree = make()
    if flag:
        return Wrap(tree: tree)
    return Wrap(tree: tree)
func main() -> Int:
    return 0
`},
		{name: "borrowed call result read after release",
			fixture: canonicalLoopOwnerProbeV1("[]u8", nil,
				[]Operation{{ID: "borrow", Kind: OpCall, CallNoUnwind: true,
					CallDispatch: CallDispatchDirect, CallTarget: "borrow",
					Inputs: []string{"a"}, Outputs: []string{"view:w"}}},
				[]Operation{{ID: "read", Kind: OpGuard, Inputs: []string{"w[0] == 0"}}}, nil),
			mutate: func(t *testing.T, fn *Function) {
				fn.Values = append(fn.Values, Value{
					ID: "view:w", Kind: ValueView, Borrow: BorrowImm,
					Lifetime: Lifetime{Owner: "w"}, Escape: EscapeNoEscape,
				})
			},
			want: "owned allocation 'a' is used after release"},
		{name: "literal and unrelated field operands", fixture: canonicalLoopOwnerProbeV1(
			"[]u8", nil, nil, nil, []Operation{{
				ID: "literal_guard", Kind: OpGuard,
				Inputs: []string{"label == string:7:a-probe", "other.a"},
			}},
		)},
		{name: "entry owner", function: "retire", source: `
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
`},
		{name: "literal text is not an owner read", source: `
func label(s: String) -> Int:
    return 0

func main() -> Int
uses alloc, mem:
    let n: Int = label("a-probe")
    var a: []u8 = core.make_u8(4)
    if n == 0:
        drop(a)
    else:
        drop(a)
    return 0
`},
		{
			name: "opcode OpAllocIntent", source: dataflowBranchDiamondThrowingProgram,
			function: "run", want: "",
			change: func(t *testing.T, fn Function) Function {
				return dataflowSpliceOperationAfterBirth(t, fn, OpAllocIntent, "extra_op")
			},
		},
		{
			name: "opcode OpAggregate", source: dataflowBranchDiamondThrowingProgram,
			function: "run", want: "",
			change: func(t *testing.T, fn Function) Function {
				return dataflowSpliceOperationAfterBirth(t, fn, OpAggregate, "extra_op")
			},
		},
		{
			name: "opcode OpAssign", source: dataflowBranchDiamondThrowingProgram,
			function: "run", want: "",
			change: func(t *testing.T, fn Function) Function {
				return dataflowSpliceOperationAfterBirth(t, fn, OpAssign, "extra_op")
			},
		},
		{
			name: "opcode OpClosure", source: dataflowBranchDiamondThrowingProgram,
			function: "run", want: "",
			change: func(t *testing.T, fn Function) Function {
				return dataflowSpliceOperationAfterBirth(t, fn, OpClosure, "extra_op")
			},
		},
		{
			name: "opcode OpForSlice", source: dataflowBranchDiamondThrowingProgram,
			function: "run", want: "",
			change: func(t *testing.T, fn Function) Function {
				return dataflowSpliceOperationAfterBirth(t, fn, OpForSlice, "extra_op")
			},
		},
		{
			name: "opcode OpGlobalStore", source: dataflowBranchDiamondThrowingProgram,
			function: "run", want: "",
			change: func(t *testing.T, fn Function) Function {
				return dataflowSpliceOperationAfterBirth(t, fn, OpGlobalStore, "extra_op")
			},
		},
		{
			name: "opcode OpGuard", source: dataflowBranchDiamondThrowingProgram,
			function: "run", want: "",
			change: func(t *testing.T, fn Function) Function {
				return dataflowSpliceOperationAfterBirth(t, fn, OpGuard, "extra_op")
			},
		},
		{
			name: "opcode OpIndexLoad", source: dataflowBranchDiamondThrowingProgram,
			function: "run", want: "",
			change: func(t *testing.T, fn Function) Function {
				return dataflowSpliceOperationAfterBirth(t, fn, OpIndexLoad, "extra_op")
			},
		},
		{
			name: "opcode OpIndexStore", source: dataflowBranchDiamondThrowingProgram,
			function: "run", want: "",
			change: func(t *testing.T, fn Function) Function {
				return dataflowSpliceOperationAfterBirth(t, fn, OpIndexStore, "extra_op")
			},
		},
		{
			name: "opcode OpPrint", source: dataflowBranchDiamondThrowingProgram,
			function: "run", want: "",
			change: func(t *testing.T, fn Function) Function {
				return dataflowSpliceOperationAfterBirth(t, fn, OpPrint, "extra_op")
			},
		},
		{
			name: "opcode OpRelease", source: dataflowBranchDiamondThrowingProgram,
			function: "run", want: "",
			change: func(t *testing.T, fn Function) Function {
				return dataflowSpliceOperationAfterBirth(t, fn, OpRelease, "extra_op")
			},
		},
		{
			name: "opcode OpSliceWindow", source: dataflowBranchDiamondThrowingProgram,
			function: "run", want: "",
			change: func(t *testing.T, fn Function) Function {
				return dataflowSpliceOperationAfterBirth(t, fn, OpSliceWindow, "extra_op")
			},
		},
		{
			name: "opcode OpActorSend", source: dataflowBranchDiamondThrowingProgram,
			function: "run", want: "unsupported release operation",
			change: func(t *testing.T, fn Function) Function {
				return dataflowSpliceOperationAfterBirth(t, fn, OpActorSend, "extra_op")
			},
		},
		{
			name: "opcode OpCall", source: dataflowBranchDiamondThrowingProgram,
			function: "run", want: "unmaterialized call unwind",
			change: func(t *testing.T, fn Function) Function {
				return dataflowSpliceOperationAfterBirth(t, fn, OpCall, "extra_op")
			},
		},
		{
			name: "opcode OpControlFlowBoundary", source: dataflowBranchDiamondThrowingProgram,
			function: "run", want: "unmaterialized control flow",
			change: func(t *testing.T, fn Function) Function {
				return dataflowSpliceOperationAfterBirth(t, fn, OpControlFlowBoundary, "extra_op")
			},
		},
		{
			name: "opcode OpReturn", source: dataflowBranchDiamondThrowingProgram,
			function: "run", want: "invalid terminal position",
			change: func(t *testing.T, fn Function) Function {
				return dataflowSpliceOperationAfterBirth(t, fn, OpReturn, "extra_op")
			},
		},
		{
			name: "opcode OpThrow", source: dataflowBranchDiamondThrowingProgram,
			function: "run", want: "invalid terminal position",
			change: func(t *testing.T, fn Function) Function {
				return dataflowSpliceOperationAfterBirth(t, fn, OpThrow, "extra_op")
			},
		},
		{
			name: "opcode OpUnsafe", source: dataflowBranchDiamondThrowingProgram,
			function: "run",
			change: func(t *testing.T, fn Function) Function {
				return dataflowSpliceOperationAfterBirth(t, fn, OpUnsafe, "extra_op")
			},
		},
		{
			name: "future opcode", source: dataflowBranchDiamondThrowingProgram,
			function: "run", want: "unsupported release operation",
			change: func(t *testing.T, fn Function) Function {
				return dataflowSpliceOperationAfterBirth(t, fn, OperationKind("opcode_added_later"), "extra_op")
			},
		},
		{
			name:    "no_use_between_produce_and_drop",
			fixture: canonicalLoopOwnerProbeV1("[]u8", nil, nil, nil, nil),
			because: "the shape that already worked must keep working",
			want:    "",
		},
		{
			name: "element_load_between_produce_and_drop",
			fixture: canonicalLoopOwnerProbeV1("[]u8", nil, []Operation{
				canonicalLoopProbeOpV1("op_use", OpIndexLoad, []string{"a", "0"}, nil),
			}, nil, nil),
			because: "a load consumes the pointer and yields the element",
			want:    "",
		},
		{
			name: "element_store_between_produce_and_drop",
			fixture: canonicalLoopOwnerProbeV1("[]u8", nil, []Operation{
				canonicalLoopProbeOpV1("op_use", OpIndexStore, []string{"a", "0"}, nil),
			}, nil, nil),
			because: "a store names the owner only as the destination base",
			want:    "",
		},
		{
			name: "call_between_produce_and_drop",
			fixture: canonicalLoopOwnerProbeV1("[]u8", nil, []Operation{
				canonicalLoopProbeOpV1("op_use", OpCall, []string{"a"}, []string{"local:r"}),
			}, nil, nil),
			because: "a callee may retain the owner",
			want:    "plir verifier:",
		},
		{
			name: "aggregate_between_produce_and_drop",
			fixture: canonicalLoopOwnerProbeV1("[]u8", nil, []Operation{
				canonicalLoopProbeOpV1("op_use", OpAggregate, []string{"a"}, []string{"box"}),
			}, nil, nil),
			because: "an aggregate holds the owner past the drop",
			want:    "plir verifier:",
		},
		{
			name: "assign_between_produce_and_drop",
			fixture: canonicalLoopOwnerProbeV1("[]u8", nil, []Operation{
				canonicalLoopProbeOpV1("op_use", OpAssign, []string{"a"}, []string{"keep"}),
			}, nil, nil),
			because: "a copy into another local outlives the iteration",
			want:    "plir verifier:",
		},
		{
			name: "global_store_between_produce_and_drop",
			fixture: canonicalLoopOwnerProbeV1("[]u8", nil, []Operation{
				canonicalLoopProbeOpV1("op_use", OpGlobalStore, []string{"a"}, []string{"g"}),
			}, nil, nil),
			because: "a global outlives every iteration",
			want:    "plir verifier:",
		},
		{
			name: "print_between_produce_and_drop",
			fixture: canonicalLoopOwnerProbeV1("[]u8", nil, []Operation{
				canonicalLoopProbeOpV1("op_use", OpPrint, []string{"a"}, nil),
			}, nil, nil),
			because: "handing the buffer to the runtime carries no retention proof",
			want:    "plir verifier:",
		},
		{
			name: "slice_window_between_produce_and_drop",
			fixture: canonicalLoopOwnerProbeV1("[]u8", nil, []Operation{
				canonicalLoopProbeOpV1("op_use", OpSliceWindow, []string{"a", "0"}, []string{"view:w"}),
			}, nil, nil),
			because: "a window derives an alias that can outlive the owner",
			want:    "plir verifier:",
		},
		{
			name: "unsafe_boundary_between_produce_and_drop",
			fixture: canonicalLoopOwnerProbeV1("[]u8", nil, []Operation{
				canonicalLoopProbeOpV1("op_use", OpUnsafe, []string{"a", "0"}, nil),
			}, nil, nil),
			because: "an unsafe boundary is unconstrained by construction",
			want:    "plir verifier:",
		},
		{
			name: "element_load_after_drop",
			fixture: canonicalLoopOwnerProbeV1("[]u8", nil, nil, []Operation{
				canonicalLoopProbeOpV1("op_use", OpIndexLoad, []string{"a", "0"}, nil),
			}, nil),
			because: "a load after the drop reads released memory",
			want:    "plir verifier:",
		},
		{
			name: "element_load_before_produce",
			fixture: canonicalLoopOwnerProbeV1("[]u8", []Operation{
				canonicalLoopProbeOpV1("op_use", OpIndexLoad, []string{"a", "0"}, nil),
			}, nil, nil, nil),
			because: "a load before the produce reads the previous iteration's buffer",
			want:    "plir verifier:",
		},
		{
			name: "element_load_in_header_block",
			fixture: canonicalLoopOwnerProbeV1("[]u8", nil, nil, nil, []Operation{
				canonicalLoopProbeOpV1("op_use", OpIndexLoad, []string{"a", "0"}, nil),
			}),
			because: "the header runs on an iteration where the owner is absent",
			want:    "plir verifier:",
		},
		{
			name: "element_load_redefines_the_owner",
			fixture: canonicalLoopOwnerProbeV1("[]u8", nil, []Operation{
				canonicalLoopProbeOpV1("op_use", OpIndexLoad, []string{"a", "0"}, []string{"alloc_intent:a"}),
			}, nil, nil),
			because: "an operation that defines the owner value is a second birth",
			want:    "plir verifier:",
		},
		{
			name: "owner_in_the_index_operand",
			fixture: canonicalLoopOwnerProbeV1("[]u8", nil, []Operation{
				canonicalLoopProbeOpV1("op_use", OpIndexLoad, []string{"buf", "a"}, nil),
			}, nil, nil),
			because: "only the element base reads through the owner",
			want:    "plir verifier:",
		},
		{
			name: "element_access_with_an_unexpected_operand_count",
			fixture: canonicalLoopOwnerProbeV1("[]u8", nil, []Operation{
				canonicalLoopProbeOpV1("op_use", OpIndexStore, []string{"a", "0", "a"}, nil),
			}, nil, nil),
			because: "an operand shape this proof did not classify must fail closed",
			want:    "plir verifier:",
		},
		{
			name: "element_load_on_a_non_scalar_owner_type",
			fixture: canonicalLoopOwnerProbeV1("raw.Allocation", nil, []Operation{
				canonicalLoopProbeOpV1("op_use", OpIndexLoad, []string{"a", "0"}, nil),
			}, nil, nil),
			because: "a load from a non-scalar owner can yield another owner",
			want:    "plir verifier:",
		},
		{name: "transfer_or_cleanup", source: `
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
`, want: ""},
		{name: "both_scopes_cleanup", source: `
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
`, want: ""},
		{name: "one_arm_leaks", source: `
    var a: []u8 = core.make_u8(4)
    if flag:
        drop(a)
    return 0
`, want: "owned allocation 'a' is not released on every path"},
		{name: "return_before_drop", source: `
    var a: []u8 = core.make_u8(4)
    while flag:
        return 0
    drop(a)
    return 0
`, want: ""},
		{name: "break_cleanup", source: `
    while flag:
        var a: []u8 = core.make_u8(4)
        if flag:
            break
        drop(a)
    return 0
`, want: ""},
		{name: "continue_cleanup", source: `
    while flag:
        var a: []u8 = core.make_u8(4)
        flag = false
        if flag == false:
            continue
        drop(a)
    return 0
`, want: ""},
		{name: "match_leak", source: `
    var a: []u8 = core.make_u8(4)
    match 1:
        case 1:
            drop(a)
        case _:
            var n: Int = 1
    return 0
`, want: "owned allocation 'a' is not released on every path"},
		{name: "match_break", source: `
    while flag:
        var a: []u8 = core.make_u8(4)
        match 1:
            case 1:
                break
            case _:
                drop(a)
        flag = false
    return 0
`, want: ""},
		{name: "overwrite_loop", source: `
    var a: []u8 = core.make_u8(4)
    var n: Int = 0
    while n < 4:
        a = core.make_u8(8)
        a[0] = n
        n = n + 1
    drop(a)
    return n - 4
`, want: ""},
		{name: "loop_cleanup", source: `
    var n: Int = 0
    var total: Int = 0
    while n < 4:
        var a: []u16 = core.make_u16(4)
        a[0] = 3
        total = total + a[0]
        n = n + 1
    return total - 12
`, want: ""},
		{name: "arm_cleanup", source: `
    var total: Int = 0
    if flag:
        var a: []i32 = core.make_i32(4)
        a[0] = 7
        total = a[0]
    return total - 7
`, want: ""},
		{name: "mixed_cleanup", source: `
    var a: []u8 = core.make_u8(4)
    var b: []u8 = core.make_u8(4)
    if flag:
        a[0] = 3
    drop(a)
    return 0
`, want: ""},
		{name: "short_circuit_reads", source: `
    var a: []u8 = core.make_u8(4)
    a[0] = 7
    if flag && a[0] == 7:
        flag = false
    while flag || a[0] != 7:
        return 1
    drop(a)
    return 0
`, want: ""},
		{name: "iterated_break", source: `
    var a: []u8 = core.make_u8(4)
    for v in a:
        break
    drop(a)
    return 0
`, want: ""},
		{name: "iterated_return", source: `
    var a: []u8 = core.make_u8(4)
    for v in a:
        return 0
    drop(a)
    return 0
`, want: ""},
		{name: "unused_loop_cleanup", source: `
    while flag:
        var a: []u8 = core.make_u8(4)
        flag = false
    return 0
`, want: ""},
		{name: "dataflowBlockLocalBranchProgram", source: dataflowBlockLocalBranchProgram},
		{name: "dataflowBranchDiamondProgram", source: dataflowBranchDiamondProgram},
		{name: "dataflowBranchDiamondEarlyReturnProgram",
			source: dataflowBranchDiamondEarlyReturnProgram},
		{name: "dataflowCleanupOnlyBranchProgram", source: dataflowCleanupOnlyBranchProgram},
		{name: "dataflowCleanupOnlyTwoExitProgram", source: dataflowCleanupOnlyTwoExitProgram},
		{name: "dataflowCleanupOnlyIteratedProgram", source: dataflowCleanupOnlyIteratedProgram},
		{name: "dataflowCleanupOnlyCallProgram", source: dataflowCleanupOnlyCallProgram},
		{name: "dataflowCleanupOnlyEarlyExitProgram", source: dataflowCleanupOnlyEarlyExitProgram},
		{name: "dataflowCleanupOnlyAggregateProgram", source: dataflowCleanupOnlyAggregateProgram},
		{name: "dataflowCleanupOnlyOptionalProgram", source: dataflowCleanupOnlyOptionalProgram},
		{name: "dataflowCleanupOnlyCarrierProgram", source: dataflowCleanupOnlyCarrierProgram},
		{name: "dataflowCleanupOnlyEnumProgram", source: dataflowCleanupOnlyEnumProgram},
		{name: "constructor handoff", source: dataflowBranchDiamondHandOffProgram, function: "tree_init"},
		{name: "released before birth", source: dataflowBlockLocalBranchProgram,
			change: dataflowMoveReleaseAcrossBlocks, want: "before birth"},
		{name: "block unknown birth", source: dataflowBlockLocalBranchProgram,
			change: func(t *testing.T, f Function) Function {
				return dataflowRetypeAllocationBirth(t, f, OpCall)
			},
			want: "invalid produce"},
		{name: "branch unknown birth", source: dataflowBranchDiamondProgram,
			change: func(t *testing.T, f Function) Function {
				return dataflowRetypeAllocationBirth(t, f, OpCall)
			},
			want: "invalid produce"},
		{name: "missing arm", source: dataflowBranchDiamondProgram,
			change: dataflowRemoveOneArmRelease, want: "is not released on every path"},
		{name: "second release at join", source: dataflowBranchDiamondProgram,
			change: dataflowMoveOneArmReleaseToTheJoin, want: "is released twice"},
		{name: "release after one-arm birth", source: dataflowOneArmBirthProgramV1,
			change: dataflowMoveBirthIntoThenArmV1,
			want:   "owned allocation 'xs' is not created on every path before release"},
		{name: "use after one-arm birth", source: dataflowOneArmBirthReadProgramV1,
			change: dataflowMoveBirthIntoThenArmV1,
			want:   "owned allocation 'xs' is not created on every path before use"},
		{name: "unmaterialized block", source: dataflowBlockLocalBranchProgram,
			change: func(t *testing.T, f Function) Function {
				return dataflowSpliceOperationBeforeRelease(t, f, OpControlFlowBoundary, "boundary")
			}, want: "unmaterialized control flow"},
		{name: "unmaterialized branch", source: dataflowBranchDiamondProgram,
			change: func(t *testing.T, f Function) Function {
				return dataflowSpliceOperationAfterBirth(t, f, OpControlFlowBoundary, "boundary")
			}, want: "unmaterialized control flow"},
		{name: "nonthrowing call in block", source: dataflowBlockLocalBranchProgram,
			change: func(t *testing.T, f Function) Function {
				return dataflowSpliceOperationBeforeRelease(t, f, OpCall, "call")
			}},
		{name: "inert assign in block", source: dataflowBlockLocalBranchProgram,
			change: func(t *testing.T, f Function) Function {
				return dataflowSpliceOperationBeforeRelease(t, f, OpAssign, "assign")
			}},
		{name: "nonthrowing call in branch", source: dataflowBranchDiamondProgram,
			change: func(t *testing.T, f Function) Function {
				return dataflowSpliceOperationAfterBirth(t, f, OpCall, "call")
			}},
		{name: "throwing call", source: dataflowBranchDiamondThrowingProgram, function: "run",
			change: func(t *testing.T, f Function) Function {
				return dataflowSpliceOperationAfterBirth(t, f, OpCall, "call")
			}, want: "unmaterialized call unwind"},
		{name: "throwing function without call",
			source:   dataflowBranchDiamondThrowingProgram,
			function: "run"},
		{name: "handoff after release",
			source:   dataflowBranchDiamondHandOffProgram,
			function: "tree_init",
			change: func(t *testing.T, f Function) Function {
				return dataflowSpliceDropUseAfterBirth(t, f, "extra_drop")
			}, want: "is released twice"},
		{name: "handoff at print", source: dataflowBranchDiamondHandOffProgram, function: "tree_init",
			change: func(t *testing.T, f Function) Function {
				return dataflowMoveHandOffTo(t, f, OpPrint, "print")
			}, want: "invalid transfer"},
		{name: "handoff at assignment",
			source:   dataflowBranchDiamondHandOffProgram,
			function: "tree_init",
			change: func(t *testing.T, f Function) Function {
				return dataflowMoveHandOffTo(t, f, OpAssign, "assign")
			}, want: "is used after release"},
		{name: "missing handoff", source: dataflowBranchDiamondHandOffProgram, function: "tree_init",
			mutate: func(t *testing.T, f *Function) {
				for i := range f.Ops {
					f.Ops[i].ReleaseUses = slices.DeleteFunc(
						f.Ops[i].ReleaseUses, func(u ReleaseUseV1) bool { return u.Role == ReleaseUseTransfer })
				}
			}, want: "is not released on every path"},
		{name: "missing cleanup", source: dataflowCleanupOnlyTwoExitProgram,
			mutate: func(t *testing.T, f *Function) { f.CleanupPlan = f.CleanupPlan[:1] },
			want:   "is not released on every path"},
		{name: "duplicate cleanup", source: dataflowCleanupOnlyBranchProgram,
			mutate: func(t *testing.T, f *Function) {
				f.CleanupPlan = append(f.CleanupPlan, f.CleanupPlan[0])
			},
			want: "is released twice"},
		{name: "unbound cleanup", source: dataflowCleanupOnlyBranchProgram,
			mutate: func(t *testing.T, f *Function) { f.CleanupPlan[0].ReleaseBindingID = "" },
			want:   "is not released on every path"},
		{name: "cleanup before birth", source: dataflowCleanupOnlyEarlyExitProgram,
			mutate: func(t *testing.T, f *Function) {
				for _, op := range f.Ops {
					if op.Kind == OpReturn {
						f.CleanupPlan[0].Source = "return@" + op.Source
						break
					}
				}
			}, want: "before birth"},
		{name: "duplicate exit source", source: dataflowCleanupOnlyTwoExitProgram,
			mutate: func(t *testing.T, f *Function) {
				source := ""
				for i := range f.Ops {
					if f.Ops[i].Kind == OpReturn {
						if source == "" {
							source = f.Ops[i].Source
						}
						f.Ops[i].Source = source
					}
				}
			}, want: "two exits"},
		{name: "indirect call", source: dataflowCleanupOnlyCallProgram,
			mutate: func(t *testing.T, f *Function) {
				for i := range f.Ops {
					if f.Ops[i].Kind == OpCall {
						f.Ops[i].CallDispatch = CallDispatchIndirect
					}
				}
			}, want: "indirect release call"},
		{name: "call writes owner", source: dataflowCleanupOnlyCallProgram,
			mutate: func(t *testing.T, f *Function) {
				for i := range f.Ops {
					if f.Ops[i].Kind == OpCall {
						f.Ops[i].Outputs = append(f.Ops[i].Outputs, f.ReleaseBindings[0].ValueID)
					}
				}
			}, want: "unbound owner write"},
		{name: "malformed element read", source: dataflowCleanupOnlyBranchProgram,
			mutate: func(t *testing.T, f *Function) {
				for i := range f.Ops {
					if f.Ops[i].Kind == OpIndexStore {
						f.Ops[i].Inputs = f.Ops[i].Inputs[:1]
					}
				}
			}, want: "invalid element"},
		{name: "read after release", source: dataflowBranchDiamondProgram,
			mutate: func(t *testing.T, f *Function) {
				for i := range f.Ops {
					if f.Ops[i].Kind == OpReturn {
						f.Ops[i].Inputs = []string{"a.len"}
					}
				}
			}, want: "is used after release"},

		{
			// The struct taken whole rather than read through one field.
			name:   "the struct is taken whole",
			source: dataflowCleanupOnlyAggregateProgram,
			want:   "is taken by aggregate",
			mutate: func(t *testing.T, fn *Function) {
				at := dataflowCleanupOnlyAggregateElementLoad(t, *fn)
				fn.Ops[at].Inputs[0] = "window"
			},
		},
		{
			// A store through the field rather than a load out of it.
			name:   "the struct field is written",
			source: dataflowCleanupOnlyAggregateProgram,
			mutate: func(t *testing.T, fn *Function) {
				at := dataflowCleanupOnlyAggregateElementLoad(t, *fn)
				fn.Ops[at].Kind = OpIndexStore
			},
		},
		{
			// The field handed to a call, which could keep it.
			name:   "the struct field is handed to a call",
			source: dataflowCleanupOnlyAggregateProgram,
			want:   "is taken by aggregate",
			mutate: func(t *testing.T, fn *Function) {
				at := dataflowCleanupOnlyAggregateElementLoad(t, *fn)
				fn.Ops[at].Kind = OpCall
			},
		},
		{
			// A write whose output is a path under the struct.
			name:   "the struct is an output",
			source: dataflowCleanupOnlyAggregateProgram,
			want:   "is taken by aggregate",
			mutate: func(t *testing.T, fn *Function) {
				at := dataflowCleanupOnlyAggregateElementLoad(t, *fn)
				fn.Ops[at].Outputs = []string{"window.bytes"}
			},
		},
		{
			// An aggregate operation that assigns a field after the fact
			// is not a construction, and is never the admitted shape.
			name:   "the aggregate operation is a field assignment",
			source: dataflowCleanupOnlyAggregateProgram,
			want:   "is taken by aggregate",
			mutate: func(t *testing.T, fn *Function) {
				for index, op := range fn.Ops {
					if op.Kind == OpAggregate {
						fn.Ops[index].Note = "aggregate field assignment"
						return
					}
				}
				t.Fatal("no aggregate operation")
			},
		},

		{
			// A guard steered by the field *and* something else is not the
			// unwrap; the second input is a value the proof has not seen.
			name:   "the guard takes a second input",
			source: dataflowCleanupOnlyOptionalProgram,
			want:   "is taken by aggregate",
			mutate: func(t *testing.T, fn *Function) {
				at := dataflowCleanupOnlyOptionalUnwrapGuard(t, *fn)
				fn.Ops[at].Inputs = append(fn.Ops[at].Inputs, "raw")
			},
		},
		{
			// The unwrap produces nothing on the operation. One that does
			// is writing somewhere this proof cannot follow.
			name:   "the guard produces an output",
			source: dataflowCleanupOnlyOptionalProgram,
			want:   "is taken by aggregate",
			mutate: func(t *testing.T, fn *Function) {
				at := dataflowCleanupOnlyOptionalUnwrapGuard(t, *fn)
				fn.Ops[at].Outputs = []string{"other"}
			},
		},
		{
			// The note is what tells an unwrap from a guard that merely
			// mentions the field in a condition of its own, which reaches
			// the verifier as source text rather than as a path.
			name:   "the guard note is a condition",
			source: dataflowCleanupOnlyOptionalProgram,
			want:   "is taken by aggregate",
			mutate: func(t *testing.T, fn *Function) {
				at := dataflowCleanupOnlyOptionalUnwrapGuard(t, *fn)
				fn.Ops[at].Note = "box.bytes != none"
			},
		},
		{
			// The same path in any other operation is the struct being
			// taken, which is what the rule refused before this slice.
			name:   "another operation takes the field",
			source: dataflowCleanupOnlyOptionalProgram,
			want:   "is taken by aggregate",
			mutate: func(t *testing.T, fn *Function) {
				at := dataflowCleanupOnlyOptionalUnwrapGuard(t, *fn)
				fn.Ops[at].Kind = OpCall
			},
		},
		{
			// A guard whose input is the struct itself rather than one
			// field of it: the whole aggregate, not an unwrap.
			name:   "the guard takes the struct whole",
			source: dataflowCleanupOnlyOptionalProgram,
			want:   "is taken by aggregate",
			mutate: func(t *testing.T, fn *Function) {
				at := dataflowCleanupOnlyOptionalUnwrapGuard(t, *fn)
				fn.Ops[at].Inputs[0] = "box"
				fn.Ops[at].Note = "box"
			},
		},

		{
			// The binding handed to a call, which could keep or free it.
			name:   "the payload is handed to a call",
			source: dataflowCleanupOnlyOptionalProgram,
			want:   "is taken by aggregate",
			mutate: func(t *testing.T, fn *Function) {
				at := dataflowCleanupOnlyOptionalPayloadLoad(t, *fn)
				fn.Ops[at].Kind = OpCall
			},
		},
		{
			// A store through the binding rather than a load out of it.
			name:   "the payload is written through",
			source: dataflowCleanupOnlyOptionalProgram,
			want:   "is taken by aggregate",
			mutate: func(t *testing.T, fn *Function) {
				at := dataflowCleanupOnlyOptionalPayloadLoad(t, *fn)
				fn.Ops[at].Kind = OpIndexStore
			},
		},
		{
			// A write whose output is a path under the binding.
			name:   "the payload is an output",
			source: dataflowCleanupOnlyOptionalProgram,
			want:   "is taken by aggregate",
			mutate: func(t *testing.T, fn *Function) {
				at := dataflowCleanupOnlyOptionalPayloadLoad(t, *fn)
				fn.Ops[at].Outputs = []string{"payload.bytes"}
			},
		},
		{
			// The binding read as something other than an element: a bare
			// path under it, which is `payload.len` in the source.
			name:   "the payload is read wider than an element",
			source: dataflowCleanupOnlyOptionalProgram,
			want:   "is taken by aggregate",
			mutate: func(t *testing.T, fn *Function) {
				at := dataflowCleanupOnlyOptionalPayloadLoad(t, *fn)
				fn.Ops[at].Inputs = []string{"payload.len"}
			},
		},

		{name: "block@line 6:5", source: dataflowCleanupOnlyBranchProgram,
			mutate: func(t *testing.T, f *Function) { f.CleanupPlan[0].Source = "block@line 6:5" },
			want:   "unmaterialized cleanup edge"},
		{name: "try_error@line 6:5", source: dataflowCleanupOnlyBranchProgram,
			mutate: func(t *testing.T, f *Function) { f.CleanupPlan[0].Source = "try_error@line 6:5" },
			want:   "unmaterialized cleanup edge"},
		{name: "foreign " + cleanupKindDefer, source: dataflowCleanupOnlyBranchProgram,
			mutate: func(t *testing.T, f *Function) { f.CleanupPlan[0].Kind = cleanupKindDefer },
			want:   "invalid owned cleanup kind"},
		{name: "foreign " + cleanupKindIslandScope, source: dataflowCleanupOnlyBranchProgram,
			mutate: func(t *testing.T, f *Function) { f.CleanupPlan[0].Kind = cleanupKindIslandScope },
			want:   "invalid owned cleanup kind"},
		{name: "explicit terminal with cleanup " + string(ReleaseUseDrop),
			source: dataflowCleanupOnlyBranchProgram,
			mutate: func(t *testing.T, f *Function) {
				for i := range f.Ops {
					if f.Ops[i].Kind == OpReturn {
						f.Ops[i].ReleaseUses = []ReleaseUseV1{{
							Role:      ReleaseUseDrop,
							BindingID: f.ReleaseBindings[0].ID,
						}}
						break
					}
				}
			},
			want: "invalid "},
		{name: "explicit terminal with cleanup " + string(ReleaseUseConsume),
			source: dataflowCleanupOnlyBranchProgram,
			mutate: func(t *testing.T, f *Function) {
				for i := range f.Ops {
					if f.Ops[i].Kind == OpReturn {
						f.Ops[i].ReleaseUses = []ReleaseUseV1{{
							Role:      ReleaseUseConsume,
							BindingID: f.ReleaseBindings[0].ID,
						}}
						break
					}
				}
			},
			want: "invalid "},
		{name: "explicit terminal with cleanup " + string(ReleaseUseTransfer),
			source: dataflowCleanupOnlyBranchProgram,
			mutate: func(t *testing.T, f *Function) {
				for i := range f.Ops {
					if f.Ops[i].Kind == OpReturn {
						f.Ops[i].ReleaseUses = []ReleaseUseV1{{
							Role:      ReleaseUseTransfer,
							BindingID: f.ReleaseBindings[0].ID,
						}}
						break
					}
				}
			},
			want: "is released twice"},
		{name: "view v.Borrow=BorrowMut", source: dataflowCleanupOnlyIteratedProgram,
			mutate: func(t *testing.T, f *Function) {
				for i := range f.Values {
					v := &f.Values[i]
					if v.Kind == ValueView {
						v.Borrow = BorrowMut
						return
					}
				}
				t.Fatal("missing view")
			},
			want: "is aliased by"},
		{name: "view v.Escape=EscapeReturn", source: dataflowCleanupOnlyIteratedProgram,
			mutate: func(t *testing.T, f *Function) {
				for i := range f.Values {
					v := &f.Values[i]
					if v.Kind == ValueView {
						v.Escape = EscapeReturn
						return
					}
				}
				t.Fatal("missing view")
			},
			want: "is aliased by"},
		{name: "view v.Kind=ValueLocal", source: dataflowCleanupOnlyIteratedProgram,
			mutate: func(t *testing.T, f *Function) {
				for i := range f.Values {
					v := &f.Values[i]
					if v.Kind == ValueView {
						v.Kind = ValueLocal
						return
					}
				}
				t.Fatal("missing view")
			},
			want: "is aliased by"},
	} {
		t.Run(test.name, func(t *testing.T) {
			source := test.source
			if !strings.HasPrefix(strings.TrimSpace(source), "func ") &&
				!strings.HasPrefix(strings.TrimSpace(source), "struct ") &&
				!strings.HasPrefix(strings.TrimSpace(source), "enum ") {
				source = "func main() -> Int\nuses alloc, mem:\n    var flag: Bool = true\n" + source
			}
			name := test.function
			if name == "" {
				name = "main"
			}
			if test.name == "transfer_or_cleanup" {
				name = "choose"
			}
			fn := test.fixture
			if fn.Name == "" {
				fn = findFunction(t, dataflowBlockLocalProgram(t, source, test.canonical), name)
			}
			if test.change != nil {
				fn = test.change(t, fn)
			}
			if test.mutate != nil {
				test.mutate(t, &fn)
			}
			err := verifyCanonicalReleaseLifecycleV1(fn)
			if test.want != "" {
				if err == nil || !strings.Contains(err.Error(), test.want) {
					t.Fatalf("verify = %v, want %q", err, test.want)
				}
				return
			}
			if err != nil {
				data, _ := json.MarshalIndent(fn, "", "  ")
				t.Fatalf("verify = %v\n%s", err, data)
			}
			if !ReleaseLifecycleHasCanonicalDataflowReleaseV1(fn) {
				t.Fatal("predicate disagrees")
			}
		})
	}
}

const dataflowConsumedInoutJoinV1 = `struct Box:
    bytes: []u8
func install(box: inout Box, replacement: consume []u8, flag: Bool) -> Int:
    if flag:
        box.bytes = replacement
    return 0
func main() -> Int
uses alloc, mem:
    var box: Box = Box(bytes: core.make_u8(4))
    let replacement: []u8 = core.make_u8(8)
    return install(box, replacement, true)
`

const dataflowAggregateLeafProgramV1 = `
struct Box:
    bytes: []u8
func main() -> Int
uses alloc, mem:
    let box: Box = Box(bytes: core.make_u8(8))
    if box.bytes.len == 8:
        return 0
    return 1
`

const dataflowBlockLocalBranchProgram = `
func main() -> Int
uses alloc, mem:
    var index: Int = 0
    var total: Int = 0
    while index < 4:
        if index > 1:
            var a: []u8 = core.make_u8(16)
            a[0] = 5
            total = total + a[0]
            drop(a)
        index = index + 1
    return total - 10
`

func dataflowBlockLocalProgram(t *testing.T, source string, canonical ...bool) *Program {
	t.Helper()
	var checked *semantics.CheckedProgram
	if len(canonical) != 0 && canonical[0] {
		file, err := frontend.ParseFile([]byte(source), "dataflow.tetra")
		if err != nil {
			t.Fatal(err)
		}
		world := &module.World{EntryModule: file.Module, Files: []*frontend.FileAST{file},
			ByModule: map[string]*frontend.FileAST{file.Module: file}}
		checked, err = semantics.CheckWorldOpt(world, semantics.CheckOptions{
			RequireMain: true, CanonicalAggregateReleaseV1: true,
		})
		if err != nil {
			t.Fatal(err)
		}
	} else {
		checked = checkedProgram(t, source)
	}
	prog, err := FromCheckedProgram(checked)
	if err != nil {
		t.Fatalf("FromCheckedProgram: %v", err)
	}
	return prog
}

func TestCalledSumReturnHasCanonicalReleaseLifecycleV1(t *testing.T) {
	prog := dataflowBlockLocalProgram(t, `func maybe(flag: Bool) -> []u8? uses alloc, mem:
    if flag:
        return make_u8(2)
    return none
func main() -> Int uses alloc, mem:
    let x: []u8? = maybe(true)
    if let y = x:
        return y.len - 2
    return 1
`, true)
	if err := VerifyProgram(prog); err != nil {
		payload, _ := json.MarshalIndent(prog, "", "  ")
		t.Fatalf("VerifyProgram: %v\n%s", err, payload)
	}
}

func TestCalledEnumReturnHasCanonicalReleaseLifecycleV1(t *testing.T) {
	prog := dataflowBlockLocalProgram(t, `enum R:
    case sent
    case not_sent([]u8)
    case indeterminate([]u8)
func choose(which: Int) -> R uses alloc, mem:
    if which == 0:
        return R.sent
    if which == 1:
        return R.not_sent(make_u8(2))
    return R.indeterminate(make_u8(3))
func main() -> Int uses alloc, mem:
    let r: R = choose(2)
    drop(r)
    return 0
`, true)
	if err := VerifyProgram(prog); err != nil {
		payload, _ := json.MarshalIndent(prog, "", "  ")
		t.Fatalf("VerifyProgram: %v\n%s", err, payload)
	}
}

func TestCalledEnumMatchConsumeHasExactReleaseAccountingV1(t *testing.T) {
	prog := dataflowBlockLocalProgram(t, `enum R:
    case sent
    case not_sent([]u8)
    case indeterminate([]u8)
func choose(which: Int) -> R uses alloc, mem:
    if which == 0:
        return R.sent
    if which == 1:
        return R.not_sent(make_u8(2))
    return R.indeterminate(make_u8(3))
func consume(bytes: consume []u8) -> Int uses mem:
    return bytes.len
func run(which: Int) -> Int uses alloc, mem:
    let r: R = choose(which)
    match r:
    case R.sent:
        return 0
    case R.not_sent(bytes):
        return consume(bytes) - 2
    case R.indeterminate(bytes):
        return bytes.len - 3
func main() -> Int uses alloc, mem:
    return run(0) + run(1) + run(2)
`, true)
	if err := VerifyProgram(prog); err != nil {
		payload, _ := json.MarshalIndent(prog, "", "  ")
		t.Fatalf("VerifyProgram: %v\n%s", err, payload)
	}
	fn := findFunction(t, prog, "run")
	if len(fn.ReleaseBindings) != 1 {
		t.Fatalf("release bindings = %#v", fn.ReleaseBindings)
	}
	binding := fn.ReleaseBindings[0]
	var tokenPaths []string
	for _, token := range binding.Tokens {
		tokenPaths = append(tokenPaths, token.LeafPath)
	}
	sort.Strings(tokenPaths)
	if !slices.Equal(tokenPaths, []string{"indeterminate.0", "not_sent.0"}) {
		t.Fatalf("release token paths = %v", tokenPaths)
	}
	produces, consumes, cleanups := 0, 0, 0
	consumeProof := ""
	for _, op := range fn.Ops {
		for _, use := range op.ReleaseUses {
			if use.BindingID != binding.ID {
				continue
			}
			switch use.Role {
			case ReleaseUseProduce:
				produces++
			case ReleaseUseConsume:
				consumes++
				if op.Kind != OpCall || op.CallTarget != "consume" ||
					!slices.Contains(op.Inputs, binding.ValueID) {
					t.Fatalf("consume operation = %#v", op)
				}
				for _, input := range op.Inputs {
					if strings.HasPrefix(input, "release_leaf@") {
						consumeProof = input
					}
				}
			}
		}
	}
	for _, action := range fn.CleanupPlan {
		if action.ReleaseBindingID == binding.ID {
			cleanups++
		}
	}
	if produces != 1 || consumes != 1 || cleanups != 2 {
		t.Fatalf(
			"release accounting produce=%d consume=%d cleanup=%d",
			produces, consumes, cleanups,
		)
	}
	proofID := valueID(ValueView, consumeProof)
	proofFound := false
	for _, value := range fn.Values {
		if value.ID == proofID {
			proofFound = value.Provenance.Root == binding.ValueID+".not_sent.0"
		}
	}
	if !proofFound {
		t.Fatalf("exact not_sent consume proof %q is absent", proofID)
	}

	tampered := *prog
	tampered.Funcs = append([]Function(nil), prog.Funcs...)
	for functionIndex := range tampered.Funcs {
		if tampered.Funcs[functionIndex].Name != "run" {
			continue
		}
		tampered.Funcs[functionIndex].Values = append(
			[]Value(nil), tampered.Funcs[functionIndex].Values...,
		)
		for valueIndex := range tampered.Funcs[functionIndex].Values {
			value := &tampered.Funcs[functionIndex].Values[valueIndex]
			if value.ID == proofID {
				value.Provenance.Root = binding.ValueID + ".indeterminate.0"
			}
		}
	}
	if err := VerifyProgram(&tampered); err == nil ||
		!strings.Contains(err.Error(), "release leaf proof") {
		t.Fatalf("tampered release leaf proof error = %v", err)
	}
}

func TestCalledOptionalMoveAndOverwriteHasCanonicalReleaseLifecycleV1(t *testing.T) {
	prog := dataflowBlockLocalProgram(t, `func maybe(flag: Bool, n: Int) -> []u8? uses alloc, mem:
    if flag:
        return make_u8(n)
    return none
func main() -> Int uses alloc, mem:
    var x: []u8? = maybe(true, 2)
    x = maybe(false, 3)
    x = maybe(true, 4)
    let y: []u8? = x
    drop(y)
    return 0
`, true)
	if err := VerifyProgram(prog); err != nil {
		payload, _ := json.MarshalIndent(prog, "", "  ")
		t.Fatalf("VerifyProgram: %v\n%s", err, payload)
	}
}

func dataflowBlockLocalSingleReleaseID(t *testing.T, fn Function) string {
	t.Helper()
	releaseID := ""
	for _, op := range fn.Ops {
		for _, use := range op.ReleaseUses {
			if use.Role != ReleaseUseDrop {
				continue
			}
			if releaseID != "" && releaseID != op.ID {
				t.Fatalf("function %s has more than one release", fn.Name)
			}
			releaseID = op.ID
		}
	}
	if releaseID == "" {
		t.Fatalf("function %s has no release", fn.Name)
	}
	return releaseID
}

func dataflowMoveReleaseAcrossBlocks(t *testing.T, fn Function) Function {
	t.Helper()
	releaseID := dataflowBlockLocalSingleReleaseID(t, fn)
	target := ""
	for _, block := range fn.Blocks {
		if block.Entry {
			target = block.ID
		}
	}
	if target == "" {
		t.Fatalf("function %s has no entry block", fn.Name)
	}
	blocks := make([]BasicBlock, 0, len(fn.Blocks))
	for _, block := range fn.Blocks {
		kept := make([]string, 0, len(block.Ops))
		for _, opID := range block.Ops {
			if opID != releaseID {
				kept = append(kept, opID)
			}
		}
		if block.ID == target {
			kept = append([]string{releaseID}, kept...)
		}
		block.Ops = kept
		blocks = append(blocks, block)
	}
	ops := make([]Operation, 0, len(fn.Ops))
	for _, op := range fn.Ops {
		if op.ID == releaseID {
			op.Block = target
		}
		ops = append(ops, op)
	}
	fn.Blocks = blocks
	fn.Ops = ops
	return fn
}

func dataflowRetypeAllocationBirth(t *testing.T, fn Function, kind OperationKind) Function {
	t.Helper()
	copied := fn
	copied.Ops = append([]Operation(nil), fn.Ops...)
	births := 0
	for index := range copied.Ops {
		if copied.Ops[index].Kind != OpAllocIntent {
			continue
		}
		copied.Ops[index].Kind = kind
		births++
	}
	if births != 1 {
		t.Fatalf("fixture has %d alloc_intent operations, want exactly 1", births)
	}
	return copied
}

func dataflowSpliceOperationBeforeRelease(
	t *testing.T,
	fn Function,
	kind OperationKind,
	id string,
) Function {
	t.Helper()
	releaseID := dataflowBlockLocalSingleReleaseID(t, fn)
	host := ""
	for _, op := range fn.Ops {
		if op.ID == releaseID {
			host = op.Block
		}
	}
	if host == "" {
		t.Fatalf("release %q has no block", releaseID)
	}
	blocks := make([]BasicBlock, 0, len(fn.Blocks))
	for _, block := range fn.Blocks {
		if block.ID != host {
			blocks = append(blocks, block)
			continue
		}
		spliced := make([]string, 0, len(block.Ops)+1)
		for _, opID := range block.Ops {
			if opID == releaseID {
				spliced = append(spliced, id)
			}
			spliced = append(spliced, opID)
		}
		block.Ops = spliced
		blocks = append(blocks, block)
	}
	fn.Blocks = blocks
	fn.Ops = append(
		append([]Operation(nil), fn.Ops...),
		Operation{ID: id, Kind: kind, Block: host},
	)
	return fn
}

const dataflowBranchDiamondEarlyReturnProgram = `
func main() -> Int
uses alloc, mem:
    var flag: Bool = true
    var a: []u8 = core.make_u8(16)
    a[0] = 7
    if flag:
        drop(a)
        return 0
    drop(a)
    return 0
`

const dataflowBranchDiamondHandOffProgram = `
struct Tree:
    storage: []i32
    len: Int

func stride() -> Int:
    return 4

func tree_init(capacity: Int) -> Tree
uses alloc, mem:
    var safe: Int = capacity
    if safe < 0:
        safe = 0
    let storage: []i32 = core.make_i32(safe * stride())
    return Tree(storage: storage, len: 0)

func main() -> Int
uses alloc, mem:
    let tree: Tree = tree_init(4)
    return tree.len + tree.storage.len - 16
`

const dataflowBranchDiamondProgram = `
func main() -> Int
uses alloc, mem:
    var flag: Bool = true
    var a: []u8 = core.make_u8(16)
    a[0] = 7
    if flag:
        var x: Int = a[0]
        drop(a)
    else:
        drop(a)
    return 0
`

func dataflowBranchDiamondReleaseIDs(t *testing.T, fn Function) []string {
	t.Helper()
	ids := []string(nil)
	for _, op := range fn.Ops {
		for _, use := range op.ReleaseUses {
			if use.Role == ReleaseUseDrop {
				ids = append(ids, op.ID)
				break
			}
		}
	}
	if len(ids) != 2 {
		t.Fatalf("fixture has %d releases, want exactly 2", len(ids))
	}
	sort.Strings(ids)
	return ids
}

const dataflowBranchDiamondThrowingProgram = `
enum Boom:
    case bad

func run(flag: Bool) -> Int throws Boom
uses alloc, mem:
    var a: []u8 = core.make_u8(16)
    a[0] = 7
    if flag:
        var x: Int = a[0]
        drop(a)
    else:
        drop(a)
    return 0

func main() -> Int:
    return 0
`

func dataflowHandOffBinding(t *testing.T, fn Function) ReleaseBindingV1 {
	t.Helper()
	if len(fn.ReleaseBindings) != 1 {
		t.Fatalf("fixture has %d bindings, want 1", len(fn.ReleaseBindings))
	}
	return fn.ReleaseBindings[0]
}

func dataflowMoveHandOffTo(
	t *testing.T,
	fn Function,
	kind OperationKind,
	id string,
) Function {
	t.Helper()
	binding := dataflowHandOffBinding(t, fn)
	fn, use, host := dataflowTakeHandOff(t, fn, binding.ID)
	fn.Ops = append(fn.Ops, Operation{
		ID:          id,
		Kind:        kind,
		Block:       host,
		Inputs:      []string{binding.ValueID},
		ReleaseUses: []ReleaseUseV1{use},
	})
	return dataflowSpliceIDBeforeTerminator(t, fn, host, id)
}

const dataflowOneArmBirthProgramV1 = `
func main() -> Int
uses alloc, mem:
    var flag: Bool = true
    var xs: []u8 = core.make_u8(4)
    var total: Int = 0
    if flag:
        total = total + 1
    return total - 1
`

const dataflowOneArmBirthReadProgramV1 = `
func main() -> Int
uses alloc, mem:
    var flag: Bool = true
    var xs: []u8 = core.make_u8(4)
    var total: Int = 0
    if flag:
        total = total + 1
    total = total + xs.len
    return total - 5
`

// dataflowMoveBirthIntoThenArmV1 moves the allocation birth to the end of the
// then arm, so the join is reached both with and without the owner created.
func dataflowMoveBirthIntoThenArmV1(t *testing.T, fn Function) Function {
	t.Helper()
	target, arm := "", ""
	for _, op := range fn.Ops {
		for _, use := range op.ReleaseUses {
			if use.Role == ReleaseUseProduce {
				target = op.ID
			}
		}
	}
	for _, block := range fn.Blocks {
		if block.Kind == "if_then" {
			arm = block.ID
		}
	}
	if target == "" || arm == "" {
		t.Fatalf("function %s has no birth %q or then arm %q", fn.Name, target, arm)
	}
	for index, block := range fn.Blocks {
		kept := slices.DeleteFunc(slices.Clone(block.Ops), func(id string) bool {
			return id == target
		})
		if block.ID == arm {
			kept = append(kept, target)
		}
		fn.Blocks[index].Ops = kept
	}
	for index := range fn.Ops {
		if fn.Ops[index].ID == target {
			fn.Ops[index].Block = arm
		}
	}
	return fn
}

func dataflowMoveOneArmReleaseToTheJoin(t *testing.T, fn Function) Function {
	t.Helper()
	target := dataflowBranchDiamondReleaseIDs(t, fn)[0]
	join := ""
	for _, block := range fn.Blocks {
		if block.Kind == "if_join" {
			join = block.ID
		}
	}
	if join == "" {
		t.Fatalf("function %s has no branch join", fn.Name)
	}
	blocks := make([]BasicBlock, 0, len(fn.Blocks))
	for _, block := range fn.Blocks {
		kept := make([]string, 0, len(block.Ops)+1)
		for _, opID := range block.Ops {
			if opID != target {
				kept = append(kept, opID)
			}
		}
		if block.ID == join {
			kept = append([]string{target}, kept...)
		}
		block.Ops = kept
		blocks = append(blocks, block)
	}
	ops := make([]Operation, 0, len(fn.Ops))
	for _, op := range fn.Ops {
		if op.ID == target {
			op.Block = join
		}
		ops = append(ops, op)
	}
	fn.Blocks = blocks
	fn.Ops = ops
	return fn
}

func dataflowRemoveHandOff(t *testing.T, fn Function) Function {
	t.Helper()
	stripped, _, _ := dataflowTakeHandOff(t, fn, dataflowHandOffBinding(t, fn).ID)
	return stripped
}

func dataflowRemoveOneArmRelease(t *testing.T, fn Function) Function {
	t.Helper()
	target := dataflowBranchDiamondReleaseIDs(t, fn)[0]
	ops := make([]Operation, 0, len(fn.Ops))
	for _, op := range fn.Ops {
		if op.ID != target {
			ops = append(ops, op)
		}
	}
	blocks := make([]BasicBlock, 0, len(fn.Blocks))
	for _, block := range fn.Blocks {
		kept := make([]string, 0, len(block.Ops))
		for _, opID := range block.Ops {
			if opID != target {
				kept = append(kept, opID)
			}
		}
		block.Ops = kept
		blocks = append(blocks, block)
	}
	fn.Ops = ops
	fn.Blocks = blocks
	return fn
}

func dataflowSpliceDropUseAfterBirth(t *testing.T, fn Function, id string) Function {
	t.Helper()
	binding := dataflowHandOffBinding(t, fn)
	host := ""
	for _, op := range fn.Ops {
		if op.Kind == OpAllocIntent && op.Block != "" {
			host = op.Block
		}
	}
	if host == "" {
		t.Fatal("fixture has no placed allocation")
	}
	fn.Ops = append(fn.Ops, Operation{
		ID:     id,
		Kind:   OpRelease,
		Block:  host,
		Inputs: []string{binding.ValueID},
		ReleaseUses: []ReleaseUseV1{{
			Role:         ReleaseUseDrop,
			BindingID:    binding.ID,
			DescriptorID: binding.DescriptorID,
		}},
	})
	return dataflowSpliceIDBeforeTerminator(t, fn, host, id)
}

func dataflowSpliceIDBeforeTerminator(
	t *testing.T,
	fn Function,
	blockID string,
	id string,
) Function {
	t.Helper()
	blocks := make([]BasicBlock, 0, len(fn.Blocks))
	placed := false
	for _, block := range fn.Blocks {
		if block.ID != blockID || len(block.Ops) == 0 {
			blocks = append(blocks, block)
			continue
		}
		cut := len(block.Ops) - 1
		spliced := make([]string, 0, len(block.Ops)+1)
		spliced = append(spliced, block.Ops[:cut]...)
		spliced = append(spliced, id)
		spliced = append(spliced, block.Ops[cut:]...)
		block.Ops = spliced
		blocks = append(blocks, block)
		placed = true
	}
	if !placed {
		t.Fatalf("block %q has no operations to splice into", blockID)
	}
	fn.Blocks = blocks
	return fn
}

func dataflowSpliceOperationAfterBirth(
	t *testing.T,
	fn Function,
	kind OperationKind,
	id string,
) Function {
	t.Helper()
	birth := ""
	host := ""
	for _, op := range fn.Ops {
		if op.Kind != OpAllocIntent {
			continue
		}
		if birth != "" {
			t.Fatalf("fixture has more than one allocation")
		}
		birth = op.ID
		host = op.Block
	}
	if birth == "" || host == "" {
		t.Fatalf("fixture has no placed allocation")
	}
	blocks := make([]BasicBlock, 0, len(fn.Blocks))
	for _, block := range fn.Blocks {
		if block.ID != host {
			blocks = append(blocks, block)
			continue
		}
		spliced := make([]string, 0, len(block.Ops)+1)
		for _, opID := range block.Ops {
			spliced = append(spliced, opID)
			if opID == birth {
				spliced = append(spliced, id)
			}
		}
		block.Ops = spliced
		blocks = append(blocks, block)
	}
	fn.Blocks = blocks
	fn.Ops = append(
		append([]Operation(nil), fn.Ops...),
		Operation{ID: id, Kind: kind, Block: host},
	)
	return fn
}

func dataflowTakeHandOff(
	t *testing.T,
	fn Function,
	bindingID string,
) (Function, ReleaseUseV1, string) {
	t.Helper()
	taken := ReleaseUseV1{}
	host := ""
	ops := make([]Operation, 0, len(fn.Ops))
	for _, op := range fn.Ops {
		kept := make([]ReleaseUseV1, 0, len(op.ReleaseUses))
		for _, use := range op.ReleaseUses {
			if use.Role == ReleaseUseTransfer && use.BindingID == bindingID {
				taken = use
				host = op.Block
				continue
			}
			kept = append(kept, use)
		}
		op.ReleaseUses = kept
		ops = append(ops, op)
	}
	if host == "" {
		t.Fatal("fixture has no hand-off")
	}
	fn.Ops = ops
	return fn, taken, host
}

func dataflowCleanupOnlyAggregateElementLoad(t *testing.T, fn Function) int {
	t.Helper()
	for index, op := range fn.Ops {
		if op.Kind == OpIndexLoad && len(op.Inputs) == 2 &&
			op.Inputs[0] == "window.bytes" {
			return index
		}
	}
	t.Fatal("no element load through the struct field")
	return 0
}

const dataflowCleanupOnlyAggregateProgram = `
struct Window:
    bytes: []u8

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
`

const dataflowCleanupOnlyBranchProgram = `
func main() -> Int
uses alloc, mem:
    var flag: Bool = true
    var xs: []u8 = core.make_u8(4)
    xs[0] = 7
    var total: Int = 0
    if flag:
        total = total + xs[0]
    return total - 7
`

const dataflowCleanupOnlyCallProgram = `
func total_of(xs: []u8) -> Int:
    return xs[0] + xs[1]

func main() -> Int
uses alloc, mem:
    var flag: Bool = true
    var xs: []u8 = core.make_u8(4)
    xs[0] = 7
    xs[1] = 7
    var total: Int = 0
    if flag:
        total = total_of(xs)
    return total - 14
`

const dataflowCleanupOnlyCarrierProgram = `
struct Box:
    value: []u8

func wrap(value: []u8) -> Box:
    return Box(value: value)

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
`

const dataflowCleanupOnlyEarlyExitProgram = `
func main() -> Int
uses alloc, mem:
    var flag: Bool = false
    if flag:
        return 1
    var xs: []u8 = core.make_u8(4)
    xs[0] = 7
    return xs[0] - 7
`

const dataflowCleanupOnlyEnumProgram = `
enum Buffer:
    case bytes([]u8)
    case empty

func main() -> Int
uses alloc, mem:
    var xs: []u8 = core.make_u8(4)
    xs[0] = 7
    xs[1] = 7
    let box: Buffer = Buffer.bytes(xs)
    match box:
    case Buffer.bytes(payload):
        return payload[0] + payload[1] - 14
    case Buffer.empty:
        return 99
`

func dataflowCleanupOnlyFunction(t *testing.T, source string) Function {
	t.Helper()
	return findFunction(t, dataflowBlockLocalProgram(t, source), "main")
}

const dataflowCleanupOnlyIteratedProgram = `
func main() -> Int
uses alloc, mem:
    var xs: []u8 = core.make_u8(4)
    xs[0] = 7
    var total: Int = 0
    for v in xs:
        total = total + v
    return total - 7
`

func dataflowCleanupOnlyOptionalPayloadLoad(t *testing.T, fn Function) int {
	t.Helper()
	for index, op := range fn.Ops {
		if op.Kind == OpIndexLoad && len(op.Inputs) == 2 &&
			op.Inputs[0] == "payload" {
			return index
		}
	}
	t.Fatal("no element load through the payload binding")
	return 0
}

const dataflowCleanupOnlyOptionalProgram = `
struct Buffer:
    bytes: []u8?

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
`

func dataflowCleanupOnlyOptionalUnwrapGuard(t *testing.T, fn Function) int {
	t.Helper()
	for index, op := range fn.Ops {
		if op.Kind == OpGuard && len(op.Inputs) == 1 &&
			op.Inputs[0] == "box.bytes" {
			return index
		}
	}
	t.Fatal("no unwrap guard over the optional field")
	return 0
}

const dataflowCleanupOnlyTwoExitProgram = `
func main() -> Int
uses alloc, mem:
    var flag: Bool = true
    var xs: []u8 = core.make_u8(4)
    xs[0] = 7
    if flag:
        return xs[0] - 7
    return 1
`

func dataflowQuoted(value string) string {
	return "\"" + value + "\""
}

func canonicalLoopOwnerProbeV1(
	typeName string,
	beforeProduce []Operation,
	betweenProduceAndDrop []Operation,
	afterDrop []Operation,
	headerExtras []Operation,
) Function {
	const ownerValue = "alloc_intent:a"
	produce := Operation{
		ID:      "op_produce",
		Kind:    OpAllocIntent,
		Outputs: []string{ownerValue},
		ReleaseUses: []ReleaseUseV1{{
			Role:      ReleaseUseProduce,
			BindingID: "binding:probe:owner",
		}},
	}
	drop := Operation{
		ID:     "op_drop",
		Kind:   OpRelease,
		Inputs: []string{"a"},
		ReleaseUses: []ReleaseUseV1{{
			Role:      ReleaseUseDrop,
			BindingID: "binding:probe:owner",
		}},
	}
	bodyOps := make([]Operation, 0, 8)
	bodyOps = append(bodyOps, beforeProduce...)
	bodyOps = append(bodyOps, produce)
	bodyOps = append(bodyOps, betweenProduceAndDrop...)
	bodyOps = append(bodyOps, drop)
	bodyOps = append(bodyOps, afterDrop...)

	headerOps := make([]Operation, 0, 2)
	headerOps = append(headerOps, Operation{
		ID:     "op_guard",
		Kind:   OpGuard,
		Inputs: []string{"index < 4"},
	})
	headerOps = append(headerOps, headerExtras...)

	groups := []struct {
		block string
		ops   []Operation
	}{
		{block: "entry", ops: []Operation{{
			ID:      "op_entry",
			Kind:    OpAssign,
			Inputs:  []string{"0"},
			Outputs: []string{"index"},
		}}},
		{block: "header", ops: headerOps},
		{block: "body", ops: bodyOps},
		{block: "after", ops: []Operation{{
			ID:     "op_return",
			Kind:   OpReturn,
			Inputs: []string{"index - 4"},
		}}},
	}
	ops := make([]Operation, 0, 16)
	blockOps := map[string][]string{}
	for _, group := range groups {
		for _, op := range group.ops {
			op.Block = group.block
			blockOps[group.block] = append(blockOps[group.block], op.ID)
			ops = append(ops, op)
		}
	}
	return Function{
		Name: "probe",
		Blocks: []BasicBlock{
			{
				ID:    "entry",
				Kind:  "entry",
				Entry: true,
				Succs: []string{"header"},
				Ops:   blockOps["entry"],
			},
			{
				ID:    "header",
				Kind:  "while_header",
				Preds: []string{"entry", "body"},
				Succs: []string{"body", "after"},
				Ops:   blockOps["header"],
			},
			{
				ID:    "body",
				Kind:  "while_body",
				Preds: []string{"header"},
				Succs: []string{"header"},
				Ops:   blockOps["body"],
			},
			{
				ID:    "after",
				Kind:  "while_after",
				Preds: []string{"header"},
				Ops:   blockOps["after"],
			},
		},
		Ops:    ops,
		Values: []Value{{ID: ownerValue, Kind: ValueAllocIntent}},
		ReleaseBindings: []ReleaseBindingV1{{
			ID:       "binding:probe:owner",
			ValueID:  ownerValue,
			BirthID:  "op_produce:output:0",
			TypeName: typeName,
		}},
	}
}

func canonicalLoopProbeOpV1(
	id string,
	kind OperationKind,
	inputs []string,
	outputs []string,
) Operation {
	return Operation{ID: id, Kind: kind, Inputs: inputs, Outputs: outputs}
}

// The other end of the aggregate escape. A frame adopts a struct a callee
// allocated, then hands the whole struct to a frame that consumes it, and the
// claim has to travel with it exactly once.
//
// Both halves had to learn the same thing: the claim is not on the struct, it
// is on the one owned field inside it. The caller bound `box.bytes`, so that
// is the value it hands over; the callee is given `box`, so that is where it
// has to look for what it now owes. A frame that got either half wrong would
// leak the allocation or free it twice, and the lane has no third answer.

// aggregateConsumeSinkProgramV1 is probe i1 of the twenty-seventh slice, which
// builds and exits zero on both lanes.
const aggregateConsumeSinkProgramV1 = `
struct Box:
    bytes: []u8

func make_box() -> Box
uses alloc, mem:
    var raw: []u8 = core.make_u8(2)
    raw[0] = 42
    return Box(bytes: raw)

func sink(box: consume Box) -> Int
uses mem:
    return box.bytes[0]

func main() -> Int
uses alloc, mem:
    var box: Box = make_box()
    return sink(box) - 42
`

// The caller's half. The claim it adopted under the field path is spent by the
// call, and the verifier reads a `consume` use only on an operation that names
// the value among its inputs -- so the field has to travel beside the
// aggregate the call was written with.
func checkPriorAggregateConsumeSinkCallerHandsOverTheFieldClaim(t *testing.T) {
	fn := cleanupFindFunction(
		t,
		cleanupPlanProgram(t, aggregateConsumeSinkProgramV1),
		"main",
	)
	adopted := valueID(ValueLocal, "box.bytes")
	binding, ok := escapeBindingForValue(fn, adopted)
	if !ok {
		t.Fatalf("caller adopts no claim: %#v", fn.ReleaseBindings)
	}
	for _, op := range fn.Ops {
		for _, use := range op.ReleaseUses {
			if use.BindingID != binding.ID ||
				use.Role != ReleaseUseConsume {
				continue
			}
			if op.Kind != OpCall {
				t.Fatalf("consume sits on %s, a %v", op.ID, op.Kind)
			}
			if !escapeOpHasInput(op, adopted) {
				t.Fatalf("hand-off on %s does not carry %q: %v",
					op.ID, adopted, op.Inputs)
			}
			return
		}
	}
	t.Fatalf("caller never hands over %q: %#v", adopted, fn.ReleaseBindings)
}

// Two claimants on one allocation is a double free. The frame that handed the
// struct over must keep nothing for it, which is what retiring the binding at
// the call means: the caller's own exit releases nothing.
func checkPriorAggregateConsumeSinkCallerKeepsNothingAfterTheHandOff(t *testing.T) {
	fn := cleanupFindFunction(
		t,
		cleanupPlanProgram(t, aggregateConsumeSinkProgramV1),
		"main",
	)
	// The frame did hold a claim -- an empty plan on a frame that never had
	// one would prove nothing.
	if len(fn.ReleaseBindings) != 1 {
		t.Fatalf("caller bindings = %#v, want exactly the adopted claim",
			fn.ReleaseBindings)
	}
	for _, action := range fn.CleanupPlan {
		if action.OwnerPath == "box.bytes" || action.OwnerPath == "box" {
			t.Fatalf("caller still releases %q after handing it over: %#v",
				action.OwnerPath, fn.CleanupPlan)
		}
	}
}

// The callee's half. The parameter is a struct, and a struct is not an owned
// allocation slice -- so a binding left on the parameter itself has no
// storage the release lowering can free. The binding has to sit on the field,
// and the frame's exits have to retire it under that same name or the
// allocation the caller gave away is never freed by anyone.
func checkPriorAggregateConsumeSinkCalleeBindsAndReleasesTheField(t *testing.T) {
	fn := cleanupFindFunction(
		t,
		cleanupPlanProgram(t, aggregateConsumeSinkProgramV1),
		"sink",
	)
	field := valueID(ValueParam, "box.bytes")
	binding, ok := escapeBindingForValue(fn, field)
	if !ok {
		t.Fatalf("sink binds no claim on the field: %#v", fn.ReleaseBindings)
	}
	if binding.TypeName != "[]u8" {
		t.Fatalf("binding type = %q, want the field's slice type",
			binding.TypeName)
	}
	if want := "entry:param:box.bytes"; binding.BirthID != want {
		t.Fatalf("birth = %q, want %q", binding.BirthID, want)
	}
	for _, action := range fn.CleanupPlan {
		if action.OwnerPath == "box.bytes" {
			return
		}
	}
	t.Fatalf("sink never releases the field it was handed: %#v",
		fn.CleanupPlan)
}

// An allocation born in a frame, packed into a struct and returned inside it
// is the one transfer neither half of the release machinery could describe.
// The producer's plan released it at the very return that carried it out --
// `exprPath` answers with one path and a struct literal has none, so the
// transfer path reached `emitCleanupEdge` empty -- and the caller adopted
// nothing, because a call result was only ever bound whole.
//
// These tests pin both halves against the same program. The producer must
// keep no release for what it hands back and must say so at its exit; the
// caller must take the claim under the field it landed in and carry it to
// its own exit. Either half alone is a defect with a measured signature: a
// segmentation fault without the first, MEMRT2011 without the second.

// aggregateEscapeProgramV1 is probe e1 of the twenty-fifth slice, which
// builds and exits zero on both lanes.
const aggregateEscapeProgramV1 = `
struct Box:
    bytes: []u8

func make_box() -> Box
uses alloc, mem:
    var raw: []u8 = core.make_u8(2)
    raw[0] = 42
    return Box(bytes: raw)

func main() -> Int
uses alloc, mem:
    var box: Box = make_box()
    return box.bytes[0] - 42
`

func checkPriorAggregateEscapeProducerKeepsNoReleaseForWhatItHandsBack(t *testing.T) {
	fn := cleanupFindFunction(
		t,
		cleanupPlanProgram(t, aggregateEscapeProgramV1),
		"make_box",
	)
	// The frame does hold a claim -- an empty plan on a frame that never
	// had one would prove nothing -- and the plan retires all of it.
	if len(fn.ReleaseBindings) != 1 {
		t.Fatalf("producer bindings = %#v, want exactly the allocation",
			fn.ReleaseBindings)
	}
	if len(fn.CleanupPlan) != 0 {
		t.Fatalf("producer releases what it returns: %#v", fn.CleanupPlan)
	}
}

// Two claimants on one allocation is a double free, so a call that only
// passes an allocation through must not mint a second claim on the way out.
// The caller keeps the one it was already holding, under the name it
// allocated into, and the aggregate it gets back carries nothing of its own.
func checkPriorAggregateEscapePassThroughCallMintsNoSecondClaim(t *testing.T) {
	fn := cleanupFindFunction(t, cleanupPlanProgram(t, `
struct Box:
    bytes: []u8

func wrap(xs: []u8) -> Box
uses mem:
    return Box(bytes: xs)

func main() -> Int
uses alloc, mem:
    var raw: []u8 = core.make_u8(2)
    raw[0] = 42
    let box: Box = wrap(raw)
    return box.bytes[0] - 42
`), "main")
	if len(fn.ReleaseBindings) != 1 {
		t.Fatalf("caller bindings = %#v, want exactly the allocation",
			fn.ReleaseBindings)
	}
	if got := fn.ReleaseBindings[0].ValueID; got != valueID(ValueAllocIntent, "raw") {
		t.Fatalf("claim sits on %q, want the allocation it made", got)
	}
	for _, op := range fn.Ops {
		if op.Kind == OpCall && len(op.Outputs) > 1 {
			t.Fatalf("pass-through call %s adopts %v", op.ID, op.Outputs)
		}
	}
}

// A binding born in a frame needs a terminal use, and the exit that carries
// the allocation out is where the producer's ends. `transfer` is only a valid
// role on an operation that carries the bound value among its inputs, so the
// exit has to name the value as well as the use.
func checkPriorAggregateEscapeExitTransfersTheBindingItCarries(t *testing.T) {
	fn := cleanupFindFunction(
		t,
		cleanupPlanProgram(t, aggregateEscapeProgramV1),
		"make_box",
	)
	binding, ok := escapeBindingForValue(fn, valueID(ValueLocal, "raw"))
	if !ok {
		binding, ok = escapeBindingForValue(fn, valueID(ValueAllocIntent, "raw"))
	}
	if !ok {
		t.Fatalf("no release binding for the allocation: %#v",
			fn.ReleaseBindings)
	}
	for _, op := range fn.Ops {
		for _, use := range op.ReleaseUses {
			if use.BindingID != binding.ID ||
				use.Role != ReleaseUseTransfer {
				continue
			}
			if !escapeOpHasInput(op, binding.ValueID) {
				t.Fatalf("transfer on %s does not carry %q: %v",
					op.ID, binding.ValueID, op.Inputs)
			}
			return
		}
	}
	t.Fatalf("no transfer use for %q at any exit", binding.ID)
}

// The caller's half. A call returning an aggregate grows a second output
// standing for the field the allocation landed in, and the binding born on
// it is what the caller's own exit retires. Without it the frame holds no
// claim at all and the program leaks whatever the callee handed over.
func checkPriorAggregateEscapeCallerAdoptsTheFieldClaim(t *testing.T) {
	fn := cleanupFindFunction(
		t,
		cleanupPlanProgram(t, aggregateEscapeProgramV1),
		"main",
	)
	adopted := valueID(ValueLocal, "box.bytes")
	binding, ok := escapeBindingForValue(fn, adopted)
	if !ok {
		t.Fatalf("caller adopts no claim: %#v", fn.ReleaseBindings)
	}
	var call Operation
	for _, op := range fn.Ops {
		if op.Kind == OpCall && escapeOpHasOutput(op, adopted) {
			call = op
		}
	}
	if call.ID == "" {
		t.Fatalf("no call produces %q", adopted)
	}
	if len(call.Outputs) != 2 || call.Outputs[1] != adopted {
		t.Fatalf("call outputs = %v, want the result and %q",
			call.Outputs, adopted)
	}
	// The birth has to name the ordinal the value actually sits at, which
	// is what the verifier reads to tell a real birth from a claim the
	// frame invented for itself.
	want := call.ID + ":output:1"
	if binding.BirthID != want {
		t.Fatalf("birth = %q, want %q", binding.BirthID, want)
	}
	found := false
	for _, action := range fn.CleanupPlan {
		if action.OwnerPath == adoptedOwnerPathV1 {
			found = true
		}
	}
	if !found {
		t.Fatalf("caller never releases %q: %#v",
			adoptedOwnerPathV1, fn.CleanupPlan)
	}
}

// adoptedOwnerPathV1 is the field path the claim is adopted under: the local
// the call result was bound to, then the owned field of the aggregate.
const adoptedOwnerPathV1 = "box.bytes"

func escapeBindingForValue(
	fn Function,
	valueID string,
) (ReleaseBindingV1, bool) {
	for _, binding := range fn.ReleaseBindings {
		if binding.ValueID == valueID {
			return binding, true
		}
	}
	return ReleaseBindingV1{}, false
}

// escapeOpHasInput asks the question the verifier asks: an operation names
// a value either by its identifier or by the path it was written with.
func escapeOpHasInput(op Operation, bindingValue string) bool {
	for _, input := range op.Inputs {
		if releaseOperationValueMatches(bindingValue, input) {
			return true
		}
	}
	return false
}

func escapeOpHasOutput(op Operation, valueID string) bool {
	for _, output := range op.Outputs {
		if output == valueID {
			return true
		}
	}
	return false
}

func TestAggregatePLIRRegressionShapesV1(t *testing.T) {
	for _, test := range []struct {
		name string
		run  func(*testing.T)
	}{
		{
			name: "AggregateConsumeSinkCallerHandsOverTheFieldClaim",
			run:  checkPriorAggregateConsumeSinkCallerHandsOverTheFieldClaim,
		},
		{
			name: "AggregateConsumeSinkCallerKeepsNothingAfterTheHandOff",
			run:  checkPriorAggregateConsumeSinkCallerKeepsNothingAfterTheHandOff,
		},
		{
			name: "AggregateConsumeSinkCalleeBindsAndReleasesTheField",
			run:  checkPriorAggregateConsumeSinkCalleeBindsAndReleasesTheField,
		},
		{
			name: "AggregateEscapeProducerKeepsNoReleaseForWhatItHandsBack",
			run:  checkPriorAggregateEscapeProducerKeepsNoReleaseForWhatItHandsBack,
		},
		{
			name: "AggregateEscapePassThroughCallMintsNoSecondClaim",
			run:  checkPriorAggregateEscapePassThroughCallMintsNoSecondClaim,
		},
		{
			name: "AggregateEscapeExitTransfersTheBindingItCarries",
			run:  checkPriorAggregateEscapeExitTransfersTheBindingItCarries,
		},
		{
			name: "AggregateEscapeCallerAdoptsTheFieldClaim",
			run:  checkPriorAggregateEscapeCallerAdoptsTheFieldClaim,
		},
	} {
		t.Run(test.name, test.run)
	}
}
