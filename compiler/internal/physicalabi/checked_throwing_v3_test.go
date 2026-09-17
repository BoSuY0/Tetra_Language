package physicalabi

import (
	"fmt"
	"strings"
	"testing"

	"tetra_language/compiler/internal/callabi"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/semantics"
)

func TestDeriveLinuxX64CheckedThrowingFunctionV3(t *testing.T) {
	for _, width := range []int{1, 2, 8, 9, 12} {
		for _, raw := range []bool{false, true} {
			t.Run(fmt.Sprintf("width%d/raw%t", width, raw), func(t *testing.T) {
				var source strings.Builder
				source.WriteString("enum Failure:\n    case absent\n    case bad\nstruct Value:\n")
				var fields []string
				for i := 0; i < width; i++ {
					fmt.Fprintf(&source, "    field%d: Int\n", i)
					fields = append(fields, fmt.Sprintf("field%d: %d", i, i))
				}
				errorType, errorSlots := "Failure", 1
				if raw {
					errorType, errorSlots = "raw.AllocateError", 2
				}
				fmt.Fprintf(&source, "func worker() -> Value throws %s uses mem:\n", errorType)
				fmt.Fprintf(&source, "    return Value(%s)\n", strings.Join(fields, ", "))
				source.WriteString("func main() -> Int:\n    return 0\n")
				parsed, err := frontend.Parse([]byte(source.String()))
				if err != nil {
					t.Fatal(err)
				}
				checked, err := semantics.Check(parsed)
				if err != nil {
					t.Fatal(err)
				}
				sig := checked.FuncSigs["worker"]
				if err := ValidateInheritedMemoryValueSignatureV3("worker", sig, checked.Types); err != nil {
					t.Fatal(err)
				}
				abi, err := DeriveLinuxX64CheckedFunctionV3(
					"worker", sig, checked.Types, nil, LinuxX64TetraFunctionV3,
				)
				if err != nil {
					t.Fatal(err)
				}
				if abi.ResultValueSlots != width || abi.ErrorValueSlots != errorSlots ||
					abi.ResultSlotCount != width+errorSlots+1 || abi.StatusSlot != width+errorSlots ||
					!abi.Throws || !abi.UsesMemory || (abi.SRetFrame != nil) != (width+errorSlots+1 > 10) {
					t.Fatalf("throwing value ABI: %#v", abi)
				}
				if err := callabi.ValidateLinuxX64CallABIV3(*abi); err != nil {
					t.Fatal(err)
				}
				if sig.ReturnSlots != checked.FuncSigs["worker"].ReturnSlots {
					t.Fatal("derivation changed the checked signature")
				}
				for _, slots := range []int{-1, sig.ReturnSlots - 1, sig.ReturnSlots + 1} {
					bad := sig
					bad.ReturnSlots = slots
					if _, err := DeriveLinuxX64CheckedFunctionV3(
						"worker", bad, checked.Types, nil, LinuxX64TetraFunctionV3,
					); err == nil {
						t.Fatalf("accepted checked return width %d", slots)
					}
				}
			})
		}
	}
}
