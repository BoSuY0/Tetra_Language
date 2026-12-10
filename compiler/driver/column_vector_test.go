package driver

import (
	"bytes"
	"debug/elf"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"tetra_language/compiler/opt/optlevel"
)

const columnVectorSource = `
module rows

struct Record:
    x: Int
    y: Int
    small_delta: Int
    small_bias: Int
    large_delta: Int
    large_bias: Int
    stamp: u64
    kind: u8

var data: [37]Record
var untouched: [37]Record

func initial_x(i: Int) -> Int:
    return 1073741825 + i

func initial_y(i: Int) -> Int:
    return 1 - 97 * i

func update() -> void:
    for i in 0..<data.len:
        var row = data[i]
        row.x = (row.x * 7 + row.y + row.small_delta + row.large_bias) ^ 16365
        row.y = ~(row.y - row.x + row.large_delta - row.small_bias) | 3
        data[i] = row

pub func main() -> Int:
    // Keep the two arrays at the same physical layout without writing the second.
    if initial_x(0) == 0:
        untouched[0] = Record(
            x: initial_x(0), y: initial_y(0),
            small_delta: -128, small_bias: 255,
            large_delta: -32768, large_bias: 65535,
            stamp: 0u64, kind: 0,
        )
    for k in 0..<data.len:
        data[k] = Record(
            x: initial_x(k),
            y: initial_y(k),
            small_delta: (k * 29 & 255) - 128,
            small_bias: k * 31 & 255,
            large_delta: (k * 1019 & 65535) - 32768,
            large_bias: k * 2351 & 65535,
            stamp: k as u64,
            kind: 19,
        )
    for _step in 0..<3:
        update()
    for i in 0..<data.len:
        var x = initial_x(i)
        var y = initial_y(i)
        let small_delta = (i * 29 & 255) - 128
        let small_bias = i * 31 & 255
        let large_delta = (i * 1019 & 65535) - 32768
        let large_bias = i * 2351 & 65535
        for _check_step in 0..<3:
            x = (x * 7 + y + small_delta + large_bias) ^ 16365
            y = ~(y - x + large_delta - small_bias) | 3
        let row = data[i]
        if row.x != x || row.y != y || row.stamp != i as u64 || row.kind != 19:
            return i + 1
    if untouched[0].x != 0:
        return 38
    return 0
`

func TestColumnVectorUsesNEONInARM64Executable(t *testing.T) {
	root := t.TempDir()
	entry := filepath.Join(root, "rows.tetra")
	path := filepath.Join(root, "rows")
	writeTestFiles(t, root, map[string]string{"rows.tetra": columnVectorSource})
	opt := BuildOptions{Optimization: optlevel.O3}
	if _, err := BuildFileWithStatsOpt(entry, path, "linux-arm64", opt); err != nil {
		t.Fatal(err)
	}
	image, err := elf.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer image.Close()
	section := image.Section(".text")
	if section == nil {
		t.Fatal("ARM64 executable has no text section")
	}
	text, err := section.Data()
	if err != nil {
		t.Fatal(err)
	}
	var mul, load, store, extendByte, extendWord bool
	for len(text) >= 4 {
		word := image.ByteOrder.Uint32(text)
		text = text[4:]
		mul = mul || word&0xffe0fc00 == 0x4ea09c00 // mul vD.4s, vN.4s, vM.4s
		load = load || word&0xffc00000 == 0x3dc00000 || word&0xffe0fc00 == 0x3ce06800
		store = store || word&0xffc00000 == 0x3d800000 || word&0xffe0fc00 == 0x3ca06800
		extendByte = extendByte || word&0xfffffc00 == 0x0f08a400 // sshll vD.8h, vN.8b, #0
		extendWord = extendWord || word&0xfffffc00 == 0x2f10a400 // ushll vD.4s, vN.4h, #0
	}
	if !mul || !load || !store {
		t.Fatalf("missing NEON instructions: multiply=%v load=%v store=%v", mul, load, store)
	}
	if !extendByte || !extendWord {
		t.Fatalf("missing NEON widening: byte=%v word=%v", extendByte, extendWord)
	}
	if runtime.GOOS == "linux" && runtime.GOARCH == "arm64" {
		if output, status := runBinary(t, path); status != 0 || output != "" {
			t.Fatalf("ARM64 column update exited %d: %q", status, output)
		}
	}
}

func TestColumnVectorRunsInWasmEngine(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is required to run the WebAssembly executable")
	}
	const script = `
const path = process.argv[1];
const mod = new WebAssembly.Module(require("fs").readFileSync(path));
const exit = {};
const imports = {};
for (const spec of WebAssembly.Module.imports(mod)) {
    if (spec.kind !== "function") throw new Error("unexpected import: " + spec.name);
    (imports[spec.module] ??= {})[spec.name] = code => {
        if (spec.name === "proc_exit" && code === 0) throw exit;
        throw new Error("unexpected import call: " + spec.name + " (" + code + ")");
    };
}
const { exports } = new WebAssembly.Instance(mod, imports);
try {
    const result = exports.tetra_main ? exports.tetra_main() : exports._start();
    if (result !== 0) throw new Error("column update exited " + result);
} catch (error) {
    if (error !== exit) throw error;
}
`
	root := t.TempDir()
	entry := filepath.Join(root, "rows.tetra")
	writeTestFiles(t, root, map[string]string{"rows.tetra": columnVectorSource})
	for _, target := range []string{"wasm32-web", "wasm32-wasi"} {
		t.Run(target, func(t *testing.T) {
			path := filepath.Join(root, target+".wasm")
			opt := BuildOptions{Optimization: optlevel.O3}
			if _, err := BuildFileWithStatsOpt(entry, path, target, opt); err != nil {
				t.Fatal(err)
			}
			image, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Contains(image, []byte{0xfd, 0xb5, 0x01}) {
				t.Fatal("WASM image lacks i32x4.mul")
			}
			if !bytes.Contains(image, []byte{0xfd, 0x87, 0x01, 0xfd, 0xa7, 0x01}) {
				t.Fatal("WASM image lacks signed byte widening")
			}
			if output, err := exec.Command(node, "-e", script, path).CombinedOutput(); err != nil {
				t.Fatalf("WASM column update: %v\n%s", err, output)
			}
		})
	}
}
