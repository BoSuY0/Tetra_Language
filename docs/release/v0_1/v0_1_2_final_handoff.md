# Tetra v0.1.2 Final Handoff

Date: 2026-04-27
Branch: `main`
Version: `v0.1.2`

## Release State

- Stabilization backlog: no open checkboxes in
  `docs/plans/2026-04-27-tetra-real-stabilization-agent-backlog.md`.
- v1.0 closure evidence: historical TODO planning has been retired; current
  future-scope evidence lives in `docs/spec/v1_scope.md` and
  `docs/checklists/v1_0_release_gate.md`, and must not be treated as closed
  without fresh per-item evidence.
- Release checklist: no open checkboxes in
  `docs/checklists/v0_1_2_release_gate.md`.
- Canonical tracked evidence snapshot: `docs/generated/v1_0`, mirrored from
  `/tmp/tetra-v0_1_2-final-release-gate-20260427`.
- Final verification release gate:
  `/tmp/tetra-v0_1_2-final-release-gate-20260427`.

## Fresh Verification

- `GOCACHE=/tmp/tetra-go-build go run ./tools/cmd/repo validate-manifest --manifest
  docs/generated/manifest.json`:
  pass.
- `GOCACHE=/tmp/tetra-go-build go run ./tools/cmd/repo verify-docs --manifest
  docs/generated/manifest.json`:
  pass.
- `GOCACHE=/tmp/tetra-go-build go run ./tools/cmd/repo validate-artifact-hashes --manifest
  docs/generated/v1_0/artifact-hashes.json`:
  pass.
- `GOCACHE=/tmp/tetra-go-build go test ./compiler/... ./cli/... ./tools/... -count=1`:
  pass.
- `GOCACHE=/tmp/tetra-go-build bash scripts/ci/test-all.sh --full --keep-going --report-dir
  /tmp/tetra-v0_1_2-final-test-all-20260427`:
  pass, 23 full checks.
- `GOCACHE=/tmp/tetra-go-build TETRA_SECURITY_REVIEW_SIGNOFF=<external-security-review.md> bash
  scripts/release/v0_1_2/gate.sh --report-dir /tmp/tetra-v0_1_2-final-release-gate-20260427`:
  pass, 33 release-gate checks.
- `GOCACHE=/tmp/tetra-go-build go run ./tools/cmd/repo validate-release-state --format=text --report-dir
  /tmp/tetra-v0_1_2-final-release-gate-20260427`:
  pass, `36` required artifacts, `0` missing artifacts, artifact hash manifest
  valid.
- `git diff --check`: pass.

## Integration Notes

- `scripts/release/v0_1_2/gate.sh` now archives the external
  `security-review.md` signoff into the release evidence artifacts before
  hashing the archive.
- `tools/internal/repocmd/validate-release-state` now rejects stale release summaries with
  fewer than `33` steps and validates the tracked artifact hash manifest.
- `docs/generated/v1_0` now mirrors the release evidence artifact set, not only
  a small subset of summary files.
- `.gitignore` excludes root-level native UI smoke sidecars and local Codex
  scratch files from release commits.

## Remaining Release Action

The code and evidence are release-gate clean. Final tagging requires a fresh
external security signoff for the committed SHA and a final
`scripts/release/v0_1_2/gate.sh` run on the exact branch state being tagged.
