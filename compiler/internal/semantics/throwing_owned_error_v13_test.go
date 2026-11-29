package semantics

import (
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
)

func checkThrowingOwnedErrorV13(t *testing.T, source string) *CheckedProgram {
	t.Helper()
	file, err := frontend.ParseFile([]byte(source), "throwing-owned-error-v13.tetra")
	if err != nil {
		t.Fatal(err)
	}
	checked, err := CheckWorldOpt(&module.World{
		EntryModule: file.Module,
		Files:       []*frontend.FileAST{file},
		ByModule:    map[string]*frontend.FileAST{file.Module: file},
	}, CheckOptions{
		RequireMain: true, CanonicalAggregateReleaseV1: true,
		ExplicitMemoryRuntimeV2: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	return checked
}

func TestThrowingOwnedErrorStringRelayV13(t *testing.T) {
	checked := checkThrowingOwnedErrorV13(t, `enum Fault:
    case text(String)
enum Frame:
    case empty
    case pair(String, String)
func make(fail: Bool) -> String throws Fault uses alloc, mem:
    if fail:
        throw Fault.text("abc".copy())
    return "xyz".copy()
func step0(fail: Bool) -> Int throws Fault uses alloc, mem:
    let frame: Frame = Frame.pair("q".copy(), try make(fail))
    return 0
func step(fail: Bool) -> Int throws Fault uses alloc, mem:
    let n: Int = try step0(fail)
    return n
func twice(fail: Bool) -> Int throws Fault uses alloc, mem:
    let a: Int = try step0(fail)
    let b: Int = try step0(fail)
    return a + b
func main() -> Int uses alloc, mem:
    return catch step(true):
    case Fault.text(text):
        text.len - 3
`)
	for _, row := range []struct {
		name string
		want bool
	}{
		{name: "str", want: true},
		{name: "[]u8", want: true},
		{name: "Int", want: false},
		{name: "Frame", want: false},
	} {
		if got := throwingOwnedErrorLeafTypeV13(row.name, checked.Types); got != row.want {
			t.Fatalf("leaf(%s) = %t, want %t", row.name, got, row.want)
		}
	}
	funcs := map[string]CheckedFunc{}
	for _, fn := range checked.Funcs {
		funcs[fn.Name] = fn
	}
	frames := map[string]bool{"step0": true}
	for name, want := range map[string]bool{"step": true, "twice": false, "main": false} {
		got := CheckedThrowingOwnedErrorRelayV13(
			funcs[name], checked.FuncSigs, checked.Types, frames,
		)
		if got != want {
			t.Fatalf("relay(%s) = %t, want %t", name, got, want)
		}
	}
	if CheckedThrowingOwnedErrorRelayV13(
		funcs["step"], checked.FuncSigs, checked.Types, map[string]bool{},
	) {
		t.Fatal("relay was admitted without an authenticated callee")
	}
}
