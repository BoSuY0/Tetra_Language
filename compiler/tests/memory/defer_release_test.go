package memory_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	compiler "tetra_language/compiler"
)

const deferExitFillV2 = `func fill() -> []u8 uses alloc, mem:
    var bytes: []u8 = core.make_u8(1048576)
    var offset: Int = 0
    while offset < bytes.len:
        bytes[offset] = 1
        offset = offset + 4096
    return bytes
`

func TestDeferredReleaseExitEdgesV2(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	tests := []struct {
		name   string
		prefix string
		work   string
		call   string
	}{
		{
			name: "direct_drop_scalar_snapshot",
			work: `func step(flag: Bool) -> Int uses alloc, mem:
    let xs: []u8 = fill()
    defer:
        drop(xs)
    return xs[0] - 1
`,
			call: "step(i % 2 == 0)",
		},
		{
			name: "drop_on_both_return_edges",
			work: `func step(flag: Bool) -> Int uses alloc, mem:
    let xs: []u8 = fill()
    defer:
        drop(xs)
    if flag:
        return xs[0] - 1
    return xs.len - 1048576
`,
			call: "step(i % 2 == 0)",
		},
		{
			name: "aggregate_leaf_drop",
			prefix: `struct Box:
    value: []u8
`,
			work: `func step(flag: Bool) -> Int uses alloc, mem:
    let b: Box = Box(value: fill())
    defer:
        drop(b)
    if flag:
        return b.value[0] - 1
    return b.value.len - 1048576
`,
			call: "step(i % 2 == 0)",
		},
		{
			name: "deferred_consume_after_scalar_read",
			prefix: `func sink(xs: consume []u8) -> Int uses mem:
    return 0
`,
			work: `func step(flag: Bool) -> Int uses alloc, mem:
    let xs: []u8 = fill()
    defer:
        sink(xs)
    return xs[0] - 1
`,
			call: "step(i % 2 == 0)",
		},
		{
			name: "deferred_consume_on_both_return_edges",
			prefix: `func sink(xs: consume []u8) -> Int uses mem:
    return 0
`,
			work: `func step(flag: Bool) -> Int uses alloc, mem:
    let xs: []u8 = fill()
    defer:
        sink(xs)
    if flag:
        return xs[0] - 1
    return xs.len - 1048576
`,
			call: "step(i % 2 == 0)",
		},
		{
			name: "deferred_consume_on_throw",
			prefix: `enum Err:
    case failed
func sink(xs: consume []u8) -> Int uses mem:
    return 0
`,
			work: `func work() -> Int throws Err uses alloc, mem:
    let xs: []u8 = fill()
    defer:
        sink(xs)
    throw Err.failed
func step(flag: Bool) -> Int uses alloc, mem:
    return catch work():
    case Err.failed:
        0
`,
			call: "step(i % 2 == 0)",
		},
		{
			name: "deferred_drop_on_block_fallthrough",
			work: `func step(flag: Bool) -> Int uses alloc, mem:
    if flag:
        let xs: []u8 = fill()
        defer:
            drop(xs)
        let seen: Int = xs[0]
    else:
        let ys: []u8 = fill()
        defer:
            drop(ys)
        let other_seen: Int = ys[0]
    return 0
`,
			call: "step(i % 2 == 0)",
		},
		{
			name: "deferred_drop_on_loop_transfer",
			work: `func step(flag: Bool) -> Int uses alloc, mem:
    var i: Int = 0
    while i < 2:
        let xs: []u8 = fill()
        defer:
            drop(xs)
        i = i + 1
        if flag:
            continue
        break
    return 0
`,
			call: "step(i % 2 == 0)",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			source := test.prefix + deferExitFillV2 + test.work + `
func main() -> Int uses alloc, mem:
    var i: Int = 0
    var bad: Int = 0
    while i < 1500:
        bad = bad + ` + test.call + `
        i = i + 1
    return bad
`
			path := buildDeferExitProbeV2(t, source, "")
			runDeferredReleaseRSSV1(t, "v2", path)
		})
	}
}

func TestDeferredReleaseRefusesConsumedOwnersV2(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		body string
		want string
	}{
		{
			name: "drop_before_defer",
			body: `    drop(xs)
    defer:
        drop(xs)
`,
			want: "is released twice",
		},
		{
			name: "consume_before_defer",
			body: `    sink(xs)
    defer:
        drop(xs)
`,
			want: "is released twice",
		},
		{
			name: "consume_after_deferred_consume",
			body: `    defer:
        sink(xs)
    sink(xs)
`,
			want: "before cleanup ran",
		},
		{
			name: "duplicate_deferred_consume",
			body: `    defer:
        sink(xs)
    defer:
        sink(xs)
`,
			want: "scheduled for drop by defer",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			buildDeferExitProbeV2(t, `func sink(xs: consume []u8) -> Int uses mem:
    return 0
func main() -> Int uses alloc, mem:
    let xs: []u8 = core.make_u8(2)
`+test.body+`    return 0
`, test.want)
		})
	}
}

func buildDeferExitProbeV2(t *testing.T, source, want string) string {
	t.Helper()
	dir := t.TempDir()
	input, output := filepath.Join(dir, "main.tetra"), filepath.Join(dir, "v2")
	if err := os.WriteFile(input, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := compiler.BuildFileWithStatsOpt(input, output, "linux-x64",
		compiler.BuildOptions{Jobs: 1, MemoryRuntimeV2: true})
	if want != "" {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("build error = %v, want %q", err, want)
		}
		return ""
	}
	if err != nil {
		t.Fatalf("v2 build: %v", err)
	}
	return output
}

func TestDeferredReleaseLIFOEffectsV2(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, source := range []string{`func first_sink(xs: consume []u8) -> Int uses mem, io:
    print("1")
    return 0
func second_sink(xs: consume []u8) -> Int uses mem, io:
    print("2")
    return 0
func main() -> Int uses alloc, mem, io:
    let first: []u8 = core.make_u8(2)
    let second: []u8 = core.make_u8(2)
    defer:
        first_sink(first)
    defer:
        second_sink(second)
    return first.len - 2
	`} {
		path := buildDeferExitProbeV2(t, source, "")
		output, err := exec.Command(
			"sh", "-c", "ulimit -v 1600000; exec \"$1\"", "defer-v2", path,
		).CombinedOutput()
		if err != nil || string(output) != "21" {
			t.Fatalf("run: %v, output %q, want %q", err, output, "21")
		}
	}
}
