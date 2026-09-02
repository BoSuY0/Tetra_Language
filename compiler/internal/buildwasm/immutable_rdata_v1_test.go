package buildwasm

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/compiler/internal/backend/wasm32_wasi"
	"tetra_language/compiler/internal/backend/wasm32_web"
	"tetra_language/compiler/internal/ir"
)

func TestImmutableRDataV1CopiesBeforePublication(t *testing.T) {
	source := []byte("immutable")
	published := PublishImmutableRDataV1(source)
	source[0] = 'X'
	if !bytes.Equal(published, []byte("immutable")) {
		t.Fatalf("published RData aliases producer: %q", published)
	}
}

func TestImmutableRDataV1RejectsGeneratedStore(t *testing.T) {
	err := ValidateGeneratedWasmStoresV1(0x1000, 0x100, []WasmStoreIntervalV1{
		{Offset: 0x1080, Bytes: 4},
	})
	if err == nil || !strings.Contains(err.Error(), "immutable RData") {
		t.Fatalf("store error = %v", err)
	}
	if err := ValidateGeneratedWasmStoresV1(0x1000, 0x100, []WasmStoreIntervalV1{
		{Offset: 0x1100, Bytes: 4},
	}); err != nil {
		t.Fatalf("non-overlapping store: %v", err)
	}
	for _, store := range []WasmStoreIntervalV1{
		{Offset: 0x0ffd, Bytes: 4},
		{Offset: 0x10ff, Bytes: 2},
	} {
		if err := ValidateGeneratedWasmStoresV1(0x1000, 0x100, []WasmStoreIntervalV1{store}); err == nil {
			t.Fatalf("partially overlapping store %+v was accepted", store)
		}
	}
	if err := ValidateGeneratedWasmStoresV1(0x1000, 0x100, []WasmStoreIntervalV1{
		{Offset: 0x0ffc, Bytes: 4},
	}); err != nil {
		t.Fatalf("store ending at RData start: %v", err)
	}
	if err := ValidateGeneratedWasmStoresV1(0x1000, 0x100, []WasmStoreIntervalV1{
		{Offset: 0x2000, Bytes: 0},
	}); err == nil || !strings.Contains(err.Error(), "zero width") {
		t.Fatalf("zero-width store error = %v", err)
	}
}

func TestImmutableRDataV1RejectsUnknownBlobStorageClass(t *testing.T) {
	fn := ir.IRFunc{
		Name:        "main",
		ReturnSlots: 1,
		Instrs: []ir.IRInstr{
			{
				Kind:        ir.IRStrLit,
				Str:         []byte("invalid"),
				BlobStorage: ir.IRBlobStorageV1(2),
			},
			{Kind: ir.IRReturn},
		},
	}

	wasiObject, err := wasm32_wasi.CodegenObject([]ir.IRFunc{fn}, "main")
	if err != nil {
		t.Fatalf("WASI CodegenObject: %v", err)
	}
	if _, err := wasm32_wasi.LinkObject(wasiObject); err == nil ||
		!strings.Contains(err.Error(), "invalid blob storage class") {
		t.Fatalf("WASI invalid storage error = %v", err)
	}

	webObject, err := wasm32_web.CodegenObject([]ir.IRFunc{fn}, "main")
	if err != nil {
		t.Fatalf("Web CodegenObject: %v", err)
	}
	if _, err := wasm32_web.LinkObject(webObject); err == nil ||
		!strings.Contains(err.Error(), "invalid blob storage class") {
		t.Fatalf("Web invalid storage error = %v", err)
	}
}

func TestImmutableSegmentWasmRDataRejectsGeneratedStoreInRealEngine(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is required for the real WebAssembly store-rejection probe")
	}
	for _, tc := range []struct {
		name   string
		prefix []ir.IRInstr
	}{
		{name: "linear"},
		{name: "control-flow", prefix: []ir.IRInstr{{Kind: ir.IRLabel, Label: 1}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fn := ir.IRFunc{
				Name:        "main",
				ReturnSlots: 1,
				Instrs: append(append([]ir.IRInstr(nil), tc.prefix...), []ir.IRInstr{
					{Kind: ir.IRStrLit, Str: []byte("immutable")},
					{Kind: ir.IRConstI32, Imm: 0},
					{Kind: ir.IRConstI32, Imm: 'X'},
					{Kind: ir.IRIndexStoreU8},
					{Kind: ir.IRConstI32, Imm: 0},
					{Kind: ir.IRReturn},
				}...),
			}

			wasiObject, err := wasm32_wasi.CodegenObject([]ir.IRFunc{fn}, "main")
			if err != nil {
				t.Fatalf("WASI CodegenObject: %v", err)
			}
			wasiModule, err := wasm32_wasi.LinkObject(wasiObject)
			if err != nil {
				t.Fatalf("WASI LinkObject: %v", err)
			}
			runWasmRDataProbeV1(t, node, "wasi", wasiModule, 'i', true)

			webObject, err := wasm32_web.CodegenObject([]ir.IRFunc{fn}, "main")
			if err != nil {
				t.Fatalf("Web CodegenObject: %v", err)
			}
			webModule, err := wasm32_web.LinkObject(webObject)
			if err != nil {
				t.Fatalf("Web LinkObject: %v", err)
			}
			runWasmRDataProbeV1(t, node, "web", webModule, 'i', true)
		})
	}
}

func TestImmutableSegmentWasmMutableBlobDoesNotAliasRData(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is required for the real WebAssembly mutable-data probe")
	}
	fn := ir.IRFunc{
		Name:        "main",
		ReturnSlots: 1,
		Instrs: []ir.IRInstr{
			{Kind: ir.IRStrLit, Str: []byte{'A'}},
			{Kind: ir.IRWrite},
			{
				Kind:        ir.IRStrLit,
				Str:         []byte{'A'},
				BlobStorage: ir.IRBlobStorageMutableV1,
			},
			{Kind: ir.IRConstI32, Imm: 0},
			{Kind: ir.IRConstI32, Imm: 'B'},
			{Kind: ir.IRIndexStoreU8},
			{Kind: ir.IRConstI32, Imm: 0},
			{Kind: ir.IRReturn},
		},
	}

	wasiObject, err := wasm32_wasi.CodegenObject([]ir.IRFunc{fn}, "main")
	if err != nil {
		t.Fatalf("WASI CodegenObject: %v", err)
	}
	wasiModule, err := wasm32_wasi.LinkObject(wasiObject)
	if err != nil {
		t.Fatalf("WASI LinkObject: %v", err)
	}
	runWasmRDataProbeV1(t, node, "wasi", wasiModule, 'A', false)

	webObject, err := wasm32_web.CodegenObject([]ir.IRFunc{fn}, "main")
	if err != nil {
		t.Fatalf("Web CodegenObject: %v", err)
	}
	webModule, err := wasm32_web.LinkObject(webObject)
	if err != nil {
		t.Fatalf("Web LinkObject: %v", err)
	}
	runWasmRDataProbeV1(t, node, "web", webModule, 'A', false)
}

func runWasmRDataProbeV1(
	t *testing.T,
	node string,
	target string,
	module []byte,
	wantInitialByte byte,
	wantTrap bool,
) {
	t.Helper()
	modulePath := filepath.Join(t.TempDir(), target+".wasm")
	if err := os.WriteFile(modulePath, module, 0o600); err != nil {
		t.Fatalf("write %s module: %v", target, err)
	}
	script := `const fs = require("fs");
const target = process.argv[1];
const bytes = fs.readFileSync(process.argv[2]);
const imports = target === "wasi"
  ? {wasi_snapshot_preview1: {fd_write() { return 0; }, proc_exit() { throw new Error("__PROC_EXIT__"); }}}
  : {"tetra_web_v0.4.0": {console_log() {}, panic() {}}};
WebAssembly.instantiate(bytes, imports).then(({instance}) => {
  if (new Uint8Array(instance.exports.memory.buffer)[0x1000] !== Number(process.argv[3])) {
    throw new Error("immutable RData was not initialized before publication");
  }
  let trapped = false;
  try {
    if (target === "wasi") instance.exports._start();
    else instance.exports.tetra_main();
  } catch (error) {
	if (!(target === "wasi" && error.message === "__PROC_EXIT__")) {
	  if (!(error instanceof WebAssembly.RuntimeError)) throw error;
	  trapped = true;
	}
  }
  if (process.argv[4] === "mutable" && !trapped) {
	const memory = new Uint8Array(instance.exports.memory.buffer);
	if (memory[0x1000] !== 65 || memory[0x1001] !== 66) {
	  throw new Error("mutable data aliased or changed immutable RData");
	}
  }
  process.stdout.write(trapped ? "trap" : "pass");
}).catch(error => { console.error(error); process.exit(1); });`
	output, err := exec.Command(
		node,
		"-e",
		script,
		target,
		modulePath,
		fmt.Sprint(wantInitialByte),
		map[bool]string{true: "trap", false: "mutable"}[wantTrap],
	).CombinedOutput()
	if err != nil {
		t.Fatalf("%s real WebAssembly probe: %v\n%s", target, err, output)
	}
	want := "pass"
	if wantTrap {
		want = "trap"
	}
	if got := strings.TrimSpace(string(output)); got != want {
		t.Fatalf("%s real WebAssembly probe = %q, want %q", target, got, want)
	}
}
