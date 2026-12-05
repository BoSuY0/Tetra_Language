package wasm32_web

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"sort"
	"strings"

	"tetra_language/compiler/internal/backend/islandv2"
	"tetra_language/compiler/internal/backend/wasmrdata"
	"tetra_language/compiler/internal/backend/wasmscalar"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/runtimeabi"
)

const (
	wasmPageSize    = 65536
	wasmHeapAlign   = 16
	dataBase        = uint32(0x1000)
	webImportModule = "tetra_web_v0.4.0"
)

type Function struct {
	Name              string
	ExportName        string
	ParamSlots        int
	LocalSlots        int
	ReturnSlots       int
	ParamScalarKinds  []ir.IRScalarKindV1
	LocalScalarKinds  []ir.IRScalarKindV1
	ReturnScalarKinds []ir.IRScalarKindV1
	Instrs            []ir.IRInstr
}

type Object struct {
	Functions              []Function
	MainName               string
	GlobalSlots            int
	GlobalInits            []int32
	ReserveDevStringGrowth bool
}

// FunctionIndexNames reports the exact function indices of the final WebAssembly
// object. It is build-time diagnostic data; names are not embedded in the
// release module and therefore do not affect runtime RSS or package size.
func FunctionIndexNames(obj *Object) map[int]string {
	if obj == nil {
		return nil
	}
	base := len(wasmImportsForObject(obj.Functions))
	names := make(map[int]string, len(obj.Functions))
	for ordinal, function := range obj.Functions {
		names[base+ordinal] = function.Name
	}
	return names
}

type devCodePatch struct {
	Offset uint32
	Value  int32
}

type devFunctionPatches struct {
	Name    string
	Ordinal uint32
	Patches []devCodePatch
}

type wasmFunctionSignature struct {
	ParamSlots  int
	ReturnSlots int
}

type wasmImportSpec struct {
	Module      string
	Name        string
	ParamSlots  int
	ReturnSlots int
}

func wasmImportsForObject(funcs []Function) []wasmImportSpec {
	imports := []wasmImportSpec{
		{Module: webImportModule, Name: "console_log", ParamSlots: 2, ReturnSlots: 0},
		{Module: webImportModule, Name: "panic", ParamSlots: 3, ReturnSlots: 0},
	}
	for _, fn := range funcs {
		if wasmscalar.HasDivisionTrap(fn.Instrs) {
			imports = append(imports, wasmImportSpec{
				Module: "tetra.runtime", Name: "scalar_trap_v1", ParamSlots: 1, ReturnSlots: 0,
			})
			break
		}
	}
	usedSurface := make(map[string]struct{})
	usedSurfaceV2 := make(map[string]struct{})
	usedSurfaceHostV2 := make(map[string]struct{})
	for _, fn := range funcs {
		for _, instr := range fn.Instrs {
			if instr.Kind != ir.IRCall {
				continue
			}
			if _, ok := wasmSurfaceImportSignature(instr.Name); ok {
				usedSurface[instr.Name] = struct{}{}
			}
			if _, ok := wasmSurfaceV2ImportSignature(instr.Name); ok {
				usedSurfaceV2[instr.Name] = struct{}{}
			}
			if _, ok := wasmSurfaceHostV2ImportSignature(instr.Name); ok {
				usedSurfaceHostV2[instr.Name] = struct{}{}
			}
		}
	}
	for _, name := range runtimeabi.RequiredSurfaceSymbols() {
		if _, ok := usedSurface[name]; !ok {
			continue
		}
		sig, _ := wasmSurfaceImportSignature(name)
		imports = append(imports, wasmImportSpec{
			Module:      "tetra_surface_host_v1",
			Name:        name,
			ParamSlots:  sig.ParamSlots,
			ReturnSlots: sig.ReturnSlots,
		})
	}
	for _, name := range runtimeabi.SurfaceV2Symbols() {
		if _, ok := usedSurfaceV2[name]; !ok {
			continue
		}
		sig, _ := wasmSurfaceV2ImportSignature(name)
		imports = append(imports, wasmImportSpec{
			Module:      "tetra_surface_runtime_v2",
			Name:        name,
			ParamSlots:  sig.ParamSlots,
			ReturnSlots: sig.ReturnSlots,
		})
	}
	for _, name := range runtimeabi.SurfaceHostV2Symbols() {
		if _, ok := usedSurfaceHostV2[name]; !ok {
			continue
		}
		sig, _ := wasmSurfaceHostV2ImportSignature(name)
		imports = append(imports, wasmImportSpec{
			Module:      "tetra_surface_host_v2",
			Name:        name,
			ParamSlots:  sig.ParamSlots,
			ReturnSlots: sig.ReturnSlots,
		})
	}
	return imports
}

func wasmSurfaceImportSignature(name string) (wasmFunctionSignature, bool) {
	if !strings.HasPrefix(name, "__tetra_surface_") {
		return wasmFunctionSignature{}, false
	}
	sig, ok := runtimeabi.SignatureForSymbol(name)
	if !ok {
		return wasmFunctionSignature{}, false
	}
	return wasmFunctionSignature{ParamSlots: sig.ParamSlots, ReturnSlots: sig.ReturnSlots}, true
}

func wasmSurfaceV2ImportSignature(name string) (wasmFunctionSignature, bool) {
	if !strings.HasPrefix(name, "__tetra_surface_v2_") {
		return wasmFunctionSignature{}, false
	}
	sig, ok := runtimeabi.SignatureForSymbol(name)
	if !ok {
		return wasmFunctionSignature{}, false
	}
	return wasmFunctionSignature{ParamSlots: sig.ParamSlots, ReturnSlots: sig.ReturnSlots}, true
}

func wasmSurfaceHostV2ImportSignature(name string) (wasmFunctionSignature, bool) {
	if !strings.HasPrefix(name, "__tetra_surface_host_v2_") {
		return wasmFunctionSignature{}, false
	}
	sig, ok := runtimeabi.SignatureForSymbol(name)
	if !ok {
		return wasmFunctionSignature{}, false
	}
	return wasmFunctionSignature{ParamSlots: sig.ParamSlots, ReturnSlots: sig.ReturnSlots}, true
}

func CodegenObject(funcs []ir.IRFunc, mainName string) (*Object, error) {
	return CodegenObjectWithDataPrefix(funcs, mainName, nil)
}

func CodegenObjectWithDataPrefix(
	funcs []ir.IRFunc,
	mainName string,
	dataPrefix [][]byte,
) (*Object, error) {
	return codegenObjectWithDataPrefix(funcs, mainName, dataPrefix, false)
}

// CodegenObjectWithDataPrefixDevSlots reserves bounded per-literal growth only
// for an explicit incremental dev session. Production objects remain dense.
func CodegenObjectWithDataPrefixDevSlots(
	funcs []ir.IRFunc,
	mainName string,
	dataPrefix [][]byte,
) (*Object, error) {
	return codegenObjectWithDataPrefix(funcs, mainName, dataPrefix, true)
}

func codegenObjectWithDataPrefix(
	funcs []ir.IRFunc,
	mainName string,
	dataPrefix [][]byte,
	reserveDevStringGrowth bool,
) (*Object, error) {
	if err := islandv2.ValidateCodegenTarget("wasm32-web", funcs); err != nil {
		return nil, err
	}
	if len(funcs) == 0 {
		return nil, fmt.Errorf("wasm backend: no functions to compile")
	}
	for _, fn := range funcs {
		if err := ir.RejectSynchronousAsyncFallbackV1("wasm32-web", fn); err != nil {
			return nil, err
		}
		if ir.UsesCABI(fn) {
			return nil, fmt.Errorf("extern C requires a native x64 C ABI target")
		}
	}
	out := make([]Function, 0, len(funcs))
	globalSlots := 0
	symbolTokens := make(map[uint32]string)
	functionNames := make(map[string]struct{}, len(funcs))
	functionSigs := make(map[string]wasmFunctionSignature, len(funcs))
	for _, fn := range funcs {
		if err := validateWasmFunctionMetadata(
			functionNames,
			fn.Name,
			fn.ParamSlots,
			fn.LocalSlots,
			fn.ReturnSlots,
		); err != nil {
			return nil, err
		}
		if err := validateWasmLabelMetadata(fn.Name, fn.Instrs); err != nil {
			return nil, err
		}
		out = append(out, Function{
			Name:              fn.Name,
			ExportName:        fn.ExportName,
			ParamSlots:        fn.ParamSlots,
			LocalSlots:        fn.LocalSlots,
			ReturnSlots:       fn.ReturnSlots,
			ParamScalarKinds:  append([]ir.IRScalarKindV1(nil), fn.ParamScalarKinds...),
			LocalScalarKinds:  append([]ir.IRScalarKindV1(nil), fn.LocalScalarKinds...),
			ReturnScalarKinds: append([]ir.IRScalarKindV1(nil), fn.ReturnScalarKinds...),
			Instrs:            fn.Instrs,
		})
		functionSigs[fn.Name] = wasmFunctionSignature{
			ParamSlots:  fn.ParamSlots,
			ReturnSlots: fn.ReturnSlots,
		}
	}
	for _, fn := range funcs {
		for _, instr := range fn.Instrs {
			if instr.Kind == ir.IRLoadGlobal || instr.Kind == ir.IRStoreGlobal {
				if instr.Local < 0 {
					return nil, wasmNegativeGlobalSlotError(fn.Name, instr.Local)
				}
				if instr.Local+1 > globalSlots {
					globalSlots = instr.Local + 1
				}
			} else if instr.Kind == ir.IRSymAddr {
				if err := validateWasmSymbolToken(symbolTokens, instr.Name); err != nil {
					return nil, err
				}
			} else if instr.Kind == ir.IRCall {
				if err := validateWasmCallMetadata(fn.Name, instr, functionSigs); err != nil {
					return nil, err
				}
			} else if instr.Kind == ir.IRLoadLocal || instr.Kind == ir.IRStoreLocal {
				if err := validateWasmLocalSlot(fn.Name, fn.LocalSlots, instr.Local); err != nil {
					return nil, err
				}
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	globalInits, err := wasmGlobalInitializers(globalSlots, dataPrefix)
	if err != nil {
		return nil, err
	}
	return &Object{
		Functions:              out,
		MainName:               mainName,
		GlobalSlots:            globalSlots,
		GlobalInits:            globalInits,
		ReserveDevStringGrowth: reserveDevStringGrowth,
	}, nil
}

func LinkObject(obj *Object) ([]byte, error) {
	if obj == nil {
		return nil, fmt.Errorf("wasm backend: missing object")
	}
	if len(obj.Functions) == 0 {
		return nil, fmt.Errorf("wasm backend: missing functions")
	}
	if err := validateWasmObjectFunctions(obj.Functions); err != nil {
		return nil, err
	}
	if err := validateWasmObjectExports(obj.Functions); err != nil {
		return nil, err
	}
	if err := validateWasmObjectGlobalSlots(obj); err != nil {
		return nil, err
	}
	if err := validateWasmObjectLabels(obj.Functions); err != nil {
		return nil, err
	}
	if err := validateWasmObjectLocalSlots(obj.Functions); err != nil {
		return nil, err
	}
	if err := validateWasmObjectCalls(obj.Functions); err != nil {
		return nil, err
	}
	if err := validateWasmObjectSymbolTokens(obj.Functions); err != nil {
		return nil, err
	}
	mainName := obj.MainName
	if mainName == "" {
		mainName = "main"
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

	imports := wasmImportsForObject(obj.Functions)
	importTypeIdx := make([]uint32, len(imports))
	importIndexByName := make(map[string]uint32, len(imports))
	for i, imp := range imports {
		importTypeIdx[i] = typeIndex(imp.ParamSlots, imp.ReturnSlots)
		importIndexByName[imp.Name] = uint32(i)
	}
	consoleLogImport, ok := importIndexByName["console_log"]
	if !ok {
		return nil, fmt.Errorf("wasm backend: missing console_log import")
	}
	scalarTrapImport := wasmscalar.NoTrapImport
	if idx, exists := importIndexByName["scalar_trap_v1"]; exists {
		scalarTrapImport = idx
	}

	funcIndexByName := make(map[string]uint32, len(obj.Functions))
	returnSlotsByName := make(map[string]int, len(obj.Functions))
	funcTypeIdx := make([]uint32, 0, len(obj.Functions))
	for _, imp := range imports {
		funcIndexByName[imp.Name] = importIndexByName[imp.Name]
	}
	for i, fn := range obj.Functions {
		funcIndexByName[fn.Name] = uint32(len(imports) + i)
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
	explicitExports := make([]Function, 0)
	for _, fn := range obj.Functions {
		if fn.ExportName != "" {
			explicitExports = append(explicitExports, fn)
		}
	}
	sort.Slice(explicitExports, func(i, j int) bool {
		return explicitExports[i].ExportName < explicitExports[j].ExportName
	})

	data, err := newDataBuilder(obj.Functions, obj.ReserveDevStringGrowth)
	if err != nil {
		return nil, err
	}
	codeBodies := make([][]byte, 0, len(obj.Functions))
	devPatches := make([]devFunctionPatches, 0, len(obj.Functions))
	const heapGlobalIndex = uint32(0)
	for ordinal, fn := range obj.Functions {
		var patches []devCodePatch
		body, err := compileFunction(
			fn,
			data,
			funcIndexByName,
			int(consoleLogImport),
			scalarTrapImport,
			heapGlobalIndex,
			obj.ReserveDevStringGrowth,
			&patches,
		)
		if err != nil {
			return nil, err
		}
		codeBodies = append(codeBodies, body)
		if len(patches) > 0 {
			devPatches = append(
				devPatches,
				devFunctionPatches{Name: fn.Name, Ordinal: uint32(ordinal), Patches: patches},
			)
		}
	}

	maxUsed := data.maxUsed()
	heapBase, err := alignedWASMHeapBase(maxUsed)
	if err != nil {
		return nil, err
	}
	memoryMinPages := wasmMemoryMinPagesForBytes(heapBase)

	var module bytes.Buffer
	module.Write([]byte{0x00, 0x61, 0x73, 0x6d}) // \0asm
	module.Write([]byte{0x01, 0x00, 0x00, 0x00}) // version 1

	writeSection(&module, 1, func(sec *bytes.Buffer) {
		writeULEB(sec, uint32(len(typeEntries)))
		for _, t := range typeEntries {
			sec.WriteByte(0x60)
			writeULEB(sec, uint32(len(t.paramTypes)))
			sec.Write(t.paramTypes)
			writeULEB(sec, uint32(len(t.returnTypes)))
			sec.Write(t.returnTypes)
		}
	})

	writeSection(&module, 2, func(sec *bytes.Buffer) {
		writeULEB(sec, uint32(len(imports)))
		for i, imp := range imports {
			writeName(sec, imp.Module)
			writeName(sec, imp.Name)
			sec.WriteByte(0x00) // import kind: func
			writeULEB(sec, importTypeIdx[i])
		}
	})

	writeSection(&module, 3, func(sec *bytes.Buffer) {
		writeULEB(sec, uint32(len(funcTypeIdx)))
		for _, idx := range funcTypeIdx {
			writeULEB(sec, idx)
		}
	})

	writeSection(&module, 5, func(sec *bytes.Buffer) {
		writeULEB(sec, 1)   // one memory
		sec.WriteByte(0x00) // limits: min only
		writeULEB(sec, memoryMinPages)
	})

	writeSection(&module, 6, func(sec *bytes.Buffer) {
		writeULEB(sec, uint32(1+obj.GlobalSlots)) // heap plus lowered global slots
		sec.WriteByte(0x7f)
		sec.WriteByte(0x01) // mutable
		writeI32Const(sec, int32(heapBase))
		sec.WriteByte(0x0b) // end init expr
		for i := 0; i < obj.GlobalSlots; i++ {
			sec.WriteByte(0x7f)
			sec.WriteByte(0x01) // mutable
			init := int32(0)
			if i < len(obj.GlobalInits) {
				init = obj.GlobalInits[i]
			}
			writeI32Const(sec, init)
			sec.WriteByte(0x0b) // end init expr
		}
	})

	writeSection(&module, 7, func(sec *bytes.Buffer) {
		writeULEB(sec, uint32(3+len(explicitExports)))

		writeName(sec, "memory")
		sec.WriteByte(0x02) // export kind: memory
		writeULEB(sec, 0)

		writeName(sec, "tetra_main")
		sec.WriteByte(0x00) // export kind: func
		writeULEB(sec, mainFuncIdx)

		writeName(sec, "__tetra_heap_cursor")
		sec.WriteByte(0x03) // export kind: global
		writeULEB(sec, heapGlobalIndex)

		for _, fn := range explicitExports {
			writeName(sec, fn.ExportName)
			sec.WriteByte(0x00) // export kind: func
			writeULEB(sec, funcIndexByName[fn.Name])
		}
	})

	writeSection(&module, 10, func(sec *bytes.Buffer) {
		writeULEB(sec, uint32(len(codeBodies)))
		for _, body := range codeBodies {
			writeULEB(sec, uint32(len(body)))
			sec.Write(body)
		}
	})

	if data.segmentCount() > 0 {
		writeSection(&module, 11, func(sec *bytes.Buffer) {
			writeULEB(sec, data.segmentCount())
			if len(data.rdata) > 0 {
				writeWasmActiveDataSegmentV1(
					sec,
					dataBase,
					wasmrdata.PublishBeforeInstance(data.rdata),
				)
			}
			if len(data.mutable) > 0 {
				writeWasmActiveDataSegmentV1(
					sec,
					data.mutableBase(),
					append([]byte(nil), data.mutable...),
				)
			}
		})
	}

	if len(devPatches) > 0 {
		writeSection(&module, 0, func(sec *bytes.Buffer) {
			writeName(sec, "tetra.dev.const.v1")
			writeULEB(sec, uint32(len(devPatches)))
			for _, function := range devPatches {
				writeName(sec, function.Name)
				writeULEB(sec, function.Ordinal)
				writeULEB(sec, uint32(len(function.Patches)))
				for _, patch := range function.Patches {
					writeULEB(sec, patch.Offset)
					var raw [4]byte
					binary.LittleEndian.PutUint32(raw[:], uint32(patch.Value))
					sec.Write(raw[:])
				}
			}
		})
	}

	return module.Bytes(), nil
}

func LoaderModule(wasmFileName string) []byte {
	if wasmFileName == "" {
		wasmFileName = "app.wasm"
	}
	textRuntimeFileName := escapeJSLiteral(textRuntimeFileName(wasmFileName))
	wasmFileName = escapeJSLiteral(wasmFileName)
	scalarTrap := runtimeabi.ScalarTrapContractV1()
	divideByZeroDiagnostic := escapeJSLiteral(
		string(scalarTrap.IntegerDivideByZeroDiagnostic),
	)
	unknownCodeDiagnostic := escapeJSLiteral(string(scalarTrap.UnknownCodeDiagnostic))
	src := strings.Join([]string{
		"const TETRA_WASM_URL = new URL(\"" + wasmFileName + "\", import.meta.url);",
		"const TETRA_TEXT_RUNTIME_URL = new URL(\"" + textRuntimeFileName + "\", import.meta.url);",
		"const TETRA_TEXT_RUNTIME_SHA256 = \"" + TextRuntimeWASMSHA256() + "\";",
		"const TETRA_TEXT_RUNTIME_MAX_BYTES = 64 * 1024 * 1024;",
		"const TETRA_TEXT_BRIDGE_MAX_BYTES = 8 * 1024 * 1024;",
		"const TETRA_ASSET_BRIDGE_MAX_BYTES = 40 * 1024 * 1024;",
		"const TETRA_ASSET_INPUT_MAX_BYTES = 16 * 1024 * 1024;",
		"const TETRA_ASSET_OUTPUT_MAX_BYTES = 16 * 1024 * 1024;",
		"const TETRA_TEXT_FONT_MAX_BYTES = 6 * 1024 * 1024;",
		"const TETRA_TEXT_INPUT_MAX_BYTES = 1024 * 1024;",
		"const TETRA_TEXT_SHAPE_OUTPUT_MAX_BYTES = 1024 * 1024;",
		"const TETRA_TEXT_RASTER_OUTPUT_MAX_BYTES = 1024 * 1024;",
		"const TETRA_SCALAR_TRAP_EXIT_EQUIVALENT = 70;",
		"const TETRA_SCALAR_DIVIDE_BY_ZERO_DIAGNOSTIC = \"" + divideByZeroDiagnostic + "\";",
		"const TETRA_SCALAR_ABI_MISMATCH_DIAGNOSTIC = \"" + unknownCodeDiagnostic + "\";",
		"",
		"class TetraScalarTrapV1 extends Error {",
		"  constructor(code, diagnostic) {",
		"    super(diagnostic);",
		"    this.name = \"TetraScalarTrapV1\";",
		"    this.trapCode = code >>> 0;",
		"    this.diagnosticUTF8 = diagnostic;",
		"    this.exitEquivalent = TETRA_SCALAR_TRAP_EXIT_EQUIVALENT;",
		"  }",
		"}",
		"",
		"function createScalarRuntimeV1() {",
		"  return {",
		"    scalar_trap_v1(code) {",
		"      const trapCode = code >>> 0;",
		"      const diagnostic = trapCode === 1 ? TETRA_SCALAR_DIVIDE_BY_ZERO_DIAGNOSTIC : TE" +
			"TRA_SCALAR_ABI_MISMATCH_DIAGNOSTIC;",
		"      throw new TetraScalarTrapV1(trapCode, diagnostic);",
		"    },",
		"  };",
		"}",
		"",
		"function memoryView(instance) {",
		"  const memory = instance.exports.memory;",
		"  if (!(memory instanceof WebAssembly.Memory)) {",
		"    throw new Error(\"" + webImportModule + ": missing exported memory\");",
		"  }",
		"  return new Uint8Array(memory.buffer);",
		"}",
		"",
		"function surfaceHostV2ImportUsed(module) {",
		"  return WebAssembly.Module.imports(module).some((entry) =>",
		"    entry.module === \"tetra_surface_host_v2\");",
		"}",
		"",
		surfaceHostV2BrowserBridgeSource(),
		"",
		"function readUTF8(instance, ptr, len) {",
		"  const view = memoryView(instance);",
		"  const start = ptr >>> 0;",
		"  const end = (ptr + len) >>> 0;",
		"  return new TextDecoder().decode(view.subarray(start, end));",
		"}",
		"",
		"function createSurfaceHost(instanceRef) {",
		"  const surfaces = new Map();",
		"  let nextHandle = 1;",
		"  let clipboard = new Uint8Array([84, 101, 116]);",
		"  return {",
		"    __tetra_surface_open(titlePtr, titleLen, width, height) {",
		"      const instance = instanceRef.instance;",
		"      const title = instance ? readUTF8(instance, titlePtr | 0, titleLen | 0) : \"\";",
		"      const handle = nextHandle++;",
		"      surfaces.set(handle, { title, width: width | 0, height: height | 0, presented: 0 });",
		"      return handle | 0;",
		"    },",
		"    __tetra_surface_close(handle) {",
		"      surfaces.delete(handle | 0);",
		"      return 0;",
		"    },",
		"    __tetra_surface_poll_event_kind(handle) {",
		"      return surfaces.has(handle | 0) ? 5 : 1;",
		"    },",
		"    __tetra_surface_poll_event_x(handle) {",
		"      return surfaces.has(handle | 0) ? 48 : 0;",
		"    },",
		"    __tetra_surface_poll_event_y(handle) {",
		"      return surfaces.has(handle | 0) ? 96 : 0;",
		"    },",
		"    __tetra_surface_poll_event_button(handle) {",
		"      return surfaces.has(handle | 0) ? 1 : 0;",
		"    },",
		"    __tetra_surface_poll_event_into(handle, eventPtr, eventLen) {",
		"      const instance = instanceRef.instance;",
		"      const surface = surfaces.get(handle | 0);",
		"      if (!surface || !instance || (eventLen | 0) < 9) {",
		"        return 0;",
		"      }",
		"      const view = new DataView(instance.exports.memory.buffer);",
		"      const start = eventPtr >>> 0;",
		"      if (start + 36 > view.byteLength) {",
		"        return 0;",
		"      }",
		"      view.setInt32(start, 5, true);",
		"      view.setInt32(start + 4, 48, true);",
		"      view.setInt32(start + 8, 96, true);",
		"      view.setInt32(start + 12, 1, true);",
		"      view.setInt32(start + 16, 0, true);",
		"      view.setInt32(start + 20, surface.width | 0, true);",
		"      view.setInt32(start + 24, surface.height | 0, true);",
		"      view.setInt32(start + 28, 0, true);",
		"      view.setInt32(start + 32, 0, true);",
		"      return 9;",
		"    },",
		"    __tetra_surface_poll_event_text_len(handle) {",
		"      return surfaces.has(handle | 0) ? 2 : 0;",
		"    },",
		"    __tetra_surface_poll_event_text_into(handle, textPtr, textLen) {",
		"      const instance = instanceRef.instance;",
		"      if (!surfaces.has(handle | 0) || !instance || (textLen | 0) < 2) {",
		"        return 0;",
		"      }",
		"      const view = memoryView(instance);",
		"      const start = textPtr >>> 0;",
		"      if (start + 2 > view.length) {",
		"        return 0;",
		"      }",
		"      view[start] = 79;",
		"      view[start + 1] = 75;",
		"      return 2;",
		"    },",
		"    __tetra_surface_clipboard_write_text(handle, textPtr, textLen) {",
		"      const instance = instanceRef.instance;",
		"      if (!surfaces.has(handle | 0) || !instance || (textLen | 0) < 0) {",
		"        return 0;",
		"      }",
		"      const view = memoryView(instance);",
		"      const start = textPtr >>> 0;",
		"      const len = textLen | 0;",
		"      if (start + len > view.length) {",
		"        return 0;",
		"      }",
		"      clipboard = new Uint8Array(view.subarray(start, start + len));",
		"      return len;",
		"    },",
		"    __tetra_surface_clipboard_read_text_into(handle, textPtr, textLen) {",
		"      const instance = instanceRef.instance;",
		"      if (!surfaces.has(handle | 0) || !instance) {",
		"        return 0;",
		"      }",
		"      const view = memoryView(instance);",
		"      const start = textPtr >>> 0;",
		"      const cap = textLen | 0;",
		"      const copied = Math.min(cap, clipboard.length) | 0;",
		"      if (copied < 0 || start + copied > view.length) {",
		"        return 0;",
		"      }",
		"      view.set(clipboard.subarray(0, copied), start);",
		"      return copied;",
		"    },",
		"    __tetra_surface_poll_composition_into(handle, eventPtr, eventLen) {",
		"      const instance = instanceRef.instance;",
		"      if (!surfaces.has(handle | 0) || !instance || (eventLen | 0) < 4) {",
		"        return 0;",
		"      }",
		"      const view = new DataView(instance.exports.memory.buffer);",
		"      const start = eventPtr >>> 0;",
		"      if (start + 16 > view.byteLength) {",
		"        return 0;",
		"      }",
		"      view.setInt32(start, 1, true);",
		"      view.setInt32(start + 4, 1, true);",
		"      view.setInt32(start + 8, 1, true);",
		"      view.setInt32(start + 12, 1, true);",
		"      return 4;",
		"    },",
		"    __tetra_surface_begin_frame(handle) {",
		"      return surfaces.has(handle | 0) ? 0 : 1;",
		"    },",
		"    __tetra_surface_present_rgba(handle, pixelsPtr, pixelsLen, width, height, stride) {",
		"      const surface = surfaces.get(handle | 0);",
		"      if (!surface) {",
		"        return 1;",
		"      }",
		"      surface.width = width | 0;",
		"      surface.height = height | 0;",
		"      surface.presented = (surface.presented + 1) | 0;",
		("      surface.lastFrame = { pixelsPtr: pixelsPtr | 0, " +
			"pixelsLen: pixelsLen | 0, stride: stride | 0 };"),
		"      return 0;",
		"    },",
		"    __tetra_surface_now_ms() {",
		"      const now = globalThis.performance && typeof globalThis.performance.now === \"function\" ? Math.floor(globalThis.performance.now()) : 0;",
		"      return Math.max(0, Math.min(2147483647, now)) | 0;",
		"    },",
		"    __tetra_surface_request_redraw(handle) {",
		"      return surfaces.has(handle | 0) ? 0 : 1;",
		"    },",
		"  };",
		"}",
		"",
		"function surfaceV2TextImportUsed(module) {",
		"  const names = new Set([",
		"    \"__tetra_surface_v2_text_capabilities\",",
		"    \"__tetra_surface_v2_register_font_pack\",",
		"    \"__tetra_surface_v2_register_font\",",
		"    \"__tetra_surface_v2_release_font\",",
		"    \"__tetra_surface_v2_shape_utf8\",",
		"    \"__tetra_surface_v2_raster_glyph\",",
		"    \"__tetra_surface_v2_allocation_snapshot\",",
		"    \"__tetra_surface_v2_asset_capabilities\",",
		"    \"__tetra_surface_v2_asset_sha256\",",
		"    \"__tetra_surface_v2_asset_probe\",",
		"    \"__tetra_surface_v2_asset_decode\",",
		"  ]);",
		"  return WebAssembly.Module.imports(module).some((entry) =>",
		"    entry.module === \"tetra_surface_runtime_v2\" && names.has(entry.name));",
		"}",
		"",
		"async function sha256Hex(bytes) {",
		"  if (!globalThis.crypto || !globalThis.crypto.subtle) {",
		"    throw new Error(\"tetra Surface v2: Web Crypto SHA-256 is unavailable\");",
		"  }",
		"  const digest = await globalThis.crypto.subtle.digest(\"SHA-256\", bytes);",
		"  return Array.from(new Uint8Array(digest), (value) => value.toString(16).padStart(2, \"0\")).join(\"\");",
		"}",
		"",
		"function createSurfaceV2WASI(runtimeRef) {",
		"  const badFileDescriptor = () => 8;",
		"  return {",
		"    environ_sizes_get(countPtr, sizePtr) {",
		"      const instance = runtimeRef.instance;",
		"      if (!instance) throw new Error(\"tetra Surface v2: text runtime is not initialized\");",
		"      const view = new DataView(instance.exports.memory.buffer);",
		"      view.setUint32(countPtr >>> 0, 0, true);",
		"      view.setUint32(sizePtr >>> 0, 0, true);",
		"      return 0;",
		"    },",
		"    environ_get() { return 0; },",
		"    fd_close: badFileDescriptor,",
		"    fd_fdstat_get: badFileDescriptor,",
		"    fd_fdstat_set_flags: badFileDescriptor,",
		"    fd_prestat_get: badFileDescriptor,",
		"    fd_prestat_dir_name: badFileDescriptor,",
		"    fd_read: badFileDescriptor,",
		"    fd_seek: badFileDescriptor,",
		"    fd_write: badFileDescriptor,",
		"    path_open: badFileDescriptor,",
		"    proc_exit(code) { throw new Error(\"tetra Surface v2: text runtime exited with \" + (code | 0)); },",
		"  };",
		"}",
		"",
		"async function loadSurfaceV2TextRuntime(runtimeURL) {",
		"  const response = await fetch(runtimeURL);",
		"  if (!response.ok) {",
		"    throw new Error(\"tetra Surface v2: text runtime fetch failed: \" + response.status);",
		"  }",
		"  const bytes = await response.arrayBuffer();",
		"  const digest = await sha256Hex(bytes);",
		"  if (digest !== TETRA_TEXT_RUNTIME_SHA256) {",
		"    throw new Error(\"tetra Surface v2: text runtime SHA-256 mismatch: \" + digest);",
		"  }",
		"  const module = await WebAssembly.compile(bytes);",
		"  const allowedWASI = new Set([",
		"    \"environ_get\", \"environ_sizes_get\", \"fd_close\", \"fd_fdstat_get\",",
		"    \"fd_fdstat_set_flags\", \"fd_prestat_get\", \"fd_prestat_dir_name\",",
		"    \"fd_read\", \"fd_seek\", \"fd_write\", \"path_open\", \"proc_exit\",",
		"  ]);",
		"  for (const entry of WebAssembly.Module.imports(module)) {",
		"    if (entry.module !== \"wasi_snapshot_preview1\" || entry.kind !== \"function\" || !allowedWASI.has(entry.name)) {",
		"      throw new Error(\"tetra Surface v2: forbidden text runtime import \" + entry.module + \".\" + entry.name);",
		"    }",
		"  }",
		"  const runtimeRef = { instance: null };",
		"  const instance = await WebAssembly.instantiate(module, {",
		"    wasi_snapshot_preview1: createSurfaceV2WASI(runtimeRef),",
		"  });",
		"  runtimeRef.instance = instance;",
		"  const exports = instance.exports;",
		"  if (!(exports.memory instanceof WebAssembly.Memory)) {",
		"    throw new Error(\"tetra Surface v2: text runtime missing memory export\");",
		"  }",
		"  if (exports.memory.buffer.byteLength > TETRA_TEXT_RUNTIME_MAX_BYTES) {",
		"    throw new Error(\"tetra Surface v2: support runtime exceeds the 64 MiB memory governor\");",
		"  }",
		"  const required = [",
		"    \"__tetra_surface_v2_text_capabilities\",",
		"    \"__tetra_surface_v2_text_alloc\", \"__tetra_surface_v2_text_free\",",
		"    \"__tetra_surface_v2_register_font_pack\", \"__tetra_surface_v2_register_font\", \"__tetra_surface_v2_release_font\",",
		"    \"__tetra_surface_v2_shape_utf8\", \"__tetra_surface_v2_raster_glyph\",",
		"    \"__tetra_surface_v2_allocation_snapshot\",",
		"    \"__tetra_surface_v2_asset_capabilities\", \"__tetra_surface_v2_asset_sha256\",",
		"    \"__tetra_surface_v2_asset_probe\", \"__tetra_surface_v2_asset_decode\",",
		"  ];",
		"  for (const name of required) {",
		"    if (typeof exports[name] !== \"function\") throw new Error(\"tetra Surface v2: text runtime missing function export \" + name);",
		"  }",
		"  if ((exports.__tetra_surface_v2_text_capabilities() | 0) !== 7) {",
		"    throw new Error(\"tetra Surface v2: text runtime capability mismatch\");",
		"  }",
		"  if ((exports.__tetra_surface_v2_asset_capabilities() | 0) !== 15) {",
		"    throw new Error(\"tetra Surface v2: asset runtime capability mismatch\");",
		"  }",
		"  return instance;",
		"}",
		"",
		"function checkedSurfaceV2Bytes(instance, ptr, len, limit) {",
		"  ptr |= 0; len |= 0;",
		"  if (ptr < 0 || len < 0 || len > limit) return null;",
		"  const view = memoryView(instance);",
		"  const end = ptr + len;",
		"  if (end < ptr || end > view.byteLength) return null;",
		"  return view.subarray(ptr, end);",
		"}",
		"",
		"function surfaceV2BridgeRequestFits(limit, ...lengths) {",
		"  let total = 0;",
		"  for (const length of lengths) {",
		"    if (!Number.isSafeInteger(length) || length < 0 || length > limit - total) return false;",
		"    total += length;",
		"  }",
		"  return true;",
		"}",
		"",
		"function createSurfaceRuntimeV2(instanceRef, textRuntime) {",
		"  const requireTextRuntime = () => {",
		"    if (!textRuntime) throw new Error(\"tetra Surface v2: text runtime was not loaded\");",
		"    if (textRuntime.exports.memory.buffer.byteLength > TETRA_TEXT_RUNTIME_MAX_BYTES) {",
		"      throw new Error(\"tetra Surface v2: support runtime exceeded the 64 MiB memory governor\");",
		"    }",
		"    return textRuntime.exports;",
		"  };",
		"  const allocate = (exports, bytes) => {",
		"    return exports.__tetra_surface_v2_text_alloc(Math.max(1, bytes | 0)) >>> 0;",
		"  };",
		"  let allocationSnapshotCopy = 0;",
		"  return {",
		"    __tetra_surface_v2_abi_version() {",
		"      return 2;",
		"    },",
		"    __tetra_surface_v2_text_capabilities() {",
		"      return requireTextRuntime().__tetra_surface_v2_text_capabilities() | 0;",
		"    },",
		"    __tetra_surface_v2_register_font_pack(packID, outHandlePtr) {",
		"      const app = instanceRef.instance;",
		"      const outHandle = app && checkedSurfaceV2Bytes(app, outHandlePtr, 4, 4);",
		"      if (!outHandle) return 1;",
		"      const runtime = requireTextRuntime();",
		"      if (typeof runtime.__tetra_surface_v2_register_font_pack !== \"function\") return 8;",
		"      let handleCopy = 0;",
		"      try {",
		"        handleCopy = allocate(runtime, 4);",
		"        if (!handleCopy) return 7;",
		"        new DataView(runtime.memory.buffer).setInt32(handleCopy, 0, true);",
		"        const status = runtime.__tetra_surface_v2_register_font_pack(packID | 0, handleCopy) | 0;",
		"        if (status === 0) outHandle.set(new Uint8Array(runtime.memory.buffer, handleCopy, 4), 0);",
		"        return status;",
		"      } finally {",
		"        if (handleCopy) runtime.__tetra_surface_v2_text_free(handleCopy);",
		"      }",
		"    },",
		"    __tetra_surface_v2_register_font(fontPtr, fontLen, faceIndex, flags, outHandlePtr) {",
		"      const app = instanceRef.instance;",
		"      const font = app && checkedSurfaceV2Bytes(app, fontPtr, fontLen, TETRA_TEXT_FONT_MAX_BYTES);",
		"      const outHandle = app && checkedSurfaceV2Bytes(app, outHandlePtr, 4, 4);",
		"      if (!font || !outHandle || !surfaceV2BridgeRequestFits(TETRA_TEXT_BRIDGE_MAX_BYTES, font.length, 4)) return 1;",
		"      const runtime = requireTextRuntime();",
		"      let fontCopy = 0;",
		"      let handleCopy = 0;",
		"      try {",
		"        fontCopy = allocate(runtime, font.length);",
		"        handleCopy = allocate(runtime, 4);",
		"        if (!fontCopy || !handleCopy) return 7;",
		"        new Uint8Array(runtime.memory.buffer, fontCopy, font.length).set(font);",
		"        new DataView(runtime.memory.buffer).setInt32(handleCopy, 0, true);",
		"        const status = runtime.__tetra_surface_v2_register_font(fontCopy, font.length, faceIndex | 0, flags | 0, handleCopy) | 0;",
		"        if (status === 0) outHandle.set(new Uint8Array(runtime.memory.buffer, handleCopy, 4), 0);",
		"        return status;",
		"      } finally {",
		"        if (handleCopy) runtime.__tetra_surface_v2_text_free(handleCopy);",
		"        if (fontCopy) runtime.__tetra_surface_v2_text_free(fontCopy);",
		"      }",
		"    },",
		"    __tetra_surface_v2_release_font(handle) {",
		"      return requireTextRuntime().__tetra_surface_v2_release_font(handle | 0) | 0;",
		"    },",
		"    __tetra_surface_v2_allocation_snapshot(outPtr, outWordCap) {",
		"      const outputWords = outWordCap | 0;",
		"      if (outputWords < 4) return 4;",
		"      const app = instanceRef.instance;",
		"      const output = app && checkedSurfaceV2Bytes(app, outPtr, 16, 16);",
		"      if (!output) return 1;",
		"      const runtime = requireTextRuntime();",
		"      if (!allocationSnapshotCopy) allocationSnapshotCopy = allocate(runtime, 16);",
		"      if (!allocationSnapshotCopy) return 7;",
		"      const status = runtime.__tetra_surface_v2_allocation_snapshot(allocationSnapshotCopy, 4) | 0;",
		"      if (status === 0) output.set(new Uint8Array(runtime.memory.buffer, allocationSnapshotCopy, 16), 0);",
		"      return status;",
		"    },",
		"    __tetra_surface_v2_shape_utf8(handle, textPtr, textLen, styleWord, outPtr, outWordCap, requiredPtr, flags) {",
		"      const app = instanceRef.instance;",
		"      const outputWords = outWordCap | 0;",
		"      const outputBytes = outputWords >= 0 && outputWords <= TETRA_TEXT_SHAPE_OUTPUT_MAX_BYTES / 4 ? outputWords * 4 : -1;",
		"      const text = app && checkedSurfaceV2Bytes(app, textPtr, textLen, TETRA_TEXT_INPUT_MAX_BYTES);",
		"      const output = app && outputBytes >= 0 && checkedSurfaceV2Bytes(app, outPtr, outputBytes, TETRA_TEXT_SHAPE_OUTPUT_MAX_BYTES);",
		"      const required = app && checkedSurfaceV2Bytes(app, requiredPtr, 4, 4);",
		"      if (!text || !output || !required || !surfaceV2BridgeRequestFits(TETRA_TEXT_BRIDGE_MAX_BYTES, text.length, outputBytes, 4)) return 1;",
		"      const runtime = requireTextRuntime();",
		"      let textCopy = 0;",
		"      let outputCopy = 0;",
		"      let requiredCopy = 0;",
		"      try {",
		"        textCopy = allocate(runtime, text.length);",
		"        outputCopy = allocate(runtime, outputBytes);",
		"        requiredCopy = allocate(runtime, 4);",
		"        if (!textCopy || !outputCopy || !requiredCopy) return 7;",
		"        if (text.length > 0) new Uint8Array(runtime.memory.buffer, textCopy, text.length).set(text);",
		"        new DataView(runtime.memory.buffer).setInt32(requiredCopy, 0, true);",
		"        const status = runtime.__tetra_surface_v2_shape_utf8(handle | 0, textCopy, text.length, styleWord | 0, outputCopy, outputWords, requiredCopy, flags | 0) | 0;",
		"        if (status === 0 || status === 4) {",
		"          const requiredWords = new DataView(runtime.memory.buffer).getInt32(requiredCopy, true);",
		"          if (requiredWords < 0 || (status === 0 && requiredWords > outputWords)) return 7;",
		"          required.set(new Uint8Array(runtime.memory.buffer, requiredCopy, 4), 0);",
		"          const written = requiredWords * 4;",
		"          if (status === 0 && written > 0) output.set(new Uint8Array(runtime.memory.buffer, outputCopy, written), 0);",
		"        }",
		"        return status;",
		"      } finally {",
		"        if (requiredCopy) runtime.__tetra_surface_v2_text_free(requiredCopy);",
		"        if (outputCopy) runtime.__tetra_surface_v2_text_free(outputCopy);",
		"        if (textCopy) runtime.__tetra_surface_v2_text_free(textCopy);",
		"      }",
		"    },",
		"    __tetra_surface_v2_raster_glyph(handle, glyphID, size26_6, pixelsPtr, pixelCap, metricsPtr, metricCap, requiredPtr) {",
		"      const app = instanceRef.instance;",
		"      const pixelBytes = pixelCap | 0;",
		"      const pixels = app && checkedSurfaceV2Bytes(app, pixelsPtr, pixelBytes, TETRA_TEXT_RASTER_OUTPUT_MAX_BYTES);",
		"      const metricWords = metricCap | 0;",
		"      const metricBytes = metricWords >= 0 && metricWords <= 1024 ? metricWords * 4 : -1;",
		"      const metrics = app && metricBytes >= 0 && checkedSurfaceV2Bytes(app, metricsPtr, metricBytes, 4096);",
		"      const required = app && checkedSurfaceV2Bytes(app, requiredPtr, 4, 4);",
		"      if (!pixels || !metrics || !required || !surfaceV2BridgeRequestFits(TETRA_TEXT_BRIDGE_MAX_BYTES, pixelBytes, metricBytes, 4)) return 1;",
		"      const runtime = requireTextRuntime();",
		"      let pixelsCopy = 0;",
		"      let metricsCopy = 0;",
		"      let requiredCopy = 0;",
		"      try {",
		"        pixelsCopy = allocate(runtime, pixelBytes);",
		"        metricsCopy = allocate(runtime, metricBytes);",
		"        requiredCopy = allocate(runtime, 4);",
		"        if (!pixelsCopy || !metricsCopy || !requiredCopy) return 7;",
		"        new DataView(runtime.memory.buffer).setInt32(requiredCopy, 0, true);",
		"        const status = runtime.__tetra_surface_v2_raster_glyph(handle | 0, glyphID | 0, size26_6 | 0, pixelsCopy, pixelBytes, metricsCopy, metricWords, requiredCopy) | 0;",
		"        if (status === 0 || status === 4) {",
		"          const requiredBytes = new DataView(runtime.memory.buffer).getInt32(requiredCopy, true);",
		"          if (requiredBytes < 0 || (status === 0 && requiredBytes > pixelBytes)) return 7;",
		"          required.set(new Uint8Array(runtime.memory.buffer, requiredCopy, 4), 0);",
		"          if (metricBytes > 0) metrics.set(new Uint8Array(runtime.memory.buffer, metricsCopy, metricBytes), 0);",
		"          if (status === 0 && requiredBytes > 0) pixels.set(new Uint8Array(runtime.memory.buffer, pixelsCopy, requiredBytes), 0);",
		"        }",
		"        return status;",
		"      } finally {",
		"        if (requiredCopy) runtime.__tetra_surface_v2_text_free(requiredCopy);",
		"        if (metricsCopy) runtime.__tetra_surface_v2_text_free(metricsCopy);",
		"        if (pixelsCopy) runtime.__tetra_surface_v2_text_free(pixelsCopy);",
		"      }",
		"    },",
		"    __tetra_surface_v2_asset_capabilities() {",
		"      return requireTextRuntime().__tetra_surface_v2_asset_capabilities() | 0;",
		"    },",
		"    __tetra_surface_v2_asset_sha256(bytesPtr, bytesLen, outPtr, outWordCap) {",
		"      const app = instanceRef.instance;",
		"      const encoded = app && checkedSurfaceV2Bytes(app, bytesPtr, bytesLen, TETRA_ASSET_INPUT_MAX_BYTES);",
		"      const outputWords = outWordCap | 0;",
		"      const output = app && outputWords >= 8 && checkedSurfaceV2Bytes(app, outPtr, 32, 32);",
		"      if (!encoded || !output || !surfaceV2BridgeRequestFits(TETRA_ASSET_BRIDGE_MAX_BYTES, encoded.length, 32)) return 1;",
		"      const runtime = requireTextRuntime();",
		"      let encodedCopy = 0;",
		"      let outputCopy = 0;",
		"      try {",
		"        encodedCopy = allocate(runtime, encoded.length);",
		"        outputCopy = allocate(runtime, 32);",
		"        if (!encodedCopy || !outputCopy) return 6;",
		"        if (encoded.length > 0) new Uint8Array(runtime.memory.buffer, encodedCopy, encoded.length).set(encoded);",
		"        const status = runtime.__tetra_surface_v2_asset_sha256(encodedCopy, encoded.length, outputCopy, outputWords) | 0;",
		"        if (status === 0) output.set(new Uint8Array(runtime.memory.buffer, outputCopy, 32), 0);",
		"        return status;",
		"      } finally {",
		"        if (outputCopy) runtime.__tetra_surface_v2_text_free(outputCopy);",
		"        if (encodedCopy) runtime.__tetra_surface_v2_text_free(encodedCopy);",
		"      }",
		"    },",
		"    __tetra_surface_v2_asset_probe(bytesPtr, bytesLen, format, maxInput, maxWidth, maxHeight, maxDecoded, maxMillis, infoPtr, infoWordCap) {",
		"      const app = instanceRef.instance;",
		"      const encoded = app && checkedSurfaceV2Bytes(app, bytesPtr, bytesLen, TETRA_ASSET_INPUT_MAX_BYTES);",
		"      const infoWords = infoWordCap | 0;",
		"      const info = app && checkedSurfaceV2Bytes(app, infoPtr, 24, 24);",
		"      if (!encoded || !info || !surfaceV2BridgeRequestFits(TETRA_ASSET_BRIDGE_MAX_BYTES, encoded.length, 24)) return 1;",
		"      const runtime = requireTextRuntime();",
		"      let encodedCopy = 0;",
		"      let infoCopy = 0;",
		"      try {",
		"        encodedCopy = allocate(runtime, encoded.length);",
		"        infoCopy = allocate(runtime, 24);",
		"        if (!encodedCopy || !infoCopy) return 6;",
		"        if (encoded.length > 0) new Uint8Array(runtime.memory.buffer, encodedCopy, encoded.length).set(encoded);",
		"        const status = runtime.__tetra_surface_v2_asset_probe(encodedCopy, encoded.length, format | 0, maxInput | 0, maxWidth | 0, maxHeight | 0, maxDecoded | 0, maxMillis | 0, infoCopy, infoWords) | 0;",
		"        if (status === 0) info.set(new Uint8Array(runtime.memory.buffer, infoCopy, 24), 0);",
		"        return status;",
		"      } finally {",
		"        if (infoCopy) runtime.__tetra_surface_v2_text_free(infoCopy);",
		"        if (encodedCopy) runtime.__tetra_surface_v2_text_free(encodedCopy);",
		"      }",
		"    },",
		"    __tetra_surface_v2_asset_decode(bytesPtr, bytesLen, format, maxInput, maxWidth, maxHeight, maxDecoded, maxMillis, pixelsPtr, pixelCap, infoPtr, infoWordCap, requiredPtr, requiredWordCap) {",
		"      const app = instanceRef.instance;",
		"      const encoded = app && checkedSurfaceV2Bytes(app, bytesPtr, bytesLen, TETRA_ASSET_INPUT_MAX_BYTES);",
		"      const pixelBytes = pixelCap | 0;",
		"      const pixels = app && checkedSurfaceV2Bytes(app, pixelsPtr, pixelBytes, TETRA_ASSET_OUTPUT_MAX_BYTES);",
		"      const infoWords = infoWordCap | 0;",
		"      const info = app && checkedSurfaceV2Bytes(app, infoPtr, 24, 24);",
		"      const requiredWords = requiredWordCap | 0;",
		"      const required = app && checkedSurfaceV2Bytes(app, requiredPtr, 4, 4);",
		"      if (!encoded || !pixels || !info || !required || !surfaceV2BridgeRequestFits(TETRA_ASSET_BRIDGE_MAX_BYTES, encoded.length, pixelBytes, 24, 4)) return 1;",
		"      const runtime = requireTextRuntime();",
		"      let encodedCopy = 0;",
		"      let pixelsCopy = 0;",
		"      let infoCopy = 0;",
		"      let requiredCopy = 0;",
		"      try {",
		"        encodedCopy = allocate(runtime, encoded.length);",
		"        pixelsCopy = allocate(runtime, pixelBytes);",
		"        infoCopy = allocate(runtime, 24);",
		"        requiredCopy = allocate(runtime, 4);",
		"        if (!encodedCopy || !pixelsCopy || !infoCopy || !requiredCopy) return 6;",
		"        if (encoded.length > 0) new Uint8Array(runtime.memory.buffer, encodedCopy, encoded.length).set(encoded);",
		"        new DataView(runtime.memory.buffer).setInt32(requiredCopy, 0, true);",
		"        const status = runtime.__tetra_surface_v2_asset_decode(encodedCopy, encoded.length, format | 0, maxInput | 0, maxWidth | 0, maxHeight | 0, maxDecoded | 0, maxMillis | 0, pixelsCopy, pixelBytes, infoCopy, infoWords, requiredCopy, requiredWords) | 0;",
		"        if (status === 0 || status === 4) {",
		"          const requiredBytes = new DataView(runtime.memory.buffer).getInt32(requiredCopy, true);",
		"          if (requiredBytes < 0 || requiredBytes > TETRA_ASSET_OUTPUT_MAX_BYTES || (status === 0 && requiredBytes > pixelBytes)) return 6;",
		"          info.set(new Uint8Array(runtime.memory.buffer, infoCopy, 24), 0);",
		"          required.set(new Uint8Array(runtime.memory.buffer, requiredCopy, 4), 0);",
		"          if (status === 0 && requiredBytes > 0) pixels.set(new Uint8Array(runtime.memory.buffer, pixelsCopy, requiredBytes), 0);",
		"        }",
		"        return status;",
		"      } finally {",
		"        if (requiredCopy) runtime.__tetra_surface_v2_text_free(requiredCopy);",
		"        if (infoCopy) runtime.__tetra_surface_v2_text_free(infoCopy);",
		"        if (pixelsCopy) runtime.__tetra_surface_v2_text_free(pixelsCopy);",
		"        if (encodedCopy) runtime.__tetra_surface_v2_text_free(encodedCopy);",
		"      }",
		"    },",
		"    // WebGPU presentation is owned by Surface Host v2. Vulkan is never",
		"    // advertised or emulated in the app runtime; these target stubs keep",
		"    // one portable presenter source fail-closed without touching outputs.",
		"    __tetra_surface_v2_vulkan_abi_version() { return 0; },",
		"    __tetra_surface_v2_vulkan_probe() { return 8; },",
		"    __tetra_surface_v2_vulkan_device_create() { return 8; },",
		"    __tetra_surface_v2_vulkan_device_destroy() { return 8; },",
		"    __tetra_surface_v2_vulkan_submit_empty() { return 8; },",
		"    __tetra_surface_v2_vulkan_shader_probe() { return 8; },",
		"    __tetra_surface_v2_vulkan_compute_probe() { return 8; },",
		"    __tetra_surface_v2_vulkan_fill_bgra() { return 8; },",
		"    __tetra_surface_v2_vulkan_fill_bgra_batch() { return 8; },",
		"    __tetra_surface_v2_vulkan_stats() { return 8; },",
		"  };",
		"}",
		"",
		"function createImports(instanceRef, textRuntime, surfaceHost, surfaceHostV2) {",
		"  return {",
		"    \"" + webImportModule + "\": {",
		"      console_log(ptr, len) {",
		"        const instance = instanceRef.instance;",
		"        if (!instance) {",
		"          throw new Error(\"" + webImportModule + ": instance is not ready\");",
		"        }",
		"        console.log(readUTF8(instance, ptr | 0, len | 0));",
		"      },",
		"      panic(code, ptr, len) {",
		"        const instance = instanceRef.instance;",
		"        let message = \"panic\";",
		"        if (instance) {",
		"          message = readUTF8(instance, ptr | 0, len | 0);",
		"        }",
		"        throw new Error(\"tetra panic(\" + (code | 0) + \"): \" + message);",
		"      },",
		"    },",
		"    \"tetra.runtime\": createScalarRuntimeV1(),",
		"    tetra_surface_host_v1: surfaceHost || createSurfaceHost(instanceRef),",
		"    tetra_surface_host_v2: resolveSurfaceHostV2(instanceRef, surfaceHostV2),",
		"    tetra_surface_runtime_v2: createSurfaceRuntimeV2(instanceRef, textRuntime),",
		"  };",
		"}",
		"",
		"export async function instantiateTetra(moduleURL = TETRA_WASM_URL, textRuntimeURL = null, surfaceHost = null, surfaceHostV2 = null, verifiedModuleBytes = null) {",
		"  const appURL = moduleURL instanceof URL ? moduleURL : new URL(moduleURL, import.meta.url);",
		"  let bytes = verifiedModuleBytes;",
		"  if (!(bytes instanceof ArrayBuffer)) {",
		"    const response = await fetch(appURL);",
		"    if (!response.ok) throw new Error(\"" + webImportModule + ": fetch failed: \" + response.status);",
		"    bytes = await response.arrayBuffer();",
		"  }",
		"  const module = await WebAssembly.compile(bytes);",
		"  if (surfaceHostV2ImportUsed(module) && !surfaceHostV2) {",
		"    throw new Error(\"tetra Surface: a real surface Host ABI v2 bridge is required\");",
		"  }",
		"  let textRuntime = null;",
		"  if (surfaceV2TextImportUsed(module)) {",
		"    const resolvedTextRuntimeURL = textRuntimeURL || (appURL.href === TETRA_WASM_URL.href ? TETRA_TEXT_RUNTIME_URL : new URL(\"" + textRuntimeFileName + "\", appURL));",
		"    textRuntime = await loadSurfaceV2TextRuntime(resolvedTextRuntimeURL);",
		"  }",
		"  const instanceRef = { instance: null };",
		"  const instance = await WebAssembly.instantiate(module, createImports(instanceRef, textRuntime, surfaceHost, surfaceHostV2));",
		"  instanceRef.instance = instance;",
		"  return { module, instance };",
		"}",
		"",
		"function createDefaultSurfaceHostV2Options(options) {",
		"  const documentRef = globalThis.document;",
		"  const root = options && options.surfaceRoot || (documentRef && documentRef.body);",
		"  if (!documentRef || typeof documentRef.createElement !== \"function\" || !root || typeof root.appendChild !== \"function\") return null;",
		"  return {",
		"    lifecycleTarget: options && options.lifecycleTarget || globalThis,",
		"    clipboard: options && options.clipboard || null,",
		"    storage: options && options.storage || null,",
		"    settingsSink: options && options.settingsSink || null,",
		"    frameTimingSink: options && options.frameTimingSink || null,",
		"    frameMetricsSink: options && options.frameMetricsSink || null,",
		"    profileSink: options && options.profileSink || null,",
		"    diagnosticSink: options && options.diagnosticSink || null,",
		"    gpuStateSink: options && options.gpuStateSink || null,",
		"    enableWebGPU: !(options && options.enableWebGPU === false),",
		"    synchronousPresent: Boolean(options && options.synchronousPresent),",
		"    onPresent: options && options.onPresent || null,",
		"    removeCanvasOnDestroy: true,",
		"    createCanvas(spec, handle) {",
		"      const canvas = documentRef.createElement(\"canvas\");",
		"      canvas.setAttribute(\"data-tetra-surface-window\", String(handle | 0));",
		"      canvas.tabIndex = 0;",
		"      if (canvas.style) {",
		"        canvas.style.width = options && options.fitSurfaceRoot === false ? spec.width26_6 / 64 + \"px\" : \"100%\";",
		"        canvas.style.height = options && options.fitSurfaceRoot === false ? spec.height26_6 / 64 + \"px\" : \"100%\";",
		"        canvas.style.display = \"block\";",
		"      }",
		"      root.appendChild(canvas);",
		"      return canvas;",
		"    },",
		"    onApplicationStep(status) {",
		"      if (options && typeof options.onApplicationStep === \"function\") options.onApplicationStep(status | 0);",
		"    },",
		"    accessibilitySink(handle, generation, payload) {",
		"      if (options && typeof options.accessibilitySink === \"function\") options.accessibilitySink(handle | 0, generation | 0, payload);",
		"    },",
		"  };",
		"}",
		"",
		"export async function runTetra(moduleURL = TETRA_WASM_URL, options = null) {",
		"  const surfaceHostV2 = createDefaultSurfaceHostV2Options(options);",
		"  const textRuntimeURL = options && options.textRuntimeURL || null;",
		"  const { instance } = await instantiateTetra(moduleURL, textRuntimeURL, null, surfaceHostV2);",
		"  const tetraMain = instance.exports.tetra_main;",
		"  if (typeof tetraMain !== \"function\") {",
		"    throw new Error(\"" + webImportModule + ": missing tetra_main export\");",
		"  }",
		"  return tetraMain() | 0;",
		"}",
		"",
		"function createSurfaceDevLifecycleTarget() {",
		"  const listeners = new Map();",
		"  return {",
		"    addEventListener(name, listener) { listeners.set(name, listener); },",
		"    removeEventListener(name, listener) { if (listeners.get(name) === listener) listeners.delete(name); },",
		"    close() { const pagehide = listeners.get(\"pagehide\"); if (typeof pagehide === \"function\") pagehide({ timeStamp: 0 }); },",
		"  };",
		"}",
		"",
		"function validateSurfaceDevManifest(manifest) {",
		"  if (!manifest || manifest.schema !== \"tetra.wasm-web-generation.v1\" ||",
		"      typeof manifest.generation_sha256 !== \"string\" || !/^[0-9a-f]{64}$/.test(manifest.generation_sha256) ||",
		"      !manifest.app || typeof manifest.app.file !== \"string\" || !manifest.app.file ||",
		"      typeof manifest.app.sha256 !== \"string\" || !/^[0-9a-f]{64}$/.test(manifest.app.sha256) ||",
		"      !Number.isInteger(manifest.app.bytes) || manifest.app.bytes <= 0 ||",
		"      !Number.isInteger(manifest.surface_state_slots) || manifest.surface_state_slots <= 0 ||",
		"      typeof manifest.surface_state_schema_sha256 !== \"string\" || !/^[0-9a-f]{64}$/.test(manifest.surface_state_schema_sha256))",
		"    throw new Error(\"tetra Surface dev: invalid generation manifest\");",
		"  return manifest;",
		"}",
		"",
		"async function verifiedSurfaceDevAppBytes(moduleURL, manifest) {",
		"  const response = await fetch(moduleURL, { cache: \"no-store\" });",
		"  if (!response.ok) throw new Error(\"tetra Surface dev: app fetch failed: \" + response.status);",
		"  const bytes = await response.arrayBuffer();",
		"  if (bytes.byteLength !== manifest.app.bytes) throw new Error(\"tetra Surface dev: app byte length mismatch\");",
		"  const digest = await sha256Hex(bytes);",
		"  if (digest !== manifest.app.sha256) throw new Error(\"tetra Surface dev: app SHA-256 mismatch\");",
		"  return bytes;",
		"}",
		"",
		"function surfaceDevNowMS() {",
		"  return globalThis.performance && typeof globalThis.performance.now === \"function\" ? globalThis.performance.now() : Date.now();",
		"}",
		"",
		"async function instantiateSurfaceDevGeneration(moduleURL, manifest, options, root, lifecycleTarget, requireFirstPresent) {",
		"  const startedMS = surfaceDevNowMS();",
		"  const generation = validateSurfaceDevManifest(manifest);",
		"  let firstPresentResolved = false;",
		"  let resolveFirstPresent = null;",
		"  let firstPresentTimer = 0;",
		"  const firstPresent = new Promise((resolve) => { resolveFirstPresent = resolve; });",
		"  const previousOnPresent = options && options.onPresent;",
		"  const generationOptions = { ...(options || {}), surfaceRoot: root, lifecycleTarget, synchronousPresent: requireFirstPresent,",
		"    onPresent(handle) {",
		"      if (typeof previousOnPresent === \"function\") previousOnPresent(handle | 0);",
		"      if (!firstPresentResolved) { firstPresentResolved = true; resolveFirstPresent(); }",
		"    },",
		"  };",
		"  const surfaceHostV2 = createDefaultSurfaceHostV2Options(generationOptions);",
		"  const textRuntimeURL = generationOptions.textRuntimeURL || null;",
		"  const verifiedBytes = await verifiedSurfaceDevAppBytes(moduleURL, generation);",
		"  const { instance } = await instantiateTetra(moduleURL, textRuntimeURL, null, surfaceHostV2, verifiedBytes);",
		"  const instantiatedMS = surfaceDevNowMS();",
		"  const tetraMain = instance.exports.tetra_main;",
		"  if (typeof tetraMain !== \"function\") throw new Error(\"tetra Surface dev: candidate missing tetra_main\");",
		"  const status = tetraMain() | 0;",
		"  if (status !== 0) throw new Error(\"tetra Surface dev: candidate startup failed: \" + status);",
		"  if (requireFirstPresent) {",
		"    const configuredTimeout = Number(options && options.firstPresentTimeoutMS || 2000);",
		"    const timeoutMS = Number.isFinite(configuredTimeout) ? Math.max(50, Math.min(10000, configuredTimeout)) : 2000;",
		"    try {",
		"      await Promise.race([firstPresent, new Promise((_, reject) => {",
		"        firstPresentTimer = globalThis.setTimeout(() => reject(new Error(\"tetra Surface dev: candidate first present timed out\")), timeoutMS);",
		"      })]);",
		"    } finally { if (firstPresentTimer) globalThis.clearTimeout(firstPresentTimer); }",
		"  }",
		"  const presentedMS = surfaceDevNowMS();",
		"  return { instance, manifest: generation, lifecycleTarget, timings: {",
		"    instantiateMS: instantiatedMS - startedMS,",
		"    startupAndFirstFrameMS: presentedMS - instantiatedMS,",
		"  } };",
		"}",
		"",
		"export async function createTetraDevSession(moduleURL, manifest, options = null) {",
		"  const documentRef = globalThis.document;",
		"  const root = options && options.surfaceRoot || (documentRef && documentRef.body);",
		"  if (!documentRef || typeof documentRef.createElement !== \"function\" || !root ||",
		"      typeof root.appendChild !== \"function\" || typeof root.replaceChildren !== \"function\")",
		"    throw new Error(\"tetra Surface dev: transactional presentation root is required\");",
		"  let activeLifecycle = createSurfaceDevLifecycleTarget();",
		"  let active = await instantiateSurfaceDevGeneration(moduleURL, manifest, options, root, activeLifecycle, false);",
		"  return {",
		"    get instance() { return active.instance; },",
		"    get manifest() { return active.manifest; },",
		"    async reload(candidateURL, candidateManifest, candidateOptions = null) {",
		"      const next = validateSurfaceDevManifest(candidateManifest);",
		"      if (next.surface_state_slots !== active.manifest.surface_state_slots ||",
		"          next.surface_state_schema_sha256 !== active.manifest.surface_state_schema_sha256)",
		"        throw new Error(\"tetra Surface dev: surface state schema mismatch\");",
		"      const candidateRoot = documentRef.createElement(\"div\");",
		"      const candidateLifecycle = createSurfaceDevLifecycleTarget();",
		"      try {",
		"        const merged = { ...(options || {}), ...(candidateOptions || {}) };",
		"        const candidate = await instantiateSurfaceDevGeneration(candidateURL, next, merged, candidateRoot, candidateLifecycle, true);",
		"        const candidateChildren = Array.from(candidateRoot.children || []);",
		"        if (candidateChildren.length === 0) throw new Error(\"tetra Surface dev: candidate produced no presentation resources\");",
		"        root.replaceChildren(...candidateChildren);",
		"        activeLifecycle.close();",
		"        activeLifecycle = candidateLifecycle;",
		"        active = candidate;",
		"        return { status: \"committed\", generation: next.generation_sha256, firstFramePresented: true, timings: candidate.timings };",
		"      } catch (error) {",
		"        candidateLifecycle.close();",
		"        throw error;",
		"      }",
		"    },",
		"    close() { activeLifecycle.close(); },",
		"  };",
		"}",
		"",
		"function surfaceDevArtifactURL(manifestURL, file, generation) {",
		"  const url = new URL(file, manifestURL);",
		"  url.searchParams.set(\"generation\", generation);",
		"  return url;",
		"}",
		"",
		"export async function watchTetraDevGenerations(manifestURL, options = null) {",
		"  const resolvedManifestURL = manifestURL instanceof URL ? manifestURL : new URL(manifestURL, import.meta.url);",
		"  const readManifest = async () => {",
		"    const response = await fetch(resolvedManifestURL, { cache: \"no-store\" });",
		"    if (!response.ok) throw new Error(\"tetra Surface dev: manifest fetch failed: \" + response.status);",
		"    return validateSurfaceDevManifest(await response.json());",
		"  };",
		"  const generationOptions = (manifest) => ({ ...(options || {}),",
		"    textRuntimeURL: manifest.text_runtime ? surfaceDevArtifactURL(resolvedManifestURL, manifest.text_runtime.file, manifest.generation_sha256) : null,",
		"  });",
		"  let activeManifest = await readManifest();",
		"  const initialURL = surfaceDevArtifactURL(resolvedManifestURL, activeManifest.app.file, activeManifest.generation_sha256);",
		"  const session = await createTetraDevSession(initialURL, activeManifest, generationOptions(activeManifest));",
		"  const interval = Math.max(50, Math.min(5000, Number(options && options.pollIntervalMS || 100)));",
		"  let closed = false, timer = 0;",
		"  const schedule = () => { if (!closed) timer = globalThis.setTimeout(poll, interval); };",
		"  const poll = async () => {",
		"    try {",
		"      const next = await readManifest();",
		"      if (next.generation_sha256 !== activeManifest.generation_sha256) {",
		"        const candidateURL = surfaceDevArtifactURL(resolvedManifestURL, next.app.file, next.generation_sha256);",
		"        const result = await session.reload(candidateURL, next, generationOptions(next));",
		"        activeManifest = next;",
		"        if (options && typeof options.onReload === \"function\") options.onReload(result);",
		"      }",
		"    } catch (error) {",
		"      if (options && typeof options.onError === \"function\") options.onError(error);",
		"    } finally { schedule(); }",
		"  };",
		"  schedule();",
		"  return { session, close() { if (closed) return; closed = true; if (timer) globalThis.clearTimeout(timer); session.close(); } };",
		"}",
	}, "\n")
	return []byte(src + "\n")
}

func escapeJSLiteral(s string) string {
	replacer := strings.NewReplacer(
		"\\", "\\\\",
		"\"", "\\\"",
		"\n", "\\n",
		"\r", "\\r",
	)
	return replacer.Replace(s)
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

func writeWasmFunctionLocalsV1(body *bytes.Buffer, fn Function, baseLocals int, extraI32 int) {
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
	writeULEB(body, uint32(len(groups)))
	for _, group := range groups {
		writeULEB(body, group.count)
		body.WriteByte(group.valueType)
	}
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

type dataBuilder struct {
	rdata         []byte
	mutable       []byte
	rdataSeen     map[string]uint32
	mutableSeen   map[string]uint32
	reserveGrowth bool
}

func newDataBuilder(functions []Function, reserveGrowth bool) (*dataBuilder, error) {
	d := &dataBuilder{
		rdataSeen:     make(map[string]uint32),
		mutableSeen:   make(map[string]uint32),
		reserveGrowth: reserveGrowth,
	}
	for _, fn := range functions {
		for _, instr := range fn.Instrs {
			if instr.Kind != ir.IRStrLit {
				continue
			}
			if err := d.addString(instr.Str, instr.BlobStorage); err != nil {
				return nil, fmt.Errorf(
					"wasm backend: function '%s' string/blob: %w",
					fn.Name,
					err,
				)
			}
		}
	}
	if uint64(dataBase)+uint64(len(d.rdata))+uint64(len(d.mutable)) > uint64(^uint32(0)) {
		return nil, fmt.Errorf("wasm backend: static data exceeds addressable heap layout")
	}
	return d, nil
}

func (d *dataBuilder) addString(raw []byte, storage ir.IRBlobStorageV1) error {
	key := string(raw)
	var payload *[]byte
	var seen map[string]uint32
	switch storage {
	case ir.IRBlobStorageImmutableV1:
		payload = &d.rdata
		seen = d.rdataSeen
	case ir.IRBlobStorageMutableV1:
		payload = &d.mutable
		seen = d.mutableSeen
	default:
		return fmt.Errorf("invalid blob storage class %d", storage)
	}
	if _, ok := seen[key]; ok {
		return nil
	}
	off := uint32(len(*payload))
	*payload = append(*payload, raw...)
	if d.reserveGrowth {
		for len(*payload) < int(off)+dataStringSlotCapacity(len(raw)) {
			*payload = append(*payload, 0)
		}
	}
	seen[key] = off
	return nil
}

func (d *dataBuilder) address(raw []byte, storage ir.IRBlobStorageV1) (uint32, error) {
	key := string(raw)
	switch storage {
	case ir.IRBlobStorageImmutableV1:
		off, ok := d.rdataSeen[key]
		if !ok {
			return 0, fmt.Errorf("wasm backend: immutable blob was not collected")
		}
		return dataBase + off, nil
	case ir.IRBlobStorageMutableV1:
		off, ok := d.mutableSeen[key]
		if !ok {
			return 0, fmt.Errorf("wasm backend: mutable blob was not collected")
		}
		return d.mutableBase() + off, nil
	default:
		return 0, fmt.Errorf("wasm backend: invalid blob storage class %d", storage)
	}
}

func (d *dataBuilder) mutableBase() uint32 {
	return dataBase + uint32(len(d.rdata))
}

func (d *dataBuilder) rdataInterval() wasmrdata.IntervalV1 {
	return wasmrdata.IntervalV1{Offset: dataBase, Bytes: uint32(len(d.rdata))}
}

func (d *dataBuilder) segmentCount() uint32 {
	var count uint32
	if len(d.rdata) > 0 {
		count++
	}
	if len(d.mutable) > 0 {
		count++
	}
	return count
}

func dataStringSlotCapacity(length int) int {
	const growthSlack = 8
	const alignment = 8
	return (length + growthSlack + alignment - 1) &^ (alignment - 1)
}

func (d *dataBuilder) maxUsed() uint32 {
	return dataBase + uint32(len(d.rdata)) + uint32(len(d.mutable))
}

func writeWasmActiveDataSegmentV1(sec *bytes.Buffer, offset uint32, payload []byte) {
	sec.WriteByte(0x00) // active segment for memidx 0
	sec.WriteByte(0x41) // i32.const
	writeSLEB32(sec, int32(offset))
	sec.WriteByte(0x0b) // end expr
	writeULEB(sec, uint32(len(payload)))
	sec.Write(payload)
}

func emitImmutableRDataStoreGuardV1(
	body *bytes.Buffer,
	data *dataBuilder,
	addressLocal int,
	storeBytes uint32,
) error {
	lower, end, active, err := wasmrdata.GuardBoundsV1(
		data.rdataInterval(),
		storeBytes,
	)
	if err != nil {
		return err
	}
	if !active {
		return nil
	}
	body.WriteByte(0x20) // local.get effective address
	writeULEB(body, uint32(addressLocal))
	writeI32Const(body, int32(lower))
	body.WriteByte(0x4f) // i32.ge_u
	body.WriteByte(0x20) // local.get effective address
	writeULEB(body, uint32(addressLocal))
	writeI32Const(body, int32(end))
	body.WriteByte(0x49) // i32.lt_u
	body.WriteByte(0x71) // i32.and
	body.WriteByte(0x04) // if
	body.WriteByte(0x40) // blocktype empty
	body.WriteByte(0x00) // unreachable
	body.WriteByte(0x0b) // end
	return nil
}

func wasmIndexStoreBytesV1(kind ir.IRInstrKind) uint32 {
	switch kind {
	case ir.IRIndexStoreI32:
		return 4
	case ir.IRIndexStoreU16:
		return 2
	default:
		return 1
	}
}

func alignedWASMHeapBase(maxUsed uint32) (uint32, error) {
	const mask = wasmHeapAlign - 1
	if maxUsed > ^uint32(0)-mask {
		return 0, fmt.Errorf("wasm backend: static data exceeds addressable heap layout")
	}
	return (maxUsed + mask) &^ mask, nil
}

func wasmMemoryMinPagesForBytes(used uint32) uint32 {
	pages := (uint64(used) + uint64(wasmPageSize) - 1) / uint64(wasmPageSize)
	if pages == 0 {
		return 1
	}
	return uint32(pages)
}

func emitHeapBumpAndGrow(
	body *bytes.Buffer,
	heapGlobalIndex uint32,
	tempPtr int,
	tempByteLen int,
	tempVal int,
) {
	body.WriteByte(0x23) // global.get heap
	writeULEB(body, heapGlobalIndex)
	writeI32Const(body, int32(wasmHeapAlign-1))
	body.WriteByte(0x6a) // i32.add
	writeI32Const(body, -int32(wasmHeapAlign))
	body.WriteByte(0x71) // i32.and
	body.WriteByte(0x21) // local.set tempPtr
	writeULEB(body, uint32(tempPtr))

	body.WriteByte(0x20) // local.get aligned pointer
	writeULEB(body, uint32(tempPtr))
	body.WriteByte(0x20) // local.get tempByteLen
	writeULEB(body, uint32(tempByteLen))
	body.WriteByte(0x6a) // i32.add
	body.WriteByte(0x21) // local.set tempVal (new heap end)
	writeULEB(body, uint32(tempVal))

	body.WriteByte(0x20) // local.get tempVal
	writeULEB(body, uint32(tempVal))
	body.WriteByte(0x24) // global.set heap
	writeULEB(body, heapGlobalIndex)

	body.WriteByte(0x20) // local.get tempVal
	writeULEB(body, uint32(tempVal))
	body.WriteByte(0x3f) // memory.size
	body.WriteByte(0x00)
	writeI32Const(body, 16)
	body.WriteByte(0x74) // i32.shl: current pages to bytes
	body.WriteByte(0x4b) // i32.gt_u
	body.WriteByte(0x04) // if
	body.WriteByte(0x40)
	body.WriteByte(0x20) // local.get tempVal
	writeULEB(body, uint32(tempVal))
	writeI32Const(body, int32(wasmPageSize-1))
	body.WriteByte(0x6a) // i32.add
	writeI32Const(body, 16)
	body.WriteByte(0x76) // i32.shr_u: required pages
	body.WriteByte(0x3f) // memory.size
	body.WriteByte(0x00)
	body.WriteByte(0x6b) // i32.sub: delta pages
	body.WriteByte(0x40) // memory.grow
	body.WriteByte(0x00)
	body.WriteByte(0x1a) // drop previous page count
	body.WriteByte(0x0b) // end if
}

func compileFunction(
	fn Function,
	data *dataBuilder,
	funcIndexByName map[string]uint32,
	consoleLogImport int,
	scalarTrapImport uint32,
	heapGlobalIndex uint32,
	devConstants bool,
	devPatches *[]devCodePatch,
) ([]byte, error) {
	if fn.LocalSlots < fn.ParamSlots {
		return nil, fmt.Errorf("wasm backend: function '%s' has invalid local slots", fn.Name)
	}

	baseLocals := fn.LocalSlots - fn.ParamSlots
	tempPtr := fn.LocalSlots
	tempLen := fn.LocalSlots + 1
	tempIdx := fn.LocalSlots + 2
	tempVal := fn.LocalSlots + 3
	tempByteLen := fn.LocalSlots + 4
	pcLocal := fn.LocalSlots + 5
	var body bytes.Buffer
	writeWasmFunctionLocalsV1(&body, fn, baseLocals, 6)

	hasControlFlow := false
	for _, instr := range fn.Instrs {
		if instr.Kind == ir.IRLabel || instr.Kind == ir.IRJmp || instr.Kind == ir.IRJmpIfZero {
			hasControlFlow = true
			break
		}
	}

	if hasControlFlow {
		return compileFunctionWithControlFlow(
			fn,
			data,
			funcIndexByName,
			consoleLogImport,
			scalarTrapImport,
			heapGlobalIndex,
			tempPtr,
			tempLen,
			tempIdx,
			tempVal,
			tempByteLen,
			pcLocal,
			&body,
			devConstants,
			devPatches,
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
	push := func(n int) { stackDepth += n }

	for _, instr := range fn.Instrs {
		handled, err := wasmscalar.Emit(
			&body,
			instr,
			scalarTrapImport,
			wasmScalarTempsV1(fn, tempIdx, tempVal, tempByteLen),
			pop,
			push,
		)
		if err != nil {
			return nil, err
		}
		if handled {
			continue
		}
		switch instr.Kind {
		case ir.IRStrLit:
			dataAddr, err := data.address(instr.Str, instr.BlobStorage)
			if err != nil {
				return nil, err
			}
			writeI32Const(&body, int32(dataAddr))
			writeI32Const(&body, int32(len(instr.Str)))
			push(2)
		case ir.IRConstI32:
			writeDevI32Const(&body, instr.Imm, devConstants, devPatches)
			push(1)
		case ir.IRLoadLocal:
			body.WriteByte(0x20) // local.get
			writeULEB(&body, uint32(instr.Local))
			push(1)
		case ir.IRStoreLocal:
			if err := pop(1, "store_local"); err != nil {
				return nil, err
			}
			body.WriteByte(0x21) // local.set
			writeULEB(&body, uint32(instr.Local))
		case ir.IRLoadGlobal:
			globalIndex, err := wasmDataGlobalIndex(fn.Name, heapGlobalIndex, instr.Local)
			if err != nil {
				return nil, err
			}
			body.WriteByte(0x23) // global.get
			writeULEB(&body, globalIndex)
			push(1)
		case ir.IRStoreGlobal:
			if err := pop(1, "store_global"); err != nil {
				return nil, err
			}
			globalIndex, err := wasmDataGlobalIndex(fn.Name, heapGlobalIndex, instr.Local)
			if err != nil {
				return nil, err
			}
			body.WriteByte(0x24) // global.set
			writeULEB(&body, globalIndex)
		case ir.IRAddI32:
			if err := pop(2, "add_i32"); err != nil {
				return nil, err
			}
			body.WriteByte(0x6a) // i32.add
			push(1)
		case ir.IRSubI32:
			if err := pop(2, "sub_i32"); err != nil {
				return nil, err
			}
			body.WriteByte(0x6b) // i32.sub
			push(1)
		case ir.IRNegI32:
			if err := pop(1, "neg_i32"); err != nil {
				return nil, err
			}
			writeI32Const(&body, -1)
			body.WriteByte(0x6c) // i32.mul
			push(1)
		case ir.IRMulI32:
			if err := pop(2, "mul_i32"); err != nil {
				return nil, err
			}
			body.WriteByte(0x6c) // i32.mul
			push(1)
		case ir.IRDivI32:
			if err := pop(2, "div_i32"); err != nil {
				return nil, err
			}
			body.WriteByte(0x6d) // i32.div_s
			push(1)
		case ir.IRModI32:
			if err := pop(2, "mod_i32"); err != nil {
				return nil, err
			}
			body.WriteByte(0x6f) // i32.rem_s
			push(1)
		case ir.IRCmpEqI32:
			if err := pop(2, "cmp_eq_i32"); err != nil {
				return nil, err
			}
			body.WriteByte(0x46) // i32.eq
			push(1)
		case ir.IRCmpLtI32:
			if err := pop(2, "cmp_lt_i32"); err != nil {
				return nil, err
			}
			body.WriteByte(0x48) // i32.lt_s
			push(1)
		case ir.IRCmpGtI32:
			if err := pop(2, "cmp_gt_i32"); err != nil {
				return nil, err
			}
			body.WriteByte(0x4a) // i32.gt_s
			push(1)
		case ir.IRCmpGeI32:
			if err := pop(2, "cmp_ge_i32"); err != nil {
				return nil, err
			}
			body.WriteByte(0x4e) // i32.ge_s
			push(1)
		case ir.IRCmpLeI32:
			if err := pop(2, "cmp_le_i32"); err != nil {
				return nil, err
			}
			body.WriteByte(0x4c) // i32.le_s
			push(1)
		case ir.IRCmpNeI32:
			if err := pop(2, "cmp_ne_i32"); err != nil {
				return nil, err
			}
			body.WriteByte(0x47) // i32.ne
			push(1)
		case ir.IRCall:
			if err := pop(instr.ArgSlots, "call"); err != nil {
				return nil, err
			}
			target, ok := funcIndexByName[instr.Name]
			if !ok {
				return nil, fmt.Errorf(
					"wasm backend: function '%s' calls unsupported symbol '%s'",
					fn.Name,
					instr.Name,
				)
			}
			body.WriteByte(0x10) // call
			writeULEB(&body, target)
			push(instr.RetSlots)
		case ir.IRSymAddr:
			writeI32Const(&body, int32(wasmSymbolToken(instr.Name)))
			push(1)
		case ir.IRCapMem:
			writeI32Const(&body, 0)
			push(1)
		case ir.IRMakeSliceU8, ir.IRMakeSliceU16, ir.IRMakeSliceI32:
			if err := pop(1, "make_slice"); err != nil {
				return nil, err
			}
			body.WriteByte(0x21) // local.set tempLen
			writeULEB(&body, uint32(tempLen))
			emitWasmMakeSliceContract(
				&body,
				instr.Kind,
				heapGlobalIndex,
				tempPtr,
				tempLen,
				tempByteLen,
				tempVal,
			)
			body.WriteByte(0x20) // local.get tempPtr
			writeULEB(&body, uint32(tempPtr))
			body.WriteByte(0x20) // local.get tempLen
			writeULEB(&body, uint32(tempLen))
			push(2)
		case ir.IRStackSliceU8, ir.IRStackSliceU16, ir.IRStackSliceI32:
			if !wasmZeroStackSliceSentinel(instr) {
				return nil, wasmUnsupportedInstrError(fn.Name, instr.Kind)
			}
			if err := pop(1, "zero_stack_slice"); err != nil {
				return nil, err
			}
			emitWasmZeroSliceSentinel(&body)
			push(2)
		case ir.IRRawSliceFromParts:
			if err := pop(instr.RawSliceInputSlots(), "raw_slice_from_parts"); err != nil {
				return nil, err
			}
			if instr.RawSliceInputSlots() == 3 {
				body.WriteByte(0x21) // local.set tempByteLen, discard cap.mem token
				writeULEB(&body, uint32(tempByteLen))
			}
			body.WriteByte(0x21) // local.set tempLen
			writeULEB(&body, uint32(tempLen))
			body.WriteByte(0x21) // local.set tempPtr
			writeULEB(&body, uint32(tempPtr))
			body.WriteByte(0x20) // local.get tempPtr
			writeULEB(&body, uint32(tempPtr))
			body.WriteByte(0x20) // local.get tempLen
			writeULEB(&body, uint32(tempLen))
			push(2)
		case ir.IRMemReadPtrOffset:
			if err := pop(3, "trusted_pointer_offset_load"); err != nil {
				return nil, err
			}
			body.WriteByte(0x21) // discard cap.mem token
			writeULEB(&body, uint32(tempByteLen))
			body.WriteByte(0x21) // local.set byte offset
			writeULEB(&body, uint32(tempIdx))
			body.WriteByte(0x21) // local.set base pointer
			writeULEB(&body, uint32(tempPtr))
			body.WriteByte(0x20)
			writeULEB(&body, uint32(tempPtr))
			body.WriteByte(0x20)
			writeULEB(&body, uint32(tempIdx))
			body.WriteByte(0x6a) // i32.add
			body.WriteByte(0x28) // i32.load (wasm32 pointer)
			writeULEB(&body, 2)
			writeULEB(&body, 0)
			push(1)
		case ir.IRSliceWindow, ir.IRSlicePrefix, ir.IRSliceSuffix:
			popSlots := 3
			if instr.Kind == ir.IRSliceWindow {
				popSlots = 4
			}
			if err := pop(popSlots, "slice_view"); err != nil {
				return nil, err
			}
			emitWasmSliceView(
				&body,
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
				return nil, err
			}
			body.WriteByte(0x21) // local.set tempByteLen
			writeULEB(&body, uint32(tempByteLen))
			emitHeapBumpAndGrow(&body, heapGlobalIndex, tempPtr, tempByteLen, tempVal)
			body.WriteByte(0x20) // local.get tempPtr
			writeULEB(&body, uint32(tempPtr))
			push(1)
		case ir.IRIslandMakeSliceU8, ir.IRIslandMakeSliceU16, ir.IRIslandMakeSliceI32:
			if err := pop(2, "island_make_slice"); err != nil {
				return nil, err
			}
			body.WriteByte(0x21) // local.set tempLen
			writeULEB(&body, uint32(tempLen))
			body.WriteByte(0x21) // local.set tempPtr (discard island handle)
			writeULEB(&body, uint32(tempPtr))
			emitWasmMakeSliceContract(
				&body,
				instr.Kind,
				heapGlobalIndex,
				tempPtr,
				tempLen,
				tempByteLen,
				tempVal,
			)
			body.WriteByte(0x20) // local.get tempPtr
			writeULEB(&body, uint32(tempPtr))
			body.WriteByte(0x20) // local.get tempLen
			writeULEB(&body, uint32(tempLen))
			push(2)
		case ir.IRIslandFree:
			if err := pop(1, "island_free"); err != nil {
				return nil, err
			}
		case ir.IRIslandReset:
			if err := pop(1, "island_reset"); err != nil {
				return nil, err
			}
			body.WriteByte(0x21) // local.set tempPtr
			writeULEB(&body, uint32(tempPtr))
			body.WriteByte(0x20) // local.get tempPtr
			writeULEB(&body, uint32(tempPtr))
			push(1)
		case ir.IRIndexLoadI32, ir.IRIndexLoadU8, ir.IRIndexLoadU16,
			ir.IRIndexLoadI32Unchecked, ir.IRIndexLoadU8Unchecked, ir.IRIndexLoadU16Unchecked:
			if err := pop(3, "index_load"); err != nil {
				return nil, err
			}
			body.WriteByte(0x21)
			writeULEB(&body, uint32(tempIdx))
			body.WriteByte(0x21)
			writeULEB(&body, uint32(tempLen))
			body.WriteByte(0x21)
			writeULEB(&body, uint32(tempPtr))
			checked := instr.Kind == ir.IRIndexLoadI32 || instr.Kind == ir.IRIndexLoadU8 ||
				instr.Kind == ir.IRIndexLoadU16
			if checked {
				body.WriteByte(0x20)
				writeULEB(&body, uint32(tempIdx))
				body.WriteByte(0x20)
				writeULEB(&body, uint32(tempLen))
				body.WriteByte(0x4f) // i32.ge_u
				body.WriteByte(0x04)
				body.WriteByte(0x40)
				body.WriteByte(0x00) // unreachable
				body.WriteByte(0x0b)
			}
			body.WriteByte(0x20)
			writeULEB(&body, uint32(tempPtr))
			body.WriteByte(0x20)
			writeULEB(&body, uint32(tempIdx))
			switch instr.Kind {
			case ir.IRIndexLoadI32, ir.IRIndexLoadI32Unchecked:
				writeI32Const(&body, 2)
				body.WriteByte(0x74)
			case ir.IRIndexLoadU16, ir.IRIndexLoadU16Unchecked:
				writeI32Const(&body, 1)
				body.WriteByte(0x74)
			}
			body.WriteByte(0x6a)
			switch instr.Kind {
			case ir.IRIndexLoadI32, ir.IRIndexLoadI32Unchecked:
				body.WriteByte(0x28)
				writeULEB(&body, 2)
				writeULEB(&body, 0)
			case ir.IRIndexLoadU16, ir.IRIndexLoadU16Unchecked:
				body.WriteByte(0x2f)
				writeULEB(&body, 1)
				writeULEB(&body, 0)
			default:
				body.WriteByte(0x2d)
				writeULEB(&body, 0)
				writeULEB(&body, 0)
			}
			push(1)
		case ir.IRIndexStoreI32, ir.IRIndexStoreU8, ir.IRIndexStoreU16:
			if err := pop(4, "index_store"); err != nil {
				return nil, err
			}
			body.WriteByte(0x21)
			writeULEB(&body, uint32(tempVal))
			body.WriteByte(0x21)
			writeULEB(&body, uint32(tempIdx))
			body.WriteByte(0x21)
			writeULEB(&body, uint32(tempLen))
			body.WriteByte(0x21)
			writeULEB(&body, uint32(tempPtr))
			body.WriteByte(0x20)
			writeULEB(&body, uint32(tempIdx))
			body.WriteByte(0x20)
			writeULEB(&body, uint32(tempLen))
			body.WriteByte(0x4f)
			body.WriteByte(0x04)
			body.WriteByte(0x40)
			body.WriteByte(0x00)
			body.WriteByte(0x0b)
			body.WriteByte(0x20)
			writeULEB(&body, uint32(tempPtr))
			body.WriteByte(0x20)
			writeULEB(&body, uint32(tempIdx))
			switch instr.Kind {
			case ir.IRIndexStoreI32:
				writeI32Const(&body, 2)
				body.WriteByte(0x74)
			case ir.IRIndexStoreU16:
				writeI32Const(&body, 1)
				body.WriteByte(0x74)
			}
			body.WriteByte(0x6a)
			body.WriteByte(0x21)
			writeULEB(&body, uint32(tempPtr))
			if err := emitImmutableRDataStoreGuardV1(
				&body,
				data,
				tempPtr,
				wasmIndexStoreBytesV1(instr.Kind),
			); err != nil {
				return nil, err
			}
			body.WriteByte(0x20)
			writeULEB(&body, uint32(tempPtr))
			body.WriteByte(0x20)
			writeULEB(&body, uint32(tempVal))
			switch instr.Kind {
			case ir.IRIndexStoreI32:
				body.WriteByte(0x36)
				writeULEB(&body, 2)
				writeULEB(&body, 0)
			case ir.IRIndexStoreU16:
				body.WriteByte(0x3b)
				writeULEB(&body, 1)
				writeULEB(&body, 0)
			default:
				body.WriteByte(0x3a)
				writeULEB(&body, 0)
				writeULEB(&body, 0)
			}
		case ir.IRLabel, ir.IRJmp, ir.IRJmpIfZero:
			return nil, fmt.Errorf(
				"wasm backend: control-flow IR in linear mode for function '%s'",
				fn.Name,
			)
		case ir.IRWrite:
			if err := pop(2, "write"); err != nil {
				return nil, err
			}
			body.WriteByte(0x10) // call console_log
			writeULEB(&body, uint32(consoleLogImport))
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
			return nil, wasmUnsupportedInstrError(fn.Name, instr.Kind)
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
