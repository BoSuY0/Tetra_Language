package command

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestValidateParallelProductionReportAcceptsValidReport(t *testing.T) {
	path := filepath.Join(t.TempDir(), "parallel.json")
	if err := os.WriteFile(path, []byte(validParallelProductionReport()), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := validateParallelProductionReport(path); err != nil {
		t.Fatalf("validateParallelProductionReport failed: %v", err)
	}
}

func TestValidateParallelProductionReportRejectsInvalidReport(t *testing.T) {
	path := filepath.Join(t.TempDir(), "parallel.json")
	raw := strings.Replace(
		validParallelProductionReport(),
		`"schema": "tetra.parallel.production.v1"`,
		`"schema": "tetra.parallel.fake.v1"`,
		1,
	)
	if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	err := validateParallelProductionReport(path)
	if err == nil {
		t.Fatalf("expected invalid parallel production report to fail")
	}
	if !strings.Contains(err.Error(), "tetra.parallel.production.v1") {
		t.Fatalf("error = %v, want schema rejection", err)
	}
}

func TestValidateParallelProductionReportRejectsMissingSafeUnsafeForbiddenBoundaryCoverageCase(
	t *testing.T,
) {
	path := filepath.Join(t.TempDir(), "parallel.json")
	raw := strings.Replace(
		validParallelProductionReport(),
		`    {"name":"safe unsafe forbidden boundary coverage","kind":"positive","ran":true,"pass":true},
`,
		"",
		1,
	)
	if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	err := validateParallelProductionReport(path)
	if err == nil {
		t.Fatalf(
			"expected missing safe unsafe forbidden boundary coverage case to fail",
		)
	}
	if !strings.Contains(
		strings.ToLower(err.Error()),
		"safe unsafe forbidden boundary coverage",
	) {
		t.Fatalf(
			"error = %v, want safe unsafe forbidden boundary coverage rejection",
			err,
		)
	}
}

func TestValidateParallelProductionReportRejectsMissingParallelEdgeCases(t *testing.T) {
	for _, tc := range []struct {
		name string
		row  string
	}{
		{name: "task group cancel wakes deadline join", row: (("    {\"name\":\"task group cancel " +
			"wakes deadline join\",\"kind\":") +
			"\"negative\",\"ran\":true,\"pass\":true,\"expected_error\":" +
			"\"cancelled before deadline\"},\n")},
		{name: "nested cancellation propagation", row: (("    {\"name\":\"nested cancellation " +
			"propagation\",\"kind\":") +
			"\"positive\",\"ran\":true,\"pass\":true},\n")},
		{name: "task actor mailbox handoff", row: (("    {\"name\":\"task actor mailbox handoff\"," +
			"\"kind\":\"positive\",") +
			"\"ran\":true,\"pass\":true},\n")},
		{name: "resource double join diagnostic", row: (("    {\"name\":\"resource double join " +
			"diagnostic\",\"kind\":") +
			"\"negative\",\"ran\":true,\"pass\":true,\"expected_error\":" +
			"\"joined\"},\n")},
		{name: "task group use-after-close diagnostic", row: (("    {\"name\":\"task group use-" +
			"after-close diagnostic\",\"kind\":") +
			"\"negative\",\"ran\":true,\"pass\":true,\"expected_error\":" +
			"\"closed\"},\n")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "parallel.json")
			raw := strings.Replace(validParallelProductionReport(), tc.row, "", 1)
			if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
				t.Fatal(err)
			}
			err := validateParallelProductionReport(path)
			if err == nil {
				t.Fatalf("expected missing %s case to fail", tc.name)
			}
			if !strings.Contains(strings.ToLower(err.Error()), tc.name) {
				t.Fatalf("error = %v, want %s rejection", err, tc.name)
			}
		})
	}
}

func validParallelProductionReport() string {
	return strings.Join([]string{
		"",
		"{",
		"  \"schema\": \"tetra.parallel.production.v1\",",
		"  \"status\": \"pass\",",
		"  \"target\": \"linux-x64\",",
		"  \"host\": \"linux-x64\",",
		"  \"runtime\": \"parallel-linux-x64\",",
		"  \"source\": \"tools/internal/repocmd/parallel-production-smoke\",",
		"  \"processes\": [",
		("    {\"name\":\"tetra build\",\"kind\":\"build\",\"path\":\"/tmp/tetra\"," +
			"\"ran\":true,\"pass\":true,\"exit_code\":0},"),
		("    {\"name\":\"parallel smoke app\",\"kind\":\"app\",\"path\":\"/tmp/para" +
			"llel-smoke\",\"ran\":true,\"pass\":true,\"exit_code\":0},"),
		("    {\"name\":\"parallel stress\",\"kind\":\"stress\",\"path\":\"/tmp/para" +
			"llel-stress\",\"ran\":true,\"pass\":true,\"exit_code\":0},"),
		("    {\"name\":\"parallel scheduler prototype evidence\",\"kind\":\"benchma" +
			"rk\",\"path\":\"go run ./compiler/cmd/parallelrt-evidence\",\"ran\":true," +
			"\"pass\":true,\"exit_code\":0}"),
		"  ],",
		"  \"benchmarks\": [",
		("    {\"name\":\"actor ping-pong benchmark prep\",\"kind\":\"actor_benchmar" +
			"k_prep\",\"metric\":\"messages_round_trip\",\"unit\":\"prep_only\",\"basel" +
			"ine_value\":0,\"measured_value\":0,\"improvement_ratio\":0.0,\"evidence\":" +
			"\"compiler/driver/compiler_suite_test.go::TestActorsPingPongBuildAndRun and " +
			"examples/actors/actors_pingpong.tetra define the local Linux-x64 act" +
			"or ping-pong workload candidate\",\"claim_tier\":\"tier0_local_smoke_onl" +
			"y\",\"claim\":\"Actor ping-pong benchmark prep row exists as Tier 0 loca" +
			"l smoke only; no measured result is published and cross-runtime comp" +
			"arison is out of scope.\",\"raw_output_artifacts\":[\"reports/actor-runt" +
			"ime-foundation/P15/parallelrt-evidence.raw.json\"],\"ran\":false,\"pass\"" +
			":true},"),
		("    {\"name\":\"actor fanout/fanin benchmark prep\",\"kind\":\"actor_bench" +
			"mark_prep\",\"metric\":\"fanout_fanin_messages\",\"unit\":\"prep_only\",\"" +
			"baseline_value\":0,\"measured_value\":0,\"improvement_ratio\":0.0,\"eviden" +
			"ce\":\"compiler/runtime/parallelrt two-core work stealing model check" +
			"s actor fanout/fanin scheduling shape without publishing throughput\"" +
			",\"claim_tier\":\"tier0_local_smoke_only\",\"claim\":\"Actor fanout/fanin " +
			"benchmark prep row exists as Tier 0 local smoke only; it records loc" +
			"al workload shape and leaves public benchmark publication out of sco" +
			"pe.\",\"raw_output_artifacts\":[\"reports/actor-runtime-foundation/P15/p" +
			"arallelrt-evidence.raw.json\"],\"ran\":false,\"pass\":true},"),
		("    {\"name\":\"actor mailbox throughput benchmark prep\",\"kind\":\"actor" +
			"_benchmark_prep\",\"metric\":\"mailbox_messages\",\"unit\":\"prep_only\"," +
			"\"baseline_value\":0,\"measured_value\":0,\"improvement_ratio\":0.0,\"evid" +
			"ence\":\"compiler/runtime/parallelrt TypedMailbox and parallel produc" +
			"tion actor mailbox cases define the local mailbox throughput workloa" +
			"d candidate\",\"claim_tier\":\"tier0_local_smoke_only\",\"claim\":\"Actor " +
			"mailbox throughput benchmark prep row exists as Tier 0 local smoke o" +
			"nly; it publishes no measured result and no throughput guarantee.\",\"" +
			"raw_output_artifacts\":[\"reports/actor-runtime-foundation/P15/paralle" +
			"lrt-evidence.raw.json\"],\"ran\":false,\"pass\":true},"),
		("    {\"name\":\"actor backpressure latency benchmark prep\",\"kind\":\"act" +
			"or_benchmark_prep\",\"metric\":\"backpressure_wait\",\"unit\":\"prep_only" +
			"\",\"baseline_value\":0,\"measured_value\":0,\"improvement_ratio\":0.0,\"e" +
			"vidence\":\"compiler/runtime/parallelrt ErrMailboxFull and blocking_r" +
			"ecv_yield metadata define the local backpressure latency diagnostic " +
			"candidate\",\"claim_tier\":\"tier0_local_smoke_only\",\"claim\":\"Actor ba" +
			"ckpressure latency benchmark prep row exists as Tier 0 local smoke o" +
			"nly; no real-world SLA or comparative latency claim is published.\",\"" +
			"raw_output_artifacts\":[\"reports/actor-runtime-foundation/P15/paralle" +
			"lrt-evidence.raw.json\"],\"ran\":false,\"pass\":true},"),
		("    {\"name\":\"zero_copy_move local typed mailbox benchmark prep\",\"kin" +
			"d\":\"actor_transfer_prep\",\"metric\":\"owned_region_transfer\",\"unit\":" +
			"\"prep_only\",\"baseline_value\":0,\"measured_value\":0,\"improvement_rati" +
			"o\":0.0,\"evidence\":\"compiler/runtime/parallelrt owned-region transfe" +
			"r report emits zero_copy_move for local typed mailbox metadata only\"" +
			",\"claim_tier\":\"tier0_local_smoke_only\",\"claim\":\"zero_copy_move loca" +
			"l typed mailbox benchmark prep row exists as Tier 0 local smoke only" +
			"; it records local owned-region metadata and leaves distributed or n" +
			"etwork transfer behavior out of scope.\",\"raw_output_artifacts\":[\"rep" +
			"orts/actor-runtime-foundation/P15/parallelrt-evidence.raw.json\"],\"ra" +
			"n\":false,\"pass\":true}"),
		"  ],",
		"  \"actor_memory_domains\": [",
		("    {\"schema_version\":\"tetra.actors.memory-domain.v1\",\"actor_id\":\"a" +
			"ctor-mailbox-copy\",\"evidence_class\":\"local_parallelrt_model\",\"eviden" +
			"ce_method\":\"parallelrt_typed_mailbox_memory_domain_v1\",\"runtime_meas" +
			"ured\":false,\"runtime_blocked_reason\":\"production actor runtime per-a" +
			"ctor byte sampler is not implemented; this is local parallelrt model" +
			" evidence\",\"domain\":{\"domain_id\":\"domain:actor:actor-mailbox-copy\"," +
			"\"kind\":\"actor\",\"owner_kind\":\"actor\",\"owner_id\":\"actor-mailbox-c" +
			"opy\",\"lifetime\":\"actor:actor-mailbox-copy\",\"budget_bytes\":256,\"req" +
			"uested_bytes\":48,\"reserved_bytes\":256,\"committed_bytes\":256,\"current" +
			"_bytes\":48,\"peak_bytes\":48,\"copy_count\":1,\"bytes_copied\":32},\"mail" +
			"box\":{\"capacity_messages\":4,\"queued_messages\":1,\"capacity_bytes\":25" +
			"6,\"queued_bytes\":48,\"peak_queued_bytes\":48,\"message_bytes\":16,\"back" +
			"pressure_mode\":\"blocking_recv_yield\"},\"message_pool\":{\"slab_bytes\":" +
			"64,\"live_bytes\":48,\"capacity_bytes\":256,\"message_slots_live\":1,\"mes" +
			"sage_slots_limit\":4},\"backpressure\":{\"mode\":\"blocking_recv_yield\"," +
			"\"status\":\"available\"},\"non_claims\":[\"full production actor runtime " +
			"is not claimed\",\"distributed actor zero-copy is not claimed\",\"actor " +
			"memory domain bytes are model/report evidence unless paired with run" +
			"time measurement\"],\"production_runtime_claimed\":false,\"distributed_z" +
			"ero_copy_claimed\":false},"),
		("    {\"schema_version\":\"tetra.actors.memory-domain.v1\",\"actor_id\":\"a" +
			"ctor-frame\",\"evidence_class\":\"local_parallelrt_model\",\"evidence_meth" +
			"od\":\"parallelrt_typed_mailbox_memory_domain_v1\",\"runtime_measured\":f" +
			"alse,\"runtime_blocked_reason\":\"production actor runtime per-actor by" +
			"te sampler is not implemented; this is local parallelrt model eviden" +
			"ce\",\"domain\":{\"domain_id\":\"domain:actor:actor-frame\",\"kind\":\"act" +
			"or\",\"owner_kind\":\"actor\",\"owner_id\":\"actor-frame\",\"lifetime\":\"" +
			"actor:actor-frame\",\"budget_bytes\":512,\"requested_bytes\":272,\"reserve" +
			"d_bytes\":512,\"committed_bytes\":512,\"current_bytes\":272,\"peak_bytes\"" +
			":272},\"mailbox\":{\"capacity_messages\":2,\"queued_messages\":1,\"capacit" +
			"y_bytes\":512,\"queued_bytes\":272,\"peak_queued_bytes\":272,\"message_byt" +
			"es\":16,\"backpressure_mode\":\"blocking_recv_yield\"},\"message_pool\":{" +
			"\"slab_bytes\":32,\"live_bytes\":272,\"capacity_bytes\":512,\"message_slot" +
			"s_live\":1,\"message_slots_limit\":2},\"owned_regions\":[{\"region_name\":" +
			"\"frame\",\"domain_id\":\"domain:actor:actor-frame\",\"owner_id\":\"actor-" +
			"frame\",\"bytes\":256}],\"backpressure\":{\"mode\":\"blocking_recv_yield\"" +
			",\"status\":\"byte_limit_reached\",\"reason\":\"mailbox byte capacity reac" +
			"hed\"},\"non_claims\":[\"full production actor runtime is not claimed\",\"" +
			"distributed actor zero-copy is not claimed\",\"actor memory domain byt" +
			"es are model/report evidence unless paired with runtime measurement\"" +
			"],\"production_runtime_claimed\":false,\"distributed_zero_copy_claimed\"" +
			":false}"),
		"  ],",
		"  \"contracts\": [",
		("    {\"name\":\"production task scheduler\",\"status\":\"pass\",\"evidence" +
			"\":\"scheduler fairness and lifecycle cases ran on linux-x64\"},"),
		("    {\"name\":\"join cancel deadline select group lifecycle\",\"status\":" +
			"\"pass\",\"evidence\":\"join, cancel, deadline, select, and group lifecyc" +
			"le diagnostics are stable\"},"),
		("    {\"name\":\"actor mailbox backpressure and failure handling\",\"statu" +
			"s\":\"pass\",\"evidence\":\"mailbox capacity and actor failure cases are c" +
			"overed\"},"),
		("    {\"name\":\"task actor thread boundary transfer rules\",\"status\":\"p" +
			"ass\",\"evidence\":\"ownership transfer diagnostics protect task, actor," +
			" and thread boundaries\"},"),
		("    {\"name\":\"race safety model\",\"status\":\"pass\",\"evidence\":\"sha" +
			"red mutable state crossing parallel boundaries is rejected conservat" +
			"ively\"},"),
		("    {\"name\":\"safe unsafe forbidden parallelism boundary\",\"status\":\"" +
			"pass\",\"evidence\":\"docs and diagnostics define safe, unsafe, and forb" +
			"idden parallel behavior\"}"),
		"  ],",
		"  \"cases\": [",
		("    {\"name\":\"scheduler fairness\",\"kind\":\"positive\",\"ran\":true,\"" +
			"pass\":true},"),
		("    {\"name\":\"task join lifecycle\",\"kind\":\"positive\",\"ran\":true," +
			"\"pass\":true},"),
		("    {\"name\":\"task cancellation\",\"kind\":\"negative\",\"ran\":true,\"p" +
			"ass\":true,\"expected_error\":\"cancelled\"},"),
		("    {\"name\":\"deadline timeout\",\"kind\":\"negative\",\"ran\":true,\"pa" +
			"ss\":true,\"expected_error\":\"deadline\"},"),
		("    {\"name\":\"select readiness\",\"kind\":\"positive\",\"ran\":true,\"pa" +
			"ss\":true},"),
		("    {\"name\":\"task group lifecycle\",\"kind\":\"positive\",\"ran\":true," +
			"\"pass\":true},"),
		("    {\"name\":\"task group cancel wakes deadline join\",\"kind\":\"negativ" +
			"e\",\"ran\":true,\"pass\":true,\"expected_error\":\"cancelled before deadl" +
			"ine\"},"),
		("    {\"name\":\"actor recv cancel wake\",\"kind\":\"negative\",\"ran\":tru" +
			"e,\"pass\":true,\"expected_error\":\"actor recv cancel wake\"},"),
		("    {\"name\":\"nested cancellation propagation\",\"kind\":\"positive\",\"" +
			"ran\":true,\"pass\":true},"),
		("    {\"name\":\"task actor mailbox handoff\",\"kind\":\"positive\",\"ran\"" +
			":true,\"pass\":true},"),
		("    {\"name\":\"actor mailbox backpressure\",\"kind\":\"negative\",\"ran\"" +
			":true,\"pass\":true,\"expected_error\":\"backpressure\"},"),
		("    {\"name\":\"message pool exhaustion\",\"kind\":\"negative\",\"ran\":tr" +
			"ue,\"pass\":true,\"expected_error\":\"message pool exhausted\"},"),
		("    {\"name\":\"invalid actor handle send\",\"kind\":\"negative\",\"ran\":" +
			"true,\"pass\":true,\"expected_error\":\"invalid actor handle\"},"),
		("    {\"name\":\"done actor send\",\"kind\":\"negative\",\"ran\":true,\"pas" +
			"s\":true,\"expected_error\":\"done actor\"},"),
		("    {\"name\":\"actor failure handling\",\"kind\":\"negative\",\"ran\":tru" +
			"e,\"pass\":true,\"expected_error\":\"actor failed\"},"),
		("    {\"name\":\"invalid handle diagnostics\",\"kind\":\"negative\",\"ran\"" +
			":true,\"pass\":true,\"expected_error\":\"invalid handle\"},"),
		("    {\"name\":\"resource double join diagnostic\",\"kind\":\"negative\",\"" +
			"ran\":true,\"pass\":true,\"expected_error\":\"joined\"},"),
		("    {\"name\":\"task group use-after-close diagnostic\",\"kind\":\"negativ" +
			"e\",\"ran\":true,\"pass\":true,\"expected_error\":\"closed\"},"),
		("    {\"name\":\"ownership transfer across task boundary\",\"kind\":\"negat" +
			"ive\",\"ran\":true,\"pass\":true,\"expected_error\":\"transfer\"},"),
		("    {\"name\":\"ownership transfer across actor boundary\",\"kind\":\"nega" +
			"tive\",\"ran\":true,\"pass\":true,\"expected_error\":\"transfer\"},"),
		("    {\"name\":\"race-safety shared mutable rejection\",\"kind\":\"negative" +
			"\",\"ran\":true,\"pass\":true,\"expected_error\":\"shared mutable\"},"),
		("    {\"name\":\"race-safety rejection matrix\",\"kind\":\"positive\",\"ran" +
			"\":true,\"pass\":true},"),
		("    {\"name\":\"actor island boundary proof\",\"kind\":\"positive\",\"ran" +
			"\":true,\"pass\":true},"),
		("    {\"name\":\"actor broker leak cleanup\",\"kind\":\"positive\",\"ran\":" +
			"true,\"pass\":true},"),
		("    {\"name\":\"safe unsafe forbidden boundary coverage\",\"kind\":\"posit" +
			"ive\",\"ran\":true,\"pass\":true},"),
		("    {\"name\":\"actor fanout mailbox drain soak\",\"kind\":\"stress\",\"ra" +
			"n\":true,\"pass\":true,\"iterations\":512,\"deterministic_seed\":\"actor-f" +
			"anout-mailbox-drain-v1\",\"max_duration_ms\":90000},"),
		("    {\"name\":\"many tasks stress\",\"kind\":\"stress\",\"ran\":true,\"pas" +
			"s\":true,\"iterations\":64,\"deterministic_seed\":\"task-bounded-stress-se" +
			"ed-17\",\"max_duration_ms\":10000},"),
		("    {\"name\":\"many actor messages stress\",\"kind\":\"stress\",\"ran\":t" +
			"rue,\"pass\":true,\"iterations\":256,\"deterministic_seed\":\"actors-tagge" +
			"d-stress-v1\",\"max_duration_ms\":10000},"),
		("    {\"name\":\"cancellation storm\",\"kind\":\"stress\",\"ran\":true,\"pa" +
			"ss\":true,\"iterations\":16,\"deterministic_seed\":\"parallel-cancellation" +
			"-storm-v1\",\"max_duration_ms\":10000},"),
		("    {\"name\":\"timeouts stress\",\"kind\":\"stress\",\"ran\":true,\"pass" +
			"\":true,\"iterations\":1,\"deterministic_seed\":\"deadline-aware-waits-v1" +
			"\",\"max_duration_ms\":10000}"),
		"  ],",
		"  \"diagnostics\": [",
		("    {\"case\":\"task cancellation\",\"code\":\"TASK_CANCELLED\",\"severity" +
			"\":\"error\",\"category\":\"task\",\"position\":\"runtime\",\"expected_err" +
			"or\":\"cancelled\"},"),
		("    {\"case\":\"deadline timeout\",\"code\":\"TASK_DEADLINE_TIMEOUT\",\"se" +
			"verity\":\"error\",\"category\":\"task\",\"position\":\"runtime\",\"expect" +
			"ed_error\":\"deadline\"},"),
		("    {\"case\":\"task group cancel wakes deadline join\",\"code\":\"TASK_GR" +
			"OUP_CANCEL_WAKE_JOIN\",\"severity\":\"error\",\"category\":\"task\",\"posi" +
			"tion\":\"runtime\",\"expected_error\":\"cancelled before deadline\"},"),
		("    {\"case\":\"actor recv cancel wake\",\"code\":\"ACTOR_RECV_CANCEL_WAKE" +
			"\",\"severity\":\"error\",\"category\":\"actor\",\"position\":\"runtime\"," +
			"\"expected_error\":\"actor recv cancel wake\"},"),
		("    {\"case\":\"actor mailbox backpressure\",\"code\":\"ACTOR_MAILBOX_BACK" +
			"PRESSURE\",\"severity\":\"error\",\"category\":\"actor\",\"position\":\"ru" +
			"ntime\",\"expected_error\":\"backpressure\"},"),
		("    {\"case\":\"message pool exhaustion\",\"code\":\"ACTOR_MESSAGE_POOL_EX" +
			"HAUSTED\",\"severity\":\"error\",\"category\":\"actor\",\"position\":\"run" +
			"time\",\"expected_error\":\"message pool exhausted\"},"),
		("    {\"case\":\"invalid actor handle send\",\"code\":\"ACTOR_INVALID_HANDL" +
			"E_SEND\",\"severity\":\"error\",\"category\":\"actor\",\"position\":\"runt" +
			"ime\",\"expected_error\":\"invalid actor handle\"},"),
		("    {\"case\":\"done actor send\",\"code\":\"ACTOR_DONE_SEND\",\"severity" +
			"\":\"error\",\"category\":\"actor\",\"position\":\"runtime\",\"expected_er" +
			"ror\":\"done actor\"},"),
		("    {\"case\":\"actor failure handling\",\"code\":\"ACTOR_MISSING_NODE_FAI" +
			"LURE\",\"severity\":\"error\",\"category\":\"actor\",\"position\":\"runtim" +
			"e\",\"expected_error\":\"actor failed\"},"),
		("    {\"case\":\"invalid handle diagnostics\",\"code\":\"ACTOR_INVALID_HAND" +
			"LE_DIAGNOSTIC\",\"severity\":\"error\",\"category\":\"actor\",\"position\"" +
			":\"cli-json\",\"expected_error\":\"invalid handle\"},"),
		("    {\"case\":\"resource double join diagnostic\",\"code\":\"RESOURCE_DOUB" +
			"LE_JOIN\",\"severity\":\"error\",\"category\":\"resource\",\"position\":\"" +
			"cli-json\",\"expected_error\":\"joined\"},"),
		("    {\"case\":\"task group use-after-close diagnostic\",\"code\":\"TASK_GR" +
			"OUP_CLOSED\",\"severity\":\"error\",\"category\":\"task\",\"position\":\"c" +
			"li-json\",\"expected_error\":\"closed\"},"),
		("    {\"case\":\"ownership transfer across task boundary\",\"code\":\"OWNER" +
			"SHIP_TASK_TRANSFER\",\"severity\":\"error\",\"category\":\"ownership\",\"p" +
			"osition\":\"compiler\",\"expected_error\":\"transfer\"},"),
		("    {\"case\":\"ownership transfer across actor boundary\",\"code\":\"OWNE" +
			"RSHIP_ACTOR_TRANSFER\",\"severity\":\"error\",\"category\":\"ownership\"," +
			"\"position\":\"compiler\",\"expected_error\":\"transfer\"},"),
		("    {\"case\":\"race-safety shared mutable rejection\",\"code\":\"RACE_SHA" +
			"RED_MUTABLE_REJECTED\",\"severity\":\"error\",\"category\":\"race-safety\"" +
			",\"position\":\"compiler\",\"expected_error\":\"shared mutable\"}"),
		"  ],",
		"  \"audit\": [",
		("    {\"requirement\":\"production task scheduler\",\"artifact\":\"compiler" +
			"/compiler_suite_test.go; compiler/runtime/actorsrt/actorsrt_core.go" +
			"\",\"evidence\":\"scheduler fairness, many tasks stress, join, cancel, d" +
			"eadline, select, and task group lifecycle cases ran\",\"result\":\"pass\"" +
			"},"),
		("    {\"requirement\":\"join/cancel/deadline/select/group lifecycle\",\"ar" +
			"tifact\":\"compiler/driver/compiler_suite_test.go; examples/actors/tasks/task_bounde" +
			"d_stress.tetra\",\"evidence\":\"required lifecycle cases cover join, can" +
			"cellation, deadline timeout, cancel-wakes-deadline-join, select read" +
			"iness, task group lifecycle, and nested cancellation propagation\",\"r" +
			"esult\":\"pass\"},"),
		("    {\"requirement\":\"actor mailbox backpressure and failure handling\"" +
			",\"artifact\":\"compiler/driver/compiler_suite_test.go; compiler/compiler_suit" +
			"e_test.go\",\"evidence\":\"actor mailbox backpressure, task actor mailbo" +
			"x handoff, and actor failure handling cases are required\",\"result\":\"" +
			"pass\"},"),
		("    {\"requirement\":\"task/actor/thread-boundary transfer rules\",\"arti" +
			"fact\":\"compiler/tests/ownership; cli/internal/cmd/tetra_suite_test.go\"," +
			"\"evidence\":\"task and actor ownership transfer, resource double join," +
			" and task group use-after-close diagnostics are required cases\",\"res" +
			"ult\":\"pass\"},"),
		("    {\"requirement\":\"race-safety model or conservative rejections\",\"a" +
			"rtifact\":\"compiler/tests/ownership; docs/spec/runtime/actors.md\",\"ev" +
			"idence\":\"shared mutable race-safety rejection is required until a br" +
			"oader race-safe model is implemented\",\"result\":\"pass\"},"),
		("    {\"requirement\":\"stress evidence for tasks, actor messages, cance" +
			"llation storms, and timeouts\",\"artifact\":\"tools/cmd/parallel-product" +
			"ion-smoke\",\"evidence\":\"many tasks stress, many actor messages stress" +
			", actor fanout mailbox drain soak, cancellation storm, timeouts stre" +
			"ss, and actor broker leak cleanup cases are required with bounded me" +
			"tadata\",\"result\":\"pass\"},"),
		("    {\"requirement\":\"safe/unsafe/forbidden parallelism documentation\"" +
			",\"artifact\":\"docs/spec/runtime/actors.md; docs/user/platform/async_a" +
			"ctors_guide.md; docs/spec/runtime/runtime_abi.md; compiler/tests/sem" +
			"antics/semantics_async_ownership_test.go; compiler/tests/safety/effe" +
			"cts/effects_test.go\",\"evidence\":\"documentation defines supported act" +
			"or/task runtime, transfer boundaries, and unsupported guarantees; sa" +
			"fe unsafe forbidden boundary coverage runs compiler tests for allowe" +
			"d immutable task targets, missing runtime/actors effects, unsafe-onl" +
			"y operations, and forbidden mutable actor/task targets\",\"result\":\"pa" +
			"ss\"},"),
		("    {\"requirement\":\"stable parallel diagnostics\",\"artifact\":\"compil" +
			"er/compiler_suite_test.go; compiler/driver/compiler_suite_test.go; compiler" +
			"/tests/ownership/actor_task/actor_task_ownership_test.go; cli/cmd/te" +
			"tra/tetra_suite_test.go\",\"evidence\":\"negative parallel cases require" +
			" stable expected_error evidence for cancellation, deadline, backpres" +
			"sure, invalid handle, double join, use-after-close, transfer, and sh" +
			"ared mutable rejection diagnostics\",\"result\":\"pass\"},"),
		("    {\"requirement\":\"actor benchmark Tier 0/Tier 1 preparation\",\"arti" +
			"fact\":\"compiler/runtime/parallelrt; tools/cmd/parallel-production-s" +
			"moke\",\"evidence\":\"parallelrt evidence emits Tier 0 actor ping-pong, " +
			"fanout/fanin, mailbox throughput, backpressure latency, and zero_cop" +
			"y_move local typed mailbox prep rows with raw artifact references; T" +
			"ier 1 remains preparation-only here, with no benchmark superiority, " +
			"no C++/Rust parity, and no official benchmark claim\",\"result\":\"pass\"" +
			"},"),
		("    {\"requirement\":\"release-gate entrypoint\",\"artifact\":\"scripts/re" +
			"lease/post_v0_4/parallel-production-linux-x64-smoke.sh\",\"evidence\":\"" +
			"parallel production gate must run producer, validator, and artifact " +
			"hash validation\",\"result\":\"pass\"}"),
		"  ]",
		"}",
		"",
	}, "\n")
}
