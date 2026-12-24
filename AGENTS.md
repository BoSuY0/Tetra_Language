# Tetra Language

## Go workspace and style

- Before a direct Go command outside a repository script, create separate task-unique `GOCACHE`
  and `GOTMPDIR` directories under `.cache/` and remove only those directories when done. Do not
  use `/tmp`. Repository scripts own their environment.
- Run at most 4 `tetra build` or compiler processes at once (~700 MiB RAM each).
- Keep lines within 100 characters and run `gofmt` before committing. Rebuild `./tetra` with
  `bash scripts/dev/bootstrap.sh` only when compiler or CLI Go sources changed.
- Never run concurrent agents in the same checkout; use a separate `git worktree` from the start
  for parallel work, and run tasks touching overlapping core packages sequentially.
- The SSD of this computer wears out, and `tetra build` syncs every output to it. Put programs,
  logs and test data of the Tetra tools that you delete afterwards into a new directory from
  `mktemp -d /dev/shm/tetra-XXXXXXXX`, at most 2 GB, and remove it at the end. Run tests through
  `scripts/dev/verify` and rebuild with `scripts/dev/bootstrap.sh`: both already do this. The
  disk is only for results to keep and for tests of a real file system.

## Search and navigation

- Never pass `.cache` (>100 GB) or the whole `docs` tree (`docs/contracts/release` is ~12 GB) to
  `rg`, `grep -r`, or `find`. Name the narrowest directory (for example, `docs/spec`); for
  versioned snapshots, list with `ls` and read only the target file.
- Default to `rg` in the narrowest directory for local lookups. Use Graphify and CodeGraph
  optionally for broad project navigation or Go impact analysis (see
  `docs/tooling/knowledge_graph_workflow.md`), and `./tetra inspect symbols [PATH...] --format=json`
  for exact Tetra symbols. Always verify decisive claims against current source.

## Local task execution

- Run routine local edits, formatting, builds, tests and index refreshes within the requested
  scope without asking for confirmation. Respect explicit limits on load and endurance tests.
- When drafting a `/goal` that includes the final gate, specify a local commit of only the
  task's changes unless the user forbids commits. A draft does not authorize a commit.
- If the user explicitly requests that commit directly or in a submitted `/goal`, make it
  without asking again. If commits are forbidden, finish the permitted checks and report
  the blocked gate once without asking for an exception.

## Validation

- Before any heavy gate, run `bash scripts/ci/preflight-fast.sh` so formatting, line-length, and
  fast contract checks fail in seconds. Refresh indexes (`scripts/tools/knowledge_graph.sh`) once
  after edits stabilize and commit before running the final gate.
- Canonical Go gate: `bash scripts/ci/test.sh` (sharded by default; add `--fresh` to bypass the
  Go result cache, or `--knowledge-graph-focused` for graph/context tooling changes). Broader
  acceptance: `bash scripts/ci/test-all.sh --quick | --full | --stabilization`.
- For named Go tests, `scripts/ci/verify run <targets>...` runs in a sealed copy with a shared
  cache (`--fresh` bypasses proof skips; `verify show <run> --failures` prints failures).
- Five packages are heavy to run whole: `compiler/tests/memory`, `compiler/tests/semantics`,
  `compiler/driver`, `cli/internal/cmd`, and `tools/scriptstest/release_v10`. Target them with focused
  `-run '<regex>'` calls during iteration and leave full runs to the canonical gate.
- Run repeat or stress checks as one `-count=N` call (`N <= 20`), never in a shell loop; report
  failing output instead of chasing flakes.
