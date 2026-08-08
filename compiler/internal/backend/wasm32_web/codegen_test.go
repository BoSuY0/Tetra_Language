package wasm32_web

import (
	"bytes"
	"strings"
	"testing"

	"tetra_language/compiler/internal/ir"
)

func TestLinkObjectWritesWASMHeaderAndTetraMainExport(t *testing.T) {
	obj, err := CodegenObject([]ir.IRFunc{
		{
			Name:        "main",
			ParamSlots:  0,
			LocalSlots:  0,
			ReturnSlots: 1,
			Instrs: []ir.IRInstr{
				{Kind: ir.IRConstI32, Imm: 0},
				{Kind: ir.IRReturn},
			},
		},
	}, "main")
	if err != nil {
		t.Fatalf("CodegenObject: %v", err)
	}
	mod, err := LinkObject(obj)
	if err != nil {
		t.Fatalf("LinkObject: %v", err)
	}
	if len(mod) < 8 {
		t.Fatalf("module too short: %d", len(mod))
	}
	if !bytes.Equal(mod[:4], []byte{0x00, 0x61, 0x73, 0x6d}) {
		t.Fatalf("missing wasm magic: % x", mod[:4])
	}
	if !bytes.Equal(mod[4:8], []byte{0x01, 0x00, 0x00, 0x00}) {
		t.Fatalf("unexpected version header: % x", mod[4:8])
	}
	if !bytes.Contains(mod, []byte("tetra_main")) {
		t.Fatalf("missing tetra_main export")
	}
}

func TestLinkObjectWebImportExportShape(t *testing.T) {
	obj, err := CodegenObject([]ir.IRFunc{
		{
			Name:        "main",
			ParamSlots:  0,
			LocalSlots:  0,
			ReturnSlots: 1,
			Instrs: []ir.IRInstr{
				{Kind: ir.IRConstI32, Imm: 0},
				{Kind: ir.IRReturn},
			},
		},
	}, "main")
	if err != nil {
		t.Fatalf("CodegenObject: %v", err)
	}
	mod, err := LinkObject(obj)
	if err != nil {
		t.Fatalf("LinkObject: %v", err)
	}

	imports := wasmImports(t, mod)
	if got := imports["tetra_web_v0.4.0"]; !stringSetHas(got, "console_log") ||
		!stringSetHas(got, "panic") {
		t.Fatalf("web imports = %#v", imports)
	}
	if _, ok := imports["wasi_snapshot_preview1"]; ok {
		t.Fatalf("web module imported WASI namespace: %#v", imports)
	}

	exports := wasmExports(t, mod)
	if exports["memory"] != 0x02 {
		t.Fatalf("memory export kind = 0x%x, want memory", exports["memory"])
	}
	if exports["tetra_main"] != 0x00 {
		t.Fatalf("tetra_main export kind = 0x%x, want func", exports["tetra_main"])
	}
	if exports["__tetra_heap_cursor"] != 0x03 {
		t.Fatalf("heap cursor export kind = 0x%x, want global", exports["__tetra_heap_cursor"])
	}
	if _, ok := exports["_start"]; ok {
		t.Fatalf("web module exported _start: %#v", exports)
	}
}

func TestLinkObjectExportsExplicitTetraFunctionName(t *testing.T) {
	obj, err := CodegenObject([]ir.IRFunc{
		{
			Name:        "main",
			ParamSlots:  0,
			LocalSlots:  0,
			ReturnSlots: 1,
			Instrs: []ir.IRInstr{
				{Kind: ir.IRConstI32, Imm: 0},
				{Kind: ir.IRReturn},
			},
		},
		{
			Name:        "surface_web_step",
			ExportName:  "tetra_surface_web_step",
			ParamSlots:  0,
			LocalSlots:  0,
			ReturnSlots: 1,
			Instrs: []ir.IRInstr{
				{Kind: ir.IRConstI32, Imm: 7},
				{Kind: ir.IRReturn},
			},
		},
	}, "main")
	if err != nil {
		t.Fatalf("CodegenObject: %v", err)
	}
	mod, err := LinkObject(obj)
	if err != nil {
		t.Fatalf("LinkObject: %v", err)
	}
	exports := wasmExports(t, mod)
	if exports["tetra_surface_web_step"] != 0x00 {
		t.Fatalf("explicit Tetra export kind = 0x%x, want func; exports=%#v", exports["tetra_surface_web_step"], exports)
	}
}

func TestLinkObjectRejectsExplicitExportCollisionWithGeneratedWebABI(t *testing.T) {
	obj := &Object{
		MainName: "main",
		Functions: []Function{
			{
				Name:        "main",
				ParamSlots:  0,
				LocalSlots:  0,
				ReturnSlots: 1,
				Instrs:      []ir.IRInstr{{Kind: ir.IRConstI32, Imm: 0}, {Kind: ir.IRReturn}},
			},
			{
				Name:        "step",
				ExportName:  "tetra_main",
				ParamSlots:  0,
				LocalSlots:  0,
				ReturnSlots: 1,
				Instrs:      []ir.IRInstr{{Kind: ir.IRConstI32, Imm: 0}, {Kind: ir.IRReturn}},
			},
		},
	}
	if _, err := LinkObject(obj); err == nil || !strings.Contains(err.Error(), "reserved Web ABI export 'tetra_main'") {
		t.Fatalf("LinkObject collision error = %v", err)
	}
}

func TestLinkObjectImportsSurfaceHostABI(t *testing.T) {
	obj, err := CodegenObject([]ir.IRFunc{
		{
			Name:        "main",
			ParamSlots:  0,
			LocalSlots:  0,
			ReturnSlots: 1,
			Instrs: []ir.IRInstr{
				{Kind: ir.IRStrLit, Str: []byte("Surface")},
				{Kind: ir.IRConstI32, Imm: 320},
				{Kind: ir.IRConstI32, Imm: 200},
				{
					Kind:     ir.IRCall,
					Name:     "__tetra_surface_open",
					ArgSlots: 4,
					RetSlots: 1,
				},
				{Kind: ir.IRReturn},
			},
		},
	}, "main")
	if err != nil {
		t.Fatalf("CodegenObject: %v", err)
	}
	mod, err := LinkObject(obj)
	if err != nil {
		t.Fatalf("LinkObject: %v", err)
	}

	imports := wasmImports(t, mod)
	if got := imports["tetra_surface_host_v1"]; !stringSetHas(
		got,
		"__tetra_surface_open",
	) {
		t.Fatalf("surface host imports = %#v", imports)
	}
	if _, ok := imports["tetra_ui_v1"]; ok {
		t.Fatalf(
			"Surface wasm module must not import legacy UI metadata runtime: %#v",
			imports,
		)
	}
}

func TestLinkObjectImportsSurfaceHostABIV2WithoutLegacyHost(t *testing.T) {
	obj, err := CodegenObject([]ir.IRFunc{{
		Name: "main", ReturnSlots: 1,
		Instrs: []ir.IRInstr{
			{Kind: ir.IRCall, Name: "__tetra_surface_host_v2_abi_version", ArgSlots: 0, RetSlots: 1},
			{Kind: ir.IRReturn},
		},
	}}, "main")
	if err != nil {
		t.Fatalf("CodegenObject: %v", err)
	}
	mod, err := LinkObject(obj)
	if err != nil {
		t.Fatalf("LinkObject: %v", err)
	}
	imports := wasmImports(t, mod)
	if got := imports["tetra_surface_host_v2"]; !stringSetHas(got, "__tetra_surface_host_v2_abi_version") {
		t.Fatalf("Surface Host v2 imports = %#v", imports)
	}
	if _, legacy := imports["tetra_surface_host_v1"]; legacy {
		t.Fatalf("Surface Host v2 module imported legacy host: %#v", imports)
	}
}

func TestLoaderRequiresExplicitRealSurfaceHostV2Bridge(t *testing.T) {
	src := string(LoaderModule("app.wasm"))
	for _, want := range []string{
		`entry.module === "tetra_surface_host_v2"`,
		"surface Host ABI v2 bridge is required",
		"resolveSurfaceHostV2(instanceRef, surfaceHostV2)",
		"surfaceHostV2 = null",
	} {
		if !strings.Contains(src, want) {
			t.Fatalf("loader missing Host v2 boundary %q:\n%s", want, src)
		}
	}
}

func TestLoaderProvidesCanonicalBrowserSurfaceHostV2(t *testing.T) {
	src := string(LoaderModule("app.wasm"))
	for _, want := range []string{
		"export function createSurfaceHostV2BrowserBridge(instanceRef, options)",
		"__tetra_surface_host_v2_window_create(specPtr, specLen, outHandlePtr)",
		"__tetra_surface_host_v2_wait_events(eventsPtr, eventsLen, requiredPtr, timeoutMS)",
		"__tetra_surface_host_v2_acquire_frame(handle, minimumBytes, outLeasePtr, outLeaseLen)",
		"__tetra_surface_host_v2_present_damage(handle, packetPtr, packetLen)",
		"window.context.putImageData(image, 0, 0, dirty.left, dirty.top",
		"on(\"compositionupdate\"",
		"on(\"pointermove\"",
		"requestAnimationFrame",
		"PACKET_MAGIC = 843600724",
		"DAMAGE_MAGIC = 843924564",
		"packet.commandCount > 256",
	} {
		if !strings.Contains(src, want) {
			t.Fatalf("loader missing browser Host v2 contract %q:\n%s", want, src)
		}
	}
}

func TestLoaderRunTetraCreatesDefaultBrowserSurfaceHostV2(t *testing.T) {
	src := string(LoaderModule("app.wasm"))
	for _, want := range []string{
		"function createDefaultSurfaceHostV2Options(options)",
		"lifecycleTarget: options && options.lifecycleTarget || globalThis",
		"clipboard: options && options.clipboard || null",
		"storage: options && options.storage || null",
		"settingsSink: options && options.settingsSink || null",
		"removeCanvasOnDestroy: true",
		"documentRef.createElement(\"canvas\")",
		"canvas.setAttribute(\"data-tetra-surface-window\"",
		"canvas.style.width = options && options.fitSurfaceRoot === false ? spec.width26_6 / 64 + \"px\" : \"100%\"",
		"canvas.style.height = options && options.fitSurfaceRoot === false ? spec.height26_6 / 64 + \"px\" : \"100%\"",
		"root.appendChild(canvas)",
		"export async function runTetra(moduleURL = TETRA_WASM_URL, options = null)",
		"createDefaultSurfaceHostV2Options(options)",
		"instantiateTetra(moduleURL, textRuntimeURL, null, surfaceHostV2)",
	} {
		if !strings.Contains(src, want) {
			t.Fatalf("loader missing default Surface Host v2 bootstrap %q:\n%s", want, src)
		}
	}
	page := string(UIHTMLPage("app.wasm", "app.mjs", "app.ui.web.mjs"))
	if !strings.Contains(page, "await runTetra(new URL(\"./app.wasm\", import.meta.url), { surfaceRoot: root })") {
		t.Fatalf("browser page did not pass its engine presentation root to runTetra:\n%s", page)
	}
}

func TestLoaderProvidesTransactionalSurfaceDevSession(t *testing.T) {
	src := string(LoaderModule("app.wasm"))
	for _, want := range []string{
		"export async function createTetraDevSession(",
		"surface state schema mismatch",
		"tetra Surface dev: app SHA-256 mismatch",
		"manifest.app.bytes",
		"synchronousPresent: requireFirstPresent",
		"frameTimingSink: options && options.frameTimingSink || null",
		"frameMetricsSink: options && options.frameMetricsSink || null",
		"profileSink: options && options.profileSink || null",
		"gpuStateSink: options && options.gpuStateSink || null",
		"enableWebGPU: !(options && options.enableWebGPU === false)",
		"candidate first present timed out",
		"globalThis.clearTimeout(firstPresentTimer)",
		"candidateRoot.children",
		"root.replaceChildren(...candidateChildren)",
		"activeLifecycle.close()",
		"candidateLifecycle.close()",
		"firstFramePresented: true",
		"status: \"committed\"",
		"export async function watchTetraDevGenerations(",
		"cache: \"no-store\"",
	} {
		if !strings.Contains(src, want) {
			t.Fatalf("loader missing transactional Surface dev session %q:\n%s", want, src)
		}
	}
}

func TestLinkObjectImportsSurfaceHostABIV2WithoutLegacyHost(t *testing.T) {
	obj, err := CodegenObject([]ir.IRFunc{{
		Name: "main", ReturnSlots: 1,
		Instrs: []ir.IRInstr{
			{Kind: ir.IRCall, Name: "__tetra_surface_host_v2_abi_version", ArgSlots: 0, RetSlots: 1},
			{Kind: ir.IRReturn},
		},
	}}, "main")
	if err != nil {
		t.Fatalf("CodegenObject: %v", err)
	}
	mod, err := LinkObject(obj)
	if err != nil {
		t.Fatalf("LinkObject: %v", err)
	}
	imports := wasmImports(t, mod)
	if got := imports["tetra_surface_host_v2"]; !stringSetHas(got, "__tetra_surface_host_v2_abi_version") {
		t.Fatalf("Surface Host v2 imports = %#v", imports)
	}
	if _, legacy := imports["tetra_surface_host_v1"]; legacy {
		t.Fatalf("Surface Host v2 module imported legacy host: %#v", imports)
	}
}

func TestLoaderRequiresExplicitRealSurfaceHostV2Bridge(t *testing.T) {
	src := string(LoaderModule("app.wasm"))
	for _, want := range []string{
		`entry.module === "tetra_surface_host_v2"`,
		"surface Host ABI v2 bridge is required",
		"resolveSurfaceHostV2(instanceRef, surfaceHostV2)",
		"surfaceHostV2 = null",
	} {
		if !strings.Contains(src, want) {
			t.Fatalf("loader missing Host v2 boundary %q:\n%s", want, src)
		}
	}
}

func TestLoaderProvidesCanonicalBrowserSurfaceHostV2(t *testing.T) {
	src := string(LoaderModule("app.wasm"))
	for _, want := range []string{
		"export function createSurfaceHostV2BrowserBridge(instanceRef, options)",
		"__tetra_surface_host_v2_window_create(specPtr, specLen, outHandlePtr)",
		"__tetra_surface_host_v2_wait_events(eventsPtr, eventsLen, requiredPtr, timeoutMS)",
		"__tetra_surface_host_v2_acquire_frame(handle, minimumBytes, outLeasePtr, outLeaseLen)",
		"__tetra_surface_host_v2_present_damage(handle, packetPtr, packetLen)",
		"window.context.putImageData(image, 0, 0, dirty.left, dirty.top",
		"on(\"compositionupdate\"",
		"on(\"pointermove\"",
		"requestAnimationFrame",
		"PACKET_MAGIC = 843600724",
		"DAMAGE_MAGIC = 843924564",
		"packet.commandCount > 256",
	} {
		if !strings.Contains(src, want) {
			t.Fatalf("loader missing browser Host v2 contract %q:\n%s", want, src)
		}
	}
}

func TestLoaderRunTetraCreatesDefaultBrowserSurfaceHostV2(t *testing.T) {
	src := string(LoaderModule("app.wasm"))
	for _, want := range []string{
		"function createDefaultSurfaceHostV2Options(options)",
		"lifecycleTarget: options && options.lifecycleTarget || globalThis",
		"clipboard: options && options.clipboard || null",
		"storage: options && options.storage || null",
		"settingsSink: options && options.settingsSink || null",
		"removeCanvasOnDestroy: true",
		"documentRef.createElement(\"canvas\")",
		"canvas.setAttribute(\"data-tetra-surface-window\"",
		"canvas.style.width = options && options.fitSurfaceRoot === false ? spec.width26_6 / 64 + \"px\" : \"100%\"",
		"canvas.style.height = options && options.fitSurfaceRoot === false ? spec.height26_6 / 64 + \"px\" : \"100%\"",
		"root.appendChild(canvas)",
		"export async function runTetra(moduleURL = TETRA_WASM_URL, options = null)",
		"createDefaultSurfaceHostV2Options(options)",
		"instantiateTetra(moduleURL, textRuntimeURL, null, surfaceHostV2)",
	} {
		if !strings.Contains(src, want) {
			t.Fatalf("loader missing default Surface Host v2 bootstrap %q:\n%s", want, src)
		}
	}
	page := string(UIHTMLPage("app.wasm", "app.mjs", "app.ui.web.mjs"))
	if !strings.Contains(page, "await runTetra(new URL(\"./app.wasm\", import.meta.url), { surfaceRoot: root })") {
		t.Fatalf("browser page did not pass its engine presentation root to runTetra:\n%s", page)
	}
}

func TestLoaderProvidesTransactionalSurfaceDevSession(t *testing.T) {
	src := string(LoaderModule("app.wasm"))
	for _, want := range []string{
		"export async function createTetraDevSession(",
		"surface state schema mismatch",
		"tetra Surface dev: app SHA-256 mismatch",
		"manifest.app.bytes",
		"synchronousPresent: requireFirstPresent",
		"frameTimingSink: options && options.frameTimingSink || null",
		"frameMetricsSink: options && options.frameMetricsSink || null",
		"profileSink: options && options.profileSink || null",
		"gpuStateSink: options && options.gpuStateSink || null",
		"enableWebGPU: !(options && options.enableWebGPU === false)",
		"candidate first present timed out",
		"globalThis.clearTimeout(firstPresentTimer)",
		"candidateRoot.children",
		"root.replaceChildren(...candidateChildren)",
		"activeLifecycle.close()",
		"candidateLifecycle.close()",
		"firstFramePresented: true",
		"status: \"committed\"",
		"export async function watchTetraDevGenerations(",
		"cache: \"no-store\"",
	} {
		if !strings.Contains(src, want) {
			t.Fatalf("loader missing transactional Surface dev session %q:\n%s", want, src)
		}
	}
}

func TestLoaderModuleProvidesCompilerOwnedSurfaceHostABI(t *testing.T) {
	src := string(LoaderModule("app.wasm"))
	for _, want := range []string{
		"function createSurfaceHost(instanceRef)",
		"tetra_surface_host_v1: surfaceHost || createSurfaceHost(instanceRef)",
		"__tetra_surface_open(titlePtr, titleLen, width, height)",
		"__tetra_surface_poll_event_x(handle)",
		"__tetra_surface_poll_event_y(handle)",
		"__tetra_surface_poll_event_button(handle)",
		"__tetra_surface_poll_event_into(handle, eventPtr, eventLen)",
		"__tetra_surface_poll_event_text_len(handle)",
		"__tetra_surface_poll_event_text_into(handle, textPtr, textLen)",
		"__tetra_surface_clipboard_write_text(handle, textPtr, textLen)",
		"__tetra_surface_clipboard_read_text_into(handle, textPtr, textLen)",
		"__tetra_surface_poll_composition_into(handle, eventPtr, eventLen)",
		"__tetra_surface_present_rgba(handle, pixelsPtr, pixelsLen, width, height, stride)",
		"__tetra_surface_now_ms()",
		"Math.floor(globalThis.performance.now())",
	} {
		if !strings.Contains(src, want) {
			t.Fatalf("loader missing %q:\n%s", want, src)
		}
	}
	for _, forbidden := range []string{
		"document.",
		"tetra.ui.v1",
		".ui.web.mjs",
	} {
		if strings.Contains(src, forbidden) {
			t.Fatalf(
				"Surface loader must not contain legacy DOM/UI marker %q:\n%s",
				forbidden,
				src,
			)
		}
	}
}

func TestLinkObjectWebOutputIsDeterministic(t *testing.T) {
	funcs := []ir.IRFunc{
		{
			Name:        "z",
			ParamSlots:  0,
			LocalSlots:  0,
			ReturnSlots: 1,
			Instrs: []ir.IRInstr{
				{Kind: ir.IRConstI32, Imm: 1},
				{Kind: ir.IRReturn},
			},
		},
		{
			Name:        "main",
			ParamSlots:  0,
			LocalSlots:  0,
			ReturnSlots: 1,
			Instrs: []ir.IRInstr{
				{Kind: ir.IRConstI32, Imm: 0},
				{Kind: ir.IRReturn},
			},
		},
	}

	obj1, err := CodegenObject(funcs, "main")
	if err != nil {
		t.Fatalf("CodegenObject #1: %v", err)
	}
	obj2, err := CodegenObject(funcs, "main")
	if err != nil {
		t.Fatalf("CodegenObject #2: %v", err)
	}
	mod1, err := LinkObject(obj1)
	if err != nil {
		t.Fatalf("LinkObject #1: %v", err)
	}
	mod2, err := LinkObject(obj2)
	if err != nil {
		t.Fatalf("LinkObject #2: %v", err)
	}
	if !bytes.Equal(mod1, mod2) {
		t.Fatalf("web module output is not deterministic")
	}
}

func TestLinkObjectWebHeapBaseIsAlignedAfterStaticData(t *testing.T) {
	obj, err := CodegenObject([]ir.IRFunc{
		{
			Name:        "main",
			ParamSlots:  0,
			LocalSlots:  2,
			ReturnSlots: 1,
			Instrs: []ir.IRInstr{
				{Kind: ir.IRStrLit, Str: []byte("x")},
				{Kind: ir.IRStoreLocal, Local: 1},
				{Kind: ir.IRStoreLocal, Local: 0},
				{Kind: ir.IRConstI32, Imm: 0},
				{Kind: ir.IRReturn},
			},
		},
	}, "main")
	if err != nil {
		t.Fatalf("CodegenObject: %v", err)
	}
	mod, err := LinkObject(obj)
	if err != nil {
		t.Fatalf("LinkObject: %v", err)
	}

	const wantStaticEnd = dataBase + 1
	if got := wasmDataSegmentEnd(t, mod); got != wantStaticEnd {
		t.Fatalf("static data end = 0x%x, want 0x%x", got, wantStaticEnd)
	}
	heapBase := wasmI32GlobalInits(t, mod)[0]
	if heapBase != 0x1010 {
		t.Fatalf("heap base = 0x%x, want first 16-byte aligned offset 0x1010", heapBase)
	}
	if heapBase%16 != 0 {
		t.Fatalf("heap base = 0x%x, want 16-byte alignment", heapBase)
	}
	if memoryBytes := wasmMemoryMinPages(t, mod) * wasmPageSize; uint32(
		heapBase,
	) > memoryBytes {
		t.Fatalf(
			"heap base 0x%x exceeds initial memory size 0x%x",
			heapBase,
			memoryBytes,
		)
	}
}

func TestLinkObjectRejectsUnsupportedInstruction(t *testing.T) {
	obj, err := CodegenObject([]ir.IRFunc{
		{
			Name:        "main",
			ParamSlots:  0,
			LocalSlots:  0,
			ReturnSlots: 1,
			Instrs: []ir.IRInstr{
				{Kind: ir.IRAllocBytes},
				{Kind: ir.IRReturn},
			},
		},
	}, "main")
	if err != nil {
		t.Fatalf("CodegenObject: %v", err)
	}
	_, err = LinkObject(obj)
	if err == nil {
		t.Fatalf("expected unsupported instruction error")
	}
	if got := err.Error(); !bytes.Contains(
		[]byte(got),
		[]byte("unsupported IR instruction"),
	) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestCodegenObjectWebRejectsInvalidFunctionMetadata(t *testing.T) {
	cases := []struct {
		name  string
		funcs []ir.IRFunc
		want  string
	}{
		{
			name: "empty name",
			funcs: []ir.IRFunc{
				wasmIRFuncForMetadataTest("", 0, 0, 1),
			},
			want: "function name is empty",
		},
		{
			name: "duplicate name",
			funcs: []ir.IRFunc{
				wasmIRFuncForMetadataTest("main", 0, 0, 1),
				wasmIRFuncForMetadataTest("main", 0, 0, 1),
			},
			want: "duplicate function 'main'",
		},
		{
			name: "negative params",
			funcs: []ir.IRFunc{
				wasmIRFuncForMetadataTest("main", -1, 0, 1),
			},
			want: "function 'main' has invalid slots",
		},
		{
			name: "negative locals",
			funcs: []ir.IRFunc{
				wasmIRFuncForMetadataTest("main", 0, -1, 1),
			},
			want: "function 'main' has invalid slots",
		},
		{
			name: "negative returns",
			funcs: []ir.IRFunc{
				wasmIRFuncForMetadataTest("main", 0, 0, -1),
			},
			want: "function 'main' has invalid slots",
		},
		{
			name: "params exceed locals",
			funcs: []ir.IRFunc{
				wasmIRFuncForMetadataTest("main", 2, 1, 1),
			},
			want: "function 'main' has invalid slots",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := CodegenObject(tc.funcs, "main")
			if err == nil {
				t.Fatalf("expected function metadata diagnostic")
			}
			if got := err.Error(); !bytes.Contains([]byte(got), []byte(tc.want)) {
				t.Fatalf("error = %v, want substring %q", err, tc.want)
			}
		})
	}
}

func TestFunctionIndexNamesUseFinalImportOffset(t *testing.T) {
	obj, err := CodegenObject([]ir.IRFunc{
		{Name: "app.first", LocalSlots: 0, ReturnSlots: 0},
		{Name: "app.second", LocalSlots: 0, ReturnSlots: 0},
	}, "app.first")
	if err != nil {
		t.Fatal(err)
	}
	base := len(wasmImportsForObject(obj.Functions))
	names := FunctionIndexNames(obj)
	if len(names) != 2 || names[base] != "app.first" || names[base+1] != "app.second" {
		t.Fatalf("function index names = %#v, import base=%d", names, base)
	}
}

func TestLinkObjectWebRejectsInvalidFunctionMetadata(t *testing.T) {
	cases := []struct {
		name  string
		funcs []Function
		want  string
	}{
		{
			name: "empty name",
			funcs: []Function{
				wasmObjectFunctionForMetadataTest("", 0, 0, 1),
			},
			want: "function name is empty",
		},
		{
			name: "duplicate name",
			funcs: []Function{
				wasmObjectFunctionForMetadataTest("main", 0, 0, 1),
				wasmObjectFunctionForMetadataTest("main", 0, 0, 1),
			},
			want: "duplicate function 'main'",
		},
		{
			name: "negative params",
			funcs: []Function{
				wasmObjectFunctionForMetadataTest("main", -1, 0, 1),
			},
			want: "function 'main' has invalid slots",
		},
		{
			name: "negative locals",
			funcs: []Function{
				wasmObjectFunctionForMetadataTest("main", 0, -1, 1),
			},
			want: "function 'main' has invalid slots",
		},
		{
			name: "negative returns",
			funcs: []Function{
				wasmObjectFunctionForMetadataTest("main", 0, 0, -1),
			},
			want: "function 'main' has invalid slots",
		},
		{
			name: "params exceed locals",
			funcs: []Function{
				wasmObjectFunctionForMetadataTest("main", 2, 1, 1),
			},
			want: "function 'main' has invalid slots",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := LinkObject(&Object{MainName: "main", Functions: tc.funcs})
			if err == nil {
				t.Fatalf("expected function metadata diagnostic")
			}
			if got := err.Error(); !bytes.Contains([]byte(got), []byte(tc.want)) {
				t.Fatalf("error = %v, want substring %q", err, tc.want)
			}
		})
	}
}

func TestCodegenObjectWebRejectsInvalidCallMetadata(t *testing.T) {
	cases := []struct {
		name string
		call ir.IRInstr
		want string
	}{
		{
			name: "missing target",
			call: ir.IRInstr{Kind: ir.IRCall, ArgSlots: 0, RetSlots: 0},
			want: "call is missing target name",
		},
		{
			name: "negative args",
			call: ir.IRInstr{
				Kind:     ir.IRCall,
				Name:     "helper",
				ArgSlots: -1,
				RetSlots: 1,
			},
			want: `call "helper" has negative ABI slots`,
		},
		{
			name: "negative returns",
			call: ir.IRInstr{
				Kind:     ir.IRCall,
				Name:     "helper",
				ArgSlots: 0,
				RetSlots: -1,
			},
			want: `call "helper" has negative ABI slots`,
		},
		{
			name: "unknown target before stack simulation",
			call: ir.IRInstr{
				Kind:     ir.IRCall,
				Name:     "missing",
				ArgSlots: 1,
				RetSlots: 0,
			},
			want: `calls unsupported symbol 'missing'`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := CodegenObject(wasmIRFuncsWithCallForMetadataTest(tc.call), "main")
			if err == nil {
				t.Fatalf("expected call metadata diagnostic")
			}
			if got := err.Error(); !bytes.Contains([]byte(got), []byte(tc.want)) {
				t.Fatalf("error = %v, want substring %q", err, tc.want)
			}
		})
	}
}

func TestLinkObjectWebRejectsInvalidCallMetadata(t *testing.T) {
	cases := []struct {
		name string
		call ir.IRInstr
		want string
	}{
		{
			name: "missing target",
			call: ir.IRInstr{Kind: ir.IRCall, ArgSlots: 0, RetSlots: 0},
			want: "call is missing target name",
		},
		{
			name: "negative args",
			call: ir.IRInstr{
				Kind:     ir.IRCall,
				Name:     "helper",
				ArgSlots: -1,
				RetSlots: 1,
			},
			want: `call "helper" has negative ABI slots`,
		},
		{
			name: "negative returns",
			call: ir.IRInstr{
				Kind:     ir.IRCall,
				Name:     "helper",
				ArgSlots: 0,
				RetSlots: -1,
			},
			want: `call "helper" has negative ABI slots`,
		},
		{
			name: "unknown target before stack simulation",
			call: ir.IRInstr{
				Kind:     ir.IRCall,
				Name:     "missing",
				ArgSlots: 1,
				RetSlots: 0,
			},
			want: `calls unsupported symbol 'missing'`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := LinkObject(&Object{
				MainName:  "main",
				Functions: wasmObjectFunctionsWithCallForMetadataTest(tc.call),
			})
			if err == nil {
				t.Fatalf("expected call metadata diagnostic")
			}
			if got := err.Error(); !bytes.Contains([]byte(got), []byte(tc.want)) {
				t.Fatalf("error = %v, want substring %q", err, tc.want)
			}
		})
	}
}

func TestCodegenObjectWebRejectsCallSignatureMismatch(t *testing.T) {
	_, err := CodegenObject(wasmIRFuncsWithCallSignatureMismatchTest(), "main")
	if err == nil {
		t.Fatalf("expected call signature diagnostic")
	}
	if got := err.Error(); !bytes.Contains(
		[]byte(got),
		[]byte(`call "helper" ABI mismatch`),
	) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestLinkObjectWebRejectsCallSignatureMismatch(t *testing.T) {
	_, err := LinkObject(&Object{
		MainName:  "main",
		Functions: wasmObjectFunctionsWithCallSignatureMismatchTest(),
	})
	if err == nil {
		t.Fatalf("expected call signature diagnostic")
	}
	if got := err.Error(); !bytes.Contains(
		[]byte(got),
		[]byte(`call "helper" ABI mismatch`),
	) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestCodegenObjectWebRejectsLocalSlotOutOfBounds(t *testing.T) {
	cases := []struct {
		name  string
		instr ir.IRInstr
		want  string
	}{
		{
			name:  "load negative",
			instr: ir.IRInstr{Kind: ir.IRLoadLocal, Local: -1},
			want:  "local slot -1 out of bounds (locals=1)",
		},
		{
			name:  "load one past",
			instr: ir.IRInstr{Kind: ir.IRLoadLocal, Local: 1},
			want:  "local slot 1 out of bounds (locals=1)",
		},
		{
			name:  "store negative",
			instr: ir.IRInstr{Kind: ir.IRStoreLocal, Local: -1},
			want:  "local slot -1 out of bounds (locals=1)",
		},
		{
			name:  "store one past",
			instr: ir.IRInstr{Kind: ir.IRStoreLocal, Local: 1},
			want:  "local slot 1 out of bounds (locals=1)",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := CodegenObject(
				wasmIRFuncsWithLocalForMetadataTest(tc.instr),
				"main",
			)
			if err == nil {
				t.Fatalf("expected local slot diagnostic")
			}
			if got := err.Error(); !bytes.Contains([]byte(got), []byte(tc.want)) {
				t.Fatalf("error = %v, want substring %q", err, tc.want)
			}
		})
	}
}

func TestLinkObjectWebRejectsLocalSlotOutOfBounds(t *testing.T) {
	cases := []struct {
		name  string
		instr ir.IRInstr
		want  string
	}{
		{
			name:  "load negative",
			instr: ir.IRInstr{Kind: ir.IRLoadLocal, Local: -1},
			want:  "local slot -1 out of bounds (locals=1)",
		},
		{
			name:  "load one past",
			instr: ir.IRInstr{Kind: ir.IRLoadLocal, Local: 1},
			want:  "local slot 1 out of bounds (locals=1)",
		},
		{
			name:  "store negative",
			instr: ir.IRInstr{Kind: ir.IRStoreLocal, Local: -1},
			want:  "local slot -1 out of bounds (locals=1)",
		},
		{
			name:  "store one past",
			instr: ir.IRInstr{Kind: ir.IRStoreLocal, Local: 1},
			want:  "local slot 1 out of bounds (locals=1)",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := LinkObject(&Object{
				MainName:  "main",
				Functions: wasmObjectFunctionsWithLocalForMetadataTest(tc.instr),
			})
			if err == nil {
				t.Fatalf("expected local slot diagnostic")
			}
			if got := err.Error(); !bytes.Contains([]byte(got), []byte(tc.want)) {
				t.Fatalf("error = %v, want substring %q", err, tc.want)
			}
		})
	}
}

func TestCodegenObjectWebRejectsInvalidLabelMetadata(t *testing.T) {
	cases := []struct {
		name   string
		instrs []ir.IRInstr
		want   string
	}{
		{
			name: "unknown jump label",
			instrs: []ir.IRInstr{
				{Kind: ir.IRJmp, Label: 99},
				{Kind: ir.IRConstI32, Imm: 0},
				{Kind: ir.IRReturn},
			},
			want: "unknown label 99",
		},
		{
			name: "unknown conditional jump label",
			instrs: []ir.IRInstr{
				{Kind: ir.IRConstI32, Imm: 1},
				{Kind: ir.IRJmpIfZero, Label: 99},
				{Kind: ir.IRConstI32, Imm: 0},
				{Kind: ir.IRReturn},
			},
			want: "unknown label 99",
		},
		{
			name: "duplicate label",
			instrs: []ir.IRInstr{
				{Kind: ir.IRLabel, Label: 1},
				{Kind: ir.IRLabel, Label: 1},
				{Kind: ir.IRConstI32, Imm: 0},
				{Kind: ir.IRReturn},
			},
			want: "duplicate label 1",
		},
		{
			name: "negative label",
			instrs: []ir.IRInstr{
				{Kind: ir.IRJmp, Label: -1},
				{Kind: ir.IRLabel, Label: -1},
				{Kind: ir.IRConstI32, Imm: 0},
				{Kind: ir.IRReturn},
			},
			want: "negative label -1",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := CodegenObject(wasmIRFuncsWithLabelMetadataTest(tc.instrs), "main")
			if err == nil {
				t.Fatalf("expected label metadata diagnostic")
			}
			if got := err.Error(); !bytes.Contains([]byte(got), []byte(tc.want)) {
				t.Fatalf("error = %v, want substring %q", err, tc.want)
			}
		})
	}
}

func TestLinkObjectWebRejectsInvalidLabelMetadata(t *testing.T) {
	cases := []struct {
		name   string
		instrs []ir.IRInstr
		want   string
	}{
		{
			name: "unknown jump label",
			instrs: []ir.IRInstr{
				{Kind: ir.IRJmp, Label: 99},
				{Kind: ir.IRConstI32, Imm: 0},
				{Kind: ir.IRReturn},
			},
			want: "unknown label 99",
		},
		{
			name: "unknown conditional jump label",
			instrs: []ir.IRInstr{
				{Kind: ir.IRConstI32, Imm: 1},
				{Kind: ir.IRJmpIfZero, Label: 99},
				{Kind: ir.IRConstI32, Imm: 0},
				{Kind: ir.IRReturn},
			},
			want: "unknown label 99",
		},
		{
			name: "duplicate label",
			instrs: []ir.IRInstr{
				{Kind: ir.IRLabel, Label: 1},
				{Kind: ir.IRLabel, Label: 1},
				{Kind: ir.IRConstI32, Imm: 0},
				{Kind: ir.IRReturn},
			},
			want: "duplicate label 1",
		},
		{
			name: "negative label",
			instrs: []ir.IRInstr{
				{Kind: ir.IRJmp, Label: -1},
				{Kind: ir.IRLabel, Label: -1},
				{Kind: ir.IRConstI32, Imm: 0},
				{Kind: ir.IRReturn},
			},
			want: "negative label -1",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := LinkObject(&Object{
				MainName:  "main",
				Functions: wasmObjectFunctionsWithLabelMetadataTest(tc.instrs),
			})
			if err == nil {
				t.Fatalf("expected label metadata diagnostic")
			}
			if got := err.Error(); !bytes.Contains([]byte(got), []byte(tc.want)) {
				t.Fatalf("error = %v, want substring %q", err, tc.want)
			}
		})
	}
}

func TestLinkObjectWebSupportsNegI32(t *testing.T) {
	obj, err := CodegenObject([]ir.IRFunc{
		{
			Name:        "main",
			ParamSlots:  0,
			LocalSlots:  0,
			ReturnSlots: 1,
			Instrs: []ir.IRInstr{
				{Kind: ir.IRLabel, Label: 1},
				{Kind: ir.IRConstI32, Imm: 5},
				{Kind: ir.IRNegI32},
				{Kind: ir.IRReturn},
			},
		},
	}, "main")
	if err != nil {
		t.Fatalf("CodegenObject: %v", err)
	}
	mod, err := LinkObject(obj)
	if err != nil {
		t.Fatalf("LinkObject: %v", err)
	}
	if !bytes.Contains(mod, []byte{0x41, 0x7f, 0x6c}) {
		t.Fatalf("missing i32.const -1 + i32.mul negation sequence")
	}
}

func TestCodegenObjectWebRejectsNegativeGlobalSlots(t *testing.T) {
	for _, instr := range []ir.IRInstr{
		{Kind: ir.IRLoadGlobal, Local: -1},
		{Kind: ir.IRStoreGlobal, Local: -1},
	} {
		_, err := CodegenObject([]ir.IRFunc{
			{
				Name:        "main",
				ParamSlots:  0,
				LocalSlots:  0,
				ReturnSlots: 1,
				Instrs: []ir.IRInstr{
					instr,
					{Kind: ir.IRReturn},
				},
			},
		}, "main")
		if err == nil {
			t.Fatalf("expected negative global slot diagnostic for %v", instr.Kind)
		}
		if got := err.Error(); !bytes.Contains(
			[]byte(got),
			[]byte("negative global slot -1 in function 'main'"),
		) {
			t.Fatalf("unexpected error: %v", err)
		}
	}
}

func TestLinkObjectWebRejectsGlobalSlotBeyondObjectCount(t *testing.T) {
	_, err := LinkObject(&Object{
		MainName:    "main",
		GlobalSlots: 1,
		Functions: []Function{
			{
				Name:        "main",
				ReturnSlots: 1,
				Instrs: []ir.IRInstr{
					{Kind: ir.IRLoadGlobal, Local: 1},
					{Kind: ir.IRReturn},
				},
			},
		},
	})
	if err == nil {
		t.Fatalf("expected global slot count diagnostic")
	}
	if got := err.Error(); !bytes.Contains(
		[]byte(got),
		[]byte("global slot 1 in function 'main' exceeds object global slot count 1"),
	) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestLinkObjectWebEmitsDeclaredGlobalSlotAccess(t *testing.T) {
	mod, err := LinkObject(&Object{
		MainName:    "main",
		GlobalSlots: 2,
		GlobalInits: []int32{7, 9},
		Functions: []Function{
			{
				Name:        "main",
				ReturnSlots: 1,
				Instrs: []ir.IRInstr{
					{Kind: ir.IRConstI32, Imm: 42},
					{Kind: ir.IRStoreGlobal, Local: 1},
					{Kind: ir.IRLoadGlobal, Local: 1},
					{Kind: ir.IRReturn},
				},
			},
		},
	})
	if err != nil {
		t.Fatalf("LinkObject: %v", err)
	}
	inits := wasmI32GlobalInits(t, mod)
	if len(inits) != 3 {
		t.Fatalf("global init count = %d, want heap plus 2 lowered globals", len(inits))
	}
	if inits[1] != 7 || inits[2] != 9 {
		t.Fatalf("lowered global inits = %v, want slots 7 and 9", inits[1:])
	}
	if !bytes.Contains(mod, []byte{0x41, 0x2a, 0x24, 0x02, 0x23, 0x02, 0x0f}) {
		t.Fatalf("missing global.set/global.get sequence for lowered slot 1")
	}
}

func TestLinkObjectWebAllowsRepeatedSymAddrSymbol(t *testing.T) {
	obj, err := CodegenObject([]ir.IRFunc{
		{
			Name:        "main",
			ParamSlots:  0,
			LocalSlots:  2,
			ReturnSlots: 1,
			Instrs: []ir.IRInstr{
				{Kind: ir.IRSymAddr, Name: "callback"},
				{Kind: ir.IRStoreLocal, Local: 0},
				{Kind: ir.IRSymAddr, Name: "callback"},
				{Kind: ir.IRStoreLocal, Local: 1},
				{Kind: ir.IRConstI32, Imm: 0},
				{Kind: ir.IRReturn},
			},
		},
	}, "main")
	if err != nil {
		t.Fatalf("CodegenObject: %v", err)
	}
	if _, err := LinkObject(obj); err != nil {
		t.Fatalf("LinkObject: %v", err)
	}
}

func TestCodegenObjectWebAllowsRepeatedSymAddrSymbolAcrossFunctions(t *testing.T) {
	_, err := CodegenObject([]ir.IRFunc{
		{
			Name:        "main",
			ParamSlots:  0,
			LocalSlots:  0,
			ReturnSlots: 1,
			Instrs: []ir.IRInstr{
				{Kind: ir.IRSymAddr, Name: "callback"},
				{Kind: ir.IRReturn},
			},
		},
		{
			Name:        "helper",
			ParamSlots:  0,
			LocalSlots:  0,
			ReturnSlots: 1,
			Instrs: []ir.IRInstr{
				{Kind: ir.IRSymAddr, Name: "callback"},
				{Kind: ir.IRReturn},
			},
		},
	}, "main")
	if err != nil {
		t.Fatalf("CodegenObject: %v", err)
	}
}

func TestCodegenObjectWebRejectsMissingSymAddrName(t *testing.T) {
	_, err := CodegenObject([]ir.IRFunc{
		{
			Name:        "main",
			ParamSlots:  0,
			LocalSlots:  0,
			ReturnSlots: 1,
			Instrs: []ir.IRInstr{
				{Kind: ir.IRSymAddr},
				{Kind: ir.IRReturn},
			},
		},
	}, "main")
	if err == nil {
		t.Fatalf("expected missing symbol address name diagnostic")
	}
	if got := err.Error(); !bytes.Contains(
		[]byte(got),
		[]byte("symbol address is missing name"),
	) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestLinkObjectWebRejectsMissingSymAddrName(t *testing.T) {
	_, err := LinkObject(&Object{
		MainName: "main",
		Functions: []Function{
			{
				Name:        "main",
				ParamSlots:  0,
				LocalSlots:  0,
				ReturnSlots: 1,
				Instrs: []ir.IRInstr{
					{Kind: ir.IRSymAddr},
					{Kind: ir.IRReturn},
				},
			},
		},
	})
	if err == nil {
		t.Fatalf("expected missing symbol address name diagnostic")
	}
	if got := err.Error(); !bytes.Contains(
		[]byte(got),
		[]byte("symbol address is missing name"),
	) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestCodegenObjectWebRejectsSymAddrTokenCollision(t *testing.T) {
	old := wasmSymbolTokenHash
	wasmSymbolTokenHash = func(string) uint32 { return 0x2a }
	defer func() { wasmSymbolTokenHash = old }()

	_, err := CodegenObject([]ir.IRFunc{
		{
			Name:        "main",
			ParamSlots:  0,
			LocalSlots:  0,
			ReturnSlots: 1,
			Instrs: []ir.IRInstr{
				{Kind: ir.IRSymAddr, Name: "alpha"},
				{Kind: ir.IRSymAddr, Name: "beta"},
				{Kind: ir.IRReturn},
			},
		},
	}, "main")
	if err == nil {
		t.Fatalf("expected symbol token collision diagnostic")
	}
	for _, want := range []string{"symbol address token collision", "alpha", "beta", "0x0000002a"} {
		if !bytes.Contains([]byte(err.Error()), []byte(want)) {
			t.Fatalf("error = %v, want substring %q", err, want)
		}
	}
}

func TestLinkObjectWebRejectsSymAddrTokenCollision(t *testing.T) {
	old := wasmSymbolTokenHash
	wasmSymbolTokenHash = func(string) uint32 { return 0x2a }
	defer func() { wasmSymbolTokenHash = old }()

	_, err := LinkObject(&Object{
		MainName: "main",
		Functions: []Function{
			{
				Name:        "main",
				ParamSlots:  0,
				LocalSlots:  0,
				ReturnSlots: 1,
				Instrs: []ir.IRInstr{
					{Kind: ir.IRSymAddr, Name: "alpha"},
					{Kind: ir.IRReturn},
				},
			},
			{
				Name:        "helper",
				ParamSlots:  0,
				LocalSlots:  0,
				ReturnSlots: 1,
				Instrs: []ir.IRInstr{
					{Kind: ir.IRSymAddr, Name: "beta"},
					{Kind: ir.IRReturn},
				},
			},
		},
	})
	if err == nil {
		t.Fatalf("expected symbol token collision diagnostic")
	}
	for _, want := range []string{"symbol address token collision", "alpha", "beta", "0x0000002a"} {
		if !bytes.Contains([]byte(err.Error()), []byte(want)) {
			t.Fatalf("error = %v, want substring %q", err, want)
		}
	}
}

func wasmIRFuncForMetadataTest(
	name string,
	params int,
	locals int,
	returns int,
) ir.IRFunc {
	return ir.IRFunc{
		Name:        name,
		ParamSlots:  params,
		LocalSlots:  locals,
		ReturnSlots: returns,
		Instrs: []ir.IRInstr{
			{Kind: ir.IRConstI32, Imm: 0},
			{Kind: ir.IRReturn},
		},
	}
}

func wasmObjectFunctionForMetadataTest(
	name string,
	params int,
	locals int,
	returns int,
) Function {
	return Function{
		Name:        name,
		ParamSlots:  params,
		LocalSlots:  locals,
		ReturnSlots: returns,
		Instrs: []ir.IRInstr{
			{Kind: ir.IRConstI32, Imm: 0},
			{Kind: ir.IRReturn},
		},
	}
}

func wasmIRFuncsWithCallForMetadataTest(call ir.IRInstr) []ir.IRFunc {
	return []ir.IRFunc{
		{
			Name:        "helper",
			ParamSlots:  0,
			LocalSlots:  0,
			ReturnSlots: 1,
			Instrs: []ir.IRInstr{
				{Kind: ir.IRConstI32, Imm: 7},
				{Kind: ir.IRReturn},
			},
		},
		{
			Name:        "main",
			ParamSlots:  0,
			LocalSlots:  0,
			ReturnSlots: 1,
			Instrs: []ir.IRInstr{
				call,
				{Kind: ir.IRReturn},
			},
		},
	}
}

func wasmObjectFunctionsWithCallForMetadataTest(call ir.IRInstr) []Function {
	return []Function{
		{
			Name:        "helper",
			ParamSlots:  0,
			LocalSlots:  0,
			ReturnSlots: 1,
			Instrs: []ir.IRInstr{
				{Kind: ir.IRConstI32, Imm: 7},
				{Kind: ir.IRReturn},
			},
		},
		{
			Name:        "main",
			ParamSlots:  0,
			LocalSlots:  0,
			ReturnSlots: 1,
			Instrs: []ir.IRInstr{
				call,
				{Kind: ir.IRReturn},
			},
		},
	}
}

func wasmIRFuncsWithCallSignatureMismatchTest() []ir.IRFunc {
	return []ir.IRFunc{
		{
			Name:        "helper",
			ParamSlots:  1,
			LocalSlots:  1,
			ReturnSlots: 1,
			Instrs: []ir.IRInstr{
				{Kind: ir.IRLoadLocal, Local: 0},
				{Kind: ir.IRReturn},
			},
		},
		{
			Name:        "main",
			ParamSlots:  0,
			LocalSlots:  0,
			ReturnSlots: 1,
			Instrs: []ir.IRInstr{
				{Kind: ir.IRCall, Name: "helper", ArgSlots: 0, RetSlots: 1},
				{Kind: ir.IRReturn},
			},
		},
	}
}

func wasmObjectFunctionsWithCallSignatureMismatchTest() []Function {
	return []Function{
		{
			Name:        "helper",
			ParamSlots:  1,
			LocalSlots:  1,
			ReturnSlots: 1,
			Instrs: []ir.IRInstr{
				{Kind: ir.IRLoadLocal, Local: 0},
				{Kind: ir.IRReturn},
			},
		},
		{
			Name:        "main",
			ParamSlots:  0,
			LocalSlots:  0,
			ReturnSlots: 1,
			Instrs: []ir.IRInstr{
				{Kind: ir.IRCall, Name: "helper", ArgSlots: 0, RetSlots: 1},
				{Kind: ir.IRReturn},
			},
		},
	}
}

func wasmIRFuncsWithLocalForMetadataTest(instr ir.IRInstr) []ir.IRFunc {
	return []ir.IRFunc{
		{
			Name:        "main",
			ParamSlots:  0,
			LocalSlots:  1,
			ReturnSlots: 1,
			Instrs:      wasmInstrsWithLocalForMetadataTest(instr),
		},
	}
}

func wasmObjectFunctionsWithLocalForMetadataTest(instr ir.IRInstr) []Function {
	return []Function{
		{
			Name:        "main",
			ParamSlots:  0,
			LocalSlots:  1,
			ReturnSlots: 1,
			Instrs:      wasmInstrsWithLocalForMetadataTest(instr),
		},
	}
}

func wasmInstrsWithLocalForMetadataTest(instr ir.IRInstr) []ir.IRInstr {
	if instr.Kind == ir.IRStoreLocal {
		return []ir.IRInstr{
			{Kind: ir.IRConstI32, Imm: 42},
			instr,
			{Kind: ir.IRConstI32, Imm: 0},
			{Kind: ir.IRReturn},
		}
	}
	return []ir.IRInstr{
		instr,
		{Kind: ir.IRReturn},
	}
}

func wasmIRFuncsWithLabelMetadataTest(instrs []ir.IRInstr) []ir.IRFunc {
	return []ir.IRFunc{
		{
			Name:        "main",
			ParamSlots:  0,
			LocalSlots:  0,
			ReturnSlots: 1,
			Instrs:      instrs,
		},
	}
}

func wasmObjectFunctionsWithLabelMetadataTest(instrs []ir.IRInstr) []Function {
	return []Function{
		{
			Name:        "main",
			ParamSlots:  0,
			LocalSlots:  0,
			ReturnSlots: 1,
			Instrs:      instrs,
		},
	}
}

func wasmImports(t *testing.T, mod []byte) map[string][]string {
	t.Helper()
	payload := wasmSection(t, mod, 2)
	if payload == nil {
		t.Fatalf("missing import section")
	}
	pos := 0
	count := int(readULEBForTest(t, payload, &pos))
	out := map[string][]string{}
	for i := 0; i < count; i++ {
		module := readWASMNameForTest(t, payload, &pos)
		name := readWASMNameForTest(t, payload, &pos)
		if pos >= len(payload) {
			t.Fatalf("truncated import kind")
		}
		kind := payload[pos]
		pos++
		if kind != 0x00 {
			t.Fatalf("import %s.%s kind = 0x%x, want func", module, name, kind)
		}
		_ = readULEBForTest(t, payload, &pos)
		out[module] = append(out[module], name)
	}
	return out
}

func wasmExports(t *testing.T, mod []byte) map[string]byte {
	t.Helper()
	payload := wasmSection(t, mod, 7)
	if payload == nil {
		t.Fatalf("missing export section")
	}
	pos := 0
	count := int(readULEBForTest(t, payload, &pos))
	out := map[string]byte{}
	for i := 0; i < count; i++ {
		name := readWASMNameForTest(t, payload, &pos)
		if pos >= len(payload) {
			t.Fatalf("truncated export kind")
		}
		kind := payload[pos]
		pos++
		_ = readULEBForTest(t, payload, &pos)
		out[name] = kind
	}
	return out
}

func wasmMemoryMinPages(t *testing.T, mod []byte) uint32 {
	t.Helper()
	payload := wasmSection(t, mod, 5)
	if payload == nil {
		t.Fatalf("missing memory section")
	}
	pos := 0
	count := int(readULEBForTest(t, payload, &pos))
	if count != 1 {
		t.Fatalf("memory count = %d, want 1", count)
	}
	if pos >= len(payload) {
		t.Fatalf("truncated memory limits")
	}
	flags := payload[pos]
	pos++
	if flags != 0x00 {
		t.Fatalf("memory limits flags = 0x%x, want min-only", flags)
	}
	return readULEBForTest(t, payload, &pos)
}

func wasmI32GlobalInits(t *testing.T, mod []byte) []int32 {
	t.Helper()
	payload := wasmSection(t, mod, 6)
	if payload == nil {
		t.Fatalf("missing global section")
	}
	pos := 0
	count := int(readULEBForTest(t, payload, &pos))
	out := make([]int32, 0, count)
	for i := 0; i < count; i++ {
		if pos+3 > len(payload) {
			t.Fatalf("truncated global %d", i)
		}
		valueType := payload[pos]
		pos++
		mutable := payload[pos]
		pos++
		opcode := payload[pos]
		pos++
		if valueType != 0x7f || mutable != 0x01 || opcode != 0x41 {
			t.Fatalf(
				"global %d header = type 0x%x mutable 0x%x opcode 0x%x, want mutable i32.const",
				i,
				valueType,
				mutable,
				opcode,
			)
		}
		out = append(out, readSLEB32ForTest(t, payload, &pos))
		if pos >= len(payload) || payload[pos] != 0x0b {
			t.Fatalf("global %d missing init expr end", i)
		}
		pos++
	}
	return out
}

func wasmDataSegmentEnd(t *testing.T, mod []byte) uint32 {
	t.Helper()
	payload := wasmSection(t, mod, 11)
	if payload == nil {
		t.Fatalf("missing data section")
	}
	pos := 0
	count := int(readULEBForTest(t, payload, &pos))
	if count != 1 {
		t.Fatalf("data segment count = %d, want 1", count)
	}
	mode := readULEBForTest(t, payload, &pos)
	if mode != 0 {
		t.Fatalf("data segment mode = %d, want active memidx 0", mode)
	}
	if pos >= len(payload) || payload[pos] != 0x41 {
		t.Fatalf("data segment missing i32.const offset")
	}
	pos++
	offset := uint32(readSLEB32ForTest(t, payload, &pos))
	if pos >= len(payload) || payload[pos] != 0x0b {
		t.Fatalf("data segment missing offset expr end")
	}
	pos++
	size := readULEBForTest(t, payload, &pos)
	return offset + size
}

func wasmSection(t *testing.T, mod []byte, wantID byte) []byte {
	t.Helper()
	if len(mod) < 8 || !bytes.Equal(mod[:4], []byte{0x00, 0x61, 0x73, 0x6d}) {
		t.Fatalf("invalid wasm module")
	}
	pos := 8
	for pos < len(mod) {
		id := mod[pos]
		pos++
		size := int(readULEBForTest(t, mod, &pos))
		if pos+size > len(mod) {
			t.Fatalf("truncated section %d", id)
		}
		payload := mod[pos : pos+size]
		if id == wantID {
			return payload
		}
		pos += size
	}
	return nil
}

func readSLEB32ForTest(t *testing.T, b []byte, pos *int) int32 {
	t.Helper()
	var result int32
	var shift uint
	var ch byte
	for {
		if *pos >= len(b) {
			t.Fatalf("truncated sleb")
		}
		ch = b[*pos]
		*pos++
		result |= int32(ch&0x7f) << shift
		shift += 7
		if ch&0x80 == 0 {
			break
		}
		if shift >= 35 {
			t.Fatalf("sleb too large")
		}
	}
	if shift < 32 && ch&0x40 != 0 {
		result |= ^0 << shift
	}
	return result
}

func readWASMNameForTest(t *testing.T, b []byte, pos *int) string {
	t.Helper()
	n := int(readULEBForTest(t, b, pos))
	if *pos+n > len(b) {
		t.Fatalf("truncated wasm name")
	}
	name := string(b[*pos : *pos+n])
	*pos += n
	return name
}

func readULEBForTest(t *testing.T, b []byte, pos *int) uint32 {
	t.Helper()
	var out uint32
	var shift uint
	for {
		if *pos >= len(b) {
			t.Fatalf("truncated uleb")
		}
		ch := b[*pos]
		*pos++
		out |= uint32(ch&0x7f) << shift
		if ch&0x80 == 0 {
			return out
		}
		shift += 7
		if shift > 28 {
			t.Fatalf("uleb too large")
		}
	}
}

func stringSetHas(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}
