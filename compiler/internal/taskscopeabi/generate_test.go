package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func repositoryArtifactsV1(t *testing.T) (string, authorityInputsV1, artifactsV1) {
	t.Helper()
	root := filepath.Clean(filepath.Join("..", "..", ".."))
	input, err := loadAuthorityInputsV1(root)
	if err != nil {
		t.Fatal(err)
	}
	artifacts, err := generateArtifactsV1(input)
	if err != nil {
		t.Fatal(err)
	}
	return root, input, artifacts
}

func decodeObjectV1(t *testing.T, raw []byte) map[string]any {
	t.Helper()
	var value map[string]any
	if err := json.Unmarshal(raw, &value); err != nil {
		t.Fatal(err)
	}
	return value
}

func TestScopeLayoutV1(t *testing.T) {
	_, _, artifacts := repositoryArtifactsV1(t)
	contract := decodeObjectV1(t, artifacts.ScopeLayout)
	if contract["schema"] != "tetra.actor.task-scope-layout.v1" ||
		contract["active_contract_sha256"] != structuredActiveSHA256V1 ||
		contract["authored_preimage_sha256"] != structuredAuthoredSHA256V1 ||
		contract["complete_fixed_state_bytes"] != float64(completeFixedStateBytesV1) ||
		contract["dynamic_state_bytes"] != float64(dynamicStateBytesV1) {
		t.Fatalf("scope contract header = %#v", contract)
	}
	mapping := contract["mapping"].(map[string]any)
	if mapping["bytes"] != float64(structuredMappingBytesV1) ||
		len(mapping["regions"].([]any)) != 6 {
		t.Fatalf("scope mapping = %#v", mapping)
	}
	for _, token := range []string{
		"type ActorScopeRegistryV1 struct",
		"type ActorScopeOwnerV1 struct",
		"type TaskScopeRowV1 struct",
		"TaskScopePhysicalContractSHA256V1",
	} {
		if !bytes.Contains(artifacts.ScopeLayoutGo, []byte(token)) {
			t.Fatalf("generated scope layout omits %q", token)
		}
	}
}

func TestMembershipLayoutV1(t *testing.T) {
	_, _, artifacts := repositoryArtifactsV1(t)
	contract := decodeObjectV1(t, artifacts.Membership)
	record := contract["record"].(map[string]any)
	if contract["schema"] != "tetra.actor.task-scope-membership-layout.v1" ||
		record["size_bytes"] != float64(192) ||
		record["align_bytes"] != float64(64) ||
		len(record["fields"].([]any)) != 15 ||
		len(contract["event_axis"].([]any)) != 6 ||
		len(contract["result_axis"].([]any)) != 7 {
		t.Fatalf("membership contract = %#v", contract)
	}
	rows := strings.Join(stringSliceV1(t, contract["rows"]), "\n")
	for _, required := range []string{
		"membership_state|EMPTY=0|LINKING=1|LIVE=2|TERMINAL_PUBLISHING=3",
		"membership_flags|HANDLE_LIVE=1|AUTO_DROP=2|CAUSE_PUBLISHING=4",
		"task_terminal|event_axis1=EVENT_OBSERVED_UNLINKING",
		"task_terminal|result_axis1=DROP_CLAIMED_CONSUMED",
	} {
		if !strings.Contains(rows, required) {
			t.Fatalf("membership rows omit %q", required)
		}
	}
}

func TestCompletionBitmapLayoutV1(t *testing.T) {
	_, _, artifacts := repositoryArtifactsV1(t)
	contract := decodeObjectV1(t, artifacts.CompletionBitmap)
	record := contract["record"].(map[string]any)
	if contract["schema"] != "tetra.actor.task-scope-completion-bitmap-layout.v1" ||
		contract["task_bits_per_owner"] != float64(4096) ||
		record["count"] != float64(4097) ||
		record["size_bytes"] != float64(576) ||
		len(record["fields"].([]any)) != 4 {
		t.Fatalf("completion contract = %#v", contract)
	}
	rows := strings.Join(stringSliceV1(t, contract["rows"]), "\n")
	for _, required := range []string{
		"completion_index|16|ready_bits|atomic_u64[64]",
		"completion_index|528|reserved_zero|bytes48",
		"completion_index|ready_epoch_evidence_not_bitmap_or_wake_authority",
	} {
		if !strings.Contains(rows, required) {
			t.Fatalf("completion rows omit %q", required)
		}
	}
}

func TestIOBindingLayoutV1(t *testing.T) {
	_, _, artifacts := repositoryArtifactsV1(t)
	contract := decodeObjectV1(t, artifacts.IOBinding)
	record := contract["binding_record"].(map[string]any)
	if contract["schema"] != "tetra.actor.task-scope-io-binding-layout.v1" ||
		contract["active_kernel_layout_sha256"] != kernelActiveSHA256V1 ||
		contract["binding_mapping_bytes"] != float64(kernelBindingBytesV1) ||
		contract["deadline_service_bytes"] != float64(kernelDeadlineBytesV1) ||
		record["count"] != float64(kernelBindingRowsV1) ||
		record["size_bytes"] != float64(64) {
		t.Fatalf("I/O contract = %#v", contract)
	}
	for _, token := range []string{
		"type KernelScopeOperationBindingV1 =",
		"runtimeabi.KernelScopeOperationBindingV1",
		"structured-contracts",
		"func (report ActorSystemLayout) MarshalJSON",
	} {
		if !bytes.Contains(artifacts.IOBindingGo, []byte(token)) {
			t.Fatalf("generated I/O binding omits %q", token)
		}
	}
}

func TestDescriptorIndexV1(t *testing.T) {
	_, _, artifacts := repositoryArtifactsV1(t)
	contract := decodeObjectV1(t, artifacts.DescriptorIndex)
	entries := contract["entries"].([]any)
	if contract["binding_count"] != float64(kernelBindingRowsV1) ||
		len(entries) != kernelBindingRowsV1 {
		t.Fatalf("descriptor index count = %d", len(entries))
	}
	wants := []struct {
		index           int
		bindingRow      float64
		descriptorIndex float64
		kind            string
	}{
		{0, 0, 0, "reactor"},
		{32767, 32767, 32767, "reactor"},
		{32768, 32768, 0, "blocking"},
		{33023, 33023, 255, "blocking"},
	}
	for _, want := range wants {
		entry := entries[want.index].(map[string]any)
		if entry["binding_row"] != want.bindingRow ||
			entry["descriptor_index"] != want.descriptorIndex ||
			entry["descriptor_kind"] != want.kind {
			t.Fatalf("descriptor entry %d = %#v", want.index, entry)
		}
	}
	independent := make([]any, kernelBindingRowsV1)
	for row := kernelBindingRowsV1 - 1; row >= 0; row-- {
		kind := "reactor"
		index := row
		if row >= 32768 {
			kind = "blocking"
			index = row - 32768
		}
		independent[row] = map[string]any{
			"binding_row": row, "descriptor_index": index, "descriptor_kind": kind,
		}
	}
	first, err := canonicalJSONV1(descriptorIndexEntriesV1())
	if err != nil {
		t.Fatal(err)
	}
	second, err := canonicalJSONV1(independent)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(first, second) {
		t.Fatal("independent descriptor-index generators disagree")
	}
}

func TestSourceAPIV1(t *testing.T) {
	_, _, artifacts := repositoryArtifactsV1(t)
	contract := decodeObjectV1(t, artifacts.SourceAPI)
	if contract["schema"] != "tetra.actor.task-scope-source-api.v1" ||
		contract["declared_runtime_source_api_sha256"] != actorSourceRuntimeSHA256V1 ||
		contract["source_contract_preimage_sha256"] != actorSourcePreimageSHA256V1 ||
		contract["object_contract_sha256"] != structuredActiveSHA256V1 ||
		contract["object_kind"] != float64(26) ||
		contract["requirement_bit"] != float64(14) {
		t.Fatalf("source contract = %#v", contract)
	}
	if got := len(contract["source_rows"].([]any)); got != 89 {
		t.Fatalf("source row count = %d, want 89", got)
	}
	callRows := strings.Join(stringSliceV1(t, contract["call_abi_rows"]), "\n")
	objectRows := strings.Join(stringSliceV1(t, contract["object_contract_rows"]), "\n")
	for _, required := range []string{
		"task_scope_open_header|size=32|align=8",
		"TaskAcquireOutcomeV1|COMPLETED=0|PENDING=1|TIMED_OUT=2",
	} {
		if !strings.Contains(callRows, required) {
			t.Fatalf("CallABI projection omits %q", required)
		}
	}
	if !strings.Contains(objectRows, "kind|26=ACTOR_STRUCTURED_SCOPE") ||
		!strings.Contains(objectRows, "requirement_bit|14=STRUCTURED_SCOPE") {
		t.Fatalf("object projection = %q", objectRows)
	}
}

func TestScopeLayoutRejectsEverySelectedMutationV1(t *testing.T) {
	_, input, _ := repositoryArtifactsV1(t)
	structured, err := extractCanonicalPreimageV1(input.StructuredScope, structuredSelectorV1)
	if err != nil {
		t.Fatal(err)
	}
	selected := append([]string(nil), requiredStructuredRowsV1...)
	for _, spec := range structuredRecordSpecsV1 {
		header := spec.Name + "|size=" + decimalV1(spec.Size) +
			"|align=" + decimalV1(spec.Align)
		if spec.Count > 1 {
			header += "|count=" + decimalV1(spec.Count)
		}
		selected = append(selected, header)
		for _, field := range spec.Fields {
			selected = append(selected, spec.Name+"|"+decimalV1(field.Offset)+"|"+
				field.Name+"|"+field.Type)
		}
	}
	for index, row := range selected {
		if !bytes.Contains(structured, []byte(row+"\n")) {
			t.Fatalf("selected mutation row is absent: %q", row)
		}
		mutated := input
		mutated.StructuredScope = bytes.Replace(
			input.StructuredScope,
			[]byte(row+"\n"),
			[]byte(row+"_MUTATED\n"),
			1,
		)
		if _, err := generateArtifactsV1(mutated); err == nil {
			t.Fatalf("selected structured mutation %d was accepted: %q", index, row)
		}
	}
	for _, rejected := range []string{
		"global_8192_scope_pool=true",
		"scope_waiter=true",
		"WAIT_SCOPE=true",
		"single_terminal_axis=true",
		"state_owner_sidecar=true",
		"ordinary_TIMER_deadline=true",
	} {
		mutated := input
		const finalRow = "compatibility|TaskScope_typed_E=false|" +
			"detached_Task=false|scope_TLS=false\n"
		mutated.StructuredScope = bytes.Replace(
			input.StructuredScope,
			[]byte(finalRow),
			[]byte(finalRow+rejected+"\n"),
			1,
		)
		if _, err := generateArtifactsV1(mutated); err == nil {
			t.Fatalf("rejected alternative %q was accepted", rejected)
		}
	}
}

func TestIOBindingRejectsEveryFieldAndStateMutationV1(t *testing.T) {
	_, input, _ := repositoryArtifactsV1(t)
	selected := []string{
		"KernelScopeOperationBindingV1|size=64|align=64|count=33024|" +
			"mapping_bytes=2113536",
		"KernelScopeBindingControlV1|state_bits0_to7|reserved_zero_bits8_to15|" +
			"generation_bits16_to63",
		"KernelScopeBindingStateV1|FREE=0|BINDING=1|BOUND=2|COMPLETION_READY=3|" +
			"CONSUMING=4|UNBINDING=5|RETIRED=6",
		"KernelScopeBindingRangeV1|reactor_rows0_to32767|blocking_rows32768_to33023",
		"KernelDeadlineServiceV1|size=548864|align=4096|owner_count=4097|" +
			"one_timerfd_one_private_control_eventfd_two_internal_READ_registrations",
	}
	for _, field := range kernelBindingSpecV1.Fields {
		selected = append(selected, kernelBindingSpecV1.Name+"|"+
			decimalV1(field.Offset)+"|"+field.Name+"|"+field.Type)
	}
	for index, row := range selected {
		mutated := input
		mutated.ExecutionKernel = bytes.Replace(
			input.ExecutionKernel,
			[]byte(row+"\n"),
			[]byte(row+"_MUTATED\n"),
			1,
		)
		if bytes.Equal(mutated.ExecutionKernel, input.ExecutionKernel) {
			t.Fatalf("Kernel mutation row is absent: %q", row)
		}
		if _, err := generateArtifactsV1(mutated); err == nil {
			t.Fatalf("selected Kernel mutation %d was accepted: %q", index, row)
		}
	}
}

func TestSourceAPIRejectsEveryCanonicalRowMutationV1(t *testing.T) {
	_, input, _ := repositoryArtifactsV1(t)
	preimage, err := extractCanonicalPreimageV1(input.ActorLanguage, actorSourceSelectorV1)
	if err != nil {
		t.Fatal(err)
	}
	for index, row := range parseRowsV1(preimage) {
		mutated := input
		mutated.ActorLanguage = bytes.Replace(
			input.ActorLanguage,
			[]byte(row+"\n"),
			[]byte(row+"_MUTATED\n"),
			1,
		)
		if _, err := generateArtifactsV1(mutated); err == nil {
			t.Fatalf("source row mutation %d was accepted: %q", index, row)
		}
	}
}

func TestScopeLayoutGeneratedRepositoryArtifactsCurrentV1(t *testing.T) {
	root, _, artifacts := repositoryArtifactsV1(t)
	checks := map[string][]byte{
		"compiler/internal/actorsrt/task_scope_layout_v1.go":                artifacts.ScopeLayoutGo,
		"compiler/internal/actorsrt/task_scope_io_binding_v1.go":            artifacts.IOBindingGo,
		"docs/contracts/actors/task-scope-layout.v1.json":                   artifacts.ScopeLayout,
		"docs/contracts/actors/task-scope-membership-layout.v1.json":        artifacts.Membership,
		"docs/contracts/actors/task-scope-completion-bitmap-layout.v1.json": artifacts.CompletionBitmap,
		"docs/contracts/actors/task-scope-io-binding-layout.v1.json":        artifacts.IOBinding,
		"docs/contracts/actors/task-scope-kernel-descriptor-index.v1.json":  artifacts.DescriptorIndex,
		"docs/contracts/actors/task-scope-source-api.v1.json":               artifacts.SourceAPI,
		"docs/contracts/actors/task-result-transfer-plan.v1.json":           artifacts.ResultTransfer,
	}
	for relative, want := range checks {
		got, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(relative)))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, want) {
			t.Fatalf("generated artifact %s is stale", relative)
		}
		if strings.HasSuffix(relative, ".json") {
			var value any
			if err := json.Unmarshal(got, &value); err != nil {
				t.Fatal(err)
			}
			canonical, err := canonicalJSONV1(value)
			if err != nil || !bytes.Equal(got, canonical) {
				t.Fatalf("generated artifact %s is not canonical: %v", relative, err)
			}
		}
	}
}

func TestResultTransferPlanLayoutV1(t *testing.T) {
	_, _, artifacts := repositoryArtifactsV1(t)
	contract := decodeObjectV1(t, artifacts.ResultTransfer)
	fields := contract["fields"].(map[string]any)
	if contract["schema"] != "tetra.actor.task-result-transfer-plan.v1" ||
		contract["canonical_preimage_sha256"] != transferPreimageSHA256V1 ||
		fields["max_unique_entries"] != "256" ||
		fields["max_logical_bytes"] != "8388608" ||
		fields["transfer_kind"] != "TASK_RESULT_3" {
		t.Fatalf("result transfer contract = %#v", contract)
	}
}

func stringSliceV1(t *testing.T, value any) []string {
	t.Helper()
	values := value.([]any)
	result := make([]string, len(values))
	for index, item := range values {
		result[index] = item.(string)
	}
	return result
}

func decimalV1(value uint64) string {
	const digits = "0123456789"
	if value == 0 {
		return "0"
	}
	var buffer [20]byte
	index := len(buffer)
	for value != 0 {
		index--
		buffer[index] = digits[value%10]
		value /= 10
	}
	return string(buffer[index:])
}
