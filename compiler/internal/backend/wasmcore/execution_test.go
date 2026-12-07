package wasmcore_test

import (
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"tetra_language/compiler/internal/backend/wasm32_wasi"
	"tetra_language/compiler/internal/backend/wasm32_web"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/scalar"
)

func TestWasmTargetsGrowAndNameFunctions(t *testing.T) {
	scalarOp := func(op ir.ScalarOp, kind scalar.Kind) ir.IRInstr {
		return ir.ScalarInstruction(op, kind, scalar.Invalid, frontend.Position{})
	}
	program := []ir.IRFunc{
		{Name: "mix", ReturnSlots: 1, Instrs: []ir.IRInstr{
			{Kind: ir.IRConstI32, Imm: int32(math.Float32bits(1.5))},
			{Kind: ir.IRConstI32, Imm: int32(math.Float32bits(2))},
			scalarOp(ir.ScalarMul, scalar.F32),
			{Kind: ir.IRConstI32, Imm: int32(math.Float32bits(3))},
			scalarOp(ir.ScalarEq, scalar.F32),
			{Kind: ir.IRConstI64, Imm64: math.Float64bits(2.5)},
			{Kind: ir.IRConstI64, Imm64: math.Float64bits(0.5)},
			scalarOp(ir.ScalarAdd, scalar.F64),
			{Kind: ir.IRConstI64, Imm64: math.Float64bits(3)},
			scalarOp(ir.ScalarEq, scalar.F64),
			scalarOp(ir.ScalarAnd, scalar.I32),
			{Kind: ir.IRReturn},
		}},
		{Name: "main", LocalSlots: 2, ReturnSlots: 1, Instrs: []ir.IRInstr{
			{Kind: ir.IRConstI32, Imm: 140000},
			{Kind: ir.IRMakeSliceU8},
			{Kind: ir.IRStoreLocal, Local: 1},
			{Kind: ir.IRStoreLocal, Local: 0},
			{Kind: ir.IRLoadLocal, Local: 0},
			{Kind: ir.IRLoadLocal, Local: 1},
			{Kind: ir.IRConstI32, Imm: 139999},
			{Kind: ir.IRCall, Name: "mix", RetSlots: 1},
			{Kind: ir.IRIndexStoreU8},
			{Kind: ir.IRLoadLocal, Local: 0},
			{Kind: ir.IRLoadLocal, Local: 1},
			{Kind: ir.IRConstI32, Imm: 139999},
			{Kind: ir.IRIndexLoadU8},
			{Kind: ir.IRConstI32, Imm: 1},
			{Kind: ir.IRSubI32},
			{Kind: ir.IRReturn},
		}},
	}
	const run = `
const fs = require("node:fs");
const { WASI } = require("node:wasi");
const moduleBytes = fs.readFileSync(process.argv[1]);
const moduleObject = new WebAssembly.Module(moduleBytes);
const names = WebAssembly.Module.customSections(moduleObject, "name");
if (names.length !== 1 || !Buffer.from(names[0]).includes("mix")) {
  throw new Error("missing mix in the Wasm name section");
}
let instance, status;
if (process.argv[2] === "wasm32-wasi") {
  const wasi = new WASI({version: "preview1", returnOnExit: true});
  instance = new WebAssembly.Instance(moduleObject, {wasi_snapshot_preview1: wasi.wasiImport});
  status = wasi.start(instance);
} else {
  instance = new WebAssembly.Instance(moduleObject, {
    "tetra_web_v0.4.0": {console_log() {}, panic(code) { throw new Error("panic " + code); }},
  });
  status = instance.exports.tetra_main();
}
if (status !== 0 || instance.exports.memory.buffer.byteLength !== 3 * 65536) {
  throw new Error("wrong result or memory size: " + status);
}
`
	root := t.TempDir()
	for _, target := range []string{"wasm32-wasi", "wasm32-web"} {
		t.Run(target, func(t *testing.T) {
			codegen, link := wasm32_web.CodegenObject, wasm32_web.LinkObject
			if target == "wasm32-wasi" {
				codegen, link = wasm32_wasi.CodegenObject, wasm32_wasi.LinkObject
			}
			object, err := codegen(program, "main")
			if err != nil {
				t.Fatal(err)
			}
			module, err := link(object)
			if err != nil {
				t.Fatal(err)
			}
			binary := filepath.Join(root, target+".wasm")
			if err := os.WriteFile(binary, module, 0o600); err != nil {
				t.Fatal(err)
			}
			node, err := exec.LookPath("node")
			if err != nil {
				t.Skip("running the compiled module requires Node")
			}
			cmd := exec.Command(node, "--no-warnings", "-e", run, binary, target)
			if output, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("%s: %v\n%s", target, err, output)
			}
		})
	}
}
