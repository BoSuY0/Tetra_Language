package plir

import (
	"strings"
	"testing"
)

const throwingOwnedErrorScalarThrowSourceV14 = `enum Fault:
    case code(Int)
    case bytes([]u8)
    case halt
enum Frame:
    case empty
    case pair([]u8, []u8)
func fill() -> []u8 uses alloc, mem:
    return core.make_u8(64)
func make(mode: Int) -> []u8 throws Fault uses alloc, mem:
    if mode == 1:
        throw Fault.bytes(fill())
    if mode == 2:
        throw Fault.code(5)
    if mode == 3:
        throw Fault.halt
    return fill()
func step(mode: Int) -> Int throws Fault uses alloc, mem:
    let frame: Frame = Frame.pair(fill(), try make(mode))
    match frame:
    case Frame.pair(first, second):
        return first.len + second.len - 128
    case Frame.empty:
        return 1
func main() -> Int uses alloc, mem:
    return catch step(2):
    case Fault.bytes(bytes):
        bytes.len - 64
    case Fault.code(code):
        code - 5
    case Fault.halt:
        0
`

// A scalar or payload-free case of an owned error enum births no `$throw`
// leaf, so its throw transfers nothing while the owned throw keeps its leaf.
func TestThrowingOwnedErrorScalarThrowV14(t *testing.T) {
	program, err := FromCheckedProgram(
		checkedGlobalWritebackV10(t, throwingOwnedErrorScalarThrowSourceV14))
	if err != nil {
		t.Fatal(err)
	}
	if err := VerifyProgram(program); err != nil {
		t.Fatalf("scalar throws failed release verification: %v", err)
	}
	owned, scalar := 0, 0
	for _, fn := range program.Funcs {
		if fn.Name != "make" {
			continue
		}
		for _, op := range fn.Ops {
			if op.Kind != "throw" {
				continue
			}
			inputs := strings.Join(op.Inputs, " ")
			switch {
			case strings.Contains(inputs, "$throw_scalar_v14"), inputs == "Fault.halt":
				scalar++
				if len(op.ReleaseUses) != 0 || strings.Contains(inputs, "$throw.") {
					t.Fatalf("scalar throw %s carries an owned leaf: %v %+v", op.ID,
						op.Inputs, op.ReleaseUses)
				}
			case strings.Contains(inputs, "$throw.bytes.0"):
				owned++
				if len(op.ReleaseUses) != 1 || op.ReleaseUses[0].Role != "transfer" {
					t.Fatalf("owned throw %s lost its transfer: %+v", op.ID, op.ReleaseUses)
				}
			}
		}
	}
	if owned != 1 || scalar != 2 {
		t.Fatalf("throws owned=%d scalar=%d, want 1 and 2", owned, scalar)
	}
}

func TestThrowingOwnedErrorScalarThrowInputV14(t *testing.T) {
	for path, want := range map[string]string{
		"":              valueID(ValueLocal, "$throw_scalar_v14"),
		"$throw":        valueID(ValueLocal, "$throw_scalar_v14"),
		"$throw.code.0": valueID(ValueLocal, "$throw_scalar_v14"),
		"$throwx":       "$throwx",
		"local:value":   "local:value",
	} {
		if got := throwingOwnedErrorScalarThrowInputV14(path); got != want {
			t.Fatalf("input(%q) = %q, want %q", path, got, want)
		}
	}
}

const throwingOptionalCatchSourceV14 = `enum Failure:
    case stopped
func fill() -> []u8 uses alloc, mem:
    return core.make_u8(64)
func make_optional(flag: Bool) -> []u8? throws Failure uses alloc, mem:
    if flag:
        throw Failure.stopped
    return fill()
func step(i: Int) -> Int uses alloc, mem:
    let value: []u8? = catch make_optional(i % 2 == 0):
    case Failure.stopped:
        none
    if let a = value:
        return a.len - 64
    return 0
func main() -> Int uses alloc, mem:
    return step(1) + step(2)
`

// The optional none catch frame is admitted on explicit v2: the call births
// the catch result once in the call block, before the outcomes split, and the
// frame keeps an exact release lifecycle instead of the aggregate transfer
// quarantine.
func TestThrowingOptionalCatchLetV14(t *testing.T) {
	program, err := FromCheckedProgram(
		checkedGlobalWritebackV10(t, throwingOptionalCatchSourceV14))
	if err != nil {
		t.Fatalf("optional catch PLIR: %v", err)
	}
	for _, fn := range program.Funcs {
		if fn.Name != "step" {
			continue
		}
		if fn.ReleaseUnsupported != nil {
			t.Fatalf("step lifecycle = %+v, want an admitted frame", fn.ReleaseUnsupported)
		}
		produced := 0
		for _, op := range fn.Ops {
			if op.Kind != OpCall || !strings.HasSuffix(op.CallTarget, "make_optional") ||
				len(op.Outputs) != 1 {
				continue
			}
			result, local := strings.CutPrefix(op.Outputs[0], string(ValueLocal)+":")
			if local && throwingOptionalCatchProducesV14(op, result) {
				produced++
			}
		}
		if produced != 1 {
			t.Fatalf("make_optional produces %d catch results, want 1", produced)
		}
		return
	}
	t.Fatal("step is missing")
}
