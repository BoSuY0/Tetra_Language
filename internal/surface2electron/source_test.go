package surface2electron

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestElectronStudioSourceMirrorsCanonicalIdleWorkloadWithoutRemoteRuntime(t *testing.T) {
	root := filepath.Join("..", "..", "benchmarks", "surface2-electron-studio")
	files := make(map[string]string)
	for _, name := range []string{"main.js", "action_ack.js", "action_channel.js", "index.html", "styles.css", "renderer.js", "package.json"} {
		raw, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			t.Fatalf("read parity source %s: %v", name, err)
		}
		files[name] = string(raw)
		for _, forbidden := range []string{"http://", "https://", "nodeIntegration: true", "contextIsolation: false", "sandbox: false", "webSecurity: false"} {
			if strings.Contains(files[name], forbidden) {
				t.Fatalf("%s contains forbidden runtime/source %q", name, forbidden)
			}
		}
	}
	main := files["main.js"]
	for _, required := range []string{"width: 1280", "height: 800", "useContentSize: true", "frame: false", "nodeIntegration: false", "contextIsolation: true", "sandbox: true", "setApplicationMenu(null)", "loadFile(\"index.html\")", "did-finish-load", "dataset.tetraReady", "writeTargetReadyAck", "createInteractiveActionChannel", "sendInputEvent", "awaitRendererFrame"} {
		if !strings.Contains(main, required) {
			t.Fatalf("main.js lacks %q", required)
		}
	}
	channel := files["action_channel.js"]
	for _, required := range []string{"TETRA_SURFACE2_ACTION_COMMAND_FD", "TETRA_SURFACE2_ACTION_RECEIPT_FD", "0x41325354", "0x52325354", "decodeActionCommand", "encodeActionReceipt", "targetMonotonicMicros"} {
		if !strings.Contains(channel, required) {
			t.Fatalf("action_channel.js lacks %q", required)
		}
	}
	ack := files["action_ack.js"]
	for _, required := range []string{"tetra.surface2.performance.target-action-ack.v1", "TETRA_SURFACE2_ACTION_ACK_PATH", "TETRA_SURFACE2_ACTION_TRACE_SHA256", "TETRA_SURFACE2_WORKLOAD_ID", "flag: \"wx\"", "completed_steps: 2", "electron-main-renderer-v1"} {
		if !strings.Contains(ack, required) {
			t.Fatalf("action_ack.js lacks %q", required)
		}
	}
	html := files["index.html"]
	for _, required := range []string{"TETRA", "STUDIO", "PROJECT", "v tetra-surface", "main.tetra", "design", "tests", "Привіт, Surface 👋", "Command palette", "Ctrl+P", "PROBLEMS", "OUTPUT", "TERMINAL", "No problems detected", "OK", "Build succeeded", "Ready"} {
		if !strings.Contains(html, required) {
			t.Fatalf("index.html lacks canonical Studio label %q", required)
		}
	}
	css := files["styles.css"]
	for _, required := range []string{"NotoSans-UI.ttf", "grid-template-columns: 56px 220px 1fr", "grid-template-rows: 48px 40px 1fr 120px 32px", "#1b222d", "#222a39", "#3f78ff"} {
		if !strings.Contains(css, required) {
			t.Fatalf("styles.css lacks parity token/layout %q", required)
		}
	}
	renderer := files["renderer.js"]
	for _, required := range []string{"dataset.tetraReady = \"true\"", "event.ctrlKey", "event.key.toLowerCase() === \"p\"", "palette.hidden"} {
		if !strings.Contains(renderer, required) {
			t.Fatalf("renderer.js lacks %q", required)
		}
	}
	if !strings.Contains(files["package.json"], `"main": "main.js"`) || strings.Contains(files["package.json"], "react") {
		t.Fatal("package.json does not identify the direct non-React Electron entry")
	}
}

func TestElectronInteractiveActionChannelCodecPreservesExactUTF8AndReceiptIdentity(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skipf("node unavailable: %v", err)
	}
	modulePath, err := filepath.Abs(filepath.Join("..", "..", "benchmarks", "surface2-electron-studio", "action_channel.js"))
	if err != nil {
		t.Fatal(err)
	}
	script := `
const channel = require(process.argv[1]);
const target = Buffer.from("editor", "utf8");
const value = Buffer.from("Привіт 👋", "utf8");
const raw = Buffer.alloc(28 + target.length + value.length);
raw.writeUInt32LE(0x41325354, 0);
raw.writeUInt32LE(1, 4);
raw.writeUInt32LE(3, 8);
raw.writeUInt32LE(3, 12);
raw.writeUInt32LE(target.length, 16);
raw.writeUInt32LE(value.length, 20);
target.copy(raw, 28);
value.copy(raw, 28 + target.length);
const decoded = channel.decodeActionCommand(raw);
const receipt = channel.encodeActionReceipt({sequence: 3, completion: "presented", generation: 7n, targetMonotonicMicros: 123456n, driver: ""});
process.stdout.write(JSON.stringify({decoded, receipt: receipt.toString("hex")}));
`
	output, err := exec.Command(node, "-e", script, modulePath).CombinedOutput()
	if err != nil {
		t.Fatalf("Electron action channel codec: %v\n%s", err, output)
	}
	var result struct {
		Decoded struct {
			Bytes    int    `json:"bytes"`
			Sequence int    `json:"sequence"`
			Kind     string `json:"kind"`
			Target   string `json:"target"`
			Value    string `json:"value"`
		} `json:"decoded"`
		Receipt string `json:"receipt"`
	}
	if err := json.Unmarshal(output, &result); err != nil {
		t.Fatalf("decode Electron action channel result: %v output=%q", err, output)
	}
	if result.Decoded.Bytes <= 28 || result.Decoded.Sequence != 3 || result.Decoded.Kind != "text" ||
		result.Decoded.Target != "editor" || result.Decoded.Value != "Привіт 👋" ||
		!strings.HasPrefix(result.Receipt, "54533252010000000300000002000000070000000000000040e2010000000000") {
		t.Fatalf("Electron action channel round trip = %#v", result)
	}
}
