# Seccomp Policy Compiler V2 R2 Cap Successor V1

Status: `ACTIVE_NORMATIVE_SUCCESSOR`.

Decision ID: `ADR-SECCOMP-COMPILER-V2-R2-CAP-SUCCESSOR-V1`.

Owner: `V1-100` authority repair for `V1-041P`.

## 1. Exact scope

This decision succeeds
`docs/architecture/seccomp_policy_compiler_v2_w2_cap_successor_v1.md` and is
the only active successor for the R2 instruction cap in
`docs/architecture/seccomp_policy_compiler_v2.md`. It changes one value in
sections 15 and 23 of the base decision:

```text
R2 instruction cap: 1536 -> 2048
```

The active cap vector is therefore:

```text
B0=3072 C1=2048 W2=2048 R2=2048 H0=4096 H1=4096 H2=4096 H3=4096
```

Every other V2 requirement remains exact and unchanged, including the active
W2 successor, 32-object inventory, policy-template v3, resolved-policy v3,
object ABI 2, four-instruction semantic nodes, object-byte cap, relocation
gate, stacked-path cap, selected leaves, exact C5/C6/C7 topology, independent
oracle, mutation campaign and forbidden fallback boundary. This successor is
not a compatibility mode and does not admit a receipt produced under the old
R2 cap.

## 2. Reproduced contradiction

The V42 implementation RED fixture materializes all frozen C5 control sources:
the eight exact message rows and the 9 adoption, 7 receipt, 33 proc-open, 16
close-proof, 3 self-stop and 5 post-continue rows. Every row has a unique
source callsite and exact post-RIP. Even with only one source-backed argument
field and five zero arguments per row, the required C5_R2 topology emits 1,562
instructions, which exceeds the V42 R2 cap of 1,536.

The old cap cannot be met by deleting a row, substituting a different syscall,
sharing a callsite, making an argument optional, widening an IP predicate,
changing the four-instruction node ABI or moving a comparison into runtime
code. Each workaround violates an independent V2 requirement. The conflict is
therefore in authority, not a license to weaken the implementation. The
observed 1,562-instruction reduced fixture is below the active 2,048 cap and
does not claim a final production-object instruction count.

## 3. Invalidation

This cap is part of the object header and the independent oracle. Activation
invalidates `V1-041P#implementation` and its complete transitive descendant
closure. All 32 objects, receipts and later kernel/release evidence must be
rebuilt from this successor. Predecessor bootstrap trust and completed
implementations outside that closure remain reusable.

## 4. Normative projection

<!-- BEGIN SECCOMP_POLICY_COMPILER_V2_R2_CAP_SUCCESSOR_V1 -->
```text
schema=tetra.security.seccomp-policy-compiler.v2-r2-cap-successor.v1
decision=ADR-SECCOMP-COMPILER-V2-R2-CAP-SUCCESSOR-V1
status=ACTIVE_NORMATIVE_SUCCESSOR
owner=V1-100
supersedes_exact=ADR-SECCOMP-COMPILER-V2:R2_1536
preserves=ADR-SECCOMP-COMPILER-V2-W2-CAP-SUCCESSOR-V1,ADR-SECCOMP-COMPILER-V2:ALL_OTHER_REQUIREMENTS
instruction_caps=B0_3072,C1_2048,W2_2048,R2_2048,H0_H1_H2_H3_4096
object_byte_cap=65536
total_path_cap=32768
compatibility_fallback=FORBIDDEN
invalidation_source=V1-041P#implementation
```
<!-- END SECCOMP_POLICY_COMPILER_V2_R2_CAP_SUCCESSOR_V1 -->
