package lower

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/buildruntime/memrt"
	"tetra_language/compiler/internal/ir"
)

func TestInheritedAggregateInoutV3Source(t *testing.T) {
	cases := AggregateInoutCasesForTest()
	cases["callee-body-locals"] = strings.Replace(aggregateInoutSourceV1,
		"out: inout Pair) -> Int:\n    out = src\n    return 0",
		"out: inout Pair) -> Int uses alloc, mem:\n"+
			"    let marker = 17\n    let scratch = make_u8(13)\n"+
			"    out = src\n    return marker + scratch.len - 30", 1)
	for name, source := range cases {
		t.Run(name, func(t *testing.T) {
			result := inheritedAggregatePipelineV3(t, source)
			assertInheritedAggregateNativeV3(t, result)
		})
	}
}

func TestInheritedAggregateConsumeV3Source(t *testing.T) {
	for name, body := range map[string]string{
		"cleanup": "    return value.first.len + value.second.len - 56",
		"drop":    "    drop(value)\n    return 0",
		"partial": "    drop(value.first)\n    return value.second.len - 37",
		"forward": "    return dispose(value)\n" +
			"func dispose(value: consume Pair) -> Int:\n" +
			"    drop(value)\n    return 0",
	} {
		t.Run(name, func(t *testing.T) {
			source := `
struct Pair:
    first: []u8
    second: []u8
func consume_pair(value: consume Pair) -> Int:
` + body + `
func exercise() -> Int uses alloc, mem:
    let value = Pair(first: make_u8(19), second: make_u8(37))
    return consume_pair(value)
func main() -> Int:
    return 0
`
			result := inheritedAggregatePipelineV3(t, source)
			assertInheritedAggregateNativeV3(t, result)
		})
	}
}

func inheritedAggregatePipelineV3(t *testing.T, source string) *ProgramResult {
	t.Helper()
	source = strings.ReplaceAll(source, ") -> Int:", ") -> Int uses mem:")
	checked, state := aggregateLocalSourceInputV1(t, source)
	result, err := LowerPlannedProgram(checked, state.Plan, Options{
		Target: "linux-x64", CanonicalReleaseLowering: true, PhysicalOwnerTokenABI: true,
		InheritedMemoryCallABIV3: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := result.VerifyCanonicalReleaseV1(); err != nil {
		t.Fatal(err)
	}
	return result
}

func assertInheritedAggregateNativeV3(t *testing.T, result *ProgramResult) {
	t.Helper()
	provider, err := memrt.BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatal(err)
	}
	entry := aggregateSourceRuntimeHarnessV1(t)
	for index, instr := range entry.Instrs {
		if instr.Kind == ir.IRCall && instr.Name == "exercise" {
			prefix := append([]ir.IRInstr(nil), entry.Instrs[:index]...)
			prefix = append(prefix, ir.IRInstr{Kind: ir.IRMemoryV2ProcessBinding})
			instr.ArgSlots = 2
			prefix = append(prefix, instr)
			entry.Instrs = append(prefix, entry.Instrs[index+1:]...)
			break
		}
	}
	functions := []ir.IRFunc{entry}
	for _, fn := range result.Program.Funcs {
		if fn.Name != "main" {
			functions = append(functions, fn)
		}
	}
	for _, optimize := range []bool{false, true} {
		assertNativeAggregateResultV1(t, functions,
			x64.CodegenOptions{ReleaseOptimize: optimize}, 1, provider)
	}
}
