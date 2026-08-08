// Usage: import { installListeners } from "./events.mjs";
//
// DOM event capture for the Surface browser canvas host.

function queueEvent(trace, surface, event, nativeType) {
  surface.events.push(event);
  trace.browser_events.push({
    order: trace.browser_events.length + 1,
    native_type: nativeType,
    kind: event.kind,
    x: event.x,
    y: event.y,
    key: event.key,
    width: event.width,
    height: event.height,
    text_len: event.text ? event.text.length : 0,
  });
}

export function installListeners(context, surface) {
  const { canvas, trace } = context;
  canvas.addEventListener("pointerup", (ev) => {
    const rect = canvas.getBoundingClientRect();
    queueEvent(
      trace,
      surface,
      {
        kind: 5,
        x: Math.round(ev.clientX - rect.left),
        y: Math.round(ev.clientY - rect.top),
        button: 1,
        key: 0,
        width: surface.width,
        height: surface.height,
        timestamp_ms: 0,
        text: "",
      },
      ev.type,
    );
  });
  canvas.addEventListener("keydown", (ev) => {
    queueEvent(
      trace,
      surface,
      {
        kind: 6,
        x: 0,
        y: 0,
        button: 0,
        key: ev.key === " " ? 32 : ev.keyCode | 0,
        width: surface.width,
        height: surface.height,
        timestamp_ms: 1,
        text: "",
      },
      ev.type,
    );
  });
  window.addEventListener("resize", (ev) => {
    surface.width = canvas.width | 0;
    surface.height = canvas.height | 0;
    trace.canvas.width = surface.width;
    trace.canvas.height = surface.height;
    queueEvent(
      trace,
      surface,
      {
        kind: 2,
        x: 0,
        y: 0,
        button: 0,
        key: 0,
        width: surface.width,
        height: surface.height,
        timestamp_ms: 2,
        text: "",
      },
      ev.type,
    );
  });
  canvas.addEventListener("beforeinput", (ev) => {
    const text = typeof ev.data === "string" ? ev.data : "";
    queueEvent(
      trace,
      surface,
      {
        kind: 8,
        x: 0,
        y: 0,
        button: 0,
        key: 0,
        width: surface.width,
        height: surface.height,
        timestamp_ms: 3,
        text,
      },
      ev.type,
    );
  });
  canvas.addEventListener("compositionstart", (ev) => {
    trace.browser_composition.start = true;
    queueEvent(
      trace,
      surface,
      {
        kind: 10,
        x: 0,
        y: 0,
        button: 0,
        key: 0,
        width: surface.width,
        height: surface.height,
        timestamp_ms: 4,
        text: typeof ev.data === "string" ? ev.data : "",
      },
      ev.type,
    );
  });
  canvas.addEventListener("compositionupdate", (ev) => {
    trace.browser_composition.update = true;
    queueEvent(
      trace,
      surface,
      {
        kind: 11,
        x: 0,
        y: 0,
        button: 0,
        key: 0,
        width: surface.width,
        height: surface.height,
        timestamp_ms: 5,
        text: typeof ev.data === "string" ? ev.data : "",
      },
      ev.type,
    );
  });
  canvas.addEventListener("compositionend", (ev) => {
    trace.browser_composition.commit = true;
    queueEvent(
      trace,
      surface,
      {
        kind: 12,
        x: 0,
        y: 0,
        button: 0,
        key: 0,
        width: surface.width,
        height: surface.height,
        timestamp_ms: 6,
        text: typeof ev.data === "string" ? ev.data : "",
      },
      ev.type,
    );
  });
}
