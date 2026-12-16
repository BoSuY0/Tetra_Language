const webSurfaceStatus = Object.freeze({
  ok: 0, retry: 1, closed: 2, invalid: -1, limit: -2, unavailable: -3, deviceError: -4,
});
const webSurfaceOps = new Map([
  [1, 4], [2, 2], [3, 2], [4, 3], [5, 2], [6, 3], [7, 2], [8, 2], [9, 9],
  [10, 3], [11, 3], [12, 3],
  [16, 3], [17, 5], [18, 8], [19, 5], [20, 4], [21, 4], [22, 2], [23, 2],
  [24, 9], [25, 4], [26, 3], [27, 2], [28, 2], [30, 2],
  [32, 4], [33, 4], [34, 4], [35, 2], [36, 6], [37, 5], [38, 3], [39, 8],
  [40, 4],
]);
const webSurfaceNames = ["", "WebGPU", "WebGL2", "Canvas2D"];
const webSurfaceUTF8 = new TextEncoder();
const webSurfaceDecode = new TextDecoder("utf-8", { fatal: true, ignoreBOM: true });
const webSurfaceEventBytes = 256 * 1024;
const webSurfaceIMEBytes = 4000;
const webSurfaceGraphemes = typeof Intl.Segmenter === "function" ?
  new Intl.Segmenter(undefined, { granularity: "grapheme" }) : null;
const webSurfaceButtonCodes = [272, 274, 273, 275, 276];
const webSurfaceShortcutScans = new Map([
  ["KeyA", 30], ["KeyC", 46], ["KeyV", 47], ["KeyX", 45], ["KeyQ", 16],
  ["KeyZ", 44], ["KeyY", 21],
]);
const webSurfaceInfoWords = 16;
const webSurfaceTelemetryWords = 19;
const webSurfaceCursors = [
  "default", "text", "pointer", "crosshair", "move", "ew-resize", "ns-resize", "wait", "none",
];

export function readTetraWGSL(module) {
  const sections = WebAssembly.Module.customSections(module, "tetra.wgsl.v1");
  if (!sections.length) return [];
  webSurfaceCheck(sections.length === 1 && sections[0].byteLength <= 16 << 20, "WGSL bundle size");
  const shaders = JSON.parse(webSurfaceDecode.decode(sections[0]));
  webSurfaceCheck(Array.isArray(shaders) && shaders.every(s => s &&
    typeof s.Name === "string" && typeof s.Source === "string" &&
    webShaderStages.includes(s.Stage)), "invalid WGSL bundle");
  webSurfaceCheck(new Set(shaders.map(s => s.Name)).size === shaders.length,
    "duplicate WGSL entry");
  return shaders;
}

function webSurfaceWriteWords(bytes, words) {
  const view = new DataView(bytes.buffer, bytes.byteOffset, bytes.length);
  for (const [index, value] of words.entries()) view.setInt32(index * 4, value, true);
}

function webSurfaceU64(value) {
  const bits = BigInt(value);
  return [Number(bits & 0xffffffffn), Number(bits >> 32n)];
}

function webSurfaceNow() {
  return BigInt(Math.round(performance.now() * 1e6));
}

function webSurfaceMods(e) {
  return Number(e.shiftKey) | Number(e.ctrlKey) << 1 | Number(e.altKey) << 2 |
    Number(e.metaKey) << 3;
}

const webSurfaceKeySyms = new Map([
  ["Backspace", 0xff08], ["Tab", 0xff09], ["Enter", 0xff0d], ["Escape", 0xff1b],
  ["Home", 0xff50], ["ArrowLeft", 0xff51], ["ArrowUp", 0xff52], ["ArrowRight", 0xff53],
  ["ArrowDown", 0xff54], ["PageUp", 0xff55], ["PageDown", 0xff56], ["End", 0xff57],
  ["Insert", 0xff63], ["Delete", 0xffff], ["ContextMenu", 0xff67],
]);

function webSurfaceKey(window, event, pressed, editable) {
  const key = event.key || "", text = [...key].length === 1;
  if (editable && (event.isComposing || window.composing)) return;
  if (pressed && event.cancelable) {
    const shortcut = event.ctrlKey || event.metaKey;
    // Standalone surfaces own focus navigation. Embedded canvases must allow Tab out.
    const tab = key === "Tab" && window.standalone && !shortcut && !event.altKey;
    const editing = editable && (key === "Backspace" || key === "Delete" ||
      key === "Enter" || shortcut && ["KeyA", "KeyZ", "KeyY"].includes(event.code));
    const motion = (editable || window.standalone) && !event.altKey &&
      (key.startsWith("Arrow") || ["Home", "End", "PageUp", "PageDown"].includes(key));
    if (tab || editing || motion || (key === " " && !editable && window.standalone)) {
      event.preventDefault();
    }
  }
  const code = text ? key.codePointAt(0) : webSurfaceKeySyms.get(key) || 0;
  const sym = text && code > 255 ? code | 0x01000000 : code;
  const scan = webSurfaceShortcutScans.get(event.code) || 0;
  window.event(7, [scan, sym, pressed ? event.repeat ? 2 : 1 : 0, webSurfaceMods(event)],
    event.code || "");
  if (pressed && text && !editable && !event.isComposing &&
      (!(event.ctrlKey || event.metaKey) || event.getModifierState?.("AltGraph"))) {
    window.event(8, [], key);
  }
}

function webSurfaceEdit(window, words, bytes) {
  const [, , enabled, cursor, anchor, x, y, width, height] = words;
  webSurfaceCheck(bytes.length <= webSurfaceIMEBytes && !bytes.includes(0) &&
    cursor >= 0 && cursor <= bytes.length && anchor >= 0 && anchor <= bytes.length &&
    width >= 0 && height >= 0, "text input descriptor");
  const value = webSurfaceDecode.decode(bytes);
  const caretText = webSurfaceDecode.decode(bytes.subarray(0, cursor));
  const anchorText = webSurfaceDecode.decode(bytes.subarray(0, anchor));
  const { canvas, input } = window;
  const active = canvas.ownerDocument.activeElement;
  if (!enabled && active === input) canvas.focus({ preventScroll: true });
  const visibilityChanged = input.hidden === !!enabled;
  input.hidden = !enabled;
  if (enabled) {
    const rect = canvas.getBoundingClientRect();
    input.style.left = rect.left + x + "px";
    input.style.top = rect.top + y + height + "px";
    window.edit = { value, caret: caretText.length, anchor: anchorText.length };
    if (!window.composing) {
      const normalized = s => s.replace(/\r\n?/g, "\n");
      const text = normalized(value);
      if (input.value !== text) input.value = text;
      const caret = normalized(caretText).length, mark = normalized(anchorText).length;
      input.setSelectionRange(Math.min(caret, mark), Math.max(caret, mark),
        caret < mark ? "backward" : "forward");
    }
  } else {
    window.composing = false;
    window.edit = null;
    input.value = "";
  }
  if (visibilityChanged) window.semantics?.syncEditor();
  if (enabled && (active === canvas || active === input)) input.focus({ preventScroll: true });
}

function webSurfaceDelete(window, backward) {
  if (!window.edit) return;
  const { value, caret, anchor } = window.edit;
  let start = Math.min(caret, anchor), end = Math.max(caret, anchor);
  if (start === end) {
    const segments = webSurfaceGraphemes?.segment(value);
    if (backward) {
      const previous = segments?.containing(start - 1);
      start = previous?.index ?? start - ([...value.slice(0, start)].at(-1)?.length || 0);
    } else {
      const next = segments?.containing(end);
      end = next ? next.index + next.segment.length : end + ([...value.slice(end)][0]?.length || 0);
    }
  }
  const before = webSurfaceUTF8.encode(value.slice(start, caret)).length;
  const after = webSurfaceUTF8.encode(value.slice(caret, end)).length;
  if (before || after) window.event(10, [before, after]);
}

function webSurfaceInput(window) {
  const { canvas, input } = window, signal = window.listeners.signal;
  const add = (target, name, listener, options) =>
    target.addEventListener(name, listener, { signal, ...options });
  const point = e => {
    const rect = canvas.getBoundingClientRect();
    return [Math.round((e.clientX - rect.left) * 256), Math.round((e.clientY - rect.top) * 256)];
  };
  const pointer = (e, inside, coordinates = point(e)) => {
    if (e.isPrimary === false && e.pointerType === "touch") return;
    window.event(4, [...coordinates, inside, e.buttons]);
  };
  const button = (e, down) => {
    const coordinates = point(e);
    pointer(e, 1, coordinates);
    const code = e.pointerType === "touch" ? 330 : webSurfaceButtonCodes[e.button];
    if (code !== undefined) window.event(5, [code, down, ...coordinates]);
  };
  let captured;
  const cancel = e => {
    if (captured === undefined || captured !== e.pointerId) return;
    captured = undefined;
    window.event(15, []);
  };
  add(canvas, "pointerenter", e => pointer(e, 1));
  add(canvas, "pointermove", e => pointer(e, 1));
  add(canvas, "pointerleave", e => pointer(e, 0));
  add(canvas, "pointerdown", e => {
    if (e.isPrimary === false && e.pointerType === "touch") return;
    if (captured !== undefined && captured !== e.pointerId) return;
    captured = e.pointerId;
    (input.hidden ? canvas : input).focus({ preventScroll: true });
    if (canvas.setPointerCapture && e.isTrusted) canvas.setPointerCapture(e.pointerId);
    button(e, 1);
  });
  add(canvas, "pointerup", e => {
    if (captured !== e.pointerId) return;
    captured = undefined;
    button(e, 0);
  });
  add(canvas, "pointercancel", cancel);
  add(canvas, "lostpointercapture", cancel);
  if (window.standalone) add(canvas, "contextmenu", e => e.preventDefault());
  add(canvas, "wheel", e => {
    if (e.ctrlKey) return; // Keep browser zoom available.
    if (e.isTrusted || e.clientX || e.clientY) pointer(e, 1);
    const unit = e.deltaMode === 1 ? 16 : e.deltaMode === 2 ? window.logicalHeight : 1;
    window.event(6, [Math.round(e.deltaX * unit * 256), Math.round(e.deltaY * unit * 256), 0, -1]);
    if (e.cancelable) e.preventDefault();
  }, { passive: false });
  for (const target of [canvas, input]) {
    add(target, "focus", () => window.event(3, [1]));
    add(target, "blur", e => {
      if (e.relatedTarget !== canvas && e.relatedTarget !== input) window.event(3, [0]);
    });
    add(target, "keydown", e => webSurfaceKey(window, e, true, target === input));
    add(target, "keyup", e => webSurfaceKey(window, e, false, target === input));
    add(target, "paste", e => {
      if (!e.clipboardData) return;
      // Let an engine PASTE request consume this event. Otherwise insert the text directly.
      const text = e.clipboardData.getData("text/plain");
      if (window.reading) {
        window.event(11, [window.reading.ticket], text);
        window.reading = null;
      } else window.event(8, [], text, true);
      e.preventDefault();
    });
  }
  add(input, "compositionstart", () => { window.composing = !input.hidden; });
  add(input, "compositionupdate", e => {
    if (window.composing) window.event(9, [], e.data || "");
  });
  add(input, "compositionend", e => {
    if (!window.composing) return;
    window.composing = false;
    window.event(9, []);
    if (e.data) window.event(8, [], e.data);
  });
  add(input, "beforeinput", e => {
    if (input.hidden || window.composing || e.isComposing) return;
    if (e.inputType === "deleteContentBackward" || e.inputType === "deleteContentForward") {
      webSurfaceDelete(window, e.inputType.endsWith("Backward"));
    } else if (e.data &&
        (e.inputType === "insertText" || e.inputType === "insertReplacementText")) {
      window.event(8, [], e.data);
    }
    if (e.cancelable) e.preventDefault();
  });
}

export async function createSurfaceWebHost(instanceRef, bundle, options = {}) {
  const browser = options.browser || globalThis;
  const reducedMotion = browser.matchMedia?.("(prefers-reduced-motion: reduce)");
  const framePolling = options.framePolling === true;
  if (framePolling && (typeof WebAssembly.Suspending !== "function" ||
      typeof WebAssembly.promising !== "function")) {
    throw new Error(
      "tetra Surface: frame polling requires WebAssembly JavaScript Promise Integration",
    );
  }
  const documentRef = options.canvas?.ownerDocument || browser.document;
  const gpu = options.enableWebGPU !== false ? browser.navigator?.gpu : null;
  const diagnostics = error => options.onDiagnostic?.(String(error?.message || error));
  let device = null;
  if (gpu) {
    try {
      const adapter = await gpu.requestAdapter();
      if (adapter) {
        const requiredFeatures = ["float32-filterable", "float32-blendable"].filter(
          name => adapter.features.has(name));
        device = await adapter.requestDevice({ requiredFeatures });
      }
    } catch (error) {
      diagnostics(error); // No adapter is needed to present a linear framebuffer.
    }
  }
  const shaders = new Map();
  if (device) {
    try {
      for (const entry of bundle) {
        const module = device.createShaderModule({ label: entry.Name, code: entry.Source });
        const compilation = await module.getCompilationInfo();
        const errors = compilation.messages.filter(message => message.type === "error");
        if (errors.length) {
          throw new Error(entry.Name + ": " + errors.map(e => e.message).join("\n"));
        }
        shaders.set(entry.Name, { ...entry, module });
      }
    } catch (error) {
      device.destroy();
      throw error;
    }
  }
  const { ok, retry, closed, invalid, limit, unavailable, deviceError } = webSurfaceStatus;
  const windows = new Map(), graphs = new Map(), atlases = new Map();
  const lifecycle = new AbortController();
  let next = 1, frame = 0, previous = 0, elapsed = 0, now = 0n, stopped = false;
  let waiting = null;
  let suppliedCanvas = options.canvas || null;
  const requestFrame = () => {
    if (!stopped && !frame && windows.size && (!framePolling || waiting)) {
      frame = browser.requestAnimationFrame(tick);
    }
  };
  const finishWait = status => {
    const pending = waiting;
    waiting = null;
    pending?.resolve(status);
  };
  async function pollFrame(handle) {
    const window = windows.get(handle);
    if (stopped || window?.closed) return closed;
    if (!window || waiting) return invalid;
    return new Promise(resolve => {
      waiting = { handle, resolve };
      requestFrame();
    });
  }
  function tick(timestamp) {
    frame = 0;
    now = BigInt(Math.round(timestamp * 1e6));
    elapsed = previous ? timestamp - previous : 0;
    previous = timestamp;
    try {
      for (const window of windows.values()) resize(window);
      if (framePolling) {
        finishWait(windows.get(waiting?.handle)?.closed ? closed : ok);
        return;
      }
      const step = instanceRef.instance?.exports.tetra_main;
      if (typeof step === "function") {
        const status = step() | 0;
        options.onFrame?.(status);
        if (status !== ok) stopped = true;
      }
      requestFrame();
    } catch (error) {
      stopped = true;
      finishWait(deviceError);
      diagnostics(error);
    }
  }

  function refresh() {
    return elapsed > 0 ? Math.round(1e6 / elapsed) : 0;
  }

  function resize(window) {
    if (window.closed) return;
    const { canvas, presenter } = window;
    const rect = canvas.getBoundingClientRect();
    const ratio = Number(browser.devicePixelRatio);
    const dpr = Number.isFinite(ratio) && ratio > 0 ? ratio : 1;
    const width = rect.width || window.width, height = rect.height || window.height;
    const w = Math.max(1, Math.round(width));
    const h = Math.max(1, Math.round(height));
    const px = Math.min(presenter.maxSize, Math.max(1, Math.round(width * dpr)));
    const py = Math.min(presenter.maxSize, Math.max(1, Math.round(height * dpr)));
    const scale = Math.round(dpr * 120);
    if (w === window.logicalWidth && h === window.logicalHeight &&
        px === canvas.width && py === canvas.height &&
        scale === window.scale && dpr === window.dpr) return;
    if (canvas.width !== px || canvas.height !== py) {
      if (canvas.width !== px) canvas.width = px;
      if (canvas.height !== py) canvas.height = py;
      // An unstyled canvas takes its CSS size from its backing store.
      const after = canvas.getBoundingClientRect();
      if (rect.width && rect.width !== after.width && !canvas.style.width) {
        canvas.style.width = rect.width + "px";
      }
      if (rect.height && rect.height !== after.height && !canvas.style.height) {
        canvas.style.height = rect.height + "px";
      }
    }
    Object.assign(window, { logicalWidth: w, logicalHeight: h, scale, dpr });
    window.event(1, [w, h, scale, refresh()]);
  }

  function replaceCanvas(window) {
    const before = window.canvas;
    const canvas = before.cloneNode(false);
    before.replaceWith(canvas);
    window.canvas = canvas;
    return canvas;
  }

  function choosePresenter(window, tryGL = true) {
    let presenter, canvas = window.canvas;
    if (device) {
      try { presenter = webSurfaceGPU(canvas, gpu, device); }
      catch (error) { diagnostics(error); canvas = replaceCanvas(window); }
    }
    if (!presenter && tryGL && options.enableWebGL2 !== false) {
      try { presenter = webSurfaceGL(canvas); }
      catch (error) { diagnostics(error); canvas = replaceCanvas(window); }
    }
    window.presenter = presenter || webSurfaceCanvas(canvas) ||
      webSurfaceCanvas(replaceCanvas(window));
    if (!window.presenter) throw new Error("browser canvas context unavailable");
    window.listeners = new AbortController();
    webSurfaceInput(window);
    if (window.presenter.name === "WebGL2") {
      window.canvas.addEventListener("webglcontextlost", () => changePresenter(window, false),
        { signal: window.listeners.signal });
    }
    resize(window);
  }

  function open(width, height, bytes) {
    if (!documentRef || !browser.requestAnimationFrame || windows.size >= 16) return unavailable;
    webSurfaceCheck(width > 0 && height > 0 && width <= 16384 && height <= 16384, "window extent");
    const title = webSurfaceDecode.decode(bytes);
    const handle = next++;
    const owned = !suppliedCanvas;
    const canvas = suppliedCanvas || documentRef.createElement("canvas");
    suppliedCanvas = null;
    if (owned) {
      canvas.style.display = "block";
      canvas.style.touchAction = "pinch-zoom";
      canvas.style.userSelect = "none";
      canvas.style.width = options.fillRoot ? "100%" : width + "px";
      canvas.style.height = options.fillRoot ? "100%" : height + "px";
      if (options.fillRoot && title) documentRef.title = title;
      (options.root || documentRef.body).appendChild(canvas);
    }
    canvas.setAttribute("data-tetra-surface-web-window", String(handle));
    canvas.setAttribute("aria-label", title || "Tetra Surface");
    canvas.tabIndex = 0;
    const input = documentRef.createElement("textarea");
    input.hidden = true;
    input.tabIndex = -1;
    input.autocomplete = "off";
    input.spellcheck = false;
    input.setAttribute("aria-label", "Text input");
    input.style.cssText = "position:fixed;opacity:0;width:1px;height:1px;pointer-events:none;";
    (canvas.parentNode || documentRef.body).appendChild(input);
    const window = {
      canvas, input, width, height, owned, queue: [], bytes: 0, overflow: false, closed: false,
      standalone: owned && options.fillRoot === true,
      event(kind, fields, text = "", paste = false) {
        if (text.length > webSurfaceEventBytes) {
          this.overflow = true;
          return;
        }
        const payload = webSurfaceUTF8.encode(text);
        const last = this.queue.at(-1);
        if ((kind === 1 || (kind === 4 && last?.fields[2] === fields[2] &&
            last.fields[3] === fields[3])) && last?.kind === kind) this.queue.pop();
        if (this.queue.length >= 512 || this.bytes + payload.length > webSurfaceEventBytes) {
          this.overflow = true;
          return;
        }
        this.bytes += payload.length;
        this.queue.push({ kind, fields, payload, paste, stamp: webSurfaceNow() });
      },
    };
    try {
      choosePresenter(window);
    } catch (error) {
      if (owned) window.canvas.remove();
      input.remove();
      throw error;
    }
    windows.set(handle, window);
    if (window.standalone && documentRef.activeElement === documentRef.body) {
      window.canvas.focus({ preventScroll: true });
    }
    requestFrame();
    return handle;
  }

  function closeGraph(handle, graph) {
    for (const [id, atlas] of atlases) if (atlas.graph === graph) closeAtlas(id, atlas);
    graph.close();
    graphs.delete(handle);
  }

  function closeAtlas(handle, atlas) {
    if (atlas.batch) {
      atlas.batch.window.batchAtlas = 0;
      atlas.batch.close();
    }
    atlas.close();
    atlases.delete(handle);
  }

  function closeWindowRendering(window) {
    for (const [id, graph] of graphs) if (graph.window === window) closeGraph(id, graph);
    if (window.batchAtlas) closeAtlas(window.batchAtlas, atlases.get(window.batchAtlas));
  }

  function closeWindow(handle, window) {
    closeWindowRendering(window);
    window.listeners.abort();
    window.presenter?.close();
    window.semantics?.close();
    window.input.remove();
    if (window.owned) window.canvas.remove();
    windows.delete(handle);
    if (waiting?.handle === handle) finishWait(closed);
    if (!windows.size && frame) {
      browser.cancelAnimationFrame(frame);
      frame = 0;
      previous = 0;
    }
  }

  function changePresenter(window, tryGL) {
    const focused = window.canvas.ownerDocument.activeElement === window.canvas;
    window.event(15, []);
    closeWindowRendering(window);
    window.listeners.abort();
    window.presenter.close();
    replaceCanvas(window);
    window.scale = 0; // Report new capabilities even if the extent stays the same.
    try {
      choosePresenter(window, tryGL);
      if (focused) window.canvas.focus({ preventScroll: true });
    } catch (error) {
      diagnostics(error);
      window.closed = true;
      window.event(2, []);
    }
  }

  const dispose = () => {
    stopped = true;
    for (const [id, window] of windows) closeWindow(id, window);
    lifecycle.abort();
    const old = device;
    device = null;
    old?.destroy();
  };
  browser.addEventListener?.("pagehide", dispose, { signal: lifecycle.signal });
  const activeDevice = device;
  device?.lost.then(info => {
    if (device !== activeDevice) return;
    device = null;
    diagnostics(info.message || "WebGPU device lost");
    for (const window of windows.values()) {
      if (!window.closed && window.presenter.name === "WebGPU") changePresenter(window, true);
    }
  });

  function info(window, output) {
    if (output.length < webSurfaceInfoWords * 4) return limit;
    const { canvas, presenter } = window;
    const backend = window.closed ? 0 : webSurfaceNames.indexOf(presenter.name);
    const words = [
      backend, window.logicalWidth, window.logicalHeight,
      canvas.width, canvas.height, window.scale, refresh(),
      ...webSurfaceU64(now || webSurfaceNow()),
      backend ? presenter.maxSize : 0, backend === 1 ? 2047 : backend ? 12 : 0,
      0, 0, Number(window.closed), canvas.width, canvas.height,
    ];
    if (output.length >= webSurfaceTelemetryWords * 4) {
      const heap = instanceRef.instance.exports.memory.buffer.byteLength;
      words.push(Math.round(elapsed * 1000), ...webSurfaceU64(heap));
    }
    if (output.length >= (webSurfaceTelemetryWords + 1) * 4) {
      words.push(Math.round(window.dpr * 65536));
    }
    if (output.length >= (webSurfaceTelemetryWords + 2) * 4) {
      const semantic = canvas.parentNode?.insertBefore && canvas.ownerDocument ? 2 : 0;
      words.push(16 | 8 | 4 | semantic | (reducedMotion?.matches ? 1 : 0));
    }
    webSurfaceWriteWords(output, words.slice(0, output.length >>> 2));
    return ok;
  }

  function event(window, output) {
    if (output.length < 32) return limit;
    const entry = window.queue[0] || (window.overflow ? {
      kind: 14, fields: [], payload: new Uint8Array(), stamp: webSurfaceNow(),
    } : null);
    if (!entry) return retry;
    const a = entry.fields;
    webSurfaceWriteWords(output, [entry.kind, a[0] || 0, a[1] || 0, a[2] || 0, a[3] || 0,
      entry.payload.length, ...webSurfaceU64(entry.stamp)]);
    if (output.length - 32 < entry.payload.length) return limit;
    output.set(entry.payload, 32);
    if (window.queue.length) window.queue.shift();
    else window.overflow = false;
    window.bytes -= entry.payload.length;
    return ok;
  }

  function clipboard(window, copy, bytes, ticket = 0) {
    if (!copy) {
      window.reading = null;
      const native = window.queue.find(entry => entry.paste);
      if (native) {
        native.paste = false;
        native.kind = 11;
        native.fields = [ticket];
        return ok;
      }
    }
    const clip = options.clipboard || browser.navigator?.clipboard;
    if (copy ? !clip?.writeText : !clip?.readText) return unavailable;
    let pending;
    try {
      pending = copy ? clip.writeText(webSurfaceDecode.decode(bytes)) : clip.readText();
    } catch {
      return unavailable;
    }
    const request = { ticket };
    if (!copy) window.reading = request;
    const current = () => !window.listeners.signal.aborted && (copy || window.reading === request);
    Promise.resolve(pending).then(text => {
      if (!current()) return;
      if (!copy) {
        window.reading = null;
        window.event(11, [ticket], text);
      } else if (ticket) window.event(17, [ticket]);
    }, error => {
      if (!current()) return;
      if (!copy) window.reading = null;
      window.event(13, [ticket], error?.message || "");
    });
    return copy && ticket ? retry : ok;
  }

  function graphCommand(op, words, input, output) {
    const graph = graphs.get(words[1]);
    if (!graph) return invalid;
    if (graph.failed) return deviceError;
    if (op < 22) graph.configure(op, words, input);
    else if (op === 22 || op === 27) {
      const gpuDevice = graph.device;
      gpuDevice.pushErrorScope("validation");
      try {
        if (op === 22) graph.seal();
        else graph.submit();
      } catch (error) {
        if (op === 22) graph.close();
        throw error;
      } finally {
        gpuDevice.popErrorScope().then(error => {
          if (!error) return;
          graph.close();
          diagnostics(error);
        }, diagnostics);
      }
    } else if (op === 23) graph.begin();
    else if (op === 24) graph.upload(words, input);
    else if (op === 25) graph.write(words[2], words[3], input);
    else if (op === 26) graph.vertices(words[2], input);
    else if (op === 28) graph.frame = null;
    else if (op === 30) {
      if (output.length < 8) return limit;
      webSurfaceWriteWords(output, webSurfaceU64(graph.submissions));
    }
    return ok;
  }

  function dispatch(words, input, output) {
    const [op, handle] = words;
    if (words.length !== webSurfaceOps.get(op)) return invalid;
    if (op === 1) return handle === 0 ? open(words[2], words[3], input) : invalid;
    if (op === 2 && graphs.has(handle)) {
      closeGraph(handle, graphs.get(handle));
      return ok;
    }
    if (op === 2 && atlases.has(handle)) {
      closeAtlas(handle, atlases.get(handle));
      return ok;
    }
    if (op >= 17 && op <= 30) return graphCommand(op, words, input, output);
    if (op === 32) {
      if (!options.textRuntime) return unavailable;
      const graph = graphs.get(handle);
      if (!graph || graph.failed) return invalid;
      if (atlases.size >= 128) return limit;
      const resource = graph.plan.resources[words[2]];
      webSurfaceCheck(graph.sealed && resource?.slot === -1 && resource.code === 4,
        "graph glyph atlas descriptor");
      const atlas = new WebSurfaceTextAtlas(
        resource, words[3], options.textRuntime, options.textMemoryLimit, graph,
      );
      const id = next++;
      atlases.set(id, atlas);
      return id;
    }
    if ((op >= 33 && op <= 35) || op === 40) {
      const atlas = atlases.get(handle);
      if (!atlas || atlas.graph?.failed) return invalid;
      if (op === 33) return atlas.font(words[2], words[3], input);
      if (op === 35) return atlas.flush();
      return atlas.shape(words[2], words[3], input, output, op === 40);
    }
    if (op === 38 || op === 39) {
      const atlas = atlases.get(handle);
      if (!atlas?.batch) return invalid;
      if (atlas.batch.window.closed) return closed;
      if (op === 39) return atlas.batch.background(words, input);
      return atlas.batch.present(atlas, words[2], input);
    }
    const window = windows.get(handle);
    if (!window) return invalid;
    if (window.closed && op !== 2 && op !== 3 && op !== 5) return closed;
    switch (op) {
      case 2: closeWindow(handle, window); return ok;
      case 3: return info(window, output);
      case 4: return window.queue.length || window.overflow ? ok : retry;
      case 5: return event(window, output);
      case 6:
        if (!webSurfaceCursors[words[2]]) return invalid;
        window.canvas.style.cursor = webSurfaceCursors[words[2]];
        return ok;
      case 7: case 8: return clipboard(window, op === 7, input);
      case 9:
        webSurfaceEdit(window, words, input);
        return ok;
      case 10: {
        const nodes = webSurfaceReadTree(input, words[2]);
        window.semantics ??= new WebSurfaceSemantics(window);
        window.semantics.update(nodes, words[2]);
        return ok;
      }
      case 11: case 12:
        if (words[2] <= 0 || (op === 12 && input.length)) return invalid;
        return clipboard(window, op === 11, input, words[2]);
      case 16: {
        if (window.presenter.name !== "WebGPU") return unavailable;
        if (graphs.size >= 128) return limit;
        const graph = new WebSurfaceRenderGraph(window, input, words[2], shaders);
        const id = next++;
        graphs.set(id, graph);
        return id;
      }
      case 36: {
        const [, , w, h, format, stride] = words;
        const max = window.presenter.maxSize;
        webSurfaceCheck(w <= max && h <= max && w * h * 4 <= webSurfaceMaxTransfer &&
          [4, 8].includes(format), "linear framebuffer descriptor");
        window.presenter.linear(webSurfaceCopyPixels(input, w, h, stride, format, 4), w, h);
        return ok;
      }
      case 37: {
        const [, , width, height, capacity] = words;
        if (!options.textRuntime || window.presenter.name === "WebGPU") return unavailable;
        if (window.batchAtlas || atlases.size >= 128) return limit;
        webSurfaceCheck(width > 0 && height > 0 && width <= 2048 && height <= 2048,
          "2D batch atlas extent");
        const atlas = new WebSurfaceTextAtlas({ width, height }, capacity,
          options.textRuntime, options.textMemoryLimit);
        atlas.batch = new WebSurfaceDrawBatch(window, width, height);
        const id = next++;
        window.batchAtlas = id;
        atlases.set(id, atlas);
        return id;
      }
      default: return invalid;
    }
  }

  const imports = {
    tetra_surface_web(request, words, ptr, size, result, capacity) {
      try {
        const memory = instanceRef.instance.exports.memory.buffer;
        const span = (ptr, len) => {
          ptr >>>= 0;
          webSurfaceCheck(len >= 0 && len <= webSurfaceMaxTransfer &&
            len <= memory.byteLength - ptr, "browser host memory span");
          return new Uint8Array(memory, ptr, len);
        };
        if (words < 1 || words > 9) return invalid;
        return dispatch(webSurfaceWords(span(request, words * 4)), span(ptr, size),
          span(result, capacity));
      } catch (error) {
        diagnostics(error);
        return error instanceof RangeError || error instanceof TypeError ? invalid : deviceError;
      }
    },
  };
  if (framePolling) imports.tetra_surface_web_poll_frame = new WebAssembly.Suspending(pollFrame);
  return { imports, dispose, framePolling };
}
