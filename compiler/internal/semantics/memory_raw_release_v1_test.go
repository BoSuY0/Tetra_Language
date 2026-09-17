package semantics

import (
	"reflect"
	"strings"
	"testing"

	"tetra_language/compiler/internal/releasecontract"
)

func TestMemoryRawReleaseV1BindsOpaqueOwnerCleanup(t *testing.T) {
	checked, err := checkMemoryRawSource(t, `
func release(value: consume raw.Allocation, mem: cap.mem) -> Int uses mem:
    unsafe:
        let result: raw.FreeResult = core.free_raw(value, mem)
    return 0

func worker() -> Int uses capability, mem:
    unsafe:
        let mem = core.cap_mem()
        let allocator = core.memrt_allocator(mem)
        drop(allocator)
    return 0

func main() -> Int:
    return 0
`)
	if err != nil {
		t.Fatal(err)
	}
	for typeName, action := range map[string]string{
		memoryRawAllocatorType:  MemoryRawAllocatorCleanupV1,
		memoryRawAllocationType: MemoryRawAllocationCleanupV1,
		memoryRawFreeResultType: MemoryRawFreeResultCleanupV1,
	} {
		derived, err := deriveMemoryRawReleaseV1(typeName)
		if err != nil {
			t.Fatal(err)
		}
		if derived.Root == nil || len(derived.Pool.Descriptors) != 1 {
			t.Fatalf("missing opaque descriptor for %s", typeName)
		}
		descriptor := derived.Pool.Descriptors[0]
		if descriptor.Action.Kind != releasecontract.ReleaseActionRuntimeBuiltin ||
			descriptor.Action.RuntimeActionID != action ||
			descriptor.OwnershipClass != releasecontract.ReleaseRuntimeOwned ||
			descriptor.Layout.Kind != releasecontract.ReleaseLayoutRuntime ||
			len(descriptor.Children) != 0 || len(descriptor.Guards) != 0 {
			t.Fatalf("wrong opaque cleanup descriptor: %+v", descriptor)
		}
		found := false
		for _, actual := range checked.ReleaseDescriptors {
			found = found || actual.ID == descriptor.ID
		}
		if !found {
			t.Fatalf("program omitted %s descriptor", typeName)
		}
	}
	for _, name := range []string{memoryRawAllocatorIntrinsic, memoryRawAllocateIntrinsic,
		memoryRawFreeIntrinsic} {
		if checked.FuncSigs[name].ReturnReleaseDescriptor == nil {
			t.Fatalf("raw producer %s has no cleanup root", name)
		}
	}
	for _, name := range []string{"release", memoryRawFreeIntrinsic} {
		if checked.FuncSigs[name].ParamReleaseDescriptors[0] == nil {
			t.Fatalf("raw consumer %s has no cleanup root", name)
		}
	}
	if checked.FuncSigs[memoryRawBorrowIntrinsic].ParamReleaseDescriptors[0] != nil {
		t.Fatal("raw borrow acquired cleanup authority")
	}
}

func TestMemoryRawReleaseV1PreludeAloneDoesNotChangePool(t *testing.T) {
	checked, err := checkMemoryRawSource(t, "func main() -> Int:\n    return 0\n")
	if err != nil {
		t.Fatal(err)
	}
	for _, descriptor := range checked.ReleaseDescriptors {
		if descriptor.Action.Kind == releasecontract.ReleaseActionRuntimeBuiltin {
			t.Fatalf("unused prelude added opaque cleanup: %+v", descriptor)
		}
	}
}

func TestMemoryRawReleaseV1RejectsChangedPreludeOrCleanupRoot(t *testing.T) {
	const source = `
func worker(value: consume raw.Allocation) -> Int:
    drop(value)
    return 0

func main() -> Int:
    return 0
`
	for name, change := range map[string]func(*CheckedProgram){
		"physical-layout": func(p *CheckedProgram) {
			p.Types[memoryRawAllocationType].MemoryRawPhysicalSlots--
		},
		"opaque-member": func(p *CheckedProgram) {
			p.Types[memoryRawAllocationType].Fields = []FieldInfo{{Name: "pointer", TypeName: "ptr"}}
		},
		"consumer-root": func(p *CheckedProgram) {
			sig := p.FuncSigs["worker"]
			sig.ParamReleaseDescriptors[0] = &releasecontract.ReleaseDescriptorRefV1{
				Kind: releasecontract.DescriptorRefConcrete, DescriptorID: "untrusted",
			}
			p.FuncSigs["worker"] = sig
		},
		"producer-root": func(p *CheckedProgram) {
			sig := p.FuncSigs[memoryRawAllocateIntrinsic]
			sig.ReturnReleaseDescriptor = &releasecontract.ReleaseDescriptorRefV1{
				Kind: releasecontract.DescriptorRefConcrete, DescriptorID: "untrusted",
			}
			p.FuncSigs[memoryRawAllocateIntrinsic] = sig
		},
	} {
		t.Run(name, func(t *testing.T) {
			checked, err := checkMemoryRawSource(t, source)
			if err != nil {
				t.Fatal(err)
			}
			before := append([]releasecontract.ReleaseDescriptorV1(nil), checked.ReleaseDescriptors...)
			if err := populateMemoryRawReleaseContractsV1(checked); err != nil {
				t.Fatalf("canonical repeated derivation: %v", err)
			}
			if !reflect.DeepEqual(before, checked.ReleaseDescriptors) {
				t.Fatal("repeated derivation changed the descriptor pool")
			}
			change(checked)
			if err := populateMemoryRawReleaseContractsV1(checked); err == nil ||
				!strings.Contains(err.Error(), "semantics: raw") {
				t.Fatalf("accepted forged raw cleanup contract: %v", err)
			}
		})
	}
}
