package lower

import (
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/memorypipeline"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/semantics"
)

func optionalConsumeReturnIRV4(t *testing.T) (*canonicalReleaseFunction, ir.IRFunc) {
	t.Helper()
	file, err := frontend.ParseFile([]byte(`func identity(old: consume []u8?) -> []u8? uses mem:
    return old
func main() -> Int uses alloc, mem:
    var o: []u8? = core.make_u8(8)
    o = identity(o)
    return 0
`), "optional-return.tetra")
	if err != nil {
		t.Fatal(err)
	}
	world := &module.World{EntryModule: file.Module, Files: []*frontend.FileAST{file},
		ByModule: map[string]*frontend.FileAST{file.Module: file}}
	checked, err := semantics.CheckWorldOpt(world, semantics.CheckOptions{
		RequireMain: true, CanonicalAggregateReleaseV1: true, ExplicitMemoryRuntimeV2: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	state, err := memorypipeline.Build(checked, memorypipeline.Options{Target: "linux-x64"})
	if err != nil {
		t.Fatal(err)
	}
	schedule, err := buildCanonicalReleaseProgram(checked, state.PLIR, state.Plan)
	if err != nil {
		t.Fatal(err)
	}
	result, err := lowerWithVerifiedPlan(checked, state.Plan, Options{
		Target: "linux-x64", CanonicalReleaseLowering: true, PhysicalOwnerTokenABI: true,
	}, schedule)
	if err != nil {
		t.Fatal(err)
	}
	for _, fn := range result.Program.Funcs {
		if fn.Name == "identity" {
			return schedule.functions[fn.Name], fn
		}
	}
	t.Fatal("identity function was not lowered")
	return nil, ir.IRFunc{}
}

func TestOptionalConsumeReturnInputsV4(t *testing.T) {
	for _, mutation := range []string{"unchanged", "payload", "presence", "token", "return_count"} {
		t.Run(mutation, func(t *testing.T) {
			proof, fn := optionalConsumeReturnIRV4(t)
			if err := proof.validateIR(fn); err != nil {
				t.Fatal(err)
			}
			if mutation == "return_count" {
				fn.ReturnSlots--
			} else if mutation != "unchanged" {
				index := len(fn.Instrs) - 1
				for fn.Instrs[index].Kind != ir.IRReturn {
					index--
				}
				offset := map[string]int{"payload": 4, "presence": 2, "token": 1}[mutation]
				if index < offset || fn.Instrs[index-offset].Kind != ir.IRLoadLocal {
					t.Fatal("exact optional return input was not exercised")
				}
				fn.Instrs[index-offset].Local = fn.LocalSlots + 5
			}
			err := proof.validateIR(fn)
			if mutation == "unchanged" && err != nil {
				t.Fatal(err)
			} else if mutation != "unchanged" && err == nil {
				t.Fatal("corrupt optional return input was accepted")
			}
		})
	}
}

func TestPayloadAliasGenerationProofV4(t *testing.T) {
	for _, mutation := range []string{
		"unchanged", "default", "different_view", "different_owner", "missing_transfer",
	} {
		t.Run(mutation, func(t *testing.T) {
			file, err := frontend.ParseFile([]byte(`func fill() -> []u8 uses alloc, mem:
    return core.make_u8(8)
func main() -> Int uses alloc, mem:
    var o: []u8? = fill()
    if let view = o:
        var saved: []u8 = view
        o = none
        saved = fill()
        return saved.len - 8
    return 1
`), "payload-alias.tetra")
			if err != nil {
				t.Fatal(err)
			}
			world := &module.World{EntryModule: file.Module, Files: []*frontend.FileAST{file},
				ByModule: map[string]*frontend.FileAST{file.Module: file}}
			checked, err := semantics.CheckWorldOpt(world, semantics.CheckOptions{
				RequireMain: true, CanonicalAggregateReleaseV1: true, ExplicitMemoryRuntimeV2: true,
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
			var source semantics.CheckedFunc
			for _, fn := range checked.Funcs {
				if fn.Name == "main" {
					source = fn
				}
			}
			found := false
			for _, fn := range program.Funcs {
				if fn.Name != "main" {
					continue
				}
				for _, op := range fn.Ops {
					if op.Kind != plir.OpAssign || len(op.Inputs) != 2 || op.Inputs[0] != "view" {
						continue
					}
					var target canonicalReleaseBinding
					for _, binding := range fn.ReleaseBindings {
						if binding.BirthID == op.ID+":output:0" {
							target.binding, target.localName = binding, "saved"
						}
					}
					switch mutation {
					case "default":
						source.ExplicitMemoryRuntimeV2 = false
					case "different_view":
						op.Inputs[0] = "other"
					case "different_owner":
						op.Inputs[1] = "local:other"
					case "missing_transfer":
						op.ReleaseUses = op.ReleaseUses[1:]
					}
					proved := canonicalPayloadAliasMoveBirthV4(source, fn, op, target)
					if proved != (mutation == "unchanged") {
						t.Fatalf("alias generation proof = %v", proved)
					}
					found = true
				}
			}
			if !found {
				t.Fatal("payload alias generation was not exercised")
			}
		})
	}
}
