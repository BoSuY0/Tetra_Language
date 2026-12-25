# Tetra Language

## Owner decisions

- Tetra compiles itself, and everything new is written in Tetra. The Go compiler and its tools left
  this repository; their last revision is `5c8c34e18`. Never add Go code, a Go command or a tool
  that needs Go. `scripts/ci/preflight-fast.sh` refuses `.go` files.
- This repository holds the language: the compiler, the standard library and their tools.
  Application code for backends lives in its own repositories next to this one: `tetra-pg`,
  `tetra-redis`, `tetra-auth`, `tetra-service` and `tetra-edge`. Do not add database clients,
  login code or service frameworks here.

## Workspace and style

- After every change in `tetra-compiler/`, run `bash scripts/dev/bootstrap.sh`. It rebuilds and
  checks `./tetra` and `./t` in about 5 seconds. Without it you test the old
  compiler. After a change in `lib/` or in a file that the compiler embeds, run
  `bash scripts/dev/reseed.sh` first and commit the changed indexes, pins and seed.
- Run at most 8 Tetra compiler processes at once (about 50 MiB each).
- Do not use `/tmp`. Repository scripts own their environment.
- Keep lines within 100 characters and run `./tetra fmt --check` on changed Tetra files. Existing
  longer lines are counted in `tools/source_rules/rules.entries`; these counts may only go down.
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
  optionally for broad project navigation (see
  `docs/tooling/knowledge_graph_workflow.md`), and `./tetra inspect symbols [PATH...] --format=json`
  for exact Tetra symbols. Always verify decisive claims against current source.

## Local task execution

- Run routine local edits, formatting, builds, tests and index refreshes within the requested
  scope without asking for confirmation. Respect explicit limits on load and endurance tests.
- A `/goal` draft names the exact checks to run. It includes a complete suite only when the user
  agreed to that run. It then specifies a local commit of only the task's changes unless the
  user forbids commits. A draft does not authorize a commit.
- If the user explicitly requests that commit directly or in a submitted `/goal`, make it
  without asking again. If commits are forbidden, finish the permitted checks and report
  the blocked gate once without asking for an exception.

## Validation

- `scripts/dev/verify` is the test core for every test. Its guide is
  `tools/native_verify/README.md`. Use `run NAME...` for named tests, `run --affected` for the
  tests that reach your changes, `run group:quick` for a short general check (about a minute) and
  `show last --failures` for the complete output of failures. New tests are Tetra programs or
  case books with a row in `tools/native_verify/tests.entries`, never JavaScript or Python.
- Run only the tests that your change can break. A complete suite needs the user's permission
  for that run: `scripts/dev/verify full`, `scripts/dev/bootstrap.sh --self-host-check`, the
  native CI gate and the release gates. A script of your own that chains such commands or repeats their work also
  counts. Ask for one before a release or a large push, or after a large merge.
- One permission covers one run on the final state. After a failure, rerun only what failed. If a
  quick check refuses to run, fix or report the cause. Never start a complete suite instead.
- Before a complete suite, run `bash scripts/ci/preflight-fast.sh` so formatting, line-length, and
  fast contract checks fail in seconds. Refresh indexes (`scripts/tools/knowledge_graph.sh`) once
  after edits stabilize and commit before the run.
- Search for unknown memory errors only with `scripts/dev/verify search memory`, and write no
  scripts of your own for it. Use the short search (one minute) after an edit and one long search
  (`--budget=10m`) at the end of the work. If it lacks a case, add a piece to
  `testdata/selfhost/shapes/pieces.txt`.
- For a repeat or stress check use `--fresh` with the test name, at most 20 times. Report failing
  output instead of chasing flakes.
