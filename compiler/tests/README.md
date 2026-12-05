# compiler/tests

Black-box and domain-oriented compiler tests belong under this tree.

These tests should import `compiler/internal/testkit` instead of reaching into
large package-local test files. New directories should be named by compiler
domain, not by implementation accident.

## Root Package Exceptions

The canonical no-wrapper structure keeps black-box tests under `compiler/tests`.
Root-level `compiler/*_test.go` files are allowed only when they verify
package-private compiler contracts that do not yet have a production API.

Owner: compiler maintainers.

Verification: `cd compiler && go test ./... -count=1`.

- `abi_suite_test.go`: target ABI suite aggregation relies on package-private
  target check helpers while the CLI exposes only the runner/report surface.
- `actors_capacity_test.go`: actor mailbox capacity and scheduling edge cases
  exercise package-private actor runtime helpers split out of the root actor
  suite.
- `actors_declaration_state_test.go`: actor declaration and state checks still
  depend on package-private compiler helpers.
- `actors_runtime_symbols_test.go`: actor runtime symbol coverage validates
  package-private required-symbol collection.
- `actors_scheduler_targets_test.go`: actor scheduler target matrix coverage
  uses package-private target support helpers.
- `actors_test.go`: actor runtime selection and required runtime symbol helpers
  are package-private.
- `actors_typed_messages_test.go`: typed actor message diagnostics use
  package-private compiler entry points from the root actor suite.
- `atomic_suite_test.go`: target atomic stress suite aggregation covers
  package-private stress iteration and check helpers.
- `atomic_contended_cas_swo451_test.go`: runs the package-private native CAS
  test with the stock iteration count.
- `atomic_target_diagnostics_test.go`: target-specific atomic lowering
  diagnostics exercise package-private IR target classification and build
  helpers.
- `compatibility_stability_v1_test.go`: P24.2 compatibility/stability report
  validation checks package-private compatibility rows and stability witnesses
  before a public report command exists.
- `compiler_build_helpers_test.go`: shared build helper coverage remains with
  package-private root compiler integration helpers.
- `compiler_build_provenance_test.go`: native build provenance assertions use
  package-private build-plan and emitted-artifact helpers.
- `compiler_build_runtime_v1_test.go`: execution-kernel, Memory runtime, and
  Surface companion assembly checks use package-private runtime build helpers.
- `compiler_core_runtime_test.go`: core runtime build behavior is split from
  the root compiler suite but still exercises package-private helpers.
- `compiler_incremental_session_test.go`: Surface 2 incremental-session tests
  exercise package-private compiler session state and invalidation helpers.
- `compiler_operation_gate_test.go`: checks admission and release for
  package-private compiler evidence entry points.
- `compiler_operation_test.go`: starts a package-private compiler operation
  for evidence tests and checks any release error during cleanup.
- `compiler_release_tree_shake_test.go`: release tree-shaking coverage inspects
  package-private reachability and emitted-object state.
- `compiler_runtime_object_security_test.go`: runtime-object tamper rejection
  exercises package-private trusted-bundle loading and build diagnostics.
- `compiler_surface_inspector_release_test.go`: Surface 2 inspector release
  coverage uses package-private build metadata and artifact helpers.
- `compiler_surface_v2_runtime_test.go`: Surface 2 runtime integration checks
  package-private compiler-owned runtime selection and artifact wiring.
- `compiler_surface_web_dev_session_test.go`: web development-session coverage
  exercises package-private compiler session and manifest helpers.
- `compiler_examples_microservices_test.go`: example and microservice compiler
  coverage uses root package helpers that are not public APIs.
- `compiler_interface_only_callable_test.go`: interface-only callable build
  coverage depends on package-private interface-only helpers.
- `compiler_interface_only_region_test.go`: interface-only region/resource
  validation remains package-private.
- `compiler_interface_only_resources_test.go`: interface-only resource checks
  use package-private build helpers.
- `compiler_integer_literal_cache_test.go`: normalized integer literal cache
  identity checks exercise the package-private source cache hash.
- `compiler_island_literal_loop_native_v2_test.go`: native literal-loop tests
  need the private `loopCurrentOwnerNativeSourceIRPermitV1` type, its source
  origin, checked build, State-final and physical evidence, and private object,
  provider and executable factories. The tests forge and copy these private
  values to prove refusal. Moving them outside the compiler package would remove
   those negative proofs or require new public authority APIs.
- `compiler_checked_source_closed_v2_test.go`: needs private closed source
  snapshots, checked build state, module plans and receipt factories.
- `compiler_checked_source_receipt_v1_test.go`: needs private checked source
  receipt factories and retained compiled/cache DAG state.
- `compiler_checked_source_strict_json_ingress_v4_test.go`: This test needs
  package-private compiler APIs. It calls `checkedSourceASTWithoutPositionsV2`
  to check exact JSON numbers, position removal, and duplicate-key refusal.
- `compiler_explicit_island_source_receipt_v2_test.go`: needs private explicit
  source snapshots and receipt factories to test identity mutations.
- `compiler_explicit_island_static_route_v2_test.go`: needs private checked
  route snapshots and object-closure validation.
- `compiler_guarded_consume_view_optimizer_v3_test.go`: needs the private facade
  optimization hook to verify proof-ticket preservation and protected mutations.
- `compiler_loop_current_owner_fresh_final_v1_test.go`: needs private fresh
  loop output fences and prepared lowering state.
- `compiler_loop_current_owner_native_candidate_v1_test.go`: needs private
  source IR permits, their retained inputs and mutation checks.
- `compiler_loop_current_owner_native_fixture_v1_test.go`: needs private
  checked source permits and selected-output fences for physical fixtures.
- `compiler_loop_current_owner_native_link_v1_test.go`: needs private provider
  and executable factories, including unpublished and forged values.
- `compiler_loop_current_owner_native_source_objects_v1_test.go`: needs private
  source object permits and factories to test source and object mutations.
- `compiler_loop_current_owner_quarantine_v1_test.go`: needs private prepared
  lowering entry points and their quarantine fences.
- `compiler_memory_auto_collection_product_v3_test.go`: needs private checked
  collection products, selectors and final object validation.
- `compiler_memory_auto_island_product_v2_test.go`: needs the private closed
  Island source classifier and its product boundaries.
- `collection_optional_formatter_v4_test.go`: needs the private `formatTypeRef`
  and `formatLSPTypeRef` helpers to check grouped optional element names and
  parser round trips. Moving it would require new public formatter APIs.
- `compiler_p68_source_witness_v3_test.go`: needs private checked P68 witnesses,
  module plans and retained source/object identity.
- `compiler_standalone_static_v2_e2e_test.go`: needs private source snapshots,
  build plans, object attestation and authenticated link fixtures.
- `memory_runtime_auto_test.go`: needs private Auto route selection, cache
  identity and final object-closure validators.
- `compiler_async_authority_origin_v3_test.go`: parses the private `compiler`
  package to prove that the async authority origin has no production caller.
- `compiler_task_authority_origin_v3_test.go`: needs private checked build
  worlds and Task authority compiler inputs to test mutation and foreign
  receipt refusal.
- `intel_codegen_cache_variant_test.go`: Intel codegen selection, cache variant,
  and runtime artifact attestation checks use package-private compiler helpers.
- `compiler_language_world_test.go`: language-world compiler integration
  coverage uses package-private world construction helpers.
- `compiler_pipeline_stage_test.go`: native build planning and cache pipeline
  stages are package-private.
- `compiler_targets_cache_test.go`: target/cache integration coverage remains
  tied to package-private compiler build helpers.
- `compiler_test.go`: package-private integration harness and legacy helper
  definitions that still cover compiler package internals.
- `compiler_external_test.go`: merged external package tests that exercise the
  public compiler facade from outside `package compiler`.
- `compiler_suite_test.go`: merged root package suite for package-private
  compiler facade, report, gate, runtime, and target integration coverage.
- `compiler_t13_optimizer_test.go`: Memory Core v2 optimizer production wiring
  checks package-private compiler release-optimization state transitions before
  that evidence has a public report command.
- `distributed_actor_runtime_test.go`: distributed actor runtime usage,
  required-symbol, target-support, and builtin-runtime build checks still
  exercise package-private compiler collection and runtime validation helpers.
- `explain_reports_alloc_test.go`: allocation explain report coverage is split
  from the root explain suite and still checks package-private report wiring.
- `explain_reports_bounds_test.go`: bounds explain report coverage checks
  package-private compiler report wiring.
- `explain_reports_memory_test.go`: memory explain report coverage checks
  package-private compiler report wiring.
- `explain_reports_test.go`: explain/report emission keeps root-level
  coverage while the report-producing build options and artifact assertions are
  validated through the public compiler package boundary.
- `feature_surface_audit_test.go`: P22.0 feature-surface report validation
  checks package-private registry/report rows before the audit has a public
  command wrapper.
- `ffi_target_diagnostics_test.go`: native FFI boundary diagnostics exercise
  package-private target ABI gate helpers and compiler build validation.
- `filesystem_runtime_test.go`: filesystem runtime symbol validation helpers are
  package-private.
- `first_class_callables_coverage_test.go`: P22.1 first-class callables report
  validation uses package-private callable lowering witnesses and fake-claim
  rejection helpers.
- `formal_core_v1_test.go`: P23.2 formal-core report validation reuses
  package-private parse/check/lowering witnesses before a public report command
  exists.
- `full_v1_feature_ledger_test.go`: the full-v1 feature ledger validates
  package-private compiler feature and source identities.
- `fuzz_property_differential_v1_test.go`: P23.1 fuzz/property/differential
  report validation checks package-private compiler witnesses and reducer
  contracts.
- `fuzz_suite_test.go`: target fuzz suite aggregation relies on package-private
  target fuzz check helpers while CLI report coverage remains external.
- `link_object_contract_test.go`: `readLinkObjects` duplicate and metadata
  validation is package-private.
- `manifest_test.go`: manifest assertions compare package-private required
  runtime symbol lists.
- `memory_drop_e2e_test.go`: Linux x64 exact-once Drop and island finalizer
  execution uses package-private native compile/run helpers.
- `memory_fuzz_oracle_v1_test.go`: MPC-15 memory fuzz oracle report validation
  checks package-private MemoryFactGraph witness construction before a public
  report command owns that compiler-side evidence.
- `net_runtime_http_test.go`: HTTP runtime coverage is split from the root
  networking suite and still uses package-private runtime helpers.
- `net_runtime_linux_x64_epoll_test.go`: Linux x64 epoll runtime coverage uses
  package-private runtime object helpers.
- `net_runtime_linux_x64_socket_test.go`: Linux x64 socket runtime coverage
  uses package-private runtime object helpers.
- `net_runtime_target_helpers_test.go`: target helper coverage for networking
  remains package-private.
- `net_runtime_target_smoke_test.go`: networking target smoke tests use
  package-private compiler runtime validation helpers.
- `net_runtime_test.go`: networking runtime usage collection, required-symbol,
  target-support, and runtime object validation helpers are package-private.
- `plir_api_test.go`: PLIR public API formatting coverage currently lives with
  the compiler root package tests until the PLIR-facing black-box suite is
  split under `compiler/tests`.
- `protocol_trait_object_decision_test.go`: P22.2 protocol/trait-object
  decision report validation uses package-private static conformance and
  lowering witnesses.
- `ram_contract_build_test.go`: RAM contract build-option tests verify
  package-private report emission, fail-if gates, and artifact wiring before a
  dedicated black-box command covers the compiler-side contract.
- `reports_internal_test.go`: allocation report-vs-plan validation is a
  package-private compiler report contract.
- `runtime_heap_telemetry_test.go`: runtime heap telemetry smoke tests compile
  and run linux-x64 binaries through package-private compiler build options
  before the telemetry sidecar contract has a black-box command wrapper.
- `runtime_hardening_v1_test.go`: P24.1 runtime-hardening report validation
  checks package-private runtime hardening rows and witness aggregation before
  a public report command exists.
- `runtime_override_test.go`: runtime override validation uses package-private
  actor/runtime annotation helpers.
- `security_review_gate_v1_test.go`: P24.0 security review gate validation
  checks package-private report rows, live runtime witnesses, and artifact
  presence before a public report command exists.
- `self_hosting_gate_v1_test.go`: P23.3 self-hosting gate validation checks
  package-private self-hosting blocker rows and witness aggregation.
- `surface_runtime_test.go`: Surface runtime usage collection, required-symbol,
  target-support, and runtime object validation helpers are package-private.
- `t4i_contracts_test.go`: checked `.t4i` contract block generation and
  loading coverage verifies package-private interface hash and world
  construction helpers before a black-box command owns that semantic metadata
  contract.
- `t4i_release_contracts_test.go`: release-descriptor closure generation and
  cross-module loading verify package-private checked-interface assembly.
- `task_runtime_cancellation_actor_test.go`: task cancellation and actor
  interactions are split from the root task runtime suite but use
  package-private runtime helpers.
- `task_runtime_deadlines_test.go`: task deadline coverage uses package-private
  task runtime helpers.
- `task_runtime_group_cancel_test.go`: task group cancellation coverage uses
  package-private runtime helpers.
- `task_runtime_helpers_test.go`: shared task runtime helper coverage remains
  package-private.
- `task_runtime_lowering_test.go`: task lowering coverage uses package-private
  compiler and runtime helpers.
- `task_runtime_targets_test.go`: task target matrix coverage uses
  package-private runtime target helpers.
- `task_runtime_test.go`: task runtime mode selection, ABI symbol lists, and
  runtime object validators are package-private.
- `tetra_bug_regression_test.go`: regression cases for recently fixed compiler
  bugs still use package-private build-and-run helpers.
- `translation_validation_v2_test.go`: P23.0 translation validation v2 report
  validation uses package-private optimizer, validator, and backend differential
  witnesses.
- `v8_object_support_test.go`: version-8 test object construction uses
  package-private runtime symbol and object migration helpers.
- `wasm_policy_test.go`: WASM IR policy validation is package-private.
- `wasm_runtime_diagnostics_test.go`: WASM runtime diagnostic guard is
  package-private.
