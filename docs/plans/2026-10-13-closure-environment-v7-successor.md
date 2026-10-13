# Closed-target closure environment ABI v7

## Predecessors and scope

This successor extends `docs/architecture/memory_language_api_v1.md` and
`docs/architecture/memory_callabi_raw_bounds_successor_v1.md` for explicit
`--memory-runtime-v2` on linux-x64. It also succeeds the closure and function-type
release refusals recorded in
`docs/plans/2026-09-26-linux-x64-memory-completion.md`. The predecessors remain
unchanged. Default-lane fnptr and callable-handle layouts remain unchanged.

## Representation and release ABI

A managed function value has one statically proved target and a compiler-private
environment struct. Its fields store capture snapshots in source-reference
order. Owned field construction moves each allocation authority into the
environment. The existing aggregate release descriptor and authenticated
Memory call ABI v3 carry each field's physical owner token. The environment is
inline; it adds no allocation, reference count, or provider primitive.

The concrete environment type identifies the target. Invocation uses a generated
function whose first parameter borrows that environment. This function reads
captures through its borrowed parameter. It cannot consume or release a capture.
It preserves the source function's explicit parameter ownership, result
ownership, effects and throw type. Calls use the existing exact-target call ABI
and validators. The original function-type signature is checked before
conversion. No unchecked indirect destructor or raw pointer is introduced.

Dropping an owned environment or transferring it to a consuming function closes
its owned leaves through the existing release plan. A call alone does not close
them. Borrowed fields carry the existing borrow-region tree. Existing return,
storage and source-release checks must reject an environment that outlives a
borrowed source. Failed proofs remain check-time errors.

Borrowed results from managed invocation remain refused. Their source lifetime
must be linked to the environment before a caller can drop that environment
while a result view remains live. Ordinary scalar results and fresh owned
resource results use the existing result ABI.

The source proof also tracks borrowed captures back to their local source or
borrowed parameter. A live borrowed closure prevents source drop, consume,
reassignment and calls whose ownership contract is unknown. Dropping a wholly
borrowed environment ends the function value without closing its source. This
drop becomes a checked no-op. The function value cannot be called afterward.
Owned captures cannot be moved a second time. Capturing a previous view after
its source lifetime ends is refused even if the closure only reads its length.

## Closed-target function parameters

A source function with a function-typed parameter is specialized for the proved
environment type at a call site. Managed arguments require explicit `borrow` or
`consume`. The specialization preserves every other parameter and the body.
Its canonical release and call contracts are derived by the normal checker.
Different environment types require different specializations. A managed
factory can return its environment and transfer its owner tokens through the
normal aggregate-result ABI. A borrowed environment cannot become an owned
escaping result.

The first consuming callback ABI requires all resource captures to be owned.
A closure with any borrowed resource capture must use a borrowed callback
parameter. A consuming boundary for those fields needs a separate per-field
ownership proof and is refused at check time. Direct local calls and local drop
can use a mix of owned and borrowed fields.

This is a source-checked, closed-target ABI. It does not change the frozen
function-value wire schema, admit arbitrary foreign function pointers, or
introduce a public erased environment ABI. Cross-module managed carriers,
global/Actor/Task storage, nested function-value captures, generic or async
closures, mutable function-value reassignment and mixed-target joins remain
unsupported until their own representation and lifetime proofs exist.

## Proof boundary

Conversion uses a private copy of the source world and is gated by both explicit
v2 and canonical release. It does not add a frontend AST field. Generated
environment constructors, invocation functions and specializations pass every
existing checker, PLIR, allocation-plan, ownership and backend validator.
Names in the generated namespace are reserved in this lane.

Capture resources initially use existing data-value release descriptors. Memory,
Allocator, Island, raw pointer, Actor, Task and function-value captures remain
refused. The conversion must not turn a rejected source function signature,
effect set or capture lifetime into an admitted one.

Initial resource fields are String and primitive slices (`[]u8`, `[]u16`,
`[]i32` and `[]bool`), with scalar companion fields and at most 16 captures.
Owned sources require a fresh allocation/copy, a consuming parameter, or a
source function's owned result contract. A plain resource alias does not prove
ownership transfer. Borrowed sources require a borrowed parameter, a static
String, or a proved view/result with tracked source lifetimes. Other origins
keep a precise refusal.

The first control-flow proof covers local bindings, calls, return, throw,
explicit drop, assignment, if, while and range-for. Match, if-let, defer and
other statement forms in a function that uses a managed closure remain refused.
Moving or consuming an outer owner/environment within a loop is refused. An
owner born in each iteration is supported. Reassignment of a resource source
invalidates capture proof for that source and its earlier views.

Native acceptance requires real-provider execution, release tracing with equal
births and releases and zero live owners, repeated calls before drop/consume,
and at least 1,000 iterations with bounded RSS in a fresh process under the
1,600,000 KiB address-space cap. Default comparisons use the reference CLI.
