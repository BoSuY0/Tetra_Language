package physicalabi

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/semantics"
)

func TestValidateInheritedMemoryValueSignatureV3AllowsMemoryAllocationAndCapability(t *testing.T) {
	types := map[string]*semantics.TypeInfo{
		"Int": {Kind: semantics.TypeI32, SlotCount: 1},
	}
	for _, effects := range [][]string{
		{"mem"},
		{"alloc", "mem"},
		{"capability", "mem"},
		{"alloc", "capability", "mem"},
	} {
		t.Run(strings.Join(effects, "+"), func(t *testing.T) {
			err := ValidateInheritedMemoryValueSignatureV3("memory_body", semantics.FuncSig{
				Effects:     effects,
				ReturnType:  "Int",
				ReturnSlots: 1,
			}, types)
			if err != nil {
				t.Fatalf("ValidateInheritedMemoryValueSignatureV3: %v", err)
			}
		})
	}
	for _, effects := range [][]string{
		{"alloc"},
		{"mem", "alloc"},
		{"alloc", "io", "mem"},
	} {
		t.Run("reject_"+strings.Join(effects, "+"), func(t *testing.T) {
			err := ValidateInheritedMemoryValueSignatureV3("memory_body", semantics.FuncSig{
				Effects: effects,
			}, types)
			const want = "requires mem with optional alloc and capability effects"
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Fatalf("ValidateInheritedMemoryValueSignatureV3 error = %v", err)
			}
		})
	}
}

func TestInheritedMemoryThrowingEnumV3RejectsForgedLayout(t *testing.T) {
	const source = `
struct Pair:
    first: Int
    second: Int
enum Failure:
    case absent
    case detail(Pair)
func worker() -> Int throws Failure uses mem:
    return 0
func main() -> Int:
    return 0
`
	for name, mutate := range map[string]func(*semantics.TypeInfo){
		"valid": func(*semantics.TypeInfo) {},
		"width": func(info *semantics.TypeInfo) { info.SlotCount++ },
		"owned": func(info *semantics.TypeInfo) { info.RuntimeOwned = true },
		"map":   func(info *semantics.TypeInfo) { delete(info.CaseMap, "detail") },
		"ordinal": func(info *semantics.TypeInfo) {
			info.EnumCases[1].Ordinal = 0
		},
		"payload-width": func(info *semantics.TypeInfo) {
			info.EnumCases[1].PayloadSlots[0]++
		},
		"case-width": func(info *semantics.TypeInfo) {
			info.EnumCases[1].SlotCount++
		},
		"recursive": func(info *semantics.TypeInfo) {
			info.EnumCases[1].PayloadTypes[0] = "Failure"
		},
		"unknown": func(info *semantics.TypeInfo) {
			info.EnumCases[1].PayloadTypes[0] = "Unknown"
		},
		"callback": func(info *semantics.TypeInfo) {
			info.EnumCases[1].PayloadFunctionTypes = []bool{true}
		},
		"callback-return": func(info *semantics.TypeInfo) {
			info.EnumCases[1].PayloadFunctionReturns = []string{"Int"}
		},
		"callback-effects": func(info *semantics.TypeInfo) {
			info.EnumCases[1].PayloadFunctionEffects = [][]string{{"mem"}}
		},
		"metadata-arity": func(info *semantics.TypeInfo) {
			info.EnumCases[1].PayloadFunctionTypes = []bool{false, false}
		},
	} {
		t.Run(name, func(t *testing.T) {
			parsed, err := frontend.Parse([]byte(source))
			if err != nil {
				t.Fatal(err)
			}
			checked, err := semantics.Check(parsed)
			if err != nil {
				t.Fatal(err)
			}
			info := checked.Types["Failure"]
			mutate(info)
			// Keep the map synchronized, except when testing a missing entry.
			if name != "map" {
				for _, variant := range info.EnumCases {
					info.CaseMap[variant.Name] = variant
				}
			}
			err = ValidateInheritedMemoryValueSignatureV3(
				"worker", checked.FuncSigs["worker"], checked.Types,
			)
			if (err == nil) != (name == "valid") {
				t.Fatalf("enum admission: %v", err)
			}
		})
	}
}

func TestInheritedMemoryRawErrorV3RequiresFrozenPrelude(t *testing.T) {
	for _, mutation := range []string{"valid", "width", "kind", "case", "physical-width", "owned"} {
		t.Run(mutation, func(t *testing.T) {
			parsed, err := frontend.Parse([]byte("func main() -> Int:\n    return 0\n"))
			if err != nil {
				t.Fatal(err)
			}
			checked, err := semantics.Check(parsed)
			if err != nil {
				t.Fatal(err)
			}
			info := checked.Types["raw.AllocateError"]
			switch mutation {
			case "width":
				info.SlotCount++
			case "kind":
				info.Kind = semantics.TypeStruct
			case "case":
				info.EnumCases[0].Name = "forged"
			case "physical-width":
				info.MemoryRawPhysicalSlots++
			case "owned":
				info.RuntimeOwned = true
			}
			sig := semantics.FuncSig{
				ReturnType: checked.FuncSigs["main"].ReturnType, ReturnSlots: 4,
				ThrowsType: "raw.AllocateError", Effects: []string{"mem"},
			}
			err = ValidateInheritedMemoryValueSignatureV3("worker", sig, checked.Types)
			if (err == nil) != (mutation == "valid") {
				t.Fatalf("raw error admission: %v", err)
			}
		})
	}
}
