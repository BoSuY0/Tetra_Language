package semantics

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"

	"tetra_language/compiler/internal/module"
)

func TestGenericRawPointerKeepsElementTypeAndSafety(t *testing.T) {
	const source = `module example

struct Cell<T>:
    address: *mut T

func cell<T>(address: *mut T) -> Cell<T>:
    return Cell<T>(address: address)

func null_address() -> *mut Int:
    unsafe:
        return 0usize as *mut Int

func main() -> Int:
    let address = null_address()
    let value: Cell<Int> = cell(address)
    RETURN
`
	for _, test := range []struct{ name, body, want string }{
		{"inferred", "return 0", ""},
		{"wrong element", "let other: Cell<u32> = cell<u32>(address)\n    return 0", "u32 vs i32"},
		{"unchecked dereference", "return value.address.read()", "unsafe"},
	} {
		t.Run(test.name, func(t *testing.T) {
			code := strings.Replace(source, "RETURN", test.body, 1)
			file, err := frontend.ParseFile([]byte(code), "example.tetra")
			if err != nil {
				t.Fatal(err)
			}
			_, err = CheckWorld(&module.World{
				EntryModule: "example", Files: []*frontend.FileAST{file},
				ByModule: map[string]*frontend.FileAST{"example": file},
			})
			if test.want == "" && err != nil || test.want != "" &&
				(err == nil || !strings.Contains(err.Error(), test.want)) {
				t.Fatalf("got %v, require diagnostic %q", err, test.want)
			}
		})
	}
}
