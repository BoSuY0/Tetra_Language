package memory_test

import (
	"fmt"
	"runtime"
	"strings"
	"testing"

	"tetra_language/compiler/internal/testkit"
)

func globalWritebackLoopV10(kind string, forward bool, count int) (string, uint64) {
	conditional := strings.HasSuffix(kind, "_conditional")
	kind = strings.TrimSuffix(kind, "_conditional")
	mainReplace := kind == "string_main"
	if mainReplace {
		kind = "string"
	}
	typeName := "[]" + kind
	producer := "core.make_" + kind + "(size)"
	observe := "storage.len - size"
	header := ""
	perBirth := uint64(1)
	if kind == "box" || kind == "pair" || kind == "text_box" {
		header = "struct Box:\n    value: []u8\n    tag: Int\n"
		typeName = "Box"
		producer = "Box(value: core.make_u8(size), tag: size)"
		observe = "storage.value.len - storage.tag"
		if kind == "pair" {
			header += "    other: []u16\n"
			producer = "Box(value: core.make_u8(size), tag: size, other: core.make_u16(size))"
			observe += " + storage.other.len - storage.tag"
			perBirth = 2
		}
		if kind == "text_box" {
			header += "    text: String\n"
			producer = `Box(value: core.make_u8(size), tag: size, text: "replacement".copy())`
			observe += " + storage.text.len - 11"
			perBirth = 2
		}
	}
	if kind == "string" {
		typeName, producer, observe = "String", `"replacement".copy()`, "storage.len - 11"
	}
	call := "replace"
	if forward {
		call = "forward"
	}
	replacement := "    storage = fresh(size)\n"
	if conditional {
		replacement = "    if size % 2 == 0:\n        storage = fresh(size)\n"
	}
	observeStorage := ""
	if kind == "u8" || kind == "u16" || kind == "i32" {
		observeStorage = "    storage[0] = 37\n"
		observe += " + storage[0] - 37"
	}
	if kind == "bool" {
		observeStorage = "    storage[0] = true\n    if storage[0] == false:\n        return 1\n"
	}
	source := header + fmt.Sprintf(`var storage: %s = fresh(65536)
func fresh(size: Int) -> %s uses alloc, mem:
    return %s
func replace(size: Int) -> Int uses alloc, mem:
%s%s    return %s
`, typeName, typeName, producer, replacement, observeStorage, observe)
	if forward {
		source += `func forward(size: Int) -> Int uses alloc, mem:
    return middle(size)
func middle(size: Int) -> Int uses alloc, mem:
    return replace(size)
`
	}
	step := fmt.Sprintf("        bad = bad + %s(65536 + i)\n", call)
	if mainReplace {
		step = "        storage = fresh(65536 + i)\n        bad = bad + storage.len - 11\n"
	}
	source += fmt.Sprintf(`func main() -> Int uses alloc, mem:
    var i: Int = 0
    var bad: Int = 0
    while i < %d:
%s        i = i + 1
    return bad
`, count, step)
	births := uint64(count + 1)
	if conditional {
		births = uint64(count/2 + 1)
	}
	return source, births * perBirth
}

func TestGlobalOwnedWritebackV10Native(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, kind := range []string{"u8", "u16", "i32", "bool", "box", "pair",
		"string", "text_box", "pair_conditional", "string_conditional", "string_main"} {
		for _, forward := range []bool{false, true} {
			for _, optimize := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s/forward-%t/opt-%t", kind, forward, optimize),
					func(t *testing.T) {
						t.Parallel()
						source, births := globalWritebackLoopV10(kind, forward, 1000)
						path := buildGlobalRootsNativeV7(t, source, optimize)
						testkit.RequireGlobalOwnedNativeReleaseV7(t, path, 0, births)
					})
			}
		}
	}
}

func TestGlobalOwnedWritebackV10RSS(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, kind := range []string{"u16", "i32", "bool", "pair", "string", "text_box"} {
		t.Run(kind, func(t *testing.T) {
			var peaks [2]int64
			for i, count := range []int{1000, 2000} {
				source, births := globalWritebackLoopV10(kind, true, count)
				path := buildGlobalRootsNativeV7(t, source, false)
				peaks[i] = testkit.RequireGlobalOwnedNativePeakRSSV8(t, path, births)
			}
			t.Logf("post-exec peaks at 1000/2000 iterations: %v KiB", peaks)
			if peaks[1] > peaks[0]+512 {
				t.Fatalf("native RSS grows from 1000 to 2000 iterations: %v KiB", peaks)
			}
		})
	}
}

func TestGlobalOwnedWritebackV10TwoRoots(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	const source = `var bytes: []u16 = data(65536)
var text: String = words()
func data(size: Int) -> []u16 uses alloc, mem:
    return core.make_u16(size)
func words() -> String uses alloc, mem:
    return "replacement".copy()
func replace(size: Int) -> Int uses alloc, mem:
    bytes = data(size)
    text = words()
    bytes[0] = 37
    return bytes.len - size + bytes[0] - 37 + text.len - 11
func forward(size: Int) -> Int uses alloc, mem:
    return middle(size)
func middle(size: Int) -> Int uses alloc, mem:
    return replace(size)
func main() -> Int uses alloc, mem:
    var i: Int = 0
    var bad: Int = 0
    while i < 1000:
        bad = bad + forward(65536 + i)
        i = i + 1
    return bad
`
	for _, optimize := range []bool{false, true} {
		t.Run(fmt.Sprintf("opt-%t", optimize), func(t *testing.T) {
			path := buildGlobalRootsNativeV7(t, source, optimize)
			testkit.RequireGlobalOwnedNativeReleaseV7(t, path, 0, 2002)
		})
	}
}

func TestGlobalOwnedWritebackV10BorrowedCopy(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, kind := range []string{"u16", "string"} {
		for _, optimize := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/opt-%t", kind, optimize), func(t *testing.T) {
				source, births := globalWritebackLoopV10(kind, true, 1000)
				typeName := "[]u16"
				if kind == "string" {
					typeName = "String"
				}
				source = strings.Replace(source, "storage = fresh(size)",
					"storage = duplicate(storage)", 1)
				if kind == "u16" {
					source = strings.Replace(source, "storage.len - size", "storage.len - 65536", 1)
				}
				source += fmt.Sprintf(`func duplicate(value: borrow %s) -> %s uses alloc, mem:
    return value.copy()
`, typeName, typeName)
				path := buildGlobalRootsNativeV7(t, source, optimize)
				testkit.RequireGlobalOwnedNativeReleaseV7(t, path, 0, births)
			})
		}
	}
}

func TestGlobalOwnedWritebackV10EmptyAndExit(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, kind := range []string{"empty_u16", "exit_code"} {
		for _, optimize := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/opt-%t", kind, optimize), func(t *testing.T) {
				shape := "u16"
				if kind == "exit_code" {
					shape = "pair"
				}
				source, births := globalWritebackLoopV10(shape, true, 1000)
				exit := 0
				if kind == "empty_u16" {
					source = strings.Replace(source, "var storage: []u16 = fresh(65536)",
						"var storage: []u16", 1)
					births--
				} else {
					source = strings.Replace(source, "return bad", "return bad + 13", 1)
					exit = 13
				}
				path := buildGlobalRootsNativeV7(t, source, optimize)
				testkit.RequireGlobalOwnedNativeReleaseV7(t, path, exit, births)
			})
		}
	}
}

func TestGlobalOwnedWritebackV10ExplicitInoutArgument(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, row := range []struct {
		name             string
		initialized, opt bool
	}{
		{"empty", false, false}, {"initialized", true, false},
		{"empty_opt", false, true}, {"initialized_opt", true, true},
	} {
		t.Run(row.name, func(t *testing.T) {
			var peaks [2]int64
			for i, count := range []int{1000, 2000} {
				declaration := "var storage: []u8\n"
				births := uint64(count)
				if row.initialized {
					declaration = "var storage: []u8 = fill()\n"
					births++
				}
				source := declaration + fmt.Sprintf(`func fill() -> []u8 uses alloc, mem:
    var bytes: []u8 = core.make_u8(65536)
    var offset: Int = 0
    while offset < bytes.len:
        bytes[offset] = 7
        offset = offset + 4096
    return bytes
func refresh(value: inout []u8) -> Int uses alloc, mem:
    value = fill()
    return 0
func forward() -> Int uses alloc, mem:
    return refresh(storage)
func main() -> Int uses alloc, mem:
    var index: Int = 0
    var bad: Int = 0
    while index < %d:
        bad = bad + forward()
        index = index + 1
    return bad + storage.len - 65536 + storage[0] - 7
`, count)
				path := buildGlobalRootsNativeV7(t, source, row.opt)
				peaks[i] = testkit.RequireGlobalOwnedNativePeakRSSV8(t, path, births)
			}
			if peaks[1] > peaks[0]+512 {
				t.Fatalf("explicit process-root inout RSS grows: %v KiB", peaks)
			}
		})
	}
}
