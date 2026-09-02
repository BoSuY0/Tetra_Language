# Tetra v1.0 Technical Decision Ledger

Status: `DECIDED`

Decision date: 2026-07-14

Decision authority: `user-delegated autonomous technical adjudication by
GPT-5.6 Sol Ultra`.

This ledger is the canonical technical replacement for roadmap approval gates.
Agent reviews named here are internal evidence, not human signatures. The only
human gates are `A7-RC`, `A7-FINAL`, credential or private-key access, a legal
signature and an irreversible external action explicitly named by a publish
task.

## Common precedence and change control

Conflicts are adjudicated in this order: memory safety and correctness;
security and fail-closed behavior; complete v1 semantics; single ownership of
threads, TLS, state and lifecycle; bounded resources; ABI compatibility;
machine-checkable verification; performance; maintainability; implementation
cost. A decision changes only through a successor record with new provenance,
compatibility boundary, migration, negative tests and two independent internal
reviews.

Historical reports, templates, generated projections, agent memos and draft
documents are inputs only. They never constitute approval or candidate
evidence. Current authority-output digests are owned by the terminal generation
manifest and its create-once acceptance receipt. `final-report.md` mirrors that
closure evidence and cannot replace either authority.

## TD-001 — Full-v1 scope and approval-gate authority

- Status: `DECIDED`.
- Decision authority: `user-delegated autonomous technical adjudication by
  GPT-5.6 Sol Ultra`.
- Problem: A0–A12 mixed product scope, technical choices, evidence checks and
  irreversible publication into one approval vocabulary.
- Current observed state: the user-owned scope record fixes full v1, while the
  old roadmap asks the user to decide Kernel, Memory, Actor, Surface, security,
  toolchain, evidence retention and signing architecture.
- Hard constraints: no mandatory v1 feature may be narrowed; technical work
  cannot wait on a user choice; external publication remains separately gated.
- Affected contracts: roadmap governance, all architecture contracts, release
  state, security review, RC/final publication and credential handling.
- Source digests: `docs/release/v1_0/v1_0_scope_decisions.md` =
  `7445e637c3531073ce2ac559096cbb803ca52cc1650b068b1d4dc9e4e32b25d7`;
  old roadmap =
  `3bcbaace766234b6e4b841f721c41c368e6d3555b8d454dc85fc26fb6fb90bb6`.
- Reviewers: `/root/p01_source_truth_r2` and `/root/p02_roadmap_dag`.

### Alternatives and weighted matrix

Weights are correctness 25, scope fidelity 25, autonomy 20, evidence 15,
external safety 10 and cost 5.

| Alternative | Correct | Scope | Autonomy | Evidence | External | Cost | Total |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Keep all user approval gates | 12 | 18 | 0 | 7 | 10 | 4 | 51 |
| Infer choices during each task | 8 | 14 | 12 | 3 | 6 | 5 | 48 |
| Versioned autonomous decisions | 25 | 25 | 20 | 15 | 10 | 4 | **99** |

### Selected design and invariants

`A0` is fixed full-v1 scope. `A1`, `A2`, `A3`, `A4`, `A5`, `A6`, `A8`,
`A9`, `A10`, `A11` and `A12` are this ledger's technical decisions. They are
consumed by implementation and are not approvals. Internal review requires
two independent agent IDs, finding dispositions and a machine verdict.

`A7-RC` is a human go/no-go immediately before external RC publication.
`A7-FINAL` is a human go/no-go immediately before final publication. Missing
credentials, private keys or legal signatures block only the task that needs
them. No earlier technical descendant is blocked.

### Closed A0-A12 disposition

| Gate | Canonical autonomous disposition |
| --- | --- |
| A0 | TD-001; full v1 scope is fixed and cannot be narrowed |
| A1 | TD-002 plus TD-003B; Kernel topology, ownership and lifecycle |
| A2 | TD-003 plus TD-003B; Memory API and worker-TLS lifecycle |
| A3 | TD-004 plus TD-003B; exact Kernel-to-memrt binding |
| A4 | TD-011; version and monotonic RC naming, separate from publication |
| A5 | TD-008, TD-008-TB and TD-008-CS; threat and security policy |
| A6 | TD-009; non-destructive content-addressed evidence retention |
| A7-RC | external human go/no-go immediately before RC publication only |
| A7-FINAL | external human go/no-go immediately before final publication only |
| A8 | TD-010/C/D/E plus TD-016; accepted pins, capsules and G3 authority |
| A9 | TD-005, TD-008C, TD-008 and TD-008-TB; Actor TLS and revocation |
| A10 | TD-005 plus TD-008C; Actor bounds, delivery and terminal proof |
| A11 | TD-007 plus TD-010C; Surface environment, limits and process boundary |
| A12 | TD-013, TD-013-P, TD-008-TB and TD-010D; signing and trust architecture |

The exhaustive external-action allowlist is `A7-RC`, `A7-FINAL`, access to
credentials/signing services/private keys, an actual legal signature and an
explicitly named irreversible external write. These gates block only their
publish task. A generic prose `A7` is not a gate; channel-generic ABI names such
as `A7RecordV1` must bind exactly RC or FINAL in their channel field.

- Ownership/lifecycle: architecture council records own technical decisions;
  the release operator owns the two publication tokens.
- ABI/data layout: no runtime layout is introduced by this governance record.
- Failure behavior: a missing technical record is a validator failure; it is
  never converted to an implementation-agent question.
- Concurrency/order: all decisions are immutable inputs to the task DAG.
- Limits: review artifacts are bounded structured Markdown/JSON; raw
  transcripts are excluded.
- Migration: replace every old A-reference with a TD consumer or one of the
  two publication tokens.
- Compatibility: historical signoff fields remain non-promotable evidence and
  cannot be interpreted as new human approval.
- Negative tests: technical gate awaiting a person; unsigned agent identity;
  template as approval; publish token consumed by an earlier task; reduced A0.
- Evidence gate: gate allowlist contains only the external actions above.
- Rejected alternatives: blanket approval creates circular blocking; ad hoc
  inference is non-reproducible and transfers decisions to implementers.
- Residual risk: a future product-scope change needs a separate product record;
  it cannot mutate A0 in place.

## TD-002 — Execution Kernel v1

- Status: `DECIDED`.
- Decision authority: `user-delegated autonomous technical adjudication by
  GPT-5.6 Sol Ultra`.
- Problem: Surface, Actor, blocking I/O and Memory need one bounded execution
  substrate without competing thread pools or TLS identities.
- Current observed state: Surface creates helpers, Actor owns a cooperative
  scheduler and r15, Memory owns `%fs`, and no repository-wide Kernel exists.
- Hard constraints: one thread owner, one physical-worker identity, memrt TLS,
  bounded queues, no user callback pointers and deterministic shutdown.
- Affected modules: compiler runtime ABI, native startup, memrt, Surface,
  Actor, filesystem/networking and release evidence.
- Source digests: `compiler/internal/islandkernel/kernel.go` =
  `ddf724d09e1d7664038862826c824fc967e3b6f4f97e406e5ab79aec1a238094`;
  `compiler/internal/actorsrt/actorsrt_core.go` =
  `09e155e55a1e3b1a0f1ac2f533538f7e1191138194faaf756addbb083338bf40`;
  external architecture-map =
  `7126732c4b4b6ba0103095c9c9a38a52e4943bb6c50dccc36deef33022cc8577`;
  draft consensus =
  `9459b7170654c7a8b332e2cdb2a9aa4f14b8c2b15f142c3366a020b233e14121`.
- Frozen contract source digest:
  `docs/architecture/execution_kernel_v1.md` =
  `430e93ad6b7ac0a928309795b42e0d47a184573d9f23d939643d3b7813d2f7fe`.
- Reviewers: `/root/p03_execution_kernel_r2`, `/root/p04_memory_tls_abi`,
  `/root/p07_surface_host_gpu_r2` and `/root/p06_actor_runtime_r2`.

### Alternatives and weighted matrix

Weights are correctness 30, single ownership 20, boundedness 15, evidence 15,
performance 10 and cost 10.

| Alternative | Correct | Owner | Bounds | Evidence | Perf | Cost | Total |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| One process-singleton Kernel | 30 | 20 | 15 | 15 | 9 | 6 | **95** |
| Independent subsystem pools | 10 | 2 | 7 | 5 | 8 | 8 | 40 |
| OS thread per logical task | 8 | 7 | 2 | 6 | 3 | 7 | 33 |

### Selected design and invariants

The exact design is `docs/architecture/execution_kernel_v1.md`. One
`RuntimeGlobalV1` owns `P` CPU workers, at most four blocking workers and one
reactor. `P` includes the existing main coordinator, is
affinity/cgroup/config bounded and never exceeds 64. Live threads attributable
to the runtime never exceed 69; newly created helpers never exceed 68.

CPU workers alone own `WorkerBindingV1`, `WorkerLocalV1` and Tetra dispatch.
They maintain `r15 == fs:32 == WorkerLocalV1*` while READY. Reactor and
blocking threads have zero `%fs/r15`, cannot call memrt or Tetra and exchange
only validated pinned native descriptors. Surface and Actor are domains on the
same CPU worker set; no second pool is legal.

The reactor is mandatory on Linux, owns epoll/eventfd/timerfd/signalfd and has
zero FS/r15. All enabled workers are created before READY and TSYNC seccomp then
denies new runtime threads. Surface Host is one digest-bound external process
with ordinary loader TLS and bounded SOCK_SEQPACKET/memfd capabilities; it is
never an in-process libc/Wayland/Vulkan bridge. The cross-domain round-robin
arbiter covers Actor, Surface and memrt maintenance and bounds a continuously
ready Actor to 24,576 total dispatch units and each of 14 ready Surface domains
to 42.

- ABI/layout: versioned static-entry Kernel provider; `WorkerBindingV1`,
  `WorkerLocalV1` and `KernelTicketSlotV1` are each 192 bytes aligned to 64.
  Ticket offset zero is one packed `atomic_u64 control`: kind bits 0..15,
  state bits 16..31 and nonzero nonwrapping generation bits 32..63. Activation
  states are `UNBOUND=0`, `DORMANT=1`, `RESERVING=2`, `PUBLISHED=3`,
  `CLAIMED=4`, `RETIRED=5`, `BINDING=6`, `UNBINDING=7`; every transition
  arbitrates the complete word. Bind/unbind winners exclusively initialize or
  clear owner fields and never expose partial descriptor storage. Arbitrary
  callback pointers and JIT entries reject.
- Failure: invalid layout/digest/state/order fails before publication; an
  invariant violation uses the stable fatal exit-70 path.
- Concurrency/memory ordering: release publication, acquire consumption,
  generation-tagged tickets and bounded global wake broadcast through the
  Kernel parking mask, with publication/recheck proof for every park race.
- Limits: tickets 8,192; blocking queue 256; reactor descriptors 32,768;
  fd capabilities 65,536; CPU stack 2 MiB; auxiliary stack 256 KiB.
- Provider boundary: the ten-symbol core provider digest is
  `e2d69892a1f9e6142e5de7ae5329fc8c36f8cdb312a0c26ca9a457efed97d6c2`.
  Native I/O is the separate ordered six-symbol companion with digest
  `651f2055478dd0bf365a886b299b4a914260eb64284daa7ecf7b73f363fc7008`;
  it exposes typed reactor/blocking prepare, submit and cancel only. The layout
  digest is
  `2ee089155ff6a42c4db42448b72a87c928b61f195d8ea9cf54e72570424ca55d`
  and the combined Kernel contract digest is
  `946eebd6e1033ebae63479ea8b55980f784e33b765bc9c73013ac2a5a885086b`.
  Blocking and reactor descriptor-contract digests are respectively
  `b1546d3042ac825adb88ff193266b70c756acc7f195f8f119993f2dc48c29c0d`
  and `f7f99118d5c3614121486da01a70424c2f22f655665e48e11982b0d960835c14`.
- Ownership/lifecycle: `RuntimeGlobalV1` owns every runtime-created thread,
  queue, worker identity and domain state. Bootstrap main, activate helpers,
  open domains, close admission, join auxiliary workers, drain and close
  domains, self-detach helpers, acquire-join helpers, execute the retained-main
  Actor terminal mapping transaction and only then detach retained-main memrt.
- Migration: PreparedRasterPlan first; Kernel at `P=1`; memrt binding; Surface;
  numerical Memory proof; Actor r15/safepoints; then `P>1`.
- Compatibility: pre-Kernel or r15-saving objects are stale and must rebuild.
- Negative tests: second pool/reactor, fifth blocking worker, lost wakeup,
  stale ticket/cancel/fd capability, callback pointer, inherited auxiliary TLS,
  dual Actor execution and shutdown with live descriptors; every runnable
  predicate source races the PARKING snapshot/recheck and every provider object
  is checked against the exact SysV register/stack/FS preimage.
- Evidence: generated layouts/provider digests, controlled model coverage at
  `P=1,2,4,64`, universal native P=1/P=2 and native P=64 only on the exact
  capability-qualified V1-042 runner; same-source report binding is mandatory.
- Rejected alternatives: they violate single ownership, bounded threads or
  machine-checkable lifecycle proof.
- Residual risk: hard cancellation of Linux uninterruptible I/O is not claimed;
  bounded admission and fail-stop shutdown are claimed.

## TD-003 — Memory language API and provider terminology

- Status: `DECIDED`.
- Decision authority: `user-delegated autonomous technical adjudication by
  GPT-5.6 Sol Ultra`.
- Problem: source destruction, raw adoption/free and the provider name were
  ambiguous; the roadmap incorrectly called the full provider twelve-symbol.
- Current observed state: the v1 prefix has six symbols, the v2 extension has
  twelve, and `V2FullProviderSymbols()` concatenates all eighteen.
- Hard constraints: safe deterministic drop, provenance-bearing raw ownership,
  no public bare-pointer free, exact provider digest and owner preservation on
  recoverable failure.
- Affected modules: frontend/semantics, `.t4i`, PLIR, TOBJ, linker, memrt,
  stdlib memory API and Memory evidence.
- Source digests: `docs/plans/2026-07-09-memory-closure-v2-design.md` =
  `acca06feae7c19f7db3cd0807cd06c6058e9e90cc0871456a7c8384b7c7bb3bf`;
  `compiler/internal/runtimeabi/runtimeabi.go` =
  `8a5f98ad19d73c58195a08fbfe9492da98a4c88cb8eb0451e67724c271b3eb61`;
  `docs/architecture/memory_language_api_v1.md` =
  `e55bef51a2dca982698cf45b44af969565c5e4983dc31b11af73cfdf67801b50`.
- Reviewers: `/root/p04_memory_tls_abi`, `/root/p05_compiler_semantics` and
  `/root/p05_compiler_semantics_r2` (`XR-P05-P04-P06`).

### Alternatives and weighted matrix

Weights are safety 35, semantics 20, ABI 15, evidence 15, migration 10 and
cost 5.

| Alternative | Safety | Semantics | ABI | Evidence | Migration | Cost | Total |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Bare `alloc/free(ptr)` | 5 | 8 | 9 | 4 | 9 | 5 | 40 |
| GC-only public lifetime | 22 | 7 | 8 | 7 | 2 | 2 | 48 |
| Drop plus opaque raw token | 35 | 20 | 15 | 15 | 8 | 3 | **96** |

### Selected design and invariants

The exact API is `docs/architecture/memory_language_api_v1.md`. Safe values use
derived deterministic drop. Raw operations require `unsafe` plus `cap.mem` and
opaque move-only `raw.Allocator` and `raw.Allocation`. `free_raw` returns the
same live owner only for a pre-commit authorization rejection; corruption,
double free and post-begin-drop failure are fatal.

The canonical terms are “six-symbol v1 prefix”, “twelve-symbol v2 extension”
and “ordered eighteen-symbol V2Full provider”. The full-provider digest is
`24d52ecd760e94621e439a682de9e2da3049cc95a141ebb55eca80cd04cb27eb`.
The successor changes seven v2 symbol contracts plus the telemetry wire: eight
contract surfaces without changing the 6+12 symbol cardinality or order.
`TD-003B-MEMRT-WORKER-TLS-CONTROL-V1` is the live successor for the worker-TLS
lifecycle and invalidates predecessor lifecycle/provider/object evidence.

`TD-003-O` in `docs/architecture/object_contract_digest_table_v1.md` is the
normative TOBJ v8 compatibility child. Its closed canonical schema digest is
`a76722836f12f71f8df1754fac58947bc20842d1e48ad38a2a86e9db59ecc1ef`.
It authenticates exact per-object runtime contracts in immutable RData;
structured-scope consumers use kind 26 and requirement bit 14 directly.

- ABI/layout: the runtime-issued `MemoryAllocationRecordV2` prefix is 24 bytes,
  while source-visible opaque `raw.Allocation` is the 40-byte
  `MemoryRawAllocationV1`. `raw.Allocator` is 24 bytes, `raw.Layout` is 16
  bytes and `raw.FreeResult` is 48 bytes. Hidden 48-byte result areas preserve
  the 24-byte runtime prefix, full domain and full allocator-authority handle
  on every return edge. The exact Memory physical ABI digest is
  `c5fbeb1c1a07338d48fb46aaad595de1d324888d4e193ab09eea8c5cc9994219`.
- Ownership/lifecycle: compiler derives release descriptors; memrt issues and
  validates allocation tokens; user code cannot fabricate or inspect them.
  A process-eager 4 MiB `MemrtAllocatorAuthorityV1[65536]` arena owns one
  64-byte authority slot per domain ordinal. Authority state and generation are
  one packed atomic word; issue precedes domain publication, close revokes only
  at zero live allocations and generation exhaustion retires the slot.
- Failure: invalid input to adoption returns a typed code; invalid live-token
  state during free is fatal and does not become an allocation oracle.
- Concurrency: begin/finish-drop and region transfer use versioned state and
  release/acquire publication; a value has one drop owner.
- Limits: v1 adoption accepts only memrt-v2 allocations, alignment at most 16,
  nonzero sizes and a live authorized domain.
- Migration: remove safe bare-pointer helpers, add stale-object diagnostics and
  rebuild all ABI consumers.
- Compatibility: the six-symbol prefix remains an exact ordered prefix; partial,
  reordered, duplicated or mixed providers reject.
- Negative tests: forged/zero/interior pointers, wrong capability/domain,
  owner loss on rejection, double drop, stale token and provider mutation.
- Evidence: semantic, physical ABI, linker, native execution and conservation
  reports on one source state.
- Rejected alternatives: bare pointers lack provenance; GC-only lifetime does
  not meet the explicit full-v1 ownership contract.
- Residual risk: external allocator adoption is not a v1 claim.

## TD-004 — Execution Kernel to memrt binding

- Status: `DECIDED`.
- Decision authority: `user-delegated autonomous technical adjudication by
  GPT-5.6 Sol Ultra`.
- Problem: Kernel workers need memrt without a second TLS base, duplicated
  worker identity or a provider-symbol collision.
- Current observed state: memrt owns `%fs`; current main attach passes a literal
  zero previous FS; Actor saves r15; reserved provider names fail closed.
- Hard constraints: preserve memrt layout/digest, capture actual prior FS,
  stable `WorkerLocal`, helper self-attach/detach and deterministic rollback.
- Affected modules: Kernel startup, memrt TLS, Actor context, linker provider
  selection, scheduler maintenance and shutdown.
- Source digests: `compiler/internal/runtimeabi/memory_runtime_v2.go` =
  `4d2633308b2c9e5b6e3b2019f7a5951750e7eb74a48b309a9b1a3286a63e9006`;
  `compiler/internal/buildruntime/memrt/linux_x64.go` =
  `468d0e5dd38e28ec826303edae35ad19b55467a466e5121eb64a4f7719a432fd`;
  `docs/architecture/execution_kernel_memrt_binding_v1.md` =
  `4c21c4eca584caa3eea47e0884526148a5cbdde02db295c164d4577c9390f64e`.
- Reviewers: `/root/p03_execution_kernel_r2`, `/root/p04_memory_tls_abi` and
  `/root/p05_compiler_semantics_r2`.

### Alternatives and weighted matrix

Weights are safety 35, one identity 20, compatibility 15, evidence 15,
performance 10 and cost 5.

| Alternative | Safety | Identity | Compat | Evidence | Perf | Cost | Total |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| One FS base plus WorkerLocal pointer | 35 | 20 | 15 | 15 | 9 | 3 | **97** |
| Second TLS base for Kernel | 8 | 2 | 7 | 4 | 7 | 3 | 31 |
| Actor/task-owned r15 switching | 10 | 3 | 9 | 5 | 8 | 4 | 39 |

### Selected design and invariants

The exact contract is
`docs/architecture/execution_kernel_memrt_binding_v1.md`. Main captures
`ARCH_GET_FS` before attach. CPU workers establish the one identity
`binding.worker_local_ptr == fs:32 == r15 == worker_local.self`. Actor frames never
save r15. Auxiliary threads never attach.

Bounded maintenance uses the separately selected
`__tetra_memrt_worker_maintenance_v1` companion, not the frozen base-provider
namespace. Its symbol digest is
`14f6952cb7b97a595d39ff02d2ad5bd7f227c06f8e2759ab39253a00483992c4`;
its provider digest is
`e2c826c8f844b5a116c717abd286511d1d6f11d1c0d80c6ebecb30be269b58b1`.

The domain-binding, typed-owner-directory, domain-owner and process-root
digests are respectively
`f4805dd985a09409e2332446a3a04f3fe2c77b6a63f0c15165c1ef7b1aa179be`,
`b284953b62534e7bb3c0562e84420b63ec8d6892bbba949eb3d80756a6cdfcb4`,
`7a133823d4b5b9ea22cfac420d4f542c26d4d663911a22b4164e3762387f801c`
and
`f5968ae3728f5b1956340fb8e6e818b91c4cdd5163db5a55377ed05f03c9005b`.
The typed-owner-bind symbol digest is
`bf5988ab53a5f9545978e7f99ab24f03fbe34cbb2662b22cc2543661789a1b95`.
The exact eighteen-symbol full-provider digest is
`24d52ecd760e94621e439a682de9e2da3049cc95a141ebb55eca80cd04cb27eb`.

- ABI/layout: existing memrt TLS offsets and 512-byte slot remain unchanged;
  TD-003B assigns bytes 56..63 to one memrt-owned full-word `atomic_u64` and
  Kernel treats the authenticated TLS base as opaque. Kernel binding/layout
  digests are checked before READY. Owner-live and remote counters live in the
  64-byte route records and process root; TLS bytes 64..127 remain allocator-
  shard storage and are never reinterpreted by Kernel.
- Ownership/lifecycle: Kernel owns `WorkerBindingV1`; memrt owns the sole FS
  base and allocator TLS; the bound CPU worker owns r15. Parent allocates the
  unpublished binding; child attaches and validates;
  only then does release publication make it schedulable. Detach is per thread.
- Failure: rollback revokes unpublished handles, restores prior FS, clears r15
  and exits the helper. Final ACTIVE-to-DETACHED uses the retained absolute
  base after FS restore; successful publication immediately forbids every slot
  access. A published identity mismatch is fatal.
- Concurrency: release READY, acquire dispatch, no foreign detach and bounded
  maintenance only at scheduler safe points. Nine owner lanes use allocation-
  embedded permanent-stub MPSC queues with nonblocking exchange/link; checked
  atomic root and per-owner counters conserve count/bytes across all lanes.
  Route acquire/release uses a full-word CAS loop over state, generation and
  publisher count; close succeeds only from `OPEN(g,0)`. Fetch-add/sub is
  forbidden and publisher count 64 is authenticated corruption.
- Limits: maintenance processes at most 64 items per call; unsupported flags,
  65 or more, and reentrant calls reject.
- Migration: remove Actor r15 storage; version provider/object identities; add
  main and helper native probes before `P>1`.
- Compatibility: the ordered six-symbol v1 prefix plus twelve-symbol v2
  extension is one exact eighteen-symbol full provider; the companion has its
  own namespace and digest.
- Allocator authority: the fixed 65,536-slot arena layout digest is
  `933c348f1b9065dac93e1ff7460f8cb2be371aff59b4a132c8d6c8dff3ecae24`.
  Its handle carries nonzero nonwrapping generation plus slot ordinal; the full
  domain handle, provider, ABI, issuer epoch and allocation-contract digest are
  checked before metadata access. `cap.mem=0x0000000000000c11` is permission,
  never provenance.
- Negative tests: literal-zero prior FS, foreign FS, TLS/r15 mismatch, inherited
  auxiliary TLS, Actor r15 restore, partial provider and shutdown fault points.
- Evidence: native capture of FS/r15/worker IDs across bootstrap, migration and
  shutdown plus linker negative fixtures.
- Rejected alternatives: second TLS and r15 switching create two identities;
  extending the frozen provider breaks its digest and selector contract.
- Teardown: the stored Memory root lifecycle is irreversibly `ACTIVE ->
  QUIESCING -> TEARDOWN_RETRY`; there is no stored Memory `SHUTDOWN` value.
  The exact generated coordinator calls private
  `__tetra_memrt_freeze_teardown_plan_v5` once after final trim. Memrt, not
  Kernel, authenticates its private root, builds and read-only seals the
  4,104-row full-identity `MemoryTeardownPlanV5`, and publishes a plan receipt.
  Live rows are every retained Island, mandatory allocator/root mappings and
  each pointer-present lazy arena; cache rows are forbidden. The exact manifest
  prefix, stage bitmap, cursor and unmap count satisfy a contiguous-prefix
  equation, so retry can neither skip nor duplicate a target. External proofs
  live in a separate page sealed before `FROZEN`; after the root unmap only the
  immutable external plan and mutable progress record remain usable. At final
  `SEALED`, the sole retained main seals and rehashes the control/manifest page
  read-only before any completion receipt. Successful unmaps never return
  ACTIVE. Detach rejects any owner-live allocation, byte, route publisher, pin,
  Actor, job or remote node; a detached route cannot accept a later foreign
  free.
- Residual risk: none is left as an architectural choice; fault-injected proof
  of every retry cursor and owner-live detach race is mandatory implementation
  evidence.

## TD-003B-MEMRT-WORKER-TLS-CONTROL-V1

- Status: `DECIDED`.
- Decision authority: `user-delegated autonomous technical adjudication by
  GPT-5.6 Sol Ultra`.
- Problem: the Kernel/memrt binding had no single authenticated lifecycle word,
  allowing state-only CAS, generation substitution and an FS-relative final
  detach after the prior FS base was restored.
- Current observed state: the 512-byte memrt TLS slot is frozen and bytes
  56..63 were reserved. P186 integrated the successor and P190 independently
  accepted the exact current bytes with residual architecture P0/P1 zero.
- Hard constraints: memrt is sole TLS owner; one generation-tagged identity;
  no second worker pool; no slot access after successful detach publication;
  preserve the six-symbol v1 prefix plus twelve-symbol v2 extension.
- Affected contracts: TD-002/003/004, Kernel startup/shutdown, memrt provider,
  compiler runtime ABI, Actor terminal teardown and native evidence.
- Source digests: P180 decision
  `2656f70f6393b7ae1cf4c902270e94d6d3c5b787e7ca706989f5897dcd6ad441`;
  P186 repair
  `d8f10b68a1dcfd55143c693ae8ed6b21f5125790e51518cda40ee635bc33500d`;
  P190 independent acceptance
  `4dd9bc1ae477b743f61372c75540131904b6ee3a1c923482cbe9b73aad2e6a20`.
- Independent reviewer agent IDs: `/root/p183_memory_postintegration` and
  `/root/p190-memory-after-repair`; integration author packets are evidence,
  not independent human approvals.

### Alternatives and weighted matrix

Weights are correctness 30, single ownership 20, safety 20, verification 15,
compatibility 10 and cost 5.

| Alternative | Correct | Owner | Safety | Verify | Compat | Cost | Total |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| State-only CAS plus separate generation | 8 | 10 | 5 | 5 | 8 | 5 | 41 |
| Kernel-owned shadow identity | 12 | 0 | 6 | 5 | 4 | 3 | 30 |
| Memrt-owned full-word generation CAS | 30 | 20 | 20 | 15 | 10 | 3 | **98** |

### Selected design and exact invariants

Bytes 56..63 of each 512-byte memrt TLS slot are one packed memrt-owned
`atomic_u64`. Bits 0..1 encode `EMPTY=0`, `PREPARED=1`, `ACTIVE=2` and
`DETACHED=3`; bits 2..31 are zero; bits 32..63 are generation ordinal plus one.
Generation is in 1..16,384, never zero, never reused and never substituted.
Every transition uses a strong CAS over the complete expected word with
`acq_rel` success and `acquire` failure ordering.

The final `ACTIVE -> DETACHED` transition occurs after restoring the prior FS
base and therefore CASes the retained absolute address
`retained_memrt_tls_base + 56`. Reading or writing restored `%fs:56` is
forbidden. Successful DETACHED publication immediately forbids every later
slot access by that thread. Only combined-runtime Kernel CPU workers attach;
Surface Host glibc threads, DRM broker, reactor and blocking workers never
attach, read, detach or interpret this word.

- Ownership/lifecycle: parent prepares an unpublished binding; child installs
  memrt FS, validates layout/digests and publishes ACTIVE; shutdown restores
  prior FS, performs the absolute final CAS and destroys retained identity.
- ABI/data layout: the slot remains 512 bytes and packed-word offset remains
  56. The canonical provider is the ordered eighteen-symbol full provider:
  six-symbol v1 prefix followed by twelve-symbol v2 extension.
- Failure behavior: wrong state, generation, reserved bit, base, digest or CAS
  expectation fails closed; a published mismatch is fatal runtime corruption.
- Concurrency/memory ordering: full-word strong CAS is the sole lifecycle
  arbiter; no fieldwise RMW, fetch-add, weak-CAS success or post-detach probe.
- Resource limits: at most 64 Kernel CPU workers and 16,384 nonreused binding
  generations; no fallback slot or shadow table.
- Migration: introduce runtime ABI control constants and schema, migrate main
  and helper attach/detach, reject stale objects, then enable `P>1`.
- Compatibility: slot size and 6+12 provider order remain exact; predecessor
  lifecycle/provider/object evidence is stale and must rebuild.
- Negative tests: state-only CAS, generation substitution, reserved-bit set,
  restored-FS-relative detach, post-DETACHED access, second TLS identity,
  Surface/Actor reading offset 56 and generation wrap.
- Evidence gates: runtime ABI unit tests, native FS/base captures, helper/main
  teardown fault points, exact provider-order fixtures and current-byte review.
- Rejected alternatives: split state/generation permits ABA; Kernel shadow TLS
  creates dual ownership; restored-FS CAS targets unrelated TLS.
- Residual risks: no open design choice remains. Native fault-injection evidence
  is a future implementation task and cannot be replaced by this decision.
- Change control: any state ordinal, bit range, ordering, offset, provider order
  or lifecycle owner change requires a versioned successor and invalidates all
  dependent runtime objects and evidence.

### TD-004-I — Island runtime ownership and Memory backing

- Decision ID: `TD-004-I`.
- Status: `DECIDED`.
- Decision authority: `user-delegated autonomous technical adjudication by
  GPT-5.6 Sol Ultra`.
- Problem: source-level affine Island lifetimes do not by themselves provide a
  stable runtime owner for backing mappings, reset scrubbing, debug retention,
  Memory-domain accounting or root teardown.
- Current observed state: the compiler already consumes the old Island on
  reset and rejects reset with a live derived slice, but the implemented native
  path returns a mapping base and has no generation-tagged owner registry.
- Hard constraints: preserve zero-capacity Islands, one affine source owner,
  no runtime borrow counter, no post-unmap access, exact Memory-domain charge,
  bounded debug retention and one TOBJ-authenticated backing provider.
- Affected modules/contracts: Island validation and lowering, native Island
  runtime, Memory owner directory and process root, Execution Kernel teardown,
  TOBJ v8 object contracts and release evidence.
- Source digests: `docs/architecture/island_runtime_v1.md` =
  `3582a281a790e37725d3831c73f0d8c00021c6476ed114761f12b30eb07a3d84`;
  `docs/architecture/execution_kernel_memrt_binding_v1.md` =
  `4c21c4eca584caa3eea47e0884526148a5cbdde02db295c164d4577c9390f64e`;
  `docs/architecture/object_contract_digest_table_v1.md` =
  `46fcb7f01b9344943f25b7a506ea86cc941cadc0ce4891780db8720fc144ee31`.
- Reviewers: `/root/memory_digest_cascade_review`,
  `/root/memory_r3_rebuttal` and `/root/ipc_trust_integration_audit`.

Weights are safety/correctness 35, source semantics 15, single ownership 15,
boundedness 15, machine evidence 10, compatibility 5 and cost 5.

| Alternative | Safety | Semantics | Owner | Bounds | Evidence | Compat | Cost | Total |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Generational owner registry plus backing provider | 35 | 15 | 15 | 15 | 10 | 4 | 3 | **97** |
| Raw mapping pointer plus source lifetime only | 8 | 13 | 3 | 6 | 3 | 5 | 5 | 43 |
| Runtime borrow counter in every derived view | 19 | 5 | 8 | 8 | 6 | 2 | 2 | 50 |

Selected design and exact invariants:

- ABI/data layout: 65,536 fixed 128-byte `IslandOwnerSlotV2` rows use a
  generation-tagged handle, affine capability epoch, exact Memory pair,
  capacity, backing bytes, mapped bytes and one atomic operation gate. The
  canonical layout digest is
  `c6a49e06c5525b13e3b0125718c6e7ea01ce771f1fdff81bba1ad1452bd0170b`.
- Ownership/lifecycle: creation publishes one ACTIVE row only after Memory
  domain, mapping and canary construction. Reset owns the sole pin, atomically
  closes admission, scrubs used bytes, increments the nonwrapping capability
  epoch and reopens the same row. Normal close unmaps before domain close;
  debug close scrubs, decommits, protects and retains the mapping until process
  teardown. No source or runtime path retains a second owner.
- Concurrency/memory ordering: gate bit 63 closes admission and bits 0..62 hold
  pins, capped at 65,535. Values 65,536 through `2^63-1` are corruption. A
  consuming owner promotes exact pin count one to closed-zero; open contention
  releases its one owned pin before fail-stop, while a closed or corrupt word
  is never decremented. Reset release-publication orders scrub and successor
  metadata before ACTIVE and open-zero.
- Resource limits: `domain_charge_bytes` equals source capacity, including
  zero. `backing_bytes` is capacity plus header; `mapped_bytes` is the checked
  4-KiB rounding. Debug retention satisfies
  `retained <= reserved <= cap` for both bytes and mapping count. The fixed
  caps are 4 GiB and 4,096 mappings; close transfers a live credit into the
  retained subset and final teardown releases both.
- Failure behavior: every recoverable create failure precedes ACTIVE and rolls
  back in reverse order. Reset/drop has no recoverable post-exclusive edge;
  identity, gate, scrub, syscall or accounting inconsistency emits the stable
  diagnostic and calls `exit_group(70)` without fabricating an owner.
- Compatibility: source spelling remains affine Island v2. Pointer-only,
  pre-owner-registry and stale provider objects fail TOBJ validation and must
  rebuild; there is no compatibility inference from a symbol name.
- Object closure: an Island consumer sets exactly `USES_MEMORY`,
  `OWNER_ISLAND` and `ISLAND_BACKING` and carries the exact 18-row closure from
  scalar/object roots through Memory owner rows and the four Island provider
  rows. Missing, extra, reordered or substituted rows reject before selection.
- Teardown: the private memrt freeze transaction owns the 160-byte mutable
  manifest and 525,376-byte `MemoryTeardownPlanV5`; Kernel cannot traverse the
  Memory root. The full-capacity 4,104-row plan contains every retained Island,
  the mandatory allocator/root mappings and each actually present lazy arena.
  It rejects cache rows after final trim, seals its 528,384-byte VMA read-only
  and authenticates all unused zero rows. Stages are dense 0..8; retries use a
  contiguous completed-prefix invariant and at most 17 productive batches.
  The separate receipt/freeze-set/external-plan evidence page is sealed before
  `FROZEN`; after root unmap no Memory-root field is accessed or rewritten.
- Migration: generate owner/layout/provider contracts; implement create/reset/
  close against them; add TOBJ closure; then enable debug-retention and root
  teardown evidence. Old objects never mix with the successor provider.
- Negative tests: zero/max/over-capacity create; epoch/generation substitution;
  delayed acquire around exclusive promotion; pin counts 65,535 and 65,536;
  reset scrub and stale view; close syscall failure; debug protection fault;
  retained/reserved conservation; missing/extra each of 18 provider rows;
  PlanV5 kind/stage substitution, duplicate/missing present mapping, wrong
  retained order, cached row, cursor skip/duplicate, root unmap fail/retry and
  proof that no terminal stage-8 success predates `munmap`.
- Evidence gates: canonical fence replay for every Island/provider/consumer
  block, exact capacity arithmetic, a finite gate interleaving model, TOBJ
  positive and mutation fixtures, raw syscall teardown trace and authority
  replay on one source state.
- Rejected alternatives: a raw pointer has no reusable-generation authority;
  a runtime borrow counter cannot observe all compiler-only derived lifetimes
  and introduces a second lifetime truth.
- Residual risk: debug retention deliberately consumes its fixed process cap;
  exhaustion rejects admission deterministically and is not reclaimed early.
- Change control: any Island, provider, Memory owner, object-table or teardown
  preimage byte invalidates TD-004-I, its dependent object rows and every
  release report until the complete cascade and negative suite are replayed.

## TD-005 — Actor runtime, TLS identity and delivery profile

- Status: `DECIDED`.
- Decision authority: `user-delegated autonomous technical adjudication by
  GPT-5.6 Sol Ultra`.
- Problem: the single-thread Actor proof cannot become M:N safely without
  replacing r15 ownership, mailboxes, identity, network admission and bounds.
- Current observed state: Actor frames save r15, mailbox/waiter paths are not
  M:N safe, native network ingress bypasses typed reservation and the compiler
  already freezes a two-slot `actor-ref-v2`.
- Hard constraints: at-most-one worker per Actor, bounded resources, one Kernel,
  authenticated remote identity, no exactly-once claim and owner-safe send.
- Affected modules: compiler Actor ABI, scheduler, mailbox, serialization,
  node agent, TLS, filesystem, Surface Host and release reports.
- Source digests: `compiler/internal/runtimeabi/runtimeabi.go` =
  `8a5f98ad19d73c58195a08fbfe9492da98a4c88cb8eb0451e67724c271b3eb61`;
  `docs/architecture/actor_runtime_v1.md` =
  `9299d077346270407d0666e9bc153680460cf1c586de4f3ba200fe2e1e6b29da`;
  `docs/architecture/actor_language_api_v1.md` =
  `e1b3b0eb60490371499889dbdc4ae5bd03b2b60f6d823a70c1b041dd5fb499cb`;
  `docs/architecture/actor_wire_v1.md` =
  `64813e0010efae705f70d64d29493417ca089fdbbf085ed622226e150bbea5b3`;
  `docs/architecture/actor_relations_supervision_v1.md` =
  `8c8a340297e17f4f5d2c860cab9e3159e5a8ab9ab9ffb65b7cd743882d1fa89c`;
  `docs/architecture/actor_distribution_v1.md` =
  `02b23183736eb573ba779dce311277d04561c68e12baecdbd21e6dbf028291bc`.
- Reviewers: `/root/p06_actor_runtime_r2`, `/root/p03_execution_kernel_r2`,
  `/root/p04_memory_tls_abi`, `/root/p05_compiler_semantics` and
  `/root/p15_feasibility`.

### Alternatives and weighted matrix

Weights are safety 30, v1 semantics 20, one owner 15, boundedness 15, evidence
10 and cost 10.

| Alternative | Safety | Semantics | Owner | Bounds | Evidence | Cost | Total |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Kernel M:N plus typed commit | 30 | 20 | 15 | 15 | 10 | 5 | **95** |
| Lock the existing scheduler | 10 | 12 | 4 | 8 | 5 | 7 | 46 |
| One OS thread per Actor | 8 | 12 | 5 | 1 | 5 | 6 | 37 |

### Selected design and invariants

The exact profile is `docs/architecture/actor_runtime_v1.md`. Its normative
children are `TD-005-C` in
`docs/architecture/actor_task_composite_layout_v1.md`,
`ADR-ACTOR-ENTRY-ABI-LINUX-X64-V1` in
`docs/architecture/actor_task_entry_abi_v1.md`, `TD-005-I` in
`docs/architecture/actor_runtime_integrated_v1.md`, `TD-005-L` in
`docs/architecture/actor_language_api_v1.md`, `TD-005-SS` in
`docs/architecture/actor_structured_scope_v1.md`, `TD-005-W` in
`docs/architecture/actor_wire_v1.md`, `TD-005-RS` in
`docs/architecture/actor_relations_supervision_v1.md`, `TD-005-SF` in
`docs/architecture/supervisor_factory_registry_v1.md` and `TD-005-D` in
`docs/architecture/actor_distribution_v1.md`; all are `DECIDED` under this
record and their digests are mandatory decision inputs. Actor execution
uses Kernel CPU workers and compare-exchange to enter
`RUNNING(worker_id)`. Context v2 never stores r15. Local send is
reserve credits, construct and fill an unpublished node, perform the non-failing
owner or copy commit, then release-publish and notify. Abort is allowed only
before owner commit. Remote send commits to an authenticated receiver before
ACK; failure-aware `SendResult<M>` returns the original owner when no receiver
commit occurred. A post-commit timeout is `delivery_indeterminate`. Delivery is
at-most-once per accepted message ID with retry/dedup; execution exactly-once is
not claimed.

User and system mailboxes use bounded sequence rings, not intrusive stub-node
queues. The complete lifecycle word atomically carries state, queued/pending
flags, running worker and a nonwrapping activation generation. Actors and Tasks
share one 4,096-record, 896-byte composite arena, generation space, scheduler
and ticket pool. Each 3,670,016-byte mapping record contains `ActorSlotV1` at
offset 0, `TaskJoinWaiterV1` at 512 and `ActorTaskOwnedRegionV1` at 640. There
is no Task slot, join sidecar mapping or typed-state ownership sidecar.
Immutable `slot_flags` plus the full u64 generation prevent ActorRef/Task
substitution. LOCAL 1,024-entry Chase-Lev deques and the one 4,096-entry GLOBAL
sequence ring hold the same unique activation-ticket namespace; there is no
aged queue or republished steal entry.
An active delivery-stream registry is limited to 64 streams per Actor, 1,024
per route and 65,536 process-wide, with 120-second zero-reference reclamation.

- ABI/layout: opaque two-slot `actor-ref-v2` holds route/slot plus a nonwrapping
  64-bit generation. Immutable route entries carry full node epoch and cluster
  identity. `ActorSlotV1`, context frame, mailbox ring/cell, lifecycle packing
  and ticket handle are bound by physical-ABI digest
  `d8ed2e8fdf9feae1e7256b628939c41beeba77517e43298519535f6d70e7cbf6`.
  Compiler objects carry `.note.tetra.actor.v1`; one-slot, name-only or stale
  layout objects reject before descriptor access.
  Network bytes use the fixed 256-byte big-endian header and contract digest
  `242d118390356ceb10e967e7b2f6484c682bf1c6710f538fc7f0a652cd934c57`
  from `docs/architecture/actor_wire_v1.md`; the legacy frame cannot negotiate.
  Source-visible typed Actor/Task entry, owner-return and timed-wait records use
  physical-ABI digest
  `497488c27fdeb01feb111c746b0d1b5bb4d196074e8049e6ee2a1c4926198a3c`;
  their closed source algebra uses digest
  `2b3d1cdd2bc75fe5234d5eacba9eeb1bd4322d8442341f9fa0c4eadbf6ac0053`;
  legacy untyped Actor and specialized Task objects cannot link as v1.
- Ownership/lifecycle: Kernel owns workers; Actor registry owns shared slots;
  a Task slot owns its payload and one bounded terminal result until exactly
  one consuming join claims it. Mailbox
  reservation owns a message until pre-commit abort or owner commit; exact ring
  position is reserved before the nonfailing commit, and consumer releases the
  physical cell before logical message/byte credits. Receiver owns after
  commit. Kernel owns the one ticket per Actor generation and every
  queue. Kernel descriptors own pinned buffers through CPU completion release.
- Identity: cluster identity is exactly a nonzero RFC 9562 UUIDv4 stored as 16
  network-order bytes and rendered only as canonical lowercase hyphenated SAN
  text. READY is registry-unpublished construction state; runnable work is
  always SCHEDULED+QUEUED with one generation ticket. ActorSlot offset 96 is the
  sole Actor scheduling waiter for mailbox or structured-scope predicates. Its
  closed kind and embedded full scope target prevent a mailbox/scope authority
  split; Task join arbitration remains in the Task completion word.
- Failure: stale/revoked identities reject before allocation; user mailboxes
  backpressure; terminal system events use a reserved bounded lane and fail
  stop rather than disappear.
- Concurrency: generation-tagged combined lifecycle state, per-cell sequence
  publication, full-word waiter CAS and predicate recheck prevent dual
  execution, address-reuse ABA and lost wakeups. A SCHEDULED+QUEUED Actor has
  exactly one reserved, published or claimed ticket. A CLAIMED consumer keeps
  its queue cell and credit while CAS-looping the complete lifecycle word;
  close redirects Actor work to cleanup and Task work to `TASK_FINALIZING`.
  Generation, kind or state substitution is fatal and cannot recycle the
  claim. Shutdown waits publishers and claimed consumers.
- Task join: all 4,096 Actor/Task composite records contain the stable embedded
  128-byte `TaskJoinWaiterV1`. Every unpublished row starts at generation one;
  first arm publishes generation two and zero is corruption. Wait state seven
  is `CLEARING`. One strong full-completion-word terminal-to-CLEARING CAS is the
  sole cleanup lease. The winner clears the exact target and bytes 8..127,
  then release-publishes IDLE last; a loser writes nothing. While CLEARING, only
  `EMPTY -> BUILDING -> RESULT_READY` may cause at most two compatible losses
  and at most three cleanup attempts. Result publication preserves CLEARING.
  PARKED/SNAPSHOTTING cleanup, post-IDLE writes, wrap and reuse are forbidden.
- Structured scope: 4,097 execution owners each own exactly 32 owner-major
  `TaskScopeRowV1` records. The 131,104 rows, owner records, Task membership and
  fixed completion indexes occupy one exact 46,153,728-byte mapping. Scope
  identity is a process-unique owner-major row ordinal plus full generation;
  no global scope free-list or cross-owner reassignment exists. Kernel owns one
  33,024-row `KernelScopeOperationBindingV1` mapping of 2,113,536 bytes and one
  548,864-byte singleton `KernelDeadlineServiceV1`; a deadline never consumes
  an ordinary TIMER row. ActorSlot has exactly one waiter with kinds
  NONE/MAILBOX/TASK_JOIN/TASK_SCOPE and one `ActorWaitTargetV1`; the embedded
  target-Task join component is resume payload, not a second waiter.
  Membership and affine result are independent monotone axes: the exact scope
  owner publishes `LIVE -> TERMINAL_PUBLISHING -> EVENT_READY`, independently
  publishes `RESULT_READY`, and writes lifecycle `CLOSED` last. A foreign
  terminal producer may only set `FINALIZE_PENDING` and enqueue the existing
  owner wake. The owner processes at most 64 events per turn and never permits
  slot reuse before event, result and Memory-domain obligations close.
  Scope lowering binds TOBJ v8 kind 26 and requirement bit 14 directly; an
  aggregate inferred Actor digest is forbidden. Retired scope allocation bits
  remain set, so shutdown proves that the allocation bitmap equals the
  row-derived retired mask rather than requiring a false all-zero bitmap.
- Limits: 4,096 live Actors plus Tasks in the shared table; 64 KiB stack plus
  guard; 8 MiB Actor state, Task payload and Task result; 256 messages/256 KiB
  per user mailbox; 64 KiB message payload. Process byte governors are STACK
  256 MiB, STATE_TASK_REGION 512 MiB, USER_MAILBOX 256 MiB, NETWORK_BROKER
  256 MiB, DEDUP 64 MiB, SYSTEM_LANE 16 MiB, BLOCKING_IO 256 MiB and
  REACTOR_PAYLOAD 64 MiB. Admission reserves parent before child and release
  returns child before parent. Inside STATE_TASK_REGION, all fixed Actor/Task,
  relation, structured-scope and embedded ownership components reserve exactly
  114,311,168 bytes before Actor publication; 422,559,744 bytes remain for
  dynamic state, Task payload and Task results.
- Terminal successor: `TD-008C-ACTOR-TERMINAL-PROOF-V1` reserves the exact
  sidecar control in scratch bytes 13,504..13,567, freezes retained-main as sole
  syscall owner, requires invalid-before-syscall receipts, receipt-before-charge-
  before-group ordering for all six mappings and makes V1-068T the separate
  terminal producer. Actor never reads or serializes memrt offset 56.
- Migration: ActorRef/schema first, state cleanup, one-worker parity, M:N,
  mailbox, supervision, wire, node agent, transport, app integration, campaign.
- Compatibility: source type stays opaque; one-slot, 16-bit wire identity and
  r15-saving objects are stale and rebuild.
- Negative tests: dual execution, poisoned r15, lost wakeup, mailbox ABA,
  fill-after-publication, ActorRef/Task substitution, double Task join,
  forbidden or over-limit `SendableV1`, OS-worker-blocking remote send, stale
  node epoch, replay, revoked certificate, unbounded retry and live-I/O shutdown;
  reject the P27 global 8,192-row pool, single terminal axis, generic SCOPE
  waiter, typed-state sidecar, ordinary TIMER deadline and foreign
  membership/result/lifecycle writer.
- Evidence: sixteen required Actor reports, same clean source state, provider
  and schema digests, incremental adversarial checkpoints and final aggregate.
- Rejected alternatives: locks preserve dual ownership; thread-per-Actor breaks
  the global bound and cannot share memrt worker identity safely.
- Residual risk: Linux uninterruptible I/O cannot be forcibly canceled; bounded
  admission and a deterministic quiescence-timeout fail-stop remain required.

## TD-008C-ACTOR-TERMINAL-PROOF-V1

- Status: `DECIDED`.
- Decision authority: `user-delegated autonomous technical adjudication by
  GPT-5.6 Sol Ultra`.
- Problem: predecessor Actor cleanup could publish IDLE before clearing, reuse
  generation zero, race compatible result publication and leave sidecar unmap,
  charge release and terminal evidence without one owner or exact order.
- Current observed state: P187 repaired the canonical Actor contracts and the
  source-integrated renderer; P196 independently accepted the repaired current
  bytes with Actor architecture/integration P0/P1 zero.
- Hard constraints: one cleanup lease; loser writes nothing; retained physical
  worker ID one main owns teardown; one syscall attempt per mapping; bounded
  resources; real evidence only; Actor never reads memrt offset 56.
- Affected contracts: TD-005/008, TaskJoin ABI, Actor scratch mapping, Kernel
  retained-main shutdown, report registry, tasks V1-068T/078/080/085.
- Source digests: P181 decision
  `6e5dbe903b8f28e69e8172ef47df6747f39464a508c04186c93f8d383be9e241`;
  P187 repair
  `bca4c28089439912ffcfa147006cb0858b0b83de7a802ae7dbb06737c28900f6`;
  P196 independent acceptance
  `3b0da3928a71333d07c6f23dc2d85a111123da2754be6d12c5641bfd01c6b09f`.
- Independent reviewer agent IDs: `/root/p184_actor_postintegration` and
  `/root/p196-actor-final-recheck`; P187 is the repair author, not a signer.

### Alternatives and weighted matrix

Weights are correctness 30, safety 20, single owner 15, boundedness 15,
verification 15 and cost 5.

| Alternative | Correct | Safety | Owner | Bound | Verify | Cost | Total |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Publish IDLE before clear | 5 | 4 | 7 | 8 | 4 | 5 | 33 |
| Mutex/sidecar retry owner | 18 | 12 | 8 | 6 | 9 | 3 | 56 |
| CLEARING lease plus retained-main transaction | 30 | 20 | 15 | 15 | 15 | 3 | **98** |

### Selected design and exact invariants

`TaskJoinWaiterV1` states are exactly `IDLE=0`, `ARMING=1`, `PARKED=2`,
`NOTIFIED=3`, `TIMED_OUT=4`, `CANCELED=5`, `SNAPSHOTTING=6` and
`CLEARING=7`. All 4,096 unpublished rows start at generation one and the first
arm uses generation two. Zero and wrap are corruption. A strong CAS over the
complete terminal word to CLEARING is the sole cleanup lease. The winner clears
the target and bytes 8..127, then release-publishes IDLE last; a loser writes
nothing. Compatible result publication may cause at most two losses and the
cleanup path makes at most three attempts.

Scratch bytes 13,504..13,567 are the exact 64-byte sidecar control; the
remaining 2,816 scratch bytes stay zero. The control binds state, base, exact
262,144-byte extent, mapping generation and layout digest. Its states are
`EMPTY=0`, `PREPARED=1`, `SYSCALL_INFLIGHT=2`, `UNMAPPED=3`,
`RECEIPT_FINALIZED=4`, `CHARGE_RELEASED=5`. The retained physical-ID-one main
owns all six mapping teardowns after helpers join and before main memrt detach.
Each mapping receives exactly one unmap syscall attempt. Receipt state is
invalid before the syscall; success alone publishes UNMAPPED; receipt
finalization precedes charge release, which precedes group publication. A
syscall error or crash is terminal and never retried.

- Ownership/lifecycle: Task completion owns terminal state; the CLEARING CAS
  winner owns waiter cleanup; retained main owns sidecar/syscall/receipt/charge
  sequence; V1-068T owns the evidence authority.
- ABI/data layout: waiter is 128 bytes; sidecar control is 64 bytes at the exact
  scratch range above. Six terminal mappings produce six receipts and six group
  rows; maximum live runtime receipts is five.
- Failure behavior: stale generation, cleanup loser write, post-IDLE write,
  second syscall, valid pre-syscall receipt, out-of-order charge/group or crash
  after syscall entry is fatal fail-closed evidence.
- Concurrency/memory ordering: full-word terminal-to-CLEARING CAS; release IDLE
  last; sidecar states use generation-authenticated full-word transitions and
  receipt/charge/group release-acquire ordering.
- Resource limits: inventory 37; census 1,074,614; unmap receipts six; groups
  six; maximum runtime receipts five; terminal payload 275,580,992 bytes.
- Migration: implement V1-068T ABI/runtime/schema/report closure, keep its real
  `0x15` DEVELOPMENT_NONPROMOTABLE mask, then consume it directly in V1-078,
  V1-080 and V1-085. First promotable real `0x1f` remains V1-078.
- Compatibility: old IDLE-first cleanup, generation-zero bootstrap, unbounded
  retry, fourteen-row registry and synthetic promotion mask are incompatible.
- Negative tests: cleanup loser writes, post-IDLE writes, generation wrap,
  dual syscall, success receipt before unmap, charge before receipt, group
  before charge, crash/error retry, Actor `%fs:56` read and synthetic `0x1f`.
- Evidence gates: exact six direct V1-068T locators, static kind 32 and D24
  joins for V1-078/080, three real `0x1f` outcomes for V1-085, exact fifteen-row
  registry and arithmetic equality.
- Rejected alternatives: IDLE-first permits reuse races; a mutex adds an
  unowned terminal authority; retry after ambiguous syscall can double-unmap.
- Residual risks: production terminal implementation and real campaign runs do
  not yet exist; their contracts are closed implementation work, not design.
- Change control: waiter state/layout, retry bound, sidecar state/order, mapping
  set, arithmetic, proof mask or report-row change requires a successor and
  invalidates all Actor terminal and release evidence.

### TD-005-WP — Remote privacy composite wire binding

- Decision ID: `TD-005-WP`.
- Status: `DECIDED`.
- Problem: TD-008-SP1 required an 80-byte `RemotePrivacyEnvelopeV1`, while the
  MESSAGE and SPAWN_PREPARE wire layouts did not assign it an offset, length,
  schema relationship or payload-digest preimage.
- Current observed state: the omission permitted compiler, broker and runtime
  implementations to produce mutually incompatible bytes or to validate
  privacy after application-visible allocation.
- Hard constraints: keep the fixed 256-byte wire header; authenticate privacy
  and encoded bytes in one digest; reject Credential; preserve one schema
  prefix; remain within the 65,536-byte payload cap; validate before mailbox,
  state or decoded-value ownership.
- Affected contracts: `security_privacy_v1.md`, `actor_wire_v1.md`,
  `actor_distribution_v1.md`, generated Sendable and remote-entry registries,
  compiler serializers, broker codecs and Actor evidence.
- Source digests: `security_privacy_v1.md` =
  `3ce71a57246be3d6167dca06dd2738d44be6512a8fa400244eb20aa20c105403`;
  `actor_wire_v1.md` =
  `7367b777f3124bfc80f81c9408046cbbbc2468e13da749259116742b015d5697`;
  `actor_distribution_v1.md` =
  `65d8d1602c4207a73a248eb8bbbf8e0cf8a97678f295133107c218bd4406f3e6`.
- Alternatives and weighted matrix: weights are correctness 25, security 20,
  v1 semantics 10, ownership 10, boundedness 10, compatibility 10, proof 10,
  performance 2, maintainability 2 and cost 1.

| Alternative | Cor | Sec | v1 | Own | Bnd | ABI | Proof | Perf | Mnt | Cost | Total |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Payload-prefixed fixed envelope | 25 | 20 | 10 | 10 | 10 | 10 | 10 | 2 | 2 | 1 | **100** |
| Extend the 256-byte header | 20 | 18 | 9 | 9 | 10 | 2 | 8 | 2 | 1 | 0 | 79 |
| Separate privacy control frame | 11 | 8 | 7 | 3 | 7 | 8 | 3 | 1 | 0 | 0 | 48 |

- Selected design: prepend the exact 80-byte envelope to the MESSAGE encoded
  value and place it after the fixed 320-byte SPAWN_PREPARE request header.
- Exact invariants: MESSAGE is envelope plus 1..65,456 value bytes;
  SPAWN_PREPARE is header plus envelope plus 0..65,136 state bytes. MESSAGE
  `schema_prefix` selects the encoded value. The outer payload digest covers
  every composite byte; the request state digest covers only encoded state.
- Ownership and lifecycle: the Kernel descriptor owns frame bytes through
  decoder acquire. The receiver validates envelope and policy intersection
  before reserving mailbox, Actor state or decoded ownership. Retry preserves
  byte-identical composite content.
- ABI/data layout: `RemotePrivacyEnvelopeV1` occupies MESSAGE bytes 0..79 and
  SPAWN_PREPARE bytes 320..399. Encoded content begins at 80 or 400. All fields
  are network order and every reserved byte is zero.
- Failure behavior: absent, shifted, duplicated, malformed or policy-denied
  envelopes reject before application mutation. There is no envelope lookup,
  fallback layout or compatibility decoder.
- Concurrency and memory ordering: descriptor release/acquire publishes the
  already authenticated complete frame. Privacy state is immutable input to
  the single mailbox/Actor owner commit and cannot be changed by the reactor.
- Resource limits: MESSAGE encoded bytes are at most 65,456; remote-spawn
  encoded and decoded-owned state are each at most 65,136; all existing parent
  byte governors still apply.
- Migration path: regenerate wire codecs, serializer maxima, remote-entry rows,
  broker/runtime consumers and all dependent evidence in causal order.
- Compatibility: the new wire digest is
  `242d118390356ceb10e967e7b2f6484c682bf1c6710f538fc7f0a652cd934c57`;
  any peer or object carrying the former digest is stale and cannot negotiate.
- Negative tests: every field and offset, value/state cap plus one, value-only
  digest, envelope-derived schema prefix, Credential, missing `actor.remote`,
  registry drift, retry mutation and pre-policy mailbox/decode allocation.
- Evidence gates: generated codec/layout tests, two-process MESSAGE and remote
  spawn vectors, resource conservation, privacy-policy traces and same-source
  sealed Actor aggregate.
- Rejected alternatives: header extension breaks fixed-header compatibility;
  a separate control frame introduces a lifecycle race and split authority.
- Residual risks: wire evidence and implementation do not yet exist; the
  roadmap defines their exact future producers and rejects promotion without
  them.
- Decision authority: `user-delegated autonomous technical adjudication by
  GPT-5.6 Sol Ultra`.
- Reviewers: `/root/text_protocol_adjudication` and
  `/root/renderer_text_task_audit`.

### TD-005-RS — Actor relations, supervision and registry

- Status: `DECIDED`.
- Decision authority: `user-delegated autonomous technical adjudication by
  GPT-5.6 Sol Ultra`.
- Problem: v1 needs links, local/remote monitors, node watches, supervision and
  names on M:N execution without duplicate authority, lost terminal events,
  generation substitution or unbounded cleanup.
- Current observed state: the repository has local single-thread relation
  wrappers but no symmetric-pair linearization, dual-endpoint monitor admission,
  exact flush race, stable supervisor child identity or generation-safe registry.
- Hard constraints: one owner for each control word and lifecycle, full ActorRef
  generation checks, precredited terminal delivery, bounded resources, no worker
  blocking, no typed authority in an event and deterministic fail-closed cleanup.
- Affected modules/contracts: ActorSlot cleanup, scheduler and system mailbox;
  compiler prelude/lowering; `lib/core/actors`; TD-005-L/D/W; V1-067 and V1-068.
- Source digests: `docs/architecture/actor_relations_supervision_v1.md` =
  `8c8a340297e17f4f5d2c860cab9e3159e5a8ab9ab9ffb65b7cd743882d1fa89c`.
  Its 15,395-byte canonical physical ABI digest is
  `cb5773ebe62eacb6c390ffc413a529f058c3a4ac5831651e2635e120aa5722ec`.
- Reviewers: `/root/p06_actor_runtime`,
  `/root/p04_memory_tls_abi`, `/root/p09_security_privacy`,
  `/root/p15_feasibility_critic`, `/root/cross_contract_finalizer_audit` and
  `/root/ledger_workflow_editor`.

Weights are correctness 30, memory safety 25, bounded failure 15, proof 10,
performance 10 and implementation cost 10.

| Alternative | Correct | Safety | Bounds | Proof | Perf | Cost | Total |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Tagged tables, dual admission, precredited events | 30 | 25 | 15 | 10 | 9 | 6 | **95** |
| Endpoint-local records with repair | 16 | 14 | 7 | 4 | 9 | 8 | 58 |
| One global relation mutex and heap | 26 | 22 | 9 | 8 | 2 | 8 | 75 |

- Selected design: one tagged `RelationHandleV1` selects LINK_PAIR, MONITOR or
  NODE_WATCH before table access. One unordered-pair claim owns a symmetric
  link. Local monitors acquire owner and subject admission; remote halves use
  the TD-005-D CREATE/ACK/CANCEL/QUERY bridge. The sequence-ring head is the
  sole terminal close and suppression owner.
- Exact invariants: a relation generation never wraps; every ACTIVE local
  terminal relation already owns event credit; ACTIVE or terminal-capable
  REMOTE_OWNER has nonzero token and both creation epochs; zero-token RESERVING
  never receives DOWN. Parent supervision owns one MONITOR per direct child,
  matches ActorRef, monitor handle and creation sequence, and never uses LINK.
- Ownership/lifecycle: Actor relation admission linearizes creators with
  cleanup. The application completion owner owns node-watch lists, remote lease
  roots and remote completion. Typed `MonitorRef` and `NodeWatchRef` are affine
  and consuming; `AnyMonitorRef` and `AnyNodeWatchRef` are equality-only event
  identities and cannot recreate cancellation authority.
- ABI/data layout: roots and relation records are 128-byte, 64-aligned records;
  event nodes are 64 bytes; handles encode slot, kind and nonzero generation.
  The fixed 64-MiB metadata arena uses 65,667,072 bytes and leaves 1,441,792
  zero bytes; the separate fixed system-event pool is 16 MiB.
- Failure behavior: ordinary stale, invalid, terminal and exhausted operations
  return closed typed outcomes before forbidden mutation. Corrupt control,
  credit, index, generation, list or resource arithmetic exits 70; no fatal path
  retries an externally visible operation.
- Concurrency/memory ordering: complete control words use full-word CAS.
  Reservation fields precede release ACTIVE; terminal fields precede release
  TERMINAL_READY; readers acquire before payload. Exact-handle index CAS and
  generation-tagged credits prevent ABA, duplicate close and lost wakeup.
- Resource limits: per Actor links 32, owned monitors 128, incoming monitors
  512, node watches 32 and system-lane cells 512. Process pools are 32,768 link
  pairs, 131,072 monitors, 32,768 node watches and 262,144 event credits.
  Supervision is 64 children, depth 32, 1,024 supervisors, five restarts per
  ten seconds, 60-second stable reset and five-second child shutdown.
- Migration: V1-067 installs tagged relations, admission, credit and event
  suppression atomically; V1-068 then installs compiler supervision grammar,
  fixed child runtime pages and the local registry. Partial activation is
  forbidden.
- Compatibility: raw relation integers, one-sided monitor indexes, untyped
  SystemMessage, source-constructible event identities and stale canonical
  digests reject before reservation. Stable names may exist only as generated
  wrappers over the closed source results.
- Negative tests: duplicate link creators; death versus unlink/demonitor;
  monitor admission at every cleanup boundary; zero-token remote DOWN; ACK/DOWN
  reordering; double consume and erased-ref authority; node DOWN/reconnect;
  pending remote-spawn cleanup; stale generations; supervisor incarnation race;
  queue, list, arena and restart limits plus one.
- Evidence gates: V1-067 emits relation-layout, admission-race, credit, ring,
  suppression and node-watch reports. V1-068 emits compiler, supervision,
  restart, registry and fail-stop reports. Every report binds this canonical
  digest, source tree, producer, validator, schema and parent ABI digests.
- Rejected alternatives: endpoint repair can split the winner; arbitrary ring
  deletion breaks sequence ownership; child links exceed the public link cap;
  child-owned parent monitoring duplicates hierarchy; a second remote table
  duplicates cancellation and suppression authority.
- Residual risks: adversarial cleanup may require bounded continuation turns;
  pair-table collision remains bounded to 65,536 probes. Evidence collection is
  future implementation work, not an open architecture choice.

### TD-005-D — Actor distribution and remote lifecycle

- Status: `DECIDED`.
- Decision authority: `user-delegated autonomous technical adjudication by
  GPT-5.6 Sol Ultra`.
- Problem: v1 requires authenticated membership, immutable routes, reconnect,
  ordered delivery, supervised remote spawn and remote monitoring without
  pretending that timeout proves non-commit or exactly-once execution.
- Current observed state: the broker is plaintext loopback TCP with trusted
  HELLO identity, goroutine-per-connection ownership, a 60-byte diagnostic wire
  frame and explicit production nonclaims.
- Hard constraints: signed authority only, immutable route indices, mTLS plus
  SAN/HELLO equality, commit-before-ACK, one owner per runtime/network object,
  nonwrapping identities and checked finite caps before mutation.
- Affected modules/contracts: `cli/internal/actornet`, Actor runtime and
  compiler lowering, TD-002, TD-005-L/RS/W, TD-008-SP1, membership/delivery/
  broker schemas and V1-071..V1-074.
- Source digests: `docs/architecture/actor_distribution_v1.md` =
  `02b23183736eb573ba779dce311277d04561c68e12baecdbd21e6dbf028291bc`.
  Its 44,452-byte canonical ABI digest is
  `dce0ea72b93ca1a58b165a5f0feea8e6ce4e492131b051e0b66c2e1f2acb5cac`.
  It consumes Actor Wire canonical digest
  `242d118390356ceb10e967e7b2f6484c682bf1c6710f538fc7f0a652cd934c57`
  and TD-005-RS canonical digest
  `cb5773ebe62eacb6c390ffc413a529f058c3a4ac5831651e2635e120aa5722ec`.
- Reviewers: `/root/p06_actor_runtime`,
  `/root/p03_execution_kernel`, `/root/p09_security_privacy`,
  `/root/p10_performance_ram`, `/root/p11_ci_evidence` and
  `/root/cross_contract_finalizer_audit`.

Weights are correctness 25, security 20, v1 semantics 15, one owner 10,
boundedness 10, ABI/migration 7, proof 6, performance 4, maintainability 2 and
cost 1.

| Alternative | Correct | Secure | v1 | Owner | Bound | ABI | Proof | Perf | Maint | Cost | Total |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Per-node authenticated agent | 25 | 20 | 15 | 10 | 10 | 7 | 6 | 3 | 2 | 0 | **98** |
| Trusted central relay | 16 | 10 | 12 | 7 | 9 | 5 | 3 | 4 | 1 | 1 | 68 |
| Embedded application mesh | 18 | 15 | 12 | 3 | 7 | 6 | 4 | 4 | 1 | 0 | 70 |
| Gossip membership | 13 | 9 | 13 | 5 | 5 | 4 | 2 | 3 | 1 | 0 | 55 |

- Selected design: one authenticated Node Agent/Broker per node owns signed
  membership, peer CONTROL/DATA sessions, retries and receipts. Applications
  own Actor mailboxes, relation halves and provisional state. Remote spawn uses
  PREPARE/CLAIM plus renewable lease; monitor uses CREATE then ACK, with no
  ghost prepare/commit phase.
- Exact invariants: route indices never rebind. ACK follows receiver owner
  commit; NACK proves no commit. Stream acceptance is ordered and at-most-once
  per accepted message ID; exactly-once execution is not claimed. Node lookup
  accepts every nonzero u32, including `0x80000000` and `0xffffffff`.
- Ownership/lifecycle: the broker owns encoded retry bytes, sessions, proxies
  and retained receipts; runtime completion owns local route mirrors, remote
  lease roots and MonitorRecord halves. Source state remains quarantined until
  CLAIM proof. ACTIVE monitor node loss produces one DOWN; zero-token RESERVING
  resolves `revoked_indeterminate` without DOWN.
- ABI/data layout: the wire is fixed 256-byte network order. Complete node and
  Actor generations, creation epochs, IDs, token digests and contract digests
  are authenticated. Application and broker handles are separate generation
  namespaces; no pointer crosses IPC.
- Failure behavior: malformed, wrong-role, stale or unauthenticated input closes
  the narrowest session before Actor allocation. Pre-CLAIM authenticated
  NOT_COMMITTED can return quarantined source; post-CLAIM uncertainty never can.
  Resource nonconservation, contradictory receipt or duplicate owner exits 70.
- Concurrency/memory ordering: one distribution owner writes membership,
  routes, sessions, streams, timers and counters. Bounded sequence rings carry
  immutable commands. Release publication and acquire validation precede all
  payload reads; generation-tagged recycle prevents ABA.
- Resource limits: 1,024 nodes; 131,071 remote routes; two peer sessions per
  node; 65,536 streams; 4,096 delivery rows; 524,288 dedup rows; 32,768 monitor
  proxies; 4,096 remote-spawn supervisors; 65,536-byte payload; 256-frame/
  eight-MiB peer queue; 256-MiB network parent; retry ten attempts/30 seconds;
  lease expiry ten seconds and retained ambiguity evidence 120 seconds.
- Migration: generate ABI and authority schemas; reject the 60-byte frame;
  build fixed tables with admission closed; add signed routes, role-separated
  mTLS, ordered delivery, remote entries, lease roots, monitor proxies, drain
  and readiness; then remove plaintext from every promotable artifact.
- Compatibility: legacy ActorRef, plaintext HELLO, dynamic entry name, FNV
  entry hash, mixed-version decoder, downgrade and production fallback reject.
  Unsupported OS/wasm distribution and cross-region consensus are nonclaims.
- Negative tests: authority rollback/revocation; route rebind; node IDs at u32
  boundaries; wrong session role; ACK/NACK commit contradiction; reorder/gap;
  spawn PREPARE/CLAIM loss and cleanup; monitor ACK/DOWN/CANCEL races; lease,
  dedup, queue, byte, worker and thread caps plus one; drain and rollback faults.
- Evidence gates: V1-071 proves membership/routes; V1-072 proves delivery,
  spawn, monitor, leases and owner outcomes; V1-073 proves security; V1-074
  proves broker limits, readiness, drain and rollback. Validators rebuild state
  machines and resource conservation from raw events, never producer verdicts.
- Rejected alternatives: a relay substitutes identity; an embedded mesh creates
  duplicate security and reconnect owners; gossip cannot deterministically
  resolve signed-view conflict; single request/response spawn can leave an
  unnameable committed child.
- Residual risks: partitions produce bounded local DOWN, not consensus truth;
  no exactly-once side effects, global stream order or automatic partition merge
  is claimed. Real keys and release publication remain external gates.

## TD-006 — Tooling, stdlib and target axes

- Status: `DECIDED`.
- Decision authority: `user-delegated autonomous technical adjudication by
  GPT-5.6 Sol Ultra`.
- Problem: one target status, inconsistent generated projections, incomplete
  LSP semantics, permissive Eco redirects and inferred stdlib counts allow
  unsupported claims.
- Current observed state: `StatusSupported` conflates emission, execution,
  runtime and UI; current LSP is full-text/byte-position; Eco allows a redirect
  boundary broader than its claim; self-host evidence remains negative.
- Hard constraints: preserve A0 target tiers, exact physical ABI, executable
  LSP claims, local Eco lifecycle, one stdlib identity registry and no self-host
  overclaim.
- Affected modules: target package, CLI, JSON/TOON, LSP, Eco, stdlib docs and
  generator, manifests, validators and packaging.
- Source digests: `compiler/target/target.go` =
  `6d23346da0a10730cfe03f3a3472a1542af843e6f2df68b79e892f3b984a8878`;
  `tools/cmd/validate-targets/main.go` =
  `4905ca0d87ec812917cafebd376044c47b6a741698f26b02dd5053e66e3d1efd`;
  `docs/generated/v1_0/targets.json` =
  `641d8d5a46e4abe2344a68b9c34979894c4049b696e9ca989e8d0e6d61090d25`.
- Reviewers: `/root/p08_cli_lsp_targets`, `/root/p05_compiler_semantics` and
  `/root/p13_docs_manifest_scope`.

### Alternatives and weighted matrix

Weights are semantic truth 30, A0 fidelity 25, migration 15, generator and
validator simplicity 15, extensibility 15.

| Alternative | Truth | A0 | Migration | Generator | Extend | Total |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Redefine one supported status | 15 | 15 | 12 | 12 | 8 | 62 |
| Composite tier per target | 18 | 19 | 10 | 9 | 7 | 63 |
| Orthogonal versioned axes | 30 | 25 | 12 | 14 | 15 | **96** |

### Selected design and invariants

The exact contract is `docs/architecture/tooling_and_targets_v1.md`.
`tetra.targets.v2` separates compiler, execution, runtime, UI and physical ABI.
Linux-x64 is the production native baseline; Windows/macOS and Linux x86/x32
are build-only compiler targets; WASI and Web are runners; Web UI and Linux UI
are production only with their own evidence.

JSON is canonical machine output. TOON must decode to the same typed value and
is not an LSP or Eco lock/manifest wire format. LSP v1 uses UTF-16 ranged,
ordered, versioned incremental edits and cancellation. Eco v1 is bounded local
lifecycle with at most three same-origin redirects. Child decision `TD-006-S1`
freezes `docs/contracts/stdlib/stdlib-classification.v1.json`: exactly 52
identities, comprising 32 stable_v1, 14 experimental and six internal. Its
classification-set digest is
`862e90d59d4b7ad8206df2848828aa7e97894f7e5ec0e5397a07341d16322314`;
there is no directory-derived or fallback classification. V1-089 resolves the
observed i18n shadow and orphan block fragments before V1-093 projects evidence.
Compiler self-hosting is a fixed v1 nonclaim.

- ABI/layout: logical, physical call, release, Memory and Actor digests remain
  separate; unsupported physical adapters reject before object emission.
- Ownership/lifecycle: one target-contract package generates all projections;
  LSP owns versioned documents; Eco stages and verifies before mutation.
- Failure: missing axes, redirect origin change, stale edit/object, duplicate
  stdlib identity and positive self-host claim fail closed.
- Concurrency: LSP cancellation is ordered against versioned document state;
  Eco does not mutate destination until verification completes.
- Limits: bounded LSP frame; three redirects; archive and output caps are
  versioned implementation constants and evidence fields.
- Migration: replace every `StatusSupported` consumer, then regenerate all
  projections and retain the old view only as non-promotable compatibility.
- Compatibility: packaged `tetra` and `t` are byte-identical; old target output
  cannot satisfy release evidence.
- Negative tests: environment promotion, JSON/TOON type drift, malformed LSP
  framing, stale edit, cross-origin redirect, traversal/symlink, duplicate
  identity and self-host overclaim.
- Evidence: same-source generated byte comparison plus target, LSP, Eco,
  stdlib, API-diff and packaging transcripts.
- Rejected alternatives: each collapses independent product axes and permits a
  build or discovered runner to masquerade as production support.
- Residual risk: unsupported runtime/UI targets remain explicit nonclaims and
  are not a reduction of the frozen A0 compiler tiers.

## TD-007 — Surface execution, Host/GPU limits and A11 evidence

- Status: `DECIDED`.
- Decision authority: `user-delegated autonomous technical adjudication by
  GPT-5.6 Sol Ultra`.
- Problem: W05 CPU state is mutable, Host/GPU bounds are incomplete and no
  current run binds a promotable rendering environment and tolerance profile.
- Current observed state: main lacks Surface2; the Surface worktree has
  candidate waves but retains shared mutable plan/scratch/cache state and
  incomplete Web Host teardown/resource proof.
- Hard constraints: canonical Tetra rasterization, disjoint write spans, one
  Kernel worker set, bounded scratch/Host/GPU resources and measured A11.
- Affected modules: Surface renderer/presenter, Execution Kernel, Linux Host,
  browser Host, Vulkan/WebGPU, navigation, performance and release evidence.
- Source digests: `docs/architecture/surface_execution_and_evidence_v1.md` =
  `8ce7f522d31951cb09d7152d31737f39a3e12bc6c2a13439974b86abcb59d4b7`;
  `docs/architecture/surface_display_list_v1.md` =
  `dd114867f59288155bb082070cfd97b0330adbe5ee0f3e44e836340fae53b16d`;
  `docs/architecture/surface_web_host_v1.md` =
  `9e1c98e00d51817dcc1d43240cdc9fa3d038f8625da3eb68d058cac13d20bbea`;
  `tools/internal/surfacerender/stream.go` =
  `0c889b1d58e21554f23de5800abd69b62bf5b2bd73278fc0a5d6f8744a536e8f`.
  Candidate worktree context is HEAD
  `383384adc0589d7535fc1e236620b72fdf87bc1b` and remains non-promotable while
  dirty.
- Reviewers: `/root/p07_surface_host_gpu_r2`, `/root/p07_surface_rebuttal`,
  `/root/p20_surface_current_audit`, `/root/p21_surface_repair_design`,
  `/root/p03_execution_kernel_r2` and `/root/p10_performance_ram`.

### Alternatives and weighted matrix

Weights are correctness 35, boundedness 15, evidence 15, performance 15,
compatibility 10 and cost 10.

| Alternative | Correct | Bounds | Evidence | Perf | Compat | Cost | Total |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Parallelize current mutable renderer | 8 | 5 | 5 | 12 | 8 | 8 | 46 |
| Host C becomes the renderer | 15 | 8 | 7 | 13 | 2 | 4 | 49 |
| Immutable PreparedRasterPlan | 35 | 15 | 15 | 14 | 10 | 5 | **94** |

### Selected design and invariants

`PreparedRasterPlanV1` is immutable and contains generation/hash, pass DAG,
nonoverlapping coordinator destination spans, guarded lane-private output
scratch, source/halo spans, clips, barriers, lifetimes, cache-read snapshot and
coordinator-only commits. Lane zero participates; helpers are `lanes-1`; each
generation has one mandatory join before copy, present, cancel or destruction.

The DisplayList bundle contract digest is
`5a8e87a89361fb5f80901c7608c90eeb29a6a63fb651b962ed37ff2d5fc1066c`.
The prepared-execution descriptor digest is
`1dafd871f97739123fa92eef7dbd9398cf199a0bdff7dd6c152e9f0fdb2e3f84`
and the Surface registry digest is
`dda5c842402885856fafb7686ed5e1de97860b65f4e5e841e52b126bd52f13da`.
Raster and GPU plans are
distinct target-neutral byte strings capped at 64 MiB and 8 MiB respectively.
Raster maximum-count fixed records occupy 43,008,896 bytes and leave
24,099,968 immutable bytes; GPU fixed records occupy 272,896 bytes and leave
8,115,712 immutable bytes. The plan binds Kernel topology generation,
`P_live`, lane count and the full privacy-descriptor digest.

Kernel-owned scheduler handoff and tickets marshal lane zero to physical
worker 1. Surface owns one bounded continuation record and one frame lease per
live batch, but no scheduler, queue, thread, stack or worker identity. Every
slice checks immutable required worker ID, recorded executing worker and
continuation epoch. Helper-origin submission, cancellation and `P=1` use the
same state machine. Post-READY worker loss or substitution is process-fatal
Kernel corruption; lane count never changes after plan construction.

Canonical pixels are produced in Tetra. Host C owns windows, transport and GPU
submission only. Aggregate raster scratch is 8,388,608 bytes at 1280x800 DPR1,
excluding two Host frame buffers; exhaustion rejects before Host acquire.
The single Host lifecycle is `ABSENT -> SPAWNING -> AUTHENTICATING -> READY ->
DRAINING -> DEAD` with no v1 edge out of DEAD. Collision-safe launch reserves
fd 3 for control, fd 4 for the sealed ticket and fd 5 for the sealed executable;
second launch, restart, ambient socket, extra environment or credential mismatch
rejects before Host admission.

- ABI/layout: generated plan, frame, lease, Host and GPU schemas carry version
  and digest; stale generation or lease rejects before write/present.
  Cache refs are 128 bytes and bind privacy. One offset-based immutable cache
  snapshot uses a 128-byte header, sorted 160-byte entries, nonwrapping slot
  generations, checked accounted bytes and a self-zero digest over metadata
  plus at most 16 MiB payload. Every lane sees identical pinned bytes.
- Ownership/lifecycle: Kernel owns workers; coordinator owns destination
  pointers, plan publication, exact copy, commit and present; each lane owns one
  guarded output-scratch span and receives no framebuffer pointer.
- Failure: overlap, out-of-scratch write, alias/exhaustion, stale lease, Host cap
  or device loss cancels before destination copy and preserves output/cache.
- Concurrency: one fused per-tile semantic predecessor closure executes in
  lane-private scratch; pass records are proof nodes, not global runtime
  barriers. Release plan publication, full-CAS lane claim, bounded slice,
  per-lane terminal publication and one acquire join permit no cross-lane
  transient edge or shared mutable clip/cache/counter state.
  Cancellation is transient intent: every submitted lane terminalizes once and
  the unique last lane reaches READY, so worker 1 always performs one join.
- Limits: exact opcode, pass, path, glyph, image, dimension/DPR, Host and GPU
  caps are in `docs/architecture/surface_execution_and_evidence_v1.md`. The
  process governor caps scratch at 32 MiB, cache at 64 MiB, active plus
  same-domain prepared Raster/GPU plan bytes at 144 MiB, Host mappings at
  256 MiB and GPU allocation at 256 MiB even though 14 logical Surface domain
  handles exist. One A11 run uses exactly one domain.
- A11 profile: 1280x800 DPR1, three warmups, exactly 30 valid Chromium traces,
  nearest-rank p95 sample 29, pinned compositor and isolated cgroup v2.
  Thresholds are cold 150 ms, warm 80 ms, input-present 20 ms, build/raster
  8 ms, whole-cgroup `memory.current` steady 768 MiB/peak 1 GiB,
  paired blank-browser incremental steady 40 MiB/peak 64 MiB and 30-minute RSS
  growth 2 MiB.
  Canonical CPU/GPU output requires zero differing bytes and channel delta.
  Static inputs, ordered Chrome argv, scene/action hashes, evidence fields and
  the exact 100,000,000 ns calibration reference are bound by
  `docs/contracts/surface/a11-environment-profile.v1.json`, self-zero digest
  `2895209ad9f8df564be1236bd3306a03c8f465ab944ac4c9bcd9c5ecd14a2309`.
- GPU boundary: only embedded, digest-bound integer compute kernels may upload,
  clear, dispatch, barrier, copy and read back bounded buffers. Arbitrary
  shaders, floating sampling, textures/samplers and DRAW are forbidden v1
  alternatives; Host validates/submits/readbacks but never decodes DisplayList.
- Web boundary: `TD-007-W` selects one browser main-realm owner, unshared
  bounded Wasm memory, checked ILP32 handoff, one MessageChannel token and
  immutable copied plan/frame/privacy bytes. Web never reuses native pointer,
  Kernel, memfd or fd 3/4/5 records and never decodes DisplayList.
- Native process boundary: TD-010C governs the inseparable Surface Host/DRM
  lane. Host uses only manifested glibc TLS; the static-PIE Rust no-std broker
  has no libc/TLS runtime. Neither process attaches memrt, interprets `%fs+56`
  or creates a second Kernel pool.
- Host failure boundary: frame hash/privacy authorization occurs while writable,
  before alias removal and seals. Overflow is terminal per window. Normal
  last-window teardown may create a fresh device generation; device loss is
  terminal and has no recreation edge.
- Comparison: Electron 42.1.0 uses 30 paired runs plus matched blank runs;
  memory ratios apply to paired-baseline incremental bytes and are at most 0.40
  steady, 0.40 peak and 0.50 idle CPU. Package ratio is a release-package
  evidence claim owned by V1-123, not an A11 renderer threshold.
- Migration: capture candidate inputs, build plan, Kernel/domain, workers,
  harden Host, revalidate base waves, run W08/W09/W10, then one W12 root.
- Compatibility: legacy `PresentRGBA` and sidecar reconstruction are not a
  promotable production path; Host remains transport-compatible only through
  explicit version adapters outside the candidate path.
- Negative tests: base-1/end/far/adjacent scratch writes with unchanged
  destination/cache, reordered/overlapping spans, plan/cache count overflow,
  mutation, present/cancel race, fifth window, 65th event/resource, GPU loss/
  OOM and profile drift.
- Evidence: bind source, runner image/hardware/kernel/toolchain, cgroup, GPU,
  compositor, browser, Electron, Orca, fonts/assets/locale, trace and every
  producer/validator/schema/threshold digest.
- Rejected alternatives: shared mutable state has data races; a C renderer
  creates a second semantics and ownership authority.
- Residual risk: no current host run satisfies A11; future collection is an
  implementation task, not an architecture blocker.

## TD-007-T — Surface Text Editing v1

- Status: `DECIDED`.
- Decision authority: `user-delegated autonomous technical adjudication by
  GPT-5.6 Sol Ultra`.
- Problem: the current flat byte-caret text path has no app-grade Unicode,
  bounded history, atomic IME, exact text ABI, editable accessibility,
  deterministic layout/raster, process governor or release evidence contract.
- Current observed state: `TextBuffer` and compatibility `TextBox` are
  caller-owned flat UTF-8; accessibility is metadata; no production text
  shaper, Wayland text-input-v3 transaction or verified EditContext bridge
  exists. Weston 13 cannot produce text-input-v3 evidence.
- Hard constraints: Tetra is the sole text/selection/composition/history/layout
  authority; no native or hidden browser editor, system font, runtime
  HarfBuzz/FreeType/ICU/Pango, second scheduler, second cache or unbounded
  resource; every Host input is copied and authenticated; failure is bounded
  and fail closed.
- Affected modules/contracts: `lib/core/surface`, `lib/core/widgets`, compiler
  Surface ABI/lowering, native Wayland Host, wasm32 Web Host, TD-001, TD-007,
  TD-007-DL/W, TD-008-SP1, V1-076A..E and TE-V1-001..024.
- Source digests: `docs/architecture/surface_text_editing_v1.md` =
  `ddbbd42ed4fa31f0cfb80d48778a2d4bd89f011aeba9f36a75ba8b2254cd4322`.
  Its canonical TextProfileV1 preimage is 76,356 bytes, SHA-256
  `af1dee4d0b99cf130012f7ae6240731d305d3ae4a11fcef6ad3ee341e5661958`.
  The source API descriptor is
  `3902d4a27ebfbe403431cc385c5dca1104358e47b5e903b88334b9213d3bdcda`;
  the source ABI descriptor is
  `b412ff1066c0281d72b1ecee3c593d3139cfc1d784f8ce107c9327f180429a34`.
- Reviewers: `/root/surface_text_decision_audit`,
  `/root/surface_text_red_team`, `/root/text_protocol_adjudication` and
  `/root/opentype_source_pin`. Their initial snapshot verdict was REJECTED;
  the integrated revision resolves the recorded findings and is subject to
  the fresh final swarm gate.

Alternatives and weighted matrix use correctness 35, security/single
authority 25, boundedness 15, machine evidence 10, compatibility 10 and
implementation cost 5.

| Alternative | Correct | Secure | Bounded | Evidence | Compat | Cost | Total |
|---|---:|---:|---:|---:|---:|---:|---:|
| Tetra B+ rope plus copied protocols and coordinator layout | 35 | 25 | 15 | 10 | 9 | 3 | **97** |
| Tetra piece table plus Kernel layout successor | 31 | 20 | 12 | 8 | 3 | 2 | 76 |
| Native/hidden browser editor as authority | 18 | 0 | 5 | 4 | 6 | 5 | 38 |

- Selected design and invariants: one domain coordinator owns a 4-KiB-leaf B+
  rope, grapheme-pair positions, bounded undo/redo, private IME overlay,
  synchronous
  private `TextLayoutInputV1`/`TextLayoutResultV1`, Tetra OpenType shaping and
  A8 raster, one TD-007 glyph cache, immutable semantic snapshots and a single
  release-published `TextPublishedGenerationV1` root.
- Exact invariants: Unicode 17.0 and DejaVuSans 2.37 bytes are pinned; the
  14-page OpenType 1.9.1 source bundle and closed DejaVu lookup closure are
  digest-bound; selection/caret is always an exact UTF-8 byte plus grapheme
  pair; nine layout sections are tight-packed with zero slack; source text
  never enters DisplayList or Host.
- Ownership/lifecycle: coordinator builds all authoritative bytes privately,
  reserves exact semantic credits, publishes one aggregate handle and closes
  reader admission before reclaim. Four identity-bound reader slots replace a
  class bit mask; EVIDENCE is digest-only. Shutdown is admission, platform
  revocation, terminal transfers, private layout discard, queue drain, reader
  release, scrub, bridge close, CLOSED/RETIRED.
- ABI/data layout: ABI version one is the canonical preimage in TD-007-T.
  `TextStatusV1` is an independent closed enum with unique ordinals OK=0 through
  BUSY=14; it has no `ExecStatusV1` aliasing or duplicate numeric values.
  Wayland uses one
  `TextWaylandDoneBatchV1`; Web uses single-flight request/reply and complete
  canonical restore; clipboard total is at most 1 MiB.
- Failure behavior: every fallible operation precedes aggregate publication.
  Unsupported script/font rejects only that update and restores the platform
  mirror; authenticated impossible state is CORRUPT. Platform delivery failure
  after commit closes only that bridge and never deletes committed text.
- Concurrency/memory ordering: no text Kernel entry, thread, helper, worker
  TLS, ticket or completion queue exists. Release publication exposes one
  immutable aggregate; readers acquire one slot and release it; reclaim first
  closes admission and acquire-observes all releases.
- Source/physical width bridge: public generations use signed i64 `Int` in
  `1..0x7fffffffffffffff`, then zero-extend to physical u64. Zero or negative
  input is INVALID; high-bit physical success is ABI corruption; increment past
  the public maximum returns PROCESS_LIMIT and retires after loans release. No
  i32 truncation or public `u64` type is invented.
- Resource limits: 100,663,296 bytes per text domain and 134,217,728 bytes per
  process use checked dual CAS reservation. Clipboard payload is 1,048,320
  bytes; one transfer/editor, four/window and 16/process. A11y queue is 64,
  in-flight actions 16 and deadline 100 ms. Layout result is at most 16 MiB;
  the declared major-cap vector occupies 16,254,144 bytes.
- Platform profile: Linux IME uses `A11-TEXT-SWAY19-v1`, Sway 1.9 plus
  wlroots 0.17.1 and a real input-method-v2 process. Wayland serial mismatch
  still applies editor changes but does not advance acknowledged protocol
  state, then resynchronizes after a matching done. Web pins Chromium
  148.0.7778.97 sources and binary; one EditContext is multiplexed over one
  focused editor per canvas.
- Accessibility: Linux uses exact AT-SPI action/reply transport. Web requires
  an exact Chrome AX tree/action preflight for value, selection, caret, bounds
  and edit actions; absence returns UNSUPPORTED before editor allocation.
  Role/value-only evidence and hidden DOM fallback are rejected.
- Migration: V1-076A freezes inputs/ABI; B implements document/publication;
  C implements coordinator layout/raster; D implements authenticated IME and
  clipboard; E implements accessibility and aggregates real Linux/Web
  evidence. Legacy flat text imports once by copy only at an exact grapheme
  boundary; no dual write exists.
- Compatibility: old byte-caret or caller-mutated flat buffers cannot claim
  V1-076. Unsupported scripts/fonts/platforms fail explicitly. ABI/profile or
  semantic change requires a successor decision and transitive invalidation.
- Negative tests: serial mismatch/replay/wrap, hidden-cursor mixed sentinel,
  Web speculative chain/stale reply, reader ABA/late claim, partial aggregate,
  clipboard terminal races, domain/process cap plus one, shutdown cut points,
  deque versus quadratic recurrence, scratch accounting, independent status
  ordinals, intrinsic spoofing, generation-width boundaries, malformed OpenType
  structures, legacy kern execution, AX role-only substitution, privacy
  downgrade and forbidden library/font access.
- Evidence gates: TE-V1-001..006 belong to A; 013/018 to B; 007..009/014 to
  C; 010..012/017 to D; 015/016/019..024 to E. Exact schema, producer,
  validator, argv, inputs, output and invalidation keys are machine authority;
  a historical report or synthetic real-platform substitute cannot promote.
- Rejected alternatives: piece tables retain sensitive source/deleted stores;
  a new Kernel entry changes the frozen Surface registry; a text executor
  creates a second scheduler; a native/hidden editor creates split authority;
  platform layout or runtime text libraries break reproducibility.
- Residual risks: exact real Linux IME and Chrome AX evidence is collected by
  future implementation tasks. Capability absence fails the affected task and
  never reopens architecture or delegates a choice to the user.

## TD-008 — Security, threat, privacy and Actor/Host trust profile

- Status: `DECIDED`.
- Decision authority: `user-delegated autonomous technical adjudication by
  GPT-5.6 Sol Ultra`.
- Problem: plaintext Actor transport, unauthenticated IPC, boolean privacy
  taint and weak release presence checks do not satisfy full-v1 security.
- Current observed state: broker identity is self-asserted; frames omit strong
  authenticated incarnation; Surface length/path validation is unsafe; policy
  denial can be confused with a normal zero/default result.
- Hard constraints: authenticated bounded transport/IPC, fail-closed privacy,
  independent trust domains, no invented private key or legal approval.
- Affected modules: Actor wire/broker/node agent, Surface Host, compiler privacy
  and unsafe analysis, release workflow, installer and security evidence.
- Physical contract: `docs/architecture/security_privacy_v1.md`, child decision
  `TD-008-SP1`; its exact source digest is recorded by the authority manifest.
- Source digests: `cli/internal/actornet/broker.go` =
  `038d41d6f93afa9a3452865996bfdcc5bcb33efafa8a53100ae9db92ab8edeec`;
  `docs/architecture/security_privacy_v1.md` =
  `aad873cafc2c8cfc77587a047b18bdaff909b3d20424422c040764931c89236c`;
  `.workflow/tetra-v1-roadmap-ultra-rearchitecture/results/` +
  `P09-security-privacy.md` =
  `638c6badf77a919082a738cf37296170420f88c50ff7a7842ff4dd6eb7bcd440`.
- Reviewers: `/root/p09_security_privacy`, `/root/p06_actor_runtime_r2`,
  `/root/p11_ci_evidence` and `/root/p12_supply_chain`.

### Alternatives and weighted matrix

Weights are fail-closed security 30, correctness 20, revocation 15, repository
fit 15, operability 10 and cost 10.

| Alternative | Security | Correct | Revoke | Fit | Operate | Cost | Total |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| TOFU plus checksum channel | 8 | 9 | 3 | 13 | 10 | 10 | 53 |
| Offline static keys everywhere | 22 | 17 | 10 | 11 | 7 | 6 | 73 |
| Split mTLS/OIDC/installer roots | 30 | 20 | 15 | 14 | 8 | 5 | **92** |

### Selected design and invariants

`TD-008-SP1` is the implementation-complete child contract. It freezes the
48-byte local IPC header, authenticated seqpacket transcript, 192-byte sealed
launcher ticket, 128-byte privacy descriptor, purpose and sink registries,
80-byte remote privacy envelope, 256-byte token record, atomic consume/revoke
ordering, exact limits and stable failure codes. The summary below cannot
override that physical contract.

Actor transport is TLS 1.3 mTLS with one exact URI SAN of the form
`spiffe://tetra/cluster/<canonical-lowercase-uuidv4>/node/<node-u32>`, with no
plaintext fallback, 0-RTT or identity mismatch. Root/intermediate/leaf use
Ed25519 only; CA pathLen is 1/0, maximum lifetime is ten years/30 days and
leaves are non-CA, clientAuth plus serverAuth, at most 24 hours with a
five-minute clock skew.

Revocation is canonical RFC 8785 JSON with a detached Ed25519 signature,
strictly increasing `u64` version, 1 MiB/10,000-entry limits and 24-hour
validity. Expired last-good revocation closes sessions and readiness. A newly
revoked connection closes immediately and emits one `NODE_DOWN` per epoch.

Surface uses inherited connected Unix `SOCK_SEQPACKET`; node agent uses an
exact-UID 0700 directory and 0600 socket, `SO_PEERCRED`, launcher PID registry
and one-shot HMAC challenge with a five-second sealed-memfd secret. Paths are
`lstat` validated and never blindly removed. Checked header/size/deadline
validation occurs before allocation.

Privacy uses the lattice `Public < Internal < Sensitive < Secret < Credential`,
maximum join, allowed-purpose intersection and provenance union. It propagates
through control flow, containers, callbacks, globals and Actor state. An
unresolved dispatch becomes Credential with no allowed purpose. Declassification
uses a one-shot opaque 128-bit token bound to subject/class/purpose/sink/process
epoch with at most five-minute TTL; denial is typed before side effects.

- ABI/layout: Actor wire carries full identity and strong schema digest; local
  IPC has a fixed 48-byte big-endian header and checked lengths.
- Ownership/lifecycle: cluster CA, revocation key, launcher secret, policy key,
  GitHub OIDC identity and installer root are independent trust domains.
- Failure: malformed, stale, revoked, wrong-purpose, replayed or oversized input
  rejects before allocation or side effect; there is no downgrade/fallback.
- Concurrency: revocation parses/verifies off-path, then atomically swaps only a
  newer valid snapshot; equal version requires byte-identical content.
- Limits: Actor frame 66,048 with payload 65,536; nesting 32/items 4,096; IPC
  control 64 KiB, text 1 MiB, RGBA 64 MiB, Surface aggregate 128 MiB; node-agent
  sessions 256/backlog 64; deadlines 5/1/5/30 seconds.
- Migration: define schemas/roots, fix preallocation validation, authenticated
  local IPC, privacy semantics, mTLS/revocation, then security campaign.
- Compatibility: plaintext, 0-RTT, self-asserted identity and zero/default
  policy denial are incompatible and fail with explicit diagnostics.
- Negative tests: wrong CA/SAN/node, replay/expiry/revocation/slowloris,
  revocation rollback/equal-version mutation, wrong IPC peer/path/token/size,
  implicit/callback/container privacy flows and secret logging.
- Evidence: machine security reports plus independent swarm finding records;
  neither is a human signature. Only the applicable A7-RC or A7-FINAL token
  can authorize its corresponding external publication.
- Actor terminal relation: TD-008C owns TaskJoin cleanup, retained-main sidecar
  teardown and terminal-proof evidence. It consumes this record's trust and
  privacy boundaries without changing or substituting their keys.
- Rejected alternatives: TOFU joins trust and delivery channels; one static-key
  domain creates large blast radius and operationally weak revocation.
- Residual risks: root/kernel compromise, protected-environment compromise,
  traffic analysis and native decoder defects remain documented nonclaims.

## TD-008-TB — Trust bootstrap, credential custody and public conformance

- Status: `DECIDED`.
- Decision authority: `user-delegated autonomous technical adjudication by
  GPT-5.6 Sol Ultra`.
- Problem: Actor mTLS and privacy roots had no non-TOFU initial verifier,
  rollback floor, provisioning transaction, node-key custody ABI or
  independently replayable public conformance vector.
- Current observed state: no production trust-bootstrap implementation exists;
  the architecture and its four nonsecret fixture inputs do exist. Missing
  runtime evidence remains a future task, while root, ABI and ownership choices
  are closed now.
- Hard constraints: pairwise trust-domain separation; fail closed before
  readiness; no seed/private key in repository, reports, Go heap or ordinary
  allocator memory; exact Linux-x64 custody; bounded offline replay; no
  mandatory hardware-token prerequisite.
- Affected modules/contracts: `internal/trustbootstrap`, the privileged
  provisioner, `compiler/internal/actorbroker`, V1-101T, V1-073, V1-074,
  V1-102, Actor membership/revocation, privacy-root publication and release
  evidence.
- Physical contract: `docs/architecture/trust_bootstrap_v1.md`.
- Source digests: `docs/architecture/trust_bootstrap_v1.md` =
  `0df41139bc9d71e98dbfb70000b017e65a4d824da9d95a4f360dc7f43b366b4b`;
  P154 =
  `75e11e4069bc83faef84add3d19e1cc701a2d5a12496315ea132e17953f00c14`;
  P148 =
  `3dd9ad8f8cd9da5b343f6ec42a30a6b5b527a897cd378a0531306169b042a275`;
  public projection schema =
  `b82b976d36a8753ec2bb25867df062f75e711ca04f771f4edcfc0fd6aed38003`;
  vector =
  `bc9891b73157da48ad8418fed727dd1fb415aac31f74ad9b57b9f8adb9095982`;
  context schema =
  `aa4e8517540c792455fbd6162a85d9a6122727297b2e4e31454226bab2dd4f43`;
  context =
  `97104c07d92cec60317801b04abc48fb3b1b358ba90befc1a3cfd0944eb973f6`.
- Reviewers: `/root/p148_trust_boundary_crossreview`,
  `/root/p09_security_privacy` and `/root/p06_actor_runtime`. Agent IDs are
  technical review identities, never human signatures.

### Alternatives and weighted matrix

Weights are correctness 30, security 25, root separation 15, rollback 10,
portability 10, machine proof 5 and migration 5.

| Alternative | Correct | Secure | Separate | Rollback | Portable | Proof | Migrate | Total |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Ordinary PEM/environment roots | 12 | 5 | 6 | 2 | 10 | 2 | 5 | 42 |
| Roots and leaf key compiled into binaries | 18 | 10 | 6 | 4 | 8 | 4 | 2 | 52 |
| Mandatory TPM/HSM/PKCS#11 | 30 | 25 | 15 | 10 | 2 | 4 | 1 | 87 |
| Dual bootstrap, locked signer, typed public fixture | 30 | 25 | 15 | 10 | 10 | 5 | 3 | **98** |

### Selected design and invariants

Select a dual-signed, epoch-chained offline bootstrap with a root-owned
two-slot rollback floor and descriptor-relative atomic provisioning. Cluster,
TLS root/intermediate, membership, revocation, node leaf, privacy, launcher,
release, Sigstore and installer keys are pairwise non-substitutable.

V1-101T owns only public bootstrap/state/provisioning and the nonsecret fixture
oracle. V1-073 alone adopts one sealed `T4TLSC01` memfd in the Rust broker,
constructs the locked AWS-LC signer and owns TLS CertificateVerify. V1-074 is
the sole runtime aggregate; V1-102 is an independent quality consumer.

The public `T4TLSP01` vector and its separately typed context are immutable
architecture inputs. A bounded loader rejects BOM, CR, duplicate/unknown keys,
validates the closed schemas, RFC-8785 canonicalizes and requires exact JCS
lengths and digests. The strict product parser accepts only resulting JCS
projection bytes. The context never enters either projection or secret parser.
Fixture validity is frozen at Unix second `1767268800`. Public JCS integers
stop at `9007199254740991`; the binary credential ABI remains u64.

- ABI/data layout: exact dual-signature envelopes, 256-byte trust locator,
  4,096-byte two-slot state, at-most-8,544-byte `T4TLSC01` with 320-byte
  header, distinct `T4TLSP01` JCS and exact 130-byte TLS 1.3 server
  CertificateVerify message.
- Ownership/lifecycle: the provisioner owns persistent replacement; one Rust
  process adopts one affine fd before READY; one opaque signer owns locked
  pages until drain and verified zeroization. Rotation replaces the process;
  no hot private-key swap exists.
- Failure behavior: rollback, ambiguity, path/key/type/digest substitution,
  custody failure or close-order uncertainty preserves no false readiness and
  exposes no secret detail.
- Concurrency/memory ordering: inactive public state is completely built and
  synced before release publication; readers acquire-copy immutable public
  values. Eight fixed signer lanes use generation-bound single ownership.
- Resource limits: bootstrap JCS 16,384 bytes; privacy JCS 4,096; state 4,096;
  credential bundle 8,544; public vector 16,384; exact eight signer lanes.
- Migration: privileged epoch-one provisioning precedes a fresh process. Root
  or leaf change uses successor provisioning plus drain/replacement, never
  permissive fallback.
- Compatibility: exact schema, layout, key domain, path, profile and digest
  equality. TOFU, PEM fallback, shared keys and unrecognized fields are
  incompatible.
- Negative tests: root/key equality, rollback/torn slot, symlink/mount escape,
  malformed DER/layout/seals, seed in a public type, context-as-projection,
  readable JSON passed directly to the strict parser, JCS `2^53`, direct
  transcript-hash signing, wrong CertificateVerify parameters, replay and
  post-close use.
- Evidence gates: retained-public replay, strict X.509 path validation, exact
  vector/context digest join, 130-byte Ed25519 PoP, power-loss cut points,
  secret-sink scan, live V1-073 mTLS proof and distinct public/private/aggregate
  receipts. Fixture replay never substitutes for a production handshake.
- Rejected alternatives: ordinary files enable TOFU/path substitution;
  compiled secrets bind identity compromise to artifact compromise; mandatory
  hardware custody violates generic Linux v1 portability.
- Residual risks: privileged filesystem rollback, live host/kernel compromise
  and crash-time secret persistence outside owned pages are explicit nonclaims.
- Change control: any field, retained byte, key domain, ABI, schema, fixture,
  validator, toolchain, custody or signer change requires a versioned successor
  and transitive invalidation of trust, Actor, security and release evidence.

## TD-008-CS — Terminal control-seal capture and seccomp lineage

- Status: `DECIDED`.
- Decision authority: `user-delegated autonomous technical adjudication by
  GPT-5.6 Sol Ultra`.
- Problem: control-seal evidence must obtain two independent byte-identical
  stopped-process views without ptrace, process-VM, writable target memory, a
  second scheduler, long-lived pre-workload authority or a self-authored
  promotion verdict.
- Current observed state: historical CSE v1/v2 used Yama/ptracer or
  process-VM authority; P95 improved this to delegated procfs descriptions but
  still placed sensitive capability before terminal readiness and retained a
  userspace dumpability action. The selected trace-isolation kernel clamps
  dumpability, revokes old-mm access and releases sensitive authority only
  after authenticated terminal evidence.
- Hard constraints: one Kernel lifecycle owner; no ptrace/process-VM/
  `pidfd_getfd`; no target write authority; terminal `SEALED/NONE/1` plus
  page rehash before capability creation; exactly two 11-`pread64` passes;
  immutable raw evidence before a separate validator; no fallback.
- Affected modules/contracts: Execution Kernel, Kernel↔memrt binding, Linux
  trace isolation and control-flow profile, seccomp compiler v2, RTM, object
  digest table, release evidence, security/privacy, C3/L2/S3/X3/Y2/V3 schemas
  and roadmap owners V1-041P, V1-041S and V1-042S.
- Source digests: `.workflow/tetra-v1-roadmap-ultra-rearchitecture/decisions/`
  `ADR-CONTROL-SEAL-EVIDENCE-V1.md` =
  `9646430c61d92ef9b583d30706811c30e11fe6ad5cec8e94419585732f22e713`;
  `docs/architecture/execution_kernel_v1.md` =
  `430e93ad6b7ac0a928309795b42e0d47a184573d9f23d939643d3b7813d2f7fe`;
  `docs/architecture/execution_kernel_memrt_binding_v1.md` =
  `4c21c4eca584caa3eea47e0884526148a5cbdde02db295c164d4577c9390f64e`;
  `docs/architecture/seccomp_policy_compiler_v2.md` =
  `2c580e098500f9125e6df54b14071ab122b4a1307628a2bae34230fec4a5f5a7`.
- Reviewers: `/root/p118_allocator_trace_cross_rebuttal`,
  `/root/p124_broker_surface_adjudication`,
  `/root/p136_bootstrap_crossreview` and
  `/root/p123_trace_bundle_verifier`. These are AI review identities, not
  human signatures or publication approvals.

### Alternatives and weighted matrix

Weights are correctness 24, fail-closed security 19, full-v1 semantics 12,
single ownership 10, boundedness 9, ABI/migration 7, machine proof 8,
performance 5, maintainability 4 and implementation cost 2. Each alternative
is scored zero through ten; 1,000 is the maximum.

| Alternative | Correct | Secure | v1 | Owner | Bounds | ABI | Proof | Perf | Maint | Cost | Total |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Terminal-Ready direct procfs delegation | 10 | 10 | 10 | 10 | 10 | 9 | 10 | 9 | 9 | 6 | **976** |
| Immediate-post-trace direct delegation | 9 | 7 | 10 | 9 | 8 | 9 | 8 | 9 | 8 | 7 | 849 |
| Controller relay of proc descriptions | 8 | 5 | 10 | 5 | 8 | 9 | 7 | 8 | 7 | 8 | 732 |
| Worker `pidfd_getfd` or pathname reopen | 6 | 4 | 8 | 4 | 8 | 5 | 7 | 7 | 6 | 7 | 592 |
| New kernel-only fd-move primitive | 8 | 8 | 9 | 6 | 8 | 3 | 8 | 7 | 4 | 1 | 722 |

### Selected design and invariants

The exact physical decision is
`.workflow/tetra-v1-roadmap-ultra-rearchitecture/decisions/`
`ADR-CONTROL-SEAL-EVIDENCE-V1.md`. A candidate and one capture worker exec
with only authenticated fd3 image/bootstrap channels. The candidate performs
the workload with zero proc, result or transfer authority. Only after terminal
`SEALED/NONE/1`, exact R--/NX page rehash, one zero-rights 512-byte
`CaptureReadyV1` and one 128-byte acceptance may the controller create the
bounded evidence objects and a fresh private candidate↔worker seqpacket pair.

The terminal exchange is exact:

```text
transfer seven ordered read-only descriptions
-> candidate closes fd200..206 and proves seven EBADF results
-> CandidateProcSourceCloseV1
-> worker CaptureFdAdoptionAckV2
-> candidate closes fd196
-> worker observes EOF and closes fd199
-> WorkerProcReadyV1
-> WorkerProcReady/WSTOPPED join in either arrival order
-> CaptureWorkerStartV3 activation
```

Candidate fd199 must be `EBADF` before PREPARE and immediately before its
private sink move. Candidate fd3 closes immediately after COMMIT; the worker
closes its distinct fd3 before the first proc read. The controller activates
only after authenticated source close, ACKv2, peer EOF, channel close, receipt
seal, WorkerProcReady and WSTOPPED. No arrival-order requirement exists between
WorkerProcReady and WSTOPPED; both are mandatory join inputs.

The candidate sends exactly one `SCM_RIGHTS` cmsg and the receiver accepts one
kernel-validated ucred. Static callsite/CFG evidence separately proves the
sender does not construct `SCM_CREDENTIALS`; `SO_PEERCRED` is creation
provenance only. After proc open, `dup*`, `F_DUPFD*`, `pidfd_getfd`, io_uring fd
registration, reopen and a second rights transfer are absent by exact seccomp
and callsite closure.

- Ownership/lifecycle: pinned kernel owns isolation/dumpability/fmode30/
  old-mm33; controller alone owns wait, deadlines, continue, kill, join and
  reap; candidate alone opens self procfs; worker alone captures and seals;
  independent validator alone emits V3.
- ABI/data layout: exact C3/L2/S3/X3/Y2/V3 family; 512-byte Ready, 128-byte
  acceptance, 2,048-byte bootstrap envelope, nine descriptor rows, 128-byte
  candidate control-close proof, 512-byte transfer, 256-byte source-close,
  128-byte ACKv2, 256-byte WorkerProcReady and 512-byte WorkerStart. The final
  raw bundle has 14 objects and exactly 3,510,272 bytes.
- Failure behavior: any identity, credential, order, fd, seal, byte, deadline,
  read, schema or equality mismatch kills/reaps the complete attempt, closes
  resources in the frozen reverse phase order and emits no current L2/Y2/V3.
  Retry requires fresh identities, objects, channels and receipts.
- Concurrency/memory ordering: Ready acceptance happens-before sensitive
  object creation; both PREPARE ACKs happen-before either COMMIT; source-close
  happens-before ACKv2; ACKv2 happens-before candidate channel close; EOF and
  worker channel close happen-before WorkerProcReady; WSTOPPED and
  WorkerProcReady both acquire-before activation; Y2 seal/readback
  happens-before the separate V3 validator.
- Resource limits: one controller, one candidate and one worker; nine
  capability rows; one direct socketpair; seven transferred descriptions;
  two passes of eleven unique `pread64` callsites; 536,576 bytes per pass and
  1,073,152 total; one 65,536-byte scratch; one terminal page per child; 32
  seccomp v2 objects with only C5_R2/C6_W2/C7_R2 selected; distinct frozen
  memrt deadline and checked-add 30-second capture deadline.
- Migration: retain v1/v2 evidence as historical diagnostics, implement the
  v2 compiler directly, produce final C5/C6/C7 policies, implement all six
  successor schemas atomically, regenerate goldens and invalidate all RTM,
  security, package, hardware and release descendants.
- Compatibility: one exact ABI family only. There is no field adapter,
  restamping, mixed predecessor family or schema translation.
- Negative tests: early object/capability; occupied fd199; reordered or extra
  right; user-created credential; ACK before source-close; activation before
  EOF/WorkerProcReady/WSTOPPED; one alias path; wrong seccomp leaf/RIP/tuple;
  short/EINTR/retry read; missing old-mm revocation; mutable bundle; producer
  verdict; any predecessor-family substitution.
- Evidence gates: literal-byte independent oracles, closed schema validators,
  exhaustive equality and negative mutations, exact final-policy receipt and
  separate sealed V3 production. Technical PASS grants neither A7-RC nor
  A7-FINAL publication.
- Rejected alternatives: early delegation widens authority over arbitrary
  workload time; relay gives the lifecycle owner target-memory authority;
  reopen/pidfd adds substitution paths; a custom kernel fd-move still cannot
  prove absence of aliases created before the move and unnecessarily expands
  the kernel TCB. Mature `SCM_RIGHTS` plus exact alias closure is stronger and
  independently replayable.
- Residual risks: the claim depends on the pinned kernel's fmode30 and old-mm33
  behavior and on uncompromised worker/kernel/root. Same-kernel probes gate the
  former; failure makes the platform unsupported and never enables a fallback.

Any change to readiness, capability topology, fd roles, credential authority,
deadline, seccomp program, read geometry, schema, producer or verifier requires
a versioned successor and transitive invalidation of C3/L2/S3/X3/Y2/V3 and all
release descendants.

## TD-009 — Evidence protocol, archive and invalidation

- Status: `DECIDED`.
- Decision authority: `user-delegated autonomous technical adjudication by
  GPT-5.6 Sol Ultra`.
- Problem: current hashes can bless copied reports, dirty state is tolerated,
  short SHAs match, flat reports mutate after validation and tags can publish.
- Current observed state: release-state tests permit dirt; Surface/Actor reports
  lack universal clean provenance; `same_commit_required` is metadata; tag push
  has privileged publication behavior.
- Hard constraints: full source identity, clean isolated checkout, append-only
  retention, transitive invalidation, unprivileged proof and sealed subjects.
- Affected modules: every producer/validator/aggregate, CI, package workflows,
  RC/final collection, archive and external publication.
- Source digests: `scripts/release/v1_0/gate.sh` =
  `3e66733c0bb4dd8d1736c2ff63d8cdb2223add828b2a9616f6e6b44d47d5059a`;
  `tools/cmd/validate-release-state/main.go` =
  `7894dadf1d77d1de1ed40dd393e4b8d94393f364ff9d7f6d76876183769f9547`;
  `.workflow/tetra-v1-roadmap-ultra-rearchitecture/results/` +
  `P11-ci-release-evidence.md` =
  `fc529fd531829f1676c57d014a96d86cded04c57613f961b75deaddad3fb85c1`;
  `docs/architecture/release_evidence_v1.md` =
  `f6983072451a89c413132f11fc36c917790b50dd5c13c1b9e44e33e5250d8402`.
- Reviewers: `/root/p11_ci_evidence`, `/root/p09_security_privacy` and
  `/root/p12_supply_chain`.

### Alternatives and weighted matrix

Weights are correctness 30, security 20, machine proof 20, invalidation 15,
maintenance 10 and cost 5.

| Alternative | Correct | Secure | Proof | Invalidate | Maintain | Cost | Total |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Mutable flat report plus hash | 12 | 8 | 12 | 3 | 7 | 5 | 47 |
| Bespoke schema per gate | 18 | 12 | 13 | 7 | 4 | 3 | 57 |
| Content-addressed evidence DAG | 30 | 20 | 20 | 15 | 8 | 3 | **96** |

### Selected design and invariants

Every production claim uses `tetra.release.evidence-envelope.v1`. Required
fields bind claim/task/run/attempt; exact full commit and tree; `clean:true`;
version/ref; decision, ABI, contract and schema digests; producer and validator
digests; argv and controlled environment; inputs/outputs; toolchain, runner and
hardware profile; timing/exit/verdict/nonclaims; invalidation parents; and seal
state. A run ID is never reused and there is no seal generation or counter.

The writer lifecycle ends at `OPEN -> COLLECTED -> VALIDATED -> SEALED`.
`SEALED` is terminal. Promotion eligibility, signing, publication and remote
verification are separate immutable receipt bundles whose input is the exact
sealed parent digest. The archive is append-only and content-addressed. Failed
or superseded attempts remain with an explicit reason and edge. A sealed byte
mutation invalidates the bundle and requires a new run ID.

- ABI/layout: canonical JSON envelope plus deterministic bundle manifest; full
  40-hex Git SHA-1 is exact for the current repository format.
- Ownership: unprivileged `prove` owns collection/seal; validator owns schema
  and DAG checks; privileged `publish` consumes exact locator/digest and never
  rebuilds, patches or clobbers.
- Failure: dirt, prefix SHA, missing child, changed digest, reused run, skipped
  required job, traversal/link alias or post-seal change rejects promotion.
- Concurrency: one run ID/attempt writer; seal is an atomic final rename after
  fsync and full revalidation; later attempts never mutate predecessors.
- Limits: the envelope is at most one MiB and depth 32; a bundle has at most
  8,192 files, four GiB per object and 64 GiB total. Claims, dependencies,
  object rows, argv, environment, path, identifier and log caps are exact in
  `docs/architecture/release_evidence_v1.md`. Parsers validate counts before
  allocation.
- Migration: universal envelope/validator, immutable stage/archive, claim
  registry, generated handoff, automatic CI, then split prove/publish.
- Compatibility: legacy reports may be child artifacts but cannot independently
  promote or be refreshed by copy/rename/rehash.
- Negative tests: dirty tracked/untracked code, historical rehash, changed
  producer/schema/ABI, run reuse, missing/continued child, post-seal mutation,
  hardlink/symlink/traversal, tag publication and subject mismatch.
- Evidence: V1-110..V1-115 validators and same-source negative fixtures.
- Rejected alternatives: mutable directories admit TOCTOU; bespoke schemas
  create inconsistent provenance and bypasses.
- Retention: local `$HOME` archive is diagnostic only. Promotable collection
  requires an explicit durable external archive, append-only/quota/retention
  probe before producer start and independent readback. Unpublished bundles are
  retained at least seven years; published roots and ancestors indefinitely.
- Residual risk: future infrastructure may fail the archive probe; that blocks
  the affected evidence collection without reopening the technical design.

## TD-010 — Toolchain, Action, image and validator pins

- Status: `DECIDED`.
- Decision authority: `user-delegated autonomous technical adjudication by
  GPT-5.6 Sol Ultra`.
- Problem: mutable build tools and an incomplete Go-only lock let the native
  Tetra emitter, Surface Host and Rust Actor broker acquire different ambient
  compilers, assemblers, linkers, headers, loaders or libraries. A property
  note, container digest or successful link does not prove the bytes that
  formed a product image or that an LGPL relink can be replayed.
- Current observed state: workflows mix Go lines and floating Action/image
  references. The repository-native Linux-x64 path currently runs
  `linux_x64.CodegenObjectLinuxX64WithOptionsAndDataPrefix`,
  `linker.LinkLinuxX64` and `elf.WriteELF64LinuxX64`; it does not shell out to a
  C compiler, assembler or linker. Surface native C sources are imported only
  by V1-011 and the Rust broker crate does not yet exist. The prior TD-010
  covered Go, Actions, release tools and OCI images but omitted native product
  image producers, recursive loader/DSO identity and final broker relink
  material.
- Hard constraints: official primary sources, immutable source and executable
  identities, no ambient `PATH` selection, network denial after capture, two
  disjoint clean roots, complete selected-object/DSO closure, one owner for
  each producer, honest independent verification and no `latest` in any proof
  or publication subject.
- Affected modules: V1-000A, V1-000H, V1-000B, V1-000, V1-001, V1-041S,
  V1-041T, V1-050, V1-069C, V1-074, V1-100, V1-103, V1-104 and V1-120;
  compiler native emission/linking/ELF writing;
  Surface Host C/loader/DSO closure; Actor broker Rust/glibc/AWS-LC closure;
  CI, proof, packaging, signing and publication workflows.
- Source digests:
  `.workflow/tetra-v1-roadmap-ultra-rearchitecture/results/` +
  `root-toolchain-source-probe.md` =
  `10ce56300e2f2852793537559742ecef407c3c68b01efb3d3aa3df07fcd7530a`;
  `.workflow/tetra-v1-roadmap-ultra-rearchitecture/results/` +
  `P156-open-contradiction-closure.md` =
  `69f1fd9d7c1f6a23c87ada50a434fd4c5bda6c2bd73a36c9a60717dfe04e07c0`;
  `docs/architecture/security_supply_chain_v1.md` =
  `7deb3436d6155f9208b3a55e4b666436e85074121c32696209e8b32f939cd613`;
  `docs/architecture/linux_x64_control_flow_security_profile_v1.md` =
  `156b948a4e8562efcbba94ff6ff86999209b9aae69caf89b705a3e4c18f41e1f`;
  `compiler/internal/buildnative/native_backend.go` =
  `839a05d1452b78ace19705061875c53027a57252923895185b3ad7d6f1386cb8`;
  `compiler/internal/backend/linux_x64/codegen.go` =
  `aea55322c3f2eb0dcffc4833aa66f50e2e9c086ff7eee965d704327e2058f3f5`;
  `compiler/internal/linker/linux.go` =
  `a8c047000f413201a068615b899999c69d0c91f09b8b47be73cf32005efd1f93`;
  `compiler/internal/format/elf/elf.go` =
  `3f0fe228a55177449c80624add7534d76961890a1f8aed424862ce4521b9a8a6`;
  `.github/workflows/ci.yml` =
  `33aab8c57e49117ffb7d72002e60653416812f0b64fa9ba110bf6241082abaa8`.
  The predecessor replay is P158. TD-010D consumes P179's official-source
  audit/rebuttal and P191's exact current-byte repair. These are decision
  provenance, never substitutes for V1-000A capture and V1-000 replay on the
  implementation commit.
- Reviewers: `/root/p11_ci_evidence`, `/root/p12_supply_chain` and
  `/root/p13_docs_manifest_scope`; P156 supplied the independent current-byte
  contradiction review.

### Alternatives and weighted matrix

Weights are correctness 20, supply-chain security 25, reproducibility 20,
boundedness 5, ABI/migration 5, machine verification 15, maintenance 5 and
implementation cost 5. Scores are 1 through 5.

| Alternative | C | S | R | B | ABI | Verify | Maint | Cost | Total / 500 |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Ambient distribution tools | 1 | 1 | 1 | 3 | 3 | 1 | 4 | 5 | 140 |
| Container/property pins only | 3 | 3 | 3 | 4 | 4 | 2 | 4 | 4 | 295 |
| New Nix/Guix bootstrap authority | 4 | 4 | 5 | 4 | 3 | 4 | 2 | 1 | 385 |
| Typed dual-family capsule plus relink | 5 | 5 | 5 | 5 | 4 | 5 | 4 | 2 | **475** |

### Selected design and invariants

The selected architecture has two non-substitutable toolchain families and
exactly five typed product lane kinds. “Two families” and “five lane kinds”
are the only valid terminology:

1. the Go control/release family is `GO_RELEASE_TOOLS`;
2. the native product-image family contains `TETRA_NATIVE`,
   `LINUX_TRACE_KERNEL_NATIVE`, `SURFACE_HOST_NATIVE` and
   `ACTOR_BROKER_NATIVE`.

No lane may satisfy another lane by matching an ELF property, target triple,
container digest or executable basename. The exact prefix is
`WK-EXE-06 -> V1-000A -> V1-000H -> V1-000B -> V1-000 -> V1-001`.
V1-000A captures native source lock v2 at
`docs/release/v1_0/native-bootstrap-source-lock.v2.json` against
`docs/contracts/release/native-bootstrap-source-lock.v2.schema.json`.
V1-000 freezes the five-row toolchain lock at
`docs/release/v1_0/toolchain-lock.v1.json` against its closed schema.

The top-level schema has exactly `schema`, `version`, `target`,
`source_date_epoch`, `lane_rows`, `workflow_actions`, `release_tools`,
`oci_images` and `runner_images`. `lane_rows` has exactly five rows in the byte
order above. Every lane row has exactly `lane_kind`, `capsule_owner_task`,
`materialization_task`, `direct_consumers`, `byte_producer`, `source_inputs`,
`tool_executables`, `semantic_inputs`, `argv`, `environment`,
`network_policy`, `outputs`, `relink_contract` and
`invalidation_descendants`. Arrays are duplicate-free and sorted by their
schema key; digests are lowercase full SHA-256; decimal quantities are
canonical unsigned decimal strings. Duplicate or unknown fields, abbreviated
digests, symlinks, redirects to an unlisted origin and a derived consumer set
that differs from the task DAG reject the whole lock.

`capsule_owner_task` is V1-000 in every row. The exact materialization owners
are V1-100 for `GO_RELEASE_TOOLS`, V1-041S for `TETRA_NATIVE`, V1-041T for
`LINUX_TRACE_KERNEL_NATIVE`, V1-050 for `SURFACE_HOST_NATIVE` and V1-069C for
the Actor broker toolchain/substrate.
V1-074 alone materializes the final semantic broker image and complete relink
delivery with the frozen V1-069C producer. `direct_consumers` names those
producers plus the exact independent replay/package tasks. The validator
recomputes `invalidation_descendants` as the transitive closure of the current
machine DAG; prose never supplies or narrows that set.

### Immutable upstream identities

TD-010D is the exact acquisition/provenance successor. Its first causal Go
stage is maintained `release-branch.go1.4` commit
`6dea79a07ad81332253a1ea1d52bbdbb50a3ed2f`, tree
`a41643c3ba776e9575e98717fc325eb7c9b32a57`, archive size 10,985,248 and
SHA-256
`be795fb45ef9158b1e38a669103ba9bb3b520f1b975337c2c3e32ca6a4235f83`.
Pristine Go 1.4.3 and the 2017 snapshot are noncausal differentials only.
TD-010D's literal Wayland/Vulkan/LLVM/Python/crates rows and corrected VCS
identities are mandatory; inferred URLs and online package resolution reject.

Go is `1.26.5`; Linux AMD64 archive SHA-256 is
`5c2c3b16caefa1d968a94c1daca04a7ca301a496d9b086e17ad77bb81393f053`
and source archive SHA-256 is
`495be4bc87176ac567392e5b4116abd98466d33d7b49d41e764ccc6976b2dc42`.

Action commits are:

- `actions/checkout@9c091bb21b7c1c1d1991bb908d89e4e9dddfe3e0` from v7.0.0;
- `actions/setup-go@924ae3a1cded613372ab5595356fb5720e22ba16` from v6.5.0;
- `actions/upload-artifact@043fb46d1a93c77aae656e7c1c64a875d1fc6a0a`
  from v7.0.1;
- `actions/download-artifact@3e5f45b2cfb9172054b4087a40e8e0b5a5461e7c`
  from v8.0.1;
- `actions/attest@a1948c3f048ba23858d222213b7c278aabede763`
  from v4.1.1.

Tool asset pins are actionlint 1.7.12 Linux x86-64 archive
`8aca8db96f1b94770f1b0d72b6dddcb1ebb8123cb3712530b08cc387b349a3d8`,
cosign 3.1.1 Linux AMD64
`ae1ecd212663f3693ad9edf8b1a183900c9a52d3155ba6e354237f9a0f6463fc`
and syft 1.46.0 Linux AMD64 archive
`d654f678b709eb53c393d38519d5ed7d2e57205529404018614cfefa0fb2b5ca`.
Evidence archive compression uses zstd 1.5.7 built from official source tar.zst
SHA-256 `5b331d961d6989dc21bb03397fc7a2a4d86bc65a14adc5ffbbce050354e30fd2`.
OCI index pins are `golang:1.26.5-bookworm` at
`sha256:1ecb7edf62a0408027bd5729dfd6b1b8766e578e8df93995b225dfd0944eb651`
and `debian:bookworm-slim` at
`sha256:7b140f374b289a7c2befc338f42ebe6441b7ea838a042bbd5acbfca6ec875818`.

The native source/tool rows are:

- Rust nightly manifest 2026-07-10
  `6f3fbadf6a5514ab9ee2b2b7dd2c34726e4535be4cba04f9828e3d2039e1d67b`,
  rustc commit `af3d95584dbddcae597890340995509a7fb47a50`, complete archive
  `7b471a43935a06758326fd5ac60a53a74e5665f33e536da6ee203adb043bfd60`,
  rustc `ee80bf3ba4d483eb0372188c68ed58f5a56c7dc4e8554c577cbd7b52c8a659b7`,
  rust-std `4a4f58da0835ba9a122f98a853b41e23cf24215233be902e40ac6faa35b56135`,
  cargo `b706b7c0c425235bb840d07cf47ed455d9098aa1357f7123aca8ac7f8a6842fd`
  and rust-src
  `af73a309f04a7823c6bdf5b0232d02dafe87cc009a84d5f4c427fee5066424be`;
- glibc 2.43 maintenance commit
  `1c9988e52540c844928c6d93ff45305adc2c24a0`, tree
  `0fa358553eb3ed41bbebeea5ea153b53b63b75d3` and normalized archive
  `667d59d8ff4f57a6ab8d7071f6845d4547bb3530e5c29f200bcd421b522f9525`;
- GCC 16.1.0 source
  `50efb4d94c3397aff3b0d61a5abd748b4dd31d9d3f2ab7be05b171d36a510f79`,
  binutils 2.46.1 source
  `e127a709cba24c76de8936cb7083dd768f28cd37eb010492e2f19b71eb1294e4`
  and Linux 6.18.38 source/UAPI
  `ac26e508abd56e9f8b89872b6e10c49fc823bcc70d8068a5d8504c1a7c4ff045`;
- CMake 4.3.4 source
  `fdeff897b9eb49d764539f2b1edc6eb7e1440df325678a97c1978499e931adda`,
  Ninja 1.13.2 source
  `974d6b2f4eeefa25625d34da3cb36bdcebe7fbce40f4c16ac0835fd1c0cbae17`
  and Python 3.14.6 source
  `143b1dddefaec3bd2e21e3b839b34a2b7fb9842272883c576420d605e9f30c63`;
- rustls 0.23.41 crate
  `6b92b125634d9b795e7beca796cc790df15a7fb38323bf3196fda83292d06b1f`
  and VCS commit `642a10300a1e703279bdc70e73f7e6db8d99ccbf`;
- aws-lc-rs 1.17.1 crate
  `4342d8937fc7e5dd9b1c60292261c0670c882a2cd1719cfc11b1af41731e32ad`,
  aws-lc-sys 0.42.0 crate
  `6d9ceb1da931507a12f4fccea479dccd00da1943e1b4ae72d8e502d707361444`
  and their selected VCS commit
  `741dbf573a64b6a1e1e6b7c1131a0f8153a28441`.

Surface protocol/capability source rows are Wayland 1.25.0
`c065f040afdff3177680600f249727e41a1afc22fccf27222f15f5306faa1f03`,
wayland-protocols 1.49
`ec4c8f74942d6dff7ace8b4ce4764f0ef9ff618a935d974ea77edee2ad240b14`
and Weston 15.0.1
`551d039bfb0c837ba5a4d027cdb8ee16bded0eedb789821f8025d8a64b791f6d`.
They do not replace the separately frozen A11 execution environment. The Host
lane also binds the self-zero digest
`2895209ad9f8df564be1236bd3306a03c8f465ab944ac4c9bcd9c5ecd14a2309`
of `docs/contracts/surface/a11-environment-profile.v1.json` and the exact
runtime-file rows measured from it.

### Lane-specific byte producers

`GO_RELEASE_TOOLS` uses the verified Go archive with `GOTOOLCHAIN=local`,
`GOENV=off`, `CGO_ENABLED=0`, `GOOS=linux`, `GOARCH=amd64`,
`GOFLAGS=-buildvcs=false -trimpath`, a task-private module cache and the
repository-required persistent build cache. The evidence run cleans that build
cache with the same `GOCACHE`. Go builds CLI/compiler/LSP/validators/archive,
OCI and installer tools; it never builds or proves the production broker.

`TETRA_NATIVE` preserves producer diversity: the sole product-byte producers
are the repository-native Tetra Linux-x64 code emitter, linker and ELF writer
at `compiler/internal/backend/linux_x64`, `compiler/internal/linker` and
`compiler/internal/format/elf`, invoked through
`compiler/internal/buildnative/native_backend.go`. Neither GCC nor GNU
`as`/`ld` may form a Tetra Code, relocation, segment or ELF header byte.
Linux 6.18.38 UAPI values are semantic inputs. The pinned binutils
`readelf`/`objdump` binaries are independent parsers only; an exec trace must
prove that no external compiler, assembler or linker ran during Tetra emission.
The repo-native start generator emits the call-free V1-041S startup and real
GNU property inputs; a linker-forced property note is not evidence.

`SURFACE_HOST_NATIVE` alone consumes GCC 16.1.0, GNU assembler/linker 2.46.1,
Linux 6.18.38 UAPI and the private glibc 2.43 source. V1-050 builds the Host PIE
and private loader with strict CET, the exact RTLD pre-first-CALL patch and no
ambient sysroot. It records the compiler/as/ld executable digests, response
files, source paths, link map, interpreter, libc, symbol versions and the
complete recursive `DT_NEEDED` plus authenticated fd-based driver-load closure.
Every executable DSO carries SHSTK; the final intersection is exact mask 2.
`PATH`, `LD_*`, `GLIBC_TUNABLES`, name-based `dlopen`, stock RTLD, host libc or
an unmanifested driver DSO is fatal before Host publication.

`ACTOR_BROKER_NATIVE` uses Rust nightly only in `--offline --locked` mode with
the repository-owned `Cargo.lock`, `.cargo/config.toml`, closed vendor manifest
and empty Cargo homes. It rebuilds `std` and compiler-builtins with
`panic=abort`, static PIE and return-only control-flow protection, then uses
the pinned GCC/binutils/glibc/Linux/CMake/Ninja/Python/rustls/AWS-LC inputs.
The custom `native/raw_entry.S`, `native/broker.ld`, four glibc patches and one
AWS-LC patch are mandatory source subjects. The selected-object record binds
archive path, member ordinal, member digest, CODE/DATA_ONLY class, property
mask, relocations and final inclusion. No property-note repair, system Cargo
cache, crates.io access, prelinked libc or dormant selected member is accepted.

All four rows use `LC_ALL=C`, `LANG=C`, `TZ=UTC`, umask 022, the exact commit
timestamp as `SOURCE_DATE_EPOCH`, task-private `HOME`/cache roots, absolute-root
remapping and an allowlisted wrapper directory as the only executable search
root. Network is allowed only while V1-000 captures an official artifact named
in the lock; every extraction, build, test, relink and replay is network-denied.
Two absolute build roots with different path lengths must produce identical
declared outputs and link maps after path remapping.

### Broker relink and source-offer boundary

V1-069C owns the immutable broker toolchain, crate root, vendor closure, entry,
linker script, patches, builders, schemas and substrate rehearsal. Later Rust
semantic tasks may add only their owned modules and tests. After all of them,
V1-074 invokes the unchanged V1-069C builder and materializes the final broker
ELF, selected-object manifest, link map, relink receipt, source-offer record and
`tetra-actor-broker-relink-v1.tar.gz`. This temporal split avoids claiming that
V1-069C can archive application objects which do not exist until
V1-070..V1-073R, while preserving one producer implementation.

The relink archive contains every broker application object before static
glibc linkage, selected AWS-LC archive/member, normalized glibc source, complete
Cargo vendor bytes, all patches/configuration/notices/licenses, custom entry,
linker script, response files, link map, exact argv/environment and independent
validator. V1-104, already transitively after V1-074 through V1-094, rebuilds
and relinks in two network-denied roots and requires the final broker ELF and
source-offer archive bytes to match. V1-120 packages those already verified
subjects; it cannot regenerate them.

### Failure, migration and evidence

- ABI/data layout: the unified lock and each closure schema are strict JCS;
  selected-object ordinals and DSO dependency edges are part of the ABI. The
  broker final ELF is `ET_DYN` with no `PT_INTERP`, `DT_NEEDED`, `RPATH` or
  `RUNPATH`; the Host has exactly one manifest-fixed private interpreter and
  complete DSO closure.
- Ownership/lifecycle: V1-000A captures, V1-000H qualifies, V1-000B converges
  and V1-000 freezes; lane owners materialize;
  V1-074 finalizes broker relink material; V1-100 independently validates the
  four-row lock; V1-104 independently replays; V1-120 only packages.
- Concurrency/memory ordering: toolchain capture is one atomic generation.
  Parallel lane builds use disjoint read-only capsules and task-private caches;
  no build may mutate a shared source, vendor, sysroot or output root.
- Resource limits: every download has exact size/digest before extraction;
  archive entry, path, file and expanded-byte caps are schema fields. A cap
  breach, disk exhaustion or missing cache produces no partial promotable row.
- Failure/rollback: checksum, source tree, executable, command, environment,
  member, DSO, link-map or output mismatch preserves a nonauthority failure
  root, deletes only the disposable task output and publishes no success
  receipt. There is no ambient or older-tool fallback.
- Migration: V1-000A creates source lock v2, V1-000H qualifies the host pair,
  V1-000B converges and V1-000 creates the five-row lock. V1-041S closes the
  repo-native lane, V1-041T the trace-kernel lane, V1-050 closes Host compiler/
  loader/DSOs; V1-069C closes the
  Rust/native substrate; V1-074 materializes final relink subjects; V1-100
  rejects floating workflow/tool/image refs; V1-104 replays; V1-120 packages.
- Compatibility: any successor tool/source/patch/member/command/environment,
  loader/libc/DSO/link-map or relink change requires a versioned decision and
  invalidates the affected lane plus every transitive V1-069C, V1-074, V1-104,
  performance, package, RC and final consumer. No old lock adapter exists.
- Negative tests: ambient `cc`/`as`/`ld`, shortened digest, tag-only identity,
  redirected source, hidden network fetch, Cargo cache hit, missing vendor file,
  stale UAPI, external Tetra linker, forced SHSTK note, stock Host loader,
  incomplete/extra DSO, wrong selected-member ordinal, dormant NSS/dlopen
  reachability, absolute build path, one-root-only build, missing application
  object and benign-glibc-source replacement all reject.
- Evidence gates: official-source replay, exact executable capture, independent
  lock validator, exec trace, two-root byte comparison, raw ELF/relocation/link
  map parsing, recursive DSO closure, selected-object reachability and
  network-denied relink/source-offer reproduction.
- Rejected alternatives: ambient tools are unbounded; a container/property
  digest does not identify executed members or relink inputs; introducing
  Nix/Guix would add an unrelated bootstrap authority. Diverse double
  compilation is not claimed because there is no independent semantically
  equivalent compiler for this nightly Rust/glibc/AWS closure; pretending
  otherwise would provide theatre rather than evidence.
- Residual risk: correlated upstream/compiler faults remain possible. Official
  source identity, repo-native/external parser diversity, selected-member
  closure, two-root reproducibility, runtime CET evidence and future versioned
  pin refresh bound that risk without overstating DDC.

Official identities were revalidated on 2026-07-16, but “current today” is not
release authority. At V1-000 the implementation agent must replay every exact
official URL, tag/commit, manifest and checksum, record returned bytes and
redirect chain, compare them with this decision and fail closed on divergence.
It may not silently select a newer version; an intentional refresh is a
successor decision, never a user approval gate.

TD-010C freezes native topology, Host/DRM ownership, independent V1-104 and
explicit lane order. TD-010D freezes exact upstream provenance and source-lock
v2. TD-010E freezes the acyclic dual-engine prefix evidence bridge and one-way
V1-001 cutover. These successors override every inconsistent base summary
without changing base tool, Action and image pins that remain exact.

## TD-010C-SURFACE-NATIVE-TOPOLOGY-V1

- Status: `DECIDED`.
- Decision authority: `user-delegated autonomous technical adjudication by
  GPT-5.6 Sol Ultra`.
- Problem: native bootstrap, Surface Host, trace-kernel and Actor broker lanes
  lacked one topology, process/TLS boundary and independent relink authority.
- Current observed state: current editable authority has 140 product tasks and
  306 hard edges; six bootstrap tasks/five edges plus one boundary produce
  146/312 unified topology with zero cycles, missing predecessors or forward
  barriers.
- Hard constraints: preserve complete v1 scope; one Kernel pool; no Host/broker
  memrt identity; explicit nonlexical lane order; independent V1-104 replay;
  bounded fail-closed acquisition and evidence.
- Affected contracts: TD-007/010/014/015, task graph, native capsule, Surface
  Host/DRM broker, V1-000A/H/B/000/041T/050/069C/104 and renderer.
- Source digests: P182 decision
  `5ab1c4f763b55739fa286d338a6000c3b010bd2e4c5308a879192d165d0f5aea`;
  task graph
  `4010cec8b34f74890bcbe27e19f4004ac04a2160fe1d7fb90c3650dd031b15bf`;
  renderer
  `ba964d52a710eb49104c04742f2c823c381b245aea8e95dec814b1f405e551b3`.
- Independent reviewer agent IDs: `/root/p177_independent_topology_oracle`,
  `/root/p188_toolchain_postintegration` and `/root/p193-native-prefix-evidence-redteam`.

### Alternatives and weighted matrix

| Alternative | Correct | Secure | Owner | Verify | Perform | Cost | Total / 100 |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Ambient lanes and lexical scheduling | 8 | 6 | 5 | 4 | 8 | 8 | 39 |
| One mixed native lane/process | 16 | 10 | 7 | 8 | 8 | 6 | 55 |
| Typed five-lane capsule and process split | 25 | 20 | 15 | 20 | 10 | 6 | **96** |

### Selected design and exact invariants

The exact product prefix is
`V1-000A -> V1-000H -> V1-000B -> V1-000`, with bootstrap boundary
`WK-EXE-06 -> V1-000A`. The seven topology edges are 000A-to-000H,
000H-to-000B, 000B-to-000, 000-to-041T, 000-to-050, 000-to-069C and
069C-to-104. V1-104 replaces the old producer-owned Actor broker relink
validator with the independent verifier over exact V1-074 subjects.

The five non-substitutable lane kinds are `GO_RELEASE_TOOLS`, `TETRA_NATIVE`,
`LINUX_TRACE_KERNEL_NATIVE`, `SURFACE_HOST_NATIVE` and
`ACTOR_BROKER_NATIVE`. Host main plus eight helpers use manifested glibc TLS
only. The one-reactor Rust no-std static-PIE DRM broker has no libc, PT_TLS,
TLS relocation, pthread, second clone site or memrt. Neither creates a Kernel
pool or carries memrt identity over fd196.

- Ownership/lifecycle: V1-000A owns source capture; 000H host qualification;
  000B convergence; 000 the five-row lock; Kernel owns Tetra workers; Host and
  broker own only bounded external image duties; V1-104 owns independent replay.
- ABI/data layout: v2 source lock; five-row toolchain lock; typed Host/broker
  process and fd196 contracts. Product/local/external counts are 140/1,242/18;
  unified proof contract count is 146.
- Failure behavior: missing lane, identity drift, ambient fallback, Host/broker
  TLS violation, second pool or producer-owned V1-104 evidence rejects.
- Concurrency/memory ordering: barriers are READY priority only; immutable
  lock/capability publication precedes use; process boundaries carry no TLS.
- Resource limits: exact capsule archive/expanded/file/path caps and TD-007 Host
  thread/mapping/GPU bounds; no unbounded cache or queue.
- Migration: source capture, host qualification, capsule convergence, lock,
  per-lane implementations, independent relink replay and evidence invalidation.
- Compatibility: predecessor four-lane, old boundary and old V1-104 producer
  output are rejected, not aliased.
- Negative tests: lane substitution, lexical lane sorting, second pool, Host
  memrt attach, broker TLS, fd196 identity, stale lock and old V1-104 command.
- Evidence gates: exact graph cardinality/topology, explicit lane digest
  `84ab162022cdf310c2711af7f801965a76acc0b06e2495c2a16b087cd91ed3b2`,
  process-image scans and independent relink replay.
- Rejected alternatives: mixed/ambient lanes erase provenance; in-process Host
  introduces libc/TLS into runtime; lexical ordering is not stable authority.
- Residual risks: upstream drift and unavailable qualified hardware fail closed
  in implementation evidence; they do not reopen architecture.
- Change control: any task edge, lane, process boundary, lock field or V1-104
  subject change requires a successor and invalidates downstream evidence.

## TD-010D-EXACT-UPSTREAM-PROVENANCE-V1

- Status: `DECIDED`.
- Decision authority: `user-delegated autonomous technical adjudication by
  GPT-5.6 Sol Ultra`.
- Problem: version labels and several predecessor Git identities did not prove
  exact official archive/tree/redirect bytes or a modern-host Go bootstrap.
- Current observed state: P179 audited official primary sources; P191 repaired
  all three canonical consumers and recorded two byte-identical quiet captures
  with scoped architecture P0/P1 zero.
- Hard constraints: official primary URLs; exact size/digest/tree/commit;
  authenticated redirects; no ambient/newer fallback; v2 source-lock only;
  replay on implementation commit.
- Affected contracts: TD-010/C, native source lock v2, toolchain capsule,
  supply chain, Host bootstrap and V1-000A/H/B/000/104.
- Source digests: P185 decision
  `fca3f2224a6d57e6c61e8c1926078d8df552fae4e19ea0e5ecc93fcfdd7287e3`;
  P179 repair
  `06100cf10fa5f706d95fcf46cadc3da56d19d2c6646a740579c90895b7d5969e`;
  P191 repair
  `17e31db80685c967661b53993beb0480c06b08591f74163790d5d981086fe05d`.
- Independent reviewer agent IDs: `/root/p179_official_primary_source_audit`
  and `/root/p188_toolchain_postintegration`.

### Alternatives and weighted matrix

| Alternative | Supply security | Reproduce | Modern host | Verify | Cost | Total / 100 |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Version labels only | 5 | 4 | 5 | 4 | 10 | 28 |
| Pristine Go 1.4.3 root | 15 | 14 | 4 | 14 | 8 | 55 |
| Exact maintained official roots and rows | 30 | 25 | 15 | 20 | 6 | **96** |

### Selected design and exact invariants

The first causal Go root is official `release-branch.go1.4` commit
`6dea79a07ad81332253a1ea1d52bbdbb50a3ed2f`, tree
`a41643c3ba776e9575e98717fc325eb7c9b32a57`, archive size 10,985,248 and
SHA-256 `be795fb45ef9158b1e38a669103ba9bb3b520f1b975337c2c3e32ca6a4235f83`.
Pristine 1.4.3 and the 2017 snapshot are noncausal differentials.

Selected corrected Git identities include Vulkan Loader tree
`61eb65af794dc839eb61dde009755179f58c2c90`, Vulkan Headers tree
`25b446994cd7956846e2d07e9958724d78c7ae3d`, LLVM commit
`ca7933e47d3a3451d81e72ac174dcb5aa28b59d1` and LLVM tree
`1e4fdb95266974a0cbca9ec4c6f740488322f238`. Literal official
Wayland/Vulkan/LLVM/Python/crates rows and redirect/authentication policies are
those in P185/P191 and canonical consumers.

- Ownership/lifecycle: V1-000A captures immutable upstream bytes and redirect
  chain; 000H performs four-cell modern-host rehearsal; 000B converges; 000
  publishes no lock until every exact row validates.
- ABI/data layout: only
  `docs/contracts/release/native-bootstrap-source-lock.v2.schema.json` and
  `docs/release/v1_0/native-bootstrap-source-lock.v2.json` are canonical.
- Failure behavior: any redirect, size, digest, tree, command, environment or
  output divergence destroys disposable output and publishes no authority.
- Concurrency/memory ordering: immutable descriptor-relative capture precedes
  all consumers; no network is allowed after capture.
- Resource limits: every archive member/path/file/expanded-byte bound is
  checked before extraction; no partial promotable row.
- Migration: replace uncreated v1 locators with v2, replay exact sources, then
  build both clean roots and independent verification.
- Compatibility: no `.v1` alias, symlink, dual publication or compatibility
  reader exists; any pin refresh is a successor decision.
- Negative tests: shortened/rejected Git ID, redirect mutation, archive size or
  digest drift, ambient tool, hidden network, cache hit and one-root-only build.
- Evidence gates: official-source capture, four-cell equality, exact source
  lock, two-root byte equality, independent raw ELF/link-map/DSO validation.
- Rejected alternatives: labels are mutable; pristine old roots fail modern
  hosts; silently taking newer sources destroys reproducibility.
- Residual risks: correlated upstream/compiler defects remain bounded by exact
  provenance and independent parsers, not falsely claimed impossible.
- Change control: any URL, redirect rule, size, digest, commit/tree, patch,
  command or environment change requires a successor and full invalidation.

## TD-010E-NATIVE-PREFIX-EVIDENCE-V1

- Status: `DECIDED`.
- Decision authority: `user-delegated autonomous technical adjudication by
  GPT-5.6 Sol Ultra`.
- Problem: V1-000A/H/B/000 cannot consume universal evidence tools produced by
  V1-000 without a forward/self dependency.
- Current observed state: the renderer contains a closed prefix bridge; P193
  independently red-teamed the current bytes and accepted the architecture
  with residual P0/P1 zero. Canonical generated publication remains separate.
- Hard constraints: no forward/self edge; two independent engines; immutable
  capture; bounded no-retry execution; exact TD-010D capability projection;
  cut over to regular evidence only at V1-001.
- Affected contracts: WK-EXE-03/06, V1-000A/H/B/000/001, renderer, prefix
  evidence schemas/programs and TD-010C/D.
- Source digests: P197 autonomous decision
  `d04a08a0bad24a91bdcbd8dce67ee118025e698e6415b213c93bbaebb8d35abb`;
  P193 independent review
  `f35bdb0d8d5f6d2df562cf95fe606a1ed62c2040aac2944f9db8dbc0bf4f52ed`;
  renderer
  `ba964d52a710eb49104c04742f2c823c381b245aea8e95dec814b1f405e551b3`.
- Independent reviewer agent IDs: `/root/p193-native-prefix-evidence-redteam`
  and `/root/p177_independent_topology_oracle`; P189/P176 is implementation
  evidence, not an independent approval.

### Alternatives and weighted matrix

| Alternative | Acyclic | Independent | Secure | Verify | Cost | Total / 100 |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Invoke V1-000 regular tools | 0 | 14 | 10 | 8 | 9 | 41 |
| Each prefix task self-verdicts | 20 | 0 | 5 | 4 | 9 | 38 |
| Frozen capture, two engines and seal | 25 | 25 | 20 | 20 | 6 | **96** |

### Selected design and exact invariants

WK-EXE-03 produces disjoint Engine A, Engine B and seal-verifier executables;
WK-EXE-06 binds their hashes and static TD-010D capability destinations.
V1-000A captures one immutable source tree and plan. A and B independently
evaluate the exact prefix vectors; neither imports the renderer, the other
engine or a candidate output. The seal verifier authenticates vector equality,
context and executable IDs. Prefix tasks use this bridge only; V1-001 and all
later tasks use the regular universal evidence path. No bridge output becomes
an upstream source-lock fact.

- Ownership/lifecycle: capture producer owns bytes; engines own separate
  verdicts; seal verifier owns agreement; task owner may consume but not author
  its own verdict. Disposable roots are destroyed after terminal receipt.
- ABI/data layout: closed schemas, exact numeric enums, framed hashes and
  fixed task/vector memberships. Prefix authority contains exactly 29 JSON
  rows and preserves topology/output cardinalities.
- Failure behavior: missing capability, executable mismatch, divergence,
  timeout, count/size excess or seal mismatch rejects without retry/fallback.
- Concurrency/memory ordering: immutable capture precedes parallel engines;
  seal waits for both terminal verdicts; no candidate-visible mutation occurs.
- Resource limits: exact per-engine CPU/RSS/output/deadline caps in P193/P197;
  a cap breach is terminal and cannot select one engine.
- Migration: generate prefix programs/schemas from source authority, validate
  mutations, publish with roadmap generation, then enforce V1-001 cutover.
- Compatibility: preserves TD-010C/D, 140/306 product, 146/312 unified,
  1,242 local plus 18 external outputs and 146 proof contracts.
- Negative tests: forward/self dependency, candidate self-verdict, shared
  engine executable/library, capability retarget, vector omission/reorder,
  one-engine acceptance, seal replay, retry and post-V1-001 bridge use.
- Evidence gates: all twenty P193 mutations reject; exact prefix membership,
  topology and cardinalities; two current-byte independent reviews.
- Rejected alternatives: regular tools create a cycle; per-task verdicts are
  self-attestation; one engine cannot detect a shared author/verifier defect.
- Residual risks: shared specification defect remains bounded by independent
  engines, explicit vectors and final red team; it is not a user choice.
- Change control: any prefix membership, executable, vector, capability,
  resource bound, seal preimage or cutover change requires a successor and
  invalidates all prefix and downstream evidence.

## TD-011 — Version, RC and final naming policy

- Status: `DECIDED`.
- Decision authority: `user-delegated autonomous technical adjudication by
  GPT-5.6 Sol Ultra`.
- Problem: current docs mix `rc1`, `rc.N`, final version timing, tag rollback
  and candidate evidence reuse.
- Current observed state: the cut guide uses `v1.0.0-rc1`, sets final version
  on an RC branch and documents remote tag deletion; current repository remains
  v0.4.0.
- Hard constraints: SemVer naming, monotonic candidates, no external tag reuse,
  final on a distinct descendant commit and full evidence recollection.
- Affected modules: version sources, CLI aliases, notes, package names, OCI,
  archive locator, RC/final workflows and maintenance handoff.
- Source digests: `compiler/internal/version/version.go` =
  `8e44e7e50e70d6cbfa3b8fc193db5ed6f46d3ee1f2906d4b1693412cac1a2af7`;
  `README.md` =
  `e58d5ae5f27f60cdd6349693dbbf6e9419e772ede8ed458109ca4c017cff8a02`.
  Release-guide conflicts are closed by roadmap tasks V1-113 and V1-123.
- Reviewers: `/root/p01_source_truth_r2`, `/root/p11_ci_evidence` and
  `/root/p12_supply_chain`.

### Alternatives and weighted matrix

Weights are unambiguous identity 30, evidence isolation 25, ecosystem
compatibility 20, rollback safety 15 and cost 10.

| Alternative | Identity | Evidence | Ecosystem | Rollback | Cost | Total |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Reuse RC tag after fixes | 5 | 2 | 8 | 2 | 9 | 26 |
| RC branch already reports final | 12 | 7 | 14 | 8 | 8 | 49 |
| Monotonic `rc.N`, distinct final | 30 | 25 | 20 | 15 | 7 | **97** |

### Selected design and invariants

Candidates are `v1.0.0-rc.N`, where `N` is decimal, starts at 1, increments by
one and is never reused. RC source/CLI/package identifiers are exactly the RC
version. Final is exactly `v1.0.0` on a new clean commit that is a descendant
of the accepted RC and contains only adjudicated final changes.

- ABI/layout: canonical version schema stores major/minor/patch, optional
  prerelease kind and positive counter; strings are generated from it.
- Ownership: version task owns the one source; all binaries/manifests/packages
  consume it and byte/digest parity is verified.
- Failure: mismatch, skipped counter, reused external identity, non-descendant
  final or historical evidence reuse fails before publication preparation.
- Concurrency: only one candidate number may be reserved in the release ledger;
  a failed candidate remains immutable and the next number is used.
- Limits: decimal counter is bounded to signed 31-bit; exhaustion is a hard
  release-policy failure, not wraparound.
- Migration: make all docs/workflows version-neutral, create RC commit,
  recollect, observe; repeat with next N; create distinct final and recollect.
- Compatibility: no remote tag deletion or force move is part of rollback.
  Before external publication, abandon the local transaction and use next N;
  after publication, issue next N or a patch release.
- Negative tests: `rc1`, zero/leading-zero N, counter reuse, final bytes from RC,
  non-descendant final, mismatched `tetra`/`t` and mutable package tag.
- Evidence: exact version matrix and full sealed bundle per RC/final commit.
- Rejected alternatives: tag reuse destroys identity; final-on-RC makes
  evidence subjects lie about their version.
- Residual risk: external registry constraints are probed during publish
  preparation and cannot alter this technical policy.

## TD-012 — Performance, RAM and cross-language benchmark evidence

- Status: `DECIDED`.
- Decision authority: `user-delegated autonomous technical adjudication by
  GPT-5.6 Sol Ultra`.
- Problem: current Surface reports are synthetic, generic reports can be
  restamped, Actor language rows are inequivalent and Memory/RSS producers do
  not implement the frozen thresholds.
- Current observed state: production-shaped pass values can be emitted without
  executing Surface; tracked performance JSON is copied with a new HEAD; RSS
  defaults to one PID/sample; several queues remain unbounded.
- Hard constraints: causal raw measurements, clean same-source identity,
  calibrated paired profiles, process-tree accounting, independent validation
  and semantic workload parity.
- Affected modules: Memory numerical gate, compiler RSS, Surface W10/W12, Actor
  P20, resource limits, performance aggregate and release state.
- Source digests:
  `.workflow/tetra-v1-roadmap-ultra-rearchitecture/results/` +
  `P10-performance-evidence.md` =
  `9b50d509e06ef94ca43a826b9488eb19d94b10f50a5b8189526bdf0549a5b15a`;
  `tools/cmd/validate-performance-report/main.go` =
  `b8c7c2e152f66753c60d892e6eb27c9743ff5fa03b19d5ad44f7dca6fdea49fe`;
  final producer paths are explicitly marked `New` in task IO.
- Reviewers: `/root/p10_performance_ram`, `/root/p04_memory_tls_abi`,
  `/root/p06_actor_runtime_r2`, `/root/p07_surface_host_gpu_r2` and
  `/root/p11_ci_evidence`.

### Alternatives and weighted matrix

Weights are correctness 25, v1 claim coverage 20, boundedness 15, machine proof
15, portability 10, statistics 10 and cost 5.

| Alternative | Correct | Coverage | Bounds | Proof | Portable | Stats | Cost | Total |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Absolute golden host only | 15 | 8 | 12 | 12 | 2 | 6 | 4 | 59 |
| Rolling relative baseline | 10 | 12 | 9 | 12 | 8 | 6 | 4 | 61 |
| Hybrid calibrated campaign | 25 | 20 | 15 | 15 | 8 | 10 | 2 | **95** |

### Selected design and invariants

Every measurement uses `tetra.performance.campaign.v1`, a child of TD-009.
It binds full source/clean state, raw artifacts, producer/validator/schema/
profile/workload/threshold and ABI/runtime digests, exact command/environment,
OS/image/hardware/cgroup facts, immutable baseline and independent recomputed
verdict. A producer cannot authoritatively set its own pass.

The Linux-x64 profile uses four isolated physical cores on one NUMA node,
excludes SMT siblings, disables swap, fixes governor/turbo, and accounts the
entire cgroup-v2 process tree. Ten CPU and memory calibration samples require
CV at most 3% and 5%; pre/post median drift is at most 3%; thermal throttling is
zero; row MAD/median is at most 5%. After three warmups, ordinary rows use 30
counterbalanced paired blocks and nearest-rank percentiles.

- ABI/layout: canonical campaign envelope plus raw samples/histogram buckets;
  rational/integer recomputation avoids producer float-rounding authority.
- Ownership/lifecycle: harness owns raw collection, independent validator owns
  verdict, aggregate consumes only sealed valid children.
- Failure: calibration/variance breach is environment failure, never product
  pass or regression waiver. Missing future run remains pending evidence.
- Concurrency: one exclusive calibrated host allocation per paired campaign;
  background/cgroup escape invalidates the run.
- Limits: the Memory campaign uses exactly 20 post-warmup rounds of one million
  churn operations;
  existing RSS/drain/mapping/ratio thresholds remain unchanged. Telemetry uses
  30 paired blocks at ratio at most 1.05; compiler RSS uses five fresh processes
  and candidate/baseline median at most 1.10.
- Surface limits: TD-007 absolute thresholds plus 30 paired Electron runs;
  raw traces cover launch/input/build/raster/submit/present and all children.
- Actor parity: identical algorithm/input/checksum and capacity semantics.
  Local Actor uses 64-byte payload, 100,000 warmups and 1,000,000 round trips;
  latency has at least 1,000,000 events. Throughput floors are 0.80 compute,
  0.75 local Actor and 0.70 mTLS; p99 ceilings are 1.50 for Actor and mTLS.
- Migration: demote synthetic/restamped reports to historical diagnostics;
  implement calibration, Memory, compiler RSS, Surface and Actor producers;
  close resource caps; then enable the aggregate.
- Compatibility: current local Tier1 and performance JSON remain readable but
  have `promotable:false` and cannot be restamped.
- Negative tests: restamped old report, dirt, 29 samples, profile drift, wrong
  percentile, single-PID Chromium, unequal workload/checksum, unmeasured RSS,
  missing overflow test and reuse after runtime/renderer change.
- Evidence: V1-026, V1-045, V1-053/V1-054, V1-081/V1-082 and V1-103 produce
  and join the campaigns.
- Rejected alternatives: absolute-only lacks portability; rolling-only can
  ratchet; current self-attested shapes have no causal execution proof.
- Residual risk: calibrated campaigns have not yet run on the integrated
  implementation; their absence does not reopen methodology.

## TD-013 — Supply chain, packaging, signing and publication architecture

- Status: `DECIDED`.
- Decision authority: `user-delegated autonomous technical adjudication by
  GPT-5.6 Sol Ultra`.
- Problem: the current workflow combines proof and publication privileges;
  archive trust is same-channel checksum; installer extraction, OCI and
  Linuxbrew are mutable; provenance, canonical SBOM and portable signing are
  absent.
- Current observed state: tag push enables publication, workflow-wide write
  permissions and `--clobber`; dirty binary bytes can accompany a clean source
  archive; installer extracts before full validation; OCI runs as root after
  online package installation; the repository is private.
- Hard constraints: deterministic subjects, bounded fail-closed installation,
  portable offline verification, no public repository metadata disclosure or
  credential before the applicable A7-RC/A7-FINAL token, and no invented
  private key or legal approval.
- Affected modules: archive/installer, OCI, Linuxbrew, SBOM/provenance,
  signatures/trusted root, release workflow, receipt and artifact policy.
- Source digests: `.github/workflows/release-packages.yml` =
  `3372ad48e3bec6a0336db46853095f8d82e7c4b9c72c02b1d78976977e97ad81`;
  `Dockerfile` =
  `ee6914a948ccfed2781b9c5c4396f318ccf588cca042c296ed3d3211e38e9da1`;
  `install.sh` =
  `821b19f982c90bdca10cbc7b1e811b45b85018b7e4675228f58b23095910765e`;
  `docs/architecture/release_publication_transaction_v1.md` =
  `9f8ea215c812005d4b712957b57dfdb424f5dc412b34065ed29b2149d5bf6e82`;
  `docs/architecture/security_supply_chain_v1.md` =
  `7deb3436d6155f9208b3a55e4b666436e85074121c32696209e8b32f939cd613`;
  `docs/architecture/release_evidence_v1.md` =
  `f6983072451a89c413132f11fc36c917790b50dd5c13c1b9e44e33e5250d8402`.
- Reviewers: `/root/p12_supply_chain`, `/root/p11_ci_evidence`,
  `/root/p09_security_privacy`, `/root/p20_release_transaction`,
  `/root/p22_release_consistency` and `/root/release_integration_audit`.

### Alternatives and weighted matrix

Weights are correctness 20, security 20, v1 coverage 10, ownership 10,
boundedness 10, compatibility 10, machine proof 10, performance 3,
maintainability 5 and cost 2.

The score vector order is correctness/security/scope/ownership/boundedness/
compatibility/proof/performance/maintainability/cost.

| Alternative | Weighted score vector | Total |
| --- | --- | ---: |
| Checksums plus monolithic publisher | 7/5/6/2/5/5/2/2/2/1 | 37 |
| Static long-lived signing key | 16/13/8/7/8/8/7/2/3/2 | 74 |
| GitHub attestations as sole root | 15/14/7/7/8/6/7/2/4/2 | 72 |
| Signed authorization and split keyless publisher | 20/20/10/10/10/9/10/3/3/1 | **96** |

### Selected design and invariants

The exact contract is `docs/architecture/security_supply_chain_v1.md`.
`release-prove.yml` has read-only permission and creates a deterministic
RFC 8785 `tetra.release.root.v1`, canonical SPDX subject and portable
in-toto/SLSA provenance. Because the repository is private, the stage order is
`FINAL_UNSIGNED -> PUBLICATION_INTENT -> WAIT_A7`. `WAIT_A7` is channel-generic
ABI state and always binds exactly RC or FINAL. The observer is tri-state:
explicit valid GO yields `A7RecordV1`, explicit valid rejection yields terminal
`A7NoGoRecordV1`, and missing, malformed or ambiguous input is `UNDECIDED` with
zero external mutation. The GO path is `A7RecordV1 ->
SIGNED_PUBLICATION_AUTHORIZATION -> PUBLIC_SIGNED_RECEIPT ->
BYTE_IDENTICAL_PUBLISH -> INDEPENDENT_REMOTE_VERIFY`.
No task before the applicable A7-RC/A7-FINAL token performs signing. V1-104
validates parsers, policy
and ancestry rules only against checked deterministic offline conformance
vectors whose identity class is `test_vector`; those bytes can never become an
ancestor of `FINAL_UNSIGNED` or any publication receipt.

Only protected `release-publish.yml` may obtain GitHub OIDC and external write
permissions after the applicable channel-specific GO token. It signs the
canonical in-toto
`PublicationAuthorizationV1`, which binds the unsigned root, intent, A7 event,
precomputed tag object, legal disposition and ordered destinations. It then
validates exact repository/workflow/ref/SHA/environment identity plus numeric
repository and owner OIDs and publishes byte-identical subjects without build
or repack. GitHub attestations are supplemental, never the portable root.

The public signed receipt binds only prior immutable subjects and never hashes
an archive object that embeds that receipt. WORM/archive acknowledgements are a
separately hashed `PublicReceiptArchiveBindingV1` sidecar. The exhaustive
credential profiles are AWS evidence archive, AWS publication archive,
job-scoped GitHub token, main-repository App, tap App and Sigstore OIDC. The
independent verifier is credential-free. A reusable workflow receives at most
the caller permission ceiling and cannot elevate it.

Cosign 3.1.1 asset SHA-256 is
`ae1ecd212663f3693ad9edf8b1a183900c9a52d3155ba6e354237f9a0f6463fc`.
The audit trusted-root SHA-256 is
`6494e21ea73fa7ee769f85f57d5a3e6a08725eae1e38c755fc3517c9e6bc0b66`,
TUF root version 15, expiring 2026-11-20. Candidate preparation refreshes it
only through the embedded-root TUF chain; an accepted refresh invalidates all
dependent evidence.
The separate installer trust-root preimage digest is
`5a0475383d1264dca51f0a18dd22e2f91585b7ed7febf49b2c5c803c58660f9d`;
candidate, archive and download channels cannot replace it.

- ABI/layout: release root is at most 1 MiB and 128 flat unique ASCII subjects;
  each subject is at most 2 GiB and the set at most 4 GiB. It binds exact
  version/source, bytes, tools, Actions, images, policies, decisions, SBOM,
  provenance, license report, OCI and formula.
- Authorization: the four ordered byte subjects are `release-root.json`,
  `publication-intent.json`, the exact annotated Git tag object and the sealed
  OCI manifest. Predicate rows are exactly `github_release`, `ghcr_oci`,
  `homebrew_tap` and `sigstore_bundle`, each with an execution-profile hash.
  GHCR upload and first-public visibility are separate capabilities; a private
  upload cannot satisfy the public-publication state.
- Ownership/lifecycle: unprivileged prover owns unsigned bytes; protected
  `release-rc` or `release-final` publisher receives job-scoped write/OIDC only
  after the applicable A7-RC/A7-FINAL token; an independent consumer owns
  remote verification.
- Failure: identity, root, subject, SBOM/provenance/license, archive preflight or
  destination mismatch rejects before mutation. Partial publication is retained
  and resumed only with the identical transaction digest. V1-145 is the sole
  online `publication_complete` verifier and sole producer of
  `ReleasePublicProjectionV1`; V1-146 consumes that projection offline as
  `CONSISTENT` or `INCONSISTENT` and cannot reinterpret an upload as completed
  publication.
- Concurrency: one publisher per repository/channel/version; no cancellation,
  clobber or replacement after the first external mutation.
- Limits: binary/source archives have at most 512/65,536 entries,
  path depth 16/32, 240-byte UTF-8 paths, 256 MiB per regular file,
  1 GiB/8 GiB expanded bytes and 512 MiB/2 GiB compressed bytes. Installer
  uses descriptor-relative no-follow staging, fsync and atomic rename. A
  canonical compressed archive object is at most 4 GiB and uses one conditional
  put; multipart upload is forbidden.
- Packaging: one pinned Go archive producer and one pinned Go OCI-layout
  producer create deterministic subjects; Docker, BuildKit and buildx are not
  canonical producers. OCI runs as UID/GID 65532 and has only the semantic
  version tag, never `latest`, `v1` or `v1.0`. The Linux-only binary formula
  has no `head` or mutable Go dependency; RC never mutates the tap, and final
  updates it last by exact-parent fast-forward only. Installer trust is anchored
  in an independent root rather than the download channel.
- Migration: split workflows; implement release-root/SBOM/provenance/license
  validators; replace shell extraction with a static installer; rebuild all
  package lanes against one unsigned root; validate signing policy with checked
  offline conformance vectors.
- Compatibility: v0.4 packages/checksums remain historical and cannot promote.
  No existing workflow output can be restamped as a v1 signed root.
- Negative tests: dirty binary with clean source, subject substitution, stale
  ABI/schema/tool/root, wrong OIDC identity, missing Rekor inclusion, public
  signing before the applicable A7-RC/A7-FINAL token, archive traversal/link/
  device/duplicate/bomb, partial
  install, root/mutable OCI, formula rebuild, publish rebuild or clobber.
- Evidence: V1-104, V1-115, V1-120..124 and candidate/final publish tasks.
- Rejected alternatives: checksum-only trust lacks an independent root;
  long-lived keys create custody and rotation risk; GitHub-only attestations are
  capability-dependent and weak offline; per-artifact signing permits an
  incomplete-set substitution.
- Residual risk: protected environments, credentials, actual legal approval,
  cross-host reproducibility and public signing are future external evidence,
  not open technical choices.

## TD-014 — Typed scope/path governance, DAG and internal review

- Status: `DECIDED`.
- Decision authority: `user-delegated autonomous technical adjudication by
  GPT-5.6 Sol Ultra`.
- Problem: Markdown substring validators require false approvals, current and
  historical manifests conflict, canonical aliases drift, one global sequence
  blocks safe work and reviewer identity is ambiguous.
- Current observed state: verify-docs expects `Status: approved`; historical
  candidate manifest is stale yet consumed; many root/nested path pairs differ;
  current target/callable facts conflict with scope prose.
- Hard constraints: full A0 set equality, one canonical live path, generated
  projections, acyclic deterministic scheduling, structured agent reviews and
  no technical human gate.
- Affected modules: scope/path schemas, current/candidate manifests, docs and
  validators, all task/evidence dependencies, review/rebuttal records.
- Source digests:
  `.workflow/tetra-v1-roadmap-ultra-rearchitecture/task-graph.json` =
  `4010cec8b34f74890bcbe27e19f4004ac04a2160fe1d7fb90c3650dd031b15bf`;
  `docs/contracts/release/v1-roadmap-legacy-task-map.v1.json` =
  `4ba1cd4f512a9d109c4e0b9f3e2466d60837ad4a9b6bb714bae46d3415f1db7b`;
  `.workflow/tetra-v1-roadmap-ultra-rearchitecture/render_roadmap.py` =
  `d4557958aca037514dffb7be008edef43c7c5f71f836809f52ec88cc5345fdc8`;
  `.workflow/tetra-v1-roadmap-ultra-rearchitecture/proof_model.py` =
  `f4f3d54d5d3a7991e44dac8b0deb83ac2648794780a145de2989f35364479b45`;
  `.workflow/tetra-v1-roadmap-ultra-rearchitecture/results/P13-docs-manifest-scope.md` =
  `c84051e90ee258718e256c4148d4e49afea8f496e10a486d122ce44280ca1ce5`.
- Reviewers: `/root/p02_roadmap_dag`, `/root/p13_docs_manifest_scope`,
  `/root/p14_adversarial_architecture` and `/root/p15_feasibility`.

### Alternatives and weighted matrix

Weights are semantic truth 25, scope fidelity 20, deterministic scheduling 20,
machine proof 15, review independence 10 and migration 10.

| Alternative | Truth | Scope | DAG | Proof | Review | Migrate | Total |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Markdown/substrings plus global sequence | 8 | 10 | 5 | 4 | 4 | 8 | 39 |
| Code registry as sole product scope | 18 | 8 | 12 | 11 | 6 | 7 | 62 |
| Typed scope/path contracts plus DAG | 25 | 20 | 20 | 15 | 10 | 8 | **98** |

The dependent-digest ownership alternatives are independently adjudicated:

| Alternative | Correct | Acyclic | Byte proof | Fail closed | Total / 100 |
| --- | ---: | ---: | ---: | ---: | ---: |
| Iterate generated digest rows to convergence | 4 | 0 | 4 | 0 | 8 |
| Store placeholder generated digests | 2 | 10 | 0 | 2 | 14 |
| Source-only decisions; outputs in outer receipts | 30 | 25 | 25 | 20 | **100** |

### Selected design and invariants

`docs/contracts/release/v1-scope.v1.json` is authoritative future v1 product
scope across all domains. Code registries are current implementation facts.
The decision ledger owns architecture. `docs/generated/manifest.json` is the
generated current-state projection. Candidate manifest is report-local,
fresh, content-addressed and same-source. Historical manifests are explicitly
non-promotable.

`docs/contracts/release/canonical-paths.v1.json` assigns every alias exactly one
disposition: canonical, historical, generated or external. A live caller may
reference only canonical/generated paths; deletion requires zero-live-caller
proof. Parser caps are 8 MiB input, 4,096 rows, 256 references/row, path length
1,024 and JSON depth 32; traversal, absolute unregistered aliases and symlink
promotion reject.

Decision source-digest rows bind only independent authoring inputs. None of the
sixteen generated transaction outputs, a path alias to one, or a digest derived
from one is a causal input to its own generation. Exact generated byte digests
belong to the terminal generation manifest and the create-once outer acceptance
receipt. Iterative convergence is rejected because a cryptographic self-cycle
need not have a fixed point; placeholders are rejected because they do not
authenticate bytes.

The implementation graph has 140 product tasks and 306 product hard edges.
Six bootstrap tasks and five bootstrap edges plus one boundary yield 146
unified tasks and 312 unified hard edges. Topological validation has zero
cycles, missing predecessors and forward-barrier contradictions. A task is
ready when every hard predecessor is DONE, decisions are DECIDED, inputs match
and evidence is current. Ready order is `(barrier, lane_rank, task_id)` using
the explicit 105-name lane array whose compact-JSON SHA-256 is
`84ab162022cdf310c2711af7f801965a76acc0b06e2495c2a16b087cd91ed3b2`.
The array, in authority order, is:

```text
actor-adversarial, actor-app, actor-benchmark, actor-broker-substrate,
actor-core, actor-gate, actor-governance, actor-hardware-evidence,
actor-integration, actor-io, actor-language-abi, actor-network,
actor-program-dispatch, actor-program-registry, actor-remote-contract,
actor-remote-go, actor-remote-python, actor-remote-semantics,
actor-remote-verification, actor-scheduler-queue, actor-scheduler-runtime,
actor-security, actor-state, actor-structured-compiler,
actor-structured-contract, actor-structured-integration,
actor-structured-kernel, actor-structured-runtime, actor-supervision,
actor-supervision-local, actor-wire, compiler, compiler-final,
compiler-frontend, compiler-object-format, compiler-runtime,
compiler-safety, compiler-semantics, docs, evidence, evidence-ci,
evidence-data, external-ci-capability, external-evidence-archive,
external-final-gate, external-final-publish, external-rc-gate,
external-rc-publish, external-surface-capability, final,
final-verification, governance, integration, kernel-control-seal,
kernel-core, kernel-final, kernel-integration, kernel-linux-x64-substrate,
kernel-memory, kernel-surface, memory, memory-abi, memory-evidence,
memory-import, memory-integration, memory-language, memory-metadata,
memory-runtime, package-archive, package-brew, package-integration,
package-oci, package-review, quality-performance, quality-review,
quality-security, quality-security-trust, quality-supply,
quality-toolchain, rc, security-seccomp-compiler, security-trace-boot,
security-trace-build, surface, surface-environment, surface-final,
surface-import, surface-orca, surface-renderer, surface-text-core,
surface-text-data, surface-text-evidence, surface-text-input,
surface-text-render, surface-web, tooling-cli, tooling-docs, tooling-eco,
tooling-lsp, tooling-stdlib, tooling-targets, source-capture,
bootstrap-host-qualification, native-capsule, actor-terminal-proof
```

Scan the complete READY set and dispatch the first four nonconflicting tasks;
never stop at the first conflict. Barriers are priorities, not global epochs.
A task failure closes descendants only. Empty ready set before completion is
`DAG_DEADLOCK`, not a user question.

- ABI/layout: versioned JSON scope/path/task/evidence schemas with exact set
  equality and normalized IDs/paths.
- Ownership: scope council owns product rows; code generators own current
  projections; DAG scheduler owns state transitions; reviewers own only their
  agent-ID-attributed finding records.
- Failure: duplicate/missing scope ID, live historical alias, stale manifest,
  short SHA, cycle, forward barrier, conflicting write set or unresolved P0/P1
  fails closed.
- Concurrency: primary authors are independent; cross-review precedes rebuttal;
  root adjudication precedes integration; two fresh final reviewers and a
  separate final red team close the workflow.
- Limits: structured findings only, no raw transcripts; bounded parser and
  report sizes; at most one in-progress task per conflicting integration lock.
- Migration: add typed schemas/validators, migrate callers, archive aliases,
  generate projections, then remove weak substring and dual-manifest rules.
- Compatibility: `DECIDED` is never human approval; agent IDs are never human
  signatures; historical bytes remain preserved by digest.
- Negative tests: false `approved`, missing authority, duplicate scope, current
  as required-v1 substitution, live old alias, stale manifest, short SHA,
  task cycle/deadlock, lexical-lane substitution, barrier-as-epoch, truncated
  READY scan, reviewer self-approval and user-decision dependency.
- Evidence: V1-000..003, V1-030, V1-110..113, workflow coverage/DAG validators
  and final independent reviews.
- Rejected alternatives: Markdown substring logic permits false approvals and
  path drift; code-only scope silently narrows future A0; global order blocks
  useful independent work.
- Residual risk: dynamic Markdown links need the full path-graph validator;
  until implemented, unregistered links fail candidate promotion.

## Historical record — superseded TD-015 intermediate execution design

- Status: `REJECTED`.
- Superseded by: `TD-015`, `TD-015-OC`, `TD-015-PROOF` and
  `ADR-ROADMAP-16-OUTPUT-TRANSACTION-V1`.
- Historical scope: this section preserves the rejected 120-task,
  fourteen-output intermediate design for provenance only. None of its counts,
  projection rules or failure campaigns is a current contract.
- Decision authority: `user-delegated autonomous technical adjudication by
  GPT-5.6 Sol Ultra`.
- Problem: an implementation agent needs one deterministic execution order,
  isolated evidence roles, bounded resources and a non-self-referential plan
  authority. P39 originally also required the complete executor to be built in
  this architecture-authoring turn, which conflicts with the explicit scope.
- Current observed state: the product graph has been migrated directly to 120
  tasks and 238 hard edges; the six-node bootstrap lane is explicit in the
  editable graph; V1 renderer/validator bytes still require the V2 authority
  migration before canonical publication.
- Hard constraints: source zero-write, no future receipt in static plan, one
  scheduler owner, two independent claim engines, pointer-last publication,
  closed schemas, exact failure codes, deterministic recovery and no user
  technical gate.
- Affected modules: editable/canonical graph, renderer, staged validator,
  authority registry, proof modules, invalidation DAG, task I/O, coverage,
  execution schemas and all runtime receipt consumers.
- Source digests:
  - P39 =
    `0a259068d49fe3972b8580f6d82c42948f04644ee294c6aa3309a39fbac762fa`;
  - P40 =
    `50691fff61d2f5ad02e35cf13a30658c73e9f0c25cbee914cb506313d55976b3`;
  - P41 =
    `259b7a2cf82c7b30c435dce90e14b8f43e518fc601d49a862884927966b3ac78`;
  - P43 =
    `cc07088117c0c3040649971f6eef69ec84bf3aadd13d141c57d070ffdfce5191`;
  - P44 =
    `f1c8b227cc15f2764174196a04b3b4084200b93cb364adfb3df24955621ea72c`;
  - P45 =
    `ce6feba83095ae61e1b214f8bcf185192e9365924beaeb6f62e0fe26168c7894`;
  - P42 review =
    `3e0d1563e9abfb4e06ccaf2b74d2b12b3e37dbb41927b6705515f6ece06f0b1a`.
- Reviewers: `/root/execution_contract_redteam`,
  `/root/workflow_kernel_preflight`, `/root/workflow_scope_arbiter` and
  `/root/execution_contract_architect/wk_exe_01_schema_review`.

### Alternatives and weighted matrix

Weights are correctness 30, security 22, full-v1 semantics 16, single-owner
lifecycle 12, boundedness 9, verification 7 and scope fidelity 4.

| Alternative | C | S | V1 | Owner | Bound | Verify | Scope | Total |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Prose scheduler and ambient tools | 2 | 1 | 3 | 1 | 1 | 1 | 5 | 178 |
| Build the complete executor in this turn | 3 | 3 | 5 | 5 | 4 | 4 | 1 | 364 |
| Exact bootstrap lane plus staged authority | 5 | 5 | 5 | 5 | 5 | 4 | 5 | **493** |

### Selected design and invariants

The roadmap has two explicit topology domains:

```text
bootstrap: WK-EXE-01 -> 02 -> 03 -> 04 -> 05 -> 06
boundary:  WK-EXE-06 -> V1-000
product:   120 tasks, 238 hard edges, 3 conditional edges
unified:   126 nodes, 244 hard edges, zero cycles
```

WK-EXE-03 may prepare Engine A and Engine B concurrently after WK-EXE-01, but
its integrated acceptance waits for WK-EXE-02. The static plan contains
`BootstrapBuildPolicyV1`, exact task definitions, schema/tool producer
predicates and limits. `BootstrapTrustBundleV1` is the runtime result of
WK-EXE-06. `ExecutionGenerationV1` binds it before V1-000; the static roadmap
is not rerendered for a runtime receipt.

The authoring turn owns only the trustworthy roadmap-authority producer:
fourteen outputs, a copied validation root, descriptor-relative staged
validation, complete negative fixtures and pointer-last recovery. It does not
claim that controller, scheduler, engines, broker, proxy, capsule or runtime
trust evidence already exists. Every such implementation path is typed `New`
and names its exact WK producer.

`RoadmapPlanAuthorityV2` uses P40 projection. Outputs 01–13 appear in fixed
order. Output 03 is strict-parsed, its sole top-level derived plan field is
removed and the remainder is RFC 8785 canonicalized. All other rows use exact
bytes. Output 14 is excluded. The plan root is domain-separated and every row
is path/length/digest framed. Reinserting the plan digest must reproduce the
same root before output 14 is built.

All semantic unsigned-64 JSON values use P41 canonical decimal strings with
checked range through `18446744073709551615`; binary preimages use `u64be`.
Numeric coercion, signs, exponents and leading zeros reject.

Resource profiles use P44 `per_process_nofile` and checked
`fd_upper_bound = pids * per_process_nofile`:

| Profile | pids | nofile/process | task FD upper bound |
| --- | ---: | ---: | ---: |
| standard | 256 | 512 | 131072 |
| campaign | 512 | 1024 | 524288 |
| external-publication | 256 | 512 | 131072 |

Publication attempt identity uses P45:

```text
SHA256("tetra-publication-attempt-v1\0" || channel_u8 ||
       intent_sha256_raw32 || intent_nonce_raw32 ||
       execution_generation_id_raw32)
```

`channel_u8` is RC zero or FINAL one. The exact preimage is 126 bytes.

- Ownership/lifecycle: roadmap author owns static policy and plan bytes; future
  implementation agent owns WK execution; scheduler owns attempts and leases;
  candidates, capture producer, Engine A, Engine B and seal verifier have
  disjoint roots and executable identities.
- ABI/layout: versioned closed schemas, explicit numeric enums, framed paths,
  P41 unsigned-64 strings, P40 plan projection and exactly one typed generation
  pointer.
- Failure: schema drift, future static value, source write, capability loss,
  proof divergence, stale receipt, resource overflow, context mismatch or
  pointer-order failure preserves prior complete authority and performs no
  external mutation.
- Concurrency: at most four product worktrees; per-round boot-bound leases;
  integration order is `(barrier, lane_rank, task_id)`; stale descendants never
  remain fresh; terminal non-GO publication attempts leave no publisher pending.
- Limits: P39 D03–D16 limits plus P44 FD limits are exact. No parser allocates
  before count, byte, path or arithmetic validation.
- Migration: schemas first; direct unified graph; registry/proof/invalidation
  authorities; fourteen-output renderer; FD staged validator; one protected
  pointer-last generation; then independent final review.
- Compatibility: V1 eleven-output journals, 118-task editable graphs, untagged
  generations, numeric full-range unsigned-64 values, unframed attempt IDs and
  source-owned Git worktrees cannot satisfy V2 authority.
- Negative tests: every P38 finding; P40 row/projection mutations; P41 lexical
  and overflow vectors; P43 missing/reordered bootstrap nodes; P44 limit and
  overflow cases; P45 channel/width/nonce reuse; all 45 exception checkpoints,
  29 precommit deaths and the separate post-pointer death.
- Evidence gates: both engines agree; graph/count/set equality; legacy 100-task
  replay; authority registry closure; copied-root double inventory; pointer-last
  reread; protected-overlay equality; two non-author reviews and final red team.
- Rejected alternatives: prose lacks enforceability; a current full executor
  substitutes a new implementation project for roadmap authoring; a half-kernel
  creates false assurance; future runtime values in static plan create cycles.
- Residual risk: a future execution host may lack cgroup or project-quota
  enforcement. It returns a closed capability failure; no weaker mode is used.
- Change control: changing topology counts, schema, projection, unsigned-64
  codec, resource profiles, attempt preimage, tool capsule or bootstrap boundary
  creates a new plan generation and invalidates all dependent evidence.

## TD-015 — Autonomous roadmap proof, output authority and publication transaction

- Status: `DECIDED`.
- Decision authority: `user-delegated autonomous technical adjudication by
  GPT-5.6 Sol Ultra`.
- Claim scope: `ARCHITECTURE_ONLY`.
- Problem: close every task-output, proof, publication-effect and transaction
  meaning without implementation-agent invention.
- Current observed state: the successor graph is 140 product plus six bootstrap
  tasks with 312 unified hard edges; the predecessor partial output design is
  rejected.
- Hard constraints: exact source ownership, two independent proof engines,
  bounded fail-closed parsing and pointer-last atomic publication.
- Affected modules/contracts: task I/O, proof, cases, evidence, invalidation,
  output sources, execution schemas, renderer, validator and receipts.
- Causal source digests: editable task graph
  `4010cec8b34f74890bcbe27e19f4004ac04a2160fe1d7fb90c3650dd031b15bf`;
  renderer
  `ba964d52a710eb49104c04742f2c823c381b245aea8e95dec814b1f405e551b3`;
  proof model
  `73a6aefb56eb0047a0197b85ebd840422f5605a9446d796573f22070313de48f`;
  P182
  `5ab1c4f763b55739fa286d338a6000c3b010bd2e4c5308a879192d165d0f5aea`;
  P197
  `d04a08a0bad24a91bdcbd8dce67ee118025e698e6415b213c93bbaebb8d35abb`.
  Generated catalogs, projections, schemas, reports and manifests are terminal
  generation outputs and are deliberately not causal source-digest rows.
- Reviewers: `/root/p145_typed_proof_contract_reviewer`,
  `/root/p155_execution_schema_v3`, `/root/p162_output_authority_redteam` and
  `/root/p163_output_catalog_adjudication_retry`.
- Resource limits: 1,242 local rows, 427 JSON resolutions, eighteen effects,
  1,260 complete rows, 146 proof contracts and sixteen transaction outputs.
- Concurrency/memory ordering: immutable descriptor capture, disjoint proof
  processes, durable journal ordering and output-sixteen linearization.
- Migration: replace partial sources and predecessor receipts in one versioned
  sixteen-output generation.
- Compatibility: historical partial catalogs and fourteen- or fifteen-output
  transactions are readable provenance but promotion-ineligible.
- Negative tests: coherent kind, resolver, effect, proof, receipt and crash
  substitutions must reject independently.
- Evidence gates: exact counts and digests, two proof-engine agreement, two
  identical private renders and complete all-old/all-new recovery.
- Rejected alternatives: suffix inference, self-certifying projection and one
  proof engine fail the delegated correctness order.
- Residual risk: shared specification defects and future platform drift require
  versioned successors and full evidence invalidation.

This decision is an internal technical adjudication. It is not a human
signature, legal approval, credential grant, RC publication or final
publication authorization.

### Problem

The implementation agent needs one deterministic, complete and executable
meaning for every task output and every `Done when` claim. The rejected
intermediate design left ordinary output content implicit, let generated data
certify its own semantics, used only partial JSON resolution, omitted remote
publication effects and described a predecessor transaction with fewer than
the current sixteen outputs. Those gaps would force the implementation agent
to invent architecture or accept false evidence.

### Current observed state

The current source graph contains 140 product tasks, six bootstrap tasks, 306
product hard edges, five bootstrap hard edges, one bootstrap-to-product edge
and three conditional publication edges. The unified hard-edge count is 312
and topological validation has zero cycles, missing predecessors and forward
barrier contradictions.

Task I/O declares 1,242 local outputs and eighteen external publication
effects. The proof profile contains 34 nominally typed opcodes, twelve
predicate modules, nineteen mutation operators, nine exit classes, fifteen
diagnostics and seven rollback profiles. P155 and P162 rejected the partial
output design. P163 independently selected the full source-catalog hybrid;
TD-003B, TD-008C and TD-010C/D/E then added the exact successor rows.

### Hard constraints

1. Task I/O alone owns topology, access, producer and lifecycle.
2. Source authorities, not filename inference, own content semantics.
3. Every JSON-bearing output has one executable nominal resolution.
4. Every publication effect binds its destination, sequence and receipt chain.
5. One proof registry owns all 146 task contracts.
6. Python and Go proof engines are independently implemented and agree on
   exact bytes.
7. The generated registry is a projection and cannot certify its own inputs.
8. The transaction has sixteen outputs: fifteen projected content outputs and
   one terminal pointer.
9. Every limit rejects before allocation, execution or external mutation.
10. Technical disagreement fails closed and never becomes a user question.

### Affected modules and contracts

- the product and bootstrap dependency graph;
- task I/O, evidence, invalidation and proof authorities;
- the local output catalog, JSON resolver and publication-effect authorities;
- the generated output-content registry;
- execution-kernel and execution-receipt schemas;
- the staged renderer and independent validator;
- the typed proof and output-content architecture documents; and
- the sixteen-output publication transaction and recovery journal.

### Alternatives and weighted matrix

Weights are correctness 25, security 20, full-v1 semantics 15, single
ownership 10, boundedness 10, machine verification 10, performance 4,
maintainability 4 and implementation cost 2. Scores are 1 through 5; maximum
is 500.

| Alternative | C | S | V1 | Own | Bnd | Proof | Perf | Maint | Cost | Total |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| A. Prose and suffix inference | 1 | 1 | 2 | 1 | 3 | 1 | 5 | 2 | 5 | 163 |
| B. Generated registry as authority | 4 | 4 | 3 | 2 | 4 | 3 | 5 | 3 | 3 | 353 |
| C. Full catalog, one proof engine | 4 | 4 | 5 | 4 | 5 | 3 | 4 | 4 | 3 | 413 |
| D. Full sources and two proof engines | 5 | 5 | 5 | 5 | 5 | 5 | 4 | 4 | 2 | **486** |

Alternative D is selected. It is not the shortest implementation, but it is
the only option that closes content, proof, publication and recovery authority
without circular self-attestation.

### Selected design and invariants

Three immutable source authorities are joined to task I/O by exact
`(task_id, locator)` keys:

1. a 1,242-row local output catalog;
2. a 427-row JSON-resolution authority; and
3. an eighteen-row publication-effect authority.

The renderer projects 1,260 output-content rows, builds one 146-contract proof
registry and materializes the exact universal mutation cases. Independent
Python and Go engines reconstruct semantic preimages and case bytes without
importing renderer code. Every task aggregate binds both engine verdicts;
product tasks additionally bind their task-domain validator.

The publication transaction stages fifteen content outputs under one journal.
After independent validation and durable replacement of every content output,
it installs output sixteen, the generation manifest, as the sole
linearization point. No generated content row includes the terminal pointer in
its own plan-authority projection.

### Exact invariants

1. Graph counts are product `140/306`, bootstrap `6/5`, unified `146/312`,
   conditional `3` and cycles `0`.
2. Local content counts are 553 `BYTES`, 281 `JSON`, 146
   `EVIDENCE_ENVELOPE` and 262 `TREE`.
3. JSON resolutions are 146 envelope, 77 Draft 2020-12 schema-document, five
   bootstrap-kernel and 199 product-domain rows.
4. Publication effects are exactly nine RC and nine final ordered commits.
5. Complete output rows are exactly `1242 + 18 = 1260`.
6. Proof contracts are exactly 140 product plus six bootstrap.
7. The proof VM has exactly 34 nominal opcode signatures and ends every valid
   program with one terminal `RETURN` over one `VERDICT`.
8. JSON syntax and nominal JSON resolution are distinct predicates.
9. Every declared output has one content producer and one output claim.
10. Receipt counts are exactly `transaction_output_count = 16`,
    `projected_content_output_count = 15` and
    `terminal_pointer_output_count = 1`.
11. The generation manifest is output sixteen and publishes last.
12. A source, schema, ABI, producer or runtime change invalidates every
    dependent proof and release-evidence descendant.

### Ownership and lifecycle

Architecture councils own the versioned source authorities. Task owners own
implementation bytes but cannot classify or validate their own output by
assertion. The renderer owns only private construction. The independent
validator owns staged admission. Proof Engine A, Proof Engine B and product
domain validators have disjoint executable identities and roots. The
transaction coordinator alone owns the journal, replacement order and terminal
pointer.

Lifecycle is immutable source capture, closed-schema validation, exact joins,
proof/case expansion, private staging, copied-root validation, durable journal,
fifteen ordered content replacements, terminal pointer replacement and
post-publication reread. A failed generation never becomes current.

### ABI/data layout

All authority documents are closed Draft 2020-12 JSON schemas with duplicate
key rejection and bounded UTF-8 fields. Semantic unsigned 64-bit values use
canonical checked decimal strings; digest preimages use explicit domains,
length framing and raw 32-byte SHA-256 values.

The local catalog row is
`task_id, locator, locator_kind, content_contract_kind, schema_id`. The
generated row adds `json_resolution` and `external_effect_binding`. A proof
reference is exactly task ID, semantic digest, proof digest, case count and
case digest. The stage-copy receipt exposes the three separate output counts;
no predecessor alias is accepted.

### Failure behavior

Malformed JSON, duplicate keys, unresolved schemas, missing or extra joins,
content-kind substitution, producer mismatch, destination retarget, proof
divergence, stale digest, limit overflow, journal mismatch or replacement-order
violation aborts before terminal publication. Before the first authenticated
remote commit, external failure proves zero remote writes. After such a commit,
destructive rollback is forbidden; recovery resumes only the identical
transaction with fresh authorization and full readback.

### Concurrency and memory ordering

Source capture is descriptor-relative and immutable. Model construction is
pure and generation-local. Parallel proof engines share no process, source
library or verdict channel. Product tasks may run in the dependency DAG's
maximal conflict-free ready prefix; integration order is
`(barrier, lane_rank, task_id)`.

Journal bytes and directory metadata are synchronized before each canonical
replacement. Output sixteen is replaced only after all fifteen content outputs
are durable and independently reread. This pointer replacement is the sole
publication linearization point; there is no hidden CPU-atomic ABI.

### Resource limits

- authority rows: 1,242 local, 427 resolutions and eighteen effects;
- complete rows: 1,260;
- tasks: 146;
- local transaction outputs: sixteen;
- locator length: at most 8,192 bytes;
- schema and resolver identifiers: at most 4,096 bytes;
- parser input: at most 8 MiB unless a narrower schema bound applies;
- parser nesting: at most 32; and
- every collection, product and arithmetic operation checks its bound before
  allocation.

### Migration path

1. Reject and retain the predecessor 120-task/fourteen-output design only as
   historical provenance.
2. Install the three full source authorities and their closed schemas.
3. Project and independently validate all 1,260 content rows.
4. rebuild the 34-opcode proof registry and all 146 proof contracts;
5. rebuild cases, evidence, invalidation and decision projections;
6. migrate receipts and journals to explicit `16/15/1` counts; and
7. publish one new generation only after two identical private renders and the
   full crash/recovery campaign.

### Compatibility boundary

There is no live compatibility alias for partial catalogs, suffix inference,
generic JSON schema IDs, fourteen- or fifteen-output transactions, numeric
full-range unsigned-64 values, untagged generations or producer-authored proof
verdicts. Historical artifacts remain readable as provenance but are
promotion-ineligible.

### Negative tests

The independent suites reject every omission, insertion, duplicate, reorder,
kind swap, schema swap, task-I/O retarget, suffix fallback, resolver-role swap,
destination or sequence retarget, receipt reuse, capability redistribution,
proof-engine alias, self-verdict, stale ABI object, shared case expander,
transaction-count alias and early pointer publication.

The recovery corpus kills all 51 exception checkpoints, 33 pre-pointer crash
positions and the separate post-pointer position. Every outcome must be
provably all-old or all-new; mixed authority is forbidden.

### Evidence gates

1. All source authorities and schemas validate independently.
2. Source and validator raw SHA-256 values agree.
3. Exact task, edge, output, resolver, effect and proof counts agree.
4. Python and Go produce the same 34-opcode profile digest and case bytes.
5. Every coherent negative mutation fails with the expected diagnostic.
6. Two private renders are byte-identical.
7. The copied-root staged validator observes exactly sixteen outputs.
8. All 85 recovery fault positions preserve all-old or all-new state.
9. Two non-author final reviews and one separate final red team report zero
   unresolved P0/P1 findings.
10. Canonical mutation occurs only after every preceding gate succeeds.

### Rejected alternatives

Prose and suffix inference are rejected because rename and interpretation
change semantics. A generated registry as authority is rejected because a
projection would certify its own inputs. A single proof engine is rejected
because one defect could author and accept the same false result. A monolithic
global sequence is rejected because it blocks safe independent work without
improving correctness.

### Residual risks

Shared specification defects, future platform API changes and SHA-256 trust
remain residual risks. Versioned successors, distinct implementations, golden
preimages, exact digest pins, bounded parsers and quiet-snapshot adversarial
replay contain them. None remains an implementation-agent design choice.

### Independent reviewer agent IDs

- `/root/p145_typed_proof_contract_reviewer`;
- `/root/p155_execution_schema_v3`;
- `/root/p162_output_authority_redteam`; and
- `/root/p163_output_catalog_adjudication_retry`.

These are internal swarm reviewers, not human signers.

- Source digests:
  - `docs/architecture/roadmap_typed_proof_v1.md` =
    `9826aae64681f2722d4ce3a9eb265c2e89a7dbb08084df01ac3e03080dde64c0`;
  - `docs/architecture/roadmap_output_content_authority_v1.md` =
    `74e2ab78f87538687330d70fd3560fadcb30513bee49c5298ed93570984fbe5f`;
  - `docs/architecture/authority_block_registry_v1.md` =
    `e46cd98bb08f76b31f50befaf8a186832ec312b277a625df081ebff0bb8121ee`;
  - `.workflow/tetra-v1-roadmap-ultra-rearchitecture/decisions/`
    `ADR-ROADMAP-16-OUTPUT-TRANSACTION-V1.md` =
    `f91e81be508fb3563bd907669ceea1bb799ebcd9f542cb488ad8969913d17f07`.

### Source digests

- editable task graph:
  `4010cec8b34f74890bcbe27e19f4004ac04a2160fe1d7fb90c3650dd031b15bf`;
- renderer:
  `c099f6cba2bdb6c491b1de303bad127cacae96291a7a166fe9f1194d29c1069e`;
- independent proof model:
  `73a6aefb56eb0047a0197b85ebd840422f5605a9446d796573f22070313de48f`;
- lane-order compact-JSON semantic digest:
  `84ab162022cdf310c2711af7f801965a76acc0b06e2495c2a16b087cd91ed3b2`;
- P155 cross-review:
  `456a2e818aee50732eddc62ef7a8b0abf22da755faa7b8fbdc2e2b2a528b2917`;
- P162 adversarial review:
  `d29eac2f55e458081fdc7a795f34807c2ae8be92d5dcdf84c633c6bfb5a1ad43`;
  and
- P163 independent adjudication:
  `496cac8a0e23e3b2a11464f555d4c05b648312a2c3ee71d02c5b59a49f190ef9`.

### Versioned subordinate decision records

- `TD-015-OC`, status `DECIDED`:
  `docs/architecture/roadmap_output_content_authority_v1.md`;
- `TD-015-PROOF`, status `DECIDED`:
  `docs/architecture/roadmap_typed_proof_v1.md`;
  and
- `ADR-ROADMAP-16-OUTPUT-TRANSACTION-V1`, status `DECIDED`:
  `.workflow/tetra-v1-roadmap-ultra-rearchitecture/decisions/`
  `ADR-ROADMAP-16-OUTPUT-TRANSACTION-V1.md`.

Each subordinate record contains the full problem statement, observed state,
constraints, alternatives, weighted matrix, selected invariants, ownership,
ABI, failure and concurrency behavior, limits, migration, compatibility,
negative tests, evidence gates, rejections, residual risks, reviewer IDs,
source digests and change-control rule. The ledger reference does not weaken
or replace those versioned contracts.

### Change-control rule

Changing any source field, count, ordering rule, opcode signature, nominal
type, resolver, destination, resource limit, digest domain, receipt field,
failure code or publication boundary requires a versioned successor. The
change invalidates every dependent proof, case, evidence, report and release
eligibility row before implementation begins.

## TD-016 — Accepted authoring, materialization and generation-3 cascade

- Status: `DECIDED`.
- Decision ID: `TD-016-GENERATION3-AUTHORITY-CASCADE-V1`.
- Decision authority: `user-delegated autonomous technical adjudication by
  GPT-5.6 Sol Ultra`.
- Problem: accepted generation-3 contracts were not joined to one current
  ledger and authority lineage.
- Current observed state: generation 2 was immutable history while generation
  3 required one atomic, digest-bound current publication.
- Hard constraints: one active authority, forward-only typed successors,
  bounded parsing, registry-last publication and no user technical gate.
- Affected contracts: A8, P219, P224, P245, P258, the authority registry,
  renderer, roadmap projections and release-evidence descendants.
- Source digests:
  - `docs/architecture/roadmap_authoring_toolchain_capsule_v1.md` =
    `4f27e90dd2f9a815e0be89d25218c2b4108dca001aa6f43d7374937dfdbb310f`;
  - `docs/architecture/native_toolchain_capsule_v3.md` =
    `91d26921ffe945ed877abb7f44832d2ccd74a8ac5930880de77a445c14351694`;
  - `docs/architecture/authority_materialization_v3.md` =
    `1629e134384ed2343cbdab978aa5c5881de143e2cd348aac01188445dd38766f`;
  - `.workflow/tetra-v1-roadmap-ultra-rearchitecture/decisions/`
    `P258-topology-proof-v2-renderer-v5-successor.md` =
    `8a350eafd79848deec6a826df721af2e052a61bc65a69b0420028bfebcfa8342`.
- Reviewers: `/root/generation3_current_reconciler` and
  `/root/g3_technical_ledger_reconciler`.
- Selected design summary: typed successors plus atomic generation-3
  publication with registry replacement as the linearization point.
- ABI/layout: 38 ordered targets, one registry-last transaction and exact
  version/digest bindings.
- Ownership and lifecycle: one local publication controller owns staging,
  verification, registry replacement and recovery.
- Concurrency/memory ordering: publication lock acquisition precedes staging;
  registry replacement follows durable target verification.
- Failure behavior: any mismatch retains the predecessor authority and emits
  no promotable successor evidence.
- Resource limits: all rows, bytes, parsers and receipts use frozen bounds.
- Migration: generation 2 remains immutable archive; generation 3 alone is
  current after its acceptance receipt.
- Compatibility: historical field names remain ABI labels, never bridges to
  stale authority values.
- Negative tests: restamp, digest bridge, reordered target, stale schema and
  registry-first mutations reject.
- Evidence gates: two non-author reviews, exact target replay and create-once
  acceptance receipt are required.
- Rejected alternatives: restamping and parallel active authorities are
  rejected.
- Residual risk: future execution evidence remains distinct and cannot be
  inferred from architecture acceptance.

### Problem and current observed state

The accepted A8 V9, Native Toolchain V3 and Materialization V3 contracts were
not joined to the active P219→P224→P245→P258 family in this ledger. That left
old and new authority families looking simultaneously current and allowed a
generated projection or historical report to masquerade as acceptance.

The exact G2 contracts and reviews are now accepted. Four typed successors are
accepted on exact bytes. The local 38-path generation-3 transaction completed
with registry replacement last, and the post-write receipt reread every target.
Generation 2 is an immutable archive, not active authority.

This record proves the local authority generation only. It does not claim a
future P219 execution, H4 instance, P224 implementation, P245 execution, P258
source freeze, renderer generation, CI run, RC/final publication, legal
signature, private-key use or human approval.

### Hard constraints

- Exactly one authority generation is active.
- Every successor is typed and forward-only; restamps and digest bridges fail.
- Canonical G2 bytes bind their exact accepted non-author reviews.
- Registry replacement is the only generation-3 linearization point.
- All resources and parsers are bounded before allocation.
- Generated outputs are never edited by hand.
- Architecture evidence and future instance evidence remain distinct.
- No technical choice or phase transition depends on user approval.

Affected contracts are A8, P219, P224, P245, P258, authority registry/schema,
line-length bindings, 26 architecture documents, renderer, roadmap projections,
technical ledger and every release-evidence descendant.

### Alternatives and weighted matrix

Weights are correctness 30, security 20, complete v1 semantics 15, ownership
10, bounded verification 15 and compatibility 10.

| Alternative | Correct | Secure | v1 | Owner | Verify | Compat | Total |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Restamp predecessor ledger | 1 | 1 | 2 | 2 | 1 | 1 | 135 |
| Keep parallel old/new authority | 2 | 1 | 3 | 1 | 2 | 2 | 195 |
| Typed successors plus atomic G3 | 5 | 5 | 5 | 5 | 5 | 5 | **500** |

The third alternative is selected. Restamping cannot bind changed children;
parallel authority has no unique owner or machine-verifiable current state.

### Selected design and invariants

The selected design is a forward-only typed-successor cascade published by one
atomic generation-3 transaction. Exactly one authority generation is active;
every child version, schema identity, source digest, producer and consumer is
bound before publication; registry replacement is the sole linearization
point; and any mismatch leaves generation 2 active without successor evidence.

### Exact accepted provenance

- repository HEAD:
  `72d0c0f6646b8c0e08b45cac2852f735ffd28a09`;
- A8 V9:
  `4f27e90dd2f9a815e0be89d25218c2b4108dca001aa6f43d7374937dfdbb310f`;
- A8 review P372:
  `2efbc9a5d7ef89d7a585f37fa159250911e03465e79a2cbcaba0cd3284bae211`;
- Native Toolchain V3:
  `91d26921ffe945ed877abb7f44832d2ccd74a8ac5930880de77a445c14351694`;
- Native review P369:
  `d71e3ce44424a0eb437a845f1fd5687f0d022a84dce54ca3b1fd7caf1b5e9aa2`;
- Materialization V3:
  `1629e134384ed2343cbdab978aa5c5881de143e2cd348aac01188445dd38766f`;
- Materialization reviews P373/P377:
  `99f740be89700bb036d0674aa089b1100ac1536de89d77813929462509b0d90b`,
  `a6159bf6fec360621371d723ac409f13311a73f5b86bfc8104807c13eefc131e`;
- exact eight-schema bundle:
  `df768526c4442a3e43789c8629e3288c47049b69c87a9e4c9671ffce834d376e`;
- cascade preflight P375:
  `1a332547b7d282fd25c453fa7069ffff1a32725129d1a117417c85fa8cdd6839`;
- P219 V5:
  `e60684b39a76b5d2379a038417e22b206e1b880615bedf91dd287e0e1d32c104`;
- P224 V5:
  `f3c8380e2298286a6884e1a6d4515c2eaf583477f3d7119bba8d37dc7cc346cb`;
- P245 V9/V7:
  `294ea3facd28976eef090923a5db01b6be61e67ce6328af785b0874513415779`;
- P258 V4/V3/V4:
  `7fce75099a7c6895bdcf2e2ad935ef0df4a8a09bcf5b179b724aed5a9188e07f`;
- exact successor review P388:
  `af201934a4a5208e6f3b9f6ff7a6fa441e89e24e62f545eb8b56dea650bf9b8a`;
- transaction source/test:
  `5cbc7bb794e0eade404ba7efcfa05bab073ec315c1eba5bd25ef28893eda638a`,
  `0a175fe0980c4e4711f0133ee247eedaf89f0a15e9c6e10420aff6f13990d451`;
- transaction repair review P393:
  `17d720bd148510c5e0a713511076168ec48767afb09df62640bcbfe656f2dd98`;
- publication result P392:
  `92c61f7971509e22af60965dfd97e103fd7e72666e5694c9d54860e60d992731`;
- receipt producer:
  `ed3e3e98d159a165ca7956025cd16b5d213edba3cb742ae7881200e32bc0b454`;
- create-once acceptance receipt, 16,440 bytes:
  `6c2842ee5a7d43c642c15154dfa7ab494bb770cfb4b49deb4abffac5413670c2`.

The receipt path is
`.workflow/tetra-v1-roadmap-ultra-rearchitecture/verification/`
`authority-generation3-acceptance.v1.json`. P375 and the receipt freeze target
set `b95568bca21e97c4914a256275b41528debca3b8cc135b35197bcf6104bf5c72`.

### Historical schema-store authority closure

The admitted `P430-R3-P0-13` authority cycle is resolved without changing the
accepted P432 producer inputs. The exact v2 helper remains the immutable
Historical-v5 producer input; the self-contained v3 helper is the only active
Python Historical-v5 consumer. The Go consumer is independently implemented
and proves semantic parity without a Python runtime dependency. P258 remains
the topology authority, but its Sections 10 and 21.7 Historical-v2 consumer
paths are superseded for the active generation by P432 and P434. They remain
historical evidence and are not an alternative active authority.

The compatibility boundary is exact receipt v4, manifest v5, CurrentV2 and
replay-only HistoricalV1. There is no in-place generation selection, dynamic
import fallback, mutable global constructor hook, current-store conversion or
release promotion. Any change to a row below invalidates TD-016, renderer input
closure, all sixteen generated projections and downstream release evidence.

The exact closed source set is:

`.workflow/tetra-v1-roadmap-ultra-rearchitecture/decisions/P432-historical-capture-v5-successor.md`
  =
  `e798bb1df50e20858880c26e5a308ddf003f45a3875ee4423b9d862ce13526d7`;
`.workflow/tetra-v1-roadmap-ultra-rearchitecture/decisions/P434-historical-v5-consumer-successor.md`
  =
  `6b1381346b1028b2a772bcdceb297a3715da0cabdcc0b416f9d1221a56b32365`;
- `.workflow/tetra-v1-roadmap-ultra-rearchitecture/results/P432.md` =
  `679247887942d305a0645f2a87adfb3ef66248fff43161726c62c77de641e898`;
- `.workflow/tetra-v1-roadmap-ultra-rearchitecture/results/P434.md` =
  `fc04b80d36de665f0a90a9ab1c1e30325a9a1f31010ca3b76137d0998d161eae`;
- `.workflow/tetra-v1-roadmap-ultra-rearchitecture/results/P420.md` =
  `b81737836c96a0b1c4c487cd95fff8b7da26c916803b294886145a51d67aa285`;
- `.workflow/tetra-v1-roadmap-ultra-rearchitecture/results/P430.md` =
  `dede839513f1daad22316a9a71cf6d0a83da2114135f6a6194d848f841526a44`;
- `.workflow/tetra-v1-roadmap-ultra-rearchitecture/reviews/P420-nonauthor.md` =
  `2429a7827c37ff39d13dd12bfc95e0295981c8943901f0879b9df8bb86a73694`;
- `.workflow/tetra-v1-roadmap-ultra-rearchitecture/reviews/P434-nonauthor.md` =
  `7097eb3c53e6dfafed1e1be940a01ec30629742465c30e322778a476ef5b03de`;
- `scripts/release/v1_0/roadmap_schema_stores_v2.py` =
  `f8aca13db8a4e3c4268f38f9d6c4fbd61d8819d970e89c2c4ac3e279ea4d8eb7`;
- `scripts/release/v1_0/roadmap_schema_stores_v3.py` =
  `3340a90c3113424a76843c0c789f6c84cb81e3d275eb006ea727106a3d757726`;
- `scripts/release/v1_0/build-roadmap-schema-closure-v5.py` =
  `ae3b4df53a7ab3a4ff6ce1cff34316a4816f1772099b05ebac95d562838dd646`;
- `.workflow/tetra-v1-roadmap-ultra-rearchitecture/tests/test_schema_stores_v2.py`
  =
  `ed9773499609387e1f77bf2f7dd37c63bf863745e32a7da02a28c8bbaa4ffc97`;
- `.workflow/tetra-v1-roadmap-ultra-rearchitecture/tests/test_schema_stores_v3.py`
  =
  `44431666ead379f435dd7be4f3ffecfcc11cf7c374c3a5243aa5ec851fdfa920`;
- `.workflow/tetra-v1-roadmap-ultra-rearchitecture/tests/test_schema_stores_v5.py`
  =
  `38779d2d1d57e5bf56af48a0f4d4d0db794a14b5d4dd1df8bccbfc351b231628`;
- `docs/contracts/release/archive/v1-roadmap-historical-capture-receipt.v4.schema.json`
  =
  `34da4065c8f5202c9493e9078b77e38c242c21d10d0d3f237d55ed6cd92021b4`;
- `docs/contracts/release/archive/v1-roadmap-historical-capture-receipt.v4.json` =
  `ced869944bbd1d1125d8aec16d48328403ce35af860eaa9a5954c2b3cdb66241`;
- `docs/contracts/release/archive/v1-roadmap-historical-schema-store.v5.schema.json`
  =
  `3b0b1987ec3675cfdc2cee71a24704ad5201473ce62f2bba801a683cadbf91e3`;
- `docs/contracts/release/archive/v1-roadmap-historical-schema-store.v5.json` =
  `44f988e355237f7d04a70a11f8830e07364206097c0b46ad949b4165401e9f58`;
- `tools/internal/roadmapschemastore/current_v2.go` =
  `81c5626ecc6a7deadadee8c8ac48816d1e6396449d3f897b5cc0b31ba165ffb2`;
- `tools/internal/roadmapschemastore/historical_v1.go` =
  `acf34fcc8c297c4ee6290bb175d4ba764491d19feccde145c8f28d6b18378839`;
- `tools/internal/roadmapschemastore/retained_root_test.go` =
  `bd988206da1b50bfbbde60f942e7433dd298d88e4a3b5f2cc082d0bba37d5e24`;
- `tools/cmd/replay-roadmap-schema-closure-v2/main.go` =
  `430d0877d1d866eaa04fbe741970603c1ab61f94f80c2b2d0b4f264275b6faaf`;
- `tools/scriptstest/release_v10/roadmap_v2_schema_test.go` =
  `eb6bfe9c51709a711c2173c147a0e606bf464cafc2b031f77fe22b852e9e165c`;
- `tools/scriptstest/release_v10/roadmap_v2_store_separation_test.go` =
  `09fbb8886f8eabdf753439e8cb3ed697472256d93f9f930bc91e05d598e052e6`;
- `tools/scriptstest/release_v10/testdata/roadmap_rfc8785_vectors.v1.json` =
  `2d34f15fa024757c882f1a724c46ae056e3fe48967a399e6c081bbb16993caaa`.

Negative evidence covers in-place v2 retargeting, v2-as-v5 substitution,
missing v3 or independent review, caller-close descriptor reuse, receipt or
schema substitution, omitted Go parity sources and any digest drift. P420 and
P434 are independently accepted; no human approval or external action is
required for this technical closure.

### Frozen versions, counts and ABI

- P219 generation-minus-one and G0 binding are V5; projection is V4.
- P224 projection is V4; architecture and accepted bindings are V5.
- P245 architecture binding is V9; execution projection is V7.
- P258 I0 is V4, final binding is V3 and I5 freeze is V4.
- Generation 3 has 26 documents, 100 live entries, four tombstones, 104 total
  entries and 33 renderer bindings.
- The transaction has exactly 38 ordered targets. Registry is ordinal 38.
- Active registry digest is
  `9eb15407bbe0c70426ea4adcb6943a8a210204f6fa2e7e72115b14540fe07622`.
- Registry-schema digest is
  `c1e7df7135da1c75cfcd0bade7ae8b497c58ba4d799393e3ff5016220f607cda`.
- Historical field spellings remain ABI names only; their typed values advance.

The exact target tuples below are `(role, bytes_u64, sha256)`. Operations are
`INSTALL_NEW_NOREPLACE` for ordinals 1–2 and `EXCHANGE_EXISTING` for 3–38.

1. `docs/contracts/release/archive/v1-authority-block-registry.v1.generation-2.jcs`
   `archive`, `46420`, `a890fbb56e4b486d5374df76957af98826b0965c64dc9c15a3600a796e52a3e3`.
2. `docs/contracts/release/v1-authority-line-length-bindings.v1.json`
   `line-instance`, `741585`, `7ea094ff5a42926088bbafe75a8e1c07e08040778e1782b66f21fe5ecb3bd488`.
3. `docs/architecture/authority_block_registry_v1.md`
   `consumer`, `22599`, `36f794fb96800bb8652f6f277d93dba0bd8cffcec3ea4e4b658572464cf3a7da`.
4. `.workflow/tetra-v1-roadmap-ultra-rearchitecture/render_roadmap.py`
   `consumer`, `1085002`, `623ad58a762c5b3a1b0d118f949e0b630611856a4dec58dc1942b49f23b9a747`.
5. `scripts/release/v1_0/validate-p75-security-contract.py`
   `consumer`, `86103`, `d2fa1ad41e0d5d96df07a742ca26a84f336dfc193dfe32a325908472c19e9a1e`.
6. `tools/cmd/validate/line-length/main.go`
   `consumer`, `28470`, `abd108cedac82db0f6ebe0dc7dfe1d14fec5465a8363883c3a563491dd62b681`.
7. `tools/cmd/validate/line-length/authority_line_bindings.go`
   `consumer`, `82947`, `dd59edd69abb071145aeccfac32bea365ac9b30c62ce4b1f2208dfd6fb10cdb8`.
8. `tools/cmd/validate/line-length/authority_registry_successor.go`
   `consumer`, `4379`, `a0d0fdc02bb1a076696039c2961f647de7d6a8c46b4bae7355df80d12788c1c9`.
9. `tools/scriptstest/release_v10/authority_block_registry_test.go`
   `consumer`, `90910`, `12313573c7349ae3b0939dd4177a8bd73a1df29de1d7ec37d08a446cf90d802b`.
10. `docs/architecture/actor_distribution_v1.md`
    `document`, `188086`, `8c869e4a72a1a4c6fa62d4b8366ca5ce430b6128abfec6268f5f2da278952320`.
11. `docs/architecture/actor_language_api_v1.md`
    `document`, `37145`, `362aab8ec5468c93ecbcbe6bb2334ef78a2d420a0c7d1e30b7c218b67236b3c5`.
12. `docs/architecture/actor_relations_supervision_v1.md`
    `document`, `119299`, `8c8a340297e17f4f5d2c860cab9e3159e5a8ab9ab9ffb65b7cd743882d1fa89c`.
13. `docs/architecture/actor_runtime_integrated_v1.md`
    `document`, `73654`, `018dd2a08f6639a070573efc1dd30762d0c791954fdb5e49cc9d09279b53cf4b`.
14. `docs/architecture/actor_runtime_v1.md`
    `document`, `162160`, `bec6568fff41d7631852b3666cfa4fabe9180c1cad8efb278b479b313255e1d4`.
15. `docs/architecture/actor_structured_scope_v1.md`
    `document`, `95568`, `ea0c66dc30de7f1a0cf291152c554b42fd9b1f75620251d2bc924a67ee624133`.
16. `docs/architecture/actor_task_composite_layout_v1.md`
    `document`, `22249`, `207a1c04266de87d7ffaaca67408ec15b529b5802271d57d307b4c4e2adcce2a`.
17. `docs/architecture/actor_task_entry_abi_v1.md`
    `document`, `63028`, `300e43b0482827ebe2d5d61e262887027cf194f251b77278ed61ce4c1c21dba6`.
18. `docs/architecture/actor_task_program_registry_v1.md`
    `document`, `37349`, `983ebdb59710c5680d5ddf500a08ee8e5f0eba7061c2b3bb2618fb687fe7ba21`.
19. `docs/architecture/actor_wire_v1.md`
    `document`, `42556`, `64813e0010efae705f70d64d29493417ca089fdbbf085ed622226e150bbea5b3`.
20. `docs/architecture/execution_kernel_memrt_binding_v1.md`
    `document`, `257215`, `dd8470cd2dcf73a2abb2142194d1e8691886859cc1edf8282fc3260e69a2602a`.
21. `docs/architecture/execution_kernel_v1.md`
    `document`, `274212`, `5405372f28deaf9d2586e68a702c513303f31384f166bb77f6361774120e7a32`.
22. `docs/architecture/island_runtime_v1.md`
    `document`, `43043`, `00bf3b125aa62c88182b8876ede2a6b0520502498e9767dc3643fafe3c5004ca`.
23. `docs/architecture/memory_language_api_v1.md`
    `document`, `34259`, `e55bef51a2dca982698cf45b44af969565c5e4983dc31b11af73cfdf67801b50`.
24. `docs/architecture/object_contract_digest_table_v1.md`
    `document`, `40167`, `14af07d8a5b6420f7c163f3c49f5157ffff868320bf0359dca02e76583a19063`.
25. `docs/architecture/runtime_object_trust_manifest_v1.md`
    `document`, `149584`, `aced69b3221cf63b4772968a6acaa8c856a1f11ed3e93bb64047441e27518df6`.
26. `docs/architecture/scalar_abi_v1.md`
    `document`, `27970`, `0f969bdfbf2c1599c2e1b4302bb3542f677d77ee360ba3da4d7335e0e87e74bb`.
27. `docs/architecture/security_supply_chain_v1.md`
    `document`, `70624`, `7deb3436d6155f9208b3a55e4b666436e85074121c32696209e8b32f939cd613`.
28. `docs/architecture/supervisor_factory_registry_v1.md`
    `document`, `42139`, `a6a39ca6cf959011b6a1bf26e52d19ae3db0717b6a702413577dded6d82971d0`.
29. `docs/architecture/surface_display_list_v1.md`
    `document`, `21661`, `dd114867f59288155bb082070cfd97b0330adbe5ee0f3e44e836340fae53b16d`.
30. `docs/architecture/surface_execution_and_evidence_v1.md`
    `document`, `99186`, `8ce7f522d31951cb09d7152d31737f39a3e12bc6c2a13439974b86abcb59d4b7`.
31. `docs/architecture/surface_host_capability_bootstrap_v1.md`
    `document`, `34505`, `2b81b0a363da65b4afb1830a28a54e6921effd9371fc00f689da6b5bbdf6eb24`.
32. `docs/architecture/surface_text_editing_v1.md`
    `document`, `266907`, `f478aaff622f9157028d9115c5fc7f72f40658a0e220a31a532bc869800207bd`.
33. `docs/architecture/surface_web_host_v1.md`
    `document`, `18647`, `9e1c98e00d51817dcc1d43240cdc9fa3d038f8625da3eb68d058cac13d20bbea`.
34. `docs/architecture/surface_web_semantic_mirror_v1.md`
    `document`, `31280`, `2c5072cacbfbdbad857495697659c54817a8245bf3044ba019c3ff31841f652b`.
35. `docs/architecture/trust_bootstrap_v1.md`
    `document`, `63957`, `6b038d659c50cbd8e2f9aa90aac5806820fb2d1daca342e5b0599fcbff9aa9cb`.
36. `tools/cmd/validate/line-length/authority_line_bindings_generated.go`
    `line-projection`, `675403`,
    `31a40d3b5e727207715b4a7b5c52b605532ccc0ad09a14eaed68af0eeb12e393`.
37. `docs/contracts/release/v1-authority-block-registry.v1.schema.json`
    `registry-schema`, `6725`,
    `c1e7df7135da1c75cfcd0bade7ae8b497c58ba4d799393e3ff5016220f607cda`.
38. `docs/contracts/release/v1-authority-block-registry.v1.json`
    `registry`, `49211`,
    `9eb15407bbe0c70426ea4adcb6943a8a210204f6fa2e7e72115b14540fe07622`.

#### Current generation-3 content-only line-authority refresh

The 38 tuples above are immutable evidence of the original generation-3
publication transaction. In particular, ordinal 2 remains the historical
`INSTALL_NEW_NOREPLACE` byte identity; it is not restamped as though the later
refresh reran that transaction.

`docs/architecture/authority_block_registry_v1.md:375-377` permits a
content-only payload refresh to update tags, graph joins, line authority and
descendant evidence without changing membership or advancing the registry
generation. P454 applies that rule after the current authority-tag cascade:

- registry membership remains generation 3 at
  `9eb15407bbe0c70426ea4adcb6943a8a210204f6fa2e7e72115b14540fe07622`;
- schema remains
  `ef5a29f2c19ed7653e41a65984c000135368330d403eed41904db97863f7b222`;
- accepted staged generator source is
  `.workflow/tetra-v1-roadmap-ultra-rearchitecture/`
  `generate_authority_line_bindings.py` at
  `40dd7c7fa2fc76de198bf9b54562049a1150e41c36ef24fb89ec14b5a9732aaa`;
- its two-capture staged transaction manifest is
  `87bcc6c82b8d94d9575a0854c0520d2f48d7397ffb04c8ce1f04de11411f48f8`;
- current line instance is 741,585 bytes at
  `fd8b49a79e8695e16280380829efb8c31cefcd1e69c04d399cf8418485485cda`;
- current compiled Go projection is 675,403 bytes at
  `3ae9c2cba0ba12e052c26927e2f427304d745ae7e13bd2dc61ac4fe704d80c6d`.

The refreshed instance preserves 26 documents, 1,572 bindings, the exact
document-path set and the exact selector/role binding-key set. Fourteen
whole-document digests and the corresponding 52 binding `document_sha256`
fields advance to current bytes; line numbers and `line_sha256_lf` values do
not change. The strict validator independently replays all raw documents and
requires the JSON instance and compiled projection to match exactly.

The historical P394 acceptance tuple and verifier pins remain historical
evidence and do not become current merely by replacing their digests. P454
invalidates them as current closeout evidence; the integration owner must
publish separate successor acceptance/verifier evidence for this content-only
refresh. Until that successor exists, no generation-3 re-publication or P394
current-evidence claim is made.

Provenance is admitted finding `P451-R1-P1-01`, repaired by bounded packet
`P454`. Compatibility is exact generation-3 membership plus refreshed payload
content; any later registry, schema, document, generator, instance or
projection change invalidates this subsection and every current-evidence
consumer. Decision authority is `user-delegated autonomous technical
adjudication by GPT-5.6 Sol Ultra`.

### Ownership, lifecycle and concurrency

P219 owns pure candidate construction. P224 alone owns install, activation,
lock order and recovery. P245 owns generation compilation and read-only
projection. P258 owns cross-binding, final binding and source freeze. The
generation-3 coordinator alone owns namespace replacement. Renderer and release
workflows are consumers and cannot install authority.

Lifecycle is accepted G2 bytes, accepted successor family, private G3 build,
source-disjoint preflight, journaled staging, 37 durable nonterminal targets,
registry-last linearization, post-write reread and create-once receipt.

All target publication occurs under one retained exact-inode lock. Every row is
authenticated by path, operation, content and inode state. Before registry
replacement, recovery restores generation 2. After the authenticated marker,
recovery completes forward and destructive rollback is forbidden. A second
installer, foreign stage/target, mixed generation or stale journal fails closed.

### Failure behavior and resource limits

Digest, type, count, order, reviewer, schema, target-set, identity, recovery,
overlay or reread mismatch rejects. Missing future evidence stays a nonclaim;
it is never fabricated or translated into an implementation-agent question.

The P375 counts and every narrower P380 bound are fixed. Transaction rows are
38; documents 26; entries 104; parser input and nesting use their declared
caps. Allocation follows count and length validation. Queue, retry, scratch,
recovery scan, diagnostic and evidence-package sizes are bounded.

### Migration and compatibility

Generation 2 and predecessor P219/P224/P245/P258 objects remain readable only
as historical provenance. None satisfies a generation-3 slot. There is no
adapter, negotiated version, digest bridge, restamp or old/new dual activation.
Objects compiled against a changed ABI, schema, provider or authority digest
are stale and rebuild before use.

### Negative tests and evidence gates

Required negative tests reject an old A8 child, stale typed object, missing or
reordered target, early registry, dual active generation, target digest or role
substitution, reviewer/author collision, architecture review reused as future
execution evidence, fabricated H4/CI/release receipt, hand-edited projection,
same-byte foreign inode, report reuse after invalidation and dirty-overlay
promotion.

The accepted gates are P388 exact successor review; P393 transaction repair
review; 23 transaction tests; 12 crash points; foreign-occupant rejection;
target-set preflight; P392 registry-last publication; P394 exact 38-row reread;
five receipt mutation classes; zero journal/stage residue; and protected-overlay
verification. Reviewers `/root/g3_technical_ledger_reconciler` and
`/root/generation3_current_reconciler` are internal agents, not human signers.

### Rejected alternatives and residual risks

Restamping, parallel active authority, generated-output self-approval, manual
projection edits and rollback past the marker are rejected because they break
typed causality, ownership or atomicity. Residual risks are SHA-256 trust,
future tool/host drift and a shared specification defect. They require a typed
successor and transitive invalidation, not a user choice.

### Compatibility boundary and change control

Changing any source field, target tuple, count, ordering rule, digest domain,
review binding, schema, transaction state, failure code, resource limit,
receipt field or publication boundary requires a versioned TD-016 successor.
The change invalidates authority generation, renderer outputs, roadmap/DAG/task
projections, evidence, reports and release eligibility before implementation.
The ledger intentionally does not embed its own SHA-256; the terminal renderer
manifest and final evidence receipt bind it externally without self-reference.

## TD-017 — Generation-3 content refresh and append-only acceptance

- Status: `DECIDED`.
- Decision ID: `TD-017`.
- Decision authority: `user-delegated autonomous technical adjudication by
  GPT-5.6 Sol Ultra`.
- Problem: generation 3 has unchanged membership but refreshed line-authority
  payloads. Historical P394 evidence cannot truthfully prove the new bytes.
- Current observed state: generation remains `3`; the registry is unchanged;
  26 documents and 1,572 bindings remain the same semantic set. Immutable v1
  sequence `0001`, v2 sequence `0002` and the independent v2 PASS result exist.
  The accepted v3 ABI owns sequence `0003..9999`; live sequence `0003` remains
  absent until all lower-rank sources are frozen.
- Hard constraints: never rewrite P394; never advance a generation for a
  content-only refresh; never feed a refresh or closeout receipt into its own
  producer, the renderer, or an earlier causal rank; fail closed on drift.
- Affected modules/contracts: authority registry, line bindings, compiled projection,
  protected overlay, renderer authority, G5, final reviews and closeout.
- Source digests:
  `.workflow/tetra-v1-roadmap-ultra-rearchitecture/results/P457.md` =
  `1bbe71d29e3e1c69aca3b7e498e352def3380fae7f88623b5410dd0dc8d07d30`;
  `.workflow/tetra-v1-roadmap-ultra-rearchitecture/results/P458.md` =
  `98bf23949eee8b535d139c1cce3806b29821c2c91dc28798a1b53b23770a492e`;
  `.workflow/tetra-v1-roadmap-ultra-rearchitecture/results/P475.md` =
  `320cac947db4070816e544c8cc1e4e3068c21c486b39df2821ea9753300e00c7`;
  `.workflow/tetra-v1-roadmap-ultra-rearchitecture/results/P480.md` =
  `01f215942aee62cf9134fdbc3b3b241de77993d4a4d01bb24420217bacdec357`;
  `.workflow/tetra-v1-roadmap-ultra-rearchitecture/results/P493.md` =
  `58121deca795e97828eba5449eebbff7b2c890bbbb2f8283ac06a4835c5bbf84`.
- Reviewers: `/root/p446_p31_g3_review_b`, `/root/p445_p31_g3_review_a`,
  `/root/p484_v3_abi_review` and `/root/p483_v3_lifecycle_review`; v2 author:
  `/root/p475_refresh_0002_repair`; v3 repair authority: root packet `P493`.
- Limits: exactly 26 documents, 1,572 bindings, v2 sequence exactly `0002`,
  v3 sequence in `0003..9999`, and a 32 MiB outer aggregate.
- Concurrency/memory ordering: one publication lock linearizes create-once
  receipt and verification-result installation after retained-FD replay.
- Migration: retain P394 as historical genesis and v1 sequence `0001` as an
  immutable historical capture; retain v2 sequence `0002` and its PASS result;
  publish v3 sequence `0003`, then append only v3 immediate successors.
  Membership changes require a new authority generation.
- Compatibility: generation 3 membership and selector ABI remain unchanged;
  historical receipts cannot satisfy current promotion.
- Negative tests: reject predecessor, source, order, generation, lock, inode,
  deletion-state, self-edge and producer substitution.
- Evidence: require producer and verifier mutation suites plus same-HEAD
  create-once receipt and independent PASS result.
- Rejected alternatives: rewriting P394, falsely advancing membership
  generation and accepting an unverified receipt are rejected.

### Alternatives and weighted matrix

Weights are correctness 25, security 20, semantics 15, ownership 10,
boundedness 10, compatibility 8, proof 7, performance 2, maintenance 2 and
cost 1. Scores are 1–5; the maximum is 500.

| Alternative | C | S | V | O | B | A | X | P | M | I | Total |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Rewrite P394 | 1 | 1 | 2 | 1 | 3 | 1 | 1 | 5 | 2 | 5 | 149 |
| Advance to generation 4 | 4 | 4 | 2 | 4 | 4 | 2 | 4 | 4 | 3 | 2 | 350 |
| Refresh chain plus outer envelope | 5 | 5 | 5 | 5 | 5 | 5 | 5 | 4 | 5 | 3 | **496** |

### Selected design and invariants

Use an append-only generation-3 content-refresh chain. Sequence `0001` binds
the immutable P394 predecessor, current generation-3 registry, current line
schema and generator, all 26 documents, all 1,572 ordered bindings, current
JSON and Go outputs, the protected overlay and exact repository identity.

Sequence `0002` uses the closed v2 ABI and binds the literal v1 `0001`
receipt as its immediate predecessor. Sequence `0003..9999` uses the closed
v3 ABI. Sequence `0003` binds the exact v2 receipt and its exact independent
PASS result. Every later v3 receipt binds the exact preceding v3 receipt and
its exact independent PASS result. Skips, self-edges, aliases, stale results,
predecessor-schema substitution and path/digest substitution fail closed.

A source-disjoint verifier treats that receipt as untrusted input. It rebuilds
registry membership, all line joins, binding order, both projections and the
overlay without importing the capture producer or line generator.

After renderer, G5, Graphify, overlay and final-review evidence are stable, a
separate rank-5 envelope binds their literal path, byte count and SHA-256. It
does not become an input of any rank 0–4 producer.

### Exact invariants

- Generation is `3`; v1 historical sequence is `1`; v2 sequence is exactly
  `2`; current and later append-only receipts use v3 sequence `3..9999`; kind
  is `CONTENT_ONLY_PAYLOAD`.
- Membership is exactly 26 sorted documents and 1,572 ordered bindings.
- Binding-set digest is
  `85f198d82d198f7bda452da8b0916cbe408fb32848f78315370b70cb10ec25f0`.
- The P394 receipt and verifier remain byte-identical and historical.
- A receipt has no own digest and contains no rank-5 path or claim.
- Producer and verifier are source-disjoint and use independent parsers.
- All JSON is closed, duplicate-key rejecting, float-free ASCII JCS with no
  terminal LF.
- Every live install is create-once. An exact safe occupant is idempotent; a
  different or unsafe occupant is fatal and is never replaced.
- Six protected `dumps/*` deletions remain absent and are never restored.

### Ownership and lifecycle

The capture producer owns candidate construction and the one create-once
receipt install. The independent verifier owns semantic replay and its own
create-once result. The renderer is only a consumer of frozen lower-rank
contracts. The rank-5 producer owns the final one-way envelope.

The order is exact:

1. freeze current generation-3 sources;
2. preserve v1 `0001`, v2 `0002` and the v2 PASS result byte-for-byte;
3. complete the lower-rank canonical renderer transaction;
4. run `capture_generation3_content_refresh_v3.py --sequence 3 --check`;
5. install v3 `0003` with the same producer and `--write`;
6. run `verify_generation3_content_refresh_v3.py --sequence 3 --write` and
   install its independent PASS result;
7. complete G5, Graphify, protected-overlay recapture and final reviews;
8. install the rank-5 envelope and run its source-disjoint verifier;
9. publish only literal computed digests to later closeout evidence.

### ABI/data layout

Receipt schema ID:
`tetra.workflow.authority-generation3-content-refresh-receipt.v1`.

Verification schema ID:
`tetra.workflow.authority-generation3-content-refresh-verification.v1`.

Refresh receipt path:
`.workflow/tetra-v1-roadmap-ultra-rearchitecture/verification/`
`authority-generation3-content-refresh-0001.v1.json`.

Verifier result path:
`.workflow/tetra-v1-roadmap-ultra-rearchitecture/verification/`
`authority-generation3-content-refresh-0001-verification.v1.json`.

Current successor receipt schema ID:
`tetra.workflow.authority-generation3-content-refresh-receipt.v2`.

Current successor verification schema ID:
`tetra.workflow.authority-generation3-content-refresh-verification.v2`.

Current successor paths are
`authority-generation3-content-refresh-0002.v2.json` and
`authority-generation3-content-refresh-0002-verification.v2.json` in the
same verification directory.

Current append-only receipt schema ID:
`tetra.workflow.authority-generation3-content-refresh-receipt.v3`.

Current append-only verification schema ID:
`tetra.workflow.authority-generation3-content-refresh-verification.v3`.

V3 paths use
`authority-generation3-content-refresh-NNNN.v3.json` and
`authority-generation3-content-refresh-NNNN-verification.v3.json`. Sequence
`0003` binds exact v2 `0002` plus its v2 PASS result. Sequence `N > 3` binds
exact v3 `N-1` plus its v3 PASS result.

The receipt carries exact predecessor, repository, registry, schema, producer,
document, binding, output and overlay descriptors. Each descriptor binds role,
path, decimal byte count and raw lowercase SHA-256.

### Failure, concurrency and ordering

All files are opened descriptor-relative through retained `O_NOFOLLOW`
chains. Inputs must be bounded, single-link regular files on the retained root
filesystem. Pre/post identity and two complete source captures must agree.

Capture and verification share the publication lock. Busy lock, unsafe inode,
wrong branch or HEAD, count/order drift, source mutation, missing deletion,
stale receipt or output disagreement fails before PASS publication. No failure
path fabricates a replacement, partial receipt or implementation-agent choice.

### Resource limits

- Documents: exactly 26.
- Binding rows: exactly 1,572.
- Refresh sequence: nonzero, monotonic and append-only.
- Receipt candidate: bounded by its closed schema and producer constants.
- Source reads: bounded before allocation and replayed through retained FDs.
- Outer closeout: 12 sources, 10 evidence rows and 32 MiB aggregate.

### Migration and compatibility

P394 remains readable only as `HISTORICAL_GENESIS`. It cannot satisfy current
closeout. Same-membership payload changes create v3 `0003`, `0004` and so on
after the fixed v2 boundary, each binding its immediate receipt and PASS
result. A membership, selector, class, lifecycle, verification-policy or
token-target change requires generation 4.

There is no restamp, alias, negotiated bridge or dual active receipt. Older
consumers may read historical evidence but cannot promote it as current.

### Negative tests and evidence gates

Reject predecessor substitution, generation drift, membership/class drift,
binding reorder, raw-document mutation, JSON/Go disagreement, sequence or
parent substitution, lock or inode substitution, protected deletion restore,
self-edge, reverse edge, outer-claim leakage and bound-producer staleness.

Closure requires the v3 producer and source-disjoint verifier suites, exact
schema validation, predecessor receipt/result mutations, create-once occupant
tests, retained-writer identity tests, retry idempotence, live v3 receipt
publication and a v3 PASS result on the same HEAD.

### Rejected alternatives and residual risks

Rewriting P394 destroys audit history. Advancing to generation 4 misstates a
content-only change and creates needless ABI migration. A renderer-bound
receipt creates a causal cycle. A bare unverified receipt lacks independent
semantic proof.

Residual risks are SHA-256 trust, a shared specification defect and later
source drift. They require versioned successors and transitive invalidation,
not a user choice.

### Review evidence, provenance and source digests

Independent review/evidence agents:
`/root/p446_p31_g3_review_b`, `/root/p445_p31_g3_review_a`,
`/root/p484_v3_abi_review` and `/root/p483_v3_lifecycle_review`.

P457 adjudication:
`1bbe71d29e3e1c69aca3b7e498e352def3380fae7f88623b5410dd0dc8d07d30`.

P458 producer result:
`98bf23949eee8b535d139c1cce3806b29821c2c91dc28798a1b53b23770a492e`.

P461 independent verifier result:
`b53ba364f5d90a710ec79e8f032c7cb13a50b02614594ba95bbb82b029f1cabd`.

Refresh schema:
`29c634a172514be761166557b58b710d2b54c715da3aa86ef532014c80c071dc`.

Capture producer:
`6f9ede36eccc979d2c64992b3a5356c249e72296c87838a5f040bc027978a8fb`.

Verification schema:
`1276f3126fd017c1ddf2185ef06d7b8fac94f284f54bf8c6f304e7b9ee653e98`.

Independent verifier:
`a58a683e33b3e799ba9db91e4d0262a566c6d9aa8f0e2aeb015977e816cb96a8`.

P475 versioned successor result:
`320cac947db4070816e544c8cc1e4e3068c21c486b39df2821ea9753300e00c7`.

V2 receipt schema:
`06fee822a93e0fc49747201bec6ca66dc3e0a26e0727692b051c558b35f4ed83`.

V2 capture producer:
`b627120c39fb5e6b53d7c0dc0824636aa090e8cf5b1ae9bfcea232fb883a5754`.

V2 verification schema:
`6e37e67019d465802238e8a641a6ef21cca659beff9de7eeb313479f06a8c254`.

V2 independent verifier:
`1ce851da2040b1095df9094a1ba02e82b1404957fc666c0227dfd3c3855c047c`.

V3 receipt schema:
`df5485f137215d0e14ff2062a0aaab5ff75d6bf87d135b42ff60b0904bb50c15`.

V3 verification schema:
`353678c6d48b04d8825edd149f6cb7869b114532be511d69ce43fbe9e2b12089`.

V3 capture producer:
`1e31fb9f393842c5b876ffc5b1ca27cfe05aef56faaaaddca015e3839528c035`.

V3 independent verifier:
`99f935dae292071591cbd8eb89a88563fcb6005bd7e051780e8e5618a19dd80c`.

V3 producer tests:
`91ea084c0e005be9534163caf71a9a3f7b777ae60cb387808b442b8594adbb9e`.

V3 verifier tests:
`660033d79fcb8a4068ce78ee77abb6a837a44168ce0145abe31406df87b71f86`.

Independent v3 review receipts:
`P484=6b2ba50c53069376c6936e2f55e0ab7f960c45bd9109ecb18382f4516cdefffe`;
`P490=53da4545e465700b3b210b24e2d5cab314bcf7be3995da7aee7d387ce7154aa3`;
`P494=bd93ed77daa7403195a21d7c521db544d437fc360405ecdc062ee46bcafcc2de`.

Historical P394 receipt:
`6c2842ee5a7d43c642c15154dfa7ab494bb770cfb4b49deb4abffac5413670c2`.

Historical P394 verifier:
`ed3e3e98d159a165ca7956025cd16b5d213edba3cb742ae7881200e32bc0b454`.

Current registry:
`9eb15407bbe0c70426ea4adcb6943a8a210204f6fa2e7e72115b14540fe07622`.

Current line instance:
`65ef8c778c61b849b4e07f360d57775146f3f4c6aa098989b57ca67e791adc35`.

Current Go projection:
`0c7a9c4a45430b75504a653fd53f27f5ff442f840ed449c2479f99db73be154d`.

The immutable v1 `0001` receipt exists at SHA-256
`4ee0c068bc38683c99d658ffef4b16a00d95f5b048f0b67675fff170289b441b`.
The immutable v2 `0002` receipt exists at SHA-256
`7c3250ba889ee4fa5e45016ecab42008ee59e32b268d1aa75dfdd5d7e2f5b8df`;
its independent PASS result exists at SHA-256
`d3b5f76f36e6e127da35831a85456530670637d3e3123032c6c4c1ee72b8e9d6`.
Live v3 `0003` and its result remain absent until lower-rank source bytes are
frozen. Their future literal digests belong to later evidence, not this
lower-rank decision ledger, so this contract cannot form a causal self-cycle.

### Change control

Any schema, producer, verifier, predecessor, HEAD, registry, document set,
binding order, output, overlay, lock, path, count, digest domain or failure
rule change requires a versioned TD-017 successor. It invalidates the current
refresh candidate and every renderer, G5, review and closeout consumer.

## TD-018 — Bounded strict line authority for source and machine artifacts

- Status: `DECIDED`.
- Decision ID: `TD-018`.
- Decision authority: `user-delegated autonomous technical adjudication by
  GPT-5.6 Sol Ultra`.
- Problem: strict 100-column validation must inspect large generated outputs,
  preserve indivisible source ABI lines and avoid unauthenticated ignores.
- Current observed state: raw inventory rejected a 52,923,608-byte proof-case
  file; 79 manual markers hid source lines; irreducible generated JSON and the
  generated roadmap contain long physical lines by contract.
- Hard constraints: inspect every selected maintained byte; bound memory;
  retain no maintained-file payload; permit no manual, wildcard, range, role
  or path-only exception; preserve exact source and machine contracts.
- Affected modules/contracts: strict validator, line schemas, renderer outputs, source
  fixtures, architecture projections, docs, G5 and Graphify evidence.
- Source digests:
  `.workflow/tetra-v1-roadmap-ultra-rearchitecture/results/P455.md` =
  `fe58cd271c6002ec31859096af0a979307060ce076485e0358687c5a5c2c715d`;
  `.workflow/tetra-v1-roadmap-ultra-rearchitecture/results/P467.md` =
  `7071631f8f782b2c5165ad699ca590a76044214135800b3619e79c8d8fa568ab`;
  `.workflow/tetra-v1-roadmap-ultra-rearchitecture/results/P469.md` =
  `6f45dc153c597af50efbb8edec5f65f7ef512ad396e3719e61b9706145f9995a`.
- Reviewers: `/root/p446_p31_g3_review_b` and
  `/root/p447_renderer_symmetry_redteam`.
- Limits: 96 exact rows maximum, 37 closed machine rows, 64 MiB per file,
  256 MiB aggregate selected maintained bytes and 131,072 retained findings.
- Concurrency/memory ordering: retained descriptor identity and complete
  inventory equality precede filtering and verdict publication.
- Migration: replace raw retention, remove all manual markers and repin only
  renderer-owned rows once after the final G4 transaction.
- Compatibility: public strict CLI semantics remain stable; historical and
  versioned-contract rows require successors instead of in-place repins.
- Negative tests: reject every cap-plus-one, mutation, substitution, missing
  row, wildcard, range, path-only grant and unsafe replacement.
- Evidence: require streaming, exact and machine mutation suites, semantic
  source checks and one full strict repository pass.
- Rejected alternatives: higher raw caps, universal sharding, generated-file
  exclusion and manual ignore markers are rejected.

### Alternatives and weighted matrix

Weights are correctness 30, security 20, boundedness 15, compatibility 15,
proof 10, performance 5 and cost 5. Scores are 1–5; maximum is 500.

| Alternative | C | S | B | A | X | P | I | Total |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Raise raw caps and keep ignores | 2 | 1 | 1 | 4 | 1 | 2 | 5 | 200 |
| Reflow or shard every artifact | 4 | 4 | 5 | 1 | 4 | 3 | 1 | 350 |
| Stream plus exact typed authority | 5 | 5 | 5 | 5 | 5 | 5 | 4 | **495** |

### Selected design and invariants

Use three disjoint mechanisms:

1. stream every maintained file once per inventory pass and retain only its
   fingerprint, identities and bounded findings;
2. authorize 95 indivisible source lines by exact file digest, line number,
   line digest, LF digest, visible length, reason and consumer;
3. authorize 37 irreducible machine artifacts only after exact whole-file
   digest and byte-count verification against a closed typed registry.

Ordinary YAML and Markdown are structurally reflowed. All 79 manual markers
are removed. No generated output is manually edited to satisfy the validator.

### Exact invariants

- Every selected maintained file is read through one retained no-follow FD.
- One pass computes SHA-256 and the strict physical-line verdict.
- Inventory retains no raw file payload.
- Initial, final-1, final-2 and verdict inventories must be exactly equal.
- Exact-line authority is exactly 95 rows with these reason counts:
  `1`, `20`, `40`, `1`, `33` in schema order.
- Exact-line grants bind full file SHA, line number, two line hashes, visible
  length, typed reason and a concrete verification consumer.
- Machine authority is exactly 37 rows: 7 historical, 12 renderer and 18
  versioned-contract rows.
- Machine grants bind path, full SHA, bytes, role, producer, verifier command,
  content contract and refresh policy.
- Required selected-root rows derive from the registry, not from present files.
- Exact and machine filters run only after complete digest verification.
- An ordinary long line remains a violation even beside an authorized row.
- G5 invokes strict validation without an explicit `-root`; the frozen
  maintained roots are `compiler`, `cli`, `tools`, `lib`, `examples`, `docs`,
  `scripts` and `.github`. An explicit `-root .` is a whole-tree diagnostic,
  includes workflow state outside this product-source contract and cannot
  substitute for G5 evidence.

### Ownership and lifecycle

The repository reader owns retained descriptors, identity replay, streaming
hashing and inventory equality. Exact-line metadata owns only its 95 lines.
Machine metadata owns only its 37 whole files. The renderer owns its 12 rows'
bytes and triggers one post-G4 registry regeneration and compiled-digest repin.

The scan order is exact:

1. retain root, lock and closed authority metadata;
2. walk selected roots in sorted order;
3. stream each file and finish its digest and byte count;
4. verify the full exact-line selected-root required set;
5. verify the full machine selected-root required set;
6. remove only exact matching authorized findings;
7. compare all inventory passes and publish the strict verdict.

### ABI/data layout

Streaming bounds:

- maintained files: 8,192;
- logical file bytes: 67,108,864;
- aggregate selected maintained bytes: 268,435,456;
- stream chunk: 65,536 bytes;
- physical line: 10,485,760 bytes;
- visible code points per line: 8,388,607;
- physical lines per file: 8,388,608;
- retained violations: 131,072.

Exact-line schema ID:
`tetra.v1.line-length-exact-fixtures.v1`.

Its reasons are `AUTHORITY_DIGEST_SELECTOR`, `AUTHORITY_PROJECTION_ABI`,
`GO_TEST_SELECTOR`, `LEXER_LONG_TOKEN_FIXTURE` and
`TETRA_MODULE_DECLARATION_ABI`.

Machine schema ID:
`tetra.v1.line-length-machine-artifacts.v1`.

Its roles are `HISTORICAL_IMMUTABLE`, `RENDERER_OUTPUT` and
`VERSIONED_MACHINE_CONTRACT`. Refresh policies are versioned successor or one
explicit `POST_G4_REGENERATE_AND_REPIN_ONCE` transition.

### Failure, concurrency and memory ordering

No worker pool or asynchronous mutation is introduced. Each file has one
owner FD for its pass. Pre/post `fstat`, ancestor identity, leaf identity,
root identity, exact bytes read and SHA-256 must agree before publication.

Malformed UTF-8, cap overflow, link or type substitution, add/delete/rename,
digest drift, missing required row, duplicate, wildcard root, stale registry,
unsafe occupant or the 131,073rd finding fails closed. No partial success or
truncated verdict is allowed.

### Resource limits

Authority documents remain limited to 8 MiB each and 64 MiB aggregate. The
64 MiB per-file limit applies only to streamed maintained inventory. Working
data is charged before allocation; raw maintained bytes are never retained.

Exact metadata is limited to 96 rows, 128 KiB instance bytes, 32 path
components, 256 path bytes and four consumers per row. Machine metadata is
limited to its closed 37-row instance and exact selected-root snapshot.

### Migration and compatibility

P459 replaces raw inventory without changing the public CLI or transaction
manifest semantics. P469 removes manual markers and reflows ordinary source.
The 95-row exact registry supersedes the rejected 74-row pre-freeze candidate.

All 12 renderer rows receive one regeneration after the final G4 render. A
historical or versioned-contract row never receives an in-place repin; it needs
a versioned successor. No baseline, broad exclusion or compatibility shim is
accepted.

### Negative tests and evidence gates

Reject cap-plus-one file, aggregate, physical line and finding counts; malformed
and incomplete UTF-8; post-read mutation; ancestor transplant; add, remove or
rename; raw payload retention; manifest-preimage drift; every one of 95 line
mutations; file/line/digest/reason/consumer substitution; missing selected-root
row; ordinary-source admission; wildcard/range/path-only machine authority;
machine digest/bytes/role/producer/contract substitution; unsafe replacement.

Evidence requires focused streaming, full package, vet and race suites; exact
generator check and per-row mutations; machine generator check and mutation
suite; zero live manual markers; ordinary-source semantic tests; strict full
repository PASS after post-G4 renderer repin.

### Rejected alternatives and residual risks

Raising raw caps creates repository-sized retained memory and preserves manual
suppression. Sharding all renderer outputs changes frozen schemas and topology.
Excluding generated files permits malformed or oversized content to evade
inspection. Reflowing indivisible ABI lines breaks their consumers.

Residual risks are SHA-256 trust, worst-case bounded scan cost and a future
artifact above 64 MiB. The latter requires a versioned bound or output-topology
decision with evidence; it is not permission to bypass validation.

### Review evidence, provenance and source digests

Independent review/evidence agents:
`/root/p446_p31_g3_review_b`, `/root/p447_renderer_symmetry_redteam` and
`/root/p469_exact_successor`.

P455 adjudication:
`fe58cd271c6002ec31859096af0a979307060ce076485e0358687c5a5c2c715d`.

P459 streaming implementation:
`18e5254bd58189bf9f6f5872e1f24a2d3b79fef943e2a2175c317f1c370b4b90`.

P464 independent streaming review:
`dac5cce1ddbd7f780754dbc2ced0ed850c5efa8285552b02cd40333bb6491c78`.

P467 machine authority:
`7071631f8f782b2c5165ad699ca590a76044214135800b3619e79c8d8fa568ab`.

P469 ordinary repair:
`6f45dc153c597af50efbb8edec5f65f7ef512ad396e3719e61b9706145f9995a`.

P534 independent current-byte mutation and fault review:
`6fd9d96920f88b175889ae6e65a0d3687c421461678c860e0eafe3feb6ae7fd9`.

Streaming validator:
`tools/cmd/validate/line-length/authority_line_bindings.go` =
`c282002512b4c739951a6c4614d00592857e8a155014e1ed872c4cc112d3903a`.

Strict scanner:
`tools/cmd/validate/line-length/main.go` =
`2db0f6120b41b238ad2e55ba3d74572b292d9691087e04ee206554c5e8791979`.

Exact schema:
`d8a9287876e05bca0501cc821350bcd96d5379aafd0326ef5e29593ed46acf17`.

Exact instance:
`3335f4b93c6053f1f9c4bb28794a2a22816be0fae8e1f62ab363443eda3bc35b`.

Exact Go authority:
`7fe2dccc72b4bc21cb3f4418e4221dc6a2b35f43ef99a97c79be4c9466945c33`.

Machine schema:
`3c6970ad775bb0dbbf86152a2f1a520859b080d8d556ad3b769de8d76780b1ee`.

Machine authority generator:
`3ce51feee77d73248225806b6cc99af8879b6b7636b0c155db6894bbc51f7ee6`.

The live machine instance and its Go-loader digest are deliberately absent
from this lower-rank ledger. They are outputs derived after renderer
publication and are bound only by the rank-5 validation/closeout receipt.
Embedding either digest here would create the forbidden
ledger → manifest → machine-instance → ledger hash cycle.

### Change control

Any bound, scanner semantic, digest domain, inventory field, reason, role,
count, row, selected-root rule, producer, consumer, refresh policy or failure
behavior change requires a versioned TD-018 successor. It invalidates strict
evidence, G5, Graphify and every closeout consumer.

## TD-019 — Closed G5, Graphify and rank-5 closeout receipts

- Status: `DECIDED`.
- Decision ID: `TD-019`.
- Decision authority: `user-delegated autonomous technical adjudication by
  GPT-5.6 Sol Ultra`.
- Problem: final roadmap claims need fresh same-HEAD evidence without stale
  report reuse, fabricated future runs, renderer feedback or self-reference.
- Current observed state: schemas and producers exist; live G5, Graphify and
  outer receipts are absent because their exact future evidence is not green.
- Hard constraints: fixed commands and paths; exact HEAD; zero P0/P1; closed
  schemas; create-once publication; source-disjoint verification; one-way
  causal ranks; no human-signature claim.
- Affected modules/contracts: G5, Graphify, protected overlay, final reviews, renderer
  authority, technical ledger, Todium finalization and release eligibility.
- Source digests:
  `.workflow/tetra-v1-roadmap-ultra-rearchitecture/results/P466.md` =
  `66adff18962354685e25e0564f14c7f6287a3997d3ed2a13857a4a41d93dfb82`;
  `docs/contracts/release/v1-g5-validation-receipt.v1.schema.json` =
  `7199ccfa095dff2c77c6a2316f31a175510c484300fb933781e7facffbb1a543`;
  `docs/contracts/release/v1-graphify-same-head-receipt.v1.schema.json` =
  `c663e3a61dd35b361d3a242e42753d9dc61a8869a95fb9564655c1a59bc77655`.
- Reviewers: `/root/p446_p31_g3_review_b` and
  `/root/p447_renderer_symmetry_redteam`.
- Limits: exactly 18 G5 evidence rows, two Graphify evidence rows, three
  final reviews and a 32 MiB closeout aggregate.
- Concurrency/memory ordering: the integration owner freezes one stable
  snapshot; create-once receipts publish only after all retained inputs replay.
- Migration: old ambient reports remain historical and new typed receipts
  activate only at their assigned causal rank.
- Compatibility: receipt schemas are closed; unavailable future CI evidence
  uses the specified producer contract and cannot be fabricated locally.
- Negative tests: reject stale HEAD, missing evidence, duplicate commands,
  self-reference, renderer feedback, review substitution and dirty promotion.
- Evidence: require producer mutation suites, current schemas, same-HEAD
  Graphify output and source-disjoint outer verification.
- Rejected alternatives: ambient report reuse, one self-binding receipt and
  renderer-authored closeout authority are rejected.

### Alternatives and weighted matrix

Weights are correctness 25, security 20, freshness 15, acyclicity 15,
proof 10, boundedness 5, maintenance 5 and cost 5. Scores are 1–5.

| Alternative | C | S | F | A | X | B | M | I | Total |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Reuse ambient reports | 1 | 1 | 1 | 3 | 1 | 4 | 4 | 5 | 180 |
| One self-binding receipt | 3 | 3 | 4 | 1 | 3 | 4 | 2 | 3 | 285 |
| Typed receipts plus rank-5 envelope | 5 | 5 | 5 | 5 | 5 | 5 | 5 | 4 | **495** |

### Selected design and invariants

Use three closed create-once receipt families:

1. G5 binds an exact ordered set of 18 command-evidence rows and directly
   requires blocker-ledger P0/P1 counters to be zero;
2. Graphify binds fresh update and query evidence, `GRAPH_REPORT.md`,
   `graph.json`, exact repository/indexed HEAD and explicit wiki presence or
   domain-separated absence;
3. a rank-5 outer envelope binds the renderer manifest, refresh receipt and
   verification, ledger, G5, Graphify, overlay and three final reviews.

Each producer reads only a closed allowlist. It never discovers a substitute
report and never runs or fabricates the external command it is attesting.

### Exact invariants

- G5 schema ID is `tetra.workflow.g5-validation-receipt.v1`.
- G5 has exactly 18 ordered, pairwise-distinct PASS evidence rows.
- Each G5 row binds exact argv, path, bytes, SHA, exit code and output digests.
- Blocker ledger counters are exactly zero at capture time.
- Graphify schema ID is `tetra.workflow.graphify-same-head-receipt.v1`.
- Graphify requires one update and one fixed query evidence object.
- `GRAPH_REPORT.md` and `graph.json` are mandatory and match current HEAD.
- The optional wiki is exactly `PRESENT` with bytes or `ABSENT` with the
  domain-separated absence digest; no fabricated wiki is accepted.
- Closeout schema ID is `tetra.workflow.roadmap-closeout-authority.v1`.
- Closeout has causal rank 5, exactly 12 sources and 10 evidence sources.
- Three final reviews have distinct agent IDs, PASS-compatible machine blocks,
  zero P0/P1 and the same HEAD.
- No closeout output, schema, producer or verifier enters renderer or refresh
  source sets.

### Ownership and lifecycle

Each evidence command owns its raw evidence object. The G5 and Graphify
producers only validate and capture it. The integration owner fixes the stable
snapshot and orders the commands. The closeout producer owns only the rank-5
envelope. A source-disjoint outer verifier owns its result.

The exact order is:

1. stabilize canonical renderer bytes and blocker ledger;
2. execute the 18 G5 commands and save exact evidence rows;
3. run Graphify update and the fixed query on the same HEAD;
4. capture Graphify, then capture G5;
5. recapture protected overlay;
6. obtain three non-author final reviews;
7. capture the rank-5 envelope;
8. independently verify the envelope;
9. consume its literal digest in finalization without modifying the envelope.

### ABI/data layout

G5 output path:
`.workflow/tetra-v1-roadmap-ultra-rearchitecture/verification/`
`g5-validation-receipt.v1.json`.

Graphify output path:
`.workflow/tetra-v1-roadmap-ultra-rearchitecture/verification/`
`graphify-same-head-receipt.v1.json`.

Closeout output path:
`.workflow/tetra-v1-roadmap-ultra-rearchitecture/verification/`
`roadmap-closeout-authority.v1.json`.

Outer verification result path:
`.workflow/tetra-v1-roadmap-ultra-rearchitecture/verification/`
`roadmap-closeout-authority-verification.v1.json`.

All receipts are closed canonical ASCII JCS without floats or terminal LF.
All bound descriptors carry role, causal rank where applicable, exact path,
decimal byte count and raw lowercase SHA-256.

### Failure, concurrency and ordering

Each producer opens a retained root and every component with `O_NOFOLLOW`.
Inputs must be bounded, single-link regular files. Complete descriptor reads,
pre/post identity and two snapshots must agree.

Missing evidence, nonzero exit, non-PASS status, duplicate evidence digest,
wrong argv, stale HEAD, open blocker, Graphify mismatch, wiki-state
substitution, review-agent reuse, feedback edge or different occupant fails
closed. Parallel evidence commands are allowed only on one immutable snapshot;
capture and publication remain serialized by causal rank.

### Resource limits

- G5 checks: exactly 18.
- G5 source file: at most 8 MiB; receipt: at most 512 KiB.
- Graphify commands: exactly 2.
- Graph metadata: at most 128 MiB; receipt: at most 256 KiB.
- Closeout sources: 12 total and 10 evidence rows.
- Closeout source: at most 8 MiB; aggregate: at most 32 MiB.
- Closeout envelope: at most 256 KiB.
- Final review blocks: exactly 3 with 3 distinct agent IDs.

### Migration and compatibility

Historical reports, templates and prior receipts remain readable but cannot
satisfy current G5. A changed command, source, HEAD, graph, review or producer
requires fresh evidence and a new create-once receipt sequence, never in-place
restamping. Optional wiki absence is ABI data, not an error or user decision.

The outer envelope is a terminal evidence pointer, not a renderer input. Its
future verifier result is a descendant and cannot be embedded back into the
envelope. No human approval field is inferred from an agent review.

### Negative tests and evidence gates

Reject extra schema key, missing row, reordered or duplicate check, wrong argv,
wrong path, digest or exit, reused evidence digest, open blocker count, stale
HEAD, stale graph, missing mandatory Graphify output, wiki state substitution,
unsafe occupant, different occupant, source mutation between snapshots,
self-edge, reverse edge, renderer feedback, review-agent collision and
noncanonical final-review machine block.

Closure requires producer mutation suites, exact schema validation, all 18
fresh command results, same-HEAD Graphify update/query evidence, zero blocker
ledger counts, three independent final reviews, create-once outer capture and
a source-disjoint PASS outer verification.

### Rejected alternatives and residual risks

Ambient report reuse cannot prove freshness or command identity. One monolithic
receipt either self-binds or mixes causal ranks. A renderer-owned closeout
creates feedback. Human signoff cannot substitute for technical evidence.

Residual risks are a shared producer/schema defect, SHA-256 trust and external
tool behavior between evidence runs. Independent mutation suites, same-snapshot
capture and source-disjoint verification bound those risks. They do not create
a user architecture choice.

### Review evidence, provenance and source digests

Independent review/evidence agents:
`/root/p447_renderer_symmetry_redteam`, `/root/p446_p31_g3_review_b` and
`/root/p445_p31_g3_review_a`.

P460 outer-closeout result:
`f3c89c7186b87e299eb08bb5708bab5e29522eb700e4999a2b0882c80711c2fe`.

P466 G5 and Graphify result:
`66adff18962354685e25e0564f14c7f6287a3997d3ed2a13857a4a41d93dfb82`.

G5 schema:
`7199ccfa095dff2c77c6a2316f31a175510c484300fb933781e7facffbb1a543`.

G5 producer:
`f843134612ff33690fe35204f3616c99b23e5e4ab3e8c197663929055dbd8326`.

G5 tests:
`da706135f0e520079a898c022f1188b08c3d732d33e20d73aaf319307a569010`.

G5 strict-command correction P536:
`7ce656c537d1e46217c4c1f7c67191fb59fad2af4d8cb95b76bdf754dac8815f`.

Independent P540 command/argv mutation review:
`50f194854ebac863a96b9fac8b6bac40c888a0e6565a557c20cc111ec6078da8`.

Graphify schema:
`c663e3a61dd35b361d3a242e42753d9dc61a8869a95fb9564655c1a59bc77655`.

Graphify producer:
`cb0937cb6480f49eecc5e955d42a93453b8f458a9bd1a2eac7e4bf3ba0054518`.

Graphify tests:
`8bf1077e6f77fe50f3ee97ee144318b43e4ce2c9629315385e43bf03142bd40c`.

Closeout schema:
`8b97677cb461672456a45ec228ca66773ac14d86772c99434f8a6d2797324970`.

Closeout producer:
`3f107e83317c793afd4c16fcb6c81be9ca014fc82be837db24a6f1bcca8c59e7`.

Closeout tests:
`75ab03b6b14219827fe534f07762e11d3c0e0028b4be4cf2453875d42ba042f6`.

Protected overlay evidence:
`7ce2ab266c523edf8313950ad626b392979370264aef3ee6c37f7bef913e328f`.

The three live receipts and outer verification result are currently absent.
Their absence prevents a false closeout claim but does not leave architecture
or command selection open.

### Change control

Any schema, producer, command ID, argv, evidence path, digest domain, HEAD,
Graphify ABI, wiki state, blocker rule, review schema, agent uniqueness rule,
source rank, allowlist, limit or failure behavior change requires a versioned
TD-019 successor. It invalidates G5, Graphify, outer authority, final reviews
and Todium finalization.

## Successor TD-019-V2 — Provenance-bound G5 V2 and rank-5 closeout

- Status: `DECIDED`.
- Decision ID: `TD-019-V2`.
- Supersedes active authority: `TD-019`; TD-019 remains historical provenance.
- Decision authority: `user-delegated autonomous technical adjudication by
  GPT-5.6 Sol Ultra`.
- Problem: G5 V1 bound output digests but did not bind the closed execution
  environment, executable closure, current source inventory, containment or a
  shared provenance digest into each per-check evidence row.
- Current observed state: P563 accepted the V2 runner, independent aggregate
  consumer and Landlock/systemd boundary; P564 integrated V2 source authority
  and the V2-only rank-5 closeout consumer. No live V2 receipt exists yet.
- Hard constraints: exactly 18 ordered checks; independent consumer replay;
  fixed commands; one resolved repository root; same HEAD and branch; bounded
  source inventory; terminal-empty cgroup; fail-closed Landlock; create-once
  publication; no V1/V2 mixing; no human-signature claim.

### Alternatives and weighted decision

Weights are correctness 30, security 25, freshness 15, acyclicity 10,
machine proof 10, boundedness 5 and maintenance 5. Scores are 1-5.

| Alternative | C | S | F | A | P | B | M | Total |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Restamp V1 paths and digests | 1 | 1 | 1 | 3 | 1 | 4 | 4 | 170 |
| V2 rows validated by runner helpers | 3 | 3 | 4 | 4 | 2 | 4 | 3 | 330 |
| Independent provenance-bound V2 | 5 | 5 | 5 | 5 | 5 | 5 | 5 | **500** |

Selected design: independent provenance-bound V2. Restamping V1 erases the
compatibility boundary. Importing runner helpers into the consumer creates one
shared-defect authority and cannot prove independent recalculation.

### Active contract and exact invariants

- Aggregate schema ID: `tetra.workflow.g5-validation-receipt.v2`.
- Per-check schema ID: `tetra.workflow.g5-check-evidence.v2`.
- Aggregate output: `.workflow/tetra-v1-roadmap-ultra-rearchitecture/
  verification/g5-validation-receipt.v2.json`.
- Aggregate contract version: integer `contract_version_u64=2`.
- Evidence-set domain: `TETRA-G5-EVIDENCE-SET-V2\0`.
- Exactly 18 ordered, pairwise-distinct PASS checks and 18 matching executions.
- Every execution has exactly `check_id`, `command_argv`, `evidence`,
  `evidence_schema`, `exit_code_u64` and `provenance_sha256`.
- Every per-check object has exactly fourteen keys and binds containment,
  contract, environment, executable bindings and current source inventory.
- The aggregate consumer imports no runner helper and recalculates all shared
  context from the selected resolved root.
- Production containment is `tetra.workflow.g5-systemd-scope.v2`, requires a
  terminal-zero cgroup and applies fail-closed Landlock before command exec.
- `/mnt`, original-root and `/proc/*/root/mnt` unbound aliases are unreadable;
  only sealed-manifest source bytes plus fixed runtime/cache roots are visible.
- Same-tool checks share one provenance digest; different tool groups cannot
  replay one another's provenance in rank-5 closeout.
- V1 schema and any V1 receipt remain historical and cannot satisfy G5-G7.

### Ownership, lifecycle, failure and resources

The runner owns one per-check candidate and its create-once destination. The
aggregate consumer owns independent validation and the aggregate receipt. The
integration owner freezes the snapshot and serializes publication. Rank-5
closeout consumes only the complete V2 aggregate after renderer and reviews.

Any missing/extra/reordered field, different root, stale HEAD, source drift,
wrong executable or environment, nonterminal cgroup, readable unbound source,
Landlock failure, provenance mismatch, V1 row, mixed receipt or different
existing occupant fails before PASS/publication. Limits remain 18 checks,
8 MiB per source, 512 KiB aggregate receipt, 250000 inventory paths and
16 GiB inventory bytes; command output and time bounds remain runner-owned.

### Canonical source digests and provenance

`.workflow/tetra-v1-roadmap-ultra-rearchitecture/verification/run_g5_check_evidence.py` =
`f3a6e303dc0157d1b1e96065a27b03fda86e086b8b8c31488dc1477a42c8915a`.

`.workflow/tetra-v1-roadmap-ultra-rearchitecture/tests/test_run_g5_check_evidence.py` =
`d415a76dd0887c4065ecb71d0fec0baf7bc5abfc71d1940f5a9edcbf3d3d5941`.

`.workflow/tetra-v1-roadmap-ultra-rearchitecture/verification/capture_g5_validation_receipt.py` =
`cc63159a77a5c2b8743d6323a03cc783f654c3a1091c031cf643726e2119818b`.

`.workflow/tetra-v1-roadmap-ultra-rearchitecture/tests/test_capture_g5_validation_receipt.py` =
`a8731b9b033a2631e7c7c1629b470448f8e979f363c969b4a40ce47605d0a7f6`.

`docs/contracts/release/v1-g5-validation-receipt.v2.schema.json` =
`2ebdecf9fcac2b61d0db77f84b7121cc39d8c172dd2a61a358fadab4e1bb283a`.

`.workflow/tetra-v1-roadmap-ultra-rearchitecture/verification/capture_pre_g5_domain_evidence.py` =
`79269a82d5a6b0589718e244928a1ffc7006603d49029d21e30c5113e609ee69`.

`.workflow/tetra-v1-roadmap-ultra-rearchitecture/tests/test_capture_pre_g5_domain_evidence.py` =
`b58575536c09feff475fad10afa78158d759fcf027c2e34b59d42f261c8af699`.

`.workflow/tetra-v1-roadmap-ultra-rearchitecture/verification/capture_roadmap_closeout_authority.py`
=
`aff52745533edeac5aa57bea6051a402774852b4e26dfe72ead1d450399b0ef2`.

`.workflow/tetra-v1-roadmap-ultra-rearchitecture/tests/test_capture_roadmap_closeout_authority.py` =
`ce5b6377de5dfcbca58007e3aed6f6ea7a87a9c1afe08db87bb821ac8ced2393`.

`.workflow/tetra-v1-roadmap-ultra-rearchitecture/results/P563.md` =
`29c7cee92e21168659cc5af1381eb73e3fad4f8452abdffe7629e531407e4049`.

`.workflow/tetra-v1-roadmap-ultra-rearchitecture/reviews/P563.md` =
`a718623473e2e71218a428bce6a2ebf9bb64bd4d6bb463502d700d2fb52d199b`.

`.workflow/tetra-v1-roadmap-ultra-rearchitecture/results/P564.md` =
`b6928442b09cb1bd38f9cbf084a7bc40618888acec4ce44db4513a75f4d4e03c`.

`.workflow/tetra-v1-roadmap-ultra-rearchitecture/reviews/P564.md` =
`7e013a9999da106b0a4d6495d7a3f73ab1249802f958e0bb8e032211263f23bd`.

### Compatibility, negative examples and evidence gates

Compatibility boundary is exact: V1 stays readable as historical provenance;
only V2 is active. There is no adapter, rename, restamp or mixed-version mode.
Negative tests reject V1 schema/path/domain, missing or reordered executions,
wrong root/context, hostile env/PATH, executable substitution, source mutation,
unbound-source reads, lost terminal cgroup, duplicate evidence, same-tool
provenance divergence and cross-tool provenance replay.

Evidence gates are both focused suites, production alias/cgroup mutations,
pre-G5 and closeout suites, one renderer transaction, all roadmap validators,
18 fresh V2 rows, the aggregate V2 receipt and source-disjoint rank-5 replay.
Historical receipts are never renamed or restamped.

### Rejected alternatives, residual risks and change control

Rejected: V1 restamp, runner-importing consumer, ambient report reuse, partial
V2 rows and user-selected fallback. Residual risks are shared SHA-256 trust,
kernel/systemd behavior outside the tested host profile and future tool drift;
they require fresh bounded evidence, not a new architecture choice.

Any schema, field, path, domain, producer, command, environment, executable
closure, inventory, containment, limit, ownership or validation change needs a
versioned TD-019 successor. It invalidates all 18 rows, aggregate V2, pre-G5,
renderer projections, Graphify/overlay, final reviews, rank-5 closeout and
Todium finalization. No human approval or signature is asserted.

## Successor TD-019-V3 — Atomic evidence closure and zero-blocker transition

- Status: `DECIDED`.
- Decision ID: `TD-019-V3`.
- Supersedes active authority: `TD-019-V2`.
- Historical decisions: `TD-019` and `TD-019-V2` remain readable provenance
  and cannot authorize a V3 execution, receipt or closeout.
- Sole active authority: `TD-019-V3`.
- Decision authority: `user-delegated autonomous technical adjudication by
  GPT-5.6 Sol Ultra`.
- Human approval or signature asserted: `none`.

### Problem

The G5 closure path needs one implementable, acyclic and fail-closed contract
that joins the accepted corrective-admission authority, the current live
`155/CLOSED13` boundary, nine typed evidence classes, one 19-step atomic
transition and the later G5 evidence sequence. TD-019-V2 does not encode that
post-admission authority and transition.

A canonical ancestor must not embed a digest of a descendant receipt, review
or terminal output that binds the ancestor. Doing so creates a ledger to
receipt to ledger hash cycle and makes deterministic materialization
impossible.

### Current observed state

- P635 and P639 are the accepted active authors.
- P636 and P640 are the independent non-author acceptances.
- P633, P634, P638 and P631 are accepted targeted rechecks.
- P662 and P663 establish the current live boundary.
- The live pair contains 155 rows and exact state `CLOSED13`.
- The corrective source, typed review, seal and apply authority are published
  as create-once, regular, single-link, mode `0444` artifacts.
- The guarded corrective apply returned `PASS`; the exact retry returned
  `CURRENT` and left no transaction residue.
- The transition plan is `AWAITING_MEASURED_BINDINGS`; no terminal transition,
  nine-class receipt set or terminal ledger digest is claimed to exist.

### Hard constraints

1. V3 is the only active TD-019 authority. V1 and V2 are historical only.
2. The accepted P635/P639 design family cannot be substituted by P637, P630,
   P632, P629, P621 or P626.
3. The preboundary is exactly 155 rows with live P0/P1 `1/135`, IAV `75`,
   CLOSED `13`, duplicate `5` and rejected `1`.
4. The terminal boundary is exactly 155 rows with live P0/P1 `0/0`, IAV `0`,
   CLOSED `149`, duplicate `5` and rejected `1`.
5. Exactly 136 unique inherited findings close through 19 ordered private
   steps. No serial public intermediate blocker state is allowed.
6. The nine evidence classes, paths, schemas, producers and fixed order below
   are ABI. No fallback, discovery or user-selected alternative exists.
7. All future receipt, review and terminal-output digests are measured after
   their inputs stabilize and are written only into the later `SEALED` plan.
8. No future descendant digest may appear in this decision.
   The validator freezes the exact ordered sequence of every standalone
   64-hex token in the whole active V3 section. The token grammar is independent
   of Markdown list, table, prose and code-fence presentation. Any missing,
   extra, duplicated, reordered or case-substituted token fails closed.
9. Generated projections are produced by one renderer transaction and are not
   hand-edited.
10. Technical closure needs no user approval. A7-RC, A7-FINAL, credentials,
    private keys, legal sign-off and external publication remain out of scope.

### Affected modules and contracts

- Technical decision ledger and all decision projections.
- Canonical roadmap model, renderer and sixteen generated outputs.
- Blocker ledger JSON and Markdown projection.
- Corrective-admission source, typed review, seal and apply authority.
- Zero-blocker plan, schema, executor and mutation tests.
- Pre-G5 prerequisite and domain evidence producers, schemas and reviews.
- G5 V2 per-check and aggregate evidence, Graphify evidence and closeout.
- Protected-overlay, line-authority, refresh and source-inventory evidence.
- Final reviews, Todium terminal state and release-evidence consumers.

### Alternatives and weighted decision matrix

Weights are correctness 25, security 20, single authority 15, boundedness 10,
ABI safety 10, machine proof 10, performance 3, maintenance 4 and cost 3.
Scores are 1 through 5.

| Alternative | C | S | A | B | ABI | P | F | M | I | Total |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Ambient or manual prerequisites | 1 | 1 | 2 | 2 | 2 | 1 | 4 | 3 | 4 | 161 |
| One monolithic G5 transaction | 3 | 3 | 2 | 3 | 2 | 2 | 3 | 2 | 3 | 261 |
| Typed prerequisites and atomic closure | 5 | 5 | 5 | 5 | 4 | 5 | 4 | 4 | 3 | **477** |

The weight sum is exactly 100. Each total is:
`25*C + 20*S + 15*A + 10*B + 10*ABI + 10*P + 3*F + 4*M + 3*I`.

Selected design: typed prerequisites, byte-bound independent reviews, one
sealed atomic blocker transition and a linear post-transition evidence chain.
It wins on correctness, fail-closed security, single authority and
machine-checkable evidence without sacrificing the full V1 scope.

### Selected design

The integration owner first publishes V3 and completes its source/version
cascade. One renderer transaction then stabilizes all canonical projections.
Nine typed evidence receipts and nine independent reviews bind the stable
preboundary. A create-once `SEALED` plan binds their measured bytes and a
disposable simulation's measured terminal pair. One exclusive guarded
transaction closes all 136 inherited findings through 19 private steps and
publishes only the terminal pair. Graphify, 18 G5 V2 rows, the aggregate V2
receipt and final G5 verification follow causally.

The trust graph is linear and acyclic:

```text
V3 and frozen source bytes
  -> one renderer transaction
  -> nine typed receipts
  -> nine independent reviews
  -> SEALED zero-blocker plan
  -> atomic terminal blocker pair
  -> same-HEAD Graphify
  -> 18 G5 V2 rows
  -> aggregate G5 V2
  -> final G5 verification
```

### Exact authority vector

Active authors, in order:

```text
results/P635.md
reviews/P635.md
results/P639.md
reviews/P639.md
```

Independent acceptances, in order:

```text
results/P636.md
reviews/P636.md
results/P640.md
reviews/P640.md
```

Accepted targeted rechecks, in order:

```text
results/P633.md
reviews/P633.md
results/P634.md
reviews/P634.md
results/P638.md
reviews/P638.md
results/P631.md
reviews/P631.md
```

Live-boundary evidence, in order:

```text
results/P662.md
reviews/P662.md
results/P663.md
reviews/P663.md
```

Execution-manifest authority, in order:

```text
results/P625.md
reviews/P625.md
results/P664.md
reviews/P664.md
```

P625 is an evidence-complete `REPAIR_REQUIRED` execution manifest. Its two
admitted ordering findings are closed in the accepted corrective family and
current live boundary. P664 is the fresh `ACCEPTABLE` current-byte audit that
selects P625's repaired M00-M07 sequence. This vector owns execution order; it
does not replace or join the P635/P639 active corrective-author vector.

Typed-review materialization ancestor, in order:

```text
results/P661.md
reviews/P661.md
reviews/corrective-finding-admission-acceptance.v1.json
```

P661 and its accepted review bind the exact 13,558-byte non-author candidate.
The published canonical typed review is byte-identical and has SHA-256
`4719b7d58f704a8997ead5fe22ba6d52d325caae586e6903536752da38c9da98`.

P637, P630, P632 and P629 are rejected provenance. P621 and P626 are
transitive historical provenance. None may be promoted, aliased or treated as
an active fallback.

### Exact invariants and counter equations

The current published preboundary equation is:

```text
admitted_total=155
new_admitted_p1=123
live_unresolved_p0=1
live_unresolved_p1=135
integrated_awaiting_verification=75
closed=13
duplicate_of=5
rejected_invalid_finding=1
state_count_sum=155
```

The required terminal equation is:

```text
admitted_total=155
new_admitted_p1=123
live_unresolved_p0=0
live_unresolved_p1=0
integrated_awaiting_verification=0
closed=149
duplicate_of=5
rejected_invalid_finding=1
state_count_sum=155
```

Every intermediate private state has `admitted_total=155`, duplicate `5` and
rejected `1`. The exact ordered steps are:

| Step | Class | Targets | After P0/P1 | After CLOSED |
| --- | --- | ---: | ---: | ---: |
| B01 | BLOCKER_VALIDATOR | 2 | 1/133 | 15 |
| B02 | BLOCKER_VALIDATOR | 5 | 1/128 | 20 |
| B02A | BLOCKER_VALIDATOR | 3 | 1/125 | 23 |
| B03 | REFRESH_V3 | 5 | 1/120 | 28 |
| B04 | FINAL_RENDER | 1 | 1/119 | 29 |
| B05 | FINAL_RENDER | 1 | 1/118 | 30 |
| B06 | P31_RENDER | 1 | 1/117 | 31 |
| B07 | P31_RENDER | 6 | 1/111 | 37 |
| B08 | P31_RENDER | 2 | 1/109 | 39 |
| B09 | SCHEMA_DECISIONS | 18 | 1/91 | 57 |
| B10 | SCHEMA_DECISIONS | 4 | 1/87 | 61 |
| B11 | SCHEMA_DECISIONS | 10 | 0/78 | 71 |
| B12 | SCHEMA_DECISIONS | 1 | 0/77 | 72 |
| B13 | META_CONTRACTS | 64 | 0/13 | 136 |
| B14 | GRAPH_VALIDATOR | 5 | 0/8 | 141 |
| B15 | GRAPH_VALIDATOR | 3 | 0/5 | 144 |
| B16 | LINE_AUTHORITY | 3 | 0/2 | 147 |
| B17 | LINE_AUTHORITY | 1 | 0/1 | 148 |
| B18 | ABR_CURRENT | 1 | 0/0 | 149 |

The target sum is exactly 136. The only P0 closes in B11. Each finding ID
appears exactly once. A different order, count, class or terminal equation
fails closed.

### Nine fixed evidence classes and ABI paths

`WORKFLOW_ROOT` means exactly:

```text
.workflow/tetra-v1-roadmap-ultra-rearchitecture
```

Stored paths below are `WORKFLOW_ROOT`-relative UTF-8 byte strings. They are
not absolute, normalized, symlink-resolved or current-directory aliases.

The fixed class order is:

```text
BLOCKER_VALIDATOR
FINAL_RENDER
REFRESH_V3
P31_RENDER
SCHEMA_DECISIONS
META_CONTRACTS
GRAPH_VALIDATOR
LINE_AUTHORITY
ABR_CURRENT
```

#### BLOCKER_VALIDATOR

```text
receipt  verification/pre-g5-prerequisite-evidence/blocker-validator.v1.json
review   reviews/pre-g5-blocker-validator-acceptance.v1.json
schema   verification/pre-g5-prerequisite-evidence.v1.schema.json
producer verification/capture_pre_g5_prerequisite_evidence.py
```

#### FINAL_RENDER

```text
receipt  verification/pre-g5-prerequisite-evidence/final-render.v1.json
review   reviews/pre-g5-final-render-acceptance.v1.json
schema   verification/pre-g5-prerequisite-evidence.v1.schema.json
producer verification/capture_pre_g5_prerequisite_evidence.py
```

#### REFRESH_V3

```text
receipt  verification/pre-g5-domain-evidence/refresh-v3.v1.json
review   reviews/pre-g5-refresh-v3-acceptance.v1.json
schema   verification/pre-g5-domain-evidence.v1.schema.json
producer verification/capture_pre_g5_domain_evidence.py
```

#### P31_RENDER

```text
receipt  verification/pre-g5-domain-evidence/p31-render.v1.json
review   reviews/pre-g5-p31-render-acceptance.v1.json
schema   verification/pre-g5-domain-evidence.v1.schema.json
producer verification/capture_pre_g5_domain_evidence.py
```

#### SCHEMA_DECISIONS

```text
receipt  verification/pre-g5-domain-evidence/schema-decisions.v1.json
review   reviews/pre-g5-schema-decisions-acceptance.v1.json
schema   verification/pre-g5-domain-evidence.v1.schema.json
producer verification/capture_pre_g5_domain_evidence.py
```

#### META_CONTRACTS

```text
receipt  verification/pre-g5-domain-evidence/meta-contracts.v1.json
review   reviews/pre-g5-meta-contracts-acceptance.v1.json
schema   verification/pre-g5-domain-evidence.v1.schema.json
producer verification/capture_pre_g5_domain_evidence.py
```

#### GRAPH_VALIDATOR

```text
receipt  verification/pre-g5-domain-evidence/graph-validator.v1.json
review   reviews/pre-g5-graph-validator-acceptance.v1.json
schema   verification/pre-g5-domain-evidence.v1.schema.json
producer verification/capture_pre_g5_domain_evidence.py
```

#### LINE_AUTHORITY

```text
receipt  verification/pre-g5-domain-evidence/line-authority.v1.json
review   reviews/pre-g5-line-authority-acceptance.v1.json
schema   verification/pre-g5-domain-evidence.v1.schema.json
producer verification/capture_pre_g5_domain_evidence.py
```

#### ABR_CURRENT

```text
receipt  verification/pre-g5-domain-evidence/abr-current.v1.json
review   reviews/pre-g5-abr-current-acceptance.v1.json
schema   verification/pre-g5-domain-evidence.v1.schema.json
producer verification/capture_pre_g5_domain_evidence.py
```

All 18 future path digests are intentionally absent here. Their current plan
fields remain null. Only a later measured `SEALED` plan may bind them.

### Deterministic M00-M11 execution order

#### M00 — quiesce and capture source boundary

Join all canonical and source writers. Preserve the protected dirty overlay
and six deleted `dumps/*`. Require no active transaction or residue. Measure
HEAD, branch, Todium revision, live pair and exact 3513 source equality.

#### M01 — integrate source, version and digest cascade

Append V3 through the canonical model, make it sole active authority and
propagate every changed version, schema, source inventory and digest consumer.
Old and new authority cannot be active together.

The accepted P635/P639 corrective-admission family is the sole semantic
successor for the six P610/P618/P624/P625 findings. Its current producer and
test are respectively:

```text
.workflow/tetra-v1-roadmap-ultra-rearchitecture/verification/
apply_corrective_finding_admission.py
.workflow/tetra-v1-roadmap-ultra-rearchitecture/verification/
test_apply_corrective_finding_admission.py
```

The provisional P625 names `admit_p610_p618_findings.py` and
`test_admit_p610_p618_findings.py` are superseded historical spellings. They
MUST NOT be materialized, selected or admitted as a second producer family.

After the one successful 149-to-155 publication, the V1 source receipt, seal
and apply authority are retained historical execution evidence. M02 MUST NOT
overwrite them, replay them as current against later source bytes or claim a
post-publication `--apply` retry. The corrective-admission test instead creates
and checks a fresh temporary-root receipt with explicit `--root`, constructs
the candidate from the immutable 149-row fixture and proves that its published
pair is byte-identical to the current 155-row pair.

#### M02 — pre-render focused verification

Run the prerequisite, domain, G5, zero-transition and corrective-admission
focused suites, decision validator, negative fixtures, Python compilation,
strict line validation and `git diff --check`. Repair source bytes on failure.

Each focused unittest is one exact discover invocation. Let `WF` be
`.workflow/tetra-v1-roadmap-ultra-rearchitecture`; the argv is exactly
`python3 -B -m unittest discover -s WF/<directory> -p <pattern>`. Its selected
set is the single file named by `<pattern>`. Missing and broad patterns are
invalid authority, even if unittest returns success.

```text
M02_DISCOVER_V1_BEGIN
DOMAIN|tests|test_capture_pre_g5_domain_evidence.py
PREREQUISITE|tests|test_capture_pre_g5_prerequisite_evidence.py
G5_CHECK|tests|test_run_g5_check_evidence.py
G5_RECEIPT|tests|test_capture_g5_validation_receipt.py
ZERO_TRANSITION|verification|test_execute_zero_blocker_transition_plan.py
CORRECTIVE_ADMISSION|verification|test_apply_corrective_finding_admission.py
M02_DISCOVER_V1_END
```

#### M03 — one final sixteen-output renderer transaction

With one renderer owner and no input writer, run `render_roadmap.py --write`,
two `--check` passes, G4 consistency and full roadmap validation. Require exact
task, edge, phase, dependency and decision set equality.

#### M04 — line successor, final overlay and sequence-0003

Publish the machine-artifact successor and join all source writers. Perform the
single final mutating protected-overlay recapture, then immediately create and
check the `PROTECTED_OVERLAY_RECAPTURE` G5 V2 row. Only after that row is
current may sequence-0003 be produced and verified. Every later overlay check
is read-only.

#### M05 — create nine typed receipts

Create and check the nine receipts in the frozen class order. The seven domain
classes may use only these joined waves of at most three disjoint writers:

```text
(REFRESH_V3, P31_RENDER, SCHEMA_DECISIONS)
(META_CONTRACTS, GRAPH_VALIDATOR, LINE_AUTHORITY)
(ABR_CURRENT)
```

#### M06 — independent review of nine receipts

Publish one create-once non-author review per receipt. Require exact class and
subject binding, `decision=ACCEPTED`, distinct reviewer/author IDs, zero P0/P1
and the frozen autonomous technical decision authority.

#### M07 — seal and execute atomic blocker transaction

Measure all V3 inputs and disposable terminal simulation outputs. Refresh the
plan authority bindings and the executor's normalized frozen-design commitment
together. Only then fill measured digest fields and change the plan to
`SEALED`. Validate the plan, execute once to publish the measured terminal
pair, and execute again as an exact byte-idempotent terminal retry. Require
identical terminal bytes, hashes and equations plus no residue. This
zero-transition ABI does not inherit corrective-admission `PASS/CURRENT`
outcomes.

#### M08 — Graphify and same-HEAD receipt

After the last versioned byte and terminal pair stabilize, run Graphify update
and check-update, then create and check the same-HEAD receipt. No later
versioned-source write is allowed.

#### M09 — seventeen remaining G5 rows and overlay recheck

The `PROTECTED_OVERLAY_RECAPTURE` row already exists from M04. Check it
read-only without invoking any mutating overlay recapture. Create and check
only the other 17 rows, in exact `CHECK_SPECS` order and the fixed disjoint
waves from P625. Across all 18 rows, each create-once row must bind its argv,
execution environment, containment, executable closure, source inventory,
outputs and provenance.

#### M10 — aggregate G5 and immediate replay

The source-disjoint aggregate consumer validates all 18 ordered V2 rows,
publishes the aggregate V2 receipt and immediately replays it without importing
runner helpers or accepting V1 evidence.

#### M11 — final G5 verification join

Join every evidence lane. Require all 18 rows, aggregate V2, blocker terminal
equation, Graphify receipt, overlay and final verification to agree on the
same immutable source boundary before G5 can close.

No phase may skip an earlier M-step. Only the explicitly listed disjoint work
may run in parallel, and every later consumer waits for its predecessor join.

### Ownership and lifecycle

- The root integration owner is the sole writer of the canonical model,
  technical ledger, source/digest cascade and final renderer transaction.
- One blocker transaction owner holds the exclusive shared blocker lock from
  recovery and authentication through durable pair publication.
- The zero-transition executor owns private intermediate states, journal and
  recovery. Private states are never public authority.
- Each evidence producer owns one fixed receipt path and no review path.
- Each independent reviewer owns one fixed review path and cannot review a
  producer, schema or receipt it authored.
- The renderer owns only generated projections; generated bytes never own a
  decision or source authority.
- Graphify, G5 aggregate and closeout consumers own only their causal outputs.

Lifecycle states are `AWAITING_MEASURED_BINDINGS`, `SEALED`, `EXECUTING`
and `TERMINAL`. Only a fully measured, accepted and unexpired `SEALED` plan
may enter `EXECUTING`. An exact terminal retry creates no new lifecycle state
and must preserve the terminal pair byte-for-byte. Corrective-admission
`CURRENT` is not a zero-transition lifecycle state. A crash recovers to the
exact predecessor or exact terminal pair; a mixed pair is never accepted.

### ABI and data layout

- Corrective batch schema: `tetra.workflow.blocker-admission-batch.v1`.
- Finding ABI: `TETRA_BLOCKER_FINDING_V1`.
- Journal ABI: `tetra.workflow.corrective-finding-admission-transaction.v2`.
- Atomicity scope: `SUPPORTED_LOCKING_READERS`.
- Source authority count: exactly `3513`.
- Plan contract: closed V1 JSON schema with exactly 19 ordered steps.
- Evidence review decision: exactly `ACCEPTED`.
- Independent mutation verdict: exactly `ACCEPT`.
- The two values are distinct fields; no compatibility alias exists.
- JSON authority artifacts use canonical RFC 8785 JCS UTF-8 plus one LF.
- Every binding carries exact role, stored path, decimal bytes and lowercase
  raw SHA-256.
- Create-once authority files are regular, single-link, mode `0444`.

The active live pair paths are exactly:

```text
blocker-burndown.json
blocker-burndown.md
```

### Concurrency and memory ordering

Publication uses `O_CREAT|O_EXCL|O_NOFOLLOW`, file fsync, parent-directory
fsync, bounded reread and exact byte revalidation. The blocker transaction
retains every authenticated reference before its first rename, validates all
references again after each pair replacement and holds one exclusive shared
lock through recovery, validation and publication.

The JSON and Markdown live pair is one supported-reader transaction. Readers
must use the shared locking protocol; unsupported ambient readers receive no
cross-file atomicity claim. `PREPARED` crash state rolls back to the exact
predecessor. `VALIDATED` commits only the exact terminal pair. Any mixed,
stale or foreign pair rejects.

Parallel work is limited to fixed disjoint producer waves. Canonical writes,
renderer publication, plan sealing, blocker publication, aggregate capture and
final verification are serialized by causal rank. A second thread pool,
second blocker owner or concurrent canonical writer is forbidden.

### Resource limits

The corrective-admission limits are exact:

```text
batch_bytes_u64=65536
seal_bytes_u64=262144
review_bytes_u64=262144
source_receipt_bytes_u64=262144
apply_authority_bytes_u64=65536
authority_bytes_u64=1048576
fixture_json_bytes_u64=1048576
fixture_markdown_bytes_u64=262144
retained_reference_count_u64=36
retained_aggregate_bytes_u64=20971520
ordinary_source_bytes_u64=16777216
proof_case_source_bytes_u64=67108864
source_aggregate_bytes_u64=268435456
```

The action admits exactly 35 unique retained references; its closed path set
rejects any extra reference while the numeric safety cap remains 36. An
ordinary source over 16 MiB is rejected before its first payload read. Only
this exact path receives the 64 MiB exception:

```text
docs/contracts/release/v1-roadmap-proof-cases.v1.json
```

The unique source aggregate is at most 256 MiB. The source-path count is at
most 4096.

Receipt production uses at most three disjoint writers. Each receipt has one
review. Exactly nine receipts, nine reviews, 19 steps, 136 targets and 18 G5
V2 rows are allowed. Seal-producer and local apply commands have fixed
30-second timeouts; evidence commands retain their contract-owned bounds.

### Failure and rollback behavior

Missing, extra, reordered, stale, mutable or aliased authority fails closed.
So do a wrong class, path, schema, producer, digest, counter, source set,
review decision, reviewer identity, command, environment, occupant, mode,
link count, timeout, terminal pair or causal order.

Before the first live-pair rename, any failure removes only private output.
After a crash in `PREPARED`, recovery restores the authenticated predecessor.
After `VALIDATED`, recovery accepts only the exact terminal pair. A partial,
mixed or foreign pair is rejected and cannot be promoted by a retry.

Failed create-once output is removed before parent-directory fsync. An existing
occupant is never overwritten. Source or identity drift invalidates the plan
and requires fresh measurement; it does not trigger an in-place restamp.

### Migration and compatibility

TD-019 and TD-019-V2 remain readable for audit but cannot satisfy V3. V1 G5
receipts remain historical; only the provenance-bound G5 V2 family can satisfy
M09-M11. There is no adapter, rename, restamp, mixed-version mode or ambient
report fallback.

The current `155/CLOSED13` pair is the only V3 preboundary. The earlier
149-row pair and pre-admission authorities remain historical. Migration is one
forward transaction: publish V3 and its cascade, collect typed evidence, seal
the measured plan, atomically publish `155/CLOSED149`, then produce downstream
same-HEAD evidence.

Unavailable future evidence is not fabricated and is not an architecture
blocker. Its producer, command family, fixed schema, path, consumer and failure
condition are already fixed here. Its digest becomes authority only after
actual create-once production and independent acceptance.

### Negative tests

Acceptance must reject at least:

- V1 or V2 active-authority substitution after V3 publication;
- promotion of P637, P630, P632, P629, P621 or P626;
- a future descendant digest embedded in V3;
- a descendant digest expressed as a list, table row, prose, code fence or
  bare token anywhere in the active V3 section;
- a receipt or review digest predicted before production;
- missing, extra, reordered or duplicated evidence class;
- receipt/review class substitution or path aliasing;
- self-review or `decision` other than exact `ACCEPTED`;
- `mutation_verdict` other than exact `ACCEPT`;
- source count other than 3513 or source-set digest drift;
- ordinary source at 16 MiB plus one byte with any payload read;
- unique source aggregate at 256 MiB plus one byte with any payload read;
- retained-reference count above 36;
- wrong preboundary, target count, step order or terminal equation;
- the P0 closing outside B11;
- one finding ID appearing in two steps;
- journal, temporary or backup residue after success or recovery;
- stale, expired, missing or substituted apply authority;
- source, seal, review, batch or apply-authority joint substitution;
- `PREPARED` mixed-pair promotion or `VALIDATED` nonterminal pair;
- second writer, second blocker owner or publication without shared lock;
- renderer/projection divergence or manual generated-output edit;
- stale Graphify HEAD, dirty-overlay substitution or deleted-dump restoration;
- V1/V2 G5 mixing, runner-helper import or provenance replay;
- false human approval, signature, credential or publication claim.

The exact corrective mutation vector M001-M044 from P639 remains mandatory.

### Evidence gates

V3 is integrated only when:

1. canonical decision validation proves V3 sole active and V1/V2 historical;
2. P635/P639 authority and P636/P640 acceptance digests match current bytes;
3. P633/P634/P638/P631 targeted rechecks remain byte-identical;
4. P662/P663 live-boundary evidence replays on the current pair;
5. the corrective seal/source/review/apply chain revalidates exact bytes;
6. the version/source cascade has no simultaneous old/new active authority;
7. focused suites, closed-schema mutations and strict lines pass;
8. one renderer transaction yields exact set equality for all projections;
9. all nine receipts and nine independent reviews are measured and accepted;
10. a `SEALED` plan binds those measured descendants and a measured terminal;
11. first execution publishes the measured terminal pair, exact retry is
    byte-idempotent, hashes and equations agree, and residue is zero;
12. the terminal pair is exactly `155/CLOSED149` and projections agree;
13. Graphify and all 18 provenance-bound G5 V2 rows use the same HEAD;
14. aggregate G5 V2 and immediate source-disjoint replay pass;
15. every invalidated downstream consumer is refreshed before finalization.

No item above is a human approval gate. Agent review evidence is not a human
signature.

### Current provenance and source digests

All paths in this subsection are `WORKFLOW_ROOT`-relative.

- Historical prefix byte count: `274397`.
- Historical prefix SHA-256:
  `45ba320062fff9b4e7517c57f3467ee1a3f9ad1419c2acee6ae305abd06444c3`.
- `.workflow/tetra-v1-roadmap-ultra-rearchitecture/results/P674.md` =
  `56e598bee1c5b938ea4e98a06afbb370dfa33595478f0dbbf0e8353b48708573`.
- `.workflow/tetra-v1-roadmap-ultra-rearchitecture/results/P677.md` =
  `1e15831e240aa6135e42cb43871890ec36eb90945b90fee65ff03176df63ee7d`.

```text
M02_REPAIR_PROVENANCE_V1_BEGIN
RESULT_BEGIN|AUTHOR_RESULT|P691
path=.workflow/tetra-v1-roadmap-ultra-rearchitecture/results/P691.md
bytes_u64=8214
sha256=5a81d1e5a49fe6b6faad82ec4dd38aadeea456bed847e8bced5d31d440c41b43
RESULT_END
RESULT_BEGIN|REVIEW_RESULT|P698
path=.workflow/tetra-v1-roadmap-ultra-rearchitecture/results/P698.md
bytes_u64=7403
sha256=e114f145fcabeb74992ae1b4331979b85745f182f1dc918a841c1c347737dd28
RESULT_END
RESULT_BEGIN|REVIEW_RESULT|P699
path=.workflow/tetra-v1-roadmap-ultra-rearchitecture/results/P699.md
bytes_u64=9802
sha256=af30b97bc77da5b402638dc24490c13cb07810a22d96cec847c6b65e39eb36c2
RESULT_END
M02_REPAIR_PROVENANCE_V1_END
```

| Artifact | SHA-256 |
| --- | --- |
| P635 result | `4fdd4369da4c762744b7dc50ff528060ad3f2e44fbf6bd72cbb3c3f4fc3d5ef1` |
| P635 review | `d50811e3a33297bfb2d32d28fd79de6eb9c716cfab9449c257f7d355289a47aa` |
| P636 result | `338a5c8ff5fd45115ac54bc0070bf32b346e6d4920ebe5d7d8f26fc5a6d57662` |
| P636 review | `621a34b07464950cafb7f1c513e2e8de8e4657033d71253c059f89657c515e49` |
| P639 result | `12bf425aaad843dcf5d5ac35be5c3ad81f096df0a8c33a56cdb625f6ecb9c9e7` |
| P639 review | `2c9e8de5730a3734790209f272bbf925948b6d8d760797afd70791fdbe9f06b1` |
| P640 result | `bbac1d61dcdc7f912cf44ec8ad786a522292031bb492d3da1e96f6451856720f` |
| P640 review | `0f972c0fafc389ce806883e7a4bbdbfd8916e325b60689c9fdd66568508d8f18` |
| P633 result | `7cf7e7659f8f80243dc628ef2c94d4ff0d1b5fd8a6500f381665e716aabcb063` |
| P633 review | `f8e0f2ae5b97f898813228ad659435d05088314d8d7e8a417f1f7612719b5244` |
| P634 result | `d14fbe0d0001a937e210fcaad3b8fad95e23976ef9a2c73de25852b6253b42a4` |
| P634 review | `9b4ba36b57447e88f34030861ca2e9b92ef1932d0d0952299fde915cf2d38630` |
| P638 result | `6754b496170f16085881c3dbe2a2c34eeaf447619f577c867ca9d6eef28b7937` |
| P638 review | `11687f1fe3187733bc471f72a2339c0b1c7d159a0f9ca066cd9313eda91df621` |
| P631 result | `27c9602290187fd3761048cd28f34e4f10598144a1b2ff842ba08700c2381478` |
| P631 review | `d066f8ca37bec6c4db1c3c5e929fd513bf9a8c89a33235dbb49d91d678e1ea5a` |
| P662 result | `f58b39ef0a2ece97c058760655a3ec4fd0efacca3c9318384120dc6a4267c45d` |
| P662 review | `3bebfa115b42275a85001ec4f11f20794937445efd3dcacaa20dc33c333b47be` |
| P663 result | `e3913a864bbafe2f43a5c74834c576a6bfc95915f65dcd6bcbddb1de5e3c8d09` |
| P663 review | `e00eb87120f815f17c619962f48fc42d5ed43d3ec650abe3b0ce8094fb254ba4` |
| P625 result | `649db1f71250498963ce82492589aec2f3a1fd0e267ce7b9679c7a93224647eb` |
| P625 review | `80a7a5267ec4f3da72375c7fd78cdce864ce6dc1e9d717c96b1ab87c0e41613f` |
| P664 result | `29c28973e19e6498f2919b5bcbd5b5303eb5e7a4083b5caaf732ba205767e108` |
| P664 review | `2aebbeaa734e2adb92d46d25b8aa4082c60ed739fe4e0d24c1a34d9a098d1c8b` |
| P661 result | `e1940da0655621c335e668679a4ce8e42750cdabe4922940c0f2ab958dfcfa04` |
| P661 review | `9cb1ab0aff6ed16e1fec853bd62b9a96323954a94fa5d9325cb5cf25dfa33547` |

Corrective-admission live artifacts:

| Artifact | SHA-256 |
| --- | --- |
| Source receipt | `4b0bbad13fbee2e25ef4b37f32567b061d4bfbcf147fcf4e2891b82b03b39fb1` |
| Typed review | `4719b7d58f704a8997ead5fe22ba6d52d325caae586e6903536752da38c9da98` |
| Corrective seal | `9a9fd6981d516daaef657c6783b9401dfcc0da93e9539c6c2e879050f4e91ee8` |
| Apply authority | `600325f96bd5e6eda7b3ac5b8cdbad2db6467eda0bcd85d158c76955839ad797` |

Current boundary and unsealed plan:

| Artifact | SHA-256 |
| --- | --- |
| Live blocker JSON | `0b1e31478424beafdf1488e85363a7e103de0d470431284f7f46543214e184c9` |
| Live blocker Markdown | `e396ad9f9e623dab1d95cce617d13378945ff2e93f9e1fa5cdafe0961f153f94` |
| Unsealed transition plan | `a401927c7e31b8b7430de8513755afe3d8bf1e9d9a2c40fa2ed580ffbca899eb` |

The plan digest above identifies the current
`AWAITING_MEASURED_BINDINGS` instance. It is not a terminal seal and cannot
authorize M07. No future receipt, review, terminal pair, Graphify, G5 or
closeout digest is asserted by this decision.

### Independent reviewers and review evidence

Primary independent reviewer agent IDs are:

```text
/root/p636_p635_reviewer
/root/p640_final_seal_reviewer
```

Accepted targeted reviewer IDs are:

```text
/root/p633_p630_reviewer
/root/p634_admission_abi_reviewer
/root/p636_p637_reviewer
/root/p631_seal_reviewer
```

P663 is the fresh independent live-boundary acceptance artifact. None of these
agent reviews is represented as a human signature or external publication
approval.

### Rejected alternatives

- Ambient or historical report reuse is rejected because it cannot prove
  same-byte freshness, exact command identity or current authority.
- A monolithic G5 transaction is rejected because it mixes causal ranks,
  creates self-reference pressure and cannot isolate evidence-class failures.
- Serial publication of 19 blocker intermediates is rejected because readers
  could observe partial closure and recovery would admit mixed authority.
- Future-digest embedding is rejected because it creates an ancestor and
  descendant hash cycle.
- Dual V2/V3 active authority, compatibility aliases and user-selected
  fallback are rejected because they destroy single-owner determinism.
- Human approval as a substitute for technical evidence is rejected.

### Residual risks and nonclaims

Residual risks are shared SHA-256 assumptions, a shared producer/schema defect,
supported-locking-reader compliance and external tool behavior during later
evidence production. Independent mutation suites, source-disjoint consumers,
retained references, bounded reads and same-snapshot replay limit those risks.
They do not reopen an architecture decision or require a user choice.

This decision does not claim that the terminal blocker pair, nine descendant
receipts, nine descendant reviews, 18 G5 V2 rows, Graphify receipt, aggregate
G5 V2 receipt, final reviews or closeout authority already exist. It does not
commit, push, tag, publish a release, access credentials or private keys, or
assert legal approval.

### Change control and invalidation

Any change to an active authority path or digest, class order, evidence path,
schema, producer, review ABI, command, counter, step, finding assignment,
source count, ownership rule, lifecycle, lock protocol, resource limit,
failure behavior, compatibility boundary or digest domain requires a versioned
TD-019 successor.

Such a change invalidates the transition plan and seal, all affected typed
receipts and reviews, renderer projections, blocker terminal evidence,
Graphify evidence, all 18 G5 V2 rows, aggregate G5 V2, final reviews, closeout
authority and Todium finalization. An identity, byte or HEAD change requires
fresh evidence; no in-place restamp is permitted.

A pure future measurement that fills an already frozen null digest field in a
new create-once `SEALED` plan follows this decision and does not itself require
a new architecture decision. Any semantic or ABI change does.

Decision authority:
`user-delegated autonomous technical adjudication by GPT-5.6 Sol Ultra`.

Status: `DECIDED`.
## Successor TD-019-V4 — 162-row atomic evidence closure

- Status: `DECIDED`.
- Decision ID: `TD-019-V4`.
- Supersedes active authority: `TD-019-V3`.
- Historical decisions: `TD-019`, `TD-019-V2`, and `TD-019-V3` remain readable
  provenance and cannot authorize a V4 execution, receipt, or closeout.
- Sole active authority: `TD-019-V4`.
- Decision authority: `user-delegated autonomous technical adjudication by
  GPT-5.6 Sol Ultra`.
- Human approval or signature asserted: `none`.

### Problem

The accepted admission and repair chain extended the canonical blocker ledger
from the V3 `155/CLOSED13` boundary to `162/CLOSED20`. Seven admitted findings
are already closed and are not members of the inherited 136-finding transition
vector. V3 and its V1 plan cannot authorize the current boundary without
silently changing a frozen counter ABI.

### Current observed state

The current pair is exactly 162 rows, `CLOSED20`, live P0/P1 `1/135`, duplicate
`5`, and rejected `1`. `P703-P1-01`, both P721 findings, P728, P731, and both
P735 findings are closed. P739 proves the installed repair bytes; P740 defines
the four-row terminal admission; P741 and P742 independently accept its
authority, historical compatibility, and actual crash recovery.

### Hard constraints

1. V4 is the sole active TD-019 authority; V1, V2, and V3 are historical only.
2. The preboundary is exactly `162/CLOSED20`, live P0/P1 `1/135`.
3. The terminal is exactly `162/CLOSED156`, live P0/P1 `0/0`, closed P0/P1
   `1/155`, duplicate `5`, and rejected `1`.
4. The exact V3 target vector remains 136 unique IDs in the same 19 steps and
   nine evidence classes.
5. The seven preclosed findings are immutable non-targets and remain byte-exact
   through simulation and publication.
6. V1 plan/schema and the full V3 decision are immutable historical artifacts.
7. V2 plan/schema are the sole active plan family and fail closed on V1 or V3
   substitution, 155 rows, `CLOSED13`, `CLOSED149`, or 137 targets.
8. No descendant receipt, review, terminal pair, Graphify, G5, or final-review
   digest is predicted here.
9. Technical closure requires no user choice. Only A7-RC, A7-FINAL,
   credentials, legal sign-off, and irreversible publication remain external.

### Affected modules and contracts

- The TD-019 family validator and its mutation suite.
- The zero-blocker V2 plan, closed schema, executor, and executor tests.
- The blocker ledger pair, retained-reference transaction, and evidence paths.
- The source inventory, corrective apply authority, and their tests.
- P219, P224, P245, P258, P265, and P269 active authority consumers when an
  exact active digest is present; historical decision bytes remain sealed.
- Renderer projections, G5 evidence, Graphify, final reviews, and Todium
  finalization as downstream invalidated consumers.

### Alternatives and weighted decision matrix

Weights are correctness 25, security 20, single authority 15, boundedness 10,
ABI safety 10, machine proof 10, performance 3, maintenance 4, and cost 3.
Scores are 1 through 5.

| Alternative | C | S | A | B | ABI | P | F | M | I | Total |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Rewrite V3 in place | 1 | 2 | 1 | 3 | 1 | 1 | 4 | 2 | 4 | 176 |
| Add seven findings to transition | 2 | 2 | 3 | 3 | 1 | 2 | 3 | 2 | 2 | 230 |
| V4 plus immutable non-targets | 5 | 5 | 5 | 5 | 5 | 5 | 4 | 4 | 3 | **487** |

The weight sum is 100. Each total is
`25*C + 20*S + 15*A + 10*B + 10*ABI + 10*P + 3*F + 4*M + 3*I`.

### Selected design and invariants

Select a versioned V4 decision plus V2 plan/schema. The V2 plan copies the V1
136-ID vector, 19-step order, class partition, evidence paths, and lifecycle.
It changes only the authority vector, preboundary/terminal equations, contract
identity, and explicit immutable non-target vector. Every B-step retains its
V1 live P0/P1 values, sets admitted total to 162, and adds seven to CLOSED.

The exact immutable non-target order is:

```text
P703-P1-01
P721-P1-01
P721-P1-02
P728-P1-01
P731-P1-01
P735-P1-01
P735-P1-02
```

The executor snapshots every non-target row before simulation and compares the
complete row after all 19 steps. A non-target mutation, target insertion, row
loss, reorder, or counter mismatch rejects before publication.

### ABI and data layout

- Plan schema: `tetra.workflow.zero-blocker-transition-plan.v2`.
- Contract version: `2`.
- Plan path: `verification/zero-blocker-transition-plan.v2.json`.
- Schema path: `verification/zero-blocker-transition-plan.v2.schema.json`.
- Source inventory count: exactly `3518`.
- Preboundary counters: admitted `162`, CLOSED `20`, live P0/P1 `1/135`.
- Terminal counters: admitted `162`, CLOSED `156`, live P0/P1 `0/0`.
- Target cardinality: `136`; step count: `19`; evidence classes: `9`.
- Authority bindings: exact ordered P739, P740, P741, and P742 results.
- JSON is strict UTF-8; schemas are closed Draft 2020-12 contracts.

### Ownership and lifecycle

Root is the sole writer of the decision ledger, active plan family, blocker
pair, source cascade, and renderer transaction. The executor owns one private
simulation and one exclusive blocker transaction. Evidence producers own only
their fixed receipts; non-author reviewers own only review receipts. Generated
projections never own source authority.

Lifecycle remains `AWAITING_MEASURED_BINDINGS -> SEALED -> EXECUTING ->
TERMINAL`. V1 cannot enter the V4 lifecycle. A V2 exact terminal retry is
byte-idempotent and creates no new state.

### Concurrency and memory ordering

One exclusive shared blocker lock covers recovery, retained-reference replay,
private simulation, both durable replacements, validation, and cleanup. The
predecessor or terminal pair is visible to supported locking readers; no
private B-step is public. File fsync precedes parent-directory fsync. A second
blocker owner, second renderer writer, or concurrent canonical writer is
forbidden.

### Resource limits

V3 limits remain unchanged: plan 1 MiB, schema 2 MiB, each receipt 1 MiB, each
review 256 KiB, retained references 64, retained bytes 256 MiB, source paths
4096, ordinary source 16 MiB, proof cases 64 MiB, and aggregate sources 256
MiB. Exactly nine receipts, nine reviews, 19 steps, and 136 targets are valid.

### Failure and rollback behavior

Any wrong identity, digest, schema, count, state, target, non-target, class,
path, review, source inventory, or authority fails before publication. A crash
recovers only the exact predecessor or exact terminal pair. Mixed, partial,
foreign, aliased, hard-linked, stale, or unsupported-version bytes are never
promoted. Failed private output is removed; an incumbent is never overwritten.

### Migration and compatibility

Migration is one-way from the historical V1 plan family to V2. V1 remains
readable for audit but cannot authorize current execution. No adapter, restamp,
dual-active mode, target-vector extension, user-selected fallback, or ambient
report reuse exists. Existing 136 targets and evidence class paths are binary
compatible; seven new closed rows are preserved as non-targets.

### Negative tests

Acceptance rejects at least:

- V1, V2, or V3 sole-active substitution after V4 publication;
- mutation, removal, reorder, or duplication of any successor heading;
- historical V3 prefix mutation or stale V4 source binding;
- admitted total 155, preboundary CLOSED13, or terminal CLOSED149;
- inclusion of any immutable non-target in a step;
- any non-target row mutation during simulation;
- 137 targets, a missing step, class reorder, or P0 closure outside B11;
- source count 3517 or a missing V2 schema source;
- stale plan/schema/executor/capture/apply source digest;
- predicted descendant digest or mixed V1/V2 receipt family;
- second writer, journal residue, mixed pair, or non-idempotent retry;
- hidden user-choice, human signature, credential, or publication claim.

### Evidence gates

V4 activates only after the candidate patch receives required non-author
acceptance and exact bytes are integrated. V2 schema validation, simulation,
non-target immutability, all six M02 suites on Btrfs and tmpfs, decision and
graph validation, Python compilation, strict lines, and `git diff --check`
must pass. The later single renderer transaction must restore exact 140-product
plus six-bootstrap task equality and 312 unified edges with zero cycles and
zero forward contradictions.

M02 command authority remains exact:

```text
M02_DISCOVER_V1_BEGIN
DOMAIN|tests|test_capture_pre_g5_domain_evidence.py
PREREQUISITE|tests|test_capture_pre_g5_prerequisite_evidence.py
G5_CHECK|tests|test_run_g5_check_evidence.py
G5_RECEIPT|tests|test_capture_g5_validation_receipt.py
ZERO_TRANSITION|verification|test_execute_zero_blocker_transition_plan.py
CORRECTIVE_ADMISSION|verification|test_apply_corrective_finding_admission.py
M02_DISCOVER_V1_END
```

M02 repair provenance remains exact:

```text
M02_REPAIR_PROVENANCE_V1_BEGIN
RESULT_BEGIN|AUTHOR_RESULT|P691
path=.workflow/tetra-v1-roadmap-ultra-rearchitecture/results/P691.md
bytes_u64=8214
sha256=5a81d1e5a49fe6b6faad82ec4dd38aadeea456bed847e8bced5d31d440c41b43
RESULT_END
RESULT_BEGIN|REVIEW_RESULT|P698
path=.workflow/tetra-v1-roadmap-ultra-rearchitecture/results/P698.md
bytes_u64=7403
sha256=e114f145fcabeb74992ae1b4331979b85745f182f1dc918a841c1c347737dd28
RESULT_END
RESULT_BEGIN|REVIEW_RESULT|P699
path=.workflow/tetra-v1-roadmap-ultra-rearchitecture/results/P699.md
bytes_u64=9802
sha256=af30b97bc77da5b402638dc24490c13cb07810a22d96cec847c6b65e39eb36c2
RESULT_END
M02_REPAIR_PROVENANCE_V1_END
```

### Current provenance and source digests

- Historical prefix byte count: `309193`.
- Historical prefix SHA-256:
  `91a1f861b8962e3ca2a19b06078fccd8012850592c446b6fbabc9868bee87128`.
- Current blocker JSON SHA-256:
  `87c47fa9cc421c56224f5cbac91dc39f37894b9e2a1d512fa5d8bdac245fc0b4`.
- Current blocker Markdown SHA-256:
  `4504aa76bad1a91498656da9427a6509f145f2cbf79394e930599d19ab2bac4b`.
- Workflow source path: `results/P739.md`;
  SHA-256: `74d18c3782c21ce75729ec6f9bf2cc193bdbed691ac5bd1291e312760357d50c`.
- Workflow source path: `results/P740.md`;
  SHA-256: `22f7b4d18d2c44219b9da020e5508115371feab17c0ffea4404177255fe08518`.
- Workflow source path: `results/P741.md`;
  SHA-256: `1b53cec6b0b3e45d7131e806e890b4b9384d5a9e792054e86423e48202ba51c7`.
- Workflow source path: `results/P742.md`;
  SHA-256: `659b8a6b012a42f966f3254ddf90de9fa33c68c79a199e271ae7db1fc66ebe40`.
- Workflow source path: `verification/zero-blocker-transition-plan.v2.json`;
  SHA-256: `28d2323583b390dad361f711b6d2be7f5fb4fa388dc9b7ecfa250d644f7d9854`.
- Workflow source path: `verification/zero-blocker-transition-plan.v2.schema.json`;
  SHA-256: `b3af85f2c3c63814e96ac0509a5f3b2b198fce9489fcff0ab4bcf46fb91e264e`.
- Workflow source path: `verification/execute_zero_blocker_transition_plan.py`;
  SHA-256: `0c729a6483266968d6cdb98495e05794cf1168f4be4838380a2db86ac72135e4`.
- Workflow source path: `verification/test_execute_zero_blocker_transition_plan.py`;
  SHA-256: `ce3df18e827af0c2cd1c7cfb75ddd76df2433755a6f4a070922f0a3a223f4329`.
- Workflow source path: `verification/capture_pre_g5_domain_evidence.py`;
  SHA-256: `50b6b200d9252f114b48b4cd1c05eb4813500ce2d516ec16cfb140c3f0561051`.
- Workflow source path: `verification/apply_corrective_finding_admission.py`;
  SHA-256: `8c08cad419350e29440b863ab1af6470f23c439c6d9b91ebc5d6cc44dcf30a36`.


The source paths above are acyclic ancestors. Future receipt, review, terminal,
Graphify, G5, final-review, and closeout digests remain intentionally absent.

### Independent reviewers and review evidence

P741 (`/root/p741_authority_reviewer`) and P742
(`/root/p742_crash_reviewer`) independently accepted the current-boundary
authority consumed by V4. V4 candidate acceptance must be performed by fresh
non-author reviewers before root activation; their future digests are not
predicted in this ancestor.

### Rejected alternatives

Rewriting V3 is rejected because it destroys immutable provenance. Adding the
seven rows to the target vector is rejected because they are already closed
and would require an invalid source-state transition. Dual-active V1/V2,
restamping, ambient discovery, manual projection edits, and human technical
approval are rejected because they break deterministic single authority.

### Residual risks and nonclaims

Residual risks are shared SHA-256 assumptions, supported-locking-reader
compliance, and later tool behavior. They are bounded by retained descriptors,
closed schemas, mutation tests, same-snapshot replay, and independent reviews.
No terminal transition, G5 result, Graphify receipt, final review, release,
credential use, legal approval, or external publication is claimed here.

### Change control and invalidation

Any active path, digest, counter, target, step, class, schema, producer,
review ABI, source count, lock rule, limit, lifecycle, failure behavior, or
compatibility change requires a versioned TD-019 successor. It invalidates the
active plan and seal, affected receipts and reviews, renderer projections,
terminal evidence, Graphify, G5, final reviews, closeout, and Todium
finalization. Historical V1/V3 artifacts are never edited or restamped.

Decision authority:
`user-delegated autonomous technical adjudication by GPT-5.6 Sol Ultra`.

Status: `DECIDED`.
## Successor TD-019-V5 — 199-row atomic evidence closure

- Status: `DECIDED`.
- Decision ID: `TD-019-V5`.
- Supersedes active authority: `TD-019-V4`.
- Historical decisions: `TD-019`, `TD-019-V2`, `TD-019-V3`, and `TD-019-V4` remain readable
  provenance and cannot authorize a V5 execution, receipt, or closeout.
- Sole active authority: `TD-019-V5`.

### Problem, constraints, and selected design

Thirty-five exact current-byte findings advance the terminal authority from
the 162-row V4 boundary through the exact193 predecessor to terminal199. V4
cannot authorize their closure, and editing V4 or the historical ADR
would destroy immutable provenance. The selected design is an append-only V5,
sole-active ADR V2, and sole-active transition V3. The V5 preboundary is
exactly admitted 193, CLOSED 20, live P0/P1 3/164. Three admitted validator
findings are appended and closed inside the same retained-authority
transaction. Its terminal is admitted 199, CLOSED 193, live P0/P1 0/0,
closed P0/P1 3/190, duplicate 5, rejected 1. The target vector is exactly
V4's 136 IDs followed by these thirty-seven IDs:

```text
P746-P1-01
P750-P1-01
P751-P1-01
P751-P1-02
P754-P1-03
P755-P1-01
P755-P1-02
P755-P1-03
P756-P1-01
P756-P1-02
P758-P1-04
P759-P1-05
P760-P1-01
P769-P1-01
ROOT-P1-ADMISSION-POSTSTATE-01
P773-P1-01
P774-P1-01
P780-P1-01
P781-P1-01
ROOT-P1-P787-POSTSTATE-01
P791-P1-01
P792-P1-01
P794-P1-01
P794-P1-02
P794-P1-03
P798-P0-01
P798-P1-02
P802-P0-01
P802-P1-02
P805-P1-01
P808-P1-01
ROOT-P1-P809-POSTSTATE-01
ROOT-P1-P809-POSTSTATE-02
P812-P1-01
P815-P1-01
P818-P1-01
ROOT-P1-P826-RENDER-G7-01
```

Weights are correctness 25, security 20, single authority 15, boundedness 10,
ABI safety 10, machine proof 10, performance 3, maintenance 4, and cost 3.

| Alternative | C | S | A | B | ABI | P | F | M | I | Total |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Rewrite V4/ADR V1 | 1 | 1 | 1 | 2 | 1 | 1 | 4 | 2 | 4 | 155 |
| Dual-active generations | 2 | 2 | 1 | 3 | 2 | 2 | 3 | 2 | 2 | 205 |
| Immutable history plus V2/V5/V3 | 5 | 5 | 5 | 5 | 5 | 5 | 4 | 4 | 3 | **487** |

The active ABI is `tetra.workflow.zero-blocker-transition-plan.v3`, version 3,
22 ordered steps, 173 unique targets, six ordered terminal admissions and
nine evidence classes. B19 closes the original fourteen-ID successor vector,
B20 closes the schema/fixture successor rows, and B21 closes the admission
and blocker-validator rows under exact typed evidence. Resource
ceilings remain plan 1 MiB, schema 2 MiB, receipt 1 MiB, review 256 KiB,
retained references 64, retained bytes 256 MiB, source paths 4096, ordinary
source 16 MiB, large source 64 MiB, and aggregate sources 256 MiB.

Root owns canonical activation; the executor owns one private simulation and
one exclusive blocker-pair transaction; the renderer owns generated outputs
only after exact P31 handoff. Wrong prefix, stale ADR, wrong counter/target,
alias, substitution, mixed pair, or unsupported version fails before publish.
Recovery accepts only exact predecessor or exact terminal bytes. Migration is
one-way; there is no restamp, adapter, dual-active interval, or user choice.

### Causal V5 and machine-artifact authority V3

- Causal authority state: `DECIDED`.
- Causal V3 is historical and inactive; its exact compatibility boundary is
  `docs/contracts/actors/remote-semantic-ir-causal-sources.v3.json` =
  `134d3e0d541790ab7f6c80f581d9d508d180d14ec20d272aa72fef63aa54cec5`.
- Causal V4 is immutable historical authority at
  `docs/contracts/actors/remote-semantic-ir-causal-sources.v4.json` =
  `54152bdb22c62209721afc36568b21591b40729bffa7b6615e226b1ede188eb9`.
- The sole active semantic contract is schema/version V5, decision
  `P828-P31-V5-G8-CAUSAL-AUTHORITY`, at
  `docs/contracts/actors/remote-semantic-ir-causal-sources.v5.json` =
  `3aa37205a13d4f8390d54ec9e444a92d07bf5a9c6a6b123da6fe08c6cc7c8f0e`.
- Machine-artifact V1 is immutable historical authority:
  `docs/contracts/release/v1-line-length-machine-artifacts.v1.json` =
  `613bf570d7942b414a8f5249662b0e878c788d5ecc159100d519b7f730b72254`.
- Machine authority V2 is immutable historical authority at
  `docs/contracts/release/v1-line-length-machine-artifacts.v2.json` =
  `a3b1497c9a6fe5c32d83a544524f4ad6f8b27db8751e8766cf6cbec6265f58ed`.
- Sole-active machine authority V3 is
  `docs/contracts/release/v1-line-length-machine-artifacts.v3.json` =
  `0525a6bb0e29943d5516a413dbb8f1b4b6f36d3959ad1f56e7ca08b1cb2ccfa0`.
- Provenance: P815 admitted the in-place rewrite failure; P819 mapped the V2
  authority successor; P820 mapped the V4 consumer closure; P817 owns the
  consolidated canonical candidate. Independent non-author reviewer IDs are
  `/root/p819_machine_authority_map` and `/root/p789_recovery`.
- Compatibility: the P31 attestation ABI remains V3, but only create-once G8
  may bind causal V5, Native Toolchain Capsule V3, the current producer and
  renderer, and two fresh exact-subject reviews. G5/G6/G7 reuse is forbidden.
- Negative examples: active V3/V4 substitution, old V1/V2 machine authority,
  V5 omission, V3/V4/V5 digest mutation, source reorder, mixed registry
  authority or stale P31 evidence all fail closed.
- Change control: any V5, Native V3, producer, renderer, source-order, review,
  V3 authority, schema or loader change requires another versioned successor
  and invalidates P31, renderer projections, Graphify and G5-G7 evidence.

### Historical prefix and active sources

- Historical prefix byte count: `322538`.
- Historical prefix SHA-256:
  `fdef402952dcee7474904baa98d0825027d0417e7cca64801998c90644c375c9`.
- Observed immutable ADR V1: `eb01013b2c3c04864caf5099235d76927178eb93ba90572142f7d5995c3b263d`.
- Rejected stale historical ADR V1 claim:
  `f91e81beccbf9984ea20917f240b48790343951f3bda6ade02cf4f3dce6fcf07`.
- Workflow source path: `results/P746.md`;
  SHA-256: `400ce81ff93e39f084f72fb13a77e42d1d5bc6887aa6814cfa02f7f5dc00e215`.
- Workflow source path: `results/P750.md`;
  SHA-256: `35132441d7cb8d4575f29ce3d8e8a4a50f5242cb976cf786bf9605d0092bd66f`.
- Workflow source path: `results/P751.md`;
  SHA-256: `549b16f0a039e14e585ec9cd00c5c46dd7056bd0a19ea5a4defce9686e45a603`.
- Workflow source path: `results/P754.md`;
  SHA-256: `8b7051ae86a0fd669ac56ab1633cdf19122332dab40e3b87340d22d4926e21f0`.
- Workflow source path: `results/P755.md`;
  SHA-256: `7ad3fd034f50a0d0f3c19f991788da362723d912f7610f7fd48d3aed0815cb39`.
- Workflow source path: `results/P756.md`;
  SHA-256: `3a62722e81d9d490ec28fdd1cb488c6d65fb77981d88da5174c2d0243e56bbf7`.
- Workflow source path: `results/P758.md`;
  SHA-256: `5bf08775b678676ce882157bb5818d778eb18f3788cfd4dbae159a940bcbdf55`.
- Workflow source path: `results/P759.md`;
  SHA-256: `8fff80feaef5fc85ee8e50b2b8fc11ff59180b2175e5c7b9a9ba8e4f5c6b5b96`.
- Workflow source path: `results/P760.md`;
  SHA-256: `366b63039d0e0c3a120676acd29a617353ba5ff95f003828a86cd466cb4f4d63`.
- Workflow source path: `results/P763.md`;
  SHA-256: `b40dce6f85022257997875bcca7a5d75a59a51d1c3f5d9a3322b14c468330fea`.
- Workflow source path: `results/P764.md`;
  SHA-256: `efc6734365a772607ee9c25d3efe0c74ebb71a350f57b96a1eeabd8b25930fc1`.
- Workflow source path: `results/P769.md`;
  SHA-256: `5e83a2f43311414d12bfd2837aa0d479542e4b437abf19c4eaa3ef584c5d0b83`.
- Workflow source path: `results/P770.md`;
  SHA-256: `5fe8ce5d00cb905677fd1aed74db119d6a7c75982b9d4cc99eb53e9f003dee08`.
- Workflow source path: `incoming/P771.patch`;
  SHA-256: `3974612631292f4591569edfe347c5fe85f32e87c0a86e1ea1e7552c54ea87c6`.
- Workflow source path: `results/P771.md`;
  SHA-256: `8a6194d1e64e45c84eacaf4070171c463ee599d748198790ebbeb0aa5510c3c7`.
- Workflow source path: `incoming/P790.patch`;
  SHA-256: `49461753e39b4ed577822c2068013e71e97a87a4cbadda6e9a4e388461f2c01c`.
- Workflow source path: `results/P790.md`;
  SHA-256: `d797775775c97498f21a65b4f9326270f196e589bd4ab84816b0cc0e8da681a7`.
- Workflow source path: `results/P809.md`;
  SHA-256: `f9d11297da25606e7564b56ab6107cf65018de401387825e8ba31d3063b4444b`.
- Workflow source path: `results/P810.md`;
  SHA-256: `fc4560f197f4d941f6f86c6321ecb58323e1f27dac971a65f44f1cd13e0673b7`.
- Workflow source path: `results/P812.md`;
  SHA-256: `ecc54aa356a944a4dbdee4d741f173ee630e8b52523a85221ce99395004f4b11`.
- Workflow source path: `reviews/P812.md`;
  SHA-256: `ae89ac7f17458168e9ba6fda46149e1dbff1e8e84ef9818ceeeb086dc26fa450`.
- Workflow source path: `results/P813.md`;
  SHA-256: `300588cb294dd8e99c983a80ba9b49e4c63ac86b5b3ca651833fb60425a1466a`.
- Workflow source path: `results/P814.md`;
  SHA-256: `6e16562d619095c7c983608fc5da2baeaa724d61580fe85469d221c2adc9f1ab`.
- Workflow source path: `results/P815.md`;
  SHA-256: `8c1f30f38c01db82f03f7e51b285aa1696c5804730c5233a0ade0c2ada710f64`.
- Workflow source path: `results/P818.md`;
  SHA-256: `21310c2005fa3c86d9b2779573201362e189037cf4dcbcdbe423f6a5e91b9b7a`.
- Workflow source path: `results/P819.md`;
  SHA-256: `408279c7cb42c07674d899e89f412b430fb240b7cec2a1e697807729a98684de`.
- Workflow source path: `results/P820.md`;
  SHA-256: `9aa2f35574591d085cc7c6fae515936f9a09420be18fdcc72fd6ce1c45a1aa07`.
- Workflow source path: `results/P827.md`;
  SHA-256: `ecab7620954c28fdd2086d0ebed2ebfce7c1a107985a2aaa32ff80fbd92481bb`.
- Workflow source path: `reviews/P819.md`;
  SHA-256: `0d2bbb42872c540f58a1e2b038415ed940eff1022fb1766c6e19a0705f75595c`.
- Workflow source path: `reviews/P820.md`;
  SHA-256: `917eb2c39583a233670cdb0b3dc48c11f20519ec4153721b13165f2a7cc67154`.
- Workflow source path: `decisions/P817-p31-v4-causal-authority.md`;
  SHA-256: `ed8cc2cecc20c64bb3a0db0621d8d5c42baa04544b51559ae456517f4341e089`.
- Workflow source path: `decisions/P828-p31-v5-g8-causal-authority.md`;
  SHA-256: `efd766d6507e88f3117bdbe8d46582600c4a8c8e25d0e6eb2d96668d1daa5f3b`.
- Workflow source path: `verification/test_blocker_burndown.py`;
  SHA-256: `c36fe145bfcb290d5ee1aa2ed53761a8b3ccf2fd877bc5ad3cdb2560f6282803`.
- Workflow source path: `verification/test_execute_zero_blocker_transition_plan_v1_archive.py`;
  SHA-256: `8b6cdf46b56961c5cdc4113cd227e7458113f706a7313fa23f3ab42d2e741bce`.
- Workflow source path: `verification/zero-blocker-transition-plan.v3.json`;
  SHA-256: `a110aca45b1be9072dca7bbb60b1d4b43657baf97add51f942ed587d1976d463`.
- Workflow source path: `verification/zero-blocker-transition-plan.v3.schema.json`;
  SHA-256: `92286513f94191df4a414392c4c819464b44f9eec3dbc284a9d4ea142de5715d`.
- Workflow source path: `verification/execute_zero_blocker_transition_plan_v3.py`;
  SHA-256: `61e6d28d125e51d47e5b5c14e2391ba778467c3fbc578aff48f8bbf9ac768899`.
- Workflow source path: `verification/test_execute_zero_blocker_transition_plan_v3.py`;
  SHA-256: `0ec1d84995f31d6391c5d2a39f7a44b24569e9e544e70c911f440ed9ca0e25f6`.
- Workflow source path: `decisions/ADR-ROADMAP-16-OUTPUT-TRANSACTION-V2.md`;
  SHA-256: `768e784d5858aa103b8f8ae6f25a4a107f84037594d533ee90af1ee9c1407c35`.

### M02 command and repair provenance

```text
M02_DISCOVER_V1_BEGIN
DOMAIN|tests|test_capture_pre_g5_domain_evidence.py
PREREQUISITE|tests|test_capture_pre_g5_prerequisite_evidence.py
G5_CHECK|tests|test_run_g5_check_evidence.py
G5_RECEIPT|tests|test_capture_g5_validation_receipt.py
ZERO_TRANSITION|verification|test_execute_zero_blocker_transition_plan_v3.py
M02_DISCOVER_V1_END
```

```text
M02_REPAIR_PROVENANCE_V1_BEGIN
RESULT_BEGIN|AUTHOR_RESULT|P691
path=.workflow/tetra-v1-roadmap-ultra-rearchitecture/results/P691.md
bytes_u64=8214
sha256=5a81d1e5a49fe6b6faad82ec4dd38aadeea456bed847e8bced5d31d440c41b43
RESULT_END
RESULT_BEGIN|REVIEW_RESULT|P698
path=.workflow/tetra-v1-roadmap-ultra-rearchitecture/results/P698.md
bytes_u64=7403
sha256=e114f145fcabeb74992ae1b4331979b85745f182f1dc918a841c1c347737dd28
RESULT_END
RESULT_BEGIN|REVIEW_RESULT|P699
path=.workflow/tetra-v1-roadmap-ultra-rearchitecture/results/P699.md
bytes_u64=9802
sha256=af30b97bc77da5b402638dc24490c13cb07810a22d96cec847c6b65e39eb36c2
RESULT_END
M02_REPAIR_PROVENANCE_V1_END
```

Negative tests reject prefix mutation, predecessor activation, stale ADR V1,
wrong counts, missing/duplicate IDs, boolean counters, source substitution,
descriptor escape, second writer, mixed blocker pair, hidden user choice, or
fabricated human approval. No descendant receipt/review, generated output,
Graphify, G5-G7, credential, legal, or publication digest is predicted.

Any active path, digest, counter, target, class, ownership, lifecycle, ABI,
failure, compatibility, or limit change requires a versioned successor and
invalidates dependent receipts, projections, Graphify, G5-G7, and Todium.

Decision authority:
`user-delegated autonomous technical adjudication by GPT-5.6 Sol Ultra`.

Status: `DECIDED`.
## TD-021 — Cycle-free WK-EXE-06 bootstrap freeze successor

- Status: `DECIDED`.
- Decision ID: `WK-EXE-06-CYCLE-FREE-FREEZE-V2`.
- Trigger: current-byte implementability counterexample. Active transaction
  authority requires 51/33/1 checkpoints while execution-kernel v2 fixes
  48/31/1; `BootstrapFreezeReceiptV1` also predicts the final capture-envelope
  digest even though that envelope hashes the receipt as a declared output.
- Selected design: preserve historical execution-kernel v2 bytes; introduce
  execution-kernel v3, `BootstrapVerificationReportV2`,
  `TransactionPolicyV4`, `BootstrapFreezeReceiptV2`, and the runtime-only
  `BootstrapTrustReadyReceiptV1`.
- Binding order: the pre-capture V2 receipt binds a framed generation
  commitment over ledger, capsule, verification report, and engine vector.
  The capture envelope then binds the V2 receipt. Only after dual-engine
  agreement and the claim-blind seal does the runtime trust-ready receipt bind
  the final envelope and seal roots and enable product dispatch.
- Rejected: SHA-256 fixed-point search; silently changing the meaning of the V1
  field; placeholders; dispatch after producer PASS but before the seal.
- Compatibility: WK-EXE-01..05 v2 evidence stays byte-identical. Active
  WK-EXE-06 and V1-000A consumers dispatch by V2/V1 runtime schema identities,
  not by the historical filename or stale V1 projection.
- Closed failures: `BOOTSTRAP_FREEZE_RECEIPT_VERSION_MISMATCH`,
  `BOOTSTRAP_GENERATION_COMMITMENT_MISMATCH`,
  `BOOTSTRAP_RELEASE_BEFORE_SEAL`, `BOOTSTRAP_PROOF_SEAL_MISMATCH`,
  `BOOTSTRAP_TRUST_READY_ROOT_MISMATCH`, and
  `BOOTSTRAP_CROSS_GENERATION_REUSE`.
- Design: `docs/plans/2026-07-22-wk-exe-06-freeze-successor-design.md`.
- Decision authority:
  `user-delegated autonomous technical adjudication by GPT-5.6 Sol Ultra`.

## TD-020 — Capacity lease allocation binding successor

- Status: `DECIDED`.
- Decision ID: `CAPACITY-LEASE-TASK-ALLOCATION-BINDING-V2`.
- Decision authority: implementation prompt
  `docs/plans/2026-07-20-tetra-v1-single-agent-implementation-prompt.md`,
  SHA-256
  `c74db913210b953184978b436579e2ac11100f871c4ce0b516bbaa4a3e981e3a`.
- Proven counterexample: P44 permits four equal `standard` tasks, while
  historical `CapacityLeaseV1.per_task_vectors` has `uniqueItems=true` and
  cannot represent four equal resource values. Preserved evidence SHA-256:
  `f93d54444ffd1433c33e47f9abd69c754ebea35d10588ff45f23e85c0164e06e`.
- Source authority digests:
  - P44 =
    `f1c8b227cc15f2764174196a04b3b4084200b93cb364adfb3df24955621ea72c`;
  - historical execution receipts V2 =
    `1cac12ebfd2b1865184e503043ea85aa836c5f42628bcbed2c0552fa684aee21`.
- Successor authority:
  `docs/contracts/release/v1-roadmap-execution-receipts.v3.schema.json` =
  `9836c3796fb118c264956f13228454b23ce2103d156090ba619d101346e1ba21`.

The active producer ABI is `tetra.v1.capacity-lease.v2`. It replaces the four
parallel arrays with one ordered `task_allocations` array of one to four closed
`TaskCapacityAllocationV1` objects. Each object binds `task_attempt_id`,
`resource_vector`, `cgroup_child_id`, and `project_quota_id`. Equal resource
vectors are valid. Task-attempt, cgroup-child, and project-quota identities are
each unique within the lease. Allocation order is the scheduler selection
order. `reserved_vector` is the checked component-wise unsigned-64 sum of the
allocation vectors and must fit the capacity snapshot bound.

Historical `v1-roadmap-execution-receipts.v2.schema.json` remains byte-identical
and is the only schema allowed to validate archived `CapacityLeaseV1` bytes.
Current producers and active validation accept only V2; a V1 receipt submitted
to the active path fails `CAPACITY_LEASE_STALE_SCHEMA`. Replay must explicitly
bind the historical schema digest, so stale receipt substitution cannot cross
the compatibility boundary.

Rejected repairs:

- removing only `uniqueItems` preserves fragile positional alignment;
- adding task identity to `ResourceVectorV1` corrupts a reusable value type;
- keeping V1 and V2 simultaneously active permits stale receipt substitution.

Negative evidence covers legacy parallel arrays, stale V1 submission,
duplicate identity classes, reordered allocations, checked-sum overflow,
reserved-vector mismatch, and capacity-bound excess. The roadmap authoring
renderer, task graph/I/O, proof registry and invalidation projections that
still name receipts V2 are stale tooling-only projections. They are not
hand-edited or treated as promotion evidence; the paused authoring workflow
owns their later regeneration. Any field, ordering, sum, uniqueness, schema
tag, P44 vector, or replay-boundary change requires another versioned
successor and invalidates every active lease producer and consumer.

<!-- PRODUCT_ORCHESTRATION_V2_BEGIN -->
## TD-017 — Product Orchestration phase successor

- **Provenance:** authorized repair prompt SHA-256 `c88e1cf22b0df8f672140db8374f87f6ae4078dabf14b59b3f81f8af39414642`.
- **Decision:** activate a versioned phase DAG with command-scoped capabilities and immutable historical replay.
- **Ownership:** `V1-000A#implementation` owns the shared external-capability receipt schema; `V1-004` consumes it.
- **Invariant:** local readiness never depends on external evidence capability; promotion requires accepted evidence ancestry.
- **Compatibility:** public 140-product and six-bootstrap task identities are unchanged.
- **Historical G8:** retained as `DEFERRED_AUTHORING_PROJECTION`; it grants no active gate.
- **Migration:** successor files are published as one generation and `v1-authority-manifest.v2.json` is replaced last.
- **Rejected:** task-wide capability locks, fixture promotion, same-version byte edits, and bootstrap substitution through `V1-000`.
- **Negative proof:** mutation tests reject wrong owner, local capability binding, local-only promotion, phase-set drift, and non-scheduler transitions.
<!-- PRODUCT_ORCHESTRATION_V2_END -->

## TD-022 — Native Toolchain V4 Rust archive profile

- Status: `DECIDED`.
- Decision ID: `TD-010F-A8-PRODUCT-CAPSULE-V4`.
- Parent decision: `TD-010F-A8-PRODUCT-CAPSULE-V3`.
- Decision authority: `user-delegated autonomous technical adjudication under
  the implementation prompt architecture-reopen rule`.
- Problem: the exact selected Rust 1.97.1 archive has 323,914 extractable
  entries, while V3 requires `LARGE_SOURCE_V1` with an exact 262,144-entry
  cap, so every conforming terminal extraction must fail.
- Parent source:
  `docs/architecture/native_toolchain_capsule_v3.md`, SHA-256
  `91d26921ffe945ed877abb7f44832d2ccd74a8ac5930880de77a445c14351694`.
- Successor source:
  `docs/architecture/native_toolchain_capsule_v4.md`, SHA-256
  `3e299a5c6470e188d7822452f38c123612bb293e0c2857a0839b76bc1fdd935d`.
- Exact input: 242,787,896 bytes, SHA-256
  `0ed06fdaffd4722a7702e0b4eebfafc897ab8f513e8e1b247cdd7e5c6df6ded2`;
  281,339 regular files, 42,427 directories, 148 symlinks, zero hardlinks;
  LF-delimited archive-order path-list SHA-256
  `a0e326ac8fb1bc5aefa7748c0dcb86b1bbb76fff72d007d5f66d6c155c63c02b`.
- Selected design: add source-specific `RUST_1_97_1_SOURCE_V1` with exact
  323,914 entries, path 240, one-file 2,147,483,648 and expanded
  34,359,738,368 byte bounds. V3 profiles keep their old meanings.
- Rejected: widening `LARGE_SOURCE_V1` and reusing `LIVE_BOOTSTRAP_V1` because
  both enlarge or mix unrelated source-family authority.
- ABI: command row 4 changes only its archive-profile token; the expanded row,
  registry aggregates and active authority identities are recomputed in the
  forward V4 generation.
- Failure: any different source identity, inventory, path/type/counter tuple,
  ordered digest or source-tree ID fails closed and retains no accepting tree.
- Migration: V3 and Product Orchestration V3 remain immutable history; V4
  authority, generated consumers, schemas, registry, Go extractor and
  independent Python replay are integrated before any G0 evidence.
- Nonclaims: no extraction, G0 binding, capture, build, convergence, review,
  product acceptance, publication, release, signing, legal, benchmark or
  performance evidence is inferred from this decision.

## TD-023 — Native Toolchain V5 exact collision and root-row profile

- Status: `DECIDED`.
- Decision ID: `TD-010F-A8-PRODUCT-CAPSULE-V5`.
- Parent decision: `TD-010F-A8-PRODUCT-CAPSULE-V4`.
- Parent source: `docs/architecture/native_toolchain_capsule_v4.md`, SHA-256
  `3e299a5c6470e188d7822452f38c123612bb293e0c2857a0839b76bc1fdd935d`.
- Successor source: `docs/architecture/native_toolchain_capsule_v5.md`,
  SHA-256
  `7f229a62964568b65aa10cc4afea969dd30d33d01c84fe0f1ae167e88ac86db3`.
- Problem: the exact Rust 1.97.1 archive contains ten distinct raw-path pairs
  with equal case-fold keys, while inherited V3/V4 rules reject every such
  collision. Its stripped top-level directory also needs one row to preserve
  the exact 323,914/42,427 total/directory counts.
- Exact collision-table JCS SHA-256:
  `dbab6c15eb7718bf6900b5b0a64fc322f947f72209bde0248860aa212a3e8a4b`.
- Selected design: `RUST_1_97_1_SOURCE_V2` admits only the exact ten-pair set,
  requires distinct destination inode identities, rejects every other
  normalization/case collision, and maps the stripped root member to reserved
  directory row `.` without passing it to a child-path syscall.
- Rejected: removing case-fold protection globally or permitting arbitrary
  terminal-Rust collisions.
- Migration: Product Orchestration V5, schema/registry/rows 0/3, Go row 4 and
  independent Python row 13 are invalidated before any G0 acceptance.
- Nonclaims: no extraction, G0, capture, build, review, acceptance,
  publication, release, signing, legal, benchmark or performance evidence is
  inferred.

## TD-024 — Native Toolchain V6 contextual symlink targets

- Status: `DECIDED`.
- Decision ID: `TD-010F-A8-PRODUCT-CAPSULE-V6`.
- Parent: `docs/architecture/native_toolchain_capsule_v5.md`, SHA-256
  `7f229a62964568b65aa10cc4afea969dd30d33d01c84fe0f1ae167e88ac86db3`.
- Successor: `docs/architecture/native_toolchain_capsule_v6.md`, SHA-256
  `1928ddf48802f3022de69bb98ad4a7543a1b4fc87b400fb83940c27af459e0cb`.
- Counterexample: 134 of the exact archive's 148 relative symlinks contain
  `..`; none are absolute or escape, all resolve to existing non-symlink
  members, but the active row schema rejects all such targets.
- Decision: preserve raw relative targets and require contextual lexical
  resolution beneath the stripped root to an existing directory or regular
  member. Absolute, escaping, missing and symlink-chain targets reject.
- ABI: retain `RUST_1_97_1_SOURCE_V2` and all command rows; advance only
  schema semantics and mechanical V6 authority/receipt bindings.
- Nonclaims: no extraction, G0, capture, build, review, acceptance,
  publication, release, signing, legal, benchmark or performance evidence.

## TD-025 — Native Toolchain V7 DecisionId scalar repair

- Status: `DECIDED`.
- Decision ID: `TD-010F-A8-PRODUCT-CAPSULE-V7`.
- Parent: `docs/architecture/native_toolchain_capsule_v6.md`, SHA-256
  `1928ddf48802f3022de69bb98ad4a7543a1b4fc87b400fb83940c27af459e0cb`.
- Successor: `docs/architecture/native_toolchain_capsule_v7.md`, SHA-256
  `8e1eb2d05c96b390f6024215cf28df2ec603b82e22d5eddb2ff8af6631239b0d`.
- Counterexample: the common ABI defines `DecisionId` as a bounded ASCII
  token and V6 instances contain `TD-010F-A8-PRODUCT-CAPSULE-V6`, while 21
  active Native schemas incorrectly require a 64-lowercase-hex Sha256 value.
- Selected design: preserve all domains, layouts, argv, runtime semantics and
  external waits; correct only those 21 properties to
  `^[A-Za-z0-9_-]{1,96}$` and mechanically migrate active decision-bearing
  identities to V7.
- Rejected: per-producer hash substitution and an unbounded arbitrary string.
- Invalidation: active Native schema-byte bindings, authority pointer,
  decision-bearing instances, command producer constants and downstream
  orchestration roots; V6 and historical evidence remain immutable.
- Nonclaims: no G0, source capture, host pair, build, acceptance, product,
  publication, release or external-capability evidence is inferred.

## TD-026 — Native Toolchain V8 exact vendored closure

- Status: `DECIDED`.
- Decision ID: `TD-010F-A8-PRODUCT-CAPSULE-V8`.
- Parent: `docs/architecture/native_toolchain_capsule_v7.md`, SHA-256
  `8e1eb2d05c96b390f6024215cf28df2ec603b82e22d5eddb2ff8af6631239b0d`.
- Successor: `docs/architecture/native_toolchain_capsule_v8.md`, SHA-256
  `054e066cae1bb905b8e4794936517921952b16f13a6db2869d0a98993a96b2a5`.
- Counterexample: the exact Rust 1.97.1 vendor tree contains 1,975 package
  checksum manifests, 118,053 per-file checksum rows and 312 build scripts,
  while the active checksum array cap is 65,535. Inherited prose and schema
  also disagree on build-script declaration types, and no exact forbidden
  lookup token/errno set exists.
- Selected design: retain per-file checksums and the historical row 5 fd/argv
  ABI; select exact 1,975/312/118,053/0/5 counters, string declaration arrays,
  an empty row-5 patch array, and the closed five-row lookup policy. Every
  checksum is replayed against the accepted tree manifest and descriptor-only
  tree bytes.
- Rejected: sampling at 65,535, per-package checksum aggregation, and a new
  sharded ABI. Sampling and aggregation weaken byte-level closure; sharding is
  unnecessary under existing U32 counts and the 256 MiB bounded output.
- Invalidation: active Native authority/schema bindings, decision-bearing
  producers and registry, row 4 producer binding, independent row 13 report,
  and downstream generated authority roots. V7 evidence remains immutable
  predecessor provenance.
- Nonclaims: no G0, source capture, build, host qualification, acceptance,
  publication, release or external-capability evidence is inferred.

## TD-027 — Native Toolchain V9 fd-only capture closure

- Status: `DECIDED`.
- Decision ID: `TD-010F-A8-PRODUCT-CAPSULE-V9`.
- Parent: `docs/architecture/native_toolchain_capsule_v8.md`, SHA-256
  `054e066cae1bb905b8e4794936517921952b16f13a6db2869d0a98993a96b2a5`.
- Successor: `docs/architecture/native_toolchain_capsule_v9.md`, SHA-256
  `ffd342bd597cd88029debcb8563a04d21328c0c88e3ec25de4181a73bdc49011`.
- Counterexample: row 2 has no repository or source-lock fd, but its recipe
  contains only arbitrary source-row strings and lacks the generation and
  command registry required by its success receipt. The active receipt/source
  row schemas also contradict their ObjectBinding semantics and the declared
  HTTP response-set schema is absent.
- Selected design: retain argv and fd roles; make the complete ordered source
  rows, generation and registry part of the recipe; publish a canonical
  descriptor-rooted SourceCAS manifest, response set, and receipt last;
  represent extraction as null until row 4 actually extracts.
- Rejected: ambient repository resolution and an always-failing capture stub.
- Invalidation: four amended/new capture schema surfaces, active Native
  authority, outer registry DecisionId, decision-bearing producer bytes,
  Product Orchestration authority and downstream generated roots. V8 row4,
  row13 and row5 evidence remains immutable predecessor provenance.
- Nonclaims: the decision itself provides no network capture, G0, host-pair,
  product acceptance, publication, release, signing, legal or external
  capability evidence.

## TD-028 — Native Toolchain V10 source-row absence unions

- Status: `DECIDED`.
- Decision ID: `TD-010F-A8-PRODUCT-CAPSULE-V10`.
- Parent: `docs/architecture/native_toolchain_capsule_v9.md`, SHA-256
  `ffd342bd597cd88029debcb8563a04d21328c0c88e3ec25de4181a73bdc49011`.
- Successor: `docs/architecture/native_toolchain_capsule_v10.md`, SHA-256
  `67c17c900bce86624f1714707ee8f318b1c287d57d208d9cceed955dd0ab0967`.
- Counterexample: frozen source rows require coupled null selected-index arms
  and coupled empty index/VCS/Git arms, while the active schemas rejected all
  such absence values; signer-free authentication objects were also rejected.
- Selected design: preserve fields and IDs, encode only the already-frozen
  null/empty unions, and reject every mixed arm.
- Rejected: sentinel digests, fabricated index/VCS identities, and weakening
  the recipe to arbitrary strings.
- Invalidation: two schema bytes, active Native authority, outer registry
  decision, decision-bearing producer bytes, Product Orchestration authority,
  and generated roots. Fourteen command row IDs remain fixed.
- Nonclaims: no capture, G0, external capability, host qualification, product
  acceptance, publication, release, signing or legal evidence is inferred.

## TD-029 — Native Toolchain V11 noncyclic capture plan

- Status: `DECIDED`
- Authority: `docs/architecture/native_toolchain_capsule_v11.md`
- Parent: `TD-028 — Native Toolchain V10 source-row union and strict provenance`
- Decision: separate the static acquisition plan and derived-closure rules
  from per-site candidate locks and the final two-site authenticated source
  lock; register the fd-only independent capture verifier as row 14 of a
  fifteen-row Native command registry.
- Constraint: V11 does not materialize source bytes, a final source lock,
  capture/site/capability evidence or promotion state.
- Rejected: preinvented derived rows, a G0 final lock, the cyclic legacy V1
  receipt, an unregistered verifier and ambient path publication.

## TD-030 — Native Toolchain V12 exact live-bootstrap content mirror

- Status: `DECIDED`
- Authority: `docs/architecture/native_toolchain_capsule_v12.md`
- Parent: `TD-029 — Native Toolchain V11 noncyclic capture plan`
- Decision: preserve the authenticated live-bootstrap commit and all 283
  reachable source digests, but acquire each derived filename from the exact
  TLS 1.3 content mirror `https://live-bootstrap.stikonas.eu`.
- Constraint: the authenticated repository, not the mirror, binds filename
  and SHA-256; HTTP transport, ambient Git and pre-materialized derived rows
  remain forbidden.
- Invalidation: active Native decision identity, registry identity,
  decision-bearing commands, static plan/recipe and Product Orchestration
  generation advance mechanically to V12.
- Nonclaims: the mirror preflight is not source capture, authentication, G0,
  host qualification, capability, product acceptance or promotion evidence.

## TD-031 — Native Toolchain V13 exact OpenPGP authority separation

- Status: `DECIDED`
- Authority: `docs/architecture/native_toolchain_capsule_v13.md`
- Parent: `TD-030 — Native Toolchain V12 exact live-bootstrap content mirror`
- Decision: retain fd 5 as the exact Debian `InRelease` threshold authority;
  verify every non-Debian OpenPGP row only under its exact pinned source-row
  key object and freeze the four previously unnamed upstream key targets.
- Constraint: the exact key bytes, fingerprint, lifecycle and detached
  signature remain conjunctive; ambient key lookup and WebPKI-only downgrade
  are forbidden.
- Invalidation: active Native decision and registry identities,
  decision-bearing producer/verifier bytes, static plan/recipe and Product
  Orchestration generation advance mechanically to V13.
- Nonclaims: no source capture, final source lock, G0 binding, site lease,
  capability, host qualification, build, acceptance or promotion evidence is
  inferred.

## TD-032 — Native Toolchain V14 exact source-transport constructibility

- Status: `DECIDED`
- Authority: `docs/architecture/native_toolchain_capsule_v14.md`
- Parent: `TD-031 — Native Toolchain V13 exact OpenPGP authority separation`
- Decision: retain all source archive identities while adding the exact Linux
  TLS/XZ/WKD profile, one QEMU historical-lifetime exception, five exact
  GitHub release-asset redirect paths, derived index-row acquisition and the
  deterministic Phase-P alias-to-cell-ID mapping.
- Constraint: every exception is source-, host-, path-, digest- and
  fingerprint-scoped; no ambient TLS downgrade, redirect, key, query or API
  response becomes authority.
- Invalidation: active Native decision and registry identities,
  decision-bearing producer/verifier bytes, static plan/recipe and Product
  Orchestration generation advance mechanically to V14.
- Nonclaims: no source capture, final source lock, G0 executable binding,
  site lease, capability, host qualification, build, acceptance or promotion
  evidence is inferred.

## TD-033 — Native Toolchain V15 descriptor-rooted P339 publication closure

- Status: `DECIDED`
- Authority: `docs/architecture/native_toolchain_capsule_v15.md`
- Parent: `TD-032 — Native Toolchain V14 exact source-transport constructibility`
- Decision: retain the V14 source, capture, recipe and build boundaries while
  replacing the incomplete row-7 publication surface with the exact P339
  descriptor-rooted transaction: permanent no-follow OFD lock, capability and
  descriptor identities, immutable ordinal index and WAL, crash reconciliation,
  no-replace generation/claim/pointer installation, one `current.v1.json`
  commit point, durable transaction receipt export, and terminal archive.
- Contract repair: the P339 field set requires more descriptor roles than the
  inherited four-role draft, and an indexed-only failed attempt cannot truthfully
  carry candidate or generation evidence. V15 therefore closes descriptor roles
  as bounded uppercase tokens and permits null candidate/generation only for
  failure arms while successful receipts require all of them.
- Invalidation: the active Native authority, row-7 registry identity,
  publication schemas, publisher implementation, Product Orchestration
  generation, Architecture Freeze pointer and downstream generated authority
  roots advance to V15. V14 bytes remain immutable predecessor provenance.
- Nonclaims: this decision does not fabricate source capture, G0 executable,
  host-pair, architecture/production review, accepted product, public release,
  signing, legal, benchmark or performance evidence.

## TD-034 — Native Toolchain V16 executable-recipe interface

- Status: `DECIDED`
- Authority: `docs/architecture/native_toolchain_capsule_v16.md`
- Parent: `TD-033 — Native Toolchain V15 descriptor-rooted P339 publication closure`
- Counterexample: immutable recipe V3 has zero command/test rows and cannot
  derive the nonempty frozen compiler graph; guessed future compiler digests,
  recursive controller execution, ambient host tools and universal wrappers
  are not valid repairs.
- Decision: preserve V15 publication and V14 source identities while adding
  recipe V4 with exactly 33 acyclic typed command rows and five lane tests.
  References admit only current G0 command rows, source-lock members and prior
  outputs; source and command identities are revalidated before runtime use.
- Consumer migration: command registry V3 advances only row 2 source capture
  and row 14 independent capture verification to recipe V4. Rows 1 and 11
  retain the concrete V2 recipe contract until external source/CAS/G0 bindings
  permit descriptor-rooted materialization.
- Invalidation: active Native authority, recipe/registry schemas and instances,
  capture producer/verifier bytes, Product Orchestration generation,
  Architecture Freeze pointer and downstream authority roots advance to V16.
- Nonclaims: no source capture, source lock, source CAS, G0 executable,
  concrete runtime recipe, compiler build, host qualification, equality,
  review, publication, release, credential, signature or legal evidence is
  inferred.

## TD-035 — Native Toolchain V17 dynamic x86-64 bootstrap hosts

- Status: `DECIDED`
- Authority: `docs/architecture/native_toolchain_capsule_v17.md`
- Parent: `TD-034 — Native Toolchain V16 executable-recipe interface`
- Counterexample: the immutable V1 host profile rejects physical x86-64 CPUs
  solely because their vendor/family/model is not Intel N100 or AMD Zen 4 and
  couples backend choice to those CPU-branded aliases.
- Decision: accept every physical x86-64 observation with long mode, SSE2,
  no CPUID hypervisor bit and the frozen TPM, IOMMU, RAM, measured-boot and
  isolation gates. Preserve two independent hosts while allowing equal CPU
  identities. Select `HOST_0`/`HOST_1` by canonical observation SHA-256 and
  assign distinct source-independent VMMs by stable append-only registry
  ordinal.
- Contract: add runtime observation, dynamic profile v2, VMM registry,
  deterministic selection and feasibility v2 schemas; publish
  `CAP-NATIVE-BOOTSTRAP-HOST-PAIR-V2` with generic host-slot bindings.
- Invalidation: active Native authority, host selector/qualifier, V1-000H/B
  capability bindings, proof mutations, invalidation closure and Product
  Orchestration advance to V17/V19. Native V16 and Product V18 remain
  immutable predecessor provenance.
- Nonclaims: no host lease, observation, TPM quote, capability, qualification,
  source capture, G0 binding, build, review, publication or release evidence
  is inferred.

## TD-010F-A8-PRODUCT-ORCHESTRATION-V20

- Status: `DECIDED`.
- Product V19 is immutable and remains replayable.
- `V1-000#evidence -> V1-003#implementation` is noncausal because the
  toolchain lock verifies authored pins but does not produce the version or
  Actor policy documents.
- Product V20 moves that single lock read and phase edge to
  `V1-003#evidence`, versions every direct authority consumer, and keeps all
  external evidence boundaries fail-closed.

## TD-036 — Product V101 exact filesystem-kind contracts

- Status: `DECIDED`.
- Authority: `docs/architecture/v1_roadmap_filesystem_kind_successor_v1.md`.
- Parent: Product Orchestration V100, manifest SHA-256
  `4386ac3d38691e8efe145b71578322753c57392a9af8405315f51decfcf19e83`.
- Counterexample: V100 declares 21 repository directories as exact files and
  the linked-worktree `.git` control file as a recursive directory. The
  controller rejects a selected directory before candidate staging.
- Decision: change only `kind`, `scope` and `digest_rule` in the exact 22
  mismatched task rows. Bind every repaired row to its current checkout type
  and add one exact negative contract per row.
- Invalidation: invalidate the 258-phase union rooted at the implementation
  phase of each of the 19 affected tasks. Keep bootstrap trust and product
  implementation outside the union. Do not reuse prior product evidence.
- Nonclaims: this repair provides no product implementation, evidence,
  external capability, publication, release, credential, signature or legal
  evidence.

## TD-037 — Product V102 strict canonical JSON authority

- Status: `DECIDED`.
- Authority: `docs/architecture/v1_roadmap_canonical_json_successor_v1.md`.
- Parent: Product Orchestration V101, manifest SHA-256
  `a105ac9ee27918d48cf37a8f703eb2cccde69936d853789e79a2a718b481cd93`.
- Counterexample: the V1-002 domain gate requires strict RFC 8785 bytes, but
  V101 emits 13 generated authority JSON members as indented JSON.
- Decision: serialize every generated JSON authority member as strict RFC 8785
  bytes, canonicalize the five declared V1-002 source JSON outputs, and add one
  exact negative representation contract.
- Invalidation: invalidate the 252-phase closure rooted at
  `V1-002#implementation`. Keep bootstrap trust and product implementation
  outside the closure. Do not reuse prior product evidence in the closure.
- Nonclaims: this repair provides no accepted product evidence, external
  capability, publication, release, credential, signature or legal evidence.
