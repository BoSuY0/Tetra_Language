package physicalabi

import (
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

func TestInheritedBorrowedAllocatorSourceBoundaryV3(t *testing.T) {
	const source = `
func worker(allocator: borrow raw.Allocator, mem: cap.mem) -> Int uses mem:
    return 0
func main() -> Int:
    return 0
`
	for _, mutation := range []string{"valid", "import", "consume", "implicit-owner",
		"release-root", "allocator-width", "allocator-owned", "allocator-constructible",
		"cap-width", "cap-kind", "cap-owned", "cap-result", "callable-marker",
		"callable-parameter", "callable-ownership", "callable-result", "callable-error",
		"callable-result-ownership", "callable-effects"} {
		t.Run(mutation, func(t *testing.T) {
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
			case "consume":
				sig.ParamOwnership[0] = "consume"
			case "implicit-owner":
				sig.ParamOwnership[0] = ""
			case "release-root":
				sig.ParamReleaseDescriptors = []*releasecontract.ReleaseDescriptorRefV1{{}}
			case "allocator-width":
				checked.Types["raw.Allocator"].SlotCount++
			case "allocator-owned":
				checked.Types["raw.Allocator"].RuntimeOwned = false
			case "allocator-constructible":
				checked.Types["raw.Allocator"].UserConstructible = true
			case "cap-width":
				checked.Types["cap.mem"].SlotCount++
			case "cap-kind":
				checked.Types["cap.mem"].Kind = semantics.TypeI32
			case "cap-owned":
				checked.Types["cap.mem"].RuntimeOwned = true
			case "cap-result":
				sig.ReturnType = "cap.mem"
			case "callable-marker":
				sig.ParamFunctionTypes = []bool{true}
			case "callable-parameter":
				sig.ParamFunctionParams = [][]string{{"Int"}}
			case "callable-ownership":
				sig.ParamFunctionOwnership = [][]string{{"borrow"}}
			case "callable-result":
				sig.ParamFunctionReturns = []string{"Int"}
			case "callable-error":
				sig.ParamFunctionThrows = []string{"Int"}
			case "callable-result-ownership":
				sig.ParamFunctionReturnOwnership = []string{"consume"}
			case "callable-effects":
				sig.ParamFunctionEffects = [][]string{{"mem"}}
			}
			err = ValidateInheritedMemorySourceSignatureV3("worker", sig, checked.Types)
			if (err == nil) != (mutation == "valid") {
				t.Fatalf("source signature validation: %v", err)
			}
			if mutation != "valid" {
				return
			}
			err = ValidateInheritedMemoryValueSignatureV3("worker", sig, checked.Types)
			if err == nil {
				t.Fatal("borrowed raw parameter escaped imported-object boundary")
			}
			abi, err := DeriveLinuxX64CheckedFunctionV3("worker", sig, checked.Types,
				checked.ReleaseDescriptors, LinuxX64TetraFunctionV3)
			if err != nil {
				t.Fatal(err)
			}
			if abi.PhysicalParamSlots != 5 || abi.ParamValueSlots != 3 || !abi.UsesMemory {
				t.Fatalf("borrowed allocator physical parameter layout: %+v", abi)
			}
		})
	}
}
