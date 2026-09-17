package lower

import (
	"fmt"
	"strings"
	"testing"

	"tetra_language/compiler/internal/backend/linux_x64"
	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/buildlink"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/module"
)

func inheritedCompositeSourceV3(fields int) string {
	var source strings.Builder
	source.WriteString("struct Value:\n")
	for i := 0; i < fields; i++ {
		fmt.Fprintf(&source, "    field%d: Int\n", i)
	}
	source.WriteString("func probe() -> Int uses mem:\n    return 0\n" +
		"func copy(value: Value) -> Value uses mem:\n" +
		"    let status = probe()\n    var result = value\n" +
		"    result.field0 = result.field0 + status\n    return result\n" +
		"func forward(value: Value) -> Value uses mem:\n    return copy(value)\n" +
		"func exercise() -> Int uses mem:\n    let input = Value(")
	for i := 0; i < fields; i++ {
		if i > 0 {
			source.WriteString(", ")
		}
		fmt.Fprintf(&source, "field%d: %d", i, i+1)
	}
	source.WriteString(")\n    let result = forward(input)\n")
	for i := 0; i < fields; i++ {
		fmt.Fprintf(&source, "    if result.field%d != %d:\n        return 1\n", i, i+1)
	}
	source.WriteString("    return 0\nfunc main() -> Int:\n    return 0\n")
	return source.String()
}

func TestInheritedMemoryCompositeV3Native(t *testing.T) {
	for _, fields := range []int{1, 2, 4, 10, 11, 16, 65} {
		t.Run(fmt.Sprint(fields), func(t *testing.T) {
			checked := checkCallableProgram(t, inheritedCompositeSourceV3(fields))
			program, err := lowerTestProgramWithOptions(checked, Options{
				Target: "linux-x64", PhysicalOwnerTokenABI: true,
				InheritedMemoryCallABIV3: true, CanonicalReleaseLowering: true,
			})
			if err != nil {
				t.Fatal(err)
			}
			const domain uint64 = 0x8123456789abcdef
			const authority uint64 = 0xfedcba9876543210
			var functions []ir.IRFunc
			for _, fn := range program.Funcs {
				if fn.Name == "main" {
					continue
				}
				if fn.Name == "copy" || fn.Name == "forward" {
					if fn.ParamSlots != fields+2 || fn.ReturnSlots != fields ||
						!fn.UsesInheritedMemoryBindingV3 || fn.UsesCanonicalSRetV2 != (fields > 10) {
						t.Fatalf("wrong composite transport: %+v", fn)
					}
				}
				if fn.Name == "probe" {
					fn.Instrs = []ir.IRInstr{
						{Kind: ir.IRLoadLocal, Local: 0}, {Kind: ir.IRConstU64, ImmU64: domain},
						{Kind: ir.IRCmpEqI64}, {Kind: ir.IRJmpIfZero, Label: 90},
						{Kind: ir.IRLoadLocal, Local: 1}, {Kind: ir.IRConstU64, ImmU64: authority},
						{Kind: ir.IRCmpEqI64}, {Kind: ir.IRJmpIfZero, Label: 90},
						{Kind: ir.IRConstI32}, {Kind: ir.IRReturn},
						{Kind: ir.IRLabel, Label: 90}, {Kind: ir.IRConstI32, Imm: 1},
						{Kind: ir.IRReturn},
					}
				}
				functions = append(functions, fn)
			}
			entry := ir.IRFunc{Name: "main", ReturnSlots: 1, Instrs: []ir.IRInstr{
				{Kind: ir.IRConstU64, ImmU64: domain}, {Kind: ir.IRConstU64, ImmU64: authority},
				{Kind: ir.IRCall, Name: "exercise", ArgSlots: 2, RetSlots: 1}, {Kind: ir.IRReturn},
			}}
			functions = append(functions, entry)
			for _, fn := range functions {
				if err := VerifyFunc(fn); err != nil {
					t.Fatal(err)
				}
			}
			for _, optimize := range []bool{false, true} {
				assertNativeAggregateResultV1(t, functions, x64.CodegenOptions{ReleaseOptimize: optimize}, 0)
				for _, lane := range []int{0, 1} {
					wrong := append([]ir.IRFunc(nil), functions...)
					wrongEntry := &wrong[len(wrong)-1]
					wrongEntry.Instrs = append([]ir.IRInstr(nil), entry.Instrs...)
					wrongEntry.Instrs[lane].ImmU64 ^= 1 << 63
					assertNativeAggregateResultV1(t, wrong, x64.CodegenOptions{ReleaseOptimize: optimize}, 1)
				}
			}
		})
	}
}

func TestInheritedMemoryCompositeV3ObjectContract(t *testing.T) {
	for _, fields := range []int{2, 11, 65} {
		t.Run(fmt.Sprint(fields), func(t *testing.T) {
			checked := checkCallableProgram(t, inheritedCompositeSourceV3(fields))
			program, err := lowerTestProgramWithOptions(checked, Options{
				Target: "linux-x64", PhysicalOwnerTokenABI: true,
				InheritedMemoryCallABIV3: true, CanonicalReleaseLowering: true,
			})
			if err != nil {
				t.Fatal(err)
			}
			copyFunction := findIRFuncByName(t, program.Funcs, "copy")
			object, err := linux_x64.CodegenObjectLinuxX64([]ir.IRFunc{copyFunction})
			if err != nil {
				t.Fatal(err)
			}
			world := &module.World{InterfaceModules: map[string]bool{"": true},
				ByModule: map[string]*frontend.FileAST{"": {
					Funcs: []*frontend.FuncDecl{{Name: "copy", Public: true}},
				}}}
			validate := func() error {
				return buildlink.ValidateInterfaceImplementationSymbolsWithOptions(
					world, checked, "", object, "copy.tobj",
					buildlink.InterfaceValidationOptions{InheritedMemoryCallABIV3: true},
				)
			}
			if err := validate(); err != nil {
				t.Fatalf("source V3 object rejected: %v", err)
			}
			original := object.Symbols[0]
			object.Symbols[0].ParamSlots--
			if err := validate(); err == nil || !strings.Contains(err.Error(), "signature mismatch") {
				t.Fatalf("accepted missing physical lane: %v", err)
			}
			object.Symbols[0] = original
			object.Symbols[0].CallABIDigest[0] ^= 1
			if err := validate(); err == nil || !strings.Contains(err.Error(), "call ABI digest") {
				t.Fatalf("accepted changed V3 digest: %v", err)
			}
		})
	}
}
