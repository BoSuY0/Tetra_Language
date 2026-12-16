// Rasterize the Surface draw_batch quad format in physical canvas pixels.
const webBatchVertexWords = 12;
const webBatchQuadBytes = 6 * webBatchVertexWords * 4;

function batchCanvas(source, width, height) {
  const canvas = source.ownerDocument.createElement("canvas");
  canvas.width = width;
  canvas.height = height;
  return canvas;
}

function batchRGB(r, g, b) {
  return `rgb(${r}, ${g}, ${b})`;
}

class WebSurfaceDrawBatch {
  constructor(window, width, height) {
    this.window = window;
    const { canvas, presenter } = window;
    this.layer = presenter.context ? canvas : batchCanvas(canvas, 1, 1);
    this.alpha = batchCanvas(canvas, width, height);
    this.tint = batchCanvas(canvas, 1, 1);
    // Pack repeated glyph/color pairs into one bounded atlas. Oversized and
    // fractional source rectangles still use the exact one-off tint path.
    this.colors = batchCanvas(canvas, Math.min(width, 512), Math.min(height, 512));
    this.colorsContext = this.colors.getContext("2d");
    this.glyphs = new Map();
    this.shelfX = this.shelfY = this.shelfHeight = 0;
    this.context = presenter.context || this.layer.getContext("2d");
    this.alphaContext = this.alpha.getContext("2d");
    this.tintContext = this.tint.getContext("2d");
    webSurfaceCheck(this.context && this.alphaContext && this.tintContext && this.colorsContext,
      "2D batch canvas context unavailable");
  }

  clearColors() {
    this.glyphs.clear();
    this.shelfX = this.shelfY = this.shelfHeight = 0;
    this.colorsContext.clearRect(0, 0, this.colors.width, this.colors.height);
  }

  storeGlyph(key, w, h) {
    if (w + 2 > this.colors.width || h + 2 > this.colors.height) return null;
    if (this.shelfX + w + 2 > this.colors.width) {
      this.shelfX = 0;
      this.shelfY += this.shelfHeight;
      this.shelfHeight = 0;
    }
    if (this.shelfY + h + 2 > this.colors.height || this.glyphs.size >= 1024) {
      this.clearColors();
    }
    const x = this.shelfX + 1, y = this.shelfY + 1;
    this.colorsContext.drawImage(this.tint, 0, 0, w, h, x, y, w, h);
    const position = { x, y };
    this.glyphs.set(key, position);
    this.shelfX += w + 2;
    this.shelfHeight = Math.max(this.shelfHeight, h + 2);
    return position;
  }

  background([, , width, height, x, y, w, h], bytes) {
    this.placement = null;
    if (width < 1 || height < 1 || width > 4096 || height > 4096 ||
      w < 1 || h < 1 || bytes.length !== width * height * 4) return webSurfaceStatus.invalid;
    if (!this.image) this.image = batchCanvas(this.layer, width, height);
    if (this.image.width !== width) this.image.width = width;
    if (this.image.height !== height) this.image.height = height;
    const context = this.image.getContext("2d");
    webSurfaceCheck(context, "2D batch background context unavailable");
    const pixels = new Uint8ClampedArray(bytes.buffer, bytes.byteOffset, bytes.length);
    context.putImageData(new ImageData(pixels, width, height), 0, 0);
    this.placement = { x, y, w, h };
    return webSurfaceStatus.ok;
  }

  present(atlas, background, bytes) {
    const placement = this.placement;
    this.placement = null;
    webSurfaceCheck(bytes.byteOffset % 4 === 0 && bytes.length % webBatchQuadBytes === 0 &&
      bytes.length <= 8192 * webBatchQuadBytes, "2D batch vertices");
    const { width, height } = this.window.canvas;
    const { layer, context: paint } = this;
    webSurfaceCheck(width * height * 4 <= webSurfaceMaxTransfer, "2D batch canvas extent");
    if (layer.width !== width) layer.width = width;
    if (layer.height !== height) layer.height = height;
    if (atlas.pending.length && this.glyphs.size) this.clearColors();
    for (const { x, y, width: w, height: h, pixels } of atlas.pending) {
      this.alphaContext.putImageData(new ImageData(new Uint8ClampedArray(pixels.buffer), w, h),
        x, y);
    }
    atlas.committed(atlas.pending.length);
    paint.globalAlpha = (background & 255) / 255;
    paint.fillStyle = batchRGB(background >>> 24, background >>> 16 & 255, background >>> 8 & 255);
    paint.globalCompositeOperation = "copy";
    paint.fillRect(0, 0, width, height);
    paint.globalCompositeOperation = "source-over";
    if (placement) {
      const { x, y, w, h } = placement;
      paint.globalAlpha = 1;
      paint.drawImage(this.image, x, y, w, h);
    }
    const vertices = new Float32Array(bytes.buffer, bytes.byteOffset, bytes.length / 4);
    for (let base = 0; base < vertices.length; base += 6 * webBatchVertexWords) {
      this.quad(paint, vertices, base, width, height);
    }
    paint.globalAlpha = 1;
    this.window.presenter.batch?.(layer);
    return webSurfaceStatus.ok;
  }

  quad(paint, vertices, base, width, height) {
    const end = base + 2 * webBatchVertexWords;
    const x = (vertices[base] + 1) * width / 2, y = (vertices[base + 1] + 1) * height / 2;
    const w = (vertices[end] - vertices[base]) * width / 2;
    const h = (vertices[end + 1] - vertices[base + 1]) * height / 2;
    const u = vertices[base + 2], v = vertices[base + 3];
    if (w <= 0 || h <= 0 || vertices[base + 7] <= 0) return;
    const color = batchRGB(Math.round(vertices[base + 4] * 255),
      Math.round(vertices[base + 5] * 255), Math.round(vertices[base + 6] * 255));
    paint.globalAlpha = vertices[base + 7];
    if (v >= 0) {
      const sw = (vertices[end + 2] - u) * this.alpha.width;
      const sh = (vertices[end + 3] - v) * this.alpha.height;
      this.glyph(paint, color, u * this.alpha.width, v * this.alpha.height, sw, sh, x, y, w, h);
      return;
    }
    const sx = vertices[base + 8], sy = vertices[base + 9];
    const shapeW = vertices[base + 10], shapeH = vertices[base + 11];
    const radius = Math.max(0, Math.min(-1 - u, shapeW / 2, shapeH / 2));
    paint.fillStyle = color;
    if (radius === 0) {
      const left = Math.max(sx, x), top = Math.max(sy, y);
      const right = Math.min(sx + shapeW, x + w), bottom = Math.min(sy + shapeH, y + h);
      if (right > left && bottom > top) paint.fillRect(left, top, right - left, bottom - top);
      return;
    }
    const eps = 0.001;
    const clipped = x > sx + eps || y > sy + eps || x + w < sx + shapeW - eps ||
      y + h < sy + shapeH - eps;
    if (clipped) {
      paint.save();
      paint.beginPath();
      paint.rect(x, y, w, h);
      paint.clip();
    }
    paint.beginPath();
    paint.roundRect(sx, sy, shapeW, shapeH, radius);
    paint.fill();
    if (clipped) paint.restore();
  }

  glyph(paint, color, sx, sy, sw, sh, x, y, w, h) {
    if (!(sw > 0 && sh > 0 && sx >= 0 && sy >= 0 &&
      sx + sw <= this.alpha.width && sy + sh <= this.alpha.height)) return;
    const tw = Math.ceil(sw), th = Math.ceil(sh);
    const whole = Number.isInteger(sx) && Number.isInteger(sy) && sw === tw && sh === th;
    const key = whole ? `${sx},${sy},${tw},${th},${color}` : null;
    let tile = key && this.glyphs.get(key);
    if (!tile) {
      const { tint, tintContext: temp } = this;
      if (tint.width < tw) tint.width = tw;
      if (tint.height < th) tint.height = th;
      temp.clearRect(0, 0, tw, th);
      temp.drawImage(this.alpha, sx, sy, sw, sh, 0, 0, tw, th);
      temp.globalCompositeOperation = "source-in";
      temp.fillStyle = color;
      temp.fillRect(0, 0, tw, th);
      temp.globalCompositeOperation = "source-over";
      if (key) tile = this.storeGlyph(key, tw, th);
    }
    const image = tile ? this.colors : this.tint;
    const tx = tile?.x || 0, ty = tile?.y || 0;
    const pixelAligned = Math.abs(w - sw) < 0.001 && Math.abs(h - sh) < 0.001 &&
      Math.abs(x - Math.round(x)) < 0.001 && Math.abs(y - Math.round(y)) < 0.001 &&
      sw === tw && sh === th;
    if (pixelAligned) paint.drawImage(image, tx, ty, tw, th, Math.round(x), Math.round(y), tw, th);
    else paint.drawImage(image, tx, ty, tw, th, x, y, w, h);
  }

  close() {
    this.glyphs.clear();
    this.colors.width = this.colors.height = 1;
    if (this.image) this.image.width = this.image.height = 1;
    this.image = this.placement = null;
    if (this.layer !== this.window.canvas) this.layer.width = this.layer.height = 1;
    this.alpha.width = this.alpha.height = 1;
    this.tint.width = this.tint.height = 1;
  }
}
