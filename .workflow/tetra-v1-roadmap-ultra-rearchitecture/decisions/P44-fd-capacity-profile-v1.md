# P44 — Enforceable file-descriptor capacity profiles

Status: `DECIDED`

## Decision ID

`P44-PER-PROCESS-NOFILE-AND-TASK-UPPER-BOUND-V1`

## Problem

The current task-I/O profile exposes one `file_descriptors` value per task.
P39 instead requires an enforceable `RLIMIT_NOFILE` per process and computes a
task upper bound as `pids * per_process_nofile`. Treating the current aggregate
value as either field silently changes admission by up to a factor of 512.

## Current observed state

- standard profile: `pids=256`, `file_descriptors=4096`;
- campaign profile: `pids=512`, `file_descriptors=8192`;
- external-publication profile: `pids=256`, `file_descriptors=4096`;
- P39 D04 requires per-process enforcement and aggregate admission;
- review host `fs.file-max` was `2097152`, with `13017` allocated at capture.

## Hard constraints

1. Every child receives an exact enforceable `RLIMIT_NOFILE`.
2. Admission reserves the checked worst-case task total.
3. The global file table remains a live round input, not a static guarantee.
4. A fifth task and every arithmetic overflow reject before dispatch.
5. A lower-capacity host selects fewer tasks or fails without weakening limits.

## Affected modules and contracts

- roadmap resource profiles and task-I/O schema;
- `SchedulerPolicyV1`, `CapacitySnapshotV1` and `CapacityLeaseV1`;
- workflow bootstrap and product-task admission;
- validator resource-profile and mutation fixtures.

## Alternatives and weighted decision matrix

Weights are correctness 30, security 20, machine verification 20, bounded
resources 10, maintainability 10, performance 5 and implementation cost 5.

| Alternative | C | S | V | B | M | P | Cost | Total |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Keep one aggregate descriptor field | 2 | 2 | 2 | 3 | 4 | 5 | 5 | 255 |
| Treat old values as per-process limits | 4 | 4 | 5 | 2 | 4 | 2 | 4 | 390 |
| Freeze per-process and derived totals | 5 | 5 | 5 | 5 | 4 | 4 | 3 | 475 |

## Selected design

Replace `file_descriptors` with `per_process_nofile`. Derive the task's
admission upper bound with checked unsigned arithmetic:

```text
fd_upper_bound = pids * per_process_nofile
```

Exact profiles are:

| Profile | pids | per-process nofile | task upper bound |
| --- | ---: | ---: | ---: |
| standard | 256 | 512 | 131072 |
| campaign | 512 | 1024 | 524288 |
| external-publication | 256 | 512 | 131072 |

The scheduler subtracts current allocated global file-table slots and all
committed round reservations before packing. The review host can admit four
standard tasks or three campaign tasks at the captured state; four campaign
tasks correctly do not fit. These are calibration observations, not a host pin.

## Exact invariants

1. Profiles contain `per_process_nofile` and not `file_descriptors`.
2. Each value is a positive bounded integer.
3. Every candidate process receives the exact profile limit.
4. The pids cgroup cap is the exact profile `pids` value.
5. Multiplication is checked before reservation or process creation.
6. Sum of selected upper bounds is checked before addition.
7. Reserved descriptors for broker and proxy are inside the process limit.
8. Current controller descriptors are included in allocated global slots.
9. A round never assumes that observed free slots are enforcement.
10. Dispatch starts only after every selected reservation is committed.

## Ownership and lifecycle

Static profiles own per-process limits. The scheduler owns derived task and
round totals. The operating system owns `RLIMIT_NOFILE`, pids cgroup and global
file table. A round lease owns reservations until every process and inherited
descriptor closes; no later round may reuse them earlier.

## ABI and data layout

`per_process_nofile` is a bounded JSON integer because its maximum is below
`2^53`. Derived runtime totals use the P41 semantic unsigned-64 string ABI in
receipts. Binary lease preimages encode parsed totals as `u64be`.

## Failure behavior

Failure occurs before dispatch and emits no task output. Closed codes are:

- `FD_PROFILE_FIELD_AMBIGUOUS`
- `FD_PER_PROCESS_LIMIT_INVALID`
- `FD_UPPER_BOUND_OVERFLOW`
- `FD_ROUND_SUM_OVERFLOW`
- `FD_GLOBAL_CAPACITY_INSUFFICIENT`
- `FD_RESERVATION_RACE`
- `FD_UPPER_BOUND_EXCEEDED`
- `OLD_ROUND_DESCRIPTOR_STILL_OPEN`

## Concurrency and memory ordering

The scheduler captures one round snapshot, sorts READY tasks, performs checked
component-wise packing and commits all limits before release-dispatch. Cleanup
acquire-checks process death and descriptor closure before releasing capacity.

## Resource limits

The exact table above is normative. Maximum concurrent tasks remains four.
No task may raise its limit dynamically. A successor decision and new plan
generation are required to change any profile value.

## Migration path

1. Replace profile fields in renderer, graph task-I/O and validator.
2. Add derived totals to capacity plan and receipt schemas.
3. Add exact-bound and bound-plus-one fixtures.
4. Re-render task-I/O and all dependent authorities.
5. Invalidate every prior scheduler or resource evidence row.

## Compatibility boundary

Old profiles with `file_descriptors` are schema-incompatible. P39 D04 remains
normative after this field and value closure. Task semantics and command bounds
are otherwise unchanged.

## Negative tests

- retain both old and new fields;
- omit the per-process limit;
- set zero, negative or noninteger limit;
- overflow one task multiplication or round addition;
- admit a task after external file-table loss;
- start a fifth task;
- exceed `RLIMIT_NOFILE` by one;
- release a reservation while a descendant or broker descriptor survives;
- call observation enforcement;
- silently lower a profile to make a task fit.

## Evidence gates

1. Static profile set equals the exact three-row table.
2. Derived values replay exactly in both proof engines.
3. Limit and limit-plus-one process probes behave deterministically.
4. Round packing never exceeds current enforceable capacity.
5. Cleanup proves zero descendants and inherited descriptors.

## Rejected alternatives

One aggregate field cannot configure per-process enforcement. Reusing the old
4096/8192 values per process makes campaign admission exceed the reviewed host
file table and confuses a former aggregate hint with a process ABI. The selected
values preserve bounded compiler workloads and deterministic host adaptation.

## Residual risks

A future tool may legitimately need more than 512 or 1024 descriptors in one
process. It fails with exact evidence and requires a profile successor; the
runner never raises the limit ad hoc. Lower-capacity hosts may serialize work.

## Decision authority

`user-delegated autonomous technical adjudication by GPT-5.6 Sol Ultra`.

## Independent reviewer agent IDs

- `/root/execution_contract_architect/wk_exe_01_schema_review`
- `/root/execution_contract_architect`

These are internal swarm reviews, not human signatures.

## Source digests

- P39: `0a259068d49fe3972b8580f6d82c42948f04644ee294c6aa3309a39fbac762fa`
- pre-migration renderer:
  `c5d1abbcbda3ccb0233acac5219afecc7f4eb743dc6e966549dfdcbc9d12fa8b`

## Change-control rule

Changing pids, per-process nofile, the multiplication rule or release condition
creates a new scheduler-profile version and invalidates every dependent lease,
attempt and performance result.
