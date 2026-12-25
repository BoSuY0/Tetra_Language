# Tetra Execution Kernel v1

> Some documents that this record names left the repository.
> See [how to read them](../spec/policy/reference_names.md#removed-documents).

Status: `DECIDED`

Canonical digest status: `PENDING_SHARED_DIGEST_CASCADE`

The canonical projections below are current architecture authority. Any byte
change requires a versioned successor, invalidates every declared descendant
and forces same-generation regeneration; textual token replacement or report
restamping is forbidden. The packed memrt TLS successor consumed by this
document is authoritative, but existing Kernel layout, reactor, combined and
security-projection digest literals remain nonpromotable predecessor values
until the shared quiet-source digest cascade updates every producer and
consumer together.

Decision ID: `TD-002`

Target: Linux x86-64 production runtime. The wasm32 runtime uses the same
domain semantics sequentially and creates no hidden workers.

Decision authority:
`user-delegated autonomous technical adjudication by GPT-5.6 Sol Ultra`.

## 1. Purpose

Execution Kernel v1 is the only process-wide owner of execution worker threads,
physical worker identity, CPU admission, parking, wakeup, runnable work,
cancellation and shutdown. It prevents Surface, Actor, Memory and host I/O from
creating competing general-purpose executors.

This document freezes architecture and ABI. It does not claim that the Kernel
exists in current HEAD. Implementation and promotion remain roadmap tasks.

### 1.1 Security authority inputs

The Kernel consumes the adjudicated Broker stack, allocator, seccomp and trace
authorities through this architecture-only binding. Runtime evidence must bind
the same projection generation independently; roadmap topology, review packet
IDs and historical report status are deliberately absent from this contract.

```text
schema=tetra.security.execution-kernel-binding.v3
consumer=execution_kernel_v1
broker_worker_stack_geometry_decision=P92-BROKER-WORKER-STACK-GEOMETRY-V1
broker_worker_stack_geometry_digest=53cfcc6d7238e053923b233aede5351c92c3dcdbce175232d42d754382c46ad9
broker_arena_allocator_digest=d85098285b8c82e90079eafda1d94cf1a66fa9e6463ebe7310a27cb81b84d3be
seccomp_compiler_projection_sha256=a0c48b544c05279546c8cc17b50cec1e789acfb2ce21038949f6b8f7bbfc943f
trace_isolation_bundle_sha256=ca94b0b1bca2eafaaf9a1a468779a0f85a36bfcbe4bf3c343f094435bf679c7c
security_authority_graph_json_sha256=78e06c10073c744547744b934f8d81620deda49b64e72b857eb8c2a2d48b2843
claim_scope=ARCHITECTURE_ONLY
```
<!-- TETRA-AUTHORITY-DIGEST-V1
entry_id=b0919dd62b037b154feb2e6b144c8ec4ce4160fe05550126dee2a571d91e5a6f
payload_sha256=66fce55902f80a6fcde3a47a43e94d301dab087a58c544f084255878fd37cb99
-->

Each value hashes the exact LF-terminated inner canonical projection or, for
the graph, the complete canonical JSON bytes. Any change invalidates the
Kernel security projection and all graph descendants. No producer-authored
PASS, topology count or mutable workflow receipt can replace these bytes.

The seccomp input is the 32-object v2 authority. Ordinary Kernel roles retain
the accepted C1..C4 semantics. Evidence-required candidate startup selects
C5_R2, while V1-042S separately binds C6_W2 for the worker and C7_R2 for the
controller. Kernel may consume those final programs but cannot merge their
sources, regenerate cBPF or reuse Broker message ranges.

## 2. Provenance

Observed repository state:

- repository HEAD:
  `72d0c0f6646b8c0e08b45cac2852f735ffd28a09`;
- preserved superseded-roadmap input SHA-256 (not a current path):
  `3bcbaace766234b6e4b841f721c41c368e6d3555b8d454dc85fc26fb6fb90bb6`;
- external Surface worktree root:
  `/home/tetra/.codex/worktrees/Tetra_Language/codex-surface-2`;
- root-relative `.workflow/tetra-architecture-map/current-map.md` SHA-256:
  `7126732c4b4b6ba0103095c9c9a38a52e4943bb6c50dccc36deef33022cc8577`;
- root-relative `.workflow/tetra-architecture-map/consensus.md` SHA-256:
  `9459b7170654c7a8b332e2cdb2a9aa4f14b8c2b15f142c3366a020b233e14121`;
- external contextual worktree HEAD:
  `383384adc0589d7535fc1e236620b72fdf87bc1b`;
- `compiler/runtime/islandkernel/kernel.go` SHA-256:
  `ddf724d09e1d7664038862826c824fc967e3b6f4f97e406e5ab79aec1a238094`;
- `compiler/runtime/actorsrt/actorsrt_core.go` SHA-256:
  `09e155e55a1e3b1a0f1ac2f533538f7e1191138194faaf756addbb083338bf40`.

Ancillary-receive semantics were checked against Linux commit
`3b029c035b34bbc693405ddf759f0e9b920c27f1`: `net/unix/af_unix.c` SHA-256
`f82232067634e57ad5f90edc98bf9a96fd865a74540f213af47f7be9b7467231`,
`net/core/scm.c` SHA-256
`5f8e42321b4d76f1add11840b2ac7f696738d5d1c71fa67990e37afcc91c2b2e`,
`include/net/scm.h` SHA-256
`cb25a2647fbfec403f71c838bc36c3bccc568d4b00b69452aa8666ee67d207f0`
and `include/linux/socket.h` SHA-256
`0ae8660124027be304db61b51eef511232358a7efa2e01580ea929ad4e4e53bd`.
Linux `MSG_PEEK` clones queued `SCM_RIGHTS`; therefore it is forbidden by the
contract rather than treated as a sizing probe.

The external files are ignored and untracked. Their contextual Git commit does
not bind their bytes; the SHA-256 values above do. `consensus.md` is a design
draft, not an approval. This document adopts its single-owner/domain core,
amends exact ABI, lifecycle, limits and TLS rules, and rejects every remaining
user-choice placeholder.

Graphify was used for navigation. Its report names current HEAD but includes
dirty and untracked inputs, so it is not clean-commit release evidence.

The memrt worker-TLS successor is decision
`TD-003B-MEMRT-WORKER-TLS-CONTROL-V1`, adjudicated in
`.workflow/tetra-v1-roadmap-ultra-rearchitecture/decisions/
P180-memory-kernel-tls-successor.md`. It consumes P174's repaired successor
SHA-256
`b0a468a26f8d9a8d2c2a996de7a980e32e37ff35a85d0954529d31837e6b79ca`
and independent P176, P177 and P178 review digests recorded there. P183's
pre-publication review forced the lifecycle erratum recorded by the same
decision. The exact TLS leaf is 2,117 UTF-8 bytes with SHA-256
`a5e770fe832bae823de370ddf80f734ca52576a4a79ba7589c22e674f9b9db55`.
These hashes establish architecture provenance, not implementation or release
evidence.

## 3. Current observed state

- No `compiler/runtime/buildruntime/execkernel/` implementation exists.
- `compiler/runtime/islandkernel/` is a semantic Memory Islands policy engine,
  not a physical executor.
- Current Surface worker paths do not provide immutable plans with proven
  disjoint writes.
- Current Actor runtime is single-thread cooperative, owns r15 as a Scheduler
  pointer and saves/restores r15 in Actor frames.
- Current compiler forbids actors/tasks with memrt v2.
- `parallelrt` is model/evidence infrastructure and explicitly is not the
  production Actor executor.

These facts are migration inputs, not permission to weaken v1 scope.

## 4. Selected architecture

One private, compiler-owned Kernel hosts four disjoint domain types:

1. `SurfaceRenderDomain` executes only compiler-enumerated fused tile-closure
   batches from an immutable `PreparedRasterPlan`.
2. `ActorDomain` executes Actor turns only after safe points, r15 migration and
   exclusive-running state are proven.
3. `BlockingIODomain` owns persistent workers for regular-file operations only.
4. `ReactorDomain` has one non-execution owner for timer, network and watch
   readiness.

SurfaceRenderDomain and ActorDomain share the Kernel physical CPU workers and
CPU budget. BlockingIODomain and ReactorDomain use Kernel-owned auxiliary host
threads counted in `P+B+R`, but those threads are not physical execution
workers and never enter Tetra dispatch. The four domains do not share queues,
job descriptors, cancellation state or lifetime. One top-level arbiter owns
cross-domain fairness. The runtime process never calls libc, Wayland, Vulkan or
another host-TLS ABI while memrt FS is attached. A separately executed bounded
Surface Host process owns windowing, GPU submission, clipboard, IME and text
bridge; the coordinator owns logical requests and communicates only through
validated SOCK_SEQPACKET/reactor descriptors. Host C is not a renderer.

### 4.1 Alternatives

| Alternative | Weighted result | Disposition |
| --- | ---: | --- |
| Staged singleton Kernel with domains | 485/500 | selected |
| Permanent Surface and Actor pools | 320/500 | rejected |
| Immediate shared Surface/Actor pool | 314/500 | rejected |
| Actors as the universal executor | 258/500 | rejected |

Weights follow the project adjudication order: safety/correctness 25,
security 15, complete v1 semantics 14, single ownership 12, boundedness 10,
ABI/migration 8, verifiability 6, performance 5, maintainability 3 and cost 2.

Separate pools are rejected because they create double thread, TLS and shutdown
ownership. Immediate sharing is rejected because current Actor r15/state is not
M:N-safe. Actors-as-executor is rejected because Actor scheduling semantics do
not preserve fused Surface tile closure, UI affinity or write-span isolation.

## 5. Global invariants

1. Exactly one live Kernel instance exists per process.
2. Only the Kernel allocates physical worker IDs and creates runtime threads.
3. A physical worker ID is process-unique, monotonic and never reused.
4. Lane ID, Actor ID, memrt shard, TLS generation and node epoch never
   substitute a physical worker ID or Kernel handle generation.
5. CPU execution workers keep `r15 == WorkerLocalV1*` from READY through
   QUIESCING.
6. When memrt is present, `fs:32 == r15`; `%fs` remains memrt-owned TLS.
7. Reactor and blocking threads have FS base zero, r15 zero, no WorkerBinding
   and no physical worker ID.
8. One Actor executes on at most one physical worker at a time.
9. A Surface lane writes only byte spans declared by its immutable plan.
10. Queues, tickets, descriptors, domains, workers, caches and scratch all have
    exact finite limits.
11. Resource exhaustion fails before publication or external mutation.
12. A release-published descriptor is immutable until acquire-join.
13. Handle generation never wraps; a saturated slot is permanently retired.
14. Only the current worker detaches its ACTIVE memrt TLS.
15. Unexpected death or identity corruption after READY is process-fatal.
16. memrt alone owns the packed atomic control at absolute TLS offset 56;
    Kernel records only the opaque authenticated base and never decodes,
    copies, mirrors or writes that word.
17. Final active detach restores captured FS first and then addresses only
    `[retained_memrt_tls_base+56]`; restored `%fs:56` has no Memory authority.
18. Surface lanes, the separate Surface Host and DRM/GPU broker, the reactor
    and blocking workers never consume a memrt TLS control or generation.
19. A successful DETACHED publication revokes all access to every slot byte;
    the absolute base is discarded and no diagnostic or teardown path reads it.

The process boundary is asymmetric. The distinct Surface Host consumes only
its manifested glibc loader/TLS closure. `SurfaceDrmBrokerV1` is a Rust
`no_std`, static-PIE, single-reactor process with no libc/glibc, thread-runtime
TLS or memrt mapping. Neither is a Kernel worker. A broker `PT_TLS`, TLS
relocation, `__tls_get_addr`, pthread/libc symbol or second clone site is a
static admission failure, not a host-runtime fallback.

## 6. Topology and thread budget

The selected CPU count is:

```text
P = max(1, min(affinity_count, quota_count, configured_cap, 64))
```

- `affinity_count` comes from a dynamically sized `sched_getaffinity` mask.
- Effective cpuset is intersected with that mask.
- `quota_count` is the floor of the smallest finite ancestor cgroup-v2
  `cpu.max` quota/period ratio, clamped to at least one.
- Legitimately absent controllers are unconstrained.
- A present but unreadable, malformed or contradictory topology input selects
  `P=1` and records a stable degradation reason.
- `configured_cap` is compiler/link metadata in `ExecConfigV1`, default 64.
  Production behavior does not read an environment override.
- P is a live-worker count/cap, not an ID ceiling. Coordinator ID is one.
  Helper reservations consume monotonically increasing nonzero bit63-clear IDs;
  a failed reservation retires its ID, so live IDs may have gaps and never reuse.
- Surface uses at most `min(P, 4)` lanes and at most three helpers.
- Actor promotion may use all P workers after a fresh topology probe.

The no-return native `_start` first establishes the section-4 SHSTK state from
`linux_x64_control_flow_security_profile_v1.md`; Kernel cannot publish a
runtime identity before STATUS/LOCK/mutation/range evidence is exact. Each CPU
helper has a 2 MiB usable normal stack, one guard page on each side and
16-byte top alignment. Each blocking/reactor auxiliary has a 256 KiB usable
normal stack with one guard page on each side and the same alignment. Every
runtime thread uses syscall 435 `clone3` with one zero-initialized 88-byte
`struct clone_args` and exact numeric flags `0x01bd0f00`, namely
`CLONE_VM|CLONE_FS|CLONE_FILES|CLONE_SIGHAND|CLONE_THREAD|CLONE_SYSVSEM|
CLONE_SETTLS|CLONE_PARENT_SETTID|CLONE_CHILD_SETTID|
CLONE_CHILD_CLEARTID`. Its fields are `flags` above, `pidfd=0`, exact prepared
`child_tid` and `parent_tid` addresses, `exit_signal=0`, usable normal-stack
base and exact class `stack_size`, prepared memrt TLS base for CPU+memrt or
zero otherwise, and zero `set_tid`, `set_tid_size` and `cgroup`. No flag,
address or size is inferred from libc defaults. Old `clone`, a top-of-stack
value in `stack`, zero `stack_size`, class-size substitution or a post-READY
thread is forbidden.

Linux derives each child shadow extent from this exact class stack size. The
child's first call-free instructions execute RDSSP, derive and validate the
page-aligned shadow base/extent at or above 4 GiB, require STATUS exactly
SHSTK and both inherited-lock mutation probes to fail EPERM, and release-
publish its fixed `WorkerShadowContextV1` row ACTIVE_NO_TOKEN. Only then does a
CPU trampoline establish `r15 == WorkerLocalV1*`; an auxiliary establishes
r15 zero, raw-reads FS and requires zero. No child may CALL or execute a TLS
access, stack protector, sanitizer, profiler, libc, compiler runtime,
allocator or Tetra instruction before the shadow proof and class identity.

Disassembly evidence proves syscall number, all 88 input bytes, first-child
instruction sequence, absence of pre-proof CALL/TLS relocations and guarded
normal/shadow ranges. A hardware evidence probe reads SSP, FS and r15 before
READY for every active class. Physical-ID exhaustion before bit63 is
`RESOURCE_EXHAUSTED` before memrt prepare; auxiliary rows have physical ID zero
and never enter that namespace.

Before the first clone, the coordinator blocks every catchable asynchronous
signal with raw `rt_sigprocmask`. Every child inherits that mask and is
forbidden to change it when the child is a runtime `CLONE_THREAD` worker.
The distinct Surface Host process uses a raw pre-exec trampoline that restores
the frozen Host mask (SIGPIPE blocked; SIGINT, SIGTERM, SIGHUP and SIGCHLD
unblocked; all other catchable signals at their default inherited mask) and
default dispositions immediately before `execve`. A signal pending between
clone and reset is delivered after reset; Host exit makes bootstrap fail through
the pidfd and never transfers the signal to a runtime worker. `SIGKILL` and
`SIGSTOP` remain unmaskable. Synchronous
`SIGILL`, `SIGTRAP`, `SIGBUS`, `SIGFPE` and `SIGSEGV` keep default fatal
disposition. An evidence build may install only a raw-assembly, alt-stack
diagnostic handler that writes one fixed record and terminates without
returning. `SIGPIPE` stays blocked and socket writes use `MSG_NOSIGNAL`.

The coordinator creates one nonblocking `signalfd` for the blocked process
signal set before READY. The one reactor is mandatory for every Linux runtime
and reads fixed-size signalfd records with raw syscalls; only a CPU worker
consumes the resulting Kernel descriptor
and runs Tetra cancellation or shutdown logic. A reactor or blocking thread
therefore cannot enter a libc or Tetra signal handler while FS is zero.
Thread-directed signals to auxiliary workers and handler installation after
initialization are forbidden.

Every runtime-owned clone3 site is in the generated Kernel text manifest. All
CPU workers, the mandatory reactor and any enabled blocking workers start
before READY; a domain whose thread class was not enabled in `ExecConfigV1`
cannot be opened later. No helper publishes its role-ready acknowledgement
until the staged filter installation below completes.

V1-041S installs a monotonic three-level seccomp tree. The single-thread
bootstrap filter is inherited by every child. After the last activation and
all mappings, queues and TLS are frozen, the coordinator applies one common
no-new-thread successor with `SECCOMP_FILTER_FLAG_TSYNC` while all filter trees
are identical. It rejects a nonzero returned TID or any error. Only then does
each auxiliary install its immutable role child and release-publish a
role/TID/filter-digest acknowledgement; the coordinator validates every row and
installs the CPU role child last. Role children deny further filter mutation.
No Kernel READY, Host ticket, Actor admission or user code precedes the complete
acknowledgement set. Applying TSYNC after role trees diverge, independent
non-inherited roots or a missing role acknowledgement is fatal.

All roles deny old clone/unshare/unmanifested clone3 and SHSTK mutation;
CPU/blocking roles also deny map_shadow_stack and Actor-shadow munmap, while
only the reactor permits their exact manifested IPs/arguments. Static
selected-input scanning plus all role receipts enforce the single thread and
shadow-map owner; a common IP allowlist or thread-count cap is not proof.

When Surface is enabled, the generated launcher creates exactly one external
Host process before memrt attach or runtime threads. The compiler embeds the
separate PIE Host ELF bytes and SHA-256 in the executable/package manifest. The
launcher verifies and copies those bytes into an `MFD_ALLOW_SEALING|MFD_CLOEXEC`
memfd, removes writable mappings, applies WRITE/GROW/SHRINK/SEAL and uses
`execveat(AT_EMPTY_PATH)`; PATH, symlink and mutable on-disk resolution reject.

The launcher creates a bounded `SOCK_SEQPACKET|SOCK_CLOEXEC` pair and sealed
capability memfd, then uses process `clone3` without `CLONE_VM`, `CLONE_THREAD`,
`CLONE_SIGHAND`, `CLONE_FILES` or `CLONE_SETTLS`. In the child raw pre-exec
path, a collision-safe normalizer accepts `old==new` only after verifying the
required flags; otherwise it uses `dup3` to make fd 3 the control channel, fd 4
the ticket and fd 5 the `O_CLOEXEC` ELF. It never calls `dup3(old,old,...)`.
Every other non-stdio fd is closed, signal mask/dispositions are reset and
`execveat(5,"",argv,envp,AT_EMPTY_PATH)` runs with no secret. The exact
interpreter and every recursive dependency are manifest-fixed sealed memfd
identities. The loader is built from the pinned glibc source with a versioned
`RTLD_START` patch whose relocation-free, call-free raw preamble checks status,
enables and locks SHSTK with WRSS disabled, proves both mutation attempts return
`EPERM`, and only then makes the first call to `_dl_start`. A stock loader,
binary patch or first loader CALL before this proof rejects. The only
environment names are `XDG_RUNTIME_DIR`, `WAYLAND_DISPLAY`,
`DBUS_SESSION_BUS_ADDRESS`, `LC_ALL=C.UTF-8` and `TZ=UTC`; `LD_*`, `PATH`,
`HOME`, TCP D-Bus and extra entries reject. Host validates fd 3/fd 4 and ticket
seals/size/digest/TTL, copies the secret into a fixed private buffer, closes fd
4 after authentication and `explicit_bzero`s only the private copy. It never
writes the sealed ticket. It restores CLOEXEC on fd 3, enables `SO_PASSCRED`
and authenticates before Kernel READY.
The Host therefore receives normal loader/libc TLS and no runtime address-space
access.
The runtime endpoint is nonblocking and owned by the reactor; all buffers are
pinned by CPU workers. Host PID/pidfd, executable digest, peer credential,
capability, message size and generation are validated before request
admission. A second Host, restart after death, inherited ambient socket,
in-process FFI/Wayland/
Vulkan call or temporary FS-base swap is forbidden. Host and driver children
remain inside the evidence cgroup/process tree and their pids/RSS are bounded
by the Surface profile.

Host lifecycle is `ABSENT -> SPAWNING -> AUTHENTICATING -> READY -> DRAINING
-> DEAD`; no v1 edge leaves DEAD. The pidfd is registered and reaped exactly
once. Death after READY completes every pending descriptor exactly once and
makes Surface a permanent typed failure. Host cannot create child processes;
driver-owned threads remain bounded inside the Host cgroup.

Hard limits:

- CPU workers: `P <= 64`, including the coordinator;
- persistent blocking workers: `B <= 4`;
- reactor owners: `R = 1` for every Linux runtime;
- maximum live OS threads attributable to the runtime: `P+B+R <= 69`;
- maximum Kernel usable normal stacks: 135,528,448 bytes; maximum Kernel
  shadow stacks: 135,528,448 bytes; maximum corresponding guards: 843,776
  bytes; admission charges all three before a helper publication;
- one fixed WorkerShadow mapping: 8,192 bytes, 69 rows and 3,776 required-zero
  tail bytes;
- domain slots: 16, comprising up to 14 Surface, one Actor and one Blocking;
- global ticket slots: 8,192;
- per-worker Actor deque entries: 1,024;
- global Actor injection entries: 4,096;
- Blocking I/O queue entries: 256;
- reactor submit descriptors: 32,768;
- reactor completion descriptors: 32,768;
- fd-capability records: 65,536;
- reactor-registration records: 65,536, exactly one per fd-capability slot;
- in-flight fd-admission records: 256;
- authenticated bootstrap import authorities: 16;
- initial imported fd capabilities: 64 per authority and 256 process-wide;
- evidence-required control-seal descriptors: exact child private fd 199 under
  one lifecycle-FD credit and one controller O_RDONLY description, neither an
  fd-capability record;
- Surface lanes per batch: four;
- in-flight Surface fused tile-closure batches per Surface domain: one.

No limit can be raised by silent configuration. A versioned decision and fresh
capacity, RSS, fairness and failure evidence are required.

## 7. Private provider ABI

All arguments/results occupy 64-bit SysV slots on Linux x86-64. Pointer slots
are process-local addresses and are never serialized. Every returned status is
an i32 in the low half of RAX; the upper half is zero.

Ordered provider entries and exact slot semantics:

| Order | Symbol | Exact signature |
| ---: | --- | --- |
| 1 | `__tetra_exec_v1_abi_version` | `() -> u64` |
| 2 | `__tetra_exec_v1_capabilities` | `(out_ptr:u64, out_bytes:u64) -> status:i32` |
| 3 | `__tetra_exec_v1_init` | `(config_ptr:u64, config_bytes:u64) -> status:i32` |
| 4 | `__tetra_exec_v1_domain_open` | Exact canonical provider entry 4 below. |
| 5 | `__tetra_exec_v1_prepare_batch` | Exact canonical provider entry 5 below. |
| 6 | `__tetra_exec_v1_submit` | `(ticket_handle:u64) -> status:i32` |
| 7 | `__tetra_exec_v1_join` | Exact canonical provider entry 7 below. |
| 8 | `__tetra_exec_v1_cancel` | `(ticket_handle:u64, reason:u64) -> status:i32` |
| 9 | `__tetra_exec_v1_domain_close` | `(domain_handle:u64) -> status:i32` |
| 10 | `__tetra_exec_v1_shutdown` | `() -> status:i32` |

`abi_version` returns exactly one. Every pointer is nonzero, naturally aligned
for its target and valid for the complete declared byte range. Output pointers
must not overlap an input descriptor or another output. `capabilities` requires
at least 160 output bytes. `init` consumes exactly 64 config bytes.
`domain_open` accepts a closed domain-kind enum plus a versioned kind-specific
config; `config_ptr` is nonzero and 16-aligned and `config_bytes` is exactly 80.
The pairs zero/zero, zero/80, nonzero/zero, 79 and 81 are invalid; v1 has no
implicit per-kind default. `prepare_batch`
validates and pins an immutable descriptor and writes one ticket handle only on
success. `submit` is the only ticket publication. `join` consumes an absolute
`CLOCK_MONOTONIC` nanosecond deadline; `UINT64_MAX` means no deadline and zero
is a poll. `cancel` accepts only the closed reason enum. `domain_close` requires
zero live tickets. One generated public wrapper invocation may begin shutdown
exactly once from READY. That invocation creates a private attempt generation,
atomically closes admission, enters QUIESCING and owns the ordered domain
closure and teardown sequence in section 11.3; callers do not pre-close
domains. Only its internal resume path may re-enter the provider in QUIESCING
with that same authenticated attempt after `BUSY`. A different wrapper,
attempt, thread or a post-SHUTDOWN call returns `INVALID_STATE`.

Canonical provider bytes are UTF-8 with LF endings:

```text
tetra.exec.provider.v1
target|linux-x64-sysv
endian|little
pointer_bits|64
pointer_rule|nonzero_aligned_full_range_nonoverlap
1|name|__tetra_exec_v1_abi_version
1|signature|()->u64
1|semantics|return_exact_1_no_state_change
2|name|__tetra_exec_v1_capabilities
2|signature|(out_ptr:u64,out_bytes:u64)->status:i32
2|semantics|out_bytes_ge_160_write_exact_160_only_on_ok
3|name|__tetra_exec_v1_init
3|signature|(config_ptr:u64,config_bytes:u64)->status:i32
3|semantics|config_bytes_eq_64_one_shot_publish_ready_only_on_ok
4|name|__tetra_exec_v1_domain_open
4|signature|(kind:u64,config_ptr:u64,config_bytes:u64,out_handle_ptr:u64)->status:i32
4|semantics|closed_kind_config_bytes_eq_80_write_handle_only_on_ok
5|name|__tetra_exec_v1_prepare_batch
5|signature|(domain_handle:u64,descriptor_ptr:u64,descriptor_bytes:u64,out_ticket_ptr:u64)->status:i32
5|semantics|descriptor_bytes_eq_96_validate_and_pin_write_ticket_only_on_ok
6|name|__tetra_exec_v1_submit
6|signature|(ticket_handle:u64)->status:i32
6|semantics|prepared_to_published_exactly_once
7|name|__tetra_exec_v1_join
7|signature|(ticket_handle:u64,deadline_ns:u64,out_result_ptr:u64)->status:i32
7|semantics|clock_monotonic_absolute_zero_poll_max_infinite_result_bytes_64
8|name|__tetra_exec_v1_cancel
8|signature|(ticket_handle:u64,reason:u64)->status:i32
8|semantics|closed_reason_exact_generation_no_cross_ticket_cancel
9|name|__tetra_exec_v1_domain_close
9|signature|(domain_handle:u64)->status:i32
9|semantics|zero_live_tickets_close_once
10|name|__tetra_exec_v1_shutdown
10|signature|()->status:i32
10|semantics|ready_begin_or_same_attempt_quiescing_resume_owns_domain_close_no_reinitialize
```
<!-- TETRA-AUTHORITY-DIGEST-V1
entry_id=bc7ff5349676afef793971870dee2647199a364e392394cc63faf68285c14d6d
payload_sha256=e2d69892a1f9e6142e5de7ae5329fc8c36f8cdb312a0c26ca9a457efed97d6c2
-->

Its SHA-256 is
`e2d69892a1f9e6142e5de7ae5329fc8c36f8cdb312a0c26ca9a457efed97d6c2`.

Native reactor and blocking submission use a separate six-symbol companion.
Keeping it separate preserves the frozen ten-symbol core provider and prevents
callers from substituting an untyped callback. Prepare validates a zero-control
256-byte template, reserves domain/queue credits, copies into Kernel-owned
storage, pins all ranges and writes the handle only on `OK`. Generated code has
no safe point or throwing edge between successful prepare and submit; submit
is the sole nonfailing release publication.

```text
tetra.exec.native-io-provider.v1
target|linux-x64-sysv
endian|little
pointer_bits|64
pointer_rule|nonzero_aligned_full_range_nonoverlap
symbol_count|6
descriptor_template|control_zero_reserved_zero
fd_creation_authority|Kernel_closed_callsites_only|signalfd4_frozen_mask|timerfd_create_CLOCK_MONOTONIC|inotify_init1|all_NONBLOCK_CLOEXEC
fd_import_authority|pre_READY_authenticated_bootstrap_SCM_RIGHTS_only|classes_DIRECTORY_STREAM_SEQPACKET|one_fd_exact_envelope
raw_fd_input|forbidden_from_source_descriptor_provider_argument_or_environment|unlisted_inherited_fd_closed
1|name|__tetra_exec_native_io_v1_prepare_reactor
1|signature|(domain_handle:u64,descriptor_ptr:u64,descriptor_bytes:u64,out_handle_ptr:u64)->status:i32
1|semantics|descriptor_bytes_eq_256_validate_copy_pin_acquire_fd_ref_reserve_unique_direction_and_credit_write_handle_only_on_ok
2|name|__tetra_exec_native_io_v1_submit_reactor
2|signature|(descriptor_handle:u64)->status:i32
2|semantics|reserved_to_armed_exact_generation_single_release_publication_wake_sole_reactor_attach_valid_prepared_never_fails
3|name|__tetra_exec_native_io_v1_cancel_reactor
3|signature|(descriptor_handle:u64,reason:u64)->status:i32
3|semantics|closed_reason_generation_tagged_cancel_word_then_same_generation_full_control_cas_loop_until_cancel_state_or_terminal
4|name|__tetra_exec_native_io_v1_prepare_blocking
4|signature|(domain_handle:u64,descriptor_ptr:u64,descriptor_bytes:u64,out_handle_ptr:u64)->status:i32
4|semantics|descriptor_bytes_eq_256_validate_copy_pin_acquire_fd_ref_or_close_exclusive_reserve_credit_write_handle_only_on_ok
5|name|__tetra_exec_native_io_v1_submit_blocking
5|signature|(descriptor_handle:u64)->status:i32
5|semantics|reserved_to_queued_exact_generation_single_release_publication_valid_prepared_never_fails
6|name|__tetra_exec_native_io_v1_cancel_blocking
6|signature|(descriptor_handle:u64,reason:u64)->status:i32
6|semantics|closed_reason_generation_tagged_cancel_word_then_same_generation_full_control_cas_loop_until_cancel_state_or_terminal
```
<!-- TETRA-AUTHORITY-DIGEST-V1
entry_id=49a424b3c25077b868e2dd90a18f3751ed1a0c3ac1008c595d94a49d0f75e7bb
payload_sha256=651f2055478dd0bf365a886b299b4a914260eb64284daa7ecf7b73f363fc7008
-->

The exact companion-provider SHA-256 is
`651f2055478dd0bf365a886b299b4a914260eb64284daa7ecf7b73f363fc7008`.

The compiler-generated consumer is fixed at link time:

```text
__tetra_exec_v1_dispatch(
    entry_id:u64,
    descriptor:u64,
    descriptor_bytes:u64,
    lane_id:u64,
    worker_local:u64
) -> status:i32
```

Before descriptor access, dispatch requires `worker_local != 0`,
`worker_local == r15` and `worker_local == WorkerLocalV1.self`. With memrt it
also requires `%fs:32 == worker_local`; without memrt the binding contains a
zero TLS base and the Kernel-only equality remains mandatory. A mismatch is
fatal `CORRUPT`, not a selectable identity source.

Canonical consumer bytes and digest:

```text
tetra.exec.dispatch-consumer.v1
1|__tetra_exec_v1_dispatch|(entry_id:u64,descriptor:u64,descriptor_bytes:u64,lane_id:u64,worker_local:u64)->status:i32
```
<!-- TETRA-AUTHORITY-DIGEST-V1
entry_id=223c9fd817db20265e9e379212bd85ef769da14b9c9253272635b0f5f3bf9c8f
payload_sha256=6df70829c0427e4458e64a671d4f251b05692d3b9a7eb7116a6ae78604093edc
-->

`6df70829c0427e4458e64a671d4f251b05692d3b9a7eb7116a6ae78604093edc`.

Runtime callback pointers, JIT, dlopen and user function pointers are forbidden.
The compiler emits a closed switch over entry IDs:

- `0x0001..0x0fff`: Surface pass IDs;
- `0x1000..0x1fff`: Actor turn/safe-point IDs;
- all other values: reserved and rejected in v1.

Blocking and reactor operations use validated native descriptors; they never
enter the Tetra dispatch consumer.

## 8. Core layouts

All reserved fields must be zero on input and output.

### 8.1 `ExecCapabilitiesV1`

Size 160, alignment 16:

| Offset | Field |
| ---: | --- |
| 0 | `abi_version:u32 = 1` |
| 4 | `struct_bytes:u32 = 160` |
| 8 | `kernel_provider_digest[32]` |
| 40 | `dispatch_consumer_digest[32]` |
| 72 | `max_cpu_workers:u32 = 64` |
| 76 | `max_domains:u32 = 16` |
| 80 | `max_tickets:u32 = 8192` |
| 84 | `max_surface_lanes:u32 = 4` |
| 88 | `max_blocking_workers:u32 = 4` |
| 92 | `max_reactors:u32 = 1` |
| 96 | `worker_binding_bytes:u32 = 192` |
| 100 | `worker_local_bytes:u32 = 192` |
| 104 | `capability_flags:u64` |
| 112 | `layout_digest[32]` |
| 144 | `ticket_slot_bytes:u32 = 192` |
| 148 | `activation_ticket_capacity:u32 = 4096` |
| 152 | `batch_ticket_capacity:u32 = 4096` |
| 156 | `reserved_zero:u32` |

Capability flags are bit 0 Surface, bit 1 Actor, bit 2 blocking I/O, bit 3
reactor and bit 4 memrt companion. Unimplemented capabilities remain zero and
cannot be emulated by another domain.

### 8.2 `ExecConfigV1`

Size 64, alignment 16:

| Offset | Field |
| ---: | --- |
| 0 | `abi_version:u32 = 1` |
| 4 | `struct_bytes:u32 = 64` |
| 8 | `configured_cpu_cap:u32`, range 1..64 |
| 12 | `enabled_domain_flags:u32` |
| 16 | `ticket_capacity:u32 = 8192` |
| 20 | `blocking_queue_capacity:u32 = 256` |
| 24 | `reactor_capacity:u32 = 32768` |
| 28 | `actor_deque_capacity:u32 = 1024` |
| 32 | `actor_injection_capacity:u32 = 4096` |
| 36 | `surface_lane_capacity:u32 = 4` |
| 40 | `reserved[24]` |

`enabled_domain_flags` is a closed bitset: Surface is bit 0 (`1`), Actor is bit
1 (`2`) and Blocking I/O is bit 2 (`4`). The linker derives the exact required
mask from the program registry and writes it into the generated configuration.
Startup rejects an unrecognized bit, a missing required bit or a strict superset;
there is no runtime feature negotiation. The reactor is mandatory and is not a
domain flag. memrt is selected by the link-time provider contract, not this
field. Release builds accept only the frozen values above except a smaller CPU
cap.

### 8.3 `ExecDomainConfigV1`

Size 80, alignment 16:

| Offset | Field |
| ---: | --- |
| 0 | `abi_version:u32 = 1` |
| 4 | `struct_bytes:u32 = 80` |
| 8 | `kind:u32` |
| 12 | `flags:u32` |
| 16 | `max_inflight:u32` |
| 20 | `lane_limit:u32` |
| 24 | `resource_budget:u64` |
| 32 | `owner_generation:u64` |
| 40 | `contract_digest[32]` |
| 72 | `reserved_zero[8]` |

`kind` is Surface 1, Actor 2 or Blocking I/O 3. The accepted profiles are
closed and exact:

| Kind | Required flags | `max_inflight` | `lane_limit` | Budget unit/value |
| --- | --- | ---: | ---: | --- |
| Surface | `0x7` | `1` | `min(P_live,4)` | scratch bytes, `8388608` |
| Actor | `0x7` | `4096` | `P_live` | committed bytes, `1073741824` |
| Blocking I/O | `0x7` | `256` | `4` | pinned bytes, `268435456` |

Surface flags are immutable-plan, coordinator-lane-zero and bounded-scratch.
Actor flags are required-safe-points, migratable and unique-ticket. Blocking
flags are pinned-buffers, regular-file-only and reactor-completion. The
contract digest is respectively the selected Surface descriptor, Actor
physical ABI or blocking descriptor digest. Any other flag, unit, value,
kind/digest pairing, zero owner generation or value that differs from the
closed production row rejects before domain allocation. Test-only reduced
profiles use a distinct non-promotable contract digest and cannot appear in a
release object or evidence row.

`owner_generation` is never caller-chosen entropy. It is the exact nonzero,
nonwrapping generation of the Kernel-owned root authority for that kind:
`SurfaceRuntimeRootV1`, `ActorRuntimeRootV1` or `BlockingIORootScopeV1`.
The corresponding authority is created before domain open, is authenticated by
the generated program registry, remains immutable through domain close, and is
retired rather than wrapped. Reuse across kind, root instance or closed domain
returns `STALE_HANDLE` before allocation.

The Blocking I/O capability creates exactly four persistent auxiliary workers
when enabled and zero when disabled. The complete v1 release profile enables
it; `P_live` never reduces or substitutes that fixed auxiliary count.

### 8.4 Handles

Domain, ticket and worker handles use:

```text
generation:u32 << 32 | slot_plus_one:u32
```

Zero and a zero half are invalid. A slot with generation `0xffffffff` is
retired permanently. Physical IDs, Actor refs, node epochs and memrt handles
cannot be decoded as Kernel handles.

### 8.5 `ExecJobHeaderV1`

Size 96, alignment 16:

| Offset | Field |
| ---: | --- |
| 0 | `abi_version:u32 = 1` |
| 4 | `header_bytes:u32 = 96` |
| 8 | `entry_id:u32` |
| 12 | `flags:u32` |
| 16 | `domain_handle:u64` |
| 24 | `descriptor_generation:u64` |
| 32 | `descriptor_contract_digest[32]` |
| 64 | `payload_ptr:u64` |
| 72 | `payload_bytes:u64` |
| 80 | `result_ptr:u64` |
| 88 | `lane_count:u32` |
| 92 | `reserved:u32 = 0` |

The Kernel validates full ranges, alignment, domain kind, generation, entry-ID
range, lane count and descriptor-specific schema before publication. Input and
result ranges cannot overlap. Header, payload and the identity/range of the
result area remain live and immutable until join. Result bytes are write-only
to declared disjoint lane spans before release-DONE; the coordinator reads them
only after acquire-join. `ExecJobHeaderV1.flags` is required-zero in v1; any
set bit returns `INVALID_ARGUMENT` before descriptor or payload access.
For a BATCH ticket, `owner_generation` equals its domain configuration's root
generation. `ExecJobHeaderV1.descriptor_generation` equals the generation in
the kind-specific descriptor and is copied unchanged to the result; it is not
the ticket generation. For an ACTIVATION ticket, `owner_generation` is the full
u64 ActorSlot generation, while the activation descriptor generation is the
zero-extended u32 packed ticket generation and equals the handle generation.
Its low-48 preclaim activation generation is a distinct lifecycle value.
Validation orders ticket control/handle, owner generation, descriptor
generation, then nested descriptor pointers; substitution fails before access.

### 8.6 `ExecResultV1`

Size 64, alignment 16:

| Offset | Field |
| ---: | --- |
| 0 | `abi_version:u32 = 1` |
| 4 | `struct_bytes:u32 = 64` |
| 8 | `status:i32` |
| 12 | `detail:u32` |
| 16 | `first_error_lane:u32`; `0xffffffff` means none |
| 20 | `completed_lanes:u32` |
| 24 | `submitted_lanes:u32` |
| 28 | `canceled_lanes:u32` |
| 32 | `ticket_handle:u64` |
| 40 | `descriptor_generation:u64` |
| 48 | `reserved[16]` |

`detail` contains a positive host errno if and only if `status` is `OS_ERROR`;
it is zero for every other status. All reserved bytes are required-zero on
input and written zero on output.

After terminal join, `ticket_handle` equals the joined BATCH handle,
`submitted_lanes` equals the immutable header lane count, every counter is at
most submitted, and `completed_lanes + canceled_lanes == submitted_lanes`.
For `OK`, completed equals submitted, canceled is zero and first error is
`0xffffffff`. For any returned non-OK terminal status, `first_error_lane` is
less than submitted and is the lowest lane whose immutable lane completion has
that reduced status; Kernel reduction always selects the lowest failing lane.
Impossible conservation, handle, generation, status or first-error tuples are
fatal `CORRUPT` before result bytes or evidence are consumed.

### 8.7 `WorkerBindingV1`

Size 192, alignment 64. READY identity fields are immutable:

| Offset | Field |
| ---: | --- |
| 0 | `abi_version:u32 = 1` |
| 4 | `struct_bytes:u32 = 192` |
| 8 | `state:atomic_u32` |
| 12 | `kind:u32` |
| 16 | `lifecycle_flags:u64` |
| 24 | `physical_id:u64` |
| 32 | `kernel_handle:u64` |
| 40 | `memrt_tls_base:u64` |
| 48 | `allocator_shard:u64` |
| 56 | `worker_local_ptr:u64` |
| 64 | `default_domain:u64` |
| 72 | `explicit_domain_policy:u64` |
| 80 | `memory_v2_full_digest[32]` |
| 112 | `maintenance_provider_digest[32]` |
| 144 | `kernel_contract_digest[32]` |
| 176 | `memrt_route_handle:u64` |
| 184 | `reserved_zero[8]` |

States are `FREE`, `RESERVED`, `MEMRT_PREPARED`, `ACTIVE_UNPUBLISHED`,
`READY`, `QUIESCING`, `DETACHED`, `JOINED` and `REVOKED`. Transition values are
generated from the layout contract; an unrecognized state or kind rejects.
`lifecycle_flags` is required-zero in v1; a set bit is
`INVALID_ARGUMENT` before activation and fatal corruption after publication.
`default_domain` is the opaque memrt memory-domain handle: it and
`explicit_domain_policy` are both zero in a Kernel-only binary. In a combined
binary the domain is nonzero, equals `WorkerLocalV1.default_domain`, remains
immutable from READY through detach, and `explicit_domain_policy` is exactly
`MEMRT_EXPLICIT_REQUIRED=1`. That policy forbids an implicit current-domain
allocation in Kernel, Actor or Surface code; every allocation passes its
authenticated domain handle.
`memrt_route_handle` is zero in a Kernel-only binary. A combined Kernel/memrt
worker receives one nonzero route handle before `READY`; it remains immutable
through detach and is checked against the process-root route table before any
remote-free publication.

The word at `memrt_tls_base+56` is not a `WorkerBindingV1` field. It is the
memrt-owned `MemrtWorkerTLSControlV1`: state bits 0..1, reserved-zero bits
2..31 and generation bits 32..63. Its states are `EMPTY=0`, `PREPARED=1`,
`ACTIVE=2` and `DETACHED=3`; generation is exactly never-reused slot ordinal
plus one in 1..16,384. Kernel may compare the opaque base to the authenticated
binding and READY evidence, but it cannot load the word even for diagnostics.
The complete ABI, masks, legal transition graph, memory order and failure map
are frozen in `execution_kernel_memrt_binding_v1.md`.

### 8.8 `WorkerLocalV1`

Size 192, alignment 64. Its address is stable from reservation through join:

| Offset | Field |
| ---: | --- |
| 0 | `self:u64` |
| 8 | `runtime_global:u64` |
| 16 | `binding_ptr:u64` |
| 24 | `physical_id:u64` |
| 32 | `scheduler_rsp:u64` |
| 40 | `current_actor:u64` |
| 48 | `local_queue:u64` |
| 56 | `allocator_shard:u64` |
| 64 | `park_epoch:atomic_u64` |
| 72 | `state_flags:atomic_u32` |
| 76 | `abi_version:u32 = 1` |
| 80 | `struct_bytes:u32 = 192` |
| 84 | `reserved_zero0:u32` |
| 88 | `default_domain:u64` |
| 96 | `scratch_base:u64` |
| 104 | `scratch_bytes:u64` |
| 112 | `handoff_actor:u64` |
| 120 | `handoff_lifecycle_word:u64` |
| 128 | `handoff_action:u32` |
| 132 | `reserved_zero1:u32` |
| 136 | `handoff_epoch:atomic_u64` |
| 144 | `handoff_payload_ptr:u64` |
| 152 | `handoff_payload_bytes:u64` |
| 160 | `handoff_completion_word:u64` |
| 168 | `remote_publisher_route:u64` |
| 176 | `shadow_context_ptr:u64` |
| 184 | `shadow_context_generation:u64` |

`state_flags` is a closed bitset: `PARKING=1`, `MAINTENANCE_DUE=2` and
`SHUTDOWN=4`; every other bit is reserved-zero and is rejected before use.
`park_epoch` is a nonzero, nonwrapping `u64`. Parking uses `futex_waitv` over
its two little-endian 32-bit words with the same acquired 64-bit snapshot;
every producer increments the complete word with release `fetch_add` and
issues `FUTEX_WAKE_PRIVATE` on the low word. A low-word wrap changes the high
word, so a waiter cannot sleep on an ABA-equal pair. Full 64-bit exhaustion is
fatal before publication. Kernel startup requires `futex_waitv`; `ENOSYS`, an
unsupported flag set or an invalid word address rejects the Linux-x64 runtime
before READY rather than selecting a weaker parking algorithm.

The handoff fields are the sole Actor-stack-to-scheduler-stack publication
record. They are all zero outside a handoff. `handoff_action` is `WAIT=1`,
`RESCHEDULE=2`, `TERMINATE=3` or `TASK_COMPLETE=4`; every other value rejects.
The three payload fields are zero for the first three actions. `TASK_COMPLETE`
names an exact redundant pointer/range and completion word for validation; the
durable immutable candidate authority is the precharged Task-owned result
allocation, never this WorkerLocal record. The running Task saves its complete
context, fills the record and switches to `scheduler_rsp` while lifecycle is
still `RUNNING` and `current_actor` is nonzero.

After the stack switch, only the same target scheduler trampoline validates the
complete Task slot and generation, owned-region state, result allocation and
range, candidate kind, completion epoch and nonzero nonwrapping handoff epoch.
It authenticates and release-sets the parent's existing Task-work bit, then
clears every handoff byte and `current_actor` before its release lifecycle CAS.
Those zeroing stores are sequenced before the CAS. The successful
`RUNNING(old_worker,g) -> TASK_FINALIZE_READY(worker0,g)` CAS is that worker's
last Task, composite, candidate-allocation or Task-stack access. It may then
touch only Kernel scheduling state and publish the mandatory post-READY owner
wake. A failed CAS reauthenticates the complete lifecycle word while the local
validated candidate remains pinned; it never publishes a partially cleared
handoff as READY. Owner acquire-claim derives the candidate from the
authenticated Task-owned allocation, not WorkerLocal. Ordinary Actor handoff
actions retain their separately specified lifecycle/ticket protocol.
`handoff_epoch` exhaustion is fatal before an old record can alias.
`remote_publisher_route` is zero outside memrt remote publication. Generated
drop glue CASes zero to the authenticated route handle before taking a route
publisher credit and clears it only after link, wake and publisher release; a
nested or substituted route is fatal corruption.

CPU WorkerLocal offsets 176 and 184 bind exactly its immutable
`WorkerShadowContextV1` row and nonzero row generation from reservation through
JOINED. A Kernel-only CPU still has this SHSTK binding; these fields are not
memrt state. The row pointer is 64-aligned inside the fixed mapping below and
its physical ID/generation must match WorkerLocal and WorkerBinding before any
Actor pivot. Auxiliary threads have no WorkerLocal and instead bind their row
through the immutable `KernelThreadStartV1` supplied to the call-free child
trampoline.

### 8.8A `WorkerShadowContextV1` and fixed mapping

Kernel reserves one 8,192-byte, page-aligned, RuntimeGlobal-owned mapping
before any thread creation. Exactly 69 rows of 64 bytes occupy offsets
0..4,415 and bytes 4,416..8,191 are required-zero tail. Row 0 is main; rows
1..63 are CPU-helper slots; row 64 is the reactor; rows 65..68 are blocking
workers 0..3. An inactive configured slot remains FREE. The extent, indices
and tail never depend on P, enabled blocking count or thread creation success.

Each row contains `worker_generation:u64` at 0, `physical_id:u64` at 8,
`shadow_base:u64` at 16, `shadow_extent:u64` at 24, `saved_ssp:u64` at 32,
`restore_token_addr:u64` at 40, `context_generation:u64` at 48 and
`state_flags:atomic_u64` at 56. CPU rows carry their exact nonzero physical ID;
reactor/blocking and inactive rows carry zero. States and ordering are FREE=0,
PREPARING=1, TOKEN_READY=2, ACTIVE_NO_TOKEN=3, CLOSING=4 and CLOSED=5 with high
bits zero and acquire-release successful CAS/acquire failure. Runtime
scheduler rows normally remain ACTIVE_NO_TOKEN; TOKEN_READY exists only while
their restore token is not the current hardware context.

`KernelThreadStartV1` is 64 bytes aligned to 16: ABI/version u32 at 0/4,
class u32 at 8 (`CPU=1`, `REACTOR=2`, `BLOCKING=3`), fixed row index u32 at
12, nonzero activation generation u64 at 16, row pointer u64 at 24, row
generation u64 at 32, WorkerLocal pointer u64 at 40 (CPU only, zero auxiliary),
normal stack base u64 at 48 and exact class size u64 at 56. Parent payload
writes precede child release; the child acquire-validates this record before
publishing its row. Runtime-global scan, variable row array, TLS substitution,
an auxiliary WorkerLocal and a second SSP/token table are forbidden.

Terminal proof joins all children, requires every row CLOSED or an inactive
FREE row, zero range/SSP/token/context payload, retained nonwrapping row
generation for every used slot, exact zero tail and no hardware SSP in a former
range. It then makes the complete mapping read-only, records base, extent,
layout/content digest and one-unmap receipt, and never reopens or scans a
variable prefix.

`local_queue` is zero when Actor is absent. When Actor is linked, it is a
nonzero 64-aligned pointer to this worker's unique Kernel-owned 1,024-entry
Chase-Lev deque, allocated before READY and immutable through JOINED. Only its
bound worker accesses the bottom; authenticated thieves access the top. It may
not alias another worker's deque, a Surface queue or descriptor memory.

`scratch_base` and `scratch_bytes` are both zero outside a Surface lane
dispatch. For a Surface lane they name one page-aligned, nonempty, checked span
of at most 8,388,608 bytes inside that domain's pinned scratch lease. The span
is exclusively writable by the bound worker for the current ticket and lane,
cannot overlap another lane, input, result or guard page, and is cleared before
the ticket can complete or the worker can dispatch different work. Actor and
maintenance dispatch require the zero pair.

### 8.9 `RuntimeWakeStateV1`

The Kernel process root owns one 16-byte, 8-aligned wake state:

| Offset | Field |
| ---: | --- |
| 0 | `parking_mask:atomic_u64` |
| 8 | `shutdown_generation:atomic_u64` |

Bit `n` of `parking_mask` is owned by the live CPU worker whose immutable
Kernel handle slot is `n`; at most bits 0..63 exist. A worker sets its bit only
while publishing `PARKING`, and clears it before dispatch or after any wake.
The shutdown generation is nonzero and nonwrapping once shutdown begins; zero
means READY admission. Overflow is fatal before publication.

### 8.10 `KernelTicketSlotV1`

The Kernel owns exactly 8,192 ticket slots, each 192 bytes aligned to 64. Slots
0..4095 are permanently kind `ACTIVATION=1` and map one-to-one to the shared
Actor/Task slot index. Slots 4096..8191 are permanently kind `BATCH=2`. Kind is
derived from the physical index and repeated in the record; disagreement is
fatal corruption.

| Offset | Field |
| ---: | --- |
| 0 | `control:atomic_u64` |
| 8 | `flags:atomic_u32` |
| 12 | `reserved_zero0:u32` |
| 16 | `domain_handle:u64` |
| 24 | `owner_generation:u64` |
| 32 | `descriptor_contract_digest[32]` |
| 64 | `descriptor_storage[96]` |
| 160 | `result_epoch:atomic_u64` |
| 168 | `cancel_word:atomic_u64` |
| 176 | `reserved_zero2[16]` |

`control` is exactly `generation<<32 | state<<16 | kind`; kind occupies bits
0..15, state 16..31 and the nonzero nonwrapping generation 32..63. Every state
transition CASes the full word. A state-only CAS or separately validated
generation is invalid and cannot race a recycled slot.
`cancel_word` is `generation<<32 | reason`; initialization writes the current
control generation with reason zero before release-publishing a reservable
state. Cancellation CASes only exact `(generation,0)` to the closed nonzero
reason, then CASes the full control into its cancellation state. If that CAS
loses to completion, the same-generation reason is ignored; recycle writes
`(next_generation,0)` before publishing the next control. A stale cancel can
therefore neither mutate nor be observed by a recycled slot.

An activation slot stores exactly one 64-byte
`ActorActivationDescriptorV1` in bytes 64..127 and requires bytes 128..159
zero. Its `descriptor_contract_digest` is exactly the standalone TD-005
activation-descriptor SHA-256
`2e106eb6312326d155f77a8b6521c913c2db4c50cc7ab745447c078a85bc8141`.
Its states are `UNBOUND=0`, `DORMANT=1`, `RESERVING=2`, `PUBLISHED=3`,
`CLAIMED=4`, `RETIRED=5`, `BINDING=6` and `UNBINDING=7`. Startup is
`ACTIVATION/gen=1/UNBOUND`. Binding first full-control-CASes UNBOUND to BINDING
at the same generation, exclusively fills only `domain_handle`,
`owner_generation` and `descriptor_contract_digest`, proves descriptor storage,
result state and flags zero, writes `cancel_word=(generation,0)`, then
release-CASes BINDING to DORMANT. Descriptor storage is filled only by the
DORMANT-to-RESERVING owner. No producer accepts BINDING. Abort and
claim recycle advance generation and return to DORMANT. Actor close first
full-control-CASes DORMANT to UNBINDING at the same generation; that exclusive
owner verifies descriptor storage, result state and queue ownership zero,
clears the three owner fields and descriptor/result/flag bytes. Below Actor's
terminal reserve it writes `(next_generation,0)` to cancel_word and
release-CASes to UNBOUND at that next generation. At generation
`0xffe00000` or above, only a fully closed Actor or consumed Task may unbind;
it writes `(generation,SHUTDOWN)` and release-CASes to RETIRED at the same
generation. A valid terminal drain is bounded to 1,400,000 of the reserved
2,097,152 generations and therefore never reaches wrap. Live work at that
watchdog is fatal without field clearing. No producer accepts UNBINDING. A
failed BINDING/UNBINDING CAS performs no field write.
RETIRED is terminal.
A batch slot stores one immutable 96-byte `ExecJobHeaderV1`; its states are
`FREE=16`, `PREPARED=17`, `PUBLISHED=18`, `RUNNING=19`, `COMPLETING=20`,
`COMPLETED=21`, `CANCEL_REQUESTED=22`, `CANCELED=23` and `RETIRED=24`.
Generation zero is invalid and wrap retires the slot permanently. Batch
lifecycle is `FREE -> PREPARED -> PUBLISHED -> RUNNING -> COMPLETING ->
COMPLETED`; pre-run cancel selects CANCELED, running cancel selects
CANCEL_REQUESTED and still passes through COMPLETING. `COMPLETED|CANCELED`
returns to FREE at the next generation only after result consumption.
`KernelTicketSlotV1.flags` is required-zero in v1. A nonzero value in a
caller-controlled batch is `INVALID_ARGUMENT`; a nonzero value in an internal
activation slot is fatal corruption before state transition.

The public `prepare_batch/submit/join/cancel` family accepts only BATCH slots.
The Actor scheduler accepts only ACTIVATION slots and never calls the public
batch API. A handle of the wrong kind returns `INVALID_ARGUMENT` before state
or descriptor access; an internal physical kind mismatch is fatal. No ticket
can transition between partitions, and no second Actor/Task ticket table is
permitted.

### 8.11 Descriptor-backed deadlines and structured-scope boundary

The Kernel owns no Actor scope registry and never owns scope-list or scope-
counter lifecycle. It does own the association bytes that auxiliary I/O
producers must authenticate without touching Actor memory: one fixed
`KernelScopeOperationBindingV1[33024]` mapping and one singleton bounded
deadline service. This is a partition of authority, not a duplicate scope
owner.

Rows 0..32767 correspond to reactor descriptors and 32768..33023 to blocking
descriptors. Each 64-byte, 64-aligned binding stores atomic control at 0, exact
descriptor handle at 8, operation cookie at 16, complete owner generation at
24, owner-major `ScopeRefV1` at 32 and previous/next full binding handles at
48/56.
Control uses state bits 0..7, required-zero bits 8..15 and a nonzero 48-bit
generation in bits 16..63. States are FREE, BINDING, BOUND,
COMPLETION_READY, CONSUMING, UNBINDING and RETIRED with values 0..6. The handle
is `generation:u48 << 16 | row_plus_one:u16`. The exact mapping size is
2,113,536 bytes. `ScopeRefV1` stores the one-based flattened owner-major row
ordinal only as an address: after checked subtraction of one, owner ordinal is
`ordinal >> 5` and owner-local row is `ordinal & 31`. Each owner has exactly 32
private rows. There is no shared/global scope pool, free list or cross-owner row
reassignment; generation authenticates reuse within the same owner-local row.

The authenticated CPU submitter reserves one retained immediate-scope receipt,
enters BINDING, fills and owner-links the row, then release-publishes BOUND
before nonfailing prepared descriptor submit. Any pre-BOUND failure reverses
link, row and receipt. Auxiliary threads validate and mutate only the Kernel
descriptor and binding, write the result and release-publish COMPLETION_READY.
The CPU owner CASes CONSUMING, authenticates the retained receipt and owner-major
scope reference, publishes the logical result, owner-unlinks, releases counts,
pins and the receipt, then scrubs and publishes FREE at the next generation or
RETIRED. Descriptor reuse before that sequence is forbidden.

The deadline service owns one candidate per 4,097 Actor/Task/coordinator owners
and one private nonblocking `CLOCK_MONOTONIC` timerfd. Before Kernel READY, the
sole reactor creates exactly
`eventfd2(0,EFD_NONBLOCK|EFD_CLOEXEC)` and
`timerfd_create(CLOCK_MONOTONIC,TFD_NONBLOCK|TFD_CLOEXEC)`. Each source owns one
capability and one internal READ registration with no public descriptor handle
and exact `EPOLLIN|EPOLLERR|EPOLLHUP|EPOLLONESHOT`; the internal flags
DEADLINE_CONTROL and DEADLINE_TIMER are mutually exclusive. Its exact
548,864-byte
mapping contains a 4,096-byte header, 4,097 128-byte nodes, a 4,097-entry u32
binary heap in a 4,112-entry, 64-byte-rounded region and 3,904 zero tail bytes.
Heap slots 4,097..4,111 are permanently zero. Equal deadlines order by owner
ordinal; heap height is 13 and one update performs at most 25 comparisons.

Header bytes 0..1127 retain the base layout. Bytes 1128..4095 are exactly:

| Offset | Field |
| ---: | --- |
| 1128 | `control_eventfd_capability_handle:u64` |
| 1136 | `control_eventfd_registration_handle:u64` |
| 1144 | `control_eventfd_raw_fd:i32` |
| 1148 | `control_eventfd_flags:u32 = 0x00080800` |
| 1152 | `backlog_flags:atomic_u32` |
| 1156 | `reserved_zero2:u32` |
| 1160 | `eventfd_wake_sequence:atomic_u64` |
| 1168 | `eventfd_drain_sequence:atomic_u64` |
| 1176 | `ready_drain_control:atomic_u64` |
| 1184 | `reserved_zero3:u8[2912]` |

`0x00080800` is exactly `EFD_NONBLOCK|EFD_CLOEXEC`; `EFD_SEMAPHORE` is
forbidden. Backlog bits are DIRTY_REMAINS=1, DUE_REMAINS=2, READY_REMAINS=4
and SHUTDOWN_DRAIN=8; every other bit is zero. `ready_drain_control` has state
bits 0..7, worker ID bits 8..15 and a nonzero 48-bit generation in bits 16..63.
Its states are IDLE=0, DRAINING=1 and RETIRED=2. One full-word CAS claims it;
the claimant handles at most 64 ready owners and READY_REMAINS forbids parking
while any ready bit survives.

Service state is UNINITIALIZED=0, INITIALIZING=1, READY=2, QUIESCING=3,
QUIESCED=4 or RETIRED=5. QUIESCED is the durable certificate that both internal
registrations and fds are closed and the reactor performs no further service
access. `CLOSED=4` is not an alias or compatibility spelling.
Dirty and ready bitmaps contain 65 words with only bit zero valid in the last
word. One deadline quantum has separate limits of at most 64 dirty applies and
at most 64 due fires. Due work is sampled and fired first for progress
accounting. With 4,097 already-armed equal deadlines and no cancellation, each
productive quantum fires `min(64,due_count)`, so closure takes at most 65
productive fire quanta even under unrelated dirty churn. This is a bounded
progress statement, not a hard-real-time wall-clock claim.

The CPU owner reduces its closed set of at most 33 candidates to one desired
owner deadline. The set is the owner's 32 scope rows plus exactly one active
wait: timed receive, timed Task join, supervisor backoff or supervisor child
stop. An already elapsed candidate is processed locally and is never inserted.
Equal candidates select supervisor child stop first, then scopes by ascending
owner-local index, then the remaining active wait. The heap key is
`(deadline_ns, owner_ordinal)`.

Node offset 120 is immutable `bound_owner_generation:atomic_u64`. It is nonzero
from release-published BOUND through consumed QUIESCE_ACK, zero in ordinary
UNBOUND, and retained as terminal evidence in RETIRED. Only the authenticated
CPU owner publishes a request. It acquire-validates the BOUND node epoch and
this complete owner generation, fills both atomics of the
inactive desired lane, then release-publishes the toggled selector, ARMED bit
and checked nonwrapping request sequence in `desired_control`. It next performs
a release `fetch_or` of its durable dirty bit. Only a zero-to-one result writes
the existing nonblocking Kernel control eventfd. `EAGAIN` is accepted only when
the saturated eventfd is already readable and the durable dirty bit remains
set; any other post-READY write error is fatal. Publication allocates, waits
and spins zero times.

The sole reactor removes no more than 64 selected dirty bits in one quantum.
For each selected word it acquire-loads the word, chooses the remaining lowest
set bits, then performs exactly one bounded
`old=dirty_word.fetch_and(~selected, acq_rel)` and processes only
`old & selected`. It never exchanges a whole word to zero, spins on CAS or
clears an unselected owner. Every load and RMW of word 64 rejects bits 1..63.
For one owner it acquire-reads `node_control` and `desired_control`, reads the
selected atomic payload pair, then acquire-reads both control words again. Any
mismatch re-sets the dirty bit and applies no mixed bytes. The reactor alone
inserts, changes or removes the owner's one heap entry and reverse index,
release-publishes the applied tuple, then rechecks desired control and re-sets
dirty if a newer request won. A selected owner whose reactor/completion state
is FIRED, BUILDING, READY, CLAIMED or CONSUMED before acknowledgement is not
applied; the reactor release-ORs its dirty bit again.

After each bounded deadline quantum and after each control-eventfd read, the
sole reactor acquire-scans all 65 dirty words and compares a fresh monotonic
sample with the heap minimum. If any valid dirty bit remains or the minimum is
due, it may service at most one other already-ready reactor class and then must
run the next deadline quantum; it cannot enter `epoll_wait`. No second eventfd
or self-notification is introduced. Within a quantum it first fires up to 64
entries due at the initial fresh sample, then applies up to 64 dirty owners,
resamples monotonic time and uses any remaining fire budget for newly due or
newly inserted entries.

Once per reactor quantum, after all selected applies and fires, that same
reactor programs the one nonblocking `CLOCK_MONOTONIC` timerfd with
`TFD_TIMER_ABSTIME` to the current heap minimum or disarms it when the heap is
empty. It reads exactly eight bytes on readiness. A zero or short read is
fatal. `EAGAIN` is legal only for stale epoll readiness after this reactor has
already reprogrammed or disarmed the same timerfd; no completion is published
on that path. `timerfd_settime` failure after READY is fatal; no polling,
fallback clock, second timer or second reactor is permitted.

For a due owner, only completion `EMPTY` may full-word-CAS to `BUILDING`. The
reactor removes the heap entry, fills the complete owner generation, applied
request control and observed monotonic time, then release-publishes completion
`READY`, event `FIRED` and the owner ready bit in that order. It stores no
scope, Task, ActorSlot or waiter pointer and reads none of that memory.

A CPU selector executes exactly
`old=ready_word.fetch_and(~owner_bit, acq_rel)`. Only a selector with
`old & owner_bit != 0` is the delivery winner. A zero result performs no event
read, ticket reservation, park increment or wake. The winner acquire-reads the
event bits, node control and complete owner generation and rechecks all three
before notification. FIRED reserves at most the owner's existing one ticket;
a running owner receives only its existing pending latch, while the
coordinator receives one `park_epoch` increment and no ticket. Zero or an
illegal event combination after a winning clear fail-stops with the node
retained. The only delivery words are exact FIRED with completion READY and a
BOUND/QUIESCING node, or exact QUIESCE_ACK with a QUIESCED node; CONSUMED_ACK is
never a delivery event. A later release publication observes the completed clear and
reinstalls the ready bit; the earlier winner cannot erase it.

Only the exact owner full-word-CASes completion `READY` to `CLAIMED`,
revalidates node and owner generations, rescans all current candidates and
performs the source-specific first-cause CAS. It release-publishes `CONSUMED`,
release-ORs `CONSUMED_ACK`, publishes its next minimum through the inactive-lane
protocol, sets dirty and performs the same zero-to-one eventfd wake.

The reactor validates the identical fired, completion and owner generations,
clears exactly the `FIRED|CONSUMED_ACK` pair without clearing
`QUIESCE_ACK`, publishes reactor state OUT and next-generation completion
`EMPTY`, and only then may apply a queued request. A new request never
overwrites or replaces unconsumed FIRED state. `QUIESCE_ACK` is a durable
ownership handoff, not a transient zero observation. The owner closes admission
and release-CASes BOUND to QUIESCING. Its one reserved terminal-sequence disarm
is the only legal publication in QUIESCING; it release-publishes that disarm
and dirty bit after the CAS. A FIRE that won before or during the transition is
preserved.

Only after desired equals applied disarmed, heap index is zero, reactor state
is OUT, completion is EMPTY or terminal RETIRED, FIRED and CONSUMED_ACK are
zero, both owner bitmap bits are zero after acquire recheck, no candidate exists
and no deferred dirty request exists may the reactor release-CAS node QUIESCING
to QUIESCED. It then release-publishes QUIESCE_ACK and the ready bit as its final
writes for that generation and never accesses the node again before a future
BINDING epoch. The returned-old ready-bit winner consumes and clears ACK,
reauthenticates the QUIESCED node and complete owner generation, clears payload,
then CASes QUIESCED(e) to UNBOUND(e+1), or RETIRED(e) on epoch exhaustion. A
dirty publication against QUIESCED is corruption and cannot revive the node.
QUIESCE_ACK never substitutes for fire consumption.

Binding occurs after the slot generation and Memory pair exist but before
execution identity publication. The binder CASes UNBOUND to BINDING, fills the
complete owner generation and zero/disarmed protocol state, then
release-publishes BOUND. Unbind uses the exact QUIESCING-to-QUIESCED ownership
handoff above; no owner clears payload before acquiring QUIESCED.

The 62-bit request sequence is nonzero and nonwrapping. Ordinary arm/rearm may
reach `REQUEST_MAX-1`, but another ordinary request is rejected there and
installs the selected RESOURCE_LIMIT terminal cause. `REQUEST_MAX` is reserved
solely for the final disarm after QUIESCING. Completion generation never wraps:
after a final-generation CONSUMED/ACK handshake the reactor publishes
completion RETIRED instead of next-generation EMPTY. RETIRED is accepted only
by terminal-node proof and is never reused. Node-epoch exhaustion publishes
RETIRED only after QUIESCED. Actor/Task exhaustion retires the corresponding
slot; coordinator request, completion or node exhaustion follows its fixed
fatal path with mappings live. Same-generation reuse and request/completion/
node generation substitution are corruption.

Kernel shutdown closes admission but keeps CPU scheduling live while every
owner disarms and enters QUIESCING. It drains dirty words, heap entries,
completion cells, FIRED, CONSUMED_ACK and QUIESCE_ACK, then proves all 4,097
nodes, both bitmaps and heap count zero. Only the sole reactor may disarm,
unregister and close the timerfd and its capability exactly once before reactor
join, then release-publishes service QUIESCED. The fixed shutdown deadline fails
closed with mappings retained; it never
fabricates ACK, force-unbinds an owner or creates fallback progress authority.

Worst-case quiescent shutdown is bounded by four distinct 65-turn productive
sweeps, not one: (1) publish and deliver all pending FIRED completions, (2)
consume them and apply every CONSUMED_ACK, (3) apply every reserved terminal
disarm, and (4) publish and consume every QUIESCE_ACK. Each sweep covers 4,097
owners with the frozen 64-operation quantum budget, hence
`4 * ceil(4097 / 64) = 260` maximum productive deadline quanta plus bounded CPU
delivery. Phases may overlap and finish earlier, but no proof may collapse or
omit a phase. Calibration must demonstrate completion inside the existing
five-second Kernel shutdown bound; this is bounded work, not a hard-real-time
wall-clock guarantee.

### 8.12 Shared Memory lifecycle authority

Every linked Memory `V2_FULL` provider receives one profile-neutral lifecycle
capsule. The Kernel does not own a second teardown authority. It is the generated
coordinator only when the linker seals profile `KERNEL_COMBINED=2`; profile
`STANDALONE=1` uses the same contract with `kernel_main_handle=0` and no Kernel
mapping, thread or symbol dependency.

The linker alone emits the hidden lifecycle profile and teardown configuration
as immutable RData, plus four hidden NOBITS symbols. The 256-byte authority and
192-byte mutable manifest area share one dedicated 4,096-byte page, RW/NX until
terminal control seal and R--/NX thereafter. The
1,344-byte evidence region occupies a separate 4,096-byte page. The
525,376-byte PlanV5 occupies a page-disjoint 528,384-byte extent. Every tail
byte is exact zero and has no symbol, relocation or legal access. The plan is
sealed R--/NX by the freeze transaction, and the evidence page is sealed R--/NX
after its three records are complete; neither may gain a writable alias or be
reopened. Ordinary input objects cannot define these symbols or request their
relocations. The linker injects relocations only into its generated coordinator
and the runtime-provider object pinned by the runtime-object trust manifest.

`MemrtLifecycleAuthorityV1` is:

| Offset | Field |
| ---: | --- |
| 0 | `control:atomic_u64` |
| 8 | `storage_base:u64 = __tetra_memrt_lifecycle_mutable_v2` |
| 16 | `storage_bytes:u64 = 192` |
| 24 | `profile:u32` |
| 28 | `coordinator_main_tid:u32` |
| 32 | `kernel_main_handle:u64` |
| 40 | `memory_root_generation:u64`, zero before claim, exact 1 after claim |
| 48 | `manifest_digest[32]` |
| 80 | `freeze_set_digest[32]` |
| 112 | `external_plan_digest[32]` |
| 144 | `external_progress_digest[32]` |
| 176 | `external_cursor:u32` |
| 180 | `external_state:u32` |
| 184 | `external_last_errno:u32` |
| 188 | `external_unmap_count:u32` |
| 192 | `evidence_sequence:atomic_u64` |
| 200 | `pre_retry_count:u32` |
| 204 | `pre_retry_max:u32 = 64` |
| 208 | `pre_deadline_ns:u64` |
| 216 | `post_retry_count:u32` |
| 220 | `post_retry_max:u32 = 64` |
| 224 | `post_deadline_ns:u64` |
| 232 | `last_clock_ns:u64` |
| 240 | `last_status:u32` |
| 244 | `reserved_zero[12]` |

Control stores state in bits 0..7, writer in bits 8..9, requires bits 10..15
zero and stores the exact process-lifetime generation `1` in bits 16..63 after
the only claim. Writers are `NONE=0`, `COORDINATOR=1`, `MEMRT=2` and
`EVIDENCE=3`; no state names a Kernel writer. Legal tuples are:

```text
UNCLAIMED0/NONE/0
CLAIMING1/COORDINATOR/1
MEMRT_INITIALIZING2/MEMRT/1
ACTIVE3/NONE/1
QUIESCING4/COORDINATOR/1
FREEZING5/COORDINATOR/1
FROZEN6/COORDINATOR/1
MEMRT_TEARDOWN7/MEMRT/1
ROOT_COMMIT8/MEMRT/1
ROOT_GONE9/COORDINATOR/1
EXTERNAL_TEARDOWN10/COORDINATOR/1
EVIDENCE11/EVIDENCE/1
SEALED12/NONE/1
INIT_ABORTED13/NONE/1
```

Every other tuple, generation change or writer substitution is fatal before
pointer access. `INIT_ABORTED` is terminal and is published only after memrt has
reversed every unpublished Memory resource and the combined coordinator has
revoked the unpublished Kernel row. The authority retains its original profile,
main TID and numeric Kernel handle as evidence; the referenced row is REVOKED.
The reserved root generation remains 1 even if no root mapping was published;
all four authority digests, progress scalars, retry/deadline fields, mutable
storage, evidence and plan are zero. `last_status` retains the original non-OK
result and `last_errno` is
positive only for `OS_ERROR`. No public API or helper thread is admitted before
that release publication.

Every one of the twelve Memory v2 entries acquire-loads this authority before
FS, TLS, root, handle, token or caller-output access. Standalone init admits
UNCLAIMED; combined init privately admits exact CLAIMING/COORDINATOR/1 with the
authenticated bootstrap receipt and itself CASes to MEMRT_INITIALIZING/MEMRT/1.
Other entries return `NOT_INITIALIZED` from UNCLAIMED. Any public or mismatched
observation of CLAIMING or MEMRT_INITIALIZING is corruption because no caller
has yet been published. ACTIVE admits the ten ordinary entries. QUIESCING
through SEALED and INIT_ABORTED make those entries return `SHUT_DOWN` with
contract outputs zero and no root access. Kernel lifecycle and WorkerBindings
may already be QUIESCING while the distinct Memrt authority remains exact
`ACTIVE/NONE/1`. Only the generated wrapper with the exact main identity may use
that interval: it joins every producer, detaches every worker, calls final trim
exactly once and proves the closed zero-state before changing Memrt authority.
It then drives the Memory-only plan and external freeze and invokes the Memory
shutdown symbol exactly once at `FROZEN/COORDINATOR/1`. That invocation retains
`MEMRT_TEARDOWN/MEMRT/1` and its active stack through every bounded internal
pre-root batch; it never returns `BUSY`. A post-root retry authenticates only
profile, authority, freeze set, plan and progress. SEALED or INIT_ABORTED
returns `SHUT_DOWN`; a corrupt tuple is fatal and never treated as retryable.

For `KERNEL_COMBINED`, the coordinator first reserves physical ID 1 and the
unpublished `MAIN_CPU` handle, `WorkerBindingV1` and `WorkerLocalV1`. While
CLAIMING, mutable bytes 0..127 contain the exact bootstrap identity, bytes
128..159 contain its SHA-256 and bytes 160..191 are zero. MEMRT acquire-validates
the main TID, profile, handle resolution, pointer extents, reciprocal records,
RESERVED state and provider digests without mutating the binding, then claims
the MEMRT writer tuple. It copies only the bootstrap digest into the Memory root
and zeroes all 192 transient bytes before ACTIVE. On failure it reverses Memory
state and full-control-CASes back to CLAIMING/COORDINATOR/1 before returning to
the coordinator for Kernel revocation and terminal publication. `STANDALONE`
requires those 192 bytes zero throughout init.

The stable interpretation begins at FREEZING. Mutable bytes 0..159 hold
`MemoryTeardownManifestV5`, and bytes 160..191 hold its digest. The separate
PlanV5 has one 64-byte header and 4,104 full 128-byte identity rows, for exact
logical size 525,376 and page extent 528,384 bytes. Its live count is retained
Island count plus two plus the popcount of six optional arenas, in range
2..4,104. Retained Island is source kind 1/stage 0. Eager allocator kind
2/stage 1 and root kind 9/stage 8 occur exactly once. Optional kinds
3..8/stages 2..7 occur once iff their authenticated root pointer proves a
mapping; generation/counters validate consistency but never choose membership.
Absence requires compatible zero or never-issued metadata and
completes the stage without a cursor or unmap increment. A present mapping is
included even with zero live counters. Static extent authority is
`MemrtTeardownConfigurationV3` plus the frozen layout digest, not a new mutable
root mirror. Kinds outside 1..9, `kind != stage + 1`, cached span/direct rows,
duplicates and omissions are fatal. Unused rows are exact zero, and SHA-256
covers all 525,376 bytes. Evidence bytes 0..127 hold the fixed plan receipt,
128..959 the freeze set, and 960..1,343 the external plan. The first manifest
generation is 1 and every reseal checked-increments it without wrap.

Stage-0 rows form a bijection with all and only RETAINED Island owner rows.
Each retention sequence is unique and nonzero, and ordinal is the owner row,
not a retention rank. At freeze, reserved and retained mapping counts both
equal the stage-0 count; reserved and retained virtual bytes both equal the
checked sum of stage-0 lengths. After each successful retained `munmap`, before
manifest/root-mirror reseal, memrt checked-decrements both mapping counts by one
and both byte counters by that length. Remaining counters equal the unconsumed
stage-0 suffix count/sum and are all zero before stage 1. Owner rows remain
immutable RETAINED; completion is recorded only in Plan/Manifest progress.

Optional pointer rules are exact. Remote absence requires mutable counts zero
while its byte constant remains 17,825,792; a present row stores root generation.
Worker absence requires generation and worker count zero, while presence needs
nonzero generation and permits count zero. Domain absence requires generation
and nonprocess count zero while bytes stays 8,392,704; presence needs nonzero
generation. Page-map absence requires node count zero; presence requires
1..16,384. Direct absence requires issued and epoch zero, but both may be zero
when its pointer exists. Span absence requires issued zero, which may also be
zero when present. Freeze writes one row per present pointer. During retry a
pending pointer equals row base; a completed Plan row remains immutable while
its root pointer is zero. Membership is never rederived after prefix progress.

For stage `s`, let `N_s` count Plan rows in that stage and `B_s` be the checked
sum of prior counts. Stable nonterminal state has exactly low `s` bitmap bits,
stage-local cursor `0..N_s-1`, global unmap count `B_s + cursor`, and exactly
that Plan prefix complete. A boundary has NONE/errno zero. The pre-syscall
reseal selects RETAINED for stage 0, ARENA for 1..7 or ROOT for 8 and targets
`Plan[unmap_count]`; errno is zero first-attempt and positive on retry. Success
increments count/cursor and clears kind/errno. The last row sets the bit and
advances with cursor zero/NONE in the same reseal; an empty stage does so with
no syscall/count. Terminal state is stage 8, bitmap `0x1ff`, cursor zero/NONE,
unmap count equal entry count and errno zero. Every other tuple is fatal.

Before FREEZING, final trim has succeeded and the coordinator has proved the
exact process pair, all closed nonprocess rows and authorities, all six root
counters, every revoked route and empty lane/cache, plus typed-directory
`ACTIVE(g, operation_count=0)`. It release-CASes Memrt authority from exact
`ACTIVE/NONE/1` to `QUIESCING/COORDINATOR/1` and calls the hidden no-argument
`__tetra_memrt_freeze_teardown_plan_v5` exactly once. The transaction
revalidates the final-trim predicate, CASes the directory to
`QUIESCING(g, operation_count=0)`, CASes the Memory root `ACTIVE -> QUIESCING`,
revalidates again, samples one checked 30-second absolute deadline into both
deadline fields, initializes every retry/progress/digest/sequence field, and
release-CASes to `FREEZING/COORDINATOR/1`. The deadline is never resampled or
extended.

The transaction builds ManifestV5 and the immutable, full-capacity Memory-only
PlanV5, hashes it, seals the exact plan extent R--/NX, rehashes it and writes a
fixed 128-byte receipt before returning `OK/0`. Any wrong symbol, VMA, state,
cached row, partial write, duplicate call or seal failure exits 70 without
rollback or retry. The coordinator recomputes that receipt and then obtains
exact class terminal proofs and
applies `mprotect(PROT_READ)` to each complete, dedicated, page-disjoint
external-owner mapping in fixed rank order. Any error, partial/overlapping
extent, writable alias or later protection change is fatal; the coordinator
never retries or reopens a mapping. The 832-byte freeze set
contains a 192-byte header and five fixed raw 128-byte receipt slots ordered
Surface, Actor/Task, Runtime, Island and Request. Absent slots are exact zero.
Each receipt's terminal-proof digest hashes an exact 192-byte
`MemrtExternalOwnerTerminalProofV1`. It binds the frozen mapping-content hash,
the domain-separated ordered child-receipt Merkle root, semantic contract,
mapping identity and scanner counts. The record and ordered child receipts are
serialized to evidence before the mapping is unmapped; a predicate-only or
implementation-defined proof preimage is forbidden.

The semantic digest is respectively Surface kind 23, Actor integrated kind 32,
the final capability-union digest for Runtime, Island kind 27, and the final
capability-union digest for Request. Surface children use fixed Host/GPU/
ExecDomain/transfer order; Actor uses its six fixed component classes; Runtime
uses present handles 1..5 in numeric order; Island uses retention sequence then
owner ordinal;
Request has no child receipt. Digest-derived child ordering is forbidden.

After freeze, MEMRT alone consumes the Memory plan through root `munmap` in one
invocation. Immediately after its first successful nonroot unmap it release-
CASes root state from `QUIESCING` to `TEARDOWN_RETRY`; every later success
requires and retains that state. It reseals the manifest after every batch and
failure and revalidates the deadline and failure budget.

After successful root `munmap`, MEMRT never accesses Memory again. From
registers it changes exactly `__tetra_memrt_lifecycle_mutable_v2[0..159]` to
terminal ManifestV5 with stage bit 8, hashes those exact bytes, writes the
digest to mutable bytes 160..191 and then authority manifest-digest bytes
48..79, and changes no other static payload. It release full-control-CASes
`MEMRT_TEARDOWN/MEMRT/1 -> ROOT_COMMIT/MEMRT/1 ->
ROOT_GONE/COORDINATOR/1`; either mismatch is fatal, and it returns from
registers only.

Before any progress read or syscall, including a zero-entry plan, the same
coordinator release full-control-CASes to
`EXTERNAL_TEARDOWN/COORDINATOR/1`. It uses only immutable freeze set, external
plan and authenticated progress, never asks memrt to unmap another subsystem,
and unmaps Actor/Task before Runtime. At COMPLETE with stable even exact counts,
the same main release full-control-CASes to `EVIDENCE/EVIDENCE/1`, persists and
verifies two identical snapshots, then release full-control-CASes to
`SEALED/NONE/1`. Without returning, calling back, publishing completion or
clearing identity, it protects the whole 4,096-byte authority/mutable page
R--/NX and rehashes control 4,096, evidence 4,096 and plan-extent 528,384 bytes.
All must equal expected terminal values, including both zero tails. For an
evidence-required launch it emits the exact 160-byte control-seal receipt into
the launch-bound restricted memfd, seals and rereads it. An ordinary or
standalone DISABLED sink performs no write and makes no promotion claim.
Control sealing is unconditional and independent of evidence I/O. Only then
may a DISABLED launch clear Kernel identity outside the control page. A
REQUIRED launch retains `r15`, WorkerLocal, WorkerBinding, main handle, receipt
descriptor and launch identity through authenticated continuation and the
first post-CONT revalidation. EVIDENCE is a role switch, never a second thread;
no state may be skipped and the sealed page is never reopened. Later provider
entries read lifecycle without writing and return `SHUT_DOWN`.

#### 8.12M Post-trace bootstrap capability transaction

The receipt layout and sink protocol are exact in the canonical block.
REQUIRED does not create or transfer the receipt sink, proc directory, direct
socketpair or result writers at process startup. Candidate and worker keep only
their distinct authenticated fd3 bootstrap channels after both 512-byte trace
receipts validate. The candidate executes the workload without any proc,
receipt or result authority.

The seccomp lineage is exactly the 32-object v2 authority. Candidate installs
`C5_R2_CONTROL_CANDIDATE_V1`, worker installs
`C6_W2_CONTROL_WORKER_V1`, and controller installs
`C7_R2_CONTROL_CONTROLLER_V1`. Their eight, nine and ten message tuples have
disjoint source and post-RIP IDs. The worker has exactly 22 manifested fd201
`pread64` tuples. C5 W2, C6 R2 and C7 W2 are KILL-only unused leaves; a Broker
`R_SENDMSG`/`R_RECVMSG` row or a combined terminal profile is forbidden.

After `SEALED/NONE/1`, exact page rehash and before receipt emission, candidate
sends one 512-byte `CaptureReadyV1` on its fd3 with no rights and exactly one
kernel-validated candidate credential. The record is magic `T4CSRDY1`, ABI 1,
bytes 512, flags `0x1f`, task count 1 and ready sequence 1 at 0..31; attempt,
execution, candidate, controller, candidate-trace, capture-contract, control-
page, evidence-page, plan-extent, terminal-state and receipt-sink-policy
digests at 32..383; root/lifecycle generations, terminal evidence sequence,
the already frozen memrt terminal deadline, three page bases and exact extents
4,096/4,096/528,384 at 384..463; capture-ready callsite digest at 464; and 16
zero bytes at 496. Flags mean SEALED, REHASHED, TERMINAL_DEADLINE_FROZEN,
SINGLE_TASK and NO_RIGHTS. Its digest is SHA-256 over ASCII
`tetra.control-seal.capture-ready.v1\0` plus all 512 bytes.

The controller accepts Ready only after exact candidate credentials,
pidfd/start identity, current immutable trace state, page/contract policy and
an unexpired byte-equal terminal deadline revalidate. It then creates the fresh
sink, distinct reader, bound procdir, direct socketpair and result memfds,
binds candidate ELF and contract/link evidence, and freezes one exact
2,048-byte `ControlSealBootstrapCapabilityEnvelopeV1`. It
sends identical bytes in two `SOCK_SEQPACKET` PREPARE messages. Candidate gets
exactly sink O_RDWR to fd 198, bound procdir O_PATH to fd 197 and the send end
of a fresh proc-transfer seqpacket pair to fd 196. Worker gets exactly sink
distinct O_RDONLY to fd 192, candidate ELF to 193, contract/link evidence to
194, snapshot-container result writer to 197, snapshot-receipt result writer
to 198 and the receive end of that pair to fd 199. Each message has one
`SCM_RIGHTS`, one contiguous subset, no placeholder, surplus cmsg or truncation.

The controller creates that per-attempt `AF_UNIX|SOCK_SEQPACKET|SOCK_CLOEXEC`
pair only after both trace receipts. Before freezing the envelope it sets
`SO_PASSCRED=1` on both endpoints, rereads `getsockopt==1`, and binds both
socket-cookie/endpoint identities. Candidate and worker recheck `SO_TYPE`,
`SO_PASSCRED` and endpoint identity after PREPARE adoption and again after
COMMIT. Neither child may call `setsockopt`. `SO_PEERCRED` is recorded only as
controller-creation provenance and is forbidden as message-origin evidence.

The little-endian envelope header is 512 bytes: magic `T4CSBSP1` at 0; ABI 1,
record bytes 2,048, header bytes 512, row bytes 128, row count 9 and flags
`0x1f` at offsets 8..31; candidate/worker rights counts 3/6 and first ordinals
0/3 at 32..47; attempt, execution, candidate trace, worker trace, ordered trace
pair, candidate identity, worker identity, controller identity, capture
contract, descriptor-table, source-tree and full 32-byte HEAD-commit digests at
48..431; the terminal memrt deadline u64, controller PID/TID and packet
sequences candidate=0/worker=1 at 432..455; CaptureReady digest at 456..487;
and 24 zero bytes at 488..511. Rows occupy 512..1663 and bytes 1664..2047 are
zero. The envelope deadline byte-equals Ready and is distinct from the later
30-second capture deadline created only after WSTOPPED.

Every 128-byte row is ordinal/recipient/target/role/access/raw `F_GETFL`/raw
`F_GETFD`/initial seals/terminal seals/st_mode/st_uid/st_nlink at 0..47,
st_dev/st_ino/initial size/minimum terminal size/maximum terminal size at
48..87, object-identity SHA-256 at 88..119, policy flags at 120 and st_gid at
124. `UINT32_MAX`/`UINT64_MAX` are the only not-applicable sentinels. Exact
rows are:

| Ordinal | Recipient:fd | Role/access | Sizes; seals | Policy |
| ---: | --- | --- | --- | ---: |
| 0 | candidate:198 | receipt sink/RW private writer | 0→160; 0→15 | `0x11d` |
| 1 | candidate:197 | bound procdir/O_PATH | N/A; N/A | `0x010` |
| 2 | candidate:196 | transfer send endpoint/PASSCRED | N/A; N/A | `0x0f0` |
| 3 | worker:192 | distinct receipt reader/RO | 0→160; 0→15 | `0x01f` |
| 4 | worker:193 | immutable candidate ELF/RO | exact→same; N/A | `0x014` |
| 5 | worker:194 | contract/link evidence/RO | exact→same; N/A | `0x014` |
| 6 | worker:197 | snapshot result/RW exclusive | 0→3,178,496; 0→15 | `0x11c` |
| 7 | worker:198 | snapshot receipt/RW exclusive | 0→1..65,536; 0→15 | `0x11c` |
| 8 | worker:199 | transfer receive endpoint/PASSCRED | N/A; N/A | `0x0f0` |

Policy bits are SAME_RAW_OBJECT=0, DISTINCT_OFD=1,
CONTENT_DIGEST_REQUIRED=2, CONTROLLER_RO_MONITOR_RETAINED=3,
CLOSE_BEFORE_EXIT=4, SEQPACKET_ENDPOINT=5, PASSCRED_REQUIRED=6,
EXACT_OPPOSITE_ENDPOINT_BINDING=7 and EXCLUSIVE_WRITER=8; upper bits are zero.
Seal value 15 is exactly `F_SEAL_SEAL|F_SEAL_SHRINK|F_SEAL_GROW|F_SEAL_WRITE`.
N/A applies only to sizes/seals; every row still binds raw flags and the exact
stat/socket identity.

Each endpoint stages at fd 256 or above, validates the complete subset,
requires every target initially `EBADF`, adopts with
`dup3(...,O_CLOEXEC)` and returns one exact 128-byte PREPARE ACK. Only after
both ACKs verify does the controller send the same exact 128-byte COMMIT to
both endpoints. Use before COMMIT is fatal. Candidate then moves fd 198 to
private fd 199 with `O_CLOEXEC`, proves same object/OFD and closes 198. It
retains fd 197 only until the later seven-proc-fd adoption ACK. Worker retains
no result authority after sealed readback. Controller closes O_RDWR source
descriptions and both transfer-channel source endpoints after ACK and keeps
only declared read-only monitors.

Candidate fd199 is a separately reserved private-sink destination: it must be
`EBADF` before PREPARE, that proof is bound into the candidate adopted-subset
digest, and it is rechecked immediately before `dup3(198,199,O_CLOEXEC)`.
`dup3` is never permitted to close a pre-existing target. Candidate proc-source
closure later covers fd196, fd197 and the seven opened proc descriptions; it
does not falsely claim private receipt fd199 closed before authenticated CONT.

PREPARE ACK is magic `T4CSACK1`, ABI/bytes 1/128, endpoint role, PREPARED
status, rights count 3 or 6, first ordinal 0 or 3, attempt digest, envelope
digest and adopted-subset digest at offsets 0, 8, 12, 16, 20, 24, 28, 32,
64 and 96. Its digest domain is
`tetra.control-seal.bootstrap-prepare-ack.v1\0`. The ordered pair is candidate
ACK then worker ACK. COMMIT is magic `T4CSCMT1`, ABI/bytes 1/128, COMMIT
status, endpoint mask 3, counts 3/6, attempt digest, envelope digest and ACK-
pair digest at offsets 0, 8, 12, 16, 20, 24, 28, 32, 64 and 96. Controller
closes both original socket endpoints after the PREPARE ACKs; the adopted child
endpoints are then the only direct channel. A one-sided COMMIT cannot be
recovered: it tears down the whole attempt.

Worker fd3 remains its distinct authenticated controller↔worker exec-bootstrap
`AF_UNIX|SOCK_SEQPACKET` channel; candidate has a different controller fd3 and
neither is the fd196↔199 proc-transfer pair. After both bootstrap COMMITs, the
credentialled proc-adoption ACK, candidate receipt seal/self-stop and exact
pidfd WSTOPPED proof, controller sends exactly one 512-byte little-endian
`CaptureWorkerStartV3` on worker fd3. It carries no right or other ancillary
authority. Worker performs one `recvmsg` with PASSCRED, requires exact
controller `SCM_CREDENTIALS`, rejects PEEK/TRUNC/CTRUNC/duplicate sequence,
validates all bytes, and closes fd3 before its first proc read; no activation
ACK exists.

`CaptureWorkerStartV3` is: magic `T4CSACT3`, ABI 3, bytes 512, flags `0x0f`,
proc-fd count 7, pass count 2 and reads/pass 11 at 0..31; attempt, execution
generation, candidate, worker, controller, trace-pair, envelope, COMMIT,
proc-binding, proc-transfer, adoption-ACK, stop-observation and capture-contract
digests at successive 32-byte offsets 32..447; capture deadline u64 at 448;
activation sequence u64 exactly 1 at 456; snapshot-container-binding digest at
464; and 16 zero bytes at 496. Flags mean WSTOPPED_PROVED,
BOOTSTRAP_COMMITTED, PROC_ADOPTION_ACKED and NO_RIGHTS, with all other bits
zero. Its digest is SHA-256 over ASCII
`tetra.control-seal.capture-worker-start.v3\0` followed by all 512 bytes.
Activation before WSTOPPED/proc ACK, through fd196/fd199, with any right, from
wrong credentials, as a second packet or with fd3 still open at first pread is
terminal.

Any partial PREPARE, one-sided ACK, early use, target collision, extra
ancillary data, `MSG_CTRUNC`, COMMIT failure or identity drift closes endpoint
targets and staging fds in reverse ordinal, closes controller sources in
reverse global ordinal, pidfd-kills, joins and reaps both children, and emits
no L2/Y2/V3. Exactly one lifecycle-FD credit owns candidate fd 199 outside
ordinary `FdCapabilityRegistryV1` teardown. DISABLED has no transaction or
promotion claim.

#### 8.12H Rejected historical cross-process capture profile

Status: `REJECTED_HISTORICAL_NONAUTHORITY`.

Everything from this heading through the historical calibrated-prerequisite
paragraph is preserved only to explain the incompatible P64 evidence lineage.
It is forbidden as an implementation, validator, schema or release input.
`ADR-CONTROL-SEAL-EVIDENCE-V1` and subsection 8.12N supersede it completely.

The controller locks the exact creator OS thread before it creates either
evidence child and retains that thread through both joins and reaps. While
locked, it creates the raw sink and all worker inputs/results first, then
prelaunches exactly one capture-worker process, then the candidate. The worker
and candidate executables are bound mode-`0555`, non-setid, no-file-capability
objects entered only through `execveat(AT_EMPTY_PATH)`. Their post-fork/pre-exec
stubs immediately set `PR_SET_PDEATHSIG(SIGKILL)` and check controller
PID/start/creator TID. Their first post-exec action requires
`PR_GET_PDEATHSIG==SIGKILL` and repeats that check before READY or sandbox work.
No later credential, file-capability or effective/filesystem UID/GID transition
is legal. Creator-thread exit while its process lives is fatal.

The capture worker has this exact process-private descriptor table after exec;
it sets `FD_CLOEXEC` on every entry, validates separate F_GETFD/F_GETFL/fstat
bindings and closes every other descriptor:

| fd | Exact object and access |
| ---: | --- |
| 192 | raw receipt memfd, distinct O_RDONLY description |
| 193 | exact candidate ELF, O_RDONLY, underlying mode `0555` |
| 194 | capture contract plus link evidence, O_RDONLY, mode `0400` |
| 195 | authenticated procfs root, O_PATH plus O_DIRECTORY |
| 196 | activation pipe read end; pre-exec `dup3(...,196,0)` |
| 197 | mode-`0600` snapshot-container sealable memfd, O_RDWR |
| 198 | mode-`0600` snapshot-receipt sealable memfd, O_RDWR |

The controller retains the activation writer and distinct O_RDONLY descriptions
of fds 192, 197 and 198. It closes O_RDWR result creators after worker fork but
retains raw-sink O_RDWR until candidate fd 198 is installed. Worker startup,
PDEATH/fd validation, `no_new_privs` and exact seccomp READY precede candidate
fork. Only after authenticated candidate WSTOPPED does the controller activate
the worker with one exact 256-byte `CaptureWorkerStartV1` followed by pipe EOF.
The little-endian activation record is exact:

| Offset | Bytes | Field |
| ---: | ---: | --- |
| 0 | 4 | `abi=1` |
| 4 | 4 | `bytes=256` |
| 8 | 32 | `attempt_binding_sha256` |
| 40 | 32 | `execution_generation_id` |
| 72 | 4 | authenticated candidate TGID |
| 76 | 4 | controller TGID |
| 80 | 8 | candidate starttime |
| 88 | 32 | candidate pidfd-identity SHA-256 |
| 120 | 32 | stop-observation SHA-256 |
| 152 | 32 | candidate-executable SHA-256 |
| 184 | 32 | capture-worker-identity SHA-256 |
| 216 | 8 | absolute capture deadline ns |
| 224 | 4 | controller real UID |
| 228 | 4 | equal worker real UID |
| 232 | 24 | zero |

Before READY the candidate proves the bound worker is already under
`no_new_privs` and the exact capture seccomp profile, requires
`PR_GET_DUMPABLE==1` and unchanged real/effective/saved/filesystem credentials,
then calls `PR_SET_PTRACER` with that exact worker PID. `PR_SET_PTRACER_ANY`,
Yama relaxation and `CAP_SYS_PTRACE` are forbidden. The worker receives no
pidfd or signal authority. Its sandbox denies network, exec, fork/clone,
`ptrace`, `/proc/<pid>/mem`, `process_vm_writev`, and every signal-send syscall;
among cross-process memory operations only bounded `process_vm_readv` is legal.

After control seal, main re-fstats identity, pwrite-exactly 160 bytes at offset
zero, requires size 160, adds exact WRITE/GROW/SHRINK/SEAL, checks exact seals,
re-fstats identity/size, then exact-preads and compares bytes/hash. Write and
read each retry only EINTR at most eight times and recheck the one absolute
deadline and clock monotonicity. Partial/zero I/O, expiry, identity drift,
writable mmap/EBUSY, seal drift or mismatch is fatal. The same `r15`, binding,
main handle and fd 199 remain through the controller checkpoint. Every catchable
asynchronous signal, including SIGCONT, is blocked; ordinary asynchronous
signals remain signalfd-routed and no user handler runs in the terminal window.
No path lookup, allocation, callback or provider call is allowed. The controller
O_RDONLY description is consumed by the capture transaction, which binds the
sealed memfd-object digest; raw receipt bytes alone are nonpromotable.

The child next proves task count one, proves no SIGCONT is already pending and
issues raw self-`tgkill(SIGSTOP)` before the memrt deadline. The controller
requires `waitid(P_PIDFD,...,WSTOPPED|WNOWAIT)` to non-consumingly report this
candidate, `CLD_STOPPED`, signal 19 and the same attempt/pidfd/start identity,
then starts one distinct absolute 30-second `CLOCK_MONOTONIC` deadline and
timerfd. The
controller exclusively owns the timerfd, both pidfds, SIGCONT and SIGKILL. It
passes the stopped identity and bounded read-only inputs to the already
sandboxed worker; it does not fork a post-stop sibling.

The worker independently derives control, evidence and plan addresses from the
bound current ELF/PT_LOAD layout and two complete current maps snapshots, using
receipt base only as a cross-check. The snapshots must be byte-identical and
show exact private R--/NX, page-disjoint extents. With one fixed 65,536-byte
scratch buffer it performs two byte-identical extent passes. Each pass is
exactly eleven successful `process_vm_readv` syscalls in this order: control
4,096; evidence 4,096; eight Plan chunks of 65,536; final Plan chunk 4,096.
Each pass is 536,576 bytes; a passing capture is exactly 22 actual syscalls and
1,073,152 bytes. EINTR, short/no-progress read, fault or drift fails the attempt;
there is no retry that could make the passing syscall count ambiguous. Both
complete three-extent byte sets, both maps snapshots and parsed logical PlanV5
are retained in bounded result memfds.

For each maps snapshot the sandbox permits exactly one
`openat2(195,"<decimal-target-pid>/maps",...)` with
`O_RDONLY|O_CLOEXEC`, mode zero and
`RESOLVE_BENEATH|RESOLVE_NO_MAGICLINKS|RESOLVE_NO_SYMLINKS`. Each complete map
is bounded to 1,048,576 bytes and closed after read. A third open, `self`,
inherited maps fd, other dirfd/path/flags, path escape or `/proc/<pid>/mem` is
fatal.

The worker hashes and compares both physical passes against the receipt, then
independently validates logical PlanV5, header, freeze receipt, authority,
unused rows and zero tail. Physical-alias absence additionally consumes
same-commit RTM, closed mmap/mprotect/pkey/mremap, `/proc/mem`,
`process_vm_writev` and ptrace callsites, seccomp, task-count-one and process
closure; receipt/maps alone do not prove NO_WRITABLE_ALIAS. Worker fd 197 is the
exact 3,178,496-byte `ControlSealSnapshotContainerV1` below. The worker alone
fills, reads back and seals fds 197 and 198, whose RFC 8785
`ControlSealSnapshotReceiptV1` is 1..65,536 bytes, status `snapshotted` and
promotion false. It exits zero only after both four-seal readbacks. The
controller joins it and independently replays both O_RDONLY objects; it never
authors or mutates the snapshot receipt. Final `ControlSealCaptureReceiptV1` is
controller-authored only after clean candidate exit and consumes that snapshot;
timestamps are monotonic nondecreasing and causal order, not strict inequality,
is normative.

Snapshot-container header 0..4,095 contains magic `T4CSSNP1` at 0, ABI u32 1
at 8, header bytes u32 4,096 at 12, container bytes u64 3,178,496 at 16, object
count u32 9 at 24 and index-row bytes u32 64 at 28. Raw 32-byte attempt,
execution, activation-record, capture-contract and candidate-ELF digests begin
at 32, 64, 96, 128 and 160. Bytes 192..255 are zero; nine rows occupy 256..831;
832..4095 is zero. A row is kind u32, zero flags u32, offset u64, slot bytes
u64, logical bytes u64 and content SHA-256[32]. Slots are exact:

| Kind | Object | Offset | Slot bytes | Logical bytes |
| ---: | --- | ---: | ---: | ---: |
| 1 | MAPS1 | 4,096 | 1,048,576 | 1..1,048,576 |
| 2 | MAPS2 | 1,052,672 | 1,048,576 | 1..1,048,576 |
| 3 | RAW_RECEIPT | 2,101,248 | 4,096 | 160 |
| 4 | CONTROL1 | 2,105,344 | 4,096 | 4,096 |
| 5 | EVIDENCE1 | 2,109,440 | 4,096 | 4,096 |
| 6 | PLAN1 | 2,113,536 | 528,384 | 528,384 |
| 7 | CONTROL2 | 2,641,920 | 4,096 | 4,096 |
| 8 | EVIDENCE2 | 2,646,016 | 4,096 | 4,096 |
| 9 | PLAN2 | 2,650,112 | 528,384 | 528,384 |

Every unused slot byte is zero. The full-container digest covers all 3,178,496
bytes. The worker prezeros, fills, full-preads and adds exactly
WRITE|GROW|SHRINK|SEAL to both result memfds. The closed snapshot schema and
exact key order are normative in `runtime_object_trust_manifest_v1.md` and
`release_evidence_v1.md`; S contains no worker-exit, timer, CONT or candidate-
exit fact. Those later observations belong only to final X.

Only after snapshot replay does the controller require timerfd expiration zero,
repeat `waitid(P_PIDFD,...,WSTOPPED|WNOHANG|WNOWAIT)`, prove proc State `T` and
no CONT/EXIT event, then consume that exact stop with
`waitid(P_PIDFD,...,WSTOPPED|WNOHANG)`. It next calls
`pidfd_send_signal(candidate_pidfd,SIGCONT,NULL,0)` and observes exact
`WCONTINUED`. Immediately after `tgkill` returns, before any close,
identity change or publication, the candidate performs zero-timeout raw
`rt_sigtimedwait` for blocked SIGCONT. It requires `SI_USER`, exact bound
controller PID and real UID, unchanged controller start/creator identity,
attempt, parent, sink, SEALED state and receipt seals. The first pending
standard-signal siginfo is authoritative: premature or external SIGCONT,
coalescing, missing WCONTINUED, non-NULL controller siginfo or any mismatch is
fatal and nonpromotable. After success it clears exact `PR_SET_PTRACER` to zero,
sets dumpable zero, closes fd 199 once, revokes Kernel identity and exits cleanly
without testing the old memrt deadline.

The capture deadline is never reset, extended or confused with the memrt
deadline. Controller/creator-thread death kills both children by PDEATHSIG.
Timeout, capability, identity, map, read, hash, worker, continuation or exit
failure causes controller pidfd SIGKILL where needed, then join and reap of both
children, with no promotion. Yama mode 1 and `process_vm_readv` are calibrated
prerequisites. Controller-only stop, post-stop worker creation, Yama 0,
`CAP_SYS_PTRACE`, futex/eventfd, ptrace and core-dump substitutes are forbidden.

#### 8.12N Normative trace-receipted delegated-procfs capture

The controller locks its creator OS thread and prelaunches exactly one worker
and one candidate from immutable executable closures. Each child initially
owns only its image closure and bootstrap channel. Each sends the generic
64-byte `TetraTraceHelloV1`, blocks, and receives its independent external
two-sample 512-byte trace receipt before any procfs or result authority crosses.
The receipts prove kernel-owned dumpable zero. Neither child calls a
dumpability-changing operation.

Both receipts authorize only the future terminal transaction. The candidate
runs with no proc, receipt or result capability until it seals and rehashes the
three terminal extents and sends the 8.12M `CaptureReadyV1`. Controller
authenticates Ready, candidate pidfd/TGID/starttime/image/attempt and the frozen
memrt deadline. Only then it opens the decimal TGID directory relative to its
pinned procfs root using `openat2` with
`O_PATH|O_DIRECTORY|O_CLOEXEC` and
`RESOLVE_BENEATH|RESOLVE_NO_MAGICLINKS|RESOLVE_NO_SYMLINKS`, verifies procfs
magic `0x9fa0`, mount ID and directory identity, and binds it as envelope row
one. The 8.12M PREPARE/ACK/COMMIT transaction transfers that directory together
with the candidate receipt sink and all worker result authorities. Candidate
use begins only after COMMIT; controller closes every transferred writer/source
as specified by the envelope.

Immediately after COMMIT candidate moves the sink to private fd199, writes the
already-constructed 160-byte receipt, adds all four seals, full-preads and
rehashes it before opening any proc view. It then authenticates envelope fd197
as `CandidateProcBindingV1` and alone opens, relative to that bound directory,
`mem` once,
`maps` twice, `stat` once and `status` twice. Every description is read-only,
close-on-exec, at offset zero and independently identity-checked. The kernel
marks only the target-self-opened `mem` file description with
`FMODE_TETRA_TRACE_SELF_MEM` bit 30. The candidate sends one exact 512-byte
`CaptureFdTransferV1` and exactly seven `SCM_RIGHTS` descriptions in this order:

```text
proc-directory, mem, maps-A, maps-B, stat, status-A, status-B
```

Candidate fd 196 sends the record and descriptions directly to worker fd 199.
The message carries exactly one `SCM_RIGHTS` and one kernel-generated
`SCM_CREDENTIALS`; worker requires the actual sender PID/UID/GID to equal the
bound live candidate. `SO_PEERCRED` identifies the controller that created the
socketpair and is explicitly not accepted as sender proof. A controller relay,
missing/extra cmsg, `MSG_PEEK`, `MSG_TRUNC` or `MSG_CTRUNC` is fatal.

The worker requires exact candidate credentials, stages all seven descriptions
from one `recvmsg(MSG_CMSG_CLOEXEC)` at 256..262, then maps them without
in-place renaming to fixed fds 200..206:
procdir 200, mem 201, maps 202/203, stat 204 and status 205/206. It proves a
one-byte `pwrite64` through fd201 returns `EBADF`. After the successful transfer
the candidate closes source fds 200..206, proves seven `F_GETFD` calls return
`EBADF`, and sends exact 256-byte `CandidateProcSourceCloseV1` as its second
and final direct-channel packet. Only after validating that record, its bitmap
and the static close-callsite proof may the worker send exact 128-byte
`CaptureFdAdoptionAckV2`; the ACK binds transfer, source closure, fixed table
and worker filter through `ProcExchangeRootV1` and carries exactly one
kernel-validated credential. Candidate authenticates the live worker, closes
fd196 after ACKv2 and self-stops. Worker requires peer EOF, closes fd199, then
sends exact 256-byte `WorkerProcReadyV1` over its distinct fd3. Controller
requires both authenticated WorkerProcReady and WSTOPPED, in either arrival
order, before it samples the capture deadline and sends `CaptureWorkerStartV3`.
Missing/duplicate credentials, any credential mismatch, `MSG_PEEK`,
`MSG_TRUNC`, `MSG_CTRUNC` or post-COMMIT `SO_PASSCRED` mutation is fatal. The
receiver cannot distinguish a kernel-
auto-attached credential from a sender-supplied valid credential structure;
therefore runtime evidence claims only one kernel-validated credential. The
candidate/worker static sender callsite contract separately forbids populating
an SCM_CREDENTIALS cmsg and is verified from same-generation code bytes.

Only after ACKv2, channel-source closure and exact proc-source closure may the
candidate prove task-count one and no pending `SIGCONT`, and self-stop. The controller owns
`waitid`, the one absolute 30-second capture deadline, `SIGCONT` and `SIGKILL`.
The worker owns no target signal, ptrace, process-VM or pathname authority.

The worker first reads status-A and stat and requires the exact stopped
TGID/starttime/state. It consumes maps-A and maps-B independently and requires
byte equality and exact private R--/NX control, evidence and Plan extents. It
then performs exactly two passes of eleven manifested `pread64` calls through
fd201: control 4,096 bytes, evidence 4,096 bytes, eight Plan chunks of 65,536
bytes and one final Plan chunk of 4,096 bytes. A successful capture is exactly
22 calls and 1,073,152 target bytes. `EINTR`, short, zero, fault, identity
drift, old-mm revocation or retry is fatal. Bit-33 old-mm revocation is checked
before every kernel read chunk.

The worker consumes status-B after both passes, requires the candidate still
stopped and the samples consistent, closes fds 200..206, and records descriptor
close proof. The successor's immutable snapshot container, raw Merkle bundle
and independent verdict separation retain the safe P64 properties, while C3,
L2, S3, X3, Y2 and V3 bind trace
receipt, proc binding, transfer/adoption, `pread64`, old-mm revocation and close
proof. No v1/v2 process-VM report is compatible or translatable.

After independent snapshot replay the controller authenticates the same stop,
continues the candidate and requires exact blocked-`SIGCONT` provenance. The
candidate closes its retained receipt descriptor, revokes Kernel identity and
exits. It never clears ptracer state because none exists and never changes
dumpability. Any failure kills, joins and reaps the complete cohort, preserves
private raw evidence and emits no success artifact.

Evidence uses an even-sequence protocol. A writer acquire/release-transitions
stable even `N` to odd `N+1`, mutates the protected authority fields and hashes
a snapshot containing future even `N+2`, release-publishes its digest and then
`N+2`. The first external stable sequence is 2. A reader accepts only identical
control, identical nonzero even sequence, identical digest and a recomputed hash
across two full reads. Odd stable state, wrap or terminal mismatch is fatal.

At first freeze the coordinator samples `CLOCK_MONOTONIC`, checked-adds 30
seconds, writes that same absolute value to both deadlines and never extends it.
The memrt deadline spans freeze through verified REQUIRED receipt sealing and
self-stop issuance. The distinct controller deadline spans authenticated
WSTOPPED through SIGCONT; neither deadline resets or extends.
Clock regression, equality with the deadline or arithmetic failure is fatal.
Pre- and post-root retry counts start at zero, progress never resets them, and
every failure checked-increments its side only while
`pre_retry_count + post_retry_count <= 64`. A 65th combined no-progress or raw
unmap failure is fatal. A Memory internal batch completes at most 256 entries,
so all 4,104 entries require at most 17 productive batches within the same
active invocation; no batch boundary is an ABI return or ownership handoff.
The external plan has at most five entries.

The 2,113,536-byte scope-binding mapping and 548,864-byte deadline-service
mapping and the fixed 8,192-byte WorkerShadow mapping are charged to
`RUNTIME_KERNEL_EXECUTION_ROOT`. The 46,153,728-byte
Actor structured-scope mapping owns only its registry, owner, scope, membership
and completion-index bytes. The profile and configuration add 768 logical
RData bytes. Authority, mutable, evidence and plan add 527,168 logical NOBITS
bytes outside Memory accounting because they survive Memory. Evidence
separately reports their combined 536,576-byte NOBITS page extent and
attributable RData pages.

The canonical layout bytes are UTF-8 with LF endings, including the final LF:

```text
tetra.exec.layout.v1
target|linux-x64-sysv
target_id|1
endian_marker|0x01020304
pointer_bits|64
ExecCapabilitiesV1|160|16
0|abi_version|u32
4|struct_bytes|u32
8|kernel_provider_digest|bytes32
40|dispatch_consumer_digest|bytes32
72|max_cpu_workers|u32
76|max_domains|u32
80|max_tickets|u32
84|max_surface_lanes|u32
88|max_blocking_workers|u32
92|max_reactors|u32
96|worker_binding_bytes|u32
100|worker_local_bytes|u32
104|capability_flags|u64
112|layout_digest|bytes32
144|ticket_slot_bytes|u32
148|activation_ticket_capacity|u32
152|batch_ticket_capacity|u32
156|reserved_zero|u32
ExecConfigV1|64|16
0|abi_version|u32
4|struct_bytes|u32
8|configured_cpu_cap|u32
12|enabled_domain_flags|u32
16|ticket_capacity|u32
20|blocking_queue_capacity|u32
24|reactor_capacity|u32
28|actor_deque_capacity|u32
32|actor_injection_capacity|u32
36|surface_lane_capacity|u32
40|reserved_zero|bytes24
ExecConfigDomainFlagV1|SURFACE=1|ACTOR=2|BLOCKING_IO=4
ExecDomainConfigV1|80|16
0|abi_version|u32
4|struct_bytes|u32
8|kind|u32
12|flags|u32
16|max_inflight|u32
20|lane_limit|u32
24|resource_budget|u64
32|owner_generation|u64
40|contract_digest|bytes32
72|reserved_zero|bytes8
DomainOwnerGenerationV1|SURFACE=SurfaceRuntimeRootV1|ACTOR=ActorRuntimeRootV1|BLOCKING_IO=BlockingIORootScopeV1|nonzero_nonwrapping_immutable_until_close
ExecJobHeaderV1|96|16
0|abi_version|u32
4|header_bytes|u32
8|entry_id|u32
12|flags|u32
16|domain_handle|u64
24|descriptor_generation|u64
32|descriptor_contract_digest|bytes32
64|payload_ptr|u64
72|payload_bytes|u64
80|result_ptr|u64
88|lane_count|u32
92|reserved_zero|u32
ExecJobHeaderFlagV1|REQUIRED_ZERO=0
ExecResultV1|64|16
0|abi_version|u32
4|struct_bytes|u32
8|status|i32
12|detail|u32
16|first_error_lane|u32
20|completed_lanes|u32
24|submitted_lanes|u32
28|canceled_lanes|u32
32|ticket_handle|u64
40|descriptor_generation|u64
48|reserved_zero|bytes16
ExecResultInvariantV1|ticket_equals_joined|descriptor_generation_equals_header|submitted_equals_lane_count|completed_plus_canceled_equals_submitted|OK_all_completed_no_error|non_OK_lowest_error_lane
WorkerBindingV1|192|64
0|abi_version|u32
4|struct_bytes|u32
8|state|atomic_u32
12|kind|u32
16|lifecycle_flags|u64
24|physical_id|u64
32|kernel_handle|u64
40|memrt_tls_base|u64
48|allocator_shard|u64
56|worker_local_ptr|u64
64|default_domain|u64
72|explicit_domain_policy|u64
80|memory_v2_full_digest|bytes32
112|maintenance_provider_digest|bytes32
144|kernel_contract_digest|bytes32
176|memrt_route_handle|u64
184|reserved_zero|bytes8
WorkerBindingLifecycleFlagV1|REQUIRED_ZERO=0
WorkerLocalV1|192|64
0|self|u64
8|runtime_global|u64
16|binding_ptr|u64
24|physical_id|u64
32|scheduler_rsp|u64
40|current_actor|u64
48|local_queue|u64
56|allocator_shard|u64
64|park_epoch|atomic_u64
72|state_flags|atomic_u32
76|abi_version|u32
80|struct_bytes|u32
84|reserved_zero0|u32
88|default_domain|u64
96|scratch_base|u64
104|scratch_bytes|u64
112|handoff_actor|u64
120|handoff_lifecycle_word|u64
128|handoff_action|u32
132|reserved_zero1|u32
136|handoff_epoch|atomic_u64
144|handoff_payload_ptr|u64
152|handoff_payload_bytes|u64
160|handoff_completion_word|u64
168|remote_publisher_route|u64
176|shadow_context_ptr|u64
184|shadow_context_generation|u64_nonzero_nonwrapping
WorkerShadowContextV1|64|64
0|worker_generation|u64_nonzero_nonwrapping_if_used
8|physical_id|u64_CPU_exact_auxiliary_and_inactive_zero
16|shadow_base|u64
24|shadow_extent|u64
32|saved_ssp|u64
40|restore_token_addr|u64
48|context_generation|u64_nonwrapping
56|state_flags|atomic_u64
WorkerShadowStateV1|FREE0|PREPARING1|TOKEN_READY2|ACTIVE_NO_TOKEN3|CLOSING4|CLOSED5|high_bits_zero
WorkerShadowMappingV1|bytes8192|align4096|rows69|row_bytes64|used_bytes4416|zero_tail3776|RuntimeGlobal_owner
WorkerShadowIndexV1|row0_MAIN|rows1_to63_CPU_helper_slots|row64_REACTOR|rows65_to68_BLOCKING0_to3
WorkerShadowBindingV1|CPU_WorkerLocal176_ptr184_generation|auxiliary_KernelThreadStart_only|variable_extent_scan_TLS_substitution_second_table_forbidden
WorkerShadowTerminalV1|all_used_CLOSED_unused_FREE|range_ssp_token_context_zero|tail_zero|whole_content_digest_R_NX|single_unmap
KernelStackResourceV1|normal_usable_max135528448|shadow_usable_max135528448|guards_max843776|all_prepublication_charged
KernelThreadStartV1|64|16
0|abi_version|u32=1
4|start_bytes|u32=64
8|class|u32_CPU1_REACTOR2_BLOCKING3
12|fixed_shadow_row_index|u32
16|activation_generation|u64_nonzero_nonwrapping
24|shadow_context_ptr|u64_exact_row
32|shadow_context_generation|u64_exact_row
40|worker_local_ptr|u64_CPU_nonzero_auxiliary_zero
48|normal_stack_base|u64_page_aligned
56|normal_stack_size|u64_CPU2097152_auxiliary262144
DefaultDomainPolicyV1|KERNEL_ONLY_ZERO=0|MEMRT_EXPLICIT_REQUIRED=1
LocalQueueV1|ACTOR_DEQUE_CAPACITY=1024|owner_bottom_bound_worker|thief_top_authenticated
WorkerScratchV1|zero_pair_outside_surface|page_aligned_nonempty_max_8388608_exclusive_current_ticket_lane
RuntimeWakeStateV1|16|8
0|parking_mask|atomic_u64
8|shutdown_generation|atomic_u64
KernelTicketSlotV1|192|64
0|control|atomic_u64
8|flags|atomic_u32
12|reserved_zero0|u32
16|domain_handle|u64
24|owner_generation|u64
32|descriptor_contract_digest|bytes32
64|descriptor_storage|bytes96
160|result_epoch|atomic_u64
168|cancel_word|atomic_u64
176|reserved_zero2|bytes16
MemrtLifecycleProfileV1|256|64|symbol=__tetra_memrt_lifecycle_profile_v1|RData|linker_emitted
0|abi_version|u32=1
4|profile_bytes|u32=256
8|profile|u32|STANDALONE1_KERNEL_COMBINED2
12|reserved_zero0|u32
16|lifecycle_binding_digest|bytes32
48|memory_full_provider_digest|bytes32
80|maintenance_provider_digest|bytes32_zero_STANDALONE
112|kernel_combined_digest|bytes32_zero_STANDALONE
144|capability_union_digest|bytes32
176|object_contract_registry_schema_digest|bytes32
208|expected_directory_bound_mask|u32
212|expected_external_class_mask|u32
216|status_abi_digest|bytes32
248|reserved_zero1|bytes8
MemrtLifecycleProfileDigestV1|sha256_exact256|link_time_only|no_runtime_choice
MemrtTeardownConfigurationV3|512|64|symbol=__tetra_memrt_teardown_configuration_v3|hidden_RData|linker_emitted_after_profile_provider_Kernel_object_registry_capability_closure|sha256_exact512
MemrtTeardownConfigurationDigestsV3|lifecycle_binding@16|memory_full_provider@48|status_ABI@80|process_root_layout@112|domain_owner_layout@144|allocator_authority_layout@176|typed_owner_directory_layout@208|remote_route_layout@240|island_layout_or_zero@272|island_provider_or_zero@304|kernel_combined_or_zero@336|object_contract_registry_schema@368|capability_union@400
MemrtTeardownConfigurationCapsV3|profile_u32@432|cached_mapping_cap_u32_8192@436|retained_island_cap_u32_4096@440|plan_capacity_entries_u32_4104@444|max_live_entries_u32_4104@448|external_entry_capacity_u32_5@452|root_bytes_u32_16384@456|plan_entry_bytes_u32_128@460|process_live_cap_u64_4294967296@464|island_virtual_cap_u64@472|expected_present_mask_u64@480|expected_bound_mask_u64@488|plan_logical_bytes_u64_525376@496|plan_page_extent_u64_528384@504
MemrtLifecycleAuthorityV1|256|64|symbol=__tetra_memrt_lifecycle_authority_v1|RW_NOBITS
0|control|atomic_u64
8|storage_base|u64=exact___tetra_memrt_lifecycle_mutable_v2
16|storage_bytes|u64=192
24|profile|u32
28|coordinator_main_tid|u32
32|kernel_main_handle|u64
40|memory_root_generation|u64_exact0_before_claim_exact1_after_claim
48|manifest_digest|bytes32
80|freeze_set_digest|bytes32
112|external_plan_digest|bytes32
144|external_progress_digest|bytes32
176|external_cursor|u32
180|external_state|u32
184|external_last_errno|u32
188|external_unmap_count|u32
192|evidence_sequence|atomic_u64
200|pre_retry_count|u32
204|pre_retry_max|u32=64
208|pre_deadline_ns|u64
216|post_retry_count|u32
220|post_retry_max|u32=64
224|post_deadline_ns|u64
232|last_clock_ns|u64
240|last_status|u32
244|reserved_zero|bytes12
MemrtLifecycleAuthorityControlV1|state_bits0_to7|writer_bits8_to9|bits10_to15_zero|generation_bits16_to63_exact0_before_claim_exact1_after_claim
MemrtLifecycleWriterV1|NONE0|COORDINATOR1|MEMRT2|EVIDENCE3
MemrtLifecycleStateV1|UNCLAIMED0|CLAIMING1|MEMRT_INITIALIZING2|ACTIVE3|QUIESCING4|FREEZING5|FROZEN6|MEMRT_TEARDOWN7|ROOT_COMMIT8|ROOT_GONE9|EXTERNAL_TEARDOWN10|EVIDENCE11|SEALED12|INIT_ABORTED13
MemrtLifecycleTupleV1|UNCLAIMED_NONE_0|CLAIMING_COORDINATOR_1|MEMRT_INITIALIZING_MEMRT_1|ACTIVE_NONE_1|QUIESCING_COORDINATOR_1|FREEZING_COORDINATOR_1|FROZEN_COORDINATOR_1|MEMRT_TEARDOWN_MEMRT_1|ROOT_COMMIT_MEMRT_1|ROOT_GONE_COORDINATOR_1|EXTERNAL_TEARDOWN_COORDINATOR_1|EVIDENCE_EVIDENCE_1|SEALED_NONE_1|INIT_ABORTED_NONE_1
MemrtLifecycleIdentityV1|STANDALONE_main_tid_gettid_getpid_equal_kernel_handle0|KERNEL_COMBINED_same_main_tid_exact_MAIN_CPU_handle|profile_tid_handle_never_rewritten
MemoryV2InitAdmissionV1|STANDALONE_UNCLAIMED_init_claims_COORDINATOR_then_MEMRT|KERNEL_COMBINED_exact_CLAIMING_COORDINATOR_1_with_authenticated_bootstrap_then_init_CAS_MEMRT_INITIALIZING_MEMRT_1|public_or_mismatched_CLAIMING_or_MEMRT_INITIALIZING_fatal70
MemoryV2OrdinaryAdmissionV1|all12_v2_extension_symbols_precheck_authority_before_FS_TLS_root_handle_token_or_output|ordinary10_exact_ACTIVE_NONE_1_only|six_v1_prefix_backend_primitives_not_lifecycle_gated|UNCLAIMED_NOT_INITIALIZED|QUIESCING_through_SEALED_or_INIT_ABORTED_SHUT_DOWN_zero_outputs_no_root_access
MemoryV2ShutdownAdmissionV1|generated_wrapper_exact_ACTIVE_main_identity_drives_freeze|Memory_symbol_one_call_exact_FROZEN_COORDINATOR_1_CAS_to_MEMRT_TEARDOWN_MEMRT_1|same_active_stack_internal_batches_only_never_BUSY_or_caller_resume|duplicate_signal_reentry_fatal70|post_root_wrapper_authenticates_static_capsule_only|SEALED_INIT_ABORTED_SHUT_DOWN|corrupt_tuple_fatal70
KernelWorkerPhysicalIdentityV1|MAIN_CPU_physical_id1|HELPER_CPU_physical_id2_to_P_live_unique
KernelMemrtBootstrapIdentityV1|128|64|mutable0_to127_CLAIMING_and_MEMRT_INITIALIZING_only
0|abi_version|u32=1
4|identity_bytes|u32=128
8|lifecycle_generation|u64=1
16|coordinator_main_tid|u32
20|profile|u32=KERNEL_COMBINED2
24|kernel_main_handle|u64
32|worker_binding_ptr|u64
40|worker_local_ptr|u64
48|runtime_global_ptr|u64
56|physical_id|u64=1
64|link_profile_digest|bytes32
96|worker_binding_layout_digest|bytes32
KernelMemrtBootstrapPublicationV1|mutable128_to159_sha256_exact128|mutable160_to191_zero|COORDINATOR_release_CLAIMING_then_init_MEMRT_acquire_validate_and_CAS_MEMRT_INITIALIZING|copy_digest_only_to_root|zero_exact192_before_ACTIVE|STANDALONE_exact192_zero
MemrtLifecycleInitAbortV1|MEMRT_reverse_all_unpublished_resources_then_full_control_CAS_back_to_CLAIMING_COORDINATOR_1_same_main|combined_coordinator_revoke_unpublished_Kernel_row_then_scrub_mutable_write_status_errno|release_INIT_ABORTED_last|authority_profile_tid_numeric_handle_immutable|root_generation1|all_four_digests_progress_retry_deadlines_mutable_evidence_plan_zero|last_status_original_non_OK|last_errno_positive_iff_OS_ERROR|no_retry_or_second_init
MemrtLifecycleMutableV2|192|64|symbol=__tetra_memrt_lifecycle_mutable_v2|manifest0_to159|manifest_digest160_to191|authority_adjacent_same4096_page_RW_NX_until_terminal_control_seal_then_R_NX
MemrtLifecycleEvidenceV1|1344|4096|symbol=__tetra_memrt_lifecycle_evidence_v1|page_extent4096|receipt0_to127|freeze_set128_to959|external_plan960_to1343|tail_zero_unaddressable|whole_page_R_NX_before_FROZEN_no_reopen
MemoryTeardownPlanV5|525376|4096|symbol=__tetra_memrt_teardown_plan_v5|page_extent528384|capacity_entries4104|entry_bytes128|tail3008_zero_unaddressable|sha256_exact_all525376|whole_extent_R_NX_by_private_transaction_no_reopen
MemrtLifecycleNobitsV2|authority_plus_mutable_logical448_page4096_RW_NX_until_terminal_control_seal_then_R_NX|evidence_logical1344_page4096|plan_logical525376_page528384|combined_logical527168|combined_page_extent536576|page_disjoint_no_alias_retained_to_exit
MemoryTeardownManifestV5|160|8
0|abi_version|u32=5
4|manifest_bytes|u32=160
8|lifecycle_generation|u64=1
16|manifest_generation|u64_first1_then_checked_plus1_each_reseal
24|coordinator_main_tid|u32
28|profile|u32
32|kernel_main_handle|u64
40|memory_root_generation|u64
48|memory_plan_digest|bytes32
80|stage_bitmap|u64
88|cursor|u64
96|unmap_count|u64
104|last_errno|u32
108|stage|u32
112|cursor_kind|u32
116|entry_count|u32_2_to4104
120|remote_route_layout_digest|bytes32
152|reserved_zero|bytes8
MemoryTeardownManifestDigestV5|sha256_exact160_at_mutable160_and_authority48|digest_release_last
MemoryTeardownManifestInitialV5|generation1|stage0|stage_bitmap0|cursor0|cursor_kind_NONE0|unmap_count0|last_errno0
MemoryTeardownPlanHeaderV5|64|64
0|abi_version|u32=5
4|plan_bytes|u32=525376
8|entry_count|u32_2_to4104_equal_manifest
12|serialized_bytes|u32_equal64_plus_entry_count_times128
16|memory_root_generation|u64
24|lifecycle_generation|u64=1
32|configuration_digest|bytes32
MemrtTeardownEntryIdentityV1|128|8
0|abi_version|u32=1
4|entry_bytes|u32=128
8|stage|u32_0_to8
12|ordinal|u32
16|base|u64
24|length|u64
32|generation|u64
40|source_kind|u32_1_to9_equal_stage_plus1
44|reserved_zero|u32
48|configuration_digest|bytes32
80|source_contract_digest|bytes32
112|source_identity0|u64
120|source_identity1|u64
MemoryTeardownStagesV5|RETAINED_ISLAND0_kind1|ALLOCATOR_AUTHORITY_ARENA1_kind2|REMOTE_ARENA2_kind3|WORKER_ARENA3_kind4|DOMAIN_ARENA4_kind5|PAGE_MAP_ARENA5_kind6|DIRECT_METADATA_ARENA6_kind7|SPAN_BLOCK_ARENA7_kind8|ROOT_MAPPING8_kind9
MemoryTeardownSourceV5|kind1_IslandOwnerSlotV2_backing_base_mapped_bytes_lifecycle_generation|kind2_root_ptr11736_allocator_generation11760|kind3_root_ptr280_root_generation|kind4_root_ptr200_worker_generation192|kind5_root_ptr216_domain_generation208|kind6_root_ptr248_root_generation|kind7_root_ptr240_direct_epoch232|kind8_root_ptr264_root_generation|kind9_private_root_base_root_generation
MemoryTeardownEntryCountV5|retained_count_plus2_plus_popcount_optional6|range2_to4104|allocator_kind2_and_root_kind9_exactly_once|optional_kinds3_to8_zero_or_one_by_authenticated_root_pointer_only|unused_rows_zero
MemoryTeardownRetainedV5|generation_exact_IslandOwnerSlotV2_lifecycle_generation_owner_row_mapping_generation|base_backing_base|length_mapped_bytes|identity0_retention_sequence_unique_nonzero|identity1_capability_token|ordinal_exact_owner_row_not_rank|sort_identity0_then_ordinal|bijection_all_and_only_RETAINED_rows|reserved_mapping_equals_retained_mapping_equals_row_count|reserved_virtual_equals_retained_virtual_equals_checked_length_sum
MemoryTeardownFixedExtentsV5|kind2_4194304|kind3_17825792|kind4_8388608|kind5_8392704|kind6_536870912|kind7_4194304|kind8_536870912|kind9_16384
MemoryTeardownExtentV5|present_base_nonzero_page_aligned_checked_end|all_live_extents_pairwise_disjoint_no_overlap_mutable_evidence_plan_external_VMA|static_length_from_configuration_V3_plus_frozen_layout_digest|mapped_arena_required_even_when_live_counters_zero|presence_never_inferred_from_counter_flag_generation_or_REMOTE_READY|empty_stage_completes_without_cursor_or_unmap_increment
MemoryTeardownOptionalMembershipV5|root_pointer_only|remote_ptr280_absent_counts0_bytes_constant17825792_present_gen_rootgen|worker_ptr200_absent_gen192_0_count128_0_present_gen_nonzero_count_may0|domain_ptr216_absent_gen208_0_nonprocess0_bytes_constant8392704_present_gen_nonzero|page_ptr248_absent_nodes256_0_present_nodes1_to16384|direct_ptr240_absent_issued224_0_epoch232_0_present_issued_and_epoch_may0|span_ptr264_absent_issued272_0_present_issued_may0|freeze_present_pointer_one_row_absent_no_row|retry_pending_ptr_equals_row_base_completed_Plan_row_immutable_ptr_zero|never_rederive_membership_after_completed_prefix
MemoryTeardownManifestCrossInvariantV5|Ns_count_rows_stage_s|Bs_checked_sum_prior_N|stable_nonterminal_stage_s_bitmap_exact_low_s_bits_cursor0_to_Ns_minus1_unmap_count_Bs_plus_cursor_completed_prefix0_to_unmap_count_minus1|boundary_kindNONE_errno0|pre_syscall_kind_RETAINED_s0_ARENA_s1to7_ROOT_s8_target_Plan_unmap_count|nonNONE_errno0_first_attempt_positive_retry|success_increment_count_cursor_clear_kind_errno|last_row_same_reseal_set_bit_advance_stage_cursor0_NONE|empty_set_bit_advance_reseal_no_syscall_count|terminal_stage8_bitmap0x1ff_cursor0_NONE_unmap_count_entry_count_errno0|other_fatal_before_syscall
MemrtFreezePlanReceiptV1|128|64|evidence_offset0
0|abi_version|u32=1
4|receipt_bytes|u32=128
8|lifecycle_generation|u64=1
16|memory_root_generation|u64=1
24|entry_count|u32_2_to4104
28|serialized_bytes|u32_equal64_plus_entry_count_times128
32|plan_digest|bytes32
64|configuration_digest|bytes32
96|plan_base|u64=exact___tetra_memrt_teardown_plan_v5
104|plan_logical_bytes|u64=525376
112|plan_page_extent|u64=528384
120|flags|u32=READ_ONLY_SEALED1
124|reserved_zero|u32
MemrtFreezePlanTransactionV1|symbol=__tetra_memrt_freeze_teardown_plan_v5|hidden_private_nonprovider|SysV_no_arguments|rax_packed_MemrtStatusV2|one_call_exact_QUIESCING_COORDINATOR1|RIP_relative_symbols_only|preflight_directory_CAS_root_CAS_revalidate_deadline_FREEZING_build_hash_mprotect_R_NX_rehash_receipt_OK|fault_or_reentry_fatal70_no_rollback_retry_or_second_call
KernelExternalOwnerFreezeSetV1|832|64|header192|raw_receipts5x128_fixed_SURFACE_ACTOR_TASK_RUNTIME_ISLAND_REQUEST|absent_slots_exact_zero|sha256_exact832
KernelExternalOwnerFreezeSetHeaderV1|192|64
0|abi_version|u32=1
4|set_bytes|u32=832
8|header_bytes|u32=192
12|receipt_bytes|u32=128
16|lifecycle_generation|u64=1
24|directory_control_generation|u64_nonzero
32|memory_root_generation|u64
40|bound_mask|u64_bits0_to5
48|present_mask|u64_bits0_to4
56|receipt_count|u32_popcount_present
60|profile|u32
64|capability_union_digest|bytes32
96|typed_owner_directory_layout_digest|bytes32_nonzero
128|object_contract_registry_schema_digest|bytes32
160|memory_plan_digest|bytes32
SubsystemShutdownReceiptV1|128|8|sha256_exact128
0|abi_version|u32=1
4|receipt_bytes|u32=128
8|class|u32
12|terminal_state|u32=FROZEN1
16|receipt_generation|u64=1
24|mapping_generation|u64
32|mapping_base|u64_page_aligned
40|mapping_bytes|u64_exact_original_mmap_length
48|layout_digest|bytes32
80|terminal_proof_digest|bytes32
112|live_count|u32=0
116|pending_count|u32=0
120|nonzero_pair_count|u32=0
124|flags|u32=READ_ONLY_SEALED1
KernelExternalOwnerMaskV1|bound_b0_ActorTask_b1_Request_b2_Island_b3_Runtime_b4_SurfaceRender_b5_SurfaceText|present_p0_Surface_b4_and_b5_p1_ActorTask_b0_p2_Runtime_b3_p3_Island_b2_p4_Request_b1|b4_xor_b5_fatal
KernelExternalOwnerMaskEqualityV1|freeze_bound_equals_zero_extend_profile_expected_bound_equals_directory_bound_equals_configuration_expected_bound|freeze_present_equals_zero_extend_profile_expected_present_equals_projection_bound_equals_configuration_expected_present|upper_bits_zero
KernelMemrtFinalTrimV1|Kernel_lifecycle_and_WorkerBindings_may_be_QUIESCING_while_Memrt_authority_stays_exact_ACTIVE_NONE_generation1|Kernel_generated_call_admission_closed_and_exact_coordinator_is_sole_retained_thread|after_all_semantic_and_external_producer_joins_nonprocess_domains_closed_and_all_workers_detached|caller=exact_generated_coordinator_main_profile_handle|call=__tetra_memory_trim_v2_exactly_once|require_OK_detail0|process_domain_pair_exact_OPEN_with_operation_pins_live_blocks_live_logical_bytes_remote_pending_child_count_requested_bytes_usable_bytes0_and_embedded_process_MemrtAllocatorAuthorityV1_exact_ACTIVE_matching_handle_provider_ABI_full_provider_digest|every_nonprocess_domain_row_exact_UNUSED_or_CLOSED_or_RETIRED_with_operation_pins_live_blocks_live_logical_bytes_remote_pending_child_count_requested_bytes_usable_bytes0|every_nonprocess_authority_slot_exact_EMPTY_or_REVOKED_or_RETIRED_and_never_ISSUING_ACTIVE_REVOKING|typed_directory_exact_ACTIVE_same_generation_operation_count0|root_worker_count0_live_count0_live_logical_bytes0_remote_count0_remote_logical_bytes0_nonprocess_domain_count0_cached_virtual_bytes0_cached_mapping_count0|every_cached_span_and_direct_metadata_row_FREE_and_mapping_unmapped|island_reserved_mapping_equals_retained_mapping_equals_stage0_count|island_reserved_virtual_equals_retained_virtual_equals_checked_stage0_length_sum|stage0_bijection_all_and_only_RETAINED_rows_unique_nonzero_retention_sequence|every_route_REVOKED_publishers0_owner_live_count0_owner_live_logical_bytes0_remote_count0_remote_logical_bytes0|every_remote_lane_empty|all45_span_cache_counters0_span_cache_bytes0_large_cache_count0_large_cache_bytes0|failure_fatal70_before_authority_transition|never_trim_again
KernelExternalOwnerFreezeV1|after_final_trim_release_CAS_Memrt_authority_ACTIVE_NONE1_to_QUIESCING_COORDINATOR1|call_private_noarg___tetra_memrt_freeze_teardown_plan_v5_exactly_once|transaction_authenticates_symbols_VMA_and_final_trim|full_word_CAS_directory_ACTIVE_operations0_to_QUIESCING_operations0_then_root_ACTIVE2_to_QUIESCING3|revalidate|sample_CLOCK_MONOTONIC_once_checked_add30s|release_CAS_FREEZING|build_hash_seal_rehash_PlanV5|write_receipt_evidence0|return_OK0|coordinator_recomputes_then_fixed_rank_external_VMA_mprotect_noalloc_proofs|write_freeze_set_evidence128_and_external_plan_evidence960|verify_tail_and_no_alias|mprotect_whole_evidence_page_PROT_READ_once|rehash_all_three_records|publish_FROZEN_sequence0_to1_to2|mismatch_error_alias_overlap_partial_or_reopen_fatal70_no_rollback_retry_or_second_call
KernelMemrtFrozenShutdownV1|caller=exact_generated_coordinator|call=__tetra_memory_shutdown_v2_exactly_once_from_FROZEN_COORDINATOR1|no_provider_BUSY_return_or_resume_entry|same_MEMRT_TEARDOWN_MEMRT1_active_stack|each_successful_stage0_munmap_then_before_reseal_checked_decrement_reserved_and_retained_mapping_by1_and_virtual_by_entry_length|remaining_four_counters_equal_unconsumed_stage0_suffix_count_and_sum|all_four_zero_before_stage1|owner_rows_immutable_RETAINED|first_successful_nonroot_unmap_release_CAS_Memory_root_QUIESCING3_to_TEARDOWN_RETRY4_later_success_requires_retains4|root_success_no_root_access_register_only_mutable0_to159_terminal_ManifestV5_stage_bit8_digest_to_mutable160_to191_then_authority48_to79_no_other_payload_write|release_full_control_CAS_MEMRT_TEARDOWN_MEMRT1_to_ROOT_COMMIT_MEMRT1_then_ROOT_COMMIT_MEMRT1_to_ROOT_GONE_COORDINATOR1_or_fatal70
KernelExternalOwnerTerminalProofV1|SURFACE_all14_terminal_pairs0_Host_GPU_ExecDomain_transfers_joined|ACTOR_TASK_kind32_handle3_composite_structured_relations_tickets_scope_deadline_child_receipts|RUNTIME_used_handle_rows_terminal_exact_child_receipts|ISLAND_no_transient_live_retained_once_in_Memory_plan|REQUEST_live0_retained0_issued_FREE_or_RETIRED_pairs0
MemrtExternalOwnerTerminalProofV1|192|8|sha256_exact192_equals_raw_receipt_terminal_proof_digest
0|abi_version|u32=1
4|proof_bytes|u32=192
8|class|u32
12|flags|u32=READ_ONLY_SEALED1
16|lifecycle_generation|u64=1
24|mapping_generation|u64
32|mapping_base|u64
40|mapping_bytes|u64_exact_original_length
48|layout_digest|bytes32
80|mapping_content_digest|bytes32_sha256_exact_original_length_after_PROT_READ
112|child_receipt_merkle_root|bytes32_zero_iff_no_children
144|semantic_contract_digest|bytes32_exact_class_terminal_contract
176|live_count|u32=0
180|pending_count|u32=0
184|nonzero_pair_count|u32=0
188|child_receipt_count|u32_exact_class_order_count
MemrtExternalOwnerSemanticDigestV1|SURFACE=kind23_SURFACE_EXECUTION|ACTOR_TASK=kind32_ACTOR_RUNTIME_INTEGRATED|RUNTIME=capability_union_digest|ISLAND=kind27_ISLAND_LAYOUT|REQUEST=capability_union_digest
ExternalOwnerTerminalGroupReceiptV1|128|8|SURFACE_or_ACTOR_TASK
0|abi_version|u32=1
4|receipt_bytes|u32=128
8|owner_class|u32
12|group_rank|u32
16|lifecycle_generation|u64=1
24|mapping_generation|u64
32|scanned_record_count|u32
36|terminal_state|u32=FROZEN1
40|live_count|u64=0
48|pending_count|u64=0
56|nonzero_pair_count|u64=0
64|inventory_root|bytes32
96|group_contract_digest|bytes32
RuntimeHandleTerminalReceiptV1|128|8
0|abi_version|u32=1
4|receipt_bytes|u32=128
8|handle_ordinal|u32_1_to5
12|object_kind|u32
16|lifecycle_generation|u64=1
24|runtime_mapping_generation|u64
32|slot_generation|u64_nonzero
40|state|u32=QUIESCING3
44|flags|u32=0
48|domain_handle|u64=0
56|allocator_authority|u64=0
64|subsystem_contract_digest|bytes32
96|terminal_proof_digest|bytes32
MemrtExternalOwnerChildOrderV1|SURFACE=group_receipts_HOST1_GPU2_EXEC_DOMAIN3_TRANSFER4_all_present|ACTOR_TASK=group_receipts_CORE_LOCAL1_STRUCTURED_SCOPE2_RELATIONS_SUPERVISION3_KERNEL_ACTOR_EXECUTION4_KERNEL_SCOPE_DEADLINE5_SUPERVISOR_FACTORY6_all_present|RUNTIME=handle_receipts_used_ordinals1_to5_numeric_required1_3_5_optional2_4_count_popcount_exact_capability_union|ISLAND=MemoryTeardownEntryIdentityV1_retention_sequence_then_owner_ordinal|REQUEST=none
RuntimeHandleTerminalReceiptInvariantV1|exact_RuntimeDomainOwnerSlotV1_ordinal_object_kind_mapping_generation_slot_generation_state_flags_pair_and_contract_equality|handle3_receipt_may_consume_already_built_ACTOR_TASK_proof|ACTOR_TASK_proof_never_consumes_Runtime_receipt_or_Runtime_proof|missing_extra_duplicate_or_out_of_order_fatal
MemrtExternalOwnerChildMerkleV1|leaf_order=exact_class_child_order_no_digest_sort|duplicate_or_unexpected_rank_fatal|leaf=sha256_UTF8_tetra.memrt.child.v1_NUL_plus_class_u32_le_plus_rank_u32_le_plus_receipt_bytes_u32_le_plus_receipt_sha256|node=sha256_UTF8_tetra.memrt.node.v1_NUL_plus_left32_plus_right32|odd_last_promoted_unchanged|empty_root_zero32_only_when_class_order_allows_none
MemrtExternalOwnerProofEvidenceV1|serialize_exact192_and_ordered_child_receipts_before_unmap|predicate_only_or_implementation_defined_preimage_forbidden
KernelExternalOwnerPlanV1|384|64|header64|capacity5x64|entry_count0_to5|unused_entries_exact_zero|sha256_exact384
KernelExternalOwnerPlanHeaderV1|abi_u32_1@0|bytes_u32_384@4|entry_count_u32@8|entry_bytes_u32_64@12|lifecycle_generation_u64_1@16|memory_root_generation_u64@24|freeze_set_digest_bytes32@32
KernelExternalOwnerPlanEntryV1|mapping_kind_u32@0|unmap_rank_u32@4|base_u64@8|bytes_u64@16|mapping_generation_u64@24|layout_digest_bytes32@32
KernelExternalOwnerMappingKindV1|SURFACE1|ACTOR_TASK2|RUNTIME3|ISLAND4|REQUEST5
KernelExternalOwnerPlanOrderV1|SURFACE_rank0|ACTOR_TASK_rank1|RUNTIME_rank2|ISLAND_rank3|REQUEST_rank4|present_ranks_compacted
KernelExternalOwnerPlanExtentV1|SURFACE_base_row_bytes896|ACTOR_TASK_base_row_bytes3670016|RUNTIME_base_row_bytes320|ISLAND_checked_row_minus4096_bytes8392704|REQUEST_checked_row_minus4096_bytes4198400
KernelExternalOwnerPlanTupleV1|each_entry_equals_raw_receipt_class_rank_base_bytes_mapping_generation_layout|receipt_generation_equals_lifecycle|set_digest_recomputed_before_post_root_syscall
KernelExternalOwnerProgressV1|96|8
0|abi_version|u32=1
4|progress_bytes|u32=96
8|lifecycle_generation|u64=1
16|external_plan_digest|bytes32
48|cursor|u32_0_to_entry_count
52|state|u32|NOT_BUILT0_FROZEN1_UNMAPPING2_RETRY3_COMPLETE4
56|last_errno|u32
60|unmap_count|u32_0_to_entry_count
64|snapshot_even_sequence|u64_nonzero_even
72|coordinator_main_tid|u64_zero_extend_authority_main_tid_u32
80|reserved_zero|bytes16
KernelExternalOwnerProgressInvariantV1|cursor_equals_unmap_count|FROZEN_cursor0_errno0|UNMAPPING_errno0|RETRY_errno_positive|COMPLETE_cursor_count_equal_entry_count_errno0|main_tid_high32_zero_exact_authority_equality
MemrtLifecycleEvidenceSequenceV1|initial0|first_stable2|writer_even_N_to_odd_N_plus1_mutate_hash_future_even_N_plus2_digest_release_then_sequence_N_plus2|reader_two_identical_full_even_snapshots_recomputed_hash|odd_stable_wrap_or_terminal_mismatch_fatal
MemrtLifecycleRetryV1|CLOCK_MONOTONIC_absolute30s_memrt_deadline_sampled_at_first_freeze|same_memrt_deadline_spans_freeze_Memory_external_control_seal_verified_REQUIRED_receipt_and_self_SIGSTOP_issuance|does_not_cover_controller_capture_or_post_CONT_child|pre_deadline_equals_post_deadline_no_extension|now_strictly_less_than_deadline|clock_regression_wrap_or_failure_fatal|pre_count_plus_post_count_max64_checked_before_retry|progress_never_resets|Memory_single_invocation_internal_batch256_max17_productive_batches_reseal_and_revalidate_after_each_batch_or_failure_no_BUSY|external_max5|receipt_write_and_read_EINTR_each_max8
MemrtLifecycleEvidencePrivacyV1|raw_plan_receipt_freeze_set_external_plan_addresses_content_IDs_TIDs_generations_local_0600_restricted_nonpromotable|public_only_digests_counts_verdict|leak_fixture_reject
MemrtControlSealProfileV1|runtime_control_seal_unconditional|EVIDENCE_REQUIRED_launch_requires_bound_memfd_receipt|ordinary_or_STANDALONE_explicit_DISABLED_sink_no_write_no_promotion_claim|sink_outside_memrt_control_page_ABI_owned_by_generated_coordinator_launch_envelope
MemrtControlSealReceiptV1|160|8|little_endian|no_self_digest
0|abi_version|u32=1
4|receipt_bytes|u32=160
8|lifecycle_generation|u64=1
16|memory_root_generation|u64=1
24|terminal_control|u64=0x000000000001000c_SEALED_NONE1
32|control_page_base|u64=exact_authority_page
40|control_page_extent|u64=4096
48|flags|u32=15_R_NX1_REHASHED2_NO_WRITABLE_ALIAS4_EVIDENCE_REQUIRED8
52|reserved_zero|u32
56|terminal_evidence_sequence|u64_nonzero_even_exact_final_authority_sequence
64|control_page_digest|bytes32_sha256_exact4096
96|evidence_page_extent_digest|bytes32_sha256_exact4096_including_zero_tail
128|plan_page_extent_digest|bytes32_sha256_exact528384_including_zero3008_tail
MemrtControlSealSinkControllerV2|REQUIRED_fresh_anonymous_current_UID_mode0600_regular_memfd_create_exact_MFD_ALLOW_SEALING_plus_MFD_CLOEXEC_effective_O_RDWR|reopen_distinct_O_RDONLY_CLOEXEC_same_inode|transfer_only_after_two_trace_receipts_in_bootstrap_rows0_and3|close_every_controller_O_RDWR_after_both_PREPARE_ACKs|bind_attempt_controller_PID_start_creator_TID_candidate_pidfd_start_and_exact_fd_dev_ino_uid_gid_mode_type_nlink_F_GETFD_F_GETFL_seals_size|initial_nlink0_size0_seals0|reject_O_APPEND_and_flags_except_enumerated_O_LARGEFILE|no_controller_writable_mmap|child_death_before_seal_fails_capture
MemrtControlSealSinkChildV2|no_sink_at_exec_or_before_two_trace_receipts|PREPARE_row0_stage_ge256_dup3_CLOEXEC_to_candidate198_initial_target_EBADF|after_both_ACK_and_COMMIT_dup3_198_to_private199_O_CLOEXEC_prove_same_raw_object_and_OFD_then_close198|one_lifecycle_FD_credit_outside_FdCapabilityRegistry_teardown|no_use_before_COMMIT_no_close_dup_remap_or_fd_reuse_until_terminal_checks|missing_wrong_REQUIRED_or_partial_transaction_fatal|DISABLED_immutable_no_fd198_or_fd199_no_promotion
MemrtControlSealSinkTerminalV1|refstat_same_identity|pwrite_exact160_offset0|require_size160|add_exact_WRITE_GROW_SHRINK_SEAL|F_GET_SEALS_exact|refstat_same_identity_size160|pread_exact160_byte_hash_match|write_and_read_each_EINTR_only_max8_recheck_same_memrt_absolute30s_deadline_and_monotonic_nonregression|partial_zero_expiry_identity_drift_writable_mmap_EBUSY_seal_drift_error_fatal70|retain_r15_WorkerLocal_WorkerBinding_main_handle_fd199_through_authenticated_CONT_and_first_post_CONT_revalidation_then_close_fd_once_revoke_exit|all_catchable_signals_including_SIGCONT_blocked_SIGCONT_excluded_from_signalfd_no_user_handler|controller_O_RDONLY_description_consumed_by_release_capture|no_path_lookup_allocation_callback_or_provider
MemrtControlSealNoAliasV1|receipt_flag_is_RTM_plus_closed_callsite_VMA_receipt_and_controller_no_mapping_claim_not_receipt_only_proof
MemrtControlSealBootstrapEnvelopeV1|2048|little_endian|header512|rows9x128_at512|zero1664_to2047|magic_T4CSBSP1|abi1|flags0x1f|candidate_count3_first0|worker_count6_first3|attempt_execution_candidate_trace_worker_trace_trace_pair_candidate_worker_controller_contract_table_source_tree_HEAD_digests|bootstrap_deadline_controller_PID_TID_sequences0_1|digest_domain_tetra.control-seal.bootstrap-envelope.v1_NUL
MemrtControlSealBootstrapRowV1|128|ordinal_recipient_target_role_access_raw_F_GETFL_raw_F_GETFD_initial_seals_terminal_seals_st_mode_st_uid_st_nlink_st_dev_st_ino_initial_size_terminal_min_terminal_max_object_identity32_policy_flags_reserved0|UINT32_MAX_UINT64_MAX_only_size_seal_NA|every_row_exact_flags_stat_or_socket_identity
MemrtControlSealBootstrapTableV1|row0_candidate198_sink_RW_0_160_seals0_15_policy0x11d|row1_candidate197_procdir_PATH_NA_policy0x010|row2_candidate196_send_seqpacket_PASSCRED_NA_policy0x0f0|row3_worker192_sink_reader_distinct_RO_0_160_seals0_15_policy0x01f|row4_worker193_ELF_RO_exact_size_policy0x014|row5_worker194_contract_RO_exact_size_policy0x014|row6_worker197_snapshot_writer_0_3178496_seals0_15_policy0x11c|row7_worker198_snapshot_receipt_writer_0_range1_65536_seals0_15_policy0x11c|row8_worker199_receive_seqpacket_PASSCRED_NA_policy0x0f0|policy_bits_same_object0_distinct_OFD1_content2_controller_RO3_close4_seqpacket5_passcred6_opposite7_exclusive8_upper_zero
MemrtControlSealBootstrapPrepareAckV1|128|magic_T4CSACK1|abi1|PREPARED|endpoint_role|rights3_or6|first0_or3|attempt32|envelope32|adopted_subset32|digest_domain_tetra.control-seal.bootstrap-prepare-ack.v1_NUL|candidate_then_worker_pair_order
MemrtControlSealBootstrapCommitV1|128|magic_T4CSCMT1|abi1|COMMIT|endpoint_mask3|counts3_6|attempt32|envelope32|prepare_ACK_pair32|both_ACKs_before_either_COMMIT|use_before_COMMIT_fatal
MemrtControlSealLaunchTopologyV3|controller_locks_exact_creator_OS_thread_through_join_reap|prelaunch_worker_and_candidate_with_immutable_image_plus_distinct_fd3_bootstrap_only|each_child_generic_trace_hello64_then_external_two_sample_receipt512_before_sensitive_capabilities|after_both_receipts_controller_creates_and_PASSCRED_binds_direct_pair_then_runs_9row_PREPARE_ACK_COMMIT|candidate_moves_sink_opens_and_directly_transfers_ordered_seven_read_only_procfs_descriptions|worker_adopts_and_credentialled_ACK_then_candidate_closes_sources_seals_receipt_self_stops|controller_WSTOPPED_then_one_CaptureWorkerStartV3_on_worker_fd3|creator_or_child_identity_drift_fatal
MemrtControlSealCaptureWorkerFdTableV3|fd3_authenticated_controller_bootstrap_until_one_activation_then_close|fd192_raw_receipt_distinct_RO|fd193_candidate_ELF_RO_mode0555|fd194_capture_contract_link_evidence_RO|fd197_snapshot_container_exclusive_RW_until_sealed|fd198_snapshot_receipt_exclusive_RW_until_sealed|fd199_direct_candidate_transfer_seqpacket_until_adoption_ACK|fd195_and196_EBADF|post_adoption_procdir200_mem201_maps202_203_stat204_status205_206|all_CLOEXEC_exact_access_identity|stage256_to262|no_in_place_rename|close_every_source_alias_channel_and_extra
MemrtControlSealCaptureWorkerActivationV3|512|fd3_one_data_seqpacket_no_rights_after_both_COMMIT_source_close_ACKv2_direct_EOF_WorkerProcReady_receipt_seal_self_stop_and_controller_WSTOPPED|one_recvmsg_PASSCRED_exact_controller_credentials_no_PEEK_TRUNC_CTRUNC_duplicate|magic_T4CSACT3|abi3|flags0x0f|proc_count7_passes2_reads11|attempt_generation_candidate_worker_controller_trace_pair_envelope_commit_proc_binding_proc_transfer_adoption_ACKv2_worker_ready_stop_contract_digests|capture_deadline_u64|sequence_u64_1|snapshot_binding32|zero16|digest_SHA256_domain_tetra.control-seal.capture-worker-start.v3_NUL_plus512|close_fd3_before_first_proc_read
MemrtControlSealCaptureWorkerV2|no_network_exec_fork_clone_signal_trace_process_vm_or_path_open_after_adoption|controller_only_timerfd_pidfds_CONT_KILL|statusA_stat_mapsA_mapsB_then_two_extent_passes_then_statusB|maps_byte_identical_max1048576_each|one_fixed65536_scratch|each_extent_pass_exact11_manifested_pread64_fd201_control4096_evidence4096_plan_eight65536_plus_final4096|passing_total_exact22_syscalls1073152bytes|kernel_fmode_bit30_and_old_mm_revocation_bit33_required|EINTR_short_zero_fault_identity_drift_or_retry_fatal|retain_maps_and_all_six_extent_images|close_fds200_to206_and_prove_close|worker_alone_fills_and_seals_container_and_successor_snapshot_receipt|controller_independent_replay_never_mutates_snapshot|separate_final_capture_receipt_after_clean_candidate_exit
MemrtControlSealSnapshotContainerV1|fd197_exact3178496|header_slot0_4096|magic_T4CSSNP1_at0|abi_u32_1_at8|header_bytes_u32_4096_at12|container_bytes_u64_3178496_at16|object_count_u32_9_at24|index_entry_bytes_u32_64_at28|attempt32_at32|execution32_at64|activation32_at96|capture_contract32_at128|candidate_ELF32_at160|zero192_to255|nine_rows256_to831|zero832_to4095|row_kind_u32_flags0_u32_offset_u64_slot_u64_logical_u64_sha256_32|slot1_MAPS1_4096_1048576_logical1to1048576|slot2_MAPS2_1052672_1048576_logical1to1048576|slot3_RAW_RECEIPT_2101248_4096_logical160|slot4_CONTROL1_2105344_4096_logical4096|slot5_EVIDENCE1_2109440_4096_logical4096|slot6_PLAN1_2113536_528384_logical528384|slot7_CONTROL2_2641920_4096_logical4096|slot8_EVIDENCE2_2646016_4096_logical4096|slot9_PLAN2_2650112_528384_logical528384|end3178496|all_unused_zero|whole_container_sha256|prezero_fill_full_pread_exact_WRITE_GROW_SHRINK_SEAL
MemrtControlSealSnapshotReceiptV3|fd198_worker_only_canonical_RFC8785_size1to65536|schema_tetra.v1.control-seal-snapshot-receipt.v3|status_snapshotted|promotion_false|bind_trace_pair_bootstrap_envelope_commit_worker_activation_proc_transfer_adoption_close_proof|exact_closed_keys_in_RTM_and_release_evidence|four_seals_full_pread|no_worker_exit_timer_CONT_or_candidate_exit_fact
MemrtControlSealCheckpointV1|after_receipt_seal_reread_require_task_count1_no_pending_SIGCONT_keep_r15_WorkerLocal_WorkerBinding_main_handle_fd199_then_self_tgkill_SIGSTOP_before_memrt_deadline|controller_initial_waitid_P_PIDFD_WSTOPPED_WNOWAIT_nonconsuming_exact_CLD_STOPPED_signal19_reauth_attempt_pidfd_start|worker_independent_current_ELF_PT_LOAD_and_two_maps_address_derivation_receipt_base_crosscheck_only|maps_exact_private_R_NX_extents4096_4096_528384_pairwise_no_overlap|NO_WRITABLE_ALIAS_maps_plus_same_commit_RTM_closed_mmap_mprotect_pkey_mremap_proc_mem_process_vm_writev_ptrace_callsites_seccomp_task_count1_process_closure|two_pass_hash_and_logical_plan_header_freeze_receipt_authority_replay|controller_timerfd_zero_then_waitid_WSTOPPED_WNOHANG_WNOWAIT_plus_proc_State_T_and_no_CONT_or_EXIT_then_consume_exact_stop_with_waitid_WSTOPPED_WNOHANG|pidfd_send_signal_candidate_SIGCONT_NULL_info_flags0_then_observe_exact_WCONTINUED
MemrtControlSealContinueAuthV2|SIGCONT_blocked_before_READY_and_no_pending_before_stop|post_tgkill_zero_timeout_rt_sigtimedwait_requires_SIGCONT_SI_USER_exact_bound_controller|first_pending_standard_siginfo_authoritative|premature_external_coalesced_missing_WCONTINUED_or_identity_mismatch_fatal|success_closes_retained_receipt_revalidates_kernel_dumpable_zero_revokes_identity_and_exits|no_trace_or_dumpability_mutation
MemrtControlSealCaptureDeadlineV2|distinct_CLOCK_MONOTONIC_absolute30s_timerfd_at_authenticated_WSTOPPED|timestamps_nondecreasing_causal_order|never_reset_extend_or_reuse_memrt_deadline|timeout_identity_fd_map_pread_hash_worker_CONT_or_exit_failure_kills_joins_reaps_cohort|no_environment_bypass_or_calibrated_fallback
MemrtControlSealRejectedV1|controller_only_stop|futex_eventfd|ptrace|core_dump
MemrtLifecycleAuthorityTailV1|before_claim_all_zero|freeze_sets_both_deadlines_last_clock_and_counts0|evidence_sequence0_until_FROZEN|last_status_OK_initial_and_after_progress|last_errno_positive_iff_OS_ERROR|even_sequence_scalars_equal_progress_snapshot
ObjectCapabilityUnionDigestV1|sha256_exact_final_union_header16_plus_count_times40_sorted_rows|no_file_padding_or_trailer|profile_freeze_configuration_copies_exact_equal
KernelExternalOwnerPostRootV1|ROOT_GONE_COORDINATOR1_release_full_control_CAS_to_EXTERNAL_TEARDOWN_COORDINATOR1_before_progress_or_syscall_even_entry_count0|generated_profile_same_coordinator_only|immutable_freeze_plan_progress_only|no_root_directory_runtime_row_dereference|ACTOR_TASK_before_RUNTIME|COMPLETE_stable_even_exact_counts_then_release_full_control_CAS_to_EVIDENCE_EVIDENCE1|same_retained_main_switches_role_no_second_thread|persist_then_two_identical_verified_snapshots_then_release_full_control_CAS_to_SEALED_NONE1|no_return_callback_public_completion_or_identity_clear_then_mprotect_whole_control_page_PROT_READ_once_rehash_control4096_evidence4096_plan_extent528384|EVIDENCE_REQUIRED_emit_seal_and_reread_bound_ControlSealReceipt_memfd|DISABLED_no_write|never_reopen|wrong_tuple_writer_generation_permission_digest_sink_or_skipped_state_fatal
KernelTicketFlagV1|REQUIRED_ZERO=0
TicketGenerationBindingV1|ACTIVATION_owner=ActorSlot_u64_descriptor=ticket_u32_handle=ticket_u32_preclaim=lifecycle_low48|BATCH_owner=domain_root_descriptor=job_header
WorkerLocalStateFlagV1|PARKING=1|MAINTENANCE_DUE=2|SHUTDOWN=4
WorkerHandoffActionV1|WAIT=1|RESCHEDULE=2|TERMINATE=3|TASK_COMPLETE=4
WorkerHandoffWaitV1|one_generic_WAIT_only|Actor_wait_authenticates_ActorSlot_waiter_kind_MAILBOX_or_TASK_JOIN_or_TASK_SCOPE_and_contiguous_ActorWaitTargetV1|Task_join_completion_word_arbitrates_and_embedded_component_is_resumed_owner_payload_only|coordinator_wait_authenticates_owner_row_wait_word_and_same_32_byte_target_shape|no_WAIT_SCOPE_action
RuntimeCloneV1|flags=0x01bd0f00|CLONE_VM_FS_FILES_SIGHAND_THREAD_SYSVSEM_SETTLS_PARENT_SETTID_CHILD_SETTID_CHILD_CLEARTID_UNTRACED
RuntimeCloneTLSV1|CPU_memrt=prepared_nonzero_base|CPU_Kernel_only=0|BLOCKING=0|REACTOR=0|auxiliary_CLONE_SETTLS_present_with_tls_argument_zero
RuntimeClone3V1|syscall435|clone_args_bytes88_all_zero_then_exact_fields|flags0x01bd0f00|pidfd0|child_tid_exact|parent_tid_exact|exit_signal0|stack_usable_base|stack_size_CPU2097152_aux262144|tls_prepared_memrt_or0|set_tid0|set_tid_size0|cgroup0|clone_untraced_required
RuntimeClone3ForbiddenV1|old_clone|zero_or_wrong_stack_size|stack_top_substitution|unmanifested_or_post_READY_clone3|class_swap|pthread_runtime_creation
RuntimeCloneTrampolineV1|first_call_free_RDSSP_derive_class_shadow_range_STATUS1_lock_mutation_EPERM_publish_exact_WorkerShadow_ACTIVE_NO_TOKEN|then_CPU_establish_r15_WorkerLocal_or_auxiliary_r15zero_FSzero|no_CALL_TLS_stack_protector_sanitizer_profiler_libc_runtime_allocator_Tetra_before_proof
ParkEpochV1|nonzero_nonwrapping_u64|wait=futex_waitv_low32_high32|overflow=exit_group_70
HandoffEpochV1|nonzero_nonwrapping_u64|overflow=exit_group_70
TicketKindV1|ACTIVATION=1|BATCH=2
TicketControlV1|kind|bits=0..15
TicketControlV1|state|bits=16..31
TicketControlV1|generation|bits=32..63|nonzero_nonwrapping
ActivationDescriptorContractV1|sha256=2e106eb6312326d155f77a8b6521c913c2db4c50cc7ab745447c078a85bc8141
ActivationTicketStateV1|UNBOUND=0|DORMANT=1|RESERVING=2|PUBLISHED=3|CLAIMED=4|RETIRED=5|BINDING=6|UNBINDING=7
ActivationTicketBindV1|UNBOUND_g_to_BINDING_g_full_control_CAS_then_write_domain_owner_digest_cancel_g0_descriptor_result_flags_zero_then_release_DORMANT_g
ActivationTicketTerminalReserveV1|first=0xffe00000|count=2097152|max_live_work_activations=1400000|ordinary_descriptor_forbidden
ActivationTicketUnbindV1|below_reserve:DORMANT_g_to_UNBINDING_g_verify_zero_clear_owner_cancel_next0_release_UNBOUND_next|in_reserve_closed:DORMANT_g_to_UNBINDING_g_verify_zero_clear_owner_cancel_g_SHUTDOWN_release_RETIRED_g
BatchTicketStateV1|FREE=16|PREPARED=17|PUBLISHED=18|RUNNING=19|COMPLETING=20|COMPLETED=21|CANCEL_REQUESTED=22|CANCELED=23|RETIRED=24
CapabilityFlag|SURFACE=0|ACTOR=1|BLOCKING_IO=2|REACTOR=3|MEMRT_COMPANION=4
DomainKindV1|SURFACE=1|ACTOR=2|BLOCKING_IO=3
SurfaceDomainFlagV1|IMMUTABLE_PLAN=1|COORDINATOR_LANE_ZERO=2|BOUNDED_SCRATCH=4
ActorDomainFlagV1|SAFEPOINTS_REQUIRED=1|MIGRATABLE=2|UNIQUE_TICKET=4
BlockingDomainFlagV1|PINNED_BUFFERS=1|REGULAR_FILE_ONLY=2|REACTOR_COMPLETION=4
WorkerKindV1|MAIN_CPU=1|HELPER_CPU=2
WorkerBindingStateV1|FREE=0|RESERVED=1|MEMRT_PREPARED=2|ACTIVE_UNPUBLISHED=3|READY=4|QUIESCING=5|DETACHED=6|JOINED=7|REVOKED=8
CancelReasonV1|USER=1|DOMAIN_CLOSE=2|SHUTDOWN=3|DEADLINE=4
EntryRangeV1|SURFACE=0x0001..0x0fff|ACTOR=0x1000..0x1fff|RESERVED=all_other
KernelReactorDescriptorV1|256|64
0|control|atomic_u64
8|operation_kind|u32
12|flags|u32
16|domain_handle|u64
24|actor_slot_ptr|u64
32|actor_generation|u64
40|node_epoch|u64
48|fd|i32
52|events|u32
56|deadline_ns|u64
64|owner_worker_handle|u64
72|pinned_buffer_ptr|u64
80|pinned_buffer_bytes|u64
88|result_ptr|u64
96|result_bytes|u64
104|operation_cookie|u64
112|pinned_lease_handle|u64
120|contract_digest|bytes32
152|payload_digest|bytes32
184|cancel_word|atomic_u64
192|fd_capability_handle|u64
200|ipc_session_handle|u64
208|ipc_staging_slot_handle|u64
216|ipc_packet_capacity|u64
224|ipc_packet_profile|u32
228|ipc_ancillary_profile|u32
232|ipc_control_capacity|u32
236|ipc_rights_policy|u32
240|transient_fd_lease_handle|u64
248|transfer_object_handle|u64
KernelReactorCompletionV1|128|64
0|control|atomic_u64
8|descriptor_handle|u64
16|status|i32
20|detail|u32
24|flags|u32
28|reserved_zero0|u32
32|completed_bytes|u64
40|operation_cookie|u64
48|actor_generation|u64
56|owner_worker_handle|u64
64|output_digest|bytes32
96|ipc_transfer_disposition|u32
100|ipc_ancillary_count|u32
104|ipc_session_handle|u64
112|transient_fd_lease_handle|u64
120|transfer_object_handle|u64
ActorShadowMapResultV1|32|8
0|shadow_base|u64
8|shadow_extent|u64_exact65536
16|map_instance_generation|u64_nonzero_exact_request
24|operation_cookie|u64_exact_request
NativeDescriptorControlV1|state|bits=0..7
NativeDescriptorControlV1|reserved_zero|bits=8..31
NativeDescriptorControlV1|generation|bits=32..63|nonzero_nonwrapping
NativeCompletionControlV1|state|bits=0..7
NativeCompletionControlV1|reserved_zero|bits=8..31
NativeCompletionControlV1|generation|bits=32..63|nonzero_nonwrapping
NativeDescriptorHandleV1|generation:u32<<32|slot_plus_one:u32
NativeCompletionStateV1|FREE=0|BUILDING=1|READY=2|CLAIMED=3|CONSUMED=4|RETIRED=5
ReactorDescriptorStateV1|FREE=0|RESERVED=1|ARMED=2|COMPLETING=3|COMPLETED=4|CANCELING=5|CANCELED=6|RETIRED=7|CANCEL_REQUESTED=8
ReactorOperationKindV1|SIGNAL=1|TIMER=2|NETWORK_READ=3|NETWORK_WRITE=4|FILE_WATCH=5|HOST_IPC_READ=6|HOST_IPC_WRITE=7|SHADOW_MAP=8|SHADOW_UNMAP=9
ReactorDescriptorFlagV1|NONE=0
ReactorCompletionFlagV1|CANCELLATION_OBSERVED=1|PARTIAL_RESULT=2
IpcPacketProfileV1|NONE=0|HANDSHAKE=1|SURFACE_CONTROL=2|SURFACE_BULK=3|ACTOR_LOCAL=4|LAUNCHER_CONTROL=5
IpcAncillaryProfileV1|NONE=0|RECEIVE_CREDENTIALS_ONLY=1|RECEIVE_CREDENTIALS_AT_MOST_ONE_FD=2|RECEIVE_EXACT_ONE_FD_ONLY=3|SEND_EXACT_ONE_FD=4
IpcRightsPolicyV1|FORBID=0|TRANSIENT_SEALED_DATA=1
IpcTransferDispositionV1|NONE=0|NOT_TRANSFERRED=1|TRANSFERRED_REMOTE_OWNED=2|OWNERSHIP_UNCERTAIN=3
ReactorContractDigestV1|sha256=e42ccc00bace28fe844ccff407c4bf6605845f7e457dc1977e3c4d28636662b2
KernelBlockingDescriptorV1|256|64
0|control|atomic_u64
8|operation_kind|u32
12|flags|u32
16|domain_handle|u64
24|actor_slot_ptr|u64
32|actor_generation|u64
40|scope_generation|u64
48|dirfd|i32
52|fd|i32
56|path_ptr|u64
64|path_bytes|u64
72|file_offset|u64
80|buffer_ptr|u64
88|buffer_bytes|u64
96|requested_bytes|u64
104|result_ptr|u64
112|result_bytes|u64
120|deadline_ns|u64
128|owner_worker_handle|u64
136|pinned_lease_handle|u64
144|operation_cookie|u64
152|contract_digest|bytes32
184|input_digest|bytes32
216|cancel_word|atomic_u64
224|dirfd_capability_handle|u64
232|fd_capability_handle|u64
240|reserved_zero1|bytes16
KernelBlockingCompletionV1|128|64
0|control|atomic_u64
8|descriptor_handle|u64
16|status|i32
20|flags|u32
24|positive_errno|u32
28|reserved_zero0|u32
32|completed_bytes|u64
40|result_value|i64
48|operation_cookie|u64
56|actor_generation|u64
64|owner_worker_handle|u64
72|result_digest|bytes32
104|reserved_zero1|bytes24
BlockingDescriptorStateV1|FREE=0|RESERVED=1|QUEUED=2|RUNNING=3|COMPLETING=4|COMPLETED=5|CANCEL_REQUESTED=6|CANCELED=7|RETIRED=8
BlockingOperationKindV1|OPENAT2=1|PREAD=2|PWRITE=3|FSYNC=4|FSTAT=5|CLOSE=6
BlockingFlagV1|NOFOLLOW=1|DIRECTORY_BENEATH=2|READ_ONLY=4|WRITE_EXISTING=8
BlockingCompletionFlagV1|CANCELLATION_OBSERVED=1|SYSCALL_ENTERED=2|PARTIAL_RESULT=4
BlockingContractDigestV1|sha256=b1546d3042ac825adb88ff193266b70c756acc7f195f8f119993f2dc48c29c0d
CancelWordV1|generation_bits=32..63|reason_bits=0..31|reason_zero_or_CancelReasonV1
FdCapabilityHandleV1|generation:u32<<32|slot_plus_one:u32|nonzero_nonwrapping
FdCapabilityRegistryV1|capacity=65536|record_size=64|record_align=64
FdCapabilityRecordV1|64|64
0|control|atomic_u64
8|raw_fd|i32
12|class|u32
16|access|u32
20|flags|u32
24|owner_domain_handle|u64
32|identity_digest|bytes32
FdCapabilityControlV1|state_bits=0..7|refs_bits=8..31|max_refs=32768|generation_bits=32..63
FdCapabilityStateV1|FREE=0|RESERVED=1|OPEN=2|CLOSING=3|REVOKED=4|RETIRED=5
FdCapabilityRefAcquireV1|full_control_CAS_OPEN_generation_p_to_OPEN_same_generation_p_plus_1|p_less_than_32768
FdCapabilityRefReleaseV1|full_control_CAS_OPEN_generation_p_to_OPEN_same_generation_p_minus_1|p_nonzero|after_CPU_completion_CONSUMED
FdCapabilityClosePrepareV1|full_control_CAS_OPEN_generation_0_to_CLOSING_same_generation_1_only|otherwise_INVALID_STATE_before_descriptor_publication
FdCapabilityCloseCancelV1|pre_syscall_CLOSING_generation_1_to_OPEN_same_generation_0_before_CANCELED_completion
FdCapabilityCloseReturnV1|every_Linux_close_return_CLOSING_generation_1_to_REVOKED_same_generation_1|never_retry_raw_fd
FdCapabilityRecycleV1|CPU_consumer_clears_registration_then_capability_then_REVOKED_generation_1_to_FREE_next_generation_0_or_RETIRED
FdCapabilityClassV1|DIRECTORY=1|REGULAR=2|STREAM=3|SEQPACKET=4|SIGNALFD=5|TIMERFD=6|INOTIFY=7|EVENTFD=8
FdCapabilityAccessV1|READ=1|WRITE=2|READ_WRITE=3
ReactorRegistrationHandleV1|generation:u32<<32|slot_plus_one:u32|nonzero_nonwrapping
ReactorRegistrationRegistryV1|capacity=65536|record_size=64|record_align=64|slot_equals_fd_capability_slot
ReactorRegistrationV1|64|64
0|control|atomic_u64
8|fd_capability_handle|u64
16|raw_fd|i32
20|current_mask|u32
24|read_descriptor_handle|atomic_u64
32|write_descriptor_handle|atomic_u64
40|read_mask|u32
44|write_mask|u32
48|event_token|u64
56|reserved_zero|bytes8
ReactorRegistrationControlV1|state_bits=0..3|attached_bits=4..5|reserved_zero_bits=6..31|generation_bits=32..63
ReactorRegistrationStateV1|FREE=0|BINDING=1|BOUND=2|UNBINDING=3|RETIRED=4
ReactorRegistrationAttachedV1|NONE=0|READ=1|WRITE=2|READ_WRITE=3
ReactorDirectionV1|READ=1|WRITE=2
ReactorDirectionReserveV1|after_fd_ref_acquire_CAS_exact_direction_handle_zero_to_descriptor_handle|occupied_returns_BUSY_and_rolls_back_before_publication
ReactorEventTokenV1|registration_generation:u32<<32|fd_capability_slot_plus_one:u32|epoll_data_u64_exact
ReactorRegistrationMaskV1|EPOLLONESHOT_ERR_HUP_or_exact_attached_direction_masks|one_ADD_first_direction|one_MOD_change_or_rearm|one_DEL_last_direction
FdAdmissionHandleV1|generation:u32<<32|slot_plus_one:u32|nonzero_nonwrapping
FdAdmissionRegistryV1|capacity=256|record_size=128|record_align=64
FdAdmissionRecordV1|128|64
0|control|atomic_u64
8|source_kind|u32
12|class|u32
16|access|u32
20|flags|u32
24|owner_domain_handle|u64
32|import_authority_handle|u64
40|source_sequence|u64
48|raw_fd|i32
52|reserved_zero0|u32
56|capability_handle|u64
64|identity_digest|bytes32
96|channel_binding_digest|bytes32
FdAdmissionControlV1|state_bits=0..7|reserved_zero_bits=8..31|generation_bits=32..63
FdAdmissionStateV1|FREE=0|RESERVED=1|VALIDATING=2|INSTALLING=3|INSTALLED=4|CONSUMED=5|RETIRED=6
FdAdmissionSourceV1|KERNEL_SIGNALFD=1|KERNEL_TIMERFD=2|KERNEL_INOTIFY=3|KERNEL_BOOTSTRAP_SEQPACKET=4|AUTHENTICATED_SCM_RIGHTS=5|KERNEL_EVENTFD=6
FdInternalSourceFlagV1|DEADLINE_CONTROL=1|DEADLINE_TIMER=2|mutually_exclusive|public_descriptor_forbidden
FdImportAuthorityHandleV1|generation:u32<<32|slot_plus_one:u32|nonzero_nonwrapping
FdImportAuthorityRegistryV1|capacity=16|record_size=128|record_align=64
FdImportAuthorityV1|128|64
0|control|atomic_u64
8|channel_capability_handle|u64
16|owner_domain_handle|u64
24|peer_pid|u32
28|peer_uid|u32
32|imported_count|atomic_u32
36|inflight_count|atomic_u32
40|max_imports|u32=64
44|allowed_classes|u32
48|peer_identity_digest|bytes32
80|channel_binding_digest|bytes32
112|next_sequence|atomic_u64
120|reserved_zero|bytes8
FdImportAuthorityControlV1|state_bits=0..7|reserved_zero_bits=8..31|generation_bits=32..63
FdImportAuthorityStateV1|FREE=0|AUTHENTICATING=1|AUTHENTICATED=2|REVOKING=3|REVOKED=4|RETIRED=5
FdImportAllowedClassV1|DIRECTORY=1|STREAM=2|SEQPACKET=4
FdImportProcessLimitV1|max_initial_imports=256|max_authorities=16|max_imports_per_authority=64|all_imports_before_READY
FdBootstrapEnvelopeV1|160|8
0|abi_version|u32=1
4|struct_bytes|u32=160
8|authority_handle|u64
16|sequence|u64
24|owner_domain_handle|u64
32|class|u32
36|access|u32
40|import_nonce|bytes32
72|peer_identity_digest|bytes32
104|channel_binding_digest|bytes32
136|reserved_zero|bytes24
FdCreationAuthorityV1|closed_Kernel_callsite_manifest_only|SIGNALFD_signalfd4_frozen_mask_SFD_NONBLOCK_CLOEXEC|TIMERFD_timerfd_create_CLOCK_MONOTONIC_TFD_NONBLOCK_CLOEXEC|INOTIFY_inotify_init1_IN_NONBLOCK_CLOEXEC|BOOTSTRAP_SEQPACKET_socketpair_NONBLOCK_CLOEXEC
FdCreatedIdentityV1|sha256_source_kind_static_callsite_id_capability_generation_owner_domain_class_access_exact_flags_creation_sequence_plus_SIGNAL_mask_digest_or_TIMER_clock_or_INOTIFY_zero_or_BOOTSTRAP_peer_manifest_digest|raw_fd_excluded
FdImportAuthenticationV1|Kernel_created_bootstrap_SEQPACKET|SO_PEERCRED_expected_pid_uid|pidfd_live|peer_executable_digest_manifest|challenge_nonce_channel_binding_digest
FdImportMessageV1|recvmsg_MSG_DONTWAIT_MSG_CMSG_CLOEXEC|exact_envelope_160|exact_one_SCM_RIGHTS_fd|no_other_cmsg|MSG_TRUNC_or_CTRUNC_reject_close
FdImportIdentityV1|sha256_authority_generation_channel_binding_sequence_import_nonce_class_access_owner_domain_plus_DIRECTORY_dev_ino_mode_or_SOCKET_so_cookie_type_peer
FdImportRevokeV1|AUTHENTICATED_to_REVOKING_full_control_CAS_blocks_new_sequence|wait_inflight_zero|release_channel_ref|REVOKED_before_READY
FdRawInjectionV1|source_descriptor_provider_argument_environment_unlisted_inherited_fd_dup_family_forbidden
TransientDataFdLeaseRegistryV1|capacity=24|record_size=128|record_align=64
TransientDataFdLeaseV1|128|64
0|control|atomic_u64
8|raw_fd|i32
12|subtype|u32
16|owner_domain_handle|u64
24|transfer_object_handle|u64
32|logical_bytes|u64
40|mapped_bytes|u64
48|content_digest|bytes32
80|policy_digest|bytes32
112|reserved_zero|bytes16
TransientDataFdStateV1|FREE=0|BUILDING=1|SEALED=2|SEND_RESERVED=3|SEND_ENTERED=4|REMOTE_OWNED=5|CLOSED=6|RETIRED=7
TransientDataFdSubtypeV1|SURFACE_FRAME=1|SURFACE_GPU=2
TransientDataFdLimitV1|total=24|surface_frame=8|surface_gpu=16|frame_remote_bytes=268435456|gpu_remote_bytes=268435456
TransientDataFdCreationAuthorityV1|generated_Kernel_text_manifest_only|memfd_create_MFD_ALLOW_SEALING_MFD_CLOEXEC|pre_reserve_subtype_count_bytes_fd_credit|never_general_fd_capability
ScopeRefV1|size=16|align=8|owner_major_row_ordinal_plus_one_u32_at0|reserved_zero_u32_at4|generation_u64_at8
ScopeRefOwnerMajorInvariantV1|flattened_ordinal_equals_owner_ordinal_times32_plus_owner_local_row|owner_ordinal_equals_flattened_ordinal_shift_right5|owner_local_row_equals_flattened_ordinal_and31|flattened_ordinal_is_address_only|no_shared_or_global_pool|no_free_list|no_cross_owner_reassignment
KernelScopeOperationBindingV1|size=64|align=64|count=33024|mapping_bytes=2113536
KernelScopeOperationBindingV1|0|control|atomic_u64
KernelScopeOperationBindingV1|8|descriptor_handle|u64
KernelScopeOperationBindingV1|16|operation_cookie|u64
KernelScopeOperationBindingV1|24|owner_generation|u64
KernelScopeOperationBindingV1|32|scope_ref|ScopeRefV1
KernelScopeOperationBindingV1|48|prev_handle|u64
KernelScopeOperationBindingV1|56|next_handle|u64
KernelScopeBindingControlV1|state_bits0_to7|reserved_zero_bits8_to15|generation_bits16_to63
KernelScopeBindingStateV1|FREE=0|BINDING=1|BOUND=2|COMPLETION_READY=3|CONSUMING=4|UNBINDING=5|RETIRED=6
KernelScopeBindingHandleV1|generation_u48_shift16_or_row_plus_one_u16|rows1_to33024
KernelScopeBindingRangeV1|reactor_rows0_to32767|blocking_rows32768_to33023
KernelScopeBindingOwnershipV1|CPU_reserve_receipt_bind_link_BOUND_then_prepared_submit
KernelScopeBindingOwnershipV1|auxiliary_Kernel_bytes_only|CPU_consume_unlink_release_receipt_then_reuse
KernelDeadlineServiceV1|size=548864|align=4096|owner_count=4097|one_timerfd_one_private_control_eventfd_two_internal_READ_registrations
KernelDeadlineInternalFdV1|eventfd2_0_EFD_NONBLOCK_EFD_CLOEXEC|timerfd_create_CLOCK_MONOTONIC_TFD_NONBLOCK_TFD_CLOEXEC|one_capability_each|one_internal_READ_registration_each|public_descriptor0|EPOLLIN_ERR_HUP_ONESHOT
KernelDeadlineServiceHeaderV1|size=4096|align=4096
KernelDeadlineServiceHeaderV1|0|control|atomic_u64
KernelDeadlineServiceHeaderV1|8|timerfd_capability_handle|u64
KernelDeadlineServiceHeaderV1|16|reactor_registration_handle|u64
KernelDeadlineServiceHeaderV1|24|heap_count|atomic_u32
KernelDeadlineServiceHeaderV1|28|reserved_zero0|u32
KernelDeadlineServiceHeaderV1|32|programmed_deadline_ns|atomic_u64
KernelDeadlineServiceHeaderV1|40|program_sequence|atomic_u64
KernelDeadlineServiceHeaderV1|48|dirty_scan_cursor|atomic_u32
KernelDeadlineServiceHeaderV1|52|ready_scan_cursor|atomic_u32
KernelDeadlineServiceHeaderV1|56|layout_digest|bytes32
KernelDeadlineServiceHeaderV1|88|dirty_bits|atomic_u64[65]
KernelDeadlineServiceHeaderV1|608|ready_bits|atomic_u64[65]
KernelDeadlineServiceHeaderV1|1128|control_eventfd_capability_handle|u64
KernelDeadlineServiceHeaderV1|1136|control_eventfd_registration_handle|u64
KernelDeadlineServiceHeaderV1|1144|control_eventfd_raw_fd|i32
KernelDeadlineServiceHeaderV1|1148|control_eventfd_flags|u32=0x00080800_EFD_NONBLOCK_or_EFD_CLOEXEC_no_SEMAPHORE
KernelDeadlineServiceHeaderV1|1152|backlog_flags|atomic_u32_DIRTY1_DUE2_READY4_SHUTDOWN8_other0
KernelDeadlineServiceHeaderV1|1156|reserved_zero2|u32
KernelDeadlineServiceHeaderV1|1160|eventfd_wake_sequence|atomic_u64_nonzero_nonwrapping
KernelDeadlineServiceHeaderV1|1168|eventfd_drain_sequence|atomic_u64_nonzero_nonwrapping
KernelDeadlineServiceHeaderV1|1176|ready_drain_control|atomic_u64_state8_worker8_generation48
KernelDeadlineServiceHeaderV1|1184|reserved_zero3|bytes2912
KernelDeadlineServiceControlV1|state_bits0_to7|reserved_zero_bits8_to15|generation_bits16_to63
KernelDeadlineServiceStateV1|UNINITIALIZED=0|INITIALIZING=1|READY=2|QUIESCING=3|QUIESCED=4|RETIRED=5
KernelDeadlineBacklogFlagsV1|DIRTY_REMAINS=1|DUE_REMAINS=2|READY_REMAINS=4|SHUTDOWN_DRAIN=8|other_bits_zero
KernelDeadlineReadyDrainControlV1|state_bits0_to7|worker_bits8_to15|generation_bits16_to63_nonzero_nonwrapping
KernelDeadlineReadyDrainStateV1|IDLE=0|DRAINING=1|RETIRED=2
KernelDeadlineOwnerNodeV1|size=128|align=64|count=4097|offset=4096
KernelDeadlineOwnerNodeV1|0|node_control|atomic_u64
KernelDeadlineOwnerNodeV1|8|desired_control|atomic_u64
KernelDeadlineOwnerNodeV1|16|desired0_owner_generation|atomic_u64
KernelDeadlineOwnerNodeV1|24|desired0_deadline_ns|atomic_u64
KernelDeadlineOwnerNodeV1|32|desired1_owner_generation|atomic_u64
KernelDeadlineOwnerNodeV1|40|desired1_deadline_ns|atomic_u64
KernelDeadlineOwnerNodeV1|48|applied_control|atomic_u64
KernelDeadlineOwnerNodeV1|56|applied_owner_generation|atomic_u64
KernelDeadlineOwnerNodeV1|64|applied_deadline_ns|atomic_u64
KernelDeadlineOwnerNodeV1|72|heap_index_plus_one|atomic_u32
KernelDeadlineOwnerNodeV1|76|reactor_state|atomic_u32
KernelDeadlineOwnerNodeV1|80|event_bits|atomic_u32
KernelDeadlineOwnerNodeV1|84|reserved_zero0|u32
KernelDeadlineOwnerNodeV1|88|completion_control|atomic_u64
KernelDeadlineOwnerNodeV1|96|completion_owner_generation|atomic_u64
KernelDeadlineOwnerNodeV1|104|completion_request_control|atomic_u64
KernelDeadlineOwnerNodeV1|112|completion_observed_now_ns|atomic_u64
KernelDeadlineOwnerNodeV1|120|bound_owner_generation|atomic_u64_nonzero_immutable_BOUND_through_consumed_QUIESCE_ACK|UNBOUND_zero|RETIRED_retains
KernelDeadlineNodeControlV1|state_bits0_to7|epoch_bits8_to63_nonzero_nonwrapping
KernelDeadlineNodeStateV1|UNBOUND=0|BINDING=1|BOUND=2|QUIESCING=3|QUIESCED=4|RETIRED=5
KernelDeadlineDesiredControlV1|selector_bit0|armed_bit1|request_sequence_bits2_to63_nonzero_nonwrapping
KernelDeadlineReactorStateV1|OUT=0|HEAP=1|FIRED=2
KernelDeadlineEventBitsV1|QUIESCE_ACK=1|FIRED=2|CONSUMED_ACK=4|other_bits_zero
KernelDeadlineCompletionControlV1|state_bits0_to7|reserved_zero_bits8_to15|generation_bits16_to63
KernelDeadlineCompletionStateV1|EMPTY=0|BUILDING=1|READY=2|CLAIMED=3|CONSUMED=4|RETIRED=5
KernelDeadlineHeapV1|offset=528512|storage_entries=4112|active_capacity=4097|entry=u32_owner_ordinal
KernelDeadlineHeapV1|bytes=16448|padding_entries4097_to4111_zero|height13|max_update_comparisons25
KernelDeadlineServiceTailV1|offset=544960|bytes=3904|required_zero
KernelDeadlineBitmapV1|words=65|last_word_only_bit0_valid_every_load_RMW|apply64_and_fire64_separate|due_fire_first|max_productive_fire_quanta65
KernelDeadlineCandidateV1|per_owner_scope32_plus_wait1|max33|equal_scope_order_local_index
KernelDeadlineCandidateOrderV1|supervisor_child_stop_first|scope_local_index_ascending|other_active_wait_last
KernelDeadlineHeapKeyV1|deadline_ns_then_owner_ordinal|absolute_CLOCK_MONOTONIC
KernelDeadlineServiceOwnershipV1|sole_reactor_heap_timerfd_writer|CPU_owner_candidate_and_completion_consumer
KernelDeadlineServiceOwnershipV1|no_scope_pointer|no_public_descriptor|no_second_thread_reactor_waiter_ticket
KernelDeadlineOwnerPublishV1|acquire_BOUND_epoch_owner_generation|process_elapsed_locally|fill_inactive_atomic_pair_then_release_desired_control_selector_armed_checked_sequence
KernelDeadlineDirtyPublishV1|release_fetch_or_owner_bit|zero_to_one_writes_existing_nonblocking_control_eventfd|EAGAIN_only_if_saturated_readable_and_dirty_durable
KernelDeadlineDirtySelectV1|at_most64_lowest_bits|one_old_equals_acq_rel_fetch_and_not_selected_per_word|process_old_and_selected|no_CAS_spin_whole_exchange_or_unselected_clear
KernelDeadlineStableReadV1|acquire_node_and_desired_control_then_atomic_selected_pair_then_acquire_recheck_both|mismatch_re_set_dirty_no_apply
KernelDeadlineApplyV1|sole_reactor_insert_update_remove_heap_and_reverse_index|release_applied_tuple|final_desired_recheck_re_sets_dirty_if_newer
KernelDeadlineApplyV1|selected_FIRED_BUILDING_READY_CLAIMED_CONSUMED_before_ACK_re_set_dirty_no_apply
KernelDeadlineNoSleepV1|after_quantum_or_control_eventfd_read_acquire_scan65_and_fresh_now_vs_heap_min|dirty_or_due_forbids_epoll|at_most_one_other_ready_class_then_next_deadline_quantum
KernelDeadlineQuantumV1|fresh_now_fire_due_max64_then_apply_dirty_max64_then_resample_and_use_remaining_fire_budget|equal4097_close_at_most65_productive_fire_quanta
KernelDeadlineTimerV1|one_nonblocking_CLOCK_MONOTONIC_timerfd|TFD_TIMER_ABSTIME_once_per_quantum_to_heap_min_or_disarm|read_exact8
KernelDeadlineTimerFailureV1|short_or_zero_read_fatal|EAGAIN_only_stale_epoll_after_same_reactor_reprogram_or_disarm_no_completion|settime_failure_fatal_no_fallback
KernelDeadlineFireV1|EMPTY_full_word_CAS_BUILDING|remove_heap_fill_owner_generation_applied_request_observed_now|release_READY_then_FIRED_then_ready_bit
KernelDeadlineReadyDeliveryV1|old_equals_ready_fetch_and_not_owner_bit_acq_rel|old_bit1_sole_delivery_winner|old_bit0_no_event_ticket_park_or_wake
KernelDeadlineReadyDeliveryV1|winner_acquire_event_node_owner_then_recheck|FIRED_existing_one_ticket_or_running_latch|coordinator_one_park_epoch_no_ticket|illegal_event_fail_stop_retained
KernelDeadlineReadyDeliveryV1|legal_exact_FIRED_with_completion_READY_node_BOUND_or_QUIESCING|or_exact_QUIESCE_ACK_with_node_QUIESCED|CONSUMED_ACK_never_delivery
KernelDeadlineConsumeV1|revalidate_node_owner_generations_rescan_current_sources_source_first_cause_CAS|release_CONSUMED_then_release_OR_CONSUMED_ACK_then_publish_next_minimum_dirty_wake
KernelDeadlineReactorAckV1|validate_same_fired_completion_owner_generations|clear_exact_FIRED_and_CONSUMED_ACK_preserve_QUIESCE_ACK|OUT_then_next_generation_EMPTY_before_queued_apply
KernelDeadlineQuiesceAckV1|BOUND_to_QUIESCING_then_reserved_final_disarm|preserve_inflight_FIRE|terminal_zero_proof_then_reactor_release_CAS_QUIESCED
KernelDeadlineQuiesceAckV1|reactor_after_QUIESCED_release_ACK_then_ready_as_final_generation_writes|never_touch_node_again_until_future_BINDING
KernelDeadlineQuiesceConsumeV1|returned_old_ready_winner_clear_ACK_reauth_QUIESCED_owner_generation_clear_payload|QUIESCED_e_to_UNBOUND_e_plus1_or_RETIRED_e
KernelDeadlineBindV1|slot_generation_and_Memory_pair_before_execution_identity|UNBOUND_to_BINDING_fill_zero_disarmed_owner_tuple_then_release_BOUND
KernelDeadlineUnbindV1|close_admission_set_QUIESCING_then_publish_reserved_disarm_dirty|reactor_QUIESCED_handoff|dirty_against_QUIESCED_CORRUPT
KernelDeadlineGenerationV1|request62_ordinary_through_MAX_minus1|at_MAX_minus1_reject_next_arm_RESOURCE_LIMIT|MAX_final_disarm_only
KernelDeadlineGenerationV1|completion_final_generation_after_CONSUMED_ACK_to_RETIRED_no_next_EMPTY|node_epoch_RETIRED_only_after_QUIESCED
KernelDeadlineGenerationV1|no_wrap_same_generation_reuse_or_namespace_substitution|Actor_Task_slot_retires|coordinator_exhaustion_fatal_mappings_live
KernelDeadlineShutdownV1|close_admission_keep_CPU_scheduling_live|all4097_disarm_QUIESCING|drain_dirty_heap_completion_FIRE_ACK|prove_nodes_bitmaps_heap_zero
KernelDeadlineShutdownV1|four_sweeps_pending_FIRE_then_FIRE_ACK_then_terminal_disarm_apply_then_QUIESCE_ACK|each_ceil4097_div64_equals65|max260_productive_deadline_quanta_plus_bounded_CPU_delivery
KernelDeadlineShutdownV1|calibration_must_prove_existing_5s_bound|no_one_sweep_or_hard_realtime_claim
KernelDeadlineShutdownV1|sole_reactor_disarm_unregister_close_timerfd_once_before_join|deadline_failure_retains_mappings_no_fabricated_ACK_force_unbind_or_fallback
ExecStatusV1|OK=0|INVALID_ARGUMENT=1|INVALID_STATE=2|STALE_HANDLE=3|RESOURCE_EXHAUSTED=4|CANCELED=5|DEADLINE_EXCEEDED=6|DOMAIN_CLOSED=7|WORKER_FAILED=8|OS_ERROR=9|ABI_MISMATCH=10|CORRUPT=11|UNSUPPORTED=12|BUSY=13
ExecResultDetailV1|positive_errno_iff_OS_ERROR|zero_otherwise
```
<!-- TETRA-AUTHORITY-DIGEST-V1
entry_id=24c957f1a83845b72a54fa07d8614878097078ac8bf23587f9f69e3cc8673228
payload_sha256=1ef6d8dda30c488d5e88339bba8268368f541f5add95f67d6d86d71f503cd9f0
-->

The layout SHA-256 is
`1ef6d8dda30c488d5e88339bba8268368f541f5add95f67d6d86d71f503cd9f0`.

The physical ABI preimage is:

```text
tetra.exec.physical-abi.v1
target=linux-x64-sysv
endian=little
pointer_bits=64
slot_bits=64
parameters=rdi,rsi,rdx,rcx,r8,r9;arg7plus=[rsp+8+8*n]
returns=u64:rax;status=rax.low32;rax.high32=zero
caller_saved=rax,rcx,rdx,rsi,rdi,r8,r9,r10,r11
callee_saved=rbx,rbp,r12,r13,r14,r15
fs_base=unchanged
direction_flag=clear-on-entry-and-return
caller_rsp_mod16_before_call=0
callee_rsp_mod16_on_entry=8
red_zone=forbidden-in-runtime
worker_local_register=r15
```
<!-- TETRA-AUTHORITY-DIGEST-V1
entry_id=352d8a11edd436d2078e777023818553e64950073c3e35b77ff7dc4c1573c642
payload_sha256=2c7a565cd2efc4fd7989767fd456af2337f784bac03204f508826162eb5f9e71
-->

Its SHA-256 is
`2c7a565cd2efc4fd7989767fd456af2337f784bac03204f508826162eb5f9e71`.
The combined preimage is:

```text
tetra.exec.contract.v1
provider|e2d69892a1f9e6142e5de7ae5329fc8c36f8cdb312a0c26ca9a457efed97d6c2
native_io_provider|651f2055478dd0bf365a886b299b4a914260eb64284daa7ecf7b73f363fc7008
layout|878db85fd3656e80a0897caab6d6f5ead19f6ff4580d351fba5f8e34e1cdf4cf
consumer|6df70829c0427e4458e64a671d4f251b05692d3b9a7eb7116a6ae78604093edc
physical_abi|2c7a565cd2efc4fd7989767fd456af2337f784bac03204f508826162eb5f9e71
blocking_contract|b1546d3042ac825adb88ff193266b70c756acc7f195f8f119993f2dc48c29c0d
reactor_contract|e42ccc00bace28fe844ccff407c4bf6605845f7e457dc1977e3c4d28636662b2
```
<!-- TETRA-AUTHORITY-DIGEST-V1
entry_id=a21a6b9abcc00eb784b0ad8ac48a0f96810018549122538299f8433a5f156911
payload_sha256=377b5544bbb6d24e6ff783af57a438a0f72bd1795239c4cffea7d0d2bb5f03af
-->

Its SHA-256 is
`377b5544bbb6d24e6ff783af57a438a0f72bd1795239c4cffea7d0d2bb5f03af`.

Every consumer object contains a 208-byte, 16-aligned
`.note.tetra.exec.v1`: ABI version, bytes 208, target ID 1 and endian marker at
offsets 0, 4, 8 and 12; provider, layout, dispatch, physical, combined and
program-dispatch-registry digests at offsets 16, 48, 80, 112, 144 and 176.
Offset 176 always contains the SHA-256 of that program's concrete registry
bytes. It never contains a static grammar digest, placeholder/template digest,
all-zero sentinel or another program's registry digest.

The static format authority is the following distinct canonical grammar
identity. These are exact UTF-8 bytes with LF endings and a final LF; they are
not a concrete program registry and contain no program row:

```text
tetra.exec.program-dispatch-registry.grammar.v1
encoding|UTF-8_LF_final_LF_no_CR
concrete_header|tetra.exec.program-dispatch-registry.v1
count_row|literal_entry_count_then_pipe_then_u32_decimal
entry_row|literal_entry_then_pipe_hex8_pipe_domain_kind_pipe_sha256_pipe_lane_policy
u32_decimal|0_or_nonzero_digit_then_digits|range0_to4294967295|no_leading_zero
hex8|exactly8_lowercase_hex_digits
domain_kind|SURFACE=1|ACTOR=2
sha256|exactly64_lowercase_hex_digits
lane_policy|lanes=1|lanes=2|lanes=3|lanes=4
row_count|exactly_entry_count
row_order|strict_unsigned_entry_id_ascending|duplicate_forbidden
surface_lane|1_to4
actor_lane|1
```
<!-- TETRA-AUTHORITY-DIGEST-V1
entry_id=84641b03543ab371cdd8f94abffc7c8d9c54242aae53b3f3ce3a96cbf911fcc2
payload_sha256=cec57cc71f8110cc60edb2f96cc19b948ea53be01706beac80c2c2b8411dfa89
-->

The grammar SHA-256 is
`cec57cc71f8110cc60edb2f96cc19b948ea53be01706beac80c2c2b8411dfa89`.
A concrete
registry starts with the exact concrete header, then one count row and exactly
that many real entry rows encoded by the grammar. It contains no grammar names,
metavariables or angle-bracket fields. Entry rows are sorted by numeric ID.
The linker constructs and hashes concrete bytes only after the complete program
entry set is known; runtime reserializes and rehashes those same rows before
dispatch publication. Missing, duplicate, unsorted, reserved-range,
malformed-policy or descriptor-mismatched rows reject before execution identity
publication. The grammar digest proves format version only and can never satisfy
the note's offset-176 per-program comparison.
Link selection compares every component; WorkerBinding repeats the combined
digest. Any signature, field, enum, target, entry or descriptor drift is
`ABI_MISMATCH` before descriptor access.

## 9. Status and failure contract

Stable statuses:

| Value | Name | Meaning |
| ---: | --- | --- |
| 0 | `OK` | operation completed |
| 1 | `INVALID_ARGUMENT` | malformed value or reserved bit |
| 2 | `INVALID_STATE` | legal handle in the wrong lifecycle state |
| 3 | `STALE_HANDLE` | generation mismatch before payload access |
| 4 | `RESOURCE_EXHAUSTED` | fixed capacity reached |
| 5 | `CANCELED` | exact ticket generation canceled |
| 6 | `DEADLINE_EXCEEDED` | host deadline elapsed |
| 7 | `DOMAIN_CLOSED` | admission is closed |
| 8 | `WORKER_FAILED` | failure before READY or deterministic degradation |
| 9 | `OS_ERROR` | detail contains positive errno |
| 10 | `ABI_MISMATCH` | provider/layout/digest mismatch |
| 11 | `CORRUPT` | authenticated internal invariant failed |
| 12 | `UNSUPPORTED` | domain/entry not implemented for the target |
| 13 | `BUSY` | generated Kernel wrapper retains pre-freeze cleanup ownership |

Invalid input and capacity failure occur before publication. Failure after
publication cancels the exact ticket generation and joins every started lane.
`BUSY` is emitted only to the generated Kernel shutdown wrapper for bounded
pre-FROZEN cleanup of its current private attempt and never crosses the
source-language or embedding ABI. Its upper RAX half is zero and the provider
returns no detail payload. The Memory shutdown symbol and the post-root
external teardown never return `BUSY`. A caller that cannot authenticate the
same Kernel attempt sees `INVALID_STATE`, not `BUSY`.
Surface failure cancels the host frame and forces a full next-frame rebuild.
Actor failure returns a typed runtime failure or terminates the affected Actor
according to its supervision contract; identity corruption remains process
fatal.

Fatal Kernel corruption writes one fixed ASCII line to fd2 with a raw syscall
and calls `exit_group(70)`. It does not allocate, format dynamic data or attempt
unsafe rollback.

## 10. Memory ordering and parking

- Coordinator writes descriptor/lane payload, then release-publishes READY.
- Worker acquire-loads READY before reading payload.
- Lane `PENDING -> RUNNING` uses successful `acq_rel` CAS; a failed CAS has
  acquire semantics.
- Worker writes results before release-storing DONE.
- Join acquire-loads DONE before reading result bytes.
- `first_error` uses `acq_rel` CAS and keeps the lowest lane ID observed by the
  coordinator after join.
- Cancel, stop-admission and domain close are release stores consumed by
  acquire loads.

`WorkerRunnablePredicateV1` is the OR of the worker's Actor deque, the global
Actor injection queue, every admitted Surface-domain ready bit, the Surface
lane-zero coordinator queue, auxiliary completion queue, cancellation/cleanup
control queue, `MAINTENANCE_DUE` and `SHUTDOWN`/QUIESCING control state.

An owner-local false-to-true transition release-increments that bound worker's
complete `park_epoch` and wakes it. A transition of global Actor injection,
Surface-ready, auxiliary-completion or control work release-exchanges the
Kernel-owned `parking_mask` with zero, then release-increments and wakes every
worker whose bit was returned, in ascending handle-slot order. The operation is
bounded by 64 and cannot create a second selection policy. QUIESCING/SHUTDOWN
wakes all live CPU workers in ascending handle-slot order whether or not their
parking bit is visible. Ready work that predates parking remains visible through
the acquire predicate and cannot depend on a later submission.

Lost-wakeup-safe park protocol:

1. acquire-check the complete `WorkerRunnablePredicateV1`;
2. acquire-snapshot the complete `park_epoch` and split it into low/high words;
3. release-set PARKING and release-OR the worker's unique `parking_mask` bit;
4. acquire-recheck that same predicate, sequence and shutdown generation;
5. if any changed, release-clear the bit and PARKING, then dispatch or retry;
6. otherwise call `futex_waitv` on both words with the exact snapshots;
7. after any return, release-clear the bit and PARKING before another check.

If a global producer exchanges the mask before step 3, the step-4 predicate
recheck observes its published work. If it exchanges after step 3, it owns and
wakes the published bit. This two-case proof closes the exchange/publication
race. A targeted producer uses the same release-publication-before-epoch order.

`EINTR`, `EAGAIN` and spurious wakeups repeat the checks. `EFAULT`, `EINVAL` or
an invalid futex address is fatal corruption. `ENOSYS` is a pre-READY target
capability failure. Idle workers make no polling syscalls and consume no
periodic timer wakeups.

## 11. Lifecycle

Kernel lifecycle is `UNINITIALIZED -> INITIALIZING -> READY -> QUIESCING ->
SHUTDOWN`. Initialization failure before publication returns a stable status and
cleans only records known not to be ACTIVE. There is no second initialization.

### 11.1 Bootstrap

1. Consume V1-041S: require native `_start` SHSTK receipt, exact selected-input
   ELF closure, the fixed 8,192-byte WorkerShadow mapping with row 0
   ACTIVE_NO_TOKEN, signal/ptrace containment and pre-Kernel seccomp role
   policy.
2. Validate provider/consumer/layout digests, the linker-emitted lifecycle
   profile and `ExecConfigV1`.
3. Initialize allocation-free Kernel registry state and probe topology.
4. Reserve physical ID 1, one `MAIN_CPU` handle, `WorkerBindingV1` and
   `WorkerLocalV1`; keep the row RESERVED and unpublished with memrt fields zero.
5. Bind WorkerLocal offsets 176/184 to fixed WorkerShadow row 0 and its exact
   nonzero generation.
6. If memrt is selected, the generated coordinator claims lifecycle generation
   1, publishes the exact bootstrap identity and initializes the process root
   without attaching main.
7. Bind main with those same records in the exact order from
   `execution_kernel_memrt_binding_v1.md`; no second handle, ID or identity
   rewrite occurs.
8. Start every helper class enabled by `ExecConfigV1` through exact clone3 and
   fixed WorkerShadow rows. Helper physical IDs are
   the exact unique values 2 through `P_live`.
9. Acquire-consume every helper activation and SSP/FS/r15 result.
10. While every task still has the identical inherited bootstrap tree, install
    the common no-new-thread TSYNC successor. Then install and acknowledge each
    auxiliary role child and install the coordinator child last, exactly as
    section 6 specifies. Validate every receipt and the clone/map-shadow
    lifecycle-site manifest.
11. Publish READY only after all identity, signal and SHSTK invariants pass.
12. Enter user main.

If memrt initialization fails, memrt first reverses all unpublished Memory
resources without publishing `INIT_ABORTED`. The same generated coordinator then
revokes the unpublished Kernel row, records the stable status and errno, and
release-publishes `INIT_ABORTED/NONE/1` last. Authority profile, main TID and the
numeric handle remain unchanged as terminal evidence; storage is zero and no
second initialization is possible.

### 11.2 CPU helper activation

1. Reserve an unpublished binding and unique physical ID.
2. Allocate guarded normal stack, reserve the fixed CPU WorkerShadow row and
   optional prepared memrt TLS.
3. clone3 with exact 88-byte args, clear-tid join, class size and explicit TLS.
4. Child call-free proves SSP/status/lock and publishes its exact shadow row.
5. Child sets r15 and validates WorkerLocal, shadow binding and optional FS;
   memrt acquire-validates the complete PREPARED control and full-word CASes
   exactly `PREPARED(g) -> ACTIVE(g)`.
6. Child release-publishes READY only after ACTIVE, or an exact pre-READY
   failure state.
7. Parent acquire-consumes the state and either admits or joins the child.

A clone failure before shared publication reduces available helper capacity.
The same initialization attempt does not retry or change semantics. Failure or
death after ACTIVE identity but before an authenticated detach is process fatal.
READY workers are never replaced in v1.

### 11.3 Shutdown

Only the generated coordinator entry wrapper owns shutdown progress. In a
combined binary it is the retained physical-ID-1 `MAIN_CPU`; Kernel does not
claim a separate lifecycle authority. Its one public `shutdown()` invocation
uses lifecycle generation 1. Only before Memrt authority leaves exact
`ACTIVE/NONE/1` may a `BUSY` result preserve that generation plus Kernel
lifecycle and WorkerBinding QUIESCING through closes, detaches and final trim.
The result is an internal yield, not a second public call. Worker one
switches from its caller continuation to
`WorkerLocalV1.scheduler_rsp` before the same wrapper resumes the private
provider entry. It acquire-checks the full
`WorkerRunnablePredicateV1`; while CPU work exists it executes exactly one
bounded completion, Actor-cleanup, Surface-control or memrt-maintenance unit,
then resumes shutdown with the same attempt. It never resumes user Actor code
or recursively enters a caller stack during QUIESCING.

Only when the CPU predicate is false and progress is owned by the reactor or a
blocking worker may the wrapper snapshot the completion sequence, recheck the
predicate and futex-wait. An auxiliary completion increments that sequence and
wakes it. Thus `P=1` retains CPU progress and cannot sleep while cleanup,
control completion or maintenance is runnable. Before external freeze, the
existing nonblocking scheduler/maintenance stage keeps its five-second bound and
the blocking-I/O stage keeps its independent 30-second bound. At first freeze,
the shared lifecycle authority starts a new exact 30-second absolute deadline
for all pre- and post-root unmap work and a combined maximum of 64 failures.
Exhaustion writes the fixed diagnostic and invokes `exit_group(70)`. A general
embedding retry API is not part of v1.

1. release-close external, root-scope and new user admission;
2. cancel and join every Surface generation, then close Host/GPU admission;
3. set Actor root CANCEL and TERMINAL_OWED intent while keeping ActorDomain,
   system lanes and CPU scheduling alive;
4. stop network, timer, watch and file admission; cancel reactor/blocking
   descriptors but preserve completion owners, pins, memrt and buffers;
5. keep CPU workers dispatching auxiliary completions and Actor terminal turns
   while reactor and blocking workers drain;
6. acquire-join the reactor and blocking workers only after zero descriptors,
   completions and pins; a 30-second blocking quiescence timeout writes the
   fixed diagnostic and calls `exit_group(70)` without teardown;
7. schedule one generation-checked cleanup activation for every WAITING or
   otherwise nonrunning Actor and run until registry, system lanes, relations,
   mailboxes and owned resources are zero;
8. close Actor, Surface and Blocking domains in that order;
9. run bounded memrt maintenance on each CPU worker;
10. have each CPU helper close remote admission `OPEN -> CLOSING`, prove zero
    work and publishers, retain its
    absolute memrt TLS base, restore FS to zero, full-word CAS only
    `[retained_memrt_tls_base+56]` from `ACTIVE(g)` to `DETACHED(g)`, publish
    route REVOKED without any post-CAS slot access, clear r15 and exit;
11. acquire-join helper clear-tid words, then retire helper bindings/handles;
    retain
    the main handle, `WorkerBindingV1`, `WorkerLocalV1`, scheduler stack and
    `r15 == WorkerLocalV1.self` in Kernel/WorkerBinding QUIESCING while Memrt
    authority remains exact `ACTIVE/NONE/1`;
12. retained physical-ID-1 main consumes
    `TD-008C-ACTOR-TERMINAL-PROOF-V1` and P187's cross-contract handoff. As sole
    syscall owner it authenticates, freezes and scans the Actor shadow sidecar,
    performs one raw `munmap`, and only after success publishes UNMAPPED2 last,
    finalizes/rechecks the receipt, releases the exact charge, publishes
    CHARGE_RELEASED and then the dependent group. It repeats the same
    success-only receipt/charge/group sequence for the five Actor child
    mappings in frozen rank order. Error or crash is fail-stop with no retry,
    valid receipt, charge release or group. Actor never reads or copies memrt
    offset 56;
13. close every remaining nonprocess Memory domain, then main drains bounded maintenance,
    closes route admission `OPEN -> CLOSING`, retains the absolute memrt TLS
    base, restores
    the captured pre-attach FS and full-word CASes only
    `[retained_memrt_tls_base+56]` from `ACTIVE(g)` to `DETACHED(g)`; only then
    publish route REVOKED with no post-CAS slot access, retire the main binding
    and retain the authenticated Kernel main identity outside memrt TLS;
14. acquire-join every external producer and prove the coordinator is the sole
    retained process thread with generated-call admission closed;
15. from exact Memrt `ACTIVE/NONE/1`, call `__tetra_memory_trim_v2` exactly once
    and require packed `OK` with detail zero; acquire-prove the retained process
    domain exact `OPEN` with `operation_pins`, `live_blocks`,
    `live_logical_bytes`, `remote_pending`, `child_count`, `requested_bytes` and
    `usable_bytes` zero and its allocator authority exact `ACTIVE` with matching
    handle/provider/ABI/digest; every nonprocess row exact `UNUSED`, `CLOSED` or
    `RETIRED` with those counters zero and its authority exact `EMPTY`, `REVOKED`
    or `RETIRED`; directory exact
    `ACTIVE(g, operation_count=0)`; root `worker_count`, `live_count`,
    `live_logical_bytes`, `remote_count`, `remote_logical_bytes`,
    `nonprocess_domain_count`, `cached_virtual_bytes` and
    `cached_mapping_count` zero; every cache metadata row FREE/unmapped, every
    route revoked, every lane empty and every cache counter/byte zero; any
    Island reserved/retained mapping count equals the stage-0 row count, both
    virtual-byte counters equal its checked length sum, and stage-0 is a unique
    nonzero-sequence bijection over RETAINED owners. Any mismatch is fatal
    before an authority transition, and trim is never called again;
16. release-CAS Memrt authority to `QUIESCING/COORDINATOR/1`, then call hidden
    no-argument `__tetra_memrt_freeze_teardown_plan_v5` exactly once. It
    authenticates all fixed symbols and VMAs, preflights the final-trim
    predicate, CASes directory `ACTIVE(g,0) -> QUIESCING(g,0)`, CASes root
    `ACTIVE -> QUIESCING`, and revalidates. It samples `CLOCK_MONOTONIC` once,
    checked-adds 30 seconds, initializes both deadlines and all retry/progress
    fields, release-CASes to `FREEZING/COORDINATOR/1`, builds ManifestV5 and
    PlanV5, seals the whole plan extent R--/NX, rehashes it, writes the fixed
    receipt, and returns `OK/0`. Any mismatch, reentry or failure exits 70 with
    no rollback, retry or second call;
17. recompute the receipt, configuration and plan; protect complete dedicated
    owner VMAs read-only, run fixed-rank no-allocation scans and child proofs,
    write the freeze set at evidence offset 128 and external plan at offset 960,
    then verify the evidence tail and no-alias invariant. Seal the whole
    evidence page R--/NX exactly once, rehash all three records, publish the
    first authenticated FROZEN snapshot through evidence sequence
    `0 -> 1 -> 2`, then release-CAS to `FROZEN/COORDINATOR/1`;
18. invoke `__tetra_memory_shutdown_v2` exactly once; it never returns `BUSY` or
    admits a resume entry; after the first successful nonroot unmap it CASes
    root `QUIESCING -> TEARDOWN_RETRY`, and later successes retain that state.
    After root success it uses registers only to terminal-reseal exact lifecycle
    mutable bytes 0..159, writes the digest to mutable 160..191 then authority
    48..79, and release full-control-CASes
    `MEMRT_TEARDOWN/MEMRT/1 -> ROOT_COMMIT/MEMRT/1 ->
    ROOT_GONE/COORDINATOR/1`; no root access or other static-payload write is
    legal, and every mismatch is fatal;
18. release full-control-CAS `ROOT_GONE/COORDINATOR/1 ->
    EXTERNAL_TEARDOWN/COORDINATOR/1` before progress or a syscall even for zero
    entries; consume present external unmaps in exact Surface, Actor/Task,
    Runtime, Island, Request order; at COMPLETE with stable even exact counts,
    switch the same retained main through release full-control-CAS to
    `EVIDENCE/EVIDENCE/1`, persist and verify two identical snapshots, then CAS
    to `SEALED/NONE/1` without skipping a state. Immediately protect the whole
    control page R--/NX and rehash all three terminal lifecycle extents. For an
    evidence-required launch, exact-write, seal and reread the bound 160-byte
    receipt memfd, prove task count one and self-SIGSTOP before the memrt
    deadline. After its independent trace receipt, the prelaunched worker
    authenticates WSTOPPED and its candidate-originated ordered procfs bundle,
    takes the exact two maps and two eleven-`pread64` extent passes through
    fd201, and seals its snapshot results within the distinct 30-second capture
    deadline. The
    worker four-seals its container and snapshot receipt, then the controller
    joins and independently replays both, rechecks WSTOPPED with WNOWAIT,
    consumes that stop and sends pidfd SIGCONT with NULL siginfo; a DISABLED sink
    writes
    nothing and does not stop;
19. only after raw `rt_sigtimedwait` authenticates the blocked SIGCONT as
    SI_USER from the bound controller, revalidate kernel-owned dumpable zero,
    close the retained receipt descriptor, revoke the main handle, clear r15,
    destroy Kernel registry state and exit cleanly. No trace or dumpability
    mutation exists. The controller observes WCONTINUED and clean exit before
    the final capture receipt. No callback, public completion or identity clear
    is legal in between.

No domain can outlive Kernel READY/QUIESCING. No later shutdown stage revives
admission. `shutdown()` returns `OK` only after stage 19. It can return `BUSY`
only to its generated wrapper during bounded cleanup while Memrt authority is
exact `ACTIVE/NONE/1` and the same attempt is retained. After the authority
transition there is no ABI yield or resume. A call from
another thread, a new attempt or a call after SHUTDOWN returns `INVALID_STATE`
and cannot restart teardown.

## 12. Domain contracts

The process-global arbiter has three CPU categories: Actor, Surface and memrt
maintenance. It keeps a two-bit rotating cursor and chooses the first ready
category at or after the cursor, then advances past the selected category.
With all three continuously ready, each is selected once per three successful
Kernel dispatch units; empty categories are skipped without consuming a unit.
Within Surface, ready domains use nonwrapping-generation round robin. Within
Actor, the Actor fairness policy below applies. A maintenance unit drains at
most 64 items on the current worker.

A Surface dispatch unit is one generated resumable fused tile-closure slice
with at most 1,024 device pixels and a safe boundary at no more than 4,096 Machine-IR
instructions. An Actor unit yields after 1,024 safe points. Consequently a
continuously ready Actor runs within 24,576 total Kernel dispatch units, and
each of 14 continuously ready Surface domains receives a unit within 42 total
units. Cancellation/system cleanup is a ready unit in its owning category, not
an unbounded priority lane. The saturation model covers 14 Surface domains,
4,096 Actors and continuous remote-free maintenance; A11 separately proves the
wall-clock input-to-present bound.

### 12.1 SurfaceRenderDomain

- Coordinator owns preflight, plan publication, Host/GPU/text calls and commit.
- Kernel coordinator owns one 128-byte `SurfaceCoordinatorContinuationV1` per
  domain; worker one alone performs CONTROL_READY to RESUMING and one join.
- `PreparedRasterPlan` is immutable and declares exact disjoint byte spans,
  immutable source ranges, fused semantic-pass order and worker-private scratch.
- Lane zero is coordinator-owned; helpers claim other lanes once with CAS.
- One batch contains each lane's complete raster/effect/composite tile closure;
  cross-lane transient edges and full-frame pass intermediates are forbidden.
- Cache insertion bytes move to an invisible pending generation before lane
  mapping reuse; visible cache mutation occurs only in final coordinator commit.
- A worker cannot call Actor, blocking I/O or reactor APIs while executing a
  Surface entry.

### 12.2 ActorDomain

- It is unavailable until compiler safe points and Actor v2 r15/state migration
  are present.
- ActorSlot exclusive-running state is acquired before resume and released on
  yield/terminal completion.
- Arbitration dispatches at most eight consecutive global-injection tickets
  before one available local/aged ticket. Each bypass increments a saturating
  age; age 64 wins the next compatible dispatch. The generated queue model must
  prove the 8,192-dispatch bound under continuous injection and stealing.
- Actor turn and safe-point budgets are versioned in the Actor release profile.
- An Actor frame never stores or restores r15.

### 12.3 Auxiliary descriptor ownership

Every reactor or blocking descriptor has exactly one authenticated completion
owner profile. `ACTOR` requires a nonzero 64-aligned `actor_slot_ptr`, its exact
nonzero full `actor_generation`, and `owner_worker_handle=0`; migration cannot
substitute the submitting worker. `COORDINATOR` requires both Actor fields zero
and the nonzero main CPU worker handle. SIGNAL and HOST_IPC operations require
COORDINATOR. NETWORK and FILE_WATCH require ACTOR. TIMER and blocking I/O accept
either profile. Every owner generation is validated before fd, path, buffer or
result access and again before completion delivery; stale ownership consumes
the completion safely, releases its pin and returns `STALE_HANDLE` without
dereferencing the old Actor.

A structured-scope or join deadline does not allocate an ordinary TIMER
descriptor, reactor operation, general I/O binding or descriptor-index credit.
The authenticated CPU owner reduces at most 32 live scope deadlines plus its
one current wait deadline into the owner minimum and publishes only that
candidate to the singleton `KernelDeadlineServiceV1`. The service owns one
timerfd, one 128-byte node per 4,097 owners, the bounded heap and the
DIRTY/FIRED/READY/ACK generation protocol specified by the frozen layout. It
stores no scope, Task, ActorSlot or waiter pointer. After a generation-matching
FIRED completion, the CPU owner rescans its authenticated scopes/target,
publishes logical deadline outcomes, and acknowledges before node reuse or
owner unbind. A general TIMER descriptor remains available only to explicit
non-structured timer operations under the ordinary ACTOR/COORDINATOR profile.

`operation_cookie` is a Kernel-issued nonzero, globally unique live u64. It is
echoed byte-for-byte by the completion, cannot be supplied by source code, and
never wraps; exhaustion is fatal before reservation. `deadline_ns=0` means no
deadline. Values 1..`UINT64_MAX-1` are absolute `CLOCK_MONOTONIC` nanoseconds;
`UINT64_MAX` is invalid. An already elapsed deadline completes before fd
registration or queue publication. After publication, deadline, cancellation
and I/O contend through the descriptor's full state CAS; exactly one terminal
completion wins and no timeout frees a live pin.

For reactor NETWORK operations, `node_epoch` is the authenticated nonzero route
epoch and all other kinds require zero. Each descriptor `cancel_word` is
`generation<<32 | reason`, initialized to the exact control generation with
reason zero before publication. Cancellation CASes only that exact zero-reason
word, then contends through the full control. If control CAS loses to terminal
completion the reason is ignored; recycle installs `(next_generation,0)` before
publishing FREE. A stale cancel cannot contaminate a reused descriptor. For blocking I/O,
`scope_generation` is always the nonzero generation of the owning Actor scope
or generated root scope. `pinned_lease_handle` is a nonzero exact memrt pin
lease covering every path/buffer/result byte; it remains live until the CPU
completion owner has consumed the immutable completion. No auxiliary thread
can release or resize that lease.

Raw Linux fd numbers are never authority. A Kernel-owned fd registry issues
nonzero generation-tagged `FdCapabilityHandleV1` values and binds each to one
raw fd, closed class, access mode and packed state/reference count. It has
exactly 65,536 64-byte, 64-aligned records; the next admission returns
`RESOURCE_EXHAUSTED`, and generation exhaustion retires the record. All state,
reference and generation changes arbitrate the complete `control` word.

A normal prepare first full-control-CASes `OPEN(g,p)` to `OPEN(g,p+1)`, with
`p < 32768`, before it reads raw fd, class, access or identity. Every later
prepare rejection rolls that exact reference back before returning. The
Kernel-owned descriptor stores the validated raw fd copy, but authority
remains the full handle. Immediately before the syscall and again before
terminal publication, the auxiliary owner validates the same generation, raw
fd, class and access. Only the CPU completion consumer releases the reference,
after completion is `CONSUMED`, by full-control-CASing `OPEN(g,p)` to
`OPEN(g,p-1)`. No publisher, reactor or blocking worker can decrement it.

Fd capability creation has one closed authority path. A 256-entry, 128-byte
`FdAdmissionRecordV1` registry accepts only callsites in the generated Kernel
text manifest. No source descriptor, provider argument, environment value or
inherited numeric fd can install authority. Initialization closes every
unlisted inherited fd. `dup`, `dup2`, `dup3` and `fcntl(F_DUPFD*)` are forbidden
for runtime authority creation.

The coordinator or sole reactor may create only the following exact internal
classes: the frozen-mask signalfd with `SFD_NONBLOCK|SFD_CLOEXEC`, CLOCK_MONOTONIC
timerfd with `TFD_NONBLOCK|TFD_CLOEXEC`, inotify with
`IN_NONBLOCK|IN_CLOEXEC`, and pre-READY bootstrap
`SOCK_SEQPACKET|SOCK_NONBLOCK|SOCK_CLOEXEC` socketpairs. Admission is
`FREE -> RESERVED -> VALIDATING -> INSTALLING -> INSTALLED -> CONSUMED ->
FREE(next)` or RETIRED. Before INSTALLED, the owner verifies type/flags,
computes the source identity, reserves one fd-capability and same-slot reactor
registration, binds the registration empty, and release-publishes OPEN. Any
failure closes the raw fd and rolls back both unpublished records.
The created-capability identity is SHA-256 over source kind, static callsite ID,
capability generation, owner domain, class/access, exact syscall flags, a
Kernel-issued nonwrapping creation sequence and the class-specific frozen mask,
clock or peer-manifest digest. No raw fd number is identity.

Initial DIRECTORY, STREAM and SEQPACKET capabilities can enter only through
authenticated SCM_RIGHTS during the pre-READY bootstrap window. The fixed
16-entry `FdImportAuthorityV1` registry allows at most 64 imports per authority
and 256 process-wide. Its channel must be a Kernel-created bootstrap SEQPACKET
capability. AUTHENTICATED requires matching `SO_PEERCRED` pid/uid, a live pidfd,
the generated peer-executable digest and a challenge-nonce channel-binding
digest. An inherited socket, pathname socket lookup or peer-asserted identity
cannot create an import authority.

Each import consumes exactly one 160-byte `FdBootstrapEnvelopeV1` and exactly
one SCM_RIGHTS fd from `recvmsg(MSG_DONTWAIT|MSG_CMSG_CLOEXEC)`. Extra control
messages/fds, truncation, sequence replay, identity mismatch or a disallowed
class closes every received fd and rejects before capability reservation.
DIRECTORY requires `fstat` directory identity and compatible read/O_PATH flags.
STREAM and SEQPACKET require the exact `SO_TYPE`, a connected non-listener,
nonblocking mode and a stable `SO_COOKIE`. All require CLOEXEC. The installed
identity digest binds authority generation, channel binding, monotonic sequence,
nonce, class/access, owner domain and verified file/socket identity.

At bootstrap admission close, each authority full-control-CASes
`AUTHENTICATED -> REVOKING`, rejects new sequences, waits its bounded in-flight
count to zero, releases its channel reference and publishes REVOKED before
runtime READY. Imported capabilities remain independently owned; revocation
only removes import power. No post-Kernel-READY `SCM_RIGHTS` may install a
DIRECTORY, STREAM, SEQPACKET or other OS-authority capability in the runtime;
every such received fd closes and the sending session is revoked. Typed
transient sealed-data transfer is a separate non-authority namespace and is
permitted only by the frozen Surface export profile below. There is no raw-fd
escape hatch or runtime import negotiation.

The fixed `TransientDataFdLeaseV1[24]` registry owns post-READY Surface frame
and GPU memfds without placing them in `FdCapabilityRegistryV1`. Only generated
Kernel text-manifest callsites may create one with
`memfd_create(MFD_ALLOW_SEALING|MFD_CLOEXEC)`. Before creation the owner reserves
one subtype count, exact byte governor credit and one fd-table credit. BUILDING
has one Kernel-created writable mapping exposed only to the trusted Surface
coordinator. Publication to SEALED requires no other writable alias, exact
length/digests and verified `F_SEAL_WRITE|F_SEAL_GROW|F_SEAL_SHRINK|
F_SEAL_SEAL`. No source value, raw fd, imported capability or general provider
argument can create or name a transient lease.

Prepare of an fd-bearing HOST_IPC_WRITE validates the session, packet profile,
`HAS_FD`, op, transfer object, subtype, generation, size, seals and both digests,
then full-control-CASes SEALED to SEND_RESERVED. Pre-submit cancellation alone
may restore SEALED. Reactor claim CASes SEND_RESERVED to SEND_ENTERED; from that
point exactly one `sendmsg(MSG_DONTWAIT|MSG_NOSIGNAL)` is attempted and there is
no rearm or resend. Exact full-packet success publishes REMOTE_OWNED after the
runtime fd closes. A negative syscall result proves no transfer, closes the fd
and publishes CLOSED. An impossible positive short is ownership-uncertain:
the local fd closes, REMOTE_OWNED remains charged and the Host must terminate
and be pidfd-reaped before CLOSED. ACK is accepted only after Host unmap and
close. Generation exhaustion selects RETIRED.

The fixed `ReactorRegistrationV1[65536]` table is indexed one-to-one by
fd-capability slot and consumes exactly 4 MiB. Each 64-byte record permits one
READ waiter and one WRITE waiter for that capability; a second waiter in the
same direction returns `BUSY` and rolls back its fd reference before descriptor
publication. The capability transition owner binds `FREE -> BINDING -> BOUND`
before publishing the fd capability OPEN and unbinds only an empty record
after close completion is consumed through `BOUND -> UNBINDING -> FREE(next)`
or RETIRED. Registration generation is independent, nonzero and nonwrapping.
`epoll_event.data.u64` is the exact generation-tagged registration handle,
never a raw fd or descriptor pointer.

CPU prepare reserves a direction with a zero-to-exact-descriptor-handle CAS
after taking the fd reference. Submit only release-publishes ARMED and wakes
the sole reactor; therefore submit remains nonfailing. The reactor alone owns
every `epoll_ctl(ADD|MOD|DEL)` and the attached-direction bits. It validates
the full fd handle, raw fd, registration generation and direction handle before
descriptor access. A queued old-generation event is ignored before descriptor
lookup; a current-generation event with a mismatched fd handle or raw fd is
fatal `CORRUPT`. Thus a duplex socket uses one registration and numeric-fd
reuse cannot satisfy stale readiness.

CLOSE prepare first observes an empty registration, then may full-control-CAS
only `OPEN(g,0) -> CLOSING(g,1)`. Any other state or nonzero reference returns
`INVALID_STATE` before descriptor publication; after the CAS, a nonempty
registration is fatal corruption. A later prepare cannot acquire a reference
from CLOSING. Prepublication failure or cancellation before RUNNING restores
`CLOSING(g,1) -> OPEN(g,0)` before the canceled completion. Once RUNNING enters
Linux `close`, every return, including EINTR or EBADF, irrevocably selects
`REVOKED(g,1)` and the syscall is never retried. The reported status preserves
the actual return and positive errno.

After consuming a close completion, the CPU owner verifies both direction
handles, attached bits and mask are zero; it advances and clears the
registration before clearing the fd-capability fields and publishing
`FREE(g+1,0)` or RETIRED. This ordering invalidates queued epoll events before
the numeric fd or capability slot can be reused. Shutdown cleanup cancels and
joins descriptors until every ordinary reference reaches zero, then retries
CLOSE prepare; it never forces close across a live reference. Timeout takes the
stable fail-stop path without freeing the record.

OPENAT2 prepare additionally reserves its output authority before descriptor
or queue publication. It full-control-CASes one registry record
`FREE(g) -> RESERVED(g)` before writing any non-atomic field. Only that CAS
winner fills raw fd `-1`, zero references, the selected REGULAR access profile,
exact owner domain and a reservation identity digest over directory-capability
generation, operation cookie, access and path digest. Only after the complete
record is filled may prepare store that nonzero handle in
`fd_capability_handle` and publish the descriptor; failure releases every prior
credit and returns `RESOURCE_EXHAUSTED` without a syscall. A successful
syscall verifies regular-file class, installs the raw fd and identity, binds
the same-index registration record with both directions empty, and only then
release-CASes the capability `RESERVED -> OPEN` before descriptor terminal
publication. The completion `result_value` is the bitcast u64 capability
handle, never the raw fd. Syscall failure, pre-run cancellation or prepare
rollback closes any acquired raw fd and advances RESERVED to FREE at the next
generation, or RETIRED on exhaustion. If owner validation becomes stale after
the syscall, the blocking owner closes the raw fd, clears the never-published
registration and capability records and likewise release-selects FREE(next
generation) or RETIRED before publishing `STALE_HANDLE`; it never exposes or
strands the capability. These paths are nonfailing after descriptor
publication.

Reactor uses `fd_capability_handle`. Blocking OPENAT2 uses an OPEN directory
`dirfd_capability_handle` plus its RESERVED output `fd_capability_handle`;
every other blocking operation uses an OPEN `fd_capability_handle`. The unused
handle and raw fd fields follow the per-kind required-zero rules below.

### 12.4 BlockingIODomain

- At most four persistent workers serve regular-file operations.
- Diagnostic thread IDs use bit63=1, bit62=0 and a monotonic nonzero low-62
  counter. They are not physical worker IDs or memrt identities.
- It has a fixed queue of 256 descriptors and rejects the 257th before
  mutation.
- `KernelBlockingDescriptorV1` is 256 bytes aligned to 64 and its completion
  is 128 bytes aligned to 64, with the exact fields and enums in the canonical
  layout. The accepted operations are `openat2`, positional read/write,
  `fsync`, `fstat` and close. Path operations require `RESOLVE_BENEATH |
  RESOLVE_NO_MAGICLINKS | RESOLVE_NO_SYMLINKS`; embedded NUL, absolute path,
  `..`, length above 4,095 or an unpinned range rejects before reservation.
- Descriptor lifecycle is `FREE -> RESERVED -> QUEUED -> RUNNING -> COMPLETING
  -> COMPLETED -> FREE`. Prepare and submit are the only FREE-to-RESERVED and
  RESERVED-to-QUEUED writers. Worker claim CASes QUEUED to RUNNING.
  Cancellation/deadline first closes the exact-generation `cancel_word`, then
  reload/CAS-loops across concurrent submit and worker claim: RESERVED or
  QUEUED to CANCELED, proving that no syscall was committed, or RUNNING to
  CANCEL_REQUESTED. Once the worker wins QUEUED-to-RUNNING, RUNNING commits one
  syscall even if cancellation wins immediately afterward; it claims the
  completion BUILDING slot before entry. After return, the syscall owner alone
  CASes RUNNING or CANCEL_REQUESTED to COMPLETING; only the latter predecessor
  records `CANCELLATION_OBSERVED`. It then CASes COMPLETING to COMPLETED before
  writing immutable completion bytes and release-publishing READY.
  Cancellation that reloads COMPLETING or a terminal state is the loser and
  returns `INVALID_STATE`; its cancel-word value is ignored. The pre-run
  cancellation winner already linearized the descriptor in CANCELED, then
  claims BUILDING, writes `CANCELED` or `DEADLINE_EXCEEDED` according to the
  closed reason and release-publishes READY without a second descriptor CAS.
  Only the CPU completion owner
  performs COMPLETED/CANCELED to FREE(next generation) after CONSUMED. Every
  unexpected edge or generation mismatch is `CORRUPT` before reuse.
  Completion after a syscall always preserves the actual syscall outcome:
  status/positive errno, exact completed bytes and `result_value` (the bitcast
  capability handle for successful OPENAT2, zero otherwise), plus mandatory
  `SYSCALL_ENTERED=2`; observed cancellation adds
  `CANCELLATION_OBSERVED=1`, and `PARTIAL_RESULT=4` is set iff completed bytes
  are strictly between zero and requested. A successful or partially successful PWRITE,
  CLOSE, FSYNC or OPENAT2 is never rewritten as CANCELED and no rollback is
  claimed. The 30-second shutdown latch is the sole fail-stop escape and never
  frees a live descriptor.
- PREAD, PWRITE, FSYNC and FSTAT hold one ordinary fd-capability reference from
  successful prepare through CPU completion consumption. OPENAT2 holds one
  ordinary reference on its directory capability and a RESERVED output slot.
  CLOSE holds the exclusive `CLOSING(g,1)` reference. A pre-run CLOSE cancel
  restores OPEN before publishing CANCELED. After syscall entry, every Linux
  return publishes the actual result and REVOKED; EINTR is not retried. The CPU
  consumer releases an ordinary reference, or clears the REVOKED capability
  and registration in generation-safe order for CLOSE.
- The CPU owner pins and validates all path/buffer/result ranges, then
  release-publishes QUEUED. The blocking worker acquire-consumes, performs one
  raw syscall and release-publishes one immutable completion. Only the CPU
  completion owner copies results, releases pins and recycles the generation.
- Workers have zero FS/r15 and cannot use memrt or execute Actor/Surface
  entries, timers, socket readiness or callbacks. CPU workers allocate and pin
  descriptor buffers before submission and consume completions after return.
  Descriptor and one-to-one completion slot carry the same generation. Recycle
  publishes completion `FREE(next_generation)` first and descriptor
  `FREE(next_generation)` last. The worker claims completion
  `FREE -> BUILDING` immediately after QUEUED-to-RUNNING and before the syscall;
  a pre-run cancel winner claims it after CANCELED. That sole terminal owner
  writes all bytes after descriptor terminal and then release-CASes
  `BUILDING -> READY`; the sole CPU consumer performs
  `READY -> CLAIMED -> CONSUMED` before pin/credit release.
- Thread-per-operation, replacement and a separate scheduler are forbidden.

The blocking descriptor contract preimage is the LF-terminated subset below:

```text
tetra.exec.blocking-io-descriptor.v1
target=linux-x64-sysv
descriptor=KernelBlockingDescriptorV1|size=256|align=64
completion=KernelBlockingCompletionV1|size=128|align=64
states=FREE0,RESERVED1,QUEUED2,RUNNING3,COMPLETING4,COMPLETED5,CANCEL_REQUESTED6,CANCELED7,RETIRED8
operations=OPENAT2:1,PREAD:2,PWRITE:3,FSYNC:4,FSTAT:5,CLOSE:6
flags=NOFOLLOW:1,DIRECTORY_BENEATH:2,READ_ONLY:4,WRITE_EXISTING:8
completion_flags=CANCELLATION_OBSERVED:1,SYSCALL_ENTERED:2,PARTIAL_RESULT:4
template_raw_fd_fields=dirfd_minus_1_fd_minus_1|prepare_resolves_capability_into_kernel_owned_copy
owner_profile=ACTOR:actor_ptr_generation_nonzero_owner_worker_zero|COORDINATOR:actor_pair_zero_main_worker_handle_nonzero
scope_generation=nonzero_exact_actor_or_generated_root_scope
deadline_ns=0_none|1..UINT64_MAX_minus_1_absolute_CLOCK_MONOTONIC|UINT64_MAX_invalid
operation_cookie=kernel_nonzero_unique_live_nonwrapping_echo_completion
pinned_lease_handle=nonzero_exact_full_ranges_live_until_cpu_completion_consumed
cancel_word=generation_high32_reason_low32|zero_reason_at_RESERVED|closed_reason_CAS_then_full_control_CAS
fd_ref=ordinary_prepare_full_control_CAS_OPEN_g_p_to_OPEN_g_p_plus_1_p_lt_32768|prepare_reject_or_CPU_after_CONSUMED_full_control_CAS_OPEN_g_p_to_OPEN_g_p_minus_1
close_prepare=registration_both_waiters_attached_mask_current_mask_zero_then_full_control_CAS_OPEN_g_0_to_CLOSING_g_1|other_state_or_refs_INVALID_STATE_prepublication|post_CAS_nonempty_CORRUPT
close_pre_run_cancel=full_control_CAS_CLOSING_g_1_to_OPEN_g_0_before_CANCELED_completion
close_syscall_return=all_Linux_returns_full_control_CAS_CLOSING_g_1_to_REVOKED_g_1|actual_status_positive_errno|never_retry
close_consume=registration_UNBINDING_clear_FREE_next_or_RETIRED_before_capability_clear_REVOKED_g_1_to_FREE_next_0_or_RETIRED
cleanup_close=cancel_join_all_ref_holders_then_retry_OPEN_0_to_CLOSING_1|timeout_fail_stop_never_force
input_digest=OPENAT2_sha256_path|PWRITE_sha256_requested_input|all_other_zero
OPENAT2|kind=1|flags=7_or_11|dirfd_cap=nonzero_OPEN_directory|fd_cap=nonzero_RESERVED_output_regular_identity_sha256_dirfd_cap_generation_operation_cookie_access_path_digest|path=1..4095_no_nul_no_absolute_no_dotdot|offset=0|buffer_pair=zero|requested=0|syscall=openat2_mode_0_O_CLOEXEC_no_create_no_truncate|success=verify_regular_install_raw_fd_bind_same_slot_registration_empty_then_RELEASE_OPEN_result_value_bitcast_capability_handle_completed_0|failure_or_pre_run_cancel=close_raw_if_any_clear_registration_and_capability_RESERVED_to_FREE_next_generation_or_RETIRED|stale_owner=close_raw_clear_registration_and_capability_RESERVED_to_FREE_next_generation_or_RETIRED_STALE_HANDLE|partial=forbidden
PREAD|kind=2|flags=4|dirfd_cap=zero|fd_cap=nonzero_regular_readable|path_pair=zero|offset=u64|buffer=output_1..67108864|requested=1..buffer_bytes|syscall=pread64_once|success=bytes_0..requested_PARTIAL_RESULT_if_0_lt_bytes_lt_requested|eof=OK_bytes_0
PWRITE|kind=3|flags=8|dirfd_cap=zero|fd_cap=nonzero_regular_writable|path_pair=zero|offset=u64|buffer=input_1..67108864|requested=1..buffer_bytes|syscall=pwrite64_once|success=bytes_1..requested_PARTIAL_RESULT_if_lt_requested|zero=OS_ERROR_EIO
FSYNC|kind=4|flags=0|dirfd_cap=zero|fd_cap=nonzero_regular_writable|path_buffer_requested_offset=zero|syscall=fsync_once|success=result_value_0_completed_0|partial=forbidden
FSTAT|kind=5|flags=0|dirfd_cap=zero|fd_cap=nonzero_regular_any|path_pair=zero|offset=0|buffer=output_exact_64_TetraFileStatV1|requested=64|syscall=fstat_once|success=result_value_size_completed_64|partial=forbidden
CLOSE|kind=6|flags=0|dirfd_cap=zero|fd_cap=nonzero_exclusive_CLOSING_generation_refs_1_registration_empty|path_buffer_requested_offset=zero|syscall=close_once|success=REVOKED_result_0_completed_0|error_any_positive_errno=REVOKED_OS_ERROR_no_retry|EINTR=REVOKED_OS_ERROR_4_no_retry|partial=forbidden
TetraFileStatV1|size=64|align=8|0=size_i64|8=inode_u64|16=device_u64|24=mtime_sec_i64|32=mtime_nsec_u32|36=mode_u32|40=uid_u32|44=gid_u32|48=nlink_u64|56=reserved_zero_u64
completion=positive_errno_iff_OS_ERROR_zero_otherwise|result_digest_sha256_exact_output_or_written_input|unused_fields_zero
state_edges=FREE_to_RESERVED_prepare|RESERVED_to_QUEUED_submit|QUEUED_to_RUNNING_worker_commits_one_syscall_and_claims_completion_BUILDING|canceler_after_reason_CAS_reload_loops_RESERVED_or_QUEUED_to_CANCELED_or_RUNNING_to_CANCEL_REQUESTED|RUNNING_or_CANCEL_REQUESTED_to_COMPLETING_syscall_owner|COMPLETING_to_COMPLETED_owner|COMPLETED_or_CANCELED_to_FREE_next_generation_after_CONSUMED|any_to_RETIRED_only_generation_exhaustion
cancel_before_running=no_syscall_status_CANCELED_or_DEADLINE_EXCEEDED_by_reason
cancel_after_running=mandatory_CANCEL_REQUESTED_to_COMPLETING_actual_status_errno_bytes_capability_plus_SYSCALL_ENTERED_and_CANCELLATION_OBSERVED
cancel_loser=COMPLETING_or_terminal_returns_INVALID_STATE_reason_ignored_no_completion_mutation
completion_order=pre_run_cancel_CANCELED_then_FREE_to_BUILDING_write_release_READY_no_second_descriptor_CAS|worker_RUNNING_then_FREE_to_BUILDING_then_syscall_then_COMPLETING_COMPLETED_write_release_READY
queue_capacity=256
worker_cap=4
whole_file_bytes=67108864
path_bytes=0..4095
openat2_resolve=RESOLVE_BENEATH|RESOLVE_NO_MAGICLINKS|RESOLVE_NO_SYMLINKS
```
<!-- TETRA-AUTHORITY-DIGEST-V1
entry_id=3a8ae9a325cadec05fe3e4083bacf1933d4d1981b2738b7560719c267b6e3d20
payload_sha256=b1546d3042ac825adb88ff193266b70c756acc7f195f8f119993f2dc48c29c0d
-->

Its SHA-256 is
`b1546d3042ac825adb88ff193266b70c756acc7f195f8f119993f2dc48c29c0d` and is
the sole Blocking I/O `ExecDomainConfigV1.contract_digest`. The generated TOBJ
object, compiler note, startup registry and every descriptor carry the same
literal.

### 12.5 ReactorDomain

One owner always starts during Linux initialization for signalfd. Network,
timer and watch operations remain capability-gated; no owner is created after
READY. It starts with explicit zero FS, validates FS/r15 zero before READY and
never inherits an attached worker identity. It executes raw epoll, eventfd,
read/recv/send, watch and manifested Actor shadow map/unmap syscalls, but no
Tetra, allocator, libc or callback.

`KernelReactorDescriptorV1` is 256 bytes aligned to 64 and
`KernelReactorCompletionV1` is 128 bytes aligned to 64. Descriptor handles use
the Kernel encoding in a distinct type namespace. Descriptor flags are zero;
completion flags are `CANCELLATION_OBSERVED=1` and `PARTIAL_RESULT=2`.
EOF is `OK` with zero completed bytes, not a competing flag. `detail` is a
positive errno if and only if status is
`OS_ERROR`, and zero otherwise. A read descriptor has a zero payload digest;
a write descriptor carries SHA-256 of the complete immutable input. A read
completion carries SHA-256 of exactly `completed_bytes`; a write completion
repeats the validated payload digest. Every unused output byte is zero.

Reactor registrations are capability-scoped, not descriptor-scoped. SIGNAL,
TIMER, NETWORK_READ, FILE_WATCH and HOST_IPC_READ occupy the one READ direction;
NETWORK_WRITE and HOST_IPC_WRITE occupy the one WRITE direction. Prepare takes
the fd reference, reserves the exact zero direction handle, validates the
record is BOUND to the same capability generation and raw fd, then completes
all other reservation work. A same-direction collision returns `BUSY` before
publication and releases every acquired credit and reference.

SHADOW_MAP=8 and SHADOW_UNMAP=9 are internal Actor-lifecycle operations in the
same 32,768-row bounded descriptor/completion pool. They never acquire an fd
capability, pin, epoll registration, IPC slot or direction. Their descriptor
requires the authenticated Actor ExecDomain, exact ActorSlot pointer/full
generation, `node_epoch=map_instance_generation`, exact CPU owner handle,
nonzero operation cookie, sidecar contract digest, preallocated 32-byte
`ActorShadowMapResultV1` at `result_ptr`, and every field from fd through pin
plus all IPC/transient fields zero. Admission additionally reserves one of the
4,096 Actor shadow-operation credits, so an Actor cannot have two map/unmap
operations.

For SHADOW_MAP, the sidecar must be PREPARING with zero range/token. The sole
reactor rederives its ordinal and invokes `map_shadow_stack(0,65536,1)` only at
the V1-041S manifested IP. It validates the base, extent, guard and restore
token, fills the 32-byte result and publishes a hash-bound completion. The CPU
consumer revalidates everything, release-publishes TOKEN_READY and releases
the descriptor/credit. A syscall error returns stable OS_ERROR and the CPU
rolls the unpublished stack pair back.

For SHADOW_UNMAP, the row is CLOSING and the normal Actor lifecycle has already
pivoted to scheduler state. The reactor revalidates that no WorkerShadow/current
Actor identity can name the range and performs the sole manifested
`munmap(base,65536)`. Success returns the exact old tuple in the result; the CPU
consumer scrubs and publishes CLOSED/FREE. Any unmap/validation ambiguity is
fatal with bytes and credit retained. These operations run in arrival order at
at most 64 immediate descriptors per reactor turn before epoll is serviced;
they add no thread, queue or polling timer.

HOST_IPC_READ has one fixed staging slot allocated and charged before the
session becomes readable. It performs exactly one destructive
`recvmsg(MSG_DONTWAIT|MSG_CMSG_CLOEXEC)` with an aligned fixed control buffer.
Input `MSG_PEEK`, input `MSG_TRUNC`, `MSG_WAITALL`, `FIONREAD`, `SIOCINQ` and
`recvmmsg` are forbidden. Runtime-side Host responses use
RECEIVE_CREDENTIALS_ONLY, so a sent right produces `MSG_CTRUNC` without a raw
fd escape. The CPU consumer validates output flags, complete packet length,
header, credentials, MAC, exact epoch/sequence, deadline and queue count/byte
credit before copying from staging or dispatching. `MSG_TRUNC`, `MSG_CTRUNC`,
malformed ancillary data or a cap violation consumes the record and closes the
session. `EAGAIN` alone rearms; zero bytes is EOF. No allocation is derived from
an untrusted packet length.

After submit publishes ARMED, the sole reactor attaches the reserved direction.
The first direction uses one epoll ADD; the second direction on the same fd uses
one MOD. There is never a second epoll registration for a duplex fd. The mask
is `EPOLLONESHOT | EPOLLERR | EPOLLHUP` plus the exact OR of attached direction
masks; network and Host READ directions also include EPOLLRDHUP. Event data is
the registration handle. A first-direction ADD failure clears the unattached
reservation and completes that descriptor with the actual OS error. Any MOD or
DEL failure when a direction is already attached is fatal `CORRUPT` before
descriptor terminal publication.

An event token is validated against registration generation, full fd handle
and raw fd before either direction handle is read. EPOLLIN selects READ;
EPOLLOUT selects WRITE; EPOLLERR or EPOLLHUP selects every attached direction;
EPOLLRDHUP selects READ only. When both are selected, claim and syscall
arbitration is READ then WRITE. A nonselected direction stays ARMED. One-shot
delivery remains disabled while results, cancellation and EAGAIN are
classified. For a socket EPOLLERR, the reactor reads `SO_ERROR` exactly once
into the event snapshot before either direction syscall. A positive value is
the shared OS error for every selected socket direction; zero maps to EIO. HUP
with no error still lets READ observe buffered bytes/EOF, while selected WRITE
completes EPIPE.

Before any selected descriptor becomes COMPLETED or CANCELED, the reactor
computes the surviving direction set and performs exactly one MOD, or DEL when
none survives. Only after that syscall succeeds does it release-publish the
new attached mask/current mask, clear each terminal direction handle and
publish terminal descriptor state. DEL also advances the nonwrapping
registration generation before terminal publication, so an already queued
old token cannot name later work. A MOD or DEL failure on an already attached
direction is fatal `CORRUPT`: publishing a terminal descriptor while an
unproven kernel registration can still target it is forbidden.

EAGAIN keeps its direction attached. The reactor MOD-rearms one combined mask
for every surviving direction with the same current event token, then CASes
each EAGAIN descriptor from COMPLETING to ARMED. If one direction terminates
while the other survives or was not selected, the same single MOD both removes
the terminal direction and rearms the survivor. Cancellation uses the same
detach-before-terminal rule. No CPU worker calls epoll_ctl or changes attached
bits, and no close can pass `OPEN(g,0) -> CLOSING(g,1)` until both direction
handles and the attached mask are empty.

The CPU owner validates fd class, exact event mask, generations and nonoverlap,
pins the full range, fills immutable fields and release-publishes `ARMED`.
Prepare is `FREE -> RESERVED`; submit is `RESERVED -> ARMED`. The reactor
checks the cancel word, acquire-CASes the full control `ARMED -> COMPLETING`,
then immediately checks the cancel word again before a syscall. A closed word
at either check is helped through `ARMED -> CANCELING` or
`COMPLETING|CANCEL_REQUESTED -> CANCELING`; no syscall occurs. If the initiating
canceler won the reason CAS and later observes same-generation CANCELING caused
by this helper, cancellation succeeded rather than returning duplicate
`INVALID_STATE`.
Cancellation/deadline first closes the generation-tagged cancel word. It then
retries the full-control CAS across the sole possible EAGAIN race: RESERVED or
ARMED to CANCELING, or COMPLETING to CANCEL_REQUESTED. Because a closed cancel
word forbids another COMPLETING-to-ARMED rearm, this loop terminates after at
most the in-flight state change or observes a terminal state. A winner that
selects CANCELING wakes the reactor. If the direction was never attached, the
reactor clears the exact reserved direction handle. If it was attached, the
reactor first performs the combined-mask MOD or last-direction DEL and then
clears the handle. Only after this detach does it claim the completion BUILDING
slot, CAS CANCELING to CANCELED, write zero-byte `CANCELED` or
`DEADLINE_EXCEEDED`, and release-publish READY. Cancellation after reactor
claim CASes `COMPLETING -> CANCEL_REQUESTED`. For a non-EAGAIN result the
reactor performs the same detach-before-terminal sequence, claims BUILDING and
CASes either COMPLETING or CANCEL_REQUESTED to COMPLETED; only after that
terminal arbitration does it write immutable actual-result bytes. It adds
CANCELLATION_OBSERVED exactly when the winning terminal predecessor was
CANCEL_REQUESTED; a closed cancel word whose full-control CAS lost to COMPLETED
is ignored. It then release-publishes READY.

EAGAIN publishes no completion. While still COMPLETING with a zero cancel word,
the sole reactor executes the one-shot rearm and then CASes COMPLETING back to
ARMED at the same generation before its next `epoll_wait`. If cancellation
changed control to CANCEL_REQUESTED during rearm, the failed CAS obliges the
reactor to detach that direction with the exact combined MOD/DEL, CAS
CANCEL_REQUESTED to CANCELING and publish the reason-derived CANCELED terminal
completion. If the cancel word was already closed while control still read
COMPLETING, the reactor instead CASes COMPLETING to CANCELING; a loss to
CANCEL_REQUESTED is retried only as CANCEL_REQUESTED to CANCELING. The reactor
never discards an event between rearm and the state CAS because it is the only
`epoll_wait` caller. A new
cancel against COMPLETED, CANCELED, CANCELING or RETIRED returns
`INVALID_STATE`; only the caller that won this generation's reason CAS treats a
helped CANCELING state as its own success. Neither touches completion bytes.
Only the CPU completion owner transitions
COMPLETED/CANCELED to FREE at the next generation after CONSUMED. These exact
full-state CASes are the only arbitration; neither path publishes twice.

The exact per-kind syscall, event, partial and EOF contract is the canonical
LF-terminated preimage below. Linux event constants are encoded numerically;
every registration is one-shot and includes ERR/HUP. `EAGAIN` rearms without a
completion. Every other syscall error completes `OS_ERROR` with its positive
errno. For socket ERR, the reactor snapshots `SO_ERROR` once per registration
event and applies it to both selected directions; zero maps to `EIO` (5). HUP
on a selected write with no error is `EPIPE` (32). A short signalfd/timerfd
record, malformed inotify record or impossible SOCK_SEQPACKET short write is
fatal `CORRUPT` before consumer publication.

```text
tetra.exec.reactor-descriptor.v1
target=linux-x64-sysv
descriptor=KernelReactorDescriptorV1|size=256|align=64
completion=KernelReactorCompletionV1|size=128|align=64
capacity=32768
registration_registry=ReactorRegistrationV1[65536]|size=64|align=64|bytes=4194304|slot_equals_fd_capability_slot
registration_layout=control@0_atomic_u64|fd_capability_handle@8_u64|raw_fd@16_i32|current_mask@20_u32|read_descriptor_handle@24_atomic_u64|write_descriptor_handle@32_atomic_u64|read_mask@40_u32|write_mask@44_u32|event_token@48_u64|reserved_zero@56_bytes8
registration_control=state_bits_0..3|attached_bits_4..5|reserved_zero_bits_6..31|generation_bits_32..63_nonzero_nonwrapping
registration_states=FREE0,BINDING1,BOUND2,UNBINDING3,RETIRED4
registration_bind=FREE_g_to_BINDING_g_full_control_CAS_fill_exact_fd_cap_raw_fd_empty_directions_masks_event_token_then_release_BOUND_g
registration_unbind=BOUND_g_empty_to_UNBINDING_g_full_control_CAS_clear_then_release_FREE_next_or_RETIRED|before_fd_capability_recycle
direction=READ:1_WRITE:2|one_waiter_each|same_direction_collision_BUSY_prepublication_ref_rollback
direction_reserve=after_fd_ref_acquire_CAS_exact_direction_handle_zero_to_descriptor_handle|submit_RELEASE_ARMED_wake_reactor_nonfailing
direction_kinds=READ_SIGNAL_TIMER_NETWORK_READ_FILE_WATCH_HOST_IPC_READ|WRITE_NETWORK_WRITE_HOST_IPC_WRITE|NONE_SHADOW_MAP_SHADOW_UNMAP
shadow_request_common=Actor_ExecDomain_exact|actor_slot_ptr_and_full_generation|node_epoch_is_map_instance_generation|owner_CPU_handle|cookie_nonzero|contract_digest_sidecar|result_ptr_ActorShadowMapResultV1_32|fd_events_deadline_pin_and_all_IPC_transient_fields_zero
shadow_operation_credit=4096_processwide|one_per_Actor|same_descriptor_and_completion_pool|no_second_queue_thread_or_timer
shadow_result=base_u64_extent65536_map_generation_cookie|completion_completed_bytes32_output_digest_sha256_exact_result
SHADOW_MAP|kind=8|precondition_sidecar_PREPARING_range_token_zero|syscall=map_shadow_stack_addr0_size65536_flags1_at_sole_reactor_IP|validate_base_at_least4GiB_page_aligned_guard_token_top_or1|CPU_consumer_publishes_TOKEN_READY|OS_error_prepublication_rollback
SHADOW_UNMAP|kind=9|precondition_sidecar_CLOSING_scheduler_active_no_identity_SSP_in_range|syscall=munmap_exact_base_65536_at_sole_reactor_IP|success_result_old_tuple_CPU_scrub_CLOSED_FREE|error_or_ambiguity_fatal_retain
shadow_fairness=at_most64_immediate_descriptors_then_epoll_service|arrival_order
registration_attach=sole_reactor_ADD_first_direction_or_MOD_second_direction_then_release_attached_mask|never_second_registration_same_fd
registration_mask=EPOLLONESHOT_ERR_HUP_or_attached_read_mask_or_attached_write_mask|network_or_host_READ_adds_EPOLLRDHUP|WRITE_never_adds_EPOLLRDHUP
event_token=registration_generation_u32_high32_fd_capability_slot_plus_one_u32_low32|epoll_data_u64_exact
event_validate=acquire_control_BOUND_generation_then_full_fd_capability_handle_raw_fd_event_token_before_direction_or_descriptor_access|old_generation_drop|current_mismatch_CORRUPT
event_route=EPOLLIN_READ|EPOLLOUT_WRITE|EPOLLERR_or_EPOLLHUP_all_attached|EPOLLRDHUP_READ_only|both_selected_READ_then_WRITE
socket_error_snapshot=EPOLLERR_getsockopt_SO_ERROR_exactly_once_before_direction_syscalls|positive_shared_by_all_selected|zero_maps_EIO|HUP_no_error_READ_recv_WRITE_EPIPE
detach_before_terminal=one_combined_MOD_survivors_or_DEL_none_then_release_mask_clear_terminal_handles_before_descriptor_COMPLETED_or_CANCELED
last_direction=DEL_then_advance_registration_generation_and_event_token_before_terminal_descriptor|queued_old_event_cannot_alias
duplex=one_read_plus_one_write_same_fd_one_registration_one_combined_EPOLLONESHOT_mask
attach_failure=first_direction_ADD_clears_unattached_handle_completes_new_descriptor_actual_OS_ERROR
attached_MOD_or_DEL_failure=including_second_direction_attach_fatal_CORRUPT_no_terminal_publication_no_reuse
close_proof=read_handle_zero_write_handle_zero_attached_NONE_current_mask_zero_before_OPEN_g_0_to_CLOSING_g_1
descriptor_states=FREE0,RESERVED1,ARMED2,COMPLETING3,COMPLETED4,CANCELING5,CANCELED6,RETIRED7,CANCEL_REQUESTED8
descriptor_flags=NONE:0
completion_flags=CANCELLATION_OBSERVED:1,PARTIAL_RESULT:2
detail=positive_errno_iff_OS_ERROR_zero_otherwise
owner_profile=SIGNAL_HOST_IPC:COORDINATOR_actor_pair_zero_main_worker_nonzero|NETWORK_FILE_WATCH:ACTOR_ptr_generation_nonzero_worker_zero|TIMER:ACTOR_or_COORDINATOR_exact_profile
node_epoch=NETWORK_nonzero_exact_route_epoch|all_other_zero
deadline_ns=0_none|1..UINT64_MAX_minus_1_absolute_CLOCK_MONOTONIC|UINT64_MAX_invalid
operation_cookie=kernel_nonzero_unique_live_nonwrapping_echo_completion
fd_capability_handle=nonzero_exact_generation_class_and_raw_fd|prepare_full_control_CAS_OPEN_g_p_to_OPEN_g_p_plus_1|CPU_after_CONSUMED_OPEN_g_p_to_OPEN_g_p_minus_1
pinned_lease_handle=nonzero_exact_full_range_live_until_cpu_completion_consumed
ipc_descriptor_tail=session@200_u64|staging_slot@208_u64|packet_capacity@216_u64|packet_profile@224_u32|ancillary_profile@228_u32|control_capacity@232_u32|rights_policy@236_u32|transient_fd_lease@240_u64|transfer_object@248_u64
ipc_completion_tail=transfer_disposition@96_u32|ancillary_count@100_u32|session@104_u64|transient_fd_lease@112_u64|transfer_object@120_u64
ipc_packet_profiles=NONE0|HANDSHAKE1_payload144_packet224|SURFACE_CONTROL2_body4096_packet4208|SURFACE_BULK3_body1048576_packet1048688|ACTOR_LOCAL4_body65796_packet65908|LAUNCHER_CONTROL5_body128_packet240
ipc_staging_profiles=NONE0_bytes0|HANDSHAKE1_bytes256|SURFACE_CONTROL2_bytes8192|SURFACE_BULK3_bytes1052672|ACTOR_LOCAL4_bytes66048|LAUNCHER_CONTROL5_bytes256
ipc_ancillary_profiles=NONE0_control0|RECEIVE_CREDENTIALS_ONLY1_control32|RECEIVE_CREDENTIALS_AT_MOST_ONE_FD2_control52|RECEIVE_EXACT_ONE_FD_ONLY3_control20|SEND_EXACT_ONE_FD4_control20
ipc_cmsg_layout=linux_x64_cmsghdr16_ucred12_int4_CMSG_SPACE_ucred32_CMSG_LEN_int20_CMSG_SPACE_int24_max_receive_control52
ipc_rights_policy=FORBID0|TRANSIENT_SEALED_DATA1
ipc_transfer_disposition=NONE0|NOT_TRANSFERRED1|TRANSFERRED_REMOTE_OWNED2|OWNERSHIP_UNCERTAIN3
transient_registry=TransientDataFdLeaseV1[24]|size128|align64|FRAME8|GPU16|never_FdCapabilityRegistry
transient_states=FREE0_BUILDING1_SEALED2_SEND_RESERVED3_SEND_ENTERED4_REMOTE_OWNED5_CLOSED6_RETIRED7
transient_send=SEALED_to_SEND_RESERVED_prepare|pre_submit_cancel_to_SEALED|reactor_claim_to_SEND_ENTERED|one_sendmsg_only|negative_return_CLOSED_NOT_TRANSFERRED|exact_success_close_local_REMOTE_OWNED|positive_short_REMOTE_OWNED_UNCERTAIN_kill_reap|ACK_or_reap_CLOSED|no_rearm_or_retry_after_SEND_ENTERED
cancel_word=generation_high32_reason_low32|zero_reason_at_ARMED|closed_reason_CAS_then_full_control_CAS
epoll=EPOLLIN:0x00000001,EPOLLOUT:0x00000004,EPOLLERR:0x00000008,EPOLLHUP:0x00000010,EPOLLRDHUP:0x00002000,EPOLLONESHOT:0x40000000
SIGNAL|kind=1|fd=nonblocking_cloexec_signalfd|events=0x40000019|buffer=output_exact_128|syscall=read_once|success=bytes_128_flags_0|eof=CORRUPT|partial=CORRUPT
TIMER|kind=2|fd=Kernel_created_nonblocking_cloexec_timerfd|events=0x40000019|buffer=output_exact_8|prepare=reserve_all_credits_then_timerfd_create_CLOCK_MONOTONIC_and_settime_TFD_TIMER_ABSTIME_one_shot_exact_deadline|syscall=read_once|success=bytes_8_flags_0|eof=CORRUPT|partial=CORRUPT
TIMER_close|after_completion_CONSUMED_unregister_then_close_capability_exactly_once_before_descriptor_FREE_or_RETIRED
NETWORK_READ|kind=3|fd=nonblocking_connected_stream_socket|events=0x40002019|buffer=output_1..65536|syscall=recv_MSG_DONTWAIT_once|success=bytes_1..capacity_PARTIAL_RESULT_if_lt_capacity|eof=OK_bytes_0_flags_0
NETWORK_WRITE|kind=4|fd=nonblocking_connected_stream_socket|events=0x4000001c|buffer=input_1..65536|syscall=send_MSG_DONTWAIT_MSG_NOSIGNAL_once|success=bytes_1..capacity_PARTIAL_RESULT_if_lt_capacity|eof=OS_ERROR_EPIPE
FILE_WATCH|kind=5|fd=nonblocking_cloexec_inotify|events=0x40000019|buffer=output_16..65536|syscall=read_once|success=whole_inotify_records_flags_0|eof=CORRUPT|partial=CORRUPT
HOST_IPC_READ|kind=6|fd=nonblocking_connected_unix_seqpacket_SO_PASSCRED|events=0x40002019|buffer=one_preallocated_exact_profile_staging_max1052672|syscall=one_recvmsg_DONTWAIT_CMSG_CLOEXEC_no_PEEK_no_input_TRUNC|success=one_consumed_exact_packet_one_credentials_no_rights_flags_0|MSG_TRUNC_or_MSG_CTRUNC=RESOURCE_EXHAUSTED_bytes_0_close_session|eof=OK_bytes_0_flags_0
HOST_IPC_WRITE|kind=7|fd=nonblocking_connected_unix_seqpacket|events=0x4000001c|buffer=input_exact_profile_max1048688|syscall=one_sendmsg_DONTWAIT_NOSIGNAL|no_fd=ancillary_NONE_rights_FORBID|one_fd=ancillary_SEND_EXACT_ONE_FD_rights_TRANSIENT_SEALED_DATA_exact_cmsg_len20|success=one_exact_packet|negative_fd_send=NOT_TRANSFERRED_no_rearm|positive_short_fd_send=OWNERSHIP_UNCERTAIN_kill_reap|eof=OS_ERROR_EPIPE
payload_digest=read_zero_write_sha256_complete_input
output_digest=read_sha256_completed_bytes_write_payload_digest
cancel_before_claim=CANCELED_bytes_0_CANCELLATION_OBSERVED
cancel_after_claim=actual_status_detail_bytes_plus_CANCELLATION_OBSERVED
state_edges=FREE_to_RESERVED_prepare|RESERVED_or_ARMED_to_CANCELING_pre_claim_cancel|RESERVED_to_ARMED_submit|ARMED_to_COMPLETING_reactor_claim|cancel_word_recheck_then_COMPLETING_or_CANCEL_REQUESTED_to_CANCELING_before_syscall|COMPLETING_to_CANCEL_REQUESTED_post_claim_cancel|detach_direction_before_COMPLETING_or_CANCEL_REQUESTED_to_COMPLETED_actual_result|COMPLETING_to_ARMED_EAGAIN_after_combined_one_shot_MOD|detach_direction_before_COMPLETING_or_CANCEL_REQUESTED_to_CANCELING_EAGAIN_with_closed_cancel|detach_direction_before_CANCELING_to_CANCELED_reason_completion|COMPLETED_or_CANCELED_to_FREE_next_generation_after_CONSUMED|any_to_RETIRED_only_generation_exhaustion
EAGAIN_race=combined_MOD_survivors_while_COMPLETING_then_CAS_to_ARMED|canceler_retries_ARMED_to_CANCELING_or_COMPLETING_to_CANCEL_REQUESTED|CAS_loss_to_CANCEL_REQUESTED_detach_exact_direction_then_CANCELING|closed_cancel_word_prevents_rearm
observed_cancel=actual_result_flag_iff_terminal_predecessor_CANCEL_REQUESTED|closed_cancel_word_with_lost_control_CAS_is_ignored
cancel_loser=COMPLETED_or_CANCELED_or_RETIRED_returns_INVALID_STATE_no_completion_mutation|initiator_that_won_reason_and_observes_same_generation_CANCELING_is_OK_helped
completion_lifecycle=FREE_BUILDING_READY_CLAIMED_CONSUMED_then_next_generation
rearm=only_EAGAIN_non_transient_or_nonselected_survivor_same_registration_generation_one_combined_current_direction_mask|transient_SEND_ENTERED_never_rearms
completion_storage=result_ptr_nonzero_aligned_64_result_bytes_exact_128
```
<!-- TETRA-AUTHORITY-DIGEST-V1
entry_id=8858ea7811c212478b470284fc724e82405e8297dd46fe85fbcb1ceed1668d7f
payload_sha256=c1320254029143649b2d599b046028b17dd0174f969feb0ed423bd9d633cf6fd
-->

Its SHA-256 is
`c1320254029143649b2d599b046028b17dd0174f969feb0ed423bd9d633cf6fd`. It is
the exact `contract_digest` in every reactor descriptor and evidence row. The
Kernel layout digest independently binds the
field offsets. A mismatch or nonzero reserved/descriptor flag rejects before
`RESERVED`.

The CPU worker acquire-consumes each completion, validates every generation
and digest, copies only into the declared span, then releases the pin.
Shutdown stops admission, cancels registrations, drains completions, proves
zero descriptors and pins, closes ordinary registered fds and joins the one
owner. A launch-bound control-seal fd is outside this registry and survives
only through the REQUIRED terminal controller checkpoint.

## 13. Surface and Actor admission order

Items 1 and 2 are independent preparatory lanes and may run in parallel; item
3 is their deterministic integration join. The numbering after that join is a
hard admission order, not a global serialization rule for disjoint work.

1. Implement and prove `PreparedRasterPlan` with a serial oracle.
2. Implement Kernel core and memrt binding independently.
3. Admit Surface only; prove byte-exact 1..4 lanes and bounded resources.
4. Migrate Actor r15/runtime state and compiler safe points with N=1 parity.
5. Prove N=2 exclusive execution, then work stealing and FIFO fairness.
6. Admit ActorDomain and enable its network/timer/watch descriptor classes on
   the already-running mandatory reactor.
7. Add BlockingIODomain.
8. Run combined Surface/Actor QoS, cancellation and shutdown evidence.

Actor and Surface domains are never activated together before step 6.

## 14. Compatibility boundary

- The ABI is private to compiler-generated Linux-x64 objects.
- Kernel provider and dispatch digests are both embedded in objects and link
  reports. A missing, reordered or changed digest requires rebuild.
- The program-dispatch grammar digest versions only serialization. Note offset
  176 and Runtime identity always use the same program's concrete-row digest;
  these two namespaces are never compatible or substitutable.
- A memrt-only object remains valid without Kernel symbols.
- A Kernel-only object uses WorkerLocal with zero memrt fields.
- Current Actor v1 plus Kernel or memrt v2 is a compile-time incompatibility.
- Reactor objects must carry the exact IPC descriptor/completion tails and
  current reactor digest. The former reserved-zero tail and two-call Host
  receive contract are stale ABI, not a compatible reader mode.
- A transient-data lease handle and an fd-capability handle are disjoint type
  namespaces; neither may be reinterpreted or migrated by numeric equality.
- wasm32 consumes domain semantics sequentially but links no Linux provider.
- macOS/Windows build-only objects cannot claim Kernel runtime support.

There is no compatibility wrapper, fallback pool or symbol alias. An ABI change
requires `tetra.exec.provider.v2` or a separately versioned capability contract.

## 15. Negative examples

The following must fail closed:

- a second general-purpose pool or a second Kernel instance;
- duplicate or reused physical ID;
- lane, Actor or TLS generation substituted for a Kernel handle;
- Kernel load, decode, copy, mirror or write of the packed memrt control at
  offset 56; state-only CAS, unconditional exchange, relaxed lifecycle access,
  reserved-bit acceptance, generation zero/wrap/reuse or any illegal edge;
- final detach through restored `%fs:56` rather than
  `[retained_memrt_tls_base+56]`, DETACHED before FS restoration, access after
  DETACHED or binding/stack retirement before DETACHED;
- a concrete program-dispatch registry containing grammar/metavariable text,
  count/row mismatch, unsorted or duplicate ID, noncanonical decimal/hex/lane
  policy, or domain kind other than Surface/Actor;
- grammar digest, placeholder digest, zero sentinel, stale-program digest or
  hash of nonconcrete rows in `.note.tetra.exec.v1` offset 176;
- syscall other than clone3/435, any noncanonical clone_args byte, flags other
  than `0x01bd0f00`, wrong stack base/class size, auxiliary TLS not zero,
  pre-proof CALL/TLS relocation, or SSP/status/lock/r15/FS/WorkerLocal mismatch
  before READY;
- WorkerShadow mapping not exactly 8,192 bytes/69 rows/3,776 zero-tail bytes,
  variable indexing, wrong fixed class row, WorkerLocal 176/184 substitution,
  auxiliary WorkerLocal, stale row generation or a second SSP/token table;
- rcx/r10 argument substitution, red-zone use, altered FS base, nonzero
  direction flag, stack-alignment drift or undeclared volatile preservation;
- reactor with inherited memrt FS or nonzero r15;
- Surface plan/lane/Host/DRM/GPU-broker or Actor-network-broker evidence that
  contains a memrt TLS base, state or generation, or any such auxiliary thread
  attached to memrt;
- stale, zero, wrapped, mixed or cross-kind handles;
- partial, reordered or wrong-digest provider/consumer;
- callback pointer, JIT entry or unrecognized entry ID;
- asynchronous signal delivered to an auxiliary thread, mutable signal mask or
  handler installation after initialization;
- `clone`, `clone3` or `unshare` outside the generated Kernel activation range
  or after READY;
- Surface Host retaining the runtime mask, consuming a runtime signalfd record,
  missing SIGTERM shutdown or surviving a failed pre-exec mask reset;
- lost wakeup, double submit/join/cancel or descriptor mutation before join;
- Actor running on two workers or Actor frame containing saved r15;
- Actor WAIT with a substituted MAILBOX/TASK_JOIN/TASK_SCOPE kind or a target
  not matching the complete ActorSlot waiter word; coordinator WAIT with a
  stale owner generation, old 24-byte target interpretation, truncated join
  generation, or target mutation after ARMING;
- out-of-span Surface write or shared mutable worker scratch;
- fifth blocking worker, 257th blocking descriptor or reactor capacity
  overflow;
- malformed blocking path/range/flag, stale pin/generation, duplicate
  completion, cancellation before and after syscall entry, and descriptor
  recycle before CPU-owned pin release;
- SHADOW_MAP/UNMAP with an fd, epoll direction, pin or IPC field; wrong slot,
  map generation, sidecar state/result/token/range; second per-Actor credit;
  map/unmap from CPU/blocking or an unmanifested reactor IP; more than 64
  immediate operations without epoll service; duplicate unmap or reuse after
  ambiguous unmap;
- fd-reference overflow, CLOSE with one live ordinary reference, CLOSE retry
  after EINTR, capability recycle before registration generation advance, or
  forced shutdown close across a live reference;
- second READ or second WRITE waiter on one capability, duplex same-fd double
  ADD, readiness carrying a stale registration generation after numeric-fd
  reuse, terminal publication before direction detach, or close with either
  direction nonempty;
- unexpected MOD/DEL failure on an attached direction, a 65,537th registration,
  and OPENAT2 with NUL, an absolute path or a `..` component;
- raw-fd provider/source/environment injection, an unlisted inherited fd,
  duplicated OS authority, post-READY authority import, unauthenticated import
  channel, two received fds, ancillary truncation, replayed import sequence,
  wrong peer-executable digest, or import 65/257 across its authority/process
  cap;
- `MSG_PEEK`, input `MSG_TRUNC`, length-derived allocation, missing/duplicate
  credentials, `MSG_TRUNC`/`MSG_CTRUNC`, packet profile cap+1, queue-credit
  cap+1, malformed/extra cmsg, received right on runtime Host input, or fd-count
  drift after any rejection;
- transient memfd in `FdCapabilityRegistryV1`, unsealed/writable/wrong-digest
  transfer, raw fd in a descriptor/completion, second send after SEND_ENTERED,
  EAGAIN rearm of a claimed fd send, premature remote-credit release, ACK before
  Host close, uncertain transfer cleanup before pidfd reap, lease 25, frame 9,
  GPU 17 or either byte cap+1;
- creation of a socket, signalfd, timerfd or inotify from an unlisted callsite,
  wrong creation flags, imported socket listener/type mismatch, directory
  identity mismatch, or admission publication before registration binding;
- shutdown with live tickets, domains or reactor descriptors;
- final trim followed by a nonzero root `worker_count`, `live_count`,
  `live_logical_bytes`, `remote_count`, `remote_logical_bytes` or
  `nonprocess_domain_count`, even when every route is revoked; a nonprocess
  authority in `ISSUING`, `ACTIVE` or `REVOKING`; a domain in `CLOSING` or with
  nonzero `operation_pins`; or typed-directory operation count one;
- wrong writer/state on root `ACTIVE -> QUIESCING`, missing
  `QUIESCING -> TEARDOWN_RETRY` after the first successful nonroot unmap, root
  access after root `munmap`, writing authority offset 160 as the manifest
  digest, or skipping `MEMRT_TEARDOWN -> ROOT_COMMIT -> ROOT_GONE`;
- skipping `ROOT_GONE -> EXTERNAL_TEARDOWN -> EVIDENCE -> SEALED` for any entry
  count, using a second evidence thread, or sealing without COMPLETE exact
  counts and two identical verified snapshots;
- a user-defined, duplicated, forged-name, requirement-bit-forged or stale
  copied lifecycle profile/authority/mutable/evidence/plan relocation; an
  authority relocation from an object not pinned by the runtime-object manifest;
- standalone profile with nonzero Kernel or maintenance digest, combined profile
  with either digest zero, expected-mask substitution, Surface render/text XOR,
  or a profile/configuration/freeze/directory mask mismatch;
- lifecycle generation other than the sole value 1, `FROZEN/NONE`, a Kernel-
  named writer, a second coordinator, rewritten main TID/handle/profile, or an
  unpublished combined init without the exact bootstrap receipt;
- reentrant init during CLAIMING, mismatched MEMRT_INITIALIZING provenance,
  `INIT_ABORTED` before Kernel-row revocation, nonzero scrubbed bootstrap bytes,
  or an `INIT_ABORTED -> CLAIMING` transition;
- owner-map alias/overlap/shared page, partial `mprotect`, any protection error,
  a writable reopen, receipt/map tuple substitution, undefined terminal-proof
  preimage or unordered/duplicate child-receipt Merkle leaf;
- duplicate/reentrant/wrong-state freeze transaction, caller-injected plan
  pointer, configuration substitution, missing mandatory allocator/root row,
  duplicate optional row, `kind != stage + 1`, cached-source row, stale Island
  generation, wrong retention ordering, pointer/generation/metadata presence
  disagreement, wrapping/overlapping extent or nonzero unused PlanV5 row;
- zero/duplicate retention sequence, ordinal used as retention rank, missing or
  extra RETAINED owner, reserved/retained count or byte-sum inequality,
  decrement underflow, owner-row mutation, retry suffix-counter mismatch or
  nonzero Island credits before stage 1;
- global cursor, terminal cursor equal entry count, bitmap/stage/prefix mismatch,
  wrong pre-syscall kind/errno, two-reseal stage advance or empty-stage count;
- optional membership inferred from generation/counter/flag, present direct
  rejected at zero issued/epoch, present worker/span rejected at zero count,
  absent immutable remote/domain bytes forced zero, pending pointer/base
  mismatch or completed cleared pointer used to rederive/remove its Plan row;
- sealing evidence before all three records verify, nonzero plan/evidence tail,
  writable plan/evidence alias or reopen, and promotion of raw addresses,
  content IDs, TIDs or generations outside restricted local `0600` evidence;
- REQUIRED control receipt with wrong memfd identity/mode/flags/link/initial
  size/seals, MFD_CLOEXEC omission, fd 198/199 or F_GETFD/F_GETFL mismatch,
  partial/zero write, ninth EINTR, deadline regression/expiry, wrong final
  seals/size/reread, raw-record-only promotion, or DISABLED sink writing;
- creator OS-thread exit while controller process lives, wrong/missing
  PDEATHSIG or parent double-check, a credential/file-capability transition,
  worker launched after candidate stop, unbound/reused worker pidfd/start/exe,
  worker without exact no_new_privs/seccomp or trace receipt, kernel dumpable
  not zero, proc-directory delivered before both receipts, wrong ordered fd
  bundle, missing fmode bit 30, old-mm revocation drift or capability fallback;
- worker network/exec/fork/clone/signal/ptrace/process_vm_writev/proc-mem attempt,
  task count other than one, wrong pidfd/attempt WSTOPPED, controller-only stop,
  receipt-derived addresses, maps-only alias claim, nonidentical maps or pass
  bytes, anything other than exact 22 successful no-EINTR `pread64` calls and
  1,073,152 bytes, unsealed/unreplayed result or snapshot receipt, or first-pass-only
  retention;
- controller death without killing/reaping both children, capture-deadline
  reset/reuse, SIGCONT with non-NULL siginfo, missing pre-send WSTOPPED or
  post-send WCONTINUED, premature/external/coalesced CONT, wrong SI_USER
  PID/UID, missing zero-timeout `rt_sigtimedwait`, child revoke before CONT
  authentication, or final capture receipt before clean exit;
- return, callback, identity clear or completion after SEALED but before control
  R--/NX seal, all-extent rehash and required receipt seal; control alias,
  reopen, mutation, nonzero tail or post-seal provider write;
- odd stable evidence sequence, sequence wrap, manifest generation not starting
  at 1, retry-count reset, `pre + post > 64`, deadline extension or clock
  regression;
- Memory-root, directory or Runtime-row access after ROOT_GONE, memrt unmapping
  another subsystem, Runtime unmap before Actor/Task, or revoking the main
  WorkerLocal/handle and clearing r15 before SEALED;
- a structured/join deadline allocated from the ordinary TIMER descriptor
  pool, a scope pointer stored in `KernelDeadlineServiceV1`, a second timerfd,
  heap padding entry 4,097..4,111 made nonzero, FIRED overwritten before ACK,
  unbind before QUIESCED or reactor access after QUIESCED;
- missing, duplicate or public deadline-control eventfd/registration; any
  header offset 1128..1176 changed or omitted; flags other than exact
  `0x00080800`, including EFD_SEMAPHORE; short, zero or failed eventfd read;
  EAGAIN accepted without saturated-readable proof and the durable dirty bit;
  service `CLOSED=4` accepted as an alias for QUIESCED=4; node offset 120 zero,
  mutable or different from the authenticated full owner generation while
  BOUND through consumed QUIESCE_ACK; owner scrub before acquire QUIESCED;
- dirty publication before, during and after selected-mask removal; clearing
  an unselected bit; a CAS retry or whole-word exchange; two selector toggles
  during a stable read; mixed desired payload apply; selected dirty while
  FIRED/BUILDING/READY/CLAIMED/CONSUMED; all 4,097 bits before one eventfd read;
  epoll sleep with a dirty bit or due minimum; invalid last-word bit; duplicate
  heap owner or reverse-index mismatch; insert, decrease, increase and remove
  at root/middle/leaf;
- two selectors racing one ready bit, a zero-old selector reading events or
  notifying, ready clear racing FIRED or QUIESCE_ACK, two workers claiming one
  completion, completion overwrite, or illegal event combination after a
  winning clear;
- 4,097 simultaneous expiries under continuous dirty churn with separate
  apply64/fire64 budgets and 65 productive fire quanta; stale epoll readiness
  and its sole legal EAGAIN; short/zero timerfd read; injected post-READY
  settime failure; cancel-versus-expiry; stale owner generation;
- a shutdown proof claiming one 65-turn sweep, omitting or reordering pending
  fire, fire ACK, terminal-disarm apply or quiesce ACK, exceeding 260 productive
  deadline quanta without a fail-closed outcome, or claiming hard real time;
- request at `REQUEST_MAX-1`, final-sequence non-disarm use, final completion
  ACK attempting next-generation EMPTY, node retirement before QUIESCED,
  same-generation reuse or generation-namespace substitution; and shutdown
  with dirty, heap, READY, FIRED, ACK, QUIESCING or QUIESCED at every step;
- P=1 shutdown with WAITING Actor cleanup, Surface CONTROL_COMPLETION, memrt
  remote maintenance or signalfd completion; futex wait while any CPU predicate
  operand is true; recursive Actor-stack progress during QUIESCING;
- dirty-tree, old-producer or wrong-profile evidence promotion.

## 16. Verification and evidence gates

Required focused evidence:

- provider/consumer/layout canonicalization and digest tests;
- topology tests for dynamic affinity, cpuset, nested cgroups and malformed data;
- P=1, P=2, P=4 and P=64 behavior;
- every clone, stack, activation, detach and join fault edge, including exact
  `0x01bd0f00`, auxiliary TLS argument zero, first-instruction r15 clear and raw
  FS-zero proof before READY;
- independent exact replay of the 2,117-byte TLS leaf and SHA-256; generated
  Go/JSON golden equality; compile-time 512-byte slot, 512 alignment and offset
  56 assertions; every legal and illegal full-word transition; reserved-bit,
  generation 1/16,384 and allocation 16,385 fault cases;
- controlled model P=1/2/4/64, native P=1/P=2 on every promotion runner and
  native P=64 only on the capability-qualified V1-042 external producer
  frozen in `execution_kernel_memrt_binding_v1.md`; P=64 cannot silently lower,
  and `NOT_APPLICABLE_CAPABILITY` is nonpromotable;
- symbol/mode-scoped disassembly and address-scoped final-detach evidence
  proving successful FS restoration precedes the sole absolute
  `[retained_memrt_tls_base+56]` CAS, with no TLS-relative or post-DETACHED slot
  access;
- guard-page and clear-tid tests;
- signal-storm tests with a TLS-touching forbidden-handler fixture, signalfd
  ownership and synchronous-fault termination;
- native clone-site manifest scan and post-READY seccomp rejection;
- generic WAIT model/native races for all three ActorSlot target kinds and the
  coordinator owner-row target, including ARMING/NOTIFIED/PARKED and stale full
  generation substitutions;
- singleton deadline-service layout arithmetic, 65-word bitmap sweeps,
  4,097-owner heap ordering, 33-candidate owner reduction, FIRED/ACK/QUIESCE
  races, inactive-lane publication, one selected-mask `fetch_and`, stable
  double-read, returned-old ready winner, no-sleep backlog proof, durable
  QUIESCED ownership handoff, every terminal generation reserve, bind/unbind
  and shutdown-zero proof, plus static proof that structured deadlines allocate
  no ordinary TIMER descriptor or scope pointer;
- release/acquire model tests and native lost-wakeup stress;
- `/proc/<pid>/task` and strace clone/futex/epoll evidence;
- model and native stress for full-control fd reference/close races, duplex
  one-shot registration, simultaneous read/write cancellation, stale queued
  epoll tokens and numeric-fd reuse;
- bootstrap/import fixtures for peer credential, pidfd, executable digest,
  challenge binding, SCM_RIGHTS envelope/cmsg parsing, class/flag identity,
  pre-READY revocation and closure of every rejected received fd;
- local IPC 0/1/2/3/253-right probes, fd-count conservation, one destructive
  receive trace, static no-`MSG_PEEK` callsite scan, all packet caps/credits and
  truncation/cancel/shutdown races;
- transient lease state-model and syscall evidence for exact one-send,
  not-transferred/transferred/uncertain dispositions, no rearm after claim,
  local close before completion, ACK after Host close and pidfd-reap cleanup;
- idle zero-wakeup and bounded thread/RSS evidence;
- Surface serial versus 1..4-lane byte equality with guard sentinels;
- Actor N=1 parity, N=2 exclusivity, migration, safe-point and fairness stress;
- combined Surface/Actor QoS and shutdown fault matrix.
- native linker tests for the exact lifecycle RData/NOBITS symbols, page extent,
  relocation allowlist and forged/stale object rejection;
- PlanV5 arithmetic, min/max/optional-presence vectors, exact fixed extents,
  retained ordering, pairwise-disjoint checked ends, empty-stage completion,
  whole-capacity hash, R--/NX seal/rehash and fixed receipt replay;
- exhaustive pointer-only membership with legal present-zero metadata and
  post-success cleared-pointer retry, plus every stage-local cursor/bitmap/
  count/errno tuple and terminal cursor-zero exception;
- stage-0 bijection/counter-sum vectors and fault after every retained prefix,
  proving checked decrements, immutable owner rows and zero credits at stage 1;
- terminal control-page seal and all-three-extent rehash, REQUIRED/DISABLED
  sink profiles, fd 198-to-199 transfer and independent F_GETFD/F_GETFL proof,
  exact receipt/write/seals/reread, EINTR/memrt-deadline faults and task-count-one
  self-stop;
- external two-sample trace receipts for candidate and worker, kernel-owned
  dumpable-zero and credential retention, locked creator-thread/PDEATH fault
  matrix, ordered seven-fd procfs adoption, worker no_new_privs/seccomp proof,
  and controller-death kill/join/reap of both children;
- exact two maps and two 11-call/536,576-byte extent passes, 22 successful
  no-EINTR `pread64` calls and 1,073,152 bytes, all-six-extent retention, sealed worker
  result replay and pre-CONT snapshot receipt;
- blocked SIGCONT sender-siginfo probe, pre-send WSTOPPED/post-send WCONTINUED,
  external/coalesced CONT negatives, post-CONT ptracer/dumpable clear, clean exit
  and final release-capture object-digest binding;
- exhaustive model tests for every legal lifecycle tuple and transition,
  standalone and combined init admission, terminal no-retry and bootstrap
  release/acquire equality replay;
- freeze-set mask projection/equality tests, all five raw receipt scanners,
  terminal-proof and ordered child-Merkle vectors, `mprotect` partial-VMA fault
  injection and post-freeze write rejection;
- pre/post-root unmap fault injection proving the shared absolute deadline,
  combined failure cap, stable even-sequence reads, no root access after unmap
  and retained MAIN_CPU identity through authenticated CONT revalidation.

Every report binds clean full HEAD, binary hash, provider/consumer/layout and
memrt companion digests, topology inputs, selected P, resource profile,
producer/validator/schema/command/toolchain/environment digests and raw artifact
hashes.

Terminal evidence has one exact acyclic edge set. L is launch receipt, M raw
160-byte runtime receipt, S pre-CONT snapshot, E candidate-exit receipt, X final
capture, Y `RawEvidenceCaptureReceiptV1` and V the independent verdict. X
consumes exactly L/S/E. Y consumes ordered `[M,S,X]` plus the frozen raw root,
without L/E duplication or a self-edge. V consumes Y plus RTM/callsite/seccomp
proof. Public projection directly consumes only redacted Y and V.

Changing any bound field invalidates the report and every transitive consumer.
Historical reports, generated templates and a Graphify commit marker are not
admission evidence.

Migration is rebuild-only: introduce the canonical TLS leaf and pure generated
projection, make the lifecycle binding consume it, rebuild all twelve v2
extension symbol contracts and the ordered 6+12=18 full provider, then rebuild
every Kernel/memrt object, cache, LTO product, task proof and evidence report.
The six-symbol v1 prefix and symbol order remain unchanged. A stale lifecycle
or provider object rejects before Kernel selection; no adapter, alias,
nineteenth symbol, second TLS identity or older-provider fallback exists.

## 17. Review evidence

Independent primary reviewers:

- `/root/p03_execution_kernel` — physical executor, ABI, lifecycle and failure
  audit;
- `/root/p04_memory_tls_abi` — TLS, WorkerBinding, generation and allocator
  audit.

Cross-review, rebuttal, performance/security review and final red-team results
are recorded under
`.workflow/tetra-v1-roadmap-ultra-rearchitecture/reviews/` and `debates/`.
These agent records are technical review evidence, not human signatures.

The packed TLS successor additionally has independent reviews from
`/root/p174_memory_kernel`, `/root/p176_surface_toolchain`,
`/root/p177_topology_oracle` and `/root/p178_actor_concurrency_oracle`, as
recorded by P180. They are internal agent reviews, not human approvals.

## 18. Residual risks and nonclaims

- This architecture has not yet been implemented or promoted.
- Exact measured performance, idle power and RSS remain future evidence.
- No macOS, Windows or wasm threaded Kernel runtime claim is made.
- No lock-free mailbox, wait-free scheduling, hard real-time or formal
  linearizability proof is claimed.
- Process-fatal handling after authenticated identity corruption is deliberate.

## 19. Change control

Any change to ownership, provider order/signature, canonical bytes, layout,
TLS control state or full-word transition, absolute-detach order, entry range,
generation rule, memory ordering, topology algorithm, thread or
queue bound, clone flags/trampoline, IPC/cmsg profile, transient-fd state,
one-send ownership, domain lifecycle, fatal behavior or compatibility boundary
requires:

1. a new autonomous decision record with source digests and three alternatives;
2. ABI version/capability revision where externally observable;
3. negative tests for old/mixed/stale objects;
4. fresh independent Kernel, Memory, Actor, Surface, security and evidence
   reviews;
5. invalidation and regeneration of all affected reports.

Generated outputs, historical reports, templates, implementation convenience
and publication gates cannot silently amend this contract.

## 20. Security-authority projection

This projection is the narrow authority for Kernel ownership and lifecycle.
It deliberately excludes Linux mechanism details, memrt binding, trace
isolation and release evidence, which remain separate graph nodes.

<!-- BEGIN EXECUTION_KERNEL_SECURITY_V1 -->
```text
schema=tetra.security.execution-kernel.v1
decision=TD-002
implementation_owner=V1-041
parent.LINUX_CONTROL_FLOW.projection_sha256=9a542e6e9f4304f60d82a6a94994aeb5d4795acbacfa2d4fcdcd7a0e35776dd0
parent.SECURITY_PRIVACY.projection_sha256=0a3f63b8587006fb0553d554f757349f92d0c9f2fcb4c3bc949eff9590d1384d
executor=ONE_PHYSICAL_CPU_WORKER_POOL
reactor=ONE_KERNEL_OWNED_NONEXECUTING_REACTOR
blocking=BOUNDED_KERNEL_OWNED_NONEXECUTING_LANE
worker_identity=ONE_OS_THREAD_ONE_SLOT_ONE_NONWRAPPING_GENERATION
tls_owner=MEMRT_PACKED_FS56_CONTROL_KERNEL_OPAQUE_BASE_ONLY
lifecycle=NEW_STARTING_RUNNING_DRAINING_STOPPED_FAILED
submission=BOUNDED_RESERVATION_THEN_PUBLICATION
wakeup=SEQUENCE_PREDICATE_NO_LOST_WAKEUP
actor_execution=ONE_ACTOR_ONE_WORKER_AT_A_TIME
shutdown=STOP_DRAIN_RESTORE_FS_ABSOLUTE_DETACH_REVOKE_JOIN_UNMAP
identity_corruption=PROCESS_FATAL_EXIT_GROUP_70
second_pool=FORBIDDEN
second_worker_identity=FORBIDDEN
unbounded_queue=FORBIDDEN
fallback=FORBIDDEN
```
<!-- END EXECUTION_KERNEL_SECURITY_V1 -->
<!-- TETRA-AUTHORITY-DIGEST-V1
entry_id=6ed7327c4747c1db47a7707c72092698f7e0b2cea49de7d1d902a67424866c11
payload_sha256=1ff25e7fa994d93445f92ade46b84b7fda7180d87e3b2d428d60fbcabcb7dd88
-->

The exact inner UTF-8/LF bytes with one final LF form this projection.
