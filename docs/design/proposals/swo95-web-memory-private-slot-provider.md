# SWO-95: Web Memory backing and issuer — proposal 0

**Non-normative. Blocked on a Memory contract decision.** Recommend a new `wasm32-web`
provider-private typed-slot class for one fresh, synchronous instance entry. It owns real, bounded
payload storage without changing any public export. It is not an existing Memory class, an
addressable byte allocator, or approval to implement or enable anything. This proposal precedes
CallABI work.

**Basis:** frozen `4400c33a45eafd29275450533b23bda0db74fcc5` (tree
`04980a7065af518ee1fa1a8cda8b26266ce8949b`). SWO-94's independent source review and SWO-93 proposal
0 are design inputs, not authority. SWO-93 describes private transport; this proposal describes the
resource and its owner. Neither substitutes for V171.

## What the frozen source establishes

- **Actual storage, ownership and accounting must agree.** [Memory Core v2 §§ Canonical State, Proof
  Lifecycle, Storage Planning and Domain Accounting](../../spec/memory/memory_core_v2.md) requires
  the canonical checked facts/plan/lowering path, actual emitted storage evidence, typed domains,
  budgets and executable lifecycle accounting (lines 5–84). [Memory Domains
  vNext](../../spec/memory/memory_domains_vnext.md) makes a domain an accounting scope, not proof of
  allocation (lines 9–16). The current ledger has a process root and parent rules, checks
  `current <= committed <= reserved`, and requires those three values to be zero at close
  (`compiler/internal/runtimeabi/memory_domain_ledger.go:42–59,100–161,288–317`;
  `memory_domain.go:239–249,282–297`). Its existing kind list does not include a private Web
  provider root (`memory_domain.go:8–17`). A slot cannot fit this contract by naming its logical
  bytes committed and then claiming they were released.
- **Web backing is not presently private Memory backing.** The normal Web linker defines one
  unshared linear memory, exports it and the mutable heap cursor, and exports the selected entry as
  `tetra_main`. Its bump helper advances that cursor and grows the exported memory; neither it nor
  the generated zero-argument loader call establishes a provider domain, allocator record or
  shutdown
  (`compiler/internal/backend/wasm32_web/codegen.go:473–516,1178–1190,1232–1240,1640–1691`). A Go
  backend ledger/event hook does not supply Web storage or authority
  (`compiler/internal/runtimeabi/memory_backend.go:875–895,995–1039`). The current Web
  reserve/commit evidence is only combined linear growth. Decommit, release, trim and footprint
  remain unsupported ([Memory Core v2](../../spec/memory/memory_core_v2.md), lines 90–118;
  `memory_backend.go:572–591`).
- **Existing binding authority does not transfer.** The active V171 Memory successor specifies
  native Linux-x64 SysV and native entry owners; the language API decision requires an exact
  owner/token and a provider-supplied complete pair, and forbids shared construction and TLS
  substitution ([Memory CallABI
  successor](../../architecture/memory_callabi_raw_bounds_successor_v1.md), lines 40–78; [Memory
  Language API v1](../../architecture/memory_language_api_v1.md), lines 87–102). The Web lowerer
  still refuses hidden Memory or owner-token CallABI v3. Existing scalar Web execution, Surface
  frame leases or a manifest hash do not grant that authority.

**First decision:** Can the canonical Memory contract admit an instance-owned typed-slot domain
whose allocator authority covers only real typed payload cells, with logical occupancy and terminal
retirement kept separate from backend byte reservation/commit/release? Decide the typed owner/root
and ledger rule and evidence vocabulary together; the proposal needs a target-scoped variant of
canonical accounting, not a second report-only model, a borrowed `process` root, or invented backend
events. The general backend vocabulary permits target-equivalent capacity in principle ([Memory
Backend vNext](../../spec/memory/memory_backend_vnext.md), lines 15–42); it does not approve this
class or change the Web matrix. **Recommend accepting that question for independent design review.**
If Memory authority instead requires addressable byte backing for an issuer, stop this plan: first
approve a provider-owned non-shared, non-exported addressable arena and a Web target profile that
can represent it independently of exported memory 0. A subrange of today's public heap is not an
alternative.

## Proposed provider contract

- Backing: One module-defined, mutable, unexported `i64` payload global: 1 cell × 64 bits = 8
  logical payload bytes. It is distinct from the lifecycle, allocator, occupancy and accounting
  globals. No linear address, imported global, shared memory, Wasm GC feature, growth, spill into
  app memory or use of the exported heap/cursor. Only the pinned provider's instructions may touch
  these private indices. Metadata and engine overhead are outside the payload budget; 8 is not their
  measured cost.
- Owner and allocator: One typed private Web provider root per instance, with no parent or
  native/global authority. Its owner is the approved in-image provider in that instance's current
  one-shot activation. One allocator record links to that exact root and covers only this cell. The
  root row carries owner class and full owner generation; the independently checked domain and
  allocator generations have nonzero values within the proposed 62-bit range so a later reviewed
  SWO-93 mapping would not truncate them. Values need not differ across independently instantiated
  copies; actual engine instance and activation scope them.
- Capacity and budget: At most one successful internal `i64` allocation of exactly 8 logical bytes
  per entry. The proof below must exercise one. The slot state goes `unallocated → live → retired`;
  there is no regrant, resize or fallback. The provider owns the only allocation record, typed to
  the cell and bound to the live domain/allocator and allocation generation. No source allocation,
  addressable view, borrow escape, payload or handle export, or cross-instance transfer.

1. **Establish.** The engine instantiates fresh inert globals; it does not issue a binding. The
   compiler-owned zero-argument entry can dispatch to the provider, but the provider alone claims
   the one-shot lifetime before issuance, validates its fixed backing and accounting state,
   initializes the typed domain and allocator rows, and makes them live together. Initialization
   failure never produces live authority. The provider resolves both rows and their relationship
   under the current activation, never from JS, app state, native constants, legacy Memory, or a
   caller's evidence label. A future compiler may consume only the complete result of that provider;
   for provider-only proof there is no hidden call transport.
2. **Allocate, use, retire.** Within the live entry the ordinary provider allocation path validates
   both rows, cell state, requested type and budget before mutation. It grants exclusive use of the
   cell with one live allocation record. A provider operation writes an actual `i64` payload, and a
   later operation reads it from that same cell before retirement; allocation is not a counter-only
   operation. Access and retirement check the same live record and generations. On ordinary
   retirement the provider consumes the record once, clears the payload value, marks the slot
   retired and charges the logical retirement. No remaining use or live credit is allowed. Close
   checks the zero live balance and revokes both authority rows before the scalar returns. It never
   resets app memory or the public cursor.
3. **Account.** The executable provider state holds the logical payload budget, successful request
   bytes, live bytes, peak live bytes and retired bytes. After birth the values are budget 8 and the
   rest zero. Allocation records one request of 8, live 8, peak 8; retirement records 8 retired and
   live 0 with peak still 8. Invariant: `0 <= live <= peak <= 8` and `requested = live + retired`
   for this scope. The receipt reflects the maintained provider state, not a parallel simulation.
   These fields do not populate existing backend reserved/committed/decommitted/released bytes or
   measured footprint. The cell remains part of the instance after retirement.
4. **Abandon on trap.** Posting the one-shot claim before establishing any authority and leaving no
   other entry to provider state means unwinding removes the only live activation. Residual cells
   and rows may remain in the engine, but no subsequent call can use or revive them; discard that
   instance. This establishes inaccessible residual state if the final closed call graph is
   verified. It does **not** establish that retirement ran, counters reached zero, the payload was
   cleared, storage was reclaimed, pages shrank, or backend decommit, release, trim or RSS changed.
   A trapped attempt cannot count as a normal lifecycle proof.

Keep the present `tetra_main: [] → [i32]`, exported memory and heap cursor, and the ordinary Web
route unchanged. The one-shot rule is only for a separately authorized provider-only evidence image,
and later for any independently approved consumer. No new import, diagnostic/authority export, host
provider, secondary module, callback, asynchronous/actor/task service, or Surface dependency. Closed
private access must be verified against exact functions and globals in the final image, not inferred
from a name or a report.

## Prerequisites and ordinary-path evidence

**Order matters.** A separate Memory decision must accept the backing class, root and logical ledger
semantics before a provider implementation can be considered. Independently review the provider
source and exact implementation identity, supported Web artifact profile and read-only observation
method. Before any compiler use of the provider, pin the approved target contract and exact provider
implementation/build inputs through an approved compiler-owned selection path; verify provider,
target and exact linked result, with no env/CLI provider override or fallback. A hash is identity,
not approval. No existing V171 contract, manifest or release status changes, and today's refusal
stays in place during provider-only evidence. Only after that evidence is independently accepted can
a separate SWO-93 implementation review begin.

**One ordinary experiment, two fresh instances, after review.** Use the same exact sealed
provider-only Wasm and loader bytes for instances A and B in one protected real Chromium evidence
attempt. No hidden params, `uses mem` source call, or modified proof implementation. The normal
public entry takes no arguments; it exercises the real provider, writes a designated nonzero `i64`
specimen, reads it back for a scalar check, explicitly retires, then closes. Keep both instance
identities distinct for observation. After A's normal close, B must still be fresh with zero logical
usage until its own first invocation; then B repeats the same lifecycle. Require both independent
witnesses:

- A final-byte decode, bound to exact artifact hashes and the reviewed provider identity, identifies
  the defined typed payload cell apart from control rows, preserves existing exports, proves
  exclusive provider access, and maps the actual birth, allocation, write/read, retirement and close
  blocks. The provider flow has no path through public memory, imported host authority or indirect
  dispatch.
- A read-only browser observation, bound to those exact bytes and decoded block locations, records
  each distinct engine instance, a live domain/allocator relationship, the allocation/write/read,
  explicit once-only retirement and row revocation **before** normal scalar return. Per instance
  observe live `0 → 8 → 0`, peak `8`, one allocation and one retirement, and B's independent fresh
  state. Report logical metrics and observer identities, not authority bits. A scalar output, static
  decode alone, emulated/model provider or fixture-issued pair is insufficient. If the ordinary
  operation and retirement aren't observable on the exact final bytes, the provider is unproven.

No allocation-API, raw-pointer, Memory CallABI, V171, Web/Surface or SWO-48 acceptance follows from
this proposal or from the eventual bounded provider proof. The exact current compiler and release
refusals remain in force.
