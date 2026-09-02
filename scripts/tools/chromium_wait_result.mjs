#!/usr/bin/env node

import process from "node:process";
import { writeFileSync } from "node:fs";

const endpoint = process.argv[2] || "";
const timeoutMS = Number.parseInt(process.argv[3] || "12000", 10);
const scenario = process.argv[4] || "";
const pageURL = process.argv[5] || "";
const screenshotPath = process.env.TETRA_SURFACE_SCREENSHOT_PATH || "";
const viewportWidth = Number.parseInt(process.env.TETRA_SURFACE_VIEWPORT_WIDTH || "800", 10);
const viewportHeight = Number.parseInt(process.env.TETRA_SURFACE_VIEWPORT_HEIGHT || "600", 10);
if (!endpoint || !pageURL || !Number.isInteger(timeoutMS) || timeoutMS < 100 || timeoutMS > 60000 || (scenario && scenario !== "studio-ime" && scenario !== "studio-ime-profile" && scenario !== "studio-text-scale" && scenario !== "studio-keyboard" && scenario !== "studio-workspace" && scenario !== "studio-webgpu-controlled" && scenario !== "studio-webgpu-real" && scenario !== "real-webgpu-presentation")) {
  console.error("usage: node chromium_wait_result.mjs PAGE_WEBSOCKET_URL TIMEOUT_MS SCENARIO PAGE_URL");
  process.exit(2);
}

const socket = new WebSocket(endpoint);
const pending = new Map();
let nextID = 1;
socket.onmessage = event => {
  const message = JSON.parse(String(event.data));
  if (!message.id || !pending.has(message.id)) return;
  const waiter = pending.get(message.id);
  pending.delete(message.id);
  if (message.error) waiter.reject(new Error(message.error.message || "CDP command failed"));
  else waiter.resolve(message.result || {});
};

await new Promise((resolve, reject) => {
  let settled = false;
  const finish = (callback, value) => {
    if (settled) return;
    settled = true;
    clearTimeout(timer);
    callback(value);
  };
  const timer = setTimeout(() => {
    try { socket.close(); } catch {}
    finish(reject, new Error("CDP WebSocket connection timed out"));
  }, timeoutMS);
  socket.onopen = () => finish(resolve);
  socket.onerror = () => finish(reject, new Error("CDP WebSocket connection failed"));
  socket.onclose = () => finish(reject, new Error("CDP WebSocket connection closed"));
});

function rejectPending(error) {
  const waiters = Array.from(pending.values());
  pending.clear();
  for (const waiter of waiters) waiter.reject(error);
}

socket.onerror = () => rejectPending(new Error("CDP WebSocket connection failed"));
socket.onclose = () => rejectPending(new Error("CDP WebSocket connection closed"));

function command(method, params = {}) {
  const id = nextID++;
  return new Promise((resolve, reject) => {
    const timer = setTimeout(() => {
      if (!pending.delete(id)) return;
      try { socket.close(); } catch {}
      reject(new Error(`CDP command timed out: ${method}`));
    }, timeoutMS);
    const waiter = {
      resolve: value => {
        clearTimeout(timer);
        resolve(value);
      },
      reject: error => {
        clearTimeout(timer);
        reject(error);
      },
    };
    pending.set(id, waiter);
    try {
      socket.send(JSON.stringify({ id, method, params }));
    } catch (error) {
      pending.delete(id);
      waiter.reject(error);
    }
  });
}

if (!Number.isInteger(viewportWidth) || viewportWidth < 320 || viewportWidth > 8192 ||
    !Number.isInteger(viewportHeight) || viewportHeight < 240 || viewportHeight > 8192) {
  console.error("invalid Surface screenshot viewport");
  process.exit(2);
}
await command("Emulation.setDeviceMetricsOverride", {
  width: viewportWidth,
  height: viewportHeight,
  deviceScaleFactor: 1,
  mobile: false,
});
await command("Page.navigate", { url: pageURL });

const deadline = Date.now() + timeoutMS;
let marker = "";
while (Date.now() < deadline) {
  const response = await command("Runtime.evaluate", {
    expression: "document.getElementById('result')?.textContent || ''",
    returnByValue: true,
  });
  marker = String(response.result && response.result.value || "").trim();
  if (marker.startsWith("exit:") || marker.startsWith("error:")) break;
  await new Promise(resolve => setTimeout(resolve, 25));
}
if (!marker.startsWith("exit:") && !marker.startsWith("error:")) {
  console.error(`browser result timeout; last marker=${JSON.stringify(marker)}`);
  process.exit(1);
}
if (scenario === "real-webgpu-presentation" && marker.startsWith("exit:")) {
  const captured = await command("Page.captureScreenshot", {
    format: "png",
    fromSurface: true,
    captureBeyondViewport: false,
  });
  if (!screenshotPath || !captured.data) {
    socket.close();
    console.error("real WebGPU presentation screenshot capture returned no data/path");
    process.exit(1);
  }
  writeFileSync(screenshotPath, Buffer.from(captured.data, "base64"));
  socket.close();
  process.stdout.write(`${marker}\n`);
  process.exit(0);
}
if (!scenario || !marker.startsWith("exit:")) {
  socket.close();
  process.stdout.write(`${marker}\n`);
  process.exit(0);
}
const resized = await command("Runtime.evaluate", {
  expression: `(async () => {
    const evidence = globalThis.__tetraBrowserEvidence;
    const canvas = document.querySelector('canvas[data-tetra-surface-window]');
    if (!evidence || !canvas) throw new Error('production Surface canvas/evidence sink is missing before resize: evidence=' +
      JSON.stringify(evidence || null) + ' canvases=' + document.querySelectorAll('canvas').length +
      ' body=' + String(document.body && document.body.innerHTML || '').slice(0, 320));
    const beforePresents = evidence.presents | 0;
    globalThis.dispatchEvent(new Event('resize'));
    for (let i = 0; i < 8 && ((canvas.width | 0) !== (globalThis.innerWidth | 0) ||
        (canvas.height | 0) !== (globalThis.innerHeight | 0) || (evidence.presents | 0) <= beforePresents); i++) {
      await Promise.resolve();
      await new Promise(resolve => requestAnimationFrame(resolve));
    }
    return { width: canvas.width | 0, height: canvas.height | 0,
      viewport_width: globalThis.innerWidth | 0, viewport_height: globalThis.innerHeight | 0,
      presents: evidence.presents | 0 };
  })()`,
  awaitPromise: true,
  returnByValue: true,
});
if (resized.exceptionDetails || !resized.result || !resized.result.value ||
    resized.result.value.width !== resized.result.value.viewport_width ||
    resized.result.value.height !== resized.result.value.viewport_height) {
  socket.close();
  console.error(`browser Surface resize did not reach canvas: ${JSON.stringify(resized.exceptionDetails || resized)}`);
  process.exit(1);
}
const before = await command("Runtime.evaluate", {
  expression: `(async () => {
    const evidence = globalThis.__tetraBrowserEvidence;
    const canvas = document.querySelector('canvas[data-tetra-surface-window]');
    if (!evidence || !canvas) throw new Error('production Surface canvas/evidence sink is missing: evidence=' + JSON.stringify(evidence || null) +
      ' canvases=' + document.querySelectorAll('canvas').length + ' body=' + String(document.body && document.body.textContent || '').slice(0, 160));
    const checksum = () => {
      const pixels = canvas.getContext('2d').getImageData(0, 0, canvas.width, canvas.height).data;
      let hash = 2166136261 >>> 0;
      for (let i = 0; i < pixels.length; i++) { hash ^= pixels[i]; hash = Math.imul(hash, 16777619) >>> 0; }
      return hash >>> 0;
    };
    await new Promise(resolve => requestAnimationFrame(resolve));
    const editor = document.querySelector('[data-tetra-key="7:1"]');
    return { width: canvas.width | 0, height: canvas.height | 0,
      before_checksum: checksum(), before_presents: evidence.presents | 0,
      before_editor_height: Number.parseFloat(editor && editor.style.height || '0') };
  })()`,
  awaitPromise: true,
  returnByValue: true,
});
if (before.exceptionDetails || !before.result || !before.result.value) {
  socket.close();
  console.error(`browser scenario setup failed: ${JSON.stringify(before.exceptionDetails || before)}`);
  process.exit(1);
}
if (scenario === "studio-webgpu-controlled") {
  await command("Emulation.setCPUThrottlingRate", { rate: 4 });
}
const profileEnabled = scenario === "studio-ime-profile";
if (profileEnabled) {
  await command("Profiler.enable");
  await command("Profiler.setSamplingInterval", { interval: 100 });
  await command("Profiler.start");
}
const interactionExpression = scenario === "studio-webgpu-real" ? `(async () => {
    const evidence = globalThis.__tetraBrowserEvidence;
    const real = globalThis.__tetraRealWebGPU;
    const canvas = document.querySelector('canvas[data-tetra-surface-window]');
    if (!evidence || !real || !canvas) throw new Error('real WebGPU Surface harness is missing');
    const waitForPresent = async beforePresents => {
      for (let i = 0; i < 40 && (evidence.presents | 0) <= beforePresents; i++) {
        await Promise.resolve();
        await new Promise(resolve => requestAnimationFrame(resolve));
      }
      if ((evidence.presents | 0) <= beforePresents) throw new Error('real WebGPU interaction produced no Surface present');
    };
    const sendKeyFrame = async (key, code, keyCode, modifiers = {}) => {
      const beforePresents = evidence.presents | 0;
      canvas.focus();
      const event = new KeyboardEvent('keydown', { key, code, shiftKey: !!modifiers.shiftKey,
        ctrlKey: !!modifiers.ctrlKey, metaKey: !!modifiers.metaKey, bubbles: true });
      Object.defineProperty(event, 'keyCode', { get: () => keyCode });
      canvas.dispatchEvent(event);
      await waitForPresent(beforePresents);
    };
    await sendKeyFrame('p', 'KeyP', 80, { metaKey: true });
    for (let frame = 0; frame < 120 && !real.deviceRequested; frame++) {
      await new Promise(resolve => requestAnimationFrame(resolve));
    }
    if (!real.deviceRequested) throw new Error('production policy never requested the real WebGPU device');
    let stableFrames = 0;
    let stablePresents = evidence.presents | 0;
    for (let frame = 0; frame < 120 && stableFrames < 8; frame++) {
      await new Promise(resolve => requestAnimationFrame(resolve));
      const currentPresents = evidence.presents | 0;
      if (currentPresents === stablePresents) stableFrames++;
      else { stablePresents = currentPresents; stableFrames = 0; }
    }
    if (stableFrames < 8) throw new Error('canonical CPU reference did not settle before WebGPU readiness');
    const cpuReferenceBeforeReady = !real.states.includes('ready');
    if (!cpuReferenceBeforeReady) throw new Error('real WebGPU device became ready before the settled CPU reference');
    const cpu = new Uint8Array(canvas.getContext('2d').getImageData(0, 0, canvas.width, canvas.height).data);
    const referenceFocus = String(canvas.getAttribute('aria-activedescendant') || '');
    const referenceCPUDisplay = canvas.style.display;
    if (typeof real.releaseDevice !== 'function') throw new Error('real WebGPU device release gate was not installed');
    real.releaseDevice();
    for (let frame = 0; frame < 180 && !real.states.includes('ready'); frame++) {
      await new Promise(resolve => requestAnimationFrame(resolve));
    }
    if (!real.states.includes('ready')) throw new Error('real WebGPU device never became ready: ' + JSON.stringify(real));
    const cpuBeforeFinal = real.cpuPresents | 0;
    await sendKeyFrame('T', 'KeyT', 84, { ctrlKey: true, shiftKey: true });
    await sendKeyFrame('T', 'KeyT', 84, { ctrlKey: true, shiftKey: true });
    const focusRestored = String(canvas.getAttribute('aria-activedescendant') || '') === referenceFocus;
    const productSubmissions = real.submissions | 0;
    if (!real.readbackPromise) throw new Error('production WebGPU frame produced no swapchain readback');
    const readback = await real.readbackPromise;
    if (!readback || !readback.pixels) throw new Error('real WebGPU swapchain readback failed: ' + JSON.stringify(real.diagnostics));
    if ((readback.width | 0) !== (canvas.width | 0) || (readback.height | 0) !== (canvas.height | 0))
      throw new Error('real WebGPU readback dimensions differ from canonical CPU frame');
    const raw = readback.pixels;
    let differenceCount = 0, cpuHash = 2166136261 >>> 0, gpuHash = 2166136261 >>> 0;
    const firstDifferences = [];
    for (let pixel = 0; pixel < cpu.length / 4; pixel++) {
      const at = pixel * 4;
      const red = readback.format === 'bgra8unorm' ? raw[at + 2] : raw[at];
      const green = raw[at + 1];
      const blue = readback.format === 'bgra8unorm' ? raw[at] : raw[at + 2];
      const alpha = raw[at + 3];
      const gpu = [red, green, blue, alpha];
      for (let channel = 0; channel < 4; channel++) {
        const cpuValue = cpu[at + channel], gpuValue = gpu[channel];
        if (cpuValue !== gpuValue) {
          differenceCount++;
          if (firstDifferences.length < 64) firstDifferences.push({ x: pixel % readback.width,
            y: Math.floor(pixel / readback.width), channel, cpu: cpuValue, gpu: gpuValue,
            cpu_pixel: Array.from(cpu.subarray(at, at + 4)), gpu_pixel: gpu });
        }
        cpuHash ^= cpuValue; cpuHash = Math.imul(cpuHash, 16777619) >>> 0;
        gpuHash ^= gpuValue; gpuHash = Math.imul(gpuHash, 16777619) >>> 0;
      }
    }
    const cpuFinalDelta = (real.cpuPresents | 0) - cpuBeforeFinal;
    const diagnosticsBeforeLoss = real.diagnostics.slice();
    const gpuCanvas = document.querySelector('canvas[data-tetra-surface-webgpu]');
    if (!real.device || typeof real.device.destroy !== 'function') throw new Error('real WebGPU device cannot be destroyed');
    real.device.destroy();
    for (let frame = 0; frame < 180 && !real.states.includes('device-lost'); frame++) {
      await new Promise(resolve => requestAnimationFrame(resolve));
    }
    const deviceLossObserved = real.states.includes('device-lost');
    const cpuCanvasRestored = canvas.style.display === referenceCPUDisplay && (!gpuCanvas || gpuCanvas.style.display === 'none');
    const cpuBeforeLossFrame = real.cpuPresents | 0;
    await sendKeyFrame('T', 'KeyT', 84, { ctrlKey: true, shiftKey: true });
    const cpuLossDelta = (real.cpuPresents | 0) - cpuBeforeLossFrame;
    return { after_presents: evidence.presents | 0, width: canvas.width | 0, height: canvas.height | 0,
      byte_count: cpu.length | 0, difference_count: differenceCount | 0, first_differences: firstDifferences,
      cpu_hash: cpuHash >>> 0,
      gpu_hash: gpuHash >>> 0, gpu_format: String(readback.format || ''), cpu_reference_before_ready: cpuReferenceBeforeReady,
      focus_restored: focusRestored, cpu_final_delta: cpuFinalDelta,
      device_loss_observed: deviceLossObserved, cpu_canvas_restored: cpuCanvasRestored, cpu_loss_delta: cpuLossDelta,
      gpu_submissions: productSubmissions, gpu_states: real.states, gpu_diagnostics: diagnosticsBeforeLoss,
      frame_metrics: evidence.frameMetrics, profiles: evidence.profiles };
  })()` : scenario === "studio-webgpu-controlled" ? `(async () => {
    const evidence = globalThis.__tetraBrowserEvidence;
    const controlled = globalThis.__tetraControlledWebGPU;
    const canvas = document.querySelector('canvas[data-tetra-surface-window]');
    if (!evidence || !controlled || !canvas) throw new Error('controlled WebGPU Surface harness is missing');
    const waitForPresent = async beforePresents => {
      for (let i = 0; i < 16 && (evidence.presents | 0) <= beforePresents; i++) {
        await Promise.resolve();
        await new Promise(resolve => requestAnimationFrame(resolve));
      }
      if ((evidence.presents | 0) <= beforePresents) throw new Error('controlled WebGPU interaction produced no Surface present');
    };
    const sendKey = (key, code, keyCode, modifiers = {}) => {
      const event = new KeyboardEvent('keydown', { key, code, shiftKey: !!modifiers.shiftKey,
        ctrlKey: !!modifiers.ctrlKey, metaKey: !!modifiers.metaKey, bubbles: true });
      Object.defineProperty(event, 'keyCode', { get: () => keyCode });
      canvas.dispatchEvent(event);
    };
    const sendKeyFrame = async (key, code, keyCode, modifiers = {}) => {
      const beforePresents = evidence.presents | 0;
      canvas.focus();
      sendKey(key, code, keyCode, modifiers);
      await waitForPresent(beforePresents);
    };
    await sendKeyFrame('p', 'KeyP', 80, { metaKey: true });
    for (let frame = 0; frame < 40 && !controlled.states.includes('ready'); frame++) {
      await Promise.resolve();
      await new Promise(resolve => requestAnimationFrame(resolve));
    }
    let stableFrames = 0;
    let stablePresents = evidence.presents | 0;
    for (let frame = 0; frame < 24 && stableFrames < 3; frame++) {
      await new Promise(resolve => requestAnimationFrame(resolve));
      const currentPresents = evidence.presents | 0;
      if (currentPresents === stablePresents) stableFrames++;
      else { stablePresents = currentPresents; stableFrames = 0; }
    }
    const gpuBefore = controlled.submissions | 0;
    const cpuBefore = controlled.cpuPresents | 0;
    const presentsBefore = evidence.presents | 0;
    if (controlled.states.includes('ready')) await sendKeyFrame('Tab', 'Tab', 9);
    return {
      after_presents: evidence.presents | 0,
      gpu_final_submissions: controlled.submissions | 0,
      gpu_final_draws: controlled.draws | 0,
      gpu_final_vertices: controlled.lastVertexCount | 0,
      gpu_final_delta: (controlled.submissions | 0) - gpuBefore,
      cpu_final_delta: (controlled.cpuPresents | 0) - cpuBefore,
      present_final_delta: (evidence.presents | 0) - presentsBefore,
      gpu_states: controlled.states,
      gpu_diagnostics: controlled.diagnostics,
      shader_has_glyph: controlled.shaderCode.includes('glyph_mask_words'),
      shader_has_shadow: controlled.shaderCode.includes('shadow_mask('),
      frame_metrics: evidence.frameMetrics,
      profiles: evidence.profiles
    };
  })()` : scenario === "studio-text-scale" ? `(async () => {
    const evidence = globalThis.__tetraBrowserEvidence;
    const canvas = document.querySelector('canvas[data-tetra-surface-window]');
    if (!evidence || !canvas) throw new Error('production Surface canvas/evidence sink is missing');
    const beforePresents = ${before.result.value.before_presents | 0};
    canvas.focus();
    const event = new KeyboardEvent('keydown', { key: 'T', code: 'KeyT', ctrlKey: true, shiftKey: true, bubbles: true });
    Object.defineProperty(event, 'keyCode', { get: () => 84 });
    canvas.dispatchEvent(event);
    for (let i = 0; i < 8 && (evidence.presents | 0) <= beforePresents; i++) {
      await Promise.resolve();
      await new Promise(resolve => requestAnimationFrame(resolve));
    }
    const editor = document.querySelector('[data-tetra-key="7:1"]');
    return { after_presents: evidence.presents | 0,
      after_editor_height: Number.parseFloat(editor && editor.style.height || '0'),
      frame_metrics: evidence.frameMetrics, profiles: evidence.profiles };
  })()` : scenario === "studio-workspace" ? `(async () => {
    const evidence = globalThis.__tetraBrowserEvidence;
    const canvas = document.querySelector('canvas[data-tetra-surface-window]');
    if (!evidence || !canvas) throw new Error('production Surface canvas/evidence sink is missing');
    const checksum = () => {
      const pixels = canvas.getContext('2d').getImageData(0, 0, canvas.width, canvas.height).data;
      let hash = 2166136261 >>> 0;
      for (let i = 0; i < pixels.length; i++) { hash ^= pixels[i]; hash = Math.imul(hash, 16777619) >>> 0; }
      return hash >>> 0;
    };
    const nodeText = key => {
      const node = document.querySelector('[data-tetra-key="' + key + '"]');
      return node ? ['aria-label', 'aria-description', 'aria-valuetext']
        .map(name => String(node.getAttribute(name) || '')).join('\\n') : '';
    };
    const waitFor = async (beforePresents, predicate) => {
      for (let i = 0; i < 60; i++) {
        await Promise.resolve();
        await new Promise(resolve => requestAnimationFrame(resolve));
        if ((evidence.presents | 0) > beforePresents && predicate()) return;
      }
      throw new Error('Studio workspace interaction did not reach its canonical presented state: ' +
        JSON.stringify({ presents: evidence.presents | 0,
          application_steps: (evidence.applicationSteps || []).slice(-5), frame_metrics: (evidence.frameMetrics || []).length,
          diagnostics: evidence.diagnostics || [], profiles: (evidence.profiles || []).slice(-2), checksum: checksum(),
          tree: (() => { const value = document.querySelector('[data-tetra-key="5:1"]');
            return value ? { left: value.style.left, top: value.style.top, width: value.style.width,
              height: value.style.height } : null; })() }));
    };
    const sendKeyFrame = async (key, code, keyCode, modifiers = {}, predicate = () => true) => {
      const beforePresents = evidence.presents | 0;
      canvas.focus();
      const event = new KeyboardEvent('keydown', { key, code, shiftKey: !!modifiers.shiftKey,
        ctrlKey: !!modifiers.ctrlKey, metaKey: !!modifiers.metaKey, bubbles: true });
      Object.defineProperty(event, 'keyCode', { get: () => keyCode });
      canvas.dispatchEvent(event);
      await waitFor(beforePresents, predicate);
    };
    await sendKeyFrame('2', 'Digit2', 50, { ctrlKey: true }, () => nodeText('7:1').includes('DASHBOARD'));
    const dashboardText = nodeText('7:1');
    const dashboardChecksum = checksum();
    await sendKeyFrame('3', 'Digit3', 51, { ctrlKey: true }, () => nodeText('7:1').includes('SETTINGS'));
    const settingsText = nodeText('7:1');
    const settingsChecksum = checksum();
    await sendKeyFrame('Y', 'KeyY', 89, { ctrlKey: true, shiftKey: true });
    await sendKeyFrame('G', 'KeyG', 71, { ctrlKey: true, shiftKey: true });
    const themedSettingsChecksum = checksum();
    await sendKeyFrame('PageDown', 'PageDown', 34, { ctrlKey: true }, () => nodeText('8:1').includes('DIAGNOSTICS 5-8 / 16'));
    const diagnosticsText = nodeText('8:1');
    await sendKeyFrame('1', 'Digit1', 49, { ctrlKey: true }, () => nodeText('7:1').includes('module studio.main'));
    const editorText = nodeText('7:1');
    const tree = document.querySelector('[data-tetra-key="5:1"]');
    if (!tree) throw new Error('canonical Studio workspace tree is missing');
    const treeBeforeWidth = Number.parseFloat(tree.style.width || '0');
    const treeLeft = Number.parseFloat(tree.style.left || '0');
    const treeTop = Number.parseFloat(tree.style.top || '0');
    const treeHeight = Number.parseFloat(tree.style.height || '0');
    const canvasRect = canvas.getBoundingClientRect();
    const pointerY = canvasRect.top + treeTop + treeHeight / 2;
    const pointerStartX = canvasRect.left + treeLeft + treeBeforeWidth - 1;
    const pointerEndX = canvasRect.left + treeLeft + 300;
    const beforeResizePresents = evidence.presents | 0;
    canvas.dispatchEvent(new PointerEvent('pointerdown', { pointerId: 7, pointerType: 'mouse', button: 0, buttons: 1,
      clientX: pointerStartX, clientY: pointerY, bubbles: true }));
    canvas.dispatchEvent(new PointerEvent('pointermove', { pointerId: 7, pointerType: 'mouse', button: 0, buttons: 1,
      clientX: pointerEndX, clientY: pointerY, bubbles: true }));
    canvas.dispatchEvent(new PointerEvent('pointerup', { pointerId: 7, pointerType: 'mouse', button: 0, buttons: 0,
      clientX: pointerEndX, clientY: pointerY, bubbles: true }));
    await waitFor(beforeResizePresents, () => {
      const currentTree = document.querySelector('[data-tetra-key="5:1"]');
      return Number.parseFloat(currentTree && currentTree.style.width || '0') === 300;
    });
    const resizedTree = document.querySelector('[data-tetra-key="5:1"]');
    return { after_presents: evidence.presents | 0, dashboard_text: dashboardText,
      settings_text: settingsText, diagnostics_text: diagnosticsText, editor_text: editorText,
      dashboard_checksum: dashboardChecksum, settings_checksum: settingsChecksum,
      themed_settings_checksum: themedSettingsChecksum, tree_before_width: treeBeforeWidth,
      tree_after_width: Number.parseFloat(resizedTree && resizedTree.style.width || '0'), frame_metrics: evidence.frameMetrics,
      profiles: evidence.profiles };
  })()` : scenario === "studio-keyboard" ? `(async () => {
    const evidence = globalThis.__tetraBrowserEvidence;
    const canvas = document.querySelector('canvas[data-tetra-surface-window]');
    if (!evidence || !canvas) throw new Error('production Surface canvas/evidence sink is missing');
    const beforePresents = ${before.result.value.before_presents | 0};
    const sendKey = (key, code, keyCode, modifiers = {}) => {
      const event = new KeyboardEvent('keydown', { key, code, shiftKey: !!modifiers.shiftKey,
        ctrlKey: !!modifiers.ctrlKey, metaKey: !!modifiers.metaKey, bubbles: true });
      Object.defineProperty(event, 'keyCode', { get: () => keyCode });
      canvas.dispatchEvent(event);
    };
    const checksum = () => {
      const pixels = canvas.getContext('2d').getImageData(0, 0, canvas.width, canvas.height).data;
      let hash = 2166136261 >>> 0;
      for (let i = 0; i < pixels.length; i++) { hash ^= pixels[i]; hash = Math.imul(hash, 16777619) >>> 0; }
      return hash >>> 0;
    };
    canvas.focus();
    sendKey('a', 'KeyA', 65, { ctrlKey: true });
    canvas.dispatchEvent(new CompositionEvent('compositionstart', { data: '', bubbles: true }));
    canvas.dispatchEvent(new CompositionEvent('compositionupdate', { data: 'Привіт, Surface 👋', bubbles: true }));
    canvas.dispatchEvent(new CompositionEvent('compositionend', { data: 'Привіт, Surface 👋', bubbles: true }));
    sendKey('Home', 'Home', 36);
    sendKey('ArrowLeft', 'ArrowLeft', 37);
    sendKey('ArrowRight', 'ArrowRight', 39, { shiftKey: true });
    sendKey('Backspace', 'Backspace', 8);
    sendKey('End', 'End', 35);
    sendKey('Enter', 'Enter', 13);
    sendKey('z', 'KeyZ', 90, { ctrlKey: true });
    sendKey('Z', 'KeyZ', 90, { ctrlKey: true, shiftKey: true });
    sendKey('p', 'KeyP', 80, { metaKey: true });
    sendKey('a', 'KeyA', 65, { ctrlKey: true });
    sendKey('Home', 'Home', 36);
    sendKey('Delete', 'Delete', 46);
    for (let i = 0; i < 8 && (evidence.presents | 0) <= beforePresents; i++) {
      await Promise.resolve();
      await new Promise(resolve => requestAnimationFrame(resolve));
    }
    const editor = document.querySelector('[data-tetra-key="7:1"]');
    const editorText = editor ? ['aria-label', 'aria-description', 'aria-valuetext']
      .map(name => String(editor.getAttribute(name) || '')).join('\\n') : '';
    const editorID = String(editor && editor.id || '');
    const activeDescendant = String(canvas.getAttribute('aria-activedescendant') || '');
    const closeStartPresents = evidence.presents | 0;
    const closeStartProfiles = evidence.profiles.length;
    let sawClosedBaseline = false;
    let sawClosingAnimation = false;
    sendKey('p', 'KeyP', 80, { metaKey: true });
    for (let i = 0; i < 120; i++) {
      await Promise.resolve();
      await new Promise(resolve => requestAnimationFrame(resolve));
      const lastProfile = evidence.profiles[evidence.profiles.length - 1];
      const palettePanel = document.querySelector('[data-tetra-key="14:1"]');
      if (palettePanel) {
        sawClosedBaseline = false;
        sawClosingAnimation = false;
      } else if (evidence.profiles.length > closeStartProfiles && Array.isArray(lastProfile)) {
        const animationCount = lastProfile[31] | 0;
        if (!sawClosingAnimation && animationCount === 0) sawClosedBaseline = true;
        if (sawClosedBaseline && animationCount > 0) sawClosingAnimation = true;
        if (sawClosingAnimation && animationCount === 0 &&
            (evidence.presents | 0) > closeStartPresents) break;
      }
    }
    await new Promise(resolve => requestAnimationFrame(resolve));
    await new Promise(resolve => requestAnimationFrame(resolve));
    const focusStartPresents = evidence.presents | 0;
    const beforeTabPresents = evidence.presents | 0;
    sendKey('Tab', 'Tab', 9);
    for (let i = 0; i < 32; i++) {
      await Promise.resolve();
      await new Promise(resolve => requestAnimationFrame(resolve));
      if (String(canvas.getAttribute('aria-activedescendant') || '').endsWith('-10-1') &&
          (evidence.presents | 0) > beforeTabPresents) break;
    }
    const tabSettleStart = performance.now();
    while (performance.now() - tabSettleStart < 200) {
      await new Promise(resolve => requestAnimationFrame(resolve));
    }
    const afterTabDescendant = String(canvas.getAttribute('aria-activedescendant') || '');
    const afterTabChecksum = checksum();
    const beforeShiftTabPresents = evidence.presents | 0;
    sendKey('Tab', 'Tab', 9, { shiftKey: true });
    for (let i = 0; i < 32; i++) {
      await Promise.resolve();
      await new Promise(resolve => requestAnimationFrame(resolve));
      if (String(canvas.getAttribute('aria-activedescendant') || '') === editorID &&
          (evidence.presents | 0) > beforeShiftTabPresents) break;
    }
    const shiftTabSettleStart = performance.now();
    while (performance.now() - shiftTabSettleStart < 200) {
      await new Promise(resolve => requestAnimationFrame(resolve));
    }
    return { after_presents: evidence.presents | 0,
      editor_text: editorText, editor_id: editorID, active_descendant: activeDescendant,
      after_tab_descendant: afterTabDescendant,
      after_shift_tab_descendant: String(canvas.getAttribute('aria-activedescendant') || ''),
      after_tab_checksum: afterTabChecksum, after_shift_tab_checksum: checksum(),
      palette_after_shift_tab: !!document.querySelector('[data-tetra-key="14:1"]'),
      focus_presents: (evidence.presents | 0) - focusStartPresents,
      canvas_role: String(canvas.getAttribute('role') || ''), canvas_tab_index: canvas.tabIndex | 0,
      frame_metrics: evidence.frameMetrics, profiles: evidence.profiles };
  })()` : `(async () => {
    const evidence = globalThis.__tetraBrowserEvidence;
    const canvas = document.querySelector('canvas[data-tetra-surface-window]');
    if (!evidence || !canvas) throw new Error('production Surface canvas/evidence sink is missing');
    const beforePresents = ${before.result.value.before_presents | 0};
    canvas.focus();
    canvas.dispatchEvent(new CompositionEvent('compositionstart', { data: '', bubbles: true }));
    canvas.dispatchEvent(new CompositionEvent('compositionupdate', { data: 'Привіт, Surface 👋', bubbles: true }));
    canvas.dispatchEvent(new CompositionEvent('compositionend', { data: 'Привіт, Surface 👋', bubbles: true }));
    for (let i = 0; i < 8 && (evidence.presents | 0) <= beforePresents; i++) {
      await Promise.resolve();
      await new Promise(resolve => requestAnimationFrame(resolve));
    }
    const editor = document.querySelector('[data-tetra-key="7:1"]');
    return { after_presents: evidence.presents | 0,
      after_editor_height: Number.parseFloat(editor && editor.style.height || '0'),
      frame_metrics: evidence.frameMetrics, profiles: evidence.profiles };
  })()`;
const evaluated = await command("Runtime.evaluate", {
  expression: interactionExpression,
  awaitPromise: true,
  returnByValue: true,
});
if (evaluated.exceptionDetails || !evaluated.result || !evaluated.result.value) {
  socket.close();
  console.error(`browser scenario evaluation failed: ${JSON.stringify(evaluated.exceptionDetails || evaluated)}`);
  process.exit(1);
}
const stopped = profileEnabled ? await command("Profiler.stop") : { profile: { nodes: [], samples: [] } };
const after = await command("Runtime.evaluate", {
  expression: `(() => {
    const canvas = document.querySelector('canvas[data-tetra-surface-window]');
    if (!canvas) throw new Error('production Surface canvas is missing');
    const pixels = canvas.getContext('2d').getImageData(0, 0, canvas.width, canvas.height).data;
    let hash = 2166136261 >>> 0;
    for (let i = 0; i < pixels.length; i++) { hash ^= pixels[i]; hash = Math.imul(hash, 16777619) >>> 0; }
    return hash >>> 0;
  })()`,
  returnByValue: true,
});
if (screenshotPath) {
  const captured = await command("Page.captureScreenshot", {
    format: "png",
    fromSurface: true,
    captureBeyondViewport: false,
  });
  if (!captured.data) {
    socket.close();
    console.error("browser screenshot capture returned no data");
    process.exit(1);
  }
  writeFileSync(screenshotPath, Buffer.from(captured.data, "base64"));
}
socket.close();
if (after.exceptionDetails || !after.result) {
  console.error(`browser scenario post-state failed: ${JSON.stringify(after.exceptionDetails || after)}`);
  process.exit(1);
}
process.stdout.write(`${JSON.stringify({ marker, scenario: {
  ...before.result.value,
  ...evaluated.result.value,
  after_checksum: after.result.value,
  cpu_profile: stopped.profile,
} })}\n`);
