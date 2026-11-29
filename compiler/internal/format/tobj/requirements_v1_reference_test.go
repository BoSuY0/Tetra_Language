package tobj

import (
	"fmt"
	"reflect"
	"testing"

	"tetra_language/compiler/internal/ir"
)

// deriveObjectRequirementsReferenceV1 is the scan DeriveObjectRequirementsV1
// did before it read functions and instructions in place: each function and
// each instruction is copied out of its slice first.
func deriveObjectRequirementsReferenceV1(
	target string,
	funcs []ir.IRFunc,
) (ObjectRequirementProfileV1, error) {
	if target == "" {
		return ObjectRequirementProfileV1{}, fmt.Errorf("object requirements v1: target is empty")
	}
	requirements := ObjectRequirementV1(0)
	for _, function := range funcs {
		if function.RequiresMemDomain {
			requirements |= ObjectRequirementUsesMemoryV1
		}
		if function.RequiresPrivacyContext {
			requirements |= ObjectRequirementUsesPrivacyV1
		}
		for _, instruction := range function.Instrs {
			typedUses := ObjectRequirementV1(instruction.RequirementUses)
			if typedUses&^objectRequirementKnownMaskV1 != 0 {
				return ObjectRequirementProfileV1{}, fmt.Errorf(
					"object requirements v1: function %q has unknown typed IR requirement bits %#x",
					function.Name,
					uint64(typedUses&^objectRequirementKnownMaskV1),
				)
			}
			requirements |= typedUses
			if isMemoryIRKindV1(instruction.Kind) {
				requirements |= ObjectRequirementUsesMemoryV1
			}
			if isIslandIRKindV1(instruction.Kind) {
				requirements |= ObjectRequirementIslandBackingV1
			}
		}
	}
	requirements = closeObjectRequirementsV1(requirements)
	rows, err := projectObjectRequirementRowsV1(target, requirements)
	if err != nil {
		return ObjectRequirementProfileV1{}, err
	}
	return ObjectRequirementProfileV1{
		Schema:       ObjectRequirementProfileSchemaV1,
		Target:       target,
		Requirements: requirements,
		Rows:         rows,
	}, nil
}

// objectRequirementGridForTestV1 is three functions of three plain
// instructions each. A test sets one field of one of them.
func objectRequirementGridForTestV1() []ir.IRFunc {
	funcs := make([]ir.IRFunc, 3)
	for index := range funcs {
		funcs[index].Name = fmt.Sprintf("grid.f%d", index)
		funcs[index].Instrs = make([]ir.IRInstr, 3)
	}
	return funcs
}

type objectRequirementTallyV1 struct {
	accepted, refused int
	requirements      map[ObjectRequirementV1]struct{}
}

// compareObjectRequirementsWithReferenceV1 derives the profile both ways and
// fails on any difference in the profile, in the error text, or in the input
// afterwards.
func compareObjectRequirementsWithReferenceV1(
	t *testing.T,
	tally *objectRequirementTallyV1,
	name, target string,
	funcs []ir.IRFunc,
) {
	t.Helper()
	before := make([]ir.IRFunc, len(funcs))
	for index := range funcs {
		before[index] = funcs[index]
		before[index].Instrs = append([]ir.IRInstr(nil), funcs[index].Instrs...)
	}
	want, wantErr := deriveObjectRequirementsReferenceV1(target, funcs)
	got, gotErr := DeriveObjectRequirementsV1(target, funcs)
	if (gotErr == nil) != (wantErr == nil) ||
		(gotErr != nil && gotErr.Error() != wantErr.Error()) {
		t.Fatalf("%s: error = %v, the copying scan gives %v", name, gotErr, wantErr)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%s: profile = %+v, the copying scan gives %+v", name, got, want)
	}
	for index := range funcs {
		if funcs[index].Name != before[index].Name ||
			funcs[index].RequiresMemDomain != before[index].RequiresMemDomain ||
			funcs[index].RequiresPrivacyContext != before[index].RequiresPrivacyContext ||
			len(funcs[index].Instrs) != len(before[index].Instrs) {
			t.Fatalf("%s: function %d was changed", name, index)
		}
		for instr := range funcs[index].Instrs {
			if funcs[index].Instrs[instr].Kind != before[index].Instrs[instr].Kind ||
				funcs[index].Instrs[instr].RequirementUses !=
					before[index].Instrs[instr].RequirementUses {
				t.Fatalf("%s: instruction %d of function %d was changed", name, instr, index)
			}
		}
	}
	if gotErr != nil {
		tally.refused++
		return
	}
	tally.accepted++
	tally.requirements[got.Requirements] = struct{}{}
}

// Reading functions and instructions in place gives the profile and the
// refusal the copying scan gave. One field of one function or instruction is
// set at a time, at every position of a three by three grid, so a scan that
// skips or repeats a position gives a different answer.
func TestDeriveObjectRequirementsV1ReadsInPlaceLikeTheCopyingScan(t *testing.T) {
	tally := &objectRequirementTallyV1{requirements: map[ObjectRequirementV1]struct{}{}}
	const target = "linux-x64"

	const kinds = 2048
	memoryKinds, islandKinds := 0, 0
	for kind := 0; kind < kinds; kind++ {
		if isMemoryIRKindV1(ir.IRInstrKind(kind)) {
			memoryKinds++
		}
		if isIslandIRKindV1(ir.IRInstrKind(kind)) {
			islandKinds++
		}
		for function := 0; function < 3; function++ {
			for instr := 0; instr < 3; instr++ {
				if kind >= 512 && (function != 1 || instr != 1) &&
					!isMemoryIRKindV1(ir.IRInstrKind(kind)) &&
					!isIslandIRKindV1(ir.IRInstrKind(kind)) {
					continue
				}
				funcs := objectRequirementGridForTestV1()
				funcs[function].Instrs[instr].Kind = ir.IRInstrKind(kind)
				compareObjectRequirementsWithReferenceV1(
					t, tally,
					fmt.Sprintf("kind %d at %d.%d", kind, function, instr),
					target, funcs,
				)
			}
		}
	}
	if memoryKinds != 8 || islandKinds != 6 {
		t.Fatalf("the sweep met %d memory kinds and %d island kinds, want 8 and 6",
			memoryKinds, islandKinds)
	}

	unknownBits := 0
	for bit := 0; bit < 64; bit++ {
		use := ir.IRRequirementUseV1(1) << bit
		if ObjectRequirementV1(use)&^objectRequirementKnownMaskV1 != 0 {
			unknownBits++
		}
		for function := 0; function < 3; function++ {
			for instr := 0; instr < 3; instr++ {
				funcs := objectRequirementGridForTestV1()
				funcs[function].Instrs[instr].RequirementUses = use
				compareObjectRequirementsWithReferenceV1(
					t, tally,
					fmt.Sprintf("bit %d at %d.%d", bit, function, instr),
					target, funcs,
				)
			}
		}
	}
	if unknownBits != 64-19 {
		t.Fatalf("the sweep met %d unknown requirement bits, want %d", unknownBits, 64-19)
	}

	// Two refused instructions: the first one in function and instruction
	// order is named, with its own bits.
	for first := 0; first < 9; first++ {
		for second := first + 1; second < 9; second++ {
			funcs := objectRequirementGridForTestV1()
			funcs[first/3].Instrs[first%3].RequirementUses = ir.IRRequirementUseV1(1) << 40
			funcs[second/3].Instrs[second%3].RequirementUses = ir.IRRequirementUseV1(1) << 50
			compareObjectRequirementsWithReferenceV1(
				t, tally,
				fmt.Sprintf("refusals at %d and %d", first, second),
				target, funcs,
			)
			_, err := DeriveObjectRequirementsV1(target, funcs)
			want := fmt.Sprintf(
				"object requirements v1: function %q has unknown typed IR requirement bits %#x",
				fmt.Sprintf("grid.f%d", first/3), uint64(1)<<40,
			)
			if err == nil || err.Error() != want {
				t.Fatalf("refusals at %d and %d: error = %v, want %q", first, second, err, want)
			}
		}
	}

	// A function flag counts with no instructions, nil or empty, at each
	// position.
	for function := 0; function < 3; function++ {
		for _, flag := range []string{"memory", "privacy", "both"} {
			for _, instrs := range [][]ir.IRInstr{nil, {}, make([]ir.IRInstr, 2)} {
				funcs := objectRequirementGridForTestV1()
				funcs[function].Instrs = instrs
				funcs[function].RequiresMemDomain = flag != "privacy"
				funcs[function].RequiresPrivacyContext = flag != "memory"
				compareObjectRequirementsWithReferenceV1(
					t, tally,
					fmt.Sprintf("%s flag at %d with %d instructions", flag, function, len(instrs)),
					target, funcs,
				)
			}
		}
	}

	// Uses from different functions add up.
	combined := objectRequirementGridForTestV1()
	combined[0].Instrs[2].Kind = ir.IRAllocBytes
	combined[1].RequiresPrivacyContext = true
	combined[2].Instrs[0].Kind = ir.IRIslandNew
	combined[2].Instrs[1].RequirementUses = 1 << 7
	for _, name := range []string{target, "windows-x64", "bogus", ""} {
		compareObjectRequirementsWithReferenceV1(t, tally, "combined on "+name, name, combined)
		compareObjectRequirementsWithReferenceV1(t, tally, "no functions on "+name, name, nil)
		compareObjectRequirementsWithReferenceV1(
			t, tally, "empty functions on "+name, name, []ir.IRFunc{},
		)
		compareObjectRequirementsWithReferenceV1(
			t, tally, "one empty function on "+name, name, []ir.IRFunc{{Name: "alone"}},
		)
	}
	profile, err := DeriveObjectRequirementsV1(target, combined)
	if err != nil {
		t.Fatalf("combined: %v", err)
	}
	for _, requirement := range []ObjectRequirementV1{
		ObjectRequirementUsesMemoryV1, ObjectRequirementUsesPrivacyV1,
		ObjectRequirementIslandBackingV1, 1 << 7,
	} {
		if !profile.HasRequirement(requirement) {
			t.Fatalf("combined: requirement %#x is missing from %#x",
				uint64(requirement), uint64(profile.Requirements))
		}
	}

	if tally.accepted < 1000 || tally.refused < 400 || len(tally.requirements) < 12 {
		t.Fatalf("the sweep accepted %d inputs, refused %d and met %d requirement sets",
			tally.accepted, tally.refused, len(tally.requirements))
	}
}
