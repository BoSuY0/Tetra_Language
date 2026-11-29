package plir

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/semantics"
)

const guardedSumPreludeV14 = `struct Box:
    data: []u8
enum Wrapped:
    case box(Box)
    case empty
func fill() -> []u8 uses alloc, mem:
    var bytes: []u8 = core.make_u8(4096)
    bytes[0] = 7
    return bytes
`

const guardedSumMainV14 = `func main() -> Int uses alloc, mem:
    return step(0)
`

func buildGuardedSumPLIRV14(t *testing.T, step string) (*Program, error) {
	t.Helper()
	src := guardedSumPreludeV14 + step + guardedSumMainV14
	file, err := frontend.ParseFile([]byte(src), "guarded_sum_v14.tetra")
	if err != nil {
		t.Fatal(err)
	}
	checked, err := semantics.CheckWorldOpt(&module.World{
		EntryModule: file.Module, Files: []*frontend.FileAST{file},
		ByModule: map[string]*frontend.FileAST{file.Module: file},
	}, semantics.CheckOptions{RequireMain: true, CanonicalAggregateReleaseV1: true,
		ExplicitMemoryRuntimeV2: true})
	if err != nil {
		return nil, err
	}
	return FromCheckedProgram(checked)
}

func guardedSumRebindsV14(program *Program, name string) []Operation {
	var rebinds []Operation
	for _, fn := range program.Funcs {
		if fn.Name != name {
			continue
		}
		for _, op := range fn.Ops {
			if op.Note == guardedSumZeroOwnerRebindNoteV14 {
				rebinds = append(rebinds, op)
			}
		}
	}
	return rebinds
}

// Replacing the only owning case with a payload-less case releases the old
// leaf and rebinds the root to a zero-owner value. The later tag test of the
// root is then not a read of released storage, and the verifier accepts it.
func TestGuardedSumV14ZeroOwnerRebindVerifies(t *testing.T) {
	for _, row := range []struct {
		name, step string
		rebinds    int
	}{
		{"replace_with_empty", `func step(i: Int) -> Int uses alloc, mem:
    var value: Wrapped = Wrapped.box(Box(data: fill()))
    value = Wrapped.empty
    match value:
    case Wrapped.box(box):
        return 1
    case Wrapped.empty:
        return 0
`, 1},
		{"unreachable_arm_reads_payload", `func step(i: Int) -> Int uses alloc, mem:
    var value: Wrapped = Wrapped.box(Box(data: fill()))
    value = Wrapped.empty
    match value:
    case Wrapped.box(box):
        return box.data[0] - 7
    case Wrapped.empty:
        return 0
`, 1},
		{"replace_twice", `func step(i: Int) -> Int uses alloc, mem:
    var value: Wrapped = Wrapped.box(Box(data: fill()))
    value = Wrapped.empty
    value = Wrapped.empty
    match value:
    case Wrapped.box(box):
        return 1
    case Wrapped.empty:
        return 0
`, 1},
		{"empty_then_rebox", `func step(i: Int) -> Int uses alloc, mem:
    var value: Wrapped = Wrapped.box(Box(data: fill()))
    value = Wrapped.empty
    value = Wrapped.box(Box(data: fill()))
    match value:
    case Wrapped.box(box):
        return box.data[0] - 7
    case Wrapped.empty:
        return 1
`, 1},
	} {
		t.Run(row.name, func(t *testing.T) {
			program, err := buildGuardedSumPLIRV14(t, row.step)
			if err != nil {
				t.Fatalf("build PLIR: %v", err)
			}
			if err := VerifyProgram(program); err != nil {
				t.Fatalf("verify: %v", err)
			}
			rebinds := guardedSumRebindsV14(program, "step")
			if len(rebinds) != row.rebinds {
				t.Fatalf("zero-owner rebinds = %d, want %d", len(rebinds), row.rebinds)
			}
			for _, op := range rebinds {
				if op.Kind != OpAssign || len(op.ReleaseUses) != 0 ||
					len(op.Outputs) != 1 || op.Outputs[0] != "value" {
					t.Fatalf("rebind mints release authority: %+v", op)
				}
			}
		})
	}
}

// A binder bound before the replacement still names the released payload.
// Reading it after the replacement stays a refused use after release.
func TestGuardedSumV14KeepsPayloadUseAfterReleaseRefused(t *testing.T) {
	for _, row := range []struct{ name, step string }{
		{"binder_read_after_replace", `func step(i: Int) -> Int uses alloc, mem:
    var value: Wrapped = Wrapped.box(Box(data: fill()))
    match value:
    case Wrapped.box(box):
        value = Wrapped.empty
        return box.data[0] - 7
    case Wrapped.empty:
        return 0
`},
		{"aliased_payload_view", `func step(i: Int) -> Int uses alloc, mem:
    var value: Wrapped = Wrapped.box(Box(data: fill()))
    match value:
    case Wrapped.box(box):
        let held: []u8 = box.data
        value = Wrapped.empty
        return held[0] - 7
    case Wrapped.empty:
        return 0
`},
	} {
		t.Run(row.name, func(t *testing.T) {
			_, err := buildGuardedSumPLIRV14(t, row.step)
			if err == nil || !strings.Contains(err.Error(), "used after replacement") {
				t.Fatalf("error = %v, want a use after replacement refusal", err)
			}
		})
	}
}

// A replacement that moves a new owning case in keeps the ordinary move and
// records no zero-owner rebind.
func TestGuardedSumV14OwningReplacementHasNoZeroRebind(t *testing.T) {
	program, err := buildGuardedSumPLIRV14(t, `func step(i: Int) -> Int uses alloc, mem:
    var value: Wrapped = Wrapped.box(Box(data: fill()))
    value = Wrapped.box(Box(data: fill()))
    match value:
    case Wrapped.box(box):
        return box.data[0] - 7
    case Wrapped.empty:
        return 1
`)
	if err != nil {
		t.Fatalf("build PLIR: %v", err)
	}
	if err := VerifyProgram(program); err != nil {
		t.Fatalf("verify: %v", err)
	}
	if rebinds := guardedSumRebindsV14(program, "step"); len(rebinds) != 0 {
		t.Fatalf("owning replacement recorded zero-owner rebinds: %+v", rebinds)
	}
}
