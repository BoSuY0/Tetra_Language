# Tetra Safety Production Audit

Status: achieved for the current `v0.4.0` local safety profile.

Audit date: 2026-05-06.

This audit maps the safety production goal to concrete evidence. It does not
claim mathematical proof of all possible memory, race, privacy, or distributed
runtime behavior. It claims the release-covered local safety model documented in
the current specs and enforced by compiler diagnostics, validators, and gates.

## Objective Restatement

Production safety for the current profile requires:

- ownership/lifetime/`borrow`/`consume`/`inout` checks
- resource finalization and local lifetime join analysis
- callable escape diagnostics for unsafe capture/escape cases
- effects, capabilities, privacy, consent, and budget policy checks
- explicit unsafe boundaries
- actor/task transfer safety
- pointer/MMIO/memory capability gates
- stable diagnostics for rejected safety cases
- complete docs, examples, tests, validators, feature registry evidence, and
  release-gate evidence
- no filler or demo-only safety claims

## Prompt-To-Artifact Checklist

- **Requirement:** Aggregate production claim exists
  - **Evidence:** `safety.production-core` in `./tetra features --format=json` and
    `docs/generated/manifest.json`
  - **Result:** pass

- **Requirement:** Ownership markers are current
  - **Evidence:** `language.ownership-markers-mvp`; `docs/spec/runtime/ownership_v1.md`;
    `compiler/tests/ownership/ownership_test.go`
  - **Result:** pass

- **Requirement:** Lifetime join solver is current
  - **Evidence:** `language.lifetime-ssa`; current-surface docs; focused safety tests
  - **Result:** pass

- **Requirement:** Resource finalization is checked
  - **Evidence:** `language.resource-lifetime-mvp`;
    `compiler/tests/runtime/resource_finalization_test.go`
  - **Result:** pass

- **Requirement:** Callable escape is safety-gated
  - **Evidence:** `language.full-first-class-callables`; callable escape diagnostics for mutable
    by-reference, pointer/resource, and thread-boundary escape
  - **Result:** pass

- **Requirement:** Effects propagate and missing uses are diagnostics
  - **Evidence:** `safety.effects-mvp`; `compiler/tests/safety/effects_test.go`;
    `docs/spec/runtime/effects_capabilities_privacy_v1.md`
  - **Result:** pass

- **Requirement:** Capability and unsafe boundaries are explicit
  - **Evidence:** `safety.capabilities-mvp`; `docs/spec/runtime/unsafe.md`; `docs/spec/runtime/capabilities.md`;
    manifest builtin `unsafe_policy` fields
  - **Result:** pass

- **Requirement:** Privacy and consent are checked
  - **Evidence:** `safety.privacy-consent-mvp`; privacy/consent tests and lowering tests
  - **Result:** pass

- **Requirement:** Budget checks are deterministic
  - **Evidence:** `safety.budget-mvp`; budget clause tests and lowering verifier coverage
  - **Result:** pass

- **Requirement:** Actor/task transfer safety is checked
  - **Evidence:** `actors.task-transfer-safety`; actor/task ownership and resource finalization
    tests
  - **Result:** pass

- **Requirement:** Pointer/MMIO/memory gates are checked
  - **Evidence:** `docs/spec/runtime/effects_capabilities_privacy_v1.md`; unsafe/capability/MMIO/mem tests
  - **Result:** pass

- **Requirement:** Stable diagnostics are part of the evidence
  - **Evidence:** `tools/internal/repocmd/validate-diagnostic`; JSON diagnostic shape gate; safety negative tests
  - **Result:** pass

- **Requirement:** Dedicated safety validator exists
  - **Evidence:** `tools/internal/repocmd/validate-safety-readiness`
  - **Result:** pass

- **Requirement:** Release gate includes safety evidence
  - **Evidence:** `scripts/ci/test-all.sh` step `safety readiness evidence` writes
    `safety-readiness.json` and runs the aggregate compiler safety command
  - **Result:** pass

- **Requirement:** No stale safety production claim remains
  - **Evidence:** `validate-safety-readiness` rejects forbidden filler wording, stale
    lifetime-planned wording, and stale full-SSA wording in safety docs
  - **Result:** pass

## Fresh Verification Commands

Focused validator and safety compiler gate:

```sh
./tetra features --format=json > /tmp/tetra-safety-features.json
go run ./tools/cmd/repo validate-safety-readiness \
  --features /tmp/tetra-safety-features.json \
  --current-surface docs/spec/current_supported_surface.md \
  --ownership-spec docs/spec/runtime/ownership_v1.md \
  --effects-spec docs/spec/runtime/effects_capabilities_privacy_v1.md \
  --out reports/safety-readiness.json
go test ./compiler/... -run \
  'Ownership|Borrow|Consume|Inout|Lifetime|Resource|Island|Actor|Task|Unsafe|Capability|Effect|'\
'Privacy|Consent|Budget|MMIO|Mem' -count=1
```

Docs and manifest gates:

```sh
go run ./tools/cmd/repo validate-manifest --manifest docs/generated/manifest.json
go run ./tools/cmd/repo verify-docs --manifest docs/generated/manifest.json
```

Release-style gate:

```sh
bash scripts/ci/test-all.sh
```

Latest fresh result: pass, 28/28 steps, with `safety readiness evidence` as
step 18 in `reports/test-all-20260506-194123/summary.md`.

## Scope Boundaries

The production safety core is local and release-covered. These remain outside
the current claim until separately designed, implemented, and gated:

- distributed actor/runtime safety
- cryptographic privacy isolation
- broad formal proof of all aliasing/lifetime cases
- synchronization-aware heap/global/thread escape acceptance
- aggregate runtime-wide or distributed budget accounting
- broad safe-code capability construction beyond the documented token gates
