package memory_test

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"tetra_language/compiler"
)

// rawViewSourceV1 wraps body in a worker that owns one 16-byte raw
// allocation with a borrowed pointer p, and a main that maps the allocation
// errors to exits 80..82.
func rawViewSourceV1(prefix, body string) string {
	return prefix + `func worker() -> Int throws raw.AllocateError uses alloc, mem, capability:
    unsafe:
        let cap: cap.mem = core.cap_mem()
        let allocator: raw.Allocator = core.memrt_allocator(cap)
        let owner: raw.Allocation = try core.allocate_raw(
            raw.Layout(bytes: 16, alignment: 16), allocator, cap
        )
        let p: ptr = core.borrow_raw(owner)
` + body + `func main() -> Int uses alloc, mem, capability:
    return catch worker():
    case raw.AllocateError.invalid_layout:
        80
    case raw.AllocateError.resource_exhausted:
        81
    case raw.AllocateError.os_error(detail):
        82
`
}

// A raw view borrows its allocation: every element width builds and runs on
// the v2 lane, reads and writes land in the allocation, and a view that would
// reach past the allocation's usable bytes traps with exit 2 when it is made.
func TestRawViewOverBorrowedAllocationV1(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, test := range []struct {
		name, body string
		want       int
	}{
		{"u8_len", `
        let xs: []u8 = core.raw_slice_u8_from_parts(p, 2, cap)
        return xs.len - 2
`, 0},
		{"u16_len", `
        let xs: []u16 = core.raw_slice_u16_from_parts(p, 8, cap)
        return xs.len - 8
`, 0},
		{"i32_len", `
        let xs: []i32 = core.raw_slice_i32_from_parts(p, 4, cap)
        return xs.len - 4
`, 0},
		// A raw bool element is four bytes wide.
		{"bool_len", `
        let xs: []bool = core.raw_slice_bool_from_parts(p, 4, cap)
        return xs.len - 4
`, 0},
		{"u8_write_reaches_allocation", `
        var xs: []u8 = core.raw_slice_u8_from_parts(p, 16, cap)
        xs[3] = 7
        let v: Int = core.load_u8(core.ptr_add(p, 3, cap), cap)
        return v - 7
`, 0},
		{"i32_write_read", `
        var xs: []i32 = core.raw_slice_i32_from_parts(p, 4, cap)
        xs[3] = 7
        return xs[3] - 7
`, 0},
		{"derived_pointer_in_bounds", `
        let q: ptr = core.ptr_add(p, 4, cap)
        let xs: []u8 = core.raw_slice_u8_from_parts(q, 12, cap)
        return xs.len - 12
`, 0},
		{"u8_view_past_allocation_traps", `
        let xs: []u8 = core.raw_slice_u8_from_parts(p, 64, cap)
        let v: Int = xs[40]
        return v
`, 2},
		{"i32_view_past_allocation_traps", `
        let xs: []i32 = core.raw_slice_i32_from_parts(p, 5, cap)
        return xs.len
`, 2},
		{"bool_view_past_allocation_traps", `
        let xs: []bool = core.raw_slice_bool_from_parts(p, 16, cap)
        return xs.len
`, 2},
		{"derived_pointer_view_past_allocation_traps", `
        let q: ptr = core.ptr_add(p, 12, cap)
        let xs: []u8 = core.raw_slice_u8_from_parts(q, 8, cap)
        return xs.len
`, 2},
	} {
		t.Run(test.name, func(t *testing.T) {
			binaryPath, err := buildBlockLocalSource(
				t,
				"raw-view-"+test.name,
				rawViewSourceV1("", test.body),
			)
			if err != nil {
				t.Fatalf("build: %v", err)
			}
			if got := aggregateExitCodeV1(binaryPath); got != test.want {
				t.Fatalf("exit = %d, want %d", got, test.want)
			}
		})
	}
}

// A raw view is a borrow of its allocation: it cannot be dropped, outlive
// the allocation's release, or escape the function that owns the allocation.
func TestRawViewBorrowBoundariesV1(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name, prefix, body, want string
	}{
		{"drop_of_view", "", `
        let xs: []u8 = core.raw_slice_u8_from_parts(p, 2, cap)
        drop(xs)
        return 0
`, "drop requires owned allocation authority"},
		{"view_after_free_raw", "", `
        let xs: []u8 = core.raw_slice_u8_from_parts(p, 2, cap)
        let r: raw.FreeResult = core.free_raw(owner, cap)
        return xs.len - 2
`, "cannot use consumed value 'xs'"},
		{"pointer_after_free_raw", "", `
        let r: raw.FreeResult = core.free_raw(owner, cap)
        let v: Int = core.load_u8(p, cap)
        return v
`, "cannot use consumed value 'p'"},
		{"derived_pointer_after_free_raw", "", `
        let q: ptr = core.ptr_add(p, 4, cap)
        let r: raw.FreeResult = core.free_raw(owner, cap)
        let v: Int = core.load_u8(q, cap)
        return v
`, "cannot use consumed value 'q'"},
		{"view_escape", `func leak() -> []u8 throws raw.AllocateError uses alloc, mem, capability:
    unsafe:
        let cap: cap.mem = core.cap_mem()
        let allocator: raw.Allocator = core.memrt_allocator(cap)
        let owner: raw.Allocation = try core.allocate_raw(
            raw.Layout(bytes: 16, alignment: 16), allocator, cap
        )
        let p: ptr = core.borrow_raw(owner)
        let xs: []u8 = core.raw_slice_u8_from_parts(p, 2, cap)
        return xs
`, `
        return 0
`, "return region does not match parameter"},
	} {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			sourcePath := filepath.Join(dir, test.name+".tetra")
			source := rawViewSourceV1(test.prefix, test.body)
			if err := os.WriteFile(sourcePath, []byte(source), 0o644); err != nil {
				t.Fatalf("write source: %v", err)
			}
			_, err := compiler.BuildFileWithStatsOpt(
				sourcePath,
				filepath.Join(dir, test.name),
				"linux-x64",
				compiler.BuildOptions{Jobs: 1, MemoryRuntimeV2: true},
			)
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("build error = %v, want %q", err, test.want)
			}
		})
	}
}

// The legacy lane has no raw release lifecycle, so it keeps refusing a
// view over a borrowed raw allocation.
func TestRawViewStaysRefusedOnLegacyLaneV1(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	sourcePath := filepath.Join(dir, "raw-view-default.tetra")
	source := rawViewSourceV1("", `
        let xs: []u8 = core.raw_slice_u8_from_parts(p, 2, cap)
        return xs.len - 2
`)
	if err := os.WriteFile(sourcePath, []byte(source), 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}
	_, err := compiler.BuildFileWithStatsOpt(
		sourcePath,
		filepath.Join(dir, "raw-view-default"),
		"linux-x64",
		compiler.BuildOptions{Jobs: 1, MemoryRuntimePolicy: compiler.MemoryRuntimeLegacy},
	)
	const want = "borrowed value derived from 'owner' cannot be passed"
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("build error = %v, want %q", err, want)
	}
}
