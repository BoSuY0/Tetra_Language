package driver

import (
	"testing"
	"time"

	"tetra_language/compiler/opt/optlevel"
)

func TestCompactFuturesResumeAndShareScopeWithActorBackedFuture(t *testing.T) {
	const source = `
async func plus_one(value: i64) -> i64:
    return value + 1i64

async func calculation(seed: i64) -> i64
uses actors, runtime:
    var value = seed
    for step in 0..<3:
        let yielded = core.yield()
        value = (await plus_one(value)) + step as i64 + yielded as i64
    return value + (core.yield() as i64)

async func sleeps() -> i64
uses runtime:
    let status = core.sleep_ms(1)
    return 9i64 + status as i64

async func main() -> Int
uses actors, runtime, tasks:
    let scope = core.task_scope_open(-1)
    let a = core.start_async(scope, calculation(4294967296i64))
    let b = core.start_async(scope, calculation(8589934592i64))
    let c = core.start_async(scope, calculation(17179869184i64))
    let d = core.start_async(scope, sleeps())
    let selected = core.select(a, b, c, d)
    if selected < 0 || selected >= 4:
        return 1
    let value_a = await a
    let value_b = await b
    let value_c = await c
    let value_d = await d
    match value_a:
    case FutureResult<i64>.ready(value):
        if value != 4294967302i64:
            return 2
    case _:
        return 3
    match value_b:
    case FutureResult<i64>.ready(value):
        if value != 8589934598i64:
            return 4
    case _:
        return 5
    match value_c:
    case FutureResult<i64>.ready(value):
        if value != 17179869190i64:
            return 6
    case _:
        return 7
    match value_d:
    case FutureResult<i64>.ready(value):
        if value != 9i64:
            return 8
    case _:
        return 9
    return core.task_scope_close(scope)
`
	// With just two child Actor slots, all four children can coexist only
	// when the scalar futures run without allocating Actor slots.
	t.Run("single worker", func(t *testing.T) { runCompactFutureSource(t, source, 3, 1) })
	t.Run("worker pool", func(t *testing.T) { runCompactFutureSource(t, source, 3, 3) })
}

func TestCompactFuturesCancelDrainAndReuse(t *testing.T) {
	const source = `
async func calculation(input: Int) -> Int
uses actors, runtime:
    let yielded = core.yield()
    return input + yielded

async func main() -> Int
uses actors, runtime, tasks:
    let canceled_scope = core.task_scope_open(-1)
    let pending = core.start_async(canceled_scope, calculation(7))
    if core.task_scope_cancel(canceled_scope) != 0:
        return 1
    let canceled_result = await pending
    match canceled_result:
    case FutureResult<Int>.canceled:
        if core.task_scope_close(canceled_scope) != 0:
            return 2
    case _:
        return 3
    for round in 0..<32:
        let scope = core.task_scope_open(-1)
        let future = core.start_async(scope, calculation(round))
        let result = await future
        match result:
        case FutureResult<Int>.ready(value):
            if value != round:
                return 4
        case _:
            return 5
        if core.task_scope_close(scope) != 0:
            return 6
    return 0
`
	runCompactFutureSource(t, source, 1, 1)
}

func TestCompactFuturesStoreTicketsWithoutExtendingScope(t *testing.T) {
	const source = `
var futures: [2]Future<i64>

async func answer(value: i64) -> i64:
    return value

async func main() -> Int
uses actors, runtime, tasks:
    let first = core.task_scope_open(-1)
    futures[0] = core.start_async(first, answer(4294967296i64))
    let missing = await futures[1]
    match missing:
    case FutureResult<i64>.unavailable:
        let result = await futures[0]
        match result:
        case FutureResult<i64>.ready(value):
            if value != 4294967296i64:
                return 1
        case _:
            return 2
    case _:
        return 3
    if core.task_scope_close(first) != 0:
        return 4
    let second = core.task_scope_open(-1)
    futures[1] = core.start_async(second, answer(4294967297i64))
    let stale = await futures[0]
    match stale:
    case FutureResult<i64>.unavailable:
        let next = await futures[1]
        match next:
        case FutureResult<i64>.ready(value):
            if value != 4294967297i64:
                return 5
        case _:
            return 6
    case _:
        return 7
    return core.task_scope_close(second)
`
	runCompactFutureSource(t, source, 1, 1)
}

func TestCompactFuturesYieldBeforeDirectAwait(t *testing.T) {
	const source = `
async func answer(value: Int) -> Int:
    return value

async func waits() -> Int:
    return await answer(42)

async func main() -> Int
uses actors, runtime, tasks:
    let scope = core.task_scope_open(-1)
    let first = core.start_async(scope, waits())
    let second = core.start_async(scope, answer(21))
    if core.select(first, second) != 1:
        return 1
    let result = await first
    match result:
    case FutureResult<Int>.ready(value):
        if value != 42:
            return 2
    case _:
        return 3
    return core.task_scope_close(scope)
`
	runCompactFutureSource(t, source, 1, 1)
}

func TestCompactFuturesResumeWaiterAtItsOwnCompletion(t *testing.T) {
	const source = `
var tickets: [65]Future<Int>

async func answer(value: Int) -> Int
uses actors, runtime:
    let yielded = core.yield()
    return value + yielded

async func main() -> Int
uses actors, runtime, tasks:
    let scope = core.task_scope_open(-1)
    for started in 0..<tickets.len:
        tickets[started] = core.start_async(scope, answer(started))
    let first = await tickets[0]
    match first:
    case FutureResult<Int>.ready(value):
        if value != 0 || core.select(tickets[1], tickets[0]) != 1:
            return 1
    case _:
        return 2
    let last = await tickets[64]
    match last:
    case FutureResult<Int>.ready(value):
        if value != 64:
            return 3
    case _:
        return 4
    return core.task_scope_close(scope)
`
	runCompactFutureSource(t, source, 1, 1)
}

func TestCompactFuturesHonorScopeDeadline(t *testing.T) {
	const source = `
async func answer() -> Int:
    return 42

async func main() -> Int
uses actors, runtime, tasks:
    let scope = core.task_scope_open(core.deadline_ms(1))
    let child = core.start_async(scope, answer())
    let _sleep = core.sleep_ms(2)
    let result = await child
    match result:
    case FutureResult<Int>.timed_out:
        return core.task_scope_close(scope)
    case _:
        return 1
`
	runCompactFutureSource(t, source, 1, 1)
}

func runCompactFutureSource(t *testing.T, source string, actorLimit, workers int) {
	t.Helper()
	options := BuildOptions{
		Jobs: 1, Optimization: optlevel.O3, DeterministicClock: workers == 1,
		ActorLimit: actorLimit, ActorWorkers: workers, MemoryRuntimePolicy: MemoryRuntimeV2,
	}
	output, code, timedOut := buildAndRunWithOptionsTimeout(t, source, options, 20*time.Second)
	if code != 0 || output != "" || timedOut {
		t.Fatalf("run compact futures: exit %d, timeout %t, output %q", code, timedOut, output)
	}
}
