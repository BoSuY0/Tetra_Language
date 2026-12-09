package semantics

import (
	"strings"
)

type atomicBuiltinValueType struct {
	Suffix   string
	TypeName string
}

var atomicBuiltinValueTypes = []atomicBuiltinValueType{
	{Suffix: "u8", TypeName: "u8"},
	{Suffix: "u16", TypeName: "u16"},
	{Suffix: "i32", TypeName: "i32"},
	{Suffix: "i64", TypeName: "i64"},
	{Suffix: "ptr", TypeName: "ptr"},
}

var atomicBuiltinLoadOrders = []string{"relaxed", "acquire", "seq_cst"}

var atomicBuiltinStoreOrders = []string{"relaxed", "release", "seq_cst"}

var atomicBuiltinReadModifyWriteOrders = []string{
	"relaxed",
	"acquire",
	"release",
	"acq_rel",
	"seq_cst",
}

var atomicBuiltinFenceOrders = []string{
	"relaxed",
	"acquire",
	"release",
	"acq_rel",
	"seq_cst",
}

func addAtomicBuiltinSpecs(specs map[string]funcSigSpec, capMem string) {
	for _, valueType := range atomicBuiltinValueTypes {
		for _, order := range atomicBuiltinLoadOrders {
			name := "core.atomic_load_" + valueType.Suffix + "_" + order
			specs[name] = funcSigSpec{
				ParamTypes:        []string{"ptr", capMem},
				ParamOwnership:    []string{"borrow", ""},
				ParamSlots:        2,
				ReturnType:        valueType.TypeName,
				ReturnSlots:       1,
				ReturnRegionParam: regionNone,
			}
		}
		for _, order := range atomicBuiltinStoreOrders {
			name := "core.atomic_store_" + valueType.Suffix + "_" + order
			specs[name] = funcSigSpec{
				ParamTypes:        []string{"ptr", valueType.TypeName, capMem},
				ParamOwnership:    []string{"borrow", "", ""},
				ParamSlots:        3,
				ReturnType:        valueType.TypeName,
				ReturnSlots:       1,
				ReturnRegionParam: regionNone,
			}
		}
		for _, op := range []string{
			"exchange",
			"fetch_add",
			"fetch_sub",
			"fetch_and",
			"fetch_or",
			"fetch_xor",
		} {
			for _, order := range atomicBuiltinReadModifyWriteOrders {
				name := "core.atomic_" + op + "_" + valueType.Suffix + "_" + order
				specs[name] = funcSigSpec{
					ParamTypes:        []string{"ptr", valueType.TypeName, capMem},
					ParamOwnership:    []string{"borrow", "", ""},
					ParamSlots:        3,
					ReturnType:        valueType.TypeName,
					ReturnSlots:       1,
					ReturnRegionParam: regionNone,
				}
			}
		}
		for _, order := range atomicBuiltinReadModifyWriteOrders {
			name := "core.atomic_compare_exchange_" + valueType.Suffix + "_" + order
			specs[name] = funcSigSpec{
				ParamTypes: []string{
					"ptr",
					valueType.TypeName,
					valueType.TypeName,
					capMem,
				},
				ParamOwnership:    []string{"borrow", "", "", ""},
				ParamSlots:        4,
				ReturnType:        valueType.TypeName,
				ReturnSlots:       1,
				ReturnRegionParam: regionNone,
			}
		}
		for _, order := range atomicBuiltinReadModifyWriteOrders {
			name := "core.atomic_compare_exchange_weak_" + valueType.Suffix + "_" + order
			specs[name] = funcSigSpec{
				ParamTypes: []string{
					"ptr",
					valueType.TypeName,
					valueType.TypeName,
					capMem,
				},
				ParamOwnership:    []string{"borrow", "", "", ""},
				ParamSlots:        4,
				ReturnType:        valueType.TypeName,
				ReturnSlots:       1,
				ReturnRegionParam: regionNone,
			}
		}
	}
	for _, order := range atomicBuiltinFenceOrders {
		name := "core.atomic_fence_" + order
		specs[name] = funcSigSpec{
			ParamTypes:        []string{capMem},
			ParamSlots:        1,
			ReturnType:        "i32",
			ReturnSlots:       1,
			ReturnRegionParam: regionNone,
		}
	}
}

func isCoreAtomicBuiltin(name string) bool {
	return strings.HasPrefix(name, "core.atomic_")
}

func atomicBuiltinDiagnostic(name string) (string, bool) {
	const prefix = "core.atomic_"
	if !strings.HasPrefix(name, prefix) {
		return "", false
	}
	rest := strings.TrimPrefix(name, prefix)
	if strings.HasPrefix(rest, "fence_") {
		order := strings.TrimPrefix(rest, "fence_")
		if !atomicBuiltinOrderKnown(order) {
			return "unsupported atomic memory order '" + order + "'", true
		}
		return "", false
	}
	for _, op := range atomicBuiltinOpPrefixes() {
		if !strings.HasPrefix(rest, op.Prefix) {
			continue
		}
		tail := strings.TrimPrefix(rest, op.Prefix)
		width, order, ok := splitAtomicBuiltinWidthOrder(tail)
		if !ok {
			width, order, ok = splitAtomicBuiltinKnownWidthUnknownOrder(tail)
			if ok {
				return "unsupported atomic memory order '" + order + "'", true
			}
			return "unsupported atomic value width '" + atomicBuiltinDiagnosticWidth(
				tail,
			) + "'", true
		}
		if !atomicBuiltinWidthKnown(width) {
			return "unsupported atomic value width '" + width + "'", true
		}
		if !atomicBuiltinOrderAllowed(op.Name, order) {
			return "atomic " + op.Display + " does not support memory order " + order, true
		}
		return "", false
	}
	if op, ok := atomicBuiltinUnknownOp(rest); ok {
		return "unsupported atomic operation '" + op + "'", true
	}
	return "unsupported atomic builtin '" + name + "'", true
}

type atomicBuiltinOpPrefix struct {
	Prefix  string
	Name    string
	Display string
}

func atomicBuiltinOpPrefixes() []atomicBuiltinOpPrefix {
	return []atomicBuiltinOpPrefix{
		{
			Prefix:  "compare_exchange_weak_",
			Name:    "compare_exchange_weak",
			Display: "compare_exchange_weak",
		},
		{
			Prefix:  "compare_exchange_",
			Name:    "compare_exchange",
			Display: "compare_exchange",
		},
		{Prefix: "fetch_add_", Name: "fetch_add", Display: "fetch_add"},
		{Prefix: "fetch_sub_", Name: "fetch_sub", Display: "fetch_sub"},
		{Prefix: "fetch_and_", Name: "fetch_and", Display: "fetch_and"},
		{Prefix: "fetch_or_", Name: "fetch_or", Display: "fetch_or"},
		{Prefix: "fetch_xor_", Name: "fetch_xor", Display: "fetch_xor"},
		{Prefix: "exchange_", Name: "exchange", Display: "exchange"},
		{Prefix: "store_", Name: "store", Display: "store"},
		{Prefix: "load_", Name: "load", Display: "load"},
	}
}

func splitAtomicBuiltinWidthOrder(tail string) (width string, order string, ok bool) {
	for _, candidate := range atomicBuiltinAllOrders() {
		suffix := "_" + candidate
		if strings.HasSuffix(tail, suffix) {
			return strings.TrimSuffix(tail, suffix), candidate, true
		}
	}
	return "", "", false
}

func splitAtomicBuiltinKnownWidthUnknownOrder(
	tail string,
) (width string, order string, ok bool) {
	for _, valueType := range atomicBuiltinValueTypes {
		prefix := valueType.Suffix + "_"
		if strings.HasPrefix(tail, prefix) {
			return valueType.Suffix, strings.TrimPrefix(tail, prefix), true
		}
	}
	return "", "", false
}

func atomicBuiltinDiagnosticWidth(tail string) string {
	if before, _, ok := strings.Cut(tail, "_"); ok {
		return before
	}
	return tail
}

func atomicBuiltinUnknownOp(rest string) (string, bool) {
	for _, order := range atomicBuiltinAllOrders() {
		beforeOrder := strings.TrimSuffix(rest, "_"+order)
		if beforeOrder == rest {
			continue
		}
		for _, valueType := range atomicBuiltinValueTypes {
			widthSuffix := "_" + valueType.Suffix
			if strings.HasSuffix(beforeOrder, widthSuffix) {
				op := strings.TrimSuffix(beforeOrder, widthSuffix)
				if op != "" {
					return op, true
				}
			}
		}
	}
	return "", false
}

func atomicBuiltinAllOrders() []string {
	return []string{"relaxed", "acquire", "release", "acq_rel", "seq_cst"}
}

func atomicBuiltinWidthKnown(width string) bool {
	for _, valueType := range atomicBuiltinValueTypes {
		if width == valueType.Suffix {
			return true
		}
	}
	return false
}

func atomicBuiltinOrderKnown(order string) bool {
	for _, candidate := range atomicBuiltinAllOrders() {
		if order == candidate {
			return true
		}
	}
	return false
}

func atomicBuiltinOrderAllowed(op string, order string) bool {
	switch op {
	case "load":
		return order == "relaxed" || order == "acquire" || order == "seq_cst"
	case "store":
		return order == "relaxed" || order == "release" || order == "seq_cst"
	case "exchange", "compare_exchange", "compare_exchange_weak",
		"fetch_add", "fetch_sub", "fetch_and", "fetch_or", "fetch_xor":
		return atomicBuiltinOrderKnown(order)
	default:
		return false
	}
}

func builtinNeedsUnsafe(name string, argRegions []int) bool {
	if isCoreAtomicBuiltin(name) {
		return true
	}
	switch name {
	case "core.wasi_preview1",
		"core.__alloc_bytes_internal",
		"core.__shadow_stack_token_internal",
		"core.memrt_allocator",
		"core.allocate_raw",
		"core.borrow_raw",
		"core.free_raw",
		"core.island_new",
		"core.island_reset",
		"core.cap_io",
		"core.cap_mem",
		"core.string_view_u8_unchecked",
		"core.raw_slice_u8_from_parts",
		"core.raw_slice_u16_from_parts",
		"core.raw_slice_i32_from_parts",
		"core.raw_slice_bool_from_parts",
		"core.load_i32",
		"core.store_i32",
		"core.load_u8",
		"core.store_u8",
		"core.load_ptr",
		"core.store_ptr",
		"core.store_arch_ptr",
		"core.ptr_add",
		"core.mmio_read_i32",
		"core.mmio_write_i32",
		"core.sym_addr",
		"core.ctx_switch",
		"core.actor_ref_local",
		"core.actor_ref_slot", ScopedChannelOpen, ScopedChannelControl,
		ScopedChannelSend, ScopedChannelReceive:
		return true
	case "core.island_make_u8",
		"core.island_make_u16",
		"core.island_make_i32",
		"core.island_make_bool":
		if len(argRegions) == 0 {
			return true
		}
		return argRegions[0] == regionNone
	default:
		return false
	}
}

func builtinCapsulePermission(
	name string,
) (permission string, attenuatedEffect string) {
	if isCoreAtomicBuiltin(name) {
		return "capsule.mem", "mem"
	}
	switch name {
	case "core.cap_io", "core.mmio_read_i32", "core.mmio_write_i32":
		return "capsule.io", "io"
	case "core.cap_mem",
		"core.raw_slice_u8_from_parts", "core.raw_slice_u16_from_parts",
		"core.raw_slice_i32_from_parts", "core.raw_slice_bool_from_parts",
		"core.load_i32", "core.store_i32",
		"core.load_u8", "core.store_u8",
		"core.load_ptr", "core.store_ptr", "core.store_arch_ptr",
		"core.ptr_add", "core.ctx_switch":
		return "capsule.mem", "mem"
	default:
		return "", ""
	}
}

func ResolveBuiltinAlias(name string) (string, bool) {
	switch name {
	case "collection_new":
		return "core.collection_new", true
	case "make_u8":
		return "core.make_u8", true
	case "make_u16":
		return "core.make_u16", true
	case "make_i32":
		return "core.make_i32", true
	case "make_bool":
		return "core.make_bool", true
	case "island_new":
		return "core.island_new", true
	case "island_make_u8":
		return "core.island_make_u8", true
	case "island_make_u16":
		return "core.island_make_u16", true
	case "island_make_i32":
		return "core.island_make_i32", true
	case "island_make_bool":
		return "core.island_make_bool", true
	case "island_reset":
		return "core.island_reset", true
	case "load_ptr":
		return "core.load_ptr", true
	case "store_ptr":
		return "core.store_ptr", true
	case "store_arch_ptr":
		return "core.store_arch_ptr", true
	case "sym_addr":
		return "core.sym_addr", true
	case "ctx_switch":
		return "core.ctx_switch", true
	case "surface_open":
		return "core.surface_open", true
	case "surface_close":
		return "core.surface_close", true
	case "surface_poll_event_kind":
		return "core.surface_poll_event_kind", true
	case "surface_poll_event_x":
		return "core.surface_poll_event_x", true
	case "surface_poll_event_y":
		return "core.surface_poll_event_y", true
	case "surface_poll_event_button":
		return "core.surface_poll_event_button", true
	case "surface_poll_event_into":
		return "core.surface_poll_event_into", true
	case "surface_poll_event_text_len":
		return "core.surface_poll_event_text_len", true
	case "surface_poll_event_text_into":
		return "core.surface_poll_event_text_into", true
	case "surface_clipboard_write_text":
		return "core.surface_clipboard_write_text", true
	case "surface_clipboard_read_text_into":
		return "core.surface_clipboard_read_text_into", true
	case "surface_poll_composition_into":
		return "core.surface_poll_composition_into", true
	case "surface_begin_frame":
		return "core.surface_begin_frame", true
	case "surface_present_rgba":
		return "core.surface_present_rgba", true
	case "surface_now_ms":
		return "core.surface_now_ms", true
	case "surface_request_redraw":
		return "core.surface_request_redraw", true
	case "surface_v2_abi_version":
		return "core.surface_v2_abi_version", true
	case "surface_host_v2_abi_version", "surface_host_v2_window_create", "surface_host_v2_window_destroy",
		"surface_host_v2_wait_events", "surface_host_v2_acquire_frame", "surface_host_v2_frame_mapping", "surface_host_v2_cancel_frame", "surface_host_v2_resource_upload",
		"surface_host_v2_resource_release", "surface_host_v2_present_damage", "surface_host_v2_set_cursor",
		"surface_host_v2_present_scene", "surface_host_v2_release_swapchain",
		"surface_host_v2_clipboard", "surface_host_v2_settings", "surface_host_v2_ime", "surface_host_v2_accessibility", "surface_host_v2_metrics":
		return "core." + name, true
	case "surface_v2_text_capabilities":
		return "core.surface_v2_text_capabilities", true
	case "surface_v2_allocation_snapshot":
		return "core.surface_v2_allocation_snapshot", true
	case "surface_v2_vulkan_abi_version", "surface_v2_vulkan_probe", "surface_v2_vulkan_device_create", "surface_v2_vulkan_device_destroy", "surface_v2_vulkan_submit_empty", "surface_v2_vulkan_shader_probe", "surface_v2_vulkan_compute_probe", "surface_v2_vulkan_fill_bgra", "surface_v2_vulkan_fill_bgra_batch", "surface_v2_vulkan_stats":
		return "core." + name, true
	case "surface_v2_register_font":
		return "core.surface_v2_register_font", true
	case "surface_v2_register_font_pack":
		return "core.surface_v2_register_font_pack", true
	case "surface_v2_release_font":
		return "core.surface_v2_release_font", true
	case "surface_v2_shape_utf8":
		return "core.surface_v2_shape_utf8", true
	case "surface_v2_raster_glyph":
		return "core.surface_v2_raster_glyph", true
	case "surface_v2_asset_capabilities":
		return "core.surface_v2_asset_capabilities", true
	case "surface_v2_asset_sha256":
		return "core.surface_v2_asset_sha256", true
	case "surface_v2_asset_probe":
		return "core.surface_v2_asset_probe", true
	case "surface_v2_asset_decode":
		return "core.surface_v2_asset_decode", true
	case "time_now_ms":
		return "core.time_now_ms", true
	case "sleep_ms":
		return "core.sleep_ms", true
	case "deadline_ms":
		return "core.deadline_ms", true
	case "sleep_until":
		return "core.sleep_until", true
	case "timer_ready":
		return "core.timer_ready", true
	case "yield":
		return "core.yield", true
	case "task_spawn_i32":
		return "core.task_spawn_i32", true
	case "task_spawn_i32_typed":
		return "core.task_spawn_i32_typed", true
	case "task_spawn_group_i32":
		return "core.task_spawn_group_i32", true
	case "task_spawn_group_i32_typed":
		return "core.task_spawn_group_i32_typed", true
	case "task_join_i32":
		return "core.task_join_i32", true
	case "task_join_i32_typed":
		return "core.task_join_i32_typed", true
	case "task_join_group_i32_typed":
		return "core.task_join_group_i32_typed", true
	case "task_join_result_i32":
		return "core.task_join_result_i32", true
	case "task_join_until_i32":
		return "core.task_join_until_i32", true
	case "task_poll_i32":
		return "core.task_poll_i32", true
	case "select2_i32":
		return "core.select2_i32", true
	case "task_group_open":
		return "core.task_group_open", true
	case "task_group_close":
		return "core.task_group_close", true
	case "task_group_cancel":
		return "core.task_group_cancel", true
	case "task_group_current":
		return "core.task_group_current", true
	case "task_group_status":
		return "core.task_group_status", true
	case "task_is_canceled":
		return "core.task_is_canceled", true
	case "task_checkpoint":
		return "core.task_checkpoint", true
	case "send_msg":
		return "core.send_msg", true
	case "recv_msg":
		return "core.recv_msg", true
	case "recv_poll":
		return "core.recv_poll", true
	case "recv_until":
		return "core.recv_until", true
	case "recv_msg_until":
		return "core.recv_msg_until", true
	case "send_typed":
		return "core.send_typed", true
	case "recv_typed":
		return "core.recv_typed", true
	case "actor_dispatch":
		return "core.actor_dispatch", true
	case "actor_main_entry_id":
		return "core.actor_main_entry_id", true
	case "actor_status":
		return "core.actor_status", true
	case "actor_status_raw":
		return "core.actor_status_raw", true
	case "actor_wait":
		return "core.actor_wait", true
	case "actor_wait_until":
		return "core.actor_wait_until", true
	case "actor_stop":
		return "core.actor_stop", true
	case "actor_exit_reason":
		return "core.actor_exit_reason", true
	case "actor_link":
		return "core.actor_link", true
	case "actor_unlink":
		return "core.actor_unlink", true
	case "actor_monitor":
		return "core.actor_monitor", true
	case "actor_demonitor":
		return "core.actor_demonitor", true
	case "actor_set_trap_exit":
		return "core.actor_set_trap_exit", true
	case "consent_token":
		return "core.consent_token", true
	case "secret_seal_i32":
		return "core.secret_seal_i32", true
	case "secret_unseal_i32":
		return "core.secret_unseal_i32", true
	case "core.__alloc_bytes_internal",
		"core.collection_new",
		"core.collection_swap",
		"core.collection_transfer",
		collectionDropPrefixBuiltin, collectionDropSpanBuiltin,
		collectionRelocateBuiltin, collectionSlotLiveBuiltin,
		"core.slice_new", "core.slice_prefix", "core.slice_pack", "core.slice_unpack",
		"core.bool_to_i32", "core.i32_to_bool",
		"core.make_u8",
		"core.make_u16",
		"core.make_i32",
		"core.make_bool",
		"core.raw_slice_u8_from_parts",
		"core.raw_slice_u16_from_parts",
		"core.raw_slice_i32_from_parts",
		"core.raw_slice_bool_from_parts",
		"core.island_new",
		"core.island_make_u8",
		"core.island_make_u16",
		"core.island_make_i32",
		"core.island_make_bool",
		"core.island_reset",
		"core.load_ptr",
		"core.store_ptr",
		"core.sym_addr",
		"core.ctx_switch",
		"core.surface_open",
		"core.surface_close",
		"core.surface_poll_event_kind",
		"core.surface_poll_event_x",
		"core.surface_poll_event_y",
		"core.surface_poll_event_button",
		"core.surface_poll_event_into",
		"core.surface_poll_event_text_len",
		"core.surface_poll_event_text_into",
		"core.surface_clipboard_write_text",
		"core.surface_clipboard_read_text_into",
		"core.surface_poll_composition_into",
		"core.surface_begin_frame",
		"core.surface_present_rgba",
		"core.surface_now_ms",
		"core.surface_request_redraw",
		"core.time_now_ms",
		"core.sleep_ms",
		"core.sleep_until",
		"core.deadline_ms",
		"core.timer_ready",
		"core.yield",
		"core.task_group_open",
		"core.task_group_close",
		"core.task_group_cancel",
		"core.task_group_current",
		"core.task_group_status",
		"core.task_is_canceled",
		"core.task_checkpoint",
		"core.task_spawn_i32",
		"core.task_spawn_i32_typed",
		"core.task_spawn_group_i32",
		"core.task_spawn_group_i32_typed",
		"core.task_join_i32",
		"core.task_join_i32_typed",
		"core.task_join_group_i32_typed",
		"core.task_join_result_i32",
		"core.task_join_until_i32",
		"core.task_poll_i32",
		"core.select2_i32",
		"core.send_msg",
		"core.recv_msg",
		"core.recv_poll",
		"core.recv_until",
		"core.recv_msg_until",
		"core.send_typed",
		"core.recv_typed",
		"core.actor_dispatch",
		"core.actor_main_entry_id",
		"core.actor_node_connect",
		"core.actor_export",
		"core.actor_node_status",
		"core.spawn_remote",
		"core.actor_status",
		"core.actor_status_raw",
		"core.actor_wait",
		"core.actor_wait_until",
		"core.actor_stop",
		"core.actor_reap",
		"core.actor_supervisor_child",
		"core.actor_supervisor_set",
		"core.actor_exit_reason",
		"core.actor_link",
		"core.actor_unlink",
		"core.actor_monitor",
		"core.actor_demonitor",
		"core.actor_set_trap_exit",
		"core.actor_recv_system",
		"core.actor_recv_system_poll",
		"core.actor_recv_system_until",
		"core.consent_token",
		"core.secret_seal_i32",
		"core.secret_unseal_i32":
		return name, true
	default:
		return "", false
	}
}
