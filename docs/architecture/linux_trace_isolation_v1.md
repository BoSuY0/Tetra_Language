# Linux trace isolation v1

Status: `DECIDED`.

Implementation state: `PLANNED_NOT_IMPLEMENTED`.

Decision ID: `ADR-TRACE-ISO-V1`.

Decision authority:
`user-delegated autonomous technical adjudication by GPT-5.6 Sol Ultra`.

This document freezes the Linux trace-isolation product contract. It does not
claim that the future patch, kernel build, boot campaign or release evidence
already exists. The implementation tasks are `V1-041T`, `V1-041S` and
`V1-041V`; `V1-084H` owns final product-image hardware evidence.

## 1. Decision and constraints

The selected design is a pinned Linux 6.18.38 patch, an immutable ELF
property and an irreversible task-group/mm state. It closes the interval before
the first userspace instruction and rejects stock fast-path bypasses.

Hard constraints:

1. Every protected exec, including re-exec, requires one thread,
   `mm_users == 1`, no ptrace and no `LSM_UNSAFE_PTRACE*` cause.
2. Main and interpreter descriptors are parsed independently and are exactly
   equal. A static image has no interpreter.
3. Fallible checks finish before the new-image point of no return.
4. State commits under `exec_update_lock` before `task->mm = new_mm`.
5. The old mm becomes irrevocably revoked; a pinned description cannot keep a
   stale observation authority across exec.
6. No UAPI, capability, user namespace, LSM, BPF map or debugger can clear or
   bypass the state.
7. Sensitive capabilities cross into a protected process only after external
   two-sample receipt verification.
8. Kernel-memory compromise and a hostile hypervisor or firmware remain
   environment nonclaims.

## 2. Alternatives and weighted decision

Scores use the adjudication order: memory safety/correctness 240, fail-closed
security 190, v1 semantics 120, single ownership 100, bounded determinism 90,
ABI/migration 70, machine proof 80, performance 50, maintainability 35 and
implementation cost 25.

| Alternative | Score / 1000 | Result |
| --- | ---: | --- |
| Pinned ELF property plus kernel commit/revocation | 969 | selected |
| Per-lineage microVM boundary | 781 | rejected |
| Host-wide Yama scope 3 plus seccomp | 667 | rejected |
| Yama 1 with `PR_SET_PTRACER` capture worker | 421 | rejected |
| Post-exec `PR_SET_DUMPABLE(0)` | 298 | rejected |

The microVM design provides a stronger hardware boundary but adds a second
scheduler, memory owner and device lifecycle without closing signed in-guest
state better than the pinned kernel property. Yama and post-exec designs leave
same-mm, early-entry or deliberate trace-authority gaps.

## 3. Exact ELF property

Every protected executable has one aligned `PT_NOTE` named `TETRA\0`, padded
by two zero bytes. Its little-endian header has `namesz=6`, `descsz=64` and
`type=0x54545201`.

| Offset | Bytes | Field |
| ---: | ---: | --- |
| 0 | 4 | ABI, exactly 1 |
| 4 | 4 | descriptor bytes, exactly 64 |
| 8 | 8 | flags, exactly 7 |
| 16 | 32 | semantic projection digest |
| 48 | 4 | closed image role |
| 52 | 4 | required kernel ABI, exactly 1 |
| 56 | 8 | zero |

Flags are `NO_EXTERNAL_TRACE=1`, `INHERIT_LOCKED=2` and `EXEC_STICKY=4`.
Roles are Kernel root 1, Actor Broker 2, Surface Host 3, evidence controller 4,
control-seal candidate 5 and capture worker 6. The exact note is 84 bytes and
participates in the signed object and executable-closure digests.

## 4. State, commit and memory ordering

The patch adds this exact state to `signal_struct`:

```text
tetra_trace_isolated:u8
required_zero_padding:u8[7]
tetra_trace_exec_generation:atomic64_t
```

It reserves:

- `MMF_TETRA_TRACE_ISOLATED`, `mm->flags` bit 32;
- `MMF_TETRA_TRACE_REVOKED`, `mm->flags` bit 33; and
- `FMODE_TETRA_TRACE_SELF_MEM`, `fmode_t` bit 30.

The pinned source must prove all three bits free with build assertions. Any
upstream occupation is a source mismatch, never a request to choose another
bit dynamically.

The ELF loader stages the property before the point of no return.
`begin_new_exec` revalidates every fallible precondition. Inside `exec_mmap`,
after acquiring the write side of `exec_update_lock` and before swapping
`task->mm`, the commit:

1. sets bit 32 on the new mm and bit 33 on the old mm;
2. clamps new-mm dumpability to zero;
3. release-publishes flag and generation one on initial protected exec; or
4. release-publishes a checked, nonwrapping generation increment on re-exec.

Status readers hold the read side of `exec_update_lock` and consume one
coherent snapshot. Enforcement paths acquire-load the flag before generation
or mm state. `set_dumpable` centrally clamps an isolated mm to zero.

`copy_process` copies task-group state before child wakeup. `dup_mm/copy_mm`
inherits isolation and clears revocation only for the new current mm.
`de_thread` cannot substitute the owner. Every selected clone includes
`CLONE_UNTRACED=0x00800000`.

## 5. Closed enforcement surface

The versioned patch has a generated hook/callsite manifest. A missing, extra,
moved or unclassified source callsite is a build failure. Checks precede
same-thread-group, same-mm, UID, user-namespace and capability fast paths.

The closure covers ptrace attach/seize/traceme/request/access, `mm_access`,
process-vm, process-madvise, proc mem and every proc ptrace-mode view,
pidfd-getfd, kcmp, perf/uprobe, dumpability and coredump selection/output.

External forbidden access returns `EPERM` and never kills the target. If an
isolated caller attempts outgoing trace or a dumpability increase, the kernel
returns `EPERM` and `force_sig(SIGKILL)` terminates only the current thread
group. There is no counter, threshold, allowlist or attacker-controlled target
termination policy.

An isolated target may self-open exact O_RDONLY `/proc/self/mem`. `mem_open`
sets internal bit 30 only for that successful self-open. `mem_rw` rejects a
revoked mm before the first and every later page chunk, rejects every write,
and permits isolated reads only through a description bearing bit 30. The bit
cannot be supplied through UAPI. Reopen-by-path and old-mm reuse reject.

## 6. Production configuration

The exact config is generated from pinned `x86_64_defconfig` by the pinned
`merge_config.sh`, `olddefconfig`, and exact byte comparison. The normative
config projection below is the complete policy. Classic seccomp BPF does not
require the `bpf()` syscall.

The build receipt binds source archive, complete config, patch, ABI header,
hook manifest and kernel image. A stock-kernel developer run is
nonpromotable. Modules, livepatch, kexec, debugfs, tracing, user namespaces,
core dumps and alternate ABIs are absent from the production image.

## 7. Hello and receipt ABI

`TetraTraceHelloV1` is exactly 64 bytes:

| Offset | Bytes | Field |
| ---: | ---: | --- |
| 0 | 16 | ASCII `TETRATRACEHELLO1` |
| 16 | 4 | bytes, 64 |
| 20 | 4 | ABI, 1 |
| 24 | 4 | image role |
| 28 | 4 | flags |
| 32 | 32 | authenticated launch attempt |

Raw entry sends it once on the bootstrap channel and blocks. No sensitive
capability is present at exec.

`TetraTraceIsolationReceiptV1` is exactly 512 little-endian bytes:

| Offset | Bytes | Field |
| ---: | ---: | --- |
| 0 | 16 | hex `5445545241545241434549534f563100` |
| 16 | 4 | bytes, 512 |
| 20 | 4 | ABI, 1 |
| 24 | 4 | image role |
| 28 | 4 | flags, 31 |
| 32 | 32 | authenticated launch attempt |
| 64 | 32 | build-input digest |
| 96 | 32 | executable-closure digest |
| 128 | 32 | SHA-256 of the exact 84-byte ELF property |
| 160 | 32 | process-identity digest |
| 192 | 32 | two-sample kernel-transcript digest |
| 224 | 32 | boot negative-set digest |
| 256 | 32 | zero for root, else exact parent-receipt digest |
| 288 | 32 | immutable child-launch-plan digest |
| 320 | 32 | resolved seccomp-lineage digest |
| 352 | 32 | domain-separated self digest |
| 384 | 8 | starttime ticks |
| 392 | 8 | protected-exec generation |
| 400 | 4 | task count, exactly one at admission |
| 404 | 4 | `TracerPid`, exactly zero |
| 408 | 4 | dumpable, exactly zero |
| 412 | 4 | kernel state, exactly one |
| 416 | 96 | zero |

The binary receipt is hash authority. A JSON rendering is diagnostic only.
JCS transcripts encode every u32/u64 as a fixed-width lowercase hex string.

## 8. External sampling and capability release

The external pidfd owner performs exactly two samples. Each sample has one
`CLOCK_MONOTONIC` begin/read/end window. It waits to an absolute target and
requires:

```text
BEGIN2 - END1 >= 100000000 ns
END2 - BEGIN1 <= 1000000000 ns
```

Retry is forbidden. Both samples must agree on TGID, starttime, executable,
state, generation, dumpability, tracer, task count and seccomp state. The
status parser requires unique `TraceIsolation`, `TraceExecGeneration`,
`TraceDumpable`, `Tgid`, `Threads`, `TracerPid`, `CoreDumping`, `Seccomp` and
`Seccomp_filters` rows.

Only after independent receipt verification may the parent transfer proc,
activation, result, Wayland, AT-SPI, DRM, font/locale and any other capability
FD. Transfer is bound to attempt and exec generation. Candidate, worker and
Host therefore execute with only immutable image closure and bootstrap channel.

## 9. Ownership and lifecycle

The immutable build owns property emission. Trust/bootstrap owns image
authentication. The pinned kernel alone owns transition and enforcement. The
Execution Kernel pidfd owner owns external attestation and child linkage. No
runtime library, Actor, Host, candidate or worker can emulate or clear state.

```text
UNPROTECTED
-> ROOT_EXEC_CHECK
-> TRACE_ISOLATED
-> INHERITED
-> REEXEC_VALIDATED
-> DRAINING
-> REAPED
```

A failure before commit returns `EPERM`, closes staged resources and emits no
receipt. A failure after commit never falls back to an unprotected image.

## 10. Resource bounds

- one 84-byte property per executable image;
- one task-group flag and nonwrapping u64 generation;
- two mm flag bits and one internal fmode bit;
- one 64-byte hello and one 512-byte receipt per image generation;
- exactly two samples, minimum 100 ms gap, maximum one-second campaign;
- no tracing queue, daemon, allowlist, mutable threshold or BPF map.

## 11. Task split and evidence

`V1-041T` owns the patch, ABI header, config, hook manifest, standalone role
fixtures, receipt/hash schemas and static verifier. It builds twice in clean,
network-denied roots and requires byte equality. It does not own compiler
object emission.

`V1-041S` consumes `V1-041P`, `V1-041T` and `V1-032R`, and integrates the
exact trace note into compiler/linker/runtime objects.

`V1-041V` boots the exact `V1-041T` image, runs positive and negative corpora,
and emits raw receipts, JCS transcripts, negative sets and boot/config/image
identities. Its independent verifier ignores producer verdict fields.

`V1-041V` may run in parallel with `V1-041S`. Static-contract consumers may
proceed before boot proof but cannot claim runtime isolation. `V1-084H` consumes
both product integration and `V1-041V` for final hardware evidence.

## 12. Negative tests

The corpus rejects:

- active attach, seize, traceme or exec tracing;
- a sibling, multi-thread or `CLONE_VM` separate-process mm sharer at exec;
- missing, duplicate, malformed or unequal main/interpreter property;
- unmarked re-exec, generation wrap or task/mm state substitution;
- flag visibility with old mm, child wakeup before publication and lost state;
- same-mm/group, UID, userns, capability or LSM bypass;
- process-vm, process-madvise, proc, pidfd-getfd, kcmp or perf bypass;
- external denial killing target or self-denial not killing only its group;
- O_RDWR self mem, delegated write, old-mm or reopened-path use;
- BPF, kprobe, uprobe, ftrace, coredump or kernel-config substitution;
- writable, set-ID, file-cap or mutable executable input;
- forged status, one sample, timing retry, stale receipt or child-plan mismatch;
- pre-receipt transfer of any sensitive FD; and
- missing, extra, moved or reclassified hook/callsite inventory row.

## 13. Provenance and compatibility

The source archive is Linux 6.18.38, SHA-256
`ac26e508abd56e9f8b89872b6e10c49fc823bcc70d8068a5d8504c1a7c4ff045`.
The following pinned-source file digests were independently replayed:

- `fs/exec.c`:
  `08569e409280653fe47c1bc44835297cfd9621094bde7cd487f10239b46eff1d`;
- `fs/binfmt_elf.c`:
  `94de8efdef946d505dec15a2b9cf6e41dcdde21791dceeeca7d8f2e8fdf60d45`;
- `kernel/ptrace.c`:
  `fb526a024bcc0d5b20e2dd42bc8424b6525ec50c3bbfeaf48976ffd0bff71f15`;
- `kernel/fork.c`:
  `37ebc3eb4cacdbb793da99adba7e17778fa15d7af5cef972fd703349f9bf8cd0`;
- `fs/proc/base.c`:
  `1d4df0fff4e3994bc2c4ad86df54157755b3ece2ea4259ebc2cef01d27c9ac88`;
- `kernel/kcmp.c`:
  `c2457942d431853bc14b4a30e2145221f43ae2d2a5986015aca9dee6b0fb3734`;
- `kernel/sys.c`:
  `0b656f8809d781b7e684a1a4c4144d925684c69e9f6050c41c6374c5206d2c8d`;
- `fs/coredump.c`:
  `16d99dd3a40a22fe93d303cbb7386f7b2dfe91ad7f798dc69a97dd848a1a16df`.

Compatibility is exact: pinned source, patch, config, property and receipt
ABI. Any change creates a versioned successor and invalidates every consumer,
boot receipt and release report. Schema translation and report restamping
reject. The autonomous decision record is
`.workflow/tetra-v1-roadmap-ultra-rearchitecture/decisions/`
`P113-linux-trace-isolation-v1.md`. Independent reviewers are AI agent IDs,
not human signatures.

## 14. Normative projections

Extraction is the exact bytes inside each `text` fence, excluding markers and
fence lines, with one final LF and no CR, BOM or indentation.

<!-- BEGIN LINUX_TRACE_ISOLATION_V1 -->
```text
schema=tetra.security.linux-trace-isolation.v1
schema_version=1
target=linux-x64
kernel_source=linux-6.18.38
kernel_source_sha256=ac26e508abd56e9f8b89872b6e10c49fc823bcc70d8068a5d8504c1a7c4ff045
elf_note_name_hex=5445545241000000
elf_note_type=0x54545201
elf_note_descriptor_bytes=64
elf_note_flags=7
state=TETRA_TRACE_ISOLATED
state_layout=U8_FLAG_ZERO_PAD7_ATOMIC64_GENERATION
mm_state=MMF_TETRA_TRACE_ISOLATED_BIT32
mm_revocation=MMF_TETRA_TRACE_REVOKED_BIT33
proc_mem_capability=FMODE_TETRA_TRACE_SELF_MEM_BIT30
exec_precondition=EVERY_EXEC_SINGLE_THREAD_EXCLUSIVE_MM_NO_PTRACE_NO_LSM_UNSAFE
commit=EXEC_MMAP_WRITE_LOCK_BEFORE_TASK_MM_SWAP
publication=INITIAL_FLAG_RELEASE_LATER_GENERATION_RELEASE
inherit=FORK_CLONE_DE_THREAD_EXEC_IRREVOCABLE
clone_flag=CLONE_UNTRACED
main_interp=INDEPENDENTLY_PARSED_EXACT_DESCRIPTOR_EQUAL
dumpable=PINNED_ZERO_CENTRAL_CLAMP
ptrace=DENY_TARGET_AND_TRACER_BEFORE_FAST_PATH
process_vm=DENY_CROSS_TASK
proc_mem=TARGET_SELF_OPENED_RDONLY_FMODE_CAPABILITY_ONLY
proc_mem_old_mm=REVOKED_DENY
pidfd_getfd=DENY_PROTECTED_TARGET
kcmp=DENY_PROTECTED_TARGET
perf_uprobe=DENY_CROSS_TASK
core_dump=DENY
capability_override=DENY
userns_override=DENY
self_procfs=READ_ONLY_ALLOWED
delegated_procfs=PREOPENED_RDONLY_ONLY
root_image=STATIC_PIE_EXECUTE_ONLY_IMMUTABLE
dynamic_image=INHERITED_STATE_PLUS_EXACT_MAIN_INTERP_MARKERS
status=EXEC_UPDATE_LOCKED_STATUS_ROWS
receipt_bytes=512
receipt_self_zero=352..383
receipt_hash_profile=TRACE_ISOLATION_RECEIPT_HASHES_V1
receipt_sampling=MONOTONIC_100MS_MIN_ONE_SECOND_DEADLINE_NO_RETRY
capability_release=AFTER_EXTERNAL_TWO_SAMPLE_RECEIPT_ONLY
fallback=FORBIDDEN
canonicalization=EXACT_UTF8_LF_FINAL_LF_NO_CR
```
<!-- END LINUX_TRACE_ISOLATION_V1 -->

Projection bytes: `1,677`.

Projection SHA-256:
`298fa5b02eb3db265080db937cdc70e49cd322eacd1be396521c715375fa5f7f`.

<!-- BEGIN TRACE_ISOLATION_HOOKS_V1 -->
```text
schema=tetra.security.trace-isolation-hooks.v1
kernel_source=linux-6.18.38
mm_isolated_flag=MMF_TETRA_TRACE_ISOLATED_BIT32
mm_revoked_flag=MMF_TETRA_TRACE_REVOKED_BIT33
proc_mem_fmode=FMODE_TETRA_TRACE_SELF_MEM_BIT30
signal_layout=u8_flag,u8_zero_pad7,atomic64_exec_generation
initial_commit=FLAG_GENERATION_MM_DUMPABLE_UNDER_EXEC_UPDATE_BEFORE_MM_SWAP
later_commit=GENERATION_RELEASE_UNDER_EXEC_UPDATE_BEFORE_MM_SWAP
status_read=EXEC_UPDATE_READ_SINGLE_SNAPSHOT
status_rows=TraceIsolation,TraceExecGeneration,TraceDumpable
clone=CLONE_UNTRACED_REQUIRED_FOR_EVERY_SELECTED_CLONE
external_denial=EPERM_NO_TARGET_TERMINATION
isolated_outgoing_trace_or_dumpable=EPERM_FORCE_SIGKILL_CURRENT_GROUP_ONLY
proc_mem_exception=TARGET_SELF_OPENED_RDONLY_DESCRIPTION_ONLY
proc_mem_old_mm=MMF_TETRA_TRACE_REVOKED_ALWAYS_DENY
proc_mem_write=ALWAYS_DENY_PROTECTED_MM
H01=include/linux/binfmts.h:linux_binprm:zeroed_property_staging
H02=fs/binfmt_elf.c:load_elf_binary:parse_equal_main_and_interpreter_before_PONR
H03=fs/exec.c:begin_new_exec:pre_PONR_revalidate_single_exclusive_safe_exec
H04=fs/exec.c:exec_mmap:commit_after_exec_update_lock_before_task_mm_swap
H05=fs/exec.c:set_dumpable:central_isolated_mm_zero_clamp
H06=fs/proc/array.c:proc_pid_status:locked_trace_status_rows
H07=kernel/fork.c:copy_signal:task_group_inheritance
H08=kernel/fork.c:dup_mm_or_copy_mm:mm_isolated_inherit_revoked_clear
H09=kernel/fork.c:copy_process:pre_wakeup_state_and_clone_ptrace_denial
H10=kernel/ptrace.c:ptrace_attach:before_authorization
H11=kernel/ptrace.c:ptrace_traceme:before_tasklist_linkage
H12=kernel/ptrace.c:__ptrace_may_access:before_same_thread_group
H13=kernel/ptrace.c:ptrace_request:before_arch_dispatch
H14=kernel/ptrace.c:compat_ptrace_request:before_compat_dispatch
H15=kernel/ptrace.c:ptrace_access_vm:before_remote_mm_access
H16=kernel/fork.c:may_access_mm:before_mm_equals_current
H17=fs/proc/base.c:mem_open:self_rdonly_capability_creation
H18=fs/proc/base.c:mem_rw:revocation_capability_and_write_checks
H19=mm/process_vm_access.c:process_vm_rw_core:before_access_mode
H20=mm/madvise.c:process_madvise:before_remote_mm_operation
H21=kernel/pid.c:__pidfd_fget:before_descriptor_lookup
H22=kernel/kcmp.c:SYSCALL_DEFINE5_kcmp:before_comparison_dispatch
H23=kernel/events/core.c:SYSCALL_DEFINE5_perf_event_open:before_fast_path
H24=kernel/sys.c:SYSCALL_DEFINE5_prctl_PR_SET_DUMPABLE:before_increase
H25=fs/coredump.c:vfs_coredump_and_coredump_skip:before_selection_or_output
H26=generated_complete_ptrace_may_access_caller_inventory:build_closed
missing_extra_moved_unclassified_hook=BUILD_FAILURE
```
<!-- END TRACE_ISOLATION_HOOKS_V1 -->

Projection bytes: `2,595`.

Projection SHA-256:
`179f19099dd4623c34eb34d39d1dbff96df27114064ca3c7794ab1d64b04d7f1`.

<!-- BEGIN TRACE_ISOLATION_CONFIG_POLICY_V1 -->
```text
schema=tetra.security.trace-isolation-config-policy.v1
kernel_source=linux-6.18.38
base_config=arch/x86/configs/x86_64_defconfig
base_config_sha256=f157c1c162578abba4d6e9490aef0588e26aaa2331f47023fda03c42e7c66f02
merge_tool=scripts/kconfig/merge_config.sh
merge_tool_sha256=fecdeb0747c88f818f0d5d39333b948cdf83d9aca11c422253da17f5cc36e6f1
fragment=runtime/kernel/linux_x64/configs/linux-6.18.38-tetra-v1.fragment
full_config=runtime/kernel/linux_x64/configs/linux-6.18.38-tetra-v1.config
generation=DEFCONFIG_MERGE_M_R_OLDDEFCONFIG_CMP_EXACT
CONFIG_PROC_FS=y
CONFIG_CGROUPS=y
CONFIG_CPUSETS=y
CONFIG_CGROUP_PIDS=y
CONFIG_SECURITY_TETRA_TRACE_ISOLATION=y
CONFIG_X86_USER_SHADOW_STACK=y
CONFIG_SECCOMP=y
CONFIG_SECCOMP_FILTER=y
CONFIG_SECURITY_YAMA=y
CONFIG_STRICT_KERNEL_RWX=y
CONFIG_RANDOMIZE_BASE=y
CONFIG_PROC_MEM_NO_FORCE=y
CONFIG_BPF_SYSCALL=n
CONFIG_BPF_JIT=n
CONFIG_BPF_EVENTS=n
CONFIG_PERF_EVENTS=n
CONFIG_KPROBES=n
CONFIG_KPROBE_EVENTS=n
CONFIG_UPROBES=n
CONFIG_UPROBE_EVENTS=n
CONFIG_FUNCTION_TRACER=n
CONFIG_FTRACE=n
CONFIG_TRACING=n
CONFIG_KGDB=n
CONFIG_DEBUG_FS=n
CONFIG_PROC_KCORE=n
CONFIG_PROC_VMCORE=n
CONFIG_PROC_PAGE_MONITOR=n
CONFIG_COREDUMP=n
CONFIG_CRASH_DUMP=n
CONFIG_MODULES=n
CONFIG_LIVEPATCH=n
CONFIG_KEXEC=n
CONFIG_KEXEC_FILE=n
CONFIG_CHECKPOINT_RESTORE=n
CONFIG_USERFAULTFD=n
CONFIG_DEVMEM=n
CONFIG_USER_NS=n
CONFIG_IA32_EMULATION=n
CONFIG_X86_X32_ABI=n
CONFIG_BINFMT_MISC=n
CONFIG_IKCONFIG=n
```
<!-- END TRACE_ISOLATION_CONFIG_POLICY_V1 -->

Projection bytes: `1,419`.

Projection SHA-256:
`5093142fe2366cd702df6995f47024637dc2c0b505d1a0e7c0425ae0d7bb5b7b`.

<!-- BEGIN TRACE_ISOLATION_RECEIPT_HASHES_V1 -->
```text
schema=tetra.security.trace-isolation-receipt-hashes.v1
byte_order=LITTLE_ENDIAN
receipt_magic_hex=5445545241545241434549534f563100
attempt_binding=RAW32_AUTHENTICATED_LAUNCH_ATTEMPT
build_inputs_domain=tetra.trace-isolation.build-inputs.v1_NUL
build_inputs_order=LINUX_SOURCE_CONFIG_PATCH_HOOK_MANIFEST_BUNDLE_RAW32
executable_closure=SHA256_RFC8785_TRACE_EXECUTABLE_CLOSURE_V1
elf_property=SHA256_EXACT84_NOTE_BYTES
process_identity_domain=tetra.trace-isolation.process-identity.v1_NUL
process_identity_order=BOOT_ID16_PIDNS_MAJOR32_PIDNS_MINOR32_PIDNS_INO64_TGID32_ZERO32
process_identity_tail=STARTTIME_TICKS64_EXEC_GENERATION64
kernel_transcript=SHA256_RFC8785_TRACE_KERNEL_TRANSCRIPT_V1
negative_set=SHA256_RFC8785_TRACE_NEGATIVE_SET_V1
parent_receipt=ZERO32_ROOT_ELSE_SHA256_EXACT512_PARENT
child_plan=SHA256_RFC8785_TRACE_CHILD_PLAN_V1
seccomp_state=SHA256_EXACT_RESOLVED_FILTER_LINEAGE_V2_BYTES
self_domain=tetra.trace-isolation.receipt.v1_NUL
self_preimage=EXACT512_WITH_BYTES352_TO383_ZERO
sample_clock=CLOCK_MONOTONIC
sample_windows=BEGIN1_READ_END1_ABSOLUTE_WAIT_BEGIN2_READ_END2
sample_min_gap=BEGIN2_MINUS_END1_AT_LEAST_100000000NS
sample_deadline=END2_MINUS_BEGIN1_AT_MOST_1000000000NS
sample_retry=FORBIDDEN
sample_equality=TGID_STARTTIME_EXE_STATE_GENERATION_DUMPABLE_TRACER_TASK_COUNT_SECCOMP
sample_required=STATE1_GENERATION_NONZERO_DUMPABLE0_TRACER0_TASK_COUNT1
reserved_zero=416..511
canonicalization=EXACT_UTF8_LF_FINAL_LF_NO_CR
```
<!-- END TRACE_ISOLATION_RECEIPT_HASHES_V1 -->

Projection bytes: `1,453`.

Projection SHA-256:
`95dbe378a59cccd9184c6bd9dcd6c3683e3160fb4441b169786e59aa057cbd69`.

<!-- BEGIN TRACE_ISOLATION_BUNDLE_V1 -->
```text
schema=tetra.security.trace-isolation-bundle.v1
semantic_sha256=298fa5b02eb3db265080db937cdc70e49cd322eacd1be396521c715375fa5f7f
hooks_sha256=179f19099dd4623c34eb34d39d1dbff96df27114064ca3c7794ab1d64b04d7f1
config_policy_sha256=5093142fe2366cd702df6995f47024637dc2c0b505d1a0e7c0425ae0d7bb5b7b
receipt_hashes_sha256=95dbe378a59cccd9184c6bd9dcd6c3683e3160fb4441b169786e59aa057cbd69
linux_source_sha256=ac26e508abd56e9f8b89872b6e10c49fc823bcc70d8068a5d8504c1a7c4ff045
kernel_abi=1
mm_isolated_bit=32
mm_revoked_bit=33
proc_mem_fmode_bit=30
receipt_abi=1
receipt_bytes=512
receipt_build_input_field=64..95
capability_release=AFTER_EXTERNAL_TWO_SAMPLE_RECEIPT_ONLY
fallback=FORBIDDEN
```
<!-- END TRACE_ISOLATION_BUNDLE_V1 -->

Projection bytes: `679`.

Projection SHA-256:
`ca94b0b1bca2eafaaf9a1a468779a0f85a36bfcbe4bf3c343f094435bf679c7c`.

## 15. Review evidence and change control

Primary source replay: `/root/p123_trace_bundle_verifier`.

Cross reviewers: `/root/p118_allocator_trace_cross_rebuttal` and the final
non-author trace reviewer recorded by the workflow. These are internal agent
IDs, not human approvals or signatures.

Any property, state, bit, commit point, hook, config, receipt, hash preimage,
sampling rule, producer/verifier closure or capability-release change requires
a versioned successor. It invalidates `V1-041S`, `V1-041V`, broker, Surface,
Actor, control-seal, security-authority and release-evidence descendants.
