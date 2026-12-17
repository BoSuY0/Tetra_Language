package wasm32_web_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	compiler "tetra_language/compiler"
	"tetra_language/compiler/opt/optlevel"
)

func TestStudioUsesBrowserHost(t *testing.T) {
	checkStudioChromium(t, buildStudioWeb(t))
}

func checkStudioChromium(t *testing.T, root string) {
	t.Helper()
	page := filepath.Join(root, "index.html")
	if err := os.WriteFile(page, []byte(studioWebPage), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := runSurfaceWebPage(t, root); got != "exit:0" {
		t.Fatalf("Studio browser integration: %s", got)
	}
}

func buildStudioWeb(t *testing.T) string {
	t.Helper()
	return buildSurfaceApp(t, "tetra_studio")
}

func buildSurfaceApp(t *testing.T, app string) string {
	t.Helper()
	repo := findRealWebGPURepoRoot(t)
	root := t.TempDir()
	source := filepath.Join(repo, "examples", "apps", app, "main.t4")
	options := compiler.BuildOptions{
		Jobs:         1,
		Optimization: optlevel.O2,
		DependencyRoots: []compiler.ModuleRoot{
			{Root: filepath.Join(repo, "packages", "tetra-surface")},
			{Root: filepath.Join(repo, "packages", "tetra-ui")},
			{Root: repo},
		},
	}
	if _, err := compiler.BuildFileWithStatsOpt(
		source, filepath.Join(root, "studio.wasm"), "wasm32-web", options,
	); err != nil {
		t.Fatal(err)
	}
	page := filepath.Join(root, "index.html")
	launch, err := os.ReadFile(page)
	if err != nil || !strings.Contains(string(launch), "fillRoot: true") {
		t.Fatalf("missing responsive %s launch page: %v", app, err)
	}
	return root
}

const studioWebPage = `<!doctype html>
<meta charset="utf-8">
<pre id="result">startup</pre>
<script type="module">
import { readTetraWGSL, runTetra } from "./studio.mjs";
const result = document.querySelector("#result");
const assert = (condition, text) => { if (!condition) throw Error(text); };
const canvas = () => document.querySelector("[data-tetra-surface-web-window]");
const editor = () => document.querySelector("textarea");
const frame = () => new Promise(resolve => requestAnimationFrame(resolve));
async function waitFor(check, error) {
  for (let i = 0; i < 60; i++) {
    if (check()) return;
    await frame();
  }
  throw Error(error);
}
function click(x, y) {
  const target = canvas(), rect = target.getBoundingClientRect();
  for (const [type, buttons] of [["pointerdown", 1], ["pointerup", 0]]) {
    target.dispatchEvent(new PointerEvent(type, {
      bubbles: true, button: 0, buttons, clientX: rect.left + x, clientY: rect.top + y,
    }));
  }
}
function key(key, code, ctrlKey = false, target = editor()) {
  return target.dispatchEvent(new KeyboardEvent("keydown", {
    key, code, ctrlKey, bubbles: true, cancelable: true,
  }));
}

function installReadback() {
  const configure = GPUCanvasContext.prototype.configure;
  const getTexture = GPUCanvasContext.prototype.getCurrentTexture;
  const submit = GPUQueue.prototype.submit;
  const writeBuffer = GPUQueue.prototype.writeBuffer;
  const createTexture = GPUDevice.prototype.createTexture;
  const sizes = new Map();
  GPUDevice.prototype.createTexture = function(desc) {
    const tex = createTexture.call(this, desc);
    const size = tex.width + "x" + tex.height;
    sizes.set(size, (sizes.get(size) || 0) + 1);
    return tex;
  };
  let device, texture, read;
  let track = null, pendingWidth = 0, shapeWidth = 0, frames = 0;
  let submitted = null, vertexBytes = 0;
  GPUQueue.prototype.writeBuffer = function(buffer, offset, data, ...args) {
    const vertexUpload = (buffer.usage & GPUBufferUsage.VERTEX) && data instanceof Uint8Array;
    if (vertexUpload) vertexBytes = data.byteLength;
    if (track && vertexUpload) {
      const vertices = new Float32Array(data.buffer, data.byteOffset, data.byteLength / 4);
      // Each quad has six vertices. A vertex stores RGBA and the physical shape bounds.
      pendingWidth = 0;
      for (let i = 0; i + 12 <= vertices.length; i += 6 * 12) {
        if (Math.abs(vertices[i + 8] - track.x) < 0.1 && vertices[i + 9] === track.y &&
            vertices[i + 11] === track.height && Math.round(vertices[i + 4] * 255) === 182) {
          pendingWidth = vertices[i + 10];
          break;
        }
      }
    }
    return writeBuffer.call(this, buffer, offset, data, ...args);
  };
  GPUCanvasContext.prototype.configure = function(desc) {
    device = desc.device;
    const usage = (desc.usage || GPUTextureUsage.RENDER_ATTACHMENT) | GPUTextureUsage.COPY_SRC;
    return configure.call(this, { ...desc, usage });
  };
  GPUCanvasContext.prototype.getCurrentTexture = function() {
    return texture = getTexture.call(this);
  };
  GPUQueue.prototype.submit = function(commands) {
    const present = list => {
      submit.call(this, list);
      frames++;
      shapeWidth = pendingWidth;
      submitted = texture && [texture.width, texture.height];
      texture = null;
    };
    if (!read || !texture) return present(commands);
    const { resolve, reject, progress } = read;
    read = null;
    progress.phase = "GPU readback";
    const { width, height, format } = texture;
    const rect = canvas().getBoundingClientRect();
    const toX = x => Math.floor(x * width / rect.width);
    const toY = y => Math.floor(y * height / rect.height);
    const size = [width, height];
    const stride = Math.ceil(size[0] * 4 / 256) * 256;
    const buffer = device.createBuffer({
      size: stride * size[1], usage: GPUBufferUsage.COPY_DST | GPUBufferUsage.MAP_READ,
    });
    const encoder = device.createCommandEncoder();
    encoder.copyTextureToBuffer({ texture }, { buffer, bytesPerRow: stride }, size);
    // Keep the readback in the presentation submission, while the canvas texture is live.
    present([...commands, encoder.finish()]);
    buffer.mapAsync(GPUMapMode.READ).then(() => {
      const bytes = new Uint8Array(buffer.getMappedRange()).slice();
      const bgra = format.startsWith("bgra");
      const pixel = (x, y) => {
        const at = toY(y) * stride + toX(x) * 4;
        return [bytes[at + (bgra ? 2 : 0)], bytes[at + 1],
          bytes[at + (bgra ? 0 : 2)], bytes[at + 3]].join();
      };
      resolve(pixel);
    }, reject).finally(() => buffer.destroy());
  };
  return {
    capture: () => new Promise((resolve, reject) => {
      const progress = { phase: "presentation" };
      const timer = setTimeout(() => {
        reject(Error("Timed out waiting for " + progress.phase));
      }, 45000);
      read = {
        progress,
        resolve: value => { clearTimeout(timer); resolve(value); },
        reject: error => { clearTimeout(timer); reject(error); },
      };
    }),
    watchShape: bounds => { track = bounds; pendingWidth = shapeWidth = 0; },
    shapeWidth: () => shapeWidth,
    extent: () => submitted,
    graphImages: (w, h) => sizes.get(w + "x" + h) || 0,
    frames: () => frames,
    vertexBytes: () => vertexBytes,
  };
}

try {
  const dpr = value => Object.defineProperty(window, "devicePixelRatio", {
    configurable: true, value,
  });
  dpr(1);
  const { capture, watchShape, shapeWidth, extent, graphImages, frames, vertexBytes } =
    installReadback();
  const url = new URL("./studio.wasm", location.href);
  const module = await WebAssembly.compile(await (await fetch(url)).arrayBuffer());
  const allowed = new Set([
    "tetra_web_v0.4.0.console_log", "tetra_web_v0.4.0.panic", "tetra.runtime.scalar_trap_v1",
    "tetra_surface_runtime_v2.__tetra_surface_v2_text_capabilities",
    "tetra_surface_web_v1.tetra_surface_web", "tetra_surface_web_v1.tetra_surface_web_poll_frame",
  ]);
  for (const entry of WebAssembly.Module.imports(module)) {
    assert(entry.kind === "function" && allowed.delete(entry.module + "." + entry.name),
      "unexpected import " + entry.name);
  }
  assert(!allowed.size && readTetraWGSL(module).length === 8, "missing Studio imports or shaders");
  let copied, clipboardReads = 0, diagnostic = "";
  const done = runTetra(url, { surfaceWeb: {
    onDiagnostic: text => { diagnostic = text; },
    clipboard: {
      writeText: async text => { copied = text; },
      readText: async () => { clipboardReads++; return "unexpected second transfer"; },
    },
  } });
  done.then(status => {
    if (status !== 0) result.textContent = "error: Studio exited " + status + ": " + diagnostic;
  }, error => { result.textContent = "error: " + error.stack; });
  result.textContent = "Studio initial frame";
  const pixels = await capture();
  assert(pixels(910, 566) === "19,21,32,255", "Studio background " + pixels(910, 566));
  assert(vertexBytes() > 0 && vertexBytes() < 1200 * 6 * 48, "unused vertices were uploaded");
  const indicator = pixels(75, 126);
  assert(indicator !== pixels(220, 126), "initial tab has no indicator");

  result.textContent = "Studio clipboard and composition";
  click(700, 296);
  await waitFor(() => !editor().hidden && editor().value.startsWith("Привіт"), "editor not ready");
  key("ф", "KeyA", true);
  await waitFor(() => editor().selectionStart === 0 &&
    editor().selectionEnd === editor().value.length, "editor selection not synchronized");
  key("м", "KeyV", true);
  const transfer = new DataTransfer();
  transfer.setData("text/plain", "ЖЯ");
  editor().dispatchEvent(new ClipboardEvent("paste", {
    clipboardData: transfer, bubbles: true, cancelable: true,
  }));
  await waitFor(() => editor().value === "ЖЯ", "Cyrillic browser paste did not reach Studio");
  key("ArrowLeft", "ArrowLeft");
  await waitFor(() => editor().selectionStart === 1, "UTF-8 caret not mapped to the textarea");
  key("End", "End");
  await waitFor(() => editor().selectionStart === 2, "caret did not return to the end");
  assert(!key("Backspace", "Backspace"), "physical delete did not cancel the textarea default");
  await waitFor(() => editor().value === "Ж", "physical delete changed the wrong text");

  for (const [type, data] of [
    ["compositionstart", ""], ["compositionupdate", "ї"], ["compositionend", "ї"],
  ]) {
    editor().dispatchEvent(new CompositionEvent(type, { data, bubbles: true }));
  }
  await waitFor(() => editor().value === "Жї", "Cyrillic composition did not commit once");
  editor().dispatchEvent(new InputEvent("beforeinput", {
    inputType: "deleteContentBackward", bubbles: true, cancelable: true,
  }));
  await waitFor(() => editor().value === "Ж", "virtual delete did not remove a UTF-8 character");
  key("ф", "KeyA", true);
  key("с", "KeyC", true);
  await waitFor(() => copied === "Ж", "Studio did not copy its edited Cyrillic text");
  assert(clipboardReads === 0, "native paste triggered an extra clipboard read");

  result.textContent = "Studio tabs";
  click(812, 561);
  for (let tab = 1; tab < 4; tab++) {
    watchShape({ x: 32 + 145 * tab, y: 126, height: 2 });
    click(75 + 145 * tab, 105);
    await waitFor(() => shapeWidth() === 121, "Studio did not render tab " + tab);
  }

  async function reshape(w, h, scale) {
    canvas().style.width = w + "px";
    canvas().style.height = h + "px";
    dpr(scale);
    const pw = Math.round(w * scale), ph = Math.round(h * scale);
    await waitFor(() => canvas().width === pw && canvas().height === ph, "stale backing extent");
    await waitFor(() => extent()?.join() === [pw, ph].join(), "incorrect presented extent");
    assert(graphImages(pw, ph) === 4, "expected four full-resolution graph textures");
  }
  result.textContent = "Studio fractional resize";
  await reshape(1031, 617, 1.25);
  const wide = await capture();
  assert(wide(1021, 599) === "19,21,32,255", "resize left stale or stretched pixels");
  let coverage = 0;
  for (let x = 80; x < 242; x++) {
    for (let y = 26; y < 45; y++) {
      const red = Number(wide(x, y).split(",")[0]);
      if (red >= 50 && red < 230) coverage++;
    }
  }
  assert(coverage >= 30, "HiDPI title did not use antialiased glyphs");

  result.textContent = "Studio compact resize";
  await reshape(710, 550, 1.5);
  result.textContent = "Studio compact tab";
  watchShape({ x: 32 * 1.5, y: 126 * 1.5, height: 2 * 1.5 });
  click(75, 105);
  await waitFor(() => shapeWidth() === 121 * 1.5, "compact Controls tab did not activate");

  // Check the rendered fill quad for the slider at DPR 1.5. Reading the queued
  // vertices avoids extra swapchain maps for every pointer transition on slow drivers.
  watchShape({ x: 49 * 1.5, y: 460 * 1.5, height: 4 * 1.5 });
  result.textContent = "Studio compact slider minimum";
  await waitFor(() => shapeWidth() >= 200 && shapeWidth() < 220, "initial slider geometry");
  click(52, 462);
  await waitFor(() => shapeWidth() > 0 && shapeWidth() < 8, "scaled slider minimum");
  result.textContent = "Studio compact slider maximum";
  click(253, 462);
  await waitFor(() => shapeWidth() > 300 && shapeWidth() < 310, "scaled slider maximum");
  result.textContent = "Studio compact scroll";
  const before = frames();
  canvas().dispatchEvent(new WheelEvent("wheel", { deltaY: 800, bubbles: true }));
  await waitFor(() => frames() >= before + 2, "Studio did not present after scrolling");
  click(250, 261);
  await waitFor(() => !editor().hidden && editor().value === "Ж", "stacked editor did not reflow");

  result.textContent = "Studio quit";
  key("й", "KeyQ", true, canvas());
  assert(await done === 0 && !canvas(), "Studio did not close from the Cyrillic shortcut");
  result.textContent = "exit:0";
} catch (error) {
  result.textContent = "error: " + result.textContent + ": " + error.stack;
}
</script>
`
