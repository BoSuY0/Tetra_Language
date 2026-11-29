# Aliased aggregate return successor v12

## Predecessors and scope

This version extends `../ownership_v1.md`, `memory_core_v2.md`,
`owned_string_aggregate_successor_v10.md`,
`../../architecture/memory_language_api_v1.md`, and
`../../contracts/memory/memrt-lifecycle-binding.v1.json`.

The construction requires the selected canonical V2 memory route on linux-x64.
The approved default selector can select the same route. This version changes
no source type, frontend field, value layout, provider ABI, release ABI,
allocation rule, or library source.

## Checked alias groups

A synchronous, nonthrowing function can return a struct whose owned allocation
leaves have duplicate provenance. Each admitted group has one exact source
parameter leaf and one direct owner leaf. Every other leaf in that group is an
immutable alias of the direct owner. The current admitted aliases are another
direct reference to the same parameter leaf or a literal `prefix(n)` view.
The direct owner must be present for zero-length and nonempty views.

The semantic proof starts from the checked return provenance. It requires the
exact parameter index, parameter leaf path, result leaf path, and leaf type. It
also requires default parameter ownership and the canonical aggregate release
fact. A top-level immutable local can carry a nested struct literal to the
return. The proof follows only exact field initializers and checked local types.
It can also replay direct, straight-line assignments to a mutable local. Each
assignment must occur before the immutable alias that captures the local, or
before the return when the return creates the alias. Declaration order selects
the first direct reference as the owner.

The proof refuses a mutation after alias creation, a control-flow, compound,
field, or element mutation of the carrier, a dynamic prefix length, a different
view operation, an unresolved field or local, incompatible leaf types, and an
alias group without a direct owner. These refusals occur before the predecessor
aggregate-return lowering can use an unauthenticated physical token.

## Canonical release and physical tokens

PLIR keeps one canonical release binding for the source allocation. Result
aliases are immutable views of that binding. Releasing through any bound name
retires the one binding and all its aliases. An alias does not create a birth,
an owner, or another release.

Linux-x64 lowering reruns the semantic proof against the retained checked source
and the exact return expression. It requires the physical result-token leaf set
to equal the checked leaf set. It also requires one semantic source for each
physical token local. Each distinct alias token local must have an exact chain
of adjacent local-load and local-store copies back to the direct owner's token.
Only then can lowering emit the same physical token value in each ABI lane.

The call ABI still has one token lane per owned result leaf. Repeated lane values
are a transport detail. They do not create repeated ownership because the caller
maps every proved alias leaf to the one canonical release binding.

## Retained boundaries and evidence

Throwing returns, asynchronous functions, enums, optional roots, mutations
after alias creation, control-flow carrier mutations, dynamic or unknown view
operations, unknown provenance, and alias groups without a direct owner retain
precise refusals. This version does not approve general overlapping mutable
slices or a new aliasing language rule.

Acceptance requires a minimal source probe and the three affected Surface
library probes to select V2. Native execution must show equal provider births,
drop begins, drop completions, and releases, with zero live owners and bytes.
Fresh-process exact smaps results at 1,000 and 4,000 iterations must stay flat
within the recorded bound and below the 1,600,000 KiB cap. Candidate-successful
default programs must keep identical exit status, stdout, and stderr.
