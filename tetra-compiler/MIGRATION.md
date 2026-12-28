# Tetra compiler cutover

Frozen on 2026-12-14. **80/80 checks passed.** On 2026-12-16, the verified self-hosted
compiler n98b replaced both `./tetra` and `./t`. On 2026-12-24 the Go sources left the
repository. Their last revision is `5c8c34e18`. This record is history, except for the verdict
maps and the reviewed cases, which the suite `native_corpus` still reads. See
[the final verification record](#final-candidate-n98b-2026-12-16).

## Scope and evidence

The reference is this local checkout, including the uncommitted changes, on Linux x86-64.
HEAD alone does not identify it. SHA-256 values:

- HEAD (Git): `d53a45032bdfd03bd0fff68de1f5d2bc2e9a8ab3`
- 6,681 starting files: `877e61c48e5695a658b01ac1defd4f1e4eae80d2ce839361ea3b7fbb1ba3525f`
- Go v1.0.0 CLI: `67607bba07c97cf76bb806ab8a70ee5ffc2872277616b93402f79dbb602c2b30`
- Native stages 2/3: `5f143e6400c61c6e105356e219a878859667f9e0a7b4567ff71f70e983f837ef`
- 69 feature rows: `a753d847a2f8891887cd7025a699db7c16f6aed0d1aa33622a3fe8f6d47a7b6a`
- 10 file roles: `21dac82b1698b18dd9a158bbcd8c2488745a5f253e45e6d340de2cb6672710c1`
- 98 smoke rows: `fabb12536338ba6b2c75617752e643ca9f7f45ac83486ba7ffc1b7e35f284790`
- Native gate: `e20cdbf6c113c6c9d08ff9c3057e6f4c33c440788986d07f66954324b4b6fc86`

Local baseline evidence: `.cache/tetra-cutover-ZRuZKEoX/`. The snapshot digest hashes sorted
`sha256sum` lines (two spaces before each relative path) in `original.sha256`.
It includes compiler, cli, tetra-compiler, runtime, lib, packages, examples, benchmarks, testdata,
internal, tools/scriptstest, scripts/{dev,ci,tests,release/portfolio},
scripts/tools/selfhost_assets.py, the root Go module and workspace files, AGENTS.md,
README.md and install.sh. Only existing tracked
or non-ignored files count. No cache, history or release archive is a compiler input.

Reference recipe: Go 1.26.5, GOEXPERIMENT=nodwarf5, CGO_ENABLED=0, GOAMD64=v1,
`go build -buildvcs=false -o FILE ./cli/cmd/tetra`. The result matched both original binaries.
The initial preflight and the small bootstrap passed (logs/preflight0 and logs/baseline-build).

The checklist includes every implemented contract in the frozen feature and format catalogs,
`docs/spec/flow/v1_scope.md`, `docs/spec/core/current_supported_surface.md` and the CLI dispatchers.
When prose is stale, the behavior and tests in the snapshot determine scope. Preserve existing
experimental support. Do not promote planned targets, change unrelated Go code, release artifacts,
or require real credentials, remote publication or deployment. Test service actions only locally.

Each row is one mandatory check group, not one invocation. A row needs working behavior, including
negative paths and all relevant frozen fixtures. A new regression reopens the row. Adding tests for
a known contract does not change the denominator. A skipped, timed-out or empty run is not a pass.
Use the complete `scripts/dev/selfhost.sh` suite with CROSS and WINE enabled, its fixtures, the
98-case target-specific smoke list, the 24 Tetra test-bearing modules under lib, examples and
packages, the package test scripts and the differential corpus below. Check outputs and exit codes,
not only metadata. Compare wall time and peak RSS on the same host; retain existing limits.
Normal builds, tests and rebuilds must run without a Go executable, subprocess or runtime.
Keep the reference isolated. Do not switch either launcher before the candidate passes.

## Frozen differential corpus

- 5,234 distinct entry programs from raw or quoted strings in Go tests under compiler, cli and
  tools/scriptstest. Strip surrounding LF, require a top-level [pub] [async] func main(, omit
  unresolved printf templates and NUL, then append one LF. Use a module-relative file name.
- 901 source or Capsule inputs under examples, benchmarks, testdata, compiler, cli, lib, packages
  and runtime. Include .t4, .tetra and .t4src entry programs and each Capsule directory separately.
- Run `check INPUT` and `build -O3 -o FRESH_PATH INPUT` from the repository root. Never execute
  extracted Go test literals indiscriminately. Execute reviewed workloads with their actual flags.
- Corpus SHA-256: `37677889c899551044c43b845d6b50d95b0f5f8f44bc3814b11c8555e851f091`
- Legacy entry manifests: `62801a30e84bf8d85d3e8d8a8165f9664b97fd98dc9da13b7003445c72cae443`
- Go check map: `dcc7de15c378544ef8219b7ec326e83673339cd9187f00bb32435f333827c3c0`
- Go build map: `ca194910b412a8502c81a8626bbfdcdcadb11584e9f67f6e1e09455ed652058b`
- Initial check map: `3f5dd97fccaa74a20282f0873fae73d1c4984f444ba197b4b3a843b5ce3ca80f`
- Initial build map: `0e7c98687a4054c22a9b1d219dc7f9a299d6f45da99efde5c8895e6aa056d987`

At the baseline, Go and native disagreed on 309 of 6,135 check inputs.
Go check: 3,078 accepted and 3,057 rejected. Native check: 3,353 accepted and 2,782 rejected.
Both accepted 3,061 and rejected 2,765. The 292 extra acceptances include aggregate collections,
resource joins, captures, inout and deferred releases, borrow invalidation, effects and syntax.
The 17 extra rejections include binary literals, Surface calls, module authority, inline assembly,
island limits and use after move. Build is a separate contract: Go check does not set the same
memory options as Go build. Go -O3 accepted 345 inputs rejected by Go check and rejected 248
inputs accepted by Go check. Go produced 3,175 artifacts and native produced 3,343. Both built
3,003 and both rejected 2,620. The initial 512 differences comprise 340 native-only builds
and 172 Go-only builds. These include release checks, ownership of collections, closure capture,
FFI resolution, runtime selection and target restrictions. Three Surface reference builds exceeded
35 seconds. A 300-second limit gave two allocator errors and one pass; no timeouts remain.
See logs/build-pos-go1, logs/go-retries and logs/go-finalref.

Reproduce both comparisons from the repository root, with no Go command on the compiler PATH:
`python3 -B scripts/tests/selfhost_parity.py NATIVE_COMPILER --jobs 3`. Use `--mode check`
or `--mode build` to isolate a lane. The script verifies the inventory and both verdict maps.
Default comparisons fail on any difference. Use `--reviewed` to run both modes and also check
the exact decisions below. This still reports every raw difference. A stale or unexplained
result, missing diagnostic, invalid product, crash or timeout fails that run.

Every difference needs a fix or a specific explanation supported by the source, a test and the
applicable runtime or safety contract. An unsupported feature or a lost safety check is a failure.
Never accept unsafe input just to match a weaker reference path. No unreviewed exceptions.

## Mandatory checklist

### Freeze and differential checks

- [x] 01 Pin the source snapshot, seed binary, feature/format catalogs and verification inputs.
- [x] 02 Build the Go seed from this checkout and match both original CLI hashes.
- [x] 03 Bootstrap the untouched native baseline through identical stages 2 and 3.
- [x] 04 Replay all 6,135 check inputs. Resolve every Go-only acceptance.
- [x] 05 Resolve every native-only acceptance. Reject all unsafe programs.
- [x] 06 Compare all 6,135 default -O3 builds, including inputs rejected by check.
- [x] 07 Compare rejection reasons, positions, ownership and privacy diagnostics; no crashes.

### Language and safety

- [x] 08 Flow indentation, comments, identifiers, Unicode, escapes, literals and interpolation.
- [x] 09 Type inference, numeric widths, operators, shifts, signedness, floats and casts.
- [x] 10 Control flow, scopes, guards, ranges, for/while, match, exhaustiveness and defer.
- [x] 11 Structs, enums, tuples, optionals, typed errors, try/throw/catch and defaults.
- [x] 12 Globals, properties, attributes, modules, access, imports, aliases and .parts.
- [x] 13 Generic types/functions, specialization, extensions, protocols and associated types.
- [x] 14 Callables, capture, mutation, erasure, escape, indirect calls and ABI.
- [x] 15 Ownership, move, consume, Drop, destructor order and cleanup on every exit.
- [x] 16 Borrow/inout, projected loans, overlap, reborrows and returned view lifetimes.
- [x] 17 Control-flow lifetime joins, initialization, aliases, overwrite and loop rebirth.
- [x] 18 Arrays, vectors, slices, strings, collections, nested owners, copies and bounds.
- [x] 19 Allocation, release, arenas, islands, raw storage, frame views and escapes.
- [x] 20 Effects, capabilities, unsafe, semantic clauses, budgets and transitive restrictions.
- [x] 21 Consent, privacy, secrets, declassification, broker ABI and tamper rejection.
- [x] 22 Static contracts, where clauses, prove and invalid arithmetic.
- [x] 23 Actor sendability, task transfer, callback, async and thread capture safety.

### Runtime and compiler

- [x] 24 Typed IR lowering, validation, reachability, representations and layout.
- [x] 25 TSIR scalars, spans, structured units, memory facts and invalid payloads.
- [x] 26 RenderIR, shader parsing, validation, specialization, CPU, SPIR-V and web shaders.
- [x] 27 Optimization -O0/1/2/3/s, release, PGO, CPU tiers, vectorization and code size.
- [x] 28 Allocation plans, stack, columns, heap limits, proof and bounds reports.
- [x] 29 RAM contracts, PLIR, explain, debug info, telemetry and build manifest binding.
- [x] 30 Runtime selection and generation: minimal, builtin, selfhost, objects and trust.
- [x] 31 Linux memory v2 and legacy, island faults, debug, stack and heap pressure.
- [x] 32 System calls, files, process, clock, math, text, collections, crypto and networking.
- [x] 33 Actor scheduler, mailboxes, results, relations, monitor, supervisor and deadlines.
- [x] 34 Tasks, async, futures, groups, joins, cancellation, deterministic clock and descriptor I/O.
- [x] 35 Threads, channels, scoped workers, atomics, isolation and resource exhaustion.
- [x] 36 Distributed actors, actor-net broker/node, wire ABI, identity, TLS, reconnect and faults.
- [x] 37 C ABI, callbacks, repr, unions, packed data, assembly, linker scripts and relocations.
- [x] 38 Executable, bin, obj, object, library/tobj, staticlib, sharedlib and external linkers.
- [x] 39 TSIR, Todex, render-ir, spirv, shader-c, shader-obj, debug and UI sidecars.

### Targets and execution

- [x] 40 linux-x64 ELF, smoke run and debug-islands smoke.
- [x] 41 linux-arm64 ELF under QEMU, including libraries and runtime support.
- [x] 42 linux-x86 and linux-x32 ELF, ILP32, host probes and build-only smoke.
- [x] 43 windows-x64 PE/COFF imports, exports, libraries and Wine execution.
- [x] 44 macos-x64 and macos-arm64 Mach-O headers, layouts, exports and cross smoke.
- [x] 45 wasm32-wasi compile, imports, WASI runner, files, arguments and faults.
- [x] 46 wasm32-web browser and Node execution, memory, imports, DOM, canvas and latency.
- [x] 47 x86_64-, i386- and aarch64-freestanding objects/images, mini OS and QEMU.
- [x] 48 Retain linux-riscv64, riscv32/64-freestanding and thumbv7em-freestanding guests.

### Tooling and packages

- [x] 49 Help, usage, version, targets, features, formats and doctor, including JSON and TOON.
- [x] 50 check, build, run, prove, materialize, CLI flags, streams, exit codes and watch.
- [x] 51 fmt read/check/write, comments, round trips, Unicode and malformed sources.
- [x] 52 test and bench discovery, filters, parallel jobs, isolation, timeout and reports.
- [x] 53 doc, doctests, HTML, inspect symbols, interface and public visibility.
- [x] 54 lsp stdio lifecycle, diagnostics, UTF-16 edits, symbols, lookups and rename.
- [x] 55 clean and smoke list/run/reports including all target-specific negative cases.
- [x] 56 new app/lib/workspace/drivers and Surface templates, locks and non-overwrite.
- [x] 57 Capsule grants, FFI delegation, package identity, resolution and dependency scopes.
- [x] 58 project info/sync/deps list/add/remove/check; add, remove and update.
- [x] 59 workspace init/add/remove/list/check/graph/sync/build/test/run and all-target builds.
- [x] 60 eco verify, artifacts build/check, pack/unpack, vault add/list/verify, seed export/import.
- [x] 61 eco needmap, trust snapshot, materialize, login, publish and download in private fixtures.
- [x] 62 eco tetrahub serve/publish/download/mirror/fetch, pinning and integrity on loopback.
- [x] 63 eco commit/branch/diff/merge/log/push/pull/mirror; signed history in temporary roots.
- [x] 64 Todex signatures, signer trust, sandbox, caching, adaptive runs and bidirectional loading.
- [x] 65 net up/status/trace/call/deploy, local and cluster service mesh with incompatible upgrades.
- [x] 66 surface check/run/dev/inspect/migrate/provenance/golden/measure/compile-svg.
- [x] 67 Surface/UI metadata, toolkit, host ABI, text, layout, input, accessibility and rendering.

### Workloads, verification and cutover

- [x] 68 All native standard-library and example test modules; language and negative fixtures.
- [x] 69 Surface engine, hosted renderer, UI units, demo, FFI and application examples.
- [x] 70 Studio and Levels: actual nested Wayland interaction, pixel checks and memory limits.
- [x] 71 Run native benchmarks, actor soak and independent digest and protocol checks.
- [x] 72 Compare workload behavior, performance and memory use. Investigate regressions.
- [x] 73 Portfolio tgrep, API/database, distributed cluster and shop_mesh live workloads.
- [x] 74 All mandatory selfhost.sh checks, including cross and Wine, on the final candidate.
- [x] 75 Final seed to stages 1/2/3, equal stage hashes, static ELF and executable probes.
- [x] 76 Native seed rebuild without Go; check identical stage outputs and actual child processes.
- [x] 77 Standalone native test and development commands in a Go-free environment.
- [x] 78 Bootstrap scripts, developer docs, seed recovery and native asset discovery.
- [x] 79 Final preflight, index refresh, script contract checks and frozen evidence review.
- [x] 80 Install the verified native bytes as ./tetra and ./t and exercise both entry points.

## Verification record

- Candidate n12 passed the CLI, loopback package and service, LSP and live portfolio tests
  through the ARM64 guest in logs/gate-n12. Its i386 owned_vector run failed with 70.
  The corrected ILP32 suite passed separately (logs/n13-ilp). These are intermediate passes.
- n15: check had 40 Go-only and 313 native-only acceptances. Builds had 129 Go-only and
  300 native-only successes. See logs/cmp-ck15 and logs/cmp-bu15. Callback ownership
  over-rejected valid programs, including the standard library's heap copy operation.
- n16: logs/gate-n16 confirmed equal stage hashes, the CLI tests through registry operations,
  all 48 tests in 24 modules and the privacy tests. It stopped at the heap copy regression.
  Stages 2 and 3: `7050ae88e9a63e37cb177bf7676d551101af1d3324959fea98ba4cfedfe929a6`.
  The full gate, both differential lanes and cutover remain open.

- n17 resolved the heap callback regression. Registry, package, all eight library examples
  and the actor cluster passed. The full gate later caught the wrong mutable-capture message.
- n19 hosted Wayland grew 4,800 KiB. n21 and n24 each ran 10,000 frames with 0 KiB RSS and
  high-water growth, matching Go. The former compiler failed the new 32 MiB loan test with
  exit 70. Both optimization modes now pass. See logs/{n19,n21,n24,go}-hosted and n24-managed.
- n21 failed five non-entry test modules after project membership started enforcing permissions.
  n22 fixed local-buffer effects. All 48 tests in 24 native modules passed. Go ran 47 of 48;
  it failed to lower the supervisor's indirect callback (logs/go-modules-ref).
- n22 correctly rejected the ungranted Studio controls import. The gate now checks this
  rejection and runs the same source under the UI package integration grants. No source
  search path grants permission. The module path and standalone symlink tests passed.
- n22: full bootstrap with CROSS=1 and WINE=1 passed, including all 98 Linux/Web/WASI
  cases, allocator reports, telemetry, service TLS, browser adapters, TSIR, Todex, shaders,
  C ABI, bare guests, RISC-V, ARM, ILP32 and Wine (logs/gate-n22b). Stages 2 and 3:
  `35a67c9e9c6ea67d9cff73e52de46f16fb0c6787e45c542e5990eafbdbe80bf9`.
  Check: 3,058 both accepted, 2,744 both rejected, 20 Go-only, 313 native-only.
  Build: 3,067 both accepted, 2,661 both rejected, 108 Go-only, 299 native-only.
  See logs/cmp-ck22 and logs/cmp-bu22. These differences still block cutover.
- n24 and Go passed UI, TDLib ABI, 100,000-item demos, Unicode 17 (766/766), Studio
  and Levels. Intel Vulkan nested Wayland wait4 peaks in KiB, native vs Go: Studio
  26,712 vs 31,684; Levels 11,396 vs 12,512. Limit 40,960. See logs/{n24,go}-*-intel.
  Default NVIDIA failed Studio on both (200,736 vs 205,316). Xvfb lacked DRI3 on Intel;
  Mesa software Vulkan passed X11. Wayland stress: 0 KiB growth for n20 and Go.
- n24 built 70/70 cases each for linux-x86 and linux-x32. Extra cross smoke found two
  Go-supported actor programs missing on Windows and macOS x64; other failures overlap
  Go target restrictions (logs/n24-smoke, go-smoke). These target checks stay open.
- n23a ran seven Go string concatenation cases with the same exits at -O0 and -O3.
  n24 passed bounded recursion and chained copies, and the native i386 concatenation test.
  See logs/target-n23a-concat{,-go}, n24-managed and n24-ilp. Revalidate the final build.

- n26 passed the full bootstrap, CROSS and WINE gates (logs/preflight12, gate-n26).
  Stages 2 and 3: `6756b05c7751cb76109a7c5ef65cbb3ff3a5a8a2ce272facc16df743b7962b30`.
  The desktop scheduler uses native clocks, waits and protected stacks. Windows and
  macOS x64 each built 55 programs and rejected 15 with the required diagnostics.
  All 15 are negative cases in Go. Go builds 33 and 35 respectively. Wine ran all 55
  n25c programs; n26 rechecked scheduler imports, timers, actors and task results.
  Mach-O is a cross-build check, not a macOS execution claim.
- Extra n25c smoke: Linux x86 ran 70/70 after providing README.md in the test directory;
  the first run lacked that fixture. Both ARM64 targets built 43/70 (Go 31/70). All 43
  Linux executables ran under QEMU. The same 27 failures on both targets also fail Go:
  21 unsupported operations, 5 headless Surface cases and 1 impossible fixed arena.
  These extra probes are separate from the mandatory ARM suite. See logs/n25c-run-*.

- n27 ran the ten Go-positive fixed String array cases at -O0 and -O3 (target-n27a-fixed).
  The pressure test passes 100,000 moves and replacements under 32 MiB. Four unsafe cases
  fail with ownership diagnostics (n27d-managed). All 22 concatenation verdicts match.
- n27: 345 check differences (21 Go-only, 324 native-only); 390 build differences
  (91 Go-only, 299 native-only). n28a: 3,109 shared builds, 2,642 shared rejections,
  66 Go-only and 318 native-only. See cmp-ck27, cmp-bu27 and cmp-bu28.
- n28a and n28c matched Go at -O0 and -O3 on 17 nested/callable cases and seven
  vector/deque/ring cases (target-n28a-take, target-n28c-runpop). Eight library programs
  passed (stdlib28c). Stage 2 and 3 both produced
  cd95beeacd156d24df9b260ccf8d59b3208040774182ecbb67bf3b5e91d2b5bc.
  gate-n28c printed its success line but exited 143 with no saved exit file. Repeat the gate.

- n29f passed preflight15 and gate-n29f including cross, Wine, i386 nested takes, moves
  through heap records, and bounded-memory cleanup of nested buffers, callbacks and ranges.
  The incremental compiler and independently rebuilt stages 2 and 3 all have SHA-256
  c73f3af076e018eb191a9416494295d5b3f758e5c7b673c7974f26f1045764ac.
  The 38 selected Go-positive programs in target-n29e-exec matched their expected exits
  at -O0 and -O3. This includes a sparse remove, a 1,500-iteration enum workload, and four
  cases observing the length of a transferred table. The length expires on sink mutation.
  cmp-bu29f: 3,120 shared builds, 2,651 shared refusals, 55 Go-only and 309 native-only.
  cmp-ck29f: 3,057 shared accepts, 2,687 shared refusals, 21 Go-only and 370 native-only.

- n30g: completed dynamic initialization, ordering, ownership and teardown for global
  slices. n30d builds: 3,137 shared, 38 Go only, 309 native only. The last two invalid
  global cases then matched (80/80 targeted verdicts; 19 programs matched at -O0 and -O3).
  Fixed the inout descriptor regression under the 32 MiB pressure test. Cross + Wine gate
  passed. Stage 2, Stage 3 and the separate native build have the same SHA-256:
  922edfcca1d531b7c1b0039cfd4fabb8ac3a18b87b5c817f0c8640b5de97d039.

- n31e: 26 previously rejected island cases now match Go at -O0 and -O3. The native
  executables also pass under 32 MiB (target-n31e-is), including consumed temporaries,
  nested throws, multiple headers and borrowed views. The new five-path pressure test
  caught a leak on early throw. The corrected test passed, as did island_guard and the
  full cross/Wine gate. Matched Stage 2, Stage 3 and independently rebuilt SHA-256:
  da5379a5975cfd52ad39b898cb8b289c372ac0001afd4443b9db5f16027314d0.
  Intermediate n31c: 12 Go-only and 310 native-only builds. Two catch-arm identity
  regressions, a parameter return, a guarded payload and typed messages were then fixed.

- n32c passed preflight21 and gate-n32c including cross, Wine and the new tests for
  inout owner rotation and 65,537 scoped channel registrations with two backing loans.
  Closed scopes invalidate the tickets. The backing allocations are reclaimed. Heap
  telemetry still counts task scope and thread handles (probe-n32c-loans). The Go
  comparison required resuming its diagnostic stop (target-n32b-channel-witness).
  Stage 2, Stage 3 and the native rebuild:
  e02f1af76acf61e65ddad89ee7479a791f595e788bd3213f2658ae9d7cc1ed97.
  n32b: 3,162 shared builds, 13 Go-only and 309 native-only; 3,050 shared checks,
  28 Go-only and 418 native-only. n32c corrected five false move errors in the
  targeted replay (target-n32c-scopes).

- n33d: preflight23, gate-n33d, the native rebuild and both bootstrap stages passed.
  SHA-256 b12eb7302db1de8ceb58f075250614936a6cda25ea4cda3c8aeb0ec7bbbec322
  also matches n33c. A local name conflicted with a global in the first seed build.
  n33d-arm2 compared stdout, stderr, exit status and ELF architecture for all 31
  reference-positive ARM64 smoke cases and three CLI, arithmetic and library examples
  in QEMU. Both compilers refused obj, staticlib, sharedlib and tobj; the reference
  implements executable output only (compiler/driver/compiler_aarch64.go).
  n33c-managed and n33c-actor_capacity now cover optional moves, field replacements,
  aggregate provenance, duplicate locals and the eight-slot typed task ABI.
  cmp-ck33c: 3,045 shared checks, 2,640 shared refusals, 33 Go-only and 417 native-only.
  cmp-bu33c: 3,167 shared builds, 2,662 shared refusals, 8 Go-only and 298 native-only.
  probe-n33d-aliases: all 18 reviewed programs returned the expected values under both
  optimization modes. e03d1cd4fc9d retained 72 bytes after enum callback assignment.

- n34f: preflight24 and gate-n34f passed, including managed callback variants, channel
  contention, atomics, worker capture rejection, admission limits and mixed scopes.
  Native rebuild and both bootstrap stages:
  248605751adbceb0d2b8a28b732f7153bea38307d0db0badead953a03ddfdc62.
  The 18 alias probes now leave zero bytes live at -O0 and -O3 (probe-n34a-aliases).
  Five worker and channel programs leave zero bytes live with a 32 MiB address limit
  (probe-n34f-loans); all five targeted build verdicts match (target-n34f-workers).
  Go and native both reached two concurrent blocking reads before either was released,
  then joined the two distinct results after cancellation (overlap34f2, -O0 and -O3).
  The Go build required more than 96 MiB of address space and a diagnostic resume.
  Reused storage no longer preserves old tokens. A stale join returns error 3 instead
  of trapping. A closed, canceled or bounded scope cannot launch another Linux x64 worker.

- n35g passed preflight27 and gate-n35g. Stage 2, Stage 3 and the native rebuild:
  4812e0820d394a00405e3152129973769fbe2b3044713b6be11f7c984aa6bdbb.
  cmp-ck35g: 3,047 shared checks, 2,641 shared refusals, 31 Go-only and 416 native-only.
  cmp-bu35g: 3,167 shared builds, 2,679 shared refusals, 8 Go-only and 281 native-only.
  The ELF linker now verifies referenced dynamic symbols before emitting the executable.
  Eighteen false build successes were removed. An unstable slice index is rejected; a
  record array still evaluates an index once. Probe n35g-renew exercised 134,250,496
  bytes of slice renewals with a 131,104 byte peak and zero live bytes at -O0 and -O3.
  probe-n35g-over matched exit 70 twice per mode but missed the Go stderr diagnostic.

- n36b passed preflight28 and gate-n36b. The native rebuild and Stages 2 and 3 match:
  53dcbfbc477af75befa85ef2cff4ada304843b0b12c2fcd1f2c30e50d72fc39b.
  probe-go-limits and probe-n36a-limits matched six capacity cases at -O0 and -O3, including
  zero-capacity owners. Linux x86 also passed (probe-n36a-limits32). Oversized scopes now
  release mappings on explicit and implicit exits under a 32 MiB address limit. The native
  gate checks exact status and stderr for exhaustion and invalid sizes, fixing the n35g gap.
  The FFI suite now executes typed volatile access and memory barriers on local storage
  (Go control probe-go-devices36); the ARM UART fixture also compiles for the default target.
  replay-n36b-safety: 31 programs, 37 reviewed lane differences, zero stale or unexplained.

- n37h passed preflight30 and gate-n37h, including cross and Wine. Native rebuild and
  Stages 2 and 3: d702b388a5536f42fcb3138bd3a10ba4814d9b7f0967a75c6a79c9fdc18fbe48.
  assembly.mjs checks actual register inputs, outputs, syscall and invalid operands, links
  global assembly and a Tetra object to a C caller and exercises both Linux x86 word sizes.
  replay-n37h-all: check (both pass / Go only / native only / neither) 3048/30/416/2641,
  build 3168/7/281/2679. All 37 extra rejections matched required safety diagnostics.
  Of 734 raw differences 369 were reviewed, none stale, 84 check and 281 build open.
  probe-go-choices37 and probe-n37h-choices agreed on results, but three native cases
  retained 80, 24 and 32 bytes respectively at both -O0 and -O3. Keep memory checks open.

- n38b added 59 rejections when it treated all captured scalar snapshots as unique.
  The exclusive-return proof in n38f restored all of them. gate-n38h later caught a borrowed
  slice descriptor crossing the TOBJ boundary. Keep that ABI unchanged for imported objects.
  The Go seed rejected n39f's shadowed factory function. Renaming the local fixed the seed.
- preflight33 and gate-n39g passed (including QEMU and Wine). Stages 2 and 3 and native:
  f7a8a71928dffa2ba859b2aab5d1188020136f59de0405056ed56e8385a0318a.
  probe-n39g-life: 69 programs at -O0 and -O3, including the three n37h leaks, zero live
  heap bytes. probe-n39g-supplied: 19 additional callers at both levels with a 32 MiB limit,
  zero live bytes. The suite covers success, partial transfers and throws. probe-n39g-paths
  with -I . omitted package roots; probe-n39g-implicit used installed resolution as in the
  corpus. All eight workloads ran, including core_actors_smoke (42); review retained heap
  in the engine, Tetragram, dashboard and editor workloads separately.
- n40b-project passed after restoring Tetra.capsule discovery and checking implicit entries.
  n40a charged scheduler-internal I/O to the application. Only the digest-verified actor
  unit and its pinned parts are compiler generated; an ungranted application still fails.
  cmp-ck40b: 3048/30/414/2643. cmp-bu40b: 3168/7/279/2681. Only 1964 (invalid slice type)
  and 5178 (missing dependency) changed from n37h. Both now match both Go lanes.

- n40e: preflight35, managed and full cross and Wine bootstrap passed. Stages 2 and 3:
  688fd78b03100288ca42a71ac962802b606403a233746b709d9c989c516c5a30.
  Initialized cells now require a store on all reaching paths, including through match.
  replay-n40e-all reproduced the n40b counts. Check: 444 reviewed differences, none
  unexplained. Build: 89 reviewed, 197 open. No stale decisions. probe-n40e-lit40 and
  probe-n40e-large exposed more retained allocations and a broker requirement at -O0.
  Row 05 concerns safety and verdicts; allocation efficiency and build parity remain open.

- n41f passed preflight36 and gate-n41f. Probe life and supplied: all 69 and 19 programs at
  -O0 and -O3 with zero live heap. Of 34 previously retaining cases 18 still retained bytes.
  The new temporary test caught a distinct leak on successful try (18,432 bytes). n41i
  verifies both payload columns separately. Managed and ILP32 suites passed, including
  the new test. preflight38 and gate-n41i passed. Native rebuild and stages 2 and 3:
  2456ee134fa06568451a1f8ce8636f7ebdf193690fd6cf7bb7ef6e7f971932b2.
- n41i, reviewed evidence for the 197 Go-check-only reference programs: lit42 (164),
  uiFrames (2), privacy-n41i (1 protected function), paths42 (19), system42 (2), canvas
  (4), and the gate (actor_mail and island_guard). No external DNS: three resolver builds
  only, plus actual IPv6 loopback. The 83 other inert entries have added callers in
  probe-n41i-built42. All returned the expected result at -O0 and -O3; 25 retained bytes.
  A 64 MiB address limit was too small for the default scheduler in the 2994 caller
  (139). Both the 256 MiB run and the 64 MiB four-slot run passed. Keep memory rows open.
- replay-n41i-decisions passed 6,135 checks and 6,135 builds. Counts are unchanged from
  n40e. All 444 check and 286 build differences reviewed, zero stale and zero unexplained.
  The default strict comparison still fails on every raw difference. Diagnostic quality,
  memory reclamation, final verification and cutover are separate mandatory rows.

- n42g passed preflight39 and gate-n42g including Wine and QEMU. Native stages 2 and 3:
  c32542c0fb4f94920d30f76ff5e3254dd7194e5057db36e8ec1acda4c370f698.
  Ten earlier retaining cases now have no live heap at -O0 or -O3 (probe-n42g-old).
  The managed and ILP32 tests include two snapshots assigned to empty process roots,
  and a window passed to a typed callback. The telemetry test checks serial and parallel
  delivery, rejection and discard, including unread mail. The other memory rows remain open.

- n43e replayed every input in both lanes (replay-n43e-all). The 730 decisions remained
  current. Diagnostic encoding now covers dynamic messages, invalid UTF-8 and physical EOF.
  n44b passed preflight40 and the complete cross/Wine gate. Stages 2 and 3:
  799ae4b0286f520f72348b07d7f2194886566f4e708a4d67fbc5bb6ce0b88c34.
  Both compilers ran the optional none branch and braced input at -O0 and -O3. An
  additional formatting comparison (fmt-n44b) found that the native formatter could
  discard a block comment between tokens. Reopen 51 until round trips preserve comments.

- replay-n44c-all: 6,135 programs per lane. Check 3048/30/414/2643, build 3168/7/279/2681
  (both/Go only/native only/neither). All 730 differences reviewed, none stale or unexplained.
  front-n44c-all: 2,673 rejections, one valid JSON error each, zero crashes. The three
  entry/dependency errors without locations also lacked them in Go. No position outside
  the source or lost Go location. Of the 2,643 shared rejections, 976 positions match,
  559 differ by column, 429 by line, 664 add a position, and 12 correct a filename
  containing a second error in Go. All 13 Go privacy and 18 budget codes match.
  Of 880 Go safety errors, 863 also report safety first. Twelve incomplete test fragments
  lack definitions, one forges task.i32, two use invalid entry signatures, one throws a
  task handle and one mixes a borrowed pointer and an integer in match. All are rejected.
  Diagnostics need not use identical wording or visit independent errors in the same order.
- n44b matched all 280 quoted-literal/escape and 38 braced probes. In 322 keyword probes
  and 73 Flow probes, native also permits a qualified enum tag named none (two probes)
  and standalone fn, fun and closure headers in Flow. Go recognizes these headers with
  braces or in a file containing a canonical func. n44b-literals and n44b-text_literals
  passed, including negative, execution and nested interpolation tests. n44d-format now
  preserves inline and multiline comments on write and passes the new diagnostic probes.

- preflight43 and gate-n44m passed. The Go seed rejected a continued condition and a
  duplicate local in the earlier formatter. Both are fixed. Stages 2 and 3 match n44m:
  58c02360957a3e76ef89f60c394ec43dca8f48a36c9348441dec816e19cd3189.
  fmt-replay-n44m: 2,667 accepted literal programs. Of these, 2,136 were unchanged.
  All 531 rewrites still checked and were idempotent. Both fmt --check lib examples runs
  exited 1 with byte-identical lists of seven existing ai_control files. No original
  was rewritten. The 47 extra formatting probes had 45 stable outputs, two rejections
  and 16 style differences (spacing, optional braces and parentheses, declaration order
  and multiline spelling). n44m-format exercised comments, effect ordering, conversion,
  guards and atomic refusal of bad delimiters, links and ambiguous comment movement.
  Of 29 target-guard probes only memory_runtime=v2 differed: native defaults to v2 and
  Go check has no such flag. Go build --memory-runtime-v2 passed (go-v2build2).

- Numeric probes (fg-n45m-nums44): 9,027/9,299 same verdicts, including 2,403
  operator/signature probes and all 1,440 compound assignments. Of 251 native-only
  acceptances, 151 use more fixed arrays, 98 use more global integer constants and
  two infer a function value. Of 21 Go-only acceptances, 11 narrow outside the
  destination, six have an invalid constant divisor or shift, and four return a
  borrowed slice without a borrow result. Kept the stronger safety checks. All 11
  executable operand probes ran on AMD64, i386, ARM64 and WASI. Kept source-level
  isize, usize and C integer identities through type checking. Corrected width
  lowering for heap storage, assembly registers and the native TLS verifier.
  n45m-assembly and n45m-frag-asm46 passed, including bare guests. replay-n45m-all
  and replay-n46f-all each report all 6,135 checks and builds with 730 reviewed
  differences, no stale results and no unexplained differences.
- Control flow (fg-n46f-cond46): 2,167/2,188 equal verdicts. Native also iterates
  []String and permits 20 same-type bindings in disjoint lexical blocks. The frozen
  lifetimes.mjs requires distinct same-named branch locals. Live locals, shadowed
  parameters, globals, repeated names in one pattern, unequal OR bindings and jumps
  out of defer are rejected. Projecting a field now tests each enclosing tag first.
  All 14 executable pattern programs passed on AMD64, i386, ARM64 and WASI at -O0
  (n46d) and -O3 (n46b). Go -O3 misclassified 4294967295 in the u64 range test.
  patterns.mjs checks the correct endpoints and compares the other paths against Go.
  n46g-telemetry verifies mailbox copies and cleanup with one and two workers after
  separating a local copy address from the worker scheduler's global cursor.
  preflight49 and gate-n46g passed with CROSS and WINE. Seed to native stages 2/3:
  1ce86877c38ef16e8846c0c8942fb1c22d6c779394a43310f1ae10f4fe8dd920.

- Aggregates and typed errors (fg-n47c-init47): 4,251/4,346 matching checks.
  Native rejects nine negative unsigned conversions, two borrowed callback escapes
  and one escaping owned island accepted by Go. The 83 extra acceptances are 50
  inferred optional comparisons, 12 optional array/String fallbacks, nine enum
  names or declaration orders, four thrown function references, three wide defaults,
  two recursive slice descriptors, one array default, one nested tuple index and one
  catch with alternative patterns. Inline recursion, duplicate fields or parameters,
  out-of-range payloads and missing arguments fail. replay-n47c-all: same 6,135
  check/build verdicts as n46f, all 730 differences reviewed and none stale.
  arch-n47c-safe-outcome: 27/27 programs on AMD64, i386, ARM64 and WASI. All 23
  Go executables agreed. Go could not lower String equality, a void field or two
  tuple catch patterns. probe-n47c-throw47b: 36 error paths at -O0 and -O3 with
  no residual heap. n47c-managed exercised 1,024 transfers through try and catch,
  including a closure containing a 64 KiB owner, under a 32 MiB limit.
  preflight50 and gate-n47c with CROSS and WINE passed. Stages 2 and 3 both hash to
  7a04dcc8facae3fdfa0c88545f54bb6ee0664664abd7ce3df9583886e0320ff1.

- n48f: resolved selective imports, re-exports, module identity and split declarations.
  Properties reject writes and mutable loans. Imported mutable globals require wrappers.
  Constant tables keep nominal widths and give independent storage to value copies.
  The import gate checks both compilers, including real callback calls and invalid uses.
  Across 3,510 additional declaration and access probes, 762 passed both, 2,423 failed
  both, 272 passed native only and 53 passed Go only. The latter are 25 invalid, private,
  unused or shadowed imports, 17 unresolved or conflicting aliases, ten raw pointers outside
  unsafe and one assignment to a foreign callback. Keep the stronger boundaries.
  Native also accepts wider scalars, typed tables and resolved re-exports. All 94 executable
  cases in safe-foreign and safe-consts passed on Linux x64, i386, ARM64 and wasm32-wasi.
  See logs/n48f-imports, arch-n48f-*, fg-n48f-modules48 and gate-n48f. The reviewed
  6,135 check and build pairs were unchanged (logs/replay-n48f-all). Stages 2 and 3:
  `afd1c5f656416398f4014660d51161497a8a297081d1b7dc4348ab9c7b0bea9b`.

- n49g: replaced the three-parameter limit with scoped type arguments. Generic extension
  methods bind receiver and method parameters separately. Conformances resolve after all
  parts, including imported extensions, default methods and named associated types.
  The compiler checks method arity, async and borrow markers and rejects invalid move types.
  Across 1,294 extra probes, 426 passed both, 789 failed both, 74 passed native only and
  five passed Go only. The five used private declarations. Native additionally accepts
  nested aggregates and slices, contextual literals, selected type methods, explicit
  specialization and composite protocol types. See logs/fg-n49g-proto49.
  All 289 executable cases passed on Linux x64, i386, ARM64 and wasm32-wasi. Go passed
  60 arity, 11 associated type and 36 of 48 generic extension examples. Its other 12 rejected
  explicit method arguments or the generic receiver in a protocol requirement.
  See logs/arch-{n49g,go}-safe-*, n49g-specialization, replay-n49g-all and gate-n49g.
  No change in any of the 6,135 check and build verdict pairs. Native and seed stages 2/3:
  `5eb9056a8547e96aa1cd89fc16b306afa1c65b8d4a1ed7bd621771666484de4e`.

- n50u: 425 hydrated callable tests (23 Go files, 118 multi-file). calls-go-ref2 ran
  342 programs and rejected 83 inputs at both -O0 and -O3. All 342 exit codes matched
  on Linux x64 (both optimizations), i386, Arm64 and WASI. The original and runtime-fed
  x64 programs retained zero heap bytes. Compiler checks and builds rejected 82 inputs.
  The raw calls-n50u-* runs report #379: Go check accepts the typed indirect call in
  an unused helper; Go build needs a concrete target set. Native uses its indirect ABI.
  Go check alone rejects #361, a read-only snapshot of a mutable binding. Both builders
  return 86. There were no other differences. 117 loop and alias programs passed on
  x64/i386, 116 on Arm64/WASI. probe-n50u-loops passed 19 under 32 MiB at both levels.
  Repeated capture reuses confined slots or releases an independent environment. An
  escaping mutable reference is still rejected. All 6,135 inputs replayed (730 reviewed,
  zero stale or unexplained). preflight53 and gate-n50u passed. Stages 2, 3 and an
  independent Tetra-only build: fdb461517918d96c36b7e968ecbaa339065cbe0b0439279c7efebd851f37f541.

- n51j: lexical cleanup now releases unfinished call arguments before defers and locals.
  Branches retain separate live state for mutable Drop values. A deferred drop reserves its
  original owner. Direct and projected consumption invalidate just the affected storage.
  56 exit paths and 17 receiver paths passed at -O0/-O3 on x64 and at -O3 on i386, Arm64
  and WASI (n51g). No retained heap on x64. Go rejected six valid exit paths and missed
  cleanup in nine more. Go also omitted one temporary drop and invoked one explicit drop
  twice. Native rejects all 39 invalid paths, including 10 unsafe Go acceptances (n51f/g).
  125 alias programs and all 14 temporary handoff programs matched Go on x64/i386. All
  released heap storage, including both x64 optimization levels. n51j still rejects the
  181 invalid alias programs. Rechecked heap_views and lifetimes including the single-field
  use-after-move diagnostic that failed gate-n51h and the projection that failed gate-n51i.
  replay-n51g-all: 6,135 cases, 730 reviewed differences, none stale or unexplained.
  replay-n51h-island: 512 inputs after the deferred island correction. preflight57 and
  gate-n51j passed, stage 2/3 and local rebuild SHA-256:
  ac87741f4e280293dece21c064a0eb418280efe380480c7d1e5e7b0f3e02ef59.

- n52: check every concrete imported body before discarding unreachable IR. Keep provider
  availability checks on live code. Verify inout replacements after resolving direct and forwarded
  callees, distinguish a field write from a change of its backing, and validate pending arguments,
  loop edges and defers. Disjoint fields keep independent identities, even on inout parameters.
  502 Go ownership and borrow cases (133 multi-file) match at check: 71 accepted, 431 rejected.
  All 46 legacy declaration cases also match (31 accepted). At -O3 all 59 programs built by Go
  in bindings52 build natively. Native also builds 12 where Go cannot lower an indirect call,
  supplies no allocator, or fails to lower descriptors or classify the memory runtime. See
  arch-tools-go-bindings52 and arch-n52q-bindings52. No extra native refusals in that build set.
  The 152 valid overlapping/disjoint argument cases ran with Go and natively. The native compiler
  rejected 208 invalid cases, including 80 accepted by Go check. Rebinding: 148 valid programs,
  110 rejected, including 52 accepted by Go check. The 14 additional invalid projection and
  argument-order cases failed check and build. All seven valid projections ran on all four
  backends. Two shared records need cleanup under row 17 (probe-n52q-safe-project).
  The two Go window tests returned 42 and four range tests trapped at both optimization levels
  (Go 1, native 70 as for other bounds traps). Go needed a higher address-space cap than 32 MiB.
  All 148 rebindings ran at -O0 and -O3 with no retained bytes on x64 and at -O3 on i386.
  All 152 argument tests ran on both and on ARM64 and WASI. The latter two now implement
  descriptor replacement and run 112 rebindings each. They reject 36 explicit drop programs
  outside the frozen target support. Go cannot build any of the 148 on either target.
  Fixed unused provider resolution (gate-n52q), declaration order (gate-n52s) and an independent
  field in the generated Studio app (gate-n52t).
  preflight65, replay-n52u-all (730 reviewed differences, none unexplained or stale), n52u-scaffold
  and gate-n52u passed with cross and Wine. Stage 2, stage 3 and native rebuild SHA-256:
  56cae26bffe75385a2cb47ad0b5d5e7ced3da1cd8ac9054288d81571966e9f20.

- n53: use private storage for mutable strings and checked replacement for literals. Track
  one-to-one rotations, stable indexed loans and changes of index, base and control path.
  Lower catch on an infix operand. Keep result ownership through named, guarded and throwing
  constructors. For independent owners of an entire shared collection, retain and retire the
  exact live allocation. Do not extend the lifetime of a subview or detach an inout loan.
  All 233 x64 stress programs at -O0 and -O3 retained zero heap bytes within 32 MiB, including
  96 rebindings of a projected field (126,356,593 bytes allocated). All 44 invalid cases failed.
  See probe-n53l-safe-*, arch-n53l-invalid-*, n53l-managed-detach and n53l-ilp (QEMU i386).
  The 45 memory v2 builds agreed on 24 accepts and 19 rejects. Native also ran the distinct
  collection move and nested optional owner for 1,500 iterations. Go cannot prove these
  transfers. No change to rejected inout string concatenation. The 164 isolated examples
  passed status checks; 16 still retain bytes, tracked under 17 and 19.
  replay-n53l-all (6,135): both/Go/native/neither 3,048/30/414/2,643 check,
  3,168/7/279/2,681 build. All 730 differences reviewed; none stale or unexplained.
  Renamed a shadowed local for the seed; n53l, n53m and gate-n53m stages 2 and 3:
  4f6b59c3261f7097d14a26521e152d2cabbc4ff666383ef7aa0f272af12710a0.
  Preflights 67 and 68 and the full cross and Wine bootstrap passed.

- n54–55: isolate checked internal byte allocations to synchronous calls with no outward
  pointer path. Retain the owner lookup for frame-local raw slices. Check pointer uses before
  releasing storage at a loop back edge. Preserve old heap storage through a failing replacement.
  On success or throw, retire exactly the owned fields of a partially borrowed or nested sum.
  Verify all compatible callback error producers, and direct wrapper and inout transfers.
  Only adopt a heap value after an unconditional change from an island view. An inout assignment
  can retire the private previous record without adopting borrowed fields of its replacement.
  Preflight 69, replay-n54d-all, n54d-managed and n54d-ilp passed. The byte tests cover
  recursion, pointer-carrying errors, persistent global data and rejected overlong views.
  A direct loop exhausted 32 MiB in n54b. Checkpoint reuse fixed it. A nested sum still
  exhausted 32 MiB in n55k. n55l proves the pending nested operand on both paths.
  n55l: all 164 reviewed examples and 83 drivers passed status and zero-live-heap checks
  at -O0 and -O3 (probe-n55l-parity-heap, probe-n55l-big). All 33 previously retaining
  programs ran for 1,100 iterations within 32 MiB in both modes (probe-n55l-safe-closed).
  n55l-managed and n55l-ilp passed, including the new inout, callback and mixed-error loops.
  Preflights 70 and 71, replay-n55l-all and gate-n55l passed with cross and Wine.
  All 730 differences on the 6,135 inputs reviewed. Stages 2, 3 and native rebuild:
  `7c5218f80d4c3e4f05062111033eb9c488f987f1889a2d2f870a7f06a3f2701f`.

- n56: unsealing a legacy secret preserves its privacy requirement through aliases,
  calls, control flow, projections and partial stores. Public declassification uses the
  explicit checked operation. The broker tests link actual permit and denial objects,
  exercise the guard at -O0 and -O3 without PATH tools, and reject altered bindings.
  Recheck borrowed results after await, including a reborrow through an alias. An
  immediate copy ends the loan and releases the temporary owner. The 11 async drivers
  passed at both levels within 32 MiB (probe-n56i-async). n56i over-rejected case 5412.
  n56j retained the original owner when lending a view of an ordinary value parameter.
  n56m exchanges async T4I and TOBJ contracts. The Linux linker resolves a nested await
  to the consumer's scheduler. A one-runner test observes a second job run before the
  suspended first job finishes. Both producers passed 14 native-consumer runs in total
  (active-n56m-2), including two workers, mixed heap/scheduler requirements and dead calls.
  Go consuming its own async objects timed out even on a scalar leaf (abiex-n56l-await_leaf);
  Go build also rejects a borrowed result on a local owner. In isolated check mode both
  compilers agree on all 28 imported callers. These supplementary Go runs are not passes.
  verifyFront-n56m: 807 supplementary inputs, 234 dual accepts, 564 dual rejections.
  The other nine are one v2 read-only capture (both return 86), two out-of-order struct
  declarations (both agree after reordering), four temporary/copy cases exercised by the
  async drivers, and two additional native secret-leak rejections (inout and loop control).
  The added source client is staged from a template to keep the frozen inventory intact.
  Preflights 73/74, replay-n56m-all2 (6,135 per lane, 730 reviewed, zero stale or unresolved),
  go-check-n56m and gate-n56m passed, including cross targets, Wine and negative tests.
  Stages 2, 3 and native rebuild:
  `b46be66a28bf7a1805a167915eccecfbaf317e6ca01fc757c027b4ce14823166`.

- n57f: check and prove agree with Go on 629 supplementary inputs, including exact
  obligation counts (proof-n57f-{contracts,bounds,scope,edge}57). Before these changes
  160 of the first 520 differed. Use signed magnitudes for interval endpoints, immutable
  facts scoped to each arm, typed call and cast results and checked alias chains. Count
  only the requested module. The contracts example and its local-value variant each prove
  seven obligations. Test both stdout and error status. The first edge experiment put a
  struct after functions, a known source order difference. Move it before functions for
  the comparison, without changing its body. Export exact predicates on borrowed, consumed,
  derived and 64-bit interfaces (eight byte matches, ifdiff-n57e); reject a different
  predicate even under a recomputed file hash. The two compilers ran the wide-bound example.
  Preflights 75–77 and go-check-n57f passed. replay-n57f-all: 6,135 per lane; 730 reviewed
  differences, zero stale or unresolved. gate-n57f passed bootstrap but its negative harness
  added a build output option to prove. Verify both the divisor rejection without that
  option and usage error with it. proveArgs57 and the new regression suite passed. gate-n57f-args
  passed all but its last case: materialize still needs the output option. Restore it
  for every action except prove. prove-reject57 passed all five affected cases, including
  the changed Todex. Repeat the whole gate with the next candidate. Native and stages 2/3:
  `041e94abd29ba6be0f1dfc3da2737882cf5c9c1b3c95ba1af4e368ebb183cfa7`.

- n58f: PLIR stack validation, reachability, layout, register, vector, PGO and machine
  guard tests passed. Emit index proofs from the actual operand stack, check branch
  dominance and invalidations, and remove only proven guards in generated code.
  rep-n58f-lower: 73 fixtures, all 157 common loads/stores agree (85 removed, 72 kept).
  Go also reports five sites in dead helpers and four inside two copy loops. Native
  prunes the dead code and uses a checked bulk copy. Calling the dead helpers exposed
  a bad proof on a malformed nested view. Revalidate the original window first.
  rep-n58f-live passed all ten decisions. rep-n58f-matrix: 42 fixtures, all 122
  decisions agree (64 removed, 58 kept). In 25 branch tests Go fails translation
  validation on a constant negative and removes a needed guard after a limit change.
  Preserve that guard. The native negative test traps with status 70. The bounds suite
  checks proof IDs, IR, x64 machine guards and execution under both allocators.
  The supplementary allocation audit found more work on private copies and columns.
  Of 94 -O3 report fixtures all built; the assembler case needed as on the Go PATH.
  perf-n58f-{quick,levels}: all nine workloads matched Go and an independent C build.
  The six main workloads passed -O0/1/2/3/s and --release including malformed JSON.
  -Os was 11,831 bytes vs 16,480 at -O0; --release and -O2 matched byte for byte.
  The 100,000-task and million-row checks also matched Python, as did HTTP responses.
  soak-n58f: 10,240 actors, four workers, 301 samples in 300 s after warm-up. RSS
  43,308 KiB initially and finally; peak 43,312 KiB; no high-water growth. The runtime
  stopped for measurement, resumed and collected every result. perf-n58f-{pilot,sustain}
  exposed throughput losses on longer scalar loops and ECS. Keep row 72 open.
  All 48 tests ran in the 24 modules independently enumerated under lib, examples,
  packages and runtime. The negative harness passed including prove and materialize.
  Preflights 78–80, go-check-n58f, gate-n58f (CROSS and Wine) and replay-n58f-all passed.
  6,135 per lane, 730 reviewed, zero stale or unresolved. Stages 2/3 and native rebuild:
  `d56540b21cf4e7edc6884259ab7c6e55c4f1e4fa29b659db6e6e89ba727c10a0`.

- n59–60: split only private scalar arrays without layout escapes. Intersect storage
  widths across every writer. Unknown stores restore full width. A signed column
  sign-extends on both the scalar path and the packed path. Keep complete i32/u32
  updates in four SSE2 lanes on supporting targets. Execute the scalar tail. Tests
  cover signed boundaries, repeated writes, alias and ABI guards, 1–67 rows, exact
  image sizes and four live operands. A missing negative-literal rule first cost
  184 bytes instead of 32 in the widened sample; n59d-columns and n59e-columns-depth
  passed after the fix. n59e-profile exercised training, applying, layout and rejection.
  perf-n59e-ecs: 160 rounds over one million records; same digest as the Go and C
  builds. Median CPU over five samples 0.13835 s native vs 0.22783 s Go. Peak RSS
  medians 18,572 vs 19,436 KiB. Continue with scalar loops and allocation pressure.
  n60c: frame storage now covers zero-length buffers, read-only scalar calls,
  synchronous windows and private snapshots. Materialize a separate copy before a
  mutation and keep its runtime size check. Remove copies only for proven direct
  reads with no intervening write. Reject budgets one byte too small. Seven named
  allocation programs matched Go with no heap request (probe-{go,n60c}-copies).
  An initial alias test used a moved owner. With both reads through its new binding,
  n60c-reports-copyfix passed. The original report tests also pass. The 94 base and
  73 lower fixtures built again. Twelve extra removals in the latter are constant
  indices into newly private frames. The 122 matrix decisions still agree with Go.
  All 42 test programs built (rep-n60c-matrix).
  Preflights 81–82, go-check-n60c, replay-n60c-all (6,135 per lane, 730 reviewed,
  zero unexplained) and gate-n60c (CROSS and Wine) passed. Native and stages 2/3:
  `aaba795690f4ba2090673538a2e545403a64cfb859170f40ecf6f81cd6b7e552`.

- n61–63: keep local scalars across loop edges and spill at calls. Restrict tail
  calls to safe scalar and forwarded inout arguments. Keep aliased loop operands on
  the stack. Guard state specialization, indexed reductions, rotates, inlining and
  exchanges by the IR types, control flow and escapes. Reuse a successful bounds
  check only while its index and slice remain unchanged. scalar.mjs compares integer
  widths, shifts, overflow, signed division, aliasing and state changes with Go.
  The first passes lost PGO variation, ignored an inlining prohibition and leaked
  two dereferenced receivers. n61d, n63c-profile and n61k resolved these. The
  checked-store fixture now uses a dynamic bound; n63k-matrix still agrees on all
  122 decisions. The million-call sample at -O0 exhausted an 8 MiB stack. All nine
  samples passed at both levels with 128 MiB, and at -O3 on the normal stack, with
  zero live bytes (probe-n63p-{allstack,standard}).
  Sample the clock only for pending deadlines in serial turns. Avoid redundant
  empty scope and packet scans. Reran capacity, lifetime, cancellation, deadline,
  relay, TLS and task tests. perf-n63p-long: identical digests across all nine
  sustained workloads. Wall seconds below are medians of three rotated samples on
  CPU 2, native/Go. Peak RSS was lower in every case.
  Matrix 2.34/2.51, JSON 2.39/2.49, table 2.42/2.59, sort 2.44/2.34, SipHash
  2.47/2.37, echo 6.61/6.76, island HTTP 5.75/6.76, tasks 2.18/5.09 (7,744/14,272
  KiB), ECS 2.25/2.39. Investigate the remaining 4% sort and hash gaps.
  Preflights 83–86, replay-n63p-all (6,135 per lane, 730 reviewed, zero unexplained)
  and gate-n63p (CROSS and Wine) passed. Native rebuild and stages 2/3:
  `6e7e47ad4a9438565408962c060315978b7bee3a58c7f4e7ab7bc35ebf9170cb`.
  Two additional -O3 generations matched:
  `40e6a66e7488ea75325ffe5330bc451b7326ece5a309400f3ce74f9ad9bb1d0d`.

- n64: checked explicit selfhost, auto and builtin selection, including the wider
  ILP32 subset. The explicit mode now rejects unsupported calls before optimization.
  The Go reference needs its assembler on PATH for admitted actor programs. Retested
  those with its ordinary tools and the native build with an empty PATH. Verified
  14 explicit x64 cases plus four builtin and four ILP32 admissions. The first
  Surface test accidentally suppressed package lookup with -I; the corrected build
  now reaches the expected runtime rejection (n64h-actor_capacity).
  Bound the real SysV actor object through --runtime-object. Validate v10 contracts,
  signatures, writable data and relocations. Dispatch by resolved entry ID. The
  external scheduler failed at its first protected stack switch until the entry
  code enabled and locked SHSTK. Bare names then broke module-qualified dispatch.
  After both corrections, 15/15 native applications matched Go stdout and exit
  status at both -O0 and -O3 (override-all-n64g-{0,3}). This includes 256 tagged
  round trips, a recycled actor, monitor notifications, cancellation, task groups,
  two timer waits and qualified actor methods. The provider for the bare ping-pong
  program, from actorsrt.BuildLinuxX64, has SHA-256
  `73b98abeb397d17c4d4ff30998fa61e4ba843a6a4b5967938c6a3871e4e140d5`.
  A binary mutation helper first matched name prefixes. With length-prefixed
  symbol matching, all three executions and 18 malformed or missing inputs gave
  the required results (mutate-actor-n64h-named). Native privacy and ordinary TOBJ
  links passed again, as did actor lifetimes and both compiler source checks.
  Continue with typed messages, object-backed tasks and descriptor calls.

- Reopened 36: Go and native relay commands each passed with two native programs.
  A new pairing of one program from each compiler exposed incompatible typed packet
  tags. Go sent the type fingerprint plus the variant. Native sent only the variant.
  Both mixed pairs exited 70. The same-compiler controls passed. The first harness
  used a nested process, correctly refused by both credential checks. Direct relay
  children produced the measured results (mix-{go-go,go-n64h,n64h-go}-parent).

n64i: scalar enum messages use qualified Go wire tags, padded to the widest arm. A mixed
sender/receiver experiment caught the prior ordinal-only encoding (status 70 in both directions).
Six exchanges now pass: native/native and both mixed directions with one and two workers. Both
packet checks assert the wire tag and cleared padding. A different enum with the same layout
traps. Native and mixed TLS, peer identity, revocation, epoch, reconnect and descriptor checks
pass. The compiler source also passes both checkers.

- n64j–r, runtime objects: use the selected scheduler's real entry, typed mail
  slots, staged task results, actor state, 21 descriptor operations and 16 Surface
  calls. Keep upper halves and decoder generations for typed results in sparse
  storage only when used. Reject mutable broker data and external actor limits.
  A scheduler hook from checking unused imports had no code after optimization.
  Dropping that hook after reachability fixed the undefined label. The pure enum
  import now returns 42 at both levels with two workers (probe-n64q-const).
  In override-all-n64r-wide-{0,3}, 34/34 executions matched Go per level, including
  2–8 physical result slots, nested payloads, groups and cancellation. objects-n64r
  passed 33 checks and two socket exchanges using the pinned real scheduler above.
  Tested every headless Surface operation. Both compilers returned zero with both
  optimizer settings. The native run retained no heap. Short reads, writable polls,
  embedded NUL and long paths passed on x64, i386 and the external scheduler
  (exchange-n64o-*). Native privacy, actor_capacity and both compiler checks passed.
  Three runtime differences are intentional: mismatched message enums trap at 70
  instead of 255, a different decoder for an erased task traps instead of returning
  42, and a wide typed failure preserves -901234567890 rather than truncating it.
  The legacy scheduler does not support trusted ownership transfer. Both links
  reject it. Its owner-reuse probe exits 3 on both. The reference task_groups hung
  even with two slots and logical time (20 s limit each). Native returned 0 twice
  with those flags (probe-{go,n64q}-groupslimit); no reference pass claimed.

- n65f: a real deadline used to include system uptime, sometimes negative
  as i32. A process now measures elapsed nanoseconds before rounding. Clamp
  nonpositive delays and saturate at 2147483646. Preserve logical time, including
  on ILP32, except for ILP32 live I/O. Explicit logical time still takes precedence.
  First enabling the ILP32 logical default made live relay peers race past their
  deadlines. The i386 relay and clock checks both pass after separating live I/O.
  The previous direct poll blocked a scheduler worker. Added a Linux timer and
  signal thread with guarded stacks, epoll, timerfd and signalfd. Suspend a wait
  on a duplicate nonblocking fd. Match one-shot results by slot and epoch. Check
  the capability, deadlines and interests. A descriptor must not outlive its wait.
  reactor-n65f and ref-reactor-a both passed: a peer ran before any input,
  two ready reads, writable and hung-up pipes, timeout, invalid parameters,
  signals (130/143), two guarded mappings and process threads. Ran -O0 and -O3
  with one and two workers. Both compilers reject capturing or acquiring an I/O
  capability in a spawned worker (io65-*-cap and io65-{go,n65f}).
  real-actors-n65f: 24/24 serial, 20/20 dual match the frozen reference and
  expected status. Four exact-time tests run only with the virtual clock. The
  real-clock probes check elapsed ranges and saturation (probe-*-clock65-*).
  Five other paired fixtures needed investigation: two legacy paths (with
  matching paths both return 42 or reject a private call), actor_results and
  futures (Go frontend errors), and actor_state. In the latter Go reads 1 for
  optional 3 and returns 19 instead of 21. Without the optional, it sends 21 but
  times out on a later turn. Native returns the expected payload each time and
  passes on two workers with a wait before reap; reaping immediately after a
  message races the sender. See probe-{go,n64q}-iso65-* and probe-n65f-clock65-*.
  Preflight 88, replay-n65f-all (730 reviewed, none unexplained) and gate-n65f
  with cross builds and Wine passed. Stage 2/3 and native rebuild:
  `69def2333fb0e90070f05cc88c66adefed5aa115cfd0d70047c9f2de2f43af89`.

- n65g–h: share the wait lifetime, slot generation and cancellation rules on
  Linux and macOS. Darwin registers one-shot read/write filters on a close-on-exec
  duplicate. Both compilers produced an x64 Mach-O executable for the real CLI
  reactor fixture (88aee751af19) at -O0 and -O3. Verified libSystem imports with
  llvm-objdump at -O3, including kevent, kqueue, fcntl and close. No Darwin host
  was available for execution. The desktop clock now measures elapsed time.
  Reran actor_lifetimes, actor_capacity, ILP32, Linux reactor and Darwin binding
  tests. All passed. Repeated the paired serial and dual actor runs: 24/24 and
  20/20. The stack-fault checks remain in 31; process timing alone cannot close it.

- n66: load the verified Linux x64 Tetra reporter only for reachable traps,
  heap use, debug signals or guarded stacks. Capture real fault contexts on
  alternate stacks. Index final machine addresses and frame transitions. Use
  repeated field types and the physical element stride for large fixed arrays.
  The earlier shared field key broke overlapping pointer copies. The retained
  bounds reason also collided with the new diagnostic tag. Both regressions
  are fixed (gate-subset-n66h, replay-n66g-priv and both privacy-n66g runs).
  Go and native agree on all 11 cases at each of -O0 and -O3: five signals,
  recursive and 18,000-word frames, a secondary actor, fixed indexing, panic
  and out-of-memory. See fault66-go-*, fault66-n66e-* and faults-n66i-legacy.
  Also exercised a scoped thread guard, negative and compound stores and a
  normal large array. Keep the existing status 70 for raw/view and island
  failures. Verified managed, telemetry, bounds, heap_views and island_guard.
  The Linux legacy arena now grows on demand. arena67-go and arena67-n66i
  agree on nine outcomes across three allocator selections, including a 72 MiB
  success and a 512 MiB request under a 256 MiB cap. For the small v2 control,
  Go needed more virtual space; both passed with a 2 GiB cap.
  preflight90 and replay-n66i-all passed: 730 reviewed, zero unresolved or stale.
  gate-n66i stopped in browser.mjs: structured Linux builds omitted the reporter.
  n66j direct and materialized Studio are byte-identical again (869,760 bytes).
  n66j-browser, n66j-units and n66j-todex_run passed. Full gate still required.

- n67: standalone Linux x64 now selects workers from CPU affinity, actor slots
  and --actor-workers at startup. Grow on demand. Local queues alternate fresh
  and resumed turns. Steal fresh entries only. Wake the owner of a saved stack.
  Release cold stacks on the dispatcher, before reuse of a completed identity.
  The first automatic pool scanned all slots and woke every thread on every
  call. 10,240 messages took 11.75 s and 41,472 KiB peak. With queues: 0.136 s
  and 6,840 KiB versus Go 0.779 s and 9,724 KiB (actor67-baseline, actor67-pin2).
  All 22 CLI/runtime probes agree on status and bytes, including a blocked
  primary, future composition, cancellation, sender identity and backpressure.
  The three scheduler modes now produce one image with --allocator=global.
  Preserve the explicit --memory-runtime-v2 lifecycle observer for the soak.
  The original immediate reap in actor_state fails under load on SMP (exit 3).
  A message is not a join. Keep that exact case on one worker and check all of
  its assertions plus a successful wait before reap for 2,048 turns on automatic
  and dual workers. Reap still fails for a live child and is idempotent until
  replacement. Go and native agree on worker affinity over yields and waits
  (probe-*-affine67-*, two levels). actor_capacity, reactor, faults, telemetry,
  and real-actors-n67e (24 serial, 20 dual) passed. Preflight 91, replay-n67e-all
  (730 reviewed, none stale or unexplained) and the full cross and Wine gate
  passed. Stage 2, Stage 3 and the native-only rebuild share SHA-256
  `f0fb175e1742f2feeff72673e08ca9e868a67b3ca6ce4bf5bc330249265ea0a7`.

- stdlib68: drove all 93 original Go standard library tests with the seed's Go
  API and a private test-only overlay routing the 33 build call sites to n67e.
  No change to expectations or test inputs. All reference tests passed. The
  21 core and five server tests passed with both compilers: including command
  line tools, IPv4/6, process and files, math and time objects, numeric and
  JSON streams, cryptography, TLS, isolated PostgreSQL, HTTP and TechEmpower.
  Of the other 67 native tests, 11 passed. Three generated empty/live element
  programs returned 42 rather than trapping. Other failures include wrong
  trap status, seven missing constructor or resize refusals, diagnostic text
  and the authenticated provider lifecycle trace. These parameterized cases
  supplement the fixed inputs for the existing rows; reopen 16, 18 and 31.
  Keep the frozen verdict maps unchanged. The Go oracle is for comparison
  only; the native compiler ran with an empty PATH. See stdlib68-*-other.

- soak-n67e passed: 10,240 actors, four workers, 301 RSS samples over 300 s
  after warm-up (43,400 to 43,404 KiB). The evidence stop resumed and exited 0.
- n68d: validate complete transfer ranges and occupied swap cells, including
  the last element, before writing either operand. Preserve packed zeros. Keep
  explicit element loans live. Require a fresh bound carrier and prove that
  inout replacements have release authority and no deferred aliases. The
  explicit v2 raw extent and atomic alignment traps now exit 2 on Linux x64.
  All additional refusal and invalid-operation tests passed, including the
  seven previous false acceptances. Of the last 67 stdlib tests 37 passed;
  the remaining 30 had matching exits and output but 75 missing provider
  traces. Keep 18, 31 and 32 open until the ownership counters also agree.
  managed and ilp32 exercise the range checks and successful calls. Preflight
  92, replay-n68d-all (730 reviewed, zero stale or unexplained), and the full
  cross and Wine gate passed. Stage 2/3 SHA-256:
  `62ffac553ceb783aed780e32689c08e220f2ea47f714e40c000b706fdb64be1a`.

- n69h: the Linux provider now measures logical owners separately from storage
  for boxes and empty descriptors. Unauthenticated diagnostic traces exposed 25
  leaks among 75 standard-library observations. Fixes cover both replaced carrier
  fields, owned optional payloads, scratch loans and copying a byte view once.
  All 75 observed counts now match, with zero outstanding bytes (stdlib68-n69h-diag).
  The verifier still rejects the missing provider binding. Do not count 18, 31
  or 32 until the unmodified release checks pass. Preflight93, replay-n69h-all
  (730/730 reviewed) and gate-n69h passed. Stage 2 and 3 SHA-256:
  `ec40eb91d6ded6faadd0d4911baf8666c4af7f38175d3b48fc65ca7ceafc58d1`.

- n70e: pinning multiple parked actors to one dispatcher stranded work behind a
  blocking pipe read. Prefer a dispatcher without a resident stack before stacking
  work. The original and forced-park capacity tests passed 20/20 each. The worker
  harness now exercises prepare, abort, activation, FS restoration, detach, page
  protection and footprint at O0/O3. The shutdown check rejects live claims.
- n71a–s: the strict exit check caught missed releases. Narrower loan proofs cover
  synchronous pointer arguments, projections and separate inout outputs. Retire
  nested text temporaries, private slice literals and copied mailbox payloads.
  For implicit storage without an exclusive local, maintain a distinct region list.
  A closed call tree with scalar inputs and result can retire the region on every
  return. Otherwise the process owns it. Explicit retirement unlinks a member;
  the region cannot retire outstanding loans, shares or exported tokens. The
  shutdown invariant remains in force for all claims, including nonmembers.
  The borrowed temporary projection test allocated 268444160 bytes under a
  32 MiB limit, peak 1048610, zero live. All 50 lane71-n71q samples passed.
  GDB counted zero outstanding claims among 334 UI unit and 118 demo births.
  n71r: preflight96 and the frozen replay passed (730 reviewed, none stale).
  The standard library diagnostic counts match 75/75; binding still outstanding.
  The full gate exposed a crash in Surface's dynamic libraries: libc read its
  private TLS using the provider's FS base. n71s preserves loader TLS for the
  original thread; packets.mjs and memory_runtime.mjs passed at O0 and O3.

- n72b–d: Give imported String results a region. Preserve the process binding
  across TOBJ calls and validate the pointer, token, domain and authority at
  each drop. Added typed owner resolution, generational domains, bounded remote
  draining, transfer preflight and recovery. The complete cross and Wine gate
  passed (preflight98, gate-n72d), including the previously failing abi-imported.
- n73f: authenticate the 18-entry Linux x64 provider, process root, authority
  record and immutable configuration. Validate slots in the compiler. Keep
  user TOBJ imports restricted to the three ownership calls. Quiesce workers,
  seal the teardown plan and verify each target before releasing it, root last.
  Recheck the read-only control, evidence and plan pages. Native SHA-256 block
  dispatch checks target CPU support at execution. The scalar and accelerated
  paths both matched independent hashes (seal73-n73e-base, -opt, seal73-n73f).
  Median owned_vector time over five runs fell from 94.08 to 2.21 ms.
  The Go V4 decoder and invariant checks accepted both O0 and O3 snapshots:
  52 scopes, 27,648 bytes. Profile and configuration hashes match the seed
  (oracle73-n73f). The 16 fatal-path cases exited 70 with the exact fault class.
  The five reference transfer groups in memrt-go-73-ref confirm that logical
  payload is independent telemetry, including when no physical block moves.
  Debit authenticated usable sizes, never the caller's telemetry value.
- stdlib68-n73f-{core,server,other}: all 93 original tests and 204 subtests
  passed. The release observer authenticated the actual root in every case.
  No observation-only override was used. Preflight100 and replay-n73f-all
  passed (730 reviewed, zero stale or unexplained). Building Stage 1 exposed
  an aggregate lifetime limitation in the Go seed. n73g uses the image writer
  for the same registry preimage. The seed build and native rebuild, managed,
  memory_runtime and object_link passed. The owned_vector executable is byte
  identical to n73f. Retest the complete gate before closing row 31.

- n73g: preflight101 and gate-n73g passed, including Linux, Wine and cross-target
  checks. The rebuilt Go seed produced a working native compiler. Both native
  stages matched SHA-256 881f1de78132606db963af707fb6f6854ca8f11bb34eda8f5d92b9fad71894f7.

- Chromium Canvas2D, chrome74-n73g-d: six DOM event flags, BGRA pixels and the
  Studio body matched. The header reported a real extra 1 MiB of linear memory.
  n74a bounds acyclic guest stacks from the call graph and keeps the checked
  1 MiB fallback for recursion and dynamic calls. chrome74-n74a-a matched all
  pixels of three settled Studio screens and both adapter frames. Both guests
  started at 64 KiB. Studio used 768 KiB after interaction on each compiler.
- Reopen scalar operators, runtime selection and WASI faults. The web import
  audit found WASI fd_write in browser modules and missing scalar providers.
  Frozen case 2515 (7cc4a6f7f327) exits 70 on Go with INTEGER_DIVIDE_BY_ZERO.
  n74a on Linux exits 136 with no diagnostic at both -O0 and -O3; see
  probe-{go,n74a}-divide74. The acceptance verdict remains correct.

- n74e: preflight102, replay-n74e-all and gate-n74e with CROSS and WINE passed.
  The native rebuild and stages 2/3 all produced SHA-256
  509e1b2d6ad8f4f168d6610eaf4d5e13f7df044c2e932f89f189d936c2a70221.
  All 730 check/build differences on 6,135 inputs remain accounted for.
  Integer division and remainder now select the scalar provider. Case 2515
  emits the exact reference diagnostic to stderr and exits 70 at O0/O3.
  scalar_traps.mjs exercised Linux x64, i386, ARM64 and C callers, checked x32
  and Mach-O artifacts, and linked a Windows archive. Wine ran the PE and
  the C client. wasm_traps.mjs verified WASI, the browser error object and
  the guards against a returning host. The Web ABI no longer imports WASI.
  chrome74-n74c-a matched all imports, frame hashes and memory sizes on the
  adapter and Studio. A separate Node run of the scaffold exposed a data URL
  failure when the caller supplied its own text runtime URL (trace74-n74e).

- n74f: the loader honors a supplied text runtime even for non-hierarchical
  module URLs. n74f-browser and n74f-scaffold-live passed. Chromium
  (chrome74-n74f-a) checked full-frame equality including the header for
  all three Studio views, plus two adapter views, six DOM event flags and
  a 768 KiB Studio peak on each compiler.
- The generated desktop Studio template intentionally has no Web step exports.
  Go rejects its Web build (app74-ref1/2/3). A test-only adapter exports its
  actual step, shutdown and profile routines. The Node runner uses Blob URLs,
  the MET2 clock and one presented frame per measured composition commit.
  measure74-n74f-blob: 30 fresh Node processes on CPUs 2,4,6,8, 810 frames,
  27 distinct images per run. Cold, warm, input and build+raster p95 were
  74.45, 9.92, 10.66 and 7 ms (limits 150, 80, 20 and 8). Raw native results
  match independent aggregation. Go rejects its own runner's extra handle
  field. Both readers emitted identical results on the legacy projection
  with the same measurements. The earlier data URL run missed three budgets.

- Reopen 46 for the CLI host. Running the generated modules directly in
  Chromium does not validate the CLI. The CLI audit found that runner.t4
  probed Node, ran console modules there and refused interactive imports.
  The frozen compiler uses Chromium for the Web CLI and reserves Node for
  the separate Web harness and WASI. See current_supported_surface.md:1404.

- n75e: the Web CLI now probes real Chromium, runs the generated module
  on a private loopback origin and propagates output and exit status.
  n75e-browser exercised JSPI, three BGRA presentations, UTF-8 output,
  status 42, saved companions and profile cleanup. n75e-tooling observed the
  live Studio process and a 12 s timeout for the unattended event loop.
  Its real interactions are covered separately by chrome74-n74f-a.
  gate-n75e stopped at the outdated TLS pin consumer after isolating TLS
  compilation from plaintext HTTP. assets75 and gate-n75e-assets passed
  after correcting the consumer. Preflight105, CROSS, WINE and replay-n75e-all
  passed. Stages 2, 3 and native:
  491ae1c279bc0f79fe198377350a72de6dc8530cbfb99ceec072061034e9a07b.
- cli75-go and cli75-n75e: 505 extra command-line probes. Initial gaps
  include 137 different success or guest results, 140 error codes,
  26 channel and four text differences. Of 60 remaining file-set differences,
  most are the optional Go cache or separate native debug symbols. Reopen
  29: memory runtime selection, code generation and host ISA receipts are
  missing from the requested outputs. Keep native safety checks and extensions.

- n76i: command_flags.mjs and tooling.mjs exercise help on stderr, options,
  successful messages, entry paths, empty guest arguments, artifacts and status.
  Compare cli75-go with cli75-n76i: 505 invocations, 384 match on status, streams,
  success output and files; 102 differ only in generated files (Go .tetra_cache;
  five also have native split .debug). The other 19: native rejects six invalid
  scheduler combinations in both build and run before use; four bare -o forms
  run the retained executable rather than searching PATH; three supported
  extensions are check --target, build --soft-float and materialize -Os.
  The tests execute the retained and materialized images, including a PATH
  collision. Diagnostic wording is not counted as exact text parity.
  routes76-go and routes76-n76i: 18 allocator, target, debug and CPU variants
  agree on outcome and policy/route. Memory selection is emitted with explain
  and memory reports. Unsupported explicit global allocation fails early.
  On Intel, --cpu binds the artifact and manifest hashes to the selected codegen
  tier and live CPUID/XCR0 hash. Raw host state is not published. Compare both
  compilers' canonical receipts, machine instructions, guest results and tamper
  refusals in optimization.mjs. Unattested linked code remains opaque.
  preflight108, gate-n76i (cross and Wine), replay-n76i-all passed. 6,135 cases,
  730 reviewed, zero unresolved or stale. Stages 2 and 3 both matched n76i:
  `38f4f25ad435e5b072b0fd5da62e97e75b43ed77235c00610de1106a225d9f24`.

### Package identity and capability delegation (n77d)

- Check 57: nested package entry points resolve against their physical owner, including aliases
  through another search root. Both alternate-entry authority probes now fail before codegen.
  Duplicate modules across roots fail. Equivalent IPv6 and mapped IPv4 grants share one scope.
  Lockfiles retain UI and user-data declarations without converting them into unrelated grants.
- The additional 138 grant probes agree on 129 verdicts. Three native extensions accept tasks,
  budgets or a restrictive unsafe rule. Native also rejects three attempts to re-delegate authority
  and three unused extern declarations without link permission. These do not bypass restrictions.
- The 6,135-source check/build replay confirms the same 730 reviewed differences, none unexplained
  or stale. Preflight 109 and the complete cross/Wine gate passed. Stage 2 and 3 SHA-256:
  `bfb7a442a9818760185937b6e08cce2d7c47fffc85327df3d9d7027b0af4b765`.

### Native UI execution and metadata (n77e–j)

- The two-frame Vulkan test failed with signal 11 in both allocators. The Vulkan loader
  needs a 75,696-byte stack probe below a live Surface frame. Linux x64 programs using
  shared libraries now reserve an 8 MiB guarded main stack, with demand paging. Actor
  stacks stay small. Tested the lower guard and a real dynamic call (n77f-faults77-1).
- Traced the remaining 96 bytes per two CPU frames (192 with Vulkan) to prefix descriptors
  in the text renderer. Prove local, non-escaping view arguments through nested projections.
  Do not treat imported calls as proofs. The new regression went from 2,048 bytes to zero.
  On n77f, abef8f016a71 and 5b3d2d8a102a both returned 42, including the actual CPU/Vulkan
  pixel comparison, at -O0 and -O3 in default, explicit v2 and arena builds. Go arena: 42.
  No live or reserved heap bytes in the measured builds. Device peak RSS at -O3 was
  372,688 KiB vs 384,424 for Go. Eight more dashboard, editor, engine and Tetragram runs
  released all storage.
- The UI consumer script had linked an entry file outside its own package graph.
  Copy that unchanged source into the consumer. Preserve both dependency links and grants.
  Check that an external symlink cannot inherit the consumer's permissions. Go and native
  passed the package tests, including 100,000 scene items, 766 Unicode cases, 100,000
  messages, four TDLib symbols, headless goldens, X11 and Wayland input. No RSS or high-water
  growth across 10,000 hosted frames or the Wayland stress run. Nested Wayland, Intel Vulkan,
  peak KiB native/Go: Studio 27,056/31,684, Levels 11,340/12,512, glyphs 10,312/10,772.
- suite77: Go and n77f both passed the same 229 named tests (288 including subtests),
  including Unicode 17 bidi, line break, tagged facts and five Wasm UI lowering cases.
  The private verification overlay redirects compiler calls to the empty-PATH candidate.
  Both sides needed updated example paths and the removed smoke validator from Git blob
  f2237752b04f622b2357528eabdc4dd8f48bc0de. No production dependency on this verifier.
  The current native runtime smoke also passed on both (nine widgets, two events, nine cases).
- Fixed UI state updates, compound expressions, canonical literals, cast and struct summaries
  and 64-bit counters. uim77-n77j-e: 101 probes each for linux-x64 and wasm32-web.
  All four sidecars matched byte for byte in 87 mutual successes. Both rejected 11.
  Three additional native successes use forward declarations or aliases. Their ordered or
  expanded controls matched without changing state order. Reran lowering, runtime smoke,
  UI, optimization and measurement. Preflight 111, gate-n77j (CROSS and Wine) and
  replay-n77j-all passed. 6,135 per lane, 730 reviewed, zero unexplained or stale.
  Stages 2/3 and the native rebuild:
  `de09ef08df7c12870e02de5a148f614f3e01541d92f50b34684e04f4250db649`.

### Sustained performance and additional seed checks (n78e)

- perf-n77j-long reproduced the sort and SipHash gaps. Keep the descriptor in RSI during
  scans, compare a signed element directly and use the short back edge. Reuse a successful
  read only with an unchanged slice and index on every incoming edge. An intervening update
  can qualify only if it jumps back through that check. Test skipped checks, joins, changing
  indices, traps and the proof's guard ID. 42 matrix cases: both retained 58 checks and
  removed 64. Use a wrapping LEA for indexed offsets. Pair register-only iterations of a
  signed exclusive loop, preserving odd, negative, empty and near-overflow ranges.
- perf-n78e-long: nine matching results. Three rotated sustained samples per workload,
  pinned to CPU 2. Median wall seconds, native/Go: matrix 2.29/2.39, JSON 2.35/2.42,
  table 2.40/2.63, sort 2.21/2.19, SipHash 2.45/2.41, echo 6.05/6.20, island HTTP
  4.67/6.04, tasks 2.38/4.94 and ECS 2.07/2.10. Peak RSS was lower in every case.
  pmu78-systems: seven rotated samples of Go and three native generations, with CPU
  counters for the harness and each measured program. Sort (490 rounds) took median
  0.814/0.825 s and 100.26% of reference cycles, down from 102.74%; 24% fewer instructions.
  SipHash (684,000 rounds) took 0.830/0.835 s and 98.04% of reference cycles. The small
  remaining wall-time differences changed sign. No consistent throughput loss observed.
- Preflight 112, gate-n78e (CROSS and Wine), n78e-scalar2, n78e-bounds, n78e-profile and
  replay-n78e-all passed. 6,135 per lane, 730 reviewed, no stale or unexplained differences.
  Native rebuild and stages 2/3:
  `492b2d3ade96fe93ad6db7b18ee91d5e36a2dfa8644fcb2c1ed4b6d96b1eff44`.
- A second run using the native seed for the reference side of the gate detected a real
  gap. Service commits and public service interfaces still failed in the T4I writer.
  Reopen 53 and 63 (svc79-n78e-a). Two additional tests depend on Go-specific assumptions:
  the seed rejects disjoint same-name locals and emits a much larger executable. Preserve
  those reference tests and verify native expectations separately.

### Signed service revisions and API comparison (n79a–d)

- n79d-service_history-wire and nativeseed-n79d-f passed. Use one local development
  identity under the locked private cache for successive revisions, or an explicit seed.
  Compared all four shop services: same contracts, pins, interfaces and unsigned TSIR
  payloads. Both readers verified signatures, read the other writer's history and ran
  its artifacts. Checked scope narrowing, rejected escalation, API extension, changed
  layouts and two-parent merges. A scoped history grant never becomes executable authority.
  A different field width is part of the signed schema. Even with an updated pin it is
  still invalid on the Int-only transport. n79c-{history,scopes,commit,object_link,project}
  and preflight113 passed.
- n79c-interfaces and nativeseed-n79c-e passed. Verify content and API hashes in
  interface --check without touching the checked file, or creating its parents.
  A focused follow-up on the reference interface tests found more work under 53.
  Of 106 standalone library inputs (ifaces79-n79c), 90 generated Go interfaces:
  19 byte matches, 15 differing outputs, 56 rejections. Two additional native
  acceptances involve inout slice owners. Check release, resource, region, callable
  and generic contracts before counting this row.
- Keep the seed's disjoint-local assertion specific to its implementation. Use an
  actor executable as the second real product in the paired budget validator. The
  smaller native SHA program cannot meet that fixture's 4:1 package size ratio.
  Both suites passed with both seeds (n79b-{patterns,measurement}, nativeseed-n79b-c).

- n83e: all 106 standalone library inputs now agree with Go (ifaces79-n83e).
  The 90 accepted modules produce byte-identical v6 interfaces. Both compilers
  reject the other 16. Check the contract hash independently of the file hash,
  the logical call ABI, canonical release shapes and the typed projections.
  reader82-n83e: 89/90 imported successfully on both compilers. The remaining
  owned slice throw needs a matching release root in the consumer; both reject
  its absence and a different element type, and accept a matching local (throw83-go,
  throw83-n83d). The 54 associated caller programs agree: 18 pass, 36 fail.
  The negative cases include a second join through a typed error and using the
  swapped field after its backing island was dropped. n83e-{interfaces,object_link}
  passed. n83d initially lost the local island_pages case (6082). Require the
  explicit borrow at a public boundary while preserving the local resource
  journal. n83e-island-pages and preflight115 passed.

- n83e: replay-n83e-all passed check and build on all 6,135 inputs. Of 730 raw
  differences, all match the reviewed decisions; no stale or unresolved cases.
  gate-n83e passed the full Go-seeded checks with CROSS=1 and WINE=1. The
  independent native build and stages 2 and 3 have SHA-256
  c1aa1f2f9cf18b9b60f03b3ce36fbd7fd07fd21d1de3e8fa66e284e6d22b73eb.
  The distribution seed and installation path still require separate verification.

### Bootstrap and installation

- Preflight116 passed. Both complete bootstrap suites passed with CROSS=1 and WINE=1
  (nativegate-n84b, referencegate-n84b). The default verification uses the checked
  compressed native seed. The explicit verification used --go-seed with GOPROXY=off
  (n84b-reference); its output matched the frozen Go executable exactly.
  The Go seed compiled stage 1 with --memory-runtime-v2, SHA-256
  e8f2876a1631684ed5ec5abca5cddbcbe50d2b5e46311ce9071592ccd6c391d8.
  The bundled native seed produced a different first stage with that flag:
  706f1d9c2eee3a043fcfc849fe1c0de207802d5e959982216626bfb021f1ff77.
  Both produced byte-identical stages 2 and 3 and matched the independent rebuild:
  c1aa1f2f9cf18b9b60f03b3ce36fbd7fd07fd21d1de3e8fa66e284e6d22b73eb.
  Each verified compiler is a static x86-64 ELF with separate RX and RW segments;
  no interpreter, dynamic loader, writable code or Go build sections. The 2,604,379-byte
  compiler ran its own source check, compiled and ran recursion, and executed the 24
  native test modules (48 tests) as part of the full checks. The default installation
  also runs its own small compile, execute and test probes before replacing either file.

- clean-n84f: python3 -B scripts/tests/selfhost_clean.py --expect-hash <stage-2-hash>
  passed 37 invocations in fresh Bubblewrap namespaces (871 data/source files, no
  network, existing launcher, SDK, Go source, module files, runtime or executable).
  After the bundled install the test removed its private copy of the compressed seed.
  A rebuild with TETRA_STAGE0=/src/t and a direct build from /src/t both had the
  stage 2 hash. A local process observer recorded 416 successful execs including
  the Python test host, its ldd helpers and the namespaces. All were readable.
  No Go tool or Go CLI ran. The trace is in logs/clean-n84f.
- Direct CLI calls had an empty PATH, no shell or system tools. Tested doctor from
  outside the checkout, version, features, formats, targets, check, build, run,
  actor state, static rejection, app creation, locks, sync, tests, formatting,
  LSP diagnostics, Studio template builds for Web and Linux, SPIR-V and C shaders.
  The desktop linker correctly refused a missing system library and emitted nothing.
  Supplying the application's shared libraries as read-only link inputs succeeded.
  The first staging list missed the package modules; use both installed indexes.
  The wrappers saw only the listed shell utilities and their required libraries.
  Corrupt compressed and unpacked hashes, a symlink, FIFO, existing output, wrong
  reference type and an injected second rename failure all preserved the originals.
  go-override84 rejected the genuine Go CLI as a native seed before execution.
  recover-n84e rebuilt the same native compiler using only the recovered first stage.

- Reopened 49 and 77. The clean source install is insufficient for a copied
  executable. The existing scripts/ci/standalone-cli.sh passed from a fresh mount
  outside Git for the frozen seed (alone-go, both programs returned 37). The
  unaccompanied n83e compiler failed doctor with "standard library: fail (not found)"
  (alone-n83e). This also affects the two-binary container. Preserve the original
  test and supply the same assets for real builds, without relaxing integrity checks.
  The final binary must repeat 74–76 after this correction.

- n85e passed the original standalone test outside the source tree (alone-n85e).
  Native compiler builds with --bundle-toolchain append a pinned, ordered toolchain
  outside the ELF load segments. The reader checks the index before using paths and
  verifies each requested payload. No host file extraction. The ordinary linker does
  not bundle these assets. The 305-file index SHA-256 is
  93e022651e40635163715c488313d85d15110c200aea5d3732b2f3dd5206535c (assets85c).
  Go seed stage 1 and independent native builds both produced n85e for stages 2 and 3:
  ae0c1234a9c5c9c2755d46bf292af728e7d916fc5778832e14f72ee426a0a005.
  clean-n85e passed 56 Go-free calls including 19 without a checkout. The copied
  compiler ran actors and tests and linked Studio for Linux and Web. Corrupt asset
  bytes and a corrupt directory both failed. All 517 execs were observable.
- Reopen 74–76 for the new binary. Reopen 52 after checking scripts/ci/test.sh
  against actual command dispatch: test --target x64 --abi --report=json failed
  with status 2 (suite-test85e). Cover the ABI, atomic and property suites and their
  matrix flags. For 49 compare the production 12-target schema separately from the
  extended 16-target listing; also check the tooling commands in doctor. The legacy
  TOON script cannot reach the validators on either compiler (toongate-go and
  toongate-n85e); its four validator paths are packages rather than executables.
  Use the maintained repository command to run those same checks. Preflight117 passed.

- The reference produced a real LSP report for flow_hello; n85e returned usage
  (lsp86-go, lsp86-n85e). Reopen 54 for --stdio-smoke and explicit stdio formats.
  The maintained TOON script called four Go library packages as programs. With
  tools/cmd/repo as the dispatcher the reference passes these validators; its
  current generated manifest differs from the committed file (toongate-goB).

### Release metadata and editor reports (n86f)

- Default targets now covers the 12 release triples. --experimental retains the
  full 16. All stable fields match, including the ABI and memory tiers, atomic
  layout limits, syscall registers, runtime probes and evidence requirements.
  The native runner resolves Chromium's real executable; Go uses its launcher.
  Linux ILP32 restriction text omits the Go compiler's own list of self-tests.
  Doctor checks the dispatch names and all 16 target definitions and matches
  the release report. The tooling test now compares full structures.
- File LSP analysis runs the existing semantic worker. It uses the declaration
  index for symbols, details and hovers, including on semantic errors. Five
  comparisons with Go passed, including diagnostic positions, plus the framed
  UTF-16 and quick-fix transcript (n86f-tooling, stdio-n86f). Tooling, maintenance
  and command flags passed with both sides native (nativeseed-n86f-t).
- Restored seven validator test invocations through tools/cmd/repo and the actual
  CLI test package. Restored the example report path to match its JSON twin.
  Regenerated the CLI manifest: its only changes are the three existing Surface
  builtins surface_exchange, surface_exchange_text and surface_wait_frame.
  Preflight120, four named harness tests, three example pairs, the 70-case smoke
  and the complete maintained JSON/TOON check passed (toongate-n86f-live).
- Reference matrix86-go-brutal: 135/136, x32 stderr fd runtime smoke expects
  bytes 4c 89 d0 48 89 c7 that it did not find. Release validation additionally
  requires island free and actor-state for both ILP32 targets, four rows absent
  in Go. These are part of 52, including real probes and rejection paths.

- Fuzz-suite audit: both cross86-go-{windows-x64,macos-x64}-tobj produced
  object_math libraries. n86f rejected both at target selection. Reopen 38 for
  those library profiles. Go rejects this format on the two ARM targets, two
  Wasm targets and three freestanding targets (other cross86-go-*-tobj logs).

- n87g: #38 is green again. The x86 family now produces and consumes TOBJ v10 for
  Linux x64/i386/x32, Windows x64 and macOS x64. Validate the target, ABI rows, native
  export flag, call slots, signatures, section extents and system imports. Anonymous
  units use unqualified symbols and the checked digest list; both compilers emitted
  the same API and function hashes. Reject a conflicting alias or altered system import.
  toc87-n87g: both directions and native-to-native linking passed for each target.
  Three i386 executables and three Windows executables under Wine each printed the
  library output and returned 0. x32 and macOS were linked and inspected, not run.
  mix87-n87e-c: 8,193 calls per compiler per Linux/macOS System V and Win64 C adapter
  passed with mixed integer and floating-point arguments. The first C harness had
  optimized away its ABI selection; the corrected harness uses a separate Win64 call.
  n87g-ffi, n87g-ilp32, n87g-command_flags and n87g-tests passed.

### Native test suites and object lifetime (n89f–n91d)

- A cross-stage difference in fixup resolution was caused by replacing a borrowed
  aggregate. Use a stable lookup instead. n89f: Go-built stage 1
  8bc9a196cc723a6bdc80ecccd67ea00efbabc7c40d247a690e9066a64386d817;
  stages 2, 3 and native build
  92f3973c67dde2635646c3cf969d1617a080fa095210c25e3f38d3507ff43746.
  This is intermediate evidence, not the final bootstrap.
- Private TOBJ byte allocations use checked extents and a frame-owned release
  list. Reject publication, pointer returns, and calls that could retain a
  pointer. n90e accepted the indirect global write on all three Linux profiles;
  n91a rejects all nine escapes. toc87-n91a passed both consumers, including
  repeated i386 execution and the loop with multiple live allocations.
- n91d: linux91-n91d passed the release validator and artifact hash checks.
  The native CLI ran 140/140 checks (104 ABI, 21 atomic, 15 fuzz). All 136
  reference names are present plus the four missing checks. Linux x64 and
  i386 ran 8/8 user tests each. x32 returned TETRA3003 as required here.
  Its suite inspects actual x32 ELF, TOBJ, layout, runtime instructions and
  rejections. No x32 execution is claimed. Contention uses shared host memory;
  a bad iteration count failed the suite. The 100000-iteration probe passed.
- Unlike the reference's two-child limit, native handles three joined tasks,
  three group members and three actors. Check the values and reject an absent
  worker. Headless Surface and disconnected node status are implemented; check
  frame and relay behavior and require the corresponding effects. Test stderr
  separately from stdout, including the x32 descriptor and tagged write path.
  Loopback uses a private listener, epoll readiness and bidirectional bytes.
  The release driver previously lost the blocked runner status after an if;
  it now preserves nonzero codes. n91c failed the validator's limitation text;
  n91d passed, as did n91d-tooling, n91d-tests and four release harness tests.
  Wasm ABI suites and enforcing all four rows in CI are still outstanding for 52.

- A direct Wasm boundary probe reopened 46. Go exports a repr(C) pair as
  two parameters and two results on the web; n91d rejected it. The default
  record, String/slice, Bool and enum rejections must remain. Keep existing
  typed scalar exports; use the reference slot representation for records.

- n92a now flattens marked records into typed WebAssembly slots. Round-trip through
  the bounded stack adapter for both input and multi-value return. ws92-n92a:
  84000 comparisons with Go passed. Both rejected the six unmarked or unsafe
  aggregate and scalar signatures (abiprobe89-*-w{pair,holder,bool,str,bytes,msg}).
  Direct scalar floats retain the existing numeric Web API. Record floats, like
  Go, carry their bit patterns in integer lanes. Go WASI publishes only the entry
  and memory; native WASI retains the same extra explicit exports as before.
- n92b-browser passed 2048 nested record, mixed argument and result round trips
  without heap growth, plus all previous checks. n92b-tooling, n92b-wasm_traps,
  n92b-command_flags and n92b-tests-rows passed. Wasm ABI: 5/5 for both Web
  and WASI, matching both reference reports. Check emitted PLIR, function
  types, indices and exports, run when supported, and reject invalid calls.
  Matrix identities are (suite file, name); the desktop hidden Memory check
  occurs in both relevant suites in both compilers. Preflight122 passed.
  Stage 1 a358476f0264b14f5e686d437ab501bdc479232af477f334cd852e22c7cb62c7;
  stage 2 = stage 3 = native build
  ae9e53a1c3a65b2c0764e4501a38773a051dda7d8d7d2b6c023c913b89e69af1.

- 52: linux91-n92b-seed built from the checked-in native seed; stages 2 and 3
  matched n92b above. All 140 brutal checks, 116 checks across nine Linux
  reports, both sets of 8 runner cases and the blocked x32 contract passed.
  linux91-n92b-x86, linux91-n92b-x32 and linuxci93-n92b (the two evidence
  functions from test.sh) passed with explicit native binary. The canonical
  gate now builds a native binary, requires all four ILP32 cases and sends
  no pending exemptions. The cold reference build stays separate.
- CI evidence: 72 top-level Go harness tests (402 including subtests) passed
  across ci93-{inventory,canonical-c,repro,proof-c,audit,capture,nested-d,
  bridge-b,blockers}. Fixed stale package and command paths that prevented
  the native report consumer from running. The pinned ownership audit needs
  a dedicated entrypoint: its Go package is a library; the full dispatcher
  exceeds the 32 MiB limit even when stripped. Keep the limit and pin the
  dedicated static entrypoint. Reran both audit paths in ci93-nested-e.
  Preflight123 passed. These are checks of the reference harness; no Go
  package implements the native suites.

- clean-n92b failed before Stage 1 in the isolated filesystem. The new
  contention code uses memory instructions in explicit inline assembly. The
  current seed called the system assembler through an absolute path even with
  an empty PATH. Reopen 37 and 77. Do not install until a tool-free rebuild
  and all isolation tests pass again.

- n94b: the new assembly encoder handles base-only x86-64 MOV, XCHG and
  locked CMPXCHG. Decode the actual bytes before checking memory, flags and
  register writes. Retain the system assembler for other explicit templates.
  n94b-assembly passed including REX registers, mixed widths, CAS success
  and failure, and undeclared clobbers. stress94b passed 140/140 at 100000
  iterations. No external assembler, linker or compiler ran in clean-n94b.
- New recovery seed: native stage 2 = stage 3 = direct unbundled build,
  debb633b50e9430edfe8e841e29641189573dd9b1dfeaea1a0a03e9afd915af2.
  Gzip -n -9, 929347 bytes,
  925b636283776e3387826480d06ec87a67178b71363eff8f126dbb7aaa17a850.
  Go-built stage 1 2f200c99f074b8cf3959a3c3a7b8688e622c962259be82dc00ad13944c841bb6.
  Both bundled stages and the Tetra-only build:
  29bda0ec8cd8b79a0ca26ae89723a60b553f819b7b827e7b6da699589b585cd0.
  clean-n94b passed 60 Go-free invocations, including a seedless rebuild,
  all three standalone ABI suites, and asset corruption checks. Observed 583
  process images, zero unreadable. ci93-container and docker94a passed.
  For the latter, used the Dockerfile COPY inputs in a local isolated build
  and ran doctor, version, check, build and Hello from Flow with just the
  resulting executables. No cached Debian base image; no image build claimed.

- preflight126 and replay-n94b-all passed, 730 reviewed and zero stale or
  unresolved. referencegate-n94b stopped in the second privacy.py invocation.
  The Go-built provider passed; the native-built provider failed with invalid
  TOBJ native export. Reproduced in consent-n94b-{go,native}. Reopen 21 and 38.
  The native object writer incorrectly treated private runtime aliases as C ABI
  adapters. Preserve the linker's refusal of those adapters in runtime objects.

- n95a: emit __tetra_ aliases at the private slot entry, never at a C adapter.
  Go and native consent issuers returned the four slots under -O0 and -O3. Reject
  the C flag on private aliases, including in ordinary library imports. The old
  compiler accepted a forged Windows alias in n94b-object_link-negative. The new
  compiler passed consent-n95a-{go,native}, n95a-{ffi,object_link}, and the full
  referencegate-n95a with CROSS=1 and WINE=1. Preflight127 and preflight128 passed.
- The recovered Go CLI is byte identical to the frozen reference. It built stage 1
  57593a6a4b9eabf394a7e9a000e573777b2b443d02aa94c0d333127bad68e16c.
  Go-seeded stages 2 and 3, the independent Tetra build and recover-n95a:
  c21d25f14bd554022babc3a308c775070a6d6289afe949aa2e7bf5feac4c43c8.
  Static Linux x86-64, 13027348 bytes, RX and RW loads, RW stack, no interpreter,
  dynamic segment or Go sections. Recursion, compiled tests and self checks passed.
  The matching unbundled compiler also reproduced itself at stages 2 and 3:
  5193ff44a29995d72a783714f950d971ece59a491565230a12950a9d23769991.
  Compressed seed (gzip -n -9, 929569 bytes):
  397188c6fcde29b6a319218bcd9cf1044eb314cbe3a3cfff7985668f9b15ceb8.
- docs: doc95-n95a passed 27 example commands and daily95-n95a ran all eight
  example tests. daily95-go stopped at the existing memrt_allocator lowering error in
  flow_grammar_surface_smoke. The separate format95-{go,n95a}-all checks found seven
  unformatted ai_control files in both. Go also rewrites actor_compact_futures and
  actor_scheduler. Native preserves their grouping, qualifiers and source order unchanged
  (fmt95-raw and fmt95-raw2). Did not reformat any of these sources.
- assets-n95a and alone-n95a passed. docker95a reproduced the CLI in an offline
  sandbox with the Dockerfile input list. pkg95a built from a private Git tree with
  different working files. Both local archives verified, installed launchers matched
  the stage hash and the source archive rebuilt it. Rendered the Linux formula;
  no Homebrew or Docker image build. No release was published.

- replay-n95a-all ran both lanes on 6,135 pinned inputs. In order both accepted,
  Go alone accepted, Tetra alone accepted, neither accepted: check 3048/30/414/2643,
  build -O3 3168/7/279/2681. Raw differences 730, reviewed 730, stale 0, unresolved 0.
  These are reviewed behavioral decisions, not identical raw acceptance maps.
- clean-n95a verified the new seed and both launchers, rebuilt from the installed CLI
  after removing the private seed, and matched a direct native --bundle-toolchain build.
  All produced c21d25f14bd554022babc3a308c775070a6d6289afe949aa2e7bf5feac4c43c8.
  60 Go-free invocations passed; 23 ran with no source checkout. Inspected all exec
  paths for clean-n95a (583), docker95a (211), pkg95a (210) and doc95-n95a (34).
  No unreadable images or Go tools. The only Node call in doc95-n95a runs web.mjs.

- nativegate-n95a passed all selfhost.sh checks with CROSS=1 and WINE=1, as did
  referencegate-n95a. The native seed produced stage 1
  b81d988da47bdb437f5a423d6309e67e247d99a7eeffc4e981728ad87a641ff1.
  Both next stages matched the Go-seeded and standalone candidates. Each run exercised
  48 tests across 24 modules, authenticated brokers, services, 13 validated SPIR-V kernels,
  CPU rasterization, Wasm, QEMU and Wine. i386 executed; x32 and macOS inspection only.
- Updated the checkout, compiler, script and user guides and verified the documented
  native rebuild and explicit reference recovery. rel95-n95a passed all 15 selected
  workflow checks with the candidate mounted as both launchers. req95b confirmed a
  broken launcher stops version lookup, and an absent launcher builds privately
  from source. The first test mount failed before execution (req95a). No Go CLI
  substitution. Optional Go reference tests and release report validators remain
  separate, including target-host probes. No Windows or macOS host execution claimed.

- n95a reruns: preflight129, stdlib68-n95a-{core,other,server} (93 tests, 204 subtests,
  no skips). perf-n95a-quick reproduced all nine benchmark results, both error matrices and
  all eight binary hashes from perf-n78e-long. The sustained measurements still apply.
- Studio, Levels and the glyph example passed the Wayland interaction, pixel and idle checks
  on the Intel Vulkan driver. Raw wait4 peaks in n95a-{studio,levels,glyphs}-intel:
  27128, 11660 and 10192 KiB. Independent Capsule builds: 25436 and 10560 KiB for Studio
  and Levels. Limit 40960 KiB. n95a-package77-* passed engine, UI, 766 grapheme cases,
  100000 messages, TDLib, X11/Mesa, Wayland input and Vulkan golden checks. Hosted and
  stress probes measured 0 KiB growth in RSS and VmHWM. Passed n95a-native-ui-runtime-smoke1
  and n95a-validate-native-ui-runtime1.
- linux91-n95a-source built a private compiler from source. The Linux target suites,
  runner, reports and artifact hash checks passed. contract-n95a caught a missing shell
  header and an unrecognized trap. Added the strict header and a named cleanup function.
  contract-n95a-portable passed 16 top-level tests; req95c repeated the private rebuild,
  version failure and evidence checks successfully.

- Rechecked the actual output of the frozen build command (no target flag). Six legacy
  entry manifests from original.sha256 are now also pinned by their path-to-SHA-256 map.
  The original checklist called all outputs Linux. replay-n95a-elf caught three exceptions:
  dogfood_wasi, dogfood_web_ui and tetra_control_center. Go treats their module-less entry
  files as loose files and produces Linux ELF (project_commands.go:71 and test_command.go:309).
  For directories it honors their WASI or Web target. Native applies the project target
  and permissions in both forms, as required by cli_contracts.md:451, eco_publishing_v1.md:39
  and the capsule-scope decision. Use --target linux-x64 to select Linux explicitly.
  n95a-project-formats and n95a-project-formats-native ran all three projects on Linux and
  Wasm, with equal output and identical directory/file modules from the native compiler.
  No verdict, command or input changed. products95b and products95c rejected 12 malformed
  products, including a bad entry inside the ELF header missed by the initial products95
  test. wasm95rejection rejected all six wrong-target combinations.

- preflight130 through preflight132, replay-n95a-products, linux91-n95a-portable,
  toongate-n95a: passed. All 3,447 accepted outputs passed format checks: 3,444 x64
  ELF executables (including load bounds, entry point and code/stack permissions), two
  Web modules and one WASI module (Node validation and import/export checks only).
  All 12,270 verdicts accounted for; 730 reviewed differences and no stale decisions.
- n95a-modules-combined, daily95-combined, allmods-n95a and verify-modules-n95a passed
  all 48 test names across 24 modules, in separate and combined directory invocations.
  compilerfmt-n95a reformatted 102 of 507 compiler sources in a private copy; a second
  pass was clean and the binary was identical. No bulk rewrite in this checkout. The Go
  formatter listed 237 files and failed on actor_certs.t4:129. Both also listed seven
  pre-existing ai_control files. These style differences are separate from compilation.
- clean-n95a-eco passed 66 invocations (26 outside the checkout), including a real
  pack, unpack and run. No Go or unreadable images among 597 execs. docker95b, pkg95b
  and ci93-container-native95 passed with the narrower build context: no .tetra_cache
  or Go source, no Go in 211 and 210 execs. These ran the build steps locally without
  a container daemon; no publishing. orig95-b confirmed the reference sources are intact.
- help95-n95a-c compared both help spellings for all 29 public commands plus the root.
  All returned success, but 13 commands used a different output stream. The add/remove/
  update usage text was also wrong. Reopened help and usage; repeat candidate checks after
  the fix. The private Go --todex-adaptive-worker is a forked native worker in
  driver/materialized_run.t4; it has no public command.

- usage96-n95a checked 142 combinations: unknown commands, bad flags, no arguments
  and 81 nested help paths. Of 79 output stream or status differences, most were missing
  nested help. Go treated workspace init --help as permission to make a directory named
  --help; native must not create files in response to help. In an empty directory Go
  smoke failed 23 cases with its assets absent, while native used the embedded assets.
  Also found incorrect usage statuses for fmt, net and eco, empty doc generation, and
  argument validation after project lookup for add and remove.
- verify-docs95-compare2 used the same optional Go documentation validator on 16 modified
  guides with and without their edits. Both returned 1 with the same 17 pre-existing
  diagnostics (SHA-256 aec742fc00cb86457fb369a55749bcfec3e6458c9d3ffab810115de089ceff14).
  These concern other specification and standard library content, outside the checklist.

- preflight133 and n96b: help95-n96b matched all 60 root and command help cases.
  n96b-usage-b checked 29 commands, both help spellings, option listings, unknown commands,
  bad arguments, 81 nested help paths and no writes. Matched subcommand streams and statuses.
  workspace init --help reports usage without creating the directory made by Go. The initial
  n96b-usage harness missed the option after | in --check|--write; fixed the tokenizer.
  usage96-n96b now differs only on smoke in an empty directory (bundled assets).
- n96b-{command_flags,format,docs-empty,workspace,scaffold,project,eco,registry,hub} passed.
  The old test expected status 1 for fmt stdout with multiple files. Go's fmt/command.go:50
  and fmt_test.go:182 require 2. Tested both binaries for exact code, severity and message
  plus missing paths, conflicting options and empty directories. Kept nonzero source failures.
- Reopened mesh and history: n96b-mesh_workspace ran the Go example with net up and no
  gateway argument (28, -1, -2). Native required -I and a gateway. Earlier mesh tests
  gave both explicitly. Also found the Go transport accepts SSH and HTTPS for signed packs
  (cli/internal/econet/sync.go:143), whereas runtime/history.t4 handled only local paths.
  Resolve within the existing contracts, using private fixtures only.

- n96d1: Go check, native bundled build, mesh_workspace-b, mesh and cluster96 passed.
  Both binaries selected gateway from the workspace, with no -I or entry argument, members
  in a different order and cluster members in renamed subdirectories. From another member,
  both returned 28, -1, -2, JSON health/PID/restarts/RSS/peak/latency, three successful
  timestamped calls and 28 after deployment. Both rejected wrong pins, a missing service,
  multiple ingresses and a missing directory. Native also passed supervisor recovery,
  verified upgrade, rejected schema and permission changes, and real cluster reconnection,
  identity and epoch checks. n96c/c1/d caught a width, duplicate local and unsupported Go
  seed global; the first status probe also caught missing latency. All retested on n96d1.

- n96e1: Go check and native pack passed, as did history, service_history, registry, hub
  and remote-c. Compared canonical signed push and mirror bytes and pull in both directions
  over a private HTTPS listener and the real OpenSSH client and server in direct subsystem
  mode. No SSH account, external host or credentials used. Both operations rejected redirects
  and missing endpoints. Native rejected untrusted certificates, bad pins, damaged or oversized
  responses, credentials in URLs and invalid SSH fields. Checked unchanged refs and staging
  cleanup. remote-b passed but printed the client's expected TLS disconnect on the server;
  remote-c handles that pre-request event only during the untrusted-certificate test.
- n96e Go check rejected a multiline condition whose final line was indented past its body.
  Reproduced independently in n96e1-literals: native checked a body aligned with the colon
  line. Reopened the Flow and control-flow rows for this parsing difference.

- n96f first applied the statement rule to function declarations too. That failed the
  native runtime's existing wrapped publish signature. n96g keeps declaration margins the
  same as cataloging. Both n96g-literals and n96g-format passed, including rejection of a
  misaligned body and execution of a continued condition with a partial dedent. But
  fmt-cont-n96g moved the dedented assignment back inside the condition. fmt-cont-go kept it
  in the outer block. Reopened formatter round trips for that example.

- Preflights 134 and 135 passed. n96h corrected the partial dedent and the 12,270-case
  check/build replay retained 730 reviewed differences, zero stale or unexplained. Its
  formatter still needed two passes on 20 narrow-indentation examples. n96i now tracks
  the minimum body indentation for a statement and keeps comments out of the scope stack.
  margin-n96i: all 96 conditions ran the same before and after native formatting with both
  compilers; one pass was stable. n96i-literals, n96i-format, fmt-replay-n96i (2,667 inputs,
  531 rewrites), Go check and compilerfmt-n96i (509 files, identical binary) passed.
- n96h-seed-mesh_workspace and n96h-remote-seed passed with the unbundled Tetra seed.
  Released seven redundant private .tetra_cache copies from the older container and package
  checks after verifying all file hashes in verify-copies96-b. Recovery: under the evidence
  root, tmp/{pkg94b,pkg95a}/packages demo/tetra-v1.0.0-source.tar.gz holds the two sets
  (1,881 and 1,884 files respectively). The checkout's cache was not removed.

- seed-n97a: Go check had passed, but release lowering refused an aggregate transfer in
  driver.local_store.publish. Select immutable command flag sets instead of overwriting
  local strings. Kept the same parser and usage paths. n97b-{usage,registry,hub,eco,surface},
  preflight136, orig95-n97b and go-check-n97b passed. Go reference/n84b still matches the
  original Go CLI. replay-n97b-products: 6,135 inputs in each mode, including product checks.
  Check: both accept 3,048; Go only 30; native only 414; neither 2,643.
  Build: both accept 3,168; Go only 7; native only 279; neither 2,681.
  All 730 raw differences match the decisions below. None stale or unexplained.
- n97b: seed, pack-stage2, pack-stage3 and independent bundled build passed.
  Unbundled native seed for the checkout: n97core stage 2 = stage 3 = direct build
  7430cae2aba9b3e309f58809c65f825126f0211cde5862793932eccf7b24fa3d.
  Deterministic gzip -n -9: 936,851 bytes,
  f7ab7541bc48c4c2de128670601d37e809742429c834f5e9b16c5d206e3d9467.
  The previous seed remains available at stage/n95core-linux-x64.gz under the evidence root.

- referencegate-n97b stopped in service_history at accepted: missing return. Reproduced in
  n97b-service_history and n97b-service_history-continued. The new block test counted spaces
  before a colon in a verified definition tree, where the atom bytes can be unrelated to
  their logical row and column. The TSIR writer separately required uniform body columns
  instead of tracking Flow boundaries. Reopened the affected rows and kept both regressions.
  A separate loose-file probe passed both ways as signed Todex. Neither CLI runs bare TSIR;
  Go also rejects --emit=tsir. Native raw TSIR remains an additional output.

- n97c uses token row and column positions, including on reconstruction. The TSIR writer
  follows the same nested boundaries and rejects a second statement on the same line.
  n97c-service_history exercised both original service graphs and the continued condition:
  matching interface and signed payload content, execution in both directions, and the
  original permission and merge rejections all passed. n97c-todex_run, n97c-literals,
  n97c-format, all 96 margin-n97c programs, Go check and preflight137 passed.
- replay-n97c-products: 12,270 verdicts. Same four counts in each mode as n97b,
  730 reviewed, no stale or unexplained differences. n97corec (2,766,468 bytes) matches
  stages 2 and 3 of the unbundled rebuild. Raw and compressed seed hashes:
  d17f68695f72613b940b9185b79fee0b4ddc2807b06aef759c44d48f1e936975
  7ac2c7e7d413585fcc0a3a32e266f563572eb8c5800c1a99ed3d40d798f83953.
  The gzip file is 936,932 bytes. This replaces the intermediate n97core candidate above.

- referencegate-n97c passed with both CROSS and WINE, including service_history, all
  executable probes and static ELF checks. Go built stage 1 (135,635,264 bytes):
  887d3e0c87e247e5fc4af9fb77e83d07208ec016dd5c6323885ee90bb8f0162e.
  Stages 2 and 3 both matched the independent native build (13,047,828 bytes):
  34f09a1313279b8c1b507dcf94f419db3ba63ace3aa94fa511309301394b3cc6.
  The driver checked separate RX/RW segments, no interpreter, dynamic loader, writable
  code or Go sections. The expected three refused node registrations matched the fault
  cases. Mesa reported no hardware DRI2 screen. Check the actual renderer separately.
- fmt-replay-n97c and compilerfmt-n97c passed (2,667 literal programs and the compiler
  round trip). stdio-n97c and allmods-n97c passed; verify-modules-n97c matched 48/48
  declarations in 24 modules. reclaim-n97c reran the 17 reviewed build-pointer and
  build-mail programs plus three associated drivers in a private network namespace.
  All 40 runs at -O0 and -O3 matched expected status and zero live heap bytes.

- nativegate-n97c first stopped at a usage comparison: the stage-zero compiler prints
  --addr where Go prints -addr. The assertion now extracts the full flag name for either
  spelling. Both n97c-seed-usage and n97c-usage-ref passed all 29 commands and 81 paths,
  including exit codes. nativegate-n97c-usage passed in full with CROSS and WINE enabled,
  including HTTPS, OpenSSH SFTP and signed graph execution. The native seed built stage 1:
  415bf50607442be5afdf20480f2f589ed6589e1b7103339aa70a2545c859f67a.
  Both subsequent stages matched the Go-seeded result above. recover-n97c used the
  Go-built stage 1 as a replacement seed and also produced the identical compiler.
- clean-n97c: 66 invocations in isolation, including a rebuild after removing the private
  seed, a direct bundled build, and 26 calls without any source checkout. All matched
  expected results. A process trace identified all 597 images; none used Go.

- alone-n97c: loose and Capsule math programs both returned 37 in a separate root.
  doc95-n97c ran 27 examples from the developer guide, including standalone artifacts,
  debug info, tests, docs and a timed benchmark. docker97c used the Dockerfile's input
  files in a clean namespace without a Docker daemon. pkg97c built local archives from a
  private input tree, checked sums, installed over file://, rebuilt from the source
  archive and rendered the formula. No commit or upload. Both aliases and rebuilds
  matched n97c; the three traces identified 34, 211 and 210 images with no Go tools.
- contract-n97c and rel95-n97c passed 16 and 15 top-level reference script tests
  respectively, with no skips. toongate-n97c passed with the candidate. These checks
  use Go as an external reference harness, separate from normal native operation.

- preflight139, linux91-n97c-source and linuxci93-n97c passed. Stages 2 and 3 matched
  n97c. All 140 brutal checks and 116 Linux report cases passed. Linux x86 and x64 ran
  8/8 runner tests each; x32 had the required unsupported runner result. Separate ABI
  results: x64 14, x86 39, x32 39, macOS and Windows x64 6 each, WASI and Web 5 each.
- n97c-package77-* passed all seven package checks. These included 17 engine tests,
  766 grapheme cases, TDLib C calls, 100000 messages, X11 input with software Vulkan,
  Wayland input and golden pixels. Hosted and stress probes each measured 0 KiB of RSS
  growth. n97c-native-ui-runtime-smoke1 passed validation with nine cases.
  Nested Wayland with Intel Vulkan, wait4 peaks (KiB): Studio 27804 vs 31684 Go;
  Levels 11544 vs 12512 Go; glyphs 10736. Separate Capsule builds: Studio 26856,
  Levels 11404. All under 40960. See n97c-*-intel. chrome74-n97c-a reproduced the
  Go canvas frames, input events and 768 KiB Studio peak. uim77-n97c-a: 101 probes
  per target, same three declaration extensions and zero mismatched metadata artifacts.
- stdlib68-n97c-{core,other,server}: 93 tests plus 204 subtests, no skips. All nine
  benchmark results and eight binary hashes in perf-n97c-quick matched perf-n78e-long,
  including both malformed input suites. soak-n97c checked the changed actor product:
  10240 actors, four workers, 301 samples over 300 s after warm-up, 43524 KiB peak,
  43520 KiB final RSS, evidence stop and resume, exit 0. The program hash was
  a8bed3ba4638b47ad950cab06e96ebeb7c7f1c8cf5a4c3d8dfb2ab454338a94e.
- front-n97c-all: 2673 JSON errors, no verdict changes. The review found a diagnostic
  contract gap. A backing check hid the lifetime error for seven stores of borrowed
  data. The scalar snapshot path classified two escaping mutable captures as ownership.
  Unqualified slice returns used the lifetime code instead of the ownership code.
  Reopen 07 and the final candidate checks. No change to the frozen corpus or verdicts.

- n98a: n97c-format-borrow failed on the location of the first borrow store. The
  new format tests pass on n98a, as do lifetimes, imports, Go check and preflight140.
  front-n98a-all retained all 2673 rejections. Eighteen more codes match, none lost.
  The two other code changes are for an unqualified alias and an ambiguous region:
  native diagnoses a borrowed value returned in an owning slot before region inference.
- A match-expression control for the pointer diagnostic led to a safety check with
  two valid arm types. front-{go,n98a}-arms98: Go refused 23/23. Native accepted three
  when the first arm returned a borrow and the last moved an owned slice or String.
  The reverse order already failed. Do not execute those inputs. Reopen 16 and 17;
  extend the existing negative tests, without changing the frozen reference maps.

### Final candidate n98b (2026-12-16)

Evidence below is relative to `.cache/tetra-cutover-ZRuZKEoX/logs/`.

- Each result arm now saves the preceding view inputs and joins them after both ownership
  transfers. Moving a slice or String cannot erase an earlier borrow. See n98b-lifetimes
  (both arm orders, check and optimized build), n98b-format and front-n98b-arms98.
  Both compilers rejected 23/23. All 21 type-compatible cases matched Go's code and
  position, including TETRA2101 for slices and TETRA2102 for String. For the two mixed
  pointer/integer controls, native points at the incompatible arm. Go reports the escape
  first for ptr-zero-first and the match type error for ptr-zero-last. See diag-n98b.
- front-n98b-all: 2,673 JSON errors, byte-identical to n98a. No crashes or lost locations.
  Of 2,643 shared rejections, 1,020 positions matched, 545 differed by column, 399 by line
  and 12 by file. Go omitted 667 locations. All 13 privacy and 18 budget codes matched.
  replay-n98b: 6,135 checks and 6,135 builds. Both/Go only/native only/neither:
  3048/30/414/2643 and 3168/7/279/2681. All 730 differences reviewed, zero stale or
  unresolved. The inventory, verdict maps and compatibility decisions are unchanged.
- seed-n98b, pack-n98b-stage2, pack-n98b-stage3 and stages-n98b: the frozen Go CLI built
  stage 1, SHA-256 `1689308dbfda69e0a4d4f902a12e19919cb5839dd225f653a84b89ca289e775d`.
  All three stages were static x86-64 ELF images with separate RX/RW segments, no
  interpreter, dynamic segment or Go sections. Stages 2 and 3 matched the candidate
  byte for byte (13,047,828 bytes). SHA-256 for both stages in both bootstrap paths:
  `76320a45660eb1c13ad7822ac6ccd7113fd5a9dfbd54019e089235da333defe7`.
- nativegate-n98b: the full selfhost.sh suite passed with TETRA_SELFHOST_CROSS=1 and
  TETRA_SELFHOST_WINE=1, including executable probes, QEMU and Wine. The bundled n97c
  seed built stage 1, SHA-256
  `f025d0f409b21c1901b436301e6d12f01601f7066a6cd7c063dc5ae0508586ee`.
- clean-n98b: 66 Go-free invocations, including 26 without the checkout. The isolated
  bootstrap, rebuild without the private seed and direct bundled build matched n98b.
  All 597 executable images were identified; none used Go. alone-n98b: loose and Capsule
  programs returned 37. doc95-n98b: 27 developer guide commands passed. contract-n98b:
  all six bootstrap, shell and formatting contract tests passed.
- preflight-n98b passed. graph-n98b: Graphify reported zero stale paths and zero index
  errors. CodeGraph was fresh with no pending changes.
- install-n98b: `bash scripts/dev/bootstrap.sh` installed both launchers from the native
  seed. All 81 executable images were identified; none used Go. launchers-n98b: both
  files matched stage 3 byte for byte and checked the compiler with an empty PATH.
  `./t doctor` and the math test passed. `./tetra run` passed optimized scalar arithmetic
  and printed the expected greeting for hello.tetra.

## Behavior decisions

These differences from the retained Go compiler are intended. Revision `4d75ddee1` is the last one
with a table of the affected reference assertions (testdata/selfhost/reference/differences.entries).
Every accepted program must still build, run and agree at -O0 and -O3.

- constructor-order: record fields initialize in source order, not in declaration order.
- bool-elements: an element of a Bool collection occupies one byte.
- trap statuses: a runtime trap exits 70 without output. A WebAssembly trap exits 1. A program
  whose heap refuses a release says so with a line `tetra: fatal memory MEMRT2006` and exits 70,
  on every target. A web module throws an error with that text if it has a host.
- typed mail: mail of another type ends only its receiver, after its cleanups, and prints a line
  with the expected type. The reference ended the program without a word.
- capsule-scope: a Capsule grants each effect explicitly. A broad grant implies no other.
- stricter refusal: the native check may refuse an ownership or lifetime form that the
  reference accepts. It never accepts a form with an unproven owner.
- diagnostics: a message names the same defect in native words. A text diagnostic starts
  with the source file, line and column. Structured output carries a stable code.
- formatting: the native formatter keeps match guards and range spelling of the source.
- editor protocol: the server implements the editor-tooling baseline of cli_contracts.md
  and the workspace requirements of tooling_and_targets_v1.md. A document in a project is
  checked with the grants and dependencies of its Capsule, as in a build.
  Lookups and rename need a document that checks. Formatting an already formatted document
  returns no edits. Requests before initialize fail, and exit without shutdown returns 1.
- link objects: a linked TOBJ must match the target and the declared signature of its symbols.
- structured programs: portable bundles with 64-bit values or buffers use family 64. Rebuild
  older flat bundles of this kind; the Go loader refuses the new format bit.
- legacy actor ports: the native actor runtime uses one port route and no host scheduler.
- x32 hosts: the target needs kernel support for the ABI. The compiler has no loader for it.
- WASI programs run in the verified Chromium host. Node is not needed.
- web output: a finished build removes stale companion files of the previous generation.
- packaged Surface text programs are static executables. A window host is a dynamic
  executable and needs the desktop libraries of the machine.
- package trust: eco commands accept only signers of the local trust store.
- profiles: a PGO profile applies only to the opt level that recorded it.
- optimized bundles can list blocks in another order. Both orders describe the same graph.
- conformances: a module may state the conformance of an imported type to an imported
  protocol. Methods beside the type satisfy it.
- matched payloads: a plain record payload of a mutable subject is copied into its binding.
  Any other payload stays a view, and a change of the subject ends that view.
- owned payloads: an enum or optional releases its owned payload. Take the payload with a
  match or keep the sum as a whole; a second owner of the same storage is refused.
- text ownership: a String field, consume argument or collection element needs a String that
  belongs to nobody else. A literal qualifies. A parameter, alias, borrowed field or the
  result of a function that can return its argument needs an explicit copy.
- collection fields: a replaced collection releases the previous one with its elements. The
  new value must be an owned allocation.
  Copying a collection of Strings, collections or callables as a whole is refused.
- ignored results: a call used as a statement releases the storage of its result.
- empty slots: reading an unset collection slot or receiving from an empty actor traps when
  the compiler cannot prove the state.
- field privacy: a record field without pub is visible in its own module only.
- module paths: a file that imports others declares its module. An imported module must match
  its path; the entry file name is independent (native-entry-resolution). Commands also work
  from a directory inside that tree.
- foreign symbols: a C declaration cannot name a symbol that starts with __tetra_.
- async entry: an async main is accepted by check and build, as in the reference build.
- web launch page: a web build writes index.html beside the module and its loader.

- own shares: the native check accepts these programs, which the reference refuses. Each name,
  place and variable has its own share of the value, and the check proves it:
  - A name stays valid after its value went into a field, a list or a variable.
  - A global of each module owns its value. A local name lends it, also behind a callback.
  - The result of a call and a borrowed String result stay valid without the argument or the key.
  - A list may be resized while another name holds it. It needs no named owner.
  - A variable whose payload is in use takes a new value. The stale payload behind it is refused.
  - Both texts of an addition stay until the copy, so `a + a` and an `inout` text are fine.
  - The list of a place is found after the value and its index, so the index may run code.
  - A list leaves the field of a local record like a named list. The field is empty then.
- host text: a host operation of a Surface program lends its text for the call and never keeps it
  (runtime/surface.t4), so a borrowed text is accepted there.
- exports: an export cannot declare privacy; every secret sink is refused. A C `_Bool` argument has
  the value 0 or 1, so an export may take and return Bool.
- inout arguments: the argument needs a mutable binding. The escape itself is also refused.

### Reference assertions without a native counterpart

Some assertions of the reference have no replay. These are the reviewed reasons:

- The native check proves a program that the reference refuses, or it refuses the same source for an
  earlier reason or in its own words. Parsing and checking are one step on a whole program.
- The assertion read a private part of the Go compiler: analysis packages, assembler, linker,
  machine code, runtime image, provider objects, trust records, build ledgers, module caches or
  report fields. Programs in `native_examples`, `native_obligations`, `native_projects` and
  `native_lifetimes` check the behavior behind them.
- The assertion belonged to the Go tools, their gate, their fuzzers or their test processes.
- The input is now in another repository (`tetra-pg`), or needs macOS or a kernel with x32 support.

## Compatibility decisions

Each row starts with Go check, Go build, native check, native build. Zero means success.
The remaining numbers are zero-based ordinals in the sorted, fingerprinted corpus above.
After the bar is a required native diagnostic fragment for each additional rejection.
The decisions apply only to these exact inputs and outcomes. Check-only restrictions in Go
can be tested against its build path with and without `--memory-runtime-v2`. See the source
and test references below. A decision never exempts a program from compilation.

### Decision retired-owner

Keep the move check even when Go check omits it. The Go build refuses every one of these.
The reinit_after_move cases read a moved source or rebind without a fresh owner on all paths.
The slice lifecycle tests read a transferred initial or replacement buffer. A callback reads
released data in closure_erased. In owned_string_aggregate the second field, original local
or stale borrow reads moved storage. The raw pointer outlives its allocation in invalid_raw_use.
The send and optional tests reuse a transferred message or a payload after moving it. See
reinit_after_move_test.go, owned_slice_release_test.go, send_typed_owned_test.go and the
selfhost managed, island_guard and actor_capacity tests.

```cases
0111 464 1639 2026 2234 2310 2691 2752 6067 | use after move
0111 5858 | use after the storage of 'box' ended
0111 614 3615 4386 | cannot use consumed value
```

### Decision nonexclusive-storage

Go build also refuses these programs. The async call in async_borrow_lease_test.go loans
and consumes the same source. plan_test.go stores a non-consuming parameter in a global.
aggregate_release_lifecycle_test.go returns one allocation twice. inout_slice_owner_test.go
attempts to replace an owner with views into two unrelated islands. The managed tests exercise
the distinct-owner alternatives. A working owner rotation cannot make either view an owner.

```cases
0111 1291 | overlapping mutable borrow
0111 1342 | replacement requires an independent owner
0111 1751 | aggregate result contains aliased fields
0111 4348 | collection replacement requires an owned allocation
```

### Decision unsafe-address

In plan_test.go:799 raw_exposed_copy takes copied.ptr outside unsafe, even though main
only calls local_copy. The unused body still has to pass. In tetra_bug_regression_test.go:1239
the indirect island handle comes from a field, outside the protected direct binding. Keep the
unsafe boundary in docs/spec/flow/flow_syntax_v1.md and frontend/expression.t4. Go also
refuses the latter during build. The FFI tests exercise typed addresses inside unsafe.

```cases
0011 1038 | pointer requires unsafe
0111 4623 | indirect island allocation requires unsafe
```

### Decision static-island

These constant requests exceed their scopes: 1,073,741,824 u16s in 64 bytes, 20 bytes in 16,
and 17 bytes in 16. Go build rejects the first. Keep early rejection in the native static
arena lane as required by selfhost.sh. Explicit v2 uses live exhaustion instead: probe-go-over
and probe-n36a-over match exit 70 and island_resource_exhausted at -O0 and -O3 on both programs
that reach the allocation. island_guard.mjs checks the diagnostic in debug mode as well.

```cases
0111 2867 | island capacity exceeded
0011 5152 6037 | island capacity exceeded
```

### Decision capsule-scope

Do not inherit an ambient permission from Go standalone mode. The no_grant project lacks io
in both directory and file form. The Surface package declares io and link but no surface grant.
Waiting for events is an operation, unlike reading an ABI version. See frontend/manifest.t4
and surface_call in frontend/expression.t4. check_hosted_wayland.sh copies the test outside
that package and the standalone program runs in the nested host. The gate tests denial inside
a Capsule and the explicit grants in authorized projects.

```cases
0011 5973 6095 6096 | missing Capsule.t4 permission
```

### Decision retired-defer

The deferred read of xs[0].len follows a move of xs. A Go default build accepts this but
the explicit v2 build rejects it. The negative test in aggregate_collection_field_test.go:644
requires this refusal. Do not defer a use of storage that has changed owners.

```cases
1011 5940 | deferred cleanup would use a moved value
```

### Decision v2-collections

Go check constructs CheckOptions with RequireMain alone (cli/internal/cmd/check/command.go:101).
It refuses these array, nested slice, enum payload and collection_new shapes. Every listed
program builds twice: default -O3 and explicit --memory-runtime-v2 (variant-go-explicit-v2-35).
Native uses the same owner layout for check and build. The managed, collection_growth, owned
container and nested optional tests exercise replacement and release. See probe-n37h-choices
for physical execution of the enum and optional collection cases 26 and 129.

```cases
1000 26 129 154 194 317 326 368 414 484 488 493 501 507 514 538 565 591 717 969 1074 1148 1271
1000 1373 1420 1486 1537 1557 1565 1616 1656 1767 1910 1960 1993 2060 2093 2103 2106 2274 2283
1000 2312 2365 2367 2376 2480 2577 2680 2713 2758 2807 2828 2887 2891 2902 2911 2955 3019 3101
1000 3108 3151 3163 3212 3237 3250 3266 3289 3304 3360 3395 3401 3406 3424 3425 3492 3505 3531
1000 3558 3559 3597 3679 3771 3789 3798 3815 3896 3899 3902 3941 3984 3998 4064 4087 4099 4114
1000 4158 4165 4199 4324 4330 4388 4462 4616 4654 4670 4679 4719 4823 4825 4911 4917 4940 5211
1000 5221 5230 5231 5232 5234 5239 5248 5732 5740 5750 5775 5786 5818 5845 5866 5922 5958 5965
```

### Decision v2-moves

Both reference build modes accept all listed programs. Without release lowering, Go check
denies drop on aggregate payloads, deferred cleanup, inout owner replacement, rvalue transfers
and optional catch transport. Native assigns cleanup to the active owner. The swap in 2207
moves fresh storage back into each empty variable; there is no intervening read. See managed,
lifetimes, probe-n37h-choices and the retired-owner negatives. The explicit Go results are in
variant-go-explicit-v2-35.

```cases
1000 9 151 259 425 442 494 520 548 645 650 706 729 851 860 868 997 1023 1068 1106 1114 1115
1000 1119 1127 1387 1780 1825 1845 1954 2006 2029 2062 2115 2135 2163 2207 2232 2301 2331 2393
1000 2458 2460 2541 2703 2821 2822 2833 2872 2921 3129 3174 3224 3370 3647 3821 3841 3843 3885
1000 3897 3987 4173 4186 4243 4340 4547 4606 4737 4772 4845 4857 4904 5656 5661 5836 5914 5937
1000 5963 5975 5976
```

### Decision v2-captures

Go check omits the closure environment pass enabled by the reference builders. Both Go
builds accept every listed closure (variant-go-explicit-v2-35). Native moves captured owners
and checks the environment on escape. A scalar read in an escaping closure copies the value,
never a frame address. In particular the old CLI negative 1962 reads nine snapshots, with no
writes. Both executables return 86. A mutable by-reference escape remains invalid. See
frontend/closures.t4, testdata/selfhost/closures.t4, managed.mjs and probe-n37h-choices.

```cases
1000 11 14 185 237 291 641 715 882 1072 1241 1302 1346 1481 1605 1661 1834 1837 1856 1897 1932
1000 1935 1962 2012 2524 2683 2759 2900 3218 3339 3418 3566 3592 3671 3686 3907 3950 4015 4482
1000 4488 4681 4729 4842 4895 5839
```

### Decision v2-provenance

The Go check path lacks the build-time proof of selected owner identity after joins.
Both reference build modes accept these cases. Native maintains the owner per alternative
and per projection. Borrowing for an island allocation does not transfer the island, and
borrowing a raw owner does not waive the length check: 6106 exits 70 in selfhost.sh.
See island_guard.mjs, probe-n37h-choices and variant-go-explicit-v2-35.

```cases
1000 195 398 432 624 1084 1748 1752 1797 1805 1811 2063 2182 2224 2340 2745 2878 2954 3537
1000 3624 3672 3678 3796 3976 4118 4133 4163 4255 4260 4427 4530 4700 5684 5828 5870 5953 6106
```

### Decision v2-globals

These typed globals or nonliteral initializers require the global layout and startup
pass. Both default and explicit v2 Go builds accept them. Native initializes dependencies
before use and retires replaced owners, including on process exit. See the n30g initializer
comparison, managed.mjs cycle and move tests and variant-go-explicit-v2-35.

```cases
1000 939 1401 1562 1574 1871 2110 2233 2322 2426 2449 2631 2649 3027 3326 3637 3817 3919 4032
1000 4152 4410
```

### Decision v2-workers

Go check does not enable async entry or the synchronous worker runtime. Each of these
builds in both reference modes. Native checks the worker signature, capture and task
lifetime in both commands. See the async and thread smoke runs, actor_capacity, the
overlap34f2 concurrency comparison and variant-go-explicit-v2-35.

```cases
1000 280 1773 1835 2216 2386 2744 3458 4016 4771 4957 4958 4960 5240 5653 5764 5880 6029 6129
```

### Decision v2-text

Go check cannot resolve the v2 argument provider or enable interpolation. Both builds
do so, including with explicit v2. The native gate exercises empty, Unicode and long
arguments in owned_text, collection and cluster code, source formatting and the UI unit
module. See variant-go-explicit-v2-35 and the interpolation negatives in text_literals.

```cases
1000 4284 4980 5233 5981 6002
```

### Decision optional-parameter

The Go default build accepts a consume parameter of optional nested slice type in an
uncalled function. Go check rejects nested elements; explicit v2 rejects this parameter
even without a body transfer (aggregate_collection_field_test.go:578). Native implements
the present and absent cases. The consume37 probe passes both through a real call under
a 32 MiB limit, checking the returned length and final live bytes.

```cases
1000 1621
```

### Decision native-boxed-elements

Go rejects storage shapes, including record arrays, closure captures and optional, nested,
enum or callback elements, before proving individual accesses. The recursive cases reach
a slice indirection, not an infinitely large inline record. Native slots store an owned
descriptor or box, check a live cell before projecting, and clear it on take. Callback
collections include an initialized, noncapturing function (4658): it needs no owning enum
case. This extends the representation refused in closure_collection_kept_refusal_test.go,
not the permission to reuse a taken element. managed.mjs checks missing, conditional and
repeated takes, inout holes and captured buffers. See n40e-managed, probe-n39g-life,
probe-n39g-supplied, inline_records, fixed_width and actor_capacity (scoped_jobs).

```cases
1100 587 900 1082 1238 1634 1721 1995 2013 2049 2105 2441 2522 3145 3349 3697 3933 4169 4197
1100 4398 4537 4631 4658 4718 4748 4781 4868 6017 6031 6117
```

### Decision native-island-transport

The Go path cannot transport the headers or selects a non-island release path for a
throwing result. No loan survives its owner: the arena in island_pages encloses every
use. Native keeps the owner on successful transfer, rebases its header, and destroys only
the active result on unwind. Case 3423 restores the slot with the first take before the
second. See ir/island_headers.t4, probe-n39g-supplied, probe-n39g-life, island_results,
lifetime_cases and the double-take and consumed-owner negatives in managed.mjs.

```cases
1100 1490 1556 1746 2024 3423 4240 4342 5715 6082 6083
```

### Decision native-borrowed-projections

The generated island view in 794 is explicitly borrowed. The other calls pass a bounded
raw view to a synchronous reader while the allocation is live. Native preserves the loan
and raw extent across the projection. probe-n39g-supplied exercises the returned view.
The valid raw_slices reads 1234; raw_indirect_bounds must exit 70 for a four-byte load
from three bytes. Both are mandatory on Linux x64 and i386 (gate-n39g).

```cases
1100 794 6105 6107
```

### Decision native-indirect-ownership

Go declines callback consume/return, recursive closure capture or indirect catch typing.
Native checks signature, effects and environment at each call. The returned allocations
are fresh, or ownership moves to the callback exactly once. See opt/aggregates.t4,
frontend/closures.t4, probe-n39g-life, probe-n39g-supplied, callable_globals, closures
and managed.mjs (including rejection of an unsafe indirect alias and later capture use).

```cases
1100 664 1143 1781 1817 2585 5780 5997 6001
```

### Decision native-owner-exits

The reference release planner lacks these match, deferred, aggregate, throwing, temporary
or field replacement lifecycles. A defer runs after evaluating the result (4765), and
inout permits replacement without consuming the caller. Native moves cleanup guards with
each allocation and unwinds a partially built result on throw. See ir/destruction.t4,
field_inout, temporary_release (also an async entry), probe-n39g-life, probe-n39g-supplied
and the guarded Packet constructor and String overwrite pressure loops in managed.mjs.

```cases
1100 723 1933 2137 2138 3792 4201 4765 6015 6127
```

### Decision native-entry-resolution

Go uses a different source root or requires an entry filename matching the declared
module. Direct entry names are independent of imported module names in the native driver.
Imports still check the requested identity. Installed providers supply geometry and UI
without an explicit -I override. See runtime/host.t4, frontend/catalog.t4, n40b-project,
probe-n39g-implicit, 3306 in probe-n39g-life (42), and gate-n39g: descriptor with stdin,
global_record, measurement, scene packet and motion. Project membership and authority
remain mandatory for declared entries and package modules.

```cases
1100 3306 4286 4964 4984 4986 5043 5067 6009 6023 6091 6092 6097 6114 6122 6128
```

### Decision native-specializations

The reference lacks constant array bounds here, generic callback specialization or
these concrete Future, SendResult and TaskJoinResult cases. Native specializes and executes
the supplied functions and typed payloads. gate-n39g runs futures with two capacities,
generic_closures, actor_results and actor_pressure (10,240 actors per batch).
See actor_capacity.mjs for the bounded capacity, deadline and failed send assertions.

```cases
1100 5987 5988 6021 6022
```

### Decision native-views-and-tags

Native permits the copied message and frame view methods, String equality, enum headers
after globals, and a qualified user enum case named none. None of these removes a check
on an invalid representation. gate-n39g executes copied_message, copy_into, initialization
and the heap-free frame_views; malformed_enum must fail with status 70 on the forged tag,
as must the out-of-range window in frame_view_bounds.

```cases
1100 6005 6006 6020 6030 6090
```

### Decision build-nonleaf

Go cannot bind all release sites across a branch, aggregate, inout overwrite, projection
or nested scope. In 2635 the old tag dies on the overwrite edge. The new payload is live
for score, and on the other edge the initial payload remains live. In 3633 old and owner
refer to separate allocations at drop. ir/members.t4 and opt/aggregates.t4 keep the value
through the call, and only release proven private storage. See managed.mjs, field_inout,
probe-n41i-lit42 and the extra callers in probe-n41i-built42. Those early builds retained
shared allocations. The later probe-n55l-parity-heap and probe-n55l-big runs verified
zero live bytes, and probe-n55l-safe-closed repeated the affected cases within 32 MiB.

```cases
0100 21 157 233 302 658 952 1021 1049 1089 1135 1219 1375 1472 1688 1807 1860 1869 2288 2374
0100 2509 2566 2635 3051 3082 3270 3541 3546 3633 3795 4098 4449 4760 5800
```

### Decision build-island

Go refuses the selected Island runtime, loses an owner through a guard or reset, or
counts a dead view as live. Neither an uncalled island parameter nor a conditional
return needs a separate bootstrap in native code. In 1937 the new view refers to the
reset owner; 1950 and 5918 copy the window before scope exit. In 2597 old has been
rebound to a heap allocation. See ir/island_headers.t4, sema/resources.t4, island_guard.mjs,
island_ownership.t4, actor_mail.t4 and the 2956 and 3770 success and throw callers.
The 1313 entry does not call dispose. With a caller, privacy.py requires the broker,
tests both issuer verdicts and checks the unlinked rejection at both optimization levels.

```cases
0100 315 322 814 968 1057 1064 1313 1360 1739 1937 1950 2243 2438 2521 2527 2594 2597 2609
0100 2706 2932 2956 3070 3337 3628 3726 3770 4126 4501 4543 4564 4582 4624 4629 4826 4849 5746
0100 5767 5769 5855 5896 5918 5984 6080 6081
```

### Decision build-drops

Go requires a different release lane or lacks a drop or reuse proof. Native keeps a
lexical owner until a real transfer. No release runs for a skipped operand, and an
explicit drop disarms later cleanup. The 97 loop creates 64 allocations of 64 MiB
each under a 1 GiB limit. See probe-n41i-lit42, the four short-circuit callers in
2161, async 2916 and try 2736 in probe-n41i-built42, heap_fields.t4 and the
conditional consume in lifetime_cases.mjs.

```cases
0100 80 97 337 479 485 609 669 1048 1211 1907 2035 2161 2708 2736 2825 2916 2926 3277 3359
0100 3473 3485 3563 4009 4395 4425 6024
```

### Decision build-raw

The Go planner needs a canonical allocator or gives the rejected FreeResult a
different descriptor. Native transports the allocation token through the result;
rejection returns ownership to the caller. See runtime/heap.t4, raw_transfer.t4,
the 474, 890, 1231 and 4219 callers and five async pointer pack examples in
probe-n41i-paths42. These tests include explicit and implicit cleanup.

```cases
0100 474 890 1231 4219 5401 5402 5405 5407 5416 6108
```

### Decision build-callback

Go cannot close the target set or preserve the indirect parameter proof. Tetra
carries the callable signature through fields, enum tags and arguments. The callee
receives the same consume or borrow mode as a direct call. See managed.mjs,
the two actual targets of 5695 in probe-n41i-lit42 and the extra callers (including
the throwing callback and two different island consumers) in probe-n41i-built42.

```cases
0100 665 1429 1821 2179 2268 2375 3781 4247 4328 4551 5695
```

### Decision build-outcome

Go fails to balance the result stack across a nested try or restricts a String arm
to a direct allocation. Native saves evaluated arguments and unwinds the failed path
before building the error. The success continuation sees only the selected result.
See ir/outcome.t4, ir/cleanup.t4, lifetime_cases.mjs, nested_try.t4, 3684 and both
paths through 83, 1242, 1880, 3325, 4698 and 5957. The last checks side-effect order.

```cases
0100 83 355 1242 1880 3325 3684 4698 5957 6094
```

### Decision build-snapshot

Go cannot attach a local release descriptor to an optional copy or assign a process
root outside main. The values here are independent window copies. They do not retain
the source loan. See sema/roots.t4, probe-n41i-built42 (two replacements per root),
and managed.mjs. Cleanup of copied fields in uninitialized process roots remains
open under 15 and 18.

```cases
0100 232 792 1427 2880 3979
```

### Decision build-text

Go restricts unnamed copies, owned String fields and mixed literal replacement.
A temporary loan is valid for the call; the receiver must not free a borrowed input.
A literal is not heap storage. See ir/members.t4, opt/aggregates.t4, runtime/heap.t4,
the temporary borrow and forwarding stress in lifetime_cases.mjs, and 3891, which
reads the new three-byte literal at both optimization levels.

```cases
0100 200 790 1852 2046 2924 3243 3303 3891
```

### Decision build-async

Go refuses suspension with owned storage or loses an async proof on a dead edge.
Native preserves the suspended frame and resumes it before releasing the owner.
The only suspension in 2397 is unreachable. See probe-n41i-built42 for returned,
consumed and retained slices, and probe-n41i-paths42 for the two async slice packs.
The independent negative tests for loans and task transfer remain required.

```cases
0100 512 1832 2213 2397 2688 2893 3469 4072 5411 5412
```

### Decision build-libc

Go requires an external link step for getenv, environ and getaddrinfo. The Linux
native linker resolves their system ABI. See scopes.mjs and probe-n41i-system42
(the inherited environment, process I/O, and an IPv6 loopback resolver). The three
external-name cases in probe-n41i-resolver-elf are build-only to avoid sending DNS.
The isolated environment case 1619 returns the low byte of INVALID, 234.

```cases
0100 1619 3248 5218 5237 6012 6013 6112 6113
```

### Decision build-surface

The reference lacks an allocator plan, the raster tile symbol or an explicit text
runtime on the default lane. Native links runtime/execution.t4 with the selected
Surface providers. probe-n41i-uiFrames: 42 on CPU, and 42 with two Vulkan frames
checked pixel by pixel against CPU after input. probe-n41i-canvas: TCS1/TCS2 frame
streams including both control-center entries with --once. See execution.mjs,
editor.py and probe-n41i-paths42 for actual text and provider calls and the
headless examples. Invalid execution-domain arguments in 1404 sum to status 12.

```cases
0100 1404 1831 3506 4305 5063 5064 5124 5129 5168 5169
```

### Decision build-pointer

The reference cannot represent some pointer elements, owned raw expressions,
enum patterns or partial stack frames. The unsafe blocks use internal byte storage.
Native represents a pointer as one word, preserves its registered range and unwinds
incomplete constructors. See frontend/expression.t4, runtime/heap.t4, probe-n41i-lit42
and probe-n41i-built42. Those early runs left internal byte allocations live.
The later scoped release changes passed probe-n55l-parity-heap. reclaim-n97c
confirmed zero live heap bytes after all 14 cases at both -O0 and -O3.

```cases
0100 576 749 1027 1101 1307 1506 1513 2018 2154 2453 4411 4602 5685 5902
```

### Decision build-mail

The reference cannot transport this owned String or links two definitions of the
internal task export. Native copies typed mail and directly invokes the task runtime.
See actor_mail.t4, 2019 and 2590 in probe-n41i-lit42, and the actual spawn and join
through the 2994 exports in probe-n41i-tasks-limits. Two sends to self leave their
mail unread at exit. Both sender temporaries and unread mail are reclaimed: see
probe-n55l-parity-heap and reclaim-n97c for both optimization levels.

```cases
0100 2019 2590 2994
```

### Decision build-value

Go loses an implicit aggregate return, requires a named optional operand or
fails allocation validation on firmware IR. Returning a wrapper of an input
does not create a new allocation. Testing a computed optional inspects its tag.
See the 2158 and 4225 callers and the array_values, checked_numbers and firmware
executables in probe-n41i-paths42.

```cases
0100 2158 4225 5992 5999 6016
```

### Decision build-policy

Go requires a combined trust runtime for the policy entry. Neither function issues
a token or accesses a secret; both declare privacy and a budget of one. Native
performs the clause checks and returns the audit result 1 in probe-n41i-lit42.
See privacy.py for actual linked broker checks, including denial and tamper cases.

```cases
0100 4086
```

### Decision repaired-examples

Both pinned refusals were defects of the example, not of a compiler. Case 4963 calls
strategy_code_v1 of lib.core.actors.supervisor, which the module now exports. Case 5122 called
the earlier Morph API and now uses the present one. The documentation test compiles both, and
this replay builds them. Both built programs exit with the expected status 42.

```cases
1100 4963 5122
```

### Decision tls-without-openssl

These six programs reach lib.core.tls but the replay links no OpenSSL. They were refused for
an unresolved C symbol. A build without `-l ssl` now leaves out the calls of OpenSSL, and
every TLS context has the status UNAVAILABLE. The case book small_images checks this.

```cases
0100 3924 4981 5223 5224 5225 5247
```

### Decision check-is-the-build

`tetra check` is the build without its output. It accepts what only its own earlier rules refused:
Strings joined with `+`, the scoped channel, and an exported function with a Bool. The builds of
these programs were accepted before. The C prototype of a Bool has to say `_Bool`: then the C ABI
gives it the value 0 or 1.

```cases
1000 255 295 1018 2071 2091 2390 2579 2668 4095 4380 4496 5139
```

### Decision check-target

A check without `--target` judges a program for Linux x64, as the build does. It refuses the
registers of another processor and the calls of WASI there. With the right target both accept.

```cases
0111 5171 6133 | WASI Preview 1 requires unsafe wasm32-wasi code
0111 5261 6132 | invalid asm register
```

### Decision variable-gets-a-new-text

A name of a String has a share of it. So a variable can get a new text while another name
still reads the old one, on one way or on all. Go check accepts the three programs and its
build refuses them. The decision retired-owner kept them refused, because the name had moved
the text away from its variable. Now they build and give 0, 3 and 0, also with
`--checking-heap`. The case book new_values holds more of them.

```cases
0100 1392 4141 4776
```

## Pinned verdicts

These maps preserve the exact reference decisions and starting failures. Keys sort by ascending
path or 12 hexadecimal SHA-256 digits of the normalized literal before its final LF. Bit zero of
the first byte is the first case. A set bit means rejection. Only exits 0 and 1 are valid here.

### Go check

```hex
2dfbca7e77c262d5de2a04736dd8ec58f36f814dbe71badbbf589bd5b9bc71fab9ca1ba1eb2bfaf5
694920e982e431fadedb53d0955bff865fda7e1997e53a7f76239ca6bbc5fff81eff63d325d24ba2
2b1d9bc9a0e6e3fcfeaa7bf23603f643dd5bb08622b24144f6f67ddd5fc8ae529df915ecdfaf2d2e
ff6a653efaf420851798f0bc50b4dfbd594fafedb753dc1a0457cd171fdd6774845fc0737b98bfdb
0e77de7395d5992285f5b8386c28282636365663dcf2ade5ceffae45a069bba91a62f4345dbc3511
a9b8b39624c726f19f3def7c7ab25e3fe7213df1b2bd7430b2660f8f3f2ebb0bc5ce73f664eef0be
53ffe8265ebdb77b39eb40b251eb97a7a7d8ec8d70bbbc6efdd0bd370b2a38a570dc8baf9ce3bfc3
242f3127151db4782f83374e98df16f2090b5fd2418d3ddc20d3ce74e29571b5770c675cc1ef6fd8
39a9ce33dbfdc96295f6103ea77311bdc2f0e363a47fe65bc0048f1ab95afcb2eb1d0f6db025c157
8e99f9f4e927c07c5fae6999efcf3be6b25f0b99ead602afd533a22ddfb78f66f7862269f0b5dd54
6950a603b3e6aea73fcfe3a717bd9ddaaa9cea6405c7214c4ec6a9cd7b6ff9d5d58eb50255e5b212
e55b5a98e564c65c492729296f4da9e265fe86d1caf03f51508fe894266e322a437e538c92bb84b2
ef564b263ee4015bda8e80a922f30ffda1b79dc178d9d1badd213cb93ff69eea8b35ce883808e7ff
b9fefd2fbf6b3f64507d79d3f328ec513e01bc0b1aa650e87ce277d1bbf677d7c349d95b587e83a1
f5a1d1e75613967f7b0ee8341e8c6afadb2bd616ce48fe53cd733e72efdce65bcbbc99b89a2e482b
b5ffa8735d7fe4d7bf709184acfb660c127c3961190210070020fffe0700c8ff7f08000000000040
04000820001000040000000820c08701010000000000000000000000000000000000000000000000
0000000000000000000000000000000000000000000000000000a0fd2e9e5f3b32b7cd483597db1a
7da9746561da52af7990e637b3dcf4c176202916ef9bd26fdf2dc02b1820e783f2e0dc7ffffff77f
0c1c020e248403
```

### Initial native check

```hex
2dfbca7a67c262d5de2a04736dd8ec58f16f804db670bad9b3589bd5b99c71fab1ca1ba0eb2bfad5
694920e9c2a431fade9b53909559fc865fda7e1987851a7f72239ca2abc5dff81e7f63d325d24aa2
2b1d9bc8a0e6e37cfaaa7bf23603f643dd5bb08622b24144f6f67dcd4fc8ae529df915ecdfad2d26
ff68653edaf4200517d8f0bc50b4debd594fabe137535c0a0457cd171fdd6774845f80717b98bfdb
0e7fce7395d5992281f5b8386c28282436265663dcf2ade5cebfaa45a069bba91a60f4345dbc3511
a9b8b39624c726f19f3def3c7ab25e3be72129f1329d543092660f0d3d229b0bc4ce73f664ecb0be
534ee8265eacb77b39e9409251ea97a3a348ac8d709b3c6ef5d0bd350b2a38a570dc8baf9ce2bec3
242f31271515b4582e82374690df16f2090a5bd2418d3ddc20d2ce64e29570b5770c674cc1ef6fd8
39a9cc31dbfdc96295f6103ea77311bccaf0e363a47fe65840048f1ab95a7cb2ab1d0e6db025c917
0e99e9746927c07c5f226999efcf3be6b2570b99ead602afc533a20dcfb78f66f7862261f0b5cd54
6940a20393e6aea73bcfe3a517b99ddaaa9cea6404c3214c4e84a949796ff9d5d18eb50245c5b012
a55b5a986564c65c490629296f4c89e265fe0610caf03d51508fe894266e222a437e128c12bb84b2
e7564b263ec00112da0e808922b30ffda1b79c8178d9d0badd213cb93ef61eea83358a881808e7bf
99dafd2bbf693d44507d7853e328ec813f01bc0b0aa600e87ce277d1abf677d74141d95b583e83a1
f5a1d1e75613927f7b0ee8340e8c68badb2a1216ce08fe134d713e72efdce65bcbbc9998922e482b
b5fe28715d57e4d7af709104ac7a660c126c3901080200020020fffe0700c0ff7f00000000000040
04000820011000000000000000000000000000000000000000000000000000000000000000000000
000000000000000000000000000000000000000000000000000080dd2a9e4f3b32b7c5483597db1a
6d29646561da52af6990c637b3dcf4c076202916eb99d26f1f25f303000081010000fc7fffffff7f
00800100000010
```

### Go build

```hex
3db1ea7a77c262d5de2a0d736fd8ec58f16f0169be71bad9b3599bd5b99f717ab1ca1ba0636bfadd
2d4922e98ae430fade9b53909559fe825fda7f9da7841a7773229ca2abc5dff81f7f63d367d24aa2
09199feba0e6e3fcfa827bf03623f643dd5bf08722f24144f6f675cd4fc8aa569df915ecdfa72d2f
ff69653edaf420211f98f0bf52a5daad5b6fab6137d3dc0a0457cd971fdd677c8cdfc0757b983fdb
0e7f9e7b97d5996281f5b9986c20293436267e63dcf2ade5cfbdae45a46bbba91862d4101dbc3511
89b89a96a4c726d09f3def7d7ab25e3fe729adf0329d643092c607afbd039b1bd46e73f764ecb8be
536fea665ab8b77b39e900a25dcf9fe7a7086c8d70933c2af5d03d370b6e32a538dc8b2fbce2bec4
2c2f31371115b5586f82334688df1652c90a1bf0418d3dd860d3ec60e29570b5772c67cec1cf6fd8
79a9c473fffdcb7215fe103ca76311b4cb70f761a47fe75801048f1ab95a7cb28b0f0d6db025c916
0fb1a974f975d07c5fb26999efcf3fe6b2570399eade02efd537a20dcfb78f64f7062261b0b5dd54
6940a20293eeaba77befe3a597bc9dbaaa96eae444c3214c4684a9c9786ff9d5d1aeb72245e5b412
e553789c252cc65c490629a96f5c8b6275fe06109af03f5150cfe894266e3226635e0b8c129984b2
e5564b263ec40910d20e90a902b30ffda1be9481785bd0badc213cb93ef75e6a87358ac81828e7be
91defd2b3f6b3f6c527df153e328ec413e81be0b0aa340f87ce277c1affe77dbc343d95b5a3e83a1
f1a0f0e7561392fff30ef8345e8c6abedbaaf716ce08fe134d713e66ef5ce659c9bc99b9822fc82f
b5ff28755d5be6d5bf709104ac7a460c126c3901180220070020fffe0700c8ffff09000000000040
1402102000103b04000000048403389400200000000000000000000000000000000000a618010000
0000000000000000000000000000000000000000000000000000c0dc2e9e6fbb32b7cd4825879f1a
ed2b746961db52ab6900c6b7b798f4c076612952eb9bc06fbd05440e19a1e3b3f3c1dc7fffffff7f
0f5c021a278431
```

### Initial native build

```hex
2dfbca7a67c262d5de2a04736dd8ec58f16f804db670bad9b3589bd5b99c717ab1ca1ba0eb2bfad5
694920e9c2a431fade9b53909559fc865fda7e1987851a7f72239ca2abc5dff81e7f63d325d24aa2
2b1d9bc8a0e6e37cfaaa7bf23603f643dd5bb08622b2c144f6f67dcd4fc8ae529df915ecdfad2d26
ff68653edaf4200117d8f0bc50b4debd594fabe137535c0a0457cd971fdd6774845f80717b98bfdb
0e7fce7397d5992281f5b8386c28282436265663dcf2ade5cebfaa45a069bba91a60f4347dbc3511
a9f8b39624c726f19f3def3c7ab25e3be72129f1329d543092660f0d3d229b0bc4ce73f664ecb0be
534ee8265eacb77b39e9409251ea97a3a348ac8d70933c6ef5d0bd350b2a38a570dc8baf9ce2bec3
242f31271515b4582e82374690df16f2090a5bd2418d3ddc20d2ce64e29570b5770c674cc1ef6fd8
39a9cc31dbfdc97295f6103ea77311bccaf0e363a47fe65840048f1ab95a7cb2ab1d0e6db025c917
0e99e9746927c07c5f226999efcf3be6b2570b99ead602afc533a20dcfb78f66f7862261f0b5cd54
6940a20393e6aea73bcfe3a517b99ddaaa9cea6404c3214c4e84a949796ff9d5d18eb50245c5b012
a55b5a986564c65c49062929ef4c89e265fe0610caf03d51508fe894266e222a437e128c12bb84b2
e7564b263ec00112da0e808922b30ffda1b79c8178d9d0badd213cb93ef61eea83358a881808e7bf
99dafd2bbf693d44507d7853e328ec813f01bc0b0aa600e87ce277d1abf677d74141d95b583e83a1
f5a1d1e75613927f7b0ee8340e8c68badb2a1216ce08fe134d713e72efdce65bcbbc9998922ec82f
b5fe28715d57e4d7af709104ac7a660c126c3901080200020020fffe0700c0ff7f00000000000040
04000020011028000000000000000000002000000000000000000000000000000000000000000000
000000000000000000000000000000000000000000000000000080dd2a9e4f3b32b7c5483597db1a
6d29646561da52af6990c637b3dcf4c076202916eb99d26f1f25f303000081010000fc7fffffff7f
00a00100000030
```

### Decision places-and-texts

A compound assignment finds the list of its place after the value and evaluates the index once,
so the index may call a function. The two texts of a String addition stay alive until the copy:
one name can stand on both sides, and a parameter that the function changes can stand there too.
Every program exits with the value that its tests name. See element_parts.case and new_values.case.

```cases
1100 296 366 530 1267 1540 4763
```

### Decision globals-and-shares

A private global can own its storage in every module, also behind a callback, and a local name lends
it. A String is counted and never changes, so a text that the program reads again after it went to
a new owner has a share for each. Every program exits with the value of its text, under the checking
heap too. See module_state.case.

```cases
1100 1389 2734 2925 4065 5748
0100 4 3652 5787
```

### Decision type-from-the-place

The place of a call decides a type parameter that no argument names. `return make()` in a function
that gives an Int makes an Int, as `let n: Int = make()` does. Without such a place the call stays
refused. Both programs exit with 0. See smooth_backends.case.

```cases
1100 372 543
```
