// Usage: import { createInitialTrace } from "./trace.mjs";
//
// Trace helpers for the Surface browser canvas host.

export function createInitialTrace(wasmURL, canvas) {
  return {
    schema: "tetra.surface.browser-canvas-trace.v1",
    wasm_path: String(wasmURL),
    canvas: {
      opened: false,
      width: canvas.width | 0,
      height: canvas.height | 0,
      readback: false,
    },
    browser_events: [],
    browser_clipboard: {
      harness: "",
      read: false,
      write: false,
      owned_copy: false,
      bytes: 0,
    },
    browser_composition: {
      start: false,
      update: false,
      commit: false,
      cancel: false,
    },
    browser_accessibility: {
      snapshot: false,
      mirror: false,
      compiler_owned: true,
      roles: [],
      bounds: false,
      focus: false,
      dom_visual_ui: false,
      user_js: false,
    },
    frames: [],
    app_exit_code: null,
  };
}

export function bytesToBase64(bytes) {
  let binary = "";
  const chunk = 0x8000;
  for (let i = 0; i < bytes.length; i += chunk) {
    binary += String.fromCharCode(...bytes.subarray(i, i + chunk));
  }
  return btoa(binary);
}
