package plir

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/semantics"
)

const globalForwardedTypedV10 = `module app.main
var storage: []i32 = fresh(8)
func fresh(size: Int) -> []i32 uses alloc, mem:
    return core.make_i32(size)
func replace(size: Int) -> Int uses alloc, mem:
    storage = fresh(size)
    return storage.len - size
func forward(size: Int) -> Int uses alloc, mem:
    return replace(size)
func main() -> Int uses alloc, mem:
    return forward(9)
`

func checkedGlobalWritebackV10(t *testing.T, source string) *semantics.CheckedProgram {
	t.Helper()
	file, err := frontend.ParseFile([]byte(source), "global-writeback-v10.tetra")
	if err != nil {
		t.Fatal(err)
	}
	world := &module.World{EntryModule: file.Module, Files: []*frontend.FileAST{file},
		ByModule: map[string]*frontend.FileAST{file.Module: file}}
	checked, err := semantics.CheckWorldOpt(world, semantics.CheckOptions{
		RequireMain: true, CanonicalAggregateReleaseV1: true, ExplicitMemoryRuntimeV2: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	return checked
}

func TestGlobalOwnedWritebackV10PLIR(t *testing.T) {
	for _, element := range []string{"u8", "u16", "i32", "bool"} {
		t.Run(element, func(t *testing.T) {
			source := strings.ReplaceAll(globalForwardedTypedV10, "i32", element)
			checked := checkedGlobalWritebackV10(t, source)
			program, err := FromCheckedProgram(checked)
			if err != nil {
				t.Fatal(err)
			}
			if err := VerifyProgram(program); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestGlobalOwnedWritebackV10PLIRGuards(t *testing.T) {
	for _, row := range []struct{ name, function string }{
		{"caller_roots", "app.main.main"},
		{"forward_roots", "app.main.forward"},
		{"writeback_fact", "app.main.replace"},
	} {
		t.Run(row.name, func(t *testing.T) {
			checked := checkedGlobalWritebackV10(t, globalForwardedTypedV10)
			for index := range checked.Funcs {
				fn := &checked.Funcs[index]
				if fn.Name != row.function {
					continue
				}
				if row.name == "writeback_fact" {
					fn.GlobalOwnedWritebacksV10 = nil
				} else {
					fn.GlobalOwnedRootsV10 = nil
				}
			}
			if _, err := FromCheckedProgram(checked); err == nil {
				t.Fatal("missing process-root fact acquired writeback authority")
			} else {
				t.Log(err)
			}
		})
	}
}
