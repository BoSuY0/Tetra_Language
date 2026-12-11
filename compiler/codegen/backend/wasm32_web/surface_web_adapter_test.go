package wasm32_web_test

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	compiler "tetra_language/compiler"
)

func TestWebShaderBundleTracksIncrementalShaderEdit(t *testing.T) {
	tmp := t.TempDir()
	input, output := filepath.Join(tmp, "app.t4"), filepath.Join(tmp, "app.wasm")
	const source = `module app

@shader(fragment)
func shade() -> vec4:
    if comptime TargetCaps.has_gpu && TargetCaps.has_compute:
        return vec4(0.125, 0, 0, 1)
    else:
        return unavailable_for_web()

func main() -> Int:
    return 0
`
	write := func(text string) {
		t.Helper()
		if err := os.WriteFile(input, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	options := compiler.BuildOptions{Jobs: 1}
	session := compiler.NewIncrementalBuildSession()
	for _, edit := range []struct{ text, literal string }{
		{source, "0x3e000000u"},
		{strings.Replace(source, "0.125", "0.25", 1), "0x3e800000u"},
	} {
		write(edit.text)
		if _, err := session.BuildFileWithStatsOpt(input, output, "wasm32-web", options); err != nil {
			t.Fatal(err)
		}
		wasm, err := os.ReadFile(output)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Contains(wasm, []byte("tetra.wgsl.v1")) ||
			!bytes.Contains(wasm, []byte(edit.literal)) {
			t.Fatalf("missing WGSL for literal %s", edit.literal)
		}
	}
}

func TestWebSurfaceRenderGraphAdapter(t *testing.T) {
	chromium, err := exec.LookPath("chromium")
	if err != nil {
		t.Skip("Chromium is required for the browser adapter smoke")
	}
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("Node is required for the Chromium result reader")
	}
	root := t.TempDir()
	surface := filepath.Join("..", "..", "..", "..", "packages", "tetra-surface")
	source := filepath.Join(surface, "tests", "web_adapter_smoke.t4")
	out := filepath.Join(root, "smoke.wasm")
	if _, err := compiler.BuildFileWithStatsOpt(
		source, out, "wasm32-web", compiler.BuildOptions{Jobs: 1},
	); err != nil {
		t.Fatal(err)
	}
	pollSource := filepath.Join(root, "poll.t4")
	if err := os.WriteFile(pollSource, []byte(webPollApp), 0o600); err != nil {
		t.Fatal(err)
	}
	pollOptions := compiler.BuildOptions{
		Jobs: 1, DependencyRoots: []compiler.ModuleRoot{{Root: surface}},
	}
	if _, err := compiler.BuildFileWithStatsOpt(
		pollSource, filepath.Join(root, "poll.wasm"), "wasm32-web", pollOptions,
	); err != nil {
		t.Fatal(err)
	}
	page := filepath.Join(root, "index.html")
	if err := os.WriteFile(page, []byte(webAdapterPage), 0o600); err != nil {
		t.Fatal(err)
	}
	args := []string{
		"--disable-background-networking",
		"--host-resolver-rules=MAP * ~NOTFOUND, EXCLUDE 127.0.0.1, EXCLUDE localhost",
	}
	if runtime.GOOS == "linux" {
		// Chromium places a Unix socket under TMPDIR. The Go test path can be too long.
		cache, err := filepath.Abs(filepath.Join("..", "..", "..", "..", ".cache"))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(cache, 0o700); err != nil {
			t.Fatal(err)
		}
		t.Setenv("TMPDIR", cache)
		args = append(args, "--enable-features=Vulkan", "--use-angle=vulkan",
			"--disable-vulkan-surface", "--enable-unsafe-swiftshader")
	}
	if got := runRealWebGPUPage(t, chromium, node, root, args...); got != "exit:0" {
		t.Fatalf("Web adapter smoke: %s", got)
	}
}

const webPollApp = `module poll

import lib.platform.web.frame_wait as wait
import lib.platform.web.host as web

var entries: Int = 0

func main() -> Int
uses alloc, io, link, mem:
    entries += 1
    if entries != 1:
        return 1
    var req = core.make_i32(web.REQUEST_WORDS)
    let window = web.open(req, 8, 8, "Polling test")
    if window <= 0:
        return 2
    var info = core.make_i32(web.INFO_WORDS)
    var previous = 0u64
    for i in 0..<3:
        if wait.poll(window) != web.OK:
            return 3
        req[0] = web.INFO
        req[1] = window
        if web.output_words(req, 2, info) != web.OK:
            return 4
        let elapsed = web.frame_clock(info).now_ns
        if elapsed <= previous:
            return 5
        previous = elapsed
    req[0] = web.CLOSE
    return web.action(req, 2)
`

const webAdapterPage = `<!doctype html>
<meta charset="utf-8">
<pre id="result">startup</pre>
<script type="module">
import { instantiateTetra, readTetraWGSL, runTetra } from "./smoke.mjs";
const result = document.querySelector("#result");
const assert = (condition, text) => { if (!condition) throw new Error(text); };
const requireImports = module => {
  const allowed = new Set([
    "tetra_web_v0.4.0.console_log", "tetra_web_v0.4.0.panic",
    "tetra_surface_web_v1.tetra_surface_web", "tetra.runtime.scalar_trap_v1",
  ]);
  for (const { module: namespace, name, kind } of WebAssembly.Module.imports(module)) {
    assert(kind === "function" && allowed.delete(namespace + "." + name),
      "disallowed Wasm import " + namespace + "." + name);
  }
  assert(!allowed.has("tetra_surface_web_v1.tetra_surface_web"), "missing browser command import");
};
let device, texture;
if (globalThis.GPUCanvasContext) {
  const configure = GPUCanvasContext.prototype.configure;
  GPUCanvasContext.prototype.configure = function(descriptor) {
    device = descriptor.device;
    return configure.call(this, { ...descriptor,
      usage: GPUTextureUsage.RENDER_ATTACHMENT | GPUTextureUsage.COPY_SRC,
    });
  };
  const current = GPUCanvasContext.prototype.getCurrentTexture;
  GPUCanvasContext.prototype.getCurrentTexture = function() {
    texture = current.call(this);
    return texture;
  };
}
async function snapshot(canvas, backend) {
  const width = canvas.width, height = canvas.height;
  const read = (bytes, stride, bgra = false, bottomUp = false) => (x, y = height / 2) => {
    const i = stride * (bottomUp ? height - y - 1 : y) + x * 8;
    return [bytes[i + (bgra ? 2 : 0)], bytes[i + 1],
      bytes[i + (bgra ? 0 : 2)], bytes[i + 3]];
  };
  if (backend === 1) {
    const buffer = device.createBuffer({
      size: 256 * height, usage: GPUBufferUsage.COPY_DST | GPUBufferUsage.MAP_READ,
    });
    const bgra = texture.format.startsWith("bgra");
    const encoder = device.createCommandEncoder();
    encoder.copyTextureToBuffer({ texture }, { buffer, bytesPerRow: 256 }, [width, height]);
    device.queue.submit([encoder.finish()]);
    try {
      await buffer.mapAsync(GPUMapMode.READ);
      return read(new Uint8Array(buffer.getMappedRange()).slice(), 256, bgra);
    } finally {
      buffer.destroy();
    }
  }
  if (backend === 2) {
    const gl = canvas.getContext("webgl2");
    const pixels = new Uint8Array(width * height * 4);
    gl.readPixels(0, 0, width, height, gl.RGBA, gl.UNSIGNED_BYTE, pixels);
    return read(pixels, width * 4, false, true);
  }
  return read(canvas.getContext("2d").getImageData(0, 0, width, height).data, width * 4);
}
function input(canvas) {
  const pointer = (type, buttons, x) => canvas.dispatchEvent(new PointerEvent(type, {
    clientX: canvas.offsetLeft + x, clientY: canvas.offsetTop + 2,
    buttons, button: 0, pointerId: 1,
  }));
  pointer("pointerdown", 1, 2);
  pointer("pointermove", 1, 5);
  pointer("pointerup", 0, 5);
  canvas.dispatchEvent(new WheelEvent("wheel", { deltaY: 2, cancelable: true }));
  canvas.dispatchEvent(new KeyboardEvent("keydown", { key: "Ж", code: "Semicolon" }));
}
async function run(backend, enableWebGPU, enableWebGL2) {
  result.textContent = backend;
  const canvas = document.createElement("canvas");
  canvas.style.cssText = "width:8px;height:8px;display:block";
  document.body.appendChild(canvas);
  let loaded, wrote = "", firstFrame = false, sentInput = false, captured = false, count = 0;
  try {
    await new Promise(async (resolve, reject) => {
      try {
        loaded = await instantiateTetra("./smoke.wasm", null, null, null, null, {
          canvas, enableWebGPU, enableWebGL2,
          clipboard: {
            writeText: async text => { wrote = text; },
            readText: async () => "Ж",
          },
          onDiagnostic: text => reject(new Error(text)),
          async onFrame(status) {
            try {
              const app = loaded.instance.exports;
              assert(status === 0, "frame status " + status);
              assert(app.web_adapter_backend() === backend, "unexpected backend");
              count++;
              if (count >= 2 && !firstFrame) {
                firstFrame = true;
                assert(canvas.width === 16 && canvas.height === 16, "initial HiDPI extent");
                const pixels = await snapshot(canvas, backend);
                assert(pixels(1, 2).join() === "20,40,80,255", "upper pixel " + pixels(1, 2));
                assert(pixels(1, 14).join() === "20,40,48,255", "lower pixel " + pixels(1, 14));
                if (backend === 1) {
                  const left = pixels(3, 2)[0], right = pixels(4, 2)[0];
                  assert(left > 40 && left < 60, "blur left edge");
                  assert(right > 60 && right < 80, "blur right edge");
                }
                canvas.style.width = "12px";
                input(canvas);
                sentInput = true;
              }
              if (sentInput && !captured && app.web_adapter_observed() === 31) {
                captured = true;
                assert(canvas.width === 24 && canvas.height === 16, "resized HiDPI extent");
                const pixel = (await snapshot(canvas, backend))(1, 2);
                assert(pixel.join() === "20,104,80,255", "interactive pixel " + pixel);
                assert(app.web_adapter_frames() >= 3 && wrote === "Ж", "frame/clipboard callback");
                resolve();
              }
              assert(count < 20, "missing input: " + app.web_adapter_observed());
            } catch (error) {
              reject(error);
            }
          },
        });
        requireImports(loaded.module);
        const shaders = readTetraWGSL(loaded.module);
        assert(shaders.length === 4 && new Set(shaders.map(s => s.Stage)).size === 3,
          "missing bundled stages");
        assert(shaders.some(s => s.Source.includes("textureSampleLevel")), "WGSL not bundled");
        const status = loaded.instance.exports.tetra_main();
        assert(status === 0, "startup status " + status);
      } catch (error) {
        reject(error);
      }
    });
  } finally {
    loaded?.surfaceWeb.dispose();
    document.querySelector("[data-tetra-surface-web-window]")?.remove();
    canvas.remove();
  }
}
try {
  Object.defineProperty(window, "devicePixelRatio", { value: 2 });
  await run(1, true, true);
  await run(2, false, true);
  await run(3, false, false);
  result.textContent = "poll";
  const polled = await runTetra("./poll.wasm", {
    surfaceWeb: { enableWebGPU: false, enableWebGL2: false },
  });
  assert(polled === 0, "poll loop status " + polled);
  result.textContent = "exit:0";
} catch (error) {
  result.textContent = "error:" + result.textContent + ": " + error.message;
}
</script>
`
