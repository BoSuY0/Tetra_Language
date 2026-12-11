package wasmcore

import (
	"bytes"
	"fmt"

	"tetra_language/compiler/codegen/backend/wasmscalar"
	"tetra_language/compiler/ir/model"
)

type ConstantPatch struct {
	Offset uint32
	Value  int32
}

type FunctionOptions struct {
	Write            func(body *bytes.Buffer, tempPtr, tempLen uint32)
	ScalarTrapImport uint32
	PresenterMemory  bool
	DevConstants     bool
	Patches          *[]ConstantPatch
	SymbolToken      func(string) uint32
	// CallResults enables live block operands. Values hold the Wasm types of internal results.
	CallResults  map[string]string
	vectorLocals wasmVectorLocals
	readLocals   []bool
}

func emitIndexBoundsCheck(body *bytes.Buffer, index, length int) {
	body.WriteByte(0x20) // local.get index
	WriteULEB(body, uint32(index))
	body.WriteByte(0x20) // local.get length
	WriteULEB(body, uint32(length))
	body.WriteByte(0x4f) // i32.ge_u
	body.WriteByte(0x04) // if
	body.WriteByte(0x40) // empty block type
	body.WriteByte(0x00) // unreachable
	body.WriteByte(0x0b) // end
}

func CompileFunction(
	fn Function,
	data *DataLayout,
	funcIndexByName map[string]uint32,
	opt FunctionOptions,
	heapGlobalIndex uint32,
) ([]byte, error) {
	if opt.SymbolToken == nil {
		opt.SymbolToken = SymbolToken
	}
	if fn.LocalSlots < fn.ParamSlots {
		return nil, fmt.Errorf("wasm backend: function '%s' has invalid local slots", fn.Name)
	}
	opt.readLocals = make([]bool, fn.LocalSlots)
	for _, instr := range fn.Instrs {
		if instr.Kind == ir.IRLoadLocal && instr.Local >= 0 && instr.Local < fn.LocalSlots {
			opt.readLocals[instr.Local] = true
		}
	}

	baseLocals := fn.LocalSlots - fn.ParamSlots
	tempPtr := fn.LocalSlots
	tempLen := fn.LocalSlots + 1
	tempIdx := fn.LocalSlots + 2
	tempVal := fn.LocalSlots + 3
	tempByteLen := fn.LocalSlots + 4
	pcLocal := fn.LocalSlots + 5

	var flow *wasmControlFlow
	for _, instr := range fn.Instrs {
		if instr.Kind == ir.IRLabel || instr.Kind == ir.IRJmp || instr.Kind == ir.IRJmpIfZero {
			var err error
			flow, err = verifyControlFlowStackModel(fn, opt.CallResults)
			if err != nil {
				return nil, err
			}
			break
		}
	}

	var body bytes.Buffer
	opt.vectorLocals = writeWasmFunctionLocalsV1(&body, fn, baseLocals, 6, flow)
	if flow != nil {
		return compileFunctionWithControlFlow(
			fn,
			flow,
			data,
			funcIndexByName,
			opt,
			heapGlobalIndex,
			tempPtr,
			tempLen,
			tempIdx,
			tempVal,
			tempByteLen,
			pcLocal,
			&body,
		)
	}

	stackDepth := 0
	terminated := false
	pop := func(n int, opname string) error {
		if stackDepth < n {
			return fmt.Errorf("wasm backend: stack underflow in '%s' (%s)", fn.Name, opname)
		}
		stackDepth -= n
		return nil
	}
	for _, instr := range fn.Instrs {
		switch instr.Kind {
		case ir.IRTrap:
			body.WriteByte(0x00) // unreachable
			stackDepth = 0
			terminated = true
		case ir.IRReturn:
			if err := pop(fn.ReturnSlots, "return"); err != nil {
				return nil, err
			}
			body.WriteByte(0x0f) // return
			stackDepth = 0
			terminated = true
		default:

			nextDepth, err := emitNonControlInstr(
				&body, fn, instr, data, funcIndexByName, opt, heapGlobalIndex,
				tempPtr, tempLen, tempIdx, tempVal, tempByteLen, stackDepth,
			)
			if err != nil {
				return nil, err
			}
			stackDepth = nextDepth
		}
	}

	if !terminated {
		if fn.ReturnSlots == 0 {
			body.WriteByte(0x0f) // return
		} else if stackDepth == fn.ReturnSlots {
			body.WriteByte(0x0f) // return with stack value(s)
		} else {
			return nil, fmt.Errorf(
				"wasm backend: function '%s' ended with stack depth %d (want %d)",
				fn.Name,
				stackDepth,
				fn.ReturnSlots,
			)
		}
	}
	body.WriteByte(0x0b) // end

	return body.Bytes(), nil
}
func emitNonControlInstr(
	body *bytes.Buffer,
	fn Function,
	instr ir.IRInstr,
	data *DataLayout,
	funcIndexByName map[string]uint32,
	opt FunctionOptions,
	heapGlobalIndex uint32,
	tempPtr int,
	tempLen int,
	tempIdx int,
	tempVal int,
	tempByteLen int,
	stackDepth int,
) (int, error) {
	pop := func(n int, opname string) error {
		if stackDepth < n {
			return fmt.Errorf(
				"wasm backend: stack underflow in '%s' (%s)",
				fn.Name,
				opname,
			)
		}
		stackDepth -= n
		return nil
	}
	push := func(n int) { stackDepth += n }
	handled, err := wasmscalar.Emit(
		body,
		instr,
		opt.ScalarTrapImport,
		wasmScalarTempsV1(fn, tempIdx, tempVal, tempByteLen),
		pop,
		push,
	)
	if err != nil {
		return 0, err
	}
	if handled {
		return stackDepth, nil
	}

	switch instr.Kind {
	case ir.IRColumnVectorPrefix:
		if err := pop(2, "column vector prefix"); err != nil {
			return 0, err
		}
		if err := emitColumnVectorPrefix(
			body, data, instr.ColumnVector, uint32(tempPtr), uint32(tempLen),
			uint32(tempIdx), uint32(tempVal), opt.vectorLocals.column,
		); err != nil {
			return 0, err
		}
		push(1)
	case ir.IRVectorBinary:
		vector, err := ir.DecodeVectorBinary(&instr)
		if err != nil {
			return 0, err
		}
		if err := pop(2*vector.Lanes, "vector arithmetic"); err != nil {
			return 0, err
		}
		emitVectorBinary(body, vector, opt.vectorLocals)
		push(vector.Lanes)
	case ir.IRStrLit:
		dataAddr, err := data.address(instr)
		if err != nil {
			return 0, err
		}
		WriteI32Const(body, int32(dataAddr))
		WriteI32Const(body, int32(len(instr.Str)))
		push(2)
	case ir.IRConstI32:
		writeDevI32Const(body, instr.Imm, opt.DevConstants, opt.Patches)
		push(1)
	case ir.IRLoadLocal:
		body.WriteByte(0x20)
		WriteULEB(body, uint32(instr.Local))
		push(1)
	case ir.IRStoreLocal:
		if err := pop(1, "store_local"); err != nil {
			return 0, err
		}
		// The lowerer can use one write-only slot to discard results of different widths.
		if instr.Local >= 0 && instr.Local < len(opt.readLocals) && !opt.readLocals[instr.Local] {
			body.WriteByte(0x1a) // drop
			break
		}
		body.WriteByte(0x21)
		WriteULEB(body, uint32(instr.Local))
	case ir.IRLoadGlobal:
		globalIndex, err := wasmDataGlobalIndex(fn.Name, heapGlobalIndex, instr.Local)
		if err != nil {
			return 0, err
		}
		body.WriteByte(0x23)
		WriteULEB(body, globalIndex)
		push(1)
	case ir.IRStoreGlobal:
		if err := pop(1, "store_global"); err != nil {
			return 0, err
		}
		globalIndex, err := wasmDataGlobalIndex(fn.Name, heapGlobalIndex, instr.Local)
		if err != nil {
			return 0, err
		}
		body.WriteByte(0x24)
		WriteULEB(body, globalIndex)
	case ir.IRAddI32:
		if err := pop(2, "add_i32"); err != nil {
			return 0, err
		}
		body.WriteByte(0x6a)
		push(1)
	case ir.IRSubI32:
		if err := pop(2, "sub_i32"); err != nil {
			return 0, err
		}
		body.WriteByte(0x6b)
		push(1)
	case ir.IRNegI32:
		if err := pop(1, "neg_i32"); err != nil {
			return 0, err
		}
		WriteI32Const(body, -1)
		body.WriteByte(0x6c)
		push(1)
	case ir.IRMulI32:
		if err := pop(2, "mul_i32"); err != nil {
			return 0, err
		}
		body.WriteByte(0x6c)
		push(1)
	case ir.IRDivI32:
		if err := pop(2, "div_i32"); err != nil {
			return 0, err
		}
		body.WriteByte(0x6d)
		push(1)
	case ir.IRModI32:
		if err := pop(2, "mod_i32"); err != nil {
			return 0, err
		}
		body.WriteByte(0x6f)
		push(1)
	case ir.IRCmpEqI32:
		if err := pop(2, "cmp_eq_i32"); err != nil {
			return 0, err
		}
		body.WriteByte(0x46)
		push(1)
	case ir.IRCmpLtI32:
		if err := pop(2, "cmp_lt_i32"); err != nil {
			return 0, err
		}
		body.WriteByte(0x48)
		push(1)
	case ir.IRCmpGtI32:
		if err := pop(2, "cmp_gt_i32"); err != nil {
			return 0, err
		}
		body.WriteByte(0x4a)
		push(1)
	case ir.IRCmpGeI32:
		if err := pop(2, "cmp_ge_i32"); err != nil {
			return 0, err
		}
		body.WriteByte(0x4e)
		push(1)
	case ir.IRCmpLeI32:
		if err := pop(2, "cmp_le_i32"); err != nil {
			return 0, err
		}
		body.WriteByte(0x4c)
		push(1)
	case ir.IRCmpNeI32:
		if err := pop(2, "cmp_ne_i32"); err != nil {
			return 0, err
		}
		body.WriteByte(0x47)
		push(1)
	case ir.IRCall:
		if err := pop(instr.ArgSlots, "call"); err != nil {
			return 0, err
		}
		target, ok := funcIndexByName[instr.Name]
		if !ok {
			return 0, fmt.Errorf(
				"wasm backend: function '%s' calls unsupported symbol '%s'",
				fn.Name,
				instr.Name,
			)
		}
		body.WriteByte(0x10)
		WriteULEB(body, target)
		push(instr.RetSlots)
	case ir.IRSymAddr:
		WriteI32Const(body, int32(opt.SymbolToken(instr.Name)))
		push(1)
	case ir.IRWrite:
		if err := pop(2, "write"); err != nil {
			return 0, err
		}
		if opt.Write == nil {
			return 0, fmt.Errorf("wasm backend: function '%s' has no write import", fn.Name)
		}
		opt.Write(body, uint32(tempPtr), uint32(tempLen))
	case ir.IRMakeSliceU8, ir.IRMakeSliceU16, ir.IRMakeSliceI32:
		if err := pop(1, "make_slice"); err != nil {
			return 0, err
		}
		body.WriteByte(0x21)
		WriteULEB(body, uint32(tempLen))
		emitWasmMakeSliceContract(
			body,
			instr.Kind,
			heapGlobalIndex,
			tempPtr,
			tempLen,
			tempByteLen,
			tempVal,
		)
		body.WriteByte(0x20)
		WriteULEB(body, uint32(tempPtr))
		body.WriteByte(0x20)
		WriteULEB(body, uint32(tempLen))
		push(2)
	case ir.IRScopedBufferAlloc:
		if err := pop(1, "scoped_buffer_alloc"); err != nil {
			return 0, err
		}
		emitScopedBufferAlloc(body, heapGlobalIndex, tempPtr, tempLen, tempIdx, tempVal, tempByteLen)
		push(1)
	case ir.IRScopedBufferDrop:
		if err := pop(1, "scoped_buffer_drop"); err != nil {
			return 0, err
		}
		emitScopedBufferDrop(body, heapGlobalIndex, tempPtr)
	case ir.IRStackSliceU8, ir.IRStackSliceU16, ir.IRStackSliceI32:
		if !wasmZeroStackSliceSentinel(instr) {
			return 0, wasmUnsupportedInstrError(fn.Name, instr.Kind)
		}
		if err := pop(1, "zero_stack_slice"); err != nil {
			return 0, err
		}
		emitWasmZeroSliceSentinel(body)
		push(2)
	case ir.IRCapMem:
		if !opt.PresenterMemory {
			return 0, wasmUnsupportedInstrError(fn.Name, instr.Kind)
		}
		WriteI32Const(body, 0)
		push(1)
	case ir.IRRawSliceFromParts:
		if err := pop(instr.RawSliceInputSlots(), "raw_slice_from_parts"); err != nil {
			return 0, err
		}
		if instr.RawSliceInputSlots() == 3 {
			body.WriteByte(0x21)
			WriteULEB(body, uint32(tempByteLen))
		}
		body.WriteByte(0x21)
		WriteULEB(body, uint32(tempLen))
		body.WriteByte(0x21)
		WriteULEB(body, uint32(tempPtr))
		body.WriteByte(0x20)
		WriteULEB(body, uint32(tempPtr))
		body.WriteByte(0x20)
		WriteULEB(body, uint32(tempLen))
		push(2)
	case ir.IRMemReadPtrOffset:
		if !opt.PresenterMemory {
			return 0, wasmUnsupportedInstrError(fn.Name, instr.Kind)
		}
		if err := pop(3, "trusted_pointer_offset_load"); err != nil {
			return 0, err
		}
		body.WriteByte(0x21)
		WriteULEB(body, uint32(tempByteLen))
		body.WriteByte(0x21)
		WriteULEB(body, uint32(tempIdx))
		body.WriteByte(0x21)
		WriteULEB(body, uint32(tempPtr))
		body.WriteByte(0x20)
		WriteULEB(body, uint32(tempPtr))
		body.WriteByte(0x20)
		WriteULEB(body, uint32(tempIdx))
		body.WriteByte(0x6a)
		body.WriteByte(0x28)
		WriteULEB(body, 2)
		WriteULEB(body, 0)
		push(1)
	case ir.IRSliceWindow, ir.IRSlicePrefix, ir.IRSliceSuffix:
		popSlots := 3
		if instr.Kind == ir.IRSliceWindow {
			popSlots = 4
		}
		if err := pop(popSlots, "slice_view"); err != nil {
			return 0, err
		}
		emitWasmSliceView(
			body,
			instr.Kind,
			byte(instr.Imm),
			tempPtr,
			tempLen,
			tempIdx,
			tempVal,
		)
		push(2)
	case ir.IRIslandNew:
		if err := pop(1, "island_new"); err != nil {
			return 0, err
		}
		body.WriteByte(0x21)
		WriteULEB(body, uint32(tempByteLen))
		emitHeapBumpAndGrow(body, heapGlobalIndex, tempPtr, tempByteLen, tempVal)
		body.WriteByte(0x20)
		WriteULEB(body, uint32(tempPtr))
		push(1)
	case ir.IRIslandMakeSliceU8, ir.IRIslandMakeSliceU16, ir.IRIslandMakeSliceI32:
		if err := pop(2, "island_make_slice"); err != nil {
			return 0, err
		}
		body.WriteByte(0x21)
		WriteULEB(body, uint32(tempLen))
		body.WriteByte(0x21)
		WriteULEB(body, uint32(tempPtr))
		emitWasmMakeSliceContract(
			body,
			instr.Kind,
			heapGlobalIndex,
			tempPtr,
			tempLen,
			tempByteLen,
			tempVal,
		)
		body.WriteByte(0x20)
		WriteULEB(body, uint32(tempPtr))
		body.WriteByte(0x20)
		WriteULEB(body, uint32(tempLen))
		push(2)
	case ir.IRIslandFree:
		if err := pop(1, "island_free"); err != nil {
			return 0, err
		}
	case ir.IRIslandReset:
		if err := pop(1, "island_reset"); err != nil {
			return 0, err
		}
		body.WriteByte(0x21)
		WriteULEB(body, uint32(tempPtr))
		body.WriteByte(0x20)
		WriteULEB(body, uint32(tempPtr))
		push(1)
	case ir.IRIndexLoadI32, ir.IRIndexLoadU8, ir.IRIndexLoadU16,
		ir.IRIndexLoadI32Unchecked, ir.IRIndexLoadU8Unchecked, ir.IRIndexLoadU16Unchecked:
		if err := pop(3, "index_load"); err != nil {
			return 0, err
		}
		body.WriteByte(0x21)
		WriteULEB(body, uint32(tempIdx))
		body.WriteByte(0x21)
		WriteULEB(body, uint32(tempLen))
		body.WriteByte(0x21)
		WriteULEB(body, uint32(tempPtr))
		checked := instr.Kind == ir.IRIndexLoadI32 || instr.Kind == ir.IRIndexLoadU8 ||
			instr.Kind == ir.IRIndexLoadU16
		if checked {
			emitIndexBoundsCheck(body, tempIdx, tempLen)
		}
		body.WriteByte(0x20)
		WriteULEB(body, uint32(tempPtr))
		body.WriteByte(0x20)
		WriteULEB(body, uint32(tempIdx))
		switch instr.Kind {
		case ir.IRIndexLoadI32, ir.IRIndexLoadI32Unchecked:
			WriteI32Const(body, 2)
			body.WriteByte(0x74)
		case ir.IRIndexLoadU16, ir.IRIndexLoadU16Unchecked:
			WriteI32Const(body, 1)
			body.WriteByte(0x74)
		}
		body.WriteByte(0x6a)
		switch instr.Kind {
		case ir.IRIndexLoadI32, ir.IRIndexLoadI32Unchecked:
			body.WriteByte(0x28)
			WriteULEB(body, 2)
			WriteULEB(body, 0)
		case ir.IRIndexLoadU16, ir.IRIndexLoadU16Unchecked:
			body.WriteByte(0x2f)
			WriteULEB(body, 1)
			WriteULEB(body, 0)
		default:
			body.WriteByte(0x2d)
			WriteULEB(body, 0)
			WriteULEB(body, 0)
		}
		push(1)
	case ir.IRIndexStoreI32, ir.IRIndexStoreU8, ir.IRIndexStoreU16:
		if instr.BoundsProven && instr.ProofID == "" {
			return 0, fmt.Errorf("wasm index store is missing its bounds proof")
		}
		if err := pop(4, "index_store"); err != nil {
			return 0, err
		}
		body.WriteByte(0x21)
		WriteULEB(body, uint32(tempVal))
		body.WriteByte(0x21)
		WriteULEB(body, uint32(tempIdx))
		body.WriteByte(0x21)
		WriteULEB(body, uint32(tempLen))
		body.WriteByte(0x21)
		WriteULEB(body, uint32(tempPtr))
		if !instr.BoundsProven {
			emitIndexBoundsCheck(body, tempIdx, tempLen)
		}
		body.WriteByte(0x20)
		WriteULEB(body, uint32(tempPtr))
		body.WriteByte(0x20)
		WriteULEB(body, uint32(tempIdx))
		switch instr.Kind {
		case ir.IRIndexStoreI32:
			WriteI32Const(body, 2)
			body.WriteByte(0x74)
		case ir.IRIndexStoreU16:
			WriteI32Const(body, 1)
			body.WriteByte(0x74)
		}
		body.WriteByte(0x6a)
		body.WriteByte(0x21)
		WriteULEB(body, uint32(tempPtr))
		if err := emitImmutableRDataStoreGuardV1(
			body,
			data,
			tempPtr,
			wasmIndexStoreBytesV1(instr.Kind),
		); err != nil {
			return 0, err
		}
		body.WriteByte(0x20)
		WriteULEB(body, uint32(tempPtr))
		body.WriteByte(0x20)
		WriteULEB(body, uint32(tempVal))
		switch instr.Kind {
		case ir.IRIndexStoreI32:
			body.WriteByte(0x36)
			WriteULEB(body, 2)
			WriteULEB(body, 0)
		case ir.IRIndexStoreU16:
			body.WriteByte(0x3b)
			WriteULEB(body, 1)
			WriteULEB(body, 0)
		default:
			body.WriteByte(0x3a)
			WriteULEB(body, 0)
			WriteULEB(body, 0)
		}
	default:
		return 0, wasmUnsupportedInstrError(fn.Name, instr.Kind)
	}
	return stackDepth, nil
}

func writeWasmFunctionLocalsV1(
	body *bytes.Buffer, fn Function, baseLocals int, extraI32 int, flow *wasmControlFlow,
) wasmVectorLocals {
	types := make([]byte, 0, baseLocals+extraI32+2)
	for slot := fn.ParamSlots; slot < fn.LocalSlots; slot++ {
		kind := ir.IRScalarI32V1
		if slot < len(fn.LocalScalarKinds) {
			kind = fn.LocalScalarKinds[slot]
		}
		types = append(types, wasmscalar.ValueType(kind))
	}
	types = append(types, repeatWasmValueType(wasmscalar.I32ValueType, extraI32)...)
	if wasmscalar.NeedsI64Temps(fn.Instrs) {
		types = append(types, wasmscalar.I64ValueType, wasmscalar.I64ValueType)
	}
	var column bool
	var lanes32, lanes64 int
	for _, instr := range fn.Instrs {
		switch instr.Kind {
		case ir.IRColumnVectorPrefix:
			column = true
		case ir.IRVectorBinary:
			vector, err := ir.DecodeVectorBinary(&instr)
			if err != nil {
				continue // Rejected when emitting the instruction.
			}
			if vector.Kind.Bits() == 64 {
				lanes64 = max(lanes64, vector.Lanes)
			} else {
				lanes32 = max(lanes32, vector.Lanes)
			}
		}
	}
	locals := wasmVectorLocals{column: uint32(fn.ParamSlots + len(types))}
	if column {
		types = append(types, repeatWasmValueType(0x7b, columnVectorLocals)...) // v128
	}
	locals.lanes32 = uint32(fn.ParamSlots + len(types))
	types = append(types, repeatWasmValueType(wasmscalar.I32ValueType, 2*lanes32)...)
	locals.lanes64 = uint32(fn.ParamSlots + len(types))
	types = append(types, repeatWasmValueType(wasmscalar.I64ValueType, 2*lanes64)...)
	if lanes32 != 0 || lanes64 != 0 {
		locals.vectorResult = uint32(fn.ParamSlots + len(types))
		types = append(types, 0x7b)
	}
	if flow != nil {
		flow.base32 = uint32(fn.ParamSlots + len(types))
		types = append(types, repeatWasmValueType(wasmscalar.I32ValueType, flow.spill32)...)
		flow.base64 = uint32(fn.ParamSlots + len(types))
		types = append(types, repeatWasmValueType(wasmscalar.I64ValueType, flow.spill64)...)
	}
	type localGroup struct {
		count     uint32
		valueType byte
	}
	groups := make([]localGroup, 0, len(types))
	for _, valueType := range types {
		if len(groups) > 0 && groups[len(groups)-1].valueType == valueType {
			groups[len(groups)-1].count++
			continue
		}
		groups = append(groups, localGroup{count: 1, valueType: valueType})
	}
	WriteULEB(body, uint32(len(groups)))
	for _, group := range groups {
		WriteULEB(body, group.count)
		body.WriteByte(group.valueType)
	}
	return locals
}

func wasmScalarTempsV1(fn Function, tempIdx int, tempVal int, tempByteLen int) wasmscalar.Temps {
	return wasmscalar.Temps{
		I32A:  uint32(tempIdx),
		I32B:  uint32(tempVal),
		I32OK: uint32(tempByteLen),
		I64A:  uint32(fn.LocalSlots + 6),
		I64B:  uint32(fn.LocalSlots + 7),
	}
}

func emitWasmMakeSliceContract(
	body *bytes.Buffer,
	kind ir.IRInstrKind,
	heapGlobalIndex uint32,
	tempPtr int,
	tempLen int,
	tempByteLen int,
	tempVal int,
) {
	emitWasmLocalNonNegativeCheck(body, tempLen)
	body.WriteByte(0x20) // local.get tempLen
	WriteULEB(body, uint32(tempLen))
	body.WriteByte(0x45) // i32.eqz
	body.WriteByte(0x04) // if
	body.WriteByte(0x40)
	WriteI32Const(body, 0)
	body.WriteByte(0x21) // local.set tempPtr
	WriteULEB(body, uint32(tempPtr))
	body.WriteByte(0x05) // else
	if max, ok := wasmMakeSliceMaxElements(kind); ok {
		body.WriteByte(0x20) // local.get tempLen
		WriteULEB(body, uint32(tempLen))
		WriteI32Const(body, max)
		body.WriteByte(0x4a) // i32.gt_s
		emitWasmTrapIf(body)
	}
	body.WriteByte(0x20) // local.get tempLen
	WriteULEB(body, uint32(tempLen))
	if shift := wasmMakeSliceShift(kind); shift > 0 {
		WriteI32Const(body, int32(shift))
		body.WriteByte(0x74) // i32.shl
	}
	body.WriteByte(0x21) // local.set tempByteLen
	WriteULEB(body, uint32(tempByteLen))
	emitHeapBumpAndGrow(body, heapGlobalIndex, tempPtr, tempByteLen, tempVal)
	body.WriteByte(0x0b) // end if
}

func wasmMakeSliceShift(kind ir.IRInstrKind) byte {
	switch kind {
	case ir.IRMakeSliceU16, ir.IRIslandMakeSliceU16:
		return 1
	case ir.IRMakeSliceI32, ir.IRIslandMakeSliceI32:
		return 2
	default:
		return 0
	}
}

func wasmMakeSliceMaxElements(kind ir.IRInstrKind) (int32, bool) {
	switch kind {
	case ir.IRMakeSliceU16, ir.IRIslandMakeSliceU16:
		return 2147483647 / 2, true
	case ir.IRMakeSliceI32, ir.IRIslandMakeSliceI32:
		return 2147483647 / 4, true
	default:
		return 0, false
	}
}

func emitWasmSliceView(
	body *bytes.Buffer,
	kind ir.IRInstrKind,
	shift byte,
	tempPtr int,
	tempLen int,
	tempIdx int,
	tempVal int,
) {
	switch kind {
	case ir.IRSliceWindow:
		body.WriteByte(0x21)
		WriteULEB(body, uint32(tempVal))
		body.WriteByte(0x21)
		WriteULEB(body, uint32(tempIdx))
		body.WriteByte(0x21)
		WriteULEB(body, uint32(tempLen))
		body.WriteByte(0x21)
		WriteULEB(body, uint32(tempPtr))
		emitWasmLocalNonNegativeCheck(body, tempIdx)
		emitWasmLocalNonNegativeCheck(body, tempVal)
		emitWasmGreaterThanTrap(body, tempIdx, tempLen)
		body.WriteByte(0x20)
		WriteULEB(body, uint32(tempVal))
		body.WriteByte(0x20)
		WriteULEB(body, uint32(tempLen))
		body.WriteByte(0x20)
		WriteULEB(body, uint32(tempIdx))
		body.WriteByte(0x6b)
		body.WriteByte(0x4a)
		emitWasmTrapIf(body)
		emitWasmWindowResult(body, shift, tempPtr, tempIdx)
		body.WriteByte(0x20)
		WriteULEB(body, uint32(tempVal))
	case ir.IRSlicePrefix:
		body.WriteByte(0x21)
		WriteULEB(body, uint32(tempVal))
		body.WriteByte(0x21)
		WriteULEB(body, uint32(tempLen))
		body.WriteByte(0x21)
		WriteULEB(body, uint32(tempPtr))
		emitWasmLocalNonNegativeCheck(body, tempVal)
		emitWasmGreaterThanTrap(body, tempVal, tempLen)
		body.WriteByte(0x20)
		WriteULEB(body, uint32(tempPtr))
		body.WriteByte(0x20)
		WriteULEB(body, uint32(tempVal))
	case ir.IRSliceSuffix:
		body.WriteByte(0x21)
		WriteULEB(body, uint32(tempIdx))
		body.WriteByte(0x21)
		WriteULEB(body, uint32(tempLen))
		body.WriteByte(0x21)
		WriteULEB(body, uint32(tempPtr))
		emitWasmLocalNonNegativeCheck(body, tempIdx)
		emitWasmGreaterThanTrap(body, tempIdx, tempLen)
		emitWasmWindowResult(body, shift, tempPtr, tempIdx)
		body.WriteByte(0x20)
		WriteULEB(body, uint32(tempLen))
		body.WriteByte(0x20)
		WriteULEB(body, uint32(tempIdx))
		body.WriteByte(0x6b)
	}
}

func emitWasmLocalNonNegativeCheck(body *bytes.Buffer, local int) {
	body.WriteByte(0x20)
	WriteULEB(body, uint32(local))
	WriteI32Const(body, 0)
	body.WriteByte(0x48)
	emitWasmTrapIf(body)
}

func emitWasmGreaterThanTrap(body *bytes.Buffer, left int, right int) {
	body.WriteByte(0x20)
	WriteULEB(body, uint32(left))
	body.WriteByte(0x20)
	WriteULEB(body, uint32(right))
	body.WriteByte(0x4a)
	emitWasmTrapIf(body)
}

func emitWasmWindowResult(body *bytes.Buffer, shift byte, tempPtr int, tempIdx int) {
	body.WriteByte(0x20)
	WriteULEB(body, uint32(tempPtr))
	body.WriteByte(0x20)
	WriteULEB(body, uint32(tempIdx))
	if shift > 0 {
		WriteI32Const(body, int32(shift))
		body.WriteByte(0x74)
	}
	body.WriteByte(0x6a)
}

func emitWasmTrapIf(body *bytes.Buffer) {
	body.WriteByte(0x04)
	body.WriteByte(0x40)
	body.WriteByte(0x00)
	body.WriteByte(0x0b)
}

func emitHeapBumpAndGrow(
	body *bytes.Buffer,
	heapGlobalIndex uint32,
	tempPtr int,
	tempByteLen int,
	tempVal int,
) {
	body.WriteByte(0x23) // global.get heap
	WriteULEB(body, heapGlobalIndex)
	WriteI32Const(body, int32(wasmHeapAlign-1))
	body.WriteByte(0x6a) // i32.add
	WriteI32Const(body, -int32(wasmHeapAlign))
	body.WriteByte(0x71) // i32.and
	body.WriteByte(0x21) // local.set tempPtr
	WriteULEB(body, uint32(tempPtr))

	body.WriteByte(0x20) // local.get aligned pointer
	WriteULEB(body, uint32(tempPtr))
	body.WriteByte(0x23) // global.get heap
	WriteULEB(body, heapGlobalIndex)
	body.WriteByte(0x49) // i32.lt_u: alignment wrapped
	emitWasmTrapIf(body)

	body.WriteByte(0x20) // local.get aligned pointer
	WriteULEB(body, uint32(tempPtr))
	body.WriteByte(0x20) // local.get tempByteLen
	WriteULEB(body, uint32(tempByteLen))
	body.WriteByte(0x6a) // i32.add
	body.WriteByte(0x21) // local.set tempVal (new heap end)
	WriteULEB(body, uint32(tempVal))

	body.WriteByte(0x20) // local.get tempVal
	WriteULEB(body, uint32(tempVal))
	body.WriteByte(0x20) // local.get aligned pointer
	WriteULEB(body, uint32(tempPtr))
	body.WriteByte(0x49) // i32.lt_u: size addition wrapped
	emitWasmTrapIf(body)

	// The data area makes the cursor nonzero. Subtract before rounding up
	// so values in the final page do not wrap around.
	body.WriteByte(0x20) // local.get tempVal
	WriteULEB(body, uint32(tempVal))
	WriteI32Const(body, 1)
	body.WriteByte(0x6b) // i32.sub
	WriteI32Const(body, 16)
	body.WriteByte(0x76) // i32.shr_u
	WriteI32Const(body, 1)
	body.WriteByte(0x6a) // i32.add: required pages
	body.WriteByte(0x22) // local.tee tempByteLen
	WriteULEB(body, uint32(tempByteLen))
	body.WriteByte(0x3f) // memory.size
	body.WriteByte(0x00)
	body.WriteByte(0x4b) // i32.gt_u
	body.WriteByte(0x04) // if
	body.WriteByte(0x40)
	body.WriteByte(0x20) // local.get required pages
	WriteULEB(body, uint32(tempByteLen))
	body.WriteByte(0x3f) // memory.size
	body.WriteByte(0x00)
	body.WriteByte(0x6b) // i32.sub: delta pages
	body.WriteByte(0x40) // memory.grow
	body.WriteByte(0x00)
	WriteI32Const(body, -1)
	body.WriteByte(0x46) // i32.eq: memory.grow failed
	emitWasmTrapIf(body)
	body.WriteByte(0x0b) // end if

	body.WriteByte(0x20) // local.get tempVal
	WriteULEB(body, uint32(tempVal))
	body.WriteByte(0x24) // global.set heap after successful growth
	WriteULEB(body, heapGlobalIndex)
}
