package semantics

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
)

const throwingOwnedErrorMultiSourceV14 = `enum Fault:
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
    return fill()
func step(mode: Int) -> Int throws Fault uses alloc, mem:
    let frame: Frame = Frame.pair(fill(), try make(mode))
    return 0
func main() -> Int uses alloc, mem:
    return catch step(2):
    case Fault.bytes(bytes):
        bytes.len - 64
    case _:
        0
`

func checkThrowingOwnedErrorV14(source string) (*CheckedProgram, error) {
	file, err := frontend.ParseFile([]byte(source), "throwing-owned-error-v14.tetra")
	if err != nil {
		return nil, err
	}
	return CheckWorldOpt(&module.World{
		EntryModule: file.Module,
		Files:       []*frontend.FileAST{file},
		ByModule:    map[string]*frontend.FileAST{file.Module: file},
	}, CheckOptions{
		RequireMain: true, CanonicalAggregateReleaseV1: true,
		ExplicitMemoryRuntimeV2: true,
	})
}

func TestThrowingOwnedErrorScalarThrowV14(t *testing.T) {
	checked, err := checkThrowingOwnedErrorV14(throwingOwnedErrorMultiSourceV14)
	if err != nil {
		t.Fatalf("multi-variant owned error was refused: %v", err)
	}
	funcs := map[string]CheckedFunc{}
	for _, fn := range checked.Funcs {
		funcs[fn.Name] = fn
	}
	if !CheckedThrowingOwnedErrorProducerV12(funcs["make"], checked.FuncSigs, checked.Types) {
		t.Fatal("producer with a scalar throw lost its owned error proof")
	}
	for name, want := range map[string]bool{
		"i32": true, "bool": true, "u8": true, "[]u8": false, "Frame": false, "Fault": false,
	} {
		if got := throwingOwnedErrorScalarPayloadV14(name, checked.Types); got != want {
			t.Fatalf("scalar payload(%s) = %t, want %t", name, got, want)
		}
	}
	for _, row := range []struct {
		errorType, caseName string
		want                bool
	}{
		{"Fault", "code", true}, {"Fault", "halt", true}, {"Fault", "bytes", false},
		{"Fault", "missing", false}, {"Frame", "empty", false},
	} {
		got := ThrowingOwnedErrorScalarCaseV14(row.errorType, row.caseName, checked.Types)
		if got != row.want {
			t.Fatalf("scalar case(%s.%s) = %t, want %t", row.errorType, row.caseName, got,
				row.want)
		}
	}
	// A payload-free scalar case births nothing, so its throw is admitted.
	payloadFree := strings.Replace(throwingOwnedErrorMultiSourceV14,
		"throw Fault.code(5)", "throw Fault.halt", 1)
	if _, err := checkThrowingOwnedErrorV14(payloadFree); err != nil {
		t.Fatalf("payload-free scalar throw was refused: %v", err)
	}
	transport := "release-bearing errors require catch-path owner transport"
	for name, source := range map[string]string{
		"impure_payload": strings.Replace(throwingOwnedErrorMultiSourceV14,
			"throw Fault.code(5)", "throw Fault.code(fill().len)", 1),
		"two_owned_cases": strings.Replace(throwingOwnedErrorMultiSourceV14,
			"    case halt\n", "    case text(String)\n", 1),
	} {
		if _, err := checkThrowingOwnedErrorV14(source); err == nil ||
			!strings.Contains(err.Error(), transport) {
			t.Fatalf("%s: check = %v, want %q", name, err, transport)
		}
	}
}
