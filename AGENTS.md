# Tetra Language

## Go workspace safety

- For direct Go commands outside repo scripts, prefer `/dev/shm` (`tmpfs`) for task-unique
  `GOTMPDIR` and `GOCACHEPROG=tetra-gocacheprog` (RAM-backed cache, zero SSD wear; fallback to
  task-unique `.cache/` dirs if `/dev/shm` is unavailable). Do not use `/tmp`. Remove only
  directories created by the current task. Repository scripts manage their own environment.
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
- For named Go tests, prefer `scripts/ci/verify run <test, file or package>...` over a direct `go test`: it runs them in a sealed copy of the tree with a shared build cache and a 120 s budget, and `scripts/ci/verify show <run> --failures` prints only the failures. A test listed as `skipped (proof: ...)` was proven unchanged since its last recorded pass; add `--fresh` to run it anyway. A passed run may start one background recording of its tests of 45 s or more (`TETRA_VERIFY_FOLLOW_UP=off` stops that). It does not replace the canonical gate.
- Five packages are slow to run whole. Times from the full Go gate: `compiler/tests/memory` about 45 min, `compiler/tests/semantics` 22 min, `compiler` 17 min, `cli/cmd/tetra` 9 min, and `tools/scriptstest/release_v10` 6 min. Every other package runs whole in about 2.5 minutes or less.
- For a focused change in a slow package, run one `go test -run '<regex>' -count=1` call that covers the tests you added or changed and the tests that reach what you touched. Find them with `rg` over that package's test files for the functions, flags, and diagnostics in your diff. Leave whole runs of these packages to the canonical Go gate.
- The two whole-file Unicode conformance tests in `compiler/tests/semantics` (`...BidiCharacterExhaustiveRuntime`, `...LineBreakExhaustiveRuntime`) run only with `TETRA_SURFACE2_EXHAUSTIVE_UNICODE=1`; the range tests beside them are the default sample. Run the whole-file tests before a release, or after a change to Unicode text segmentation.
- Run a repeat or stress check as one `-count=N` call with N of 20 or less. Do not rerun a test in a shell loop to chase a flake; report the failing output.

## Execution efficiency

- Keep lines within the 100-character style limit on first write and run `gofmt` before commits.
- Batch routine shell steps (`gofmt`, style checks, focused tests, `git add`/`commit`) into one
  command instead of separate turns. Rebuild `./tetra` (`scripts/dev/bootstrap.sh`) only when
  compiler or CLI Go sources changed since the last build.
- Run `bash scripts/ci/preflight-fast.sh` before any full canonical gate (`scripts/ci/test.sh`,
  `test-all.sh`) so formatting, style, and fast contract checks fail in seconds. Refresh indexes
  (`scripts/tools/knowledge_graph.sh`) once after edits stabilize and commit before the final gate.
- Do not poll long-running gates every minute; wait in 3-5 minute intervals or until completion.
- Never run concurrent agents in the same checkout. Use a separate `git worktree` from the start
  for parallel work, and run tasks touching overlapping core packages sequentially.
