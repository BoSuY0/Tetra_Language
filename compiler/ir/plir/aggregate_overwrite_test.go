package plir

import (
	"strings"
	"testing"
	"tetra_language/compiler/frontend/module"
	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/sema/semantics"
)

// Two exits copy a String into the same return field. The later copy keeps
// its own allocation identity under the field's overwrite name and is the
// field's birth on its own exit, so each exit transfers exactly its own copy.
const aggregateOverwriteReturnCopyV15 = `struct Named:
    name: String
    id: Int
func make(n: Int) -> Named uses alloc, mem:
    if n == 0:
        return Named(name: "abc".copy(), id: 0)
    let inner: Named = make(n - 1)
    return Named(name: inner.name.copy(), id: inner.id + 1)
func main() -> Int uses alloc, mem:
    let rec: Named = make(3)
    return rec.id + rec.name.len - 6
`

func aggregateOverwriteProgramV15(t *testing.T, source string) *Program {
	t.Helper()
	file, err := frontend.ParseFile([]byte(source), "main.tetra")
	if err != nil {
		t.Fatal(err)
	}
	checked, err := semantics.CheckWorldOpt(&module.World{
		EntryModule: file.Module, Files: []*frontend.FileAST{file},
		ByModule: map[string]*frontend.FileAST{file.Module: file},
	}, semantics.CheckOptions{RequireMain: true, CanonicalAggregateReleaseV1: true,
		ExplicitMemoryRuntimeV2: true})
	if err != nil {
		t.Fatal(err)
	}
	prog, err := FromCheckedProgram(checked)
	if err != nil {
		t.Fatalf("plir: %v", err)
	}
	if err := VerifyProgram(prog); err != nil {
		t.Fatalf("verify: %v", err)
	}
	return prog
}

func TestAggregateOverwriteV15ReturnFieldCopyPerExit(t *testing.T) {
	prog := aggregateOverwriteProgramV15(t, aggregateOverwriteReturnCopyV15)
	var fn *Function
	for index := range prog.Funcs {
		if prog.Funcs[index].Name == "make" || strings.HasSuffix(prog.Funcs[index].Name, ".make") {
			fn = &prog.Funcs[index]
		}
	}
	if fn == nil {
		t.Fatal("make not lowered to PLIR")
	}
	byID := map[string]ReleaseBindingV1{}
	for _, binding := range fn.ReleaseBindings {
		byID[binding.ID] = binding
	}
	var births, transfers []string
	for _, op := range fn.Ops {
		for _, use := range op.ReleaseUses {
			binding := byID[use.BindingID]
			if binding.TypeName != "str" || !strings.Contains(binding.ValueID, "$return.name") {
				continue
			}
			switch {
			case op.Kind == OpAllocIntent && use.Role == ReleaseUseProduce:
				births = append(births, binding.ValueID)
			case op.Kind == OpReturn && use.Role == ReleaseUseTransfer:
				transfers = append(transfers, binding.ValueID)
			}
		}
	}
	if len(births) != 2 || births[0] != "alloc_intent:$return.name" ||
		!strings.HasPrefix(births[1], "alloc_intent:$return.name$overwrite") {
		t.Fatalf("return field copy births = %v", births)
	}
	if len(transfers) != 2 || transfers[0] != births[0] || transfers[1] != births[1] {
		t.Fatalf("return transfers = %v, want the births %v", transfers, births)
	}
}

// A single exit keeps the field path itself as the copy's birth.
func TestAggregateOverwriteV15SingleExitCopyKeepsFieldPath(t *testing.T) {
	prog := aggregateOverwriteProgramV15(t, `struct Named:
    name: String
func make() -> Named uses alloc, mem:
    return Named(name: "abc".copy())
func main() -> Int uses alloc, mem:
    let rec: Named = make()
    return rec.name.len - 3
`)
	for _, fn := range prog.Funcs {
		for _, value := range fn.Values {
			if strings.Contains(value.ID, "$overwrite") {
				t.Fatalf("%s stages %s", fn.Name, value.ID)
			}
		}
	}
}

func TestSumPayloadLeafRestV16(t *testing.T) {
	for _, row := range []struct {
		rest         string
		direct, want bool
	}{
		{"box.0.data", true, true},
		{"value.box.0", false, true},
		{"value.box.0", true, false},
		{"box", true, false},
		{"box.x", false, false},
		{"$overwrite2.box.0", true, false},
	} {
		if got := sumPayloadLeafRestV16(row.rest, row.direct); got != row.want {
			t.Errorf("sumPayloadLeafRestV16(%q, %v) = %v", row.rest, row.direct, got)
		}
	}
}

// A guard or an unborn-leaf aggregate birth of the sum root reads no payload
// leaf storage; an exact leaf read, a live leaf and an expression input still
// count as reads. A guard of a leaf that an explicit drop released, not an
// overwrite, still counts as a read too.
func TestReleaseDataflowInactiveSumRootReadV16(t *testing.T) {
	leaf := "alloc_intent:m.data.0"
	group := map[string]bool{"leaf": true}
	retire := func(note string) Function {
		return Function{Ops: []Operation{{Kind: OpRelease, Note: note,
			ReleaseUses: []ReleaseUseV1{{BindingID: "leaf", Role: ReleaseUseDrop}}}}}
	}
	overwrite := retire("owned overwrite drops previous value after RHS evaluation")
	dropped := retire("explicit drop")
	if got := releaseDataflowInactiveSumRootReadV16(dropped, group, leaf,
		Operation{Kind: OpGuard, Inputs: []string{"m"}}, releaseReleasedV1); got {
		t.Fatalf("guard of an explicitly dropped leaf = true, want false")
	}
	if got := releaseDataflowInactiveSumRootReadV16(dropped, group, leaf,
		Operation{Kind: OpGuard, Inputs: []string{"m"}}, releaseUnbornV1); !got {
		t.Fatalf("guard of an unborn leaf = false, want true")
	}
	for _, row := range []struct {
		name  string
		op    Operation
		state releaseStateV1
		want  bool
	}{
		{"guard_released", Operation{Kind: OpGuard, Inputs: []string{"m"}},
			releaseReleasedV1, true},
		{"guard_unborn", Operation{Kind: OpGuard, Inputs: []string{"m"}}, releaseUnbornV1, true},
		{"guard_live", Operation{Kind: OpGuard, Inputs: []string{"m"}}, releaseLiveV1, false},
		{"aggregate_unborn", Operation{Kind: OpAggregate, Note: "struct aggregate",
			Inputs: []string{"m"}}, releaseUnbornV1, true},
		{"aggregate_other_root", Operation{Kind: OpAggregate, Note: "struct aggregate",
			Inputs: []string{"h.m"}}, releaseUnbornV1, false},
		{"aggregate_released", Operation{Kind: OpAggregate, Note: "struct aggregate",
			Inputs: []string{"m"}}, releaseReleasedV1, false},
		{"exact_leaf", Operation{Kind: OpGuard, Inputs: []string{"m.data.0"}},
			releaseReleasedV1, false},
		{"expression", Operation{Kind: OpGuard, Inputs: []string{"m.len()"}},
			releaseReleasedV1, false},
		{"assign", Operation{Kind: OpAssign, Inputs: []string{"m"}}, releaseReleasedV1, false},
	} {
		t.Run(row.name, func(t *testing.T) {
			got := releaseDataflowInactiveSumRootReadV16(overwrite, group, leaf, row.op,
				row.state)
			if got != row.want {
				t.Fatalf("inactive sum root read = %v, want %v", got, row.want)
			}
		})
	}
}

// A call root that a guarded enum field holds is dropped by the write that
// replaces it with a payload-less case, so the field releases its call
// result exactly once.
func TestAggregateOverwriteV16CallRootDroppedByEmptyWrite(t *testing.T) {
	prog := aggregateOverwriteProgramV15(t, `struct Box:
    data: []u8
enum Wrapped:
    case box(Box)
    case empty
struct Slot:
    value: Wrapped
func fresh() -> Wrapped uses alloc, mem:
    return Wrapped.box(Box(data: core.make_u8(32)))
func step(i: Int) -> Int uses alloc, mem:
    var slot: Slot = Slot(value: fresh())
    slot.value = Wrapped.empty
    match slot.value:
    case Wrapped.box(b):
        return b.data.len - 32
    case Wrapped.empty:
        return 0
func main() -> Int uses alloc, mem:
    return step(0)
`)
	for _, fn := range prog.Funcs {
		if fn.Name != "step" && !strings.HasSuffix(fn.Name, ".step") {
			continue
		}
		drops := 0
		for _, op := range fn.Ops {
			for _, use := range op.ReleaseUses {
				if op.Kind == OpRelease && use.Role == ReleaseUseDrop &&
					op.Inputs[0] == "local:slot.value" {
					drops++
				}
			}
		}
		if drops != 1 {
			t.Fatalf("call root drops = %d, want 1", drops)
		}
		return
	}
	t.Fatal("step not lowered to PLIR")
}
