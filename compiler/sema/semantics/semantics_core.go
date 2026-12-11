package semantics

import "tetra_language/compiler/runtime/runtimeabi"

func builtinFuncSigs(types map[string]*TypeInfo) (map[string]FuncSig, error) {
	_, err := ensureTypeInfo("[]u8", types)
	if err != nil {
		return nil, err
	}
	_, err = ensureTypeInfo("[]i32", types)
	if err != nil {
		return nil, err
	}
	_, err = ensureTypeInfo("[]u16", types)
	if err != nil {
		return nil, err
	}
	_, err = ensureTypeInfo("[]bool", types)
	if err != nil {
		return nil, err
	}
	strInfo, err := ensureTypeInfo("str", types)
	if err != nil {
		return nil, err
	}
	actorInfo, err := ensureTypeInfo("actor", types)
	if err != nil {
		return nil, err
	}
	actorMsgInfo, err := ensureTypeInfo("actor.msg", types)
	if err != nil {
		return nil, err
	}
	actorRecvResultI32, err := ensureTypeInfo("actor.recv_result_i32", types)
	if err != nil {
		return nil, err
	}
	actorRecvMsgResult, err := ensureTypeInfo("actor.recv_msg_result", types)
	if err != nil {
		return nil, err
	}
	actorStatusInfo, err := ensureTypeInfo("actor.status", types)
	if err != nil {
		return nil, err
	}
	actorStatusRawInfo, err := ensureTypeInfo("actor.status_result_raw", types)
	if err != nil {
		return nil, err
	}
	actorExitReasonInfo, err := ensureTypeInfo("actor.exit_reason", types)
	if err != nil {
		return nil, err
	}
	actorWaitResultInfo, err := ensureTypeInfo("actor.wait_result", types)
	if err != nil {
		return nil, err
	}
	actorMonitorInfo, err := ensureTypeInfo("actor.monitor", types)
	if err != nil {
		return nil, err
	}
	actorSystemRecvRawInfo, err := ensureTypeInfo("actor.system_recv_raw", types)
	if err != nil {
		return nil, err
	}
	ptrInfo, err := ensureTypeInfo("ptr", types)
	if err != nil {
		return nil, err
	}
	taskGroupInfo, err := ensureTypeInfo("task.group", types)
	if err != nil {
		return nil, err
	}
	taskErrorInfo, err := ensureTypeInfo("task.error", types)
	if err != nil {
		return nil, err
	}
	taskHandleI32, err := ensureTypeInfo("task.i32", types)
	if err != nil {
		return nil, err
	}
	taskResultI32, err := ensureTypeInfo("task.result_i32", types)
	if err != nil {
		return nil, err
	}
	sliceU8, err := ensureTypeInfo("[]u8", types)
	if err != nil {
		return nil, err
	}
	sliceI32, err := ensureTypeInfo("[]i32", types)
	if err != nil {
		return nil, err
	}
	sliceU16, err := ensureTypeInfo("[]u16", types)
	if err != nil {
		return nil, err
	}
	sliceBool, err := ensureTypeInfo("[]bool", types)
	if err != nil {
		return nil, err
	}

	islandInfo, err := ensureTypeInfo("island", types)
	if err != nil {
		return nil, err
	}
	capIO, err := ensureTypeInfo("cap.io", types)
	if err != nil {
		return nil, err
	}
	capMem, err := ensureTypeInfo("cap.mem", types)
	if err != nil {
		return nil, err
	}
	rawLayout, err := ensureTypeInfo(rawLayoutTypeName, types)
	if err != nil {
		return nil, err
	}
	rawAllocator, err := ensureTypeInfo(rawAllocatorTypeName, types)
	if err != nil {
		return nil, err
	}
	rawAllocation, err := ensureTypeInfo(rawAllocationTypeName, types)
	if err != nil {
		return nil, err
	}
	rawAllocateError, err := ensureTypeInfo(rawAllocateErrorTypeName, types)
	if err != nil {
		return nil, err
	}
	rawFreeResult, err := ensureTypeInfo(rawFreeResultTypeName, types)
	if err != nil {
		return nil, err
	}
	consentToken, err := ensureTypeInfo("consent.token", types)
	if err != nil {
		return nil, err
	}
	secretI32, err := ensureTypeInfo("secret.i32", types)
	if err != nil {
		return nil, err
	}
	optionalI32, err := ensureTypeInfo("i32?", types)
	if err != nil {
		return nil, err
	}
	optionalU32, err := ensureTypeInfo("u32?", types)
	if err != nil {
		return nil, err
	}

	specs := map[string]funcSigSpec{
		"core.i64_from_i32": {
			ParamTypes:        []string{"i32"},
			ParamSlots:        1,
			ReturnType:        "i64",
			ReturnSlots:       1,
			ReturnRegionParam: regionNone,
		},
		"core.i64_from_u32": {
			ParamTypes:        []string{"u32"},
			ParamSlots:        1,
			ReturnType:        "i64",
			ReturnSlots:       1,
			ReturnRegionParam: regionNone,
		},
		"core.i32_from_i64": {
			ParamTypes:        []string{"i64"},
			ParamSlots:        1,
			ReturnType:        optionalI32.Name,
			ReturnSlots:       optionalI32.SlotCount,
			ReturnRegionParam: regionNone,
		},
		"core.i32_from_u32": {
			ParamTypes:        []string{"u32"},
			ParamSlots:        1,
			ReturnType:        optionalI32.Name,
			ReturnSlots:       optionalI32.SlotCount,
			ReturnRegionParam: regionNone,
		},
		"core.u32_from_i32": {
			ParamTypes:        []string{"i32"},
			ParamSlots:        1,
			ReturnType:        optionalU32.Name,
			ReturnSlots:       optionalU32.SlotCount,
			ReturnRegionParam: regionNone,
		},
		"core.u32_from_i64": {
			ParamTypes:        []string{"i64"},
			ParamSlots:        1,
			ReturnType:        optionalU32.Name,
			ReturnSlots:       optionalU32.SlotCount,
			ReturnRegionParam: regionNone,
		},
		"core.surface_inspector_enabled": {
			ParamTypes:        nil,
			ParamSlots:        0,
			ReturnType:        "bool",
			ReturnSlots:       1,
			ReturnRegionParam: regionNone,
		},
		"core.__alloc_bytes_internal": {
			ParamTypes:        []string{"i32"},
			ParamSlots:        1,
			ReturnType:        "ptr",
			ReturnSlots:       ptrInfo.SlotCount,
			ReturnRegionParam: regionNone,
		},
		"core.__shadow_stack_token_internal": {
			ParamTypes:        []string{"i32"},
			ParamSlots:        1,
			ReturnType:        "ptr",
			ReturnSlots:       ptrInfo.SlotCount,
			ReturnRegionParam: regionNone,
		},
		"core.memrt_allocator": {
			ParamNames:          []string{"mem"},
			ParamTypes:          []string{capMem.Name},
			ParamSlots:          capMem.SlotCount,
			ReturnType:          rawAllocator.Name,
			ReturnSlots:         rawAllocator.SlotCount,
			ReturnRegionParam:   regionNone,
			ReturnResourceParam: regionNone,
		},
		"core.allocate_raw": {
			ParamNames:     []string{"layout", "allocator", "mem"},
			ParamTypes:     []string{rawLayout.Name, rawAllocator.Name, capMem.Name},
			ParamOwnership: []string{"", "borrow", ""},
			ParamSlots:     rawLayout.SlotCount + rawAllocator.SlotCount + capMem.SlotCount,
			ReturnType:     rawAllocation.Name,
			ThrowsType:     rawAllocateError.Name,
			// Throwing calls use the physical result tuple
			// (success payload, error payload, status).  raw.Allocation is five
			// qwords and raw.AllocateError is two qwords.
			ReturnSlots:         rawAllocation.SlotCount + rawAllocateError.SlotCount + 1,
			ReturnRegionParam:   regionNone,
			ReturnResourceParam: regionNone,
		},
		"core.borrow_raw": {
			ParamNames:          []string{"allocation"},
			ParamTypes:          []string{rawAllocation.Name},
			ParamOwnership:      []string{"borrow"},
			ParamSlots:          rawAllocation.SlotCount,
			ReturnType:          ptrInfo.Name,
			ReturnSlots:         ptrInfo.SlotCount,
			ReturnRegionParam:   0,
			ReturnResourceParam: regionNone,
		},
		"core.free_raw": {
			ParamNames:          []string{"allocation", "mem"},
			ParamTypes:          []string{rawAllocation.Name, capMem.Name},
			ParamOwnership:      []string{"consume", ""},
			ParamSlots:          rawAllocation.SlotCount + capMem.SlotCount,
			ReturnType:          rawFreeResult.Name,
			ReturnSlots:         rawFreeResult.SlotCount,
			ReturnRegionParam:   regionNone,
			ReturnResourceParam: regionNone,
			ReturnResourceSummary: ReturnResourceSummary{
				"$case1.payload0": {{ParamIndex: 0}},
			},
		},
		"core.make_u8": {
			ParamTypes:        []string{"i32"},
			ParamSlots:        1,
			ReturnType:        sliceU8.Name,
			ReturnSlots:       sliceU8.SlotCount,
			ReturnRegionParam: regionNone,
		},
		"core.collection_new": {
			ParamTypes:        []string{"i32"},
			ParamSlots:        1,
			ReturnType:        "slice",
			ReturnSlots:       2,
			ReturnRegionParam: regionNone,
		},
		"core.collection_swap": {
			ParamTypes:        []string{"slice", "i32", "i32"},
			ParamOwnership:    []string{"inout"},
			ParamSlots:        4,
			ReturnType:        "void",
			ReturnRegionParam: regionNone,
		},
		"core.collection_transfer": {
			ParamTypes:        []string{"slice", "i32", "slice", "i32", "i32"},
			ParamOwnership:    []string{"inout", "", "inout"},
			ParamSlots:        7,
			ReturnType:        "void",
			ReturnRegionParam: regionNone,
		},
		collectionRelocateBuiltin: {
			ParamTypes:        []string{"slice", "i32", "i32"},
			ParamOwnership:    []string{"inout"},
			ParamSlots:        4,
			ReturnType:        "void",
			ReturnRegionParam: regionNone,
		},
		collectionSlotLiveBuiltin: {
			ParamTypes:        []string{"slice", "i32"},
			ParamOwnership:    []string{"borrow"},
			ParamSlots:        3,
			ReturnType:        "bool",
			ReturnSlots:       1,
			ReturnRegionParam: regionNone,
		},
		collectionDropPrefixBuiltin: {
			ParamTypes:        []string{"slice", "i32"},
			ParamOwnership:    []string{"inout"},
			ParamSlots:        3,
			ReturnType:        "void",
			ReturnRegionParam: regionNone,
		},
		collectionDropSpanBuiltin: {
			ParamTypes:        []string{"slice", "i32", "i32"},
			ParamOwnership:    []string{"inout"},
			ParamSlots:        4,
			ReturnType:        "void",
			ReturnRegionParam: regionNone,
		},
		"core.slice_new": {
			ParamTypes:        []string{"i32"},
			ParamSlots:        1,
			ReturnType:        "slice",
			ReturnSlots:       2,
			ReturnRegionParam: regionNone,
		},
		"core.slice_prefix": {
			ParamTypes:        []string{"slice", "i32"},
			ParamOwnership:    []string{"borrow"},
			ParamSlots:        3,
			ReturnType:        "slice",
			ReturnSlots:       2,
			ReturnRegionParam: 0,
		},
		"core.slice_pack": {
			ParamTypes:        []string{"T"},
			ParamSlots:        1,
			ReturnType:        "i32",
			ReturnSlots:       1,
			ReturnRegionParam: regionNone,
		},
		"core.slice_unpack": {
			ParamTypes:        []string{"i32"},
			ParamSlots:        1,
			ReturnType:        "T",
			ReturnSlots:       1,
			ReturnRegionParam: regionNone,
		},
		"core.bool_to_i32": {
			ParamTypes:        []string{"bool"},
			ParamSlots:        1,
			ReturnType:        "i32",
			ReturnSlots:       1,
			ReturnRegionParam: regionNone,
		},
		"core.i32_to_bool": {
			ParamTypes:        []string{"i32"},
			ParamSlots:        1,
			ReturnType:        "bool",
			ReturnSlots:       1,
			ReturnRegionParam: regionNone,
		},
		"core.make_u16": {
			ParamTypes:        []string{"i32"},
			ParamSlots:        1,
			ReturnType:        sliceU16.Name,
			ReturnSlots:       sliceU16.SlotCount,
			ReturnRegionParam: regionNone,
		},
		"core.make_i32": {
			ParamTypes:        []string{"i32"},
			ParamSlots:        1,
			ReturnType:        sliceI32.Name,
			ReturnSlots:       sliceI32.SlotCount,
			ReturnRegionParam: regionNone,
		},
		"core.make_bool": {
			ParamTypes:        []string{"i32"},
			ParamSlots:        1,
			ReturnType:        sliceBool.Name,
			ReturnSlots:       sliceBool.SlotCount,
			ReturnRegionParam: regionNone,
		},
		"core.raw_slice_u8_from_parts": {
			ParamTypes:        []string{"ptr", "i32", capMem.Name},
			ParamSlots:        3,
			ReturnType:        sliceU8.Name,
			ReturnSlots:       sliceU8.SlotCount,
			ReturnRegionParam: 0,
		},
		"core.raw_slice_u16_from_parts": {
			ParamTypes:        []string{"ptr", "i32", capMem.Name},
			ParamSlots:        3,
			ReturnType:        sliceU16.Name,
			ReturnSlots:       sliceU16.SlotCount,
			ReturnRegionParam: 0,
		},
		"core.raw_slice_i32_from_parts": {
			ParamTypes:        []string{"ptr", "i32", capMem.Name},
			ParamSlots:        3,
			ReturnType:        sliceI32.Name,
			ReturnSlots:       sliceI32.SlotCount,
			ReturnRegionParam: 0,
		},
		"core.raw_slice_bool_from_parts": {
			ParamTypes:        []string{"ptr", "i32", capMem.Name},
			ParamSlots:        3,
			ReturnType:        sliceBool.Name,
			ReturnSlots:       sliceBool.SlotCount,
			ReturnRegionParam: 0,
		},
		"core.slice_window_u8": {
			ParamTypes:        []string{sliceU8.Name, "i32", "i32"},
			ParamOwnership:    []string{"borrow"},
			ParamSlots:        sliceU8.SlotCount + 2,
			ReturnType:        sliceU8.Name,
			ReturnSlots:       sliceU8.SlotCount,
			ReturnRegionParam: 0,
		},
		"core.slice_window_u16": {
			ParamTypes:        []string{sliceU16.Name, "i32", "i32"},
			ParamOwnership:    []string{"borrow"},
			ParamSlots:        sliceU16.SlotCount + 2,
			ReturnType:        sliceU16.Name,
			ReturnSlots:       sliceU16.SlotCount,
			ReturnRegionParam: 0,
		},
		"core.slice_window_i32": {
			ParamTypes:        []string{sliceI32.Name, "i32", "i32"},
			ParamOwnership:    []string{"borrow"},
			ParamSlots:        sliceI32.SlotCount + 2,
			ReturnType:        sliceI32.Name,
			ReturnSlots:       sliceI32.SlotCount,
			ReturnRegionParam: 0,
		},
		"core.slice_window_bool": {
			ParamTypes:        []string{sliceBool.Name, "i32", "i32"},
			ParamOwnership:    []string{"borrow"},
			ParamSlots:        sliceBool.SlotCount + 2,
			ReturnType:        sliceBool.Name,
			ReturnSlots:       sliceBool.SlotCount,
			ReturnRegionParam: 0,
		},
		"core.slice_prefix_u8": {
			ParamTypes:        []string{sliceU8.Name, "i32"},
			ParamOwnership:    []string{"borrow"},
			ParamSlots:        sliceU8.SlotCount + 1,
			ReturnType:        sliceU8.Name,
			ReturnSlots:       sliceU8.SlotCount,
			ReturnRegionParam: 0,
		},
		"core.slice_prefix_u16": {
			ParamTypes:        []string{sliceU16.Name, "i32"},
			ParamOwnership:    []string{"borrow"},
			ParamSlots:        sliceU16.SlotCount + 1,
			ReturnType:        sliceU16.Name,
			ReturnSlots:       sliceU16.SlotCount,
			ReturnRegionParam: 0,
		},
		"core.slice_prefix_i32": {
			ParamTypes:        []string{sliceI32.Name, "i32"},
			ParamOwnership:    []string{"borrow"},
			ParamSlots:        sliceI32.SlotCount + 1,
			ReturnType:        sliceI32.Name,
			ReturnSlots:       sliceI32.SlotCount,
			ReturnRegionParam: 0,
		},
		"core.slice_prefix_bool": {
			ParamTypes:        []string{sliceBool.Name, "i32"},
			ParamOwnership:    []string{"borrow"},
			ParamSlots:        sliceBool.SlotCount + 1,
			ReturnType:        sliceBool.Name,
			ReturnSlots:       sliceBool.SlotCount,
			ReturnRegionParam: 0,
		},
		"core.slice_suffix_u8": {
			ParamTypes:        []string{sliceU8.Name, "i32"},
			ParamOwnership:    []string{"borrow"},
			ParamSlots:        sliceU8.SlotCount + 1,
			ReturnType:        sliceU8.Name,
			ReturnSlots:       sliceU8.SlotCount,
			ReturnRegionParam: 0,
		},
		"core.slice_suffix_u16": {
			ParamTypes:        []string{sliceU16.Name, "i32"},
			ParamOwnership:    []string{"borrow"},
			ParamSlots:        sliceU16.SlotCount + 1,
			ReturnType:        sliceU16.Name,
			ReturnSlots:       sliceU16.SlotCount,
			ReturnRegionParam: 0,
		},
		"core.slice_suffix_i32": {
			ParamTypes:        []string{sliceI32.Name, "i32"},
			ParamOwnership:    []string{"borrow"},
			ParamSlots:        sliceI32.SlotCount + 1,
			ReturnType:        sliceI32.Name,
			ReturnSlots:       sliceI32.SlotCount,
			ReturnRegionParam: 0,
		},
		"core.slice_suffix_bool": {
			ParamTypes:        []string{sliceBool.Name, "i32"},
			ParamOwnership:    []string{"borrow"},
			ParamSlots:        sliceBool.SlotCount + 1,
			ReturnType:        sliceBool.Name,
			ReturnSlots:       sliceBool.SlotCount,
			ReturnRegionParam: 0,
		},
		"core.slice_borrow_u8": {
			ParamTypes:        []string{sliceU8.Name},
			ParamOwnership:    []string{"borrow"},
			ParamSlots:        sliceU8.SlotCount,
			ReturnType:        sliceU8.Name,
			ReturnSlots:       sliceU8.SlotCount,
			ReturnRegionParam: 0,
		},
		"core.slice_borrow_u16": {
			ParamTypes:        []string{sliceU16.Name},
			ParamOwnership:    []string{"borrow"},
			ParamSlots:        sliceU16.SlotCount,
			ReturnType:        sliceU16.Name,
			ReturnSlots:       sliceU16.SlotCount,
			ReturnRegionParam: 0,
		},
		"core.slice_borrow_i32": {
			ParamTypes:        []string{sliceI32.Name},
			ParamOwnership:    []string{"borrow"},
			ParamSlots:        sliceI32.SlotCount,
			ReturnType:        sliceI32.Name,
			ReturnSlots:       sliceI32.SlotCount,
			ReturnRegionParam: 0,
		},
		"core.slice_borrow_bool": {
			ParamTypes:        []string{sliceBool.Name},
			ParamOwnership:    []string{"borrow"},
			ParamSlots:        sliceBool.SlotCount,
			ReturnType:        sliceBool.Name,
			ReturnSlots:       sliceBool.SlotCount,
			ReturnRegionParam: 0,
		},
		"core.slice_copy_u8": {
			ParamTypes:        []string{sliceU8.Name},
			ParamOwnership:    []string{"borrow"},
			ParamSlots:        sliceU8.SlotCount,
			ReturnType:        sliceU8.Name,
			ReturnSlots:       sliceU8.SlotCount,
			ReturnRegionParam: regionNone,
		},
		"core.slice_copy_u16": {
			ParamTypes:        []string{sliceU16.Name},
			ParamOwnership:    []string{"borrow"},
			ParamSlots:        sliceU16.SlotCount,
			ReturnType:        sliceU16.Name,
			ReturnSlots:       sliceU16.SlotCount,
			ReturnRegionParam: regionNone,
		},
		"core.slice_copy_i32": {
			ParamTypes:        []string{sliceI32.Name},
			ParamOwnership:    []string{"borrow"},
			ParamSlots:        sliceI32.SlotCount,
			ReturnType:        sliceI32.Name,
			ReturnSlots:       sliceI32.SlotCount,
			ReturnRegionParam: regionNone,
		},
		"core.slice_copy_bool": {
			ParamTypes:        []string{sliceBool.Name},
			ParamOwnership:    []string{"borrow"},
			ParamSlots:        sliceBool.SlotCount,
			ReturnType:        sliceBool.Name,
			ReturnSlots:       sliceBool.SlotCount,
			ReturnRegionParam: regionNone,
		},
		"core.slice_copy_into_u8": {
			ParamTypes:        []string{sliceU8.Name, sliceU8.Name},
			ParamOwnership:    []string{"borrow", "inout"},
			ParamSlots:        sliceU8.SlotCount * 2,
			ReturnType:        "i32",
			ReturnSlots:       1,
			ReturnRegionParam: regionNone,
		},
		"core.slice_copy_into_u16": {
			ParamTypes:        []string{sliceU16.Name, sliceU16.Name},
			ParamOwnership:    []string{"borrow", "inout"},
			ParamSlots:        sliceU16.SlotCount * 2,
			ReturnType:        "i32",
			ReturnSlots:       1,
			ReturnRegionParam: regionNone,
		},
		"core.slice_copy_into_i32": {
			ParamTypes:        []string{sliceI32.Name, sliceI32.Name},
			ParamOwnership:    []string{"borrow", "inout"},
			ParamSlots:        sliceI32.SlotCount * 2,
			ReturnType:        "i32",
			ReturnSlots:       1,
			ReturnRegionParam: regionNone,
		},
		"core.slice_copy_into_bool": {
			ParamTypes:        []string{sliceBool.Name, sliceBool.Name},
			ParamOwnership:    []string{"borrow", "inout"},
			ParamSlots:        sliceBool.SlotCount * 2,
			ReturnType:        "i32",
			ReturnSlots:       1,
			ReturnRegionParam: regionNone,
		},
		"core.string_window": {
			ParamTypes:        []string{strInfo.Name, "i32", "i32"},
			ParamOwnership:    []string{"borrow"},
			ParamSlots:        strInfo.SlotCount + 2,
			ReturnType:        strInfo.Name,
			ReturnSlots:       strInfo.SlotCount,
			ReturnRegionParam: 0,
		},
		"core.string_prefix": {
			ParamTypes:        []string{strInfo.Name, "i32"},
			ParamOwnership:    []string{"borrow"},
			ParamSlots:        strInfo.SlotCount + 1,
			ReturnType:        strInfo.Name,
			ReturnSlots:       strInfo.SlotCount,
			ReturnRegionParam: 0,
		},
		"core.string_suffix": {
			ParamTypes:        []string{strInfo.Name, "i32"},
			ParamOwnership:    []string{"borrow"},
			ParamSlots:        strInfo.SlotCount + 1,
			ReturnType:        strInfo.Name,
			ReturnSlots:       strInfo.SlotCount,
			ReturnRegionParam: 0,
		},
		"core.string_borrow": {
			ParamTypes:        []string{strInfo.Name},
			ParamOwnership:    []string{"borrow"},
			ParamSlots:        strInfo.SlotCount,
			ReturnType:        strInfo.Name,
			ReturnSlots:       strInfo.SlotCount,
			ReturnRegionParam: 0,
		},
		"core.string_view_u8_unchecked": {
			ParamTypes:        []string{sliceU8.Name},
			ParamOwnership:    []string{"borrow"},
			ParamSlots:        sliceU8.SlotCount,
			ReturnType:        strInfo.Name,
			ReturnSlots:       strInfo.SlotCount,
			ReturnRegionParam: 0,
		},
		"core.string_copy": {
			ParamTypes:        []string{strInfo.Name},
			ParamOwnership:    []string{"borrow"},
			ParamSlots:        strInfo.SlotCount,
			ReturnType:        strInfo.Name,
			ReturnSlots:       strInfo.SlotCount,
			ReturnRegionParam: regionNone,
		},
		"core.string_copy_into": {
			ParamTypes:        []string{strInfo.Name, sliceU8.Name},
			ParamOwnership:    []string{"borrow", "inout"},
			ParamSlots:        strInfo.SlotCount + sliceU8.SlotCount,
			ReturnType:        "i32",
			ReturnSlots:       1,
			ReturnRegionParam: regionNone,
		},
		"core.f64_bits": {
			ParamTypes:        []string{"f64"},
			ParamSlots:        1,
			ReturnType:        "u64",
			ReturnSlots:       1,
			ReturnRegionParam: regionNone,
		},
		"core.f64_from_bits": {
			ParamTypes:        []string{"u64"},
			ParamSlots:        1,
			ReturnType:        "f64",
			ReturnSlots:       1,
			ReturnRegionParam: regionNone,
		},
		"core.island_new": {
			ParamTypes:        []string{"i32"},
			ParamSlots:        1,
			ReturnType:        "island",
			ReturnSlots:       islandInfo.SlotCount,
			ReturnRegionParam: regionNone,
		},
		"core.island_make_u8": {
			ParamTypes:        []string{"island", "i32"},
			ParamSlots:        2,
			ReturnType:        sliceU8.Name,
			ReturnSlots:       sliceU8.SlotCount,
			ReturnRegionParam: 0,
		},
		"core.island_make_u16": {
			ParamTypes:        []string{"island", "i32"},
			ParamSlots:        2,
			ReturnType:        sliceU16.Name,
			ReturnSlots:       sliceU16.SlotCount,
			ReturnRegionParam: 0,
		},
		"core.island_make_i32": {
			ParamTypes:        []string{"island", "i32"},
			ParamSlots:        2,
			ReturnType:        sliceI32.Name,
			ReturnSlots:       sliceI32.SlotCount,
			ReturnRegionParam: 0,
		},
		"core.island_make_bool": {
			ParamTypes:        []string{"island", "i32"},
			ParamSlots:        2,
			ReturnType:        sliceBool.Name,
			ReturnSlots:       sliceBool.SlotCount,
			ReturnRegionParam: 0,
		},
		"core.island_reset": {
			ParamTypes:        []string{"island"},
			ParamOwnership:    []string{"consume"},
			ParamSlots:        1,
			ReturnType:        "island",
			ReturnSlots:       islandInfo.SlotCount,
			ReturnRegionParam: regionNone,
		},
		"core.cap_io": {
			ParamTypes:        nil,
			ParamSlots:        0,
			ReturnType:        capIO.Name,
			ReturnSlots:       capIO.SlotCount,
			ReturnRegionParam: regionNone,
		},
		"core.cap_mem": {
			ParamTypes:        nil,
			ParamSlots:        0,
			ReturnType:        capMem.Name,
			ReturnSlots:       capMem.SlotCount,
			ReturnRegionParam: regionNone,
		},
		"core.load_i32": {
			ParamTypes:        []string{"ptr", capMem.Name},
			ParamSlots:        2,
			ReturnType:        "i32",
			ReturnSlots:       1,
			ReturnRegionParam: regionNone,
		},
		"core.store_i32": {
			ParamTypes:        []string{"ptr", "i32", capMem.Name},
			ParamSlots:        3,
			ReturnType:        "i32",
			ReturnSlots:       1,
			ReturnRegionParam: regionNone,
		},
		"core.load_u8": {
			ParamTypes:        []string{"ptr", capMem.Name},
			ParamSlots:        2,
			ReturnType:        "u8",
			ReturnSlots:       1,
			ReturnRegionParam: regionNone,
		},
		"core.store_u8": {
			ParamTypes:        []string{"ptr", "u8", capMem.Name},
			ParamSlots:        3,
			ReturnType:        "u8",
			ReturnSlots:       1,
			ReturnRegionParam: regionNone,
		},
		"core.load_ptr": {
			ParamTypes:        []string{"ptr", capMem.Name},
			ParamSlots:        2,
			ReturnType:        "ptr",
			ReturnSlots:       ptrInfo.SlotCount,
			ReturnRegionParam: regionNone,
		},
		"core.store_ptr": {
			ParamTypes:        []string{"ptr", "ptr", capMem.Name},
			ParamSlots:        3,
			ReturnType:        "ptr",
			ReturnSlots:       ptrInfo.SlotCount,
			ReturnRegionParam: regionNone,
		},
		"core.store_arch_ptr": {
			ParamTypes:        []string{"ptr", "ptr", capMem.Name},
			ParamSlots:        3,
			ReturnType:        "ptr",
			ReturnSlots:       ptrInfo.SlotCount,
			ReturnRegionParam: regionNone,
		},
		"core.ptr_add": {
			ParamTypes:        []string{"ptr", "isize", capMem.Name},
			ParamSlots:        3,
			ReturnType:        "ptr",
			ReturnSlots:       ptrInfo.SlotCount,
			ReturnRegionParam: regionNone,
		},
		"core.mmio_read_i32": {
			ParamTypes:        []string{"ptr", capIO.Name},
			ParamSlots:        2,
			ReturnType:        "i32",
			ReturnSlots:       1,
			ReturnRegionParam: regionNone,
		},
		"core.mmio_write_i32": {
			ParamTypes:        []string{"ptr", "i32", capIO.Name},
			ParamSlots:        3,
			ReturnType:        "i32",
			ReturnSlots:       1,
			ReturnRegionParam: regionNone,
		},
		"core.fs_exists": {
			ParamTypes:        []string{"str", capIO.Name},
			ParamSlots:        3,
			ReturnType:        "bool",
			ReturnSlots:       1,
			ReturnRegionParam: regionNone,
		},
		"core.net_socket_tcp4": {
			ParamTypes:        []string{capIO.Name},
			ParamSlots:        1,
			ReturnType:        "i32",
			ReturnSlots:       1,
			ReturnRegionParam: regionNone,
		},
		"core.net_bind_tcp4_loopback": {
			ParamTypes:        []string{"i32", "i32", capIO.Name},
			ParamSlots:        3,
			ReturnType:        "i32",
			ReturnSlots:       1,
			ReturnRegionParam: regionNone,
		},
		"core.net_connect_tcp4_loopback": {
			ParamTypes:        []string{"i32", "i32", capIO.Name},
			ParamSlots:        3,
			ReturnType:        "i32",
			ReturnSlots:       1,
			ReturnRegionParam: regionNone,
		},
		"core.net_listen": {
			ParamTypes:        []string{"i32", "i32", capIO.Name},
			ParamSlots:        3,
			ReturnType:        "i32",
			ReturnSlots:       1,
			ReturnRegionParam: regionNone,
		},
		"core.net_accept4": {
			ParamTypes:        []string{"i32", "i32", capIO.Name},
			ParamSlots:        3,
			ReturnType:        "i32",
			ReturnSlots:       1,
			ReturnRegionParam: regionNone,
		},
		"core.net_read": {
			ParamTypes:        []string{"i32", sliceU8.Name, "i32", "i32", capIO.Name},
			ParamSlots:        6,
			ReturnType:        "i32",
			ReturnSlots:       1,
			ReturnRegionParam: regionNone,
		},
		"core.net_recv": {
			ParamTypes:        []string{"i32", sliceU8.Name, "i32", "i32", capIO.Name},
			ParamSlots:        6,
			ReturnType:        "i32",
			ReturnSlots:       1,
			ReturnRegionParam: regionNone,
		},
		"core.net_write": {
			ParamTypes:        []string{"i32", sliceU8.Name, "i32", "i32", capIO.Name},
			ParamSlots:        6,
			ReturnType:        "i32",
			ReturnSlots:       1,
			ReturnRegionParam: regionNone,
		},
		"core.net_send": {
			ParamTypes:        []string{"i32", sliceU8.Name, "i32", "i32", capIO.Name},
			ParamSlots:        6,
			ReturnType:        "i32",
			ReturnSlots:       1,
			ReturnRegionParam: regionNone,
		},
		"core.net_epoll_create": {
			ParamTypes:        []string{capIO.Name},
			ParamSlots:        1,
			ReturnType:        "i32",
			ReturnSlots:       1,
			ReturnRegionParam: regionNone,
		},
		"core.net_epoll_ctl_add_read": {
			ParamTypes:        []string{"i32", "i32", capIO.Name},
			ParamSlots:        3,
			ReturnType:        "i32",
			ReturnSlots:       1,
			ReturnRegionParam: regionNone,
		},
		"core.net_epoll_ctl_add_read_write": {
			ParamTypes:        []string{"i32", "i32", capIO.Name},
			ParamSlots:        3,
			ReturnType:        "i32",
			ReturnSlots:       1,
			ReturnRegionParam: regionNone,
		},
		"core.net_epoll_ctl_mod_read": {
			ParamTypes:        []string{"i32", "i32", capIO.Name},
			ParamSlots:        3,
			ReturnType:        "i32",
			ReturnSlots:       1,
			ReturnRegionParam: regionNone,
		},
		"core.net_epoll_ctl_mod_read_write": {
			ParamTypes:        []string{"i32", "i32", capIO.Name},
			ParamSlots:        3,
			ReturnType:        "i32",
			ReturnSlots:       1,
			ReturnRegionParam: regionNone,
		},
		"core.net_epoll_ctl_delete": {
			ParamTypes:        []string{"i32", "i32", capIO.Name},
			ParamSlots:        3,
			ReturnType:        "i32",
			ReturnSlots:       1,
			ReturnRegionParam: regionNone,
		},
		"core.net_epoll_wait_one": {
			ParamTypes:        []string{"i32", "i32", capIO.Name},
			ParamSlots:        3,
			ReturnType:        "i32",
			ReturnSlots:       1,
			ReturnRegionParam: regionNone,
		},
		"core.net_epoll_wait_one_into": {
			ParamTypes:        []string{"i32", sliceI32.Name, "i32", capIO.Name},
			ParamSlots:        5,
			ReturnType:        "i32",
			ReturnSlots:       1,
			ReturnRegionParam: regionNone,
		},
		"core.wait_fd": {
			ParamTypes:        []string{"i32", "i32", "i32", capIO.Name},
			ParamSlots:        4,
			ReturnType:        "i32",
			ReturnSlots:       1,
			ReturnRegionParam: regionNone,
		},
		"core.net_set_nonblocking": {
			ParamTypes:        []string{"i32", capIO.Name},
			ParamSlots:        2,
			ReturnType:        "i32",
			ReturnSlots:       1,
			ReturnRegionParam: regionNone,
		},
		"core.net_set_reuseport": {
			ParamTypes:        []string{"i32", capIO.Name},
			ParamSlots:        2,
			ReturnType:        "i32",
			ReturnSlots:       1,
			ReturnRegionParam: regionNone,
		},
		"core.net_set_tcp_nodelay": {
			ParamTypes:        []string{"i32", capIO.Name},
			ParamSlots:        2,
			ReturnType:        "i32",
			ReturnSlots:       1,
			ReturnRegionParam: regionNone,
		},
		"core.net_close": {
			ParamTypes:        []string{"i32", capIO.Name},
			ParamSlots:        2,
			ReturnType:        "i32",
			ReturnSlots:       1,
			ReturnRegionParam: regionNone,
		},
		"core.sym_addr": {
			ParamTypes:        []string{"str"},
			ParamSlots:        2,
			ReturnType:        "ptr",
			ReturnSlots:       ptrInfo.SlotCount,
			ReturnRegionParam: regionNone,
		},
		"core.ctx_switch": {
			ParamTypes:        []string{"ptr", "ptr", capMem.Name},
			ParamSlots:        3,
			ReturnType:        "i32",
			ReturnSlots:       1,
			ReturnRegionParam: regionNone,
		},
		"core.surface_open": {
			ParamTypes:        []string{"str", "i32", "i32"},
			ParamSlots:        4,
			ReturnType:        "i32",
			ReturnSlots:       1,
			ReturnRegionParam: regionNone,
		},
		"core.surface_close": {
			ParamTypes:        []string{"i32"},
			ParamSlots:        1,
			ReturnType:        "i32",
			ReturnSlots:       1,
			ReturnRegionParam: regionNone,
		},
		"core.surface_poll_event_kind": {
			ParamTypes:        []string{"i32"},
			ParamSlots:        1,
			ReturnType:        "i32",
			ReturnSlots:       1,
			ReturnRegionParam: regionNone,
		},
		"core.surface_poll_event_x": {
			ParamTypes:        []string{"i32"},
			ParamSlots:        1,
			ReturnType:        "i32",
			ReturnSlots:       1,
			ReturnRegionParam: regionNone,
		},
		"core.surface_poll_event_y": {
			ParamTypes:        []string{"i32"},
			ParamSlots:        1,
			ReturnType:        "i32",
			ReturnSlots:       1,
			ReturnRegionParam: regionNone,
		},
		"core.surface_poll_event_button": {
			ParamTypes:        []string{"i32"},
			ParamSlots:        1,
			ReturnType:        "i32",
			ReturnSlots:       1,
			ReturnRegionParam: regionNone,
		},
		"core.surface_poll_event_into": {
			ParamTypes:        []string{"i32", sliceI32.Name},
			ParamSlots:        1 + sliceI32.SlotCount,
			ReturnType:        "i32",
			ReturnSlots:       1,
			ReturnRegionParam: regionNone,
		},
		"core.surface_poll_event_text_len": {
			ParamTypes:        []string{"i32"},
			ParamSlots:        1,
			ReturnType:        "i32",
			ReturnSlots:       1,
			ReturnRegionParam: regionNone,
		},
		"core.surface_poll_event_text_into": {
			ParamTypes:        []string{"i32", sliceU8.Name},
			ParamSlots:        1 + sliceU8.SlotCount,
			ReturnType:        "i32",
			ReturnSlots:       1,
			ReturnRegionParam: regionNone,
		},
		"core.surface_clipboard_write_text": {
			ParamTypes:        []string{"i32", sliceU8.Name},
			ParamSlots:        1 + sliceU8.SlotCount,
			ReturnType:        "i32",
			ReturnSlots:       1,
			ReturnRegionParam: regionNone,
		},
		"core.surface_clipboard_read_text_into": {
			ParamTypes:        []string{"i32", sliceU8.Name},
			ParamSlots:        1 + sliceU8.SlotCount,
			ReturnType:        "i32",
			ReturnSlots:       1,
			ReturnRegionParam: regionNone,
		},
		"core.surface_poll_composition_into": {
			ParamTypes:        []string{"i32", sliceI32.Name},
			ParamSlots:        1 + sliceI32.SlotCount,
			ReturnType:        "i32",
			ReturnSlots:       1,
			ReturnRegionParam: regionNone,
		},
		"core.surface_begin_frame": {
			ParamTypes:        []string{"i32"},
			ParamSlots:        1,
			ReturnType:        "i32",
			ReturnSlots:       1,
			ReturnRegionParam: regionNone,
		},
		"core.surface_present_rgba": {
			ParamTypes:        []string{"i32", sliceU8.Name, "i32", "i32", "i32"},
			ParamSlots:        1 + sliceU8.SlotCount + 3,
			ReturnType:        "i32",
			ReturnSlots:       1,
			ReturnRegionParam: regionNone,
		},
		"core.surface_now_ms": {
			ParamTypes:        nil,
			ParamSlots:        0,
			ReturnType:        "i32",
			ReturnSlots:       1,
			ReturnRegionParam: regionNone,
		},
		"core.surface_request_redraw": {
			ParamTypes:        []string{"i32"},
			ParamSlots:        1,
			ReturnType:        "i32",
			ReturnSlots:       1,
			ReturnRegionParam: regionNone,
		},
		"core.surface_v2_abi_version": {
			ParamTypes:        nil,
			ParamSlots:        0,
			ReturnType:        "i32",
			ReturnSlots:       1,
			ReturnRegionParam: regionNone,
		},
		"core.surface_host_v2_abi_version": {
			ParamTypes: nil, ParamSlots: 0, ReturnType: "i32", ReturnSlots: 1, ReturnRegionParam: regionNone,
		},
		runtimeabi.SurfaceWaitBuiltin: {
			ParamTypes: []string{sliceI32.Name}, ParamOwnership: []string{"borrow"}, ParamSlots: 2,
			ReturnType: "i32", ReturnSlots: 1, ReturnRegionParam: regionNone,
		},
		runtimeabi.SurfaceExchangeBuiltin: {
			ParamTypes:     []string{sliceI32.Name, sliceU8.Name, sliceU8.Name},
			ParamOwnership: []string{"borrow", "borrow", "inout"}, ParamSlots: 6,
			ReturnType: "i32", ReturnSlots: 1, ReturnRegionParam: regionNone,
		},
		runtimeabi.SurfaceExchangeTextBuiltin: {
			ParamTypes:     []string{sliceI32.Name, strInfo.Name, sliceU8.Name},
			ParamOwnership: []string{"borrow", "borrow", "inout"}, ParamSlots: 6,
			ReturnType: "i32", ReturnSlots: 1, ReturnRegionParam: regionNone,
		},
		"core.surface_host_v2_window_create": {
			ParamTypes: []string{sliceI32.Name, sliceI32.Name}, ParamSlots: sliceI32.SlotCount * 2,
			ParamOwnership: []string{"borrow", "inout"}, ReturnType: "i32", ReturnSlots: 1, ReturnRegionParam: regionNone,
		},
		"core.surface_host_v2_window_destroy": {
			ParamTypes: []string{"i32"}, ParamSlots: 1, ReturnType: "i32", ReturnSlots: 1, ReturnRegionParam: regionNone,
		},
		"core.surface_host_v2_wait_events": {
			ParamTypes: []string{sliceI32.Name, sliceI32.Name, "i32"}, ParamSlots: sliceI32.SlotCount*2 + 1,
			ParamOwnership: []string{"inout", "inout", ""}, ReturnType: "i32", ReturnSlots: 1, ReturnRegionParam: regionNone,
		},
		"core.surface_host_v2_acquire_frame": {
			ParamTypes: []string{"i32", "i32", sliceI32.Name}, ParamSlots: 2 + sliceI32.SlotCount,
			ParamOwnership: []string{"", "", "inout"}, ReturnType: "i32", ReturnSlots: 1, ReturnRegionParam: regionNone,
		},
		"core.exec_v1_domain_open": {
			ParamTypes: []string{"i32", "ptr", "i32", "ptr"}, ParamSlots: 4,
			ReturnType: "i32", ReturnSlots: 1, ReturnRegionParam: regionNone,
		},
		"core.exec_v1_prepare_batch": {
			ParamTypes: []string{"ptr", "ptr", "i32", "ptr"}, ParamSlots: 4,
			ReturnType: "i32", ReturnSlots: 1, ReturnRegionParam: regionNone,
		},
		"core.exec_v1_submit": {
			ParamTypes: []string{"ptr"}, ParamSlots: 1,
			ReturnType: "i32", ReturnSlots: 1, ReturnRegionParam: regionNone,
		},
		"core.exec_v1_join": {
			ParamTypes: []string{"ptr", "ptr", "ptr"}, ParamSlots: 3,
			ReturnType: "i32", ReturnSlots: 1, ReturnRegionParam: regionNone,
		},
		"core.exec_v1_cancel": {
			ParamTypes: []string{"ptr", "i32"}, ParamSlots: 2,
			ReturnType: "i32", ReturnSlots: 1, ReturnRegionParam: regionNone,
		},
		"core.exec_v1_domain_close": {
			ParamTypes: []string{"ptr"}, ParamSlots: 1,
			ReturnType: "i32", ReturnSlots: 1, ReturnRegionParam: regionNone,
		},
		"core.surface_host_v2_frame_mapping": {
			ParamTypes: []string{"i32", "i32"}, ParamSlots: 2,
			ParamOwnership: []string{"", ""}, ReturnType: "ptr", ReturnSlots: ptrInfo.SlotCount, ReturnRegionParam: regionNone,
		},
		"core.surface_host_v2_cancel_frame": {
			ParamTypes: []string{"i32", "i32"}, ParamSlots: 2,
			ParamOwnership: []string{"", ""}, ReturnType: "i32", ReturnSlots: 1, ReturnRegionParam: regionNone,
		},
		"core.surface_host_v2_resource_upload": {
			ParamTypes: []string{"i32", sliceI32.Name, sliceU8.Name, sliceI32.Name}, ParamSlots: 1 + sliceI32.SlotCount + sliceU8.SlotCount + sliceI32.SlotCount,
			ParamOwnership: []string{"", "borrow", "borrow", "inout"}, ReturnType: "i32", ReturnSlots: 1, ReturnRegionParam: regionNone,
		},
		"core.surface_host_v2_resource_release": {
			ParamTypes: []string{"i32", "i32"}, ParamSlots: 2, ReturnType: "i32", ReturnSlots: 1, ReturnRegionParam: regionNone,
		},
		"core.surface_host_v2_present_damage": {
			ParamTypes: []string{"i32", sliceU8.Name}, ParamSlots: 1 + sliceU8.SlotCount,
			ParamOwnership: []string{"", "borrow"}, ReturnType: "i32", ReturnSlots: 1, ReturnRegionParam: regionNone,
		},
		"core.surface_host_v2_present_scene": {
			ParamTypes:     []string{"i32", sliceU8.Name, sliceI32.Name},
			ParamSlots:     1 + sliceU8.SlotCount + sliceI32.SlotCount,
			ParamOwnership: []string{"", "borrow", "borrow"}, ReturnType: "i32", ReturnSlots: 1,
			ReturnRegionParam: regionNone,
		},
		"core.surface_host_v2_release_swapchain": {
			ParamTypes: []string{"i32"}, ParamSlots: 1, ReturnType: "i32", ReturnSlots: 1,
			ReturnRegionParam: regionNone,
		},
		"core.surface_host_v2_set_cursor": {
			ParamTypes: []string{"i32", "i32"}, ParamSlots: 2, ReturnType: "i32", ReturnSlots: 1, ReturnRegionParam: regionNone,
		},
		"core.surface_host_v2_clipboard": {
			ParamTypes: []string{"i32", "i32", sliceU8.Name, sliceI32.Name}, ParamSlots: 2 + sliceU8.SlotCount + sliceI32.SlotCount,
			ParamOwnership: []string{"", "", "inout", "inout"}, ReturnType: "i32", ReturnSlots: 1, ReturnRegionParam: regionNone,
		},
		"core.surface_host_v2_settings": {
			ParamTypes: []string{"i32", "i32", sliceU8.Name, sliceU8.Name, sliceI32.Name}, ParamSlots: 2 + sliceU8.SlotCount*2 + sliceI32.SlotCount,
			ParamOwnership: []string{"", "", "borrow", "inout", "inout"}, ReturnType: "i32", ReturnSlots: 1, ReturnRegionParam: regionNone,
		},
		"core.surface_host_v2_ime": {
			ParamTypes: []string{"i32", "i32", sliceI32.Name, sliceU8.Name}, ParamSlots: 2 + sliceI32.SlotCount + sliceU8.SlotCount,
			ParamOwnership: []string{"", "", "borrow", "borrow"}, ReturnType: "i32", ReturnSlots: 1, ReturnRegionParam: regionNone,
		},
		"core.surface_host_v2_accessibility": {
			ParamTypes: []string{"i32", "i32", sliceU8.Name}, ParamSlots: 2 + sliceU8.SlotCount,
			ParamOwnership: []string{"", "", "borrow"}, ReturnType: "i32", ReturnSlots: 1, ReturnRegionParam: regionNone,
		},
		"core.surface_host_v2_metrics": {
			ParamTypes: []string{"i32", "i32", sliceI32.Name}, ParamSlots: 2 + sliceI32.SlotCount,
			ParamOwnership: []string{"", "", "inout"}, ReturnType: "i32", ReturnSlots: 1, ReturnRegionParam: regionNone,
		},
		"core.surface_v2_text_capabilities": {
			ParamTypes:        nil,
			ParamSlots:        0,
			ReturnType:        "i32",
			ReturnSlots:       1,
			ReturnRegionParam: regionNone,
		},
		"core.surface_v2_allocation_snapshot": {
			ParamTypes:        []string{sliceI32.Name},
			ParamSlots:        sliceI32.SlotCount,
			ParamOwnership:    []string{"inout"},
			ReturnType:        "i32",
			ReturnSlots:       1,
			ReturnRegionParam: regionNone,
		},
		"core.surface_v2_vulkan_abi_version": {
			ParamTypes: nil, ParamSlots: 0, ReturnType: "i32", ReturnSlots: 1, ReturnRegionParam: regionNone,
		},
		"core.surface_v2_vulkan_probe": {
			ParamTypes: []string{sliceI32.Name}, ParamSlots: sliceI32.SlotCount,
			ParamOwnership: []string{"inout"}, ReturnType: "i32", ReturnSlots: 1, ReturnRegionParam: regionNone,
		},
		"core.surface_v2_vulkan_device_create": {
			ParamTypes: []string{sliceI32.Name}, ParamSlots: sliceI32.SlotCount,
			ParamOwnership: []string{"inout"}, ReturnType: "i32", ReturnSlots: 1, ReturnRegionParam: regionNone,
		},
		"core.surface_v2_vulkan_device_destroy": {
			ParamTypes: []string{sliceI32.Name}, ParamSlots: sliceI32.SlotCount,
			ParamOwnership: []string{"inout"}, ReturnType: "i32", ReturnSlots: 1, ReturnRegionParam: regionNone,
		},
		"core.surface_v2_vulkan_submit_empty": {
			ParamTypes: []string{sliceI32.Name}, ParamSlots: sliceI32.SlotCount,
			ParamOwnership: []string{"inout"}, ReturnType: "i32", ReturnSlots: 1, ReturnRegionParam: regionNone,
		},
		"core.surface_v2_vulkan_shader_probe": {
			ParamTypes: []string{sliceI32.Name}, ParamSlots: sliceI32.SlotCount,
			ParamOwnership: []string{"inout"}, ReturnType: "i32", ReturnSlots: 1, ReturnRegionParam: regionNone,
		},
		"core.surface_v2_vulkan_compute_probe": {
			ParamTypes: []string{sliceI32.Name, sliceI32.Name}, ParamSlots: sliceI32.SlotCount * 2,
			ParamOwnership: []string{"inout", "inout"}, ReturnType: "i32", ReturnSlots: 1, ReturnRegionParam: regionNone,
		},
		"core.surface_v2_vulkan_fill_bgra": {
			ParamTypes: []string{sliceI32.Name, sliceI32.Name, sliceI32.Name}, ParamSlots: sliceI32.SlotCount * 3,
			ParamOwnership: []string{"inout", "borrow", "inout"}, ReturnType: "i32", ReturnSlots: 1, ReturnRegionParam: regionNone,
		},
		"core.surface_v2_vulkan_fill_bgra_batch": {
			ParamTypes: []string{sliceI32.Name, sliceI32.Name, sliceI32.Name}, ParamSlots: sliceI32.SlotCount * 3,
			ParamOwnership: []string{"inout", "borrow", "inout"}, ReturnType: "i32", ReturnSlots: 1, ReturnRegionParam: regionNone,
		},
		"core.surface_v2_vulkan_stats": {
			ParamTypes: []string{sliceI32.Name, sliceI32.Name}, ParamSlots: sliceI32.SlotCount * 2,
			ParamOwnership: []string{"inout", "inout"}, ReturnType: "i32", ReturnSlots: 1, ReturnRegionParam: regionNone,
		},
		"core.surface_v2_register_font": {
			ParamTypes:        []string{sliceU8.Name, "i32", "i32", sliceI32.Name},
			ParamSlots:        sliceU8.SlotCount + 2 + sliceI32.SlotCount,
			ParamOwnership:    []string{"borrow", "", "", "inout"},
			ReturnType:        "i32",
			ReturnSlots:       1,
			ReturnRegionParam: regionNone,
		},
		"core.surface_v2_register_font_pack": {
			ParamTypes:        []string{"i32", sliceI32.Name},
			ParamSlots:        1 + sliceI32.SlotCount,
			ParamOwnership:    []string{"", "inout"},
			ReturnType:        "i32",
			ReturnSlots:       1,
			ReturnRegionParam: regionNone,
		},
		"core.surface_v2_release_font": {
			ParamTypes:        []string{"i32"},
			ParamSlots:        1,
			ReturnType:        "i32",
			ReturnSlots:       1,
			ReturnRegionParam: regionNone,
		},
		"core.surface_v2_shape_utf8": {
			ParamTypes:        []string{"i32", sliceU8.Name, "i32", sliceI32.Name, sliceI32.Name, "i32"},
			ParamSlots:        1 + sliceU8.SlotCount + 1 + sliceI32.SlotCount + sliceI32.SlotCount + 1,
			ParamOwnership:    []string{"", "borrow", "", "inout", "inout", ""},
			ReturnType:        "i32",
			ReturnSlots:       1,
			ReturnRegionParam: regionNone,
		},
		"core.surface_v2_raster_glyph": {
			ParamTypes:        []string{"i32", "i32", "i32", sliceU8.Name, sliceI32.Name, sliceI32.Name},
			ParamSlots:        3 + sliceU8.SlotCount + sliceI32.SlotCount + sliceI32.SlotCount,
			ParamOwnership:    []string{"", "", "", "inout", "inout", "inout"},
			ReturnType:        "i32",
			ReturnSlots:       1,
			ReturnRegionParam: regionNone,
		},
		"core.surface_v2_asset_capabilities": {
			ParamTypes: nil, ParamSlots: 0, ReturnType: "i32", ReturnSlots: 1, ReturnRegionParam: regionNone,
		},
		"core.surface_v2_asset_sha256": {
			ParamTypes: []string{sliceU8.Name, sliceI32.Name}, ParamSlots: sliceU8.SlotCount + sliceI32.SlotCount,
			ParamOwnership: []string{"borrow", "inout"}, ReturnType: "i32", ReturnSlots: 1, ReturnRegionParam: regionNone,
		},
		"core.surface_v2_asset_probe": {
			ParamTypes:     []string{sliceU8.Name, "i32", "i32", "i32", "i32", "i32", "i32", sliceI32.Name},
			ParamSlots:     sliceU8.SlotCount + 6 + sliceI32.SlotCount,
			ParamOwnership: []string{"borrow", "", "", "", "", "", "", "inout"},
			ReturnType:     "i32", ReturnSlots: 1, ReturnRegionParam: regionNone,
		},
		"core.surface_v2_asset_decode": {
			ParamTypes:     []string{sliceU8.Name, "i32", "i32", "i32", "i32", "i32", "i32", sliceU8.Name, sliceI32.Name, sliceI32.Name},
			ParamSlots:     sliceU8.SlotCount + 6 + sliceU8.SlotCount + sliceI32.SlotCount + sliceI32.SlotCount,
			ParamOwnership: []string{"borrow", "", "", "", "", "", "", "inout", "inout", "inout"},
			ReturnType:     "i32", ReturnSlots: 1, ReturnRegionParam: regionNone,
		},
		"core.wasi_preview1": {
			ParamTypes: []string{"u32", "u32", "u32", "str"}, ParamSlots: 5,
			ParamOwnership: []string{"", "", "", "borrow"},
			ReturnType:     "i32", ReturnSlots: 1, ReturnRegionParam: regionNone,
		},
		"core.time_now_ms": {
			ParamTypes:        nil,
			ParamSlots:        0,
			ReturnType:        "i32",
			ReturnSlots:       1,
			ReturnRegionParam: regionNone,
		},
		"core.panic": {
			ParamTypes:        []string{"str"},
			ParamSlots:        2,
			ParamOwnership:    []string{"borrow"},
			ReturnType:        "void",
			ReturnRegionParam: regionNone,
		},
		"core.sleep_ms": {
			ParamTypes:        []string{"i32"},
			ParamSlots:        1,
			ReturnType:        "i32",
			ReturnSlots:       1,
			ReturnRegionParam: regionNone,
		},
		"core.sleep_until": {
			ParamTypes:        []string{"i32"},
			ParamSlots:        1,
			ReturnType:        "i32",
			ReturnSlots:       1,
			ReturnRegionParam: regionNone,
		},
		"core.deadline_ms": {
			ParamTypes:        []string{"i32"},
			ParamSlots:        1,
			ReturnType:        "i32",
			ReturnSlots:       1,
			ReturnRegionParam: regionNone,
		},
		"core.timer_ready": {
			ParamTypes:        []string{"i32"},
			ParamSlots:        1,
			ReturnType:        "bool",
			ReturnSlots:       1,
			ReturnRegionParam: regionNone,
		},
		"core.yield": {
			ParamTypes:        nil,
			ParamSlots:        0,
			ReturnType:        "i32",
			ReturnSlots:       1,
			ReturnRegionParam: regionNone,
		},
		"core.task_group_open": {
			ParamTypes:        nil,
			ParamSlots:        0,
			ReturnType:        taskGroupInfo.Name,
			ReturnSlots:       taskGroupInfo.SlotCount,
			ReturnRegionParam: regionNone,
		},
		"core.task_scope_open": {
			ParamTypes:        []string{"i32"},
			ParamSlots:        1,
			ReturnType:        "TaskScope",
			ReturnSlots:       2,
			ReturnRegionParam: regionNone,
		},
		"core.task_scope_cancel": {
			ParamTypes:        []string{"TaskScope"},
			ParamSlots:        2,
			ReturnType:        "i32",
			ReturnSlots:       1,
			ReturnRegionParam: regionNone,
		},
		"core.task_scope_close": {
			ParamTypes:        []string{"TaskScope"},
			ParamSlots:        2,
			ReturnType:        "i32",
			ReturnSlots:       1,
			ReturnRegionParam: regionNone,
		},
		// This signature identifies the intrinsic in dependency summaries.
		// The operand's checked async call determines its argument and result layout.
		"core.start_async": {
			ReturnType:        "void",
			ReturnRegionParam: regionNone,
		},
		ScopedThreadStart: {
			ReturnType:        ScopedThreadType,
			ReturnSlots:       1,
			ReturnRegionParam: regionNone,
		},
		ScopedThreadJoin: {
			ParamTypes:        []string{"TaskScope", ScopedThreadType},
			ParamSlots:        3,
			ReturnType:        "task.result_i32",
			ReturnSlots:       2,
			ReturnRegionParam: regionNone,
		},
		ScopedChannelOpen: {
			ReturnType:        "u64",
			ReturnSlots:       1,
			ReturnRegionParam: regionNone,
		},
		ScopedChannelControl: {
			ReturnType:        "[]i32",
			ReturnSlots:       2,
			ReturnOwnership:   "borrow",
			ReturnRegionParam: regionNone,
		},
		ScopedChannelSend: {
			ReturnType:        "bool",
			ReturnSlots:       1,
			ReturnRegionParam: regionNone,
		},
		ScopedChannelReceive: {
			ReturnType:        "bool",
			ReturnSlots:       1,
			ReturnRegionParam: regionNone,
		},
		"core.select": {
			ReturnType:        "i32",
			ReturnSlots:       1,
			ReturnRegionParam: regionNone,
		},
		"core.join_all": {
			ReturnType:        "void",
			ReturnRegionParam: regionNone,
		},
		"core.task_group_close": {
			ParamTypes:        []string{"task.group"},
			ParamSlots:        taskGroupInfo.SlotCount,
			ReturnType:        "i32",
			ReturnSlots:       1,
			ReturnRegionParam: regionNone,
		},
		"core.task_group_cancel": {
			ParamTypes:        []string{"task.group"},
			ParamSlots:        taskGroupInfo.SlotCount,
			ReturnType:        "task.group",
			ReturnSlots:       taskGroupInfo.SlotCount,
			ReturnRegionParam: regionNone,
		},
		"core.task_group_current": {
			ParamTypes:        nil,
			ParamSlots:        0,
			ReturnType:        taskGroupInfo.Name,
			ReturnSlots:       taskGroupInfo.SlotCount,
			ReturnRegionParam: regionNone,
		},
		"core.task_group_status": {
			ParamTypes:        []string{"task.group"},
			ParamSlots:        taskGroupInfo.SlotCount,
			ReturnType:        "i32",
			ReturnSlots:       1,
			ReturnRegionParam: regionNone,
		},
		"core.task_is_canceled": {
			ParamTypes:        nil,
			ParamSlots:        0,
			ReturnType:        "i32",
			ReturnSlots:       1,
			ReturnRegionParam: regionNone,
		},
		"core.task_checkpoint": {
			ParamTypes:        nil,
			ParamSlots:        0,
			ReturnType:        taskErrorInfo.Name,
			ReturnSlots:       taskErrorInfo.SlotCount,
			ReturnRegionParam: regionNone,
		},
		"core.task_spawn_i32": {
			ParamTypes:        []string{"str"},
			ParamSlots:        2,
			ReturnType:        taskHandleI32.Name,
			ReturnSlots:       taskHandleI32.SlotCount,
			ReturnRegionParam: regionNone,
		},
		"core.task_spawn_i32_typed": {
			ParamTypes:        []string{"str"},
			ParamSlots:        2,
			ReturnType:        taskHandleI32.Name,
			ReturnSlots:       taskHandleI32.SlotCount,
			ReturnRegionParam: regionNone,
		},
		"core.task_spawn_group_i32": {
			ParamTypes:        []string{"task.group", "str"},
			ParamSlots:        taskGroupInfo.SlotCount + 2,
			ReturnType:        taskHandleI32.Name,
			ReturnSlots:       taskHandleI32.SlotCount,
			ReturnRegionParam: regionNone,
		},
		"core.task_spawn_group_i32_typed": {
			ParamTypes:        []string{"task.group", "str"},
			ParamSlots:        taskGroupInfo.SlotCount + 2,
			ReturnType:        taskHandleI32.Name,
			ReturnSlots:       taskHandleI32.SlotCount,
			ReturnRegionParam: regionNone,
		},
		"core.task_join_i32": {
			ParamTypes:        []string{"task.i32"},
			ParamSlots:        taskHandleI32.SlotCount,
			ReturnType:        "i32",
			ReturnSlots:       1,
			ReturnRegionParam: regionNone,
		},
		"core.task_join_i32_typed": {
			ParamTypes:        []string{"task.i32"},
			ParamSlots:        taskHandleI32.SlotCount,
			ReturnType:        "i32",
			ThrowsType:        "enum",
			ReturnSlots:       1,
			ReturnRegionParam: regionNone,
		},
		"core.task_join_group_i32_typed": {
			ParamTypes:        []string{"task.i32"},
			ParamSlots:        taskHandleI32.SlotCount,
			ReturnType:        "i32",
			ThrowsType:        "enum",
			ReturnSlots:       1,
			ReturnRegionParam: regionNone,
		},
		"core.task_join_result_i32": {
			ParamTypes:        []string{"task.i32"},
			ParamSlots:        taskHandleI32.SlotCount,
			ReturnType:        taskResultI32.Name,
			ReturnSlots:       taskResultI32.SlotCount,
			ReturnRegionParam: regionNone,
		},
		"core.task_join_until_i32": {
			ParamTypes:        []string{"task.i32", "i32"},
			ParamSlots:        taskHandleI32.SlotCount + 1,
			ReturnType:        taskResultI32.Name,
			ReturnSlots:       taskResultI32.SlotCount,
			ReturnRegionParam: regionNone,
		},
		"core.task_poll_i32": {
			ParamTypes:        []string{"task.i32"},
			ParamSlots:        taskHandleI32.SlotCount,
			ReturnType:        taskResultI32.Name,
			ReturnSlots:       taskResultI32.SlotCount,
			ReturnRegionParam: regionNone,
		},
		"core.select2_i32": {
			ParamTypes:        []string{"task.i32", "i32"},
			ParamSlots:        taskHandleI32.SlotCount + 1,
			ReturnType:        taskResultI32.Name,
			ReturnSlots:       taskResultI32.SlotCount,
			ReturnRegionParam: regionNone,
		},
		"core.actor_dispatch": {
			ParamTypes:        []string{"i32"},
			ParamSlots:        1,
			ReturnType:        "i32",
			ReturnSlots:       1,
			ReturnRegionParam: regionNone,
		},
		"core.actor_main_entry_id": {
			ParamTypes:        nil,
			ParamSlots:        0,
			ReturnType:        "i32",
			ReturnSlots:       1,
			ReturnRegionParam: regionNone,
		},
		"core.actor_node_connect": {
			ParamTypes:        []string{"i32", "i32"},
			ParamSlots:        2,
			ReturnType:        "i32",
			ReturnSlots:       1,
			ReturnRegionParam: regionNone,
		},
		"core.actor_export": {
			ParamTypes:        []string{"str"},
			ParamSlots:        strInfo.SlotCount,
			ReturnType:        "i32",
			ReturnSlots:       1,
			ReturnRegionParam: regionNone,
		},
		"core.actor_node_status": {
			ParamTypes:        []string{"i32"},
			ParamSlots:        1,
			ReturnType:        "i32",
			ReturnSlots:       1,
			ReturnRegionParam: regionNone,
		},
		"core.actor_ref_local": {
			ParamTypes:        []string{"i32", "i32"},
			ParamSlots:        2,
			ReturnType:        actorInfo.Name,
			ReturnSlots:       actorInfo.SlotCount,
			ReturnRegionParam: regionNone,
		},
		"core.actor_ref_slot": {
			ParamTypes:        []string{"actor"},
			ParamSlots:        actorInfo.SlotCount,
			ReturnType:        "i32",
			ReturnSlots:       1,
			ReturnRegionParam: regionNone,
		},
		"core.spawn": {
			ParamTypes:        []string{"str"},
			ParamSlots:        2,
			ReturnType:        actorInfo.Name,
			ReturnSlots:       actorInfo.SlotCount,
			ReturnRegionParam: regionNone,
		},
		"core.spawn_remote": {
			ParamTypes:        []string{"i32", "str"},
			ParamSlots:        3,
			ReturnType:        actorInfo.Name,
			ReturnSlots:       actorInfo.SlotCount,
			ReturnRegionParam: regionNone,
		},
		"core.send": {
			ParamTypes:        []string{"actor", "i32"},
			ParamSlots:        actorInfo.SlotCount + 1,
			ReturnType:        "i32",
			ReturnSlots:       1,
			ReturnRegionParam: regionNone,
		},
		"core.send_msg": {
			ParamTypes:        []string{"actor", "i32", "i32"},
			ParamSlots:        actorInfo.SlotCount + 2,
			ReturnType:        "i32",
			ReturnSlots:       1,
			ReturnRegionParam: regionNone,
		},
		"core.send_typed": {
			ParamTypes:        []string{"actor", "enum"},
			ParamSlots:        actorInfo.SlotCount + 1,
			ReturnType:        "i32",
			ReturnSlots:       1,
			ReturnRegionParam: regionNone,
		},
		"core.recv": {
			ParamTypes:        nil,
			ParamSlots:        0,
			ReturnType:        "i32",
			ReturnSlots:       1,
			ReturnRegionParam: regionNone,
		},
		"core.recv_msg": {
			ParamTypes:        nil,
			ParamSlots:        0,
			ReturnType:        actorMsgInfo.Name,
			ReturnSlots:       actorMsgInfo.SlotCount,
			ReturnRegionParam: regionNone,
		},
		"core.recv_poll": {
			ParamTypes:        nil,
			ParamSlots:        0,
			ReturnType:        actorRecvResultI32.Name,
			ReturnSlots:       actorRecvResultI32.SlotCount,
			ReturnRegionParam: regionNone,
		},
		"core.recv_until": {
			ParamTypes:        []string{"i32"},
			ParamSlots:        1,
			ReturnType:        actorRecvResultI32.Name,
			ReturnSlots:       actorRecvResultI32.SlotCount,
			ReturnRegionParam: regionNone,
		},
		"core.recv_msg_until": {
			ParamTypes:        []string{"i32"},
			ParamSlots:        1,
			ReturnType:        actorRecvMsgResult.Name,
			ReturnSlots:       actorRecvMsgResult.SlotCount,
			ReturnRegionParam: regionNone,
		},
		"core.recv_typed": {
			ParamTypes:        nil,
			ParamSlots:        0,
			ReturnType:        "enum",
			ReturnSlots:       1,
			ReturnRegionParam: regionNone,
		},
		"core.self": {
			ParamTypes:        nil,
			ParamSlots:        0,
			ReturnType:        actorInfo.Name,
			ReturnSlots:       actorInfo.SlotCount,
			ReturnRegionParam: regionNone,
		},
		"core.sender": {
			ParamTypes:        nil,
			ParamSlots:        0,
			ReturnType:        actorInfo.Name,
			ReturnSlots:       actorInfo.SlotCount,
			ReturnRegionParam: regionNone,
		},
		"core.actor_status": {
			ParamTypes:        []string{"actor"},
			ParamSlots:        actorInfo.SlotCount,
			ReturnType:        actorStatusInfo.Name,
			ReturnSlots:       actorStatusInfo.SlotCount,
			ReturnRegionParam: regionNone,
		},
		"core.actor_status_raw": {
			ParamTypes:        []string{"actor"},
			ParamSlots:        actorInfo.SlotCount,
			ReturnType:        actorStatusRawInfo.Name,
			ReturnSlots:       actorStatusRawInfo.SlotCount,
			ReturnRegionParam: regionNone,
		},
		"core.actor_wait": {
			ParamTypes:        []string{"actor"},
			ParamSlots:        actorInfo.SlotCount,
			ReturnType:        actorWaitResultInfo.Name,
			ReturnSlots:       actorWaitResultInfo.SlotCount,
			ReturnRegionParam: regionNone,
		},
		"core.actor_wait_until": {
			ParamTypes:        []string{"actor", "i32"},
			ParamSlots:        actorInfo.SlotCount + 1,
			ReturnType:        actorWaitResultInfo.Name,
			ReturnSlots:       actorWaitResultInfo.SlotCount,
			ReturnRegionParam: regionNone,
		},
		"core.actor_stop": {
			ParamTypes:        []string{"actor", actorExitReasonInfo.Name},
			ParamSlots:        actorInfo.SlotCount + actorExitReasonInfo.SlotCount,
			ReturnType:        "i32",
			ReturnSlots:       1,
			ReturnRegionParam: regionNone,
		},
		"core.actor_reap": {
			ParamTypes:        []string{"actor"},
			ParamSlots:        actorInfo.SlotCount,
			ReturnType:        "i32",
			ReturnSlots:       1,
			ReturnRegionParam: regionNone,
		},
		"core.actor_supervisor_child": {
			ParamTypes:        []string{"i32"},
			ParamSlots:        1,
			ReturnType:        "actor",
			ReturnSlots:       actorInfo.SlotCount,
			ReturnRegionParam: regionNone,
		},
		"core.actor_supervisor_set": {
			ParamTypes:        []string{"i32", "actor"},
			ParamSlots:        1 + actorInfo.SlotCount,
			ReturnType:        "i32",
			ReturnSlots:       1,
			ReturnRegionParam: regionNone,
		},
		"core.actor_exit_reason": {
			ParamTypes:        []string{"actor"},
			ParamSlots:        actorInfo.SlotCount,
			ReturnType:        actorExitReasonInfo.Name,
			ReturnSlots:       actorExitReasonInfo.SlotCount,
			ReturnRegionParam: regionNone,
		},
		"core.actor_link": {
			ParamTypes:        []string{"actor"},
			ParamSlots:        actorInfo.SlotCount,
			ReturnType:        "i32",
			ReturnSlots:       1,
			ReturnRegionParam: regionNone,
		},
		"core.actor_unlink": {
			ParamTypes:        []string{"actor"},
			ParamSlots:        actorInfo.SlotCount,
			ReturnType:        "i32",
			ReturnSlots:       1,
			ReturnRegionParam: regionNone,
		},
		"core.actor_monitor": {
			ParamTypes:        []string{"actor"},
			ParamSlots:        actorInfo.SlotCount,
			ReturnType:        actorMonitorInfo.Name,
			ReturnSlots:       actorMonitorInfo.SlotCount,
			ReturnRegionParam: regionNone,
		},
		"core.actor_demonitor": {
			ParamTypes:        []string{actorMonitorInfo.Name},
			ParamOwnership:    []string{"consume"},
			ParamSlots:        actorMonitorInfo.SlotCount,
			ReturnType:        "i32",
			ReturnSlots:       1,
			ReturnRegionParam: regionNone,
		},
		"core.actor_set_trap_exit": {
			ParamTypes:        []string{"i32"},
			ParamSlots:        1,
			ReturnType:        "i32",
			ReturnSlots:       1,
			ReturnRegionParam: regionNone,
		},
		"core.actor_recv_system": {
			ParamTypes:        nil,
			ParamSlots:        0,
			ReturnType:        actorSystemRecvRawInfo.Name,
			ReturnSlots:       actorSystemRecvRawInfo.SlotCount,
			ReturnRegionParam: regionNone,
		},
		"core.actor_recv_system_poll": {
			ParamTypes:        nil,
			ParamSlots:        0,
			ReturnType:        actorSystemRecvRawInfo.Name,
			ReturnSlots:       actorSystemRecvRawInfo.SlotCount,
			ReturnRegionParam: regionNone,
		},
		"core.actor_recv_system_until": {
			ParamTypes:        []string{"i32"},
			ParamSlots:        1,
			ReturnType:        actorSystemRecvRawInfo.Name,
			ReturnSlots:       actorSystemRecvRawInfo.SlotCount,
			ReturnRegionParam: regionNone,
		},
		"core.consent_token": {
			ParamTypes:        nil,
			ParamSlots:        0,
			ReturnType:        consentToken.Name,
			ReturnSlots:       consentToken.SlotCount,
			ReturnRegionParam: regionNone,
		},
		"core.secret_seal_i32": {
			ParamTypes:        []string{"i32", consentToken.Name},
			ParamSlots:        1 + consentToken.SlotCount,
			ReturnType:        secretI32.Name,
			ReturnSlots:       secretI32.SlotCount,
			ReturnRegionParam: regionNone,
		},
		"core.secret_unseal_i32": {
			ParamTypes:        []string{secretI32.Name, consentToken.Name},
			ParamSlots:        secretI32.SlotCount + consentToken.SlotCount,
			ReturnType:        "i32",
			ReturnSlots:       1,
			ReturnRegionParam: regionNone,
		},
	}
	addAtomicBuiltinSpecs(specs, capMem.Name)
	sigs := make(map[string]FuncSig, len(specs))
	for name, spec := range specs {
		// Builtin specs default to zero, so clear that default before restoring
		// the two exact parameter-derived resource results.
		spec.ReturnResourceParam = regionNone
		if name == "core.task_group_cancel" || name == "core.borrow_raw" {
			spec.ReturnResourceParam = 0
		}
		spec.Effects = builtinEffects(name)
		sig, err := buildBuiltinFuncSig(name, spec, types)
		if err != nil {
			return nil, err
		}
		sigs[name] = sig
	}
	return sigs, nil
}
