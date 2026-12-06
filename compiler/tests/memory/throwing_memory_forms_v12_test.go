package memory_test

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"

	compiler "tetra_language/compiler"
	"tetra_language/compiler/internal/testkit"
)

const throwingHeapFillV12 = `func fill() -> []u8 uses alloc, mem:
    var bytes: []u8 = core.make_u8(1048576)
    var offset: Int = 0
    while offset < bytes.len:
        bytes[offset] = 7
        offset = offset + 4096
    return bytes
func make(fail: Bool) -> []u8 throws Fault uses alloc, mem:
    if fail:
        throw Fault.failed
    return fill()
`

func throwingHeapEnumConstructionV12(iterations int, fail bool) string {
	return fmt.Sprintf(`enum Fault:
    case failed
enum Frame:
    case empty
    case pair([]u8, []u8)
%sfunc step(fail: Bool) -> Int throws Fault uses alloc, mem:
    let frame: Frame = Frame.pair(fill(), try make(fail))
    match frame:
    case Frame.pair(first, second):
        return first.len + second.len - 2097152
    case Frame.empty:
        return 1
func main() -> Int uses alloc, mem:
    var index: Int = 0
    while index < %d:
        let status: Int = catch step(%t):
        case Fault.failed:
            0
        if status != 0:
            return 1
        index = index + 1
    return 0
`, throwingHeapFillV12, iterations, fail)
}

func throwingHeapEnumReplacementV12(iterations int, fail bool) string {
	return fmt.Sprintf(`enum Fault:
    case failed
enum Frame:
    case empty
    case pair([]u8, []u8)
%sfunc step(fail: Bool) -> Int throws Fault uses alloc, mem:
    var frame: Frame = Frame.pair(fill(), fill())
    frame = Frame.pair(fill(), try make(fail))
    match frame:
    case Frame.pair(first, second):
        return first.len + second.len - 2097152
    case Frame.empty:
        return 1
func main() -> Int uses alloc, mem:
    var index: Int = 0
    while index < %d:
        let status: Int = catch step(%t):
        case Fault.failed:
            0
        if status != 0:
            return 1
        index = index + 1
    return 0
`, throwingHeapFillV12, iterations, fail)
}

func throwingHeapOptionalConstructionV12(iterations int, fail bool) string {
	return fmt.Sprintf(`enum Fault:
    case failed
struct Pair:
    first: []u8
    second: []u8
%sfunc step(fail: Bool) -> Int throws Fault uses alloc, mem:
    let frame: Pair? = Pair(first: fill(), second: try make(fail))
    if let current = frame:
        return current.first.len + current.second.len - 2097152
    return 1
func main() -> Int uses alloc, mem:
    var index: Int = 0
    while index < %d:
        let status: Int = catch step(%t):
        case Fault.failed:
            0
        if status != 0:
            return 1
        index = index + 1
    return 0
`, throwingHeapFillV12, iterations, fail)
}

func throwingStringPackReductionV12(iterations, mode int) string {
	payload := strings.Repeat("x", 1<<20)
	return fmt.Sprintf(`enum Fault:
    case failed
struct Box<T>:
    value: T
func maybe_text_throw(text: String, fail: Bool) -> String? throws Fault:
    if fail:
        throw Fault.failed
    let out: String? = text
    return out
func id_throw<T>(value: T, fail: Bool) -> T throws Fault:
    if fail:
        throw Fault.failed
    return value
func step(mode: Int) -> Int throws Fault uses alloc, mem:
    let input: String = "%s".copy()
    let maybe: String? = try maybe_text_throw("abc", mode == 1)
    if let unwrapped = maybe:
        let box: Box<String> = Box<String>(value: try id_throw(input, mode == 2))
        return box.value.len + unwrapped.len - 1048579
    return 1
func main() -> Int uses alloc, mem:
    var index: Int = 0
    while index < %d:
        let status: Int = catch step(%d):
        case Fault.failed:
            0
        if status != 0:
            return 1
        index = index + 1
    return 0
`, payload, iterations, mode)
}

func throwingStringGenericBirthV12(iterations int, fail bool) string {
	payload := strings.Repeat("x", 1<<20)
	return fmt.Sprintf(`enum Fault:
    case failed
struct Box<T>:
    value: T
struct Pair:
    first: String
    second: Box<String>
func make(fail: Bool) -> String throws Fault uses alloc, mem:
    if fail:
        throw Fault.failed
    return "%s".copy()
func step(fail: Bool) -> Int throws Fault uses alloc, mem:
    let pair: Pair = Pair(
        first: "%s".copy(),
        second: Box<String>(value: try make(fail)),
    )
    return pair.first.len + pair.second.value.len - 2097152
func main() -> Int uses alloc, mem:
    var index: Int = 0
    while index < %d:
        let status: Int = catch step(%t):
        case Fault.failed:
            0
        if status != 0:
            return 1
        index = index + 1
    return 0
`, payload, payload, iterations, fail)
}

func throwingConsumeArgumentAnchorV12(iterations int, fail bool) string {
	return fmt.Sprintf(`enum Fault:
    case failed
%sfunc count(value: consume []u8) -> Int:
    return value.len
func work(fail: Bool) -> Int throws Fault uses alloc, mem:
    return count(try make(fail)) - 1048576
func main() -> Int uses alloc, mem:
    var index: Int = 0
    while index < %d:
        let status: Int = catch work(%t):
        case Fault.failed:
            0
        if status != 0:
            return 1
        index = index + 1
    return 0
`, throwingHeapFillV12, iterations, fail)
}

func throwingOwnedStringCatchV12(iterations int, fail bool) string {
	payload := strings.Repeat("x", 65536)
	return fmt.Sprintf(`enum Fault:
    case failed
func make(fail: Bool) -> String throws Fault uses alloc, mem:
    if fail:
        throw Fault.failed
    return "%s".copy()
func work(fail: Bool) -> Int uses alloc, mem:
    let text: String = catch make(fail):
    case Fault.failed:
        "%s".copy()
    return text.len - 65536
func main() -> Int uses alloc, mem:
    var index: Int = 0
    while index < %d:
        let status: Int = work(%t)
        if status != 0:
            return 1
        index = index + 1
    return 0
`, payload, payload, iterations, fail)
}

func throwingOptionalStringTransportV12(iterations int, fail bool) string {
	payload := strings.Repeat("x", 65536)
	return fmt.Sprintf(`enum Fault:
    case failed
struct Box<T>:
    value: T
func make(fail: Bool) -> String? throws Fault uses alloc, mem:
    let text: String = "%s".copy()
    if fail:
        throw Fault.failed
    let value: String? = text
    return value
func work(fail: Bool) -> Int throws Fault uses alloc, mem:
    let box: Box<String?> = Box<String?>(value: try make(fail))
    if let text = box.value:
        return text.len - 65536
    return 1
func main() -> Int uses alloc, mem:
    var index: Int = 0
    while index < %d:
        let status: Int = catch work(%t):
        case Fault.failed:
            0
        if status != 0:
            return 1
        index = index + 1
    return 0
`, payload, iterations, fail)
}

func throwingOptionalReplacementV12(iterations int, fail bool) string {
	return fmt.Sprintf(`enum Fault:
    case failed
struct Pair:
    first: []u8
    second: []u8
%sfunc work(fail: Bool) -> Int throws Fault uses alloc, mem:
    var frame: Pair? = Pair(first: fill(), second: fill())
    frame = Pair(first: fill(), second: try make(fail))
    if let value = frame:
        return value.first.len + value.second.len - 2097152
    return 1
func main() -> Int uses alloc, mem:
    var index: Int = 0
    while index < %d:
        let status: Int = catch work(%t):
        case Fault.failed:
            0
        if status != 0:
            return 1
        index = index + 1
    return 0
`, throwingHeapFillV12, iterations, fail)
}

func throwingNestedDirectOwnerV12(iterations int, fail bool) string {
	return fmt.Sprintf(`enum Fault:
    case failed
struct Inner:
    bytes: []u8
enum Frame:
    case packet([]u8, Inner, []u8)
    case empty
%sfunc work(fail: Bool) -> Int throws Fault uses alloc, mem:
    let frame: Frame = Frame.packet(
        fill(), Inner(bytes: fill()), try make(fail)
    )
    match frame:
    case Frame.packet(first, inner, last):
        return first.len + inner.bytes.len + last.len - 3145728
    case Frame.empty:
        return 1
func main() -> Int uses alloc, mem:
    var index: Int = 0
    while index < %d:
        let status: Int = catch work(%t):
        case Fault.failed:
            0
        if status != 0:
            return 1
        index = index + 1
    return 0
`, throwingHeapFillV12, iterations, fail)
}

func throwingReleaseBearingErrorV12(iterations int, fail bool) string {
	return fmt.Sprintf(`enum Fault:
    case bytes([]u8)
enum Frame:
    case empty
    case pair([]u8, []u8)
func fill() -> []u8 uses alloc, mem:
    var bytes: []u8 = core.make_u8(1048576)
    var offset: Int = 0
    while offset < bytes.len:
        bytes[offset] = 7
        offset = offset + 4096
    return bytes
func make(fail: Bool) -> []u8 throws Fault uses alloc, mem:
    if fail:
        throw Fault.bytes(fill())
    return fill()
func step(fail: Bool) -> Int throws Fault uses alloc, mem:
    let frame: Frame = Frame.pair(fill(), try make(fail))
    match frame:
    case Frame.pair(first, second):
        return first.len + second.len - 2097152
    case Frame.empty:
        return 1
func main() -> Int uses alloc, mem:
    var index: Int = 0
    while index < %d:
        let status: Int = catch step(%t):
        case Fault.bytes(bytes):
            bytes.len - 1048576
        if status != 0:
            return 1
        index = index + 1
    return 0
`, iterations, fail)
}

func throwingMemoryScratchV12(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("test source path is unavailable")
	}
	root := filepath.Clean(filepath.Join(filepath.Dir(file), "../../.."))
	dir := filepath.Join(root, ".cache", "throwing-memory-forms-v12")
	if session := os.Getenv("W3_SESSION"); session != "" {
		// W3 sessions may be nested labels such as "w13/lane".
		if !filepath.IsLocal(session) {
			t.Fatal("invalid test session")
		}
		dir = filepath.Join(
			root, ".cache", "memory-w3-20261011", session, "wave12", "native-tests",
		)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

// The catch_none_optional_owner row that this file kept refused now runs
// natively in TestThrowingOptionalCatchNativeV14.

type throwingMemoryGroupV12 uint8

const (
	throwingEnumConstructionV12 throwingMemoryGroupV12 = iota + 1
	throwingEnumReplacementSuccessV12
	throwingEnumReplacementFailureV12
	throwingOptionalFormsV12
	throwingStringFormsV12
	throwingOwnerFormsV12
)

func TestThrowingMemoryFormsNativeV12(t *testing.T) {
	testThrowingMemoryFormsNativeV12(t, throwingEnumConstructionV12)
}

func TestThrowingMemoryFormsReplacementSuccessNativeV12(t *testing.T) {
	testThrowingMemoryFormsNativeV12(t, throwingEnumReplacementSuccessV12)
}

func TestThrowingMemoryFormsReplacementFailureNativeV12(t *testing.T) {
	testThrowingMemoryFormsNativeV12(t, throwingEnumReplacementFailureV12)
}

func TestThrowingMemoryFormsOptionalNativeV12(t *testing.T) {
	testThrowingMemoryFormsNativeV12(t, throwingOptionalFormsV12)
}

func TestThrowingMemoryFormsStringNativeV12(t *testing.T) {
	testThrowingMemoryFormsNativeV12(t, throwingStringFormsV12)
}

func TestThrowingMemoryFormsOwnershipNativeV12(t *testing.T) {
	testThrowingMemoryFormsNativeV12(t, throwingOwnerFormsV12)
}

// Keep both iteration counts for a mode in one shard so they can compare peaks.
func testThrowingMemoryFormsNativeV12(t *testing.T, group throwingMemoryGroupV12) {
	t.Helper()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native throwing memory evidence requires linux-x64")
	}
	// Every row is a parallel soak leaf; see parallel_slots_v13_test.go. The
	// counters below change only while a leaf holds the in-process lock.
	t.Parallel()
	type modeV12 struct {
		name   string
		value  int
		births func(int) uint64
	}
	type familyV12 struct {
		name       string
		source     func(int, int) string
		modes      []modeV12
		group      throwingMemoryGroupV12
		throwGroup throwingMemoryGroupV12
	}
	heapModes := func(success, failure int) []modeV12 {
		return []modeV12{
			{name: "success", births: func(iterations int) uint64 {
				return uint64(success * iterations)
			}},
			{name: "throw", value: 1, births: func(iterations int) uint64 {
				return uint64(failure * iterations)
			}},
		}
	}
	families := []familyV12{
		{
			name:  "enum_construction",
			group: throwingEnumConstructionV12,
			source: func(iterations, mode int) string {
				return throwingHeapEnumConstructionV12(iterations, mode != 0)
			},
			modes: heapModes(2, 1),
		},
		{
			name:       "enum_replacement",
			group:      throwingEnumReplacementSuccessV12,
			throwGroup: throwingEnumReplacementFailureV12,
			source: func(iterations, mode int) string {
				return throwingHeapEnumReplacementV12(iterations, mode != 0)
			},
			modes: heapModes(4, 3),
		},
		{
			name:  "optional_construction",
			group: throwingOptionalFormsV12,
			source: func(iterations, mode int) string {
				return throwingHeapOptionalConstructionV12(iterations, mode != 0)
			},
			modes: heapModes(2, 1),
		},
		{
			name:  "string_nested_generic_birth",
			group: throwingStringFormsV12,
			source: func(iterations, mode int) string {
				return throwingStringGenericBirthV12(iterations, mode != 0)
			},
			modes: heapModes(2, 1),
		},
		{
			name:   "string_optional_generic",
			group:  throwingOwnerFormsV12,
			source: throwingStringPackReductionV12,
			modes: []modeV12{
				{name: "success", births: func(iterations int) uint64 {
					return uint64(iterations)
				}},
				{name: "optional_throw", value: 1, births: func(iterations int) uint64 {
					return uint64(iterations)
				}},
				{name: "generic_throw", value: 2, births: func(iterations int) uint64 {
					return uint64(iterations)
				}},
			},
		},
		{
			name:  "consume_argument_anchor",
			group: throwingOwnerFormsV12,
			source: func(iterations, mode int) string {
				return throwingConsumeArgumentAnchorV12(iterations, mode != 0)
			},
			modes: heapModes(1, 0),
		},
		{
			name:  "owned_String_catch",
			group: throwingStringFormsV12,
			source: func(iterations, mode int) string {
				return throwingOwnedStringCatchV12(iterations, mode != 0)
			},
			modes: heapModes(1, 1),
		},
		{
			name:  "optional_String_transport",
			group: throwingStringFormsV12,
			source: func(iterations, mode int) string {
				return throwingOptionalStringTransportV12(iterations, mode != 0)
			},
			modes: heapModes(1, 1),
		},
		{
			name:  "optional_struct_replacement",
			group: throwingOptionalFormsV12,
			source: func(iterations, mode int) string {
				return throwingOptionalReplacementV12(iterations, mode != 0)
			},
			modes: heapModes(4, 3),
		},
		{
			name:  "nested_direct_owner",
			group: throwingOwnerFormsV12,
			source: func(iterations, mode int) string {
				return throwingNestedDirectOwnerV12(iterations, mode != 0)
			},
			modes: heapModes(3, 2),
		},
		{
			name:  "release_bearing_error",
			group: throwingEnumConstructionV12,
			source: func(iterations, mode int) string {
				return throwingReleaseBearingErrorV12(iterations, mode != 0)
			},
			modes: heapModes(2, 2),
		},
	}
	caseDir := func(t *testing.T, _ string) string { return t.TempDir() }
	if os.Getenv("W3_SESSION") != "" {
		scratch := throwingMemoryScratchV12(t)
		caseDir = func(t *testing.T, name string) string {
			t.Helper()
			dir, err := os.MkdirTemp(scratch, name+"-")
			if err != nil {
				t.Fatal(err)
			}
			return dir
		}
	}
	rows := 0
	var totalBirths uint64
	var maxPeak, maxGrowth int64
	var summaryMu sync.Mutex
	t.Cleanup(func() {
		t.Logf(
			"summary rows=%d births=drop_begins=drop_completes=releases=%d "+
				"max_peak=%d KiB max_2000_minus_1000=%d KiB",
			rows, totalBirths, maxPeak, maxGrowth,
		)
	})
	for _, family := range families {
		for _, mode := range family.modes {
			modeGroup := family.group
			if family.throwGroup != 0 && mode.value != 0 {
				modeGroup = family.throwGroup
			}
			if modeGroup != group {
				continue
			}
			for _, v2 := range []bool{false, true} {
				// The 1000 and 2000 rows run in either order. The second one
				// to finish compares the two peaks.
				peaks := map[int]int64{}
				for _, iterations := range []int{1000, 2000} {
					name := fmt.Sprintf(
						"%s/%s/v2-%t/%d", family.name, mode.name, v2, iterations,
					)
					t.Run(name, func(t *testing.T) {
						parallelSoakV13(t)
						dir := caseDir(t, family.name)
						input := filepath.Join(dir, "main.tetra")
						binary := filepath.Join(dir, "program")
						if err := os.WriteFile(
							input, []byte(family.source(iterations, mode.value)), 0o644,
						); err != nil {
							t.Fatal(err)
						}
						stats, err := compiler.BuildFileWithStatsOpt(
							input, binary, "linux-x64", compiler.BuildOptions{
								Jobs: 1, MemoryRuntimeV2: v2, EmitMemoryReport: true,
							},
						)
						if err != nil {
							t.Fatalf("build: %v", err)
						}
						if stats.MemoryRuntimeSelection == nil ||
							stats.MemoryRuntimeSelection.SelectedRoute != "v2" {
							t.Fatalf("selected another route: %+v", stats.MemoryRuntimeSelection)
						}
						var peak int64
						nativeSoakV13(t, func() {
							peak = testkit.RequireGlobalOwnedNativePeakRSSV8(
								t, binary, mode.births(iterations),
							)
						})
						summaryMu.Lock()
						defer summaryMu.Unlock()
						rows++
						totalBirths += mode.births(iterations)
						if peak > maxPeak {
							maxPeak = peak
						}
						peaks[iterations] = peak
						if len(peaks) == 2 {
							growth := peaks[2000] - peaks[1000]
							if growth > maxGrowth {
								maxGrowth = growth
							}
							if growth > 512 {
								t.Fatalf(
									"exact RSS grew: 1000=%d 2000=%d KiB",
									peaks[1000], peaks[2000],
								)
							}
						}
					})
				}
			}
		}
	}
}
