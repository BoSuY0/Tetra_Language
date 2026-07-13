# Memrt Domain Lifecycle Candidate Design

**Scope:** package-private Linux-x64 executable candidate for the frozen
`domain_open_v2` and `domain_close_v2` contracts. Production remains the exact
six-symbol v1 provider and rejects this partial v2 provider.

## Registry and identity

The private memory root uses the atomic worker-registry lock as the shared
lifecycle/domain serialization point. It gains a monotonically increasing
domain-issued counter and a lazy domain-arena pointer. The arena is one bounded
8,392,704-byte mapping: a 4 KiB header followed by 65,536 non-reused 128-byte
domain slots. Exhaustion returns `RESOURCE_EXHAUSTED`; there is no slot reuse or
fallback before shutdown.

For zero-based ordinal `n`, the handle is `(n + 1) << 32 | (n + 2)`. The first
non-root handle is therefore `0x0000000100000002`. Both halves, the issued
bound, slot handle, control epoch, and state are authenticated before a slot is
used. Zero, malformed, future, foreign, and tampered handles are rejected with
stable status codes.

Each slot has the states `UNUSED`, `OPENING`, `OPEN`, `CLOSING`, and `CLOSED`.
Publication occurs only while the shared registry lock is held. Opening fills
parent, an independent parent binding, kind, owner, budget, and zeroed
accounting fields before publishing `OPEN`. Closing first requires the parent
field to match that binding, then validates operation pins, live blocks/bytes,
remote pending, children, parent accounting, root accounting, and page
accounting before it publishes `CLOSING` and mutates counts. Any precommit
failure leaves the domain open. A failed page decommit restores `OPEN` before
returning packed `OS_ERROR`.

## Parent and page lifecycle

Opening under a non-root parent requires an authenticated `OPEN` parent and
increments its child count. Every non-root domain increments the root
nonprocess count. Close requires both counts to be nonzero, then decrements
them exactly once. A parent with live children returns `DOMAIN_NOT_EMPTY`.

The arena header holds one retired bit and one open-count byte per 4 KiB slot
page. Once all 32 identities in a page have been issued and its final open
domain closes, the runtime verifies the other 31 slots are `CLOSED`, performs
`MADV_DONTNEED`, decrements accounting, and publishes the retired bit. Exact
retired handles then return `DOMAIN_CLOSED` by consulting the header before
dereferencing the decommitted slot page.

Shutdown takes the same lock, closes admission, requires the root nonprocess
count to be zero, and unmaps the exact domain arena before publishing
`SHUT_DOWN`. A domain-arena `munmap` failure returns the positive errno,
restores `ACTIVE`, retains the arena pointer, and releases the lock. The worker
arena may already have been released; its own lazy remap and monotonic
generation preserve worker identity on retry.

## Candidate boundary and evidence

This packet stores domain budgets and accounting fields but does not implement
allocator charging, ownership moves, telemetry, or remote-free draining. No
remote queue exists in this candidate, so a nonzero `remote_pending` count
fails close with `DOMAIN_NOT_EMPTY`; later allocator integration must drain it
before retrying close. The candidate is deliberately not selectable as a full
v2 provider.

Native evidence runs in fresh freestanding ELF children. It covers nested
parents, closed/future/foreign/tampered handles, retry after tampered parent
metadata, pinned/live/pending rejection, cross-page children, full-page
retirement without stale-page dereference, all 65,536 unique identities,
`mmap`, `madvise`, and shutdown-`munmap` faults, and 100-round concurrent
open/open, close/close, open/shutdown, and close/shutdown races.
