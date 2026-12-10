package runtimeabi

import (
	"fmt"
	"strconv"
	"strings"
)

// Signature describes the slot-level ABI for one runtime object symbol.
type Signature struct {
	ParamSlots  int
	ReturnSlots int
}

const FaultPanicSymbol = "__tetra_fault_panic"

// ActorHandleABIContract describes the compiler-owned actor reference ABI.
type ActorHandleABIContract struct {
	Version               int
	RefSlots              int
	Layout                string
	RequiredParts         []string
	LegacyOneSlotAccepted bool
}

func ActorHandleABI() ActorHandleABIContract {
	return ActorHandleABIContract{
		Version:  2,
		RefSlots: 2,
		Layout:   "actor-ref-v2",
		RequiredParts: []string{
			"kind",
			"node_id",
			"node_epoch",
			"slot",
			"generation",
		},
		LegacyOneSlotAccepted: false,
	}
}

func RequiredActorSymbols() []string {
	return []string{
		"__tetra_entry",
		"__tetra_actor_spawn",
		"__tetra_actor_send",
		"__tetra_actor_send_msg",
		"__tetra_actor_send_begin",
		"__tetra_actor_send_slot",
		"__tetra_actor_send_commit",
		"__tetra_actor_recv",
		"__tetra_actor_recv_msg",
		"__tetra_actor_recv_poll",
		"__tetra_actor_recv_until",
		"__tetra_actor_recv_msg_until",
		"__tetra_actor_recv_begin",
		"__tetra_actor_recv_slot",
		"__tetra_actor_recv_count",
		"__tetra_actor_self",
		"__tetra_actor_sender",
		"__tetra_actor_yield_now",
	}
}

func ActorLifecycleStatusNames() []string {
	return []string{
		"starting",
		"ready",
		"running",
		"blocked",
		"sleeping",
		"waiting",
		"stopping",
		"exited_normal",
		"exited_error",
		"canceled",
		"restarting",
		"dead",
	}
}

func RequiredActorLifecycleSymbols() []string {
	return []string{
		"__tetra_actor_status",
		"__tetra_actor_status_raw",
		"__tetra_actor_wait",
		"__tetra_actor_wait_until",
		"__tetra_actor_stop",
		"__tetra_actor_exit_reason",
		"__tetra_actor_link",
		"__tetra_actor_unlink",
		"__tetra_actor_monitor",
		"__tetra_actor_demonitor",
		"__tetra_actor_set_trap_exit",
	}
}

const (
	ActorWaitFDSymbol         = "__tetra_actor_wait_fd"
	ActorExportNodeEntry      = "__tetra_actor_export"
	ActorSupervisorChild      = "__tetra_actor_supervisor_child"
	ActorSupervisorSet        = "__tetra_actor_supervisor_set"
	ActorAwaitTurnSymbol      = "__tetra_actor_await_turn"
	ActorScopeOpenSymbol      = "__tetra_actor_scope_open"
	ActorScopeCancelSymbol    = "__tetra_actor_scope_cancel"
	ActorScopeCloseSymbol     = "__tetra_actor_scope_close"
	ActorFutureStartSymbol    = "__tetra_actor_future_start"
	ActorFutureArgumentSymbol = "__tetra_actor_future_argument"
	ActorFutureCompleteSymbol = "__tetra_actor_future_complete"
	ActorFutureWaitSymbol     = "__tetra_actor_future_wait"
	ActorFutureSelectSymbol   = "__tetra_actor_future_select"
	ActorThreadStartSymbol    = "__tetra_actor_thread_start"
	ActorThreadJoinSymbol     = "__tetra_actor_thread_join"
	ActorChannelOpenSymbol    = "__tetra_actor_channel_open"
	ActorChannelControlSymbol = "__tetra_actor_channel_control"
	ActorChannelSlotSymbol    = "__tetra_actor_channel_slot"
	MaxFutureSlots            = 1024
	// CHANNEL_CONTROL_WORDS in the native scheduler validates this exact extent.
	ScopedChannelControlWords = 9
)

func HasNativeActorAsync(target string) bool {
	return target == "linux-x64" || target == "macos-x64"
}

func IsActorFutureSymbol(name string) bool {
	switch name {
	case ActorScopeOpenSymbol, ActorScopeCancelSymbol, ActorScopeCloseSymbol,
		ActorFutureStartSymbol, ActorFutureArgumentSymbol, ActorFutureCompleteSymbol,
		ActorFutureWaitSymbol, ActorFutureSelectSymbol, ActorThreadStartSymbol, ActorThreadJoinSymbol,
		ActorChannelOpenSymbol, ActorChannelControlSymbol, ActorChannelSlotSymbol,
		ActorCompactFutureStartSymbol:
		return true
	default:
		return false
	}
}

// ActorSystemSubjectHighSlot exposes the upper half of the packed subject.
// The earlier scratch-slot indices retain their meanings.
const ActorSystemSubjectHighSlot = 7

func RequiredActorSystemReceiveSymbols() []string {
	return []string{
		"__tetra_actor_recv_system_begin",
		"__tetra_actor_recv_system_slot",
		"__tetra_actor_recv_system_count",
	}
}

func RequiredActorTelemetrySymbols() []string {
	return []string{
		"__tetra_actor_memory_snapshot",
	}
}

func RequiredActorStateSymbols() []string {
	return []string{
		"__tetra_actor_state_load",
		"__tetra_actor_state_store",
	}
}

func RequiredDistributedActorSymbols() []string {
	return []string{
		"__tetra_actor_node_connect",
		"__tetra_actor_spawn_remote",
		"__tetra_actor_node_status",
	}
}

func RequiredTaskSymbols() []string {
	return []string{
		"__tetra_task_spawn_i32",
		"__tetra_task_join_i32",
		"__tetra_task_join_result_i32",
		"__tetra_task_join_until_i32",
		"__tetra_task_poll_i32",
		"__tetra_task_is_canceled",
		"__tetra_task_checkpoint",
	}
}

func RequiredTaskGroupSymbols() []string {
	return []string{
		"__tetra_task_group_open",
		"__tetra_task_group_close",
		"__tetra_task_group_cancel",
		"__tetra_task_group_current",
		"__tetra_task_group_status",
		"__tetra_task_spawn_group_i32",
	}
}

func RequiredTypedTaskSymbols(maxSlots int) []string {
	if maxSlots < 2 {
		maxSlots = 2
	}
	if maxSlots > 8 {
		maxSlots = 8
	}
	symbols := []string{
		"__tetra_task_result_begin",
		"__tetra_task_result_slot",
	}
	if maxSlots > 4 {
		symbols = append(symbols, "__tetra_task_result_get")
	}
	for slots := 2; slots <= maxSlots; slots++ {
		symbols = append(symbols, fmt.Sprintf("__tetra_task_join_typed_%d", slots))
	}
	return symbols
}

func RequiredTimeSymbols() []string {
	return []string{
		"__tetra_time_now_ms",
		"__tetra_sleep_ms",
		"__tetra_sleep_until_ms",
		"__tetra_deadline_ms",
		"__tetra_timer_ready_ms",
	}
}

func RequiredFilesystemSymbols() []string {
	return []string{
		"__tetra_fs_exists",
	}
}

func RequiredNetSymbols() []string {
	return []string{
		"__tetra_net_socket_tcp4",
		"__tetra_net_bind_tcp4_loopback",
		"__tetra_net_connect_tcp4_loopback",
		"__tetra_net_listen",
		"__tetra_net_accept4",
		"__tetra_net_read",
		"__tetra_net_recv",
		"__tetra_net_write",
		"__tetra_net_send",
		"__tetra_net_epoll_create",
		"__tetra_net_epoll_ctl_add_read",
		"__tetra_net_epoll_ctl_add_read_write",
		"__tetra_net_epoll_ctl_mod_read",
		"__tetra_net_epoll_ctl_mod_read_write",
		"__tetra_net_epoll_ctl_delete",
		"__tetra_net_epoll_wait_one",
		"__tetra_net_epoll_wait_one_into",
		"__tetra_net_set_nonblocking",
		"__tetra_net_set_reuseport",
		"__tetra_net_set_tcp_nodelay",
		"__tetra_net_close",
	}
}

const SurfaceNowMSSymbol = "__tetra_surface_now_ms"

func RequiredSurfaceSymbols() []string {
	return []string{
		"__tetra_surface_open",
		"__tetra_surface_close",
		"__tetra_surface_poll_event_kind",
		"__tetra_surface_poll_event_x",
		"__tetra_surface_poll_event_y",
		"__tetra_surface_poll_event_button",
		"__tetra_surface_poll_event_into",
		"__tetra_surface_poll_event_text_len",
		"__tetra_surface_poll_event_text_into",
		"__tetra_surface_clipboard_write_text",
		"__tetra_surface_clipboard_read_text_into",
		"__tetra_surface_poll_composition_into",
		"__tetra_surface_begin_frame",
		"__tetra_surface_present_rgba",
		SurfaceNowMSSymbol,
		"__tetra_surface_request_redraw",
	}
}

// RequiredSurfaceV2Symbols returns the compiler-owned handshake exposed by the
// trusted Surface v2 runtime bundle. Keep this boundary scalar-only until the
// native and Web buffer ownership contract is versioned and verified.
func RequiredSurfaceV2Symbols() []string {
	return []string{
		"__tetra_surface_v2_abi_version",
		"__tetra_surface_v2_text_capabilities",
	}
}

// SurfaceHostV2Symbols is the flat, caller-owned window/event/frame boundary.
// It intentionally excludes the legacy poll/present_rgba symbols.
func SurfaceHostV2Symbols() []string {
	return []string{
		"__tetra_surface_host_v2_abi_version",
		"__tetra_surface_host_v2_window_create",
		"__tetra_surface_host_v2_window_destroy",
		"__tetra_surface_host_v2_wait_events",
		"__tetra_surface_host_v2_acquire_frame",
		"__tetra_surface_host_v2_frame_mapping",
		"__tetra_surface_host_v2_cancel_frame",
		"__tetra_surface_host_v2_resource_upload",
		"__tetra_surface_host_v2_resource_release",
		"__tetra_surface_host_v2_present_damage",
		"__tetra_surface_host_v2_present_scene",
		"__tetra_surface_host_v2_release_swapchain",
		"__tetra_surface_host_v2_set_cursor",
		"__tetra_surface_host_v2_clipboard",
		"__tetra_surface_host_v2_settings",
		"__tetra_surface_host_v2_ime",
		"__tetra_surface_host_v2_accessibility",
		"__tetra_surface_host_v2_metrics",
	}
}

func SurfaceV2TextSymbols() []string {
	return []string{
		"__tetra_surface_v2_allocation_snapshot",
		"__tetra_surface_v2_register_font_pack",
		"__tetra_surface_v2_register_font",
		"__tetra_surface_v2_release_font",
		"__tetra_surface_v2_shape_utf8",
		"__tetra_surface_v2_raster_glyph",
	}
}

func SurfaceV2AssetSymbols() []string {
	return []string{
		"__tetra_surface_v2_asset_capabilities",
		"__tetra_surface_v2_asset_sha256",
		"__tetra_surface_v2_asset_probe",
		"__tetra_surface_v2_asset_decode",
	}
}

func SurfaceV2VulkanSymbols() []string {
	return []string{
		"__tetra_surface_v2_vulkan_abi_version",
		"__tetra_surface_v2_vulkan_probe",
		"__tetra_surface_v2_vulkan_device_create",
		"__tetra_surface_v2_vulkan_device_destroy",
		"__tetra_surface_v2_vulkan_submit_empty",
		"__tetra_surface_v2_vulkan_shader_probe",
		"__tetra_surface_v2_vulkan_compute_probe",
		"__tetra_surface_v2_vulkan_fill_bgra",
		"__tetra_surface_v2_vulkan_fill_bgra_batch",
		"__tetra_surface_v2_vulkan_stats",
	}
}

func SurfaceV2Symbols() []string {
	symbols := append(RequiredSurfaceV2Symbols(), SurfaceV2TextSymbols()...)
	symbols = append(symbols, SurfaceV2AssetSymbols()...)
	return append(symbols, SurfaceV2VulkanSymbols()...)
}

func SignatureForSymbol(name string) (Signature, bool) {
	if signature, ok := ActorTaskSignatureV1(name); ok {
		return signature, true
	}
	if signature, ok := ExecutionKernelSignatureV1(name); ok {
		return signature, true
	}
	if contract, ok := MemoryRuntimeV2SymbolContractForName(name); ok {
		return Signature{
			ParamSlots:  contract.ParamSlots,
			ReturnSlots: contract.ReturnSlots,
		}, true
	}
	if contract, ok := MemoryRuntimeMaintenanceSymbolContractForNameV1(name); ok {
		return Signature{
			ParamSlots:  contract.ParamSlots,
			ReturnSlots: contract.ReturnSlots,
		}, true
	}
	actorRefSlots := ActorHandleABI().RefSlots
	switch name {
	case MemoryBackendReserveSymbol:
		return Signature{ParamSlots: 1, ReturnSlots: 1}, true
	case MemoryBackendCommitSymbol:
		return Signature{ParamSlots: 2, ReturnSlots: 1}, true
	case MemoryBackendDecommitSymbol:
		return Signature{ParamSlots: 2, ReturnSlots: 1}, true
	case MemoryBackendReleaseSymbol:
		return Signature{ParamSlots: 2, ReturnSlots: 1}, true
	case MemoryBackendTrimSymbol:
		return Signature{ParamSlots: 0, ReturnSlots: 1}, true
	case MemoryBackendFootprintSymbol:
		return Signature{ParamSlots: 0, ReturnSlots: 2}, true
	case "__tetra_entry":
		return Signature{ParamSlots: 0, ReturnSlots: 1}, true
	case "__tetra_actor_spawn":
		return Signature{ParamSlots: 1, ReturnSlots: actorRefSlots}, true
	case "__tetra_actor_send":
		return Signature{ParamSlots: actorRefSlots + 1, ReturnSlots: 1}, true
	case "__tetra_actor_send_msg":
		return Signature{ParamSlots: actorRefSlots + 2, ReturnSlots: 1}, true
	case "__tetra_actor_send_begin":
		return Signature{ParamSlots: actorRefSlots + 2, ReturnSlots: 1}, true
	case "__tetra_actor_send_slot":
		return Signature{ParamSlots: 2, ReturnSlots: 1}, true
	case "__tetra_actor_send_commit":
		return Signature{ParamSlots: 0, ReturnSlots: 1}, true
	case "__tetra_actor_recv":
		return Signature{ParamSlots: 0, ReturnSlots: 1}, true
	case "__tetra_actor_recv_msg":
		return Signature{ParamSlots: 0, ReturnSlots: 2}, true
	case "__tetra_actor_recv_poll":
		return Signature{ParamSlots: 0, ReturnSlots: 2}, true
	case "__tetra_actor_recv_until":
		return Signature{ParamSlots: 1, ReturnSlots: 2}, true
	case "__tetra_actor_recv_msg_until":
		return Signature{ParamSlots: 1, ReturnSlots: 3}, true
	case "__tetra_actor_recv_begin":
		return Signature{ParamSlots: 0, ReturnSlots: 1}, true
	case "__tetra_actor_recv_slot":
		return Signature{ParamSlots: 1, ReturnSlots: 1}, true
	case "__tetra_actor_recv_count":
		return Signature{ParamSlots: 0, ReturnSlots: 1}, true
	case "__tetra_actor_recv_system_begin":
		return Signature{ParamSlots: 2, ReturnSlots: 1}, true
	case "__tetra_actor_recv_system_slot":
		return Signature{ParamSlots: 1, ReturnSlots: 1}, true
	case "__tetra_actor_recv_system_count":
		return Signature{ParamSlots: 0, ReturnSlots: 1}, true
	case "__tetra_actor_self":
		return Signature{ParamSlots: 0, ReturnSlots: actorRefSlots}, true
	case "__tetra_actor_sender":
		return Signature{ParamSlots: 0, ReturnSlots: actorRefSlots}, true
	case "__tetra_actor_yield_now", ActorAwaitTurnSymbol:
		return Signature{ParamSlots: 0, ReturnSlots: 1}, true
	case ActorScopeOpenSymbol:
		return Signature{ParamSlots: 1, ReturnSlots: 2}, true
	case ActorScopeCancelSymbol, ActorScopeCloseSymbol:
		return Signature{ParamSlots: 2, ReturnSlots: 1}, true
	case ActorFutureStartSymbol, ActorFutureArgumentSymbol, ActorFutureSelectSymbol,
		ActorChannelOpenSymbol:
		return Signature{ParamSlots: 1, ReturnSlots: 1}, true
	case ActorCompactFutureStartSymbol:
		return Signature{ParamSlots: 2, ReturnSlots: 1}, true
	case ActorFutureCompleteSymbol:
		return Signature{ParamSlots: 2, ReturnSlots: 0}, true
	case ActorFutureWaitSymbol, ActorThreadStartSymbol, ActorChannelControlSymbol:
		return Signature{ParamSlots: 3, ReturnSlots: 1}, true
	case ActorThreadJoinSymbol:
		return Signature{ParamSlots: 3, ReturnSlots: 2}, true
	case ActorChannelSlotSymbol:
		return Signature{ParamSlots: 4, ReturnSlots: 1}, true
	case "__tetra_actor_status":
		return Signature{ParamSlots: actorRefSlots, ReturnSlots: 1}, true
	case ActorExportNodeEntry:
		return Signature{ParamSlots: 1, ReturnSlots: 1}, true
	case "__tetra_actor_status_raw":
		return Signature{ParamSlots: actorRefSlots, ReturnSlots: 2}, true
	case "__tetra_actor_wait":
		return Signature{ParamSlots: actorRefSlots, ReturnSlots: 2}, true
	case "__tetra_actor_wait_until":
		return Signature{ParamSlots: actorRefSlots + 1, ReturnSlots: 2}, true
	case "__tetra_actor_stop":
		return Signature{ParamSlots: actorRefSlots + 1, ReturnSlots: 1}, true
	case "__tetra_actor_reap":
		return Signature{ParamSlots: actorRefSlots, ReturnSlots: 1}, true
	case ActorSupervisorChild:
		return Signature{ParamSlots: 1, ReturnSlots: actorRefSlots}, true
	case ActorSupervisorSet:
		return Signature{ParamSlots: 1 + actorRefSlots, ReturnSlots: 1}, true
	case "__tetra_actor_exit_reason":
		return Signature{ParamSlots: actorRefSlots, ReturnSlots: 1}, true
	case "__tetra_actor_link":
		return Signature{ParamSlots: actorRefSlots, ReturnSlots: 1}, true
	case "__tetra_actor_unlink":
		return Signature{ParamSlots: actorRefSlots, ReturnSlots: 1}, true
	case "__tetra_actor_monitor":
		return Signature{ParamSlots: actorRefSlots, ReturnSlots: 1}, true
	case "__tetra_actor_demonitor":
		return Signature{ParamSlots: 1, ReturnSlots: 1}, true
	case "__tetra_actor_set_trap_exit":
		return Signature{ParamSlots: 1, ReturnSlots: 1}, true
	case "__tetra_actor_memory_snapshot":
		return Signature{ParamSlots: 1, ReturnSlots: 1}, true
	case "__tetra_actor_state_load":
		return Signature{ParamSlots: 1, ReturnSlots: 1}, true
	case "__tetra_actor_state_store":
		return Signature{ParamSlots: 2, ReturnSlots: 1}, true
	case "__tetra_actor_node_connect":
		return Signature{ParamSlots: 2, ReturnSlots: 1}, true
	case "__tetra_actor_spawn_remote":
		return Signature{ParamSlots: 2, ReturnSlots: actorRefSlots}, true
	case "__tetra_actor_node_status":
		return Signature{ParamSlots: 1, ReturnSlots: 1}, true
	case "__tetra_task_spawn_i32":
		return Signature{ParamSlots: 1, ReturnSlots: 2}, true
	case "__tetra_task_join_i32":
		return Signature{ParamSlots: 2, ReturnSlots: 1}, true
	case "__tetra_task_join_result_i32":
		return Signature{ParamSlots: 2, ReturnSlots: 2}, true
	case "__tetra_task_join_until_i32":
		return Signature{ParamSlots: 3, ReturnSlots: 2}, true
	case "__tetra_task_poll_i32":
		return Signature{ParamSlots: 2, ReturnSlots: 2}, true
	case "__tetra_task_is_canceled":
		return Signature{ParamSlots: 0, ReturnSlots: 1}, true
	case "__tetra_task_checkpoint":
		return Signature{ParamSlots: 0, ReturnSlots: 1}, true
	case "__tetra_task_group_open":
		return Signature{ParamSlots: 0, ReturnSlots: 1}, true
	case "__tetra_task_group_close":
		return Signature{ParamSlots: 1, ReturnSlots: 1}, true
	case "__tetra_task_group_cancel":
		return Signature{ParamSlots: 1, ReturnSlots: 1}, true
	case "__tetra_task_group_current":
		return Signature{ParamSlots: 0, ReturnSlots: 1}, true
	case "__tetra_task_group_status":
		return Signature{ParamSlots: 1, ReturnSlots: 1}, true
	case "__tetra_task_spawn_group_i32":
		return Signature{ParamSlots: 2, ReturnSlots: 2}, true
	case "__tetra_task_result_begin":
		return Signature{ParamSlots: 1, ReturnSlots: 1}, true
	case "__tetra_task_result_slot":
		return Signature{ParamSlots: 2, ReturnSlots: 1}, true
	case "__tetra_task_result_get":
		return Signature{ParamSlots: 1, ReturnSlots: 1}, true
	case ActorWaitFDSymbol:
		return Signature{ParamSlots: 4, ReturnSlots: 1}, true
	case "__tetra_time_now_ms":
		return Signature{ParamSlots: 0, ReturnSlots: 1}, true
	case "__tetra_sleep_ms":
		return Signature{ParamSlots: 1, ReturnSlots: 1}, true
	case "__tetra_sleep_until_ms":
		return Signature{ParamSlots: 1, ReturnSlots: 1}, true
	case "__tetra_deadline_ms":
		return Signature{ParamSlots: 1, ReturnSlots: 1}, true
	case "__tetra_timer_ready_ms":
		return Signature{ParamSlots: 1, ReturnSlots: 1}, true
	case "__tetra_fs_exists":
		return Signature{ParamSlots: 3, ReturnSlots: 1}, true
	case "__tetra_net_socket_tcp4":
		return Signature{ParamSlots: 1, ReturnSlots: 1}, true
	case "__tetra_net_bind_tcp4_loopback",
		"__tetra_net_connect_tcp4_loopback",
		"__tetra_net_listen",
		"__tetra_net_accept4":
		return Signature{ParamSlots: 3, ReturnSlots: 1}, true
	case "__tetra_net_read",
		"__tetra_net_recv",
		"__tetra_net_write",
		"__tetra_net_send":
		return Signature{ParamSlots: 6, ReturnSlots: 1}, true
	case "__tetra_net_epoll_create":
		return Signature{ParamSlots: 1, ReturnSlots: 1}, true
	case "__tetra_net_epoll_ctl_add_read", "__tetra_net_epoll_ctl_add_read_write",
		"__tetra_net_epoll_ctl_mod_read", "__tetra_net_epoll_ctl_mod_read_write",
		"__tetra_net_epoll_ctl_delete", "__tetra_net_epoll_wait_one":
		return Signature{ParamSlots: 3, ReturnSlots: 1}, true
	case "__tetra_net_epoll_wait_one_into":
		return Signature{ParamSlots: 5, ReturnSlots: 1}, true
	case "__tetra_net_set_nonblocking",
		"__tetra_net_set_reuseport",
		"__tetra_net_set_tcp_nodelay",
		"__tetra_net_close":
		return Signature{ParamSlots: 2, ReturnSlots: 1}, true
	case "__tetra_surface_open":
		return Signature{ParamSlots: 4, ReturnSlots: 1}, true
	case "__tetra_surface_close",
		"__tetra_surface_poll_event_kind",
		"__tetra_surface_poll_event_x",
		"__tetra_surface_poll_event_y",
		"__tetra_surface_poll_event_button",
		"__tetra_surface_poll_event_text_len",
		"__tetra_surface_begin_frame",
		"__tetra_surface_request_redraw":
		return Signature{ParamSlots: 1, ReturnSlots: 1}, true
	case "__tetra_surface_poll_event_text_into":
		return Signature{ParamSlots: 3, ReturnSlots: 1}, true
	case "__tetra_surface_poll_event_into":
		return Signature{ParamSlots: 3, ReturnSlots: 1}, true
	case "__tetra_surface_clipboard_write_text",
		"__tetra_surface_clipboard_read_text_into",
		"__tetra_surface_poll_composition_into":
		return Signature{ParamSlots: 3, ReturnSlots: 1}, true
	case "__tetra_surface_present_rgba":
		return Signature{ParamSlots: 6, ReturnSlots: 1}, true
	case "__tetra_surface_now_ms":
		return Signature{ParamSlots: 0, ReturnSlots: 1}, true
	case "__tetra_surface_v2_abi_version", "__tetra_surface_v2_text_capabilities", "__tetra_surface_v2_asset_capabilities", "__tetra_surface_v2_vulkan_abi_version":
		return Signature{ParamSlots: 0, ReturnSlots: 1}, true
	case "__tetra_surface_v2_vulkan_probe", "__tetra_surface_v2_vulkan_device_create", "__tetra_surface_v2_vulkan_device_destroy", "__tetra_surface_v2_vulkan_submit_empty", "__tetra_surface_v2_vulkan_shader_probe":
		return Signature{ParamSlots: 2, ReturnSlots: 1}, true
	case "__tetra_surface_v2_vulkan_compute_probe", "__tetra_surface_v2_vulkan_stats":
		return Signature{ParamSlots: 4, ReturnSlots: 1}, true
	case "__tetra_surface_v2_vulkan_fill_bgra", "__tetra_surface_v2_vulkan_fill_bgra_batch":
		return Signature{ParamSlots: 6, ReturnSlots: 1}, true
	case "__tetra_surface_v2_allocation_snapshot":
		return Signature{ParamSlots: 2, ReturnSlots: 1}, true
	case "__tetra_surface_v2_register_font":
		return Signature{ParamSlots: 5, ReturnSlots: 1}, true
	case "__tetra_surface_v2_register_font_pack":
		return Signature{ParamSlots: 2, ReturnSlots: 1}, true
	case "__tetra_surface_v2_release_font":
		return Signature{ParamSlots: 1, ReturnSlots: 1}, true
	case "__tetra_surface_v2_shape_utf8", "__tetra_surface_v2_raster_glyph":
		return Signature{ParamSlots: 8, ReturnSlots: 1}, true
	case "__tetra_surface_v2_asset_sha256":
		return Signature{ParamSlots: 4, ReturnSlots: 1}, true
	case "__tetra_surface_v2_asset_probe":
		return Signature{ParamSlots: 10, ReturnSlots: 1}, true
	case "__tetra_surface_v2_asset_decode":
		return Signature{ParamSlots: 14, ReturnSlots: 1}, true
	case "__tetra_surface_host_v2_abi_version":
		return Signature{ParamSlots: 0, ReturnSlots: 1}, true
	case "__tetra_surface_host_v2_window_create":
		return Signature{ParamSlots: 3, ReturnSlots: 1}, true
	case "__tetra_surface_host_v2_window_destroy":
		return Signature{ParamSlots: 1, ReturnSlots: 1}, true
	case "__tetra_surface_host_v2_wait_events", "__tetra_surface_host_v2_acquire_frame",
		"__tetra_surface_host_v2_accessibility", "__tetra_surface_host_v2_metrics":
		return Signature{ParamSlots: 4, ReturnSlots: 1}, true
	case "__tetra_surface_host_v2_frame_mapping", "__tetra_surface_host_v2_cancel_frame":
		return Signature{ParamSlots: 2, ReturnSlots: 1}, true
	case "__tetra_surface_host_v2_resource_upload":
		return Signature{ParamSlots: 6, ReturnSlots: 1}, true
	case "__tetra_surface_host_v2_resource_release", "__tetra_surface_host_v2_set_cursor":
		return Signature{ParamSlots: 2, ReturnSlots: 1}, true
	case "__tetra_surface_host_v2_present_damage":
		return Signature{ParamSlots: 3, ReturnSlots: 1}, true
	case "__tetra_surface_host_v2_release_swapchain":
		return Signature{ParamSlots: 1, ReturnSlots: 1}, true
	case "__tetra_surface_host_v2_present_scene", "__tetra_surface_host_v2_clipboard":
		return Signature{ParamSlots: 5, ReturnSlots: 1}, true
	case "__tetra_surface_host_v2_settings":
		return Signature{ParamSlots: 7, ReturnSlots: 1}, true
	case "__tetra_surface_host_v2_ime":
		return Signature{ParamSlots: 6, ReturnSlots: 1}, true
	}

	const typedJoinPrefix = "__tetra_task_join_typed_"
	if strings.HasPrefix(name, typedJoinPrefix) {
		slots, err := strconv.Atoi(strings.TrimPrefix(name, typedJoinPrefix))
		if err != nil || slots < 2 || slots > 8 {
			return Signature{}, false
		}
		if slots > 4 {
			return Signature{ParamSlots: slots, ReturnSlots: 1}, true
		}
		return Signature{ParamSlots: slots, ReturnSlots: slots}, true
	}

	return Signature{}, false
}
