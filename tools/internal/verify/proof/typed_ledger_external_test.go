package proof

import (
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"testing"
)

func TestTypedEntryLedgerExternalCallbacks(t *testing.T) {
	for _, tc := range []struct {
		name, source string
		want         bool
	}{
		{"no error method", "package external\ntype Value struct{}\n", true},
		{"error method", "package external\ntype E struct{}\n" +
			"func (E) Error() string { return \"\" }\n", false},
		{"error interface", "package external\ntype E interface { Error() string }\n", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "external.go"), []byte(tc.source), 0o600); err != nil {
				t.Fatal(err)
			}
			scan := &TypedProcessClassifier{packages: map[string]listedPackage{
				"example/external": {ImportPath: "example/external", Dir: dir,
					GoFiles: []string{"external.go"}},
			}}
			if got := scan.externalErrorCallbacksAbsent(); got != tc.want {
				t.Fatalf("external error methods absent = %t", got)
			}
		})
	}
	foreign := types.NewPackage("example/external", "external")
	named := types.NewNamed(types.NewTypeName(token.NoPos, foreign, "Value", nil),
		types.NewStruct(nil, nil), nil)
	receiver := types.NewVar(token.NoPos, foreign, "", named)
	sig := types.NewSignatureType(receiver, nil, nil, types.NewTuple(), types.NewTuple(), false)
	named.AddMethod(types.NewFunc(token.NoPos, foreign, "MarshalJSON", sig))
	scan := &TypedProcessClassifier{packages: map[string]listedPackage{
		"example/external": {ImportPath: "example/external"},
	}}
	if _, err := scan.ledgerTypeMethods(nil, named, "MarshalJSON"); err == nil {
		t.Fatal("accepted an unscanned external marshaler")
	}
	if scan.externalErrorCallbacksAbsent() {
		t.Fatal("accepted an external package with no error sources")
	}
}
