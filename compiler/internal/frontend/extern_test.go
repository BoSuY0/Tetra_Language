package frontend

import (
	"strings"
	"testing"
)

func TestCExternDeclarations(t *testing.T) {
	file, err := ParseFile([]byte(`module probe

extern "C":
    pub func format(fmt: *const u8, ...) -> c_int as printf uses io
    func sort(data: *mut u8, cmp: extern "C" fn(*const u8, *const u8) -> c_int) -> void
    static counter: u64
    static const page_size: c_int

func main() -> Int:
    return 0
`), "extern.tetra")
	if err != nil {
		t.Fatal(err)
	}
	if len(file.Funcs) != 3 || len(file.Globals) != 2 {
		t.Fatalf("got %d functions and %d globals", len(file.Funcs), len(file.Globals))
	}
	format := file.Funcs[0]
	if !format.Variadic || !format.Public || format.Extern != "printf" ||
		len(format.Uses) != 1 || format.Uses[0] != "io" || len(format.Body) != 0 {
		t.Fatalf("incorrect C declaration: %+v", format)
	}
	callback := file.Funcs[1].Params[1].Type
	if callback.Kind != TypeRefCFunction || len(callback.Params) != 2 ||
		callback.Return == nil || callback.Return.Name != "c_int" {
		t.Fatalf("incorrect callback type: %+v", callback)
	}
	if !file.Globals[0].Mutable || file.Globals[0].Extern != "counter" ||
		file.Globals[1].Mutable || file.Globals[1].Init != nil {
		t.Fatalf("incorrect C statics: %+v, %+v", file.Globals[0], file.Globals[1])
	}
}

func TestCExternRejectsMalformedSignatures(t *testing.T) {
	tests := []struct{ source, want string }{
		{`extern "Swift":` + "\n    func call() -> Int\n", "unsupported calling convention"},
		{`extern "C":` + "\n    func call(...) -> Int\n", "require a named parameter"},
		{`extern "C":` + "\n    func call(n: Int ...) -> Int\n", "expected comma"},
		{`extern "C":` + "\n    func call(n: Int, ..., x: Int) -> Int\n", "expected )"},
		{`extern "C":` + "\n    func call() -> Int = 0\n", "expected extern"},
		{`extern "C":` + "\n    static data: Int = 0\n", "expected extern"},
	}
	for _, test := range tests {
		if _, err := ParseFile([]byte(test.source), "extern.tetra"); err == nil ||
			!strings.Contains(err.Error(), test.want) {
			t.Errorf("parse %q: got %v, want %q", test.source, err, test.want)
		}
	}
}
