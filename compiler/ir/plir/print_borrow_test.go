package plir

import (
	"strings"
	"testing"
)

func TestPrintBorrowsOwnedBytesWithCanonicalRelease(t *testing.T) {
	prog := dataflowBlockLocalProgram(t, `func main() -> Int uses alloc, io, mem:
    var bytes: []u8 = core.make_u8(2)
    bytes[0] = 65
    print(bytes)
    bytes[1] = 66
    print(bytes)
    return bytes.len - 2
`, true)
	if err := VerifyProgram(prog); err != nil {
		t.Fatal(err)
	}
}

func TestPrintBorrowRequiresTypedLiveOwnerWithoutAnOutput(t *testing.T) {
	for _, tc := range []struct {
		name       string
		typeName   string
		valueType  string
		beforeDrop bool
		outputs    []string
		want       string
	}{
		{"bytes", "[]u8", "[]u8", true, nil, ""},
		{"string", "str", "str", true, nil, ""},
		{"missing type", "[]u8", "", true, nil, "is taken by print"},
		{"wrong value type", "[]u8", "[]i32", true, nil, "is taken by print"},
		{"other element type", "[]i32", "[]i32", true, nil, "is taken by print"},
		{"output alias", "[]u8", "[]u8", true, []string{"keep"}, "is taken by print"},
		{"after release", "[]u8", "[]u8", false, nil, "is used after release"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			print := canonicalLoopProbeOpV1("op_print", OpPrint, []string{"a"}, tc.outputs)
			var before, after []Operation
			if tc.beforeDrop {
				before = []Operation{print}
			} else {
				after = []Operation{print}
			}
			fn := canonicalLoopOwnerProbeV1(tc.typeName, nil, before, after, nil)
			fn.Values[0].Type = tc.valueType
			err := verifyCanonicalReleaseLifecycleV1(fn)
			if tc.want == "" && err != nil || tc.want != "" &&
				(err == nil || !strings.Contains(err.Error(), tc.want)) {
				t.Fatalf("got %v, want %q", err, tc.want)
			}
		})
	}
}
