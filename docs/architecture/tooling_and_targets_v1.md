# Tetra Tooling and Target Contract v1

> Some documents that this record names left the repository.
> See [how to read them](../spec/policy/reference_names.md#removed-documents).

Status: `DECIDED`

Decision ID: `TD-006`

Decision authority: `user-delegated autonomous technical adjudication by
GPT-5.6 Sol Ultra`.

This contract freezes the v1 target axes, CLI structured output, LSP baseline,
local Eco boundary, stdlib classification and self-host nonclaim. It replaces
the ambiguous single target status but does not claim the implementation is
already present.

## 1. Provenance

Decision source: branch `main`, commit
`72d0c0f6646b8c0e08b45cac2852f735ffd28a09`, dirty worktree recorded by the
roadmap workflow.

- `compiler/target/target.go`:
  `6d23346da0a10730cfe03f3a3472a1542af843e6f2df68b79e892f3b984a8878`.
- `tools/internal/repocmd/validate-targets/main.go`:
  `4905ca0d87ec812917cafebd376044c47b6a741698f26b02dd5053e66e3d1efd`.
- `docs/generated/manifest.json`:
  `dbe949c17a45fa7617c90376178d93dfa6a4dcb7ae63331cfe10a7e7d173942a`.
- `docs/generated/v1_0/targets.json`:
  `641d8d5a46e4abe2344a68b9c34979894c4049b696e9ca989e8d0e6d61090d25`.
- `docs/generated/v1_0/manifest.json`:
  `0a2f24e0741aee2b9db5f1a4e57be0fbf81a6495191908f78d4348f6cbe56954`.
- `cli/internal/cmd/tetra_lsp_smoke.go`:
  `ebe4f763e2994898f65c3c37bc73849e9e6683c3cab95e13e840a32665254040`.
- `cli/internal/cmd/tetra_eco.go`:
  `1f7ca7b480d078b017910baf17e96100e8ed5e9c63a4e67cdf49682853ebffe5`.
- `tools/internal/verifydocs/stdlib_docs.go`:
  `504a67e6142e29f37170b2578d76cbed5eaac2a4510c003251fa9fcf1b52a577`.
- `compiler/driver/selfhostgate/selfhostgate.go`:
  `6fcfba5fe8afdbd25616946f74399555f2659c300802a2cd6ebea38cde777820`.
- `docs/architecture/scalar_abi_v1.md` canonical source semantics:
  `c2b351cfd1e87f5bea6dfa312671d0a5b6fc09e0ac438df5d51d204ba5cde87e`;
  canonical Linux-x64 physical ABI:
  `8211f85401d37de51375a81e1bfcd9b936f566b25660af352f804f1e8e234521`.

Primary reviewer: `/root/p08_cli_lsp_targets`. Compiler, evidence, security and
packaging cross-review evidence is recorded in the decision ledger.

## 2. Observed contradictions

The current target enum contains only supported, build-only and planned.
Windows, macOS, WASI and Web are marked supported. Generated current and v1
manifests disagree with one another and with full-v1 A0. `validate-targets`
hardcodes the old view, so a green result proves internal consistency with the
wrong release contract.

Current LSP uses full-text sync and byte positions. Eco claims single-origin
fetch while its HTTP client permits cross-origin redirect. The stable stdlib is
described as 20 modules, inferred as 32 identities by docs, and hardcoded as 13
by a validator. The self-host gate correctly refuses a positive compiler
self-host claim.

## 3. Alternatives and matrix

Weights are semantic truth 30, A0 fidelity 25, migration safety 15,
generator/validator simplicity 15 and extensibility 15.

| Alternative | Weighted score / 5 | Disposition |
| --- | ---: | --- |
| Orthogonal versioned target axes | **4.66** | selected |
| Redefine supported as compiler emission | 3.39 | rejected |
| One composite tier per target | 3.00 | rejected |
| Capability booleans without release tiers | 3.83 | rejected |

One public status cannot represent Web UI without Linux-native runtime, or
build-only PE/Mach-O emission without runtime support. The orthogonal contract
is selected.

## 4. `tetra.targets.v2`

Canonical public tier tokens are:

- `production`;
- `build_only`;
- `runner`;
- `release_evidence_target`;
- `unsupported`.

There is no generic public `status` in v2. Every triple row contains:

```json
{
  "schema": "tetra.targets.v2",
  "triple": "windows-x64",
  "compiler_tier": "build_only",
  "execution": {
    "tier": "unsupported",
    "mode": "host_native",
    "observation": {
      "available": false,
      "reason": "not evaluated as release support"
    }
  },
  "runtime_tier": "unsupported",
  "ui_tier": "unsupported",
  "abi": {
    "name": "win64",
    "data_model": "llp64",
    "object_format": "pe",
    "pointer_width_bits": 64,
    "register_width_bits": 64,
    "native_int_width_bits": 64,
    "stack_alignment_bytes": 16
  },
  "nonclaims": [],
  "evidence": []
}
```

All axes are required; release contract fields never use `omitempty`. Run mode
describes mechanism. `execution.observation` records the current environment
and never promotes compiler, runtime or UI tier. Unrecognized tokens and axes fail
closed. `release_evidence_target` is legal only for the non-triple headless
Surface oracle.

## 5. Exact v1 matrix

| Target | Compiler | Runtime | UI | Physical ABI |
| --- | --- | --- | --- | --- |
| `linux-x64` | production | production | production | SysV LP64 ELF |
| `windows-x64` | build_only | unsupported | unsupported | Win64 LLP64 PE |
| `macos-x64` | build_only | unsupported | unsupported | SysV LP64 Mach-O |
| `wasm32-wasi` | runner | runner | unsupported | WASI ILP32 WASM |
| `wasm32-web` | runner | runner | production | Web ILP32 WASM |
| `linux-x86` | build_only | unsupported | unsupported | i386 ILP32 ELF |
| `linux-x32` | build_only | unsupported | unsupported | x32 ABI ELF |

Source `Int` is target-independent signed i32 on every row. It never aliases
the target manifest's `native_int_width_bits`, pointer width or C data model.
Linux-x64, Win64 and macOS-x64 classify native integers and registers as
64-bit; Linux-x64/macOS use LP64 and Win64 uses LLP64. WASM and Linux-x86
classify native integers, pointers and registers as 32-bit. Linux-x32 uses
32-bit native integers/pointers with 64-bit x86-64 registers. Every row uses
16-byte stack alignment. `native_int` remains a target/FFI classifier and
requires an explicit checked adapter to or from source `Int`.

Linux-x64 promotion requires build, link, host execution, Memory, Actor and
Surface gates. Windows/macOS require object and linker evidence only. WASI
requires deterministic artifact/import validation plus real WASI execution.
Web requires real browser execution and Surface canvas/WebGPU evidence.
Linux-x86/x32 require build, link and ABI regression evidence only.

`wasm32-web` consumes `docs/architecture/surface_web_host_v1.md`. Its browser
main-realm Host uses the frozen ILP32 handoff, unshared bounded Wasm memory and
one bounded continuation token; it does not reinterpret Linux-x64 Kernel jobs,
native pointers, memfd or fd 3/4/5. The target-neutral prepared GPU plan and
semantic registry remain common. A Web build missing that exact contract digest
is `ABI_MISMATCH`, not a build-only downgrade or implementer-selectable adapter.

Headless Surface is a deterministic oracle, not an end-user compiler target.
Build success, a discovered host runner, partial runtime fixtures or old reports
cannot change any row.

## 6. ABI and object contracts

Scalar source semantics, logical function contract, target physical call ABI,
release descriptor, hidden Memory CallABI, Memory provider and Actor/task
provider are separate digests in TOBJ and link evidence. Linux-x64 objects bind
scalar source
`c2b351cfd1e87f5bea6dfa312671d0a5b6fc09e0ac438df5d51d204ba5cde87e`,
scalar physical
`8211f85401d37de51375a81e1bfcd9b936f566b25660af352f804f1e8e234521`
and, for normalized `uses mem`, hidden Memory CallABI v3
`b20981d996e1cae64c91e0fdb9a17f7aadcb07addae7e01eccc4990eaee9075e`.
Owned-plus-throws uses status-last/error-token Linux-x64 lanes. Targets without
an implemented physical adapter reject the feature before object emission;
there is no generic fallback.

The remaining exact scalar-physical selections are Windows-x64
`4cd25f614a87e8cd39ff1af3058a6ed4c0a9a96f5c07b6f76b16609a051aa1cf`,
macOS-x64
`94649934257980b69c4ea970fe07c6dba509fb5651544e370b2a890fcf5983f0`,
Linux-x86
`ef85fadedcd0af1d2c3be96f218acacb271e726dcbc843819f37ca2494485762`,
Linux-x32
`ca01d3c0d1e3efbd674a920d9cd5472f840e00d6b3267d62a794ed14c9696eec`,
wasm32-wasi
`0c29ad8338f251903c975f4310497e6aa4611470fe6586b6429a20e1fe581694`
and wasm32-web
`59ba6ba955a3edf8d8f20247216b818c5c6eabd32299f3e478e54f6b4274a417`.
TOBJ v8 validates the target string and its one selected physical digest as a
pair; width coincidence never authorizes a cross-target digest.

CallABI v3 orders `[sret if required][hidden domain][hidden allocator
authority][source value slots][owner-token slots]`. A v2/domain-only object,
nonzero high 32 bits in an i32/u32 scalar slot, widened `TaskResult` value or
target-native `Int` is stale and fails before code selection. WASM, Win64,
Mach-O and x86 targets may not silently adapt Linux-x64 hidden Memory bindings
or raw allocations; their source scalar semantics remain identical while the
unsupported physical feature rejects explicitly.

ELF, PE, Mach-O and WASM object identity remains exact. Wrong-object, wrong
triple, wrong data model, wrong provider and stale digest fail with stable
rebuild diagnostics. A successful linker invocation is compiler artifact
evidence only and never runtime support evidence.

## 7. CLI and structured formats

JSON is the canonical and default machine format. TOON must decode to exactly
the same typed semantic value, including numeric type, ordering and absence
versus null. LSP and Eco lock/manifest formats remain JSON-only.

The target command consumes the canonical target-contract package; it does not
maintain target arrays. Top-level target collections are
`compiler_production`, `compiler_build_only` and `compiler_runner`.
Environment observations appear only under their row and are excluded from
canonical release-tier comparisons.

Every documented CLI command has a versioned schema where applicable, exact
exit/stdout/stderr behavior, bounded input and output, signal behavior,
controlled environment and clean-cwd test. Packaged `tetra` and `t` are the
same bytes. Candidate packaging proves this with `cmp` plus SHA-256; version
string equality is insufficient.

## 8. LSP v1 baseline

LSP remains JSON-RPC over bounded stdio frames. v1 requires:

- UTF-16 position encoding and an astral-code-point transcript;
- ordered ranged incremental edits with monotonic document versions;
- stale-version rejection before state mutation;
- `$/cancelRequest` before and during expensive work;
- multi-module workspace definition, references and rename;
- ownership and `drop` diagnostics after incremental edits;
- stale `.t4i`, target ABI and cache invalidation;
- executable transcripts for every advertised capability;
- bounded frame size and rejection of malformed or duplicate headers.

The server advertises only capabilities proven by the same executable
transcripts. TOON frames, byte-index positions, range omission, last-edit-only
processing and suppressed unresolved-import claims are forbidden.

## 9. Eco v1 boundary

v1 includes local package verify, artifact creation, pack/unpack, lock,
permission checks, local vault/store, local mirror and bounded single-origin
fetch. Hosted/federated TetraHub, discovery, global registry, trust consensus
and proof-carrying network distribution are post-v1.

The `tetrahub` command may remain for compatibility only when its schema and
human output identify `local_store`. HTTP redirects across scheme, host or port
are rejected. No authentication or capability header is forwarded across an
origin boundary. Same-origin redirect count is at most three; every destination
is revalidated. Package and metadata hashes, permissions, no-symlink
destination and archive traversal checks precede mutation.

Network failure does not fall back to an unverified cache. Offline local
lifecycle remains deterministic. No v1 output may imply hosted publication.

## 10. Stdlib classification

`docs/contracts/stdlib/stdlib-classification.v1.json` is the frozen
`TD-006-S1` authority. It classifies exactly 52 import identities: 32
`stable_v1`, 14 `experimental` and six `internal`. File location does not
determine stability. A new, missing, duplicate, shadowed or unclassified
identity fails; there is no default classification.

The classification-set preimage is the LF-terminated ordered sequence with
header `tetra.stdlib.classification-set.v1`, release `v1`, count 52 and one
`identity|classification` row per manifest identity in raw UTF-8 order. Its
SHA-256 is
`862e90d59d4b7ad8206df2848828aa7e97894f7e5ec0e5397a07341d16322314`.
The analogous 14-row `experimental|stable replacement` preimage begins with
`tetra.stdlib.compatibility-alias-set.v1`; its SHA-256 is
`bfeec53fd317b62c0f56dc7fc371bcde5702323fce3077e7d18a2d7e08377dc9`.

The manifest fixes canonical source paths and target profiles for all rows.
`lib.core.net` and `lib.core.networking` are distinct stable identities.
Lexical `import ... as ...` names are not catalog identities. Compiler
builtins, TOBJ selectors and loader namespaces are not catalog identities.
Experimental replacements are compatibility aliases and cannot satisfy stable
evidence.

Before the catalog can pass set equality, V1-089 semantically merges
`lib/core/i18n.tetra` into canonical
`lib/core/surface/i18n.tetra`, preserving the physical
`Locale(language,region,direction)` layout, then removes the flat shadow. It
also proves normalized AST and public-API parity before removing orphan block
fragments under `lib/core/block.parts/`. The canonical fragments remain under
`lib/core/block/block.parts/`. The post-migration inventory is exactly 59
physical files and 52 identities.

Each stable identity requires canonical docs, generated API, doctest, runnable
example, effects/capability and ownership description, target matrix and API
diff classification. Docs, guide, generated manifest and validator consume the
same exact set. A generated Go catalog, not a runtime JSON read, drives module
resolution; the validator requires byte-equal projection from the manifest.
Stable import closure cannot contain experimental or internal identities.
Internal `__rt` import is available only to trusted runtime compilation and is
always rejected from end-user source. V1-093 proves API/docs/target closure but
cannot change the frozen classifications.

## 11. Self-host boundary

Tetra v1 does not claim a self-hosted compiler. The release contract requires
`self_hosting_claimed=false` and `allowed=false`. `selfhostrt` identifies
Tetra-authored runtime slices, not compiler bootstrap. Positive self-host
wording, report reinterpretation or a validator mutation is a release failure.

A future self-host promotion requires a new schema and decision; it cannot
mutate the v1 negative gate in place.

## 12. Migration and compatibility

1. Add one target-contract package and checked schema.
2. Replace `StatusSupported` consumers with `CanEmitArtifact`, `CompilerTier`,
   `ExecutionTier`, `RuntimeTier` and `UITier`.
3. Generate CLI, current/v1 manifests, target docs and validators from it.
4. Retain old supported/build-only/planned output only behind a deprecated,
   explicitly requested compatibility format for one minor transition; it is
   never release evidence.
5. Implement LSP and Eco boundaries before claiming their rows.
6. Canonicalize stdlib source ownership in V1-089 and generate compiler/docs
   projections from the already frozen classification manifest in V1-093.
7. Preserve the negative self-host contract.

Stale generated artifacts fail exact semantic and byte-normalized comparison.
There is no handwritten compatibility path that can promote a tier.

## 13. Negative evidence and invalidation

Required negatives include missing axes, generic v2 status, unrecognized tier,
environment-driven promotion, Windows/macOS runtime or UI promotion, WASI UI,
Web UI without browser evidence, x32/x64 collapse, wrong object format, stale
generated projection, JSON/TOON mismatch, non-identical packaged binaries,
invalid UTF-16/edit version/cancellation, cross-origin Eco redirect, symlink or
archive traversal, duplicate/unclassified stdlib identity and positive
self-host claim. ABI negatives additionally cover target-dependent source
`Int`, implicit native-int conversion, nonzero i32/u32 slot high bits, stale
scalar digest, widened Task result, CallABI v2/domain-only Memory objects and a
raw Memory feature silently downgraded on an unsupported target.

A change to target schema or matrix, scalar source/physical contract, hidden
Memory CallABI, target adapter, other ABI, producer, validator, CLI codec, LSP
capability/position/edit logic, Eco origin/permission/hash logic, stdlib
classification, source commit, toolchain or evidence environment invalidates
the affected row and every aggregate consumer. Regeneration must occur on the
same clean candidate commit.

## 14. Change control and nonclaims

Changes require a successor decision, compatibility boundary, migration,
negative tests, same-commit evidence and two independent internal reviews.
Agent review is not human approval.

Residual nonclaims: macOS/Windows runtime and UI, WASI UI, Linux x86/x32
runtime, hosted/federated Eco, production external databases, and compiler
self-hosting are not v1 claims. These boundaries are fixed and require no
implementation-agent choice.
