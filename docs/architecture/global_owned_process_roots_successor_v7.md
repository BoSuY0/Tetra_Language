# Global owned process roots successor V7

## Authority and predecessors

The Wave 7 user decision authorizes the first explicit Memory V2 global-owned
product on Linux x64. The default lane does not acquire this product.

The immutable predecessors are `memory_language_api_v1.md`, especially its
single-owner and reverse cleanup rules, `scalar_abi_v1.md`, and
`island_auto_closed_product_successor_v1.md`. The last document supplies the D1
terminal-process rule. This successor adds process-lifetime source storage.
It does not change the provider ABI, the frontend wire structures, or Auto
classification.

## Process lifetime and initialization

A private owned global in the entry module has one process root. The compiler
creates that root in the entry frame before the first source statement in
`main`. Owned global initializers run in declaration order. An initializer may
read an earlier initialized root. A direct or transitive read of a later root
is refused. Ordinary compile-time scalar globals keep their existing image
initialization.

The root is an ordinary checked local owner. It uses the existing canonical
birth, token, replacement and exit-release proofs. There is no second owner
registry and no provider authority reconstructed from a global pointer. Normal
entry return releases initialized roots in reverse construction order, after
source defers. The exit code is preserved. A fatal trap terminates the process;
process teardown reclaims its live storage, as in D1.

An omitted flat-slice initializer creates an empty owned slice. Optional roots
start at `none`. Other owned aggregate roots require a complete initializer.
The existing type, allocation, lifetime, release and physical guards still
check each initializer. An unsupported initializer does not produce a binary.

## Access and replacement

Synchronous private entry-module functions receive only the roots they access,
including transitive callees. A mutated root is an exclusive `inout` borrow.
An immutable or read-only root is a `borrow`. The compiler appends these arguments
in global declaration order. It does not change an exported or callback ABI.

An entry-frame replacement first evaluates the new owner, then uses the
existing canonical replacement cleanup for the old owner. Source code cannot
move a process root into a local, return it, drop it, or pass it to a consuming
parameter. A callee may read a root or mutate scalar storage through an
exclusive borrow. Replacing an owned root or an owned leaf in a callee remains
refused: the existing borrowed-parameter ABI does not prove general token
writeback. This restriction is a check-time diagnostic, not a link fallback.

A direct entry call may use the existing narrow `[]u8` inout fresh-replacement
contract. All its restrictions and value/token writeback checks remain. Scalar
optimization cannot delete release-authority events on the checked explicit
lane. Functions with these events retain their verified scalar instructions;
the unchanged input, output and translation validators still run.

Global `val` and `const` declarations retain their immutability. A callback,
closure, async function, Task or actor cannot access these process roots.
Public global storage, public root-accessing functions, cross-module root
transport, recursive entry calls, and shadowing a root name remain refused.
These exclusions keep the lifetime and exclusive-access proof local to one
synchronous entry call tree.

Fixed arrays with owned elements retain their existing read-only zeroed image
product. Storing an owner into them remains refused until their element-token
storage and process-exit release have a checked construction. This successor
does not reinterpret a fixed array as a dynamic slice. Dynamic owned arrays
and aggregate roots acquire only the sub-shapes accepted by their existing
canonical release contracts.

The verified initial product covers flat `[]u8`, `[]u16`, `[]i32`, `[]bool` and
builtin-created owned `String` roots. Dynamic collections of owned elements
remain refused for missing collection element authority layout. An aggregate
or producer-return shape without a closed release lifecycle stops during
checking. These restrictions do not authorize a lowering or linker fallback.

Optional flat-slice roots, structs with a flat-slice field, and enums with a
flat-slice payload also have checked initialization and normal-exit release.
This does not grant general aggregate replacement or borrowed token writeback.

## Required evidence

Acceptance uses compiled source and the real Linux x64 provider. Authenticated
provider-root counters must show equal successful births and releases, balanced
drop begin/complete counts, and zero live allocations and bytes at normal exit.
Legacy heap sidecars do not measure canonical V2 births. Fresh-process
RSS comparisons cover at least 1,000 replacements under a 1,600,000 KiB
address-space cap. Default-lane rows must match the pinned reference CLI.
