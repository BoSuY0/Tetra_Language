# Tetra seccomp policy compiler v1

Status: `DECIDED`.

Decision ID: `ADR-SECCOMP-COMPILER-V1`.

Decision authority: `user-delegated autonomous technical adjudication by
GPT-5.6 Sol Ultra`.

This document freezes the single deterministic compiler, object ABI, runtime
materializer and independent evidence model for Linux x86-64 seccomp programs.
It is an architecture contract. It does not claim that the planned compiler,
kernel probes or release evidence already exist.

## 1. Problem

The rejected predecessor described a deterministic forward trie but did not
define an executable semantic IR, lowering, block order, relocation ABI or
byte-equivalence proof. It also killed on the first predicate mismatch within a
syscall-number group, making later rules for the same syscall unreachable, and
accepted an address interval around a syscall instruction instead of the exact
post-syscall RIP recorded in `seccomp_data.instruction_pointer`.

Compiler ownership was split between Native startup and Actor Broker tasks.
Presence checks over prose rows could therefore pass while generated classic
BPF implemented a different language.

The first successor also froze only ALLOW and KILL terminals. That contradicted
the Surface H3 contract: a repeated request through one of the 63 manifested
pthread clone tuples must return `EPERM`, while every raw or unmanifested clone
must still terminate the process.

## 2. Current observed state

- The historical seccomp projection has SHA-256
  `8f83fd459b93307d1505f1dbcbeddfa20ba96e7a8a60dbdfc6fa550cdadaadb3`.
  It is `REJECTED_HISTORICAL_NONAUTHORITY` and has no compatibility adapter.
- The predecessor validator checks text grammar and rule IDs, not emitted
  `sock_filter` bytes, control flow or semantic equivalence.
- Multiple B0 rules share `read`, `write`, `futex`, `clock_gettime`,
  `getrandom`, `seccomp` and exit syscall numbers.
- The production kernel policy disables the `bpf(2)` syscall. Classic seccomp
  programs remain the correct userspace attachment ABI.
- No versioned policy schema, relocatable program object, independent decoder
  or resolved-policy schema currently exists in the repository.

The source snapshot inspected by the independent reviewer was branch `main`,
HEAD `72d0c0f6646b8c0e08b45cac2852f735ffd28a09`.

## 3. Hard constraints

1. The default action and every structural or predicate failure are
   `SECCOMP_RET_KILL_PROCESS`. Only an exact, explicitly enumerated H3
   terminal-deny row may return `SECCOMP_RET_ERRNO|EPERM`.
2. Predicate failure advances to the next row for the same syscall number;
   only group exhaustion kills.
3. Every allowed syscall binds architecture, exact syscall number, exact
   post-syscall RIP and all six 64-bit argument-register values.
4. Runtime materialization changes immediate values only. It cannot change
   instructions, jumps, membership, cardinality or program length.
5. B0, C1, W2 and R2 form a monotonic filter tree. Descendants remove
   authority and never widen it.
6. A single package owns schema normalization, semantic IR, cBPF lowering and
   object serialization for Native, Host and Broker.
7. An independently implemented standard-library-only decoder/interpreter is
   the evidence authority for final bytes.
8. Inputs, compiler memory, object size, instruction paths, runtime scratch and
   evidence corpora are bounded.
9. No libseccomp, dynamic runtime compiler, listener, `USER_NOTIF`, `TRACE`,
   `LOG`, generic `ERRNO` fallback or unfiltered mode is a production authority.

## 4. Affected modules and contracts

The decision governs these versioned or planned paths:

- this architecture document;
- `docs/contracts/release/seccomp-policy-template.v2.schema.json`;
- `docs/contracts/release/seccomp-resolved-policy.v2.schema.json`;
- `tools/internal/seccompc/`;
- `tools/cmd/compile-seccomp-policy/`;
- `scripts/release/v1_0/verify-seccomp-program.py`;
- Native Linux startup, Surface Host bootstrap and Actor Broker policy inputs;
- P75 security, trust, package and release evidence descendants.

The two JSON schemas, compiler, oracle and reports are `New` roadmap outputs.

## 5. Alternatives and weighted decision matrix

Scores use a zero-to-ten scale. Weights follow the project adjudication order.

| Criterion | Weight | libseccomp | hand templates | verified cBPF | eBPF/LSM |
| --- | ---: | ---: | ---: | ---: | ---: |
| memory safety and correctness | 24 | 8 | 8 | 9 | 7 |
| security and fail-closed behavior | 18 | 8 | 9 | 10 | 8 |
| complete v1 semantics | 15 | 7 | 8 | 10 | 6 |
| single ownership | 9 | 7 | 8 | 10 | 3 |
| bounded resources | 8 | 8 | 10 | 10 | 5 |
| ABI and migration risk | 7 | 5 | 9 | 9 | 3 |
| machine-checkable verification | 7 | 6 | 8 | 10 | 6 |
| performance | 5 | 8 | 10 | 9 | 8 |
| maintainability | 4 | 8 | 5 | 8 | 4 |
| implementation cost | 3 | 9 | 7 | 5 | 2 |
| weighted total | 100 | 744 | 836 | **941** | 594 |

Selected: a custom deterministic two-pass symbolic classic-BPF compiler, a
call-free immediate-only materializer and an independent decoder/interpreter.

This is not the least expensive design. It is selected because it has stable
bytes, exact runtime-address binding, one owner, a closed failure model and a
replayable equivalence proof from policy through kernel installation.

## 6. Authority layers

Authority flows in one direction:

1. `SeccompPolicyTemplateV2`, canonical RFC 8785 JSON;
2. `SeccompSemanticIRV1`, canonical normalized decision DAG;
3. `SeccompProgramObjectV1`, relocatable cBPF skeleton;
4. `ResolvedSeccompPolicyV2`, same-process final values;
5. final B0/C1/W2/R2 or H0/H1/H2/H3 `sock_filter` bytes;
6. independent decoded-semantic receipt;
7. pinned-kernel installation and filter-tree receipt.

A PASS string, historical report or digest copied without replay is never an
authority layer.

## 7. Canonical template schema

`SeccompPolicyTemplateV2` has exactly these root keys in canonical JSON order:

```text
schema
abi
target
linux_uapi_sha256
encoder
default_action
variants
callsites
sources
rules
programs
```

Frozen root values are:

```text
schema=tetra.seccomp.policy-template.v2
abi=2
target=linux-x64
encoder=tetra.seccomp.symbolic-cbpf.v1
default_action=KILL_PROCESS
variants=[0,1,2,3,4]
```

Canonical JSON uses RFC 8785 UTF-8 bytes with no BOM or trailing LF. Duplicate
or extra keys, floats, nulls and non-ASCII identifiers reject. Identifiers
match `[A-Z][A-Z0-9_]{0,31}`. SHA-256 values are 64 lowercase hex digits.
Unsigned 32-bit and 64-bit values are exact 8- and 16-digit lowercase hex
strings without `0x`.

### 7.1 Callsites

Each callsite row has exactly:

```text
id
symbol
section
syscall_nr
syscall_offset
expected_opcode
post_ip_delta
```

`expected_opcode` is `0f05` and `post_ip_delta` is two. Each final ELF contains
one hidden `STT_FUNC` with the requested symbol, one exact syscall at the
offset, no relocation overlapping the instruction or post label, and one exact
post-IP:

```text
post_ip = load_bias + st_value + syscall_offset + 2
```

An address range, symbol prefix, PLT entry, veneer or instruction-address value
rejects.

### 7.2 Dynamic sources and scalar expressions

Each source has exactly `id`, `producer`, `fields` and
`cardinality_by_variant`.
`producer` is a closed executable-manifest symbol. Every field has exactly an
`id` and `width`, where width is 32 or 64. `cardinality_by_variant` is a
five-element array for variants zero through four. Runtime cardinality must
equal the chosen entry; a maximum or optional row is forbidden.

A scalar expression is exactly one of:

```text
LITERAL(value)
SOURCE(source_id,row_ordinal,field_ordinal)
```

The compiler expands a source expression into one fixed relocation. Source,
row and field ordinals are compile-time values and are range checked against
the selected variant.

### 7.3 Rules and tuple domains

Each rule has exactly:

```text
id
syscall_nr
callsite_id
tuples
relations
```

Each tuple has an `id`, exact `variants` membership and exactly six domains.
Rows are OR; domains within one row are AND. Tuple correlation is preserved.
Every argument register has one domain, including unused syscall arguments,
whose wrappers must set deterministic values.

The domain union is closed:

```text
EXACT(value)
UNSIGNED_RANGE(lo,hi)
UNSIGNED_SET(values)
```

Ranges are inclusive and require `lo <= hi`. A set contains one through 64
strictly increasing values. A full-domain wildcard and a generic Cartesian
product are forbidden.

The relation union contains only:

```text
PTR_PLUS_LEN_WITHIN(ptr_arg,len_arg,base,length)
```

This relation is a wrapper-CFG proof obligation, not a cBPF claim. The report
joins its proof to the scalar range checks. A rule cannot depend on an
unrepresented pointer dereference.

### 7.4 Programs and terminal actions

`programs` contains exactly twenty rows: B0, C1, W2 and R2 for each C variant
one through four, followed by Host H0, H1, H2 and H3 at variant zero. A row has
exactly `variant`, `kind` and ordered `members`. A member has exactly `rule_id`
and `action`. The action union is closed:

```text
ALLOW
DENY_EPERM
```

Members sort strictly by ASCII rule ID and are unique. `DENY_EPERM` is legal
only in H3, only for the 63 exact `HOST_CLONE_00` through `HOST_CLONE_62`
rules, and only when that rule is ALLOW in H0, H1 and H2. Each such rule has
syscall 435, one tuple, variant membership exactly zero, exact post-IP, six
`EXACT` domains after source resolution and no range, set or relation. Its
canonical predicate semantic digest and resolved comparison immediates are
equal across all four Host programs. DAG program counters, jump offsets and
the H3 terminal edge may differ. Every other member action is ALLOW.

Within each C variant:

```text
C1 is a strict subset of B0
W2 is a subset of C1
R2 is a subset of C1
```

A C child removes rules only. It cannot change a syscall, callsite, tuple,
source, domain or action under an existing rule ID. Host authority is ordered
`KILL_PROCESS < DENY_EPERM < ALLOW`: H1 and H2 may only remove authority; H3
may remove rows or change exactly the 63 clone members from ALLOW to
DENY_EPERM. No other action transition is legal.

For every `seccomp_data x`, the independent verifier proves
`H1(x)<=H0(x)`, `H2(x)<=H1(x)` and `H3(x)<=H2(x)` under ranks KILL=0,
EPERM=1 and ALLOW=2. H3 adds no rule absent from H2. Kernel stacked-filter
precedence independently keeps KILL stronger than EPERM and EPERM stronger
than ALLOW.

## 8. Resolved policy schema

`ResolvedSeccompPolicyV2` has exactly:

```text
schema
abi
target
template_sha256
variant
elf_set_sha256
callsites
sources
programs
```

The schema is `tetra.seccomp.resolved-policy.v2`, ABI is two and the target is
`linux-x64`. A resolved callsite row has the template ID, final ELF SHA-256,
16-hex-digit load bias and post-IP, plus opcode `0f05`. A resolved source row
has its ID and an exact ordinal-indexed array of field values. A program row
has kind, semantic-IR digest and program-object digest.

The selected C variant is fixed before runtime materialization. A new ELF,
load bias, source value or cardinality creates a new resolved-policy digest; it
never edits the symbolic template or object topology.

One resolved policy contains exactly four programs. Variant zero contains H0,
H1, H2 and H3. Variants one through four contain B0, C1, W2 and R2. Mixing Host
and C objects in one resolved policy rejects because their ELF sets, load
biases and runtime sources belong to different process images. The global
build/evidence bundle alone aggregates all twenty objects.

## 9. Canonical semantic construction

The compiler performs these steps in order:

1. Validate `AUDIT_ARCH_X86_64` before the syscall number.
2. Reject the unsigned syscall number when it is at least `0x40000000`, which
   closes x32 and negative signed values.
3. Build a balanced syscall-number tree using lower median
   `floor((n-1)/2)`.
4. Within one number, build a balanced exact post-IP tree.
5. Within one post-IP, sort rules by ID.
6. Sort tuple rows by their canonical encoded bytes.
7. Evaluate arguments zero through five in order.
8. On a tuple or rule mismatch, continue to the next row for the same number.
9. On group exhaustion, return KILL_PROCESS.
10. On complete tuple success, return the member's exact terminal action.

No predicate mismatch may jump directly to KILL while a later rule in the same
number group remains.

## 10. Exact unsigned 64-bit lowering

On little-endian Linux x86-64, word offsets are:

```text
nr=0
arch=4
instruction_pointer.low=8
instruction_pointer.high=12
arg[i].low=16+8*i
arg[i].high=20+8*i
```

Equality is high-word equality followed by low-word equality. Unsigned greater
or equal is:

```text
hi(x) > hi(v) OR (hi(x) == hi(v) AND lo(x) >= lo(v))
```

Unsigned less or equal is the symmetric high-word comparison followed by the
low word. A range performs the complete lower comparison followed by the
complete upper comparison. Sets use a balanced lexicographic 64-bit search.
A high half from one member can never combine with a low half from another.

Mandatory boundary vectors are zero, one, `0xffffffff`, `0x100000000`,
`0x7fffffffffffffff`, `0x8000000000000000`, `0xfffffffffffffffe` and
`0xffffffffffffffff`.

## 11. Canonical cBPF DAG and layout

Allowed opcodes are exactly:

```text
LD_ABS_W=0x20
JEQ_K=0x15
JGT_K=0x25
JGE_K=0x35
JA=0x05
RET_K=0x06
```

The X register, scratch memory, arithmetic, backward control flow and all other
opcodes are forbidden.

Each semantic test node is four `sock_filter` instructions. For node `j`,
whose first program counter is `pc=4*j`:

```text
pc+0  LD_ABS_W offset
pc+1  JOP_K value, jt=0, jf=1
pc+2  JA true_target
pc+3  JA false_target
```

Jump immediates are:

```text
true_k  = true_target_pc  - (pc + 3)
false_k = false_target_pc - (pc + 4)
```

Every target is a later four-instruction block start or a canonical terminal.
Every object has ALLOW and KILL; an H3 object also has ERRNO-EPERM:

```text
pc=4*T     RET_K ALLOW         k=0x7fff0000
pc=4*T+1   RET_K KILL_PROCESS  k=0x80000000
pc=4*T+2   RET_K ERRNO_EPERM    k=0x00050001  # H3 only
```

Therefore `terminal_count` is two or three and
`instruction_count = 4*T + terminal_count`. The third terminal is present if
and only if the object is H3 and has all 63 terminal-deny members. Header
offset 44 is two for B0/C1/W2/R2/H0/H1/H2 and three for H3; any nonzero high
byte or other value rejects. EPERM is never the default or mismatch target.

Normalization removes nodes whose children are equal and hash-conses exact
node tuples. It computes a full structural SHA-256 for each subtree. Parents
precede children; ready-node ties use full structural digest and then the full
canonical node tuple. Unequal tuples with an equal digest are fatal. Every node
is reachable. All declared terminals are reachable; undeclared terminal
actions, fall-through and a generic ERRNO target reject.

## 12. Two-pass compiler

Pass one validates canonical JSON, closes cross-references and cardinalities,
normalizes tuple semantics, creates the hash-consed DAG, proves stage subsets
and bounds, and emits `SeccompSemanticIRV1`.

Pass two assigns block positions, computes exact jumps, emits cBPF with
placeholders only in comparison immediates, emits a closed relocation table and
independently reparses its own output before returning success.

The compiler is deterministic: two network-denied clean builds from identical
source bytes emit byte-identical schemas, IR, objects and reports.

## 13. `SeccompProgramObjectV1` ABI

The object is little-endian. Its header is exactly 256 bytes:

| Offset | Bytes | Field |
| ---: | ---: | --- |
| 0 | 8 | magic `TSCBPF1\0` |
| 8 | 2 | ABI 1 |
| 10 | 1 | kind: B0=0, C1=1, W2=2, R2=3, H0=4, H1=5, H2=6, H3=7 |
| 11 | 1 | C variant 1..4; Host variant zero |
| 12 | 4 | header bytes, 256 |
| 16 | 4 | total bytes |
| 20 | 4 | instruction count |
| 24 | 4 | test-node count |
| 28 | 4 | relocation count |
| 32 | 4 | instruction offset, 256 |
| 36 | 4 | relocation offset |
| 40 | 4 | stage maximum instructions |
| 44 | 4 | terminal count, exactly two or three |
| 48 | 32 | schema SHA-256 |
| 80 | 32 | policy-template SHA-256 |
| 112 | 32 | Linux UAPI SHA-256 |
| 144 | 32 | semantic-IR SHA-256 |
| 176 | 32 | placeholder instruction SHA-256 |
| 208 | 32 | relocation-table SHA-256 |
| 240 | 16 | required zero |

The instruction array starts at 256 and uses the exact Linux layout
`u16 code, u8 jt, u8 jf, u32 k`. The relocation table starts at the next
eight-byte boundary.

Each relocation row is exactly 32 bytes:

| Offset | Bytes | Field |
| ---: | ---: | --- |
| 0 | 4 | instruction index |
| 4 | 2 | source ordinal |
| 6 | 2 | row ordinal |
| 8 | 2 | field ordinal |
| 10 | 1 | part: LO=0, HI=1, FULL32=2 |
| 11 | 1 | width, four |
| 12 | 4 | expected placeholder |
| 16 | 16 | required zero |

The placeholder is `0xd3adb33f XOR instruction_index`. A relocation targets
only the `k` field of a comparison instruction. Targets are unique; every
dynamic comparison has exactly one relocation. Code, jt, jf, jump k, RET k,
length and topology are immutable.

## 14. Runtime materializer and ownership

The raw entry owns materialization before the first direct CALL. It does not
parse JSON or rebuild a DAG. It:

1. selects four objects for the already-frozen process variant;
2. validates header, tables and template digests;
3. copies exact instructions into the fixed role slot;
4. resolves fixed source arrays;
5. applies every relocation exactly once;
6. rejects a source type, ordinal, field, placeholder or duplicate mismatch;
7. independently checks resolved values and final instruction bytes;
8. hashes the final program and required-zero slot tail;
9. changes the program and `sock_fprog` pages to read-only;
10. installs B0 for variants one through four or H0 for variant zero before
    the first CALL.

A whole-program disassembly proves that this path has no CALL, RET, allocation,
indirect branch or unmanifested syscall. Native, Host and Broker consume this
same object format. They own policy integration, not another encoder.

Startup is single-threaded through B0 or H0. C processes transition
B0→C1→W2/R2. Host transitions H0→H1→H2→TSYNC-H3. Each install uses a fixed
callsite and immutable program slot. Publication of an acknowledgement is a
release operation; the coordinator acquire-validates every role, TID, stage,
program digest and generation before READY.

After pages become read-only, no thread has mutation authority. Program,
source and acknowledgement generations are nonwrapping. A wrap is fatal before
publication.

## 15. Resource limits

```text
template JCS bytes                 <= 262144
resolved JCS bytes                 <= 1048576
callsites                          <= 128
rules                              <= 256
sources                            <= 128
tuple rows total                   <= 512
set values per domain              <= 64
set values total                   <= 4096
program variants                   = 4 C variants plus Host variant zero
C programs per variant             = 4
Host programs                      = 4
relocations per object             <= test-node count
object bytes                       <= 65536
```

Stage node and instruction caps are:

```text
B0 T<=767  instructions<=3070  reserved cap=3072
C1 T<=511  instructions<=2046  reserved cap=2048
W2 T<=255  instructions<=1022  reserved cap=1024
R2 T<=383  instructions<=1534  reserved cap=1536
H0 T<=1023 instructions<=4094  reserved cap=4096
H1 T<=1023 instructions<=4094  reserved cap=4096
H2 T<=1023 instructions<=4094  reserved cap=4096
H3 T<=1023 instructions<=4095  reserved cap=4096
```

The filter-tree path gate is:

```text
max(
  len(B0) + len(C1) + max(len(W2),len(R2)) + 8,
  len(H0) + len(H1) + len(H2) + len(H3) + 12
) <= 32768
```

The pinned kernel charges one four-instruction penalty for each predecessor
filter. Runtime scratch is one 65,536-byte object slot, fixed resolved-value
arrays and one 1,048,576-byte report buffer.

The exact object-size gate is conjunctive:

```text
object_bytes = 256 + 8*instruction_count + 32*relocation_count
object_bytes <= 65536
relocation_count <= test_node_count
```

At H3 `T=1023` yields 4,095 instructions, so at most 1,016 relocation rows fit.
Local node and relocation caps never override the combined byte gate.
There is no heap, queue or cache in raw-entry materialization.

## 16. Failure and rollback

- Schema, normalization, DAG, cap or golden mismatch fails the build and emits
  no object.
- Runtime source, cardinality, relocation, digest or page-state mismatch calls
  `exit_group(70)` before listener, sensitive fd, READY or first CALL.
- Kernel filter rejection, positive TSYNC TID or unexpected errno also calls
  `exit_group(70)` and makes the attempt nonpromotable.
- A partially materialized slot is zeroized before process termination. It is
  never reused in another generation.
- There is no libseccomp, broad-IP, number-only, dynamic-compile, optional-row,
  split-program, reduced-rule or unfiltered fallback.

No external rollback can widen a process after a filter is installed. The
launcher kills and reaps the failed attempt and starts a fresh generation.

## 17. Independent verification

### 17.1 Structural decoder

The Python standard-library-only verifier does not import, execute or share
parser code with the Go compiler. It proves exact instructions and opcode set,
four-instruction blocks, fixed jt/jf, forward targets, terminal count/order,
reachability, termination, count formula, local caps and total path cap. It
rejects unreachable or fall-through ALLOW.

### 17.2 Semantic equivalence

The verifier independently parses the policy, resolves final-ELF post-IPs,
reconstructs semantics from cBPF and requires an equal semantic-root digest.
It evaluates policy and decoded bytes on:

- every exact/range/set boundary and adjacent representable value;
- all mandatory 64-bit vectors;
- an exhaustive 65,536-row projected high/low model;
- 1,048,576 deterministic `seccomp_data` records per program, seeded by
  `SHA256("tetra.seccomp.diff.v1\0" || resolved_policy_sha256)`;
- every allowed tuple and each tuple with one field, RIP half, number or arch
  mutated.

Libseccomp may be a supplementary semantic oracle for representable scalar
predicates. Its bytes and ordering are not authoritative.

### 17.3 Kernel evidence

On the pinned kernel, exact programs must install. Zero length, 4,097
instructions and total-path-plus-one reject. B0/C1/TSYNC/W2/R2 and
H0/H1/H2/TSYNC-H3 order and return values are exact. Allowed probes complete.
Each manifested H3 clone tuple returns `EPERM`; a raw or mutated clone tuple
terminates the sacrificial process with SIGSYS. `EINVAL`, `EACCES`, `ENOMEM`,
`ESRCH`, a positive TSYNC TID or unexpected success fails the gate.

## 18. Evidence ABI

The global bundle order is `C_VARIANT_1` through `C_VARIANT_4`, each with B0,
C1, W2 and R2, followed by Host variant zero H0, H1, H2 and H3. Its root is:

```text
SHA256(
  "tetra.seccomp.program-bundle.v1\0" ||
  schema_sha256 || policy_template_sha256 ||
  compiler_executable_sha256 || oracle_executable_sha256 ||
  linux_uapi_sha256 ||
  for each program:
    kind_u8 || variant_u8 || terminal_count_u8 || zero_u8 ||
    instruction_count_be32 ||
    semantic_ir_sha256 || relocation_table_sha256 || final_program_sha256
)
```

`tetra.seccomp.compiler-contract.v1` records clean/dirty HEAD identity,
decision/schema/UAPI, compiler and oracle source/executable digests,
template/resolved-policy/IR digests, per-C object inventories, per-program
counts/digests, structural/semantic/differential/mutation/kernel roots, subset
proof, slot-tail proof, verdict and residual nonclaims. Producer prose is not
evidence.

Any policy, schema, compiler, oracle, ELF, callsite, UAPI, source, object,
program byte, kernel, validator or corpus change invalidates the report and all
runtime, package, benchmark, RC and final descendants.

## 19. Negative tests

The mandatory mutation suite includes:

- every opcode, byte, jt, jf, jump target and immediate mutation;
- backward, off-end and into-middle jumps;
- inserted, deleted, duplicate and unreachable instructions;
- appended unreachable ALLOW;
- swapped IP or argument halves and cross-member set halves;
- range endpoint plus or minus one and set duplicate/reorder;
- same-number predicate mismatch incorrectly reaching KILL early;
- duplicate shutdown-unmap rule or changed source cardinality;
- changed stage membership or same-ID predicate;
- C1, W2 or R2 widening;
- H1/H2 widening, H3 clone ALLOW, non-H3 `DENY_EPERM`, a missing or extra H3
  terminal-deny member, or an H3 deny predicate differing from H0/H1/H2;
- a third terminal reachable by mismatch/default or any errno other than EPERM;
- program pointer, source, variant or final-ELF substitution;
- partial, duplicate, omitted or jump relocation;
- nonzero reserved/object/slot-tail byte;
- historical object or report reuse after any causal input changes.

Every byte in every final eight-byte instruction is mutated once. Each mutation
must be rejected by the digest, structural replay or semantic replay.

## 20. Migration and compatibility

Compatibility is limited to Linux x86-64, the pinned Linux UAPI, object ABI one
and policy schema two. The rejected seccomp v1 projection is unreleased design
material and is never translated. All Native, Host and Broker programs rebuild
from the v2 template.

A versioned successor is required for a schema key, semantic rule, object byte,
opcode set, terminal action, layout, cap, source model, materializer behavior,
evidence root or kernel UAPI change. A successor rebuilds every object,
invalidates all descendants and cannot restamp a prior report.

## 21. Rejected alternatives

- Libseccomp is rejected as production authority because its API may combine
  or eliminate rules and does not freeze instruction ordering.
- Hand-authored byte templates are rejected because they do not safely scale
  over the full typed source registry and four C variants.
- eBPF/LSM is rejected because it is not the userspace seccomp attachment ABI,
  requires a different privileged owner and conflicts with the pinned
  `CONFIG_BPF_SYSCALL=n` boundary.
- Runtime DAG compilation is rejected because it adds parser, allocator and
  topology authority before B0.
- Number-only, IP-range, ambient-wildcard and software-owner checks are rejected
  as weaker boundaries.

## 22. Residual risks and nonclaims

Classic BPF cannot dereference pointers or prove lifecycle state. Exact
wrappers, immutable pages, ownership, CFG and receipts remain complementary
controls. Shared W2 is process-level syscall reduction, not isolation among
workers in one address space. Kernel bugs and a malicious host with kernel
control remain platform risks.

## 23. Review evidence and provenance

Independent reviewer `/root/p121_seccomp_compiler_adjudication` found six P0,
three P1 and one P2 defects in the predecessor. Cross reviewer
`/root/p124_broker_surface_adjudication` found the missing typed H3 EPERM
terminal. Both are AI agent identifiers, not human signatures.

Primary semantics were checked against:

- `https://docs.kernel.org/userspace-api/seccomp_filter.html`;
- `https://www.kernel.org/doc/html/latest/bpf/classic_vs_extended.html`;
- `https://github.com/torvalds/linux/blob/master/kernel/seccomp.c`;
- `https://libseccomp.readthedocs.io/en/latest/man/man3/`
  `seccomp_rule_add.3/`;
- `https://libseccomp.readthedocs.io/en/latest/man/man3/`
  `seccomp_export_bpf.3/`.

Audit-input SHA-256 values were:

```text
linux_x64_control_flow_security_profile_v1.md
8c7825e07ffc21b81fcac0d1658126fa0880457b925d11bf00e2da6e0d02f662
P93-broker-launch-topology-seccomp-v1.md
cb8377eaee5b3d9ea1b8d5078e0d5c0da4e7fc28bc030037aba88bb2a65ae4e0
validate-p75-security-contract.py
13c240e7fcbb38bf93c5091aa67a1adbd0f22c6140c5a112056336a3b872a267
render_roadmap.py
35ea793dca468bcc90a55e99003209f4134183e7cc4ab34bcc25e5558453db15
```

They identify review inputs only. The stable normative projection below is the
contract digest consumed downstream.

## 24. Normative projection

<!-- BEGIN SECCOMP_POLICY_COMPILER_V1 -->
```text
schema=tetra.security.seccomp-policy-compiler.v1
decision=ADR-SECCOMP-COMPILER-V1
status=DECIDED
target=linux-x64
policy_schema=tetra.seccomp.policy-template.v2
resolved_schema=tetra.seccomp.resolved-policy.v2
template_encoding=RFC8785_JCS_NO_TRAILING_LF
variants=0,1,2,3,4
cardinality=EXACT_CARDINALITY_BY_VARIANT_0_TO_4
program_order=C1_TO_C4_B0_C1_W2_R2_THEN_H0_H1_H2_H3
program_objects=20
resolved_programs=4_ONE_PROCESS_VARIANT_ONLY
default_action=KILL_PROCESS
predicate_mismatch=NEXT_ROW_SAME_SYSCALL
group_exhaustion=KILL_PROCESS
terminal_actions=ALLOW,KILL_PROCESS,H3_EXACT_ERRNO_EPERM
errno_eperm_scope=H3_EXACT_63_MANIFESTED_CLONE_TUPLES_ONLY
host_predicate_identity=SEMANTIC_DIGEST_PLUS_RESOLVED_IMMEDIATES
raw_or_unmanifested_clone=KILL_PROCESS
member_action=COMPLETE_TUPLE_ONLY
callsite=EXACT_POST_SYSCALL_RIP
argument_domains=EXACT,UNSIGNED_RANGE,UNSIGNED_SET
tuple_arity=6
compiler=TWO_PASS_SYMBOLIC_CBPF_V1
runtime_materializer=CALL_FREE_IMMEDIATE_ONLY
independent_oracle=PYTHON_STDLIB_ONLY
object_abi=SeccompProgramObjectV1
object_header_bytes=256
relocation_row_bytes=32
test_node_instructions=4
terminal_count=2_OR_3
instruction_count=4*T+terminal_count
B0_instruction_cap=3072
C1_instruction_cap=2048
W2_instruction_cap=1024
R2_instruction_cap=1536
H0_instruction_cap=4096
H1_instruction_cap=4096
H2_instruction_cap=4096
H3_instruction_cap=4096
classic_path_caps=C_TREE_PLUS8_HOST_TREE_PLUS12
object_byte_cap=65536
object_size=256+8*instruction_count+32*relocation_count
total_path_cap=32768
runtime_fallback=FORBIDDEN
historical_seccomp_v1=REJECTED_NO_ADAPTER
evidence=STRUCTURAL_PLUS_SEMANTIC_PLUS_DIFFERENTIAL_PLUS_KERNEL
change_control=VERSIONED_SUCCESSOR_AND_FULL_DESCENDANT_INVALIDATION
```
<!-- END SECCOMP_POLICY_COMPILER_V1 -->

The projection is exact UTF-8 with LF endings, a final LF, no BOM, CR,
indentation or hidden separator. It is 1,713 bytes and its SHA-256 is
`6c1a66be597306d839f6f95d812b71e2c3de4f18e6e487dd2532dc1c811d834e`.
