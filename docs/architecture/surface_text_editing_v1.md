# Tetra Surface Text Editing v1

Status: `DECIDED`

Decision ID: `TD-007-T`

Decision authority: `user-delegated autonomous technical adjudication by
GPT-5.6 Sol Ultra`.

This file is the versioned architecture authority for the V1-076 canonical
text editor profile. It is subordinate to TD-007 Surface execution, TD-008
capability/privacy, and the frozen release evidence contracts. On text editing
details it supersedes `docs/spec/surface_text_editing.md`,
`docs/spec/surface_text_pipeline.md`, and `docs/spec/surface_i18n.md`. Those
files remain migration context only.

TD-007-WM is the normative child authority for the compiler-owned Web semantic
mirror, focused EditContext association and Chrome AX action boundary. It
supersedes only the earlier canvas-only/no-editable-descendant projection.
Tetra remains the sole document, selection, focus and layout authority, and no
hidden editor or visual DOM renderer is permitted.

Direct-solution statement: this design specifies a Tetra-owned editor,
Unicode pipeline, shaper, rasterizer, IME transaction engine, history, semantic
tree, clipboard boundary, and bounded storage. Production does not depend on a
native editor, hidden DOM editor, platform text layout, system font discovery,
HarfBuzz, FreeType, ICU, Pango, GTK, Qt, CoreText, DirectWrite, Uniscribe, or a
browser DOM text renderer.

## 1. Decision provenance

The decision was made against branch main, commit
72d0c0f6646b8c0e08b45cac2852f735ffd28a09, tree
300ee930075d23b3bb2ee1b5cfa7aeb5e2dfae9c. The worktree was dirty and contained
concurrent user-owned architecture work. Each anchor below therefore binds the
exact inspected bytes rather than implying a clean-tree source.

The inspected anchors, exact byte counts and SHA-256 values were:

- `docs/architecture/surface_display_list_v1.md`: 21,472 bytes;
  `8fe45dd3fe079d6dca891e2705814a9acaf28995f866dc7bd176041cef2be2ac`.
- `docs/architecture/surface_execution_and_evidence_v1.md`: 95,749 bytes;
  `1c8c264f0631fbfad4c9554a59c656e4ee641074cdedb8b4cbea159daa1191b6`.
- `docs/architecture/surface_web_host_v1.md`: 18,458 bytes;
  `b2ee130be1e563f3e24c4ecee215b83e01f4a751ec866f687e7e42fa3d0109ae`.
- `docs/architecture/security_privacy_v1.md`: 44,737 bytes;
  `3ce71a57246be3d6167dca06dd2738d44be6512a8fa400244eb20aa20c105403`.

Machine-verifiable source digests bind the same anchors:

- `docs/architecture/surface_display_list_v1.md` =
  `dd114867f59288155bb082070cfd97b0330adbe5ee0f3e44e836340fae53b16d`.
- `docs/architecture/surface_execution_and_evidence_v1.md` =
  `8ce7f522d31951cb09d7152d31737f39a3e12bc6c2a13439974b86abcb59d4b7`.
- `docs/architecture/surface_web_host_v1.md` =
  `9e1c98e00d51817dcc1d43240cdc9fa3d038f8625da3eb68d058cac13d20bbea`.
- `docs/architecture/security_privacy_v1.md` =
  `aad873cafc2c8cfc77587a047b18bdaff909b3d20424422c040764931c89236c`.
- `docs/spec/surface_text_editing.md`: 3,512 bytes;
  `fe6a7c4834c1f58ba5c74691f7544ea7f772f4696365562e5a5da3742f8a1494`.
- `docs/spec/surface_text_pipeline.md`: 3,831 bytes;
  `9d0224fa7399053c77adfee1b3ea2606ac839c93f2d16771f57f42f611fe494c`.
- `docs/spec/surface_i18n.md`: 2,598 bytes;
  `093085b563cd894032944262457fad34547ec541e2d0a211ce8c8a1dc216aed6`.
- `lib/core/i18n.tetra`: 10,912 bytes;
  `e01a72c6a1210d62404b8c020273814d8df89577c8d06dd43220ade35709378b`.

`docs/architecture/surface_web_semantic_mirror_v1.md` is the downstream
TD-007-WM consumer. Its bytes are bound by the authority manifest and are not
an input to this upstream TD-007-T contract.
- `lib/core/surface/i18n.tetra`: 7,232 bytes;
  `29b1b8d5bf0073610bc843073aed66d4df895124094606d60fc13aa0c2edf993`.
- `lib/core/surface/text.tetra`: 13,753 bytes;
  `39499bed0183592bf044cae137a9f07f2470c94816a767b9c19254356d3e4375`.
- `lib/core/surface/accessibility.tetra`: 5,574 bytes;
  `50d07b6f77d540af50b0708fa6220cf975c4e07dae63b5feed5f7804eb8632ae`.
- `lib/core/surface/surface.tetra`: 16,030 bytes;
  `4d66c1dde64ff27850105ae2c829fe69933589af16958d80b0b329a47175ead7`.
- `lib/core/widgets/widgets.tetra`: 24,276 bytes;
  `7fea244f38170f42af46ac64d6d36299a924d273197e71500a08f2985f80acb0`.
- `lib/core/widgets/surface_app.tetra`: 5,413 bytes;
  `99107e3543f238907a7abc2fb1476f5e302ca4e7ed6aa1fc6ecec712c7637226`.
- `lib/core/widgets/surface_app_shell.tetra`: 4,101 bytes;
  `c71cf7e0196b9c004a9db21a4c4e2d56c18728749b2a5055246317de3c0482e4`.
- `lib/core/widgets/style.tetra`: 2,804 bytes;
  `dcf1f1ae9d5f9d0d4b53f1d382b92ae33035c6921142526fd01a9a18ca84de3f`.
- `lib/core/block/block.parts/text_state.tetra`: 31,393 bytes;
  `e4a86c7ea99a9c687d470983f97af9ceb8c4aeb95daeea15ee20aa1626acc062`.
- `docs/plans/2026-07-13-tetra-v1-release-state-master-roadmap.md`:
  813,494 bytes;
  `72504f155ef382e1a13c41219d656490858090ba96c47bc8e3ed9cd18cd615b0`.
- `docs/contracts/release/v1-roadmap-task-io.v1.json`: 1,131,926 bytes;
  `3470bf3bc8fa011aac4ef7273ce41a2eb42a9c6fed443135d9ca56cd863355b5`.
- `docs/contracts/release/v1-roadmap-evidence-contracts.v1.json`: 247,113
  bytes;
  `778062de0a6f05ebd367d946f51a9b26970ea5b59cbfa77753e551905736a0f4`.
- `docs/architecture/release_evidence_v1.md`: 30,288 bytes;
  `82cee702ce58532674e23e98f3b086c8a4e0867578d27aee4599318dde156cef`.

The hard upstream contract identities are:

- Surface Display List v1 canonical preimage SHA-256
  5a8e87a89361fb5f80901c7608c90eeb29a6a63fb651b962ed37ff2d5fc1066c;
- Surface Execution descriptor canonical preimage SHA-256
  58ec85cdab3a7c347fc25de04c6ccfbaf12eed085e6a15bf0e74e2f2bccab3a2;
- Surface Web Host v1 canonical preimage SHA-256
  a0c48e644d792e6b97d50917c1c4417336f2db3119a0d9b1231c5af17291536d;
- Surface Web Semantic Mirror v1 canonical preimage SHA-256
  59e910ae30e0e0e577333929e98b39ebda361baf2c6d3e58559ea11a34f31a3c;
- A11-LT1-N100-v1 environment lock self-zero SHA-256
  2895209ad9f8df564be1236bd3306a03c8f465ab944ac4c9bcd9c5ecd14a2309.
- Memory domain-binding canonical preimage SHA-256
  b0a530765d19bc75f220b658c5952c81be54554d9bbda58f7e93595af0bc52f9;
- memrt typed-owner-directory layout SHA-256
  b284953b62534e7bb3c0562e84420b63ec8d6892bbba949eb3d80756a6cdfcb4;
- Memory domain-owner layout SHA-256
  61b543a8915c53d8942166c17ed38aa0bd01aad76005ea0b1ccf6694261e3b49.

The table is historical observed-baseline provenance. V1-076 is expected to
change several inspected implementation files. Such a change invalidates only
evidence that read the old bytes; it does not invalidate this decision.
A successor TD-007-T decision is required only when a hard upstream canonical
contract, the canonical preimage below, an admitted external source, an ABI,
a limit, or a normative semantic or failure rule changes.

## 2. Observed state and problem

The current Surface text state is a caller-owned flat UTF-8 buffer. Its caret
is a byte index, left/right navigation advances by code point, composition is a
small start/preview record, and the compatibility TextBox performs byte-level
editing. The current i18n modules support en-US and uk-UA UI resources, expose
an Arabic-direction constant without full Unicode behavior, and explicitly do
not provide a complete editor pipeline. The current text pipeline is a bounded
Latin/Common primitive shaper. Accessibility is metadata, not a complete
editable-text semantic provider.

That state cannot satisfy V1-076. Byte carets split extended grapheme clusters;
flat replacement has unbounded copying pressure; mixed-direction selection has
no stable affinity; composition cannot roll back an authenticated transaction;
history can retain deleted sensitive bytes indefinitely; and Host or browser
text behavior would create a second, unaudited editor.

The required outcome is one bounded Tetra-owned text model whose committed
generation drives layout, DisplayList glyph runs, IME context, accessibility,
clipboard decisions, undo/redo, and evidence. A local green layout test is not
completion; the full Linux and Web input-to-render-to-semantic flow is the
acceptance boundary.

Affected modules and contracts are `lib/core/surface`, `lib/core/widgets`,
native Wayland Host input, the wasm32 Web Host, compiler Surface lowering,
TD-007 DisplayList/cache/evidence, TD-008 privacy policy, accessibility,
clipboard and V1-076 release evidence. This decision owns text semantics and
does not create another scheduler, renderer, allocator or Host lifecycle.

## 3. Hard constraints

1. Tetra owns every authoritative text byte, selection, composition,
   transaction, layout decision, glyph mapping, history record, and semantic
   event.
2. Hosts copy authenticated protocol records only. They never retain a Tetra
   pointer, mutate a document, segment Unicode, shape, line-break, select,
   undo, or render text.
3. Production uses a Tetra-owned safe bounded OpenType parser, shaper, and
   glyph rasterizer. HarfBuzz and FreeType are offline independent oracle tools
   only and are absent from production link maps and dynamic loads.
4. The only font is the exact packaged DejaVuSans.ttf named in section 9.
   Fontconfig, CSS font fallback, system font enumeration, downloadable fonts,
   and substitute glyph fonts are forbidden.
5. Unicode semantics are derived only from the exact Unicode 17.0 data bundle
   in section 8. ICU and operating-system Unicode tables are forbidden.
6. Every mutable operation reserves all bounded storage and outbound semantic
   queue capacity before publication. Failure before publication leaves the
   committed document, selection, history, and DisplayList generation
   unchanged.
7. All indices at the editor ABI are validated pairs of UTF-8 byte offset and
   extended-grapheme ordinal. Native UTF-16 or UTF-8 offsets exist only in
   copied Host input records and are converted by Tetra.
8. Source text never enters SurfaceDisplayListBundleV1 or the rendering Host.
   Only canonical glyph resources, glyph IDs, advances, offsets, clips, and
   privacy digests cross into TD-007 rendering.
9. No state, cache, queue, history, paragraph, glyph run, or scratch allocation
   is unbounded. There is no allocation fallback after admission.
10. Linux uses the copied Wayland text-input-v3 adapter. Web uses the exact
    compiler-owned TD-007-WM semantic textbox projection and associates one
    window-owned EditContext only with the focused textbox. Capability absence
    fails the target profile; there is no textarea, input, contenteditable,
    offscreen editor, beforeinput-only path or native-control fallback.
11. All secret-bearing retired storage is overwritten, verified zero, and
    released by its Tetra owner. An immutable block still leased to a reader is
    retired but not reused or scrubbed until every reader bit is released.
12. Reserved bytes and bits are zero. Counters, generations, offsets, sizes,
    additions, products, and fixed-point conversions use checked arithmetic.
    Generation exhaustion retires the slot; it never wraps.
13. Text allocations resolve only the authoritative `SURFACE_TEXT` pair in the
    selected process-lifetime `SurfaceDomainOwnerSlotV1`. The caller pair, the
    Runtime handle-2 pair and the same row's `SURFACE_RENDER` pair are invalid
    substitutes and never become persistent Text state.
14. The process text total is the only CAS-governed Text counter. One domain
    coordinator serializes its domain and class counters; no operation claims
    that one CAS atomically updates two distinct words.
15. Host input, IME, accessibility and clipboard boundaries transfer complete
    authenticated copies only. A Host retains neither a Tetra pointer nor a
    Memory domain/authority pair, and cannot mutate a Text counter directly.

## 4. Alternatives and weighted adjudication

Scores are weighted contributions out of 100. Weights are correctness and
Unicode/IME 30, ownership and safety 25, deterministic bounds 20, Linux/Web
portability 10, migration 10, and simplicity 5.

| Alternative | Correct | Owner | Bounds | Port | Migrate | Simple | Total |
|---|---:|---:|---:|---:|---:|---:|---:|
| A. Tetra B+ rope, immutable snapshots, Tetra shaper/raster | 30 | 25 | 20 | 10 | 8 | 3 | 96 |
| B. Tetra piece table with the same external pipeline | 27 | 20 | 16 | 10 | 8 | 4 | 85 |
| C. Tetra flat gap buffer | 24 | 23 | 8 | 10 | 8 | 5 | 78 |
| D. Platform or hidden browser editor as authority | 21 | 0 | 5 | 6 | 2 | 4 | 38 |

Alternative A is selected. The B+ rope gives bounded paragraph-local rebuilds,
stable immutable roots, exact subtree counters, and explicit byte ownership.
A piece table retains original and deleted sensitive stores and requires a
second compaction ownership protocol. A gap buffer makes large middle edits and
snapshots proportional to the full document. A platform editor violates the
ownership, portability, privacy, and no-hidden-editor constraints.

Layout execution was adjudicated independently. Weights are correctness 35,
single ownership 25, boundedness 15, compatibility with frozen TD-001/TD-007
15, performance 5, and implementation cost 5.

| Layout alternative | Correct | Owner | Bounded | Compatible | Perf | Cost | Total |
|---|---:|---:|---:|---:|---:|---:|---:|
| Coordinator-only private build before publish | 35 | 25 | 15 | 15 | 2 | 5 | **97** |
| New Execution Kernel text-layout entry | 33 | 21 | 14 | 0 | 5 | 2 | 75 |
| Text-owned executor or helper pool | 18 | 0 | 8 | 0 | 5 | 3 | 34 |

The coordinator-only design is selected. A new Kernel entry would require a
successor to the frozen three-entry Surface program registry, while a
text-owned executor would create a second scheduler and worker identity.
Layout is a checked finite coordinator transaction driven only by
`layout_start`/`layout_poll`. It builds one private paragraph input/result pair
at a time, retains verified paragraph results, then either publishes one
complete document aggregate or scrubs every child. The v1 profile makes no
parallel-layout claim.

Platform input and accessibility were also adjudicated separately. Weights
are correctness 35, security 20, single authority 20, machine evidence 15,
compatibility 5, and cost 5.

| Platform alternative | Correct | Secure | Authority | Evidence | Compat | Cost | Total |
|---|---:|---:|---:|---:|---:|---:|---:|
| Copied protocols plus Web semantic mirror | 35 | 20 | 20 | 15 | 4 | 3 | **97** |
| Hidden DOM/native editor mirrored into Tetra | 22 | 8 | 0 | 7 | 4 | 4 | 45 |
| Host commits and Tetra reconciles later | 12 | 5 | 0 | 4 | 5 | 5 | 31 |

The copied-protocol/projection design is selected. Linux uses a separately
locked real Sway/wlroots text-input-v3 environment. Web uses one compiler-owned
co-located semantic tree per window and associates the window's sole
EditContext only with its focused textbox. The projection is transactional,
generation-bound and never authoritative. Editable Web accessibility is
enabled only when the exact Chrome accessibility preflight proves the required
tree and action contract; otherwise editor creation returns `UNSUPPORTED`.
That outcome is a deterministic failed evidence gate, not a design choice or a
weaker claim.

## 5. Selected design, invariants and ownership

Each privacy domain has one TextDomainV1. Its UI coordinator is the sole
authoritative-state writer and the sole allocator for editor slots, rope nodes,
4 KiB chunks, history blobs, composition buffers, immutable-layout registry
slots, and accessibility snapshots. There is no layout worker. The coordinator
writes one private `TextLayoutInputV1` and one private
`TextLayoutResultV1` while both are unreachable from published handles.
Editor handles, node handles, chunk handles, snapshot handles, and semantic IDs
are generation-tagged integers. They are never native addresses.

Committed text is stored in a balanced B+ rope. Leaf chunks are 4,096-byte
owned records and are packed only at extended-grapheme boundaries. Internal
fanout is 8 through 16 except for the root. Leaves are packed to 2,048 through
4,096 bytes except the first/last leaf and a leaf containing a single accepted
large grapheme. A mutation rebuilds and resegments every affected paragraph,
then repacks the adjacent leaf interval. The paragraph cap makes that work
bounded and avoids an incomplete local boundary heuristic.

For a text mutation, the coordinator constructs a new root, inverse history
payload, selection, semantic snapshot and exact outbound event reservations in
private staged storage. Its new-document publication has no layout child until
a matching layout transaction succeeds; it cannot retain a layout from the
prior document generation. A layout job later borrows that immutable committed
root, builds its private paragraph children and aggregate, and publishes a
snapshot-only generation with the same document generation. In either case it
constructs one immutable `TextPublishedGenerationV1` that names every accepted
child handle and digest. One release CAS publishes only that aggregate handle.
A reader never follows coordinator-private child slots from a partially built
generation.

For layout publication the coordinator validates every input/result
relationship, document generation, profile/font/privacy digests, nine section
digests, source byte/scalar/grapheme counts, dense paragraph ordinals,
hard-break placement and aggregate totals. Only an accepted result may become
SurfaceDisplayListBundleV1 GLYPH_RUN commands. Stale results are discarded and
charged storage is released; they never update the display or cache.

Every immutable snapshot has four generation-bound reader slots. A slot makes
an exact `FREE -> RESERVED -> CLAIMED -> RELEASED` transition for one declared
consumer identity. The coordinator closes admission before observing every
slot released and reclaiming bytes. The EVIDENCE slot is digest-only and can
never carry a plaintext block handle. Generation exhaustion retires the slot;
there is no bit-mask reuse or same-class duplicate claim.

The Web Host may hold the user agent's required bounded EditContext context
mirror because that is the selected OS text-input protocol. The mirror is
never authoritative. It is generation- and context-digest-bound, receives only coordinator-issued
updateText/updateSelection/updateControlBounds/updateSelectionBounds/
updateCharacterBounds calls, and is cleared on blur, target failure, or
window destruction. Exactly one request may be in flight. After either accept
or reject, the coordinator returns the full canonical mirror and the Host
unconditionally restores text, selection, composition, and bounds before it
admits another browser edit. JavaScript cannot form a speculative edit chain.

### 5.1 Exact paragraph splice and leaf packing

Every edit is one half-open logical replacement `[start,end)`. In the old
root, LF belongs to the paragraph that it terminates; a boundary immediately
after LF belongs to the following paragraph. `start` selects its paragraph
with that rule. `end` selects the paragraph on its right when it is exactly a
paragraph boundary, except at document end. This deliberately includes both
paragraphs when an LF is removed. The affected old byte span begins at the
selected start paragraph's first byte and ends after the selected end
paragraph's terminating LF, or at document end. The coordinator forms the new
span by preserving the old prefix before `start`, inserting the normalized
replacement, and preserving the old suffix after `end`; it then enforces every
document and per-paragraph cap and re-runs Unicode segmentation for every
resulting paragraph in that span.

The base leaf interval is the minimal contiguous old-leaf interval that
contains the affected old span, or the leaf containing the insertion boundary
for an empty span. If a predecessor leaf exists, exactly that one predecessor
is added; if a successor exists, exactly that one successor is added. Their
unchanged grapheme atoms and the unchanged prefix/suffix inside boundary
leaves participate in repacking but are not resegmented. Thus a one-paragraph
edit reads at most that full capped paragraph plus 8,192 adjacent bytes;
an edit spanning paragraphs necessarily reads the replaced span but never an
unaffected nonboundary paragraph. No heuristic byte window is semantic input.

Packing consumes the resulting ordered sequence of complete grapheme atoms.
Let `p[0]=0` and `p[i+1]=p[i]+atom_bytes[i]`. An edge from boundary `i` to
`j` is legal exactly when `i<j`, `p[j]-p[i] <= 4096`, and at least one of:

- the byte count is 2,048..4,096;
- `j=i+1`, so one indivisible accepted grapheme occupies the leaf;
- `i=0` and this interval begins at document byte zero; or
- `j=atom_count` and this interval ends at document end.

The canonical partition is the path from boundary zero to `atom_count` with
the fewest edges. The implementation computes `cost[j] = 1 + min(cost[i])`
over legal predecessors in increasing `j` order. Equal cost chooses the
greatest predecessor boundary `i`; there is no allocator- or hash-dependent
tie. Prefix sums are strictly increasing, so for increasing `j` the normal
predecessors form one sliding contiguous interval
`p[j]-4096 <= p[i] <= p[j]-2048`. Two monotonic cursors add and expire indices.
A deque retains increasing index order and increasing `(cost,-i)` key: adding
an index removes no-better keys from the back, and expiration removes old
indices from the front. Its front is therefore exactly the recurrence minimum
with the required greatest-`i` tie. The singleton and global-first edge are
compared separately; at the final boundary one linear scan of the still
4,096-byte-bounded suffix also admits the global-last edge. This is O(atoms)
time and not a range tree or quadratic reference implementation.

Atom bytes are stored as `u16` because the cap is 4,096; predecessor distance
is also `u16` because one leaf contains at most 4,096 positive-byte atoms.
Cost is retained only in the 4,097-entry sliding ring and fails immediately
once its monotonic minimum exceeds the 512-leaf cap. Exact worst-case
transaction scratch is: atom-length u16 array 2,000,000 bytes; predecessor-
distance u16 array 2,000,002; one 8-byte scalar/property record array
2,097,152; paragraph bytes 262,144; bidi levels 262,144; prefix ring 16,388;
index ring 16,388; cost ring 8,194; deque 8,194; 512 leaf descriptors 8,192;
and digest workspace 65,536. The sum is 6,744,334 bytes, leaving 1,644,274 of
the 8,388,608-byte transaction-scratch cap for fixed headers/alignment; the
arrays are reused between paragraphs and stages and never coexist with a
second copy of staged live/history payload bytes. A generator test compares
the deque and a quadratic recurrence for every fixture up to 4,096 atoms and
random boundary-status combinations. Reconstructing predecessor distances
from the final boundary yields leaf ranges; cap failure precedes allocation.

This rule is why a legal underfilled internal leaf can contain only one
indivisible grapheme: the minimum-edge recurrence would otherwise have joined
or repartitioned it. It also makes adversarial alternating 1-byte and
4,096-byte graphemes deterministic. Packed leaf chunks are emitted left to
right, slack is zeroed, and all scalar/grapheme/LF/paragraph counters and
subtree digests are recomputed from the atom stream rather than adjusted from
untrusted deltas.

### 5.2 Exact copy-on-write B+ splice and reclamation

The private tree splice always has at least one new leaf; an empty document is
one zero-used leaf. It replaces the first old leaf handle in place with the
first new leaf handle, deletes each remaining old leaf at the next ordinal
from left to right, and then inserts remaining new leaves immediately after
the preceding inserted leaf from left to right. After each deletion or
insertion it performs the following complete rebalance before the next
operation:

1. A nonroot internal node with seven children first borrows the rightmost
   child of its left same-parent sibling when that sibling has more than
   eight. Otherwise it borrows the leftmost child of its right same-parent
   sibling when that sibling has more than eight.
2. If neither borrow is legal, it merges into the left sibling when one
   exists; otherwise the right sibling merges into it. Child order is
   preserved. The merged node has at most 16 children. Parent underflow then
   applies the same rule recursively.
3. An insertion that produces 17 children splits after the eighth child: the old
   position is a left node with eight children and a newly allocated right
   node has nine. Its parent receives the right node immediately after the
   left. Overflow recurses. Root overflow creates one new two-child root.
4. An internal root with one child collapses to that child. The root is never
   empty; the zero-byte leaf is retained for an empty document.

Every changed node gets freshly recomputed edge ordinals, prefix counters,
height, maxima and digest before its parent is touched. A shared node is
cloned on its first private write and the staged clone is then mutable only by
the coordinator until publication. Search-path clones are obtained deepest to
root; a borrow/merge clones the left sibling before the right sibling; a split
allocates the new right node before a possible new root. Within any node its
edge records are allocated and written in ascending ordinal. Slots always
come from the lowest free generation-compatible slot, so identical prior state
and edit bytes produce identical allocation and tree-shape traces.

Admission first computes conservative exact maxima for every class used by the
operation. A mutation computes new chunks, leaf records, path/sibling clones,
split nodes, edge records, history blobs, semantic records and scratch; a
layout start separately computes its job, one current input, all possible
retained result blocks, aggregate/lease records and glyph/cache reservations.
The sole domain coordinator preflights its domain/class counters in this fixed
order: live-text chunks; rope/control metadata; inverse-history chunks and
header; composition/IME; layout; a11y; clipboard/Host copies; transaction
scratch. It then reserves the process total through the one process atomic,
and only after success stores the serialized domain/class totals. Unused
classes reserve zero. No pool slot is taken until the whole reservation
transaction succeeds.
Physical staging then follows the operation-specific canonical order described
here and in section 6.4. Digests are computed after zeroing slack. Publication
remains the one aggregate release CAS described above.

On prepublication failure, staged semantic records are canceled, payload
blocks are scrubbed and verified in reverse physical allocation order, then
metadata slots are released; all reserved credits are returned in reverse
class order. After a successful publication, the old aggregate enters a queue
ordered by `(snapshot_generation, publication_handle)`. Once every reader is
released, reclamation walks rope ownership depth-first, children right to left,
with each leaf chunk scrubbed and verified before its leaf record and each
internal node after its children. Shared children only lose one checked
reference and are not scrubbed. History/composition/layout/a11y payload owners
use their own reverse-record order. Freed slot numbers are collected per pool
and returned to its free set in ascending numeric order only after the complete
generation is reclaimed. Reference underflow, duplicate visitation, nonzero
post-scrub bytes, or digest mismatch release-closes the domain as CORRUPT; no
slot or credit is reused.

Golden cases freeze insertion/deletion at bytes 0/2,047/2,048/4,095/4,096,
CRLF normalization, LF removal/insertion, a selection ending exactly after LF,
one 4,096-byte grapheme between small graphemes, two- and three-leaf density
repartition, 7/8/16/17-child borrow/merge/split, recursive root collapse and
growth, history eviction, staged allocation failure at every class boundary,
and reader-delayed retirement. Each case compares bytes, atom offsets, tree
shape, allocation trace, counters, digests and scrub trace.

### 5.3 Authoritative Memory identity

The `Surface` argument identifies one privacy-registry ordinal and digest; it
does not carry an allocation capability. Text open acquire-validates the exact
ACTIVE `SurfaceDomainOwnerSlotV1` at that ordinal, owner handle
`ordinal + 1`, independent row generation, registry handle one and registry
generation equal to `SurfaceRuntimeRootV1.generation`. Through the ACTIVE
`SURFACE_TEXT` typed-owner-directory entry it resolves the row's nonzero
`text_domain` and `text_authority` and verifies that memrt reports the exact
`SURFACE_TEXT` kind, owner handle/generation and 100,663,296-byte budget.

`TextDomainV1` persists only the row ordinal, row owner handle/generation,
Surface-root generation and privacy digest. It does not copy a
`MemoryDomainBindingV1`. Immediately before one allocator operation the UI
coordinator repeats the ACTIVE row and directory validation and places that
row's TEXT pair in stack-local hidden CallABI v3 slots for that call only. The
slots are zeroed before the next event-loop turn. A caller's PROCESS, TASK,
ACTOR, REQUEST or ISLAND pair, Runtime handle 2 and the same row's RENDER pair
are rejected as allocator provenance. Text layout remains coordinator-only and
uses the same TEXT resolution; it creates no Kernel domain, lane, worker TLS or
second allocator.

The fixed 14 Memory owner rows and all 28 RENDER/TEXT pairs are opened eagerly
before a Text editor can exist and remain ACTIVE for the process lifetime.
Closing an editor, the last editor in a privacy domain, a window or a Host
bridge never closes or recycles the pair. Normal Text teardown first closes
logical admission, drains all loans and copied transfers, scrubs and frees
every TEXT-owned allocation, and leaves the authoritative pair ACTIVE. Global
memrt shutdown later closes owner rows 13 through 0, TEXT before RENDER, then
closes Runtime handle 2 and quiesces the typed-owner directory.

## 6. Encoding, handles, and exact ABI

All serialized records are little-endian, use two's-complement integers, and
have the stated alignment. Q26.6 and Q16.16 values are signed checked fixed
point with round-half-away-from-zero. Booleans are u32 zero or one. SHA-256
fields contain raw 32 bytes. No record contains a native pointer, fd, object
reference, variable native enum, or padding with unspecified bytes.

A handle is:

    handle:u64 = generation:u32 << 32 | (slot:u32 + 1)

Zero is null. Slot 0xffffffff is unrepresentable. Generation starts at one.
Destroy increments generation; 0xffffffff exhaustion retires the slot.

### 6.1 TextDocumentHeaderV1

TextDocumentHeaderV1 is 256 bytes, aligned to 64:

| Offset | Field |
|---:|---|
| 0 | abi_version:u32 = 1 |
| 4 | header_bytes:u32 = 256 |
| 8 | control:atomic_u64 |
| 16 | editor_handle:u64 |
| 24 | document_generation:u64 |
| 32 | snapshot_generation:u64 |
| 40 | published_generation_handle:u64 |
| 48 | text_utf8_bytes:u64 |
| 56 | scalar_count:u64 |
| 64 | grapheme_count:u64 |
| 72 | hard_line_count:u64 |
| 80 | paragraph_count:u32 |
| 84 | flags:u32 |
| 88 | anchor_byte:u64 |
| 96 | anchor_grapheme:u64 |
| 104 | focus_byte:u64 |
| 112 | focus_grapheme:u64 |
| 120 | anchor_affinity:u32 |
| 124 | focus_affinity:u32 |
| 128 | history_group_count:u32 |
| 132 | undo_count:u32 |
| 136 | redo_count:u32 |
| 140 | leaf_count:u32 |
| 144 | node_count:u32 |
| 148 | edge_count:u32 |
| 152 | active_ime_handle:u64 |
| 160 | history_payload_bytes:u64 |
| 168 | live_payload_bytes:u64 |
| 176 | content_digest[32] |
| 208 | text_profile_digest[32] |
| 240 | reserved_zero[16] |

Control bits 0..7 are TextEditorStateV1, bits 8..15 are zero, and bits 16..63
are a nonwrapping 48-bit transaction epoch. The state values are EMPTY 0,
READY 1, EDITING 2, COMPOSING 3, PUBLISHING 4, DRAINING 5, CLOSED 6, and
RETIRED 7. No other value is valid. The header field at offset 84 is the sole
flag authority: READ_ONLY bit 0, MULTILINE bit 1, PASSWORD bit 2, and
A11Y_AUTHORIZED bit 3. The handle at 40 names the complete immutable
`TextPublishedGenerationV1`; a root handle alone is never published.

The content digest is SHA-256 over, in order: the 31 ASCII-plus-NUL bytes
`tetra.text.document-content.v1\0`; flags:u32 little-endian from offset 84;
TextProfileV1 digest; privacy descriptor digest; text_utf8_bytes:u64
little-endian; and the exact used payload bytes of every leaf in logical
order, with no leaf-boundary marker or slack. Selection, document/snapshot
generation, allocator identity, slot numbers, tree shape, and history do not
enter the text content digest.
document_generation advances once per committed text mutation;
snapshot_generation advances on every published text, selection, composition,
or accepted-layout state change.
Every `history_id`, `group_id`, `semantic_id`, `transfer_id`, event/request/
reply sequence, focus epoch, IME epoch, document generation, snapshot
generation, context sequence and protocol-object commit count starts at one,
increments by exactly one, and never wraps. Exhaustion release-closes new
admission and retires its owning editor, bridge, object or slot.
hard_line_count is the number of LF scalars and paragraph_count is
hard_line_count plus one, including for the empty document. The domain's
authenticated privacy registry owns the full immutable PrivacyDescriptorV1;
the header digest must resolve to that exact live record.

### 6.2 Rope records

TextRopeNodeV1 is 128 bytes, aligned to 64:

| Offset | Field |
|---:|---|
| 0 | abi_version:u32 = 1 |
| 4 | record_bytes:u32 = 128 |
| 8 | node_handle:u64 |
| 16 | node_generation:u64 |
| 24 | kind:u32, INTERNAL 1 or LEAF 2 |
| 28 | child_count:u32 |
| 32 | first_edge_slot:u32 |
| 36 | height:u16 |
| 38 | flags:u16 |
| 40 | leaf_chunk_handle:u64 |
| 48 | leaf_used_bytes:u32 |
| 52 | subtree_paragraph_count:u32 |
| 56 | subtree_utf8_bytes:u64 |
| 64 | subtree_scalar_count:u64 |
| 72 | subtree_grapheme_count:u64 |
| 80 | subtree_hard_line_count:u64 |
| 88 | max_paragraph_utf8_bytes:u32 |
| 92 | reserved_zero:u32 |
| 96 | subtree_digest[32] |

An INTERNAL node has 8..16 children except a root, which has 2..16 or is a
single LEAF. Its leaf fields are zero. A LEAF has child count and edge slot
zero, a live chunk handle, height zero, and used bytes 1..4,096; the empty
document is represented by one zero-used root leaf. Leaf boundaries are
grapheme boundaries. Node flag ROOT is bit 0; every other bit is zero.

TextRopeEdgeV1 is 64 bytes, aligned to 64:

| Offset | Field |
|---:|---|
| 0 | parent_handle:u64 |
| 8 | child_handle:u64 |
| 16 | prefix_utf8_bytes:u64 |
| 24 | prefix_scalar_count:u64 |
| 32 | prefix_grapheme_count:u64 |
| 40 | prefix_hard_line_count:u64 |
| 48 | ordinal:u32 |
| 52 | reserved_zero:u32 |
| 56 | child_generation:u64 |

Prefixes count preceding siblings and are strictly monotonic when the
corresponding child measure is nonzero. Child generation must equal the handle
generation and node record.

TextChunkV1 is 4,224 bytes, aligned to 64. Its 128-byte header is version:u32
at 0, record_bytes:u32 at 4, chunk_handle:u64 at 8, generation:u64 at 16,
used_bytes:u32 at 24, flags:u32 at 28, next_chunk_handle:u64 at 32,
previous_chunk_handle:u64 at 40, privacy_descriptor_digest[32] at 48,
content_digest[32] at 80, and reserved_zero[16] at 112. Bytes 128..4223 are
the 4,096-byte payload. Flags are LIVE_TEXT 1, HISTORY 2, COMPOSITION 4,
CLIPBOARD 8, STAGED 16, and RETIRED 32. Exactly one of the first four ownership classes may
be present; STAGED and RETIRED are lifecycle modifiers. Live rope chunks have
zero next/previous handles. History and staged blobs use a validated
generation-tagged doubly linked chain. Payload slack is zero and excluded from
content_digest only after its zero value is verified.

TextBlobHeaderV1 is 128 bytes, aligned to 64:

| Offset | Field |
|---:|---|
| 0 | abi_version:u32 = 1 |
| 4 | record_bytes:u32 = 128 |
| 8 | blob_handle:u64 |
| 16 | generation:u64 |
| 24 | first_chunk_handle:u64 |
| 32 | last_chunk_handle:u64 |
| 40 | total_bytes:u64 |
| 48 | chunk_count:u32 |
| 52 | flags:u32 |
| 56 | privacy_descriptor_digest[32] |
| 88 | content_digest[32] |
| 120 | reserved_zero[8] |

Blob flags are HISTORY 1, COMPOSITION 2, CLIPBOARD 4, STAGED 8, and RETIRED
16. Exactly one of the first three classes is present. The chain contains
exactly chunk_count distinct live handles, has reciprocal links, begins/ends
with null outer links, sums to total_bytes, and hashes its used payload bytes
in chain order. History entry blob handles name this record, not a chunk.

### 6.3 Positions and history

TextPositionV1 is 24 bytes: byte_offset:u64, grapheme_ordinal:u64,
affinity:u32, reserved_zero:u32. Affinity is UPSTREAM 1 or DOWNSTREAM 2.
Every accepted pair names the same grapheme boundary in the exact document
generation.

TextSelectionV1 is 64 bytes: generation:u64 at 0; anchor TextPositionV1 at 8;
focus TextPositionV1 at 32; flags:u32 at 56; reserved_zero:u32 at 60. Flags are
RECTANGULAR 1 and USER_INITIATED 2. RECTANGULAR is reserved for a successor and
rejects in v1.

TextHistoryEntryV1 is 256 bytes, aligned to 64:

| Offset | Field |
|---:|---|
| 0 | abi_version:u32 = 1 |
| 4 | record_bytes:u32 = 256 |
| 8 | history_id:u64 |
| 16 | group_id:u64 |
| 24 | before_generation:u64 |
| 32 | after_generation:u64 |
| 40 | kind:u32 |
| 44 | flags:u32 |
| 48 | edit_start_byte:u64 |
| 56 | edit_start_grapheme:u64 |
| 64 | deleted_blob_handle:u64 |
| 72 | deleted_bytes:u64 |
| 80 | inserted_blob_handle:u64 |
| 88 | inserted_bytes:u64 |
| 96 | before_anchor_byte:u64 |
| 104 | before_anchor_grapheme:u64 |
| 112 | before_focus_byte:u64 |
| 120 | before_focus_grapheme:u64 |
| 128 | after_anchor_byte:u64 |
| 136 | after_anchor_grapheme:u64 |
| 144 | after_focus_byte:u64 |
| 152 | after_focus_grapheme:u64 |
| 160 | before_affinity_pair:u32 |
| 164 | after_affinity_pair:u32 |
| 168 | first_event_monotonic_ns:u64 |
| 176 | last_event_monotonic_ns:u64 |
| 184 | transaction_digest[32] |
| 216 | reserved_zero[40] |

Kind is TYPE 1, PASTE 2, CUT 3, DELETE 4, REPLACE 5, or IME_COMMIT 6.
History flag COALESCED is bit 0 and every other bit is zero. Affinity pair
packs anchor in bits 0..7 and focus in bits 8..15; other bits are zero.

### 6.4 Immutable layout snapshot

TextLayoutInputV1 is an immutable 320-byte header followed by one copied
paragraph UTF-8 payload. The complete block is 64-byte aligned:

| Offset | Field |
|---:|---|
| 0 | abi_version:u32 = 1 |
| 4 | total_bytes:u32 |
| 8 | request_generation:u64 |
| 16 | editor_handle:u64 |
| 24 | document_generation:u64 |
| 32 | paragraph_ordinal:u32 |
| 36 | flags:u32 |
| 40 | paragraph_start_byte:u64 |
| 48 | paragraph_utf8_bytes:u32 |
| 52 | available_inline_q26_6:i32 |
| 56 | available_block_q26_6:i32 |
| 60 | font_size_q26_6:i32 |
| 64 | line_height_q26_6:i32 |
| 68 | origin_x_q26_6:i32 |
| 72 | origin_y_q26_6:i32 |
| 76 | device_pixel_ratio:u32 |
| 80 | base_direction:u32 |
| 84 | language_id:u16 |
| 86 | reserved_zero:u16 |
| 88 | tab_spaces:u32 = 4 |
| 92 | utf8_offset:u32 = 320 |
| 96 | utf8_bytes:u32 |
| 100 | reserved_zero:u32 |
| 104 | content_digest[32] |
| 136 | source_document_digest[32] |
| 168 | style_digest[32] |
| 200 | text_profile_digest[32] |
| 232 | font_digest[32] |
| 264 | privacy_descriptor_digest[32] |
| 296 | reserved_zero[24] |

Flags are MULTILINE 1, PASSWORD 2, SOFT_WRAP 4, and BASE_DIRECTION_EXPLICIT 8.
base_direction is AUTO 0, LTR 1, or RTL 2. Device pixel ratio is one or two.
utf8_bytes equals paragraph_utf8_bytes and total_bytes is the 64-byte aligned
sum of 320 and utf8_bytes; alignment tail is zero. content_digest hashes the
complete block with bytes 104..135 zero. The coordinator builds this private
input, consumes it itself, and publishes only the later aggregate generation.

`TextLayoutJobV1` is a private mutable 256-byte, 64-byte-aligned coordinator
record:

| Offset | Field |
|---:|---|
| 0 | abi_version:u32 = 1 |
| 4 | record_bytes:u32 = 256 |
| 8 | control:atomic_u64 |
| 16 | job_handle:u64 |
| 24 | editor_handle:u64 |
| 32 | request_generation:u64 |
| 40 | document_generation:u64 |
| 48 | base_snapshot_generation:u64 |
| 56 | stage:u32 |
| 60 | substage:u32 |
| 64 | paragraph_ordinal:u32 |
| 68 | poll_count:u32 |
| 72 | byte_cursor:u64 |
| 80 | scalar_cursor:u64 |
| 88 | grapheme_cursor:u64 |
| 96 | glyph_cursor:u64 |
| 104 | record_cursor:u64 |
| 112 | stage_work_units:u64 |
| 120 | total_work_units:u64 |
| 128 | current_input_handle:u64 |
| 136 | current_result_handle:u64 |
| 144 | content_digest[32] |
| 176 | privacy_descriptor_digest[32] |
| 208 | text_profile_digest[32] |
| 240 | reserved_zero[16] |

Control state in bits 0..7 is FREE 0, RESERVED 1, ACTIVE 2, READY 3,
CANCELED 4, FAILED 5, or RETIRED 6; bits 8..15 are zero and bits 16..63 are a
nonwrapping job generation. Stages are COPY_VALIDATE 1, SEGMENT 2, BIDI 3,
ITEMIZE 4, GSUB_GPOS 5, LINE_CARET_HIT 6, RASTER 7, PACK_HASH 8, and
VERIFY_PUBLISH 9. `substage` is zero except BIDI, where 1..8 mean X, W, N0,
N1_N2, I, L1, L2 and reorder respectively. The digest covers this record with
bytes 8..15 and 144..175 zero. Control is authenticated by the coordinator
slot generation; every cursor/work-unit update recomputes and verifies the
record digest before a pending result can return.

`layout_start` only validates, freezes the root/spec, reserves worst-case
credits and creates this ACTIVE record; it performs zero semantic stage work.
Each `layout_poll` operates on exactly the current stage and never starts the
next stage in the same call. Its exact maximum is 65,536 UTF-8 bytes for
COPY_VALIDATE; 4,096 scalar rule transitions for SEGMENT or each BIDI
substage; 4,096 graphemes for ITEMIZE; the earlier of 4,096 glyph visits or
16,384 lookup/subtable attempts for GSUB_GPOS; 4,096 grapheme, glyph, caret or
cell records in LINE_CARET_HIT; 65,536 raster units in RASTER; and the earlier
of 65,536 serialized bytes or 4,096 records in PACK_HASH. One raster unit is
exactly one point decode, component edge, quadratic split, terminal chord, or
one coverage sample/edge intersection. VERIFY_PUBLISH validates one complete
header/table/digest set and either publishes or fails in its single poll.

A nonterminal poll advances at least one named cursor/work unit and writes the
updated record before returning pending; otherwise it returns ready or failed.
No wall clock, frame duration, CPU counter, allocation pressure, Host callback
or adaptive batch size changes a quantum. A job admits at most 32,768 polls and
2,147,483,648 total work units. The next unit beyond either cap returns
PROCESS_LIMIT with SNAPSHOT_LIMIT or GLYPH_LIMIT according to the active
stage, cancels all unpublished children and releases the editor loan. Cursors
are monotonic and checkpoint after each completed unit; retry after a pending
return neither repeats a committed unit nor skips one. Cancellation is allowed
between units only.

Paragraphs are processed in ascending ordinal. At most one
TextLayoutInputV1/TextLayoutResultHeaderV1 pair is being built; after its
paragraph result is verified, the job retains its immutable handle privately,
advances the ordinal, zeroes per-paragraph cursors and starts COPY_VALIDATE for
the next paragraph on a later poll. This preserves the 262,144-byte paragraph
request cap without treating one paragraph as a document layout.

TextLayoutResultHeaderV1 is 256 bytes, aligned to 64:

| Offset | Field |
|---:|---|
| 0 | abi_version:u32 = 1 |
| 4 | total_bytes:u32 |
| 8 | snapshot_generation:u64 |
| 16 | editor_handle:u64 |
| 24 | document_generation:u64 |
| 32 | paragraph_ordinal:u32 |
| 36 | flags:u32 |
| 40 | paragraph_start_byte:u64 |
| 48 | paragraph_utf8_bytes:u64 |
| 56 | scalar_count:u64 |
| 64 | grapheme_count:u64 |
| 72 | visual_line_count:u32 |
| 76 | bidi_run_count:u32 |
| 80 | glyph_run_count:u32 |
| 84 | glyph_count:u32 |
| 88 | section_count:u32 |
| 92 | section_table_offset:u32 |
| 96 | content_digest[32] |
| 128 | text_profile_digest[32] |
| 160 | font_digest[32] |
| 192 | privacy_descriptor_digest[32] |
| 224 | source_request_digest[32] |

snapshot_generation equals the accepted request_generation.
source_request_digest equals the verified TextLayoutInputV1 content_digest,
which transitively binds document, style, profile, font, privacy, geometry,
language, direction, and paragraph bytes.

TextSnapshotSectionV1 is 64 bytes: kind:u32, flags:u32, offset:u32, bytes:u32,
count:u32, stride:u32, reserved_zero:u64, digest[32]. Section kinds are UTF8 1,
GRAPHEME_OFFSETS_U32 2, BIDI_LEVELS_U8 3, BIDI_RUNS 4, VISUAL_LINES 5,
GLYPH_RUNS 6, GLYPH_INSTANCES 7, CARET_STOPS 8, and HIT_TEST_CELLS 9. Sections
section_count is nine and section_table_offset is 256. All nine sections are
present once in ascending kind order. The 576-byte table ends at offset 832;
the first section begins at offset 832. Every nonempty section offset is
64-byte aligned, bytes equals the checked product of count and stride, and its
digest covers exactly those bytes. The next section begins at the next
64-byte boundary after the preceding section. A zero-count section has zero
bytes, uses that same next packed offset, and has SHA-256 of the empty byte
string. All inter-section and final alignment bytes are zero; total_bytes is
the 64-byte-aligned end of the ninth section. Offsets are relative to the
snapshot base. content_digest hashes the complete snapshot, including table
and zero padding, with bytes 96..127 zero.

GRAPHEME_OFFSETS_U32 contains paragraph-relative UTF-8 offsets and has
grapheme_count+1 elements. BIDI_LEVELS_U8 has one element per grapheme.
The remaining section strides are exact:

- TextBidiRunV1 is 32 bytes: logical_start_grapheme:u32 at 0,
  grapheme_count:u32 at 4, logical_start_byte:u32 at 8, utf8_bytes:u32 at 12,
  visual_order:u32 at 16, first_glyph_run:u32 at 20, glyph_run_count:u16 at
  24, script_id:u16 at 26, embedding_level:u8 at 28, direction:u8 at 29, and
  flags:u16 at 30.
- TextVisualLineV1 is 48 bytes: start_grapheme:u32 at 0, end_grapheme:u32 at
  4, start_byte:u32 at 8, end_byte:u32 at 12, first_bidi_run:u32 at 16,
  bidi_run_count:u16 at 20, flags:u16 at 22, first_glyph_run:u32 at 24,
  glyph_run_count:u32 at 28, baseline_x_q26_6:i32 at 32,
  baseline_y_q26_6:i32 at 36, advance_q26_6:i32 at 40, and
  block_extent_q26_6:i32 at 44.
- TextGlyphRunV1 is 48 bytes: logical_start_grapheme:u32 at 0,
  grapheme_count:u32 at 4, first_glyph:u32 at 8, glyph_count:u32 at 12,
  first_caret_stop:u32 at 16, caret_stop_count:u32 at 20, script_id:u16 at
  24, language_id:u16 at 26, embedding_level:u8 at 28, direction:u8 at 29,
  flags:u16 at 30, font_size_q26_6:i32 at 32, advance_x_q26_6:i32 at 36,
  advance_y_q26_6:i32 at 40, and baseline_shift_q26_6:i32 at 44.
- TextGlyphInstanceV1 is 24 bytes: font_glyph_id:u32 at 0,
  cluster_grapheme:u32 at 4, advance_x_q26_6:i32 at 8,
  advance_y_q26_6:i32 at 12, offset_x_q26_6:i32 at 16, and
  offset_y_q26_6:i32 at 20.
- TextCaretStopV1 is 32 bytes: grapheme_ordinal:u32 at 0,
  paragraph_byte_offset:u32 at 4, inline_q26_6:i32 at 8, block_q26_6:i32 at
  12, line_index:u32 at 16, visual_order:u32 at 20, embedding_level:u8 at 24,
  affinity:u8 at 25, flags:u16 at 26, and reserved_zero:u32 at 28.
- TextHitTestCellV1 is 24 bytes: x0_q26_6:i32 at 0, x1_q26_6:i32 at 4,
  y0_q26_6:i32 at 8, y1_q26_6:i32 at 12, first_caret_stop:u32 at 16,
  caret_stop_count:u16 at 20, and line_index:u16 at 22.

Script IDs are COMMON 0, INHERITED 1, LATIN 2, GREEK 3, CYRILLIC 4, ARMENIAN
5, HEBREW 6, ARABIC 7, and GEORGIAN 8. Language IDs are UND 0, EN 1, UK 2,
EL 3, HY 4, HE 5, AR 6, and KA 7. Direction is LTR 1 or RTL 2. The coordinator
maps font_glyph_id to TD-007 glyph_resource_id only after accepting this
snapshot; resource IDs are not a text-layout input. Snapshot flags are
BASE_RTL 1, SOFT_WRAP 2, COMPOSITION_OVERLAY 4, and PASSWORD_MASKED 8.
Section and bidi-run flags are zero. Visual-line flags are HARD_BREAK 1,
EMERGENCY_BREAK 2, and LAST_PARAGRAPH_LINE 4. Glyph-run flags are RTL 1,
LIGATURE 2, MARKS 4, COMPOSITION 8, and PASSWORD_MASK 16. Caret-stop flags are
PRIMARY 1 and LIGATURE_DERIVED 2.

After all paragraph results are accepted, the job builds one immutable
`TextLayoutDocumentV1` aggregate with a 320-byte, 64-byte-aligned header:

| Offset | Field |
|---:|---|
| 0 | abi_version:u32 = 1 |
| 4 | total_bytes:u32 |
| 8 | request_generation:u64 |
| 16 | editor_handle:u64 |
| 24 | document_generation:u64 |
| 32 | snapshot_generation:u64 |
| 40 | paragraph_count:u32 |
| 44 | flags:u32 |
| 48 | entry_offset:u32 = 320 |
| 52 | entry_bytes:u32 = 64 |
| 56 | utf8_bytes:u64 |
| 64 | scalar_count:u64 |
| 72 | grapheme_count:u64 |
| 80 | visual_line_count:u32 |
| 84 | bidi_run_count:u32 |
| 88 | glyph_run_count:u32 |
| 92 | glyph_count:u32 |
| 96 | caret_stop_count:u32 |
| 100 | hit_test_cell_count:u32 |
| 104 | reserved_zero:u64 |
| 112 | content_digest[32] |
| 144 | source_document_digest[32] |
| 176 | text_profile_digest[32] |
| 208 | font_digest[32] |
| 240 | privacy_descriptor_digest[32] |
| 272 | reserved_zero[48] |

Exactly `paragraph_count` adjacent `TextLayoutDocumentEntryV1` records follow.
Each is 64 bytes: paragraph_ordinal:u32 at 0, flags:u32 at 4,
paragraph_start_byte:u64 at 8, result_handle:u64 at 16, result_bytes:u32 at
24, visual_line_count:u32 at 28, glyph_run_count:u32 at 32, glyph_count:u32 at
36, caret_stop_count:u32 at 40, hit_test_cell_count:u32 at 44, and the first
16 bytes of the full paragraph-result digest at 48. Flags and aggregate tail
padding are zero. Ordinals are dense from zero, starts are strictly increasing
except the sole empty paragraph starts at zero, and all checked totals equal
the child records. `total_bytes` is the 64-byte-aligned end of the entry array.

The aggregate content digest is SHA-256 over, in order: the 30 ASCII-plus-NUL
bytes `tetra.text.layout-document.v1\0`; exactly `total_bytes` aggregate bytes
with bytes 112..143 zero; and each resolved 32-byte child digest in ordinal
order. Resolving an entry requires exact live handle generation,
editor/document/request/profile/font/privacy identity and digest-prefix match.
`TextPublishedGenerationV1.layout_result_handle` names this aggregate, never a
paragraph result. Its lease owns all child result handles. Publication,
DisplayList generation, hit testing, source `TextLayoutState`, a11y bounds and
evidence use the aggregate totals and generation; no consumer may publish or
mix a partial prefix of paragraph results.

`TextSnapshotLeaseV1` is a mutable 128-byte registry wrapper excluded from the
snapshot digest. It contains control:atomic_u64 at 0, snapshot_handle:u64 at 8,
block_handle:u64 at 16, block_bytes:u32 at 24, reader_slot_count:u32 equal to
four at 28, snapshot_digest[32] at 32, reader_slots_offset:u32 equal to 128 at
64, flags:u32 at 68, admission_sequence:u64 at 72, generation:u64 at 80, and
reserved_zero[40] at 88. Control state is FREE 0, BUILDING 1, OPEN 2,
CLOSING 3, RETIRED 4, or DEAD 5 in bits 0..7; bits 8..15 are zero and bits
16..63 are the nonwrapping lease generation. Flags are PLAINTEXT 1 or
DIGEST_ONLY 2, exactly one.

Four adjacent 64-byte `TextReaderSlotV1` records contain
control:atomic_u64, reader_identity:u64, lease_generation:u64,
reader_class:u32, flags:u32, block_handle:u64, block_digest[16] as the first
128 bits of the full lease digest, and reserved_zero[8]. Slot state is FREE 0,
RESERVED 1, CLAIMED 2, RELEASED 3, or RETIRED 4 in bits 0..7; bits 8..15 are
zero and bits 16..63 are a nonwrapping slot generation. Reader classes are
DISPLAY 1, A11Y 2, COORDINATOR_QUERY 3, and EVIDENCE 4, exactly one physical
slot each. One identity can claim its slot once. Duplicate, substituted, late,
or wrong-generation claims fail without changing the slot.

The coordinator release-opens a complete lease. Reclamation first CAS-closes
admission, then acquire-observes every required slot in RELEASED or unused
FREE state, then retires the lease. No claim can start after CLOSING. The
EVIDENCE slot is always DIGEST_ONLY, has zero block_handle, and names a
redacted `TextEvidenceDigestV1`; it never leases UTF-8 or other plaintext
sections. A block is scrubbed and recycled only after retirement.

`TextPublishedGenerationV1` is 384 bytes and 64-byte aligned. It contains
abi_version:u32 at 0, record_bytes:u32 at 4, publication_handle:u64 at 8,
editor_handle:u64 at 16, document_generation:u64 at 24,
snapshot_generation:u64 at 32, root_handle:u64 at 40, selection[64] at 48,
history_head:u64 at 112, undo_head:u64 at 120, redo_head:u64 at 128,
layout_result_handle:u64 at 136, a11y_snapshot_handle:u64 at 144,
composition_handle:u64 at 152, semantic_reservation_handle:u64 at 160,
content_digest[32] at 168, layout_digest[32] at 200, a11y_digest[32] at 232,
privacy_descriptor_digest[32] at 264, text_profile_digest[32] at 296,
aggregate_digest[32] at 328, and reserved_zero[24] at 360. One release CAS on
the document control publishes its generation-tagged handle. No child handle
is independently authoritative. aggregate_digest is SHA-256 of the exact
384-byte record with bytes 328..359 zero; every child handle/digest zero rule
is validated before that hash and before publication.

A publication created by a committed text mutation has
layout_result_handle zero and layout_digest 32 zero bytes until a layout job
for that exact document generation succeeds; an older document's layout is
never carried forward. A layout publication requires a nonzero live aggregate
handle and its exact nonzero content digest, keeps document_generation
unchanged, and advances snapshot_generation once. Zero handle with nonzero
digest, nonzero handle with zero/mismatched digest, or a layout child from a
different document/request generation is CORRUPT before publication.

`TextSemanticReservationV1` is 128 bytes and 64-byte aligned. It contains
control:atomic_u64 at 0, reservation_handle:u64 at 8, window_handle:u64 at 16,
semantic_id:u64 at 24, document_generation:u64 at 32, required_event_mask:u32
at 40, reserved_slot_count:u32 at 44, deadline_monotonic_ns:u64 at 48,
reservation_digest[32] at 56, and reserved_zero[40] at 88. Its state is
RESERVED 1, PUBLISHED 2, CANCELED 3, or RETIRED 4 with a nonwrapping
generation. Text, selection, and caret slots are reserved before document
publication. A bounds slot is reserved only when a layout result is accepted;
it is never held across an unfinished layout. Exactly one terminal CAS owns
release of every queue credit.

### 6.5 Copied Host input record

TextInputRecordV1 has a 256-byte header followed by an optional UTF-8 payload;
the complete record is at most 4,096 bytes and aligned to 16:

| Offset | Field |
|---:|---|
| 0 | abi_version:u32 = 1 |
| 4 | header_bytes:u32 = 256 |
| 8 | total_bytes:u32 |
| 12 | kind:u32 |
| 16 | record_sequence:u64 |
| 24 | window_handle:u64 |
| 32 | editor_handle:u64 |
| 40 | focus_epoch:u64 |
| 48 | ime_epoch:u64 |
| 56 | document_generation:u64 |
| 64 | native_serial:u64 |
| 72 | offset_unit:u32 |
| 76 | flags:u32 |
| 80 | replace_start:u64 |
| 88 | replace_end:u64 |
| 96 | selection_start:u64 |
| 104 | selection_end:u64 |
| 112 | payload_offset:u32 |
| 116 | payload_bytes:u32 |
| 120 | delete_before:u32 |
| 124 | delete_after:u32 |
| 128 | context_digest[32] |
| 160 | payload_digest[32] |
| 192 | privacy_descriptor_digest[32] |
| 224 | reserved_zero[32] |

Kind is TEXT_INSERT 1, IME_START 2, IME_UPDATE 3, IME_COMMIT 4, IME_CANCEL 5,
SELECTION_SET 6, DELETE_SURROUNDING 7, FOCUS_LOST 8, WAYLAND_DONE 9, or
WEB_EDIT_REQUEST 10. Offset unit is
UTF8_BYTES 1 for Wayland or UTF16_CODE_UNITS 2 for Web EditContext. Payload
offset is zero for no payload and 256 otherwise. Payload bytes are at most
3,840. A zero-length payload uses SHA-256 of the empty byte string. Record
sequence is exactly the preceding accepted sequence plus one; its exhaustion
closes the input bridge. Flags are COMPOSING 1, MULTILINE 2, USER_GESTURE 4,
and CURSOR_HIDDEN 8. CURSOR_HIDDEN is valid only for a Wayland IME_UPDATE,
requires selection_start and selection_end both u64 maximum, and maps to
preedit cursor fields both u32 maximum. Replacement, other selection, and
delete-surrounding values are relative to the
exact authenticated TextImeContextV1 payload and use offset_unit. Context digest
binds the exact surrounding text, native selection, document generation,
focus epoch, and selected platform profile. The Host computes the transport
digest; Tetra recomputes every semantic fact. The record is accepted only
inside one authenticated TD-007 Host envelope whose full payload digest equals
the digest over these exact record bytes. The envelope lease binds Host,
window, Surface domain, message sequence, deadline, and privacy descriptor.
An unauthenticated record is never parsed beyond its fixed header.

`TextWaylandDoneBatchV1` is one 512-byte header followed by at most 3,584
payload bytes, total at most 4,096 and aligned to 16. It contains
abi_version:u32 at 0, header_bytes:u32 at 4, total_bytes:u32 at 8,
presence_flags:u32 at 12, record_sequence:u64 at 16, window_handle:u64 at 24,
editor_handle:u64 at 32, focus_epoch:u64 at 40, ime_epoch:u64 at 48,
document_generation:u64 at 56, client_commit_count:u64 at 64,
done_serial:u32 at 72, action:u32 equal to zero at 76, delete_before:u32 at 80,
delete_after:u32 at 84, commit_offset:u32 at 88, commit_bytes:u32 at 92,
preedit_offset:u32 at 96, preedit_bytes:u32 at 100,
preedit_cursor_begin:u32 at 104, preedit_cursor_end:u32 at 108,
context_digest[32] at 112, commit_digest[32] at 144,
preedit_digest[32] at 176, privacy_descriptor_digest[32] at 208,
envelope_digest[32] at 240, platform_profile_digest[32] at 272, and
reserved_zero[208] at 304. The payload begins at 512.

Presence flags are DELETE 1, COMMIT 2, PREEDIT 4, and CURSOR_HIDDEN 8. The Host
copies protocol events into one bounded pending record; another event for the
same field replaces the earlier value. `done` seals exactly one record and
resets pending fields. The complete record consumes one Surface event slot,
so delete, commit, and preedit cannot be observed separately. A missing done,
payload overflow, focus change, or queue overflow discards the pending record
and closes that focus bridge without document mutation.

For a visible Wayland preedit cursor, the signed wire endpoints must be
nonnegative UTF-8 byte boundaries within the preedit. Wire `-1,-1` is encoded
as both u32 maximum fields with CURSOR_HIDDEN. One `-1`, any other negative
value, a mixed sentinel, or CURSOR_HIDDEN with non-sentinel fields is INVALID.
The sentinel never participates in range arithmetic.

The coordinator applies each sealed Wayland batch atomically in this order:

1. remove the prior private preedit up to its cursor;
2. apply delete-surrounding to committed text;
3. insert the commit string;
4. compute the resulting surrounding context;
5. install the new private preedit;
6. install its visible or hidden cursor;
7. apply action, which is exactly `none` for negotiated protocol version one.

`done_serial` matches only when it equals the low u32 of the named nonwrapping
client commit count for the current protocol object. A mismatch still applies
the editor changes above, but does not advance acknowledged protocol-current
state. It sets `resync_required`. The coordinator waits for the first matching
done of an already issued outbound commit; if none is pending it issues one
zero-delta COMMIT command to establish that match. Only after the matching
done does it resend current surrounding text, content type, and cursor
rectangle, followed by one commit. Before the commit count would wrap, the
Host destroys the object and creates a new one in a new focus and IME epoch.

`TextWebEditRequestV1` is a distinct copied ABI, not an overloaded
`TextInputRecordV1`. It has a 512-byte header, total size at most 65,536 and
64-byte aligned payload/format sections. Its fixed layout is:

| Offset | Field |
| ---: | --- |
| 0 | `abi_version:u32 = 1` |
| 4 | `header_bytes:u32 = 512` |
| 8 | `total_bytes:u32` |
| 12 | `event_kind:u32` |
| 16 | `flags:u32` |
| 20 | `reserved_zero0:u32` |
| 24 | `request_sequence:u64` |
| 32 | `browser_event_sequence:u64` |
| 40 | `window_handle:u64` |
| 48 | `editor_handle:u64` |
| 56 | `semantic_id:u64` |
| 64 | `mirror_generation:u64` |
| 72 | `focus_epoch:u64` |
| 80 | `ime_epoch:u64` |
| 88 | `document_generation:u64` |
| 96 | `snapshot_generation:u64` |
| 104 | `replace_start_utf16:u64` |
| 112 | `replace_end_utf16:u64` |
| 120 | `selection_start_utf16:u64` |
| 128 | `selection_end_utf16:u64` |
| 136 | `composition_start_utf16:u64` |
| 144 | `composition_end_utf16:u64` |
| 152 | `bounds_start_utf16:u64` |
| 160 | `bounds_count:u32` |
| 164 | `payload_offset:u32` |
| 168 | `payload_bytes:u32` |
| 172 | `format_offset:u32` |
| 176 | `format_count:u32` |
| 180 | `reserved_zero1[12]` |
| 192 | `pre_event_mirror_digest[32]` |
| 224 | `context_digest[32]` |
| 256 | `text_profile_digest[32]` |
| 288 | `privacy_descriptor_digest[32]` |
| 320 | `envelope_digest[32]` |
| 352 | `payload_digest[32]` |
| 384 | `format_digest[32]` |
| 416 | `request_digest[32]` |
| 448 | `reserved_zero2[64]` |

Event kinds are TEXT_UPDATE=1, TEXT_FORMAT_UPDATE=2,
COMPOSITION_START=3, COMPOSITION_END=4, CHARACTER_BOUNDS_UPDATE=5,
SELECTION_CHANGE=6, FOCUS_IN=7, FOCUS_OUT=8, CLIPBOARD_COPY=9,
CLIPBOARD_CUT=10 and CLIPBOARD_PASTE=11. Flags are COMPOSING=1,
USER_GESTURE=2, TRUSTED_EVENT=4 and PROTECTED=8. Unpaired UTF-16 surrogates,
interior-surrogate endpoints, an event/field combination outside the closed
mapping, or a clipboard event without TRUSTED_EVENT and USER_GESTURE rejects.
Payload is canonical UTF-8. `TextWebFormatSpanV1` is 32 bytes: start/end UTF-16
u64 at 0/8, underline style u32 at 16, thickness u32 at 20 and zero u64 at 24.
Styles are NONE=0, SOLID=1, DOTTED=2, DASHED=3, SQUIGGLE=4; thickness is
NONE=0, THIN=1 or THICK=2. At most 64 sorted, nonoverlapping spans exist and
they describe only private composition. Empty sections have zero offset/count;
nonempty sections are ascending, 64-aligned, tight and consume `total_bytes`
without trailing data. Every digest covers exact bytes with its own field zero.

`TextWebEditReplyV1` has a 512-byte header and total size at most 65,536:

| Offset | Field |
| ---: | --- |
| 0 | `abi_version:u32 = 1` |
| 4 | `header_bytes:u32 = 512` |
| 8 | `total_bytes:u32` |
| 12 | `status:u32`, ACCEPT=1 or REJECT=2 |
| 16 | `diagnostic:u32` |
| 20 | `flags:u32` |
| 24 | `request_sequence:u64` |
| 32 | `browser_event_sequence:u64` |
| 40 | `window_handle:u64` |
| 48 | `editor_handle:u64` |
| 56 | `semantic_id:u64` |
| 64 | `prior_mirror_generation:u64` |
| 72 | `required_mirror_generation:u64` |
| 80 | `focus_epoch:u64` |
| 88 | `ime_epoch:u64` |
| 96 | `prior_document_generation:u64` |
| 104 | `resulting_document_generation:u64` |
| 112 | `resulting_snapshot_generation:u64` |
| 120 | `context_offset:u32`, `context_bytes:u32` |
| 128 | `composition_offset:u32`, `composition_bytes:u32` |
| 136 | `control_bounds_offset:u32`, `control_bounds_count:u32` |
| 144 | `selection_bounds_offset:u32`, `selection_bounds_count:u32` |
| 152 | `character_bounds_offset:u32`, `character_bounds_count:u32` |
| 160 | `format_offset:u32`, `format_count:u32` |
| 168 | `reserved_zero0[24]` |
| 192 | `request_digest[32]` |
| 224 | `pre_event_mirror_digest[32]` |
| 256 | `required_mirror_digest[32]` |
| 288 | `context_digest[32]` |
| 320 | `composition_digest[32]` |
| 352 | `bounds_digest[32]` |
| 384 | `text_profile_digest[32]` |
| 416 | `privacy_descriptor_digest[32]` |
| 448 | `envelope_digest[32]` |
| 480 | `reply_digest[32]` |

Flags are HAS_CONTEXT=1, HAS_COMPOSITION=2, HAS_CONTROL_BOUNDS=4,
HAS_SELECTION_BOUNDS=8, HAS_CHARACTER_BOUNDS=16 and HAS_FORMATS=32. Context is
one complete `TextImeContextV1`; composition is one 64-byte header followed by
canonical UTF-8 private preedit; every bounds entry is four checked i32 Q16.16
values; format entries are `TextWebFormatSpanV1`. Character-bound count equals
the restored context UTF-16 unit count and both halves of a supplementary pair
use the same grapheme-union rectangle. Sections are ascending, 64-aligned,
nonoverlapping and tight; empty fields/flags/digests are zero. Reply digest
hashes the complete record with bytes 480..511 zero.

The reply restores EditContext text, selection, composition and geometry only;
it cannot carry the up-to-17,104,896-byte DOM mirror. Exactly one request may
be live. The required complete `WebSemanticMirrorV1` travels through its own
bounded transport. The Host reopens input only after the matching reply restore
and the exact required mirror generation/digest are both committed and
acknowledged, in either arrival order. Stale, duplicate, malformed, mismatched
or one-sided timeout closes the Web bridge.

`TextImeHostCommandV1` and `TextImeHostAckV1` are fixed 256-byte copied TD-007
Host messages. Both bind abi/version, command sequence, window/editor,
focus/IME/document generations, platform profile, command kind, payload
offset/bytes, context digest, payload digest, privacy digest, envelope digest,
status, and reserved-zero bytes. Command kinds are WAYLAND_ENABLE 1,
WAYLAND_DISABLE 2, WAYLAND_SURROUNDING 3, WAYLAND_CONTENT_TYPE 4,
WAYLAND_CURSOR_RECT 5, WAYLAND_COMMIT 6, WEB_TEXT 7, WEB_SELECTION 8,
WEB_CONTROL_BOUNDS 9, WEB_SELECTION_BOUNDS 10, WEB_CHARACTER_BOUNDS 11, and
CLOSE 12. At most one command batch is in flight per focus epoch; one matching
authenticated ack wins terminal ownership. There is no text-owned transport,
thread, callback stack, or retry queue.

TextImeContextV1 has a 256-byte header followed by at most 3,584 copied UTF-8
bytes:

| Offset | Field |
|---:|---|
| 0 | abi_version:u32 = 1 |
| 4 | header_bytes:u32 = 256 |
| 8 | total_bytes:u32 |
| 12 | platform_profile:u32 |
| 16 | editor_handle:u64 |
| 24 | document_generation:u64 |
| 32 | focus_epoch:u64 |
| 40 | context_sequence:u64 |
| 48 | document_start_byte:u64 |
| 56 | document_end_byte:u64 |
| 64 | selection_start_native:u64 |
| 72 | selection_end_native:u64 |
| 80 | payload_offset:u32 |
| 84 | payload_bytes:u32 |
| 88 | payload_utf16_units:u32 |
| 92 | flags:u32 |
| 96 | payload_digest[32] |
| 128 | text_profile_digest[32] |
| 160 | privacy_descriptor_digest[32] |
| 192 | context_digest[32] |
| 224 | reserved_zero[32] |

Flags are PASSWORD_REDACTED 1 and HAS_SURROUNDING 2. For a non-password editor
whose complete selection fits, HAS_SURROUNDING is set, the document range and
payload are exact and grapheme-aligned, and the selection fits wholly in the
window. For selection span S, remaining capacity R is 3,584-S; the first
allocation is floor(R/2) bytes of complete preceding graphemes and the
remainder is complete following graphemes. Unused capacity then goes to
following graphemes and finally preceding graphemes. No partial grapheme is
admitted. Linux native selection is UTF-8 byte units; Web native selection is
checked UTF-16 units.

If the non-password selection does not fit, HAS_SURROUNDING is clear and the
payload and exported native range are empty. The platform may still compose;
commit replaces the coordinator-captured selection. Delete-surrounding and
platform replacement outside the private preedit return INVALID. Large
selection therefore degrades surrounding-text assistance without disabling
IME or changing the committed selection.

For a PASSWORD editor, flags is PASSWORD_REDACTED 1 and HAS_SURROUNDING is
clear,
document_start_byte, document_end_byte, selection_start_native, and
selection_end_native are all zero, and the payload contains only the active
private preedit or is empty; committed password bytes, length, caret, and
selection never enter the platform context. The context_digest additionally
binds the unexported base selection digest held by TextImeTransactionV1.
Platform replacement offsets address only that private preedit, and
delete-before/delete-after must be zero. Commit replaces the captured Tetra
selection, not a platform-supplied document range. The platform necessarily
observes composition text it produced under ime.local authorization, but no
other password text. The context sequence is nonwrapping and exactly previous
plus one for both profiles.

TextImeTransactionV1 is 256 bytes, aligned to 64:

| Offset | Field |
|---:|---|
| 0 | abi_version:u32 = 1 |
| 4 | record_bytes:u32 = 256 |
| 8 | control:atomic_u64 |
| 16 | editor_handle:u64 |
| 24 | focus_epoch:u64 |
| 32 | base_document_generation:u64 |
| 40 | base_root_handle:u64 |
| 48 | base_content_digest[32] |
| 80 | base_selection:TextSelectionV1 |
| 144 | replacement_start_byte:u64 |
| 152 | replacement_start_grapheme:u64 |
| 160 | preedit_blob_handle:u64 |
| 168 | preedit_bytes:u32 |
| 172 | preedit_cursor_start:u32 |
| 176 | preedit_cursor_end:u32 |
| 180 | platform_profile:u32 |
| 184 | context_digest[32] |
| 216 | privacy_descriptor_digest[32] |
| 248 | reserved_zero[8] |

Control bits 0..7 hold TextImeStateV1, bits 8..15 are zero, and bits 16..63
hold the nonwrapping IME epoch. State is IDLE 0, STARTING 1, COMPOSING 2,
COMMITTING 3, ROLLING_BACK 4, CLOSED 5, or RETIRED 6. Platform profile is
WAYLAND_TEXT_INPUT_V3 1 or WEB_EDITCONTEXT 2. Cursor offsets are scalar-safe
payload byte boundaries and must also be grapheme boundaries, except that both
u32 maximum values mean the Wayland preedit cursor is hidden.

### 6.6 Accessibility records

TextA11ySnapshotHeaderV1 is 192 bytes, aligned to 64:

| Offset | Field |
|---:|---|
| 0 | abi_version:u32 = 1 |
| 4 | total_bytes:u32 |
| 8 | snapshot_generation:u64 |
| 16 | window_handle:u64 |
| 24 | node_count:u32 = 0..64 |
| 28 | node_offset:u32 = 192 |
| 32 | strings_offset:u32 |
| 36 | strings_bytes:u32 |
| 40 | content_digest[32] |
| 72 | privacy_descriptor_digest[32] |
| 104 | text_profile_digest[32] |
| 136 | source_document_digest[32] |
| 168 | reserved_zero[24] |

The contiguous node array follows at offset 192 and strings follow at the next
64-byte aligned offset. One stable node exists for every live editor in the
window, sorted by semantic ID; at most 64 exist. With no live editor, the exact
header-only snapshot has `total_bytes=node_offset=strings_offset=192`, zero
string bytes, the source-set digest over the domain plus little-endian zero
node count, and no focus or EditContext. A dummy node is forbidden. Only the
focused node is associated with the window-owned EditContext through TD-007-WM.
`content_digest` hashes `total_bytes` with
bytes 40..71 zero. `source_document_digest` is the source-set digest defined
below, not any single editor's content digest. Offsets in TextA11yNodeV1 are
relative to this snapshot base.

TextA11yNodeV1 is 256 bytes, aligned to 64:

| Offset | Field |
|---:|---|
| 0 | abi_version:u32 = 1 |
| 4 | record_bytes:u32 = 256 |
| 8 | semantic_id:u64 |
| 16 | editor_handle:u64 |
| 24 | document_generation:u64 |
| 32 | parent_semantic_id:u64 |
| 40 | role:u32 |
| 44 | state_flags:u32 |
| 48 | bounds_x_q16_16:i32 |
| 52 | bounds_y_q16_16:i32 |
| 56 | bounds_w_q16_16:i32 |
| 60 | bounds_h_q16_16:i32 |
| 64 | value_offset:u32 |
| 68 | value_bytes:u32 |
| 72 | name_offset:u32 |
| 76 | name_bytes:u32 |
| 80 | selection_start_grapheme:u64 |
| 88 | selection_end_grapheme:u64 |
| 96 | caret_grapheme:u64 |
| 104 | caret_affinity:u32 |
| 108 | hard_line_count:u32 |
| 112 | privacy_descriptor_digest[32] |
| 144 | value_digest[32] |
| 176 | semantic_digest[32] |
| 208 | source_document_digest[32] |
| 240 | base_direction:u32, LTR=1 or RTL=2 |
| 244 | writing_mode:u32, HORIZONTAL_TB=1 |
| 248 | reserved_zero[8] |

Role is TEXTBOX 1. State flags are FOCUSED 1, EDITABLE 2, MULTILINE 4,
READ_ONLY 8, PASSWORD 16, INVALID 32, REQUIRED 64, COMPOSING 128, and
PROTECTED_VALUE 256. Name is at most 4,096 UTF-8 bytes. Name and value are
packed UTF-8 slices after the node. value_digest is SHA-256 of exactly the
referenced value bytes. semantic_digest is SHA-256 of this exact 256-byte
record with bytes 176..207 zero. For a normal authorized node,
source_document_digest is its exact document content digest; for a protected
node it is the redacted digest in section 14.
`base_direction` is the resolved UAX #9 paragraph direction from the accepted
layout generation and is never AUTO or browser-selected. V1 supports only
horizontal-tb writing mode; another value is a pre-publication ABI mismatch.

The header source-set digest is SHA-256 over, in order: the 25 ASCII-plus-NUL
bytes `tetra.a11y.source-set.v1\0`; node_count:u32 little-endian; and, for each
node in ascending semantic-ID order, semantic_id:u64 little-endian followed by
its 32-byte source_document_digest. This binds multiple editors without
exporting a protected editor's content digest or conflating one node with the
window aggregate.

TextA11yEventV1 is 128 bytes: abi_version:u32 at 0, record_bytes:u32 at 4,
sequence:u64 at 8, kind:u32 at 16, flags:u32 at 20, semantic_id:u64 at 24,
old_generation:u64 at 32, new_generation:u64 at 40, payload_digest[32] at 48,
privacy_descriptor_digest[32] at 80, and reserved_zero[16] at 112. Kind is
NODE_CREATED 1, TEXT_CHANGED 2, SELECTION_CHANGED 3, CARET_MOVED 4,
COMPOSITION_CHANGED 5, STATE_CHANGED 6, BOUNDS_CHANGED 7, FOCUS_GAINED 8,
FOCUS_LOST 9, or NODE_DESTROYED 10. Event flags are USER_INITIATED 1 and
COALESCED 2; other bits are zero.

`TextA11yActionV1` is a 192-byte copied request: abi_version:u32 at 0,
record_bytes:u32 at 4, sequence:u64 at 8, window_handle:u64 at 16,
semantic_id:u64 at 24, editor_handle:u64 at 32, document_generation:u64 at 40,
kind:u32 at 48, offset_unit:u32 at 52, start:u64 at 56, end:u64 at 64,
payload_offset:u32 at 72, payload_bytes:u32 at 76, action_digest[32] at 80,
privacy_descriptor_digest[32] at 112, envelope_digest[32] at 144, and
reserved_zero[16] at 176. Kinds are SET_CARET 1, SET_SELECTION 2, INSERT 3,
DELETE 4, COPY 5, CUT 6, and PASTE 7. Linux offsets are Unicode scalar
ordinals; Web offsets are UTF-16 code units. Tetra converts them to the exact
grapheme boundary pair and rejects an interior scalar, surrogate split, stale
generation, or unauthorized privacy operation before mutation.

`TextA11yReplyV1` is 160 bytes: abi_version:u32, record_bytes:u32,
sequence:u64, semantic_id:u64, document_generation:u64, status:u32,
diagnostic:u32, result_digest[32], privacy_descriptor_digest[32], and
reserved_zero[56] in that order. At most 16 actions are in flight per window;
the copied action/reply queue holds 64 records and each action has a
100,000,000-nanosecond monotonic deadline. Replies are exactly once and
generation-bound. Disconnect, deadline, overflow, focus loss, or shutdown
closes the platform bridge and resolves every request once; it never rolls
back already committed text.

### 6.7 Clipboard transfer record

TextClipboardTransferV1 has a 256-byte header followed by at most 1,048,320
UTF-8 payload bytes. The complete message is at most 1,048,576 bytes:

| Offset | Field |
|---:|---|
| 0 | abi_version:u32 = 1 |
| 4 | header_bytes:u32 = 256 |
| 8 | total_bytes:u32 |
| 12 | operation:u32, COPY 1, PASTE 2, or CUT 3 |
| 16 | transfer_id:u64 |
| 24 | editor_handle:u64 |
| 32 | document_generation:u64 |
| 40 | gesture_token_id:u64 |
| 48 | monotonic_expiry_ns:u64 |
| 56 | selection_start_byte:u64 |
| 64 | selection_end_byte:u64 |
| 72 | payload_offset:u32 |
| 76 | payload_bytes:u32 |
| 80 | subject_id[16] |
| 96 | payload_digest[32] |
| 128 | privacy_descriptor_digest[32] |
| 160 | authorization_digest[32] |
| 192 | context_digest[32] |
| 224 | reserved_zero[32] |

Payload offset is zero for no payload and 256 otherwise. A zero-length payload
uses SHA-256 of the empty byte string, never an all-zero digest. The transfer
record and its TextBlobHeaderV1 staging owner are scrubbed after acknowledgement
or failure.

`TextClipboardLeaseV1` is 128 bytes and 64-byte aligned. It contains
control:atomic_u64 at 0, transfer_id:u64 at 8, editor_handle:u64 at 16,
document_generation:u64 at 24, gesture_token_id:u64 at 32,
dispatch_monotonic_ns:u64 at 40, deadline_monotonic_ns:u64 at 48,
transfer_digest[32] at 56, context_digest[32] at 88, and reserved_zero[8] at
120. State is FREE 0, BUILDING 1, IN_FLIGHT 2, ACKED 3, FAILED 4, CANCELED 5,
SCRUBBING 6, or RETIRED 7 in bits 0..7 with a nonwrapping generation in bits
16..63. `TextClipboardAckV1` is a fixed 192-byte authenticated Host record that
binds transfer, editor, document, gesture, payload, context, privacy and
envelope digests plus terminal status.

There is at most one clipboard transfer per editor, four per window, and 16
per process. The deadline is 2,000,000,000 monotonic nanoseconds from dispatch.
Ack, cancel, timeout, Host death, and shutdown race through one exact terminal
CAS; the winner owns exactly-once scrub and credit release. During CUT, later
input for that editor returns BUSY and is not queued. Only an authenticated
positive ack permits the prepared deletion to publish.

### 6.8 Frozen source/compiler API

The required source module is `lib/core/widgets/text_editor.tetra`, module
`lib.core.widgets.text_editor`, with `import lib.core.surface as surface`.
The declarations in this subsection are the complete v1 source surface. The
enums and structs shown as indented text are literal Tetra declarations. The
function headers use the restricted intrinsic-declaration grammar defined
below; they deliberately have no body colon. There is no `builtin opaque`
source grammar. An implementation may add private ordinary helpers but may not
add a public constructor, cast, field, option, feature toggle, native handle,
byte position, font selector, unbounded value, or alternate input path.

Four qualified values are entries in the compiler type registry rather than
declarations present in any `.tetra` file: `text.editor`, `text.layout_job`,
`text.input_event`, and `surface.user_gesture`. Their registry kind is
`AFFINE_OPAQUE_U64_V1`; their public spelling and namespace are exactly those
four strings. The parser rejects `opaque`, `builtin opaque`, a type declaration
with any of those qualified names, and a same-named import alias in ordinary
source.

Each has one physical u64 generation-tagged handle slot and is affine and
move-only. `borrow` does not duplicate it; `inout` temporarily lends its sole
owner and returns the same source variable; `consume` invalidates the source
on every control-flow arm. A result enum containing one of these values is
itself affine until the payload is consumed. The compiler rejects literals,
aggregate construction, default values, integer/pointer casts, comparison
other than compiler-generated null validation, serialization, mutable-global
storage, closure capture, Actor/Task messages, and cross-thread transfer.
Only the UI coordinator that opened an editor may use its editor or layout-job
handle. The runtime validates handle generation, privacy domain, window,
coordinator identity and active loan at every lowering boundary.

`text.editor` is constructed only by a successful `open`; `text.layout_job`
only by a successful `layout_start`. `text.input_event` is constructed only
after the trusted Host ingress has authenticated and copied a complete
TextInputRecordV1; it is delivered only to the package-sealed widget input
dispatcher. `surface.user_gesture` is constructed only while lowering an
authenticated, currently dispatched keyboard/pointer gesture for that window;
it expires at callback return or its embedded monotonic deadline and can be
consumed once. Neither opaque producer is callable by arbitrary source.

The compiler enables the four type rows and the private `core.surface_text_*`
builtin rows only while compiling the canonical standard-library file reached
as `$TETRA_STDLIB/lib/core/widgets/text_editor.tetra`. The resolved path must
remain beneath the signed standard-library root after symlink resolution, the
declared module must equal `lib.core.widgets.text_editor`, and the compiler
must derive from its AST the exact `surface_text_source_api_v1` descriptor and
digest listed in section 7. The descriptor includes every visibility, type,
field/case order, function signature, ownership mode, effect expansion,
privacy clause, intrinsic name, and opcode. A path shadow, source overlay,
module-name spoof, AST/digest mismatch, extra public symbol, wrapper body, or
use of a private intrinsic outside this exact compilation context is
`TETRA2704`. The emitted module interface and object repeat that API digest;
the linker requires equality with the compiler registry and TextProfileV1.

V1 adds exactly one restricted declaration production:

    SurfaceTextIntrinsicDecl :=
      "@surface_text_intrinsic" "(" DQUOTE IntrinsicName DQUOTE ")" NEWLINE
      ("pub" WS)? "func" WS FunctionHeader NEWLINE
      UsesClause NEWLINE "privacy" NEWLINE

`DQUOTE` is byte 0x22. `IntrinsicName` is one exact name from the lowering
table below. There is no body colon or statement. The production is recognized
only in the verified module above; all other modules parse the leading
annotation but reject it as `TETRA2704`. The intrinsic registry already
contains the complete typed signature, effects and ownership disposition; the
parsed declaration must equal it field-for-field. Thus an implementer neither
invents wrapper bodies nor trusts source to select a runtime entry.

The public value declarations are exactly:

    pub enum TextAffinity:
        case upstream
        case downstream

    pub enum TextBaseDirection:
        case automatic
        case ltr
        case rtl

    pub enum TextLanguage:
        case und
        case en
        case uk
        case el
        case hy
        case he
        case ar
        case ka

    pub enum TextMotion:
        case visual_left
        case visual_right
        case visual_up
        case visual_down
        case line_home
        case line_end
        case document_home
        case document_end
        case word_previous
        case word_next

    pub enum TextDiagnostic:
        case invalid_utf8
        case invalid_scalar
        case invalid_boundary
        case unsupported_script
        case unsupported_font
        case document_limit
        case paragraph_limit
        case grapheme_limit
        case history_limit
        case snapshot_limit
        case glyph_limit
        case generation_limit
        case stale_input
        case ime_state
        case privacy
        case host_capability
        case digest
        case internal_invariant
        case layout_canceled

    pub enum TextFailure:
        case process_limit(TextDiagnostic)
        case host_dead
        case event_overflow
        case privacy_denied
        case abi_mismatch
        case stale_generation
        case canceled
        case deadline
        case busy
        case unsupported(TextDiagnostic)
        case corrupt(TextDiagnostic)
        case invalid(TextDiagnostic)

    pub struct TextEditorConfig:
        multiline: Bool
        read_only: Bool
        password: Bool
        soft_wrap: Bool
        base_direction: TextBaseDirection
        language: TextLanguage

    pub struct TextPosition:
        generation: i64
        grapheme_ordinal: Int
        affinity: TextAffinity

    pub struct TextSelection:
        generation: i64
        anchor: TextPosition
        focus: TextPosition

    pub struct TextState:
        document_generation: i64
        snapshot_generation: i64
        utf8_bytes: Int
        scalars: Int
        graphemes: Int
        hard_lines: Int
        paragraphs: Int
        selection: TextSelection
        composing: Bool
        can_undo: Bool
        can_redo: Bool

    pub struct TextLayoutSpec:
        available_inline_px: Int
        available_block_px: Int
        font_size_px: Int
        line_height_px: Int
        origin_x_px: Int
        origin_y_px: Int
        device_pixel_ratio: Int
        base_direction: TextBaseDirection
        language: TextLanguage
        soft_wrap: Bool

    pub struct TextLayoutState:
        request_generation: i64
        document_generation: i64
        snapshot_generation: i64
        visual_lines: Int
        glyph_runs: Int
        glyphs: Int
        caret_stops: Int
        display_list_generation: i64

`TextPosition.generation`, its enclosing `TextSelection.generation`, and both
position generations must be the same positive document generation. Source
positions contain no byte or scalar offset. Lowering resolves the hidden
byte/grapheme ABI pair against the borrowed immutable root and rejects a stale
generation or out-of-range ordinal before reserving. `TextSelection` preserves
logical anchor/focus order. `TextEditorConfig.soft_wrap` must be false when
`multiline` is false. All fields are closed; an omitted field, unknown named
field, computed enum discriminant, negative bounded count, or application
font/IME/native configuration is a compile-time error when constant and the
same typed runtime failure otherwise. The existing public Tetra scalar `i64`
is the source generation representation; `u64` is a physical-record notation,
not a source type. Every source-visible generation is 1 through
`0x7fffffffffffffff` and is never narrowed to `Int`. Before a physical counter
would exceed that bound, the runtime rejects the increment with PROCESS_LIMIT
and GENERATION_LIMIT, closes new admission for that owner and retires it after
its outstanding loans release. Counts/ordinals remain `Int` only because the
compiler checks the corresponding physical u64 against the canonical cap and
`0x7fffffff` before constructing source state. Conversion overflow inside the
admitted i64 range is ABI corruption, never truncation or an implicit 2^31-1
editor-lifetime limit.

Generation lowering and raising are closed. For a source input the compiler
rejects a constant i64 generation at or below zero as `TETRA2705`; the dynamic
wrapper checks `1..0x7fffffffffffffff`, then zero-extends that positive i64 to
the physical u64 field. A zero or negative dynamic source generation returns
INVALID with INVALID_BOUNDARY before reservation; a positive but noncurrent
generation returns STALE_GENERATION with STALE_INPUT. On a successful result,
raising a physical generation requires the same positive i64 range before any
source struct or enum is constructed. A high-bit-set u64 in a purported
success is malformed ABI and follows the sealed result-abort path. The
producer at the maximum returns PROCESS_LIMIT with GENERATION_LIMIT before
increment, revokes new admission, releases existing loans, and retires the
owner; `close` remains the only admitted source operation while retiring.
Physical zero sentinels are legal only in fields whose per-kind matrix
explicitly says zero and never become a source generation.

Public layout fields are integer CSS-independent logical pixels. Inline and
block are 1..4,096, font size is 1..1,024, line height is 1..4,096, each origin
is -4,096..4,096, and device pixel ratio is one or two. Lowering performs a
checked multiplication by 64 to Q26.6; it does not round a float, consult Host
DPI, or clamp. `layout_start` snapshots the complete spec and synchronously
reserves a coordinator-local private input/result slot. Its job is an affine
staged receipt, not a Kernel Task, ticket, worker, thread, future, or permission
to mutate the rope. `layout_poll` advances or completes a bounded stage on the
calling UI coordinator. Pending returns the same job payload; ready or failed
consumes it. Therefore no concurrent layout state exists even though callers
can spread bounded work across event-loop turns.

The returned job retains a compiler-tracked exclusive child loan of that exact
editor. While it is live, `open` for another editor is allowed, but `state`,
`close`, focus/selection/movement, every mutation/history operation,
`copy_utf8`, another `layout_start`, input, clipboard, and every borrow or
inout alias of the bound editor are `TETRA2702`. Only `layout_poll(bound_editor,
consume bound_job)` and `layout_cancel(bound_editor, consume bound_job)` may
temporarily reunite the pair. A pending arm returns the same job generation and
restores the child loan; ready, failed, or cancel consumes the job and ends it.
A wrong editor/job pair fails static identity proof when visible and runtime
generation/owner validation otherwise.

`text.layout_job` is affine RAII, not linear. Dropping a live job or discarding
a pending result invokes compiler-generated, generation-bound cancel, scrubs
every staged input/result, releases reserved credits and ends the editor loan;
normal scope exit then may close the editor. Panic/unwind glue performs the
same order. Therefore discarding pending is defined and is not a negative
compile test. The required negatives are use-after-drop, double consume,
poll/cancel after a ready/failure arm, wrong pair, editor access while borrowed,
and suppressing or replacing generated drop glue.

The closed result declarations are exactly:

    pub enum TextOpenResult:
        case opened(text.editor, TextState)
        case failed(TextFailure)

    pub enum TextCloseResult:
        case closed
        case closed_with_failure(TextFailure)

    pub enum TextStateResult:
        case value(TextState)
        case failed(TextFailure)

    pub enum TextMutationResult:
        case committed(TextState)
        case state_changed(TextState)
        case unchanged(TextState)
        case failed(TextFailure)

    pub enum TextInputResult:
        case committed(TextState)
        case selection_changed(TextState)
        case composition_changed(TextState)
        case ignored(TextState)
        case failed(TextFailure)

    pub enum TextLayoutStartResult:
        case scheduled(text.layout_job)
        case failed(TextFailure)

    pub enum TextLayoutPollResult:
        case pending(text.layout_job)
        case ready(TextLayoutState)
        case failed(TextFailure)

    pub enum TextReadResult:
        case copied(Int)
        case failed(TextFailure)

`committed` means exactly one document-generation publication;
`state_changed` means a snapshot-only selection/focus/layout publication;
`unchanged` and `ignored` publish nothing and report the current immutable
state. A copied Host `INPUT_APPLY` rejected because CUT owns the editor is
`ignored` with physical status OK; it is never queued. A direct source
operation rejected by the same exclusion is `failed(busy)`. An internal
OS_ERROR after a live Host transport is `host_dead`. Every other TextStatusV1
maps by name, with
INVALID_STATE mapping to `invalid(ime_state)` and diagnostic-bearing
PROCESS_LIMIT, UNSUPPORTED, CORRUPT, or INVALID carrying the exact
TextDiagnostic case. No integer status or Host errno crosses the public API.

The functions and their source effect/semantic clauses are exactly:

    @surface_text_intrinsic("core.surface_text_open_v1")
    pub func open(
        window: borrow surface.Surface,
        initial_utf8: borrow []u8,
        config: TextEditorConfig,
        accessibility_name: borrow String
    ) -> TextOpenResult
    uses effects.memory, privacy
    privacy

    @surface_text_intrinsic("core.surface_text_close_v1")
    pub func close(editor: consume text.editor) -> TextCloseResult
    uses effects.memory, capability, io, privacy
    privacy

    @surface_text_intrinsic("core.surface_text_state_v1")
    pub func state(editor: borrow text.editor) -> TextStateResult
    uses privacy
    privacy

    @surface_text_intrinsic("core.surface_text_focus_v1")
    pub func set_focus(
        editor: inout text.editor,
        focused: Bool
    ) -> TextMutationResult
    uses effects.memory, capability, io, privacy
    privacy

    @surface_text_intrinsic("core.surface_text_selection_v1")
    pub func set_selection(
        editor: inout text.editor,
        selection: TextSelection
    ) -> TextMutationResult
    uses effects.memory, privacy
    privacy

    @surface_text_intrinsic("core.surface_text_move_v1")
    pub func move(
        editor: inout text.editor,
        motion: TextMotion,
        extend: Bool
    ) -> TextMutationResult
    uses effects.memory, privacy
    privacy

    @surface_text_intrinsic("core.surface_text_mutate_v1#INSERT")
    pub func insert(
        editor: inout text.editor,
        utf8: borrow []u8
    ) -> TextMutationResult
    uses effects.memory, privacy
    privacy

    @surface_text_intrinsic("core.surface_text_mutate_v1#REPLACE")
    pub func replace(
        editor: inout text.editor,
        selection: TextSelection,
        utf8: borrow []u8
    ) -> TextMutationResult
    uses effects.memory, privacy
    privacy

    @surface_text_intrinsic("core.surface_text_mutate_v1#DELETE_BACKWARD")
    pub func delete_backward(
        editor: inout text.editor
    ) -> TextMutationResult
    uses effects.memory, privacy
    privacy

    @surface_text_intrinsic("core.surface_text_mutate_v1#DELETE_FORWARD")
    pub func delete_forward(
        editor: inout text.editor
    ) -> TextMutationResult
    uses effects.memory, privacy
    privacy

    @surface_text_intrinsic("core.surface_text_mutate_v1#UNDO")
    pub func undo(editor: inout text.editor) -> TextMutationResult
    uses effects.memory, privacy
    privacy

    @surface_text_intrinsic("core.surface_text_mutate_v1#REDO")
    pub func redo(editor: inout text.editor) -> TextMutationResult
    uses effects.memory, privacy
    privacy

    @surface_text_intrinsic("core.surface_text_copy_utf8_v1")
    pub func copy_utf8(
        editor: borrow text.editor,
        selection: TextSelection,
        out: inout []u8
    ) -> TextReadResult
    uses effects.memory, privacy
    privacy

    @surface_text_intrinsic("core.surface_text_layout_start_v1")
    pub func layout_start(
        editor: inout text.editor,
        spec: TextLayoutSpec
    ) -> TextLayoutStartResult
    uses effects.memory, privacy
    privacy

    @surface_text_intrinsic("core.surface_text_layout_poll_v1")
    pub func layout_poll(
        editor: inout text.editor,
        job: consume text.layout_job
    ) -> TextLayoutPollResult
    uses effects.memory, privacy
    privacy

    @surface_text_intrinsic("core.surface_text_layout_cancel_v1")
    pub func layout_cancel(
        editor: inout text.editor,
        job: consume text.layout_job
    ) -> TextMutationResult
    uses effects.memory, privacy
    privacy

    @surface_text_intrinsic("core.surface_text_input_apply_v1")
    func apply_input(
        editor: inout text.editor,
        event: consume text.input_event
    ) -> TextInputResult
    uses effects.memory, capability, io, privacy
    privacy

    @surface_text_intrinsic("core.surface_text_clipboard_v1#COPY")
    pub func clipboard_copy(
        editor: inout text.editor,
        gesture: consume surface.user_gesture
    ) -> TextMutationResult
    uses effects.memory, capability, io, privacy
    privacy

    @surface_text_intrinsic("core.surface_text_clipboard_v1#CUT")
    pub func clipboard_cut(
        editor: inout text.editor,
        gesture: consume surface.user_gesture
    ) -> TextMutationResult
    uses effects.memory, capability, io, privacy
    privacy

    @surface_text_intrinsic("core.surface_text_clipboard_v1#PASTE")
    pub func clipboard_paste(
        editor: inout text.editor,
        gesture: consume surface.user_gesture
    ) -> TextMutationResult
    uses effects.memory, capability, io, privacy
    privacy

Every function has the literal semantic clause `privacy`; it is not an empty
promise. The compiler lowers it to a hidden immutable
PrivacyDescriptorV1-handle argument from the caller's checked privacy context,
records that descriptor digest in the callsite manifest, and propagates the
privacy effect transitively. `open` joins the initial bytes and accessibility
name descriptors into the editor descriptor. Mutation joins the editor and
input descriptors. `copy_utf8` additionally joins the destination descriptor;
clipboard calls require `local.clipboard`, input/IME requires `ime.local`,
a11y publication requires `accessibility.local`, and layout/render requires
`local.display`. A source-level descriptor argument, raw digest, consent
integer, or annotation cannot replace the hidden checked handle.

The exact logical lowerings are:

| Source function | Compiler intrinsic | Operation/disposition |
|---|---|---|
| open | `core.surface_text_open_v1` | borrow window/input/name; return new owner only on OPENED |
| close | `core.surface_text_close_v1` | consume editor on every arm; terminal scrub/close |
| state | `core.surface_text_state_v1` | borrow; copy redaction-safe state |
| set_focus | `core.surface_text_focus_v1` | inout; SET or CLEAR |
| set_selection | `core.surface_text_selection_v1` | inout; resolve grapheme ordinals |
| move | `core.surface_text_move_v1` | inout; exact TextMotionV1 plus extend bit |
| insert | `core.surface_text_mutate_v1` | inout; INSERT |
| replace | `core.surface_text_mutate_v1` | inout; REPLACE |
| delete_backward | `core.surface_text_mutate_v1` | inout; DELETE_BACKWARD |
| delete_forward | `core.surface_text_mutate_v1` | inout; DELETE_FORWARD |
| undo | `core.surface_text_mutate_v1` | inout; UNDO |
| redo | `core.surface_text_mutate_v1` | inout; REDO |
| copy_utf8 | `core.surface_text_copy_utf8_v1` | borrow editor; inout caller destination |
| layout_start | `core.surface_text_layout_start_v1` | inout; mint staged job |
| layout_poll | `core.surface_text_layout_poll_v1` | consume job; return only if pending |
| layout_cancel | `core.surface_text_layout_cancel_v1` | consume job and staged bytes |
| apply_input | `core.surface_text_input_apply_v1` | sealed package call; consume event |
| clipboard_copy | `core.surface_text_clipboard_v1` | consume gesture; COPY |
| clipboard_cut | `core.surface_text_clipboard_v1` | consume gesture; CUT |
| clipboard_paste | `core.surface_text_clipboard_v1` | consume gesture; PASTE |

For a consumed argument the lowering emits a move before the call and writes
back a returned owner only for the explicitly owner-returning result variant.
It emits no cleanup for a moved-from slot; normal drop glue invokes close or
cancel for an unconsumed live owner. Borrowed byte/string data is copied before
the Host or staged lifetime can outlive the call. No lowering passes a source
slice pointer to Host memory.

The sole Host ingress symbol is
`__tetra_surface_text_host_enqueue_v1`. It exists only in the trusted Host
object allowlist, accepts one copied and authenticated TextInputRecordV1 plus
the sealed Host-envelope witness, and returns a fixed TextStatusV1. It is not a
prelude, module import, addressable symbol, dynamic import, FFI declaration, or
user-callable builtin. The compiler rejects any Tetra source reference to that
name before linking. Host code cannot call any rope, history, selection,
layout, cache, a11y, or clipboard commit intrinsic.

The compiler diagnostics newly frozen for this API are:

- `TETRA2701`: literal, cast, default, aggregate, serialization, comparison,
  or other forgery of a text/gesture opaque.
- `TETRA2702`: wrong UI owner, second mutable loan, use after consume, double
  consume, capture, Actor/Task send, or invalid owner-return arm.
- `TETRA2703`: source-visible text byte/scalar offset, byte caret/range
  constructor, or attempt to access a hidden ABI byte offset.
- `TETRA2704`: source reference to Host ingress, untyped/raw Host input,
  direct `TextInputRecordV1` construction, or nonsealed `apply_input` call.
- `TETRA2705`: unknown/missing editor config field, unsupported
  font/native/IME/feature option, invalid constant layout bound, generation
  narrowing or nonpositive constant, count conversion overflow, or unsupported
  public extension.

The negative compile suite must assert each exact ID for same-module and
cross-module forms: forged integer handle; default/copy/compare/serialize;
use-after-close; double layout poll; use-after-RAII-drop; wrong job/editor pair;
editor access during a job loan; Actor send and closure capture; byte-index
position/range; raw TextInputRecordV1; Host symbol reference; package-sealed
input call; user gesture fabrication/reuse/expiry; omitted config field;
font/IME/feature toggle; constant layout overflow; attempted generation
narrowing; zero/negative i64 generation; physical generation with bit 63 set;
and a physical count above `0x7fffffff`. Runtime negatives cover the
corresponding dynamic generation, owner, lowering/raising, conversion, range,
privacy and limit checks.

### 6.9 Exact intrinsic and source-result ABI

The restricted declarations do not call Host symbols directly. Every
`core.surface_text_*` row lowers to one private runtime entry after the
compiler has built a copied, offset-only `TextSourceCallV1`. On Linux-x64 the
entry is the SysV function
`u32 __tetra_surface_text_call_v1(const_u8_ptr call, u32 call_bytes,
u8_ptr result, u32 result_capacity)` in RDI, RSI, RDX and RCX with the returned
byte count in EAX. On wasm32-web it is the non-Host internal function
`(i32 call_ptr, i32 call_bytes, i32 result_ptr, i32 result_capacity) -> i32`.
The returned value is the exact result byte count; zero or a value above
capacity is malformed. These pointers refer only to compiler-reserved Tetra
memory for the duration of the call and never occur in a record, Host import,
DisplayList or persisted object.

`TextSourceCallV1` has a 384-byte, 64-byte-aligned header followed by copied
input bytes:

| Offset | Field |
|---:|---|
| 0 | abi_version:u32 = 1 |
| 4 | header_bytes:u32 = 384 |
| 8 | total_bytes:u32 |
| 12 | call_kind:u32 |
| 16 | call_sequence:u64 |
| 24 | editor_handle:u64 |
| 32 | auxiliary_handle:u64 |
| 40 | window_handle:u64 |
| 48 | document_generation:u64 |
| 56 | selection_generation:u64 |
| 64 | anchor_grapheme:u64 |
| 72 | focus_grapheme:u64 |
| 80 | anchor_affinity:u32 |
| 84 | focus_affinity:u32 |
| 88 | motion:u32 |
| 92 | flags:u32 |
| 96 | available_inline_q26_6:i32 |
| 100 | available_block_q26_6:i32 |
| 104 | font_size_q26_6:i32 |
| 108 | line_height_q26_6:i32 |
| 112 | origin_x_q26_6:i32 |
| 116 | origin_y_q26_6:i32 |
| 120 | device_pixel_ratio:u32 |
| 124 | base_direction:u32 |
| 128 | language_id:u32 |
| 132 | config_flags:u32 |
| 136 | output_capacity:u32 |
| 140 | initial_offset:u32 |
| 144 | initial_bytes:u32 |
| 148 | name_offset:u32 |
| 152 | name_bytes:u32 |
| 156 | payload_offset:u32 |
| 160 | payload_bytes:u32 |
| 164 | reserved_zero:u32 |
| 168 | privacy_descriptor_digest[32] |
| 200 | source_api_digest[32] |
| 232 | source_abi_digest[32] |
| 264 | text_profile_digest[32] |
| 296 | call_digest[32] |
| 328 | reserved_zero[56] |

Call kinds are OPEN 1, CLOSE 2, STATE 3, FOCUS 4, SELECTION 5, MOVE 6,
INSERT 7, REPLACE 8, DELETE_BACKWARD 9, DELETE_FORWARD 10, UNDO 11, REDO 12,
COPY_UTF8 13, LAYOUT_START 14, LAYOUT_POLL 15, LAYOUT_CANCEL 16, INPUT_APPLY
17, CLIPBOARD_COPY 18, CLIPBOARD_CUT 19, and CLIPBOARD_PASTE 20. Call flags
are FOCUSED 1 and EXTEND 2 and are legal only for their named kind. Config
flags are MULTILINE 1, READ_ONLY 2, PASSWORD 4, and SOFT_WRAP 8. Motion uses
the declaration case order starting at one. `auxiliary_handle` is the layout
job for poll/cancel, copied input-event handle for INPUT_APPLY, or gesture
handle for clipboard; otherwise zero. Fields inapplicable to a kind are zero.

The kind matrix is exact. OPEN alone has nonzero window_handle, initial/name
slices, base/language and all legal config flags; its editor, auxiliary,
document and selection fields are zero. Every other kind has a nonzero editor
and its current positive source-range document_generation; window is zero.
SELECTION, REPLACE and COPY_UTF8 alone carry selection_generation,
anchor/focus grapheme ordinals and affinities, and that generation equals
document_generation. FOCUS alone admits FOCUSED in flags. MOVE alone admits a
motion and EXTEND in flags. LAYOUT_START alone carries the six Q26.6 geometry
fields, DPR, base/language and config_flags either zero or SOFT_WRAP; its
output_capacity is zero. COPY_UTF8 alone carries output_capacity. OPEN alone
uses initial_offset/bytes and name_offset/bytes; INSERT and REPLACE alone use
payload_offset/bytes. LAYOUT_POLL/CANCEL require the matching job auxiliary;
INPUT_APPLY requires an input-event auxiliary; the three clipboard kinds
require a gesture auxiliary. CLOSE, STATE, DELETE_BACKWARD, DELETE_FORWARD,
UNDO and REDO have no kind-specific nonzero field. Privacy/source API/source
ABI/TextProfile digests, call_sequence and call_digest are required for every
kind. A reserved flag bit, cross-kind field or absent required value is
malformed before owner lookup.

OPEN packs initial bytes at offset 384 and the name immediately after them;
INSERT/REPLACE pack their payload at 384. Other calls have no tail. Every
slice is in range, nonoverlapping except at equal empty endpoints, and total
bytes is the 64-byte-aligned tail end with zero padding. OPEN is at most
1,004,480 bytes; all call blocks are at most 1,048,832. The call digest is
SHA-256 over the complete block with bytes 296..327 zero. The runtime verifies
it, source API, source ABI, TextProfile and privacy digests, kind-specific zero
rules, handle owner and generation before any allocation or state observation.

Every call returns one `TextSourceResultV1`: a 256-byte header, a fixed
192-byte state union, 64 zero bytes through offset 511, and optional copied
payload beginning at 512. The header is:

| Offset | Field |
|---:|---|
| 0 | abi_version:u32 = 1 |
| 4 | header_bytes:u32 = 256 |
| 8 | total_bytes:u32 |
| 12 | call_kind:u32 |
| 16 | result_sequence:u64 |
| 24 | outcome:u32 |
| 28 | status:u32 |
| 32 | diagnostic:u32 |
| 36 | flags:u32 |
| 40 | owner_handle:u64 |
| 48 | bound_editor_handle:u64 |
| 56 | auxiliary_value:u64 |
| 64 | document_generation:u64 |
| 72 | snapshot_generation:u64 |
| 80 | state_offset:u32 |
| 84 | state_bytes:u32 |
| 88 | payload_offset:u32 |
| 92 | payload_bytes:u32 |
| 96 | privacy_descriptor_digest[32] |
| 128 | source_api_digest[32] |
| 160 | source_abi_digest[32] |
| 192 | text_profile_digest[32] |
| 224 | content_digest[32] |

Flags are HAS_OWNER 1, HAS_TEXT_STATE 2, HAS_LAYOUT_STATE 4, HAS_PAYLOAD 8,
and HAS_COUNT 16. Outcomes are OPENED 1, CLOSED 2, CLOSED_WITH_FAILURE 3,
VALUE 4, COMMITTED 5, STATE_CHANGED 6, UNCHANGED 7,
INPUT_SELECTION_CHANGED 8, INPUT_COMPOSITION_CHANGED 9, INPUT_IGNORED 10,
SCHEDULED 11, PENDING 12, READY 13, COPIED 14, and FAILED 15. The maximum
result is 1,048,832 bytes. content_digest covers `total_bytes` with bytes
224..255 zero. Unused union/tail/padding bytes are zero.

`TextSourceStateV1`, selected by HAS_TEXT_STATE, is 192 bytes at offset 256:
document_generation:u64 at 0, snapshot_generation:u64 at 8, utf8_bytes:u64 at
16, scalar_count:u64 at 24, grapheme_count:u64 at 32, hard_line_count:u64 at
40, paragraph_count:u64 at 48, selection_generation:u64 at 56,
anchor_grapheme:u64 at 64, focus_grapheme:u64 at 72, anchor_affinity:u32 at
80, focus_affinity:u32 at 84, flags:u32 at 88, reserved_zero:u32 at 92,
source_document_digest[32] at 96, text_profile_digest[32] at 128, and
reserved_zero[32] at 160. Flags are COMPOSING 1, CAN_UNDO 2 and CAN_REDO 4.
It deliberately carries no byte offset.

`TextSourceLayoutStateV1`, selected by HAS_LAYOUT_STATE, is 192 bytes at
offset 256: request_generation:u64 at 0, document_generation:u64 at 8,
snapshot_generation:u64 at 16, visual_line_count:u64 at 24,
glyph_run_count:u64 at 32, glyph_count:u64 at 40, caret_stop_count:u64 at 48,
display_list_generation:u64 at 56, layout_document_handle:u64 at 64,
layout_document_bytes:u64 at 72, layout_document_digest[32] at 80,
source_document_digest[32] at 112, and reserved_zero[48] at 144. The compiler
copies only the first eight public fields; the hidden handle/digests are
validation witnesses and never become source fields.

Legal combinations are closed:

- `OPEN`: success is `OPENED` with `HAS_OWNER|HAS_TEXT_STATE`; owner is a new
  editor and bound editor equals it. Failure is `FAILED` with no flags/handles.
- `CLOSE`: success is `CLOSED` with no flags/handles. Failure is
  `CLOSED_WITH_FAILURE`, a non-OK status and no flags/handles; the input owner
  remains consumed.
- `STATE`: success is `VALUE|HAS_TEXT_STATE`; failure is only `FAILED`.
- focus, selection, move, mutate, undo, redo and layout-cancel: success is
  `COMMITTED`, `STATE_CHANGED` or `UNCHANGED` with `HAS_TEXT_STATE`; failure is
  only `FAILED`.
- `INPUT_APPLY`: success is `COMMITTED`, `INPUT_SELECTION_CHANGED`,
  `INPUT_COMPOSITION_CHANGED` or `INPUT_IGNORED` with `HAS_TEXT_STATE`; failure
  is only `FAILED`.
- `LAYOUT_START`: success is `SCHEDULED|HAS_OWNER`; owner is a job bound to
  the input editor. Failure is only `FAILED`.
- `LAYOUT_POLL`: success is `PENDING|HAS_OWNER` returning the same job, or
  `READY|HAS_LAYOUT_STATE`. Failure is only `FAILED`; ready/failure consumes
  the job.
- `COPY_UTF8`: success is `COPIED|HAS_COUNT|HAS_PAYLOAD`; auxiliary equals
  payload bytes. Failure has no payload and leaves the destination unchanged.
- clipboard: success is `COMMITTED`, `STATE_CHANGED` or `UNCHANGED` with
  `HAS_TEXT_STATE`; failure is only `FAILED`.

Every success has status OK and diagnostic zero. FAILED and
CLOSED_WITH_FAILURE have one non-OK TextStatusV1 and exactly this diagnostic:
INVALID admits INVALID_UTF8, INVALID_SCALAR or INVALID_BOUNDARY; INVALID_STATE
requires IME_STATE; STALE_GENERATION requires STALE_INPUT; PROCESS_LIMIT
admits DOCUMENT_LIMIT, PARAGRAPH_LIMIT, GRAPHEME_LIMIT, HISTORY_LIMIT,
SNAPSHOT_LIMIT, GLYPH_LIMIT or GENERATION_LIMIT; CANCELED requires
LAYOUT_CANCELED. PRIVACY_DENIED requires PRIVACY; OS_ERROR requires
HOST_CAPABILITY;
ABI_MISMATCH requires DIGEST; CORRUPT admits DIGEST or INTERNAL_INVARIANT; and
UNSUPPORTED admits UNSUPPORTED_SCRIPT, UNSUPPORTED_FONT or HOST_CAPABILITY.
EVENT_OVERFLOW, DEADLINE, HOST_DEAD and BUSY require diagnostic zero because
their status is already the complete public failure. Every other pair rejects.
Failure owner/state/payload/count flags are zero. Result sequence and call kind
equal the call; source API, source ABI, TextProfile and privacy digests equal
the call/runtime authorities; and every reported generation equals the
resolved live records. A public enum is constructed only after the complete
result validates. For COPY_UTF8 the compiler then copies the staged payload to
`out` atomically; inadequate output capacity returns PROCESS_LIMIT with
DOCUMENT_LIMIT and writes zero bytes.

Header generations are also closed. HAS_TEXT_STATE or HAS_LAYOUT_STATE
requires the header generations to equal its union. SCHEDULED and PENDING use
the bound job's document and base-snapshot generations; COPIED uses the
resolved editor document and snapshot generations. CLOSED,
CLOSED_WITH_FAILURE and FAILED require both header generations zero. Every
source-raised nonzero generation satisfies the positive-i64 rule above.

Malformed size, status/outcome/flag combination, digest, owner return,
generation, zero field, padding, state or payload is ABI corruption. The
wrapper constructs no source owner and invokes the sealed internal
`u32 __tetra_surface_text_result_abort_v1(const_u8_ptr result, u32 bytes)`
(wasm32 uses two i32 parameters). The runtime release-closes the privacy
domain, cancels/scrubs the generation and acknowledges terminal cleanup. Only
then may the wrapper return `failed(abi_mismatch)`; missing/invalid abort ack
terminates the process target. The source API descriptor digest and the
physical ABI descriptor digest are separate exact digests in section 7 and
both are embedded in compiler, runtime object, stdlib interface, release
manifest and every TE-V1 intrinsic-ABI receipt. The source API descriptor is
the 29 exact `source_api|` rows, 5,594 bytes, SHA-256
`3902d4a27ebfbe403431cc385c5dca1104358e47b5e903b88334b9213d3bdcda`;
the source ABI descriptor is the 13 exact `source_abi|` rows, 3,863 bytes,
SHA-256
`b412ff1066c0281d72b1ecee3c593d3139cfc1d784f8ce107c9327f180429a34`.

## 7. Canonical physical-contract preimage

The canonical preimage is exactly the UTF-8 bytes between the next opening
delimiter line and its closing delimiter line, excluding both delimiters. It
uses LF endings and includes the LF immediately before the closing delimiter.
There is no BOM and no whitespace normalization.

```text
tetra.surface.text-editing.v1
status|DECIDED
decision|TD-007-T
abi_version|1
encoding|utf-8-lf-final-lf
integer_encoding|little_endian_twos_complement_checked
digest|sha256_raw_32
self_digest_rule|sha256_exact_canonical_preimage
surface_display_list_contract_sha256|5a8e87a89361fb5f80901c7608c90eeb29a6a63fb651b962ed37ff2d5fc1066c
surface_execution_descriptor_sha256|58ec85cdab3a7c347fc25de04c6ccfbaf12eed085e6a15bf0e74e2f2bccab3a2
surface_web_host_contract_sha256|a0c48e644d792e6b97d50917c1c4417336f2db3119a0d9b1231c5af17291536d
surface_web_semantic_mirror_contract_sha256|59e910ae30e0e0e577333929e98b39ebda361baf2c6d3e58559ea11a34f31a3c
security_privacy_source_sha256|3ce71a57246be3d6167dca06dd2738d44be6512a8fa400244eb20aa20c105403
memory_domain_binding_sha256|b0a530765d19bc75f220b658c5952c81be54554d9bbda58f7e93595af0bc52f9
memory_typed_owner_directory_layout_sha256|b284953b62534e7bb3c0562e84420b63ec8d6892bbba949eb3d80756a6cdfcb4
memory_domain_owner_layout_sha256|61b543a8915c53d8942166c17ed38aa0bd01aad76005ea0b1ccf6694261e3b49
a11_environment_lock_selfzero_sha256|2895209ad9f8df564be1236bd3306a03c8f465ab944ac4c9bcd9c5ecd14a2309
unicode_version|17.0.0
unicode_manifest_format|relative_path_pipe_decimal_bytes_pipe_lowercase_sha256_lf_sorted_bytewise
unicode_manifest_bytes|1704
unicode_manifest_sha256|32fbfc76a7d2b564e4da2612d5d4e4b3c7051a662d2389bb13130c36e71247e4
unicode_file|ArabicShaping.txt|41441|39afa01e680e27d0fd10b67a9b27be13fbaa3d0efecfb5be45991de9a0d267d0
unicode_file|BidiBrackets.txt|8891|dadbaf38a0d0246e5b805bf8725cb81b7c621f93d030595635f5ba2c2f179428
unicode_file|BidiCharacterTest.txt|6880771|a3e6e905ab5afbe318a96df5401d0372a04cd73ef139ab5e3cf0ae241c255488
unicode_file|BidiMirroring.txt|26827|a2f16fb873ab4fcdf3221cb1a8a85a134ddd6ed03603181823ff5206af3741ce
unicode_file|BidiTest.txt|7959988|888bdfc8090652272d1f859cdb00ae659e2dc6c26740be61ef1d03998a687620
unicode_file|DerivedCoreProperties.txt|1134783|24c7fed1195c482faaefd5c1e7eb821c5ee1fb6de07ecdbaa64b56a99da22c08
unicode_file|LineBreak.txt|263180|e6a18fa91f8f6a6f8e534b1d3f128c21ada45bfe152eb6b1bcc5e15fd8ac92e6
unicode_file|PropertyValueAliases.txt|81858|64e9a5f76f7a1e8b5a47d6a1f9a26522a251208f5276bdfa1559dac7cf2e827a
unicode_file|ScriptExtensions.txt|20707|ec2107e58825a1586acee8e0911ce18260394ac8b87e535ca325f1ccbeb06bc6
unicode_file|Scripts.txt|192460|9f5e50d3abaee7d6ce09480f325c706f485ae3240912527e651954d2d6b035bf
unicode_file|UnicodeData.txt|2198209|2e1efc1dcb59c575eedf5ccae60f95229f706ee6d031835247d843c11d96470c
unicode_file|auxiliary/GraphemeBreakProperty.txt|99377|d6b51d1d2ae5c33b451b7ed994b48f1f4dc62b2272a5831e7fd418514a6bae89
unicode_file|auxiliary/GraphemeBreakTest.txt|126570|e2d134d2c52919bace503ebb6a551c1855fe1a1faec18478c78fff254a1793ec
unicode_file|auxiliary/LineBreakTest.txt|3166819|e69884e0dde6a8724873f885d68c52dc14518abf9ae4ca9e2283b8773db3b752
unicode_file|auxiliary/WordBreakProperty.txt|114445|72274cac1e6b919507db35655c3e175aa27274668a1ece95c28d2069f2ad9852
unicode_file|auxiliary/WordBreakTest.txt|322136|1de23a75f37904abc7d206239ee8d34f8fdf0fb4ab32a7174dfbabbde25419b2
unicode_file|emoji/emoji-data.txt|107324|2cb2bb9455cda83e8481541ecf5b6dfda66a3bb89efa3fa7c5297eccf607b72b
unicode_file|extracted/DerivedBidiClass.txt|173433|4867b4b7f0731ed1bfcd34cc6251211ff1542541fce0734b6fbda139ee80b3a4
font_package|fonts-dejavu-core|2.37-8|835172|40049660c194f3b8a2541fc7369efebb10e9f94bdac836a2f38fafedd10fa73a
font_file|DejaVuSans.ttf|759720|ae7b7855e115a5966d8b1b3f80f254ccc117ec86f9965e202ee2940453837280
font_rule|verify_deb_bytes_then_exact_data.tar.zst_font_path_then_font_bytes;exact_packaged_bytes_only_no_discovery_no_fallback
opentype_spec|1.9.1|official_Microsoft_Learn_markdown_bundle_exact_manifest_below
opentype_source_manifest|tetra.opentype.source-lock.v1|1682|0fea69f80664e053570b163901edccc46123cedd76b64338e0bfed0b63dada58|pages=14|page_bytes_total=512012
opentype_page|chapter2.md|110217|a72a874601db25ab30bc076220558587fcb199c615465e7112eb056386f95967|54f34ea45cd132f2739b100b600b6f2cac540708
opentype_page|cmap.md|41492|4e0df7a6f100e6f26835affb24f5dea173c1dc7eafbe6359407a83bf5f847643|810414e13e39f68adfb5f12d525e6b50c850fbbc
opentype_page|gdef.md|31721|77201aafd9ba5ddd06b17d964aef7e18637a997a30b2b347f39babd1ea8b3266|810414e13e39f68adfb5f12d525e6b50c850fbbc
opentype_page|glyf.md|28350|f4e1b3fa054dde5c59d2cc278643615deb9e52209d96451269b14741803fffad|810414e13e39f68adfb5f12d525e6b50c850fbbc
opentype_page|gpos.md|119141|589f3e161a9e181ea3e5feaa9e2619c0aa2f320612d0601accfd14a6ed348db8|810414e13e39f68adfb5f12d525e6b50c850fbbc
opentype_page|gsub.md|71378|7ff410c9ab44b5b4b0dc92de46c964803e0a5354a3e45db7acce7af6aed804f6|810414e13e39f68adfb5f12d525e6b50c850fbbc
opentype_page|head.md|9559|3d5aa6d1d1d010f1bef646904333d609e30923a60a976ad1d19e1c0f2900f8a1|810414e13e39f68adfb5f12d525e6b50c850fbbc
opentype_page|hhea.md|5074|aaee9b633ca70d3251641bf8dbb3024846fc18d8d0a298b7c9e9abcb9d528949|810414e13e39f68adfb5f12d525e6b50c850fbbc
opentype_page|hmtx.md|6982|3742d19a6ba88c8019fda9e6f713acbcb9bce9873b98c51c939f4e218b9f9156|810414e13e39f68adfb5f12d525e6b50c850fbbc
opentype_page|kern.md|10325|2e5b9921c556c806f314e1a03ed0d05ac5f36bf7b81fe9d5e637f35bca8b2747|810414e13e39f68adfb5f12d525e6b50c850fbbc
opentype_page|loca.md|3368|88653773c55306070b22b39ac4efd834a979273cbd405115f735b7e60c878adb|810414e13e39f68adfb5f12d525e6b50c850fbbc
opentype_page|maxp.md|3725|0d1a5137ceb08db95e383301c754f3e29e6424eba4ad206f42970281b21af2e6|7a06e1def6e2f40e43dc8897e5372614bcc413f6
opentype_page|otff.md|31465|41922e16d5ddc92d2287f72b9a25af7103bb71a1659df9f544efdf496271b411|9fd3f7b24062807b6359a7d0b9b8c9ebef16677c
opentype_page|recom.md|39215|f75b5d06616a747182382e8269e57324bf0786e6b4d3138824574d3911edcc5f|810414e13e39f68adfb5f12d525e6b50c850fbbc
opentype_acquisition_rule|GET_learn.microsoft.com_exact_slug_Accept_text_markdown_HTTP200_exact_Content-Type;source_path_exact_typographydocs/opentype/spec/<manifest_filename>;verify_page_bytes_sha_git_commit_id_source_path;retain_content_addressed_release_bundle;no_mirror_HTML_PDF_newer_page_or_unverified_GitHub_fallback
dejavu_table|GDEF|658|0a7017ecf3ae8bff4441bd6aea721fb435602240707b48592756424817f13e9b
dejavu_table|GSUB|5598|f795122722ca922dbbd0fd2589ba5b29f3dea94d1b9c7548ea296aca156fe05c
dejavu_table|GPOS|40586|0c7e4d2914e5fa09454e6fbfadb8c9f249309495563be80c94223a306a892c1b
dejavu_table|kern|16380|93682eebd3413472a4275629d6dc80afdc4d1f752756fde7fe6c079d365124e2
font_profile|sfnt=00010000|bytes=759720|tables=20|whole_sum=b1b0afba|directory_exact_FFTM_a1f9a1d6_28_332,GDEF_8eec94c3_658_360,GPOS_5680c435_40586_1020,GSUB_c1d04059_5598_41608,MATH_a732387d_1598_47208,OS2_592d762d_86_48808,cmap_f209532d_7056_48896,cvt_00691d39_510_55952,fpgm_7134766a_171_56464,gasp_00070007_12_56636,glyf_07202840_557508_56648,head_27594c50_54_614156,hhea_0d9f1fcb_36_614212,hmtx_25a2dbe7_24982_614248,kern_0c99083b_16380_639232,loca_612061cc_25016_655612,maxp_1cda0671_32_680628,name_1f6f4da3_15624_680660,post_49229654_62052_696284,prep_3b07f100_1384_758336
font_profile|head=unitsPerEm2048,flags001f,indexToLocFormat1,glyphDataFormat0|maxp=num6253,points852,contours43,compositePoints104,compositeContours12,zones2,twilight16,storage153,functionDefs8,instructionDefs0,stack1045,instructions534,components8,depth4
font_profile|hhea=version1,ascent1901,descent-483,lineGap0,advanceMax3838,hmetrics6238|hmtx=6238_long_plus15_lsb
font_profile|cmap=0_3_f4_5370,0_4_f12_5918,1_0_f6_227,3_1_f4_5370,3_10_f12_5918|select3_10|0_4_identical|others_validate_only|missing_visible_glyph_unsupported
font_profile|loca=long,6254,monotonic,final557508|glyf=simple3583,composite2607,empty63|simple_flags_bits0_5|max_points852,max_contours43,max_instruction534|instructions_validate_ignore
font_profile|composite_masks_hex=1003,1006,1007,1022,1026,1027,1106,1107,1206,1207,1226,1227,1306|XY_only,no_transform,max8,depth4,acyclic
font_profile|GDEF=1.0|GlyphClassDef_f2=base6026,ligature54,mark170|Attach_absent|LigCaret_coverage_f2_count0_ligglyph0|MarkAttach_f2=1x37,2x37,3x1,4x1|no_marksets_varstore
font_profile|GSUB=1.0,scripts20,features29,lookups40,langsys36|types=1f1x10,1f2x13,3f1x1_unreachable_lookup30,4f1x12,6f2x13|ligatures70,maxcomponents3|flags=0000,0001,0009
font_profile|GSUB_context=rules25,coverageMax122,classEntries249,classMax4,backtrackMax3,input1,lookaheadMax3,subst1,sequence0,referencedType1,depth1,acyclic|Coverage1_2|ClassDef1_2
font_profile|GPOS=1.0,scripts20,features9,lookups16,langsys33|type2f2x2=53x80_and5x2,value1_0004,value2_0000|type4f1x11,type5f1x3,type6f1x6|flags=0000,0001,0004
font_profile|GPOS_marks=classCount1,ligComponentsMax2,coverageMax631,classEntries183,classMax79|ValueRecords4250_XAdvance_only|anchors=3173,f1_3147,f2_26,maxPoint35|no_f3_device_variation_extension
font_profile|kern=version0,subtables1,format0,coverage0001,pairs2727,sorted_unique,validate_never_execute
font_profile|scripts=DFLT,latn,grek,cyrl,armn,hebr,arab,geor|languages=und,en,uk,el,hy,he,ar,ka_all_DefaultLangSys|no_script_fallback|GSUB_required_then_ccmp,locl,isol,fina,medi,init,rlig,rclt,calt,liga,clig|disabled=aalt,case,dlig,hlig,salt|GPOS=curs,kern,mark,mkmk
font_profile|reject=hash_directory_checksum_overlap_count_offset_coverage_class_tag_index_cycle_cap_or_unlisted_version_type_format_flag_table_drift;startup_before_editor;no_repair_skip_or_fallback
font_profile_descriptor|tetra.opentype.dejavusans-layout-profile.v1|rows=14|bytes=2890|sha256=62750cbd03b88d85f9551387f1bd5795ec554c0b12750f9385210fc8fde0d592|preimage=all_canonical_rows_with_first_field_exactly_font_profile_in_order_each_with_LF
harfbuzz_oracle|14.2.1|tag_object=77a832110d40b0179636f5be8f8781f8299d7e50|commit=56feae4035bdd48f62ba2b8d8c16232d4d89b3a4|bytes=37415150|sha256=3c2a9006a7e1bf58737e557014d7882c554c628fb379a9f00008f5ea53dbbdfb|entries=3888|prefix=harfbuzz-14.2.1/
harfbuzz_acquisition_rule|request=https://github.com/harfbuzz/harfbuzz/archive/refs/tags/14.2.1.tar.gz|exactly_one_redirect=https://codeload.github.com/harfbuzz/harfbuzz/tar.gz/refs/tags/14.2.1|commit_direct_archive_forbidden
freetype_oracle|VER-2-14-3|tag_object=c740f0fda4274d6ffd2e5b64a25b06ef69803a07|commit=0a0221a1347e2f1e07c395263540026e9a0aa7c7|bytes=2517889|sha256=11cd478953fc1d382f20a233b8e2aed6c31b47cbf0568c4bdb3334bcc1550698|entries=818|prefix=freetype-0a0221a1347e2f1e07c395263540026e9a0aa7c7/
freetype_acquisition_rule|request=https://gitlab.freedesktop.org/freetype/freetype/-/archive/0a0221a1347e2f1e07c395263540026e9a0aa7c7/freetype-0a0221a1347e2f1e07c395263540026e9a0aa7c7.tar.gz|zero_redirects
oracle_rule|verify_tag_object_commit_redirect_destination_count_bytes_sha_safe_paths_entry_count_prefix;official_origins_only;offline_golden_only;absent_production_link_load_call_graph
wayland_protocols|1.49|ee78491a237eaff9389a0ccf8680521d074407d3
wayland_text_input_v3_xml|28120|160815cda13c285a30df1971d8f0a5b3aac07071537df59916d2f748b18e4f59
editcontext_revision|de324390a56499051e76cb17d38b7daa4cc2c5ec
editcontext_spec_index_html|71999|913ec72b6d5b5fb73236e4b27e69c96a11de46927b3aa7a0407672789f717a56
editcontext_stale_webidl_rejected|2354|1bc427a7a03789d67defbc5b1c3e2a2ef2e6dcb021c22aa0817e76d9cc39bd4c
chromium_editcontext_commit|6b3fa66a923a9442c8ab0bc71b4b41ff24528d3b
chromium_edit_context_idl|1522|60ddbc698a9d12873d019eed64d93bceb313d43d759b3411473e4f221eaebae3
chromium_edit_context_cc|38772|e588da0efc79bc3a03976d9e68197a2422a24d04104f48d620632316882cf60f
chromium_edit_context_h|15687|4157ed1b93db4414755cb1e5aed3b537645fc835ab47bb425f0162f536462acc
chromium_html_element_idl|4605|6c941329d64a8ebff6661344f2cbf3d6acc86a9632816e69b47bda77ebde5610
web_profile|Chrome_for_Testing_148.0.7778.97_EditContext_TD-007-WM_semantic_mirror
web_binary|revision1610480|archive_sha256=8a760543807c67d3836d530cc4bc2e39c93e217f1629ec6ea311415fdfa21a75
a11_text_profile|A11-TEXT-SWAY19-v1|CAP-A11-TEXT-SWAY19-V1
sway|1.9|1a3cfc50c15124c2be18c025e609112ee15de4aa|5582007|1cb514c03c3b12f96ee57c9b69616c7aa7503c38dc3112d055e0566b65780f3c
wlroots|0.17.1|3f2aced8c6fd00b0b71da24c790850af2004052b|608140|299b3f25fd244718b09c3441cb44a4b1b0600d948ca1b9484efd645873902957
sway_server_c|14440|62dc0320adab0bca2c1f8a87151455c429955d9b190610f46b5eaf0914f6c366
wlroots_text_input_v3_c|11529|839d55ff3fec63d1db3c914091579c57dda0ac5d21977de416b9cfbe6b2cbaaa
a11_text_receipt_rule|real_input_method_v2_process;registry_zwp_text_input_manager_v3;negotiated_version1;archive_source_executable_shared_object_boot_machine_and_trace_digests;no_mock_or_synthetic_global
production_text_engine|Tetra_owned_safe_bounded_unicode_opentype_shaper_and_raster_v1
supported_scripts|Common,Inherited,Latin,Greek,Cyrillic,Armenian,Hebrew,Arabic,Georgian
supported_ui_locales|en-US,uk-UA
supported_text_languages|und,en,uk,el,hy,he,ar,ka
unsupported_profile|all_other_scripts_fonts_vertical_text_color_glyphs_hyphenation_rich_text
normalization_rule|preserve_scalar_sequence_and_utf8_encoding;CRLF_and_CR_to_LF_on_external_ingress_only;no_NFC_NFD_NFKC_NFKD
scalar_rule|valid_Unicode_scalar;reject_surrogate_noncharacter_NUL_and_C0_C1_except_TAB_LF
grapheme_rule|UAX29_extended_grapheme_Unicode17_full_paragraph_resegment
word_rule|UAX29_word_boundaries_Unicode17_then_clamp_to_extended_grapheme_boundaries
bidi_rule|UAX9_Unicode17_full_paragraph;AUTO_first_strong_then_LTR;isolates_supported;embedding_depth_max125
line_rule|UAX14_Unicode17_default;TAB_stop_4_spaces;no_hyphenation;emergency_break_only_at_grapheme_boundary
shape_features|ccmp,locl,isol,fina,medi,init,rlig,rclt,calt,liga,clig,curs,kern,mark,mkmk
shape_rule|logical_graphemes_to_bidi_runs_to_script_runs_to_OpenType_GSUB_GPOS_to_visual_glyphs
password_render_rule|source_segmentation_positions_history_exact;shape_one_Uplus2022_per_nonLF_grapheme;LF_zero_advance_break;TAB_combining_preedit_same_mask;PASSWORD_MASKED_snapshot_and_PASSWORD_MASK_runs;no_source_dependent_glyph_to_DisplayList
script_itemization_rule|ScriptExtensions_intersect_supported;Inherited_base_then_preceding_then_following_then_Common;Common_nearest_explicit_same_bidi_run_tie_preceding_then_Common;script_language_level_paragraph_change_ends_run
arabic_join_rule|skip_Transparent;logical_A_B_join_if_A_in_D_L_C_and_B_in_D_R_C;ZWNJ_U_breaks;ZWJ_C;forms_none_isol_preceding_only_fina_following_only_init_both_medi;one_form_mask
opentype_script_tags|Common=DFLT|Inherited=DFLT|Latin=latn|Greek=grek|Cyrillic=cyrl|Armenian=armn|Hebrew=hebr|Arabic=arab|Georgian=geor
opentype_language_rule|all_TextLanguageV1_use_DefaultLangSys;no_font_specific_LangSysRecord;locl_inactive
opentype_lookup_registry|GSUB_type1_formats1_2_type4_format1_type6_format2;type3_format1_lookup30_validate_unreachable;GPOS_type2_format2_type4_5_6_format1;Coverage1_2;ClassDef1_2;Anchor1_2;context_depth1_no_cycle;no_Device_VariationIndex_extension_mark_filtering_reserved_or_high_byte_filter
opentype_lookup_flags|GSUB=0000_0001_0009|GPOS=0000_0001_0004|RIGHT_TO_LEFT_ignored_except_GPOS_type3_absent
opentype_active_GSUB|DFLT=1,4,8,10,12,34-39|latn=3,4,18,32-39|grek=3,4,32-39|cyrl=3,4,32-39|armn=4,34-39|hebr=2,4,5,31,34-39|arab=2,4,9,11,13-17,19,31,34-39|geor=4,34-39
opentype_active_GPOS|DFLT=15|latn=4,12-15|grek=4,12,13,15|cyrl=4,12,13,15|armn=15|hebr=5-9,15|arab=0,1,5-9,15|geor=15
opentype_lookup_rule|required_stage_then_frozen_Tetra_feature_stages;within_stage_union_deduplicate_ascending_numeric_LookupList_index;lookup_full_glyph_sequence;subtables_font_order_first_match;context_records_font_order;unlisted_feature_or_lookup_never_executes;checked_Q26.6
opentype_kern_rule|all_supported_resolved_GPOS_kern_features_nonempty;legacy_kern_entirely_ignored;no_per_pair_fallback
raster_rule|glyf_simple_composite_only;no_hinting_no_bitmap_no_SVG_no_color;Q16.16_transform;quadratic_flatness_max_abs_second_difference_at_most1024;midpoint_ties_away;depth_max16;nonzero_winding_half_open_y_strict_positive_x_checked_i128;8x8_centers_2i_plus1_over16;A8_floor_covered_times255_plus32_over64;no_gamma
handle_rule|u64_generation_high32_slot_plus_one_low32;zero_null;generation_nonzero_nonwrapping;exhaustion_retires
TextEditorStateV1|EMPTY=0|READY=1|EDITING=2|COMPOSING=3|PUBLISHING=4|DRAINING=5|CLOSED=6|RETIRED=7
TextDocumentFlagsV1|READ_ONLY=1|MULTILINE=2|PASSWORD=4|A11Y_AUTHORIZED=8
TextAffinityV1|UPSTREAM=1|DOWNSTREAM=2
TextRopeKindV1|INTERNAL=1|LEAF=2
TextRopeNodeFlagsV1|ROOT=1
TextChunkFlagsV1|LIVE_TEXT=1|HISTORY=2|COMPOSITION=4|CLIPBOARD=8|STAGED=16|RETIRED=32
TextBlobFlagsV1|HISTORY=1|COMPOSITION=2|CLIPBOARD=4|STAGED=8|RETIRED=16
TextHistoryKindV1|TYPE=1|PASTE=2|CUT=3|DELETE=4|REPLACE=5|IME_COMMIT=6
TextHistoryFlagsV1|COALESCED=1
TextInputKindV1|TEXT_INSERT=1|IME_START=2|IME_UPDATE=3|IME_COMMIT=4|IME_CANCEL=5|SELECTION_SET=6|DELETE_SURROUNDING=7|FOCUS_LOST=8|WAYLAND_DONE=9|WEB_EDIT_REQUEST=10
TextInputFlagsV1|COMPOSING=1|MULTILINE=2|USER_GESTURE=4|CURSOR_HIDDEN=8
TextOffsetUnitV1|UTF8_BYTES=1|UTF16_CODE_UNITS=2
TextImeContextFlagsV1|PASSWORD_REDACTED=1|HAS_SURROUNDING=2
TextImeStateV1|IDLE=0|STARTING=1|COMPOSING=2|COMMITTING=3|ROLLING_BACK=4|CLOSED=5|RETIRED=6
TextImePlatformV1|WAYLAND_TEXT_INPUT_V3=1|WEB_EDITCONTEXT=2
TextClipboardOperationV1|COPY=1|PASTE=2|CUT=3
TextScriptV1|COMMON=0|INHERITED=1|LATIN=2|GREEK=3|CYRILLIC=4|ARMENIAN=5|HEBREW=6|ARABIC=7|GEORGIAN=8
TextLanguageV1|UND=0|EN=1|UK=2|EL=3|HY=4|HE=5|AR=6|KA=7
TextDirectionV1|LTR=1|RTL=2
TextLayoutRequestFlagsV1|MULTILINE=1|PASSWORD=2|SOFT_WRAP=4|BASE_DIRECTION_EXPLICIT=8
TextLayoutSnapshotFlagsV1|BASE_RTL=1|SOFT_WRAP=2|COMPOSITION_OVERLAY=4|PASSWORD_MASKED=8
TextVisualLineFlagsV1|HARD_BREAK=1|EMERGENCY_BREAK=2|LAST_PARAGRAPH_LINE=4
TextGlyphRunFlagsV1|RTL=1|LIGATURE=2|MARKS=4|COMPOSITION=8|PASSWORD_MASK=16
TextCaretStopFlagsV1|PRIMARY=1|LIGATURE_DERIVED=2
TextSnapshotSectionKindV1|UTF8=1|GRAPHEME_OFFSETS_U32=2|BIDI_LEVELS_U8=3|BIDI_RUNS=4|VISUAL_LINES=5|GLYPH_RUNS=6|GLYPH_INSTANCES=7|CARET_STOPS=8|HIT_TEST_CELLS=9
TextA11yRoleV1|TEXTBOX=1
TextA11yStateFlagsV1|FOCUSED=1|EDITABLE=2|MULTILINE=4|READ_ONLY=8|PASSWORD=16|INVALID=32|REQUIRED=64|COMPOSING=128|PROTECTED_VALUE=256
TextA11yEventFlagsV1|USER_INITIATED=1|COALESCED=2
TextA11yEventKindV1|NODE_CREATED=1|TEXT_CHANGED=2|SELECTION_CHANGED=3|CARET_MOVED=4|COMPOSITION_CHANGED=5|STATE_CHANGED=6|BOUNDS_CHANGED=7|FOCUS_GAINED=8|FOCUS_LOST=9|NODE_DESTROYED=10
TextChargeClassV1|LIVE_TEXT=1|ROPE_CONTROL=2|HISTORY=3|COMPOSITION_IME=4|LAYOUT=5|A11Y=6|CLIPBOARD_HOST_COPY=7|TRANSACTION_SCRATCH=8
TextProcessGovernorV1|bytes=64|align=64|count=1
TextProcessGovernorV1|0:text_bytes:atomic_u64|8:cap_bytes:u64_const134217728|16:domain_count:u32_const14|20:class_count:u32_const8|24:reserved_zero:bytes40
TextDomainGovernorV1|bytes=128|align=64|count=14|index_equals_Surface_owner_ordinal
TextDomainGovernorV1|0:ordinal:u32|4:reserved_zero0:u32|8:domain_bytes:u64|16:class_bytes:u64[8]_TextChargeClassV1_order|80:cap_bytes:u64_const100663296|88:reserved_zero1:bytes40
TextStatusV1|OK=0|INVALID=1|INVALID_STATE=2|STALE_GENERATION=3|PROCESS_LIMIT=4|EVENT_OVERFLOW=5|CANCELED=6|DEADLINE=7|PRIVACY_DENIED=8|HOST_DEAD=9|OS_ERROR=10|ABI_MISMATCH=11|CORRUPT=12|UNSUPPORTED=13|BUSY=14
TextDiagnosticV1|INVALID_UTF8=0x54580001|INVALID_SCALAR=0x54580002|INVALID_BOUNDARY=0x54580003|UNSUPPORTED_SCRIPT=0x54580004|UNSUPPORTED_FONT=0x54580005|DOCUMENT_LIMIT=0x54580006|PARAGRAPH_LIMIT=0x54580007|GRAPHEME_LIMIT=0x54580008|HISTORY_LIMIT=0x54580009|SNAPSHOT_LIMIT=0x5458000a|GLYPH_LIMIT=0x5458000b|STALE_INPUT=0x5458000c|IME_STATE=0x5458000d|PRIVACY=0x5458000e|HOST_CAPABILITY=0x5458000f|DIGEST=0x54580010|INTERNAL_INVARIANT=0x54580011|LAYOUT_CANCELED=0x54580012|GENERATION_LIMIT=0x54580013
source_api|module_path=$TETRA_STDLIB/lib/core/widgets/text_editor.tetra|module=lib.core.widgets.text_editor|resolved_under_signed_root|AST_descriptor_exact|extra_public_symbol_or_body_reject
source_api|registry_types=text.editor,text.layout_job,text.input_event,surface.user_gesture|kind=AFFINE_OPAQUE_U64_V1|no_source_declaration_constructor_literal_cast_default_compare_serialize_global_capture_actor_task_or_cross_thread
source_api|restricted_decl=@surface_text_intrinsic(DQUOTE_exact_registry_name_DQUOTE)_NEWLINE_optional_pub_func_header_NEWLINE_uses_NEWLINE_privacy_NEWLINE_no_colon_or_body|verified_module_only
source_api|TextAffinity=upstream,downstream|TextBaseDirection=automatic,ltr,rtl|TextLanguage=und,en,uk,el,hy,he,ar,ka|TextMotion=visual_left,visual_right,visual_up,visual_down,line_home,line_end,document_home,document_end,word_previous,word_next
source_api|TextDiagnostic=invalid_utf8,invalid_scalar,invalid_boundary,unsupported_script,unsupported_font,document_limit,paragraph_limit,grapheme_limit,history_limit,snapshot_limit,glyph_limit,generation_limit,stale_input,ime_state,privacy,host_capability,digest,internal_invariant,layout_canceled
source_api|TextFailure=process_limit(TextDiagnostic),host_dead,event_overflow,privacy_denied,abi_mismatch,stale_generation,canceled,deadline,busy,unsupported(TextDiagnostic),corrupt(TextDiagnostic),invalid(TextDiagnostic)
source_api|TextEditorConfig=multiline:Bool,read_only:Bool,password:Bool,soft_wrap:Bool,base_direction:TextBaseDirection,language:TextLanguage|soft_wrap_requires_multiline|closed_fields
source_api|TextPosition=generation:i64,grapheme_ordinal:Int,affinity:TextAffinity|TextSelection=generation:i64,anchor:TextPosition,focus:TextPosition|all_generation_equal|no_byte_or_scalar_offset
source_api|TextState=document_generation:i64,snapshot_generation:i64,utf8_bytes:Int,scalars:Int,graphemes:Int,hard_lines:Int,paragraphs:Int,selection:TextSelection,composing:Bool,can_undo:Bool,can_redo:Bool
source_api|TextLayoutSpec=available_inline_px:Int,available_block_px:Int,font_size_px:Int,line_height_px:Int,origin_x_px:Int,origin_y_px:Int,device_pixel_ratio:Int,base_direction:TextBaseDirection,language:TextLanguage,soft_wrap:Bool|checked_times64_Q26.6
source_api|TextLayoutState=request_generation:i64,document_generation:i64,snapshot_generation:i64,visual_lines:Int,glyph_runs:Int,glyphs:Int,caret_stops:Int,display_list_generation:i64
source_api|source_width_rule=existing_public_i64_for_all_generations_range1_to7fffffffffffffff;physical_u64_not_source_type;next_increment_PROCESS_LIMIT_GENERATION_LIMIT_close_admission_retire_after_loans;counts_ordinals_Int_only_after_cap_and_7fffffff_check;no_2pow31_lifetime_limit
source_api|results=TextOpenResult(opened(editor,state),failed);TextCloseResult(closed,closed_with_failure);TextStateResult(value,failed);TextMutationResult(committed,state_changed,unchanged,failed);TextInputResult(committed,selection_changed,composition_changed,ignored,failed)
source_api|results_layout_read=TextLayoutStartResult(scheduled(job),failed);TextLayoutPollResult(pending(job),ready(layout_state),failed);TextReadResult(copied(Int),failed)
source_api|open=borrow_Surface,borrow_initial,config,borrow_name->TextOpenResult|effects.memory,privacy|core.surface_text_open_v1
source_api|close=consume_editor->TextCloseResult|effects.memory,capability,io,privacy|core.surface_text_close_v1
source_api|state=borrow_editor->TextStateResult|privacy|core.surface_text_state_v1
source_api|focus=inout_editor,Bool->TextMutationResult|effects.memory,capability,io,privacy|core.surface_text_focus_v1
source_api|selection=inout_editor,TextSelection->TextMutationResult|effects.memory,privacy|core.surface_text_selection_v1
source_api|move=inout_editor,TextMotion,Bool->TextMutationResult|effects.memory,privacy|core.surface_text_move_v1
source_api|mutations=insert_borrow_utf8#INSERT,replace_selection_borrow_utf8#REPLACE,delete_backward#DELETE_BACKWARD,delete_forward#DELETE_FORWARD,undo#UNDO,redo#REDO|inout_editor|TextMutationResult|effects.memory,privacy|core.surface_text_mutate_v1
source_api|copy_utf8=borrow_editor,selection,inout_u8->TextReadResult|effects.memory,privacy|core.surface_text_copy_utf8_v1|atomic_no_partial
source_api|layout_start=inout_editor,spec->TextLayoutStartResult|layout_poll=inout_editor,consume_job->TextLayoutPollResult|layout_cancel=inout_editor,consume_job->TextMutationResult|effects.memory,privacy|exact_named_intrinsics
source_api|input_apply=private_verified_module_only,inout_editor,consume_input_event->TextInputResult|effects.memory,capability,io,privacy|core.surface_text_input_apply_v1
source_api|clipboard=copy,cut,paste_each_inout_editor_consume_gesture->TextMutationResult|effects.memory,capability,io,privacy|core.surface_text_clipboard_v1#OP
source_api|privacy_clause_literal_on_every_function|hidden_checked_PrivacyDescriptor_handle|join_inputs_outputs|purposes_display_clipboard_a11y_ime|no_source_digest_descriptor_or_integer_substitute
source_api|layout_job_exclusive_child_loan|only_matching_poll_cancel_while_live|pending_returns_same_job|ready_failed_cancel_end_loan|RAII_drop_generation_cancel_scrub_credit_release|discard_pending_defined
source_api|Host_ingress=__tetra_surface_text_host_enqueue_v1|trusted_object_only|copied_authenticated_TextInputRecord_and_sealed_envelope|no_prelude_import_address_FFI_or_user_reference
source_api|diagnostics=TETRA2701_forgery,TETRA2702_owner_move_loan,TETRA2703_byte_scalar_source_offset,TETRA2704_Host_ingress_module_registry_untyped_input,TETRA2705_config_option_bound_generation_range_width_extension
source_api_descriptor|tetra.surface.text-source-api.v1|rows=29|bytes=5594|sha256=3902d4a27ebfbe403431cc385c5dca1104358e47b5e903b88334b9213d3bdcda|preimage=all_canonical_rows_with_first_field_exactly_source_api_in_order_each_with_LF
source_abi|runtime_linux_x64=__tetra_surface_text_call_v1(call_ptr:RDI,call_bytes:ESI,result_ptr:RDX,result_capacity:ECX)->EAX_result_bytes|wasm32=(i32,i32,i32,i32)->i32|internal_not_Host
source_abi|TextSourceCallV1|header384|align64|max1048832|kinds=OPEN1,CLOSE2,STATE3,FOCUS4,SELECTION5,MOVE6,INSERT7,REPLACE8,DELETE_BACKWARD9,DELETE_FORWARD10,UNDO11,REDO12,COPY_UTF813,LAYOUT_START14,LAYOUT_POLL15,LAYOUT_CANCEL16,INPUT_APPLY17,CLIPBOARD_COPY18,CLIPBOARD_CUT19,CLIPBOARD_PASTE20
source_abi|TextSourceCallV1|0:abi:u32|4:header:u32|8:total:u32|12:kind:u32|16:sequence:u64|24:editor:u64|32:aux_handle:u64|40:window:u64|48:document_gen:u64|56:selection_gen:u64|64:anchor_grapheme:u64|72:focus_grapheme:u64|80:anchor_affinity:u32|84:focus_affinity:u32|88:motion:u32|92:flags:u32
source_abi|TextSourceCallV1|96:inline:i32|100:block:i32|104:font:i32|108:line:i32|112:origin_x:i32|116:origin_y:i32|120:DPR:u32|124:base:u32|128:language:u32|132:config_flags:u32|136:out_capacity:u32|140:initial_offset:u32|144:initial_bytes:u32|148:name_offset:u32|152:name_bytes:u32|156:payload_offset:u32|160:payload_bytes:u32|164:zero:u32|168:privacy:bytes32|200:source_api:bytes32|232:source_abi:bytes32|264:text_profile:bytes32|296:call_digest:bytes32|328:zero56
source_abi|TextSourceResultV1|header256|state_union192_at256|zero64_to512|optional_payload_at512|max1048832|flags=OWNER1,TEXT_STATE2,LAYOUT_STATE4,PAYLOAD8,COUNT16
source_abi|TextSourceResultV1|0:abi:u32|4:header:u32|8:total:u32|12:kind:u32|16:sequence:u64|24:outcome:u32|28:status:u32|32:diagnostic:u32|36:flags:u32|40:owner:u64|48:bound_editor:u64|56:aux:u64|64:document_gen:u64|72:snapshot_gen:u64|80:state_offset:u32|84:state_bytes:u32|88:payload_offset:u32|92:payload_bytes:u32|96:privacy:bytes32|128:source_api:bytes32|160:source_abi:bytes32|192:text_profile:bytes32|224:digest:bytes32
source_abi|outcomes=OPENED1,CLOSED2,CLOSED_WITH_FAILURE3,VALUE4,COMMITTED5,STATE_CHANGED6,UNCHANGED7,INPUT_SELECTION_CHANGED8,INPUT_COMPOSITION_CHANGED9,INPUT_IGNORED10,SCHEDULED11,PENDING12,READY13,COPIED14,FAILED15|unique_status|closed_flag_owner_matrix
source_abi|TextSourceStateV1|bytes192|generations_counts_selection_affinity_flags_source_document_digest_text_profile_no_byte_offsets|TextSourceLayoutStateV1|bytes192|generations_counts_display_generation_hidden_aggregate_handle_bytes_and_digests
source_abi|call_matrix=OPEN_window_initial_name_config_no_editor_generation;all_others_editor_current_document_no_window;SELECTION_REPLACE_COPY_selection_pair;FOCUS_flag;MOVE_motion_extend;LAYOUT_START_geometry_DPR_base_language_softwrap;COPY_capacity;INSERT_REPLACE_payload;POLL_CANCEL_job;INPUT_event;CLIPBOARD_gesture;all_cross_kind_zero
source_abi|generation_bridge=source_i64_1_to7fffffffffffffff_zero_extend_to_u64;source_zero_negative_INVALID_INVALID_BOUNDARY;positive_stale_STALE_STALE_INPUT;success_u64_high_bit_ABI_abort;producer_next_over_max_PROCESS_LIMIT_GENERATION_LIMIT_revoke_retire;physical_zero_only_explicit_sentinel
source_abi|result_generations=text_or_layout_state_equal_union;SCHEDULED_PENDING_equal_job_document_base_snapshot;COPIED_equal_editor_document_snapshot;CLOSED_CLOSED_WITH_FAILURE_FAILED_zero
source_abi|diagnostics=INVALID:utf8_scalar_boundary;INVALID_STATE:ime_state;STALE:stale_input;PROCESS_LIMIT:document_paragraph_grapheme_history_snapshot_glyph_generation;EVENT_OVERFLOW:zero;CANCELED:layout_canceled;DEADLINE:zero;PRIVACY:privacy;HOST_DEAD:zero;OS_ERROR:host_capability;ABI_MISMATCH:digest;CORRUPT:digest_or_internal;UNSUPPORTED:script_font_or_host;BUSY:zero
source_abi|validation=complete_before_enum_or_copy;success_OK_diag0;failure_nonOK_no_owner_state_payload_count;source_api_source_abi_text_profile_privacy_digest_equal;open_scheduled_pending_only_owner_returns;copy_capacity_failure_zero_write;malformed_calls_sealed_result_abort_domain_close_scrub_ack_or_process_terminate
source_abi_descriptor|tetra.surface.text-source-abi.v1|rows=13|bytes=3863|sha256=b412ff1066c0281d72b1ecee3c593d3139cfc1d784f8ce107c9327f180429a34|preimage=all_canonical_rows_with_first_field_exactly_source_abi_in_order_each_with_LF
TextDocumentHeaderV1|bytes=256|align=64
TextDocumentHeaderV1|0:abi_version:u32|4:header_bytes:u32|8:control:atomic_u64|16:editor_handle:u64|24:document_generation:u64|32:snapshot_generation:u64|40:published_generation_handle:u64
TextDocumentHeaderV1|48:text_utf8_bytes:u64|56:scalar_count:u64|64:grapheme_count:u64|72:hard_line_count:u64|80:paragraph_count:u32|84:flags:u32
TextDocumentHeaderV1|88:anchor_byte:u64|96:anchor_grapheme:u64|104:focus_byte:u64|112:focus_grapheme:u64|120:anchor_affinity:u32|124:focus_affinity:u32
TextDocumentHeaderV1|128:history_group_count:u32|132:undo_count:u32|136:redo_count:u32|140:leaf_count:u32|144:node_count:u32|148:edge_count:u32|152:active_ime_handle:u64
TextDocumentHeaderV1|160:history_payload_bytes:u64|168:live_payload_bytes:u64|176:content_digest:bytes32|208:text_profile_digest:bytes32|240:reserved_zero:bytes16
TextDocumentHeaderV1_rule|control_bits0_7_state_bits8_15_zero_bits16_63_nonwrap_epoch;offset84_flags_sole_authority;offset40_names_complete_TextPublishedGeneration;root_handle_alone_never_published
TextRopeNodeV1|bytes=128|align=64
TextRopeNodeV1|0:abi_version:u32|4:record_bytes:u32|8:node_handle:u64|16:node_generation:u64|24:kind:u32|28:child_count:u32|32:first_edge_slot:u32|36:height:u16|38:flags:u16
TextRopeNodeV1|40:leaf_chunk_handle:u64|48:leaf_used_bytes:u32|52:subtree_paragraph_count:u32|56:subtree_utf8_bytes:u64|64:subtree_scalar_count:u64|72:subtree_grapheme_count:u64|80:subtree_hard_line_count:u64
TextRopeNodeV1|88:max_paragraph_utf8_bytes:u32|92:reserved_zero:u32|96:subtree_digest:bytes32
TextRopeEdgeV1|bytes=64|align=64|0:parent_handle:u64|8:child_handle:u64|16:prefix_utf8_bytes:u64|24:prefix_scalar_count:u64|32:prefix_grapheme_count:u64|40:prefix_hard_line_count:u64|48:ordinal:u32|52:reserved_zero:u32|56:child_generation:u64
TextChunkV1|bytes=4224|align=64|0:abi_version:u32|4:record_bytes:u32|8:chunk_handle:u64|16:generation:u64|24:used_bytes:u32|28:flags:u32|32:next_chunk_handle:u64|40:previous_chunk_handle:u64
TextChunkV1|48:privacy_descriptor_digest:bytes32|80:content_digest:bytes32|112:reserved_zero:bytes16|128:payload:bytes4096
TextBlobHeaderV1|bytes=128|align=64|0:abi_version:u32|4:record_bytes:u32|8:blob_handle:u64|16:generation:u64|24:first_chunk_handle:u64|32:last_chunk_handle:u64|40:total_bytes:u64|48:chunk_count:u32|52:flags:u32|56:privacy_descriptor_digest:bytes32|88:content_digest:bytes32|120:reserved_zero:bytes8
TextPositionV1|bytes=24|0:byte_offset:u64|8:grapheme_ordinal:u64|16:affinity:u32|20:reserved_zero:u32
TextSelectionV1|bytes=64|0:generation:u64|8:anchor:TextPositionV1|32:focus:TextPositionV1|56:flags:u32|60:reserved_zero:u32
TextHistoryEntryV1|bytes=256|align=64
TextHistoryEntryV1|0:abi_version:u32|4:record_bytes:u32|8:history_id:u64|16:group_id:u64|24:before_generation:u64|32:after_generation:u64|40:kind:u32|44:flags:u32
TextHistoryEntryV1|48:edit_start_byte:u64|56:edit_start_grapheme:u64|64:deleted_blob_handle:u64|72:deleted_bytes:u64|80:inserted_blob_handle:u64|88:inserted_bytes:u64
TextHistoryEntryV1|96:before_anchor_byte:u64|104:before_anchor_grapheme:u64|112:before_focus_byte:u64|120:before_focus_grapheme:u64|128:after_anchor_byte:u64|136:after_anchor_grapheme:u64|144:after_focus_byte:u64|152:after_focus_grapheme:u64
TextHistoryEntryV1|160:before_affinity_pair:u32|164:after_affinity_pair:u32|168:first_event_monotonic_ns:u64|176:last_event_monotonic_ns:u64|184:transaction_digest:bytes32|216:reserved_zero:bytes40
TextLayoutInputV1|header_bytes=320|align=64
TextLayoutInputV1|0:abi_version:u32|4:total_bytes:u32|8:request_generation:u64|16:editor_handle:u64|24:document_generation:u64|32:paragraph_ordinal:u32|36:flags:u32|40:paragraph_start_byte:u64|48:paragraph_utf8_bytes:u32|52:available_inline_q26_6:i32|56:available_block_q26_6:i32|60:font_size_q26_6:i32|64:line_height_q26_6:i32|68:origin_x_q26_6:i32|72:origin_y_q26_6:i32|76:device_pixel_ratio:u32|80:base_direction:u32|84:language_id:u16|86:reserved_zero:u16
TextLayoutInputV1|88:tab_spaces:u32|92:utf8_offset:u32|96:utf8_bytes:u32|100:reserved_zero:u32|104:content_digest:bytes32|136:source_document_digest:bytes32|168:style_digest:bytes32|200:text_profile_digest:bytes32|232:font_digest:bytes32|264:privacy_descriptor_digest:bytes32|296:reserved_zero:bytes24|320:utf8_payload
TextLayoutInputV1_rule|tab_spaces4;DPR1_or2;base_AUTO0_LTR1_RTL2;utf8_offset320;utf8_bytes_equals_paragraph_bytes;total_align64_zero_tail;content_sha256_selfzero104_to135;coordinator_private_unpublished_input;coordinator_local_TextLayoutJob_only;no_Kernel_job_worker_ticket_helper_or_completion
TextLayoutInputV1_bounds|available_inline_and_block_1_to262144_Q26.6;font_size_1_to65536_Q26.6;line_height_1_to262144_Q26.6;origin_each_minus262144_to262144_Q26.6
TextLayoutJobV1|bytes=256|align=64|0:abi:u32|4:record:u32|8:control:atomic_u64|16:job:u64|24:editor:u64|32:request_gen:u64|40:document_gen:u64|48:base_snapshot_gen:u64|56:stage:u32|60:substage:u32|64:paragraph:u32|68:poll_count:u32|72:byte_cursor:u64|80:scalar_cursor:u64|88:grapheme_cursor:u64|96:glyph_cursor:u64|104:record_cursor:u64|112:stage_work:u64|120:total_work:u64|128:input:u64|136:result:u64|144:digest:bytes32|176:privacy:bytes32|208:profile:bytes32|240:zero16
TextLayoutJobStateV1|FREE=0|RESERVED=1|ACTIVE=2|READY=3|CANCELED=4|FAILED=5|RETIRED=6|TextLayoutStageV1=COPY_VALIDATE1,SEGMENT2,BIDI3,ITEMIZE4,GSUB_GPOS5,LINE_CARET_HIT6,RASTER7,PACK_HASH8,VERIFY_PUBLISH9
TextLayoutJobV1_rule|digest_sha256_record_selfzero_control8_to15_and_digest144_to175;control_slot_generation;cursor_update_rehash_before_pending;exclusive_editor_child_loan
layout_poll_quantum|one_stage_only|COPY65536_bytes|SEGMENT4096_scalar_transitions|BIDI_each_substage4096_scalar_transitions|ITEMIZE4096_graphemes|GSUB_GPOS_min4096_glyph_visits_or16384_attempts|LINE_CARET_HIT4096_records|RASTER65536_units|PACK_HASH_min65536_bytes_or4096_records|VERIFY_PUBLISH_one_complete_set
layout_poll_rule|start_zero_stage_work;nonterminal_advances_at_least_one_checkpointed_unit;no_wallclock_CPU_frame_pressure_or_adaptive_batch;max_polls32768;max_work2147483648;limit_failure_cancels_children_releases_loan;paragraphs_ascending_one_input_result_pair_at_time
TextLayoutResultHeaderV1|bytes=256|align=64
TextLayoutResultHeaderV1|0:abi_version:u32|4:total_bytes:u32|8:snapshot_generation:u64|16:editor_handle:u64|24:document_generation:u64|32:paragraph_ordinal:u32|36:flags:u32
TextLayoutResultHeaderV1|40:paragraph_start_byte:u64|48:paragraph_utf8_bytes:u64|56:scalar_count:u64|64:grapheme_count:u64|72:visual_line_count:u32|76:bidi_run_count:u32|80:glyph_run_count:u32|84:glyph_count:u32
TextLayoutResultHeaderV1|88:section_count:u32|92:section_table_offset:u32|96:content_digest:bytes32|128:text_profile_digest:bytes32|160:font_digest:bytes32|192:privacy_descriptor_digest:bytes32|224:source_request_digest:bytes32
TextLayoutResultHeaderV1_rule|snapshot_generation_equals_request_generation;source_request_digest_equals_verified_request_content_digest;section_count9;section_table_offset256;coordinator_recomputes_source_bytes_scalars_graphemes_boundaries_before_accept
TextSnapshotSectionV1|bytes=64|0:kind:u32|4:flags:u32|8:offset:u32|12:bytes:u32|16:count:u32|20:stride:u32|24:reserved_zero:u64|32:digest:bytes32
TextBidiRunV1|bytes=32|0:logical_start_grapheme:u32|4:grapheme_count:u32|8:logical_start_byte:u32|12:utf8_bytes:u32|16:visual_order:u32|20:first_glyph_run:u32|24:glyph_run_count:u16|26:script_id:u16|28:embedding_level:u8|29:direction:u8|30:flags:u16
TextVisualLineV1|bytes=48|0:start_grapheme:u32|4:end_grapheme:u32|8:start_byte:u32|12:end_byte:u32|16:first_bidi_run:u32|20:bidi_run_count:u16|22:flags:u16|24:first_glyph_run:u32|28:glyph_run_count:u32|32:baseline_x_q26_6:i32|36:baseline_y_q26_6:i32|40:advance_q26_6:i32|44:block_extent_q26_6:i32
TextGlyphRunV1|bytes=48|0:logical_start_grapheme:u32|4:grapheme_count:u32|8:first_glyph:u32|12:glyph_count:u32|16:first_caret_stop:u32|20:caret_stop_count:u32|24:script_id:u16|26:language_id:u16|28:embedding_level:u8|29:direction:u8|30:flags:u16|32:font_size_q26_6:i32|36:advance_x_q26_6:i32|40:advance_y_q26_6:i32|44:baseline_shift_q26_6:i32
TextGlyphInstanceV1|bytes=24|0:font_glyph_id:u32|4:cluster_grapheme:u32|8:advance_x_q26_6:i32|12:advance_y_q26_6:i32|16:offset_x_q26_6:i32|20:offset_y_q26_6:i32
TextCaretStopV1|bytes=32|0:grapheme_ordinal:u32|4:paragraph_byte_offset:u32|8:inline_q26_6:i32|12:block_q26_6:i32|16:line_index:u32|20:visual_order:u32|24:embedding_level:u8|25:affinity:u8|26:flags:u16|28:reserved_zero:u32
TextHitTestCellV1|bytes=24|0:x0_q26_6:i32|4:x1_q26_6:i32|8:y0_q26_6:i32|12:y1_q26_6:i32|16:first_caret_stop:u32|20:caret_stop_count:u16|22:line_index:u16
snapshot_section_rule|table_256_to832;nine_ascending_once;UTF8_stride1_countbytes;GRAPHEME_OFFSETS_stride4_count_graphemes_plus1;BIDI_LEVELS_stride1_count_graphemes;remaining_strides_exact_record_bytes;section_bytes_checked_count_times_stride;offsets_align64;zero_padding;section_digest_exact_bytes;zero_count_zero_bytes_same_next_offset_sha256_empty;total_align64_after_ninth;content_sha256_selfzero96_to127
TextLayoutDocumentV1|header_bytes=320|align=64|0:abi:u32|4:total:u32|8:request_gen:u64|16:editor:u64|24:document_gen:u64|32:snapshot_gen:u64|40:paragraphs:u32|44:flags:u32|48:entry_offset:u32=320|52:entry_bytes:u32=64|56:utf8:u64|64:scalars:u64|72:graphemes:u64|80:lines:u32|84:bidi_runs:u32|88:glyph_runs:u32|92:glyphs:u32|96:carets:u32|100:hit_cells:u32|104:zero:u64|112:digest:bytes32|144:source_document:bytes32|176:profile:bytes32|208:font:bytes32|240:privacy:bytes32|272:zero48
TextLayoutDocumentEntryV1|bytes=64|0:paragraph:u32|4:flags_zero:u32|8:start_byte:u64|16:result_handle:u64|24:result_bytes:u32|28:lines:u32|32:glyph_runs:u32|36:glyphs:u32|40:carets:u32|44:hit_cells:u32|48:child_digest_prefix16
TextLayoutDocumentV1_rule|dense_paragraphs_ascending;checked_totals;digest_domain_hex=74657472612e746578742e6c61796f75742d646f63756d656e742e763100_then_total_bytes_with112_to143_zero_then_full_child_digests;exact_handle_generation_editor_document_request_profile_font_privacy_and_prefix;published_layout_handle_names_aggregate_not_child;no_partial_prefix_consumer
TextSnapshotLeaseV1|bytes=128|align=64|0:control:atomic_u64|8:snapshot_handle:u64|16:block_handle:u64|24:block_bytes:u32|28:reader_slot_count:u32=4|32:snapshot_digest:bytes32|64:reader_slots_offset:u32=128|68:flags:u32|72:admission_sequence:u64|80:generation:u64|88:reserved_zero:bytes40
TextSnapshotLeaseStateV1|FREE=0|BUILDING=1|OPEN=2|CLOSING=3|RETIRED=4|DEAD=5
TextReaderSlotV1|bytes=64|0:control:atomic_u64|8:reader_identity:u64|16:lease_generation:u64|24:reader_class:u32|28:flags:u32|32:block_handle:u64|40:block_digest_prefix:bytes16|56:reserved_zero:bytes8
TextReaderSlotStateV1|FREE=0|RESERVED=1|CLAIMED=2|RELEASED=3|RETIRED=4
TextReaderClassV1|DISPLAY=1|A11Y=2|COORDINATOR_QUERY=3|EVIDENCE=4
TextSnapshotLeaseV1_rule|four_fixed_slots_one_identity_each;release_open;close_admission_before_acquire_all_released;no_duplicate_late_or_generation_substitution;EVIDENCE_DIGEST_ONLY_zero_block_handle_no_plaintext;coordinator_only_scrub_recycle
TextPublishedGenerationV1|bytes=384|align=64|0:abi_version:u32|4:record_bytes:u32|8:publication_handle:u64|16:editor_handle:u64|24:document_generation:u64|32:snapshot_generation:u64|40:root_handle:u64|48:selection:bytes64|112:history_head:u64|120:undo_head:u64|128:redo_head:u64|136:layout_result_handle:u64|144:a11y_snapshot_handle:u64|152:composition_handle:u64|160:semantic_reservation_handle:u64|168:content_digest:bytes32|200:layout_digest:bytes32|232:a11y_digest:bytes32|264:privacy_descriptor_digest:bytes32|296:text_profile_digest:bytes32|328:aggregate_digest:bytes32|360:reserved_zero:bytes24
TextPublishedGenerationV1_digest_rule|sha256_exact384_selfzero328_to359;validate_all_child_handle_digest_zero_rules_before_hash_and_release_publish
TextPublishedGenerationV1_layout_rule|text_commit_layout_handle0_digest_zero_no_carry;layout_publish_nonzero_live_aggregate_exact_nonzero_digest_same_document_request_and_next_snapshot;zero_nonzero_mismatch_CORRUPT_prepublish
TextSemanticReservationV1|bytes=128|align=64|0:control:atomic_u64|8:reservation_handle:u64|16:window_handle:u64|24:semantic_id:u64|32:document_generation:u64|40:required_event_mask:u32|44:reserved_slot_count:u32|48:deadline_monotonic_ns:u64|56:reservation_digest:bytes32|88:reserved_zero:bytes40
TextSemanticReservationV1_rule|RESERVED_to_PUBLISHED_or_CANCELED_to_RETIRED_exactly_once;text_selection_caret_slots_before_commit;bounds_slot_only_after_layout_accept;one_terminal_CAS_releases_credits
TextGlyphSourceIdentityV1|bytes=192|align=64|0:abi_version:u32|4:record_bytes:u32|8:font_glyph_id:u32|12:resource_format:u32|16:font_size_q26_6:i32|20:device_pixel_ratio:u32|24:subpixel_x_q6:u32|28:subpixel_y_q6:u32|32:transform_q16_16:i32x6|56:raster_profile:u32|60:reserved_zero:u32|64:text_profile_digest:bytes32|96:font_digest:bytes32|128:source_identity_digest:bytes32|160:reserved_zero:bytes32
TextGlyphSourceIdentityV1_rule|resource_format_TD007_GLYPH_A8_1;raster_profile_TETRA_A8_8X8_V1_1;DPR1_or2;phase_each_0_to63;digest_sha256_exact_record_selfzero128_to159;feeds_TD007_source_identity
TextInputRecordV1|header_bytes=256|max_total_bytes=4096|align=16
TextInputRecordV1|0:abi_version:u32|4:header_bytes:u32|8:total_bytes:u32|12:kind:u32|16:record_sequence:u64|24:window_handle:u64|32:editor_handle:u64|40:focus_epoch:u64|48:ime_epoch:u64|56:document_generation:u64|64:native_serial:u64
TextInputRecordV1|72:offset_unit:u32|76:flags:u32|80:replace_start:u64|88:replace_end:u64|96:selection_start:u64|104:selection_end:u64|112:payload_offset:u32|116:payload_bytes:u32|120:delete_before:u32|124:delete_after:u32
TextInputRecordV1|128:context_digest:bytes32|160:payload_digest:bytes32|192:privacy_descriptor_digest:bytes32|224:reserved_zero:bytes32|256:payload:utf8
TextInputRecordV1_rule|record_sequence_exact_previous_plus_one_nonwrapping;zero_payload_sha256_empty;CURSOR_HIDDEN_only_Wayland_IME_UPDATE_and_both_selection_u64max_maps_preedit_cursor_u32max;containing_authenticated_TD007_Host_envelope_binds_full_record_Host_window_domain_sequence_deadline_privacy;untrusted_record_not_parsed_beyond_fixed_header
TextImeContextV1|header_bytes=256|max_payload_bytes=3584|align=16
TextImeContextV1|0:abi_version:u32|4:header_bytes:u32|8:total_bytes:u32|12:platform_profile:u32|16:editor_handle:u64|24:document_generation:u64|32:focus_epoch:u64|40:context_sequence:u64|48:document_start_byte:u64|56:document_end_byte:u64|64:selection_start_native:u64|72:selection_end_native:u64|80:payload_offset:u32|84:payload_bytes:u32|88:payload_utf16_units:u32|92:flags:u32
TextImeContextV1|96:payload_digest:bytes32|128:text_profile_digest:bytes32|160:privacy_descriptor_digest:bytes32|192:context_digest:bytes32|224:reserved_zero:bytes32|256:payload:utf8
TextImeContextV1_rule|HAS_SURROUNDING_only_when_nonpassword_selection_wholly_inside_grapheme_aligned_window;remaining_split_floor_half_before_then_after;unused_to_after_then_before;selection_too_large_clears_HAS_SURROUNDING_and_exports_empty_range_but_composition_remains;surrounding_delete_denied;native_offsets_UTF8_Linux_UTF16_Web;sequence_exact_previous_plus_one_nonwrapping
TextImeContextV1_password_rule|PASSWORD_REDACTED;document_start_end_and_native_selection_zero;payload_private_preedit_only_or_empty;context_digest_binds_unexported_base_selection_digest;platform_ranges_preedit_only;delete_before_after_zero;commit_replaces_captured_Tetra_selection
TextImeTransactionV1|bytes=256|align=64|0:abi_version:u32|4:record_bytes:u32|8:control:atomic_u64|16:editor_handle:u64|24:focus_epoch:u64|32:base_document_generation:u64|40:base_root_handle:u64
TextImeTransactionV1|48:base_content_digest:bytes32|80:base_selection:TextSelectionV1|144:replacement_start_byte:u64|152:replacement_start_grapheme:u64|160:preedit_blob_handle:u64|168:preedit_bytes:u32|172:preedit_cursor_start:u32|176:preedit_cursor_end:u32|180:platform_profile:u32|184:context_digest:bytes32|216:privacy_descriptor_digest:bytes32|248:reserved_zero:bytes8
TextWaylandDoneBatchV1|header_bytes=512|max_total_bytes=4096|align=16|presence_DELETE1_COMMIT2_PREEDIT4_CURSOR_HIDDEN8
TextWaylandDoneBatchV1|0:abi_version:u32|4:header_bytes:u32|8:total_bytes:u32|12:presence_flags:u32|16:record_sequence:u64|24:window_handle:u64|32:editor_handle:u64|40:focus_epoch:u64|48:ime_epoch:u64|56:document_generation:u64|64:client_commit_count:u64|72:done_serial:u32|76:action:u32=0|80:delete_before:u32|84:delete_after:u32|88:commit_offset:u32|92:commit_bytes:u32|96:preedit_offset:u32|100:preedit_bytes:u32|104:preedit_cursor_begin:u32|108:preedit_cursor_end:u32|112:context_digest:bytes32|144:commit_digest:bytes32|176:preedit_digest:bytes32|208:privacy_descriptor_digest:bytes32|240:envelope_digest:bytes32|272:platform_profile_digest:bytes32|304:reserved_zero:bytes208|512:payload:utf8
TextWaylandDoneBatchV1_rule|Host_last_value_wins_pending_fields;done_seals_one_queue_slot_and_resets;apply_atomic_order_remove_old_preedit_delete_commit_recompute_context_new_preedit_cursor_action_none;mismatch_still_applies_editor_changes_but_does_not_advance_acknowledged_protocol_state;wait_matching_done_then_resend_surrounding_content_cursor_and_commit;object_recreate_before_u32_commit_count_wrap
TextWaylandCursorV1_rule|wire_minus1_minus1_maps_u32max_u32max_with_CURSOR_HIDDEN;mixed_or_other_negative_INVALID;sentinel_excluded_from_arithmetic;visible_offsets_valid_UTF8_boundaries
TextWebEditRequestV1|header_bytes=512|max_total_bytes=65536|align=64|payload_UTF8|format_span_bytes32|max_format_spans64
TextWebEditRequestV1|0:abi_version:u32=1|4:header_bytes:u32=512|8:total_bytes:u32|12:event_kind:u32|16:flags:u32|20:reserved_zero0:u32|24:request_sequence:u64|32:browser_event_sequence:u64|40:window_handle:u64|48:editor_handle:u64|56:semantic_id:u64|64:mirror_generation:u64|72:focus_epoch:u64|80:ime_epoch:u64|88:document_generation:u64|96:snapshot_generation:u64
TextWebEditRequestV1|104:replace_start_utf16:u64|112:replace_end_utf16:u64|120:selection_start_utf16:u64|128:selection_end_utf16:u64|136:composition_start_utf16:u64|144:composition_end_utf16:u64|152:bounds_start_utf16:u64|160:bounds_count:u32|164:payload_offset:u32|168:payload_bytes:u32|172:format_offset:u32|176:format_count:u32|180:reserved_zero1:bytes12
TextWebEditRequestV1|192:pre_event_mirror_digest:bytes32|224:context_digest:bytes32|256:text_profile_digest:bytes32|288:privacy_descriptor_digest:bytes32|320:envelope_digest:bytes32|352:payload_digest:bytes32|384:format_digest:bytes32|416:request_digest:bytes32|448:reserved_zero2:bytes64
TextWebEditEventKindV1|TEXT_UPDATE=1|TEXT_FORMAT_UPDATE=2|COMPOSITION_START=3|COMPOSITION_END=4|CHARACTER_BOUNDS_UPDATE=5|SELECTION_CHANGE=6|FOCUS_IN=7|FOCUS_OUT=8|CLIPBOARD_COPY=9|CLIPBOARD_CUT=10|CLIPBOARD_PASTE=11
TextWebEditRequestFlagsV1|COMPOSING=1|USER_GESTURE=2|TRUSTED_EVENT=4|PROTECTED=8
TextWebFormatSpanV1|bytes=32|0:start_utf16:u64|8:end_utf16:u64|16:underline_style:u32|20:thickness:u32|24:reserved_zero:u64|style_NONE0_SOLID1_DOTTED2_DASHED3_SQUIGGLE4|thickness_NONE0_THIN1_THICK2
TextWebEditRequestV1_rule|one_live_per_canvas_focus;bind_live_window_editor_semantic_mirror_focus_ime_document_snapshot_profile_privacy_envelope_and_pre_event_context;all_UTF16_ranges_checked_and_no_surrogate_split;event_field_matrix_closed;clipboard_requires_TRUSTED_EVENT_and_USER_GESTURE;format_sorted_nonoverlap_private_composition_only;nonempty_sections_ascending_64_aligned_tight_no_trailing;each_digest_exact_selfzero;backlog1
TextWebEditReplyV1|header_bytes=512|max_total_bytes=65536|align=64|status_ACCEPT1_or_REJECT2
TextWebEditReplyV1|0:abi_version:u32=1|4:header_bytes:u32=512|8:total_bytes:u32|12:status:u32|16:diagnostic:u32|20:flags:u32|24:request_sequence:u64|32:browser_event_sequence:u64|40:window_handle:u64|48:editor_handle:u64|56:semantic_id:u64|64:prior_mirror_generation:u64|72:required_mirror_generation:u64|80:focus_epoch:u64|88:ime_epoch:u64|96:prior_document_generation:u64|104:resulting_document_generation:u64|112:resulting_snapshot_generation:u64
TextWebEditReplyV1|120:context_offset:u32|124:context_bytes:u32|128:composition_offset:u32|132:composition_bytes:u32|136:control_bounds_offset:u32|140:control_bounds_count:u32|144:selection_bounds_offset:u32|148:selection_bounds_count:u32|152:character_bounds_offset:u32|156:character_bounds_count:u32|160:format_offset:u32|164:format_count:u32|168:reserved_zero0:bytes24
TextWebEditReplyV1|192:request_digest:bytes32|224:pre_event_mirror_digest:bytes32|256:required_mirror_digest:bytes32|288:context_digest:bytes32|320:composition_digest:bytes32|352:bounds_digest:bytes32|384:text_profile_digest:bytes32|416:privacy_descriptor_digest:bytes32|448:envelope_digest:bytes32|480:reply_digest:bytes32
TextWebEditReplyFlagsV1|HAS_CONTEXT=1|HAS_COMPOSITION=2|HAS_CONTROL_BOUNDS=4|HAS_SELECTION_BOUNDS=8|HAS_CHARACTER_BOUNDS=16|HAS_FORMATS=32
TextWebEditReplyV1_rule|context_exact_TextImeContextV1;composition_64_byte_header_then_canonical_UTF8_private_preedit;bounds_each_four_checked_i32_Q16_16;character_count_equals_context_UTF16_units;supplementary_pair_halves_same_grapheme_union_rect;formats_TextWebFormatSpanV1;sections_ascending_64_aligned_nonoverlap_tight;empty_fields_flags_digests_zero;reply_digest_exact_complete_record_selfzero480_to511
TextWebEditReplyV1_transport_rule|reply_restores_context_composition_and_geometry_only;complete_WebSemanticMirrorV1_uses_separate_bounded_transport;Host_admits_no_next_edit_until_matching_reply_restore_and_exact_required_mirror_generation_digest_both_committed_and_acknowledged_in_either_order;unconditional_restore_after_ACCEPT_or_REJECT;stale_duplicate_malformed_mismatched_or_one_sided_timeout_closes_bridge
TextImeHostCommandV1|bytes=256|kinds_WAYLAND_ENABLE1_DISABLE2_SURROUNDING3_CONTENT_TYPE4_CURSOR_RECT5_COMMIT6_WEB_TEXT7_SELECTION8_CONTROL_BOUNDS9_SELECTION_BOUNDS10_CHARACTER_BOUNDS11_CLOSE12
TextImeHostCommandV1_rule|copied_TD007_Host_transport;bind_sequence_window_editor_focus_ime_document_platform_payload_context_privacy_envelope;one_command_batch_inflight_per_focus;matching_authenticated_ack_one_terminal_owner;no_text_thread_queue_retry_stack
TextA11ySnapshotHeaderV1|bytes=192|align=64|0:abi_version:u32|4:total_bytes:u32|8:snapshot_generation:u64|16:window_handle:u64|24:node_count:u32_0_to64|28:node_offset:u32=192|32:strings_offset:u32|36:strings_bytes:u32|40:content_digest:bytes32|72:privacy_descriptor_digest:bytes32|104:text_profile_digest:bytes32|136:source_document_digest:bytes32|168:reserved_zero:bytes24
TextA11ySnapshotHeaderV1_rule|nodes_sorted_semantic_id_one_per_live_editor;empty_total_node_strings_offsets192_strings0_header_only_source_set_digest_no_focus_no_EditContext_no_dummy_node
TextA11yNodeV1|bytes=256|align=64
TextA11yNodeV1|0:abi_version:u32|4:record_bytes:u32|8:semantic_id:u64|16:editor_handle:u64|24:document_generation:u64|32:parent_semantic_id:u64|40:role:u32|44:state_flags:u32
TextA11yNodeV1|48:bounds_x_q16_16:i32|52:bounds_y_q16_16:i32|56:bounds_w_q16_16:i32|60:bounds_h_q16_16:i32|64:value_offset:u32|68:value_bytes:u32|72:name_offset:u32|76:name_bytes:u32
TextA11yNodeV1|80:selection_start_grapheme:u64|88:selection_end_grapheme:u64|96:caret_grapheme:u64|104:caret_affinity:u32|108:hard_line_count:u32|112:privacy_descriptor_digest:bytes32|144:value_digest:bytes32|176:semantic_digest:bytes32|208:source_document_digest:bytes32|240:base_direction:u32_LTR1_or_RTL2|244:writing_mode:u32_HORIZONTAL_TB1|248:reserved_zero:bytes8
TextA11yNodeV1_digest_rule|value_sha256_exact_referenced_bytes;semantic_sha256_exact256_selfzero176_to207;normal_source_exact_document_content;protected_source_redacted_rule;base_direction_resolved_UAX9_never_AUTO_or_browser_selected;writing_mode_horizontal_tb_only
TextA11ySnapshotHeaderV1_source_set_rule|sha256_domain_hex_74657472612e613131792e736f757263652d7365742e763100_then_node_count_u32le_then_each_semantic_id_u64le_and_node_source_digest32_ascending
TextA11yEventV1|bytes=128|0:abi_version:u32|4:record_bytes:u32|8:sequence:u64|16:kind:u32|20:flags:u32|24:semantic_id:u64|32:old_generation:u64|40:new_generation:u64|48:payload_digest:bytes32|80:privacy_descriptor_digest:bytes32|112:reserved_zero:bytes16
TextA11yActionV1|bytes=192|0:abi_version:u32|4:record_bytes:u32|8:sequence:u64|16:window_handle:u64|24:semantic_id:u64|32:editor_handle:u64|40:document_generation:u64|48:kind:u32|52:offset_unit:u32|56:start:u64|64:end:u64|72:payload_offset:u32|76:payload_bytes:u32|80:action_digest:bytes32|112:privacy_descriptor_digest:bytes32|144:envelope_digest:bytes32|176:reserved_zero:bytes16
TextA11yActionKindV1|SET_CARET=1|SET_SELECTION=2|INSERT=3|DELETE=4|COPY=5|CUT=6|PASTE=7
TextA11yReplyV1|bytes=160|bind_sequence_semantic_document_status_diagnostic_result_privacy|reserved_zero=56
TextA11yBridgeV1_rule|queue64_per_window;inflight16;deadline_ns100000000;Linux_scalar_offsets_Web_UTF16_offsets_convert_to_exact_grapheme_boundary;one_reply;disconnect_overflow_focus_loss_shutdown_close_bridge_and_resolve_once
TextClipboardTransferV1|header_bytes=256|max_payload_bytes=1048320|max_total_bytes=1048576|align=16
TextClipboardTransferV1|0:abi_version:u32|4:header_bytes:u32|8:total_bytes:u32|12:operation:u32|16:transfer_id:u64|24:editor_handle:u64|32:document_generation:u64|40:gesture_token_id:u64|48:monotonic_expiry_ns:u64|56:selection_start_byte:u64|64:selection_end_byte:u64|72:payload_offset:u32|76:payload_bytes:u32|80:subject_id:bytes16
TextClipboardTransferV1|96:payload_digest:bytes32|128:privacy_descriptor_digest:bytes32|160:authorization_digest:bytes32|192:context_digest:bytes32|224:reserved_zero:bytes32|256:payload:utf8
TextClipboardLeaseV1|bytes=128|align=64|0:control:atomic_u64|8:transfer_id:u64|16:editor_handle:u64|24:document_generation:u64|32:gesture_token_id:u64|40:dispatch_monotonic_ns:u64|48:deadline_monotonic_ns:u64|56:transfer_digest:bytes32|88:context_digest:bytes32|120:reserved_zero:bytes8
TextClipboardLeaseStateV1|FREE=0|BUILDING=1|IN_FLIGHT=2|ACKED=3|FAILED=4|CANCELED=5|SCRUBBING=6|RETIRED=7
TextClipboardAckV1_rule|bytes192;authenticated;bind_transfer_editor_document_gesture_payload_context_privacy_envelope_and_terminal_status;one_winner_CAS_exact_scrub
limit|editors_per_domain=64
limit|document_utf8_bytes=1000000
limit|document_scalars=1000000
limit|document_graphemes=1000000
limit|document_hard_lines=65536
limit|paragraph_utf8_bytes=262144
limit|grapheme_utf8_bytes=4096
limit|rope_leaves_per_editor=512
limit|rope_nodes_per_editor=640
limit|rope_edges_per_editor=639
limit|blob_chunks_per_blob=256
limit|history_entries_per_editor=4096
limit|history_payload_bytes_per_editor=4194304
limit|history_payload_bytes_per_domain=16777216
limit|ime_payload_bytes_per_event=3840
limit|ime_context_utf8_bytes=3584
limit|layout_request_bytes=262464
limit|layout_jobs_per_domain=64
limit|layout_polls_per_job=32768
limit|layout_work_units_per_job=2147483648
limit|layout_input_slots_per_domain=64
limit|layout_snapshot_bytes=16777216
limit|layout_snapshot_slots_per_domain=64
limit|layout_snapshot_bytes_per_domain=33554432
layout_block_charge_rule|current_INPUT_plus_all_retained_paragraph_RESULT_allocator_bytes_plus_TextLayoutDocument_aggregate_lease_readers_at_most33554432;each_child_and_aggregate_at_most16777216;reserve_before_each_allocation;crossing_scrubs_all_unpublished_and_no_prefix;coordinator_only;no_Kernel_job_or_completion;never_borrow_frame_scratch
limit|bidi_runs_per_snapshot=65535
limit|glyph_runs_per_snapshot=65535
limit|glyphs_per_snapshot=262144
limit|caret_stops_per_snapshot=262144
limit|hit_test_cells_per_snapshot=65536
limit|visual_lines_per_snapshot=65536
limit|a11y_snapshot_bytes=1048576
limit|a11y_name_utf8_bytes=4096
limit|a11y_snapshot_bytes_per_domain=4194304
limit|a11y_event_queue_per_window=64
limit|a11y_actions_inflight_per_window=16
limit|a11y_action_deadline_ns=100000000
limit|clipboard_payload_bytes=1048320
limit|clipboard_total_bytes=1048576
limit|clipboard_transfers_per_editor=1
limit|clipboard_transfers_per_window=4
limit|clipboard_transfers_per_process=16
limit|clipboard_ack_deadline_ns=2000000000
limit|live_text_payload_bytes_per_domain=16777216
limit|transaction_scratch_bytes_per_domain=8388608
limit|text_domain_total_charge_bytes=100663296
limit|text_process_total_charge_bytes=134217728
text_charge_class_cap|LIVE_TEXT=16777216|ROPE_CONTROL=100663296|HISTORY=16777216|COMPOSITION_IME=100663296|LAYOUT=33554432|A11Y=4194304|CLIPBOARD_HOST_COPY=16777216|TRANSACTION_SCRATCH=8388608
limit|source_visible_generation_max_i64=9223372036854775807
limit|font_tables=128
limit|font_table_bytes=759720
limit|glyph_outline_points=65536
limit|glyph_outline_contours=4096
limit|glyph_composite_components=256
limit|glyph_composite_depth=32
limit|font_size_q26_6=65536
limit|layout_extent_q26_6=262144
layout_valid_major_cap_vector|utf8=262144|graphemes=262144|bidi_runs=1|visual_lines=1|glyph_runs=1|glyphs=262144|caret_stops=262144|hit_test_cells=5|packed_bytes=16254144
surface_text_memory_rule|Surface_argument_resolves_exact_privacy_registry_ordinal_digest;owner_row_ACTIVE_handle_ordinal_plus1_owner_generation_registry_handle1_registry_generation_equals_SurfaceRuntimeRootV1_generation;typed_owner_directory_SURFACE_TEXT_entry_ACTIVE_shape_digest_exact;text_pair_nonzero_ACTIVE_kind_SURFACE_TEXT_budget100663296;TextDomain_persists_ordinal_owner_handle_owner_generation_root_generation_privacy_digest_only;pair_stack_local_one_hidden_CallABI_v3_call_then_zero;caller_Runtime_handle2_and_RENDER_pairs_forbidden;all_14_rows_and_28_pairs_process_lifetime
text_charge_mapping|LIVE_TEXT=document_headers_live_chunk_headers_payload|ROPE_CONTROL=rope_nodes_edges_registries_reader_slots_tombstones_input_queues_semantic_reservations_font_parser_workspace_and_shared_metadata|HISTORY=history_headers_inverse_payload|COMPOSITION_IME=composition_preedit_IME_state_input_records_and_IME_Host_copies|LAYOUT=layout_jobs_inputs_results_aggregate_leases|A11Y=a11y_snapshots_events_actions_replies_and_a11y_Host_copies|CLIPBOARD_HOST_COPY=clipboard_transfer_records_payload_and_clipboard_Host_copies|TRANSACTION_SCRATCH=private_mutation_scratch|allocator_rounding_alignment_page_slack_and_charge_metadata_follow_owning_class|every_byte_exactly_one_class
text_governor_rule|handle2_global_pair_owns_one_zeroed_TextProcessGovernorV1_and_14_zeroed_TextDomainGovernorV1_rows_before_Text_admission;process_text_bytes_is_only_atomic_CAS_counter_cap134217728;domain_total_and_eight_class_u64_counters_coordinator_private_serialized_nonatomic;compute_checked_allocator_rounded_class_vector;preflight_class_caps_then_domain_cap_without_mutation;process_CAS_loop_acq_rel_success_acquire_failure_old_to_old_plus_total_retry_on_loss_reject_over_cap;after_one_successful_process_CAS_store_classes_in_enum_order_then_domain_total_no_fail;allocation_starts_after_complete_reservation;no_multiword_CAS_claim;no_wait_victim_or_active_eviction
text_governor_release_rule|only_domain_coordinator_consumes_terminal_release_records;free_or_Host_terminal_ack_then_scrub_verify;checked_subtract_domain_and_classes_reverse_enum_order;checked_process_CAS_sub_exact_total_last;underflow_duplicate_release_wrong_class_or_nonterminal_release=CORRUPT_close_domain_no_reuse
text_governor_rollback_rule|pre_process_failure_no_counter_mutation;post_process_prepublish_failure_scrub_partial_allocations_reverse_physical_order_then_subtract_domain_classes_reverse_enum_then_process_exact;published_text_never_rollback_for_bridge_failure;retired_bytes_stay_charged_until_readers_and_Host_acks_terminal
host_copy_memory_rule|outbound_exact_copy_capacity_and_CLIPBOARD_HOST_COPY_or_COMPOSITION_IME_charge_reserved_before_serialize;Host_receives_bytes_only_no_pointer_domain_authority_or_counter_access;charge_retained_until_authenticated_ack_timeout_disconnect_or_shutdown_terminal;inbound_complete_record_copied_into_precharged_queue_slot_before_parse;Host_failure_cannot_select_caller_RENDER_or_Runtime_pair
resource_charge_rule|charge_allocator_rounded_document_rope_chunk_history_tombstone_registry_reader_slots_input_a11y_clipboard_queue_semantic_reservation_IME_layout_font_workspace_scratch_metadata_alignment_page_slack_and_Host_copy_until_ack;domain_release_after_readers_transfers_scrub_terminal;TD007_glyph_cache_charged_once_under_SURFACE_RENDER_not_TEXT
glyph_cache_integration|TD007_GLYPH_per_domain_bytes=4194304|entries=15360|Surface_combined_bytes=16777216|entries=32768
rope_rule|Bplus_fanout_8_to16_except_root;leaf_max4096;leaf_grapheme_boundaries;normal_fill2048_to4096;single_grapheme_or_global_first_last_underfill_only
rope_affected_span|LF_belongs_preceding;start_paragraph_normal_boundary_rule;end_boundary_right_biased_except_document_end;include_full_old_start_through_end_paragraphs;minimal_leaves_plus_exact_one_predecessor_and_successor_if_present;resegment_result_paragraphs_only
rope_pack_edge|i_lt_j;bytes_le4096;and_bytes_ge2048_or_single_atom_or_global_first_or_global_last|path_minimum_edges|tie_greatest_predecessor
rope_pack_algorithm|strict_prefix_sums;sliding_candidate_interval;monotonic_deque_key_cost_then_negative_i;singleton_and_global_first_separate;final_global_last_suffix_scan;O_atoms|quadratic_or_range_tree_forbidden
rope_pack_scratch|atom_len_u16=2000000|pred_delta_u16=2000002|scalar_property_records=2097152|paragraph_bytes=262144|bidi_levels=262144|prefix_ring=16388|index_ring=16388|cost_ring=8194|deque=8194|leaf_descriptors=8192|digest_workspace=65536|sum=6744334|cap=8388608
rope_splice|replace_first_old_with_first_new;delete_remaining_old_next_ordinal_left_to_right_with_full_rebalance_each;insert_remaining_new_after_previous_left_to_right_with_full_rebalance_each;empty_document_one_zero_leaf
rope_rebalance|underflow7_borrow_left_rightmost_if_left_gt8_else_right_leftmost_if_right_gt8_else_merge_into_left_if_exists_else_right_into_node;recurse_parent|overflow17_split_left8_right9_then_recurse|root_overflow_new2|root_one_child_collapse
rope_stage_order|reserve_classes_LIVE_TEXT,ROPE_CONTROL,HISTORY,COMPOSITION_IME,LAYOUT,A11Y,CLIPBOARD_HOST_COPY,TRANSACTION_SCRATCH_before_slots;allocate_live_chunks_and_leaves_left_to_right,history_bytes_logical,history_header,COW_deepest_to_root,left_sibling_before_right,new_split_right_before_root,edges_ascending|lowest_free_generation_slot
rope_reclaim|prepublish_reverse_allocation_scrub_then_reverse_credit_classes|published_queue_snapshot_generation_then_publication_handle|after_readers_rope_DFS_children_right_to_left_chunk_before_leaf_internal_after_children|shared_ref_only|return_verified_slots_ascending|corruption_closes_domain_no_reuse
document_count_rule|hard_line_count_equals_LF_count;paragraph_count_equals_hard_line_count_plus_one
document_digest_rule|sha256_preimage_domain_hex=74657472612e746578742e646f63756d656e742d636f6e74656e742e763100_then_flags_u32le_then_textprofile32_then_privacy32_then_utf8_bytes_u64le_then_logical_used_leaf_bytes_no_boundary_or_slack;exclude_selection_generation_allocator_slots_tree_shape_history
generation_rule|document_generation_once_per_committed_text_mutation;snapshot_generation_once_per_published_text_selection_composition_or_layout_change
counter_rule|history_group_semantic_transfer_event_request_reply_focus_ime_document_snapshot_context_and_protocol_object_commit_counters_start1_increment1_nonwrap;source_visible_generation_next_above7fffffffffffffff_returns_PROCESS_LIMIT_GENERATION_LIMIT;exhaustion_closes_admission_and_retires_owner_after_loans
blob_rule|generation_tagged_header_and_reciprocal_chunk_chain;exact_count_length_digest_privacy;coordinator_owned;scrub_before_reuse
position_rule|byte_and_grapheme_pair_exact_same_boundary;logical_anchor_focus;affinity_required;never_split_grapheme
selection_rule|logical_range_then_UAX9_visual_runs;collapsed_caret_affinity_selects_visual_edge;hit_test_ties_downstream_for_forward_motion_upstream_for_backward_motion
ime_state_rule|IDLE_to_STARTING_to_COMPOSING_to_COMMITTING_or_ROLLING_BACK_to_IDLE;focus_epoch_and_ime_epoch_nonwrapping;one_active_transaction
ime_preedit_rule|private_overlay_not_committed_document_not_history_not_a11y_value;rendered_with_composition_style;updates_replace_entire_preedit;password_visual_one_bullet_per_grapheme
ime_commit_rule|validate_reserve_build_verify_then_one_atomic_document_generation_and_one_undo_unit;failure_rolls_back_exact_base_selection_and_scrubs_preedit
ime_password_rule|platform_context_never_contains_committed_bytes_length_position_selection_or_derived_digest;platform_may_observe_only_its_active_preedit_under_ime_local;surrounding_delete_denied
history_rule|inverse_bytes_owned;undo_redo_atomic;new_edit_clears_and_scrubs_redo;oldest_whole_group_evicted_before_admission;eviction_never_splits_group
history_coalesce_rule|TYPE_only;same_editor_epoch_privacy_script_direction;adjacent_collapsed_insert;gap_at_most_1000000000ns;combined_payload_at_most_65536;no_IME_paste_newline_selection_or_caret_move
snapshot_rule|immutable_offset_only;coordinator_private_one_paragraph_INPUT_RESULT_at_time;ascending_children_then_one_TextLayoutDocument_aggregate;coordinator_revalidates_source_counts_digests;nine_sections_tight_pack_zero_slack;published_generation_layout_handle_names_aggregate;no_partial_prefix;four_explicit_reader_slots;close_admission_before_acquire_released;EVIDENCE_digest_only_no_plaintext
display_rule|only_TD007_GLYPH_RUN_and_exact_glyph_resources;source_text_never_Host;document_generation_and_text_profile_digest_bind_cache_and_DisplayList
cache_key_rule|TextGlyphSourceIdentityV1_exact_then_TD007_sha256_domain_class_source_identity_privacy;coordinator_only_TD007_LRU_and_full_accounting;no_second_text_cache;no_downward_privacy_share
a11y_tree_rule|one_TEXTBOX_node_per_editor_up_to64_per_window_sorted_semantic_id;committed_generation_only;logical_grapheme_selection;bounds_same_layout_Q26.6_checked_shift_left10_to_Q16.16;password_value_protected_9bytes_sha256_9b2bbce6c72dd9bbd9c7a9976d5d76d1fcc2bb9832dec246375bb92006beccc3;password_selection_caret_zero_affinity_DOWNSTREAM_lines1;protected_source_digest=sha256_domain_hex_74657472612e613131792e70726f7465637465642d736f757263652e763100_then_editor_window_semantic_document_snapshot_u64le_then_constant_value_digest_then_state_u32le_then_profile_privacy;exclude_secret_length_position_range_content_and_derived_digest
a11y_event_order|NODE_CREATED_then_FOCUS_GAINED;commit_TEXT_CHANGED_then_SELECTION_CHANGED_then_CARET_MOVED;preedit_COMPOSITION_CHANGED_only;bounds_after_layout;FOCUS_LOST_then_NODE_DESTROYED
clipboard_rule|explicit_user_gesture_and_capability;copy_exact_logical_UTF8_selection;cut_preflight_reserve_then_write_ack_then_one_delete_or_no_delete;later_cut_input_BUSY_not_queued;paste_one_transaction;read_dynamic_privacy_join;one_transfer_editor_four_window_sixteen_process;deadline2s;one_terminal_CAS;no_poll_history_or_retention;scrub_temp
clipboard_digest_rule|zero_payload_uses_sha256_empty_not_zero;all_transfer_context_authorization_privacy_and_payload_digests_recomputed
privacy_purposes|local.display=1|local.clipboard=2|accessibility.local=18|ime.local=19
privacy_sinks|local.display_id2_maxSecret|local.clipboard.write_id3_maxSensitive|accessibility.local_id19_maxSecret|ime.local_id20_maxSecret
linux_ime_rule|A11_TEXT_SWAY19_profile_and_real_input_method_v2;Wayland_text_input_v3_version1_only;one_atomic_done_batch_last_value_wins;UTF8_offsets;hidden_cursor_minus1_pair;serial_is_client_commit_count_not_monotonic_event;mismatch_applies_editor_changes_without_ack_state_then_matching_done_resync;object_recreate_before_wrap;no_GTK_Qt_native_control
web_ime_rule|pinned_Chrome148_commit_and_runtime_descriptor_probe;one_EditContext_per_window_associated_only_with_focused_TD007WM_textbox;closed_event_map_textupdate_TEXT_UPDATE_textformatupdate_private_composition_format_compositionstart_COMPOSITION_START_compositionend_COMPOSITION_END_characterboundsupdate_CHARACTER_BOUNDS_UPDATE_selectionchange_SELECTION_CHANGE;capture_selectionchange_one_range_focused_sole_Text_endpoints_live_token_UTF16_no_surrogate_split_restore_before_request_browser_not_authority;trusted_copy_cut_paste_only_preventDefault_gesture_capability_CUT_after_write_ack_paste_copied_untrusted;beforeinput_async_clipboard_poll_forbidden;single_flight_backlog1;reply_context_only_and_full_mirror_separate;reopen_after_both_acks_any_order;character_bounds_one_rect_per_UTF16_unit_with_supplementary_pair_same_grapheme_union_rect;capability_absence_UNSUPPORTED;no_textarea_input_contenteditable_hidden_editor_or_fallback
web_a11y_rule|TD007WM_compiler_owned_co_located_root;zero_to64_role_textbox_div_each_one_Text_child_sorted_semantic_id;empty_root_allowed_no_dummy;Tetra_sole_authority;detached_stage_then_one_live_root_replaceChildren;takeRecords_empty_before_exact_one_forward_childList_or_zero_empty_to_empty;reverse_exact_one_compensating_or_zero;later_callback_zero;unexpected_mutation_fail_closed;Q16.16_divisible1024_to_exact_css64_and_child_minus_root_deltas_exact_at_DPR1_and2;exact_Chrome_AX_backendDOMNode_tree_and_action_preflight_for_role_value_selection_caret_bounds_and_edit_actions;absence_UNSUPPORTED_before_editor_allocation;role_value_only_not_evidence;no_visual_DOM_renderer_or_application_DOM
memory_order_rule|UI_coordinator_sole_authoritative_mutator_allocator_layout_builder_and_domain_class_counter_writer;process_text_bytes_only_atomic_counter;process_reserve_and_release_CAS_acq_rel_success_acquire_failure;private_children_unreachable;release_publish_one_TextPublishedGeneration_handle;reader_acquire_exact_slot;reader_release_state;coordinator_close_admission_then_acquire_all_released_then_scrub;no_text_worker_pool_thread_ticket_TLS_or_second_cache
commit_order|authenticate;validate_checked_ranges_unicode_profile_privacy;compute_full_affected_paragraphs;reserve_all_storage_history_snapshot_a11y;build_private;verify_digests_counts;full_control_CAS_publish;enqueue_reserved_events;retire_old
failure_rule|steps_before_publish_no_visible_mutation_and_exact_governor_rollback;IME_failure_exact_rollback;stale_result_discard;external_a11y_or_IME_bridge_failure_does_not_rollback_committed_text_and_closes_that_bridge;Host_terminal_ack_releases_copy_charge_once;no_partial_DisplayList_or_cache_update
shutdown_rule|stop_logical_admission_but_keep_TEXT_pair_ACTIVE;revoke_focus_IME_a11y_clipboard;resolve_clipboard_Web_singleflight_and_copy_charges;discard_layout_private;drain_or_reject_input_semantic_queues;close_reader_admission_wait_release;scrub_free_composition_history_rope_temps;close_semantic_bridges_ack_Host_detach;TextDomain_CLOSED_then_RETIRED_with_zero_governors;global_memrt_shutdown_later_rows13_to0_close_TEXT_then_RENDER_then_Runtime_handle2
migration_rule|legacy_flat_import_once_only_when_valid_UTF8_in_profile_caret_exact_grapheme_boundary_and_no_active_composition;copy_to_rope;old_buffer_remains_caller_owned;no_dual_write
forbidden|platform_editor_hidden_editor_DOM_text_renderer_system_font_fontconfig_ICU_Pango_HarfBuzz_runtime_FreeType_runtime_unbounded_history_unbounded_cache_raw_pointer_host_text_or_Memory_pair|caller_Runtime_handle2_RENDER_pair_substitution|persistent_TEXT_pair_copy|Host_counter_mutation|lane_worker_or_ExecDomain_for_text
evidence_rule|all_TE_V1_gates_plus_V1_076_focused_and_integration_commands_clean_exact_inputs_required
evidence_schema|tetra.surface.text-evidence.v1;required_id_status_producer_binary_argv_input_digests_profile_digest_raw_root_digest_output_digest_started_finished_exit_code_validator_verdict_invalidation_keys;unknown_extra_or_duplicate_field_reject
evidence_assignment|V1-076A=TE-V1-001..006|V1-076B=TE-V1-013,018|V1-076C=TE-V1-007..009,014|V1-076D=TE-V1-010..012,017|V1-076E=TE-V1-015,016,019..024
implementation_dag|V1-076A_to_V1-076B_to_parallel_V1-076C_and_V1-076D_to_V1-076E|only_after_clean_sealed_predecessors
implementation_owner_A|compiler/internal/runtimeabi/surface_text_v1.go;compiler/internal/surfaceassets/text/dejavu_sans_v1.ttf,text-profile.v1.json,unicode17_v1.bin;compiler/internal/surfacetextabi/generate.go,generate_test.go;compiler/tests/surface/testdata/text_v1/manifest.v1.json,oracle.v1.bin;docs/contracts/surface/a11-text-ime-environment-profile.v1.json,text-editing-physical-abi.v1.json,web-semantic-mirror-physical-abi.v1.json;reports/v1_0/surface/text-inputs.json;tools/cmd/generate-surface-text-v1/main.go,main_test.go;tools/cmd/validate-surface-text-inputs/main.go
implementation_owner_B|compiler/internal/surfacetext/document_v1.go,document_v1_test.go;lib/core/surface/text.tetra,text_document_v1.tetra,text_history_v1.tetra,text_snapshot_v1.tetra;lib/core/widgets/text_editor.tetra,widgets.tetra;reports/v1_0/surface/text-core.json;tools/cmd/validate-surface-text-core/main.go|sole_mutable_document_history_transaction_public_editor
implementation_owner_C|compiler/tests/surface/text_layout_v1_test.go;lib/core/surface/text_unicode_v1.tetra,text_shaper_v1.tetra,text_layout_v1.tetra,text_raster_v1.tetra;reports/v1_0/surface/text-rendering.json;tools/cmd/validate-surface-text-rendering/main.go|immutable_input_only_no_B_mutation_no_second_cache
implementation_owner_D|compiler/internal/actorsrt/surface_text_input_bridge_v1.go,surface_text_input_bridge_v1_test.go;compiler/internal/backend/wasm32_web/surface_text_editcontext_v1.go,surface_semantic_mirror_v1.go;compiler/internal/buildnative/native/surface_text_input_v1_linux_x64.c;compiler/internal/buildnative/surface_text_v1.go;lib/core/surface/text_input_v1.tetra,text_clipboard_v1.tetra;reports/v1_0/surface/text-input.json;tools/cmd/validate-surface-text-input/main.go|copied_adapters_call_B_only
implementation_owner_E|compiler/internal/backend/wasm32_web/surface_text_a11y_v1.go;compiler/internal/buildnative/native/surface_text_a11y_v1_linux_x64.c;compiler/tests/surface/text_editor_v1_test.go;lib/core/surface/text_accessibility_v1.tetra;reports/v1_0/surface/text-editing.json;scripts/release/surface/surface-text-v1-e2e.sh;tools/cmd/validate-surface-text-v1/main.go,main_test.go|aggregate_only_no_repair
dispatch_source_authorities|www.unicode.org:443;archive.ubuntu.com:443;learn.microsoft.com:443;github.com:443;codeload.github.com:443;gitlab.freedesktop.org:443;raw.githubusercontent.com:443;chromium.googlesource.com:443|exact_lock_listed_resources_only
dispatch_preflight_rule|reject_stale_17_page_OpenType_release_assets_HarfBuzz_or_Savannah_FreeType_task_IO;require_14_page_Learn_codeload_redirect_HarfBuzz_GitLab_commit_FreeType_and_current_TextProfile_source_API_source_ABI;B_C_no_network;D_E_profile_bound_unix_or_loopback_only
evidence_invalidation|producer_binary_schema_ABI_TextProfile_Unicode_font_OpenType_protocol_browser_compositor_runtime_privacy_validator_command_source_or_profile_change_invalidates_exact_row_and_transitive_consumers;historical_report_never_promotes
authority_rule|this_preimage_digest_is_TextProfileV1_digest;any_semantic_data_ABI_limit_platform_or_rule_change_requires_successor
```
<!-- TETRA-AUTHORITY-DIGEST-V1
entry_id=0d3ed63b2fb84aa66b9b74654c1508048e5e47c3b88ac0c8d4489b8ffded1bc8
payload_sha256=32eb15790579ccdf007deaabe7dd14327d79d5280650ea753a19ea3c7f40f09c
-->

The exact preimage contains 76,356 bytes. Its verified SHA-256 is
`32eb15790579ccdf007deaabe7dd14327d79d5280650ea753a19ea3c7f40f09c`.

This SHA-256 is TextProfileV1.digest. It is present in every document header,
layout snapshot, glyph-cache key, DisplayList text producer note, a11y snapshot,
IME context digest, and V1-076 evidence envelope. A zero, stale, mixed, prose
file, Unicode-only, font-only, or oracle-tool digest is not a substitute.

## 8. Frozen Unicode data and acquisition

Unicode semantics are Unicode 17.0.0. The normative algorithms are UAX #29
extended grapheme clusters and word boundaries, UAX #9 bidirectional layout,
and UAX #14 default line breaking as synchronized with Unicode 17.0.0.
Normative properties and conformance vectors come only from the 18 exact files
listed in the canonical preimage.

The acquisition root is:

    https://www.unicode.org/Public/17.0.0/ucd/

For each relative path, the release builder downloads bytes without newline,
encoding, comment, or archive transformation; verifies the listed decimal byte
count and SHA-256; rejects redirects outside unicode.org; and stores the bytes
in the versioned package input. It then emits one manifest line
`relative-path|decimal-bytes|lowercase-sha256` plus LF for each file, sorts the
lines bytewise under the C locale, and verifies the exact 1,704-byte manifest
SHA-256
`32fbfc76a7d2b564e4da2612d5d4e4b3c7051a662d2389bb13130c36e71247e4`.
The release package contains generated compact tables plus that manifest and
the source file digests. Runtime recomputes the generated-table digest against
the package profile before the first editor allocation.

The generated tables are semantic data. The generator executable, compiler,
and host operating system are not semantic authority. Different build
toolchains are acceptable only when the generated table bytes and the complete
Unicode conformance output are exact. Runtime access to OS Unicode properties
is forbidden.

External ingress must be well-formed shortest-form UTF-8 after Web UTF-16 is
checked for paired surrogates and encoded. Surrogates, Unicode noncharacters,
NUL, and C0/C1 controls other than TAB and LF reject. CRLF and CR normalize to
LF before all size checks. The remaining scalar sequence and UTF-8 encoding are
preserved exactly; there is no canonical or compatibility normalization.
Bidi isolates and directional marks admitted by the supported script profile
are retained and processed by UAX #9.

An edit resegments each entire affected paragraph with UAX #29, computes UAX #9
for the entire paragraph, then computes UAX #14 opportunities. A grapheme over
4,096 UTF-8 bytes, paragraph over 262,144 bytes, bidi depth over 125, or
algorithm output over a declared count cap returns PROCESS_LIMIT before
publication.

## 9. Font, script, shaping, and raster profile

The sole font package is Ubuntu fonts-dejavu-core 2.37-8, official archive
835,172 bytes, SHA-256
40049660c194f3b8a2541fc7369efebb10e9f94bdac836a2f38fafedd10fa73a.
Its acquisition URL is
https://archive.ubuntu.com/ubuntu/pool/main/f/fonts-dejavu/fonts-dejavu-core_2.37-8_all.deb.
The sole runtime font is DejaVuSans.ttf, 759,720 bytes, SHA-256
ae7b7855e115a5966d8b1b3f80f254ccc117ec86f9965e202ee2940453837280.
The release package embeds those exact font bytes as a read-only content
resource. The A11 path
/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf is a provisioning locator
only; production does not look it up.
Acquisition verifies the deb byte count/hash, extracts exactly
data.tar.zst:./usr/share/fonts/truetype/dejavu/DejaVuSans.ttf without font
rewriting, then verifies the font byte count/hash. A package signature, path,
or version string cannot substitute for either content digest.

The accepted Script or Script_Extensions set is Common, Inherited, Latin,
Greek, Cyrillic, Armenian, Hebrew, Arabic, and Georgian. A visible scalar must
map through the pinned font cmap to a nonzero glyph. TAB, LF, permitted default
ignorables, bidi controls, ZWJ/ZWNJ, and variation selectors may map to no
visible glyph under their specified semantics. All other scripts or missing
glyphs return UNSUPPORTED before mutation. Common or Inherited marks attach
only to a run whose resolved script is in the accepted set.

UI resource locales remain en-US and uk-UA. Text language tags are exactly
und, en, uk, el, hy, he, ar, and ka. A missing text language defaults to und;
no OS locale is consulted. Base direction AUTO runs UAX #9 P2/P3 and defaults
to LTR when no strong character exists.

The production engine parses only the pinned sfnt needed tables and exact v1
profiles: cmap formats 4 and 12; head, hhea, hmtx, maxp, loca, and glyf; GDEF,
GSUB, GPOS; and legacy kern for structural validation only. Every supported
DefaultLangSys has a nonempty GPOS `kern` feature, so legacy kern is never
executed and there is no per-run or per-pair fallback. It validates table
directory range, ordering, nonoverlap, checksums,
counts, lookup recursion, coverage sorting, glyph IDs, contour/component
limits, and every offset before use. Unsupported table forms reject the font
profile at startup rather than falling back.

Binary interpretation is frozen to the official Microsoft Learn OpenType
Specification 1.9.1 Markdown transport. V1-076A requests each named page with
`Accept: text/markdown`, requires HTTP 200 and content type
`text/markdown; charset=utf-8`, and hashes raw response bytes without
normalization before parsing. The 14-page
`tetra.opentype.source-lock.v1` manifest is 1,682 bytes with SHA-256
`0fea69f80664e053570b163901edccc46123cedd76b64338e0bfed0b63dada58`;
the pages total 512,012 bytes. Section 7 contains every exact page row,
byte count, raw-byte digest and MicrosoftDocs source commit.

The immutable identity for a page is its recorded 40-hex `git_commit_id`, Learn
transport bytes and SHA-256, and `source_path` exactly
`typographydocs/opentype/spec/<manifest-filename>`. Initial acquisition is from
`https://learn.microsoft.com/en-us/typography/opentype/spec/<page>` with the
exact header above; the release source bundle then retains those verified
bytes by manifest digest. A later Learn response is accepted only if all four
values still match. The historical GitHub blob URL in the Learn front matter
must be `https://github.com/MicrosoftDocs/typography/blob/live/` followed by
that exact source path; it is an identity cross-check, not a fallback origin.
If Microsoft does not expose that commit publicly, acquisition must use the
already content-addressed release source bundle or fail. An arbitrary GitHub
fork, web archive, mirror, HTML rendering, PDF or semantically similar newer
page is forbidden.

The official pages define table encoding, not the complete shaper. Unicode
17.0 data, the Tetra feature stages, pinned font bytes and offline-oracle
goldens together freeze shaping semantics.

The generated `tetra.opentype.dejavusans-layout-profile.v1` descriptor is the
bytewise ordered set of `font_profile|` rows in section 7; that section freezes
its independently recomputed 14 rows, 2,890 bytes and SHA-256
`62750cbd03b88d85f9551387f1bd5795ec554c0b12750f9385210fc8fde0d592`.
It binds raw GDEF 658 bytes SHA-256
`0a7017ecf3ae8bff4441bd6aea721fb435602240707b48592756424817f13e9b`,
GSUB 5,598 bytes SHA-256
`f795122722ca922dbbd0fd2589ba5b29f3dea94d1b9c7548ea296aca156fe05c`,
GPOS 40,586 bytes SHA-256
`0c7e4d2914e5fa09454e6fbfadb8c9f249309495563be80c94223a306a892c1b`,
and kern 16,380 bytes SHA-256
`93682eebd3413472a4275629d6dc80afdc4d1f752756fde7fe6c079d365124e2`.

### 9.1 Closed pinned-sfnt grammar

The parser is not a general font loader. Before interpreting any offset it
requires the complete 759,720-byte font SHA-256, sfnt version `0x00010000`, 20
table records, unique byte-sorted tags, 4-byte table alignment, nonoverlap,
per-table checksum, the `head` checkSumAdjustment rule and whole-font unsigned
big-endian u32 sum `0xB1B0AFBA`. The directory must equal:

| Tag | Checksum | Bytes | Offset |
|---|---:|---:|---:|
| FFTM | `a1f9a1d6` | 28 | 332 |
| GDEF | `8eec94c3` | 658 | 360 |
| GPOS | `5680c435` | 40,586 | 1,020 |
| GSUB | `c1d04059` | 5,598 | 41,608 |
| MATH | `a732387d` | 1,598 | 47,208 |
| OS/2 | `592d762d` | 86 | 48,808 |
| cmap | `f209532d` | 7,056 | 48,896 |
| cvt  | `00691d39` | 510 | 55,952 |
| fpgm | `7134766a` | 171 | 56,464 |
| gasp | `00070007` | 12 | 56,636 |
| glyf | `07202840` | 557,508 | 56,648 |
| head | `27594c50` | 54 | 614,156 |
| hhea | `0d9f1fcb` | 36 | 614,212 |
| hmtx | `25a2dbe7` | 24,982 | 614,248 |
| kern | `0c99083b` | 16,380 | 639,232 |
| loca | `612061cc` | 25,016 | 655,612 |
| maxp | `1cda0671` | 32 | 680,628 |
| name | `1f6f4da3` | 15,624 | 680,660 |
| post | `49229654` | 62,052 | 696,284 |
| prep | `3b07f100` | 1,384 | 758,336 |

FFTM, MATH, OS/2, name, post, cvt, fpgm, prep and gasp remain hash/checksum-
validated package bytes but provide no shaping/raster semantic input. No
table may alias another table or directory bytes. A valid but different font,
extra/missing/reordered table, TTC, WOFF/WOFF2, CFF/CFF2, variation table,
bitmap strike, SVG/color table or repaired checksum returns UNSUPPORTED_FONT;
malformed range/count/checksum returns CORRUPT.

`head` must report unitsPerEm 2,048, flags `0x001f`, indexToLocFormat 1 and
glyphDataFormat 0. `maxp` is version 1.0 with numGlyphs 6,253,
maxPoints 852, maxContours 43, maxCompositePoints 104,
maxCompositeContours 12, maxZones 2, maxTwilightPoints 16, maxStorage 153,
maxFunctionDefs 8, maxInstructionDefs 0, maxStackElements 1,045,
maxSizeOfInstructions 534, maxComponentElements 8 and maxComponentDepth 4.
`hhea` is version 1.0 with ascent 1,901, descent -483, lineGap 0,
advanceWidthMax 3,838 and numberOfHMetrics 6,238. `hmtx` contains those 6,238
long metrics followed by 15 left-side bearings; the last advance repeats.

The cmap encoding records are exactly platform/encoding/format/mapping-count
`0/3/4/5370`, `0/4/12/5918`, `1/0/6/227`, `3/1/4/5370`, and
`3/10/12/5918`, all language zero. Production selects 3/10 format 12 and
requires 0/4 to resolve the identical mapping. It validates both format-4
records and the format-6 Macintosh record for range/count integrity but never
uses them for semantic fallback. Format-12 groups are sorted, disjoint,
nonwrapping and map below glyph 6,253; format-4 segments have the required
terminal `0xffff`, sorted ends, legal deltas/range offsets and in-table glyph
arrays. A visible scalar mapping to glyph zero is unsupported; there is no
next-cmap or font fallback.

`loca` is the long format with 6,254 monotonically nondecreasing u32 offsets,
each at most 557,508 and the final offset exactly 557,508. The resulting glyf
population is 3,583 simple, 2,607 composite and 63 empty glyphs. A simple
glyph has at most 43 contours/852 points, strictly increasing in-range contour
ends, legal repeat expansion, flag bits only 0..5, checked signed coordinate
deltas and instruction length at most 534. Instructions are range-validated
and ignored. Consecutive off-curve points create the exact midpoint with ties
away from zero; contours close to their first point.

A composite glyph accepts only raw component flag masks
`1003,1006,1007,1022,1026,1027,1106,1107,1206,1207,1226,1227,1306`
(hex). Every component uses XY arguments; word/byte signedness, rounding,
MORE_COMPONENTS, instructions, USE_MY_METRICS and UNSCALED_COMPONENT_OFFSET
follow those bits. Point matching, scale, X/Y scale, 2x2 transform, scaled
offset, overlap and every unlisted bit reject. Component glyph IDs are in
range, recursion is acyclic, components are at most eight and depth at most
four. The generated profile asserts the exact simple/composite/empty counts,
flag-mask set and maxima; startup rejects drift before the first editor.

Legacy `kern` is version zero with one version-zero format-0 horizontal
subtable, coverage `0x0001`, 2,727 strictly sorted unique pairs, in-range glyph
IDs and signed i16 values. It is parsed and checked but is never executed in
this profile because every supported DefaultLangSys selects a nonempty GPOS
kern feature.

### 9.2 Closed GDEF/GSUB/GPOS grammar and execution

GDEF is version 1.0. GlyphClassDef is wire format 2 and classifies 6,250
glyphs: 6,026 base, 54 ligature and 170 mark. AttachList is absent.
LigCaretList and its format-2 Coverage are present but have coverage count and
LigGlyphCount zero. MarkAttachClassDef is wire format 2 with 76 entries:
class 1 has 37, class 2 has 37, class 3 has one and class 4 has one. There is
no MarkGlyphSetsDef or ItemVariationStore. Missing glyphs are class zero.

GSUB is version 1.0 with 20 Script records, 29 Feature records, 40 Lookup
records and 36 LangSys records. Its closed subtable grammar is SingleSubst
type 1 formats 1/2 (10/13 subtables), AlternateSubst type 3 format 1 (one),
LigatureSubst type 4 format 1 (12), and ChainContextSubst type 6 format 2
(13). There are 70 ligatures and at most three components including the first.
The alternate lookup is index 30 and is parsed but unreachable because aalt
and salt are disabled. Chain context uses only Coverage 1/2 and ClassDef 1/2,
at most 122 coverage glyphs, 249 classed glyphs, class 4, 25 rules, backtrack
three, input count one, lookahead three and one SubstLookupRecord with
SequenceIndex zero. Referenced lookup indices are in range and their lookup
type is 1, so contextual recursion depth is exactly one and cannot cycle.
Accepted GSUB LookupFlag values are `0x0000`, `0x0001`, and `0x0009`.

GPOS is version 1.0 with 20 Script records, nine Feature records, 16 Lookup
records and 33 LangSys records. PairPos type 2 format 2 has exactly two
subtables: class matrices 53x80 and 5x2, ValueFormat1 `0x0004` (XAdvance),
ValueFormat2 zero. MarkBase type 4 format 1 has 11 subtables, MarkLig type 5
format 1 has three, and MarkMark type 6 format 1 has six. Every mark subtable
has ClassCount one; the maximum ligature component count is two, Coverage
count 631, ClassDef population 183 and class 79. The 4,250 ValueRecords contain
only checked XAdvance. Of 3,173 anchors, 3,147 are format 1 and 26 are format
2; there is no format 3, Device, VariationIndex or extension lookup. A format-2
anchor point is at most 35, must address the resolved unhinted glyf contour,
and its transformed contour-point coordinate is used; stored X/Y are still
range-validated and there is no invalid-point fallback. Accepted GPOS flags
are `0x0000`, `0x0001`, and `0x0004`.

Coverage format 1 glyph arrays are strictly increasing. Coverage format 2
ranges are strictly increasing/disjoint and StartCoverageIndex is the exact
cumulative prior count. ClassDef format 1 ranges and format 2 records are
bounded, ordered and nonoverlapping; omitted glyphs are class zero. Every
offset is checked as unsigned relative to its owning table/subtable before
addition, every count-product uses checked arithmetic, and lookup filtering
uses the GDEF classes. IgnoreBaseGlyphs, IgnoreLigatures and IgnoreMarks skip
only their named classes. RIGHT_TO_LEFT affects only CursivePos type 3, absent
here; high-byte mark-attachment filtering and USE_MARK_FILTERING_SET reject.
Unsupported format/type/version, unsorted coverage/class data, duplicate tag,
bad index, offset into a header, overlap, overflow, cycle or cap excess rejects
the font at startup. The runtime never silently skips a malformed subtable.

The only executable GSUB types/formats are type 1 formats 1/2, type 4 format
1, and type 6 format 2. Type 3 format 1 exists only in unreachable lookup 30
and is validated but never executed. The only executable GPOS types/formats
are type 2 format 2 and types 4/5/6 format 1. Coverage and ClassDef formats are
1/2; Anchor formats are 1/2. Device/VariationIndex, extensions, contextual
depth above one, cycles, mark-filtering-set, reserved flags, high-byte mark
filters, and every unlisted type or format reject the profile. Accepted lookup
flags are GSUB `0x0000`, `0x0001`, `0x0009` and GPOS `0x0000`, `0x0001`,
`0x0004`. RIGHT_TO_LEFT is ignored except for GPOS type 3, which is absent.

Script tags are Common/Inherited to DFLT, Latin to latn, Greek to grek,
Cyrillic to cyrl, Armenian to armn, Hebrew to hebr, Arabic to arab and
Georgian to geor. Every admitted language uses DefaultLangSys; no font-specific
LangSysRecord is selected, so locl is inactive. Required feature processing
precedes the frozen Tetra feature stages. Text languages und/en/uk/el/hy/he/ar/
ka never select MKD, SRB, KUR, SND, URD or another font LangSys. Missing DFLT,
latn, grek, cyrl, armn, hebr, arab, geor or its DefaultLangSys is startup
profile corruption; the shaper does not fall back to DFLT for a missing
script.

For the selected DefaultLangSys, the required feature index other than
`0xffff` runs first. GSUB stages then consider, in exactly this order, ccmp,
locl, isol, fina, medi, init, rlig, rclt, calt, liga and clig; a stage absent
from that LangSys is an empty stage. aalt, case, dlig, hlig, salt and every
application feature toggle are disabled. GPOS stages are curs, kern, mark and
mkmk; curs is absent. Within each stage, selected lookup
indices are de-duplicated and executed in ascending numeric LookupList order;
subtables use font order and stop after the first match. Context lookup records
use font record order. An unlisted feature or lookup is never executed.

The active GSUB closure by script is DFLT
`1,4,8,10,12,34-39`; latn `3,4,18,32-39`; grek/cyrl
`3,4,32-39`; armn/geor `4,34-39`; hebr `2,4,5,31,34-39`; and arab
`2,4,9,11,13-17,19,31,34-39`. Active GPOS lookups are DFLT/armn/geor
`15`; latn `4,12-15`; grek/cyrl `4,12,13,15`; hebr `5-9,15`; and arab
`0,1,5-9,15`. Each resolved GPOS `kern` feature is nonempty, so production v1
always ignores the legacy kern table; per-pair fallback is forbidden.

Shaping order is grapheme segmentation, bidi resolution, script itemization,
language selection, GSUB, GPOS, visual reordering, and caret-map construction.
The enabled feature order is the order in the canonical preimage. Required
features cannot be disabled by an application. User feature strings are not a
v1 input. Glyph advances and offsets are Q26.6. If the font supplies no valid
ligature caret for a multi-grapheme cluster, the cluster advance is divided
across its graphemes with checked integer quotient and the first logical
graphemes receiving the remainder in logical order; the RTL visual mapping is
then applied.

Script itemization first uses Script_Extensions intersected with the supported
set. Inherited adopts the base script inside its grapheme, then the nearest
preceding explicit supported script in the bidi run, then the nearest
following one, and finally Common. Common uses the nearest explicit supported
script in the same bidi run; equal distance chooses preceding; no candidate
remains Common. A change of resolved script, language, bidi level, or paragraph
ends a shaping run.

For an Arabic run, transparent Joining_Type values are skipped when finding
neighbors. For logical adjacent nontransparent A then B, a join exists exactly
when A has Joining_Type D, L, or C and B has D, R, or C. ZWNJ is U and breaks;
ZWJ is C. A glyph receives isol, fina, init, or medi according to joining
neither side, only the preceding logical neighbor, only the following logical
neighbor, or both. Exactly that form mask is enabled for the glyph. Non-Arabic
runs have no form mask. Tetra resolves required and enabled feature indices
from the selected LangSys, unions their lookup indices for each frozen feature
stage, removes duplicates, and executes the referenced lookups in ascending
numeric LookupList index. FeatureList record order is not an execution order.
Each lookup follows the closed registry below, OpenType lookup flags,
coverage, and first-applicable subtable rules. GPOS uses the same numeric
lookup ordering and checked Q26.6 accumulation.

Glyph rasterization is Tetra-owned. TrueType instructions are ignored, bitmap
strikes and color/SVG tables are rejected, and no auto-hinting occurs. Simple
and composite glyf outlines are transformed with Q16.16 checked arithmetic.
For a quadratic p0,p1,p2, flatness is
max(abs(p0.x-2*p1.x+p2.x),abs(p0.y-2*p1.y+p2.y)) in Q16.16 and the terminal
threshold is exactly 1,024. Nonterminal curves split at t=1/2 by three
successive checked midpoint operations with integer ties rounded away from
zero. Reaching depth 16 above the threshold returns PROCESS_LIMIT.

Terminal chords use nonzero winding. Horizontal chords do not cross; all
others use half-open y, including the lower endpoint and excluding the upper,
and a strict positive-x ray. Intersection comparisons use checked signed
128-bit cross products, so no division or floating point enters coverage.
Coverage uses a fixed 8 by 8 grid at centers (2i+1)/16 for i=0..7. A8 is
floor((covered*255+32)/64), with no gamma or subpixel filter. Glyph resources
then follow TD-007 canonical resource layout.

The HarfBuzz oracle identity is signed annotated tag 14.2.1, tag object
`77a832110d40b0179636f5be8f8781f8299d7e50`, peeled commit
`56feae4035bdd48f62ba2b8d8c16232d4d89b3a4`. The only admitted archive request
is
https://github.com/harfbuzz/harfbuzz/archive/refs/tags/14.2.1.tar.gz.
It must make exactly one HTTPS redirect to
https://codeload.github.com/harfbuzz/harfbuzz/tar.gz/refs/tags/14.2.1,
then yield 37,415,150 bytes, SHA-256
`3c2a9006a7e1bf58737e557014d7882c554c628fb379a9f00008f5ea53dbbdfb`,
3,888 tar entries and the sole prefix `harfbuzz-14.2.1/`. A commit-direct
archive is a different byte artifact and is forbidden even though it names the
peeled commit.

The FreeType oracle identity is GitLab tag `VER-2-14-3`, tag object
`c740f0fda4274d6ffd2e5b64a25b06ef69803a07`, peeled commit
`0a0221a1347e2f1e07c395263540026e9a0aa7c7`. The only admitted archive URL is
the bytewise concatenation, without a separator, of:

- `https://gitlab.freedesktop.org/freetype/freetype/-/archive/`;
- `0a0221a1347e2f1e07c395263540026e9a0aa7c7/`; and
- `freetype-0a0221a1347e2f1e07c395263540026e9a0aa7c7.tar.gz`.
It permits zero redirects and yields exactly 2,517,889 bytes, SHA-256
`11cd478953fc1d382f20a233b8e2aed6c31b47cbf0568c4bdb3334bcc1550698`,
818 entries and the sole prefix
`freetype-0a0221a1347e2f1e07c395263540026e9a0aa7c7/`.

These exact tools run only in the offline golden producer. HarfBuzz supplies
independent glyph/cluster/advance fixtures; FreeType with hinting and bitmap
loading disabled supplies independent outline and metric fixtures. Neither
defines runtime behavior, allocates production memory, owns TLS, links into a
runtime binary, or loads dynamically. Production manifests and tests reject
their symbols and shared objects.
The builder verifies tag object, peeled commit, redirect count/destination,
byte count, SHA-256, safe tar paths, entry count and sole prefix before extract.
Any extra redirect, mirror, alternate archive form, byte/tag/commit drift,
unsafe path, extra patch or entry/prefix mismatch closes oracle generation.

## 10. Layout, selection, caret, and hit testing

Paragraphs are separated by LF; LF belongs to the preceding paragraph for
logical indexing and has zero glyph advance. TAB is one grapheme and advances
to the next multiple of four U+0020 advances in the current run. UAX #14
provides normal opportunities. When no opportunity fits, emergency wrapping
chooses the last grapheme boundary whose leading edge does not exceed the
available width; an individual grapheme wider than the line occupies one line
and may paint outside its logical width subject to the normal clip. Text is
never split inside a grapheme. There is no automatic hyphenation.

For a PASSWORD request, segmentation, byte/grapheme positions, selection, and
history remain over the exact source bytes, but shaping receives one U+2022
BULLET for every non-LF source grapheme; LF remains a zero-advance hard break.
TAB, combining sequences, and the entire active preedit use the same
one-bullet-per-grapheme rule. Every resulting glyph run sets PASSWORD_MASK and
the snapshot sets PASSWORD_MASKED. No source scalar or source-dependent glyph
ID is admitted to a password DisplayList. The snapshot UTF8 section remains a
Tetra-internal, privacy-charged source copy and is never a Host payload.

The coordinator independently recomputes paragraph UTF-8 bytes, scalar count,
grapheme count, and hard-break position from the accepted rope root using the
same frozen data package. It accepts a result only when those values and every
grapheme boundary exactly equal the input and result sections. No second owner
can redefine a document boundary by returning self-consistent layout bytes.

The canonical selection stores logical anchor and focus. Its normalized logical
range is min/max byte offset; its direction remains anchor-to-focus.
Selection painting intersects that logical range with each UAX #9 visual run
and emits visual rectangles in line order. Selection does not reorder or copy
the bytes.

A collapsed selection has one logical boundary and an affinity. DOWNSTREAM
selects the visual leading edge of the next logical grapheme; UPSTREAM selects
the visual trailing edge of the preceding logical grapheme. At paragraph
start only DOWNSTREAM is valid; at paragraph end only UPSTREAM is valid; an
empty paragraph canonicalizes to DOWNSTREAM. At a bidi boundary both positions
may share a logical offset but have distinct visual edges.

Left and right arrow move to the adjacent visual caret stop on the current
line. Up and down preserve the Q26.6 desired inline coordinate and select the
nearest valid caret stop on the target line. Equal-distance ties choose
DOWNSTREAM for forward movement and UPSTREAM for backward movement.
Home/End select the first/last visual stop; Ctrl+Home/Ctrl+End select document
boundaries. Shift extends focus and preserves anchor. Word movement uses the
Unicode 17.0 word-boundary rules generated from the same UAX #29 data, then
clamps to grapheme boundaries.

Hit testing uses immutable hit-test cells derived from the same glyph and caret
map used for drawing. It chooses the containing line by half-open block-axis
bounds, clamps outside to the nearest line, then chooses the nearest caret
stop. The same tie rule as keyboard movement applies. No Host, GPU, DOM, or
accessibility API recomputes caret geometry.

## 11. IME transaction lifecycle

One editor has at most one composition transaction:

    IDLE -> STARTING -> COMPOSING -> COMMITTING -> IDLE
                                 \-> ROLLING_BACK -> IDLE

IME_START authenticates editor, window, focus epoch, document generation,
platform profile, context digest, privacy descriptor, native serial, and event
sequence. It captures the committed root handle, content digest, exact
selection, and transaction epoch. No committed document byte is changed.
Before enabling the platform protocol, Tetra publishes one TextImeContextV1.
A selection wider than the context cap uses the section 6.5
HAS_SURROUNDING-clear mode. Composition remains available, but surrounding
delete is denied. A password editor uses the redacted preedit-only mode.
Every committed text or selection change publishes the next context sequence
before further IME input is admitted.

IME_UPDATE replaces the complete private preedit payload. Tetra validates
UTF-8, script/font profile, replacement range, preedit caret range, and all
caps, then builds a transient layout overlay against the captured selection.
The overlay may emit composition underline and candidate caret glyph runs, but
it is not a document root, undo unit, clipboard source, or a11y value.
Accessibility receives COMPOSITION_CHANGED with state and bounds only. A
password overlay uses the exact bullet masking rule in section 10, although
the authorized platform IME may retain its own current composition for its
candidate interaction until commit or rollback.

IME_COMMIT validates against the same focus epoch and transaction epoch,
reserves all live/history/snapshot/a11y storage, builds the replacement and
inverse bytes privately, and publishes exactly one document generation and one
IME_COMMIT history group. The committed selection is the requested valid
grapheme boundary after the inserted text. Preedit bytes are scrubbed after
the old overlay readers release.

IME_CANCEL, FOCUS_LOST, window destruction, capability loss, stale context,
limit failure, privacy denial, or Host death transitions through ROLLING_BACK
when the transaction cannot continue safely. An otherwise well-formed update
for an unsupported script or missing admitted glyph rejects only that update,
preserves committed text and the prior preedit, restores the complete
canonical platform mirror, and returns UNSUPPORTED. Only an authenticated
impossible invariant is CORRUPT and closes the domain. Since preedit never
mutated the committed rope, rollback restores the captured selection and
content generation exactly, invalidates the overlay, emits
COMPOSITION_CHANGED followed by required selection/caret events, and scrubs
private bytes. A late event from an old focus or IME epoch returns
STALE_GENERATION with no state change.

Wayland uses the atomic batch and mismatch/resync rules in section 6.5. Web
TextUpdateEvent ranges are UTF-16 code units; Tetra converts them against the
authenticated EditContext mirror, rejects surrogate or grapheme splits, and
applies the same transaction engine.

## 12. Undo, redo, and history retention

Each committed text mutation owns exact inserted and deleted UTF-8 inverse
bytes plus before/after selections and affinities. Undo and redo are normal
atomic transactions that pass Unicode, privacy, cap, snapshot, and a11y
preflight. Undo moves one whole group to redo; redo moves it back. A new
non-history edit clears redo and scrubs its unshared bytes. Selection-only
movement is not a history entry.

Adjacent TYPE edits coalesce only when every canonical coalescing predicate in
section 7 holds. Backspace/delete, newline, paste, cut, replace, IME, selection
change, caret movement, privacy change, script/direction change, focus change,
or elapsed time above the limit closes the group. The monotonic timestamps are
recorded evidence inputs, not wall-clock time.

Before admitting a new group, the coordinator computes the post-commit entry
and payload charges. If the per-editor or domain history payload would exceed
its cap, it evicts oldest complete undo groups, scrubs bytes no longer shared,
and recomputes the charge. It never evicts the group currently being undone or
redone and never splits a group. If the new group still cannot fit after every
eligible eviction, the edit returns PROCESS_LIMIT with no mutation. V1 has no
non-history text mutation path.

History bytes inherit the joined document privacy descriptor. Retention ends
on eviction, redo clear, editor destroy, domain close, or generation
corruption. Shared immutable chunks are scrubbed only after their final owner
releases; unshared history chunks are scrubbed immediately.

## 13. Glyph and cache integration

Text layout does not add a cache class. It uses TD-007 GLYPH only: 4,194,304
bytes and 15,360 entries per privacy domain, within the combined Surface cache
cap of 16,777,216 bytes and 32,768 entries. Accounted bytes include payload,
the identity/index/LRU metadata, allocator and page rounding, and tombstones as
TD-007 requires. The coordinator alone creates candidate resources, admits,
touches, evicts, and charges entries using TD-007 deterministic LRU. There is
no layout or raster worker in the v1 text profile.

TextGlyphSourceIdentityV1 is a 192-byte, 64-byte-aligned record:
abi_version:u32 at 0, record_bytes:u32 at 4, font_glyph_id:u32 at 8,
resource_format:u32 at 12, font_size_q26_6:i32 at 16,
device_pixel_ratio:u32 at 20, subpixel_x_q6:u32 at 24,
subpixel_y_q6:u32 at 28, transform_q16_16[6]:i32 at 32,
raster_profile:u32 at 56, reserved_zero:u32 at 60,
text_profile_digest[32] at 64, font_digest[32] at 96,
source_identity_digest[32] at 128, and reserved_zero[32] at 160. Format is
TD-007 GLYPH_A8 1, raster profile is TETRA_A8_8X8_V1 1, device-pixel ratio is
one or two, and each Q6 phase is 0..63. The transform is the exact six-value
canonical affine transform used to generate the resource. source_identity_digest
is SHA-256 of the complete record with bytes 128..159 zero.

That digest is TD-007 `source-identity digest`; the final
SurfaceCacheRefV1.key_digest is computed only by TD-007 from its exact domain
string, little-endian GLYPH class, this source identity, and the complete
PrivacyDescriptorV1 digest. Document bytes and selection are not identity
inputs after shaping; glyph-run layout is separately generation-bound. A less
restrictive privacy descriptor cannot reuse a stricter entry downward.
Generation, profile, font, size, transform, phase, device-pixel ratio, raster
profile, format, or privacy drift misses deterministically.

SurfaceDisplayListBundleV1 receives GLYPH_RUN commands and canonical glyph A8
resources. Its glyph instances carry glyph resource ID, advance, and offset.
The source UTF-8, cluster text, selection bytes, IME preedit, language tag, and
history never enter the DisplayList or Host. DisplayList content and privacy
digests transit through PreparedRasterPlanV1/PreparedGPUPlanV1 exactly as
required by TD-007.

## 14. Accessibility tree and event protocol

Every live editor publishes exactly one stable TEXTBOX semantic node beneath
its Surface window node. The node is generated by Tetra from the committed
document and the accepted layout generation. It carries editable/read-only,
multiline, focus, invalid, required, composition, password/protected state,
name, value, logical grapheme selection, caret affinity, line count, and
Q16.16 bounds. Layout Q26.6 converts to Q16.16 by a checked left shift of ten;
window origin uses the same checked representation.

Normal values may contain the complete document because the document cap plus
record metadata fits the 1,048,576-byte a11y snapshot cap. A PASSWORD node
never exports document bytes or any length-dependent field. Its value is the
constant nine UTF-8 bytes `protected`; selection_start_grapheme,
selection_end_grapheme, and caret_grapheme are zero, caret_affinity is
DOWNSTREAM, and hard_line_count is one. Its PROTECTED_VALUE flag is set,
copy/cut is disabled, and its value digest and event payload digests cover only
the constant representation, event kind, public state, and generations, never
secret text, position, selection length, line count, replacement range, or a
digest derived from them. If accessibility.local policy is denied for another
node, the bridge publishes the same protected representation and STATE_CHANGED;
it does not silently export bytes.

For PASSWORD and policy-protected nodes,
`TextA11yNodeV1.source_document_digest` is not the document content digest.
Its SHA-256 preimage is, in exact order: the 31 ASCII-plus-NUL bytes
`tetra.a11y.protected-source.v1\0`; editor_handle:u64, window_handle:u64,
semantic_id:u64, document_generation:u64 and snapshot_generation:u64, each
little-endian; SHA-256 of the exact nine bytes `protected`, namely
`9b2bbce6c72dd9bbd9c7a9976d5d76d1fcc2bb9832dec246375bb92006beccc3`;
state_flags:u32 little-endian; TextProfileV1 digest; and privacy descriptor
digest. All counts, positions, ranges, source bytes and source-derived digests
are absent. Normal authorized nodes use the exact document content digest.
The header carries the exact source-set digest from section 6.6. Mixing the
node modes or substituting a single-node digest for that set digest is CORRUPT
and closes the a11y bridge.

The exact committed event order is:

1. TEXT_CHANGED with old/new generations and atomic replacement digest;
2. SELECTION_CHANGED when anchor, focus, or direction changed;
3. CARET_MOVED when collapsed caret or affinity changed;
4. BOUNDS_CHANGED after the matching layout snapshot is accepted.

Preedit emits COMPOSITION_CHANGED without TEXT_CHANGED. IME commit follows the
normal committed order and then clears composition state. Focus and lifecycle
use the ordering in the canonical preimage. Events are sequence-numbered and
reserved before commit. The per-window queue holds 64; a 65th nondroppable
event returns EVENT_OVERFLOW and closes the semantic bridge before a document
commit that required that reservation.

Linux maps the copied tree and action records to the local AT-SPI editable-text
bridge under accessibility.local sink 19. The bridge uses scalar offsets and
the exact queue, in-flight, deadline, disconnect, and shutdown rules in
section 6.6.

Web publishes each window snapshot through the exact TD-007-WM
`WebSemanticMirrorV1`. One compiler-owned, co-located semantic root contains
one `role="textbox"` div with one Text child per live editor; only the focused
textbox is associated with the window-owned EditContext. The tree is a copied
accessibility/IME projection, never a visual renderer or editing authority.
Before editor allocation, the Chrome preflight must bind every AX textbox to
the exact mirror backend DOM node and prove role, value/redaction, selection,
caret, exact bounds and every required authenticated edit action. If any
property or action is absent, Web text accessibility and editor allocation
return UNSUPPORTED; role/value-only evidence cannot satisfy the gate.

The only DOM exception is the exact compiler-owned TD-007-WM structure.
Textarea, input, contenteditable, arbitrary/application DOM, offscreen or
hidden editor, visual DOM text and Host-committed edits remain release-blocking
violations. Platform callbacks query only copied, generation-bound snapshots.
No platform object owns a Tetra buffer.

## 15. Clipboard and privacy

Every document and transient byte owner carries an exact
PrivacyDescriptorV1 digest. Editing joins source ancestry by maximum class,
purpose intersection, and provenance union. Display uses local.display purpose
1 and sink 2, max Secret. Clipboard write uses local.clipboard purpose 2 and
sink 3, max Sensitive. Accessibility uses purpose 18 and sink 19, max Secret.
IME uses purpose 19 and sink 20, max Secret.

Copy requires focused selection, explicit user gesture, surface.clipboard
capability, OS permission, exact current generation, and policy authorization.
It copies the logical UTF-8 selection, not visual run order, into a bounded
temporary buffer. Secret content cannot reach the max-Sensitive clipboard sink
without a valid explicit declassification authorization. Password content
always denies. The Host copies bytes to the OS clipboard and acknowledges
before Tetra scrubs its buffer. Clipboard write failure does not modify the
document or selection.

Cut performs the complete delete/history/layout/a11y preflight and reserves its
transaction before issuing the clipboard write. The coordinator holds the
editor in EDITING, returns BUSY to later input, writes the exact selection, and
publishes one CUT deletion only after the matching Host acknowledgement. A
write denial, timeout, Host death, mismatched acknowledgement, or canceled
gesture releases reservations and leaves the document unchanged. The OS may
already contain a copied value if acknowledgement was lost; Tetra never
deletes text without positive acknowledgement.

Paste requires explicit user gesture and reads at most 1,048,320 bytes through
the copied Host API. Dynamic external clipboard ingress receives the policy
engine's authenticated descriptor; an absent provenance is classified at
least Sensitive with USER_CLIPBOARD provenance. Tetra validates UTF-8,
normalizes line endings, joins privacy, checks the complete resulting
paragraph/script/font/history/document caps, and commits one PASTE transaction.
Failure scrubs the temporary bytes and leaves all editor state unchanged.

There is no clipboard polling, internal clipboard history, delayed render
callback, borrowed OS pointer, HTML/rich-text flavor, drag/drop alias, or
automatic cross-window paste. Web requires the pinned user-activation token;
Linux requires the exact seat/serial authorization. Tokens are single-use and
bound to editor, generation, subject, sink, and monotonic expiry. A clipboard
acknowledgement is accepted only within 2,000,000,000 monotonic nanoseconds of
dispatch and before token expiry, whichever comes first.

## 16. Deterministic bounds and admission

All limits in the canonical preimage are inclusive. Counts are checked before
multiplication or allocation. The per-domain limit is 100,663,296 bytes and
the process-wide text governor is 134,217,728 bytes. The process governor has
one and only one atomic counter, `atomic_u64 text_bytes`. Each Text privacy
domain has one coordinator-private `u64 domain_bytes` and eight
coordinator-private class counters; they are not falsely described as one
multiword atomic. Host threads and readers never write them.

Runtime handle 2 owns these fixed process-lifetime records before Text
admission: one 64-byte, 64-aligned `TextProcessGovernorV1` containing
`text_bytes`, constant cap, domain/class counts and zero reserved bytes; and
fourteen 128-byte, 64-aligned `TextDomainGovernorV1` rows indexed exactly by
Surface owner ordinal. A domain row contains ordinal, `domain_bytes`, eight
`class_bytes:u64` entries in `TextChargeClassV1` order, constant domain cap and
zero reserved bytes. Every byte counter starts zero. These global control
records use the Runtime pair; they are not user text allocations and do not
copy the row TEXT pair.

Every byte belongs to exactly one class, including allocator rounding,
alignment, page slack and that allocation's charge metadata:

| Class | Included bytes | Domain class cap |
| --- | --- | ---: |
| `LIVE_TEXT` | document headers and live chunk headers/payload | 16,777,216 |
| `ROPE_CONTROL` | rope/control metadata defined below | 100,663,296 |
| `HISTORY` | history headers and inverse payload | 16,777,216 |
| `COMPOSITION_IME` | composition/preedit, IME state/input and IME Host copies | 100,663,296 |
| `LAYOUT` | jobs, inputs, results, aggregates and leases | 33,554,432 |
| `A11Y` | snapshots, events, actions, replies and a11y Host copies | 4,194,304 |
| `CLIPBOARD_HOST_COPY` | transfer records, payload and clipboard Host copies | 16,777,216 |
| `TRANSACTION_SCRATCH` | private mutation scratch | 8,388,608 |

`ROPE_CONTROL` includes rope nodes/edges, registries, reader slots, tombstones,
input queues, semantic reservations, font/parser workspace and shared Text
metadata.

The coordinator executes one exact reservation transaction. It computes the
allocator-rounded eight-element delta vector and checked total, then
preflights class counters in enum order and `domain_bytes` without mutation.
It next acquire-loads process `text_bytes` and runs a compare-exchange loop
with acquire-release success and acquire failure. Overflow or a value over
134,217,728 returns PROCESS_LIMIT with no mutation. CAS loss reloads the
winner's value and retries; there is no wait, victim or active eviction. After
one successful process CAS, the coordinator stores class counters in enum
order and `domain_bytes` last. Those stores cannot fail because that
coordinator is the only writer and admission remains held. No pool slot or
memrt allocation is touched before this sequence completes.

After reservation, allocator-backed bytes use only the authoritative row TEXT
pair described in section 5.3. The memrt 100,663,296-byte domain budget is a
second fail-closed safety boundary over directly owned allocations, not the
owner of the Text semantic counters. Host-side copied buffers are not memrt
allocations: their exact rounded capacity is reserved in
`COMPOSITION_IME`, `A11Y` or `CLIPBOARD_HOST_COPY` before serialization and
remains charged until one authenticated acknowledgement, timeout, disconnect
or shutdown outcome becomes terminal. The Host receives complete bytes only;
it receives no Tetra pointer, owner handle, Memory pair or counter address.
Inbound Host records enter only a preallocated, precharged queue slot and are
parsed after the complete authenticated copy.

On prepublication allocation, build or digest failure, the coordinator scrubs
and frees partial objects in reverse physical order, checked-subtracts
`domain_bytes` and the eight class counters in reverse enum order, then
checked-CAS-subtracts the exact process reservation. A pre-process-CAS failure
has nothing to roll back. After publication, a terminal object or Host copy is
released by the same domain coordinator only after readers/transfers are
terminal and scrub succeeds; it uses the same reverse local then process
order. Underflow, duplicate release, wrong class or release before terminal is
CORRUPT, closes logical domain admission and reuses no affected slot. A bridge
failure after text publication closes the bridge and terminalizes its copy
charge but never rolls back committed user text.

TD-007 glyph-cache bytes remain charged exactly once under the same row's
RENDER pair and Surface cache governor, never again under TEXT. A class subcap,
domain cap, process cap or memrt budget failure is PROCESS_LIMIT. Only eligible
oldest history groups and TD-007 cache entries use their declared deterministic
eviction rules.

The 8 MiB transaction scratch pool is domain-owned and never borrowed from
frame scratch. One mutation reserves its exact paragraph bytes, generated
Unicode arrays, staged rope records, inverse bytes, layout metadata, and digest
workspace. Reservation order is editor slot, live chunks, rope metadata,
history, snapshot, a11y, scratch, then outbound event slot. Release is reverse
order. Two editors contend by monotonically increasing editor handle; the
later handle returns PROCESS_LIMIT rather than waiting while the earlier
transaction holds a reservation.
Layout inputs and results share the declared 32 MiB per-domain immutable
layout-block charge. The charged sum is the current input, every retained
paragraph result including allocator rounding, the aggregate header/entry
array and its lease/reader records; the complete sum must be at most
33,554,432 bytes at every checkpoint. Each paragraph result and the aggregate
itself must also be at most 16,777,216 bytes. A later paragraph that would
cross either bound fails before allocation, scrubs all unpublished children
and publishes no prefix. These blocks remain private until aggregate
publication and never borrow frame scratch.

For the 16,777,216-byte result cap, the exact size is the checked 64-byte
alignment of the header, nine-entry table, and each section in order. The
valid major-cap vector is 262,144 UTF-8 bytes, 262,144 graphemes, one bidi run,
one visual line, one glyph run, 262,144 glyphs, 262,144 caret stops, and five
hit-test cells; it occupies 16,254,144 bytes. Each cell names at most 65,535
caret stops. An individual count plus one or any vector whose checked packed
size exceeds the byte cap rejects before writing a result.

The font verifier runs before the first editor allocation and charges its
bounded table directory and outline workspace. A malformed pinned resource is
ABI_MISMATCH and closes the text profile for the process. It never searches for
a substitute font.

## 17. Concurrency, memory ordering and failure semantics

The UI coordinator is the sole authoritative-state mutator and allocator.
Host callbacks copy a complete TextInputRecordV1 into the existing bounded
Surface event queue and return; they cannot recurse into editor code. The
coordinator acquires the record, checks sequence and epochs, and executes the
canonical commit order. It is also the sole writer of domain/class governor
counters and the only code that may resolve the authoritative row TEXT pair.
The process counter is the only Text atomic governor word. Its successful
reservation/release CAS orders cross-domain process capacity; it does not
publish document state.

Private staged records are not reachable from a published handle. After all
digests and invariants pass, the coordinator uses one acquire-release
full-control CAS into PUBLISHING, updates the coordinator-private registry
slots, then release-publishes exactly one `TextPublishedGenerationV1` handle
and release-transitions to READY or COMPOSING. Readers acquire that aggregate,
validate generation and digest, then claim exactly one reader slot. Release
transitions that slot to RELEASED. The coordinator first closes admission and
then acquire-observes all slots before scrub and reuse.

Layout is coordinator-only and may span bounded event-loop turns through the
private `TextLayoutJobV1` state machine. Each poll executes the exact section
6.4 quantum on that coordinator; there is no Kernel program ID or Kernel job,
completion queue, helper, ticket, wake, worker TLS, parallel builder, or
cross-thread cancellation race. The job retains an exclusive child loan of
the editor, so no later transaction can supersede it. Explicit cancel, RAII
drop, cap failure or shutdown scrubs the current input and every retained
unpublished child before releasing the loan. Only VERIFY_PUBLISH can expose
the complete aggregate; no published result is mutated.

Authentication, ABI, generation, sequence, range, Unicode, profile, privacy,
cap, reservation, build, or digest failure before publication has no visible
mutation. IME failure additionally performs the exact rollback in section 11.
A stale layout or a11y result is discarded. A fault after internal publication
cannot partially update DisplayList because the next DisplayList generation
is built privately and swapped only after validation.

Platform a11y or IME delivery can fail after a text commit already became
authoritative. Such failure does not delete user text or synthesize rollback.
It closes only that platform bridge, emits HOST_DEAD to the application, and
requires a new focus/window generation before bridge re-entry. No alternate
editor or semantic transport is selected.

Shutdown order is normative and non-reorderable:

1. release-close editor and domain admission;
2. revoke focus, IME commands, accessibility actions and clipboard gestures;
3. resolve each clipboard and Web single-flight terminal CAS;
4. discard and scrub every unpublished layout input/result;
5. drain or reject copied input and semantic queues exactly once;
6. close snapshot admission and wait for every claimed reader release;
7. scrub composition, history, rope and temporary chunks in owner order;
8. close AT-SPI/Web semantic bridges and acknowledge Host detach;
9. verify all eight class counters, domain total and outstanding Host-copy
   charges are zero, then publish logical TextDomain CLOSED and retire
   exhausted generation-tagged slots;
10. leave the process-lifetime authoritative TEXT pair ACTIVE for other
    logical lifecycles and for ordered global memrt shutdown.

No step frees a byte or descriptor still named by a later step. A deadline or
Host death changes a pending operation to its declared failure outcome but
does not skip its terminal ownership and scrub proof. Global shutdown later
closes owner rows 13 through zero in descending order, TEXT before RENDER, then
closes Runtime handle 2 and quiesces the typed-owner directory. Editor/window
teardown never performs those Memory-domain transitions.

Status is the independent closed TextStatusV1 enum defined in section 7; it
does not alias ExecStatusV1. INVALID_UTF8,
INVALID_SCALAR, and INVALID_BOUNDARY map to INVALID. Unsupported script, font,
or platform capability maps to UNSUPPORTED. Every declared storage/count cap
maps to PROCESS_LIMIT. Privacy failure maps to PRIVACY_DENIED. Stale handle,
generation, focus, IME epoch, or result maps to STALE_GENERATION. An
authenticated impossible invariant maps to CORRUPT and closes the editor
domain. An authenticated cancellation maps to CANCELED; an edit rejected
while a CUT or platform request is in flight maps to BUSY. A source-visible
generation increment beyond `0x7fffffffffffffff` maps to PROCESS_LIMIT with
GENERATION_LIMIT and retires its producer before overflow.
Diagnostic is zero for OK and, on failure, only for EVENT_OVERFLOW, DEADLINE,
HOST_DEAD and BUSY; every other exact status/diagnostic pair is the closed map
in section 6.9.

## 18. Platform IME profiles

### 18.1 Linux

The general A11 rendering/performance profile remains the Weston 13 profile;
it is not Linux IME evidence because Weston 13 exposes only text-input-v1.
Linux IME uses the separate immutable profile `A11-TEXT-SWAY19-v1`, generated
at `docs/contracts/surface/a11-text-ime-environment-profile.v1.json` by
V1-076A and leased as `CAP-A11-TEXT-SWAY19-V1` by V1-076D/E.

The text profile pins Sway 1.9 commit
`1a3cfc50c15124c2be18c025e609112ee15de4aa`: its official commit archive is
5,582,007 bytes with SHA-256
`1cb514c03c3b12f96ee57c9b69616c7aa7503c38dc3112d055e0566b65780f3c`.
It pins wlroots 0.17.1 commit
`3f2aced8c6fd00b0b71da24c790850af2004052b`: its official commit archive is
608,140 bytes with SHA-256
`299b3f25fd244718b09c3441cb44a4b1b0600d948ca1b9484efd645873902957`.
Sway `sway/server.c` is 14,440 bytes with SHA-256
`62dc0320adab0bca2c1f8a87151455c429955d9b190610f46b5eaf0914f6c366`;
wlroots `types/wlr_text_input_v3.c` is 11,529 bytes with SHA-256
`839d55ff3fec63d1db3c914091579c57dda0ac5d21977de416b9cfbe6b2cbaaa`.

The profile receipt binds both archive and source digests, executable and
shared-object digests, boot/machine ID, a real input-method-v2 process identity,
the raw `wl_registry` advertisement, negotiated text-input-v3 interface
version exactly one, and the complete protocol trace. A mock global, synthetic
input method, version substitution, or Weston trace fails before allocation.

The sole Linux protocol bytes are Wayland protocols 1.49 commit
ee78491a237eaff9389a0ccf8680521d074407d3,
unstable/text-input/text-input-unstable-v3.xml, 28,120 bytes, SHA-256
160815cda13c285a30df1971d8f0a5b3aac07071537df59916d2f748b18e4f59.
The canonical preimage records the exact immutable GitLab raw URL.
The Host binds zwp_text_input_manager_v3, enables one focused editor per seat,
sets bounded surrounding UTF-8 text and byte cursor/anchor, sets content type
and cursor rectangle, and copies each done-serial batch. The compositor cannot
address the rope or commit directly. Missing global, version mismatch, invalid
payload, or context divergence returns UNSUPPORTED or STALE_GENERATION before
an editor transaction. A serial mismatch follows the mandatory apply-without-
acknowledging and resync procedure in section 6.5; it is not rejected and is
not treated as a monotonic compositor event number.

### 18.2 Web

The sole Web protocol is W3C EditContext revision
de324390a56499051e76cb17d38b7daa4cc2c5ec. Its normative index.html source is
71,999 bytes, SHA-256
913ec72b6d5b5fb73236e4b27e69c96a11de46927b3aa7a0407672789f717a56.
The exact source concatenates base
`https://raw.githubusercontent.com/w3c/edit-context/` with path
`de324390a56499051e76cb17d38b7daa4cc2c5ec/index.html`.
The old 2,354-byte proposal `editcontext.webidl` is rejected provenance, not
authority, because it lacks the selected API.

The implementation authority is Chromium tag 148.0.7778.97 commit
`6b3fa66a923a9442c8ab0bc71b4b41ff24528d3b`. At that tag,
`edit_context.idl` is 1,522 bytes with SHA-256
`60ddbc698a9d12873d019eed64d93bceb313d43d759b3411473e4f221eaebae3`,
`edit_context.cc` is 38,772 bytes with SHA-256
`e588da0efc79bc3a03976d9e68197a2422a24d04104f48d620632316882cf60f`,
`edit_context.h` is 15,687 bytes with SHA-256
`4157ed1b93db4414755cb1e5aed3b537645fc835ab47bb425f0162f536462acc`,
and `html_element.idl` is 4,605 bytes with SHA-256
`6c941329d64a8ebff6661344f2cbf3d6acc86a9632816e69b47bda77ebde5610`.

The tested binary is Chrome for Testing 148.0.7778.97, revision 1610480,
whose Linux-x64 archive SHA-256 is
`8a760543807c67d3836d530cc4bc2e39c93e217f1629ec6ea311415fdfa21a75`.
Before editor allocation the Host records property descriptors and requires
window.EditContext,
focused semantic textbox EditContext association, textupdate, textformatupdate,
characterboundsupdate, updateText, updateSelection, updateControlBounds,
updateSelectionBounds, updateCharacterBounds, attachedElements identity,
compositionstart/end, exact UTF-16 range behavior, and bounds round-trip.

Each Surface window has one compiler-owned TD-007-WM semantic root and one
EditContext. The EditContext is associated only with the focused semantic
textbox; focus change detaches the old association before the next
generation-bound attach. EditContext state is the copied TextImeContextV1
window, UTF-16 selection relative to that window, current composition range,
and bounds. `textupdate` is copied into TextInputRecordV1 and Tetra remains the
sole committer. After acceptance Tetra sends the exact full mirror and bounds
back; rejection sends the same canonical restore. The Host admits no later
edit before restoration.

The complete DOM projection, mutation observer, staging/rollback, action
lifecycle, 96-MiB subcap and exact DOMRect/AX backend-node evidence are frozen
by TD-007-WM. Capability absence or semantic mismatch is UNSUPPORTED before
editor allocation. A textarea, input, contenteditable, arbitrary/offscreen
element, browser-executed delete, beforeinput-only path, hidden editor or
visual DOM text renderer is a release-blocking violation.

Every EditContext range is counted in UTF-16 code units. An endpoint between a
surrogate pair rejects the event. A characterboundsupdate endpoint must be a
scalar boundary. The returned array has one DOMRect per UTF-16 code unit in the
requested range; both units of a supplementary scalar repeat the same
grapheme-union rectangle. CSS-pixel DOMRect values are checked conversions of
the Q26.6 caret/layout map and cannot be recomputed by JavaScript.

## 19. Migration and compatibility

The existing lib/core/surface/text.tetra flat TextBuffer and
lib/core/widgets/widgets.tetra TextBox are legacy input surfaces. A one-time
adapter may import a buffer only when its UTF-8 is valid, all scalars and
scripts satisfy this profile, every paragraph and document cap passes, its
byte caret is exactly a computed grapheme boundary, and no composition is
active. The adapter copies bytes into a new rope, creates generation one,
publishes a new semantic node, and returns the new editor handle. The caller
continues to own and dispose the old buffer. There is no dual write, shared
storage, byte-caret rounding, or active-composition conversion.

Compatibility TextBox methods may forward to the new editor after successful
import, but they cannot expose the flat buffer as current state. Code that
requires caller mutation of the old buffer remains legacy and cannot claim
V1-076. Current lib/core/i18n direction helpers may select UI defaults, but
they do not override Unicode 17.0 bidi results.

ABI version is exactly one. A reader that does not recognize the ABI,
TextProfileV1 digest, platform profile, font digest, or Unicode manifest
rejects before nested offsets. Reserved fields, enum values, or sections are
not extension points. A semantic change requires a new decision, ABI/profile
version, migration rule, negative campaign, and transitive evidence
invalidation.

A changed Memory domain-binding, typed-owner-directory or domain-owner-layout
digest; Surface owner-row lifecycle; TEXT budget or resolver predicate;
process/domain/class governor protocol; Host-copy charging rule; or TD-007
execution descriptor also requires a successor TextProfileV1 digest and
invalidates every V1-076 binary, cache identity and evidence row.

## 20. Required negative tests and campaigns

The implementation evidence must include all of these failures:

- malformed, overlong, truncated UTF-8; unpaired Web surrogate; NUL,
  noncharacter, forbidden control, unsupported script, missing glyph, and
  profile digest drift;
- every exact equality boundary and boundary plus one for document, paragraph,
  grapheme, line, leaf, node, edge, history, preedit, snapshot, bidi run, glyph
  run, glyph, a11y, clipboard, font parser, outline, scratch, and domain caps;
- stale/mixed Memory binding, typed-owner-directory or domain-owner-layout
  digest; non-ACTIVE owner row or TEXT pair; ordinal, owner handle/generation,
  root/registry generation, privacy digest, domain kind or budget mismatch;
  caller, Runtime handle-2 or RENDER pair substitution; a persistent TEXT-pair
  copy; pair closure on editor/window teardown; and allocation through a lane,
  worker TLS, `ExecDomain` or second allocator;
- each class cap, domain total and process total at exact limit and limit+1;
  process-CAS loss before/after another domain reservation; a local counter
  mutation before process reservation; multiword-CAS emulation; reordered or
  duplicate rollback/release; class mischarge; process/domain underflow; and
  failure after every physical allocation with exact reverse scrub and charge
  restoration;
- Host input with a retained pointer or Memory pair, partial record copy,
  parsing before authenticated complete copy, unreserved outbound capacity,
  Host-side counter mutation, acknowledgement/timeout/disconnect race, wrong
  copy class, duplicate charge release and shutdown with a nonterminal copy;
- compiler registry/module spoof, forged/cast/default opaque, copy/compare/
  serialize/capture/send, use-after-consume/drop, wrong editor/job owner,
  editor access during layout loan, source byte/scalar position, Host ingress
  reference, raw input record, config/feature extension, generation narrowing,
  zero/negative source generation, physical generation bit 63, count
  conversion overflow, and every exact TETRA2701..2705 diagnostic;
- every legal/illegal TextSourceCallV1 and TextSourceResultV1 outcome/status/
  flag/owner/state/payload matrix row, short/oversize result, digest/padding/
  generation drift, owner substitution, copy capacity failure, abort-ack loss,
  and proof that malformed ABI never constructs a source owner;
- rope packing at every 2,048/4,096 edge, singleton obstruction, global-end
  exemption, LF right-biased end, deque tie, quadratic-reference differential,
  one-million 1-byte atoms, scratch accounting, 7/8/16/17-child recursive
  borrow/merge/split/root cases and failure at each staging/reclamation step;
- layout poll at every stage quantum and one over, cursor resume, pending RAII
  drop, poll/work cap, wrong pair, cancellation between units, no-progress
  detector, document aggregate child reorder/substitution and partial-prefix
  publication;
- byte or UTF-16 offset inside a scalar or grapheme, stale handle, stale focus
  epoch, stale IME epoch, matching/lagging/repeated/near-wrap Wayland serial,
  mixed hidden-cursor sentinel, sequence gap, context digest mismatch, and
  generation exhaustion;
- UAX #9 maximum depth and one beyond, unmatched isolates, bracket mirroring,
  mixed Hebrew/Arabic/Latin selection, ligature caret ties, combining marks,
  regional indicators, ZWJ sequences, and paragraph-boundary edits;
- IME update/commit/cancel at every state, focus loss during preedit, Host
  death, queue overflow, reservation failure at each commit stage, and exact
  rollback verification;
- undo/redo group cap, history payload cap, deterministic whole-group eviction,
  redo scrub, shared-chunk retirement, new-group-too-large denial, and
  privacy change between history operations;
- glyph-key collisions, stale generation, privacy downgrade attempt, LRU
  equality tie, cache plus-one, malformed glyf/GSUB/GPOS, composite cycle, and
  curve-depth overflow; plus every unlisted lookup/format/flag, contextual
  cycle, FeatureList-order execution, unreachable type-3 execution and legacy
  kern use; exact font directory/table/checksum drift, malformed cmap/loca/
  coverage/class/anchor/value records, wrong script/LangSys fallback, mutable
  Learn page, oracle tag/commit/redirect/archive/prefix mismatch, and runtime
  oracle symbol/load attempts;
- a11y event overflow/order/generation/privacy, password redaction, denied
  accessibility policy, stale bounds, platform callback after destroy, and
  semantic bridge failure after a committed edit; duplicate action reply,
  scalar/grapheme mismatch and Chrome role/value without editable actions;
- clipboard without gesture/capability/permission, Secret-to-Sensitive denial,
  oversize paste, invalid clipboard UTF-8, Host failure, token replay, and
  temporary-buffer zero verification;
- Web EditContext absence and method/event mismatch, malformed or
  application-owned semantic root, hidden/offscreen editor detector, second
  EditContext or in-flight edit, stale mirror/action reply, canonical-restore
  omission, focus switch with late event, unexpected MutationObserver record,
  protected-value leak, DOM-to-Tetra reconciliation attempt, system-font
  access detector, and runtime HarfBuzz/FreeType/ICU/Pango symbol or
  dynamic-load detector;
- Linux missing text-input-v3 global, wrong XML/profile digest, invalid done
  batch, serial mismatch that fails to apply editor changes or advances
  acknowledged context, missing resync, non-grapheme delete-surrounding range,
  and GTK/Qt/native-control dependency detector;
- duplicate/late reader claim, reader-slot ABA, plaintext EVIDENCE lease,
  partial aggregate publication, domain/process cap plus one, terminal
  clipboard CAS races, and every shutdown cut point.

Every injected pre-publication failure must prove byte-identical committed
content digest, selection, history digests, DisplayList generation, cache
state, and a11y committed generation. Every released secret-bearing buffer must
have an observed all-zero scrub record before slot reuse.

## 21. Evidence and completion gates

Implementation is partitioned by the release task-I/O authority, not by an
implementer's preferred package layout. The only dependency DAG is
`V1-076A -> V1-076B -> {V1-076C, V1-076D} -> V1-076E`; C and D may run in
parallel only after B's clean sealed output. Each producer has exclusive write
authority over the following exact paths (listed directories remain read-only
unless an exact file is named):

- V1-076A owns generated ABI/data/oracle authority:
  `compiler/internal/runtimeabi/surface_text_v1.go`,
  `compiler/internal/surfaceassets/text/dejavu_sans_v1.ttf`,
  `compiler/internal/surfaceassets/text/text-profile.v1.json`,
  `compiler/internal/surfaceassets/text/unicode17_v1.bin`,
  `compiler/internal/surfacetextabi/generate.go`,
  `compiler/internal/surfacetextabi/generate_test.go`,
  `compiler/tests/surface/testdata/text_v1/manifest.v1.json`,
  `compiler/tests/surface/testdata/text_v1/oracle.v1.bin`,
  `docs/contracts/surface/a11-text-ime-environment-profile.v1.json`,
  `docs/contracts/surface/text-editing-physical-abi.v1.json`,
  `docs/contracts/surface/web-semantic-mirror-physical-abi.v1.json`,
  `reports/v1_0/surface/text-inputs.json`,
  `tools/cmd/generate-surface-text-v1/main.go`,
  `tools/cmd/generate-surface-text-v1/main_test.go`, and
  `tools/cmd/validate-surface-text-inputs/main.go`.
- V1-076B is the sole mutable document/history/public-editor owner:
  `compiler/internal/surfacetext/document_v1.go`,
  `compiler/internal/surfacetext/document_v1_test.go`,
  `lib/core/surface/text.tetra`,
  `lib/core/surface/text_document_v1.tetra`,
  `lib/core/surface/text_history_v1.tetra`,
  `lib/core/surface/text_snapshot_v1.tetra`,
  `lib/core/widgets/text_editor.tetra`, `lib/core/widgets/widgets.tetra`,
  `reports/v1_0/surface/text-core.json`, and
  `tools/cmd/validate-surface-text-core/main.go`.
- V1-076C owns immutable Unicode/shaping/layout/raster production only:
  `compiler/tests/surface/text_layout_v1_test.go`,
  `lib/core/surface/text_unicode_v1.tetra`,
  `lib/core/surface/text_shaper_v1.tetra`,
  `lib/core/surface/text_layout_v1.tetra`,
  `lib/core/surface/text_raster_v1.tetra`,
  `reports/v1_0/surface/text-rendering.json`, and
  `tools/cmd/validate-surface-text-rendering/main.go`. It receives copied
  immutable inputs and may not mutate B's rope, history, transaction or
  publication authority or create another cache.
- V1-076D owns copied platform-input and clipboard adapters only:
  `compiler/internal/actorsrt/surface_text_input_bridge_v1.go`,
  `compiler/internal/actorsrt/surface_text_input_bridge_v1_test.go`,
  `compiler/internal/backend/wasm32_web/surface_text_editcontext_v1.go`,
  `compiler/internal/backend/wasm32_web/surface_semantic_mirror_v1.go`,
  `compiler/internal/buildnative/native/surface_text_input_v1_linux_x64.c`,
  `compiler/internal/buildnative/surface_text_v1.go`,
  `lib/core/surface/text_input_v1.tetra`,
  `lib/core/surface/text_clipboard_v1.tetra`,
  `reports/v1_0/surface/text-input.json`, and
  `tools/cmd/validate-surface-text-input/main.go`. These adapters invoke only
  B's authenticated transaction boundary; they own no document or preedit
  authority.
- V1-076E owns accessibility and aggregate closure only:
  `compiler/internal/backend/wasm32_web/surface_text_a11y_v1.go`,
  `compiler/internal/buildnative/native/surface_text_a11y_v1_linux_x64.c`,
  `compiler/tests/surface/text_editor_v1_test.go`,
  `lib/core/surface/text_accessibility_v1.tetra`,
  `reports/v1_0/surface/text-editing.json`,
  `scripts/release/surface/surface-text-v1-e2e.sh`,
  `tools/cmd/validate-surface-text-v1/main.go`, and
  `tools/cmd/validate-surface-text-v1/main_test.go`. It reads the sealed A-D
  outputs and cannot repair or regenerate them.

An implementation may not add a write path, move a listed path between
producers, or share a mutable generated file without a successor roadmap and
task-I/O contract. The preflight compares this partition, TextProfileV1,
source API and source ABI digests against those contracts before dispatch.

The inspected task-I/O digest in section 1 is intentionally not dispatchable
unchanged: its `text-semantic-sources-v1` row still names a 17-page OpenType
lock, `release-assets.githubusercontent.com` for HarfBuzz and
`download.savannah.gnu.org` for FreeType. V1-076A preflight must reject that
row. Its authority owner must regenerate the row before dispatch so it names
the 14-page Learn lock, GitHub tag URL with exactly one codeload redirect for
HarfBuzz, and the exact GitLab commit archive for FreeType from sections 7 and
9; it must remove those two stale destinations. The resulting closed HTTPS
authorities are `www.unicode.org:443`, `archive.ubuntu.com:443`,
`learn.microsoft.com:443`, `github.com:443`, `codeload.github.com:443`,
`gitlab.freedesktop.org:443`, `raw.githubusercontent.com:443`, and
`chromium.googlesource.com:443`, each only for its exact lock-listed resource.
V1-076B/C have no network. V1-076D/E admit only the profile-bound Unix
Sway/wlroots Host and Chrome probes on `127.0.0.1/32` or `::1/128`; they never
acquire semantic source bytes. A stale roadmap TextProfile hash or a broader
destination set fails before any output allocation.

The stable evidence IDs are:

- `TE-V1-001`: canonical preimage byte count and independently recomputed
  SHA-256.
- `TE-V1-002`: exact Unicode 17.0 acquisition manifest and generated-table
  reproducibility.
- `TE-V1-003`: complete `GraphemeBreakTest.txt` and `WordBreakTest.txt`
  conformance.
- `TE-V1-004`: complete `BidiTest.txt` and `BidiCharacterTest.txt`
  conformance plus supported-script bracket fixtures.
- `TE-V1-005`: complete `LineBreakTest.txt` conformance under declared
  tailoring.
- `TE-V1-006`: 14-page OpenType source-lock reproduction, exact HarfBuzz/
  FreeType tag/archive probes, pinned 20-table parser/profile generation,
  cmap admission and every malformed-format/offset/count/flag rejection.
- `TE-V1-007`: Tetra shaper exact supported-profile fixtures against the
  offline HarfBuzz oracle.
- `TE-V1-008`: Tetra outline/metric fixtures against the offline FreeType
  oracle and scalar raster golden.
- `TE-V1-009`: grapheme caret, visual bidi navigation, selection, hit-test,
  and affinity golden.
- `TE-V1-010`: Linux Wayland text-input-v3 real compositor
  composition/commit/cancel trace.
- `TE-V1-011`: Chrome 148 EditContext real browser
  composition/commit/cancel trace.
- `TE-V1-012`: IME fault matrix with exact rollback and scrub evidence.
- `TE-V1-013`: canonical rope deque-versus-reference packing, boundary
  splice/rebalance allocation trace, undo/redo/coalescing/eviction/cap and
  scrub matrix.
- `TE-V1-014`: TD-007 glyph resource, DisplayList, cache privacy, and cap
  integration.
- `TE-V1-015`: Linux AT-SPI/Orca editable-text tree, event order, selection,
  and bounds.
- `TE-V1-016`: exact Chrome AX tree/action preflight plus negative proof that
  no hidden editor substitutes for missing editable-text semantics.
- `TE-V1-017`: clipboard gesture, policy, privacy join, denial, cap, and scrub
  matrix.
- `TE-V1-018`: 8-MiB scratch accounting, adversarial O(atoms) rope timing,
  acquire/release publication stress, stale reader, deterministic retirement,
  and slot exhaustion.
- `TE-V1-019`: every negative campaign in section 20, exact TETRA2701..2705
  source diagnostics, malformed source-result ABI fail-stop, with pre/post
  state digests.
- `TE-V1-020`: production link/load/file-access manifest proving no forbidden
  library, font, or editor.
- `TE-V1-021`: exact source API descriptor/lowering/result-ABI tests, layout
  poll quantum/cursor/no-starvation performance receipt, and focused V1-076
  Tetra/Go commands with raw outputs and exit codes.
- `TE-V1-022`: Surface validator Text and Accessibility integration command.
- `TE-V1-023`: Linux end-to-end input through committed DisplayList and a11y
  event.
- `TE-V1-024`: Web end-to-end EditContext input through Wasm handoff and
  canvas presentation.

The producer assignment is exact: V1-076A owns TE-V1-001..006; V1-076B owns
013 and 018; V1-076C owns 007..009 and 014; V1-076D owns 010..012 and 017;
V1-076E owns 015, 016 and 019..024. Missing, duplicated, cross-owned, or extra
IDs reject the aggregate.

The machine authority for that closed partition is Existing input
`docs/contracts/surface/text-evidence-claims.v1.json`, exact raw SHA-256
`149d28118989c7d435e809df52fab8d8864e2d41f0b1c70d2a96f2ddba4afdb2`.
Its Draft 2020-12 schema is Existing input
`docs/contracts/surface/text-evidence-claims.v1.schema.json`, exact raw SHA-256
`39c32940240f9b3cab653e8be510067b4f436fbac0fce457b3b07e07f0b8a246`.
The proof engine resolves each claim ID to exactly one registry row and hashes
the RFC-8785-compatible compact, sorted-key row bytes. A claim passes only when
the task owner, evidence schema and acceptance summary in that row equal the
contract-bound row digest. A nonempty invented ID, prose substring, whole-file
digest alone or producer self-assertion cannot satisfy a text-evidence claim.

Every row uses `tetra.surface.text-evidence.v1` with exactly: ID, status,
producer source package and binary digest, argv array, raw-input root digest,
all input/profile/ABI digests, output digest, monotonic start/end, exit code,
independent validator identity and verdict, and invalidation keys. Unknown or
duplicate fields reject. The task evidence contract supplies exact producer,
validator, argv, inputs, output and consumer. Producer/schema/ABI/runtime,
Unicode/font/OpenType/protocol/browser/compositor/privacy/command/source or
profile drift invalidates its row and every transitive consumer. A historical
report is never current truth after such drift.

The focused commands are:

    ./tetra test lib/core/widgets/text_editor.tetra lib/core/surface/text_layout_v1.tetra
    go test -buildvcs=false ./compiler/tests/surface -run 'TextEditor|IME|Selection' -count=1

The integration command is:

    go test -buildvcs=false ./tools/validators/surface/... -run 'Text|Accessibility' -count=1

Evidence is promoting only from the exact clean integration source, declared
toolchain/profile, exact Unicode/font/oracle/protocol inputs, exact commands,
and sealed reports/v1_0/surface/text-editing.json envelope. Synthetic
IME and semantic tests are necessary but cannot replace TE-V1-010, TE-V1-011,
TE-V1-015, TE-V1-023, or TE-V1-024. A passing local test without every
applicable gate is LOCAL evidence, not V1-076 completion.

## 22. Rejected alternatives, residual nonclaims, and change control

Rejected paths are a native widget, hidden browser editor, DOM-rendered text,
system font fallback, runtime HarfBuzz/FreeType/ICU/Pango, piece-table
retention, flat gap-buffer authority, unbounded history, second glyph cache,
Host-side Unicode decisions, byte-caret compatibility rounding, incomplete
paragraph-local boundary guessing, and silent platform fallback.

Residual nonclaims are explicit. V1 supports only the scripts, languages,
single font, Linux Wayland text-input-v3 profile, and Chrome EditContext profile
listed here. It does not claim every script, font, IME implementation, CJK,
Indic, Thai/Lao segmentation, color emoji, vertical text, rich text,
hyphenation, spell checking, grammar checking, handwriting semantics,
autofill, password-manager integration, or mobile virtual-keyboard variance.
Unsupported input fails before mutation; it is not visually substituted.

Decision authorship and adjudication:

- author ID: /root/xr_kernel_memory_actor_surface;
- adjudicator ID: /root;
- independent reviewer agent IDs: /root/surface_text_decision_audit,
  /root/surface_text_red_team, /root/text_protocol_adjudication, and
  /root/opentype_source_pin;
- initial reviewed snapshot result: REJECTED; every P0/P1 finding is resolved
  by this successor-integrated revision and requires fresh final review;
- evidence owner: V1-076E, aggregating V1-076A..E;
- canonical authority: TD-007-T in this file;
- lifecycle status: DECIDED.

Internal swarm review records the exact TextProfileV1 digest, findings and
verdict; it is not a human signature or publication approval. A reviewer
cannot waive a digest, limit, platform, ownership, privacy, negative campaign,
or end-to-end gate. Any change to semantic data, font, shaper/raster rule,
ABI, cap, cache relationship, IME protocol, TD-007-WM DOM structure,
generation/mutation/action lifecycle, clipboard/a11y policy, memory ordering,
or failure order requires a successor decision and invalidates every transitive
V1-076 evidence consumer.
