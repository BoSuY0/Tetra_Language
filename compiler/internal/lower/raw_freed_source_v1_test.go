package lower

import (
	"fmt"
	"runtime"
	"strings"
	"testing"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/ir"
)

const rawFreedSourceV1 = `
func exercise() -> Int:
    let result = raw.FreeResult.freed
    drop(result)
    return 0
func main() -> Int:
    return 0
`

func TestRawFreedSourceV1(t *testing.T) {
	for _, explicit := range []bool{false, true} {
		source := rawFreedSourceV1
		if !explicit {
			source = strings.Replace(source, "    drop(result)\n", "", 1)
		}
		result := lowerRawAllocationTextV1(t, source)
		fn := findIRFuncByName(t, result.Program.Funcs, "exercise")
		births := 0
		for _, instr := range fn.Instrs {
			if instr.Kind == ir.IRConstU64 && instr.ReleasePlan.PlanID != "" {
				births++
			}
		}
		if births != 1 {
			t.Fatalf("inactive wrapper publication count: %d", births)
		}
		if fn.UsesInheritedMemoryBindingV3 || fn.ParamSlots != 0 {
			t.Fatal("inactive construction introduced an unnecessary memory binding")
		}
		for _, instr := range fn.Instrs {
			if instr.Kind == ir.IRRawDropV1 || instr.Kind == ir.IRCall {
				t.Fatal("inactive wrapper cleanup must not invoke a runtime provider")
			}
		}
		if runtime.GOOS == "linux" && runtime.GOARCH == "amd64" {
			p := rawNativeProbeV1{fn: ir.IRFunc{Name: "main", ReturnSlots: 1}}
			for i := 0; i < 2; i++ {
				p.call("exercise", 0, 1)
				p.equal(0)
			}
			main := p.result()
			for _, optimized := range []bool{false, true} {
				assertNativeAggregateResultV1(t, []ir.IRFunc{main, fn},
					x64.CodegenOptions{ReleaseOptimize: optimized}, 1)
			}
		}
	}
}

func TestRawFreedSourceRejectsForgedZeroRecordsV1(t *testing.T) {
	for _, phase := range []string{"birth", "cleanup"} {
		for word := 0; word < 7; word++ {
			t.Run(fmt.Sprintf("%s/%d", phase, word), func(t *testing.T) {
				result := lowerRawAllocationTextV1(t, rawFreedSourceV1)
				fn := findIRFuncByName(t, result.Program.Funcs, "exercise")
				f := result.releaseVerifier.function("exercise")
				found := false
				for i, instr := range fn.Instrs {
					if phase == "birth" && instr.ReleasePlan.Role == "produce" {
						fn.Instrs[i-6+word].ImmU64 = 1
						found = true
					} else if phase == "cleanup" && instr.ReleasePlan.Role == "drop" {
						fn.Instrs[i-13+word*2].ImmU64 = 1
						found = true
					}
				}
				if !found || f.validateIR(fn) == nil {
					t.Fatal("nonzero inactive authority word escaped verification")
				}
			})
		}
	}
}

func TestRawFreedSourceRetainsCFGProofV1(t *testing.T) {
	for _, mutation := range []string{"birth-store", "clear-store", "missing-birth", "missing-drop",
		"read-after-drop", "cleanup-after-return"} {
		t.Run(mutation, func(t *testing.T) {
			result := lowerRawAllocationTextV1(t, rawFreedSourceV1)
			fn := findIRFuncByName(t, result.Program.Funcs, "exercise")
			f := result.releaseVerifier.function("exercise")
			birth, drop := -1, -1
			for i, instr := range fn.Instrs {
				if instr.ReleasePlan.Role == "produce" {
					birth = i
				} else if instr.ReleasePlan.Role == "drop" {
					drop = i
				}
			}
			if birth < 0 || drop < 0 {
				t.Fatal("missing inactive lifecycle")
			}
			switch mutation {
			case "birth-store":
				fn.Instrs[birth+1].Local++
			case "clear-store":
				fn.Instrs[drop].Local++
			case "missing-birth":
				fn.Instrs[birth].ReleasePlan = ir.IRReleasePlanRefV1{}
			case "missing-drop":
				fn.Instrs[drop].ReleasePlan = ir.IRReleasePlanRefV1{}
			case "read-after-drop":
				at := drop + 1
				read := ir.IRInstr{Kind: ir.IRLoadLocal, Local: fn.Instrs[drop].Local}
				fn.Instrs = append(fn.Instrs[:at], append([]ir.IRInstr{read}, fn.Instrs[at:]...)...)
			case "cleanup-after-return":
				cleanup := append([]ir.IRInstr(nil), fn.Instrs[drop-13:drop+1]...)
				fn.Instrs = append(fn.Instrs[:drop-13], fn.Instrs[drop+1:]...)
				fn.Instrs = append(fn.Instrs, cleanup...)
			}
			if f.validateIR(fn) == nil {
				t.Fatal("forged inactive wrapper lifetime escaped verification")
			}
		})
	}
}
