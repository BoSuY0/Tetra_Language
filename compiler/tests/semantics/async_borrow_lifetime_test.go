package compiler_test

import (
	"strings"
	"testing"
	compiler "tetra_language/compiler"
	"tetra_language/compiler/sema/t4iface"
	"tetra_language/compiler/tests/testkit"
)

func TestAsyncBorrowLifetimeAllowsPreAwaitLocalUse(t *testing.T) {
	t.Parallel()
	testkit.RequireFileCheckOK(t, `
async func ready() -> Int:
    return 1

async func caller(xs: borrow []u8) -> Int:
    let view: []u8 = xs.borrow()
    let before: Int = view.len
    let after: Int = await ready()
    return before + after

func main() -> Int:
    return 0
`)
}

func TestAsyncBorrowLifetimeRejectsPostAwaitLocalUse(t *testing.T) {
	t.Parallel()
	testkit.RequireFileCheckErrorContains(t, `
async func ready() -> Int:
    return 1

async func caller(xs: borrow []u8) -> Int:
    let view: []u8 = xs.borrow()
    let _: Int = await ready()
    return view.len

func main() -> Int:
    return 0
`, "borrowed view 'view' cannot be used after await suspension")
}

func TestAsyncBorrowLifetimeRejectsPostTryAwaitLocalUse(t *testing.T) {
	t.Parallel()
	testkit.RequireFileCheckErrorContains(t, `
enum AsyncErr:
    case failed

async func ready() -> Int throws AsyncErr:
    return 1

async func caller(xs: borrow []u8) -> Int throws AsyncErr:
    let view: []u8 = xs.borrow()
    let _: Int = try await ready()
    return view.len

func main() -> Int:
    return 0
`, "borrowed view 'view' cannot be used after await suspension")
}

func TestAsyncAwaitBoundaryRejectsBorrowedPointerAliasAfterAwait(t *testing.T) {
	t.Parallel()
	testkit.RequireFileCheckErrorContains(t, `
async func ready() -> Int:
    return 1

async func caller(x: borrow ptr) -> Int:
    let alias: ptr = x
    let _: Int = await ready()
    let sink: ptr = alias
    return 0

func main() -> Int:
    return 0
`, "cannot be used after await suspension")
}

func TestAsyncAwaitBoundaryRejectsBorrowedStructFieldAfterAwait(t *testing.T) {
	t.Parallel()
	testkit.RequireFileCheckErrorContains(t, `
struct Holder:
    item: ptr

async func ready() -> Int:
    return 1

async func caller(x: borrow ptr) -> Int:
    let holder: Holder = Holder(item: x)
    let _: Int = await ready()
    let sink: ptr = holder.item
    return 0

func main() -> Int:
    return 0
`, "cannot be used after await suspension")
}

func TestAsyncAwaitBoundaryRejectsNestedBorrowedStructFieldAfterAwait(t *testing.T) {
	t.Parallel()
	testkit.RequireFileCheckErrorContains(t, `
struct Inner:
    item: ptr

struct Outer:
    inner: Inner

async func ready() -> Int:
    return 1

async func caller(x: borrow ptr) -> Int:
    let holder: Outer = Outer(inner: Inner(item: x))
    let _: Int = await ready()
    let sink: ptr = holder.inner.item
    return 0

func main() -> Int:
    return 0
`, "cannot be used after await suspension")
}

func TestAsyncAwaitBoundaryRejectsOptionalBorrowedPayloadAfterAwait(t *testing.T) {
	t.Parallel()
	testkit.RequireFileCheckErrorContains(t, `
async func ready() -> Int:
    return 1

async func caller(x: borrow ptr) -> Int:
    let maybe: ptr? = x
    let _: Int = await ready()
    if let payload = maybe:
        let sink: ptr = payload
        return 1
    return 0

func main() -> Int:
    return 0
`, "cannot be used after await suspension")
}

func TestAsyncAwaitBoundaryRejectsEnumBorrowedPayloadAfterAwait(t *testing.T) {
	t.Parallel()
	testkit.RequireFileCheckErrorContains(t, `
enum MaybePtr:
    case some(ptr)
    case empty

async func ready() -> Int:
    return 1

async func caller(x: borrow ptr) -> Int:
    let maybe: MaybePtr = MaybePtr.some(x)
    let _: Int = await ready()
    match maybe:
    case MaybePtr.some(payload):
        let sink: ptr = payload
        return 1
    case MaybePtr.empty:
        return 0

func main() -> Int:
    return 0
`, "cannot be used after await suspension")
}

func TestAsyncAwaitBoundaryJoinRejectsAwaitedBranchBorrowedAlias(t *testing.T) {
	t.Parallel()
	testkit.RequireFileCheckErrorContains(t, `
async func ready() -> Int:
    return 1

async func caller(flag: bool, x: borrow ptr) -> Int:
    let alias: ptr = x
    if flag:
        let _: Int = await ready()
    let sink: ptr = alias
    return 0

func main() -> Int:
    return 0
`, "cannot be used after await suspension")
}

func TestAsyncAwaitBoundaryJoinRejectsElseBranchAwaitBorrowedAlias(t *testing.T) {
	t.Parallel()
	testkit.RequireFileCheckErrorContains(t, `
async func ready() -> Int:
    return 1

async func caller(flag: bool, x: borrow ptr) -> Int:
    let alias: ptr = x
    if flag:
        let before: Int = 0
    else:
        let _: Int = await ready()
    let sink: ptr = alias
    return 0

func main() -> Int:
    return 0
`, "cannot be used after await suspension")
}

func TestAsyncAwaitBoundaryLoopRejectsBorrowedAliasAfterAwait(t *testing.T) {
	t.Parallel()
	testkit.RequireFileCheckErrorContains(t, `
async func ready() -> Int:
    return 1

async func caller(flag: bool, x: borrow ptr) -> Int:
    let alias: ptr = x
    var keep_going: bool = flag
    while keep_going:
        let _: Int = await ready()
        keep_going = false
    let sink: ptr = alias
    return 0

func main() -> Int:
    return 0
`, "cannot be used after await suspension")
}

func TestAsyncAwaitBoundaryRejectsInoutAliasAfterAwait(t *testing.T) {
	t.Parallel()
	testkit.RequireFileCheckErrorContains(t, `
async func ready() -> Int:
    return 1

async func caller(x: borrow ptr, out: inout ptr) -> Int:
    let alias: ptr = x
    let _: Int = await ready()
    out = alias
    return 0

func main() -> Int:
    return 0
`, "cannot be used after await suspension")
}

func TestAsyncAwaitBoundaryNestedAwaitRejectsBorrowedAlias(t *testing.T) {
	t.Parallel()
	testkit.RequireFileCheckErrorContains(t, `
async func first() -> Int:
    return 1

async func second() -> Int:
    return 2

async func caller(x: borrow ptr) -> Int:
    let alias: ptr = x
    let first_value: Int = await first()
    let second_value: Int = await second()
    let sink: ptr = alias
    return 0

func main() -> Int:
    return 0
`, "cannot be used after await suspension")
}

func TestAsyncAwaitBoundaryTryAwaitRejectsBorrowedAlias(t *testing.T) {
	t.Parallel()
	testkit.RequireFileCheckErrorContains(t, `
enum AsyncErr:
    case failed

async func ready() -> Int throws AsyncErr:
    return 1

async func caller(x: borrow ptr) -> Int throws AsyncErr:
    let alias: ptr = x
    let _: Int = try await ready()
    let sink: ptr = alias
    return 0

func main() -> Int:
    return 0
`, "cannot be used after await suspension")
}

func TestAsyncAwaitBoundaryUnreachableAwaitDoesNotInvalidate(t *testing.T) {
	t.Parallel()
	testkit.RequireFileCheckOK(t, `
async func ready() -> Int:
    return 1

async func caller(x: borrow ptr) -> Int:
    let alias: ptr = x
    if false:
        let _: Int = await ready()
    let sink: ptr = alias
    return 0

func main() -> Int:
    return 0
`)
}

func TestAsyncAwaitBoundaryAllowsOwnedScalarAndCopiesAfterAwait(t *testing.T) {
	t.Parallel()
	testkit.RequireFileCheckOK(t, `
async func ready() -> Int:
    return 1

async func caller(xs: borrow []u8, text: borrow String) -> Int
uses alloc, mem:
    let scalar: Int = 7
    let copied_bytes: []u8 = xs.window(0, 1).copy()
    let copied_text: String = text.window(0, 1).copy()
    let _: Int = await ready()
    return scalar + copied_bytes.len + copied_text.len

func main() -> Int:
    return 0
`)
}

func TestAsyncAwaitBoundaryAllowsSafeImmutableCallableSnapshot(t *testing.T) {
	t.Parallel()
	testkit.RequireFileCheckOK(t, `
async func ready() -> Int:
    return 1

async func caller() -> Int:
    let base: Int = 1
    let cb: fn(Int) -> Int = fn(x: Int) -> Int:
        return x + base
    let _: Int = await ready()
    return cb(41)

func main() -> Int:
    return 0
`)
}

func TestAsyncAwaitBoundaryRejectsCallableMutableCaptureAfterAwait(t *testing.T) {
	t.Parallel()
	testkit.RequireFileCheckErrorContains(t, `
async func ready() -> Int:
    return 1

async func caller() -> Int:
    var total: Int = 1
    let cb: fn(Int) -> Int = fn(x: Int) -> Int:
        return x + total
    let _: Int = await ready()
    return cb(41)

func main() -> Int:
    return 0
`, "callable capture cannot be used after await suspension")
}

func TestAsyncAwaitBoundaryRejectsReturnedCallableBorrowedCaptureAfterAwait(
	t *testing.T,
) {
	t.Parallel()
	testkit.RequireFileCheckErrorContains(t, `
func identity(cb: fn(Int) -> Int) -> fn(Int) -> Int:
    return cb

async func ready() -> Int:
    return 1

async func caller(text: borrow String) -> Int:
    let view: String = text.window(0, 1).borrow()
    let cb: fn(Int) -> Int = fn(value: Int) -> Int:
        return value + view.len
    let returned: fn(Int) -> Int = identity(cb)
    let _: Int = await ready()
    return returned(41)

func main() -> Int:
    return 0
`, "callable capture cannot be used after await suspension")
}

func TestAsyncAwaitBoundaryRejectsCallableResourceCaptureByExistingGuard(t *testing.T) {
	t.Parallel()
	testkit.RequireFileCheckErrorContains(t, `
async func ready() -> Int:
    return 1

async func caller() -> Int
uses runtime:
    let group: task.group = core.task_group_open()
    let cb: fn(Int) -> Int = fn(value: Int) -> Int:
        let other: task.group = group
        return value
    let _: Int = await ready()
    return cb(41)

func main() -> Int:
    return 0
`, "callable capture cannot be used after await suspension")
}

func TestAsyncAwaitBoundaryRejectsCallableBorrowedCaptureAfterAwait(t *testing.T) {
	t.Parallel()
	testkit.RequireFileCheckErrorContains(t, `
async func ready() -> Int:
    return 1

async func caller(text: borrow String) -> Int:
    let view: String = text.window(0, 1).borrow()
    let cb: fn(Int) -> Int = fn(value: Int) -> Int:
        return value + view.len
    let _: Int = await ready()
    return cb(41)

func main() -> Int:
    return 0
`, "callable capture cannot be used after await suspension")
}

func TestAsyncAwaitBoundaryAllowsStaticFunctionSymbolAfterAwait(t *testing.T) {
	t.Parallel()
	testkit.RequireFileCheckOK(t, `
func add1(x: Int) -> Int:
    return x + 1

async func ready() -> Int:
    return 1

async func caller() -> Int:
    let _: Int = await ready()
    let f: fn(Int) -> Int = add1
    return f(41)

func main() -> Int:
    return 0
`)
}

func TestAsyncAwaitBoundaryRejectsAwaitedBorrowedReturnSourceAndImportedInterface(
	t *testing.T,
) {
	t.Parallel()
	libSource := `module lib.await_boundary

pub async func view(xs: borrow []u8) -> borrow []u8:
    return xs.window(0, 1).borrow()
`
	appSource := `module app.main
import lib.await_boundary as lib

async func caller(xs: borrow []u8) -> Int:
    let value: []u8 = await lib.view(xs)
    return value.len

func main() -> Int:
    return 0
`
	requireCheckWorldFilesErrorContains(
		t,
		map[string]string{
			"lib/await_boundary.t4": libSource,
			"app/main.t4":           appSource,
		},
		"app/main.t4",
		"cannot be used after await suspension",
	)

	iface, err := compiler.GenerateInterfaceFromSource(
		[]byte(libSource),
		"lib/await_boundary.t4",
	)
	if err != nil {
		t.Fatalf("GenerateInterfaceFromSource: %v", err)
	}
	if !strings.Contains(string(iface), t4iface.ContractBlockBegin) {
		t.Fatalf("generated .t4i missing contract block:\n%s", iface)
	}
	requireCheckWorldFilesErrorContains(
		t,
		map[string]string{
			"lib/await_boundary.t4i": string(iface),
			"app/main.t4":            appSource,
		},
		"app/main.t4",
		"cannot be used after await suspension",
	)
}
