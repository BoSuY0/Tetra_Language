package plir

import "testing"

func TestIslandConditionalResultBindingsV2(t *testing.T) {
	for _, mutation := range []string{"none", "produce", "drop"} {
		t.Run(mutation, func(t *testing.T) {
			program := dataflowBlockLocalProgram(t, `enum Choice:
    case first(island)
    case second(island)
func create(flag: Bool) -> Choice
uses alloc, islands, mem:
    unsafe:
        if flag:
            return Choice.first(core.island_new(64))
        return Choice.second(core.island_new(64))
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let value: Choice = create(true)
        drop(value)
        return 0
`, true)
			fn := findFunction(t, program, "main")
			if fn.ReleaseUnsupported != nil || len(fn.ReleaseBindings) != 2 {
				t.Fatalf("conditional bindings = %+v, quarantine = %+v",
					fn.ReleaseBindings, fn.ReleaseUnsupported)
			}
			paths := map[string]bool{}
			for _, binding := range fn.ReleaseBindings {
				if binding.TypeName != "island" || len(binding.Tokens) != 0 || len(binding.DropFlags) != 0 {
					t.Fatalf("Island acquired heap authority: %+v", binding)
				}
				paths[binding.ValueID] = true
			}
			if !paths["local:value.first.0"] || !paths["local:value.second.0"] {
				t.Fatalf("possible result paths = %v", paths)
			}
			changed := mutation == "none"
			for i := range fn.Ops {
				if changed {
					break
				}
				for j, use := range fn.Ops[i].ReleaseUses {
					if string(use.Role) == mutation {
						fn.Ops[i].ReleaseUses = append(fn.Ops[i].ReleaseUses[:j], fn.Ops[i].ReleaseUses[j+1:]...)
						changed = true
						break
					}
				}
			}
			if !changed {
				t.Fatal("mutation found no possible result authority")
			}
			err := verifyCanonicalReleaseLifecycleWithDescriptorsV1(fn,
				releaseDescriptorsInPool(program.ReleaseDescriptorPool))
			if mutation == "none" && err != nil || mutation != "none" && err == nil {
				t.Fatalf("conditional PLIR authority = %v", err)
			}
		})
	}
}
