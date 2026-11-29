package main

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	sc "tetra_language/compiler/internal/taskscopeabi/structured_contracts_v1"
)

// structuredMutationV1 replaces one authority row fragment.
type structuredMutationV1 struct {
	rule, name, doc, old, new, code string
}

const (
	docStructuredV1 = "structured"
	docKernelV1     = "kernel"
)

func toIndependentInputV1(input authorityInputsV1) sc.InputsV1 {
	return sc.InputsV1{
		ActorLanguage: input.ActorLanguage, StructuredScope: input.StructuredScope,
		ExecutionKernel: input.ExecutionKernel, ObjectContract: input.ObjectContract,
		DigestSuccessor: input.DigestSuccessor,
	}
}

func applyStructuredMutationV1(t *testing.T, input authorityInputsV1,
	mutation structuredMutationV1) authorityInputsV1 {
	t.Helper()
	target := &input.StructuredScope
	if mutation.doc == docKernelV1 {
		target = &input.ExecutionKernel
	}
	if count := bytes.Count(*target, []byte(mutation.old)); count != 1 {
		t.Fatalf("%s: anchor %q occurs %d times", mutation.name, mutation.old, count)
	}
	*target = bytes.Replace(*target, []byte(mutation.old), []byte(mutation.new), 1)
	return input
}

// requireBothGeneratorsRejectV1 requires generator A, generator B under the
// frozen pins and generator B with every block digest re-pinned to reject the
// mutation, and both B runs to report the stable rule code.
func requireBothGeneratorsRejectV1(t *testing.T, mutations []structuredMutationV1) {
	t.Helper()
	_, input, _ := repositoryArtifactsV1(t)
	for _, mutation := range mutations {
		mutated := applyStructuredMutationV1(t, input, mutation)
		if _, err := generateArtifactsV1(mutated); err == nil {
			t.Errorf("rule %s %s: generator A accepted the mutation", mutation.rule,
				mutation.name)
		}
		independent := toIndependentInputV1(mutated)
		_, err := sc.RegenerateV1(independent)
		if code := sc.RejectionCodeV1(err); code != mutation.code {
			t.Errorf("rule %s %s: generator B frozen pins got %v, want %s", mutation.rule,
				mutation.name, err, mutation.code)
		}
		repinned, pins, err := sc.RepinV1(independent)
		if err != nil {
			t.Fatalf("%s: repin: %v", mutation.name, err)
		}
		_, err = sc.RegenerateWithPinsV1(repinned, pins)
		if code := sc.RejectionCodeV1(err); code != mutation.code {
			t.Errorf("rule %s %s: generator B re-pinned got %v, want %s", mutation.rule,
				mutation.name, err, mutation.code)
		}
	}
	t.Logf("%d mutations rejected by both generators", len(mutations))
}

func TestStructuredContractsV1ReportBindsGeneratedArtifacts(t *testing.T) {
	root, _, artifacts := repositoryArtifactsV1(t)
	report, err := sc.BuildReportV1(root)
	if err != nil {
		t.Fatal(err)
	}
	const actors = "docs/contracts/actors/"
	generated := map[string][]byte{
		sc.ScopeLayoutGoPathV1:                                 artifacts.ScopeLayoutGo,
		sc.IOBindingGoPathV1:                                   artifacts.IOBindingGo,
		actors + "task-scope-layout.v1.json":                   artifacts.ScopeLayout,
		actors + "task-scope-membership-layout.v1.json":        artifacts.Membership,
		actors + "task-scope-completion-bitmap-layout.v1.json": artifacts.CompletionBitmap,
		actors + "task-scope-io-binding-layout.v1.json":        artifacts.IOBinding,
		actors + "task-scope-kernel-descriptor-index.v1.json":  artifacts.DescriptorIndex,
		actors + "task-scope-source-api.v1.json":               artifacts.SourceAPI,
		actors + "task-result-transfer-plan.v1.json":           artifacts.ResultTransfer,
	}
	if len(report.Artifacts) != len(generated) {
		t.Fatalf("report binds %d artifacts, generator A writes %d", len(report.Artifacts),
			len(generated))
	}
	for _, artifact := range report.Artifacts {
		raw, ok := generated[artifact.Path]
		if !ok || artifact.SHA256 != sc.SHA256HexV1(raw) || artifact.Bytes != len(raw) {
			t.Errorf("%s: report sha256 %s does not bind generator A bytes", artifact.Path,
				artifact.SHA256)
		}
		disk, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(artifact.Path)))
		if err != nil || !bytes.Equal(disk, raw) {
			t.Errorf("%s: repository bytes differ from generator A", artifact.Path)
		}
	}
	if len(report.Authorities) != 5 || len(report.Equations) == 0 {
		t.Fatalf("report authorities %d, equations %d", len(report.Authorities),
			len(report.Equations))
	}
	for _, authority := range report.Authorities {
		for _, block := range authority.Blocks {
			if !block.DigestVerified {
				t.Errorf("%s %s: digest not verified", authority.Path, block.Selector)
			}
		}
	}
	for _, equation := range report.Equations {
		if !equation.Pass {
			t.Errorf("equation %s fails: %s", equation.Name, equation.Expression)
		}
	}
}

func TestStructuredContractsV1IndependentRowsMatchGenerator(t *testing.T) {
	_, input, artifacts := repositoryArtifactsV1(t)
	independent, err := sc.RegenerateV1(toIndependentInputV1(input))
	if err != nil {
		t.Fatal(err)
	}
	pairs := map[string][2][]byte{
		"scope_layout":      {artifacts.ScopeLayout, independent.ScopeLayout},
		"membership":        {artifacts.Membership, independent.Membership},
		"completion_bitmap": {artifacts.CompletionBitmap, independent.CompletionBitmap},
		"io_binding":        {artifacts.IOBinding, independent.IOBinding},
		"descriptor_index":  {artifacts.DescriptorIndex, independent.DescriptorIndex},
		"source_api":        {artifacts.SourceAPI, independent.SourceAPI},
		"result_transfer":   {artifacts.ResultTransfer, independent.ResultTransfer},
	}
	for name, pair := range pairs {
		if len(pair[0]) == 0 || !bytes.Equal(pair[0], pair[1]) {
			t.Errorf("%s: generator A %d bytes, generator B %d bytes", name, len(pair[0]),
				len(pair[1]))
		}
	}
	if err := sc.CheckScopeLayoutGoV1(artifacts.ScopeLayoutGo, independent); err != nil {
		t.Errorf("generator A scope layout Go: %v", err)
	}
	if err := sc.CheckIOBindingGoV1(artifacts.IOBindingGo, independent); err != nil {
		t.Errorf("generator A io binding Go: %v", err)
	}
}

func TestStructuredContractsV1RejectsRejectedAlternatives(t *testing.T) {
	const (
		compat   = "compatibility|global_8192_scope_pool=false|scope_waiter=false|"
		waitKind = "coordinator_wait_target|same_ActorWaitTargetV1_32_byte_shape|"
		join     = "coordinator_wait_target|TASK_JOIN=Task_slot_plus_one_full_Task_generation_"
		scope    = "coordinator_wait_target|TASK_SCOPE=owner_major_scope_row_ordinal_plus_one_"
		binding  = "KernelScopeOperationBindingV1|size=64|align=64|"
		service  = "KernelDeadlineServiceV1|size=548864|align=4096|owner_count=4097|"
		foreign  = "task_terminal|foreign_publisher_never_reads_TaskJoinWaiter_or_releases_receipt"
		cleanup  = "scope_row|296|task_domain_cleanup_cursor|u32\n"
		reserved = "scope_row|300|reserved_zero|bytes20\n"
	)
	requireBothGeneratorsRejectV1(t, []structuredMutationV1{
		{"1,2", "global_pool_compatibility", docStructuredV1, compat,
			"compatibility|global_8192_scope_pool=true|scope_waiter=false|", "R2_GLOBAL_POOL"},
		{"1,2", "global_pool_rows", docStructuredV1, "scopes_per_owner=32|scope_rows=131104|",
			"scopes_per_owner=32|scope_rows=8192|", "R2_GLOBAL_POOL"},
		{"2", "binding_rows_262144", docKernelV1, binding + "count=33024|mapping_bytes=2113536",
			binding + "count=262144|mapping_bytes=16777216", "R2_BINDING_ROWS"},
		{"2", "descriptor_index_33280", docKernelV1, "|blocking_rows32768_to33023",
			"|blocking_rows32768_to33279", "R2_INDEX_33280"},
		{"1,2", "scope_waiter", docStructuredV1, compat,
			"compatibility|global_8192_scope_pool=false|scope_waiter=true|", "R2_SCOPE_WAITER"},
		{"1,2", "scope_wait_kind", docStructuredV1, waitKind + "NONE0_TASK_JOIN2_TASK_SCOPE3|",
			waitKind + "NONE0_TASK_JOIN2_SCOPE3|", "R2_SCOPE_WAITER"},
		{"1,2", "single_axis", docStructuredV1, "event_axis1=EVENT_OBSERVED_UNLINKING",
			"event_axis1=TERMINAL_NOTIFIED", "R2_SINGLE_AXIS"},
		{"1,2", "state_owner_sidecar", docStructuredV1, reserved, reserved +
			"scope_state_owner|size=64|align=64|count=131104\n" +
			"scope_state_owner|0|state|atomic_u64\n", "R2_STATE_OWNER_SIDECAR"},
		{"1,2", "local_binding_field", docStructuredV1, "scope_row|216|io_binding_head|u64",
			"scope_row|216|io_binding_head|KernelScopeOperationBindingV1", "R2_LOCAL_BINDING"},
		{"1,2", "local_binding_reuse", docStructuredV1,
			"scope_io_binding|descriptor_reuse_only_after_binding_FREE_or_RETIRED",
			"scope_io_binding|descriptor_reuse_local_binding_copy", "R2_LOCAL_BINDING"},
		{"1,2", "ordinary_timer_deadline", docKernelV1,
			service + "one_timerfd_one_private_control_eventfd_two_internal_READ_registrations",
			service + "per_scope_ordinary_Reactor_TIMER_descriptor", "R2_TIMER_DEADLINE"},
		{"1", "second_waiter_ticket", docKernelV1, "|no_second_thread_reactor_waiter_ticket",
			"|second_thread_reactor_waiter_ticket", "R1_SECOND_WAITER"},
		{"1", "digest_inferred_layout", docStructuredV1, "scope_row|16|admission|atomic_u64\n",
			"", "R3_OFFSET"},
		{"4", "join_zero_identity", docStructuredV1, join, "coordinator_wait_target|TASK_JOIN=" +
			"zero_identity_", "R4_JOIN_IDENTITY"},
		{"4", "join_mixed_identity", docStructuredV1, join, "coordinator_wait_target|" +
			"TASK_JOIN=Task_slot_plus_one_full_scope_generation_", "R4_JOIN_IDENTITY"},
		{"4", "scope_zero_identity", docStructuredV1, scope, "coordinator_wait_target|" +
			"TASK_SCOPE=zero_", "R4_SCOPE_IDENTITY"},
		{"4", "scope_mixed_identity", docStructuredV1, scope, "coordinator_wait_target|" +
			"TASK_SCOPE=Task_slot_plus_one_", "R4_SCOPE_IDENTITY"},
		{"4", "mailbox_nonzero_target", docStructuredV1, "|MAILBOX1_invalid\n",
			"|MAILBOX1_target_nonzero\n", "R4_MAILBOX"},
		{"4", "foreign_join_payload", docStructuredV1, foreign,
			"task_terminal|foreign_publisher_reads_TaskJoinWaiter_payload",
			"R4_FOREIGN_JOIN_PAYLOAD"},
		{"4", "scope_row_actor_waiter", docStructuredV1, cleanup,
			"scope_row|296|actor_waiter_word|u32\n", "R4_SCOPE_ROW_WAITER"},
	})
}

func TestStructuredContractsV1BothGeneratorsRejectEveryMutation(t *testing.T) {
	const (
		binding = "KernelScopeOperationBindingV1|size=64|align=64|count=33024|"
		sha     = "0fd516062ea487887cfbf2e5482d90b27158c43478272b373cc4b391edb09bb9"
		plan    = "95c141978ce84dbd869dcfd70cbd4a3ed28e6786d759e7e4e8890b832ebd0b20"
	)
	requireBothGeneratorsRejectV1(t, []structuredMutationV1{
		{"3", "owner_count", docStructuredV1, "scope_owner|size=256|align=64|count=4097",
			"scope_owner|size=256|align=64|count=4096", "R3_COUNT"},
		{"3", "scope_row_size", docStructuredV1, "scope_row|size=320|align=64|",
			"scope_row|size=384|align=64|", "R3_SIZE"},
		{"3", "membership_align", docStructuredV1, "scope_membership|size=192|align=64|",
			"scope_membership|size=192|align=32|", "R3_ALIGN"},
		{"3", "field_offset", docStructuredV1, "scope_row|16|admission|atomic_u64\n",
			"scope_row|24|admission|atomic_u64\n", "R3_OFFSET"},
		{"3", "reserved_bytes", docStructuredV1, "scope_row|300|reserved_zero|bytes20\n",
			"scope_row|300|reserved_zero|bytes24\n", "R3_SIZE"},
		{"3", "mapping_sum", docStructuredV1, "zero_tail_bytes=1216|total=46153728",
			"zero_tail_bytes=1216|total=46157824", "R3_MAPPING"},
		{"3", "index_range", docKernelV1, "reactor_rows0_to32767|",
			"reactor_rows0_to32766|", "R3_INDEX_RANGE"},
		{"3", "binding_state", docKernelV1, "KernelScopeBindingStateV1|FREE=0|BINDING=1|",
			"KernelScopeBindingStateV1|FREE=1|BINDING=0|", "R3_STATE"},
		{"3", "operation_kind", docStructuredV1, "|TASK=2|COORDINATOR=3\n",
			"|TASK=2|COORDINATOR=4\n", "R3_OPERATION_KIND"},
		{"3", "source_api_digest", docStructuredV1, "endian=little\nsource_api_sha256=" + sha,
			"endian=little\nsource_api_sha256=" + sha[:63] + "a", "R3_DIGEST"},
		{"3", "transfer_plan_digest", docStructuredV1, "transfer_plan_sha256=" + plan,
			"transfer_plan_sha256=" + plan[:63] + "1", "R3_DIGEST"},
		{"5", "scope_mapping", docStructuredV1, "scope_registry|48|mapping_bytes|u64=46153728",
			"scope_registry|48|mapping_bytes|u64=46157824", "R5_SCOPE_MAPPING"},
		{"5", "binding_mapping", docKernelV1, binding + "mapping_bytes=2113536",
			binding + "mapping_bytes=2129920", "R5_BINDING_MAPPING"},
		{"5", "task_join_waiter", docStructuredV1, "coordinator_wait_target|TASK_JOIN=Task_slot_",
			"coordinator_wait_target|TASK_JOIN=owner_major_scope_row_", "R4_JOIN_IDENTITY"},
		{"5", "deadline_service_size", docKernelV1, "KernelDeadlineServiceV1|size=548864|",
			"KernelDeadlineServiceV1|size=552960|", "R5_DEADLINE_SERVICE"},
		{"5", "deadline_heap_offset", docKernelV1, "KernelDeadlineHeapV1|offset=528512|",
			"KernelDeadlineHeapV1|offset=528640|", "R5_DEADLINE_SERVICE"},
	})
}

// selectedRecordSweepV1 builds one offset mutation per selected field row, one
// size mutation per reserved byte run and one size, alignment and count
// mutation per selected record header.
func selectedRecordSweepV1(t *testing.T, input authorityInputsV1) []structuredMutationV1 {
	t.Helper()
	field := regexp.MustCompile(`^(scope_registry|scope_owner|scope_row|scope_membership|` +
		`completion_index|KernelScopeOperationBindingV1)\|([0-9]+)\|([a-z0-9_]+)\|(.+)$`)
	header := regexp.MustCompile(`^(scope_registry|scope_owner|scope_row|scope_membership|` +
		`completion_index|KernelScopeOperationBindingV1)\|size=([0-9]+)\|align=([0-9]+)` +
		`(\|count=([0-9]+))?`)
	reserved := regexp.MustCompile(`^bytes([0-9]+)$`)
	var sweep []structuredMutationV1
	for _, source := range []struct {
		doc string
		raw []byte
	}{{docStructuredV1, input.StructuredScope}, {docKernelV1, input.ExecutionKernel}} {
		for _, row := range strings.Split(string(source.raw), "\n") {
			if bytes.Count(source.raw, []byte("\n"+row+"\n")) != 1 {
				continue
			}
			add := func(name, replacement string) {
				sweep = append(sweep, structuredMutationV1{"3", name + ":" + row, source.doc,
					"\n" + row + "\n", "\n" + replacement + "\n", ""})
			}
			if match := field.FindStringSubmatch(row); match != nil {
				offset, _ := strconv.ParseUint(match[2], 10, 64)
				add("offset", match[1]+"|"+strconv.FormatUint(offset+4, 10)+"|"+match[3]+
					"|"+match[4])
				if size := reserved.FindStringSubmatch(match[4]); size != nil {
					bytesN, _ := strconv.ParseUint(size[1], 10, 64)
					add("reserved", match[1]+"|"+match[2]+"|"+match[3]+"|bytes"+
						strconv.FormatUint(bytesN+4, 10))
				}
				continue
			}
			match := header.FindStringSubmatch(row)
			if match == nil {
				continue
			}
			rest := strings.TrimPrefix(row, match[0])
			size, _ := strconv.ParseUint(match[2], 10, 64)
			align, _ := strconv.ParseUint(match[3], 10, 64)
			count := ""
			if match[4] != "" {
				count = match[4]
				value, _ := strconv.ParseUint(match[5], 10, 64)
				add("count", match[1]+"|size="+match[2]+"|align="+match[3]+"|count="+
					strconv.FormatUint(value+1, 10)+rest)
			}
			add("size", match[1]+"|size="+strconv.FormatUint(size+64, 10)+"|align="+
				match[3]+count+rest)
			add("align", match[1]+"|size="+match[2]+"|align="+
				strconv.FormatUint(align*2, 10)+count+rest)
		}
	}
	return sweep
}

func TestStructuredContractsV1BothGeneratorsRejectEverySelectedRecordRow(t *testing.T) {
	_, input, _ := repositoryArtifactsV1(t)
	sweep := selectedRecordSweepV1(t, input)
	if len(sweep) < 100 {
		t.Fatalf("selected record sweep has only %d mutations", len(sweep))
	}
	codes := map[string]int{}
	for _, mutation := range sweep {
		mutated := applyStructuredMutationV1(t, input, mutation)
		if _, err := generateArtifactsV1(mutated); err == nil {
			t.Errorf("%s: generator A accepted the mutation", mutation.name)
		}
		independent := toIndependentInputV1(mutated)
		_, frozenErr := sc.RegenerateV1(independent)
		repinned, pins, err := sc.RepinV1(independent)
		if err != nil {
			t.Fatalf("%s: repin: %v", mutation.name, err)
		}
		_, repinnedErr := sc.RegenerateWithPinsV1(repinned, pins)
		code := sc.RejectionCodeV1(repinnedErr)
		if !strings.HasPrefix(code, "R") || sc.RejectionCodeV1(frozenErr) != code {
			t.Errorf("%s: generator B frozen %v, re-pinned %v", mutation.name, frozenErr,
				repinnedErr)
		}
		codes[code]++
	}
	t.Logf("%d selected record mutations rejected by both generators: %v", len(sweep), codes)
}
