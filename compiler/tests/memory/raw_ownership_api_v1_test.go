package memory_test

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	compiler "tetra_language/compiler"
	"tetra_language/compiler/internal/allocplan"
	"tetra_language/compiler/internal/cache"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/linker/linkcore"
	"tetra_language/compiler/internal/lower"
	"tetra_language/compiler/internal/memorypipeline"
	"tetra_language/compiler/internal/physicalabi"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/runtimeabi"
	"tetra_language/compiler/internal/semantics"
	"tetra_language/compiler/internal/t4iface"
	"tetra_language/compiler/internal/testkit"
)

const (
	memorySourceDigestV1   = "adf9b83af6b75c1a95b54953e240f183afe16aef8f4c1f88d99a442f495b3634"
	memoryPhysicalDigestV1 = "ff8383db607e7469528706d73eff60f491ed13ad5f8a55cae3f9cdbb10ecb867"
	memoryCallABIDigestV3  = "a3528d2dd68563f9976dc4e3c297a1fda5a92e360363bf220c5e1ba337877064"
)

func TestRawOwnershipFrozenTypesAndPublicBuiltins(t *testing.T) {
	t.Parallel()
	if err := semantics.ValidateMemoryLanguageSourceAPIContractV1(); err != nil {
		t.Fatalf("source API contract: %v", err)
	}
	physical := physicalabi.FrozenMemoryLanguagePhysicalContractV1()
	if err := physicalabi.ValidateMemoryLanguagePhysicalContractV1(physical); err != nil {
		t.Fatalf("physical ABI contract: %v", err)
	}
	if physical.Schema != "tetra.memory.language.physical-abi.v1" ||
		physical.Digest != memoryPhysicalDigestV1 ||
		physical.SourceAPIDigest != memorySourceDigestV1 ||
		len(physical.Layouts) != 4 {
		t.Fatalf("physical ABI identity = %#v", physical)
	}
	for index, want := range []struct {
		name      string
		size      int
		alignment int
	}{
		{"raw.Allocator", 16, 8},
		{"raw.Layout", 16, 8},
		{"MemoryRawAllocationV1", 40, 8},
		{"raw.FreeResult", 48, 8},
	} {
		got := physical.Layouts[index]
		if got.Name != want.name || got.Size != want.size || got.Alignment != want.alignment {
			t.Fatalf("physical layout %d = %#v, want %#v", index, got, want)
		}
	}

	checked := checkMemoryProgram(t, `
func main() -> Int:
    return 0
`)

	assertRawType := func(name string, slots int, kind semantics.TypeKind) *semantics.TypeInfo {
		t.Helper()
		info := checked.Types[name]
		if info == nil {
			t.Fatalf("missing compiler-owned Memory type %q", name)
		}
		if info.Kind != kind || info.SlotCount != slots || !info.Public ||
			!info.CompilerOwned {
			t.Fatalf("%s = %#v", name, info)
		}
		return info
	}

	layout := assertRawType("raw.Layout", 2, semantics.TypeStruct)
	if layout.Repr != "C" || len(layout.Fields) != 2 ||
		layout.Fields[0].Name != "bytes" || layout.Fields[0].TypeName != "i32" ||
		layout.Fields[0].Offset != 0 || layout.Fields[1].Name != "alignment" ||
		layout.Fields[1].TypeName != "i32" || layout.Fields[1].Offset != 1 {
		t.Fatalf("raw.Layout layout = %#v", layout)
	}
	allocator := assertRawType("raw.Allocator", 2, semantics.TypeOpaque)
	if !allocator.RuntimeOwned || !allocator.Affine || allocator.ActorSendable ||
		allocator.UserConstructible || allocator.UserAssignable || !allocator.Opaque {
		t.Fatalf("raw.Allocator ownership = %#v", allocator)
	}
	allocation := assertRawType("raw.Allocation", 5, semantics.TypeOpaque)
	if !allocation.RuntimeOwned || !allocation.Affine || allocation.ActorSendable ||
		allocation.UserConstructible || allocation.UserAssignable || !allocation.Opaque {
		t.Fatalf("raw.Allocation ownership = %#v", allocation)
	}
	allocateError := assertRawType("raw.AllocateError", 2, semantics.TypeEnum)
	if allocateError.CaseMap["invalid_layout"].Ordinal != 0 ||
		allocateError.CaseMap["resource_exhausted"].Ordinal != 1 ||
		allocateError.CaseMap["os_error"].Ordinal != 2 ||
		len(allocateError.CaseMap["os_error"].PayloadTypes) != 1 ||
		allocateError.CaseMap["os_error"].PayloadTypes[0] != "i32" {
		t.Fatalf("raw.AllocateError = %#v", allocateError)
	}
	freeError := assertRawType("raw.FreeError", 1, semantics.TypeEnum)
	if freeError.CaseMap["capability_denied"].Ordinal != 0 {
		t.Fatalf("raw.FreeError = %#v", freeError)
	}
	freeResult := assertRawType("raw.FreeResult", 6, semantics.TypeEnum)
	if !freeResult.OwnerReturnSum || freeResult.CaseMap["freed"].Ordinal != 0 ||
		freeResult.CaseMap["rejected"].Ordinal != 1 ||
		strings.Join(freeResult.CaseMap["rejected"].PayloadTypes, ",") !=
			"raw.Allocation,raw.FreeError" {
		t.Fatalf("raw.FreeResult = %#v", freeResult)
	}

	manifest, err := semantics.DescribeBuiltins()
	if err != nil {
		t.Fatalf("DescribeBuiltins: %v", err)
	}
	byName := make(map[string]semantics.BuiltinManifest, len(manifest))
	for _, entry := range manifest {
		byName[entry.Name] = entry
		if entry.Name == "core.alloc_bytes" || contains(entry.Aliases, "alloc_bytes") {
			t.Fatalf("safe bare-pointer allocator leaked into public manifest: %#v", entry)
		}
	}
	for name, want := range map[string]struct {
		params  string
		result  string
		effects string
	}{
		"core.memrt_allocator": {"cap.mem", "raw.Allocator", "mem"},
		"core.allocate_raw":    {"raw.Layout,raw.Allocator,cap.mem", "raw.Allocation", "mem"},
		"core.borrow_raw":      {"raw.Allocation", "ptr", ""},
		"core.free_raw":        {"raw.Allocation,cap.mem", "raw.FreeResult", "mem"},
	} {
		entry, ok := byName[name]
		if !ok {
			t.Fatalf("public Memory builtin %q is missing", name)
		}
		if strings.Join(entry.ParamTypes, ",") != want.params ||
			entry.ReturnType != want.result || strings.Join(entry.Effects, ",") != want.effects ||
			entry.UnsafePolicy != "always" || len(entry.Aliases) != 0 {
			t.Fatalf("%s manifest = %#v", name, entry)
		}
	}
}

func TestRawOwnershipCoreMemoryModuleUsesFrozenBorrowProjection(t *testing.T) {
	t.Parallel()
	_, thisFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller did not resolve the test path")
	}
	root := filepath.Clean(filepath.Join(filepath.Dir(thisFile), "..", "..", ".."))
	path := filepath.Join(root, "lib", "core", "memory", "memory.tetra")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile(%s): %v", path, err)
	}
	if strings.Contains(string(raw), "core.alloc_bytes") {
		t.Fatal("core memory module still exposes the removed bare-pointer allocator")
	}
	file, err := compiler.ParseFile(raw, path)
	if err != nil {
		t.Fatalf("ParseFile(core memory): %v", err)
	}
	checked, err := compiler.CheckWorldOpt(&compiler.World{
		EntryModule: file.Module,
		Files:       []*compiler.FileAST{file},
		ByModule:    map[string]*compiler.FileAST{file.Module: file},
	}, compiler.CheckOptions{RequireMain: false})
	if err != nil {
		t.Fatalf("CheckWorldOpt(core memory): %v", err)
	}
	for name, params := range map[string]string{
		"lib.core.memory.memset_raw_u8": "raw.Allocation,u8,i32,cap.mem",
		"lib.core.memory.memcpy_raw_u8": "raw.Allocation,raw.Allocation,i32,cap.mem",
	} {
		sig, ok := checked.FuncSigs[name]
		if !ok || strings.Join(sig.ParamTypes, ",") != params ||
			!contains(sig.Effects, "mem") {
			t.Fatalf("%s semantic contract = %#v", name, sig)
		}
	}
}

func TestRawAllocatorRequiresUnsafeAndRejectsForbiddenStorage(t *testing.T) {
	t.Parallel()
	testkit.RequireCheckErrorContains(t, `
func bad(mem: cap.mem) -> raw.Allocator
uses mem:
    return core.memrt_allocator(mem)

func main() -> Int:
    return 0
`, "'core.memrt_allocator' is only allowed in unsafe blocks")

	testkit.RequireCheckErrorContains(t, `
func bad(mem: cap.mem) -> Int
uses mem:
    unsafe:
        let allocator: raw.Allocator = core.memrt_allocator(mem)
        let callback: ptr = fn(value: Int) -> Int:
            let captured: raw.Allocator = allocator
            drop(captured)
            return value
        return callback(1)

func main() -> Int:
    return 0
`, "closure capture 'allocator' has unsupported type 'raw.Allocator'")

	testkit.RequireCheckErrorContains(t, `
@export("take_raw_allocation")
func take_raw(allocation: raw.Allocation) -> Int:
    return 0

func main() -> Int:
    return 0
`, "cannot expose opaque")

	testkit.RequireCheckErrorContains(t, `
func same(left: borrow raw.Allocation, right: borrow raw.Allocation) -> Bool:
    return left == right

func main() -> Int:
    return 0
`, "cannot compare 'raw.Allocation' and 'raw.Allocation'")

	for name, source := range map[string]string{
		"struct field": `
struct Box:
    allocation: raw.Allocation

func main() -> Int:
    return 0
`,
		"enum payload": `
enum Box:
    case allocation(raw.Allocation)

func main() -> Int:
    return 0
`,
		"optional wrapper": `
func bad(value: raw.Allocation?) -> Int:
    return 0

func main() -> Int:
    return 0
`,
	} {
		t.Run(name, func(t *testing.T) {
			testkit.RequireCheckErrorContains(
				t,
				source,
				"raw Memory owner 'raw.Allocation' cannot be",
			)
		})
	}
}

func TestRawOwnershipRejectsGlobalActorAsyncAndTaskStorage(t *testing.T) {
	t.Parallel()
	for name, fixture := range map[string]struct {
		source string
		want   string
	}{
		"global": {
			source: `
var stored: raw.Allocation = 0

func main() -> Int:
    return 0
`,
			want: "global 'stored' has unsupported type 'raw.Allocation'",
		},
		"actor state": {
			source: `
actor Worker:
    val stored: raw.Allocation = 0
    func run() -> Int:
        return 0

func main() -> Int:
    return 0
`,
			want: "actor state field 'stored' type 'raw.Allocation' is not supported",
		},
		"async parameter": {
			source: `
async func bad(allocation: consume raw.Allocation) -> Int:
    drop(allocation)
    return 0

func main() -> Int:
    return 0
`,
			want: "raw Memory owner 'raw.Allocation' cannot be stored in async function 'bad'",
		},
		"async local": {
			source: `
async func bad(mem: cap.mem) -> Int
uses mem:
    unsafe:
        let allocator: raw.Allocator = core.memrt_allocator(mem)
        drop(allocator)
        return 0

func main() -> Int:
    return 0
`,
			want: "raw Memory owner 'raw.Allocator' cannot be stored in async function 'bad'",
		},
		"task payload": {
			source: `
enum TaskPayload:
    case allocation(raw.Allocation)

func main() -> Int:
    return 0
`,
			want: "raw Memory owner 'raw.Allocation' cannot be stored in source-defined enum payload 'allocation'",
		},
	} {
		t.Run(name, func(t *testing.T) {
			testkit.RequireFileCheckErrorContains(t, fixture.source, fixture.want)
		})
	}
}

func TestRawFreeResultCannotEscapeOrBeIgnored(t *testing.T) {
	t.Parallel()
	testkit.RequireCheckErrorContains(t, `
func release(allocation: consume raw.Allocation, mem: cap.mem) -> raw.FreeResult
uses mem:
    unsafe:
        return core.free_raw(allocation, mem)

func main() -> Int:
    return 0
`, "raw.FreeResult may only be handled in the direct core.free_raw call frame")

	testkit.RequireCheckErrorContains(t, `
func release(allocation: consume raw.Allocation, mem: cap.mem) -> Int
uses mem:
    unsafe:
        core.free_raw(allocation, mem)
        return 0

func main() -> Int:
    return 0
`, "raw.FreeResult rvalue requires a same-frame ownership target")

	testkit.RequireCheckErrorContains(t, `
func handoff(result: consume raw.FreeResult) -> Int:
    drop(result)
    return 0

func main() -> Int:
    return 0
`, "raw.FreeResult may only be handled in the direct core.free_raw call frame")

	testkit.RequireCheckErrorContains(t, `
func leak(allocation: consume raw.Allocation, mem: cap.mem) -> raw.Allocation
throws raw.AllocateError
uses mem:
    unsafe:
        let result: raw.FreeResult = core.free_raw(allocation, mem)
        match result:
        case raw.FreeResult.freed:
            throw raw.AllocateError.invalid_layout
        case raw.FreeResult.rejected(returned, error):
            return returned

func main() -> Int:
    return 0
`, "raw.FreeResult.rejected owner cannot escape or transfer from the core.free_raw call frame")

	testkit.RequireCheckErrorContains(t, `
func consume_owner(allocation: consume raw.Allocation) -> Int:
    drop(allocation)
    return 0

func release(allocation: consume raw.Allocation, mem: cap.mem) -> Int
uses mem:
    unsafe:
        let result: raw.FreeResult = core.free_raw(allocation, mem)
        match result:
        case raw.FreeResult.freed:
            return 0
        case raw.FreeResult.rejected(returned, error):
            return consume_owner(returned)

func main() -> Int:
    return 0
`, "raw.FreeResult.rejected owner cannot escape or transfer from the core.free_raw call frame")

	testkit.RequireCheckErrorContains(t, `
func release(allocation: consume raw.Allocation, mem: cap.mem) -> Int
uses mem:
    unsafe:
        let result: raw.FreeResult = core.free_raw(allocation, mem)
        match result:
        case raw.FreeResult.freed:
            return 0
        case raw.FreeResult.rejected(returned, error):
            let moved: raw.Allocation = returned
            drop(moved)
            return 1

func main() -> Int:
    return 0
`, "raw.FreeResult.rejected owner cannot escape or transfer from the core.free_raw call frame")

	testkit.RequireCheckErrorContains(t, `
func release(allocation: consume raw.Allocation, mem: cap.mem) -> Int
uses mem:
    unsafe:
        let result: raw.FreeResult = core.free_raw(allocation, mem)
        let moved: raw.FreeResult = result
        drop(moved)
        return 0

func main() -> Int:
    return 0
`, "raw.FreeResult cannot be transferred to another local")
}

func TestRawFreeResultDirectMatchKeepsRejectedOwnerInTheCallFrame(t *testing.T) {
	t.Parallel()
	checked := checkMemoryProgram(t, `
func release(allocation: consume raw.Allocation, mem: cap.mem) -> Int
uses mem:
    unsafe:
        let result: raw.FreeResult = core.free_raw(allocation, mem)
        match result:
        case raw.FreeResult.freed:
            return 0
        case raw.FreeResult.rejected(returned, error):
            drop(returned)
            return 1

func main() -> Int:
    return 0
`)
	if checked.FuncSigs["release"].ReturnType != "i32" {
		t.Fatalf("direct raw.FreeResult match signature = %#v", checked.FuncSigs["release"])
	}
	program, err := compiler.BuildPLIR(checked)
	if err != nil {
		t.Fatalf("BuildPLIR(direct raw.FreeResult match): %v", err)
	}
	if err := plir.VerifyProgram(program); err != nil {
		t.Fatalf("VerifyProgram(direct raw.FreeResult match): %v", err)
	}
	assertMatchCleanupAuthenticated := func(
		functionName string,
		program *plir.Program,
		wantImplicitReturnedCleanup bool,
	) {
		t.Helper()
		for index := range program.Funcs {
			function := &program.Funcs[index]
			if function.Name != functionName {
				continue
			}
			if function.ReleaseUnsupported != nil || len(function.ReleaseBindings) == 0 {
				t.Fatalf(
					"%s raw release lifecycle is not authenticated: %#v",
					functionName,
					function,
				)
			}
			authorityMarker := false
			matchMarker := false
			rejectedDropUse := false
			for _, op := range function.Ops {
				switch op.Note {
				case "memory.raw.release-lifecycle-authority.v1":
					authorityMarker = true
				case "memory.raw.free-result.same-frame-match.v1":
					matchMarker = true
				}
				for _, use := range op.ReleaseUses {
					if use.Role == "drop" &&
						slices.Contains(use.GuardIDs, "raw.FreeResult.rejected") {
						rejectedDropUse = true
					}
				}
			}
			if !authorityMarker || !matchMarker {
				t.Fatalf("%s lacks exact raw release markers: %#v", functionName, function.Ops)
			}
			if wantImplicitReturnedCleanup {
				returnedCleanup := 0
				for _, action := range function.CleanupPlan {
					if action.OwnerPath == "returned" && action.ReleaseBindingID != "" &&
						action.ReleaseDescriptorID != "" {
						returnedCleanup++
					}
				}
				if returnedCleanup != 1 || function.CleanupDigest == "" {
					t.Fatalf(
						"%s implicit owner-return cleanup = %#v",
						functionName,
						function.CleanupPlan,
					)
				}
			} else if len(function.CleanupPlan) != 0 || function.CleanupDigest != "" ||
				!rejectedDropUse {
				t.Fatalf("%s explicit rejected-owner release = %#v", functionName, function)
			}
			return
		}
		t.Fatalf("missing PLIR function %s", functionName)
	}
	assertMatchCleanupAuthenticated("release", program, false)

	checked = checkMemoryProgram(t, `
func retry(allocation: consume raw.Allocation, mem: cap.mem) -> Int
uses mem:
    unsafe:
        let first: raw.FreeResult = core.free_raw(allocation, mem)
        match first:
        case raw.FreeResult.freed:
            return 0
        case raw.FreeResult.rejected(returned, error):
            let pointer: ptr = core.borrow_raw(returned)
            let _: ptr = pointer
            let second: raw.FreeResult = core.free_raw(returned, mem)
            drop(second)
            return 1

func main() -> Int:
    return 0
`)
	if checked.FuncSigs["retry"].ReturnType != "i32" {
		t.Fatalf("same-frame raw.FreeResult retry signature = %#v", checked.FuncSigs["retry"])
	}

	checked = checkMemoryProgram(t, `
func implicit(allocation: consume raw.Allocation, mem: cap.mem) -> Int
uses mem:
    unsafe:
        let result: raw.FreeResult = core.free_raw(allocation, mem)
        match result:
        case raw.FreeResult.freed:
            return 0
        case raw.FreeResult.rejected(returned, error):
            return 1

func main() -> Int:
    return 0
`)
	program, err = compiler.BuildPLIR(checked)
	if err != nil {
		t.Fatalf("BuildPLIR(implicit rejected-owner cleanup): %v", err)
	}
	assertMatchCleanupAuthenticated("implicit", program, true)
}

func TestRawOwnersMoveExactlyOnceAcrossLocalsAndConsumeCalls(t *testing.T) {
	t.Parallel()
	for name, fixture := range map[string]struct {
		source string
		want   string
	}{
		"allocator local move": {source: `
func bad(mem: cap.mem) -> Int
uses mem:
    unsafe:
        let allocator: raw.Allocator = core.memrt_allocator(mem)
        let moved: raw.Allocator = allocator
        drop(allocator)
        drop(moved)
        return 0

func main() -> Int:
    return 0
`, want: "cannot use consumed value 'allocator'"},
		"allocation local move": {source: `
func bad(allocation: consume raw.Allocation) -> Int:
    let moved: raw.Allocation = allocation
    drop(allocation)
    drop(moved)
    return 0

func main() -> Int:
    return 0
`, want: "cannot use consumed value 'allocation'"},
		"free consumes allocation": {source: `
func bad(allocation: consume raw.Allocation, mem: cap.mem) -> Int
uses mem:
    unsafe:
        let result: raw.FreeResult = core.free_raw(allocation, mem)
        drop(allocation)
        drop(result)
        return 0

func main() -> Int:
    return 0
`, want: "cannot use consumed value 'allocation'"},
	} {
		t.Run(name, func(t *testing.T) {
			testkit.RequireCheckErrorContains(t, fixture.source, fixture.want)
		})
	}
}

func TestRawOwnershipRejectsInvalidLayoutBeforeLowering(t *testing.T) {
	t.Parallel()
	for name, layout := range map[string]string{
		"zero bytes":         "raw.Layout(bytes: 0, alignment: 8)",
		"negative bytes":     "raw.Layout(bytes: -1, alignment: 8)",
		"zero alignment":     "raw.Layout(bytes: 1, alignment: 0)",
		"non power of two":   "raw.Layout(bytes: 1, alignment: 3)",
		"alignment too wide": "raw.Layout(bytes: 1, alignment: 32)",
	} {
		t.Run(name, func(t *testing.T) {
			testkit.RequireCheckErrorContains(t, `
func allocate(mem: cap.mem) -> raw.Allocation throws raw.AllocateError
uses mem:
    unsafe:
        let allocator: raw.Allocator = core.memrt_allocator(mem)
        return try core.allocate_raw(`+layout+`, allocator, mem)

func main() -> Int:
    return 0
`, "invalid raw.Layout")
		})
	}
}

func TestRawOwnershipRejectsForeignAndInteriorPointerAdoptionBeforeLowering(
	t *testing.T,
) {
	t.Parallel()
	for name, source := range map[string]string{
		"foreign pointer assignment": `
func adopt(pointer: ptr) -> raw.Allocation:
    let allocation: raw.Allocation = pointer
    return allocation

func main() -> Int:
    return 0
`,
		"interior pointer return": `
func adopt(base: ptr, mem: cap.mem) -> raw.Allocation
uses mem:
    unsafe:
        return core.ptr_add(base, 1, mem)

func main() -> Int:
    return 0
`,
		"opaque constructor": `
func adopt(pointer: ptr) -> raw.Allocation:
    return raw.Allocation(pointer)

func main() -> Int:
    return 0
`,
	} {
		t.Run(name, func(t *testing.T) {
			testkit.RequireCheckErrorContains(t, source, "raw.Allocation")
		})
	}
}

func TestBorrowEscapeFromRawAllocationIsRejected(t *testing.T) {
	t.Parallel()
	testkit.RequireCheckErrorContains(t, `
func leak(allocation: borrow raw.Allocation) -> ptr:
    unsafe:
        return core.borrow_raw(allocation)

func main() -> Int:
    return 0
`, "cannot escape")

	testkit.RequireCheckErrorContains(t, `
func leak_offset(allocation: borrow raw.Allocation, mem: cap.mem) -> ptr
uses mem:
    unsafe:
        let base: ptr = core.borrow_raw(allocation)
        return core.ptr_add(base, 1, mem)

func main() -> Int:
    return 0
`, "cannot escape")

	testkit.RequireCheckErrorContains(t, `
func store_borrowed_pointer(
    allocation: borrow raw.Allocation,
    destination: ptr,
    mem: cap.mem
) -> Int
uses mem:
    unsafe:
        let base: ptr = core.borrow_raw(allocation)
        let _: ptr = core.store_ptr(destination, base, mem)
        return 0

func main() -> Int:
    return 0
`, "cannot be passed to non-borrow parameter 2 of 'core.store_ptr'")
}

func TestDropRawAllocationRejectsUseAfterDropAndDoubleDrop(t *testing.T) {
	t.Parallel()
	for name, tail := range map[string]string{
		"use after drop": `
    unsafe:
        let pointer: ptr = core.borrow_raw(allocation)
        let _: ptr = pointer
`,
		"double drop": `
    drop(allocation)
`,
	} {
		t.Run(name, func(t *testing.T) {
			testkit.RequireCheckErrorContains(t, `
func dispose(allocation: consume raw.Allocation) -> Int:
    drop(allocation)
`+tail+`
    return 0

func main() -> Int:
    return 0
`, "cannot use dropped resource 'allocation'")
		})
	}
}

func TestCallABIRawMemoryPLIRBindsV3AndReleaseDescriptor(t *testing.T) {
	t.Parallel()
	checked := checkMemoryProgram(t, `
func allocator(mem: cap.mem) -> raw.Allocator
uses mem:
    unsafe:
        return core.memrt_allocator(mem)

func allocate(layout: raw.Layout, allocator: borrow raw.Allocator, mem: cap.mem) -> raw.Allocation throws raw.AllocateError
uses mem:
    unsafe:
        return try core.allocate_raw(layout, allocator, mem)

func borrow(allocation: borrow raw.Allocation) -> Int:
    unsafe:
        let pointer: ptr = core.borrow_raw(allocation)
        let _: ptr = pointer
        return 0

func release(allocation: consume raw.Allocation, mem: cap.mem) -> Int
uses mem:
    unsafe:
        let result: raw.FreeResult = core.free_raw(allocation, mem)
        drop(result)
        return 0

func release_direct(allocation: consume raw.Allocation, mem: cap.mem) -> Int
uses mem:
    unsafe:
        drop(core.free_raw(allocation, mem))
        return 0

func main() -> Int:
    return 0
`)
	program, err := compiler.BuildPLIR(checked)
	if err != nil {
		t.Fatalf("BuildPLIR: %v", err)
	}
	if program.Schema != plir.PLIRSchemaV3 ||
		program.MemoryCallABI != memoryCallABIDigestV3 {
		t.Fatalf("PLIR Memory identity = %#v", program)
	}
	functions := make(map[string]*plir.Function, len(program.Funcs))
	for index := range program.Funcs {
		functions[program.Funcs[index].Name] = &program.Funcs[index]
	}
	function := functions["allocator"]
	if function == nil || function.Summary == nil ||
		!function.Summary.RequiresMemDomain ||
		function.Summary.MemoryCallABIContract != memoryCallABIDigestV3 ||
		function.Summary.LogicalCallABIDigest == "" ||
		function.Summary.ReturnReleaseDescriptor == nil ||
		len(function.ReleaseBindings) != 1 {
		t.Fatalf("allocator PLIR summary = %#v", function)
	}
	var call *plir.Operation
	for index := range function.Ops {
		if function.Ops[index].Kind == plir.OpCall &&
			function.Ops[index].CallTarget == "core.memrt_allocator" {
			call = &function.Ops[index]
			break
		}
	}
	if call == nil || !call.RequiresMemDomain ||
		call.MemoryCallABIContract != memoryCallABIDigestV3 ||
		call.LogicalCallABIDigest == "" ||
		!strings.Contains(call.Note, "no runtime call") {
		t.Fatalf("memrt_allocator PLIR call = %#v", call)
	}

	allocate := functions["allocate"]
	if allocate == nil {
		t.Fatal("missing allocate PLIR function")
	}
	guardCount := 0
	var allocateCall *plir.Operation
	for index := range allocate.Ops {
		op := &allocate.Ops[index]
		if op.Kind == plir.OpGuard && strings.Contains(op.Note, "raw.Layout") {
			guardCount++
		}
		if op.Kind == plir.OpCall && op.CallTarget == "core.allocate_raw" {
			allocateCall = op
		}
	}
	if guardCount != 3 || allocateCall == nil || !allocateCall.RequiresMemDomain ||
		!strings.Contains(allocateCall.Note, "sole writer") ||
		!strings.Contains(allocateCall.Note, "exact MemoryRuntimeV2 allocate status mapping") {
		t.Fatalf("allocate_raw PLIR guards=%d call=%#v", guardCount, allocateCall)
	}

	borrow := functions["borrow"]
	if borrow == nil {
		t.Fatal("missing borrow PLIR function")
	}
	var borrowCall *plir.Operation
	for index := range borrow.Ops {
		if borrow.Ops[index].Kind == plir.OpCall &&
			borrow.Ops[index].CallTarget == "core.borrow_raw" {
			borrowCall = &borrow.Ops[index]
			break
		}
	}
	if borrowCall == nil || borrowCall.RequiresMemDomain ||
		!strings.Contains(borrowCall.Note, "no runtime call") {
		t.Fatalf("borrow_raw PLIR call = %#v", borrowCall)
	}

	assertStraightLineRelease := func(functionName string) {
		t.Helper()
		release := functions[functionName]
		if release == nil {
			t.Fatalf("missing %s PLIR function", functionName)
		}
		var freeCall *plir.Operation
		for index := range release.Ops {
			if release.Ops[index].Kind == plir.OpCall &&
				release.Ops[index].CallTarget == "core.free_raw" {
				freeCall = &release.Ops[index]
				break
			}
		}
		if freeCall == nil || !freeCall.RequiresMemDomain ||
			!strings.Contains(freeCall.Note, "byte-identical owner") {
			t.Fatalf("%s free_raw PLIR call = %#v", functionName, freeCall)
		}
		if release.ReleaseUnsupported != nil || len(release.ReleaseBindings) != 2 ||
			len(release.CleanupPlan) != 0 {
			t.Fatalf("%s free_raw straight-line release lifecycle = %#v", functionName, release)
		}
		callRoles := map[plir.ReleaseUseRole]int{}
		for _, use := range freeCall.ReleaseUses {
			callRoles[use.Role]++
			if use.BindingID == "" || use.DescriptorID == "" {
				t.Fatalf("%s free_raw has unauthenticated release use: %#v", functionName, use)
			}
		}
		if callRoles[plir.ReleaseUseConsume] != 1 ||
			callRoles[plir.ReleaseUseProduce] != 1 {
			t.Fatalf("%s free_raw release roles = %#v, call=%#v", functionName, callRoles, freeCall)
		}
		dropUses := 0
		for _, op := range release.Ops {
			for _, use := range op.ReleaseUses {
				if use.Role == plir.ReleaseUseDrop {
					dropUses++
				}
			}
		}
		if dropUses != 1 {
			t.Fatalf(
				"%s raw.FreeResult drop uses = %d, release=%#v",
				functionName,
				dropUses,
				release,
			)
		}
	}
	assertStraightLineRelease("release")
	assertStraightLineRelease("release_direct")
}

func TestRawAllocationCleanupCoversSynchronousBranchExits(t *testing.T) {
	t.Parallel()
	checked := checkMemoryProgram(t, `
func branch(flag: Bool, mem: cap.mem) -> Int throws raw.AllocateError
uses mem:
    unsafe:
        let allocator: raw.Allocator = core.memrt_allocator(mem)
        let allocation: raw.Allocation = try core.allocate_raw(
            raw.Layout(bytes: 16, alignment: 16),
            allocator,
            mem
        )
        let pointer: ptr = core.borrow_raw(allocation)
        let _: Int = core.store_i32(pointer, 42, mem)
        if flag:
            return core.load_i32(pointer, mem)
        return 0

func main() -> Int:
    return 0
`)
	state, err := memorypipeline.Build(checked, memorypipeline.Options{
		Target:    "linux-x64",
		AllocPlan: allocplan.Options{},
	})
	if err != nil {
		t.Fatalf("Build memory pipeline: %v", err)
	}
	result, err := lower.LowerPlannedProgram(
		checked,
		state.Plan,
		lower.Options{Target: "linux-x64", CanonicalReleaseLowering: true},
	)
	if err != nil {
		t.Fatalf("LowerPlannedProgram(branch cleanup): %v", err)
	}
	var branch *ir.IRFunc
	for index := range result.Program.Funcs {
		if result.Program.Funcs[index].Name == "branch" {
			branch = &result.Program.Funcs[index]
			break
		}
	}
	if branch == nil {
		t.Fatal("missing lowered branch function")
	}
	drops := 0
	for _, instr := range branch.Instrs {
		if instr.Kind == ir.IRMemoryRawDropV1 {
			drops++
		}
	}
	if drops != 2 {
		t.Fatalf("branch raw cleanup drops = %d, want 2", drops)
	}
}

func TestRawAllocationCleanupAllowsIndependentDeferActions(t *testing.T) {
	t.Parallel()
	checked := checkMemoryProgram(t, `
func allocate_with_defer(mem: cap.mem) -> Int throws raw.AllocateError
uses io, mem:
    defer:
        print("cleanup")
    unsafe:
        let allocator: raw.Allocator = core.memrt_allocator(mem)
        let allocation: raw.Allocation = try core.allocate_raw(
            raw.Layout(bytes: 16, alignment: 16),
            allocator,
            mem
        )
        let pointer: ptr = core.borrow_raw(allocation)
        return core.load_i32(pointer, mem)

func main() -> Int:
    return 0
`)
	program, err := compiler.BuildPLIR(checked)
	if err != nil {
		t.Fatalf("BuildPLIR(raw allocation plus defer): %v", err)
	}
	for _, function := range program.Funcs {
		if function.Name != "allocate_with_defer" {
			continue
		}
		var deferActions, releaseActions int
		for _, action := range function.CleanupPlan {
			switch {
			case action.Kind == "defer" && action.ReleaseBindingID == "":
				deferActions++
			case action.ReleaseBindingID != "":
				releaseActions++
			}
		}
		if deferActions == 0 || releaseActions == 0 {
			t.Fatalf("raw allocation/defer cleanup plan = %#v", function.CleanupPlan)
		}
		return
	}
	t.Fatal("missing allocate_with_defer PLIR function")
}

func TestBorrowRawAllowsSynchronousMMIOOperands(t *testing.T) {
	t.Parallel()
	checkMemoryProgram(t, `
func use(allocation: borrow raw.Allocation, io: cap.io) -> Int
uses io, mmio:
    unsafe:
        let pointer: ptr = core.borrow_raw(allocation)
        let _: Int = core.mmio_write_i32(pointer, 42, io)
        return core.mmio_read_i32(pointer, io)

func main() -> Int:
    return 0
`)
}

func TestBorrowRawLowersAsCallFreeLexicalProjection(t *testing.T) {
	t.Parallel()
	checked := checkMemoryProgram(t, `
func borrow(allocation: borrow raw.Allocation) -> Int:
    unsafe:
        let pointer: ptr = core.borrow_raw(allocation)
        let _: ptr = pointer
        return 0

func main() -> Int:
    return 0
`)
	state, err := memorypipeline.Build(checked, memorypipeline.Options{
		Target:    "linux-x64",
		AllocPlan: allocplan.Options{},
	})
	if err != nil {
		t.Fatalf("Build memory pipeline: %v", err)
	}
	result, err := lower.LowerPlannedProgram(
		checked,
		state.Plan,
		lower.Options{Target: "linux-x64", CanonicalReleaseLowering: true},
	)
	if err != nil {
		t.Fatalf("Lower: %v", err)
	}
	program := result.Program
	var borrow *ir.IRFunc
	for index := range program.Funcs {
		if program.Funcs[index].Name == "borrow" {
			borrow = &program.Funcs[index]
			break
		}
	}
	if borrow == nil {
		t.Fatal("missing lowered borrow function")
	}
	if len(borrow.ParamScalarKinds) != 5 {
		t.Fatalf("borrow_raw parameter scalar kinds = %#v", borrow.ParamScalarKinds)
	}
	for slot, kind := range borrow.ParamScalarKinds {
		if kind != ir.IRScalarI64V1 {
			t.Fatalf("borrow_raw allocation slot %d is not a physical qword: %#v", slot, borrow)
		}
	}
	borrowInstructions := 0
	for _, instr := range borrow.Instrs {
		if instr.Kind == ir.IRCall {
			t.Fatalf("borrow_raw must not lower to a runtime call: %#v", instr)
		}
		if instr.Kind == ir.IRMemoryRawBorrowV1 {
			borrowInstructions++
			if !instr.HasMemoryRawBounds ||
				instr.MemoryRawBaseLocal == instr.MemoryRawUsableLocal ||
				instr.RequirementUses&ir.IRRequirementUsesMemoryV1 == 0 {
				t.Fatalf("borrow_raw dedicated projection lacks exact bounds authority: %#v", instr)
			}
		}
	}
	if borrowInstructions != 1 {
		t.Fatalf(
			"borrow_raw dedicated projection count = %d, want 1: %#v",
			borrowInstructions,
			borrow.Instrs,
		)
	}
	profile, err := tobj.DeriveObjectRequirementsV1("linux-x64", program.Funcs)
	if err != nil {
		t.Fatalf("DeriveObjectRequirementsV1: %v", err)
	}
	for _, kind := range []tobj.ObjectContractKindV1{
		tobj.ObjectContractMemorySourceV1,
		tobj.ObjectContractMemoryPhysicalV1,
		tobj.ObjectContractMemoryCallABIV1,
	} {
		if !profile.HasRow(kind) {
			t.Fatalf(
				"call-free borrow_raw object omitted Memory contract row %d: %#v",
				kind,
				profile,
			)
		}
	}
}

func TestRawAllocatorLowersAsAuthenticatedCallFreeBindingCopy(t *testing.T) {
	t.Parallel()
	checked := checkMemoryProgram(t, `
func allocator(mem: cap.mem) -> raw.Allocator
uses mem:
    unsafe:
        return core.memrt_allocator(mem)

func main() -> Int:
    return 0
`)
	state, err := memorypipeline.Build(checked, memorypipeline.Options{
		Target:    "linux-x64",
		AllocPlan: allocplan.Options{},
	})
	if err != nil {
		t.Fatalf("Build memory pipeline: %v", err)
	}
	result, err := lower.LowerPlannedProgram(
		checked,
		state.Plan,
		lower.Options{Target: "linux-x64", CanonicalReleaseLowering: true},
	)
	if err != nil {
		t.Fatalf("Lower: %v", err)
	}
	program := result.Program
	var allocator *ir.IRFunc
	for index := range program.Funcs {
		if program.Funcs[index].Name == "allocator" {
			allocator = &program.Funcs[index]
			break
		}
	}
	if allocator == nil || allocator.MemoryDomainLocal < 0 ||
		allocator.AllocatorAuthorityLocal < 0 {
		t.Fatalf("missing authenticated Memory CallABI v3 binding: %#v", allocator)
	}
	if len(allocator.ReturnScalarKinds) != 2 ||
		allocator.ReturnScalarKinds[0] != ir.IRScalarI64V1 ||
		allocator.ReturnScalarKinds[1] != ir.IRScalarI64V1 {
		t.Fatalf("raw.Allocator return is not two physical qwords: %#v", allocator)
	}
	bindingCopies := 0
	for _, instr := range allocator.Instrs {
		if instr.Kind == ir.IRCall {
			t.Fatalf("memrt_allocator must not lower to a runtime call: %#v", instr)
		}
		if instr.Kind == ir.IRMemoryRawAllocatorV1 && instr.RequiresMemDomain &&
			instr.MemoryDomainLocal == allocator.MemoryDomainLocal &&
			instr.AllocatorAuthorityLocal == allocator.AllocatorAuthorityLocal {
			bindingCopies++
		}
	}
	if bindingCopies != 1 {
		t.Fatalf(
			"memrt_allocator authenticated binding copy count = %d, want 1: %#v",
			bindingCopies,
			allocator.Instrs,
		)
	}
}

func TestRawProviderExecutionUsesDedicatedV1023IIR(t *testing.T) {
	t.Parallel()
	checked := checkMemoryProgram(t, `
func release(allocation: consume raw.Allocation, mem: cap.mem) -> Int
uses mem:
    unsafe:
        let result: raw.FreeResult = core.free_raw(allocation, mem)
        drop(result)
        return 0

func main() -> Int:
    return 0
`)
	state, err := memorypipeline.Build(checked, memorypipeline.Options{
		Target:    "linux-x64",
		AllocPlan: allocplan.Options{},
	})
	if err != nil {
		t.Fatalf("Build memory pipeline: %v", err)
	}
	result, err := lower.LowerPlannedProgram(
		checked,
		state.Plan,
		lower.Options{Target: "linux-x64", CanonicalReleaseLowering: true},
	)
	if err != nil {
		t.Fatalf("LowerPlannedProgram(raw provider execution): %v", err)
	}
	freeCalls := 0
	for _, function := range result.Program.Funcs {
		for _, instr := range function.Instrs {
			if instr.Kind == ir.IRMemoryRawFreeV1 {
				freeCalls++
			}
			if instr.Kind == ir.IRCall &&
				(instr.Name == runtimeabi.MemoryRuntimeDropBeginV2Symbol ||
					instr.Name == runtimeabi.MemoryRuntimeDropFinishV2Symbol) {
				t.Fatalf("raw free lowered through generic provider call: %#v", instr)
			}
		}
	}
	if freeCalls != 1 {
		t.Fatalf("dedicated raw free instruction count = %d, want 1", freeCalls)
	}
}

func TestRawSignatureOnlyObjectKeepsMemoryABIIdentity(t *testing.T) {
	t.Parallel()
	checked := checkMemoryProgram(t, `
func relay(allocation: consume raw.Allocation) -> raw.Allocation:
    return allocation

func main() -> Int:
    return 0
`)
	state, err := memorypipeline.Build(checked, memorypipeline.Options{
		Target:    "linux-x64",
		AllocPlan: allocplan.Options{},
	})
	if err != nil {
		t.Fatalf("Build memory pipeline: %v", err)
	}
	result, err := lower.LowerPlannedProgram(
		checked,
		state.Plan,
		lower.Options{Target: "linux-x64"},
	)
	if err != nil {
		t.Fatalf("Lower: %v", err)
	}
	var relay *ir.IRFunc
	for index := range result.Program.Funcs {
		if result.Program.Funcs[index].Name == "relay" {
			relay = &result.Program.Funcs[index]
			break
		}
	}
	if relay == nil || len(relay.ParamScalarKinds) != 5 ||
		len(relay.ReturnScalarKinds) != 5 {
		t.Fatalf("raw allocation logical slot kinds = %#v", relay)
	}
	for slot := 0; slot < 5; slot++ {
		if relay.ParamScalarKinds[slot] != ir.IRScalarI64V1 ||
			relay.ReturnScalarKinds[slot] != ir.IRScalarI64V1 {
			t.Fatalf("raw allocation slot %d is not a physical qword: %#v", slot, relay)
		}
	}
	profile, err := tobj.DeriveObjectRequirementsV1("linux-x64", result.Program.Funcs)
	if err != nil {
		t.Fatalf("DeriveObjectRequirementsV1: %v", err)
	}
	for _, kind := range []tobj.ObjectContractKindV1{
		tobj.ObjectContractMemorySourceV1,
		tobj.ObjectContractMemoryPhysicalV1,
		tobj.ObjectContractMemoryCallABIV1,
	} {
		if !profile.HasRow(kind) {
			t.Fatalf("raw signature object omitted Memory contract row %d: %#v", kind, profile)
		}
	}
}

func TestCallABIRawMemoryT4RoundTripPreservesOwnerAndReleaseIdentity(t *testing.T) {
	t.Parallel()
	file, err := compiler.ParseFile([]byte(`
module lib.rawmem

pub func allocator(mem: cap.mem) -> raw.Allocator
uses mem:
    unsafe:
        return core.memrt_allocator(mem)
`), "lib/rawmem.t4")
	if err != nil {
		t.Fatalf("ParseFile: %v", err)
	}
	checked, err := compiler.CheckWorldOpt(&compiler.World{
		EntryModule: file.Module,
		Files:       []*compiler.FileAST{file},
		ByModule:    map[string]*compiler.FileAST{file.Module: file},
	}, compiler.CheckOptions{RequireMain: false})
	if err != nil {
		t.Fatalf("CheckWorldOpt: %v", err)
	}
	encoded, err := compiler.GenerateInterfaceFromCheckedProgram(file, checked)
	if err != nil {
		t.Fatalf("GenerateInterfaceFromCheckedProgram: %v", err)
	}
	report, err := t4iface.DecodeInterfaceContractBlock(encoded)
	if err != nil {
		t.Fatalf("DecodeInterfaceContractBlock: %v", err)
	}
	if report.MemoryCallABI != memoryCallABIDigestV3 ||
		report.ReleaseDescriptorPool == nil {
		t.Fatalf("raw Memory T4 identity = %#v", report)
	}
	var contract *t4iface.InterfaceFunctionContractV1
	for index := range report.Functions {
		if report.Functions[index].Name == "lib.rawmem.allocator" {
			contract = &report.Functions[index]
			break
		}
	}
	if contract == nil || !contract.RequiresMemDomain ||
		contract.LogicalCallABIDigest == "" ||
		contract.Contract.Result.Type != "raw.Allocator" ||
		contract.Contract.Result.ReleaseDescriptor == nil {
		t.Fatalf("raw Memory T4 function contract = %#v", contract)
	}
	tampered := report
	tampered.MemoryCallABI = strings.Repeat("0", 64)
	if err := t4iface.ValidateInterfaceContractBlock(tampered); err == nil ||
		!strings.Contains(err.Error(), "memory CallABI") {
		t.Fatalf("stale raw Memory T4 identity accepted: %v", err)
	}
}

func TestRawOwnershipReleaseDescriptorsAreClosedAndExact(t *testing.T) {
	t.Parallel()
	checked := checkMemoryProgram(t, `
func inspect(allocator: consume raw.Allocator, allocation: consume raw.Allocation) -> Int:
    drop(allocation)
    drop(allocator)
    return 0

func main() -> Int:
    return 0
`)
	actions := map[string]bool{}
	freeResultFound := false
	freeResultRoot := checked.FuncSigs["core.free_raw"].ReturnReleaseDescriptor
	if freeResultRoot == nil || freeResultRoot.DescriptorID == "" {
		t.Fatalf("core.free_raw return release descriptor = %#v", freeResultRoot)
	}
	for _, descriptor := range checked.ReleaseDescriptors {
		if descriptor.Action.Kind == releasecontract.ReleaseActionRuntimeBuiltin {
			actions[descriptor.Action.RuntimeActionID] = true
		}
		if descriptor.ID != freeResultRoot.DescriptorID {
			continue
		}
		freeResultFound = true
		if descriptor.Layout.Kind != releasecontract.ReleaseLayoutEnum ||
			descriptor.Action.Kind != releasecontract.ReleaseActionChildren {
			t.Fatalf("raw.FreeResult descriptor = %#v", descriptor)
		}
		guardFound := false
		for _, child := range descriptor.Children {
			if child.Path != "$case1.payload0" {
				continue
			}
			for _, guard := range child.Guards {
				if guard.Kind == releasecontract.ReleaseGuardEnumTagEq &&
					guard.ExpectedOrdinal != nil && *guard.ExpectedOrdinal == 1 {
					guardFound = true
				}
			}
		}
		if !guardFound {
			t.Fatalf("raw.FreeResult rejected-owner guard is missing: %#v", descriptor)
		}
	}
	if !actions["raw.Allocator.zeroize.v1"] ||
		!actions["raw.Allocation.drop.v1"] || !freeResultFound {
		t.Fatalf(
			"raw release descriptor closure actions=%#v free_result=%v descriptors=%#v",
			actions,
			freeResultFound,
			checked.ReleaseDescriptors,
		)
	}
}

func TestRawOwnershipImplicitCFGCleanupUsesExactReleaseDescriptors(t *testing.T) {
	t.Parallel()
	checked := checkMemoryProgram(t, `
func cleanup_allocator(mem: cap.mem) -> Int
uses mem:
    unsafe:
        let allocator: raw.Allocator = core.memrt_allocator(mem)
        return 0

func cleanup_allocation(allocation: consume raw.Allocation) -> Int:
    return 0

func cleanup_pair(
    allocator: consume raw.Allocator,
    allocation: consume raw.Allocation
) -> Int:
    return 0

func cleanup_moved(allocation: consume raw.Allocation) -> Int:
    let moved: raw.Allocation = allocation
    return 0

func cleanup_explicit(allocation: consume raw.Allocation) -> Int:
    drop(allocation)
    return 0

func cleanup_error(mem: cap.mem) -> Int throws raw.AllocateError
uses mem:
    unsafe:
        let allocator: raw.Allocator = core.memrt_allocator(mem)
        let allocation: raw.Allocation = try core.allocate_raw(
            raw.Layout(bytes: 8, alignment: 8),
            allocator,
            mem
        )
        return 0

func main() -> Int:
    return 0
`)
	program, err := compiler.BuildPLIR(checked)
	if err != nil {
		t.Fatalf("BuildPLIR: %v", err)
	}
	findFunction := func(name string) *plir.Function {
		t.Helper()
		for index := range program.Funcs {
			if program.Funcs[index].Name == name {
				return &program.Funcs[index]
			}
		}
		t.Fatalf("missing %s PLIR function", name)
		return nil
	}
	actionsByDescriptor := make(map[string]string)
	for _, descriptor := range program.ReleaseDescriptorPool.Descriptors {
		if descriptor.Action.Kind == releasecontract.ReleaseActionRuntimeBuiltin {
			actionsByDescriptor[descriptor.ID] = descriptor.Action.RuntimeActionID
		}
	}
	assertCleanup := func(functionName string, want []string) {
		t.Helper()
		function := findFunction(functionName)
		if function.ReleaseUnsupported != nil {
			t.Fatalf(
				"%s release lifecycle unexpectedly quarantined: %#v",
				functionName,
				function.ReleaseUnsupported,
			)
		}
		var got []string
		for _, action := range function.CleanupPlan {
			if !strings.HasPrefix(action.Source, "return@") {
				continue
			}
			if action.ReleaseBindingID == "" || action.ReleaseDescriptorID == "" {
				t.Fatalf("unauthenticated raw cleanup action: %#v", action)
			}
			got = append(got, action.OwnerPath+":"+actionsByDescriptor[action.ReleaseDescriptorID])
		}
		if strings.Join(got, "|") != strings.Join(want, "|") {
			t.Fatalf(
				"%s raw cleanup order = %v, want %v; plan=%#v",
				functionName,
				got,
				want,
				function.CleanupPlan,
			)
		}
		if function.CleanupDigest == "" {
			t.Fatalf(
				"%s raw cleanup plan has no deterministic digest: %#v",
				functionName,
				function.CleanupPlan,
			)
		}
	}
	assertCleanup("cleanup_allocator", []string{
		"allocator:raw.Allocator.zeroize.v1",
	})
	assertCleanup("cleanup_allocation", []string{
		"allocation:raw.Allocation.drop.v1",
	})
	assertCleanup("cleanup_pair", []string{
		"allocation:raw.Allocation.drop.v1",
		"allocator:raw.Allocator.zeroize.v1",
	})
	assertCleanup("cleanup_moved", []string{
		"moved:raw.Allocation.drop.v1",
	})

	explicit := findFunction("cleanup_explicit")
	explicitReleaseCount := 0
	for _, op := range explicit.Ops {
		if op.Kind != plir.OpRelease {
			continue
		}
		for _, use := range op.ReleaseUses {
			if actionsByDescriptor[use.DescriptorID] == "raw.Allocation.drop.v1" {
				explicitReleaseCount++
			}
		}
	}
	if explicitReleaseCount != 1 || len(explicit.CleanupPlan) != 0 {
		t.Fatalf(
			"explicit raw allocation release count = %d; ops=%#v plan=%#v",
			explicitReleaseCount,
			explicit.Ops,
			explicit.CleanupPlan,
		)
	}

	cleanupError := findFunction("cleanup_error")
	if cleanupError.ReleaseUnsupported != nil || cleanupError.Summary == nil ||
		cleanupError.Summary.ReleaseLifecycleUnsupported != "" {
		t.Fatalf("raw error-edge cleanup frame remains quarantined: %#v", cleanupError)
	}
	var errorCleanup []string
	for _, action := range cleanupError.CleanupPlan {
		if action.ReleaseBindingID == "" || action.ReleaseDescriptorID == "" {
			t.Fatalf("raw error-edge cleanup action lacks authority: %#v", action)
		}
		source := strings.SplitN(action.Source, "@", 2)[0]
		errorCleanup = append(
			errorCleanup,
			source+":"+action.OwnerPath+":"+actionsByDescriptor[action.ReleaseDescriptorID],
		)
	}
	wantErrorCleanup := []string{
		"try_error:allocator:raw.Allocator.zeroize.v1",
		"return:allocation:raw.Allocation.drop.v1",
		"return:allocator:raw.Allocator.zeroize.v1",
	}
	if !slices.Equal(errorCleanup, wantErrorCleanup) || cleanupError.CleanupDigest == "" {
		t.Fatalf("raw error-edge cleanup = %v, want %v", errorCleanup, wantErrorCleanup)
	}
	if err := plir.VerifyProgram(program); err != nil {
		t.Fatalf("VerifyProgram: %v", err)
	}
}

func TestStaleMemoryABIRequirementsUseExactFrozenDigests(t *testing.T) {
	t.Parallel()
	profile, err := tobj.DeriveObjectRequirementsV1("linux-x64", []ir.IRFunc{{
		Name:              "uses_memory",
		RequiresMemDomain: true,
	}})
	if err != nil {
		t.Fatalf("DeriveObjectRequirementsV1: %v", err)
	}
	want := map[tobj.ObjectContractKindV1]string{
		tobj.ObjectContractMemorySourceV1:   memorySourceDigestV1,
		tobj.ObjectContractMemoryPhysicalV1: memoryPhysicalDigestV1,
		tobj.ObjectContractMemoryCallABIV1:  memoryCallABIDigestV3,
	}
	for kind, digest := range want {
		found := false
		for _, row := range profile.Rows {
			if row.Kind != kind {
				continue
			}
			found = true
			if hex.EncodeToString(row.Digest[:]) != digest {
				t.Fatalf("Memory contract kind %d digest = %x, want %s", kind, row.Digest, digest)
			}
		}
		if !found {
			t.Fatalf("Memory requirement row %d is missing: %#v", kind, profile.Rows)
		}
	}

	stale := tobj.CloneObjectRequirementProfileV1(profile)
	for index := range stale.Rows {
		if stale.Rows[index].Kind == tobj.ObjectContractMemoryCallABIV1 {
			stale.Rows[index].Digest[0] ^= 0xff
			break
		}
	}
	if err := tobj.ValidateObjectRequirementProfileV1(stale); err == nil ||
		!strings.Contains(err.Error(), "digest-row identity") {
		t.Fatalf("stale Memory ABI accepted: %v", err)
	}

	object := &tobj.Object{
		Target:             "linux-x64",
		Module:             "raw.memory",
		Code:               []byte{0xc3},
		RequirementProfile: &profile,
		Symbols: []tobj.Symbol{{
			Name: "main", Section: tobj.SymbolSectionCodeV1,
		}},
	}
	if _, err := linkcore.LinkX64Objects(
		[]*tobj.Object{object},
		"main",
		[]byte{0xe8, 0, 0, 0, 0},
		1,
		0,
	); err != nil {
		t.Fatalf("link exact raw Memory requirements: %v", err)
	}
	staleObject := *object
	staleObject.RequirementProfile = &stale
	if _, err := linkcore.LinkX64Objects(
		[]*tobj.Object{&staleObject},
		"main",
		[]byte{0xe8, 0, 0, 0, 0},
		1,
		0,
	); err == nil || !strings.Contains(err.Error(), "digest-row identity") {
		t.Fatalf("linker accepted stale raw Memory requirements: %v", err)
	}

	dependencyHash := sha256.Sum256([]byte("raw-memory-dependency"))
	summary, err := cache.BuildIncrementalModuleSummary(
		cache.IncrementalModuleSummaryInput{
			Module:             "raw.memory",
			Target:             "linux-x64",
			Source:             []byte("module raw.memory\n"),
			DependencyHash:     dependencyHash,
			PublicAPIHash:      "sha256:" + strings.Repeat("0", 64),
			RequirementProfile: profile,
		},
	)
	if err != nil {
		t.Fatalf("BuildIncrementalModuleSummary: %v", err)
	}
	if summary.MemoryCallABI != memoryCallABIDigestV3 ||
		summary.ObjectRequirementBits != uint64(profile.Requirements) {
		t.Fatalf("raw Memory cache/LTO identity = %#v", summary)
	}
	staleSummary := summary
	staleSummary.MemoryCallABI = strings.Repeat("0", 64)
	if err := cache.ValidateIncrementalModuleSummary(staleSummary); err == nil ||
		!strings.Contains(err.Error(), "memory_call_abi") {
		t.Fatalf("cache/LTO accepted stale raw Memory CallABI: %v", err)
	}
}

func checkMemoryProgram(t *testing.T, source string) *compiler.CheckedProgram {
	t.Helper()
	program, err := compiler.Parse([]byte(source))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	checked, err := compiler.Check(program)
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	return checked
}

func contains(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}
