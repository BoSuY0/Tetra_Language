# Linux x86/x64/x32 Full Support Plan

**Goal:** promote the Linux native target family without fake support:
`linux-x64` remains the stable production baseline, while `linux-x86` and
`linux-x32` advance only when their runtime, stdlib, FFI, ABI, linker, atomic,
smoke, fuzz, and release-gate evidence is real.

**Current truth:** `linux-x64` is supported. `linux-x86` and `linux-x32` are
build-only, host-probed targets. `linux-x86` has a narrow self-host logical
time-runtime smoke for time-only programs and a bounded two-spawn i386 self-host
actors/task/task-group smoke, single-spawn typed-task/staged typed-task/typed task-group
smoke, plus `fs_exists` filesystem runtime
and filesystem+scheduler composition smokes, plus current `core.net`
networking runtime smokes including epoll readiness, with no-runtime executable
stdout/string-literal, `core.net_write(2)` stderr fd, allocator
success/failure executable, and raw memory bounds plus raw pointer-slot
base/offset executables.
`linux-x32` has self-host time, bounded two-spawn actors/task/task-group, single-spawn
typed-task/staged typed-task/typed task-group
runtime build evidence plus its own `fs_exists` filesystem runtime
smoke, x32 filesystem+scheduler composition smoke, current `core.net`
networking runtime smokes, and no-runtime executable stdout/string-literal plus
`core.net_write(2)` stderr fd plus allocator success/failure executable, raw
memory bounds executable, and raw pointer-slot base/offset executables.
x86/x64/x32 ABI
reports now build canonical pointer plus `c_int`/`c_uint` `@export` FFI object smokes, and
`linux-x64` has filesystem+scheduler composition and networking runtime
regression smokes. Multi-spawn,
surface, distributed actor, full allocator/free parity, panic, and syscall/stdlib parity remain
unpromoted; x86/x32 Surface and distributed-actor calls are covered by explicit
ABI-report target-aware diagnostics rather than production runtime support.
x86/x32 staged typed-task and typed task-group composition
remain build-only/host-probed evidence. They may run source/test slices only on a host that can
execute the
exact target ABI, and unsupported surfaces must emit target-aware diagnostics
with no output artifact.

**Pending on both 32-bit targets:** scoped island/free executable ABI smoke and
the actor-state self-host runtime smoke. Neither is a 32-bit defect.

`island_new` is refused on *every* target, linux-x64 included:
`islandv2.ValidateCodegenTarget` returns `ISLANDV2001` until the exact TD-004-I
physical binding is active, and V1-042 owns the linux-x64 owner-arena mapping that
has to land first. The release validator asks x86 and x32 for evidence that
linux-x64 is not required to supply, so this entry is mis-scoped in the validator
as much as it is unbuilt in the backend; fix the capability, then the list.

The actor-state smoke needs the memrt kernel binding, and
`SelectKernelMemrtBindingV1` is linux-x64 only: the Memory provider and the
two-symbol Kernel extension are prebuilt x64 objects. Supplying them for i386 and
x32 is a runtime port, not a compiler repair.

Both names stay in the release validator's required list and are declared as
`--pending` by `scripts/ci/test.sh`. Adding an entry to that list is a promotion
decision; removing one is what finishing the capability looks like.

**CallABI v3 boundary:** hidden Memory lowers on all three Linux native targets.
The owner-token adapter is linux-x64 only, and the `<prefix> owner-token CallABI v3
unsupported diagnostic` ABI check pins that refusal on x86 and x32 so the boundary
cannot widen unnoticed. This paragraph exists because commit `19b623f0` conflated
the two: it gated any function carrying the `mem` effect on the x64 adapter, which
silently removed 23 ABI checks and two atomic checks from each 32-bit target. The
release validator kept demanding them the whole time, but nothing ran it outside a
release rehearsal. `scripts/ci/test.sh` now runs it on every canonical test pass.

## Non-Negotiables

- Do not collapse `linux-x32` into either `linux-x64` or `linux-x86`.
  `linux-x32` uses x86_64 registers, 32-bit pointers/native ints, x32 SysV
  ABI, x32 syscall numbers, and ELFCLASS32/`EM_X86_64`.
- Do not let `linux-x86` borrow x64 assumptions. `linux-x86` is i386 SysV,
  ELFCLASS32/`EM_386`, 32-bit registers/pointers/native ints, cdecl stack
  arguments, caller cleanup, and an i386 syscall bridge.
- Keep `linux-x64` as the regression oracle for source semantics, runtime ABI
  symbols, stdlib behavior, atomics, linking, smoke, and performance. The
  oracle includes filesystem+scheduler composition and scheduler-restriction
  regression smokes so build-only target
  restrictions cannot become linux-x64 behavior.
- A target is not supported until the release validator accepts real runner or
  documented target-runner evidence. Build-only evidence, metadata-only
  reports, docs-only reports, skipped suites, fake runners, and host fallback
  are forbidden.

## Strict Promotion Matrix

- **Layer:** Target model
  - **`linux-x64` baseline:** Supported LP64 SysV AMD64 ELF64
  - **`linux-x86` required state:** i386 SysV ILP32 ELF32 `EM_386`; build-only until gates pass
  - **`linux-x32` required state:** x32 SysV x86_64 ISA with 32-bit ptr/native-int ELF32
    `EM_X86_64`; build-only until gates pass
  - **Promotion gate:** `tetra targets --format=json` plus `validate-targets` and
    `validate-linux-native-targets`

- **Layer:** Byte layout
  - **`linux-x64` baseline:** 64-bit ptr/native-int oracle
  - **`linux-x86` required state:** 32-bit ptr/native-int, i386 alignment, no x64 slot leaks
  - **`linux-x32` required state:** 32-bit ptr/native-int with 64-bit registers, no LP64 collapse
  - **Promotion gate:** target layout tests and fuzz suite

- **Layer:** ABI classifier
  - **`linux-x64` baseline:** SysV AMD64
  - **`linux-x86` required state:** i386 SysV scalar, aggregate, float, varargs, cdecl cleanup
  - **`linux-x32` required state:** x32 SysV scalar, aggregate, varargs, pointer/native C ABI
  - **Promotion gate:** `tetra test --target <target> --abi`

- **Layer:** Linker/object
  - **`linux-x64` baseline:** ELF64 executable/object
  - **`linux-x86` required state:** ELF32 i386 executable/object, absolute i386 relocs where
    required
  - **`linux-x32` required state:** ELF32 x86_64/x32 executable/object, x32 relocs/syscall entry,
    x32 SysV `ctx_switch` object smoke
  - **Promotion gate:** ABI smoke plus object/linker tests

- **Layer:** Runtime startup
  - **`linux-x64` baseline:** production runtime path
  - **`linux-x86` required state:** i386 startup, panic, allocator/free, full time/task/actor
    bridge; current evidence is self-host logical time-only plus bounded two-spawn
    actors/task/task-group, single-spawn typed-task/staged typed-task/typed task-group/actor-state,
    allocator success/failure, raw memory bounds, raw pointer-slot base/offset, and scoped
    island/free executable lowering, `fs_exists`, current `core.net` networking, and
    filesystem+scheduler composition smokes
  - **`linux-x32` required state:** x32 startup and builtin/self-host policy without silent x64
    fallback; current evidence includes self-host time, bounded two-spawn actors/task/task-group,
    single-spawn typed-task/staged typed-task/typed task-group, actor-state, allocator
    success/failure, raw memory bounds, raw pointer-slot base/offset, and scoped island/free
    executable lowering, filesystem, and current `core.net` networking smokes
  - **Promotion gate:** runnable runtime smoke

- **Layer:** Syscall/stdlib
  - **`linux-x64` baseline:** Linux-x64 runtime/stdlib baseline
  - **`linux-x86` required state:** current i386 bridge has `fs_exists`, the full current `core.net`
    runtime ABI, `core.net_write(2)` stderr fd, allocator executable mmap2 plus checked invalid-size
    and post-`mmap` error exit evidence, raw memory bounds executable evidence for `ptr_add` plus
    byte store/load, raw pointer-slot base/offset executable evidence for `store_ptr`/`load_ptr`,
    scoped island/free `munmap`/debug `mprotect` evidence, and filesystem+scheduler composition
    evidence; broader io/fs/runtime composition remains unpromoted
  - **`linux-x32` required state:** current x32 bridge has `fs_exists`, the full current `core.net`
    x32-syscall runtime ABI, `core.net_write(2)` stderr fd, allocator executable x32-syscall mmap
    plus checked invalid-size and post-`mmap` error exit evidence, raw memory bounds executable
    evidence for `ptr_add` plus byte store/load, raw pointer-slot base/offset executable evidence
    for `store_ptr`/`load_ptr`, scoped island/free x32-syscall `munmap`/debug `mprotect` evidence,
    and filesystem+scheduler composition evidence; broader io/fs/runtime composition remains
    unpromoted
  - **Promotion gate:** stdlib smoke matrix

- **Layer:** FFI boundary
  - **`linux-x64` baseline:** verified scalar x64 boundary plus pointer-param and `c_int`/`c_uint`
    `@export` object regression evidence; broader LP64 source target-layout scalars remain gated
  - **`linux-x86` required state:** canonical i386 `ptr`/`rawptr`/`nullable_ptr`/`ref`,
    `c_int`/`c_uint`, and complete ILP32 native/libc scalar object evidence; function-pointer and
    aggregate/float ABI remain gated; wider/float target-layout scalar spellings stay in source
    diagnostics
  - **`linux-x32` required state:** canonical x32 `ptr`/`rawptr`/`nullable_ptr`/`ref`,
    `c_int`/`c_uint`, and complete ILP32 native/libc scalar object evidence; function-pointer
    wrappers remain gated; wider/float target-layout scalar spellings stay in source diagnostics
  - **Promotion gate:** ABI + FFI diagnostics/object reports

- **Layer:** Atomics
  - **`linux-x64` baseline:** 8/16/32/64 and pointer-sized 64-bit oracle
  - **`linux-x86` required state:** 8/16/32 and pointer-sized 32-bit; no false 64-bit lock-free
    claim
  - **`linux-x32` required state:** pointer-sized 32-bit plus fixed `i64` 64-bit operations where
    supported
  - **Promotion gate:** `--atomic-stress`

- **Layer:** Test runner
  - **`linux-x64` baseline:** host-native runnable
  - **`linux-x86` required state:** no host fallback; run only on i386-capable host/runner
  - **`linux-x32` required state:** no host fallback; run only on x32-capable host/runner
  - **Promotion gate:** no-host-fallback diagnostics and real runner report

- **Layer:** Release gate
  - **`linux-x64` baseline:** supported
  - **`linux-x86` required state:** may become supported only after all required reports pass
  - **`linux-x32` required state:** may become supported only after all required reports pass
  - **Promotion gate:** artifact hashes plus Linux native target smoke

## Implementation Workstreams

1. **Docs and truth gates.**
   Keep `docs/spec/runtime_abi.md`, `docs/spec/current_supported_surface.md`,
   `docs/spec/cli_contracts.md`, `compiler/target`, generated manifests, and
   release scripts aligned with the matrix. Do not move x86/x32 out of
   `build_only` until the validator-backed promotion gate passes. Linux native
   target metadata must expose `runtime_status`, `stdlib_status`, `ffi_status`,
   `runner_probe_command`, `release_gate`, and `evidence_artifacts` so partial
   x86/x32 evidence remains machine-checkable rather than hidden in prose.

2. **Shared contracts and per-ABI lowering.**
   Keep shared target-independent contracts for layout, ABI facts, runtime
   symbol requirements, object metadata, stdlib bridge selection, FFI gating,
   and test reports. Keep lowering/backend/linker/syscall/runtime decisions
   per ABI. The target metadata exposes the Linux syscall pack explicitly:
   x64 is x86_64 `syscall`, x86 is i386 `int 0x80`, and x32 is x86_64
   `syscall` with x32 syscall-bit numbering.

3. **Finish `linux-x32`.**
   Complete runtime ABI coverage, builtin/self-host runtime policy,
   filesystem/networking/io/time/task/actor parity where intended, x32
   pointer/native C ABI wrappers, stdlib gates, executable run/test evidence,
   and explicit no-host-fallback diagnostics.

4. **Finish `linux-x86`.**
   Complete i386 codegen parity for the supported IR, broaden the current
   time-only, allocator success/failure executable, raw memory bounds executable,
   raw pointer-slot base/offset executable, scoped island/free executable, and bounded two-spawn
   self-host smokes into runtime startup/allocator/free/panic/time/task/actor/syscall bridge,
   filesystem/networking/stdout/stderr, i386 FFI, aggregate/float ABI, atomic
   contract, and source run/test matrix.

5. **Protect `linux-x64`.**
   Add regression tests that prove x64 keeps LP64/SysV/ELF64/runtime/stdlib
   behavior and does not inherit x86/x32 restrictions.

6. **Release scripts and validators.**
   Keep `scripts/release/post_v0_4/linux-native-targets-smoke.sh`,
   `linux-x86-smoke.sh`, `linux-x32-smoke.sh`,
   `tools/cmd/validate-linux-native-targets`, `validate-targets`, and artifact
   hash validation in the release path.

7. **Final promotion.**
   Only after real evidence passes, update `compiler/target` status and the
   generated docs/feature manifests. The promotion patch must include the
   successful target reports and no-host-fallback behavior for unsupported
   runner environments.

## Required Evidence Commands

```sh
./tetra targets --format=json
go run ./tools/cmd/validate-targets --report <targets.json>
go run ./tools/cmd/validate-artifact-hashes --write --root <report-dir> --out \
  <report-dir>/artifact-hashes.json
go run ./tools/cmd/validate-artifact-hashes --manifest <report-dir>/artifact-hashes.json
go run ./tools/cmd/validate-linux-native-targets --targets <targets.json> --artifact-hashes \
  <report-dir>/artifact-hashes.json --target <triple>:<abi.json>:<atomic.json>:<fuzz.json> \
  --brutal <brutal.json>
./tetra test --target x64 --abi --report=json
./tetra test --target x64 --atomic-stress --report=json
./tetra test --target x64 --fuzz --report=json
./tetra test --target x86 --abi --report=json
./tetra test --target x86 --atomic-stress --report=json
./tetra test --target x86 --fuzz --report=json
./tetra test --target x32 --abi --report=json
./tetra test --target x32 --atomic-stress --report=json
./tetra test --target x32 --fuzz --report=json
./tetra test --all-targets --brutal --format=json
bash scripts/release/post_v0_4/linux-native-targets-smoke.sh --report-dir <dir>
```

The Linux native smoke scripts also write `*-runner.json` reports. On a host
that can execute the target ABI, those are normal `tetra test --format=json`
reports containing the required release runner smokes: `runner arithmetic`,
`runner alloc memory`, `runner filesystem`, `runner stderr fd`, `runner time`,
`runner network socket`, `runner network options`, and `runner task join`. On an unsupported x86/x32
runner host, they must be JSON
diagnostics that include the target, host identity, exact probe command, and
no-host-fallback reason; linux-x64 is not allowed to use a blocked runner
diagnostic. The runner evidence kind must match the same `targets.json`
metadata: passing runner reports require `run_supported: true`, and no-host
diagnostics require `run_supported: false`.

## Done When

- `tetra targets --format=json` truthfully reports `linux-x64`,
  `linux-x86`, and `linux-x32`.
- `linux-x86` and `linux-x32` stay build-only unless every required runtime,
  stdlib, FFI, ABI, atomic, smoke, fuzz, brutal, artifact-hash, and runner gate
  passes.
- Unsupported runner environments produce explicit no-host-fallback diagnostics.
- No docs, feature registry entry, manifest, release note, or script claims
  production support without validator-backed evidence.
