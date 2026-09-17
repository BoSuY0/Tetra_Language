package lower

import (
	"reflect"
	"runtime"
	"strings"
	"testing"

	"tetra_language/compiler/internal/allocplan"
	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/buildruntime/memrt"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/memorypipeline"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/semantics"
)

func TestAggregateSourceFinalEventSnapshotOwnsByteSlices(t *testing.T) {
	for _, data := range [][]byte{nil, {}, {7, 9}} {
		fn := ir.IRFunc{Instrs: []ir.IRInstr{{Kind: ir.IRLoadLocal,
			HasOwnerToken: true, Str: data}}}
		events := canonicalReleaseEventsV1(fn)
		if !reflect.DeepEqual(events, fn.Instrs) {
			t.Fatal("release snapshot changed nil or empty byte fields")
		}
		if len(data) > 0 {
			data[0]++
			if reflect.DeepEqual(events, fn.Instrs) {
				t.Fatal("release proof shares mutable bytes with final IR")
			}
		}
	}
}

func aggregateSourceCanonicalPipelineV1(
	t *testing.T, drops ...string,
) (*ProgramResult, *canonicalReleaseProgram) {
	t.Helper()
	result, _ := AggregateSourcePipelineForTest(t, drops...)
	return result, result.releaseVerifier
}

func aggregateSourceCheckedV1(
	t *testing.T, drops ...string,
) *semantics.CheckedProgram {
	t.Helper()
	source := `
struct Pair:
    first: []u8
    second: []u8
func dispose(value: consume Pair) -> Int uses mem:
    drop(value.first)
    return 3 - 3
func exercise() -> Int uses alloc, mem:
    let first: []u8 = core.make_u8(19)
    let second: []u8 = core.make_u8(37)
    let pair = Pair(first: first, second: second)
    return dispose(pair)
func main() -> Int:
    return 0
`
	if len(drops) != 0 {
		source = strings.Replace(source, "    drop(value.first)\n", drops[0], 1)
	}
	parsed, err := frontend.Parse([]byte(source))
	if err != nil {
		t.Fatal(err)
	}
	file := &frontend.FileAST{Structs: parsed.Structs, Funcs: parsed.Funcs}
	checked, err := semantics.CheckWorldOpt(&module.World{
		Files: []*frontend.FileAST{file}, ByModule: map[string]*frontend.FileAST{"": file},
	}, semantics.CheckOptions{RequireMain: true, CanonicalAggregateReleaseV1: true})
	if err != nil {
		t.Fatal(err)
	}
	for name, sig := range checked.FuncSigs {
		if sig.ReleaseLifecycleUnsupported != "" {
			t.Fatalf("source admission retained quarantine for %s: %s",
				name, sig.ReleaseLifecycleUnsupported)
		}
	}
	return checked
}

// AggregateSourcePipelineForTest exposes the source probe to external tests so
// they can run the optimizer, which itself imports lower, without an import cycle.
func AggregateSourcePipelineForTest(
	t *testing.T, drops ...string,
) (*ProgramResult, *memorypipeline.State) {
	t.Helper()
	checked := aggregateSourceCheckedV1(t, drops...)
	state, err := memorypipeline.Build(checked, memorypipeline.Options{Target: "linux-x64"})
	if err != nil {
		t.Fatal(err)
	}
	if err := allocplan.VerifyReleasePlanForProgram(state.Plan, state.PLIR); err != nil {
		t.Fatal(err)
	}
	result, err := LowerPlannedProgram(checked, state.Plan, Options{
		Target: "linux-x64", CanonicalReleaseLowering: true, PhysicalOwnerTokenABI: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	return result, state
}

func TestAggregateSourceCanonicalPipeline(t *testing.T) {
	result, _ := aggregateSourceCanonicalPipelineV1(t)
	if err := result.VerifyCanonicalReleaseV1(); err != nil {
		t.Fatal(err)
	}
}

func TestAggregateSourceFinalVerifierRejectsChangedLifecycle(t *testing.T) {
	for _, change := range []string{
		"missing", "duplicate", "abi", "guard", "unbound", "proof", "unplanned-call",
	} {
		t.Run(change, func(t *testing.T) {
			result, _ := aggregateSourceCanonicalPipelineV1(t)
			switch change {
			case "proof":
				result.releaseVerifier = nil
			case "unbound":
				result.Program.Funcs = append(result.Program.Funcs, ir.IRFunc{
					Name: "forged", Instrs: []ir.IRInstr{{Kind: ir.IRLoadLocal,
						HasOwnerToken: true}}})
			case "unplanned-call":
				fn := ir.IRFunc{Name: "forged", ParamSlots: 7, LocalSlots: 7, ReturnSlots: 1}
				for local := 0; local < 7; local++ {
					fn.Instrs = append(fn.Instrs, ir.IRInstr{Kind: ir.IRLoadLocal, Local: local})
				}
				fn.Instrs = append(fn.Instrs,
					ir.IRInstr{Kind: ir.IRCall, Name: "dispose", ArgSlots: 7, RetSlots: 1},
					ir.IRInstr{Kind: ir.IRReturn})
				if err := VerifyFunc(fn); err != nil {
					t.Fatal(err)
				}
				result.Program.Funcs = append(result.Program.Funcs, fn)
			default:
				for i := range result.Program.Funcs {
					fn := &result.Program.Funcs[i]
					if fn.Name != "dispose" {
						continue
					}
					switch change {
					case "missing":
						result.Program.Funcs = append(result.Program.Funcs[:i], result.Program.Funcs[i+1:]...)
					case "duplicate":
						result.Program.Funcs = append(result.Program.Funcs, *fn)
					case "abi":
						fn.ParamSlots++
						fn.LocalSlots++
					case "guard":
						for j := range fn.Instrs {
							if fn.Instrs[j].Kind == ir.IRTestBitI64 {
								fn.Instrs[j].Imm ^= 1
								break
							}
						}
					}
					break
				}
			}
			if err := result.VerifyCanonicalReleaseV1(); err == nil {
				t.Fatal("final source-bound verifier accepted changed ownership lifecycle")
			}
		})
	}
}

func TestAggregateSourceFinalVerifierRejectsCleanupBypass(t *testing.T) {
	for _, bypass := range []string{"jump", "return"} {
		t.Run(bypass, func(t *testing.T) {
			result, _ := aggregateSourceCanonicalPipelineV1(t, "")
			for i := range result.Program.Funcs {
				fn := &result.Program.Funcs[i]
				if fn.Name != "dispose" {
					continue
				}
				before := canonicalReleaseEventsV1(*fn)
				if bypass == "jump" {
					body := []ir.IRInstr{{Kind: ir.IRJmp, Label: 999}}
					body = append(body, fn.Instrs...)
					fn.Instrs = append(body, ir.IRInstr{Kind: ir.IRLabel, Label: 999},
						ir.IRInstr{Kind: ir.IRConstI32}, ir.IRInstr{Kind: ir.IRReturn})
				} else {
					fn.Instrs = append([]ir.IRInstr{
						{Kind: ir.IRConstI32}, {Kind: ir.IRReturn},
					}, fn.Instrs...)
				}
				if err := VerifyFunc(*fn); err != nil {
					t.Fatalf("bypass must have valid scalar stack structure: %v", err)
				}
				if !reflect.DeepEqual(before, canonicalReleaseEventsV1(*fn)) {
					t.Fatal("bypass unexpectedly changed an annotated authority event")
				}
			}
			if err := result.VerifyCanonicalReleaseV1(); err == nil {
				t.Fatal("final verifier accepted unreachable owned parameter cleanup")
			}
		})
	}
}

func aggregateSourceRuntimeHarnessV1(t *testing.T) ir.IRFunc {
	t.Helper()
	main := aggregateAllocatedMainV1(0, 0)
	start := -1
	for i, instr := range main.Instrs {
		if instr.Kind == ir.IRMakeSliceU8 && start < 0 {
			start = i - 1
		}
		if instr.Kind == ir.IRCall && instr.Name == "combine" && start >= 0 {
			// Retain only runtime init/attach and detach/shutdown. Every
			// allocation and release under test comes from source compilation.
			prefix := append([]ir.IRInstr(nil), main.Instrs[:start]...)
			prefix = append(prefix, ir.IRInstr{
				Kind: ir.IRCall, Name: "exercise", ArgSlots: 0, RetSlots: 1})
			main.Instrs = append(prefix, main.Instrs[i+1:]...)
			return main
		}
	}
	t.Fatal("runtime harness boundaries not found")
	return ir.IRFunc{}
}

func TestAggregateSourceNativeCleanupUsesGeneratedPlans(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("source allocation cleanup requires linux/amd64")
	}
	provider, err := memrt.BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatal(err)
	}
	for _, drops := range []string{
		"", "    drop(value.first)\n", "    drop(value.second)\n",
		"    drop(value.first)\n    drop(value.second)\n",
	} {
		t.Run(strings.TrimSpace(drops), func(t *testing.T) {
			result, release := aggregateSourceCanonicalPipelineV1(t, drops)
			funcs := []ir.IRFunc{aggregateSourceRuntimeHarnessV1(t)}
			for _, fn := range result.Program.Funcs {
				if fn.Name == "main" {
					continue
				}
				if err := release.function(fn.Name).validateIR(fn); err != nil {
					t.Fatal(err)
				}
				funcs = append(funcs, fn)
			}
			for _, optimized := range []bool{false, true} {
				assertNativeAggregateResultV1(t, funcs,
					x64.CodegenOptions{ReleaseOptimize: optimized}, 1, provider)
			}
		})
	}
}

func AssertAggregateSourceNativeForTest(t *testing.T, result *ProgramResult) {
	t.Helper()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("source allocation cleanup requires linux/amd64")
	}
	if err := result.VerifyCanonicalReleaseV1(); err != nil {
		t.Fatal(err)
	}
	provider, err := memrt.BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatal(err)
	}
	funcs := []ir.IRFunc{aggregateSourceRuntimeHarnessV1(t)}
	for _, fn := range result.Program.Funcs {
		if fn.Name != "main" {
			funcs = append(funcs, fn)
		}
	}
	for _, optimized := range []bool{false, true} {
		assertNativeAggregateResultV1(t, funcs,
			x64.CodegenOptions{ReleaseOptimize: optimized}, 1, provider)
	}
}
