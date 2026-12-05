package memory_test

import (
	"fmt"
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/lower"
	"tetra_language/compiler/internal/memorypipeline"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/semantics"
)

func TestIslandTryOverwriteLowerV2(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, refusal string
		tokens        bool
	}{
		{"physical-lane", "", true},
		{"nonphysical-lane-stays-closed", "produce local mismatch", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			file,
				err := frontend.ParseFile([]byte(islandTryOverwriteSourceV2("64", "64", false)), "try.tetra")
			if err != nil {
				t.Fatal(err)
			}
			checked, err := semantics.CheckWorldOpt(&module.World{
				EntryModule: file.Module, Files: []*frontend.FileAST{file},
				ByModule: map[string]*frontend.FileAST{file.Module: file},
			}, semantics.CheckOptions{RequireMain: true, CanonicalAggregateReleaseV1: true,
				ExplicitMemoryRuntimeV2: true})
			if err != nil {
				t.Fatal(err)
			}
			state, err := memorypipeline.Build(checked, memorypipeline.Options{Target: "linux-x64"})
			if err != nil {
				t.Fatal(err)
			}
			result, err := lower.LowerPlannedProgram(checked, state.Plan, lower.Options{
				Target: "linux-x64", CanonicalReleaseLowering: true,
				PhysicalOwnerTokenABI: tc.tokens, AllowIsolatedLegacyIslandLowering: true,
			})
			if tc.refusal != "" {
				if err == nil || !strings.Contains(err.Error(), tc.refusal) {
					t.Fatalf("nonphysical lane error=%v, want %q", err, tc.refusal)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if err := lower.VerifyProgram(result.Program); err != nil {
				t.Fatal(err)
			}
			calls, matched := 0, false
			for _, fn := range result.Program.Funcs {
				if fn.Name != "run" {
					continue
				}
				matched = true
				for index, instr := range fn.Instrs {
					if instr.Kind != ir.IRCall || instr.Name != "initial" && instr.Name != "make" {
						continue
					}
					calls++
					if len(instr.IslandResultPlansV2) != 1 ||
						instr.IslandResultPlansV2[0].StatusSlot != instr.RetSlots-1 ||
						instr.IslandResultPlansV2[0].StatusSlot <= 0 {
						t.Fatal("throwing Island call lacks its exact outcome slot")
					}
					for _, tc := range []struct {
						name string
						edit func(*ir.IRIslandResultPlanV2)
					}{
						{"wrong-status",
							func(plan *ir.IRIslandResultPlanV2) { plan.StatusSlot = instr.RetSlots + 1 }},
						{"status-as-owner", func(plan *ir.IRIslandResultPlanV2) { plan.Slot = plan.StatusSlot }},
					} {
						t.Run(instr.Name+"/"+tc.name, func(t *testing.T) {
							bad := fn
							bad.Instrs = append([]ir.IRInstr(nil), fn.Instrs...)
							bad.
								Instrs[index].IslandResultPlansV2 = ir.CloneIslandResultPlansV2(instr.IslandResultPlansV2)
							tc.edit(&bad.Instrs[index].IslandResultPlansV2[0])
							if err := lower.VerifyFunc(bad); err == nil {
								t.Fatal("forged throwing Island result slot was admitted")
							}
						})
					}
				}
			}
			if !matched || calls != 2 {
				t.Fatalf("throwing Island calls=%d, want two", calls)
			}
		})
	}
}

func islandTryOverwriteSourceV2(initial, replacement string, throwOnly bool) string {
	step := `    let a: Int = catch run(false):
        case Failure.bad:
            9
    let b: Int = catch run(true):
        case Failure.bad:
            0
    return a + b
`
	if throwOnly {
		step = `    return catch run(true):
        case Failure.bad:
            0
`
	}
	return `enum Failure:
    case bad
func initial() -> island throws Failure
uses alloc, islands, mem:
    unsafe:
        return core.island_new(` + initial + `)
func make(fail: Bool) -> island throws Failure
uses alloc, islands, mem:
    if fail:
        throw Failure.bad
    unsafe:
        return core.island_new(` + replacement + `)
func run(fail: Bool) -> Int throws Failure
uses alloc, islands, mem:
    var owner: island = try initial()
    owner = try make(fail)
    return 0
func step() -> Int
uses alloc, islands, mem:
` + step + `func main() -> Int
uses alloc, islands, mem:
    var index: Int = 0
    while index < 6:
        if step() != 0:
            return 1
        index = index + 1
    return 0
`
}

func TestIslandTryReplacementViewCheckV2(t *testing.T) {
	t.Parallel()
	for _, stale := range []bool{false, true} {
		t.Run(fmt.Sprintf("stale_%t", stale), func(t *testing.T) {
			source := `enum Failure:
    case bad
func make(value: Int, fail: Bool) -> island throws Failure
uses alloc, islands, mem:
    if fail:
        throw Failure.bad
    unsafe:
        return core.island_new(64)
func run(fail: Bool) -> Int throws Failure
uses alloc, islands, mem:
    var owner: island = try make(0, false)
    unsafe:
        var bytes: []u8 = core.island_make_u8(owner, 1)
        bytes[0] = 7
        owner = try make(bytes[0], fail)
        return 0
func main() -> Int
uses alloc, islands, mem:
    return catch run(false):
        case Failure.bad:
            0
`
			if stale {
				source =
					strings.Replace(source, "        return 0\nfunc main", "        return bytes[0]\nfunc main", 1)
			}
			for _, explicit := range []bool{false, true} {
				t.Run(fmt.Sprintf("explicit_%t", explicit), func(t *testing.T) {
					err := checkIslandReplacementSourceV2(t, source, explicit)
					if !explicit || !stale {
						if err != nil {
							t.Fatal(err)
						}
						return
					}
					if err == nil || !strings.Contains(err.Error(), "borrowed Island view") ||
						!strings.Contains(err.Error(), "owner replacement at") {
						t.Fatalf("missing precise try replacement refusal: %v", err)
					}
				})
			}
		})
	}
}

func TestIslandTryOverwriteProofV2(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, remove string }{
		{"complete", ""}, {"missing-error-owner", "try_error@"}, {"missing-success-owner", "return@"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			file,
				err := frontend.ParseFile([]byte(islandTryOverwriteSourceV2("64", "64", false)), "try.tetra")
			if err != nil {
				t.Fatal(err)
			}
			checked, err := semantics.CheckWorldOpt(&module.World{
				EntryModule: file.Module, Files: []*frontend.FileAST{file},
				ByModule: map[string]*frontend.FileAST{file.Module: file},
			}, semantics.CheckOptions{RequireMain: true, CanonicalAggregateReleaseV1: true,
				ExplicitMemoryRuntimeV2: true})
			if err != nil {
				t.Fatal(err)
			}
			program, err := plir.FromCheckedProgram(checked)
			if err != nil {
				t.Fatal(err)
			}
			if err := plir.VerifyProgram(program); err != nil {
				for _, fn := range program.Funcs {
					if fn.Name == "run" {
						for _, op := range fn.Ops {
							t.Logf("%s %s %s uses=%v", op.ID, op.Block, op.Kind, op.ReleaseUses)
						}
						t.Logf("cleanup=%+v", fn.CleanupPlan)
					}
				}
				t.Fatal(err)
			}
			if tc.remove == "" {
				return
			}
			removed := 0
			for index := range program.Funcs {
				fn := &program.Funcs[index]
				if fn.Name != "run" {
					continue
				}
				var kept []plir.CleanupAction
				for _, action := range fn.CleanupPlan {
					if strings.HasPrefix(action.Source, tc.remove) {
						removed++
						continue
					}
					action.Order = len(kept)
					kept = append(kept, action)
				}
				fn.CleanupPlan = kept
				fn.CleanupDigest, err = plir.CleanupPlanDigest(kept)
				if err != nil {
					t.Fatal(err)
				}
			}
			if removed != 1 {
				t.Fatalf("removed %d cleanup rows, want one", removed)
			}
			if err := plir.VerifyProgram(program); err == nil {
				t.Fatal("missing Island owner terminal was admitted")
			}
		})
	}
}

func TestIslandTryOverwriteNativeV2(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, initial, replacement string
		throwOnly                  bool
	}{
		{"large-new", "64", "1500000000", false},
		{"large-old", "1500000000", "64", false},
		{"throw-keeps-large-old", "1500000000", "64", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, debug := range []bool{false, true} {
				for _, optimize := range []bool{false, true} {
					t.Run(fmt.Sprintf("debug_%t/optimize_%t", debug, optimize), func(t *testing.T) {
						runIslandOwnerMemoryNativeV2(t,
							islandTryOverwriteSourceV2(tc.initial, tc.replacement, tc.throwOnly), true, debug, optimize)
					})
				}
			}
		})
	}
}
