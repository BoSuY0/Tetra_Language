package compiler_test

import (
	"strings"
	"testing"

	"tetra_language/compiler"
	"tetra_language/compiler/internal/testkit"
)

const dropIslandFactory = `
func make_island() -> island
uses alloc, islands, mem:
    unsafe:
        return core.island_new(16)
`

func TestDropOwnedIslandIsSafeOutsideUnsafeBlock(t *testing.T) {
	testkit.RequireCheckOK(t, dropIslandFactory+`
func main() -> Int
uses alloc, islands, mem:
    let isl: island = make_island()
    drop(isl)
    return 0
`)
}

func TestDropOwnedIslandRejectsUseAfterDrop(t *testing.T) {
	testkit.RequireCheckErrorContains(t, dropIslandFactory+`
func main() -> Int
uses alloc, islands, mem:
    let isl: island = make_island()
    drop(isl)
    let bytes: []u8 = core.island_make_u8(isl, 1)
    return bytes.len
`, "cannot use dropped resource 'isl'")
}

func TestDropOwnedIslandRejectsDoubleDrop(t *testing.T) {
	testkit.RequireCheckErrorContains(t, dropIslandFactory+`
func main() -> Int
uses alloc, islands, mem:
    let isl: island = make_island()
    drop(isl)
    drop(isl)
    return 0
`, "cannot use dropped resource 'isl'")
}

func TestDropIslandInvalidatesOwnedSliceView(t *testing.T) {
	testkit.RequireCheckErrorContains(t, dropIslandFactory+`
func main() -> Int
uses alloc, islands, mem:
    let isl: island = make_island()
    unsafe:
        let bytes: []u8 = core.island_make_u8(isl, 1)
        drop(isl)
        return bytes[0]
`, "cannot use consumed value 'bytes'")
}

func TestDropIslandInvalidatesOwnedSliceLength(t *testing.T) {
	testkit.RequireCheckErrorContains(t, dropIslandFactory+`
func main() -> Int
uses alloc, islands, mem:
    let isl: island = make_island()
    unsafe:
        let bytes: []u8 = core.island_make_u8(isl, 1)
        drop(isl)
        return bytes.len
`, "cannot use consumed value 'bytes'")
}

func TestDropIslandInvalidatesAliasedOwnedSliceView(t *testing.T) {
	testkit.RequireCheckErrorContains(t, dropIslandFactory+`
func main() -> Int
uses alloc, islands, mem:
    let isl: island = make_island()
    unsafe:
        let bytes: []u8 = core.island_make_u8(isl, 1)
        let alias: []u8 = bytes
        drop(isl)
        return alias[0]
`, "cannot use consumed value 'alias'")
}

func TestDropIslandInvalidatesConditionallyReboundOwnedSlice(t *testing.T) {
	testkit.RequireCheckErrorContains(t, `
func probe(flag: Bool) -> Int
uses alloc, islands, mem:
    unsafe:
        let first: island = core.island_new(16)
        let first_bytes: []u8 = core.island_make_u8(first, 1)
        let second: island = core.island_new(16)
        let second_bytes: []u8 = core.island_make_u8(second, 1)
        var alias: []u8 = first_bytes
        if flag:
            alias = second_bytes
        drop(second)
        return alias.len

func main() -> Int:
    return 0
`, "cannot use consumed value 'alias'")
}

func TestDropIslandInvalidatesFunctionValueBorrowReturnSliceAlias(t *testing.T) {
	testkit.RequireCheckErrorContains(t, `
func view(xs: borrow []u8) -> borrow []u8:
    return xs.borrow()

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let isl: island = core.island_new(16)
        let bytes: []u8 = core.island_make_u8(isl, 1)
        let cb: fn(borrow []u8) -> borrow []u8 = view
        let alias: []u8 = cb(bytes)
        drop(isl)
        return alias[0]
`, "cannot use consumed value 'alias'")
}

func TestFunctionValueBorrowReturnRejectsDistinctIslandCandidates(t *testing.T) {
	testkit.RequireCheckErrorContains(t, `
func choose(first: borrow []u8, second: borrow []u8) -> borrow []u8:
    return first.borrow()

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let first: island = core.island_new(16)
        let first_bytes: []u8 = core.island_make_u8(first, 1)
        let second: island = core.island_new(16)
        let second_bytes: []u8 = core.island_make_u8(second, 1)
        let cb: fn(borrow []u8, borrow []u8) -> borrow []u8 = choose
        let alias: []u8 = cb(first_bytes, second_bytes)
        drop(first)
        drop(second)
        return alias.len
`, "function-valued borrowed return has multiple possible island owners")
}

func TestSliceOwnerSurvivesIslandHandlePathRebind(t *testing.T) {
	testkit.RequireCheckErrorContains(t, `
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        var owner: island = core.island_new(16)
        let bytes: []u8 = core.island_make_u8(owner, 1)
        let old: island = owner
        owner = core.island_new(16)
        drop(old)
        return bytes[0]
`, "cannot use consumed value 'bytes'")
}

func TestDroppingReboundNewOwnerKeepsOldSliceAlive(t *testing.T) {
	testkit.RequireCheckOK(t, `
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        var owner: island = core.island_new(16)
        let bytes: []u8 = core.island_make_u8(owner, 1)
        let old: island = owner
        owner = core.island_new(16)
        drop(owner)
        let result: Int = bytes.len
        drop(old)
        return result
`)
}

func TestDropIslandInvalidatesDerivedOwnedSliceView(t *testing.T) {
	testkit.RequireCheckErrorContains(t, dropIslandFactory+`
func main() -> Int
uses alloc, islands, mem:
    let isl: island = make_island()
    unsafe:
        let bytes: []u8 = core.island_make_u8(isl, 2)
        let view: []u8 = bytes.window(0, 1)
        drop(isl)
        return view[0]
`, "cannot use consumed value 'view'")
}

func TestDropIslandInvalidatesNestedAggregateSliceView(t *testing.T) {
	testkit.RequireCheckErrorContains(t, `
struct Box:
    bytes: []u8
`+dropIslandFactory+`
func main() -> Int
uses alloc, islands, mem:
    let isl: island = make_island()
    unsafe:
        let bytes: []u8 = core.island_make_u8(isl, 1)
        let box: Box = Box(bytes: bytes)
        drop(isl)
        return box.bytes[0]
`, "cannot use consumed value 'box.bytes'")
}

func TestDropIslandInvalidatesNestedAggregateSliceLength(t *testing.T) {
	testkit.RequireCheckErrorContains(t, `
struct Box:
    bytes: []u8
`+dropIslandFactory+`
func main() -> Int
uses alloc, islands, mem:
    let isl: island = make_island()
    unsafe:
        let bytes: []u8 = core.island_make_u8(isl, 1)
        let box: Box = Box(bytes: bytes)
        drop(isl)
        return box.bytes.len
`, "cannot use consumed value 'box.bytes'")
}

func TestDropIslandInvalidatesImplicitOptionalSlicePayload(t *testing.T) {
	testkit.RequireCheckErrorContains(t, dropIslandFactory+`
func main() -> Int
uses alloc, islands, mem:
    let isl: island = make_island()
    unsafe:
        let bytes: []u8 = core.island_make_u8(isl, 1)
        let maybe: []u8? = bytes
        drop(isl)
        if let view = maybe:
            return view[0]
    return 0
`, "cannot use consumed value 'view'")
}

func TestDropIslandInvalidatesIfLetPayloadAlias(t *testing.T) {
	testkit.RequireCheckErrorContains(t, dropIslandFactory+`
func main() -> Int
uses alloc, islands, mem:
    let isl: island = make_island()
    unsafe:
        let bytes: []u8 = core.island_make_u8(isl, 1)
        let maybe: []u8? = bytes
        if let view = maybe:
            let alias: []u8 = view
            drop(isl)
            return alias[0]
    return 0
`, "cannot use consumed value 'alias'")
}

func TestDropIslandInvalidatesEnumSlicePayload(t *testing.T) {
	testkit.RequireCheckErrorContains(t, `
enum MaybeBytes:
    case some([]u8)
    case empty
`+dropIslandFactory+`
func main() -> Int
uses alloc, islands, mem:
    let isl: island = make_island()
    unsafe:
        let bytes: []u8 = core.island_make_u8(isl, 1)
        let maybe: MaybeBytes = MaybeBytes.some(bytes)
        drop(isl)
        match maybe:
            case MaybeBytes.some(view):
                return view[0]
            case MaybeBytes.empty:
                return 0
`, "cannot use consumed value 'view'")
}

func TestDropIslandInvalidatesEnumMatchPayloadAlias(t *testing.T) {
	testkit.RequireCheckErrorContains(t, `
enum MaybeBytes:
    case some([]u8)
    case empty
`+dropIslandFactory+`
func main() -> Int
uses alloc, islands, mem:
    let isl: island = make_island()
    unsafe:
        let bytes: []u8 = core.island_make_u8(isl, 1)
        let maybe: MaybeBytes = MaybeBytes.some(bytes)
        match maybe:
            case MaybeBytes.some(view):
                let alias: []u8 = view
                drop(isl)
                return alias[0]
            case MaybeBytes.empty:
                drop(isl)
                return 0
`, "cannot use consumed value 'alias'")
}

func TestDropIslandInvalidatesMatchExprResult(t *testing.T) {
	testkit.RequireCheckErrorContains(t, `
enum Choice:
    case first
    case second

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let isl: island = core.island_new(16)
        let bytes: []u8 = core.island_make_u8(isl, 1)
        let chosen: []u8 = match Choice.first:
        case Choice.first:
            bytes
        case Choice.second:
            bytes
        drop(isl)
        return chosen[0]
`, "cannot use consumed value 'chosen'")
}

func TestDropIslandInvalidatesNestedFieldAssignedFromMatchExpr(t *testing.T) {
	testkit.RequireCheckErrorContains(t, `
enum Choice:
    case first
    case second

struct Box:
    bytes: []u8

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let isl: island = core.island_new(16)
        let bytes: []u8 = core.island_make_u8(isl, 1)
        var box: Box = Box(bytes: make_u8(0))
        box.bytes = match Choice.first:
        case Choice.first:
            bytes
        case Choice.second:
            bytes
        drop(isl)
        return box.bytes[0]
`, "cannot use consumed value 'box.bytes'")
}

func TestDropIslandInvalidatesCatchExprResult(t *testing.T) {
	testkit.RequireCheckErrorContains(t, `
enum ReadError:
    case failed

func choose(xs: borrow []u8, fail: Bool) -> borrow []u8 throws ReadError:
    if fail:
        throw ReadError.failed
    return xs.borrow()

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let isl: island = core.island_new(16)
        let bytes: []u8 = core.island_make_u8(isl, 1)
        let chosen: []u8 = catch choose(bytes, false):
        case ReadError.failed:
            bytes
        drop(isl)
        return chosen[0]
`, "cannot use consumed value 'chosen'")
}

func TestDropIslandInvalidatesStructBorrowReturnLeaf(t *testing.T) {
	testkit.RequireCheckErrorContains(t, `
struct Box:
    bytes: []u8

func wrap(xs: borrow []u8) -> borrow Box:
    return Box(bytes: xs.borrow())

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let isl: island = core.island_new(16)
        let bytes: []u8 = core.island_make_u8(isl, 1)
        let box: Box = wrap(bytes)
        drop(isl)
        return box.bytes[0]
`, "cannot use consumed value 'box.bytes'")
}

func TestDropIslandInvalidatesAggregateArgumentBorrowReturn(t *testing.T) {
	testkit.RequireCheckErrorContains(t, `
struct Box:
    bytes: []u8

func identity(box: borrow Box) -> borrow Box:
    return box

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let isl: island = core.island_new(16)
        let bytes: []u8 = core.island_make_u8(isl, 1)
        let box: Box = Box(bytes: bytes)
        let result: Box = identity(box)
        drop(isl)
        return result.bytes[0]
`, "cannot use consumed value 'result.bytes'")
}

func TestDropIslandInvalidatesFunctionValueAggregateArgumentBorrowReturn(t *testing.T) {
	testkit.RequireCheckErrorContains(t, `
struct Box:
    bytes: []u8

func view(box: borrow Box) -> borrow []u8:
    return box.bytes.borrow()

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let isl: island = core.island_new(16)
        let bytes: []u8 = core.island_make_u8(isl, 1)
        let box: Box = Box(bytes: bytes)
        let cb: fn(borrow Box) -> borrow []u8 = view
        let alias: []u8 = cb(box)
        drop(isl)
        return alias[0]
`, "cannot use consumed value 'alias'")
}

func TestDropIslandInvalidatesFunctionValueAggregateBorrowReturn(t *testing.T) {
	testkit.RequireCheckErrorContains(t, `
struct Box:
    bytes: []u8

func identity(box: borrow Box) -> borrow Box:
    return box

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let isl: island = core.island_new(16)
        let bytes: []u8 = core.island_make_u8(isl, 1)
        let box: Box = Box(bytes: bytes)
        let cb: fn(borrow Box) -> borrow Box = identity
        let result: Box = cb(box)
        drop(isl)
        return result.bytes[0]
`, "cannot use consumed value 'result.bytes'")
}

func TestMultiLeafBorrowReturnPreservesSiblingOwnerPrecision(t *testing.T) {
	testkit.RequireCheckOK(t, `
struct Pair:
    left: []u8
    right: []u8

func pair(first: borrow []u8, second: borrow []u8) -> borrow Pair:
    return Pair(left: first.borrow(), right: second.borrow())

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let first: island = core.island_new(16)
        let first_bytes: []u8 = core.island_make_u8(first, 1)
        let second: island = core.island_new(16)
        let second_bytes: []u8 = core.island_make_u8(second, 1)
        let result: Pair = pair(first_bytes, second_bytes)
        drop(first)
        let value: Int = result.right[0]
        drop(second)
        return value
`)
}

func TestBorrowedAggregateReturnPreservesExactSourceLeafPaths(t *testing.T) {
	testkit.RequireCheckOK(t, `
struct Pair:
    left: []u8
    right: []u8

func swap(pair: borrow Pair) -> borrow Pair:
    return Pair(left: pair.right.borrow(), right: pair.left.borrow())

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let first: island = core.island_new(16)
        let first_bytes: []u8 = core.island_make_u8(first, 1)
        let second: island = core.island_new(16)
        let second_bytes: []u8 = core.island_make_u8(second, 1)
        let pair: Pair = Pair(left: first_bytes, right: second_bytes)
        let result: Pair = swap(pair)
        drop(first)
        let value: Int = result.left[0]
        drop(second)
        return value
`)
}

func TestCrossModuleBorrowedAggregateReturnPreservesSourceLeafPaths(t *testing.T) {
	libSource := `module lib.swap_pair

pub struct Pair:
    left: []u8
    right: []u8

pub func swap(pair: borrow Pair) -> borrow Pair:
    return Pair(left: pair.right.borrow(), right: pair.left.borrow())
`
	appSource := `module app.main
import lib.swap_pair as pairs

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let first: island = core.island_new(16)
        let first_bytes: []u8 = core.island_make_u8(first, 1)
        let second: island = core.island_new(16)
        let second_bytes: []u8 = core.island_make_u8(second, 1)
        let pair: pairs.Pair = pairs.Pair(left: first_bytes, right: second_bytes)
        let result: pairs.Pair = pairs.swap(pair)
        drop(first)
        return result.right[0]
`
	requireCheckWorldFilesErrorContains(
		t,
		map[string]string{
			"lib/swap_pair.t4": libSource,
			"app/main.t4":      appSource,
		},
		"app/main.t4",
		"cannot use consumed value 'result.right'",
	)

	iface, err := compiler.GenerateInterfaceFromSource(
		[]byte(libSource),
		"lib/swap_pair.t4",
	)
	if err != nil {
		t.Fatalf("GenerateInterfaceFromSource: %v", err)
	}
	requireCheckWorldFilesErrorContains(
		t,
		map[string]string{
			"lib/swap_pair.t4i": string(iface),
			"app/main.t4":       appSource,
		},
		"app/main.t4",
		"cannot use consumed value 'result.right'",
	)
}

func TestBorrowedEnumReturnAllowsDisjointGuardedOwnerLeaves(t *testing.T) {
	testkit.RequireCheckOK(t, `
enum Choice:
    case first([]u8)
    case second([]u8)

func choose(
    flag: Bool,
    first: borrow []u8,
    second: borrow []u8
) -> borrow Choice:
    if flag:
        return Choice.first(first.borrow())
    return Choice.second(second.borrow())

func main() -> Int:
    return 0
`)
}

func TestDropIslandInvalidatesEnumBorrowReturnPayload(t *testing.T) {
	testkit.RequireCheckErrorContains(t, `
enum MaybeBytes:
    case some([]u8)
    case empty

func wrap(xs: borrow []u8) -> borrow MaybeBytes:
    return MaybeBytes.some(xs.borrow())

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let isl: island = core.island_new(16)
        let bytes: []u8 = core.island_make_u8(isl, 1)
        let maybe: MaybeBytes = wrap(bytes)
        drop(isl)
        match maybe:
            case MaybeBytes.some(alias):
                return alias[0]
            case MaybeBytes.empty:
                return 0
`, "cannot use consumed value 'alias'")
}

func TestDropIslandInvalidatesOptionalAggregateBorrowReturnPayload(t *testing.T) {
	testkit.RequireCheckErrorContains(t, `
struct Box:
    bytes: []u8

func maybe(xs: borrow []u8) -> borrow Box?:
    return Box(bytes: xs.borrow())

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let isl: island = core.island_new(16)
        let bytes: []u8 = core.island_make_u8(isl, 1)
        let value: Box? = maybe(bytes)
        drop(isl)
        if let box = value:
            return box.bytes[0]
    return 0
`, "cannot use consumed value 'box.bytes'")
}

func TestDropIslandInvalidatesDirectImplicitOptionalAggregatePayload(t *testing.T) {
	testkit.RequireCheckErrorContains(t, `
struct Box:
    bytes: []u8

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let isl: island = core.island_new(16)
        let bytes: []u8 = core.island_make_u8(isl, 1)
        let value: Box? = Box(bytes: bytes)
        drop(isl)
        if let box = value:
            return box.bytes[0]
    return 0
`, "cannot use consumed value 'box.bytes'")
}

func TestCrossModuleOptionalAggregateBorrowReturnPreservesOwner(t *testing.T) {
	libSource := `module lib.optional_views

pub struct Box:
    bytes: []u8

pub func maybe(xs: borrow []u8) -> borrow Box?:
    return Box(bytes: xs.borrow())
`
	appSource := `module app.main
import lib.optional_views as views

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let isl: island = core.island_new(16)
        let bytes: []u8 = core.island_make_u8(isl, 1)
        let value: views.Box? = views.maybe(bytes)
        drop(isl)
        if let box = value:
            return box.bytes[0]
    return 0
`
	requireCheckWorldFilesErrorContains(
		t,
		map[string]string{
			"lib/optional_views.t4": libSource,
			"app/main.t4":           appSource,
		},
		"app/main.t4",
		"cannot use consumed value 'box.bytes'",
	)

	iface, err := compiler.GenerateInterfaceFromSource(
		[]byte(libSource),
		"lib/optional_views.t4",
	)
	if err != nil {
		t.Fatalf("GenerateInterfaceFromSource: %v", err)
	}
	requireCheckWorldFilesErrorContains(
		t,
		map[string]string{
			"lib/optional_views.t4i": string(iface),
			"app/main.t4":            appSource,
		},
		"app/main.t4",
		"cannot use consumed value 'box.bytes'",
	)
}

func TestOptionalBorrowReturnUsesExactNonzeroParam(t *testing.T) {
	testkit.RequireCheckErrorContains(t, `
func maybe(dummy: borrow []u8, xs: borrow []u8) -> borrow []u8?:
    return xs.borrow()

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let first: island = core.island_new(16)
        let first_bytes: []u8 = core.island_make_u8(first, 1)
        let second: island = core.island_new(16)
        let second_bytes: []u8 = core.island_make_u8(second, 1)
        let value: []u8? = maybe(first_bytes, second_bytes)
        drop(second)
        if let alias = value:
            return alias[0]
        drop(first)
    return 0
`, "cannot use consumed value 'alias'")
}

func TestInoutCallRejectsIslandSliceForOwnedConsume(t *testing.T) {
	testkit.RequireCheckErrorContains(t, `
func store(xs: consume []u8, out: inout []u8) -> Int:
    out = xs
    return 0

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let isl: island = core.island_new(16)
        let bytes: []u8 = core.island_make_u8(isl, 1)
        var out: []u8 = make_u8(0)
        store(bytes, out)
        drop(isl)
        return out[0]
`, "owned slice inout assignment to 'out' is unsupported")
}

func TestInoutAggregateCallRejectsIslandSliceForOwnedConsume(t *testing.T) {
	testkit.RequireCheckErrorContains(t, `
struct Box:
    bytes: []u8

func store(xs: consume []u8, out: inout Box) -> Int:
    out.bytes = xs
    return 0

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let isl: island = core.island_new(16)
        let bytes: []u8 = core.island_make_u8(isl, 1)
        var out: Box = Box(bytes: make_u8(0))
        store(bytes, out)
        drop(isl)
        return out.bytes[0]
`, "owned slice inout assignment to 'out.bytes' is unsupported")
}

func TestInoutCallRejectsBorrowedAggregateForOwnedConsume(t *testing.T) {
	testkit.RequireCheckErrorContains(t, `
struct Pair:
    left: []u8
    right: []u8

func move(src: consume Pair, out: inout Pair) -> Int:
    out = src
    return 0

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let first: island = core.island_new(16)
        let first_bytes: []u8 = core.island_make_u8(first, 1)
        let second: island = core.island_new(16)
        let second_bytes: []u8 = core.island_make_u8(second, 1)
        let src: Pair = Pair(left: first_bytes, right: second_bytes)
        var out: Pair = Pair(left: make_u8(0), right: make_u8(0))
        move(src, out)
        drop(first)
        let value: Int = out.right[0]
        drop(second)
        return value
`, "aggregate consume parameter requires owned allocation authority")
}

func TestInoutCallCopiesAggregateViewsWithSiblingPrecision(t *testing.T) {
	source := `
struct Pair:
    left: []u8
    right: []u8

func copy_views(src: inout Pair, out: inout Pair) -> Int:
    out = src
    return 0

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let first: island = core.island_new(16)
        let first_bytes: []u8 = core.island_make_u8(first, 1)
        let second: island = core.island_new(16)
        let second_bytes: []u8 = core.island_make_u8(second, 1)
        var src: Pair = Pair(left: first_bytes, right: second_bytes)
        var out: Pair = Pair(left: make_u8(0), right: make_u8(0))
        copy_views(src, out)
        drop(first)
        let value: Int = out.right[0]
        drop(second)
        return value
`
	testkit.RequireCheckOK(t, source)
	testkit.RequireCheckErrorContains(t,
		strings.Replace(source, "let value: Int = out.right[0]", "let value: Int = out.left[0]", 1),
		"cannot use consumed value 'out.left'",
	)
}

func TestInoutCallTransfersOwnedAggregateLeaves(t *testing.T) {
	testkit.RequireCheckOK(t, `
struct Pair:
    left: []u8
    right: []u8

func move(src: consume Pair, out: inout Pair) -> Int:
    out = src
    return 0

func main() -> Int uses alloc, mem:
    let src: Pair = Pair(left: make_u8(1), right: make_u8(2))
    var out: Pair = Pair(left: make_u8(0), right: make_u8(0))
    move(src, out)
    return out.left.len + out.right.len
`)
}

func TestInoutCallAppliesSliceOwnerSwapSimultaneously(t *testing.T) {
	testkit.RequireCheckErrorContains(t, `
func swap(left: inout []u8, right: inout []u8) -> Int:
    let temporary: []u8 = left
    left = right
    right = temporary
    return 0

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let first: island = core.island_new(16)
        var left: []u8 = core.island_make_u8(first, 1)
        let second: island = core.island_new(16)
        var right: []u8 = core.island_make_u8(second, 1)
        swap(left, right)
        drop(first)
        return right[0]
`, "cannot use consumed value 'right'")
}

func TestConsumeIslandCallInvalidatesDependentSlice(t *testing.T) {
	testkit.RequireCheckErrorContains(t, `
func dispose(isl: consume island) -> Int:
    drop(isl)
    return 0

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let isl: island = core.island_new(16)
        let bytes: []u8 = core.island_make_u8(isl, 1)
        dispose(isl)
        return bytes[0]
`, "cannot use consumed value 'bytes'")
}

func TestCrossModuleConsumeIslandCallInvalidatesDependentSlice(t *testing.T) {
	libSource := `module lib.dispose_island

pub func dispose(isl: consume island) -> Int:
    drop(isl)
    return 0
`
	appSource := `module app.main
import lib.dispose_island as disposal

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let isl: island = core.island_new(16)
        let bytes: []u8 = core.island_make_u8(isl, 1)
        disposal.dispose(isl)
        return bytes[0]
`
	requireCheckWorldFilesErrorContains(
		t,
		map[string]string{
			"lib/dispose_island.t4": libSource,
			"app/main.t4":           appSource,
		},
		"app/main.t4",
		"cannot use consumed value 'bytes'",
	)

	iface, err := compiler.GenerateInterfaceFromSource(
		[]byte(libSource),
		"lib/dispose_island.t4",
	)
	if err != nil {
		t.Fatalf("GenerateInterfaceFromSource: %v", err)
	}
	requireCheckWorldFilesErrorContains(
		t,
		map[string]string{
			"lib/dispose_island.t4i": string(iface),
			"app/main.t4":            appSource,
		},
		"app/main.t4",
		"cannot use consumed value 'bytes'",
	)
}

func TestFunctionValueConsumeIslandCallInvalidatesDependentSlice(t *testing.T) {
	testkit.RequireCheckErrorContains(t, `
func dispose(isl: consume island) -> Int:
    drop(isl)
    return 0

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let isl: island = core.island_new(16)
        let bytes: []u8 = core.island_make_u8(isl, 1)
        let cb: fn(consume island) -> Int = dispose
        cb(isl)
        return bytes[0]
`, "cannot use consumed value 'bytes'")
}

func TestCrossModuleInoutCallRejectsIslandSliceForOwnedConsume(t *testing.T) {
	libSource := `module lib.owner_store

pub func store(xs: consume []u8, out: inout []u8) -> Int:
    out = xs
    return 0
`
	appSource := `module app.main
import lib.owner_store as owners

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let isl: island = core.island_new(16)
        let bytes: []u8 = core.island_make_u8(isl, 1)
        var out: []u8 = make_u8(0)
        owners.store(bytes, out)
        drop(isl)
        return out[0]
`
	requireCheckWorldFilesErrorContains(
		t,
		map[string]string{
			"lib/owner_store.t4": libSource,
			"app/main.t4":        appSource,
		},
		"app/main.t4",
		"owned slice inout assignment to 'out' is unsupported",
	)

	_, err := compiler.GenerateInterfaceFromSource(
		[]byte(libSource),
		"lib/owner_store.t4",
	)
	if err == nil || !strings.Contains(
		err.Error(),
		"owned slice inout assignment to 'out' is unsupported",
	) {
		t.Fatalf("GenerateInterfaceFromSource error = %v, want producer rejection", err)
	}
}

func TestCrossModuleInoutAggregateCallRejectsIslandSliceForOwnedConsume(t *testing.T) {
	libSource := `module lib.aggregate_owner_store

pub struct Box:
    bytes: []u8

pub func store(xs: consume []u8, out: inout Box) -> Int:
    out.bytes = xs
    return 0
`
	appSource := `module app.main
import lib.aggregate_owner_store as owners

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let isl: island = core.island_new(16)
        let bytes: []u8 = core.island_make_u8(isl, 1)
        var out: owners.Box = owners.Box(bytes: make_u8(0))
        owners.store(bytes, out)
        drop(isl)
        return out.bytes[0]
`
	requireCheckWorldFilesErrorContains(
		t,
		map[string]string{
			"lib/aggregate_owner_store.t4": libSource,
			"app/main.t4":                  appSource,
		},
		"app/main.t4",
		"owned slice inout assignment to 'out.bytes' is unsupported",
	)

	_, err := compiler.GenerateInterfaceFromSource(
		[]byte(libSource),
		"lib/aggregate_owner_store.t4",
	)
	if err == nil || !strings.Contains(
		err.Error(),
		"owned slice inout assignment to 'out.bytes' is unsupported",
	) {
		t.Fatalf("GenerateInterfaceFromSource error = %v, want producer rejection", err)
	}
}

func TestDropIslandInvalidatesImplicitOptionalAggregatePayload(t *testing.T) {
	testkit.RequireCheckErrorContains(t, `
struct Box:
    bytes: []u8
`+dropIslandFactory+`
func main() -> Int
uses alloc, islands, mem:
    let isl: island = make_island()
    unsafe:
        let bytes: []u8 = core.island_make_u8(isl, 1)
        let box: Box = Box(bytes: bytes)
        let maybe: Box? = box
        drop(isl)
        if let view = maybe:
            return view.bytes[0]
    return 0
`, "cannot use consumed value 'view.bytes'")
}

func TestDropIslandInvalidatesReboundAggregateSliceField(t *testing.T) {
	testkit.RequireCheckErrorContains(t, `
struct Box:
    bytes: []u8
`+dropIslandFactory+`
func main() -> Int
uses alloc, islands, mem:
    let first: island = make_island()
    let second: island = make_island()
    unsafe:
        let first_bytes: []u8 = core.island_make_u8(first, 1)
        let second_bytes: []u8 = core.island_make_u8(second, 1)
        var box: Box = Box(bytes: first_bytes)
        box.bytes = second_bytes
        drop(second)
        return box.bytes[0]
`, "cannot use consumed value 'box.bytes'")
}

func TestDropIslandInvalidatesBorrowedReturnSliceAlias(t *testing.T) {
	testkit.RequireCheckErrorContains(t, dropIslandFactory+`
func view(xs: borrow []u8) -> borrow []u8:
    return xs.borrow()

func main() -> Int
uses alloc, islands, mem:
    let isl: island = make_island()
    unsafe:
        let bytes: []u8 = core.island_make_u8(isl, 1)
        let alias: []u8 = view(bytes)
        drop(isl)
        return alias[0]
`, "cannot use consumed value 'alias'")
}

func TestDropAggregateFieldKeepsUnrelatedSiblingUsable(t *testing.T) {
	testkit.RequireCheckOK(t, `
struct Box:
    isl: island
    count: Int
`+dropIslandFactory+`
func main() -> Int
uses alloc, islands, mem:
    let box: Box = Box(isl: make_island(), count: 7)
    drop(box.isl)
    return box.count
`)
}

func TestDropAggregateFieldRejectsWholeUseUntilRebuilt(t *testing.T) {
	testkit.RequireCheckErrorContains(t, `
struct Box:
    isl: island
    count: Int
`+dropIslandFactory+`
func take(box: consume Box) -> Int:
    return box.count

func main() -> Int
uses alloc, islands, mem:
    let box: Box = Box(isl: make_island(), count: 7)
    drop(box.isl)
    return take(box)
`, "cannot use dropped resource 'box.isl'")
}

func TestDropOwnedIslandRvalueIsSafe(t *testing.T) {
	testkit.RequireCheckOK(t, dropIslandFactory+`
func main() -> Int
uses alloc, islands, mem:
    drop(make_island())
    return 0
`)
}

func TestDropConsumeIslandParameterIsSafe(t *testing.T) {
	testkit.RequireCheckOK(t, `
func dispose(isl: consume island) -> Int:
    drop(isl)
    return 0

func main() -> Int:
    return 0
`)
}

func TestDropDefaultIslandParameterIsRejected(t *testing.T) {
	testkit.RequireCheckErrorContains(t, `
func dispose(isl: island) -> Int:
    drop(isl)
    return 0

func main() -> Int:
    return 0
`, "drop requires explicit consume ownership for parameter-derived value 'isl'")
}

func TestDropAliasOfDefaultIslandParameterIsRejected(t *testing.T) {
	testkit.RequireCheckErrorContains(t, `
func dispose(isl: island) -> Int:
    let alias: island = isl
    drop(alias)
    return 0

func main() -> Int:
    return 0
`, "drop requires explicit consume ownership for parameter-derived value 'alias'")
}

func TestDropBorrowedIslandIsRejected(t *testing.T) {
	testkit.RequireCheckErrorContains(t, `
func dispose(isl: borrow island) -> Int:
    drop(isl)
    return 0
`, "drop requires an owned value, but 'isl' is borrowed")
}

func TestDropAliasOfBorrowedIslandIsRejected(t *testing.T) {
	testkit.RequireCheckErrorContains(t, `
func dispose(isl: borrow island) -> Int:
    let alias: island = isl
    drop(alias)
    return 0
`, "drop requires an owned value, but 'alias' is borrowed")
}

func TestDropFieldOfBorrowedAggregateIsRejected(t *testing.T) {
	testkit.RequireCheckErrorContains(t, `
struct Box:
    isl: island

func dispose(box: borrow Box) -> Int:
    drop(box.isl)
    return 0

func main() -> Int:
    return 0
`, "drop requires an owned value, but 'box.isl' is borrowed")
}

func TestDropMatchOfBorrowedIslandReportsSourceParameter(t *testing.T) {
	testkit.RequireCheckErrorContains(t, `
enum Choice:
    case first
    case second

func dispose(isl: borrow island, choice: Choice) -> Int:
    drop(match choice:
        case Choice.first:
            isl
        case Choice.second:
            isl
    )
    return 0

func main() -> Int:
    return 0
`, "drop requires an owned value, but 'isl' is borrowed")
}

func TestDropAliasOfBorrowedAggregateFieldIsRejected(t *testing.T) {
	testkit.RequireCheckErrorContains(t, `
struct Box:
    isl: island

func dispose(box: borrow Box) -> Int:
    let alias: island = box.isl
    drop(alias)
    return 0

func main() -> Int:
    return 0
`, "drop requires an owned value, but 'alias' is borrowed")
}

func TestDropFieldOfDefaultAggregateParameterIsRejected(t *testing.T) {
	testkit.RequireCheckErrorContains(t, `
struct Box:
    isl: island

func dispose(box: Box) -> Int:
    drop(box.isl)
    return 0

func main() -> Int:
    return 0
`, "drop requires explicit consume ownership for parameter-derived value 'box.isl'")
}

func TestDropInoutIslandIsRejected(t *testing.T) {
	testkit.RequireCheckErrorContains(t, `
func dispose(isl: inout island) -> Int:
    drop(isl)
    return 0
`, "drop requires an owned value, but 'isl' is inout")
}

func TestDropFieldOfInoutAggregateIsRejected(t *testing.T) {
	testkit.RequireCheckErrorContains(t, `
struct Box:
    isl: island

func dispose(box: inout Box) -> Int:
    drop(box.isl)
    return 0

func main() -> Int:
    return 0
`, "drop requires an owned value, but 'box.isl' is inout")
}

func TestUserDefinedDeinitIsReserved(t *testing.T) {
	testkit.RequireCheckErrorContains(t, `
func deinit(value: consume island) -> Int:
    drop(value)
    return 0

func main() -> Int:
    return 0
`, "user-defined 'deinit' is reserved and unsupported in Memory Closure v2")
}

func TestDropRejectsNonOwnedType(t *testing.T) {
	testkit.RequireCheckErrorContains(t, `
func main() -> Int:
    drop(1)
    return 0
`, "drop expects an owned value, got 'i32'")
}

func TestDropRejectsTwoDeferredDropsOfSameOwner(t *testing.T) {
	testkit.RequireCheckErrorContains(t, `
func dispose(isl: consume island) -> Int:
    defer:
        drop(isl)
    defer:
        drop(isl)
    return 0

func main() -> Int:
    return 0
`, "already scheduled for drop by defer")
}

func TestDropRejectsImmediateDropAfterDeferredDrop(t *testing.T) {
	testkit.RequireCheckErrorContains(t, `
func dispose(isl: consume island) -> Int:
    defer:
        drop(isl)
    drop(isl)
    return 0

func main() -> Int:
    return 0
`, "already scheduled for drop by defer")
}

func TestDropRejectsOverwriteOfDeferredOwner(t *testing.T) {
	testkit.RequireCheckErrorContains(t, dropIslandFactory+`
func dispose(isl: consume island) -> Int
uses alloc, islands, mem:
    var owned: island = isl
    defer:
        drop(owned)
    owned = make_island()
    return 0

func main() -> Int:
    return 0
`, "cannot overwrite 'owned' because it is scheduled for drop by defer")
}

func TestDropRejectsLegacyFreeAfterDeferredDrop(t *testing.T) {
	testkit.RequireCheckErrorContains(t, `
func dispose(isl: consume island) -> Int
uses islands, mem:
    defer:
        drop(isl)
    unsafe:
        free(isl)
    return 0

func main() -> Int:
    return 0
`, "already scheduled for drop by defer")
}

func TestDropRejectsDropAfterDeferredLegacyFree(t *testing.T) {
	testkit.RequireCheckErrorContains(t, `
func dispose(isl: consume island) -> Int
uses islands, mem:
    defer:
        unsafe:
            free(isl)
    drop(isl)
    return 0

func main() -> Int:
    return 0
`, "already scheduled for drop by defer")
}

func TestDropRejectsDeferredResourceUseAfterImmediateDrop(t *testing.T) {
	testkit.RequireCheckErrorContains(t, `
func dispose(isl: consume island) -> Int
uses islands, mem:
    defer:
        unsafe:
            let next: island = core.island_reset(isl)
            free(next)
    drop(isl)
    return 0

func main() -> Int:
    return 0
`, "defer cleanup captures value 'isl'")
}
