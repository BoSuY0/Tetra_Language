package semantics

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
)

func checkCSource(source string) (*CheckedProgram, error) {
	file, err := frontend.ParseFile([]byte(source), "c_interop.tetra")
	if err != nil {
		return nil, err
	}
	world := &module.World{
		EntryModule: file.Module,
		Files:       []*frontend.FileAST{file},
		ByModule:    map[string]*frontend.FileAST{file.Module: file},
	}
	return CheckWorldOpt(world, CheckOptions{RequireMain: true, TargetTriple: "linux-x64"})
}

func TestCInteropChecksCallbacksStaticsAndVariadicPromotions(t *testing.T) {
	checked, err := checkCSource(`module interop

repr(C) struct Weighted:
    value: f32
    weight: u64

extern "C":
    func print_pair(n: c_int, ...) -> c_int as c_print
    func read(pair: *const Weighted) -> Weighted
    static counter: c_int

@export("c_compare")
func compare(a: c_int, b: c_int) -> c_int:
    return a - b

func apply(cb: extern "C" fn(c_int, c_int) -> c_int) -> c_int uses link:
    unsafe:
        return cb(3, 2)

func main() -> Int uses link:
    unsafe:
        let f = compare as extern "C" fn(c_int, c_int) -> c_int
        let ptr = &counter
        return print_pair(apply(f), 1.5f32, 9u8) + ptr.read()
`)
	if err != nil {
		t.Fatal(err)
	}
	if len(checked.Funcs) != 3 {
		t.Fatalf("got %d emitted function bodies; want 3", len(checked.Funcs))
	}
	if sig := checked.FuncSigs["interop.print_pair"]; sig.Extern != "c_print" || !sig.Variadic {
		t.Fatalf("invalid extern signature: %+v", sig)
	}
	if global := checked.GlobalsByModule["interop"]["counter"]; global.Extern != "counter" ||
		global.DataIndex != -1 {
		t.Fatalf("extern static must not own compiler storage: %+v", global)
	}
	fn := checked.Funcs[checked.MainIndex]
	main := fn.Decl.Body[0].(*frontend.UnsafeStmt)
	pointer := main.Body[0].(*frontend.LetStmt).Value.(*frontend.CallExpr)
	if op := fn.COperations[pointer]; !op.Address || op.Symbol != "c_compare" {
		t.Fatalf("callback address: %+v", op)
	}
	sum := main.Body[2].(*frontend.ReturnStmt).Value.(*frontend.BinaryExpr)
	call := sum.Left.(*frontend.CallExpr)
	if op := fn.COperations[call]; strings.Join(op.Args, ",") != "c_int,f64,i32" {
		t.Fatalf("C variadic promotions: %+v", op)
	}
}

func TestCInteropRequiresUnsafeAndLinkEffects(t *testing.T) {
	decl := `extern "C":
    func query() -> Int
    static cell: Int
`
	tests := []struct{ body, want string }{
		{"func main() -> Int uses link:\n    return query()\n", "requires an unsafe block"},
		{"func main() -> Int:\n    unsafe:\n        return query()\n", "link"},
		{"func main() -> Int uses link:\n    return cell\n", "requires an unsafe block"},
		{"func main() -> Int uses link:\n    cell = 1\n    return 0\n", "requires an unsafe block"},
	}
	for _, test := range tests {
		if _, err := checkCSource(decl + test.body); err == nil ||
			!strings.Contains(err.Error(), test.want) {
			t.Errorf("%q: got %v; want %q", test.body, err, test.want)
		}
	}
}

func TestCInteropRejectsNonCValuesAndRuntimeSymbols(t *testing.T) {
	tests := []struct{ decl, want string }{
		{"func invalid(arg: String) -> Int", "not a scalar, pointer, or repr(C)"},
		{"func invalid(arg: consume ptr) -> Int", "cannot use ownership markers"},
		{"func invalid() -> Int as __tetra_memory_release_v2", "reserved for the runtime"},
	}
	for _, test := range tests {
		source := "extern \"C\":\n    " + test.decl + "\nfunc main() -> Int:\n    return 0\n"
		if _, err := checkCSource(source); err == nil || !strings.Contains(err.Error(), test.want) {
			t.Errorf("%q: got %v; want %q", test.decl, err, test.want)
		}
	}
}
