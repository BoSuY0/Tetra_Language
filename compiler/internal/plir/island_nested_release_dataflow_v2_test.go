package plir

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

func TestNestedIslandDirectNoneOverwriteHasOneOldDropV2(t *testing.T) {
	const source = `enum Inner:
    case empty
    case held(island)
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        var value: Inner? = Inner.held(core.island_new(64))
        value = none
        value = none
        return 0
`
	program := dataflowBlockLocalProgram(t, source, true)
	fn := findFunction(t, program, "main")
	if fn.ReleaseUnsupported != nil {
		t.Fatalf("none overwrite quarantined: %+v", fn.ReleaseUnsupported)
	}
	produces, drops, overwriteDrops := 0, 0, 0
	for _, op := range fn.Ops {
		for _, use := range op.ReleaseUses {
			switch use.Role {
			case ReleaseUseProduce:
				produces++
			case ReleaseUseDrop:
				drops++
				if strings.Contains(op.Note, "overwrite drops previous value") {
					overwriteDrops++
				}
			}
		}
	}
	if produces != 1 || drops != 1 || overwriteDrops != 1 {
		t.Fatalf("nested none lifecycle produce/drop/overwrite = %d/%d/%d",
			produces, drops, overwriteDrops)
	}
	if err := VerifyProgram(program); err != nil {
		t.Fatal(err)
	}
}

func TestNestedIslandCheckedInactiveOverwriteHasOneOldDropV2(t *testing.T) {
	const source = `enum Inner:
    case empty
    case held(island)
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        var value: Inner? = Inner.held(core.island_new(64))
        value = Inner.empty
        value = Inner.empty
        return 0
`
	program := dataflowBlockLocalProgram(t, source, true)
	fn := findFunction(t, program, "main")
	if fn.ReleaseUnsupported != nil {
		t.Fatalf("checked inactive overwrite quarantined: %+v", fn.ReleaseUnsupported)
	}
	produces, drops, transfers := 0, 0, 0
	for _, op := range fn.Ops {
		for _, use := range op.ReleaseUses {
			switch use.Role {
			case ReleaseUseProduce:
				produces++
			case ReleaseUseDrop:
				drops++
			case ReleaseUseTransfer:
				transfers++
			}
		}
	}
	if produces != 1 || drops != 1 || transfers != 0 {
		t.Fatalf("inactive overwrite produce/drop/transfer = %d/%d/%d",
			produces, drops, transfers)
	}
	if err := VerifyProgram(program); err != nil {
		t.Fatal(err)
	}
}

func TestNestedIslandZeroOwnerOverwriteAllowsNewRootObservationV2(t *testing.T) {
	for _, test := range []struct {
		name, cases, rhs string
	}{
		{"none", "    case empty\n    case held(island)", "none"},
		{"empty-zero", "    case empty\n    case held(island)", "Inner.empty"},
		{"empty-one", "    case held(island)\n    case empty", "Inner.empty"},
	} {
		t.Run(test.name, func(t *testing.T) {
			source := "enum Inner:\n" + test.cases + `
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        var value: Inner? = Inner.held(core.island_new(64))
        value = ` + test.rhs + `
        if let inner = value:
            return 0
        return 1
`
			program := dataflowBlockLocalProgram(t, source, true)
			fn := findFunction(t, program, "main")
			if fn.ReleaseUnsupported != nil {
				t.Fatalf("zero-owner observation quarantined: %+v", fn.ReleaseUnsupported)
			}
			if err := VerifyProgram(program); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestNestedIslandZeroOwnerRebindRejectsMutationsV2(t *testing.T) {
	const source = `enum Inner:
    case empty
    case held(island)
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        var value: Inner? = Inner.held(core.island_new(64))
        value = Inner.empty
        if let inner = value:
            return 0
        return 1
`
	tests := []struct {
		name string
		edit func(*Function, int, int, int)
	}{
		{"wrong-root", func(fn *Function, _, _, marker int) {
			fn.Ops[marker].Outputs[0] = "other"
		}},
		{"wrong-case", func(fn *Function, rhs, _, _ int) {
			fn.Ops[rhs].Inputs[0] = "zero_sum:enum:Inner.other:0"
		}},
		{"wrong-type", func(fn *Function, rhs, _, _ int) {
			fn.Ops[rhs].Inputs[0] = "zero_sum:enum:Other.empty:0"
		}},
		{"wrong-ordinal", func(fn *Function, rhs, _, _ int) {
			fn.Ops[rhs].Inputs[0] = "zero_sum:enum:Inner.empty:1"
		}},
		{"wrong-source", func(fn *Function, _, _, marker int) {
			fn.Ops[marker].Source = "forged.tetra:90:1"
		}},
		{"wrong-binding", func(fn *Function, _, drop, _ int) {
			fn.Ops[drop].ReleaseUses[0].BindingID = "binding:forged"
		}},
		{"hidden-birth", func(fn *Function, _, drop, marker int) {
			use := fn.Ops[drop].ReleaseUses[0]
			use.Role = ReleaseUseProduce
			fn.Ops[marker].ReleaseUses = append(fn.Ops[marker].ReleaseUses, use)
		}},
		{"generic-assignment", func(fn *Function, _, _, marker int) {
			fn.Ops[marker].Note = "local assignment"
		}},
		{"missing-marker", func(fn *Function, _, _, marker int) {
			id := fn.Ops[marker].ID
			fn.Ops = append(fn.Ops[:marker], fn.Ops[marker+1:]...)
			for block := range fn.Blocks {
				for index, candidate := range fn.Blocks[block].Ops {
					if candidate == id {
						fn.Blocks[block].Ops = append(
							fn.Blocks[block].Ops[:index], fn.Blocks[block].Ops[index+1:]...,
						)
					}
				}
			}
		}},
		{"reordered-marker", func(fn *Function, _, drop, marker int) {
			if fn.Ops[drop].Block != fn.Ops[marker].Block {
				return
			}
			for block := range fn.Blocks {
				for index, id := range fn.Blocks[block].Ops {
					if id == fn.Ops[marker].ID && index > 0 {
						fn.Blocks[block].Ops[index-1], fn.Blocks[block].Ops[index] =
							fn.Blocks[block].Ops[index], fn.Blocks[block].Ops[index-1]
					}
				}
			}
		}},
		{"duplicate-marker", func(fn *Function, _, _, marker int) {
			copy := fn.Ops[marker]
			copy.ID += ":duplicate"
			fn.Ops = append(fn.Ops, copy)
			for block := range fn.Blocks {
				for index, id := range fn.Blocks[block].Ops {
					if id == fn.Ops[marker].ID {
						fn.Blocks[block].Ops = append(
							fn.Blocks[block].Ops[:index+1],
							append([]string{copy.ID}, fn.Blocks[block].Ops[index+1:]...)...,
						)
						return
					}
				}
			}
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			program := dataflowBlockLocalProgram(t, source, true)
			function := -1
			for index := range program.Funcs {
				if program.Funcs[index].Name == "main" {
					function = index
				}
			}
			if function < 0 {
				t.Fatal("missing main function")
			}
			fn := &program.Funcs[function]
			rhs, drop, marker := -1, -1, -1
			for index, op := range fn.Ops {
				switch op.Note {
				case nestedIslandZeroRHSNoteV2:
					rhs = index
				case "owned overwrite drops previous value after RHS evaluation":
					drop = index
				case nestedIslandZeroRootRebindNoteV2:
					marker = index
				}
			}
			if rhs < 0 || drop < 0 || marker < 0 {
				t.Fatalf("missing ordered rebind: rhs/drop/marker = %d/%d/%d", rhs, drop, marker)
			}
			test.edit(fn, rhs, drop, marker)
			if err := VerifyProgram(program); err == nil {
				t.Fatal("mutated zero-owner rebind was accepted")
			}
		})
	}
}

func TestNestedIslandNoneOverwriteRejectsLiveAliasV2(t *testing.T) {
	const source = `enum Inner:
    case empty
    case held(island)
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        var value: Inner? = Inner.held(core.island_new(64))
        let alias: Inner? = value
        value = none
        drop(alias)
        return 0
`
	file, err := frontend.ParseFile([]byte(source), "nested-alias.tetra")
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
	_, err = FromCheckedProgram(checked)
	if err == nil || !strings.Contains(err.Error(), "live alias") {
		t.Fatalf("live alias overwrite error = %v", err)
	}
}

func TestNestedIslandEmptyOverwriteRejectsSavedOldAliasObservationV2(t *testing.T) {
	const source = `enum Inner:
    case empty
    case held(island)
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        var value: Inner? = Inner.held(core.island_new(64))
        let old: Inner? = value
        value = Inner.empty
        if let stale = old:
            return 1
        return 0
`
	file, err := frontend.ParseFile([]byte(source), "saved-old-alias.tetra")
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
	_, err = FromCheckedProgram(checked)
	if err == nil || !strings.Contains(err.Error(), "live alias") {
		t.Fatalf("saved old alias observation error = %v", err)
	}
}

func TestNestedIslandResultBindingsRejectMissingAuthorityV2(t *testing.T) {
	const source = `enum Inner:
    case first(island)
    case second(island)
func create(flag: Bool) -> Inner?
uses alloc, islands, mem:
    unsafe:
        if flag:
            return Inner.first(core.island_new(64))
        return Inner.second(core.island_new(64))
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let value: Inner? = create(true)
        drop(value)
        return 0
`
	for _, mutation := range []string{"none", "produce", "drop"} {
		t.Run(mutation, func(t *testing.T) {
			program := dataflowBlockLocalProgram(t, source, true)
			fn := findFunction(t, program, "main")
			if fn.ReleaseUnsupported != nil || len(fn.ReleaseBindings) != 2 {
				t.Fatalf("nested result bindings = %+v, quarantine = %+v",
					fn.ReleaseBindings, fn.ReleaseUnsupported)
			}
			paths := map[string]bool{}
			for _, binding := range fn.ReleaseBindings {
				if binding.TypeName != "island" || len(binding.Tokens) != 0 ||
					len(binding.DropFlags) != 0 {
					t.Fatalf("nested Island has non-capability authority: %+v", binding)
				}
				paths[binding.ValueID] = true
			}
			if !paths["local:value.value.first.0"] || !paths["local:value.value.second.0"] {
				t.Fatalf("nested possible result paths = %+v", paths)
			}
			changed := mutation == "none"
			for index := range fn.Ops {
				for useIndex, use := range fn.Ops[index].ReleaseUses {
					if changed || string(use.Role) != mutation {
						continue
					}
					fn.Ops[index].ReleaseUses = append(
						fn.Ops[index].ReleaseUses[:useIndex],
						fn.Ops[index].ReleaseUses[useIndex+1:]...,
					)
					changed = true
					break
				}
			}
			if !changed {
				t.Fatal("mutation found no nested authority")
			}
			err := verifyCanonicalReleaseLifecycleWithDescriptorsV1(
				fn, releaseDescriptorsInPool(program.ReleaseDescriptorPool))
			if mutation == "none" && err != nil || mutation != "none" && err == nil {
				t.Fatalf("nested PLIR authority = %v", err)
			}
		})
	}
}

func TestNestedSumAggregateDoesNotReadInactiveReturnLeafV2(t *testing.T) {
	const owner = "$return.value.packed.0.inner.value.first.0"
	fn := Function{Summary: &FunctionSummary{ReturnReleaseDescriptor: &ReleaseDescriptorRefV1{
		DescriptorID: "outer",
	}}}
	binding := ReleaseBindingV1{ValueID: "local:" + owner}
	descriptors := map[string]releasecontract.ReleaseDescriptorV1{
		"outer": {
			ID: "outer", Layout: releasecontract.ReleaseLayoutShapeV1{
				Kind: releasecontract.ReleaseLayoutOptional,
			},
			Action: releasecontract.ReleaseActionV1{Kind: releasecontract.ReleaseActionChildren},
		},
	}
	base := Operation{
		Kind: OpAggregate, Note: sumAggregateBirthNoteV1,
		Inputs: []string{"$return.value.packed.0"}, Outputs: []string{"$return.value"},
	}
	for _, test := range []struct {
		name  string
		edit  func(*Operation)
		state releaseStateV1
		want  bool
	}{
		{"inactive-ancestor", nil, releaseUnbornV1, true},
		{"released-ancestor", nil, releaseReleasedV1, false},
		{"mixed-ancestor", nil, releaseUnbornV1 | releaseReleasedV1, false},
		{"exact-leaf", func(op *Operation) { op.Inputs[0] = "local:" + owner }, releaseUnbornV1, false},
		{
			"unrelated-output",
			func(op *Operation) { op.Outputs[0] = "$return.other" },
			releaseUnbornV1,
			false,
		},
		{
			"unproved-note",
			func(op *Operation) { op.Note = "synthetic aggregate" },
			releaseUnbornV1,
			false,
		},
		{"unproved-kind", func(op *Operation) { op.Kind = OpCall }, releaseUnbornV1, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			op := base
			op.Inputs = append([]string(nil), base.Inputs...)
			op.Outputs = append([]string(nil), base.Outputs...)
			if test.edit != nil {
				test.edit(&op)
			}
			if got := releaseDataflowInactiveSumReturnLeafV1(
				fn, binding, op, test.state, descriptors); got != test.want {
				t.Fatalf("inactive nested leaf = %t, want %t", got, test.want)
			}
		})
	}
	if releaseDataflowInactiveSumReturnLeafV1(fn, binding, base, releaseUnbornV1, nil) {
		t.Fatal("missing descriptor permitted inactive return read")
	}
	for _, kind := range []OperationKind{OpReturn, OpThrow} {
		for _, state := range []releaseStateV1{
			releaseUnbornV1, releaseReleasedV1, releaseUnbornV1 | releaseReleasedV1,
		} {
			op := Operation{Kind: kind, Inputs: []string{"$return"}}
			got := releaseDataflowInactiveSumReturnLeafV1(fn, binding, op, state, descriptors)
			if want := state == releaseUnbornV1; got != want {
				t.Fatalf("%s state %d suppresses inactive leaf = %t, want %t",
					kind, state, got, want)
			}
		}
	}
}
