package linux_x86

import (
	"fmt"
	"sort"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/backend/x86assembly"
	"tetra_language/compiler/internal/backend/x86device"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/runtimeabi"
)

func buildObject(
	funcs []ir.IRFunc,
	dataPrefix [][]byte,
	opt x64.CodegenOptions,
) (*tobj.Object, error) {
	if len(funcs) == 0 {
		return nil, fmt.Errorf("missing IR functions")
	}
	functionSigs := make(map[string]ir.IRFunc, len(funcs))
	for _, fn := range funcs {
		if fn.Name == "" {
			return nil, fmt.Errorf("function name is empty")
		}
		if err := ir.RejectSynchronousAsyncFallbackV1("linux-x86", fn); err != nil {
			return nil, err
		}
		if ir.UsesCABI(fn) {
			return nil, fmt.Errorf("extern C requires a native x64 C ABI target")
		}
		if fn.ParamSlots < 0 || fn.LocalSlots < 0 || fn.LocalSlots < fn.ParamSlots ||
			fn.ReturnSlots < 0 {
			return nil, fmt.Errorf("function '%s' has invalid slots", fn.Name)
		}
		if _, exists := functionSigs[fn.Name]; exists {
			return nil, fmt.Errorf("duplicate function '%s'", fn.Name)
		}
		functionSigs[fn.Name] = fn
	}

	e := &emitter{freestanding: opt.Freestanding}
	symbolOffsets := make(map[string]int)
	symbolSigs := make(map[string]ir.IRFunc)
	var callPatches []callPatch
	var dataPatches []dataPatch
	var funcAddrPatches []funcAddrPatch
	dataBlobs := make([][]byte, 0, len(dataPrefix))
	dataBlobs = append(dataBlobs, dataPrefix...)
	scalarTrapReturnedDataIndex := -1
	if !opt.Freestanding && scalarTrapNeededV1(funcs) {
		contract := runtimeabi.ScalarTrapContractV1()
		dataBlobs = append(
			dataBlobs,
			append([]byte(nil), contract.ReturnedDiagnostic...),
		)
		scalarTrapReturnedDataIndex = len(dataBlobs) - 1
	}
	needI64DivHelper, needI64RemHelper := scalarI64HelpersNeededV1(funcs)
	for _, fn := range funcs {
		if err := validateLocalCallSignatures(fn, functionSigs); err != nil {
			return nil, err
		}
		symbolOffsets[fn.Name] = len(e.buf)
		symbolSigs[fn.Name] = fn
		if fn.ExportName != "" {
			if _, exists := symbolOffsets[fn.ExportName]; exists {
				return nil, fmt.Errorf("duplicate exported symbol '%s'", fn.ExportName)
			}
			symbolOffsets[fn.ExportName] = len(e.buf)
			symbolSigs[fn.ExportName] = fn
		}
		if err := emitFunc(
			e,
			fn,
			functionSigs,
			&callPatches,
			&dataPatches,
			&funcAddrPatches,
			&dataBlobs,
			opt,
			scalarTrapReturnedDataIndex,
		); err != nil {
			return nil, err
		}
	}
	for _, helper := range []struct {
		name      string
		remainder bool
		needed    bool
	}{
		{name: scalarI64DivHelperV1, needed: needI64DivHelper},
		{name: scalarI64RemHelperV1, remainder: true, needed: needI64RemHelper},
	} {
		if !helper.needed {
			continue
		}
		if _, exists := symbolOffsets[helper.name]; exists {
			return nil, fmt.Errorf("reserved scalar helper symbol collision %q", helper.name)
		}
		symbolOffsets[helper.name] = len(e.buf)
		symbolSigs[helper.name] = ir.IRFunc{
			Name: helper.name, ParamSlots: 4, ReturnSlots: 2,
		}
		if err := emitI64DivRemHelperV1(
			e,
			helper.remainder,
			&callPatches,
			&dataPatches,
			scalarTrapReturnedDataIndex,
		); err != nil {
			return nil, err
		}
	}

	names := make([]string, 0, len(symbolOffsets))
	for name := range symbolOffsets {
		names = append(names, name)
	}
	sort.Strings(names)
	symbols := make([]tobj.Symbol, 0, len(names))
	for _, name := range names {
		fn := symbolSigs[name]
		sym, err := symbolForIRFunc(name, symbolOffsets[name], fn)
		if err != nil {
			return nil, err
		}
		if opt.Freestanding && name == fn.ExportName {
			sym.NativeExport = true
		}
		symbols = append(symbols, sym)
	}

	dataOffsets := make([]int, len(dataBlobs))
	dataSize := 0
	for i, blob := range dataBlobs {
		dataOffsets[i] = dataSize
		dataSize += len(blob)
	}
	data := make([]byte, 0, dataSize)
	for _, blob := range dataBlobs {
		data = append(data, blob...)
	}
	validatePatchOffset := func(kind string, at int) error {
		if at < 0 || at+4 > len(e.buf) {
			return fmt.Errorf("invalid patch offset %d for %s", at, kind)
		}
		return nil
	}
	relocs := make(
		[]tobj.Reloc,
		0,
		len(callPatches)+len(dataPatches)+len(funcAddrPatches),
	)
	for _, patch := range callPatches {
		if err := validatePatchOffset("call", patch.at); err != nil {
			return nil, err
		}
		relocs = append(
			relocs,
			tobj.Reloc{
				Kind: tobj.RelocCallRel32,
				At:   uint32(patch.at),
				Name: patch.name,
			},
		)
	}
	for _, patch := range dataPatches {
		if err := validatePatchOffset("data", patch.at); err != nil {
			return nil, err
		}
		if patch.dataIndex < 0 || patch.dataIndex >= len(dataOffsets) {
			return nil, fmt.Errorf("invalid data patch index %d", patch.dataIndex)
		}
		relocs = append(relocs, tobj.Reloc{
			Kind:   tobj.RelocDataAbs32,
			At:     uint32(patch.at),
			Name:   "",
			Addend: uint32(dataOffsets[patch.dataIndex]),
		})
	}
	for _, patch := range funcAddrPatches {
		if err := validatePatchOffset("function address", patch.at); err != nil {
			return nil, err
		}
		if patch.name == "" {
			return nil, fmt.Errorf("function address patch name is empty")
		}
		relocs = append(relocs, tobj.Reloc{
			Kind:   tobj.RelocFuncAddrAbs32,
			At:     uint32(patch.at),
			Name:   patch.name,
			Addend: 0,
		})
	}
	return &tobj.Object{Code: e.buf, Data: data, Symbols: symbols, Relocs: relocs}, nil
}

func symbolForIRFunc(name string, offset int, fn ir.IRFunc) (tobj.Symbol, error) {
	sym := tobj.Symbol{
		Name:         name,
		Section:      tobj.SymbolSectionCodeV1,
		Offset:       uint32(offset),
		HasSignature: true,
		ParamSlots:   physicalScalarWordCountV1(fn.ParamScalarKinds, fn.ParamSlots),
		ReturnSlots:  physicalScalarWordCountV1(fn.ReturnScalarKinds, fn.ReturnSlots),
	}
	if fn.ContractDigest == "" {
		if fn.RequiresContractDigest {
			return tobj.Symbol{}, fmt.Errorf(
				"function '%s' missing contract digest",
				fn.Name,
			)
		}
	} else {
		digest, err := tobj.ParseContractDigest(fn.ContractDigest)
		if err != nil {
			return tobj.Symbol{}, fmt.Errorf(
				"function '%s' contract digest: %w",
				fn.Name,
				err,
			)
		}
		sym.HasContractDigest = true
		sym.ContractDigest = digest
	}
	if fn.CallABIDigest == "" {
		if fn.RequiresCallABIDigest {
			return tobj.Symbol{}, fmt.Errorf(
				"function '%s' missing call ABI digest",
				fn.Name,
			)
		}
		return sym, nil
	}
	callABIDigest, err := tobj.ParseContractDigest(fn.CallABIDigest)
	if err != nil {
		return tobj.Symbol{}, fmt.Errorf(
			"function '%s' call ABI digest: %w",
			fn.Name,
			err,
		)
	}
	sym.HasCallABIDigest = true
	sym.CallABIDigest = callABIDigest
	return sym, nil
}

func validateLocalCallSignatures(
	fn ir.IRFunc,
	functionSigs map[string]ir.IRFunc,
) error {
	for _, instr := range fn.Instrs {
		if instr.Kind != ir.IRCall {
			continue
		}
		target, ok := functionSigs[instr.Name]
		if !ok {
			continue
		}
		if instr.ArgSlots != target.ParamSlots || instr.RetSlots != target.ReturnSlots {
			return fmt.Errorf(
				"function '%s' call %q ABI mismatch args=%d rets=%d want args=%d rets=%d",
				fn.Name,
				instr.Name,
				instr.ArgSlots,
				instr.RetSlots,
				target.ParamSlots,
				target.ReturnSlots,
			)
		}
	}
	return nil
}

func emitFunc(
	e *emitter,
	fn ir.IRFunc,
	functionSigs map[string]ir.IRFunc,
	callPatches *[]callPatch,
	dataPatches *[]dataPatch,
	funcAddrPatches *[]funcAddrPatch,
	dataBlobs *[][]byte,
	opt x64.CodegenOptions,
	scalarTrapReturnedDataIndex int,
) error {
	if fn.Driver.Naked {
		code, err := x86assembly.Naked(fn, 32)
		e.emit(code...)
		return err
	}
	if fn.ParamSlots < 0 || fn.LocalSlots < fn.ParamSlots || fn.ReturnSlots < 0 {
		return fmt.Errorf("x86 backend: function '%s' has invalid slots", fn.Name)
	}
	labelOffsets := make(map[int]int)
	var patches []labelPatch
	stackDepth := 0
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
				"x86 backend: local slot %d out of bounds in function '%s' (locals=%d)",
				slot,
				fn.Name,
				fn.LocalSlots,
			)
		}
		return -int32((slot + 1) * 8), nil
	}

	e.pushEbp()
	e.movEbpEsp()
	localSize := alignUp(fn.LocalSlots*8, 16)
	if localSize > 0 {
		e.subEspImm32(int32(localSize))
	}
	physicalParamWord := 0
	for i := 0; i < fn.ParamSlots; i++ {
		dst, err := localSlotOffset(i)
		if err != nil {
			return err
		}
		e.movEaxFromEbpDisp(int32(8 + physicalParamWord*4))
		e.movMemEbpDispEax(dst)
		physicalParamWord++
		if scalarKindAtV1(fn.ParamScalarKinds, i) == ir.IRScalarI64V1 {
			e.movEaxFromEbpDisp(int32(8 + physicalParamWord*4))
			e.movMemEbpDispEax(dst + 4)
			physicalParamWord++
		} else {
			e.movMemEbpDispImm32(dst+4, 0)
		}
	}
	for i := fn.ParamSlots; i < fn.LocalSlots; i++ {
		dst, err := localSlotOffset(i)
		if err != nil {
			return err
		}
		e.movMemEbpDispImm32(dst, 0)
		e.movMemEbpDispImm32(dst+4, 0)
	}

	for _, instr := range fn.Instrs {
		switch instr.Kind {
		case ir.IRWrite:
			if err := emitWrite(e, pop); err != nil {
				return err
			}
		case ir.IRStrLit:
			if dataBlobs == nil {
				return fmt.Errorf(
					"x86 backend: missing data blobs for string literal in function '%s'",
					fn.Name,
				)
			}
			if len(instr.Str) == 0 {
				e.movEaxImm32(0)
				e.pushEax()
				e.pushEax()
				push(2)
				continue
			}
			at := e.movEaxImm32Patch()
			*dataPatches = append(
				*dataPatches,
				dataPatch{at: at, dataIndex: len(*dataBlobs)},
			)
			*dataBlobs = append(*dataBlobs, instr.Str)
			e.pushEax()
			e.movEaxImm32(uint32(len(instr.Str)))
			e.pushEax()
			push(2)
		case ir.IRConstI32:
			e.movEaxImm32(uint32(instr.Imm))
			e.pushEax()
			push(1)
		case ir.IRConstU32:
			e.movEaxImm32(uint32(instr.Imm64))
			e.pushEax()
			push(1)
		case ir.IRConstI64:
			e.movEaxImm32(uint32(instr.Imm64))
			e.pushEax()
			e.movEaxImm32(uint32(instr.Imm64 >> 32))
			e.pushEax()
			push(2)
		case ir.IRLoadLocal:
			off, err := localSlotOffset(instr.Local)
			if err != nil {
				return err
			}
			e.movEaxFromEbpDisp(off)
			e.pushEax()
			push(1)
			if scalarKindAtV1(fn.LocalScalarKinds, instr.Local) == ir.IRScalarI64V1 {
				e.movEaxFromEbpDisp(off + 4)
				e.pushEax()
				push(1)
			}
		case ir.IRStoreLocal:
			off, err := localSlotOffset(instr.Local)
			if err != nil {
				return err
			}
			if scalarKindAtV1(fn.LocalScalarKinds, instr.Local) == ir.IRScalarI64V1 {
				if err := pop(2); err != nil {
					return err
				}
				e.popEdx()
				e.popEax()
				e.movMemEbpDispEax(off)
				e.movMemEbpDispEdx(off + 4)
			} else {
				if err := pop(1); err != nil {
					return err
				}
				e.popEax()
				e.movMemEbpDispEax(off)
				e.movMemEbpDispImm32(off+4, 0)
			}
		case ir.IRLoadGlobal:
			if instr.Local < 0 {
				return fmt.Errorf(
					"x86 backend: global slot %d out of bounds in function '%s'",
					instr.Local,
					fn.Name,
				)
			}
			at := e.movEaxFromAbs32()
			*dataPatches = append(
				*dataPatches,
				dataPatch{at: at, dataIndex: instr.Local},
			)
			e.pushEax()
			push(1)
		case ir.IRStoreGlobal:
			if instr.Local < 0 {
				return fmt.Errorf(
					"x86 backend: global slot %d out of bounds in function '%s'",
					instr.Local,
					fn.Name,
				)
			}
			if err := pop(1); err != nil {
				return err
			}
			e.popEax()
			at := e.movAbs32FromEax()
			*dataPatches = append(
				*dataPatches,
				dataPatch{at: at, dataIndex: instr.Local},
			)
		case ir.IRAddI32, ir.IRAddU32:
			if err := pop(2); err != nil {
				return err
			}
			e.popEcx()
			e.popEax()
			e.addEaxEcx()
			e.pushEax()
			push(1)
		case ir.IRSubI32, ir.IRSubU32:
			if err := pop(2); err != nil {
				return err
			}
			e.popEcx()
			e.popEax()
			e.subEaxEcx()
			e.pushEax()
			push(1)
		case ir.IRNegI32:
			if err := pop(1); err != nil {
				return err
			}
			e.popEax()
			e.negEax()
			e.pushEax()
			push(1)
		case ir.IRMulI32, ir.IRMulU32:
			if err := pop(2); err != nil {
				return err
			}
			e.popEcx()
			e.popEax()
			e.imulEaxEcx()
			e.pushEax()
			push(1)
		case ir.IRDivI32, ir.IRModI32, ir.IRDivU32, ir.IRModU32:
			if err := emitScalarDivRem32V1(
				e,
				instr.Kind == ir.IRDivU32 || instr.Kind == ir.IRModU32,
				instr.Kind == ir.IRModI32 || instr.Kind == ir.IRModU32,
				pop,
				push,
				callPatches,
				dataPatches,
				scalarTrapReturnedDataIndex,
			); err != nil {
				return err
			}
		case ir.IRAddI64, ir.IRSubI64, ir.IRMulI64:
			if err := emitScalarI64BinaryV1(e, instr.Kind, pop, push); err != nil {
				return err
			}
		case ir.IRNegI64:
			if err := emitScalarI64NegV1(e, pop, push); err != nil {
				return err
			}
		case ir.IRDivI64, ir.IRModI64:
			if err := emitScalarI64DivRemCallV1(
				e,
				instr.Kind == ir.IRModI64,
				pop,
				push,
				callPatches,
			); err != nil {
				return err
			}
		case ir.IRCmpEqI32,
			ir.IRCmpLtI32,
			ir.IRCmpGtI32,
			ir.IRCmpGeI32,
			ir.IRCmpLeI32,
			ir.IRCmpNeI32,
			ir.IRCmpEqU32,
			ir.IRCmpLtU32,
			ir.IRCmpGtU32,
			ir.IRCmpGeU32,
			ir.IRCmpLeU32,
			ir.IRCmpNeU32:
			if err := emitCmp(e, instr.Kind, pop); err != nil {
				return err
			}
			push(1)
		case ir.IRCmpEqI64, ir.IRCmpLtI64, ir.IRCmpGtI64,
			ir.IRCmpGeI64, ir.IRCmpLeI64, ir.IRCmpNeI64:
			if err := emitScalarI64CompareV1(e, instr.Kind, pop, push); err != nil {
				return err
			}
		case ir.IRTestBitI64:
			if instr.Imm < 0 || instr.Imm > 63 {
				return fmt.Errorf("x86 scalar bit index %d out of range", instr.Imm)
			}
			if err := pop(2); err != nil {
				return err
			}
			e.popEdx()
			e.popEax()
			if instr.Imm >= 32 {
				e.movEaxImm32(0)
				e.emit(0x89, 0xD0) // mov eax, edx
			}
			e.andEaxImm32(uint32(1) << uint(instr.Imm&31))
			e.setccAl(0x95)
			e.movzxEaxAl()
			e.pushEax()
			push(1)
		case ir.IRI64FromI32, ir.IRI64FromU32:
			if err := pop(1); err != nil {
				return err
			}
			e.popEax()
			if instr.Kind == ir.IRI64FromI32 {
				e.cdq()
			} else {
				e.xorEdxEdx()
			}
			e.pushEax()
			e.pushEdx()
			push(2)
		case ir.IRI32FromI64Optional, ir.IRI32FromU32Optional,
			ir.IRU32FromI32Optional, ir.IRU32FromI64Optional:
			if err := emitOptionalScalarConversionV1(e, instr.Kind, pop, push); err != nil {
				return err
			}
		case ir.IRLabel:
			if instr.Label < 0 {
				return fmt.Errorf(
					"x86 backend: negative label %d in function '%s'",
					instr.Label,
					fn.Name,
				)
			}
			if _, exists := labelOffsets[instr.Label]; exists {
				return fmt.Errorf(
					"x86 backend: duplicate label %d in function '%s'",
					instr.Label,
					fn.Name,
				)
			}
			labelOffsets[instr.Label] = len(e.buf)
		case ir.IRJmp:
			if instr.Label < 0 {
				return fmt.Errorf(
					"x86 backend: negative label %d in function '%s'",
					instr.Label,
					fn.Name,
				)
			}
			at := e.jmpRel32()
			patches = append(patches, labelPatch{at: at, label: instr.Label})
		case ir.IRJmpIfZero:
			if instr.Label < 0 {
				return fmt.Errorf(
					"x86 backend: negative label %d in function '%s'",
					instr.Label,
					fn.Name,
				)
			}
			if err := pop(1); err != nil {
				return err
			}
			e.popEax()
			e.testEaxEax()
			at := e.jzRel32()
			patches = append(patches, labelPatch{at: at, label: instr.Label})
		case ir.IRCall:
			var target *ir.IRFunc
			if resolved, ok := functionSigs[instr.Name]; ok {
				target = &resolved
			}
			if err := emitCall(e, fn, instr, target, pop, push, callPatches); err != nil {
				return err
			}
		case ir.IRSymAddr:
			if instr.Name == "" {
				return fmt.Errorf(
					"x86 backend: symbol address is missing name in function '%s'",
					fn.Name,
				)
			}
			at := e.movEaxImm32Patch()
			*funcAddrPatches = append(
				*funcAddrPatches,
				funcAddrPatch{at: at, name: instr.Name},
			)
			e.pushEax()
			push(1)
		case ir.IRAllocBytes:
			if err := emitAllocBytes(e, pop, push); err != nil {
				return err
			}
		case ir.IRMakeSliceU8, ir.IRMakeSliceU16, ir.IRMakeSliceI32:
			if err := emitMakeSlice(e, instr.Kind, pop, push); err != nil {
				return err
			}
		case ir.IRRawSliceFromParts:
			if err := emitRawSliceFromParts(e, instr.RawSliceInputSlots(), pop, push); err != nil {
				return err
			}
		case ir.IRSliceWindow, ir.IRSlicePrefix, ir.IRSliceSuffix:
			if err := emitSliceView(e, instr.Kind, byte(instr.Imm), pop, push); err != nil {
				return err
			}
		case ir.IRIslandNew:
			if err := emitIslandNew(e, pop, push, opt); err != nil {
				return err
			}
		case ir.IRIslandMakeSliceU8, ir.IRIslandMakeSliceU16, ir.IRIslandMakeSliceI32:
			if err := emitIslandMakeSlice(e, instr.Kind, pop, push); err != nil {
				return err
			}
		case ir.IRIslandFree:
			if err := emitIslandFree(e, pop, opt); err != nil {
				return err
			}
		case ir.IRIslandReset:
			if err := emitIslandReset(e, pop, push, opt); err != nil {
				return err
			}
		case ir.IRIndexLoadI32, ir.IRIndexLoadU8, ir.IRIndexLoadU16,
			ir.IRIndexLoadI32Unchecked, ir.IRIndexLoadU8Unchecked, ir.IRIndexLoadU16Unchecked:
			if err := emitIndexLoad(e, instr.Kind, pop, push); err != nil {
				return err
			}
		case ir.IRIndexStoreI32, ir.IRIndexStoreU8, ir.IRIndexStoreU16:
			if err := emitIndexStore(e, instr.Kind, pop); err != nil {
				return err
			}
		case ir.IRCapMem, ir.IRCapIO:
			e.movEaxImm32(1)
			e.pushEax()
			push(1)
		case ir.IRMemReadI32, ir.IRMemReadU8, ir.IRMemReadPtr:
			if err := emitRawMemoryRead(e, instr.Kind, pop, push); err != nil {
				return err
			}
		case ir.IRMemWriteI32, ir.IRMemWriteU8, ir.IRMemWritePtr, ir.IRMemWriteArchPtr:
			if err := emitRawMemoryWrite(e, instr.Kind, pop, push); err != nil {
				return err
			}
		case ir.IRMemReadI32Offset, ir.IRMemReadU8Offset, ir.IRMemReadPtrOffset:
			if err := emitRawMemoryOffsetRead(e, instr.Kind, pop, push); err != nil {
				return err
			}
		case ir.IRMemWriteI32Offset,
			ir.IRMemWriteU8Offset,
			ir.IRMemWritePtrOffset,
			ir.IRMemWriteArchPtrOffset:
			if err := emitRawMemoryOffsetWrite(e, instr.Kind, pop, push); err != nil {
				return err
			}
		case ir.IRPtrAdd:
			if err := emitPtrAdd(e, pop, push); err != nil {
				return err
			}
		case ir.IRMmioReadI32:
			if err := emitMMIOReadI32(e, pop, push); err != nil {
				return err
			}
		case ir.IRMmioWriteI32:
			if err := emitMMIOWriteI32(e, pop, push); err != nil {
				return err
			}
		case ir.IRCtxSwitch:
			if err := emitCtxSwitch(e, pop, push); err != nil {
				return err
			}
		case ir.IRAtomicFenceSeqCst:
			e.mfenceCompat()
		case ir.IRAtomicFenceRelaxed,
			ir.IRAtomicFenceAcquire,
			ir.IRAtomicFenceRelease,
			ir.IRAtomicFenceAcqRel:
		case ir.IRAtomicLoadPtr, ir.IRAtomicLoadI32:
			if err := atomicLoad32(e, pop); err != nil {
				return err
			}
			push(1)
		case ir.IRAtomicStorePtr, ir.IRAtomicStoreI32:
			if err := atomicStore32(e, pop); err != nil {
				return err
			}
			push(1)
		case ir.IRAtomicExchangePtr, ir.IRAtomicExchangeI32:
			if err := atomicExchange32(e, pop); err != nil {
				return err
			}
			push(1)
		case ir.IRAtomicFetchAddPtr, ir.IRAtomicFetchAddI32:
			if err := atomicFetchAdd32(e, pop); err != nil {
				return err
			}
			push(1)
		case ir.IRAtomicFetchSubPtr, ir.IRAtomicFetchSubI32:
			if err := atomicFetchSub32(e, pop); err != nil {
				return err
			}
			push(1)
		case ir.IRAtomicCompareExchangePtr, ir.IRAtomicCompareExchangeI32:
			if err := atomicCompareExchange32(e, pop); err != nil {
				return err
			}
			push(1)
		case ir.IRAtomicFetchAndPtr, ir.IRAtomicFetchAndI32:
			if err := atomicFetchCASLoop32(e, pop, e.andEbxEcx); err != nil {
				return err
			}
			push(1)
		case ir.IRAtomicFetchOrPtr, ir.IRAtomicFetchOrI32:
			if err := atomicFetchCASLoop32(e, pop, e.orEbxEcx); err != nil {
				return err
			}
			push(1)
		case ir.IRAtomicFetchXorPtr, ir.IRAtomicFetchXorI32:
			if err := atomicFetchCASLoop32(e, pop, e.xorEbxEcx); err != nil {
				return err
			}
			push(1)
		case ir.IRAtomicLoadI8:
			if err := atomicLoad8(e, pop); err != nil {
				return err
			}
			push(1)
		case ir.IRAtomicLoadI16:
			if err := atomicLoad16(e, pop); err != nil {
				return err
			}
			push(1)
		case ir.IRAtomicStoreI8:
			if err := atomicStore8(e, pop); err != nil {
				return err
			}
			push(1)
		case ir.IRAtomicExchangeI8:
			if err := atomicExchange8(e, pop); err != nil {
				return err
			}
			push(1)
		case ir.IRAtomicStoreI16:
			if err := atomicStore16(e, pop); err != nil {
				return err
			}
			push(1)
		case ir.IRAtomicExchangeI16:
			if err := atomicExchange16(e, pop); err != nil {
				return err
			}
			push(1)
		case ir.IRAtomicFetchAddI8:
			if err := atomicFetchAdd8(e, pop); err != nil {
				return err
			}
			push(1)
		case ir.IRAtomicFetchAddI16:
			if err := atomicFetchAdd16(e, pop); err != nil {
				return err
			}
			push(1)
		case ir.IRAtomicFetchSubI8:
			if err := atomicFetchSub8(e, pop); err != nil {
				return err
			}
			push(1)
		case ir.IRAtomicFetchSubI16:
			if err := atomicFetchSub16(e, pop); err != nil {
				return err
			}
			push(1)
		case ir.IRAtomicCompareExchangeI8:
			if err := atomicCompareExchange8(e, pop); err != nil {
				return err
			}
			push(1)
		case ir.IRAtomicCompareExchangeI16:
			if err := atomicCompareExchange16(e, pop); err != nil {
				return err
			}
			push(1)
		case ir.IRAtomicFetchAndI8:
			if err := atomicFetchCASLoop8(e, pop, e.andDlCl); err != nil {
				return err
			}
			push(1)
		case ir.IRAtomicFetchOrI8:
			if err := atomicFetchCASLoop8(e, pop, e.orDlCl); err != nil {
				return err
			}
			push(1)
		case ir.IRAtomicFetchXorI8:
			if err := atomicFetchCASLoop8(e, pop, e.xorDlCl); err != nil {
				return err
			}
			push(1)
		case ir.IRAtomicFetchAndI16:
			if err := atomicFetchCASLoop16(e, pop, e.andDxCx); err != nil {
				return err
			}
			push(1)
		case ir.IRAtomicFetchOrI16:
			if err := atomicFetchCASLoop16(e, pop, e.orDxCx); err != nil {
				return err
			}
			push(1)
		case ir.IRAtomicFetchXorI16:
			if err := atomicFetchCASLoop16(e, pop, e.xorDxCx); err != nil {
				return err
			}
			push(1)
		case ir.IRInlineAssembly:
			if err := pop(instr.ArgSlots); err != nil {
				return err
			}
			code, err := x86assembly.Inline(instr.Assembly, 32)
			if err != nil {
				return fmt.Errorf("%s: %w", fn.Name, err)
			}
			e.emit(code...)
			push(instr.RetSlots)
		case ir.IRDeviceOperation, ir.IRRawLoad, ir.IRRawStore:
			n, results, _ := ir.StackEffect(&instr)
			if err := pop(n); err != nil {
				return err
			}
			var err error
			if instr.Kind == ir.IRDeviceOperation {
				err = x86device.Emit(instr, e.emit)
			} else {
				err = emitTypedRawAccess(e, instr)
			}
			if err != nil {
				return err
			}
			push(results)
		case ir.IRTrap:
			e.emit(0x0f, 0x0b) // ud2
			stackDepth = 0
		case ir.IRReturn:
			if err := emitReturn(e, fn, pop); err != nil {
				return err
			}
		default:
			return fmt.Errorf(
				"x86 backend: unsupported IR instruction %v in function '%s'",
				instr.Kind,
				fn.Name,
			)
		}
	}
	for _, patch := range patches {
		target, ok := labelOffsets[patch.label]
		if !ok {
			return fmt.Errorf(
				"x86 backend: missing label %d in function '%s'",
				patch.label,
				fn.Name,
			)
		}
		if err := e.patchRel32(patch.at, target); err != nil {
			return err
		}
	}
	return nil
}
