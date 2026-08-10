# Seccomp Policy Compiler V2 W2 Cap Successor V1

Status: `ACTIVE_NORMATIVE_SUCCESSOR`.

Decision ID: `ADR-SECCOMP-COMPILER-V2-W2-CAP-SUCCESSOR-V1`.

Owner: `V1-100` authority repair for `V1-041P`.

## 1. Exact scope

This decision is the only active successor to
`docs/architecture/seccomp_policy_compiler_v2.md`. It changes one value in
sections 15 and 23 of that decision:

```text
W2 instruction cap: 1024 -> 2048
```

The active cap vector is therefore:

```text
B0=3072 C1=2048 W2=2048 R2=1536 H0=4096 H1=4096 H2=4096 H3=4096
```

Every other V2 requirement remains exact and unchanged, including the 32-object
inventory, policy-template v3, resolved-policy v3, object ABI 2, four-instruction
semantic nodes, object-byte cap, relocation gate, stacked-path cap, selected
leaves, exact C5/C6/C7 topology, independent oracle, mutation campaign and
forbidden fallback boundary. This successor is not a compatibility mode and
does not admit an old-cap receipt.

## 2. Reproduced contradiction

The V41 implementation RED fixture materializes all frozen control sources,
the 8/9/10 exact message rows and the 22 unique worker `pread64` rows. Under the
required exact post-RIP and six-argument construction it emits 1,706
instructions for `C6_W2`, while V41 permits only 1,024. The reduced
lower-bound fixture still emits 1,234 instructions. Both are below the active
2,048 cap and satisfy the unchanged 65,536-byte object and 32,768-instruction
stacked-path gates.

The old cap cannot be met by deleting a row, making an argument optional,
reusing a generic message source, widening an IP predicate, changing the
four-instruction node ABI or moving a comparison into runtime code. Each such
workaround violates an independent V2 requirement. The conflict is therefore
in authority, not a license to weaken the implementation.

## 3. Invalidation

This cap is part of the object header and the independent oracle. Activation
invalidates `V1-041P#implementation` and its complete transitive descendant
closure. All 32 objects, receipts and later kernel/release evidence must be
rebuilt from this successor. Predecessor bootstrap trust and completed
implementations outside that closure remain reusable.

## 4. Normative projection

<!-- BEGIN SECCOMP_POLICY_COMPILER_V2_W2_CAP_SUCCESSOR_V1 -->
```text
schema=tetra.security.seccomp-policy-compiler.v2-w2-cap-successor.v1
decision=ADR-SECCOMP-COMPILER-V2-W2-CAP-SUCCESSOR-V1
status=ACTIVE_NORMATIVE_SUCCESSOR
owner=V1-100
supersedes_exact=ADR-SECCOMP-COMPILER-V2:W2_1024
preserves=ADR-SECCOMP-COMPILER-V2:ALL_OTHER_REQUIREMENTS
instruction_caps=B0_3072,C1_2048,W2_2048,R2_1536,H0_H1_H2_H3_4096
object_byte_cap=65536
total_path_cap=32768
compatibility_fallback=FORBIDDEN
invalidation_source=V1-041P#implementation
```
<!-- END SECCOMP_POLICY_COMPILER_V2_W2_CAP_SUCCESSOR_V1 -->
