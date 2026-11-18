# Memory Runtime v2 foreign TLS boundary successor v1

Status: `PROPOSED_REFUSAL_CONTRACT`.

This document gives no implementation authority. It records the proof that is
missing from the current provider and the exact minimum contract for a future
successor. Until that successor has separate approval, implementation, trust
construction, and native evidence, Memory Runtime v2 must refuse in-process
foreign TLS calls.

## 1. Predecessors and current authority

This proposal names these predecessors:

- `docs/architecture/execution_kernel_v1.md`;
- `docs/architecture/execution_kernel_memrt_binding_v1.md`;
- `docs/architecture/memory_runtime_default_selection_successor_v2.md`;
- `docs/architecture/surface_host_capability_bootstrap_v1.md`;
- `docs/architecture/surface_host_authority_successor_v1.md`.

The first predecessor forbids an in-process libc, Wayland, Vulkan, or other
host-TLS call while memrt `%fs` is active. It also forbids a temporary FS-base
swap. It assigns GPU submission to a separate bounded Surface Host process.
The binding predecessor makes `%fs` the active Memory worker identity and
requires `%fs:0`, `%fs:16`, `%fs:32`, `r15`, the worker binding, and the route
generation to agree.

The combined entry captures the inherited FS base and gives it to main-worker
attach. Memory Runtime v2 retains that value for terminal detach. This is not a
scoped foreign-call boundary. Helper workers start without loader-created TLS.
Copying the main thread's FS base to a helper would alias per-thread loader
state and is forbidden.

The compiler-owned Vulkan object imports `libvulkan.so.1` and driver entry
points. Those calls can use loader TLS, libc TLS, lazy binding, and
driver-created threads. The current provider has no state machine, syscall
authority, callback exclusion, unwind rule, helper TLS construction, or native
evidence for such a call while Memory worker state is active.

Therefore the existing provider cannot admit this boundary. The compiler must
retain its check-time refusal for these calls when explicit Memory Runtime v2
is selected:

```text
core.surface_v2_vulkan_abi_version
core.surface_v2_vulkan_probe
core.surface_v2_vulkan_device_create
core.surface_v2_vulkan_device_destroy
core.surface_v2_vulkan_submit_empty
core.surface_v2_vulkan_shader_probe
core.surface_v2_vulkan_compute_probe
core.surface_v2_vulkan_fill_bgra
core.surface_v2_vulkan_fill_bgra_batch
core.surface_v2_vulkan_stats
```

Auto selection can discard the refused private candidate and start the existing
fresh previous-default transaction. Fallback success is not proof for Memory
Runtime v2.

The previous-default dynamic main retains normal loader TLS. If its compiled
object closure references the Execution Kernel, the existing closed provider
selector can supply Memory-attached helper workers without attaching the main
thread. Those helpers cannot make the foreign call. This separation is why the
previous-default route can remain valid while explicit Memory Runtime v2 is
refused.

## 2. Existing-authority route

The only route already consistent with Execution Kernel v1 is the separate
Surface Host process. The runtime process keeps memrt `%fs` active and sends a
bounded, copied, offset-only request through the authenticated Host protocol.
The Host receives normal loader TLS and owns all Vulkan calls and driver
threads. No Memory TLS base, worker pointer, route handle, raw Tetra pointer,
or allocator authority crosses the process boundary.

Moving the ten operations to that route still needs the current Surface Host
producer, protocol, trust, lifecycle, and acceptance work. This proposal does
not authorize that work and does not make the current in-process symbols safe.

## 3. Required authority for an in-process alternative

A future in-process design must explicitly supersede the two execution-kernel
predecessors above. It must be a new provider and security authority, not a
local exception to the current checker. It must satisfy every rule in this
section.

### 3.1 Thread set and TLS ownership

1. The manifest fixes the exact set of foreign-capable workers. The minimal
   set is the retained coordinator only.
2. Each foreign-capable worker owns a distinct loader-created foreign TLS base.
   The coordinator can use the inherited base captured before memrt attach.
3. A raw-cloned helper has no foreign TLS authority. It cannot cross the
   boundary unless a successor supplies and proves a distinct loader-supported
   TLS construction for that exact thread.
4. A foreign or driver-created thread has foreign TLS only. It receives no
   `WorkerBindingV1`, Memory TLS slot, physical worker ID, `r15` worker pointer,
   Memory domain, allocator authority, or Tetra dispatch entry.
5. The scheduler pins a crossing call to its authenticated physical worker.
   Migration, work stealing, cancellation, and detach are closed until the
   boundary returns to `MEMRT_ACTIVE`.

### 3.2 Boundary record and state machine

The successor owns one fixed, non-reused boundary record per foreign-capable
worker. Its address is available without reading either TLS domain. The record
contains the worker ID, Memory TLS base, foreign TLS base, Memory TLS
generation, route generation, saved `r15`, call sequence, symbol ordinal,
state, and one authenticated checksum or digest over immutable fields.

The only successful state sequence is:

```text
MEMRT_ACTIVE(g)
  -> FOREIGN_PREPARED(g, sequence, symbol)
  -> FOREIGN_ACTIVE(g, sequence, symbol)
  -> RESTORING_MEMRT(g, sequence, symbol)
  -> MEMRT_ACTIVE(g)
```

Every transition is one complete-word compare-and-exchange with acquire-release
success and acquire failure. Generation and sequence are nonzero and do not
wrap. Nested entry, a repeated sequence, a wrong symbol, a wrong state, or a
transition by another thread is fatal before a foreign call.

### 3.3 Entry protocol

Before the first FS change, a compiler-owned, allocation-free veneer must:

1. prove the callsite and symbol ordinal against the immutable manifest;
2. prove `ARCH_GET_FS == memrt_tls_base`;
3. prove the complete active Memory TLS control word and generation;
4. prove `%fs:0`, `%fs:16`, `%fs:32`, `r15`, `WorkerBindingV1`, and the route;
5. prove the route is open and this worker owns the call publication;
6. prove the boundary record is `MEMRT_ACTIVE` and publish
   `FOREIGN_PREPARED`;
7. block every maskable signal and prove the prior signal mask;
8. disable scheduler migration, cancellation, async unwind, and re-entry;
9. copy all arguments into a bounded call record that contains no retained
   Tetra pointer; and
10. use a raw, manifest-fixed `ARCH_SET_FS` callsite to install only the
    authenticated foreign TLS base.

After the successful FS change, the veneer publishes `FOREIGN_ACTIVE` using
only absolute boundary-record addressing. It must not execute Tetra code, a
Memory operation, a Go operation, a stack protector that uses Memory TLS, a
runtime callback, or a diagnostic that reads `%fs` as Memory state.

### 3.4 Foreign call protocol

The veneer can call one manifest-fixed imported symbol with one fixed SysV ABI.
The complete dynamic loader, libc, Vulkan loader, ICD, and dependency closure
must be versioned and digest-pinned before memrt attach. Runtime `dlopen`,
environment-based substitution, an unlisted ICD, and a writable dependency are
refusals.

Application allocation callbacks, debug callbacks, user callbacks, `atexit`,
thread-local destructors that call application code, `longjmp`, C++ exceptions,
and unwind across the veneer are forbidden. The selected Vulkan operations
must pass null application callback pointers. A synchronous fault is fatal; it
cannot enter a Tetra or Memory signal handler while foreign TLS is active.

The driver cannot retain a request pointer. Inputs and outputs use bounded
copied buffers owned by the boundary. A driver-created thread can access only
the foreign library's state and manifested OS resources. Its count, stacks,
address space, file descriptors, syscalls, and RSS are charged to explicit
process limits.

### 3.5 Restore protocol

On ordinary return, the veneer must:

1. publish `RESTORING_MEMRT` through the absolute boundary record;
2. use the second raw, manifest-fixed `ARCH_SET_FS` callsite to restore the
   exact saved Memory TLS base;
3. immediately prove `ARCH_GET_FS == memrt_tls_base`;
4. prove `%fs:0`, `%fs:16`, `%fs:32`, `r15`, the full Memory control word,
   Memory generation, binding, route, and physical worker identity;
5. prove the call sequence, symbol, signal mask, and scheduler pin did not
   change;
6. copy the bounded result into Tetra state only after all identity proofs;
7. publish `MEMRT_ACTIVE`; and
8. restore the signal mask and scheduler admission.

An FS syscall error, restore mismatch, changed `r15`, generation mismatch,
route close, unexpected callback, signal delivery, unwind, migration, or
boundary-record mutation is fatal. No error path can continue with foreign FS,
return a normal Tetra value, retry the call, select a fallback allocator, or
detach Memory state.

### 3.6 Syscall and lifecycle authority

The successor seccomp policy permits `ARCH_SET_FS` only at the two exact veneer
instruction pointers, with the exact authenticated Memory or foreign base for
the current record. It denies every other FS mutation. Static instruction
scanning and final executable validation must prove that no other reachable
instruction can change FS or enter the imported symbols.

Shutdown closes new calls, waits for every record to return to
`MEMRT_ACTIVE`, drains all GPU work, joins every driver thread, destroys every
foreign object, runs permitted foreign TLS destructors, and unloads nothing
until no foreign entry remains possible. Memory worker detach occurs only
after this drain. Loader/TLS destruction cannot occur before driver shutdown.

## 4. Required proof and acceptance

Admission needs all of these versioned outputs in one construction:

- a provider ABI and boundary-record layout;
- compiler call lowering and coordinator-affinity proof;
- exact loader, DSO, ICD, and symbol manifests;
- seccomp instruction-pointer and argument authority;
- linker reachability and final-image validation;
- runtime-object trust generation through the existing constructor;
- release trace and lifecycle evidence; and
- negative and fault-injection tests for every state-machine edge.

Native tests must cover wrong Memory and foreign FS bases, every control-word
bit, stale generations, nested entry, wrong thread, migration, signal delivery,
callback, unwind, wrong symbol, wrong seccomp callsite, both FS syscall
failures, driver-thread attempts to enter Memory, restore failure, and shutdown
with a live foreign call. Each failure must occur before unsafe continuation.

Acceptance also requires at least 1,000 successful boundary iterations under
release tracing. Births must equal releases, nothing can remain live at exit,
and exact smaps RSS must stay flat within the existing 1,600,000 KiB cap. The
whole corpus must preserve build result and native exit, stdout, and stderr for
every program built by the comparison CLI. New admission is allowed only for
the rows named by the approved successor.

## 5. Exact current refusal projection

```text
schema=tetra.memory-runtime.foreign-tls-boundary-successor.v1
status=PROPOSED_REFUSAL_CONTRACT
current_provider_in_process_foreign_tls=DENIED
current_kernel_temporary_fs_swap=FORBIDDEN
existing_authority_route=SEPARATE_SURFACE_HOST_PROCESS
captured_pre_attach_fs_scope=TERMINAL_DETACH_ONLY
helper_foreign_tls=ABSENT
fallback_proves_v2=false
implementation_authorized=false
trust_restamp_authorized=false
admission_requires=APPROVED_VERSIONED_SUCCESSOR_AND_COMPLETE_NATIVE_EVIDENCE
```

This projection is a refusal, not a permit. Documentation alone cannot change
the checker, provider, linker, seccomp policy, trust manifests, or release gate.
