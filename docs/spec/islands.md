# Islands

> Version: Tetra v1
>
> Status: Specification
>
> Architecture: TD-004-I

## Overview

An Island is an affine arena owner. It gives fast bump allocation and one
explicit lifetime for all values in the arena.

An `island` value is an opaque 8-byte capability. It is not a pointer. Source
code cannot inspect, compare, serialize, cast, forge, or duplicate its ownership.
Moving the value transfers ownership.

The capability contains a stable 16-bit owner ordinal and a nonzero 48-bit
epoch. The runtime resolves both fields through the fixed Island owner arena.
A stale capability cannot resolve a later owner or reset epoch.

## Creation

Use a scoped Island when the lifetime follows one block:

```tetra
func main() -> Int
uses alloc, islands, mem:
    island(4096) as isl:
        var bytes: []u8 = core.island_make_u8(isl, 64)
        bytes[0] = 1
    return 0
```

The scope consumes the Island with `drop` on each normal exit. A value derived
from the Island cannot escape the scope.

Trusted low-level code can create an explicit owner:

```tetra
func explicit_island_owner() -> Int
uses alloc, islands, mem:
    unsafe:
        let isl: island = core.island_new(4096)
        let bytes: []u8 = core.island_make_u8(isl, 64)
        drop(isl)
    return 0
```

`core.island_new` accepts capacities from 0 through 2,147,483,631 bytes. Zero
capacity is valid and still creates one dedicated mapping identity. The runtime
uses the caller's authenticated process Memory binding. The caller cannot
select the Island domain budget.

Creation publishes no source capability until the owner row, direct process
child domain, allocator authority, backing identity, and header canary are all
valid. A resource failure rolls back the complete unpublished transaction.

## Allocation

The built-ins `core.island_make_u8`, `core.island_make_u16`,
`core.island_make_i32`, and `core.island_make_bool` allocate from the current
bump high-water.

Each allocation uses checked size, alignment, offset, and capacity arithmetic.
The returned slice has a compiler-hidden region tied to the exact capability
epoch. It is invalid after reset, drop, or ownership transfer.

The compiler rejects these operations:

- return or store a derived slice beyond its Island region;
- reset, drop, or transfer while a safe derived borrow is live;
- erase the region through a generic or foreign call;
- duplicate or serialize Island ownership; and
- convert an Island to or from an integer or pointer.

## Reset

`core.island_reset` consumes the old owner and returns its successor:

```tetra
func reset_island_owner() -> Int
uses alloc, islands, mem:
    unsafe:
        let first: island = core.island_new(4096)
        if true:
            let bytes: []u8 = core.island_make_u8(first, 64)
            let value: Int = bytes[0]
        let second: island = core.island_reset(first)
        drop(second)
    return 0
```

Reset closes runtime operation admission, scrubs exactly the used payload
high-water, sets the bump to zero, and publishes the next nonzero capability
epoch. The stable owner ordinal and lifecycle generation do not change. The old
capability and every value derived from it become stale.

The compiler proves that no safe borrow is live. The runtime does not keep a
live-borrow counter. Epoch exhaustion fails before mutation and never wraps.
The inner block above ends the slice borrow before reset. Reading a slice for
the last time does not by itself end its lexical borrow.

## Drop

`drop(value)` consumes an Island owner. It is the only public Island release
statement.

Drop closes operation admission and authenticates the complete owner, domain,
authority, backing, token, and extent identity before close. A normal close
unmaps the page-rounded mapping. Only a successful close can clear the domain
pair and return or retire the owner row.

The former `free` statement is not an alias. The compiler reports a migration
diagnostic that instructs the user to use `drop`.

## Ownership transfer

Local bindings such as `let alias: island = owner` share one owner. A local
struct field can also name that owner. Dropping, resetting, or consuming any
alias invalidates every alias of the old capability. An alias does not acquire
a second release claim.

An unguarded struct can carry Island owners, including nested structs and
structs with owned heap slices. An explicit `consume` parameter receives one
release claim for each owned field. `drop(struct_value)` releases all those
fields and invalidates their derived slices. Borrowed, default and `inout`
parameters cannot acquire Island release authority this way. Each Island field
retains its capability; it does not receive a heap allocation token.

Local field construction, field release, whole-struct drop and consumed-struct
forwarding are supported. Direct, non-throwing calls can return unguarded
structs with fresh or explicitly consumed Island owners. Each owned Island
field starts a new caller lifetime. The compiler preserves its exact physical
result slot, including nested structs, mixed heap fields and results passed
through caller-provided return storage.
An owned result does not retain the consumed parameter's borrowed-region
identity. Other borrowed fields retain their region checks.

Direct, non-throwing calls can also return optional and enum values whose owned
payloads contain Islands and heap slices. Scalar fields and unguarded structs
can accompany those owners. Each possible owner has an exact result slot and
discriminator guard. Heap leaves retain separate allocation tokens; Island
leaves have no heap token. An inactive heap leaf carries no token authority.
Only the active case starts a caller lifetime. Empty results start none. Direct
forwarding, local copies, payload reads, explicit drop and scope cleanup retain
those guards. A function can consume a bare Island and return it conditionally.

Nested sums, consumed sum parameters, sum replacement and wider throwing
aggregate Island results remain incomplete.
These shapes do not acquire authority from the unguarded result path.

Moving a whole Island transfers the same affine capability. Its Memory domain
remains a direct child of the process domain. A move does not reparent the
domain and does not create a second owner record.

Region transfer uses one bounded atomic Memory transaction:

- at most 256 unique 32-byte move entries;
- one authenticated source domain and authority in each entry;
- one authenticated destination binding;
- checked requested-byte and usable-byte sums;
- one pin for each unique domain;
- nonblocking locks in ascending domain-ordinal order; and
- no failure after the ownership commit starts.

A same-domain transfer is a validated no-op. Duplicate entries, a wrong logical
sum, a stale allocation, a closed domain, lock contention, or insufficient
destination budget fails before ownership mutation.

## Debug retention

The debug profile uses a 4,096-byte active header. After a successful debug
drop, the runtime scrubs the used payload, discards complete payload pages, and
protects the complete mapping with `PROT_NONE`. It retains that mapping until
final process teardown.

Debug retention is bounded by both limits:

- 4,294,967,296 reserved virtual bytes; and
- 4,096 live plus retained mappings.

The normal profile uses a 32-byte header and does not claim deterministic raw
pointer faults after unmap. Safe stale capabilities still fail in both profiles.

## Target boundary

Linux x86-64 v1 uses the TD-004-I physical mapping and fault contract. Another
target must preserve the source capability, epoch, affine ownership, scrub, and
atomic-transfer rules through its own proved physical contract. It must reject
an unsupported operation instead of using a no-op release or heap fallback.

The compiler enables native Linux x64 Islands with `--memory-runtime-v2`.
Legacy memory mode and other targets currently reject source Island operations.

## Runtime identity

The runtime owns exactly 65,536 rows of 128 bytes. The logical row extent is
8,388,608 bytes, and each row is 64-byte aligned. The TD-004-I Island layout
digest is:

`aaa5757729f33dcdf1d33a88e735364d91da88e4239d9e0564fd629b393cf993`

The in-band backing header is an integrity canary only. The owner row and exact
capability are the identity authority.
