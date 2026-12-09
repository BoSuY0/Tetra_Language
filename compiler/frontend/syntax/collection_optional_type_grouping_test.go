package frontend

import (
	"testing"
)

func TestCollectionOptionalTypeGroupingV4(t *testing.T) {
	for _, test := range []struct {
		name, source string
		grouped      bool
		kind         TypeRefKind
	}{
		{"legacy optional slice", "[]u8?", false, TypeRefSlice},
		{"legacy optional collection", "[][]u8?", false, TypeRefSlice},
		{"optional slice elements", "[]([]u8?)", true, TypeRefSlice},
		{"optional scalar elements", "[](Int?)", true, TypeRefSlice},
		{"nested grouping", "[]((Int?))", true, TypeRefSlice},
		{"redundant scalar grouping", "(Int)", false, TypeRefNamed},
		{"optional grouped slice", "([]u8)?", false, TypeRefOptional},
		{"grouped array element", "[2](Int?)", true, TypeRefArray},
	} {
		t.Run(test.name, func(t *testing.T) {
			program, err := Parse([]byte("func f(x: " + test.source + ") -> Int:\n    return 0\n"))
			if err != nil {
				t.Fatal(err)
			}
			ref := program.Funcs[0].Params[0].Type
			if ref.Kind != test.kind || HasGroupedCollectionElementV4(ref) != test.grouped {
				t.Fatalf("type = %#v, want kind %v grouped=%v", ref, test.kind, test.grouped)
			}
			if !test.grouped && ref.Kind != TypeRefNamed && ref.Name != "" {
				t.Fatalf("legacy Name changed: %q", ref.Name)
			}
			if test.source == "[]u8?" &&
				(ref.Elem == nil || ref.Elem.Kind != TypeRefOptional || ref.Elem.Name != "") {
				t.Fatalf("legacy slice/optional tree changed: %#v", ref)
			}
			if test.grouped {
				formatted, ok := FormatGroupedCollectionTypeV4(ref, groupedTypeSpellingV4)
				if !ok || formatted != ref.Name {
					t.Fatalf("grouped formatting = %q, %v; want %q", formatted, ok, ref.Name)
				}
			}
		})
	}
}
