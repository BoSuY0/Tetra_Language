# Control-seal seccomp validator ownership successor v1

Status: `ACTIVE_NORMATIVE_SUCCESSOR`.

Decision ID: `ADR-CONTROL-SEAL-SECCOMP-VALIDATOR-OWNERSHIP-SUCCESSOR-V1`.

Owner: `V1-100` authority repair for `V1-042S`.

## 1. Exact scope

This decision succeeds
`docs/architecture/seccomp_policy_compiler_v2_c1_r2_cap_successor_v1.md`.
It changes task ownership for only these existing files:

- `docs/contracts/release/seccomp-policy-template.v3.schema.json`
- `scripts/release/v1_0/verify-seccomp-program-v2.py`

`V1-041P` remains the immutable baseline producer. `V1-042S` becomes the
next exact owner. Each path is an implementation-phase `existing_modify`
file with `read_write` access, baseline producer `V1-041P`, output owner
`V1-042S`, and producer closure `V1-041P -> V1-042S`. The
`V1-042S.implementation_producer.0` command owns both output edges.

No directory or broader path transfers. The completed `V1-041P` task,
evidence, receipt, and all other output paths remain unchanged.

## 2. Reproduced contradiction

The active callsite and instruction-cap successors require all active
validators to accept exactly 272 callsites and the cap vector
`B0=3072,C1=3072,W2=2048,R2=3072,Host=4096`.

The retained validator bytes still enforce the historical authority:

- the template schema has `callsites.maxItems=256`;
- the independent oracle accepts at most 256 callsites; and
- the independent oracle expects C1 and R2 caps of 2,048.

V89 gives `V1-042S` no task-I/O row for the schema and only read access to the
oracle. Therefore the active task cannot make its compiler, schema, oracle,
finalizer, and validator agree without writing outside its exact authority.
Reopening or restamping `V1-041P` would invalidate unrelated completed work
and would not be the smallest repair.

## 3. Negative boundary

The authority rejects:

- leaving either exact path absent or read-only in `V1-042S`;
- transferring a directory, `docs/contracts/release`, or
  `scripts/release/v1_0`;
- changing the immutable `V1-041P` path rows or evidence;
- assigning either output to an evidence command;
- omitting the declared output, output edge, proof claim, evidence
  requirement, output mutation family, or local-output catalog row;
- partial transfer, compatibility fallback, cap negotiation, or restamping;
  and
- a schema, oracle, receipt, finalizer, or validator that retains the
  historical 256/2,048 bounds after the active implementation.

## 4. Invalidation

Activation invalidates `V1-042S#implementation` and its exact transitive
evidence, release, package, and publication descendants. `V1-041P` and all
completed product implementation outside that closure remain reusable. The
next canonical phase remains `V1-042S#implementation`.

## 5. Normative projection

<!-- BEGIN CONTROL_SEAL_SECCOMP_VALIDATOR_OWNERSHIP_SUCCESSOR_V1 -->
```text
schema=tetra.security.control-seal-seccomp-validator-ownership-successor.v1
decision=ADR-CONTROL-SEAL-SECCOMP-VALIDATOR-OWNERSHIP-SUCCESSOR-V1
status=ACTIVE_NORMATIVE_SUCCESSOR
owner=V1-100
baseline_producer=V1-041P
active_output_owner=V1-042S
owned_exact=docs/contracts/release/seccomp-policy-template.v3.schema.json,scripts/release/v1_0/verify-seccomp-program-v2.py
path_role=existing_modify
path_access=read_write
producer_closure=V1-041P,V1-042S
producer_command=V1-042S.implementation_producer.0
availability_phase=implementation
instruction_caps=B0_3072,C1_3072,W2_2048,R2_3072,H0_H1_H2_H3_4096
callsite_cap=272
broad_path_transfer=FORBIDDEN
compatibility_fallback=FORBIDDEN
invalidation_source=V1-042S#implementation
```
<!-- END CONTROL_SEAL_SECCOMP_VALIDATOR_OWNERSHIP_SUCCESSOR_V1 -->
