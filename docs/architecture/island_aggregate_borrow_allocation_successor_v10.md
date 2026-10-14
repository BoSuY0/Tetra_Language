# Island allocation through a borrowed struct successor v10

## Authority and predecessors

The Wave 10 user request extends the proved borrowed-Island product to
aggregate roots where the compiler can prove the exact owner. Its predecessors
are `island_borrowed_allocation_successor_v1.md`,
`island_auto_closed_product_successor_v1.md`, `island_runtime_v1.md`, and
`memory_runtime_default_selection_successor_v1.md` in this directory.
Their capability, release, physical ABI and trust checks remain in force.

## Checked field rule

On a selected linux-x64 v2 build, a borrowed struct parameter can provide the
first operand of `core.island_make_u8`, `core.island_make_u16`,
`core.island_make_i32` or `core.island_make_bool`. The operand must resolve to
one exact Island field through an ordered path of checked struct fields.
The checker must match the borrowed parameter, its region, the field types
and the resource provenance. A local alias must resolve to that same field.
An optional, enum, indexed collection or unresolved field path grants no
permission through this rule.

Allocation borrows the field's existing Island. It does not create a new
Island owner, consume the parameter, replace the field, reset it or release it.
The result retains the exact field's owner and region through the existing
checked return summary. A caller can use a returned view only while that
Island remains live. Dropping or replacing that Island invalidates its views.
A view cannot escape as independently owned storage or outlive its owner.
Sibling fields do not supply release authority for this view.

Every Island birth is released exactly once on each non-fatal path. The
existing whole-process fatal teardown rule remains unchanged. There is no
new runtime borrow count, provider, source handle, frontend field or release
ABI. Unproved paths retain their check-time refusal and later validators.

Source-only checks retain their current options. The default executable
policy can select this v2 admission under the default-selection predecessor.
The previous Auto classifier admits only its existing closed source vocabulary
and still requires the complete ownership and physical proof. Source outside
that product keeps `ISLANDV2001` or its earlier, stronger diagnostic.

## Identity calls and physical proof

A checked non-consuming identity function can return a bare Island or an
unguarded struct of Islands and scalar fields. The result aliases the original
capabilities. It creates no Island birth and does not move a release claim.
Dropping either name invalidates every alias and releases each original birth
once. A checked identity must return its sole parameter unchanged on its only
exit. A guarded or ambiguous identity does not gain this native proof.

The physical copy proof checks the exact callee, source operation and derived
CallABI. It follows every predecessor and every stack and local copy. It
permits only the checked identity or the closed borrowed allocation body.
Unknown calls, local-address escapes, changed slots, changed predicates and
changed provenance cannot authorize a release.

The borrowed struct entry proof first supports one borrowed struct parameter,
one allocation return and an optional immutable handle alias. Its private plan
authority binds the source field path, checked offsets, parameter layout,
allocation site and complete CallABI. The physical validator repeats that
proof before it recognizes an incoming borrowed capability. A serialized row
or a changed row grants no authority. This entry has no owner release claim.
Other aggregate-root borrowed allocation bodies remain refused until their
entry and physical proof is complete.

The initial borrowed struct entry requires a positive literal allocation length
and no function budget clause. The validator checks the complete linear physical
body, including the unchanged parameter, exact allocation operand and returned
view. It rejects an inserted release, reset, call, branch or alternate return.

## Flat carriers of Island views

A selected v2 function can return a flat struct whose slice fields are all
new views allocated into its non-consuming Island parameters. The checked
contract classifies this result as borrowed even when the source return uses
the default ownership spelling. This narrow projection requires one immutable
allocation local per field, one direct struct return, an exact field-to-parameter
region map and no heap allocation, release or owner transfer. A returned slice
field has no heap release descriptor or separate owner token.

The caller keeps each field tied to its original Island. Fields from different
Islands keep separate owner summaries. Scoped callers keep the existing lexical
finalizers and erase dead view copies before each owner release. The new scoped
materialization branch permits no heap birth or owner transfer. Owned, mixed,
guarded and ambiguous carriers retain their earlier proof boundary.

## Acceptance

Check direct, nested, generic and aliased struct field operands. Refuse wrong
regions, wrong fields, missing resource ancestry, consumption, reset and view
escape. Compile accepted source on the authenticated real provider. Trace
exactly one release per birth and no live owner at normal exit. Compare fresh
process RSS for at least 1000 and 2000 iterations under the 1,600,000 KiB cap.
