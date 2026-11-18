package selector

import (
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"reflect"
	"testing"
)

func TestResolveExplicitRequests(t *testing.T) {
	index := []Test{
		{Package: "./a", Name: "TestOne", File: "a/one_test.go", Subtests: []string{"first"}},
		{Package: "./a", Name: "TestTwo", File: "a/one_test.go"},
		{Package: "./b", Name: "TestThree", File: "b/three_test.go"},
	}
	for _, tc := range []struct {
		name      string
		selectors []string
		want      []string
		refuse    bool
	}{
		{"name", []string{"TestOne"}, []string{"./a/TestOne"}, false},
		{"subtest", []string{"TestOne/first"}, []string{"./a/TestOne/first"}, false},
		{"file", []string{"a/one_test.go"}, []string{"./a/TestOne", "./a/TestTwo"}, false},
		{"package", []string{"./b"}, []string{"./b/TestThree"}, false},
		{"multiple", []string{"TestThree", "TestOne"}, []string{"./a/TestOne", "./b/TestThree"}, false},
		{"test ID", []string{"./a/TestTwo"}, []string{"./a/TestTwo"}, false},
		{"subtest ID", []string{"./a/TestOne/first"}, []string{"./a/TestOne/first"}, false},
		{"module test ID", []string{"tetra_language/b/TestThree"}, []string{"./b/TestThree"}, false},
		{"unknown test ID", []string{"./b/TestOne"}, nil, true},
		{"dynamic subtest ID", []string{"./a/TestOne/generated"}, nil, true},
		{"unknown", []string{"TestOn"}, nil, true},
		{"dynamic subtest", []string{"TestOne/generated"}, nil, true},
		{"empty package", []string{"./missing"}, nil, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Resolve(index, tc.selectors)
			var refusal *Refusal
			if tc.refuse {
				if !errors.As(err, &refusal) {
					t.Fatalf("expected refusal, got %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			ids := make([]string, 0, len(got))
			for _, test := range got {
				ids = append(ids, test.ID())
			}
			if !reflect.DeepEqual(ids, tc.want) {
				t.Fatalf("got %v, want %v", ids, tc.want)
			}
		})
	}
}

func TestKnownSubtestsFromLiteralTable(t *testing.T) {
	src := `package example
import "testing"
func TestExample(t *testing.T) {
    cases := []struct { name string }{{name: "first case"}, {name: "second"}}
    for _, tc := range cases { t.Run(tc.name, func(t *testing.T) {}) }
    t.Run("literal", func(t *testing.T) { t.Run("nested", func(t *testing.T) {}) })
}`
	file, err := parser.ParseFile(token.NewFileSet(), "example_test.go", src, 0)
	if err != nil {
		t.Fatal(err)
	}
	fn := file.Decls[1].(*ast.FuncDecl)
	want := []string{"first_case", "second", "literal"}
	if got := knownSubtests(fn); !reflect.DeepEqual(got, want) {
		t.Fatalf("knownSubtests = %v, want %v", got, want)
	}
}

func TestKnownSubtestsFromInlineLiteralTable(t *testing.T) {
	src := `package example
import "testing"
func TestExample(t *testing.T) {
    for _, tc := range []struct { name string }{{name: "first"}, {name: "second"}} {
        t.Run(tc.name, func(t *testing.T) {})
    }
}`
	file, err := parser.ParseFile(token.NewFileSet(), "example_test.go", src, 0)
	if err != nil {
		t.Fatal(err)
	}
	fn := file.Decls[1].(*ast.FuncDecl)
	names := knownSubtests(fn)
	index := []Test{{Package: "./p", Name: "TestExample", Subtests: names}}
	selected, err := Resolve(index, []string{"TestExample/first"})
	if err != nil || len(selected) != 1 || selected[0].ID() != "./p/TestExample/first" {
		t.Fatalf("selected=%+v names=%v error=%v", selected, names, err)
	}
	if _, err := Resolve(index, []string{"TestExample/missing"}); err == nil {
		t.Fatal("unnamed inline-table subtest was accepted")
	}
}

func TestRecognizesGoTestNameBoundaries(t *testing.T) {
	for name, want := range map[string]bool{
		"Test": true, "TestMain": true, "TestName": true, "Testname": false,
		"Fuzz": true, "FuzzValue": true, "Fuzzvalue": false,
	} {
		if got := isTest(name); got != want {
			t.Errorf("isTest(%q) = %v, want %v", name, got, want)
		}
	}
}
