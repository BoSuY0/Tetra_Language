# Tetra CLI Cheatsheet

Status: user-facing quick reference. The normative command contract lives in
`docs/spec/policy/cli_contracts.md`.

Run commands from the repository root unless a project path is shown.

The core user compiler workflow is intentionally small: use `check` for fast semantic feedback and
`build` for artifacts. The other commands below are tooling around that workflow; they are not extra
safety levels.

## Bootstrap And Version

```sh
bash scripts/dev/bootstrap.sh
./tetra version
./t version
```

`./t` and `./tetra` are identical native executables. On Linux x86-64, the same bootstrap
command rebuilds both offline. To check the compiler without replacing the launchers, run
`bash scripts/dev/bootstrap.sh --self-host-check`.

## Single-File Workflow

```sh
./tetra check examples/cli/flow/flow_hello.tetra
./tetra build --target linux-x64 -o app examples/cli/flow/flow_hello.tetra
```

Use `run` only when you want build plus host execution in one command:

```sh
./tetra run --target linux-x64 examples/cli/flow/flow_hello.tetra
```

## Project Workflow

```sh
./tetra new app --lock DemoApp
./tetra project sync --check DemoApp
./tetra check DemoApp
./tetra build DemoApp
```

Project discovery prefers `Capsule.t4` over `Tetra.capsule`. Without an input, the CLI looks
for the project entry, then `main.t4`, then `main.tetra`. If you pass the entry file directly,
the project permissions and default target still apply, even without a `module` declaration.
To build a Linux executable for a Web or WASI project, use `--target linux-x64`.

## Workspace Workflow

```sh
./tetra workspace init examples/cli/projects
./tetra workspace add hello_t4 --workspace examples/cli/projects
./tetra workspace list examples/cli/projects --format=json
./tetra workspace check examples/cli/projects
./tetra workspace build --target linux-x64 examples/cli/projects
./tetra workspace test --target linux-x64 examples/cli/projects
./tetra workspace run hello_t4 --workspace examples/cli/projects --target linux-x64 --artifacts=auto
```

Workspace commands run members in dependency order when the member graph is available.
`workspace run --artifacts=auto` refreshes the selected member's lock and generated local dependency
artifacts before running it; the default is strict validation.

## Formatting, Tests, And Docs

```sh
./tetra fmt --check examples/cli/flow/flow_hello.tetra
./tetra fmt --check examples lib runtime/selfhost
./tetra test examples
./tetra test --report=json examples
./tetra doc examples
./tetra doc -o docs/api.md examples
```

The directory check lists all unformatted files and returns a nonzero status if it finds any.
Use `./tetra fmt --write <paths>` only when you intentionally want to rewrite sources.
Formatting preserves standalone and inline comments. If a comment cannot be preserved safely,
the formatter reports `TETRA_FMT001` without writing a partially formatted file.

## Targets, Doctor, And Smoke

```sh
./tetra targets
./tetra targets --experimental
./tetra targets --format=json
./tetra doctor
./tetra doctor --format=json
./tetra smoke --list --format=json
./tetra smoke --list --format=toon
./tetra smoke --target linux-x64 --run=true --report reports/smoke-linux.json
./tetra smoke --target linux-x64 --run=false --report reports/smoke-linux.json --report-format=both
```

The current target truth is documented in `docs/spec/core/current_supported_surface.md`. In JSON
target reports, `run_supported` means `tetra run --target <triple>` is runnable in the current
environment. Native targets require a matching host. `wasm32-wasi` becomes `run_supported: true`
when a supported WASI runner is discoverable. `wasm32-web` becomes `run_supported: true` when a
Chromium-compatible browser runner is discoverable. Missing runners are reported with
`run_unsupported_reason`.

`actor-net` is a program of its own, see its [guide](../../../tools/actor_net/README.md). It runs
the broker used by the Linux x64 distributed actor tests. The broker requires
`--tls-cert`, `--tls-key`, `--client-ca` and `--client-crl`, even on the loopback interface. Its
report is broker telemetry; the suite
`native_actor_net` checks real node processes.

## Cache Cleanup

```sh
./tetra clean
./tetra clean --target linux-x64
```

Use `clean` to remove local `.tetra_cache` and `tetra_cache` directories from the current working
directory. Use `clean --target <triple>` for target-specific cleanup; it removes only
`.tetra_cache/<triple>` and `tetra_cache/<triple>`, leaving cache entries for other targets in
place.

## Interfaces And Objects

```sh
./tetra interface -o examples/flow_hello.t4i examples/cli/flow/flow_hello.tetra
./tetra interface --check -o examples/flow_hello.t4i examples/cli/flow/flow_hello.tetra
./tetra build --emit=object -o app.tobj examples/cli/flow/flow_hello.tetra
./tetra build --link-object app.tobj -o app examples/cli/flow/flow_hello.tetra
```

`.t4i` files carry public API hashes and are validated during graph loading.

## Eco And Artifacts

```sh
./tetra eco verify --target linux-x64 --lock Tetra.lock Capsule.t4
./tetra eco artifacts check --target linux-x64 --lock Tetra.lock Capsule.t4
./tetra eco artifacts build --check --target linux-x64 --lock Tetra.lock Capsule.t4
./tetra eco artifacts build --all-targets --lock Tetra.lock Capsule.t4
./tetra workspace run App --workspace examples/cli/projects --artifacts=auto
tmp_dir="$(mktemp -d)"
./tetra eco pack --project examples/cli/projects/hello_t4/Capsule.t4 -o "$tmp_dir/package.tdx"
./tetra eco unpack "$tmp_dir/package.tdx" -C "$tmp_dir/unpacked"
```

Use `--check` for dry-run artifact validation. Use build modes only when you intend to create or
refresh local artifacts. `workspace run --artifacts=auto` does the same refresh for the selected
workspace member before execution. For `eco pack`, the default without `--project` writes only the
manifest into the Todex archive; use `--project` for a source-bearing project bundle. `.todex` remains accepted as a compatibility alias for local package paths.

## Diagnostics And Reports

```sh
./tetra check --diagnostics=json examples/cli/flow/flow_hello.tetra
./tetra build --diagnostics=json examples/cli/flow/flow_hello.tetra
./tetra test --report=json examples
./tetra test --report=toon examples
```

JSON diagnostics use stable fields for tooling: `code`, `message`, `file`, `line`, `column`,
`severity`, and optional `hint`.

Diagnostic JSON is a single object. The severities are `error`, `warning`, `info`, and `hint`.
`file`, `line`, and `column` appear together when a source position is present.

TOON is opt-in for selected structured reports. JSON remains the default and canonical format, while
`--report-format=both` writes a `.toon` mirror beside the JSON path when that command supports it.

## Which Code Holds Memory

```sh
./tetra run --memory-holders examples/cli/flow/flow_hello.tetra
./tetra build --memory-holders -o server server.t4
kill -URG "$(pidof server)"
```

A program built with `--memory-holders` writes a list to standard error when it ends, and
each time it receives `SIGURG`. Every row has the bytes and blocks that are still in use, then
the calls that led to the allocation, from the innermost one outwards:

```text
memory holders: 391 KiB in use in 301 blocks at the end
     293 KiB       300 blocks  accept (app.t4:10) < forget (app.t4:16) < main (app.t4:23)
      98 KiB         1 block   main (app.t4:22)
```

The 16 largest places have a row of their own. If more memory was in use earlier, a second
list shows its peak. A place whose bytes grow from one `SIGURG` to the next is a leak.

- The list covers the heap (text, lists, records) and `lib.core.wire` buffers. It does not cover
  islands, thread stacks, direct `mmap` calls or the memory of C libraries.
- The calls stop after 12 levels, marked with `...`.
- A forked child writes the list with one of its next allocations after the signal.
- A program that a signal ends, or that calls `exit` of the C library, writes no final list.
- The flag works for native Linux x64 executables, also with `-l` libraries. The program runs
  slower with it. Other builds contain nothing of this.

## Plan250 CLI Evidence

The Wave-A docs closure cites:

- `reports/plan250/cli-tools/targets.json`: supported targets `linux-x64`, `windows-x64`,
  `macos-x64`; runner-gated WASM targets `wasm32-wasi`, `wasm32-web`; no planned targets.
- `reports/plan250/cli-tools/smoke-list.json`: `linux-x64` smoke list with `total: 62`,
  `build_only: false`, and `run_supported: true`.
- `reports/plan250/cli-tools/tetra-test-report.json`: valid empty test report with `total: 0`,
  `passed: 0`, `failed: 0`.

## Release-Maintainer Commands

These repository checks are separate from `./tetra test`.

```sh
bash scripts/dev/verify run --affected
bash scripts/dev/verify run group:quick
bash scripts/release/gate.sh
```

Final release proof must use the release checklist and gate for the active line, not this
cheatsheet.
