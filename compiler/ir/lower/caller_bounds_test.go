package lower

import (
	"strings"
	"testing"

	"tetra_language/compiler/frontend/module"
	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/memorypipeline"
	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/sema/semantics"
)

func TestIncrementalLoweringRefreshesCallerBoundsProofs(t *testing.T) {
	const source = `
module reader

func count(samples: []i32, limit: Int) -> Int uses mem:
    var index: Int = 0
    var result: Int = 0
    while index < limit:
        result = result + samples[index]
        index = index + 1
    return result

func pixel(data: []u8, offset: Int) -> Int uses mem:
    return data[offset]

pub func main() -> Int uses alloc, mem:
    let length: Int = 8
    var samples = core.make_i32(LEN)
    var data = core.make_u8(8)
    return count(samples, length) + pixel(data, OFFSET)
`
	var previous *ProgramResult
	for _, tc := range []struct {
		name, length, offset string
		wantProof            bool
	}{
		{"initial", "length", "1", true},
		{"no proof", "1", "8", false},
		{"proof restored", "length", "2", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := strings.NewReplacer("LEN", tc.length, "OFFSET", tc.offset).Replace(source)
			file, err := frontend.ParseFile([]byte(src), "reader.tetra")
			if err != nil {
				t.Fatal(err)
			}
			world := &module.World{
				EntryModule: file.Module,
				Files:       []*frontend.FileAST{file},
				ByModule:    map[string]*frontend.FileAST{file.Module: file},
			}
			checked, err := semantics.CheckWorldOpt(world, semantics.CheckOptions{RequireMain: true})
			if err != nil {
				t.Fatal(err)
			}
			opt := Options{}
			state, err := memorypipeline.Build(
				checked, memorypipeline.Options{AllocPlan: allocationPlannerOptions(opt)},
			)
			if err != nil {
				t.Fatal(err)
			}
			result, err := LowerPlannedProgramIncrementalFunctions(
				checked, state.Plan, opt, previous, map[string]bool{"reader": true},
				map[string]bool{"reader.main": true},
			)
			if err != nil {
				t.Fatal(err)
			}
			previous = result
			count := findIRFunc(t, result.Program, "reader.count")
			if got := countInstrKind(count, ir.IRIndexLoadI32Unchecked); (got == 1) != tc.wantProof {
				t.Errorf("loop unchecked loads = %d, want proof = %v", got, tc.wantProof)
			}
			pixel := findIRFunc(t, result.Program, "reader.pixel")
			proof := firstProofID(pixel, ir.IRIndexLoadU8Unchecked)
			if strings.HasPrefix(proof, "proof:helper-offset:") != tc.wantProof {
				t.Errorf("offset proof = %q, want proof = %v", proof, tc.wantProof)
			}
		})
	}
}
