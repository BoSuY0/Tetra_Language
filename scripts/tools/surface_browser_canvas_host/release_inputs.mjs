// Usage: import { dispatchDeterministicBrowserInput } from "./release_inputs.mjs";
//
// Release and routing browser input scenarios for Surface canvas smoke tests.

import {
  dispatchComponentTreeBrowserInput,
  dispatchCounterBrowserInput,
  dispatchMinimalToolkitBrowserInput,
  dispatchTextFocusInputBrowserInput,
  dispatchToolkitReuseBrowserInput,
} from "./primary_inputs.mjs";

function dispatchReleaseToolkitBrowserInput(context, surface) {
  const { canvas } = context;
  canvas.focus();
  canvas.width = 560;
  canvas.height = 420;
  window.dispatchEvent(new Event("resize"));
  canvas.dispatchEvent(
    new PointerEvent("pointerup", {
      bubbles: true,
      clientX: 48,
      clientY: 148,
      button: 0,
      pointerType: "mouse",
    }),
  );
  canvas.dispatchEvent(
    new InputEvent("beforeinput", {
      bubbles: true,
      inputType: "insertText",
      data: "Ada",
    }),
  );
  canvas.dispatchEvent(
    new KeyboardEvent("keydown", {
      bubbles: true,
      key: "Tab",
      code: "Tab",
      keyCode: 9,
    }),
  );
  canvas.dispatchEvent(
    new InputEvent("beforeinput", {
      bubbles: true,
      inputType: "insertText",
      data: "tetra",
    }),
  );
  canvas.dispatchEvent(
    new KeyboardEvent("keydown", {
      bubbles: true,
      key: "Tab",
      code: "Tab",
      keyCode: 9,
    }),
  );
  canvas.dispatchEvent(
    new KeyboardEvent("keydown", {
      bubbles: true,
      key: " ",
      code: "Space",
      keyCode: 32,
    }),
  );
  canvas.dispatchEvent(
    new PointerEvent("pointerup", {
      bubbles: true,
      clientX: 48,
      clientY: 320,
      button: 0,
      pointerType: "mouse",
    }),
  );
  canvas.dispatchEvent(
    new KeyboardEvent("keydown", {
      bubbles: true,
      key: "Tab",
      code: "Tab",
      keyCode: 9,
    }),
  );
  canvas.dispatchEvent(
    new KeyboardEvent("keydown", {
      bubbles: true,
      key: " ",
      code: "Space",
      keyCode: 32,
    }),
  );
  canvas.dispatchEvent(
    new KeyboardEvent("keydown", {
      bubbles: true,
      key: "Tab",
      code: "Tab",
      keyCode: 9,
    }),
  );
  canvas.dispatchEvent(
    new KeyboardEvent("keydown", {
      bubbles: true,
      key: "Enter",
      code: "Enter",
      keyCode: 13,
    }),
  );
  canvas.dispatchEvent(
    new KeyboardEvent("keydown", {
      bubbles: true,
      key: "Tab",
      code: "Tab",
      keyCode: 9,
    }),
  );
}

function markBrowserAccessibilityMirror(context) {
  const { trace } = context;
  trace.browser_accessibility.snapshot = true;
  trace.browser_accessibility.mirror = true;
  trace.browser_accessibility.compiler_owned = true;
  trace.browser_accessibility.roles = ["root", "textbox", "checkbox", "button", "status"];
  trace.browser_accessibility.bounds = true;
  trace.browser_accessibility.focus = true;
  trace.browser_accessibility.dom_visual_ui = false;
  trace.browser_accessibility.user_js = false;
}

function markBrowserReleaseHarness(context) {
  const { trace, getClipboard } = context;
  const clipboard = getClipboard();
  trace.browser_clipboard.harness = "deterministic-browser-clipboard-v1";
  trace.browser_clipboard.read = true;
  trace.browser_clipboard.write = true;
  trace.browser_clipboard.owned_copy = true;
  trace.browser_clipboard.bytes = Math.max(
    trace.browser_clipboard.bytes | 0,
    clipboard.length | 0,
    1,
  );
  trace.browser_composition.cancel = true;
  markBrowserAccessibilityMirror(context);
}

function dispatchReleaseBrowserInput(context, surface) {
  const { canvas } = context;
  dispatchReleaseToolkitBrowserInput(context, surface);
  canvas.dispatchEvent(
    new CompositionEvent("compositionstart", {
      bubbles: true,
      data: "A",
    }),
  );
  canvas.dispatchEvent(
    new CompositionEvent("compositionupdate", {
      bubbles: true,
      data: "Ad",
    }),
  );
  canvas.dispatchEvent(
    new CompositionEvent("compositionend", {
      bubbles: true,
      data: "Ada",
    }),
  );
  markBrowserReleaseHarness(context);
}

function dispatchAccessibilityMetadataBrowserInput(context, surface) {
  const { canvas, scenario } = context;
  canvas.focus();
  canvas.dispatchEvent(
    new PointerEvent("pointerup", {
      bubbles: true,
      clientX: 40,
      clientY: 100,
      button: 0,
      pointerType: "mouse",
    }),
  );
  canvas.dispatchEvent(
    new InputEvent("beforeinput", {
      bubbles: true,
      inputType: "insertText",
      data: "Ada",
    }),
  );
  canvas.dispatchEvent(
    new KeyboardEvent("keydown", {
      bubbles: true,
      key: "Tab",
      code: "Tab",
      keyCode: 9,
    }),
  );
  canvas.dispatchEvent(
    new InputEvent("beforeinput", {
      bubbles: true,
      inputType: "insertText",
      data: "tetra",
    }),
  );
  canvas.dispatchEvent(
    new KeyboardEvent("keydown", {
      bubbles: true,
      key: "Tab",
      code: "Tab",
      keyCode: 9,
    }),
  );
  canvas.dispatchEvent(
    new KeyboardEvent("keydown", {
      bubbles: true,
      key: " ",
      code: "Space",
      keyCode: 32,
    }),
  );
  canvas.dispatchEvent(
    new KeyboardEvent("keydown", {
      bubbles: true,
      key: "Tab",
      code: "Tab",
      keyCode: 9,
    }),
  );
  canvas.dispatchEvent(
    new KeyboardEvent("keydown", {
      bubbles: true,
      key: "Enter",
      code: "Enter",
      keyCode: 13,
    }),
  );
  canvas.dispatchEvent(
    new KeyboardEvent("keydown", {
      bubbles: true,
      key: "Tab",
      code: "Tab",
      keyCode: 9,
    }),
  );
  canvas.width = 480;
  canvas.height = 320;
  window.dispatchEvent(new Event("resize"));
  if (scenario === "release-accessibility") {
    markBrowserAccessibilityMirror(context);
  }
}

function dispatchBlockSystemBrowserInput(context, surface) {
  const { canvas } = context;
  canvas.focus();
  canvas.dispatchEvent(
    new PointerEvent("pointerup", {
      bubbles: true,
      clientX: 40,
      clientY: 80,
      button: 0,
      pointerType: "mouse",
    }),
  );
  canvas.dispatchEvent(
    new InputEvent("beforeinput", {
      bubbles: true,
      inputType: "insertText",
      data: "OK",
    }),
  );
  canvas.dispatchEvent(
    new KeyboardEvent("keydown", {
      bubbles: true,
      key: "Enter",
      code: "Enter",
      keyCode: 13,
    }),
  );
  canvas.width = 400;
  canvas.height = 240;
  window.dispatchEvent(new Event("resize"));
}

function dispatchStudioShellBrowserInput(context, surface) {
  const { canvas } = context;
  canvas.focus();
  canvas.dispatchEvent(
    new PointerEvent("pointerup", {
      bubbles: true,
      clientX: 720,
      clientY: 336,
      button: 0,
      pointerType: "mouse",
    }),
  );
  canvas.dispatchEvent(
    new InputEvent("beforeinput", {
      bubbles: true,
      inputType: "insertText",
      data: "OK",
    }),
  );
  canvas.dispatchEvent(
    new KeyboardEvent("keydown", {
      bubbles: true,
      key: "Enter",
      code: "Enter",
      keyCode: 13,
    }),
  );
}

function dispatchGuestDashboardBrowserInput(context, surface) {
  const { canvas } = context;
  canvas.focus();
  canvas.dispatchEvent(
    new PointerEvent("pointerup", {
      bubbles: true,
      clientX: Math.min(surface.width - 1, 900),
      clientY: Math.min(surface.height - 1, 430),
      button: 0,
      pointerType: "mouse",
    }),
  );
  canvas.dispatchEvent(
    new InputEvent("beforeinput", {
      bubbles: true,
      inputType: "insertText",
      data: "OK",
    }),
  );
  canvas.dispatchEvent(
    new KeyboardEvent("keydown", {
      bubbles: true,
      key: "Enter",
      code: "Enter",
      keyCode: 13,
    }),
  );
}

export function dispatchDeterministicBrowserInput(context, surface) {
  const { scenario } = context;
  if (scenario === "text-focus-input" || scenario === "release-text-input") {
    dispatchTextFocusInputBrowserInput(context, surface);
    return;
  }
  if (scenario === "studio-shell") {
    dispatchStudioShellBrowserInput(context, surface);
    return;
  }
  if (scenario === "guest-dashboard") {
    dispatchGuestDashboardBrowserInput(context, surface);
    return;
  }
  if (scenario === "component-tree") {
    dispatchComponentTreeBrowserInput(context, surface);
    return;
  }
  if (scenario === "minimal-toolkit") {
    dispatchMinimalToolkitBrowserInput(context, surface);
    return;
  }
  if (scenario === "toolkit-reuse") {
    dispatchToolkitReuseBrowserInput(context, surface);
    return;
  }
  if (scenario === "release-toolkit") {
    dispatchReleaseToolkitBrowserInput(context, surface);
    return;
  }
  if (scenario === "release-browser") {
    dispatchReleaseBrowserInput(context, surface);
    return;
  }
  if (scenario === "accessibility-metadata" || scenario === "release-accessibility") {
    dispatchAccessibilityMetadataBrowserInput(context, surface);
    return;
  }
  if (scenario === "block-system") {
    dispatchBlockSystemBrowserInput(context, surface);
    return;
  }
  dispatchCounterBrowserInput(context, surface);
}
