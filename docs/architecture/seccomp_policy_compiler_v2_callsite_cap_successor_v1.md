# Seccomp Policy Compiler V2 Callsite Cap Successor V1

Status: `ACTIVE_NORMATIVE_SUCCESSOR`.

Decision ID: `ADR-SECCOMP-COMPILER-V2-CALLSITE-CAP-SUCCESSOR-V1`.

Owner: `V1-100` authority repair for `V1-042S`.

## 1. Exact scope

This decision succeeds
`docs/architecture/control_seal_seccomp_terminal_manifest_successor_v1.md`.
It changes one resource value in sections 15 and 23 of
`docs/architecture/seccomp_policy_compiler_v2.md`:

```text
callsite cap: 256 -> 272
```

The cap applies to the symbolic template and to every resolved-policy role
inventory that the V2 validator bounds with the same callsite resource. Every
other V2 resource limit and semantic requirement remains exact and unchanged.
This includes the 512-rule cap, 256-source cap, 2,048-tuple cap, object-byte
cap, stacked-path cap, active W2 and R2 instruction-cap successors, exact
post-RIP binding, six exact syscall arguments, independent oracle, mutation
campaign and forbidden fallback boundary.

The value 272 is an exact cap, not spare capacity. A template with 273
callsites rejects.

## 2. Reproduced contradiction

V87 requires the complete terminal inventory and every statically enumerated
C7 named operation. The smallest conforming physical callsite inventory is:

| Inventory family | Callsites |
| --- | ---: |
| C1 through C4 base programs | 8 |
| C5 through C7 terminal rows and base exits | 34 |
| C5 non-message operations | 73 |
| C6 non-message operations | 36 |
| C7 non-message operations | 112 |
| Host programs | 9 |
| **Total** | **272** |

The C6 count is 22 unique `pread64` callsites plus 14 role-local physical
wrappers for the other fixed syscall groups. The C7 count is 108 unique
named-operation callsites plus the four distinct receipt-readback callsites.
The terminal count is 31 physical message rows plus the three fixed base
`exit_group` callsites.

The active 256-callsite cap rejects this exact 272-callsite template before
symbolic compilation. The old cap cannot be met by deleting a row, reusing a
post-RIP, combining roles, replacing an exact physical wrapper with a generic
syscall-number rule, or restoring a one-row C7 family placeholder. Each such
workaround violates an independent active requirement. The conflict is in
authority.

## 3. Negative boundary

The compiler, independent oracle, finalizer and validator reject:

- a template or resolved role inventory with more than 272 callsites;
- a receipt that declares or implies a cap other than 272;
- omission, duplication, reordering or cross-role reuse of a required
  callsite;
- deletion or grouping of a required C5 or C7 physical callsite to fit the
  historical cap;
- a generic IP range, syscall-only allowance or runtime comparison in place of
  an exact post-RIP and six exact arguments; and
- compatibility fallback, cap negotiation, restamping or promotion of an
  artifact produced under the historical cap.

The exact 256-callsite predecessor remains immutable historical authority. It
does not validate an active V1-042S artifact.

## 4. Invalidation

Activation invalidates `V1-042S#implementation` and its exact transitive
evidence, release, package and publication descendants. Completed
predecessors and product bytes outside that closure remain reusable. The next
canonical phase remains `V1-042S#implementation`.

## 5. Normative projection

<!-- BEGIN SECCOMP_POLICY_COMPILER_V2_CALLSITE_CAP_SUCCESSOR_V1 -->
```text
schema=tetra.security.seccomp-policy-compiler.v2-callsite-cap-successor.v1
decision=ADR-SECCOMP-COMPILER-V2-CALLSITE-CAP-SUCCESSOR-V1
status=ACTIVE_NORMATIVE_SUCCESSOR
owner=V1-100
supersedes_exact=ADR-SECCOMP-COMPILER-V2:CALLSITES_256
preserves=ADR-SECCOMP-COMPILER-V2-W2-CAP-SUCCESSOR-V1,ADR-SECCOMP-COMPILER-V2-R2-CAP-SUCCESSOR-V1,CONTROL_SEAL_SECCOMP_TERMINAL_MANIFEST_SUCCESSOR_V1,ADR-SECCOMP-COMPILER-V2:ALL_OTHER_REQUIREMENTS
callsite_cap=272
callsite_inventory=C1_C4_BASE_8,C5_C7_TERMINAL_AND_BASE_34,C5_NON_MESSAGE_73,C6_NON_MESSAGE_36,C7_NON_MESSAGE_112,HOST_9
rule_cap=512
source_cap=256
tuple_row_cap=2048
compatibility_fallback=FORBIDDEN
invalidation_source=V1-042S#implementation
```
<!-- END SECCOMP_POLICY_COMPILER_V2_CALLSITE_CAP_SUCCESSOR_V1 -->
