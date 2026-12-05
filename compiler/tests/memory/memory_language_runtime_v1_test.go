package memory_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	compiler "tetra_language/compiler"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/lower"
	"tetra_language/compiler/internal/runtimeabi"
	"tetra_language/compiler/internal/testkit"
)

func TestMemoryLanguageRuntimeOwnerReturnLowersToExactProviderCalls(t *testing.T) {
	t.Parallel()
	fixture := memoryOwnerReturnFixturePathV1(t)
	objectPath := filepath.Join(t.TempDir(), "memory-owner-return.tobj")
	if _, err := compiler.BuildFileWithStatsOpt(
		fixture,
		objectPath,
		"linux-x64",
		compiler.BuildOptions{
			Jobs:            1,
			Emit:            compiler.EmitObject,
			MemoryRuntimeV2: true,
		},
	); err != nil {
		t.Fatalf("BuildFileWithStatsOpt(owner-return object): %v", err)
	}
	object, err := compiler.ReadObject(objectPath)
	if err != nil {
		t.Fatalf("ReadObject(owner-return object): %v", err)
	}
	seen := map[string]int{}
	for _, relocation := range object.Relocs {
		seen[relocation.Name]++
	}
	for _, symbol := range []string{
		runtimeabi.MemoryRuntimeAllocateV2Symbol,
		runtimeabi.MemoryRuntimeDropBeginV2Symbol,
		runtimeabi.MemoryRuntimeDropFinishV2Symbol,
	} {
		if seen[symbol] == 0 {
			t.Fatalf("owner-return object lacks exact provider relocation %q: %#v", symbol, seen)
		}
	}
	for _, symbol := range runtimeabi.RequiredMemoryBackendSymbols() {
		if seen[symbol] != 0 {
			t.Fatalf("owner-return object directly references legacy provider symbol %q", symbol)
		}
	}
}

func TestMemoryLanguageRuntimeOwnerReturnRunsNatively(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	fixture := memoryOwnerReturnFixturePathV1(t)
	binaryPath := filepath.Join(t.TempDir(), "memory-owner-return")
	if _, err := compiler.BuildFileWithStatsOpt(
		fixture,
		binaryPath,
		"linux-x64",
		compiler.BuildOptions{Jobs: 1, MemoryRuntimeV2: true},
	); err != nil {
		t.Fatalf("BuildFileWithStatsOpt(owner-return executable): %v", err)
	}
	if output, err := testkit.NativeCombinedOutput(binaryPath); err != nil {
		t.Fatalf("native owner-return fixture: %v\n%s", err, output)
	}
}

func TestMemoryLanguageRuntimeSupportsTwoLiveRawAllocations(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	dir := t.TempDir()
	sourcePath := filepath.Join(dir, "two-live-allocations.tetra")
	binaryPath := filepath.Join(dir, "two-live-allocations")
	source := []byte(`
func exercise(mem: cap.mem) -> Int throws raw.AllocateError
uses mem:
    unsafe:
        let first_allocator: raw.Allocator = core.memrt_allocator(mem)
        let first: raw.Allocation = try core.allocate_raw(
            raw.Layout(bytes: 32, alignment: 16),
            first_allocator,
            mem
        )
        let second_allocator: raw.Allocator = core.memrt_allocator(mem)
        let second: raw.Allocation = try core.allocate_raw(
            raw.Layout(bytes: 48, alignment: 16),
            second_allocator,
            mem
        )
        let first_pointer: ptr = core.borrow_raw(first)
        let second_pointer: ptr = core.borrow_raw(second)
        let first_store: UInt8 = core.store_u8(first_pointer, 17, mem)
        let second_store: UInt8 = core.store_u8(second_pointer, 25, mem)
        let result: Int = core.load_u8(first_pointer, mem) + core.load_u8(second_pointer, mem)
        drop(second)
        drop(first)
        return result - 42
    return 91

func main() -> Int
uses capability, mem:
    unsafe:
        let mem: cap.mem = core.cap_mem()
        return catch exercise(mem):
        case raw.AllocateError.invalid_layout:
            80
        case raw.AllocateError.resource_exhausted:
            81
        case raw.AllocateError.os_error(detail):
            detail
    return 92
`)
	if err := os.WriteFile(sourcePath, source, 0o644); err != nil {
		t.Fatalf("write two-live-allocation fixture: %v", err)
	}
	if _, err := compiler.BuildFileWithStatsOpt(
		sourcePath,
		binaryPath,
		"linux-x64",
		compiler.BuildOptions{Jobs: 1, MemoryRuntimeV2: true},
	); err != nil {
		t.Fatalf("BuildFileWithStatsOpt(two live allocations): %v", err)
	}
	if output, err := testkit.NativeCombinedOutput(binaryPath); err != nil {
		t.Fatalf("two-live-allocation fixture: %v\n%s", err, output)
	}
}

func TestMemoryLanguageRuntimeRejectsInvalidLayoutBeforeProviderMutation(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	dir := t.TempDir()
	sourcePath := filepath.Join(dir, "invalid-layout.tetra")
	binaryPath := filepath.Join(dir, "invalid-layout")
	source := []byte(`
func reject(alignment: Int, mem: cap.mem) -> Int throws raw.AllocateError
uses mem:
    unsafe:
        let allocator: raw.Allocator = core.memrt_allocator(mem)
        let allocation: raw.Allocation = try core.allocate_raw(
            raw.Layout(bytes: 8, alignment: alignment),
            allocator,
            mem
        )
        drop(allocation)
        return 71

func main() -> Int
uses capability, mem:
    unsafe:
        let mem: cap.mem = core.cap_mem()
        return catch reject(3, mem):
        case raw.AllocateError.invalid_layout:
            0
        case raw.AllocateError.resource_exhausted:
            72
        case raw.AllocateError.os_error(detail):
            detail
    return 73
`)
	if err := os.WriteFile(sourcePath, source, 0o644); err != nil {
		t.Fatalf("write invalid-layout fixture: %v", err)
	}
	if _, err := compiler.BuildFileWithStatsOpt(
		sourcePath,
		binaryPath,
		"linux-x64",
		compiler.BuildOptions{Jobs: 1, MemoryRuntimeV2: true},
	); err != nil {
		t.Fatalf("BuildFileWithStatsOpt(invalid layout): %v", err)
	}
	if output, err := testkit.NativeCombinedOutput(binaryPath); err != nil {
		t.Fatalf("invalid-layout fixture: %v\n%s", err, output)
	}
}

func TestOwnerReturnIRKindsRemainDedicatedAndClosed(t *testing.T) {
	t.Parallel()
	for _, kind := range []ir.IRInstrKind{
		ir.IRMemoryRawAllocateV1,
		ir.IRMemoryRawBorrowV1,
		ir.IRMemoryRawFreeV1,
		ir.IRMemoryRawDropV1,
	} {
		if kind <= ir.IRSymAddr || kind >= ir.IRInstrKindCount {
			t.Fatalf("raw Memory IR kind is outside the closed IR registry: %d", kind)
		}
	}
}

func TestMemoryLanguageRuntimeRejectsRawAccessWithoutExactBorrowProducer(t *testing.T) {
	t.Parallel()
	fn := ir.IRFunc{
		Name:        "missing_raw_borrow_producer",
		LocalSlots:  2,
		ReturnSlots: 1,
		Instrs: []ir.IRInstr{
			{Kind: ir.IRConstI32, Imm: 4096},
			{Kind: ir.IRConstI32, Imm: 0},
			{Kind: ir.IRConstI32, Imm: 0xC11},
			{
				Kind:                 ir.IRMemReadU8Offset,
				MemoryRawBaseLocal:   0,
				MemoryRawUsableLocal: 1,
				HasMemoryRawBounds:   true,
				RequirementUses:      ir.IRRequirementUsesMemoryV1,
			},
			{Kind: ir.IRReturn},
		},
	}
	err := lower.VerifyFunc(fn)
	if err == nil || !strings.Contains(err.Error(), "preceding exact borrow producer") {
		t.Fatalf("missing raw borrow producer error = %v", err)
	}
}

func TestMemoryLanguageRuntimeRejectsBorrowedPointerOutOfBoundsNatively(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	dir := t.TempDir()
	sourcePath := filepath.Join(dir, "borrow-oob.tetra")
	binaryPath := filepath.Join(dir, "borrow-oob")
	source := []byte(`
func exercise(mem: cap.mem) -> Int throws raw.AllocateError
uses mem:
    unsafe:
        let allocator: raw.Allocator = core.memrt_allocator(mem)
        let allocation: raw.Allocation = try core.allocate_raw(
            raw.Layout(bytes: 64, alignment: 16),
            allocator,
            mem
        )
        let pointer: ptr = core.borrow_raw(allocation)
        let far: ptr = core.ptr_add(pointer, 1000000, mem)
        let _: UInt8 = core.load_u8(far, mem)
        drop(allocation)
        return 0

func main() -> Int
uses capability, mem:
    unsafe:
        let mem: cap.mem = core.cap_mem()
        return catch exercise(mem):
        case raw.AllocateError.invalid_layout:
            80
        case raw.AllocateError.resource_exhausted:
            81
        case raw.AllocateError.os_error(detail):
            detail
    return 82
`)
	if err := os.WriteFile(sourcePath, source, 0o644); err != nil {
		t.Fatalf("write borrowed-pointer OOB fixture: %v", err)
	}
	if _, err := compiler.BuildFileWithStatsOpt(
		sourcePath,
		binaryPath,
		"linux-x64",
		compiler.BuildOptions{Jobs: 1, MemoryRuntimeV2: true},
	); err != nil {
		t.Fatalf("BuildFileWithStatsOpt(borrowed-pointer OOB): %v", err)
	}
	err := testkit.RunNative(binaryPath)
	exit, ok := err.(*exec.ExitError)
	if !ok || exit.ExitCode() != 2 {
		t.Fatalf("borrowed-pointer OOB exit = %v, want 2", err)
	}
}

func TestMemoryLanguageRuntimeAcceptsInBoundsDerivedBorrowedPointerNatively(
	t *testing.T,
) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	dir := t.TempDir()
	sourcePath := filepath.Join(dir, "borrow-derived-in-bounds.tetra")
	binaryPath := filepath.Join(dir, "borrow-derived-in-bounds")
	source := []byte(`
struct OffsetBox:
    value: Int

func exercise(mem: cap.mem) -> Int throws raw.AllocateError
uses mem:
    unsafe:
        let allocator: raw.Allocator = core.memrt_allocator(mem)
        let allocation: raw.Allocation = try core.allocate_raw(
            raw.Layout(bytes: 8, alignment: 16),
            allocator,
            mem
        )
        let pointer: ptr = core.borrow_raw(allocation)
        let offset: OffsetBox = OffsetBox(value: 4)
        let derived: ptr = core.ptr_add(pointer, offset.value, mem)
        let _: Int = core.store_i32(derived, 42, mem)
        let value: Int = core.load_i32(derived, mem)
        drop(allocation)
        if value == 42:
            return 0
        return value

func main() -> Int
uses capability, mem:
    unsafe:
        let mem: cap.mem = core.cap_mem()
        return catch exercise(mem):
        case raw.AllocateError.invalid_layout:
            80
        case raw.AllocateError.resource_exhausted:
            81
        case raw.AllocateError.os_error(detail):
            detail
    return 82
`)
	if err := os.WriteFile(sourcePath, source, 0o644); err != nil {
		t.Fatalf("write derived borrowed-pointer fixture: %v", err)
	}
	if _, err := compiler.BuildFileWithStatsOpt(
		sourcePath,
		binaryPath,
		"linux-x64",
		compiler.BuildOptions{Jobs: 1, MemoryRuntimeV2: true},
	); err != nil {
		t.Fatalf("BuildFileWithStatsOpt(derived borrowed pointer): %v", err)
	}
	if output, err := testkit.NativeCombinedOutput(binaryPath); err != nil {
		t.Fatalf("derived borrowed-pointer fixture: %v\n%s", err, output)
	}
}

func TestMemoryLanguageRuntimeRunnableExamplesUseFrozenOwnerAPI(t *testing.T) {
	t.Parallel()
	_, thisFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller did not resolve the Memory runtime test path")
	}
	root := filepath.Clean(filepath.Join(filepath.Dir(thisFile), "..", "..", ".."))
	examplesRoot := filepath.Join(root, "examples")
	var violations []string
	err := filepath.Walk(examplesRoot, func(path string, info os.FileInfo, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if info.IsDir() || filepath.Ext(path) != ".tetra" {
			return nil
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		text := string(raw)
		if strings.Contains(text, "core.alloc_bytes") ||
			strings.Contains(text, "core.__alloc_bytes_internal") {
			relative, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			violations = append(violations, filepath.ToSlash(relative))
		}
		return nil
	})
	if err != nil {
		t.Fatalf("scan runnable examples: %v", err)
	}
	if len(violations) != 0 {
		limit := len(violations)
		if limit > 8 {
			limit = 8
		}
		t.Fatalf(
			"runnable examples retain removed bare-pointer allocation in %d files; first: %s",
			len(violations),
			strings.Join(violations[:limit], ", "),
		)
	}
}

func memoryOwnerReturnFixturePathV1(t *testing.T) string {
	t.Helper()
	_, thisFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller did not resolve the Memory runtime test path")
	}
	root := filepath.Clean(filepath.Join(filepath.Dir(thisFile), "..", "..", ".."))
	path := filepath.Join(root, "compiler", "tests", "fixtures", "memory_owner_return_v1.tetra")
	if raw, err := os.ReadFile(path); err != nil {
		t.Fatalf("read owner-return fixture: %v", err)
	} else if strings.Contains(string(raw), "core.alloc_bytes") {
		t.Fatal("owner-return fixture retained the removed bare-pointer allocator")
	}
	return path
}
