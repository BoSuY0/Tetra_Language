package compiler

import (
	"runtime"
	"strings"
	"testing"
)

func TestLinuxX64AggregateInoutPreservesStorageAuthority(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	tests := []struct {
		name     string
		source   string
		memoryV2 bool
	}{
		{"region-views", `
struct Pair:
    left: []u8
    right: []u8

func copy_views(src: inout Pair, out: inout Pair) -> Int:
    out = src
    return 0

func main() -> Int uses alloc, islands, mem:
    unsafe:
        let first: island = core.island_new(16)
        let first_bytes: []u8 = core.island_make_u8(first, 1)
        let second: island = core.island_new(16)
        var second_bytes: []u8 = core.island_make_u8(second, 2)
        second_bytes[0] = 19
        second_bytes[1] = 23
        var src: Pair = Pair(left: first_bytes, right: second_bytes)
        var out: Pair = Pair(left: make_u8(0), right: make_u8(0))
        copy_views(src, out)
        drop(first)
        let result: Int = out.right[0] + out.right[1] + out.right.len - 44
        drop(second)
        return result
`, false},
		{"owned-allocations", `
struct Pair:
    left: []u8
    right: []u8

func move(src: consume Pair, out: inout Pair) -> Int:
    out = src
    return 0

func main() -> Int uses alloc, mem:
    let src: Pair = Pair(left: make_u8(1), right: make_u8(2))
    var out: Pair = Pair(left: make_u8(0), right: make_u8(0))
    move(src, out)
    return out.left.len + out.right.len - 3
`, false},
	}
	localLeaves := tests[1]
	localLeaves.name = "owned-local-leaves"
	localLeaves.source = strings.NewReplacer(
		"    let src: Pair = Pair(left: make_u8(1), right: make_u8(2))",
		"    let left: []u8 = make_u8(1)\n    let right: []u8 = make_u8(2)\n"+
			"    let src: Pair = Pair(left: left, right: right)",
		"    var out: Pair = Pair(left: make_u8(0), right: make_u8(0))",
		"    let old_left: []u8 = make_u8(0)\n    let old_right: []u8 = make_u8(0)\n"+
			"    var out: Pair = Pair(left: old_left, right: old_right)",
	).Replace(localLeaves.source)
	tests = append(tests, localLeaves)
	for _, test := range tests {
		if test.name != "region-views" {
			test.name += "-memory-v2"
			test.memoryV2 = true
			tests = append(tests, test)
		}
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if test.name == "region-views" {
				invalid := strings.Replace(test.source, "out.right[0]", "out.left[0]", 1)
				parsed, err := Parse([]byte(invalid))
				if err != nil {
					t.Fatal(err)
				}
				if _, err := Check(parsed); err == nil ||
					!strings.Contains(err.Error(), "cannot use consumed value 'out.left'") {
					t.Fatalf("released sibling remained usable: %v", err)
				}
			}
			stdout, exitCode := buildAndRunWithOptions(t, test.source,
				BuildOptions{Jobs: 1, IslandsDebug: true, MemoryRuntimeV2: test.memoryV2})
			if stdout != "" || exitCode != 0 {
				t.Fatalf("stdout=%q exit=%d, want empty output and zero exit", stdout, exitCode)
			}
		})
	}
}

func TestLinuxX64AggregateInoutCanonicalSRet(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	const source = `
struct Pair:
    left: []u8
    right: []u8
func replace(a: consume Pair, b: consume Pair, x: inout Pair, y: inout Pair) -> Int:
    x = a
    y = b
    return 5
func main() -> Int uses alloc, mem:
    let a = Pair(left: make_u8(19), right: make_u8(37))
    let b = Pair(left: make_u8(7), right: make_u8(11))
    var x = Pair(left: make_u8(3), right: make_u8(5))
    var y = Pair(left: make_u8(13), right: make_u8(17))
    let result = replace(a, b, x, y)
    return x.left.len + x.right.len + y.left.len + y.right.len + result - 79
`
	for _, optimized := range []bool{false, true} {
		name := "unoptimized"
		if optimized {
			name = "optimized"
		}
		t.Run(name, func(t *testing.T) {
			stdout, exitCode := buildAndRunWithOptions(t, source, BuildOptions{
				Jobs: 1, IslandsDebug: true, MemoryRuntimeV2: true, ReleaseOptimize: optimized,
			})
			if stdout != "" || exitCode != 0 {
				t.Fatalf("stdout=%q exit=%d, want empty output and zero exit", stdout, exitCode)
			}
		})
	}
}

func TestLinuxX64AggregateInoutBorrowedDestination(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	const source = `
struct Pair:
    left: []u8
    right: []u8
func move(src: consume Pair, out: inout Pair) -> Int:
    out = src
    return 0
func replace_view(view: []u8) -> Int uses alloc, mem:
    let src = Pair(left: make_u8(19), right: make_u8(37))
    var out = Pair(left: view, right: view)
    move(src, out)
    drop(out.left)
    let result = out.right.len + view.len - 42
    drop(out.right)
    return result
func main() -> Int uses alloc, mem:
    let view = make_u8(5)
    let result = replace_view(view)
    return result + view.len - 5
`
	for _, badDrop := range []string{"drop(view)", "drop(out.left)\n    drop(out.left)"} {
		parsed, err := Parse([]byte(strings.Replace(source, "drop(out.left)", badDrop, 1)))
		if err != nil {
			t.Fatal(err)
		}
		want := "cannot use consumed value"
		if badDrop == "drop(view)" {
			want = "drop requires owned allocation authority"
		}
		if _, err := Check(parsed); err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("invalid ownership after writeback: %s: %v, want %q", badDrop, err, want)
		}
	}
	staleOwned := strings.Replace(source, "    var out = Pair(left: view, right: view)",
		"    let old = make_u8(7)\n    var out = Pair(left: old, right: view)", 1)
	staleOwned = strings.Replace(staleOwned, "    return result\n", "    return result + old.len\n", 1)
	parsed, err := Parse([]byte(staleOwned))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Check(parsed); err == nil || !strings.Contains(err.Error(), "consumed value") {
		t.Fatalf("overwritten owned leaf remained usable: %v", err)
	}
	aliased := strings.Replace(source, "    var out = Pair(left: view, right: view)",
		"    let first = view\n    let alias = first\n"+
			"    var out = Pair(left: alias, right: alias)", 1)
	for name, variant := range map[string]string{
		"borrowed":    source,
		"mixed-left":  strings.Replace(source, "left: view", "left: make_u8(7)", 1),
		"mixed-right": strings.Replace(source, "right: view", "right: make_u8(11)", 1),
		"alias":       aliased,
		"mixed-alias": strings.Replace(aliased, "left: alias", "left: make_u8(7)", 1),
	} {
		t.Run(name, func(t *testing.T) {
			borrow := "view"
			if strings.Contains(name, "alias") {
				borrow = "alias"
			}
			invalid := strings.Replace(variant, "drop(out.right)", "drop("+borrow+")", 1)
			parsed, err := Parse([]byte(invalid))
			if err != nil {
				t.Fatal(err)
			}
			if _, err := Check(parsed); err == nil ||
				!strings.Contains(err.Error(), "drop requires owned allocation authority") {
				t.Fatalf("borrowed sibling acquired allocation authority: %v", err)
			}
			for _, optimized := range []bool{false, true} {
				stdout, exitCode := buildAndRunWithOptions(t, variant, BuildOptions{
					Jobs: 1, IslandsDebug: true, MemoryRuntimeV2: true, ReleaseOptimize: optimized,
				})
				if stdout != "" || exitCode != 0 {
					t.Fatalf("optimized=%t stdout=%q exit=%d", optimized, stdout, exitCode)
				}
			}
		})
	}
}

func TestLinuxX64AggregateInoutRegionDestination(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	const source = `
struct Pair:
    left: []u8
    right: []u8
func move(src: consume Pair, out: inout Pair) -> Int:
    out = src
    return 0
func main() -> Int uses alloc, islands, mem:
    unsafe:
        let owner: island = core.island_new(128)
        var view = core.island_make_u8(owner, 5)
        view[0] = 13
        let src = Pair(left: make_u8(19), right: make_u8(37))
        var out = Pair(left: view, right: view)
        move(src, out)
        drop(out)
        let result = view[0] + view.len - 18
        drop(owner)
        return result
`
	for _, invalid := range []struct {
		source string
		want   string
	}{
		{strings.Replace(strings.Replace(source, "        drop(owner)\n", "", 1),
			"        move(src, out)", "        drop(owner)\n        move(src, out)", 1),
			"consumed value 'out"},
		{strings.Replace(source, "        drop(out)", "        drop(out)\n        drop(view)", 1),
			"drop requires owned allocation authority"},
	} {
		parsed, err := Parse([]byte(invalid.source))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := Check(parsed); err == nil || !strings.Contains(err.Error(), invalid.want) {
			t.Fatalf("invalid region lifetime or authority: got %v, want %q", err, invalid.want)
		}
	}
	for name, variant := range map[string]string{
		"region":              source,
		"mixed":               strings.Replace(source, "left: view", "left: make_u8(7)", 1),
		"implicit-owner-drop": strings.Replace(source, "        drop(owner)\n", "", 1),
		"owned-read-after-owner-drop": strings.Replace(source,
			"        drop(out)\n        let result = view[0] + view.len - 18\n        drop(owner)",
			"        drop(owner)\n"+
				"        let result = out.left.len + out.right.len - 56\n        drop(out)", 1),
	} {
		t.Run(name, func(t *testing.T) {
			for _, optimized := range []bool{false, true} {
				stdout, exitCode := buildAndRunWithOptions(t, variant, BuildOptions{
					Jobs: 1, IslandsDebug: true, MemoryRuntimeV2: true, ReleaseOptimize: optimized,
				})
				if stdout != "" || exitCode != 0 {
					t.Fatalf("optimized=%t stdout=%q exit=%d", optimized, stdout, exitCode)
				}
			}
		})
	}
}
