package semantics

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
)

const throwingOptionalCatchSourceV14 = `enum Failure:
    case stopped
func fill() -> []u8 uses alloc, mem:
    return core.make_u8(64)
func make_optional(flag: Bool) -> []u8? throws Failure uses alloc, mem:
    if flag:
        throw Failure.stopped
    return fill()
func step(i: Int) -> Int uses alloc, mem:
    let value: []u8? = catch make_optional(i % 2 == 0):
    case Failure.stopped:
        none
    if let a = value:
        return a.len - 64
    return 0
func main() -> Int uses alloc, mem:
    return step(1) + step(2)
`

func checkThrowingOptionalCatchV14(source string, v2 bool) (*CheckedProgram, error) {
	file, err := frontend.ParseFile([]byte(source), "throwing-optional-catch-v14.tetra")
	if err != nil {
		return nil, err
	}
	return CheckWorldOpt(&module.World{
		EntryModule: file.Module,
		Files:       []*frontend.FileAST{file},
		ByModule:    map[string]*frontend.FileAST{file.Module: file},
	}, CheckOptions{
		RequireMain: true, CanonicalAggregateReleaseV1: true, ExplicitMemoryRuntimeV2: v2,
	})
}

func throwingOptionalCatchStepV14(t *testing.T, source string) (*frontend.CatchExpr, bool) {
	t.Helper()
	checked, err := checkThrowingOptionalCatchV14(source, true)
	if err != nil {
		t.Fatalf("explicit-v2 check refused: %v", err)
	}
	for _, fn := range checked.Funcs {
		if fn.Name == "step" {
			return ThrowingOptionalCatchTransferV14(fn, checked.FuncSigs, checked.Types)
		}
	}
	t.Fatal("step is missing")
	return nil, false
}

func TestThrowingOptionalCatchTransferV14(t *testing.T) {
	expr, proved := throwingOptionalCatchStepV14(t, throwingOptionalCatchSourceV14)
	if !proved || expr == nil || expr.ResultType != "[]u8?" {
		t.Fatalf("optional none catch transfer = %v %t, want the step catch", expr, proved)
	}
	letLine := "    let value: []u8? = catch make_optional(i % 2 == 0):\n" +
		"    case Failure.stopped:\n        none\n"
	for name, source := range map[string]string{
		// One frame owns at most one such binding; a second needs its own join.
		"two_catches": strings.Replace(throwingOptionalCatchSourceV14,
			"    if let a = value:\n",
			strings.ReplaceAll(letLine, "value", "other")+"    if let a = value:\n", 1),
		// A nested catch is not a top-level binding of the frame.
		"nested_catch": strings.Replace(throwingOptionalCatchSourceV14, letLine,
			"    let value: []u8? = none\n    if i > 0:\n"+
				"        let inner: []u8? = catch make_optional(i % 2 == 0):\n"+
				"        case Failure.stopped:\n            none\n"+
				"        if let b = inner:\n            return b.len - 64\n", 1),
		// A throwing frame has its own error edge, which this proof does not read.
		"throwing_frame": strings.NewReplacer(
			"func step(i: Int) -> Int uses", "func step(i: Int) -> Int throws Failure uses",
			"    return step(1) + step(2)\n",
			"    return catch step(1):\n    case Failure.stopped:\n        0\n",
		).Replace(throwingOptionalCatchSourceV14),
	} {
		t.Run(name, func(t *testing.T) {
			checked, err := checkThrowingOptionalCatchV14(source, true)
			if err != nil {
				t.Fatalf("explicit-v2 check refused: %v", err)
			}
			for _, fn := range checked.Funcs {
				if fn.Name != "step" {
					continue
				}
				if _, proved := ThrowingOptionalCatchTransferV14(
					fn, checked.FuncSigs, checked.Types,
				); proved {
					t.Fatal("refused optional catch shape was admitted")
				}
			}
		})
	}
}

func TestThrowingOptionalCatchLegacyRefusalV14(t *testing.T) {
	_, err := checkThrowingOptionalCatchV14(throwingOptionalCatchSourceV14, false)
	if err == nil || !strings.Contains(err.Error(), "throwing optional catch V12") {
		t.Fatalf("previous-default check = %v, want the V12 transport refusal", err)
	}
}
