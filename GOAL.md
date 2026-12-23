# Tetra 1.0 production plan

Tetra 1.0 must let a developer install the compiler in one step outside its
source tree, then write, debug, and run ordinary programs, network services,
and drivers. The release must demonstrate native CLI tools, concurrent services
with mutual TLS, bare-metal drivers in QEMU, Linux userspace drivers, and object
files that link into C programs and Linux kernel modules.

## 0. Hard bans

1. Do not add numbered Go source files such as `*_v28.go`, new roadmap
   validators, or new versioned orchestration scripts. Change the canonical
   implementation in place and consolidate its older versions when practical.
2. A feature passes only when `./tetra build` compiles a real `.t4` or `.tetra`
   program and the program runs on the target platform or in QEMU. A report,
   a source-only check, or a Go simulator does not establish runtime behavior.
3. Do not add optimizer or code generation special cases that identify a
   benchmark by its function name or IR length. Optimize arbitrary code.
4. Keep boot, context switch, and syscall code short and clear. Use assembly,
   freestanding C, or Tetra for that code. After Phases 1 and 2, write
   high-level runtime behavior and the standard library in Tetra.
5. Follow [AGENTS.md](AGENTS.md) for Go caches, the limit of four compiler
   processes, and search boundaries. Build the local CLI with
   `bash scripts/dev/bootstrap.sh`.

Work one phase at a time. Phase 0 precedes Phase 1. Phase 1 unlocks Phases 2
and 3. Phase 4 needs Phases 2 and 3. Phase 5 needs Phases 2, 3, and 4. Phase 6
needs Phases 1, 2, and 5. Phase 7 needs Phases 3 and 6. Phase 8 needs Phases 2,
3, and 5. Phase 9 needs Phases 4, 7, and 8.

## Phase 0: Stable checkout, CI, and installation

- **S0.1:** Preserve the unfinished runtime tracks on
  `archive/wip-capy-bound-shutdown-v27`. Keep the optional collection fix in
  its own commit if its native and focused Go tests pass.
- **S0.2:** Use this plan as the roadmap. Retire the versioned v1 validators
  and orchestration scripts. The old files and their tests remain recoverable
  in Git at `dcd0dd969`. The v1 release entry point is
  [gate.sh](scripts/release/v1_0/gate.sh). Reject new versioned Go and roadmap
  files in CI. Keep historical fixtures only where tests still require them.
- **S0.3:** Run bootstrap, frontend and CLI tests, Linux x64 smoke, and
  standalone execution on pushes and pull requests. Target five minutes for
  fast jobs. Run the full compiler, memory, semantics, and CLI packages at
  night. Add the native acceptance programs for later phases when they exist.
- **S0.4:** Include `lib/core` in the binary. Resolve its imports for both
  loose files and capsule projects. Make `tetra doctor` check the installed
  CLI outside the checkout without requiring examples or checked-out sources.
- **S0.5:** Mark the text editor intrinsic registry in the frontend and the
  Surface renderer export exception in the checker for replacement by the
  standard C FFI in Phase 2.

**Pass:** From a clean `main`, bootstrap and run
`./tetra smoke --target linux-x64 --run=true` for 70 of 70 passes. Copy
`./tetra` into `/var/tmp/tetra-standalone-test/` outside Git. Run
`./tetra doctor`, then compile and run a program with `import lib.core.math`.

## Phase 1: Core language

- **S1.1:** Implement source-level `i8`, `i16`, `i32`, `i64`, `isize`,
  `u8`, `u16`, `u32`, `u64`, `usize`, `f32`, `f64`, `char`, and unit
  returns. Correct the `u16` type kind. Implement IEEE-754 operations on x64
  and WASM. Add decimal and exponent literals, digit separators, character
  escapes, raw and multiline strings, and explicit `as` conversions.
- **S1.2:** Implement bitwise operators, signed and unsigned shifts, compound
  assignments, `clz`, `ctz`, `popcnt`, byte swaps, and rotations.
- **S1.3:** Add typed `*const T` and `*mut T` in the unsafe boundary.
  Use target-width pointer offsets. Add typed offset, read, and write
  operations and compile-time `sizeof`, `alignof`, and `offsetof`.
- **S1.4:** Add `repr(C)`, `repr(packed)`, `repr(align(N))`,
  `repr(transparent)`, and explicit enum storage types. Support unsafe
  unions and checked bit packing.
- **S1.5:** Support generic and nested structs and enums, including
  `Option<T>` and `Result<T,E>`; generic extensions and implementations;
  explicit type arguments; and specialization of protocol calls through
  bounds. Add associated types and default protocol methods.
- **S1.6:** Implement `dyn Protocol` with data and vtable pointers.
  Add deterministic `Drop` at scope exit, overwrite, and throw. Verify
  last-in-first-out `defer` on return and throw.
- **S1.7:** Add bidirectional inference, type aliases, tuples, literal
  arrays and slices, nested and range patterns, field visibility, scoped
  mutable captures, constant expressions, and target-based `@cfg`.
- **S1.8:** Split the semantics checker into modules by responsibility.
  Keep one implementation per concern and use unversioned names.

**Pass:** Compile and run a generic `RingBuffer<T>` that uses `Result`,
`dyn Writer`, and `Drop`; a packed IPv4/TCP header parser using shifts and
masks; and a numeric program that verifies IEEE-754 results for both floats.

## Phase 2: C FFI, object formats, and linking

- **S2.1:** Support `extern "C"` imports for functions and data, C variadic
  calls, C function pointers and callbacks, and `repr(C)` records by value
  and by reference. Apply the same ABI to `@export` declarations. Move the
  text editor and Surface renderer exceptions to this FFI.
- **S2.2:** Connect the x64 ABI classifier to SysV and Win64 calls and
  exports. Preserve callee-saved registers, align the stack, pass floats
  in the correct XMM registers, implement SysV variadic `AL`, and classify
  aggregate arguments and hidden return pointers.
- **S2.3:** Emit relocatable ELF, COFF, and Mach-O objects with symbols and
  relocations. Add `--emit exe|obj|staticlib|sharedlib|tobj`. Use static
  archives and platform shared libraries. Keep TOBJ internal. Default to
  PIE for userland executables and allow `--no-pie` where required.
- **S2.4:** Add `-l`, `-L`, `--link-obj`, `--linker`, `--linker-script`,
  and `--nostdlib`. Separate user FFI relocations from trusted runtime
  relocations. Require the applicable unsafe boundary and effects.
- **S2.5:** Test calls in both directions with a C compiler. Cover
  1–64-byte structs, floats, variadic calls, and callbacks.
- **S2.6:** Preserve `argc`, `argv`, and `envp` at process entry.

**Pass:** Run a Tetra program that uses libc file I/O, libm, and SQLite to
execute a query. Link Tetra static and shared libraries into a C program and
verify structs passed by value and callbacks in both directions.

## Phase 3: Optimization, allocation of registers, and debug info

- **S3.1:** Route the normal native build through PLIR, SSA, optimization,
  machine IR, then x64. Model all scalar and aggregate types, phi nodes,
  volatile and atomic operations, inline assembly, and barriers in SSA.
- **S3.2:** Use LinearScan for each x64 function. Include liveness,
  spill slots, coalescing, callee-saved registers, and separate GPR and XMM
  register sets. Remove `p25.*` benchmark recognizers.
- **S3.3:** Add `-O0`, `-O1`, `-O2`, `-O3`, and `-Os`; make
  `--release` use `-O2`. Implement SSA promotion, constant propagation,
  value numbering, dead-code and CFG cleanup, tail calls, cost-based
  inlining, loop motion, and strength reduction. Use validated
  `FactNoAlias` and bounds proofs. Reorder default struct fields to avoid
  padding without changing `repr(C)` layouts.
- **S3.4:** Add `-g` and `--debug`. Emit ELF section and symbol tables,
  `.eh_frame`, and DWARF line, type, variable, and function information.
- **S3.5:** Benchmark comparable real Tetra, C, and Rust programs for at
  least one to two seconds of compute per case. Cover matrices, JSON, hash
  tables, sorting, hashing, and an echo service.
- **S3.6:** Reduce compiler peak memory. Build optional report structures
  only when their flags request them.

**Pass:** Remove benchmark-specific code from the native backend. Inspect
Tetra source lines, symbols, and locals with GDB and use `perf` on native
functions. On sustained compute benchmarks, target at least 50–80% of
`clang -O2` throughput without benchmark-specific paths.

## Phase 4: Freestanding code and drivers

- **S4.1:** Add x86-64 and i386 freestanding targets. Implement
  `--freestanding`, `--no-red-zone`, `--soft-float` or `--no-sse`,
  kernel, small, and large code models, raw binary output, and linker
  scripts. Use an exported entry point without the userland stub or allocator.
- **S4.2:** Support inline and global assembly in the unsafe boundary,
  with register constraints, clobbers, and options enforced by the compiler.
- **S4.3:** Preserve volatile accesses through optimization. Implement
  8-, 16-, 32-, and 64-bit MMIO, typed volatile reads and writes, memory
  and compiler barriers, CPU relax, and x86 port I/O.
- **S4.4:** Support section, naked, no-mangle, link-name, used, weak,
  alignment, inline, cold, and interrupt attributes. Interrupt handlers
  use the interrupt ABI and enforce `noalloc`, `noblock`, and `realtime`.
- **S4.5:** Provide `lib.sys.linux` with direct syscalls and wrappers for
  files, device control, memory mappings, poll, epoll, eventfd, and
  memfd. Add VFIO, UIO, PCI configuration, and aligned DMA buffer helpers.
- **S4.6:** Emit kernel-safe ELF64 relocatable objects that link through
  kbuild. Refuse SSE, red-zone use, and userland entry code in those objects.
- **S4.7:** Add a headless QEMU test for the bare-metal and Linux drivers.

**Pass:** Boot an x86-64 mini-kernel in QEMU, use a 16550 UART, handle a PIT
interrupt in Tetra, and shut down cleanly. Run a Linux userspace driver that
uses device control and mapped I/O. Link a Tetra ring-buffer character driver
with a minimal C shim using kbuild, then verify read, write, and unload in QEMU.

## Phase 5: Runtime, concurrency, and safety

- **S5.1:** Fix `SEC-001` through `SEC-004`. Use TLS 1.3 mutual
  authentication, bind node IDs to certificates, and support revocation.
  Check frame size before allocating. Use random, scoped, one-use consent
  tokens. Verify peer credentials on Unix sequence-packet IPC.
- **S5.2:** Replace the global allocator lock and linear scan with
  per-thread size classes, remote-free queues, and indexed large mappings.
  Remove silent fallback to the legacy allocator. Support explicit
  allocator selection and allocator interfaces.
- **S5.3:** Use OS threads and a work-stealing actor and task scheduler.
  Integrate the native syscall and timer mechanisms into the canonical
  runtime, with the high-level scheduler in Tetra. Grow actor and mailbox
  resources with backpressure, protect stacks with guard pages, and
  use real monotonic timers. Keep virtual time only for deterministic tests.
- **S5.4:** Implement asynchronous I/O with a reactor, coroutine or
  state-machine lowering, `Future<T>`, `select`, `join_all`, and
  `TaskScope` cancellation and timeouts.
- **S5.5:** Implement links, monitors, exit handling, and supervised
  restart trees. Use authenticated transport, backoff, serialization,
  and membership for distributed actors.
- **S5.6:** Handle userland signals and print readable panic, bounds, and
  out-of-memory diagnostics with symbolized stack traces.
- **S5.7:** Consolidate the separate actor, memory, and ABI runtime
  implementations into one canonical runtime.

**Pass:** Run more than 10,000 concurrent actors, achieve more than 80%
parallel CPU utilization, and show stable RSS over five minutes with real
allocation and release. Check real-time delays, stack guard diagnostics,
and regressions for `SEC-001` through `SEC-004`.

## Phase 6: Standard library in Tetra

- **S6.1:** Implement owning `Vec`, hash maps and sets with expected
  constant-time access, deques, ordered maps, heaps, iterators, sorting,
  and deterministic destruction.
- **S6.2:** Support validated UTF-8 owning strings, search, edits, splits,
  character and line iteration, number parsing, and formatting protocols.
- **S6.3:** Add integer and real-number math functions, monotonic and UTC
  clocks, durations, real sleep, and ISO 8601 formatting.
- **S6.4:** Add reader, writer, and seek protocols, buffered I/O and
  standard streams, file open and metadata, mappings, and directory
  traversal and manipulation.
- **S6.5:** Add process arguments, environment, current directory, exit,
  process identifiers, and child process start, wait, pipes, and stop.
- **S6.6:** Add threads, mutexes, read-write locks, condition variables,
  barriers, once initialization, and channels.
- **S6.7:** Add IPv4, IPv6, TCP, UDP, Unix sockets, and DNS. Add standard
  cryptographic primitives and TLS 1.3. Implement an HTTP/1.1 server and
  HTTPS client, streaming JSON parsing and serialization, and a
  PostgreSQL driver with SCRAM, parameterized queries, and pooling.
- **S6.8:** Add CLI flag parsing and testing helpers. Remove duplicate
  Go servers and run TechEmpower on actual Tetra code.

**Pass:** Run a `tfind` or `tgrep` CLI that handles arguments and recursive
file I/O. Exercise an HTTPS JSON client and load-test a Tetra HTTP/JSON
service against PostgreSQL with SCRAM and TLS.

## Phase 7: Developer tools

- **S7.1:** Index the workspace in LSP. Resolve imports, definitions,
  diagnostics, hover, and completion across files. Add cancellation,
  debounce, and fixes for missing effects, imports, and mutability.
- **S7.2:** Add a Tree-sitter grammar and VS Code support for highlighting,
  LSP, formatting, and native debugging through the platform debugger.
- **S7.3:** Build one test runner per package. Add `-run`, `--jobs`,
  `--timeout`, captured output, `--nocapture`, and `tetra bench`. Cache
  generated runners outside sources. Pass program arguments through
  `tetra run`, expose optimization and debug flags, emit doc pages and run
  doctests, and supply embedded CLI, library, workspace, and driver templates.
- **S7.4:** Resolve local, registry, and Git dependencies with SemVer and a
  deterministic lock. Add HTTPS registry auth and a self-hosted server.
  Verify Ed25519 publisher signatures and SHA-256 checksums. Allow explicit
  native libraries, pkg-config entries, include paths, and C sources.
- **S7.5:** Split the CLI by command and consolidate the existing
  `validate-*` tools behind one declarative verification entry point.

**Pass:** Use a multi-file project with a dependency in VS Code and verify
cross-file navigation, diagnostics, completion, and debugger breakpoints.
Run 50 filtered tests in under two seconds and inspect a real test failure.
Build after resolving and verifying a signed package with dependencies.

## Phase 8: More targets and a separate Surface package

- **S8.1:** Add an AAPCS64 backend for Linux, macOS, and freestanding ARM64,
  and test a QEMU UART. Consider freestanding RISC-V after ARM64.
- **S8.2:** Emit valid macOS Mach-O images for x64 and ARM64. Supply dyld
  and system-library linking, relocations or fixups, symbols, and signing
  as required by the platform. Use libSystem instead of raw macOS syscalls.
- **S8.3:** Finish Windows x64 relocations and unwind data. Link the system
  DLLs, use Winsock and IOCP, and test native threads, allocation, and I/O.
- **S8.4:** Share code generation across WASI and browser WASM. Add
  memory growth, floating-point and bitwise operations, WASI file and
  process APIs, and the WASM name section.
- **S8.5:** Move Surface source and large native objects out of the core
  compiler into `tetra-surface`. Use the C FFI and native package support.
  Present through a Vulkan swapchain and expose a higher-level canvas
  API. Target a compiler binary below 20 MB without Surface objects.

**Pass:** Compile and run the same CLI or HTTP example on Linux x64 and
ARM64, macOS, Windows, and WASI. Run the ARM64 UART example under QEMU.
Verify the compiler no longer bundles the Surface objects and Surface builds
as a separate package.

## Phase 9: Real projects and the 1.0 release

Run six real projects built with Tetra:

- `tgrep`: file traversal, strings, collections, real threads, optimization,
  and source-level debugging.
- An API service in its own repository: JSON, PostgreSQL with SCRAM/TLS,
  asynchronous network I/O, and stable memory under load.
- `tetra-cluster`: three nodes with mutual TLS, supervision, concurrent
  scheduling, and failover.
- `tetra-os-mini`: freestanding UART and interrupt drivers in QEMU.
- `tetra-linux-drv`: a kbuild kernel module and a VFIO/UIO userspace utility.
- `tetra-studio-native`: a desktop app using `tetra-surface`, native
  system metrics, and Vulkan presentation without a Python backend.

Then complete the release:

- **S9.1:** Update the release checklist, remove duplicate documentation,
  and write practical guides for CLI and services, FFI, and drivers.
  Set the version to 1.0.0 only after all six projects and phase tests pass.
- **S9.2:** Audit memory and security independently. Fuzz parsing, semantic
  checks, the allocator, protocol parsers, and the mTLS broker. Record
  memory and leaks during a 30-minute soak.
- **S9.3:** Make the existing v1 release gate build packages for Linux and
  macOS x64/ARM64 and Windows x64, install them outside Git, and run the
  six projects, QEMU drivers, security regressions, and LSP tests. Target
  less than 15 minutes for a reproducible release check.
- **S9.4:** After 1.0, consider a self-hosted frontend and compiler with
  repeatable bootstrap, compile-time code, `io_uring`, and RISC-V.
