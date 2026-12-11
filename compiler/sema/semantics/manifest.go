package semantics

import (
	"fmt"
	"sort"

	"tetra_language/compiler/runtime/runtimeabi"
)

type BuiltinManifest struct {
	Name          string   `json:"name"`
	Aliases       []string `json:"aliases,omitempty"`
	ParamTypes    []string `json:"param_types,omitempty"`
	ReturnType    string   `json:"return_type"`
	Effects       []string `json:"effects,omitempty"`
	UnsafePolicy  string   `json:"unsafe_policy"`            // never | always | conditional
	UnsafeDetails string   `json:"unsafe_details,omitempty"` // human-readable condition
}

// DescribeBuiltins returns a stable, sorted snapshot of builtin signatures and safety
// policies.
func DescribeBuiltins() ([]BuiltinManifest, error) {
	types := baseTypes()
	sigs, err := builtinFuncSigs(types)
	if err != nil {
		return nil, err
	}

	aliasesByTarget := make(map[string][]string)
	for _, alias := range []string{
		"collection_new",
		"make_u8",
		"make_u16",
		"make_i32",
		"make_bool",
		"island_new",
		"island_make_u8",
		"island_make_u16",
		"island_make_i32",
		"island_make_bool",
		"island_reset",
		"load_ptr",
		"store_ptr",
		"store_arch_ptr",
		"sym_addr",
		"ctx_switch",
		"surface_open",
		"surface_close",
		"surface_poll_event_kind",
		"surface_poll_event_x",
		"surface_poll_event_y",
		"surface_poll_event_button",
		"surface_poll_event_into",
		"surface_poll_event_text_len",
		"surface_poll_event_text_into",
		"surface_clipboard_write_text",
		"surface_clipboard_read_text_into",
		"surface_poll_composition_into",
		"surface_begin_frame",
		"surface_present_rgba",
		"surface_now_ms",
		"surface_request_redraw",
		"surface_v2_abi_version",
		"surface_host_v2_abi_version",
		"surface_host_v2_window_create",
		"surface_host_v2_window_destroy",
		"surface_host_v2_wait_events",
		"surface_host_v2_acquire_frame",
		"surface_host_v2_frame_mapping",
		"surface_host_v2_cancel_frame",
		"surface_host_v2_resource_upload",
		"surface_host_v2_resource_release",
		"surface_host_v2_present_damage",
		"surface_host_v2_present_scene",
		"surface_host_v2_release_swapchain",
		"surface_host_v2_set_cursor",
		"surface_host_v2_clipboard",
		"surface_host_v2_settings",
		"surface_host_v2_ime",
		"surface_host_v2_accessibility",
		"surface_host_v2_metrics",
		"surface_v2_text_capabilities",
		"surface_v2_allocation_snapshot",
		"surface_v2_vulkan_abi_version",
		"surface_v2_vulkan_probe",
		"surface_v2_vulkan_device_create",
		"surface_v2_vulkan_device_destroy",
		"surface_v2_vulkan_submit_empty",
		"surface_v2_vulkan_shader_probe",
		"surface_v2_vulkan_compute_probe",
		"surface_v2_vulkan_fill_bgra",
		"surface_v2_vulkan_fill_bgra_batch",
		"surface_v2_vulkan_stats",
		"surface_v2_register_font",
		"surface_v2_register_font_pack",
		"surface_v2_release_font",
		"surface_v2_shape_utf8",
		"surface_v2_raster_glyph",
		"surface_v2_asset_capabilities",
		"surface_v2_asset_sha256",
		"surface_v2_asset_probe",
		"surface_v2_asset_decode",
		"time_now_ms",
		"sleep_ms",
		"sleep_until",
		"deadline_ms",
		"timer_ready",
		"yield",
		"task_group_open",
		"task_group_close",
		"task_group_cancel",
		"task_group_current",
		"task_group_status",
		"task_is_canceled",
		"task_checkpoint",
		"task_spawn_i32",
		"task_spawn_i32_typed",
		"task_spawn_group_i32",
		"task_spawn_group_i32_typed",
		"task_join_i32",
		"task_join_i32_typed",
		"task_join_group_i32_typed",
		"task_join_result_i32",
		"task_join_until_i32",
		"task_poll_i32",
		"select2_i32",
		"send_msg",
		"recv_msg",
		"recv_poll",
		"recv_until",
		"recv_msg_until",
		"send_typed",
		"recv_typed",
		"actor_dispatch",
		"actor_main_entry_id",
		"actor_status",
		"actor_status_raw",
		"actor_wait",
		"actor_wait_until",
		"actor_stop",
		"actor_exit_reason",
		"actor_link",
		"actor_unlink",
		"actor_monitor",
		"actor_demonitor",
		"actor_set_trap_exit",
		"consent_token",
		"secret_seal_i32",
		"secret_unseal_i32",
	} {
		if target, ok := ResolveBuiltinAlias(alias); ok {
			aliasesByTarget[target] = append(aliasesByTarget[target], alias)
			continue
		}
		return nil, fmt.Errorf("builtin alias '%s' has no target", alias)
	}
	for name, list := range aliasesByTarget {
		sort.Strings(list)
		aliasesByTarget[name] = list
	}

	out := make([]BuiltinManifest, 0, len(sigs))
	for name, sig := range sigs {
		if !builtinVisibleInManifest(name) {
			continue
		}
		effects := builtinEffects(name)
		unsafePolicy := "never"
		unsafeDetails := ""
		switch name {
		case "core.island_make_u8",
			"core.island_make_u16",
			"core.island_make_i32",
			"core.island_make_bool":
			unsafePolicy = "conditional"
			unsafeDetails = "requires unsafe when the island argument is not a scoped island variable"
		default:
			if builtinNeedsUnsafe(name, nil) {
				unsafePolicy = "always"
			}
		}
		out = append(out, BuiltinManifest{
			Name:          name,
			Aliases:       aliasesByTarget[name],
			ParamTypes:    append([]string(nil), sig.ParamTypes...),
			ReturnType:    sig.ReturnType,
			Effects:       effects,
			UnsafePolicy:  unsafePolicy,
			UnsafeDetails: unsafeDetails,
		})
		if err := validateBuiltinManifestEntry(out[len(out)-1]); err != nil {
			return nil, err
		}
	}

	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

func builtinVisibleInManifest(name string) bool {
	return name != "core.__alloc_bytes_internal" &&
		name != "core.__shadow_stack_token_internal" &&
		name != collectionDropPrefixBuiltin && name != collectionDropSpanBuiltin &&
		name != collectionRelocateBuiltin && name != collectionSlotLiveBuiltin
}

func validateBuiltinManifestEntry(entry BuiltinManifest) error {
	if entry.Name == "" {
		return fmt.Errorf("manifest entry: missing name")
	}
	if entry.ReturnType == "" {
		return fmt.Errorf("manifest entry '%s': missing return type", entry.Name)
	}
	switch entry.UnsafePolicy {
	case "never", "always", "conditional":
		// valid
	default:
		return fmt.Errorf(
			"manifest entry '%s': unknown unsafe policy '%s'",
			entry.Name,
			entry.UnsafePolicy,
		)
	}
	for i := 1; i < len(entry.Aliases); i++ {
		if entry.Aliases[i-1] >= entry.Aliases[i] {
			return fmt.Errorf(
				"manifest entry '%s': aliases must be sorted and unique",
				entry.Name,
			)
		}
	}
	for i := 1; i < len(entry.Effects); i++ {
		if entry.Effects[i-1] >= entry.Effects[i] {
			return fmt.Errorf(
				"manifest entry '%s': effects must be sorted and unique",
				entry.Name,
			)
		}
	}
	return nil
}

func builtinEffects(name string) []string {
	if isCoreAtomicBuiltin(name) {
		return []string{"mem"}
	}
	var effects []string
	switch name {
	case "core.panic", "core.wasi_preview1":
		effects = []string{"io"}
	case "core.__alloc_bytes_internal", "core.__shadow_stack_token_internal",
		"core.collection_new", "core.slice_new":
		effects = []string{"alloc", "mem"}
	case "core.collection_swap", "core.collection_transfer",
		collectionDropPrefixBuiltin, collectionDropSpanBuiltin,
		collectionRelocateBuiltin, collectionSlotLiveBuiltin:
		effects = []string{"mem"}
	case "core.memrt_allocator", "core.allocate_raw", "core.free_raw":
		effects = []string{"mem"}
	case "core.make_u8", "core.make_u16", "core.make_i32", "core.make_bool":
		effects = []string{"alloc", "mem"}
	case "core.slice_copy_u8",
		"core.slice_copy_u16",
		"core.slice_copy_i32",
		"core.slice_copy_bool",
		"core.string_copy":
		effects = []string{"alloc", "mem"}
	case "core.slice_copy_into_u8",
		"core.slice_copy_into_u16",
		"core.slice_copy_into_i32",
		"core.slice_copy_into_bool",
		"core.string_copy_into":
		effects = []string{"mem"}
	case "core.raw_slice_u8_from_parts", "core.raw_slice_u16_from_parts",
		"core.raw_slice_i32_from_parts", "core.raw_slice_bool_from_parts":
		effects = []string{"mem"}
	case "core.island_new":
		effects = []string{"alloc", "islands", "mem"}
	case "core.island_make_u8",
		"core.island_make_u16",
		"core.island_make_i32",
		"core.island_make_bool":
		effects = []string{"alloc", "islands", "mem"}
	case "core.island_reset":
		effects = []string{"islands", "mem"}
	case "core.cap_io":
		effects = []string{"capability", "io"}
	case "core.cap_mem":
		effects = []string{"capability", "mem"}
	case "core.load_i32", "core.store_i32",
		"core.load_u8", "core.store_u8",
		"core.load_ptr", "core.store_ptr", "core.store_arch_ptr",
		"core.ptr_add":
		effects = []string{"mem"}
	case "core.mmio_read_i32", "core.mmio_write_i32":
		effects = []string{"io", "mmio"}
	case "core.fs_exists":
		effects = []string{"io"}
	case "core.wait_fd":
		effects = []string{"io", "runtime"}
	case "core.net_socket_tcp4",
		"core.net_bind_tcp4_loopback",
		"core.net_connect_tcp4_loopback",
		"core.net_listen",
		"core.net_accept4",
		"core.net_epoll_create",
		"core.net_epoll_ctl_add_read",
		"core.net_epoll_wait_one",
		"core.net_epoll_ctl_add_read_write",
		"core.net_epoll_ctl_mod_read",
		"core.net_epoll_ctl_mod_read_write",
		"core.net_epoll_ctl_delete",
		"core.net_set_nonblocking",
		"core.net_set_reuseport",
		"core.net_set_tcp_nodelay",
		"core.net_close":
		effects = []string{"io"}
	case "core.net_read",
		"core.net_recv",
		"core.net_write",
		"core.net_send",
		"core.net_epoll_wait_one_into":
		effects = []string{"io", "mem"}
	case "core.sym_addr":
		effects = []string{"link"}
	case "core.ctx_switch":
		effects = []string{"control", "runtime"}
	case "core.surface_open",
		"core.surface_close",
		"core.surface_poll_event_kind",
		"core.surface_poll_event_x",
		"core.surface_poll_event_y",
		"core.surface_poll_event_button",
		"core.surface_poll_event_text_len",
		"core.surface_begin_frame",
		"core.surface_now_ms",
		"core.surface_request_redraw":
		effects = []string{"surface"}
	case "core.surface_v2_abi_version", "core.surface_v2_text_capabilities", "core.surface_v2_asset_capabilities", "core.surface_v2_vulkan_abi_version":
		effects = []string{"surface"}
	case runtimeabi.SurfaceExchangeBuiltin, runtimeabi.SurfaceExchangeTextBuiltin,
		runtimeabi.SurfaceWaitBuiltin:
		effects = []string{"mem", "surface"}
	case "core.surface_host_v2_abi_version", "core.surface_host_v2_window_destroy", "core.surface_host_v2_frame_mapping", "core.surface_host_v2_cancel_frame", "core.surface_host_v2_resource_release",
		"core.surface_host_v2_set_cursor", "core.surface_host_v2_release_swapchain":
		effects = []string{"surface"}
	case "core.surface_host_v2_window_create", "core.surface_host_v2_wait_events", "core.surface_host_v2_acquire_frame",
		"core.surface_host_v2_resource_upload", "core.surface_host_v2_present_damage", "core.surface_host_v2_clipboard", "core.surface_host_v2_settings",
		"core.surface_host_v2_present_scene",
		"core.surface_host_v2_ime", "core.surface_host_v2_accessibility", "core.surface_host_v2_metrics":
		effects = []string{"mem", "surface"}
	case "core.exec_v1_domain_open", "core.exec_v1_prepare_batch", "core.exec_v1_submit",
		"core.exec_v1_join", "core.exec_v1_cancel", "core.exec_v1_domain_close":
		effects = []string{"mem", "surface"}
	case "core.surface_v2_allocation_snapshot", "core.surface_v2_vulkan_probe", "core.surface_v2_vulkan_device_create", "core.surface_v2_vulkan_device_destroy", "core.surface_v2_vulkan_submit_empty", "core.surface_v2_vulkan_shader_probe", "core.surface_v2_vulkan_compute_probe", "core.surface_v2_vulkan_fill_bgra", "core.surface_v2_vulkan_fill_bgra_batch", "core.surface_v2_vulkan_stats", "core.surface_v2_register_font", "core.surface_v2_register_font_pack", "core.surface_v2_release_font", "core.surface_v2_shape_utf8", "core.surface_v2_raster_glyph",
		"core.surface_v2_asset_sha256", "core.surface_v2_asset_probe", "core.surface_v2_asset_decode":
		effects = []string{"mem", "surface"}
	case "core.surface_present_rgba",
		"core.surface_poll_event_into",
		"core.surface_poll_event_text_into",
		"core.surface_clipboard_write_text",
		"core.surface_clipboard_read_text_into",
		"core.surface_poll_composition_into":
		effects = []string{"mem", "surface"}
	case "core.time_now_ms",
		"core.sleep_ms",
		"core.sleep_until",
		"core.deadline_ms",
		"core.timer_ready":
		effects = []string{"runtime"}
	case "core.yield":
		effects = []string{"actors", "runtime"}
	case "core.task_scope_open", "core.task_scope_cancel", "core.task_scope_close",
		"core.start_async", "core.select", "core.join_all", ScopedThreadJoin:
		effects = []string{"tasks"}
	case ScopedThreadStart:
		effects = []string{"mem", "tasks"}
	case ScopedChannelOpen:
		effects = []string{"io", "mem"}
	case ScopedChannelControl, ScopedChannelSend, ScopedChannelReceive:
		effects = []string{"mem"}
	case "core.task_group_open",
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
		"core.select2_i32":
		effects = []string{"runtime"}
	case "core.recv_until",
		"core.recv_msg_until",
		"core.actor_recv_system",
		"core.actor_recv_system_until":
		effects = []string{"actors", "runtime"}
	case "core.recv_poll", "core.actor_recv_system_poll":
		effects = []string{"actors"}
	case "core.actor_dispatch",
		"core.actor_main_entry_id",

		"core.actor_ref_local",
		"core.actor_ref_slot",

		"core.spawn",
		"core.send",
		"core.send_msg",
		"core.recv",
		"core.recv_msg",
		"core.send_typed",
		"core.recv_typed",
		"core.self",
		"core.sender",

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
		("core.actor_set_trap_ex" +

			"it"):
		effects = []string{"actors"}
	case "core.actor_node_connect", "core.actor_node_status", "core.spawn_remote", "core.actor_export":
		effects = []string{"actors", "runtime"}
	case "core.consent_token", "core.secret_seal_i32", "core.secret_unseal_i32":
		effects = []string{"privacy"}
	}
	sort.Strings(effects)
	return effects
}
