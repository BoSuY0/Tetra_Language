package plir

import (
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

func TestNestedConsumedParamDescriptorAncestryV2(t *testing.T) {
	for _, tc := range []struct {
		name, cases string
		want        int
	}{
		{"mixed-empty-first", "    case empty\n    case held(island, []u8)\n", 2},
		{"mixed-held-first", "    case held(island, []u8)\n    case empty\n", 2},
		{"shared-slot", "    case left(island)\n    case right(island)\n", 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source := "enum Inner:\n" + tc.cases +
				"func take(value: consume Inner?) -> Int:\n    return 0\n" +
				"func main() -> Int:\n    return 0\n"
			file, err := frontend.ParseFile([]byte(source), tc.name+".tetra")
			if err != nil {
				t.Fatal(err)
			}
			world := &module.World{EntryModule: file.Module, Files: []*frontend.FileAST{file},
				ByModule: map[string]*frontend.FileAST{file.Module: file}}
			checked, err := semantics.CheckWorldOpt(world, semantics.CheckOptions{
				RequireMain: true, CanonicalAggregateReleaseV1: true,
			})
			if err != nil {
				t.Fatal(err)
			}
			prog, err := FromCheckedProgram(checked)
			if err != nil {
				t.Fatal(err)
			}
			if err := VerifyProgram(prog); err != nil {
				t.Fatal(err)
			}
			var take Function
			for _, fn := range prog.Funcs {
				if fn.Name == "take" {
					take = fn
				}
			}
			if take.Summary == nil || len(take.ReleaseBindings) != tc.want {
				t.Fatalf("entry leaves = %+v", take.ReleaseBindings)
			}
			descriptors := make(map[string]releasecontract.ReleaseDescriptorV1)
			for _, descriptor := range prog.ReleaseDescriptorPool.Descriptors {
				descriptors[descriptor.ID] = descriptor
			}
			root := take.Summary.ParamReleaseDescriptors[0].DescriptorID
			leaves, ok := nestedConsumedParamDescriptorLeavesV2(root, descriptors)
			if !ok || len(leaves) != tc.want {
				t.Fatalf("descriptor leaves = %+v, ok=%t", leaves, ok)
			}
			if err := verifyNestedConsumedParamBindingsV2(take, descriptors); err != nil {
				t.Fatal(err)
			}
			wrong := take
			wrong.ReleaseBindings = append([]releasecontract.ReleaseBindingV1(nil), take.ReleaseBindings...)
			wrong.ReleaseBindings[0].ValueID = "param:value.value.wrong.0"
			if err := verifyNestedConsumedParamBindingsV2(wrong, descriptors); err == nil {
				t.Fatal("wrong arm inherited entry authority")
			}
			wrong.ReleaseBindings = append(
				[]releasecontract.ReleaseBindingV1(nil),
				take.ReleaseBindings[1:]...)
			if err := verifyNestedConsumedParamBindingsV2(wrong, descriptors); err == nil {
				t.Fatal("missing possible leaf was accepted")
			}
			changed := make(map[string]releasecontract.ReleaseDescriptorV1, len(descriptors))
			for id, descriptor := range descriptors {
				changed[id] = descriptor
			}
			outer := changed[root]
			outer.Children = append([]releasecontract.ReleaseChildV1(nil), outer.Children...)
			outer.Children[0].Guards = append(
				[]releasecontract.ReleaseGuardV1(nil),
				outer.Children[0].Guards...)
			outer.Children[0].Guards[0].ValuePath = "tag"
			changed[root] = outer
			if _, ok := nestedConsumedParamDescriptorLeavesV2(root, changed); ok {
				t.Fatal("optional guard changed without refusal")
			}
			changed[root] = descriptors[root]
			enumID := outer.Children[0].DescriptorID
			enum := changed[enumID]
			enum.Children = append([]releasecontract.ReleaseChildV1(nil), enum.Children...)
			enum.Children[0].Guards = append(
				[]releasecontract.ReleaseGuardV1(nil),
				enum.Children[0].Guards...)
			enum.Children[0].Guards[0].ExpectedOrdinal = nil
			changed[enumID] = enum
			if _, ok := nestedConsumedParamDescriptorLeavesV2(root, changed); ok {
				t.Fatal("enum guard changed without refusal")
			}
		})
	}
}

func TestNestedConsumedParamDirectInactiveCallerV2(t *testing.T) {
	for _, tc := range []struct{ name, value string }{
		{"none", "none"},
		{"empty", "Inner.empty"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source := "enum Inner:\n    case empty\n    case held(island, []u8)\n" +
				"func take(value: consume Inner?) -> Int:\n    return 0\n" +
				"func main() -> Int\nuses alloc, islands, mem:\n    unsafe:\n" +
				"        let value: Inner? = " + tc.value + "\n" +
				"        return take(value)\n"
			file, err := frontend.ParseFile([]byte(source), tc.name+".tetra")
			if err != nil {
				t.Fatal(err)
			}
			world := &module.World{EntryModule: file.Module, Files: []*frontend.FileAST{file},
				ByModule: map[string]*frontend.FileAST{file.Module: file}}
			checked, err := semantics.CheckWorldOpt(world, semantics.CheckOptions{
				RequireMain: true, CanonicalAggregateReleaseV1: true,
			})
			if err != nil {
				t.Fatal(err)
			}
			prog, err := FromCheckedProgram(checked)
			if err != nil {
				t.Fatal(err)
			}
			if err := VerifyProgram(prog); err != nil {
				t.Fatal(err)
			}
			found := false
			for _, fn := range prog.Funcs {
				if fn.Name != "main" {
					continue
				}
				for _, op := range fn.Ops {
					if op.Kind == OpCall && op.CallTarget == "take" {
						if len(op.ReleaseUses) != 0 {
							t.Fatalf("inactive leaf consumed: %+v", op.ReleaseUses)
						}
						found = true
					}
				}
			}
			if !found {
				t.Fatal("no checked take call")
			}
		})
	}
}

func TestNestedConsumedParamOtherActiveArmV2(t *testing.T) {
	for _, cases := range []string{
		"    case left(island)\n    case right(island)\n",
		"    case right(island)\n    case left(island)\n",
	} {
		source := "enum Inner:\n" + cases +
			"func take(value: consume Inner?) -> Int:\n    return 0\n" +
			"func main() -> Int\nuses alloc, islands, mem:\n    unsafe:\n" +
			"        let value: Inner? = Inner.left(core.island_new(64))\n" +
			"        return take(value)\n"
		file, err := frontend.ParseFile([]byte(source), "other-arm.tetra")
		if err != nil {
			t.Fatal(err)
		}
		world := &module.World{EntryModule: file.Module, Files: []*frontend.FileAST{file},
			ByModule: map[string]*frontend.FileAST{file.Module: file}}
		checked, err := semantics.CheckWorldOpt(world, semantics.CheckOptions{
			RequireMain: true, CanonicalAggregateReleaseV1: true,
		})
		if err != nil {
			t.Fatal(err)
		}
		prog, err := FromCheckedProgram(checked)
		if err != nil {
			t.Fatal(err)
		}
		if err := VerifyProgram(prog); err != nil {
			t.Fatal(err)
		}
		found := false
		for _, fn := range prog.Funcs {
			if fn.Name != "main" {
				continue
			}
			for _, op := range fn.Ops {
				if op.Kind == OpCall && op.CallTarget == "take" {
					if len(op.ReleaseUses) != 1 || op.ReleaseUses[0].Role != ReleaseUseConsume {
						t.Fatalf("other arm was consumed: %+v", op.ReleaseUses)
					}
					found = true
				}
			}
		}
		if !found {
			t.Fatal("missing take call")
		}
	}
}

func TestNestedConsumedParamThrowingCallRetiresBothEdgesV2(t *testing.T) {
	const source = `enum Inner:
    case empty
    case held(island)
enum Failure:
    case bad
func take(value: consume Inner?, fail: Bool) -> Int throws Failure:
    if fail:
        throw Failure.bad
    return 7
func run(fail: Bool) -> Int throws Failure
uses alloc, islands, mem:
    unsafe:
        let value: Inner? = Inner.held(core.island_new(64))
        let result: Int = try take(value, fail)
        return result
func main() -> Int
uses alloc, islands, mem:
    let result: Int = catch run(false):
        case Failure.bad:
            0
    return result
`
	file, err := frontend.ParseFile([]byte(source), "nested-throw-consume.tetra")
	if err != nil {
		t.Fatal(err)
	}
	world := &module.World{EntryModule: file.Module, Files: []*frontend.FileAST{file},
		ByModule: map[string]*frontend.FileAST{file.Module: file}}
	checked, err := semantics.CheckWorldOpt(world, semantics.CheckOptions{
		RequireMain: true, CanonicalAggregateReleaseV1: true,
		ExplicitMemoryRuntimeV2: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	prog, err := FromCheckedProgram(checked)
	if err != nil {
		t.Fatal(err)
	}
	if err := VerifyProgram(prog); err != nil {
		t.Fatal(err)
	}
	found := false
	calleeEdges := map[string]bool{}
	for _, fn := range prog.Funcs {
		if fn.Name != "run" && fn.Name != "take" {
			continue
		}
		if fn.Name == "take" {
			for _, cleanup := range fn.CleanupPlan {
				if cleanup.OwnerPath != "value.value.held.0" ||
					cleanup.ReleaseBindingID == "" {
					continue
				}
				if len(cleanup.Source) >= 6 && cleanup.Source[:6] == "throw@" {
					calleeEdges["throw"] = true
				}
				if len(cleanup.Source) >= 7 && cleanup.Source[:7] == "return@" {
					calleeEdges["return"] = true
				}
			}
			continue
		}
		if len(fn.CleanupPlan) != 0 {
			t.Fatalf("caller retained owner after throwing consume: %+v", fn.CleanupPlan)
		}
		if fn.Name != "run" {
			continue
		}
		for _, op := range fn.Ops {
			if op.Kind == OpCall && op.CallTarget == "take" {
				if len(op.ReleaseUses) != 1 || op.ReleaseUses[0].Role != ReleaseUseConsume {
					t.Fatalf("throwing consume uses=%+v", op.ReleaseUses)
				}
				found = true
			}
		}
	}
	if !found {
		t.Fatal("missing direct throwing consume call")
	}
	if !calleeEdges["throw"] || !calleeEdges["return"] {
		t.Fatalf("callee does not close both transferred outcomes: %v", calleeEdges)
	}
}
