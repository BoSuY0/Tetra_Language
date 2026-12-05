# scripts/release/v1_0

`gate.sh` is the v1.0 release gate entrypoint.

The old numbered roadmap validators and orchestration scripts are archived
in Git at `dcd0dd969`. The unnumbered `validate-v1-roadmap.py` remains for
historical contract tests. It is outside the release gate.

This directory also owns the v1.0 release evidence helpers:

- `api-diff.sh`
- `binary-size.sh`
- `reproducible-build.sh`
- `security-review.sh`
- `wasi-smoke.sh`
- `web-smoke.sh`
- `validate-v1-roadmap.py` — validates the adjudicated task DAG, decisions,
  canonical contract preimages, typed task I/O and authority manifest.
- `replay-v1-authority.py` — digest-verifies the manifest allowlist and replays
  it only into a clean detached disposable worktree whose HEAD exactly equals
  `audit_parent`.

Roadmap authority validation is read-only. Authority replay treats the whole
disposable worktree as its transaction boundary: any failure or interruption
invalidates that worktree, which must be discarded rather than resumed. It
rejects an attached branch, wrong HEAD, dirty destination, overlapping paths,
symlink/non-regular source or destination and a stale temporary replay file.
Neither helper publishes a release, consumes credentials or satisfies
`A7-RC`/`A7-FINAL`.

Keep v1.0-specific release behavior in this directory. Do not add root-level
compatibility wrappers under `scripts/`.
