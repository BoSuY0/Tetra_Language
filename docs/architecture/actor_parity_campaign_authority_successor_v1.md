# P20 Actor parity campaign authority successor

V117 preserves immutable V116.
It separates the P20 Actor campaign from the Memory campaign profile.
V1-081 remains fixture equivalence only and cannot produce performance evidence.
The P20 campaign uses causal raw observations and thirty counterbalanced blocks.
It uses fixed latency buckets and an independent validation-only receipt.
The mTLS row uses the production Actor broker implementation with dedup enabled.
V1-026, V1-081, and V1-082 implementation are the invalidation roots.
V1-000A remains the next repository-local phase.
No external publication is authorized.

<!-- BEGIN TETRA_V1_ACTOR_PARITY_CAMPAIGN_AUTHORITY_SUCCESSOR_V1 -->
```text
schema=tetra.v1.actor-parity-campaign-authority-successor.v1
decision=ADR-ACTOR-PARITY-CAMPAIGN-AUTHORITY-SUCCESSOR-V1
status=ACTIVE_NORMATIVE_SUCCESSOR
owner=V1-100
predecessor_manifest=docs/contracts/release/v1-authority-manifest.v116.json
predecessor_sha256=61c84ddf287598d9bf907449b1c593a433118cbc697b779a31d6f10e78480627
predecessor_source_commit=dd7423a286c80ca8f583c07681b418d2862440b5
root_phases=V1-026#implementation,V1-081#implementation,V1-082#implementation
next_ready_phase=V1-000A#implementation
actor_profile=docs/contracts/benchmarks/actor-parity-campaign-profile.v1.json
actor_campaign_schema=docs/contracts/benchmarks/actor-parity-campaign.v1.schema.json
campaign_schema=tetra.performance.campaign.v1
fixture_scope=FIXTURE_EQUIVALENCE_ONLY
memory_profile_for_actor_campaign=FORBIDDEN
campaign_producer=LIVE_CAUSAL_RAW_OBSERVATIONS_REQUIRED
campaign_validator=STRICT_INDEPENDENT_ACTOR_SUBTYPE
validation_receipt_owner=VALIDATOR_ONLY
counterbalance=SIX_PERMUTATIONS_REPEAT_FIVE
comparison=TETRA_VS_C_AND_RUST_BASELINES
paired_blocks=30
latency_events_min=1000000
mtls_implementation=TETRA_ACTOR_BROKER_MTLS_V1
mtls_dedup=REQUIRED_ENABLED_AND_COUNT_BOUND
external_publication=NOT_AUTHORIZED
source_path_count=20
source_path_set_sha256=e7d0c8b6598960c683757e96a2ea6b6ecbd872a7f85b7eb676e7506f37a81893
repair_row_count=16
repair_row_set_sha256=d507f6d0c2525fa25a770413dc51474d3e2754945079b996559263c783e0eb2c
```
<!-- END TETRA_V1_ACTOR_PARITY_CAMPAIGN_AUTHORITY_SUCCESSOR_V1 -->

<!-- BEGIN TETRA_V1_ACTOR_PARITY_CAMPAIGN_REPAIR_ROWS_V1 -->
```text
V1-026|validator.actor_campaign|ABSENT|STRICT_INDEPENDENT_VALIDATOR
V1-081|fixture_scope|AMBIGUOUS_PRODUCER_REUSE|FIXTURE_EQUIVALENCE_ONLY
V1-082|campaign.counterbalance|THREE_LANGUAGE_ORDER_UNFROZEN|SIX_PERMUTATIONS_REPEAT_FIVE
V1-082|campaign.dedup|UNBOUND|ENABLED_AND_EVENT_COUNT_BOUND
V1-082|campaign.latency|UTILITY_ONLY|FIXED_BUCKETS_AT_LEAST_ONE_MILLION
V1-082|campaign.mtls_implementation|TRANSCRIPT_MODEL|TETRA_ACTOR_BROKER_MTLS_V1
V1-082|integration.0.argv_sha256|f3d2848728381f25520cf7380dbba9c518b980726facee26a319edae40c5398e|2d0ea711df882b128597ab109bf46802c9ddeda2c1c237d608949aea542399df
V1-082|task_graph.campaign_schema|ABSENT|docs/contracts/benchmarks/actor-parity-campaign.v1.schema.json
V1-082|task_graph.fixture_claim|PERFORMANCE_ROUTE_AMBIGUOUS|FIXTURE_MODELS_FORBIDDEN
V1-082|task_graph.focused_sha256|78cb4860aec7b16d72e66cc400e29048ad17b10d1312f57c5fdc151f0eb22ed7|07da314ec3f5ab76cf8ca8eb20873c17ee21b51508adf1c57effdfd0b6a863f7
V1-082|task_graph.profile|docs/release/v1_0/perf-profile-linux-x64.v1.json|docs/contracts/benchmarks/actor-parity-campaign-profile.v1.json
V1-082|task_graph.validator|MEMORY_ONLY|ACTOR_CAMPAIGN_SUBTYPE
V1-082|task_io.raw_root_binding|ABSENT|TETRA_RAW_EVIDENCE
V1-082|task_io.validation_receipt_owner|V1-082.producer.0|V1-082.tdd.1
V1-082|tdd.0.argv_sha256|2e2577a32503a8c1a7539556bf200b569eeff0dba6f032a54d7406f649822020|8c02369993ccec17b276ecce9815f2f35d9bc3673e9de012f7e17cdacea7e4bb
V1-082|tdd.1.argv_sha256|394165544cb53ac22085f9d4fffe76fb96451f6f574aa0100967cea74c54deda|90afea8d28507bdb497ba07160f3f79f3efdba25b6553393027ca0cbda924d49
```
<!-- END TETRA_V1_ACTOR_PARITY_CAMPAIGN_REPAIR_ROWS_V1 -->
