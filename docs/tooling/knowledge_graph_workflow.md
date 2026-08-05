# Knowledge graph workflow

Tetra uses two complementary local indexes and one compiler-owned export.

- `graphify update .` maintains the durable graph for Go, documentation, contracts,
  Tetra sources, release evidence, and explicit cross-domain links.
- Project-local CodeGraph answers current-Go questions: callers, callees, call paths,
  impact analysis, and affected tests. Its `.codegraph/` database is disposable and
  remains outside Git.
- `tetra inspect symbols [PATH...] --format=json` is the canonical, tool-neutral
  Tetra source. It uses the compiler frontend and emits `tetra.symbol-graph.v1`.

Critical conclusions from either index must be checked against the source anchor.
CodeGraph is not release evidence or long-term architectural memory.

## Local setup

Install CodeGraph only inside this repository:

```sh
npm install --prefix .codegraph-tool @colbymchenry/codegraph@1.5.0
./.codegraph-tool/node_modules/.bin/codegraph telemetry off
./.codegraph-tool/node_modules/.bin/codegraph init .
```

The local Codex MCP entry belongs in ignored `.codex/config.toml`:

```toml
[mcp_servers.codegraph]
command = "sh"
args = ["-lc", "exec ./.codegraph-tool/node_modules/.bin/codegraph serve --mcp"]
```

The verified Graphify fork is pinned at
`BoSuY0/graphify@fb20a642fba01ca2a5dc9bed5c3e8d6181db78e1` until
[upstream PR #2491](https://github.com/Graphify-Labs/graphify/pull/2491) is released.
During fork development, set `GRAPHIFY_TETRA_BIN` to a verified compiler binary.
Normal user-facing operation remains exactly:

```sh
graphify update .
```

## Acceptance and limits

The known-answer corpus is
`docs/contracts/knowledge_graph_baseline.v1.json`. CodeGraph is accepted only when
all seven Go checks pass and watcher tests cover change, rename, and deletion. The
combined gate is 12/12.

`graphify-out/graph.json` has a 112 MiB warning threshold and a 128 MiB hard release
limit. Remove proven generated noise before proposing a contract limit change.
`reports/`, `.workflow/`, `dumps/`, `graphify-out/`, and cache directories are not
Tetra symbol-export inputs. `graphify-out/` is reproducible local state and is not
committed.

The link manifest is `docs/contracts/knowledge_graph_links.v1.json`. Only exact,
repo-relative, unique endpoints are accepted. Conceptual Tetra-to-Go relations are
never inferred from similar names.
