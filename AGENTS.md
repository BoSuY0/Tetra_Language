# Tetra Language

## Go workspace safety

- Before a direct Go build, test, run, or generation command outside a repository script, create separate task-unique `GOCACHE` and `GOTMPDIR` directories under the repository root's `.cache/` directory and set both variables. Do not use `/tmp`. Repository scripts own their environment. Remove only directories created by the current task.

## Code intelligence

- For every repository task, call `todium.workflow` with `action=start` before discovery or modification, and `action=continue` after context loss. Its MCP contract owns task lifecycle, receipts, criterion scope, validation, and response handling.
- Graphify and CodeGraph are internal Scope Engine adapters of Todium. Do not call their MCP servers or CLIs directly unless the user explicitly requests a direct graph operation. For exact Tetra symbols, use `./tetra inspect symbols [PATH...] --format=json`; after compiler or CLI source changes, first rebuild the local CLI with `bash scripts/dev/bootstrap.sh`.
- Use only current checkout-bound index results. A graph is not an exhaustive inventory or completion proof. Verify decisive claims against current source. Use a canonical manifest or filesystem enumeration for a complete target set.
- Follow `docs/tooling/knowledge_graph_workflow.md` for the repository entry point, index roles, repair, setup, coverage states, and failure handling. Do not use stale semantic nodes to guide a change.

## Validation

- Run focused checks first. Use `bash scripts/ci/test.sh` for the canonical Go gate. For changes limited to knowledge-graph or repository-context tooling, use `bash scripts/ci/test.sh --knowledge-graph-focused`; add the Go gate only when Go behavior or a cross-cutting acceptance contract can change.
- Use `bash scripts/ci/test-all.sh --quick` for cross-cutting local changes, `--full` for repository-wide completion claims or current acceptance that requires it, and `--stabilization` only for release or stabilization evidence.

## Repository map

- Compiler: `compiler/`. CLI: `cli/`. Internals: `internal/`. Standard library: `lib/`. Sample programs: `examples/`. Go test fixtures: `testdata/`. Tooling: `tools/`. CI scripts: `scripts/ci/`. Local binary: `./tetra`.

## Do not read

- Proof-case bundles: `docs/contracts/release/*.json` (over one million lines each). Use `./tetra inspect` or the summary documents instead.
- Generated: `reports/` (about 8 GB), `dumps/`, `coverage.out`, `.gocache/`, `.cache/`, `.tetra_cache/`, `__rt/`, `graphify-out/`, `.codegraph/`, `.codegraph-tool/`, `.todium/`, `.workflow-archive/`.
- Lockfiles and backups: `go.sum`, `go.work.sum`, `AGENTS.md.bak`.

## Verification contract

- Proof of readiness is the check named in the Validation section. Do not invent other checks, and do not rerun a passing gate after no source change.
