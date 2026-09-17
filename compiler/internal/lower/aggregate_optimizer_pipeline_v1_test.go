package lower_test

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/lower"
	"tetra_language/compiler/internal/memoryfacts/fromoptimizer"
	"tetra_language/compiler/internal/opt"
)

func TestAggregateSourceRegisteredOptimizerPipeline(t *testing.T) {
	for _, drops := range []string{
		"", "    drop(value.first)\n", "    drop(value.second)\n",
		"    drop(value.first)\n    drop(value.second)\n",
		"    drop(value)\n",
	} {
		for _, single := range []bool{true, false} {
			passes := opt.RegisteredPasses()
			groups := [][]opt.Pass{passes}
			if single {
				groups = nil
				for _, pass := range passes {
					groups = append(groups, []opt.Pass{pass})
				}
			}
			for _, group := range groups {
				name := "all"
				if single {
					name = group[0].Name
				}
				t.Run(drops+"/"+name, func(t *testing.T) {
					result, state := lower.AggregateSourcePipelineForTest(t, drops)
					before := opt.FormatProgram(result.Program)
					if err := state.ApplyLowering(result.Program, result.Evidence); err != nil {
						t.Fatal(err)
					}
					snapshot, err := state.Snapshot()
					if err != nil {
						t.Fatal(err)
					}
					report, err := opt.NewManager().RunWithOptions(result.Program,
						opt.Options{MemoryFacts: snapshot, OmitDumps: true}, group...)
					if err != nil {
						t.Fatal(err)
					}
					delta, err := fromoptimizer.Delta(report)
					if err != nil {
						t.Fatal(err)
					}
					if err := state.ApplyOptimization(delta); err != nil {
						t.Fatal(err)
					}
					if err := result.VerifyCanonicalReleaseV1(); err != nil {
						t.Fatal(err)
					}
					if !single {
						optimized := opt.FormatProgram(result.Program)
						if optimized == before {
							t.Fatal("registered pipeline did not fold unrelated scalar arithmetic")
						}
						lower.AssertAggregateSourceNativeForTest(t, result)
						reused, err := lower.AggregateSourceIncrementalForTest(t, result, drops)
						if err != nil {
							t.Fatal(err)
						}
						if opt.FormatProgram(reused.Program) != optimized {
							t.Fatal("source-bound cache verification discarded scalar optimization")
						}
						lower.AssertAggregateSourceNativeForTest(t, reused)
					}
				})
			}
		}
	}
}

func TestAggregateLocalSourceRegisteredOptimizerPipeline(t *testing.T) {
	t.Run("wide-65", func(t *testing.T) {
		assertAggregateLocalSourceOptimizerPipeline(t, lower.AggregateLocalWideSourceForTest())
	})
	for _, body := range []string{
		"    return pair.first.len + pair.second.len - 56",
		"    drop(pair.first)\n    return pair.second.len - 37",
		"    drop(pair.second)\n    return pair.first.len - 19",
		"    drop(pair.first)\n    drop(pair.second)\n    return 0",
		"    drop(pair)\n    return 0",
	} {
		t.Run(body, func(t *testing.T) {
			source := strings.Replace(lower.AggregateLocalSourceForTest,
				"    return pair.first.len + pair.second.len - 56", body, 1)
			assertAggregateLocalSourceOptimizerPipeline(t, source)
		})
	}
}

func TestAggregateInlineRegisteredOptimizerPipeline(t *testing.T) {
	for name, source := range lower.AggregateInlineCasesForTest() {
		t.Run(name, func(t *testing.T) {
			assertAggregateLocalSourceOptimizerPipeline(t, source)
		})
	}
}

func TestAggregateMultiCallRegisteredOptimizerPipeline(t *testing.T) {
	for name, source := range lower.AggregateMultiCallCasesForTest() {
		t.Run(name, func(t *testing.T) {
			assertAggregateLocalSourceOptimizerPipeline(t, source)
		})
	}
}

func TestAggregateInoutRegisteredOptimizerPipeline(t *testing.T) {
	for name, source := range lower.AggregateInoutCasesForTest() {
		t.Run(name, func(t *testing.T) {
			assertAggregateLocalSourceOptimizerPipeline(t, source)
		})
	}
}

func TestAggregateInoutViewRegisteredOptimizerPipeline(t *testing.T) {
	for name, source := range lower.AggregateInoutViewCasesForTest() {
		t.Run(name, func(t *testing.T) {
			assertAggregateLocalSourceOptimizerPipeline(t, source)
		})
	}
}

func TestAggregateInoutMixedRegisteredOptimizerPipeline(t *testing.T) {
	for name, source := range lower.AggregateInoutMixedCasesForTest() {
		t.Run(name, func(t *testing.T) {
			assertAggregateLocalSourceOptimizerPipeline(t, source)
		})
	}
}

func TestAggregateInoutAliasRegisteredOptimizerPipeline(t *testing.T) {
	for name, source := range lower.AggregateInoutAliasCasesForTest() {
		t.Run(name, func(t *testing.T) {
			assertAggregateLocalSourceOptimizerPipeline(t, source)
		})
	}
}

func TestAggregateInoutRegionRegisteredOptimizerPipeline(t *testing.T) {
	for name, source := range lower.AggregateInoutRegionCasesForTest() {
		t.Run(name, func(t *testing.T) {
			assertAggregateLocalSourceOptimizerPipeline(t, source)
		})
	}
}

func TestAggregateLocalReinitializationRegisteredOptimizerPipeline(t *testing.T) {
	for name, source := range map[string]string{
		"live":     lower.AggregateLocalReinitSourceForTest(""),
		"partial":  lower.AggregateLocalReinitSourceForTest("    drop(pair.first)\n"),
		"dropped":  lower.AggregateLocalReinitSourceForTest("    drop(pair)\n"),
		"repeated": lower.AggregateLocalRepeatedReinitSourceForTest(),
		"nested":   lower.AggregateLocalNestedReinitSourceForTest(),
		"wide":     lower.AggregateLocalWideReinitSourceForTest(),
	} {
		t.Run(name, func(t *testing.T) {
			assertAggregateLocalSourceOptimizerPipeline(t, source)
		})
	}
}

func TestAggregateReinitConsumeRegisteredOptimizerPipeline(t *testing.T) {
	t.Run("repeated", func(t *testing.T) {
		assertAggregateLocalSourceOptimizerPipeline(t,
			lower.AggregateReinitRepeatedConsumeSourceForTest())
	})
	t.Run("scalar-arguments", func(t *testing.T) {
		assertAggregateLocalSourceOptimizerPipeline(t,
			lower.AggregateReinitConsumeScalarArgsSourceForTest())
	})
	for name, prior := range map[string]string{
		"live": "", "partial": "    drop(pair.first)\n", "dropped": "    drop(pair)\n",
		"consumed": "    let before: Int = dispose(pair)\n",
	} {
		t.Run(name, func(t *testing.T) {
			assertAggregateLocalSourceOptimizerPipeline(t, lower.AggregateReinitConsumeSourceForTest(prior))
		})
	}
}

func TestAggregateReinitNestedRegisteredOptimizerPipeline(t *testing.T) {
	cases := lower.AggregateReinitNestedCasesForTest()
	cases["live"] = lower.AggregateReinitNestedSourceForTest("")
	cases["dropped"] = lower.AggregateReinitNestedSourceForTest("    drop(pair)\n")
	cases["consumed"] = lower.AggregateReinitNestedSourceForTest(
		"    let before: Int = dispose_pair(pair)\n")
	for name, source := range cases {
		t.Run(name, func(t *testing.T) {
			assertAggregateLocalSourceOptimizerPipeline(t, source)
		})
	}
}

func assertAggregateLocalSourceOptimizerPipeline(t *testing.T, source string) {
	t.Helper()
	result, state := lower.AggregateLocalSourcePipelineForTest(t, source)
	if err := state.ApplyLowering(result.Program, result.Evidence); err != nil {
		t.Fatal(err)
	}
	snapshot, err := state.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	report, err := opt.NewManager().RunWithOptions(result.Program,
		opt.Options{MemoryFacts: snapshot, OmitDumps: true}, opt.RegisteredPasses()...)
	if err != nil {
		t.Fatal(err)
	}
	delta, err := fromoptimizer.Delta(report)
	if err != nil {
		t.Fatal(err)
	}
	if err := state.ApplyOptimization(delta); err != nil {
		t.Fatal(err)
	}
	lower.AssertAggregateSourceNativeForTest(t, result)
	reused := lower.AggregateLocalSourceIncrementalForTest(
		t, source, result)
	if opt.FormatProgram(reused.Program) != opt.FormatProgram(result.Program) {
		t.Fatal("local aggregate cache verification replaced optimized IR")
	}
	lower.AssertAggregateSourceNativeForTest(t, reused)
}

func TestAggregateFieldPendingRegisteredOptimizerPipeline(t *testing.T) {
	for name, source := range lower.AggregateFieldPendingCasesForTest() {
		t.Run(name, func(t *testing.T) {
			assertAggregateLocalSourceOptimizerPipeline(t, source)
		})
	}
}

func TestAggregateFieldRestoreRegisteredOptimizerPipeline(t *testing.T) {
	for name, source := range lower.AggregateFieldRestoreCasesForTest() {
		t.Run(name, func(t *testing.T) {
			assertAggregateLocalSourceOptimizerPipeline(t, source)
		})
	}
}

func TestAggregateFieldsRestoreRegisteredOptimizerPipeline(t *testing.T) {
	for name, source := range lower.AggregateFieldsRestoreCasesForTest() {
		t.Run(name, func(t *testing.T) {
			assertAggregateLocalSourceOptimizerPipeline(t, source)
		})
	}
}

func TestAggregateStageCleanupRegisteredOptimizerPipeline(t *testing.T) {
	for name, source := range lower.AggregateStageCleanupCasesForTest() {
		t.Run(name, func(t *testing.T) {
			assertAggregateLocalSourceOptimizerPipeline(t, source)
		})
	}
}

func TestAggregateStageDropRegisteredOptimizerPipeline(t *testing.T) {
	for name, source := range lower.AggregateStageDropCasesForTest() {
		t.Run(name, func(t *testing.T) {
			assertAggregateLocalSourceOptimizerPipeline(t, source)
		})
	}
}
