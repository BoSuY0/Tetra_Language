<p align="center">
  <img src="docs/assets/readme/tetra-language-hero.svg" alt="Tetra Language minimal static banner" width="100%">
</p>

# Tetra Language (v1.0.0)

<p align="center">
  <img alt="version"
       src="https://img.shields.io/badge/TETRA-v1.0.0-10b981?style=for-the-badge&labelColor=0f172a">
  <img alt="syntax" src="https://img.shields.io/badge/T4_primary-38bdf8?style=for-the-badge&label=SYNTAX&labelColor=0f172a">
  <img alt="memory" src="https://img.shields.io/badge/ownership_%2B_effects-facc15?style=for-the-badge&label=SAFETY&labelColor=0f172a">
  <img alt="actors" src="https://img.shields.io/badge/async_task_actor-a78bfa?style=for-the-badge&label=RUNTIME&labelColor=0f172a">
</p>

> <span style="color:#059669"><strong>A green-path systems language</strong></span>
> for explicit effects, ownership-aware memory, actor/task concurrency, and
> native execution. The local source profile is **v1.0.0** on Linux x86-64.

Tetra is being built around a small rule: **make the compiler-visible truth
reviewable**. Effects are written down, memory evidence is projected from
compiler-owned facts, and target/runtime claims stay narrow until gates prove
them.

```tetra
func greeting() -> String:
    return "Hello from Tetra!\n"

func main() -> Int
uses io:
    print(greeting())
    return 0
```

---

## Shape

<p>
  <span style="color:#059669"><strong>Checked surface.</strong></span>
  <span style="color:#334155">Tetra is usable today as a local compiler/tooling profile, not as a broad v1 promise.</span>
</p>

| Part | Tetra shape |
| --- | --- |
| Functions | `func name(args) -> Type:` |
| Effects | `uses io`, explicit capability-style boundaries |
| Memory | ownership, borrow, consume, `inout`, conservative unsafe edges |
| Concurrency | async, task, and actor model |
| Source | `.t4` first; legacy `.tetra` examples still run |
| Current profile | `v1.0.0` local compiler and tools |
| Main target line | `linux-x64` production baseline; other targets are gated by evidence |
| Proof style | validators, reports, smoke artifacts, and explicit nonclaims |

---

## Try it

<p>
  <span style="color:#0ea5e9"><strong>Fast path.</strong></span>
  Bootstrap the CLI, check the canonical Flow example, then build it.
</p>

On Linux x86-64, build from the repository root. You need Bash, GNU coreutils,
binutils, diffutils, grep, gzip and flock (util-linux). The verified Tetra seed
builds both `./tetra` and `./t` offline. No Go installation is needed.

```sh
bash scripts/dev/bootstrap.sh
./t doctor
./tetra check examples/cli/flow/flow_hello.tetra
./tetra build --target linux-x64 -o app examples/cli/flow/flow_hello.tetra
./t test examples/cli/smoke/basic/tooling_tests.tetra
```

Run `./t test lib examples packages` for the checkout's Tetra tests.
See [the native compiler guide](tetra-compiler/README.md) for reproducible
rebuilds, target tools, and the separate reference and recovery procedure.

`check` and `build` are the core user workflow: `check` gives the same
semantic safety feedback without writing an artifact, and `build` emits the
program. `run`, `test`, `smoke`, metadata, and release commands remain tooling
around that workflow, not extra safety levels.

Use `./tetra prove examples/cli/contracts/main.t4` to check integer contracts
and nonzero divisors. See [static checks](docs/spec/static_checks.md) for
`where`, scoped permissions, consent, and editor fixes.

Run the built executable when you want to see the program output:

```sh
./app
```

Expected output:

```text
Hello from Flow!
```

For a Linux x64 build with debug information, pass `-g` (or `--debug`):

```sh
./tetra build -g --target linux-x64 -o app-debug examples/cli/flow/flow_hello.tetra
gdb -ex 'break main' -ex run ./app-debug
```

Use the internal linker for this build. GDB can show source lines, parameters,
and locals. The ELF symbol table also lets `perf report` name Tetra functions.

Linux x64 executables use the releasing global allocator by default. Use
`--allocator=global` to require it. Use `--allocator=arena` only when heap
allocations may stay live until the process exits. A freestanding build can
use `--allocator=none` to reject heap allocation.
`tetra run` accepts `--allocator=global` and `--allocator=arena`.

For scoped allocation, import `lib.core.allocator`. Implement `Allocator`
to supply a block for a callback. `GlobalAllocator` uses the global heap,
and `Slab` uses a fixed block size and alignment. Use an `island` block when
all storage can be released together. See
[the allocator example](examples/cli/core/memory/allocator.t4).

---

## Install

Use these commands once the matching `v1.0.0` packages are published.
For an offline build from this checkout, run `bash scripts/dev/bootstrap.sh`.

Linux x64 release installer:

```sh
curl -fsSL https://github.com/BoSuY0/Tetra_Language/releases/download/v1.0.0/install.sh | bash
tetra version
```

Container package:

```sh
docker run --rm ghcr.io/bosuy0/tetra-language:1.0.0 tetra version
```

Homebrew on Linux x86-64 (the v1.0.0 formula builds from the native seed without Go):

```sh
brew tap BoSuY0/tetra
brew install tetra
tetra version
```

The binary release baseline is `linux-x64`. Other target/runtime claims remain
gated by the evidence named in the release docs. Private release downloads need
a GitHub token; see `docs/user/start/install.md`.

The native compiler built from this checkout includes `lib.core` and the runtime
providers. Outside the source tree, `tetra doctor` verifies the embedded files.
You can build programs with `import lib.core.math` without cloning Tetra.

---

## Syntax at a glance

```tetra
func double(x: Int) -> Int:
    return x * 2

func main() -> Int
uses io:
    let value: Int = double(21)
    print("value = 42\n")
    return value
```

---

## What is current now

| Area | Current truth |
| --- | --- |
| Compiler profile | `v1.0.0` local compiler and tools |
| Release truth | `docs/spec/core/current_supported_surface.md` |
| Core CLI workflow | `check`, `build` |
| [Developer tools](docs/tooling/developer_workflows.md) | CLI, editors, and package management |
| Memory/Islands evidence | `MemoryFactGraph`, `tetra.memory-report.v1`, `validate-island-proof`, `--islands-debug`, proof-fuzz, leak/resource, and integrated `memory-islands-surface-production-gate.sh` evidence; no broad "Memory 100%" claim |
| Async/tasks/actors | current local async/task/actor behavior with explicit support boundaries |
| Targets | `linux-x64` is the production Linux baseline; macOS/Windows are build-only unless target evidence says otherwise |
| Standard library | release-covered `lib.core.*` helpers plus explicit experimental surfaces |

---

## Docs

See the [documentation index](docs/README.md) and
[repository architecture](docs/architecture/ARCHITECTURE.md).

| Topic | File |
| --- | --- |
| Language tour | `docs/user/start/language_tour.md` |
| Install | `docs/user/start/install.md` |
| Flow syntax | `docs/spec/flow/flow_syntax_v1.md` |
| Ownership/effects | `docs/user/platform/ownership_effects_guide.md` |
| Async/actors | `docs/user/platform/async_actors_guide.md` |
| Standard library | `docs/user/platform/standard_library_guide.md` |
| Examples | `docs/user/reference/examples_index.md` |
| Current surface | `docs/spec/core/current_supported_surface.md` |
| Memory/Islands/Surface release scope | `docs/release/surface/memory_islands_surface_scope.md` |
| Release gate | `scripts/release/gate.sh` |
| Brand & SVG logos | `docs/assets/branding/README.md` |
| v1.0 scope | `docs/spec/flow/v1_scope.md` |

---

## Roadmap, concretely

<div style="border:1px solid #bbf7d0; border-left:8px solid #10b981; background:#f0fdf4; padding:18px 22px; border-radius:14px; margin:14px 0 22px;">
  <p style="margin:0 0 10px 0; font-size:18px;">
    <span style="color:#047857"><strong>Roadmap focus:</strong></span>
    make the current surface sharper, then promote only slices backed by tests,
    validators, reports, and release artifacts.
  </p>
  <p style="margin:0;">
    <span style="color:#10b981"><strong>Near term:</strong></span>
    harden what is already current.
    <span style="color:#f59e0b"><strong>Next:</strong></span>
    grow evidence-backed language/runtime slices.
    <span style="color:#ef4444"><strong>Not yet:</strong></span>
    avoid v1-style overclaims until gates pass.
  </p>
</div>

<table>
  <thead>
    <tr>
      <th align="left">Track</th>
      <th align="left">Concrete next direction</th>
      <th align="left">Gate before claim</th>
    </tr>
  </thead>
  <tbody>
    <tr>
      <td><span style="color:#0369a1"><strong>Syntax</strong></span></td>
      <td>Keep <code>T4</code> / Flow indentation as the primary source shape; keep legacy <code>.tetra</code> examples running.</td>
      <td><span style="color:#0f766e"><strong>Flow-only validation</strong></span> plus docs/examples smoke.</td>
    </tr>
    <tr>
      <td><span style="color:#7c3aed"><strong>Types</strong></span></td>
      <td>Grow constrained generic functions, static protocol conformance, enums, optionals, extensions, and modules.</td>
      <td><code>go test ./compiler/... -run 'Type|Inference|Enum|Optional|Protocol|Extension|Module|Generic|Conformance' -count=1</code></td>
    </tr>
    <tr>
      <td><span style="color:#059669"><strong>Memory</strong></span></td>
      <td>Keep ownership/borrow/unsafe facts compiler-owned; continue narrow slices like bounds, FFI, storage, async, dynproto, and fuzz oracle evidence.</td>
      <td><span style="color:#047857"><strong>memory report/fuzz validators</strong></span> plus focused compiler gates.</td>
    </tr>
    <tr>
      <td><span style="color:#c2410c"><strong>Async/tasks/actors</strong></span></td>
      <td>Harden cooperative task handles, task-group cancellation, actor mailbox behavior, and Linux-x64 distributed actor evidence without claiming full structured concurrency.</td>
      <td>async/task/actor compiler tests plus smoke artifacts.</td>
    </tr>
    <tr>
      <td><span style="color:#0891b2"><strong>Standard library</strong></span></td>
      <td>Expand practical <code>lib.core.*</code> helpers for IO, memory, collections, filesystem, net, HTTP, JSON, PostgreSQL wire frames, time, sync, and async.</td>
      <td>stdlib docs, smoke examples, API docs validation.</td>
    </tr>
    <tr>
      <td><span style="color:#2563eb"><strong>Targets</strong></span></td>
      <td>Keep <code>linux-x64</code> as the production baseline; promote linux-x86/x32, macOS, Windows, WASI, and Web only with target-specific build/runtime evidence.</td>
      <td>target smoke reports and <code>validate-linux-native-targets</code> / release validators.</td>
    </tr>
    <tr>
      <td><span style="color:#334155"><strong>Tooling</strong></span></td>
      <td>Keep CLI, LSP, JSON diagnostics, reports, manifests, and release gates boring and reproducible.</td>
      <td><code>go test ./cli/... ./tools/... -count=1</code> plus manifest/docs validators.</td>
    </tr>
    <tr>
      <td><span style="color:#e11d48"><strong>v1.0</strong></span></td>
      <td>Treat <code>v1.0.0</code> as future until version preflight, safety closure, runtime/backend/target gates, docs, and handoff evidence are fresh.</td>
      <td><code>scripts/release/gate.sh</code> after version promotion.</td>
    </tr>
  </tbody>
</table>

### Non-goals until proven

<div style="border:1px solid #fecaca; border-left:8px solid #ef4444; background:#fff1f2; padding:16px 20px; border-radius:14px; margin:14px 0 20px;">
  <p style="margin:0 0 8px 0;">
    <span style="color:#dc2626"><strong>Do not claim yet:</strong></span>
  </p>
  <ul style="margin-top:0; margin-bottom:0;">
    <li>no broad memory-safety or <strong>"Memory 100%"</strong> claim;</li>
    <li>no arbitrary unsafe pointer safety claim;</li>
    <li>no C++/Rust performance or parity claim;</li>
    <li>no full async lifetime or structured concurrency proof;</li>
    <li>no cross-target runtime claim without target-specific evidence;</li>
    <li>no full native Actor production claim without the separate production verdict.</li>
  </ul>
</div>

---

## Current line

<p>
  <span style="color:#10b981"><strong>Tetra source is at v1.0.0.</strong></span>
</p>

See the [local promotion checklist](docs/checklists/v1_0_release_gate.md).
