package islandv2

import (
	"fmt"
	"strings"
	"testing"

	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/runtimeabi"
)

func TestIslandRejectsSourcePrivateImports(t *testing.T) {
	names := []string{runtimeabi.MemoryRuntimeIslandBackingOpenV1Symbol,
		runtimeabi.MemoryRuntimeIslandBackingCloseV1Symbol,
		runtimeabi.MemoryRuntimeIslandOwnerBindV1Symbol}
	for _, contract := range runtimeabi.MemoryRuntimeIslandConsumerSymbolContractsV2() {
		names = append(names, contract.Name)
	}
	for _, name := range names {
		for _, mode := range []string{"call", "address", "definition", "export"} {
			t.Run(fmt.Sprintf("%s/%s", name, mode), func(t *testing.T) {
				fn := ir.IRFunc{Name: "main", ReturnSlots: 1}
				switch mode {
				case "call":
					fn.Instrs = []ir.IRInstr{{Kind: ir.IRCall, Name: name}}
				case "address":
					fn.Instrs = []ir.IRInstr{{Kind: ir.IRSymAddr, Name: name}}
				case "definition":
					fn.Name = name
				case "export":
					fn.ExportName = name
				}
				err := ValidateCodegenTarget("linux-x64", []ir.IRFunc{fn})
				if err == nil || !strings.Contains(err.Error(), "compiler-private Island symbol") {
					t.Fatalf("ordinary IR gained a private Island entry: %v", err)
				}
			})
		}
	}
}
