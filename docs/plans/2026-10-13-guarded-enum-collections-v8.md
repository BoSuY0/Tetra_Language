# Guarded enum collections successor v8

## Predecessors and scope

This successor extends
`docs/plans/2026-10-13-recursive-collection-release-v7.md`,
`docs/spec/ownership_v1.md`, `docs/spec/memory/memory_core_v2.md`, and
`docs/contracts/memory/memrt-lifecycle-binding.v1.json`.
String leaves retain the authority rules in
`docs/spec/memory/owned_string_aggregate_successor_v7.md`.

The compiler extension requires explicit V2 checker options on linux-x64.
It does not select the default build route. A default-route change belongs to
its own successor and acceptance evidence.

## Guarded record and claim

An enum record keeps its source tag in value slot zero. Its separate filled
word distinguishes a vacant slot from case zero. Each case defines the value
words that exist in that case. Each owner leaf has its own token and live word.
Overlapping payload words in different cases have separate guarded claims.

A read first checks filled, tag, and token/live state. It loads only the active
case's value words and pads inactive words with zero. It grants no token.
A take performs the same guarded read, transfers active tokens to a whole enum
claim, sets inactive destination tokens to zero, and clears the source record.
An empty case still produces a guarded zero-token claim. It creates no owner.

A put evaluates and stages its source before retiring the previous element.
It stages the tag first and copies only active payload words. It transfers the
whole claim, writes the active token/live pairs, zeros source tokens, and sets
filled. All inactive token/live pairs stay zero. Drop walks active leaves in
reverse order. Every physical guard must match the checked release descriptor.

## Source generation and joins

An intrinsic, checked nonthrowing producer, or named local owner can supply a
direct payload leaf. Installing that leaf retires its prior claim. A private
temporary identifies the payload generation; the assembled enum receives a
separate whole guarded claim. A source-path-to-binding map proves conservation
for every active leaf. Multiple leaves cannot share one source token.

The whole claim replaces the predecessor's frame-local aggregate alias rule
for an exact put into a local enum collection. This permits the collection to
retain the value after the case local's inner scope ends. It does not permit
global, actor, inout, return, or throwing transport through that rule.

Definite slot initialization intersects at branches and loop heads. A take
requires an initialized stable local slot. Whole-value put retires its source
generation even for an empty case. If one branch transfers a pre-existing
payload owner into a checked enum birth, the other branch releases that owner
on its edge into the join. This extends the predecessor's conditional consume
cleanup only for an authenticated enum assembly transfer. Ordinary assignments
and explicit drops retain their prior rules.

Payload views have distinct lexical identities even when source spellings are
reused. A saved alias keeps its owner identity. Replacement, take, or transfer
invalidates affected views. A later read is refused at check time. Scalar match
results can leave the observation; a payload header cannot escape it.

## Finite recursive walk

An enum can own a collection backing leaf. Its checked element layout defines
the child walk. A backing drop begins before its descendants and finishes only
after their guarded reverse walk. Parent, sibling, and child scratch frames
cannot overlap. Partially filled collections skip vacant records.

Enum headers have two value slots before their element layouts are complete.
Declaration resolution may defer their private release facts. It completes
every deferred fact before body checking or release construction. No deferred
header grants release authority. Static type cycles are refused. The existing
eight-owner nesting bound remains.

## Boundaries and evidence

Direct String leaves use their existing authenticated String allocation
descriptor and two value words. String literals and borrowed Strings do not
gain authority from this layout. The successor does not change String files
or its public ABI.

Payload structs, nested optional/sum guards, borrowed collection roots,
unsupported frame/capture combinations, and unsupported control positions keep
precise source refusals. The session report identifies tested source forms,
native release counts, RSS evidence, and unresolved integration constraints.
This document does not claim that all cross-feature combinations are complete.

## Wave 10 bounded extension

This section supersedes the boundaries above only for the source forms below.
It also names `docs/spec/memory/owned_string_aggregate_successor_v8.md` and
`docs/architecture/memory_runtime_default_selection_successor_v1.md` as
predecessors. The latter governs current default selection and compatibility.
The extension still requires the selected explicit V2 checker facts. It does
not change default selection, public value slots, or frontend AST fields.

An enum case can take a struct literal or a named struct literal owner whose
fields have independent unguarded heap or recursive-backing claims. Assembly
maps every field claim to its exact descriptor leaf. It retires the source
struct and every supplied field owner. Descriptor paths keep their existing
slash-separated segments. Source paths use dots. This spelling conversion
does not change a token's identity or descriptor.

A checked synchronous nonthrowing producer can supply a whole enum owner.
Its return descriptor must equal the element's derived descriptor. An element
take can also supply this whole claim. Inner enums and optionals retain each
leaf's complete guard chain. The record describes every nested tag and every
active value word. A tag is read only after its ancestor guards succeed.
Inactive value words are never loaded from the record. Inactive token and live
words must be zero. Read, take, put and reverse drop use the same ordered guards.
Source-aware validation rederives the descriptors and checks the exact tags,
value paths, token locals and emitted staging sequence. The existing finite
type-cycle and eight-level bounds remain. An absent payload creates no owner.

Immutable optional injections can forward a producer's existing leaf token.
The proof requires one declaration, no replacement, the exact injected type,
and the exact allocation descriptor. A statically inactive constructor path
returns zero authority. A later replacement cannot use this immutable proof.

An inline element replacement first stages its enum owner in a private local.
It then selects the destination and applies the predecessor whole-claim put.
The new owner exists before the old element is retired. This private statement
expansion adds no frontend fields. A dynamic put into a local backing owner
can replace any slot if no take hole is open. It proves no new stable read key.
Dynamic reads and takes still require a definite initialized stable slot.

Copying an element into a new owner uses a checked borrowed helper. The helper
copies each active leaf with its real copy intrinsic and returns a new guarded
enum. Replacing the source element leaves the copy owned. This extension adds
no generic enum `.copy()` intrinsic and gives no authority to a call-name
suffix. Receiver methods and direct calls resolve to actual core symbols.
A user `copy` or `lend` with a borrowed return preserves the view dependency.

Read-only borrowed calls can observe a proved local element or collection.
They are synchronous and nonthrowing, have no consume or inout parameters,
and return a scalar or a separately proved owned enum. The called function
must still pass its own source and release checks. A borrowed collection
parameter does not acquire a definite initialized-element proof. Its length
can be observed; an unproved element take remains refused.

String leaves keep their predecessor authority rules. Direct String enum
payloads retain their existing admission. A literal or borrowed String does
not become owned. Direct struct payload assembly with String fields remains
refused when it lacks independent field claims. No String implementation file
is changed by this extension.

Direct inner-sum payload assembly, optional-of-enum collection elements,
struct collection records that would discard an inner sum guard, mutable
enum-local replacement, unproved borrowed element roots, and unproved frame
or control-flow positions retain their source refusals. A whole guarded
producer or take does not authorize one of these other source positions.
Native acceptance and the remaining boundaries are recorded in the Wave 10
session report.
