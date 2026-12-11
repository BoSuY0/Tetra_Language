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

func TestWebSurfaceAllowsOnlyFlatHostImports(t *testing.T) {
	ptr, word := ir.CScalarValue("ptr", 4), ir.CScalarValue("i32", 4)
	float := ir.CScalarValue("f32", 4)
	command := []ir.CValue{ptr, word, ptr, word, ptr, word}
	for _, tc := range []struct {
		name   string
		symbol string
		params []ir.CValue
		valid  bool
	}{
		{"command", surfaceWebSymbol, command, true},
		{"frame poll", surfaceWebPoll, []ir.CValue{word}, true},
		{"wrong poll signature", surfaceWebPoll, []ir.CValue{float}, false},
		{"wrong command signature", surfaceWebSymbol, []ir.CValue{word}, false},
		{"other foreign symbol", "tetra_surface_linux", command, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			slots := len(tc.params)
			body := make([]ir.IRInstr, slots)
			for i := range body {
				body[i] = ir.IRInstr{Kind: ir.IRConstI32}
			}
			call := ir.IRInstr{
				Kind: ir.IRCall, Name: tc.symbol, ArgSlots: slots, RetSlots: 1,
				CABI: &ir.CCallABI{
					Fixed:  slots,
					Params: tc.params,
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
			if obj.Functions[0].Instrs[slots].CABI != nil || body[slots].CABI == nil {
				t.Fatal("expected the flat command ABI without changing source IR")
			}
			module, err := LinkObject(obj)
			if err != nil {
				t.Fatal(err)
			}
			expected := map[string][]string{
				webImportModule:  {"console_log", "panic"},
				surfaceWebModule: {tc.symbol},
			}
			if got := wasmImports(t, module); !reflect.DeepEqual(got, expected) {
				t.Fatalf("imports = %v, want %v", got, expected)
			}
		})
	}
}
