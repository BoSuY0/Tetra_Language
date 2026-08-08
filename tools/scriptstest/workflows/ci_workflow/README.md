# CI Workflow Structure Tests

This package owns structural checks for `.github/workflows/ci.yml`.

Keep CI job, release-gate, artifact, and lint/report assertions here so
`tools/scriptstest/workflows` remains a small workflow index while the main CI
contract can evolve by responsibility.
