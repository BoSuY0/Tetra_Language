package opt

import (
	"math/rand"
	"reflect"
	"testing"

	"tetra_language/compiler/internal/ir"
)

// cloneProgramForTest copies a program into storage of its own.
func cloneProgramForTest(prog *ir.IRProgram) *ir.IRProgram {
	if prog == nil {
		return nil
	}
	out := *prog
	out.Funcs = make([]ir.IRFunc, len(prog.Funcs))
	for i, fn := range prog.Funcs {
		out.Funcs[i] = fn
		out.Funcs[i].OwnedParams = append([]ir.IROwnedParam(nil), fn.OwnedParams...)
		out.Funcs[i].Instrs = append([]ir.IRInstr(nil), fn.Instrs...)
		for j := range out.Funcs[i].Instrs {
			out.Funcs[i].Instrs[j].IslandResultPlansV2 = ir.CloneIslandResultPlansV2(
				fn.Instrs[j].IslandResultPlansV2,
			)
		}
	}
	return &out
}

func programForCloneTest(random *rand.Rand, funcs int) *ir.IRProgram {
	prog := &ir.IRProgram{MainName: "main", MainIndex: random.Intn(funcs + 1)}
	switch {
	case funcs > 0:
		prog.Funcs = make([]ir.IRFunc, funcs, funcs+random.Intn(3))
	case random.Intn(2) == 0:
		prog.Funcs = []ir.IRFunc{}
	}
	for f := range prog.Funcs {
		fn := &prog.Funcs[f]
		fn.Name = string(rune('a' + f%26))
		fn.LocalSlots = random.Intn(9)
		switch random.Intn(4) {
		case 0:
		case 1:
			fn.OwnedParams = []ir.IROwnedParam{}
		default:
			fn.OwnedParams = make([]ir.IROwnedParam, 1+random.Intn(3), 6)
			for p := range fn.OwnedParams {
				fn.OwnedParams[p] = ir.IROwnedParam{Local: p, LayoutID: "layout"}
			}
		}
		switch random.Intn(5) {
		case 0:
		case 1:
			fn.Instrs = []ir.IRInstr{}
		default:
			fn.Instrs = make([]ir.IRInstr, 1+random.Intn(40), 64)
			for i := range fn.Instrs {
				instr := &fn.Instrs[i]
				instr.Kind = ir.IRInstrKind(random.Intn(300))
				instr.Local = random.Intn(9)
				instr.Name = "name"
				switch random.Intn(6) {
				case 0:
					instr.Str = []byte{byte(i)}
				case 1:
					instr.IslandResultPlansV2 = []ir.IRIslandResultPlanV2{}
				case 2:
					instr.IslandResultPlansV2 = []ir.IRIslandResultPlanV2{
						{Slot: i},
						{Slot: i + 1, Guards: []ir.IRIslandResultGuardV2{}},
						{Slot: i + 2, Guards: make([]ir.IRIslandResultGuardV2, 2)},
					}
				}
			}
		}
	}
	return prog
}

func requireCloneLikeReference(t *testing.T, name string, got, prog *ir.IRProgram) {
	t.Helper()
	want := cloneProgramForTest(prog)
	// DeepEqual tells an empty list from none, which the checks of a pass and
	// the digests of a function also do.
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%s: the copy differs from a copy into storage of its own", name)
	}
	if got == nil {
		return
	}
	if got == prog || got.Funcs == nil || cap(got.Funcs) != len(got.Funcs) {
		t.Fatalf("%s: functions of the copy: nil %v, room for %d of %d",
			name, got.Funcs == nil, cap(got.Funcs), len(got.Funcs))
	}
	for f := range got.Funcs {
		fn, source := &got.Funcs[f], &prog.Funcs[f]
		if cap(fn.Instrs) != len(fn.Instrs) || cap(fn.OwnedParams) != len(fn.OwnedParams) {
			t.Fatalf("%s: function %d of the copy has room to grow into", name, f)
		}
		if len(fn.Instrs) > 0 && &fn.Instrs[0] == &source.Instrs[0] ||
			len(fn.OwnedParams) > 0 && &fn.OwnedParams[0] == &source.OwnedParams[0] {
			t.Fatalf("%s: function %d of the copy shares storage with the program", name, f)
		}
		for i := range fn.Instrs {
			plans := fn.Instrs[i].IslandResultPlansV2
			sourcePlans := source.Instrs[i].IslandResultPlansV2
			if len(plans) > 0 && &plans[0] == &sourcePlans[0] {
				t.Fatalf("%s: instruction %d.%d shares its island plans", name, f, i)
			}
			for p := range plans {
				if len(plans[p].Guards) > 0 && &plans[p].Guards[0] == &sourcePlans[p].Guards[0] {
					t.Fatalf("%s: instruction %d.%d shares its island guards", name, f, i)
				}
			}
		}
	}
}

func TestProgramCloneStorageCopiesLikeStorageOfItsOwn(t *testing.T) {
	var storage programCloneStorage
	if storage.clone(nil) != nil || cloneProgram(nil) != nil {
		t.Fatal("no program gives a copy")
	}
	random := rand.New(rand.NewSource(20261112))
	// Function counts that grow, shrink, return to zero and grow past the
	// largest so far, so every way the storage is taken over is used.
	counts := []int{0, 0, 3, 3, 1, 0, 7, 2, 12, 12, 0, 5, 30, 4, 31}
	for round := 0; round < 400; round++ {
		funcs := counts[round%len(counts)]
		if round >= len(counts) {
			funcs = random.Intn(34)
		}
		prog := programForCloneTest(random, funcs)
		pristine := cloneProgramForTest(prog)

		requireCloneLikeReference(t, "a copy of its own", cloneProgram(prog), prog)
		got := storage.clone(prog)
		requireCloneLikeReference(t, "the shared storage", got, prog)

		// A pass rewrites the program after the copy is taken. The copy keeps
		// what the program was.
		for f := range prog.Funcs {
			fn := &prog.Funcs[f]
			fn.LocalSlots += 100
			for p := range fn.OwnedParams {
				fn.OwnedParams[p].Local += 100
			}
			for i := range fn.Instrs {
				fn.Instrs[i].Local += 100
				for p := range fn.Instrs[i].IslandResultPlansV2 {
					fn.Instrs[i].IslandResultPlansV2[p].Slot += 100
					for g := range fn.Instrs[i].IslandResultPlansV2[p].Guards {
						fn.Instrs[i].IslandResultPlansV2[p].Guards[g] = ir.IRIslandResultGuardV2{
							Slot: 100,
						}
					}
				}
			}
			fn.Instrs = append(fn.Instrs, ir.IRInstr{Kind: ir.IRReturn})
			fn.OwnedParams = append(fn.OwnedParams, ir.IROwnedParam{Local: 1})
		}
		if !reflect.DeepEqual(got, pristine) {
			t.Fatalf("round %d: a change to the program shows in its copy", round)
		}

		// Storage the copy does not use keeps nothing of the copy before it.
		for i := len(got.Funcs); i < len(storage.owned); i++ {
			if storage.owned[i] != nil || storage.instrs[i] != nil {
				t.Fatalf("round %d: storage of function %d is kept", round, i)
			}
		}
		for _, fn := range storage.funcs[len(got.Funcs):cap(storage.funcs)] {
			if !reflect.DeepEqual(fn, ir.IRFunc{}) {
				t.Fatalf("round %d: a function past the copy is kept", round)
			}
		}
		for f := range got.Funcs {
			instrs := storage.instrs[f]
			for _, instr := range instrs[len(instrs):cap(instrs)] {
				if !reflect.DeepEqual(instr, ir.IRInstr{}) {
					t.Fatalf("round %d: an instruction past the copy is kept", round)
				}
			}
			owned := storage.owned[f]
			for _, param := range owned[len(owned):cap(owned)] {
				if !reflect.DeepEqual(param, ir.IROwnedParam{}) {
					t.Fatalf("round %d: an owned parameter past the copy is kept", round)
				}
			}
		}
	}
}

// The storage is what saves the copy of every pass, so a second copy of a
// program of the same shape must not allocate for its instructions.
func TestProgramCloneStorageIsTakenOver(t *testing.T) {
	prog := &ir.IRProgram{Funcs: make([]ir.IRFunc, 8)}
	for f := range prog.Funcs {
		prog.Funcs[f].Instrs = make([]ir.IRInstr, 100)
		prog.Funcs[f].OwnedParams = make([]ir.IROwnedParam, 2)
	}
	var storage programCloneStorage
	first := storage.clone(prog)
	firstInstrs := &first.Funcs[3].Instrs[0]
	prog.Funcs[3].Instrs = prog.Funcs[3].Instrs[:60]
	allocations := testing.AllocsPerRun(20, func() { storage.clone(prog) })
	if allocations != 0 {
		t.Fatalf("a copy into used storage allocates %v times", allocations)
	}
	if second := storage.clone(prog); &second.Funcs[3].Instrs[0] != firstInstrs {
		t.Fatal("the second copy did not take the storage of the first")
	}
}
