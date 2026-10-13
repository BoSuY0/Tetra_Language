package allocplan

import (
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/semantics"
)

const guardedConsumeSourceFixtureV2 = `enum Inner:
    case empty
    case held(island)
func take(value: consume Inner?, flag: Bool) -> Int:
    return 0
func absent(flag: Bool) -> Int
uses alloc, islands, mem:
    unsafe:
        let value: Inner? = none
        return take(value, flag)
func main() -> Int
uses alloc, islands, mem:
    return absent(false)
`

func guardedConsumeSourcePLIRV2(t *testing.T) *plir.Program {
	t.Helper()
	file, err := frontend.ParseFile([]byte(guardedConsumeSourceFixtureV2),
		"guarded-consume-source.tetra")
	if err != nil {
		t.Fatal(err)
	}
	world := &module.World{EntryModule: file.Module, Files: []*frontend.FileAST{file},
		ByModule: map[string]*frontend.FileAST{file.Module: file}}
	checked, err := semantics.CheckWorldOpt(world, semantics.CheckOptions{
		RequireMain: true, CanonicalAggregateReleaseV1: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	program, err := plir.FromCheckedProgram(checked)
	if err != nil {
		t.Fatal(err)
	}
	if err := plir.VerifyProgram(program); err != nil {
		t.Fatal(err)
	}
	return program
}

func guardedConsumeSourceCallV2(t *testing.T, program *plir.Program) *plir.Operation {
	t.Helper()
	for fnIndex := range program.Funcs {
		fn := &program.Funcs[fnIndex]
		if fn.Name != "absent" {
			continue
		}
		for opIndex := range fn.Ops {
			op := &fn.Ops[opIndex]
			if op.Kind == plir.OpCall && op.CallTarget == "take" {
				return op
			}
		}
	}
	t.Fatal("missing checked guarded call")
	return nil
}

func TestGuardedConsumeSourceV2AllocationFreeCallerAndClone(t *testing.T) {
	program := guardedConsumeSourcePLIRV2(t)
	op := guardedConsumeSourceCallV2(t, program)
	if len(op.CallArgDirectLocalsV2) != 2 ||
		op.CallArgDirectLocalsV2[0] != "value" ||
		op.CallArgDirectLocalsV2[1] != "flag" {
		t.Fatalf("checked positional arguments lost: %+v", op.CallArgDirectLocalsV2)
	}
	rows, err := guardedConsumeSourceRowsV2(program)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].Caller != "absent" ||
		rows[0].SourceRootName != "value" || rows[0].SourceRootType != "Inner?" ||
		rows[0].SourceValueID != "local:value" || rows[0].CallTarget != "take" ||
		rows[0].ParamIndex != 0 || rows[0].RootDescriptor == "" ||
		rows[0].Digest == "" {
		t.Fatalf("allocation-free caller has no checked row: %+v", rows)
	}
	if err := verifyGuardedConsumeSourcesForPLIRV2(
		&Plan{GuardedConsumeSourcesV2: rows}, program,
	); err != nil {
		t.Fatal(err)
	}
	cloned := ClonePlan(&Plan{GuardedConsumeSourcesV2: rows})
	cloned.GuardedConsumeSourcesV2[0].SourceRootName = "forged"
	if rows[0].SourceRootName != "value" {
		t.Fatal("cloned guarded source row aliases original plan")
	}
}

func TestGuardedConsumeSourceV2RefusesAmbiguousArguments(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mutate func(*plir.Operation)
	}{
		{"omitted", func(op *plir.Operation) { op.CallArgDirectLocalsV2 = nil }},
		{"reordered", func(op *plir.Operation) {
			op.CallArgDirectLocalsV2[0], op.CallArgDirectLocalsV2[1] =
				op.CallArgDirectLocalsV2[1], op.CallArgDirectLocalsV2[0]
		}},
		{"synthetic-path-masquerade", func(op *plir.Operation) {
			op.CallArgDirectLocalsV2[0] = ""
			op.Inputs = append(op.Inputs, "value")
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			program := guardedConsumeSourcePLIRV2(t)
			tc.mutate(guardedConsumeSourceCallV2(t, program))
			if _, err := guardedConsumeSourceRowsV2(program); err == nil {
				t.Fatal("malformed checked source argument admitted")
			}
		})
	}
	t.Run("source-collision", func(t *testing.T) {
		program := guardedConsumeSourcePLIRV2(t)
		for fnIndex := range program.Funcs {
			fn := &program.Funcs[fnIndex]
			if fn.Name != "absent" {
				continue
			}
			copy := *guardedConsumeSourceCallV2(t, program)
			copy.ID = "forged-duplicate-op"
			fn.Ops = append(fn.Ops, copy)
		}
		if _, err := guardedConsumeSourceRowsV2(program); err == nil {
			t.Fatal("same source/target/parameter produced two rows")
		}
	})
	t.Run("malformed-present-plir-metadata", func(t *testing.T) {
		program := guardedConsumeSourcePLIRV2(t)
		guardedConsumeSourceCallV2(t, program).CallArgDirectLocalsV2 = []string{"value"}
		if err := plir.VerifyProgram(program); err == nil {
			t.Fatal("present positional metadata with wrong arity verified")
		}
	})
}
