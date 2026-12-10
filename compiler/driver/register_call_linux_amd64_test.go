package driver

import (
	"path/filepath"
	"testing"

	"tetra_language/compiler/opt/optlevel"
)

func TestNativeCallsKeepArgumentOrderAcrossStackAndRegisterSlots(t *testing.T) {
	root := t.TempDir()
	writeTestFiles(t, root, map[string]string{"arguments.tetra": `module arguments

var calls: Int = 0

func score(a: Int, b: Int, c: Int, d: Int, e: Int, f: Int) -> Int:
    calls = calls + 1
    return a + 2 * b + 3 * c + 4 * d + 5 * e + 6 * f

func pack(a: Int, b: Int, c: Int, d: Int, e: Int, f: Int, g: Int, h: Int) -> (Int, Int, Int):
    calls = calls + 1
    return (a + 2 * b + 3 * c, d + 2 * e + 3 * f, g + 2 * h)

pub func main() -> Int:
    var turn: Int = 1
    while turn < 10:
        let first = (turn * 3) ^ 91
        let second = (turn * 5) ^ 16
        let third = (turn * 7) ^ 44
        let fourth = (turn * 11) ^ 28
        let fifth = (turn * 13) ^ 38
        let sixth = (turn * 17) ^ 50
        let seventh = (turn * 19) ^ 41
        let eighth = (turn * 23) ^ 12
        let actual = score(sixth, fifth, second, first, fourth, second)
        if actual != sixth + 2 * fifth + 9 * second + 4 * first + 5 * fourth:
            return 1
        let packed = pack(eighth, seventh, fourth, fifth, second, first, third, eighth)
        if packed.0 != eighth + 2 * seventh + 3 * fourth:
            return 2
        if packed.1 != fifth + 2 * second + 3 * first:
            return 3
        if packed.2 != third + 2 * eighth:
            return 4
        turn = turn + 1
    if calls != 18:
        return 5
    return 0
`})
	entry := filepath.Join(root, "arguments.tetra")
	for _, level := range []optlevel.Level{optlevel.O0, optlevel.O3} {
		t.Run(string(level), func(t *testing.T) {
			path := filepath.Join(root, string(level))
			if _, err := BuildFileWithStatsOpt(entry, path, "linux-x64", BuildOptions{
				Optimization: level,
			}); err != nil {
				t.Fatal(err)
			}
			if output, status := runBinary(t, path); status != 0 || output != "" {
				t.Fatalf("argument or return value changed: exit %d, output %q", status, output)
			}
		})
	}
}
