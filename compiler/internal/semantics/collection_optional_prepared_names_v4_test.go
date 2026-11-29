package semantics

import (
	"testing"

	"tetra_language/compiler/internal/frontend"
)

func TestCollectionOptionalPreparedNamesV4(t *testing.T) {
	for _, test := range []struct {
		name     string
		explicit bool
	}{
		{"default", false}, {"explicit_v2", true},
	} {
		t.Run(test.name, func(t *testing.T) {
			program, err := frontend.Parse([]byte(`func main() -> Int uses alloc, mem:
    let xs: []([]u8?) = core.collection_new<[]u8?>(1)
    return 0
`))
			if err != nil {
				t.Fatal(err)
			}
			types := baseTypes()
			fn := program.Funcs[0]
			err = prepareCollectionOptionalLocalTypesV4(fn, types, "", nil, CheckOptions{
				CanonicalAggregateReleaseV1: true, ExplicitMemoryRuntimeV2: test.explicit,
			}, newScopeInfo())
			if err != nil {
				t.Fatal(err)
			}
			stmt := fn.Body[0].(*frontend.LetStmt)
			name, err := inferExprTypeForDecl(stmt.Value, nil, nil, nil, types, "", nil)
			if !test.explicit {
				if err == nil {
					t.Fatal("default inference admitted an optional element")
				}
				return
			}
			if err != nil || name != "[]([]u8?)" {
				t.Fatalf("prepared inference = %q, %v", name, err)
			}
			if _, optional := optionalElemName(name); optional {
				t.Fatal("collection of optionals became an optional slice")
			}
			info := types[name]
			if info == nil || info.Kind != TypeSlice || info.ElemType != "[]u8?" ||
				info.CollectionElement == nil || info.CollectionElement.OptionalV4 == nil {
				t.Fatal("prepared optional element layout missing")
			}
		})
	}
}
