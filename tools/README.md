# Repository tools

- Use `scripts/ci/verify` for isolated repository checks.
- Use the [standalone Tetra runner](native_verify/README.md) to cross-check source tests.
- Use the [documentation check](native_docs/README.md) after changes of docs or library modules.
- Use the [native asset generator](native_assets/README.md) to reproduce compiler catalogs.
- Use the [native Unicode generator](native_unicode/README.md) to check Surface tables and tests.
- Use [native report validators](native_reports/README.md) for CLI, test, smoke and CI reports.
- Use the [native editor driver](native_editor/README.md) to check LSP sessions and reports.
- Use `go run ./tools/cmd/repo --help` to list documentation and release commands.
- Use `go run ./tools/cmd/dep-lint` to check source boundaries and file budgets.

Run the Go commands from the repository root. Release scripts and the portfolio
checks are documented in [scripts/release](../scripts/release/README.md).
