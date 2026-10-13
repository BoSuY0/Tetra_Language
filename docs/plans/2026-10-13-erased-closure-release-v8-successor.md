# Erased closure release ABI v8

## Predecessors and scope

This successor extends
`docs/plans/2026-10-13-closure-environment-v7-successor.md`,
`docs/architecture/memory_language_api_v1.md` and
`docs/architecture/memory_callabi_raw_bounds_successor_v1.md`.
It applies only to explicit `--memory-runtime-v2` on linux-x64.
The predecessors and the default callable layout remain unchanged.

## Signature carrier

For a proved closed source world, an erased function type can have several
capture layouts and invocation targets. The compiler builds one private enum
per canonical function signature. A case stores its target's capture fields
inline. Its discriminant is the invocation entry and the release entry:

- Invocation matches the discriminant and calls that exact checked target.
- Release uses the existing authenticated enum release descriptor. Its tag
  guards select only the active case's owned leaves.

Each case has a separate 32-slot capture window. Scalar zero padding moves the
later cases' fields to distinct owner slots. The predecessor's IR validator
identifies incoming claims by storage slot; this layout preserves that guard.
Sixteen supported captures occupy at most 32 slots. The padding owns nothing.
It is intentionally a functional representation, without a compactness or
performance claim.

The carrier contains no raw destructor address, unchecked indirect call,
reference count or additional allocation. Each capture birth contributes its
existing physical owner token. The ordinary Memory call ABI v3 transfers these
tokens with a consuming function parameter. A borrowing parameter transfers
no release authority. An invocation borrows the carrier and each resource
capture. It cannot release a captured owner.

The consuming entry proof checks the concrete release descriptor hash, exact
leaf/token coverage, the generated borrowing dispatcher and immutable carrier
storage. Local constructors can retain their original scalar source bindings.
The caller resolves each active payload's exact physical claim from its checked
constructor. An immutable constructor proves which other cases receive zero
metadata tokens. An unknown carrier must supply its authenticated token lanes.
No validator receives an exemption for a missing active token.

The caller can use the source type `fn(...) -> ...` for a local or parameter.
The compiler-private carrier erases the concrete capture layout. All source
targets that use that carrier have their full parameter ownership, result
ownership, effects and throw contract checked. A carrier is not an open foreign
function-pointer ABI. Unknown external targets keep their existing refusal.

## Exactly-once release and copies

An owned capture moves into the active case. Drop, scope exit or a consuming
parameter releases that case's owned leaves exactly once. Calling the value
does not release its environment. Source use after a move, consume or drop is
refused. Function parameters require explicit `borrow` or `consume`.

A plain assignment that would copy an owned function value is refused.
Use a borrowing call for shared access or an explicit consuming boundary for
transfer. There is no implicit retain operation. Resource-free captures remain
snapshots. A named non-capturing function can use a zero-payload adapter case
at an erased boundary. Its actual function and the existing nine-slot function
pointer representation do not change. Programs without a managed carrier keep
their predecessor callable representation.

## Modules

Carrier types and generated invocation functions use qualified, reserved names.
The compiler makes these internal declarations visible across source modules.
It checks the original source signature before changing representation. An
imported factory with one proved concrete target can still transfer its v7
environment through the canonical aggregate-result ABI. Calls in the importing
module borrow that same environment. This does not admit foreign callable
objects or change the frontend wire schema.

## Borrowed invocation results

A borrowed result carries a conservative source-lifetime proof. Its roots
include the environment and the resource arguments supplied to the invocation.
Aliases and derived views retain those roots. A later use prevents drop,
consume or reassignment of a root. A result that would escape a frame-owned
environment is refused. A borrowed environment or borrowed argument can supply
caller-owned result storage only after the ordinary borrow-return checker also
proves that source.

The source pass checks future uses in the enclosing statement blocks. It can
end a local result borrow after its last use. The normal checker, PLIR and
release validators still check the transformed program. Unknown result roots,
temporary-owner escape and consuming-parameter result storage are not given a
new exemption. The proof can be conservative when a signature has several
targets; it need not admit a result that only one target can prove.

The first managed resource-result proof covers primitive slices and String.
Borrowed aggregate, optional and nested result roots keep a precise refusal.
Borrowed function-value results need an environment-to-caller root map.
Ending an outer result source in a loop needs an iteration lifetime proof.

## Remaining fail-closed boundaries

The first erased carrier covers local values and borrowed/consumed function
parameters with owned captures. A signature with borrowed resource captures
keeps the v7 closed-target representation and its source-lifetime checks.
Erased aggregate-field storage needs complete enum-field release layout support.
It is refused before conversion. Mixed-target factory results remain refused:
the predecessor's enum return-authority path must first carry the selected
case's physical owner tokens. Single-target factories keep their proved v7 ABI.

Nested function-value captures, mutable callable reassignment, generic/async
closures, unproved callable origins, global/actor/task callable storage and
unsupported control flow retain precise refusals. This successor does not
change a runtime provider, relax a validator or authorize a default-lane flip.
