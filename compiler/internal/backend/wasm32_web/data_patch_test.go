package wasm32_web

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"tetra_language/compiler/internal/ir"
)

func TestPatchSingleDataLiteralChangesOnlyValidatedDataSegment(t *testing.T) {
	obj, err := CodegenObjectWithDataPrefixDevSlots([]ir.IRFunc{{
		Name: "main", ReturnSlots: 1,
		Instrs: []ir.IRInstr{{Kind: ir.IRStrLit, Str: []byte("Build succeeded")}, {Kind: ir.IRConstI32, Imm: 1}, {Kind: ir.IRConstI32, Imm: 1}, {Kind: ir.IRCall, Name: "__tetra_surface_open", ArgSlots: 4, RetSlots: 1}, {Kind: ir.IRReturn}},
	}}, "main", nil)
	if err != nil {
		t.Fatal(err)
	}
	module, err := LinkObject(obj)
	if err != nil {
		t.Fatal(err)
	}
	patched, err := PatchSingleDataLiteral(module, []byte("Build succeeded"), []byte("Build completed"))
	if err != nil {
		t.Fatalf("PatchSingleDataLiteral: %v", err)
	}
	if bytes.Equal(module, patched) || bytes.Contains(patched, []byte("Build succeeded")) || !bytes.Contains(patched, []byte("Build completed")) {
		t.Fatalf("validated data literal was not patched exactly")
	}
	longer, err := PatchSingleDataLiteral(module, []byte("Build succeeded"), []byte("Build completed!"))
	if err != nil {
		t.Fatalf("bounded length-changing literal patch: %v", err)
	}
	if bytes.Contains(longer, []byte("Build succeeded")) || !bytes.Contains(longer, []byte("Build completed!")) {
		t.Fatal("bounded length-changing patch did not replace the canonical slot")
	}
	if _, err := PatchSingleDataLiteral(module, []byte("Build succeeded"), bytes.Repeat([]byte{'x'}, 128)); err == nil {
		t.Fatal("literal exceeding its canonical reserved slot was accepted")
	}
	productionObject := *obj
	productionObject.ReserveDevStringGrowth = false
	productionModule, err := LinkObject(&productionObject)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := PatchSingleDataLiteral(productionModule, []byte("Build succeeded"), []byte("Build completed!")); err == nil {
		t.Fatal("dense production literal accepted a length-changing dev patch")
	}
	duplicate := append([]byte(nil), module...)
	duplicate = append(duplicate, module...)
	if _, err := PatchSingleDataLiteral(duplicate, []byte("Build succeeded"), []byte("Build completed")); err == nil {
		t.Fatal("malformed/duplicate module accepted")
	}
}

func TestPatchSingleCodeI32LiteralUsesDevMetadataAndFunctionIdentity(t *testing.T) {
	funcs := []ir.IRFunc{
		{Name: "app.init", ReturnSlots: 1, Instrs: []ir.IRInstr{{Kind: ir.IRConstI32, Imm: 220}, {Kind: ir.IRReturn}}},
		{Name: "app.other", ReturnSlots: 1, Instrs: []ir.IRInstr{{Kind: ir.IRConstI32, Imm: -220}, {Kind: ir.IRReturn}}},
	}
	devObject, err := CodegenObjectWithDataPrefixDevSlots(funcs, "app.init", nil)
	if err != nil {
		t.Fatal(err)
	}
	module, err := LinkObject(devObject)
	if err != nil {
		t.Fatal(err)
	}
	patched, err := PatchSingleCodeI32Literal(module, "app.init", 220, 221)
	if err != nil {
		t.Fatalf("PatchSingleCodeI32Literal: %v", err)
	}
	if bytes.Equal(module, patched) {
		t.Fatal("code literal patch did not change the module")
	}
	patchedAgain, err := PatchSingleCodeI32Literal(patched, "app.init", 221, 222)
	if err != nil || bytes.Equal(patched, patchedAgain) {
		t.Fatalf("successive code literal patch did not advance dev metadata: changed=%v err=%v", !bytes.Equal(patched, patchedAgain), err)
	}
	if node, lookupErr := exec.LookPath("node"); lookupErr == nil {
		modulePath := filepath.Join(t.TempDir(), "patched.wasm")
		if err := os.WriteFile(modulePath, patchedAgain, 0o600); err != nil {
			t.Fatal(err)
		}
		validator := `WebAssembly.compile(require('fs').readFileSync(process.argv[1]))
.then(module=>WebAssembly.instantiate(module, {'tetra_web_v0.4.0':{console_log(){},panic(){}}}))
.then(instance=>{const value=instance.exports.tetra_main();if(value!==222)throw new Error('tetra_main='+value)})
.catch(e=>{console.error(e);process.exit(1)})`
		if output, err := exec.Command(node, "-e", validator, modulePath).CombinedOutput(); err != nil {
			t.Fatalf("patched dev module failed the real WebAssembly validator: %v\n%s", err, output)
		}
	}
	if _, err := PatchSingleCodeI32Literal(module, "app.missing", 220, 221); err == nil {
		t.Fatal("unknown function accepted a code patch")
	}

	productionObject, err := CodegenObject(funcs, "app.init")
	if err != nil {
		t.Fatal(err)
	}
	productionModule, err := LinkObject(productionObject)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := PatchSingleCodeI32Literal(productionModule, "app.init", 220, 221); err == nil {
		t.Fatal("production module without dev metadata accepted a code patch")
	}
}
