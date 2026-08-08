package wasm32_web

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestBrowserSurfaceHostV2ValidatesCanonicalResourceSections(t *testing.T) {
	loader := string(LoaderModule("app.wasm"))
	for _, needle := range []string{
		"const RESOURCE_MAGIC = 844256084;",
		"const resourcesSection = sections[1]",
		"resourceGeneration !== generation",
		"glyphStride !== 11",
		"imageStride !== 15",
		"glyphStart > glyphBytes - glyphLength",
		"imageStart > imageBytes - imageLength",
	} {
		if !strings.Contains(loader, needle) {
			t.Fatalf("browser Host v2 loader missing resource validation %q", needle)
		}
	}
}

func TestBrowserSurfaceHostV2LazilyInitializesWebGPUAndFallsBackOnLoss(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not found; skipping lazy WebGPU Host execution")
	}
	tmp := t.TempDir()
	loaderPath := filepath.Join(tmp, "loader.mjs")
	if err := os.WriteFile(loaderPath, LoaderModule("app.wasm"), 0o600); err != nil {
		t.Fatal(err)
	}
	scriptPath := filepath.Join(tmp, "lazy-webgpu.mjs")
	script := `
import { createSurfaceHostV2BrowserBridge } from "./loader.mjs";
const memory = new WebAssembly.Memory({ initial: 2 });
const instanceRef = { instance: { exports: { memory } } };
const view = new DataView(memory.buffer);
let adapterRequests = 0, deviceRequests = 0, loseDevice;
const lost = new Promise(resolve => { loseDevice = resolve; });
const device = { lost, destroy() {} };
const adapter = { requestDevice() { deviceRequests++; return Promise.resolve(device); } };
Object.defineProperty(globalThis, "navigator", { configurable: true, value: { gpu: { requestAdapter() { adapterRequests++; return Promise.resolve(adapter); } } } });
const states = [], presents = [];
const canvas = {
  width: 0, height: 0, style: {},
  getContext() { return { createImageData(w, h) { return { data: new Uint8ClampedArray(w*h*4) }; }, putImageData() { presents.push(1); } }; },
  addEventListener() {}, removeEventListener() {}, focus() {},
};
const host = createSurfaceHostV2BrowserBridge(instanceRef, {
  canvas, synchronousPresent: true,
  frameLease: { ptr: 8192, capacity: 64, stride: 16 },
  gpuStateSink(state) { states.push(state); },
});
const spec = 0, out = 64, lease = 80, packet = 1024, generation = 9;
for (const [index, value] of [2, 4*64, 4*64, 64, 0, 0, 0, 0].entries()) view.setInt32(spec + index*4, value, true);
if (host.__tetra_surface_host_v2_window_create(spec, 8, out) !== 0) throw new Error("window create");
const handle = view.getInt32(out, true);
new Uint8Array(memory.buffer, 8192, 64).fill(255);
const put = (offset, value) => view.setInt32(packet + offset, value, true);
const align8 = value => (value + 7) & ~7;
function writePacket(promotable) {
  const commandWords = promotable ? 36 : 11;
  const displayLength = 24 + (commandWords + 2) * 4;
  const displayOffset = 256;
  const resourceOffset = align8(displayOffset + displayLength);
  const damageOffset = resourceOffset + 40;
  const metricsOffset = damageOffset + 32;
  const packetLength = metricsOffset + 48;
  new Uint8Array(memory.buffer, packet, packetLength).fill(0);
  for (const [offset, value] of [[0,843600724],[4,2],[8,256],[12,packetLength],[20,handle],[24,generation],[28,4*64],[32,4*64],[36,64],[40,generation],[44,5]]) put(offset,value);
  const sections = [[displayOffset,displayLength],[resourceOffset,40],[damageOffset,32],[metricsOffset,48],[packetLength,0]];
  for (let index=0; index<5; index++) { put((13+index*2)*4,sections[index][0]); put((14+index*2)*4,sections[index][1]); }
  put(displayOffset,843859028); put(displayOffset+4,2); put(displayOffset+8,generation); put(displayOffset+12,commandWords); put(displayOffset+16,2);
  const words = [1145850956,generation,commandWords,promotable?2:0,0,0,0,0,0,0,0];
  if (promotable) {
    words.push(19,13,0,0,0,0,0,0,0,0,0,0,128);
    words.push(20,12,0,0,0,0,0,0,0,0,0,0);
  }
  for (let index=0; index<words.length; index++) put(displayOffset+24+index*4,words[index]);
  put(displayOffset+24+commandWords*4,1145850956); put(displayOffset+28+commandWords*4,0);
  for (const [offset,value] of [[0,844256084],[4,2],[8,generation],[12,0],[16,11],[20,0],[24,15],[28,0],[32,0],[36,0]]) put(resourceOffset+offset,value);
  for (const [offset,value] of [[0,843924564],[4,2],[8,generation],[12,1],[16,64],[20,0],[24,0],[28,0]]) put(damageOffset+offset,value);
  for (const [index,value] of [844383565,2,generation,1,1000,9000,0,0,0,0,0,0].entries()) put(metricsOffset+index*4,value);
  return packetLength;
}

function present(promotable) {
  if (host.__tetra_surface_host_v2_acquire_frame(handle,64,lease,6) !== 0) throw new Error("acquire");
  const length = writePacket(promotable);
  if (host.__tetra_surface_host_v2_present_damage(handle,packet,length) !== 0) throw new Error("present");
}
present(false); present(false); present(false);
await Promise.resolve(); await Promise.resolve();
if (adapterRequests !== 0 || deviceRequests !== 0) throw new Error("static frames initialized WebGPU");
present(true); present(true);
await Promise.resolve();
if (adapterRequests !== 0) throw new Error("probe started before benefit threshold");
present(true);
await new Promise(resolve => setImmediate(resolve));
if (adapterRequests !== 1 || deviceRequests !== 1 || !states.some(state => state.state === "ready")) throw new Error("lazy WebGPU device not initialized: "+JSON.stringify(states));
loseDevice({ reason: "destroyed", message: "test loss" });
await new Promise(resolve => setImmediate(resolve));
if (!states.some(state => state.state === "device-lost") || !states.some(state => state.state === "cpu" && state.diagnostic === "test loss")) throw new Error("device loss did not fall back: "+JSON.stringify(states));
present(true); present(true); present(true);
await new Promise(resolve => setImmediate(resolve));
if (adapterRequests !== 1 || deviceRequests !== 1) throw new Error("lost device was reprobed without a new Host generation");
present(false);
if (presents.length !== 10) throw new Error("CPU presentation changed across probe/loss: "+presents.length);
console.log("surface-host-v2-lazy-webgpu-ok");
`
	if err := os.WriteFile(scriptPath, []byte(strings.TrimSpace(script)+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	output, err := exec.Command(node, scriptPath).CombinedOutput()
	if err != nil {
		t.Fatalf("execute lazy WebGPU Host fixture: %v\n%s", err, output)
	}
	if !strings.Contains(string(output), "surface-host-v2-lazy-webgpu-ok") {
		t.Fatalf("lazy WebGPU Host output = %q", output)
	}
}

func TestBrowserSurfaceHostV2PresentsDamageAndPreservesComposition(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not found; skipping browser Host v2 execution")
	}
	tmp := t.TempDir()
	loaderPath := filepath.Join(tmp, "loader.mjs")
	if err := os.WriteFile(loaderPath, LoaderModule("app.wasm"), 0o600); err != nil {
		t.Fatalf("write generated loader: %v", err)
	}
	scriptPath := filepath.Join(tmp, "host-v2.mjs")
	script := `
import { createSurfaceHostV2BrowserBridge } from "./loader.mjs";
const memory = new WebAssembly.Memory({ initial: 2 });
const heapCursor = new WebAssembly.Global({ value: "i32", mutable: true }, 130816);
let applicationSteps = 0;
const instanceRef = { instance: { exports: { memory, __tetra_heap_cursor: heapCursor,
  tetra_surface_web_step() { applicationSteps++; return 0; },
  tetra_surface_web_profile(index) { return index >= 0 && index < 14 ? index : -1; } } } };
let view = new DataView(memory.buffer);
const listeners = new Map();
const presents = [];
let resizeCallback = null, resizeDisconnected = false;
globalThis.ResizeObserver = class {
  constructor(callback) { resizeCallback = callback; }
  observe() {}
  disconnect() { resizeDisconnected = true; }
};
const context = {
  createImageData(width, height) { return { width, height, data: new Uint8ClampedArray(width * height * 4) }; },
  putImageData(image, dx, dy, x, y, width, height) { presents.push({ image, dx, dy, x, y, width, height }); },
};
const canvas = {
  width: 0, height: 0, style: {},
  getContext() { return context; },
  getBoundingClientRect() { return { left: 10, top: 20 }; },
  addEventListener(name, listener) { listeners.set(name, listener); },
  removeEventListener(name) { listeners.delete(name); },
  focus() {},
};
const frames = [];
const frameTimings = [];
const presentedMetrics = [];
const profiles = [];
globalThis.requestAnimationFrame = (callback) => { frames.push(callback); return frames.length; };
const width = 66, height = 2, stride = width * 4, pixelBytes = stride * height;
const storage = new Map();
const host = createSurfaceHostV2BrowserBridge(instanceRef, {
  canvas,
  storage,
  frameTimingSink(phase, timestamp) { frameTimings.push({ phase, timestamp }); },
  frameMetricsSink(handle, metrics) { presentedMetrics.push({ handle, metrics }); },
  profileSink(values) { profiles.push(values); },
});
if (host.__tetra_surface_host_v2_abi_version() !== 2) throw new Error("ABI version");

const spec = 0, outHandle = 64, lease = 80, required = 104, metrics = 128;
const invalidSpec = 16384, invalidOut = 16432;
for (const [index, value] of [2, width * 64, height * 64, 64, 0, 0, 1, 0, 0x410054].entries()) view.setInt32(invalidSpec + index * 4, value, true);
view.setInt32(invalidOut, 99, true);
if (host.__tetra_surface_host_v2_window_create(invalidSpec, 9, invalidOut) !== 2 || view.getInt32(invalidOut, true) !== 99) throw new Error("dirty window title padding accepted");
view.setInt32(invalidSpec + 24, 2, true);
view.setInt32(invalidSpec + 32, 0x20c2, true);
if (host.__tetra_surface_host_v2_window_create(invalidSpec, 9, invalidOut) !== 2 || view.getInt32(invalidOut, true) !== 99) throw new Error("invalid UTF-8 window title accepted");
for (const [index, value] of [2, 8192 * 64, 8192 * 64, 64, 0, 0, 0, 0].entries()) view.setInt32(invalidSpec + index * 4, value, true);
const cursorBeforeOversize = heapCursor.value;
if (host.__tetra_surface_host_v2_window_create(invalidSpec, 8, invalidOut) !== 8 || heapCursor.value !== cursorBeforeOversize || view.getInt32(invalidOut, true) !== 99) throw new Error("oversized frame arena mutated heap");
for (const [index, value] of [2, width * 64, height * 64, 64, 0, 0, 0, 0].entries()) view.setInt32(spec + index * 4, value, true);
if (host.__tetra_surface_host_v2_window_create(spec, 8, outHandle) !== 0) throw new Error("window create");
view = new DataView(memory.buffer);
const handle = view.getInt32(outHandle, true);
if (handle !== 1 || canvas.width !== width || canvas.height !== height) throw new Error("window identity");

const settingsKey = 16640, settingsBytes = 16704, settingsRequired = 16800;
new Uint8Array(memory.buffer, settingsKey, 12).set(new TextEncoder().encode("studio.state"));
new Uint8Array(memory.buffer, settingsBytes, 5).set([1, 3, 5, 7, 9]);
if (host.__tetra_surface_host_v2_settings(handle, 1, settingsKey, 12, settingsBytes, 5, settingsRequired) !== 0 || view.getInt32(settingsRequired, true) !== 5) throw new Error("settings save");
new Uint8Array(memory.buffer, settingsBytes, 5).fill(77);
if (host.__tetra_surface_host_v2_settings(handle, 2, settingsKey, 12, settingsBytes, 4, settingsRequired) !== 1 || view.getInt32(settingsRequired, true) !== 5 || new Uint8Array(memory.buffer, settingsBytes, 5).some(value => value !== 77)) throw new Error("settings short load mutated output");
if (host.__tetra_surface_host_v2_settings(handle, 2, settingsKey, 12, settingsBytes, 5, settingsRequired) !== 0 || Array.from(new Uint8Array(memory.buffer, settingsBytes, 5)).join(",") !== "1,3,5,7,9") throw new Error("settings load");
new Uint8Array(memory.buffer, settingsKey, 12).set(new TextEncoder().encode("../bad/state"));
if (host.__tetra_surface_host_v2_settings(handle, 1, settingsKey, 12, settingsBytes, 5, settingsRequired) !== 2) throw new Error("settings unsafe key accepted");

let tabPrevented = false;
listeners.get("keydown")({ keyCode: 9, shiftKey: true, ctrlKey: false, altKey: false, metaKey: false, repeat: false, timeStamp: 11, preventDefault() { tabPrevented = true; } });
const events = 4096;
if (host.__tetra_surface_host_v2_wait_events(events, 20, required, 0) !== 0 || !tabPrevented) throw new Error("Tab key default escaped engine");
if (view.getInt32(events + 12, true) !== 1 || view.getInt32(events + 32, true) !== 6 || view.getInt32(events + 40, true) !== 9 || view.getInt32(events + 52, true) !== 1) throw new Error("canonical Tab event");

listeners.get("pointermove")({ clientX: 11.5, clientY: 22, pointerId: 7, timeStamp: 12 });
listeners.get("compositionupdate")({ data: "ї", timeStamp: 13 });
if (host.__tetra_surface_host_v2_wait_events(events, 8, required, 0) !== 1) throw new Error("short event buffer accepted");
const needed = view.getInt32(required, true);
if (needed <= 8) throw new Error("event required size");
if (host.__tetra_surface_host_v2_wait_events(events, needed, required, 0) !== 0) throw new Error("event drain");
if (view.getInt32(events + 12, true) !== 2 || view.getInt32(events + 32, true) !== 4) throw new Error("pointer event lost");
const second = events + (8 + 12) * 4;
if (view.getInt32(second, true) !== 10 || view.getInt32(second + 40, true) !== 2) throw new Error("composition event lost");
const textBase = events + (8 + 24) * 4;
if ((view.getInt32(textBase, true) & 0xffff) !== 0x97d1) throw new Error("composition UTF-8 changed");

if (host.__tetra_surface_host_v2_acquire_frame(handle, pixelBytes, lease, 6) !== 0) throw new Error("frame acquire");
if (host.__tetra_surface_host_v2_acquire_frame(handle, pixelBytes, lease, 6) !== 9) throw new Error("active frame lease did not report busy");
const pixels = view.getInt32(lease + 8, true);
if (pixels < 130816 || (pixels & 15) !== 0 || heapCursor.value <= pixels || memory.buffer.byteLength <= 2 * 65536) throw new Error("compiler-owned frame arena did not reserve aligned grown memory");
const firstLease = view.getInt32(lease, true);
if (host.__tetra_surface_host_v2_frame_mapping(handle, firstLease) !== pixels || host.__tetra_surface_host_v2_frame_mapping(handle, firstLease + 1) !== 0) throw new Error("scoped frame mapping");
if (host.__tetra_surface_host_v2_cancel_frame(handle, firstLease + 1) !== 6) throw new Error("stale frame lease cancelled");
if (host.__tetra_surface_host_v2_cancel_frame(handle, firstLease) !== 0 || host.__tetra_surface_host_v2_cancel_frame(handle, firstLease) !== 6) throw new Error("frame cancel lifecycle");
if (host.__tetra_surface_host_v2_frame_mapping(handle, firstLease) !== 0) throw new Error("stale frame mapping survived cancel");
if (host.__tetra_surface_host_v2_acquire_frame(handle, pixelBytes, lease, 6) !== 0) throw new Error("frame reacquire after cancel");
if (view.getInt32(lease + 4, true) !== 0 || view.getInt32(lease + 8, true) !== pixels || view.getInt32(lease + 20, true) !== stride) throw new Error("frame lease");
const source = new Uint8Array(memory.buffer, pixels, pixelBytes);
for (let index = 0; index < width * height; index++) source.set([3 + index % 8, 2 + index % 8, 1 + index % 8, 255], index * 4);

const packet = 1024, packetLen = 464, generation = 7;
const i32 = (offset, value) => view.setInt32(packet + offset, value, true);
i32(0, 843600724); i32(4, 2); i32(8, 256); i32(12, packetLen); i32(16, 0);
i32(20, handle); i32(24, generation); i32(28, width * 64); i32(32, height * 64); i32(36, 64); i32(40, 1); i32(44, 5);
const sections = [[256, 76], [336, 40], [376, 40], [416, 48], [464, 0]];
for (let index = 0; index < sections.length; index++) { i32((13 + index * 2) * 4, sections[index][0]); i32((14 + index * 2) * 4, sections[index][1]); }
i32(256, 843859028); i32(260, 2); i32(264, generation); i32(268, 11); i32(272, 2); i32(276, 0);
const displayWords = [1145850956, generation, 11, 0, 0, 0, 0, 65536, 65536, 0, 0, 1145850956, 0];
for (let index = 0; index < displayWords.length; index++) i32(280 + index * 4, displayWords[index]);
i32(336, 844256084); i32(340, 2); i32(344, generation); i32(348, 0); i32(352, 11);
i32(356, 0); i32(360, 15); i32(364, 0); i32(368, 0); i32(372, 0);
i32(376, 843924564); i32(380, 2); i32(384, generation); i32(388, 2); i32(392, 64); i32(396, 0);
i32(400, 0); i32(404, 0); i32(408, 1); i32(412, 0);
const inputTimestampMS = Math.max(1, Math.trunc(globalThis.performance.now()));
const metricsValues = [844383565, 2, generation, 5, 4200, 1700, 0, 0, inputTimestampMS, 33, 0, 0];
for (const [index, value] of metricsValues.entries()) i32(416 + index * 4, value);
if (host.__tetra_surface_host_v2_present_damage(handle, packet, packetLen) !== 0) throw new Error("present damage");
if (presents.length !== 0 || frames.length !== 1) throw new Error("present was not dirty-only rAF");
frames.shift()();
if (presents.length !== 1) throw new Error("rAF did not present");
if (presentedMetrics.length !== 1 || presentedMetrics[0].handle !== handle || presentedMetrics[0].metrics.generation !== generation ||
    presentedMetrics[0].metrics.frameBuildMicros !== 4200 || presentedMetrics[0].metrics.rasterMicros !== 1700 ||
    presentedMetrics[0].metrics.inputTimestampMS !== inputTimestampMS || presentedMetrics[0].metrics.inputSerial !== 33 ||
    presentedMetrics[0].metrics.presentedTimestampMS < inputTimestampMS || presentedMetrics[0].metrics.inputToPresentMS < 0)
  throw new Error("canonical frame metrics missing: " + JSON.stringify(presentedMetrics));
if (frameTimings.length !== 3 || frameTimings[0].phase !== "acquire" ||
    frameTimings[1].phase !== "acquire" || frameTimings[2].phase !== "present" ||
    !frameTimings.every(item => Number.isFinite(item.timestamp)) ||
    frameTimings[2].timestamp < frameTimings[1].timestamp) throw new Error("frame timing boundaries changed: " + JSON.stringify(frameTimings));
const presented = presents[0];
if (presented.width !== 66 || presented.height !== 2 || presented.image.data.slice(0, 4).join(",") !== "1,2,3,255") throw new Error("BGRA presentation changed");
if (presented.image.data.slice(64 * 4, 64 * 4 + 4).join(",") !== "1,2,3,255") throw new Error("second dirty tile lost");
if (host.__tetra_surface_host_v2_acquire_frame(handle, pixelBytes, lease, 6) !== 0) throw new Error("frame was not reusable");
source.fill(0);
for (let index = 0; index < width * height; index++) source.set([33, 22, 11, 255], index * 4);
const singleTilePacketLen = 456;
i32(12, singleTilePacketLen); i32(72, 32); i32(76, 408); i32(84, singleTilePacketLen);
i32(388, 1); i32(400, 1); i32(404, 0);
for (const [index, value] of metricsValues.entries()) i32(408 + index * 4, value);
if (host.__tetra_surface_host_v2_present_damage(handle, packet, singleTilePacketLen) !== 0 || frames.length !== 1) throw new Error("partial-tile present");
frames.shift()();
if (presented.image.data.slice(0, 4).join(",") !== "1,2,3,255") throw new Error("partial damage changed clean pixel");
if (presented.image.data.slice(64 * 4, 64 * 4 + 4).join(",") !== "11,22,33,255" ||
    presented.image.data.slice((width * height - 1) * 4, width * height * 4).join(",") !== "11,22,33,255")
  throw new Error("partial final tile BGRA conversion changed");
i32(12, packetLen); i32(72, 40); i32(76, 416); i32(84, packetLen);
i32(388, 2); i32(400, 0); i32(404, 0); i32(408, 1); i32(412, 0);
for (const [index, value] of metricsValues.entries()) i32(416 + index * 4, value);
if (host.__tetra_surface_host_v2_acquire_frame(handle, pixelBytes, lease, 6) !== 0) throw new Error("frame reacquire after partial tile");
view.setInt32(packet + 460, 1, true);
if (host.__tetra_surface_host_v2_present_damage(handle, packet, packetLen) !== 2 || frames.length !== 0) throw new Error("malformed metrics accepted");
view.setInt32(packet + 460, 0, true);
if (host.__tetra_surface_host_v2_cancel_frame(handle, view.getInt32(lease, true)) !== 0) throw new Error("malformed metrics consumed frame lease");
if (host.__tetra_surface_host_v2_acquire_frame(handle, pixelBytes, lease, 6) !== 0) throw new Error("frame reacquire after malformed metrics");
view.setInt32(packet + 48, 1, true);
if (host.__tetra_surface_host_v2_present_damage(handle, packet, packetLen) !== 2 || frames.length !== 0) throw new Error("reserved packet word accepted");
view.setInt32(packet + 48, 0, true);
if (host.__tetra_surface_host_v2_present_damage(handle, packet, packetLen) !== 0 || frames.length !== 1) throw new Error("valid retry lost frame lease");
frames.shift()();
resizeCallback([{ contentRect: { width: 67, height: 3 } }]);
if (canvas.width !== 67 || canvas.height !== 3) throw new Error("browser resize did not update presentation resources");
if (host.__tetra_surface_host_v2_wait_events(events, 20, required, 0) !== 0) throw new Error("resize event drain");
if (view.getInt32(events + 12, true) !== 1 || view.getInt32(events + 32, true) !== 13 ||
    view.getInt32(events + 44, true) !== 67 * 64 || view.getInt32(events + 48, true) !== 3 * 64) throw new Error("resize event changed");
if (host.__tetra_surface_host_v2_acquire_frame(handle, 67 * 3 * 4, lease, 6) !== 0 ||
    view.getInt32(lease + 20, true) !== 67 * 4) throw new Error("resized frame lease");
if (host.__tetra_surface_host_v2_metrics(handle, 0, metrics, 12) !== 0) throw new Error("metrics");
const expectedMetrics = [2, 67 * 64, 3 * 64, 64, 67, 3, 67 * 4, 1, 3, 1, 1, 1];
for (let index = 0; index < expectedMetrics.length; index++)
  if (view.getInt32(metrics + index * 4, true) !== expectedMetrics[index]) throw new Error("metrics ABI " + index);
if (host.__tetra_surface_host_v2_window_destroy(handle) !== 0) throw new Error("window destroy");
if (!resizeDisconnected) throw new Error("resize observer leaked");
const heapHighWater = heapCursor.value;
if (host.__tetra_surface_host_v2_window_create(spec, 8, outHandle) !== 0) throw new Error("window recreate");
const recreated = view.getInt32(outHandle, true);
if (host.__tetra_surface_host_v2_acquire_frame(recreated, pixelBytes, lease, 6) !== 0 ||
    view.getInt32(lease + 8, true) !== pixels || heapCursor.value !== heapHighWater) throw new Error("released frame arena was not reused");
if (host.__tetra_surface_host_v2_window_destroy(recreated) !== 0) throw new Error("recreated window destroy");
const reloadedHost = createSurfaceHostV2BrowserBridge(instanceRef, {
  canvas, storage, frameLease: { ptr: pixels, capacity: pixelBytes, stride },
});
if (reloadedHost.__tetra_surface_host_v2_window_create(spec, 8, outHandle) !== 0) throw new Error("reloaded window create");
const reloadedHandle = view.getInt32(outHandle, true);
new Uint8Array(memory.buffer, settingsKey, 12).set(new TextEncoder().encode("studio.state"));
new Uint8Array(memory.buffer, settingsBytes, 5).fill(0);
if (reloadedHost.__tetra_surface_host_v2_settings(reloadedHandle, 2, settingsKey, 12, settingsBytes, 5, settingsRequired) !== 0 ||
    Array.from(new Uint8Array(memory.buffer, settingsBytes, 5)).join(",") !== "1,3,5,7,9") throw new Error("settings did not survive Host instance reload");
if (reloadedHost.__tetra_surface_host_v2_window_destroy(reloadedHandle) !== 0) throw new Error("reloaded window destroy");
await Promise.resolve();
if (applicationSteps !== 1) throw new Error("browser events did not coalesce one application step: " + applicationSteps);
if (profiles.length !== 1 || profiles[0].length !== 14 || profiles[0][13] !== 13) throw new Error("production profile sink mismatch");
console.log("surface-host-v2-browser-ok");
`
	if err := os.WriteFile(scriptPath, []byte(strings.TrimSpace(script)+"\n"), 0o600); err != nil {
		t.Fatalf("write browser Host v2 runner: %v", err)
	}
	out, err := exec.Command(node, scriptPath).CombinedOutput()
	if err != nil {
		t.Fatalf("execute browser Host v2: %v\n%s", err, out)
	}
	if !strings.Contains(string(out), "surface-host-v2-browser-ok") {
		t.Fatalf("browser Host v2 output = %q", out)
	}
}

func TestBrowserSurfaceHostV2PreservesRequestedSizeUntilFirstFrame(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not found; skipping browser root metrics execution")
	}
	tmp := t.TempDir()
	loaderPath := filepath.Join(tmp, "loader.mjs")
	if err := os.WriteFile(loaderPath, LoaderModule("app.wasm"), 0o600); err != nil {
		t.Fatal(err)
	}
	scriptPath := filepath.Join(tmp, "root-metrics.mjs")
	script := `
import { createSurfaceHostV2BrowserBridge } from "./loader.mjs";
const memory = new WebAssembly.Memory({ initial: 40 });
const instanceRef = { instance: { exports: { memory } } };
const view = new DataView(memory.buffer);
let resizeCallback = null;
globalThis.ResizeObserver = class {
  constructor(callback) { resizeCallback = callback; }
  observe() {}
  disconnect() {}
};
const context = {
  createImageData(width, height) { return { width, height, data: new Uint8ClampedArray(width * height * 4) }; },
  putImageData() {},
};
const canvas = {
  width: 0, height: 0, clientWidth: 320, clientHeight: 640, style: {},
  getContext() { return context; }, addEventListener() {}, removeEventListener() {}, focus() {},
};
let leased = null;
const host = createSurfaceHostV2BrowserBridge(instanceRef, {
  canvas,
  createFrameLease(spec) { leased = spec; return { ptr: 4096, capacity: 800 * 640 * 4, stride: 800 * 4 }; },
});
const spec = 0, handleOut = 64, metrics = 80;
for (const [index, value] of [2, 800 * 64, 600 * 64, 64, 0, 0, 0, 0].entries()) view.setInt32(spec + index * 4, value, true);
if (host.__tetra_surface_host_v2_window_create(spec, 8, handleOut) !== 0) throw new Error("window create");
const handle = view.getInt32(handleOut, true);
if (host.__tetra_surface_host_v2_metrics(handle, 0, metrics, 12) !== 0) throw new Error("metrics");
if (!leased || leased.width !== 800 || leased.height !== 600 || leased.width26_6 !== 800 * 64 || leased.height26_6 !== 600 * 64)
  throw new Error("first lease did not preserve requested size: " + JSON.stringify(leased));
if (canvas.width !== 800 || canvas.height !== 600 || view.getInt32(metrics + 4, true) !== 800 * 64 || view.getInt32(metrics + 8, true) !== 600 * 64)
  throw new Error("canonical initial metrics mismatch");
if (typeof resizeCallback !== "function") throw new Error("resize observer missing");
resizeCallback([{ contentRect: { width: 320, height: 640 } }]);
if (canvas.width !== 320 || canvas.height !== 640) throw new Error("post-create root resize was not applied");
console.log("surface-root-metrics-ok");
`
	if err := os.WriteFile(scriptPath, []byte(strings.TrimSpace(script)+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	output, err := exec.Command(node, scriptPath).CombinedOutput()
	if err != nil {
		t.Fatalf("execute browser root metrics fixture: %v\n%s", err, output)
	}
	if !strings.Contains(string(output), "surface-root-metrics-ok") {
		t.Fatalf("browser root metrics output = %q", output)
	}
}

func TestBrowserSurfaceHostV2PageHideQueuesOneCloseAndSchedulesApplicationStep(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not found; skipping browser close lifecycle execution")
	}
	tmp := t.TempDir()
	loaderPath := filepath.Join(tmp, "loader.mjs")
	if err := os.WriteFile(loaderPath, LoaderModule("app.wasm"), 0o600); err != nil {
		t.Fatalf("write generated loader: %v", err)
	}
	scriptPath := filepath.Join(tmp, "close-v2.mjs")
	script := `
import { createSurfaceHostV2BrowserBridge } from "./loader.mjs";
const memory = new WebAssembly.Memory({ initial: 2 });
let applicationSteps = 0;
const instanceRef = { instance: { exports: { memory,
  tetra_surface_web_step() { applicationSteps++; return 1; } } } };
const lifecycleListeners = new Map();
const lifecycleTarget = {
  addEventListener(name, listener) { lifecycleListeners.set(name, listener); },
  removeEventListener(name, listener) { if (lifecycleListeners.get(name) === listener) lifecycleListeners.delete(name); },
};
const canvas = {
  width: 0, height: 0, style: {},
  getContext() { return { createImageData(width, height) { return { width, height, data: new Uint8ClampedArray(width*height*4) }; }, putImageData() {} }; },
  addEventListener() {}, removeEventListener() {}, focus() {},
};
const host = createSurfaceHostV2BrowserBridge(instanceRef, {
  canvas, lifecycleTarget, frameLease: { ptr: 8192, capacity: 4096, stride: 256 },
});
const view = new DataView(memory.buffer), spec = 0, out = 64, events = 256, required = 128;
for (const [index, value] of [2, 64*64, 16*64, 64, 0, 0, 0, 0].entries()) view.setInt32(spec + index*4, value, true);
if (host.__tetra_surface_host_v2_window_create(spec, 8, out) !== 0) throw new Error("window create");
if (typeof lifecycleListeners.get("pagehide") !== "function") throw new Error("pagehide listener missing");
lifecycleListeners.get("pagehide")({ timeStamp: 77 });
lifecycleListeners.get("pagehide")({ timeStamp: 78 });
await Promise.resolve();
if (applicationSteps !== 1) throw new Error("close did not schedule exactly one application step: " + applicationSteps);
if (host.__tetra_surface_host_v2_wait_events(events, 20, required, 0) !== 0) throw new Error("close event drain");
if (view.getInt32(events + 12, true) !== 1 || view.getInt32(events + 32, true) !== 1) throw new Error("canonical close event missing");
const handle = view.getInt32(out, true);
if (host.__tetra_surface_host_v2_window_destroy(handle) !== 0) throw new Error("window destroy");
if (lifecycleListeners.has("pagehide")) throw new Error("pagehide listener leaked");
console.log("surface-host-v2-close-ok");
`
	if err := os.WriteFile(scriptPath, []byte(strings.TrimSpace(script)+"\n"), 0o600); err != nil {
		t.Fatalf("write browser close runner: %v", err)
	}
	out, err := exec.Command(node, scriptPath).CombinedOutput()
	if err != nil {
		t.Fatalf("execute browser close lifecycle: %v\n%s", err, out)
	}
	if !strings.Contains(string(out), "surface-host-v2-close-ok") {
		t.Fatalf("browser close lifecycle output = %q", out)
	}
}

func TestBrowserSurfaceHostV2ReentersApplicationWhileEngineAnimationIsActive(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not found; skipping browser animation re-entry execution")
	}
	tmp := t.TempDir()
	loaderPath := filepath.Join(tmp, "loader.mjs")
	if err := os.WriteFile(loaderPath, LoaderModule("app.wasm"), 0o600); err != nil {
		t.Fatalf("write generated loader: %v", err)
	}
	scriptPath := filepath.Join(tmp, "animation-v2.mjs")
	script := `
import { createSurfaceHostV2BrowserBridge } from "./loader.mjs";
const memory = new WebAssembly.Memory({ initial: 2 });
let applicationSteps = 0, animationQueries = 0, rafCalls = 0;
globalThis.requestAnimationFrame = callback => { rafCalls++; setImmediate(() => callback(rafCalls * 16)); return rafCalls; };
const instanceRef = { instance: { exports: { memory,
  tetra_surface_web_step() { applicationSteps++; return 0; },
  tetra_surface_web_animation_active() { animationQueries++; return applicationSteps < 3 ? 1 : 0; },
} } };
const lifecycleListeners = new Map();
const lifecycleTarget = { addEventListener(name, listener) { lifecycleListeners.set(name, listener); }, removeEventListener() {} };
const canvas = { width: 0, height: 0, style: {}, getContext() { return { createImageData(width,height) { return { width,height,data:new Uint8ClampedArray(width*height*4) }; }, putImageData() {} }; }, addEventListener() {}, removeEventListener() {}, focus() {} };
const host = createSurfaceHostV2BrowserBridge(instanceRef, { canvas, lifecycleTarget, frameLease: { ptr: 8192, capacity: 4096, stride: 256 } });
const view = new DataView(memory.buffer), spec = 0, out = 64;
for (const [index, value] of [2, 64*64, 16*64, 64, 0, 0, 0, 0].entries()) view.setInt32(spec + index*4, value, true);
if (host.__tetra_surface_host_v2_window_create(spec, 8, out) !== 0) throw new Error("window create");
lifecycleListeners.get("pagehide")({ timeStamp: 77 });
await new Promise(resolve => setTimeout(resolve, 40));
if (applicationSteps !== 3 || rafCalls !== 2 || animationQueries !== 3) throw new Error("animation re-entry steps=" + applicationSteps + " raf=" + rafCalls + " queries=" + animationQueries);
console.log("surface-host-v2-animation-reentry-ok");
`
	if err := os.WriteFile(scriptPath, []byte(strings.TrimSpace(script)+"\n"), 0o600); err != nil {
		t.Fatalf("write browser animation runner: %v", err)
	}
	out, err := exec.Command(node, scriptPath).CombinedOutput()
	if err != nil {
		t.Fatalf("execute browser animation re-entry: %v\n%s", err, out)
	}
	if !strings.Contains(string(out), "surface-host-v2-animation-reentry-ok") {
		t.Fatalf("browser animation re-entry output = %q", out)
	}
}

func TestBrowserSurfaceHostV2BuildsSemanticMirrorFromCanonicalAccessibilityPayload(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not found; skipping browser accessibility mirror execution")
	}
	tmp := t.TempDir()
	loaderPath := filepath.Join(tmp, "loader.mjs")
	if err := os.WriteFile(loaderPath, LoaderModule("app.wasm"), 0o600); err != nil {
		t.Fatalf("write generated loader: %v", err)
	}
	scriptPath := filepath.Join(tmp, "a11y-v2.mjs")
	script := `
import { createSurfaceHostV2BrowserBridge } from "./loader.mjs";
const memory = new WebAssembly.Memory({ initial: 2 });
const instanceRef = { instance: { exports: { memory } } };
const view = new DataView(memory.buffer);
class Element {
  constructor() { this.attributes = new Map(); this.children = []; this.style = {}; this.tabIndex = -1; this.id = ""; this.listeners = new Map(); }
  setAttribute(name, value) { this.attributes.set(name, String(value)); }
  appendChild(value) { this.children.push(value); }
  replaceChildren(...values) { this.children = values; }
  addEventListener(name, listener) { this.listeners.set(name, listener); }
}
const documentRef = { createElement() { return new Element(); } };
globalThis.document = documentRef;
const parent = new Element();
const canvas = { style: {}, width: 0, height: 0, parentNode: parent, attributes: new Map(),
  setAttribute(name, value) { this.attributes.set(name, String(value)); }, removeAttribute(name) { this.attributes.delete(name); },
  getContext() { return { createImageData(w, h) { return { data: new Uint8ClampedArray(w*h*4) }; }, putImageData() {} }; }, addEventListener() {}, removeEventListener() {} };
const host = createSurfaceHostV2BrowserBridge(instanceRef, { canvas, frameLease: { ptr: 8192, capacity: 8192, stride: 256 } });
const spec = 0, out = 64;
for (const [index, value] of [2, 64*64, 32*64, 64, 0, 0, 0, 0].entries()) view.setInt32(spec + index*4, value, true);
if (host.__tetra_surface_host_v2_window_create(spec, 8, out) !== 0) throw new Error("window");
if (canvas.tabIndex !== 0 || canvas.attributes.get("role") !== "application") throw new Error("canvas keyboard/accessibility root");
const handle = view.getInt32(out, true), payload = 1024, generation = 5;
const text = new TextEncoder().encode("Tetra StudioЗібратиГотово");
const total = 32 + 2*96 + text.length;
const put = (offset, value) => view.setInt32(payload + offset, value, true);
put(0, 844644692); put(4, 2); put(8, generation); put(12, 2); put(16, 24); put(20, 224); put(24, text.length); put(28, total);
const record = (index, values) => { for (let field = 0; field < 24; field++) put(32 + index*96 + field*4, values[field] ?? 0); };
const rootName = new TextEncoder().encode("Tetra Studio").length;
const buttonName = new TextEncoder().encode("Зібрати").length;
record(0, [1,1,-1,-1,1,0,0,0,rootName,-1,0,-1,0,0,0,64*64,32*64,-1,-1,-1,-1,0,0,0]);
record(1, [2,2,1,1,7,36,91,rootName,buttonName,-1,0,rootName+buttonName,text.length-rootName-buttonName,0,0,120*64,32*64,1,1,1,1,2,3,0]);
new Uint8Array(memory.buffer, payload + 224, text.length).set(text);
if (host.__tetra_surface_host_v2_accessibility(handle, generation, payload, total) !== 0) throw new Error("accessibility publish");
const root = parent.children[0];
if (!root || root.attributes.get("data-tetra-accessibility") !== String(handle)) throw new Error("engine-owned mirror root");
if (root.children.length !== 1 || root.children[0].attributes.get("role") !== "application") throw new Error("root semantics");
const button = root.children[0].children[0];
if (!button || button.attributes.get("role") !== "button" || button.attributes.get("aria-label") !== "Зібрати" || button.attributes.get("aria-valuetext") !== "Готово") throw new Error("button semantics");
if (button.attributes.get("aria-selected") !== "true" || button.attributes.get("aria-labelledby") !== root.children[0].id || button.tabIndex !== 2) throw new Error("state relationships");
if (canvas.attributes.get("aria-activedescendant") !== button.id) throw new Error("focused semantic node was not exposed without moving canvas focus");
button.listeners.get("click")({ timeStamp: 44, preventDefault() {} });
button.listeners.get("focus")({ timeStamp: 45 });
const events = 4096, required = 512;
if (host.__tetra_surface_host_v2_wait_events(events, 40, required, 0) !== 0) throw new Error("accessibility event drain");
if (view.getInt32(events + 12, true) !== 2 || view.getInt32(events + 32, true) !== 19 || view.getInt32(events + 40, true) !== 91 || view.getInt32(events + 44, true) !== 2 || view.getInt32(events + 48, true) !== 2) throw new Error("accessibility action route");
if (view.getInt32(events + 80, true) !== 21 || view.getInt32(events + 88, true) !== 0 || view.getInt32(events + 92, true) !== 2 || view.getInt32(events + 96, true) !== 2) throw new Error("accessibility focus route");
put(8, generation + 1); put(32 + 96 + 20, 4);
if (host.__tetra_surface_host_v2_accessibility(handle, generation + 1, payload, total) !== 0 || canvas.attributes.has("aria-activedescendant")) throw new Error("cleared canonical focus remained active");
const previous = root.children[0];
put(8, generation + 2); put(32 + 20, 32); put(32 + 96 + 20, 36);
if (host.__tetra_surface_host_v2_accessibility(handle, generation + 2, payload, total) !== 2 || root.children[0] !== previous) throw new Error("multiple focused nodes mutated mirror");
put(32 + 20, 0); put(0, 0);
if (host.__tetra_surface_host_v2_accessibility(handle, generation + 2, payload, total) !== 2 || root.children[0] !== previous) throw new Error("malformed tree mutated mirror");
console.log("surface-host-v2-accessibility-ok");
`
	if err := os.WriteFile(scriptPath, []byte(script), 0o600); err != nil {
		t.Fatalf("write browser accessibility script: %v", err)
	}
	cmd := exec.Command(node, scriptPath)
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("browser accessibility mirror failed: %v\n%s", err, output)
	}
	if strings.TrimSpace(string(output)) != "surface-host-v2-accessibility-ok" {
		t.Fatalf("unexpected browser accessibility output: %q", output)
	}
}
