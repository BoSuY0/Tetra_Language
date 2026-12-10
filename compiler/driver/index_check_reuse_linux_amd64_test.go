package driver

import (
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/compiler/opt/optlevel"
)

func TestRepeatedIndexCheckStillReadsNewValueAndTraps(t *testing.T) {
	const program = `module accesses

func replace(data: inout []i32, index: Int) -> Int
uses mem:
    let old = data[index]
    data[index] = 29
    return old * 10 + data[index]

pub func main() -> Int
uses alloc, mem:
    var data = core.make_i32(3)
    data[1] = 4
    if replace(data, PROBE) == 69 && data[1] == 29:
        return 0
    return 77
`
	for _, probe := range []string{"1", "3", "-1"} {
		t.Run(probe, func(t *testing.T) {
			root := t.TempDir()
			src := strings.ReplaceAll(program, "PROBE", probe)
			writeTestFiles(t, root, map[string]string{"accesses.tetra": src})
			bin := filepath.Join(root, "accesses")
			opt := BuildOptions{Optimization: optlevel.O3}
			if _, err := BuildFileWithStatsOpt(
				filepath.Join(root, "accesses.tetra"), bin, "linux-x64", opt,
			); err != nil {
				t.Fatal(err)
			}
			output, status := runBinary(t, bin)
			if probe == "1" {
				if status != 0 || output != "" {
					t.Fatalf("value update: exit %d, output %q", status, output)
				}
			} else if status != 1 || !strings.HasPrefix(output, "tetra: bounds trap\n") {
				t.Fatalf("invalid index: exit %d, output %q", status, output)
			}
		})
	}
}
