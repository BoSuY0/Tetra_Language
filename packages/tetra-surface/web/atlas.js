const webAtlasWords = 16;
const webTextShapeWords = 6;
const webTextMetricsBytes = 32;
const webTextInsufficient = 4;
const webCaptionLimit = 128 * 1024;
const webBuiltinFont = "tetra://fonts/common";

// The atlas uses the same authenticated HarfBuzz and FreeType sidecar as Surface text.
class WebSurfaceTextAtlas {
  constructor(resource, capacity, runtime, memoryLimit, graph = null) {
    webSurfaceCheck(capacity > 0 && capacity <= 4096, "glyph atlas capacity");
    this.graph = graph;
    this.resource = resource;
    this.capacity = capacity;
    this.runtime = runtime;
    this.memoryLimit = memoryLimit;
    this.fonts = [];
    this.glyphs = new Map();
    this.captions = new Map();
    this.captionBytes = 0;
    this.pending = [];
    this.x = 1;
    this.y = 1;
    this.row = 0;
  }

  using(bytes, action) {
    const runtime = this.runtime;
    const ptr = runtime.__tetra_surface_v2_text_alloc(bytes) >>> 0;
    if (!ptr) return webSurfaceStatus.limit;
    try {
      webSurfaceCheck(runtime.memory.buffer.byteLength <= this.memoryLimit, "text runtime budget");
      return action(ptr);
    } finally {
      runtime.__tetra_surface_v2_text_free(ptr);
    }
  }

  words(ptr, count) {
    return webSurfaceWords(new Uint8Array(this.runtime.memory.buffer, ptr, count * 4));
  }

  font(face, size, name) {
    if (face !== 0 || webSurfaceDecode.decode(name) !== webBuiltinFont) {
      return webSurfaceStatus.unavailable;
    }
    webSurfaceCheck(size > 0 && size <= 1024 && this.fonts.length < 16, "atlas font descriptor");
    return this.using(4, result => {
      const status = this.runtime.__tetra_surface_v2_register_font_pack(1, result);
      if (status !== 0) return webSurfaceStatus.unavailable;
      const id = this.fonts.length;
      this.fonts.push({ handle: this.words(result, 1)[0], size: size * 64 });
      return id;
    });
  }

  shape(id, direction, bytes, output, caption = false) {
    const font = this.fonts[id];
    const rowBytes = webAtlasWords * 4;
    const rows = Math.min(4096, output.length / rowBytes);
    webSurfaceCheck(font && direction >= 0 && direction <= 2 && bytes.length <= 262144 &&
      output.length % rowBytes === 0 && output.byteOffset % 4 === 0, "atlas shape request");
    if (!bytes.length) return 0;
    // Atlas tiles are append-only. Cache only short, explicitly public labels.
    // Use exact bytes (including a potential BOM), not decoded or normalized text.
    let key;
    if (caption && rows && bytes.length <= 96) {
      key = id + ":" + direction + ":" + String.fromCharCode(...bytes);
      const run = this.captions.get(key);
      if (run) {
        if (run.length > output.length) return webSurfaceStatus.limit;
        this.captions.delete(key);
        this.captions.set(key, run);
        output.set(run);
        return run.length / rowBytes;
      }
    }
    const inputBytes = (bytes.length + 3) & ~3;
    const shapeWords = rows * webTextShapeWords;
    return this.using(inputBytes + 4 * (1 + shapeWords), ptr => {
      const required = ptr + inputBytes;
      const glyphs = required + 4;
      new Uint8Array(this.runtime.memory.buffer, ptr, bytes.length).set(bytes);
      const status = this.runtime.__tetra_surface_v2_shape_utf8(font.handle, ptr, bytes.length,
        font.size | direction << 20, rows ? glyphs : 0, shapeWords, required, 0);
      const words = this.words(required, 1)[0];
      if (status === webTextInsufficient) {
        return rows ? webSurfaceStatus.limit : words / webTextShapeWords;
      }
      if (status !== 0) return webSurfaceStatus.invalid;
      webSurfaceCheck(words >= 0 && words <= shapeWords && words % webTextShapeWords === 0,
        "atlas shaped glyph count");
      const shaped = this.words(glyphs, words);
      const view = new DataView(output.buffer, output.byteOffset, output.length);
      for (let i = 0; i < shaped.length; i += webTextShapeWords) {
        const [glyph, cluster, xa, ya, xo, yo] = shaped.slice(i, i + webTextShapeWords);
        const tile = this.tile(id, font, glyph);
        if (typeof tile === "number") return tile;
        const { x, y, width, height, left, top } = tile;
        const row = [glyph, cluster, xa, -ya, xo, -yo, x, y, width, height, left, top,
          left + width * 64, top + height * 64, 0, id];
        const offset = i / webTextShapeWords * rowBytes;
        for (const [field, value] of row.entries()) view.setInt32(offset + field * 4, value, true);
      }
      const count = words / webTextShapeWords;
      if (key && count > 0 && count <= 64) {
        // Never retain a view into application memory across frames or memory growth.
        const run = new Uint8Array(output.subarray(0, count * rowBytes));
        const cost = run.length + 2 * key.length;
        while (this.captions.size >= 128 || this.captionBytes + cost > webCaptionLimit) {
          const oldest = this.captions.keys().next().value;
          this.captionBytes -= this.captions.get(oldest).length + 2 * oldest.length;
          this.captions.delete(oldest);
        }
        this.captions.set(key, run);
        this.captionBytes += cost;
      }
      return count;
    });
  }

  tile(id, font, glyph) {
    const key = id + ":" + glyph;
    const cached = this.glyphs.get(key);
    if (cached) return cached;
    if (this.glyphs.size >= this.capacity) return webSurfaceStatus.limit;
    const runtime = this.runtime;
    const tile = this.using(webTextMetricsBytes + 4, metrics => {
      const required = metrics + webTextMetricsBytes;
      const raster = (ptr, size) => runtime.__tetra_surface_v2_raster_glyph(
        font.handle, glyph, font.size, ptr, size, metrics, 8, required);
      const status = raster(0, 0);
      if (status !== 0 && status !== webTextInsufficient) return webSurfaceStatus.deviceError;
      const [width, height, stride, bearingX, bearingY] = this.words(metrics, 8);
      const left = bearingX * 64, top = -bearingY * 64;
      if (!width || !height) return { x: 0, y: 0, width: 0, height: 0, left, top };
      const size = this.words(required, 1)[0];
      if (width < 0 || height < 0 || width > this.resource.width || height > this.resource.height ||
        stride < width || size !== height * stride || size > webSurfaceMaxTransfer) {
        return webSurfaceStatus.limit;
      }
      return this.using(size, coverage => {
        if (raster(coverage, size) !== 0) return webSurfaceStatus.deviceError;
        const alpha = new Uint8Array(runtime.memory.buffer, coverage, size);
        return this.place(alpha, width, height, stride, left, top);
      });
    });
    if (typeof tile !== "number") this.glyphs.set(key, tile);
    return tile;
  }

  place(alpha, width, height, stride, left, top) {
    let { x, y, row } = this;
    if (x + width + 1 > this.resource.width) {
      x = 1;
      y += row;
      row = 0;
    }
    if (x + width + 1 > this.resource.width || y + height + 1 > this.resource.height) {
      return webSurfaceStatus.limit;
    }
    const pixels = new Uint8Array(width * height * 4);
    pixels.fill(255);
    for (let j = 0; j < height; j++) {
      for (let i = 0; i < width; i++) pixels[(j * width + i) * 4 + 3] = alpha[j * stride + i];
    }
    this.pending.push({ x, y, width, height, pixels, row: width * 4 });
    Object.assign(this, { x: x + width + 2, y, row: Math.max(row, height + 2) });
    return { x, y, width, height, left, top };
  }

  flush() {
    const frame = this.graph?.frame;
    webSurfaceCheck(frame, "atlas flush without a graph frame");
    const tiles = this.pending.slice(frame.atlases.get(this) || 0);
    this.graph.reserveFrameBytes(tiles.reduce((total, tile) => total + tile.pixels.length, 0));
    const texture = this.resource.allocation.texture;
    for (const tile of tiles) frame.uploads.push({ ...tile, texture });
    frame.atlases.set(this, this.pending.length);
    return webSurfaceStatus.ok;
  }

  committed(count) { this.pending.splice(0, count); }

  close() {
    for (const font of this.fonts) this.runtime.__tetra_surface_v2_release_font(font.handle);
    this.fonts.length = 0;
    this.pending.length = 0;
    this.glyphs.clear();
    this.captions.clear();
    this.captionBytes = 0;
  }
}
