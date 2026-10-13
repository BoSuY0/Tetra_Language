package lower

import (
	"testing"

	"tetra_language/compiler/internal/ir"
)

const nestedIslandNoneOverwriteSourceV2 = `enum Inner:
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

const nestedIslandInactiveOverwriteSourceV2 = `enum Inner:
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

func TestNestedIslandInactiveOverwritePhysicalReleaseV2(t *testing.T) {
	checked, state := aggregateDataflowCheckedStateV1(
		t, nestedIslandInactiveOverwriteSourceV2, true,
	)
	schedule := canonicalReleaseScheduleForTest(t, checked, state)
	result, err := lowerWithVerifiedPlan(
		checked, state.Plan, memoryRuntimeV2LowerOptions(), schedule,
	)
	if err != nil {
		t.Fatal(err)
	}
	if err := VerifyProgram(result.Program); err != nil {
		t.Fatal(err)
	}
	if err := state.ApplyLowering(result.Program, result.Evidence); err != nil {
		t.Fatal(err)
	}
	fn := findIRFuncByName(t, result.Program.Funcs, "main")
	if err := schedule.function("main").validateIR(fn); err != nil {
		t.Fatal(err)
	}
	produces, drops, frees := 0, 0, 0
	for _, instr := range fn.Instrs {
		switch instr.Kind {
		case ir.IRIslandNew:
			produces++
		case ir.IRDropOwned:
			if instr.OwnershipDomain == ir.IROwnershipDomainIsland {
				drops++
			}
		case ir.IRIslandFree:
			frees++
		}
	}
	if produces != 1 || drops != 1 || frees != 1 {
		t.Fatalf("inactive overwrite physical create/drop/free = %d/%d/%d",
			produces, drops, frees)
	}
}

func TestNestedIslandZeroRebindRejectsOtherPhysicalChoiceV2(t *testing.T) {
	for _, test := range []struct {
		name, source, replacement string
	}{
		{"none-to-empty", nestedIslandNoneOverwriteSourceV2,
			"zero_sum:enum:Inner.empty:0"},
		{"empty-to-none", nestedIslandInactiveOverwriteSourceV2,
			"zero_sum:none"},
	} {
		t.Run(test.name, func(t *testing.T) {
			checked, state := aggregateDataflowCheckedStateV1(
				t, test.source, true,
			)
			schedule := canonicalReleaseScheduleForTest(t, checked, state)
			result, err := lowerWithVerifiedPlan(
				checked, state.Plan, memoryRuntimeV2LowerOptions(), schedule,
			)
			if err != nil {
				t.Fatal(err)
			}
			fn := findIRFuncByName(t, result.Program.Funcs, "main")
			proof := schedule.function("main")
			if err := proof.validateIR(fn); err != nil {
				t.Fatal(err)
			}
			changed := false
			for id, op := range proof.operations {
				if op.Note != "nested Island checked zero-owner RHS" {
					continue
				}
				if changed || len(op.Inputs) != 1 {
					t.Fatal("ambiguous zero-owner RHS")
				}
				op.Inputs[0] = test.replacement
				proof.operations[id] = op
				changed = true
			}
			if !changed {
				t.Fatal("missing zero-owner RHS")
			}
			if err := proof.validateIR(fn); err == nil {
				t.Fatal("logical RHS substitution passed physical store proof")
			}
		})
	}
}

func TestNestedIslandInactiveOverwriteNonzeroEmptyOrdinalV2(t *testing.T) {
	const source = `enum Inner:
    case held(island)
    case empty
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        var value: Inner? = Inner.held(core.island_new(64))
        value = Inner.empty
        return 0
`
	checked, state := aggregateDataflowCheckedStateV1(t, source, true)
	schedule := canonicalReleaseScheduleForTest(t, checked, state)
	result, err := lowerWithVerifiedPlan(
		checked, state.Plan, memoryRuntimeV2LowerOptions(), schedule,
	)
	if err != nil {
		t.Fatal(err)
	}
	fn := findIRFuncByName(t, result.Program.Funcs, "main")
	if err := VerifyFunc(fn); err != nil {
		t.Fatal(err)
	}
	if err := schedule.function("main").validateIR(fn); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, binding := range schedule.function("main").bindings {
		if !binding.hasIslandInactiveCase {
			continue
		}
		found = true
		if binding.islandInactiveOrdinal != 1 ||
			binding.islandGuards[1].expectedOrdinal != 0 {
			t.Fatalf("checked empty/held ordinals = %d/%d, want 1/0",
				binding.islandInactiveOrdinal, binding.islandGuards[1].expectedOrdinal)
		}
	}
	if !found {
		t.Fatal("missing nonzero checked inactive ordinal")
	}
}

func TestNestedIslandInactiveOverwriteRejectsPhysicalMutationsV2(t *testing.T) {
	checked, state := aggregateDataflowCheckedStateV1(
		t, nestedIslandInactiveOverwriteSourceV2, true,
	)
	schedule := canonicalReleaseScheduleForTest(t, checked, state)
	result, err := lowerWithVerifiedPlan(
		checked, state.Plan, memoryRuntimeV2LowerOptions(), schedule,
	)
	if err != nil {
		t.Fatal(err)
	}
	fn := findIRFuncByName(t, result.Program.Funcs, "main")
	proof := schedule.function("main")
	if err := proof.validateIR(fn); err != nil {
		t.Fatal(err)
	}
	binding := canonicalReleaseBinding{}
	for _, candidate := range proof.bindings {
		if candidate.storage == canonicalReleaseStorageIsland &&
			candidate.hasIslandInactiveCase && len(candidate.islandGuards) == 2 {
			binding = candidate
		}
	}
	if binding.binding.ID == "" {
		t.Fatal("missing checked inactive binding")
	}
	drop := -1
	for index, instr := range fn.Instrs {
		if instr.Kind == ir.IRDropOwned &&
			instr.ReleasePlan.BindingID == binding.binding.ID {
			drop = index
		}
	}
	if drop < 10 || drop+5 >= len(fn.Instrs) {
		t.Fatalf("incomplete inactive overwrite around drop %d", drop)
	}
	for _, mutation := range []struct {
		name  string
		index int
		value bool
	}{
		{"empty-ordinal", drop - 10, true},
		{"payload-zero", drop - 9, true},
		{"outer-present", drop - 8, true},
		{"outer-target", drop + 3, false},
		{"capability-target", drop + 4, false},
		{"inner-target", drop + 5, false},
	} {
		t.Run(mutation.name, func(t *testing.T) {
			mutated := fn
			mutated.Instrs = append([]ir.IRInstr(nil), fn.Instrs...)
			if mutation.value {
				if mutated.Instrs[mutation.index].Kind != ir.IRConstI32 {
					t.Fatalf("missing checked RHS constant at %d", mutation.index)
				}
				mutated.Instrs[mutation.index].Imm++
			} else {
				if mutated.Instrs[mutation.index].Kind != ir.IRStoreLocal {
					t.Fatalf("missing inactive target store at %d", mutation.index)
				}
				mutated.LocalSlots++
				mutated.Instrs[mutation.index].Local = fn.LocalSlots
			}
			if err := VerifyFunc(mutated); err != nil {
				t.Fatalf("mutation must remain structural IR: %v", err)
			}
			if proof.nestedIslandInactiveOverwriteStoredV2(mutated, drop, binding) {
				t.Fatal("inactive RHS mutation retained release authority")
			}
			if err := proof.validateIR(mutated); err == nil {
				t.Fatal("inactive RHS mutation passed release validation")
			}
		})
	}
	for _, name := range []string{
		"producer-binding", "old-tag-store", "outer-guard-read",
		"inner-guard-ordinal", "prebirth-address", "scratch-copy",
	} {
		t.Run(name, func(t *testing.T) {
			mutated := fn
			mutated.Instrs = append([]ir.IRInstr(nil), fn.Instrs...)
			mutatedDrop := drop
			switch name {
			case "producer-binding":
				for index := range mutated.Instrs {
					if mutated.Instrs[index].Kind == ir.IRIslandNew {
						mutated.Instrs[index].ReleasePlan.BindingID = "forged"
						break
					}
				}
			case "old-tag-store":
				for index := 0; index < mutatedDrop-10; index++ {
					if mutated.Instrs[index].Kind == ir.IRStoreLocal &&
						mutated.Instrs[index].Local == binding.islandGuards[1].valueLocal {
						mutated.LocalSlots++
						mutated.Instrs[index].Local = fn.LocalSlots
						break
					}
				}
			case "outer-guard-read":
				mutated.LocalSlots++
				mutated.Instrs[mutatedDrop-7].Local = fn.LocalSlots
			case "inner-guard-ordinal":
				mutated.Instrs[mutatedDrop-4].Imm++
			case "prebirth-address":
				mutated.LocalSlots++
				mutated.Instrs = append([]ir.IRInstr{
					{Kind: ir.IRLocalAddr, Local: binding.local},
					{Kind: ir.IRStoreLocal, Local: fn.LocalSlots},
				}, mutated.Instrs...)
				mutatedDrop += 2
			case "scratch-copy":
				mutated.LocalSlots += 2
				start := mutatedDrop - 7
				mutated.Instrs = append(append([]ir.IRInstr(nil), mutated.Instrs[:start]...),
					append([]ir.IRInstr{
						{Kind: ir.IRLoadLocal, Local: binding.local},
						{Kind: ir.IRStoreLocal, Local: fn.LocalSlots},
					}, mutated.Instrs[start:]...)...)
				mutatedDrop += 2
				useAt := mutatedDrop + 6
				mutated.Instrs = append(append([]ir.IRInstr(nil), mutated.Instrs[:useAt]...),
					append([]ir.IRInstr{
						{Kind: ir.IRLoadLocal, Local: fn.LocalSlots},
						{Kind: ir.IRStoreLocal, Local: fn.LocalSlots + 1},
					}, mutated.Instrs[useAt:]...)...)
			}
			if err := VerifyFunc(mutated); err != nil {
				t.Fatalf("old-owner mutation must remain structural IR: %v", err)
			}
			if proof.nestedIslandInactiveOverwriteStoredV2(mutated, mutatedDrop, binding) {
				t.Fatal("old-owner mutation retained inactive overwrite authority")
			}
			if err := proof.validateIR(mutated); err == nil {
				t.Fatal("old-owner mutation passed release validation")
			}
		})
	}
}

func TestNestedIslandNoneOverwritePhysicalReleaseV2(t *testing.T) {
	checked, state := aggregateDataflowCheckedStateV1(
		t, nestedIslandNoneOverwriteSourceV2, true,
	)
	schedule := canonicalReleaseScheduleForTest(t, checked, state)
	result, err := lowerWithVerifiedPlan(
		checked, state.Plan, memoryRuntimeV2LowerOptions(), schedule,
	)
	if err != nil {
		t.Fatal(err)
	}
	if err := VerifyProgram(result.Program); err != nil {
		t.Fatal(err)
	}
	if err := state.ApplyLowering(result.Program, result.Evidence); err != nil {
		t.Fatal(err)
	}
	fn := findIRFuncByName(t, result.Program.Funcs, "main")
	if err := schedule.function("main").validateIR(fn); err != nil {
		t.Fatal(err)
	}
	produces, drops, frees := 0, 0, 0
	for _, instr := range fn.Instrs {
		switch instr.Kind {
		case ir.IRIslandNew:
			produces++
		case ir.IRDropOwned:
			if instr.OwnershipDomain == ir.IROwnershipDomainIsland {
				drops++
			}
		case ir.IRIslandFree:
			frees++
		}
	}
	if produces != 1 || drops != 1 || frees != 1 {
		t.Fatalf("nested none physical create/drop/free = %d/%d/%d",
			produces, drops, frees)
	}
}

func TestNestedIslandNoneOverwriteRejectsPhysicalMutationsV2(t *testing.T) {
	for _, mutation := range []string{
		"producer-binding", "leaf-store", "outer-store", "inner-store",
		"outer-guard-read", "inner-guard-ordinal", "release-pair",
	} {
		t.Run(mutation, func(t *testing.T) {
			checked, state := aggregateDataflowCheckedStateV1(
				t, nestedIslandNoneOverwriteSourceV2, true,
			)
			schedule := canonicalReleaseScheduleForTest(t, checked, state)
			result, err := lowerWithVerifiedPlan(
				checked, state.Plan, memoryRuntimeV2LowerOptions(), schedule,
			)
			if err != nil {
				t.Fatal(err)
			}
			fn := findIRFuncByName(t, result.Program.Funcs, "main")
			proof := schedule.function("main")
			if err := proof.validateIR(fn); err != nil {
				t.Fatal(err)
			}
			binding := canonicalReleaseBinding{}
			for _, candidate := range proof.bindings {
				if candidate.storage == canonicalReleaseStorageIsland &&
					len(candidate.islandGuards) == 2 {
					binding = candidate
				}
			}
			if binding.binding.ID == "" {
				t.Fatal("missing nested overwrite binding")
			}
			producer, drop := -1, -1
			for index, instr := range fn.Instrs {
				if instr.Kind == ir.IRIslandNew &&
					instr.ReleasePlan.BindingID == binding.binding.ID {
					producer = index
				}
				if instr.Kind == ir.IRDropOwned &&
					instr.ReleasePlan.BindingID == binding.binding.ID {
					drop = index
				}
			}
			if producer < 0 || drop <= producer {
				t.Fatalf("producer/drop = %d/%d", producer, drop)
			}
			changed := false
			switch mutation {
			case "producer-binding":
				fn.Instrs[producer].ReleasePlan.BindingID = "forged"
				changed = true
			case "leaf-store", "outer-store", "inner-store":
				local := binding.local
				if mutation == "outer-store" {
					local = binding.islandGuards[0].valueLocal
				} else if mutation == "inner-store" {
					local = binding.islandGuards[1].valueLocal
				}
				for index := producer + 1; index < drop; index++ {
					if fn.Instrs[index].Kind == ir.IRStoreLocal &&
						fn.Instrs[index].Local == local {
						fn.Instrs[index].Local = -1
						changed = true
						break
					}
				}
			case "outer-guard-read":
				for index := drop - 1; index > producer; index-- {
					if fn.Instrs[index].Kind == ir.IRLoadLocal &&
						fn.Instrs[index].Local == binding.islandGuards[0].valueLocal {
						fn.Instrs[index].Local = -1
						changed = true
						break
					}
				}
			case "inner-guard-ordinal":
				for index := drop - 1; index > producer; index-- {
					if fn.Instrs[index].Kind == ir.IRConstI32 &&
						fn.Instrs[index].Imm == binding.islandGuards[1].expectedOrdinal {
						fn.Instrs[index].Imm++
						changed = true
						break
					}
				}
			case "release-pair":
				fn.Instrs[drop+1].ReleasePlan.BindingID = "forged"
				changed = true
			}
			if !changed {
				t.Fatalf("%s found no physical instruction", mutation)
			}
			if err := proof.validateIR(fn); err == nil {
				t.Fatalf("%s retained false release authority", mutation)
			}
		})
	}
}

func TestNestedIslandNoneOverwriteRejectsPreBirthLocalAddressV2(t *testing.T) {
	checked, state := aggregateDataflowCheckedStateV1(
		t, nestedIslandNoneOverwriteSourceV2, true,
	)
	schedule := canonicalReleaseScheduleForTest(t, checked, state)
	result, err := lowerWithVerifiedPlan(
		checked, state.Plan, memoryRuntimeV2LowerOptions(), schedule,
	)
	if err != nil {
		t.Fatal(err)
	}
	fn := findIRFuncByName(t, result.Program.Funcs, "main")
	proof := schedule.function("main")
	if err := proof.validateIR(fn); err != nil {
		t.Fatal(err)
	}
	binding := canonicalReleaseBinding{}
	for _, candidate := range proof.bindings {
		if candidate.storage == canonicalReleaseStorageIsland &&
			len(candidate.islandGuards) == 2 {
			binding = candidate
		}
	}
	if binding.binding.ID == "" {
		t.Fatal("missing nested overwrite binding")
	}
	for _, local := range []int{
		binding.local,
		binding.islandGuards[0].valueLocal,
		binding.islandGuards[1].valueLocal,
	} {
		mutated := fn
		mutated.LocalSlots += 2
		mutated.Instrs = append([]ir.IRInstr{
			{Kind: ir.IRLocalAddr, Local: local},
			{Kind: ir.IRStoreLocal, Local: fn.LocalSlots},
		}, fn.Instrs...)
		drop := -1
		for index, instr := range mutated.Instrs {
			if instr.Kind == ir.IRDropOwned &&
				instr.ReleasePlan.BindingID == binding.binding.ID {
				drop = index
			}
		}
		if drop < 0 {
			t.Fatal("missing nested overwrite drop")
		}
		// Write through the pre-birth address after the checked old-owner
		// stores. The indirect write is balanced and can change a guard or
		// capability without an IRStoreLocal of that owned slot.
		insertAt := drop - 10
		write := []ir.IRInstr{
			{Kind: ir.IRCapMem},
			{Kind: ir.IRLoadLocal, Local: fn.LocalSlots},
			{Kind: ir.IRConstI32, Imm: 0},
			{Kind: ir.IRMemWritePtr},
			{Kind: ir.IRStoreLocal, Local: fn.LocalSlots + 1},
		}
		mutated.Instrs = append(append([]ir.IRInstr(nil), mutated.Instrs[:insertAt]...),
			append(write, mutated.Instrs[insertAt:]...)...)
		drop += len(write)
		if err := VerifyFunc(mutated); err != nil {
			t.Fatalf("pre-birth address and indirect write must remain structural IR: %v", err)
		}
		if proof.nestedIslandNoneOverwriteStoredV2(mutated, drop, binding) {
			t.Fatalf("pre-birth address of local %d escaped the old-owner proof", local)
		}
		if err := proof.validateIR(mutated); err == nil {
			t.Fatalf("pre-birth address of local %d passed release validation", local)
		}
	}
}

func TestNestedIslandNoneOverwriteRejectsScratchCapabilityCopyV2(t *testing.T) {
	checked, state := aggregateDataflowCheckedStateV1(
		t, nestedIslandNoneOverwriteSourceV2, true,
	)
	schedule := canonicalReleaseScheduleForTest(t, checked, state)
	result, err := lowerWithVerifiedPlan(
		checked, state.Plan, memoryRuntimeV2LowerOptions(), schedule,
	)
	if err != nil {
		t.Fatal(err)
	}
	fn := findIRFuncByName(t, result.Program.Funcs, "main")
	proof := schedule.function("main")
	if err := proof.validateIR(fn); err != nil {
		t.Fatal(err)
	}
	binding := canonicalReleaseBinding{}
	for _, candidate := range proof.bindings {
		if candidate.storage == canonicalReleaseStorageIsland &&
			len(candidate.islandGuards) == 2 {
			binding = candidate
		}
	}
	if binding.binding.ID == "" {
		t.Fatal("missing nested overwrite binding")
	}
	drop := -1
	for index, instr := range fn.Instrs {
		if instr.Kind == ir.IRDropOwned &&
			instr.ReleasePlan.BindingID == binding.binding.ID {
			drop = index
		}
	}
	if drop < 7 {
		t.Fatal("missing complete guarded drop")
	}
	mutated := fn
	mutated.LocalSlots += 2
	scratch := fn.LocalSlots
	start := drop - 7
	mutated.Instrs = append(append([]ir.IRInstr(nil), fn.Instrs[:start]...),
		ir.IRInstr{Kind: ir.IRLoadLocal, Local: binding.local},
		ir.IRInstr{Kind: ir.IRStoreLocal, Local: scratch})
	mutated.Instrs = append(mutated.Instrs, fn.Instrs[start:]...)
	drop += 2
	useAt := drop + 6
	mutated.Instrs = append(append([]ir.IRInstr(nil), mutated.Instrs[:useAt]...),
		append([]ir.IRInstr{
			{Kind: ir.IRLoadLocal, Local: scratch},
			{Kind: ir.IRStoreLocal, Local: scratch + 1},
		}, mutated.Instrs[useAt:]...)...)
	if err := VerifyFunc(mutated); err != nil {
		t.Fatalf("scratch capability copy and later use must remain structural IR: %v", err)
	}
	if proof.nestedIslandNoneOverwriteStoredV2(mutated, drop, binding) {
		t.Fatal("scratch capability copy survived the old-owner proof")
	}
	if err := proof.validateIR(mutated); err == nil {
		t.Fatal("scratch capability copy passed release validation")
	}
}

func TestNestedIslandNoneOverwriteRejectsPostDropNoneMutationsV2(t *testing.T) {
	checked, state := aggregateDataflowCheckedStateV1(
		t, nestedIslandNoneOverwriteSourceV2, true,
	)
	schedule := canonicalReleaseScheduleForTest(t, checked, state)
	result, err := lowerWithVerifiedPlan(
		checked, state.Plan, memoryRuntimeV2LowerOptions(), schedule,
	)
	if err != nil {
		t.Fatal(err)
	}
	fn := findIRFuncByName(t, result.Program.Funcs, "main")
	proof := schedule.function("main")
	if err := proof.validateIR(fn); err != nil {
		t.Fatal(err)
	}
	binding := canonicalReleaseBinding{}
	for _, candidate := range proof.bindings {
		if candidate.storage == canonicalReleaseStorageIsland &&
			len(candidate.islandGuards) == 2 {
			binding = candidate
		}
	}
	if binding.binding.ID == "" {
		t.Fatal("missing nested overwrite binding")
	}
	drop := -1
	for index, instr := range fn.Instrs {
		if instr.Kind == ir.IRDropOwned &&
			instr.ReleasePlan.BindingID == binding.binding.ID {
			drop = index
		}
	}
	if drop < 10 || drop+5 >= len(fn.Instrs) {
		t.Fatalf("incomplete guarded None overwrite around drop %d", drop)
	}
	for _, mutation := range []struct {
		name  string
		index int
		value bool
	}{
		{"outer-zero", drop - 8, true},
		{"capability-zero", drop - 9, true},
		{"inner-zero", drop - 10, true},
		{"outer-target", drop + 3, false},
		{"capability-target", drop + 4, false},
		{"inner-target", drop + 5, false},
	} {
		t.Run(mutation.name, func(t *testing.T) {
			mutated := fn
			mutated.Instrs = append([]ir.IRInstr(nil), fn.Instrs...)
			if mutation.value {
				if mutated.Instrs[mutation.index].Kind != ir.IRConstI32 ||
					mutated.Instrs[mutation.index].Imm != 0 {
					t.Fatalf("missing RHS zero at %d", mutation.index)
				}
				mutated.Instrs[mutation.index].Imm = 1
			} else {
				if mutated.Instrs[mutation.index].Kind != ir.IRStoreLocal {
					t.Fatalf("missing None store at %d", mutation.index)
				}
				mutated.LocalSlots++
				mutated.Instrs[mutation.index].Local = fn.LocalSlots
			}
			if err := VerifyFunc(mutated); err != nil {
				t.Fatalf("post-drop mutation must remain structural IR: %v", err)
			}
			if proof.nestedIslandNoneOverwriteStoredV2(mutated, drop, binding) {
				t.Fatal("post-drop None mutation retained old-owner release authority")
			}
			if err := proof.validateIR(mutated); err == nil {
				t.Fatal("post-drop None mutation passed release validation")
			}
		})
	}
}
