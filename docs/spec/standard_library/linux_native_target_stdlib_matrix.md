# Linux Native Target Stdlib Matrix

Status: current for the `v0.4.0` Linux native target-family promotion work.

This matrix is a release-truth companion to
`docs/spec/runtime/runtime_abi.md`. It records current stdlib/runtime capability by target without
promoting `linux-x86` or `linux-x32` beyond available evidence. The same truth boundary is
machine-readable in `tetra targets --format=json`: Linux native entries include `runtime_status`,
`stdlib_status`, `ffi_status`, `runner_probe_command`, `release_gate`, and `evidence_artifacts`,
with x86/x32 remaining `partial_build_only` until the listed release reports prove more. They also
include the syscall pack (`syscall_instruction`, `syscall_numbering`, `syscall_arg_registers`,
`syscall_error_range`) so the i386, x86_64, and x32 syscall boundaries are validated as target
facts.

For `linux-x86` the evidence is the test group `x86` (`scripts/dev/verify run group:x86`). It runs
the case books of `linux-x64` a second time for this target, with the same programs and the same
expected results. A case that needs something of x64 says so in the book, with the reason. "Same
books" below means these runs. They do not promote the target.

- **Surface:** `core.io` stdout write / `core.net_write` fd 2
  - **`linux-x64`:** supported
  - **`linux-x86`:** same books (`library_io`, `samples`, `text_literals`)
  - **`linux-x32`:** partial
  - **Current evidence and boundary:** x32 no-runtime executable slices cover stdout/string data,
    and ABI smokes build target-specific `core.net_write(2)` stderr fd runtime executables; broader
    stdlib I/O remains gated on x32.

- **Surface:** `core.time` logical time
  - **`linux-x64`:** supported
  - **`linux-x86`:** same books (`reactor`, `actors`), in 64-bit nanoseconds
  - **`linux-x32`:** self-host time smoke
  - **Current evidence and boundary:** x86 reads the clocks with the 64-bit system calls, so the
    year 2038 is no limit. x32 uses the self-host runtime path for build-only time evidence.

- **Surface:** `core.memory` allocation/raw memory
  - **`linux-x64`:** supported
  - **`linux-x86`:** same books (`managed`, `heap_threads`, `faults`, `working_set`)
  - **`linux-x32`:** partial
  - **Current evidence and boundary:** x86/x32 no-runtime allocation, raw memory, slice, island, and
    atomic slices are evidence-backed; ABI suites also build target-specific allocator executables
    for `core.alloc_bytes` success plus raw `store_i32`/`load_i32`, checked invalid-size and
    post-`mmap` error `exit(2)` lowering, allocation-header raw memory bounds for `ptr_add` plus
    `store_u8`/`load_u8`, raw pointer-slot base and direct-`ptr_add` offset `store_ptr`/`load_ptr`
    executables, and scoped island/free executables in normal and debug modes using i386
    `mmap2`/`munmap`/`mprotect` through `int 0x80` or x32 syscall-bit `mmap`/`munmap`/`mprotect`
    through `syscall`. On x86 all threads share one heap behind a lock, and small blocks have no
    short path in machine code: an allocation costs about 30 times as much as on x64. The
    hardware shadow stack and the vector forms of columns (`--cpu`) are x64 only.

- **Surface:** `core.sync` atomics
  - **`linux-x64`:** supported
  - **`linux-x86`:** 8/16/32-bit and pointer-sized; volatile reads and writes also of 64 bits
  - **`linux-x32`:** pointer-sized 32-bit plus fixed-width support
  - **Current evidence and boundary:** Target atomic suites and object fingerprints cover the
    current contract.

- **Surface:** `core.testing` target runner
  - **`linux-x64`:** host-native
  - **`linux-x86`:** host-probed
  - **`linux-x32`:** host-probed
  - **Current evidence and boundary:** Runner reports must be real executions or explicit
    no-host-fallback diagnostics; no host fallback is allowed. Passing Linux native runner reports
    include arithmetic, allocator/raw-memory, filesystem, stderr fd, time, network socket
    open/close, network options, and task-join smoke results for the reported target.

- **Surface:** `core.filesystem`
  - **`linux-x64`:** supported
  - **`linux-x86`:** same books (`library_io`, `descriptors`, `beside`)
  - **`linux-x32`:** `fs_exists` plus scheduler composition smoke
  - **Current evidence and boundary:** x64 has an explicit filesystem+scheduler composition
    regression smoke; x32 appends the target-specific `__tetra_fs_exists` object to its self-host
    scheduler runtime for build/run composition smokes. `lib.sys.linux` takes the call numbers of
    x64 on x86 and translates them. A structure that holds pointers has words of `usize` there.

- **Surface:** `core.net` / `core.networking`
  - **`linux-x64`:** supported
  - **`linux-x86`:** current `core.net` runtime ABI
  - **`linux-x32`:** current `core.net` runtime ABI
  - **Current evidence and boundary:** x64 ABI/release evidence includes real
    socket/nonblocking/close, client/server read/write/recv/send, socket-option, and epoll runtime
    smokes. x86/x32 now build target-specific `__tetra_net_socket_tcp4`,
    bind/connect/listen/accept4, read/recv/write/send, epoll create/control/wait,
    `__tetra_net_set_nonblocking`, `__tetra_net_set_reuseport`, `__tetra_net_set_tcp_nodelay`, and
    `__tetra_net_close` runtime smokes with host-probed runnable client/server and epoll readiness
    evidence when the kernel can execute the target ABI. The books `reactor`, `buffers` and
    `descriptors` run their sockets on x86 too. Broader transport features such as DNS,
    TLS, io_uring, database protocols, and production event-loop abstractions remain unpromoted.

- **Surface:** Actors and tasks
  - **`linux-x64`:** supported
  - **`linux-x86`:** same books (`actors`, `actor_capacity`, `actor_lifetimes`,
    `actor_monitors`), also with several scheduler threads
  - **`linux-x32`:** bounded two-spawn self-host actors/task/task-group slice with actor state,
    typed-task, staged typed-task, and typed task-group smokes
  - **Current evidence and boundary:** x64 has a scheduler-restriction regression smoke for broader
    multi-spawn plus staged typed-task behavior. x32 has self-host actors/task/task-group smokes
    for two spawned actors/tasks, plus typed-task, staged typed-task, typed task-group, and
    actor-state runtime smokes, and keeps the ABI-report diagnostics for actor fanout above 2. The
    address space of x86 ends the 70,000 living actors of the largest case.

- **Surface:** Tetra Surface runtime
  - **`linux-x64`:** linux-x64 only
  - **`linux-x86`:** diagnostic
  - **`linux-x32`:** diagnostic
  - **Current evidence and boundary:** Non-linux-x64 native Surface runtime calls remain
    target-aware diagnostics with ABI-report no-output coverage on x86/x32.

- **Surface:** Distributed actors
  - **`linux-x64`:** supported
  - **`linux-x86`:** the exchange of two nodes in the book `actor_packets`
  - **`linux-x32`:** diagnostic
  - **Current evidence and boundary:** Distributed actor runtime calls remain target-aware
    diagnostics with ABI-report no-output coverage on x32.

- **Surface:** C FFI pointer/function-pointer boundary
  - **`linux-x64`:** scalar, `c_int`/`c_uint`, and pointer object wrappers where verified
  - **`linux-x86`:** same books (`ffi`, `imports`, `foreign_memory`): `extern "C"` calls with 64-bit
    and floating-point values, `repr(C)` records by value, C function pointers, callbacks and
    shared libraries. Tetra objects (`--emit=tobj`) pass only scalars, pointers and `repr(C)`
    records; Strings, lists and owners between such objects are refused
  - **`linux-x32`:** canonical `ptr`/`rawptr`/`nullable_ptr`/`ref`, `c_int`/`c_uint`, and complete
    ILP32 native/libc scalar object smokes; function-pointer spellings diagnostic-only; wider/float
    target-layout scalars stay in source diagnostics
  - **Current evidence and boundary:** Pointer, `rawptr`, `nullable_ptr`, `ref`, `c_int`/`c_uint`,
    and the complete ILP32 native/libc scalar object wrapper set have target ABI evidence;
    function-pointer wrappers still require target ABI evidence on x32 before promotion.

Promotion rule: a cell may move from `diagnostic` or `partial` to `supported` only in the same
change that adds executable or strict object/runner evidence and updates
`validate-linux-native-targets` requirements.
