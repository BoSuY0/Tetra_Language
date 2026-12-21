# Native developer checks on Linux x64

These actions compare parts of [fast preflight](../../scripts/ci/preflight-fast.sh)
and [self-host checks](../../scripts/dev/selfhost.sh).
They do not grant a full preflight pass. Keep the required script, including
Go formatting for maintained Go sources, line limits, architecture and trust
checks, structure tests and the optional clean-tree requirement.

Use a trusted checkout and an independently verified bundled compiler.
Set `pin` to its SHA-256 from the reviewed
[bootstrap profile](../native_bootstrap/linux-x64.json). Use a private
working directory outside the checked source roots. Each action requires
a fresh destination. No action rewrites source in the checkout.

```sh
PATH='' "$compiler" build -I tetra-compiler -I . tools/native_preflight/main.t4 -o "$work/dev"
PATH='' "$work/dev" audit
PATH='' "$work/dev" cli "$compiler" "$pin" "$work/cli"
PATH='' "$work/dev" format "$compiler" "$pin" "$work/format"
```

`audit` compares the preflight and self-host scripts, four CLI test files,
five JS files, the assembly inputs, three code model sources, the Go
Capsule parser and both native Capsule control files with their reviewed
hashes. It also pins the CI source plan, scripts, Linux workflow and reference
options. Run it in the source checkout.
The test actions need neither those source files nor a Go or Node executable.

For the isolated `routes` comparison, see the [installation trial](../native_launch/README.md).
This action uses the launcher and fixture driver hashes instead of a seed and index.

## Source-only CI comparisons

Use the trusted pair and proof directory from the
[installed suite](../native_launch/README.md#compare-the-sealed-source-suite).
The native comparison requires only the compiler and its sibling `coordinator`.
The driver mounts three sealed roots and the pinned registry in fresh namespaces.
No child has the host PATH, a checkout, or access to the other lane.

```sh
PATH='' "$work/dev" audit
PATH='' "$work/dev" source-ci native "$proof" "$work/compiler" "$pin" "$work/native-ci"
```

For a separate optional reference only, place the same compiler in a fresh
private directory `ref`. Use fresh private Go cache and scratch directories under
`.cache/` and remove those two directories after the build. Record the reference
binary hash independently for `ref_sha`.

```sh
CGO_ENABLED=0 GOENV=off GOMAXPROCS=4 GOPROXY=off GOTOOLCHAIN=local \
    GOCACHE="$private_cache" GOTMPDIR="$private_tmp" \
    go build -p 4 -mod=readonly -buildvcs=false -trimpath -ldflags='-s -w' \
    -o "$ref/repo" ./tools/cmd/repo
PATH='' "$work/dev" source-ci "$ref_sha" "$proof" "$ref/compiler" "$pin" "$work/reference-ci"
```

Quick, full and stabilization each use one worker and write
`tetra-test-report.json`. Full and stabilization reopen that report without a
compiler. Linux uses four jobs and writes `native-tests.json`. The full control
removes S048 and adjusts both totals and durations. Both readers must reject
it for the missing result. Keep the two destinations and both manifests.
The isolated stages do not run test-all or issue a CI summary. The approved
source gate uses `--timings` for Linux only. It must publish a v4 receipt
binding the exact compiler stderr after the attempt ID. The serial stages
remain untimed v2 runs. No test executes twice to collect timings.

### Linux timing trial

```sh
PATH='' "$work/dev" source-ci timed "$proof" "$work/compiler" "$pin" "$work/timed"
```

This separate trial checks all 1,075 pinned source files before and after
execution. It requires the approved inventory and graph. It runs the tests
once with four jobs and `--timings`. Only the compiler sees the test command.
The coordinator checks the shortened control and then the actual saved
`linux/native-tests.json` against the inventory and declarations. The
driver forwards the exact compiler timing line to stderr on success.
Keep the proof immutable. This experimental path does not publish a
source-gate receipt or replace the required CI job.

## Self-host command flags

Use the raw Linux x64 seed from the verified bootstrap and the seed's own
standard index. Retain this index with the seed for tests outside Git.
To export the original once, use:

```sh
rev=fa82e37fb6f6a58db3ab1f3f64e8d28dc3ee8398
git show "$rev:tetra-compiler/runtime/standard.index" > "$work/standard.index"
PATH='' "$work/dev" commands "$seed" "$work/standard.index" "$compiler" "$pin" "$work/cases"
PATH='' "$work/dev" isolated "$seed" "$work/standard.index" "$compiler" "$pin" "$work/isolated"
```

`commands` checks both native profiles from
[command_flags.mjs](../../testdata/selfhost/command_flags.mjs). It pins the
raw seed and index before launch. It places 24 inputs from the verified
bundle beside the seed for the OS import, heap and fault handlers. The
ordered digest list must match the seed revision's toolchain index.
Substituting today's standard index must fail before call one.

- Both stages: 23 calls each. Check the option terminator, release, target,
  optimization and output flags, interface-only mode, empty and literal
  guest arguments, eleven invalid combinations, Todex materialization,
  and project and member selection. Require exact output, exit and either
  empty stderr or a nonblank diagnostic for each rejection.
  Verify each Todex signature, reject a truncated copy and compare the
  exact payload across stages. The private caches have distinct test keys.
  Do not export their contents.
- Bundled stage only: 17 more calls. Check twelve invalid actor options,
  an explicit target, size optimization and which retained image runs.
  Two additional calls build and run a Tetra decoy in place of the shell
  stub. The decoy must exit 43. The real program must print the greeting
  and exit 17 both during `run` and when invoked directly.

Each launch records its environment as NUL-separated entries. Both stages
use empty PATH, including the raw seed for which the JS test inherits PATH.
Only the last two calls use the private decoy directory. TMPDIR is the
case directory and XDG_CACHE_HOME its cache child. GOMAXPROCS is 2.
The two profiles share a 45-second monotonic deadline for their calls.
An altered output or status must stop the action without a success manifest.
Keep the original gate for the reference lane and full suite.

`isolated` runs `commands`, `cli` and `capsule` separately under Linux namespaces
using /usr/bin/bwrap. It allows 45 seconds per action including staging.
Each child sees only the driver, compiler, x64 loader, libc, private procfs,
devices and an empty working directory. Only `commands` gets the seed and
standard index. No checkout, host PATH, Git, shell, Go or Node enters the
namespace. The outer evidence binds the facility hashes and all three nested
manifests. For readback, map the nested /driver path to the recorded host
driver. The format action still needs Git and runs outside this profile.

## Capsule policy through the CLI

```sh
PATH='' "$work/dev" capsule "$compiler" "$pin" "$work/capsule"
```

This action checks the four [parser differences](../native_frontend/README.md#capsule-parsing)
through `project info`, implicit `check` and `build -o product`. It uses the
same manifest bytes in a project named by `Capsule.t4`. The parser test
names the file `Tetra.capsule`. All candidate entry files exist, including
the one in the parent directory. That parent is inside the private output
root. The valid project selects the second file and exits 42. The default,
first and parent entries would return 17, 23 and 37 respectively.

Require 16 launches, including 12 refusals with the exact line and error,
empty stdout and no product or lock. In the isolated run, check
`capsule/results/evidence.sha256`. For comparison with the direct run,
replace only the private output root with `/work/results`. The stricter
policy remains a difference pending review. A pass here cannot demonstrate
Go parity or authorize a policy change.

## Inline and global assembly

Use the same seed and standard index as for `commands`. Run from the checkout
or copy [assembly.cases](assembly.cases) to the same relative path under
the working directory. The comparison itself needs no JS source or runtime.

```sh
PATH='' "$work/dev" assembly "$seed" "$work/standard.index" "$compiler" "$pin" "$work/asm"
```

The 46 source records come from [assembly.mjs](../../testdata/selfhost/assembly.mjs).
An `@` header selects the width, refusal and reason, or global source role.
Each `:` line contributes its contents after the colon and the final LF.
A `+` line omits the LF. Keep both final LFs for rejected global modules:
the template and the rejection helper each supply one. Names, flags and
programs to execute are fixed in the driver. A changed fixture must fail
before launch, even if `audit` was not run.

- Build and run seven register cases at -O0 and -O3 on each stage.
  Reorder the bundled compiler arguments and compare both files byte for
  byte. Also build and run the five applicable cases at both levels on
  Linux i386. Use /usr/bin/qemu-i386 if /proc/sys/abi/vsyscall32 is absent.
- Require each of 36 rejected builds to exit 1, give the expected reason
  on stderr, leave stdout empty and produce no file.
- Check both kernel objects with readelf, link each to the same C client
  and run both. For x86-64 and i386 freestanding builds, retain the object
  before replacing it with an executable at the same path. Check the call
  relocation and match the ELF entry address against the zero-size NOTYPE
  symbol `_start`. Do not execute freestanding images.

Expect 142 launches. Each has a 24-second limit within a 45-second suite
deadline. GOMAXPROCS is 4. Only /usr/bin/cc gets PATH=/usr/bin. Keep the
recorded arguments, environment, streams, products and status files.
The driver checks the hashes of as, cc, readelf and any emulator before
and after the suite. This does not isolate host tools or pin their libraries.
The source test and comparison use different scratch layouts. This action
does not replace the required self-host script.

## Freestanding code models

```sh
PATH='' "$work/dev" models "$compiler" "$pin" "$work/models"
```

Use the bundled compiler on Linux x64. The driver stages the original
Tetra API, ring implementation and C client from
[code_models.mjs](../../testdata/selfhost/code_models.mjs) at their relative
paths. It writes the same linker script and entry source in a new directory.
It checks the hashes of clang, ld.lld, objdump and readelf under /usr/bin
before and after use. All 32 launches use empty PATH with the assembly time
limits. This action does not need the seed, Node, Go or kernel privileges.

For small, kernel and large, inspect both objects for vector registers,
returns and relocations. Require the kernel return thunk, five local ring
functions and the specified address of the standalone kernel entry.
Only the large executable may have the script's text, far code and data
segments at 0x400000, 0x100000000 and 0x120000000 with RX, RX and RW access.
Run each linked client as a user process. Never load a kernel module.
Five invalid combinations must exit 1 for the specific option error and
leave no product. In a disposable fixture tree, replace the API source
and expect failure before clang starts.

## Cross-built desktop images

```sh
PATH='' "$work/dev" desktop "$compiler" "$pin" "$work/desktop"
```

This action ports the four invocations of
[desktop.mjs](../../testdata/selfhost/desktop.mjs). Start at the checkout
root. It pins and stages the desktop storage and target fixtures, shared
CLI with its request-line module, and original portable Todex. Build the
shared case with `-O3 -I .`. Materialize the Todex rather than rebuilding it.
Each input produces Windows x64, macOS x64 and macOS arm64 files.

The independent readers are /usr/bin/llvm-readobj and /usr/bin/llvm-objdump.
The action records their digests and raw outputs, checks COFF flags, imports
and section permissions, and checks both libSystem bindings. A Tetra reader
also checks the Mach-O header, segments, entry point, code directory and
every 4 KiB page digest. Each build gets 30 seconds. The three inspections
share a 10-second deadline per fixture. The target images must contain
the corresponding target names.

Controls reject a writable executable section, truncated image, wrong CPU
and changed code page. A changed fixture must fail before its first build.
No file produced by this action runs on the Linux host. Keep separate
execution, platform, actor, Wine and native-host checks.

## CLI checks

`cli` uses 14 supervised launches. It checks these Go test obligations:

- `TestRunFlagsForwardLiteralProgramArguments`: run the production flag
  normalizer and option reader inside a private probe. Require release
  variant 2 and the debug bit. Omit each flag separately. Also run a real
  Tetra application with exactly the original arguments and compare the
  three output lines. A second invocation checks empty and flag-like values.
- `TestCheckCommandUsesDefaultMainT4` and `TestCheckCommandReportsMissingDefaultMain`:
  require the exact checked name and the missing-file error. Check the
  legacy name alone and again alongside the preferred name.
- `TestRunCommandWithoutOutputDoesNotLeaveDefaultBinary`: run the absolute
  legacy source path with the Linux x64 target and check that `app` is absent.
- `TestBuildCommandUsesDefaultInput`: build the original inline input with
  a named output. Check its ELF image and run it.

The extra directory, invalid Capsule and different Capsule entry probes
distinguish an implicit loose file from an explicit project. The private
probe checks compiler modules from the driver build. Only a separately
launched compiler and program establish what the installed CLI does.

## Changed source formatting

`format` needs Git at `/usr/bin/git`. Invoke it at the root of a trusted,
quiescent checkout. The driver reads NUL-separated status under `lib` and
`examples` without optional index updates. It requests all untracked files
and represents moves as deletions and additions. This also checks new
directories which plain porcelain output can collapse into one entry.
Deleted paths are excluded. Unmerged paths and linked inputs fail closed.

Each selected `.t4` or `.tetra` file is copied into `stage` at its original
path. The driver runs `fmt --check` on batches of at most 64 paths and
continues after a format error. It checks both copies and Git status again
before reporting success. The selection file contains repeated SHA-256,
NUL, path, NUL records. A count of zero means no changed-file coverage.

Limits: 8,192 inputs, 16 MiB per file, 4 MiB of status or command stdout
and 1 MiB of stderr. The timeout is 12 seconds per launch. The evidence
directory retains arguments, working directories, streams and five status
fields: timeout in ms, capture, wait, signal and exit. PATH is empty,
LC_ALL is C and temporary and cache paths use the recorded working directory.
These settings apply to `cli` and `format`. These commands are not a sandbox.

## Failure controls

In a disposable checkout add an unformatted `lib/new folder/bad file.t4`
and at least 64 other changed Tetra files. Expect a diagnostic naming the
file and evidence for every batch. Replace the compiler pin with another
digest and expect rejection before destination creation. A failed action
must not publish `evidence.sha256`.
