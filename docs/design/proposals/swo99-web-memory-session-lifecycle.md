# SWO-99: Web Memory session end with retained backing — proposal 0

**Non-normative. Keep the provider and CallABI blocked.** Let the Wasm instance own the fixed page
for its lifetime; end only the provider's one-shot allocation session. Preserve the existing
backing-domain `Close` rule and its meaning. This needs a narrow successor rule for instance backing
and logical session accounting, not an exception that lets a backing domain claim it closed while
its page remains.

Source basis: SWO-97's [frozen-source review](drive://captain-tetra-lead/reports/TETR-27.md) and
`4400c33a45eafd29275450533b23bda0db74fcc5` (tree `04980a7065af518ee1fa1a8cda8b26266ce8949b`). The
candidate is real addressable memory 1, module-defined, unshared, unexported, with min=max=1 wasm32
page (65,536 bytes), not the SWO-95 typed-slot class. This proposal does not resolve browser/profile
compatibility or approve that profile.

## What the current ledger can and cannot express

[Memory Core v2](../../spec/memory/memory_core_v2.md) requires actual storage proof from emitted
code and canonical executable owner, budget and lifecycle accounting (lines 27–84). The current
ledger constructor requires the `domain:process` process root without a parent. Its topology
validator requires other non-process rows to have a parent; the available kinds do not include a Web
instance or provider session (`compiler/internal/runtimeabi/memory_domain_ledger.go:42–59,288–317`;
`memory_domain.go:8–17,239–249,307–318`). [Memory Domains
vNext](../../spec/memory/memory_domains_vnext.md), lines 9–45, treats these as target-neutral
accounting terms, not authority to turn a browser, native Root, or a report label into a Web
instance owner.

Ordinary `Allocate` increases current and peak, and `Free` decreases current. The validator requires
`current <= committed <= reserved`; `Close` requires all three to be zero, including when validating
an already closed row (`memory_domain.go:282–297`; `memory_domain_ledger.go:100–161,364–376`). Web
reserve/commit are backed only by combined linear growth today. Decommit, release, trim and
footprint are unsupported ([Memory Core v2](../../spec/memory/memory_core_v2.md), lines 104–118;
`compiler/internal/runtimeabi/memory_backend.go:572–591`). A fixed defined initial page is real
storage but does not execute growth. Charging live bytes to a generic child with zero committed
bytes fails; assigning it 65,536 committed bytes to satisfy the check invents an event and would
still prevent its `Close` after retirement.

- Keep backing ownership with the instance; end a provider session: Preferred. Keep the process-root
  **topology** as a target-neutral aggregate in a separate ledger per instance, subject to explicit
  authority for this scope. Keep the generic backing-domain `Close` invariant unchanged. The session
  is a typed activation attached to the backing owner inside the same canonical executable
  accounting state, not a second `MemoryDomain` pretending to own or commit the page.
- Add a target-scoped backing-domain `Close` that accepts retained bytes: Reject for this slice. It
  equates ending one allocator authority with ending the owner of storage that still exists. A
  separate closed-but-retained owner state would still need distinct backing and accounting rules,
  without making the ordinary terminal evidence stronger.

The smallest successor must admit an instance-scoped private backing owner under the existing root
shape, backed by typed instance identity and lifetime rather than the literal root name. It must
allow an explicitly verified fixed initial/retained extent and a subordinate logical session with
its own capacity and conservation checks, independent of backend event fields. The session-end
transition checks zero live allocations, records revocation and **does not call** `DomainEventClose`
on the backing. This is the scoped change needed to express both lifetimes; existing kind,
byte-ordering and close rules continue for existing rows. No new backend close/release operation,
experimental report ledger, or blanket exception for nonzero committed bytes. If Memory authority
cannot admit this representation without weakening `Close`, the candidate stays blocked; no terminal
owner credit is available on return or collection.

## Proposed owner, budget and ordinary terminal rule

**Instance backing.** Engine instantiation of the reviewed image creates the page; it does not grant
an allocator binding. The in-image Memory provider establishes the canonical backing record for the
actual fresh instance and owns it for that instance. The record names the pinned profile,
module-defined memory index 1 and its observed one-page extent. It records initial extent
`E = 65,536` bytes and retained extent `E` while the live instance holds it, including after session
end. Count it once at the instance, never as a child reservation. The public memory 0 and heap
cursor are outside this owner and unchanged. Provider code and private control state alone govern
the page; no backing or ownership comes from browser/JS, public heap, native identity, or legacy
Memory.

**Session.** The provider exclusively claims its one activation, validates the fixed backing, and
opens a typed session and allocator record against that exact owner and current generation. The
session does not own the page and cannot outlive the activation. For the first provider-only slice,
admit a 4,096-byte, 16-byte-aligned allocation window `[4096,8192)` inside memory 1 and set session
budget `B = 4096` bytes. No growth, reuse, transfer, app allocation, host call, or hidden Memory
argument. The ordinary exercise allocates one 32-byte span at `[4096,4128)` through the live
allocator. Charge the actual granted span, including any allocator rounding; here the grant and
request are both 32. Bind the record to owner, session generation, byte offset and length. Perform a
nonzero byte-addressed write and read through that record against memory 1, then explicitly retire
it once. Clearing the used range is an ordinary write, not a backend operation or secure-erasure
receipt.

| Session | Live bytes | Peak live bytes | Total granted / retired | Retained instance extent |
| --- | ---: | ---: | ---: | ---: |
| Open | 0 | 0 | 0 / 0 | 65,536 |
| Allocate and use | 32 | 32 | 32 / 0 | 65,536 |
| Retire, then end session | 0 | 32 | 32 / 32 | 65,536 |

Maintain `0 <= live <= peak <= B <= window <= E` and `granted = live + retired`; live is the sum of
the extents still in live allocation records, not bytes inferred from a scalar return. Record one
allocation and one retirement; a span's charge moves from live to retired without changing admitted
bytes. Only after the provider observes zero live records and bytes and reconciles the final
counters may it revoke the session's allocator authority, seal the terminal record and return the
scalar. No session can be reopened. The instance backing record remains retained. The same canonical
executable state drives admission and evidence; facts/reports project actual ledger transitions and
emitted span use, never fabricate storage or drive decisions.

**Evidence classes.** Initial/retained extent is an observed Wasm addressable extent, not engine
allocation size or host footprint. Current/peak/retired above are logical span charges and are not
backend counters. Neither page definition, span allocation, clearing, retirement, nor session end
emits reserve, commit, decommit, release, trim, or footprint evidence for memory 1. Absent backend
observations are not measurements of zero. Ordinary Web grow rows elsewhere remain unchanged.

**Abandonment.** A trap or engine termination can skip retirement and explicit revocation. Unwinding
on trap ends the activation and the already claimed one-shot route does not reopen, but residual
records and bytes may remain. Discard the instance without a session-success or owner-close receipt.
No zero-live, clearing, decommit, release, RSS or reclamation credit follows from abandonment or
eventual collection.

## Later ordinary-path evidence only

First independently review the successor rule, pin the exact provider implementation, and separately
admit the real Chromium profile. Use one pinned final provider-only Wasm and loader artifact set for
two fresh concrete instances in one protected evidence attempt:

1. Independently decode the final bytes and bind their digests to the provider/profile. Show memory
   0 and public exports unchanged, defined private memory 1 with min=max=1, and the exact private
   byte operations against 1. Map session open, span allocation, write/read, retirement and session
   end to final instruction locations. No loader-provisioned memory, diagnostic exports or source
   CallABI.
2. On those exact bytes, a separately reviewed read-only observer sees the ordinary lifecycle once
   per distinct fresh instance. Each begins with its own one-page extent and zero live bytes. A's
   normal session end retains its page while B remains fresh; B then independently shows the same
   state transitions, real payload write/read, explicit retirement, zero live credit and revocation
   before return. Observe memory 1 still one page from instance evidence after each session result,
   not from engine GC assumptions. Bind observer, browser build/configuration and observations to
   the same artifact hashes and decoded locations. A scalar result alone does not establish any of
   this.

This is a prerequisite for later provider-only review, not an approval or a compatibility result. No
implementation, publication, V171, ordinary Web/Surface behavior, SWO-93/95, or SWO-48 acceptance
changes.
