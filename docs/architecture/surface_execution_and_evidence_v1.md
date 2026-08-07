# Tetra Surface Execution and Evidence v1

Status: `DECIDED`

Decision ID: `TD-007`

Decision authority: `user-delegated autonomous technical adjudication by
GPT-5.6 Sol Ultra`.

This contract freezes Surface execution ownership, scratch bounds, Host/GPU
failure behavior and A11 evidence environment/tolerances. It does not treat the
dirty Surface worktree or current synthetic performance smoke as promotion.

## 1. Provenance

Main decision source is branch `main` at
`72d0c0f6646b8c0e08b45cac2852f735ffd28a09`. Surface input worktree is
`383384adc0589d7535fc1e236620b72fdf87bc1b`; its dirty bytes are external input
and must be captured content-addressably before integration.

- Surface renderer input:
  `388628c69003718d3a806d4ffc98f7e9b9a727649edbbe1510eeb384f3745269`.
- Web Host input:
  `46315cc63f0a69ed21c537df010582f17ab14d6d4754a65063a5df1e879d3297`.
- Surface2 performance runner input:
  `bb2d32cc465ef25818dd2da12726f597238e56f97f2ca12cd3313d47f87afbd1`.
- Current synthetic Surface producer:
  `797d6827024e904668b9136d08a1991ba422a0e085ed0eca0c78b5bcf085ea77`.
- Current Surface performance validator:
  `f626885b762df8d3160807a227cd5e3640af569995f24b91fec871d899900a8c`.
- Memory domain-binding preimage:
  `b0a530765d19bc75f220b658c5952c81be54554d9bbda58f7e93595af0bc52f9`.
- memrt typed-owner-directory layout:
  `b284953b62534e7bb3c0562e84420b63ec8d6892bbba949eb3d80756a6cdfcb4`.
- Memory domain-owner layout:
  `61b543a8915c53d8942166c17ed38aa0bd01aad76005ea0b1ccf6694261e3b49`.

Independent reviewers: `/root/p07_surface_host_gpu`,
`/root/p10_performance_ram`, `/root/p11_ci_evidence` and
`/root/surface_integration_audit`.

## 2. Current observed state

Main lacks Surface2 renderer/presenter/frame/Host ABI v2, Vulkan v2, WebGPU Host
and real performance producer. Surface2 W05 remains sequential and shares
mutable pixels, scratch, clip state, cache and counters. Preflight mutates
clips; affine pop blends a complete surface. Existing concurrent coverage is
insufficient for effects and span sentinels.

Web Host does not enforce Linux-equivalent window/event/resource count or free
frame storage bounds and does not close the final GPU device deterministically.
Current performance smoke writes hardcoded passing measurements and validators
trust producer pass fields. These artifacts are `structural-smoke-only`.

## 3. Hard constraints

1. Execution Kernel is the only owner of Surface execution workers.
2. A complete immutable plan exists before Host acquire or worker wakeup.
3. One plan generation has one in-flight fused tile-closure batch. Each batch
   has exactly one acquire-join and executes every semantic predecessor needed
   for its tile and halo without a global pass barrier.
4. A lane receives no destination pointer. It writes only a guarded private
   output-scratch span; the coordinator alone copies a validated exact length
   into declared non-overlapping destination spans.
5. All scratch, cache, event, resource, frame and GPU queues are bounded before
   allocation or external mutation.
6. Tetra is the canonical rasterizer; Host C is not a second renderer.
7. CPU, Vulkan and WebGPU canonical output is byte-exact.
8. Performance evidence uses real headed processes and raw samples; producer
   verdicts are not authoritative.
9. Missing or invalid measured attempt fails the run and is never replaced.
10. Surface Memory ownership is eager and process-lifetime: all 14 fixed owner
    rows and their distinct `SURFACE_RENDER` and `SURFACE_TEXT` pairs are
    ACTIVE before a Host, window or Surface `ExecDomain` can be published.
11. Kernel execution is lazy: one row acquires at most one Surface
    `ExecDomain` on first render use, retains it until ordered shutdown and
    never copies either Memory pair into the Kernel mapping.
12. A caller's Memory binding cannot select or fund Surface work. Generated
    lanes receive no Memory binding, execute no memrt call and allocate no
    byte; the coordinator alone resolves the authoritative owner-row pair.

## 4. Alternatives and adjudication

Execution alternatives score: staged singleton Kernel 485/500 selected;
permanent Surface/Actor pools 320, immediate shared migration 314 and
Actor-only executor 258 rejected.

Scratch alternatives use correctness 30, full-v1 semantics 25, boundedness 20,
performance 15 and migration 10. The selected 8 MiB limit applies to transient
lane scratch, not to the immutable serialized plans:

| Design | Score | Disposition |
| --- | ---: | --- |
| Use full-frame mutable intermediates | 77 | rejected |
| Reduce effects, viewport or DPR | 74 | rejected |
| 8 MiB aggregate with tiled exact halos | **93** | selected |

A11 environment alternatives score: current i9/RTX rolling host 63, cloud
software GPU 46 and dedicated pinned Intel N100 96 selected.

## 5. PreparedRasterPlan

The compiler validates the complete `SurfaceDisplayListBundleV1` and emits one
immutable plan
containing:

- ABI version, bytes, generation, source-contract digest and source-content
  digest;
- logical 64x64 tiles and device-pixel bounds;
- pass DAG and deterministic topological order;
- exact output write spans and input/halo ranges;
- immutable clip snapshots;
- a semantic pass DAG and fused per-tile predecessor closures;
- scratch offsets, sizes and non-overlapping lifetimes;
- cache-read snapshot and coordinator-only ordered commits;
- stable failure and diagnostic IDs.

The plan partitions work into a deterministic ordered list of
`SurfaceBatchV1` records. Exactly one batch is submitted at a time. Each batch
has one to four lanes, one `terminal_pass_id` and exactly one acquire-join. A
lane executes the complete semantic predecessor closure for its tile plus
checked halo in private scratch. Pass records are proof nodes, not runtime
barriers; cross-lane transient dependencies and full-frame intermediate planes
are forbidden. The coordinator copies only final exact output spans into an
unpublished Host back-buffer lease. The old front buffer and cache generation
remain authoritative until every batch has joined and the coordinator has
validated all copy and cache-commit records. A failure in any batch cancels the
lease, scrubs the written back-buffer spans,
discards every pending cache commit and forces the next generation to perform
a full rebuild. It never publishes a partial generation.

Planning first validates and counts without allocating plan nodes. A DisplayList
is at most 16,777,216 bytes, 65,536 opcodes, 16,384 resource references,
1,048,576 path words, 262,144 glyph instances and 4,096 image references. A
Raster plan is at most 256 passes, 8,192 batches, 65,536 nodes, 131,072 edges,
131,072 spans, 131,072 commits, 32,768 cache references, 65,536 clip snapshots,
16,384 resource references and exactly 67,108,864 bytes at the cap. Fixed
maximum-count records occupy 43,008,896 bytes and the immutable payload gets
the remaining 24,099,968 bytes. Its separate GPU plan is at most 8,388,608
bytes: fixed maximum-count records occupy 272,896 bytes and the immutable
payload gets 8,115,712 bytes. The plans do not share a byte cap. Canonical tight
packing must satisfy each cap after every count, multiplication and alignment
check. Logical width and height are
1..4,096, DPR is exactly one or two, each device dimension is at most 4,096 and
total device pixels are at most 16,777,216 after checked multiplication.
Exceeding any count or byte cap fails before plan, scratch or Host allocation.
Checked arithmetic then constructs the plan. A malformed opcode, extent,
transform, halo, layer or resource fails before Host acquire. Plan bytes are
hashed and immutable until the final batch acquire-join completes. A GPU plan
is independently hashed and remains immutable through final readback and Host
completion.

### 5.1 Frozen Surface descriptor ABI

Kernel entries `0x0001`, `0x0002` and `0x0003` execute raster, effect and
composite batches respectively. The `ExecJobHeaderV1` payload is exactly one
`SurfaceBatchJobV1`; `result_ptr` names its `SurfaceCompletionV1` array, while
`join` writes a separate Kernel `ExecResultV1`. All integers are little-endian.
Serialized plans contain offsets only; process-local pointer fields exist only
in the job and lane views, are Linux-x64 canonical user-space addresses and use
checked range arithmetic before access. Reserved bytes are zero. An unknown
registry entry or descriptor digest returns `ABI_MISMATCH` before nested-pointer
access. After bounded mapping, an unknown nested flag, enum or section kind is
`INVALID_ARGUMENT` before publication or external mutation.

The browser target consumes the separate
`docs/architecture/surface_web_host_v1.md` ILP32 envelope. It shares these
target-neutral serialized plan bytes and digests but never reinterprets the
Linux pointer-bearing job/lane or native frame-lease records.

The frozen top-level layouts are:

| Record | Bytes | Alignment |
| --- | ---: | ---: |
| `PreparedRasterPlanHeaderV1` | 256 | 64 |
| `PreparedGPUPlanHeaderV1` | 256 | 64 |
| `SurfacePlanSectionV1` | 64 | 16 |
| `SurfacePassV1` | 64 | 16 |
| `SurfaceBatchV1` | 128 | 64 |
| `SurfaceNodeV1` | 96 | 16 |
| `SurfaceEdgeV1` | 32 | 8 |
| `SurfaceSpanV1` | 64 | 16 |
| `SurfaceCommitV1` | 64 | 16 |
| `SurfaceCacheRefV1` | 128 | 16 |
| `SurfaceCacheSnapshotHeaderV1` | 128 | 64 |
| `SurfaceCacheSnapshotEntryV1` | 160 | 16 |
| `SurfacePlanClipSnapshotV1` | 128 | 16 |
| `SurfacePlanResourceRefV1` | 128 | 16 |
| `SurfaceRasterImmutableHeaderV1` | 128 | 16 |
| `SurfaceGPUResourceV1` | 96 | 16 |
| `SurfaceGPUBindingV1` | 32 | 8 |
| `SurfaceGPUOpV1` | 96 | 16 |
| `SurfaceBatchJobV1` | 256 | 64 |
| `SurfaceLaneViewV1` | 128 | 64 |
| `SurfaceCompletionV1` | 128 | 64 |
| `SurfaceCoordinatorContinuationV1` | 128 | 64 |
| `SurfaceExecDomainMapV1` | 128 | 64 |
| `SurfaceFrameLeaseV1` | 128 | 64 |

`PreparedRasterPlanHeaderV1.plan_digest` is SHA-256 of the complete plan after
validating every section, with its own 32-byte field zeroed. Gaps, padding and
reserved fields are part of the hashed bytes and must be zero. Sections are
strictly increasing, non-overlapping, contained in `total_bytes`, aligned to
their declared record alignment and present exactly once when their count is
nonzero. The header and every section remain immutable from validation through
the final batch join. `PreparedGPUPlanHeaderV1.gpu_plan_digest` uses the same
self-zero rule over its separate byte string and remains immutable through the
final readback. Raster plans have exactly ten section-table entries in kinds
1..10 order; GPU plans have exactly four in kinds 11..14 order.

The complete canonical descriptor preimage is UTF-8 with LF endings, including
the final LF:

```text
tetra.surface.descriptor.v1
scope|execution-kernel-surface-and-prepared-plans
target|linux-x64-sysv
serialized_plan_target|target-neutral
endian|little
pointer_bits|64
serialized_offset_bits|64
hash|sha256
text_encoding|utf-8-lf-final-lf
memory_domain_binding_sha256|b0a530765d19bc75f220b658c5952c81be54554d9bbda58f7e93595af0bc52f9
memory_typed_owner_directory_layout_sha256|b284953b62534e7bb3c0562e84420b63ec8d6892bbba949eb3d80756a6cdfcb4
memory_domain_owner_layout_sha256|61b543a8915c53d8942166c17ed38aa0bd01aad76005ea0b1ccf6694261e3b49
index_rule|zero_based;0xffffffff=none;ids_equal_section_index
arithmetic_rule|checked_u64_before_add_mul_align_or_pointer_access
reserved_rule|all_reserved_and_padding_bytes_zero_on_input_and_output
PreparedRasterPlanHeaderV1|256|64
0|abi_version|u32|const=1
4|header_bytes|u32|const=256
8|total_bytes|u64
16|generation|u64
24|topology_generation|u64
32|p_live|u32
36|lane_count|u32
40|logical_width|u32
44|logical_height|u32
48|device_width|u32
52|device_height|u32
56|dpr|u32
60|pixel_format|u32
64|color_space|u32
68|alpha_mode|u32
72|section_count|u32|const=10
76|flags|u32|const=0
80|source_contract_digest|bytes32
112|source_content_digest|bytes32
144|descriptor_contract_digest|bytes32
176|plan_digest|bytes32
208|privacy_descriptor_digest|bytes32
240|pass_count|u32
244|batch_count|u32
248|node_count|u32
252|reserved_zero|u32
PreparedGPUPlanHeaderV1|256|64
0|abi_version|u32|const=1
4|header_bytes|u32|const=256
8|total_bytes|u64
16|generation|u64
24|backend_mask|u32
28|section_count|u32|const=4
32|device_width|u32
36|device_height|u32
40|pixel_format|u32
44|color_space|u32
48|alpha_mode|u32
52|flags|u32|const=0
56|submission_count|u32
60|reserved_zero|u32
64|source_plan_digest|bytes32
96|source_content_digest|bytes32
128|gpu_plan_digest|bytes32
160|descriptor_contract_digest|bytes32
192|privacy_descriptor_digest|bytes32
224|canonical_microop_registry_digest|bytes32
SurfacePlanSectionV1|64|16
0|kind|u32
4|record_bytes|u32
8|record_count|u64
16|offset|u64
24|bytes|u64
32|alignment|u32
36|flags|u32|const=0
40|reserved_zero|bytes24
SurfacePassV1|64|16
0|pass_id|u32
4|kind|u32
8|entry_id|u32
12|flags|u32
16|first_node|u32
20|node_count|u32
24|first_dependency_edge|u32
28|dependency_edge_count|u32
32|semantic_predecessor_digest|bytes32
SurfaceBatchV1|128|64
0|batch_id|u32
4|terminal_pass_id|u32
8|lane_count|u32
12|flags|u32
16|first_node|u32
20|node_count|u32
24|first_commit|u32
28|commit_count|u32
32|output_bytes|u64
40|scratch_bytes|u64
48|closure_digest|bytes32
80|privacy_descriptor_digest|bytes32
112|reserved_zero|bytes16
SurfaceNodeV1|96|16
0|node_id|u32
4|pass_id|u32
8|batch_id|u32
12|lane_id|u32
16|kind|u32
20|flags|u32
24|tile_x|u32
28|tile_y|u32
32|tile_width|u32
36|tile_height|u32
40|input_span|u32
44|output_span|u32
48|scratch_span|u32
52|first_edge|u32
56|clip_snapshot_id|u32
60|first_resource_ref|u32
64|resource_ref_count|u32
68|privacy_class|u32
72|source_record_offset|u64
80|source_record_bytes|u64
88|diagnostic_id|u32
92|source_opcode|u32
SurfaceEdgeV1|32|8
0|edge_id|u32
4|from_pass|u32
8|to_pass|u32
12|kind|u32
16|producer_span|u32
20|consumer_span|u32
24|flags|u32|const=0
28|reserved_zero|u32
SurfaceSpanV1|64|16
0|span_id|u32
4|space|u32
8|access_flags|u32
12|owner_lane|u32
16|offset|u64
24|bytes|u64
32|alignment|u32
36|row_bytes|u32
40|row_stride|u32
44|row_count|u32
48|generation|u64
56|flags|u32
60|reserved_zero|u32
SurfaceCommitV1|64|16
0|commit_id|u32
4|kind|u32
8|flags|u32
12|lane_id|u32
16|source_span|u32
20|destination_span|u32
24|cache_ref|u32
28|counter_id|u32
32|source_relative_offset|u64
40|destination_relative_offset|u64
48|byte_count|u64
56|value|i64
SurfaceCacheRefV1|128|16
0|cache_ref_id|u32
4|class|u32
8|action_flags|u32
12|slot_plus_one|u32
16|snapshot_generation|u64
24|entry_bytes|u64
32|key_digest|bytes32
64|content_digest|bytes32
96|privacy_descriptor_digest|bytes32
SurfaceCacheSnapshotHeaderV1|128|64
0|abi_version|u32|const=1
4|header_bytes|u32|const=128
8|total_bytes|u64
16|generation|u64
24|entry_count|u32
28|flags|u32|const=0
32|entries_offset|u64|const=128
40|payload_offset|u64
48|payload_bytes|u64
56|reserved_zero|u64
64|snapshot_digest|bytes32
96|descriptor_contract_digest|bytes32
SurfaceCacheSnapshotEntryV1|160|16
0|slot_plus_one|u32
4|class|u32
8|flags|u32|const=0
12|reserved_zero0|u32
16|slot_generation|u64
24|last_used_generation|u64
32|entry_bytes|u64
40|accounted_bytes|u64
48|payload_offset|u64
56|reserved_zero1|u64
64|key_digest|bytes32
96|content_digest|bytes32
128|privacy_descriptor_digest|bytes32
SurfacePlanClipSnapshotV1|128|16
0|clip_snapshot_id|u32
4|parent_clip_snapshot_id|u32
8|kind|u32
12|privacy_class|u32
16|transform_q16_16|i32[6]
40|bounds_device_i32|i32[4]
56|payload_offset|u64
64|payload_bytes|u64
72|reserved_zero0|u64
80|clip_digest|bytes32
112|source_record_offset|u64
120|source_record_bytes|u64
SurfacePlanResourceRefV1|128|16
0|resource_ref_id|u32
4|source_resource_id|u32
8|kind|u32
12|privacy_class|u32
16|flags|u32
20|reserved_zero0|u32
24|blob_offset|u64
32|blob_bytes|u64
40|content_digest|bytes32
72|privacy_descriptor_digest|bytes32
104|source_record_offset|u64
112|source_record_bytes|u64
120|reserved_zero1|u64
SurfaceRasterImmutableHeaderV1|128|16
0|abi_version|u32|const=1
4|struct_bytes|u32|const=128
8|flags|u32|const=0
12|aggregate_privacy_class|u32
16|source_command_count|u32
20|source_span_count|u32
24|clip_snapshot_count|u32
28|resource_ref_count|u32
32|privacy_descriptor_digest|bytes32
64|display_list_contract_digest|bytes32
96|canonical_microop_registry_digest|bytes32
SurfaceGPUResourceV1|96|16
0|resource_id|u32
4|kind|u32
8|backend_mask|u32
12|usage_flags|u32
16|format|u32
20|width|u32
24|height|u32
28|depth_or_layers|u32
32|mip_levels|u32
36|sample_count|u32
40|byte_length|u64
48|source_blob_offset|u32
52|source_blob_bytes|u32
56|content_digest|bytes32
88|flags|u32
92|reserved_zero|u32
SurfaceGPUBindingV1|32|8
0|binding_id|u32
4|op_id|u32
8|slot|u32
12|resource_id|u32
16|offset|u64
24|bytes|u64
SurfaceGPUOpV1|96|16
0|op_id|u32
4|kind|u32
8|backend_mask|u32
12|flags|u32
16|embedded_shader_id|u32
20|first_binding|u32
24|binding_count|u32
28|diagnostic_id|u32
32|x|u32
36|y|u32
40|z|u32
44|submission_index|u32
48|source_resource|u32
52|destination_resource|u32
56|source_offset|u64
64|destination_offset|u64
72|byte_count|u64
80|push_blob_offset|u32
84|push_blob_bytes|u32
88|reserved_zero_1|bytes8
SurfaceBatchJobV1|256|64
0|abi_version|u32|const=1
4|struct_bytes|u32|const=256
8|generation|u64
16|descriptor_contract_digest|bytes32
48|plan_digest|bytes32
80|topology_generation|u64
88|domain_handle|u64
96|batch_id|u32
100|terminal_pass_id|u32
104|entry_id|u32
108|lane_count|u32
112|plan_ptr|u64
120|plan_bytes|u64
128|lane_views_ptr|u64
136|lane_views_bytes|u64
144|completions_ptr|u64
152|completions_bytes|u64
160|cancel_state_ptr|u64
168|cancel_generation|u64
176|cache_snapshot_generation|u64
184|flags|u32
188|reserved_zero|u32
192|immutable_input_digest|bytes32
224|nested_inputs_digest|bytes32
SurfaceLaneViewV1|128|64
0|abi_version|u32|const=1
4|struct_bytes|u32|const=128
8|generation|u64
16|batch_id|u32
20|lane_id|u32
24|first_node|u32
28|node_count|u32
32|plan_ptr|u64
40|plan_bytes|u64
48|immutable_input_ptr|u64
56|immutable_input_bytes|u64
64|cache_snapshot_ptr|u64
72|cache_snapshot_bytes|u64
80|scratch_ptr|u64
88|scratch_bytes|u64
96|output_ptr|u64
104|output_bytes|u64
112|completion_ptr|u64
120|required_worker_id|u32
124|reserved_zero|u32
SurfaceCompletionV1|128|64
0|abi_version|u32|const=1
4|struct_bytes|u32|const=128
8|generation|u64
16|batch_id|u32
20|lane_id|u32
24|state|atomic_u32
28|status|i32
32|detail|u32
36|flags|u32
40|completed_node_count|u32
44|cursor_node_offset|u32
48|cursor_pixel_offset|u32
52|slice_count|u32
56|written_bytes|u64
64|output_digest|bytes32
96|diagnostic_id|u32
100|executing_worker_id|u32
104|continuation_epoch|u64
112|reserved_zero|bytes16
SurfaceCoordinatorContinuationV1|128|64
0|abi_version|u32|const=1
4|struct_bytes|u32|const=128
8|generation|u64
16|control|atomic_u64
24|expected_lanes|u32
28|terminal_lanes|atomic_u32
32|join_owner_worker_id|u32|const=1
36|reserved_zero0|u32
40|domain_handle|u64
48|ticket_handle|u64
56|batch_id|u32
60|terminal_pass_id|u32
64|plan_digest|bytes32
96|frame_lease_handle|u64
104|result_status|i32
108|result_detail|u32
112|reserved_zero1|bytes16
SurfaceExecDomainMapV1|128|64|count=14|arena_bytes=1792
0|state|atomic_u32
4|reserved_zero0|u32
8|exec_domain_handle|u64
16|surface_runtime_root_generation|u64
24|surface_owner_handle|u64
32|surface_owner_generation|u64
40|privacy_descriptor_digest|bytes32
72|reserved_zero1|bytes56
SurfaceFrameLeaseV1|128|64
0|abi_version|u32|const=1
4|struct_bytes|u32|const=128
8|control|atomic_u64
16|window_handle|u64
24|frame_generation|u64
32|transient_data_fd_lease_handle|u64
40|mapping_ptr|u64
48|mapping_bytes|u64
56|pixel_bytes|u64
64|content_digest|bytes32
96|privacy_descriptor_digest|bytes32
PixelFormatV1|BGRA8_PREMULTIPLIED=1
ColorSpaceV1|SRGB=1
AlphaModeV1|PREMULTIPLIED=1
SectionKindV1|PASS=1|BATCH=2|NODE=3|EDGE=4|SPAN=5|COMMIT=6|CACHE_REF=7|CLIP_SNAPSHOT=8|RESOURCE_REF=9|RASTER_IMMUTABLE_BYTES=10|GPU_RESOURCE=11|GPU_BINDING=12|GPU_OP=13|GPU_IMMUTABLE_BYTES=14
PassKindV1|RASTER=1|EFFECT=2|COMPOSITE=3
SurfaceEntryV1|RASTER=0x0001|EFFECT=0x0002|COMPOSITE=0x0003
PassFlagV1|FINAL_OUTPUT=1
BatchFlagV1|LAST_IN_PLAN=1
NodeKindV1|RASTER_TILE=1|EFFECT_TILE=2|COMPOSITE_TILE=3
NodeFlagV1|HAS_HALO=1|CACHE_READ=2|ZERO_PAD_OUTPUT=4
EdgeKindV1|ORDER=1|READ_AFTER_WRITE=2|CACHE_DEPENDENCY=3
SpanSpaceV1|IMMUTABLE_INPUT=1|CACHE_SNAPSHOT=2|LANE_SCRATCH=3|LANE_OUTPUT=4|FRAME_DESTINATION=5
SpanAccessV1|READ=1|WRITE=2
SpanFlagV1|HALO=1|EXACT_OUTPUT=2|PINNED=4
CommitKindV1|COPY_ROWS=1|CACHE_INSERT=2|CACHE_TOUCH=3|COUNTER_ADD=4
CommitFlagV1|AFTER_BATCH=1|AFTER_PLAN=2
SurfaceCounterV1|RASTER_NODES=1|RASTER_PIXELS=2|CACHE_HITS=3|CACHE_MISSES=4|OUTPUT_BYTES=5
CacheClassV1|GLYPH=1|GEOMETRY=2|DECODED_IMAGE=3
CacheActionV1|READ=1|INSERT=2|TOUCH=4
GPUBackendV1|VULKAN=2|WEBGPU=4
GPUResourceKindV1|BUFFER=1
GPUUsageV1|READ=1|WRITE=2|COPY_SRC=4|COPY_DST=8|STORAGE=16
GPUFormatV1|NONE=0|BGRA8_PACKED_U32=1|R32_SINT=2|RGBA32_SINT=3
GPUResourceFlagV1|IMMUTABLE=1
GPUOpKindV1|UPLOAD=1|CLEAR_BUFFER=2|DISPATCH_COMPUTE=3|BARRIER=4|COPY_BUFFER=5|READBACK=6
GPUOpFlagV1|EXACT_INTEGER=1|FINAL_READBACK=2
GPURegistryDigestV1|sha256=4ed2851db2f909e42c93faab01def977130fb7b248c8110d54dd8378fcee2d9d
CompletionStateV1|INIT=0|RUNNING=1|PARTIAL=2|DONE=3|FAILED=4|CANCELED=5
CompletionFlagV1|OUTPUT_DIGEST_VALID=1
ContinuationStateV1|IDLE=0|PARKED=1|READY=2|RESUMING=3|CANCELING=4|CLOSED=5|RETIRED=6
ContinuationControlV1|state=bits0..7|reserved_zero=bits8..15|epoch=bits16..63_nonzero_nonwrapping
FrameLeaseStateV1|FREE=0|BUILDING=1|SEALING=2|SEALED=3|IN_FLIGHT=4|ACKED=5|CANCELED=6|DEAD=7
FrameLeaseControlV1|state=bits0..15|flags=bits16..31|generation=bits32..63_nonzero_nonwrapping
FrameLeaseFlagV1|WRITE_MAPPING_OWNED=1|SCRUB_REQUIRED=2|TRANSFER_CLAIMED=4|REMOTE_OWNED=8|RETIRED=16
CancelStateV1|RUNNING=0|USER=1|DOMAIN_CLOSE=2|SHUTDOWN=3|DEADLINE=4
SurfaceExecDomainMapStateV1|EMPTY=0|OPENING=1|ACTIVE=2|CLOSING=3|CLOSED=4|RETIRED=5
SurfaceStatusV1|OK=0|LAYER_DEPTH=1|SCRATCH_LIMIT=2|PROCESS_LIMIT=3|GPU_LIMIT=4|HOST_DEAD=5|DEVICE_LOST=6|EVENT_OVERFLOW=7|PRIVACY_DENIED=8|ABI_MISMATCH=9|STALE_GENERATION=10|CANCELED=11|DEADLINE=12|UNSUPPORTED=13|CORRUPT=14|INVALID=15|OS_ERROR=16
SurfaceToExecStatusV1|OK=0|LAYER_DEPTH=1|SCRATCH_LIMIT=4|PROCESS_LIMIT=4|GPU_LIMIT=4|HOST_DEAD=8|DEVICE_LOST=8|EVENT_OVERFLOW=4|PRIVACY_DENIED=7|ABI_MISMATCH=10|STALE_GENERATION=3|CANCELED=5|DEADLINE=6|UNSUPPORTED=12|CORRUPT=11|INVALID=1|OS_ERROR=9
SurfaceDiagnosticV1|SOURCE_ABI_MISMATCH=0x53560001|SOURCE_INVALID=0x53560002|SOURCE_DIGEST=0x53560003|SOURCE_PRIVACY=0x53560004|SOURCE_LIMIT=0x53560005|LAYER_DEPTH=0x53560006|SCRATCH_LIMIT=0x53560007|PROCESS_LIMIT=0x53560008|GPU_LIMIT=0x53560009|EVENT_OVERFLOW=0x5356000a|HOST_DEAD=0x5356000b|GPU_DEVICE_LOST=0x5356000c|GPU_OOM=0x5356000d|FRAME_SEAL=0x5356000e|FRAME_AUTH=0x5356000f|WEB_HOST_AUTH=0x53560010|STALE_GENERATION=0x53560011|CANCEL=0x53560012|DEADLINE=0x53560013|UNSUPPORTED_TARGET=0x53560014|AUTHENTICATED_INTERNAL_INVARIANT=0x53560015
RasterPlanLimitV1|total_bytes=67108864|fixed_max_bytes=43008896|immutable_max_bytes=24099968|passes=256|batches=8192|nodes=65536|edges=131072|spans=131072|commits=131072|cache_refs=32768|clip_snapshots=65536|resource_refs=16384
GPUPlanLimitV1|total_bytes=8388608|fixed_max_bytes=272896|immutable_max_bytes=8115712|gpu_resources=448|gpu_bindings=4096|gpu_ops=1024
SurfaceLimitV1|lanes_max=4|lanes_runtime=min(P_live,4)|scratch_bytes=8388608|tile_logical=64|device_dimension=4096|device_pixels=16777216|dpr=1_or_2
CacheLimitV1|glyph_bytes=4194304|glyph_entries=15360|geometry_bytes=4194304|geometry_entries=15360|decoded_image_bytes=8388608|decoded_image_entries=1024|aggregate_bytes=16777216|aggregate_entries=32768|entry_bytes=1048576
GPUClassLimitV1|buffers=448|embedded_shader_ids=32|bindings=4096|inflight_process=16|inflight_device=4|allocation_bytes=268435456
raster_header_rule|generation_and_topology_generation_nonzero_nonwrapping;p_live=1..64;lane_count=1..min(p_live,4);logical_dimensions=1..4096;dpr=1_or_2;device_dimensions_and_pixels_checked;counts_match_sections;privacy_descriptor_digest_nonzero_matches_bundle_and_immutable_header;immutable_header_canonical_microop_registry_digest_equals_4ed2851db2f909e42c93faab01def977130fb7b248c8110d54dd8378fcee2d9d;unknown_flags_reject
GPU_header_rule|generation_equals_source_raster_generation;backend_mask_nonzero_subset_of_6;source_plan_digest_equals_valid_raster_plan_digest;source_content_digest_equals_raster_source_content_digest;descriptor_digest_equals_this_preimage_digest;privacy_descriptor_digest_equals_raster;canonical_microop_registry_digest_equals_4ed2851db2f909e42c93faab01def977130fb7b248c8110d54dd8378fcee2d9d;counts_match_sections;device_format_color_alpha_match_raster_plan;submission_count=1..4
raster_section_rule|exactly_10_entries_in_kind_order_1_through_10;section_table_offset_256_bytes_640
GPU_section_rule|exactly_4_entries_in_kind_order_11_through_14;section_table_offset_256_bytes_256
section_common_rule|record_bytes_and_alignment_equal_contract;empty=offset_0_bytes_0_count_0;nonempty_offsets_canonical_tight_pack_with_zero_alignment_padding;no_overlap;end_rounded_to_64_equals_total_bytes
section_record_bytes_rule|PASS=64;BATCH=128;NODE=96;EDGE=32;SPAN=64;COMMIT=64;CACHE_REF=128;CLIP_SNAPSHOT=128;RESOURCE_REF=128;RASTER_IMMUTABLE_BYTES=1;GPU_RESOURCE=96;GPU_BINDING=32;GPU_OP=96;GPU_IMMUTABLE_BYTES=1
section_alignment_rule|PASS=16;BATCH=64;NODE=16;EDGE=8;SPAN=16;COMMIT=16;CACHE_REF=16;CLIP_SNAPSHOT=16;RESOURCE_REF=16;RASTER_IMMUTABLE_BYTES=16;GPU_RESOURCE=16;GPU_BINDING=8;GPU_OP=16;GPU_IMMUTABLE_BYTES=16
raster_plan_digest_rule|sha256_of_exact_total_bytes_with_header_bytes_176_through_207_zero;all_other_bytes_including_zero_padding_hashed
GPU_plan_digest_rule|sha256_of_exact_total_bytes_with_header_bytes_128_through_159_zero;all_other_bytes_including_zero_padding_hashed
source_rule|source_contract_digest_equals_5a8e87a89361fb5f80901c7608c90eeb29a6a63fb651b962ed37ff2d5fc1066c;source_content_digest_equals_bundle_header_content_digest;privacy_descriptor_digest_propagates_bundle_to_raster_to_GPU_to_cache_to_frame_lease
pass_rule|pass_id_equals_index;pass_count_nonzero;topological_array_order;kind_to_entry_exact;node_and_edge_ranges_checked;semantic_predecessor_digest_recomputed;exactly_one_FINAL_OUTPUT_on_last_pass;no_batch_ownership_or_runtime_barrier
batch_rule|batch_id_equals_index;terminal_pass_id_valid;lane_count=1..plan_lane_count;node_ranges_in_batch_id_order_form_exact_nonoverlap_gapless_partition_0_to_node_count;nodes_grouped_by_lane;closure_contains_every_semantic_predecessor_for_tile_and_halo;closure_digest_recomputed;no_cross_lane_transient_edge;output_spans_pairwise_disjoint;checked_output_and_scratch_bytes;privacy_descriptor_digest_equals_plan_header;commit_ranges_in_batch_id_order_form_exact_nonoverlap_gapless_partition_0_to_commit_count;AFTER_PLAN_only_in_last_batch;exactly_one_LAST_IN_PLAN_on_final_batch
node_rule|node_id_equals_index;pass_batch_lane_crosscheck;kind_matches_pass_kind;tile_nonempty_and_in_device_bounds;input_output_scratch_spans_valid;first_edge=0xffffffff_iff_own_pass_dependency_edge_count_zero_else_exactly_own_pass_first_dependency_edge;own_pass_range_defines_complete_node_edge_view;clip_snapshot_and_resource_ref_ranges_valid;privacy_class_matches_sources;source_range_inside_bundle;source_opcode_must_match_source_contract
edge_rule|edge_id_equals_index;from_pass_less_than_to_pass;array_sorted_by_to_then_from_then_kind;producer_consumer_spans_none_or_valid;DAG_cycle_count_zero
span_rule|span_id_equals_index;bytes_nonzero;alignment_power_of_two_at_most_4096;row_count_and_row_bytes_nonzero;row_stride_at_least_row_bytes;checked_row_envelope_at_most_bytes;generation_equals_plan_generation;space_access_owner_combination_closed
span_access_rule|IMMUTABLE_INPUT_and_CACHE_SNAPSHOT=READ_owner_0xffffffff;LANE_SCRATCH=READ_or_WRITE_owner_active_lane;LANE_OUTPUT=WRITE_or_READ_WRITE_owner_active_lane;FRAME_DESTINATION=WRITE_owner_0xffffffff
commit_rule|commit_id_equals_index_and_exactly_one_batch_partition_owner;COPY_ROWS_requires_AFTER_BATCH_active_lane_lane_output_source_frame_destination_target_byte_count_equals_checked_rows_cache_ref_and_counter_none_value_zero;CACHE_INSERT_requires_AFTER_PLAN_in_last_batch_valid_source_cache_ref_and_other_indices_none_value_zero;CACHE_TOUCH_requires_AFTER_PLAN_in_last_batch_valid_cache_ref_all_spans_and_counter_none_numeric_fields_zero;COUNTER_ADD_requires_AFTER_PLAN_in_last_batch_valid_counter_all_spans_and_cache_none_offsets_and_byte_count_zero;no_cache_or_counter_mutation_before_all_batches_join
cache_rule|cache_ref_id_equals_index;snapshot_generation_equals_job_snapshot_generation;class_caps_and_aggregate_caps_checked;entry_bytes=1..1048576;content_and_privacy_digests_nonzero;privacy_descriptor_digest_equals_plan;key_digest_equals_sha256_domain_tetra_surface_cache_key_v1_class_source_identity_privacy_descriptor_digest;class_only_namespace_forbidden;slot_zero_only_for_miss;lane_read_only;coordinator_only_insert_touch_evict;LRU_order=last_used_generation_then_class_then_key_digest_then_slot
cache_snapshot_rule|header_bytes_and_entries_offset_128;entry_count=0..32768;entry_bytes_160;payload_offset_equals_align16_128_plus_entry_count_times_160;payload_bytes=0..16777216;total_bytes_equals_payload_offset_plus_payload_bytes;generation_equals_job_and_every_cache_ref;descriptor_digest_matches_plan;snapshot_digest_sha256_exact_total_bytes_with_header_bytes64..95_zero;entries_sorted_class_key_slot_unique;slot_and_last_used_generations_nonzero_nonwrapping;entry_and_accounted_bytes_checked_with_class_and_aggregate_caps;payload_offset_and_entry_bytes_inside_payload_region;content_digest_recomputed;entry_privacy_digest_equals_matching_ref_and_plan;complete_snapshot_read_only_pinned_until_join;all_lane_views_same_pointer_and_bytes
plan_governor_rule|process_plan_bytes_is_atomic_u64_cap_150994944;checked_CAS_reservation_before_allocation;each_domain_at_most_one_active_pair_plus_one_prepared_successor_pair;different_domains_coexist_while_checked_aggregate_at_most_cap;third_pair_for_same_domain_or_aggregate_cap_plus_one_rejects_before_allocation;release_subtracts_exact_charge;successor_promotion_preserves_charge;no_wait_victim_or_eviction
GPU_resource_rule|resource_id_equals_index;backend_mask_nonzero_subset_of_GPU_header_backend_mask;kind_BUFFER_only;usage_closed_without_sampled_or_render_target;byte_length_and_dimensions_checked;source_blob_range_zero_zero_or_inside_GPU_IMMUTABLE_BYTES;content_digest_nonzero;unused_fields_zero
GPU_binding_rule|binding_id_equals_index;op_id_valid;slot_less_than_4096;resource_id_valid;offset_plus_bytes_checked_within_resource;sorted_by_op_then_slot;duplicate_op_slot_reject
GPU_op_rule|op_id_equals_index;backend_mask_nonzero_subset_of_GPU_header_backend_mask;submission_index=0..submission_count_minus_1;groups_nonempty_contiguous_sorted_submission_then_op_id;bindings_contiguous;UPLOAD_shader0_source_none_destination_valid_offsets_checked_byte_count_nonzero_push_exact_bytes_xyz0_flags0;CLEAR_BUFFER_shader0_source_none_destination_valid_range_byte_count_nonzero_push_exact4_xyz0_flags0;DISPATCH_COMPUTE_shader1..3_semantic_digest_registry_match_resources_none_offsets_bytes0_xyz_nonzero_push0..256_flags_EXACT_INTEGER;BARRIER_shader0_resources_none_offsets_bytes_push_xyz0_flags0_and_bindings_name_exact_prior_write_next_read;COPY_BUFFER_shader0_source_destination_valid_distinct_checked_ranges_push_xyz0_flags0;READBACK_shader0_source_valid_destination_valid_checked_ranges_push_xyz0_flag_FINAL_READBACK;exactly_one_FINAL_READBACK_per_enabled_backend_and_it_is_last_op_of_last_submission_for_that_backend;no_float_fast_math_FMA_derivative_subgroup_sampler_blend_MSAA_DRAW_plan_shader_or_backend_semantic_branch
surface_memory_role|RuntimeDomainOwnerSlotV1_handle2_pair=process_global_SurfaceRuntimeRoot_owner_arena_exec_map_governors_privacy_registry_and_control_metadata_only|SURFACE_RENDER_pair=exact_same_ordinal_plan_cache_scratch_and_CPU_render_state|SURFACE_TEXT_pair=exact_same_ordinal_text_editor_state_and_copied_text_transport_charge|caller_pair_never_substitutes
surface_memory_bootstrap_rule|bind_RUNTIME_then_open_handle2_EXTERNAL_pair;bind_SURFACE_RENDER_and_SURFACE_TEXT_to_same_14_row_arena;for_ordinals_0_to_13_initialize_OPENING_with_generation_and_registry_identity_then_open_store_RENDER_then_open_store_TEXT_then_release_ACTIVE;all_28_pairs_ACTIVE_before_Host_window_or_ExecDomain_publication;rows_process_lifetime_no_reuse
surface_memory_bootstrap_rollback|on_failure_close_current_TEXT_if_stored_then_RENDER_if_stored_then_prior_rows_ordinal_descending_TEXT_then_RENDER;mark_touched_rows_RETIRED;close_handle2_pair_last;directory_entries_and_arenas_stay_mapped_until_memrt_root_teardown;no_Surface_retry_in_same_root_generation
exec_domain_rule|ExecDomainConfigV1.kind=1;flags=7;max_inflight=1;lane_limit=min(P_live,4);resource_budget=8388608;owner_generation=exact_SurfaceRuntimeRootV1_generation;contract_digest_equals_this_preimage_digest
surface_exec_map_rule|one_128_byte_row_per_owner_ordinal;EMPTY_all_tuple_bytes_zero;first_authenticated_render_full_CAS_EMPTY_to_OPENING;validate_owner_ACTIVE_registry_handle1_registry_generation_equals_root_generation_owner_handle_equals_ordinal_plus1_owner_generation_and_privacy_registry_digest;Kernel_domain_open_once_with_zero_out;Kernel_nonOK_requires_zero_out_then_zero_tuple_and_return_EMPTY;Kernel_OK_validates_nonzero_handle_then_publishes_exact_ExecDomain_root_generation_owner_handle_owner_generation_privacy_digest_and_release_ACTIVE;post_OK_local_failure_closes_authenticated_handle_before_zero_tuple_and_EMPTY;ACTIVE_retained_until_shutdown;no_reopen_after_CLOSED
surface_generation_rule|RuntimeDomainOwnerSlotV1_handle2_generation_equals_SurfaceRuntimeRootV1_generation_equals_each_owner_row_registry_generation_equals_ExecDomainConfigV1_owner_generation_equals_map_root_generation;SurfaceDomainOwnerSlotV1_generation_is_separate_and_map_owner_generation_equals_it;numeric_equality_does_not_alias_the_two_generation_roles
surface_callabi_rule|coordinator_resolves_exact_ACTIVE_same_ordinal_RENDER_pair_for_every_memrt_operation_and_may_stack_copy_only_that_pair_for_one_hidden_CallABI_v3_call;caller_process_Task_Actor_Request_or_Island_pair_is_never_forwarded_stored_compared_or_used;job_lane_completion_and_map_records_contain_no_Memory_pair;lane_link_map_has_no_memrt_provider_or_hidden_Memory_binding
domain_handle_namespace|SurfaceBatchJobV1_and_SurfaceCoordinatorContinuationV1=ExecutionKernel_ExecDomain
domain_handle_namespace|SurfaceDomainOwnerSlotV1_render_and_text_pairs=MemoryDomain|numeric_substitution_forbidden
job_rule|ExecJobHeaderV1_is_96_bytes_aligned_16_flags_0;prepare_batch_descriptor_bytes=96;ExecJobHeader.entry_id_pass_job_crosscheck;descriptor_generation_equals_job_plan_generation;descriptor_contract_digest_equals_this_preimage_digest;payload_ptr_points_to_exact_256_bytes_aligned_64;payload_bytes=256;result_ptr_equals_completions_ptr;lane_count_crosscheck;dispatch_descriptor_is_SurfaceBatchJobV1_bytes_256;join_result_is_separate_ExecResultV1_bytes_64
job_crosscheck_rule|domain_handle_matches_ExecJobHeader;plan_bytes_equals_header_total_bytes;plan_digest_matches_header;topology_generation_matches_header_and_READY_Kernel;batch_terminal_pass_entry_lane_and_flags_match_plan;lane_views_bytes=lane_count_times_128;completions_bytes=lane_count_times_128;cancel_generation_equals_generation;immutable_input_digest_equals_plan_source_content_digest;cache_snapshot_generation_equals_valid_snapshot_header;nested_inputs_digest=sha256_domain_tetra_surface_nested_inputs_v1_exact_lane_views_then_exact_snapshot_bytes
job_nested_range_rule|plan_job_lane_views_and_immutable_inputs_coordinator_owned_and_read_only_until_join;completion_cancel_scratch_output_ranges_writable_only_by_declared_owner;all_nested_ranges_checked_and_pairwise_nonoverlap_except_read_only_alias_of_identical_range;plan_and_view_digests_recomputed_before_publication_and_after_join
lane_view_rule|array_count_equals_job_lane_count;lane_id_equals_index;generation_and_batch_match_job;node_range_equals_batch_lane_range;plan_pointer_identical_to_job;immutable_input_pointer_and_bytes_identical_for_all_lanes;cache_pair_zero_zero_only_when_entry_count_zero_else_identical_header_plus_entries_range_for_all_lanes_and_cache_snapshot_rule_valid;scratch_pair_zero_zero_or_nonzero_page_aligned;output_nonzero_page_aligned;completion_ptr_equals_completions_ptr_plus_lane_id_times_128;required_worker_id_equals_deterministic_Kernel_assignment;lane0_worker1;output_has_guard_pages;no_framebuffer_or_frame_destination_pointer
scratch_accounting_rule|checked_union_of_all_active_lane_scratch_and_output_committed_bytes_plus_runtime_metadata_at_most_batch_scratch_bytes_at_most_plan_scratch_peak_at_most_8388608;guard_virtual_bytes_excluded
completion_rule|coordinator_zero_initializes_INIT_status_OK_and_reserved_bytes;dispatch_full_CAS_INIT_to_RUNNING_writes_exact_executing_worker_id_and_continuation_epoch;running_lane_writes_only_its_record_and_output;slice_release_stores_PARTIAL_DONE_FAILED_or_CANCELED;resume_requires_same_worker_and_epoch;join_acquire_reads_terminal;DONE_requires_status_OK_digest_valid_exact_written_bytes_and_completed_nodes;FAILED_requires_noncancel_failure;CANCELED_requires_status_CANCELED;terminal_state_immutable
cursor_rule|each_slice_at_most_1024_device_pixels_and_4096_Machine-IR_instructions;cursor_monotonic_within_lane_node_range;slice_count_nonwrapping;overflow_is_CORRUPT
cancel_rule|cancel_state_is_atomic_u32_initialized_RUNNING;Kernel_release_stores_exact_closed_reason;worker_acquire_loads_at_every_slice_boundary;cancel_generation_equals_job_generation;stale_cancel_reject
continuation_rule|all_state_transitions_CAS_exact_full_control_with_epoch;IDLE_to_PARKED_before_lane_publication;cancel_PARKED_to_CANCELING_and_close_cancel_state;cancel_READY_or_RESUMING_only_closes_cancel_state;each_lane_terminal_exactly_once_including_pre_run_canceled;last_terminal_full_CAS_PARKED_or_CANCELING_to_READY_and_wake_once;worker1_READY_to_RESUMING_then_exactly_one_nonblocking_join;RESUMING_to_CLOSED_only_after_join_and_copy_or_cancel_cleanup;CLOSED_zeroes_generation_counts_handles_ids_digest_result_then_release_CAS_to_IDLE_with_epoch_plus_one;epoch_exhaustion_to_RETIRED;stale_generation_or_epoch_never_mutates
concurrency_rule|one_executing_active_generation_per_domain;one_prepared_successor_generation_per_domain;one_live_fused_tile_closure_batch;one_continuation_per_batch;exactly_one_join;no_global_pass_barrier;no_cross_lane_transient_edge;lane0_physical_worker1;helper_assignment_immutable_to_terminal;worker_substitution_or_dual_execution_exit_group_70;helpers_never_receive_frame_destination;coordinator_only_copy_commit_Host_GPU_present
surface_shutdown_rule|release_close_Surface_window_text_and_new_ExecDomain_admission;cancel_and_join_every_batch;terminalize_readers_Host_transfers_and_frame_leases;Kernel_shutdown_stage8_closes_ACTIVE_exec_map_rows_ordinal_descending_after_zero_tickets_and_zeroes_each_tuple_to_CLOSED;memrt_stage11_transitions_owner_rows_13_to_0_ACTIVE_to_CLOSING_closes_clears_TEXT_then_RENDER_then_RETIRED;close_handle2_pair_after_all_rows;directory_QUIESCING_and_arena_unmap_last
frame_lease_flag_rule|FREE=0;BUILDING=3;SEALING_in_3_or_0;SEALED=0;IN_FLIGHT_in_4_or_8;ACKED=0;CANCELED_in_3_or_0;DEAD_in_0_or_16;every_other_state_flag_pair_corrupt
frame_lease_edge_rule|FREE_0_to_BUILDING_3;BUILDING_3_to_SEALING_3_or_CANCELED_3;SEALING_3_to_SEALING_0_after_scrub_or_seal_unmap;SEALING_0_to_SEALED_0_or_CANCELED_0;SEALED_0_to_IN_FLIGHT_4_only_after_Kernel_SEND_RESERVED;IN_FLIGHT_4_to_CANCELED_0_on_NOT_TRANSFERRED_or_IN_FLIGHT_8_on_TRANSFERRED_or_OWNERSHIP_UNCERTAIN;IN_FLIGHT_8_to_ACKED_0_after_exact_ACK_or_DEAD_0_after_Host_reap;CANCELED_3_to_CANCELED_0_after_scrub_verify_unmap;ACKED_0_or_CANCELED_0_to_FREE_0_next_generation;generation_exhaustion_to_DEAD_16;DEAD_terminal
frame_lease_ownership_rule|worker1_only_control_owner|raw_fd_only_Kernel_TransientDataFdLeaseV1|transient_handle_nonzero_BUILDING_through_terminal_cleanup|mapping_ptr_nonzero_iff_WRITE_MAPPING_OWNED|TRANSFER_CLAIMED_mirrors_Kernel_SEND_RESERVED_or_SEND_ENTERED_but_does_not_authorize_send|REMOTE_OWNED_only_from_Kernel_completion|ACK_requires_exact_IN_FLIGHT_8_generation_window_frame_content_and_Host_unmap_close|uncertain_requires_Host_kill_pidfd_reap|recycle_requires_transient_CLOSED_mapping_zero_all_fields_zero_release_charge_once
frame_wire_rule|internal_frame_lease_handle=control_generation_u32_high32_plus_lease_slot_plus_one_u32|wire_lease_id_equals_full_internal_frame_lease_handle|wire_lease_generation_equals_frame_generation|wire_window_slot_equals_low32_window_handle_minus_1|wire_window_generation_equals_high32_window_handle|wire_flags_zero_and_internal_control_flags_never_serialize|width_height_stride_pixel_mapping_content_privacy_exact_plan_and_lease_match|transient_handle_mapping_pointer_never_serialize
frame_seal_rule|while_writable_validate_zero_slack_hash_and_authorize_exact_local_display_policy|failure_before_unmap_scrub_entire_mapping_verify_zero_close_CANCELED_no_descriptor|success_unmap_every_writable_alias_then_apply_and_verify_WRITE_GROW_SHRINK_SEAL|failure_after_seal_close_unsent_fd_without_scrub_claim|Host_rehash_reauthorize_before_read_only_map_and_single_present
host_event_rule|queue_64|event65_nondroppable_rejected_and_window_terminal_EVENT_OVERFLOW|one_drain_with_no_live_lease_returns_exact_prior_FIFO_and_clears_but_does_not_reopen|only_destroy_transitions|second_drain_or_other_operation_reject
gpu_device_rule|NO_DEVICE_generation_to_CREATING_to_READY_to_DRAINING_to_NO_DEVICE_next_generation_for_normal_last_window_teardown|device_loss_to_terminal_LOST_no_recreation|old_handles_resources_counts_reject|generation_exhaustion_RETIRED|preflight_before_each_creation
failure_rule|SurfaceStatusV1_maps_exactly_through_SurfaceToExecStatusV1;diagnostic_zero_only_for_OK;SOURCE_ABI_MISMATCH_and_FRAME_AUTH_and_WEB_HOST_AUTH=ABI_MISMATCH;SOURCE_INVALID_or_SOURCE_DIGEST=INVALID;SOURCE_PRIVACY=PRIVACY_DENIED;SOURCE_LIMIT_or_LAYER_DEPTH_or_SCRATCH_LIMIT_or_PROCESS_LIMIT_or_GPU_LIMIT_or_EVENT_OVERFLOW_or_GPU_OOM=corresponding_limit_status;HOST_DEAD=HOST_DEAD;GPU_DEVICE_LOST=DEVICE_LOST;FRAME_SEAL=OS_ERROR_with_positive_errno_detail;STALE_GENERATION=STALE_GENERATION;CANCEL=CANCELED;DEADLINE=DEADLINE;UNSUPPORTED_TARGET=UNSUPPORTED;AUTHENTICATED_INTERNAL_INVARIANT=CORRUPT;published_failure=canceled_then_every_lane_terminal_and_exactly_one_join;actual_guard_fault=default_fatal_signal_no_recovery;authenticated_identity_corruption=exit_group_70;no_partial_present;front_buffer_and_cache_unchanged_on_generation_failure
program_registry_rule|entry_ids=00000001_00000002_00000003;domain_kind=1;lanes=1..4;all_use_this_descriptor_digest;lowercase_fixed_width_no_0x;duplicate_or_other_Surface_entry_reject
```
<!-- TETRA-AUTHORITY-DIGEST-V1
entry_id=1d51dfa1c54c5b6358f224ed40406b96226dba77a35dad2a3a9b99c9b26071c3
payload_sha256=58ec85cdab3a7c347fc25de04c6ccfbaf12eed085e6a15bf0e74e2f2bccab3a2
-->

The SHA-256 of this exact 32,154-byte preimage is
`58ec85cdab3a7c347fc25de04c6ccfbaf12eed085e6a15bf0e74e2f2bccab3a2`.
The exact LF-terminated Surface program-registry fragment is:

```text
tetra.exec.program-dispatch-registry.v1
entry_count|3
entry|00000001|1|58ec85cdab3a7c347fc25de04c6ccfbaf12eed085e6a15bf0e74e2f2bccab3a2|lanes=1..4
entry|00000002|1|58ec85cdab3a7c347fc25de04c6ccfbaf12eed085e6a15bf0e74e2f2bccab3a2|lanes=1..4
entry|00000003|1|58ec85cdab3a7c347fc25de04c6ccfbaf12eed085e6a15bf0e74e2f2bccab3a2|lanes=1..4
```
<!-- TETRA-AUTHORITY-DIGEST-V1
entry_id=28ee42e6d5fb866f535083aa8a669265d5db4c6bef2dfb8ff03ca624b0489607
payload_sha256=9927d3dc8ffce6208fb842ffdeedcaa8a9af77008bf31687de89c6761922f974
-->

Its SHA-256 is
`9927d3dc8ffce6208fb842ffdeedcaa8a9af77008bf31687de89c6761922f974`.

The three GPU programs have backend-independent semantic preimages. Backend
artifacts are mechanically generated from the same verified integer Machine-IR
as the corresponding CPU entry; a backend author cannot replace these
semantics.

```text
tetra.surface.gpu-program-semantic.v1|id=1
name|RASTER_TILE_I32
entry_id|0x0001
bindings|0=normalized_commands_read|1=clip_resource_tables_read|2=lane_output_write|3=lane_scratch_read_write
coordinates|one_invocation_one_device_pixel|x_y_inside_node_tile_and_halo|z=1
arithmetic|checked_i32_u32_i64_q16_16|BGRA8_premultiplied_sRGB|round_half_away_from_zero|saturate_0_255
semantics|execute_only_display_list_v1_normalized_raster_opcodes_in_source_order_with_exact_clip_snapshot_and_resource_content_digests
forbidden|float_fast_math_FMA_derivative_subgroup_sampler_blend_MSAA_DRAW_backend_branch
```
<!-- TETRA-AUTHORITY-DIGEST-V1
entry_id=31796b022225f5c47b01453a377acc48e5be63be626aea3b64474de2ba0b8dc8
payload_sha256=184fead88ce80e78793d9902e7a6d81fbbb72f4d22c6c6a81176c7e3a3919c32
-->

Its SHA-256 is
`184fead88ce80e78793d9902e7a6d81fbbb72f4d22c6c6a81176c7e3a3919c32`.

```text
tetra.surface.gpu-program-semantic.v1|id=2
name|EFFECT_TILE_I32
entry_id|0x0002
bindings|0=source_tile_read|1=effect_parameters_read|2=lane_output_write|3=lane_scratch_read_write
coordinates|one_invocation_one_device_pixel|x_y_inside_expanded_tile_and_checked_halo|z=1
arithmetic|checked_i32_u32_i64_q16_16|BGRA8_premultiplied_sRGB|round_half_away_from_zero|saturate_0_255
semantics|execute_only_normalized_effect_chain_in_plan_order_with_exact_halo_and_no_full_frame_intermediate
forbidden|float_fast_math_FMA_derivative_subgroup_sampler_blend_MSAA_DRAW_backend_branch
```
<!-- TETRA-AUTHORITY-DIGEST-V1
entry_id=b76e94d228f86dc202dbe7f746c6e1e564cf67d9e4669c46137938cbf2157a17
payload_sha256=ad733b625ad20e97eec53a51e7fd1d6a85e7287e71984d0996d0cd7f011af905
-->

Its SHA-256 is
`ad733b625ad20e97eec53a51e7fd1d6a85e7287e71984d0996d0cd7f011af905`.

```text
tetra.surface.gpu-program-semantic.v1|id=3
name|COMPOSITE_TILE_I32
entry_id|0x0003
bindings|0=ordered_sources_read|1=opacity_transform_parameters_read|2=lane_output_write|3=lane_scratch_read_write
coordinates|one_invocation_one_device_pixel|x_y_inside_destination_tile|z=1
arithmetic|checked_i32_u32_i64_q16_16|BGRA8_premultiplied_sRGB|round_half_away_from_zero|saturate_0_255
semantics|composite_sources_in_validated_plan_order_using_exact_integer_source_over_and_clip_privacy_binding
forbidden|float_fast_math_FMA_derivative_subgroup_sampler_blend_MSAA_DRAW_backend_branch
```
<!-- TETRA-AUTHORITY-DIGEST-V1
entry_id=c8b079c5f71ad6d758063a3e621339b9cd1bc2183aef3f881a3c0c401be72ce2
payload_sha256=c64b04541e93a67e4fc8459101f67f626ef4d38e316f02b2f1a06f67fd533ca4
-->

Its SHA-256 is
`c64b04541e93a67e4fc8459101f67f626ef4d38e316f02b2f1a06f67fd533ca4`.

The exact embedded-program registry is:

```text
tetra.surface.gpu-microop-registry.v1
version|1
program_count|3
shader|1|RASTER_TILE_I32|entry=0x0001|semantic_sha256=184fead88ce80e78793d9902e7a6d81fbbb72f4d22c6c6a81176c7e3a3919c32
shader|2|EFFECT_TILE_I32|entry=0x0002|semantic_sha256=ad733b625ad20e97eec53a51e7fd1d6a85e7287e71984d0996d0cd7f011af905
shader|3|COMPOSITE_TILE_I32|entry=0x0003|semantic_sha256=c64b04541e93a67e4fc8459101f67f626ef4d38e316f02b2f1a06f67fd533ca4
backend|VULKAN=2|artifact=SPIRV_1_6_validated|entry=main|integer_only
backend|WEBGPU=4|artifact=WGSL_validated|entry=main|integer_only
artifact_manifest|generated_only_from_same_verified_Machine_IR_as_CPU_entry|bind_semantic_sha256_toolchain_target_backend_artifact_sha256|runtime_exact_match_before_device_creation
operation_set|UPLOAD=1|CLEAR_BUFFER=2|DISPATCH_COMPUTE=3|BARRIER=4|COPY_BUFFER=5|READBACK=6
submission_partition|indices_0_to_count_minus_1_nonempty_contiguous|ops_sorted_submission_then_op_id|FINAL_READBACK_last_op_of_last_submission_per_backend
forbidden|plan_supplied_shader_or_registry|unknown_shader|backend_semantic_branch|software_adapter|CPU_fallback
```
<!-- TETRA-AUTHORITY-DIGEST-V1
entry_id=c16834a8ec3dc0a3f8a9826d4c73ea2cbcbc0a10e60ea6088fec7c043d5c585e
payload_sha256=4ed2851db2f909e42c93faab01def977130fb7b248c8110d54dd8378fcee2d9d
-->

Its SHA-256 is
`4ed2851db2f909e42c93faab01def977130fb7b248c8110d54dd8378fcee2d9d`.

The full Kernel registry appends the Actor rows and recomputes its own digest;
the fragment digest is not substituted for that full-registry digest.
`ExecJobHeaderV1.descriptor_contract_digest`, both prepared-plan descriptor
fields and every Surface registry row must equal the descriptor digest above.
A stale, mixed or unrecognized value is rejected before plan, lane, scratch,
completion or Host state is accessed.

`PreparedRasterPlanV1` and `PreparedGPUPlanV1` are separate target-neutral byte
strings under one descriptor contract. Tetra generates the GPU plan only from
the validated immutable Raster plan and binds its source plan/content digests.
GPU plans are coordinator/Host-only and never enter Kernel worker dispatch.
Linux C and browser JavaScript Host code may validate bounds, digest,
capabilities, resources, bindings and operations, then upload, submit, read
back and present. They may not decode a DisplayList, reconstruct scene
semantics or select a different operation. GPU evidence compares the single
final pre-presentation BGRA8 readback for each enabled backend against the CPU
oracle. A software adapter, hidden CPU raster fallback or Host DisplayList
decoder fails the GPU evidence row.

## 6. Scratch and lane contract

Aggregate transient scratch has a hard maximum of 8,388,608 bytes for one
Surface domain; the exact planned charge must be no greater than this cap.
It includes effect planes, active lane scratch/output, expanded halos and
runtime metadata. It excludes the serialized Raster/GPU plans, output
framebuffer and immutable input resources. Persistent caches never borrow
scratch. Per Surface domain, glyph cache is at most 4 MiB/15,360
entries, geometry cache 4 MiB/15,360 entries and decoded-image cache
8 MiB/1,024 entries. Their combined cap is 16 MiB and 32,768 entries, and one
entry is at most 1 MiB. Accounted bytes include payload, hash/index/LRU
metadata, allocator and page rounding, and tombstones. Capacity is fixed and
never resized. The class entry counts sum to 31,744; the remaining 1,024 slots
are explicit aggregate headroom and cannot increase a class cap.
Coordinator-only deterministic LRU orders by
`(last_used_generation, class, key_digest, slot)`; generations are nonzero
nonwrapping `u64` values and exhaustion retires the domain. It evicts before
admission. A lane cannot insert, resize or retain a cache entry.

Every dispatch uses one immutable typed cache snapshot. Its 128-byte header is
followed by at most 32,768 sorted 160-byte entries and a canonical tightly
packed payload region of at most 16,777,216 bytes. `payload_offset` is exactly
the 16-byte alignment of the entry-array end, and `total_bytes` is exactly
`payload_offset + payload_bytes`, at most 22,020,224 bytes. Snapshot metadata
is the cache's already-accounted index representation; payload bytes remain a
single cache charge and are not duplicated. Each entry pins one immutable
payload through batch join and binds slot generation, offset, payload length,
accounted length, content digest and complete privacy-descriptor digest. The
header self-digest zeroes only bytes 64..95. Every lane receives the identical
complete snapshot range, validated disjoint from writable lane ranges. The
cache key is exactly SHA-256 over the domain string
`tetra.surface.cache-key.v1`, little-endian class, source-identity digest and
the complete privacy-descriptor digest. Thus class-only reuse, privacy
substitution and a generation-reused slot cannot validate. The coordinator
release-publishes the snapshot after all pins; only it releases pins after the
one acquire-join.

Maximum layout is one root plus eight nested layers. A ninth nested layer
returns `E_SURFACE_LAYER_DEPTH` before mutation. Each effect declares an exact
device-pixel halo. Per-lane bytes are:

```text
align64(2 * expanded_pixels
        + 4 * expanded_pixels * live_plane_count
        + metadata_bytes)
```

For each candidate lane, `expanded_pixels` is the maximum checked product of
`(device_tile_width + halo_left + halo_right)` and
`(device_tile_height + halo_top + halo_bottom)` across assigned nodes. Each
expanded dimension is at most 256 and the product at most 65,536. The planner
derives `live_plane_count` by interval liveness over the closed generated
micro-operation list: a plane is live from first write through last read, end
events sort before start events at the same index, and the maximum is `1..9`.
`metadata_bytes` is exactly
`align64(64 + 32*lane_node_count + 16*lane_span_count +
16*live_plane_count)` with checked u64 arithmetic.

The usable charge for a lane is its workspace rounded to 4,096 plus its exact
output mapping rounded to 4,096. Batch charge is the checked sum of active lane
charges plus `align64(128 + 32*active_lane_count)` runtime control bytes. Guard
pages and immutable Raster/GPU plan bytes are not scratch. For candidate lane
counts from `min(P_live,4,node_count)` down to one, nodes split into contiguous
ranges by cumulative device-pixel weight. Each nonfinal lane ends at the first
node reaching `ceil(remaining_weight/remaining_lanes)`; lower node index wins a
tie, and the final lane receives the remainder. The first candidate whose
exact charge fits is selected. No heuristic or implementation-selected
partition is permitted.

Lane count is:

```text
min(kernel_workers,
    4,
    largest n where checked_union_bytes(n, runtime_metadata) <= 8388608)
```

If no lane fits, planning returns `E_SURFACE_SCRATCH_LIMIT`. Runtime cannot
raise the cap, omit an effect or allocate a full-frame compatibility layer.
Scratch reservation is atomic for the whole frame envelope.

`SurfaceResourceGovernorV1` is process-global and precedes every domain,
window and frame admission. It permits 14 logical Surface domain handles but
caps simultaneously committed classes at 32 MiB scratch, 64 MiB caches,
150,994,944 bytes (144 MiB) of serialized plans, 256 MiB Host mappings and
256 MiB GPU device allocations. One maximum Raster/GPU pair costs exactly
75,497,472 bytes (72 MiB). Serialized-plan ownership is an atomic process-wide
`atomic_u64 plan_bytes` counter, not a global single-domain owner. Each domain may hold
at most one active Raster/GPU pair and one prepared successor pair; different
domains coexist whenever the checked aggregate remains at most 150,994,944.
Reservation first CAS-claims the empty per-domain active/successor slot, then a
checked CAS loop charges that pair's exact serialized bytes before allocation.
Failure rolls back the still-unpublished slot. A third pair for one domain or
the first aggregate byte over the process cap returns
`E_SURFACE_PROCESS_LIMIT` before allocation; it never waits, evicts an active
or prepared plan, chooses a victim or rejects a fitting pair merely because a
different domain owns bytes. Releasing a pair checked-subtracts its exact
charge. After frame commit, prepared-successor promotion preserves its existing
charge while the old active pair is released; published front pixels retain no
plan bytes.
At most four domains may hold the full scratch budget and at most four may hold
the full cache budget; lighter domains consume exact charged bytes. One
coordinator-owned reservation transaction validates both limits, increments
the parent counter and then the child counter, and on failure rolls back the
child before the parent without any Host/GPU call. The fifth full-scratch
reservation and every byte over a class cap return `E_SURFACE_PROCESS_LIMIT`
before mutation.

The A11 performance campaign uses exactly one Surface-kind Kernel
`ExecDomain` and one window while the fixed Memory rows remain eagerly ACTIVE,
and starts with empty caches. Its 768 MiB steady/1 GiB peak whole-cgroup caps
and 40/64 MiB paired-baseline incremental caps are not a multi-domain capacity
promise. Separate maximum-capacity evidence exercises 14
logical domains under the global governor and proves deterministic admission
and rejection without applying the one-domain latency/RSS claim.

### 6.1 Memory ownership and lazy Kernel domains

The phrase "Surface domain" has two disjoint physical meanings. A
`MemoryDomainBindingV1` is the two-qword memrt allocation identity. An
`ExecDomain` is a Kernel scheduling handle. Equal numeric bits are never an
alias and cannot cross either ABI. Surface uses one process-global Memory pair
and two per-privacy-row Memory pairs:

- `RuntimeDomainOwnerSlotV1` handle 2 owns the process-global
  `SurfaceRuntimeRootV1`, the fixed owner and execution-map arenas, privacy
  registry, global governors and control metadata. This pair cannot allocate a
  per-domain plan, cache, scratch object or text object.
- The selected row's `SURFACE_RENDER` pair owns its immutable plan storage,
  cache storage, lane scratch/output mappings and other CPU render state. Its
  fixed memrt budget is 176,160,768 bytes: 144 MiB for the active plus prepared
  Raster/GPU plan pairs, 16 MiB cache and 8 MiB scratch.
- The same row's independent `SURFACE_TEXT` pair owns the text contract's
  allocator-backed state. Its fixed memrt budget is 100,663,296 bytes. Text
  transport copies held outside memrt are still charged by the text governor,
  but are not falsely charged as memrt allocations.

The 268,435,456-byte handle-2 budget and the two row budgets are independent
direct-owner budgets. Child bytes are not charged again to handle 2. Host
mappings and GPU device allocations remain under their exact Surface external
governors; only their trusted runtime metadata uses the handle-2 pair.

Bootstrap is eager and all-or-nothing. After the typed-owner `RUNTIME` entry is
bound, the Surface root creates Runtime owner handle 2 with a generation equal
to `SurfaceRuntimeRootV1.generation`, opens and stores its `EXTERNAL` pair, and
publishes that Runtime row ACTIVE. It then maps one 14-row
`SurfaceDomainOwnerSlotV1` arena, binds the `SURFACE_RENDER` and
`SURFACE_TEXT` typed-owner entries to that same arena, and processes ordinals
zero through thirteen. For each ordinal it initializes one nonzero row
generation and the fixed Surface registry identity, enters OPENING, opens and
stores RENDER, then opens and stores TEXT, then release-publishes ACTIVE. The
row generation never advances and the row is never reused in v1. All 14 rows
and all 28 pairs must be ACTIVE before authenticated Host-session or window
publication or a Surface `ExecDomain` open.

Bootstrap failure closes a stored TEXT pair first, then a stored RENDER pair,
then prior rows in descending ordinal with the same TEXT-before-RENDER order.
Every touched row becomes RETIRED. The Runtime handle-2 pair closes last.
Typed-owner directory entries and their arenas remain mapped until memrt root
teardown, because a failed bootstrap cannot unbind an ACTIVE directory entry.
The same Surface root generation is not retried and no Host session or window
is published.

Kernel domains are deliberately lazy. The root owns exactly fourteen
zero-initialized 128-byte `SurfaceExecDomainMapV1` rows. The row index is the
Surface owner ordinal; EMPTY requires every tuple and reserved byte to be zero.
The first authenticated render use resolves its privacy descriptor to exactly
one registry ordinal and full-CASes EMPTY to OPENING. It then validates the
ACTIVE owner row, owner handle `ordinal + 1`, independent owner generation,
registry handle one, registry generation and privacy digest. It calls
`__tetra_exec_v1_domain_open` with the closed Surface config and publishes only
this tuple:

```text
{ ExecDomain handle,
  SurfaceRuntimeRootV1 generation,
  SurfaceDomainOwnerSlotV1 owner handle,
  SurfaceDomainOwnerSlotV1 owner generation,
  PrivacyDescriptorV1 digest }
```

The mapping contains no RENDER pair, TEXT pair, caller pair, pointer or copied
owner state. `ExecDomainConfigV1.owner_generation`, the map root generation,
the handle-2 Runtime row generation and every Surface owner row's registry
generation all equal the exact `SurfaceRuntimeRootV1.generation`. The owner-row
generation is a different identity dimension and the map's owner generation
must equal it. Even if their integer values happen to match, substituting root
generation for owner generation is `ABI_MISMATCH` before publication.

A non-OK Kernel open must leave its zero-initialized output zero and restores
the zero tuple to EMPTY. After an OK open, the coordinator validates the
nonzero handle; if a later local invariant fails, that authenticated handle is
closed before the tuple is zeroed. An ACTIVE map stays ACTIVE until ordered
shutdown; window destruction does not close or recycle it, so v1 has no
ExecDomain-map ABA. A concurrent same-row open observes OPENING and returns
BUSY; it never creates a second domain.

The Surface private boundary never accepts a caller Memory pair. A language
wrapper may need the caller binding to evaluate caller-owned arguments, but it
does not forward, persist, compare or use it after entering Surface. Before
each memrt operation the coordinator validates and resolves the authoritative
same-ordinal RENDER pair and may place that pair only in the stack-local hidden
CallABI v3 slots for that one call. `SurfaceBatchJobV1`, lane views,
completions and execution-map rows contain no Memory pair. Generated lane
programs have no memrt provider edge in their sealed link call graph, receive
no hidden Memory binding or `fs:24` domain, and perform no allocation, free,
move, cache growth or other memrt operation.

For A11 latency/RSS evidence, all 28 eager Memory pairs already exist, while
exactly one previously EMPTY execution-map row is opened as exactly one
Surface-kind Kernel `ExecDomain`; the other thirteen map rows remain EMPTY and
exactly one window exists. This is the one-domain claim. The separate
14-domain capacity campaign opens one Surface-kind `ExecDomain` for each row
and makes no latency/RSS claim.

## 7. Concurrency and lifecycle

Every prepared plan binds the nonwrapping Kernel `topology_generation`, exact
`P_live` and derived `lane_count`. All bound workers exist before Kernel READY;
after READY a missing worker is process-fatal Kernel corruption rather than a
recoverable frame cancellation, lane reduction, replacement or plan mutation.

Kernel scheduling reserves lane zero for physical worker ID 1. Before ticket
publication, the Kernel deterministically assigns every helper from the
generation's immutable topology in ascending physical-worker order and writes
the exact `required_worker_id` in each `SurfaceLaneViewV1`. Dispatch full-CASes
the matching completion `INIT -> RUNNING`, recording the same worker ID and
continuation epoch. Resumption requires all three values to match. Substitution,
one lane executing on two workers or a worker executing two live lane records
is authenticated corruption and calls `exit_group(70)`. Helper count is
`lanes-1`. Each usable lane mapping is rounded to 4,096 bytes
and has one 4,096-byte `PROT_NONE` guard page on both sides. Four lanes use
exactly 32,768 virtual guard bytes; usable rounded bytes remain inside the
8,388,608-byte scratch cap. Guard pages are not committed scratch bytes. A
worker consumes only a closed generated
entry ID and receives immutable read ranges plus its output-scratch base/length,
never the framebuffer or an adjacent-lane pointer. After acquire-join,
coordinator checks generation, completion and exact written length,
then copies only the declared destination length and applies ordered cache and
counter commits.

Generated entries cannot forge pointers and all address arithmetic is checked
against supplied views. A checked invalid, overlapping or stale span fails
before a store and is a recoverable typed generation failure. An actual base-1,
end, overflow or adjacent-lane `PROT_NONE` fault is process-fatal and is tested
only in an isolated child. Its parent proves the expected child death and that
the old front buffer, cache and sentinel mappings are unchanged. Execution
never attempts to recover from `SIGSEGV`. Post-write sentinels alone are not an
accepted confinement mechanism.

Each domain admits one executing active generation and at most one prepared
successor. Prepare changes lane zero from FREE to RESERVED_COORDINATOR and
helper lanes from FREE to PENDING. Submit from any CPU worker publishes the
bounded `SurfaceBatchJobV1` Kernel ticket; Kernel lane state and ticket state are
the sole scheduling records. The domain owns exactly one stable
`SurfaceCoordinatorContinuationV1` per live batch. It is a continuation record,
not a scheduler, queue, stack or thread. Its atomic `control` combines state and
a nonzero nonwrapping 48-bit epoch; every transition CASes the complete word. A
main caller parks there from its scheduler stack; an Actor caller first
publishes its Actor handoff and then references the same `{generation, epoch}`.
The coordinator initializes the record while the exact control is IDLE and
release-CASes IDLE to PARKED only after the handoff is visible. Only after that
publication may Kernel make lane zero runnable.

Continuation lifecycle is `IDLE -> PARKED -> READY -> RESUMING -> CLOSED`.
Cancellation from PARKED full-CASes the same epoch to transient CANCELING and
then release-closes the cancel state; cancellation observed in READY or RESUMING
closes only that cancel state. There is no terminal CANCELED continuation that
bypasses join. A cancel before execution full-CASes every
RESERVED_COORDINATOR or PENDING lane to terminal CANCELED exactly once; a
running lane observes cancellation at its next slice boundary and publishes the
same terminal completion. Each lane increments `terminal_lanes` exactly once
after its terminal completion release-store. The unique increment reaching
`expected_lanes` release-CASes the exact PARKED or CANCELING control to READY
and wakes physical worker 1 exactly once. Any other state or epoch is
authenticated corruption. Only worker 1 may acquire-CAS same-epoch READY to
RESUMING, perform the single nonblocking `join(ticket, deadline_ns=0)`, validate
that every lane is terminal and then copy/commit or complete cancellation
cleanup before release-CASing RESUMING to CLOSED. A
running lane checks cancellation at every generated slice boundary. A slice performs at most
1,024 device pixels and at most 4,096 Machine-IR instructions, preserves its
immutable cursor and requeues itself at the same bounded priority as one
dispatch unit. Completion release-stores DONE. The last terminal lane publishes
the Kernel-owned Surface control predicate. The owning runtime resumes through
its existing scheduler handoff, acquire-observes all terminal lane states and
makes exactly one terminal `join(ticket, deadline_ns=0)` call before
copy/commit or cancellation. It never calls join before completion and never
waits a futex while runnable CPU work exists. With `P_live=1`, Kernel executes
lane zero as one normal bounded dispatch unit and completes the same ticket;
inline recursion and a blocking join remain forbidden. Helper-origin submit,
coordinator already busy and cancel-before-lane-zero all use this same state
machine without inline or recursive dispatch.

No producer, lane, wake record, Host descriptor or frame lease may reference a
CLOSED continuation. While the exact old-epoch control remains CLOSED, worker 1
zeroes generation, expected/terminal lane counts, domain/ticket handles,
batch/pass IDs, plan digest, frame-lease handle and result fields;
`join_owner_worker_id` remains one and all reserved bytes remain zero. It then
release-CASes `CLOSED(epoch)` to `IDLE(epoch+1)`. A future publisher
acquire-validates that new full control before initializing the next batch. A
stale wake or cancel carrying the old generation/epoch therefore cannot win an
ABA CAS or observe newly initialized fields. Epoch exhaustion release-CASes
CLOSED to terminal RETIRED and retires the domain instead of reusing the record.

Present, cancel, unmap, plan reuse, window destruction and shutdown occur only
after the exact join for every submitted batch. There is no pass-terminal
runtime barrier: the immutable pass DAG is validated proof input to each fused
tile closure. Shutdown first release-closes Surface, window, text and new-map
admission; cancels and joins every live batch; terminalizes readers, Host
transfers and leases; and destroys each GPU/window resource exactly once. At
Kernel shutdown stage 8, ACTIVE execution-map rows close in descending ordinal
after their ticket counts reach zero and their tuples are zeroed to CLOSED.
At memrt shutdown stage 11, owner rows 13 through 0 enter CLOSING and close and
clear TEXT before RENDER, then become RETIRED. Runtime handle 2 closes only
after every row; directory quiescence and owner-arena unmap are last. Normal
frame failure rolls back only its unpublished plan/cache/scratch/lease state;
it never closes the process-lifetime Memory row. A failure after acquire
cancels the generation and does not present partial pixels. Workers and lane
counts are never replaced or reduced after plan construction.

## 8. Host and GPU limits

The former fd4 ticket/fd5-only launch and environment-path discovery contract is
`REJECTED_HISTORICAL_NONAUTHORITY`. It must not be implemented, translated, or
accepted by a validator. The normative successor is
`surface_host_capability_bootstrap_v1.md` plus
`native_toolchain_capsule_v2.md`: fd3 is the authenticated adoption channel;
fd5 is Host; fd6 is `HostObjectClosureManifestV1`; fds 64..63+N are the five to
128 sealed loader/DSO rows; and the literal interpreter is
`/proc/self/fd/64`. Closure descriptors survive exec read-only without
`FD_CLOEXEC`, have no writable aliases, and are closed after authenticated
mapping, leaving exactly fds 0..3 before Host entry.

The env vector is exactly `LC_ALL=C`, `LANG=C`, `TZ=UTC`, 23 NUL-concatenated
bytes with SHA-256
`6692f19faf8d2639fdcb04962fc904ea1ab30d55e474f2f3de8540be935ae44c`.
`XDG_*`, `WAYLAND_*`, `DISPLAY`, `DBUS_*`, `LD_*`, `PATH`, `HOME`, Mesa/Intel/
Vulkan debug/cache variables, TCP discovery, and every unrecognized key reject.
Wayland, AT-SPI, the preconnected DRM-broker channel at Host fd196, font,
locale, and A11 bytes arrive only through fd3 adoption. The actual render fd is
owned only by the separately attested broker at its fd196. RTLD first installs
no-rule Landlock F1 for every
filesystem right except `RESOLVE_UNIX`. Raw Host creates only active thread
rows 1..8 as gated trampolines, connects the two exact peers, verifies
`SO_PEERPIDFD` plus `PIDFD_GET_INFO` mask 7 against sealed no-reexec launch
receipts, closes fd4/fd5, installs no-rule `RESOLVE_UNIX` F2, then TSYNC H3.
Only then may deferred initialization and thread work begin. Rows 9..63 kill
even before H3. Host lifecycle is `ABSENT -> SPAWNING -> AUTHENTICATING ->
READY -> DRAINING -> DEAD`; v1 has no edge from DEAD. Its supervisor pidfd is
registered and reaped once. Death after READY terminally completes every
pending descriptor once and makes Surface a permanent typed failure.

Host cannot create child processes. The exact eight manifested driver/Host
threads are joined in reverse order. Host ioctl always kills. Its source-built
ANV patch sends only pointer-free, generation/sequence/deadline-bound packets
and sealed blobs to memory-safe `SurfaceDrmBrokerV1`. The broker copies and
validates every field into private UAPI structs, owns the real render fd,
IOMMU context/VM, kernel handles and syncobjs, and returns only typed handles
plus bounded dma-buf/sync-file roles. Broker crash invalidates the complete
Host generation; direct ioctl, USER_NOTIF continuation, pointer-bearing packet
or raw render-fd transfer has no fallback.

The broker arena is exactly 33554432 bytes with partition starts 0, 4096,
69632, 8458240, 25235456 and 29429760. It contains one 65536-byte packet, one
8388608-byte sealed blob, one 16777216-byte command slot, 64 response slots,
1024 pending transcript rows and fixed handle/fd/poll state. One input fd may
be the blob and the second may be one sync-file or absent. Packet/blob storage
is scrubbed before another ingress read.

After authentication, the deadline must satisfy checked
`now+100000 <= deadline <= now+16666667`. A tick samples time once and expires
due sequences before work classes; CANCEL never changes its target deadline.
On fatal transition the broker closes channel fd3 exactly once, parses no
post-DEAD packet, lets the kernel close queued `SCM_RIGHTS`, closes the live fd
registry and render fd196, and makes Host EOF terminal for the generation.

Linux and Web Host share these upper bounds:

- four windows;
- two frame buffers per window;
- 64 pending events and 64 resources per window;
- 16 MiB resource bytes per window;
- 64 MiB per mapping, 128 MiB for both frame mappings of one window and
  256 MiB aggregate process Host mappings;
- exactly 23 environment bytes and three rows;
- 4 KiB control wire message;
- 1 MiB clipboard and accessibility payload;
- 64 KiB settings.

Zero-byte resources still consume one resource-count slot. Adjacent unread
pointer motion for the same window and pointer ID may replace its predecessor.
No other event may be overwritten. If nondroppable event 65 arrives while the
queue is full, that window enters `EVENT_OVERFLOW`; the arriving event is
rejected and no queued event is replaced. `wait_events` reports
`E_SURFACE_EVENT_OVERFLOW` until destruction. One
`drain_events(window, observed_epoch)` is legal only with no live frame lease;
it returns the complete pre-overflow 64-event FIFO exactly once and clears it,
but the window remains terminally overflowed. A second drain, epoch mismatch,
create, present, settings mutation or input injection rejects. Destroy is the
only state transition and returns no additional events. Host handles use a slot
plus nonzero nonwrapping epoch. An exhausted slot is retired permanently.

Each separate GPU plan is at most 8 MiB, with at most 448 buffer records, 4,096
bindings and 1,024 operations. It has one to four submissions and exactly one
`FINAL_READBACK` operation for each enabled backend. Tetra is the sole semantic
decoder and both Vulkan and WebGPU consume the same digest-bound canonical
micro-operation registry. Geometry and transforms are normalized Tetra-side
with checked i64 arithmetic; device execution uses only proven-bounded i32/u32
integer arithmetic and canonical packed BGRA8. One invocation owns one pixel.
Only embedded shader IDs and digests are accepted. Plan-supplied SPIR-V/WGSL,
float, fast-math, FMA, derivatives, subgroup operations, MSAA, blending,
filtered sampling, samplers and DRAW are forbidden. The closed GPU op set is
UPLOAD, CLEAR_BUFFER, DISPATCH_COMPUTE, BARRIER, COPY_BUFFER and READBACK. Host
never receives or decodes a DisplayList.

Across the process there are at most 448 plan-addressable GPU buffers, 32
embedded shader IDs, 4,096 binding entries, 16 in-flight submissions and 256
MiB combined GPU allocations. One device has at most four in-flight
submissions. All size/count products use checked u64 arithmetic and reserve the
process governor before object creation. The first limit+1 request returns
`E_SURFACE_GPU_LIMIT`; it cannot trigger CPU fallback and claim the GPU row.

Device loss or OOM produces typed application failure. Recovery may create a
fresh unpublished CPU buffer, but the GPU evidence row remains failed. A
partially rendered GPU buffer is never presented. Last-window destruction first
blocks new GPU submissions, joins or cancels every submitted operation,
destroys all per-window surfaces and resources, unconfigures the context and
then destroys the device exactly once. A later first-window creation may
construct a new device only from state `NO_DEVICE`, after repeating adapter,
registry, driver and privacy preflight; it receives a fresh nonwrapping device
generation and cannot reuse any old handle, cache entry or in-flight count.
Device loss instead selects terminal `LOST`, drains and destroys resources but
has no edge to `NO_DEVICE` or READY in the process. Preflight failure leaves
`NO_DEVICE` and returns the typed failure without a CPU fallback carrying a GPU
claim. Device generation exhaustion selects terminal RETIRED.

CPU presentation uses one generation-tagged `SurfaceFrameLeaseV1`, while the
Kernel owns the corresponding `TransientDataFdLeaseV1`. Raw fd numbers never
enter the Surface record, a reactor descriptor/completion or generated Tetra
code. FREE has flags and `transient_data_fd_lease_handle` zero. Worker 1 reserves
the frame count/mapped-byte/fd credits, asks the Kernel to create one FRAME
transient lease and writable mapping, stores only its opaque handle and pointer,
then release-CASes FREE to BUILDING with
`WRITE_MAPPING_OWNED|SCRUB_REQUIRED` (`3`). Other workers never receive either.

While BUILDING is writable, worker 1 copies validated spans, rehashes the exact
pixel extent and authorizes the exact privacy descriptor/policy epoch for
`local.display`. It CASes BUILDING 3 to SEALING 3, removes every writable alias,
unmaps the final mapping and clears the pointer. The Kernel verifies exact
length/digests and `F_SEAL_WRITE|F_SEAL_GROW|F_SEAL_SHRINK|F_SEAL_SEAL`, then
release-publishes both Kernel SEALED and Surface SEALED 0. A pre-seal failure
selects CANCELED 3; worker 1 overwrites the complete mapping, verifies zero,
unmaps and selects CANCELED 0 before Kernel close. A post-seal failure is
CANCELED 0 and makes no false scrub claim.

The coordinator builds one authenticated frame packet with `HAS_FD` and asks
the Kernel to prepare HOST_IPC_WRITE with exact session, packet profile,
transient handle, frame lease handle, subtype, size, content and privacy
digests. Kernel prepare CASes transient SEALED to SEND_RESERVED; only then does
worker 1 CAS Surface SEALED 0 to IN_FLIGHT `TRANSFER_CLAIMED` (4) and submit.
Pre-submit cancellation rolls Kernel SEND_RESERVED back to SEALED and selects
Surface CANCELED. Reactor claim CASes SEND_RESERVED to SEND_ENTERED and performs
one `sendmsg(MSG_DONTWAIT|MSG_NOSIGNAL)` with one SCM_RIGHTS cmsg. No safe point,
retry, resend or EAGAIN rearm exists after SEND_ENTERED.

A negative syscall return proves no transfer, closes the local fd and returns
NOT_TRANSFERRED; worker 1 selects CANCELED 0. Exact full-packet success closes
the local fd and returns TRANSFERRED_REMOTE_OWNED; worker 1 CASes IN_FLIGHT 4 to
IN_FLIGHT `REMOTE_OWNED` (8). An impossible positive short returns
OWNERSHIP_UNCERTAIN and also selects 8, but immediately terminates the Host.
Host validates exact lease/window/frame generations, content/privacy digests
and complete seals, maps read-only, presents once, unmaps and closes before one
authenticated ACK. Only that ACK may move exact IN_FLIGHT 8 to ACKED 0.

ACK loss, cancellation after claim and deadline never retry, re-present or
recycle. They terminate the Host; pidfd death and reap prove every remote fd and
mapping gone before IN_FLIGHT 8 becomes terminal DEAD 0. ACKED and resource-empty
CANCELED require Kernel transient CLOSED, release each charge once, clear every
field and publish FREE at generation+1. Exhaustion publishes DEAD|RETIRED 16.
GPU data uses the distinct GPU subtype with the same Kernel one-send state
machine. Control packets never contain arbitrary pointers or shader bytes.

`SurfaceCompletionV1.status` stores numeric `SurfaceStatusV1`; Kernel join maps
it through the frozen `SurfaceToExecStatusV1` row. `diagnostic_id` stores the
exact `0x53560001..0x53560015` identity and is zero only for success. Malformed
source/layout and source-digest failures use `INVALID(15) ->
INVALID_ARGUMENT(1)`. Capacity, depth, scratch, process, overflow and GPU OOM
use their named Surface status and map to `RESOURCE_EXHAUSTED(4)`. Host death
and device loss map to `WORKER_FAILED(8)`. Frame seal failure is
`OS_ERROR(16) -> OS_ERROR(9)` with a positive errno in `detail`. Frame or Web
Host authentication is `ABI_MISMATCH(9) -> ABI_MISMATCH(10)`. Stale,
cancellation, deadline, unsupported and authenticated corruption map to Kernel
values 3, 5, 6, 12 and 11. Privacy policy refusal is
`PRIVACY_DENIED(8) -> DOMAIN_CLOSED(7)`. No prose-only error name is legal.

## 9. Canonical output tolerance

CPU, Vulkan and WebGPU canonical runs use identical dimensions, DPR, pixel
format, color space and premultiplication. Differing byte count is zero and
maximum channel delta is zero. There is no numeric epsilon.

Automated golden/oracle plus invariants are the promotion gate. Human or AI
visual observation may be attached as non-promoting context but cannot replace
or block the exact machine result.

## 10. A11 environment `A11-LT1-N100-v1`

The immutable input lock is
`docs/contracts/surface/a11-environment-profile.v1.json`, whose self-zero
SHA-256 is
`2895209ad9f8df564be1236bd3306a03c8f465ab944ac4c9bcd9c5ecd14a2309`.
It freezes every package, runtime-file locator, dataset, action trace,
calibration fixture, ordered Chrome argument, dynamic substitution rule,
environment key, cgroup value and physical evidence-schema field. A measured
environment profile records the observed machine values required by that lock;
it cannot add, omit or select an input.

Hardware is dedicated Intel N100, four cores/four threads, 16 GiB DDR4-3200
single-channel, integrated Intel UHD only, discrete GPU disabled and one NUMA
node. CPU governor is performance, turbo disabled, no thermal-throttle
transition and maximum package temperature 80 C.

Provisioning source is `ubuntu-24.04.4-live-server-amd64.iso`, SHA-256
`e907d92eeec9df64163a7e454cbc8d7755e8ddc7ed42f99dbc80c40f1a138433`.
Kernel package is `linux-image-6.8.0-100-generic` version `6.8.0-100.100`.
Weston is `13.0.0-4build3`; Mesa is
`25.2.8-0ubuntu0.24.04.2`, libdrm is
`2.4.125-1ubuntu0.1~24.04.2`, the Vulkan loader is
`1.3.275.0-1build1` and the sole font package is DejaVu `2.37-8`. The lock
contains exact archive/runtime hashes for the Intel Vulkan ICD and font.
`lvp`, `hasvk`, SwiftShader, another font and a software adapter reject.

cgroup v2 uses all four CPUs, `cpu.max=max 100000`, memory max/high
4,294,967,296, swap max zero and pids max 512. Page size is 4 KiB. Swap is
disabled. One pinned nested Weston/Wayland compositor uses the real iGPU.
Network is disabled after provisioning. Background non-harness CPU is at most
one percent aggregate over 60 seconds. Monotonic clock resolution is at most
100 microseconds.

Performance viewport is 1280x800 DPR1. DPR2 belongs to correctness/scratch
matrix. Locale is `C.UTF-8`, UI locale `uk-UA` and timezone `UTC`.

External application pins are:

- Chrome for Testing 148.0.7778.97, revision 1610480, Linux-x64 archive
  SHA-256 `8a760543807c67d3836d530cc4bc2e39c93e217f1629ec6ea311415fdfa21a75`;
- Electron 42.1.0 Linux-x64 archive SHA-256
  `882047343a9e203c6cfc5d39b166ea9e025dd256943e0d3711f86725ad0e3bd9`;
- Electron embedded Chromium 148.0.7778.97;
- Orca 50.2 source archive SHA-256
  `0714421cde8ec4baf47f18e4b4a12b4e5c4a3cfe3b161569e070fe037713fd04`.

The five golden scene files, flagship Tetra source, ten-step action trace and
calibration fixture are exact versioned inputs with byte counts and SHA-256 in
the lock. Chrome argv is the exact ordered 23-token array there; only the locked
executable, fresh per-attempt profile directory and prebound loopback port are
substituted under the recorded rules. Extra, missing or reordered arguments,
runtime file, font, input or wildcard fail preflight. The producer records exact
BIOS, microcode, DIMM, CPU/GPU PCI, executable, Weston and remaining locked-file
digests. The preflight also seals adapter/device identity, backend, format,
features, limits and software-renderer detection. A failed or missing preflight
invalidates W09 and the A11 GPU row.

## 11. Calibration

Exactly 21 isolated reference runs are recorded. This is the Surface-specific
override of TD-012's ten-run general CPU/memory calibration; it is not an
implementer-selectable count. Population CV is population
standard deviation divided by arithmetic mean and must be at most 0.03.
Median/reference ratio is within 0.95..1.05. Mean must be positive. Equality at
either threshold passes. Any throttle transition, temperature over 80 C or
calibration miss invalidates the environment and cannot be waived.

The immutable fixture is
`docs/contracts/surface/a11-calibration-fixture.v1.json`, 1,024 bytes, SHA-256
`3b7fd9141d8f1b08afd7b8a866b6ffe494ea7c1d5a669e5171a03250992a0fb2`.
It fills and hashes exactly 16,777,216 bytes, validates expected digest
`789ae1e03031156ab4fb0c19892b9197f8097298f66876e59cf1a63dc6cc0db2`
and uses absolute `CLOCK_MONOTONIC` sleep to the 100,000,000 ns boundary.
The reference median is exactly 100,000,000 ns; it is not generated by the
candidate. Wrong affinity, digest or deadline fails the run.

## 12. Surface measurements

After exactly three discarded warmups, run exactly 30 measured headed Chromium
attempts. Any missing, malformed, escaped-cgroup or invalid attempt fails the
entire row without replacement. Nearest-rank p95 is sorted sample 29.

The cold interval begins at the harness monotonic launch boundary and ends at
matching compositor feedback. The warm interval begins at the post-READY
canonical action receipt and ends at matching generation feedback. Visible
input latency begins at the injected input timestamp and ends at matching
presentation feedback; both timestamps use the same `CLOCK_MONOTONIC` domain.
Build and raster samples are valid only when their MET2 record names the exact
presented generation.

- cold meaningful p95: at most 150 ms;
- first-frame/warm p95: at most 80 ms;
- visible input-to-present p95: at most 20 ms;
- build and raster warm p95: each at most 8 ms;
- steady cgroup-v2 `memory.current` p95 for the whole isolated candidate tree:
  at most 768 MiB;
- peak cgroup-v2 `memory.current` p95 for that whole tree: at most 1 GiB;
- paired blank-browser-baseline incremental steady p95: at most 40 MiB;
- paired blank-browser-baseline incremental peak p95: at most 64 MiB;
- idle CPU: at most 0.003 of one core and zero redraws.

Steady RSS is nearest-rank p50 of exactly 600 `memory.current` samples after a
ten-second warmup. Peak RSS is the fresh-cgroup `memory.peak`, not a sampled
maximum. Idle has a ten-second warmup and 60-second measurement; its value is
`delta(cpu.stat usage_usec) / 60000000`, and redraw count must remain zero.

Soak is exactly 1,800 seconds with one-second samples and no gap over five
seconds. Compare nearest-rank median RSS in `[300,600)` seconds with
`[1500,1800)` seconds; each window has exactly 300 samples and growth is at
most 2 MiB.

## 13. Electron paired comparison

Each measured candidate and comparator attempt has a matched blank-browser run
with the same binary, profile, cgroup and order policy. Execute exactly 30
candidate and 30 Electron process-isolated runs after their three warmups. Odd
pairs run candidate then Electron; even pairs reverse order, and blank/app order
also alternates. Cache policy, cgroup, action trace and inputs are identical.
Process-tree accounting uses cgroup-v2 `memory.current` and includes Host and
GPU children. Incremental memory is `max(0, app - matched_blank)` for the same
statistic; whole-tree caps above remain independent fail-closed guards.

Candidate-to-Electron ratios use exact rational arithmetic per pair and the
nearest-rank p50 of exactly 30 ratios, with no floating-point conversion or
outlier removal. Paired-baseline incremental steady and peak bytes are each at
most 0.40, and idle CPU is at most 0.50. Electron uses default real-GPU
settings; software or disabled GPU is forbidden. Final compressed archive
comparison belongs exclusively to roadmap task V1-123 after the publish
candidate exists. That task reads exact file lengths without recompression and
proves `candidate_bytes * 4 <= electron_bytes` with checked integer arithmetic.

## 14. Evidence schemas and commands

Checked schemas are `tetra.surface.environment-profile.v1`,
`tetra.surface.raw-trace-manifest.v1`, `tetra.surface.web-latency.v1`,
`tetra.surface.soak.v1`, `tetra.surface.pairs.v2` and
`tetra.surface.comparison.v1`. Their complete required physical field lists are
frozen under `evidence_schemas` in the A11 input lock. Generated schema files
must set `additionalProperties=false`, require every named field, reject
duplicate keys, use integers or exact rational pairs for measurements, apply
RFC 8785 canonicalization and use an exact self-zero SHA-256. Producer pass
fields are informational; independent validators recompute every metric.

Canonical command shapes:

```text
go run ./tools/cmd/perf-env-capture
  --profile docs/contracts/surface/a11-environment-profile.v1.json
  --calibration-runs 21 --out ${FRESH_ROOT}/environment-profile.json
```

```text
go run ./tools/cmd/surface2-performance --mode web-latency
  --candidate ${CANDIDATE} --profile ${SEALED_PROFILE}
  --warmups 3 --runs 30 --raw-dir ${FRESH_RAW} --out ${FRESH_REPORT}
```

```text
go run ./tools/cmd/surface2-performance --mode soak
  --candidate ${CANDIDATE} --profile ${SEALED_PROFILE}
  --duration 1800s --interval 1s --raw-dir ${FRESH_RAW} --out ${FRESH_REPORT}
```

```text
go run ./tools/cmd/surface2-performance --mode comparison
  --candidate ${CANDIDATE} --comparator ${ELECTRON}
  --profile ${SEALED_PROFILE} --warmups 3 --pairs 30
  --pair-order alternating --raw-dir ${FRESH_RAW} --out ${FRESH_REPORT}
```

`${FRESH_ROOT}`, `${FRESH_RAW}` and `${FRESH_REPORT}` are newly created empty
paths inside the exclusive capability lease. `${CANDIDATE}`, `${ELECTRON}` and
`${SEALED_PROFILE}` are exact digests from the same clean campaign root.

## 15. Negative tests

Required ABI and serialized-plan negatives are:

- mutate each header/record field, zero padding, reserved byte, self-digest,
  source-contract digest, source-content digest or descriptor digest; use a
  stale/mixed digest, overflowed offset/product or noncanonical gap;
- give the Raster plan anything other than exactly ten ordered section kinds
  1..10, or the GPU plan anything other than exactly four ordered kinds 11..14;
  vary a record size/alignment, overlap sections, mismatch counts, violate the
  43,008,896/272,896 fixed-byte equations or exceed either independent cap;
- inject a pass/entry mismatch, cycle, unsorted edge, pass-owned batch range,
  gapped/overlapping node or commit partition, wrong `first_edge`, node in two
  batches/lanes, mismatched batch privacy, missing final flag, incomplete fused
  predecessor closure, global pass barrier or transient cross-lane edge;
- use an out-of-span row envelope, overlapping lane output, invalid halo,
  forbidden space/access/owner tuple, stale generation or frame-destination
  pointer in a lane view. Concurrent affine, opacity, shadow, path, glyph and
  image sentinels plus scratch-lifetime aliasing must remain unchanged.

Required dispatch, concurrency and completion negatives are:

- publish a Host, window or `ExecDomain` while any eager owner row or either
  row pair is not ACTIVE; swap Runtime handle 2, RENDER and TEXT pairs; use the
  caller pair; copy a Memory pair into an execution-map/job/lane record; issue
  a lane memrt call; substitute root generation for owner-row generation;
  change owner handle/generation or privacy digest after Kernel open; create a
  second `ExecDomain` for one ordinal; close it on window destruction; or leave
  a handle/pair live at each bootstrap, open, rollback and shutdown cut point;
- unknown Surface registry entry or descriptor digest before nested-pointer
  access; job/header domain, generation, topology, entry, pass, batch, lane,
  byte-count, plan digest, input digest or lane-view digest substitution;
- nested writable overlap, mutable plan/view bytes, worker-ID substitution,
  helper-origin lane-zero execution, one lane executing on two workers, one
  worker executing two live lanes, stale continuation generation or epoch,
  partial-word continuation CAS, simultaneous second executing batch, third
  Raster/GPU pair in one domain or post-READY lane reduction;
- lost, spurious or interrupted continuation wake, coordinator-busy cancellation,
  cancel-generation substitution, cancel before lane zero, stale cancel, a
  CLOSED-to-IDLE reuse race, old-epoch wake or cancel after new-generation
  fields are initialized, terminal continuation that bypasses READY,
  last-lane CAS loss from CANCELING, double terminal count, epoch exhaustion
  without RETIRED, a second join or a missing join; P=1 submit from worker one with no helper,
  immediate blocking join, inline recursion and coordinator futex sleep while
  lane zero or CONTROL_COMPLETION is runnable;
- nonmonotonic/out-of-range completion cursor, more than 1,024 device pixels or
  4,096 Machine-IR instructions in one slice, state/status/flag mismatch,
  digest-valid failure, short/long write or completion record alias;
- recoverable pre-store span failure and isolated-child base-minus-one, end,
  overflow and adjacent-lane guard faults. The child must die by the default
  fatal signal; the parent must prove old front/cache/sentinels unchanged.

Required commit/cache negatives are copy before a successful batch join;
cache/counter mutation before every plan batch joins; cache snapshot ABA;
wrong entry privacy, slot generation, accounted bytes, payload offset, complete
snapshot digest or nested-input digest; wrong deterministic LRU tie-break;
invalid slot-plus-one; lane-side
insert/touch/evict; per-class, aggregate, entry-byte, 8,388,608 scratch and
process scratch/cache/plan caps at exact limit and limit+1; failed final batch
with unchanged old front/cache; the 67,108,864-byte Raster cap and cap+1; the
8,388,608-byte GPU cap and cap+1; the exact 150,994,944-byte process-plan cap
and cap+1; a third Raster/GPU pair in one domain, false rejection of fitting
pairs owned by different domains, charge leak or double subtraction during
successor promotion/release, fifteenth domain and fifth full-scratch domain;
malformed section/payload
boundaries, source-contract/content substitution and an invalid node source or
clip range; and generation or handle exhaustion.

Required separate-GPU-plan negatives are source Raster plan/content/privacy
substitution; wrong GPU self-digest or canonical registry/semantic shader
digest; resource, binding, operation or immutable blob out of range; empty or
gapped submission index, reordered operation, duplicate `(op, slot)` binding;
unknown backend/resource/
usage/format/op or shader ID; plan-supplied SPIR-V/WGSL, float, fast-math,
FMA, derivative, subgroup, sampler, blend, MSAA or DRAW; absent or multiple
`FINAL_READBACK` operations; 449th buffer record, 4,097th binding, 1,025th
operation, 33rd shader ID, 17th process submission or fifth device submission.
GPU device loss, OOM, partial present, hidden CPU fallback and any Host
DisplayList decode fail the GPU row while preserving the old front buffer.

Required Host/evidence positives include DPR2 2048x2048, whose checked device
extent is exactly 4096x4096, with multi-batch order and maximum
blur/depth-eight golden. Negatives include ninth nested layer,
stale/double/cross-window lease, every unlisted FrameLease state/flag pair,
foreign control mutation, mapping-pointer/WRITE_MAPPING_OWNED disagreement,
raw fd in Surface or reactor ABI, transient handle/subtype/generation mismatch,
retained writable mapping at seal, scrub/unmap/close failure from each admitted
CANCELED state, send/cancel race around SEND_RESERVED/SEND_ENTERED, second send,
EAGAIN retry, success without `4 -> 8`, uncertain completion without Host kill,
ACK before Host unmap/close, stale or duplicate
ACK after ACKED recycle, stale CANCELED recycle, ACK loss, Host death
mid-present without pidfd-confirmed DEAD, attempted DEAD reuse, lease-generation
exhaustion without DEAD|RETIRED, charge leak or double release, second Host
launch or restart, fd 3/4/5 collision,
ambient-fd/environment injection, an attempted write to the sealed ticket,
broker packet 65537, blob 8388609, arena 33554433, RSS 67108865, fd 513,
live sequence 65, pending transcript row 1025, response 4257, second blob,
deadline outside `now+100000..now+16666667`, deadline overflow, CANCEL target
deadline mutation, post-DEAD receive/parse or second channel close,
unscrubbed private secret copy, privacy-descriptor substitution at any
bundle/Raster/GPU/cache/frame boundary,
present before join, fifth window, 65th event/resource, overflow reopen or
second drain, device-loss recreation, old device generation after normal
recreation, metadata-only resource growth, frame fragmentation, authorization
after seal, false post-seal scrub, wrong internal-to-wire handle mapping,
last-window double destroy, dirty tree, 29 or 31
attempts, trace replacement, cgroup or blank-baseline child escape, wrong
hardware/browser/driver/font/asset/trace/profile, soak gap, synthetic producer,
producer/validator drift, input-lock or Chrome argv drift, 257th pass,
dimension/DPR/pixel overflow, 20 or 22
calibration runs, 29 or 31 comparison pairs, clock-domain mismatch, missing GPU
preflight and independent-recomputation mismatch. DPR2 2049x2049 and
4096x4096 reject before plan, scratch or Host allocation because a device
dimension exceeds 4096.

## 16. Migration, invalidation and change control

Capture Surface input, implement PreparedRasterPlan and Kernel domain, replace
full-frame scratch with fused tiled exact-halo closures, harden the single
Host/GPU lifecycle, then run the pre-Actor Surface closure. Actor↔Host and
Surface↔Actor integration invalidates that evidence. Roadmap task V1-087S must
therefore replay every V1-050..V1-054 Surface producer on the final integrated,
unchanged clean HEAD before W12 or pre-RC aggregation may consume it. W08, W09
and W10 run as siblings; W12 joins all three on that same HEAD.

Any source, renderer, DisplayList, shader, Host/GPU, plan, limit, golden,
producer, validator, schema, command, toolchain, hardware, kernel, driver,
browser, compositor, Orca, Electron, font, asset, dataset, action trace,
calibration, threshold, Kernel reactor digest, IPC profile, transient lease
layout/state, one-send disposition, Host ACK or pidfd-reap rule change
invalidates the affected row and complete W12 aggregate.

A change to `MemoryDomainBindingV1`, the typed-owner directory, domain-owner
layout, Runtime handle-2 identity, Surface owner-row layout/lifecycle, RENDER or
TEXT budget, `SurfaceRuntimeRootV1.generation`, `SurfaceExecDomainMapV1`, or the
eager-Memory/lazy-Kernel binding rule requires a successor TD-007 descriptor
and invalidates every Surface registry object, plan, job and A11/capacity row.

Raising a limit or changing a tolerance requires a successor decision,
compatibility/migration analysis, negative tests and full rerun. Internal
reviews are agent evidence, not human signatures.

Residual nonclaims: current dirty W12, synthetic smoke and high-end local host
are non-promoting; N100 Vulkan/WebGPU capability must pass preflight; byte-exact
tiled effect equivalence remains implementation work. No choice is delegated to
the implementation agent.
