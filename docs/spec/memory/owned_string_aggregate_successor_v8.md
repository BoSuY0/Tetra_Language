# Owned String aggregate successor v8

## Predecessors and scope

This version extends `docs/spec/memory/owned_string_aggregate_successor_v7.md`,
`docs/spec/runtime/ownership_v1.md`, `docs/spec/memory/memory_core_v2.md`, and
`docs/contracts/memory/memrt-lifecycle-binding.v1.json`. It retains the D2 view
rule recorded in `docs/plans/2026-09-26-linux-x64-memory-completion.md`.

Admission requires explicit `--memory-runtime-v2` on linux-x64. The default
lane must keep its predecessor outcomes. This extension changes no public value
slots, frontend AST fields, allocation ABI, or function release ABI.

## Successor storage identity

A String replacement evaluates its new owner first. On success, it releases
the previous owner and transfers the replacement token into the same field
storage. A whole struct move then transfers each current String leaf. A loop
iteration must release those leaves before the next iteration creates owners
in those slots. The release lattice checks each birth, transfer, and terminal.

A compiler staging local has separate storage. Its name can include the field
path, but a later read of the aggregate header does not read that staging local.
The alias proof requires the exact String descriptor, one token at each end,
the same allocation identity, and a transfer earlier in the same CFG block.
It preserves exact staging reads and saved views as predecessor aliases.
Unguarded structs with String leaves use this proof. Guarded struct moves after
loop replacement remain refused until their generation proof is available.
Other ownership-bearing fields and unproved pointer retention also remain
outside this proof.

For a local `String?`, assigning `none` after replacement releases the present
leaf before installing the empty header. A checked empty-successor operation
records that storage change. It creates no token. Its proof requires the exact
adjacent leaf release and optional root. A saved payload view retains its old
identity. Reading it after release remains invalid.

## Fixed-size String arrays

A private entry-module local `[N]String` can use
`core.collection_new<String>(N)`, where
`N` is the same positive constant as its declared length. The fixed-array
source proof checks that length before creating private collection storage.
Each element uses the predecessor String value/token/live record. Element
overwrite releases its previous live String. Frame cleanup releases every
remaining live element and the backing allocation once.

A local borrow or inout parameter must have the exact fixed array type at
every caller. Headers are immutable. Array header moves, returned arrays,
aggregate array transport, explicit array drop, mixed image and owned record
storage, and callback transport keep the fixed-array check-time refusals.
Global storage remains governed by the separate process-root successor.

## Nested throwing String births

A private synchronous constructor stages its String leaves in source order
on a private AST copy. The checker proves each temporary as an ordinary named
owner. The constructor moves those owners only after all required births
succeed. If a later birth throws, ordinary frame cleanup releases each earlier
temporary. An overwrite keeps its old aggregate owned until that success.

This construction supports struct literals, enum payload constructors, and
direct throwing births injected into a local `String?`. A direct try producer
must have read-only arguments, no consume or inout parameters, and an error
without release authority. The checked return descriptor must still prove
owned String authority. Other control-flow expressions, async or callback
producers, and unsupported effectful siblings keep precise source refusals.
This version does not approve a throwing consume argument construction.

## Borrow argument temporaries

One fresh String can be passed to an explicit borrow parameter of a checked
scalar callee. The containing statement owns the temporary. It releases the
temporary after the statement, or on the callee's propagated error edge. A
throwing producer creates an owner only on its success edge. A literal is a
read-only image source; copying it creates a distinct owner.

The statement must be a direct call, optionally wrapped in `try`. Sibling
arguments are read-only. Borrowed results, multiple owned arguments, nested
arithmetic uses, consume or inout callees, and async callers remain refused.
This admission reuses the statement cleanup machinery and does not change
parameter ownership into consume.

## Evidence boundary

`n18_optional_string_copy` retains its v7 outcome: explicit v2 builds and exits
0; the default lane retains its source refusal. Each new admitted shape also
requires verified PLIR and real-provider native evidence. The session report
records release balance, live-at-exit state, and fresh-process loop RSS. This
document does not substitute a layout or descriptor for that evidence.
