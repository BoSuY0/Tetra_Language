package lower

import (
	"testing"

	"tetra_language/compiler/internal/allocplan"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

func TestGlobalOwnedCollectionTransferV8SourceProof(t *testing.T) {
	file, err := frontend.ParseFile([]byte(`func main() -> Int:
    let bytes: []u8 = fresh()
    let box: Box = Box(value: bytes)
    storage[0] = box
    return 0
`), "collection-v8.tetra")
	if err != nil {
		t.Fatal(err)
	}
	body := file.Funcs[0].Body
	source := releaseSource(body[2].Pos())
	for _, row := range []struct {
		name, source, path, owner string
		want                      bool
	}{
		{"exact", source, "value", "bytes", true},
		{"changed_source", "collection-v8.tetra:99:1", "value", "bytes", false},
		{"changed_field", source, "other", "bytes", false},
		{"changed_owner", source, "value", "borrowed", false},
	} {
		t.Run(row.name, func(t *testing.T) {
			got := globalCollectionLiteralLeafV8(body, row.source, row.path, row.owner)
			if got != row.want {
				t.Fatalf("source proof = %t, want %t", got, row.want)
			}
		})
	}
}

func TestGlobalOwnedCollectionTransferV8ExplicitSelector(t *testing.T) {
	for _, row := range []struct {
		name                string
		explicit, canonical bool
	}{
		{"default", false, false},
		{"auto", false, true},
		{"incomplete", true, false},
	} {
		t.Run(row.name, func(t *testing.T) {
			l := &lowerer{canonicalRelease: &canonicalReleaseFunction{
				name: "app.main",
				sourceCheckedProgramV1: &semantics.CheckedProgram{
					Funcs: []semantics.CheckedFunc{{Name: "app.main",
						ExplicitMemoryRuntimeV2:     row.explicit,
						CanonicalAggregateReleaseV1: row.canonical}},
				},
			}}
			binding := canonicalReleaseBinding{
				binding: releasecontract.ReleaseBindingV1{TypeName: "[]u8"},
			}
			if l.globalCollectionLeafSourceV8(allocplan.ReleasePlanV1{},
				semantics.CollectionOwnedLeafLayoutV1{TypeName: "[]u8", Path: "value"}, binding) {
				t.Fatal("unchecked route selected new collection source authority")
			}
		})
	}
}
