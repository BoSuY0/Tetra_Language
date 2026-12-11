package x64core

import (
	"fmt"
	"tetra_language/compiler/codegen/backend/islandv2"
	"tetra_language/compiler/codegen/backend/x64"
	"tetra_language/compiler/codegen/backend/x64abi"
	"tetra_language/compiler/codegen/backend/x64obj"
	"tetra_language/compiler/codegen/backend/x86assembly"
	"tetra_language/compiler/codegen/backend/x86device"
	"tetra_language/compiler/ir/debuginfo"
	ir "tetra_language/compiler/ir/model"
	"tetra_language/compiler/opt/optlevel"
	ssapass "tetra_language/compiler/opt/passes/ssa"
	"tetra_language/compiler/runtime/faultabi"
	"tetra_language/compiler/runtime/runtimeabi"
)

func NewEmitFunc(abi x64abi.ABI, modules ...[]ir.IRFunc) x64obj.EmitFunc {
	var inlineCandidates map[string]ir.IRFunc
	lookup := func(name string) (ir.IRFunc, bool) {
		if inlineCandidates == nil {
			inlineCandidates = make(map[string]ir.IRFunc)
			for _, functions := range modules {
				for _, fn := range functions {
					inlineCandidates[fn.Name] = fn
				}
			}
		}
		fn, ok := inlineCandidates[name]
		return fn, ok
	}
	smallHeapStateDataIndex := -1
	smallHeapFailureDiagnosticDataIndex := -1
	memoryBindingDataIndex := -1
	scalarTrapReturnedDataIndex := -1
	var runtimeHeapTelemetry *runtimeHeapTelemetryState
	return func(
		e *x64.Emitter,
		fn ir.IRFunc,
		dataBlobs *[][]byte,
		leaPatches *[]x64obj.LeaPatch,
		callPatches *[]x64obj.CallPatch,
		importPatches *[]x64obj.ImportPatch,
		opt x64.CodegenOptions,
	) error {
		if abi == nil {
			return fmt.Errorf("missing ABI")
		}
		if e == nil {
			return fmt.Errorf("missing emitter")
		}
		if unix, ok := abi.(*x64abi.SysVUnix); ok {
			e.ProbeStack = !opt.Freestanding && unix.SysMmap == x64abi.LinuxSysV().SysMmap
		}
		if _, ok := abi.(*x64abi.Win64); ok {
			e.Win64Frame, e.ProbeStack = true, true
		}
		if dataBlobs == nil || leaPatches == nil || callPatches == nil {
			return fmt.Errorf("missing patches buffers")
		}
		if fn.ParamSlots < 0 || fn.LocalSlots < fn.ParamSlots || fn.ReturnSlots < 0 {
			return fmt.Errorf("x64 backend: function '%s' has invalid slots", fn.Name)
		}
		if err := validateStackfulAwait(abi, opt, fn); err != nil {
			return err
		}
		features, err := opt.EffectiveTargetFeatures()
		if err != nil {
			return fmt.Errorf("x64 backend: invalid target features: %w", err)
		}
		if opt.KernelCodeModel {
			e.Emit(0xf3, 0x0f, 0x1e, 0xfa) // endbr64
		}
		if fn.CExportTarget != "" && fn.Driver.Interrupt {
			return emitInterrupt(e, abi, fn, callPatches)
		}
		if fn.Driver.Naked {
			code, err := x86assembly.Naked(fn, 64)
			e.Emit(code...)
			return err
		}
		level := opt.Optimization.Effective(opt.ReleaseOptimize)
		profile := profileEmitter{e: e, calls: callPatches, p: opt.Profile, name: fn.Name}
		if opt.DisableMachinePaths || opt.EmitRuntimeHeapTelemetry || opt.Profile.Generating() {
			level = optlevel.O0
		}
		_, sysv := abi.(*x64abi.SysVUnix)
		vectorize := sysv && opt.EffectiveRegisterWidthBits() == 64 && level.ReleasePasses() &&
			!opt.DebugInfo && !e.Freestanding
		ssaOptions := ssapass.Options{Level: level, Debug: opt.DebugInfo, Resolve: lookup}
		if opt.Profile.Guided() {
			fn = opt.Profile.PlaceHotBranches(fn)
			ssaOptions = profile.guide(ssaOptions)
		} else if level == optlevel.O3 && !opt.DebugInfo && !e.Freestanding {
			fn = outlineLoopExits(fn)
		}
		body, allocation, reductions, err := prepareNative(fn, nil, ssaOptions, vectorize)
		if err != nil {
			return err
		}
		if fn.CExportTarget != "" {
			return emitCExport(e, abi, opt, fn, callPatches)
		}
		pointerWidthBytes, err := opt.PointerWidthBytes()
		if err != nil {
			return fmt.Errorf("x64 backend: %w", err)
		}
		registerWidthBytes, err := opt.RegisterWidthBytes()
		if err != nil {
			return fmt.Errorf("x64 backend: %w", err)
		}
		nativeIslands := usesNativeIslandCapabilityV2(abi, opt)

		labelOffsets := make(map[int]int)
		var patches []labelPatch
		var smallHeapCalls []int
		stackDepth := 0
		nextInternalLabel := -1

		newInternalLabel := func() int {
			id := nextInternalLabel
			nextInternalLabel--
			return id
		}
		// ensureMemoryBindingState reserves the object-private process binding
		// record that memory runtime v2 init fills and the binding accessor reads.
		ensureMemoryBindingState := func() int {
			if memoryBindingDataIndex >= 0 {
				return memoryBindingDataIndex
			}
			*dataBlobs = append(
				*dataBlobs, make([]byte, runtimeabi.MemoryDomainBindingBytesV1),
			)
			memoryBindingDataIndex = len(*dataBlobs) - 1
			return memoryBindingDataIndex
		}
		ensureSmallHeapState := func() int {
			if smallHeapStateDataIndex >= 0 {
				return smallHeapStateDataIndex
			}
			*dataBlobs = append(*dataBlobs, make([]byte, 16))
			smallHeapStateDataIndex = len(*dataBlobs) - 1
			return smallHeapStateDataIndex
		}
		ensureSmallHeapFailureDiagnostic := func() int {
			if smallHeapFailureDiagnosticDataIndex >= 0 {
				return smallHeapFailureDiagnosticDataIndex
			}
			*dataBlobs = append(
				*dataBlobs,
				[]byte(processHeapMmapFailureDiagnosticV1),
			)
			smallHeapFailureDiagnosticDataIndex = len(*dataBlobs) - 1
			return smallHeapFailureDiagnosticDataIndex
		}
		ensureScalarTrapReturnedData := func() int {
			if scalarTrapReturnedDataIndex >= 0 {
				return scalarTrapReturnedDataIndex
			}
			contract := runtimeabi.ScalarTrapContractV1()
			*dataBlobs = append(
				*dataBlobs,
				append([]byte(nil), contract.ReturnedDiagnostic...),
			)
			scalarTrapReturnedDataIndex = len(*dataBlobs) - 1
			return scalarTrapReturnedDataIndex
		}
		emitScalarTrap := func() error {
			return emitScalarTrapCallV1(
				e,
				abi,
				dataBlobs,
				leaPatches,
				callPatches,
				importPatches,
				ensureScalarTrapReturnedData(),
			)
		}
		ensureRuntimeHeapTelemetryState := func() (*runtimeHeapTelemetryState, error) {
			if runtimeHeapTelemetry != nil {
				return runtimeHeapTelemetry, nil
			}
			blob, layout, err := buildRuntimeHeapTelemetryBlob(opt)
			if err != nil {
				return nil, err
			}
			*dataBlobs = append(*dataBlobs, blob)
			runtimeHeapTelemetry = &runtimeHeapTelemetryState{
				dataIndex: len(*dataBlobs) - 1,
				layout:    layout,
			}
			return runtimeHeapTelemetry, nil
		}
		emitMainRuntimeHeapTelemetryFlush := runtimeHeapTelemetryFlushFunc(
			func() error {
				profile.exit()
				if !opt.EmitRuntimeHeapTelemetry ||
					fn.Name != opt.RuntimeHeapTelemetryMain {
					return nil
				}
				telemetry, err := ensureRuntimeHeapTelemetryState()
				if err != nil {
					return err
				}
				return emitRuntimeHeapTelemetryFlush(
					e,
					abi,
					leaPatches,
					callPatches,
					telemetry,
				)
			},
		)

		pop := func(n int) error {
			if stackDepth < n {
				return fmt.Errorf("stack underflow in function '%s'", fn.Name)
			}
			stackDepth -= n
			return nil
		}
		push := func(n int) { stackDepth += n }
		localSlotOffset := func(slot int) (int32, error) {
			if slot < 0 || slot >= fn.LocalSlots {
				return 0, fmt.Errorf(
					"x64 backend: local slot %d out of bounds in function '%s' (locals=%d)",
					slot,
					fn.Name,
					fn.LocalSlots,
				)
			}
			return -int32((slot + 1) * 8), nil
		}
		guardAllocationOffsetRawAccess := func(width int32) error {
			var invalid []int
			e.MovRdiRax()
			e.AndRdiImm32(-4096)
			e.MovEcxFromRdiDisp(0)
			e.AddRdiImm32(8)
			e.SubRaxRdi()
			invalid = append(invalid, e.JbRel32())
			e.AddRdxRax()
			invalid = append(invalid, e.JbRel32())
			e.AddRdxImm32(width)
			invalid = append(invalid, e.JbRel32())
			e.Emit(0x48, 0x39, 0xca) // cmp rdx, rcx
			invalid = append(invalid, e.JaRel32())
			e.AddRdxImm32(-width)
			e.MovRaxRdi()
			e.AddRaxRdx()
			doneAt := e.JmpRel32()
			failOff := len(e.Buf)
			if err := abi.EmitExit(e, 2, stackDepth, importPatches); err != nil {
				return err
			}
			doneOff := len(e.Buf)
			for _, failAt := range invalid {
				if err := x64.PatchRel32(e.Buf, failAt, failOff); err != nil {
					return err
				}
			}
			if err := x64.PatchRel32(e.Buf, doneAt, doneOff); err != nil {
				return err
			}
			return nil
		}
		guardAllocationBaseRawAccess := func(width int32) error {
			e.MovEdxImm32(0)
			return guardAllocationOffsetRawAccess(width)
		}
		guardMemoryRawBorrowAccess := func(instr ir.IRInstr, width int32, aligned bool) error {
			if !instr.HasMemoryRawBounds || width <= 0 {
				return fmt.Errorf("x64 backend: raw Memory access lacks bounds authority")
			}
			baseOff, err := localSlotOffset(instr.MemoryRawBaseLocal)
			if err != nil {
				return err
			}
			usableOff, err := localSlotOffset(instr.MemoryRawUsableLocal)
			if err != nil {
				return err
			}
			fatalPatches := make([]int, 0, 9)
			e.CmpRcxImm32(int32(rawMemoryCapabilityV1))
			fatalPatches = append(fatalPatches, e.JnzRel32())
			e.CmpRdxImm32(0)
			fatalPatches = append(fatalPatches, e.JlRel32())
			// Validate the effective address, not only the lexical allocation
			// base. This keeps exact bounds valid after an in-bounds ptr_add
			// result is stored in a local and used by a later raw access.
			e.AddRaxRdx()
			fatalPatches = append(fatalPatches, e.JbRel32())
			if aligned && width > 1 {
				e.MovRdiRax()
				e.AndRdiImm32(width - 1)
				e.TestRdiRdi()
				fatalPatches = append(fatalPatches, e.JnzRel32())
			}
			e.MovR9Rax()
			e.MovRdiFromRbpDisp(baseOff)
			e.TestRdiRdi()
			fatalPatches = append(fatalPatches, e.JzRel32())
			e.CmpRaxRdi()
			fatalPatches = append(fatalPatches, e.JbRel32())
			e.SubRaxRdi()
			e.MovRdxRax()
			e.MovRaxFromRbpDisp(usableOff)
			e.TestRaxRax()
			fatalPatches = append(fatalPatches, e.JzRel32())
			e.CmpRaxImm32(width)
			fatalPatches = append(fatalPatches, e.JbRel32())
			e.SubRaxImm32(width)
			e.CmpRaxRdx()
			fatalPatches = append(fatalPatches, e.JbRel32())
			e.MovRaxR9()
			doneAt := e.JmpRel32()
			fatalOff := len(e.Buf)
			if err := abi.EmitExit(
				e,
				memoryV2AllocationTrapExitCode,
				stackDepth,
				importPatches,
			); err != nil {
				return err
			}
			doneOff := len(e.Buf)
			for _, at := range fatalPatches {
				if err := x64.PatchRel32(e.Buf, at, fatalOff); err != nil {
					return err
				}
			}
			return x64.PatchRel32(e.Buf, doneAt, doneOff)
		}
		guardRawOffsetAccess := func(instr ir.IRInstr, width int32) error {
			if instr.HasMemoryRawBounds {
				return guardMemoryRawBorrowAccess(instr, width, false)
			}
			return guardAllocationOffsetRawAccess(width)
		}
		emitPointerLoad := func() {
			switch pointerWidthBytes {
			case 4:
				e.MovEaxFromRaxPtr()
			default:
				e.MovRdiRax()
				e.MovRaxFromRdiDisp(0)
			}
		}
		emitPointerStore := func() {
			e.MovRdiRax()
			switch pointerWidthBytes {
			case 4:
				e.MovR8dR8d()
				e.MovMem32RdiDispR8d(0)
			default:
				e.MovMem64RdiDispR8(0)
			}
		}
		emitArchPointerStore := func() {
			e.MovRdiRax()
			switch registerWidthBytes {
			case 4:
				e.MovMem32RdiDispR8d(0)
			default:
				e.MovMem64RdiDispR8(0)
			}
		}
		emitAtomicPointerExchange := func() {
			e.MovRdiRax()
			switch pointerWidthBytes {
			case 4:
				e.XchgMem32RdiPtrR8d()
			default:
				e.XchgMem64RdiPtrR8()
			}
		}
		emitAtomicPointerStore := func() {
			switch pointerWidthBytes {
			case 4:
				e.MovR9dR8d()
			default:
				e.MovR9R8()
			}
			emitAtomicPointerExchange()
		}
		emitAtomicPointerCompareExchange := func() {
			e.MovRdiRax()
			switch pointerWidthBytes {
			case 4:
				e.MovEaxR9d()
				e.LockCmpxchgMem32RdiPtrR8d()
			default:
				e.MovRaxR9()
				e.LockCmpxchgMem64RdiPtrR8()
			}
		}
		emitAtomicPointerFetchAdd := func() {
			e.MovRdiRax()
			switch pointerWidthBytes {
			case 4:
				e.LockXaddMem32RdiPtrR8d()
			default:
				e.LockXaddMem64RdiPtrR8()
			}
		}
		emitAtomicPointerFetchSub := func() {
			e.MovRdiRax()
			switch pointerWidthBytes {
			case 4:
				e.NegR8d()
				e.LockXaddMem32RdiPtrR8d()
			default:
				e.NegR8()
				e.LockXaddMem64RdiPtrR8()
			}
		}
		emitAtomicPointerFetchCASLoop := func(op32 func(), op64 func()) error {
			e.MovRdiRax()
			switch pointerWidthBytes {
			case 4:
				e.MovEaxFromRdiDisp(0)
			default:
				e.MovRaxFromRdiDisp(0)
			}
			retryOff := len(e.Buf)
			switch pointerWidthBytes {
			case 4:
				e.MovR10dEax()
				op32()
				e.LockCmpxchgMem32RdiPtrR10d()
			default:
				e.MovR10Rax()
				op64()
				e.LockCmpxchgMem64RdiPtrR10()
			}
			retryAt := e.JnzRel32()
			return x64.PatchRel32(e.Buf, retryAt, retryOff)
		}
		emitAtomicI32CompareExchange := func() {
			e.MovRdiRax()
			e.MovRaxR9()
			e.LockCmpxchgMem32RdiPtrR8d()
		}
		emitAtomicI32FetchCASLoop := func(op func()) error {
			e.MovRdiRax()
			e.MovEaxFromRdiDisp(0)
			retryOff := len(e.Buf)
			e.MovR10dEax()
			op()
			e.LockCmpxchgMem32RdiPtrR10d()
			retryAt := e.JnzRel32()
			return x64.PatchRel32(e.Buf, retryAt, retryOff)
		}
		emitAtomicI64CompareExchange := func() {
			e.MovRdiRax()
			e.MovRaxR9()
			e.LockCmpxchgMem64RdiPtrR8()
		}
		emitAtomicI64FetchCASLoop := func(op func()) error {
			e.MovRdiRax()
			e.MovRaxFromRdiDisp(0)
			retryOff := len(e.Buf)
			e.MovR10Rax()
			op()
			e.LockCmpxchgMem64RdiPtrR10()
			retryAt := e.JnzRel32()
			return x64.PatchRel32(e.Buf, retryAt, retryOff)
		}
		emitAtomicI8CompareExchange := func() {
			e.MovRdiRax()
			e.MovRaxR9()
			e.LockCmpxchgMem8RdiPtrR8b()
			e.MovzxEaxAl()
		}
		emitAtomicI16CompareExchange := func() {
			e.MovRdiRax()
			e.MovRaxR9()
			e.LockCmpxchgMem16RdiPtrR8w()
			e.MovzxEaxAx()
		}
		emitAtomicI8FetchCASLoop := func(op func()) error {
			e.MovRdiRax()
			e.MovzxEaxBytePtrRdi()
			retryOff := len(e.Buf)
			e.MovR10dEax()
			op()
			e.LockCmpxchgMem8RdiPtrR10b()
			retryAt := e.JnzRel32()
			if err := x64.PatchRel32(e.Buf, retryAt, retryOff); err != nil {
				return err
			}
			e.MovzxEaxAl()
			return nil
		}
		emitAtomicI16FetchCASLoop := func(op func()) error {
			e.MovRdiRax()
			e.MovzxEaxWordPtrRdi()
			retryOff := len(e.Buf)
			e.MovR10dEax()
			op()
			e.LockCmpxchgMem16RdiPtrR10w()
			retryAt := e.JnzRel32()
			if err := x64.PatchRel32(e.Buf, retryAt, retryOff); err != nil {
				return err
			}
			e.MovzxEaxAx()
			return nil
		}
		atomicOps := emitAtomicInstrOps{
			pointerWidthBytes:                pointerWidthBytes,
			pop:                              pop,
			push:                             push,
			guardAllocationBaseRawAccess:     guardAllocationBaseRawAccess,
			emitPointerLoad:                  emitPointerLoad,
			emitAtomicPointerStore:           emitAtomicPointerStore,
			emitAtomicPointerExchange:        emitAtomicPointerExchange,
			emitAtomicPointerFetchAdd:        emitAtomicPointerFetchAdd,
			emitAtomicPointerFetchSub:        emitAtomicPointerFetchSub,
			emitAtomicPointerFetchCASLoop:    emitAtomicPointerFetchCASLoop,
			emitAtomicPointerCompareExchange: emitAtomicPointerCompareExchange,
			emitAtomicI32CompareExchange:     emitAtomicI32CompareExchange,
			emitAtomicI32FetchCASLoop:        emitAtomicI32FetchCASLoop,
			emitAtomicI64CompareExchange:     emitAtomicI64CompareExchange,
			emitAtomicI64FetchCASLoop:        emitAtomicI64FetchCASLoop,
			emitAtomicI8CompareExchange:      emitAtomicI8CompareExchange,
			emitAtomicI8FetchCASLoop:         emitAtomicI8FetchCASLoop,
			emitAtomicI16CompareExchange:     emitAtomicI16CompareExchange,
			emitAtomicI16FetchCASLoop:        emitAtomicI16FetchCASLoop,
		}

		// Proven unit-stride loops can use a SIMD instruction sequence. The
		// vector selectors inspect operations and proof tags rather than the
		// function name, and decline when no supported plan exists.
		intelSIMD := features.Source == x64.TargetFeatureSourceIntelCPUID &&
			features.Has(x64.TargetFeatureAVX2) && (opt.Optimization == "" || level == optlevel.O2)
		if (level == optlevel.O3 || intelSIMD) && !opt.DebugInfo && !e.Freestanding {
			selectors := [...]func(
				*x64.Emitter, ir.IRFunc, x64abi.ABI, x64.CodegenOptions, runtimeHeapTelemetryFlushFunc,
			) (bool, error){
				emitVectorSliceSumRegisterFunction, emitVectorCopyU8RegisterFunction,
				emitVectorMapI32AddConstRegisterFunction, emitVectorMemsetZeroU8RegisterFunction,
			}
			for _, selectVector := range selectors {
				ok, err := selectVector(e, body.Body, abi, opt, emitMainRuntimeHeapTelemetryFlush)
				if ok || err != nil {
					return err
				}
			}
		}

		returnBufferSlots := 0
		if x64abi.UsesCallerReturnBuffer(fn.ReturnSlots) {
			returnBufferSlots = 1
		}
		functionTempRegionSlots := 0
		var functionTempRegionBaseOffset int32
		var functionTempRegionSizeOffset int32
		if functionHasTempRegionIR(fn) {
			functionTempRegionSlots = 2
			functionTempRegionBaseOffset = -int32((fn.LocalSlots + returnBufferSlots + 1) * 8)
			functionTempRegionSizeOffset = -int32((fn.LocalSlots + returnBufferSlots + 2) * 8)
		}

		e.PushDebugFrame()
		frameSlots := fn.LocalSlots + returnBufferSlots + functionTempRegionSlots
		var native *nativeFrame
		if !opt.DisableMachinePaths {
			native = &nativeFrame{e: e, a: allocation, base: frameSlots, fast: level.ReleasePasses()}
			for _, op := range body.Ops {
				if op.Encoding.Kind == ir.IRCall && actorRuntimeCall(op.Encoding) {
					native.actorScratchSlots = len(actorScratchRegisters)
					break
				}
			}
			if native.fast && !opt.DebugInfo {
				native.useCount = nativeUseCounts(&body)
			}
			frameSlots = native.slots()
		}
		localSize := x64.AlignStackSize(frameSlots * 8)
		if localSize > 0 {
			e.SubRspImm32(int32(localSize))
		}
		abi.SpillParams(e, fn)
		profile.entry()
		if native != nil {
			native.save()
		}
		restart := len(e.Buf)
		optimizeLocals := native != nil && level == optlevel.O3 && !opt.DebugInfo
		initialZeros := emitInitialLocals(e, fn, &body, optimizeLocals)
		if functionTempRegionSlots > 0 {
			e.MovMem64RbpDispImm(functionTempRegionBaseOffset, 0)
			e.MovMem64RbpDispImm(functionTempRegionSizeOffset, 0)
		}
		if native != nil {
			native.bindLocals(fn, initialZeros)
		}
		positiveDivisors := nativePositiveDivisors(&body)
		indexTrapLabel := 0
		emitIndexTrap := func(at int) {
			if indexTrapLabel == 0 {
				indexTrapLabel = newInternalLabel()
			}
			patches = append(patches, labelPatch{at: at, label: indexTrapLabel})
		}

		block := 0
		pending := -1
		var lineStart int
		var lineAt debuginfo.Position
		finish := func() error {
			if pending >= 0 {
				if err := native.popResults(&body.Ops[pending], stackDepth); err != nil {
					return err
				}
				prev := body.Ops[pending].Encoding.Kind
				if pending+1 == body.Blocks[block].End && prev != ir.IRJmp && prev != ir.IRJmpIfZero {
					native.phiOutputs(&body.Blocks[block])
				}
				stackDepth, pending = 0, -1
			}
			if opt.DebugInfo {
				e.NoteDebugLine(lineStart, lineAt)
			}
			return nil
		}
		for instrIndex := 0; instrIndex < len(body.Ops); instrIndex++ {
			if err := finish(); err != nil {
				return err
			}
			for instrIndex >= body.Blocks[block].End {
				block++
			}
			machineOp := &body.Ops[instrIndex]
			instr := *machineOp.Encoding
			if opt.DebugInfo {
				lineStart = len(e.Buf)
				lineAt = debuginfo.Position{File: instr.Pos.File, Line: instr.Pos.Line, Column: instr.Pos.Col}
			}
			if instrIndex == body.Blocks[block].Start {
				if reduction, ok := reductions[instrIndex]; ok {
					if err := native.emitReduction(reduction, opt); err != nil {
						return err
					}
				}
				if native == nil {
					stackDepth = body.Blocks[block].StackIn
				} else if instr.Kind != ir.IRLabel {
					native.phiInputs(&body.Blocks[block])
				}
			}
			if err := ir.ValidateCollectionNestedInstructionV7(instr, fn.LocalSlots); err != nil {
				return err
			}
			if err := ir.ValidateCollectionEnumInstructionV7(instr); err != nil {
				return err
			}
			if instr.CollectionOptionalV4 != nil {
				if err := ir.ValidateCollectionOptionalInstructionV4(instr); err != nil {
					return err
				}
			}
			if !opt.DebugInfo && !opt.Profile.Generating() && !body.Changed &&
				len(body.HotLocals) == 0 && instr.Kind == ir.IRConstI32 &&
				(native == nil || nativeBulkKeepsPhi(&body, block, instrIndex)) {
				if consumed, err := emitCopyBulkLoopV1(e, fn, instrIndex, stackDepth,
					abi, importPatches, opt); consumed != 0 || err != nil {
					if err != nil {
						return err
					}
					instrIndex += consumed - 1
					continue
				}
			}
			if remainder, checked := positiveDivisors[instrIndex]; checked {
				if native == nil {
					if err := pop(2); err != nil {
						return err
					}
					e.PopRcx()
					e.PopRax()
				} else {
					native.read(machineOp.Uses[0], nativeRAX)
					native.read(machineOp.Uses[1], nativeRCX)
				}
				e.Cdq()
				e.IdivEcx()
				result := nativeRAX
				if remainder {
					result = nativeRDX
				}
				if native != nil {
					native.write(machineOp.Defs[0], result)
					if instrIndex+1 == body.Blocks[block].End {
						native.phiOutputs(&body.Blocks[block])
					}
				} else {
					emitNativeMove(e, nativeRAX, result)
					e.PushRax()
					push(1)
				}
				continue
			}
			simpleReturn := native != nil && instr.Kind == ir.IRReturn && fn.ReturnSlots == 1
			if native != nil {
				last := instrIndex+1 == body.Blocks[block].End
				if patch, skip, err := native.emitBranchAt(
					&body, &body.Blocks[block], instrIndex, profile, emitIndexTrap,
				); err != nil {
					return err
				} else if skip != 0 {
					patches = append(patches, patch)
					instrIndex += skip
					continue
				}
				if machineOp.TailSelf {
					if err := native.tailCall(machineOp, restart); err != nil {
						return err
					}
					continue
				}
				if machineOp.Fallthrough {
					native.phiOutputs(&body.Blocks[block])
					continue
				}
				branch := instr.Kind == ir.IRJmp || instr.Kind == ir.IRJmpIfZero
				if last && branch {
					native.phiOutputs(&body.Blocks[block])
				}
				patchStart := len(*callPatches)
				direct := native.emitPrivateCall(machineOp, abi, callPatches)
				if direct && stackfulAwaitNeedsTurn(instr) {
					if err := bindStackfulAwait(e, instr, callPatches, patchStart); err != nil {
						return err
					}
				}
				var err error
				if !direct {
					direct, err = native.emitDirect(machineOp, localSlotOffset, emitScalarTrap, emitIndexTrap)
				}
				if direct || err != nil {
					if err != nil {
						return err
					}
					if last {
						native.phiOutputs(&body.Blocks[block])
					}
					continue
				}
				if simpleReturn || instr.Kind == ir.IRJmpIfZero {
					native.read(machineOp.Uses[0], nativeRAX)
				} else {
					native.pushArgs(machineOp)
					stackDepth = len(machineOp.Uses)
				}
				pending = instrIndex
			}
			if nativeIslands && islandv2.IsIslandInstruction(instr.Kind) {
				if err := emitIslandCapabilityV2(
					e, fn, instr, &stackDepth, callPatches, opt.IslandsDebug,
				); err != nil {
					return err
				}
				continue
			}
			switch instr.Kind {
			case ir.IRWrite:
				if err := abi.EmitWriteStdout(e, &stackDepth, importPatches); err != nil {
					return err
				}
			case ir.IRStrLit:
				emitStaticBlob(e, &instr, dataBlobs, leaPatches)
				push(2)
			case ir.IRConstI32:
				e.MovEaxImm32(uint32(instr.Imm))
				e.PushRax()
				push(1)
			case ir.IRConstU32:
				e.MovEaxImm32(uint32(instr.Imm64))
				e.PushRax()
				push(1)
			case ir.IRConstI64:
				e.MovRaxImm64(instr.Imm64)
				e.PushRax()
				push(1)
			case ir.IRScalar:
				data, err := ir.DecodeScalar(&instr)
				if err != nil {
					return err
				}
				if err := pop(data.Operands); err != nil {
					return err
				}
				if err := emitScalar(e, data, emitScalarTrap); err != nil {
					return err
				}
				push(1)
			case ir.IRInlineAssembly:
				if err := pop(instr.ArgSlots); err != nil {
					return err
				}
				code, err := x86assembly.InlineForTarget(instr.Assembly, 64, opt.KernelCodeModel)
				if err != nil {
					return fmt.Errorf("%s: %w", fn.Name, err)
				}
				e.Emit(code...)
				push(instr.RetSlots)
			case ir.IRDeviceOperation:
				n, results, _ := ir.StackEffect(&instr)
				if err := pop(n); err != nil {
					return err
				}
				if err := x86device.Emit(instr, e.Emit); err != nil {
					return err
				}
				push(results)
			case ir.IRZeroize:
				if err := pop(2); err != nil {
					return err
				}
				e.PopRcx()
				e.PopRdi()
				e.XorEaxEax()
				e.Emit(0xf3, 0xaa) // rep stosb, including the trailing partial word
			case ir.IRRawLoad, ir.IRRawStore:
				n := 1
				if instr.Kind == ir.IRRawStore {
					n = 2
				}
				if err := pop(n); err != nil {
					return err
				}
				if err := emitRawMemory(e, instr); err != nil {
					return err
				}
				if instr.Kind == ir.IRRawLoad {
					push(1)
				}
			case ir.IRRawCopy:
				if err := pop(2); err != nil {
					return err
				}
				if err := emitRawCopy(e, instr.Imm, vectorize && !opt.KernelCodeModel); err != nil {
					return err
				}
			case ir.IRColumnVectorPrefix:
				if err := pop(2); err != nil {
					return err
				}
				if err := emitColumnVectorPrefix(e, opt, instr.ColumnVector); err != nil {
					return err
				}
				push(1)
			case ir.IRVectorBinary:
				if err := emitVectorBinary(e, opt, &instr, pop, push, emitScalarTrap); err != nil {
					return err
				}
			case ir.IRLoadLocal:
				off, err := localSlotOffset(instr.Local)
				if err != nil {
					return err
				}
				e.MovRaxFromRbpDisp(off)
				e.PushRax()
				push(1)
			case ir.IRLocalAddr:
				off, err := localSlotOffset(instr.Local)
				if err != nil {
					return err
				}
				e.LeaRaxRbpDisp(off)
				e.PushRax()
				push(1)
			case ir.IRStoreLocal:
				if err := pop(1); err != nil {
					return err
				}
				off, err := localSlotOffset(instr.Local)
				if err != nil {
					return err
				}
				e.PopRax()
				e.MovMem64RbpDispRax(off)
			case ir.IRLoadGlobal:
				if instr.Local < 0 {
					return fmt.Errorf(
						"x64 backend: global slot %d out of bounds in function '%s'",
						instr.Local,
						fn.Name,
					)
				}
				leaPos := e.LeaRsiRipDisp()
				e.MovRdiRsi()
				e.MovRaxFromRdiDisp(0)
				e.PushRax()
				push(1)
				*leaPatches = append(
					*leaPatches,
					x64obj.LeaPatch{At: leaPos, DataIndex: instr.Local},
				)
			case ir.IRStoreGlobal:
				if instr.Local < 0 {
					return fmt.Errorf(
						"x64 backend: global slot %d out of bounds in function '%s'",
						instr.Local,
						fn.Name,
					)
				}
				if err := pop(1); err != nil {
					return err
				}
				e.PopRax()
				leaPos := e.LeaRsiRipDisp()
				e.MovRdiRsi()
				e.MovMem64RdiDispRax(0)
				*leaPatches = append(
					*leaPatches,
					x64obj.LeaPatch{At: leaPos, DataIndex: instr.Local},
				)
			case ir.IRAddI32:
				if err := pop(2); err != nil {
					return err
				}
				e.PopRcx()
				e.PopRax()
				e.AddEaxEcx()
				e.PushRax()
				push(1)
			case ir.IRAddU32:
				if err := pop(2); err != nil {
					return err
				}
				e.PopRcx()
				e.PopRax()
				e.AddEaxEcx()
				e.PushRax()
				push(1)
			case ir.IRAddI64:
				if err := pop(2); err != nil {
					return err
				}
				e.PopRcx()
				e.PopRax()
				e.AddRaxRcx()
				e.PushRax()
				push(1)
			case ir.IRSubI32:
				if err := pop(2); err != nil {
					return err
				}
				e.PopRcx()
				e.PopRax()
				e.SubEaxEcx()
				e.PushRax()
				push(1)
			case ir.IRSubU32:
				if err := pop(2); err != nil {
					return err
				}
				e.PopRcx()
				e.PopRax()
				e.SubEaxEcx()
				e.PushRax()
				push(1)
			case ir.IRSubI64:
				if err := pop(2); err != nil {
					return err
				}
				e.PopRcx()
				e.PopRax()
				e.SubRaxRcx()
				e.PushRax()
				push(1)
			case ir.IRNegI32:
				if err := pop(1); err != nil {
					return err
				}
				e.PopRax()
				e.NegEax()
				e.PushRax()
				push(1)
			case ir.IRNegI64:
				if err := pop(1); err != nil {
					return err
				}
				e.PopRax()
				e.NegRax()
				e.PushRax()
				push(1)
			case ir.IRCmpEqI32:
				if err := pop(2); err != nil {
					return err
				}
				e.PopRcx()
				e.PopRax()
				e.CmpEaxEcx()
				e.SeteAl()
				e.MovzxEaxAl()
				e.PushRax()
				push(1)
			case ir.IRCmpEqI64:
				if err := pop(2); err != nil {
					return err
				}
				e.PopRcx()
				e.PopRax()
				e.CmpRaxRcx()
				e.SeteAl()
				e.MovzxEaxAl()
				e.PushRax()
				push(1)
			case ir.IRTestBitI64:
				if instr.Imm < 0 || instr.Imm > 63 {
					return fmt.Errorf(
						"x64 backend: u64 bit index %d out of range",
						instr.Imm,
					)
				}
				if err := pop(1); err != nil {
					return err
				}
				e.PopRax()
				e.BtRaxImm8(byte(instr.Imm))
				e.SetcAl()
				e.MovzxEaxAl()
				e.PushRax()
				push(1)
			case ir.IRCmpLtI32:
				if err := pop(2); err != nil {
					return err
				}
				e.PopRcx()
				e.PopRax()
				e.CmpEaxEcx()
				e.SetlAl()
				e.MovzxEaxAl()
				e.PushRax()
				push(1)
			case ir.IRMulI32:
				if err := pop(2); err != nil {
					return err
				}
				e.PopRcx()
				e.PopRax()
				e.ImulEaxEcx()
				e.PushRax()
				push(1)
			case ir.IRMulU32:
				if err := pop(2); err != nil {
					return err
				}
				e.PopRcx()
				e.PopRax()
				e.ImulEaxEcx()
				e.PushRax()
				push(1)
			case ir.IRMulI64:
				if err := pop(2); err != nil {
					return err
				}
				e.PopRcx()
				e.PopRax()
				e.ImulRaxRcx()
				e.PushRax()
				push(1)
			case ir.IRDivI32:
				if err := pop(2); err != nil {
					return err
				}
				e.PopRcx()
				e.PopRax()
				if err := emitScalarDivRemI32V1(e, emitScalarTrap, false); err != nil {
					return err
				}
				e.PushRax()
				push(1)
			case ir.IRModI32:
				if err := pop(2); err != nil {
					return err
				}
				e.PopRcx()
				e.PopRax()
				if err := emitScalarDivRemI32V1(e, emitScalarTrap, true); err != nil {
					return err
				}
				e.PushRdx()
				push(1)
			case ir.IRDivU32, ir.IRModU32:
				if err := pop(2); err != nil {
					return err
				}
				e.PopRcx()
				e.PopRax()
				if err := emitScalarDivRemU32V1(e, emitScalarTrap); err != nil {
					return err
				}
				if instr.Kind == ir.IRModU32 {
					e.PushRdx()
				} else {
					e.PushRax()
				}
				push(1)
			case ir.IRDivI64, ir.IRModI64:
				if err := pop(2); err != nil {
					return err
				}
				e.PopRcx()
				e.PopRax()
				if err := emitScalarDivRemI64V1(
					e,
					emitScalarTrap,
					instr.Kind == ir.IRModI64,
				); err != nil {
					return err
				}
				if instr.Kind == ir.IRModI64 {
					e.PushRdx()
				} else {
					e.PushRax()
				}
				push(1)
			case ir.IRCmpGtI32:
				if err := pop(2); err != nil {
					return err
				}
				e.PopRcx()
				e.PopRax()
				e.CmpEaxEcx()
				e.SetgAl()
				e.MovzxEaxAl()
				e.PushRax()
				push(1)
			case ir.IRCmpGeI32:
				if err := pop(2); err != nil {
					return err
				}
				e.PopRcx()
				e.PopRax()
				e.CmpEaxEcx()
				e.SetgeAl()
				e.MovzxEaxAl()
				e.PushRax()
				push(1)
			case ir.IRCmpLeI32:
				if err := pop(2); err != nil {
					return err
				}
				e.PopRcx()
				e.PopRax()
				e.CmpEaxEcx()
				e.SetleAl()
				e.MovzxEaxAl()
				e.PushRax()
				push(1)
			case ir.IRCmpNeI32:
				if err := pop(2); err != nil {
					return err
				}
				e.PopRcx()
				e.PopRax()
				e.CmpEaxEcx()
				e.SetneAl()
				e.MovzxEaxAl()
				e.PushRax()
				push(1)
			case ir.IRCmpLtI64, ir.IRCmpGtI64, ir.IRCmpGeI64,
				ir.IRCmpLeI64, ir.IRCmpNeI64,
				ir.IRCmpEqU32, ir.IRCmpLtU32, ir.IRCmpGtU32,
				ir.IRCmpGeU32, ir.IRCmpLeU32, ir.IRCmpNeU32:
				if err := pop(2); err != nil {
					return err
				}
				e.PopRcx()
				e.PopRax()
				if instr.Kind >= ir.IRCmpEqU32 && instr.Kind <= ir.IRCmpNeU32 {
					e.CmpEaxEcx()
				} else {
					e.CmpRaxRcx()
				}
				switch instr.Kind {
				case ir.IRCmpEqU32:
					e.SeteAl()
				case ir.IRCmpNeI64, ir.IRCmpNeU32:
					e.SetneAl()
				case ir.IRCmpLtI64:
					e.SetlAl()
				case ir.IRCmpGtI64:
					e.SetgAl()
				case ir.IRCmpGeI64:
					e.SetgeAl()
				case ir.IRCmpLeI64:
					e.SetleAl()
				case ir.IRCmpLtU32:
					e.SetbAl()
				case ir.IRCmpGtU32:
					e.SetaAl()
				case ir.IRCmpGeU32:
					e.SetaeAl()
				case ir.IRCmpLeU32:
					e.SetbeAl()
				}
				e.MovzxEaxAl()
				e.PushRax()
				push(1)
			case ir.IRI64FromI32:
				if err := pop(1); err != nil {
					return err
				}
				e.PopRax()
				e.MovsxdRaxEax()
				e.PushRax()
				push(1)
			case ir.IRI64FromU32:
				if err := pop(1); err != nil {
					return err
				}
				e.PopRax()
				e.MovEaxEax()
				e.PushRax()
				push(1)
			case ir.IRI32FromI64Optional, ir.IRI32FromU32Optional,
				ir.IRU32FromI32Optional, ir.IRU32FromI64Optional:
				if err := pop(1); err != nil {
					return err
				}
				if err := emitOptionalScalarConversionV1(e, instr.Kind); err != nil {
					return err
				}
				push(2)
			case ir.IRMemoryRawAllocatorV1:
				if err := pop(1); err != nil {
					return err
				}
				if instr.ReleaseProducePlan.PlanID == "" ||
					instr.ReleaseProducePlan.Role != "produce" ||
					!instr.RequiresMemDomain {
					return fmt.Errorf("x64 backend: raw Memory allocator lacks release authority")
				}
				domainOff, err := localSlotOffset(instr.MemoryDomainLocal)
				if err != nil {
					return err
				}
				authorityOff, err := localSlotOffset(instr.AllocatorAuthorityLocal)
				if err != nil {
					return err
				}
				e.PopRax()
				e.MovRaxFromRbpDisp(domainOff)
				e.PushRax()
				e.MovRaxFromRbpDisp(authorityOff)
				e.PushRax()
				push(2)
			case ir.IRMemoryRawAllocatorDropV1:
				if err := pop(2); err != nil {
					return err
				}
				if instr.ReleasePlan.PlanID == "" || instr.ReleasePlan.Role != "drop" {
					return fmt.Errorf("x64 backend: raw Memory allocator drop lacks release authority")
				}
				e.AddRspImm32(16)
			case ir.IRMemoryRawAllocateV1:
				if err := emitMemoryRawAllocateV1(
					e,
					instr,
					&stackDepth,
					abi,
					callPatches,
					importPatches,
				); err != nil {
					return err
				}
			case ir.IRMemoryRawBorrowV1:
				if err := emitMemoryRawBorrowV1(
					e,
					instr,
					&stackDepth,
					abi,
					importPatches,
				); err != nil {
					return err
				}
			case ir.IRMemorySliceU8BorrowV1:
				if err := emitMemorySliceU8BorrowV1(
					e,
					instr,
					&stackDepth,
					abi,
					importPatches,
				); err != nil {
					return err
				}
			case ir.IRMemoryRawFreeV1:
				if err := emitMemoryRawFreeV1(
					e,
					instr,
					&stackDepth,
					abi,
					callPatches,
					importPatches,
				); err != nil {
					return err
				}
			case ir.IRMemoryRawFreeErrorV1:
				if err := pop(1); err != nil {
					return err
				}
				e.PopRax()
				e.ShrRaxImm8(32)
				e.MovEaxEax()
				e.PushRax()
				push(1)
			case ir.IRMemoryRawDropV1:
				if err := emitMemoryRawDropV1(
					e,
					instr,
					&stackDepth,
					abi,
					callPatches,
					importPatches,
				); err != nil {
					return err
				}
			case ir.IRCall:
				if instr.CABI != nil {
					if err := emitCCall(e, abi, opt, instr, &stackDepth, callPatches); err != nil {
						return err
					}
					break
				}
				if handled, err := emitIslandTerminalBudgetV2(e, abi, fn, machineOp.Source,
					&stackDepth, dataBlobs, leaPatches, opt); handled {
					if err != nil {
						return err
					}
					break
				}
				if handled, err := emitSurfaceTextCallV1(
					e, abi, opt, fn, instr, &stackDepth, callPatches,
				); handled {
					if err != nil {
						return err
					}
					break
				}
				saveActorScratch := native != nil && actorRuntimeCall(&instr)
				if saveActorScratch {
					native.actorScratch(true)
				}
				patchStart := len(*callPatches)
				if err := abi.EmitCall(e, instr, &stackDepth, callPatches); err != nil {
					return err
				}
				if saveActorScratch {
					native.actorScratch(false)
				}
				if stackfulAwaitNeedsTurn(instr) {
					if err := bindStackfulAwait(e, instr, callPatches, patchStart); err != nil {
						return err
					}
				}
			case ir.IRLabel:
				if instr.Label < 0 {
					return fmt.Errorf(
						"x64 backend: negative label %d in function '%s'",
						instr.Label,
						fn.Name,
					)
				}
				if _, exists := labelOffsets[instr.Label]; exists {
					return fmt.Errorf(
						"x64 backend: duplicate label %d in function '%s'",
						instr.Label,
						fn.Name,
					)
				}
				labelOffsets[instr.Label] = len(e.Buf)
				if native != nil {
					native.phiInputs(&body.Blocks[block])
				}
			case ir.IRJmp:
				if instr.Label < 0 {
					return fmt.Errorf(
						"x64 backend: negative label %d in function '%s'",
						instr.Label,
						fn.Name,
					)
				}
				at := e.JmpRel32()
				patches = append(patches, labelPatch{at: at, label: instr.Label})
			case ir.IRJmpIfZero:
				if instr.Label < 0 {
					return fmt.Errorf(
						"x64 backend: negative label %d in function '%s'",
						instr.Label,
						fn.Name,
					)
				}
				if native == nil {
					if err := pop(1); err != nil {
						return err
					}
					e.PopRax()
				}
				e.TestEaxEax()
				at, err := profile.branch(0x84, machineOp.Source) // JZ
				if err != nil {
					return err
				}
				patches = append(patches, labelPatch{at: at, label: instr.Label})
			case ir.IRTrap:
				e.Emit(0x0f, 0x0b) // ud2
				stackDepth = 0
			case ir.IRReturn:
				if !simpleReturn {
					if err := pop(fn.ReturnSlots); err != nil {
						return err
					}
				}
				if x64abi.UsesCallerReturnBuffer(fn.ReturnSlots) {
					e.MovRdiFromRbpDisp(x64abi.CallerReturnBufferLocalOffset(fn))
					for i := fn.ReturnSlots - 1; i >= 0; i-- {
						e.PopRax()
						e.MovMem64RdiDispRax(int32((fn.ReturnSlots - 1 - i) * 8))
					}
				} else if !simpleReturn {
					x64abi.PopPrivateReturn(e, fn.ReturnSlots)
				}
				if err := emitMainRuntimeHeapTelemetryFlush(); err != nil {
					return err
				}
				if native != nil {
					native.restore()
				}
				e.ReturnDebugFrame()
			case ir.IRAllocBytes, ir.IRDropOwned,
				ir.IRReleaseAllocation, ir.IRMakeSliceU8,
				ir.IRMakeSliceU16, ir.IRMakeSliceI32,
				ir.IRCollectionMakeV1, ir.IRRegionEnter,
				ir.IRRegionMakeSliceU8, ir.IRRegionMakeSliceU16,
				ir.IRRegionMakeSliceI32, ir.IRRegionReset,
				ir.IRStackSliceU8, ir.IRStackSliceU16,
				ir.IRStackSliceI32, ir.IRRawSliceFromParts,
				ir.IRSliceWindow, ir.IRSlicePrefix,
				ir.IRSliceSuffix, ir.IRIndexLoadI32,
				ir.IRIndexLoadU8, ir.IRIndexLoadU16,
				ir.IRIndexLoadI32Unchecked, ir.IRIndexLoadU8Unchecked,
				ir.IRIndexLoadU16Unchecked, ir.IRCollectionLoadV1,
				ir.IRCollectionSwap, ir.IRCollectionTransfer,
				ir.IRCollectionSlotLive, ir.IRCollectionDropPrefix,
				ir.IRCollectionTakeV1, ir.IRCollectionPutV1,
				ir.IRIndexStoreI32, ir.IRIndexStoreU8,
				ir.IRIndexStoreU16, ir.IRIslandNew,
				ir.IRIslandMakeSliceU8, ir.IRIslandMakeSliceU16,
				ir.IRIslandMakeSliceI32, ir.IRIslandFree,
				ir.IRIslandReset:
				if err := emitAllocationInstruction(
					abi,
					callPatches,
					e,
					ensureRuntimeHeapTelemetryState,
					ensureSmallHeapState,
					fn,
					functionTempRegionBaseOffset,
					functionTempRegionSizeOffset,
					functionTempRegionSlots,
					importPatches,
					instr,
					leaPatches,
					localSlotOffset,
					opt,
					pointerWidthBytes,
					pop,
					push,
					&smallHeapCalls,
					&stackDepth,
				); err != nil {
					return err
				}
			case ir.IRCapIO:
				e.MovEaxImm32(0xC10)
				e.PushRax()
				push(1)
			case ir.IRCapMem:
				e.MovEaxImm32(0xC11)
				e.PushRax()
				push(1)
			case ir.IRMemReadI32:
				if err := pop(2); err != nil {
					return err
				}
				e.PopRdx()
				e.PopRax()
				if err := guardAllocationBaseRawAccess(4); err != nil {
					return err
				}
				e.MovEaxFromRaxPtr()
				e.PushRax()
				push(1)
			case ir.IRMemWriteI32:
				if err := pop(3); err != nil {
					return err
				}
				e.PopRdx()
				e.PopR8()
				e.PopRax()
				if err := guardAllocationBaseRawAccess(4); err != nil {
					return err
				}
				e.MovRdiRax()
				e.MovMem32RdiDispR8d(0)
				e.PushR8()
				push(1)
			case ir.IRMemReadU8:
				if err := pop(2); err != nil {
					return err
				}
				e.PopRdx()
				e.PopRax()
				if err := guardAllocationBaseRawAccess(1); err != nil {
					return err
				}
				e.MovzxEaxBytePtrRax()
				e.PushRax()
				push(1)
			case ir.IRMemWriteU8:
				if err := pop(3); err != nil {
					return err
				}
				e.PopRdx()
				e.PopR8()
				e.PopRax()
				if err := guardAllocationBaseRawAccess(1); err != nil {
					return err
				}
				e.MovMem8RaxPtrR8b()
				e.PushR8()
				push(1)
			case ir.IRMemReadPtr:
				if err := pop(2); err != nil {
					return err
				}
				e.PopRdx()
				e.PopRax()
				if err := guardAllocationBaseRawAccess(pointerWidthBytes); err != nil {
					return err
				}
				emitPointerLoad()
				e.PushRax()
				push(1)
			case ir.IRMemWritePtr:
				if err := pop(3); err != nil {
					return err
				}
				e.PopRdx()
				e.PopR8()
				e.PopRax()
				if err := guardAllocationBaseRawAccess(pointerWidthBytes); err != nil {
					return err
				}
				emitPointerStore()
				e.PushR8()
				push(1)
			case ir.IRMemWriteArchPtr:
				if err := pop(3); err != nil {
					return err
				}
				e.PopRdx()
				e.PopR8()
				e.PopRax()
				if err := guardAllocationBaseRawAccess(registerWidthBytes); err != nil {
					return err
				}
				emitArchPointerStore()
				e.PushR8()
				push(1)
			case ir.IRAtomicLoadPtr, ir.IRAtomicStorePtr, ir.IRAtomicExchangePtr,
				ir.IRAtomicFetchAddPtr, ir.IRAtomicFetchSubPtr,
				ir.IRAtomicFetchAndPtr, ir.IRAtomicFetchOrPtr, ir.IRAtomicFetchXorPtr,
				ir.IRAtomicCompareExchangePtr,
				ir.IRAtomicFenceSeqCst, ir.IRAtomicFenceRelaxed,
				ir.IRAtomicFenceAcquire, ir.IRAtomicFenceRelease, ir.IRAtomicFenceAcqRel,
				ir.IRAtomicLoadI32, ir.IRAtomicStoreI32, ir.IRAtomicExchangeI32,
				ir.IRAtomicCompareExchangeI32, ir.IRAtomicFetchAddI32,
				ir.IRAtomicFetchSubI32, ir.IRAtomicFetchAndI32,
				ir.IRAtomicFetchOrI32, ir.IRAtomicFetchXorI32,
				ir.IRAtomicLoadI64, ir.IRAtomicStoreI64, ir.IRAtomicExchangeI64,
				ir.IRAtomicCompareExchangeI64, ir.IRAtomicFetchAddI64,
				ir.IRAtomicFetchSubI64, ir.IRAtomicFetchAndI64,
				ir.IRAtomicFetchOrI64, ir.IRAtomicFetchXorI64,
				ir.IRAtomicLoadI8, ir.IRAtomicStoreI8, ir.IRAtomicExchangeI8,
				ir.IRAtomicCompareExchangeI8, ir.IRAtomicFetchAddI8,
				ir.IRAtomicFetchSubI8, ir.IRAtomicFetchAndI8,
				ir.IRAtomicFetchOrI8, ir.IRAtomicFetchXorI8,
				ir.IRAtomicLoadI16, ir.IRAtomicStoreI16, ir.IRAtomicExchangeI16,
				ir.IRAtomicCompareExchangeI16, ir.IRAtomicFetchAddI16,
				ir.IRAtomicFetchSubI16, ir.IRAtomicFetchAndI16,
				ir.IRAtomicFetchOrI16, ir.IRAtomicFetchXorI16:
				ops := atomicOps
				if instr.HasMemoryRawBounds {
					ops.guardAllocationBaseRawAccess = func(width int32) error {
						// Atomics pop the capability into RDX. The exact bounds
						// guard expects it in RCX and a separate byte offset.
						e.PushRdx()
						e.PopRcx()
						e.MovEdxImm32(0)
						// The compare-exchange operand in R9 stays live.
						e.PushR9()
						push(1)
						if err := guardMemoryRawBorrowAccess(instr, width, true); err != nil {
							return err
						}
						e.PopR9()
						return pop(1)
					}
				}
				if err := emitAtomicInstr(e, instr, ops); err != nil {
					return err
				}
			case ir.IRMemReadI32Offset:
				if err := pop(3); err != nil {
					return err
				}
				e.PopRcx()
				e.PopRdx()
				e.PopRax()
				if err := guardRawOffsetAccess(instr, 4); err != nil {
					return err
				}
				e.MovEaxFromRaxPtr()
				e.PushRax()
				push(1)
			case ir.IRMemWriteI32Offset:
				if err := pop(4); err != nil {
					return err
				}
				e.PopRcx()
				e.PopR8()
				e.PopRdx()
				e.PopRax()
				if err := guardRawOffsetAccess(instr, 4); err != nil {
					return err
				}
				e.MovRdiRax()
				e.MovMem32RdiDispR8d(0)
				e.PushR8()
				push(1)
			case ir.IRMemReadU8Offset:
				if err := pop(3); err != nil {
					return err
				}
				e.PopRcx()
				e.PopRdx()
				e.PopRax()
				if err := guardRawOffsetAccess(instr, 1); err != nil {
					return err
				}
				e.MovzxEaxBytePtrRax()
				e.PushRax()
				push(1)
			case ir.IRMemWriteU8Offset:
				if err := pop(4); err != nil {
					return err
				}
				e.PopRcx()
				e.PopR8()
				e.PopRdx()
				e.PopRax()
				if err := guardRawOffsetAccess(instr, 1); err != nil {
					return err
				}
				e.MovMem8RaxPtrR8b()
				e.PushR8()
				push(1)
			case ir.IRMemReadPtrOffset:
				if err := pop(3); err != nil {
					return err
				}
				e.PopRcx()
				e.PopRdx()
				e.PopRax()
				if err := guardRawOffsetAccess(instr, pointerWidthBytes); err != nil {
					return err
				}
				emitPointerLoad()
				e.PushRax()
				push(1)
			case ir.IRMemWritePtrOffset:
				if err := pop(4); err != nil {
					return err
				}
				e.PopRcx()
				e.PopR8()
				e.PopRdx()
				e.PopRax()
				if err := guardRawOffsetAccess(instr, pointerWidthBytes); err != nil {
					return err
				}
				emitPointerStore()
				e.PushR8()
				push(1)
			case ir.IRMemWriteArchPtrOffset:
				if err := pop(4); err != nil {
					return err
				}
				e.PopRcx()
				e.PopR8()
				e.PopRdx()
				e.PopRax()
				if err := guardRawOffsetAccess(instr, registerWidthBytes); err != nil {
					return err
				}
				emitArchPointerStore()
				e.PushR8()
				push(1)
			case ir.IRPtrAdd:
				if err := pop(3); err != nil {
					return err
				}
				e.PopRcx()
				e.PopRdx()
				e.PopRax()
				if err := guardRawOffsetAccess(instr, 1); err != nil {
					return err
				}
				e.PushRax()
				push(1)
			case ir.IRMmioReadI32:
				if err := pop(2); err != nil {
					return err
				}
				e.PopRdx()
				e.PopRax()
				e.MovEaxFromRaxPtr()
				e.PushRax()
				push(1)
			case ir.IRMmioWriteI32:
				if err := pop(3); err != nil {
					return err
				}
				e.PopRdx()
				e.PopRcx()
				e.PopRax()
				e.MovMem32RaxPtrEcx()
				e.PushRcx()
				push(1)
			case ir.IRMemoryV2Init:
				leaPos := e.LeaRaxRipDisp()
				*leaPatches = append(
					*leaPatches,
					x64obj.LeaPatch{
						At:        leaPos,
						DataIndex: ensureMemoryBindingState(),
						Mutable:   true,
					},
				)
				e.PushRax()
				push(1)
				if err := abi.EmitCall(e, ir.IRInstr{
					Kind:     ir.IRCall,
					Name:     runtimeabi.MemoryRuntimeInitV2Symbol,
					ArgSlots: 1,
					RetSlots: 1,
				}, &stackDepth, callPatches); err != nil {
					return err
				}
			case ir.IRMemoryV2ProcessBinding:
				leaPos := e.LeaRaxRipDisp()
				*leaPatches = append(
					*leaPatches,
					x64obj.LeaPatch{
						At:        leaPos,
						DataIndex: ensureMemoryBindingState(),
						Mutable:   true,
					},
				)
				e.MovRdiRax()
				e.MovRaxFromRdiDisp(runtimeabi.MemoryDomainBindingDomainOffsetV1)
				e.PushRax()
				e.MovRaxFromRdiDisp(runtimeabi.MemoryDomainBindingAuthorityOffsetV1)
				e.PushRax()
				push(2)
			case ir.IRSymAddr:
				if instr.CAddress {
					if err := emitCAddress(e, instr.Name, callPatches); err != nil {
						return err
					}
					push(1)
					break
				}
				if instr.Name == "" {
					return fmt.Errorf(
						"x64 backend: symbol address is missing name in function '%s'",
						fn.Name,
					)
				}
				leaPos := e.LeaRaxRipDisp()
				*callPatches = append(
					*callPatches,
					x64obj.CallPatch{
						At:   leaPos,
						Name: instr.Name,
						Kind: x64obj.PatchFuncAddrRel32,
					},
				)
				e.PushRax()
				push(1)
			case ir.IRShadowStackToken:
				if err := pop(1); err != nil {
					return err
				}
				sysv, ok := abi.(*x64abi.SysVUnix)
				if !ok || !sysv.ShadowStackSwitch {
					// The internal self-host runtime source is shared by all x64
					// targets. Legacy context switches ignore the second context
					// slot, so consume the requested byte count and materialize a
					// null token without invoking a foreign syscall.
					e.PopRax()
					e.XorEaxEax()
					e.PushRax()
					push(1)
					break
				}
				if sysv.SysMapShadowStack == 0 {
					return fmt.Errorf("shadow_stack_token: missing Linux syscall binding")
				}
				e.PopRsi()
				e.MovEdiImm32(0)
				e.MovEdxImm32(1)
				e.MovEaxImm32(sysv.SysMapShadowStack)
				e.Syscall()
				e.Emit(0x48, 0x3d, 0x01, 0xf0, 0xff, 0xff) // cmp rax,-4095
				failedAt := e.JaeRel32()
				e.AddRaxRsi()
				e.AddRaxImm32(-8)
				doneAt := e.JmpRel32()
				failedOff := len(e.Buf)
				if err := abi.EmitExit(e, 1, 0, importPatches); err != nil {
					return err
				}
				doneOff := len(e.Buf)
				if err := x64.PatchRel32(e.Buf, failedAt, failedOff); err != nil {
					return err
				}
				if err := x64.PatchRel32(e.Buf, doneAt, doneOff); err != nil {
					return err
				}
				e.PushRax()
				push(1)
			case ir.IRCtxSwitch:
				if err := pop(3); err != nil {
					return err
				}

				switch abi.(type) {
				case *x64abi.SysVUnix:
					e.PopR8()  // cap.mem (unused)
					e.PopRsi() // to_rsp_slot
					e.PopRdi() // from_rsp_slot
				case *x64abi.Win64:
					e.PopR8()  // cap.mem (unused)
					e.PopRdx() // to_rsp_slot
					e.PopRcx() // from_rsp_slot
				default:
					return fmt.Errorf("ctx_switch: unsupported ABI")
				}

				switchLabel := newInternalLabel()
				contLabel := newInternalLabel()

				if _, ok := abi.(*x64abi.Win64); ok {
					e.SubRspImm32(32)
				}
				callAt := e.CallRel32()
				patches = append(patches, labelPatch{at: callAt, label: switchLabel})

				if _, ok := abi.(*x64abi.Win64); ok {
					e.AddRspImm32(32)
				}
				e.XorEaxEax()
				e.PushRax()
				push(1)
				jmpAt := e.JmpRel32()
				patches = append(patches, labelPatch{at: jmpAt, label: contLabel})

				labelOffsets[switchLabel] = len(e.Buf)
				switch concreteABI := abi.(type) {
				case *x64abi.SysVUnix:
					if concreteABI.ShadowStackSwitch {
						resumeLabel := newInternalLabel()
						if err := emitLinuxShadowStackContextSwitch(
							e,
							resumeLabel,
							&patches,
						); err != nil {
							return err
						}
						labelOffsets[resumeLabel] = len(e.Buf)
						e.Ret()
					} else {
						resumeLabel := newInternalLabel()
						emitLegacySysVContextSwitchV2(e, resumeLabel, &patches)
						labelOffsets[resumeLabel] = len(e.Buf)
						e.Ret()
					}
				case *x64abi.Win64:
					e.PushRbx()
					e.PushRbp()
					e.PushRdi()
					e.PushRsi()
					e.PushR12()
					e.PushR13()
					e.PushR14()
					e.PushR15()
					e.MovRdiRcx()
					e.MovMem64RdiDispRsp(0)
					e.MovRdiRdx()
					e.MovRspFromRdiDisp(0)
					e.PopR15()
					e.PopR14()
					e.PopR13()
					e.PopR12()
					e.PopRsi()
					e.PopRdi()
					e.PopRbp()
					e.PopRbx()
					e.Ret()
				}

				labelOffsets[contLabel] = len(e.Buf)
			default:
				return fmt.Errorf("unsupported IR instruction")
			}
		}

		if err := finish(); err != nil {
			return err
		}
		// A referenced terminal label has no instruction of its own. Without a
		// guard, its branch lands at the first byte after this function (or at a
		// private helper appended below). Make that otherwise invalid fallthrough
		// a real in-function trap before resolving the label patches. Explicit
		// returns already emit RET and need no new instruction.
		terminalAt := len(e.Buf)
		for _, patch := range patches {
			if target, ok := labelOffsets[patch.label]; ok && target == terminalAt {
				e.Emit(0x0f, 0x0b) // ud2
				break
			}
		}

		if indexTrapLabel != 0 {
			labelOffsets[indexTrapLabel] = len(e.Buf)
			if e.NativeFaultDiagnostics {
				e.EmitFaultCall(faultabi.Bounds)
			} else if err := abi.EmitExit(e, 1, 0, importPatches); err != nil {
				return err
			}
			e.Emit(0x0f, 0x0b) // the exit must not reach the next code origin
		}

		if len(smallHeapCalls) > 0 {
			helperOff := len(e.Buf)
			if e.DebugFunction != nil {
				e.DebugFunction.Size = helperOff - e.DebugFunction.Start
			}
			stateIndex := ensureSmallHeapState()
			if err := emitSmallHeapAllocatorHelper(
				e,
				abi,
				stackDepth,
				importPatches,
				leaPatches,
				stateIndex,
				ensureSmallHeapFailureDiagnostic(),
			); err != nil {
				return err
			}
			for _, at := range smallHeapCalls {
				if err := x64.PatchRel32(e.Buf, at, helperOff); err != nil {
					return err
				}
			}
		}

		for _, patch := range patches {
			target, ok := labelOffsets[patch.label]
			if !ok {
				return fmt.Errorf("unknown label %d", patch.label)
			}
			if err := x64.PatchRel32(e.Buf, patch.at, target); err != nil {
				return err
			}
		}

		return nil
	}
}
