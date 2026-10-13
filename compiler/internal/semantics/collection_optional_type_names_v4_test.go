package semantics

import (
	"testing"

	"tetra_language/compiler/internal/frontend"
)

func TestCollectionOptionalTypeNamesV4(t *testing.T) {
	for _, test := range []struct{ source, name, elem string }{
		{"[]u8?", "[]u8?", "u8?"},
		{"[][]u8?", "[][]u8?", "[]u8?"},
		{"[]([]u8?)", "[]([]u8?)", "[]u8?"},
		{"[](Int?)", "[](i32?)", "i32?"},
		{"[]((Int?))", "[](i32?)", "i32?"},
		{"[]([]u8)", "[][]u8", "[]u8"},
		{"([]u8)?", "[]u8?", "u8?"},
	} {
		t.Run(test.source, func(t *testing.T) {
			program, err := frontend.Parse([]byte(
				"func f(x: " + test.source + ") -> Int:\n    return 0\n",
			))
			if err != nil {
				t.Fatal(err)
			}
			name, err := resolveTypeName(&program.Funcs[0].Params[0].Type, "", nil)
			if err != nil || name != test.name {
				t.Fatalf("resolve = %q, %v; want %q", name, err, test.name)
			}
			elem, slice := sliceElemName(name)
			if !slice || elem != test.elem {
				t.Fatalf("split = %q, %v; want %q", elem, slice, test.elem)
			}
		})
	}
	for _, test := range []struct {
		name string
		want bool
	}{
		{"[]u8?", true}, {"[][]u8?", true}, {"[]([]u8?)", false},
		{"[](i32?)", false}, {"[]([]u8?)?", true},
	} {
		_, optional := optionalElemName(test.name)
		if optional != test.want {
			t.Errorf("optional(%q) = %v, want %v", test.name, optional, test.want)
		}
	}
}
