const TETRA_TEXT_RUNTIME_MAX_BYTES = 64 * 1024 * 1024;
const TETRA_TEXT_BRIDGE_MAX_BYTES = 8 * 1024 * 1024;
const TETRA_ASSET_BRIDGE_MAX_BYTES = 40 * 1024 * 1024;
const TETRA_ASSET_INPUT_MAX_BYTES = 16 * 1024 * 1024;
const TETRA_ASSET_OUTPUT_MAX_BYTES = 16 * 1024 * 1024;
const TETRA_TEXT_FONT_MAX_BYTES = 6 * 1024 * 1024;
const TETRA_TEXT_INPUT_MAX_BYTES = 1024 * 1024;
const TETRA_TEXT_SHAPE_OUTPUT_MAX_BYTES = 1024 * 1024;
const TETRA_TEXT_RASTER_OUTPUT_MAX_BYTES = 1024 * 1024;

function surfaceV2TextImportUsed(module) {
  const names = new Set([
    "__tetra_surface_v2_text_capabilities",
    "__tetra_surface_v2_register_font_pack",
    "__tetra_surface_v2_register_font",
    "__tetra_surface_v2_release_font",
    "__tetra_surface_v2_shape_utf8",
    "__tetra_surface_v2_raster_glyph",
    "__tetra_surface_v2_allocation_snapshot",
    "__tetra_surface_v2_asset_capabilities",
    "__tetra_surface_v2_asset_sha256",
    "__tetra_surface_v2_asset_probe",
    "__tetra_surface_v2_asset_decode",
  ]);
  return WebAssembly.Module.imports(module).some((entry) =>
    entry.module === "tetra_surface_runtime_v2" && names.has(entry.name));
}

function createSurfaceV2WASI(runtimeRef) {
  const badFileDescriptor = () => 8;
  return {
    environ_sizes_get(countPtr, sizePtr) {
      const instance = runtimeRef.instance;
      if (!instance) throw new Error("tetra Surface v2: text runtime is not initialized");
      const view = new DataView(instance.exports.memory.buffer);
      view.setUint32(countPtr >>> 0, 0, true);
      view.setUint32(sizePtr >>> 0, 0, true);
      return 0;
    },
    environ_get() { return 0; },
    fd_close: badFileDescriptor,
    fd_fdstat_get: badFileDescriptor,
    fd_fdstat_set_flags: badFileDescriptor,
    fd_prestat_get: badFileDescriptor,
    fd_prestat_dir_name: badFileDescriptor,
    fd_read: badFileDescriptor,
    fd_seek: badFileDescriptor,
    fd_write: badFileDescriptor,
    path_open: badFileDescriptor,
    proc_exit(code) {
      throw new Error("tetra Surface v2: text runtime exited with " + (code | 0));
    },
  };
}

async function loadSurfaceV2TextRuntime(runtimeURL) {
  const response = await fetch(runtimeURL);
  if (!response.ok) {
    throw new Error("tetra Surface v2: text runtime fetch failed: " + response.status);
  }
  const bytes = await response.arrayBuffer();
  const digest = await sha256Hex(bytes);
  if (digest !== TETRA_TEXT_RUNTIME_SHA256) {
    throw new Error("tetra Surface v2: text runtime SHA-256 mismatch: " + digest);
  }
  const module = await WebAssembly.compile(bytes);
  const allowedWASI = new Set([
    "environ_get", "environ_sizes_get", "fd_close", "fd_fdstat_get",
    "fd_fdstat_set_flags", "fd_prestat_get", "fd_prestat_dir_name",
    "fd_read", "fd_seek", "fd_write", "path_open", "proc_exit",
  ]);
  for (const entry of WebAssembly.Module.imports(module)) {
    if (entry.module !== "wasi_snapshot_preview1" || entry.kind !== "function" ||
      !allowedWASI.has(entry.name)) {
      throw new Error("tetra Surface v2: forbidden text runtime import " + entry.module + "." +
        entry.name);
    }
  }
  const runtimeRef = { instance: null };
  const instance = await WebAssembly.instantiate(module, {
    wasi_snapshot_preview1: createSurfaceV2WASI(runtimeRef),
  });
  runtimeRef.instance = instance;
  const exports = instance.exports;
  if (!(exports.memory instanceof WebAssembly.Memory)) {
    throw new Error("tetra Surface v2: text runtime missing memory export");
  }
  if (exports.memory.buffer.byteLength > TETRA_TEXT_RUNTIME_MAX_BYTES) {
    throw new Error("tetra Surface v2: support runtime exceeds the 64 MiB memory governor");
  }
  const required = [
    "__tetra_surface_v2_text_capabilities",
    "__tetra_surface_v2_text_alloc", "__tetra_surface_v2_text_free",
    "__tetra_surface_v2_register_font_pack", "__tetra_surface_v2_register_font",
      "__tetra_surface_v2_release_font",
    "__tetra_surface_v2_shape_utf8", "__tetra_surface_v2_raster_glyph",
    "__tetra_surface_v2_allocation_snapshot",
    "__tetra_surface_v2_asset_capabilities", "__tetra_surface_v2_asset_sha256",
    "__tetra_surface_v2_asset_probe", "__tetra_surface_v2_asset_decode",
  ];
  for (const name of required) {
    if (typeof exports[name] !== "function") {
      throw new Error("tetra Surface v2: text runtime missing function export " + name);
    }
  }
  if ((exports.__tetra_surface_v2_text_capabilities() | 0) !== 7) {
    throw new Error("tetra Surface v2: text runtime capability mismatch");
  }
  if ((exports.__tetra_surface_v2_asset_capabilities() | 0) !== 15) {
    throw new Error("tetra Surface v2: asset runtime capability mismatch");
  }
  return instance;
}

function checkedSurfaceV2Bytes(instance, ptr, len, limit) {
  ptr |= 0; len |= 0;
  if (ptr < 0 || len < 0 || len > limit) return null;
  const view = memoryView(instance);
  const end = ptr + len;
  if (end < ptr || end > view.byteLength) return null;
  return view.subarray(ptr, end);
}

function surfaceV2BridgeRequestFits(limit, ...lengths) {
  let total = 0;
  for (const length of lengths) {
    if (!Number.isSafeInteger(length) || length < 0 || length > limit - total) return false;
    total += length;
  }
  return true;
}

function createSurfaceRuntimeV2(instanceRef, textRuntime) {
  const requireTextRuntime = () => {
    if (!textRuntime) throw new Error("tetra Surface v2: text runtime was not loaded");
    if (textRuntime.exports.memory.buffer.byteLength > TETRA_TEXT_RUNTIME_MAX_BYTES) {
      throw new Error("tetra Surface v2: support runtime exceeded the 64 MiB memory governor");
    }
    return textRuntime.exports;
  };
  const allocate = (exports, bytes) => {
    return exports.__tetra_surface_v2_text_alloc(Math.max(1, bytes | 0)) >>> 0;
  };
  let allocationSnapshotCopy = 0;
  return {
    __tetra_surface_v2_abi_version() {
      return 2;
    },
    __tetra_surface_v2_text_capabilities() {
      return requireTextRuntime().__tetra_surface_v2_text_capabilities() | 0;
    },
    __tetra_surface_v2_register_font_pack(packID, outHandlePtr) {
      const app = instanceRef.instance;
      const outHandle = app && checkedSurfaceV2Bytes(app, outHandlePtr, 4, 4);
      if (!outHandle) return 1;
      const runtime = requireTextRuntime();
      if (typeof runtime.__tetra_surface_v2_register_font_pack !== "function") return 8;
      let handleCopy = 0;
      try {
        handleCopy = allocate(runtime, 4);
        if (!handleCopy) return 7;
        new DataView(runtime.memory.buffer).setInt32(handleCopy, 0, true);
        const status = runtime.__tetra_surface_v2_register_font_pack(packID | 0, handleCopy) | 0;
        if (status === 0) outHandle.set(new Uint8Array(runtime.memory.buffer, handleCopy, 4), 0);
        return status;
      } finally {
        if (handleCopy) runtime.__tetra_surface_v2_text_free(handleCopy);
      }
    },
    __tetra_surface_v2_register_font(fontPtr, fontLen, faceIndex, flags, outHandlePtr) {
      const app = instanceRef.instance;
      const font = app && checkedSurfaceV2Bytes(app, fontPtr, fontLen, TETRA_TEXT_FONT_MAX_BYTES);
      const outHandle = app && checkedSurfaceV2Bytes(app, outHandlePtr, 4, 4);
      if (!font || !outHandle || !surfaceV2BridgeRequestFits(TETRA_TEXT_BRIDGE_MAX_BYTES,
        font.length, 4)) return 1;
      const runtime = requireTextRuntime();
      let fontCopy = 0;
      let handleCopy = 0;
      try {
        fontCopy = allocate(runtime, font.length);
        handleCopy = allocate(runtime, 4);
        if (!fontCopy || !handleCopy) return 7;
        new Uint8Array(runtime.memory.buffer, fontCopy, font.length).set(font);
        new DataView(runtime.memory.buffer).setInt32(handleCopy, 0, true);
        const status = runtime.__tetra_surface_v2_register_font(fontCopy, font.length,
          faceIndex | 0, flags | 0, handleCopy) | 0;
        if (status === 0) outHandle.set(new Uint8Array(runtime.memory.buffer, handleCopy, 4), 0);
        return status;
      } finally {
        if (handleCopy) runtime.__tetra_surface_v2_text_free(handleCopy);
        if (fontCopy) runtime.__tetra_surface_v2_text_free(fontCopy);
      }
    },
    __tetra_surface_v2_release_font(handle) {
      return requireTextRuntime().__tetra_surface_v2_release_font(handle | 0) | 0;
    },
    __tetra_surface_v2_allocation_snapshot(outPtr, outWordCap) {
      const outputWords = outWordCap | 0;
      if (outputWords < 4) return 4;
      const app = instanceRef.instance;
      const output = app && checkedSurfaceV2Bytes(app, outPtr, 16, 16);
      if (!output) return 1;
      const runtime = requireTextRuntime();
      if (!allocationSnapshotCopy) allocationSnapshotCopy = allocate(runtime, 16);
      if (!allocationSnapshotCopy) return 7;
      const status = runtime.__tetra_surface_v2_allocation_snapshot(allocationSnapshotCopy, 4) | 0;
      if (status === 0) {
        output.set(new Uint8Array(runtime.memory.buffer, allocationSnapshotCopy, 16), 0);
      }
      return status;
    },
    __tetra_surface_v2_shape_utf8(handle, textPtr, textLen, styleWord, outPtr, outWordCap,
      requiredPtr, flags) {
      const app = instanceRef.instance;
      const outputWords = outWordCap | 0;
      const outputBytes = outputWords >= 0 &&
        outputWords <= TETRA_TEXT_SHAPE_OUTPUT_MAX_BYTES / 4 ? outputWords * 4 : -1;
      const text = app && checkedSurfaceV2Bytes(app, textPtr, textLen, TETRA_TEXT_INPUT_MAX_BYTES);
      const output = app && outputBytes >= 0 && checkedSurfaceV2Bytes(app, outPtr, outputBytes,
        TETRA_TEXT_SHAPE_OUTPUT_MAX_BYTES);
      const required = app && checkedSurfaceV2Bytes(app, requiredPtr, 4, 4);
      if (!text || !output || !required ||
        !surfaceV2BridgeRequestFits(TETRA_TEXT_BRIDGE_MAX_BYTES, text.length, outputBytes,
        4)) return 1;
      const runtime = requireTextRuntime();
      let textCopy = 0;
      let outputCopy = 0;
      let requiredCopy = 0;
      try {
        textCopy = allocate(runtime, text.length);
        outputCopy = allocate(runtime, outputBytes);
        requiredCopy = allocate(runtime, 4);
        if (!textCopy || !outputCopy || !requiredCopy) return 7;
        if (text.length > 0) new Uint8Array(runtime.memory.buffer, textCopy, text.length).set(text);
        new DataView(runtime.memory.buffer).setInt32(requiredCopy, 0, true);
        const status = runtime.__tetra_surface_v2_shape_utf8(handle | 0, textCopy, text.length,
          styleWord | 0, outputCopy, outputWords, requiredCopy, flags | 0) | 0;
        if (status === 0 || status === 4) {
          const requiredWords = new DataView(runtime.memory.buffer).getInt32(requiredCopy, true);
          if (requiredWords < 0 || (status === 0 && requiredWords > outputWords)) return 7;
          required.set(new Uint8Array(runtime.memory.buffer, requiredCopy, 4), 0);
          const written = requiredWords * 4;
          if (status === 0 && written > 0) {
            output.set(new Uint8Array(runtime.memory.buffer, outputCopy, written), 0);
          }
        }
        return status;
      } finally {
        if (requiredCopy) runtime.__tetra_surface_v2_text_free(requiredCopy);
        if (outputCopy) runtime.__tetra_surface_v2_text_free(outputCopy);
        if (textCopy) runtime.__tetra_surface_v2_text_free(textCopy);
      }
    },
    __tetra_surface_v2_raster_glyph(handle, glyphID, size26_6, pixelsPtr, pixelCap, metricsPtr,
      metricCap, requiredPtr) {
      const app = instanceRef.instance;
      const pixelBytes = pixelCap | 0;
      const pixels = app && checkedSurfaceV2Bytes(app, pixelsPtr, pixelBytes,
        TETRA_TEXT_RASTER_OUTPUT_MAX_BYTES);
      const metricWords = metricCap | 0;
      const metricBytes = metricWords >= 0 && metricWords <= 1024 ? metricWords * 4 : -1;
      const metrics = app && metricBytes >= 0 && checkedSurfaceV2Bytes(app, metricsPtr,
        metricBytes, 4096);
      const required = app && checkedSurfaceV2Bytes(app, requiredPtr, 4, 4);
      if (!pixels || !metrics || !required ||
        !surfaceV2BridgeRequestFits(TETRA_TEXT_BRIDGE_MAX_BYTES, pixelBytes, metricBytes,
        4)) return 1;
      const runtime = requireTextRuntime();
      let pixelsCopy = 0;
      let metricsCopy = 0;
      let requiredCopy = 0;
      try {
        pixelsCopy = allocate(runtime, pixelBytes);
        metricsCopy = allocate(runtime, metricBytes);
        requiredCopy = allocate(runtime, 4);
        if (!pixelsCopy || !metricsCopy || !requiredCopy) return 7;
        new DataView(runtime.memory.buffer).setInt32(requiredCopy, 0, true);
        const status = runtime.__tetra_surface_v2_raster_glyph(handle | 0, glyphID | 0,
          size26_6 | 0, pixelsCopy, pixelBytes, metricsCopy, metricWords, requiredCopy) | 0;
        if (status === 0 || status === 4) {
          const requiredBytes = new DataView(runtime.memory.buffer).getInt32(requiredCopy, true);
          if (requiredBytes < 0 || (status === 0 && requiredBytes > pixelBytes)) return 7;
          required.set(new Uint8Array(runtime.memory.buffer, requiredCopy, 4), 0);
          if (metricBytes > 0) {
            metrics.set(new Uint8Array(runtime.memory.buffer, metricsCopy, metricBytes), 0);
          }
          if (status === 0 && requiredBytes > 0) {
            pixels.set(new Uint8Array(runtime.memory.buffer, pixelsCopy, requiredBytes), 0);
          }
        }
        return status;
      } finally {
        if (requiredCopy) runtime.__tetra_surface_v2_text_free(requiredCopy);
        if (metricsCopy) runtime.__tetra_surface_v2_text_free(metricsCopy);
        if (pixelsCopy) runtime.__tetra_surface_v2_text_free(pixelsCopy);
      }
    },
    __tetra_surface_v2_asset_capabilities() {
      return requireTextRuntime().__tetra_surface_v2_asset_capabilities() | 0;
    },
    __tetra_surface_v2_asset_sha256(bytesPtr, bytesLen, outPtr, outWordCap) {
      const app = instanceRef.instance;
      const encoded = app && checkedSurfaceV2Bytes(app, bytesPtr, bytesLen,
        TETRA_ASSET_INPUT_MAX_BYTES);
      const outputWords = outWordCap | 0;
      const output = app && outputWords >= 8 && checkedSurfaceV2Bytes(app, outPtr, 32, 32);
      if (!encoded || !output || !surfaceV2BridgeRequestFits(TETRA_ASSET_BRIDGE_MAX_BYTES,
        encoded.length, 32)) return 1;
      const runtime = requireTextRuntime();
      let encodedCopy = 0;
      let outputCopy = 0;
      try {
        encodedCopy = allocate(runtime, encoded.length);
        outputCopy = allocate(runtime, 32);
        if (!encodedCopy || !outputCopy) return 6;
        if (encoded.length > 0) {
          new Uint8Array(runtime.memory.buffer, encodedCopy, encoded.length).set(encoded);
        }
        const status = runtime.__tetra_surface_v2_asset_sha256(encodedCopy, encoded.length,
          outputCopy, outputWords) | 0;
        if (status === 0) output.set(new Uint8Array(runtime.memory.buffer, outputCopy, 32), 0);
        return status;
      } finally {
        if (outputCopy) runtime.__tetra_surface_v2_text_free(outputCopy);
        if (encodedCopy) runtime.__tetra_surface_v2_text_free(encodedCopy);
      }
    },
    __tetra_surface_v2_asset_probe(bytesPtr, bytesLen, format, maxInput, maxWidth, maxHeight,
      maxDecoded, maxMillis, infoPtr, infoWordCap) {
      const app = instanceRef.instance;
      const encoded = app && checkedSurfaceV2Bytes(app, bytesPtr, bytesLen,
        TETRA_ASSET_INPUT_MAX_BYTES);
      const infoWords = infoWordCap | 0;
      const info = app && checkedSurfaceV2Bytes(app, infoPtr, 24, 24);
      if (!encoded || !info || !surfaceV2BridgeRequestFits(TETRA_ASSET_BRIDGE_MAX_BYTES,
        encoded.length, 24)) return 1;
      const runtime = requireTextRuntime();
      let encodedCopy = 0;
      let infoCopy = 0;
      try {
        encodedCopy = allocate(runtime, encoded.length);
        infoCopy = allocate(runtime, 24);
        if (!encodedCopy || !infoCopy) return 6;
        if (encoded.length > 0) {
          new Uint8Array(runtime.memory.buffer, encodedCopy, encoded.length).set(encoded);
        }
        const status = runtime.__tetra_surface_v2_asset_probe(encodedCopy, encoded.length,
          format | 0, maxInput | 0, maxWidth | 0, maxHeight | 0, maxDecoded | 0, maxMillis | 0,
          infoCopy, infoWords) | 0;
        if (status === 0) info.set(new Uint8Array(runtime.memory.buffer, infoCopy, 24), 0);
        return status;
      } finally {
        if (infoCopy) runtime.__tetra_surface_v2_text_free(infoCopy);
        if (encodedCopy) runtime.__tetra_surface_v2_text_free(encodedCopy);
      }
    },
    __tetra_surface_v2_asset_decode(bytesPtr, bytesLen, format, maxInput, maxWidth, maxHeight,
      maxDecoded, maxMillis, pixelsPtr, pixelCap, infoPtr, infoWordCap, requiredPtr,
      requiredWordCap) {
      const app = instanceRef.instance;
      const encoded = app && checkedSurfaceV2Bytes(app, bytesPtr, bytesLen,
        TETRA_ASSET_INPUT_MAX_BYTES);
      const pixelBytes = pixelCap | 0;
      const pixels = app && checkedSurfaceV2Bytes(app, pixelsPtr, pixelBytes,
        TETRA_ASSET_OUTPUT_MAX_BYTES);
      const infoWords = infoWordCap | 0;
      const info = app && checkedSurfaceV2Bytes(app, infoPtr, 24, 24);
      const requiredWords = requiredWordCap | 0;
      const required = app && checkedSurfaceV2Bytes(app, requiredPtr, 4, 4);
      if (!encoded || !pixels || !info || !required ||
        !surfaceV2BridgeRequestFits(TETRA_ASSET_BRIDGE_MAX_BYTES, encoded.length, pixelBytes, 24,
        4)) return 1;
      const runtime = requireTextRuntime();
      let encodedCopy = 0;
      let pixelsCopy = 0;
      let infoCopy = 0;
      let requiredCopy = 0;
      try {
        encodedCopy = allocate(runtime, encoded.length);
        pixelsCopy = allocate(runtime, pixelBytes);
        infoCopy = allocate(runtime, 24);
        requiredCopy = allocate(runtime, 4);
        if (!encodedCopy || !pixelsCopy || !infoCopy || !requiredCopy) return 6;
        if (encoded.length > 0) {
          new Uint8Array(runtime.memory.buffer, encodedCopy, encoded.length).set(encoded);
        }
        new DataView(runtime.memory.buffer).setInt32(requiredCopy, 0, true);
        const status = runtime.__tetra_surface_v2_asset_decode(encodedCopy, encoded.length,
          format | 0, maxInput | 0, maxWidth | 0, maxHeight | 0, maxDecoded | 0, maxMillis | 0,
          pixelsCopy, pixelBytes, infoCopy, infoWords, requiredCopy, requiredWords) | 0;
        if (status === 0 || status === 4) {
          const requiredBytes = new DataView(runtime.memory.buffer).getInt32(requiredCopy, true);
          if (requiredBytes < 0 || requiredBytes > TETRA_ASSET_OUTPUT_MAX_BYTES ||
            (status === 0 && requiredBytes > pixelBytes)) return 6;
          info.set(new Uint8Array(runtime.memory.buffer, infoCopy, 24), 0);
          required.set(new Uint8Array(runtime.memory.buffer, requiredCopy, 4), 0);
          if (status === 0 && requiredBytes > 0) {
            pixels.set(new Uint8Array(runtime.memory.buffer, pixelsCopy, requiredBytes), 0);
          }
        }
        return status;
      } finally {
        if (requiredCopy) runtime.__tetra_surface_v2_text_free(requiredCopy);
        if (infoCopy) runtime.__tetra_surface_v2_text_free(infoCopy);
        if (pixelsCopy) runtime.__tetra_surface_v2_text_free(pixelsCopy);
        if (encodedCopy) runtime.__tetra_surface_v2_text_free(encodedCopy);
      }
    },
    // WebGPU presentation is owned by Surface Host v2. Vulkan is never
    // advertised or emulated in the app runtime; these target stubs keep
    // one portable presenter source fail-closed without touching outputs.
    __tetra_surface_v2_vulkan_abi_version() { return 0; },
    __tetra_surface_v2_vulkan_probe() { return 8; },
    __tetra_surface_v2_vulkan_device_create() { return 8; },
    __tetra_surface_v2_vulkan_device_destroy() { return 8; },
    __tetra_surface_v2_vulkan_submit_empty() { return 8; },
    __tetra_surface_v2_vulkan_shader_probe() { return 8; },
    __tetra_surface_v2_vulkan_compute_probe() { return 8; },
    __tetra_surface_v2_vulkan_fill_bgra() { return 8; },
    __tetra_surface_v2_vulkan_fill_bgra_batch() { return 8; },
    __tetra_surface_v2_vulkan_stats() { return 8; },
  };
}
