package driver

import (
	"bytes"
	"encoding/binary"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/compiler/codegen/backend/arm64"
	"tetra_language/compiler/opt/optlevel"
)

const portableArrayStores = `module fill

var data: [3]i32

func fill() -> void:
    for i in 0..<data.len:
        data[i] = i + 1

func set(index: Int) -> void:
    data[index] = 7
`

func TestARM64KeepsOnlyTheUnprovenArrayStoreCheck(t *testing.T) {
	const target = "linux-arm64"
	root := t.TempDir()
	entry := filepath.Join(root, "fill.tetra")
	writeTestFiles(t, root, map[string]string{"fill.tetra": portableArrayStores + `
pub func main() -> Int:
    return 0
`})
	for _, tc := range []struct {
		level     optlevel.Level
		fillTraps int
	}{{optlevel.O0, 1}, {optlevel.O3, 0}} {
		t.Run(string(tc.level), func(t *testing.T) {
			opt := BuildOptions{Optimization: tc.level}
			world, err := loadWorldForBuild(entry, opt)
			if err != nil {
				t.Fatal(err)
			}
			checked, err := CheckWorldOpt(world, semanticsCheckOptionsForTarget(true, target))
			if err != nil {
				t.Fatal(err)
			}
			state, err := buildMemoryStateForTarget(checked, target, opt)
			if err != nil {
				t.Fatal(err)
			}
			lowered, err := lowerMemoryStateForBuild(checked, state, target, opt, nil)
			if err != nil {
				t.Fatal(err)
			}
			funcs := lowered.Program.Funcs
			signatures := make(map[string]arm64.Signature)
			for _, fn := range funcs {
				signatures[fn.Name] = arm64Signature(fn, checked)
			}
			// Keep both probes so the executable's reachability pass cannot
			// remove one before we inspect its actual machine instructions.
			cfg := arm64.Config{Target: target, Signatures: signatures, Level: tc.level}
			data := checked.GlobalDataByModule[world.EntryModule]
			image, err := arm64.Codegen(funcs, data, checked.MainName, cfg)
			if err != nil {
				t.Fatal(err)
			}
			for fn, want := range map[string]int{"fill.fill": tc.fillTraps, "fill.set": 1} {
				start, ok := image.TextSymbols[fn]
				if !ok {
					t.Fatalf("missing ARM64 symbol %s", fn)
				}
				end := len(image.Text)
				for _, offset := range image.TextSymbols {
					if offset > start {
						end = min(end, offset)
					}
				}
				traps := 0
				for i := start; i+4 <= end; i += 4 {
					if binary.LittleEndian.Uint32(image.Text[i:i+4]) == 0xd4200000 { // brk #0
						traps++
					}
				}
				if traps != want {
					t.Errorf("%s emits %d traps, want %d", fn, traps, want)
				}
			}
		})
	}
}

func TestWasmUsesArrayStoreProofsAndTrapsOnUnprovenIndex(t *testing.T) {
	const main = `
pub func main() -> Int:
    fill()
    let index = data[1]
    if index != 2:
        return 70
    set(PROBE)
    if data[2] != 7:
        return 71
    return 0
`
	for _, target := range []string{"wasm32-web", "wasm32-wasi"} {
		t.Run(target, func(t *testing.T) {
			root := t.TempDir()
			entry := filepath.Join(root, "fill.tetra")
			compile := func(level optlevel.Level, probe string) string {
				t.Helper()
				src := portableArrayStores + strings.ReplaceAll(main, "PROBE", probe)
				writeTestFiles(t, root, map[string]string{"fill.tetra": src})
				path := filepath.Join(root, string(level)+".wasm")
				opt := BuildOptions{Optimization: level}
				if _, err := BuildFileWithStatsOpt(entry, path, target, opt); err != nil {
					t.Fatal(err)
				}
				return path
			}
			count := func(path string) int {
				t.Helper()
				code, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				return bytes.Count(code, []byte{0x4f, 0x04, 0x40, 0x00, 0x0b})
			}
			unoptimized := count(compile(optlevel.O0, "index"))
			valid := compile(optlevel.O3, "index")
			optimized := count(valid)
			if unoptimized < 2 || optimized != unoptimized-1 {
				t.Fatalf("bounds traps before %d, after %d; remove one store check",
					unoptimized, optimized)
			}
			node, err := exec.LookPath("node")
			if err != nil {
				t.Skip("node is required to run compiled stores")
			}
			runWasmExitProbe(t, node, valid, "ok")
			invalid := compile(optlevel.O3, "9")
			runWasmExitProbe(t, node, invalid, "trap")
		})
	}
}

func runWasmExitProbe(t *testing.T, node, path, expected string) {
	t.Helper()
	const script = `
const mod = new WebAssembly.Module(require("fs").readFileSync(process.argv[1]));
const expectTrap = process.argv[2] === "trap";
const exited = {};
const imports = {};
for (const spec of WebAssembly.Module.imports(mod)) {
    (imports[spec.module] ??= {})[spec.name] = code => {
        if (spec.name === "proc_exit" && code === 0) throw exited;
        throw new Error("unexpected import call: " + spec.name + " (" + code + ")");
    };
}
const { exports } = new WebAssembly.Instance(mod, imports);
try {
    const result = exports.tetra_main ? exports.tetra_main() : exports._start();
    if (expectTrap || result !== 0) throw new Error("unexpected exit: " + result);
} catch (error) {
    if (expectTrap ? !(error instanceof WebAssembly.RuntimeError) : error !== exited) {
        throw error;
    }
}
`
	if output, err := exec.Command(node, "-e", script, path, expected).CombinedOutput(); err != nil {
		t.Fatalf("Wasm exit probe: %v\n%s", err, output)
	}
}
