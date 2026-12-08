# v1 Feature Status Decisions

This document records historical v1 planning decisions for the current v1
planning baseline.

Companion freeze decisions for unresolved TODO 12/13/15 implementation items:
`../plans/v1_scope_freeze_backend_stdlib_ui.md`.

Canonical release scope for the current v0.4.0-to-v1.0.0 plan:
`./flow/v1_scope.md`.

Decision labels used here:

- `implement in v1`: required in the v1 delivery scope.
- `defer post-v1`: explicitly out of v1 scope.
- `block behind prerequisite`: implementation must not start until listed
  prerequisites are complete; status is re-evaluated afterward.

These labels describe the future v1 closure plan only. They do not override the
feature registry: entries still marked `planned`, including
`language.full-v1-guarantees`, remain outside the current stable support claim
until promoted with fresh gate evidence. Entries already current in the
`v0.4.0` manifest, including `ui.metadata-v1` and `wasm.runtime-execution`,
retain their registry-limited scope and do not imply full v1.0 closure.

## Decisions (2026-04-26)

- **Feature:** Closures and callable/function-value surface
  - **Decision:** `split by level`
  - **Notes / prerequisites:** Current support includes the constrained Level 0 callable MVP, the
    v0.4.0 Callable Level 1 production slice, and the v0.4.0 Callable Level 2 `fnptr` slice. Level 1
    includes function-typed local aliases including target-set-backed aliases of function-typed
    parameters, function-typed parameter storage into local struct fields with direct field calls or
    synchronous callback arguments, function-typed parameter storage into enum payloads with direct
    payload calls, mutable local enum reassignment, returned enum propagation, or synchronous
    callback arguments, declared function-typed local initializers, symbol-backed same-module and
    namespace/selective imported public function-typed globals for direct calls, local
    initialization/reassignment, direct callback arguments, non-capturing closure-literal
    function-typed globals, same-module mutable global reassignment with direct calls, synchronous
    callback arguments, function-typed returns, and local or nested local struct-field/enum-payload
    storage/reassignment/returned-aggregate propagation, and inferable same-module/imported
    generic-symbol initializers, function-typed returns including target-set-backed function-typed
    parameter returns, mutable local or nested struct field reassignment, function-typed nested
    struct field initializers, and enum payload initializers or mutable enum-payload reassignments
    from non-capturing generic closure literals or same-module/imported generic function symbols
    whose type parameters are fully inferred from the `fn(...) -> ...` type, callback parameter
    type, global type, return type, target type, field type, or payload type, snapshot copies from
    mutable function-typed locals into immutable aliases, and signature-compatible mutable local
    reassignment among supported symbol-backed function-typed values. Explicitly declared
    function-typed locals may bind captured throwing closure literals when the declared fn signature
    includes the same throws type, dispatch them through try cb(...) inside a compatible throwing
    function, reassign compatible mutable locals, pass them as direct callback arguments, return
    them from function-typed return paths, and store or reassign them in local struct fields or enum
    payloads for direct-try dispatch, including immutable local aliases from those struct fields or
    enum payload bindings. Captured closure literals may initialize function-typed locals when
    captures are local `Int`/`Bool`/`String` values or simple structs without pointer/resource
    fields; up to eight by-value snapshot capture slots may be called directly, aliased from
    let-bound captured `ptr` closure values into function-typed locals, mutable function-typed local
    reassignments, same-module mutable function-typed global snapshot reassignments from direct
    closure literals, let-bound captured `ptr` closure locals, direct function-typed return calls,
    immutable local aliases initialized from those return calls, mutable function-typed locals,
    local/nested struct fields, local enum payloads, whole local structs with function fields
    reassigned from struct literals containing those return calls, or same-module or source-imported
    returned struct enum payloads carrying direct closure literals, or return alias chains that
    return captured closure snapshots with later direct calls, synchronous callback arguments,
    same-module or cross-module function-typed returns, direct callback arguments after cross-module
    returns, mutable local reassignments after cross-module returns, local or cross-module returned
    struct-field or enum-payload storage, or throwing direct-try dispatch through that global,
    direct synchronous callback arguments, local struct fields, or enum payloads, assigned into
    mutable function-typed locals, passed through synchronous callback parameters as function-typed
    locals or direct closure-literal arguments, returned from function-typed return paths as
    function-typed locals or direct closure-literal returns, including multiple known function
    return-path targets from direct symbols, local aliases with mutable-global-target
    classification, captured closure literals, or function-typed parameters propagated through
    direct local calls and synchronous callback arguments across local or imported module
    boundaries, stored in immutable local struct fields or enum payloads, including direct
    closure-literal initializers and multi-target function-return values, and reassigned on
    supported mutable locals, struct fields, or enum payload values, including imported multi-target
    return values. The imported-public throwing global slice also supports local aliases, mutable
    local reassignment, direct callback arguments, local struct-field initializer/reassignment, and
    enum-payload reassignment after signature validation. Actor/task workers that directly dispatch
    through same-module mutable function-typed globals or imported immutable function-typed globals
    whose targets touch mutable globals, pass them as synchronous callback arguments, pass
    same-module/imported symbol-backed callback arguments whose targets touch mutable globals, pass
    same-module/imported direct function-typed return-call callback arguments whose returned targets
    or multi-return target sets touch mutable globals, preserve that classification through
    local/field alias returns and returned struct/enum aggregate fields or payloads across module
    boundaries, directly call function-typed locals/struct fields/enum payloads whose targets touch
    mutable globals, reassign them into function-typed locals or local struct fields/enum payloads,
    store them into local function-typed struct fields/enum payloads, return them from
    function-typed return helpers, or write mutable function-typed globals are classified as
    touching mutable global state and rejected before crossing the boundary. The struct-field and
    enum-payload slices also support non-capturing symbol-backed functions, immutable aliases,
    supported callback arguments, known stable function-typed returns, function-typed parameter
    field and enum-payload initializers backed by known call-site target sets, known struct returns
    carrying stable function-field metadata after local field reassignment and through nested struct
    literal initializers, known returned-struct function-field target sets collected across multiple
    return paths, including mutable-global-target classification, and propagated through direct
    field calls or synchronous callback arguments, known enum returns carrying stable
    function-payload metadata for local bindings and direct match scrutinees, known returned-enum
    payload target sets collected across multiple return paths, including mutable-global-target
    classification, and propagated through synchronous callback arguments, whole-enum local aliases
    preserving function-payload metadata, mutable local enum reassignment from supported
    stable-target constructors, direct closure literals, known function-typed returns, or whole-enum
    aliases with dynamic dispatch over known branch targets, and pattern-bound enum payload
    calls/aliases/callback arguments/returns. Larger safe immutable environments are current under
    `language.full-first-class-callables` via the fixed 4-slot handle for aliases, storage, returns,
    callback passing, cross-module returned values, and generated interface metadata. Mutable
    by-reference capture, pointer/resource capture, thread-boundary callable escape, unsupported
    assignment sources, and dynamic/generic callable polymorphism beyond statically inferred
    function-type surfaces remain diagnostics or future work until ownership/synchronization
    evidence exists.

- **Feature:** Generic and protocol core surface
  - **Decision:** `split static validation from dispatch`
  - **Notes / prerequisites:** Current support covers static monomorphized generic functions, static
    protocol conformance, generic protocol requirement signature checks, and static protocol-bound
    generic validation during monomorphization. This does not promote explicit type arguments,
    generic structs, runtime generic values, calls through generic protocol requirements, witness
    tables, trait objects, runtime protocol values, protocol-bound dynamic dispatch, or
    specialization guarantees.

- **Feature:** Semantic clauses (`noalloc`, `noblock`, `realtime`, `nothrow`)
  - **Decision:** `implement in v1`
  - **Notes / prerequisites:** `nothrow` validation remains static. `noalloc`/`noblock`/`realtime`
    now have phase-1 checker enforcement on resolved direct calls, closure-symbol calls,
    function-typed callback arguments, callback parameters, and target-set-backed function-typed
    values using declared function-type effects when no single concrete callback symbol is
    available; `realtime` requires `noalloc`+`noblock`. Full whole-program/proof-level guarantees
    remain post-v1.

- **Feature:** Budget clauses (`budget`)
  - **Decision:** `implement in v1`
  - **Notes / prerequisites:** Static v1 MVP: `uses budget` plus `budget(<non-negative integer
    constant>)` is checked and lowered to deterministic local guards. Cross-function/runtime-wide
    and distributed budget accounting remains post-v1 in `v1_scope.md`.

- **Feature:** Privacy clauses (checked privacy + consent/privacy types)
  - **Decision:** `implement in v1`
  - **Notes / prerequisites:** Static v1 MVP: privacy clauses, `secret.i32`/`SecretInt`,
    consent-token signatures, and privacy builtins are checked. Cryptographic isolation and
    distributed consent enforcement remain post-v1 in `v1_scope.md`.

- **Feature:** UI syntax (`view`, `state`, binding/events/commands, typed style, accessibility
  metadata)
  - **Decision:** `implement in v1`
  - **Notes / prerequisites:** Scope is the current metadata UI surface in `ui_v0.4.0.md`: checked
    declarations, deterministic UI JSON, web command-dispatch preview artifacts, native shell
    command-dispatch text sidecar, and smoke evidence. The post-v0.4 Linux-x64 desktop runtime
    evidence is tracked separately and does not promote macOS, Windows, browser UI, full
    platform-native widgets, or platform accessibility integration into v1 closure.

## Spec Alignment

- Canonical Flow grammar/source surface is documented in
  [flow_syntax_v1.md](./flow_syntax_v1.md). The previous
  [flow_syntax_mvp.md](./flow_syntax_mvp.md) path is retained only as an alias.
- UI syntax, lowered metadata, web preview artifacts, and native shell sidecars
  are documented in [ui_v0.4.0.md](./ui_v0.4.0.md).
- `unsafe`, capability, privacy, consent, and budget behavior remain as
  documented in [unsafe.md](./unsafe.md), [capabilities.md](./capabilities.md),
  and [effects_capabilities_privacy_v1.md](./effects_capabilities_privacy_v1.md).
  The v1 guarantee is the static checked MVP; runtime-wide/distributed policy
  enforcement remains explicitly post-v1.
