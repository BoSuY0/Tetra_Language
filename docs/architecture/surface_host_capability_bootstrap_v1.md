# Surface Host capability bootstrap v1

Status: `DECIDED`.

Decision ID: `ADR-SURFACE-HOST-CAPABILITY-V1`.

Decision authority:
`user-delegated autonomous technical adjudication by GPT-5.6 Sol Ultra`.

Implementation state: `PLANNED_NOT_IMPLEMENTED`.

This contract owns the protected dynamic Host image, post-trace capability
adoption, exact auxiliary-thread plan, late Wayland/AT-SPI connection and
READY boundary. Accessibility semantics and app-menu data ABIs are separate
versioned children.

This revision consumes P168 native successor
`ce2fade538446e0a6da0837c02855b6dbb831b8d964a8eba9b48eff8e6453769`,
P176 integration/rebuttal
`a28c7b02186dac1c75660407930861df6090b96ea9ae27a1de528fa3410a53fe`
and `403cb5b153b2d68064fdf912d2bb65ec278b6d2ca1d9408b3f8af031a11f13d5`,
and P179 source audit/rebuttal
`799ed5968b93faa1c29c0ae573a6b414de01f62fa85b5c059fdf954cc0cdec38`
and `06100cf10fa5f706d95fcf46cadc3da56d19d2c6646a740579c90895b7d5969e`.
Review packets are provenance, not source/runtime/release evidence. The P207
security projection cascade replays this payload from current canonical bytes;
renderer, ledger, authority-registry and generated-output digests remain one
downstream generation-3 publication transaction.

This contract consumes the autonomous coordinator decisions:

- `TD-010C-SURFACE-NATIVE-TOPOLOGY-V1`,
  `.workflow/tetra-v1-roadmap-ultra-rearchitecture/decisions/`
  `P182-surface-toolchain-topology-successor.md`, SHA-256
  `5ab1c4f763b55739fa286d338a6000c3b010bd2e4c5308a879192d165d0f5aea`;
- `TD-010D-EXACT-UPSTREAM-PROVENANCE-V1`,
  `.workflow/tetra-v1-roadmap-ultra-rearchitecture/decisions/`
  `P185-toolchain-provenance-successor.md`, SHA-256
  `fca3f2224a6d57e6c61e8c1926078d8df552fae4e19ea0e5ecc93fcfdd7287e3`.

TD-010C supersedes predecessor process ownership, native topology and V1-104
authority. TD-010D supersedes source acquisition and source-lock provenance;
it changes no Host/DRM wire ABI, arena, queue, fd, handle, timing or rendering
tolerance. `ADR-SURFACE-HOST-CAPABILITY-V1` remains the base ID. The predecessor
ownership and source-lock paths are stale and have no adapter.

## 1. Problem and observed state

The predecessor passed launch, Wayland, D-Bus, DRM, font and locale authority
before protected exec. It also described a temporary size-only clone filter,
omitted `CLONE_UNTRACED`, called a 12,288-byte clone plan one page and allowed
the launcher rather than Host to own peer connections. Those choices violate
trace admission, process identity and exact seccomp semantics.

## 2. Hard constraints

1. Exec receives only immutable image closure and fd3 bootstrap.
2. The generic trace HELLO and receipt precede every data capability.
3. All received rights are staged outside the final fd range before mapping.
4. Host itself connects Wayland and AT-SPI after receipt and before H3.
5. The clone ABI has 63 rows, but only rows 1..8 are active. H0/H1/H2 allow
   those eight exact tuples; H3 returns EPERM for those eight and every
   disabled row or mutation kills.
6. The common stack geometry owns physical extents; Host owns count and plan.
7. No generic session bus, reconnect, ancillary protocol FD or path fallback.
8. Landlock uses stacked F1/F2 layers so the two exact pathname connections
   remain possible and all later AF_UNIX resolution is denied.
9. Peer executable identity is transitively attested by sealed no-reexec launch
   receipts plus `SO_PEERPIDFD`/`PIDFD_GET_INFO`, never by inaccessible procfs.
10. Every mapping, fd, thread, filter, deadline and receipt is bounded.

## 3. Alternatives

| Connection design | Score / 1000 | Result |
| --- | ---: | --- |
| launcher-preconnected peers | 743 | rejected |
| late transfer of launcher-connected peers | 866 | rejected |
| Host self-connect after trace receipt | 942 | selected |

| Clone policy | Score / 1000 | Result |
| --- | ---: | --- |
| size-only H0, later exact filters | 659 | rejected |
| hand-optimized cBPF | 828 | rejected |
| common deterministic compiler, active rows only | 962 | selected |
| seccomp user notification | 635 | rejected |

## 4. Ownership and tasks

`V1-041T` owns trace isolation. `V1-041P` owns seccomp compilation.
`V1-041S` owns common thread geometry. `V1-050` implements image closure,
bootstrap and capability substrate. `V1-075` integrates the direct native
Surface Host and owns this final security authority. `V1-084H` owns hardware
evidence.

V1-050 directly hard-consumes V1-000, toolchain lock v2, authenticated source
lock, capsule-tree and acquisition receipts. Generic governance ancestry or a
matching compiler basename cannot replace that exact artifact edge. V1-075
consumes every Host/broker subject, and V1-084H consumes the resulting
integration plus exact physical-device evidence. The P168/P176 topology and
source-lock strengthening do not change any Host/DRM-broker ABI, arena
partition, queue/fd/handle cap, timing bound or latency tolerance below.

The authenticated source lock is the exact v2 pair
`docs/contracts/release/native-bootstrap-source-lock.v2.schema.json` and
`docs/release/v1_0/native-bootstrap-source-lock.v2.json`. A `.v1` path, alias,
dual publication or compatibility reader rejects before V1-050.

Host consumes only H0..H3 from `seccomp_policy_compiler_v2.md`. Their semantic
rules preserve the 63-row ABI but authorize only active rows 1..8. The
additional C5..C7 objects are bundle siblings and do not widen the Host process
filter.

`A11-LT1-N100-CAP-v3` is the only promotable Surface environment profile. It
supersedes the package-ICD v1 and Mesa-25.2.8 v2 drafts with source-built Mesa
26.1.4, libdrm 2.4.134, Vulkan-Loader/Headers SDK 1.4.350.1, Wayland 1.25.0,
wayland-protocols 1.49, and Linux 6.18.38. V1-050 owns the v3 schema/instance,
complete source/build closure, four Mesa/libdrm patches, fd196 capability
record, memory-safe DRM broker, early-resolver/thread manifests, and no-path
negative receipt. V1-050
also owns the two-layer Landlock receipt, two peer-launch receipts, the closed
pre-READY peer-pidfd ledger, and source/ELF-equal
`SurfaceDrmBrokerV1`. Their binary layouts and derivation rules are normative
in `native_toolchain_capsule_v2.md` sections 11.6 and 11.7. Old v1 or v2
environment evidence has no adapter and cannot promote.

## 5. Initial exec closure

The child process clone includes `CLONE_UNTRACED` and no VM, thread, sighand,
files or TLS sharing. The post-exec fd table is exactly:

| FD | Object |
| ---: | --- |
| 0 | sealed zero-byte O_RDONLY `HostNullV1` |
| 1 | distinct sealed zero-byte O_WRONLY `HostNullV1` |
| 2 | distinct sealed zero-byte O_WRONLY `HostNullV1` |
| 3 | authenticated nonblocking `SOCK_SEQPACKET` bootstrap |
| 5 | sealed O_RDONLY Host PIE used by `execveat` |
| 6 | sealed O_RDONLY `HostObjectClosureManifestV1` |
| 64..63+N | sealed O_RDONLY RTLD/DSO rows, `N=5..128` |

Fds 4, 7, 8..63, 64+N..1023 and every higher fd are closed. No launch ticket
or writable receipt sink exists: the authenticated capability-adoption record
is the attempt ticket, and fd3 carries the final receipt. This removes two
mutable pre-admission authorities.

The env vector is exactly `LC_ALL=C`, `LANG=C`, `TZ=UTC` in that order. Its
NUL-concatenated digest is
`6692f19faf8d2639fdcb04962fc904ea1ab30d55e474f2f3de8540be935ae44c`
and is bound by the contextual object-manifest digest. One extra, reordered, or
changed row rejects. `HOME`, `PATH`, `XDG_*`, `WAYLAND_*`, `DISPLAY`, `DBUS_*`,
`LD_*`, `GLIBC_TUNABLES`, Mesa/Intel/Vulkan debug/cache variables, and proxy
variables are absent; fd3 adoption is the sole discovery/capability channel.

Immediately before `execveat(5,"",argv,envp,AT_EMPTY_PATH)`, fd 5, fd 6, and
every fd 64..63+N have `FD_CLOEXEC=0`, access mode `O_RDONLY`, the exact
manifest seals, and no writable or duplicate open-file description. Missing fd
6, `FD_CLOEXEC` on a closure fd, an unused fd in 64..191, or any other survivor
rejects before exec. A private minimal procfs remains mounted solely because
the kernel must resolve the literal interpreter during exec. Before exec,
`no_new_privs` plus phase-1 seccomp denies all user-space path opens, readlinks,
and mount operations, while allowing the exact IP/argument-bound launcher
`execveat` and Landlock setup only from the raw-RTLD bootstrap range. Landlock
is deliberately not applied pre-exec because its execute check can make kernel
`PT_INTERP` resolution fail with `EACCES`.

The literal interpreter is `/proc/self/fd/64`. Main and interpreter carry the
exact trace property. Before the first direct CALL, the patched RTLD raw prefix
sends one generic 64-byte `TetraTraceHelloV1`, blocks, validates the external
512-byte receipt and installs H0. It authenticates the kernel-mapped row 0
without remapping it, maps only manifest rows 1..N-1 from their existing fds,
and accepts no cache, environment, JSON, RPATH, RUNPATH, SONAME, or filesystem
lookup. After graph/relocation authentication it retains the immutable parsed
table in private memory. Before relocations, constructors, or Host, it installs
Landlock layer F1. F1 handles every Linux 6.18.38 filesystem right except
`LANDLOCK_ACCESS_FS_RESOLVE_UNIX`, has no allow rule, and proves denial for
every handled right. Phase-2 seccomp denies every path, mount, re-exec,
unmanifested connect, and unmanifested Landlock operation. It permits only the
two exact pre-H3 connects and peer-pidfd verification sites plus exact no-rule
F2 create/restrict sites; no `landlock_add_rule` site exists. RTLD then closes
fd 5, fd 6, and all 64..63+N. Immediately before Host entry the table is
exactly fds 0, 1, 2, and 3. The private
`__tetra_dlopen_manifest_row_v1` can return only an already mapped generic
`VULKAN_ICD=4` row. The current A11 profile binds that row to the exact Intel
ICD and N100 evidence; the ABI enum itself is vendor-neutral.

## 6. Seven-FD post-trace adoption

After trace receipt, the launcher sends one `HostCapabilityAdoptionV1` with
exactly seven rights for targets 192..198.

The record is 512 little-endian bytes:

| Offset | Bytes | Field |
| ---: | ---: | --- |
| 0 | 16 | magic `TETHOSTCAPADOPV1` |
| 16 | 4 | header bytes, 512 |
| 20 | 4 | ABI, 1 |
| 24 | 4 | flags, 127 |
| 28 | 4 | rights count, 7 |
| 32 | 4 | first target, 192 |
| 36 | 4 | last target, 198 |
| 40 | 4 | stage minimum, 256 |
| 44 | 4 | stage maximum, 262 |
| 48 | 4 | final `RLIMIT_NOFILE`, 199 |
| 52 | 12 | zero |
| 64 | 32 | trace-receipt digest |
| 96 | 32 | Host image digest |
| 128 | 32 | capability-manifest digest |
| 160 | 32 | A11 profile digest |
| 192 | 32 | Wayland-discovery digest |
| 224 | 32 | AT-SPI-discovery digest |
| 256 | 32 | DRM-broker/device joint-receipt digest |
| 288 | 32 | font-pack digest |
| 320 | 32 | locale-pack digest |
| 352 | 32 | target-order digest |
| 384 | 32 | H0-filter digest |
| 416 | 32 | self SHA-256, zero while hashing |
| 448 | 8 | target bitmap, `0x7f` |
| 456 | 4 | packet bytes, 512 |
| 460 | 4 | control bytes, 80 |
| 464 | 4 | credential `cmsg_len`, 28 |
| 468 | 4 | rights `cmsg_len`, 44 |
| 472 | 4 | required msg flags, zero |
| 476 | 4 | stage count, 7 |
| 480 | 32 | final fd-table digest |

Flags are `POST_TRACE`, `STAGE_ALL`, `TWO_UNCONNECTED_PEERS`,
`PRECONNECTED_DRM_BROKER`, `SEALED_DATA`, `EXACT_TARGETS` and `SINGLE_SHOT`.

| FD | Final object |
| ---: | --- |
| 192 | sealed capability/discovery manifest |
| 193 | sealed A11 policy envelope |
| 194 | unconnected nonblocking Wayland AF_UNIX stream socket |
| 195 | unconnected nonblocking AT-SPI AF_UNIX stream socket |
| 196 | preconnected nonblocking DRM-broker `SOCK_SEQPACKET` channel |
| 197 | sealed font pack |
| 198 | sealed locale pack |

Host calls `recvmsg(MSG_CMSG_CLOEXEC)` once, verifies credentials/cmsgs and all
digests, stages every source to 256..262, closes source aliases, maps targets
with `dup3`, closes stages, sweeps the table and lowers hard/soft
`RLIMIT_NOFILE` to 199. An in-place or iterative rename algorithm is forbidden.

## 7. Exact Host clone plan

Before H0, raw RTLD allocates every auxiliary reservation using
`NativeThreadStackGeometryV1` and builds `HostClonePlanV1` as one 12,288-byte,
three-page R--/NX mapping:

```text
512-byte header
63 * 128-byte immutable rows
3,712 required-zero bytes
```

The first 88 row bytes are exact Linux `clone_args`; bytes 88..95 are ordinal
and flags u32; bytes 96..127 are the row geometry digest. All row and mapping
bytes are final and have no writable alias before H0.

Worker flags are exactly:

```text
CLONE_VM | CLONE_FS | CLONE_FILES | CLONE_SIGHAND |
CLONE_THREAD | CLONE_SYSVSEM | CLONE_SETTLS | CLONE_PARENT_SETTID |
CLONE_CHILD_SETTID | CLONE_CHILD_CLEARTID | CLONE_UNTRACED
= 0x00bd0f00
```

`stack_size=2,097,152`; `exit_signal=0`; `set_tid`, `set_tid_size` and `cgroup`
are zero. Stack, TLS and TID-cell pointers come from the immutable row.

The header active-row bitmap is exactly `0x00000000000000ff`. H0, H1 and H2
each contain only eight clone rules with exact syscall 435, post-syscall RIP,
active row pointer, size 88 and zero unused arguments. Rows 9..63 are
`RESERVED_DISABLED`; they have no ALLOW leaf. H3 contains the same eight rule
IDs and comparisons but returns typed `EPERM`. Any disabled row, mutated field,
or different callsite reaches group exhaustion and `KILL_PROCESS`. The common
compiler owns all bytes and counts; handwritten instruction formulas are
forbidden.

Only eight rows are instantiated before H3: row 1 Surface reactor, rows 2..5
Mesa shader-compile workers, row 6 ANV queue-submit, row 7 ANV WSI-present, and
row 8 ANV sync-wait. Rows 9..63 stay reserved and never clone. The
source-patched Mesa/ANV/libdrm closure can request a row only through
`HostThreadFactoryV1` and private
`__tetra_pthread_create_manifest_row_v1`; it contains no raw pthread/clone,
detached, autonomous util-queue, or post-H3 creation path. Each thread uses the
manifested TLS/stack/TID/entry/generation, acknowledges bootstrap READY before
H3, and waits at an immutable raw-trampoline start gate. Deferred library
initialization after H3 opens the eight gates in row order. Every thread is
joined in reverse row order during shutdown.

### 7.1 TLS, memrt and Execution Kernel boundary

Host main and its eight manifested helpers use only the glibc TLS regions
declared by their immutable `HostClonePlanV1` rows. They never invoke a memrt
attach, read or detach operation; never interpret, decode or zero-test
`%fs+56` as a memrt slot; and never carry a memrt TLS base or generation in a
Host object, receipt or IPC message. Host `%fs+56` has glibc-private meaning
only and cannot establish a Tetra worker identity.

`SurfaceDrmBrokerV1` is a single-reactor Rust `no_std` static PIE. It contains
no glibc or other libc, Tetra thread-runtime TLS, `PT_TLS`, TLS relocation,
`__tls_get_addr`, pthread symbol, second clone site, memrt mapping or FS-base
swap. The broker has no memrt or Kernel-worker identity.

The one Execution Kernel remains the sole owner of Tetra runtime CPU-worker
threads, worker identity and memrt TLS. Host's nine manifested image threads
are not a Kernel or a second runtime pool, and the broker is one non-Kernel
reactor. Neither process creates, embeds or delegates a Kernel pool. The fd196
wire ABI contains no memrt base, generation, slot word, worker ID or attach
capability. Any such field, call, symbol, mapping or second pool is terminal.

ELF constructors are not a hidden pre-factory path. Non-glibc closure objects
have no `DT_INIT`, nonempty init array, IFUNC, IRELATIVE, or audit callback.
RTLD admits only the bounded `GlibcEarlyResolverManifestV1`, suppresses normal
init dispatch, and enters the raw Host bootstrap. After the fd196 broker
channel and all seven capabilities are authenticated and H1/H2 are installed,
Host activates the
factory and creates only the eight raw trampolines. It connects and
authenticates both peers, closes both peer pidfds, installs F2 and TSYNC H3,
then invokes explicit glibc, Wayland, Vulkan-loader, and ANV/libdrm initializers
exactly once. Any early constructor, library entry, driver work, extra thread,
peer, confinement, or init failure is terminal.

## 8. Dual Host-owned late connection

Deterministic order is:

1. connect Wayland fd194;
2. connect AT-SPI fd195;
3. acquire peer pidfds as fd4 and fd5;
4. verify both `PIDFD_GET_INFO` rows and peer-launch receipts;
5. prove both peers alive, close fd5 then fd4, and prove `EBADF`;
6. install no-rule `RESOLVE_UNIX` Landlock F2;
7. install H3 with TSYNC;
8. run deferred initializers and authenticate/handshake each protocol;
9. emit Host bootstrap receipt and READY.

Both `connect` calls are post-exec, post-receipt and pre-H3. H1/H2 bind the
exact saved return RIP immediately after a verified `0f 05`, fd, sealed
sockaddr pointer and length. Return zero or `EINPROGRESS`
is legal. EINPROGRESS shares one five-second absolute deadline and must finish
with `SO_ERROR=0`.

For each socket Host validates domain/type/protocol, `SO_PEERCRED`,
`SO_PEERSEC`, `SO_COOKIE`, and the sealed discovery receipt. It obtains the
peer pidfd with exact `SO_PEERPIDFD=77`, then issues exact
`PIDFD_GET_INFO` with an 80-byte zeroed Linux 6.18.38 structure and input mask
7. Output mask must equal 7; pid/tgid/ppid, every uid/gid view, and cgroup ID
must equal `SurfacePeerLaunchReceiptV1`. The peer executable is transitively
attested by that source/control-sealed receipt and its inherited one-exec
filter; Host makes no direct `/proc/<pid>/exe` rehash claim. H3 removes
socket/connect and Landlock setup while leaving only reactor-owned
sendmsg/recvmsg. Reconnect is forbidden.

The temporary role is `PEER_PIDFD_VERIFY=12`, cap two, logical and mapped byte
cap zero. Both rows are `CLOSED_VERIFIED` before F2/H3 and never survive READY.
The runtime role set remains 1..11 with LIVE cap 70; pre-READY total is at most
two and does not borrow runtime credits. A third pidfd, result other than fd4
then fd5, stale mask, absent cgroup field, failed close, leaked pidfd, or a peer
that becomes readable or hung-up before close is fatal.

F2 handles only `LANDLOCK_ACCESS_FS_RESOLVE_UNIX` and has no allow rule. Its
successful restrict receipt and the closed pidfd ledger precede TSYNC H3.
Later pathname AF_UNIX resolution fails `EACCES`, independently of H3's
connect denial.

Wayland uses the exact authenticated nested-Weston path. AT-SPI uses exactly:

```text
unix:path=/run/user/<uid>/at-spi/bus
```

DISPLAY is absent and XWayland disabled. Lists, abstract sockets, TCP, escapes,
parameters, suffixes and substitutions reject. Both peers observe Host PID.

### 8.1 DRM-broker adoption

The capability launcher starts and attests `SurfaceDrmBrokerV1` before sending
the Host adoption packet. Broker fd 196 is the sole actual Intel render-node
open file description; broker fd 3 and Host fd 196 are the two ends of one
preconnected nonblocking `SOCK_SEQPACKET`. The launcher closes every render-fd
and channel alias after both endpoint receipts. The Host never owns or receives
a render fd, and its filters kill every ioctl.

The fd-192 manifest binds the joint attempt, broker image/unsafe manifest,
source-built Rust toolchain, device/IOMMU identity, operation catalog, broker
seccomp/Landlock, channel socket identity and actual broker render-fd identity.
Host ANV/libdrm uses only the pointer-free 160-byte-header broker ABI from
`native_toolchain_capsule_v2.md` section 11.7. It may transfer only the exact
sealed-blob, present-dma-buf and sync-file roles. A broker crash, generation
mismatch or channel EOF invalidates all Host GPU handles and the complete Host
generation; no in-process restart or direct-ioctl fallback exists.

Present dma-bufs are never mapped by Host; it may only adopt, SCM_RIGHTS-send to
authenticated Wayland and close. Broker uses explicit sync-file readiness and
never a blocking DRM wait or implicit sync. Completion responses may arrive out
of request order but are matched exactly once by generation+sequence, so an
unsignaled submission cannot starve status or cancel. The broker has a fixed
33554432-byte partitioned/scrubbed arena and no general allocator. Its exact
partition offsets are 0, 4096, 69632, 8458240, 25235456 and 29429760. It holds
one 65536-byte packet, one 8388608-byte blob, one command slot, 64 terminal
responses, 1024 pending transcript rows and fixed state. Only one input fd may
be the blob; the second is one sync-file role or absent.

After packet authentication, checked monotonic arithmetic requires
`now+100000 <= deadline <= now+16666667`. One tick-entry time sample expires
due work before the tick classes; CANCEL cannot alter its target deadline. A
fatal transition closes broker channel fd3 once, performs no post-DEAD parse,
lets the kernel discard queued records and queued `SCM_RIGHTS`, then closes the
live registry and real render fd196. Host EOF invalidates the generation once.

## 9. Host bootstrap receipt

`HostBootstrapReceiptV1` is exactly 512 little-endian bytes and is sent once
over fd3 with no ancillary data:

| Offset | Bytes | Field |
| ---: | ---: | --- |
| 0 | 16 | magic `TETHOSTBOOTRCV1\0` |
| 16 | 4 | record bytes, 512 |
| 20 | 4 | ABI, 1 |
| 24 | 4 | flags, 16383 |
| 28 | 4 | lifecycle state, READY |
| 32 | 32 | trace-receipt digest |
| 64 | 32 | capability-adoption digest |
| 96 | 32 | Host image-closure digest |
| 128 | 32 | object-closure-manifest digest |
| 160 | 32 | raw RTLD-entry receipt digest |
| 192 | 32 | H0 final-program digest |
| 224 | 32 | H1 final-program digest |
| 256 | 32 | H2 final-program digest |
| 288 | 32 | H3 final-program digest |
| 320 | 32 | clone-plan digest |
| 352 | 32 | thread-registry digest |
| 384 | 32 | dual-connect transcript digest |
| 416 | 32 | terminal authority-set digest |
| 448 | 32 | self SHA-256, zero while hashing |
| 480 | 8 | Host generation, one |
| 488 | 4 | total thread count, exactly 9 |
| 492 | 4 | object count, 5..128 |
| 496 | 4 | connected-peer count, two |
| 500 | 4 | final-filter generation, four |
| 504 | 8 | zero |

Flags bind trace, image closure, capability table, SHSTK, exact active-row
clone plan, H0/H1/H2/H3, F1/F2, peer launch/pidfd proof,
`SurfaceDrmBrokerV1`, TSYNC and no reconnect. The terminal authority-set
digest is SHA-256 over domain `TETRA_HOST_TERMINAL_AUTHORITY_SET_V1\0`, then
the AT-SPI policy, F1, F2, ordered peer-launch receipts, closed peer-pidfd
ledger, DRM-broker operation-catalog/joint-receipt digest, and H3 digest in
that order.

## 10. Lifecycle and ownership

```text
ABSENT
-> IMAGE_CLOSURE_AUTHENTICATED
-> EXEC_RAW
-> TRACE_RECEIPT_VALID
-> H0_FILTERED
-> CAPABILITIES_ADOPTED
-> ALL_MAPPED
-> F1_RESTRICTED
-> H1_FILTERED
-> APP_ATTESTED
-> H2_FILTERED
-> EIGHT_TRAMPOLINES_READY
-> PEERS_CONNECTED
-> PEERS_PIDFD_VERIFIED
-> PEER_PIDFDS_CLOSED
-> F2_RESTRICTED
-> H3_FILTERED
-> DEFERRED_INIT_COMPLETE
-> THREAD_GATES_OPEN
-> DRIVER_PREWARMED
-> PROTOCOLS_AUTHENTICATED
-> READY
-> DRAINING
-> DEAD
```

Raw RTLD owns image mapping, F1 and H0/H1. Host bootstrap coordinator owns H2,
raw trampoline creation, peers, F2, H3, deferred initialization and prewarm.
The Surface reactor is the sole runtime protocol owner. No state leaves DEAD
and no generation is retried in place.

## 11. Resource and failure bounds

- closure objects: 5..128;
- immutable code descriptors: 64..191;
- capability rights: exactly 7;
- capability stage: 256..262;
- auxiliary threads: exactly 8, total threads exactly 9;
- clone plan: exactly 12,288 bytes;
- seccomp programs: H0/H1/H2/H3 under common compiler caps, eight clone rows;
- Landlock layers: exactly F1 then F2, zero allow rules;
- peer pidfds: exactly two, fd4/fd5, zero-byte credit, both closed pre-H3;
- Host/broker packets: at most 65,536 bytes, one blob plus one optional
  sync-file input, two output fds and 64 outstanding sequences;
- broker arena/RSS/transcript: 33,554,432/67,108,864 bytes and at most 1,024
  pending rows;
- broker DRM policy: 1..256 rows and at most 16,640 bytes;
- one shared five-second connect deadline;
- final `RLIMIT_NOFILE`: 199;
- zero reconnect, late thread, executable map or capability retry.

Any identity, receipt, mapping, thread, filter, TSYNC, peer or table mismatch
exits and is reaped. There is no CPU-only, unfiltered, preconnected, generic
session-bus or public-pthread fallback.

## 12. Negative tests

Tests reject a pre-receipt capability, preconnected 194/195, swapped peers,
wrong connect IP/fd/pointer/length, mutable sockaddr, wrong peer identity,
PID reuse, exec after sealed receipt, cgroup swap, missing/third/leaked pidfd,
stale `pidfd_info` mask, missing cgroup ID, peer death, reconnect, or connect
after F2/H3; F1 handling `RESOLVE_UNIX`, an F1/F2 allow rule, missing F2, or
post-H3 Landlock setup; size-only clone rule, missing `CLONE_UNTRACED`, wrong
plan bytes/pages, writable plan alias, H3 ALLOW, mutated tuple returning EPERM,
raw clone not killing, pre-H3 row 9, active bitmap drift, TSYNC positive TID,
thread 64, filter widening, extra fd, stage collision, source alias, ambient fd
and historical P94/P97 report reuse. Loader fixtures additionally reject
`FD_CLOEXEC` on fd 5/6/64,
missing fd 6, a writable closure alias, a leaked duplicate, wrong
`PT_INTERP`, row-0 remap, any post-loader fd outside 0..3, any procfs open or
readlink, pre-exec Landlock `EACCES`, Host Landlock relaxation/re-exec, an
ambient loader/ICD lookup, and an AMD/NVIDIA ICD under the
Intel-bound N100 A11 profile. Vendor-neutral role parsing alone must accept
`VULKAN_ICD=4`; that structural acceptance is not profile admission. Driver
fixtures reject an actual render fd in Host, a non-broker fd196, a render-fd
SCM_RIGHTS message, path/device/sysfs/udev discovery, shader/debug cache,
constructor-before-factory, raw pthread/clone,
row 9 or a ninth driver thread, thread creation after H3, and an unjoined
driver thread. DRM fixtures reject Host ioctl, pointer-bearing packet, request
plus one, wildcard or unselected broker request, fd/IP/phase/role/size/argument
substitution, trace-only admission, row 257, mutable command bytes, stale
Mesa/Linux/device digest, and source/MIR/ELF policy disagreement. They also
reject packet 65,537, blob 8,388,609, arena 33,554,433, RSS 67,108,865, fd 513,
live sequence 65, pending transcript row 1,025, terminal response 4,257, a
second blob, deadline outside `now+100000..now+16666667`, bound overflow,
CANCEL target-deadline mutation, post-DEAD receive/parse, or a second fd3
close.

Thread-boundary fixtures additionally reject Host memrt attach/read/detach,
Host interpretation or zero-test of `%fs+56`, a memrt base/generation/worker ID
in Host state or fd196 messages, broker libc/glibc/`PT_TLS`/TLS relocation/
`__tls_get_addr`/pthread/second-clone/memrt/FS-swap presence, any Host or broker
Kernel-worker identity, or creation/embedding/delegation of a second Kernel or
runtime pool.

Source-authority fixtures additionally reject an inferred/unlisted source URL,
redirect or HTTPS downgrade; Wayland sidecar absence; Vulkan tag retarget,
archive regeneration, commit/tree mismatch or invented signature; LLVM
tag/asset/API/tree mismatch; zero/two/yanked Python sdist rows; selected-row
JCS drift; MarkupSafe/packaging PEP 740 downgrade; Mako/PyYAML authentication
mode drift; any source row below `V1_000A_AUTHENTICATED`; and historical audit
or sidecar hashes reused as archive authentication. Any rejected source input
must fail before V1-050 executes a generator or Host/broker build.

## 13. Provenance and change control

The image sources, exact RTLD patch, trace bundle, common stack geometry,
seccomp compiler, Wayland, Weston and AT-SPI pins are transitive inputs. The
Wayland 1.25.0, wayland-protocols 1.49 and Weston 15.0.1 archive SHA-256 values
are respectively:

- `c065f040afdff3177680600f249727e41a1afc22fccf27222f15f5306faa1f03`;
- `ec4c8f74942d6dff7ace8b4ce4764f0ef9ff618a935d974ea77edee2ad240b14`;
- `551d039bfb0c837ba5a4d027cdb8ee16bded0eedb789821f8025d8a64b791f6d`.

The exact Wayland archive locators are:

```text
https://gitlab.freedesktop.org/wayland/wayland/-/releases/1.25.0/downloads/wayland-1.25.0.tar.xz
source-lock-ref=SL-WAYLAND-PROTOCOLS-1_49
```

Each sidecar is the literal archive URL plus `.sig`, permits no redirect, and
requires signer `34FF9526CFEF0E97A340E2E40FDE7BE0E88F5E48`. Sidecar sizes are
566 bytes; SHA-256 values are
`2a951bebd73ebe55e202cfaecd64c07b2665dc25a00cba7629fda3d7e91c0e6f`
and `b7ac08d3dc5ac88f7a29d4031b725f48dccd29d35f790a5f1de9b905d849bf3f`.

The exact Vulkan source rows are:

| Source-lock ID | Source |
| --- | --- |
| `SL-VULKAN-LOADER-1_4_350_1` | Loader |
| `SL-VULKAN-HEADERS-1_4_350_1` | Headers |

The initial URL, commit and tree are the same-ID exact records in
`native_toolchain_capsule_v2.md` and source-lock v2.

Both tags are lightweight and unsigned. Each permits one exact 302 to the
matching `codeload.github.com/<repository>/tar.gz/refs/tags/`
`vulkan-sdk-1.4.350.1` path. Authentication is exact archive size/SHA-256,
WebPKI, frozen ref/commit/tree and two independent V1-000A captures; no
signature is invented.

LLVM/Clang uses exact initial URL
`https://github.com/llvm/llvm-project/releases/download/llvmorg-22.1.8/`
`llvm-project-22.1.8.src.tar.xz`, annotated tag object
`e013073558445169e8732e25fa86e9913bfdd24e`, peeled commit
`ca7933e47d3a3451d81e72ac174dcb5aa28b59d1`, tree
`1e4fdb95266974a0cbca9ec4c6f740488322f238`, release ID 340179026 and asset ID
449271625. The asset row, redirect path, 167061596-byte size and SHA-256
`922f1817a0df7b1489272d18134ee0087a8b068828f87ac63b9861b1a9965888`
are exactly those in `native_toolchain_capsule_v2.md`; extracted source must
match its Git-tree projection.

The four pure-Python generator sources consume these exact selected-row
identities from the native source lock:

| Source-lock ID | Authentication |
| --- | --- |
| `SL-MAKO-1_3_12` | WebPKI plus council SHA |
| `SL-MARKUPSAFE-3_0_3` | mandatory PEP 740 |
| `SL-PYYAML-6_0_3` | WebPKI plus council SHA |
| `SL-PACKAGING-26_2` | mandatory PEP 740 |

The exact version API and selected-row JCS SHA-256 are the same-ID records in
`native_toolchain_capsule_v2.md` and source-lock v2.

Their literal artifact locators are:

```text
source-lock-ref=SL-MAKO-1_3_12
source-lock-ref=SL-MARKUPSAFE-3_0_3
source-lock-ref=SL-PYYAML-6_0_3
source-lock-ref=SL-PACKAGING-26_2
```

Sizes, artifact hashes, publisher identities and Integrity response hashes are
the exact rows in `native_toolchain_capsule_v2.md`; neither V1-050 nor its build
system derives a URL, resolves a version, invokes pip, or downgrades mandatory
PEP 740.
Only source-lock rows marked `V1_000A_AUTHENTICATED` enter V1-050;
`UPSTREAM_IDENTITY_VERIFIED` and `AUDIT_BYTES_VERIFIED` are noncausal evidence
levels.

Any source, ABI, fd, mapping, clone, filter, peer, lifecycle, receipt or
verifier change, or any source URL, selected index row, tag/commit/tree,
authentication mode, verification level, toolchain-lock or producer change,
requires a versioned successor and invalidates Surface, hardware, package, RC
and final evidence. Historical P94/P97/P168/P176/P179 reports have no adapter.

Independent reviewers for this revision are `/root/p168_toolchain_successor`,
`/root/p176_surface_toolchain`, `/root/p179_toolchain_primary_source`, and final
adjudicator `/root`. They are agent reviewers, not human signatures.

Residual canonical P0 findings in this contract: `0`.

Residual canonical P1 architecture decisions in this contract: `0`. P207
replays the shared security projection and digest cascade from current bytes.
The downstream authority-registry and generated-output publication transaction
must consume those exact P207 values without restamping or substitution.

## 14. Normative projection

<!-- BEGIN SURFACE_HOST_CAPABILITY_V1 -->
```text
schema=tetra.security.surface-host-capability.v1
decision=ADR-SURFACE-HOST-CAPABILITY-V1
implementation_owner=V1-075
substrate_owner=V1-050
source_authority=NATIVE_TOOLCHAIN_CAPSULE_V2_LOCK_V2
source_lock_schema=docs/contracts/release/native-bootstrap-source-lock.v2.schema.json
source_lock_instance=docs/release/v1_0/native-bootstrap-source-lock.v2.json
toolchain_lane=SURFACE_HOST_NATIVE
source_verification=V1_000A_AUTHENTICATED_ONLY
parent.LINUX_CONTROL_FLOW.projection_sha256=9a542e6e9f4304f60d82a6a94994aeb5d4795acbacfa2d4fcdcd7a0e35776dd0
parent.TRACE_ISOLATION_BUNDLE.projection_sha256=ca94b0b1bca2eafaaf9a1a468779a0f85a36bfcbe4bf3c343f094435bf679c7c
parent.SECCOMP_COMPILER.projection_sha256=a0c48b544c05279546c8cc17b50cec1e789acfb2ce21038949f6b8f7bbfc943f
parent.SECURITY_PRIVACY.projection_sha256=0a3f63b8587006fb0553d554f757349f92d0c9f2fcb4c3bc949eff9590d1384d
parent.STACK_GEOMETRY.projection_sha256=166778d5fb1c9806005294d793737cd98108723ec0b4d7ff6c1be5e5deac75f6
exec_authority=IMMUTABLE_IMAGE_CLOSURE_PLUS_BOOTSTRAP_ONLY
trace_hello=TetraTraceHelloV1_EXACT64
trace_receipt=TetraTraceIsolationReceiptV1_EXACT512
capability_adoption=HostCapabilityAdoptionV1_EXACT512_SEVEN_RIGHTS
capability_targets=192..198
capability_stage=256..262
wayland=HOST_SELF_CONNECT_FD194_POST_RECEIPT_PRE_H3
atspi=HOST_SELF_CONNECT_FD195_POST_RECEIPT_PRE_H3
clone_plan=HostClonePlanV1_EXACT12288_63_ROWS
clone_active_rows=1..8
clone_reserved_disabled=9..63
clone_flags=0x00bd0f00
clone_policy=H0_H1_H2_ALLOW_EXACT8_H3_EPERM_EXACT8_OTHER_KILL
stack_geometry=NATIVE_THREAD_STACK_GEOMETRY_V1
seccomp=COMMON_VERIFIED_32_OBJECT_COMPILER_V2
landlock=F1_ALL_EXCEPT_RESOLVE_UNIX_THEN_F2_RESOLVE_UNIX_ZERO_RULES
peer_identity=SO_PEERPIDFD_PIDFD_GET_INFO_MASK7_SEALED_NO_REEXEC_RECEIPT
peer_pidfd_role=PEER_PIDFD_VERIFY_12_CAP2_CLOSED_PRE_H3
drm_broker=SurfaceDrmBrokerV1_HOST_FD196_CHANNEL_BROKER_FD196_RENDER
host_tls=MANIFESTED_GLIBC_TLS_ONLY_NO_MEMRT_FS56_MEANING
host_runtime=EXACT9_IMAGE_THREADS_NOT_KERNEL_POOL
broker_tls=NO_LIBC_NO_PT_TLS_NO_THREAD_RUNTIME_NO_MEMRT
kernel_pool=SINGLE_EXECUTION_KERNEL_ONLY
ipc_memrt_identity=FORBIDDEN
bootstrap_receipt=HostBootstrapReceiptV1_EXACT512
final_rlimit_nofile=199
reconnect=FORBIDDEN
fallback=FORBIDDEN
```
<!-- END SURFACE_HOST_CAPABILITY_V1 -->
<!-- TETRA-AUTHORITY-DIGEST-V1
entry_id=85cf3efc1e223d13eecdc0825777976b6b592597d2da5eb9ee13f946ef42b367
payload_sha256=776f2bdeb0e83bb80cab8d1438ea571d0206149350e1b330540fee11c3f4074f
-->

The exact inner UTF-8/LF bytes with one final LF form the projection.
Independent reviewers are `/root/p120_broker_surface_cross_rebuttal` and
`/root/p124_broker_surface_adjudication`; they are AI agents, not human
approvals or signatures.
