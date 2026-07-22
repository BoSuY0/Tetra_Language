# Tetra Surface Web Semantic Mirror v1

Status: `DECIDED`

Decision ID: `TD-007-WM`

Decision authority: `user-delegated autonomous technical adjudication by
GPT-5.6 Sol Ultra`.

This document is the versioned child authority for the wasm32-web text
semantic projection, EditContext association and Chrome accessibility action
boundary. It is subordinate to TD-007, TD-007-W, TD-007-T and TD-008-SP1.
Tetra remains the sole text and selection authority. The mirror is neither a
hidden editor nor a DOM renderer, and this document is not implementation
evidence.

## 1. Problem and current observed state

TD-007-T currently associates one EditContext with the visual canvas and
forbids every editable DOM descendant. The same contract requires pinned
Chrome evidence for textbox role, complete value, selection, caret, bounds and
editable actions. A canvas-only projection has no deterministic DOM semantic
node to which those properties and actions can be bound.

An inspected Surface worktree contains a generic compiler-created DOM
accessibility mirror. That establishes implementation feasibility, but the
inspected publisher ignores its mirror-apply result and does not bind text
privacy, focus epoch, document generation, mutation observation or exact
rollback. Historical or worktree code is not v1 acceptance evidence.

The missing contract is a bounded semantic projection whose source is one
committed Tetra snapshot, whose EditContext state is restored from Tetra after
every browser request, and whose unexpected DOM mutation closes the bridge.

## 2. Provenance, source digests and review evidence

The decision was produced on branch `main`, source commit
`72d0c0f6646b8c0e08b45cac2852f735ffd28a09`, tree
`300ee930075d23b3bb2ee1b5cfa7aeb5e2dfae9c`. The dirty worktree and six deleted
`dumps/*` files were observed and not modified outside this bounded decision.

Inspected exact sources:

- `docs/architecture/surface_text_editing_v1.md`:
  `ddbbd42ed4fa31f0cfb80d48778a2d4bd89f011aeba9f36a75ba8b2254cd4322`;
- `docs/architecture/surface_web_host_v1.md`:
  `9e1c98e00d51817dcc1d43240cdc9fa3d038f8625da3eb68d058cac13d20bbea`;
- External source root:
  `/home/tetra/.codex/worktrees/Tetra_Language/codex-surface-2`
- External relative path:
  `compiler/internal/backend/wasm32_web/surface_host_v2.go`;
  SHA-256: 46315cc63f0a69ed21c537df010582f17ab14d6d4754a65063a5df1e879d3297
- External relative path:
  `compiler/internal/backend/wasm32_web/surface_host_v2_test.go`;
  SHA-256: 7a4d44e9a0c0565d5f0293c4b83f077d93b760b28308e15e5d69350e6eed9e25

The normative Web protocol remains W3C EditContext revision
`de324390a56499051e76cb17d38b7daa4cc2c5ec`, source SHA-256
`913ec72b6d5b5fb73236e4b27e69c96a11de46927b3aa7a0407672789f717a56`.
The implementation/evidence target remains Chromium commit
`6b3fa66a923a9442c8ab0bc71b4b41ff24528d3b`, Chrome for Testing
148.0.7778.97 revision 1610480, Linux-x64 archive SHA-256
`8a760543807c67d3836d530cc4bc2e39c93e217f1629ec6ea311415fdfa21a75`.

Independent exact-design reviewer agent ID is
`/root/factory_web_kernel_rebuttal`. Prior Surface constraint/red-team review
inputs are `/root/surface_text_decision_audit` and
`/root/surface_text_red_team`; adjudicator is `/root`. Agent IDs are internal
review evidence, not human signatures or release approvals.

## 3. Hard constraints

1. Tetra's committed document, selection, focus and layout generations are the
   sole semantic authority.
2. The Web Host may hold only copied, bounded, generation-bound projection
   bytes. DOM or EditContext state is never imported as authoritative state.
3. Visual text is rendered only through the Tetra DisplayList pipeline.
4. The semantic mirror is compiler-owned, exact-structure and inaccessible to
   application Tetra code. Arbitrary DOM markup or JavaScript remains forbidden.
5. A normal node exposes the exact authorized committed value. A protected
   node exposes only the frozen `protected` representation.
6. At most one EditContext exists per Surface window and it is associated only
   with that window's focused semantic textbox.
7. A complete generation is validated and staged before live mutation. A
   partial tree is never acknowledged.
8. Unexpected DOM mutation, event substitution, action timeout or uncertain
   rollback closes the semantic bridge fail-closed.
9. Every node, UTF-16 unit, copied byte, event, request and staging tree has an
   exact admission limit inside the existing Host aggregate cap.
10. Chrome accessibility evidence binds an AX node to the exact mirror DOM
    backend node. Role/value-only evidence is insufficient.

## 4. Affected modules and contracts

The decision is consumed by the TD-007-W main-realm Host, TD-007-T text
snapshot/action/IME ABIs, the generated wasm32-web EditContext and
accessibility adapters, capability/environment profiles, Chrome end-to-end
scripts, Surface validators and V1-076A/D/E evidence.

The implementation ownership split is exact: V1-076A generates the aggregate
ABI/profile, V1-076D owns projection staging, EditContext association and input
transactions, and V1-076E owns AX action mapping and real-browser evidence.
No task may introduce a second document or DOM authority to simplify that
split.

## 5. Alternatives and weighted decision matrix

Weights are correctness 30, security/privacy 20, single authority 20,
machine-verifiable evidence 15, compatibility 10 and implementation cost 5.

| Alternative | Correct | Secure | Authority | Evidence | Compat | Cost | Total |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Co-located compiler-owned semantic projection | 30 | 20 | 20 | 15 | 8 | 3 | **96** |
| Canvas-only EditContext and AX inference | 18 | 16 | 20 | 4 | 10 | 5 | 73 |
| Hidden/offscreen input or textarea proxy | 16 | 5 | 4 | 8 | 7 | 4 | 44 |
| DOM/Host commits and Tetra reconciles later | 8 | 5 | 0 | 4 | 8 | 5 | 30 |

The first design is selected. Canvas-only inference cannot bind all promised
editable semantics to a concrete AX node. Hidden native controls duplicate
selection and editing authority. Host-first reconciliation admits speculative
browser edits and cannot provide transactional rollback.

## 6. Selected design: exact compiler-owned DOM structure

Each Surface window owns one compiler-created wrapper with marker
`data-tetra-surface-root-v1`. Its only children, in order, are the visual
canvas and one co-located semantic root. The root is a compiler-created `div`
with the sole marker `data-tetra-semantic-mirror-v1`, `role="presentation"`
and an internal non-source generation token. It contains zero to 64 direct
child `div` nodes, strictly sorted by unsigned `semantic_id`.

Each child has:

- `role="textbox"` and `tabindex="-1"`;
- exact `aria-multiline`, `aria-readonly`, `aria-invalid` and `aria-required`
  values derived from `TextA11yNodeV1.state_flags`;
- one `data-tetra-semantic-id` containing the canonical lowercase hexadecimal
  u64 semantic ID;
- exactly one DOM Text child and no element descendant;
- co-located absolute bounds derived only from the node's checked Q16.16
  rectangle;
- exact `dir="ltr"` or `dir="rtl"` from the resolved Tetra base direction;
- transparent glyph, background and caret paint plus `pointer-events:none`.

The root and children cannot use `display:none`, `visibility:hidden`, an
offscreen coordinate, clipping that changes semantic bounds, `contenteditable`
or a shadow root. The canvas remains the visual renderer and is `aria-hidden`
because the compiler-owned semantic tree represents its accessibility content.
No input, textarea, select, native widget, arbitrary HTML, visual DOM text or
application-authored node is admitted.

The compiler sets a complete inline `!important` cascade boundary. Wrapper,
canvas, root and node use `all:initial`, `box-sizing:border-box`, zero
margin/padding/border, `transform:none`, `zoom:1`, `transition:none` and
`animation:none`. The wrapper is `display:block;position:relative` and the
canvas/root are `position:absolute;inset:0`. The root and canvas must have the
same DOMRect. A node is `display:block;position:absolute`, with exact
left/top/width/height, `overflow:visible`, `clip:auto`, `clip-path:none`,
`mask:none`, `filter:none`, `opacity:1`, `visibility:visible`,
`content-visibility:visible`, transparent paint, no text shadow and
`pointer-events:none`. Its `direction` matches `dir` and `unicode-bidi` is
`plaintext`. The clean pinned Chrome profile has no extension or user
stylesheet. Any computed-style drift closes the bridge before acknowledgement.

For an authorized normal node, the Text child is the exact snapshot value.
For PASSWORD or accessibility-policy-protected nodes, it is exactly the nine
lowercase UTF-8 bytes `protected`; selection, caret and line-count values are
the redacted TD-007-T values. No secret byte, document length, position,
selection range, per-character bound or secret-derived digest becomes a DOM
attribute, Text node, AX property, log or evidence value.

## 7. WebSemanticMirrorV1 ABI and exact invariants

`WebSemanticMirrorV1` is a 320-byte, 64-aligned header followed by one complete
`TextA11ySnapshotHeaderV1` aggregate and, when focused, one complete
`TextImeContextV1`:

| Offset | Field |
| ---: | --- |
| 0 | `abi_version:u32 = 1` |
| 4 | `header_bytes:u32 = 320` |
| 8 | `total_bytes:u32` |
| 12 | `flags:u32` |
| 16 | `window_handle:u64` |
| 24 | `mirror_generation:u64` |
| 32 | `focus_epoch:u64` |
| 40 | `ime_context_sequence:u64` |
| 48 | `focused_semantic_id:u64` |
| 56 | `focused_editor_handle:u64` |
| 64 | `focused_document_generation:u64` |
| 72 | `focused_snapshot_generation:u64` |
| 80 | `node_count:u32` |
| 84 | `total_utf16_units:u32` |
| 88 | `a11y_offset:u32` |
| 92 | `a11y_bytes:u32` |
| 96 | `ime_offset:u32` |
| 100 | `ime_bytes:u32` |
| 104 | `reserved_zero[24]` |
| 128 | `privacy_descriptor_digest[32]` |
| 160 | `text_profile_digest[32]` |
| 192 | `layout_digest[32]` |
| 224 | `a11y_digest[32]` |
| 256 | `ime_digest[32]` |
| 288 | `aggregate_digest[32]` |

Flags are `HAS_FOCUS=1`, `FOCUSED_PROTECTED=2` and `HAS_EDITCONTEXT=4`; every
other bit rejects. `mirror_generation` is nonzero, nonwrapping and exactly one
greater than the prior committed generation. Initial generation is one.

The A11y section is 64-aligned, exact and at most 1,048,576 bytes. It contains
zero to 64 nodes and its node count equals the mirror header. The IME section is
64-aligned and at most 3,840 bytes. It contains the exact focused
`TextImeContextV1`, whose editor/document/focus/context/profile/privacy fields
equal the aggregate. Sections do not overlap and no undeclared trailing byte is
accepted. `aggregate_digest` hashes `total_bytes` after zeroing bytes 288..319.

With no focus, all focused fields, IME offsets/bytes/digest and focus flags are
zero and no EditContext is associated. With focus, exactly one snapshot node
matches all focused identities and has FOCUSED set. A protected focus uses the
TD-007-T PASSWORD_REDACTED context: no committed secret or range enters the
platform context; only private preedit bytes produced under `ime.local` may be
present and are scrubbed on every terminal path.

The empty aggregate is legal only with no focus or EditContext. Its A11y
snapshot is the exact 192-byte header with `node_count=0`,
`node_offset=strings_offset=192`, `strings_bytes=0` and the header-only source
set digest. No dummy textbox, sentinel DOM node or ambient focus is created.

## 8. Bounds and resource accounting

The exact logical Host charge for one tree is:

```text
65,536 + 16 * total_utf16_units + 4,096 * node_count
```

`node_count<=64` and `total_utf16_units<=1,048,576`, so one tree is at most
17,104,896 bytes. At most four committed window trees and one process-wide
staging tree exist: 85,524,480 bytes. The semantic-mirror subcap is exactly
96 MiB and remains part of the existing 256 MiB aggregate Host cap. There is
one staging transaction process-wide and no staging queue; concurrent staging
returns `PROCESS_LIMIT(3)` before copying payload bytes.

Every Q16.16 x/y/width/height is checked i32 and divisible by 1,024 before DOM
mutation, matching Blink's 1/64 CSS-pixel grid. The Host divides by 1,024 to a
signed `css64` integer and serializes `css64/64 px` with an integer quotient and
the exact terminating decimal remainder table; floating formatting and
rounding are forbidden. It compares each child DOMRect delta to the root and
requires `delta*64==css64` exactly. Wrapper and canvas/root origins match,
`zoom=1`, transforms are none and the clean profile permits DPR exactly one or
two; DPR scales visual pixels only and never changes CSS/AX coordinates. There
is no epsilon. Chrome AX evidence binds each textbox `backendDOMNodeId` to that
exact element and DOMRect. Browser-shaped caret/character geometry is not
claimed: EditContext control, selection and character bounds are separately
the exact Tetra-supplied geometry.

## 9. EditContext ownership and generation transaction

One EditContext object exists per live Surface window. It is associated only
with the current focused textbox; a nonfocused node never retains an
association. A focus transition first closes input admission and detaches the
old association, then commits the next mirror generation and attaches the same
window-owned EditContext to the new focused node.

State transitions are:

```text
ABSENT -> STAGING(1) -> COMMITTING(1) -> COMMITTED_UNFOCUSED(1)
ABSENT -> STAGING(1) -> COMMITTING(1) -> COMMITTED_FOCUSED(1)
COMMITTED(g) -> STAGING(g+1) -> COMMITTING(g+1) -> COMMITTED(g+1)
COMMITTED_FOCUSED(g) -> DEACTIVATING(g) -> COMMITTED_UNFOCUSED(g)
COMMITTED(g) -> DRAINING -> CLOSED
any_uncertain_corruption -> FAILED -> CLOSED
```

A duplicate generation with the identical aggregate digest is an idempotent
ack and performs no DOM operation. The same generation with another digest is
CORRUPT. A stale or skipped generation returns STALE_GENERATION without live
mutation.

The Host transaction is exact:

1. Copy and validate the entire aggregate, snapshot, context, digests,
   privacy, handles, generations, UTF-8/UTF-16 conversions, geometry and all
   resource charges.
2. Build and structurally/digest-validate the complete detached subtree and
   handlers while the old live tree remains authoritative. Detached writes are
   never MutationObserver evidence.
3. Enter one non-reentrant main-realm commit turn, close browser input
   admission, retain the old node identities, detach the old EditContext and
   require observer `takeRecords()` to be empty.
4. Call live-root `replaceChildren(...newNodes)` exactly once, publish the new
   internal generation pointer before any focus callback, then associate/focus
   the EditContext if required.
5. In the same task call `takeRecords()` synchronously. Require exactly one
   `childList` record targeting the live root, with exact old/new node identity
   and order and null siblings; empty-to-empty requires zero records. Attribute
   and characterData records are always forbidden. Validate live structure,
   association and bounds, then acknowledge Tetra. The later observer
   microtask must receive zero internal records.
6. Reject every event whose immutable token does not equal
   `(window, mirror_generation, focus_epoch, semantic_id,
   document_generation)`.
7. After acknowledgement, detach listeners from old nodes and scrub all old
   context/text copies.

An exception before acknowledgement first drains and validates any forward
record, then under the same internal nonce calls one reverse `replaceChildren`
with the retained identities. It synchronously requires one exact compensating
`childList` record, or zero for empty-to-empty, restores the old generation
pointer and EditContext association, and rehashes the old tree. Any uncertainty
transitions to FAILED, removes listeners, detaches EditContext, scrubs copies
and closes the Surface window. It never imports partially mutated DOM.

## 10. Mutation boundary and browser events

A MutationObserver is installed before first publication on the exact live root
for childList/subtree/attributes/characterData with old values, and on the
wrapper for root replacement. Only the synchronous forward or compensating
record described above is legal under an internal nonce. Any other child,
attribute, Text or root write is terminal corruption. Selection is not a DOM
mutation record and is handled only through the request channel below.

Production event mapping is closed. `textupdate` produces TEXT_UPDATE with
replacement text and post-selection/composition ranges. `textformatupdate`
produces only bounded private composition-format spans. `compositionstart` and
`compositionend` produce their named requests; `characterboundsupdate`
produces a bounds request. A capture-phase `selectionchange` produces
SET_CARET or SET_SELECTION only when both endpoints are the sole Text node of
the focused compiler textbox, the range count is one, the immutable token is
live and neither UTF-16 endpoint splits a surrogate. Host closes admission,
restores the previous canonical Selection/EditContext synchronously under its
nonce, then sends the request; browser Selection is never committed truth.
Invalid, stale or reentrant selection closes the bridge.

Trusted `copy`, `cut` and `paste` events are the only clipboard ingress. Host
calls `preventDefault`; COPY/CUT uses the exact Tetra-published clipboard
projection, gesture and capability. CUT deletes only after the matching Host
write acknowledgement. PASTE copies untrusted ingress bytes into the bounded
request. `beforeinput`, async Clipboard API polling and CDP are forbidden as
production callbacks; CDP is evidence transport only. After every admitted
event Host restores pre-event EditContext state before yielding. Exactly one
request may be live. Reply restores only EditContext/context geometry; the
matching complete mirror travels separately. Admission reopens only after both
the reply restore and required mirror generation/digest are committed and
acknowledged, in either arrival order. Browser events cannot form a speculative
chain.

## 11. Accessibility action lifecycle

Chrome actions use the existing 192-byte `TextA11yActionV1` and 160-byte
`TextA11yReplyV1`; no Web-only reinterpretation exists. Web offsets are UTF-16
code units and surrogate/interior-grapheme boundaries reject before mutation.
Each request additionally binds the live mirror generation and focus epoch in
its authenticated Host envelope and immutable callback token.

The copied action/reply queue retains the TD-007-T limit 64, total in-flight
actions per window retain limit 16, and the deadline remains 100,000,000
monotonic nanoseconds. At most one mutating action or EditContext edit is live
for the focused editor; both share one mutation gate. COPY may run only under
its independent privacy capability and cannot change a generation.

DOM and Chrome never apply a Tetra text mutation directly. An accepted
mutating action commits a new Tetra document and mirror generation before the
Host reports action success. A rejected action restores the current canonical
mirror without generation change. Stale token, focus loss, deadline,
disconnect, overflow, duplicate reply or failure to restore closes the Web
semantic bridge and resolves each admitted request exactly once.

## 12. Failure behavior, privacy and concurrency

Validation failure occurs before live DOM mutation. Capacity failure returns
the matching bounded Surface status. ABI, digest or profile mismatch is
ABI_MISMATCH; stale generation is STALE_GENERATION; identity, mutation or
ownership substitution is CORRUPT and terminal. An unrecognized status is
CORRUPT. There is no hidden control, canvas-only downgrade, DOM renderer or
role/value-only success path.

The browser main realm is the sole DOM/EditContext writer. Wasm memory remains
unshared and is copied before asynchronous use. JavaScript cannot recursively
call Wasm during staging/commit. Aggregate publication supplies program order;
Tetra publishes immutable bytes before the Host copy and reuses them only
after matching acknowledgement. No Worker, Atomics, SharedArrayBuffer, second
event loop owner or DOM lock exists.

The privacy descriptor is authenticated before any DOM value or EditContext
association. Normal text requires `accessibility.local` and IME context
requires `ime.local`. Protected source material follows TD-007-T redaction;
unexpected plaintext, nonzero protected ranges or a source-derived exposed
digest closes the bridge before publication.

## 13. Migration and compatibility

TD-007-WM supersedes only the canvas-only/no-editable-descendant Web projection
in TD-007-T. It does not change Tetra document, Unicode, shaping, raster,
snapshot, action or IME semantics. Existing generic worktree mirror code is
replaced rather than grandfathered because it lacks this transaction and
privacy contract.

The compiler-owned exact marker and structure are the sole DOM exception.
Validators continue to reject application-authored HTML, input, textarea,
contenteditable, visual DOM text, hidden/offscreen controls and arbitrary
JavaScript. Stale Web Host, text profile or semantic-mirror artifacts require a
clean rebuild; no compatibility adapter translates an old projection.

## 14. Negative tests

Required negatives include:

- 65th node, 1,048,577th UTF-16 unit, 96-MiB subcap overflow and second
  process-wide staging transaction;
- section wrap, overlap, misalignment, trailing bytes, nonzero reserved bytes
  and every aggregate/snapshot/context digest substitution;
- stale, skipped, zero, wrapped or same-generation-different-digest publish;
- no focused node, two focused nodes, wrong editor/document/snapshot/focus
  identity and two EditContext associations;
- non-1/64 Q16.16 input, CSS/computed-style drift, transform/zoom/DPR mismatch
  and AX node bound to another DOM node;
- input, textarea, contenteditable, extra descendant, shadow root, arbitrary
  attribute, offscreen/hidden node or visible DOM-rendered text;
- PASSWORD plaintext, length, range, selection, line count, character bound or
  source-derived exposed digest;
- detached-write record expectation, missing/extra/reordered forward or reverse
  MutationObserver record, browser DOM text mutation, external root replacement
  and DOM-to-Tetra reconciliation attempt;
- empty snapshot with focus/EditContext, 65th node, invalid selection endpoint,
  surrogate-interior selection, beforeinput fallback, untrusted clipboard event,
  CUT before Host write ack and missing required mirror after edit reply;
- reentrant focus/input callback at every commit step and exception injected
  before/after replace, pointer publish, association, focus and verification;
- late old-generation event, action/IME concurrency, surrogate split,
  unauthorized action, duplicate reply, 65th queued record, 17th in-flight
  action and deadline at exactly 100,000,000ns;
- role/value-only AX tree, missing selection/caret/bounds/action, simulated
  trace replacing real Chrome, wrong browser binary and stale capability;
- Host death, device/window close and report reuse after any invalidating
  producer, ABI, browser, privacy or validator change.

## 15. Chrome evidence gates

The capability probe runs against the exact pinned browser and records
EditContext descriptors, association identity, event/range behavior and the
absence of UA DOM mutation. It creates the exact compiler mirror and captures
raw DOM, accessibility tree and action protocol traces.

For every textbox the evidence binds semantic ID, mirror/document/snapshot
generation, DOM backend node ID, role, value/redaction, selection, caret,
checked bounds and supported actions. Every mutating action proves one
authenticated callback, one Tetra transaction, one generation-bound mirror
commit and one exactly-once reply. Protected cases prove absence of source
bytes and source-derived exposed values.

Evidence also records the exact Host generator, Wasm/Host bytes, browser
archive and runtime descriptor, capability profile, contract/schema digests,
negative matrix and command output. A synthetic browser, fake DOM or human
observation is useful only as local testing and cannot replace the pinned raw
Chrome evidence.

Any change to TD-007-WM, TD-007-W/T, snapshot/action/IME ABI, Host generator,
DOM structure, privacy policy, W3C/Chromium/Chrome pin, capability profile,
producer, validator, command or schema invalidates V1-076D/E and all transitive
release claims.

## 16. Canonical contract preimage

The canonical preimage is the exact UTF-8 bytes inside the following fenced
block, excluding fences, with LF endings and the final LF included.

```text
schema=tetra.surface.web-semantic-mirror.v1
status=DECIDED
decision=TD-007-WM
authority=user-delegated_autonomous_technical_adjudication_by_GPT-5.6_Sol_Ultra
owner|Tetra_committed_document_selection_focus_layout_generations
projection_owner|browser_main_realm|compiler_owned|application_DOM_access=forbidden
dom_wrapper|one_per_window|data-tetra-surface-root-v1|children=canvas_then_semantic_root
dom_root|one_per_window|div|data-tetra-semantic-mirror-v1|role=presentation|co_located_with_canvas|nodes=0_to_64
dom_node|div|role=textbox|tabindex=-1|one_Text_child|sorted_semantic_id|max64|no_element_descendant|dir=resolved_ltr_or_rtl
dom_forbidden|input|textarea|contenteditable|shadow_root|offscreen|hidden|visual_DOM_text|application_markup
style_common|inline_important|all_initial|box_sizing_border_box|margin_padding_border_zero|transform_none|zoom1|transition_none|animation_none
style_wrapper|display_block|position_relative|children_exactly_canvas_root
style_canvas_root|position_absolute|inset0|same_DOMRect
style_node|display_block|position_absolute|css64_bounds|overflow_visible|clip_auto|clip_path_none|mask_none|filter_none|opacity1|visibility_visible|content_visibility_visible|transparent_paint|text_shadow_none|pointer_events_none|direction_resolved|unicode_bidi_plaintext
visual_owner|Tetra_DisplayList_canvas_only|canvas_aria_hidden=true|semantic_tree_accessibility_only
protected|Text=protected_9_utf8_bytes|ranges_positions_line_count_character_bounds_source_digest_not_exposed
mirror_header|size=320|align=64|abi=0:u32|header=4:u32|total=8:u32|flags=12:u32|window=16:u64|mirror_generation=24:u64|focus_epoch=32:u64|ime_sequence=40:u64|focused_semantic=48:u64|focused_editor=56:u64|document_generation=64:u64|snapshot_generation=72:u64|node_count=80:u32|utf16_units=84:u32|a11y_offset=88:u32|a11y_bytes=92:u32|ime_offset=96:u32|ime_bytes=100:u32|reserved=104:24|privacy_digest=128:32|text_profile_digest=160:32|layout_digest=192:32|a11y_digest=224:32|ime_digest=256:32|aggregate_digest=288:32
mirror_flags|HAS_FOCUS=1|FOCUSED_PROTECTED=2|HAS_EDITCONTEXT=4|others_reject
mirror_sections|a11y=TextA11ySnapshotV1_max1048576|ime=TextImeContextV1_max3840|align64|nonoverlap|no_trailing_bytes
empty_mirror|node_count0|a11y_total192|node_offset192|strings_offset192|strings_bytes0|header_only_source_set_digest|no_focus_or_EditContext
mirror_limits|windows=4|nodes_per_window=64|utf16_units=1048576|tree_charge=65536_plus_16_per_utf16_plus_4096_per_node|tree_max=17104896|four_committed_plus_one_staged=85524480|subcap=100663296
generation|initial1|next=previous_plus1|same_digest_idempotent|same_generation_different_digest=CORRUPT|stale_or_skip=no_mutation
state|ABSENT-STAGING-COMMITTING-COMMITTED_UNFOCUSED_or_FOCUSED|FOCUSED-DEACTIVATING-UNFOCUSED|COMMITTED-DRAINING-CLOSED|uncertain-FAILED-CLOSED
transaction|copy_validate_detached_without_observer_claim|one_nonreentrant_commit|retain_old_identities|takeRecords_empty|replaceChildren_once|publish_pointer_before_callback|associate_focus|same_task_takeRecords_exact_one_childList_or_empty_zero|verify_structure_association_bounds|ack|later_callback_zero|scrub_old
rollback|drain_validate_forward|one_reverse_replace_same_nonce|takeRecords_exact_one_compensating_or_empty_zero|restore_pointer_association|rehash_old|uncertain=FAILED_CLOSED|never_import_DOM
editcontext|one_per_window|focused_textbox_only|single_flight|reply_restores_context_only|required_full_mirror_separate|reopen_after_both_acks_any_order
mutation|observer_live_root_childList_subtree_attributes_characterData_oldValue_and_wrapper_childList|only_exact_forward_or_reverse_root_childList_under_nonce|detached_writes_not_evidence|selection_not_mutation_record|other=FAILED_CLOSED
event_map|textupdate=TEXT_UPDATE|textformatupdate=private_composition_format|compositionstart=COMPOSITION_START|compositionend=COMPOSITION_END|characterboundsupdate=CHARACTER_BOUNDS_UPDATE|selectionchange=SET_CARET_or_SET_SELECTION
selection_channel|capture_phase|one_range|focused_sole_Text_endpoints|live_token|UTF16_no_surrogate_split|restore_before_request|untrusted_not_authority|invalid_stale_reentrant=close
clipboard_channel|trusted_copy_cut_paste|preventDefault|exact_Tetra_projection_gesture_capability|CUT_after_write_ack|paste_copied_untrusted_ingress|beforeinput_async_poll_forbidden|CDP_evidence_only
geometry|Q16.16_checked_i32_divisible1024|css64=value_div1024|serialize_exact_css64_div64_decimal|child_delta_root_times64_exact_css64|zoom1_transform_none|DPR1_or2_visual_only|no_epsilon|AX_backendDOMNodeId_exact_element|browser_caret_character_geometry_nonclaim
actions|TextA11yActionV1_192|TextA11yReplyV1_160|queue64|inflight16|one_mutating_gate_per_focused_editor|deadline_ns=100000000|Tetra_commit_before_success
ordering|immutable_Tetra_publish_before_Host_copy|Host_ack_before_reuse|main_realm_program_order|no_shared_memory_worker_or_recursive_callback
chrome|148.0.7778.97|revision1610480|archive_sha256=8a760543807c67d3836d530cc4bc2e39c93e217f1629ec6ea311415fdfa21a75|real_AX_and_action_traces_required
evidence|role_value_selection_caret_bounds_backend_node_actions_privacy_mutation_transaction_negative_matrix|role_value_only=reject
change_control|successor_decision_new_digest_migration_negative_tests_two_independent_internal_reviews
```
<!-- TETRA-AUTHORITY-DIGEST-V1
entry_id=7f243e0a74d6ca3bb13ab80eb1bea2c4222386e2d4c6bc43e6f6b81c1d80b9a8
payload_sha256=59e910ae30e0e0e577333929e98b39ebda361baf2c6d3e58559ea11a34f31a3c
-->

The canonical preimage is 5,280 bytes. Its SHA-256 is
`59e910ae30e0e0e577333929e98b39ebda361baf2c6d3e58559ea11a34f31a3c`.

## 17. Rejected alternatives, residual risks and change control

Rejected alternatives are canvas-only AX inference, hidden/offscreen native
controls, a DOM text renderer, Host-authoritative edits, speculative edit
chains, unobserved DOM mutation, approximate geometry and role/value-only
promotion. Each violates the promised semantic evidence or the single Tetra
authority.

Residual risk is pinned-browser behavior outside the W3C semantic contract.
The release handles it with a capability-bound fail-closed preflight and real
action traces, not with a fallback. Browser versions, mobile virtual keyboards,
password-manager integration and arbitrary application DOM are nonclaims.

Any normative change requires a versioned successor decision, new canonical
digest, explicit migration/compatibility, the complete negative matrix and two
fresh independent internal reviews. No implementation task may alter the DOM
shape, ownership, privacy, limits, generation or failure policy.
