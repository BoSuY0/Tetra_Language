package compiler_test

import (
	"reflect"
	"testing"

	compiler "tetra_language/compiler"
	"tetra_language/compiler/internal/testkit"
)

func TestTaskEffectConcurrentGroupIsCanonical(t *testing.T) {
	t.Parallel()
	program, err := compiler.Parse([]byte(`
func main() -> Int
uses effects.concurrent:
    return 0
`))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	checked, err := compiler.Check(program)
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	if got := checked.FuncSigs["main"].Effects; !reflect.DeepEqual(got, []string{"actors", "tasks"}) {
		t.Fatalf("effects.concurrent = %#v", got)
	}
}

func TestTaskEffectMustBeDeclaredAtCallBoundary(t *testing.T) {
	t.Parallel()
	testkit.RequireCheckErrorContains(t, `
func task_operation() -> Int
uses tasks:
    return 1

func main() -> Int:
    return task_operation()
`, "effect")
}
