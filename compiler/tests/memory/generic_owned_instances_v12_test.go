package memory_test

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	compiler "tetra_language/compiler"
	"tetra_language/compiler/internal/testkit"
)

func genericOwnedOptionalPairNativeV12(iterations int) string {
	return fmt.Sprintf(`struct ThrowPair:
    data: []u8
    text: String
enum Failure:
    case failed
func fill() -> []u8 uses alloc, mem:
    return core.make_u8(8)
func make<T>(tag: T, fail: Bool) -> ThrowPair? throws Failure uses alloc, mem:
    let pair: ThrowPair = ThrowPair(data: fill(), text: "abc".copy())
    if fail:
        throw Failure.failed
    let result: ThrowPair? = pair
    return result
func work(fail: Bool) -> Int throws Failure uses alloc, mem:
    let value: ThrowPair? = try make(0, fail)
    if let pair = value:
        return pair.data.len + pair.text.len - 11
    return 1
func main() -> Int uses alloc, mem:
    var index: Int = 0
    while index < %d:
        let status: Int = catch work(index %% 3 == 0):
        case Failure.failed:
            0
        if status != 0:
            return status
        index = index + 1
    return 0
`, iterations)
}

func genericOwnedHeapEnumNativeV12(iterations int) string {
	return fmt.Sprintf(`enum Failure:
    case failed
enum Packet:
    case pair([]u8, []u8)
    case empty
func fill() -> []u8 uses alloc, mem:
    return core.make_u8(8)
func make<T>(tag: T, fail: Bool) -> Packet throws Failure uses alloc, mem:
    let left: []u8 = fill()
    let right: []u8 = fill()
    if fail:
        throw Failure.failed
    return Packet.pair(left, right)
func work(fail: Bool) -> Int throws Failure uses alloc, mem:
    let value: Packet = try make(0, fail)
    match value:
    case Packet.pair(left, right):
        return left.len + right.len - 16
    case Packet.empty:
        return 1
func main() -> Int uses alloc, mem:
    var index: Int = 0
    while index < %d:
        let status: Int = catch work(index %% 3 == 0):
        case Failure.failed:
            0
        if status != 0:
            return status
        index = index + 1
    return 0
`, iterations)
}

func genericOwnedPairScalarNativeV12(iterations int) string {
	return fmt.Sprintf(`struct Pair<A, B>:
    first: A
    second: B
func make_pair<A, B>(first: consume A, second: consume B) -> Pair<A, B>:
    return Pair<A, B>(first: first, second: second)
func step() -> Int uses alloc, mem:
    let source: String = "hello".copy()
    let scalar: Int = 5
    let value: Pair<String, Int> = make_pair(source, scalar)
    return value.first.len - value.second
func main() -> Int uses alloc, mem:
    var index: Int = 0
    while index < %d:
        let status: Int = step()
        if status != 0:
            return status
        index = index + 1
    return 0
`, iterations)
}

func genericOwnedEnumOptionalNativeV12(iterations int) string {
	return fmt.Sprintf(`enum TextPacket:
    case text(String)
    case empty
func make_option<T>(value: consume T) -> T?:
    return value
func step() -> Int uses alloc, mem:
    let source: TextPacket = TextPacket.text("hello".copy())
    let value: TextPacket? = make_option(source)
    if let packet = value:
        match packet:
        case TextPacket.text(text):
            return text.len - 5
        case TextPacket.empty:
            return 1
    return 2
func main() -> Int uses alloc, mem:
    var index: Int = 0
    while index < %d:
        let status: Int = step()
        if status != 0:
            return status
        index = index + 1
    return 0
`, iterations)
}

func genericOwnedSliceEarlyReturnNativeV12(iterations int) string {
	return fmt.Sprintf(`func choose<T>(value: consume T, keep: Bool) -> T?:
    if keep:
        return value
    drop(value)
    return none
func step() -> Int uses alloc, mem:
    let source: []u8 = core.make_u8(8)
    let value: []u8? = choose(source, true)
    if let bytes = value:
        return bytes.len - 8
    return 1
func main() -> Int uses alloc, mem:
    var index: Int = 0
    while index < %d:
        let status: Int = step()
        if status != 0:
            return status
        index = index + 1
    return 0
`, iterations)
}

func genericOwnedEnumDropNativeV12(iterations int) string {
	return fmt.Sprintf(`enum TextPacket:
    case text(String)
    case empty
func discard<T>(value: consume T) -> Int:
    drop(value)
    return 0
func step(i: Int) -> Int uses alloc, mem:
    let value: TextPacket = TextPacket.text("hello".copy())
    return discard(value)
func main() -> Int uses alloc, mem:
    var index: Int = 0
    while index < %d:
        let status: Int = step(index)
        if status != 0:
            return status
        index = index + 1
    return 0
`, iterations)
}

func genericOwnedEnumBoxNativeV12(iterations int) string {
	return fmt.Sprintf(`enum TextPacket:
    case text(String)
    case empty
struct Box<T>:
    value: T
func wrap<T>(value: consume T) -> Box<T>:
    return Box<T>(value: value)
func step(i: Int) -> Int uses alloc, mem:
    let packet: TextPacket = TextPacket.text("hello".copy())
    let value: Box<TextPacket> = wrap(packet)
    match value.value:
    case TextPacket.text(text):
        return text.len - 5
    case TextPacket.empty:
        return 1
func main() -> Int uses alloc, mem:
    var index: Int = 0
    while index < %d:
        let status: Int = step(index)
        if status != 0:
            return status
        index = index + 1
    return 0
`, iterations)
}

func genericOwnedEnumCollectionNativeV12(iterations int) string {
	return fmt.Sprintf(`enum TextPacket:
    case text(String)
    case empty
func singleton<T>(value: consume T) -> []T uses alloc, mem:
    var values: []T = core.collection_new<T>(1)
    values[0] = value
    return values
func step(i: Int) -> Int uses alloc, mem:
    let packet: TextPacket = TextPacket.text("hello".copy())
    let values: []TextPacket = singleton(packet)
    let item: TextPacket = values[0]
    match item:
    case TextPacket.text(text):
        return text.len - 5
    case TextPacket.empty:
        return 1
func main() -> Int uses alloc, mem:
    var index: Int = 0
    while index < %d:
        let status: Int = step(index)
        if status != 0:
            return status
        index = index + 1
    return 0
`, iterations)
}

type genericOwnedNativeRowV12 struct {
	name   string
	source string
	births uint64
}

func genericOwnedNativeRowsV12(iterations int) []genericOwnedNativeRowV12 {
	n := uint64(iterations)
	return []genericOwnedNativeRowV12{
		{"optional-owned-pair", genericOwnedOptionalPairNativeV12(iterations), 2 * n},
		{"heap-enum", genericOwnedHeapEnumNativeV12(iterations), 2 * n},
		{"pair-scalar", genericOwnedPairScalarNativeV12(iterations), n},
		{"enum-optional", genericOwnedEnumOptionalNativeV12(iterations), n},
		{"slice-early-return", genericOwnedSliceEarlyReturnNativeV12(iterations), n},
		{"enum-drop", genericOwnedEnumDropNativeV12(iterations), n},
		{"enum-box", genericOwnedEnumBoxNativeV12(iterations), n},
		{"enum-collection", genericOwnedEnumCollectionNativeV12(iterations), 2 * n},
	}
}

// Keep native builds under the repository cache. A workflow session may be a
// nested relative label such as "w13/l2"; it must stay inside the run root.
func genericOwnedScratchV12(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("test source path is unavailable")
	}
	root := filepath.Clean(filepath.Join(filepath.Dir(file), "../../.."))
	dir := filepath.Join(root, ".cache", "generic-owned-instances-v12")
	if session := os.Getenv("W3_SESSION"); session != "" {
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

func buildGenericOwnedNativeV12(
	t *testing.T,
	row genericOwnedNativeRowV12,
	explicit bool,
) string {
	t.Helper()
	return buildGenericOwnedNativeRouteV12(t, row, compiler.BuildOptions{
		Jobs: 1, MemoryRuntimeV2: explicit, EmitMemoryReport: true,
	}, "v2")
}

func buildGenericOwnedNativeRouteV12(
	t *testing.T,
	row genericOwnedNativeRowV12,
	options compiler.BuildOptions,
	route string,
) string {
	t.Helper()
	dir, err := os.MkdirTemp(genericOwnedScratchV12(t), row.name+"-")
	if err != nil {
		t.Fatal(err)
	}
	input := filepath.Join(dir, "main.tetra")
	binary := filepath.Join(dir, "program")
	if err := os.WriteFile(input, []byte(row.source), 0o644); err != nil {
		t.Fatal(err)
	}
	stats, err := compiler.BuildFileWithStatsOpt(
		input,
		binary,
		"linux-x64",
		options,
	)
	if err != nil {
		t.Fatal(err)
	}
	if stats.MemoryRuntimeSelection == nil ||
		stats.MemoryRuntimeSelection.SelectedRoute != route {
		t.Fatalf("selected another route: %+v", stats.MemoryRuntimeSelection)
	}
	return binary
}

func TestGenericOwnedInstancesNativeReleaseV12(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native generic-owned evidence requires linux-x64")
	}
	for _, row := range genericOwnedNativeRowsV12(12) {
		for _, explicit := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/v2-%t", row.name, explicit), func(t *testing.T) {
				binary := buildGenericOwnedNativeV12(t, row, explicit)
				testkit.RequireGlobalOwnedNativeReleaseV7(t, binary, 0, row.births)
			})
		}
	}
}

// The peak is sampled from the fresh native image after exec, so the Go test
// process that forks it is not measured. Doubling the loop must not grow it.
func TestGenericOwnedInstancesNativeRSSV12(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native generic-owned evidence requires linux-x64")
	}
	low, high := genericOwnedNativeRowsV12(500), genericOwnedNativeRowsV12(1000)
	for index := range low {
		t.Run(low[index].name, func(t *testing.T) {
			var peaks [2]int64
			for side, row := range []genericOwnedNativeRowV12{low[index], high[index]} {
				binary := buildGenericOwnedNativeV12(t, row, false)
				peaks[side] = testkit.RequireGlobalOwnedNativePeakRSSV8(t, binary, row.births)
			}
			t.Logf("%s post-exec peaks at 500/1000 iterations: %v KiB",
				low[index].name, peaks)
			if peaks[1] > peaks[0]+512 {
				t.Fatalf("%s RSS grows with iterations: %v KiB", low[index].name, peaks)
			}
		})
	}
}

type genericOwnedNativeRunV12 struct {
	exit   int
	stdout string
	stderr string
}

func runGenericOwnedNativeV12(t *testing.T, binary string) genericOwnedNativeRunV12 {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, binary)
	var stdout, stderr bytes.Buffer
	command.Stdout, command.Stderr = &stdout, &stderr
	err := command.Run()
	exit := 0
	if exitErr, ok := err.(*exec.ExitError); ok {
		exit = exitErr.ExitCode()
	} else if err != nil {
		t.Fatalf("run %s: %v", binary, err)
	}
	return genericOwnedNativeRunV12{exit, stdout.String(), stderr.String()}
}

// The default v2 image and the forced legacy image must be observably equal.
// Three shapes have no legacy lowering; forced legacy must refuse them with a
// stable diagnostic instead of building a different program.
func TestGenericOwnedInstancesLegacyParityV12(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native generic-owned evidence requires linux-x64")
	}
	legacyRefusals := map[string]string{
		"slice-early-return": "drop of owned allocation 'value' requires canonical release",
		"enum-drop":          "drop expects an owned value, got 'TextPacket'",
		"enum-collection":    "slice element type 'TextPacket' is not supported",
	}
	legacyOptions := compiler.BuildOptions{
		Jobs: 1, MemoryRuntimePolicy: compiler.MemoryRuntimeLegacy, EmitMemoryReport: true,
	}
	for _, row := range genericOwnedNativeRowsV12(200) {
		t.Run(row.name, func(t *testing.T) {
			v2 := runGenericOwnedNativeV12(t, buildGenericOwnedNativeV12(t, row, false))
			if v2 != (genericOwnedNativeRunV12{}) {
				t.Fatalf("default v2 run = %+v", v2)
			}
			if want, refused := legacyRefusals[row.name]; refused {
				dir, err := os.MkdirTemp(genericOwnedScratchV12(t), row.name+"-legacy-")
				if err != nil {
					t.Fatal(err)
				}
				input := filepath.Join(dir, "main.tetra")
				if err := os.WriteFile(input, []byte(row.source), 0o644); err != nil {
					t.Fatal(err)
				}
				_, err = compiler.BuildFileWithStatsOpt(
					input, filepath.Join(dir, "program"), "linux-x64", legacyOptions,
				)
				if err == nil || !strings.Contains(err.Error(), want) {
					t.Fatalf("forced legacy build error = %v, want %q", err, want)
				}
				return
			}
			legacy := runGenericOwnedNativeV12(t,
				buildGenericOwnedNativeRouteV12(t, row, legacyOptions, "legacy"))
			if v2 != legacy {
				t.Fatalf("default %+v, forced legacy %+v", v2, legacy)
			}
		})
	}
}
