package wasm32_web

import (
	"bytes"
	_ "embed"
	"encoding/binary"
	"fmt"
	"sort"
	"strings"

	"tetra_language/compiler/codegen/backend/wasmcore"
	"tetra_language/compiler/codegen/backend/wasmscalar"
	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/runtime/runtimeabi"
	surfaceweb "tetra_language/packages/tetra-surface/web"
)

const (
	wasmPageSize    = wasmcore.PageSize
	dataBase        = wasmcore.DataBase
	webImportModule = "tetra_web_v0.4.0"
)

type Function = wasmcore.Function
type Object = wasmcore.Object
type devCodePatch = wasmcore.ConstantPatch
type wasmFunctionSignature = wasmcore.Signature

var wasmSymbolTokenHash = wasmcore.SymbolToken

// FunctionIndexNames reports the defined indices in the module's name section.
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

type devFunctionPatches struct {
	Name    string
	Ordinal uint32
	Patches []devCodePatch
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
	usedSurfaceWeb := make(map[string]bool)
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
			if _, ok := wasmSurfaceWebSignature(instr.Name); ok {
				usedSurfaceWeb[instr.Name] = true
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
	for _, spec := range surfaceWebImports {
		if usedSurfaceWeb[spec.Name] {
			imports = append(imports, spec)
		}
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

func objectConfig(reserveDevStringGrowth bool) wasmcore.ObjectConfig {
	return wasmcore.ObjectConfig{
		Target: "wasm32-web",
		ImportSignature: func(name string) (wasmcore.Signature, bool) {
			if sig, ok := wasmSurfaceWebSignature(name); ok {
				return sig, true
			}
			if sig, ok := wasmSurfaceImportSignature(name); ok {
				return sig, true
			}
			return wasmSurfaceV2ImportSignature(name)
		},
		SymbolToken:            wasmSymbolTokenHash,
		ReserveDevStringGrowth: reserveDevStringGrowth,
	}
}

func codegenObjectWithDataPrefix(
	funcs []ir.IRFunc, mainName string, dataPrefix [][]byte, reserveDevStringGrowth bool,
) (*Object, error) {
	funcs, err := lowerSurfaceWebCalls(funcs)
	if err != nil {
		return nil, err
	}
	return wasmcore.CodegenObject(funcs, mainName, dataPrefix, objectConfig(reserveDevStringGrowth))
}

func LinkObject(obj *Object) ([]byte, error) {

	if err := wasmcore.ValidateObject(obj, objectConfig(false)); err != nil {
		return nil, err
	}
	if err := validateWasmObjectExports(obj.Functions); err != nil {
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
	callResults := make(map[string]string, len(obj.Functions))
	funcTypeIdx := make([]uint32, 0, len(obj.Functions))
	for _, imp := range imports {
		funcIndexByName[imp.Name] = importIndexByName[imp.Name]
	}
	for i, fn := range obj.Functions {
		funcIndexByName[fn.Name] = uint32(len(imports) + i)
		resultTypes := wasmscalar.Types(fn.ReturnScalarKinds, fn.ReturnSlots)
		callResults[fn.Name] = string(resultTypes)
		funcTypeIdx = append(funcTypeIdx, typeIndexTypes(
			wasmscalar.Types(fn.ParamScalarKinds, fn.ParamSlots),
			resultTypes,
		))
	}
	mainFuncIdx, ok := funcIndexByName[mainName]
	if !ok {
		return nil, fmt.Errorf("wasm backend: entry function '%s' not found", mainName)
	}
	if slots := len(callResults[mainName]); slots != 1 {
		return nil, fmt.Errorf(
			"wasm backend: entry function '%s' must return exactly 1 slot, got %d",
			mainName,
			slots,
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

	data, err := wasmcore.LayoutData(obj.Functions, obj.ReserveDevStringGrowth)
	if err != nil {
		return nil, err
	}
	codeBodies := make([][]byte, 0, len(obj.Functions))
	devPatches := make([]devFunctionPatches, 0, len(obj.Functions))
	const heapGlobalIndex = uint32(0)
	for ordinal, fn := range obj.Functions {
		var patches []devCodePatch
		body, err := wasmcore.CompileFunction(
			fn,
			data,
			funcIndexByName,
			wasmcore.FunctionOptions{
				Write: func(body *bytes.Buffer, _, _ uint32) {
					body.WriteByte(0x10) // call console_log
					wasmcore.WriteULEB(body, consoleLogImport)
				},
				ScalarTrapImport: scalarTrapImport,
				PresenterMemory:  true,
				DevConstants:     obj.ReserveDevStringGrowth,
				Patches:          &patches,
				SymbolToken:      wasmSymbolTokenHash,
				CallResults:      callResults,
			},
			heapGlobalIndex,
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

	heapBase, err := wasmcore.AlignHeapBase(data.End())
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
		wasmcore.WriteULEB(sec, uint32(len(imports)))
		for i, imp := range imports {
			wasmcore.WriteName(sec, imp.Module)
			wasmcore.WriteName(sec, imp.Name)
			sec.WriteByte(0x00) // import kind: func
			wasmcore.WriteULEB(sec, importTypeIdx[i])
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
		wasmcore.WriteULEB(sec, uint32(3+len(explicitExports)))

		wasmcore.WriteName(sec, "memory")
		sec.WriteByte(0x02) // export kind: memory
		wasmcore.WriteULEB(sec, 0)

		wasmcore.WriteName(sec, "tetra_main")
		sec.WriteByte(0x00) // export kind: func
		wasmcore.WriteULEB(sec, mainFuncIdx)

		wasmcore.WriteName(sec, "__tetra_heap_cursor")
		sec.WriteByte(0x03) // export kind: global
		wasmcore.WriteULEB(sec, heapGlobalIndex)

		for _, fn := range explicitExports {
			wasmcore.WriteName(sec, fn.ExportName)
			sec.WriteByte(0x00) // export kind: func
			wasmcore.WriteULEB(sec, funcIndexByName[fn.Name])
		}
	})

	wasmcore.WriteSection(&module, 10, func(sec *bytes.Buffer) {
		wasmcore.WriteULEB(sec, uint32(len(codeBodies)))
		for _, body := range codeBodies {
			wasmcore.WriteULEB(sec, uint32(len(body)))
			sec.Write(body)
		}
	})

	data.WriteSection(&module)
	wasmcore.WriteFunctionNames(&module, len(imports), obj.Functions, "")
	if len(devPatches) > 0 {
		wasmcore.WriteSection(&module, 0, func(sec *bytes.Buffer) {
			wasmcore.WriteName(sec, "tetra.dev.const.v1")
			wasmcore.WriteULEB(sec, uint32(len(devPatches)))
			for _, function := range devPatches {
				wasmcore.WriteName(sec, function.Name)
				wasmcore.WriteULEB(sec, function.Ordinal)
				wasmcore.WriteULEB(sec, uint32(len(function.Patches)))
				for _, patch := range function.Patches {
					wasmcore.WriteULEB(sec, patch.Offset)
					var raw [4]byte
					binary.LittleEndian.PutUint32(raw[:], uint32(patch.Value))
					sec.Write(raw[:])
				}
			}
		})
	}

	return module.Bytes(), nil
}

// Share the bounded text and asset adapter with the native Tetra compiler.
//
//go:embed surface_headless.js
var surfaceHeadless string

//go:embed surface_runtime.js
var surfaceRuntime string

//go:embed surface_crypto.js
var surfaceCrypto string

//go:embed surface_options.js
var surfaceOptions string

//go:embed surface_dev.js
var surfaceDev string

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
		surfaceweb.BridgeSource(),
		"",
		surfaceHeadless,
		surfaceCrypto,
		surfaceRuntime,
		"function createImports(instanceRef, textRuntime, surfaceHost, surfaceHostV2, surfaceWeb) {",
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
		"    " + surfaceWebModule + ": surfaceWeb?.imports || {},",
		"  };",
		"}",
		"",
		"export async function instantiateTetra(",
		"  moduleURL = TETRA_WASM_URL, textRuntimeURL = null, surfaceHost = null,",
		"  surfaceHostV2 = null, verifiedModuleBytes = null, surfaceWebOptions = null,",
		") {",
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
		"  const webImports = WebAssembly.Module.imports(module).filter(entry =>",
		"    entry.module === " + fmt.Sprintf("%q", surfaceWebModule) + ");",
		"  const framePolling = webImports.some(entry =>",
		"    entry.name === " + fmt.Sprintf("%q", surfaceWebPoll) + ");",
		"  const surfaceWeb = webImports.length ? await createSurfaceWebHost(",
		"    instanceRef, readTetraWGSL(module), { ...surfaceWebOptions, framePolling,",
		"      textRuntime: textRuntime?.exports, textMemoryLimit: TETRA_TEXT_RUNTIME_MAX_BYTES,",
		"    }) : null;",
		"  try {",
		"    const imports = createImports(instanceRef, textRuntime, surfaceHost,",
		"      surfaceHostV2, surfaceWeb);",
		"    const instance = await WebAssembly.instantiate(module, imports);",
		"    instanceRef.instance = instance;",
		"    return { module, instance, surfaceWeb };",
		"  } catch (error) {",
		"    surfaceWeb?.dispose();",
		"    throw error;",
		"  }",
		"}",
		"",
		surfaceOptions,
		"export async function runTetra(moduleURL = TETRA_WASM_URL, options = null) {",
		"  const surfaceHostV2 = createDefaultSurfaceHostV2Options(options);",
		"  const textRuntimeURL = options && options.textRuntimeURL || null;",
		"  const surfaceWebOptions = { root: options?.surfaceRoot, ...options?.surfaceWeb };",
		"  const { instance, surfaceWeb } = await instantiateTetra(",
		"    moduleURL, textRuntimeURL, null, surfaceHostV2, null, surfaceWebOptions);",
		"  try {",
		"    const tetraMain = instance.exports.tetra_main;",
		"    if (typeof tetraMain !== \"function\") {",
		"      throw new Error(\"" + webImportModule + ": missing tetra_main export\");",
		"    }",
		"    const status = (surfaceWeb?.framePolling",
		"      ? await WebAssembly.promising(tetraMain)() : tetraMain()) | 0;",
		"    if (status !== 0 || surfaceWeb?.framePolling) surfaceWeb?.dispose();",
		"    return status;",
		"  } catch (error) {",
		"    surfaceWeb?.dispose();",
		"    throw error;",
		"  }",
		"}",
		"",
		strings.TrimSuffix(surfaceDev, "\n"),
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
