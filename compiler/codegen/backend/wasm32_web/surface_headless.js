function readUTF8(instance, ptr, len) {
  const view = memoryView(instance);
  const start = ptr >>> 0;
  const end = (ptr + len) >>> 0;
  return new TextDecoder().decode(view.subarray(start, end));
}

function createSurfaceHost(instanceRef) {
  const surfaces = new Map();
  let nextHandle = 1;
  let clipboard = new Uint8Array([84, 101, 116]);
  return {
    __tetra_surface_open(titlePtr, titleLen, width, height) {
      const instance = instanceRef.instance;
      const title = instance ? readUTF8(instance, titlePtr | 0, titleLen | 0) : "";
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
      const instance = instanceRef.instance;
      const surface = surfaces.get(handle | 0);
      if (!surface || !instance || (eventLen | 0) < 9) {
        return 0;
      }
      const view = new DataView(instance.exports.memory.buffer);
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
      const instance = instanceRef.instance;
      if (!surfaces.has(handle | 0) || !instance || (textLen | 0) < 2) {
        return 0;
      }
      const view = memoryView(instance);
      const start = textPtr >>> 0;
      if (start + 2 > view.length) {
        return 0;
      }
      view[start] = 79;
      view[start + 1] = 75;
      return 2;
    },
    __tetra_surface_clipboard_write_text(handle, textPtr, textLen) {
      const instance = instanceRef.instance;
      if (!surfaces.has(handle | 0) || !instance || (textLen | 0) < 0) {
        return 0;
      }
      const view = memoryView(instance);
      const start = textPtr >>> 0;
      const len = textLen | 0;
      if (start + len > view.length) {
        return 0;
      }
      clipboard = new Uint8Array(view.subarray(start, start + len));
      return len;
    },
    __tetra_surface_clipboard_read_text_into(handle, textPtr, textLen) {
      const instance = instanceRef.instance;
      if (!surfaces.has(handle | 0) || !instance) {
        return 0;
      }
      const view = memoryView(instance);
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
      const instance = instanceRef.instance;
      if (!surfaces.has(handle | 0) || !instance || (eventLen | 0) < 4) {
        return 0;
      }
      const view = new DataView(instance.exports.memory.buffer);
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
        pixelsPtr: pixelsPtr | 0, pixelsLen: pixelsLen | 0, stride: stride | 0
      };
      return 0;
    },
    __tetra_surface_now_ms() {
      const now = globalThis.performance && typeof globalThis.performance.now === "function"
        ? Math.floor(globalThis.performance.now()) : 0;
      return Math.max(0, Math.min(2147483647, now)) | 0;
    },
    __tetra_surface_request_redraw(handle) {
      return surfaces.has(handle | 0) ? 0 : 1;
    },
  };
}
