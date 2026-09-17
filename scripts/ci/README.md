# scripts/ci

CI-facing entrypoints live here.

`test.sh` is the canonical Go test-suite entrypoint. There is no root-level
compatibility wrapper.

The canonical and frontend-focused routes run hermetic graph-tool unit tests.
They do not require a personal Codex/Todium installation or generated indexes.
Run `bash scripts/ci/test.sh --knowledge-graph-focused` explicitly on a prepared
workstation to verify the real Todium runtime and the graph known-answer baseline.
That integration route fails if its prerequisites are absent; it does not skip them.

`test-all.sh` is the canonical summarized release/stabilization test runner.
There is no root-level compatibility wrapper.

Other CI workflows may still delegate to stable legacy scripts until their
implementation slices migrate.

`json-toon-assurance.sh` is the shared strict JSON and TOON v3.3 assurance
entrypoint. Its `pr`, `nightly`, and `release` profiles use fixed fuzz budgets
and emit exact-SHA evidence validated by `validate-toon-v33-conformance`.
