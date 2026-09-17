package physicalabi

import (
	"fmt"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/semantics"
)

func TestInheritedOwnedRawSourceBoundaryV3(t *testing.T) {
	for _, typeName := range []string{"raw.Allocator", "raw.Allocation", "raw.FreeResult"} {
		for _, mutation := range []string{"valid", "import", "borrow", "inout", "missing-root",
			"wrong-root", "width", "owned-marker", "callable"} {
			t.Run(typeName+"/"+mutation, func(t *testing.T) {
				source := fmt.Sprintf("func worker(v: consume %s) -> Int uses mem:\n"+
					"    drop(v)\n    return 0\nfunc main() -> Int:\n    return 0\n", typeName)
				parsed, err := frontend.Parse([]byte(source))
				if err != nil {
					t.Fatal(err)
				}
				checked, err := semantics.Check(parsed)
				if err != nil {
					t.Fatal(err)
				}
				sig := checked.FuncSigs["worker"]
				switch mutation {
				case "import":
					sig.ReleaseContractLocal = false
				case "borrow", "inout":
					sig.ParamOwnership[0] = mutation
				case "missing-root":
					sig.ParamReleaseDescriptors[0] = nil
				case "wrong-root":
					sig.ParamReleaseDescriptors[0].DescriptorID = "forged"
				case "width":
					checked.Types[typeName].SlotCount++
				case "owned-marker":
					checked.Types[typeName].RuntimeOwned = false
				case "callable":
					sig.ParamFunctionTypes = []bool{true}
				}
				allowed := mutation == "valid" && typeName != "raw.FreeResult"
				err = ValidateInheritedMemorySourceSignatureV3("worker", sig, checked.Types)
				if (err == nil) != allowed {
					t.Fatalf("raw owner signature admission: %v", err)
				}
				if !allowed {
					return
				}
				if ValidateInheritedMemoryValueSignatureV3("worker", sig, checked.Types) == nil {
					t.Fatal("source owner permission escaped the imported-object boundary")
				}
				abi, err := DeriveLinuxX64CheckedFunctionV3("worker", sig, checked.Types,
					checked.ReleaseDescriptors, LinuxX64TetraFunctionV3)
				if err != nil {
					t.Fatal(err)
				}
				if abi.PhysicalParamSlots != checked.Types[typeName].SlotCount+2 ||
					len(abi.ParamTokenSlots) != 0 || !abi.UsesMemory {
					t.Fatalf("opaque owner physical transport duplicated authority: %+v", abi)
				}
			})
		}
	}
}
