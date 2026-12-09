package plir

import "testing"

func TestIslandSumReleaseBindingsV2(t *testing.T) {
	for _, mutation := range []string{"none", "missing-birth", "missing-cleanup"} {
		t.Run(mutation, func(t *testing.T) {
			program := dataflowBlockLocalProgram(t, `enum Owner:
    case empty
    case held(island, []u8)
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let value: Owner = Owner.held(core.island_new(64), core.make_u8(3))
        return 0
`, true)
			fn := findFunction(t, program, "main")
			if fn.ReleaseUnsupported != nil || len(fn.ReleaseBindings) != 2 {
				t.Fatalf("sum bindings = %+v, quarantine = %+v", fn.ReleaseBindings, fn.ReleaseUnsupported)
			}
			island := ""
			for _, binding := range fn.ReleaseBindings {
				if binding.TypeName == "island" {
					island = binding.ID
					if len(binding.Tokens) != 0 || binding.ValueID != "local:value.held.0" {
						t.Fatalf("Island binding = %+v", binding)
					}
				} else if binding.TypeName != "[]u8" || len(binding.Tokens) != 1 {
					t.Fatalf("heap binding = %+v", binding)
				}
			}
			if island == "" {
				t.Fatal("missing Island capability binding")
			}
			changed := mutation == "none"
			if mutation == "missing-birth" {
				for i := range fn.Ops {
					for j, use := range fn.Ops[i].ReleaseUses {
						if use.BindingID == island && use.Role == ReleaseUseProduce {
							fn.Ops[i].ReleaseUses = append(fn.Ops[i].ReleaseUses[:j], fn.Ops[i].ReleaseUses[j+1:]...)
							changed = true
							break
						}
					}
				}
			}
			if mutation == "missing-cleanup" {
				for i, action := range fn.CleanupPlan {
					if action.OwnerPath == "value.held.0" {
						fn.CleanupPlan = append(fn.CleanupPlan[:i], fn.CleanupPlan[i+1:]...)
						changed = true
						break
					}
				}
			}
			if !changed {
				t.Fatal("mutation did not find its target")
			}
			err := verifyCanonicalReleaseLifecycleWithDescriptorsV1(fn,
				releaseDescriptorsInPool(program.ReleaseDescriptorPool))
			if mutation == "none" && err != nil || mutation != "none" && err == nil {
				t.Fatalf("sum release verification: %v", err)
			}
		})
	}
}
