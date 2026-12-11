package lower

import (
	"fmt"
	"hash/fnv"
	frontend "tetra_language/compiler/frontend/syntax"
	ir "tetra_language/compiler/ir/model"
	"tetra_language/compiler/runtime/runtimeabi"
	"tetra_language/compiler/sema/semantics"
)

func (l *lowerer) lowerCallExpr(e *frontend.CallExpr) (int, error) {
	if semantics.IsSecretOperation(e.Name) {
		return l.lowerSecret(e)
	}
	sourceCall := e
	e = l.consumeArgTemporaryCallV2(e)
	if slots, ok, err := l.lowerEnumCaseConstructorCall(e, nil); ok {
		return slots, err
	}
	if slots, ok, err := l.lowerStructConstructorCall(e, nil); ok {
		return slots, err
	}
	if fieldInfo, base, ok, err := l.functionFieldCallSource(e.Name, e.At); err != nil {
		return 0, err
	} else if ok {
		return l.lowerStoredFunctionCall(e, fieldInfo, base)
	}
	if local, ok := l.locals[e.Name]; ok && local.FunctionTypeValue {
		if local.FunctionHandleValue {
			return l.lowerFunctionTypedParamCall(e, local)
		}
		if local.FunctionValue != "" && !local.Mutable {
			return l.lowerStoredFunctionCall(e, semantics.FunctionFieldInfo{
				FunctionValue: local.FunctionValue,
				FunctionParamTypes: append(
					[]string(nil),
					local.FunctionParamTypes...),
				FunctionParamOwnership: append(
					[]string(nil),
					local.FunctionParamOwnership...),
				FunctionReturnType: local.FunctionReturnType,
				FunctionThrowsType: local.FunctionThrowsType,
			}, local.Base)
		}
		return l.lowerFunctionTypedParamCall(e, local)
	}
	if global, ok := l.globals[e.Name]; ok && global.FunctionTypeValue {
		l.emitGlobalFunctionValueInitIfNeeded(global, e.At)
		return l.lowerGlobalStoredFunctionCall(e, global)
	}
	e = lowerCallExprWithBuiltinAlias(e)
	if slots, ok, err := l.lowerRawOffsetCall(e); ok {
		return slots, err
	}
	if slots, ok, err := l.lowerPtrAddValueCall(e); ok {
		return slots, err
	}
	if slots, ok, err := l.lowerAtomicBuiltinCall(e); ok {
		return slots, err
	}
	switch e.Name {
	case "core.slice_prefix":
		return l.lowerManagedSlicePrefix(e)
	case "core.collection_swap":
		return l.lowerCollectionOperation(e, ir.IRCollectionSwap)
	case "core.collection_transfer", "core.__collection_relocate_internal":
		return l.lowerCollectionOperation(e, ir.IRCollectionTransfer)
	case "core.__collection_slot_live_internal":
		return l.lowerCollectionOperation(e, ir.IRCollectionSlotLive)
	case "core.__collection_drop_prefix_internal", "core.__collection_drop_span_internal":
		return l.lowerCollectionDrop(e, e.Name == "core.__collection_drop_span_internal")
	case "core.start_async":
		return l.lowerFutureStart(e, false)
	case semantics.ScopedThreadStart:
		return l.lowerFutureStart(e, true)
	case semantics.ScopedThreadJoin:
		return l.lowerScopedThreadJoin(e)
	case semantics.ScopedChannelOpen, semantics.ScopedChannelControl,
		semantics.ScopedChannelSend, semantics.ScopedChannelReceive:
		return l.lowerScopedChannel(e)
	case "core.select", "core.join_all":
		return l.lowerFutureComposition(e)
	case "core.task_scope_open":
		return l.lowerScopeCall(e, runtimeabi.ActorScopeOpenSymbol, 1, 2)
	case "core.task_scope_cancel":
		return l.lowerScopeCall(e, runtimeabi.ActorScopeCancelSymbol, 2, 1)
	case "core.task_scope_close":
		return l.lowerScopeCall(e, runtimeabi.ActorScopeCloseSymbol, 2, 1)
	case "core.surface_inspector_enabled":
		if len(e.Args) != 0 {
			return 0, fmt.Errorf(
				"%s: core.surface_inspector_enabled expects no arguments", frontend.FormatPos(e.At),
			)
		}
		value := int32(0)
		if l.surfaceInspectorEnabled {
			value = 1
		}
		l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: value, Pos: e.At})
		return 1, nil
	case "core.surface_open":
		return l.lowerSurfaceRuntimeCall(e, "__tetra_surface_open", 4)
	case "core.surface_close":
		return l.lowerSurfaceRuntimeCall(e, "__tetra_surface_close", 1)
	case runtimeabi.SurfaceExchangeBuiltin, runtimeabi.SurfaceExchangeTextBuiltin,
		runtimeabi.SurfaceWaitBuiltin:
		return l.lowerSurfaceExchange(e)
	case "core.surface_poll_event_kind":
		return l.lowerSurfaceRuntimeCall(e, "__tetra_surface_poll_event_kind", 1)
	case "core.surface_poll_event_x":
		return l.lowerSurfaceRuntimeCall(e, "__tetra_surface_poll_event_x", 1)
	case "core.surface_poll_event_y":
		return l.lowerSurfaceRuntimeCall(e, "__tetra_surface_poll_event_y", 1)
	case "core.surface_poll_event_button":
		return l.lowerSurfaceRuntimeCall(e, "__tetra_surface_poll_event_button", 1)
	case "core.surface_poll_event_into":
		return l.lowerSurfaceRuntimeCall(e, "__tetra_surface_poll_event_into", 3)
	case "core.surface_poll_event_text_len":
		return l.lowerSurfaceRuntimeCall(e, "__tetra_surface_poll_event_text_len", 1)
	case "core.surface_poll_event_text_into":
		return l.lowerSurfaceRuntimeCall(e, "__tetra_surface_poll_event_text_into", 3)
	case "core.surface_clipboard_write_text":
		return l.lowerSurfaceRuntimeCall(e, "__tetra_surface_clipboard_write_text", 3)
	case "core.surface_clipboard_read_text_into":
		return l.lowerSurfaceRuntimeCall(
			e,
			"__tetra_surface_clipboard_read_text_into",
			3,
		)
	case "core.surface_poll_composition_into":
		return l.lowerSurfaceRuntimeCall(e, "__tetra_surface_poll_composition_into", 3)
	case "core.surface_begin_frame":
		return l.lowerSurfaceRuntimeCall(e, "__tetra_surface_begin_frame", 1)
	case "core.surface_present_rgba":
		return l.lowerSurfaceRuntimeCall(e, "__tetra_surface_present_rgba", 6)
	case "core.surface_now_ms":
		return l.lowerSurfaceRuntimeCall(e, runtimeabi.SurfaceNowMSSymbol, 0)
	case "core.surface_request_redraw":
		return l.lowerSurfaceRuntimeCall(e, "__tetra_surface_request_redraw", 1)
	case "core.surface_host_v2_abi_version":
		return l.lowerSurfaceRuntimeCall(e, "__tetra_surface_host_v2_abi_version", 0)
	case "core.surface_host_v2_window_create":
		return l.lowerSurfaceRuntimeCallWithPointerOnlySlice(
			e, "__tetra_surface_host_v2_window_create", 3, 1,
		)
	case "core.surface_host_v2_window_destroy":
		return l.lowerSurfaceRuntimeCall(e, "__tetra_surface_host_v2_window_destroy", 1)
	case "core.surface_host_v2_wait_events":
		return l.lowerSurfaceRuntimeCallWithPointerOnlySlice(
			e, "__tetra_surface_host_v2_wait_events", 4, 1,
		)
	case "core.surface_host_v2_acquire_frame":
		return l.lowerSurfaceRuntimeCall(e, "__tetra_surface_host_v2_acquire_frame", 4)
	case "core.exec_v1_domain_open":
		return l.lowerSurfaceRuntimeCall(e, "__tetra_exec_v1_domain_open", 4)
	case "core.exec_v1_prepare_batch":
		return l.lowerSurfaceRuntimeCall(e, "__tetra_exec_v1_prepare_batch", 4)
	case "core.exec_v1_submit":
		return l.lowerSurfaceRuntimeCall(e, "__tetra_exec_v1_submit", 1)
	case "core.exec_v1_join":
		return l.lowerSurfaceRuntimeCall(e, "__tetra_exec_v1_join", 3)
	case "core.exec_v1_cancel":
		return l.lowerSurfaceRuntimeCall(e, "__tetra_exec_v1_cancel", 2)
	case "core.exec_v1_domain_close":
		return l.lowerSurfaceRuntimeCall(e, "__tetra_exec_v1_domain_close", 1)
	case "core.surface_host_v2_frame_mapping":
		return l.lowerSurfaceRuntimeCall(e, "__tetra_surface_host_v2_frame_mapping", 2)
	case "core.surface_host_v2_cancel_frame":
		return l.lowerSurfaceRuntimeCall(e, "__tetra_surface_host_v2_cancel_frame", 2)
	case "core.surface_host_v2_resource_upload":
		return l.lowerSurfaceRuntimeCallWithPointerOnlySlice(
			e, "__tetra_surface_host_v2_resource_upload", 6, 3,
		)
	case "core.surface_host_v2_resource_release":
		return l.lowerSurfaceRuntimeCall(e, "__tetra_surface_host_v2_resource_release", 2)
	case "core.surface_host_v2_present_damage":
		return l.lowerSurfaceRuntimeCall(e, "__tetra_surface_host_v2_present_damage", 3)
	case "core.surface_host_v2_present_scene":
		return l.lowerSurfaceRuntimeCall(e, "__tetra_surface_host_v2_present_scene", 5)
	case "core.surface_host_v2_release_swapchain":
		return l.lowerSurfaceRuntimeCall(e, "__tetra_surface_host_v2_release_swapchain", 1)
	case "core.surface_host_v2_set_cursor":
		return l.lowerSurfaceRuntimeCall(e, "__tetra_surface_host_v2_set_cursor", 2)
	case "core.surface_host_v2_clipboard":
		return l.lowerSurfaceRuntimeCallWithPointerOnlySlice(e, "__tetra_surface_host_v2_clipboard", 5, 3)
	case "core.surface_host_v2_settings":
		return l.lowerSurfaceRuntimeCallWithPointerOnlySlice(e, "__tetra_surface_host_v2_settings", 7, 4)
	case "core.surface_host_v2_ime":
		return l.lowerSurfaceRuntimeCall(e, "__tetra_surface_host_v2_ime", 6)
	case "core.surface_host_v2_accessibility":
		return l.lowerSurfaceRuntimeCall(e, "__tetra_surface_host_v2_accessibility", 4)
	case "core.surface_host_v2_metrics":
		return l.lowerSurfaceRuntimeCall(e, "__tetra_surface_host_v2_metrics", 4)
	case "core.surface_v2_abi_version":
		return l.lowerSurfaceRuntimeCall(e, "__tetra_surface_v2_abi_version", 0)
	case "core.surface_v2_text_capabilities":
		return l.lowerSurfaceRuntimeCall(e, "__tetra_surface_v2_text_capabilities", 0)
	case "core.surface_v2_allocation_snapshot":
		return l.lowerSurfaceRuntimeCall(e, "__tetra_surface_v2_allocation_snapshot", 2)
	case "core.surface_v2_vulkan_abi_version":
		return l.lowerSurfaceRuntimeCall(e, "__tetra_surface_v2_vulkan_abi_version", 0)
	case "core.surface_v2_vulkan_probe":
		return l.lowerSurfaceRuntimeCall(e, "__tetra_surface_v2_vulkan_probe", 2)
	case "core.surface_v2_vulkan_device_create":
		return l.lowerSurfaceRuntimeCall(e, "__tetra_surface_v2_vulkan_device_create", 2)
	case "core.surface_v2_vulkan_device_destroy":
		return l.lowerSurfaceRuntimeCall(e, "__tetra_surface_v2_vulkan_device_destroy", 2)
	case "core.surface_v2_vulkan_submit_empty":
		return l.lowerSurfaceRuntimeCall(e, "__tetra_surface_v2_vulkan_submit_empty", 2)
	case "core.surface_v2_vulkan_shader_probe":
		return l.lowerSurfaceRuntimeCall(e, "__tetra_surface_v2_vulkan_shader_probe", 2)
	case "core.surface_v2_vulkan_compute_probe":
		return l.lowerSurfaceRuntimeCall(e, "__tetra_surface_v2_vulkan_compute_probe", 4)
	case "core.surface_v2_vulkan_fill_bgra":
		return l.lowerSurfaceRuntimeCall(e, "__tetra_surface_v2_vulkan_fill_bgra", 6)
	case "core.surface_v2_vulkan_fill_bgra_batch":
		return l.lowerSurfaceRuntimeCall(e, "__tetra_surface_v2_vulkan_fill_bgra_batch", 6)
	case "core.surface_v2_vulkan_stats":
		return l.lowerSurfaceRuntimeCall(e, "__tetra_surface_v2_vulkan_stats", 4)
	case "core.surface_v2_register_font":
		return l.lowerSurfaceRuntimeCallWithPointerOnlySlice(e, "__tetra_surface_v2_register_font", 5, 3)
	case "core.surface_v2_register_font_pack":
		return l.lowerSurfaceRuntimeCallWithPointerOnlySlice(
			e, "__tetra_surface_v2_register_font_pack", 2, 1,
		)
	case "core.surface_v2_release_font":
		return l.lowerSurfaceRuntimeCall(e, "__tetra_surface_v2_release_font", 1)
	case "core.surface_v2_shape_utf8":
		return l.lowerSurfaceRuntimeCallWithPointerOnlySlice(e, "__tetra_surface_v2_shape_utf8", 8, 4)
	case "core.surface_v2_raster_glyph":
		return l.lowerSurfaceRuntimeCallWithPointerOnlySlice(e, "__tetra_surface_v2_raster_glyph", 8, 5)
	case "core.surface_v2_asset_capabilities":
		return l.lowerSurfaceRuntimeCall(e, "__tetra_surface_v2_asset_capabilities", 0)
	case "core.surface_v2_asset_sha256":
		return l.lowerSurfaceRuntimeCall(e, "__tetra_surface_v2_asset_sha256", 4)
	case "core.surface_v2_asset_probe":
		return l.lowerSurfaceRuntimeCall(e, "__tetra_surface_v2_asset_probe", 10)
	case "core.surface_v2_asset_decode":
		return l.lowerSurfaceRuntimeCall(e, "__tetra_surface_v2_asset_decode", 14)
	case "core.spawn", "core.actor_export":
		if len(e.Args) != 1 {
			return 0, fmt.Errorf(
				"%s: spawn expects 1 argument",
				frontend.FormatPos(e.At),
			)
		}
		actorSlots := l.actorRefSlots()
		lit, ok := e.Args[0].(*frontend.StringLitExpr)
		if !ok {
			return 0, fmt.Errorf(
				"%s: spawn expects a string literal",
				frontend.FormatPos(e.At),
			)
		}
		name := string(lit.Value)
		if name == "" {
			return 0, fmt.Errorf(
				"%s: spawn expects a non-empty name",
				frontend.FormatPos(e.At),
			)
		}
		h := fnv.New32a()
		_, _ = h.Write([]byte(name))
		id := int32(h.Sum32())
		symbol, result := "__tetra_actor_spawn", actorSlots
		if e.Name == "core.actor_export" {
			symbol, result = runtimeabi.ActorExportNodeEntry, 1
		}
		l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: id, Pos: e.At})
		l.emit(
			ir.IRInstr{
				Kind:     ir.IRCall,
				Name:     symbol,
				ArgSlots: 1,
				RetSlots: result,
				Pos:      e.At,
			},
		)
		return result, nil
	case "core.spawn_remote":
		if len(e.Args) != 2 {
			return 0, fmt.Errorf(
				"%s: spawn_remote expects 2 arguments",
				frontend.FormatPos(e.At),
			)
		}
		actorSlots := l.actorRefSlots()
		nodeSlots, err := l.lowerExpr(e.Args[0])
		if err != nil {
			return 0, err
		}
		if nodeSlots != 1 {
			return 0, fmt.Errorf(
				"%s: spawn_remote expects a 1-slot node id",
				frontend.FormatPos(e.Args[0].Pos()),
			)
		}
		lit, ok := e.Args[1].(*frontend.StringLitExpr)
		if !ok {
			return 0, fmt.Errorf(
				"%s: spawn_remote expects a string literal",
				frontend.FormatPos(e.At),
			)
		}
		name := string(lit.Value)
		if name == "" {
			return 0, fmt.Errorf(
				"%s: spawn_remote expects a non-empty name",
				frontend.FormatPos(e.At),
			)
		}
		h := fnv.New32a()
		_, _ = h.Write([]byte(name))
		id := int32(h.Sum32())
		l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: id, Pos: e.At})
		l.emit(
			ir.IRInstr{
				Kind:     ir.IRCall,
				Name:     "__tetra_actor_spawn_remote",
				ArgSlots: 2,
				RetSlots: actorSlots,
				Pos:      e.At,
			},
		)
		return actorSlots, nil
	case "core.task_spawn_i32":
		if len(e.Args) != 1 {
			return 0, fmt.Errorf(
				"%s: task_spawn_i32 expects 1 argument",
				frontend.FormatPos(e.At),
			)
		}
		lit, ok := e.Args[0].(*frontend.StringLitExpr)
		if !ok {
			return 0, fmt.Errorf(
				"%s: task_spawn_i32 expects a string literal",
				frontend.FormatPos(e.At),
			)
		}
		name := string(lit.Value)
		if name == "" {
			return 0, fmt.Errorf(
				"%s: task_spawn_i32 expects a non-empty name",
				frontend.FormatPos(e.At),
			)
		}
		sig, ok := l.funcs[name]
		if !ok {
			return 0, fmt.Errorf(
				"%s: unknown task target '%s'",
				frontend.FormatPos(e.At),
				name,
			)
		}
		if sig.ReturnSlots != 1 {
			return 0, fmt.Errorf(
				"%s: task_spawn_i32 target must return 1 slot",
				frontend.FormatPos(e.At),
			)
		}
		h := fnv.New32a()
		_, _ = h.Write([]byte(name))
		id := int32(h.Sum32())
		l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: id, Pos: e.At})
		l.emit(
			ir.IRInstr{
				Kind:     ir.IRCall,
				Name:     "__tetra_task_spawn_i32",
				ArgSlots: 1,
				RetSlots: 2,
				Pos:      e.At,
			},
		)
		return 2, nil
	case "core.task_spawn_i32_typed":
		if len(e.TypeArgs) != 1 {
			return 0, fmt.Errorf(
				"%s: task_spawn_i32_typed expects one explicit error type argument",
				frontend.FormatPos(e.At),
			)
		}
		errorType := e.TypeArgs[0].Name
		if errorType == "" {
			return 0, fmt.Errorf(
				"%s: task_spawn_i32_typed missing resolved error type",
				frontend.FormatPos(e.At),
			)
		}
		_, handleInfo, err := semantics.EnsureTypedTaskHandleType(errorType, l.types)
		if err != nil {
			return 0, fmt.Errorf("%s: %v", frontend.FormatPos(e.TypeArgs[0].At), err)
		}
		if len(e.Args) != 1 {
			return 0, fmt.Errorf(
				"%s: task_spawn_i32_typed expects 1 argument",
				frontend.FormatPos(e.At),
			)
		}
		lit, ok := e.Args[0].(*frontend.StringLitExpr)
		if !ok {
			return 0, fmt.Errorf(
				"%s: task_spawn_i32_typed expects a string literal",
				frontend.FormatPos(e.At),
			)
		}
		name := string(lit.Value)
		if name == "" {
			return 0, fmt.Errorf(
				"%s: task_spawn_i32_typed expects a non-empty name",
				frontend.FormatPos(e.At),
			)
		}
		sig, ok := l.funcs[name]
		if !ok {
			return 0, fmt.Errorf(
				"%s: unknown task target '%s'",
				frontend.FormatPos(e.At),
				name,
			)
		}
		if handleInfo.SlotCount <= 4 {
			if sig.ReturnSlots != handleInfo.SlotCount {
				return 0, fmt.Errorf(
					"%s: task_spawn_i32_typed target return slot mismatch",
					frontend.FormatPos(e.At),
				)
			}
		} else if sig.ReturnType != "i32" {
			return 0, fmt.Errorf(
				"%s: task_spawn_i32_typed staged mode requires target return type i32",
				frontend.FormatPos(e.At),
			)
		}
		wrapperName := typedTaskWrapperName(name, errorType)
		h := fnv.New32a()
		_, _ = h.Write([]byte(wrapperName))
		id := int32(h.Sum32())
		l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: id, Pos: e.At})
		l.emit(
			ir.IRInstr{
				Kind:     ir.IRCall,
				Name:     "__tetra_task_spawn_i32",
				ArgSlots: 1,
				RetSlots: 2,
				Pos:      e.At,
			},
		)
		if handleInfo.SlotCount > 2 {
			statusLocal := l.allocScratchSlots(1)
			handleLocal := l.allocScratchSlots(1)
			l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: statusLocal, Pos: e.At})
			l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: handleLocal, Pos: e.At})
			l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: handleLocal, Pos: e.At})
			l.emitZeroSlots(handleInfo.SlotCount-2, e.At)
			l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: statusLocal, Pos: e.At})
		}
		return handleInfo.SlotCount, nil
	case "core.task_spawn_group_i32_typed":
		if len(e.TypeArgs) != 1 {
			return 0, fmt.Errorf(
				"%s: task_spawn_group_i32_typed expects one explicit error type argument",
				frontend.FormatPos(e.At),
			)
		}
		errorType := e.TypeArgs[0].Name
		if errorType == "" {
			return 0, fmt.Errorf(
				"%s: task_spawn_group_i32_typed missing resolved error type",
				frontend.FormatPos(e.At),
			)
		}
		_, handleInfo, err := semantics.EnsureTypedTaskHandleType(errorType, l.types)
		if err != nil {
			return 0, fmt.Errorf("%s: %v", frontend.FormatPos(e.TypeArgs[0].At), err)
		}
		if len(e.Args) != 2 {
			return 0, fmt.Errorf(
				"%s: task_spawn_group_i32_typed expects 2 arguments",
				frontend.FormatPos(e.At),
			)
		}
		groupSlots, err := l.lowerExpr(e.Args[0])
		if err != nil {
			return 0, err
		}
		if groupSlots != 1 {
			return 0, fmt.Errorf(
				"%s: task_spawn_group_i32_typed expects a 1-slot task.group handle",
				frontend.FormatPos(e.At),
			)
		}
		groupLocal := l.allocScratchSlots(1)
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: groupLocal, Pos: e.At})
		lit, ok := e.Args[1].(*frontend.StringLitExpr)
		if !ok {
			return 0, fmt.Errorf(
				"%s: task_spawn_group_i32_typed expects a string literal worker name",
				frontend.FormatPos(e.At),
			)
		}
		name := string(lit.Value)
		if name == "" {
			return 0, fmt.Errorf(
				"%s: task_spawn_group_i32_typed expects a non-empty name",
				frontend.FormatPos(e.At),
			)
		}
		sig, ok := l.funcs[name]
		if !ok {
			return 0, fmt.Errorf(
				"%s: unknown task target '%s'",
				frontend.FormatPos(e.At),
				name,
			)
		}
		if handleInfo.SlotCount <= 4 {
			if sig.ReturnSlots != handleInfo.SlotCount {
				return 0, fmt.Errorf(
					"%s: task_spawn_group_i32_typed target return slot mismatch",
					frontend.FormatPos(e.At),
				)
			}
		} else if sig.ReturnType != "i32" {
			return 0, fmt.Errorf(
				"%s: task_spawn_group_i32_typed staged mode requires target return type i32",
				frontend.FormatPos(e.At),
			)
		}

		activeLabel := l.newLabel()
		endLabel := l.newLabel()
		l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: groupLocal, Pos: e.At})
		l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: 0, Pos: e.At})
		l.emit(ir.IRInstr{Kind: ir.IRCmpEqI32, Pos: e.At})
		l.emit(ir.IRInstr{Kind: ir.IRJmpIfZero, Label: activeLabel, Pos: e.At})
		l.emitZeroSlots(handleInfo.SlotCount-1, e.At)
		l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: 1, Pos: e.At})
		l.emit(ir.IRInstr{Kind: ir.IRJmp, Label: endLabel, Pos: e.At})

		l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: activeLabel, Pos: e.At})
		wrapperName := typedTaskWrapperName(name, errorType)
		h := fnv.New32a()
		_, _ = h.Write([]byte(wrapperName))
		id := int32(h.Sum32())
		l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: groupLocal, Pos: e.At})
		l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: id, Pos: e.At})
		l.emit(
			ir.IRInstr{
				Kind:     ir.IRCall,
				Name:     "__tetra_task_spawn_group_i32",
				ArgSlots: 2,
				RetSlots: 2,
				Pos:      e.At,
			},
		)
		if handleInfo.SlotCount > 2 {
			statusLocal := l.allocScratchSlots(1)
			handleLocal := l.allocScratchSlots(1)
			l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: statusLocal, Pos: e.At})
			l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: handleLocal, Pos: e.At})
			l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: handleLocal, Pos: e.At})
			l.emitZeroSlots(handleInfo.SlotCount-2, e.At)
			l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: statusLocal, Pos: e.At})
		}
		l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: endLabel, Pos: e.At})
		return handleInfo.SlotCount, nil
	case "core.task_spawn_group_i32":
		if len(e.Args) != 2 {
			return 0, fmt.Errorf(
				"%s: task_spawn_group_i32 expects 2 arguments",
				frontend.FormatPos(e.At),
			)
		}
		groupSlots, err := l.lowerExpr(e.Args[0])
		if err != nil {
			return 0, err
		}
		if groupSlots != 1 {
			return 0, fmt.Errorf(
				"%s: task_spawn_group_i32 expects a 1-slot task.group handle",
				frontend.FormatPos(e.At),
			)
		}
		groupLocal := l.allocScratchSlots(1)
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: groupLocal, Pos: e.At})
		lit, ok := e.Args[1].(*frontend.StringLitExpr)
		if !ok {
			return 0, fmt.Errorf(
				"%s: task_spawn_group_i32 expects a string literal worker name",
				frontend.FormatPos(e.At),
			)
		}
		name := string(lit.Value)
		if name == "" {
			return 0, fmt.Errorf(
				"%s: task_spawn_group_i32 expects a non-empty name",
				frontend.FormatPos(e.At),
			)
		}
		sig, ok := l.funcs[name]
		if !ok {
			return 0, fmt.Errorf(
				"%s: unknown task target '%s'",
				frontend.FormatPos(e.At),
				name,
			)
		}
		if sig.ReturnSlots != 1 {
			return 0, fmt.Errorf(
				"%s: task_spawn_group_i32 target must return 1 slot",
				frontend.FormatPos(e.At),
			)
		}

		activeLabel := l.newLabel()
		endLabel := l.newLabel()
		// group == 0 => canceled handle
		l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: groupLocal, Pos: e.At})
		l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: 0, Pos: e.At})
		l.emit(ir.IRInstr{Kind: ir.IRCmpEqI32, Pos: e.At})
		l.emit(ir.IRInstr{Kind: ir.IRJmpIfZero, Label: activeLabel, Pos: e.At})
		l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: 0, Pos: e.At})
		l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: 1, Pos: e.At})
		l.emit(ir.IRInstr{Kind: ir.IRJmp, Label: endLabel, Pos: e.At})

		l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: activeLabel, Pos: e.At})
		h := fnv.New32a()
		_, _ = h.Write([]byte(name))
		id := int32(h.Sum32())
		l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: groupLocal, Pos: e.At})
		l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: id, Pos: e.At})
		l.emit(
			ir.IRInstr{
				Kind:     ir.IRCall,
				Name:     "__tetra_task_spawn_group_i32",
				ArgSlots: 2,
				RetSlots: 2,
				Pos:      e.At,
			},
		)
		l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: endLabel, Pos: e.At})
		return 2, nil
	case "core.recv":
		if len(e.Args) != 0 {
			return 0, fmt.Errorf(
				"%s: recv expects 0 arguments",
				frontend.FormatPos(e.At),
			)
		}
		l.emit(
			ir.IRInstr{
				Kind:     ir.IRCall,
				Name:     "__tetra_actor_recv",
				ArgSlots: 0,
				RetSlots: 1,
				Pos:      e.At,
			},
		)
		return 1, nil
	case "core.recv_msg":
		if len(e.Args) != 0 {
			return 0, fmt.Errorf(
				"%s: recv_msg expects 0 arguments",
				frontend.FormatPos(e.At),
			)
		}
		l.emit(
			ir.IRInstr{
				Kind:     ir.IRCall,
				Name:     "__tetra_actor_recv_msg",
				ArgSlots: 0,
				RetSlots: 2,
				Pos:      e.At,
			},
		)
		return 2, nil
	case "core.recv_typed":
		if slots, handled, err := l.lowerSendTypedOwnedV2(e); handled {
			return slots, err
		}
		if len(e.Args) != 0 {
			return 0, fmt.Errorf(
				"%s: recv_typed expects 0 arguments",
				frontend.FormatPos(e.At),
			)
		}
		if len(e.TypeArgs) != 1 {
			return 0, fmt.Errorf(
				"%s: recv_typed expects one explicit type argument",
				frontend.FormatPos(e.At),
			)
		}
		msgType := e.TypeArgs[0].Name
		info, ok := l.types[msgType]
		if !ok || info.Kind != semantics.TypeEnum {
			return 0, fmt.Errorf(
				"%s: recv_typed expects an enum type argument",
				frontend.FormatPos(e.At),
			)
		}
		base := l.allocScratchSlots(info.SlotCount)
		tagBase := typedActorMessageTagBase(msgType)
		nonNegativeLabel := l.newLabel()
		mismatchLabel := l.newLabel()
		endLabel := l.newLabel()
		localOnly := l.target == "linux-x64" && !l.typedActorWirePayload(info)
		var nextMessage int
		if localOnly {
			nextMessage = l.newLabel()
			l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: nextMessage, Pos: e.At})
		}
		l.emit(
			ir.IRInstr{
				Kind:     ir.IRCall,
				Name:     "__tetra_actor_recv_begin",
				ArgSlots: 0,
				RetSlots: 1,
				Pos:      e.At,
			},
		)
		l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: tagBase, Pos: e.At})
		l.emit(ir.IRInstr{Kind: ir.IRSubI32, Pos: e.At})
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: base, Pos: e.At})
		if localOnly {
			l.emit(ir.IRInstr{Kind: ir.IRCall, Name: "__tetra_actor_sender", RetSlots: 2, Pos: e.At})
			high := l.allocScratchSlots(1)
			l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: high, Pos: e.At})
			l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: l.ensureDiscardLocal(), Pos: e.At})
			l.branchIfRemoteActor(high, nextMessage, e.At)
		}

		l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: base, Pos: e.At})
		l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: 0, Pos: e.At})
		l.emit(ir.IRInstr{Kind: ir.IRCmpLtI32, Pos: e.At})
		l.emit(ir.IRInstr{Kind: ir.IRJmpIfZero, Label: nonNegativeLabel, Pos: e.At})
		l.emit(ir.IRInstr{Kind: ir.IRJmp, Label: mismatchLabel, Pos: e.At})

		l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: nonNegativeLabel, Pos: e.At})
		l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: base, Pos: e.At})
		l.emit(
			ir.IRInstr{Kind: ir.IRConstI32, Imm: int32(len(info.EnumCases)), Pos: e.At},
		)
		l.emit(ir.IRInstr{Kind: ir.IRCmpLtI32, Pos: e.At})
		l.emit(ir.IRInstr{Kind: ir.IRJmpIfZero, Label: mismatchLabel, Pos: e.At})
		for slot := 0; slot < info.SlotCount-1; slot++ {
			l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: int32(slot), Pos: e.At})
			l.emit(
				ir.IRInstr{
					Kind:     ir.IRCall,
					Name:     "__tetra_actor_recv_slot",
					ArgSlots: 1,
					RetSlots: 1,
					Pos:      e.At,
				},
			)
			l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: base + 1 + slot, Pos: e.At})
		}
		l.emit(ir.IRInstr{Kind: ir.IRJmp, Label: endLabel, Pos: e.At})

		l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: mismatchLabel, Pos: e.At})
		l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: 0, Pos: e.At})
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: base, Pos: e.At})
		for slot := 0; slot < info.SlotCount-1; slot++ {
			l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: -1, Pos: e.At})
			l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: base + 1 + slot, Pos: e.At})
		}
		l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: endLabel, Pos: e.At})
		for slot := 0; slot < info.SlotCount; slot++ {
			l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: base + slot, Pos: e.At})
		}
		return info.SlotCount, nil
	case "core.send_typed":
		if slots, handled, err := l.lowerSendTypedOwnedV2(e); handled {
			return slots, err
		}
		if len(e.Args) != 2 {
			return 0, fmt.Errorf(
				"%s: send_typed expects 2 arguments",
				frontend.FormatPos(e.At),
			)
		}
		actorSlots := l.actorRefSlots()
		targetSlots, err := l.lowerExpr(e.Args[0])
		if err != nil {
			return 0, err
		}
		if targetSlots != actorSlots {
			return 0, fmt.Errorf(
				"%s: send_typed expects actor target",
				frontend.FormatPos(e.Args[0].Pos()),
			)
		}
		targetLocal := l.allocScratchSlots(actorSlots)
		for slot := actorSlots - 1; slot >= 0; slot-- {
			l.emit(
				ir.IRInstr{Kind: ir.IRStoreLocal, Local: targetLocal + slot, Pos: e.At},
			)
		}
		msgType, err := l.inferExprType(e.Args[1])
		if err != nil {
			return 0, err
		}
		info, ok := l.types[msgType]
		if !ok || info.Kind != semantics.TypeEnum {
			return 0, fmt.Errorf(
				"%s: send_typed expects an enum message",
				frontend.FormatPos(e.Args[1].Pos()),
			)
		}
		localOnly := l.target == "linux-x64" && !l.typedActorWirePayload(info)
		var remoteTarget int
		if localOnly {
			remoteTarget = l.newLabel()
			l.branchIfRemoteActor(targetLocal+1, remoteTarget, e.At)
		}
		msgBase := l.allocScratchSlots(info.SlotCount)
		msgSlots, err := l.lowerExpr(e.Args[1])
		if err != nil {
			return 0, err
		}
		if msgSlots != info.SlotCount {
			return 0, fmt.Errorf(
				"%s: send_typed message slot mismatch",
				frontend.FormatPos(e.Args[1].Pos()),
			)
		}
		for slot := info.SlotCount - 1; slot >= 0; slot-- {
			l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: msgBase + slot, Pos: e.At})
		}
		for slot := 0; slot < actorSlots; slot++ {
			l.emit(
				ir.IRInstr{Kind: ir.IRLoadLocal, Local: targetLocal + slot, Pos: e.At},
			)
		}
		l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: msgBase, Pos: e.At})
		l.emit(
			ir.IRInstr{
				Kind: ir.IRConstI32,
				Imm:  typedActorMessageTagBase(msgType),
				Pos:  e.At,
			},
		)
		l.emit(ir.IRInstr{Kind: ir.IRAddI32, Pos: e.At})
		l.emit(
			ir.IRInstr{Kind: ir.IRConstI32, Imm: int32(info.SlotCount - 1), Pos: e.At},
		)
		l.emit(
			ir.IRInstr{
				Kind:     ir.IRCall,
				Name:     "__tetra_actor_send_begin",
				ArgSlots: actorSlots + 2,
				RetSlots: 1,
				Pos:      e.At,
			},
		)
		beginResult := l.allocScratchSlots(1)
		beginFailedLabel := l.newLabel()
		endLabel := l.newLabel()
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: beginResult, Pos: e.At})
		l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: beginResult, Pos: e.At})
		l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: 0, Pos: e.At})
		l.emit(ir.IRInstr{Kind: ir.IRCmpEqI32, Pos: e.At})
		l.emit(ir.IRInstr{Kind: ir.IRJmpIfZero, Label: beginFailedLabel, Pos: e.At})
		discard := l.ensureDiscardLocal()
		for slot := 0; slot < info.SlotCount-1; slot++ {
			l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: int32(slot), Pos: e.At})
			l.emit(
				ir.IRInstr{Kind: ir.IRLoadLocal, Local: msgBase + 1 + slot, Pos: e.At},
			)
			l.emit(
				ir.IRInstr{
					Kind:     ir.IRCall,
					Name:     "__tetra_actor_send_slot",
					ArgSlots: 2,
					RetSlots: 1,
					Pos:      e.At,
				},
			)
			l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: discard, Pos: e.At})
		}
		l.emit(
			ir.IRInstr{
				Kind:     ir.IRCall,
				Name:     "__tetra_actor_send_commit",
				ArgSlots: 0,
				RetSlots: 1,
				Pos:      e.At,
			},
		)
		l.emit(ir.IRInstr{Kind: ir.IRJmp, Label: endLabel, Pos: e.At})
		l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: beginFailedLabel, Pos: e.At})
		l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: beginResult, Pos: e.At})
		if localOnly {
			l.emit(ir.IRInstr{Kind: ir.IRJmp, Label: endLabel, Pos: e.At})
			l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: remoteTarget, Pos: e.At})
			l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: -3, Pos: e.At})
		}
		l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: endLabel, Pos: e.At})
		return 1, nil
	case "core.self":
		if len(e.Args) != 0 {
			return 0, fmt.Errorf(
				"%s: self expects 0 arguments",
				frontend.FormatPos(e.At),
			)
		}
		actorSlots := l.actorRefSlots()
		l.emit(
			ir.IRInstr{
				Kind:     ir.IRCall,
				Name:     "__tetra_actor_self",
				ArgSlots: 0,
				RetSlots: actorSlots,
				Pos:      e.At,
			},
		)
		return actorSlots, nil
	case "core.sender":
		if len(e.Args) != 0 {
			return 0, fmt.Errorf(
				"%s: sender expects 0 arguments",
				frontend.FormatPos(e.At),
			)
		}
		actorSlots := l.actorRefSlots()
		l.emit(
			ir.IRInstr{
				Kind:     ir.IRCall,
				Name:     "__tetra_actor_sender",
				ArgSlots: 0,
				RetSlots: actorSlots,
				Pos:      e.At,
			},
		)
		return actorSlots, nil
	case "core.sym_addr":
		if len(e.Args) != 1 {
			return 0, fmt.Errorf(
				"%s: sym_addr expects 1 argument",
				frontend.FormatPos(e.At),
			)
		}
		lit, ok := e.Args[0].(*frontend.StringLitExpr)
		if !ok {
			return 0, fmt.Errorf(
				"%s: sym_addr expects a string literal",
				frontend.FormatPos(e.At),
			)
		}
		name := string(lit.Value)
		if name == "" {
			return 0, fmt.Errorf(
				"%s: sym_addr expects a non-empty symbol name",
				frontend.FormatPos(e.At),
			)
		}
		l.emit(ir.IRInstr{Kind: ir.IRSymAddr, Name: name, Pos: e.At})
		return 1, nil
	case "core.actor_recv_system":
		return l.lowerActorSystemReceiveCall(e, 0, false)
	case "core.actor_recv_system_poll":
		return l.lowerActorSystemReceiveCall(e, 1, false)
	case "core.actor_recv_system_until":
		return l.lowerActorSystemReceiveCall(e, 2, true)
	}
	return l.lowerResolvedCall(
		e,
		sourceCall,
	)
}
