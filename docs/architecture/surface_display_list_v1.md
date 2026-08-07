# Tetra Surface Display List v1

Status: `DECIDED`

Decision ID: `TD-007-DL`

Decision authority: `user-delegated autonomous technical adjudication by
GPT-5.6 Sol Ultra`.

## 1. Problem, current observed state, provenance and compatibility boundary

The current `i32[]` DisplayList serializes mutable builder state, uses two
mod-65521 words as hashes, admits opcodes that the CPU renderer rejects and
allows aliased or holed resource prefixes. Native and Web Hosts decode that
representation directly. It is not safe to freeze as a v1 trust-boundary ABI.

This decision was checked against the Surface worktree at
`383384adc0589d7535fc1e236620b72fdf87bc1b`. The worktree was dirty; the
digests below bind the exact inspected bytes rather than claiming a clean
commit:

- `docs/spec/core/current_supported_surface.md`:
  `e5f2e06fcdc99e6abb2bf7e11294daa1d95a0d5920ddd78e769b05cfe6471c85`.
External source root:
`/home/tetra/.codex/worktrees/Tetra_Language/codex-surface-2`

- External relative path:
  `lib/core/surface/scene.parts/display_list.tetra`;
  SHA-256: 8e48f78c20f8309c37ef713eacc08dffd1b217d62fabc3010ec803f004e5d3e1
- External relative path: `lib/core/surface_renderer.tetra`;
  SHA-256: 388628c69003718d3a806d4ffc98f7e9b9a727649edbbe1510eeb384f3745269
- External relative path: `lib/core/surface_host_v2.tetra`;
  SHA-256: 5bd49d598d911162de0da6b6894c783df17213625f1589b8509aa6effb966cce
- External relative path:
  `compiler/internal/buildnative/native/surface_host_v2_linux_x64.c`;
  SHA-256: 145c439a20376932f430c9951aac3f62087e8a8403c04bc994952f7f8a80d44d
- External relative path:
  `compiler/internal/backend/wasm32_web/surface_host_v2.go`;
  SHA-256: 46315cc63f0a69ed21c537df010582f17ab14d6d4754a65063a5df1e879d3297
- External relative path:
  `compiler/internal/surfaceassets/path_blob.go`;
  SHA-256: b60f4e006130b8fdeba3bf6cfee67f306959ef791f94d27859b491e5239519f7

`DisplayListLegacyI32V0` remains an internal migration input. A two-pass
canonicalizer is the only adapter to `SurfaceDisplayListBundleV1`. Prepared
Raster/GPU plans consume only the new bundle. Host protocol v2 is
release-forbidden; its successor receives pixels, frame leases and prepared
backend records, never a DisplayList or source bundle.

Hard constraints are one canonical immutable authority, checked bounded
offsets, generation-safe ownership, fail-closed decoding, deterministic bytes
on native and Web targets, and no native pointers or floats in the ABI.
Affected modules and contracts are `lib/core/surface`, the native and wasm32
Surface lowering paths, prepared Raster/GPU plans, TD-007 Host transport and
the Surface privacy descriptor. This record does not own Host scheduling.

Independent reviewers: `/root/display_list_contract_architect`,
`/root/xr_kernel_memory_actor_surface` and `/root/p14_adversarial_red_team`.
These are internal technical reviews, not human signatures.

## 2. Alternatives and weighted adjudication

Weights are correctness 30, security 20, determinism 15, full semantics 15,
migration 10 and performance 10.

| Alternative | Correct | Secure | Deterministic | v1 | Migration | Perf | Total |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Freeze raw legacy `i32[]` | 15 | 7 | 9 | 11 | 9 | 7 | 58 |
| Wrap legacy bytes with side tables | 22 | 13 | 12 | 13 | 8 | 7 | 75 |
| Normalize to a typed immutable bundle | 29 | 19 | 15 | 15 | 5 | 8 | **91** |

The selected design is the typed immutable bundle. Freezing raw bytes is
rejected because
the mutable header, weak hash, open opcode range and direct Host decoding are
unfixable invariants. A wrapper is rejected because it creates two authorities
for commands, resources, privacy and extents.

Rejected alternatives are therefore the raw legacy form and a side-table
wrapper; neither may remain on a v1 production path.

## 3. Selected design and invariants: common encoding rules

- Magic is `0x314c4454`; little-endian bytes spell `TDL1`.
- Every integer is little-endian.
- Geometry uses signed 26.6 fixed point; matrices use signed 16.16.
- Offsets and lengths are checked `u64`; native pointers and floats are absent.
- Reserved and alignment bytes are zero.
- `0xffffffff` is the sole `none` ID.
- Unknown versions, flags, enums, formats and opcodes reject.
- Total bundle bytes are at most 16,777,216.
- Every digest is SHA-256; callers cannot supply a trusted digest.

## 4. Physical layout

### 4.1 `SurfaceDisplayListHeaderV1`

Size 256, alignment 64:

| Offset | Field |
| ---: | --- |
| 0 | `magic:u32 = 0x314c4454` |
| 4 | `abi_version:u32 = 1` |
| 8 | `header_bytes:u32 = 256` |
| 12 | `flags:u32 = 0` |
| 16 | `total_bytes:u64` |
| 24 | `generation:u64`, nonzero/nonwrapping |
| 32 | `command_count:u32` |
| 36 | `span_count:u32` |
| 40 | `clip_count:u32`, including root |
| 44 | `resource_count:u32` |
| 48 | `path_word_count:u32` |
| 52 | `glyph_instance_count:u32` |
| 56 | `image_reference_count:u32` |
| 60 | `privacy_class:u32` |
| 64 | `section_count:u32 = 6` |
| 68 | `logical_width:u32` |
| 72 | `logical_height:u32` |
| 76 | `dpr:u32`, 1 or 2 |
| 80 | `pixel_format:u32 = 1` |
| 84 | `color_space:u32 = 1` |
| 88 | `section_table_offset:u64 = 256` |
| 96 | `section_table_bytes:u64 = 576` |
| 104 | `privacy_descriptor_digest[32]` |
| 136 | `source_contract_digest[32]` |
| 168 | `content_digest[32]` |
| 200 | `section_table_digest[32]` |
| 232 | `reserved_zero[24]` |

Pixel format 1 is premultiplied BGRA8; color space 1 is sRGB.
`content_digest` hashes the entire bundle with bytes 168..199 zero.
`privacy_descriptor_digest` names the exact immutable `PrivacyDescriptorV1`
whose class, subject, purpose set, provenance and sink-policy authority apply
to the complete bundle. It is nonzero and is recomputed from the descriptor;
a class-only substitute is invalid.

### 4.2 Section table

`SurfaceSourceSectionV1` is 96 bytes aligned to 16:

| Offset | Field |
| ---: | --- |
| 0 | `kind:u32` |
| 4 | `flags:u32 = 0` |
| 8 | `offset:u64` |
| 16 | `bytes:u64` |
| 24 | `count:u32` |
| 28 | `record_bytes:u32` |
| 32 | `alignment:u32` |
| 36 | `reserved_zero0:u32` |
| 40 | `digest[32]` |
| 72 | `reserved_zero1[24]` |

The six unique rows are ordered exactly:

1. `COMMAND_OFFSETS`: `u64[command_count+1]`;
2. `COMMAND_BYTES`: variable records;
3. `SPANS`: 64-byte records;
4. `CLIP_SNAPSHOTS`: 128-byte records;
5. `RESOURCES`: 128-byte records;
6. `IMMUTABLE_BLOBS`: byte records.

Sections are tightly packed in that order, correctly aligned and
non-overlapping. Inter-section padding is zero. Command offsets start at zero,
are strictly increasing, 16-byte aligned and end at the command-section size.

### 4.3 Commands

`SurfaceCommandV1` has a 96-byte header aligned to 16:

| Offset | Field |
| ---: | --- |
| 0 | `record_bytes:u32` |
| 4 | `opcode:u32` |
| 8 | `command_id:u32`, equal to index |
| 12 | `flags:u32 = 0` |
| 16 | `node_key_hi:u32` |
| 20 | `node_key_lo:u32` |
| 24 | `privacy_class:u32` |
| 28 | `clip_snapshot_id:u32` |
| 32 | `payload_words:u32` |
| 36 | `span_id:u32` |
| 40 | `ordinal_in_span:u32` |
| 44 | `reserved_zero:u32` |
| 48 | `visual_x:i32` |
| 52 | `visual_y:i32` |
| 56 | `visual_width:i32` |
| 60 | `visual_height:i32` |
| 64 | `semantic_digest[32]` |

Payload begins at byte 96. `record_bytes` is exactly
`align16(96 + payload_words*4)` and tail padding is zero. Visual bounds and the
active clip leaf are recomputed. State/clip commands have four zero visual
fields. `semantic_digest` is domain-separated over normalized opcode, stable
node key, privacy, referenced clip digest, bounds, payload and referenced
resource digests; it excludes generation, indices, record size, itself and
padding.

Closed payload words are:

| Opcode | Name | Exact payload |
| ---: | --- | --- |
| 1 | SAVE | none |
| 2 | RESTORE | none |
| 3 | TRANSFORM | `a,b,c,d,tx,ty` |
| 4 | CLIP_RECT | `x,y,w,h` |
| 5 | CLIP_RRECT | `x,y,w,h,rtl,rtr,rbr,rbl` |
| 6 | CLIP_PATH | `x,y,w,h,path_resource_id,fill_rule` |
| 7 | FILL_RECT | `x,y,w,h,rgba` |
| 8 | FILL_RRECT | `x,y,w,h,rgba,rtl,rtr,rbr,rbl` |
| 9 | FILL_PATH | `x,y,w,h,path_resource_id,fill_rule,rgba` |
| 10 | STROKE_RECT | forbidden after canonicalization |
| 11 | STROKE_RRECT | forbidden after canonicalization |
| 12 | STROKE_PATH | `x,y,w,h,path_resource_id,stroke_width,rgba` |
| 13 | GRADIENT_RRECT | 18 words specified below |
| 14 | BORDER_RRECT | `x,y,w,h,width,rgba,rtl,rtr,rbr,rbl` |
| 15 | SHADOW_RRECT | 15 words specified below |
| 16 | GLYPH_RUN | `x,y,w,h,rgba,N` plus `N*5` words |
| 17 | IMAGE | `x,y,w,h,image_resource_id,sampling` |
| 18 | ICON | forbidden after canonicalization |
| 19 | PUSH_OPACITY | `opacity` |
| 20 | POP_LAYER | none |

Opcode 13 is
`kind=2,x,y,w,h,x0,y0,x1,y1,rgba0,pos0,rgba1,pos1,spread=1,rtl,rtr,rbr,rbl`.
Opcode 15 is
`x,y,w,h,rgba,dx,dy,blur,spread,flags=2,opacity,rtl,rtr,rbr,rbl`.
Each glyph instance is
`glyph_resource_id,advance_x,advance_y,offset_x,offset_y`. RGBA is numeric
`0xRRGGBBAA` with straight alpha.

Canonical lowering maps legacy 10/11 to 14, with zero/preserved radii. A vector
icon maps to 9; a raster icon maps to 17 after deterministic integer tinting.
Legacy opcode 18, glyph cluster and `text_slot` never enter the bundle.
Accessibility uses a separate contract.

### 4.4 Spans, clips and resources

`SurfaceSpanV1` is 64 bytes:

```text
span_id:u32, flags:u32=0, key_hi:u32, key_lo:u32,
first_command:u32, command_count:u32, privacy_class:u32, reserved:u32=0,
semantic_digest:bytes32
```

Span keys are unique; ordered ranges are contiguous, non-overlapping and cover
every command exactly once. The digest hashes ordered command digests.

`SurfaceClipSnapshotV1` is 128 bytes:

| Offset | Field |
| ---: | --- |
| 0 | `clip_id:u32` |
| 4 | `parent_clip_id:u32` |
| 8 | `kind:u32`, root/rect/rrect/path = 0/1/2/3 |
| 12 | `flags:u32 = 0` |
| 16 | `privacy_class:u32` |
| 20 | `path_resource_id:u32` |
| 24 | `fill_rule:u32`, 0/1/2 |
| 28 | `depth:u32` |
| 32 | `a:i32` |
| 36 | `b:i32` |
| 40 | `c:i32` |
| 44 | `d:i32` |
| 48 | `tx:i32` |
| 52 | `ty:i32` |
| 56 | `x:i32` |
| 60 | `y:i32` |
| 64 | `width:i32` |
| 68 | `height:i32` |
| 72 | `radii:i32[4]` |
| 88 | `clip_digest[32]` |
| 120 | `reserved_zero[8]` |

Clip zero is the identity/viewport root with no parent or path. Every later
parent ID is lower than the child ID. The table is derived from the command
scan and must match independent recomputation byte-for-byte.

`SurfaceResourceV1` is 128 bytes:

```text
resource_id:u32, kind:u32, privacy_class:u32, flags:u32=0,
generation:u64, blob_offset:u64, blob_bytes:u64,
width:u32, height:u32, stride:u32, format:u32,
aux0:i32, aux1:i32, aux2:i32, aux3:i32, aux4:i32, reserved:u32=0,
content_digest:bytes32, reserved_zero:bytes16
```

Closed kinds are `GLYPH_A8=1`, `IMAGE_BGRA8_PREMULT=2` and `PATH_TPB1=3`.
Glyph stride equals width; aux fields are glyph ID, size 26.6, bearing x/y 26.6
and zero. Image stride equals width times four and all aux fields are zero.
Path dimensions/stride are zero; aux0/aux1 are command/word counts.

Render-equivalent resources are grouped, taking maximum privacy, and sorted by
`(kind,digest,format,width,height,stride,aux0..aux4)`. ID equals sorted index.
Blobs are packed in ID order with zero 16-byte padding. Alias, overlap, hole,
trailing bytes and zero-length resources reject. Each resource digest hashes
its exact blob.

### 4.5 Canonical physical-contract preimage

The following UTF-8 bytes, with LF line endings and the final LF, are the sole
preimage for `SurfaceDisplayListHeaderV1.source_contract_digest`. Prose cannot
silently change this ABI. A change to any line requires a successor contract,
new golden bytes and transitive Surface evidence regeneration.

```text
tetra.surface.display-list.v1
scope|canonical-planner-only-source-bundle
serialized_target|target-neutral
endian|little
hash|sha256
geometry|signed-26.6-i32
matrix|signed-16.16-i32
offsets|checked-u64
none_id|0xffffffff
reserved_rule|all-reserved-and-alignment-bytes-zero
SurfaceDisplayListHeaderV1|256|64
0|magic|u32|const=0x314c4454
4|abi_version|u32|const=1
8|header_bytes|u32|const=256
12|flags|u32|const=0
16|total_bytes|u64
24|generation|u64|nonzero-nonwrapping
32|command_count|u32
36|span_count|u32
40|clip_count|u32|includes-root
44|resource_count|u32
48|path_word_count|u32
52|glyph_instance_count|u32
56|image_reference_count|u32
60|privacy_class|u32
64|section_count|u32|const=6
68|logical_width|u32
72|logical_height|u32
76|dpr|u32|one-or-two
80|pixel_format|u32|const=1
84|color_space|u32|const=1
88|section_table_offset|u64|const=256
96|section_table_bytes|u64|const=576
104|privacy_descriptor_digest|bytes32
136|source_contract_digest|bytes32
168|content_digest|bytes32
200|section_table_digest|bytes32
232|reserved_zero|bytes24
SurfaceSourceSectionV1|96|16
0|kind|u32
4|flags|u32|const=0
8|offset|u64
16|bytes|u64
24|count|u32
28|record_bytes|u32
32|alignment|u32
36|reserved_zero0|u32
40|digest|bytes32
72|reserved_zero1|bytes24
SurfaceCommandV1|variable|16|header=96
0|record_bytes|u32
4|opcode|u32
8|command_id|u32|equals-index
12|flags|u32|const=0
16|node_key_hi|u32
20|node_key_lo|u32
24|privacy_class|u32
28|clip_snapshot_id|u32
32|payload_words|u32
36|span_id|u32
40|ordinal_in_span|u32
44|reserved_zero|u32
48|visual_x|i32
52|visual_y|i32
56|visual_width|i32
60|visual_height|i32
64|semantic_digest|bytes32
96|payload|le-u32-array
SurfaceSpanV1|64|16
0|span_id|u32
4|flags|u32|const=0
8|key_hi|u32
12|key_lo|u32
16|first_command|u32
20|command_count|u32
24|privacy_class|u32
28|reserved_zero|u32
32|semantic_digest|bytes32
SurfaceClipSnapshotV1|128|16
0|clip_id|u32
4|parent_clip_id|u32
8|kind|u32
12|flags|u32|const=0
16|privacy_class|u32
20|path_resource_id|u32
24|fill_rule|u32
28|depth|u32
32|a|i32
36|b|i32
40|c|i32
44|d|i32
48|tx|i32
52|ty|i32
56|x|i32
60|y|i32
64|width|i32
68|height|i32
72|radii|i32[4]
88|clip_digest|bytes32
120|reserved_zero|bytes8
SurfaceResourceV1|128|16
0|resource_id|u32
4|kind|u32
8|privacy_class|u32
12|flags|u32|const=0
16|generation|u64
24|blob_offset|u64
32|blob_bytes|u64
40|width|u32
44|height|u32
48|stride|u32
52|format|u32
56|aux0|i32
60|aux1|i32
64|aux2|i32
68|aux3|i32
72|aux4|i32
76|reserved_zero0|u32
80|content_digest|bytes32
112|reserved_zero1|bytes16
SectionKindV1|COMMAND_OFFSETS=1|COMMAND_BYTES=2|SPANS=3|CLIP_SNAPSHOTS=4|RESOURCES=5|IMMUTABLE_BLOBS=6
PrivacyClassV1|PUBLIC=0|INTERNAL=1|SENSITIVE=2|SECRET=3|CREDENTIAL=4
PixelFormatV1|BGRA8_PREMULTIPLIED=1
ColorSpaceV1|SRGB=1
ClipKindV1|ROOT=0|RECT=1|RRECT=2|PATH=3
ResourceKindV1|GLYPH_A8=1|IMAGE_BGRA8_PREMULT=2|PATH_TPB1=3
OpcodeV1|SAVE=1|RESTORE=2|TRANSFORM=3|CLIP_RECT=4|CLIP_RRECT=5|CLIP_PATH=6|FILL_RECT=7|FILL_RRECT=8|FILL_PATH=9|STROKE_PATH=12|GRADIENT_RRECT=13|BORDER_RRECT=14|SHADOW_RRECT=15|GLYPH_RUN=16|IMAGE=17|PUSH_OPACITY=19|POP_LAYER=20
BundleLimitV1|total_bytes=16777216|commands=65536|spans=16384|clips=65536|resources=16384|state_depth=1024|path_words=1048576|glyph_instances=262144|image_references=4096
section_rule|exactly-six-rows-in-kind-order;canonical-tight-pack;declared-alignment;no-overlap-or-hole;zero-padding;terminal-end-equals-total_bytes
section_digest_rule|sha256-of-exact-section-bytes;section-table-digest-sha256-of-exact-576-table-bytes
content_digest_rule|sha256-of-exact-total-bytes-with-header-168-through-199-zero
command_offset_rule|count-plus-one-u64;first-zero;strictly-increasing;16-aligned;terminal-equals-command-bytes
command_record_rule|record_bytes=align16(96+4*payload_words);tail-zero;id-equals-index;closed-opcode-and-exact-payload;derived-bounds-and-clip
command_semantic_digest_rule|sha256-domain-tetra.surface.command.v1-NUL-over-opcode-node-key-privacy-clip-digest-bounds-payload-and-ordered-resource-digests
span_rule|unique-key;ordered-contiguous-nonoverlap;covers-all-commands-once
span_digest_rule|sha256-domain-tetra.surface.span.v1-NUL-over-key-privacy-and-ordered-command-semantic-digests
clip_rule|row-zero-root;later-parent-lower-than-child;depth-at-most-1024;table-byte-equals-independent-command-scan
clip_digest_rule|sha256-domain-tetra.surface.clip.v1-NUL-over-parent-digest-kind-privacy-transform-geometry-path-digest-and-fill-rule
resource_rule|id-equals-canonical-sort-index;generation-nonzero;exact-kind-layout;blob-nonempty-packed-in-id-order;no-alias-hole-overlap-or-tail
resource_digest_rule|sha256-of-exact-resource-blob-bytes
privacy_rule|max-of-source-ancestors-and-references;nonzero-PrivacyDescriptorV1-digest-binds-class-subject-purposes-provenance-and-sink-policy;missing-or-invalid=CREDENTIAL;no-downward-cache-share
legacy_rule|DisplayListLegacyI32V0-is-internal-input-only;single-two-pass-adapter;opcodes-10-11-18-absent-after-lowering
tpb1_rule|origin-zero;positive-checked-extent;first-MOVE;opcodes-1-2-3-4-6-only;exact-args-and-terminal-word;arcs-lowered-before-hash
host_rule|host-never-receives-or-decodes-this-bundle
failure_rule|abi=E_SURFACE_SOURCE_ABI_MISMATCH;malformed=E_SURFACE_SOURCE_INVALID;limit=E_SURFACE_SOURCE_LIMIT;digest=E_SURFACE_SOURCE_DIGEST;privacy=E_SURFACE_SOURCE_PRIVACY;all-before-host-acquire-or-active-generation-mutation
```
<!-- TETRA-AUTHORITY-DIGEST-V1
entry_id=d3e8c0a1b87d70a15a7971a758c2d6c6305b9ee5f9ebb1c7236b1c7fc084b4fd
payload_sha256=5a8e87a89361fb5f80901c7608c90eeb29a6a63fb651b962ed37ff2d5fc1066c
-->

The SHA-256 of that exact 5,367-byte preimage is
`5a8e87a89361fb5f80901c7608c90eeb29a6a63fb651b962ed37ff2d5fc1066c`.
Every producer, validator, prepared plan and object note must carry this exact
value; zero, prose-file, stale or mixed digests reject before nested parsing.

## 5. Numeric and resource limits

- 26.6 arithmetic uses checked signed `i32`; one pixel is 64.
- 16.16 identity is 65,536; coefficients are -1,048,576..1,048,576.
- Matrix products use widened `i64`, truncate toward zero after division by
  65,536 and require nonzero determinant.
- Stroke width is 1..65,536; blur is 0..4,096; opacity is 0..255.
- Image dimensions are 1..32,768.
- Commands/clips 65,536; spans/resources 16,384; state depth 1,024.
- Aggregate path words 1,048,576; one TPB1 path has at most 65,535 commands.
- Glyph instances 262,144; image references 4,096.

TPB1 v1 has view origin `(0,0)`, positive checked extent, exact terminal word,
first opcode MOVE and only opcodes 1, 2, 3, 4 and 6. SVG arcs are converted to
cubic records before hashing. GPU admissibility is a later plan gate with its
stricter fixed limits; it cannot silently fallback while retaining a GPU claim.

## 6. Privacy, ownership, concurrency and failure

Privacy uses the repository-wide lattice from `security_privacy_v1.md`:
`PUBLIC=0`, `INTERNAL=1`, `SENSITIVE=2`, `SECRET=3` and `CREDENTIAL=4`.
Missing or out-of-range classification becomes `CREDENTIAL`; Surface never
invents a weaker default. Resource privacy is fixed at creation. Command,
clip, span, bundle, plan, batch, frame lease and cache privacy are the maximum
of every input and ancestor.
The canonicalizer derives one aggregate `PrivacyDescriptorV1`, takes the
intersection of allowed purposes and binds its digest in the bundle. Every
plan, resource, cache key, GPU plan and frame lease carries that digest; a
class-only cache namespace is forbidden. Cache keys never share downward.
The `local.display` sink is authorized before any pixels or GPU source
resources cross to Host. Host receives only
pixels/leases/prepared backend data. Non-public source text, paths, tokens and
content digests are absent from release reports.

The canonicalizer validates the complete legacy source and reserves all output
bytes before emitting a new generation. Any error preserves the prior active
generation and cache visibility. Exact failures are:

- contract/version mismatch: `E_SURFACE_SOURCE_ABI_MISMATCH`;
- malformed layout/value/state stack: `E_SURFACE_SOURCE_INVALID`;
- cap exceeded: `E_SURFACE_SOURCE_LIMIT`;
- digest mismatch: `E_SURFACE_SOURCE_DIGEST`;
- privacy downgrade: `E_SURFACE_SOURCE_PRIVACY`.

No failure may acquire Host resources, publish partial pixels or mutate the
visible cache generation.

## 7. Negative tests and evidence gates

Mutation tests cover every field, digest, reserved/padding byte, section
order/range/alignment, checked arithmetic edge, command length, opcode, flag,
privacy, save/restore/layer depth, span coverage, clip parent/depth, resource
alias/hole/stride/digest, TPB1 grammar and every limit plus one.

Mandatory adversarial cases include a legacy mod-65521 collision, direct
10/11/18 after canonicalization, singular/overflowing transforms, privacy
downgrade through every layer, non-public data in a report, and any Host packet
containing `TDL1` or a legacy DisplayList section. Independent Tetra and Go
validators must re-encode identical input to byte-identical bundles. CPU
differential rendering covers every migrated opcode; Vulkan/WebGPU comparison
is exact where the backend admits the input.

V1-040 creates the generated JSON contract/schema, golden bytes, mutation and
fuzz corpora and both validators. V1-041 creates the successor Host boundary;
V1-043 consumes only normalized bundles; V1-050 removes Web/native direct
decoding. Any producer, schema, opcode, limit, renderer, privacy or digest
change invalidates all dependent Surface rows and the final W12 aggregate.

## 8. Change control and residual nonclaims

There is no byte compatibility with legacy `i32[]`, no dual-authority wrapper
and no Host decoder fallback. A successor changes the version and digest,
supplies migration and negative fixtures and receives two independent internal
reviews. Formal rendering equivalence outside the closed v1 opcode set and GPU
admission beyond the frozen limits are nonclaims, not questions for the user.
