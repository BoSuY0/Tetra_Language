package plir

import (
	"strings"
	"testing"
)

func TestIslandStructFieldBirthV2(t *testing.T) {
	program := dataflowBlockLocalProgram(t, `
struct OwnerBox:
    owner: island

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let box: OwnerBox = OwnerBox(owner: core.island_new(64))
        drop(box.owner)
        return 0
`, true)
	fn := findPLIRFunction(t, program, "main")
	if fn.ReleaseUnsupported != nil || len(fn.ReleaseBindings) != 1 {
		t.Fatalf("inline Island field needs one binding: unsupported=%+v bindings=%+v ops=%+v",
			fn.ReleaseUnsupported, fn.ReleaseBindings, fn.Ops)
	}
	if fn.ReleaseBindings[0].ValueID != "local:box.owner" {
		t.Fatalf("birth path = %q", fn.ReleaseBindings[0].ValueID)
	}
	if err := VerifyProgram(program); err != nil {
		t.Fatal(err)
	}
}

func TestIslandLocalAliasRetainsOneReleaseClaimV2(t *testing.T) {
	program := dataflowBlockLocalProgram(t, `
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let owner: island = core.island_new(64)
        let alias: island = owner
        let second: island = alias
        drop(second)
        return 0
`, true)
	fn := findPLIRFunction(t, program, "main")
	if fn.ReleaseUnsupported != nil || len(fn.ReleaseBindings) != 1 {
		t.Fatalf("local aliases need one owner: unsupported=%+v bindings=%+v",
			fn.ReleaseUnsupported, fn.ReleaseBindings)
	}
	if fn.ReleaseBindings[0].ValueID != "local:owner" {
		t.Fatalf("alias replaced original owner: %+v", fn.ReleaseBindings[0])
	}
	if err := VerifyProgram(program); err != nil {
		t.Fatal(err)
	}
	for i := range fn.Ops {
		if fn.Ops[i].Kind == OpReturn {
			fn.Ops[i].Inputs = []string{"alias"}
		}
	}
	if err := verifyCanonicalReleaseLifecycleV1(fn); err == nil ||
		!strings.Contains(err.Error(), "is used after release") {
		t.Fatalf("stale local alias = %v", err)
	}
}

func TestIslandReleaseDataflowV2(t *testing.T) {
	for _, test := range []struct {
		name   string
		mutate func(*Function)
		want   string
	}{
		{name: "valid"},
		{name: "stale-slice", want: "is used after release", mutate: func(fn *Function) {
			for i := range fn.Ops {
				if fn.Ops[i].Kind == OpReturn {
					fn.Ops[i].Inputs = []string{"bytes.len"}
				}
			}
		}},
		{name: "non-island-allocation", want: "is taken by alloc_intent", mutate: func(fn *Function) {
			for i := range fn.Values {
				if fn.Values[i].Alloc != nil {
					fn.Values[i].Alloc.Builtin = "core.make_u8"
				}
			}
		}},
		{name: "owner-as-length", want: "is taken by alloc_intent", mutate: func(fn *Function) {
			for i := range fn.Ops {
				if fn.Ops[i].Kind == OpAllocIntent {
					fn.Ops[i].Inputs[1] = fn.Ops[i].Inputs[0]
				}
			}
		}},
		{name: "missing-drop", want: "is not released on every path", mutate: func(fn *Function) {
			for i := range fn.Ops {
				if fn.Ops[i].Kind == OpRelease {
					fn.Ops[i].ReleaseUses = nil
					fn.Ops[i].Inputs = nil
				}
			}
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			program := dataflowBlockLocalProgram(t, `
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let owner: island = core.island_new(64)
        let bytes: []u8 = core.island_make_u8(owner, 1)
        let result: Int = bytes[0]
        drop(owner)
        if result == 0:
            return 0
        return 1
`, true)
			if err := VerifyProgram(program); err != nil {
				t.Fatal(err)
			}
			fn := findPLIRFunction(t, program, "main")
			if fn.ReleaseUnsupported != nil || len(fn.ReleaseBindings) != 1 {
				t.Fatal("Island fixture has no canonical release proof")
			}
			if test.mutate != nil {
				test.mutate(&fn)
			}
			err := verifyCanonicalReleaseLifecycleV1(fn)
			if test.want == "" {
				if err != nil {
					t.Fatal(err)
				}
			} else if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("Island dataflow = %v, want %q", err, test.want)
			}
		})
	}
}
