package memory_test

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/actorsrt"
	"tetra_language/compiler/internal/backend/linux_x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/lower"
	"tetra_language/compiler/internal/lower/tasks"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/runtimeabi"
	"tetra_language/compiler/internal/semantics"
)

func TestTaskOwnedEntryABIAndPhysicalLoweringV2(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name   string
		handle runtimeabi.TaskOwnedHandleV2
		valid  bool
	}{
		{"full_generation", runtimeabi.TaskOwnedHandleV2{Slot: 1, Generation: 0x100000002}, true},
		{"legacy_ref_is_not_handle", runtimeabi.TaskOwnedHandleV2{Slot: 1<<16 | 3}, false},
		{"zero_generation", runtimeabi.TaskOwnedHandleV2{Slot: 1}, false},
		{"zero_slot", runtimeabi.TaskOwnedHandleV2{Generation: 1}, false},
		{"full_slot_must_not_truncate",
			runtimeabi.TaskOwnedHandleV2{Slot: 1<<32 | 1, Generation: 2}, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			if err := test.handle.Validate(); (err == nil) != test.valid {
				t.Fatalf("handle validation: %v", err)
			}
		})
	}
	abi, err := runtimeabi.BuildTaskOwnedEntryABIV2("[]u8")
	if err != nil || runtimeabi.ValidateTaskOwnedEntryABIV2(abi) != nil ||
		abi.ParamWords != 4 || abi.ResultWords != 3 || abi.EnvelopeBytes != 136 ||
		abi.EntryDigest == abi.ResultDescriptorDigest || abi.EntryDigest == abi.TransferPlanDigest {
		t.Fatalf("entry ABI=%+v error=%v", abi, err)
	}
	for _, test := range []struct {
		name   string
		mutate func(*runtimeabi.TaskOwnedEntryABIV2)
	}{
		{"token_word", func(a *runtimeabi.TaskOwnedEntryABIV2) { a.ResultWords = 2 }},
		{"result_identity", func(a *runtimeabi.TaskOwnedEntryABIV2) {
			a.ResultDescriptorDigest = a.EntryDigest
		}},
		{"transfer_identity", func(a *runtimeabi.TaskOwnedEntryABIV2) {
			a.TransferPlanDigest = a.EntryDigest
		}},
		{"generation_word", func(a *runtimeabi.TaskOwnedEntryABIV2) { a.ParamWords = 3 }},
	} {
		t.Run(test.name, func(t *testing.T) {
			changed := abi
			test.mutate(&changed)
			if runtimeabi.ValidateTaskOwnedEntryABIV2(changed) == nil {
				t.Fatal("changed entry ABI accepted")
			}
		})
	}
	types := map[string]*semantics.TypeInfo{}
	name, handle, err := semantics.EnsureTaskOwnedHandleTypeV2("[]u8", types, true)
	if err != nil || !semantics.IsTaskOwnedHandleTypeV2(name) || handle.SlotCount != 2 ||
		!handle.Affine || !handle.CompilerOwned || !handle.Opaque || handle.UserConstructible ||
		handle.UserAssignable || handle.ActorSendable || !handle.ScopeSubordinate ||
		handle.HiddenLifetimeParams != 1 {
		t.Fatalf("successor source type=%+v error=%v", handle, err)
	}
	handle.Affine = false
	if _, _, err := semantics.EnsureTaskOwnedHandleTypeV2("[]u8", types, true); err == nil {
		t.Fatal("copyable handle substitution accepted")
	}
	if _, _, err := semantics.EnsureTaskOwnedHandleTypeV2(
		"[]u8", map[string]*semantics.TypeInfo{}, false,
	); err == nil {
		t.Fatal("default lane constructed the successor handle")
	}
	source := `func worker() -> []u8 uses alloc, mem:
    return core.make_u8(64)
func main() -> Int:
    return 0
`
	file, err := frontend.ParseFile([]byte(source), "task-owned-entry-v2.tetra")
	if err != nil {
		t.Fatal(err)
	}
	world := &module.World{EntryModule: file.Module, Files: []*frontend.FileAST{file},
		ByModule: map[string]*frontend.FileAST{file.Module: file}}
	checked, err := semantics.CheckWorldOpt(world, semantics.CheckOptions{
		RequireMain: true, CanonicalAggregateReleaseV1: true, ExplicitMemoryRuntimeV2: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	plan, err := tasks.BuildOwnedEntryPlanV2(checked, "worker")
	if err != nil {
		t.Fatal(err)
	}
	fn, err := tasks.LowerOwnedEntryV2(checked, plan)
	if err != nil {
		t.Fatal(err)
	}
	if err := lower.VerifyFunc(fn); err != nil {
		t.Fatal(err)
	}
	if fn.ParamSlots != 4 || fn.ReturnSlots != 1 ||
		!fn.ExplicitMemoryRuntimeV2 || !fn.RequiresMemDomain {
		t.Fatalf("lowered entry has wrong physical carrier: %+v", fn)
	}
	var context, worker, publication int = -1, -1, -1
	for index, instruction := range fn.Instrs {
		if instruction.Kind != ir.IRCall {
			continue
		}
		switch instruction.Name {
		case runtimeabi.TaskOwnedContextV2Symbol:
			context = index
		case "worker":
			worker = index
			if instruction.ArgSlots != 2 || instruction.RetSlots != 3 ||
				!instruction.RequiresMemDomain || instruction.ReacquiresProcessRootMemoryBinding {
				t.Fatal("entry lost the Task pair or physical result token")
			}
		case runtimeabi.TaskOwnedPublishSliceV2Symbol:
			publication = index
		}
	}
	if context < 0 || worker <= context || publication <= worker {
		t.Fatal("entry publication order changed")
	}
	adapters, err := tasks.LowerOwnedCallerAdaptersV2(checked, plan)
	if err != nil {
		t.Fatal(err)
	}
	if len(adapters) != 3 {
		t.Fatal("missing successor caller adapter")
	}
	for _, adapter := range adapters {
		if err := lower.VerifyFunc(adapter); err != nil {
			t.Fatal(err)
		}
		for _, instruction := range adapter.Instrs {
			if instruction.Kind == ir.IRCall && (instruction.ReacquiresProcessRootMemoryBinding ||
				!instruction.RequiresMemDomain) {
				t.Fatal("caller adapter replaced its exact owner pair")
			}
		}
	}
	if _, err := linux_x64.CodegenObjectLinuxX64(append([]ir.IRFunc{fn}, adapters...)); err != nil {
		t.Fatal(err)
	}
	for i := range checked.Funcs {
		checked.Funcs[i].ExplicitMemoryRuntimeV2 = false
	}
	if plan.Verify(checked) == nil {
		t.Fatal("plan replay admitted the default lane")
	}
}

func TestTaskOwnedResultSourceAdmissionStaysClosedV2(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name, worker, wantDefault, wantV2 string
	}{
		{"slice", `func worker() -> []u8 throws E uses alloc, mem:
    return core.make_u8(64)
`, "target must have shape", "full-generation successor entry and authenticated owner scheduler"},
		{"other_slice", `func worker() -> []i32 throws E uses alloc, mem:
    return core.make_i32(64)
`, "target must have shape", "supports only owned []u8"},
		{"borrowed_string", `func worker() -> str throws E:
    return "bytes"
`, "target must have shape", "supports only owned []u8"},
		{"L8a_scalar_allocation", `func worker() -> Int throws E uses alloc, mem:
    let value: []u8 = core.make_u8(64)
    drop(value)
    return 0
`, "uses effect 'alloc'", "uses effect 'alloc'"},
	} {
		for _, explicit := range []bool{false, true} {
			lane := "default"
			want := test.wantDefault
			if explicit {
				lane, want = "explicit_v2", test.wantV2
			}
			t.Run(test.name+"/"+lane, func(t *testing.T) {
				source := `enum E:
    case failed
` + test.worker + `func main() -> Int uses alloc, mem, runtime:
    let task = core.task_spawn_i32_typed<E>("worker")
    return catch core.task_join_i32_typed<E>(task):
    case E.failed:
        1
`
				file, err := frontend.ParseFile([]byte(source), "task-owned-result-v2.tetra")
				if err != nil {
					t.Fatal(err)
				}
				world := &module.World{EntryModule: file.Module, Files: []*frontend.FileAST{file},
					ByModule: map[string]*frontend.FileAST{file.Module: file}}
				_, err = semantics.CheckWorldOpt(world, semantics.CheckOptions{
					RequireMain: true, CanonicalAggregateReleaseV1: true, ExplicitMemoryRuntimeV2: explicit,
				})
				if err == nil || !strings.Contains(err.Error(), want) {
					t.Fatalf("check=%v, want %q", err, want)
				}
			})
		}
	}
}

func TestTaskOwnedSuccessorSourceBoundaryV2(t *testing.T) {
	t.Parallel()
	for _, operation := range []string{
		"task_spawn_owned_v2", "task_join_owned_v2", "task_drop_owned_v2",
	} {
		for _, result := range []string{"[]u8", "String"} {
			for _, explicit := range []bool{false, true} {
				lane := "default"
				want := "unknown function"
				if explicit {
					lane, want = "explicit_v2",
						"constructor-authenticated owner scheduler and successor entry permit"
					if result != "[]u8" {
						want = "requires the owned []u8 result parameter"
					}
				}
				t.Run(operation+"/"+result+"/"+lane, func(t *testing.T) {
					source := "func main() -> Int uses runtime, alloc, mem:\n" +
						"    let value: Int = core." + operation + "<" + result +
						">(1)\n    return 0\n"
					file, err := frontend.ParseFile([]byte(source), "task-owned-boundary-v2.tetra")
					if err != nil {
						t.Fatal(err)
					}
					world := &module.World{EntryModule: file.Module, Files: []*frontend.FileAST{file},
						ByModule: map[string]*frontend.FileAST{file.Module: file}}
					_, err = semantics.CheckWorldOpt(world, semantics.CheckOptions{RequireMain: true,
						CanonicalAggregateReleaseV1: true, ExplicitMemoryRuntimeV2: explicit})
					if err == nil || !strings.Contains(err.Error(), want) {
						t.Fatalf("check=%v, want %q", err, want)
					}
					if explicit && result == "[]u8" {
						for _, proof := range []string{
							"result-parameterized protected P68 source leaf",
							"authenticated WorkerLocal owner construction",
							"native terminal join",
							"final-image permit",
						} {
							if !strings.Contains(err.Error(), proof) {
								t.Fatalf("source refusal omits missing proof %q: %v", proof, err)
							}
						}
					}
				})
			}
		}
	}
}

func TestTaskOwnedResultPlanV2(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name, result, ownership string
		explicit                bool
		want                    string
	}{
		{"slice", "[]u8", "owned", true, ""},
		{"implicit_slice_ownership", "[]u8", "", true, ""},
		{"default_gate", "[]u8", "owned", false, "requires explicit"},
		{"borrow", "[]u8", "borrow", true, "borrowed result"},
		{"String", "String", "owned", true, "supports only owned []u8"},
		{"aggregate", "Pair", "owned", true, "supports only owned []u8"},
		{"nested", "[][]u8", "owned", true, "supports only owned []u8"},
		{"other_element", "[]i32", "owned", true, "supports only owned []u8"},
	} {
		t.Run(test.name, func(t *testing.T) {
			plan, err := tasks.PlanOwnedResultV2(test.result, test.ownership, test.explicit)
			if test.want != "" {
				if err == nil || !strings.Contains(err.Error(), test.want) {
					t.Fatalf("plan error=%v", err)
				}
				return
			}
			if err != nil || plan.LogicalWords != 2 || plan.PhysicalWords != 3 ||
				plan.TransferEntries != 1 || plan.ResultBytes != 24 || plan.EnvelopeBytes != 136 ||
				plan.PointerWord != 0 || plan.LengthWord != 1 || plan.TokenWord != 2 {
				t.Fatalf("plan=%+v error=%v", plan, err)
			}
		})
	}
	for _, test := range []struct {
		entries, bytes uint64
		ok             bool
	}{
		{0, 0, true}, {256, 8388608, true}, {257, 0, false}, {0, 8388609, false},
		{^uint64(0), ^uint64(0), false},
	} {
		_, err := runtimeabi.TaskResultEnvelopeBytesV2(test.entries, test.bytes)
		if (err == nil) != test.ok {
			t.Fatalf("envelope %d/%d: %v", test.entries, test.bytes, err)
		}
	}
}

func TestTaskOwnedResultComponentV2RemainsUnselectedAndExact(t *testing.T) {
	t.Parallel()
	component, err := actorsrt.BuildTaskResultTransportComponentV2()
	if err != nil {
		t.Fatal(err)
	}
	if err := actorsrt.ValidateTaskResultTransportComponentV2(component); err != nil {
		t.Fatal(err)
	}
	wire, err := tobj.MarshalObject(component)
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name   string
		mutate func(*tobj.Object)
	}{
		{"code", func(o *tobj.Object) { o.Code[len(o.Code)-1] ^= 1 }},
		{"data", func(o *tobj.Object) { o.Data[0] = 1 }},
		{"symbol", func(o *tobj.Object) { o.Symbols[0].Offset++ }},
		{"relocation", func(o *tobj.Object) { o.Relocs[0].At++ }},
	} {
		t.Run(test.name, func(t *testing.T) {
			object, err := tobj.ParseObject(wire)
			if err != nil {
				t.Fatal(err)
			}
			test.mutate(object)
			if actorsrt.ValidateTaskResultTransportComponentV2(object) == nil {
				t.Fatal("mutated component accepted")
			}
		})
	}
	ordinary, err := actorsrt.BuildLinuxX64([]string{"main"})
	if err != nil {
		t.Fatal(err)
	}
	for _, symbol := range ordinary.Symbols {
		if symbol.Name == runtimeabi.TaskResultBeginV2Symbol ||
			symbol.Name == runtimeabi.TaskSpawnOwnerSizedV2Symbol {
			t.Fatalf("ordinary Actor runtime selected an unproved successor symbol %q", symbol.Name)
		}
	}
}
