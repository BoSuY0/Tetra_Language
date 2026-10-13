package semantics

import (
	"fmt"
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/runtimeabi"
)

func TestIslandSourceRejectsCapabilityComparison(t *testing.T) {
	for _, operator := range []string{"==", "!="} {
		t.Run(operator, func(t *testing.T) {
			source := fmt.Sprintf(`
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let owner: island = core.island_new(16)
        let observed: bool = owner %s owner
        drop(owner)
        return 0
`, operator)
			parsed, err := frontend.Parse([]byte(source))
			if err != nil {
				t.Fatal(err)
			}
			if _, err := Check(parsed); err == nil || !strings.Contains(err.Error(), "cannot compare") {
				t.Fatalf("capability comparison = %v, want an opaque-value rejection", err)
			}
		})
	}
}

func TestIslandSourceRejectsPrivateRuntimeDeclarations(t *testing.T) {
	names := []string{runtimeabi.MemoryRuntimeIslandBackingOpenV1Symbol,
		runtimeabi.MemoryRuntimeIslandBackingCloseV1Symbol,
		runtimeabi.MemoryRuntimeIslandOwnerBindV1Symbol}
	for _, contract := range runtimeabi.MemoryRuntimeIslandConsumerSymbolContractsV2() {
		names = append(names, contract.Name)
	}
	interfaceSource := mustT09InterfaceFixtureWithContracts(t, []byte(
		"module __rt.impostor\npub func alias() -> Int:\n    return 0\n"), "impostor.tetra")
	for _, name := range names {
		for _, exported := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/export-%t", name, exported), func(t *testing.T) {
				declaration := "func " + name + "() -> Int:\n    return 0\n"
				if exported {
					declaration = "@export(\"" + name + "\")\nfunc alias() -> Int:\n    return 0\n"
				}
				parsed, err := frontend.Parse([]byte(declaration))
				if err != nil {
					t.Fatal(err)
				}
				// A module spelling is not private-runtime authority.
				file := &frontend.FileAST{Module: "__rt.impostor", Funcs: parsed.Funcs,
					Src: interfaceSource}
				world := &module.World{EntryModule: file.Module, Files: []*frontend.FileAST{file},
					ByModule: map[string]*frontend.FileAST{file.Module: file}}
				for _, imported := range []bool{false, true} {
					world.InterfaceModules = map[string]bool{file.Module: imported}
					_, err = CheckWorldOpt(world, CheckOptions{})
					if err == nil || !strings.Contains(err.Error(), "compiler-private Island symbol") {
						t.Fatalf("source declaration of %s (interface=%t) = %v", name, imported, err)
					}
				}
			})
		}
	}
}
