// Usage: import { dispatchCounterBrowserInput } from "./primary_inputs.mjs";
//
// Primary deterministic browser input scenarios for Surface canvas smoke tests.

export function dispatchCounterBrowserInput(context, surface) {
  const { canvas } = context;
  canvas.focus();
  canvas.dispatchEvent(
    new PointerEvent("pointerup", {
      bubbles: true,
      clientX: 48,
      clientY: 96,
      button: 0,
      pointerType: "mouse",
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
  canvas.width = 400;
  canvas.height = 240;
  window.dispatchEvent(new Event("resize"));
  canvas.dispatchEvent(
    new InputEvent("beforeinput", {
      bubbles: true,
      inputType: "insertText",
      data: "OK",
    }),
  );
}

export function dispatchTextFocusInputBrowserInput(context, surface) {
  const { canvas } = context;
  canvas.focus();
  canvas.dispatchEvent(
    new PointerEvent("pointerup", {
      bubbles: true,
      clientX: 48,
      clientY: 96,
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
      key: "ArrowLeft",
      code: "ArrowLeft",
      keyCode: 37,
    }),
  );
  canvas.dispatchEvent(
    new KeyboardEvent("keydown", {
      bubbles: true,
      key: "Backspace",
      code: "Backspace",
      keyCode: 8,
    }),
  );
  canvas.dispatchEvent(
    new KeyboardEvent("keydown", {
      bubbles: true,
      key: "Delete",
      code: "Delete",
      keyCode: 46,
    }),
  );
  canvas.dispatchEvent(
    new InputEvent("beforeinput", {
      bubbles: true,
      inputType: "insertText",
      data: "Z",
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
  canvas.width = 400;
  canvas.height = 240;
  window.dispatchEvent(new Event("resize"));
}

export function dispatchComponentTreeBrowserInput(context, surface) {
  const { canvas } = context;
  canvas.focus();
  canvas.dispatchEvent(
    new PointerEvent("pointerup", {
      bubbles: true,
      clientX: 40,
      clientY: 72,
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
      key: "Tab",
      code: "Tab",
      keyCode: 9,
    }),
  );
  canvas.dispatchEvent(
    new PointerEvent("pointerup", {
      bubbles: true,
      clientX: 32,
      clientY: 120,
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
    new InputEvent("beforeinput", {
      bubbles: true,
      inputType: "insertText",
      data: "Z",
    }),
  );
  canvas.dispatchEvent(
    new PointerEvent("pointerup", {
      bubbles: true,
      clientX: 176,
      clientY: 120,
      button: 0,
      pointerType: "mouse",
    }),
  );
  canvas.width = 400;
  canvas.height = 240;
  window.dispatchEvent(new Event("resize"));
}

export function dispatchMinimalToolkitBrowserInput(context, surface) {
  const { canvas } = context;
  canvas.focus();
  canvas.dispatchEvent(
    new PointerEvent("pointerup", {
      bubbles: true,
      clientX: 40,
      clientY: 72,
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
      key: "ArrowLeft",
      code: "ArrowLeft",
      keyCode: 37,
    }),
  );
  canvas.dispatchEvent(
    new KeyboardEvent("keydown", {
      bubbles: true,
      key: "Backspace",
      code: "Backspace",
      keyCode: 8,
    }),
  );
  canvas.dispatchEvent(
    new KeyboardEvent("keydown", {
      bubbles: true,
      key: "Delete",
      code: "Delete",
      keyCode: 46,
    }),
  );
  canvas.dispatchEvent(
    new InputEvent("beforeinput", {
      bubbles: true,
      inputType: "insertText",
      data: "Z",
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
    new InputEvent("beforeinput", {
      bubbles: true,
      inputType: "insertText",
      data: "X",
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
  canvas.width = 400;
  canvas.height = 240;
  window.dispatchEvent(new Event("resize"));
}

export function dispatchToolkitReuseBrowserInput(context, surface) {
  const { canvas } = context;
  canvas.focus();
  canvas.dispatchEvent(
    new PointerEvent("pointerup", {
      bubbles: true,
      clientX: 40,
      clientY: 72,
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
}
