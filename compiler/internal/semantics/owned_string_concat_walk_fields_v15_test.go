package semantics

import (
	"reflect"
	"slices"
	"sync"
	"testing"

	"tetra_language/compiler/internal/frontend"
)

func ownedStringConcatWalkFieldNamesV15(structType reflect.Type) []string {
	var names []string
	for _, index := range ownedStringConcatWalkFieldsV15(structType) {
		names = append(names, structType.Field(index).Name)
	}
	return names
}

func TestOwnedStringConcatWalkFieldsListSyntaxHoldersV15(t *testing.T) {
	type inert struct {
		Line int
		Name string
	}
	type inertNest struct {
		At    inert
		Spans []inert
		Grid  [][]int
	}
	// A struct can hold itself only through a slice or a pointer.
	type inertChain struct {
		Name string
		Next []inertChain
	}
	type workChain struct {
		Next []workChain
		Node frontend.Expr
	}
	type deepWork struct {
		Inner struct{ Decls [][]*frontend.FuncDecl }
	}
	type hiddenWork struct {
		Name string
		node frontend.Expr
	}
	_ = hiddenWork{}.node
	type local struct {
		Count    int
		Names    []string
		Text     string
		Table    map[string]frontend.Expr
		Pair     [2]frontend.Expr
		hidden   *frontend.FuncDecl
		At       frontend.Position
		Spans    []frontend.Position
		Grid     [][]int
		Inert    inertNest
		Inerts   [][]inertNest
		Chain    inertChain
		Chains   []inertChain
		Hidden   hiddenWork
		Node     frontend.Expr
		Decl     *frontend.FuncDecl
		Text2    *string
		Capture  frontend.ClosureCapture
		Ident    frontend.IdentExpr
		Func     frontend.FuncDecl
		Body     []frontend.Stmt
		Captures []frontend.ClosureCapture
		Idents   []frontend.IdentExpr
		Decls    []*frontend.FuncDecl
		Blocks   [][]frontend.Stmt
		Work     workChain
		Works    []workChain
		Deep     deepWork
		Type     frontend.TypeRef
	}
	_ = local{}.hidden
	cases := map[reflect.Type][]string{
		reflect.TypeOf(local{}): {
			"Node", "Decl", "Text2", "Capture", "Ident", "Func", "Body", "Captures", "Idents",
			"Decls", "Blocks", "Work", "Works", "Deep", "Type",
		},
		reflect.TypeOf(frontend.FuncDecl{}): {
			"TypeParamBounds", "ReturnType", "Throws", "Params", "SemanticClauses", "Body",
		},
		reflect.TypeOf(frontend.ClosureExpr{}):    {"Decl", "Captures"},
		reflect.TypeOf(frontend.ClosureCapture{}): {"Type"},
		reflect.TypeOf(frontend.LetStmt{}):        {"Type", "Value"},
		reflect.TypeOf(frontend.CallExpr{}):       {"TypeArgs", "Args"},
		reflect.TypeOf(frontend.IdentExpr{}):      nil,
		reflect.TypeOf(frontend.Position{}):       nil,
		reflect.TypeOf(inertChain{}):              nil,
		reflect.TypeOf(workChain{}):               {"Next", "Node"},
		reflect.TypeOf(struct{}{}):                nil,
	}
	for structType, want := range cases {
		if got := ownedStringConcatWalkFieldNamesV15(structType); !slices.Equal(got, want) {
			t.Errorf("%s: walk fields %q, want %q", structType, got, want)
		}
	}
}

// ownedStringConcatWalkWorkTypesV15 returns every type reachable from roots
// with whether a walker that enters a value of it can do anything. It is the
// smallest answer that agrees with the kind switch the walkers share: it
// starts from "nothing holds work" and adds a type only when the switch gives
// a reason, until nothing changes.
func ownedStringConcatWalkWorkTypesV15(roots ...reflect.Type) map[reflect.Type]bool {
	work := map[reflect.Type]bool{}
	var collect func(reflect.Type)
	collect = func(valueType reflect.Type) {
		if _, known := work[valueType]; known {
			return
		}
		work[valueType] = false
		switch valueType.Kind() {
		case reflect.Pointer, reflect.Slice:
			collect(valueType.Elem())
		case reflect.Struct:
			for index := 0; index < valueType.NumField(); index++ {
				collect(valueType.Field(index).Type)
			}
		}
	}
	for _, root := range roots {
		collect(root)
	}
	acted := map[reflect.Type]bool{
		reflect.TypeOf(frontend.FuncDecl{}):       true,
		reflect.TypeOf(frontend.IdentExpr{}):      true,
		reflect.TypeOf(frontend.ClosureCapture{}): true,
	}
	for changed := true; changed; {
		changed = false
		for valueType, holds := range work {
			if holds {
				continue
			}
			switch valueType.Kind() {
			case reflect.Interface, reflect.Pointer:
				holds = true
			case reflect.Slice:
				holds = work[valueType.Elem()]
			case reflect.Struct:
				holds = acted[valueType]
				for index := 0; index < valueType.NumField(); index++ {
					field := valueType.Field(index)
					holds = holds || field.IsExported() && work[field.Type]
				}
			}
			if holds {
				work[valueType], changed = true, true
			}
		}
	}
	return work
}

// The list of a struct type must be exactly its exported fields that hold
// work, for every struct type a syntax tree can contain.
func TestOwnedStringConcatWalkFieldsAreTheFieldsWithWorkV15(t *testing.T) {
	work := ownedStringConcatWalkWorkTypesV15(
		reflect.TypeOf(frontend.FileAST{}), reflect.TypeOf(frontend.FuncDecl{}),
		reflect.TypeOf(frontend.ClosureExpr{}), reflect.TypeOf(frontend.CallExpr{}),
		reflect.TypeOf(frontend.LetStmt{}), reflect.TypeOf(frontend.StructLitExpr{}),
		reflect.TypeOf(frontend.TestDecl{}),
	)
	structs, listedFields, leftOut := 0, 0, 0
	for structType := range work {
		if structType.Kind() != reflect.Struct {
			continue
		}
		structs++
		var want []int
		for index := 0; index < structType.NumField(); index++ {
			field := structType.Field(index)
			if !field.IsExported() {
				continue
			}
			if work[field.Type] {
				want = append(want, index)
				continue
			}
			switch field.Type.Kind() {
			case reflect.Struct, reflect.Slice:
				leftOut++
			}
		}
		got := ownedStringConcatWalkFieldsV15(structType)
		if !slices.Equal(got, want) {
			t.Errorf("%s: walk fields %v, want %v", structType, got, want)
		}
		listedFields += len(got)
	}
	if structs < 20 || listedFields < 40 {
		t.Fatalf("checked only %d struct types with %d listed fields", structs, listedFields)
	}
	// The source positions alone are more than this.
	if leftOut < 20 {
		t.Fatalf("only %d struct or slice fields hold no work", leftOut)
	}
	if work[reflect.TypeOf(frontend.Position{})] || !work[reflect.TypeOf(frontend.TypeRef{})] {
		t.Fatal("a position must hold no work and a type reference must hold some")
	}
}

func TestOwnedStringConcatWalkFieldsAreStableAcrossGoroutinesV15(t *testing.T) {
	type fresh struct {
		Node frontend.Expr
		Name string
		Body []frontend.Stmt
	}
	structType := reflect.TypeOf(fresh{})
	results := make([][]int, 16)
	var group sync.WaitGroup
	for index := range results {
		group.Add(1)
		go func() {
			defer group.Done()
			results[index] = ownedStringConcatWalkFieldsV15(structType)
		}()
	}
	group.Wait()
	for index, got := range results {
		if !slices.Equal(got, []int{0, 2}) {
			t.Fatalf("goroutine %d: walk fields %v, want [0 2]", index, got)
		}
		if &got[0] != &results[0][0] {
			t.Fatalf("goroutine %d got its own list", index)
		}
	}
}
