# Surface persistent-worker production-integration successor v1

## Status

This decision is an active normative successor owned by `V1-100`. It repairs
the `V1-044#implementation` authority in Product Orchestration V91. It does
not replace the Surface or Execution Kernel architecture.

## Observed contradiction

The V91 first focused command exits zero after it runs no Tetra tests. The
presenter still calls the renderer sequentially. The Go `surfaceplan` worker
pool has no production caller. The linked native Execution Kernel does not
advertise or open a Surface domain. Its batch provider entries are unavailable.
V91 does not give V1-044 ownership of the compiler integration that must close
these gaps.

The V91 task cannot satisfy its own done contract within its declared outputs.
The authority must change before more product implementation can be accepted.

## Selected repair

V1-044 gains recursive write ownership of `compiler`. This matches the existing
V1-045 input lineage, which already names V1-044 as the producer of that tree.
The existing narrower Surface outputs remain authoritative.

The replacement focused commands run task-owned Go tests with nonempty
selectors. The compiler test must build and execute the real Tetra presenter
path. The native-provider test must prove a closed Surface registry, persistent
pre-READY physical workers, Surface domain admission, submit, join, cancel, and
rejection paths. The `surfaceplan` test remains the planner and negative oracle.
It is not the product executor.

The production path has these fixed properties:

1. The one native Execution Kernel owns every physical Surface worker.
2. The compiler emits a nonempty closed `__tetra_exec_v1_dispatch` switch.
3. The Kernel advertises Surface only when that registry and its exact domain
   contract are linked.
4. A Surface batch executes Tetra raster entry IDs. It does not use a Go
   goroutine pool, a runtime callback, JIT code, or a hidden provider.
5. A lane receives only guarded private output scratch. It never receives a
   framebuffer pointer. The coordinator validates and copies exact disjoint
   spans after acquire-join.
6. Failure after admission cancels the batch and lease. It does not use a
   sequential or full-frame fallback.
7. The active Execution Kernel and Surface architecture remain the complete
   product contract.

## Normative projection

<!-- BEGIN SURFACE_PERSISTENT_WORKER_PRODUCTION_INTEGRATION_SUCCESSOR_V1 -->
```text
schema=tetra.surface.persistent-worker-production-integration-successor.v1
decision=ADR-SURFACE-PERSISTENT-WORKER-PRODUCTION-INTEGRATION-SUCCESSOR-V1
status=ACTIVE_NORMATIVE_SUCCESSOR
owner=V1-100
predecessor_manifest=docs/contracts/release/v1-authority-manifest.v91.json
predecessor_sha256=f0ede9006da2762f7668b27cebac5259d9123d985800828331e7f399f9d002d1
predecessor_source_commit=c0d67c7060dea2d9f43e1b46a2532b7e64b0132f
task_id=V1-044
source_phase=V1-044#implementation
next_ready_phase=V1-044#implementation
observed_tetra_result=0_of_0
zero_test_selector=FORBIDDEN
production_worker_owner=EXECUTION_KERNEL_V1_ONLY
production_dispatch=COMPILER_GENERATED_CLOSED_SWITCH
production_dispatch_registry=NONEMPTY_SURFACE_ENTRY_SET
surface_capability=REQUIRED_WHEN_SURFACE_REGISTRY_LINKED
physical_workers=ONE_KERNEL_PRE_READY_PERSISTENT_SET
go_surfaceplan_pool=MODEL_AND_NEGATIVE_ORACLE_ONLY
canonical_rasterizer=TETRA
lane_framebuffer_pointer=FORBIDDEN
lane_destination=GUARDED_PRIVATE_OUTPUT_SCRATCH_ONLY
coordinator_copy=VALIDATED_EXACT_NONOVERLAPPING_SPANS_AFTER_JOIN
sequential_fallback_after_admission=FORBIDDEN
runtime_callback_jit_or_dlopen=FORBIDDEN
added_input=docs/architecture/execution_kernel_v1.md
added_input=docs/architecture/surface_execution_and_evidence_v1.md
added_input=docs/architecture/surface_persistent_worker_production_integration_successor_v1.md
added_output=compiler
focused_command_1=go test -buildvcs=false ./compiler -run SurfacePersistentKernel -count=1
focused_command_2=go test -buildvcs=false ./compiler/internal/buildruntime/execkernel -run SurfacePersistent|SurfaceDispatch -count=1
focused_command_3=go test -buildvcs=false ./compiler/internal/surfaceplan -run Persistent|Scratch -count=1
invalidation_source=V1-044#implementation
prior_bootstrap_trust_reusable=true
prior_product_implementation_reusable_outside_invalidation=true
prior_product_evidence_reusable=false
```
<!-- END SURFACE_PERSISTENT_WORKER_PRODUCTION_INTEGRATION_SUCCESSOR_V1 -->

## Invalidation

Invalidate exactly `V1-044#implementation` and its transitive phase
descendants. Preserve completed predecessors and all implementation bytes
outside that closure. Product evidence in the closure is not reusable.
