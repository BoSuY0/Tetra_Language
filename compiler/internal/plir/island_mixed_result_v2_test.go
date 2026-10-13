package plir

import "testing"

func TestIslandMixedConditionalBindingsV2(t *testing.T) {
	for _, mutation := range []string{
		"none",
		"produce-island",
		"produce-heap",
		"drop-island",
		"drop-heap",
	} {
		t.Run(mutation, func(t *testing.T) {
			program := dataflowBlockLocalProgram(t, `enum Owner:
    case empty
    case held(island, []u8)
func create(flag: Bool) -> Owner
uses alloc, islands, mem:
    unsafe:
        if flag:
            return Owner.held(core.island_new(64), make_u8(8))
        return Owner.empty
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let value: Owner = create(true)
        drop(value)
        return 0
`, true)
			fn := findFunction(t, program, "main")
			if fn.ReleaseUnsupported != nil || len(fn.ReleaseBindings) != 2 {
				t.Fatalf("mixed conditional bindings: %+v; quarantine: %+v",
					fn.ReleaseBindings, fn.ReleaseUnsupported)
			}
			domains := map[string]string{}
			for _, binding := range fn.ReleaseBindings {
				switch binding.TypeName {
				case "island":
					if len(binding.Tokens) != 0 || binding.ValueID != "local:value.held.0" {
						t.Fatalf("Island acquired heap authority: %+v", binding)
					}
					domains[binding.ID] = "island"
				case "[]u8":
					if len(binding.Tokens) != 1 || binding.ValueID != "local:value.held.1" {
						t.Fatalf("heap leaf lacks its own token: %+v", binding)
					}
					domains[binding.ID] = "heap"
				default:
					t.Fatalf("unexpected mixed binding: %+v", binding)
				}
			}
			changed := mutation == "none"
			for i := range fn.Ops {
				for j, use := range fn.Ops[i].ReleaseUses {
					if !changed && string(use.Role)+"-"+domains[use.BindingID] == mutation {
						fn.Ops[i].ReleaseUses = append(fn.Ops[i].ReleaseUses[:j], fn.Ops[i].ReleaseUses[j+1:]...)
						changed = true
						break
					}
				}
			}
			if !changed {
				t.Fatal("mutation found no matching mixed authority")
			}
			err := verifyCanonicalReleaseLifecycleWithDescriptorsV1(fn,
				releaseDescriptorsInPool(program.ReleaseDescriptorPool))
			if mutation == "none" && err != nil || mutation != "none" && err == nil {
				t.Fatalf("mixed PLIR authority = %v", err)
			}
		})
	}
}
