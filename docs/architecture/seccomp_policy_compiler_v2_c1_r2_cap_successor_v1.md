# Seccomp Policy Compiler V2 C1/R2 Cap Successor V1

Status: `ACTIVE_NORMATIVE_SUCCESSOR`.

Decision ID: `ADR-SECCOMP-COMPILER-V2-C1-R2-CAP-SUCCESSOR-V1`.

Owner: `V1-100` authority repair for `V1-042S`.

## 1. Exact scope

This decision succeeds
`docs/architecture/seccomp_policy_compiler_v2_callsite_cap_successor_v1.md`
and the active W2 and R2 cap successors. It changes two instruction limits in
sections 15 and 23 of `docs/architecture/seccomp_policy_compiler_v2.md`:

```text
C1 instruction cap: 2048 -> 3072
R2 instruction cap: 2048 -> 3072
```

The active cap vector is:

```text
B0=3072 C1=3072 W2=2048 R2=3072 H0=4096 H1=4096 H2=4096 H3=4096
```

Every other V2 requirement remains exact and unchanged. This includes the
exact 272-callsite cap and inventory, 32-object inventory, four-instruction
semantic-node ABI, 65,536-byte object cap, 32,768-instruction stacked-path
cap, exact post-RIP and six-argument predicates, stage-subset rules,
independent oracle, mutation campaign and forbidden fallback boundary.

## 2. Reproduced contradiction

The complete C7_R2 inventory contains 124 selected physical callsites and all
source-backed argument words required by the active terminal and named
operation contracts. Distinct relocation identities alone require 653
semantic comparison nodes:

- two exact post-RIP words for each selected physical callsite; and
- every distinct 32-bit or 64-bit source word referenced by the selected C7
  tuples.

The historical 2,048-instruction cap can encode at most 511 four-instruction
semantic nodes plus the two fixed terminal instructions. The dynamic lower
bound alone therefore requires at least 2,614 instructions. Literal argument,
syscall-number, architecture and x32 checks can only increase the count.

Deterministic exact-row factoring of the complete active template emits 3,010
instructions for C7_C1 before this repair. C7_R2 has the same selected
authority and cannot be a larger-stage subset under the 2,048 cap. The
existing 3,072 B0 cap is the smallest active stage-cap value that admits the
factored 3,010-instruction program while retaining the frozen four-instruction
node ABI.

The old caps cannot be met by deleting a row, omitting a source word, reusing a
post-RIP, grouping a named C7 operation, widening an argument or IP predicate,
changing the node ABI, or moving a comparison into runtime code. Each
workaround violates an independent active requirement. The conflict is in
authority.

## 3. Negative boundary

The compiler, independent oracle, finalizer and validator reject:

- a C1 or R2 object with more than 3,072 instructions;
- a receipt that declares or implies a different active cap vector;
- an object produced under the historical C1 or R2 cap;
- deletion, grouping, widening or runtime substitution of a required
  comparison to fit the historical cap; and
- cap negotiation, compatibility fallback, restamping or promotion before
  exact final-ELF resolution and independent replay.

The historical cap successors remain immutable replay inputs. They do not
validate an active V1-042S artifact.

## 4. Invalidation

Activation invalidates `V1-042S#implementation` and its exact transitive
evidence, release, package and publication descendants. Completed
predecessors and product bytes outside that closure remain reusable. The next
canonical phase remains `V1-042S#implementation`.

## 5. Normative projection

<!-- BEGIN SECCOMP_POLICY_COMPILER_V2_C1_R2_CAP_SUCCESSOR_V1 -->
```text
schema=tetra.security.seccomp-policy-compiler.v2-c1-r2-cap-successor.v1
decision=ADR-SECCOMP-COMPILER-V2-C1-R2-CAP-SUCCESSOR-V1
status=ACTIVE_NORMATIVE_SUCCESSOR
owner=V1-100
supersedes_exact=ADR-SECCOMP-COMPILER-V2:C1_2048,ADR-SECCOMP-COMPILER-V2-R2-CAP-SUCCESSOR-V1:R2_2048
preserves=ADR-SECCOMP-COMPILER-V2-W2-CAP-SUCCESSOR-V1,ADR-SECCOMP-COMPILER-V2-CALLSITE-CAP-SUCCESSOR-V1,CONTROL_SEAL_SECCOMP_TERMINAL_MANIFEST_SUCCESSOR_V1,ADR-SECCOMP-COMPILER-V2:ALL_OTHER_REQUIREMENTS
instruction_caps=B0_3072,C1_3072,W2_2048,R2_3072,H0_H1_H2_H3_4096
callsite_cap=272
c7_dynamic_node_lower_bound=653
historical_c1_r2_node_capacity=511
c7_factored_instruction_count=3010
object_byte_cap=65536
total_path_cap=32768
compatibility_fallback=FORBIDDEN
invalidation_source=V1-042S#implementation
```
<!-- END SECCOMP_POLICY_COMPILER_V2_C1_R2_CAP_SUCCESSOR_V1 -->
