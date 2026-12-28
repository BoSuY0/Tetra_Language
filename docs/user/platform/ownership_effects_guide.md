# Ownership And Effects Guide

Status: user guide for the conservative safety MVP in the current profile.

The current support boundary is `docs/spec/core/current_supported_surface.md`.
`docs/spec/flow/v1_scope.md` remains the future major-release contract and does not turn planned
safety work into a user guarantee.

## Ownership

The current checker covers local `borrow`/`inout`/`consume` marker validation, same-call alias
rejection, use-after-`consume`, borrow escape diagnostics, and conservative resource lifetime checks
for task, island, region-backed slice, and containing-struct paths. It is not a full SSA lifetime
solver.

Use `value: move T` when a named generic function takes a value of its type parameter `T`.
For a scalar type, the call copies the value. For other types, it consumes the value.
The instantiated function uses the normal copy or consume checks.

Use diagnostics from `./tetra check <file>` as the source of truth. If a rule is documented here but
not covered by tests and release evidence, it remains a future blocker rather than a user guarantee.

## Destructors

`impl T: Drop` gives a type a destructor. The compiler runs it, and the destructors of all values
inside of a value, without any code of yours.

```tetra
struct Pair:
    first: File      // both fields have a destructor
    second: File

func use(path: String) -> Int
uses alloc, mem:
    let pair = Pair(first: open(path), second: open(path))
    return pair.first.size      // closes pair.first, then pair.second
```

- **When.** A value ends with its block, also after `return`, `throw`, `break` and `continue`. It
  ends earlier when it is replaced, when a callee consumes it and does not hand it on, or when its
  list or collection removes it or ends. Locals of one block end in reverse order.
- **Order.** The destructor of the value itself runs first. Then its parts end in the order of
  their declaration: the fields of a record, the value in an optional, the payloads of an enum
  case and the elements of a list. A part can have parts of its own.
- **Once.** Each destructor runs exactly once. A part that you moved out ends with its new owner. A
  part that you replace ends at that moment. A destructor may end a field by hand, with
  `let held = self.field` and `drop(held)`; that field does not end again.
- **One owner.** A record, an optional or an enum with such a part has one owner, like the part. A
  move ends the old name, and the compiler refuses any later use of it.
- **Strings.** A value with a destructor owns the Strings in its own fields. A field takes a copy
  if the String has another owner. What the destructor leaves in the fields goes back to the heap.
- **One field of an unnamed value.** `make().first` takes that field out. The rest of the value
  ends first.
- **Limits.** Globals do not end with the process. A closure that can leave its function cannot
  capture a value with such a part, and a fixed array cannot hold one: the compiler refuses both.

## Values of globals

A global can get another value at any time, also inside of a function that you call. A name for the
old value stays correct, or the compiler refuses the program.

```tetra
var kept: Row?

func use() -> Int
uses alloc, mem, io:
    if let row = kept:
        kept = none
        return row.text.len     // row still has the old text
    return 0
```

- **Strings and plain records.** The name keeps the old value. The program copies the record and its
  Strings only if something can replace them while the name is in use. The old value is freed at the
  replacement, and the copy when nothing reads it any more.
- **Lists, buffers, destructors and root records.** Their storage ends with the replacement. The
  compiler refuses a later use of the old name, a call that can replace the global while an argument
  names its storage, and a global that a function gets as `inout` and also replaces by its name.
  Take a `.copy()` first, or read what you need before the replacement.
- **Elements.** Another name of a list or an array of a global does not follow a change of an element.
  After `let b = numbers` and `numbers[0] = 5`, the compiler refuses to read `b`, also if a function
  that you call changes the element. Read the global again, or take a `.copy()` first. A String that
  you read through such a name before the change stays correct.
- **Loops.** A loop keeps the list that it started with. Leave the loop with `break` or `return`
  after you replace that list.
- **State of a module.** A private variable can own a map, a list or a record of them, and its first
  value can come from a call or a constructor:
  `var jobs: hash.HashMap<String, Job> = hash.new<String, Job>()`. The
  functions of the module use it, also as callbacks. Other modules call these functions: the
  compiler refuses `pub` for such a variable. The initializers run in order before `main`.
- **No value yet.** A global without a value has the empty value of its type: zero, `false`, an
  empty text, an empty list or the first case of an enum with an empty payload. A call of a
  function that was never set stops the program.

## Values with several owners

The Strings, lists and closures inside of a record, tuple, optional, enum or list can have more
than one owner. The heap counts the owners of each of them.

- **A new owner.** A name, a field, an element, a result, a capture or a global that gets such a
  value has a share of every part. It copies nothing. A record can so hold a new list on one path
  and a list of its caller on another, and still be consumed, stored or replaced.
- **A String that you read again.** A String never changes, so `kept = text`, `Row(name: text)`,
  `list[i] = row.name`, `return kept` and a `consume` argument leave `text` as it is. Only a
  `borrow` parameter needs `.copy()` before it is stored or returned.
- **A copy.** `row.copy()` and `rows.copy()` give a value that shares nothing that can change. They
  work for texts, numbers, lists, maps and records of them. A part with a destructor, a function
  value or an optional list has no copy; the compiler names it. A function that keeps an argument
  takes it with `consume` and needs no copy.
- **The end.** A part goes back to the heap with its last owner: at the end of a block, at a
  replacement, at `drop`, or when an error leaves the function.
- **A second name.** After `let k = h`, a new value for `h` does not touch the lists that `k` still
  names. While a name for a part lives, `drop` leaves the value in memory until the end of its
  block.
- **A part of an element.** `rows[i].name = x`, `rows[i].count += 1` and `rows[i] = none` change the
  list in its place. The old part ends after the store, and a name that you gave to the old text
  still has it.
- **A list in a field.** `x.rows = y.rows` moves the list and leaves the field of `y` empty. The
  compiler refuses a later read of it.
- **A closure.** It takes a share of each String that it uses, so other names of the same String
  stay valid, also in a loop.
- **A callee with `inout`.** It can keep the old value of the argument, hand it on, or replace it
  again. The caller frees the old value when nobody has it any more.
- **A `borrow` result.** The caller gets a share of the String, the slice or the value, so a
  function can give a copy of its parameter new parts and lend that. A function that returns only
  a parameter, a field of it or a `window`, `prefix` or `suffix` of these lends the slice without
  a share, which costs nothing.
- **Values with a destructor.** They keep their single owner. A payload that you took from such a
  value, or a String payload, ends with it: the compiler refuses to read the payload after the value
  was moved or dropped. After `let z = x`, a payload of `x` with a destructor belongs to `z`. You
  can still read it by its name, but you cannot move it.
- **Other targets.** These rules hold in programs for Linux x64, x86 and ARM64, for Windows, for
  macOS and for WebAssembly under WASI and in the browser. WebAssembly cannot give memory back to
  its host, so the size of a module stays at its highest point and new values use the freed pages.
  Programs for Linux on RISC-V, kernels, object files, C libraries and programs without an
  operating system keep their memory until they end. The heap for macOS was tested without a
  real Mac.

## Parts beside their owner

One argument of a call can be a part of another one that the callee may change, as in
`use(rows[0], rows)` with `rows` as `inout`. The part keeps its value for the whole call, in any
order of the arguments, also for methods, closures and async functions.

A window cannot keep the elements of its list, and a value with a destructor has one owner. The
compiler refuses such a call. Pass the bounds of the window, or an index, instead. A list of plain
numbers is allowed: growth copies the numbers.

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

[testdata/selfhost/arena_requests.t4](../../../testdata/selfhost/arena_requests.t4) handles
100000 requests this way and checks that its memory stays constant.

## Effects And Capabilities

Effects describe observable operations such as IO, allocation, memory access, runtime features, and
unsafe capability use. Capability and unsafe boundaries are specified in:

- `docs/spec/runtime/capabilities.md`
- `docs/spec/runtime/unsafe.md`
- `docs/spec/memory/islands.md`

## User Workflow

1. Declare only the effects a function needs.
2. Keep unsafe or capability-bearing code narrow.
3. Run `./tetra check <file>` and fix diagnostics before `build`; use `run` or release smoke
   commands only when you need execution evidence.

## Allowed patterns

- Forward borrowed values only to other borrowed parameters.
- Pass `inout` only to mutable locals that are not simultaneously borrowed or consumed in the same
  call. A later argument may be a call that changes the same place, as in `add(cart, next(cart))`:
  that call ends before `add` starts, and `add` gets the new value.
- Give a value back with `defer:` and `close(tenant)` directly after taking it. Later changes and
  even another value of `tenant` are allowed; the call gets the last value.
- Move `consume` values exactly once and do not reuse or reassign the source local after the move.
- Use scoped islands for safe region allocation, and keep returned slices inside the island scope.
- Keep raw memory and capability creation inside small `unsafe` blocks with matching `uses` effects.

## Forbidden patterns

- Returning a borrowed value or an alias derived from a borrow.
- Passing a borrowed value to an owned or `inout` parameter.
- Reusing a consumed actor, task, island-backed slice, or scalar local.
- Letting scoped island handles or slices escape their scope.
- Treating `uses mem`, `uses io`, or an effect group as permission to create a capability token in
  safe code.

## Verification

```sh
bash scripts/dev/verify run documentation
```
