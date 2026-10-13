package generics

import (
	"fmt"
	"testing"

	"tetra_language/compiler/internal/frontend"
)

func TestCollectionOptionalGenericNamesV4(t *testing.T) {
	for _, test := range []struct {
		source, want string
	}{
		{"[]([]u8?)", "[]([]u8?)"},
		{"[](Int?)", "[](i32?)"},
		{"[]([]([]u8?))", "[][]([]u8?)"},
		{"[]([]u8)", "[][]u8"},
	} {
		t.Run(test.source, func(t *testing.T) {
			source := fmt.Sprintf("func f(value: %s) -> Int:\n    return 0\n", test.source)
			file, err := frontend.Parse([]byte(source))
			if err != nil {
				t.Fatal(err)
			}
			canonical := func(name string) (string, bool) {
				if name == "Int" {
					return "i32", true
				}
				return "", false
			}
			name, grouped := groupedCollectionTypeNameV4(file.Funcs[0].Params[0].Type, canonical)
			if !grouped || name != test.want {
				t.Fatalf("generic name = %q, grouped=%v; want %q", name, grouped, test.want)
			}
			if got := TypeName(file.Funcs[0].Params[0].Type, canonical); got != test.want {
				t.Fatalf("public generic name = %q; want %q", got, test.want)
			}
		})
	}
}
