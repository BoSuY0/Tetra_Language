# Ownership And Effects Guide

Status: user guide for the conservative safety MVP in the current profile.

The current support boundary is `docs/spec/core/current_supported_surface.md`.
`docs/spec/flow/v1_scope.md` remains the future major-release contract and does not
turn planned safety work into a user guarantee.

## Ownership

The current checker covers local `borrow`/`inout`/`consume` marker validation,
same-call alias rejection, use-after-`consume`, borrow escape diagnostics, and
conservative resource lifetime checks for task, island, region-backed slice, and
containing-struct paths. It is not a full SSA lifetime solver.

Use diagnostics from `./tetra check <file>` as the source of truth. If a rule is
documented here but not covered by tests and release evidence, it remains a
future blocker rather than a user guarantee.

## Arenas

A request handler often builds many small values and needs none of them after its answer.
`arena(limit):` gives all of them back in one step at the end of the block, so they take the same
memory for any number of requests. Functions that you call from the block need no change.

```tetra
func handle(service: inout Service, name: borrow String) -> Int
uses alloc, mem:
    arena(1048576):
        let body = render(service.rows, name)       // all its texts and rows stay inside
        service.last_name = name + "!"              // made on the heap, outside of the arena
        if core.arena_left() < 0:
            return 503                              // the request used up its budget
        return send(body)
    return 500
```

- A value that holds memory leaves the block only as a constant, a `.copy()`, a text join, a call
  or a constructor that takes no owner from the block. The compiler refuses anything else:
  `region value cannot escape; use .copy()`. Numbers and other scalars are free.
- `limit` is a budget in bytes. `vector.push`, the maps and the heaps refuse to grow past it.
  Code that cannot refuse, for example a text join, continues.
  `core.arena_left()` is negative from the first refusal or overrun to the end of the block.
  Outside of an arena it is 2147483647.
- A function that keeps memory, for example in a global, runs outside of the arena. It takes no
  owner from the block: pass `text.copy()`.
- Destructors, `defer` and errors run as always, before the memory goes back.
- An arena cannot contain `await`, a message to an actor or a wait for one. Any of these can let
  another task run. Send the message after the end of the block.
- Outer values follow the rules of the heap. A text that you replace in a field of an outer record
  goes back to the heap at once, also when a function replaces it through `inout`.

[examples/cli/memory/arena/requests.t4](../../examples/cli/memory/arena/requests.t4) handles
100000 requests this way and checks that its memory stays constant.

## Effects And Capabilities

Effects describe observable operations such as IO, allocation, memory access,
runtime features, and unsafe capability use. Capability and unsafe boundaries
are specified in:

- `docs/spec/runtime/capabilities.md`
- `docs/spec/runtime/unsafe.md`
- `docs/spec/memory/islands.md`

## User Workflow

1. Declare only the effects a function needs.
2. Keep unsafe or capability-bearing code narrow.
3. Run `./tetra check <file>` and fix diagnostics before `build`; use `run`
   or release smoke commands only when you need execution evidence.

## Allowed patterns

- Forward borrowed values only to other borrowed parameters.
- Pass `inout` only to mutable locals that are not simultaneously borrowed or
  consumed in the same call.
- Move `consume` values exactly once and do not reuse or reassign the source
  local after the move.
- Use scoped islands for safe region allocation, and keep returned slices inside
  the island scope.
- Keep raw memory and capability creation inside small `unsafe` blocks with
  matching `uses` effects.

## Forbidden patterns

- Returning a borrowed value or an alias derived from a borrow.
- Passing a borrowed value to an owned or `inout` parameter.
- Reusing a consumed actor, task, island-backed slice, or scalar local.
- Letting scoped island handles or slices escape their scope.
- Treating `uses mem`, `uses io`, or an effect group as permission to create a
  capability token in safe code.

## Verification

```sh
go run ./tools/cmd/repo verify-docs --manifest docs/generated/manifest.json
go test ./tools/internal/repocmd/validate-diagnostic/... -count=1
go test ./compiler/... -run \
  "Effect|Uses|Capability|Unsafe|Ownership|Borrow|Consume|Inout|Island|Region|Privacy|Budget" \
  -count=1
```
