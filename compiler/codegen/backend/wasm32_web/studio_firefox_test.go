package wasm32_web_test

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestStudioFirefoxFallback(t *testing.T) {
	checkStudioFirefox(t, buildStudioWeb(t))
}

func checkStudioFirefox(t *testing.T, root string) {
	t.Helper()
	firefox, err := exec.LookPath("firefox")
	if err != nil {
		t.Skip("Firefox is required for the Studio fallback check")
	}
	page := filepath.Join(root, "index.html")
	launch, err := os.ReadFile(page)
	if err != nil {
		t.Fatal(err)
	}
	check := strings.Replace(string(launch), "</body>", studioFallbackCheck+"\n</body>", 1)
	if err := os.WriteFile(page, []byte(check), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Run("Canvas2D", func(t *testing.T) { runFirefoxStudio(t, firefox, root, "2d") })
	t.Run("WebGL2", func(t *testing.T) {
		if os.Getenv("TETRA_STUDIO_FIREFOX_HEADED") != "1" {
			t.Skip("Firefox WebGL2 requires a display; set TETRA_STUDIO_FIREFOX_HEADED=1")
		}
		runFirefoxStudio(t, firefox, root, "webgl2")
	})
}

func runFirefoxStudio(t *testing.T, firefox, root, backend string) {
	t.Helper()
	result := make(chan string, 1)
	mux := http.NewServeMux()
	mux.Handle("/", http.FileServer(http.Dir(root)))
	mux.HandleFunc("POST /result", func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 4096))
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		select {
		case result <- string(body):
		default:
		}
	})
	server := httptest.NewServer(mux)
	defer server.Close()

	profile := t.TempDir()
	prefs := fmt.Sprintf(`user_pref("dom.webgpu.enabled", false);
user_pref("webgl.disabled", %t);
user_pref("webgl.force-enabled", true);
user_pref("browser.shell.checkDefaultBrowser", false);
user_pref("network.captive-portal-service.enabled", false);
user_pref("network.connectivity-service.enabled", false);
user_pref("toolkit.telemetry.enabled", false);
`, backend == "2d")
	if err := os.WriteFile(filepath.Join(profile, "user.js"), []byte(prefs), 0o600); err != nil {
		t.Fatal(err)
	}
	args := []string{"--no-remote", "--profile", profile}
	if os.Getenv("TETRA_STUDIO_FIREFOX_HEADED") != "1" {
		args = append(args, "--headless")
	}
	args = append(args, server.URL+"/?backend="+backend)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, firefox, args...)
	logPath := filepath.Join(profile, "firefox.log")
	log, err := os.Create(logPath)
	if err != nil {
		t.Fatal(err)
	}
	defer log.Close()
	cmd.Stdout, cmd.Stderr = log, log
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	exit := make(chan error, 1)
	go func() { exit <- cmd.Wait() }()
	var got string
	select {
	case got = <-result:
		cancel()
		<-exit
	case err := <-exit:
		got = fmt.Sprintf("Firefox closed before the Studio check: %v", err)
	case <-ctx.Done():
		<-exit
		got = "Firefox timed out before the Studio check"
	}
	if got != "exit:0" {
		output, _ := os.ReadFile(logPath)
		t.Fatalf("Studio Firefox %s: %s\n%s", backend, got, output)
	}
}

const studioFallbackCheck = `<script>
const expectedBackend = new URL(location).searchParams.get("backend");
const canvas = () => document.querySelector("[data-tetra-surface-web-window]");
const root = document.querySelector("#tetra-surface-root");
const dpr = value => Object.defineProperty(window, "devicePixelRatio", {
  value, configurable: true,
});
const geometry = (w, h, scale) => {
  root.style.width = w + "px";
  root.style.height = h + "px";
  dpr(scale);
};
geometry(920, 584, 1);
const originalContext = HTMLCanvasElement.prototype.getContext;
let screen, backend;
let appMemory;
const instantiate = WebAssembly.instantiate;
WebAssembly.instantiate = async (...args) => {
  const result = await instantiate(...args);
  const { exports } = result.instance || result;
  if (exports.tetra_main) appMemory = exports.memory;
  return result;
};
HTMLCanvasElement.prototype.getContext = function (name, options) {
  const isScreen = this === canvas();
  const context = originalContext.call(this, name, isScreen && name === "webgl2" ?
    { ...options, preserveDrawingBuffer: true } : options);
  if (isScreen && context && ["webgl2", "2d"].includes(name)) {
    screen = context;
    backend = name;
  }
  return context;
};
function sample(x, y, w = 1, h = 1) {
  if (backend === "2d") return screen.getImageData(x, y, w, h).data;
  const data = new Uint8Array(w * h * 4);
  screen.readPixels(x, canvas().height - y - h, w, h, screen.RGBA, screen.UNSIGNED_BYTE, data);
  return data;
}
function pixel(x, y) {
  return sample(Math.floor(x * devicePixelRatio), Math.floor(y * devicePixelRatio)).join();
}
async function wait(check, message) {
  const end = performance.now() + 15000;
  while (performance.now() < end) {
    if (root.getAttribute("role") === "alert") throw Error(root.textContent);
    if (check()) return;
    await new Promise(resolve => requestAnimationFrame(resolve));
  }
  throw Error(message);
}
function click(x, y) {
  const target = canvas(), rect = target.getBoundingClientRect();
  for (const [type, buttons] of [["pointerdown", 1], ["pointerup", 0]]) {
    target.dispatchEvent(new PointerEvent(type, {
      bubbles: true, button: 0, buttons, clientX: rect.left + x, clientY: rect.top + y,
    }));
  }
}
async function check() {
  if (navigator.gpu) throw Error("Firefox test profile did not disable WebGPU");
  const base = "19,21,32,255", accent = "182,170,255,255";
  await wait(() => screen && canvas() && pixel(910, 566) === base, "missing first frame");
  if (backend !== expectedBackend) throw Error("expected " + expectedBackend + ", got " + backend);
  await wait(() => pixel(60, 256) === accent, "missing primary control");
  // The last letters in WASM MEMORY extend beyond the old RSS label.
  if (!sample(689, 22, 40, 13).some((byte, i) => i % 4 === 0 && byte > 70)) {
    throw Error("missing Wasm memory label");
  }
  const memoryLabel = () => sample(645, 42, 100, 16).join();
  const previous = memoryLabel();
  appMemory.grow(32);
  await wait(() => memoryLabel() !== previous, "linear memory telemetry did not update");
  click(253, 420);
  await wait(() => pixel(491, 489) === "129,225,198,255", "slider did not update progress");
  click(700, 296);
  const editor = () => document.querySelector("textarea:not([hidden])");
  await wait(() => editor()?.value.startsWith("Привіт"), "Cyrillic editor did not receive focus");
  click(531, 106);
  await wait(() => pixel(524, 126) === accent, "Liquid Glass tab did not activate");
  const top = sample(61, 243), bottom = sample(61, 294);
  if (bottom[0] - top[0] < 50 || pixel(90, 369) === pixel(459, 275)) {
    throw Error("Liquid Glass backdrop was not rendered");
  }
  click(235, 106);
  await wait(() => pixel(230, 126) === accent, "Layouts tab did not activate");
  geometry(1031, 617, 1.25);
  await wait(() => canvas()?.width === 1289 && canvas()?.height === 771 &&
    pixel(1021, 599) === base, "incorrect fractional backing size or stale pixels");
  const ink = sample(100, 32, 200, 26);
  let coverage = 0;
  for (let i = 0; i < ink.length; i += 4) if (ink[i] >= 50 && ink[i] < 230) coverage++;
  if (coverage < 30) throw Error("HiDPI title has no grayscale edges");
  if (backend === "webgl2") {
    await wait(() => pixel(230, 127) === accent, "resize reset the active tab");
    const old = canvas();
    screen.getExtension("WEBGL_lose_context").loseContext();
    await wait(() => backend === "2d" && canvas() !== old && pixel(1021, 599) === base,
      "Canvas2D did not recover from WebGL2 context loss");
    await wait(() => pixel(230, 127) === accent, "context loss reset the active tab");
  }
  canvas().dispatchEvent(new KeyboardEvent("keydown", {
    key: "q", code: "KeyQ", ctrlKey: true, bubbles: true, cancelable: true,
  }));
  await wait(() => !canvas(), "Studio did not close");
}
check().then(() => "exit:0", error => String(error) + "\n" + (error.stack || ""))
  .then(result => fetch("/result", { method: "POST", body: result }));
</script>`
