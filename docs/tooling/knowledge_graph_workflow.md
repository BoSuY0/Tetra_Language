# Knowledge graph workflow

For task-relevant code intelligence, use checkout-bound Graphify and CodeGraph
indexes and verify decisive conclusions against current source. If an index is
stale or unavailable, use targeted source navigation and report the coverage gap.
Do not start a task-lifecycle service merely to inspect or change source.

The local index entry point is:

```sh
bash scripts/tools/knowledge_graph.sh check
bash scripts/tools/knowledge_graph.sh refresh
```

With no arguments the script runs `refresh`. Neither mode performs semantic extraction
or sends repository data to an
external service. Use the entry point directly for graph diagnosis,
repair, or its own verification.

## Routine behavior

`check` does not change repository state. It takes the same process lock as
`refresh`, redirects Graphify detection cache and document conversion output to
an isolated temporary directory, validates the current Graphify artifacts, and
reads CodeGraph status. It reports these states separately:

- `local-stale`: local AST or manifest maintenance is required.
- `semantic-stale`: semantic nodes exist but no longer match current source.
- `semantic-uncovered`: no current semantic layer exists. This is a coverage gap,
  not local-index staleness.
- `stale-graph-sources`: graph data refers to a deleted, excluded, or out-of-root
  source.
- `index-errors` and `walk-errors`: the index or source scan is incomplete.

JSON output contains counts and bounded path samples by default. Use
`--full-details` only when diagnosis requires every reported path.

`refresh` is local-only. It performs these steps under one exclusive lock:

1. Quarantine corrupt generated Graphify JSON under
   `.cache/knowledge-graph-repair/`.
2. Run the verified Graphify runtime in AST-only mode.
3. Remove nodes for deleted, excluded, and out-of-root sources.
4. Remove stale semantic nodes while preserving current AST nodes.
5. Clear obsolete semantic manifest stamps and rebuild local graph communities.
6. Resolve and materialize the declared repository-link manifest.
7. Synchronize the pinned repository-local CodeGraph index.
8. Write a content-bound source index and freshness receipt.

Routine AST maintenance reindexes only changed paths. A full local rebuild is
reserved for a missing or invalid index. After Graphify writes the graph, the
entry point applies compact JSON serialization to keep generated size below the
repository limits. It drops no nodes and only links whose endpoints do not exist.

For numeric JSON snapshots under `docs/contracts/release/`, local navigation
keeps only the highest version for each contract stem and schema role. Older
snapshots remain tracked and authoritative on the filesystem. The graph omits
their redundant property-level AST nodes as generated historical noise.

After a successful refresh, `semantic-stale` must be empty. Files that no longer
have a current semantic layer move to `semantic-uncovered`. Do not use semantic
results for those files. Use current source, local AST data, CodeGraph, or the Tetra
symbol export instead.

Do not edit `graphify-out/graph.json`, its manifest, source index, or receipt by
hand. The entry point repairs only generated index state. It does not change source
files.

## Local-only boundary

The entry point enforces the local boundary instead of relying on command names:

- It invokes Graphify through the current verified `graphifyy==0.9.33` Python
  runtime.
- It accepts CodeGraph only from the matching platform package under
  `.codegraph-tool/node_modules/` and requires version `1.5.0`.
- It does not use the CodeGraph npm shim, a global executable, or `CODEGRAPH_BIN`.
- It sets `CODEGRAPH_NO_DOWNLOAD=1`, `CODEGRAPH_NO_UPDATE_CHECK=1`,
  `CODEGRAPH_TELEMETRY=0`, and `DO_NOT_TRACK=1` for CodeGraph status and sync.
- If a required local tool is missing or has the wrong version, it fails or reports
  the tool unavailable. It does not install or download anything.

The hosted gate verifies the public source archive for
`Graphify-Labs/graphify@fb20a642fba01ca2a5dc9bed5c3e8d6181db78e1` from
[upstream PR #2491](https://github.com/Graphify-Labs/graphify/pull/2491).
During fork development, set `GRAPHIFY_TETRA_BIN` to a verified compiler binary.

Tetra edits require a full compiler batch because references can cross files.
The importer hashes case-sensitive symbol identities and retains public file and
built-in anchors. It keeps parallel compiler references and shortens long graph
IDs consistently in full and targeted updates. Use labels to find long symbols.
A full update also drops links to undefined nodes, such as standard library imports.

- The Tetra extractor uses `GRAPHIFY_TETRA_BIN`, then the bootstrapped `./tetra`,
  then `tetra` on `PATH`, then `go run ./cli/cmd/tetra` with a `go.work`.
  Changing the compiler command or binary forces a full symbol refresh.
  A file-only fallback fails the refresh.
- `TMPDIR` must resolve outside the checkout. Inside it, the patch rebuild reports
  `No code files found` and the update aborts without changing the graph.

A graph rewrite also removes the materialized repository links for every path it
touches. `refresh` restores them in its own step; a direct targeted update must
rematerialize them before the cross-domain baseline queries are meaningful.

CodeGraph installation is an explicit setup action, not a routine task action:

```sh
npm install --prefix .codegraph-tool @colbymchenry/codegraph@1.5.0
```

With the bundle installed, `refresh` initializes an empty default CodeGraph index
before syncing. It does not install Git hooks or replace existing index files.
If the local bundle is absent, continue with targeted source navigation. Do not
install it only to satisfy `check`.

## Index roles

- Graphify maps Go and Tetra sources, documentation, contracts, release evidence,
  and explicit cross-domain links. Its local AST layer is maintained by `refresh`.
- Project-local CodeGraph answers current Go caller, callee, call-path, impact, and
  affected-test questions.
- `./tetra inspect symbols [PATH...] --format=json` is the authoritative compiler
  export for exact Tetra symbols. After compiler or CLI source changes, first run
  `bash scripts/dev/bootstrap.sh`.

Use direct Graphify or CodeGraph commands only for diagnosis or explicit setup.
Verify source anchors before graph evidence controls an edit, safety or authority
decision, or completion claim. For an exhaustive target set, use a canonical
manifest or enumerate the filesystem in addition to graph navigation.

## Receipts and repair

The source index beside `graph.json` binds its source lists to the graph SHA-256,
size, and modification time. The freshness receipt binds the current Git worktree,
Graphify graph, manifest, and reported state. An unchanged `check` can validate the
receipt without a full scan. A changed worktree or artifact invalidates it.

For a large prune set, the streaming rewrite parses each graph item once. It does
not perform a token scan for every removed node. This keeps historical-contract
pruning bounded as the repository grows.

Missing or corrupt generated artifacts produce explicit index errors. `refresh`
can rebuild a missing index. It moves corrupt JSON to a recoverable repository-local
quarantine before rebuilding. A symbolic-link artifact is rejected and is never
followed or replaced automatically.

## Acceptance and limits

The focused canonical gate for knowledge-graph tooling
runs formatting, line-length, both graph-tool regression suites, and the
known-answer baseline:

```sh
bash scripts/ci/test.sh --knowledge-graph-focused
```

Run the full `bash scripts/ci/test.sh` Go gate only when Go behavior or a
cross-cutting acceptance contract can change. Do not add that unrelated gate to
an isolated graph-tooling change.

The versioned known-answer corpus is
`docs/contracts/knowledge_graph_baseline.v1.json`. It contains stable queries and
expected anchors, not a mutable commit, graph size, or node count.

Every `codegraph callers` query in the corpus passes an explicit `--limit`. The
command defaults to twenty results, which silently truncates a hot symbol's caller
set and turns a healthy index into a baseline failure.

`graphify-out/graph.json` has a 112 MiB warning threshold and a 128 MiB hard release
limit. Remove proven generated noise before proposing a contract limit change.
`reports/`, `.workflow/`, `dumps/`, `graphify-out/`, and cache directories are not
Tetra symbol-export inputs. `graphify-out/` is reproducible local state and is not
committed.

The link manifest is `docs/contracts/knowledge_graph_links.v1.json`. Only exact,
repository-relative, unique endpoints are accepted. Conceptual Tetra-to-Go
relations are never inferred from similar names. `refresh` replaces only links
with the `repository-link` origin. It preserves extracted links and rejects a
missing or ambiguous endpoint. Declared links are part of the local graph layer,
not semantic extraction.
