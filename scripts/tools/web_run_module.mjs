#!/usr/bin/env node

import fs from "node:fs";
import crypto from "node:crypto";
import os from "node:os";
import process from "node:process";
import { pathToFileURL } from "node:url";

let wasmPath = "";
let surfaceTracePath = "";
const surfaceInputs = [];
let surfaceDefaultBootstrap = false;
let surfaceEditorKeys = false;
let surfaceClipboard = false;
let surfaceInspector = false;
let surfaceReloadPath = "";
let surfaceReloadRejections = false;
let surfaceWatchReload = false;
let surfaceClose = false;
let surfaceResizeWidth = 0;
let surfaceResizeHeight = 0;
let surfaceIdleMS = 0;
let surfaceLocaleCycles = 0;
let surfaceRunIndex = 0;
let surfaceWorkloadID = "";
let surfaceDatasetSHA256 = "";
let surfaceFontSHA256 = "";
let surfaceReleaseMode = false;
for (let i = 2; i < process.argv.length; i++) {
  const arg = process.argv[i];
  if (arg === "--surface-trace") {
    if (i + 1 >= process.argv.length) {
      console.error(
        "usage: node scripts/tools/web_run_module.mjs [--surface-trace trace.json] <module.wasm>",
      );
      process.exit(2);
    }
    surfaceTracePath = process.argv[++i];
    continue;
  }
  if (arg === "--surface-ime") {
    if (i + 1 >= process.argv.length) {
      console.error(
        "usage: node scripts/tools/web_run_module.mjs [--surface-trace trace.json] [--surface-ime text] <module.wasm>",
      );
      process.exit(2);
    }
    surfaceInputs.push(process.argv[++i]);
    continue;
  }
  if (arg === "--surface-default-bootstrap") {
    surfaceDefaultBootstrap = true;
    continue;
  }
  if (arg === "--surface-editor-keys") {
    surfaceEditorKeys = true;
    continue;
  }
  if (arg === "--surface-clipboard") {
    surfaceClipboard = true;
    continue;
  }
  if (arg === "--surface-inspector") {
    surfaceInspector = true;
    continue;
  }
  if (arg === "--surface-reload") {
    if (i + 1 >= process.argv.length) {
      console.error("usage: --surface-reload candidate.wasm");
      process.exit(2);
    }
    surfaceReloadPath = process.argv[++i];
    continue;
  }
  if (arg === "--surface-reload-rejections") {
    surfaceReloadRejections = true;
    continue;
  }
  if (arg === "--surface-watch-reload") {
    surfaceWatchReload = true;
    continue;
  }
  if (arg === "--surface-close") {
    surfaceClose = true;
    continue;
  }
  if (arg === "--surface-resize") {
    if (i + 1 >= process.argv.length) {
      console.error("usage: --surface-resize WIDTHxHEIGHT");
      process.exit(2);
    }
    const match = /^(\d+)x(\d+)$/.exec(process.argv[++i]);
    surfaceResizeWidth = match ? Number.parseInt(match[1], 10) : 0;
    surfaceResizeHeight = match ? Number.parseInt(match[2], 10) : 0;
    if (surfaceResizeWidth < 1 || surfaceResizeWidth > 8192 || surfaceResizeHeight < 1 || surfaceResizeHeight > 8192) {
      console.error("surface resize dimensions must be within 1..8192");
      process.exit(2);
    }
    continue;
  }
  if (arg === "--surface-idle-ms") {
    if (i + 1 >= process.argv.length) {
      console.error("usage: --surface-idle-ms MILLISECONDS");
      process.exit(2);
    }
    surfaceIdleMS = Number.parseInt(process.argv[++i], 10);
    if (!Number.isInteger(surfaceIdleMS) || surfaceIdleMS < 1 || surfaceIdleMS > 60000) {
      console.error("surface idle duration must be within 1..60000ms");
      process.exit(2);
    }
    continue;
  }
  if (arg === "--surface-locale-cycle") {
    if (i + 1 >= process.argv.length) {
      console.error("usage: --surface-locale-cycle COUNT");
      process.exit(2);
    }
    surfaceLocaleCycles = Number.parseInt(process.argv[++i], 10);
    if (!Number.isInteger(surfaceLocaleCycles) || surfaceLocaleCycles < 1 || surfaceLocaleCycles > 8) {
      console.error("surface locale cycle count must be within 1..8");
      process.exit(2);
    }
    continue;
  }
  if (arg === "--surface-run-index") {
    surfaceRunIndex = Number.parseInt(process.argv[++i] || "", 10);
    if (!Number.isInteger(surfaceRunIndex) || surfaceRunIndex < 1 || surfaceRunIndex > 1000) {
      console.error("surface run index must be within 1..1000");
      process.exit(2);
    }
    continue;
  }
  if (arg === "--surface-workload-id") {
    surfaceWorkloadID = process.argv[++i] || "";
    if (!/^[A-Za-z0-9._:-]{1,160}$/.test(surfaceWorkloadID)) {
      console.error("surface workload id must use 1..160 portable identity characters");
      process.exit(2);
    }
    continue;
  }
  if (arg === "--surface-dataset-sha256") {
    surfaceDatasetSHA256 = process.argv[++i] || "";
    if (!/^[0-9a-f]{64}$/.test(surfaceDatasetSHA256)) {
      console.error("surface dataset SHA-256 must be lowercase hexadecimal");
      process.exit(2);
    }
    continue;
  }
  if (arg === "--surface-font-sha256") {
    surfaceFontSHA256 = process.argv[++i] || "";
    if (!/^[0-9a-f]{64}$/.test(surfaceFontSHA256)) {
      console.error("surface font SHA-256 must be lowercase hexadecimal");
      process.exit(2);
    }
    continue;
  }
  if (arg === "--surface-release") {
    surfaceReleaseMode = true;
    continue;
  }
  if (!wasmPath) {
    wasmPath = arg;
    continue;
  }
  console.error(
    "usage: node scripts/tools/web_run_module.mjs [--surface-trace trace.json] <module.wasm>",
  );
  process.exit(2);
}
if (!wasmPath) {
  console.error(
    "usage: node scripts/tools/web_run_module.mjs [--surface-trace trace.json] <module.wasm>",
  );
  process.exit(2);
}

let instanceRef = null;
const surfaceTrace = {
  schema: "tetra.surface.web-runner-trace.v1",
  wasm_path: wasmPath,
  stage: "created",
  frames: [],
  application_steps: [],
  accessibility_generations: [],
  accessibility_history_generations: [],
  accessibility_texts: [],
  clipboard_writes: [],
  reloads: [],
  reload_rejections: [],
  settings_operations: [],
  frame_boundaries: [],
  frame_metrics: [],
  profiles: [],
  timings_ms: {},
  artifact_identity: {},
  environment_identity: {
    runtime: "node-browser-harness",
    runtime_version: process.version,
    platform: process.platform,
    arch: process.arch,
    cpu_info_sha256: crypto.createHash("sha256").update(JSON.stringify(os.cpus().map(cpu => cpu.model))).digest("hex"),
  },
  workload_identity: {
    run_index: surfaceRunIndex,
    workload_id: surfaceWorkloadID,
    dataset_sha256: surfaceDatasetSHA256,
    font_sha256: surfaceFontSHA256,
    width: 0,
    height: 0,
    release_mode: surfaceReleaseMode,
  },
};
const surfaceSettings = new Map();
const surfaceClipboardAPI = {
  writeText(text) {
    surfaceTrace.clipboard_writes.push(String(text));
    return Promise.resolve();
  },
};
const monotonicMS = () => Number(process.hrtime.bigint()) / 1_000_000;
// MET2 presentation uses performance.now(). Synthetic event times in a measured
// run would include the cost of starting Node and compiling Wasm in every input.
const eventTime = fixture => surfaceRunIndex > 0 ? performance.now() : fixture;
// Give fetch the exact file bytes. A base64 data URL would charge its decode
// and transient string allocations to Wasm startup on every cold run.
const moduleURLs = [];
function moduleURL(bytes) {
  const url = URL.createObjectURL(new Blob([bytes], { type: "application/wasm" }));
  moduleURLs.push(url);
  return url;
}
process.once("exit", () => {
  for (const url of moduleURLs) URL.revokeObjectURL(url);
});
function flushSurfaceTrace(stage) {
  surfaceTrace.stage = stage;
  // Do not serialize a growing trace on the input-to-present critical path.
  // Keep each sample in memory and write it as soon as the frame is visible.
  if (surfaceRunIndex && (stage === "interaction_queued" ||
      stage === "application_step_returned")) return;
  surfaceTrace.settings = Array.from(surfaceSettings, ([key, value]) => ({
    key,
    encoded_bytes: typeof value === "string" ? value.length : 0,
    checksum: sha256Hex(Buffer.from(String(value))),
  }));
  if (surfaceTracePath) {
    fs.writeFileSync(surfaceTracePath, `${JSON.stringify(surfaceTrace, null, 2)}\n`);
  }
}
const pendingAnimationFrames = [];
let surfaceAnimationClockMS = 0;
const surfaceCanvases = [];
let surfaceResizeCallback = null;
const lifecycleListeners = new Map();
const surfaceLifecycleTarget = {
  addEventListener(name, listener) { lifecycleListeners.set(name, listener); },
  removeEventListener(name, listener) {
    if (lifecycleListeners.get(name) === listener) lifecycleListeners.delete(name);
  },
};
const defaultSurfaceRoot = {
  children: [],
  appendChild(value) { this.children.push(value); value.parentNode = this; },
  removeChild(value) { this.children = this.children.filter(item => item !== value); value.parentNode = null; },
  replaceChildren(...values) {
    for (const child of this.children) child.parentNode = null;
    this.children = values;
    for (const value of values) value.parentNode = this;
  },
};

class DefaultSurfaceElement {
  constructor() {
    this.children = [];
    this.style = {};
    this.attributes = new Map();
    this.listeners = new Map();
    this.firstChild = null;
    this.parentNode = null;
    this.id = "";
    this.tabIndex = -1;
  }
  setAttribute(name, value) { this.attributes.set(name, String(value)); }
  addEventListener(name, listener) { this.listeners.set(name, listener); }
  appendChild(value) { this.children.push(value); this.firstChild = this.children[0] || null; value.parentNode = this; }
  replaceChildren(...values) { this.children = values; this.firstChild = values[0] || null; for (const value of values) value.parentNode = this; }
  removeChild(value) { this.children = this.children.filter(item => item !== value); this.firstChild = this.children[0] || null; }
  remove() { if (this.parentNode && typeof this.parentNode.removeChild === "function") this.parentNode.removeChild(this); }
}
globalThis.requestAnimationFrame = (callback) => {
  pendingAnimationFrames.push(() => {
    surfaceAnimationClockMS += 16;
    callback(surfaceAnimationClockMS);
  });
  return pendingAnimationFrames.length;
};
globalThis.cancelAnimationFrame = () => {};

async function drainSurfaceAnimationFrames(maxRounds = 64) {
  for (let round = 0; round < maxRounds; round++) {
    while (pendingAnimationFrames.length > 0) pendingAnimationFrames.shift()();
    await Promise.resolve();
    await Promise.resolve();
    if (pendingAnimationFrames.length === 0) return;
  }
  throw new Error(`Surface animation did not quiesce after ${maxRounds} rAF rounds; clock=${surfaceAnimationClockMS} performance=${globalThis.performance.now()} steps=${surfaceTrace.application_steps.length} pending=${pendingAnimationFrames.length} profile=${JSON.stringify(surfaceTrace.profiles.at(-1) || [])}`);
}

function memoryView() {
  const memory = instanceRef && instanceRef.exports && instanceRef.exports.memory;
  if (!(memory instanceof WebAssembly.Memory)) {
    throw new Error("tetra_web_v0.4.0: missing exported memory");
  }
  return new Uint8Array(memory.buffer);
}

function readUTF8(ptr, len) {
  const view = memoryView();
  const start = ptr >>> 0;
  const end = (ptr + len) >>> 0;
  return new TextDecoder().decode(view.subarray(start, end));
}

function sha256Hex(bytes) {
  return crypto.createHash("sha256").update(bytes).digest("hex");
}

function createSurfaceHost() {
  const surfaces = new Map();
  let nextHandle = 1;
  let clipboard = new Uint8Array([84, 101, 116]);
  return {
    __tetra_surface_open(titlePtr, titleLen, width, height) {
      const title = instanceRef ? readUTF8(titlePtr | 0, titleLen | 0) : "";
      const handle = nextHandle++;
      surfaces.set(handle, { title, width: width | 0, height: height | 0, presented: 0 });
      return handle | 0;
    },
    __tetra_surface_close(handle) {
      surfaces.delete(handle | 0);
      return 0;
    },
    __tetra_surface_poll_event_kind(handle) {
      return surfaces.has(handle | 0) ? 5 : 1;
    },
    __tetra_surface_poll_event_x(handle) {
      return surfaces.has(handle | 0) ? 48 : 0;
    },
    __tetra_surface_poll_event_y(handle) {
      return surfaces.has(handle | 0) ? 96 : 0;
    },
    __tetra_surface_poll_event_button(handle) {
      return surfaces.has(handle | 0) ? 1 : 0;
    },
    __tetra_surface_poll_event_into(handle, eventPtr, eventLen) {
      const surface = surfaces.get(handle | 0);
      if (!surface || !instanceRef || (eventLen | 0) < 9) {
        return 0;
      }
      const view = new DataView(instanceRef.exports.memory.buffer);
      const start = eventPtr >>> 0;
      if (start + 36 > view.byteLength) {
        return 0;
      }
      view.setInt32(start, 5, true);
      view.setInt32(start + 4, 48, true);
      view.setInt32(start + 8, 96, true);
      view.setInt32(start + 12, 1, true);
      view.setInt32(start + 16, 0, true);
      view.setInt32(start + 20, surface.width | 0, true);
      view.setInt32(start + 24, surface.height | 0, true);
      view.setInt32(start + 28, 0, true);
      view.setInt32(start + 32, 0, true);
      return 9;
    },
    __tetra_surface_poll_event_text_len(handle) {
      return surfaces.has(handle | 0) ? 2 : 0;
    },
    __tetra_surface_poll_event_text_into(handle, textPtr, textLen) {
      if (!surfaces.has(handle | 0) || !instanceRef || (textLen | 0) < 2) {
        return 0;
      }
      const view = memoryView();
      const start = textPtr >>> 0;
      if (start + 2 > view.length) {
        return 0;
      }
      view[start] = 79;
      view[start + 1] = 75;
      return 2;
    },
    __tetra_surface_clipboard_write_text(handle, textPtr, textLen) {
      if (!surfaces.has(handle | 0) || !instanceRef || (textLen | 0) < 0) {
        return 0;
      }
      const view = memoryView();
      const start = textPtr >>> 0;
      const len = textLen | 0;
      if (start + len > view.length) {
        return 0;
      }
      clipboard = new Uint8Array(view.subarray(start, start + len));
      return len;
    },
    __tetra_surface_clipboard_read_text_into(handle, textPtr, textLen) {
      if (!surfaces.has(handle | 0) || !instanceRef) {
        return 0;
      }
      const view = memoryView();
      const start = textPtr >>> 0;
      const cap = textLen | 0;
      const copied = Math.min(cap, clipboard.length) | 0;
      if (copied < 0 || start + copied > view.length) {
        return 0;
      }
      view.set(clipboard.subarray(0, copied), start);
      return copied;
    },
    __tetra_surface_poll_composition_into(handle, eventPtr, eventLen) {
      if (!surfaces.has(handle | 0) || !instanceRef || (eventLen | 0) < 4) {
        return 0;
      }
      const view = new DataView(instanceRef.exports.memory.buffer);
      const start = eventPtr >>> 0;
      if (start + 16 > view.byteLength) {
        return 0;
      }
      view.setInt32(start, 1, true);
      view.setInt32(start + 4, 1, true);
      view.setInt32(start + 8, 1, true);
      view.setInt32(start + 12, 1, true);
      return 4;
    },
    __tetra_surface_begin_frame(handle) {
      return surfaces.has(handle | 0) ? 0 : 1;
    },
    __tetra_surface_present_rgba(handle, pixelsPtr, pixelsLen, width, height, stride) {
      const surface = surfaces.get(handle | 0);
      if (!surface) {
        return 1;
      }
      surface.width = width | 0;
      surface.height = height | 0;
      surface.presented = (surface.presented + 1) | 0;
      surface.lastFrame = {
        pixelsPtr: pixelsPtr | 0,
        pixelsLen: pixelsLen | 0,
        stride: stride | 0,
      };
      if (surfaceTracePath) {
        const view = memoryView();
        const start = pixelsPtr >>> 0;
        const len = pixelsLen | 0;
        if (len < 0 || start + len > view.length) {
          return 1;
        }
        const pixels = view.slice(start, start + len);
        surfaceTrace.frames.push({
          order: surface.presented,
          width: width | 0,
          height: height | 0,
          stride: stride | 0,
          pixels_len: len,
          checksum: sha256Hex(pixels),
        });
      }
      return 0;
    },
    __tetra_surface_now_ms() {
      return surfaceAnimationClockMS | 0;
    },
    __tetra_surface_request_redraw(handle) {
      return surfaces.has(handle | 0) ? 0 : 1;
    },
  };
}

function createSurfaceHostV2Options() {
  return {
    clipboard: surfaceClipboardAPI,
    storage: surfaceSettings,
    settingsSink(operation) { surfaceTrace.settings_operations.push(operation); },
    createCanvas(spec, handle) {
      const listeners = new Map();
      const context = {
        createImageData(width, height) {
          return { width, height, data: new Uint8ClampedArray(width * height * 4) };
        },
        putImageData(image, dx, dy, x, y, width, height) {
          if (!surfaceTracePath) return;
          const pixels = new Uint8Array(image.data.buffer, image.data.byteOffset, image.data.byteLength);
          surfaceTrace.frames.push({
            order: surfaceTrace.frames.length + 1,
            handle,
            width: image.width,
            height: image.height,
            dirty: { x, y, width, height },
            pixels_len: pixels.length,
            checksum: sha256Hex(pixels),
          });
        },
      };
      const canvas = {
        width: spec.width,
        height: spec.height,
        style: {},
        getContext() { return context; },
        addEventListener(name, listener) { listeners.set(name, listener); },
        removeEventListener(name, listener) {
          if (listeners.get(name) === listener) listeners.delete(name);
        },
        focus() {},
      };
      surfaceCanvases.push({ handle, canvas, listeners });
      return canvas;
    },
    onApplicationStep(status) {
      surfaceTrace.application_steps.push(status | 0);
    },
    profileSink(values) {
      surfaceTrace.profiles.push(values.slice());
    },
    frameMetricsSink(handle, metrics) {
      surfaceTrace.frame_metrics.push({ handle: handle | 0, ...metrics });
    },
    accessibilitySink(handle, generation, payload) {
      surfaceTrace.accessibility_generations.push({ handle: handle | 0, generation: generation | 0 });
      surfaceTrace.accessibility_texts.push(payload ? new TextDecoder().decode(payload) : "");
    },
  };
}

function installDefaultSurfaceDocument() {
  if (surfaceResizeWidth > 0) {
    globalThis.ResizeObserver = class {
      constructor(callback) { surfaceResizeCallback = callback; }
      observe() {}
      disconnect() { surfaceResizeCallback = null; }
    };
  }
  globalThis.document = {
    body: defaultSurfaceRoot,
    createElement(tag) {
      if (tag !== "canvas") return new DefaultSurfaceElement();
      const listeners = new Map();
      let handle = 0;
      const context = {
        createImageData(width, height) {
          return { width, height, data: new Uint8ClampedArray(width * height * 4) };
        },
        putImageData(image, dx, dy, x, y, width, height) {
          if (!surfaceTracePath) return;
          const pixels = new Uint8Array(image.data.buffer, image.data.byteOffset, image.data.byteLength);
          surfaceTrace.frames.push({
            order: surfaceTrace.frames.length + 1,
            handle,
            width: image.width,
            height: image.height,
            dirty: { x, y, width, height },
            pixels_len: pixels.length,
            checksum: sha256Hex(pixels),
          });
        },
      };
      const canvas = {
        width: 0, height: 0, style: {}, tabIndex: -1,
        setAttribute(name, value) {
          if (name === "data-tetra-surface-window") handle = Number.parseInt(value, 10) || 0;
        },
        getContext() { return context; },
        addEventListener(name, listener) { listeners.set(name, listener); },
        removeEventListener(name, listener) { if (listeners.get(name) === listener) listeners.delete(name); },
        focus() {},
        remove() { if (this.parentNode && typeof this.parentNode.removeChild === "function") this.parentNode.removeChild(this); },
      };
      surfaceCanvases.push({ get handle() { return handle; }, canvas, listeners });
      return canvas;
    },
  };
}

try {
  const bytes = fs.readFileSync(wasmPath);
	const wasmSuffix = wasmPath.toLowerCase().endsWith(".wasm");
	const outputBase = wasmSuffix ? wasmPath.slice(0, -5) : wasmPath;
	const loaderPath = `${outputBase}.mjs`;
	if (!fs.existsSync(loaderPath)) {
		throw new Error(`compiler-owned Web loader is missing: ${loaderPath}`);
	}
	const supportPath = `${outputBase}.surface-v2-text.wasm`;
	const generationManifestPath = `${outputBase}.wasm-web-generation.json`;
	const appURL = moduleURL(bytes);
	let supportURL = null;
	let support = null;
	if (fs.existsSync(supportPath)) {
		support = fs.readFileSync(supportPath);
		supportURL = moduleURL(support);
	}
	const loaderBytes = fs.readFileSync(loaderPath);
	const manifestBytes = fs.existsSync(generationManifestPath) ? fs.readFileSync(generationManifestPath) : null;
	const runnerBytes = fs.readFileSync(new URL(import.meta.url));
	const packageHasher = crypto.createHash("sha256");
	for (const [name, payload] of [["app.wasm", bytes], ["loader.mjs", loaderBytes], ["surface-v2-text.wasm", support], ["wasm-web-generation.json", manifestBytes]]) {
		if (!payload) continue;
		packageHasher.update(`${name}\0${sha256Hex(payload)}\0${payload.length}\0`);
	}
	surfaceTrace.artifact_identity = {
		package_sha256: packageHasher.digest("hex"),
		wasm_sha256: sha256Hex(bytes),
		loader_sha256: sha256Hex(loaderBytes),
		support_sha256: support ? sha256Hex(support) : "",
		runner_sha256: sha256Hex(runnerBytes),
	};
	const loader = await import(pathToFileURL(loaderPath).href);
  flushSurfaceTrace("before_main");
  const bootstrapStarted = monotonicMS();
  let exitCode = 0;
  let devSession = null;
  let devWatcher = null;
  let devWatchState = null;
  if (surfaceDefaultBootstrap) {
    installDefaultSurfaceDocument();
    const bootstrapOptions = {
      surfaceRoot: defaultSurfaceRoot,
      storage: surfaceSettings,
      clipboard: surfaceClipboardAPI,
      settingsSink(operation) { surfaceTrace.settings_operations.push(operation); },
      frameTimingSink(phase, timestamp) {
        surfaceTrace.frame_boundaries.push({ phase: String(phase), timestamp: Number(timestamp) });
      },
      frameMetricsSink(handle, metrics) {
        surfaceTrace.frame_metrics.push({ handle: handle | 0, ...metrics });
      },
      textRuntimeURL: supportURL,
      onApplicationStep(status) { surfaceTrace.application_steps.push(status | 0); },
      lifecycleTarget: surfaceLifecycleTarget,
      accessibilitySink(handle, generation, payload) {
        surfaceTrace.accessibility_generations.push({ handle: handle | 0, generation: generation | 0 });
        const decoded = payload ? new TextDecoder().decode(payload) : "";
        surfaceTrace.accessibility_texts.push(decoded);
        if (decoded.includes("history="))
          surfaceTrace.accessibility_history_generations.push(generation | 0);
      },
    };
    if (surfaceReloadPath && surfaceWatchReload) {
      const manifestPath = `${outputBase}.wasm-web-generation.json`;
      const initialManifest = JSON.parse(fs.readFileSync(manifestPath, "utf8"));
      const candidateSuffix = surfaceReloadPath.toLowerCase().endsWith(".wasm");
      const candidateBase = candidateSuffix ? surfaceReloadPath.slice(0, -5) : surfaceReloadPath;
      const candidateManifest = JSON.parse(fs.readFileSync(`${candidateBase}.wasm-web-generation.json`, "utf8"));
      const candidateBytes = fs.readFileSync(surfaceReloadPath);
      const candidateSupportPath = `${candidateBase}.surface-v2-text.wasm`;
      const candidateSupport = fs.existsSync(candidateSupportPath) ? fs.readFileSync(candidateSupportPath) : null;
      const originalFetch = globalThis.fetch;
      const originalSetTimeout = globalThis.setTimeout;
      const originalClearTimeout = globalThis.clearTimeout;
      const timers = [];
      let currentManifest = initialManifest;
      const manifestURL = new URL("https://tetra.dev/live/manifest.json");
      globalThis.setTimeout = (callback) => { timers.push(callback); return timers.length; };
      globalThis.clearTimeout = () => {};
      globalThis.fetch = async (input, init) => {
        const url = input instanceof URL ? input : new URL(String(input));
        if (url.pathname.endsWith("/manifest.json"))
          return new Response(JSON.stringify(currentManifest), { status: 200, headers: { "content-type": "application/json" } });
        if (url.pathname.endsWith(`/${initialManifest.app.file}`))
          return new Response(bytes, { status: 200 });
        if (url.pathname.endsWith(`/${candidateManifest.app.file}`))
          return new Response(candidateBytes, { status: 200 });
        if (initialManifest.text_runtime && url.pathname.endsWith(`/${initialManifest.text_runtime.file}`))
          return new Response(fs.readFileSync(supportPath), { status: 200 });
        if (candidateManifest.text_runtime && url.pathname.endsWith(`/${candidateManifest.text_runtime.file}`))
          return new Response(candidateSupport, { status: 200 });
        return originalFetch(input, init);
      };
      const watcherReloads = [];
      devWatcher = await loader.watchTetraDevGenerations(manifestURL, {
        ...bootstrapOptions,
        pollIntervalMS: 50,
        onReload(result) { watcherReloads.push(result); },
        onError(error) { throw error; },
      });
      devSession = devWatcher.session;
      devWatchState = {
        candidateManifest,
        activateCandidate() { currentManifest = candidateManifest; },
        timers,
        watcherReloads,
        restore() { globalThis.fetch = originalFetch; globalThis.setTimeout = originalSetTimeout; globalThis.clearTimeout = originalClearTimeout; },
      };
      exitCode = 0;
    } else if (surfaceReloadPath) {
      const manifestPath = `${outputBase}.wasm-web-generation.json`;
      const manifest = JSON.parse(fs.readFileSync(manifestPath, "utf8"));
      devSession = await loader.createTetraDevSession(appURL, manifest, bootstrapOptions);
      exitCode = 0;
    } else {
      exitCode = (await loader.runTetra(appURL, bootstrapOptions) | 0) & 0xff;
    }
    if (defaultSurfaceRoot.children.length < 1) throw new Error("default Surface bootstrap did not attach a canvas; exit=" + exitCode);
  } else {
    const result = await loader.instantiateTetra(appURL, supportURL, createSurfaceHost(), createSurfaceHostV2Options());
    instanceRef = result.instance;
    const tetraMain = instanceRef.exports.tetra_main;
    if (typeof tetraMain !== "function") {
      console.error("web module missing tetra_main export");
      process.exit(1);
    }
    exitCode = (tetraMain() | 0) & 0xff;
  }
  surfaceTrace.timings_ms.bootstrap = monotonicMS() - bootstrapStarted;
  surfaceTrace.exit_code = exitCode;
  flushSurfaceTrace("main_returned");
  const initialPresentStarted = monotonicMS();
  while (pendingAnimationFrames.length > 0) pendingAnimationFrames.shift()();
  surfaceTrace.timings_ms.initial_present = monotonicMS() - initialPresentStarted;
  flushSurfaceTrace("initial_frame_flushed");
  if (surfaceIdleMS > 0) {
    const beforeIdle = {
      frames: surfaceTrace.frames.length,
      applicationSteps: surfaceTrace.application_steps.length,
      frameBoundaries: surfaceTrace.frame_boundaries.length,
      pendingAnimationFrames: pendingAnimationFrames.length,
    };
    const idleStarted = monotonicMS();
    await new Promise(resolve => globalThis.setTimeout(resolve, surfaceIdleMS));
    await Promise.resolve();
    await Promise.resolve();
    surfaceTrace.idle = {
      requested_ms: surfaceIdleMS,
      elapsed_ms: monotonicMS() - idleStarted,
      frames: surfaceTrace.frames.length - beforeIdle.frames,
      application_steps: surfaceTrace.application_steps.length - beforeIdle.applicationSteps,
      frame_boundaries: surfaceTrace.frame_boundaries.length - beforeIdle.frameBoundaries,
      pending_animation_frames_before: beforeIdle.pendingAnimationFrames,
      pending_animation_frames_after: pendingAnimationFrames.length,
    };
    flushSurfaceTrace("idle_verified");
  }
  if (surfaceLocaleCycles > 0) {
    const target = surfaceCanvases[0];
    const keydown = target && target.listeners.get("keydown");
    if (typeof keydown !== "function") throw new Error("Surface locale cycle requires a keydown listener");
    for (let cycle = 0; cycle < surfaceLocaleCycles; cycle++) {
      keydown({ keyCode: 76, shiftKey: true, ctrlKey: true, altKey: false, metaKey: false,
        repeat: false, timeStamp: eventTime(30 + cycle), preventDefault() {} });
      await Promise.resolve();
      await Promise.resolve();
      while (pendingAnimationFrames.length > 0) pendingAnimationFrames.shift()();
    }
    flushSurfaceTrace("locale_cycles_flushed");
  }
  if (surfaceResizeWidth > 0) {
    if (!surfaceDefaultBootstrap || typeof surfaceResizeCallback !== "function")
      throw new Error("Surface resize trace requires default bootstrap with an observed canvas");
    const resizeStarted = monotonicMS();
    surfaceResizeCallback([{ contentRect: { width: surfaceResizeWidth, height: surfaceResizeHeight } }]);
    await Promise.resolve();
    await Promise.resolve();
    surfaceTrace.timings_ms.resize_step = monotonicMS() - resizeStarted;
    flushSurfaceTrace("resize_step_returned");
    const resizePresentStarted = monotonicMS();
    while (pendingAnimationFrames.length > 0) pendingAnimationFrames.shift()();
    surfaceTrace.timings_ms.resize_present = monotonicMS() - resizePresentStarted;
    flushSurfaceTrace("resize_frame_flushed");
  }
  // Each measured commit must reach the application and the presenter before
  // dispatching the next one. Keep every MET2 sample and the slowest phases.
  // Ordinary fixture invocations retain their single, last --surface-ime value.
  for (const text of surfaceRunIndex ? surfaceInputs : surfaceInputs.slice(-1)) {
    if (!text) continue;
    const target = surfaceCanvases[0];
    if (!target) throw new Error("Surface IME trace requested without a created canvas");
    const start = target.listeners.get("compositionstart");
    const update = target.listeners.get("compositionupdate");
    const end = target.listeners.get("compositionend");
    if (typeof start !== "function" || typeof update !== "function" || typeof end !== "function") {
      throw new Error("Surface IME listeners were not registered");
    }
    start({ data: "", timeStamp: eventTime(1) });
    update({ data: text, timeStamp: eventTime(2) });
    end({ data: text, timeStamp: eventTime(3) });
    flushSurfaceTrace("interaction_queued");
    const interactionStarted = monotonicMS();
    await Promise.resolve();
    await Promise.resolve();
    const timings = surfaceTrace.timings_ms;
    timings.interaction_step = Math.max(timings.interaction_step || 0,
      monotonicMS() - interactionStarted);
    flushSurfaceTrace("application_step_returned");
    const interactionPresentStarted = monotonicMS();
    while (pendingAnimationFrames.length > 0) pendingAnimationFrames.shift()();
    timings.interaction_present = Math.max(timings.interaction_present || 0,
      monotonicMS() - interactionPresentStarted);
    flushSurfaceTrace("interaction_frame_flushed");
  }
  if (surfaceReloadPath) {
    if (!devSession) throw new Error("Surface reload requested without a dev session");
    if (surfaceWatchReload) {
      if (!devWatchState || devWatchState.timers.length === 0) throw new Error("Surface watcher did not schedule a manifest poll");
      const reloadStarted = monotonicMS();
      const frameBoundaryStart = surfaceTrace.frame_boundaries.length;
      devWatchState.activateCandidate();
      const poll = devWatchState.timers.shift();
      await poll();
      await Promise.resolve();
      while (pendingAnimationFrames.length > 0) pendingAnimationFrames.shift()();
      if (devWatchState.watcherReloads.length !== 1) throw new Error("Surface watcher did not commit exactly one candidate");
      const result = devWatchState.watcherReloads[0];
      result.frame_boundaries = surfaceTrace.frame_boundaries.slice(frameBoundaryStart);
      const acquire = result.frame_boundaries.find(item => item.phase === "acquire");
      const present = acquire && result.frame_boundaries.find(item => item.phase === "present" && item.timestamp >= acquire.timestamp);
      result.raster_present_ms = acquire && present ? present.timestamp - acquire.timestamp : -1;
      surfaceTrace.reloads.push({ ...result, watcher: true, duration_ms: monotonicMS() - reloadStarted, root_children: defaultSurfaceRoot.children.length });
      flushSurfaceTrace("watch_reload_committed");
    } else {
    const candidateBytes = fs.readFileSync(surfaceReloadPath);
    const candidateSuffix = surfaceReloadPath.toLowerCase().endsWith(".wasm");
    const candidateBase = candidateSuffix ? surfaceReloadPath.slice(0, -5) : surfaceReloadPath;
    const candidateManifest = JSON.parse(fs.readFileSync(`${candidateBase}.wasm-web-generation.json`, "utf8"));
    const candidateSupportPath = `${candidateBase}.surface-v2-text.wasm`;
    let candidateSupportURL = null;
    if (fs.existsSync(candidateSupportPath)) {
      const candidateSupport = fs.readFileSync(candidateSupportPath);
      candidateSupportURL = moduleURL(candidateSupport);
    }
    const candidateURL = moduleURL(candidateBytes);
    const reloadStarted = monotonicMS();
    const frameBoundaryStart = surfaceTrace.frame_boundaries.length;
    const result = await devSession.reload(candidateURL, candidateManifest, { textRuntimeURL: candidateSupportURL });
    const profile = devSession.instance.exports.tetra_surface_web_profile;
    if (typeof profile === "function") result.profile_ms = Array.from({ length: 14 }, (_, index) => profile(index) | 0);
    await Promise.resolve();
    await Promise.resolve();
    while (pendingAnimationFrames.length > 0) pendingAnimationFrames.shift()();
    result.frame_boundaries = surfaceTrace.frame_boundaries.slice(frameBoundaryStart);
    const acquire = result.frame_boundaries.find(item => item.phase === "acquire");
    const present = acquire && result.frame_boundaries.find(item => item.phase === "present" && item.timestamp >= acquire.timestamp);
    result.raster_present_ms = acquire && present ? present.timestamp - acquire.timestamp : -1;
    surfaceTrace.reloads.push({ ...result, duration_ms: monotonicMS() - reloadStarted, root_children: defaultSurfaceRoot.children.length });
    flushSurfaceTrace("reload_committed");
    if (surfaceReloadRejections) {
      const activeGeneration = devSession.manifest.generation_sha256;
      const activeChildren = Array.from(defaultSurfaceRoot.children);
      const verifyRejected = async (kind, url, manifest) => {
        let message = "";
        try {
          await devSession.reload(url, manifest, { textRuntimeURL: candidateSupportURL });
        } catch (error) {
          message = String(error && error.message || error);
        }
        const currentChildren = Array.from(defaultSurfaceRoot.children);
        const rootPreserved = currentChildren.length === activeChildren.length &&
          currentChildren.every((child, index) => child === activeChildren[index]);
        surfaceTrace.reload_rejections.push({
          kind,
          rejected: message.length > 0,
          message,
          active_generation: devSession.manifest.generation_sha256,
          root_preserved: rootPreserved,
        });
        if (!message || devSession.manifest.generation_sha256 !== activeGeneration || !rootPreserved)
          throw new Error(`Surface ${kind} reload did not roll back transactionally`);
      };
      const schemaMismatch = { ...candidateManifest, surface_state_schema_sha256: "0".repeat(64) };
      await verifyRejected("schema", candidateURL, schemaMismatch);
      const corruptCandidateURL = moduleURL(Buffer.from([0, 97, 115, 109, 1]));
      await verifyRejected("instantiate", corruptCandidateURL, candidateManifest);
      flushSurfaceTrace("reload_rejections_verified");
    }
    }
  }
  if (surfaceEditorKeys) {
    const target = surfaceCanvases[0];
    if (!target) throw new Error("Surface editor-key trace requested without a created canvas");
    const keydown = target.listeners.get("keydown");
    if (typeof keydown !== "function") throw new Error("Surface keydown listener was not registered");
    const sendKey = (keyCode, modifiers = {}) => keydown({
      keyCode,
      shiftKey: Boolean(modifiers.shiftKey),
      ctrlKey: Boolean(modifiers.ctrlKey),
      altKey: false,
      metaKey: Boolean(modifiers.metaKey),
      repeat: false,
      timeStamp: eventTime(10 + surfaceTrace.application_steps.length),
      preventDefault() {},
    });
    sendKey(36);
    sendKey(37);
    sendKey(39, { shiftKey: true });
    sendKey(8);
    sendKey(35);
    sendKey(13);
    sendKey(90, { ctrlKey: true });
    sendKey(90, { ctrlKey: true, shiftKey: true });
    sendKey(80, { metaKey: true });
    sendKey(65, { ctrlKey: true });
    sendKey(36);
    sendKey(46);
    flushSurfaceTrace("editor_keys_queued");
    await Promise.resolve();
    await Promise.resolve();
    flushSurfaceTrace("editor_keys_step_returned");
    await drainSurfaceAnimationFrames();
    flushSurfaceTrace("editor_keys_frame_flushed");
  }
  if (surfaceClipboard) {
    const target = surfaceCanvases[0];
    if (!target) throw new Error("Surface clipboard trace requested without a created canvas");
    const keydown = target.listeners.get("keydown");
    if (typeof keydown !== "function") throw new Error("Surface keydown listener was not registered");
    const sendCommandKey = keyCode => keydown({
      keyCode,
      shiftKey: false,
      ctrlKey: true,
      altKey: false,
      metaKey: false,
      repeat: false,
      timeStamp: eventTime(50 + surfaceTrace.application_steps.length),
      preventDefault() {},
    });
    const finishClipboardStep = async stage => {
      flushSurfaceTrace(`${stage}_queued`);
      await Promise.resolve();
      await Promise.resolve();
      flushSurfaceTrace(`${stage}_step_returned`);
      while (pendingAnimationFrames.length > 0) pendingAnimationFrames.shift()();
      flushSurfaceTrace(`${stage}_frame_flushed`);
    };
    sendCommandKey(65);
    sendCommandKey(67);
    await finishClipboardStep("clipboard_copy");
    sendCommandKey(88);
    await finishClipboardStep("clipboard_cut");
    sendCommandKey(86);
    await finishClipboardStep("clipboard_paste");
  }
  if (surfaceInspector) {
    const findAccessibilityElement = (node, key) => {
      if (node && node.attributes instanceof Map && node.attributes.get("data-tetra-key") === key) return node;
      for (const child of node && Array.isArray(node.children) ? node.children : []) {
        const found = findAccessibilityElement(child, key);
        if (found) return found;
      }
      return null;
    };
    const inspectorButton = findAccessibilityElement(defaultSurfaceRoot, "12:1");
    const click = inspectorButton && inspectorButton.listeners.get("click");
    if (typeof click !== "function") throw new Error("Surface Inspector accessibility action was not registered");
    click({ timeStamp: eventTime(90), preventDefault() {} });
    flushSurfaceTrace("inspector_queued");
    await Promise.resolve();
    await Promise.resolve();
    flushSurfaceTrace("inspector_step_returned");
    while (pendingAnimationFrames.length > 0) pendingAnimationFrames.shift()();
    flushSurfaceTrace("inspector_frame_flushed");
  }
  if (surfaceClose) {
    if (devSession) {
      if (devWatcher) devWatcher.close();
      else devSession.close();
      if (devWatchState) devWatchState.restore();
      flushSurfaceTrace("close_queued");
      const closeStarted = monotonicMS();
      await Promise.resolve();
      await Promise.resolve();
      surfaceTrace.timings_ms.close_step = monotonicMS() - closeStarted;
      flushSurfaceTrace("close_step_returned");
      if (defaultSurfaceRoot.children.length !== 0) throw new Error("Surface dev session resources survived shutdown");
    } else {
    const pagehide = lifecycleListeners.get("pagehide");
    if (typeof pagehide !== "function") throw new Error("Surface pagehide listener was not registered");
    pagehide({ timeStamp: eventTime(100) });
    pagehide({ timeStamp: eventTime(101) });
    flushSurfaceTrace("close_queued");
    const closeStarted = monotonicMS();
    await Promise.resolve();
    await Promise.resolve();
    surfaceTrace.timings_ms.close_step = monotonicMS() - closeStarted;
    flushSurfaceTrace("close_step_returned");
    if (lifecycleListeners.has("pagehide")) throw new Error("Surface pagehide listener survived shutdown");
    if (surfaceDefaultBootstrap && defaultSurfaceRoot.children.length !== 0) throw new Error("Surface DOM presentation resources survived shutdown");
    }
  }
  if (surfaceTrace.frames.length > 0) {
    surfaceTrace.workload_identity.width = surfaceTrace.frames[0].width | 0;
    surfaceTrace.workload_identity.height = surfaceTrace.frames[0].height | 0;
  }
  flushSurfaceTrace("complete");
  process.exit(exitCode);
} catch (err) {
  console.error(String(err && err.stack ? err.stack : err));
  process.exit(1);
}
