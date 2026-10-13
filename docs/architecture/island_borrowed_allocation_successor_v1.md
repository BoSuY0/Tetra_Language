# Allocation through a borrowed Island successor v1

## Authority and predecessors

The Wave 7 user decision permits allocation into a caller's Island through a
borrowed Island handle. This successor extends the compiler admission boundary
of `docs/architecture/island_runtime_v1.md`, section 5, and preserves its
capability, provider, operation-gate and release contracts. It also preserves
`docs/architecture/island_auto_closed_product_successor_v1.md` and V105 in
`docs/architecture/memory_production_evidence_successor_v1.md`.

## Selected source rule

On explicit `--memory-runtime-v2` for linux-x64, the first argument of
`core.island_make_u8`, `core.island_make_u16`, `core.island_make_i32` and
`core.island_make_bool` may be a checked borrow of a bare Island local or
parameter. Allocation borrows the current capability for that operation.
It does not consume, replace, reset or release the caller's Island.

The slice result retains the exact Island's checked region. It may be used
locally or returned through a checked `borrow` return tied to that parameter.
It cannot become an independently owned heap slice, outlive its Island,
escape into an unrelated owner, or be read after the Island is consumed.
An explicit content copy may create a separate heap owner under the existing
copy contract. It does not extend the original view's lifetime.
Releasing the Island reclaims all its allocations exactly once. No slice
release creates a second owner. Borrowed handles cannot authorize reset,
drop, transfer, an inout call or a non-borrow escape.

This admission is limited to a bare Island root with a proven borrow region.
Unproven aggregate-root borrows and unrelated operations keep their precise
check-time refusals. The unsafe and effect requirements remain unchanged.
The intrinsic result-region rule and physical ABI remain unchanged. There
is no new provider, runtime borrow count, frontend field or source capability.

The default lane does not acquire this new admission. Its exact existing
earlier source refusals remain unchanged. Auto still selects only the proven
closed product under D1; source outside that product retains `ISLANDV2001`
unless an earlier, stronger source refusal applies. No failed proof may fall
back to another native route.

## Acceptance

Compile source on the authenticated real provider. Test all four element
types, direct and aliased borrowed operands, caller use of returned views,
and release of the original owner. Trace every birth and exactly one release,
with no live owner at normal exit. Run at least 1000 iterations in a fresh
process under the 1,600,000 KiB cap and compare steady-state RSS checkpoints.
Keep negative tests for owner consumption and every view escape boundary.
The normal profile must have flat steady-state RSS. The predecessor's bounded
debug retention remains unchanged; retained mappings must drain at teardown.
