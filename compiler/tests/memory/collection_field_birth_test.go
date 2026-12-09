package memory_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	compiler "tetra_language/compiler"
)

const (
	collectionFieldBirthPlaceV1 = "collection created in an aggregate " +
		"must fill a field of the struct literal that declares a local"
	collectionFieldBirthOverwriteV1 = "struct field that holds a " +
		"collection created in place cannot be overwritten"
	collectionFieldBirthMoveV1 = "collection created in a struct " +
		"field cannot be moved out of the field"
	collectionFieldBirthDefaultV1 = "array element types are not supported yet"
)

// collectionFieldBirthC24V1 is the C24 shape verbatim: a collection created
// straight into a struct field by core.collection_new, filled through the
// field and dropped with the struct at the end of each call.
const collectionFieldBirthC24V1 = `struct Bag:
    items: [][]u8
func fill() -> []u8 uses alloc, mem:
    return core.make_u8(1048576)
func step() -> Int uses alloc, mem:
    var bag: Bag = Bag(items: core.collection_new<[]u8>(1))
    let a: []u8 = fill()
    bag.items[0] = a
    return bag.items[0].len - 1048576
func main() -> Int uses alloc, mem:
    var i: Int = 0
    var bad: Int = 0
    while i < 1500:
        bad = bad + step()
        i = i + 1
    return bad
`

// collectionFieldBirthDropLoopV1 drops a struct whose field was born with a
// 4096-slot collection holding a 64 KiB element 100000 times: about 19 GB if
// the collection or its element were never released.
const collectionFieldBirthDropLoopV1 = `struct Bag:
    items: [][]u8
` + collectionFillSourceV1 + `func step() -> Int uses alloc, mem:
    var bag: Bag = Bag(items: core.collection_new<[]u8>(4096))
    let a: []u8 = fill()
    bag.items[0] = a
    return bag.items[0].len - 65536
func main() -> Int uses alloc, mem:
    var i: Int = 0
    var bad: Int = 0
    while i < 100000:
        bad = bad + step()
        i = i + 1
    return bad
`

// collectionFieldBirthCountV1 reads a struct through a borrow; it goes after
// aggregateCollectionTypesV1.
const collectionFieldBirthCountV1 = `func count(bag: borrow Bag) -> Int uses mem:
    return bag.items.len
`

// TestCollectionFieldBirthV1 covers a collection created by
// core.collection_new straight into a field of the struct literal that
// declares a local. The field path owns the collection and releases it once
// with the struct. Admitted shapes must run to exit 0 under the 1.6 GB
// address-space cap; a birth anywhere else, an overwrite of the owning field
// or of a path above it, and a move out of the field are refused.
func TestCollectionFieldBirthV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	// Every row is a parallel soak leaf; see parallel_slots_v13_test.go.
	t.Parallel()
	tests := []struct {
		name   string
		source string
		wantV2 string
	}{
		{
			name:   "c24_struct_field_collection_put",
			source: collectionFieldBirthC24V1,
		},
		{
			name: "take_and_refill_through_field",
			source: aggregateCollectionTypesV1 + `
func step() -> Int uses alloc, mem:
    var bag: Bag = Bag(items: core.collection_new<[]u8>(2))
    let a: []u8 = fill()
    bag.items[0] = a
    let b: []u8 = fill()
    bag.items[1] = b
    let old: []u8 = bag.items[0]
    let c: []u8 = fill()
    bag.items[0] = c
    return old.len + bag.items[0].len + bag.items[1].len - 196608
` + aggregateCollectionLoopV1,
		},
		{
			name: "borrow_struct_argument",
			source: aggregateCollectionTypesV1 + collectionFieldBirthCountV1 + `
func step() -> Int uses alloc, mem:
    var bag: Bag = Bag(items: core.collection_new<[]u8>(1))
    let a: []u8 = fill()
    bag.items[0] = a
    return count(bag) - 1
` + aggregateCollectionLoopV1,
		},
		{
			name: "copy_reads_the_same_collection",
			source: aggregateCollectionTypesV1 + `
func step() -> Int uses alloc, mem:
    var bag: Bag = Bag(items: core.collection_new<[]u8>(1))
    let a: []u8 = fill()
    bag.items[0] = a
    let copy: Bag = bag
    let zs: [][]u8 = copy.items
    return copy.items[0].len + zs.len - 65537
` + aggregateCollectionLoopV1,
		},
		{
			name: "outer_literal_retires_the_struct",
			source: aggregateCollectionTypesV1 + `
func step() -> Int uses alloc, mem:
    var bag: Bag = Bag(items: core.collection_new<[]u8>(1))
    let a: []u8 = fill()
    bag.items[0] = a
    let o: Outer = Outer(inner: bag, n: 1)
    return o.inner.items[0].len - 65536
` + aggregateCollectionLoopV1,
		},
		{
			name: "defer_reads_the_field",
			source: aggregateCollectionTypesV1 + `
func step() -> Int uses alloc, mem:
    var bag: Bag = Bag(items: core.collection_new<[]u8>(1))
    defer:
        let n: Int = bag.items.len
    let a: []u8 = fill()
    bag.items[0] = a
    return bag.items[0].len - 65536
` + aggregateCollectionLoopV1,
		},
		{
			name: "two_fields_born_and_local",
			source: `struct Two:
    a: [][]u8
    b: [][]u8
    c: [][]u8
` + aggregateCollectionTypesV1 + `
func step() -> Int uses alloc, mem:
    var zs: [][]u8 = produce()
    var t: Two = Two(a: core.collection_new<[]u8>(1), b: core.collection_new<[]u8>(1), c: zs)
    let x: []u8 = fill()
    t.a[0] = x
    let y: []u8 = fill()
    t.b[0] = y
    return t.a[0].len + t.b[0].len + t.c[1].len - 196608
` + aggregateCollectionLoopV1,
		},
		{
			name: "struct_element_collection",
			source: `struct Bx:
    v: []u8
struct BB:
    items: []Bx
` + aggregateCollectionTypesV1 + `
func step() -> Int uses alloc, mem:
    var bb: BB = BB(items: core.collection_new<Bx>(1))
    let x: Bx = Bx(v: fill())
    bb.items[0] = x
    return bb.items[0].v.len - 65536
` + aggregateCollectionLoopV1,
		},
		{
			name: "whole_reassign_refused",
			source: aggregateCollectionTypesV1 + `
func step() -> Int uses alloc, mem:
    var bag: Bag = Bag(items: core.collection_new<[]u8>(1))
    let a: []u8 = fill()
    bag.items[0] = a
    var ys: [][]u8 = produce()
    let other: Bag = Bag(items: ys)
    bag = other
    return bag.items[0].len - 65536
` + aggregateCollectionLoopV1,
			wantV2: collectionFieldBirthOverwriteV1 + " ('bag' holds the collection " +
				"created at 'bag.items'",
		},
		{
			name: "field_overwrite_from_local_refused",
			source: aggregateCollectionTypesV1 + `
func step() -> Int uses alloc, mem:
    var bag: Bag = Bag(items: core.collection_new<[]u8>(1))
    var ys: [][]u8 = produce()
    bag.items = ys
    return bag.items[0].len - 65536
` + aggregateCollectionLoopV1,
			wantV2: collectionFieldBirthOverwriteV1,
		},
		{
			name: "field_overwrite_with_new_collection_refused",
			source: aggregateCollectionTypesV1 + `
func step() -> Int uses alloc, mem:
    var bag: Bag = Bag(items: core.collection_new<[]u8>(1))
    bag.items = core.collection_new<[]u8>(1)
    let b: []u8 = fill()
    bag.items[0] = b
    return bag.items[0].len - 65536
` + aggregateCollectionLoopV1,
			wantV2: collectionFieldBirthOverwriteV1,
		},
		{
			// The overwrite would release the collection the copy still
			// reads (SIGSEGV before the rule).
			name: "copy_then_overwrite_refused",
			source: aggregateCollectionTypesV1 + `
func step() -> Int uses alloc, mem:
    var bag: Bag = Bag(items: core.collection_new<[]u8>(1))
    let a: []u8 = fill()
    bag.items[0] = a
    let copy: Bag = bag
    var ys: [][]u8 = produce()
    bag.items = ys
    return copy.items[0].len - 65536
` + aggregateCollectionLoopV1,
			wantV2: collectionFieldBirthOverwriteV1,
		},
		{
			name: "outer_then_overwrite_refused",
			source: aggregateCollectionTypesV1 + `
func step() -> Int uses alloc, mem:
    var bag: Bag = Bag(items: core.collection_new<[]u8>(1))
    let a: []u8 = fill()
    bag.items[0] = a
    let o: Outer = Outer(inner: bag, n: 1)
    var ys: [][]u8 = produce()
    bag.items = ys
    return o.inner.items[0].len - 65536
` + aggregateCollectionLoopV1,
			wantV2: collectionFieldBirthOverwriteV1,
		},
		{
			name: "field_to_field_move_refused",
			source: aggregateCollectionTypesV1 + `
func step() -> Int uses alloc, mem:
    var bag: Bag = Bag(items: core.collection_new<[]u8>(1))
    var bag2: Bag = Bag(items: core.collection_new<[]u8>(1))
    let a: []u8 = fill()
    bag2.items[0] = a
    bag.items = bag2.items
    return bag.items[0].len - 65536
` + aggregateCollectionLoopV1,
			wantV2: collectionFieldBirthOverwriteV1,
		},
		{
			name: "move_out_to_local_refused",
			source: aggregateCollectionTypesV1 + `
func step() -> Int uses alloc, mem:
    var bag: Bag = Bag(items: core.collection_new<[]u8>(1))
    let a: []u8 = fill()
    bag.items[0] = a
    var zs: [][]u8 = bag.items
    return bag.items[0].len + zs.len - 65537
` + aggregateCollectionLoopV1,
			wantV2: collectionFieldBirthMoveV1 + " ('bag.items')",
		},
		{
			name: "move_out_by_assignment_refused",
			source: aggregateCollectionTypesV1 + `
func step() -> Int uses alloc, mem:
    var bag: Bag = Bag(items: core.collection_new<[]u8>(1))
    var zs: [][]u8 = produce()
    zs = bag.items
    return bag.items.len + zs.len - 2
` + aggregateCollectionLoopV1,
			wantV2: collectionFieldBirthMoveV1,
		},
		{
			name: "nested_literal_birth_refused",
			source: aggregateCollectionTypesV1 + `
func step() -> Int uses alloc, mem:
    var o: Outer = Outer(inner: Bag(items: core.collection_new<[]u8>(1)), n: 1)
    let a: []u8 = fill()
    o.inner.items[0] = a
    return o.inner.items[0].len - 65536
` + aggregateCollectionLoopV1,
			wantV2: collectionFieldBirthPlaceV1 + " (field 'items' of 'Bag')",
		},
		{
			name: "assignment_literal_birth_refused",
			source: aggregateCollectionTypesV1 + `
func step() -> Int uses alloc, mem:
    var ys: [][]u8 = produce()
    var bag: Bag = Bag(items: ys)
    bag = Bag(items: core.collection_new<[]u8>(1))
    return bag.items.len - 1
` + aggregateCollectionLoopV1,
			wantV2: collectionFieldBirthPlaceV1,
		},
		{
			name: "inout_assignment_literal_birth_refused",
			source: aggregateCollectionTypesV1 + `
func reset(b: inout Bag) -> Int uses alloc, mem:
    b = Bag(items: core.collection_new<[]u8>(1))
    return 0
func step() -> Int uses alloc, mem:
    var ys: [][]u8 = produce()
    var bag: Bag = Bag(items: ys)
    let z: Int = reset(bag)
    return bag.items.len - 1 + z
` + aggregateCollectionLoopV1,
			wantV2: collectionFieldBirthPlaceV1,
		},
		{
			name: "enum_payload_birth_refused",
			source: aggregateCollectionTypesV1 + `
func step() -> Int uses alloc, mem:
    let h: Held = Held.some(core.collection_new<[]u8>(1))
    return 0
` + aggregateCollectionLoopV1,
			wantV2: collectionFieldBirthPlaceV1,
		},
		{
			name: "optional_field_birth_refused",
			source: aggregateCollectionOptionalV1 + aggregateCollectionTypesV1 + `
func step() -> Int uses alloc, mem:
    let bag: OB = OB(items: core.collection_new<[]u8>(1))
    return 0
` + aggregateCollectionLoopV1,
			// Optional fields need a guarded release binding even at a direct local birth.
			wantV2: aggregateOptionalCollectionV2 + " (field 'items' of 'OB')",
		},
		{
			name: "return_struct_refused",
			source: aggregateCollectionTypesV1 + `
func mk() -> Bag uses alloc, mem:
    var bag: Bag = Bag(items: core.collection_new<[]u8>(1))
    return bag
func step() -> Int uses alloc, mem:
    let bag: Bag = mk()
    return bag.items.len - 1
` + aggregateCollectionLoopV1,
			wantV2: aggregateCollectionBoundaryV1,
		},
		{
			name: "outer_scope_copy_refused",
			source: aggregateCollectionTypesV1 + `
func step() -> Int uses alloc, mem:
    var k: Int = 1
    var ys: [][]u8 = produce()
    var keep: Bag = Bag(items: ys)
    if k > 0:
        var bag: Bag = Bag(items: core.collection_new<[]u8>(1))
        let a: []u8 = fill()
        bag.items[0] = a
        keep = bag
    return keep.items[0].len - 65536
` + aggregateCollectionLoopV1,
			wantV2: aggregateCollectionScopeV1 + " ('keep' outlives 'bag'",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			parallelSoakV13(t)
			dir := t.TempDir()
			sourcePath := filepath.Join(dir, "main.tetra")
			if err := os.WriteFile(sourcePath, []byte(test.source), 0o644); err != nil {
				t.Fatal(err)
			}
			v2Path := filepath.Join(dir, "v2")
			_, v2Err := compiler.BuildFileWithStatsOpt(
				sourcePath,
				v2Path,
				"linux-x64",
				compiler.BuildOptions{Jobs: 1, MemoryRuntimeV2: true},
			)
			if test.wantV2 != "" {
				if v2Err == nil || !strings.Contains(v2Err.Error(), test.wantV2) {
					t.Fatalf("v2 build error = %v, want %q", v2Err, test.wantV2)
				}
				return
			}
			if v2Err != nil {
				t.Fatalf("v2 build: %v\nsource:\n%s", v2Err, test.source)
			}
			runCollectionFieldBirthCappedV1(t, v2Path)
		})
	}
}

// TestCollectionFieldBirthDropReleasesOnceV1 is the acceptance variant: the
// struct is dropped at the end of each of 100000 calls. The PLIR must bind the
// field-born collection to one release and retire it once, on the single
// exit, and the native run must stay flat under the cap.
func TestCollectionFieldBirthDropReleasesOnceV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	parallelSoakV13(t)
	dir := t.TempDir()
	sourcePath := filepath.Join(dir, "main.tetra")
	if err := os.WriteFile(sourcePath, []byte(collectionFieldBirthDropLoopV1), 0o644); err != nil {
		t.Fatal(err)
	}
	v2Path := filepath.Join(dir, "v2")
	if _, err := compiler.BuildFileWithStatsOpt(
		sourcePath,
		v2Path,
		"linux-x64",
		compiler.BuildOptions{Jobs: 1, MemoryRuntimeV2: true, EmitPLIR: true},
	); err != nil {
		t.Fatalf("v2 build: %v", err)
	}
	assertCollectionFieldBirthReleasedOnceV1(t, v2Path+".plir.json")
	runCollectionFieldBirthCappedV1(t, v2Path)
}

// The default selects admitted V2 field births. Unsupported whole-field
// replacement falls back and keeps the previous diagnostic.
func TestCollectionFieldBirthDefaultLaneV1(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	// Every row is a parallel soak leaf; see parallel_slots_v13_test.go.
	t.Parallel()
	for _, test := range []struct {
		name, source string
		admitted     bool
	}{
		{name: "c24", source: collectionFieldBirthC24V1, admitted: true},
		{name: "drop_loop", source: collectionFieldBirthDropLoopV1, admitted: true},
		{
			name: "whole_reassign",
			source: aggregateCollectionTypesV1 + `
func step() -> Int uses alloc, mem:
    var bag: Bag = Bag(items: core.collection_new<[]u8>(1))
    var ys: [][]u8 = produce()
    let other: Bag = Bag(items: ys)
    bag = other
    return bag.items.len - 2
` + aggregateCollectionLoopV1,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			parallelSoakV13(t)
			dir := t.TempDir()
			sourcePath := filepath.Join(dir, "main.tetra")
			if err := os.WriteFile(sourcePath, []byte(test.source), 0o644); err != nil {
				t.Fatal(err)
			}
			binaryPath := filepath.Join(dir, "default")
			_, err := compiler.BuildFileWithStatsOpt(
				sourcePath,
				binaryPath,
				"linux-x64",
				compiler.BuildOptions{Jobs: 1},
			)
			if test.admitted {
				if err != nil {
					t.Fatalf("selected V2 default build: %v", err)
				}
				runCollectionFieldBirthCappedV1(t, binaryPath)
				return
			}
			if err == nil || !strings.Contains(err.Error(), collectionFieldBirthDefaultV1) {
				t.Fatalf("default build error = %v, want %q", err, collectionFieldBirthDefaultV1)
			}
		})
	}
}

func runCollectionFieldBirthCappedV1(t *testing.T, binaryPath string) {
	t.Helper()
	const maxResidentKB = 64 * 1024
	runSoakRSSV13(t, t.Name(), binaryPath, 1600000, maxResidentKB)
}

func assertCollectionFieldBirthReleasedOnceV1(t *testing.T, reportPath string) {
	t.Helper()
	raw, err := os.ReadFile(reportPath)
	if err != nil {
		t.Fatalf("read PLIR report: %v", err)
	}
	var report struct {
		Funcs []struct {
			Name            string `json:"name"`
			ReleaseBindings []struct {
				ID       string `json:"id"`
				ValueID  string `json:"value_id"`
				TypeName string `json:"type_name"`
			} `json:"release_bindings"`
			CleanupPlan []struct {
				Kind             string `json:"kind"`
				OwnerPath        string `json:"owner_path"`
				ReleaseBindingID string `json:"release_binding_id"`
			} `json:"cleanup_plan"`
		} `json:"funcs"`
	}
	if err := json.Unmarshal(raw, &report); err != nil {
		t.Fatalf("parse PLIR report: %v", err)
	}
	for _, function := range report.Funcs {
		if function.Name != "step" {
			continue
		}
		bindingID := ""
		for _, binding := range function.ReleaseBindings {
			if binding.ValueID != "alloc_intent:bag.items" {
				continue
			}
			if bindingID != "" || binding.TypeName != "[][]u8" {
				t.Fatalf("field birth bindings = %+v", function.ReleaseBindings)
			}
			bindingID = binding.ID
		}
		if bindingID == "" {
			t.Fatalf("no release binding for the field birth: %+v", function.ReleaseBindings)
		}
		releases := 0
		for _, item := range function.CleanupPlan {
			if item.ReleaseBindingID != bindingID {
				continue
			}
			if item.Kind != "owned_value" || item.OwnerPath != "bag.items" {
				t.Fatalf("field birth cleanup item = %+v", item)
			}
			releases++
		}
		if releases != 1 {
			t.Fatalf(
				"field birth released %d times, want once: %+v",
				releases,
				function.CleanupPlan,
			)
		}
		return
	}
	t.Fatal("PLIR report is missing step")
}
