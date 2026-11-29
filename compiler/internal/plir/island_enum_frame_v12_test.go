package plir

import (
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/semantics"
)

const namedNestedIslandPLIRSourceV12 = `enum Inner:
    case held(island)
    case empty
enum Frame:
    case value(Inner)
    case empty
func sink(value: consume Frame) -> Int:
    return 0
func main() -> Int uses alloc, islands, mem:
    unsafe:
        let inner: Inner = Inner.held(core.island_new(64))
        let frame: Frame = Frame.value(inner)
        return sink(frame)
`

func TestNamedNestedIslandSourceV12(t *testing.T) {
	for _, explicit := range []bool{false, true} {
		name := "auto"
		if explicit {
			name = "explicit"
		}
		t.Run(name, func(t *testing.T) {
			program := namedNestedIslandProgramV12(t, explicit)
			caller, callee, call := namedNestedIslandCallV12(t, program)
			proof, binding, err := CheckedNamedNestedIslandSourceV12(
				*caller, *callee, *call, program.ReleaseDescriptorPool,
			)
			if err != nil {
				t.Fatal(err)
			}
			if len(proof.Leaves) != 1 || proof.Leaves[0].Path != "value.0.held.0" ||
				binding.ValueID != "local:inner.held.0" ||
				call.GuardedCallExplicitV2 != explicit {
				t.Fatalf("named nested proof changed: proof=%+v binding=%+v call=%+v",
					proof, binding, call)
			}
		})
	}
	for _, mutation := range []struct {
		name   string
		change func(*testing.T, *Program)
	}{
		{
			name: "assignment-output",
			change: func(t *testing.T, program *Program) {
				caller, _, _ := namedNestedIslandCallV12(t, program)
				for index := range caller.Ops {
					if caller.Ops[index].Kind == OpAssign {
						caller.Ops[index].Outputs[0] = "frame.changed"
						return
					}
				}
				t.Fatal("assignment not found")
			},
		},
		{
			name: "view-origin",
			change: func(t *testing.T, program *Program) {
				caller, _, _ := namedNestedIslandCallV12(t, program)
				for index := range caller.Values {
					if caller.Values[index].Kind == ValueView {
						caller.Values[index].Provenance.Root = "local:changed"
						return
					}
				}
				t.Fatal("view not found")
			},
		},
		{
			name: "call-root",
			change: func(t *testing.T, program *Program) {
				_, _, call := namedNestedIslandCallV12(t, program)
				call.CallArgDirectLocalsV2[0] = "inner"
			},
		},
		{
			name: "callee-return",
			change: func(t *testing.T, program *Program) {
				_, callee, _ := namedNestedIslandCallV12(t, program)
				callee.Ops[0].Inputs[0] = "1"
			},
		},
	} {
		t.Run(mutation.name, func(t *testing.T) {
			program := namedNestedIslandProgramV12(t, true)
			mutation.change(t, program)
			if err := VerifyProgram(program); err == nil {
				t.Fatal("changed named nested Island source was accepted")
			}
		})
	}
}

func namedNestedIslandProgramV12(t *testing.T, explicit bool) *Program {
	t.Helper()
	file, err := frontend.ParseFile(
		[]byte(namedNestedIslandPLIRSourceV12), "named-nested-island.tetra",
	)
	if err != nil {
		t.Fatal(err)
	}
	checked, err := semantics.CheckWorldOpt(&module.World{
		EntryModule: file.Module,
		Files:       []*frontend.FileAST{file},
		ByModule:    map[string]*frontend.FileAST{file.Module: file},
	}, semantics.CheckOptions{
		RequireMain: true, CanonicalAggregateReleaseV1: true,
		ExplicitMemoryRuntimeV2: explicit,
	})
	if err != nil {
		t.Fatal(err)
	}
	program, err := FromCheckedProgram(checked)
	if err != nil {
		t.Fatal(err)
	}
	if err := VerifyProgram(program); err != nil {
		t.Fatal(err)
	}
	return program
}

func namedNestedIslandCallV12(
	t *testing.T,
	program *Program,
) (*Function, *Function, *Operation) {
	t.Helper()
	var caller, callee *Function
	for index := range program.Funcs {
		switch program.Funcs[index].Name {
		case "main":
			caller = &program.Funcs[index]
		case "sink":
			callee = &program.Funcs[index]
		}
	}
	if caller == nil || callee == nil {
		t.Fatal("named nested Island functions not found")
	}
	for index := range caller.Ops {
		if caller.Ops[index].NamedNestedIslandV12 {
			return caller, callee, &caller.Ops[index]
		}
	}
	t.Fatal("named nested Island call not found")
	return nil, nil, nil
}
