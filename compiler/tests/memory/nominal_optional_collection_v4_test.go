package memory_test

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"tetra_language/compiler"
	"tetra_language/compiler/internal/testkit"
)

func TestNominalOptionalBoundedTakeNativeV4(t *testing.T) {
	t.Parallel()
	const source = `struct Packet:
    bytes: []u8
func first() -> []u8 uses alloc, mem:
    return core.make_u8(11)
func second() -> []u8 uses alloc, mem:
    return core.make_u8(17)
func take_slot(flag: Bool) -> Int uses alloc, mem:
    var items: [](Packet?) = core.collection_new<Packet?>(4)
    let left: Packet? = Packet(bytes: first())
    items[1] = left
    let right: Packet? = Packet(bytes: second())
    items[3] = right
    var selected: Int = 1
    if flag:
        selected = 3
    let picked: Int = selected
    let taken: Packet? = items[picked]
    var length: Int = 2
    if let view = taken:
        length = view.bytes.len
    return length
func main() -> Int uses alloc, mem, capability, io:
    unsafe:
        let cap: cap.io = core.cap_io()
        return take_slot(core.fs_exists(%q, cap))
`
	requireNominalOptionalBoundedNativeV4(t, source, 3)
}

func TestNominalOptionalBoundedRefillNativeV4(t *testing.T) {
	t.Parallel()
	const source = `struct Packet:
    bytes: []u8
func first() -> []u8 uses alloc, mem:
    return core.make_u8(11)
func second() -> []u8 uses alloc, mem:
    return core.make_u8(17)
func fresh() -> []u8 uses alloc, mem:
    return core.make_u8(23)
func take_slot(flag: Bool) -> Int uses alloc, mem:
    var items: [](Packet?) = core.collection_new<Packet?>(4)
    let left: Packet? = Packet(bytes: first())
    items[1] = left
    let right: Packet? = Packet(bytes: second())
    items[3] = right
    var selected: Int = 1
    if flag:
        selected = 3
    let picked: Int = selected
    let taken: Packet? = items[picked]
    let incoming: Packet? = Packet(bytes: fresh())
    items[picked] = incoming
    var length: Int = 2
    if let view = taken:
        length = view.bytes.len
    return length
func main() -> Int uses alloc, mem, capability, io:
    unsafe:
        let cap: cap.io = core.cap_io()
        return take_slot(core.fs_exists(%q, cap))
`
	requireNominalOptionalBoundedNativeV4(t, source, 4)
}

func TestNominalOptionalBoundedMixedTakeNativeV4(t *testing.T) {
	t.Parallel()
	const source = `struct Packet:
    bytes: []u8
func first() -> []u8 uses alloc, mem:
    return core.make_u8(11)
func fresh() -> []u8 uses alloc, mem:
    return core.make_u8(23)
func take_slot(flag: Bool) -> Int uses alloc, mem:
    var items: [](Packet?) = core.collection_new<Packet?>(4)
%s%s    var selected: Int = 1
    if flag:
        selected = 3
    let picked: Int = selected
    let taken: Packet? = items[picked]
%s    var length: Int = 2
    if let view = taken:
        length = view.bytes.len
    return length
func main() -> Int uses alloc, mem, capability, io:
    unsafe:
        let cap: cap.io = core.cap_io()
        return take_slot(core.fs_exists(%%q, cap))
`
	const present = `    let present: Packet? = Packet(bytes: first())
    items[1] = present
`
	const absent = `    let absent: Packet? = none
    items[3] = absent
`
	const refill = `    let incoming: Packet? = Packet(bytes: fresh())
    items[picked] = incoming
`
	t.Run("take", func(t *testing.T) {
		requireNominalOptionalSelectedNativeV4(t, fmt.Sprintf(source, present, absent, ""),
			nominalOptionalNativePathV4{"present", 11, 2}, nominalOptionalNativePathV4{"none", 2, 2})
	})
	t.Run("refill", func(t *testing.T) {
		requireNominalOptionalSelectedNativeV4(t, fmt.Sprintf(source, absent, present, refill),
			nominalOptionalNativePathV4{"present", 11, 3}, nominalOptionalNativePathV4{"none", 2, 3})
	})
}

type nominalOptionalNativePathV4 struct {
	name   string
	exit   int
	owners uint64
}

func requireNominalOptionalBoundedNativeV4(t *testing.T, source string, owners uint64) {
	t.Helper()
	requireNominalOptionalSelectedNativeV4(t, source,
		nominalOptionalNativePathV4{"left", 11, owners}, nominalOptionalNativePathV4{"right", 17, owners})
}

func requireNominalOptionalSelectedNativeV4(
	t *testing.T, source string, noMarker, hasMarker nominalOptionalNativePathV4,
) {
	t.Helper()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("Linux x64 Memory V2")
	}
	for _, route := range []struct {
		name   string
		policy compiler.MemoryRuntimePolicy
	}{
		{"auto", compiler.MemoryRuntimeAuto},
		{"v2", compiler.MemoryRuntimeV2},
	} {
		t.Run(route.name, func(t *testing.T) {
			dir := t.TempDir()
			selector := filepath.Join(dir, "select-branch")
			input, output := filepath.Join(dir, "main.tetra"), filepath.Join(dir, "take-slot")
			if err := os.WriteFile(input, []byte(fmt.Sprintf(source, selector)), 0o600); err != nil {
				t.Fatal(err)
			}
			buildNominalOptionalCollectionNativeV4(t, input, output, route.name, route.policy)
			t.Run(noMarker.name, func(t *testing.T) {
				testkit.RequireGlobalOwnedNativeReleaseV7(t, output, noMarker.exit, noMarker.owners)
			})
			t.Run(hasMarker.name, func(t *testing.T) {
				if err := os.WriteFile(selector, nil, 0o600); err != nil {
					t.Fatal(err)
				}
				testkit.RequireGlobalOwnedNativeReleaseV7(t, output, hasMarker.exit, hasMarker.owners)
			})
		})
	}
}

func TestNominalOptionalRefillNativeV4(t *testing.T) {
	t.Parallel()
	const source = `struct Packet:
    bytes: []u8
func first() -> []u8 uses alloc, mem:
    return core.make_u8(11)
func second() -> []u8 uses alloc, mem:
    return core.make_u8(17)
func main() -> Int uses alloc, mem:
    var items: [](Packet?) = core.collection_new<Packet?>(3)
    let present: Packet? = Packet(bytes: first())
    items[1] = present
    let taken: Packet? = items[1]
    let incoming: Packet? = Packet(bytes: second())
    items[1] = incoming
    var length: Int = 3
    if let view = taken:
        length = view.bytes.len
    return length
`
	requireNominalOptionalCollectionNativeExitV4(t, source, 3, 11)
}

func TestNominalOptionalTakenLocalObservationNativeV4(t *testing.T) {
	t.Parallel()
	const source = `struct Packet:
    bytes: []u8
func fill() -> []u8 uses alloc, mem:
    return core.make_u8(11)
func main() -> Int uses alloc, mem:
    var items: [](Packet?) = core.collection_new<Packet?>(3)
    let present: Packet? = Packet(bytes: fill())
    items[1] = present
    let taken: Packet? = items[1]
    var length: Int = 3
    if let view = taken:
        length = view.bytes.len
    return length
`
	requireNominalOptionalCollectionNativeExitV4(t, source, 2, 11)
}

func TestNominalOptionalTakeNativeV4(t *testing.T) {
	t.Parallel()
	const source = `struct Packet:
    bytes: []u8
func fill() -> []u8 uses alloc, mem:
    return core.make_u8(4)
func main() -> Int uses alloc, mem:
    var items: [](Packet?) = core.collection_new<Packet?>(3)
    let present: Packet? = Packet(bytes: fill())
    items[1] = present
    let taken: Packet? = items[1]
    return 7
`
	requireNominalOptionalCollectionNativeExitV4(t, source, 2, 7)
}

func TestNominalOptionalCollectionNativeV4(t *testing.T) {
	t.Parallel()
	const source = `struct Packet:
    bytes: []u8
func fill() -> []u8 uses alloc, mem:
    return core.make_u8(4)
func main() -> Int uses alloc, mem:
    var items: [](Packet?) = core.collection_new<Packet?>(2)
    let present: Packet? = Packet(bytes: fill())
    items[0] = present
    let empty: Packet? = none
    items[1] = empty
    return items.len - 2
`
	requireNominalOptionalCollectionNativeV4(t, source, 2)
}

func TestNominalOptionalConditionalCollectionNativeV4(t *testing.T) {
	t.Parallel()
	const source = `struct Packet:
    bytes: []u8
func fill() -> []u8 uses alloc, mem:
    return core.make_u8(4)
func select_slot(flag: Bool) -> Int uses alloc, mem:
    var items: [](Packet?) = core.collection_new<Packet?>(1)
    if flag:
        let present: Packet? = Packet(bytes: fill())
        items[0] = present
    else:
        let empty: Packet? = none
        items[0] = empty
    return items.len - 1
func main() -> Int uses alloc, mem:
    return select_slot(%t)
`
	for _, entry := range []struct {
		name   string
		flag   bool
		owners uint64
	}{
		{"present", true, 2},
		{"none", false, 1},
	} {
		t.Run(entry.name, func(t *testing.T) {
			requireNominalOptionalCollectionNativeV4(t, fmt.Sprintf(source, entry.flag), entry.owners)
		})
	}
}

func TestNominalOptionalRetirementNativeV4(t *testing.T) {
	t.Parallel()
	const source = `struct Packet:
    bytes: []u8
func fill() -> []u8 uses alloc, mem:
    return core.make_u8(4)
func main() -> Int uses alloc, mem:
    var items: [](Packet?) = core.collection_new<Packet?>(1)
    let present: Packet? = Packet(bytes: fill())
    items[0] = present
    let empty: Packet? = none
    items[0] = empty
    return items.len - 1
`
	requireNominalOptionalCollectionNativeV4(t, source, 2)
}

func TestNominalOptionalPresentReplacementNativeV4(t *testing.T) {
	t.Parallel()
	const source = `struct Packet:
    bytes: []u8
func first() -> []u8 uses alloc, mem:
    return core.make_u8(4)
func second() -> []u8 uses alloc, mem:
    return core.make_u8(7)
func main() -> Int uses alloc, mem:
    var items: [](Packet?) = core.collection_new<Packet?>(1)
    let old: Packet? = Packet(bytes: first())
    items[0] = old
    let next: Packet? = Packet(bytes: second())
    items[0] = next
    return items.len - 1
`
	requireNominalOptionalCollectionNativeV4(t, source, 3)
}

func TestNominalOptionalTwoLiveSlotsNativeV4(t *testing.T) {
	t.Parallel()
	const source = `struct Packet:
    bytes: []u8
func first() -> []u8 uses alloc, mem:
    return core.make_u8(4)
func second() -> []u8 uses alloc, mem:
    return core.make_u8(7)
func main() -> Int uses alloc, mem:
    var items: [](Packet?) = core.collection_new<Packet?>(2)
    let left: Packet? = Packet(bytes: first())
    items[0] = left
    let right: Packet? = Packet(bytes: second())
    items[1] = right
    return items.len - 2
`
	requireNominalOptionalCollectionNativeV4(t, source, 3)
}

func TestNominalOptionalInitializationNativeV4(t *testing.T) {
	t.Parallel()
	const source = `struct Packet:
    bytes: []u8
func first() -> []u8 uses alloc, mem:
    return core.make_u8(4)
func second() -> []u8 uses alloc, mem:
    return core.make_u8(7)
func main() -> Int uses alloc, mem:
    var items: [](Packet?) = core.collection_new<Packet?>(3)
    let left: Packet? = Packet(bytes: first())
    items[2] = left
    let gap: Packet? = none
    items[0] = gap
    let right: Packet? = Packet(bytes: second())
    items[1] = right
    return items.len - 3
`
	requireNominalOptionalCollectionNativeV4(t, source, 3)
}

func TestNominalOptionalStructuralPartialInitializationNativeV4(t *testing.T) {
	t.Parallel()
	const source = `struct Packet:
    bytes: []u8
func first() -> []u8 uses alloc, mem:
    return core.make_u8(4)
func second() -> []u8 uses alloc, mem:
    return core.make_u8(7)
func main() -> Int uses alloc, mem:
    var items: [](Packet?) = core.collection_new<Packet?>(6)
    let left: Packet? = Packet(bytes: first())
    items[4] = left
    let empty: Packet? = none
    items[1] = empty
    let right: Packet? = Packet(bytes: second())
    items[3] = right
    return items.len - 6
`
	requireNominalOptionalCollectionNativeV4(t, source, 3)
}

func TestNominalOptionalMemberObservationNativeV4(t *testing.T) {
	t.Parallel()
	const source = `struct Packet:
    bytes: []u8
func fresh() -> []u8 uses alloc, mem:
    return core.make_u8(7)
func main() -> Int uses alloc, mem:
    var items: [](Packet?) = core.collection_new<Packet?>(4)
    let present: Packet? = Packet(bytes: fresh())
    items[2] = present
    var length: Int = 0
    if let view = items[2]:
        length = view.bytes.len
    return length
`
	requireNominalOptionalCollectionNativeExitV4(t, source, 2, 7)
}

func TestNominalOptionalConditionalTakeNativeV4(t *testing.T) {
	t.Parallel()
	const source = `struct Packet:
    bytes: []u8
func fresh() -> []u8 uses alloc, mem:
    return core.make_u8(7)
func take_slot(flag: Bool) -> Int uses alloc, mem:
    var items: [](Packet?) = core.collection_new<Packet?>(1)
    if flag:
        let present: Packet? = Packet(bytes: fresh())
        items[0] = present
    else:
        let empty: Packet? = none
        items[0] = empty
    let taken: Packet? = items[0]
    var length: Int = 3
    if let view = taken:
        length = view.bytes.len
    return length
func main() -> Int uses alloc, mem, capability, io:
    unsafe:
        let cap: cap.io = core.cap_io()
        return take_slot(core.fs_exists(%q, cap))
`
	requireNominalOptionalConditionalTakeNativeV4(t, source, 2, 1)
}

func TestNominalOptionalConditionalRefillNativeV4(t *testing.T) {
	t.Parallel()
	const source = `struct Packet:
    bytes: []u8
func original() -> []u8 uses alloc, mem:
    return core.make_u8(7)
func fresh() -> []u8 uses alloc, mem:
    return core.make_u8(11)
func take_slot(flag: Bool) -> Int uses alloc, mem:
    var items: [](Packet?) = core.collection_new<Packet?>(1)
    if flag:
        let present: Packet? = Packet(bytes: original())
        items[0] = present
    else:
        let empty: Packet? = none
        items[0] = empty
    let taken: Packet? = items[0]
    let incoming: Packet? = Packet(bytes: fresh())
    items[0] = incoming
    var length: Int = 3
    if let view = taken:
        length = view.bytes.len
    return length
func main() -> Int uses alloc, mem, capability, io:
    unsafe:
        let cap: cap.io = core.cap_io()
        return take_slot(core.fs_exists(%q, cap))
`
	requireNominalOptionalConditionalTakeNativeV4(t, source, 3, 2)
}

func requireNominalOptionalConditionalTakeNativeV4(
	t *testing.T, source string, presentOwners, noneOwners uint64,
) {
	t.Helper()
	requireNominalOptionalSelectedNativeV4(t, source,
		nominalOptionalNativePathV4{"none", 3, noneOwners},
		nominalOptionalNativePathV4{"present", 7, presentOwners})
}

func TestNominalOptionalConditionalObservationNativeV4(t *testing.T) {
	t.Parallel()
	const source = `struct Packet:
    bytes: []u8
func fresh() -> []u8 uses alloc, mem:
    return core.make_u8(7)
func read_slot(flag: Bool) -> Int uses alloc, mem:
    var items: [](Packet?) = core.collection_new<Packet?>(1)
    if flag:
        let present: Packet? = Packet(bytes: fresh())
        items[0] = present
    else:
        let empty: Packet? = none
        items[0] = empty
    var length: Int = 3
    if let view = items[0]:
        length = view.bytes.len
    return length
func main() -> Int uses alloc, mem:
    return read_slot(%t)
`
	for _, path := range []struct {
		name   string
		flag   bool
		owners uint64
		exit   int
	}{
		{"present", true, 2, 7},
		{"none", false, 1, 3},
	} {
		t.Run(path.name, func(t *testing.T) {
			requireNominalOptionalCollectionNativeExitV4(
				t, fmt.Sprintf(source, path.flag), path.owners, path.exit,
			)
		})
	}
}

func TestNominalOptionalStructuralObservationNativeV4(t *testing.T) {
	t.Parallel()
	const source = `struct Packet:
    bytes: []u8
func first() -> []u8 uses alloc, mem:
    return core.make_u8(4)
func second() -> []u8 uses alloc, mem:
    return core.make_u8(7)
func main() -> Int uses alloc, mem:
    var items: [](Packet?) = core.collection_new<Packet?>(6)
    let left: Packet? = Packet(bytes: first())
    items[4] = left
    let empty: Packet? = none
    items[1] = empty
    let right: Packet? = Packet(bytes: second())
    items[3] = right
    var length: Int = 3
    if let view = items[%d]:
        length = view.bytes.len
    return length
`
	for _, site := range []struct {
		name       string
		slot, exit int
	}{
		{"present", 3, 7},
		{"none", 1, 3},
	} {
		t.Run(site.name, func(t *testing.T) {
			requireNominalOptionalCollectionNativeExitV4(
				t, fmt.Sprintf(source, site.slot), 3, site.exit,
			)
		})
	}
}

func TestNominalOptionalBoundedReadIndexNativeV4(t *testing.T) {
	t.Parallel()
	const source = `struct Packet:
    bytes: []u8
func first() -> []u8 uses alloc, mem:
    return core.make_u8(4)
func second() -> []u8 uses alloc, mem:
    return core.make_u8(7)
func read_slot(flag: Bool) -> Int uses alloc, mem:
    var items: [](Packet?) = core.collection_new<Packet?>(6)
    let left: Packet? = Packet(bytes: first())
    items[4] = left
    let empty: Packet? = none
    items[1] = empty
    let right: Packet? = Packet(bytes: second())
    items[3] = right
    var selected: Int = 1
    if flag:
        selected = 3
    var length: Int = 2
    if let view = items[selected]:
        length = view.bytes.len
    return length
func main() -> Int uses alloc, mem:
    return read_slot(%t)
`
	for _, site := range []struct {
		name string
		flag bool
		exit int
	}{
		{"present", true, 7},
		{"none", false, 2},
	} {
		t.Run(site.name, func(t *testing.T) {
			requireNominalOptionalCollectionNativeExitV4(
				t, fmt.Sprintf(source, site.flag), 3, site.exit,
			)
		})
	}
}

func requireNominalOptionalCollectionNativeV4(t *testing.T, source string, owners uint64) {
	t.Helper()
	requireNominalOptionalCollectionNativeExitV4(t, source, owners, 0)
}

func requireNominalOptionalCollectionNativeExitV4(
	t *testing.T, source string, owners uint64, exit int,
) {
	t.Helper()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("Linux x64 Memory V2")
	}
	dir := t.TempDir()
	input := filepath.Join(dir, "main.tetra")
	if err := os.WriteFile(input, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, route := range []struct {
		name   string
		policy compiler.MemoryRuntimePolicy
	}{
		{"auto", compiler.MemoryRuntimeAuto},
		{"v2", compiler.MemoryRuntimeV2},
	} {
		t.Run(route.name, func(t *testing.T) {
			output := filepath.Join(dir, route.name)
			buildNominalOptionalCollectionNativeV4(t, input, output, route.name, route.policy)
			testkit.RequireGlobalOwnedNativeReleaseV7(t, output, exit, owners)
		})
	}
}

func buildNominalOptionalCollectionNativeV4(
	t *testing.T, input, output, route string, policy compiler.MemoryRuntimePolicy,
) {
	t.Helper()
	stats, err := compiler.BuildFileWithStatsOpt(input, output, "linux-x64", compiler.BuildOptions{
		Jobs: 1, MemoryRuntimePolicy: policy, ReleaseOptimize: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if stats == nil || stats.MemoryRuntimeSelection == nil {
		t.Fatal("missing native Memory selection")
	}
	selection := stats.MemoryRuntimeSelection
	if selection.SelectedRoute != "v2" || selection.V2Refusal != "" ||
		selection.RequestedPolicy != route {
		t.Fatalf("native Memory selection: %+v", selection)
	}
	t.Logf("requested=%s selected=%s no fallback",
		selection.RequestedPolicy, selection.SelectedRoute)
}
