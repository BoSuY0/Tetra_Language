package opt

import (
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/lower"
	"tetra_language/compiler/internal/memorypipeline"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/semantics"
	"tetra_language/compiler/internal/validation"
)

func TestGuardedConsumeOptimizedTransportTraceV2(t *testing.T) {
	const source = `enum Inner:
    case empty
    case held(island, []u8)
func take(value: consume Inner?) -> Int:
    return 0
func absent() -> Int
uses alloc, islands, mem:
    unsafe:
        let value: Inner? = none
        return take(value)
func main() -> Int uses alloc, islands, mem:
    return absent()
`
	file, err := frontend.ParseFile([]byte(source), "guarded-opt.tetra")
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
	build := func(t *testing.T) (*ir.IRProgram, *memorypipeline.State) {
		t.Helper()
		state, err := memorypipeline.Build(checked, memorypipeline.Options{Target: "linux-x64"})
		if err != nil {
			t.Fatal(err)
		}
		result, err := lower.LowerPlannedProgram(checked, state.Plan, lower.Options{
			Target: "linux-x64", CanonicalReleaseLowering: true,
			PhysicalOwnerTokenABI: true,
		})
		if err != nil {
			t.Fatal(err)
		}
		if err := state.ApplyLowering(result.Program, result.Evidence); err != nil {
			t.Fatal(err)
		}
		return result.Program, state
	}
	check := func(t *testing.T, program *ir.IRProgram) {
		t.Helper()
		found := 0
		for _, fn := range program.Funcs {
			if fn.Name != "absent" {
				continue
			}
			for index, call := range fn.Instrs {
				if call.Kind != ir.IRCall || call.Name != "take" {
					continue
				}
				if !ir.VerifyGuardedConsumeTransportV2(fn, index,
					call.GuardedConsumeTransportV2) {
					t.Fatal("optimized guarded call lost exact source-root transport")
				}
				found++
			}
		}
		if found != 1 {
			t.Fatalf("guarded call count=%d, want 1", found)
		}
	}
	passes := RegisteredPasses()
	for _, pass := range passes {
		t.Run(pass.Name, func(t *testing.T) {
			program, state := build(t)
			snapshot, err := state.Snapshot()
			if err != nil {
				t.Fatal(err)
			}
			_, err = NewManager().RunWithOptions(program,
				Options{MemoryFacts: snapshot, OmitDumps: true}, pass)
			if err != nil {
				t.Fatal(err)
			}
			check(t, program)
			if err := validation.ValidateAllocationLowering(state.Plan, program); err != nil {
				t.Fatal(err)
			}
		})
	}
	t.Run("full-pipeline", func(t *testing.T) {
		program, state := build(t)
		snapshot, err := state.Snapshot()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := NewManager().RunWithOptions(program,
			Options{MemoryFacts: snapshot, OmitDumps: true}, passes...); err != nil {
			t.Fatal(err)
		}
		check(t, program)
		if err := validation.ValidateAllocationLowering(state.Plan, program); err != nil {
			t.Fatal(err)
		}
	})
	for _, mutation := range []struct {
		name   string
		change func(*ir.IRInstr)
	}{
		{"stale-call-index", func(call *ir.IRInstr) { call.GuardedConsumeTransportV2.CallIndex-- }},
		{"wrong-root-local", func(call *ir.IRInstr) { call.GuardedConsumeTransportV2.SourceRootLocal++ }},
		{"unflagged-payload", func(call *ir.IRInstr) { call.HasGuardedConsumeTransportV2 = false }},
		{
			"flag-only",
			func(call *ir.IRInstr) { call.GuardedConsumeTransportV2 = ir.IRGuardedConsumeTransportV2{} },
		},
	} {
		for _, pass := range []Pass{BasicScalarPass(), Mem2RegPass()} {
			t.Run(mutation.name+"/"+pass.Name, func(t *testing.T) {
				program, state := build(t)
				for i := range program.Funcs {
					if program.Funcs[i].Name != "absent" {
						continue
					}
					for j := range program.Funcs[i].Instrs {
						call := &program.Funcs[i].Instrs[j]
						if call.Kind == ir.IRCall && call.Name == "take" {
							mutation.change(call)
						}
					}
				}
				snapshot, err := state.Snapshot()
				if err != nil {
					t.Fatal(err)
				}
				if _, err := NewManager().RunWithOptions(program,
					Options{MemoryFacts: snapshot, OmitDumps: true}, pass); err == nil {
					t.Fatal("malformed guarded witness survived scalar pass")
				}
			})
		}
	}
	for _, mutation := range []struct {
		name   string
		change func(*ir.IRInstr)
	}{
		{"semantic-root-descriptor-forgery", func(call *ir.IRInstr) {
			call.GuardedConsumeTransportV2.RootDescriptor = "forged-root"
		}},
		{"semantic-root-name-forgery", func(call *ir.IRInstr) {
			call.GuardedConsumeTransportV2.SourceRootName = "forged-name"
		}},
		{"semantic-root-type-forgery", func(call *ir.IRInstr) {
			call.GuardedConsumeTransportV2.SourceRootType = "forged-type"
		}},
	} {
		t.Run(mutation.name+"-stays-denied", func(t *testing.T) {
			program, state := build(t)
			for i := range program.Funcs {
				if program.Funcs[i].Name != "absent" {
					continue
				}
				for j := range program.Funcs[i].Instrs {
					call := &program.Funcs[i].Instrs[j]
					if call.Kind == ir.IRCall && call.Name == "take" {
						mutation.change(call)
					}
				}
			}
			snapshot, err := state.Snapshot()
			if err != nil {
				t.Fatal(err)
			}
			if _, err := NewManager().RunWithOptions(program,
				Options{MemoryFacts: snapshot, OmitDumps: true}, passes...); err != nil {
				t.Fatal(err)
			}
			if err := validation.ValidateAllocationLowering(state.Plan, program); err == nil {
				t.Fatal("physical witness was treated as checked semantic authority")
			}
		})
	}
	t.Run("coherent-other-local-base-stays-denied", func(t *testing.T) {
		program, state := build(t)
		found := false
		for fnIndex := range program.Funcs {
			fn := &program.Funcs[fnIndex]
			if fn.Name != "absent" {
				continue
			}
			for callIndex := range fn.Instrs {
				call := &fn.Instrs[callIndex]
				if call.Kind != ir.IRCall || call.Name != "take" {
					continue
				}
				witness := &call.GuardedConsumeTransportV2
				oldBase, newBase := witness.SourceRootLocal, fn.LocalSlots
				if oldBase+witness.RootSlots > len(fn.LocalScalarKinds) {
					t.Fatal("missing original root scalar layout")
				}
				fn.LocalScalarKinds = append(fn.LocalScalarKinds,
					fn.LocalScalarKinds[oldBase:oldBase+witness.RootSlots]...)
				fn.LocalSlots += witness.RootSlots
				stores := 0
				for index := 0; index < witness.SourceLoadIndex; index++ {
					instr := &fn.Instrs[index]
					if instr.Kind == ir.IRStoreLocal && instr.Local >= oldBase &&
						instr.Local < oldBase+witness.RootSlots {
						instr.Local += newBase - oldBase
						stores++
					}
				}
				if stores < witness.RootSlots {
					t.Fatal("other-base mutation lacks full source stores")
				}
				for slot := 0; slot < witness.RootSlots; slot++ {
					load := &fn.Instrs[witness.SourceLoadIndex+slot]
					if load.Kind != ir.IRLoadLocal || load.Local != oldBase+slot {
						t.Fatal("other-base mutation lacks consecutive source loads")
					}
					load.Local = newBase + slot
				}
				witness.SourceRootLocal = newBase
				if !ir.VerifyGuardedConsumeTransportV2(*fn, callIndex, *witness) {
					t.Fatal("coherent other-base transport did not pass its local IR proof")
				}
				found = true
			}
		}
		if !found {
			t.Fatal("missing guarded call")
		}
		snapshot, err := state.Snapshot()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := NewManager().RunWithOptions(program,
			Options{MemoryFacts: snapshot, OmitDumps: true}, passes...); err != nil {
			t.Fatal(err)
		}
		if err := validation.ValidateAllocationLowering(state.Plan, program); err == nil {
			t.Fatal("different physical root base acquired checked source authority")
		}
	})
}
