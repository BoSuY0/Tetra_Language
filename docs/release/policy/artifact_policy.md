# Release Artifact Policy

> Some scripts that this document names left the repository with the reference compiler.
> See the [list and the present checks](../../spec/policy/reference_names.md).

Status: current release artifact policy for `v0.4.0`, with future v1.0 notes.
This file defines which artifacts are tracked and which are regenerated into a
report directory.

## Artifact Inventory

### Generated Manifest

- Artifact: `docs/generated/manifest.json`.
- Tracked: yes.
- Regenerate command:
  `bash scripts/dev/verify run manifest` checks it, see `tools/manifest/README.md`.
- Notes: must match the current compiler metadata.

### API Diff Baseline

- Artifact: `docs/baselines/api-diff-baseline.v1alpha1.json`.
- Tracked: yes.
- Regenerate command: `bash scripts/release/api-diff.sh --write-baseline`.
- Notes: baseline updates require review.

### API Diff Reports

- Artifact: API diff reports.
- Tracked: report artifact by default.
- Regenerate command: `bash scripts/release/api-diff.sh --report-dir <dir>`.
- Notes: track only release-prep snapshots.

### Smoke Reports

- Artifact: smoke reports.
- Tracked: report artifact by default.
- Regenerate command: `./tetra smoke ... --report <path>`.
- Notes: validate before archiving.

### Web UI Smoke Report

- Artifact: web UI smoke report.
- Tracked: report artifact by default.
- Regenerate command: `bash scripts/release/web-smoke.sh --report <path>`.
- Notes: a `pass` report requires a UI-specific source, `ok:*` browser result,
  UI sidecars/DOM evidence, and `ui-event-dispatch:web-command-dispatch` in
  `runtime_trace`.
- Notes: host/browser limits are archived as validated `blocked` reports and
  remain release blockers.

### Test-All Summaries

- Artifact: test-all summaries.
- Tracked: report artifact by default.
- Regenerate command:
  `bash scripts/dev/verify full`.
- Notes: keep logs with summary JSON/Markdown.

### Reproducible Build Proof

- Artifact: reproducible build proof.
- Tracked: report artifact by default.
- Regenerate command:
  `bash scripts/release/reproducible-build.sh --report <path>`.
- Notes: required for release candidate archive.

### Security Review Signoff

- Artifact: security review signoff.
- Tracked: report artifact by default.
- Regenerate command:
  `bash scripts/release/security-review.sh --write-template <path>`.
- Signoff command:
  `bash scripts/release/security-review.sh --signoff <path>`.
- Notes: must name the reviewer, reviewed commit, report directory, evidence
  command results, decision for the current repository version, and residual
  risks.

### v0.4.0 Completion Audit

- Artifact: `v0.4.0` completion audit.
- Tracked: yes for the scoped v0.4.0 objective.
- Regenerate command: none. It is a finished record.
- Notes: validates prompt-to-artifact checklist and achieved result
  classifications.
- Notes: validates the six-column release evidence matrix, positive and
  negative test evidence, manifest/docs/report/Graphify/CI evidence keys, and
  no dirty-green pass rows.

### Known Issues

- Artifact: known issues.
- Tracked: report artifact by default, tracked only for reviewed release
  snapshots.
- Regenerate command: `bash scripts/release/v0_4_0/gate.sh --report-dir <dir>`.
- Future command: future v1 gate after promotion.
- Notes: gate writes `<dir>/artifacts/known_issues.md`.

### Artifact Hash Manifest

- Artifact: artifact hash manifest.
- Tracked: report artifact by default, tracked only for reviewed release
  snapshots.
- Regenerate command: `bash scripts/release/gate.sh --external-evidence --report-dir <dir>`.
- Notes: `artifact-hashes.txt` records the path and SHA-256 of every file of the report.
- Validation command: `sha256sum -c artifact-hashes.txt` in the report directory.

### v0.2.0 Release Gate Artifacts

- Artifact: `v0.2.0` release gate artifacts.
- Tracked: report artifact by default.
- Regenerate command:
  `TETRA_SECURITY_REVIEW_SIGNOFF=<path> bash scripts/release/v0_2_0/gate.sh`.
- Required flags: `--report-dir <dir>`.
- Notes: the archive must satisfy the final verification matrix of the `v0.2.0` release
  checklist, see [removed documents](../../spec/policy/reference_names.md#removed-documents).

### v0.2.0 Quick-Wrapper Evidence

- Artifact: `v0.2.0` quick-wrapper evidence.
- Tracked: report artifact by default.
- Regenerate command:
  `bash scripts/dev/verify run group:quick`.
- Notes: captured separately from the nested full gate so local iteration
  evidence and final release evidence remain distinguishable.

### v0.3.0 Release Gate Artifacts

- Artifact: `v0.3.0` release gate artifacts.
- Tracked: report artifact by default.
- Regenerate command: `bash scripts/release/v0_3_0/gate.sh --report-dir <dir>`.
- Notes: the archive must satisfy the release checklist of v0.3.0, see
  [removed documents](../../spec/policy/reference_names.md#removed-documents).

## Timestamp Policy

Tracked generated snapshots must not churn solely because a command was rerun.
Reports that need run time evidence should rely on the surrounding gate summary
timestamps, not embedded wall-clock fields. The reproducible build proof follows
this policy by omitting `generated_at` and recording `timestamp_policy` instead.

## Diff Check Policy

Run `git diff --check` after edits and before handoff. If generated artifacts
change, include the generator command and validation command in the evidence.

## Docs QA Notes

Release-facing docs must not contain stale release claims. A document that uses
phrases such as current release line, supported today, stable, production, or
complete must either name the current `v0.4.0` surface or link to
`docs/spec/current_supported_surface.md`.

Evidence dates are meaningful only together with a version, commit, and report
directory. A dated note without those bindings is an audit breadcrumb, not
release proof.

## Archive Location

Release candidate artifacts belong under a dedicated report directory first,
for example `/tmp/tetra-v0_4_0-release-gate`. Do not commit them.

## Checklist Link

`docs/checklists/v1_0_release_gate.md` lists the evidence for `v1.0.x`. The checklists of
older versions are in the Git tags of these versions.
