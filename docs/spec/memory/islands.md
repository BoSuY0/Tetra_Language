# Island memory contract

> Version: Tetra v1
>
> Status: Specification
>
> Architecture: TD-004-I

## Source contract

The source type `island` is one opaque affine slot. Its physical value is an
`IslandCapabilityV2`, not a mapping address. Bits 0 through 15 contain the owner
ordinal. Bits 16 through 63 contain a nonzero 48-bit capability epoch. The zero
word is invalid.

Source code cannot inspect, compare, copy, serialize, cast, or forge the value.
Reset and drop consume it. Whole-Island transfer moves it without changing the
capability or reparenting its direct process-child Memory domain.

The public release operation is `drop`. The former `free` statement always
produces a migration diagnostic and never lowers as an alias.

## Examples

A scoped Island releases its storage when the block ends. Copy a scalar out
of the block if you need the result later.

```tetra
func scoped_byte() -> Int
uses alloc, islands, mem:
    var result: Int = 0
    island(64) as region:
        var bytes: []u8 = core.island_make_u8(region, 1)
        bytes[0] = 42
        if bytes[0] != 42:
            result = 1
    return result
```

Several allocations can share one Island.

```tetra
func shared_region() -> Int
uses alloc, islands, mem:
    var sum: Int = 0
    island(128) as region:
        var a: []i32 = core.island_make_i32(region, 1)
        var b: []i32 = core.island_make_i32(region, 1)
        a[0] = 20
        b[0] = 22
        sum = a[0] + b[0]
    return sum - 42
```

If you create the Island explicitly, drop it once after the last use.

```tetra
func main() -> Int
uses alloc, capability, islands, mem:
    unsafe:
        var region: island = core.island_new(64)
        drop(region)
    return 0
```

## Arena statement

`arena(limit):` opens a region of the ordinary heap for one block. It needs no handle, and every
type works in it. `limit` is an `Int`, the budget in bytes. The word is a keyword only in this
form, so a function named `arena` stays legal.

```t4
struct Service:
    rows: Int
    last_name: String

func render(rows: Int, name: borrow String) -> String
uses alloc, mem:
    return name.copy()

func respond(service: borrow Service, body: borrow String) -> Int:
    return service.rows + body.len

func handle(service: inout Service, name: borrow String) -> Int
uses alloc, mem:
    arena(1048576):
        let body = render(service.rows, name)
        service.last_name = name.copy()
        return respond(service, body)
    return 500
```

1. Every heap allocation of the thread belongs to the innermost open region. This includes the
   functions that the block calls. A thread that starts in the block uses the heap.
2. An outer place is a binding from before the block, an `inout` parameter, a global, a result or
   an error. A type that holds memory goes there only from a constant, another outer place, a
   copy, a join, a call that is given no owner of the region, a field of such a call, or a
   constructor, tuple, `match` or optional of such values. A region binding that is passed as
   `inout` counts as given.
3. The operation that makes such a value runs outside of the region, on the heap. So does a call
   that takes an outer place as `inout`, and a call that can throw an error with memory.
4. A function keeps memory if it stores an owner in a global, sends it, starts a thread, calls
   foreign code, or gives an owner to a function that does. It runs outside of every region and
   accepts no owner of one.
5. `await`, a message to an actor, a receive and every call that can suspend are compile errors
   in the block.
6. Regions nest. What leaves the inner one goes to the heap, never to the outer region.
7. The region ends after the `defer` statements and destructors of the block, and before those of
   the blocks around it.

The budget does not stop a program. A library operation that can refuse does so if its request
does not fit, and other allocations continue. `core.arena_left()` returns the lowest value so far:
the bytes left, or a negative number after an overrun or a refusal. In a call that runs outside,
and without an arena, it returns 2147483647.

The checks of the heap hold for every block of a region: `release` refuses a wrong size, a wrong
address and a second release with status 70 and the message `MEMRT2006` on every target that can
write a message, and a checked access must stay in one live block. A released block is wiped at
once. A region takes chunks of 64 KiB, and a block above 32 KiB has a mapping of its own. Each
thread keeps one empty chunk, so a region that fits in it needs no system call. Memory reports
count a chunk as one owner, the place of the statement.

Regions exist on Linux x64 with the current memory runtime. A program may call C and still use
them. Other targets apply the same rules and use the plain heap. So do programs in which a thread
can appear that Tetra did not start: those that give C a function to call, and those with imported
objects or assembly of their own. In all these cases `core.arena_left()` stays 2147483647.

## Owner arena

The Island owner arena contains 65,536 fixed rows. Each row is 128 bytes and
has 64-byte alignment. The row extent is 8,388,608 bytes.

| Offset | Field | Rule |
| ---: | --- | --- |
| 0 | state | `FREE`, `OPENING`, `ACTIVE`, `RESETTING`, `CLOSING`, `RETAINED`, or `RETIRED` |
| 4 | ordinal | 0 through 65,535 |
| 8 | lifecycle generation | nonzero and nonwrapping after first claim |
| 16 | capability epoch | nonzero low 48 bits; high 16 bits zero |
| 24 | capacity bytes | 0 through 2,147,483,631 |
| 32 | domain handle | exact Island Memory domain |
| 40 | allocator authority | exact matching authority |
| 48 | backing base | page aligned while the mapping exists |
| 56 | backing bytes | capacity plus active header |
| 64 | allocation token | exact direct-mapping token |
| 72 | bump bytes | payload-relative used high-water |
| 80 | operation gate | bit 63 closes admission; low bits are transient pins |
| 88 | active header bytes | normal 32; debug 4,096 |
| 92 | backing flags | debug and retained bits only |
| 96 | free-list link | ordinal plus one |
| 104 | retention sequence | nonzero only for retained debug mappings |
| 112 | mapped bytes | checked page-rounded backing length |
| 120 | last scrubbed epoch | zero or the exact prior epoch |

The layout digest is:

`aaa5757729f33dcdf1d33a88e735364d91da88e4239d9e0564fd629b393cf993`

The compiler proves lexical borrow closure. No runtime `live_borrows` field
exists. The operation gate is only runtime operation admission. Its valid open
pin counts are 0 through 65,535.

## Creation transaction

Creation validates the capacity, profile, compiler authority, and process root
Memory pair. It then performs this order:

1. reserve a nonretired row and publish `OPENING` with fresh identities;
2. open an Island domain under the process domain with the exact capacity;
3. reserve one sealed backing-provider transaction;
4. reserve debug governor credit when the debug profile is active;
5. create one dedicated private mapping, including at zero capacity;
6. publish direct metadata and the complete open result;
7. copy and validate every owner-row field; and
8. release-publish `ACTIVE`, then construct the source capability.

An expected resource failure rolls back before step 8 and returns no owner. The
source wrapper then emits its stable diagnostic and exits. It never returns a
zero or stale capability.

## Bump allocation

An allocation acquires one operation pin, validates the complete current
capability and row identity, and uses checked alignment and end arithmetic. The
new end must not exceed the exact capacity. Publication updates only the bump
high-water and returns a slice in the current compiler region.

## Region Typing

Each derived slice has a compiler-hidden region bound to one Island capability
epoch. Scoped islands remain safe because the compiler rejects escape, reset,
drop, and transfer while a derived safe borrow is live.

## Reset transaction

Reset requires compiler proof of zero live safe borrows. It acquires and
revalidates one operation pin, promotes the exact sole pin to closed admission,
and changes `ACTIVE` to `RESETTING`.

The runtime then scrubs exactly the prior used payload range, stores the prior
epoch, sets the bump to zero, updates the header canary, publishes the next
epoch, returns to `ACTIVE`, and reopens operation admission. The lifecycle
generation stays unchanged. A post-exclusive integrity failure never revives
the owner or returns a capability.

## Drop transaction

Drop also requires compiler proof of zero live safe borrows. It closes
admission, authenticates all identity and extent fields, and changes `ACTIVE`
to `CLOSING`.

Normal close unmaps `mapped_bytes`. Debug close scrubs the used range, discards
complete payload pages when present, and applies `PROT_NONE` to the complete
mapping. A syscall failure preserves the complete `CLOSING` identity for exact
trusted retry.

After successful normal close, the runtime clears nonidentity fields and makes
the row `FREE`, unless either identity would wrap. Such a row becomes
`RETIRED`. After successful debug close, the row becomes `RETAINED`, keeps
closed admission, and is never reused.

## Debug governor

The debug profile reserves mapping credit before the mapping operation. The
combined live and retained set cannot exceed 4 GiB of virtual space or 4,096
mappings. Successful debug drop moves credit from the live subset to the
retained subset. Credit returns only after final teardown unmaps the exact
retained mapping.

## Atomic region transfer

`domain_move` accepts at most 256 unique 32-byte entries and one of the three
frozen transfer kinds. It validates every allocation token, source pair,
destination pair, requested-byte sum, usable-byte sum, and budget before
commit. It pins each unique domain once and takes nonblocking transfer locks in
ascending ordinal order.

After preflight, the commit only subtracts source counters, adds destination
counters, and rewrites allocation ownership. There is no fallible action in the
commit. A same-domain entry is a validated no-op.

## Target and provider boundary

The Linux x86-64 physical contract uses a sealed two-symbol Island backing
provider. The symbols are not members 19 and 20 of the Memory full provider and
are not part of the Kernel companion. Source code cannot import them.

Another target must implement its own proved physical contract while preserving
the source semantics above. A compile-only heap adapter, no-op release, pointer
token, or compatibility fallback does not satisfy this specification.

## Epic 06 coverage

The Island rules preserve the audited `uses islands, mem` effect boundary,
affine ownership, compiler-proved borrow closure, and explicit `drop` release.
