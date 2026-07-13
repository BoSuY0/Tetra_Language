# Memrt Worker TLS Candidate Design

**Scope:** package-private Linux-x64 executable candidate for the frozen
`worker_attach_v2` and `worker_detach_v2` contracts. Production remains the
exact six-symbol v1 provider and rejects partial v2 providers.

## Worker modes

- `current_main`: `existing_tls` must equal `ARCH_GET_FS`. The runtime saves it,
  installs its own TLS with `ARCH_SET_FS`, and restores the saved value before
  the current worker becomes detached.
- `prepare_clone`: `existing_tls` must be zero. It returns a `PREPARED` TLS slot
  and includes that slot in the worker admission count.
- `activate_clone`: `existing_tls` must be the prepared TLS base and the kernel
  FS base must already equal it after `clone(CLONE_SETTLS)`. Only then may the
  slot transition to `ACTIVE`.
- `detach_current` accepts only the active current FS slot.
- `abort_prepared` accepts only a prepared slot.

## Storage and identity

The private root gains an atomic registry lock, monotonically increasing worker
generation, and a lazy arena pointer. The arena is one bounded 4 MiB mapping
with 16,384 non-reused 256-byte slots. Exhaustion returns
`RESOURCE_EXHAUSTED`; there is no fallback or slot reuse before shutdown.

Each slot contains the exact public TLS layout at offsets `0..40`, hidden saved
FS and generation/state fields, and real reserved allocator-shard and telemetry
storage. Range, alignment, self-pointer, and the exact
`slot_index + 1 == generation` relation are validated before state mutation,
making foreign, tampered, stale, and double detach recoverable.

The worker count includes both prepared and active slots. Attach/detach update
the count and generation atomically while holding the registry lock. Shutdown
takes that same lock before closing lifecycle admission; it can unmap the arena
only when the count is zero.

## Failure and evidence

Syscall failures return packed `OS_ERROR` with positive errno detail and leave
no partially attached worker. Native evidence runs only in fresh freestanding
ELF children: it reads `%fs:0..40`, validates main-worker restore, performs a
real `CLONE_SETTLS` prepare/activate/detach flow, checks abort/stale paths and
shutdown `BUSY`, stresses unique generations, and applies bounded timeouts.
