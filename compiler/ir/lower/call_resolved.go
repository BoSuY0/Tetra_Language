package lower

import (
	"fmt"
	"strings"
	frontend "tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/allocplan"
	"tetra_language/compiler/ir/callabi"
	ir "tetra_language/compiler/ir/model"
	"tetra_language/compiler/ir/plir"
	"tetra_language/compiler/runtime/runtimeabi"
)

func (l *lowerer) lowerResolvedCall(
	e *frontend.CallExpr,
	sourceCall *frontend.CallExpr,
) (int, error) {
	total := 0
	callSig, hasCallSig := l.funcs[e.Name]
	surfaceTextCertificate := callSig.SurfaceTextIntrinsicV1
	if surfaceTextCertificate != nil {
		if e.Name != surfaceTextCertificate.Function {
			return 0, fmt.Errorf(
				"%s: Surface Text certificate names %q for call %q",
				frontend.FormatPos(e.At),
				surfaceTextCertificate.Function,
				e.Name,
			)
		}
		if l.target != runtimeabi.SurfaceTextSourceTargetV1 || !l.explicitMemoryRuntimeV2 {
			return 0, fmt.Errorf(
				"%s: Surface Text v1 requires linux-x64 with explicit Memory Runtime v2",
				frontend.FormatPos(e.At),
			)
		}
		if err := runtimeabi.ValidateSurfaceTextIntrinsicCertificateV1(
			*surfaceTextCertificate,
		); err != nil {
			return 0, fmt.Errorf("%s: %w", frontend.FormatPos(e.At), err)
		}
	}
	var physicalCallABI *linuxX64OwnerTokenLoweringABI
	if hasCallSig && surfaceTextCertificate == nil {
		var err error
		physicalCallABI, err = deriveProgramCallABI(
			e.Name,
			callSig,
			l.types,
			l.releaseDescriptors,
			l.target,
			l.physicalOwnerTokenEnabled,
			l.funcs,
		)
		if err != nil {
			return 0, err
		}
	}
	guardedTransport, guardedConsume, err := l.guardedConsumedCallTransportV2(
		e, callSig, physicalCallABI,
	)
	if err != nil {
		return 0, err
	}
	// copy_into consumes the views directly in an inline loop. There is no
	// physical call to rearrange. Branching and staged arguments still spill.
	inlineCopy := copyIntoBuiltin(e.Name)
	needsBinding := physicalCallABI != nil && (physicalCallABI.contract.RequiresMemDomain ||
		physicalCallABI.contract.RequiresPrivacyContext)
	spillArguments := false
	for _, arg := range e.Args {
		if expressionMayBranch(arg) || l.isStagedConsumeArgTemporaryV2(arg) {
			spillArguments = true
			break
		}
	}
	// For a direct, token-free call with plain inputs, the hidden pair
	// can go straight below the arguments. Never spill an entire record
	// just to put these two words in front of it.
	plainCall := needsBinding && !guardedConsume && plainMemoryCall(e, physicalCallABI)
	direct := plainCall && !spillArguments && l.directMemoryArguments(e)
	if direct {
		if err := l.emitMemoryCallABIV3Binding(e, physicalCallABI); err != nil {
			return 0, err
		}
	} else if needsBinding && (!inlineCopy || guardedConsume) {
		spillArguments = true
	}
	type spilledArgument struct {
		base  int
		slots int
	}
	var spilled []spilledArgument
	if spillArguments {
		spilled = make([]spilledArgument, 0, len(e.Args))
	}
	for i, arg := range e.Args {
		if err := l.stageConsumeArgTemporaryV2(arg); err != nil {
			return 0, err
		}
		argInstrStart := len(l.instrs)
		var slots int
		var err error
		if hasCallSig && i < len(callSig.ParamTypes) {
			if err := l.rejectLocalStagedOwnedEnumPayloadValue(
				arg,
				callSig.ParamTypes[i],
				arg.Pos(),
			); err !=
				nil {
				return 0, err
			}
		}
		if hasCallSig && i < len(callSig.ParamFunctionTypes) &&
			callSig.ParamFunctionTypes[i] {
			slots, err = l.lowerFunctionTypedArgument(arg)
		} else if hasCallSig && i < len(callSig.ParamTypes) {
			slots, err = l.lowerExprAs(arg, callSig.ParamTypes[i])
		} else {
			slots, err = l.lowerExpr(arg)
		}
		if err != nil {
			return 0, err
		}
		if guardedConsume && i == guardedTransport.ParamIndex {
			guardedTransport.SourceLoadIndex = argInstrStart
			if slots != guardedTransport.RootSlots ||
				len(l.instrs) != argInstrStart+slots {
				return 0, canonicalReleaseUnsupported(e.Name,
					"guarded consume source loads changed")
			}
			for slot := 0; slot < slots; slot++ {
				instr := l.instrs[argInstrStart+slot]
				if instr.Kind != ir.IRLoadLocal ||
					instr.Local != guardedTransport.SourceRootLocal+slot {
					return 0, canonicalReleaseUnsupported(e.Name,
						"guarded consume source is not one physical root")
				}
			}
		}
		if spillArguments && slots > 0 {
			base := l.allocScratchSlots(slots)
			for slot := slots - 1; slot >= 0; slot-- {
				l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: base + slot, Pos: arg.Pos()})
			}
			spilled = append(spilled, spilledArgument{base: base, slots: slots})
		}
		total += slots
	}
	// A staged plain call reloads its arguments once, after the hidden
	// pair. Intrinsics still expect the source arguments on the stack.
	if spillArguments && !plainCall {
		for _, arg := range spilled {
			for slot := 0; slot < arg.slots; slot++ {
				l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: arg.base + slot, Pos: e.At})
			}
		}
	}
	if hasCallSig {
		l.invalidateWhileRangeProofsForInoutArgs(e.Args, callSig.ParamOwnership)
	}
	if inlineCopy {
		return l.lowerCopyIntoBuiltinFromStack(e.Name, total, e.At)
	}
	switch e.Name {
	case "core.collection_new":
		if total != 1 {
			return 0, fmt.Errorf(
				"%s: collection_new expects one length argument",
				frontend.FormatPos(e.At),
			)
		}
		collectionType := e.ResolvedType
		if collectionType == "" && len(e.TypeArgs) == 1 {
			collectionType = "[]" + e.TypeArgs[0].Name
		}
		layout, ok := collectionOwnedLayoutV1(collectionType, l.types)
		if !ok {
			layout, ok = collectionWideScalarLayoutV12(collectionType, l.types)
		}
		if !ok {
			return 0, lowerUnsupportedError(
				e.At,
				"collection_new result type '%s' has no owned element layout",
				collectionType,
			)
		}
		instr, err := l.canonicalAllocationBirthInstr(
			ir.IRCollectionMakeV1,
			l.allocationNameForAnyBuiltinCall(e.Name, e.At),
			e.At,
		)
		if err != nil {
			return 0, err
		}
		annotateCollectionMakeLayoutV4(&instr, layout)
		if instr.HasOwnerToken {
			l.callResultOwnerTokens[sourceCall] = instr.OwnerTokenLocal
			l.callResultOwnerTokens[e] = instr.OwnerTokenLocal
		}
		l.emit(instr)
		return 2, nil
	case "core.memrt_allocator":
		if total != 1 {
			return 0, fmt.Errorf(
				"%s: memrt_allocator expects 1 argument",
				frontend.FormatPos(e.At),
			)
		}
		if l.memoryDomainLocal < 0 || l.allocatorAuthorityLocal < 0 {
			return 0, fmt.Errorf(
				("%s: memrt_allocator requires an authenticated linux-x64 " +
					"Memory CallABI v3 binding"),
				frontend.FormatPos(e.At),
			)
		}
		if l.canonicalRelease == nil {
			return 0, fmt.Errorf(
				"%s: memrt_allocator requires canonical release lowering",
				frontend.FormatPos(e.At),
			)
		}
		consumeRef, produceRef, _, hasProduceToken, err :=
			l.canonicalRelease.takeCallPlans(e.At)
		if err != nil {
			return 0, err
		}
		binding, _, bindingOK := l.canonicalRelease.bindingForRef(produceRef)
		if consumeRef.PlanID != "" || produceRef.PlanID == "" ||
			hasProduceToken || !bindingOK ||
			binding.storage != canonicalReleaseStorageRawAllocator {
			return 0, canonicalReleaseUnsupported(
				l.canonicalRelease.name,
				"raw allocator intrinsic plan",
			)
		}
		// cap.mem is a source authorization operand, not a provider argument.
		// The dedicated instruction copies the exact hidden binding and carries
		// the authenticated runtime-owned produce plan without a sidecar token.
		l.emit(ir.IRInstr{
			Kind:                    ir.IRMemoryRawAllocatorV1,
			RequiresMemDomain:       true,
			MemoryDomainLocal:       l.memoryDomainLocal,
			AllocatorAuthorityLocal: l.allocatorAuthorityLocal,
			ReleaseProducePlan:      produceRef,
			RequirementUses:         ir.IRRequirementUsesMemoryV1,
			Pos:                     e.At,
		})
		return 2, nil
	case "core.borrow_raw":
		if total != 5 {
			return 0, fmt.Errorf(
				"%s: borrow_raw expects one five-qword raw.Allocation",
				frontend.FormatPos(e.At),
			)
		}
		// Snapshot the exact opaque allocation base and usable-byte bound into
		// compiler-owned locals. Later raw accesses must cite this exact
		// producer; they never reinterpret the legacy page-header allocator.
		boundsBase := l.allocScratchSlots(2)
		binding := memoryRawBorrowBindingV1{
			BaseLocal:   boundsBase,
			UsableLocal: boundsBase + 1,
		}
		l.emit(ir.IRInstr{
			Kind:                 ir.IRMemoryRawBorrowV1,
			MemoryRawBaseLocal:   binding.BaseLocal,
			MemoryRawUsableLocal: binding.UsableLocal,
			HasMemoryRawBounds:   true,
			RequirementUses:      ir.IRRequirementUsesMemoryV1,
			Pos:                  e.At,
		})
		l.callResultMemoryRawBorrows[sourceCall] = binding
		l.callResultMemoryRawBorrows[e] = binding
		return 1, nil
	case "core.allocate_raw":
		if total != 5 {
			return 0, fmt.Errorf(
				"%s: allocate_raw expects layout, allocator, and capability in five qwords",
				frontend.FormatPos(e.At),
			)
		}
		if l.canonicalRelease == nil {
			return 0, fmt.Errorf(
				"%s: allocate_raw requires canonical release lowering",
				frontend.FormatPos(e.At),
			)
		}
		consumeRef, produceRef, _, hasProduceToken, err :=
			l.canonicalRelease.takeCallPlans(e.At)
		if err != nil {
			return 0, err
		}
		binding, _, bindingOK := l.canonicalRelease.bindingForRef(produceRef)
		if consumeRef.PlanID != "" || produceRef.PlanID == "" ||
			hasProduceToken || !bindingOK ||
			binding.storage != canonicalReleaseStorageRawAllocation {
			return 0, canonicalReleaseUnsupported(
				l.canonicalRelease.name,
				"raw allocation provider plan",
			)
		}
		l.emit(ir.IRInstr{
			Kind:               ir.IRMemoryRawAllocateV1,
			ReleaseProducePlan: produceRef,
			RequirementUses:    ir.IRRequirementUsesMemoryV1,
			Pos:                e.At,
		})
		return 8, nil
	case "core.free_raw":
		if total != 6 {
			return 0, fmt.Errorf(
				"%s: free_raw expects an allocation and capability in six qwords",
				frontend.FormatPos(e.At),
			)
		}
		if l.canonicalRelease == nil {
			return 0, fmt.Errorf(
				"%s: free_raw requires canonical release lowering",
				frontend.FormatPos(e.At),
			)
		}
		consumeRef, produceRef, _, hasProduceToken, err :=
			l.canonicalRelease.takeCallPlans(e.At)
		if err != nil {
			return 0, err
		}
		consumeBinding, _, consumeOK := l.canonicalRelease.bindingForRef(consumeRef)
		produceBinding, _, produceOK := l.canonicalRelease.bindingForRef(produceRef)
		if consumeRef.PlanID == "" || produceRef.PlanID == "" ||
			hasProduceToken || !consumeOK || !produceOK ||
			consumeBinding.storage != canonicalReleaseStorageRawAllocation ||
			produceBinding.storage != canonicalReleaseStorageRawFreeResult {
			return 0, canonicalReleaseUnsupported(
				l.canonicalRelease.name,
				"raw owner-return provider plan",
			)
		}
		l.emit(ir.IRInstr{
			Kind:               ir.IRMemoryRawFreeV1,
			ReleaseConsumePlan: consumeRef,
			ReleaseProducePlan: produceRef,
			RequirementUses:    ir.IRRequirementUsesMemoryV1,
			Pos:                e.At,
		})
		return 6, nil
	case "core.i64_from_i32":
		if total != 1 {
			return 0, fmt.Errorf("%s: i64_from_i32 expects 1 argument", frontend.FormatPos(e.At))
		}
		l.emit(ir.IRInstr{Kind: ir.IRI64FromI32, Pos: e.At})
		return 1, nil
	case "core.i64_from_u32":
		if total != 1 {
			return 0, fmt.Errorf("%s: i64_from_u32 expects 1 argument", frontend.FormatPos(e.At))
		}
		l.emit(ir.IRInstr{Kind: ir.IRI64FromU32, Pos: e.At})
		return 1, nil
	case "core.i32_from_i64":
		if total != 1 {
			return 0, fmt.Errorf("%s: i32_from_i64 expects 1 argument", frontend.FormatPos(e.At))
		}
		l.emit(ir.IRInstr{Kind: ir.IRI32FromI64Optional, Pos: e.At})
		return 2, nil
	case "core.i32_from_u32":
		if total != 1 {
			return 0, fmt.Errorf("%s: i32_from_u32 expects 1 argument", frontend.FormatPos(e.At))
		}
		l.emit(ir.IRInstr{Kind: ir.IRI32FromU32Optional, Pos: e.At})
		return 2, nil
	case "core.u32_from_i32":
		if total != 1 {
			return 0, fmt.Errorf("%s: u32_from_i32 expects 1 argument", frontend.FormatPos(e.At))
		}
		l.emit(ir.IRInstr{Kind: ir.IRU32FromI32Optional, Pos: e.At})
		return 2, nil
	case "core.u32_from_i64":
		if total != 1 {
			return 0, fmt.Errorf("%s: u32_from_i64 expects 1 argument", frontend.FormatPos(e.At))
		}
		l.emit(ir.IRInstr{Kind: ir.IRU32FromI64Optional, Pos: e.At})
		return 2, nil
	case "core.cap_io":
		if total != 0 {
			return 0, fmt.Errorf(
				"%s: cap_io expects 0 arguments",
				frontend.FormatPos(e.At),
			)
		}
		l.emit(ir.IRInstr{Kind: ir.IRCapIO, Pos: e.At})
		return 1, nil
	case "core.cap_mem":
		if total != 0 {
			return 0, fmt.Errorf(
				"%s: cap_mem expects 0 arguments",
				frontend.FormatPos(e.At),
			)
		}
		l.emit(ir.IRInstr{Kind: ir.IRCapMem, Pos: e.At})
		return 1, nil
	case "core.actor_ref_local":
		if total != 2 {
			return 0, fmt.Errorf(
				"%s: actor_ref_local expects slot and generation arguments",
				frontend.FormatPos(e.At),
			)
		}
		return l.actorRefSlots(), nil
	case "core.actor_ref_slot":
		actorSlots := l.actorRefSlots()
		if total != actorSlots {
			return 0, fmt.Errorf(
				"%s: actor_ref_slot expects actor handle",
				frontend.FormatPos(e.At),
			)
		}
		discard := l.ensureDiscardLocal()
		for slot := actorSlots - 1; slot >= 1; slot-- {
			l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: discard, Pos: e.At})
		}
		return 1, nil
	case "core.__alloc_bytes_internal":
		if total != 1 {
			return 0, fmt.Errorf(
				"%s: alloc_bytes expects 1 argument",
				frontend.FormatPos(e.At),
			)
		}
		l.emit(
			ir.IRInstr{
				Kind: ir.IRAllocBytes,
				Name: l.allocationNameForAnyBuiltinCall(e.Name, e.At),
				Pos:  e.At,
			},
		)
		return 1, nil
	case "core.__shadow_stack_token_internal":
		if total != 1 {
			return 0, fmt.Errorf(
				"%s: shadow_stack_token expects 1 argument",
				frontend.FormatPos(e.At),
			)
		}
		l.emit(ir.IRInstr{Kind: ir.IRShadowStackToken, Pos: e.At})
		return 1, nil
	case "core.make_u8":
		if total != 1 {
			return 0, fmt.Errorf(
				"%s: make_u8 expects 1 argument",
				frontend.FormatPos(e.At),
			)
		}
		instr, err := l.canonicalAllocationBirthInstr(
			ir.IRMakeSliceU8,
			l.allocationNameForAnyBuiltinCall(e.Name, e.At),
			e.At,
		)
		if err != nil {
			return 0, err
		}
		if instr.HasOwnerToken {
			l.callResultOwnerTokens[e] = instr.OwnerTokenLocal
		}
		l.emit(instr)
		return 2, nil
	case "core.make_u16":
		if total != 1 {
			return 0, fmt.Errorf(
				"%s: make_u16 expects 1 argument",
				frontend.FormatPos(e.At),
			)
		}
		instr, err := l.canonicalAllocationBirthInstr(
			ir.IRMakeSliceU16,
			l.allocationNameForAnyBuiltinCall(e.Name, e.At),
			e.At,
		)
		if err != nil {
			return 0, err
		}
		if instr.HasOwnerToken {
			l.callResultOwnerTokens[e] = instr.OwnerTokenLocal
		}
		l.emit(instr)
		return 2, nil
	case "core.make_i32":
		if total != 1 {
			return 0, fmt.Errorf(
				"%s: make_i32 expects 1 argument",
				frontend.FormatPos(e.At),
			)
		}
		instr, err := l.canonicalAllocationBirthInstr(
			ir.IRMakeSliceI32,
			l.allocationNameForAnyBuiltinCall(e.Name, e.At),
			e.At,
		)
		if err != nil {
			return 0, err
		}
		if instr.HasOwnerToken {
			l.callResultOwnerTokens[e] = instr.OwnerTokenLocal
		}
		l.emit(instr)
		return 2, nil
	case "core.make_bool":
		if total != 1 {
			return 0, fmt.Errorf(
				"%s: make_bool expects 1 argument",
				frontend.FormatPos(e.At),
			)
		}
		instr, err := l.canonicalAllocationBirthInstr(
			ir.IRMakeSliceI32,
			l.allocationNameForAnyBuiltinCall(e.Name, e.At),
			e.At,
		)
		if err != nil {
			return 0, err
		}
		if instr.HasOwnerToken {
			l.callResultOwnerTokens[e] = instr.OwnerTokenLocal
		}
		l.emit(instr)
		return 2, nil
	case "core.raw_slice_u8_from_parts",
		"core.raw_slice_u16_from_parts",
		"core.raw_slice_i32_from_parts",
		"core.raw_slice_bool_from_parts":
		if total != 3 {
			return 0, fmt.Errorf(
				"%s: %s expects ptr, length, and cap.mem arguments",
				frontend.FormatPos(e.At),
				e.Name,
			)
		}
		instr := ir.IRInstr{
			Kind: ir.IRRawSliceFromParts,
			Imm:  rawSliceElementShift(e.Name),
			Pos:  e.At,
		}
		// A view over a borrowed raw allocation keeps the allocation's
		// usable-byte limit: the backend traps when the view would reach
		// past it. A foreign pointer has no bounds to keep.
		if binding, hasBounds := l.memoryRawBorrowForExpr(e.Args[0]); hasBounds {
			instr = memoryRawAccessInstrV1(ir.IRRawSliceFromParts, binding, true, e.At)
			instr.Imm = rawSliceElementShift(e.Name)
		}
		l.emit(instr)
		return 2, nil
	case "core.f64_bits", "core.f64_from_bits", "core.bool_to_i32", "core.i32_to_bool":
		if total != 1 {
			return 0, fmt.Errorf("%s: %s expects one scalar slot", frontend.FormatPos(e.At), e.Name)
		}
		if e.Name == "core.i32_to_bool" {
			l.emit(ir.IRInstr{Kind: ir.IRConstI32, Pos: e.At})
			l.emit(ir.IRInstr{Kind: ir.IRCmpNeI32, Pos: e.At})
		}
		// Each pair uses the same scalar slot representation.
		return 1, nil
	case "core.slice_borrow_u8",
		"core.slice_borrow_u16",
		"core.slice_borrow_i32",
		"core.slice_borrow_bool",
		"core.string_borrow", "core.string_view_u8_unchecked":
		if total != 2 {
			return 0, fmt.Errorf(
				"%s: %s expects one view source argument",
				frontend.FormatPos(e.At),
				e.Name,
			)
		}
		return 2, nil
	case "core.slice_copy_u8",
		"core.slice_copy_u16",
		"core.slice_copy_i32",
		"core.slice_copy_bool",
		"core.string_copy":
		return l.lowerCopyBuiltinFromStack(e, total)
	case "core.slice_window_u8",
		"core.slice_window_u16",
		"core.slice_window_i32",
		"core.slice_window_bool",
		"core.string_window":
		if total != 4 {
			return 0, fmt.Errorf(
				"%s: %s expects view source, start, and count arguments",
				frontend.FormatPos(e.At),
				e.Name,
			)
		}
		shift, ok := sliceViewElementShift(e.Name)
		if !ok {
			return 0, lowerUnsupportedError(
				e.At,
				"unsupported view window builtin '%s'",
				e.Name,
			)
		}
		l.emit(ir.IRInstr{Kind: ir.IRSliceWindow, Imm: shift, Pos: e.At})
		return 2, nil
	case "core.slice_prefix_u8",
		"core.slice_prefix_u16",
		"core.slice_prefix_i32",
		"core.slice_prefix_bool",
		"core.string_prefix":
		if total != 3 {
			return 0, fmt.Errorf(
				"%s: %s expects view source and count arguments",
				frontend.FormatPos(e.At),
				e.Name,
			)
		}
		shift, ok := sliceViewElementShift(e.Name)
		if !ok {
			return 0, lowerUnsupportedError(
				e.At,
				"unsupported view prefix builtin '%s'",
				e.Name,
			)
		}
		l.emit(ir.IRInstr{Kind: ir.IRSlicePrefix, Imm: shift, Pos: e.At})
		return 2, nil
	case "core.slice_suffix_u8",
		"core.slice_suffix_u16",
		"core.slice_suffix_i32",
		"core.slice_suffix_bool",
		"core.string_suffix":
		if total != 3 {
			return 0, fmt.Errorf(
				"%s: %s expects view source and start argument",
				frontend.FormatPos(e.At),
				e.Name,
			)
		}
		shift, ok := sliceViewElementShift(e.Name)
		if !ok {
			return 0, lowerUnsupportedError(
				e.At,
				"unsupported view suffix builtin '%s'",
				e.Name,
			)
		}
		l.emit(ir.IRInstr{Kind: ir.IRSliceSuffix, Imm: shift, Pos: e.At})
		return 2, nil
	case "core.island_new":
		if total != 1 {
			return 0, fmt.Errorf(
				"%s: island_new expects 1 argument",
				frontend.FormatPos(e.At),
			)
		}
		releaseRef, err := l.canonicalRelease.takeProduce(e.At)
		if err != nil {
			return 0, err
		}
		instr, err := l.islandCapabilityBirthV2(releaseRef, e.At)
		if err != nil {
			return 0, err
		}
		l.emit(instr)
		return 1, nil
	case "core.island_make_u8":
		if total != 2 {
			return 0, fmt.Errorf(
				"%s: island_make_u8 expects 2 arguments",
				frontend.FormatPos(e.At),
			)
		}
		l.emit(
			ir.IRInstr{
				Kind: ir.IRIslandMakeSliceU8,
				Name: l.allocationNameForBuiltinCall(
					e.Name,
					e.At,
					allocplan.StorageExplicitIsland,
				),
				Pos: e.At,
			},
		)
		return 2, nil
	case "core.island_make_u16":
		if total != 2 {
			return 0, fmt.Errorf(
				"%s: island_make_u16 expects 2 arguments",
				frontend.FormatPos(e.At),
			)
		}
		l.emit(
			ir.IRInstr{
				Kind: ir.IRIslandMakeSliceU16,
				Name: l.allocationNameForBuiltinCall(
					e.Name,
					e.At,
					allocplan.StorageExplicitIsland,
				),
				Pos: e.At,
			},
		)
		return 2, nil
	case "core.island_make_i32":
		if total != 2 {
			return 0, fmt.Errorf(
				"%s: island_make_i32 expects 2 arguments",
				frontend.FormatPos(e.At),
			)
		}
		l.emit(
			ir.IRInstr{
				Kind: ir.IRIslandMakeSliceI32,
				Name: l.allocationNameForBuiltinCall(
					e.Name,
					e.At,
					allocplan.StorageExplicitIsland,
				),
				Pos: e.At,
			},
		)
		return 2, nil
	case "core.island_make_bool":
		if total != 2 {
			return 0, fmt.Errorf(
				"%s: island_make_bool expects 2 arguments",
				frontend.FormatPos(e.At),
			)
		}
		l.emit(
			ir.IRInstr{
				Kind: ir.IRIslandMakeSliceI32,
				Name: l.allocationNameForBuiltinCall(
					e.Name,
					e.At,
					allocplan.StorageExplicitIsland,
				),
				Pos: e.At,
			},
		)
		return 2, nil
	case "core.island_reset":
		if total != 1 {
			return 0, fmt.Errorf(
				"%s: island_reset expects 1 argument",
				frontend.FormatPos(e.At),
			)
		}
		consumeRef, produceRef, _, hasToken, err := l.canonicalRelease.takeCallPlans(e.At)
		if err != nil {
			return 0, err
		}
		if l.canonicalRelease != nil &&
			(consumeRef.PlanID == "" || produceRef.PlanID == "" || hasToken) {
			return 0, canonicalReleaseUnsupported(l.canonicalRelease.name,
				"island reset owner-return plan")
		}
		if err := l.emitClearConsumedIslandViewsV2(consumeRef, e.At); err != nil {
			return 0, err
		}
		l.emit(ir.IRInstr{
			Kind:               ir.IRIslandReset,
			ReleaseConsumePlan: consumeRef,
			ReleaseProducePlan: produceRef,
			Pos:                e.At,
		})
		return 1, nil
	case "core.mmio_read_i32":
		if total != 2 {
			return 0, fmt.Errorf(
				"%s: mmio_read_i32 expects 2 arguments",
				frontend.FormatPos(e.At),
			)
		}
		l.emit(ir.IRInstr{Kind: ir.IRMmioReadI32, Pos: e.At})
		return 1, nil
	case "core.mmio_write_i32":
		if total != 3 {
			return 0, fmt.Errorf(
				"%s: mmio_write_i32 expects 3 arguments",
				frontend.FormatPos(e.At),
			)
		}
		l.emit(ir.IRInstr{Kind: ir.IRMmioWriteI32, Pos: e.At})
		return 1, nil
	case "core.fs_exists":
		if total != 3 {
			return 0, fmt.Errorf(
				"%s: fs_exists expects 3 argument slots",
				frontend.FormatPos(e.At),
			)
		}
		l.emit(
			ir.IRInstr{
				Kind:     ir.IRCall,
				Name:     "__tetra_fs_exists",
				ArgSlots: 3,
				RetSlots: 1,
				Pos:      e.At,
			},
		)
		return 1, nil
	case "core.net_socket_tcp4", "core.net_bind_tcp4_loopback",
		"core.net_connect_tcp4_loopback", "core.net_listen",
		"core.net_accept4", "core.net_read",
		"core.net_recv", "core.net_write",
		"core.net_send", "core.net_epoll_create",
		"core.net_epoll_ctl_add_read", "core.net_epoll_ctl_add_read_write",
		"core.net_epoll_ctl_mod_read", "core.net_epoll_ctl_mod_read_write",
		"core.net_epoll_ctl_delete", "core.wait_fd",
		"core.net_epoll_wait_one", "core.net_epoll_wait_one_into",
		"core.net_set_nonblocking", "core.net_set_reuseport",
		"core.net_set_tcp_nodelay", "core.net_close":
		return l.lowerNetworkBuiltin(e, total)
	case "core.load_i32":
		if total != 2 {
			return 0, fmt.Errorf(
				"%s: load_i32 expects 2 arguments",
				frontend.FormatPos(e.At),
			)
		}
		l.emit(ir.IRInstr{Kind: ir.IRMemReadI32, Pos: e.At})
		return 1, nil
	case "core.store_i32":
		if total != 3 {
			return 0, fmt.Errorf(
				"%s: store_i32 expects 3 arguments",
				frontend.FormatPos(e.At),
			)
		}
		l.emit(ir.IRInstr{Kind: ir.IRMemWriteI32, Pos: e.At})
		return 1, nil
	case "core.load_u8":
		if total != 2 {
			return 0, fmt.Errorf(
				"%s: load_u8 expects 2 arguments",
				frontend.FormatPos(e.At),
			)
		}
		l.emit(ir.IRInstr{Kind: ir.IRMemReadU8, Pos: e.At})
		return 1, nil
	case "core.store_u8":
		if total != 3 {
			return 0, fmt.Errorf(
				"%s: store_u8 expects 3 arguments",
				frontend.FormatPos(e.At),
			)
		}
		l.emit(ir.IRInstr{Kind: ir.IRMemWriteU8, Pos: e.At})
		return 1, nil
	case "core.load_ptr":
		if total != 2 {
			return 0, fmt.Errorf(
				"%s: load_ptr expects 2 arguments",
				frontend.FormatPos(e.At),
			)
		}
		l.emit(ir.IRInstr{Kind: ir.IRMemReadPtr, Pos: e.At})
		return 1, nil
	case "core.store_ptr":
		if total != 3 {
			return 0, fmt.Errorf(
				"%s: store_ptr expects 3 arguments",
				frontend.FormatPos(e.At),
			)
		}
		l.emit(ir.IRInstr{Kind: ir.IRMemWritePtr, Pos: e.At})
		return 1, nil
	case "core.store_arch_ptr":
		if total != 3 {
			return 0, fmt.Errorf(
				"%s: store_arch_ptr expects 3 arguments",
				frontend.FormatPos(e.At),
			)
		}
		l.emit(ir.IRInstr{Kind: ir.IRMemWriteArchPtr, Pos: e.At})
		return 1, nil
	case "core.ptr_add":
		if total != 3 {
			return 0, fmt.Errorf(
				"%s: ptr_add expects 3 arguments",
				frontend.FormatPos(e.At),
			)
		}
		l.emit(ir.IRInstr{Kind: ir.IRPtrAdd, Pos: e.At})
		return 1, nil
	case "core.ctx_switch":
		if total != 3 {
			return 0, fmt.Errorf(
				"%s: ctx_switch expects 3 arguments",
				frontend.FormatPos(e.At),
			)
		}
		l.emit(ir.IRInstr{Kind: ir.IRCtxSwitch, Pos: e.At})
		return 1, nil
	case "core.consent_token":
		if total != 0 {
			return 0, fmt.Errorf(
				"%s: consent_token expects 0 arguments",
				frontend.FormatPos(e.At),
			)
		}
		l.emit(ir.IRInstr{
			Kind:     ir.IRCall,
			Name:     runtimeabi.PrivacyTokenCurrentSymbolV1,
			ArgSlots: 0,
			RetSlots: runtimeabi.PrivacyConsentTokenSlotsV1,
			Pos:      e.At,
		})
		return runtimeabi.PrivacyConsentTokenSlotsV1, nil
	case "core.secret_seal_i32":
		if total != 1+runtimeabi.PrivacyConsentTokenSlotsV1 {
			return 0, fmt.Errorf(
				"%s: secret_seal_i32 expects 2 arguments",
				frontend.FormatPos(e.At),
			)
		}
		// The enclosing consent clause already consumed the token through the
		// broker. Remove its opaque four-slot representation without arithmetic
		// coercion while preserving the payload below it on the value stack.
		discard := l.ensureDiscardLocal()
		for slot := 0; slot < runtimeabi.PrivacyConsentTokenSlotsV1; slot++ {
			l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: discard, Pos: e.At})
		}
		return 1, nil
	case "core.secret_unseal_i32":
		if total != 1+runtimeabi.PrivacyConsentTokenSlotsV1 {
			return 0, fmt.Errorf(
				"%s: secret_unseal_i32 expects 2 arguments",
				frontend.FormatPos(e.At),
			)
		}
		discard := l.ensureDiscardLocal()
		for slot := 0; slot < runtimeabi.PrivacyConsentTokenSlotsV1; slot++ {
			l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: discard, Pos: e.At})
		}
		return 1, nil
	case "core.task_group_open":
		if total != 0 {
			return 0, fmt.Errorf(
				"%s: task_group_open expects 0 arguments",
				frontend.FormatPos(e.At),
			)
		}
		l.emit(
			ir.IRInstr{
				Kind:     ir.IRCall,
				Name:     "__tetra_task_group_open",
				ArgSlots: 0,
				RetSlots: 1,
				Pos:      e.At,
			},
		)
		return 1, nil
	case "core.panic":
		if l.target != "linux-x64" || total != 2 {
			return 0, fmt.Errorf("%s: panic requires a Linux x64 executable and a string",
				frontend.FormatPos(e.At))
		}
		l.emit(ir.IRInstr{Kind: ir.IRCall, Name: runtimeabi.FaultPanicSymbol, ArgSlots: 2, Pos: e.At})
		return 0, nil
	case "core.wasi_preview1":
		if l.target != "wasm32-wasi" || total != 5 {
			return 0, fmt.Errorf("%s: wasi_preview1 requires wasm32-wasi",
				frontend.FormatPos(e.At))
		}
		l.emit(ir.IRInstr{
			Kind: ir.IRCall, Name: "__tetra_wasi_preview1", ArgSlots: 5, RetSlots: 1, Pos: e.At,
		})
		return 1, nil
	case "core.time_now_ms":
		if total != 0 {
			return 0, fmt.Errorf(
				"%s: time_now_ms expects 0 arguments",
				frontend.FormatPos(e.At),
			)
		}
		l.emit(
			ir.IRInstr{
				Kind:     ir.IRCall,
				Name:     "__tetra_time_now_ms",
				ArgSlots: 0,
				RetSlots: 1,
				Pos:      e.At,
			},
		)
		return 1, nil
	case "core.sleep_ms":
		if total != 1 {
			return 0, fmt.Errorf(
				"%s: sleep_ms expects 1 argument",
				frontend.FormatPos(e.At),
			)
		}
		l.emit(
			ir.IRInstr{
				Kind:     ir.IRCall,
				Name:     "__tetra_sleep_ms",
				ArgSlots: 1,
				RetSlots: 1,
				Pos:      e.At,
			},
		)
		return 1, nil
	case "core.sleep_until":
		if total != 1 {
			return 0, fmt.Errorf(
				"%s: sleep_until expects 1 argument",
				frontend.FormatPos(e.At),
			)
		}
		l.emit(
			ir.IRInstr{
				Kind:     ir.IRCall,
				Name:     "__tetra_sleep_until_ms",
				ArgSlots: 1,
				RetSlots: 1,
				Pos:      e.At,
			},
		)
		return 1, nil
	case "core.deadline_ms":
		if total != 1 {
			return 0, fmt.Errorf(
				"%s: deadline_ms expects 1 argument",
				frontend.FormatPos(e.At),
			)
		}
		l.emit(
			ir.IRInstr{
				Kind:     ir.IRCall,
				Name:     "__tetra_deadline_ms",
				ArgSlots: 1,
				RetSlots: 1,
				Pos:      e.At,
			},
		)
		return 1, nil
	case "core.timer_ready":
		if total != 1 {
			return 0, fmt.Errorf(
				"%s: timer_ready expects 1 argument",
				frontend.FormatPos(e.At),
			)
		}
		l.emit(
			ir.IRInstr{
				Kind:     ir.IRCall,
				Name:     "__tetra_timer_ready_ms",
				ArgSlots: 1,
				RetSlots: 1,
				Pos:      e.At,
			},
		)
		return 1, nil
	case "core.yield":
		if total != 0 {
			return 0, fmt.Errorf(
				"%s: yield expects 0 arguments",
				frontend.FormatPos(e.At),
			)
		}
		l.emit(
			ir.IRInstr{
				Kind:     ir.IRCall,
				Name:     "__tetra_actor_yield_now",
				ArgSlots: 0,
				RetSlots: 1,
				Pos:      e.At,
			},
		)
		return 1, nil
	case "core.task_group_close":
		if total != 1 {
			return 0, fmt.Errorf(
				"%s: task_group_close expects 1 argument",
				frontend.FormatPos(e.At),
			)
		}
		l.emit(
			ir.IRInstr{
				Kind:     ir.IRCall,
				Name:     "__tetra_task_group_close",
				ArgSlots: 1,
				RetSlots: 1,
				Pos:      e.At,
			},
		)
		return 1, nil
	case "core.task_group_cancel":
		if total != 1 {
			return 0, fmt.Errorf(
				"%s: task_group_cancel expects 1 argument",
				frontend.FormatPos(e.At),
			)
		}
		l.emit(
			ir.IRInstr{
				Kind:     ir.IRCall,
				Name:     "__tetra_task_group_cancel",
				ArgSlots: 1,
				RetSlots: 1,
				Pos:      e.At,
			},
		)
		return 1, nil
	case "core.task_group_current":
		if total != 0 {
			return 0, fmt.Errorf(
				"%s: task_group_current expects 0 arguments",
				frontend.FormatPos(e.At),
			)
		}
		l.emit(
			ir.IRInstr{
				Kind:     ir.IRCall,
				Name:     "__tetra_task_group_current",
				ArgSlots: 0,
				RetSlots: 1,
				Pos:      e.At,
			},
		)
		return 1, nil
	case "core.task_group_status":
		if total != 1 {
			return 0, fmt.Errorf(
				"%s: task_group_status expects 1 argument",
				frontend.FormatPos(e.At),
			)
		}
		l.emit(
			ir.IRInstr{
				Kind:     ir.IRCall,
				Name:     "__tetra_task_group_status",
				ArgSlots: 1,
				RetSlots: 1,
				Pos:      e.At,
			},
		)
		return 1, nil
	case "core.task_is_canceled":
		if total != 0 {
			return 0, fmt.Errorf(
				"%s: task_is_canceled expects 0 arguments",
				frontend.FormatPos(e.At),
			)
		}
		l.emit(
			ir.IRInstr{
				Kind:     ir.IRCall,
				Name:     "__tetra_task_is_canceled",
				ArgSlots: 0,
				RetSlots: 1,
				Pos:      e.At,
			},
		)
		return 1, nil
	case "core.task_checkpoint":
		if total != 0 {
			return 0, fmt.Errorf(
				"%s: task_checkpoint expects 0 arguments",
				frontend.FormatPos(e.At),
			)
		}
		l.emit(
			ir.IRInstr{
				Kind:     ir.IRCall,
				Name:     "__tetra_task_checkpoint",
				ArgSlots: 0,
				RetSlots: 1,
				Pos:      e.At,
			},
		)
		return 1, nil
	case "core.task_join_i32":
		if total != 2 {
			return 0, fmt.Errorf(
				"%s: task_join_i32 expects 1 argument",
				frontend.FormatPos(e.At),
			)
		}
		l.emit(
			ir.IRInstr{
				Kind:     ir.IRCall,
				Name:     "__tetra_task_join_i32",
				ArgSlots: 2,
				RetSlots: 1,
				Pos:      e.At,
			},
		)
		return 1, nil
	case "core.task_join_i32_typed", "core.task_join_group_i32_typed":
		return 0, fmt.Errorf(
			"%s: task_join_i32_typed requires try",
			frontend.FormatPos(e.At),
		)
	case "core.task_join_result_i32":
		if total != 2 {
			return 0, fmt.Errorf(
				"%s: task_join_result_i32 expects 1 argument",
				frontend.FormatPos(e.At),
			)
		}
		l.emit(
			ir.IRInstr{
				Kind:     ir.IRCall,
				Name:     "__tetra_task_join_result_i32",
				ArgSlots: 2,
				RetSlots: 2,
				Pos:      e.At,
			},
		)
		return 2, nil
	case "core.task_join_until_i32":
		if total != 3 {
			return 0, fmt.Errorf(
				"%s: task_join_until_i32 expects 2 arguments",
				frontend.FormatPos(e.At),
			)
		}
		l.emit(
			ir.IRInstr{
				Kind:     ir.IRCall,
				Name:     "__tetra_task_join_until_i32",
				ArgSlots: 3,
				RetSlots: 2,
				Pos:      e.At,
			},
		)
		return 2, nil
	case "core.task_poll_i32":
		if total != 2 {
			return 0, fmt.Errorf(
				"%s: task_poll_i32 expects 1 argument",
				frontend.FormatPos(e.At),
			)
		}
		l.emit(
			ir.IRInstr{
				Kind:     ir.IRCall,
				Name:     "__tetra_task_poll_i32",
				ArgSlots: 2,
				RetSlots: 2,
				Pos:      e.At,
			},
		)
		return 2, nil
	case "core.select2_i32":
		if total != 3 {
			return 0, fmt.Errorf(
				"%s: select2_i32 expects 2 arguments",
				frontend.FormatPos(e.At),
			)
		}
		l.emit(
			ir.IRInstr{
				Kind:     ir.IRCall,
				Name:     "__tetra_task_join_until_i32",
				ArgSlots: 3,
				RetSlots: 2,
				Pos:      e.At,
			},
		)
		return 2, nil
	case "core.actor_dispatch":
		if total != 1 {
			return 0, fmt.Errorf(
				"%s: actor_dispatch expects 1 argument",
				frontend.FormatPos(e.At),
			)
		}
		l.emit(
			ir.IRInstr{
				Kind:     ir.IRCall,
				Name:     "__tetra_actor_dispatch",
				ArgSlots: 1,
				RetSlots: 1,
				Pos:      e.At,
			},
		)
		return 1, nil
	case "core.actor_main_entry_id":
		if total != 0 {
			return 0, fmt.Errorf(
				"%s: actor_main_entry_id expects 0 arguments",
				frontend.FormatPos(e.At),
			)
		}
		l.emit(
			ir.IRInstr{
				Kind:     ir.IRCall,
				Name:     "__tetra_actor_main_entry_id",
				ArgSlots: 0,
				RetSlots: 1,
				Pos:      e.At,
			},
		)
		return 1, nil
	case "core.actor_node_connect":
		if total != 2 {
			return 0, fmt.Errorf(
				"%s: actor_node_connect expects 2 arguments",
				frontend.FormatPos(e.At),
			)
		}
		l.emit(
			ir.IRInstr{
				Kind:     ir.IRCall,
				Name:     "__tetra_actor_node_connect",
				ArgSlots: 2,
				RetSlots: 1,
				Pos:      e.At,
			},
		)
		return 1, nil
	case "core.actor_node_status":
		if total != 1 {
			return 0, fmt.Errorf(
				"%s: actor_node_status expects 1 argument",
				frontend.FormatPos(e.At),
			)
		}
		l.emit(
			ir.IRInstr{
				Kind:     ir.IRCall,
				Name:     "__tetra_actor_node_status",
				ArgSlots: 1,
				RetSlots: 1,
				Pos:      e.At,
			},
		)
		return 1, nil
	case "core.send":
		actorSlots := l.actorRefSlots()
		if total != actorSlots+1 {
			return 0, fmt.Errorf(
				"%s: send expects 2 arguments",
				frontend.FormatPos(e.At),
			)
		}
		l.emit(
			ir.IRInstr{
				Kind:     ir.IRCall,
				Name:     "__tetra_actor_send",
				ArgSlots: actorSlots + 1,
				RetSlots: 1,
				Pos:      e.At,
			},
		)
		return 1, nil
	case "core.send_msg":
		actorSlots := l.actorRefSlots()
		if total != actorSlots+2 {
			return 0, fmt.Errorf(
				"%s: send_msg expects 3 arguments",
				frontend.FormatPos(e.At),
			)
		}
		l.emit(
			ir.IRInstr{
				Kind:     ir.IRCall,
				Name:     "__tetra_actor_send_msg",
				ArgSlots: actorSlots + 2,
				RetSlots: 1,
				Pos:      e.At,
			},
		)
		return 1, nil
	case "core.actor_status":
		actorSlots := l.actorRefSlots()
		if total != actorSlots {
			return 0, fmt.Errorf(
				"%s: actor_status expects 1 argument",
				frontend.FormatPos(e.At),
			)
		}
		l.emit(
			ir.IRInstr{
				Kind:     ir.IRCall,
				Name:     "__tetra_actor_status",
				ArgSlots: actorSlots,
				RetSlots: 1,
				Pos:      e.At,
			},
		)
		return 1, nil
	case "core.actor_status_raw":
		actorSlots := l.actorRefSlots()
		if total != actorSlots {
			return 0, fmt.Errorf(
				"%s: actor_status_raw expects 1 argument",
				frontend.FormatPos(e.At),
			)
		}
		l.emit(
			ir.IRInstr{
				Kind:     ir.IRCall,
				Name:     "__tetra_actor_status_raw",
				ArgSlots: actorSlots,
				RetSlots: 2,
				Pos:      e.At,
			},
		)
		return 2, nil
	case "core.actor_wait":
		actorSlots := l.actorRefSlots()
		if total != actorSlots {
			return 0, fmt.Errorf(
				"%s: actor_wait expects 1 argument",
				frontend.FormatPos(e.At),
			)
		}
		l.emit(
			ir.IRInstr{
				Kind:     ir.IRCall,
				Name:     "__tetra_actor_wait",
				ArgSlots: actorSlots,
				RetSlots: 2,
				Pos:      e.At,
			},
		)
		return 2, nil
	case "core.actor_wait_until":
		actorSlots := l.actorRefSlots()
		if total != actorSlots+1 {
			return 0, fmt.Errorf(
				"%s: actor_wait_until expects 2 arguments",
				frontend.FormatPos(e.At),
			)
		}
		l.emit(
			ir.IRInstr{
				Kind:     ir.IRCall,
				Name:     "__tetra_actor_wait_until",
				ArgSlots: actorSlots + 1,
				RetSlots: 2,
				Pos:      e.At,
			},
		)
		return 2, nil
	case "core.actor_stop":
		actorSlots := l.actorRefSlots()
		if total != actorSlots+1 {
			return 0, fmt.Errorf(
				"%s: actor_stop expects 2 arguments",
				frontend.FormatPos(e.At),
			)
		}
		l.emit(
			ir.IRInstr{
				Kind:     ir.IRCall,
				Name:     "__tetra_actor_stop",
				ArgSlots: actorSlots + 1,
				RetSlots: 1,
				Pos:      e.At,
			},
		)
		return 1, nil
	case "core.actor_supervisor_child", "core.actor_supervisor_set":
		actorSlots := l.actorRefSlots()
		symbol, arguments, results := runtimeabi.ActorSupervisorChild, 1, actorSlots
		if e.Name == "core.actor_supervisor_set" {
			symbol, arguments, results = runtimeabi.ActorSupervisorSet, 1+actorSlots, 1
		}
		if total != arguments {
			return 0, fmt.Errorf("%s: invalid supervisor arguments", frontend.FormatPos(e.At))
		}
		l.emit(ir.IRInstr{
			Kind: ir.IRCall, Name: symbol, ArgSlots: arguments, RetSlots: results, Pos: e.At,
		})
		return results, nil
	case "core.actor_exit_reason", "core.actor_reap":
		actorSlots := l.actorRefSlots()
		if total != actorSlots {
			return 0, fmt.Errorf(
				"%s: %s expects 1 argument",
				frontend.FormatPos(e.At), strings.TrimPrefix(e.Name, "core."),
			)
		}
		l.emit(
			ir.IRInstr{
				Kind:     ir.IRCall,
				Name:     "__tetra_" + strings.TrimPrefix(e.Name, "core."),
				ArgSlots: actorSlots,
				RetSlots: 1,
				Pos:      e.At,
			},
		)
		return 1, nil
	case "core.actor_link":
		actorSlots := l.actorRefSlots()
		if total != actorSlots {
			return 0, fmt.Errorf(
				"%s: actor_link expects 1 argument",
				frontend.FormatPos(e.At),
			)
		}
		l.emit(
			ir.IRInstr{
				Kind:     ir.IRCall,
				Name:     "__tetra_actor_link",
				ArgSlots: actorSlots,
				RetSlots: 1,
				Pos:      e.At,
			},
		)
		return 1, nil
	case "core.actor_unlink":
		actorSlots := l.actorRefSlots()
		if total != actorSlots {
			return 0, fmt.Errorf(
				"%s: actor_unlink expects 1 argument",
				frontend.FormatPos(e.At),
			)
		}
		l.emit(
			ir.IRInstr{
				Kind:     ir.IRCall,
				Name:     "__tetra_actor_unlink",
				ArgSlots: actorSlots,
				RetSlots: 1,
				Pos:      e.At,
			},
		)
		return 1, nil
	case "core.actor_monitor":
		actorSlots := l.actorRefSlots()
		if total != actorSlots {
			return 0, fmt.Errorf(
				"%s: actor_monitor expects 1 argument",
				frontend.FormatPos(e.At),
			)
		}
		l.emit(
			ir.IRInstr{
				Kind:     ir.IRCall,
				Name:     "__tetra_actor_monitor",
				ArgSlots: actorSlots,
				RetSlots: 1,
				Pos:      e.At,
			},
		)
		return 1, nil
	case "core.actor_demonitor":
		if total != 1 {
			return 0, fmt.Errorf(
				"%s: actor_demonitor expects 1 argument",
				frontend.FormatPos(e.At),
			)
		}
		l.emit(
			ir.IRInstr{
				Kind:     ir.IRCall,
				Name:     "__tetra_actor_demonitor",
				ArgSlots: 1,
				RetSlots: 1,
				Pos:      e.At,
			},
		)
		return 1, nil
	case "core.actor_set_trap_exit":
		if total != 1 {
			return 0, fmt.Errorf(
				"%s: actor_set_trap_exit expects 1 argument",
				frontend.FormatPos(e.At),
			)
		}
		l.emit(
			ir.IRInstr{
				Kind:     ir.IRCall,
				Name:     "__tetra_actor_set_trap_exit",
				ArgSlots: 1,
				RetSlots: 1,
				Pos:      e.At,
			},
		)
		return 1, nil
	case "core.recv_poll":
		if total != 0 {
			return 0, fmt.Errorf(
				"%s: recv_poll expects 0 arguments",
				frontend.FormatPos(e.At),
			)
		}
		l.emit(
			ir.IRInstr{
				Kind:     ir.IRCall,
				Name:     "__tetra_actor_recv_poll",
				ArgSlots: 0,
				RetSlots: 2,
				Pos:      e.At,
			},
		)
		return 2, nil
	case "core.recv_until":
		if total != 1 {
			return 0, fmt.Errorf(
				"%s: recv_until expects 1 argument",
				frontend.FormatPos(e.At),
			)
		}
		l.emit(
			ir.IRInstr{
				Kind:     ir.IRCall,
				Name:     "__tetra_actor_recv_until",
				ArgSlots: 1,
				RetSlots: 2,
				Pos:      e.At,
			},
		)
		return 2, nil
	case "core.recv_msg_until":
		if total != 1 {
			return 0, fmt.Errorf(
				"%s: recv_msg_until expects 1 argument",
				frontend.FormatPos(e.At),
			)
		}
		l.emit(
			ir.IRInstr{
				Kind:     ir.IRCall,
				Name:     "__tetra_actor_recv_msg_until",
				ArgSlots: 1,
				RetSlots: 3,
				Pos:      e.At,
			},
		)
		return 3, nil
	default:
		sig, ok := l.funcs[e.Name]
		if !ok {
			return 0, fmt.Errorf(
				"%s: unknown function '%s'",
				frontend.FormatPos(e.At),
				e.Name,
			)
		}
		consumedOwnedLocals := l.consumedOwnedAllocLocals(e.Args, sig.ParamOwnership)
		for index, arg := range e.Args {
			owner := ""
			if index < len(sig.ParamOwnership) {
				owner = sig.ParamOwnership[index]
			}
			if owner == "" || owner == "consume" {
				l.moveScopeDrop(arg, e.At)
			}
		}
		writebacks := []inoutWriteback(nil)
		if sig.ThrowsType == "" {
			var err error
			writebacks, err = l.collectInoutWritebacks(e.Args, sig.ParamOwnership)
			if err != nil {
				return 0, err
			}
		}
		physicalOwnerTokenABI := physicalCallABI
		if needsBinding && !direct {
			// Argument lowering happens before intrinsic dispatch. Keep intrinsic
			// calls free of the hidden Memory CallABI pair, and reorder only the
			// semantic direct call that actually consumes the pair.
			if !plainCall {
				for arg := len(spilled) - 1; arg >= 0; arg-- {
					for slot := spilled[arg].slots - 1; slot >= 0; slot-- {
						l.emit(ir.IRInstr{
							Kind:  ir.IRStoreLocal,
							Local: spilled[arg].base + slot,
							Pos:   e.At,
						})
					}
				}
			}
			if err := l.emitMemoryCallABIV3Binding(e, physicalOwnerTokenABI); err != nil {
				return 0, err
			}
			if err := l.emitMemoryRawPointerBoundsCallABIV3(
				e,
				physicalOwnerTokenABI,
				e.Args,
			); err != nil {
				return 0, err
			}
			if err := l.emitPrivacyCallABIV3Context(e, physicalOwnerTokenABI); err != nil {
				return 0, err
			}
			for _, arg := range spilled {
				for slot := 0; slot < arg.slots; slot++ {
					l.emit(ir.IRInstr{
						Kind:  ir.IRLoadLocal,
						Local: arg.base + slot,
						Pos:   e.At,
					})
				}
			}
		}
		l.bindAggregateBorrowInoutViewTokensV2(e, physicalOwnerTokenABI)
		if err := l.emitLinuxX64CallOwnerTokens(e, physicalOwnerTokenABI); err != nil {
			return 0, err
		}
		if guardedConsume {
			if err := l.guardedConsumedCallTokensV2(e, physicalOwnerTokenABI,
				&guardedTransport); err != nil {
				return 0, err
			}
		}
		consumeRef, produceRef, produceTokenLocal, hasProduceToken, err :=
			l.canonicalRelease.takeCallPlans(e.At)
		if err != nil {
			return 0, err
		}
		leafPlans := l.canonicalRelease.takeRemainingCallLeafPlansV1(e.At)
		for _, plan := range leafPlans {
			if plan.Role == plir.ReleaseUseConsume {
				if err := l.emitClearConsumedIslandViewsV2(releasePlanIRRef(plan), e.At); err != nil {
					return 0, err
				}
			}
		}
		consumeTokenLocal := 0
		hasConsumeToken := false
		consumeLeafPath := ""
		consumeLeafDescriptor := ""
		if consumeRef.PlanID != "" {
			binding, tokenLocal, ok := l.canonicalRelease.bindingForRef(consumeRef)
			if !ok {
				return 0, canonicalReleaseUnsupported(
					l.canonicalRelease.name,
					"call consume binding",
				)
			}
			if binding.storage == canonicalReleaseStorageAllocation {
				consumeTokenLocal = tokenLocal
				hasConsumeToken = true
			} else if binding.storage == canonicalReleaseStorageIsland {
				if err := l.emitClearConsumedIslandViewsV2(consumeRef, e.At); err != nil {
					return 0, err
				}
			} else if binding.composite {
				leaf, found := l.canonicalRelease.compositeConsumeLeafForRef(consumeRef)
				if !found || leaf.tokenLocal < 0 {
					return 0, canonicalReleaseUnsupported(
						l.canonicalRelease.name,
						"composite call consume leaf",
					)
				}
				consumeTokenLocal = leaf.tokenLocal
				hasConsumeToken = true
				consumeLeafPath = leaf.path
				consumeLeafDescriptor = leaf.descriptorID
			}
		}
		abiReturnSlots := sig.ReturnSlots + inoutWritebackSlotCount(writebacks)
		physicalArgSlots := total
		if physicalOwnerTokenABI != nil {
			physicalArgSlots = physicalParamSlots(total, physicalOwnerTokenABI)
			abiReturnSlots = physicalOwnerTokenABI.contract.ResultSlotCount
		}
		callInstr := ir.IRInstr{
			Kind:                 ir.IRCall,
			Name:                 e.Name,
			ArgSlots:             physicalArgSlots,
			RetSlots:             abiReturnSlots,
			CallABIDigest:        physicalCallABIDigest(physicalOwnerTokenABI),
			LogicalCallABIDigest: logicalCallABIDigest(physicalOwnerTokenABI),
			RequiresMemDomain: physicalOwnerTokenABI != nil &&
				physicalOwnerTokenABI.contract.RequiresMemDomain,
			MemoryDomainLocal:       l.memoryDomainLocal,
			AllocatorAuthorityLocal: l.allocatorAuthorityLocal,
			RequiresPrivacyContext: physicalOwnerTokenABI != nil &&
				physicalOwnerTokenABI.contract.RequiresPrivacyContext,
			PrivacyContextBaseLocal: func() int {
				if physicalOwnerTokenABI == nil ||
					!physicalOwnerTokenABI.contract.RequiresPrivacyContext {
					return 0
				}
				return l.privacyContextBaseLocal
			}(),
			PrivacyContextDigest: func() string {
				if physicalOwnerTokenABI == nil ||
					!physicalOwnerTokenABI.contract.RequiresPrivacyContext {
					return ""
				}
				return physicalOwnerTokenABI.contract.PrivacyCallABIContract
			}(),
			ReleaseConsumePlan:     consumeRef,
			ReleaseProducePlan:     produceRef,
			OwnerTokenLocal:        produceTokenLocal,
			HasOwnerToken:          hasProduceToken,
			ConsumeOwnerTokenLocal: consumeTokenLocal,
			HasConsumeOwnerToken:   hasConsumeToken,
			ReleaseLeafPath:        consumeLeafPath,
			ReleaseLeafDescriptor:  consumeLeafDescriptor,
			Pos:                    e.At,
		}
		if surfaceTextCertificate != nil {
			if total != surfaceTextCertificate.ParamSlots {
				return 0, fmt.Errorf(
					"%s: Surface Text call %q lowered %d argument slots, want %d",
					frontend.FormatPos(e.At),
					e.Name,
					total,
					surfaceTextCertificate.ParamSlots,
				)
			}
			callInstr.Name = runtimeabi.SurfaceTextPrivateCallSymbolV1
			callInstr.SurfaceTextIntrinsicV1 = ir.CloneSurfaceTextIntrinsicV1(
				surfaceTextCertificate,
			)
			callInstr.RequirementUses = ir.IRRequirementUsesMemoryV1 |
				ir.IRRequirementOwnerSurfaceTextV1
			if l.privacyContextBaseLocal < 0 {
				return 0, fmt.Errorf(
					"%s: Surface Text call %q has no authenticated privacy context",
					frontend.FormatPos(e.At),
					e.Name,
				)
			}
			callInstr.RequiresPrivacyContext = true
			callInstr.PrivacyContextBaseLocal = l.privacyContextBaseLocal
			callInstr.PrivacyContextDigest = callabi.PrivacyCallABIContractDigestV1
			ordinal, ok := l.surfaceTextTemplateOrdinalsV1[e]
			if !ok {
				return 0, fmt.Errorf(
					"%s: Surface Text call %q has no checked privacy template",
					frontend.FormatPos(e.At),
					e.Name,
				)
			}
			callInstr.HasPrivacyTemplateOrdinal = true
			callInstr.PrivacyTemplateOrdinal = ordinal
		}
		if guardedConsume {
			callInstr.HasGuardedConsumeTransportV2 = true
			callInstr.GuardedConsumeTransportV2 = guardedTransport
		}
		if summary, ok := l.ownedThrowSummaryForCallName(e.Name); ok &&
			sig.ThrowsType != "" &&
			abiReturnSlots == sig.ReturnSlots &&
			summary.errorSlot >= 0 {
			successSlots, errorSlots, compact, err := throwingLayout(
				sig.ReturnType,
				sig.ThrowsType,
				l.types,
			)
			if err != nil {
				return 0, err
			}
			if summary.errorSlot < errorSlots {
				ownedErrorSlot := summary.errorSlot
				if !compact {
					ownedErrorSlot += successSlots
				}
				if ownedErrorSlot >= 0 && ownedErrorSlot < sig.ReturnSlots-1 {
					callInstr.OwnsErrorSlot = true
					callInstr.OwnedErrorSlot = ownedErrorSlot
					callInstr.LayoutID = summary.layoutID
					callInstr.OwnershipDomain = summary.domain
					callInstr.ReleaseKind = summary.releaseKind
				}
			}
		} else if summary, ok := l.ownedReturnSummaryForCallName(e.Name); ok &&
			abiReturnSlots == sig.ReturnSlots &&
			summary.returnSlot >= 0 &&
			summary.returnSlot < sig.ReturnSlots {
			callInstr.OwnedReturnSlot = summary.returnSlot
			callInstr.OwnedReturnConditional = summary.conditional
			callInstr.LayoutID = summary.layoutID
			callInstr.OwnershipDomain = summary.domain
			callInstr.ReleaseKind = summary.releaseKind
		}
		l.emitWithLeafPlansV1(callInstr, leafPlans)
		if guardedConsume {
			guardedTransport.CallIndex = len(l.instrs) - 1
			l.instrs[guardedTransport.CallIndex].GuardedConsumeTransportV2 = guardedTransport
			proof := guardedTransport
			proof.Tokens = append([]ir.IRGuardedConsumeTokenV2(nil),
				guardedTransport.Tokens...)
			l.canonicalRelease.guardedCallTransports[len(l.instrs)-1] = proof
		}
		if err := l.normalizeLinuxX64ThrowCallResultV3(
			e,
			sig,
			physicalOwnerTokenABI,
		); err != nil {
			return 0, err
		}
		portableOwner := l.portableTodex && physicalOwnerTokenABI == nil &&
			hasProduceToken && l.capturePortableBufferResult(e, produceTokenLocal, abiReturnSlots)
		if !portableOwner {
			if err := l.captureLinuxX64CallResultOwnerTokenTo(
				e,
				physicalOwnerTokenABI,
				produceTokenLocal,
				hasProduceToken,
			); err != nil {
				return 0, err
			}
		}
		for _, arg := range spilled {
			for slot := 0; slot < arg.slots; slot++ {
				l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: 0, Pos: e.At})
				l.emit(ir.IRInstr{
					Kind:  ir.IRStoreLocal,
					Local: arg.base + slot,
					Pos:   e.At,
				})
			}
		}
		if hasProduceToken {
			binding, _, ok := l.canonicalRelease.bindingForRef(produceRef)
			if !ok {
				return 0, canonicalReleaseUnsupported(
					l.canonicalRelease.name,
					"call result binding",
				)
			}
			l.islandSliceOwnerTokens[binding.localName] = produceTokenLocal
		}
		if err := l.emitAggregateOverwriteDropsV1(e.At); err != nil {
			return 0, err
		}
		l.emitInoutWritebacks(writebacks, e.At)
		if err := l.emitInoutSliceOwnerWritebacks(e, sig, e.At); err != nil {
			return 0, err
		}
		for _, local := range consumedOwnedLocals {
			l.markMovedOwnedLocal(local, -1)
			l.forgetOwnedAllocCleanupLocal(local)
		}
		return sig.ReturnSlots, nil
	}
}
