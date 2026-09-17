package lower

import (
	"reflect"
	"strings"
	"testing"

	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/memorypipeline"
)

// AggregateSourceIncrementalForTest uses fresh source and plan evidence with
// cached IR, including IR optimized by the external lower_test package.
func AggregateSourceIncrementalForTest(
	t *testing.T, previous *ProgramResult, drops string,
) (*ProgramResult, error) {
	t.Helper()
	checked := aggregateSourceCheckedV1(t, drops)
	state, err := memorypipeline.Build(checked, memorypipeline.Options{Target: "linux-x64"})
	if err != nil {
		t.Fatal(err)
	}
	return LowerPlannedProgramIncrementalFunctions(checked, state.Plan, Options{
		Target: "linux-x64", CanonicalReleaseLowering: true, PhysicalOwnerTokenABI: true,
	}, previous, map[string]bool{}, nil)
}

func TestAggregateSourceIncrementalReconstructsCleanupProof(t *testing.T) {
	for _, drops := range []string{
		"", "    drop(value.first)\n", "    drop(value.second)\n",
		"    drop(value.first)\n    drop(value.second)\n",
	} {
		t.Run(drops, func(t *testing.T) {
			previous, _ := aggregateSourceCanonicalPipelineV1(t, drops)
			result, err := AggregateSourceIncrementalForTest(t, previous, drops)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(previous.Program, result.Program) {
				t.Fatal("unchanged source did not preserve cached IR")
			}
			if err := result.VerifyCanonicalReleaseV1(); err != nil {
				t.Fatal(err)
			}
			AssertAggregateSourceNativeForTest(t, result)
		})
	}
}

func TestAggregateSourceIncrementalRejectsUnprovenCachedCleanup(t *testing.T) {
	for _, mutation := range []string{"early-return", "guard", "source"} {
		t.Run(mutation, func(t *testing.T) {
			previous, _ := aggregateSourceCanonicalPipelineV1(t, "")
			drops := ""
			for i := range previous.Program.Funcs {
				fn := &previous.Program.Funcs[i]
				if fn.Name != "dispose" {
					continue
				}
				switch mutation {
				case "early-return":
					fn.Instrs = append([]ir.IRInstr{
						{Kind: ir.IRConstI32}, {Kind: ir.IRReturn},
					}, fn.Instrs...)
				case "guard":
					for j := range fn.Instrs {
						if fn.Instrs[j].Kind == ir.IRTestBitI64 {
							fn.Instrs[j].Imm ^= 1
							break
						}
					}
				case "source":
					drops = "    drop(value.first)\n"
				}
			}
			want := map[string]string{
				"early-return": "changed lifecycle control flow",
				"guard":        "composite leaf mismatch",
				"source":       "changed authority events",
			}[mutation]
			if _, err := AggregateSourceIncrementalForTest(t, previous, drops); err == nil ||
				!strings.Contains(err.Error(), want) {
				t.Fatalf("expected source-bound cache rejection %q, got %v", want, err)
			}
		})
	}
}
