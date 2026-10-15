package plir

import (
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/semantics"
)

func TestHeapSumMixedStorageProofV10c(t *testing.T) {
	for _, mutation := range []string{
		"unchanged", "wrong_root", "missing_binding", "wrong_descriptor", "default_lane",
	} {
		t.Run(mutation, func(t *testing.T) {
			file, err := frontend.ParseFile([]byte(`enum Mixed:
    case pair(String, []u8)
    case empty
func main() -> Int uses alloc, mem:
    let value: Mixed = Mixed.pair("hello".copy(), core.make_u8(8))
    match value:
    case Mixed.pair(text, bytes):
        return text.len + bytes.len - 13
    case Mixed.empty:
        return 1
`), "mixed-frame.tetra")
			if err != nil {
				t.Fatal(err)
			}
			checked, err := semantics.CheckWorldOpt(&module.World{
				EntryModule: file.Module, Files: []*frontend.FileAST{file},
				ByModule: map[string]*frontend.FileAST{file.Module: file},
			}, semantics.CheckOptions{
				RequireMain: true, CanonicalAggregateReleaseV1: true, ExplicitMemoryRuntimeV2: true,
			})
			if err != nil {
				t.Fatal(err)
			}
			program, err := FromCheckedProgram(checked)
			if err != nil {
				t.Fatal(err)
			}
			if err := VerifyProgram(program); err != nil {
				t.Fatal(err)
			}
			var fn Function
			for _, candidate := range program.Funcs {
				if candidate.Name == "main" {
					fn = candidate
				}
			}
			var assembly Operation
			var value string
			bindingIndex := -1
			for _, op := range fn.Ops {
				for i, binding := range fn.ReleaseBindings {
					if heapSumStorageAssemblyUseV10c(fn, op, binding.ValueID, binding.TypeName) {
						assembly, value, bindingIndex = op, binding.ValueID, i
					}
				}
			}
			if bindingIndex < 0 {
				t.Fatal("source did not prove mixed slice field storage")
			}
			switch mutation {
			case "wrong_root":
				assembly.Outputs = []string{"other"}
			case "missing_binding":
				fn.ReleaseBindings = append(fn.ReleaseBindings[:bindingIndex:bindingIndex],
					fn.ReleaseBindings[bindingIndex+1:]...)
			case "wrong_descriptor":
				fn.ReleaseBindings[bindingIndex].DescriptorID = "release:unproved"
			case "default_lane":
				fn.ExplicitMemoryRuntimeV2 = false
			}
			proved := heapSumStorageAssemblyUseV10c(fn, assembly, value, "[]u8")
			if proved != (mutation == "unchanged") {
				t.Fatalf("mixed storage proof = %v", proved)
			}
		})
	}
}
