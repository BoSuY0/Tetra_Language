# v1.0 Release Gate Checklist

Status: Phase 9 permits local `v1.0.0` promotion on Linux x86-64. The repository owner
superseded V1-086 as a local blocker. Its production verdict still requires separate evidence.
Local promotion does not publish a release or establish which version is public.

Scope contract: `docs/spec/flow/v1_scope.md`.
Current supported surface: `docs/spec/core/current_supported_surface.md`.
Artifact policy: `docs/release/policy/artifact_policy.md`.
Cut guide: `docs/release/v1_0/v1_0_release_cut_guide.md`.
Final handoff template: `docs/release/v1_0/v1_0_final_handoff.md`.

## Local promotion

Run these commands on the same clean Linux x86-64 commit:

```sh
bash scripts/ci/preflight-fast.sh --require-clean
bash scripts/release/gate.sh
bash scripts/ci/test.sh
```

The release gate must finish in under 15 minutes. In its printed report directory, verify:

- `actor-local-audit.json`: `local_release.decision` is `PASS`. The commit and tree match the
  checkout. All 24 checks and all 14 local capability rows pass. The 10,240-Actor soak records
  start, peak, and end RSS for 300 seconds after warm-up.
- `portfolio/versions.log`: both installed CLI names report `v1.0.0`.
- `portfolio/result.txt`: all six pure-Tetra apps, QEMU x86-64 and AArch64 checks, WASI,
  LSP, SEC-001 through SEC-004, and the fuzz checks pass.
- `portfolio/bundles/checksums.txt`: two builds match for Linux x64 and arm64, macOS x64 and
  arm64, and Windows x64. `audit-hashes.txt` binds the archive to the check output.

The baseline audit ran at `c369865519cc6289d04542aaef0689f5a2fbdd07`. It passed 24/24
checks across 14 capabilities, including the three-node cluster test. The soak recorded
91,180 KiB at start, peak, and end. The release gate runs these checks again for the promoted
commit. The baseline does not certify a later commit.

### Local Actor evidence

Use the [Phase 9 prerequisites](../../scripts/release/README.md) with an isolated Wayland
display. The [Actor manifest](../contracts/actors/actor-capability-manifest.v1.json) records
the required local checks and the scope of each capability. In `actor-local-audit.json`,
`local_release` is the local release verdict. The top-level `decision` and `claim_state`
track the separate V1-086 production claim.

The three-node test verifies builtin monitor delivery for a reachable worker's exit, late
registration, cancellation, and failover after node loss. It also verifies a nested supervision
restart on node 2 and repeats it on node 3 after failover. The relay test verifies that healthy
peers can exchange messages while another authenticated peer has an incomplete frame. The
linked KernelCombined entry uses process exit for both terminal paths. The production contract
still requires integrated runtime evidence. The C, Rust, and Tetra fixtures
check equal model output. Tier 2 also needs live benchmarks from independent hosts. The native
soak checks RSS while 10,240 Actors run. It does not replace the full P21 campaign.

The Rust broker tests exercise fixed queues with four native workers. They verify result
reservations, session generation binding, and control service during drain. They do not
boot the pinned broker image or verify its network admission.

## External CI and post-release evidence

These legs remain open. They do not block local promotion.

- [ ] [V1-086][actor-closure] accepts the full native Actor production verdict and its
  report set. Independent multi-host benchmarks and the full stress campaign remain open.
- [ ] External security signoff binds a reviewer and the reviewed commit to the archive,
  artifact hashes, decision, and residual risks. Local SEC regressions do not replace review.
- [ ] Native macOS and Windows runs use those systems in external CI. The local gate verifies
  cross-built archives without executing them on Linux.

The original evidence checklist below applies to that wider signoff. Keep each claim within
`docs/spec/flow/v1_scope.md` and the post-v1 promotion policy. Do not cite local Actor results
as `TETRA_V1_NATIVE_ACTOR_PLATFORM_LINUX_X64_PROD_STABLE`.

[actor-closure]: ../plans/2026-07-13-tetra-v1-release-state-master-roadmap.md

### External evidence commands

Run each command against the candidate for wider signoff unless its external gate summary
already cites the command as a passing step.

- [ ] `bash scripts/release/gate.sh --external-evidence --report-dir <report-dir>`
- [ ] Local Actor evidence in a new directory:

```sh
bash scripts/release/native-actor-platform-linux-x64-gate.sh --report-dir \
  .cache/native-actor-platform
```
- [ ] `bash scripts/dev/bootstrap.sh`
- [ ] `./tetra version`
- [ ] `./t version`
- [ ] `go test ./compiler/frontend/syntax/... -count=1`
- [ ] `go test ./compiler/... -run 'Closure|FunctionType|Callable|Capsule|Property' -count=1`
- [ ] Compiler type/module sweep:

      ```sh
      go test ./compiler/... \
        -run 'Type|Inference|Enum|Optional|Protocol|Extension|Module' \
        -count=1
      ```
- [ ] Compiler safety sweep:

      ```sh
      pattern='Ownership|Borrow|Consume|Inout|Lifetime|Resource|Island|Actor|Task'
      pattern="${pattern}|Unsafe|Capability|Effect|Privacy|Consent|Budget|MMIO|Mem"
      go test ./compiler/... \
        -run "$pattern" \
        -count=1
      ```
- [ ] `go test ./compiler/... -run 'Privacy|Consent|Budget|Effect' -count=1`
- [ ] `go test ./compiler/... -run 'Async|Await|Task|TypedError' -count=1`
- [ ] `go test ./compiler/... -run 'Task|Runtime|Async|Stress' -count=1`
- [ ] `go test ./compiler/... -run 'Actor|Actors|Runtime|Ownership' -count=1`
- [ ] `go test ./compiler/... -run 'Runtime|ABI|Object|Link' -count=1`
- [ ] `go test ./compiler/... -run 'UI|View|State|Style|Accessibility|NativeShell' -count=1`
- [ ] `go test ./cli/... -count=1`
- [ ] `go test ./tools/... -count=1`
- [ ] `bash scripts/ci/test-all.sh --full --keep-going --report-dir <report-dir>/artifacts/test-all`
- [ ] `go run ./tools/cmd/repo validate-flow-only examples lib __rt runtime/selfhost`
- [ ] `./tetra fmt --check examples lib __rt runtime/selfhost`
- [ ] `go run ./tools/cmd/repo verify-docs --manifest docs/generated/manifest.json`
- [ ] `go run ./tools/cmd/repo validate-api-docs --docs <generated-docs>`
- [ ] `go test ./tools/internal/repocmd/validate-diagnostic/... -count=1`
- [ ] `go test ./tools/internal/repocmd/validate-lsp-stdio/... ./tools/internal/repocmd/validate-lsp-smoke/... -count=1`
- [ ] `./tetra smoke --target linux-x64 --run=true --report <report-dir>/artifacts/host-smoke.json`
- [ ] macOS build-only smoke:

      ```sh
      ./tetra smoke \
        --target macos-x64 \
        --run=false \
        --report <report-dir>/artifacts/macos-smoke.json
      ```
- [ ] Windows build-only smoke:

      ```sh
      ./tetra smoke \
        --target windows-x64 \
        --run=false \
        --report <report-dir>/artifacts/windows-smoke.json
      ```
- [ ] WASI artifact smoke:

      ```sh
      ./tetra smoke \
        --target wasm32-wasi \
        --run=false \
        --report <report-dir>/artifacts/wasm32-wasi-artifact-smoke.json
      ```
- [ ] Web artifact smoke:

      ```sh
      ./tetra smoke \
        --target wasm32-web \
        --run=false \
        --report <report-dir>/artifacts/wasm32-web-artifact-smoke.json
      ```
- [ ] `bash scripts/release/wasi-smoke.sh --report <report-dir>/artifacts/wasi-smoke.json`
- [ ] `bash scripts/release/web-smoke.sh --report <report-dir>/artifacts/web-ui-smoke.json`
- [ ] Security review signoff:

      ```sh
      bash scripts/release/security-review.sh \
        --signoff <report-dir>/artifacts/security-review.md
      ```
- [ ] Binary-size thresholds:

      ```sh
      bash scripts/release/binary-size.sh \
        --report <report-dir>/artifacts/binary-size-thresholds.json
      ```
- [ ] Reproducible build report:

      ```sh
      bash scripts/release/reproducible-build.sh \
        --report <report-dir>/artifacts/reproducible-build.json
      ```
- [ ] Release-state validation:

      ```sh
      go run ./tools/cmd/repo validate-release-state \
        --expected-version v1.0.0 \
        --format=text \
        --report-dir <report-dir>
      ```
- [ ] Artifact-hash validation:

      ```sh
      go run ./tools/cmd/repo validate-artifact-hashes \
        --manifest <report-dir>/artifacts/artifact-hashes.json
      ```
- [ ] Handoff/signoff placeholder scan:

      ```sh
      ! rg -n 'TODO|TBD|<[A-Za-z0-9_ ./:-]+>' \
        docs/release/v1_0/v1_0_final_handoff.md \
        <report-dir>/artifacts/security-review.md
      ```
- [ ] Cross-reference audit: `docs/spec/flow/v1_scope.md`, `docs/checklists/v1_0_release_gate.md`,
      and `docs/release/v1_0/v1_0_final_handoff.md` cite each other and the same `<report-dir>`.
- [ ] `git diff --check`

### External evidence artifacts

The final handoff must cite concrete paths under one fresh `<report-dir>`.

- [ ] `<report-dir>/summary.json`
- [ ] `<report-dir>/summary.md`
- [ ] `<report-dir>/logs/*.log`
- [ ] `<report-dir>/artifacts/release-state.json`
- [ ] `<report-dir>/artifacts/release-state.txt`
- [ ] `<report-dir>/artifacts/artifact-hashes.json`
- [ ] `<report-dir>/artifacts/known_issues.md`
- [ ] `<report-dir>/artifacts/security-review.md`
- [ ] `<report-dir>/artifacts/security-review.md.sha256`
- [ ] `<report-dir>/artifacts/reproducible-build.json`
- [ ] `<report-dir>/artifacts/binary-size-thresholds.json`
- [ ] `<report-dir>/artifacts/performance-regression.json`
- [ ] `<report-dir>/artifacts/targets.json`
- [ ] `<report-dir>/artifacts/doctor.json`
- [ ] `<report-dir>/artifacts/tetra-test-report.json`
- [ ] `<report-dir>/artifacts/smoke-list.json`
- [ ] `<report-dir>/artifacts/host-smoke.json`
- [ ] `<report-dir>/artifacts/linux-smoke.json`
- [ ] `<report-dir>/artifacts/macos-smoke.json`
- [ ] `<report-dir>/artifacts/windows-smoke.json`
- [ ] `<report-dir>/artifacts/wasm32-wasi-artifact-smoke.json`
- [ ] `<report-dir>/artifacts/wasm32-web-artifact-smoke.json`
- [ ] `<report-dir>/artifacts/wasi-smoke.artifact.json`
- [ ] `<report-dir>/artifacts/wasi-smoke.json`
- [ ] `<report-dir>/artifacts/web-ui-smoke.json`
- [ ] `<report-dir>/artifacts/backend-summary.md`
- [ ] `<report-dir>/artifacts/api-diff/api-docs.md`
- [ ] `<report-dir>/artifacts/api-diff/api-diff.json`
- [ ] `<report-dir>/artifacts/tetra-docs.md`
- [ ] `<report-dir>/artifacts/test-all/summary.json`
- [ ] `<report-dir>/artifacts/test-all/summary.md`
- [ ] Exact Actor producer report set required by [V1-086][actor-closure]. Verify each report
      against the accepted V1-085 aggregate for the same source.
- [ ] `reports/v1_0/actors/final-readiness.json`
- [ ] `reports/v1_0/actors/artifact-hashes.json`

## Wider scope evidence matrix

### Flow syntax and formatter

- Required evidence: Flow-only scan plus formatter check over `examples`,
  `lib`, `__rt`, and `runtime/selfhost`.
- Artifact or log to cite: `<report-dir>/logs/*flow-only*` and
  `<report-dir>/logs/*formatter*`.
- Status: blocked until fresh v1 evidence.

### Frontend parser and diagnostics

- Required evidence: frontend package tests and diagnostic validators.
- Artifact or log to cite: `<report-dir>/logs/*frontend*` plus diagnostic
  validator logs.
- Status: blocked until fresh v1 evidence.

### Function-type/callable MVP boundaries

- Required evidence: compiler tests prove supported direct-local callable
  subset and stable diagnostics for unsupported callable forms.
- Artifact or log to cite: compiler callable/closure test log.
- Status: blocked until fresh v1 evidence.

### Capsule metadata declaration MVP

- Required evidence: frontend and compiler tests prove metadata-only capsule
  acceptance and validation without runtime coupling.
- Artifact or log to cite: frontend/compiler capsule test logs.
- Status: blocked until fresh v1 evidence.

### Stable type and module contracts

- Required evidence: compiler tests for type, inference, enum, optional,
  protocol, extension, and module behavior.
- Artifact or log to cite: compiler test log.
- Status: blocked until fresh v1 evidence.

### Safety closure

- Required evidence: ownership, lifetimes, resources, islands, actors/tasks,
  unsafe, capabilities, effects, privacy, consent, budgets, MMIO, and memory.
- Required command scope: aggregate compiler safety command plus docs
  verification and diagnostic shape tests from the same branch state.
- Artifact or log to cite: `<report-dir>/logs/*safety*`,
  `<report-dir>/logs/*docs*`, and diagnostic log.
- Status: blocked until fresh v1 evidence.

### Async, task runtime, and actor runtime MVP

- Required evidence: async/task/actor/runtime tests plus target smoke evidence.
- Artifact or log to cite: runtime test logs and smoke artifacts.
- Status: blocked until fresh v1 evidence.

### Runtime ABI and TOBJ linking

- Required evidence: runtime ABI, object, link, override, and mismatch tests.
- Artifact or log to cite: runtime ABI test log.
- Status: blocked until fresh v1 evidence.

### UI metadata surface

- Required evidence: UI compiler tests, `docs/spec/ui/ui_v1.md`, native shell
  smoke, and web smoke.
- Artifact or log to cite: UI test log, web smoke artifact, and target smoke
  artifact.
- Status: blocked until fresh v1 evidence.

### CLI and tooling

- Required evidence: CLI package tests, tools package tests, JSON validators,
  and release-state audit.
- Artifact or log to cite: CLI/tools logs and release-state artifacts.
- Status: blocked until fresh v1 evidence.

### Docs and API docs

- Required evidence: manifest validation, docs verification, and generated API
  docs validation.
- Artifact or log to cite: docs logs, `api-docs.md`, and API diff artifacts.
- Status: blocked until fresh v1 evidence.

### LSP baseline

- Required evidence: LSP stdio and smoke validators.
- Artifact or log to cite: LSP test or transcript logs.
- Status: blocked until fresh v1 evidence.

### Local Eco lifecycle

- Required evidence: Eco verify/pack/unpack/lock/vault/publish metadata
  fixtures.
- Artifact or log to cite: Eco validator logs and artifacts.
- Status: blocked until fresh v1 evidence.

### Target matrix

- Required evidence: Linux host run, macOS/Windows build-only, WASI runner,
  and web browser smoke.
- Artifact or log to cite: target smoke JSON and smoke script artifacts.
- Status: blocked until fresh v1 evidence.

## Source Of Truth Guardrails

- [ ] No checkbox is marked complete without a command result and artifact path.
- [ ] No generated artifact, smoke report, signoff, or summary is reused from a
      different commit, branch, version, or report directory.
- [ ] The local gate verifies promoted version metadata and both installed CLI names.
      Wider production claims still need their own evidence.
- [ ] The final handoff records command exit codes, changed release files,
      known issues, residual risks, and release decision.
