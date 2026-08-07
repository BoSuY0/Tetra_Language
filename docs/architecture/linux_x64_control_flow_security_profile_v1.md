# Linux-x64 Control-flow Security Profile v1

Status: `DECIDED`

Decision ID: `P75-LINUX-X64-CET-PROFILE-V1`

Decision authority:
`user-delegated autonomous technical adjudication by GPT-5.6 Sol Ultra`.

This is the normative product-image, startup, thread, Actor/Task context,
Surface Host, broker, resource, sandbox and evidence contract for hardware
userspace shadow stacks on the v1 `linux-x64` target. It specifies future
implementation work; it is not evidence that current Go or native binaries
already satisfy it and is not a human approval.

## 1. Frozen outcome

The v1 product profile is `SHSTK=1`, `IBT=0`. It requires Linux userspace
shadow-stack support and uses hardware return-address validation for every
product image that executes Tetra runtime, Host or broker semantics. There is
no silent passive/no-CET fallback.

`linux-x64` remains the production target. Its execution boundary is:

- x86-64 CPU with `CPUID.(EAX=7,ECX=0):ECX[7] == 1` (`CET_SS`);
- Linux 6.6 or newer with `CONFIG_X86_USER_SHADOW_STACK=y`, `user_shstk` and
  syscalls 435 `clone3` and 453 `map_shadow_stack` enabled; and
- the exact UAPI/instruction behavior pinned in section 16.

Build and cross-link may run on another host. Execution without any required
capability returns deterministic `E_PLATFORM_UNSUPPORTED` before Kernel
publication, network listen, Host ticket authentication or user code. Treating
pre-CET CPUs as production-compatible is a rejected compatibility tradeoff, not
an implementer choice.

Security semantics are independent of roadmap topology, review packet counts
and historical P75/P100 status strings. The exact authority graph validates
the marked projections; implementation and runtime evidence remain separate.

```text
schema=tetra.security.linux-control-flow-binding.v3
consumer=linux_x64_control_flow_security_profile_v1
broker_worker_stack_geometry_decision=P92-BROKER-WORKER-STACK-GEOMETRY-V1
broker_worker_stack_geometry_digest=53cfcc6d7238e053923b233aede5351c92c3dcdbce175232d42d754382c46ad9
broker_arena_allocator_decision=ADR-BROKER-ALLOCATOR-V2
broker_arena_allocator_digest=d85098285b8c82e90079eafda1d94cf1a66fa9e6463ebe7310a27cb81b84d3be
trace_isolation_decision=ADR-TRACE-ISO-V1
trace_isolation_bundle_sha256=ca94b0b1bca2eafaaf9a1a468779a0f85a36bfcbe4bf3c343f094435bf679c7c
seccomp_compiler_decision=ADR-SECCOMP-COMPILER-V2
seccomp_compiler_projection_sha256=a0c48b544c05279546c8cc17b50cec1e789acfb2ce21038949f6b8f7bbfc943f
architecture_graph=docs/contracts/release/v1-security-authority-graph.v1.json
claim_scope=ARCHITECTURE_ONLY
runtime_evidence=SEPARATE_FUTURE_DOMAIN
```

## 2. Process and image classification

- Native Tetra executable: generated code plus Kernel, Memory and Actor/Task
  runtime; full sections 3..11.
- Surface Host: separate native PIE plus pinned loader/DSO closure; sections 3,
  10 and 12 with patched glibc RTLD/NPTL startup.
- `tetra-actor-broker`: separate bounded Rust static PIE; sections 3, 10 and 13
  with custom entry plus static glibc/NPTL.
- Go `tetra` CLI/compiler/LSP/package tools: build/control-plane tooling only;
  separate hardening evidence and no product SHSTK claim.
- External compositor, portal or OS helper: external dependency and no Tetra
  SHSTK claim.

The current in-process Go `tetra actor-net` broker is not promotable: Go
goroutine stack switching has no repository-proven SSP switch contract. The
production command becomes a verifier/launcher that `execveat`s the separately
authenticated `tetra-actor-broker` before binding or accepting a socket. An
in-process development shim is excluded from release archives, conformance and
production evidence. No Go process may host Kernel workers, Actor/Task
contexts, the production broker or a Surface Host.

Every native product executable is a distinct image instance and produces its
own startup/thread/ELF evidence. A PASS for one image never covers another.

## 3. Exact ELF claim

Every product image contains one canonical little-endian ELF note:

```text
namesz=4
descsz=16
type=NT_GNU_PROPERTY_TYPE_0=5
name=47 4e 55 00                         # GNU NUL
pr_type=GNU_PROPERTY_X86_FEATURE_1_AND=0xc0000002
pr_datasz=4
pr_data=0x00000002                       # SHSTK bit1; IBT bit0 clear
padding=0x00000000
```

The final feature mask of each Tetra main executable and the broker is exactly
2. The Host main executable is exact mask 2 and the bitwise intersection over
its complete executable loader/DSO closure is also exactly 2. Input admission is
typed rather than incorrectly requiring identical property bytes:

- every selected object or archive member with an allocatable executable
  section contains the SHSTK bit;
- generated Tetra, custom startup, Rust, compiler-builtins and AWS-LC Code
  inputs contain exact mask 2;
- strict-CET glibc Code inputs may contain mask 3 (`IBT|SHSTK`), a compatible
  superset; pinned Host driver Code may contain mask 2 or 3;
- an object with no allocatable executable section is classified `DATA_ONLY`
  and cannot contribute code, an IFUNC resolver, executable relocation or
  constructor; and
- a missing SHSTK bit, an untyped member or an input mask outside `{2,3}`
  rejects before link.

The independent closure producer parses the link map and records archive
digest, member ordinal, member digest, executable section flags and raw GNU
property descriptor for every selected member. Duplicate archive member names
are distinguished by archive digest plus ordinal. It separately reparses every
final loadable object. Natural GNU-property AND semantics must produce exact
mask 2; a linker-forced output note does not repair an unmarked input.
`-Wl,-z,cet-report=error` is forbidden because it also demands IBT, and
`-Wl,-z,shstk` is not evidence. A duplicate/conflicting note, permissive loader
downgrade, writable/executable segment or unclassified Code input rejects.

P68 specialized leaves retain their mandatory leading `LEA`, not `ENDBR64`.
All program dispatch is by authenticated direct edges; v1 makes no IBT claim.

## 4. Native Tetra never-return startup sequence

This section applies only to the custom no-libc Native Tetra image. Surface Host
and broker never reuse it: their exact glibc RTLD_START/NPTL paths are sections
12 and 13. The native `_start` path is hand-written assembly with no `CALL`, `RET`, TLS,
stack protector, sanitizer, profiler, allocator, libc or Tetra instruction
before step 12. All failures raw-write the fixed diagnostic and
`exit_group(70)`; the launcher maps this pre-publication result to
`E_PLATFORM_UNSUPPORTED` when capability is absent.

1. Validate initial RSP alignment and walk `argc`, `argv`, `envp` and `auxv`
   with checked u64 arithmetic under exact limits: `argc<=4096`, environment
   rows `<=256`, each string `<=65535`, total walked bytes `<=1048576`, exactly
   one `AT_PAGESZ=4096`, `AT_PHDR`, `AT_PHNUM` and `AT_ENTRY` inside the
   authenticated image.
2. Reject `GLIBC_TUNABLES`, every name beginning `LD_`, duplicate names and
   malformed `name=value`. Native Tetra accepts only its closed product
   environment; Host/broker do not enter this path.
3. Execute `CPUID(0)` and `CPUID(7,0)` and require the maximum leaf and CET_SS
   bit. CPUID absence or mismatch is unsupported.
4. Raw `prlimit64(0,RLIMIT_STACK=3,&{rlim_cur=2097152,
   rlim_max=2097152},&old)` must return zero. Readback must be exactly 2 MiB.
   This bounds the kernel's initial shadow-stack allocation; no ambient shell
   limit is authority.
5. Zero an aligned u64 and call raw
   `arch_prctl(ARCH_SHSTK_STATUS=0x5005,&word)`. It must return zero and word
   must be zero.
6. From this never-return path call raw
   `arch_prctl(ARCH_SHSTK_ENABLE=0x5001,ARCH_SHSTK_SHSTK=1)`. It must return
   zero.
7. STATUS must now be exactly 1. Any WRSS bit or extra bit rejects.
8. Execute `RDSSPQ`; require `ssp>=0x1_0000_0000`, eight-byte alignment and
   `base=ssp-2097152` page alignment. The kernel-tracked initial range is
   `[base,base+2097152)` and `ssp==base+2097152`.
9. Call `arch_prctl(ARCH_SHSTK_LOCK=0x5003,
   ARCH_SHSTK_SHSTK|ARCH_SHSTK_WRSS=3)` and require zero. Locking disabled WRSS
   is deliberate and prevents later enablement.
10. STATUS must remain exactly 1. Mutation probes
    `DISABLE(SHSTK)` and `ENABLE(WRSS)` must each return `EPERM`; STATUS and
    RDSSP must remain unchanged.
11. Publish `WorkerShadowContextV1` for the coordinator as
    `ACTIVE_NO_TOKEN`, generation 1, base/extent above, saved SSP equal current
    SSP and token address zero.
12. Only now may startup establish ordinary runtime frames and call Kernel
    initialization. Kernel publication remains forbidden until the ELF,
    seccomp and process-closure gates pass.

The path cannot enable SHSTK inside a function that will return: that would
underflow because earlier return addresses were not shadowed.

## 5. Native Tetra runtime threads use `clone3`

The old raw `clone` contract is replaced. Every runtime thread uses syscall 435
with an 88-byte zero-initialized `struct clone_args`; fields are:

```text
flags=0x01bd0f00
clone_untraced=REQUIRED
pidfd=0
child_tid=exact child-clear-tid address
parent_tid=exact parent-tid address
exit_signal=0
stack=usable normal-stack base
stack_size=class size below
tls=prepared memrt TLS base for CPU+memrt, otherwise 0
set_tid=0
set_tid_size=0
cgroup=0
```

Flags are exactly
`CLONE_VM|CLONE_FS|CLONE_FILES|CLONE_SIGHAND|CLONE_THREAD|CLONE_SYSVSEM|
CLONE_SETTLS|CLONE_PARENT_SETTID|CLONE_CHILD_SETTID|CLONE_CHILD_CLEARTID|
CLONE_UNTRACED`.
CPU/coordinator stack size is 2,097,152. Blocking and reactor stack size is
262,144. Normal stacks have one 4 KiB `PROT_NONE` guard on both sides and
16-byte top alignment.

With CLONE_VM and active SHSTK, Linux allocates a new shadow VMA of
`PAGE_ALIGN(clone_args.stack_size)` and starts child SSP at its end. The child's
first no-call instructions execute `RDSSPQ`, subtract the exact class size and
require a page-aligned base at or above 4 GiB, an eight-byte aligned top and no
overlap with its normal stack. It then raw-STATUS-checks exactly SHSTK, verifies
the inherited mutation lock by two EPERM probes, publishes its
`WorkerShadowContextV1` as ACTIVE_NO_TOKEN, establishes r15/FS as required by
its class and only then may execute a CALL or publish READY. The base/extent is
never inferred from a generic constant: it is class-specific.

`CLONE_VFORK`, old `clone`, pthread creation outside the pinned Host/broker
loader, post-READY `clone3`, zero `stack_size` and an auxiliary 2 MiB/CPU 256 KiB
swap reject. The common no-new-thread TSYNC successor closes every unmanifested
thread-creation site only while all task filter trees are still identical; role
children and acknowledgements follow it exactly as section 10 specifies.

## 6. Shadow-context authorities

`ActorSlotV1` offset 152 remains `owned_regions_reserved_zero=0`. Duplicating a
restore-token pointer in the slot is forbidden.

`ActorShadowContextV1[4096]` is one fixed 262,144-byte, 64-aligned sidecar owned
by the Actor runtime root. It is indexed only by the checked ordinal derived
from the exact 3,670,016-byte ActorTask composite mapping and reauthenticated
against the full slot generation:

| Offset | Field |
| ---: | --- |
| 0 | `slot_generation:u64` |
| 8 | `map_instance_generation:u64` |
| 16 | `context_generation:u64` |
| 24 | `shadow_base:u64` |
| 32 | `shadow_extent:u64` |
| 40 | `saved_ssp:u64` |
| 48 | `restore_token_addr:u64` |
| 56 | `state_flags:atomic_u64` |

`WorkerShadowContextV1` occupies one separate 8,192-byte, page-aligned,
RuntimeGlobal-owned mapping allocated before thread creation. It has exactly
69 fixed 64-byte rows followed by 3,776 required-zero bytes. Row 0 is main,
rows 1..63 are CPU-helper slots, row 64 is the reactor and rows 65..68 are
blocking workers 0..3. Inactive rows remain FREE; the extent and indices never
depend on P, enabled blocking count or activation success. Each row is:

| Offset | Field |
| ---: | --- |
| 0 | `worker_generation:u64` |
| 8 | `physical_id:u64` |
| 16 | `shadow_base:u64` |
| 24 | `shadow_extent:u64` |
| 32 | `saved_ssp:u64` |
| 40 | `restore_token_addr:u64` |
| 48 | `context_generation:u64` |
| 56 | `state_flags:atomic_u64` |

WorkerLocal offsets 176 and 184 become the immutable
`shadow_context_ptr:u64` and `shadow_context_generation:u64`; no other
WorkerLocal layout changes. The pointer addresses that CPU worker's exact
fixed row. Reactor/blocking threads have no WorkerLocal; their immutable
64-byte `KernelThreadStartV1` binds class, fixed row index/pointer/generation
and normal stack. Runtime-global scan/lookup, variable extent, ActorSlot
scanning, TLS substitution and a second SSP/token table are forbidden.

The low eight `state_flags` bits encode `FREE=0`, `PREPARING=1`,
`TOKEN_READY=2`, `ACTIVE_NO_TOKEN=3`, `CLOSING=4`, `CLOSED=5`; bits 8..63 are
zero. State CAS uses acquire-release success and acquire failure ordering.
Generations are nonzero/nonwrapping except Actor initial context generation
zero, which must match the entry-state ActorSlot. Field writes precede the
release transition; readers acquire the state before fields.

`TOKEN_READY` requires extent nonzero/page-multiple, range above 4 GiB,
`saved_ssp` eight-aligned inside `(base,base+extent]`,
`restore_token_addr=saved_ssp-8`, and exact 64-bit word `saved_ssp|1` at that
address. Bit 1 is zero. `ACTIVE_NO_TOKEN` requires the hardware SSP inside the
same range and token address zero. A full generation, map generation, context
generation, range or token mismatch is fatal before `RSTORSSP`.

## 7. Actor/Task mapping and lifecycle

Every live Actor or Task has a 65,536-byte normal stack with two guard pages and
one 65,536-byte shadow stack created only by the sole Kernel reactor thread:

```text
map_shadow_stack(0,65536,SHADOW_STACK_SET_TOKEN=1)
```

The CPU construction owner first atomically reserves normal+shadow+guard
credits, initializes the exact sidecar row PREPARING with slot/map generation
and reserves one existing bounded Kernel reactor descriptor. Its SHADOW_MAP
request carries the Actor ExecDomain, slot pointer/full generation,
map-instance generation, CPU owner handle and one preallocated 32-byte result.
Every fd/epoll/IPC/pin field is zero. The reactor rederives the checked ordinal,
acquire-validates PREPARING and invokes the syscall at its sole manifested
instruction pointer. It validates a page-aligned result at least 4 GiB, the
VM_SHADOW_STACK guard and the initial token at `base+65536-8` with word
`(base+65536)|1`, then publishes the fixed result and completion. The CPU
acquire-consumer alone writes range/SSP/token and releases TOKEN_READY. Any
failure scrubs the unpublished row and rolls credits back; it never publishes
a normal-only Actor. `WRSS` is never enabled or used.

Teardown pivots to a scheduler first. The CPU owner proves TOKEN_READY and no
WorkerShadow/Actor lifecycle can name an SSP in the range, CASes CLOSING and
submits SHADOW_UNMAP through the same bounded descriptor pool. The reactor
reauthenticates generation/range/state and is the only thread that invokes the
manifested `munmap(base,65536)`. After success the CPU consumes completion,
scrubs the row and publishes CLOSED/FREE. A syscall or validation failure is
fatal with the mapping retained; no second unmap or slot reuse follows.

All pivots are `worker scheduler shadow <-> Actor shadow`. Actor-to-Actor,
Task-to-Actor, cross-worker scheduler-token sharing and direct reuse of an old
slot generation are forbidden.

### Scheduler to Actor

1. The worker is RUNNING owner, its `WorkerShadowContextV1` is
   ACTIVE_NO_TOKEN, and the Actor row is acquired TOKEN_READY with exact normal
   RSP/context and lifecycle identities.
2. Save scheduler RSP and current RDSSP. CAS Actor TOKEN_READY to
   ACTIVE_NO_TOKEN before consuming its token; failure leaves hardware
   untouched.
3. Execute adjacent `RSTORSSP [actor.restore_token_addr]` then `SAVEPREVSSP`
   in call-free assembly. RSTORSSP consumes `saved_ssp|1`, writes old scheduler
   SSP with busy marker `|3` at the target and selects that target. SAVEPREVSSP
   consumes the busy marker, advances Actor SSP to saved_ssp and writes
   `old_scheduler_ssp|1` at `old_scheduler_ssp-8`.
4. Reread the new scheduler token, publish WorkerShadow TOKEN_READY with its
   saved SSP/token and checked-incremented context generation, set normal RSP to
   the Actor entry top or saved frame, and either CALL the initial entry wrapper
   or JMP the authenticated resume RIP. No CALL/RET occurs between RSTORSSP and
   the normal-RSP switch.

### Actor to scheduler

1. Compiler safe-point assembly writes the exact 48-byte normal switch frame
   and all typed caller-saved spills while the slot remains exclusively RUNNING.
   It reads Actor SSP with RDSSP and computes the next nonwrapping context
   generation.
2. Acquire the same worker's TOKEN_READY row and token word, then CAS it to
   ACTIVE_NO_TOKEN.
3. Execute adjacent RSTORSSP/SAVEPREVSSP. This creates and rereads the Actor
   restore token at `old_actor_ssp-8` and activates only that worker scheduler.
4. Switch normal RSP to the saved scheduler RSP. Publish Actor saved SSP/token
   and context generation, release-CAS Actor ACTIVE_NO_TOKEN to TOKEN_READY,
   then publish the matching ActorSlot normal RSP/context pair before the
   lifecycle release transition out of RUNNING.

The lifecycle word is the atomic publication barrier for the normal-RSP and
SSP pair. A new worker may read neither until its successful acquire RUNNING
claim; it must require ActorSlot context generation equals sidecar context
generation and the saved normal frame/stack map/RIP are exact. The first entry
uses generation zero; each completed handoff increments once. Wrap is fatal.

Natural return, cancellation and failure first pivot back to the scheduler.
Only while the scheduler shadow is ACTIVE_NO_TOKEN may teardown move Actor
TOKEN_READY to CLOSING, verify no hardware SSP lies in the Actor range, call
the sole manifested `munmap(base,65536)` lifecycle site, scrub the sidecar and
publish CLOSED/FREE for a successor slot generation. Worker exit requires its
scheduler shadow ACTIVE_NO_TOKEN, every owned Actor context TOKEN_READY or
terminal, and no SSP inside an Actor mapping.

## 8. P68 shadow-depth proof

P68 keeps its exact balanced direct `JE rel32` tail tree. For an initial entry:

```text
scheduler entry wrapper CALL trampoline
trampoline CALL dispatcher
dispatcher JE rel32 leaf                     # no shadow-stack push
leaf RET -> trampoline                       # consumes dispatcher CALL
trampoline RET -> scheduler entry wrapper    # consumes wrapper CALL
```

The leaf's leading P61-row `LEA` and its RET remain exact. A failure path raw
writes and `exit_group(70)` and never returns. Resume paths JMP the saved RIP
and do not call the dispatcher. Disassembly plus a hardware trace proves every
reachable CALL/RET balance, no indirect leaf call, no veneer/PLT and no RET
crossing a pivot.

## 9. Resource accounting

Maximum usable stack bytes are:

| Class | Normal | Shadow |
| --- | ---: | ---: |
| Kernel CPU contexts, including main: `64 * 2 MiB` | 134,217,728 | 134,217,728 |
| Kernel blocking+reactor: `5 * 256 KiB` | 1,310,720 | 1,310,720 |
| Actor/Task: `4096 * 64 KiB` | 268,435,456 | 268,435,456 |
| Total | 403,963,904 | 403,963,904 |

Total usable normal+shadow bytes are exactly 807,927,808. Actor `STACKS`
committed/reserved accounting changes from 256 MiB to 512 MiB; shadow bytes may
not hide in an ungoverned class. The existing 1 GiB parent stack cap remains
authoritative and oversubscribed admission is fail-closed. The 2 GiB virtual
parent still bounds mappings, guards and other stack metadata.

At maxima, explicit/VM shadow guards are also charged: 4,096 Actor normal
stacks have two 4 KiB guards, 4,096 Actor shadows have the kernel guard, 68
created Kernel normal stacks have two guards, 69 Kernel shadows have the kernel
guard, and the main normal stack has its verified kernel guard. The resulting
guard reservation is 51,175,424 bytes; usable plus guards is 859,103,232,
below 1 GiB. Evidence reports reserved virtual, committed pages and RSS by
class; admission checks both usable and guards before mapping.

The fixed WorkerShadow mapping adds exactly 8,192 bytes to the Kernel execution
root. Terminal evidence joins all children, requires every used row CLOSED and
every inactive row FREE, zero range/SSP/token/context payload, retained
nonwrapping used-row generations and an exact zero tail. It then makes the
whole mapping read-only, records its layout/content digest and single-unmap
receipt, and never validates only a live prefix.

## 10. Signals, forbidden control transfer and seccomp

All catchable asynchronous signals are blocked before thread creation and
consumed through the existing signalfd/reactor path. Production installs no
returning signal handler. `SIGILL`, `SIGTRAP`, `SIGBUS`, `SIGFPE`, `SIGSEGV`
and hardware #CP retain default fatal disposition. An evidence-only assembly
handler may raw-write one fixed `SEGV_CPERR` record and `exit_group(70)`; it
never returns.

The product closure forbids `getcontext`, `setcontext`, `swapcontext`,
`makecontext`, manual `rt_sigreturn`, `setjmp`/`longjmp`, stack unwinding,
returning panic/exception machinery, pthread cancellation, JIT, writable Code,
runtime patching and unmanifested `RSTORSSP`, `SAVEPREVSSP`, `INCSSP`, `WRSS`,
`WRUSS`, `RDSSP` or `CLRSSBSY`. Rust broker uses `panic=abort` and no unwinder.

Seccomp installation is a three-level monotonic filter tree; an implementer may
not substitute independent filters or apply TSYNC after role trees diverge.

1. The single-thread startup installs `no_new_privs` and one common bootstrap
   filter. Every child inherits that exact ancestor. It denies SHSTK mutation,
   ptrace/process-memory writes, executable mappings, ambient filesystem and
   process execution. It allows only the bounded bootstrap syscalls and exact
   thread-creation sites needed before topology freeze.
2. After all declared threads exist and all mappings, TLS, queues and tables are
   preallocated, the coordinator installs one common successor with
   `SECCOMP_FILTER_FLAG_TSYNC`. The call must return zero; a positive thread ID,
   `ESRCH`, `EINVAL` or any other result is pre-READY fatal. This successor
   denies all thread creation, FS-base mutation, SHSTK mutation and
   address-space growth. The identical ancestor/tree digest is read back for
   every task before proceeding.
3. Each auxiliary thread is commanded through a preallocated cell to install
   its immutable role child at one exact syscall IP with exact program pointer
   and byte digest. It release-publishes an acknowledgement containing role,
   TID, filter digest and generation. The coordinator acquire-validates every
   acknowledgement, then installs its own role child last. Every role child
   denies further `seccomp`/filter mutation. No listener, ticket, private-key
   adoption, untrusted byte or READY publication precedes all acknowledgements.

All roles deny SHSTK mutation, `ptrace`, `process_vm_writev`, proc-mem writes,
old clone and unmanifested clone3. CPU and blocking roles unconditionally deny
`map_shadow_stack` and Actor-shadow `munmap`. Only the native Kernel reactor
role permits syscall 453 at one exact instruction pointer with
`(addr=0,size=65536,flags=1)` and the one manifested Actor-shadow unmap
instruction after descriptor/sidecar/range authentication. All roles deny
those syscalls at every other IP; STATUS probes have their own read-only
callsite. A common IP allowlist or a software owner check without per-role
kernel denial is insufficient.

## 11. Kernel trace-isolation and control-seal closure

`ARCH_SHSTK_UNLOCK` cannot be treated as an absolute userspace lock. The pinned
kernel therefore makes every protected mm permanently trace-isolated and keeps
dumpable zero. Initial exec and every re-exec require one thread, exclusive mm,
no trace relation and equal main/interpreter properties. Commit occurs inside
`exec_mmap`, after the write lock and before `task->mm` replacement; old mm
observation is revoked before publication.

Candidate and capture worker each start with immutable image closure plus one
bootstrap channel. The external pidfd owner validates the generic hello and
two stable samples separated by at least 100 ms, then produces the exact trace
receipt. Receipt validation grants no immediate proc or result capability.
After candidate `SEALED/NONE/1` plus exact page rehash, its manifested fd3
callsite sends zero-rights `CaptureReadyV1`; controller revalidates credentials,
pidfd/start, immutable trace state and the frozen memrt deadline. Only then may
it create and transactionally transfer the nine terminal capabilities. The
candidate seals the receipt before it alone opens and directly transfers the
exact seven read-only procfs descriptions; the worker reads target memory only
through the kernel-marked fd201 using 22 manifested `pread64` calls.

The current seccomp authority is
`docs/architecture/seccomp_policy_compiler_v2.md`. It defines disjoint C5,
C6 and C7 variants and exact role-specific sources with eight candidate, nine
worker and ten controller message tuples. Control-seal code never consumes the
Broker `R_SENDMSG` or `R_RECVMSG` sources and never installs a union leaf. Each
tuple binds one wrapper post-RIP, exact fd, fixed terminal-page `msghdr`
pointer, flags and zero unused arguments. The same-generation wrapper CFG and
RTM proof bind the pointed record, iovec and cmsg bytes because classic BPF
cannot dereference them. Static sender evidence forbids constructing
SCM_CREDENTIALS, while receiver evidence requires the exact kernel-validated
credential declared by C3. SO_PEERCRED is channel provenance only.

No production binary contains a trace-enabling, dumpability-changing or
cross-process-memory callsite. The worker cannot signal the candidate, open a
path after adoption or mutate memory. Kernel fmode bit 30, old-mm revocation bit
33, status-A/stat/maps-A/maps-B/status-B equality and close proof are mandatory.

After authenticated continuation the candidate rereads kernel-owned dumpable
zero and locked SHSTK/WRSS state, closes the retained receipt descriptor,
revokes Kernel identity and exits. A mismatch kills, joins and reaps the whole
cohort. No host policy, privileged override, retry or compatibility fallback
exists.

The release trust manifest binds both trace receipts, the ordered procfs
transfer/adoption, candidate and worker images/filters, task-count-one closure,
two exact extent passes, old-mm denial, descriptor close, SHSTK mutation probes
and absence of any surviving trace-capable process.

## 12. Surface Host image closure

V1-050 produces one authenticated Host closure: Host PIE, a private glibc
loader built from the section-16 pinned source with strict `--enable-cet`
(never `permissive`), libc and every recursive `DT_NEEDED`/driver DSO. The Host
main is exact mask 2; each executable loader/DSO input has the SHSTK bit and may
be mask 2 or strict-glibc-compatible mask 3. The closure intersection is exact
2 and IBT enforcement remains a nonclaim.

Stock glibc RTLD is forbidden. Direct probe evidence shows its entry calls
`_dl_start` before enabling SHSTK. The selected source patch replaces only the
`RTLD_START` entry prefix with PIC, relocation-free, call-free assembly that:

1. validates the initial stack and exact capability;
2. requires initial `ARCH_SHSTK_STATUS==0`;
3. enables SHSTK, requires status exactly one and locks `SHSTK|WRSS` while WRSS
   remains disabled;
4. requires disable-SHSTK and enable-WRSS probes to return `EPERM`; and
5. only then performs the first direct call into normal `_dl_start`.

The later pinned glibc CET path must observe the already-enabled locked state,
update its TCB consistently and never downgrade or re-enable it permissively.
The patch, exact source files, produced loader, entry-to-first-call
disassembly, relocation set and two-machine hardware replay are independent
gates. Patch drift or stock-loader substitution rejects Host promotion.

The launcher copies the exact source-built Mesa 26.1.4, libdrm 2.4.134,
Wayland 1.25.0, Vulkan SDK 1.4.350.1, private glibc, and recursive closure to
sealed memfds, assigns
manifest-fixed fds and uses fixed `/proc/self/fd/<n>` interpreter and dependency
identities. Recursive runtime path search, an ambient loader, `LD_*`,
`GLIBC_TUNABLES`, `PATH`, name-based `dlopen` or a DSO outside the complete
manifest rejects. The loader policy is compiled in, not environment-selected.

The call-free process-clone child inherits the parent's active SSP, normalizes
fds/signals without a CALL and executes the Host. Exec resets old thread feature
state and patched RTLD establishes the new state. The first Host application
instructions independently require status exactly SHSTK and both mutation
probes `EPERM` before fd/ticket authentication. Pinned libc owns Host/driver
pthread shadow stacks. The selected-object manifest, recursive DSO map,
driver-created thread receipts and no-downgrade trace are mandatory. External
compositor and portal processes are nonclaims.

RTLD installs no-rule Landlock F1 for every Linux 6.18.38 filesystem right
except `LANDLOCK_ACCESS_FS_RESOLVE_UNIX`; phase-2 seccomp still denies every
path open and permits only two exact pre-H3 AF_UNIX connects. Raw Host verifies
both peers with `SO_PEERPIDFD` and 80-byte `PIDFD_GET_INFO` mask 7 against
sealed no-reexec launch receipts, closes temporary fd4/fd5, then installs
no-rule `RESOLVE_UNIX` F2 and TSYNC H3. Direct procfs executable rehash is not
claimed. Rows 1..8 are the only active clone tuples; rows 9..63 kill before and
after H3. The eight threads remain at raw start gates until confinement and
deferred initialization complete.

The Host owns no render descriptor. Host fd196 is a preconnected
`SOCK_SEQPACKET` channel to memory-safe single-reactor
`SurfaceDrmBrokerV1`; only broker fd196 is the actual O_RDWR render node. Host
ioctl always kills. The broker copies pointer-free endian-fixed packets and
sealed blobs into private memory, validates checked offsets/counts/handles,
zero-initializes Linux UAPI objects and passes no Host pointer to the kernel.
It owns one IOMMU-isolated context/VM and the closed dma-buf/sync-file transfer
policy.

Its fixed 33554432-byte arena starts partitions at 0, 4096, 69632, 8458240,
25235456 and 29429760. It holds one 65536-byte packet, one 8388608-byte blob,
16777216 command bytes, 64 response slots, 1024 pending transcript rows and
fixed state. One input fd may carry the blob; the second is one sync-file or
absent. Packet/blob slots are scrubbed before another receive.

After authentication, checked monotonic arithmetic requires
`now+100000 <= deadline <= now+16666667`. The single tick time sample expires
due sequences before work classes, and CANCEL cannot mutate its target
deadline. DEAD closes channel fd3 exactly once and parses nothing afterward;
kernel queue destruction closes queued `SCM_RIGHTS`, then the reactor closes
the fd registry and real render fd196.

Broker `HostDrmIoctlPolicyV1` binds exact request, real fd196, lifecycle
phase, operation and the saved x86-64 return RIP immediately after the exact
`0f 05` instruction. cBPF enforces scalar tuple fields only; the Rust broker,
not seccomp, enforces pointed bytes. A source/CFG producer and source-disjoint
MIR/ELF/UAPI decoder must emit byte-identical policy/catalog objects of at most
256 rows and 16,640 policy bytes. Wildcard, USER_NOTIF continuation, Host raw
fd, pointer-bearing packet, row 257, or an ioctl outside broker policy kills.

## 13. Production Actor broker

### 13.1 Image, entry and launch identity

The broker is one separate non-migrating Rust static PIE, not Tetra's native
Actor stack runtime and never the Go CLI process. It pins Rust nightly
2026-07-10 at commit `af3d95584dbddcae597890340995509a7fb47a50`, rustls
0.23.41, aws-lc-rs 1.17.1, aws-lc-sys 0.42.0 and the section-16 glibc source.
All Cargo transitive sources are vendored and exact-hashed. Rust `std` and
compiler-builtins are rebuilt with `panic=abort`, no unwind, static PIE and
return-only control-flow protection. There is no Tokio, async executor, fiber,
green thread or user stack switch.

The final ELF is `ET_DYN`, has internal `PT_DYNAMIC` only for static
self-relocation and has no `PT_INTERP`, `DT_NEEDED`, `RPATH`, `RUNPATH`, audit,
filter or auxiliary tag. Entry `tetra_broker_start_v1` is PIC and has no
relocation, PLT/GOT load, CALL, RET, indirect branch, TLS/FS/GS access, stack
protector or unwind edge before its one direct local call to
`__libc_start_main`.

The launcher authenticates the package manifest and exact sealed broker memfd,
binds their digests and open-file identities in `ActorBrokerLaunchReceiptV1`,
and calls `execveat(image_fd,"",argv,envp,AT_EMPTY_PATH)`. The exact process
vector is `argc=1`, `argv[0]="tetra-actor-broker"`, `argv[1]=NULL` and
`envp[0]=NULL`; config, trust and endpoints arrive only through authenticated
fixed descriptors. Any extra argument, environment row, inherited nonmanifest
descriptor, pathname execution or changed fd identity rejects in raw entry.
The Go command is only this verifier/launcher and a nonpromoting corpus oracle;
it never parses peer TLS, owns a signer, binds a broker listener or implements
production P09-P13 state.

Raw entry sets and verifies main `RLIMIT_STACK` at 8,388,608 bytes, clears
`AT_SYSINFO_EHDR` to zero, requires initial SHSTK status zero, enables SHSTK,
requires status one, locks `SHSTK|WRSS`, requires status one and requires both
mutation probes to fail `EPERM`. It then sets `PR_SET_NO_NEW_PRIVS` and installs
the exact common bootstrap seccomp filter before the first CALL. Only then does
it call the local static `__libc_start_main`. Static relocation, TLS, TCB,
canaries and NPTL initialize under active locked SHSTK. An impossible return
executes `UD2`; normal terminal exit uses `exit_group` after secret zeroization.

### 13.2 Threads, stacks and seccomp

The Rust main thread is the sole epoll reactor, connection/lifecycle/table
writer and readiness owner. It creates exactly
`C=max(1,min(4,affinity_count,quota_count))` crypto workers before listener
bind. `affinity_count` is the popcount of one frozen successful affinity
snapshot. `quota_count` is unbounded for `cpu.max=max`; otherwise it is
`max(1,floor(quota/period))` from the same validated cgroup snapshot. Zero,
overflow, malformed files or changing snapshots reject before topology freeze.

The normative worker-stack authority is
`docs/architecture/broker_worker_stack_geometry_v1.md`:

```text
broker_worker_stack_geometry_decision=P92-BROKER-WORKER-STACK-GEOMETRY-V1
broker_worker_stack_geometry_digest=53cfcc6d7238e053923b233aede5351c92c3dcdbce175232d42d754382c46ad9
```

Each worker is one pinned glibc pthread in one caller-owned reservation. Its
clone-visible active normal extent is exactly 2,097,152 bytes; its static
TLS/TCB tail and 0..4,095-byte page pad follow that extent; fixed 65,536-byte
`PROT_NONE` guards bound both ends. The hidden 224-byte descriptor, 192-byte
entry receipt and private create/seal/join ABI are exact. Public pthread create
and join, glibc stack caching, caller-size inference, retry and reuse reject.

The call-free clone child proves RSP, SSP, TLS identity, tuple and pad before
its first fixed direct CALL. Linux must create the exact 2,097,152-byte shadow
stack. Main normal and shadow extents remain 8,388,608 bytes each. At `C=4`,
usable normal plus shadow extents are exactly 33,554,432 bytes; external guards,
TLS/TCB tails and pads are separately recorded and charged once under the
536,870,912-byte RSS ceiling.

The same exact-source patch defines `TETRA_REQUIRE_CLONE3`: `clone3` errors are
returned and the legacy `clone` fallback is compiled out. The inherited
bootstrap filter independently denies old clone. `ENOSYS`, invalid pinned ABI
or any worker-creation failure aborts before listen; there is no fewer-worker
degradation. After all workers and mappings exist, main applies the common
no-new-thread TSYNC successor while every thread has the identical bootstrap
tree. Then each worker installs the crypto-worker child filter and acknowledges
its digest; main validates all acknowledgements and installs the reactor child
last. The role filters deny further seccomp changes. This exact order is part
of the compatibility ABI.

#### 13.2.1 Rejected historical broker seccomp projection

Status: `REJECTED_HISTORICAL_NONAUTHORITY`.

This subsection preserves the predecessor bytes for provenance only. The sole
live compiler, object and final-program authority is
`docs/architecture/seccomp_policy_compiler_v2.md`; no implementation or
validator may consume the projection below.

The broker uses classic BPF only. Every `sock_filter` is eight bytes. The
generator consumes the closed link-time callsite manifest below. It resolves
each unique syscall instruction, typed numeric-argument source and sealed
program pointer and emits one bootstrap, one common, C worker and one reactor
program. The authority digest binds schema, rule IDs, predicates and encoder;
the image report binds the resolved manifest and every program byte.

Rules are sorted by `(syscall_nr,entry_ip,arg_profile)`. The fixed prologue
loads `seccomp_data.arch`, accepts only `AUDIT_ARCH_X86_64`, otherwise returns
`SECCOMP_RET_KILL_PROCESS`, then loads the syscall number. Each rule starts
`JEQ_K nr,jt=1,jf=0` followed by a 32-bit `JA` over its rule block. A matched
block checks instruction-pointer high/low halves and its declared argument
profile; any failed check returns KILL. Only a complete block returns ALLOW.
The terminal instruction is KILL. No default errno, trace, log or user-notify
action exists.

Before bootstrap installation, the call-free raw entry reserves every arena,
worker stack, fixed fd slot and runtime buffer range, then resolves the entire
immutable source registry. It accepts no network or user bytes in this window.
Thus ASLR-dependent immediates already exist when the bootstrap program is
materialized; no filter is patched after installation. The raw entry installs
bootstrap at the one manifested bootstrap IP and exact read-only `sock_fprog`
pointer. After exact workers exist, the reactor installs common with TSYNC
while every task has the same bootstrap ancestor. Common permits only the
exact worker/reactor child-install tuples.
Each worker installs its child and publishes role, TID, ancestor digest,
program pointer/bytes digest and generation. Reactor validates every row and
installs its own child last. Role children deny all later filter mutation.

After common seal, `mprotect` and `pkey_mprotect` are unconditionally absent,
including non-executable protection changes. `mmap`, `mremap`, `brk`,
`memfd_create`, `map_shadow_stack`, clone and clone3 are also absent. Worker
children deny every `munmap`. Reactor child permits `munmap` only at the fixed
`tetra_broker_shutdown_unmap_v1+0` syscall instruction and only for one of the
C exact reservation `(base,length)` pairs embedded after successful join.
Code at that IP acquire-validates generation one, the 72-byte stack-unmap tuple,
terminal join receipt, scrub receipt and one-shot ordinal bitmap. BPF checks
IP/base/length; the decoded reactor CFG and runtime receipt prove the memory
preconditions that classic BPF cannot read.

Runtime-variable pointer/range profiles are not ambient permissions. Each raw
wrapper canonicalizes all six argument registers, clears unused registers and
checks pointer-plus-length relations before its sole `0f 05`; classic BPF
independently checks the frozen scalar domains it can observe. No policy reads
pointee memory. The materializer emits one deterministic forward-only trie,
uses 32-bit `JA` for long branches, rejects every 8-bit conditional displacement
over 255 and rejects an empty or over-4,096-instruction program. There is no
linear fallback or relaxed policy. FD profiles use the fixed launcher/control/
listener table and bounded session-slot range; workers have no network-fd
profile. Any unnamed syscall, IP, argument domain, relation, flag or role kills
the process.

The canonical seccomp callsite-manifest preimage is:

```text
schema=tetra.broker.seccomp-callsite-manifest.v1
target=linux-x64
audit_arch=0xc000003e
sock_filter_bytes=8
return_allow=0x7fff0000
return_kill_process=0x80000000
default=KILL_PROCESS
generic_allow=false
unlisted_syscall=KILL_PROCESS
x32_nr_ge=0x40000000|action=KILL_PROCESS
rule_encoding=role,rule_id,syscall_nr,ip_start,ip_end,arg_predicate_id
program_encoding=sock_filter_le16_v1
sock_filter_layout=code_le_u16,jt_u8,jf_u8,k_le_u32
seccomp_data|nr=0|arch=4|ip_lo=8|ip_hi=12
seccomp_data|arg0_lo=16|arg_stride=8|arg5_hi=60
bpf_opcode|LD_ABS_W=0x20|JEQ_K=0x15|JGE_K=0x35|JGT_K=0x25
bpf_opcode|JA=0x05|RET_K=0x06
bpf_prologue|0=LD_arch|1=JEQ_x64_jt1|2=RET_KILL
bpf_prologue|3=LD_nr|4=JGE_x32_jt0_jf1|5=RET_KILL|6=LD_nr
bpf_dispatch=JEQ_nr_jt0_jf1_then_JA_u32_group
bpf_ip_match=LD_hi_JEQ_jt1_then_JA_next,LD_lo_JEQ_jt1_then_JA_next
bpf_arg_match=typed_u64_low_high_checks|mismatch=RET_KILL
bpf_rule_success=RET_ALLOW|group_exhausted=RET_KILL
bpf_terminal=RET_KILL_PROCESS
bpf_program_cap=4096|empty_or_over_cap=reject
resolved_manifest_schema=tetra.broker.seccomp-resolved-callsite-manifest.v1
resolved_root_fields=schema,image_sha256,template_sha256,sources,rules,programs
resolved_source_fields=id,type,rows,relations,rows_sha256
resolved_rule_fields=role,rule_id,nr,ip_start,ip_end,predicate_id,source_ids
resolved_program_fields=role,instruction_count,bytes_sha256,source_set_sha256
resolved_sort=sources_by_id,rules_by_nr_ip_rule_id,programs_boot_common_worker_reactor
resolved_ip=unique_STT_FUNC_plus_syscall_offset|bytes=0f05|ip_end=ip_start_plus2
resolved_identity=build_id,image_sha256,link_map_sha256,template_sha256
source_types=CONST6,PRODUCT6,TUPLE6,PTR_LEN_RANGE,FUTEX,UNMAP
product6_arg_types=CONST,SET,RANGE,PTR_RANGE,LEN_RANGE,ZERO
product6_relations=PTR_PLUS_LEN_WITHIN_RANGE|NONE
source_encoding=canonical_json|u64=16_lower_hex|tuples_lexicographic
source_domain=EXACT_value|RANGE_lo_hi_inclusive|SET_sorted_unique_values
source_row=exactly_six_arg_domains_arg0_to_arg5|duplicate_rows=reject
source_relation=arg_indices,kind,range_source|wrapper_proof_required=true
source_resolution=raw_entry_after_all_reservations_before_boot_filter
source_lifetime=immutable_until_process_exit|mapping_read_only=true
wrapper=one_unique_0f05|unused_args_zero|used_args_canonical_u64
wrapper_relation=checked_no_wrap_before_syscall|decoded_CFG_no_bypass
compiler=canonical_forward_trie_v1|input=resolved_manifest
compiler_order=nr,ip_start,rule_id,arg_index,domain_kind,domain_value
compiler_jump=conditional_u8_max255|cross_block_JA_u32|backward=false
compiler_result=one_or_more_and_at_most4096|otherwise=pre_READY_fatal
compiler_fixture=every_opcode_jump_and_domain_has_expected_sock_filter_bytes
install|bootstrap|operation=1|flags=0|program=BOOT_FPROG
install|common|operation=1|flags=1_TSYNC|program=COMMON_FPROG
install|worker|operation=1|flags=0|program=WORKER_FPROG
install|reactor|operation=1|flags=0|program=REACTOR_FPROG
install_order=bootstrap,threads,common_TSYNC,worker_acks,reactor_last,READY
ack=role,tid,ancestor_digest,program_pointer,program_digest,generation
source|BOOT_IO|type=PTR_LEN_RANGE|producer=launch.fixed_boot_io|count_max=8
source|BOOT_CLOSE|type=PRODUCT6|producer=launch.inherited_fd_table|count=1
source|BOOT_MMAP|type=TUPLE6|producer=launch.mapping_plan|count_max=32
source|BOOT_MPROTECT|type=TUPLE6|producer=launch.protection_plan|count_max=32
source|BOOT_MUNMAP|type=TUPLE6|producer=launch.rollback_plan|count_max=32
source|BOOT_SIGMASK|type=TUPLE6|producer=launch.blocked_signal_tuple|count=1
source|BOOT_MADVISE|type=TUPLE6|producer=launch.madvise_plan|count_max=16
source|BOOT_SOCKET|type=TUPLE6|producer=launch.listener_socket_tuple|count=2
source|BOOT_FCNTL|type=TUPLE6|producer=launch.fcntl_plan|count_max=16
source|BOOT_MLOCK|type=TUPLE6|producer=launch.secret_lock_plan|count_max=16
source|BOOT_PRCTL|type=TUPLE6|producer=launch.prctl_plan|count=2
source|BOOT_ARCH_PRCTL|type=TUPLE6|producer=launch.tls_install_tuple|count=1
source|BOOT_FUTEX|type=FUTEX|producer=launch.startup_futex_plan|count_max=16
source|BOOT_AFFINITY|type=TUPLE6|producer=launch.affinity_tuple|count=1
source|BOOT_CLEARTID|type=TUPLE6|producer=launch.cleartid_tuple|count=1
source|CLOCK_ROWS|type=TUPLE6|producer=launch.clock_rows|count_max=5
source|BOOT_EPOLL_CTL|type=TUPLE6|producer=launch.epoll_boot_rows|count_max=16
source|BOOT_ROBUST|type=TUPLE6|producer=launch.robust_list_tuple|count=5
source|BOOT_EVENTFD|type=TUPLE6|producer=launch.eventfd_rows|count_max=4
source|BOOT_EPOLL_CREATE|type=TUPLE6|producer=launch.epoll_create_tuple|count=1
source|BOOT_PRLIMIT|type=TUPLE6|producer=launch.rlimit_rows|count_max=4
source|RANDOM_ROWS|type=PTR_LEN_RANGE|producer=launch.random_buffers|count_max=6
source|BOOT_CLONE3|type=TUPLE6|producer=launch.worker_clone_rows|count_max=4
source|BOOT_SHADOW|type=TUPLE6|producer=launch.shadow_map_rows|count_max=1
source|COMMON_INSTALL|type=TUPLE6|producer=link.fprog_common|count=1
source|WORKER_INSTALL|type=TUPLE6|producer=link.fprog_worker|count=4
source|REACTOR_INSTALL|type=TUPLE6|producer=link.fprog_reactor|count=1
source|R_IO|type=PTR_LEN_RANGE|producer=runtime.reactor_io_ranges|count_max=8
source|R_CLOSE|type=PRODUCT6|producer=runtime.broker_fd_range|count=1
source|R_SENDMSG|type=PRODUCT6|producer=runtime.sendmsg_ranges|count=1
source|R_RECVMSG|type=PRODUCT6|producer=runtime.recvmsg_ranges|count=1
source|R_SHUTDOWN|type=PRODUCT6|producer=runtime.shutdown_range|count=1
source|R_BIND|type=TUPLE6|producer=runtime.listener_bind_rows|count=2
source|R_LISTEN|type=TUPLE6|producer=runtime.listener_listen_rows|count=2
source|R_SOCKNAME|type=PRODUCT6|producer=runtime.socket_name_ranges|count=1
source|R_PEERNAME|type=PRODUCT6|producer=runtime.peer_name_ranges|count=1
source|R_SETSOCKOPT|type=TUPLE6|producer=runtime.setsockopt_rows|count_max=32
source|R_GETSOCKOPT|type=TUPLE6|producer=runtime.getsockopt_rows|count_max=32
source|R_FUTEX|type=FUTEX|producer=runtime.reactor_futex_rows|count_max=8
source|R_EPOLL_CTL|type=PRODUCT6|producer=runtime.epoll_ctl_ranges|count=1
source|R_ACCEPT4|type=TUPLE6|producer=runtime.accept_rows|count=2
source|R_EPOLL_WAIT|type=TUPLE6|producer=runtime.epoll_wait_rows|count=1
source|R_UNMAP|type=UNMAP|producer=runtime.joined_stack_rows|count_max=4
source|W_FATAL_WRITE|type=PTR_LEN_RANGE|producer=runtime.fatal_write_row|count=1
source|W_FUTEX|type=FUTEX|producer=runtime.worker_futex_rows|count_max=16
predicate|P_ZERO6|type=CONST6|values=0,0,0,0,0,0
predicate|P_BOOT_READ|type=PTR_LEN_RANGE|source=BOOT_IO
predicate|P_BOOT_WRITE|type=PTR_LEN_RANGE|source=BOOT_IO
predicate|P_BOOT_CLOSE|type=PRODUCT6|source=BOOT_CLOSE
predicate|P_BOOT_MMAP|type=TUPLE6|source=BOOT_MMAP
predicate|P_BOOT_MPROTECT|type=TUPLE6|source=BOOT_MPROTECT
predicate|P_BOOT_MUNMAP|type=TUPLE6|source=BOOT_MUNMAP
predicate|P_BOOT_SIGMASK|type=TUPLE6|source=BOOT_SIGMASK
predicate|P_BOOT_MADVISE|type=TUPLE6|source=BOOT_MADVISE
predicate|P_BOOT_SOCKET|type=TUPLE6|source=BOOT_SOCKET
predicate|P_BOOT_FCNTL|type=TUPLE6|source=BOOT_FCNTL
predicate|P_BOOT_MLOCK|type=TUPLE6|source=BOOT_MLOCK
predicate|P_BOOT_PRCTL|type=TUPLE6|source=BOOT_PRCTL
predicate|P_BOOT_ARCH_PRCTL|type=TUPLE6|source=BOOT_ARCH_PRCTL
predicate|P_BOOT_FUTEX|type=FUTEX|source=BOOT_FUTEX
predicate|P_BOOT_AFFINITY|type=TUPLE6|source=BOOT_AFFINITY
predicate|P_BOOT_CLEARTID|type=TUPLE6|source=BOOT_CLEARTID
predicate|P_CLOCK|type=TUPLE6|source=CLOCK_ROWS
predicate|P_BOOT_EPOLL_CTL|type=TUPLE6|source=BOOT_EPOLL_CTL
predicate|P_BOOT_ROBUST|type=TUPLE6|source=BOOT_ROBUST
predicate|P_BOOT_EVENTFD|type=TUPLE6|source=BOOT_EVENTFD
predicate|P_BOOT_EPOLL_CREATE|type=TUPLE6|source=BOOT_EPOLL_CREATE
predicate|P_BOOT_PRLIMIT|type=TUPLE6|source=BOOT_PRLIMIT
predicate|P_RANDOM|type=PTR_LEN_RANGE|source=RANDOM_ROWS
predicate|P_BOOT_CLONE3|type=TUPLE6|source=BOOT_CLONE3
predicate|P_BOOT_SHADOW|type=TUPLE6|source=BOOT_SHADOW
predicate|P_COMMON_INSTALL|type=TUPLE6|source=COMMON_INSTALL
predicate|P_WORKER_INSTALL|type=TUPLE6|source=WORKER_INSTALL
predicate|P_REACTOR_INSTALL|type=TUPLE6|source=REACTOR_INSTALL
predicate|P_R_IO|type=PTR_LEN_RANGE|source=R_IO
predicate|P_R_CLOSE|type=PRODUCT6|source=R_CLOSE
predicate|P_R_SENDMSG|type=PRODUCT6|source=R_SENDMSG
predicate|P_R_RECVMSG|type=PRODUCT6|source=R_RECVMSG
predicate|P_R_SHUTDOWN|type=PRODUCT6|source=R_SHUTDOWN
predicate|P_R_BIND|type=TUPLE6|source=R_BIND
predicate|P_R_LISTEN|type=TUPLE6|source=R_LISTEN
predicate|P_R_SOCKNAME|type=PRODUCT6|source=R_SOCKNAME
predicate|P_R_PEERNAME|type=PRODUCT6|source=R_PEERNAME
predicate|P_R_SETSOCKOPT|type=TUPLE6|source=R_SETSOCKOPT
predicate|P_R_GETSOCKOPT|type=TUPLE6|source=R_GETSOCKOPT
predicate|P_R_FUTEX|type=FUTEX|source=R_FUTEX
predicate|P_R_EPOLL_CTL|type=PRODUCT6|source=R_EPOLL_CTL
predicate|P_R_ACCEPT4|type=TUPLE6|source=R_ACCEPT4
predicate|P_R_EPOLL_WAIT|type=TUPLE6|source=R_EPOLL_WAIT
predicate|P_R_UNMAP|type=UNMAP|source=R_UNMAP|tuple_bytes=72
predicate|P_W_FATAL_WRITE|type=PTR_LEN_RANGE|source=W_FATAL_WRITE
predicate|P_W_FUTEX|type=FUTEX|source=W_FUTEX
predicate|P_EXIT0|type=CONST6|values=0,0,0,0,0,0
predicate|P_EXIT70|type=CONST6|values=70,0,0,0,0,0
rule|bootstrap|B001|nr=0|ip=tetra_boot_read_v1+0..+2|pred=P_BOOT_READ
rule|bootstrap|B002|nr=1|ip=tetra_boot_write_v1+0..+2|pred=P_BOOT_WRITE
rule|bootstrap|B003|nr=3|ip=tetra_boot_close_v1+0..+2|pred=P_BOOT_CLOSE
rule|bootstrap|B004|nr=9|ip=tetra_boot_mmap_v1+0..+2|pred=P_BOOT_MMAP
rule|bootstrap|B005|nr=10|ip=tetra_boot_mprotect_v1+0..+2|pred=P_BOOT_MPROTECT
rule|bootstrap|B006|nr=11|ip=tetra_boot_munmap_v1+0..+2|pred=P_BOOT_MUNMAP
rule|bootstrap|B007|nr=14|ip=tetra_boot_sigmask_v1+0..+2|pred=P_BOOT_SIGMASK
rule|bootstrap|B008|nr=24|ip=tetra_boot_yield_v1+0..+2|pred=P_ZERO6
rule|bootstrap|B009|nr=28|ip=tetra_boot_madvise_v1+0..+2|pred=P_BOOT_MADVISE
rule|bootstrap|B010|nr=41|ip=tetra_boot_socket_v1+0..+2|pred=P_BOOT_SOCKET
rule|bootstrap|B011|nr=72|ip=tetra_boot_fcntl_v1+0..+2|pred=P_BOOT_FCNTL
rule|bootstrap|B012|nr=149|ip=tetra_boot_mlock_v1+0..+2|pred=P_BOOT_MLOCK
rule|bootstrap|B013|nr=157|ip=tetra_boot_prctl_v1+0..+2|pred=P_BOOT_PRCTL
rule|bootstrap|B014|nr=158|ip=tetra_boot_arch_prctl_v1+0..+2|pred=P_BOOT_ARCH_PRCTL
rule|bootstrap|B015|nr=186|ip=tetra_boot_gettid_v1+0..+2|pred=P_ZERO6
rule|bootstrap|B016|nr=202|ip=tetra_boot_futex_v1+0..+2|pred=P_BOOT_FUTEX
rule|bootstrap|B017|nr=204|ip=tetra_boot_affinity_v1+0..+2|pred=P_BOOT_AFFINITY
rule|bootstrap|B018|nr=218|ip=tetra_boot_cleartid_v1+0..+2|pred=P_BOOT_CLEARTID
rule|bootstrap|B019|nr=228|ip=tetra_boot_clock_v1+0..+2|pred=P_CLOCK
rule|bootstrap|B020|nr=231|ip=tetra_boot_fatal_v1+0..+2|pred=P_EXIT70
rule|bootstrap|B021|nr=233|ip=tetra_boot_epoll_ctl_v1+0..+2|pred=P_BOOT_EPOLL_CTL
rule|bootstrap|B022|nr=273|ip=tetra_boot_robust_v1+0..+2|pred=P_BOOT_ROBUST
rule|bootstrap|B023|nr=290|ip=tetra_boot_eventfd_v1+0..+2|pred=P_BOOT_EVENTFD
rule|bootstrap|B024|nr=291|ip=tetra_boot_epoll_create_v1+0..+2|pred=P_BOOT_EPOLL_CREATE
rule|bootstrap|B025|nr=302|ip=tetra_boot_prlimit_v1+0..+2|pred=P_BOOT_PRLIMIT
rule|bootstrap|B026|nr=318|ip=tetra_boot_random_v1+0..+2|pred=P_RANDOM
rule|bootstrap|B027|nr=435|ip=tetra_boot_clone3_v1+0..+2|pred=P_BOOT_CLONE3
rule|bootstrap|B028|nr=453|ip=tetra_boot_shadow_v1+0..+2|pred=P_BOOT_SHADOW
rule|install|I001|nr=317|ip=tetra_install_common_v1+0..+2|pred=P_COMMON_INSTALL
rule|install|I002|nr=317|ip=tetra_install_worker_v1+0..+2|pred=P_WORKER_INSTALL
rule|install|I003|nr=317|ip=tetra_install_reactor_v1+0..+2|pred=P_REACTOR_INSTALL
rule|reactor|R001|nr=0|ip=tetra_reactor_read_v1+0..+2|pred=P_R_IO
rule|reactor|R002|nr=1|ip=tetra_reactor_write_v1+0..+2|pred=P_R_IO
rule|reactor|R003|nr=3|ip=tetra_reactor_close_v1+0..+2|pred=P_R_CLOSE
rule|reactor|R004|nr=11|ip=tetra_broker_shutdown_unmap_v1+0..+2|pred=P_R_UNMAP
rule|reactor|R005|nr=24|ip=tetra_reactor_yield_v1+0..+2|pred=P_ZERO6
rule|reactor|R006|nr=46|ip=tetra_reactor_sendmsg_v1+0..+2|pred=P_R_SENDMSG
rule|reactor|R007|nr=47|ip=tetra_reactor_recvmsg_v1+0..+2|pred=P_R_RECVMSG
rule|reactor|R008|nr=48|ip=tetra_reactor_shutdown_v1+0..+2|pred=P_R_SHUTDOWN
rule|reactor|R009|nr=49|ip=tetra_reactor_bind_v1+0..+2|pred=P_R_BIND
rule|reactor|R010|nr=50|ip=tetra_reactor_listen_v1+0..+2|pred=P_R_LISTEN
rule|reactor|R011|nr=51|ip=tetra_reactor_sockname_v1+0..+2|pred=P_R_SOCKNAME
rule|reactor|R012|nr=52|ip=tetra_reactor_peername_v1+0..+2|pred=P_R_PEERNAME
rule|reactor|R013|nr=54|ip=tetra_reactor_setsockopt_v1+0..+2|pred=P_R_SETSOCKOPT
rule|reactor|R014|nr=55|ip=tetra_reactor_getsockopt_v1+0..+2|pred=P_R_GETSOCKOPT
rule|reactor|R015|nr=186|ip=tetra_reactor_gettid_v1+0..+2|pred=P_ZERO6
rule|reactor|R016|nr=202|ip=tetra_reactor_futex_v1+0..+2|pred=P_R_FUTEX
rule|reactor|R017|nr=228|ip=tetra_reactor_clock_v1+0..+2|pred=P_CLOCK
rule|reactor|R018|nr=231|ip=tetra_reactor_fatal_v1+0..+2|pred=P_EXIT70
rule|reactor|R019|nr=233|ip=tetra_reactor_epoll_ctl_v1+0..+2|pred=P_R_EPOLL_CTL
rule|reactor|R020|nr=288|ip=tetra_reactor_accept4_v1+0..+2|pred=P_R_ACCEPT4
rule|reactor|R021|nr=318|ip=tetra_reactor_random_v1+0..+2|pred=P_RANDOM
rule|reactor|R022|nr=441|ip=tetra_reactor_wait_v1+0..+2|pred=P_R_EPOLL_WAIT
rule|worker|W001|nr=1|ip=tetra_worker_fatal_write_v1+0..+2|pred=P_W_FATAL_WRITE
rule|worker|W002|nr=24|ip=tetra_worker_yield_v1+0..+2|pred=P_ZERO6
rule|worker|W003|nr=60|ip=tetra_worker_exit_v1+0..+2|pred=P_EXIT0
rule|worker|W004|nr=186|ip=tetra_worker_gettid_v1+0..+2|pred=P_ZERO6
rule|worker|W005|nr=202|ip=tetra_worker_futex_v1+0..+2|pred=P_W_FUTEX
rule|worker|W006|nr=228|ip=tetra_worker_clock_v1+0..+2|pred=P_CLOCK
rule|worker|W007|nr=231|ip=tetra_worker_fatal_v1+0..+2|pred=P_EXIT70
rule|worker|W008|nr=318|ip=tetra_worker_random_v1+0..+2|pred=P_RANDOM
rule_id_set=B001..B028,I001..I003,R001..R022,W001..W008|no_gaps=true
range_syntax=lexical_inclusive_over_declared_ids_only
program_membership|bootstrap|part1=B001..B028|part2=I001..I003
program_membership|bootstrap|part3=R001..R022|part4=W001..W008
program_membership|common|part1=I002..I003|part2=R001..R022|part3=W001..W008
program_membership|worker|part1=W001..W008
program_membership|reactor|part1=R001..R022
program_rule_order=nr,ip_start,rule_id|duplicate_nr_ip=reject
common|mmap=deny|mremap=deny|brk=deny|memfd_create=deny
common|mprotect=deny|pkey_mprotect=deny
common|clone=deny|clone3=deny|map_shadow_stack=deny
worker|network=deny|munmap=deny|seccomp=deny
worker|mprotect=deny|pkey_mprotect=deny
reactor|munmap=manifested_shutdown_tuple_only
reactor|munmap_ip=tetra_broker_shutdown_unmap_v1+0
reactor|munmap_auth=generation1,join,scrub,one_shot,base,length,tuple72
reactor|seccomp=deny|mprotect=deny|pkey_mprotect=deny
negative=added_rule,missing_rule,duplicate_rule,undefined_source,unused_source
negative=ip_relax,arg_relax,install_pointer,tuple_count,jump,program_byte
invalidation=matrix,template,ip,pointer,range,fd,program_bytes,validator
```

Seccomp callsite-manifest SHA-256:
`8f83fd459b93307d1505f1dbcbeddfa20ba96e7a8a60dbdfc6fa550cdadaadb3`.

The historical twenty-object projection SHA-256 is
`6c1a66be597306d839f6f95d812b71e2c3de4f18e6e487dd2532dc1c811d834e`.
It is nonauthority. The live 32-object v2 projection SHA-256 is
`a0c48b544c05279546c8cc17b50cec1e789acfb2ce21038949f6b8f7bbfc943f`.
Its H0/H1/H2 rules preserve the 63-row Host ABI but allow only active rows
1..8. H3 returns `EPERM` only for those eight tuples; reserved rows 9..63 and
every malformed, mutated, raw or default path kill.

### 13.3 Bounded ownership, queues and allocator

The authenticated control ring has 1,024 entries. TLS/crypto work and result
rings have 256 entries each. Work admission reserves result credit before
release-publishing a job. The 257th job receives bounded backpressure, with no
hidden queue or allocation. The reactor services one control quantum after at
most eight data/crypto completions.

Allocator authority is `ADR-BROKER-ALLOCATOR-V2` in
`docs/architecture/broker_allocator_v2.md`. Its exact normative projection is
5,449 bytes with SHA-256
`d85098285b8c82e90079eafda1d94cf1a66fa9e6463ebe7310a27cb81b84d3be`.
The rejected arena-allocator v1 handle-only ABI is not an implementation or
evidence authority.

The selected v2 arena retains the exact 268,435,456-byte parent and partitions
it into a 4,096-byte header, 151,552-byte logical-domain table, 4,128,768-byte
descriptor mapping, one 4,096-byte zero-size sentinel and 264,146,944-byte
payload. There are 2,306 logical domain rows and 64,489 direct page
descriptors. Ownership follows a session-domain lease, never a physical worker.

A work cell transfers exclusive
`{domain_slot,domain_generation,lease_generation,handoff_generation}` from the
reactor to one worker. The producer release-publishes the ring link only after
updating generations, tag and control under the sole allocator lock. The
worker acquire-validates the link, reacquires that lock and validates the full
ticket/row before installing TLS. A state-only CAS is forbidden because it
cannot bind the separately stored generation. The worker release-publishes one
result; only the reactor applies it to connection state. Worker loss, active
generation wrap, two owners, stale result or missing result credit terminates
the Broker; a clean session row returns through `DRAINING -> FREE`.

Rust/C/AWS pointer APIs resolve an exact base pointer through checked direct
page-index lookup under the sole five-participant FIFO ticket lock. No hash map,
in-band user header or caller-controlled owner exists. Native flat-buffer
transfer uses the exact 40-byte affine `ArenaHandleV2`; raw pointers and Rust
object graphs never cross domains. The 128-byte allocator TLS carries the
sealed logical-domain authority.

Before allocator TLS exists, only the exact one-shot `GLIBC_MAIN_TLS` slice may
be consumed. Rust and AWS-LC have no pre-TLS allocation edge. After READY, no
allocator backing syscall or address-space growth is permitted.

A standard raw pointer cannot distinguish a stale allocation from a later
allocation at the same virtual address after complete reuse. The v2 contract
therefore guarantees stale detection for explicit handles, domain leases,
handoff tickets, double-free before reuse and foreign/interior/tail pointers,
but makes no absolute post-reuse raw-pointer claim.

Allocator projection SHA-256:
`d85098285b8c82e90079eafda1d94cf1a66fa9e6463ebe7310a27cb81b84d3be`.

### 13.4 TLS, signer and dormant static-library closure

The exact provider is TLS 1.3 only, ALPN `tetra-actor-v1`, group
X25519MLKEM768/4588 only and suite preference AES-256-GCM-SHA384,
AES-128-GCM-SHA256, ChaCha20-Poly1305-SHA256. CertificateVerify is pure Ed25519
0x0807 only. TLS 1.2, alternate groups, tickets including ticket requests,
resumption, PSK, 0-RTT, renegotiation and key logging are disabled. Provider
construction mismatch is pre-READY fatal.

One AWS-LC cryptographic TCB owns TLS/PQ and Ed25519. Credential adoption
derives and retains one guarded, locked 64-byte AWS-LC `seed||public` key;
every byte is secret-bearing. The leaf public key is compared in constant time,
the adoption copy is zeroed, and only the narrow generation/role/transcript
checked rustls signer adapter may call low-level `ED25519_sign`. No custom
expanded-key signer, dalek signer, generic sign API or secret export exists.

Static linkage is not treated as hermeticity proof. The selected-object report
enumerates dormant glibc NSS/dlopen members and proves a three-layer closure:

1. reachability analysis finds no path from broker entry or callbacks to NSS,
   resolver, locale module, gconv/iconv, `dlopen`/`dlmopen`/`dlsym` or internal
   dynamic-loading entry;
2. exact empty environment, numeric authenticated endpoints and no untrusted
   input before sandbox remove every configured trigger; and
3. bootstrap/common/role filters deny filesystem opens, process execution,
   executable mappings and post-freeze address-space growth.

Runtime syscall traces over positive and adversarial corpora must contain no
attempt to access `ld.so.cache`, NSS, locale or plugin paths. Any reachable
dynamic-load path is P0 even when the eventual syscall would be denied.

### 13.5 Product boundary and task allocation

P09-P13 identity, membership, delivery, replay, backpressure, remote spawn,
monitoring, privacy, drain and A10 caps remain unchanged. V1-069C owns pinned
toolchains, custom entry/linker script, glibc/AWS patches, static-PIE closure,
allocator, rings, pthread topology and base image evidence. V1-070 through
V1-073R implement the Rust control, membership, delivery, TLS/custody and
remote-lifecycle modules, using Go only as an independent golden-corpus oracle.
V1-074 only aggregates authenticated launch, deployment, drain, package and
final image evidence; it does not first implement broker semantics.

Release archives contain `bin/tetra` and
`libexec/tetra/tetra-actor-broker`. They include the broker SBOM, full source,
patch and technical LGPL relink-material subjects. A source, patch, flag,
selected member, Cargo row, runtime ABI, queue/allocator rule, seccomp filter,
TLS profile or signer change invalidates the image closure and every transitive
P09-P13, performance, package and release report.

## 14. Evidence and negative tests

Each image emits a closed `tetra.linux-x64.shstk-evidence.v1` report binding
clean HEAD, source/toolchain/image/input-object/DSO digests, CPUID/UAPI/kernel
capabilities, ELF note, startup STATUS/LOCK/mutation records, every normal and
shadow range, sidecar/WorkerShadow digest, clone3 arguments, resource/RSS
accounting, seccomp instruction-pointer rules, signal state, control-seal
receipt and final shutdown. Producer verdict text is not authority; a separate
binary reparses all raw records and executable bytes.

Mandatory negative tests include:

- missing CET_SS, Linux interface, `user_shstk`, clone3 or map_shadow_stack;
- initial nonzero status, wrong RLIMIT, ENABLE from a returning function,
  WRSS active, lock/mutation mismatch and below-4-GiB/misaligned SSP;
- SHSTK/IBT note substitution, executable input without SHSTK, data-only object
  hiding Code, selected-member omission, final mask not 2, treating compatible
  glibc mask 3 as IBT enforcement, `-z shstk` or linker verdict as evidence;
- old clone, zero/wrong clone3 stack size, first child CALL before SSP proof;
- sidecar ordinal/generation/map/context/range substitution, token bit1, stale
  token, RSTORSSP without CAS, Actor-to-Actor or cross-worker pivot;
- WorkerShadow extent other than 8,192, row count other than 69, nonzero tail,
  variable P-derived indexing, wrong fixed class row, auxiliary WorkerLocal,
  stale start-record generation or prefix-only terminal scan;
- fault after each pivot instruction, lost lifecycle publication, SSP/RSP
  generation split, Actor unmap while active and shutdown from Actor shadow;
- #CP, returning signal handler, longjmp/unwind/manual sigreturn and forbidden
  SSP instruction;
- missing trace receipt, an external unlock attempt, trace/dumpability callsite,
  pre-receipt procfs authority, wrong ordered fd bundle, surviving trace-capable
  helper and false original-lock-only evidence;
- Host DSO loaded outside closure, `GLIBC_TUNABLES`/`LD_*`, loader downgrade,
  stock RTLD first CALL before SHSTK, source-patch drift, driver thread without
  SHSTK and ticket authentication before Host lock;
- broker argv/env/fd/image/manifest substitution, nonzero `AT_SYSINFO_EHDR`,
  first CALL before lock, glibc legacy-clone fallback, clone3 `ENOSYS`, worker
  clone span or shadow extent not 2,097,152 and worker count outside frozen C;
- TSYNC after filter-tree divergence, missing bootstrap/common/role filter,
  nonzero TSYNC TID, missing role acknowledgement and READY before all roles;
- control ring 1,025, work/result ring 257, missing reserved result credit, two
  workers owning one session generation, stale result and generation wrap;
- post-READY address-space growth, allocator callback/global/indirect dispatch,
  missing or duplicate strong AWS memory symbol, wrong-owner/double/stale free,
  scratch cap plus one and arena escape;
- rustls 0.23.42 or other pin, TLS 1.2, ticket request, ticket, PSK, resumption,
  0-RTT, wrong suite order/group/ALPN/signature, corrupted seed or public half,
  generic/custom second signer and ninth custody lane;
- reachable or attempted NSS/resolver/locale/gconv/dlopen/cache path, untrusted
  input before sandbox, runtime open/exec/executable mapping and missing relink
  or selected-object evidence;
- Go in-process actor-net, Go production TLS/signer, green-thread/fiber broker,
  unbounded reactor queue and broker listen before image verification; and
- every stack/guard/admission/RSS maximum and one-above failure.

Hardware integration runs on two CET_SS machines and one negative pre-CET
machine; QEMU/emulation is diagnostic only. It exercises migration across all
workers, suspension at every safe point, natural return, cancellation, #CP,
shutdown and Host/broker process trees. Broker evidence additionally joins raw
link-map/member rows, entry disassembly/relocations, launch receipt, seccomp
tree/ack rows, clone3 trace, `/proc` normal/shadow ranges, allocator trace,
shared TLS corpus, secret-zeroization receipt and source/relink replay. Evidence
invalidates after any startup, ELF, loader/DSO, clone, context, sidecar, P68,
signal, seccomp, ptrace, broker, Cargo/glibc/AWS patch, TLS/signer profile,
toolchain, kernel image or validator change.

## 15. Compatibility and change control

Only exact SHSTK profile v1 is compatible. Existing binaries with property
zero, raw clone, no context sidecar, Go in-process broker or passive loader are
stale and rebuilt; no adapter can turn their evidence into PASS. Build hosts
remain portable, but runtime capability is intentionally stronger.

Changing feature bits, UAPI/instruction sequence, stack class, sidecar layout,
token transition, image classification, loader/DSO closure, broker substrate,
signal/seccomp/ptrace rule or evidence schema requires a versioned successor,
two independent internal reviews, new hardware/negative vectors and full
transitive report invalidation. Historical templates and generated reports are
not approvals.

## 16. Provenance

Repository baseline is branch `main`, HEAD
`72d0c0f6646b8c0e08b45cac2852f735ffd28a09`; Graphify `72d0c0f6` matched.
Existing user-owned dirty files and six deleted `dumps/*` were not restored.

Primary sources and adjudicated structured inputs include:

- Linux x86 SHSTK documentation and UAPI;
- Linux `arch/x86/kernel/shstk.c`, including `adjust_shstk_size`, clone3
  allocation, restore-token format, automatic guard and ptrace unlock;
- Intel SDM `RDSSP`, `RSTORSSP` and `SAVEPREVSSP` instruction semantics;
- x86-64 psABI GNU property definitions;
- Linux man-pages `seccomp(2)` from
  `https://man7.org/linux/man-pages/man2/seccomp.2.html`, which fixes
  `seccomp_data`, syscall-instruction IP semantics, x32 handling and cBPF
  argument-width caveats;
- Linux kernel seccomp-filter documentation from
  `https://docs.kernel.org/userspace-api/seccomp_filter.html`; exact production
  UAPI/source bytes come from the pinned Linux 6.18.38 archive rather than the
  mutable rendered page;
- glibc strict `--enable-cet` startup/loader/NPTL rules at official maintenance
  commit `1c9988e52540c844928c6d93ff45305adc2c24a0`, normalized archive SHA-256
  `667d59d8ff4f57a6ab8d7071f6845d4547bb3530e5c29f200bcd421b522f9525`;
- Rust nightly 2026-07-10 manifest SHA-256
  `6f3fbadf6a5514ab9ee2b2b7dd2c34726e4535be4cba04f9828e3d2039e1d67b`
  and rustc commit `af3d95584dbddcae597890340995509a7fb47a50`;
- rustls 0.23.41 SHA-256
  `6b92b125634d9b795e7beca796cc790df15a7fb38323bf3196fda83292d06b1f`,
  aws-lc-rs 1.17.1 SHA-256
  `4342d8937fc7e5dd9b1c60292261c0670c882a2cd1719cfc11b1af41731e32ad`
  and aws-lc-sys 0.42.0 SHA-256
  `6d9ceb1da931507a12f4fccea479dccd00da1943e1b4ae72d8e502d707361444`;
- P75 independent adjudication SHA-256
  `18c2ff11cd9328b29c163423d8ec9de5fc1a4c14bb942c6991fa6268e55c54e0`;
- static-PIE feasibility probe SHA-256
  `68007bd884fb1fca5ed83ed45146b5c08cc829bb94730335b2c5b0ecfaf0759c`;
- RTLD first-call probe SHA-256
  `59012eb007a275b4794cf6cec7db0508e8278396ed8e476005bff79fc292cd2b`;
- primary-source correction SHA-256
  `3dda1c293e2b6aa096c3c51ea056b95f46e801e8a221c8e14834ac35e0647c6e`.

Exact source URLs, raw SHA-256 values, independent agent IDs and same-byte
replay results live in decision
`.workflow/tetra-v1-roadmap-ultra-rearchitecture/decisions/P75-linux-x64-cet-profile-v1.md`.

## Security-authority projection

This projection owns only the shared Linux control-flow substrate. Broker and
Host adoption remain in their own consumers.

<!-- BEGIN LINUX_CONTROL_FLOW_SECURITY_V1 -->
```text
schema=tetra.security.linux-control-flow.v1
decision=P75-LINUX-X64-CET-PROFILE-V1
implementation_owner=V1-041S
owner_output_ordinal=2
parent.SECCOMP_COMPILER.projection_sha256=a0c48b544c05279546c8cc17b50cec1e789acfb2ce21038949f6b8f7bbfc943f
parent.TRACE_ISOLATION_BUNDLE.projection_sha256=ca94b0b1bca2eafaaf9a1a468779a0f85a36bfcbe4bf3c343f094435bf679c7c
target=linux-x64
shstk=MANDATORY_ENABLE_AND_LOCK_BEFORE_FIRST_DIRECT_CALL
wrss=DISABLED_AND_LOCKED
runtime_threads=ONE_KERNEL_CPU_POOL_PLUS_REACTOR_AND_BOUNDED_BLOCKING
runtime_clone_flags=0x01bd0f00
clone_untraced=REQUIRED
broker_runtime=STATIC_PIE_RUST_GLIBC_NO_GO_PRODUCT_RUNTIME
host_runtime=PATCHED_DYNAMIC_RTLD_PRE_FIRST_CALL_LOCK
seccomp=COMMON_VERIFIED_32_OBJECT_COMPILER_V2
trace=PINNED_KERNEL_PROPERTY_BUNDLE_REQUIRED
second_pool=FORBIDDEN
passive_or_no_cet=FORBIDDEN
fallback=FORBIDDEN
```
<!-- END LINUX_CONTROL_FLOW_SECURITY_V1 -->

The exact inner UTF-8/LF bytes with one final LF form this projection.
