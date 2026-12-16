package lower

import (
	"fmt"
	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/sema/semantics"
)

func (l *lowerer) lowerStmtPrepared(stmt frontend.Stmt) error {
	switch s := stmt.(type) {
	case *frontend.PrintStmt:
		slots, err := l.lowerExpr(s.Value)
		if err != nil {
			return err
		}
		if slots != 2 {
			return fmt.Errorf("%s: print expects str or []u8", frontend.FormatPos(s.At))
		}
		l.emit(ir.IRInstr{Kind: ir.IRWrite, Pos: s.At})
	case *frontend.FreeStmt:
		return fmt.Errorf(
			"%s: free(island) is no longer accepted; use drop(island)",
			frontend.FormatPos(s.At),
		)
	case *frontend.DropStmt:
		if id, ok := s.Value.(*frontend.IdentExpr); ok {
			if entry, ok := l.scopeDrop(id.Name); ok {
				return l.emitScopeDrop(entry, s.At)
			}
		}
		owner := s.OwnerPath
		if handled, err := l.emitClosureAggregateDropV10(s); handled {
			return err
		}
		if owner == "" {
			if ident, ok := s.Value.(*frontend.IdentExpr); ok {
				owner = ident.Name
			}
		}
		if owners, recorded := l.aggregateDropOwners[s]; recorded {
			if l.canonicalRelease == nil {
				return fmt.Errorf("%s: owned allocation drop requires canonical release "+
					"lowering; rebuild with --memory-runtime-v2", frontend.FormatPos(s.At))
			}
			return l.lowerWholeAggregateDrop(s, owners)
		}
		releaseRef, err := l.canonicalRelease.takeExplicitDrop(owner, s.At)
		if err != nil {
			return err
		}
		if releaseRef.PlanID != "" {
			binding, tokenLocal, ok := l.canonicalRelease.bindingForRef(releaseRef)
			if !ok {
				return canonicalReleaseUnsupported(
					l.canonicalRelease.name,
					"drop binding token local",
				)
			}
			if binding.storage == canonicalReleaseStorageAllocation {
				if len(binding.heapResultGuards) != 0 {
					return l.emitConditionalHeapDropV2(binding, releaseRef, tokenLocal, s.At)
				}
				// A drop written through an aggregate field names the field,
				// but the release plan is keyed by the local the field took
				// the allocation from. Both name one allocation, so load the
				// owner's slots: that is the pair the release validator and
				// the allocator token agree on.
				value := s.Value
				if owner != "" && owner != simpleExprPath(s.Value) {
					value = canonicalReleaseOwnerExprV1(owner, s.At)
				}
				var slots int
				if l.sumPayloadAliasOwnerV1(owner, binding) {
					// A pattern binder moved out of an enum or optional names
					// a payload leaf with no field-access spelling; the leaf's
					// storage is the binding's own slots.
					slots = l.emitLoadReleaseBindingSlotsV1(binding, s.At)
				} else if slots, err = l.lowerExpr(value); err != nil {
					return err
				}
				if slots != 2 {
					return fmt.Errorf(
						"%s: owned allocation drop expects slice (2 slots)",
						frontend.FormatPos(s.At),
					)
				}
				l.emit(ir.IRInstr{
					Kind:  ir.IRStoreLocal,
					Local: l.ensureDiscardLocal(),
					Pos:   s.At,
				})
				l.emit(l.canonicalAllocationReleaseInstr(
					ir.IRDropOwned,
					releaseRef,
					tokenLocal,
					s.At,
				))
				l.emit(l.canonicalAllocationReleaseInstr(
					ir.IRReleaseAllocation,
					releaseRef,
					tokenLocal,
					s.At,
				))
				return nil
			}
			if canonicalReleaseStorageIsRawV1(binding.storage) {
				if err := l.emitCanonicalRawReleaseDrop(
					binding,
					releaseRef,
					owner,
					s.At,
				); err != nil {
					return err
				}
				return nil
			}
			if binding.composite && owner != binding.localName &&
				l.canonicalRelease.aliases[owner] == binding.localName &&
				l.canonicalRelease.aliasLeaves[owner] != "" &&
				l.ownerPathCrossesSumV1(binding.localName+"."+
					l.canonicalRelease.aliasLeaves[owner]) {
				// A payload binder of a called enum or optional shares the
				// root's one guarded claim: the plan retires that root on
				// this path, so release every leaf its guards prove active.
				return l.emitCanonicalCompositeAllocationDrop(binding, releaseRef, s.At)
			}
		}
		// Everything below lowers a drop of an ISLAND. An explicit drop of an
		// owned allocation is only lowerable through a canonical release plan,
		// so when no plan is available the island path would report an
		// island-shaped error about a target that is not an island. Name the
		// real constraint instead.
		if releaseRef.PlanID == "" {
			if path, ok := l.ownedAllocationDropTargetPath(s.Value); ok {
				return fmt.Errorf(
					"%s: drop of owned allocation '%s' requires canonical"+
						" release lowering; rebuild with --memory-runtime-v2"+
						" (linux-x64)",
					frontend.FormatPos(s.At),
					path,
				)
			}
		}
		cleanupIndex, guarded := l.activeCleanupIslandIndex(s.OwnerPath)
		if guarded && releaseRef.PlanID != "" {
			return canonicalReleaseUnsupported(
				l.canonicalRelease.name,
				"guarded island drop",
			)
		}
		skipLabel := -1
		if guarded {
			skipLabel = l.newLabel()
			cleanup := l.cleanupIslands[cleanupIndex]
			l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: cleanup.liveLocal, Pos: s.At})
			l.emit(ir.IRInstr{Kind: ir.IRJmpIfZero, Label: skipLabel, Pos: s.At})
		}
		if err := l.emitClearIslandSliceLocalsForFreeExpr(s.Value, s.At); err != nil {
			return err
		}
		if binding, _, ok := l.canonicalRelease.bindingForRef(releaseRef); ok &&
			len(binding.islandGuards) != 0 {
			return l.emitConditionalIslandDropV2(binding, releaseRef, s.At)
		}
		slots, err := l.lowerExpr(s.Value)
		if err != nil {
			return err
		}
		if slots != 1 {
			return fmt.Errorf("%s: drop expects island (1 slot)", frontend.FormatPos(s.At))
		}
		if releaseRef.PlanID != "" {
			l.emit(canonicalIslandReleaseInstr(ir.IRDropOwned, releaseRef, s.At))
			l.emit(canonicalIslandReleaseInstr(ir.IRIslandFree, releaseRef, s.At))
		} else {
			l.emit(ir.IRInstr{Kind: ir.IRIslandFree, Pos: s.At})
		}
		if guarded {
			cleanup := l.cleanupIslands[cleanupIndex]
			l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: 0, Pos: s.At})
			l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: cleanup.liveLocal, Pos: s.At})
			l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: skipLabel, Pos: s.At})
		}
	case *frontend.ReturnStmt:
		transferOwner := ""
		if ident, ok := s.Value.(*frontend.IdentExpr); ok && !l.scalarReturnWithInoutTokens() {
			transferOwner = ident.Name
		}
		transferRef, err := l.canonicalRelease.takeTransfer(transferOwner, s.At)
		if err != nil {
			return err
		}
		transferTokenLocal := 0
		hasTransferToken := false
		// A payload binder returned out of an enum or optional is the leaf
		// it was lent; return that leaf's own slots and token.
		var payloadBinding *canonicalReleaseBinding
		if transferRef.PlanID != "" {
			binding, tokenLocal, ok := l.canonicalRelease.bindingForRef(transferRef)
			if !ok {
				return canonicalReleaseUnsupported(
					l.canonicalRelease.name,
					"return transfer binding",
				)
			}
			if binding.storage == canonicalReleaseStorageAllocation {
				transferTokenLocal = tokenLocal
				hasTransferToken = true
				if l.throwsType == "" && l.returnType == binding.binding.TypeName &&
					l.returnSlots == binding.slots &&
					l.sumPayloadAliasOwnerV1(transferOwner, binding) {
					payloadBinding = &binding
				}
			}
			if payload, token, proved := l.checkedSumPayloadReturnBindingV3(transferOwner, binding); proved {
				transferTokenLocal, hasTransferToken = token, true
				payloadBinding = &payload
			}
		}
		returnedOwnedLocal, hasReturnedOwnedLocal, err := l.returnedOwnedAllocLocal(s.Value)
		if err != nil {
			return err
		}
		if err := l.rejectInlineOwnedReturnValue(s.Value, s.At); err != nil {
			return err
		}
		if l.stagedTaskTarget.SlotCount > 4 {
			valueSlots, err := l.lowerExprAs(s.Value, l.returnType)
			if err != nil {
				return err
			}
			if valueSlots != 1 {
				return fmt.Errorf("%s: staged typed task return expects 1-slot value", frontend.FormatPos(s.At))
			}
			valueLocal := l.allocScratchSlots(1)
			l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: valueLocal, Pos: s.At})
			if err := l.emitStageTypedTaskFromLocals(
				valueLocal,
				-1,
				l.stagedTaskTarget.SlotCount,
				0,
				s.At,
			); err != nil {
				return err
			}
			l.moveScopeDrop(s.Value, s.At)
			if err := l.emitDeferredFramesSince(0, s.At); err != nil {
				return err
			}
			if err := l.emitCanonicalReleaseCleanup("return", s.At); err != nil {
				return err
			}
			l.emitCleanup(s.At)
			l.emitOwnedAllocCleanupExcept(s.At, returnedOwnedLocal, hasReturnedOwnedLocal)
			l.emitFunctionTempRegionReset(s.At)
			l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: 0, Pos: s.At})
			if transferRef.PlanID != "" {
				return canonicalReleaseUnsupported(
					l.canonicalRelease.name,
					"staged task return transfer",
				)
			}
			l.emit(ir.IRInstr{Kind: ir.IRReturn, Pos: s.At})
			return nil
		}
		slots := 0
		if closure, ok := s.Value.(*frontend.ClosureExpr); ok && l.returnType == "fnptr" {
			if l.returnSlots == semantics.CallableHandleSlotCount {
				slots = l.emitCallableHandleValue(l.closureSymbolName(closure), closure.Captures, closure.At)
			} else {
				slots = l.emitFunctionSymbolValue(
					l.closureSymbolName(closure),
					l.closureEnvLocals(closure.Captures),
					closure.At,
				)
			}
		} else if id, ok := s.Value.(*frontend.IdentExpr); ok && l.returnType == "fnptr" {
			if info, exists := l.locals[id.Name]; exists && info.FunctionValue != "" && len(
				info.FunctionCaptures,
			) > 0 {
				if l.returnSlots == semantics.CallableHandleSlotCount || info.FunctionHandleValue || len(
					l.closureEnvLocalsUnbounded(info.FunctionCaptures),
				) > semantics.FnPtrEnvSlotCount {
					slots = l.emitCallableHandleValue(info.FunctionValue, info.FunctionCaptures, s.At)
				} else {
					slots = l.emitFunctionSymbolValue(info.FunctionValue, l.capturedClosureEnvLocals(info), s.At)
				}
			}
		} else if target, ok := importedFunctionTargetFromExpr(s.Value, l.imports, l.funcs); ok {
			slots = l.emitFunctionSymbolValue(target, nil, s.At)
		}
		if slots == 0 && payloadBinding != nil {
			slots = l.emitLoadReleaseBindingSlotsV1(*payloadBinding, s.At)
		}
		if slots == 0 {
			stagedSlots, stagedOwnedLocal, handled, err := l.lowerPartialOwnedExitExpr(s.Value, l.returnType)
			if err != nil {
				return err
			}
			if handled {
				slots = stagedSlots
				if stagedOwnedLocal >= 0 {
					returnedOwnedLocal = stagedOwnedLocal
					hasReturnedOwnedLocal = true
				}
			} else {
				slots, err = l.lowerExprAs(s.Value, l.returnType)
				if err != nil {
					return err
				}
			}
		}
		expectedSlots := l.returnSlots
		if l.throwsType != "" {
			expectedSlots = l.throwSuccessSlots
		}
		if slots != expectedSlots {
			return fmt.Errorf("%s: return slot mismatch", frontend.FormatPos(s.At))
		}
		if l.throwsType != "" {
			transferTokenLocal, hasTransferToken, err =
				l.emitLinuxX64ThrowSuccessLayoutV3(
					s.Value,
					s.At,
					transferTokenLocal,
					hasTransferToken,
				)
			if err != nil {
				return err
			}
		}
		l.moveScopeDrop(s.Value, s.At)
		if err := l.emitResultDefers(s.At); err != nil {
			return err
		}
		if err := l.emitCanonicalReleaseCleanup("return", s.At); err != nil {
			return err
		}
		l.emitCleanup(s.At)
		l.emitOwnedAllocCleanupExcept(s.At, returnedOwnedLocal, hasReturnedOwnedLocal)
		if l.throwsType == "" {
			tokenExpr := s.Value
			if payloadBinding != nil {
				tokenExpr = nil
			}
			if err := l.emitLinuxX64ReturnOwnerToken(
				tokenExpr,
				s.At,
				transferTokenLocal,
				hasTransferToken,
			); err != nil {
				return err
			}
			l.emitInoutReturnSlots(s.At)
		}
		l.emitFunctionTempRegionReset(s.At)
		l.emitWithLeafPlansV1(ir.IRInstr{
			Kind:                ir.IRReturn,
			ReleaseTransferPlan: transferRef,
			OwnerTokenLocal:     transferTokenLocal,
			HasOwnerToken:       hasTransferToken,
			Pos:                 s.At,
		}, l.canonicalRelease.takeRemainingTransferLeafPlansV1(s.At))
	case *frontend.ThrowStmt:
		if l.throwsType == "" {
			return fmt.Errorf("%s: throw is only allowed in throwing functions", frontend.FormatPos(s.At))
		}
		transferOwner := ""
		if ident, ok := s.Value.(*frontend.IdentExpr); ok {
			transferOwner = ident.Name
		}
		transferRef, err := l.canonicalRelease.takeTransfer(transferOwner, s.At)
		if err != nil {
			return err
		}
		transferTokenLocal := 0
		hasTransferToken := false
		if transferRef.PlanID != "" {
			binding, tokenLocal, ok := l.canonicalRelease.bindingForRef(transferRef)
			if !ok {
				return canonicalReleaseUnsupported(
					l.canonicalRelease.name,
					"throw transfer binding",
				)
			}
			if binding.storage == canonicalReleaseStorageAllocation {
				transferTokenLocal = tokenLocal
				hasTransferToken = true
			}
		}
		thrownOwnedLocal, hasThrownOwnedLocal, err := l.thrownOwnedAllocLocal(s.Value)
		if err != nil {
			return err
		}
		if err := l.rejectInlineOwnedThrowValue(s.Value, s.At); err != nil {
			return err
		}
		if l.stagedTaskTarget.SlotCount > 4 {
			slots := 0
			stagedSlots, stagedOwnedLocal, handled, err := l.lowerPartialOwnedExitExpr(s.Value, l.throwsType)
			if err != nil {
				return err
			}
			if handled {
				slots = stagedSlots
				if stagedOwnedLocal >= 0 {
					thrownOwnedLocal = stagedOwnedLocal
					hasThrownOwnedLocal = true
				}
			} else {
				slots, err = l.lowerExprAs(s.Value, l.throwsType)
				if err != nil {
					return err
				}
			}
			if slots != l.throwErrorSlots {
				return fmt.Errorf("%s: throw slot mismatch", frontend.FormatPos(s.At))
			}
			errBase := l.allocScratchSlots(l.throwErrorSlots)
			for slot := l.throwErrorSlots - 1; slot >= 0; slot-- {
				l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: errBase + slot, Pos: s.At})
			}
			if err := l.emitStageTypedTaskFromLocals(
				-1,
				errBase,
				l.stagedTaskTarget.SlotCount,
				1,
				s.At,
			); err != nil {
				return err
			}
			l.moveScopeDrop(s.Value, s.At)
			if err := l.emitDeferredFramesSince(0, s.At); err != nil {
				return err
			}
			if err := l.emitCanonicalReleaseCleanup("throw", s.At); err != nil {
				return err
			}
			l.emitCleanup(s.At)
			l.emitOwnedAllocCleanupExcept(s.At, thrownOwnedLocal, hasThrownOwnedLocal)
			l.emitFunctionTempRegionReset(s.At)
			l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: 1, Pos: s.At})
			l.emit(ir.IRInstr{Kind: ir.IRReturn, Pos: s.At})
			return nil
		}
		slots := 0
		if !l.throwCompact && exprContainsTryExpr(s.Value) {
			stagedSlots, stagedOwnedLocal, handled, err := l.lowerPartialOwnedExitExpr(s.Value, l.throwsType)
			if err != nil {
				return err
			}
			if handled {
				slots = stagedSlots
				if stagedOwnedLocal >= 0 {
					thrownOwnedLocal = stagedOwnedLocal
					hasThrownOwnedLocal = true
				}
			} else {
				slots, err = l.lowerExprAs(s.Value, l.throwsType)
				if err != nil {
					return err
				}
			}
			if slots != l.throwErrorSlots {
				return fmt.Errorf("%s: throw slot mismatch", frontend.FormatPos(s.At))
			}
			errBase := l.allocScratchSlots(l.throwErrorSlots)
			for slot := l.throwErrorSlots - 1; slot >= 0; slot-- {
				l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: errBase + slot, Pos: s.At})
			}
			if err := l.emitLinuxX64ThrowErrorPrefixV3(s.At); err != nil {
				return err
			}
			for slot := 0; slot < l.throwErrorSlots; slot++ {
				l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: errBase + slot, Pos: s.At})
			}
		} else {
			if err := l.emitLinuxX64ThrowErrorPrefixV3(s.At); err != nil {
				return err
			}
			stagedSlots, stagedOwnedLocal, handled, err := l.lowerPartialOwnedExitExpr(s.Value, l.throwsType)
			if err != nil {
				return err
			}
			if handled {
				slots = stagedSlots
				if stagedOwnedLocal >= 0 {
					thrownOwnedLocal = stagedOwnedLocal
					hasThrownOwnedLocal = true
				}
			} else {
				slots, err = l.lowerExprAs(s.Value, l.throwsType)
				if err != nil {
					return err
				}
			}
		}
		if slots != l.throwErrorSlots {
			return fmt.Errorf("%s: throw slot mismatch", frontend.FormatPos(s.At))
		}
		if local, zero := l.lowerThrowingOwnedErrorPayloadFreeThrowV14(
			s.Value, hasTransferToken || transferRef.PlanID != "",
		); zero {
			transferTokenLocal, hasTransferToken = local, true
		}
		transferTokenLocal, hasTransferToken, err = l.emitLinuxX64ThrowErrorSuffixV3(
			s.Value,
			s.At,
			transferTokenLocal,
			hasTransferToken,
		)
		if err != nil {
			return err
		}
		l.moveScopeDrop(s.Value, s.At)
		if err := l.emitResultDefers(s.At); err != nil {
			return err
		}
		if err := l.emitCanonicalReleaseCleanup("throw", s.At); err != nil {
			return err
		}
		l.emitCleanup(s.At)
		l.emitOwnedAllocCleanupExcept(s.At, thrownOwnedLocal, hasThrownOwnedLocal)
		l.emitFunctionTempRegionReset(s.At)
		l.emitWithLeafPlansV1(ir.IRInstr{
			Kind:                ir.IRReturn,
			ReleaseTransferPlan: transferRef,
			OwnerTokenLocal:     transferTokenLocal,
			HasOwnerToken:       hasTransferToken,
			Pos:                 s.At,
		}, l.canonicalRelease.takeRemainingTransferLeafPlansV1(s.At))
	case *frontend.DeferStmt:
		if len(l.deferFrames) == 0 {
			return fmt.Errorf("%s: defer outside block", frontend.FormatPos(s.At))
		}
		conditional := false
		if l.canonicalRelease != nil {
			_, conditional = l.canonicalRelease.conditionalDeferSourcesV1[releaseSource(s.At)]
		}
		if !conditional && (l.deferredReleaseReplayV2() || !l.isDirectDeferredOwnedDropBodyV1(s.Body)) {
			frameIndex := len(l.deferFrames) - 1
			l.deferFrames[frameIndex].bodies = append(l.deferFrames[frameIndex].bodies, s.Body)
		}
	case *frontend.BreakStmt:
		loop, ok := l.currentLoop()
		if !ok {
			return fmt.Errorf("%s: break outside loop", frontend.FormatPos(s.At))
		}
		if err := l.emitDeferredFramesSince(loop.deferDepth, s.At); err != nil {
			return err
		}
		if err := l.emitCanonicalReleaseCleanup("break", s.At); err != nil {
			return err
		}
		l.emitCleanupSince(loop.cleanupDepth, s.At)
		l.emitOwnedAllocCleanupFromScope(loop.ownedScopeDepth, s.At)
		l.emit(ir.IRInstr{Kind: ir.IRJmp, Label: loop.breakLabel, Pos: s.At})
	case *frontend.ContinueStmt:
		loop, ok := l.currentLoop()
		if !ok {
			return fmt.Errorf("%s: continue outside loop", frontend.FormatPos(s.At))
		}
		if err := l.emitDeferredFramesSince(loop.deferDepth, s.At); err != nil {
			return err
		}
		if err := l.emitCanonicalReleaseCleanup("continue", s.At); err != nil {
			return err
		}
		l.emitCleanupSince(loop.cleanupDepth, s.At)
		l.emitOwnedAllocCleanupFromScope(loop.ownedScopeDepth, s.At)
		label := loop.continueLabel
		if thread := l.collectionContinue; thread != nil && thread.cont == s {
			if len(thread.repeat) != 0 {
				l.emitRotatedCollectionLatch(thread)
				return nil
			}
			if thread.fastLatch >= 0 {
				label = thread.fastLatch
			}
		}
		l.emit(ir.IRInstr{Kind: ir.IRJmp, Label: label, Pos: s.At})
	case *frontend.IslandStmt:
		if l.canonicalRelease != nil {
			return canonicalReleaseUnsupported(
				l.canonicalRelease.name,
				"scoped island",
			)
		}
		slots, err := l.lowerExpr(s.Size)
		if err != nil {
			return err
		}
		if slots != 1 {
			return fmt.Errorf("%s: island size must be i32", frontend.FormatPos(s.At))
		}
		birth, err := l.islandCapabilityBirthV2(ir.IRReleasePlanRefV1{}, s.At)
		if err != nil {
			return err
		}
		l.emit(birth)
		info, ok := l.locals[s.Name]
		if !ok {
			return fmt.Errorf("unknown local '%s'", s.Name)
		}
		if info.SlotCount != 1 {
			return fmt.Errorf("%s: island slot mismatch", frontend.FormatPos(s.At))
		}
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: info.Base, Pos: s.At})
		liveLocal := -1
		if stmtsContainExplicitIslandFinalizer(s.Body) {
			liveLocal = l.allocScratchSlots(1)
			l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: 1, Pos: s.At})
			l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: liveLocal, Pos: s.At})
		}
		l.cleanupIslands = append(l.cleanupIslands, islandCleanup{
			base:      info.Base,
			liveLocal: liveLocal,
			ownerPath: s.Name,
		})
		l.cleanupIslandSliceLocals = append(
			l.cleanupIslandSliceLocals,
			islandScopedSliceLocalNames(
				s.Body,
			),
		)
		if err := l.lowerBlock(s.Body, s.At); err != nil {
			return err
		}
		cleanupIndex := len(l.cleanupIslands) - 1
		l.emitCleanupIslandAtIndex(cleanupIndex, s.At)
		l.cleanupIslands = l.cleanupIslands[:cleanupIndex]
		l.cleanupIslandSliceLocals = l.cleanupIslandSliceLocals[:len(l.cleanupIslandSliceLocals)-1]
	case *frontend.LetStmt:
		if l.locals[s.Name].ScopedClosure {
			return nil
		}
		if handled, err := l.emitCollectionEnumLocalV7(s); handled {
			return err
		}
		if handled, err := l.emitGlobalOwnedImageStringLetV12(s); handled {
			return err
		}
		if handled, err := l.emitOptionalRootLetV2(s); handled {
			return err
		}
		info, ok := l.locals[s.Name]
		if !ok {
			return fmt.Errorf("unknown local '%s'", s.Name)
		}
		if err := l.rejectLocalStagedOwnedEnumPayloadValue(s.Value, info.TypeName, s.At); err != nil {
			return err
		}
		if record := l.scalarRecordLets[s]; record != nil {
			return l.lowerScalarRecordLet(s.At, info, record)
		}
		slots := 0
		if info.FunctionTypeValue {
			if _, ok := s.Value.(*frontend.ClosureExpr); ok && info.FunctionValue != "" {
				if info.FunctionHandleValue {
					closure := s.Value.(*frontend.ClosureExpr)
					slots = l.emitCallableHandleValue(info.FunctionValue, closure.Captures, s.At)
				} else {
					slots = l.emitFunctionSymbolValue(info.FunctionValue, l.capturedClosureEnvLocals(info), s.At)
				}
			} else if id, ok := s.Value.(*frontend.IdentExpr); ok && info.FunctionValue != "" {
				if source, ok := l.locals[id.Name]; ok && source.FunctionTypeValue {
					for slot := 0; slot < source.SlotCount; slot++ {
						l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: source.Base + slot, Pos: s.At})
					}
					slots = source.SlotCount
				} else if source, ok := l.locals[id.Name]; ok &&
					!source.FunctionTypeValue &&
					source.FunctionValue !=
						"" &&
					(source.FunctionHandleValue ||
						len(

							l.closureEnvLocalsUnbounded(source.FunctionCaptures),
						) > semantics.FnPtrEnvSlotCount) {
					slots = l.emitCallableHandleValue(source.FunctionValue, source.FunctionCaptures, s.At)
				} else if len(info.FunctionCaptures) > 0 {
					slots = l.emitFunctionSymbolValue(info.FunctionValue, l.capturedClosureEnvLocals(info), s.At)
				} else {
					slots = l.emitFunctionSymbolValue(info.FunctionValue, nil, s.At)
				}
			} else if _, ok := functionTypedGlobalFieldTargetFromExpr(
				s.Value,
				l.globals,
			); ok && info.FunctionValue != "" {
				slots = l.emitFunctionSymbolValue(info.FunctionValue, nil, s.At)
			}
		} else if len(info.FunctionFields) > 0 {
			if call, ok := s.Value.(*frontend.CallExpr); ok {
				var handled bool
				var err error
				slots, handled, err = l.lowerStructConstructorCall(call, info.FunctionFields)
				if err != nil {
					return err
				}
				if !handled {
					slots = 0
				}
			} else if lit, ok := s.Value.(*frontend.StructLitExpr); ok {
				var err error
				slots, err = l.lowerStructLiteralExpr(lit, info.FunctionFields)
				if err != nil {
					return err
				}
			}
		} else if len(info.EnumPayloadFunctions) > 0 {
			if call, ok := s.Value.(*frontend.CallExpr); ok {
				var handled bool
				var err error
				slots, handled, err = l.lowerEnumCaseConstructorCall(call, info.EnumPayloadFunctions)
				if err != nil {
					return err
				}
				if !handled {
					slots = 0
				}
			}
		}
		if slots == 0 {
			var lowered bool
			var err error
			lowered, slots, err = l.lowerUnusedCopyLet(s.Name, info, s.Value, s.At)
			if err != nil {
				return err
			}
			if !lowered {
				lowered, slots, err = l.lowerScalarReplacementLet(s.Name, info, s.Value, s.At)
				if err != nil {
					return err
				}
				if !lowered {
					lowered, slots, err = l.lowerFunctionTempRegionCopyLet(s.Name, info, s.Value, s.At)
					if err != nil {
						return err
					}
					if !lowered {
						lowered, slots, err = l.lowerExplicitIslandAllocationLet(s.Name, info, s.Value, s.At)
						if err != nil {
							return err
						}
						if !lowered {
							lowered, slots, err = l.lowerStackCopyLet(s.Name, info, s.Value, s.At)
							if err != nil {
								return err
							}
							if !lowered {
								lowered, slots, err = l.lowerStackAllocationLet(s.Name, info, s.Value, s.At)
								if err != nil {
									return err
								}
								if !lowered {
									slots, err = l.lowerExprAs(s.Value, info.TypeName)
									if err != nil {
										return err
									}
								}
							}
						}
					}
				}
			}
		}
		if slots != info.SlotCount {
			return fmt.Errorf("%s: slot mismatch for '%s'", frontend.FormatPos(s.At), s.Name)
		}
		if err := l.emitAggregateLeafMovesV1(s.At); err != nil {
			return err
		}
		for i := info.SlotCount - 1; i >= 0; i-- {
			l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: info.Base + i, Pos: s.At})
		}
		l.clearMovedOwnedLocalRange(info.Base, info.SlotCount)
		l.rememberOwnedLocalScopeDepth(info)
		l.rememberOwnedAllocCleanupForLet(s.Name, info, s.Value)
		l.rememberNonOwnedEnumLocalTag(info, s.Value)
		l.rememberRangeMetadataForLocal(s.Name, s.Value)
		if err := l.rememberIslandSliceLocalForLet(s.Name, info, s.Value); err != nil {
			return err
		}
		l.rememberIslandLocalAliasForLet(s.Name, info, s.Value)
		l.rememberRawPtrMetadataForLocalValue(info, s.Value)
	case *frontend.AssignStmt:
		if lowered, err := l.lowerActorStateAssignmentV2(s.Target, s.Value, s.At); lowered || err != nil {
			return err
		}
		if lowered, err := l.lowerCStaticStore(s); lowered || err != nil {
			return err
		}
		if idx, ok := s.Target.(*frontend.IndexExpr); ok {
			if name, err := l.inferExprType(idx.Base); err == nil {
				if info := l.types[name]; info != nil && info.Vector {
					return l.lowerVectorIndexStore(idx, s.Value, info)
				}
			}
			if handled, err := l.lowerColumnarStore(s, idx); handled {
				return err
			}
			if lowered, err := l.lowerCollectionIndexStoreV1(s, idx); lowered || err != nil {
				return err
			}
			if err := l.rejectOwnedIndexStoreValue(s.Value, s.At); err != nil {
				return err
			}
			if lowered, err := l.lowerScalarIndexStore(idx, s.Value, s.At); lowered || err != nil {
				return err
			}
			elemType, err := l.indexElemType(idx.Base)
			if err != nil {
				return err
			}
			baseSlots, err := l.lowerExpr(idx.Base)
			if err != nil {
				return err
			}
			if baseSlots != 2 {
				return fmt.Errorf("%s: index base slot mismatch", frontend.FormatPos(idx.At))
			}
			idxSlots, err := l.lowerExpr(idx.Index)
			if err != nil {
				return err
			}
			if idxSlots != 1 {
				return fmt.Errorf("%s: index must be i32", frontend.FormatPos(idx.At))
			}
			valSlots, err := l.lowerExprAs(s.Value, elemType)
			if err != nil {
				return err
			}
			if storage := l.typedIndexStorage(idx.Base, elemType); storage != "" {
				if valSlots != l.types[storage].SlotCount {
					return fmt.Errorf("%s: index value does not match the record", frontend.FormatPos(s.At))
				}
				value := l.saveStorageValue(storage, valSlots, s.At)
				address, err := l.typedIndexAddress(storage, s.At)
				if err != nil {
					return err
				}
				return l.storeToRaw(storage, address, 0, value, s.At)
			}
			if valSlots != 1 {
				return fmt.Errorf("%s: index assignment expects single-slot value", frontend.FormatPos(s.At))
			}
			targetKind, ok := lowerIndexStoreKind(elemType, l.types)
			if !ok {
				return lowerUnsupportedError(s.At, "unsupported index element type '%s'", elemType)
			}
			store := ir.IRInstr{Kind: targetKind, Pos: s.At}
			if proofID, ok := l.activeWhileProofForIndex(idx, true); ok {
				store.ProofID = proofID
			}
			l.emit(store)
			return nil
		}
		if id, ok := s.Target.(*frontend.IdentExpr); ok {
			if g, ok := l.globals[id.Name]; ok {
				if err := l.rejectLocalStagedOwnedEnumPayloadValue(s.Value, g.TypeName, s.At); err != nil {
					return err
				}
				transferredOwnedLocal, hasTransferredOwnedLocal := l.ownedAllocCleanupLocalForExpr(s.Value)
				literalCleanup, literalDestSlot, hasLiteralCleanup := l.ownedAllocCleanupForStructLiteralField(
					s.Value,
					g.TypeName,
				)
				var slots int
				var err error
				if g.FunctionTypeValue {
					slots, err = l.lowerFunctionTypedLocalAssignmentValue(s.Value, semantics.LocalInfo{
						SlotCount:         gSlotCount(g.TypeName, l.types),
						TypeName:          g.TypeName,
						FunctionTypeValue: true,
					}, s.At)
				} else {
					slots, err = l.lowerExprAs(s.Value, g.TypeName)
				}
				if err != nil {
					return err
				}
				slotCount := gSlotCount(g.TypeName, l.types)
				if slots != slotCount {
					return fmt.Errorf("%s: slot mismatch for assignment", frontend.FormatPos(s.At))
				}
				for i := slotCount - 1; i >= 0; i-- {
					l.emit(ir.IRInstr{Kind: ir.IRStoreGlobal, Local: g.DataIndex + i, Pos: s.At})
				}
				if hasTransferredOwnedLocal {
					l.markMovedOwnedLocal(transferredOwnedLocal, -1)
					l.forgetOwnedAllocCleanupLocal(transferredOwnedLocal)
				} else if hasLiteralCleanup && literalCleanup.local >= 0 &&
					literalDestSlot >= 0 && literalDestSlot < slotCount {
					l.markMovedOwnedLocal(literalCleanup.local, -1)
					l.forgetOwnedAllocCleanupLocal(literalCleanup.local)
				}
				return nil
			}
			if info, ok := l.locals[id.Name]; ok && info.FunctionTypeValue {
				slots, err := l.lowerFunctionTypedLocalAssignmentValue(s.Value, info, s.At)
				if err != nil {
					return err
				}
				if slots != info.SlotCount {
					return fmt.Errorf("%s: slot mismatch for assignment", frontend.FormatPos(s.At))
				}
				for i := info.SlotCount - 1; i >= 0; i-- {
					l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: info.Base + i, Pos: s.At})
				}
				return nil
			}
		} else if targetName := functionTypedFieldNameFromExpr(s.Target); targetName != "" {
			if _, ok, _ := resolveFunctionFieldName(targetName, l.locals); ok {
				target, err := l.resolveLValue(s.Target)
				if err != nil {
					return err
				}
				slots, err := l.lowerFunctionTypedLocalAssignmentValue(
					s.Value,
					semantics.LocalInfo{
						SlotCount:         target.SlotCount,
						TypeName:          target.TypeName,
						FunctionTypeValue: true,
					},
					s.At,
				)
				if err != nil {
					return err
				}
				if slots != target.SlotCount {
					return fmt.Errorf("%s: slot mismatch for assignment", frontend.FormatPos(s.At))
				}
				storeKind := ir.IRStoreLocal
				if target.Global {
					storeKind = ir.IRStoreGlobal
				}
				for i := target.SlotCount - 1; i >= 0; i-- {
					l.emit(ir.IRInstr{Kind: storeKind, Local: target.Base + i, Pos: s.At})
				}
				return nil
			}
		}
		target, err := l.resolveLValue(s.Target)
		if err != nil {
			return err
		}
		// The checked bare loop releases its old capability before the target store.
		if handled, err := l.emitLiteralIslandLoopAssignmentV2(s, target); handled || err != nil {
			return err
		}
		if handled, err := l.emitIslandFieldReplacementV2(s, target); err != nil {
			return err
		} else if handled {
			return nil
		}
		if handled, err := l.emitIslandTryReplacementV2(s, target); err != nil {
			return err
		} else if handled {
			return nil
		}
		if handled, err := l.emitNestedIslandActiveOverwriteV2(s, target); err != nil {
			return err
		} else if handled {
			return nil
		}
		if handled, err := l.emitGlobalOwnedImageStringReplacementV12(s, target); handled {
			return err
		}
		if handled, err := l.emitOptionalRootReplacementV2(s); handled {
			return err
		}
		if handled, err := l.emitHeapEnumFrameReplacementV10c(s); handled {
			return err
		}
		assignmentOwner := ""
		if path, ok := islandLocalPath(s.Target); ok && !target.Global {
			assignmentOwner = path
		}
		assignmentSourceOwner := ""
		if path, ok := islandLocalPath(s.Value); ok {
			assignmentSourceOwner = path
		}
		assignmentRelease, err := l.canonicalRelease.takeAssignmentRelease(
			assignmentOwner,
			assignmentSourceOwner,
			s.At,
		)
		if err != nil {
			return err
		}
		if assignmentRelease.produceRef.PlanID != "" &&
			(assignmentRelease.bindingLocal != target.Base || target.SlotCount != 2) {
			return canonicalReleaseUnsupported(
				l.canonicalRelease.name,
				"assignment release target",
			)
		}
		if err := l.rejectLocalStagedOwnedEnumPayloadValue(s.Value, target.TypeName, s.At); err != nil {
			return err
		}
		transferredCleanup,
			transferredTarget,
			hasTransferredCleanup := l.ownedAllocCleanupForExprWithTarget(

			s.Value,
		)
		literalCleanup, literalDestSlot, hasLiteralCleanup := l.ownedAllocCleanupForStructLiteralField(
			s.Value,
			target.TypeName,
		)
		targetCleanup, hasTargetCleanup := l.ownedAllocCleanupForAssignedTarget(target)
		slots, err := l.lowerExprAs(s.Value, target.TypeName)
		if err != nil {
			return err
		}
		if slots != target.SlotCount {
			return fmt.Errorf("%s: slot mismatch for assignment", frontend.FormatPos(s.At))
		}
		if err := l.replaceScopeDrop(s.Target, s.Value, target.TypeName, slots, s.At); err != nil {
			return err
		}
		if assignmentRelease.produceRef.PlanID == "" {
			if err := l.emitAggregateLeafMovesV1(s.At); err != nil {
				return err
			}
			if assignmentRelease.collectionOverwriteDropsV9 {
				if err := l.emitAggregateOverwriteDropsV1(s.At); err != nil {
					return err
				}
			} else if err := l.emitOwnerLeafDropsV1(assignmentOwner, s.At); err != nil {
				return err
			}
			if assignmentRelease.closureOverwriteDropsV10 {
				if err := l.emitAggregateOverwriteDropsV1(s.At); err != nil {
					return err
				}
			}
		}
		if assignmentRelease.produceRef.PlanID != "" && !assignmentRelease.reinitAfterMoveV16 {
			skip, guarded, err := l.beginGlobalOwnedImageStringReleaseV12(
				assignmentRelease.dropRef, assignmentRelease.dropTokenLocal, s.At,
			)
			if err != nil {
				return err
			}
			l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: target.Base, Pos: s.At})
			l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: target.Base + 1, Pos: s.At})
			l.emit(ir.IRInstr{
				Kind:  ir.IRStoreLocal,
				Local: l.ensureDiscardLocal(),
				Pos:   s.At,
			})
			l.emit(l.canonicalAllocationReleaseInstr(
				ir.IRDropOwned,
				assignmentRelease.dropRef,
				assignmentRelease.dropTokenLocal,
				s.At,
			))
			l.emit(l.canonicalAllocationReleaseInstr(
				ir.IRReleaseAllocation,
				assignmentRelease.dropRef,
				assignmentRelease.dropTokenLocal,
				s.At,
			))
			l.endGlobalOwnedImageStringReleaseV12(skip, guarded, s.At)
		}
		if assignmentRelease.produceRef.PlanID != "" {
			l.emit(ir.IRInstr{
				Kind:                ir.IRLoadLocal,
				Local:               assignmentRelease.transferTokenLocal,
				ReleaseTransferPlan: assignmentRelease.transferRef,
				OwnerTokenLocal:     assignmentRelease.transferTokenLocal,
				HasOwnerToken:       true,
				Pos:                 s.At,
			})
			l.emit(ir.IRInstr{
				Kind:               ir.IRStoreLocal,
				Local:              assignmentRelease.produceTokenLocal,
				ReleaseProducePlan: assignmentRelease.produceRef,
				OwnerTokenLocal:    assignmentRelease.produceTokenLocal,
				HasOwnerToken:      true,
				Pos:                s.At,
			})
			l.islandSliceOwnerTokens[assignmentOwner] =
				assignmentRelease.produceTokenLocal
			if call, ok := s.Value.(*frontend.CallExpr); ok {
				l.callResultOwnerTokens[call] = assignmentRelease.produceTokenLocal
			}
		}
		if hasTargetCleanup &&
			(!hasTransferredCleanup ||
				transferredCleanup.local !=
					targetCleanup.local) {
			l.emitOwnedAllocCleanupFor(targetCleanup, s.At)
			l.forgetOwnedAllocCleanupLocal(targetCleanup.local)
		}
		storeKind := ir.IRStoreLocal
		if target.Global {
			storeKind = ir.IRStoreGlobal
		}
		for i := target.SlotCount - 1; i >= 0; i-- {
			l.emit(ir.IRInstr{Kind: storeKind, Local: target.Base + i, Pos: s.At})
		}
		if target.Global && hasTransferredCleanup {
			if _, ok := ownedAllocCleanupTransferLocal(
				transferredCleanup,
				transferredTarget,
				target.Base,
				target.SlotCount,
			); ok {
				l.markMovedOwnedLocal(transferredCleanup.local, -1)
				l.forgetOwnedAllocCleanupLocal(transferredCleanup.local)
			}
		} else if target.Global && hasLiteralCleanup && literalCleanup.local >= 0 &&
			literalDestSlot >= 0 && literalDestSlot < target.SlotCount {
			l.markMovedOwnedLocal(literalCleanup.local, -1)
			l.forgetOwnedAllocCleanupLocal(literalCleanup.local)
		} else if !target.Global && hasTransferredCleanup {
			if destLocal, ok := ownedAllocCleanupTransferLocal(
				transferredCleanup,
				transferredTarget,
				target.Base,
				target.SlotCount,
			); ok {
				l.clearMovedOwnedLocalRange(target.Base, target.SlotCount)
				l.transferOwnedAllocCleanupToLocal(transferredCleanup, destLocal)
			}
		} else if !target.Global {
			l.clearMovedOwnedLocalRange(target.Base, target.SlotCount)
			l.rememberOwnedAllocCleanupForAssignedLocal(target, s.Value)
			l.rememberNonOwnedEnumLocalTag(
				semantics.LocalInfo{
					Base:      target.Base,
					SlotCount: target.SlotCount,
					TypeName:  target.TypeName,
				},
				s.Value,
			)
		}
		if !target.Global {
			if id, ok := s.Target.(*frontend.IdentExpr); ok {
				if info, ok := l.locals[id.Name]; ok && info.Base == target.Base {
					l.rememberRawPtrMetadataForLocalValue(info, s.Value)
				}
			}
		}
		if !target.Global {
			if id, ok := s.Target.(*frontend.IdentExpr); ok {
				delete(l.islandSliceLocals, id.Name)
				delete(l.islandLocalAliases, id.Name)
				delete(l.scalarSlices, id.Name)
				l.rememberRangeMetadataForLocal(id.Name, s.Value)
				if info, ok := l.locals[id.Name]; ok && info.Base == target.Base {
					var err error
					if assignmentRelease.produceRef.PlanID != "" {
						err = l.rememberCanonicalAssignedSliceLocal(
							id.Name,
							info,
							s.Value,
						)
					} else {
						err = l.rememberIslandSliceLocalForLet(
							id.Name,
							info,
							s.Value,
						)
					}
					if err != nil {
						return err
					}
					l.rememberIslandLocalAliasForLet(id.Name, info, s.Value)
				}
				l.invalidateWhileRangeProofForLocal(id.Name)
			} else if path, ok := islandLocalPath(s.Target); ok {
				l.clearIslandSliceLocalTree(path, s.At)
				if err := l.bindIslandSliceLocalTree(
					path,
					target.TypeName,
					s.Value,
				); err != nil {
					return err
				}
			}
		}
	case *frontend.IfStmt:
		if enabled, ok := l.surfaceInspectorCompileTimeCondition(s.Cond); ok {
			if enabled {
				return l.lowerBlock(s.Then, s.At)
			}
			return l.lowerBlock(s.Else, s.At)
		}
		elseLabel := l.newLabel()
		endLabel := -1
		cleanupElse := l.canonicalRelease != nil &&
			len(l.canonicalRelease.cleanupBySource["if_else@"+releaseSource(s.At)]) != 0
		if len(s.Else) > 0 || cleanupElse {
			endLabel = l.newLabel()
		}
		proof, hasProof := l.ifRangeProof(s)
		guard := len(l.instrs)
		if err := l.lowerCondition(s.Cond, elseLabel, s.At); err != nil {
			return err
		}
		l.emitCollectionContinueThread(s, guard, elseLabel, hasProof)
		branchState := l.snapshotRangeMetadata()
		ownedBranchState := l.snapshotOwnedAllocBranchState()
		if hasProof {
			l.pushWhileRangeProof(proof)
		}
		if err := l.lowerBlock(s.Then, s.At); err != nil {
			if hasProof {
				l.popWhileRangeProof()
			}
			return err
		}
		if hasProof {
			l.popWhileRangeProof()
		}
		if err := l.emitCanonicalReleaseCleanup("if_then", s.At); err != nil {
			return err
		}
		thenState := l.snapshotRangeMetadata()
		thenOwnedState := l.snapshotOwnedAllocBranchState()
		elseState := branchState
		elseOwnedState := ownedBranchState
		if endLabel >= 0 {
			l.emit(ir.IRInstr{Kind: ir.IRJmp, Label: endLabel, Pos: s.At})
		}
		l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: elseLabel, Pos: s.At})
		if len(s.Else) > 0 || cleanupElse {
			l.restoreRangeMetadata(branchState)
			l.restoreOwnedAllocBranchState(ownedBranchState)
			if err := l.lowerBlock(s.Else, s.At); err != nil {
				return err
			}
			if err := l.emitCanonicalReleaseCleanup("if_else", s.At); err != nil {
				return err
			}
			elseState = l.snapshotRangeMetadata()
			elseOwnedState = l.snapshotOwnedAllocBranchState()
			l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: endLabel, Pos: s.At})
		}
		l.mergeRangeMetadata(thenState, elseState)
		l.mergeOwnedAllocBranchState(thenOwnedState, elseOwnedState)
	case *frontend.IfLetStmt:
		if handled, err := l.lowerGuardedConsumedViewIfLetV3(s); handled || err != nil {
			return err
		}
		if handled, err := l.lowerGuardedConsumedViewIfLetV2(s); handled || err != nil {
			return err
		}
		valueInfo, ok := l.locals[s.ValueLocal]
		if !ok {
			return fmt.Errorf("%s: unknown if-let value local", frontend.FormatPos(s.At))
		}
		slots, err := l.lowerExpr(s.Value)
		if err != nil {
			return err
		}
		if slots != valueInfo.SlotCount {
			return fmt.Errorf("%s: if-let value slot mismatch", frontend.FormatPos(s.At))
		}
		for i := valueInfo.SlotCount - 1; i >= 0; i-- {
			l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: valueInfo.Base + i, Pos: s.At})
		}
		l.rememberRawPtrMetadataForLocalValue(valueInfo, s.Value)
		if handled, err := l.rememberCheckedSingleOptionalPayloadV3(s, valueInfo); err != nil {
			return err
		} else if !handled {
			if err := l.rememberIslandSliceLocalForLet(
				s.ValueLocal,
				valueInfo,
				s.Value,
			); err != nil {
				return err
			}
		}
		elseLabel := l.newLabel()
		endLabel := -1
		if len(s.Else) > 0 {
			endLabel = l.newLabel()
		}
		if s.Pattern == nil {
			bindInfo, ok := l.locals[s.Name]
			if !ok {
				return fmt.Errorf("%s: unknown if-let local '%s'", frontend.FormatPos(s.At), s.Name)
			}
			l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: valueInfo.Base + bindInfo.SlotCount, Pos: s.At})
			l.emit(ir.IRInstr{Kind: ir.IRJmpIfZero, Label: elseLabel, Pos: s.At})
			for i := 0; i < bindInfo.SlotCount; i++ {
				l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: valueInfo.Base + i, Pos: s.At})
			}
			for i := bindInfo.SlotCount - 1; i >= 0; i-- {
				l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: bindInfo.Base + i, Pos: s.At})
			}
			l.copyRawPtrMetadataRange(bindInfo.Base, valueInfo.Base, bindInfo.SlotCount)
		} else {
			if err := l.emitIfLetPatternCheck(s.Pattern, valueInfo, elseLabel, s.At); err != nil {
				return err
			}
			if err := l.emitIfLetPatternBindings(s.Pattern, valueInfo); err != nil {
				return err
			}
		}
		if err := l.bindPatternIslandSliceLocalTrees(
			s.Pattern,
			s.Name,
			s.ValueLocal,
			valueInfo.TypeName,
			s.At,
		); err != nil {
			return err
		}
		if err := l.lowerBlock(s.Then, s.At); err != nil {
			return err
		}
		if len(s.Else) > 0 {
			l.emit(ir.IRInstr{Kind: ir.IRJmp, Label: endLabel, Pos: s.At})
		}
		l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: elseLabel, Pos: s.At})
		if len(s.Else) > 0 {
			if err := l.lowerBlock(s.Else, s.At); err != nil {
				return err
			}
			l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: endLabel, Pos: s.At})
		}
	case *frontend.WhileStmt:
		if err := l.emitSpecializedWhilePrefix(s); err != nil {
			return err
		}
		header := len(l.instrs)
		startLabel := l.newLabel()
		endLabel := l.newLabel()
		proof, hasProof := l.whileRangeProof(s)
		l.pushLoop(startLabel, endLabel)
		l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: startLabel, Pos: s.At})
		check := len(l.instrs)
		if err := l.lowerCondition(s.Cond, endLabel, s.At); err != nil {
			l.popLoop()
			return err
		}
		thread := false
		var repeat []ir.IRInstr
		if l.loopPrefixSpecialization && l.directBranchLowering && !l.inWhilePrefix && !hasProof {
			thread = l.repeatsTailLoopGuard(s)
			repeat = replayIntegerCondition(l.instrs[check:], !thread)
			if repeat != nil {
				body := l.newLabel()
				repeat[len(repeat)-1].Label = body
				l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: body, Pos: s.At})
			}
		}
		if hasProof {
			l.pushWhileRangeProof(proof)
		}
		if err := l.lowerBlock(s.Body, s.At); err != nil {
			if hasProof {
				l.popWhileRangeProof()
			}
			l.popLoop()
			return err
		}
		if hasProof {
			l.popWhileRangeProof()
			l.zeroLocals[proof.indexName] = false
		}
		if thread && repeat != nil {
			threadRepeatedLoopGuard(l.instrs[check:], endLabel)
		}
		if repeat == nil {
			l.emit(ir.IRInstr{Kind: ir.IRJmp, Label: startLabel, Pos: s.At})
		} else {
			for _, instr := range repeat {
				l.emit(instr)
			}
		}
		if !l.inWhilePrefix || !l.unrollConstantPrefixLoop(header, s.At) {
			l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: endLabel, Pos: s.At})
		}
		l.popLoop()
	case *frontend.ForRangeStmt:
		loopInfo, ok := l.locals[s.Name]
		if !ok {
			return fmt.Errorf("%s: unknown for local '%s'", frontend.FormatPos(s.At), s.Name)
		}
		endInfo, ok := l.locals[s.EndLocal]
		if !ok {
			return fmt.Errorf("%s: unknown for end local", frontend.FormatPos(s.At))
		}
		if s.Iterable != nil {
			iterInfo, ok := l.locals[s.IterableLocal]
			if !ok {
				return fmt.Errorf("%s: unknown for iterable local", frontend.FormatPos(s.At))
			}
			if iterInfo.TypeName == frontend.IntRangeType {
				return l.lowerRangeValueLoop(s, iterInfo, loopInfo, endInfo)
			}
			indexInfo, ok := l.locals[s.IndexLocal]
			if !ok {
				return fmt.Errorf("%s: unknown for index local", frontend.FormatPos(s.At))
			}
			iterSlots, err := l.lowerExpr(s.Iterable)
			if err != nil {
				return err
			}
			if iterSlots != iterInfo.SlotCount || iterInfo.SlotCount != 2 {
				return fmt.Errorf("%s: for collection iterable slot mismatch", frontend.FormatPos(s.At))
			}
			for i := iterInfo.SlotCount - 1; i >= 0; i-- {
				l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: iterInfo.Base + i, Pos: s.At})
			}
			proved := l.collectionIterableProofAllowed(s.Iterable)
			loadKind, ok := lowerIndexLoadKind(loopInfo.TypeName, l.types)
			l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: 0, Pos: s.At})
			l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: indexInfo.Base, Pos: s.At})
			l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: iterInfo.Base + 1, Pos: s.At})
			l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: endInfo.Base, Pos: s.At})
			startLabel := l.newLabel()
			continueLabel := l.newLabel()
			endLabel := l.newLabel()
			bodyLabel := l.rotatedCollectionBody(s, proved && ok)
			l.pushLoop(continueLabel, endLabel)
			l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: startLabel, Pos: s.At})
			l.emitCollectionLoopGuard(indexInfo.Base, endInfo.Base, endLabel, ir.IRCmpLtI32, s.At)
			if bodyLabel >= 0 {
				l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: bodyLabel, Pos: s.At})
			}
			fetch := len(l.instrs)
			l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: iterInfo.Base, Pos: s.At})
			l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: iterInfo.Base + 1, Pos: s.At})
			l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: indexInfo.Base, Pos: s.At})
			if !ok {
				layout, slots, layoutOK := l.collectionIndexLayoutV1(
					s.Iterable,
					loopInfo.TypeName,
				)
				if !layoutOK || slots != loopInfo.SlotCount {
					return lowerUnsupportedError(
						s.At,
						"unsupported for collection element type '%s'",
						loopInfo.TypeName,
					)
				}
				l.emit(ir.IRInstr{
					Kind:                  ir.IRCollectionLoadV1,
					ArgSlots:              slots,
					CollectionStride:      layout.stride,
					CollectionSlotOffsets: layout.slotOffsets,
					CollectionLiveOffsets: layout.liveOffsets,
					Pos:                   s.At,
				})
				for slot := loopInfo.SlotCount - 1; slot >= 0; slot-- {
					l.emit(ir.IRInstr{
						Kind:  ir.IRStoreLocal,
						Local: loopInfo.Base + slot,
						Pos:   s.At,
					})
				}
			} else {
				if proved {
					l.emit(
						ir.IRInstr{
							Kind:    uncheckedIndexLoadKind(loadKind),
							ProofID: forCollectionBoundsProofID(s),
							Pos:     s.At,
						},
					)
				} else {
					l.emit(ir.IRInstr{Kind: loadKind, Pos: s.At})
				}
				if loopInfo.SlotCount != 1 {
					return fmt.Errorf(
						"%s: for collection element slot mismatch",
						frontend.FormatPos(s.At),
					)
				}
				l.emit(ir.IRInstr{
					Kind: ir.IRStoreLocal, Local: loopInfo.Base, Pos: s.At,
				})
			}
			oldThread := l.collectionContinue
			if bodyLabel >= 0 {
				l.collectionContinue = l.planCollectionContinueThread(
					s, fetch, indexInfo.Base, endInfo.Base, endLabel,
				)
			}
			err = l.lowerBlock(s.Body, s.At)
			l.collectionContinue = oldThread
			if err != nil {
				l.popLoop()
				return err
			}
			l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: continueLabel, Pos: s.At})
			l.advanceCollectionIndex(indexInfo.Base, s.At)
			if bodyLabel < 0 {
				l.emit(ir.IRInstr{Kind: ir.IRJmp, Label: startLabel, Pos: s.At})
			} else {
				l.emitCollectionLoopGuard(indexInfo.Base, endInfo.Base, bodyLabel, ir.IRCmpGeI32, s.At)
			}
			l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: endLabel, Pos: s.At})
			l.popLoop()
			return l.emitCanonicalReleaseCleanup("for_exit", s.At)
		}
		startSlots, err := l.lowerExpr(s.Start)
		if err != nil {
			return err
		}
		if startSlots != 1 || loopInfo.SlotCount != 1 {
			return fmt.Errorf("%s: for range start slot mismatch", frontend.FormatPos(s.At))
		}
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: loopInfo.Base, Pos: s.At})
		endSlots, err := l.lowerExpr(s.End)
		if err != nil {
			return err
		}
		if endSlots != 1 || endInfo.SlotCount != 1 {
			return fmt.Errorf("%s: for range end slot mismatch", frontend.FormatPos(s.At))
		}
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: endInfo.Base, Pos: s.At})
		l.tryColumnVectorPrefix(s, loopInfo.Base, endInfo.Base)
		startLabel := l.newLabel()
		continueLabel := l.newLabel()
		endLabel := l.newLabel()
		l.pushLoop(continueLabel, endLabel)
		l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: startLabel, Pos: s.At})
		l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: loopInfo.Base, Pos: s.At})
		l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: endInfo.Base, Pos: s.At})
		l.emit(ir.IRInstr{Kind: ir.IRCmpLtI32, Pos: s.At})
		l.emit(ir.IRInstr{Kind: ir.IRJmpIfZero, Label: endLabel, Pos: s.At})
		proof, hasProof := l.numericForRangeProof(s)
		if hasProof {
			l.pushWhileRangeProof(proof)
		}
		err = l.lowerBlock(s.Body, s.At)
		if hasProof {
			l.popWhileRangeProof()
		}
		if err != nil {
			l.popLoop()
			return err
		}
		l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: continueLabel, Pos: s.At})
		l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: loopInfo.Base, Pos: s.At})
		l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: 1, Pos: s.At})
		l.emit(ir.IRInstr{Kind: ir.IRAddI32, Pos: s.At})
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: loopInfo.Base, Pos: s.At})
		l.emit(ir.IRInstr{Kind: ir.IRJmp, Label: startLabel, Pos: s.At})
		l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: endLabel, Pos: s.At})
		l.popLoop()
	case *frontend.MatchStmt:
		info, ok := l.locals[s.ScrutineeLocal]
		if !ok {
			return fmt.Errorf("%s: unknown match scrutinee local", frontend.FormatPos(s.At))
		}
		if err := l.rejectLocalStagedOwnedEnumPayloadValue(s.Value, info.TypeName, s.At); err != nil {
			return err
		}
		valueSlots, err := l.lowerExpr(s.Value)
		if err != nil {
			return err
		}
		if valueSlots != info.SlotCount {
			return fmt.Errorf("%s: match value slot mismatch", frontend.FormatPos(s.At))
		}
		for i := info.SlotCount - 1; i >= 0; i-- {
			l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: info.Base + i, Pos: s.At})
		}
		l.rememberRawPtrMetadataForLocalValue(info, s.Value)
		if err := l.rememberIslandSliceLocalForLet(
			s.ScrutineeLocal,
			info,
			s.Value,
		); err != nil {
			return err
		}
		endLabel := l.newLabel()
		// The path that matched no arm gets its own label when the release
		// plan retires an inout owner on it.
		fallLabel := endLabel
		cleanupFall := l.canonicalRelease != nil &&
			len(l.canonicalRelease.cleanupBySource["match_else@"+releaseSource(s.At)]) != 0
		if cleanupFall {
			fallLabel = l.newLabel()
		}
		defaultLabel := -1
		caseLabels := make([]int, len(s.Cases))
		guardFailLabels := make([]int, len(s.Cases))
		scrutTypeInfo, scrutTypeOK := l.types[info.TypeName]
		for i, c := range s.Cases {
			guardFailLabels[i] = fallLabel
			caseLabels[i] = l.newLabel()
			if c.Default {
				defaultLabel = caseLabels[i]
				continue
			}
			nextLabel := l.newLabel()
			guardFailLabels[i] = nextLabel
			if frontend.RichPattern(c.Pattern) {
				if err := l.emitRichPattern(c.Pattern, info, nextLabel); err != nil {
					return err
				}
				l.emit(ir.IRInstr{Kind: ir.IRJmp, Label: caseLabels[i], Pos: c.At})
				l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: nextLabel, Pos: c.At})
				continue
			}
			if scrutTypeOK && scrutTypeInfo.Kind == semantics.TypeOptional {
				if _, ok := c.Pattern.(*frontend.SomePatternExpr); ok {
					l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: info.Base + info.SlotCount - 1, Pos: c.At})
					l.emit(ir.IRInstr{Kind: ir.IRJmpIfZero, Label: nextLabel, Pos: c.At})
					l.emit(ir.IRInstr{Kind: ir.IRJmp, Label: caseLabels[i], Pos: c.At})
					l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: nextLabel, Pos: c.At})
					continue
				}
				if !isNoneExpr(c.Pattern) {
					return fmt.Errorf(
						"%s: optional match supports only 'none', 'some(name)', and '_' patterns",
						frontend.FormatPos(c.At),
					)
				}
				l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: info.Base + info.SlotCount - 1, Pos: c.At})
				l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: 0, Pos: c.At})
			} else if scrutTypeOK && scrutTypeInfo.Kind == semantics.TypeEnum {
				l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: info.Base, Pos: c.At})
				switch pat := c.Pattern.(type) {
				case *frontend.FieldAccessExpr:
					if pat.EnumType == "" {
						return fmt.Errorf("%s: enum match pattern was not resolved", frontend.FormatPos(c.At))
					}
					l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: pat.EnumOrdinal, Pos: c.At})
				case *frontend.EnumCasePatternExpr:
					if pat.EnumType == "" {
						return fmt.Errorf("%s: enum match pattern was not resolved", frontend.FormatPos(c.At))
					}
					if err := l.validateEnumPatternLayout(pat, info); err != nil {
						return err
					}
					l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: pat.EnumOrdinal, Pos: c.At})
				default:
					return fmt.Errorf(
						"%s: enum match supports enum case patterns and '_'",
						frontend.FormatPos(c.At),
					)
				}
			} else {
				if info.SlotCount != 1 {
					return fmt.Errorf("%s: match value slot mismatch", frontend.FormatPos(s.At))
				}
				l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: info.Base, Pos: c.At})
				patSlots, err := l.lowerExpr(c.Pattern)
				if err != nil {
					return err
				}
				if patSlots != 1 {
					return fmt.Errorf("%s: match pattern slot mismatch", frontend.FormatPos(c.At))
				}
			}
			l.emit(ir.IRInstr{Kind: ir.IRCmpEqI32, Pos: c.At})
			l.emit(ir.IRInstr{Kind: ir.IRJmpIfZero, Label: nextLabel, Pos: c.At})
			l.emit(ir.IRInstr{Kind: ir.IRJmp, Label: caseLabels[i], Pos: c.At})
			l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: nextLabel, Pos: c.At})
		}
		if defaultLabel >= 0 {
			l.emit(ir.IRInstr{Kind: ir.IRJmp, Label: defaultLabel, Pos: s.At})
		} else if l.canonicalRelease == nil && l.matchStmtHasCompleteCoverage(s) {
			// An invalid tag must not enter an arm whose payload was not checked.
			l.emit(ir.IRInstr{Kind: ir.IRTrap, Pos: s.At})
		} else {
			// Keep the no-match edge in the CFG used by the release plan.
			l.emit(ir.IRInstr{Kind: ir.IRJmp, Label: fallLabel, Pos: s.At})
		}
		mergeOwnedCaseState := matchStmtOwnedReturnBranchMergeOK(s)
		ownedCaseBaseState := l.snapshotOwnedAllocBranchState()
		ownedCaseStates := []ownedAllocBranchState(nil)
		for i, c := range s.Cases {
			l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: caseLabels[i], Pos: c.At})
			if mergeOwnedCaseState {
				l.restoreOwnedAllocBranchState(ownedCaseBaseState)
			}
			if some, ok := c.Pattern.(*frontend.SomePatternExpr); ok {
				bindInfo, ok := l.locals[some.Name]
				if !ok {
					return fmt.Errorf("%s: unknown some binding '%s'", frontend.FormatPos(some.At), some.Name)
				}
				if bindInfo.SlotCount != info.SlotCount-1 {
					return fmt.Errorf("%s: optional some binding slot mismatch", frontend.FormatPos(some.At))
				}
				for slot := 0; slot < bindInfo.SlotCount; slot++ {
					l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: info.Base + slot, Pos: some.At})
				}
				for slot := bindInfo.SlotCount - 1; slot >= 0; slot-- {
					l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: bindInfo.Base + slot, Pos: some.At})
				}
				l.copyRawPtrMetadataRange(bindInfo.Base, info.Base, bindInfo.SlotCount)
			}
			if enumPat, ok := c.Pattern.(*frontend.EnumCasePatternExpr); ok {
				if err := l.emitIfLetPatternBindings(enumPat, info); err != nil {
					return err
				}
			}
			if err := l.bindPatternIslandSliceLocalTrees(
				c.Pattern,
				"",
				s.ScrutineeLocal,
				info.TypeName,
				c.At,
			); err != nil {
				return err
			}
			if err := l.bindIndependentHeapSumArmV3(&s.Cases[i]); err != nil {
				return err
			}
			if c.Guard != nil {
				slots, err := l.lowerExpr(c.Guard)
				if err != nil {
					return err
				}
				if slots != 1 {
					return fmt.Errorf("%s: match guard must be single-slot", frontend.FormatPos(c.Guard.Pos()))
				}
				l.emit(ir.IRInstr{Kind: ir.IRJmpIfZero, Label: guardFailLabels[i], Pos: c.Guard.Pos()})
			}
			if err := l.lowerBlock(c.Body, c.At); err != nil {
				return err
			}
			if err := l.emitCanonicalReleaseCleanup(
				fmt.Sprintf("match_case%d", i), s.At,
			); err != nil {
				return err
			}
			if mergeOwnedCaseState {
				ownedCaseStates = append(ownedCaseStates, l.snapshotOwnedAllocBranchState())
			}
			l.emit(ir.IRInstr{Kind: ir.IRJmp, Label: endLabel, Pos: c.At})
		}
		if cleanupFall {
			l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: fallLabel, Pos: s.At})
			if err := l.emitCanonicalReleaseCleanup("match_else", s.At); err != nil {
				return err
			}
		}
		l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: endLabel, Pos: s.At})
		if mergeOwnedCaseState {
			l.mergeOwnedAllocCaseStates(ownedCaseStates)
		}
	case *frontend.ExprStmt:
		slots, err := l.lowerExpr(s.Expr)
		if err != nil {
			return err
		}
		discardLocal := l.ensureDiscardLocal()
		for i := 0; i < slots; i++ {
			l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: discardLocal, Pos: s.At})
		}
	case *frontend.UnsafeStmt:
		return l.lowerBlock(s.Body, s.At)
	default:
		return lowerUnsupportedError(s.Pos(), "unsupported statement kind %T", s)
	}
	return nil
}
