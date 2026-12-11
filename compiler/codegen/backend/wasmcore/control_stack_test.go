package wasmcore_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/compiler/codegen/backend/wasm32_web"
	"tetra_language/compiler/ir/model"
)

func TestWebBranchKeepsAggregateOperands(t *testing.T) {
	wide := ir.IRScalarI64V1
	word := ir.IRScalarI32V1
	multiResult := ir.IRFunc{
		Name: "choose", ExportName: "choose", ParamSlots: 1, LocalSlots: 1,
		ReturnSlots: 3, ReturnScalarKinds: []ir.IRScalarKindV1{wide, word, wide},
		Instrs: []ir.IRInstr{
			{Kind: ir.IRCall, Name: "wide", RetSlots: 1},
			{Kind: ir.IRConstI32, Imm: 23},
			{Kind: ir.IRLoadLocal},
			{Kind: ir.IRJmpIfZero, Label: 1},
			{Kind: ir.IRConstI64, Imm64: 1 << 50},
			{Kind: ir.IRJmp, Label: 2},
			{Kind: ir.IRLabel, Label: 1},
			{Kind: ir.IRConstI64, Imm64: 1 << 51},
			{Kind: ir.IRLabel, Label: 2},
			{Kind: ir.IRReturn},
		},
	}
	program := []ir.IRFunc{
		{Name: "main", LocalSlots: 1, ReturnSlots: 1, Instrs: []ir.IRInstr{
			{Kind: ir.IRConstI32},
			{Kind: ir.IRCall, Name: "choose", ArgSlots: 1, RetSlots: 3},
			{Kind: ir.IRStoreLocal},
			{Kind: ir.IRStoreLocal},
			{Kind: ir.IRStoreLocal},
			{Kind: ir.IRConstI32},
			{Kind: ir.IRReturn},
		}},
		{Name: "wide", ReturnSlots: 1, ReturnScalarKinds: []ir.IRScalarKindV1{wide},
			Instrs: []ir.IRInstr{
				{Kind: ir.IRConstI64, Imm64: 1 << 41}, {Kind: ir.IRReturn},
			}},
		multiResult,
	}
	object, err := wasm32_web.CodegenObject(program, "main")
	if err != nil {
		t.Fatal(err)
	}
	module, err := wasm32_web.LinkObject(object)
	if err != nil {
		t.Fatal(err)
	}
	for i := range program[2].Instrs {
		instr := &program[2].Instrs[i]
		if instr.Kind == ir.IRConstI64 {
			*instr = ir.IRInstr{Kind: ir.IRConstI32, Imm: 7}
			break
		}
	}
	badObject, err := wasm32_web.CodegenObject(program, "main")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := wasm32_web.LinkObject(badObject); err == nil ||
		!strings.Contains(err.Error(), "inconsistent stack") {
		t.Fatalf("expected a type mismatch at the join, got %v", err)
	}

	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("running the compiled module requires Node")
	}
	binary := filepath.Join(t.TempDir(), "aggregate.wasm")
	if err := os.WriteFile(binary, module, 0o600); err != nil {
		t.Fatal(err)
	}
	const run = `
const fs = require("node:fs");
const moduleObject = new WebAssembly.Module(fs.readFileSync(process.argv[1]));
const app = new WebAssembly.Instance(moduleObject, {
  "tetra_web_v0.4.0": { console_log() {}, panic() { throw new Error("panic"); } },
}).exports;
if (app.tetra_main() !== 0) throw new Error("discarded values changed the result");
for (const input of [0, 1]) {
  const [first, second, third] = app.choose(input);
  if (first !== 1n << 41n || second !== 23 || third !== 1n << BigInt(51 - input)) {
    throw new Error("wrong aggregate operands");
  }
}
`
	if output, err := exec.Command(node, "-e", run, binary).CombinedOutput(); err != nil {
		t.Fatalf("mixed-width aggregate: %v\n%s", err, output)
	}
}
