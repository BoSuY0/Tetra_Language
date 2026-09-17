package physicalabi

import (
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/semantics"
)

func inheritedAllocationProgramV3(t *testing.T) *semantics.CheckedProgram {
	t.Helper()
	file, err := frontend.ParseFile([]byte(`
struct Pair:
    first: []u8
    second: []u8
func move(src: consume Pair, out: inout Pair) -> Int uses mem:
    out = src
    return 0
func main() -> Int:
    return 0
`), "allocation.tetra")
	if err != nil {
		t.Fatal(err)
	}
	checked, err := semantics.CheckWorldOpt(&module.World{
		EntryModule: file.Module, Files: []*frontend.FileAST{file},
		ByModule: map[string]*frontend.FileAST{file.Module: file},
	}, semantics.CheckOptions{RequireMain: true, CanonicalAggregateReleaseV1: true})
	if err != nil {
		t.Fatal(err)
	}
	return checked
}

func TestInheritedAllocationSourceBoundaryV3(t *testing.T) {
	for _, mutation := range []string{"valid", "import", "borrow", "unowned", "missing-root",
		"wrong-root", "other-root", "record-width", "field-offset", "field-map", "field-width",
		"field-callable", "field-callback-ref", "slice-width", "slice-element", "slice-field",
		"slice-owned", "record-owned", "recursive", "unknown", "param-callable",
		"param-effects", "owned-return", "throwing", "raw-layout"} {
		t.Run(mutation, func(t *testing.T) {
			checked := inheritedAllocationProgramV3(t)
			sig := checked.FuncSigs["move"]
			pair, slice := checked.Types["Pair"], checked.Types["[]u8"]
			switch mutation {
			case "import":
				sig.ReleaseContractLocal = false
			case "borrow":
				sig.ParamOwnership[0] = "borrow"
			case "unowned":
				sig.ParamOwnership[0] = ""
			case "missing-root":
				sig.ParamReleaseDescriptors[0] = nil
			case "wrong-root":
				sig.ParamReleaseDescriptors[0].DescriptorID = "forged"
			case "other-root":
				sig.ParamReleaseDescriptors[0] = checked.FuncSigs["core.make_u8"].ReturnReleaseDescriptor
			case "record-width":
				pair.SlotCount++
			case "field-offset":
				pair.Fields[1].Offset = 0
			case "field-width":
				pair.Fields[0].SlotCount++
			case "field-map":
				delete(pair.FieldMap, "first")
			case "field-callable":
				pair.Fields[0].FunctionParamTypes = []string{"i32"}
			case "field-callback-ref":
				pair.Fields[0].FunctionTypeRef.Elem.Return = &frontend.TypeRef{Name: "i32"}
			case "slice-width":
				slice.SlotCount++
			case "slice-element":
				slice.ElemType = "ptr"
			case "slice-field":
				slice.Fields[0].Offset++
			case "slice-owned":
				slice.RuntimeOwned = true
			case "record-owned":
				pair.RuntimeOwned = true
			case "recursive":
				pair.Fields[0].TypeName = "Pair"
			case "unknown":
				pair.Fields[0].TypeName = "Unknown"
			case "param-callable":
				sig.ParamFunctionTypes = []bool{true}
			case "param-effects":
				sig.ParamFunctionEffects = [][]string{{"mem"}}
			case "owned-return":
				sig.ReturnOwnership = "owned"
			case "throwing":
				sig.ThrowsType = "raw.AllocateError"
			case "raw-layout":
				pair.MemoryRawPhysicalSlots = 4
			}
			if mutation != "field-map" {
				for _, field := range pair.Fields {
					pair.FieldMap[field.Name] = field
				}
			}
			err := ValidateInheritedMemorySourceSignatureV3("move", sig, checked.Types)
			if (err == nil) != (mutation == "valid") {
				t.Fatalf("allocation source admission: %v", err)
			}
			if mutation != "valid" {
				return
			}
			if ValidateInheritedMemoryValueSignatureV3("move", sig, checked.Types) == nil {
				t.Fatal("source allocation authority entered the imported-object boundary")
			}
			abi, err := DeriveLinuxX64CheckedFunctionV3("move", sig, checked.Types,
				checked.ReleaseDescriptors, LinuxX64TetraFunctionV3)
			if err != nil {
				t.Fatal(err)
			}
			if abi.PhysicalParamSlots != 16 || len(abi.ParamTokenSlots) != 6 ||
				abi.InoutValueSlots != 4 || abi.ResultSlotCount != 8 || !abi.UsesMemory {
				t.Fatalf("wrong allocation transport: %+v", abi)
			}
		})
	}
}
