package lower

import (
	"fmt"
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/memorypipeline"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/semantics"
)

func globalOwnedImageStringLowerSourceV12(mode string) string {
	replace := `func replace() -> Int uses alloc, mem:
    storage = fresh()
    return storage.len - 11
`
	mainBody := "    return replace()\n"
	if mode == "direct" {
		replace = ""
		mainBody = "    storage = fresh()\n    return storage.len - 11\n"
	}
	forward := ""
	if mode == "forward" {
		forward = `func forward() -> Int uses alloc, mem:
    return replace()
`
		mainBody = "    return forward()\n"
	}
	return fmt.Sprintf(`var storage: String = "image"
func fresh() -> String uses alloc, mem:
    return "replacement".copy()
%s%sfunc main() -> Int uses alloc, mem:
%s`, replace, forward, mainBody)
}

func globalOwnedImageStringLowerIRV12(
	t *testing.T, mode string,
) (*canonicalReleaseFunction, ir.IRFunc) {
	t.Helper()
	return globalOwnedImageStringLowerSourceIRV12(
		t, globalOwnedImageStringLowerSourceV12(mode),
	)
}

func globalOwnedImageStringLowerSourceIRV12(
	t *testing.T, source string,
) (*canonicalReleaseFunction, ir.IRFunc) {
	t.Helper()
	file, err := frontend.ParseFile(
		[]byte(source), "global-image-string-v12.tetra",
	)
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
	state, err := memorypipeline.Build(checked, memorypipeline.Options{Target: "linux-x64"})
	if err != nil {
		t.Fatal(err)
	}
	schedule, err := buildCanonicalReleaseProgram(checked, state.PLIR, state.Plan)
	if err != nil {
		t.Fatal(err)
	}
	result, err := lowerWithVerifiedPlan(checked, state.Plan, Options{
		Target: "linux-x64", CanonicalReleaseLowering: true, PhysicalOwnerTokenABI: true,
	}, schedule)
	if err != nil {
		t.Fatal(err)
	}
	for _, fn := range result.Program.Funcs {
		if fn.Name == "main" || fn.Name == file.Module+".main" {
			return schedule.functions[fn.Name], fn
		}
	}
	t.Fatal("entry function was not lowered")
	return nil, ir.IRFunc{}
}

func TestGlobalOwnedImageStringLiteralReplacementV12(t *testing.T) {
	proof, fn := globalOwnedImageStringLowerSourceIRV12(
		t, globalOwnedImageStringLiteralReplacementLowerSourceV12(),
	)
	if err := proof.validateIR(fn); err != nil {
		t.Fatal(err)
	}
}

func globalOwnedImageStringLiteralReplacementLowerSourceV12() string {
	return `
val greeting: String = "hello"
var title: String = "hi"
const base: Int = 34

func main() -> Int:
    title = "world"
    if greeting.len + title.len + base + 3 == 47:
        return 0
    return 1
`
}

func globalOwnedImageStringProduceIndexV12(
	t *testing.T, proof *canonicalReleaseFunction, fn ir.IRFunc,
) int {
	t.Helper()
	for index, instr := range fn.Instrs {
		if _, found := proof.globalOwnedImageStringsV12[instr.ReleaseProducePlan.ActionID]; found {
			return index
		}
	}
	t.Fatal("lowered entry has no image String zero-token produce")
	return -1
}

func globalOwnedImageStringReplacementProduceIndexV12(
	t *testing.T, proof *canonicalReleaseFunction, fn ir.IRFunc,
) int {
	t.Helper()
	for index, instr := range fn.Instrs {
		site, found := proof.globalOwnedImageStringsV12[instr.ReleaseProducePlan.ActionID]
		if found && site.replacement {
			return index
		}
	}
	t.Fatal("lowered entry has no image String replacement produce")
	return -1
}

func globalOwnedImageStringDropIndexV12(
	t *testing.T, proof *canonicalReleaseFunction, fn ir.IRFunc,
) (int, int) {
	t.Helper()
	for index, instr := range fn.Instrs {
		if instr.Kind != ir.IRDropOwned || instr.ReleasePlan.PlanID == "" {
			continue
		}
		binding, found := proof.bindings[instr.ReleasePlan.BindingID]
		if !found || !proof.globalOwnedImageRootsV12[binding.localName] ||
			!proof.globalOwnedImageStringDropAtV12(fn, index, binding, instr.ReleasePlan) {
			continue
		}
		guard := index - 5
		if strings.HasPrefix(instr.ReleasePlan.ActionID, "cleanup:") {
			guard = index - 3
		}
		return index, guard
	}
	t.Fatal("lowered entry has no image String guarded drop")
	return -1, -1
}

func TestGlobalOwnedImageStringV12Lowering(t *testing.T) {
	for _, mode := range []string{"direct", "callee", "forward"} {
		t.Run(mode, func(t *testing.T) {
			proof, fn := globalOwnedImageStringLowerIRV12(t, mode)
			if err := proof.validateIR(fn); err != nil {
				t.Fatal(err)
			}
			globalOwnedImageStringDropIndexV12(t, proof, fn)
			index := globalOwnedImageStringProduceIndexV12(t, proof, fn)
			if index < 4 || fn.Instrs[index-4].Kind != ir.IRStrLit ||
				string(fn.Instrs[index-4].Str) != "image" ||
				fn.Instrs[index-1].Kind != ir.IRConstI32 || fn.Instrs[index-1].Imm != 0 {
				t.Fatalf("image root physical prefix = %#v", fn.Instrs[index-4:index+1])
			}
		})
	}
}

func TestGlobalOwnedImageStringV12DropGuardMutations(t *testing.T) {
	for _, mutation := range []string{"load", "branch", "label", "token"} {
		t.Run(mutation, func(t *testing.T) {
			proof, fn := globalOwnedImageStringLowerIRV12(t, "forward")
			fn.Instrs = append([]ir.IRInstr(nil), fn.Instrs...)
			drop, guard := globalOwnedImageStringDropIndexV12(t, proof, fn)
			switch mutation {
			case "load":
				fn.Instrs[guard].Local++
			case "branch":
				fn.Instrs[guard+1].Label++
			case "label":
				fn.Instrs[drop+2].Label++
			case "token":
				fn.Instrs[drop].OwnerTokenLocal++
			}
			if err := proof.validateIR(fn); err == nil {
				t.Fatal("mutated image root release guard was accepted")
			}
		})
	}
}

func TestGlobalOwnedImageStringV12LoweringMutations(t *testing.T) {
	for _, mutation := range []string{
		"literal", "literal_token", "token_zero", "token_store", "produce_ref",
	} {
		t.Run(mutation, func(t *testing.T) {
			proof, fn := globalOwnedImageStringLowerIRV12(t, "forward")
			fn.Instrs = append([]ir.IRInstr(nil), fn.Instrs...)
			index := globalOwnedImageStringProduceIndexV12(t, proof, fn)
			switch mutation {
			case "literal":
				fn.Instrs[index-4].Str = []byte("heap")
			case "literal_token":
				fn.Instrs[index-4].HasOwnerToken = true
			case "token_zero":
				fn.Instrs[index-1].Imm = 1
			case "token_store":
				fn.Instrs[index].Local++
			case "produce_ref":
				fn.Instrs[index].ReleaseProducePlan.ActionID = "forged"
			}
			if err := proof.validateIR(fn); err == nil {
				t.Fatal("mutated image root physical form was accepted")
			}
		})
	}
}

func TestGlobalOwnedImageStringLiteralReplacementV12LoweringMutations(t *testing.T) {
	for _, mutation := range []string{
		"literal", "token_load", "branch", "old_pointer", "drop", "zero",
		"token_store", "high_store", "produce_ref",
	} {
		t.Run(mutation, func(t *testing.T) {
			proof, fn := globalOwnedImageStringLowerSourceIRV12(
				t, globalOwnedImageStringLiteralReplacementLowerSourceV12(),
			)
			fn.Instrs = append([]ir.IRInstr(nil), fn.Instrs...)
			index := globalOwnedImageStringReplacementProduceIndexV12(t, proof, fn)
			switch mutation {
			case "literal":
				fn.Instrs[index-10].Str = []byte("forged")
			case "token_load":
				fn.Instrs[index-9].Local++
			case "branch":
				fn.Instrs[index-8].Label++
			case "old_pointer":
				fn.Instrs[index-7].Local++
			case "drop":
				fn.Instrs[index-4].OwnerTokenLocal++
			case "zero":
				fn.Instrs[index-1].Imm = 1
			case "token_store":
				fn.Instrs[index].Local++
			case "high_store":
				fn.Instrs[index+1].Local++
			case "produce_ref":
				fn.Instrs[index].ReleaseProducePlan.ActionID = "forged"
			}
			if err := proof.validateIR(fn); err == nil {
				t.Fatal("mutated image replacement physical form was accepted")
			}
		})
	}
}
