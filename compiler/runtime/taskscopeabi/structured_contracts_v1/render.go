package structuredcontractsv1

import (
	"strconv"
	"strings"
)

type fieldJSONV1 struct {
	Name        string `json:"name"`
	OffsetBytes uint64 `json:"offset_bytes"`
	SizeBytes   uint64 `json:"size_bytes"`
	Type        string `json:"type"`
}

type recordJSONV1 struct {
	AlignBytes   uint64        `json:"align_bytes"`
	Count        uint64        `json:"count"`
	Fields       []fieldJSONV1 `json:"fields"`
	Name         string        `json:"name"`
	PhysicalName string        `json:"physical_name"`
	SizeBytes    uint64        `json:"size_bytes"`
}

type regionJSONV1 struct {
	Bytes       uint64 `json:"bytes"`
	Count       uint64 `json:"count"`
	Name        string `json:"name"`
	OffsetBytes uint64 `json:"offset_bytes"`
	StrideBytes uint64 `json:"stride_bytes"`
}

type descriptorEntryV1 struct {
	BindingRow      uint64 `json:"binding_row"`
	DescriptorIndex uint64 `json:"descriptor_index"`
	DescriptorKind  string `json:"descriptor_kind"`
}

func recordJSONOfV1(record RecordV1) recordJSONV1 {
	fields := make([]fieldJSONV1, 0, len(record.Fields))
	for _, field := range record.Fields {
		fields = append(fields, fieldJSONV1{field.Name, field.Offset, field.Size, field.Type})
	}
	return recordJSONV1{
		AlignBytes: record.Align, Count: record.Count, Fields: fields,
		Name: record.GoName, PhysicalName: record.Name, SizeBytes: record.Size,
	}
}

func selectRowsV1(rows []string, prefixes ...string) []string {
	selected := []string{}
	for _, row := range rows {
		for _, prefix := range prefixes {
			if strings.HasPrefix(row, prefix) {
				selected = append(selected, row)
				break
			}
		}
	}
	return selected
}

type docV1 struct {
	dst   *[]byte
	value any
}

func renderV1(blocks BlocksV1, d DerivedV1, pins PinsV1) (ArtifactsV1, error) {
	records := make([]recordJSONV1, 0, 3)
	for _, record := range d.Records[:3] {
		records = append(records, recordJSONOfV1(record))
	}
	regions := make([]regionJSONV1, 0, len(d.Regions))
	for _, region := range d.Regions {
		regions = append(regions, regionJSONV1{
			region.Bytes, region.Count, region.Name, region.Offset, region.Stride,
		})
	}
	documents := []docV1{}
	var artifacts ArtifactsV1
	documents = append(documents, docV1{&artifacts.ScopeLayout, map[string]any{
		"abi_version":                1,
		"active_contract_sha256":     pins.StructuredActive,
		"authored_preimage_sha256":   SHA256HexV1(blocks.Structured),
		"complete_fixed_state_bytes": d.CompleteFixedBytes,
		"dynamic_state_bytes":        d.DynamicStateBytes,
		"mapping": map[string]any{
			"alignment_bytes": d.Records[0].Align, "bytes": d.MappingBytes, "regions": regions,
		},
		"physical_rows":     d.StructuredRows,
		"records":           records,
		"schema":            "tetra.actor.task-scope-layout.v1",
		"source_api_sha256": pins.RuntimeSourceAPI,
		"target":            "linux-x64",
	}})
	documents = append(documents, docV1{&artifacts.Membership, map[string]any{
		"active_contract_sha256": pins.StructuredActive,
		"event_axis":             d.EventAxis,
		"record":                 recordJSONOfV1(d.Records[3]),
		"result_axis":            d.ResultAxis,
		"rows": selectRowsV1(d.StructuredRows, "scope_membership|", "membership_",
			"result_reservation|", "task_terminal|"),
		"schema": "tetra.actor.task-scope-membership-layout.v1",
	}})
	documents = append(documents, docV1{&artifacts.CompletionBitmap, map[string]any{
		"active_contract_sha256": pins.StructuredActive,
		"record":                 recordJSONOfV1(d.Records[4]),
		"rows":                   selectRowsV1(d.StructuredRows, "completion_index|"),
		"schema":                 "tetra.actor.task-scope-completion-bitmap-layout.v1",
		"task_bits_per_owner":    d.TaskBitsPerOwner,
	}})
	documents = append(documents, docV1{&artifacts.IOBinding, map[string]any{
		"active_kernel_layout_sha256":   pins.KernelActive,
		"authored_kernel_layout_sha256": SHA256HexV1(blocks.Kernel),
		"binding_mapping_bytes":         d.BindingMappingBytes,
		"binding_record":                recordJSONOfV1(d.Binding),
		"deadline_service_bytes":        d.Deadline.Bytes,
		"kernel_rows": selectRowsV1(d.KernelRows, "ScopeRefV1|",
			"ScopeRefOwnerMajorInvariantV1|", "KernelScopeOperationBindingV1|",
			"KernelScopeBinding", "KernelDeadline"),
		"schema":                     "tetra.actor.task-scope-io-binding-layout.v1",
		"structured_contract_sha256": pins.StructuredActive,
	}})
	entries := make([]descriptorEntryV1, 0, d.Binding.Count)
	for row := uint64(0); row < d.ReactorRows; row++ {
		entries = append(entries, descriptorEntryV1{row, row, "reactor"})
	}
	for ordinal := uint64(0); ordinal < d.BlockingRows; ordinal++ {
		entries = append(entries, descriptorEntryV1{d.ReactorRows + ordinal, ordinal, "blocking"})
	}
	format := func(value uint64) string { return strconv.FormatUint(value, 10) }
	documents = append(documents, docV1{&artifacts.DescriptorIndex, map[string]any{
		"binding_count":         d.Binding.Count,
		"binding_mapping_bytes": d.BindingMappingBytes,
		"entries":               entries,
		"formula": []string{
			"reactor_descriptor_ordinal=0.." + format(d.ReactorRows-1) +
				" -> binding_row=ordinal",
			"blocking_descriptor_ordinal=0.." + format(d.BlockingRows-1) +
				" -> binding_row=" + format(d.ReactorRows) + "+ordinal",
		},
		"schema": "tetra.actor.task-scope-kernel-descriptor-index.v1",
	}})
	documents = append(documents, docV1{&artifacts.SourceAPI, map[string]any{
		"call_abi_rows": selectRowsV1(d.ActorPhysicalRows, "task_scope_ref|", "task_handle|",
			"task_scope_open_header|", "task_spawn_result_header|", "task_result_header|",
			"task_acquire_result_header|", "task_scope_state_header|", "TaskScope",
			"TaskSpawn", "TaskTerminal", "TaskCancel", "TaskTransfer", "TaskAcquire",
			"task_acquire_", "transfer_map|"),
		"declared_runtime_source_api_sha256": pins.RuntimeSourceAPI,
		"object_contract_rows": selectRowsV1(d.ObjectRows, "kind|26=",
			"structured_scope_digest_source|", "requirement_bit|14=",
			"requirement_emit|STRUCTURED_SCOPE=", "bit_closure|STRUCTURED_SCOPE=",
			"required_row_projection|STRUCTURED_SCOPE="),
		"object_contract_sha256":          pins.StructuredActive,
		"object_kind":                     d.ObjectKind,
		"requirement_bit":                 d.RequirementBit,
		"schema":                          "tetra.actor.task-scope-source-api.v1",
		"source_contract_preimage_sha256": SHA256HexV1(blocks.ActorSource),
		"source_rows":                     d.ActorSourceRows,
	}})
	documents = append(documents, docV1{&artifacts.ResultTransfer, map[string]any{
		"canonical_preimage_sha256": SHA256HexV1(blocks.Transfer),
		"fields":                    d.TransferFields,
		"rows":                      d.TransferRows,
		"schema":                    "tetra.actor.task-result-transfer-plan.v1",
	}})
	for _, document := range documents {
		raw, err := canonicalV1(document.value)
		if err != nil {
			return ArtifactsV1{}, rejectV1("RENDER", "%v", err)
		}
		*document.dst = raw
	}
	return artifacts, nil
}
