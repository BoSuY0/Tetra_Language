package wasm32_wasi

import (
	"bytes"
	"fmt"
	"slices"

	"tetra_language/compiler/internal/backend/wasmcore"
	"tetra_language/compiler/internal/backend/wasmrdata"
	"tetra_language/compiler/internal/backend/wasmscalar"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/runtimeabi"
)

const (
	wasmPageSize = wasmcore.PageSize
	dataBase     = wasmcore.DataBase

	// Reserved scratch area for the fd_write iovec and written byte count.
	iovecAddr   = uint32(0x0800)
	nwrittenPtr = uint32(0x0810)
)

type Function = wasmcore.Function
type Object = wasmcore.Object

var wasmSymbolTokenHash = wasmcore.SymbolToken

func objectConfig() wasmcore.ObjectConfig {
	return wasmcore.ObjectConfig{
		Target:      "wasm32-wasi",
		SymbolToken: wasmSymbolTokenHash,
		ImportSignature: func(name string) (wasmcore.Signature, bool) {
			return wasmcore.Signature{ParamSlots: 5, ReturnSlots: 1}, name == previewBridge
		},
	}
}

func CodegenObject(funcs []ir.IRFunc, mainName string) (*Object, error) {
	return CodegenObjectWithDataPrefix(funcs, mainName, nil)
}

func CodegenObjectWithDataPrefix(
	funcs []ir.IRFunc,
	mainName string,
	dataPrefix [][]byte,
) (*Object, error) {

	return wasmcore.CodegenObject(funcs, mainName, dataPrefix, objectConfig())
}

func LinkObject(obj *Object) ([]byte, error) {

	if err := wasmcore.ValidateObject(obj, objectConfig()); err != nil {
		return nil, err
	}
	mainName := obj.MainName
	if mainName == "" {
		mainName = "main"
	}

	const (
		fdWriteImport = iota
		procExitImport
	)
	hasScalarTrap := false
	for _, fn := range obj.Functions {
		switch fn.Name {
		case previewBridge, runtimeabi.ScalarTrapSymbolV1, wasiExitSymbol:
			return nil, fmt.Errorf("WASI reserved symbol %q", fn.Name)
		}
		hasScalarTrap = hasScalarTrap || wasmscalar.HasDivisionTrap(fn.Instrs)
	}
	importCount := 2
	withPreview := needsPreviewBridge(obj.Functions)
	firstPreviewImport := uint32(importCount)
	if withPreview {
		importCount += len(previewImports)
	}
	functions := obj.Functions
	scalarTrapIndex := wasmscalar.NoTrapImport
	if hasScalarTrap {
		// A WASI command does not need a Tetra-specific host import.
		scalarTrapIndex = uint32(importCount + len(functions))
		functions = append(slices.Clone(functions), scalarTrapFunction())
	}

	typeIdxBySig := map[string]uint32{}
	var typeEntries []wasmFuncType
	typeIndexTypes := func(params []byte, returns []byte) uint32 {
		key := string(params) + "|" + string(returns)
		if idx, ok := typeIdxBySig[key]; ok {
			return idx
		}
		idx := uint32(len(typeEntries))
		typeIdxBySig[key] = idx
		typeEntries = append(typeEntries, wasmFuncType{
			paramTypes:  append([]byte(nil), params...),
			returnTypes: append([]byte(nil), returns...),
		})
		return idx
	}
	typeIndex := func(params int, returns int) uint32 {
		return typeIndexTypes(
			repeatWasmValueType(wasmscalar.I32ValueType, params),
			repeatWasmValueType(wasmscalar.I32ValueType, returns),
		)
	}

	fdWriteType := typeIndex(4, 1)
	procExitType := typeIndex(1, 0)
	var previewTypes []uint32
	if withPreview {
		for _, entry := range previewImports {
			previewTypes = append(previewTypes, typeIndexTypes([]byte(entry.params), []byte{0x7f}))
		}
	}

	funcIndexByName := make(map[string]uint32, len(functions)+1)
	funcIndexByName[wasiExitSymbol] = procExitImport
	returnSlotsByName := make(map[string]int, len(functions))
	funcTypeIdx := make([]uint32, 0, len(functions)+1)
	for i, fn := range functions {
		funcIndexByName[fn.Name] = uint32(importCount + i)
		returnSlotsByName[fn.Name] = fn.ReturnSlots
		funcTypeIdx = append(funcTypeIdx, typeIndexTypes(
			wasmscalar.Types(fn.ParamScalarKinds, fn.ParamSlots),
			wasmscalar.Types(fn.ReturnScalarKinds, fn.ReturnSlots),
		))
	}
	mainFuncIdx, ok := funcIndexByName[mainName]
	if !ok {
		return nil, fmt.Errorf("wasm backend: entry function '%s' not found", mainName)
	}
	if returnSlotsByName[mainName] != 1 {
		return nil, fmt.Errorf(
			"wasm backend: entry function '%s' must return exactly 1 slot, got %d",
			mainName,
			returnSlotsByName[mainName],
		)
	}
	startTypeIdx := typeIndex(0, 0)
	startFuncIdx := uint32(importCount + len(functions))
	funcTypeIdx = append(funcTypeIdx, startTypeIdx)
	if withPreview {
		funcIndexByName[previewBridge] = startFuncIdx + 1
		funcTypeIdx = append(funcTypeIdx, typeIndex(5, 1))
	}

	data, err := wasmcore.LayoutData(functions, false)
	if err != nil {
		return nil, err
	}
	maxUsed := max(data.End(), nwrittenPtr+4)
	var previewBase uint32
	stores := []wasmrdata.StoreIntervalV1{{Offset: iovecAddr, Bytes: 8},
		{Offset: nwrittenPtr, Bytes: 4}}
	if withPreview {
		previewBase, maxUsed, err = previewMemory(maxUsed)
		if err != nil {
			return nil, err
		}
		stores = append(stores, wasmrdata.StoreIntervalV1{
			Offset: previewBase, Bytes: previewScratchSize,
		})
	}
	if err := wasmrdata.ValidateGeneratedStoresV1(data.RDataInterval(), stores); err != nil {
		return nil, err
	}
	codeBodies := make([][]byte, 0, len(functions)+1)
	const heapGlobalIndex = uint32(0)
	for _, fn := range functions {
		fd := int32(1)
		if fn.Name == runtimeabi.ScalarTrapSymbolV1 {
			fd = 2
		}
		body, err := wasmcore.CompileFunction(
			fn,
			data,
			funcIndexByName,
			wasmcore.FunctionOptions{
				Write: func(body *bytes.Buffer, ptr, length uint32) {
					emitWrite(body, ptr, length, fdWriteImport, fd)
				},
				ScalarTrapImport: scalarTrapIndex,
				SymbolToken:      wasmSymbolTokenHash,
			},
			heapGlobalIndex,
		)
		if err != nil {
			return nil, err
		}
		codeBodies = append(codeBodies, body)
	}
	startBody := compileStartFunction(mainFuncIdx, procExitImport)
	codeBodies = append(codeBodies, startBody)
	if withPreview {
		codeBodies = append(codeBodies, compilePreviewBridge(
			previewBase, firstPreviewImport, fdWriteImport,
		))
	}
	heapBase, err := wasmcore.AlignHeapBase(maxUsed)
	if err != nil {
		return nil, err
	}
	memoryMinPages := wasmcore.MemoryPages(heapBase)

	var module bytes.Buffer
	module.Write([]byte{0x00, 0x61, 0x73, 0x6d}) // \0asm
	module.Write([]byte{0x01, 0x00, 0x00, 0x00}) // version 1

	wasmcore.WriteSection(&module, 1, func(sec *bytes.Buffer) {
		wasmcore.WriteULEB(sec, uint32(len(typeEntries)))
		for _, t := range typeEntries {
			sec.WriteByte(0x60)
			wasmcore.WriteULEB(sec, uint32(len(t.paramTypes)))
			sec.Write(t.paramTypes)
			wasmcore.WriteULEB(sec, uint32(len(t.returnTypes)))
			sec.Write(t.returnTypes)
		}
	})

	wasmcore.WriteSection(&module, 2, func(sec *bytes.Buffer) {
		wasmcore.WriteULEB(sec, uint32(importCount))

		wasmcore.WriteName(sec, "wasi_snapshot_preview1")
		wasmcore.WriteName(sec, "fd_write")
		sec.WriteByte(0x00) // import kind: func
		wasmcore.WriteULEB(sec, fdWriteType)

		wasmcore.WriteName(sec, "wasi_snapshot_preview1")
		wasmcore.WriteName(sec, "proc_exit")
		sec.WriteByte(0x00) // import kind: func
		wasmcore.WriteULEB(sec, procExitType)

		for i, typ := range previewTypes {
			wasmcore.WriteName(sec, "wasi_snapshot_preview1")
			wasmcore.WriteName(sec, previewImports[i].name)
			sec.WriteByte(0x00)
			wasmcore.WriteULEB(sec, typ)
		}
	})

	wasmcore.WriteSection(&module, 3, func(sec *bytes.Buffer) {
		wasmcore.WriteULEB(sec, uint32(len(funcTypeIdx)))
		for _, idx := range funcTypeIdx {
			wasmcore.WriteULEB(sec, idx)
		}
	})

	wasmcore.WriteSection(&module, 5, func(sec *bytes.Buffer) {
		wasmcore.WriteULEB(sec, 1) // one memory
		sec.WriteByte(0x00)        // limits: min only
		wasmcore.WriteULEB(sec, memoryMinPages)
	})

	wasmcore.WriteSection(&module, 6, func(sec *bytes.Buffer) {
		wasmcore.WriteULEB(sec, uint32(1+obj.GlobalSlots)) // heap plus lowered global slots
		sec.WriteByte(0x7f)
		sec.WriteByte(0x01) // mutable
		wasmcore.WriteI32Const(sec, int32(heapBase))
		sec.WriteByte(0x0b) // end init expr
		for i := 0; i < obj.GlobalSlots; i++ {
			sec.WriteByte(0x7f)
			sec.WriteByte(0x01) // mutable
			init := int32(0)
			if i < len(obj.GlobalInits) {
				init = obj.GlobalInits[i]
			}
			wasmcore.WriteI32Const(sec, init)
			sec.WriteByte(0x0b) // end init expr
		}
	})

	wasmcore.WriteSection(&module, 7, func(sec *bytes.Buffer) {
		wasmcore.WriteULEB(sec, 2)

		wasmcore.WriteName(sec, "memory")
		sec.WriteByte(0x02) // export kind: memory
		wasmcore.WriteULEB(sec, 0)

		wasmcore.WriteName(sec, "_start")
		sec.WriteByte(0x00) // export kind: func
		wasmcore.WriteULEB(sec, startFuncIdx)
	})

	wasmcore.WriteSection(&module, 10, func(sec *bytes.Buffer) {
		wasmcore.WriteULEB(sec, uint32(len(codeBodies)))
		for _, body := range codeBodies {
			wasmcore.WriteULEB(sec, uint32(len(body)))
			sec.Write(body)
		}
	})

	data.WriteSection(&module)
	wasmcore.WriteFunctionNames(&module, importCount, functions, "_start")
	return module.Bytes(), nil
}

type wasmFuncType struct {
	paramTypes  []byte
	returnTypes []byte
}

func repeatWasmValueType(valueType byte, count int) []byte {
	out := make([]byte, count)
	for i := range out {
		out[i] = valueType
	}
	return out
}
