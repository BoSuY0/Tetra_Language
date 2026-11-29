package lower

import (
	"testing"

	"tetra_language/compiler/internal/semantics"
)

func TestCollectionOptionalExplicitLookupV19(t *testing.T) {
	for _, test := range []struct {
		name     string
		program  *semantics.CheckedProgram
		function string
		want     bool
	}{
		{name: "no program"},
		{name: "missing function", program: &semantics.CheckedProgram{}, function: "main"},
		{name: "both flags", function: "main", want: true, program: &semantics.CheckedProgram{
			Funcs: []semantics.CheckedFunc{{Name: "main", ExplicitMemoryRuntimeV2: true,
				CanonicalAggregateReleaseV1: true}},
		}},
		{name: "missing explicit flag", function: "main", program: &semantics.CheckedProgram{
			Funcs: []semantics.CheckedFunc{{Name: "main", CanonicalAggregateReleaseV1: true}},
		}},
		{name: "missing release flag", function: "main", program: &semantics.CheckedProgram{
			Funcs: []semantics.CheckedFunc{{Name: "main", ExplicitMemoryRuntimeV2: true}},
		}},
		{name: "first matching function", function: "main", program: &semantics.CheckedProgram{
			Funcs: []semantics.CheckedFunc{{Name: "main"},
				{Name: "main", ExplicitMemoryRuntimeV2: true, CanonicalAggregateReleaseV1: true}},
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			f := &canonicalReleaseFunction{name: test.function, sourceCheckedProgramV1: test.program}
			if got := f.collectionOptionalExplicitV4(); got != test.want {
				t.Fatalf("unindexed lookup = %t, want %t", got, test.want)
			}
			f.indexCollectionOptionalSourceV19()
			if got := f.collectionOptionalExplicitV4(); got != test.want {
				t.Fatalf("indexed lookup = %t, want %t", got, test.want)
			}
		})
	}
	var f *canonicalReleaseFunction
	if f.collectionOptionalExplicitV4() {
		t.Fatal("nil function selected the explicit path")
	}
}

func TestCollectionOptionalIndexedLookupReadsCurrentFlagsV19(t *testing.T) {
	program := &semantics.CheckedProgram{Funcs: []semantics.CheckedFunc{{
		Name: "main", ExplicitMemoryRuntimeV2: true, CanonicalAggregateReleaseV1: true,
	}}}
	f := &canonicalReleaseFunction{name: "main", sourceCheckedProgramV1: program}
	f.indexCollectionOptionalSourceV19()
	if !f.collectionOptionalExplicitV4() {
		t.Fatal("explicit flags were not found")
	}
	program.Funcs[0].ExplicitMemoryRuntimeV2 = false
	if f.collectionOptionalExplicitV4() {
		t.Fatal("indexed lookup ignored the changed flag")
	}
}
