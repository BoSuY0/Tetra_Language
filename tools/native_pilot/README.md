# Native compiler pilot on Linux x64

Use this tool to compare the [casebook pilot](../../docs/testing/native_casebook.md#pilot-batch)
with a bundled compiler. It does not replace the reference gate. The fact count
is neither the number of source tests nor the number of retired Go checks.

## Build and run

Use absolute paths for the verified native seed `seed` and a new, private
working directory `work`. Start in the checkout. Build the probe and driver
with the compiler under test. Keep the compiler and the probe from the same
source revision. The probe imports compiler modules directly. No testing
entry point is added to the public compiler.

```sh
env PATH='' "$seed" build --bundle-toolchain -o "$work/tetra" tetra-compiler
env PATH='' "$work/tetra" build -I tetra-compiler -I . \
  tools/native_pilot/probe/main.t4 -o "$work/probe"
env PATH='' "$work/tetra" build -I tetra-compiler -I . \
  tools/native_pilot/main.t4 -o "$work/pilot"
env PATH='' "$work/pilot" audit
cp tools/native_pilot/facts.tsv "$work/facts.tsv"
env -C "$work" PATH='' ./pilot run
```

- `audit` checks the listed legacy test and helper bytes against
  [legacy.sha256](legacy.sha256). It needs the checkout but no Go executable.
  A change reopens the pilot. It does not automatically approve the new hashes.
- `run` checks the native contract. It uses the local actor ABI tag and
  includes the island-free and actor-state operations in both ILP32 suites.
- `compare` uses the original actor source and historical suite totals.
  Run it instead of `run` in a separate fresh directory. Differences must
  remain failures. The old actor constructor passes 1 as the high word;
  the native runtime checks for 0x10000000. Do not weaken the runtime check.
  The original Go tests still need to run separately.

For an isolated replay, mount only the three binaries and the fact file
read-only in a fresh writable working directory. Provide procfs, devices,
the system loader and libc. The driver is not itself a sandbox. It executes
the compiler, its target suites, two test reports, one empty compatibility
report, a private probe and curated actor products. It never runs programs
from the frozen corpus. Only run trusted binaries.

## Inspect the evidence

[The mapping](facts.tsv) has one parent name per `@` line. Following rows
contain a unique fact ID, its expected value and optionally a different
legacy value, separated by tabs. The target ordinals preserve the original
labels with two named additions in each ILP32 suite. The three no-path
listings are separate from the actual target runs. Neither a missing entry
nor an empty report can satisfy a nonempty selection.

Each invocation needs new output directories. Keep the working directory and
capture both streams and the process exit. Source files and products remain
under the fixture names. The driver records binary digests, mode and raw
streams under `evidence/`. Its stderr lists command IDs, capture status,
signal and exit code. A 45-second timeout or capture error fails the run.
A complete observation table has four columns: legacy parent, fact ID,
expected value and observed value. The driver saves mismatches separately
and exits nonzero. Interrupted runs cannot publish a successful table.
These local observations are not authenticated Verify receipts.

The driver removes each observed fact in memory and then substitutes an
incorrect value. Both must fail reconciliation. Other controls move a tab,
change a valid shader binding or workgroup, toggle a compile-time condition,
change a resource finalization reason, discard an unreachable branch and
return zero from the actor product. The real product must return 7.
An optimized run supplements the original default build.

## Generated Flow children

The [Flow driver](flow/main.t4) covers the parent
`./compiler/tests/frontend/TestPlan250FlowSyntaxSourceOfTruthExamplesCompileAndFormat`.
The generator and its extraction helper are in
[format_test.go](../../compiler/tests/frontend/format_test.go#L1742).
Check the [parent register](../native_baseline/README.md#reconcile-the-five-selector-projections)
with `--sources`. Then use a new private directory with mode 0700:

```sh
env PATH='' "$compiler" build -I tetra-compiler -I . tools/native_pilot/flow/main.t4 \
  -o "$work/flow"
cp "$compiler" "$work/tetra"
cp docs/spec/flow/flow_syntax_v1.md tools/native_pilot/flow/flow.tsv "$work/"
env -C "$work" PATH='' ./flow >"$work/result.tsv" 2>"$work/run.log"
```

The driver pins the specification and [ordered ledger](flow/flow.tsv).
Each row records the generated name, source SHA-256, strict parse and format
outcomes (1 means success). The original test calls ParseFile and FormatSource.
Despite its name, it does not build, type check or execute a product.
The driver parses each body, runs the public formatter in a fresh process
and reparses stdout. Keep each input, both captured streams and
`observations.tsv`. The process rows in stderr give the name, capture
status, wait status, signal and exit code. A complete table can contain
failures. Only exit zero passes. Eleven [negative controls](flow/main.parts/controls.t4)
require specific diagnostic locations and reasons. Do not update the ledger
from the observations. Reopen the mapping if the generator or inputs change.

## C ABI comparisons on Linux x64

The [ABI driver](abi/main.t4) runs four parents in `./compiler/tests/ffi`.
Build it with a trusted bundled compiler. Supply that compiler's independently
verified SHA-256 as `pin`. The driver checks the compiler and its bundled
assets before it creates a new directory. Never use a compiler from an
untrusted source. The driver runs local code and is not a sandbox.

```sh
PATH='' "$compiler" build -I tetra-compiler -I . tools/native_pilot/abi/main.t4 -o "$work/abi"
PATH='' "$work/abi" audit
PATH='' "$work/abi" "$compiler" "$pin" "$work/run"
```

Use `audit` for the source comparison in the original checkout. It needs
the five Go test files and the testkit path helper, but no Go executable.
The last command needs only the two executables, the pin and these inputs
under the working directory:

- `compiler/testdata/ffi/`: `abi_values.tetra`, `abi_values.c`, `library_client.c`.
- `examples/cli/ffi/`: `c_boundary.tetra`, `callback_library.tetra`, `callback_client.c`.

The [fixtures](abi/main.parts/fixtures.t4) pin these files and reproduce the
two generated record inputs. Every case runs at default optimization, `-O0`
and `-O3`. A second C client changes one byte. Both clients must link against
the same product. Require exit zero from the original and the specific
nonzero exit below from the control. No signal, timeout or missing tool
satisfies an expected exit.

| Parent | Products and checks | Control exit |
| --- | --- | ---: |
| TestSystemCABIRecordRoundTrips | SysV and Win64, record sizes 1 through 64 | 64 |
| TestSystemCABIValuesAndVariadics | Both ABIs, floats, mixed values, pointers, varargs | 81 |
| TestNativeLibrariesLinkWithCC | Static and shared, mixed and packed records | 3 |
| TestCInteropLibraryCallbacksBothWays | Static and shared, both callbacks and update | 4 |

The Tetra compiler and clients have empty PATH. The host provides
`/usr/bin/cc` for C peers, `/usr/bin/clang` for the Win64 variadic client
and `/usr/bin/objcopy` for converting Win64 COFF to ELF. Only system tools
get PATH `/usr/bin`. Their version outputs stay in the run directory.
The [object reader](abi/main.parts/objects.t4) corrects PC-relative addends
on a separate copy. This exercises the Win64 calling convention on Linux.
It does not run Windows. The library cases are Linux only.

Keep the complete directory. Each launch records NUL-separated argv, stdout,
stderr and five tab-separated numbers: deadline in ms, capture and wait
status, signal and exit. Inspect all 24 rows of `observations.tsv` and the
process exit. A complete comparison writes `evidence.sha256` or, on an exit
mismatch, `failed.sha256`. Missing evidence is a failure. In a private
copy change the variadic control expectation from 81 to 82. All six of
those rows must fail even though the original clients still return zero.

## C boundary products

The same driver can build and inspect the products of
[`c_boundary.tetra`](../../examples/cli/ffi/c_boundary.tetra). This mode needs
only that relative path, the bundled compiler and its independent pin.
The driver clears PATH. No system linker or C compiler is required.

```sh
PATH='' "$work/abi" products "$compiler" "$pin" "$work/boundary"
PATH='' "$work/abi" inspect "$work/boundary/products"
```

The first command runs four more parents from `./compiler/tests/ffi`:

- `TestFormatCInterop`: compare two formatter passes, preserve the alias
  and function pointer and compare the exact reference bytes.
- `TestNativeObjectFormats`: inspect the defined C export in ELF, COFF
  and Mach-O. Check the eight required ELF sections, binding, visibility
  and relocation table. Require text relocations for COFF and Mach-O.
- `TestBuildCInteropBoundaries`: build release programs for all three
  targets. Check the entry points. Only the Linux x64 program runs.
- `TestLinuxExecutableDefaultsToPIE`: build and execute default ET_DYN
  and explicit `--no-pie` ET_EXEC programs separately. Require exit zero.

Keep all nine observations, 13 process records and the evidence manifest.
For each product the driver rejects a short file, a wrong target and a
copy with an undefined symbol or invalid entry before any execution.
Windows and macOS checks are build-only on Linux.

The second command inspects existing files without running them or
publishing a manifest. It cannot prove a formatter rerun or product exit.
In a private copy swap `ET_DYN` and `ET_EXEC`. Both rows must say
`rejected` and inspection must exit 1. The reader also requires an explicit
non-executable GNU stack in Linux executables. The reference Go static
images lack this header. Their rejection is a recorded comparison difference.

## System linking on Linux x64

Run the remaining five FFI parents with the same compiler and pin:

```sh
PATH='' "$work/abi" system "$compiler" "$pin" "$work/system"
```

The [input checks](abi/main.parts/system_inputs.t4) require these files:

- `examples/cli/ffi/`: `system_libraries.tetra`, `io_sample.txt`, `c_boundary.tetra`.
- `compiler/testdata/ffi/`: `system_link.tetra`, `system_link.c`, `native_section.ld`.

The driver reconstructs and checks `shared.t4`, `first.t4` and `second.t4`
against independent pins for the original inline sources. It needs
Bubblewrap with user namespaces, cc, ar, ld, ld.lld, pkg-config and the
SQLite development files. Tool versions stay in `link/`. After the version
checks it runs each build and program in a separate network namespace
with read-only system files and compiler. Only private scratch persists
between launches. The C tools can see installed tools under `/usr`.

Expect 32 process records and 27 observations. Check the formatter twice,
then run the SQLite example before and after installing its input file.
Compare the C object, archive and linker script routes. The altered C
global must produce exit 3. For each invalid request inspect exit,
diagnostic and output absence separately. Never execute an unexpected
output. The custom library control cannot replace the original `-l m` case.

The driver exits 1 and writes `failed.sha256` on completed comparisons
with any failed or blocked row. In particular, missing sidecars do not
prove the compiler's internal ISA classification. Exit codes 11, 22 and
22 do not prove two module cache misses and a hit. Keep the Go checks.

## Mapping boundaries

1. The source reader and six-action orchestrator stay in
   [W01](../../docs/testing/native_w01.md). This tool does not count them again.
2. The CLI, shader, formatter, task and actor rows are comparisons. The shader
   check measures the parser's kernel and graph and separately inspects the
   public RenderIR product. The resource probe tests the branch journal in
   isolation. The real compiler checks the valid single join and the invalid
   double join. These are different observations.
3. `TestBuildCacheReuse` stays blocked. It requires exact compiled-module and
   hit sets after a cold build, reuse and an edit. The test-runner cache
   supplies none of these six facts. Keep the reference test required.
4. A native pass does not close a legacy mismatch. The target suite summary,
   actual x32 reference failure and actor ABI difference require review.
   This pilot does not establish target execution on a build-only host.
