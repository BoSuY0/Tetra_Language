# Tetra Linux x64 Memory Closure v2 — implementation plan

Date: 2026-07-09
Status: active
Base commit: `11d279a9`

## Phase 0 — workflow and clean baseline

1. Create the canonical workflow kernel and tracked design/implementation
   documents.
2. Record repository, compiler/runtime ABI, and release-gate inventories.
3. Capture five-sample compiler RSS and existing macro performance on the clean
   base commit.
4. Capture runtime idle/churn/trim RSS and mapping counts for current behavior.
5. Add executed RED characterization for every known gap. Filtered tests are
   local evidence only.
6. Port commit `f34a79dc803692d1cbb61a8cc9fbc3a627935ed1` exactly or port its
   exact pruning logic and tests when formatting conflicts prevent cherry-pick.

## Phase 1 — semantics foundation

1. Prune orphan resource IDs and converge the actor/task loop fixed point.
2. Align ownership tests and specification with field-wise rebuild.
3. Sort consumed descendant paths for deterministic diagnostics.
4. Correct selective-import enum constructor classification in the
   interprocedural call graph.
5. Add parser, formatter, LSP, semantics, diagnostics, and migration handling
   for `drop(expr)`.
6. Replace legacy raw allocation/free with tokenized unsafe
   `adopt_raw`/`free_raw`.
7. Track per-leaf initialized/drop state through branch, loop, try, throw,
   overwrite, return, break, continue, defer, and cancellation.
8. Implement conditional result ownership for actor/task APIs.
9. Reserve `deinit` with a stable unsupported diagnostic.

## Phase 2 — descriptors and lowering

1. Define `ReleaseDescriptorV1` and `ReleaseBindingV1` in checked compiler
   models with stable digesting.
2. Propagate descriptors through signatures, returns, throws, interfaces,
   `.t4i`, and cached artifacts.
3. Make PLIR cleanup actions reference exact descriptors and guards.
4. Traverse every owned leaf instead of the owned-return single-slot heuristic.
5. Lower descriptor graphs into resolved `IRDropOwned` and release operations.
6. Remove mmap-owner inference from consumed pointers.
7. Remove the unplanned internal `lower.LowerModules` path.
8. Make `TaskRegion` and `RequestRegion` real storage classes.
9. Convert `ActorMoveRegion` to `TransferKindActorMoveRegion`.
10. Restrict last-use cleanup motion to `EarlyReleaseSafe` descriptors.

## Phase 3 — central Linux runtime

1. Add lazy-link selection for one `__memrt` object.
2. Implement v1 memory backend symbols and audit signatures.
3. Define and implement v2 init/shutdown, worker, heap, drop, domain, and
   telemetry symbols.
4. Reject runtime overrides with a mismatched ABI or descriptor digest.
5. Delete `OwnedAllocDropLowering` after default cleanup is live.
6. Prove zero-allocation binaries omit `__memrt`.

Packet 1 freezes the ordered v2 slot ABI before provider implementation:

```text
init 0/2                 shutdown 0/1
worker_attach 5/2        worker_detach 2/1
allocate 5/1             drop_begin 3/1
drop_finish 3/1          domain_open 5/2
domain_move 6/1          domain_close 1/1
trim 0/1                 telemetry_snapshot 3/2
```

Every row is namespaced as `__tetra_memory_<name>_v2`, stays within six SysV
arguments and two results, and has a SHA-256 digest over its declared executable
contract. The full-provider digest covers the unique ordered union of six v1 and
twelve v2 symbols. Packet 1 also freezes status codes, 24-byte allocation/move
records, token/domain packing, separate domain-owner values, the `MaxUint64`
unlimited-budget sentinel, worker and transfer enums, fatal codes, all 45 size
class transitions, and the decodable `tetra.runtime.memory.v3` wire contract. It
does not add provider/backend behavior or claim emitted telemetry counters.
The telemetry symbol digest includes the canonical wire-schema digest over exact
offsets, strict scope ordering, direct class ID 45, the non-sparse acyclic
domain-parent forest rooted at the process domain, reserved rules, and all 30
counter ID-to-name mappings; stale overrides therefore change the full provider
digest.
Fatal behavior is contract-only in this packet: the later provider must write
the exact stable `tetra: fatal memory MEMRT2xxx <slug>\n` line through raw file
descriptor 2 and call `exit_group(70)`.

## Phase 4 — `worker_span_heap_v2`

1. Implement class generation for four classes per doubling.
2. Implement 64 KiB small spans, 256 KiB medium spans, and direct mappings.
3. Keep metadata separate and map block state transitions explicitly.
4. Implement the sparse page map and validate pointer/token before metadata.
5. Add generation/epoch handling and stable fatal diagnostics.
6. Install the approved TLS layout for main and cloned workers.
7. Implement eight remote lanes plus a large lane with futex-protected batches.
8. Drain on all approved boundaries and instrument every transition.

## Phase 5 — reclamation

1. Decommit and protect an empty span synchronously.
2. Enforce per-shard decommitted span cache limits.
3. Enforce large-extent cache byte/count limits and immediate oversized unmap.
4. Implement worker quiescence and complete trim.
5. Separate free/reuse/decommit/release counters.
6. Add syscall fault injection and idempotence tests.

## Phase 6 — regions and islands

1. Implement a multi-allocation function arena.
2. Wire request regions into the production request wrapper and every exit.
3. Add a lazy hidden task arena and close it before terminal publication.
4. Make island reset decommit and island drop unmap.
5. Generate LIFO cleanup logs for nontrivial arena allocations.
6. Prove escape analysis excludes escaping values from temporary regions.

## Phase 7 — actor/task transactions

1. Freeze Actor API v2 and Task API v2 compiler/runtime digests.
2. Implement prepare/fill/commit/abort for send and spawn.
3. Preserve exact original payload on all pre-commit failures.
4. Transfer domain ownership only at commit.
5. Carry ownership masks, drop-plan IDs, epochs, and logical bytes.
6. Move cleanup responsibility to receive/result frames.
7. Drop pending payloads on exit, cancel, kill, abandoned result, and shutdown.
8. Keep hard task kill disabled until cleanup unwind is complete.
9. Cover mailbox/pool exhaustion, stale/invalid targets, cancellation windows,
   and digest tampering with fault injection.

## Phase 8 — telemetry, migration, and final gates

1. Implement `tetra.runtime.memory.v3` snapshots and invariant validators.
2. Replace fabricated Actor Core reports with executed artifacts.
3. Add the Memory Closure v2 validator consuming real compiler/runtime digests.
4. Wire it into Memory Core v2, actor foundation, Memory100, CI, and release.
5. Update CLI, formatter, LSP, examples, specs, and migration guide.
6. Reject stale APIs, handles, interfaces, objects, caches, and runtime ABI.
7. Run allocator boundary/race/native multithread/fault matrices.
8. Run 10,000 sequential actor/task lifetimes and the numerical RSS gates.
9. Run macro/telemetry/compiler RSS performance gates.
10. Run the full final verification chain from a clean same-commit checkout.

## Numerical acceptance

- Four simultaneous OS workers with distinct TLS IDs.
- `10^7` mixed operations without corruption or deadlock.
- 20 rounds times `10^6` churn operations.
- RSS slope at most 256 KiB per round.
- Last-ten spread at most max of 8 MiB or 5 percent of warm RSS.
- After drain and trim: no live, pending, committed-empty, or cached bytes.
- RSS at most idle plus 8 MiB; mappings at most idle plus eight.
- Macro median geomean at most 1.10 times baseline.
- No Tier-1 workload above 1.15 times baseline.
- Telemetry overhead at most 5 percent.
- Compiler median RSS at most 1.10 times clean baseline.

## Final status rule

Any unknown, skipped live test, dirty checkout, fabricated evidence,
performance miss, or legacy bump fallback leaves the project `PARTIAL`.
