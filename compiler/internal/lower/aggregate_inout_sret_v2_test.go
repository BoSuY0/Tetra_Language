package lower

import (
	"fmt"
	"strings"
	"testing"

	"tetra_language/compiler/internal/backend/linux_x64"
	"tetra_language/compiler/internal/buildlink"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/module"
)

func aggregateWideInoutSourceV2(leaves int) string {
	var source strings.Builder
	source.WriteString("struct Wide:\n")
	for i := 0; i < leaves; i++ {
		fmt.Fprintf(&source, "    field%d: []u8\n", i)
	}
	source.WriteString("func move(src: consume Wide, out: inout Wide) -> Int:\n" +
		"    out = src\n    return 0\nfunc exercise() -> Int uses alloc, mem:\n")
	for _, name := range []string{"src", "out"} {
		fmt.Fprintf(&source, "    var %s = Wide(", name)
		for i := 0; i < leaves; i++ {
			if i > 0 {
				source.WriteString(", ")
			}
			length := i + 1
			if name == "out" {
				length += leaves
			}
			fmt.Fprintf(&source, "field%d: make_u8(%d)", i, length)
		}
		source.WriteString(")\n")
	}
	source.WriteString("    move(src, out)\n    return ")
	for i := 0; i < leaves; i++ {
		if i > 0 {
			source.WriteString(" + ")
		}
		fmt.Fprintf(&source, "out.field%d.len", i)
	}
	fmt.Fprintf(&source, " - %d\nfunc main() -> Int:\n    return 0\n", leaves*(leaves+1)/2)
	return source.String()
}

func TestAggregateInoutSRetBindsSourceTransport(t *testing.T) {
	for _, callee := range []bool{false, true} {
		result, _ := AggregateLocalSourcePipelineForTest(t,
			AggregateInoutCasesForTest()["two-destinations"])
		if err := result.VerifyCanonicalReleaseV1(); err != nil {
			t.Fatal(err)
		}
		changed := false
		for fi := range result.Program.Funcs {
			fn := &result.Program.Funcs[fi]
			if callee && fn.Name == "move_two" {
				if !fn.UsesCanonicalSRetV2 || fn.ParamSlots != 28 || fn.ReturnSlots != 15 {
					t.Fatalf("incorrect SRet callee shape: %+v", *fn)
				}
				fn.UsesCanonicalSRetV2, changed = false, true
			}
			if callee {
				continue
			}
			for i := range fn.Instrs {
				instr := &fn.Instrs[i]
				if instr.Kind != ir.IRCall || instr.Name != "move_two" {
					continue
				}
				if !instr.UsesCanonicalSRetV2 || instr.ArgSlots != 28 || instr.RetSlots != 15 {
					t.Fatalf("incorrect SRet call shape: %+v", *instr)
				}
				instr.UsesCanonicalSRetV2, changed = false, true
			}
		}
		if !changed || result.VerifyCanonicalReleaseV1() == nil {
			t.Fatalf("source proof accepted changed SRet transport: callee=%t", callee)
		}
	}
}

func TestAggregateInoutSRetObjectMatchesInterfacePhysicalContract(t *testing.T) {
	source := AggregateInoutCasesForTest()["two-destinations"]
	checked, state := aggregateLocalSourceInputV1(t, source)
	result, err := LowerPlannedProgram(checked, state.Plan, Options{
		Target: "linux-x64", CanonicalReleaseLowering: true, PhysicalOwnerTokenABI: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	var functions []ir.IRFunc
	for _, fn := range result.Program.Funcs {
		if fn.Name == "move_two" {
			functions = append(functions, fn)
		}
	}
	object, err := linux_x64.CodegenObjectLinuxX64(functions)
	if err != nil {
		t.Fatal(err)
	}
	world := &module.World{InterfaceModules: map[string]bool{"": true},
		ByModule: map[string]*frontend.FileAST{"": {
			Funcs: []*frontend.FuncDecl{{Name: "move_two", Public: true}},
		}}}
	if err := buildlink.ValidateInterfaceImplementationSymbols(
		world, checked, "", object, "move_two.tobj",
	); err != nil {
		t.Fatalf("source SRet object rejected by interface contract: %v", err)
	}
	object.Symbols[0].ParamSlots--
	if err := buildlink.ValidateInterfaceImplementationSymbols(
		world, checked, "", object, "move_two.tobj",
	); err == nil || !strings.Contains(err.Error(), "signature mismatch") {
		t.Fatalf("interface accepted missing implicit frame pointer: %v", err)
	}
}
