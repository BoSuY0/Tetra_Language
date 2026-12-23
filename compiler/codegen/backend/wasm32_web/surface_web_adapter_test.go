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
	root := t.TempDir()
	surface := filepath.Join("..", "..", "..", "..", "packages", "tetra-surface")
	source := filepath.Join(surface, "tests", "web_adapter_smoke.t4")
	out := filepath.Join(root, "smoke.wasm")
	if _, err := compiler.BuildFileWithStatsOpt(
		source, out, "wasm32-web", compiler.BuildOptions{Jobs: 1},
	); err != nil {
		t.Fatal(err)
	}
	extraOptions := compiler.BuildOptions{
		Jobs: 1, DependencyRoots: []compiler.ModuleRoot{{Root: surface}},
	}
	for _, fixture := range []struct{ name, source string }{
		{"poll", webPollApp}, {"atlas", webAtlasApp},
	} {
		input := filepath.Join(root, fixture.name+".t4")
		if err := os.WriteFile(input, []byte(fixture.source), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := compiler.BuildFileWithStatsOpt(
			input, filepath.Join(root, fixture.name+".wasm"), "wasm32-web", extraOptions,
		); err != nil {
			t.Fatal(err)
		}
	}
	page := filepath.Join(root, "index.html")
	if err := os.WriteFile(page, []byte(webAdapterPage), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := runSurfaceWebPage(t, root); got != "exit:0" {
		t.Fatalf("Web adapter smoke: %s", got)
	}
}

func runSurfaceWebPage(t *testing.T, root string) string {
	t.Helper()
	chromium, err := exec.LookPath("chromium")
	if err != nil {
		t.Skip("Chromium is required for the browser adapter check")
	}
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("Node is required for the Chromium result reader")
	}
	args := []string{
		"--disable-background-networking",
		"--host-resolver-rules=MAP * ~NOTFOUND, EXCLUDE 127.0.0.1, EXCLUDE localhost",
	}
	if runtime.GOOS == "linux" {
		angle := "vulkan"
		// The headless adapter suite exercises WebGPU, WebGL2 and Canvas2D.
		// Select Chromium's Vulkan driver as well as ANGLE: otherwise Dawn
		// can pick an unavailable host GPU even when ANGLE uses SwiftShader.
		icd := "/usr/lib/chromium/vk_swiftshader_icd.json"
		if _, err := os.Stat(icd); os.IsNotExist(err) {
			// The hosted chromium launcher points at the Google Chrome package.
			icd = "/opt/google/chrome/vk_swiftshader_icd.json"
		}
		software := os.Getenv("TETRA_REAL_WEBGPU_SOFTWARE")
		_, err := os.Stat(icd)
		headless := os.Getenv("TETRA_REAL_WEBGPU_HEADED") != "1"
		automatic := software == "" && headless && os.Getenv("TETRA_REAL_WEBGPU_E2E") != "1"
		if err == nil && (software == "1" || automatic) {
			t.Setenv("VK_DRIVER_FILES", icd)
			t.Setenv("VK_ICD_FILENAMES", icd)
			software = "1"
		}
		if software == "1" {
			angle = "swiftshader"
			args = append(args, "--use-vulkan=swiftshader", "--disable-accelerated-2d-canvas")
		}
		args = append(args, "--enable-features=Vulkan", "--use-angle="+angle,
			"--disable-vulkan-surface", "--enable-unsafe-swiftshader")
	}
	return runRealWebGPUPage(t, chromium, node, root, args...)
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

const webAtlasApp = `module atlas

import lib.engine.render_graph as graph
import lib.engine.target_caps as target
import lib.platform.web.font as font
import lib.platform.web.host as web

var window_id: Int = 0
var graph_id: Int = 0
var atlas_id: Int = 0

@shader(vertex)
func screen(@builtin(vertex_index) vertex: u32) -> vec4:
    if vertex == 0u32:
        return vec4(-1, -1, 0, 1)
    if vertex == 1u32:
        return vec4(3, -1, 0, 1)
    return vec4(-1, 3, 0, 1)

@shader(fragment)
func paint(
    @builtin(frag_coord) pixel: vec4,
    @binding(0, 0) glyphs: texture2d,
    @binding(0, 1) filter: sampler
) -> vec4:
    let alpha = sample(glyphs, filter, pixel.xy / vec2(32)).a
    return vec4(alpha, alpha, alpha, 1)

func install(req: inout []i32) -> Bool
uses alloc, io, link, mem:
    var textures = graph.new_resources(2)
    var edges = graph.new_accesses(2)
    let tex = target.TextureDesc(width: 32, height: 32, samples: 1,
        format: target.RGBA8, usage: target.SAMPLE)
    let out = target.TextureDesc(width: 32, height: 32, samples: 1,
        format: target.RGBA8, usage: target.COLOR)
    graph.set_resource(textures, 0, tex, true)
    graph.set_resource(textures, 1, out, false)
    graph.set_access(edges, 0, graph.Access(pass_id: 0, resource_id: 0, kind: graph.READ_SAMPLE))
    graph.set_access(edges, 1, graph.Access(pass_id: 0, resource_id: 1, kind: graph.WRITE_COLOR))
    let plan = graph.compile(1, textures, edges, 1)
    let bindings = core.make_i32(2)
    let packet = graph.host_packet(plan, textures, edges, bindings, 1)
    req[0] = web.GRAPH
    req[1] = window_id
    req[2] = 32768
    graph_id = web.input_words(req, 3, packet)
    if graph_id <= 0:
        return false
    req[1] = graph_id
    if web.shader(req, 0, web.VERTEX, "atlas.screen") != web.OK ||
       web.shader(req, 0, web.FRAGMENT, "atlas.paint") != web.OK:
        return false
    req[0] = web.SEAL
    return web.action(req, 2) == web.OK

func shape(req: inout []i32) -> Bool
uses alloc, io, link, mem:
    req[0] = web.ATLAS
    req[1] = graph_id
    req[2] = 0
    req[3] = 16
    atlas_id = web.action(req, 4)
    if atlas_id <= 0:
        return false
    req[0] = web.FONT
    req[1] = atlas_id
    req[2] = 0
    req[3] = 16
    let face = web.input_text(req, 4, font.common())
    if face < 0:
        return false
    req[0] = web.SHAPE_CAPTION
    req[2] = face
    req[3] = 1
    let sample = "Ж"
    var glyphs = core.make_i32(web.GLYPH_WORDS)
    unsafe:
        let count = web.dispatch(
            req.ptr as *const i32, 4, sample.ptr as *const u8, sample.len,
            glyphs.ptr as *mut u8, glyphs.len * 4
        )
        if count != 1 || glyphs[0] <= 0 || glyphs[2] <= 0 || glyphs[8] <= 0:
            return false
        let id = glyphs[0]
        glyphs[0] = 0
        let again = web.dispatch(
            req.ptr as *const i32, 4, sample.ptr as *const u8, sample.len,
            glyphs.ptr as *mut u8, glyphs.len * 4
        )
        if again != 1 || glyphs[0] != id:
            return false
        let other = "Я"
        let changed = web.dispatch(
            req.ptr as *const i32, 4, other.ptr as *const u8, other.len,
            glyphs.ptr as *mut u8, glyphs.len * 4
        )
        if changed != 1 || glyphs[0] == id:
            return false
        req[0] = web.SHAPE
        let plain = web.dispatch(
            req.ptr as *const i32, 4, sample.ptr as *const u8, sample.len,
            glyphs.ptr as *mut u8, glyphs.len * 4
        )
        return plain == 1 && glyphs[0] == id

func draw(req: inout []i32, submit: Bool) -> Bool
uses io, link, mem:
    req[0] = web.BEGIN
    req[1] = graph_id
    if web.action(req, 2) != web.OK:
        return false
    req[0] = web.FLUSH
    req[1] = atlas_id
    if web.action(req, 2) != web.OK:
        return false
    req[0] = web.CANCEL
    if submit:
        req[0] = web.SUBMIT
    req[1] = graph_id
    return web.action(req, 2) == web.OK

func main() -> Int
uses alloc, io, link, mem, surface:
    var req = core.make_i32(web.REQUEST_WORDS)
    if window_id <= 0:
        window_id = web.open(req, 32, 32, "Cyrillic atlas test")
        if window_id <= 0 || !font.available() || !install(req) || !shape(req):
            return 1
        if !draw(req, false):
            return 2
    if !draw(req, true):
        return 3
    return 0
`

const webAdapterPage = `<!doctype html>
<meta charset="utf-8">
<pre id="result">startup</pre>
<script type="module">
import { instantiateTetra, readTetraWGSL } from "./smoke.mjs";
import { instantiateTetra as instantiateAtlas } from "./atlas.mjs";
import { runTetra } from "./poll.mjs";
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
  canvas.dispatchEvent(new KeyboardEvent("keydown", { key: "м", code: "KeyV", ctrlKey: true }));
}
async function run(backend) {
  result.textContent = backend;
  const canvas = document.createElement("canvas");
  canvas.style.cssText = "width:8px;height:8px;display:block";
  document.body.appendChild(canvas);
  let loaded, wrote = "", firstFrame = false, sentInput = false, captured = false, count = 0;
  let inputFrames = 0;
  try {
    await new Promise(async (resolve, reject) => {
      try {
        loaded = await instantiateTetra("./smoke.wasm", null, null, null, null, {
          canvas,
          clipboard: {
            writeText: async text => { wrote = text; },
            readText: async () => "Ж",
          },
          onDiagnostic: text => reject(new Error(text)),
          async onFrame(status) {
            try {
              const app = loaded.instance.exports;
              assert(status === 0, "frame status " + status);
              assert(app.web_adapter_backend() === backend,
                "expected backend " + backend + ", got " + app.web_adapter_backend());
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
              if (sentInput && !captured && app.web_adapter_observed() === 63) {
                captured = true;
                assert(canvas.width === 24 && canvas.height === 16, "resized HiDPI extent");
                const pixel = (await snapshot(canvas, backend))(1, 2);
                assert(pixel.join() === "20,104,80,255", "interactive pixel " + pixel);
                assert(app.web_adapter_frames() >= 3 && wrote === "Ж", "frame/clipboard callback");
                resolve();
              }
              // Frames continue while the first asynchronous readback is in flight.
              if (sentInput && !captured) {
                assert(++inputFrames < 20, "missing input: " + app.web_adapter_observed());
              }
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
async function atlas() {
  result.textContent = "atlas";
  const canvas = document.createElement("canvas");
  canvas.style.cssText = "width:32px;height:32px;display:block";
  document.body.appendChild(canvas);
  let loaded, captured = false;
  try {
    await new Promise(async (resolve, reject) => {
      try {
        loaded = await instantiateAtlas("./atlas.wasm", null, null, null, null, {
          canvas, onDiagnostic: text => reject(new Error(text)),
          async onFrame(status) {
            if (captured) return;
            captured = true;
            try {
              assert(status === 0, "atlas frame status " + status);
              const pixels = await snapshot(canvas, 1);
              let lit = 0;
              for (let y = 0; y < 32; y++) {
                for (let x = 0; x < 16; x++) lit += Number(pixels(x, y)[0] > 0);
              }
              assert(lit >= 20, "Cyrillic atlas contains no coverage after cancel");
              resolve();
            } catch (error) {
              reject(error);
            }
          },
        });
        const status = loaded.instance.exports.tetra_main();
        assert(status === 0, "atlas setup status " + status);
      } catch (error) { reject(error); }
    });
  } finally {
    loaded?.surfaceWeb.dispose();
    canvas.remove();
  }
}
try {
  Object.defineProperty(window, "devicePixelRatio", { value: 2 });
  await run(1);
  const requestAdapter = GPU.prototype.requestAdapter;
  const getContext = HTMLCanvasElement.prototype.getContext;
  try {
    GPU.prototype.requestAdapter = async () => null;
    await run(2);
    HTMLCanvasElement.prototype.getContext = function(kind, ...args) {
      return kind === "webgl2" ? null : getContext.call(this, kind, ...args);
    };
    await run(3);
  } finally {
    GPU.prototype.requestAdapter = requestAdapter;
    HTMLCanvasElement.prototype.getContext = getContext;
  }
  result.textContent = "poll";
  const polled = await runTetra("./poll.wasm", {
    surfaceWeb: { enableWebGPU: false, enableWebGL2: false },
  });
  assert(polled === 0, "poll loop status " + polled);
  await atlas();
  result.textContent = "exit:0";
} catch (error) {
  result.textContent = "error:" + result.textContent + ": " + error.message;
}
</script>
`
