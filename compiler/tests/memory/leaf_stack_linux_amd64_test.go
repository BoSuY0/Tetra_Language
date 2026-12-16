package memory_test

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	compiler "tetra_language/compiler"
)

func TestLeafStackNative(t *testing.T) {
	const repeated = `func step(k: Int) -> Int
uses alloc, mem:
    var data = core.make_i32(1024)
    let old: Int = data[1023]
    data[1023] = k
    return old + data[1023]

func main() -> Int
uses alloc, mem:
    return step(73) + step(29) - 102
`
	const main = "func main() -> Int\nuses alloc, mem:\n"
	for _, test := range []struct {
		name, source, storage string
		options               compiler.BuildOptions
		exit                  int
	}{
		{"fresh_frame", repeated, "Stack", compiler.BuildOptions{FailIfHeap: true}, 0},
		{"optimized", repeated, "Stack", compiler.BuildOptions{ReleaseOptimize: true}, 0},
		{"half_words", main + `    var data = core.make_u16(33)
    data[5] = 302u16
    return data[5] as Int - 302
`, "Stack", compiler.BuildOptions{}, 0},
		{"mixed_width", main + `    var data = core.make_u8(128)
    let value: u32 = data[3] as u32 + 1u32
    return (value & 3u32) as Int - 1
`, "Stack", compiler.BuildOptions{}, 0},
		{"computed_length", main + `    var data = core.make_i32(16 * 8)
    data[9] = 15
    return data[9] - 15
`, "Heap", compiler.BuildOptions{}, 0},
		{"explicit_allocator", repeated, "Heap", compiler.BuildOptions{
			MemoryRuntimePolicy: compiler.MemoryRuntimeV2,
		}, 0},
		{"explicit_drop", main + `    var buf = core.make_u8(32)
    buf[0] = 19u8
    let first = buf[0] as Int
    drop(buf)
    return first - 19
`, "Heap", compiler.BuildOptions{}, 0},
		{"large", main + `    var buf = core.make_u8(4097)
    return buf[4096] as Int
`, "Heap", compiler.BuildOptions{}, 0},
		{"dynamic", `func read(n: Int) -> Int
uses alloc, mem:
    var buf = core.make_u8(n)
    return buf[n - 1] as Int

` + main + "    return read(17)\n", "Heap", compiler.BuildOptions{}, 0},
		{"return_owner", `func create() -> []u8
uses alloc, mem:
    var buf = core.make_u8(33)
    buf[32] = 99u8
    return buf

` + main + "    let data = create()\n    return data[32] as Int - 99\n",
			"Heap", compiler.BuildOptions{}, 0},
		{"non_leaf", `func first(buf: []u8) -> Int
uses mem:
    return buf[0] as Int

` + main + "    var data = core.make_u8(33)\n    return first(data)\n",
			"Heap", compiler.BuildOptions{}, 0},
		{"bounds", `func read(i: Int) -> Int
uses alloc, mem:
    var buf = core.make_u8(33)
    return buf[i] as Int

` + main + "    return read(33)\n", "Stack", compiler.BuildOptions{}, 1},
		{"loop", main + `    var buf = core.make_i32(128)
    var i: Int = 0
    while i < 128:
        buf[i] = buf[i] + i
        i = i + 1
    return buf[127] - 127
`, "Stack", compiler.BuildOptions{}, 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			input, output := filepath.Join(dir, "main.t4"), filepath.Join(dir, "leaf")
			if err := os.WriteFile(input, []byte(test.source), 0o600); err != nil {
				t.Fatal(err)
			}
			opt := test.options
			opt.Explain = true
			stats, err := compiler.BuildFileWithStatsOpt(input, output, "linux-x64", opt)
			if err != nil {
				t.Fatal(err)
			}
			if stats.MemoryRuntimeSelection.SelectedRoute != "v2" {
				t.Fatalf("unexpected memory route: %+v", stats.MemoryRuntimeSelection)
			}
			report := stringMustReadDefaultV10(t, output+".alloc.txt")
			want := fmt.Sprintf("planned_storage: %s actual_lowering_storage: %s",
				test.storage, test.storage)
			if !strings.Contains(report, want) {
				t.Fatalf("missing %q in %s", want, report)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, output)
			result, err := cmd.CombinedOutput()
			if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != test.exit ||
				ctx.Err() != nil || test.exit == 1 && !strings.Contains(string(result), "bounds trap") {
				t.Fatalf("want exit %d, got %v: %v %s", test.exit, cmd.ProcessState, err, result)
			}
		})
	}
}
