# Global owners and fixed owned arrays, explicit V2 successor

## Predecessors and selection

This extends `global_owned_process_roots_successor_v7.md`,
`memory_language_api_v1.md`, and
`../plans/2026-10-13-recursive-collection-release-v7.md`. D1 fatal termination
still uses process teardown. Only a checked explicit `--memory-runtime-v2`
build on linux-x64 selects this construction. Auto and the default lane do
not change. No frontend wire field or provider ABI changes.

## Fixed-length backing construction

A mutable fixed array with owned elements needs private token/live metadata.
An image containing only value words cannot provide it. The compiler creates
an ordinary collection backing with exactly the source array length. Each
record uses the checked element layout, including the nested or guarded
release walk already required by that element type.

The source remains `[N]T`. Before creating the private checked slice-shaped
backing, the compiler proves its positive constant length and exact element
type. An explicit initializer must be `core.collection_new<T>(N)` with that
exact literal length. A global with no initializer uses the same construction.
Local declarations require the explicit initializer. Header replacement,
header aliases, whole-value moves, returns, consumes, and aggregate transport
remain refused. This is a private storage construction, not a source coercion
between arrays and slices.

Borrowed array parameters use this record layout only when all direct source
callers supply a checked backing of the same length and element type. Image
backings and arbitrary slices cannot enter this ABI. The functions must be
private and synchronous. Callbacks and captures retain a refusal. The ordinary
borrow, element initialization, hole, alias, transfer, bounds and release
validators still run on the construction. An empty record has no live owner.
Reading an uninitialized owned element remains refused. A fixed array that
has no runtime initializer or mutation retains the old read-only zeroed image
product, including its existing borrow ABI.

A local backing releases on ordinary scope exit. A global backing uses the
V7 entry-frame process root and releases at normal process exit. Element puts
use the existing checked collection replacement: retire the old live leaves,
store the new value and move its exact token/live metadata. Nested and guarded
elements use their existing walks. No cleanup authority is inferred from a
pointer or from a type spelling.

## Global collections and callee replacement

An entry-module global can own a collection with owned elements when its
checked element and value layouts exist. Its initialization order and normal
exit use the V7 process-root construction. Collection puts require a named
source with checked transfer authority. Element tokens stay in the backing
records, so an exclusive callee borrow can use the same checked put contract.
Unsupported nested, guarded, alias or control-flow combinations retain the
existing precise check-time refusal.

The source construction records fixed-array frames in a private checker
option. The final check refuses a quarantined release lifecycle in those
frames before PLIR. This option grants no ownership or release authority.

A scalar-result private callee can replace one bare `[]u8` process root
through the existing fresh-producer inout contract. It receives the incoming
value/token pair, releases the old owner through canonical overwrite cleanup,
and returns the new value/token pair. The caller installs both before further
access. The existing fresh-producer, single-inout-owner, no borrowed sibling
alias, nonthrowing and straight-line checks are mandatory. General aggregate,
String, typed-slice and forwarded borrowed writeback need their own proofs;
this successor does not grant them. Task, actor, async and callback access to
process roots stays refused.

A direct `core.make_u8(size)` replacement is normalized to a private checked
local producer with the same scalar argument. That producer returns the
intrinsic's fresh owner through the existing owned result ABI. This retains
the fresh-producer guard and the value/token writeback proof. It does not
permit a borrowed alias or an effectful sibling argument.

## Evidence

Acceptance uses compiled source on the real provider, authenticated owner
counters, zero live allocations at normal exit, and fresh-process RSS at
1,000 and 2,000 iterations under the 1,600,000 KiB cap. No allocator performance
work is part of this successor. Default builds are compared with `base/tetra`.

The RSS helper starts a fresh native process, stops it after exec, and samples
its `VmHWM` at syscall stops. All existing provider counter, digest, normal
exit and address-space cap checks also run. The 512 KiB growth threshold does
not change. The kernel defines `VmHWM` as peak resident size in its
[proc documentation](https://docs.kernel.org/filesystems/proc.html).
