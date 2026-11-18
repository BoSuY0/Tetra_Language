# D4 async source-admission packages after native authority

## Status and measured boundary

This is planning input. It selects no package, runtime, source form, or admission.
Allocator and compiler performance work are outside scope.

The A/B/C evidence receipts are:
- `.cache/memory-w3-20261011/w3-s12/w12/interface-A.md`
- `.cache/memory-w3-20261011/w3-s09/w12/interface-B.md`
- `.cache/memory-w3-20261011/w3-s10/w12/interface-C.md`

At the cited Wave 12 receipts, packages A, B, and C are not complete. A has isolated native
construction but no positive source handoff. B has no same-ledger v4 terminal producer. C still
returns the final P68 denial. In this plan, "after A+B+C" means after those three gaps close in
one retained compiler/linker transaction. Their completion alone admits none of these programs.

The comparison CLI is the Wave 10c candidate with SHA-256
`8a6adf70de1e71f368fae3ecdad3735754d9642c7b851f2c9dc069c7adfe28ff`.
A CLI built from HEAD `9077da1` plus the concurrent dirty tree at 2026-10-15 16:56 +03:00 had
SHA-256 `070a6d76490f38930b09e9ea6aa18dc4e181d3836fee14efd6555e6faa348337`.
Both CLIs gave the same forced-v2 result for all 22 roots: exit 1, empty stdout, and `R` below.
Their default build results also matched and all failed. "First refusal" below means forced-v2,
the lane that emits `ASYNCV2001`; default diagnostics are a separate comparison.

`R(path,line,col,fn)` is one stderr line plus its trailing newline. Concatenate these fragments
with no added newline:

- `$ROOT/path:line:col: ASYNCV2001 async suspension in "fn" on explicit `
- `--memory-runtime-v2: missing proof: protected P68 continuation leaf, authenticated `
- `WorkerLocal Task owner, native suspension frame with completion, failure and cancellation `
- `cleanup, native terminal join, and final-image permit`

`$ROOT` is `/home/tetra/Desktop/Projects/Tetra_Language`. The earlier Wave 9 String-birth
diagnostic is no longer first: the Wave 10c candidate and current-tree CLI both stop at `R(11)`.

## Program feature matrix

`A` is an async declaration. `W` is `await` or `try await`. `TJ` is a concrete Task spawn and
join in the program. `Own` means allocation or affine-resource ownership crosses an async
result. `AH` means an actor handle crosses an async result; it is not actor execution. `D` means
an effect is declared but no operation uses it. Expected values are exit/stdout/stderr; `-`
means empty. These mains use synchronous paths, so companion fixtures must enter async code.

| ID | Shape | A | W | TJ | Own | Cancel | AH | Timer | I/O | Expected |
| --: | --- | :-: | :-: | :-: | :-: | :-: | :-: | :-: | :-: | --- |
| 1 | scalar | Y | Y | - | - | - | - | - | - | `42/-/-` |
| 2 | scalar | Y | Y | - | - | - | - | - | - | `42/-/-` |
| 3 | scalar | Y | Y | - | - | - | - | - | D | `4/-/-` |
| 4 | scalar | Y | Y | - | - | - | - | - | - | `0/-/-` |
| 5 | scalar | Y | Y | - | - | - | - | - | - | `0/-/-` |
| 6 | optional/Box/error | Y | Y | - | - | - | - | - | - | `0/-/-` |
| 7 | owned `[]u8` | Y | Y | - | Y | - | - | - | - | `0/-/-` |
| 8 | wide slices/view | Y | Y | - | Y | - | - | - | - | `0/-/-` |
| 9 | wrapped slices | Y | Y | - | Y | - | - | - | - | `0/-/-` |
| 10 | String view | Y | Y | - | - | - | - | - | - | `0/-/-` |
| 11 | wrapped String | Y | Y | - | - | - | - | - | - | `0/-/-` |
| 12 | affine handles | Y | Y | Y | Y | - | H | - | - | `0/-/-` |
| 13 | affine handles | Y | Y | Y | Y | - | H | - | - | `0/-/-` |
| 14 | affine handles | Y | Y | Y | Y | - | H | - | - | `0/-/-` |
| 15 | affine handles/error | Y | Y | Y | Y | - | H | - | - | `0/-/-` |
| 16 | affine handles/error | Y | Y | Y | Y | - | H | - | - | `0/-/-` |
| 17 | affine handles/error | Y | Y | Y | Y | - | H | - | - | `0/-/-` |
| 18 | raw ptr + `inout` | Y | Y | - | - | - | - | - | - | `0/-/-` |
| 19 | raw ptr/error | Y | Y | - | - | - | - | - | - | `0/-/-` |
| 20 | optional ptr/error | Y | Y | - | - | - | - | - | - | `0/-/-` |
| 21 | generic ptr/error | Y | Y | - | - | - | - | - | - | `0/-/-` |
| 22 | enum ptr/error | Y | Y | - | - | - | - | - | - | `0/-/-` |

No root performs cancellation, timer, or I/O work. Row 3 only declares the `io` effect. Rows
12-17 manipulate actor handles but do not spawn or send to actors. Their Task spawn/join work is
in the synchronous fallback. String and raw-pointer results are views, not allocation owners.

## Exact roots and current forced-v2 first refusals

Let `E` be `examples`, `M` be `examples/microservices`, and `C` be
`lib/core/async/async.tetra`. For rows 5-22, each `pack | file:line:col | fn` is the exact root
`M/pack/app/main.tetra` and refusal `R(M/pack/lib/file,line,col,fn)`.

1. `E/async/async_smoke.tetra | E/async/async_smoke.tetra:5:22 | caller`
2. `E/async/core_async_smoke.tetra | C:13:21 | lib.core.async.pair_sum`
3. `E/flow/flow_grammar_surface_smoke.tetra | `
   `E/flow/flow_grammar_surface_smoke.tetra:76:22 | `
   `examples.flow.flow_grammar_surface_smoke.async_caller`
4. `M/backend/misc/backend_sync_async_status_service.tetra | C:13:21 | `
   `lib.core.async.pair_sum`
5. `compiler_async_interface_pack | asyncs.tetra:7:22 | lib.asyncs.score`
6. `compiler_async_optional_pack | async_optionals.tetra:15:23 | `
   `lib.async_optionals.boxed_score`
7. `compiler_async_slice_memory_pack | async_slice_memory.tetra:25:21 | `
   `lib.async_slice_memory.sum_local`
8. `compiler_async_slice_lane_memory_pack | async_slice_lanes.tetra:35:22 | `
   `lib.async_slice_lanes.sum_i32_local`
9. `compiler_async_slice_shape_pack | async_slice_shapes.tetra:48:25 | `
   `lib.async_slice_shapes.sum_optional_local`
10. `compiler_async_string_memory_pack | async_string_memory.tetra:24:23 | `
    `lib.async_string_memory.score_local`
11. `compiler_async_optional_generic_string_pack | async_string_shapes.tetra:31:26 | `
    `lib.async_string_shapes.score_optional_local`
12. `compiler_async_resource_pack | async_resources.tetra:8:12 | `
    `lib.async_resources.relay_task`
13. `compiler_async_resource_wrapper_pack | async_wrappers.tetra:28:12 | `
    `lib.async_wrappers.relay_task_box`
14. `compiler_async_generic_resource_pack | async_generics.tetra:10:12 | `
    `lib.async_generics.relay_int`
15. `compiler_async_throw_resource_pack | async_throw_resources.tetra:13:16 | `
    `lib.async_throw_resources.relay_task`
16. `compiler_async_throw_resource_wrapper_pack | async_throw_wrappers.tetra:33:16 | `
    `lib.async_throw_wrappers.relay_task_box`
17. `compiler_async_throw_generic_resource_pack | async_throw_generics.tetra:15:16 | `
    `lib.async_throw_generics.relay_int`
18. `compiler_async_memory_pack | async_memory.tetra:20:21 | lib.async_memory.relay_sum`
19. `compiler_async_throw_memory_ptr_pack | async_throw_memory.tetra:29:25 | `
    `lib.async_throw_memory.load_local`
20. `compiler_async_optional_memory_ptr_pack | async_optional_memory.tetra:28:23 | `
    `lib.async_optional_memory.load_optional_local`
21. `compiler_async_generic_memory_ptr_pack | async_generic_memory.tetra:16:20 | `
    `lib.async_generic_memory.load_generic_local`
22. `compiler_async_enum_memory_ptr_pack | async_enum_memory.tetra:27:27 | `
    `lib.async_enum_memory.load_route_local`

## Post-A+B+C work packages

Each non-test `owns` path also reserves the same-directory `<stem>_test.go`. These are exclusive
new files. Shared hook edits listed later must be serialized through one integrator.

**P1 — Compiler frame proof.** Owns
`compiler/internal/semantics/async_native_admission_v3.go` and
`compiler/internal/plir/async_native_lifecycle_v3.go`. Produce per-function certificates from
checked source, conditional births/consumes, frame facts, release descriptors, CallABI, and one
terminal claimant. It depends on the v3 successors. Mutation tests must reject each missing fact.
It unlocks no program alone.
Status (Wave 12 P1): implemented as an unselected artifact; five roots certify and seventeen
return exact typed refusals. No admission hook changed.

**P2 — Native frame, claim, and code emission.** Owns
`compiler/internal/runtimeabi/async_frame_native_v3.go`,
`compiler/internal/actorsrt/async_frame_claim_v3.go`,
`compiler/internal/buildruntime/execkernel/async_frame_native_v3.go`, and
`compiler/internal/backend/x64core/async_frame_native_v3.go`. It also owns the execkernel stem's
`_linux_amd64_test.go`. Emit real suspend/resume/fail/cancel/destroy operations, reacquire the
Task pair, exclude readers, and release the frame last. It depends on A's owner/lease ABI.
Native stale, double-claim, race, and rollback tests pass; it unlocks no program alone.

**P3 — Protected continuations and final selection.** Owns
`compiler/internal/actorprogram/async_source_entry_v3.go`,
`compiler/internal/buildruntime/actors/async_source_leaf_v3.go`,
`compiler/compiler_async_authority_origin_v3.go`, and
`compiler/internal/linker/linkcore/async_authority_permit_v3.go`. Generate exact P61 rows and
entry/resume/cancel/destroy Code, replay bytes, patch exact targets, bind all edges, and consume
C's permit. It depends on completed A+B+C and P1+P2. Native execution unlocks candidate sets 1-5;
all other certificates keep `ASYNCV2001` and `ASYNCV1001`.

**P4 — Typed scalar and failure outcomes.** Owns
`compiler/internal/semantics/async_scalar_outcome_v4.go`,
`compiler/internal/runtimeabi/async_scalar_outcome_v4.go`, and
`compiler/internal/lower/async_scalar_outcome_v4.go`. Add optional, Box, generic scalar,
`try await`, and checked `source_failed` carriers. It depends on P3 and the typed-carrier
successor. Success, failure, cancel, and unobserved-outcome traces unlock candidate set 6.

**P5 — First owned `[]u8` result and retained borrow.** Owns
`compiler/internal/semantics/async_borrow_lease_v3.go`,
`compiler/internal/runtimeabi/async_slice_u8_carrier_v3.go`, and
`compiler/internal/lower/async_slice_u8_carrier_v3.go`. Use the existing 24-byte token carrier
and 136-byte reserve. Retain the input source through an exact native lease; join moves the token
without another birth. It depends on P3+P4. Ownership, throw, unobserved-result, and unwind traces
unlock set 7.

**P6 — Wider collection carriers.** Owns
`compiler/internal/semantics/async_collection_carrier_v4.go`,
`compiler/internal/runtimeabi/async_collection_carrier_v4.go`, and
`compiler/internal/lower/async_collection_carrier_v4.go`. Cover owned `[]i32`/`[]u16`, borrowed
`[]bool`, and optional, generic, struct, and enum wrappers. It depends on P4+P5 and the
typed-carrier successor. Exact token, discriminator, lease, and release traces unlock sets 8-9.

**P7 — String-view carriers.** Owns
`compiler/internal/semantics/async_string_view_lifetime_v4.go`,
`compiler/internal/runtimeabi/async_string_view_carrier_v4.go`, and
`compiler/internal/lower/async_string_view_carrier_v4.go`. Retain static or parent sources
without inventing ownership. Cover direct, optional, generic, Box, and throwing views, including
row 11's nested `try await`. It depends on P4 and the typed-carrier successor. Lease and unwind
traces unlock sets 10-11.

**P8 — Affine Task, actor, and group handles.** Owns
`compiler/internal/semantics/async_affine_handle_lifetime_v4.go`,
`compiler/internal/runtimeabi/async_affine_handle_carrier_v4.go`, and
`compiler/internal/lower/async_affine_handle_carrier_v4.go`. Preserve legacy `task.i32`, `actor`,
and `task.group` through optional, wrapper, generic, success, error, and cancel paths. Never
relabel them as the full-generation Task. It depends on P3+P4 and the typed-carrier successor.
Affine and terminal traces unlock sets 12-17.

**P9 — Raw-pointer suspension lease.** Owns
`compiler/internal/semantics/async_pointer_lease_v4.go`,
`compiler/internal/runtimeabi/async_pointer_lease_v4.go`, and
`compiler/internal/lower/async_pointer_lease_v4.go`. Replace capture with checked bounds,
provenance, generation, and a parent lease. Store no reusable `cap.mem`; reacquire the Task pair.
It depends on P3+P4 and the pointer successor. Stale, escaped, early-release, success, and failure
tests unlock sets 19-22.

**P10 — Mutable `inout` suspension.** Owns
`compiler/internal/semantics/async_inout_suspension_v4.go`,
`compiler/internal/runtimeabi/async_inout_lease_v4.go`, and
`compiler/internal/lower/async_inout_suspension_v4.go`. Prove exclusive access, commit writeback
once, and define cancel/failure behavior before parent release. It depends on P9 and the inout
successor. Its native tests unlock set 18.

**P11 — Admission and corpus gate.** Owns
`compiler/tests/memory/async_source_admission_v3_test.go` and
`compiler/tests/memory/async_source_admission_v3_linux_amd64_test.go`. It depends on each selected
carrier package and adds no shape. A set becomes admissible only after its certificate, native
evidence, expected output, refusals, and parity all pass.

## Serialized hooks and acceptance

One integrator must serialize minimal hooks in the current checker, release-dataflow, PLIR,
lowering, IR, linux-x64/x64core, P68 witness, runtime-selection, and linker-permit files. The
new files own the logic. A global guard deletion, ordinary-call await, or metadata-only permit
is not an integration. Trust registration and restamping stay with the trust owner.

For each unlock set, run compiled Tetra that enters the real provider for 1,000 and 2,000 cycles.
Use `testkit.NativeRSSCheckpointV10c`, own-PID evidence stops, and the 1,600,000 KiB cap. Exact
smaps RSS at 2,000 cycles must be at most 512 KiB above the 1,000-cycle result. Trace frame,
candidate, envelope, payload, result, scope, and runtime allocations: births equal releases,
moves are not births, and nothing is live at exit. Include failure, unobserved result,
cancellation before/after publication, resume/cancel races, stale handles, and double claims.

Run all six terminal groups and the consumed final-image permit. The 22 roots must match the
matrix observables. Row 3's derived sync-only control builds and exits 4 on the current CLI;
the unmodified row is still unproved. The candidate builds none of these roots, so they are new
admissions. Every other root that the candidate builds must retain identical build result,
exit, stdout, and stderr.

## Contract authority

The current v3 successors already authorize P1-P3's frame transaction, Task context, claims,
failure/cancellation cleanup, compiler facts, final-image join, and scalar Int shape. They also
authorize P5's exact owned `[]u8` carrier and the checked native-lease proof pattern. Fixing the
post-validator dispatch-count check and completing A/B/C needs no new contract when layouts,
roles, and digest edges stay unchanged.

Before P4, P6, P7, or P8, write
`docs/architecture/async_task_typed_carriers_successor_v4.md`. It must name both v3 successors
and freeze every optional, aggregate, generic, String-view, affine-handle, and typed-error
carrier. Before P9, write `docs/architecture/async_pointer_borrow_successor_v4.md`. Before P10,
write `docs/architecture/async_inout_suspension_successor_v4.md`. The last two are mandatory:
the current async successor explicitly leaves raw pointer/capability and `inout` suspension out.

Timers and I/O unlock none of the 22. Any later external-readiness producer needs a separate
successor for readiness ownership, completion edges, cancellation, and teardown. Any package
that needs a new continuation role, frame layout, registry layout, or digest edge must first
write the applicable dispatch, Kernel, or trust successor. Nothing here selects such a change.
