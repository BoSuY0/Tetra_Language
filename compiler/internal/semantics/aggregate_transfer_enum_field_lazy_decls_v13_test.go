package semantics

import (
	"fmt"
	"testing"
)

// enumFieldTransferCallerReferenceV13 is EnumFieldTransferCallerV13 as it was
// before the declaration table became lazy: the table of every function is
// built first, and a repeated function name refuses the program there.
func enumFieldTransferCallerReferenceV13(program *CheckedProgram, name string) bool {
	if program == nil {
		return false
	}
	decls := make(map[string]semanticInterproceduralFunction, len(program.Funcs))
	var caller *CheckedFunc
	for index := range program.Funcs {
		fn := &program.Funcs[index]
		if _, duplicate := decls[fn.Name]; duplicate {
			return false
		}
		decls[fn.Name] = semanticInterproceduralFunction{
			fn: fn.Decl, module: fn.Module, imports: fn.Imports,
		}
		if fn.Name == name {
			caller = fn
		}
	}
	if caller == nil || !caller.ExplicitMemoryRuntimeV2 || !caller.CanonicalAggregateReleaseV1 {
		return false
	}
	return enumFieldTransferCallerV13(caller.Decl, program.FuncSigs[name], program.FuncSigs,
		program.Types, caller.Module, caller.Imports,
		func(name string) (semanticInterproceduralFunction, bool) {
			callee, declared := decls[name]
			return callee, declared
		})
}

const enumFieldInoutCallerV13 = `func replace(value: inout Packet) -> Int uses alloc, mem:
    value = Packet.bytes(core.make_u8(32))
    return 0
func step(i: Int) -> Int uses alloc, mem:
    var value: Packet = Packet.bytes(core.make_u8(64))
    return replace(value)
`

const enumFieldConsumeCallerV13 = `func measure(value: consume Outer) -> Int:
    return value.marks.len
func step(i: Int) -> Int uses alloc, mem:
    let packet: Packet = Packet.bytes(core.make_u8(32))
    let value: Outer = Outer(packet: packet, marks: core.make_i32(4))
    return measure(value) - 4
`

const enumFieldMatchCallerV13 = `func measure(value: consume Outer) -> Int:
    match value.packet:
    case Packet.bytes(data):
        return data.len + value.marks.len
    case Packet.empty:
        return value.marks.len
func step(i: Int) -> Int uses alloc, mem:
    let packet: Packet = Packet.bytes(core.make_u8(32))
    let value: Outer = Outer(packet: packet, marks: core.make_i32(4))
    return measure(value) - 36
`

const enumFieldUnprovedCalleeV13 = `func measure(value: consume Outer) -> Int:
    match value.packet:
    case Packet.bytes(data):
        return data[0] + value.marks.len
    case Packet.empty:
        return value.marks.len
func step(i: Int) -> Int uses alloc, mem:
    let packet: Packet = Packet.bytes(core.make_u8(32))
    let value: Outer = Outer(packet: packet, marks: core.make_i32(4))
    return measure(value) - 36
`

// enumFieldProgramVariantV13 returns a copy of the program with its function
// list rebuilt by edit. The checked functions themselves are shared.
func enumFieldProgramVariantV13(
	program *CheckedProgram, edit func(funcs []CheckedFunc) []CheckedFunc,
) *CheckedProgram {
	variant := *program
	variant.Funcs = edit(append([]CheckedFunc(nil), program.Funcs...))
	return &variant
}

func enumFieldFuncIndexV13(t *testing.T, funcs []CheckedFunc, name string) int {
	t.Helper()
	for index := range funcs {
		if funcs[index].Name == name {
			return index
		}
	}
	t.Fatalf("missing checked function %q", name)
	return -1
}

// The lazy declaration table answers like the table built up front, for every
// function of proved and unproved programs and for programs changed so that
// the table matters: a repeated caller, callee or unrelated name at either
// end, a caller without one of its flags, and a callee that is not declared
// or has no declaration.
func TestEnumFieldTransferCallerV13LazyDeclsMatchTheEagerTable(t *testing.T) {
	sources := []struct {
		name, body, callee string
		explicit, proved   bool
	}{
		{"inout", enumFieldInoutCallerV13, "replace", true, true},
		{"consume", enumFieldConsumeCallerV13, "measure", true, true},
		{"match", enumFieldMatchCallerV13, "measure", true, true},
		{"unproved callee", enumFieldUnprovedCalleeV13, "measure", true, false},
		{"auto route", enumFieldConsumeCallerV13, "measure", false, false},
	}
	proved, refusedByRepeat, refusedByFlag, refusedByCallee := 0, 0, 0, 0
	for _, source := range sources {
		checked := checkEnumFieldTransferV13(
			t, enumFieldPreludeV13+source.body+enumFieldMainV13, source.explicit,
		)
		step := enumFieldFuncIndexV13(t, checked.Funcs, "step")
		callee := enumFieldFuncIndexV13(t, checked.Funcs, source.callee)
		main := enumFieldFuncIndexV13(t, checked.Funcs, "main")
		appendCopy := func(index int) func([]CheckedFunc) []CheckedFunc {
			return func(funcs []CheckedFunc) []CheckedFunc { return append(funcs, funcs[index]) }
		}
		prependCopy := func(index int) func([]CheckedFunc) []CheckedFunc {
			return func(funcs []CheckedFunc) []CheckedFunc {
				return append([]CheckedFunc{funcs[index]}, funcs...)
			}
		}
		variants := []struct {
			name    string
			kind    string
			program *CheckedProgram
		}{
			{"as checked", "", checked},
			{"caller repeated last", "repeat",
				enumFieldProgramVariantV13(checked, appendCopy(step))},
			{"caller repeated first", "repeat",
				enumFieldProgramVariantV13(checked, prependCopy(step))},
			{"callee repeated last", "repeat",
				enumFieldProgramVariantV13(checked, appendCopy(callee))},
			{"callee repeated first", "repeat",
				enumFieldProgramVariantV13(checked, prependCopy(callee))},
			{"main repeated last", "repeat",
				enumFieldProgramVariantV13(checked, appendCopy(main))},
			{"main repeated first", "repeat",
				enumFieldProgramVariantV13(checked, prependCopy(main))},
			{"unflagged caller copy first", "repeat", enumFieldProgramVariantV13(checked,
				func(funcs []CheckedFunc) []CheckedFunc {
					copied := funcs[step]
					copied.ExplicitMemoryRuntimeV2 = false
					return append([]CheckedFunc{copied}, funcs...)
				})},
			{"unflagged caller copy last", "repeat", enumFieldProgramVariantV13(checked,
				func(funcs []CheckedFunc) []CheckedFunc {
					copied := funcs[step]
					copied.CanonicalAggregateReleaseV1 = false
					return append(funcs, copied)
				})},
			{"caller off the explicit runtime", "flag", enumFieldProgramVariantV13(checked,
				func(funcs []CheckedFunc) []CheckedFunc {
					funcs[step].ExplicitMemoryRuntimeV2 = false
					return funcs
				})},
			{"caller without canonical release", "flag", enumFieldProgramVariantV13(checked,
				func(funcs []CheckedFunc) []CheckedFunc {
					funcs[step].CanonicalAggregateReleaseV1 = false
					return funcs
				})},
			{"callee not declared", "callee", enumFieldProgramVariantV13(checked,
				func(funcs []CheckedFunc) []CheckedFunc {
					return append(funcs[:callee:callee], funcs[callee+1:]...)
				})},
			{"callee without a declaration", "callee", enumFieldProgramVariantV13(checked,
				func(funcs []CheckedFunc) []CheckedFunc {
					funcs[callee].Decl = nil
					return funcs
				})},
			{"no functions", "", enumFieldProgramVariantV13(checked,
				func([]CheckedFunc) []CheckedFunc { return nil })},
		}
		names := []string{"absent", ""}
		for index := range checked.Funcs {
			names = append(names, checked.Funcs[index].Name)
		}
		for _, variant := range variants {
			for _, name := range names {
				label := fmt.Sprintf("%s, %s, function %q", source.name, variant.name, name)
				want := enumFieldTransferCallerReferenceV13(variant.program, name)
				if got := EnumFieldTransferCallerV13(variant.program, name); got != want {
					t.Fatalf("%s: proved = %v, the eager table gives %v", label, got, want)
				}
				switch {
				case want && (name != "step" || variant.kind != ""):
					t.Fatalf("%s: proved, want a refusal", label)
				case want:
					proved++
				case name == "step" && source.proved && variant.kind == "repeat":
					refusedByRepeat++
				case name == "step" && source.proved && variant.kind == "flag":
					refusedByFlag++
				case name == "step" && source.proved && variant.kind == "callee":
					refusedByCallee++
				}
			}
		}
		if got := EnumFieldTransferCallerV13(checked, "step"); got != source.proved {
			t.Fatalf("%s: step proved = %v, want %v", source.name, got, source.proved)
		}
		if len(checked.Funcs) <= main || checked.Funcs[step].Name != "step" ||
			checked.Funcs[step].Decl == nil || checked.Funcs[callee].Decl == nil ||
			checked.Funcs[step].ExplicitMemoryRuntimeV2 != source.explicit ||
			!checked.Funcs[step].CanonicalAggregateReleaseV1 {
			t.Fatalf("%s: a variant changed the checked program", source.name)
		}
	}
	if proved != 3 || refusedByRepeat != 3*8 || refusedByFlag != 3*2 || refusedByCallee != 3*2 {
		t.Fatalf("proved %d callers; refused %d by a repeated name, %d by a flag, %d by the callee",
			proved, refusedByRepeat, refusedByFlag, refusedByCallee)
	}
	if EnumFieldTransferCallerV13(nil, "step") || enumFieldTransferCallerReferenceV13(nil, "step") {
		t.Fatal("no program proved a caller")
	}
}

// The table is built only when a caller proof asks for a callee: a frame that
// is refused before its call never asks, and a proved caller asks once.
func TestEnumFieldTransferCallerV13AsksForDeclsOnlyAtTheCall(t *testing.T) {
	checked := checkEnumFieldTransferV13(
		t, enumFieldPreludeV13+enumFieldConsumeCallerV13+enumFieldMainV13, true,
	)
	for name, wantAsked := range map[string]int{"step": 1, "measure": 0, "main": 0} {
		fn := checkedFuncV13(t, checked, name)
		decls := enumFieldProgramDeclsV13{program: checked}
		asked := 0
		proved := enumFieldTransferCallerV13(fn.Decl, checked.FuncSigs[name], checked.FuncSigs,
			checked.Types, fn.Module, fn.Imports,
			func(callee string) (semanticInterproceduralFunction, bool) {
				asked++
				return decls.lookup(callee)
			})
		if proved != (name == "step") || asked != wantAsked || decls.built != (wantAsked != 0) {
			t.Fatalf("%s: proved = %v after %d lookups, table built = %v",
				name, proved, asked, decls.built)
		}
	}
}

func TestEnumFieldProgramDeclsV13(t *testing.T) {
	checked := checkEnumFieldTransferV13(
		t, enumFieldPreludeV13+enumFieldConsumeCallerV13+enumFieldMainV13, true,
	)
	decls := enumFieldProgramDeclsV13{program: checked}
	if decls.built || decls.byName != nil {
		t.Fatal("the table exists before the first lookup")
	}
	for index := range checked.Funcs {
		fn := &checked.Funcs[index]
		got, declared := decls.lookup(fn.Name)
		if !declared || got.fn != fn.Decl || got.module != fn.Module || got.interfaceModule ||
			fmt.Sprint(got.imports) != fmt.Sprint(fn.Imports) || got.globals != nil {
			t.Fatalf("lookup of %q = %+v, %v", fn.Name, got, declared)
		}
	}
	if len(decls.byName) != len(checked.Funcs) || !decls.unique() {
		t.Fatalf("the table holds %d of %d functions", len(decls.byName), len(checked.Funcs))
	}
	for _, name := range []string{"absent", ""} {
		if got, declared := decls.lookup(name); declared || got.fn != nil {
			t.Fatalf("lookup of %q = %+v, %v", name, got, declared)
		}
	}

	// A repeated name, wherever it sits, leaves nothing declared, on the first
	// question and on every later one.
	for position := 0; position <= len(checked.Funcs); position++ {
		for repeated := range checked.Funcs {
			program := enumFieldProgramVariantV13(checked,
				func(funcs []CheckedFunc) []CheckedFunc {
					out := append([]CheckedFunc(nil), funcs[:position]...)
					out = append(out, funcs[repeated])
					return append(out, funcs[position:]...)
				})
			for _, uniqueFirst := range []bool{true, false} {
				decls := enumFieldProgramDeclsV13{program: program}
				if uniqueFirst && decls.unique() {
					t.Fatalf("function %d repeated at %d: names are unique", repeated, position)
				}
				for round := 0; round < 2; round++ {
					for index := range program.Funcs {
						if got, declared := decls.lookup(program.Funcs[index].Name); declared ||
							got.fn != nil {
							t.Fatalf("function %d repeated at %d: %q is declared",
								repeated, position, program.Funcs[index].Name)
						}
					}
					if decls.unique() || !decls.built || decls.byName != nil {
						t.Fatalf("function %d repeated at %d: names are unique", repeated, position)
					}
				}
			}
		}
	}

	// A program with no functions declares nothing and repeats nothing.
	empty := enumFieldProgramDeclsV13{program: &CheckedProgram{}}
	if _, declared := empty.lookup("step"); declared || !empty.unique() {
		t.Fatal("an empty program declares a function or repeats a name")
	}
}
