package physicalabi

import (
	"fmt"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/semantics"
)

func TestInheritedSliceResultSourceBoundaryV3(t *testing.T) {
	for _, element := range []string{"u8", "u16", "i32", "bool"} {
		for _, mutation := range []string{"valid", "explicit-owned", "borrow", "import",
			"root-missing", "root-forged", "width", "type-width", "element", "throw",
			"callback", "callback-return", "callback-effects", "callback-symbol", "raw"} {
			t.Run(element+"/"+mutation, func(t *testing.T) {
				parsed, err := frontend.Parse([]byte(fmt.Sprintf(
					"func produce() -> []%s uses alloc, mem:\n    return make_%s(19)\n"+
						"func main() -> Int:\n    return 0\n", element, element)))
				if err != nil {
					t.Fatal(err)
				}
				checked, err := semantics.Check(parsed)
				if err != nil {
					t.Fatal(err)
				}
				sig := checked.FuncSigs["produce"]
				switch mutation {
				case "explicit-owned":
					sig.ReturnOwnership = "owned"
				case "borrow":
					sig.ReturnOwnership = "borrow"
				case "import":
					sig.ReleaseContractLocal = false
				case "root-missing":
					sig.ReturnReleaseDescriptor = nil
				case "root-forged":
					sig.ReturnReleaseDescriptor.DescriptorID = "forged"
				case "width":
					sig.ReturnSlots++
				case "type-width":
					checked.Types[sig.ReturnType].SlotCount++
				case "element":
					checked.Types[sig.ReturnType].ElemType = "ptr"
				case "throw":
					sig.ThrowsType = "raw.AllocateError"
				case "callback":
					sig.ReturnFunctionType = true
				case "callback-return":
					sig.ReturnFunctionReturn = "i32"
				case "callback-effects":
					sig.ReturnFunctionEffects = []string{"mem"}
				case "callback-symbol":
					sig.ReturnFunctionSymbol = "forged"
				case "raw":
					sig.ReturnType = "raw.Allocation"
				}
				allowed := mutation == "valid" || mutation == "explicit-owned"
				err = ValidateInheritedMemorySourceSignatureV3("produce", sig, checked.Types)
				if (err == nil) != allowed {
					t.Fatalf("owned result boundary: %v", err)
				}
				if !allowed {
					return
				}
				if ValidateInheritedMemoryValueSignatureV3("produce", sig, checked.Types) == nil {
					t.Fatal("owned result crossed the imported-object boundary")
				}
				abi, err := DeriveLinuxX64CheckedFunctionV3("produce", sig, checked.Types,
					checked.ReleaseDescriptors, LinuxX64TetraFunctionV3)
				if err != nil {
					t.Fatal(err)
				}
				if abi.PhysicalParamSlots != 2 || abi.ResultSlotCount != 3 || !abi.UsesMemory {
					t.Fatalf("wrong owned result ABI: %+v", abi)
				}
			})
		}
	}
}
