# Runtime Object Trust Manifest v1

Status: `DECIDED`

Decision ID: `TD-003-RTM`

Decision authority:
`user-delegated autonomous technical adjudication by GPT-5.6 Sol Ultra`.

## 1. Decision and compatibility boundary

Tetra v1 shall authenticate every linker-created runtime object that can reach
the Memory Runtime lifecycle profile, teardown configuration, authority,
mutable control, sealed evidence, sealed teardown plan, or private freeze
transaction. Authentication is
not a module name, a requirement bit, a symbol spelling, a path, a cache origin,
or a signature inside a serialized object. It is the conjunction of:

1. an in-process, non-serializable origin capability created by the linker;
2. an exact target/profile/role entry in a toolchain-embedded binary manifest;
3. exact hashes of the canonical pre-injection TOBJ v8 bytes and their
   `Code`, `RData`, `Data`, per-object table image, and ordinary relocations;
4. an exact ordered allowlist of privileged patch sites outside TOBJ;
5. injection after every ordinary transform, followed by output attestation.

An ordinary TOBJ, including a byte-for-byte copy of a trusted unit, has no
origin capability and therefore cannot receive privileged patches. A cached or
user-supplied object can never become trusted by matching a name or digest.

This contract becomes active atomically with TOBJ v8. TOBJ v2-v7 remain ordinary
inputs and are never eligible for lifecycle privilege. There is no mixed mode.

Lifecycle privilege in v1 is implemented only for `linux-x64` ELF. The other
mandatory v1 targets remain valid for programs that do not require the full
Memory Runtime lifecycle binding. `macos-x64`, `windows-x64`, `wasm32-wasi`,
and `wasm32-web` use denial manifests with zero entries and zero sites. A build
that requires the binding on one of those targets fails before code emission.
This is a semantic capability diagnostic, not a silent downgrade.

## 2. Problem

The lifecycle binding introduces six linker-reserved data addresses and one
private linker-reserved Code entry:

- `__tetra_memrt_lifecycle_profile_v1`;
- `__tetra_memrt_teardown_configuration_v3`;
- `__tetra_memrt_lifecycle_authority_v1`;
- `__tetra_memrt_lifecycle_mutable_v2`;
- `__tetra_memrt_lifecycle_evidence_v1`;
- `__tetra_memrt_teardown_plan_v5`;
- `__tetra_memrt_freeze_teardown_plan_v5`.

Those addresses grant access to process-wide state that controls bootstrap,
worker identity, immutable teardown configuration, root teardown,
external-owner proof, terminal evidence and the sole Memory-owned plan builder.
Ordinary code must not be able to acquire them. A check based on module names,
requirement bits, or reserved symbol spelling is forgeable because all of those
values are serialized input.

The superseded name `__tetra_memrt_lifecycle_storage_v1` is permanently
reserved for rejection. It is never an alias, migration target, output symbol,
or compatibility route to the split v1 lifecycle regions.

The trust decision must also survive cache replay, link-time optimization,
section merging, stale generated code, and target-specific output lowering. It
must be machine-checkable without signing keys and without trusting historical
reports.

## 3. Current observed state

The repository state used for this decision is HEAD
`72d0c0f6646b8c0e08b45cac2852f735ffd28a09` on branch `main`.

Observed facts:

- `compiler/internal/format/tobj/object.go:13-16` implements TOBJ v7.
- `object.go:25-41` has `Code` and `Data`, but no `RData` or trusted origin.
- `object.go:55-71` has six ordinary relocation kinds with serialized names.
- `object.go:127-133` reads arbitrary files; `object.go:249-475` accepts v2-v7.
- `compiler/internal/linker/linkcore/linkcore.go:63-86` trusts parsed objects and
  orders them by the serialized `Module` string.
- `linkcore.go:88-133` merges code and data before applying ordinary relocs.
- `linkcore.go:157-240` resolves relocs by serialized kind/name/addend.
- `compiler/internal/cache/cache.go:28-43` does not bind an RTM digest.
- `cache.go:61-95` returns a parsed cached TOBJ after metadata checks.
- `compiler/internal/cache/lto_summary.go:62-64` makes the current summary an
  evidence-only non-consumer for code generation and linking.
- `compiler/internal/buildruntime/runtime_object_plan.go:25-77` selects runtime
  use but has no origin capability or exact runtime-object trust manifest.
- `docs/architecture/object_contract_digest_table_v1.md:80-127` plans TOBJ v8,
  `RData`, per-object tables, lifecycle symbols, and native segment rules.
- That document's lines 120-121 require an exact toolchain manifest but do not
  define its wire format, origin proof, cache/LTO boundary, or evidence schema.
- Its lines 128-131 describe a Wasm semantic lifecycle region even though one
  exported linear memory cannot enforce host immutability. This decision
  supersedes that lifecycle-region claim for v1 with a fail-closed denial.

Historical generated reports and templates are not current authorization. No
current implementation provides the trust property specified here.

The lifecycle target and terminal-capture extension consumes the final
adjudications in
`.workflow/tetra-v1-roadmap-ultra-rearchitecture/decisions/ADR-LC-PLAN-005.md`
and `ADR-CSE-006.md`, plus the same-commit
`docs/architecture/execution_kernel_memrt_binding_v1.md` and
`docs/architecture/release_evidence_v1.md`. Their decision authority is the
user-delegated autonomous technical adjudication named above; workflow agents
are independent reviewers, not human signatories. Exact source digests are in
section 27.

## 4. Hard constraints

The selected design satisfies these non-negotiable constraints:

1. Ordinary serialized TOBJ bytes never encode privileged target identity.
2. Deserialization never creates a privileged origin capability.
3. All seven current reserved lifecycle names and the stale storage-v1 name are
   rejected in every ordinary symbol, relocation target, import, export,
   alias, and string-table namespace.
4. Privileged sites are exact rows, not an offset range or module allowlist.
5. The bytes hashed and parsed are one private immutable preimage; patching
   occurs only in a distinct linker-owned output buffer.
6. Privileged units are generated only after ordinary LTO, ICF, and merging.
7. No ordinary transform runs after a privileged unit is authenticated.
8. Native relative-displacement arithmetic applies the implicit `+4` exactly
   once; the manifest never stores `u32(-4)`.
9. Trusted units cannot enter or leave a user cache, summary, plugin, or file.
10. Every count, extent, address addition, and displacement is checked.
11. Toolchain manifests are immutable compiled data; paths and environment
    variables cannot replace them.
12. A stale manifest, stale producer, or unverifiable final layout fails closed.
13. The private freeze helper is reachable through exactly one manifest-pinned
    coordinator `CallRel32`; it is never an ordinary relocation target.
14. Every privileged data site binds one exact target, offset, access class and
    extent. Target size is a validation bound, never an authorization range.
15. Control, evidence and plan permission transitions cover their whole
    dedicated VMA; no alias, partial protection, tail access or writable reopen
    is legal.

## 5. Affected contracts and paths

| Path | Class | Role |
| --- | --- | --- |
| `docs/architecture/runtime_object_trust_manifest_v1.md` | New | This contract |
| `compiler/internal/format/tobj/object.go` | Existing | TOBJ parser/writer |
| `compiler/internal/linker/linkcore/linkcore.go` | Existing | Link/injection boundary |
| `compiler/internal/cache/cache.go` | Existing | Ordinary-object cache |
| `compiler/internal/cache/lto_summary.go` | Existing | LTO non-consumer boundary |
| `compiler/internal/buildruntime/runtime_object_plan.go` | Existing | Runtime selection |
| `compiler/internal/runtimeobjecttrust/manifest.go` | New | Strict binary verifier |
| `compiler/internal/runtimeobjecttrust/generated_linux_x64_v1.go` | Generated | Pinned RTM |
| `compiler/internal/runtimeobjecttrust/generated_denials_v1.go` | Generated | Denial RTMs |
| `compiler/internal/linker/linkcore/runtime_trust.go` | New | Post-LTO injection |
| `compiler/internal/buildruntime/runtime_trusted_units.go` | New | Internal producers |
| `tools/cmd/generate-runtime-object-trust-manifest/` | New | Reproducible generator |
| `tools/cmd/validate-runtime-object-trust-manifest/` | New | Output validator |
| `docs/schemas/tetra.runtime-object-trust-manifest.v1.schema.json` | New | Inventory schema |
| `docs/schemas/tetra.runtime-object-trust-evidence.v1.schema.json` | New | Link schema |
| `docs/contracts/release/control-seal-capture-contract.v3.schema.json` | New | Current input |
| `RTM-C18` | New | Current launch |
| `docs/contracts/release/control-seal-snapshot-receipt.v3.schema.json` | New | Current snapshot |
| `docs/contracts/release/control-seal-capture-receipt.v3.schema.json` | New | Current capture |
| `RTM-C21` | New | Current raw root |
| `docs/contracts/release/control-seal-domain-verdict.v3.schema.json` | New | Current verdict |
| `docs/contracts/runtime/runtime-object-trust-manifest.v1.json` | Generated | RTM inventory |
| `docs/contracts/runtime/rtm-link-standalone-v1.json` | Generated | Link evidence |
| `docs/contracts/runtime/rtm-link-combined-v1.json` | Generated | Link evidence |
| `compiler/testdata/runtime_object_trust/` | New | Positive/negative fixtures |
| `tools/cmd/capture-terminal-seal/` | New | Launch/capture controller |
| `tools/cmd/validate-terminal-seal/` | New | Independent domain validator |

The two shortened inventory rows expand without inference:

- `RTM-C18`:
  `docs/contracts/release/control-seal-evidence-launch-receipt.v2.schema.json`;
- `RTM-C21`:
  `docs/contracts/release/control-seal-raw-evidence-receipt.v2.schema.json`.

No path marked `New` or `Generated` is claimed to exist at this decision point.

## 6. Alternatives and weighted adjudication

Scores use `1` as unacceptable and `5` as strongest. A weighted total is the
sum of `weight * score / 5` and has a maximum of 100.

| Criterion | Weight | A | B | C | D |
| --- | ---: | ---: | ---: | ---: | ---: |
| Memory safety and correctness | 25 | 5 | 5 | 5 | 2 |
| Security and fail-closed behavior | 18 | 5 | 5 | 5 | 1 |
| Determinism and evidence | 15 | 5 | 5 | 5 | 3 |
| ABI compatibility | 10 | 4 | 3 | 2 | 5 |
| Cache and LTO integrity | 8 | 5 | 3 | 5 | 4 |
| Target boundary | 8 | 4 | 4 | 3 | 4 |
| Runtime performance | 5 | 5 | 4 | 5 | 5 |
| Maintainability | 5 | 4 | 2 | 2 | 4 |
| Implementation cost | 3 | 3 | 1 | 1 | 5 |
| Key-operation simplicity | 3 | 5 | 1 | 5 | 5 |
| **Weighted total** | **100** | **94.2** | **82.4** | **85.4** | **60.4** |

Alternatives:

- **A — selected:** sealed in-process origin plus an exact post-LTO manifest and
  exact site injection.
- **B — rejected:** serialized privileged TOBJ signed per object. It introduces
  private-key lifecycle, revocation, reproducibility, and offline-key problems;
  a signature also does not prove the object avoided a later transform.
- **C — rejected:** hand-emit every privileged runtime instruction in the
  linker. This is safe but couples the linker to all runtime code generation,
  duplicates backend logic, and makes runtime evolution needlessly brittle.
- **D — rejected:** trust module names, requirement bits, reserved names, or a
  broad digest allowlist. All serialized metadata is forgeable, and a broad
  allowlist does not authenticate patch sites or transformation order.

The selected design is not merely the least expensive. It has the highest
safety, security, determinism, and cache/LTO score without introducing a secret
that cannot be protected inside the compiler process.

### 6.1 Lifecycle-target integration adjudication

The later PlanV5 lifecycle decision was evaluated independently from the origin
mechanism. Scores are `1..5`; totals are weighted scores out of 100.

| Criterion | Weight | L1 | L2 | L3 | L4 |
| --- | ---: | ---: | ---: | ---: | ---: |
| Memory safety and correctness | 30 | 5 | 2 | 1 | 3 |
| Security and fail-closed sealing | 20 | 5 | 2 | 1 | 3 |
| Machine-checkable terminal proof | 20 | 5 | 2 | 2 | 1 |
| Single-owner lifecycle | 15 | 5 | 2 | 2 | 2 |
| ABI/migration risk | 10 | 4 | 3 | 2 | 1 |
| Implementation cost | 5 | 3 | 4 | 4 | 3 |
| **Weighted total** | **100** | **96** | **44** | **32** | **45** |

- **L1 — selected:** split immutable RData, page-disjoint control/evidence/plan
  targets, one private authenticated provider transaction, exact RTM site
  classes, physical whole-VMA seals, and a sealed-memfd terminal receipt.
- **L2 — rejected:** one writable authority/storage arena. It couples unrelated
  lifetimes, prevents physical immutability of evidence/plan, and leaves a broad
  writable alias after teardown.
- **L3 — rejected:** public helper or Kernel-accessible root/plan pointer. It
  creates a second lifecycle owner and makes a forged relocation or stale
  pointer cross the Memory boundary.
- **L4 — rejected:** streaming-only teardown evidence without a full immutable
  PlanV5 mapping. It cannot replay complete target identity, distinguish tail
  substitution, or prove deterministic retry/skip behavior.

L1 has higher implementation cost than the monolithic layout, but it is the
only alternative that simultaneously provides one owner, exact origin,
physical immutability, bounded proof, and same-run release evidence.

### 6.2 Terminal-evidence topology adjudication

`ADR-CSE-006` independently scored the evidence topology with the same
safety-first order. Its weighted totals out of 500 are frozen here:

| Alternative | Total | Disposition |
| --- | ---: | --- |
| Self-stop plus prelaunched least-authority worker | **474** | Selected |
| Runtime receipt without live snapshot | 345 | Rejected: self-report only |
| Controller-initiated stop | 343 | Rejected: exit race and split owner |
| Futex/eventfd child handshake | 295 | Rejected: mutable lifecycle backedge |
| Ptrace/core-dump capture | 258 | Rejected: privilege/privacy expansion |

The selected path is the highest-cost alternative in the implementation-cost
row. It wins because it alone combines one runtime owner, preemptive bounded
failure, same-run independent bytes and closed signal/ptrace authority. The
exact trace-receipted delegated-procfs worker, snapshot and receipt contracts
are in section 14.4. Section 14.3 is retained only as rejected historical
provenance.

## 7. Selected trust model

### 7.1 Ordinary objects

An ordinary object is any TOBJ obtained from a file, stdin, plugin, cache,
network, package, archive, test fixture, or deserializer. It remains ordinary
for its entire lifetime.

Before allocation or section merge, the TOBJ v8 parser rejects an ordinary
object if any decoded UTF-8 field equals a reserved lifecycle name, if a symbol
or relocation aliases one, or if an import/export namespace exposes one. The
check is on decoded exact Unicode scalar values after strict UTF-8 validation;
NUL, overlong/invalid UTF-8, and trailing bytes are rejected. No Unicode
normalization is used to create equivalence. A valid visually similar or
normalization-distinct name remains an ordinary distinct symbol and can never
resolve a byte-exact reserved ASCII name.

TOBJ v8 has no `trusted`, `runtime`, `privileged`, `origin`, or role bit. Adding
such a serialized bit is an ABI-breaking RTM revision and cannot authorize
privilege in v1.

### 7.2 Privileged runtime units

`linkcore` owns an unexported `originMarkerV1{nonzero: [1]byte{1}}` and its exact
pointer inside one `linkInvocationV1`. The one-byte live allocation prevents Go
zero-size pointer coalescing. The invocation registry has atomic state
`OPEN1 -> CLOSED2`. It also owns exactly two heap-allocated
`rolePermitV1` objects, one for the selected provider entry and one for the
selected coordinator entry. Each permit binds marker pointer, target, profile,
role, and manifest entry index and has atomic state
`NEW1 -> CONSUMED2 | REVOKED3`.

The marker, permits, constructor, and `trustedRuntimeUnitV1` type all live in
`runtime_trust.go`; none is exported or serializable. The constructor parameter
is exactly `*rolePermitV1`, never a value or interface. It requires pointer
equality with the invocation's exact role slot before CAS. The struct embeds the
package `noCopy` sentinel and an `atomic.Uint32`; `go vet -copylocks` is a gate.
A copied pointer shares state, while a by-value copy has a different address and
is forbidden and fails identity. Zero, reused, revoked, cross-role, cross-profile,
cross-invocation, or decoded values fail. Only the internal link orchestrator
calls the deterministic producer and passes its bytes and exact permit pointer.

The constructor receives canonical TOBJ v8 bytes produced in memory. It:

1. checks the bounded byte length;
2. makes exactly one deep copy into a linker-owned private preimage buffer;
3. drops the producer slice reference and never exposes the private buffer;
4. hashes and parses only that same private buffer;
5. rejects any trailing byte and any privileged name in the TOBJ itself;
6. derives the canonical section, declaration, and ordinary-reloc digests;
7. finds exactly one target/profile/role manifest entry;
8. constant-time compares every digest and exact byte/count field;
9. consumes the exact role permit with one `NEW -> CONSUMED` CAS;
10. associates the separate exact privileged-site rows;
11. returns an opaque `trustedRuntimeUnitV1` that cannot be serialized.

The private preimage remains immutable for the invocation. Placement copies its
sections into a distinct linker-owned output buffer. Ordinary relocations and
privileged patches mutate only that output buffer, never the authenticated
preimage. The linker rehashes the private preimage before placement, then
attests the independently patched output.

Possession of matching bytes without the capability fails. Possession of the
capability with mismatching bytes fails. This is origin authentication within
the trusted compiler process and is unforgeable by serialized input under Go's
type-safety rules. It does not claim protection from an attacker who uses
`unsafe`, native code injection, or executable replacement inside that process.
Toolchain signing and host integrity handle that separate boundary.

Each trusted unit has atomic placement state `UNPLACED1 -> PLACED2`. Placement
consumes it once. When both permits are consumed and both units are placed, the
invocation closes the origin registry and rejects further construction. Any
failure CASes each remaining exact permit from `NEW` to `REVOKED`; a `CONSUMED`
permit remains terminal. Success and failure both CAS the registry from `OPEN`
to `CLOSED` exactly once before discarding or sealing buffers. A constructor
requires registry `OPEN`; no state can reopen it.

### 7.3 Roles and profiles

Role IDs are:

| ID | Role | Exact module bytes |
| ---: | --- | --- |
| 1 | `MEMRT_PROVIDER` | `__memrt` |
| 2 | `LIFECYCLE_COORDINATOR` | `__tetra_lifecycle_coordinator` |

Profile IDs are:

| ID | Profile |
| ---: | --- |
| 1 | `STANDALONE` |
| 2 | `KERNEL_COMBINED` |

The Linux manifest contains exactly four entries: the Cartesian product of the
two roles and two profiles. A selected build consumes exactly one provider and
one coordinator entry with the same profile. Missing, extra, duplicate, or
cross-profile entries reject the link.

Runtime code variants are finite and manifest-pinned. Program-specific feature
bits, paths, timestamps, randomized seeds, host probes, or environment values
cannot change a trusted unit. A new byte variant requires regeneration of the
toolchain manifest and its change-control gates.

## 8. Ownership and lifecycle

The ordinary compiler pipeline owns source objects through the final ordinary
LTO/ICF/merge boundary. Before that work, the linker reads the two selected
immutable `RuntimeTrustDeclarationV1` records embedded beside the manifest.
Those declarations contain the exact requirements, per-unit contract rows, and
closed ordinary target sets without constructing a trusted unit. There is one
legal sequence:

1. Parse and validate all ordinary TOBJ inputs.
2. Select exactly two same-profile declarations and predeclare all closed roots.
3. Compute the requirement least fixed point including both declarations.
4. Compute the final capability union bytes, digest, and lifecycle profile.
5. Run every ordinary optimization, LTO, ICF, dead strip, and section merge.
6. Freeze ordinary sections; later ordinary mutation is a fatal linker error.
7. Generate trusted TOBJ bytes in memory from deterministic producers.
8. Authenticate both private preimages and their exact declarations.
9. Prove each trusted table is wholly contained in the precomputed closed union.
10. Recompute the union with both trusted tables and require byte equality with
    the precomputed union; a new row or changed digest fails before placement.
11. Place trusted sections once into the distinct mutable output buffer.
12. Synthesize the profile and configuration RData plus the three page-disjoint
    lifecycle NOBITS extents.
13. Resolve only closed ordinary relocation targets from both declarations.
14. Verify each instruction template and checked final displacement.
15. Patch exact privileged data sites and the sole coordinator-to-freeze-helper
    call site in manifest order.
16. Seal patched code and perform target-specific final-output validation.
17. Emit the current-run evidence JSON from recomputed facts.

The immutable `object_contract_registry_schema_digest` is a leaf contract and
is distinct from every per-object `object_table_image_digest` and the final
`capability_union_digest`. The registry-schema digest binds grammar, numeric kind
registry, and row semantics but no program-specific row set. A per-object image
digest hashes that object's literal table bytes. The capability-union digest
hashes the exact final closed union bytes after the least fixed point and is
never embedded in a row of that same union. A contract such as integrated Actor
binds the registry-schema digest and required-kind set, not the self-referential
capability-union digest. The lifecycle profile binds the capability union only
after byte equality in step 10. This prevents a kind-32/registry/Actor cycle.

The registry leaf's canonical first line is exactly
`schema=tetra.tobj.object-contract-registry-schema.v1` plus LF. Its digest is
SHA-256 of the complete canonical registry-schema bytes. A preimage containing a
concrete row image or capability-union digest is not that leaf and is rejected.

No step can be retried by reusing a partially patched unit. Failure destroys the
link result, drops the capability, and starts a new invocation from ordinary
inputs. The capability is never global and is not retained by a daemon cache.

The private `__tetra_memrt_freeze_teardown_plan_v5` entry is not a closed
ordinary target. The provider producer places its exact manifest-pinned Code at
one authenticated entry offset, and the linker synthesizes one hidden local
symbol there only after the provider unit is placed. The coordinator's one
direct call is a privileged site row resolved by selected-entry identity and
Code offset. The name never appears in either trusted unit's TOBJ symbol or
ordinary relocation table, and no name lookup participates in resolution.

## 9. Binary manifest ABI

The authoritative artifact is `RuntimeObjectTrustManifestV1`. All integers are
unsigned little-endian. Byte arrays are exact bytes. Padding and reserved bytes
must be zero. Parsers reject trailing bytes.

### 9.1 Header: 192 bytes, alignment 8

| Offset | Bytes | Field | Constraint |
| ---: | ---: | --- | --- |
| 0 | 8 | `magic` | ASCII `TRTMV1` plus two NUL bytes |
| 8 | 4 | `abi` | `1` |
| 12 | 4 | `header_bytes` | `192` |
| 16 | 4 | `manifest_bytes` | exact formula below |
| 20 | 4 | `entry_count` | `0..4` |
| 24 | 4 | `entry_bytes` | `448` |
| 28 | 4 | `site_count` | `0..256` |
| 32 | 4 | `site_bytes` | `112` |
| 36 | 4 | `target_id` | exact target enum |
| 40 | 4 | `object_format_id` | `8` for TOBJ v8 |
| 44 | 4 | `hash_alg` | `1` for SHA-256 |
| 48 | 4 | `flags` | `0` |
| 52 | 4 | `entries_offset` | `192` |
| 56 | 4 | `sites_offset` | `192 + entry_count * 448` |
| 60 | 4 | `reserved` | zero |
| 64 | 32 | `toolchain_contract_digest` | nonzero |
| 96 | 32 | `rtm_architecture_contract_digest` | exact section-28 hash |
| 128 | 32 | `object_contract_registry_schema_digest` | nonzero leaf digest |
| 160 | 32 | `producer_set_digest` | nonzero |

The exact size is:

```text
manifest_bytes = 192 + entry_count * 448 + site_count * 112
```

The maximum is 30,656 bytes. `entry_count=0` requires `site_count=0` and denotes
a denial manifest. Linux requires `entry_count=4`; all other target IDs require
zero entries.

Target IDs are:

| ID | Target and output |
| ---: | --- |
| 1 | `linux-x64`, ELF64 SysV |
| 2 | `macos-x64`, Mach-O 64 |
| 3 | `windows-x64`, PE32+ |
| 4 | `wasm32-wasi`, WebAssembly 1.0 |
| 5 | `wasm32-web`, WebAssembly 1.0 plus loader |

### 9.2 Entry: 448 bytes, alignment 8

| Offset | Bytes | Field | Constraint |
| ---: | ---: | --- | --- |
| 0 | 4 | `role` | `1..2` |
| 4 | 4 | `profile` | `1..2` |
| 8 | 4 | `target_id` | equals header |
| 12 | 4 | `object_format_id` | `8` |
| 16 | 4 | `module_name_bytes` | `1..63` |
| 20 | 4 | `generator_version` | nonzero |
| 24 | 4 | `transform_version` | `1` |
| 28 | 4 | `flags` | zero |
| 32 | 4 | `code_bytes` | `1..33554432` |
| 36 | 4 | `rdata_bytes` | `0..16777216` |
| 40 | 4 | `data_bytes` | `0..16777216` |
| 44 | 4 | `object_table_image_bytes` | `16..2576`, exact extent |
| 48 | 4 | `ordinary_reloc_count` | `0..65536` |
| 52 | 4 | `privileged_site_first` | first global site index |
| 56 | 4 | `privileged_site_count` | `1..256` |
| 60 | 4 | `allowed_target_count` | `0..64` |
| 64 | 8 | `requirement_bits` | exact selected declaration bits |
| 72 | 8 | `preinjection_wire_bytes` | `1..67108864` |
| 80 | 8 | `canonical_reloc_bytes` | count times `64` |
| 88 | 64 | `module_name` | exact UTF-8 then zero padding |
| 152 | 32 | `code_digest` | SHA-256 of exact `Code` bytes |
| 184 | 32 | `rdata_digest` | SHA-256 of exact `RData` bytes |
| 216 | 32 | `data_digest` | SHA-256 of exact `Data` bytes |
| 248 | 32 | `object_table_image_digest` | SHA-256 of exact image bytes |
| 280 | 32 | `ordinary_reloc_digest` | domain-separated digest |
| 312 | 32 | `privileged_site_digest` | domain-separated digest |
| 344 | 32 | `preinjection_wire_digest` | SHA-256 of exact TOBJ bytes |
| 376 | 32 | `allowed_target_set_digest` | exact closed targets |
| 408 | 32 | `declaration_digest` | exact declaration preimage |
| 440 | 8 | `evidence_stop_syscall_offset` | exact rule below |

Entries are strictly sorted by `(role, profile, unsigned module_name bytes)`.
`privileged_site_first` values form one gap-free partition of the global site
array. `module_name` contains no NUL within its declared extent.

`evidence_stop_syscall_offset` is nonzero and strictly inside Code only for the
`LIFECYCLE_COORDINATOR/KERNEL_COMBINED` entry; every other entry stores zero.
At that offset an independent decoder proves the sole two-byte `syscall` in a
manifest-pinned block whose dominating definitions are exact
`rax=SYS_tgkill`, `rdi=main_pid`, `rsi=main_tid`, `rdx=SIGSTOP(19)`. It has no
call, branch or mutable input between those definitions and the syscall. A
whole-Code scan proves no second self-stop site. This is a pinned checkpoint
site, not an ordinary relocation or a lifecycle target.

Empty `RData` or `Data` uses SHA-256 of the zero-length byte string. Every other
digest is nonzero. The exact TOBJ wire digest includes its header, target,
module, all attestations, table padding, `Code`, `RData`, `Data`, symbols,
ordinary relocations, and EOF position.

### 9.3 Canonical ordinary relocation row: 64 bytes

This row is not a second relocation input. It is a deterministic projection of
the already parsed TOBJ v8 relocation table for hashing.

| Offset | Bytes | Field | Constraint |
| ---: | ---: | --- | --- |
| 0 | 4 | `source_section` | `1=Code` |
| 4 | 4 | `kind` | exact ordinary TOBJ v8 kind |
| 8 | 8 | `patch_offset` | checked source offset |
| 16 | 4 | `patch_width` | exact width, normally `4` |
| 20 | 4 | `target_namespace` | exact namespace from closed target row |
| 24 | 32 | `target_name_digest` | SHA-256 of exact name; zero if unnamed |
| 56 | 8 | `target_offset` | nonnegative checked addend |

Rows retain TOBJ writer order; reordering the relocation table changes the
digest. Duplicate or overlapping patch extents are rejected before hashing.
No row may target a lifecycle namespace or overlap a privileged site.

The digest is:

```text
SHA256(
  UTF8("tetra.runtime-object.ordinary-relocs.v1\n") ||
  LE32(row_count) || exact_concatenated_64_byte_rows
)
```

### 9.4 Closed ordinary target row: 144 bytes, alignment 8

Trusted-unit ordinary relocations may resolve only through
`RuntimeOrdinaryTargetV1` rows embedded in the selected declaration. The row is:

| Offset | Bytes | Field | Constraint |
| ---: | ---: | --- | --- |
| 0 | 4 | `namespace` | enum below |
| 4 | 4 | `reloc_kind_mask` | bit `kind-1`; only bits 0, 6, or 7 |
| 8 | 4 | `name_bytes` | `1..63` |
| 12 | 4 | `use_mask` | exact `1=CALL` or exact `4=DATA` |
| 16 | 64 | `name` | exact UTF-8 then zero padding |
| 80 | 32 | `contract_digest` | exact or zero only for local data |
| 112 | 32 | `call_abi_digest` | exact for calls, otherwise zero |

Namespaces are `1=LOCAL_SAME_UNIT`, `2=OTHER_SELECTED_TRUSTED_ROLE`, and
`3=LINKER_SYNTHESIZED_CLOSED`. User, ordinary-object, import, dynamic, weak, and
late-bound namespaces do not exist in this enum.

Provider entries may contain only namespace 1. Coordinator entries may contain
namespace 1, the exact selected provider entry through namespace 2, and exact
linker-synthesized immutable contract/profile constants through namespace 3.
They may not call or address user main, an ordinary object, a Host import, a
callback, GOT/PLT entry, or a symbol selected by name search. The ordinary entry
stub calls coordinator enter, then user main, then coordinator shutdown; trusted
code never calls user code.

Trusted-unit ordinary relocations use only TOBJ v8 kind 1 `RelocCallRel32`,
kind 7 `RelocRDataDisp32`, or kind 8 `RelocDataDisp32`. A kind-1 target row has
only mask bit 0 and `use_mask=1`; its target is Code. A kind-7 row has only bit 6
and `use_mask=4`; its target is RData. A kind-8 row has only bit 7 and
`use_mask=4`; its target is Data. Mixing those bits in one row is forbidden.
IAT, function-address, absolute-address, import, and every future kind fail.

Every trusted relocation has a nonempty exact target name. Same-unit section
bases receive manifest-generated synthetic local names; an unnamed relocation
is rejected. Synthetic names are exact rows and never exported.
No lifecycle data name, stale storage-v1 name, or private freeze-helper name may
appear in a closed ordinary target row. Privileged site rows are the sole
representation of those references.

Rows are strictly sorted by `(namespace, unsigned name bytes, use_mask,
reloc_kind_mask)`, are unique, and number at most 64 per entry. Every nonlocal
row is registered as a required root before LTO and dead stripping. At final
layout, the resolved target must carry the exact trusted/linker provenance,
contract digest, call-ABI digest, and selected-entry identity. Name equality is
not provenance.

The closed-target digest is:

```text
SHA256(
  UTF8("tetra.runtime-object.closed-targets.v1\n") ||
  LE32(target_count) || exact_concatenated_144_byte_target_rows
)
```

`RuntimeTrustDeclarationV1` is the exact pre-LTO preimage:

```text
UTF8("tetra.runtime-object.trust-declaration.v1\n") ||
LE32(role) || LE32(profile) || LE32(target_id) || LE32(generator_version) ||
LE64(requirement_bits) || LE32(object_table_image_bytes) || exact_table_image ||
LE32(target_count) || exact_concatenated_144_byte_target_rows
```

Its SHA-256 equals `declaration_digest`. The embedded declaration bytes are
strictly parsed before LTO. At unit authentication, role, profile, target,
generator version, requirements, exact table image, target count, target
rows, and both component digests must byte-match the declaration and entry.

### 9.5 Privileged site: 112 bytes, alignment 8

| Offset | Bytes | Field | Constraint |
| ---: | ---: | --- | --- |
| 0 | 4 | `entry_index` | indexes the sorted entry array |
| 4 | 4 | `site_ordinal` | starts at `0`, gap-free per entry |
| 8 | 4 | `source_section` | `1=Code` in v1 |
| 12 | 4 | `patch_kind` | `1=X64_LEA_R11_RIPREL32`, `2=X64_CALL_REL32` |
| 16 | 8 | `instruction_offset` | exact Code instruction start |
| 24 | 8 | `patch_offset` | instruction plus exact displacement offset |
| 32 | 4 | `patch_width` | `4` |
| 36 | 4 | `target_kind` | enum below |
| 40 | 8 | `target_offset` | exact nonnegative byte offset |
| 48 | 4 | `formula` | `1=S_PLUS_A_MINUS_P_NEXT` |
| 52 | 4 | `instruction_bytes` | exact `7` for LEA or `5` for CALL |
| 56 | 4 | `displacement_offset` | exact `3` for LEA or `1` for CALL |
| 60 | 4 | `access_class` | closed enum below |
| 64 | 4 | `expected_placeholder_u32` | zero |
| 68 | 4 | `access_bytes` | exact class extent; zero for CALL |
| 72 | 32 | `instruction_template_digest` | exact digest below |
| 104 | 8 | `reserved` | zero |

The LEA template is `4c 8d 1d 00 00 00 00`, decoded as exactly
`lea r11,[rip+disp32]`; its SHA-256 is
`4f9adc7ef140a4ff67d0e1cd7a18a0c82fa45bd2468957db3acb15554bc03f37`.
The CALL template is `e8 00 00 00 00`, decoded as exactly one direct near
relative call; its SHA-256 is
`91f6ab5c631195ee143513d3fd66fd121ad6cab4e9e9c90b1436207eca06cbb6`.
An independent x86 decoder proves one complete instruction, the exact
displacement position and width, no prefix or alternate operand, and an exact
instruction boundary. Byte matching without decoder agreement fails.

The closed target kinds are:

| ID | Exact linker target | Logical/page extent |
| ---: | --- | --- |
| 1 | lifecycle profile RData | `256 / 256` |
| 2 | teardown configuration-v3 RData | `512 / 512` |
| 3 | lifecycle authority NOBITS | `256 / 256` inside control page |
| 4 | lifecycle mutable-v2 NOBITS | `192 / 192` inside control page |
| 5 | lifecycle evidence-v1 NOBITS | `1,344 / 4,096` |
| 6 | teardown plan-v5 NOBITS | `525,376 / 528,384` |
| 7 | private freeze helper Code | exact selected provider Code entry |

Kinds 1 through 6 resolve only to their one linker-synthesized hidden symbol.
Kind 7 resolves directly to the manifest-pinned offset in the selected
`MEMRT_PROVIDER` Code, then the linker emits the hidden local
`__tetra_memrt_freeze_teardown_plan_v5` symbol at that address. No target kind
is resolved by ordinary symbol search.

`access_class` is a closed semantic grant, not a generic target range:

| ID | Class | Exact legal target/offset/extent |
| ---: | --- | --- |
| 1 | `IMMUTABLE_FIELD_READ` | kind 1 or 2; one exact ABI field |
| 2 | `IMMUTABLE_HASH_READ` | kind 1 `0/256` or kind 2 `0/512` |
| 3 | `AUTHORITY_FIELD_ATOMIC` | kind 3; one exact authority field |
| 4 | `MUTABLE_BOOTSTRAP_RW` | kind 4 `0/192`, pre-ACTIVE only |
| 5 | `MUTABLE_MANIFEST_RW` | kind 4 `0/160` |
| 6 | `MUTABLE_MANIFEST_DIGEST_RW` | kind 4 `160/32` |
| 7 | `EVIDENCE_RECORD_RW` | kind 5: `0/128`, `128/832`, or `960/384` |
| 8 | `PLAN_BUILD_RW` | kind 6 `0/525376`, freeze helper only |
| 9 | `SEALED_CONTENT_HASH_READ` | k3 `0/4096`; k5 `0/{1344,4096}`; k6 `0/{525376,528384}` |
| 10 | `WHOLE_VMA_MPROTECT_READ` | kind 3 `0/4096`, kind 5 `0/4096`, or kind 6 `0/528384` |
| 11 | `FREEZE_TRANSACTION_CALL` | kind 7, exact helper offset, bytes `0` |

For class 1, the tuple must equal one field boundary in
`MemrtLifecycleProfileV1` or `MemrtTeardownConfigurationV3`; coalescing adjacent
fields is forbidden. For class 3 it must equal one exact field boundary in the
256-byte authority layout and the decoded operation must match that field's
atomic or single-writer rule. Classes 4 through 10 accept only the literal
tuples above. Class 7 additionally binds the exact record owner: provider may
write receipt `0/128`; coordinator may write freeze set `128/832` and external
plan `960/384`; reads follow the lifecycle contract. Class 8 belongs only to
the provider helper. Class 10 permits no memory access to padding: it permits
only an inline raw `mprotect` syscall with exact base, exact page extent and
`PROT_READ`, followed by status validation. The provider seals PlanV5 before
returning `OK`; the coordinator seals evidence before `FROZEN`; the same
retained main seals the control page immediately after publishing
`SEALED/NONE/1` and before identity revocation. Each exact page is hashed before
and after its seal and the bytes must match. Class 11 occurs exactly once, in
the selected coordinator entry, uses patch kind 2 and targets the selected
provider helper; its CallABI is SysV, zero arguments, packed `MemrtStatusV2` in
`rax`, and exact `QUIESCING/COORDINATOR/1` entry. Every other class uses patch
kind 1.

The authoritative class-1 and class-3 tuple registries are the registered
`schema=tetra.runtime-object-trust-manifest.v1` rows in section 28. The fence
below is only a machine-checked readable projection: each row is one ordered
`offset/extent` tuple, and rows with the same prefix concatenate in order. It
defines no independent ABI or authority.

```text
projection=rtm-access-field-tuples-readable.v1
profile|0/4
profile|4/4
profile|8/4
profile|12/4
profile|16/32
profile|48/32
profile|80/32
profile|112/32
profile|144/32
profile|176/32
profile|208/4
profile|212/4
profile|216/32
profile|248/8
configuration|0/4
configuration|4/4
configuration|8/4
configuration|12/4
configuration|16/32
configuration|48/32
configuration|80/32
configuration|112/32
configuration|144/32
configuration|176/32
configuration|208/32
configuration|240/32
configuration|272/32
configuration|304/32
configuration|336/32
configuration|368/32
configuration|400/32
configuration|432/4
configuration|436/4
configuration|440/4
configuration|444/4
configuration|448/4
configuration|452/4
configuration|456/4
configuration|460/4
configuration|464/8
configuration|472/8
configuration|480/8
configuration|488/8
configuration|496/8
configuration|504/8
authority_atomic|0/8
authority_atomic|192/8
authority_single_writer|8/8
authority_single_writer|16/8
authority_single_writer|24/4
authority_single_writer|28/4
authority_single_writer|32/8
authority_single_writer|40/8
authority_single_writer|48/32
authority_single_writer|80/32
authority_single_writer|112/32
authority_single_writer|144/32
authority_single_writer|176/4
authority_single_writer|180/4
authority_single_writer|184/4
authority_single_writer|188/4
authority_single_writer|200/4
authority_single_writer|204/4
authority_single_writer|208/8
authority_single_writer|216/4
authority_single_writer|220/4
authority_single_writer|224/8
authority_single_writer|232/8
authority_single_writer|240/4
```

Authority bytes 244..255 are reserved-zero and have no field site. The class-9
terminal receipt hashes are the sole allowed runtime reads of the page tails:
exactly 4,096 control bytes, 4,096 evidence bytes and 528,384 PlanV5 extent
bytes after their R-- seal. They cannot expose or branch on individual tail
bytes. Every other tail read and every tail write is forbidden.

After a LEA, `r11` is tainted with `(target_kind, target_offset, access_bytes,
access_class)`. A decoder plus bounded SSA dataflow proves every load, store,
atomic and derived address remains in that exact class. Constant-field classes
admit only fixed offsets. Plan construction admits only checked affine
`base + zero_extended_index * 128 + field_offset` addresses with
`index < 4104`, plus the exact 64-byte header; evidence construction admits
only its three fixed records. A tainted value cannot enter memory, a return,
ordinary call, indirect branch, comparison, callback, user register frame, or
another target. The sole permitted syscall use is class 10. Loop joins are
allowed only for the recognized bounded PlanV5 induction; every other tainted
phi, live-across-call value or control-flow escape fails. RData stores and any
write after the corresponding whole-VMA seal fail.

Rows are strictly sorted by `(entry_index, site_ordinal)`. Within an entry,
patch offsets are strictly increasing and non-overlapping. The manifest binds
each exact target, offset, class and extent. Logical and page extents are
validation maxima only and never authorize a different tuple.

The site digest for one entry is:

```text
SHA256(
  UTF8("tetra.runtime-object.privileged-sites.v1\n") ||
  LE32(site_count_for_entry) || exact_concatenated_112_byte_site_rows
)
```

## 10. Relocation arithmetic and final layout

For either patch kind, let `S` be the final virtual address of the selected
target base, `A` the manifest `target_offset`, and `P` the final virtual address
of the first patch byte. The only formula is:

```text
value = S + A - (P + 4)
```

All terms are evaluated with checked signed 128-bit intermediate arithmetic.
The result must be in `[-2147483648, 2147483647]` and is written as little-endian
two's-complement `i32`. The manifest stores no negative addend. No relocation
layer applies another `-4`.

Before patching, all four bytes at the site must equal zero. After patching, the
validator decodes every displacement and proves the exact target address. An
extra, missing, duplicate, overlapping, reordered, or already-patched site
rejects the link.

For Linux ELF64:

- trusted code is in the canonical RX code segment;
- trusted `RData` is in the canonical read-only, non-executable segment;
- trusted mutable `Data` is RW and non-executable;
- the 256-byte lifecycle profile is R--, aligned to 64;
- the 512-byte teardown configuration-v3 is R--, aligned to 64, and the two
  lifecycle RData records total exactly 768 bytes;
- authority `256` plus mutable-v2 `192` occupy offsets `0` and `256` of one
  dedicated 4,096-byte control page with a zero 3,648-byte tail that is
  unaddressable except by the exact terminal whole-page hash;
  it begins RW/NX, and the retained main protects the whole page R--/NX and
  rehashes it immediately after `SEALED/NONE/1` publication;
- evidence-v1 occupies one separate 4,096-byte NOBITS page, has logical extent
  1,344 and zero inaccessible tail 2,752, begins RW/NX, and is protected as one
  R--/NX VMA before `FROZEN`;
- PlanV5 occupies one separate 528,384-byte NOBITS page extent, has logical
  extent 525,376 and zero inaccessible tail 3,008, begins RW/NX, and is
  protected as one R--/NX VMA before the freeze helper returns `OK`;
- the three NOBITS objects have combined logical bytes 527,168 and combined
  page extents 536,576, contribute zero `p_filesz`, and add exactly 536,576 to
  `p_memsz`;
- every lifecycle symbol is hidden and canonical, and the helper symbol names
  one manifest-pinned address inside the selected provider RX Code;
- no lifecycle symbol appears in `.dynsym`, exports, GOT, PLT, copy relocation,
  interposition, weak alias, ICF alias, or duplicate mapping;
- control, evidence and PlanV5 have no writable alias and can never be reopened
  or partially protected after their seal.

The final validator inspects program headers, section headers, symbols, dynamic
relocations, and load ranges. It proves a single canonical address for each
target, exact access-class tuple, one direct helper call, three disjoint NOBITS
extents, inaccessible zero tails, and no writable or executable alias.

## 11. Manifest digest and immutable trust root

The manifest digest is SHA-256 of the exact `manifest_bytes` binary bytes. It is
not stored inside that binary and therefore has no self-reference. The generated
Go file embeds:

1. the exact binary manifest byte array;
2. the expected 32-byte manifest digest constant;
3. the target ID;
4. the generator source-set digest;
5. one exact declaration byte slice for every entry;
6. the expected declaration digest for every slice.

At compiler startup, the verifier hashes the embedded bytes and compares the
result in constant time to the compiled constant. There is no file lookup,
search path, environment override, command-line override, registry lookup, or
network fetch. A test-only injection hook may exist only in a `_test.go` file.

`toolchain_contract_digest` has this exact preimage:

```text
UTF8("tetra.runtime-object.toolchain-contract.v1\n") ||
LE32(target_id) || LE32(ordinary_transform_version) ||
LE16(compiler_version_bytes) || exact_compiler_version_UTF8 ||
rtm_architecture_contract_digest_bytes32 ||
object_contract_registry_schema_digest_bytes32 ||
producer_set_digest_bytes32 || linker_source_closure_digest_bytes32 ||
go_distribution_digest_bytes32 ||
LE32(release_build_tag_count) || exact_sorted_build_tag_records
```

A build-tag record is `LE16(tag_bytes) || exact_ASCII_tag`; tags are 1 to 63
bytes, unique, and sorted by unsigned bytes. The compiler version rules equal
the producer-set rules below. The Go-distribution digest is the official pinned
distribution archive digest for the build host. Linker source closure uses the
same path/source-record grammar as the producer set over repository-local
compile dependencies of the linker command, except the two generated RTM Go
files are excluded to avoid self-reference; their exact bytes are already bound
by the separately verified manifest and declaration digests. Every component is
nonzero. The digest is SHA-256 of the exact preimage.

The producer-set digest has this exact binary preimage:

```text
UTF8("tetra.runtime-object.producer-set.v1\n") ||
LE32(target_id) || LE32(generator_version) ||
LE16(compiler_version_bytes) || exact_compiler_version_UTF8 ||
LE32(source_count) || exact_source_records
```

Each source record is:

```text
LE16(path_bytes) || LE16(file_kind) || LE64(content_bytes) ||
exact_repository_relative_path_UTF8 || SHA256(exact_file_content)
```

`file_kind` is `1=Go`, `2=assembly`, `3=embed`, or `4=generated-input`.
Compiler version is valid UTF-8, contains no NUL, and is 1 to 127 bytes. A path
is valid UTF-8, 1 to 240 bytes, slash-separated, repository-relative, and has no
empty, `.`, `..`, backslash, NUL, absolute, or symlink component. Records are
strictly sorted by unsigned path bytes and paths are unique.

The source closure comes from `go list -deps -json` for the generator command.
It includes every repository-local non-test `GoFiles`, `CgoFiles`, `SFiles`, and
`EmbedFiles` path in the transitive compile dependency closure, plus every
generated input read by a producer. It excludes GOROOT files; the exact Go
toolchain distribution digest is instead a required component of
`toolchain_contract_digest`. A listed file that is absent, outside the module,
or changed during hashing aborts generation. Environment-selected build tags
are forbidden; the fixed release build-tag set is part of the toolchain digest.

A generator dependency outside the main repository module and GOROOT is
forbidden in v1; vendored or downloaded third-party module code cannot silently
enter the producer closure. `source_count` is `1..4096`, and the canonical
producer-set preimage is at most 32 MiB. Declaration slices are parsed and
hashed before use; a missing, extra, duplicate, reordered, or mismatched slice
fails compiler startup.

Generator logic lives in a package that does not import the package containing
generated RTM Go files. Generated outputs and inventory JSON are never source
closure inputs. This makes architecture digest, producer digest, toolchain
digest, manifest bytes, and generated outputs a directed acyclic derivation.

The SHA-256 of this exact preimage is `producer_set_digest`. A producer change
therefore requires RTM regeneration even if emitted bytes happen to be unchanged.

## 12. Cache, incremental compilation, and LTO

Trusted units are never stored in `.tetra_cache`, a package archive, a remote
cache, an incremental summary, or an LTO bitcode container. Cache store rejects
an opaque trusted type at compile time because the cache API accepts only
ordinary TOBJ. A runtime-unit byte slice is not exposed by the trusted type.

Every ordinary cache key includes, in addition to its existing inputs:

- RTM architecture contract digest;
- `object_contract_registry_schema_digest`;
- target RTM digest, including a denial RTM;
- compiler and runtime-producer set digest;
- ordinary-transform version.

A cache hit is parsed as ordinary input and reruns reserved-name rejection. A
cache key match cannot grant privilege. A stale key is a miss; malformed or
privileged content is deleted as corrupt input and the build fails if it is an
attempted privilege violation.

RTM prevents linker-granted lifecycle references; it is not a sandbox for
arbitrary attacker-authored x64. Therefore a lifecycle-enabled release link does
not accept public raw-TOBJ arguments, native object injection, inline assembly,
or cache code as the sole provenance of machine bytes. Every ordinary code
object is regenerated from the current safe Tetra source in the same release
run; a cache hit may accelerate analysis but its machine code must byte-match
that regeneration before use. FFI/native Host code is outside this in-process
isolation claim and cannot be linked into a lifecycle-enabled v1 binary.

Development builds that elect to trust same-user cached machine code are not
release evidence and must report that nonclaim. A future proof-carrying native
validator can replace regeneration only under a versioned security decision.
Without this boundary, arbitrary native instructions could derive an address
numerically without naming a reserved symbol, which no relocation manifest can
prevent in one x64 address space.

Ordinary LTO completes before trusted-unit generation. ICF, dead stripping,
section coalescing, code motion, relaxation, and peephole passes cannot transform
a trusted unit. The post-LTO linker may only place the immutable trusted bytes,
resolve their ordinary relocation rows, and patch manifest sites.

If a future compiler wants trusted-unit LTO or relaxation, it must define a new
transform version and manifest ABI. Reusing v1 after such a transform is
forbidden even when final machine code appears equivalent.

Immediately before placement, the linker rehashes each private pre-injection
TOBJ, all sections, the exact table, declaration, target rows, ordinary relocs,
and site rows. It then copies into the output buffer. Immediately after patching,
it records the exact patched output `Code` digest. Any mismatch aborts the link.

## 13. Native and Wasm target policy

### 13.1 Linux

Target ID 1 is the sole positive RTM in v1. It must contain four entries and at
least one site for every entry. A link selects two entries with one exact
profile and emits all Linux output invariants in section 10.

The pinned coordinator/provider variants also bind the lifecycle order. After
all joins, detachments, and domain closes, final Memory trim/drain occurs while
the lifecycle is still `ACTIVE`. Then the directory enters `QUIESCING`; the
coordinator transitions authority to `QUIESCING/COORDINATOR/1` and makes the
sole privileged direct call to `__tetra_memrt_freeze_teardown_plan_v5`. The
provider helper revalidates the final-trim predicate, moves the Memory root to
`QUIESCING`, builds and hashes the exact 525,376-byte Memory-only PlanV5, seals
its complete 528,384-byte VMA R--/NX, rehashes it, and writes the 128-byte
receipt. The coordinator then completes fixed-rank protected mapping scans and
terminal proofs, writes `KernelExternalOwnerFreezeSetV1` and
`KernelExternalOwnerPlanV1`, seals the complete evidence page R--/NX, and only
then publishes `FROZEN`. Any partial seal, alias, permission reopen, post-seal
write, tail access, second call or ordinary call route is fatal with no retry.
The coordinator makes one Memory shutdown call that never yields or returns
`BUSY` after `FROZEN`; it stays on one active stack until `ROOT_GONE` or fatal
fail-stop. No post-FROZEN provider resume entry exists.
After external teardown and EVIDENCE persistence, the same retained main
release-CASes the authority to `SEALED/NONE/1`, hashes the exact 4,096-byte
control page, protects that whole page R--/NX, rehashes and requires byte-equal
digest. An authenticated DISABLED launch may then revoke its retained identity.
An evidence-required launch instead retains `r15`, `WorkerLocalV1`,
`WorkerBindingV1`, main handle and private receipt descriptor unchanged through
receipt readback, self-stop, capture and authenticated continuation; it revokes
them only after the post-CONT checks in section 14.3. There is no legitimate
control-page writer, alias or reopen after `SEALED`.

### 13.2 macOS and Windows

Target IDs 2 and 3 have exact 192-byte denial manifests. A TOBJ containing a
lifecycle name, a runtime request requiring the full lifecycle binding, a
privileged-site custom record, or a lifecycle output symbol fails before native
object emission. The output validator proves absence from symbols, imports,
exports, relocations, and load ranges.

PE and Mach-O output contains no lifecycle profile, configuration, authority,
mutable, evidence, plan, helper, capsule, section, extent, privileged site, or
relocation.

Supporting these formats later requires target-specific positive manifests and
proofs for Mach-O zerofill or PE uninitialized data. A Linux manifest cannot be
relabelled because target ID, producer digest, TOBJ digest, output format, and
site formulas are all bound.

### 13.3 Wasm

Target IDs 4 and 5 also have exact 192-byte denial manifests. In v1:

- no lifecycle region is allocated in linear memory;
- no lifecycle capsule, profile, configuration, authority, mutable, evidence,
  plan, or private helper object exists;
- no lifecycle address, global, import, export, custom section, data segment, or
  table element is emitted;
- no Host loader API receives or reconstructs a lifecycle address;
- a full lifecycle requirement fails with a stable unsupported-capability
  diagnostic before lowering, without a sequential semantic substitute.

This decision rejects the prior proposed 790,528-byte semantic Wasm lifecycle
extent for v1. With one exported memory, generated-code checks cannot prevent a
Host write. A future positive Wasm RTM must define static range proofs for every
load, store, atomic, memory copy/fill/init, data segment, table-mediated helper,
and Host call; dynamic possibly-aliasing accesses must be rejected. It also
requires a loader trust contract and post-publication audit. Those requirements
cannot be represented as a Linux RTM entry.

The canonical TOBJ/object-registry contract must remove its positive Wasm
lifecycle-region row in the same integration change. Until both documents state
the denial rule and their source digests are regenerated on one commit, the RTM
review gate fails `RTM1011`; prose precedence is not accepted as reconciliation.

## 14. JSON inventory and link-evidence schemas

JSON is evidence only and never authorizes a patch. Two strict schemas exist:

- `tetra.runtime-object-trust-manifest.inventory.v1` describes generated RTMs;
- `tetra.runtime-object-trust-manifest.evidence.v1` describes one positive link.

The schema files are marked `New` in section 5. Each sets
`additionalProperties: false` recursively. Strict decoding rejects duplicate
keys, trailing values, invalid UTF-8, non-integer numbers, and excessive input.

### 14.1 Inventory artifact

The deterministic inventory requires exactly these top-level keys and types:

| Key | Type and constraint |
| --- | --- |
| `schema` | exact inventory schema string |
| `target` | exact `linux-x64` |
| `target_id` | integer `1` |
| `manifest_bytes` | integer `192..30656`, equals binary header |
| `manifest_sha256` | lowercase `sha256:` plus 64 hex |
| `toolchain_contract_sha256` | same hash lexical form |
| `rtm_architecture_contract_sha256` | same hash lexical form |
| `object_contract_registry_schema_sha256` | same hash lexical form |
| `producer_set_sha256` | same hash lexical form |
| `entries` | exactly four inventory entry rows in manifest order |
| `declarations` | exactly four declaration rows in manifest order |
| `site_count` | integer `1..256`, equals binary header |
| `denial_manifests` | exactly four rows in target-ID order `2,3,4,5` |
| `generator` | exact tool identity object |
| `inputs` | nonempty ordered input rows |

An inventory entry row contains every scalar/count/name/digest field of the
448-byte entry. Hashes use the lowercase lexical form above; `requirement_bits`
is lowercase `0x` plus 16 hex. A denial row contains target, target ID,
`manifest_bytes: 192`, exact manifest hash, `entry_count: 0`, and `site_count: 0`.

Each declaration row has exactly `entry_index`, `declaration_sha256`,
`requirement_bits`, `object_table_image_sha256`, `object_contract_rows`, and
`closed_targets`. Contract rows are in table order and have exact integer
`kind`, integer `flags` equal to zero, and prefixed lowercase `digest`. Closed
target rows are in binary order and have exact `namespace`, `reloc_kind_mask`,
`name`, `use_mask`, `contract_sha256`, and `call_abi_sha256`; a semantically
absent digest is the exact string `sha256:` followed by 64 zeroes. The inventory
validator reconstructs each binary declaration and requires its exact digest.

The generator object has exactly `name`, `semantic_version`, `source_sha256`,
`producer_set_sha256`, and `command`. `command` is the fixed repository-relative
argument vector joined by one ASCII space; it contains no shell expansion or
absolute path. Inventory has no commit, timestamp, host, or dirty-worktree field,
so two clean processes produce byte-identical bytes.

### 14.2 Positive link evidence

The link evidence requires exactly these top-level keys:

| Key | Type and constraint |
| --- | --- |
| `schema` | exact link-evidence schema string |
| `status` | exact `pass` |
| `target` / `target_id` | exact `linux-x64` / integer `1` |
| `profile` | `standalone` or `kernel-combined` |
| `commit` | 40 lowercase hexadecimal characters |
| `dirty` | boolean; release evidence requires `false` |
| `manifest_bytes` | exact integer from binary header |
| `manifest_sha256` | lowercase prefixed hash |
| `toolchain_contract_sha256` | lowercase prefixed hash |
| `rtm_architecture_contract_sha256` | lowercase prefixed hash |
| `object_contract_registry_schema_sha256` | lowercase prefixed hash |
| `capability_union_sha256` | exact final capability-union hash |
| `producer_set_sha256` | lowercase prefixed hash |
| `ordinary_transform_version` | integer `1` |
| `selected_entries` | exactly two rows: provider then coordinator |
| `resolved_closed_targets` | exact selected target rows and resolutions |
| `injection_sites` | exact selected site rows in global manifest order |
| `cache_lto` | exact cache/LTO fact object below |
| `output` | exact Linux ELF fact object below |
| `inputs` | nonempty input rows sorted by path bytes |
| `producer` / `validator` | exact tool identity objects |
| `invalidation` | empty array for `status=pass` |

Each selected-entry row has exactly these keys:

```text
entry_index,role,profile,module,generator_version,transform_version,
requirement_bits,wire_bytes,code_bytes,rdata_bytes,data_bytes,
object_table_image_bytes,ordinary_reloc_count,ordinary_reloc_bytes,
allowed_target_count,privileged_site_count,code_sha256,rdata_sha256,
data_sha256,object_table_image_sha256,ordinary_reloc_sha256,
privileged_site_sha256,preinjection_wire_sha256,allowed_target_set_sha256,
declaration_sha256,patched_code_sha256,origin,permit_consumed,placement_consumed
evidence_stop_syscall_offset
```

`role`, `profile`, and `module` equal the manifest entry. Every count is a
nonnegative JSON integer within section 18. `requirement_bits` is lowercase
`0x` plus 16 hex. All digest fields use lowercase prefixed SHA-256. `origin` is
exact `sealed-link-invocation-v1`; both consumed fields are `true`.

Each injection-site row contains every non-reserved scalar of the 112-byte site
row plus `instruction_template_sha256`, `placeholder_verified`,
`final_patch_link_vaddr`, `final_target_link_vaddr`, `encoded_i32`, and
`decoded_target_link_vaddr`. Link VAs are lowercase `0x` plus 16 hex and are
static ELF link-time values, never runtime ASLR pointers. `encoded_i32` is
lowercase `0x` plus 8 hex. Decoded and target VAs are equal.
The binary row and JSON both retain exact `patch_kind`, `target_kind`,
`target_offset`, `access_class`, and `access_bytes`; a consumer reconstructs the
closed tuple and rejects a target-size-only or inferred permission.

Each resolved-target row has exactly `entry_index`, `target_ordinal`,
`namespace`, `name`, `reloc_kind_mask`, `use_mask`, `contract_sha256`,
`call_abi_sha256`, `resolved_provenance`, `resolved_entry_index`,
`resolved_link_vaddr`, `relocation_count`, and `pre_lto_root_preserved`.
Provenance is `same-trusted-unit`, `other-selected-trusted-role`, or
`linker-synthesized-closed`. `resolved_entry_index` is the selected entry index
for the first two values and `-1` for linker-synthesized data. Link VA uses the
same static lowercase 16-hex form. A nonlocal row requires
`pre_lto_root_preserved: true`; a local row requires false. User/import
provenance has no schema value.

The exact `cache_lto` keys and values are:

```text
trusted_units_cached=false
trusted_units_in_lto=false
ordinary_lto_completed_before_origin=true
ordinary_sections_frozen_before_origin=true
declarations_in_requirement_lfp=true
declaration_roots_registered_before_dead_strip=true
capability_union_byte_equal=true
origin_registry_closed=true
cache_key_manifest_sha256=<equals top-level manifest_sha256>
post_lto_preimage_revalidated=true
```

The exact Linux `output` keys are:

```text
format=elf64-sysv
binary_sha256=<lowercase prefixed SHA-256>
code_permissions=R-X
rdata_permissions=R--
data_permissions=RW-
profile_bytes=256
profile_alignment=64
profile_permissions=R--
configuration_bytes=512
configuration_alignment=64
configuration_permissions=R--
lifecycle_rdata_bytes=768
control_logical_bytes=448
control_page_extent_bytes=4096
control_tail_bytes=3648
control_initial_permissions=RW-
control_terminal_permissions=R--
evidence_logical_bytes=1344
evidence_page_extent_bytes=4096
evidence_tail_bytes=2752
evidence_initial_permissions=RW-
evidence_terminal_permissions=R--
plan_logical_bytes=525376
plan_page_extent_bytes=528384
plan_tail_bytes=3008
plan_initial_permissions=RW-
plan_terminal_permissions=R--
lifecycle_nobits_logical_bytes=527168
lifecycle_nobits_page_extent_bytes=536576
lifecycle_alignment=4096
lifecycle_section_type=SHT_NOBITS
lifecycle_filesz_contribution=0
lifecycle_memsz_contribution=536576
lifecycle_all_tails_zero=true
lifecycle_symbol_count=7
lifecycle_hidden_symbol_count=7
lifecycle_dynamic_symbol_count=0
lifecycle_dynamic_relocation_count=0
lifecycle_got_count=0
lifecycle_plt_count=0
lifecycle_copy_relocation_count=0
lifecycle_alias_count=0
writable_profile_alias_count=0
executable_lifecycle_alias_count=0
freeze_helper_callsite_count=1
freeze_helper_ordinary_relocation_count=0
evidence_whole_vma_seal_site_count=1
plan_whole_vma_seal_site_count=1
control_whole_vma_seal_site_count=1
verified_site_count=<equals injection_sites length>
lifecycle_artifacts_present=true
```

An input row has exactly `path`, `class`, and `sha256`. Path is
repository-relative except class `External`, which uses a stable artifact label
without directory components. Class is `Existing`, `New`, `Generated`, or
`External`. Producer and validator objects have exactly `name`,
`semantic_version`, `source_sha256`, `command`, and `exit_code`; passing evidence
requires exit code zero. No evidence object contains a timestamp.

Canonical JSON is UTF-8 with lexicographically sorted object keys, array order
defined above, decimal integers without leading zero, lowercase hashes, no
insignificant whitespace, and one final LF. Its evidence digest is SHA-256 of
those exact bytes and is external to avoid self-reference. Consumers strictly
parse, canonicalize, and require byte equality.

### 14.3 Rejected historical cross-process control-seal capture

Status: `REJECTED_HISTORICAL_NONAUTHORITY`.

Everything in this subsection is preserved only to make the former
ADR-CSE-006/007 dependency and its invalidation mechanically auditable. It is
forbidden as implementation, schema, validator, evidence or release authority.
`ADR-CONTROL-SEAL-EVIDENCE-V1` and section 14.4 supersede it without a
translation or restamping path.

The terminal runtime producer emits one binary `MemrtControlSealReceiptV1`.
Integers are little-endian; the record is 160 bytes aligned to eight:

| Offset | Bytes | Field | Exact constraint |
| ---: | ---: | --- | --- |
| 0 | 4 | `abi` | `1` |
| 4 | 4 | `receipt_bytes` | `160` |
| 8 | 8 | `lifecycle_generation` | `1` |
| 16 | 8 | `memory_root_generation` | `1` |
| 24 | 8 | `terminal_control` | exact packed `SEALED/NONE/1` |
| 32 | 8 | `control_page_base` | exact authority-page base |
| 40 | 8 | `control_page_extent` | `4096` |
| 48 | 4 | `flags` | exact `15` |
| 52 | 4 | `reserved_zero` | zero |
| 56 | 8 | `terminal_evidence_sequence` | nonzero even final snapshot |
| 64 | 32 | `control_page_digest` | exact 4,096 post-seal bytes |
| 96 | 32 | `evidence_page_digest` | exact 4,096 post-seal bytes |
| 128 | 32 | `plan_page_extent_digest` | exact 528,384 post-seal bytes |

Flag bits are exactly `R_NX=1`, `REHASHED=2`,
`NO_WRITABLE_ALIAS=4`, and `EVIDENCE_REQUIRED=8`; every other bit is zero.

The sole retained main constructs the expected terminal control image on its
retained stack, release-CASes `EVIDENCE/EVIDENCE/1 -> SEALED/NONE/1`, hashes
the exact control page, executes the one class-10 whole-page `mprotect` to
`PROT_READ`, and rehashes it byte-equal. It then hashes the already sealed
evidence and PlanV5 page extents and constructs the receipt on the same stack.
No callback, allocation, provider entry, path lookup, identity revocation or
completion publication may occur between the SEALED CAS and receipt write.
The retained `r15`, `WorkerLocalV1`, `WorkerBindingV1`, main handle and launch
identity remain byte-identical until an authenticated DISABLED sink completes
or, for REQUIRED, until receipt readback, self-stop, capture and authenticated
CONT all complete. REQUIRED identity revocation before that boundary is fatal.

Runtime control sealing is unconditional. Receipt emission is mandatory only
for an authenticated `evidence_required` combined launch; ordinary and
standalone launches use exact `DISABLED`, write nothing and cannot be promoted.
The sink is outside the memrt
control ABI and is owned by the generated coordinator/launch envelope. It is a
launch-bound anonymous current-UID regular memfd created with
`MFD_CLOEXEC|MFD_ALLOW_SEALING`, effective mode `0600`, `O_RDWR`, `nlink=0`,
size zero and no initial seals. Its fd/dev/inode/UID/mode plus separate raw
`F_GETFD` and `F_GETFL` values are bound by the controller launch/attempt
receipt. No path, environment lookup, injected memrt pointer or alternate
descriptor is accepted.

Before either process launch, the controller locks one creator OS thread. That
exact thread creates and remains parent of the prelaunched capture worker and
candidate until both pidfds are reaped; it never exits, unlocks or delegates
parent ownership during the attempt. It first creates the fresh raw receipt
sink and authenticated O_RDONLY procfs descriptions, retaining the O_RDWR
creator solely for the later candidate fork. Before worker exec it also creates
exact `pipe2(O_CLOEXEC)`, opens `/proc` with `O_PATH|O_DIRECTORY`, and precreates
two fresh sealable worker-result memfds. Worker pre-exec constructs this exact
private fd table: 192 the same raw receipt memfd O_RDONLY; 193 exact candidate
ELF O_RDONLY mode 0555; 194 canonical capture-contract/link-evidence O_RDONLY
mode 0400; 195 `/proc` O_PATH|O_DIRECTORY; 196 activation-pipe read end via
`dup3(pipe_read,196,0)`; 197 snapshot-container memfd O_RDWR; and 198 snapshot-
receipt memfd O_RDWR. It closes every source and extra fd. Worker startup sets
FD_CLOEXEC on every fd 192..198 and rechecks their separately bound
`F_GETFD`/`F_GETFL`/`fstat` identities. The controller retains the pipe write
end and separate O_RDONLY descriptions for 192, 197 and 198, and closes all
result-memfd O_RDWR creator copies after worker fork. It retains the raw-sink
O_RDWR creator only until the candidate ingress is installed.

The worker is launched first. Both worker and candidate post-fork/pre-exec stubs
immediately execute `PR_SET_PDEATHSIG(SIGKILL)` and check the exact parent PID,
start identity and retained creator TID. After their non-setid/non-file-cap exec,
both require `PR_GET_PDEATHSIG==SIGKILL` and repeat those checks; no credential
or capability transition is legal. The worker executable, pidfd/start identity,
exact fd table, seccomp profile and parent identity are bound in the launch
receipt. It exact-reads one `CaptureWorkerStartV1` from fd 196 only after
controller activation. The controller then launches the candidate. The
candidate requires `PR_GET_DUMPABLE==1`, proves exact bound real credentials,
authenticates the prelaunched worker identity and executes `PR_SET_PTRACER` for
that exact worker PID before READY. `PR_SET_PTRACER_ANY`, a post-stop sibling
without authorization and ambient `CAP_SYS_PTRACE` are forbidden.

The already-created fresh O_RDWR sink belongs to one nonreused launch-attempt
identity. Its `/proc/self/fd/<creator-fd>` O_RDONLY|O_CLOEXEC descriptions are
distinct open-file descriptions with identical device/inode.
The candidate pre-exec action executes exact `dup3(source_fd,198,0)`, proves
`F_GETFD(198)==0`, records raw `F_GETFL(198)`, and closes the source descriptor.
The raw flags must have access mode `O_RDWR`, may additionally contain only the
target's pinned `O_LARGEFILE` bit, and forbid append, async, direct and
nonblocking modes. The controller retains only its read-only capture
descriptions, closes every creator/ingress O_RDWR reference after candidate
spawn, and
binds candidate pidfd/start identity plus the memfd device/inode and descriptor
facts in the launch receipt. This calibrated controller-side procfs reopen is
not available to the child or runtime.

Before publishing runtime READY, the coordinator authenticates fd 198 and uses
exact `dup3(198,199,O_CLOEXEC)`. It requires `F_GETFD(199)==FD_CLOEXEC`, raw
`F_GETFL(199)==F_GETFL(198)`, equal `fstat` identity and access mode `O_RDWR`,
then closes 198 and proves `EBADF` on it. Private fd 199 consumes exactly one
lifecycle-FD credit outside the ordinary Host/FD registry and teardown; no
registry scan, user close, descriptor reuse or external-owner plan may consume
it. It remains live through control seal, capture and authenticated CONT. The
controller and bound worker read-only descriptions are the sole capture route.

All asynchronous signals are blocked before runtime spawn. Closed Kernel
`signalfd` ownership handles the normal asynchronous set, while `SIGCONT` stays
blocked and excluded from signalfd so the post-resume raw authentication path
can consume it. No signal handler can reenter the retained main or receipt path.

After the control seal, the coordinator re-`fstat`s that exact identity and
performs exact `pwrite` of 160 bytes at offset zero. `EINTR` retries are bounded
to eight under the one already frozen absolute 30-second lifecycle deadline;
no receipt-specific deadline is created or reset. Every retry rechecks
`CLOCK_MONOTONIC`; expiry, backward movement or clock failure is fatal. A
partial/no-progress write, ninth `EINTR`, other errno, identity drift or size
drift is fatal exit 70. It
requires size 160, adds memfd seals `WRITE|GROW|SHRINK|SEAL`, then exact-`pread`s
and rehashes the bytes. Missing seal support, extra/missing seal, hash mismatch,
close-before-capture or any unbound/mutated raw copy is fatal. The sealed memfd
contains ASLR identity and remains restricted and nonpromotable by itself.

Receipt flag `NO_WRITABLE_ALIAS` is not self-authenticating. The later consumer
accepts it only after same-commit RTM exact-site proof, closed-callsite proof,
ELF/VMA identity and permission receipts, process mapping inspection, and final
memfd seal/readback independently prove absence of a writable alias.

For `evidence_required`, exact receipt readback is followed by the one pinned
coordinator `tgkill(SIGSTOP)` site. Before READY, the child has installed
`PR_SET_PDEATHSIG(SIGKILL)` and immediately rechecked that its parent is the
launch-bound controller; a controller-death race kills the child. Before the
stop the coordinator proves `task_count=1`, retains its private receipt FD,
`r15`, `WorkerLocalV1`, `WorkerBindingV1`, main handle and SEALED state, and
publishes no completion. `DISABLED` executes no stop site.

The controller requires `waitid(P_PIDFD,...,WSTOPPED|WNOWAIT)` to report this
exact child, `CLD_STOPPED`, and signal 19 without consuming the stop event. It
reauthenticates attempt, pidfd, process
start identity and exact single-task topology, then starts a distinct checked
30-second `CLOCK_MONOTONIC` capture deadline at authenticated `WSTOPPED`. The
Memory lifecycle deadline ends after receipt verification and stop issuance;
the capture deadline neither resets nor extends it. Before each observation and
before continuation, the controller requires current monotonic time strictly
below its capture deadline and nondecreasing.

The controller writes exactly one 256-byte little-endian
`CaptureWorkerStartV1` to pipe fd 196 after authenticated WSTOPPED, then closes
the pipe writer. The worker exact-reads 256 bytes plus EOF; partial, extra,
duplicate or noncanonical input is fatal. Its layout is:

| Offset | Bytes | Field | Exact constraint |
| ---: | ---: | --- | --- |
| 0 | 4 | `abi` | `1` |
| 4 | 4 | `bytes` | `256` |
| 8 | 32 | `attempt_binding_sha256` | exact attempt |
| 40 | 32 | `execution_generation_id` | exact generation |
| 72 | 4 | `target_pid` | authenticated candidate TGID |
| 76 | 4 | `controller_pid` | locked-parent TGID |
| 80 | 8 | `target_starttime` | authenticated proc starttime |
| 88 | 32 | `target_pidfd_identity_sha256` | launch-bound pidfd identity |
| 120 | 32 | `stop_observation_sha256` | exact WSTOPPED observation |
| 152 | 32 | `candidate_executable_sha256` | exact candidate ELF |
| 184 | 32 | `capture_worker_identity_sha256` | exact worker identity |
| 216 | 8 | `capture_deadline_monotonic_ns` | absolute deadline |
| 224 | 4 | `controller_real_uid` | launch-bound real UID |
| 228 | 4 | `worker_real_uid` | equal launch-bound real UID |
| 232 | 24 | `reserved_zero` | all zero |

Clock checks between observations are not the hard timeout. The controller
arms one absolute `timerfd` for the same capture deadline, owns the candidate
and prelaunched worker pidfds and retains all signal authority. Only after the
authenticated WSTOPPED boundary does it activate that exact worker with the
bound stopped-child identity. The separately sandboxed worker receives only
that identity, read-only ELF/contract inputs and fresh bounded result memfds.
Its seccomp profile permits `process_vm_readv` as the sole cross-process
operation and denies `process_vm_writev`, ptrace, signal syscalls, exec,
network creation/use and process/thread creation. It has no continue or kill
authority. For each of the two snapshots it opens exactly decimal
`<target_pid>/maps` relative to proc fd 195 with
`openat2(O_RDONLY|O_CLOEXEC, mode=0,
RESOLVE_BENEATH|RESOLVE_NO_MAGICLINKS|RESOLVE_NO_SYMLINKS)`, reads at most
1 MiB, closes it and canonicalizes the complete bytes. No `self`, path escape,
proc-mem, inherited maps file or third open is accepted. The controller waits
on worker completion and the timerfd. Expiry
preemptively sends `SIGKILL` through both authenticated pidfds, joins and reaps
the worker and candidate, and terminates the attempt even when
`process_vm_readv` is blocked. Success requires one worker process, timer
expiration count zero, worker exit code zero and a fully joined worker before
`SIGCONT`; the timer is never rearmed or extended.

Control, evidence and PlanV5 runtime addresses are derived independently from
worker fd 193's authenticated ELF `PT_LOAD` layout, fd 194's canonical capture
contract/link evidence, hidden-symbol link VAs and observed load bias. Both
descriptors are hashed and replayed before use. The receipt's control base is only an equality
cross-check and never an address source. A full canonical `/proc/<pid>/maps`
snapshot must show the exact three page-disjoint private R--/NX extents, their
link-derived addresses and sizes, no overlap and no writable or executable
view. The worker takes two complete maps snapshots and they must be
byte-identical. This dynamic fact combines with the same-commit RTM exact-site
set, closed raw-syscall/callsite set and seccomp profile; maps alone do not
claim a portable same-PFN alias proof.

The worker uses one fixed 65,536-byte scratch buffer and performs two complete
`process_vm_readv` passes. Each pass has exactly eleven calls in this order:
control 4,096; evidence 4,096; eight Plan chunks of 65,536; and one final Plan
chunk of 4,096. Each pass reads exactly 536,576 bytes; the two-pass total is
exactly 22 calls and 1,073,152 bytes. Every call must return its requested
chunk in full on its first syscall attempt and remains under the capture
deadline. Any `EINTR`, short/no-progress read, page fault, changed
map snapshot, byte drift or changed task identity is failure. Both byte
snapshots must be identical. Streaming SHA-256 over each pass must equal the
receipt digests for exact 4,096/4,096/528,384-byte physical extents. The Plan
parser independently validates its 525,376 logical bytes, header, 4,104-row
capacity, live entry count, configuration binding, unused-zero rows and exact
zero 3,008-byte tail.

Worker fd 197 is one `ControlSealSnapshotContainerV1` of exactly 3,178,496
bytes. The first 4,096 bytes are its header slot. Its fixed object slots are:

| Kind | Object | Offset | Slot bytes | Logical bytes |
| ---: | --- | ---: | ---: | ---: |
| 1 | `MAPS1` | 4,096 | 1,048,576 | `1..1048576` |
| 2 | `MAPS2` | 1,052,672 | 1,048,576 | `1..1048576` |
| 3 | `RAW_RECEIPT` | 2,101,248 | 4,096 | `160` |
| 4 | `CONTROL1` | 2,105,344 | 4,096 | `4096` |
| 5 | `EVIDENCE1` | 2,109,440 | 4,096 | `4096` |
| 6 | `PLAN1` | 2,113,536 | 528,384 | `528384` |
| 7 | `CONTROL2` | 2,641,920 | 4,096 | `4096` |
| 8 | `EVIDENCE2` | 2,646,016 | 4,096 | `4096` |
| 9 | `PLAN2` | 2,650,112 | 528,384 | `528384` |

Header bytes 0..7 are ASCII `T4CSSNP1`; `abi` u32 at 8 is 1;
`header_bytes` u32 at 12 is 4,096; `container_bytes` u64 at 16 is 3,178,496;
`object_count` u32 at 24 is 9; and `index_entry_bytes` u32 at 28 is 64. Bytes
32, 64, 96, 128 and 160 hold respectively the raw 32-byte attempt,
execution-generation, worker-start-record, capture-contract and candidate-ELF
digests. Bytes 192..255 are zero. Nine index rows occupy bytes 256..831. Each
row is `kind:u32`, `flags:u32=0`, `offset:u64`, `slot_bytes:u64`,
`logical_bytes:u64`, `content_sha256:[32]` and follows the table order. Header
bytes 832..4095 and every object-slot byte beyond its logical length are zero.

The worker exact-ftruncates and prezeros the complete container, fills each slot,
writes the index/header, hashes every logical object and the full container,
adds exactly `F_SEAL_WRITE|F_SEAL_GROW|F_SEAL_SHRINK|F_SEAL_SEAL`, and exact-
preads the entire container byte-equal. `snapshot_object_manifest_sha256` is
SHA-256 of all 3,178,496 bytes. Fd 198 contains only the canonical snapshot JSON
at an exact size from 1 through 65,536 bytes and receives the same four seals
and full readback. A sparse hole, unlisted byte, nonzero tail, alternate order,
partial seal or controller-mutated result fails.

On any timeout, capability/calibration loss, parent/worker/candidate identity
drift, extra candidate task, unexpected stop, map/byte change, read fault,
digest/Plan mismatch, worker failure or controller error, the controller kills,
joins and reaps the worker and candidate and emits neither receipt below. On
snapshot success, the worker seals its snapshot-object and snapshot-receipt
memfds and exits zero. The controller joins it and independently replays both
memfds before any continuation.

`ControlSealSnapshotReceiptV1` is the complete pre-CONT receipt. It is canonical
RFC 8785 JSON under
`docs/contracts/release/control-seal-snapshot-receipt.v1.schema.json`, has
`additionalProperties:false`, and has exactly these top-level keys in this
schema order:

```text
schema,status,attempt_binding_sha256,execution_generation_id,
controller_launch_receipt_sha256,candidate_executable_sha256,head_commit,dirty,
controller_executable_binding_sha256,
capture_worker_executable_binding_sha256,capture_worker_identity_sha256,
capture_worker_start_sha256,capture_profile_sha256,calibration_sha256,
rtm_manifest_sha256,rtm_link_evidence_sha256,
object_contract_registry_schema_sha256,child_identity_sha256,
sink_identity_sha256,stop_observation_sha256,
control_seal_receipt_sha256,evidence_stop_syscall_offset_u64,
stop_signal,waitid_code,pdeathsig,parent_race_rechecked,
worker_ptracer_authorized,task_count,controller_memfd_access,
child_memfd_access,capture_worker_kind,capture_worker_count,
capture_deadline_ns_u64,
stop_observed_monotonic_ns_u64,capture_started_monotonic_ns_u64,
capture_finished_monotonic_ns_u64,first_maps_snapshot_sha256,
second_maps_snapshot_sha256,mappings,process_vm_readv_passes,
process_vm_readv_successful_read_count,process_vm_readv_syscall_attempt_count,
process_vm_readv_bytes_u64,control_page_pass1_sha256,
control_page_pass2_sha256,evidence_page_pass1_sha256,
evidence_page_pass2_sha256,plan_page_pass1_sha256,plan_page_pass2_sha256,
plan_logical_sha256,plan_entry_count,plan_serialized_bytes,plan_tail_zero,
no_writable_alias_composite_sha256,snapshot_object_manifest_sha256,
promotion_eligible
```

Its `schema` is `tetra.v1.control-seal-snapshot-receipt.v1`; `status` is
`snapshotted`; `dirty=false` and `promotion_eligible=false`. The worker-start
digest covers the exact 256-byte `CaptureWorkerStartV1`. Fixed values are stop
signal `19`, wait code `CLD_STOPPED`, pdeathsig `9`, both parent-race checks
true, `worker_ptracer_authorized=true`, task count `1`, controller/child sink
access `O_RDONLY`/`O_RDWR`, `capture_worker_kind=PROCESS`, worker count `1`,
deadline `30000000000`, passes `2`,
successful read count `22`, syscall-attempt count `22`, bytes `1073152`,
and `plan_tail_zero=true`. Plan entry count is 2..4,104 and
`plan_serialized_bytes` is exactly `64 + plan_entry_count * 128`, therefore
320..525,376; it is distinct from the fixed 525,376-byte logical buffer and
528,384-byte physical extent. Any `process_vm_readv` EINTR makes the attempt
fail rather than increasing the syscall-attempt count. Pass-1/pass-2 hash pairs
are equal and each equals the corresponding 4,096/4,096/528,384-byte runtime
receipt digest. The snapshot-object manifest
field is the exact whole-container digest defined above; the container embeds
neither that field nor this receipt and binds the raw 160-byte receipt, both
complete maps snapshots and all six control/evidence/Plan pass extents. No exit,
CONT or final-capture field is legal in this pre-CONT schema.

After sealed snapshot replay, the controller reauthenticates exact WSTOPPED by
repeating `waitid(P_PIDFD,...,WSTOPPED|WNOHANG|WNOWAIT)`, proving proc State
`T` and no WCONTINUED/WEXITED event. It then consumes that identical stop
exactly once with `waitid(P_PIDFD,...,WSTOPPED|WNOHANG)` and invokes exactly
`pidfd_send_signal(candidate_pidfd,SIGCONT,NULL,0)`. A supplied siginfo,
`SI_QUEUE`, numeric-PID signal API or nonzero flags are forbidden. The
controller then requires exact `waitid(P_PIDFD,...,WCONTINUED)` for the same
candidate. As its first resumed action, the child executes raw zero-timeout
`rt_sigtimedwait` for the blocked SIGCONT-only set and requires `SI_USER`, the
exact launch-bound controller PID and real UID. It rechecks controller parent,
SEALED state, retained identity, sink seals/readback and exact worker death,
executes `PR_SET_PTRACER(0)` then `PR_SET_DUMPABLE(0)`, closes private fd 199,
revokes identity and exits cleanly. Missing, queued, premature, duplicate or
externally sent CONT is fatal and nonpromotable. This path never reuses or
extends the completed Memory deadline.

`ControlSealCaptureReceiptV1` is the final post-exit receipt. It is canonical
RFC 8785 JSON under
`docs/contracts/release/control-seal-capture-receipt.v1.schema.json`, has
`additionalProperties:false`, and exactly these top-level keys in schema order:

```text
schema,status,attempt_binding_sha256,execution_generation_id,
controller_launch_receipt_sha256,control_seal_snapshot_receipt_sha256,
candidate_exit_receipt_sha256,raw_object_manifest_sha256,
capture_worker_exit_observation_sha256,capture_worker_exit_code,
capture_worker_exit_signal,capture_worker_process_dead,
timerfd_deadline_enforced,timerfd_expirations,
continued_monotonic_ns_u64,exited_monotonic_ns_u64,
sigcont_sender_identity_sha256,sigcont_observation_sha256,sigcont_sent,
exit_code,exit_signal,process_tree_dead,promotion_eligible
```

Its `schema` is `tetra.v1.control-seal-capture-receipt.v1`; `status` is
`captured`, never `pass`; `promotion_eligible=false`, `sigcont_sent=true`, exit
code `0`, exit signal `0`, `capture_worker_exit_code=0`,
`capture_worker_exit_signal=0`, `capture_worker_process_dead=true`, timerfd
enforcement true, timerfd expirations `0` and `process_tree_dead=true`. It
consumes rather than repeats the snapshot fields. The controller observes and
binds worker exit before CONT. `raw_object_manifest_sha256` equals S field
`snapshot_object_manifest_sha256`: it is the exact immutable fd-197 snapshot-
container digest, not Y, X or a post-exit mutable manifest.
Only an independent domain verdict may later state PASS. All SHA-256 fields are
lowercase 64-hex. Semantic u64 times use the shared canonical decimal-string
type, are nondecreasing, and additionally obey the causal state order STOPPED,
capture start, capture finish, CONTINUED and EXITED even when clock readings are
equal.

The three X observation digests use decoded raw 32-byte hash values, exact
little-endian integers and these byte-for-byte domain preimages:

```text
sigcont_sender_identity_sha256 = SHA256(
  "tetra.control-seal.sigcont-sender.v1\0" ||
  attempt_binding_raw32 || execution_generation_raw32 ||
  controller_pid_u32le || controller_real_uid_u32le ||
  controller_starttime_u64le || controller_creator_tid_u32le ||
  controller_executable_raw32 || controller_launch_receipt_raw32 ||
  candidate_pidfd_identity_raw32)

capture_worker_exit_observation_sha256 = SHA256(
  "tetra.control-seal.worker-exit.v1\0" ||
  attempt_raw32 || worker_pid_u32le || worker_starttime_u64le ||
  worker_pidfd_identity_raw32 || waitid_code_u32le_CLD_EXITED ||
  exit_code_u32le_0 || exit_signal_u32le_0 || process_dead_u32le_1 ||
  observed_monotonic_ns_u64le)

sigcont_observation_sha256 = SHA256(
  "tetra.control-seal.sigcont-observation.v1\0" ||
  attempt_raw32 || stop_observation_raw32 ||
  pre_cont_stopped_state_raw32 || sender_identity_raw32 ||
  pidfd_send_monotonic_ns_u64le || syscall_return_i32le_0 ||
  waitid_WCONTINUED_observation_raw32 || candidate_exit_receipt_raw32)
```

The controller's initial stop observation is exact
`waitid(P_PIDFD,...,WSTOPPED|WNOWAIT)`. Immediately before CONT it repeats
`waitid(P_PIDFD,...,WSTOPPED|WNOHANG|WNOWAIT)`, proves proc State `T` and no
WCONTINUED/WEXITED event, and hashes those exact facts as
`pre_cont_stopped_state_raw32`. It then consumes the identical stop exactly
once with `waitid(P_PIDFD,...,WSTOPPED|WNOHANG)`.
Only then does it perform the NULL-info pidfd signal and observe the candidate
through `waitid(P_PIDFD,...,WCONTINUED|WEXITED)`. The clean-exit receipt proves
the statically closed child sigwait-success branch. No X digest or X bytes occur
in any of these preimages.

`mappings` has exactly three rows ordered CONTROL, EVIDENCE, PLAN. Each row has
exactly `kind`, `elf_load_ordinal`, `link_vaddr`, `runtime_base`,
`logical_bytes_u64`, `page_extent_bytes_u64`, `permissions`, `private`,
`tail_bytes_u64`, `tail_zero`, `derived_without_receipt`, and `content_sha256`.
Permissions are `r--p`; `private`, `tail_zero`, and
`derived_without_receipt` are true. Extent/logical/tail tuples are respectively
`4096/448/3648`, `4096/1344/2752`, and
`528384/525376/3008`. Link/runtime addresses use lowercase `0x` plus 16 hex and
remain restricted raw evidence.

`no_writable_alias_composite_sha256` in the snapshot receipt hashes one
canonical domain containing
both maps snapshot digests, RTM manifest/link-evidence digests, exact
privileged-site set, closed raw-syscall/callsite set, seccomp-profile digest
and three VMA rows. It is never inferred from receipt flag 4.

After clean exit, the controller atomically materializes the exact restricted
raw objects named by `ControlSealCaptureContractV1`: receipt bytes, both maps
snapshots, all six pass extents, launch/exit receipts, snapshot receipt and the
final capture record. It uses a new current-UID mode-0700 directory; every
mode-0600 object
is created descriptor-relatively with no-follow and exclusive identity,
exact-written, fsynced, renamed with no-replace semantics, directory-fsynced
and fully read back. Existing names, symlinks, mount/owner/mode drift,
leftover partial objects or cleanup substitution fail closed. The capture JSON
contains no raw page bytes. `RawEvidenceCaptureReceiptV1` binds the raw-object
root and has exact ordered `declared_output_receipts=[M,S,X]`: raw 160-byte
memfd-object digest first, snapshot receipt digest second and final capture
receipt digest third. L and E are reachable through X and are not duplicated;
Y is excluded from its own list and root.

The calibrated evidence environment must prove Yama-scope-aware
worker-to-candidate `process_vm_readv` after exact `PR_SET_PTRACER`, candidate
dumpable/credential invariants, `pidfd_open`, `waitid(P_PIDFD)`,
`pidfd_send_signal`, `PR_SET_PDEATHSIG`, locked creator-thread retention, memfd
seals and authenticated maps access under the active LSM profile. It also
proves the read-only procfs reopen, fixed worker fd table, `openat2` resolution,
absolute timerfd supervisor and blocked-SIGCONT siginfo path. Missing or changed
capability yields no promotion and no fallback to CAP_SYS_PTRACE, ptrace, core
dump, controller-initiated stop or child handshake state. A controller-local
worker-completion event is not a child lifecycle resource. The calibration
boundary does not block ordinary DISABLED execution.

After clean child exit, the generic raw-evidence transaction constructs Y from
the exact ordered `[M,S,X]` list plus the frozen raw root;
`domain_verdict_emitted` remains false. The
independent domain validator then recomputes the current RTM manifest and
positive link evidence, executable/HEAD/toolchain identity, all linker/runtime
VMA receipts, stop/capture facts, exact receipt fields, both maps and extent
snapshots, three page digests, logical PlanV5, final even sequence, profile and
selected provider/coordinator entries.

A promotable public projection directly consumes only redacted Y and the
independent V digest. It never directly binds S, X, E or any raw object and
never copies `control_page_base`, runtime addresses, maps, raw record/page bytes
or pid identity. A DISABLED launch, missing/stale/mismatched snapshot, capture or raw receipt,
non-PASS independent verdict, dirty input, nonzero exit, or report reuse after
an RTM/runtime/ABI change is a hard non-promotion failure. Static link evidence,
producer status `captured` or the sealed receipt alone never proves successful
terminal sealing.

The domain-verdict consumer separately parses and hashes the canonical logical
525,376-byte PlanV5, proves that digest equals the Plan header, freeze receipt
and authority bindings, proves bytes 525,376..528,383 are exactly zero, and only
then accepts `plan_page_extent_digest` over all 528,384 physical bytes. The
evidence digest likewise covers its exact-zero tail, and the control digest
covers its terminal authority/mutable bytes plus exact-zero tail.

Evidence derivation is the exact acyclic chain `L -> M -> S -> E -> X -> Y ->
V`: controller launch receipt `L` binds the sink, worker and candidate;
sealed-memfd object `M` contains `MemrtControlSealReceiptV1`; pre-CONT snapshot
receipt `S` consumes `L`, `M` and live C/E/P bytes; clean candidate-exit receipt
`E` follows authenticated CONT; final capture receipt `X` consumes `L`, `S` and
`E` and binds S's immutable fd-197 container digest; `RawEvidenceCaptureReceiptV1`
`Y` consumes only exact ordered `[M,S,X]` plus the frozen raw root, never
duplicates L/E and explicitly excludes its own digest; independent domain
verdict `V` consumes `Y` plus RTM/callsite/seccomp evidence. No downstream receipt is stored
in or hashed back into control/evidence/plan, `L`, `M`, `S`, `E` or `X`, and
none is an input to RTM site authorization. Any backedge is rejected.

### 14.4 Normative trace-receipted delegated-procfs evidence

Status: `DECIDED_CURRENT_AUTHORITY`.

The exact process filters are the v2 32-object lineages: C5_R2 for candidate,
C6_W2 for capture worker and C7_R2 for controller. RTM binds their disjoint
8/9/10 message callsite sets, terminal-page layout, pointed msghdr/iovec/cmsg
CFG proofs and the worker's 22 unique fd201 `pread64` sites. It rejects a
generic Broker socket source, a union terminal leaf, any post-proc-open alias
creation beyond the one C5 transfer, and every unused role leaf with ALLOW.

The successor is indivisible. Its authority is
`ADR-CONTROL-SEAL-EVIDENCE-V1`, the P123 trace bundle, and these closed
Draft 2020-12 schemas:

- C3: `control-seal-capture-contract.v3.schema.json`;
- L2: `control-seal-evidence-launch-receipt.v2.schema.json`;
- S3: `control-seal-snapshot-receipt.v3.schema.json`;
- X3: `control-seal-capture-receipt.v3.schema.json`;
- Y2: `control-seal-raw-evidence-receipt.v2.schema.json`;
- V3: `control-seal-domain-verdict.v3.schema.json`.

All paths are under `docs/contracts/release/`. C3 fixes protocol ABI 3 and
profile `TRACE_RECEIPT_DELEGATED_PROCFS_PREAD64_V1`. C2/L1/S2/X2/Y1/V2 and
earlier are historical and nonpromotable. Translation, field aliasing,
restamping or copying an old verdict into this generation is forbidden.

The exact lifecycle is:

```text
PROTECTED_EXEC
TRACE_RECEIPTS_VERIFIED
RUNTIME_TERMINAL_CAPTURE_READY
BOOTSTRAP_CAPABILITY_ENVELOPE_FROZEN
BOOTSTRAP_CAPABILITIES_PREPARED
BOOTSTRAP_CAPABILITIES_COMMITTED
CANDIDATE_RECEIPT_SINK_ADOPTED
CANDIDATE_RECEIPT_SEALED
PROC_VIEWS_OPENED
PROC_FDS_DELEGATED
WORKER_PROC_ADOPTION_ACKED
CANDIDATE_STOPPED
WORKER_ACTIVATED_AFTER_WSTOPPED
SNAPSHOT_CAPTURED
PROC_FDS_CLOSED
OLD_MM_REVOCATION_REPLAYED
RAW_EVIDENCE_SEALED
DOMAIN_VERDICT_EMITTED
```

Candidate and worker protected exec initially receive only immutable image
closure plus bootstrap. Each generic 64-byte `TetraTraceHelloV1` is answered
by a distinct externally produced 512-byte ABI-1 two-sample trace receipt.
Verification authorizes only a later terminal release; no procfs, receipt or
result authority exists in either child throughout the workload. The pinned
kernel owns dumpability; L2 requires candidate dumpable zero, tracer PID zero,
one task and capability stage `AFTER_AUTHENTICATED_TERMINAL_CAPTURE_READY`.
No participant calls a
dumpability-changing operation or receives cross-process memory-syscall
authority.

After SEALED CAS and exact page rehash, candidate sends the exact zero-rights
512-byte `CaptureReadyV1` on its private controller fd3. Controller verifies
kernel credentials, pidfd/start, immutable trace state, page/contract digests
and the unexpired frozen memrt deadline. Only then it creates the sink,
procdir, direct PASSCRED socketpair and result memfds and commits the exact
2,048-byte nine-row candidate-three/worker-six capability envelope. Candidate
fd199 is proven `EBADF` before PREPARE and again before the sink move. Candidate
seals/readbacks the 160-byte receipt before it alone opens and delegates seven
descriptions in this
exact order. The worker stages them at 256..262 and adopts them without
in-place rename at their fixed target fds:

| Ordinal | Target fd | Role | Relative name | Access |
| ---: | ---: | --- | --- | --- |
| 0 | 200 | `PROC_DIRECTORY` | `.` | path-only |
| 1 | 201 | `PROC_MEM` | `mem` | read-only, FMODE bit 30 |
| 2 | 202 | `PROC_MAPS_A` | `maps` | read-only |
| 3 | 203 | `PROC_MAPS_B` | `maps` | read-only |
| 4 | 204 | `PROC_STAT` | `stat` | read-only |
| 5 | 205 | `PROC_STATUS_A` | `status` | read-only |
| 6 | 206 | `PROC_STATUS_B` | `status` | read-only |

Every row is close-on-exec, has `write_capability=false`, and is transferred
only after accepted Ready. The direct message has exactly one `SCM_RIGHTS` and
one kernel-validated `SCM_CREDENTIALS`; `SO_PEERCRED` is creation provenance,
not sender proof. A one-byte `pwrite64` probe through fd 201 must
return `EBADF` without mutation. `CaptureFdTransferV1` is exactly 512 bytes;
`CandidateProcSourceCloseV1` is exactly 256 bytes and precedes exact 128-byte
`CaptureFdAdoptionAckV2`. Their digests, `ProcExchangeRootV1`, the proc binding
and the full fixed table are bound by L2 and S3.

The candidate closes all seven source descriptions before source-close and
ACKv2, then closes fd196 after authenticated ACKv2 while private receipt fd199
remains until authenticated CONT. Worker requires direct-channel EOF, closes
fd199 and sends exact 256-byte `WorkerProcReadyV1` on worker fd3. Candidate
proves task-count one and self-stops. Controller requires both WorkerProcReady
and WSTOPPED before it sends one exact no-rights, credentialled 512-byte
`CaptureWorkerStartV3` on worker fd3.
Worker closes fd3 before its first proc read. The worker
checks status-A/stat/maps-A/maps-B, requires byte-identical maps and exact
private R--/NX extents, then performs two passes of eleven manifested
`pread64` calls through fd 201. Each pass reads control 4,096, evidence 4,096,
eight Plan chunks of 65,536 and a final Plan chunk of 4,096 bytes. A passing
capture is exactly 22 successes, 22 attempts and 1,073,152 bytes. Retry,
`EINTR`, short/zero progress, fault, identity drift or revoked old-mm access is
terminal. Kernel bit 33 is replay-checked before every read chunk.

S3 has status `SNAPSHOT_CAPTURED_AND_PROC_FDS_CLOSED`, promotion false and
requires the trace, binding, transfer, adoption, read-callsite, FMODE,
write-probe, two maps, two status, stat, mapping-set, both physical passes,
logical Plan, old-mm revocation and descriptor-close digests. It requires
`proc_mem_fmode_bit=30`, passes/counts `2/22/22`, bytes `1073152`,
`proc_mem_pread64_retry=FORBIDDEN`, both candidate and worker fd closure, and
no live proc capability after capture.

The immutable raw bundle uses ABI 2: a 4,096-byte header, the exact
3,178,496-byte snapshot container, five 65,536-byte receipt slots and fourteen
objects, for exactly 3,510,272 bytes. Receipt slots are TRACE at 3,182,592, L
at 3,248,128, S at 3,313,664, E at 3,379,200 and X at 3,444,736. Unused bytes
are zero and covered by the bundle digest.

X3 is emitted only after worker exit, fd closure, old-mm replay, authenticated
CONT, clean candidate exit and full snapshot/container replay. Its status is
`CAPTURE_CLOSED_NONPROMOTABLE_PENDING_VERDICT` and promotion remains false.
Y2 seals the raw evidence with status
`RAW_EVIDENCE_SEALED_PENDING_SEPARATE_VERDICT`,
`domain_verdict_emitted=false` and promotion false. V3 is produced by the
independent verifier after Y2; only `verdict=PASS`, `failure_code=NONE` and
`technical_promotion_eligible=true` form a technical PASS. V3 always fixes
`external_publication_authorized=false`; A7-RC/A7-FINAL remain separate human
external-action gates.

The acyclic chain is `C3 -> TRACE -> L2 -> M -> S3 -> E -> X3 -> Y2 -> V3`.
Every downstream object binds the current source tree, schema, producer,
verifier and runtime generation. A missing, duplicate, extra or backward edge,
producer-authored verdict, schema translation, stale report, partial close,
live proc capability, altered fd ordinal, count/byte drift or report restamp
kills and reaps the cohort and emits no promotion artifact.

## 15. Exact producer and validator commands

The implementation task creates these commands:

```bash
go run ./tools/cmd/generate-runtime-object-trust-manifest \
  --target linux-x64 \
  --out-go compiler/internal/runtimeobjecttrust/generated_linux_x64_v1.go \
  --inventory docs/contracts/runtime/runtime-object-trust-manifest.v1.json

go run ./tools/cmd/generate-runtime-object-trust-manifest \
  --denial-targets macos-x64,windows-x64,wasm32-wasi,wasm32-web \
  --out-go compiler/internal/runtimeobjecttrust/generated_denials_v1.go

go run ./tools/cmd/validate-runtime-object-trust-manifest \
  --inventory docs/contracts/runtime/runtime-object-trust-manifest.v1.json \
  --binary "$TETRA_STANDALONE_OUTPUT" \
  --target linux-x64 \
  --profile standalone \
  --evidence docs/contracts/runtime/rtm-link-standalone-v1.json

go run ./tools/cmd/validate-runtime-object-trust-manifest \
  --inventory docs/contracts/runtime/runtime-object-trust-manifest.v1.json \
  --binary "$TETRA_COMBINED_OUTPUT" \
  --target linux-x64 \
  --profile kernel-combined \
  --evidence docs/contracts/runtime/rtm-link-combined-v1.json

```

The ABI-3 capture producer argv is exactly:

```text
tetra-control-seal-capture-v3
--contract-fd
3
--trace-receipt-fd
4
--output-fd
5
```

Fd 3 is C3, fd 4 is the exact P123 trace receipt, and fd 5 is the bounded
output authority. Every identity needed to launch or capture is already bound
inside C3/L2 and inherited through the protected bootstrap; path lookup and
surplus descriptors are forbidden. The independent consumer argv is exactly:

```text
tetra-control-seal-verify-v3
--raw-evidence-fd
3
--verdict-fd
4
```

Its report obeys
`docs/contracts/release/control-seal-domain-verdict.v3.schema.json`. Both
commands accept only these descriptor inputs. Any path-valued fallback,
surplus fd, old schema, producer verdict or translated report is forbidden.
The capture controller owns candidate/worker pidfds, launch receipt,
stop/capture deadline, fd closure and restricted retention transaction.

The generator runs twice in clean independent processes. Both generated Go
files and inventory JSON must be byte-identical. Each checked-in generated file
must match a fresh run. Both profile validators must independently pass; one
profile cannot stand in for the other.

## 16. Failure behavior

Every trust failure is fatal to the current link and produces no executable,
package, cache entry, or passing evidence. Diagnostics use a stable code and one
specific reason without printing trusted bytes or host paths.

Stable reason classes are:

- `RTM1001 ordinary_privileged_name`;
- `RTM1002 origin_missing`;
- `RTM1003 manifest_digest_mismatch`;
- `RTM1004 entry_missing_or_duplicate`;
- `RTM1005 content_digest_mismatch`;
- `RTM1006 site_set_mismatch`;
- `RTM1007 placeholder_mismatch`;
- `RTM1008 relocation_overflow`;
- `RTM1009 post_lto_mutation`;
- `RTM1010 output_layout_violation`;
- `RTM1011 unsupported_target_privilege`;
- `RTM1012 stale_cache_or_transform`;
- `RTM1013 malformed_manifest`;
- `RTM1014 evidence_noncanonical`;
- `RTM1015 declaration_or_union_mismatch`;
- `RTM1016 closed_target_violation`;
- `RTM1017 instruction_or_taint_violation`;
- `RTM1018 permit_or_placement_reuse`;
- `RTM1019 lifecycle_target_or_seal_violation`;
- `RTM1020 freeze_call_cardinality_or_provenance`;
- `RTM1021 terminal_capture_stop_or_identity_violation`;
- `RTM1022 terminal_capture_map_read_or_deadline_violation`.

An ordinary cache entry containing a privileged name is quarantined and the
build fails; it is not silently treated as a normal cache miss. Ordinary parse
corruption without a privilege marker remains a removable cache miss.

No fallback trusts a module, drops a site, widens an offset range, uses an old
manifest, disables LTO checks, or changes profile. Rollback removes the partial
output and all invocation-local trusted units. Existing ordinary cache entries
are not modified except the offending corrupt entry.

## 17. Concurrency and memory ordering

Manifest and declaration parsing occur before parallel ordinary work. Trusted
unit construction occurs after that work and before output placement. Manifest,
declaration, and private preimage buffers are immutable. An invocation owns one
marker, exactly two single-use role permits, and one append-only unit registry.

Parallel hashing may read immutable section slices, but one coordinator joins
all hash tasks before creating a trusted unit. Injection is deterministic in
global site-array order. No two sites overlap, so parallel patching is
unnecessary and forbidden in v1.

After final section placement, one linker thread writes all patches, computes
the patched code digests, and publishes the sealed result to output writers.
Publication uses the existing Go happens-before relation of channel send or
mutex unlock/lock; output writers cannot observe a partially patched slice.

The origin capability contains no pointer to lifecycle runtime memory. It is a
linker authorization token only and is destroyed before the produced program
executes.

## 18. Resource bounds

The verifier enforces all bounds before allocation:

- manifest bytes: at most 30,656;
- entries: at most 4;
- privileged sites: at most 256 total;
- privileged-site bytes: exactly count times 112;
- lifecycle RData: exactly 768 bytes across two hidden records;
- lifecycle NOBITS: logical 527,168 and page extents 536,576 bytes;
- PlanV5 rows: 2..4,104 at 128 bytes after one 64-byte header;
  serialized bytes exactly `64 + row_count * 128`, hence 320..525,376;
  full logical buffer 525,376 and physical extent 528,384;
- terminal sealed memfd: exactly 160 bytes and four final seals;
- live capture: one stopped candidate task, one prelaunched worker process,
  image-plus-bootstrap protected exec, one 512-byte trace receipt per child,
  seven ordered delegated procfs fds adopted at 200..206, one 256-byte
  activation record, three mappings, two maps snapshots of at most 1 MiB each,
  two status snapshots of at most 65,536 bytes, one stat snapshot of at most
  4,096 bytes, one 65,536-byte scratch buffer and two extent snapshots;
- delegated proc-mem reads: exactly eleven `pread64` calls and 536,576 bytes
  per pass, exactly 22 successful calls/attempts and 1,073,152 bytes total;
  any `EINTR`, short/zero result, retry or old-mm revocation failure is fatal;
- snapshot container: exactly 3,178,496 bytes, nine fixed slots and four seals;
- raw evidence bundle: exactly 3,510,272 bytes, fourteen typed objects and five
  fixed 65,536-byte TRACE/L/S/E/X receipt slots;
- S3/Y2/V3 receipts: canonical JCS, closed schema, exact causal generation;
- controller capture deadline: one nonextendable absolute 30-second timerfd;
- final capture JSON: at most 65,536 canonical bytes;
- module name: 1 to 63 bytes;
- trusted pre-injection TOBJ: at most 64 MiB per entry;
- trusted Code: at most 32 MiB per entry;
- trusted RData and Data: at most 16 MiB each per entry;
- per-object table image: exactly `16 + count * 40`, count at most 64;
- ordinary relocs: at most 65,536 per entry;
- canonical ordinary-reloc bytes: exactly count times 64;
- closed ordinary targets: at most 64 per entry, each exactly 144 bytes;
- declaration bytes: at most 11,866 per entry;
- embedded declarations: exactly 4 for Linux and 0 for each denial target;
- producer source records: 1 to 4,096, total preimage at most 32 MiB;
- all offsets and sums: checked before conversion to host `int`;
- final RIP-relative displacement: signed 32-bit checked;
- evidence JSON: at most 4 MiB, nesting at most 32, string at most 1 MiB.

Exceeding a bound is `RTM1013`, not an invitation to allocate and retry. The
limits can change only with a new manifest ABI because they constrain parser
resource behavior and evidence reproducibility.

## 19. Migration and implementation order

The implementation is atomic in this order:

1. Implement TOBJ v8 and ordinary reserved-name rejection with negative tests.
2. Implement RTM, declaration, target-row, and canonical digest parsers.
3. Implement exact pre-LTO declarations, roots, and union-equality checks.
4. Implement sealed single-use permits and private-buffer ownership tests.
5. Make runtime producers deterministic and emit canonical in-memory TOBJ v8.
6. Generate positive Linux and denial target manifests twice reproducibly.
7. Bind RTM and producer digests into ordinary cache keys.
8. Freeze the ordinary post-LTO boundary and prohibit later transforms.
9. Implement both LEA and direct-CALL template decoders, exact access-class
   taint proofs, one-call cardinality, and exact site injection.
10. Implement the two RData records, three page-disjoint NOBITS extents,
    whole-VMA seal probes, Linux relocation arithmetic and final output
    validation.
11. Implement the pinned stop site, PDEATHSIG/parent-race binding, single-task
    proof and retained post-seal continuation.
12. Implement the calibrated pidfd/maps/process-vm capture controller, absolute
    timerfd supervisor, strict snapshot/capture schemas and atomic raw retention.
13. Implement strict inventory and two-profile static evidence JSON.
14. Bind clean exit, generic raw capture and the independent domain verdict.
15. Add adversarial fixtures and end-to-end release gates.
16. Remove every legacy privileged-name or module-based authorization path.
17. Enable lifecycle output only when all preceding checks pass together.

There is no compatibility adapter from a serialized privileged object. During
migration, lifecycle-dependent builds remain disabled until the atomic path is
complete. Ordinary TOBJ v8 builds can proceed independently after step 1.

## 20. Negative and adversarial tests

The required suite includes at least these exact cases:

1. Ordinary TOBJ defines each current reserved name and the stale
   `__tetra_memrt_lifecycle_storage_v1` name in each section.
2. Ordinary TOBJ references each reserved name with every relocation kind,
   including a direct call to the private freeze helper.
3. Reserved spelling appears through import, export, weak alias, or string tail.
4. Invalid UTF-8, embedded NUL, and trailing bytes.
5. A valid Unicode lookalike stays an ordinary distinct symbol and never grants
   lifecycle privilege.
6. Copied trusted module name, role, requirement bits, and exact object bytes.
7. Forged serialized `trusted` flag in an extended or future-version object.
8. Correct bytes but no exact role permit, or a permit from another invocation.
9. By-value/cross-role/cross-invocation permit, reused/revoked permit, or
   duplicate/cross-unit placement attempts.
10. Producer retains and mutates its slice after the linker-owned deep copy.
11. One-bit Code, RData, Data, table, declaration, target-row, or wire mutation.
12. Missing, extra, duplicate, reordered, or stale embedded declaration slice.
13. Trusted table adds a row or changes the precomputed capability union.
14. Missing pre-LTO root or a root stripped before trusted-unit placement.
15. Trusted ordinary target resolves to user, import, callback, weak, or stale
    same-name provenance.
16. Unnamed trusted relocation or forbidden relocation/use-mask combination.
17. Missing, extra, duplicate, reordered, overlapping, or aliased site.
18. Site target offset, access class or access extent changed while still inside
    the target's logical or page bound.
19. Placeholder nonzero before patching.
20. LEA template mutation, wrong instruction boundary, or decoder disagreement.
21. Patch points at an immediate/data field rather than the LEA displacement.
22. Tainted `r11` copy, store, return, call argument, branch use, or range escape.
23. A one-byte load/store crossing a target end or overflowing offset-plus-width.
24. Signed displacement lower-bound, upper-bound, and one-byte overflow cases.
25. An implementation that applies `-4` twice.
26. Stale, duplicate, zero-entry Linux, or positive non-Linux manifest.
27. Manifest byte, header, reserved byte, count, extent, or trailing mutation.
28. Environment or command-line attempt to replace the embedded manifest.
29. External-module producer dependency or changed source during closure hashing.
30. Trusted-unit serialization, cache store, cache replay, or remote-cache load.
31. Cache key omits RTM, producer, TOBJ, schema, target, or transform digest.
32. Lifecycle release link uses cache code without current-run regeneration.
33. LTO or relaxation before authentication changes a byte and lacks new RTM.
34. Any transform after authentication or after site injection.
35. Extra GOT, PLT, dynsym, export, copy relocation, weak alias, or ICF alias.
36. Writable profile/configuration alias or executable lifecycle mapping.
37. Wrong RData/NOBITS size, nonzero NOBITS file bytes, shared page, overlap,
    wrong tail length, or readable/writable tail access.
38. Wasm lifecycle global, memory extent, helper, import/export, data segment,
    privileged site, or Host API.
39. macOS/Windows lifecycle symbol, helper, relocation, privileged site,
    section, import, or export.
40. Evidence from a different commit, manifest, output, target, profile, or union.
41. Evidence with a duplicate/undeclared key, non-canonical order, uppercase hash,
    or tail.
42. Dirty-worktree evidence presented as release promotion evidence.
43. Missing, duplicate, indirect, ordinary-relocation, wrong-entry or wrong-Code-
    offset freeze-helper call instead of one coordinator `CallRel32`.
44. Provider or coordinator uses an unlisted target/offset/extent/access-class
    tuple, or class ownership is swapped between roles.
45. Plan index is unbounded, exceeds 4,103, uses a stride other than 128, or a
    tainted address escapes its recognized affine loop.
46. Control, evidence or plan is protected partially, with a rounded-down
    extent, with flags other than `PROT_READ`, through an alias, or without
    status checking.
47. Any control, evidence or plan write after whole-VMA seal, writable reopen,
    second seal, or post-seal writable mapping alias.
48. A memory access touches evidence bytes 1,344..4,095 or PlanV5 bytes
    525,376..528,383; the VMA-seal syscall may name those pages but never read or
    write their tails.
49. Configuration-v3 has a writable copy, stale digest, wrong field boundary,
    or runtime writer.
50. Lifecycle NOBITS extents overlap each other, another mapping, trusted Code,
    RData, ordinary Data, or an external-owner VMA.
51. Receipt sink is path-backed, has wrong UID/mode/open flags/link count,
    lacks `MFD_CLOEXEC|MFD_ALLOW_SEALING`, has nonzero initial size/seals,
    crosses before the external trace receipt, is absent from the post-receipt
    capability binding, conflates `F_GETFD` with `F_GETFL`, or changes identity.
52. Receipt `pwrite`/`pread` is partial or no-progress, exceeds eight `EINTR`
    retries, resets the absolute deadline, observes expiry/backward clock,
    omits one final memfd seal, writes under `DISABLED`, or promotes the sealed
    memfd without `RawEvidenceCaptureReceiptV1` and domain verdict.
53. Any receipt field or page digest changes, logical PlanV5 digest disagrees,
    or an evidence/Plan tail byte is nonzero while the physical digest matches
    a substituted extent.
54. Controller keeps a writable raw-sink creator after candidate adoption,
    claims `dup` downgraded access, sends result/proc authority before receipt,
    reopens a different procfs inode, or leaves a source/staging alias open.
55. Child exits cleanly without the pinned stop, stops before sealed-memfd
    readback, accepts an external/wrong stop, has an extra task, reuses a PID,
    or worker/candidate omits pre-exec PDEATHSIG, post-exec PDEATH/parent/creator-
    TID recheck, exact trace receipt, kernel-owned dumpable-zero/tracer-zero or
    credential invariants.
56. Missing/duplicate/moved stop offset, wrong syscall/register dataflow,
    controller sends `SIGCONT` before sealed S replay, uses non-NULL siginfo,
    omits WSTOPPED/WCONTINUED proof, accepts non-SI_USER/wrong sender, or child
    clears r15/binding/fd before authenticated continuation.
57. Capture uses a worker thread or post-stop sibling, loses the locked creator
    OS thread, receives six/eight/reordered descriptions, changes fds 200..206,
    gives worker open/signal/write/trace/exec/network authority, polls without
    timerfd, rearms the deadline, or fails to kill, join and reap the cohort.
58. Runtime C/E/P addresses come from a receipt rather than authenticated ELF,
    independent maps and the delegated proc table; procdir identity escapes,
    maps/status drift, an extent is not exact `r--p`, or no-alias is claimed
    from maps or a receipt flag alone.
59. Fd 201 lacks read-only FMODE bit 30, its write probe succeeds, `pread64`
    does not perform two identical eleven-call passes, changes the exact
    22-call/1,073,152-byte total, retries `EINTR`, omits a physical tail, or
    logical Plan parsing is not independent.
60. Trace receipt, pinned-kernel dumpable/tracer clamp, procfs delegation,
    FMODE bit 30, old-mm bit 33, pidfd, timerfd, signal-info or memfd-seal probe
    is missing and the harness falls back, translates an old report or promotes.
61. Successor JSON has a missing/extra/repeated-phase key, a schema/status other
    than exact L2/S3/X3/Y2/V3, claims promotion before V3, uses decreasing or
    causally impossible time, swaps identity, or places exit/CONT in pre-CONT S3.
62. Snapshot container is not exact 3,178,496-byte `T4CSSNP1`, changes a slot,
    row, order, size, hash, zero tail or seal, retains only the first pass, or
    disagrees with S, the runtime receipt or controller readback.
63. X3 precedes clean exit or fd/revocation closure; Y2 omits TRACE, changes the
    fourteen-object/3,510,272-byte bundle, claims a verdict or self-hashes; V3
    precedes sealed Y2, mixes PASS with a non-NONE failure, authorizes external
    publication or leaks a public address/page byte.

Every negative must assert stable reason class, no output artifact, no trusted
cache entry, and no passing evidence. Mutation tests flip every binary field and
reserved byte class. Fuzzing covers manifest parsing, canonical relocation rows,
and evidence strict decoding under the declared resource limits.

## 21. Positive evidence gates

The decision is implemented only when all gates pass:

- binary schema golden encode/decode and all offset assertions;
- two clean generator runs are byte-identical;
- generated files equal a fresh generation;
- ordinary TOBJ cannot express or deserialize privilege;
- two exact permits are each consumed and placed once, then the session closes;
- private preimages remain immutable and inaccessible after their one deep copy;
- declarations are authenticated before LTO and match both trusted table images;
- all closed roots survive LTO and resolve to exact non-user provenance;
- recomputed trusted capability-union bytes equal the precomputed bytes;
- all four Linux entries authenticate and both profiles link independently;
- every data site decodes as exact LEA-r11 and its access-class taint proof has
  no escape;
- one and only one coordinator site decodes as direct `CallRel32` to the exact
  selected-provider freeze-helper Code offset;
- every site resolves its exact target, offset, class and extent;
- final Linux ELF layout proves RData `768`, NOBITS logical `527168`, NOBITS
  page extents `536576`, all exact symbols, disjoint pages and zero tails;
- runtime probes prove exact whole-VMA PlanV5, evidence and post-SEALED control
  seals, no writable alias or reopen, and no post-seal write;
- evidence-required probes produce one exact sealed-memfd 160-byte receipt,
  while DISABLED probes produce none; capture and independent domain verdict
  are both required before promotion;
- the one manifest-pinned coordinator stop is observed through pidfd with one
  candidate task, a retained locked controller creator thread, worker/candidate
  pre/post-exec PDEATH proofs, separate 512-byte trace receipts, kernel-owned
  dumpable/tracer zero and retained runtime identity;
- calibrated live capture derives addresses without the receipt, proves two
  identical `r--p` maps snapshots and extent snapshots, executes exactly 22
  first-attempt delegated-proc-mem `pread64` calls for 1,073,152 bytes under a
  preemptive absolute 30-second controller deadline;
- exact ordered fds 200..206, bit-30 read-only and bit-33 revocation proofs,
  256-byte start record, 3,178,496-byte container, terminal close proof and
  sealed S3 replay precede continuation;
- exact NULL-info pidfd CONT, WSTOPPED/WCONTINUED observations and child
  SI_USER/controller-identity wait precede receipt close, identity revoke and
  clean exit without trace or dumpability mutation;
- canonical mode-0600 S3/X3/Y2/V3 receipts atomically retain exact attempt,
  executable, RTM, source/toolchain, trace/fd/read/close/hash and exit bindings
  without public runtime addresses;
- four denial targets contain exact 192-byte zero-entry manifests;
- the canonical TOBJ contract has the same-commit Wasm denial rule;
- cache replay and LTO mutation tests fail closed;
- lifecycle release evidence regenerates all ordinary machine code from source;
- all adversarial cases in section 20 pass;
- inventory and both profile evidence files canonicalize and match output;
- release evidence is from the same clean commit and same manifest digest;
- `go test ./compiler/internal/runtimeobjecttrust/...` passes;
- focused linker, cache, TOBJ, native-output, and Wasm tests pass;
- repository `verify-docs`, `validate-manifest`, line-length, and diff checks pass.

## 22. Invalidation and change control

Evidence and generated manifests are invalid after any change to:

- TOBJ wire grammar, parser, writer, version, or ordinary relocation semantics;
- Code, RData, Data, object-table-image, or section merge rules;
- runtime producer source, generator version, compiler version, or role/profile;
- any trusted-unit byte, count, module identity, or privileged site;
- lifecycle symbol, layout, target offset, access class/extent, seal permission,
  relocation formula, page size, or output format;
- LTO, ICF, relaxation, transform order, cache key, or cache parser;
- target capability, loader, linker, validator, JSON schema, or canonicalization;
- control-seal receipt field, memfd identity/seal protocol, snapshot/capture
  receipt, snapshot-container byte, or promotion-domain transaction;
- evidence stop offset/dataflow, pidfd/PDEATHSIG lifecycle, maps/address
  derivation, locked creator thread, trace receipt/kernel dumpable ownership,
  post-receipt capability envelope, proc fd/start/seccomp profile, FMODE/old-mm
  bits, `pread64` chunk plan, descriptor closure, timerfd deadline, CONT signal
  domain, capture calibration, raw retention or clean-exit binding;
- toolchain contract, object-contract registry schema, or manifest ABI;
- security boundary, origin construction API, or supply-chain trust root.

Invalidation deletes no historical artifact. It marks the artifact stale and
requires a new non-destructive versioned generation. Old evidence remains
archived with its digest but cannot satisfy a current gate.

Changing an implementation without changing emitted bytes still invalidates the
producer-set digest and review. Changing a site or binary field requires at
least RTM ABI v2 if a v1 parser would otherwise assign different semantics.

Required change review consists of two independent swarm reviewers: one for
compiler/linker/cache integrity and one for Memory/security/output integrity.
Agent IDs and structured findings are evidence, not human signatures.

## 23. Privacy and logging

Runtime trust evidence may contain repository-relative paths, public module
names, versions, counts, target names, reason codes, and SHA-256 digests. It must
not contain absolute paths, usernames, hostnames, environment values, source
contents, trusted object bytes, executable bytes, credentials, signing keys,
tokens, memory addresses from an executing program, or arbitrary command output.

Link diagnostics redact host paths and emit one stable RTM reason. Debug dumps
of trusted units are forbidden. A developer-only hash trace can list field
labels and digests but no preimage bytes, and it cannot be enabled in release
builds.

The terminal binary receipt, snapshot container and snapshot/capture JSON are
local mode-0600 raw
evidence because they contain runtime addresses/process identity. Public
promotion retains only attempt/executable/toolchain, raw/capture/verdict/exit
digests and PASS; it excludes pid, pidfd, inode, maps, runtime bases, page bytes
and raw receipt fields.

## 24. Rejected alternatives and shortcuts

The following are explicitly forbidden:

- trusting `__memrt` or coordinator module spelling;
- trusting a Memory requirement bit or per-object table row by itself;
- adding a serialized `trusted=true` field;
- accepting a user object because its whole-byte digest matches;
- parsing or patching a producer-owned aliased slice;
- reusing a role permit or placing one trusted unit twice;
- loading the RTM from the working directory, cache, registry, or environment;
- signing runtime objects with an online key embedded in the compiler;
- injecting before LTO and hoping a post-link hash detects semantic drift;
- broad target-size relocation authorization without an exact
  target/offset/access-class/extent tuple;
- a linker relocation that chooses a target offset not present in a site row;
- an ordinary trusted relocation to a user/import/callback or unnamed target;
- patching bytes without exact LEA decoding and lifecycle-base taint proof;
- GOT, PLT, copy relocation, export, interposition, weak, or ICF aliases;
- an ordinary or closed-target-row call to the private freeze helper;
- one combined writable lifecycle storage region, a compatibility alias for
  the stale storage-v1 name, or a partial evidence/plan protection;
- treating JSON evidence, a template, or a historical report as authorization;
- a Wasm Host promise without a machine-checkable loader and access proof;
- silently replacing a denied lifecycle feature with a sequential implementation.

## 25. Residual risks and nonclaims

This architecture trusts the compiler executable, its Go runtime, and the build
host process against in-process code injection. It does not resist an attacker
who can replace the compiler binary, patch its memory, or compromise the OS.
Those are supply-chain and host-integrity boundaries.

SHA-256 collision resistance is assumed. No keyed authenticity is claimed for
the manifest; immutability comes from embedding it in the signed/reproducible
toolchain and matching exact current-run facts.

The denial manifests intentionally do not claim full Memory Runtime lifecycle
support on macOS, Windows, or Wasm. They do claim deterministic rejection and
absence of privileged output. Adding support requires a new reviewed target
profile, not a user decision.

## 26. Reviewer findings and adjudication

Independent reviewer packet `/root/actor_contract_consistency_review` required:

- exact whole-byte and site binding;
- post-LTO injection;
- nonnegative wire addends with one implicit `+4` rule;
- no alias, GOT, PLT, export, or broad range;
- target-specific output evidence;
- cache replay, mutation, and Wasm Host negatives.

All are accepted in sections 7 through 21.

Independent reviewer packet `/root/memory_digest_cascade_review` required:

- privilege absent from serialized TOBJ;
- a typed in-memory origin and hash-once/parse-same-buffer rule;
- trusted units excluded from user caches, LTO, ICF, and merge transforms;
- manifest digest in cache identity;
- exact one role/profile entry and final ELF inspection;
- fail-closed Wasm/non-Linux boundary.

All are accepted. Its suggestion to rely only on exact bytes was strengthened:
exact bytes are necessary but not sufficient; the sealed invocation origin is
also mandatory.

The focused rebuttal round then identified producer-slice aliasing, permit reuse,
trusted-to-user relocation, pre-LTO root loss, instruction-operand ambiguity,
underframed producer closure, capability-union expansion, and the positive Wasm
row in the upstream object contract. The adjudication accepted every finding:
private preimage copies, two atomic single-use permits, closed target rows,
pre-LTO declarations, one exact LEA-r11 template plus taint proof, framed source
closure, byte-equal union recomputation, and a same-commit Wasm denial cascade
are now normative. The reviews are identified by agent paths above and are not
human signatures.

No reviewer proposed repository evidence supporting name- or bit-based trust.
The final adjudication selected alternative A under the required safety-first
ordering.

## 27. Source digests

These digests identify the exact source bytes inspected for this decision:

- `compiler/internal/format/tobj/object.go`:
  `b159050fc5955ef638a0e7aeae7bef71f621468d802503fa0dcf41fc5b432317`;
- `compiler/internal/linker/linkcore/linkcore.go`:
  `7a7079a477f2c6452b7ba8f3dd88e33eeae4bd3225bb6ad1d7c420d42b370693`;
- `compiler/internal/cache/cache.go`:
  `f891986f65ac5f85de72ec59411d85de8e5650db0d4274b07f9da17aa71b57eb`;
- `compiler/internal/cache/lto_summary.go`:
  `764923b349ed3806f9519e1a7126b362fc9dbff48090f723b4a2748700e11af3`;
- `compiler/internal/buildruntime/runtime_object_plan.go`:
  `51858f880fe4c44004cacb995941107658a29c553eed2a91bc968eae974c870e`;
- `docs/architecture/object_contract_digest_table_v1.md`:
  `46fcb7f01b9344943f25b7a506ea86cc941cadc0ce4891780db8720fc144ee31`;
- `docs/architecture/execution_kernel_memrt_binding_v1.md`:
  `4c21c4eca584caa3eea47e0884526148a5cbdde02db295c164d4577c9390f64e`;
- `docs/architecture/execution_kernel_v1.md`:
  `430e93ad6b7ac0a928309795b42e0d47a184573d9f23d939643d3b7813d2f7fe`.

A digest change does not automatically reverse the decision. It invalidates the
review until the new source is compared with every invariant in this contract.

## 28. Canonical contract preimage

The following LF-terminated bytes, excluding Markdown fences, are the canonical
RTM v1 schema preimage. Every line is ASCII.

```text
schema=tetra.runtime-object-trust-manifest.v1
status=DECIDED
decision_id=TD-003-RTM
target_positive=linux-x64-elf64-sysv
target_denial=macos-x64,windows-x64,wasm32-wasi,wasm32-web
privileged_action_scope=linux-x64_only
denial_targets=no_lifecycle_profile_configuration_authority_mutable_evidence_plan_helper_or_sites
trust=marker_two_single_use_role_permits_exact_manifest_declarations_and_sites
origin_scope=one_link_invocation
origin_marker=one_byte_value1_exact_live_pointer_no_zero_size_coalescing
origin_registry=OPEN1_to_CLOSED2_once_no_reopen
origin_cardinality=one_provider_one_coordinator_same_profile
permit_representation=exact_invocation_slot_pointer_noCopy_atomic_u32
permit_state=NEW1_to_CONSUMED2_or_REVOKED3_exact_CAS
unit_placement=UNPLACED1_to_PLACED2_exact_CAS
session_close=after_exact_two_permits_consumed_and_two_units_placed
ordinary_tobj=never_privileged
ordinary_reserved_names=current_seven_plus_stale_lifecycle_storage_v1_reject_every_namespace
stale_reserved_name=__tetra_memrt_lifecycle_storage_v1_no_alias_migration_or_output
deserialization=never_creates_origin
producer_buffer=untrusted_aliasable_input
private_preimage=one_deep_copy_linker_owned_immutable_never_exposed
output_buffer=distinct_linker_owned_mutable_then_sealed
pipeline_1=parse_ordinary_and_select_two_embedded_declarations
pipeline_2=declarations_feed_requirement_LFP_and_pre_LTO_roots
pipeline_3=compute_capability_union_then_ordinary_LTO_dead_strip_and_freeze
pipeline_4=generate_copy_authenticate_two_trusted_preimages_post_LTO
pipeline_5=require_trusted_tables_subset_and_recomputed_union_byte_equal
pipeline_6=place_once_resolve_closed_targets_inject_exact_sites_and_attest
hash=sha256
endian=little
registry_schema_marker=tetra.tobj.object-contract-registry-schema.v1
registry_schema_digest=leaf_no_program_rows_no_capability_union
object_table_image_digest=sha256_exact_per_object_literal_table_bytes
capability_union_digest=sha256_exact_final_closed_union_bytes
cycle_rule=union_digest_never_embedded_in_its_own_row
manifest_header=bytes192_align8
manifest_entry=bytes448_align8_count0to4
manifest_site=bytes112_align8_count0to256
manifest_site_grant=target_kind_target_offset_access_class_access_bytes_exact
manifest_size=192_plus_entry_count_times448_plus_site_count_times112
manifest_max_bytes=30656
manifest_digest=sha256_exact_manifest_bytes_not_self_embedded
rtm_architecture_contract_digest=sha256_exact_this_canonical_preimage
manifest_declarations=exact_embedded_slice_and_digest_per_entry
entry_order=role_profile_unsigned_module_bytes
site_order=entry_index_site_ordinal
role=1_MEMRT_PROVIDER
role=2_LIFECYCLE_COORDINATOR
profile=1_STANDALONE
profile=2_KERNEL_COMBINED
linux_entries=exact_cartesian_product_two_roles_two_profiles
selected_entries=exact_two_same_profile
module_1=__memrt
module_2=__tetra_lifecycle_coordinator
wire=canonical_tobj_v8_copy_once_hash_and_parse_same_private_preimage
wire_digest=sha256_exact_header_sections_tables_relocs_and_eof
section_digest=sha256_exact_Code_RData_Data_each
table_digest=sha256_exact_object_table_image_bytes
ordinary_reloc_row=bytes64_writer_order_no_overlap
ordinary_reloc_digest=domain_count_and_exact_rows
trusted_reloc_kinds=1_CallRel32_7_RDataDisp32_8_DataDisp32_only
trusted_reloc_target=nonempty_exact_name_required
closed_target_row=bytes144_count0to64
closed_target_namespace=local_same_unit_other_selected_role_linker_synth_closed
closed_target_forbidden=user_import_callback_dynamic_weak_ordinary_object
closed_target_mask=bit_kind_minus1_only_bits0_6_7
closed_target_use=kind1_CALL1_kind7_or8_DATA4
declaration=role_profile_target_generator_requirements_table_and_closed_targets
declaration_max_bytes=11866
privileged_site_digest=domain_count_and_exact_rows
privileged_site_source=Code
privileged_site_patch=1_X64_LEA_R11_RIPREL32_or_2_X64_CALL_REL32_width4_expected_u32_zero
instruction_template_lea=4c8d1d00000000
instruction_template_lea_sha256=4f9adc7ef140a4ff67d0e1cd7a18a0c82fa45bd2468957db3acb15554bc03f37
instruction_template_call=e800000000
instruction_template_call_sha256=91f6ab5c631195ee143513d3fd66fd121ad6cab4e9e9c90b1436207eca06cbb6
instruction_decoder=exact_one_LEA_r11_RIPrel_disp32_at3_or_direct_CALL_rel32_at1
privileged_target=1_profile_2_configuration_3_authority_4_mutable_5_evidence_6_plan_7_freeze_helper_Code
privileged_target_names=__tetra_memrt_lifecycle_profile_v1,__tetra_memrt_teardown_configuration_v3,__tetra_memrt_lifecycle_authority_v1,__tetra_memrt_lifecycle_mutable_v2,__tetra_memrt_lifecycle_evidence_v1,__tetra_memrt_teardown_plan_v5,__tetra_memrt_freeze_teardown_plan_v5
privileged_grant=exact_target_offset_access_class_access_bytes_not_target_size_range
access_class=1_immutable_field_read_2_immutable_hash_read_3_authority_field_atomic
access_class=4_mutable_bootstrap_rw_5_mutable_manifest_rw_6_mutable_manifest_digest_rw
access_class=7_evidence_record_rw_8_plan_build_rw_9_sealed_content_hash_read
access_class=10_whole_VMA_mprotect_read_11_freeze_transaction_call
profile_field_tuples=0_4,4_4,8_4,12_4,16_32,48_32,80_32,112_32,144_32,176_32,208_4,212_4,216_32,248_8
configuration_field_tuples=0_4,4_4,8_4,12_4,16_32,48_32,80_32,112_32,144_32,176_32,208_32,240_32,272_32,304_32,336_32,368_32,400_32,432_4,436_4,440_4,444_4,448_4,452_4,456_4,460_4,464_8,472_8,480_8,488_8,496_8,504_8
authority_atomic_tuples=0_8,192_8
authority_single_writer_tuples=8_8,16_8,24_4,28_4,32_8,40_8,48_32,80_32,112_32,144_32,176_4,180_4,184_4,188_4,200_4,204_4,208_8,216_4,220_4,224_8,232_8,240_4
fixed_access_tuples=mutable_0_192_0_160_160_32|evidence_0_128_128_832_960_384|plan_0_525376|hash_control_0_4096_evidence_0_1344_or4096_plan_0_525376_or528384|seal_control_0_4096_evidence_0_4096_plan_0_528384
taint=r11_typed_target_offset_extent_class_no_memory_return_callback_indirect_or_ordinary_call_escape
taint_plan=checked_affine_base_plus_zero_extended_index_times128_plus_field_index_less_than4104
taint_seal=inline_raw_mprotect_exact_base_page_extent_PROT_READ_only_no_tail_memory_access
freeze_helper=hidden_linker_symbol_at_manifest_pinned_selected_provider_Code_offset
freeze_helper_call=exact_one_selected_coordinator_CallRel32_no_ordinary_or_closed_target_relocation
freeze_helper_call_abi=SysV_no_arguments_rax_packed_MemrtStatusV2_exact_QUIESCING_COORDINATOR1
native_formula=value_equals_S_plus_A_minus_parenthesized_P_plus_4
native_intermediate=checked_signed128
native_result=checked_signed32_little_endian
aliases=forbid_GOT_PLT_dynsym_export_copy_interpose_weak_ICF
linux_profile=RData256_align64_R_nonwritable_nonexec
linux_configuration=RData512_align64_R_nonwritable_nonexec_sha256_exact512
linux_rdata_total=768
linux_control=authority256_plus_mutable192_logical448_page4096_tail3648_RW_NX_then_whole_VMA_R_NX_immediately_after_SEALED
linux_evidence=logical1344_page4096_tail2752_RW_NX_then_whole_VMA_R_NX_before_FROZEN
linux_plan=PlanV5_logical525376_page528384_tail3008_RW_NX_then_whole_VMA_R_NX_before_helper_OK
linux_nobits_total=logical527168_pageextents536576_SHT_NOBITS_filesz0
linux_tail=no_symbol_reloc_memory_access_alias_overlap_or_permission_reopen
lifecycle_order_1=ACTIVE_final_trim_then_directory_QUIESCING
lifecycle_order_2=one_private_freeze_call_build_hash_seal_and_rehash_Memory_only_PlanV5_then_receipt
lifecycle_order_3=protected_scans_then_FreezeSet_then_ExternalPlan_then_whole_evidence_seal_then_FROZEN
lifecycle_order_4=post_root_external_teardown_EVIDENCE_then_SEALED_then_whole_control_page_seal_rehash_then_DISABLED_revoke_or_REQUIRED_receipt_stop_capture_authenticated_CONT_then_revoke
control_seal_receipt=MemrtControlSealReceiptV1_bytes160_align8_abi1_generation1_root1_terminal_control_SEALED_NONE1_flags15
control_seal_receipt_layout=abi1_u32_at0_bytes160_u32_at4_lifecycle_generation1_u64_at8_root_generation1_u64_at16_terminal_control_u64_at24_control_base_u64_at32_extent4096_u64_at40_flags15_u32_at48_reserved0_u32_at52_sequence_even_u64_at56_control_digest32_at64_evidence_digest32_at96_plan_page_extent_digest32_at128
control_seal_hashes=control_exact4096_evidence_exact4096_plan_page_extent_exact528384_post_R_NX_including_zero_tails
control_seal_sink=evidence_required_only_launch_bound_current_UID0600_MFD_CLOEXEC_ALLOW_SEALING_O_RDWR_nlink0_size0_seals0_created_before_worker_memrt_ABI_external
control_seal_ingress=protected_exec_image_plus_distinct_fd3_bootstrap_only_through_workload|trace_receipts_authorize_future_release_only|after_SEALED_rehash_exact_CaptureReadyV1_zero_rights_then_9row_capability_envelope|candidate_private_fd199_EBADF_before_PREPARE_and_dup3|no_proc_sink_result_authority_before_Ready
control_seal_lifetime=one_lifecycle_FD_credit_private199_outside_ordinary_registry_retain_r15_WorkerLocal_WorkerBinding_main_handle_through_authenticated_CONT
control_seal_write=refstat_identity_exact_pwrite160_offset0_EINTR_max8_each_rechecks_existing_absolute30s_CLOCK_MONOTONIC_no_reset_size160_add_WRITE_GROW_SHRINK_SEAL_exact_pread_rehash
control_seal_disabled=ordinary_launch_writes_nothing_and_is_nonpromotable
control_seal_failure=partial_no_progress_error_ninth_EINTR_digest_seal_or_identity_mismatch_fatal70
control_seal_stop=evidence_required_one_manifest_pinned_self_tgkill_SIGSTOP_after_sealed_memfd_readback_before_identity_revoke_one_task_SIGCONT_blocked_excluded_signalfd
capture_parent=controller_lock_one_creator_OS_thread_before_worker_and_candidate_through_both_reap_no_creator_exit_unlock_or_delegation
capture_pdeath=worker_and_candidate_postfork_preexec_PR_SET_PDEATHSIG_SIGKILL_parent_PID_start_creatorTID_check_post_nonsetid_exec_PR_GET_PDEATHSIG9_and_repeat_no_credentials_transition
capture_worker=prelaunch_exact_one_process_before_candidate_image_plus_bootstrap_only_then_external_trace_receipt512_kernel_dumpable0_tracer0_no_userspace_trace_or_dumpability_mutation
capture_ready=CaptureReadyV1_bytes512_LE_fd3_one_seqpacket_no_rights_one_kernel_validated_candidate_credential_after_SEALED_rehash_before_sink|magic_T4CSRDY1_abi1_flags0x1f_task1_sequence1|attempt_generation_candidate_controller_trace_contract_control_evidence_plan_terminal_sinkPolicy_callsite_digests|root_lifecycle_generations_sequence_memrtDeadline_bases_extents4096_4096_528384|reservedZero16|digest_domain_tetra.control-seal.capture-ready.v1_NUL
capture_capability_envelope=ControlSealBootstrapCapabilityEnvelopeV1_bytes2048_LE_header512_rows9x128_zeroTail384|candidate_rows_sink198_procdir197_directSend196|worker_rows_sinkReader192_ELF193_contract194_snapshotWriter197_receiptWriter198_directRecv199|candidate_private199_reserved_EBADF|PREPARE_both_ACK_both_COMMIT_both|terminalDeadline_equals_Ready|no_use_before_COMMIT
capture_worker_fds=post_Ready_envelope_result_authorities_then_direct_credentialled_ordered_proc_transfer_stage256to262_to_200_procdir_201_mem_202_mapsA_203_mapsB_204_stat_205_statusA_206_statusB_all_CLOEXEC_exact_identity_no_source_or_staging_alias
capture_worker_start=CaptureWorkerStartV3_bytes512_LE_worker_fd3_one_PASSCRED_seqpacket_zero_rights_after_COMMIT_procACK_receiptSeal_WSTOPPED|magic_T4CSACT3_abi3_flags0x0f_proc7_passes2_reads11|attempt_generation_candidate_worker_controller_trace_envelope_commit_procBinding_transfer_ACK_stop_contract_snapshot_digests|captureDeadline_sequence1_reservedZero16|close_fd3_before_first_pread|digest_domain_tetra.control-seal.capture-worker-start.v3_NUL
capture_controller=initial_waitid_PIDFD_WSTOPPED_WNOWAIT_then_distinct_absolute30s_CLOCK_MONOTONIC_timerfd_owns_both_pidfds_and_all_CONT_KILL_authority_expiry_kills_joins_reaps_both
capture_worker_seccomp=C6_W2_32object_v2_exact9_messages_22_unique_fd201_pread64_no_cross_process_memory_syscall_no_open_after_adoption_no_write_trace_signal_exec_network_or_process_creation
capture_worker_maps=delegated_fds202_203_two_independent_maps_RDONLY_CLOEXEC_each_at_most1MiB_plus_status205_206_and_stat204_identity_checks
capture_maps=two_complete_byte_identical_snapshots_exact_three_private_R_NX_nonoverlapping_extents
capture_reads=pread64_fd201_only_FMODE30_oldmm_bit33_each_chunk_two_identical_passes_each_control4096_evidence4096_plan_eight65536_plus_one4096_exact11_success_and_attempt_calls_536576_bytes_per_pass_exact22_1073152_total_no_retry_EINTR_short_zero_fault_terminal
capture_snapshot_container=T4CSSNP1_bytes3178496_header4096_maps1_at4096_slot1048576_maps2_at1052672_slot1048576_rawreceipt_at2101248_slot4096_logical160_C1_2105344_E1_2109440_P1_2113536_C2_2641920_E2_2646016_P2_2650112_end3178496_all_tails_zero_four_seals_readback
capture_snapshot_header=magic8_abi1_header4096_container3178496_count9_index64_attempt32_generation32_startDigest32_contractDigest32_candidateDigest32_reserved64_then9_rows_kind_flags0_offset_slot_logical_digest32_then_zero_to4095
capture_snapshot_receipt=S3_tetra.v1.control-seal-snapshot-receipt.v3_status_SNAPSHOT_CAPTURED_AND_PROC_FDS_CLOSED_promotion_false_closed_all_required_JCS_worker_produced_preCONT_controller_replayed
capture_snapshot_keys=bind_C3_TRACE_L2_candidate_worker_stop_procBinding_transfer_ACK_fdTable_readCallsite_FMODE30_readOnly_EBADF_noChange_oldmm33_mapsA_mapsB_statusA_statusB_stat_mappingSet_pread2_22_22_1073152_noRetry_C1_C2_E1_E2_P1_P2_planLogical_planCount_planSerialized_tailZero_noAlias_candidateSourceClosed_workerTargetClosed_noLiveProc_closeProof_deadline_times_promotionFalse
capture_plan_serialization=entry_count2to4104|serialized_bytes_exact64_plus_entry_count_times128_range320to525376|logical_sha256_exact525376_including_zero_unused_rows|physical_pass_sha256_exact528384_including_zero_tail3008
capture_cont=initial_WSTOPPED_WNOWAIT_nonconsuming|precheck_WSTOPPED_WNOHANG_WNOWAIT_procT_no_WCONTINUED_or_EXITED|consume_identical_stop_exact_once_WSTOPPED_WNOHANG|then_pidfd_send_signal_SIGCONT_NULL_flags0_then_WCONTINUED_or_EXITED|child_zero_timeout_rt_sigtimedwait_SIGCONT_SI_USER_controllerPID_UID_then_verify_kernel_dumpable0_tracer0_close_receipt_identity_revoke_no_trace_mutation
capture_receipt=X3_tetra.v1.control-seal-capture-receipt.v3_status_CAPTURE_CLOSED_NONPROMOTABLE_PENDING_VERDICT_promotion_false_consumes_TRACE_L2_S3_E_worker_exit_CONT_close_oldmm_and_container_replay_never_PASS
capture_receipt_keys=closed_all_required_bind_C3_TRACE_L2_S3_E_workerExit_deadline_CONT_candidateExit_sourceAndWorkerFdClosure_closeProof_oldmmReplay_noLiveProc_containerAndReceiptReplay_promotionFalse
capture_digest_domains=exact_tetra.control-seal.sigcont-sender.v1_NUL_tetra.control-seal.worker-exit.v1_NUL_tetra.control-seal.sigcont-observation.v1_NUL_preimages_in_section14.4_no_X3_self_input
capture_commands=tetra-control-seal-capture-v3_contractFD3_traceReceiptFD4_outputFD5_then_tetra-control-seal-verify-v3_rawEvidenceFD3_verdictFD4_no_path_surplus_or_old_schema
capture_candidate_exec=protected_exec_from_immutable_image_closure_plus_bootstrap_only_no_sensitive_pre_receipt_fd_or_path_reopen
control_seal_promotion=M_S3_X3_Y2_raw_restricted_nonpromotable_Y2_seals_TRACE_L2_M_S3_E_X3_and_raw_bundle_then_V3_independently_consumes_Y2_RTM_callsite_seccomp_PASS_NONE_technicalTrue_externalPublicationFalse_public_direct_only_redacted_Y2_V3
control_seal_no_alias=flag_claim_only_requires_same_commit_RTM_exact_sites_closed_callsite_ELF_VMA_map_and_memfd_seal_proofs
terminal_evidence_DAG=C3_to_TRACE_to_L2_to_M_to_S3_to_E_to_X3_to_Y2_to_V3|X3_consumes_TRACE_L2_S3_E_and_container_replay|Y2_seals14object_bundle_and_no_verdict|V3_consumes_Y2_RTM_callsite_seccomp|public_only_Y2_V3|no_backedge
memory_shutdown=one_post_FROZEN_call_no_BUSY_no_resume_until_ROOT_GONE_or_fatal
cache=never_trusted_key_binds_RTM_TOBJ_registry_producers_target_transform
release_code_provenance=current_run_source_regeneration_byte_match
release_raw_TOBJ_inline_assembly_FFI=forbidden_for_lifecycle_enabled_binary
lto=ordinary_only_complete_before_origin
post_auth_transform=forbidden
producer_closure=main_module_only_plus_GOROOT_bound_by_distribution_digest
producer_closure_external_dependency=reject
producer_source_count=1_to_4096_preimage_at_most_32MiB
toolchain_manifest_source=compiled_bytes_no_path_env_network_override
macos_windows=denial_manifest_no_lifecycle_output
wasm=denial_manifest_no_region_address_import_export_or_Host_API
failure=fatal_link_no_output_no_passing_evidence_no_fallback
inventory=canonical_deterministic_JSON_no_timestamp
evidence=canonical_strict_two_profile_JSON_current_run_non_authorizing
evidence_proof=declarations_closed_target_resolutions_sites_union_and_output
evidence_origin=two_permits_consumed_two_units_placed_registry_CLOSED
change_control=new_manifest_and_two_independent_swarm_reviews
decision_authority=user-delegated_autonomous_technical_adjudication
```
<!-- TETRA-AUTHORITY-DIGEST-V1
entry_id=b9293921b4c48dc47c581aa5e2229309403425b4ecb7b9ccecfe1ea39f085adb
payload_sha256=1f18f8351d49e1c841caf6870d605901365b9eb215a5029f9c69730795d39333
-->

RTM v1 architecture contract SHA-256:
`1f18f8351d49e1c841caf6870d605901365b9eb215a5029f9c69730795d39333`.

The architecture-review gate recomputes this value independently before
generation. It never accepts a value copied from historical evidence.

## 29. Final decision

`TD-003-RTM` is `DECIDED`.

The linker shall use alternative A exactly as specified. No implementation
agent chooses a trust mechanism, privileged object format, relocation formula,
cache/LTO order, target fallback, manifest source, or evidence schema. Any
departure requires versioned change control and a new autonomous technical
adjudication; it is not an implementation-time option.

## 30. Security-authority projection

The graph projection intentionally owns only TOBJ v8 trust grammar, origin
capability, privileged site classes and patch mechanism. Kernel lifecycle and
control-seal topology are downstream authorities.

<!-- BEGIN RUNTIME_OBJECT_TRUST_SECURITY_V1 -->
```text
schema=tetra.security.runtime-object-trust.v1
decision=TD-003-RTM
implementation_owner=V1-032R
target=linux-x64-elf64-sysv
object_format=TOBJ_V8
ordinary_object_privilege=FORBIDDEN
origin=ONE_LINK_INVOCATION_SEALED_SINGLE_USE
permits=EXACTLY_TWO_ROLE_PROFILE_PERMITS_SINGLE_USE_CAS
roles=MEMRT_PROVIDER,LIFECYCLE_COORDINATOR
profiles=STANDALONE,KERNEL_COMBINED
private_preimage=DEEP_COPY_HASH_ONCE_PARSE_SAME_BYTES
trusted_pipeline=POST_LTO_NO_ICF_NO_MERGE_NO_USER_CACHE
manifest=HEADER192_ENTRY448_SITE112_MAX30656
site_classes=EXACT_CLOSED_PRIVILEGED_PATCH_SITES
relocations=EXACT_SITE_TARGET_ACCESS_CLASS_AND_BYTES
patching=RESOLVE_CLOSED_TARGETS_INJECT_ONCE_ATTEST_FINAL_ELF
denial_targets=MACOS_WINDOWS_WASM_NO_PRIVILEGED_OUTPUT
fallback=FORBIDDEN
```
<!-- END RUNTIME_OBJECT_TRUST_SECURITY_V1 -->
<!-- TETRA-AUTHORITY-DIGEST-V1
entry_id=5d928f50420a1c0326dee16d1c0c307f5ebcd880dafe8a2581923f577d8e6ce1
payload_sha256=d922e050b19b0400fc03592b3410312c67fe4971df665d0f6d89940ea9f2dc26
-->

The exact inner UTF-8/LF bytes with one final LF form this projection.
