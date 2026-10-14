package lower

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/memorypipeline"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/semantics"
)

const islandBorrowFieldOriginSourceV10 = `struct Box:
    marker: Int
    value: island
func view(box: borrow Box) -> borrow []u8
uses alloc, islands, mem:
    unsafe:
        return core.island_make_u8(box.value, 2)
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let owner: island = core.island_new(64)
        let box: Box = Box(marker: 7, value: owner)
        let bytes: []u8 = view(box)
        let result: Int = bytes[0]
        drop(box.value)
        return result
`

func TestIslandAliasOriginV10PhysicalMutations(t *testing.T) {
	for _, mutation := range []string{
		"valid", "default", "unknown-callee", "wrong-call-source", "wrong-call-abi",
		"wrong-logical-abi", "wrong-argument-count", "wrong-result-count",
		"wrong-memory-predicate", "wrong-copy", "forged-load", "local-address",
		"callee-no-borrow", "callee-no-policy", "callee-wrong-owner-summary",
	} {
		t.Run(mutation, func(t *testing.T) {
			file, err := frontend.ParseFile([]byte(islandBorrowFieldOriginSourceV10), "origin.tetra")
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
			state, err := memorypipeline.Build(checked, memorypipeline.Options{})
			if err != nil {
				t.Fatal(err)
			}
			proof := canonicalReleaseScheduleForTest(t, checked, state)
			result, err := lowerWithVerifiedPlan(checked, state.Plan,
				memoryRuntimeV2LowerOptions(), proof)
			if err != nil {
				t.Fatal(err)
			}
			fn := findIRFuncByName(t, result.Program.Funcs, "main")
			call, drop := firstInstrKindIndex(fn, ir.IRCall), firstInstrKindIndex(fn, ir.IRDropOwned)
			if call < 0 || drop <= call || fn.Instrs[call].Name != "view" {
				t.Fatal("fixture has no view call followed by an Island drop")
			}
			p := proof.function("main")
			binding, _, found := p.bindingForRef(fn.Instrs[drop].ReleasePlan)
			if !found || canonicalIslandInputLocalV2(fn, drop, binding.local) {
				t.Fatal("fixture does not require the new exact call-origin branch")
			}
			switch mutation {
			case "default":
				fn.ExplicitMemoryRuntimeV2 = false
			case "unknown-callee":
				fn.Instrs[call].Name = "other"
			case "wrong-call-source":
				fn.Instrs[call].Pos.Line++
			case "wrong-call-abi":
				fn.Instrs[call].CallABIDigest += "wrong"
			case "wrong-logical-abi":
				fn.Instrs[call].LogicalCallABIDigest += "wrong"
			case "wrong-argument-count":
				fn.Instrs[call].ArgSlots++
			case "wrong-result-count":
				fn.Instrs[call].RetSlots++
			case "wrong-memory-predicate":
				fn.Instrs[call].RequiresMemDomain = false
			case "wrong-copy":
				for index := 1; index < call; index++ {
					if fn.Instrs[index].Kind == ir.IRStoreLocal &&
						fn.Instrs[index].Local == fn.Instrs[drop-1].Local {
						fn.Instrs[index-1] = ir.IRInstr{Kind: ir.IRConstI64, Imm64: 1 << 16}
					}
				}
			case "forged-load":
				fn.Instrs[drop-1] = ir.IRInstr{Kind: ir.IRConstI64, Imm64: 1 << 16}
			case "local-address":
				fn.Instrs[call-1].Kind = ir.IRLocalAddr
			case "callee-no-borrow":
				sig := checked.FuncSigs["view"]
				sig.ParamOwnership = []string{""}
				checked.FuncSigs["view"] = sig
			case "callee-no-policy":
				for index := range checked.Funcs {
					if checked.Funcs[index].Name == "view" {
						checked.Funcs[index].ExplicitMemoryRuntimeV2 = false
					}
				}
			case "callee-wrong-owner-summary":
				checked.FuncSigs["view"].ReturnOwnerSummary[""] = []semantics.ResourceProvenance{
					{ParamIndex: 0, ParamPath: "marker"},
				}
			}
			got := p.islandAliasInputLocalV10(fn, drop, binding.local)
			if got != (mutation == "valid") {
				t.Fatalf("call origin=%t for mutation %s", got, mutation)
			}
			err = p.validateIR(fn)
			if mutation == "valid" {
				if err != nil {
					t.Fatal(err)
				}
			} else if err == nil || !strings.Contains(err.Error(), "drop local mismatch") {
				t.Fatalf("mutated call-origin release=%v, want fail-closed drop mismatch", err)
			}
		})
	}
}

func TestIslandAliasIdentityV10PhysicalCopies(t *testing.T) {
	for _, aggregate := range []bool{false, true} {
		t.Run(map[bool]string{false: "bare", true: "struct"}[aggregate], func(t *testing.T) {
			source := `func alias(owner: island) -> island:
    return owner
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let owner: island = core.island_new(64)
        let returned: island = alias(owner)
        drop(returned)
        return 0
`
			if aggregate {
				source = `struct Box:
    value: island
func alias(owner: Box) -> Box:
    return owner
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let owner: island = core.island_new(64)
        let box: Box = Box(value: owner)
        let returned: Box = alias(box)
        drop(returned.value)
        return 0
`
			}
			file, err := frontend.ParseFile([]byte(source), "identity.tetra")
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
			t.Logf("identity signature: %+v", checked.FuncSigs["alias"])
			state, err := memorypipeline.Build(checked, memorypipeline.Options{})
			if err != nil {
				t.Fatal(err)
			}
			proof := canonicalReleaseScheduleForTest(t, checked, state)
			result, err := lowerWithVerifiedPlan(checked, state.Plan,
				memoryRuntimeV2LowerOptions(), proof)
			if err != nil {
				t.Fatal(err)
			}
			fn := findIRFuncByName(t, result.Program.Funcs, "main")
			p := proof.function("main")
			for _, instr := range fn.Instrs {
				if instr.Kind == ir.IRCall {
					identity, proved := p.islandValueOnlyCallV10(instr)
					if !identity || !proved {
						t.Fatalf("exact identity call lost its source/physical proof: %+v", instr)
					}
				}
			}
		})
	}
}
