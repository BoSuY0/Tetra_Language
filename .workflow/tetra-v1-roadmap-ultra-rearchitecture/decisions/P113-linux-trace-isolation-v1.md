# P113 — Linux trace isolation v1

Decision ID: `ADR-TRACE-ISO-V1`.

Status: `DECIDED`.

Decision authority:
`user-delegated autonomous technical adjudication by GPT-5.6 Sol Ultra`.

## Problem

Native v1 images require a machine-provable guarantee that no external tracer,
same-mm process, procfs description, capability override or instrumentation
path can observe or alter a protected process after admission. The guarantee
must begin before the first userspace instruction, survive fork and re-exec,
and permit bounded read-only evidence without reintroducing trace authority.

## Current observed state

The predecessor contract staged state before `exec_mmap`, left an old-mm
description ambiguity, named three nonexistent or wrong kernel hook owners,
used an exact-100-ms observation requirement and retained historical
Yama/`PR_SET_PTRACER` consumers. P123 source replay proved those bytes unsafe.
The current repository has architecture documents and future tasks but no
implemented patch, boot receipt or product release evidence.

## Hard constraints

1. Correctness and fail-closed behavior dominate cost and convenience.
2. One kernel owner controls transition, state, enforcement and revocation.
3. No second trace authority, debugger exception or global mutable allowlist.
4. Every admission is exact-source, exact-image and exact-generation bound.
5. Old mm, stale receipt and pre-receipt capability reuse deterministically
   fail.
6. Static build proof and booted proof remain separate evidence classes.
7. Resources, timing, retries and report schemas are bounded and exact.

## Affected modules and contracts

- Linux 6.18.38 exec, mm, procfs, ptrace, pidfd, kcmp, perf and coredump paths;
- Execution Kernel and Kernel↔memrt binding;
- compiler/linker ELF-property emission and runtime object trust;
- Actor, broker and Surface clone/launch contracts;
- control-seal, security-authority and release-evidence validators; and
- roadmap tasks `V1-041P/T/S/V`, `V1-050`, `V1-069C` and `V1-084H`.

## Alternatives

| Design | Correct | Secure | Owner | Proof | Cost | Total |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Kernel ELF property plus mm revocation | 238 | 188 | 100 | 79 | 19 | 969 |
| Per-lineage microVM | 222 | 190 | 61 | 71 | 5 | 781 |
| Host-wide Yama 3 plus seccomp | 158 | 142 | 72 | 55 | 17 | 667 |
| Yama 1 plus capture ptracer | 92 | 76 | 34 | 29 | 20 | 421 |
| Post-exec dumpability | 61 | 48 | 29 | 19 | 24 | 298 |

The total also includes v1 semantics, bounded determinism, ABI/migration,
performance and maintainability using the task-wide 1000-point weighting.

## Selected design

Use a pinned Linux 6.18.38 ELF-property patch. The loader stages a main and
interpreter descriptor before the point of no return. `begin_new_exec`
revalidates every fallible condition. `exec_mmap` commits under its write lock
before the mm swap: new mm becomes isolated, old mm becomes revoked,
dumpability becomes zero and task-group generation is release-published.

An exact target-self-opened O_RDONLY proc-mem description receives one
internal fmode capability. It permits reads only while its pinned mm remains
current, isolated and nonrevoked. Every write and every revoked read fails.
Sensitive FDs arrive only after an external, two-sample 512-byte receipt.

## Exact invariants

1. Every protected exec has one thread and `mm_users == 1`.
2. No ptrace or `LSM_UNSAFE_PTRACE*` state exists at commit.
3. Main/interpreter properties are independently parsed and exactly equal.
4. New-mm bit 32 and old-mm bit 33 are set before `task->mm` changes.
5. Initial generation is one; re-exec increments without wrap.
6. An isolated mm is never dumpable above zero.
7. Enforcement precedes same-mm/group, UID, userns and capability fast paths.
8. External denial never kills target; outgoing isolated trace/dumpability
   denial kills only the isolated caller's thread group.
9. Only internal fmode bit 30 authorizes isolated proc-mem read.
10. No sensitive capability crosses before receipt verification.

## Ownership and lifecycle

The immutable build owns property bytes. Trust owns image authentication. The
pinned kernel owns transition and enforcement. The Execution Kernel pidfd
owner owns external sampling, receipt and child-plan binding.

```text
UNPROTECTED
-> ROOT_EXEC_CHECK
-> TRACE_ISOLATED
-> INHERITED
-> REEXEC_VALIDATED
-> DRAINING
-> REAPED
```

No runtime or Host component may emulate, clear or transfer the kernel state.

## ABI and data layout

- one 84-byte little-endian ELF note, type `0x54545201`;
- `signal_struct`: u8 flag, seven zero bytes, atomic64 generation;
- `mm->flags`: isolated bit 32 and revoked bit 33;
- `fmode_t`: target-self-mem capability bit 30;
- `TetraTraceHelloV1`: exactly 64 bytes;
- `TetraTraceIsolationReceiptV1`: exactly 512 bytes; and
- exact hash preimages in `TRACE_ISOLATION_RECEIPT_HASHES_V1`.

The complete byte layout and five normative projections are authority in
`docs/architecture/linux_trace_isolation_v1.md`.

## Failure behavior

Before commit, any mismatch returns `EPERM`, closes staged resources and emits
no receipt. After commit, an external forbidden operation returns `EPERM`
without target termination. An isolated caller's forbidden outgoing operation
returns `EPERM` and force-kills only its thread group. There is no fallback,
retry, threshold, restamp or unprotected re-exec.

## Concurrency and memory ordering

Commit occurs under the write side of `exec_update_lock`. Flag/generation
publication is release; enforcement acquisition is acquire. Status uses one
read-locked snapshot. Fork state is complete before child wakeup. `mem_rw`
checks revocation before every page chunk, preventing a concurrent re-exec
from extending a stale read authority.

## Resource limits

- one 84-byte property per image;
- one flag plus u64 generation per task group;
- two mm bits and one fmode bit;
- one 64-byte hello and one 512-byte receipt per image generation;
- exactly two samples, at least 100 ms apart, complete within one second;
- zero retry, trace queue, daemon, allowlist or mutable counter.

## Migration path and compatibility

Only the exact Linux 6.18.38 source, patch, config, property, hook manifest and
receipt ABI are compatible. A successor requires a complete rebuild of kernel
and protected images, new boot evidence and invalidation of all downstream
security/release reports. Schema translation and historical-report restamping
are forbidden.

## Negative tests

Tests cover active tracing, sibling/mm-sharing exec, malformed property,
generation wrap, commit-order visibility, lost inheritance, same-mm/group and
capability bypasses, process-vm/madvise/proc/pidfd/kcmp/perf paths, old-mm
reuse, every write, coredump/instrumentation config substitution, pre-receipt
FD transfer, timing retry, stale receipt, and each hook-manifest mutation.

## Evidence gates

`V1-041T` performs a clean network-denied double build and static source/hook
verification. `V1-041S` integrates the exact note. `V1-041V` boots the exact
image and runs positive/adversarial corpora. `V1-084H` consumes the boot proof
with actual product-image hardware evidence. Producer verdicts are not verifier
inputs.

## Rejected alternatives

- post-exec dumpability: race before first userspace instruction;
- Yama 1/`PR_SET_PTRACER`: deliberately grants forbidden trace authority;
- Yama 3: global policy with incomplete same-mm/instrumentation closure;
- privileged capture worker: violates single owner and least authority;
- LSM-only hook: stock fast paths precede or bypass it; and
- per-lineage microVM: stronger isolation but duplicates lifecycle/resource
  owners and does not justify the added boundary for this pinned native v1.

## Residual risks and nonclaims

Kernel-memory compromise and hostile hypervisor/firmware remain out of scope.
The decision freezes implementation, not current runtime evidence. Until
`V1-041V` and `V1-084H`, no product runtime-isolation claim is permitted.

## Source digests

Linux archive:
`ac26e508abd56e9f8b89872b6e10c49fc823bcc70d8068a5d8504c1a7c4ff045`.

Normative projections:

- semantic: `298fa5b02eb3db265080db937cdc70e49cd322eacd1be396521c715375fa5f7f`;
- hooks: `179f19099dd4623c34eb34d39d1dbff96df27114064ca3c7794ab1d64b04d7f1`;
- config: `5093142fe2366cd702df6995f47024637dc2c0b505d1a0e7c0425ae0d7bb5b7b`;
- receipt: `95dbe378a59cccd9184c6bd9dcd6c3683e3160fb4441b169786e59aa057cbd69`;
- bundle: `ca94b0b1bca2eafaaf9a1a468779a0f85a36bfcbe4bf3c343f094435bf679c7c`.

## Independent reviewers

- `/root/p123_trace_bundle_verifier` — source replay;
- `/root/p118_allocator_trace_cross_rebuttal` — allocator/trace boundary; and
- a fresh non-author trace reviewer required by final workflow verification.

These are internal AI agent IDs, not human approvals or signatures.
