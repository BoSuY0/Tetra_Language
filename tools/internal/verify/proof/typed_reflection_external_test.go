package proof

import (
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"testing"
)

func TestReflectionExternalGenericMethod(t *testing.T) {
	dir := t.TempDir()
	source := `package generic
type Interface[T any] interface { UniqueExternalFixture(T) }
type Holder[T any] struct { Interface[T] }
`
	if err := os.WriteFile(filepath.Join(dir, "generic.go"), []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	project := types.NewPackage("tetra_language/compiler/model", "model")
	arg := types.NewNamed(types.NewTypeName(token.NoPos, project, "Arg", nil),
		types.Typ[types.Int], nil)
	params := types.NewTuple(types.NewVar(token.NoPos, project, "", arg))
	method := types.NewFunc(token.NoPos, project, "UniqueExternalFixture",
		types.NewSignatureType(nil, nil, nil, params, nil, false))
	iface := types.NewInterfaceType([]*types.Func{method}, nil).Complete()
	named := types.NewNamed(types.NewTypeName(token.NoPos, project, "Open", nil), iface, nil)
	scan := &TypedProcessClassifier{packages: map[string]listedPackage{
		"external/generic": {ImportPath: "external/generic", Dir: dir, GoFiles: []string{"generic.go"}},
	}}
	if _, known := scan.reflectionInterface(named, map[types.Type]bool{}); known {
		t.Fatal("accepted a generic external implementer")
	}
	if !scan.externalNames["UniqueExternalFixture"] {
		t.Fatal("external generic interface method was not indexed")
	}
	scan = &TypedProcessClassifier{packages: map[string]listedPackage{
		"external/generic": {ImportPath: "external/generic", Dir: dir, CgoFiles: []string{"generic.go"}},
	}}
	if _, known := scan.reflectionInterface(named, map[types.Type]bool{}); known ||
		!scan.externalNames["UniqueExternalFixture"] {
		t.Fatal("accepted an external generic method from a cgo source")
	}
	scan = &TypedProcessClassifier{packages: map[string]listedPackage{
		"external/generic": {ImportPath: "external/generic", Dir: dir},
	}}
	if _, known := scan.reflectionInterface(named, map[types.Type]bool{}); known {
		t.Fatal("accepted an external package with no method sources")
	}
}
