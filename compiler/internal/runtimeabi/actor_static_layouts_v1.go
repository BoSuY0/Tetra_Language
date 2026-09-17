package runtimeabi

// ActorABIFieldV1 is a byte range in a frozen little-endian record. It is not
// a source-visible field and must not permit inspection of opaque source types.
type ActorABIFieldV1 struct {
	Name   string `json:"name"`
	Offset uint32 `json:"offset"`
	Bytes  uint32 `json:"bytes"`
}

type ActorABILayoutV1 struct {
	Name   string            `json:"name"`
	Bytes  uint32            `json:"bytes"`
	Align  uint32            `json:"align"`
	Fields []ActorABIFieldV1 `json:"fields"`
}

// ActorStaticLayoutsV1 returns fresh records. The authoritative sources are
// actor_language_api_v1.md, actor_runtime_v1.md, and actor_task_entry_abi_v1.md.
// Context frame offsets intentionally exclude r15: Kernel owns worker TLS.
func ActorStaticLayoutsV1() []ActorABILayoutV1 {
	return []ActorABILayoutV1{
		{"actor_ref", 16, 8, []ActorABIFieldV1{
			{"actor_slot", 0, 4}, {"route_index", 4, 4}, {"generation", 8, 8},
		}},
		{"actor_entry", 8, 8, []ActorABIFieldV1{
			{"entry_id", 0, 4}, {"reserved_zero", 4, 4},
		}},
		{"task_scope_ref", 16, 8, []ActorABIFieldV1{
			{"row_plus_one", 0, 4}, {"reserved_zero", 4, 4}, {"generation", 8, 8},
		}},
		{"task_handle", 16, 8, []ActorABIFieldV1{
			{"task_slot", 0, 4}, {"route_zero", 4, 4}, {"generation", 8, 8},
		}},
		{"task_entry", 8, 8, []ActorABIFieldV1{
			{"entry_id", 0, 4}, {"reserved_zero", 4, 4},
		}},
		{"instant", 8, 8, []ActorABIFieldV1{{"monotonic_nanoseconds", 0, 8}}},
		{"actor_spawn_result_header", 40, 8, []ActorABIFieldV1{
			{"status", 0, 4}, {"flags", 4, 4}, {"detail", 8, 4},
			{"returned_offset", 12, 4}, {"actor_ref", 16, 16},
			{"total_bytes", 32, 4}, {"reserved_zero", 36, 4},
		}},
		{"receive_result_header", 24, 8, []ActorABIFieldV1{
			{"status", 0, 4}, {"flags", 4, 4}, {"detail", 8, 4},
			{"message_offset", 12, 4}, {"total_bytes", 16, 4}, {"reserved_zero", 20, 4},
		}},
		{"send_result_header", 24, 8, []ActorABIFieldV1{
			{"status", 0, 4}, {"flags", 4, 4}, {"detail", 8, 4},
			{"returned_offset", 12, 4}, {"total_bytes", 16, 4}, {"reserved_zero", 20, 4},
		}},
		{"task_scope_open_header", 32, 8, []ActorABIFieldV1{
			{"status", 0, 4}, {"flags", 4, 4}, {"scope_ref", 8, 16},
			{"reserved_zero", 24, 8},
		}},
		{"task_spawn_result_header", 40, 8, []ActorABIFieldV1{
			{"status", 0, 4}, {"flags", 4, 4}, {"detail", 8, 4},
			{"returned_offset", 12, 4}, {"task_handle", 16, 16},
			{"total_bytes", 32, 4}, {"reserved_zero", 36, 4},
		}},
		{"task_result_header", 32, 8, []ActorABIFieldV1{
			{"terminal", 0, 4}, {"flags", 4, 4}, {"value", 8, 4}, {"cancel_cause", 12, 4},
			{"error_offset", 16, 4}, {"total_bytes", 20, 4}, {"reserved_zero", 24, 8},
		}},
		{"task_acquire_result_header", 48, 8, []ActorABIFieldV1{
			{"outcome", 0, 4}, {"flags", 4, 4}, {"detail", 8, 4},
			{"transfer_failure", 12, 4}, {"task_handle", 16, 16},
			{"result_offset", 32, 4}, {"total_bytes", 36, 4}, {"reserved_zero", 40, 8},
		}},
		{"task_scope_state_header", 16, 8, []ActorABIFieldV1{
			{"outcome", 0, 4}, {"cancel_cause", 4, 4}, {"reserved_zero", 8, 8},
		}},
		{"context_frame", 48, 8, []ActorABIFieldV1{
			{"r14", 0, 8}, {"r13", 8, 8}, {"r12", 16, 8},
			{"rbp", 24, 8}, {"rbx", 32, 8}, {"resume_rip", 40, 8},
		}},
		{"runtime_call", 128, 16, []ActorABIFieldV1{
			{"abi_version", 0, 2}, {"struct_bytes", 2, 2},
			{"operation", 4, 2}, {"flags", 6, 2},
			{"value_frame_ptr", 8, 8}, {"value_frame_bytes", 16, 8},
			{"call_shape_ptr", 24, 8}, {"result_ptr", 32, 8}, {"result_capacity", 40, 8},
			{"primary_ref", 48, 16}, {"secondary_ref", 64, 16}, {"deadline_ns", 80, 8},
			{"entry_id", 88, 4}, {"reserved_zero", 92, 4}, {"call_shape_digest", 96, 32},
		}},
		{"call_shape", 256, 64, []ActorABIFieldV1{
			{"row_version", 0, 2}, {"row_bytes", 2, 2},
			{"operation", 4, 2}, {"entry_kind", 6, 2},
			{"input_value_bytes", 8, 4}, {"input_token_count", 12, 2},
			{"reserved_zero0", 14, 2}, {"result_value_bytes", 16, 4},
			{"result_token_count", 20, 2}, {"result_align", 22, 1},
			{"reserved_zero1", 23, 1}, {"row_flags", 24, 4}, {"reserved_zero2", 28, 4},
			{"source_signature_digest", 32, 32}, {"input_layout_digest", 64, 32},
			{"input_owner_token_digest", 96, 32}, {"result_layout_digest", 128, 32},
			{"result_owner_token_digest", 160, 32}, {"entry_abi_contract_digest", 192, 32},
			{"row_digest", 224, 32},
		}},
	}
}

func ActorStaticLayoutV1(name string) (ActorABILayoutV1, bool) {
	for _, layout := range ActorStaticLayoutsV1() {
		if layout.Name == name {
			return layout, true
		}
	}
	return ActorABILayoutV1{}, false
}
