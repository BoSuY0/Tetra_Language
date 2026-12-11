package wasm32_web

import (
	"reflect"
	"strings"
	"testing"

	"tetra_language/compiler/ir/model"
)

func TestWebSurfaceRejectsNativeMemoryCallMetadata(t *testing.T) {
	f := ir.IRFunc{
		Name: "main", ReturnSlots: 1, RequiresMemDomain: true,
		Instrs: []ir.IRInstr{{Kind: ir.IRConstI32}, {Kind: ir.IRReturn}},
	}
	_, err := CodegenObject([]ir.IRFunc{f}, "main")
	if err == nil || !strings.Contains(err.Error(), "requires a native memory or owner-token ABI") {
		t.Fatalf("native memory domain error = %v", err)
	}
}

func TestWebSurfaceAllowsOnlyFlatCommandImport(t *testing.T) {
	ptr, word := ir.CScalarValue("ptr", 4), ir.CScalarValue("i32", 4)
	for _, tc := range []struct {
		name   string
		symbol string
		last   ir.CValue
		valid  bool
	}{
		{"command", surfaceWebSymbol, word, true},
		{"wrong signature", surfaceWebSymbol, ir.CScalarValue("f32", 4), false},
		{"other foreign symbol", "tetra_surface_linux", word, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := make([]ir.IRInstr, 6)
			for i := range body {
				body[i] = ir.IRInstr{Kind: ir.IRConstI32}
			}
			call := ir.IRInstr{
				Kind: ir.IRCall, Name: tc.symbol, ArgSlots: 6, RetSlots: 1,
				CABI: &ir.CCallABI{
					Fixed:  6,
					Params: []ir.CValue{ptr, word, ptr, word, ptr, tc.last},
					Return: word,
				},
			}
			body = append(body, call, ir.IRInstr{Kind: ir.IRReturn})
			obj, err := CodegenObject([]ir.IRFunc{
				{Name: "main", ReturnSlots: 1, Instrs: body},
			}, "main")
			if !tc.valid {
				if err == nil {
					t.Fatal("unsupported foreign call compiled")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if obj.Functions[0].Instrs[6].CABI != nil || body[6].CABI == nil {
				t.Fatal("expected the flat command ABI without changing source IR")
			}
			module, err := LinkObject(obj)
			if err != nil {
				t.Fatal(err)
			}
			expected := map[string][]string{
				webImportModule:  {"console_log", "panic"},
				surfaceWebModule: {surfaceWebSymbol},
			}
			if got := wasmImports(t, module); !reflect.DeepEqual(got, expected) {
				t.Fatalf("imports = %v, want %v", got, expected)
			}
		})
	}
}
