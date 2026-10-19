# Tetra Language

## Go workspace safety

- Before a direct Go build, test, run, or generation command outside a repository script, create separate task-unique `GOCACHE` and `GOTMPDIR` directories under the repository root's `.cache/` directory and set both variables. Do not use `/tmp`. Repository scripts own their environment. Remove only directories created by the current task.
- Run at most 4 `tetra build` or compiler processes at once. Each one can use about 700 MiB of RAM.

## Search scope

- Never pass `.cache` or the whole `docs` tree to `rg`, `grep -r`, or `find`. `.cache` holds task caches of over 100 GB, and `docs/contracts/release` holds about 12 GB of versioned snapshots.
- Name the narrowest directory, such as `docs/spec`. The `.ignore` files hide `.cache` and the `*.vN.json` snapshots under `docs/contracts/release` from `rg`. To read a snapshot, find the latest version with `ls` and pass that one file's path.

## Code intelligence

- Use Graphify for broad project navigation. Use CodeGraph for Go symbols, callers, callees, call paths, impact, and affected-test candidates. For exact Tetra symbols, use `./tetra inspect symbols [PATH...] --format=json`; after compiler or CLI source changes, first rebuild the local CLI with `bash scripts/dev/bootstrap.sh`.
- Use only current checkout-bound index results. A graph is not an exhaustive inventory or completion proof. Verify decisive claims against current source. Use a canonical manifest or filesystem enumeration for a complete target set.
- Follow `docs/tooling/knowledge_graph_workflow.md` for the repository entry point, index roles, repair, setup, coverage states, and failure handling. Do not use stale semantic nodes to guide a change.

## Validation

- Run focused checks first. Use `bash scripts/ci/test.sh` for the canonical Go gate. For changes limited to knowledge-graph or repository-context tooling, use `bash scripts/ci/test.sh --knowledge-graph-focused`; add the Go gate only when Go behavior or a cross-cutting acceptance contract can change.
- Use `bash scripts/ci/test-all.sh --quick` for cross-cutting local changes, `--full` for repository-wide completion claims or current acceptance that requires it, and `--stabilization` only for release or stabilization evidence.
