# Owned String aggregate successor v10

## Predecessors and selection

This extends `owned_string_aggregate_successor_v8.md` and v7 in this directory,
`../ownership_v1.md`, `memory_core_v2.md`, and
`../../contracts/memory/memrt-lifecycle-binding.v1.json`. It also depends on
`../../architecture/global_owned_fixed_array_successor_v8.md` and
`../../architecture/memory_runtime_default_selection_successor_v1.md`.

The construction requires the selected explicit-v2 checker fact on linux-x64.
The approved default selector can choose that same complete v2 route. A forced
legacy build retains its predecessor. This version changes no frontend wire
field, provider ABI, allocation rule, or function value slot count.

## Fixed String arrays in a closed source world

`[N]String` uses collection value/token/live records. Before creating that private
representation, the compiler checks the original positive constant length at
each initializer, argument, field construction, assignment, move and return.
`core.collection_new<String>(N)` must use the exact literal length. An arbitrary
slice cannot become a fixed array. Arrays of different lengths cannot mix.

The checked source can move an array, return it, consume it, borrow it, and put
String elements through an inout parameter. A struct field can hold an array in
a frame. A source module can construct arrays and pass them through direct calls
to another source module. String replacement uses the predecessor collection
record release walk. Normal cleanup drops each live element and its backing once.

An entry-module array global uses the process-root construction. Source types
and source files remain unchanged. The private checked copy uses slice-shaped
records after the length proof. The source array header remains immutable.

Interface-only transport, raw exports, callbacks, suspension, nested or guarded
array records, non-entry globals and generic array type arguments retain source
refusals. Returned or consumed structs with collection fields retain g4's guard.
Explicit aggregate array drop also needs the collection-field release proof;
frame cleanup remains available. This version does not approve an external
fixed-array release ABI or a source coercion from fixed arrays to slices.

## Guarded String frame generations

A direct synchronous frame constructor keeps a separate String token for each
live leaf. Replacing an optional String field first creates a named new String.
After that birth succeeds, it releases the previous leaf and installs the new
value, token and present tag. The named construction avoids a second cleanup of
the compiler's overwrite scratch. Assigning `none` retires the live leaf before
installing an empty header. It creates no token.

A whole guarded struct move copies its header and transfers each live String
leaf once. The proof requires the exact String descriptor, one token per leaf,
matching source and target allocation identities, and the correct output ordinal.
Optional field injection has a separate header output and payload output. Its
checked payload base equals the header base; their slot counts are two and three.
The predecessor validators still check every transfer, birth and release.

A new lexical loop iteration can create a new owner in the same field storage.
The alias proof distinguishes that header from the previous scratch. It requires
an exact earlier producer in the same block for a different owner group. It keeps
exact scratch reads and saved views. D2 remains in force: a saved view keeps its
original owner identity and cannot be read after that owner is released.

Explicit struct drop records each currently owned String leaf in the existing
checked aggregate-drop map. An empty guarded frame records an empty list.
Called guarded roots and parameter roots retain their separate token/flag
writeback refusal. Other resources and unproved pointer retention do not enter
the String frame proof. Parameter and returned guarded aggregate ABIs do not
change through this local materialization extension.

In a loop, reading a compound optional aggregate after installing `none` still
needs its multi-slot empty-generation alias proof. Until that proof exists,
`none` must be the final use of that frame value. Bare `String?` and optional
String field empty generations keep their exact predecessor or v10 proofs.

## Eager nested throwing String expressions

A synchronous eager expression can create typed private locals in source order.
Each local takes the ordinary checker, release descriptor and lifetime proof.
Earlier owners remain live until later required births succeed. An overwrite
does not retire its previous owner until the completed RHS can commit.

This construction supports throwing String births in consume arguments, nested
producer arguments, arithmetic, field reads and String constructors. Effectful
scalar siblings are evaluated in their original order. Generated owners follow
their lexical frame or loop scope. A scalar borrow call with one eligible fresh
String stays attached to the predecessor statement-temporary machinery; it
releases that temporary after the statement and on its error edge.

Short-circuit expressions, catch or match expressions, loop conditions, range
expressions, suspension and String inout transactions need separate local proofs.
They keep precise source refusals. Staged errors with release authority also
retain their error ABI refusal. A consuming throwing String producer that lacks
the materialized caller frame contract remains refused at check time.

A `try` returning `String?` is distinct from a `try` returning bare String that
must be injected into an optional. A checked borrowed String result creates no
owner. Its try edge carries the existing borrowed result contract and propagates
the error without inventing a release descriptor. Interface projection recognizes
canonical `str` and `str?` spellings under the predecessor borrowed-authority
proof. Consumed and frame-born sources do not become borrowed through provenance.

## Evidence and retained outcome

`n18_optional_string_copy` retains the v7 explicit-v2 outcome: build and exit 0.
The approved default selection can choose that route. The session report records
native source outcomes, physical release balance, zero live owners, fresh-process
RSS at 1,000 and 2,000 iterations, and accepted-default comparisons. The non-async
optional/generic String reduction separates this String construction from async
work. The document does not replace those checks or approve allocator tuning.
