# Linux x64 default memory runtime selection successor v1

> Some documents that this record names left the repository.
> See [how to read them](../spec/policy/reference_names.md#removed-documents).

## Authority and predecessors

This successor records the approved Wave 8 default selection decision. Memory
runtime v2 becomes the first executable-build choice on Linux x64. Compatibility
with a working previous default build takes priority over this choice.

The predecessors are:

- `docs/architecture/memory_production_evidence_successor_v1.md` (V105).
- `docs/plans/2026-09-26-linux-x64-memory-completion.md:553-557`.
- `docs/architecture/island_auto_closed_product_successor_v1.md`.
- `docs/architecture/island_borrowed_allocation_successor_v1.md`.

This document supersedes their flag-selection restrictions and the closed-Island
predecessor's ban on starting a fresh previous-default build after a v2 refusal.
It does not authorize reuse of failed proof authority. It does not change an
ownership proof, a physical capability, a runtime ABI, a trust check, or a
fatal-path contract.

## Policy

For a Linux x64 executable build with no memory-runtime flag, try the complete
v2 build route. The attempt uses the same v2 semantic policy and authenticated
source, object, provider and linker construction as an explicit v2 build.
The existing `ExplicitMemoryRuntimeV2` checker fact describes this selected v2
attempt. The original user policy remains Auto and is reported separately.
Source replay must take its policy from its authenticated selected source fact
or permit. It must not invent that fact.

If the attempt refuses, discard its private output and run the previous Auto
route from newly loaded source. Do not print the attempt's error. If the previous
route also refuses, return its existing diagnostic. The previous Auto route
includes its existing closed-Island classifier; fallback does not mean forcing
the legacy route. An Island source that neither route admits keeps its exact
existing gate or its earlier, stronger diagnostic.

The fallback is a new build transaction. It does not turn a failed v2 proof into
permission to link its objects. Each route must pass all of its own guards and
trust checks. Route-specific cache identities remain distinct.

`--memory-runtime-v2` forces v2 and never falls back. The existing
`--legacy-memory-runtime` flag forces the legacy route and never tries v2.
The existing `--memory-runtime-v2=false` spelling also forces legacy.
The compatibility API option `MemoryRuntimeV2: true` still forces v2.
Conflicting flags or policy options remain errors.

Other targets, object and library emission, and interface-only checks keep their
existing selection. These operations do not become v2 executable builds.
The source-only `Parse` and `Check` APIs keep their existing checker options.

## Output and reporting

Probe output is private. A failed probe cannot replace an executable, publish a
report, or reuse its checked AST as fallback authority. A successful probe is
followed by the selected build at the requested output path so that existing
path-bound reports and artifact receipts remain authentic.

Ordinary CLI success output and fallback diagnostics do not acquire a selection
message. Build statistics record the requested policy, selected route and the
v2 refusal when fallback occurs. A requested memory or explain report also
writes `<output>.memory-runtime.json` with this selection. Its route value is
`v2`, `previous-default`, `legacy`, or `unchanged-target`. The `previous-default`
value identifies the fallback transaction; that transaction can itself select
one of the previous Auto routes. It is not a claim that its provider is legacy.
Existing phase reports measure the selected build. They do not include the
private probe's build time.

## Observable compatibility and acceptance

Before accepting the flip, compare every pinned default corpus program with
the pinned pre-wave compiler. Compare build outcome and native exit code,
stdout and stderr for each program. Do not lose a program that the pre-wave
compiler builds and runs. Do not change its program output. Record exact
timeouts and unsupported native fixtures as gaps, rather than successful runs.

Default programs previously refused only because they lacked an explicit v2
selection can now build if the complete v2 route admits them. This is an
intentional admission delta. Forced legacy and forced v2 behavior stay intact.

Executable bytes, provider selection, release behavior, peak memory and build
or run time can change. These are expected differences, not permission to change
program results. Every non-fatal admitted Island birth is released exactly once.
The existing whole-process fatal teardown rule remains in effect.

The first v2 probe can add build time. Allocation on v2 is currently slower.
Report tests whose existing time limits fail; do not silently raise their limits.
Allocator performance work is outside this decision.
