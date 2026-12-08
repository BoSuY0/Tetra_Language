package wasm32_web

// surfaceHostV2BrowserBridgeSource is presentation and browser-input glue. The
// canonical CPU baseline remains in Tetra and writes BGRA pixels into the
// caller-owned framebuffer. A lazy WebGPU device may consume only its bounded,
// independently validated subset of the same canonical DisplayList.
func surfaceHostV2BrowserBridgeSource() string {
	return `const SURFACE_HOST_V2_PACKET_MAGIC = 843600724;
const SURFACE_HOST_V2_DAMAGE_MAGIC = 843924564;
const SURFACE_HOST_V2_EVENT_MAGIC = 844125765;
const SURFACE_HOST_V2_VERSION = 2;
const SURFACE_HOST_V2_HEADER_BYTES = 256;
const SURFACE_HOST_V2_MAX_PACKET_BYTES = 16 * 1024 * 1024;

export function createSurfaceHostV2BrowserBridge(instanceRef, options) {
  const PACKET_MAGIC = 843600724;
  const DAMAGE_MAGIC = 843924564;
  const RESOURCE_MAGIC = 844256084;
  const STATUS_OK = 0, STATUS_CAPACITY = 1, STATUS_INVALID = 2;
  const STATUS_STATE = 6, STATUS_UNSUPPORTED = 8, STATUS_BUSY = 9;
  const MAX_OWNED_FRAME_BYTES = 64 * 1024 * 1024;
  const MAX_SETTINGS_BYTES = 64 * 1024;
  const windows = new Map();
  const resources = new Map();
  const encoder = new TextEncoder();
  let nextWindow = 1, nextResource = 1, eventSequence = 1, eventSerial = 1, resourceBytes = 0;
  let activeOwnedFrameBytes = 0;
  let applicationStepPending = false;
  let webGPUState = "cpu", webGPUStreak = 0, webGPUDevice = null, webGPUDiagnostic = "", webGPUBlocked = false;
  let webGPUDecodeStage = "";
  let webGPUFormat = "", webGPUShaderModule = null, webGPUFillPipeline = null, webGPUCompositePipeline = null;
  const freeFrameBlocks = [];
  let clipboard = new Uint8Array(0);

  const app = () => instanceRef.instance;
  const monotonicTimestampMS = () => globalThis.performance && typeof globalThis.performance.now === "function"
    ? globalThis.performance.now() : Date.now();
  const emitFrameTiming = (phase) => {
    if (!options || typeof options.frameTimingSink !== "function") return;
    const timestamp = monotonicTimestampMS();
    try { options.frameTimingSink(phase, timestamp); } catch (_) {}
  };
  const emitWebGPUState = () => {
    if (!options || typeof options.gpuStateSink !== "function") return;
    try { options.gpuStateSink({ state: webGPUState, diagnostic: webGPUDiagnostic }); } catch (_) {}
  };
  const fallbackWebGPU = (diagnostic) => {
    for (const window of windows.values()) {
      if (window.gpuCanvas && window.gpuCanvas.style) window.gpuCanvas.style.display = "none";
      if (window.canvas && window.canvas.style) window.canvas.style.display = window.cpuDisplay === null ? "" : window.cpuDisplay;
      window.gpuVisible = false;
    }
    webGPUDevice = null;
    webGPUShaderModule = null;
    webGPUFillPipeline = null;
    webGPUCompositePipeline = null;
    webGPUStreak = 0;
    webGPUBlocked = true;
    webGPUDiagnostic = String(diagnostic || "WebGPU unavailable");
    webGPUState = "device-lost";
    emitWebGPUState();
    webGPUState = "cpu";
    emitWebGPUState();
  };
  const beginWebGPUProbe = () => {
    if (webGPUState !== "cpu") return;
    const gpu = globalThis.navigator && globalThis.navigator.gpu;
    if (!gpu || typeof gpu.requestAdapter !== "function") { fallbackWebGPU("WebGPU adapter unavailable"); return; }
    webGPUState = "probe-pending";
    webGPUDiagnostic = "";
    emitWebGPUState();
    Promise.resolve(gpu.requestAdapter({ powerPreference: "low-power" })).then(adapter => {
      if (!adapter || typeof adapter.requestDevice !== "function") throw new Error("WebGPU adapter unavailable");
      return adapter.requestDevice();
    }).then(device => {
      if (!device || !device.lost || typeof device.lost.then !== "function") throw new Error("WebGPU device unavailable");
      webGPUDevice = device;
      webGPUState = "ready";
      webGPUDiagnostic = "";
      emitWebGPUState();
      device.lost.then(info => {
        if (device !== webGPUDevice) return;
        fallbackWebGPU(info && (info.message || info.reason) || "WebGPU device lost");
      }, error => { if (device === webGPUDevice) fallbackWebGPU(error && error.message || "WebGPU device lost"); });
    }).catch(error => fallbackWebGPU(error && error.message || "WebGPU probe failed"));
  };
  const observeWebGPUFrame = (packet) => {
    if (options && options.enableWebGPU === false || webGPUState !== "cpu" || webGPUBlocked) return;
    const beneficial = packet && packet.metrics && packet.metrics.rasterMicros >= 8000 && packet.promotableLayers > 0;
    webGPUStreak = beneficial ? webGPUStreak + 1 : 0;
    if (webGPUStreak >= 3) beginWebGPUProbe();
  };
  const webGPUFillShader = [
    "struct ClipRecord { bounds: vec4i, radii: vec4i }",
    "struct ClipTable { records: array<ClipRecord> }",
    "struct GradientRecord { line: vec4i, parameters: vec4i, extra: vec4i }",
    "struct GradientTable { records: array<GradientRecord> }",
    "struct GlyphRecord { bounds: vec4i, source: vec4i, extra: vec4i }",
    "struct GlyphTable { records: array<GlyphRecord> }",
    "struct GlyphMaskWords { words: array<u32> }",
    "struct ShadowRecord { bounds: vec4i, radii: vec4i, work: vec4i, extra: vec4i }",
    "struct ShadowTable { records: array<ShadowRecord> }",
    "struct ImageRecord { bounds: vec4i, source: vec4i, extra: vec4i }",
    "struct ImageTable { records: array<ImageRecord> }",
    "struct ImagePixelWords { words: array<u32> }",
    "@group(0) @binding(0) var<storage, read> clip_table: ClipTable;",
    "@group(0) @binding(1) var<storage, read> gradient_table: GradientTable;",
    "@group(0) @binding(2) var<storage, read> glyph_table: GlyphTable;",
    "@group(0) @binding(3) var<storage, read> glyph_mask_words: GlyphMaskWords;",
    "@group(0) @binding(4) var<storage, read> shadow_table: ShadowTable;",
    "@group(0) @binding(5) var<storage, read> image_table: ImageTable;",
    "@group(0) @binding(6) var<storage, read> image_pixel_words: ImagePixelWords;",
    "@group(0) @binding(8) var layer_texture: texture_2d<f32>;",
    "struct VertexOut {",
    "  @builtin(position) position: vec4f,",
    "  @location(0) color: vec4f,",
    "  @location(1) @interpolate(flat) bounds: vec4i,",
    "  @location(2) @interpolate(flat) radii: vec4i,",
    "  @location(3) @interpolate(flat) kind: u32,",
    "  @location(4) @interpolate(flat) auxiliary: i32,",
    "  @location(5) @interpolate(flat) clip_range: vec2u,",
    "}",
    "fn integer_sqrt(value: i32) -> i32 {",
    "  if (value <= 0) { return 0; }",
    "  var current = value;",
    "  var next = value / 2 + 1;",
    "  loop {",
    "    if (next >= current) { break; }",
    "    current = next;",
    "    next = (current + value / current) / 2;",
    "  }",
    "  return current;",
    "}",
    "fn rounded_corner_coverage(center: vec2i, radius: i32, pixel: vec2i) -> i32 {",
    "  if (radius <= 0) { return 255; }",
    "  let sample = pixel * 64 + vec2i(32, 32);",
    "  let delta = abs(sample - center);",
    "  let magnitude = max(max(delta.x, delta.y), radius);",
    "  let scale = max(1, magnitude / 32767 + 1);",
    "  let scaled = delta / vec2i(scale, scale);",
    "  let distance = integer_sqrt(scaled.x * scaled.x + scaled.y * scaled.y) * scale;",
    "  let signed_coverage = radius + 32 - distance;",
    "  if (signed_coverage <= 0) { return 0; }",
    "  if (signed_coverage >= 64) { return 255; }",
    "  return (signed_coverage * 255 + 32) / 64;",
    "}",
    "fn rounded_coverage(bounds: vec4i, radii: vec4i, pixel: vec2i) -> i32 {",
    "  let sample = pixel * 64 + vec2i(32, 32);",
    "  if (radii.x > 0 && sample.x < bounds.x + radii.x && sample.y < bounds.y + radii.x) {",
    "    return rounded_corner_coverage(bounds.xy + vec2i(radii.x, radii.x), radii.x, pixel);",
    "  }",
    "  if (radii.y > 0 && sample.x > bounds.z - radii.y && sample.y < bounds.y + radii.y) {",
    "    return rounded_corner_coverage(vec2i(bounds.z - radii.y, bounds.y + radii.y), radii.y, pixel);",
    "  }",
    "  if (radii.z > 0 && sample.x > bounds.z - radii.z && sample.y > bounds.w - radii.z) {",
    "    return rounded_corner_coverage(bounds.zw - vec2i(radii.z, radii.z), radii.z, pixel);",
    "  }",
    "  if (radii.w > 0 && sample.x < bounds.x + radii.w && sample.y > bounds.w - radii.w) {",
    "    return rounded_corner_coverage(vec2i(bounds.x + radii.w, bounds.w - radii.w), radii.w, pixel);",
    "  }",
    "  return 255;",
    "}",
    "fn aligned_coverage(bounds: vec4i, radii: vec4i, pixel: vec2i) -> i32 {",
    "  let pixel_start = pixel * 64;",
    "  if (pixel_start.x < bounds.x || pixel_start.y < bounds.y ||",
    "      pixel_start.x + 64 > bounds.z || pixel_start.y + 64 > bounds.w) { return 0; }",
    "  return rounded_coverage(bounds, radii, pixel);",
    "}",
    "fn active_clip_coverage(clip_range: vec2u, pixel: vec2i) -> i32 {",
    "  var coverage = 255;",
    "  var index = 0u;",
    "  loop {",
    "    if (index >= clip_range.y) { break; }",
    "    let clip = clip_table.records[clip_range.x + index];",
    "    var next = 0;",
    "    if (clip.radii.x < 0) {",
    "      next = path_clip_coverage(clip, pixel);",
    "    } else {",
    "      next = aligned_coverage(clip.bounds, clip.radii, pixel);",
    "    }",
    "    coverage = (coverage * next + 127) / 255;",
    "    if (coverage <= 0) { return 0; }",
    "    index = index + 1u;",
    "  }",
    "  return coverage;",
    "}",
    "const srgb_linear_anchors = array<i32, 33>(0, 159, 340, 599, 947, 1391, 1937, 2592, 3360, 4247, 5257, 6395, 7666, 9072, 10619, 12309, 14146, 16135, 18277, 20577, 23038, 25662, 28452, 31412, 34544, 37852, 41337, 45002, 48850, 52884, 57105, 61517, 65535);",
    "fn srgb_to_linear(channel: i32) -> i32 {",
    "  if (channel <= 0) { return 0; }",
    "  if (channel >= 255) { return 65535; }",
    "  let segment = channel / 8;",
    "  let channel_span = select(8, 7, segment == 31);",
    "  let lower = srgb_linear_anchors[u32(segment)];",
    "  let upper = srgb_linear_anchors[u32(segment + 1)];",
    "  return lower + (upper - lower) * (channel - segment * 8) / channel_span;",
    "}",
    "fn linear_to_srgb(linear: i32) -> i32 {",
    "  if (linear <= 0) { return 0; }",
    "  if (linear >= 65535) { return 255; }",
    "  var segment = 0;",
    "  loop {",
    "    if (segment >= 32) { break; }",
    "    let lower = srgb_linear_anchors[u32(segment)];",
    "    let upper = srgb_linear_anchors[u32(segment + 1)];",
    "    if (linear <= upper) {",
    "      let channel_span = select(8, 7, segment == 31);",
    "      return segment * 8 + (linear - lower) * channel_span / (upper - lower);",
    "    }",
    "    segment = segment + 1;",
    "  }",
    "  return 255;",
    "}",
    "fn multiply_fixed_16(value: i32, amount: i32) -> i32 {",
    "  let high = amount / 256;",
    "  let low = amount % 256;",
    "  return (value * high + value * low / 256) / 256;",
    "}",
    "fn ratio_fixed_16(numerator: i32, denominator: i32) -> i32 {",
    "  if (numerator <= 0) { return 0; }",
    "  if (numerator >= denominator) { return 65536; }",
    "  var scaled_numerator = numerator;",
    "  var scaled_denominator = denominator;",
    "  loop {",
    "    if (scaled_denominator <= 65536) { break; }",
    "    scaled_numerator = scaled_numerator / 2;",
    "    scaled_denominator = scaled_denominator / 2;",
    "  }",
    "  let first = scaled_numerator * 256;",
    "  let high = first / scaled_denominator;",
    "  let remainder = first % scaled_denominator;",
    "  return high * 256 + remainder * 256 / scaled_denominator;",
    "}",
    "fn gradient_amount(gradient: GradientRecord, pixel: vec2i) -> i32 {",
    "  let delta = gradient.line.zw - gradient.line.xy;",
    "  let relative = pixel * 64 + vec2i(32, 32) - gradient.line.xy;",
    "  let magnitude = max(max(abs(delta.x), abs(delta.y)), max(abs(relative.x), abs(relative.y)));",
    "  let scale = max(1, magnitude / 32767 + 1);",
    "  let scaled_delta = delta / vec2i(scale, scale);",
    "  let scaled_relative = relative / vec2i(scale, scale);",
    "  let length_squared = scaled_delta.x * scaled_delta.x + scaled_delta.y * scaled_delta.y;",
    "  if (length_squared <= 0) { return 0; }",
    "  let projection = scaled_relative.x * scaled_delta.x + scaled_relative.y * scaled_delta.y;",
    "  var position = ratio_fixed_16(projection, length_squared);",
    "  position = clamp(position, 0, 65536);",
    "  if (position <= gradient.parameters.z) { return 0; }",
    "  if (position >= gradient.parameters.w) { return 65536; }",
    "  return ratio_fixed_16(position - gradient.parameters.z, gradient.parameters.w - gradient.parameters.z);",
    "}",
    "fn packed_channel(packed: i32, shift: u32) -> i32 {",
    "  return i32((bitcast<u32>(packed) >> shift) & 255u);",
    "}",
    "fn interpolate_linear_channel(start: i32, finish: i32, amount: i32) -> i32 {",
    "  let start_linear = srgb_to_linear(start);",
    "  let finish_linear = srgb_to_linear(finish);",
    "  return linear_to_srgb(start_linear + multiply_fixed_16(finish_linear - start_linear, amount));",
    "}",
    "fn shadow_mask(shadow: ShadowRecord, pixel: vec2i) -> i32 {",
    "  let radius = shadow.extra.z;",
    "  if (radius <= 0) { return aligned_coverage(shadow.bounds, shadow.radii, pixel); }",
    "  let kernel = radius * 2 + 1;",
    "  var vertical_sum = 0;",
    "  var delta_y = -16;",
    "  loop {",
    "    if (delta_y > 16) { break; }",
    "    if (abs(delta_y) <= radius) {",
    "      let sample_y = pixel.y + delta_y;",
    "      if (sample_y >= shadow.work.y && sample_y < shadow.work.w) {",
    "        var horizontal_sum = 0;",
    "        var delta_x = -16;",
    "        loop {",
    "          if (delta_x > 16) { break; }",
    "          if (abs(delta_x) <= radius) {",
    "            let sample_x = pixel.x + delta_x;",
    "            if (sample_x >= shadow.work.x && sample_x < shadow.work.z) {",
    "              horizontal_sum = horizontal_sum + aligned_coverage(shadow.bounds, shadow.radii, vec2i(sample_x, sample_y));",
    "            }",
    "          }",
    "          delta_x = delta_x + 1;",
    "        }",
    "        vertical_sum = vertical_sum + (horizontal_sum + kernel / 2) / kernel;",
    "      }",
    "    }",
    "    delta_y = delta_y + 1;",
    "  }",
    "  return (vertical_sum + kernel / 2) / kernel;",
    "}",
    "fn image_byte(byte_index: i32) -> i32 {",
    "  let packed = image_pixel_words.words[u32(byte_index / 4)];",
    "  return i32((packed >> (u32(byte_index % 4) * 8u)) & 255u);",
    "}",
    "fn path_word(path: ImageRecord, index: i32) -> i32 {",
    "  return bitcast<i32>(image_pixel_words.words[u32(path.source.x / 4 + index)]);",
    "}",
    "fn path_target_coordinate(value: i32, view_start: i32, view_size: i32, target_start: i32, target_size: i32) -> i32 {",
    "  return target_start + multiply_fixed_16(target_size, ratio_fixed_16(value - view_start, view_size));",
    "}",
    "fn path_edge_winding(first: vec2i, second: vec2i, sample: vec2i) -> i32 {",
    "  if (first.y <= sample.y && second.y > sample.y) {",
    "    let amount = ratio_fixed_16(sample.y - first.y, second.y - first.y);",
    "    let crossing_x = first.x + multiply_fixed_16(second.x - first.x, amount);",
    "    return select(0, 1, sample.x < crossing_x);",
    "  }",
    "  if (second.y <= sample.y && first.y > sample.y) {",
    "    let amount = ratio_fixed_16(sample.y - second.y, first.y - second.y);",
    "    let crossing_x = second.x + multiply_fixed_16(first.x - second.x, amount);",
    "    return select(0, -1, sample.x < crossing_x);",
    "  }",
    "  return 0;",
    "}",
    "fn path_lerp(start: i32, finish: i32, amount: i32) -> i32 {",
    "  return start + multiply_fixed_16(finish - start, amount);",
    "}",
    "fn path_quadratic_coordinate(start: i32, control: i32, finish: i32, amount: i32) -> i32 {",
    "  let first = path_lerp(start, control, amount);",
    "  let second = path_lerp(control, finish, amount);",
    "  return path_lerp(first, second, amount);",
    "}",
    "fn path_cubic_coordinate(start: i32, control1: i32, control2: i32, finish: i32, amount: i32) -> i32 {",
    "  let first = path_lerp(start, control1, amount);",
    "  let second = path_lerp(control1, control2, amount);",
    "  let third = path_lerp(control2, finish, amount);",
    "  let left = path_lerp(first, second, amount);",
    "  let right = path_lerp(second, third, amount);",
    "  return path_lerp(left, right, amount);",
    "}",
    "fn path_contains(path: ImageRecord, sample: vec2i) -> bool {",
    "  let view_start = vec2i(path_word(path, 2), path_word(path, 3));",
    "  let view_size = vec2i(path_word(path, 4), path_word(path, 5));",
    "  let target_size = path.bounds.zw - path.bounds.xy;",
    "  var start = vec2i(0, 0);",
    "  var current = vec2i(0, 0);",
    "  var has_subpath = false;",
    "  var winding = 0;",
    "  var at = 8;",
    "  var command = 0;",
    "  loop {",
    "    if (command >= path.source.w) { break; }",
    "    let opcode = path_word(path, at);",
    "    let arg_count = path_word(path, at + 1);",
    "    if (opcode == 1) {",
    "      if (has_subpath) { winding = winding + path_edge_winding(current, start, sample); }",
    "      current = vec2i(path_target_coordinate(path_word(path, at + 2), view_start.x, view_size.x, path.bounds.x, target_size.x),",
    "        path_target_coordinate(path_word(path, at + 3), view_start.y, view_size.y, path.bounds.y, target_size.y));",
    "      start = current;",
    "      has_subpath = true;",
    "    } else if (opcode == 2) {",
    "      let next = vec2i(path_target_coordinate(path_word(path, at + 2), view_start.x, view_size.x, path.bounds.x, target_size.x),",
    "        path_target_coordinate(path_word(path, at + 3), view_start.y, view_size.y, path.bounds.y, target_size.y));",
    "      winding = winding + path_edge_winding(current, next, sample);",
    "      current = next;",
    "    } else if (opcode == 3) {",
    "      let control = vec2i(path_target_coordinate(path_word(path, at + 2), view_start.x, view_size.x, path.bounds.x, target_size.x),",
    "        path_target_coordinate(path_word(path, at + 3), view_start.y, view_size.y, path.bounds.y, target_size.y));",
    "      let finish = vec2i(path_target_coordinate(path_word(path, at + 4), view_start.x, view_size.x, path.bounds.x, target_size.x),",
    "        path_target_coordinate(path_word(path, at + 5), view_start.y, view_size.y, path.bounds.y, target_size.y));",
    "      let curve_start = current;",
    "      var previous = current;",
    "      var curve_step = 1;",
    "      loop {",
    "        if (curve_step > 16) { break; }",
    "        let amount = curve_step * 4096;",
    "        let next = vec2i(path_quadratic_coordinate(curve_start.x, control.x, finish.x, amount),",
    "          path_quadratic_coordinate(curve_start.y, control.y, finish.y, amount));",
    "        winding = winding + path_edge_winding(previous, next, sample);",
    "        previous = next;",
    "        curve_step = curve_step + 1;",
    "      }",
    "      current = finish;",
    "    } else if (opcode == 4) {",
    "      let control1 = vec2i(path_target_coordinate(path_word(path, at + 2), view_start.x, view_size.x, path.bounds.x, target_size.x),",
    "        path_target_coordinate(path_word(path, at + 3), view_start.y, view_size.y, path.bounds.y, target_size.y));",
    "      let control2 = vec2i(path_target_coordinate(path_word(path, at + 4), view_start.x, view_size.x, path.bounds.x, target_size.x),",
    "        path_target_coordinate(path_word(path, at + 5), view_start.y, view_size.y, path.bounds.y, target_size.y));",
    "      let finish = vec2i(path_target_coordinate(path_word(path, at + 6), view_start.x, view_size.x, path.bounds.x, target_size.x),",
    "        path_target_coordinate(path_word(path, at + 7), view_start.y, view_size.y, path.bounds.y, target_size.y));",
    "      let curve_start = current;",
    "      var previous = current;",
    "      var curve_step = 1;",
    "      loop {",
    "        if (curve_step > 16) { break; }",
    "        let amount = curve_step * 4096;",
    "        let next = vec2i(path_cubic_coordinate(curve_start.x, control1.x, control2.x, finish.x, amount),",
    "          path_cubic_coordinate(curve_start.y, control1.y, control2.y, finish.y, amount));",
    "        winding = winding + path_edge_winding(previous, next, sample);",
    "        previous = next;",
    "        curve_step = curve_step + 1;",
    "      }",
    "      current = finish;",
    "    } else if (opcode == 6) {",
    "      winding = winding + path_edge_winding(current, start, sample);",
    "      current = start;",
    "      has_subpath = false;",
    "    }",
    "    at = at + 2 + arg_count;",
    "    command = command + 1;",
    "  }",
    "  if (has_subpath) { winding = winding + path_edge_winding(current, start, sample); }",
    "  return select(winding != 0, winding % 2 != 0, path.source.z == 2);",
    "}",
    "fn path_coverage(path: ImageRecord, pixel: vec2i) -> i32 {",
    "  var covered = 0;",
    "  var sample_y = 0;",
    "  loop {",
    "    if (sample_y >= 4) { break; }",
    "    var sample_x = 0;",
    "    loop {",
    "      if (sample_x >= 4) { break; }",
    "      let sample = pixel * 64 + vec2i(8 + sample_x * 16, 8 + sample_y * 16);",
    "      if (path_contains(path, sample)) { covered = covered + 1; }",
    "      sample_x = sample_x + 1;",
    "    }",
    "    sample_y = sample_y + 1;",
    "  }",
    "  return (covered * 255 + 8) / 16;",
    "}",
    "fn path_stroke_segment_hit(first: vec2i, second: vec2i, sample: vec2i, half_width: i32) -> bool {",
    "  let raw_delta = second - first;",
    "  let raw_relative = sample - first;",
    "  let magnitude = max(max(abs(raw_delta.x), abs(raw_delta.y)), max(abs(raw_relative.x), abs(raw_relative.y)));",
    "  let scale = max(1, magnitude / 32767 + 1);",
    "  let delta = raw_delta / vec2i(scale, scale);",
    "  let relative = raw_relative / vec2i(scale, scale);",
    "  let length_squared = delta.x * delta.x + delta.y * delta.y;",
    "  var amount = 0;",
    "  if (length_squared > 0) {",
    "    let projection = relative.x * delta.x + relative.y * delta.y;",
    "    if (projection >= length_squared) {",
    "      amount = 65536;",
    "    } else if (projection > 0) {",
    "      amount = ratio_fixed_16(projection, length_squared);",
    "    }",
    "  }",
    "  let closest = first + vec2i(multiply_fixed_16(raw_delta.x, amount), multiply_fixed_16(raw_delta.y, amount));",
    "  let distance = sample - closest;",
    "  let distance_magnitude = max(max(abs(distance.x), abs(distance.y)), half_width);",
    "  let distance_scale = max(1, distance_magnitude / 32767 + 1);",
    "  let scaled = distance / vec2i(distance_scale, distance_scale);",
    "  let scaled_half = half_width / distance_scale;",
    "  return scaled.x * scaled.x + scaled.y * scaled.y <= scaled_half * scaled_half;",
    "}",
    "fn path_stroke_contains(path: ImageRecord, sample: vec2i) -> bool {",
    "  let view_start = vec2i(path_word(path, 2), path_word(path, 3));",
    "  let view_size = vec2i(path_word(path, 4), path_word(path, 5));",
    "  let target_size = path.bounds.zw - path.bounds.xy;",
    "  var start = vec2i(0, 0);",
    "  var current = vec2i(0, 0);",
    "  var has_subpath = false;",
    "  var at = 8;",
    "  var command = 0;",
    "  loop {",
    "    if (command >= path.source.w) { break; }",
    "    let opcode = path_word(path, at);",
    "    let arg_count = path_word(path, at + 1);",
    "    if (opcode == 1) {",
    "      current = vec2i(path_target_coordinate(path_word(path, at + 2), view_start.x, view_size.x, path.bounds.x, target_size.x),",
    "        path_target_coordinate(path_word(path, at + 3), view_start.y, view_size.y, path.bounds.y, target_size.y));",
    "      start = current;",
    "      has_subpath = true;",
    "    } else if (opcode == 2) {",
    "      let next = vec2i(path_target_coordinate(path_word(path, at + 2), view_start.x, view_size.x, path.bounds.x, target_size.x),",
    "        path_target_coordinate(path_word(path, at + 3), view_start.y, view_size.y, path.bounds.y, target_size.y));",
    "      if (path_stroke_segment_hit(current, next, sample, path.extra.z)) { return true; }",
    "      current = next;",
    "    } else if (opcode == 3) {",
    "      let control = vec2i(path_target_coordinate(path_word(path, at + 2), view_start.x, view_size.x, path.bounds.x, target_size.x),",
    "        path_target_coordinate(path_word(path, at + 3), view_start.y, view_size.y, path.bounds.y, target_size.y));",
    "      let finish = vec2i(path_target_coordinate(path_word(path, at + 4), view_start.x, view_size.x, path.bounds.x, target_size.x),",
    "        path_target_coordinate(path_word(path, at + 5), view_start.y, view_size.y, path.bounds.y, target_size.y));",
    "      let curve_start = current;",
    "      var previous = current;",
    "      var curve_step = 1;",
    "      loop {",
    "        if (curve_step > 16) { break; }",
    "        let amount = curve_step * 4096;",
    "        let next = vec2i(path_quadratic_coordinate(curve_start.x, control.x, finish.x, amount),",
    "          path_quadratic_coordinate(curve_start.y, control.y, finish.y, amount));",
    "        if (path_stroke_segment_hit(previous, next, sample, path.extra.z)) { return true; }",
    "        previous = next;",
    "        curve_step = curve_step + 1;",
    "      }",
    "      current = finish;",
    "    } else if (opcode == 4) {",
    "      let control1 = vec2i(path_target_coordinate(path_word(path, at + 2), view_start.x, view_size.x, path.bounds.x, target_size.x),",
    "        path_target_coordinate(path_word(path, at + 3), view_start.y, view_size.y, path.bounds.y, target_size.y));",
    "      let control2 = vec2i(path_target_coordinate(path_word(path, at + 4), view_start.x, view_size.x, path.bounds.x, target_size.x),",
    "        path_target_coordinate(path_word(path, at + 5), view_start.y, view_size.y, path.bounds.y, target_size.y));",
    "      let finish = vec2i(path_target_coordinate(path_word(path, at + 6), view_start.x, view_size.x, path.bounds.x, target_size.x),",
    "        path_target_coordinate(path_word(path, at + 7), view_start.y, view_size.y, path.bounds.y, target_size.y));",
    "      let curve_start = current;",
    "      var previous = current;",
    "      var curve_step = 1;",
    "      loop {",
    "        if (curve_step > 16) { break; }",
    "        let amount = curve_step * 4096;",
    "        let next = vec2i(path_cubic_coordinate(curve_start.x, control1.x, control2.x, finish.x, amount),",
    "          path_cubic_coordinate(curve_start.y, control1.y, control2.y, finish.y, amount));",
    "        if (path_stroke_segment_hit(previous, next, sample, path.extra.z)) { return true; }",
    "        previous = next;",
    "        curve_step = curve_step + 1;",
    "      }",
    "      current = finish;",
    "    } else if (opcode == 6 && has_subpath) {",
    "      if (path_stroke_segment_hit(current, start, sample, path.extra.z)) { return true; }",
    "      current = start;",
    "      has_subpath = false;",
    "    }",
    "    at = at + 2 + arg_count;",
    "    command = command + 1;",
    "  }",
    "  return false;",
    "}",
    "fn path_stroke_coverage(path: ImageRecord, pixel: vec2i) -> i32 {",
    "  var covered = 0;",
    "  var sample_y = 0;",
    "  loop {",
    "    if (sample_y >= 4) { break; }",
    "    var sample_x = 0;",
    "    loop {",
    "      if (sample_x >= 4) { break; }",
    "      let sample = pixel * 64 + vec2i(8 + sample_x * 16, 8 + sample_y * 16);",
    "      if (path_stroke_contains(path, sample)) { covered = covered + 1; }",
    "      sample_x = sample_x + 1;",
    "    }",
    "    sample_y = sample_y + 1;",
    "  }",
    "  return (covered * 255 + 8) / 16;",
    "}",
    "fn path_clip_coverage(clip: ClipRecord, pixel: vec2i) -> i32 {",
    "  return path_coverage(image_table.records[u32(clip.radii.y)], pixel);",
    "}",
    "fn glyph_source_coordinate(pixel: i32, target_start: i32, target_finish: i32, source_size: i32) -> i32 {",
    "  let target_size = target_finish - target_start;",
    "  let relative = (pixel - target_start) * 64 + 32;",
    "  return min(source_size - 1, multiply_fixed_16(source_size, ratio_fixed_16(relative, target_size * 64)));",
    "}",
    "@vertex fn vs(@location(0) position: vec2f, @location(1) color: vec4f,",
    "    @location(2) bounds: vec4i, @location(3) radii: vec4i, @location(4) kind: u32,",
    "    @location(5) auxiliary: i32, @location(6) clip_range: vec2u) -> VertexOut {",
    "  var out: VertexOut;",
    "  out.position = vec4f(position, 0.0, 1.0);",
    "  out.color = color;",
    "  out.bounds = bounds;",
    "  out.radii = radii;",
    "  out.kind = kind;",
    "  out.auxiliary = auxiliary;",
    "  out.clip_range = clip_range;",
    "  return out;",
    "}",
    "@fragment fn fs(input: VertexOut) -> @location(0) vec4f {",
    "  let pixel = vec2i(i32(input.position.x), i32(input.position.y));",
    "  var coverage = 255;",
    "  if (input.kind == 1u || input.kind == 3u || input.kind == 6u) {",
    "    coverage = aligned_coverage(input.bounds, input.radii, pixel);",
    "  } else if (input.kind == 2u) {",
    "    let width = input.auxiliary;",
    "    let inner_bounds = input.bounds + vec4i(width, width, -width, -width);",
    "    let inner_radii = max(vec4i(0, 0, 0, 0), input.radii - vec4i(width, width, width, width));",
    "    let outer = aligned_coverage(input.bounds, input.radii, pixel);",
    "    var inner = 0;",
    "    if (inner_bounds.z > inner_bounds.x && inner_bounds.w > inner_bounds.y) {",
    "      inner = aligned_coverage(inner_bounds, inner_radii, pixel);",
    "    }",
    "    coverage = max(0, outer - inner);",
    "  }",
    "  coverage = (coverage * active_clip_coverage(input.clip_range, pixel) + 127) / 255;",
    "  if (input.kind == 5u) {",
    "    let shadow = shadow_table.records[u32(input.auxiliary)];",
    "    let blurred = shadow_mask(shadow, pixel);",
    "    let shadow_coverage = (coverage * blurred + 127) / 255;",
    "    let alpha = packed_channel(shadow.extra.x, 0u);",
    "    let opacity_alpha = (alpha * shadow.extra.y + 127) / 255;",
    "    let final_alpha = (opacity_alpha * shadow_coverage + 127) / 255;",
    "    let red = packed_channel(shadow.extra.x, 24u);",
    "    let green = packed_channel(shadow.extra.x, 16u);",
    "    let blue = packed_channel(shadow.extra.x, 8u);",
    "    let premultiplied = vec4i((red * final_alpha + 127) / 255, (green * final_alpha + 127) / 255,",
    "      (blue * final_alpha + 127) / 255, final_alpha);",
    "    return vec4f(premultiplied) / 255.0;",
    "  }",
    "  if (input.kind == 7u) {",
    "    let path = image_table.records[u32(input.auxiliary)];",
    "    let fill_coverage = (coverage * path_coverage(path, pixel) + 127) / 255;",
    "    let alpha = packed_channel(path.extra.x, 0u);",
    "    let opacity_alpha = (alpha * path.extra.y + 127) / 255;",
    "    let final_alpha = (opacity_alpha * fill_coverage + 127) / 255;",
    "    let red = packed_channel(path.extra.x, 24u);",
    "    let green = packed_channel(path.extra.x, 16u);",
    "    let blue = packed_channel(path.extra.x, 8u);",
    "    let premultiplied = vec4i((red * final_alpha + 127) / 255, (green * final_alpha + 127) / 255,",
    "      (blue * final_alpha + 127) / 255, final_alpha);",
    "    return vec4f(premultiplied) / 255.0;",
    "  }",
    "  if (input.kind == 8u) {",
    "    let path = image_table.records[u32(input.auxiliary)];",
    "    let stroke_coverage = (coverage * path_stroke_coverage(path, pixel) + 127) / 255;",
    "    let alpha = packed_channel(path.extra.x, 0u);",
    "    let opacity_alpha = (alpha * path.extra.y + 127) / 255;",
    "    let final_alpha = (opacity_alpha * stroke_coverage + 127) / 255;",
    "    let red = packed_channel(path.extra.x, 24u);",
    "    let green = packed_channel(path.extra.x, 16u);",
    "    let blue = packed_channel(path.extra.x, 8u);",
    "    let premultiplied = vec4i((red * final_alpha + 127) / 255, (green * final_alpha + 127) / 255,",
    "      (blue * final_alpha + 127) / 255, final_alpha);",
    "    return vec4f(premultiplied) / 255.0;",
    "  }",
    "  if (input.kind == 6u) {",
    "    let image = image_table.records[u32(input.auxiliary)];",
    "    let relative = pixel * 64 + vec2i(32, 32) - image.bounds.xy;",
    "    let target_size = image.bounds.zw - image.bounds.xy;",
    "    let source_x = min(image.source.x - 1, multiply_fixed_16(image.source.x, ratio_fixed_16(relative.x, target_size.x)));",
    "    let source_y = min(image.source.y - 1, multiply_fixed_16(image.source.y, ratio_fixed_16(relative.y, target_size.y)));",
    "    let byte_index = image.source.w + source_y * image.source.z + source_x * 4;",
    "    let blue = image_byte(byte_index);",
    "    let green = image_byte(byte_index + 1);",
    "    let red = image_byte(byte_index + 2);",
    "    let alpha = image_byte(byte_index + 3);",
    "    let image_coverage = (coverage * image.extra.x + 127) / 255;",
    "    let premultiplied = vec4i((red * image_coverage + 127) / 255,",
    "      (green * image_coverage + 127) / 255, (blue * image_coverage + 127) / 255,",
    "      (alpha * image_coverage + 127) / 255);",
    "    return vec4f(premultiplied) / 255.0;",
    "  }",
    "  if (input.kind == 4u) {",
    "    let glyph = glyph_table.records[u32(input.auxiliary)];",
    "    if (pixel.x < glyph.bounds.x || pixel.y < glyph.bounds.y || pixel.x >= glyph.bounds.z || pixel.y >= glyph.bounds.w) {",
    "      return vec4f(0.0, 0.0, 0.0, 0.0);",
    "    }",
    "    let source_x = glyph_source_coordinate(pixel.x, glyph.bounds.x, glyph.bounds.z, glyph.source.x);",
    "    let source_y = glyph_source_coordinate(pixel.y, glyph.bounds.y, glyph.bounds.w, glyph.source.y);",
    "    let byte_index = glyph.source.w + source_y * glyph.source.z + source_x;",
    "    let packed_masks = glyph_mask_words.words[u32(byte_index / 4)];",
    "    let mask = i32((packed_masks >> (u32(byte_index % 4) * 8u)) & 255u);",
    "    let glyph_coverage = (coverage * mask + 127) / 255;",
    "    let alpha = packed_channel(glyph.extra.x, 0u);",
    "    let opacity_alpha = (alpha * glyph.extra.y + 127) / 255;",
    "    let final_alpha = (opacity_alpha * glyph_coverage + 127) / 255;",
    "    let red = packed_channel(glyph.extra.x, 24u);",
    "    let green = packed_channel(glyph.extra.x, 16u);",
    "    let blue = packed_channel(glyph.extra.x, 8u);",
    "    let premultiplied = vec4i((red * final_alpha + 127) / 255, (green * final_alpha + 127) / 255,",
    "      (blue * final_alpha + 127) / 255, final_alpha);",
    "    return vec4f(premultiplied) / 255.0;",
    "  }",
    "  if (input.kind == 3u) {",
    "    let gradient = gradient_table.records[u32(input.auxiliary)];",
    "    let amount = gradient_amount(gradient, pixel);",
    "    let red = interpolate_linear_channel(packed_channel(gradient.parameters.x, 24u), packed_channel(gradient.parameters.y, 24u), amount);",
    "    let green = interpolate_linear_channel(packed_channel(gradient.parameters.x, 16u), packed_channel(gradient.parameters.y, 16u), amount);",
    "    let blue = interpolate_linear_channel(packed_channel(gradient.parameters.x, 8u), packed_channel(gradient.parameters.y, 8u), amount);",
    "    let start_alpha = packed_channel(gradient.parameters.x, 0u);",
    "    let finish_alpha = packed_channel(gradient.parameters.y, 0u);",
    "    let alpha = start_alpha + (finish_alpha - start_alpha) * amount / 65536;",
    "    let opacity_alpha = (alpha * gradient.extra.x + 127) / 255;",
    "    let final_alpha = (opacity_alpha * coverage + 127) / 255;",
    "    let premultiplied = vec4i((red * final_alpha + 127) / 255, (green * final_alpha + 127) / 255,",
    "      (blue * final_alpha + 127) / 255, final_alpha);",
    "    return vec4f(premultiplied) / 255.0;",
    "  }",
    "  let straight = vec4i(input.color * 255.0 + vec4f(0.5));",
    "  let effective_alpha = (straight.a * coverage + 127) / 255;",
    "  let premultiplied = vec4i((straight.r * effective_alpha + 127) / 255,",
    "    (straight.g * effective_alpha + 127) / 255, (straight.b * effective_alpha + 127) / 255, effective_alpha);",
    "  return vec4f(premultiplied) / 255.0;",
    "}",
    "struct CompositeOut {",
    "  @builtin(position) position: vec4f,",
    "  @location(0) uv: vec2f,",
    "  @location(1) @interpolate(flat) opacity: f32,",
    "  @location(2) @interpolate(flat) clip_range: vec2u,",
    "  @location(3) @interpolate(flat) matrix: vec4i,",
    "  @location(4) @interpolate(flat) translation: vec2i,",
    "  @location(5) @interpolate(flat) mode: u32,",
    "}",
    "@vertex fn composite_vs(@location(0) position: vec2f, @location(1) uv: vec2f,",
    "    @location(2) opacity: f32, @location(3) clip_range: vec2u,",
    "    @location(4) matrix: vec4i, @location(5) translation: vec2i,",
    "    @location(6) mode: u32) -> CompositeOut {",
    "  var out: CompositeOut;",
    "  out.position = vec4f(position, 0.0, 1.0);",
    "  out.uv = uv;",
    "  out.opacity = opacity;",
    "  out.clip_range = clip_range;",
    "  out.matrix = matrix;",
    "  out.translation = translation;",
    "  out.mode = mode;",
    "  return out;",
    "}",
    "fn affine_inverse_coordinate(matrix: vec4i, translation: vec2i, destination: vec2i) -> vec2i {",
    "  let a = matrix.x / 256;",
    "  let b = matrix.y / 256;",
    "  let c = matrix.z / 256;",
    "  let d = matrix.w / 256;",
    "  let determinant = a * d - b * c;",
    "  let relative = destination - translation;",
    "  let numerator_x = d * relative.x - c * relative.y;",
    "  let numerator_y = 0 - b * relative.x + a * relative.y;",
    "  let quotient_x = numerator_x / determinant;",
    "  let quotient_y = numerator_y / determinant;",
    "  let remainder_x = numerator_x % determinant;",
    "  let remainder_y = numerator_y % determinant;",
    "  return vec2i(quotient_x * 256 + remainder_x * 256 / determinant,",
    "    quotient_y * 256 + remainder_y * 256 / determinant);",
    "}",
    "fn affine_fixed_floor(value: i32) -> i32 {",
    "  var result = value / 64;",
    "  if (value < 0 && value % 64 != 0) { result = result - 1; }",
    "  return result;",
    "}",
    "@fragment fn composite_fs(input: CompositeOut) -> @location(0) vec4f {",
    "  let pixel = vec2i(i32(input.position.x), i32(input.position.y));",
    "  let clip_alpha = active_clip_coverage(input.clip_range, pixel);",
    "  if (input.mode == 1u) {",
    "    let dimensions = vec2i(textureDimensions(layer_texture));",
    "    var sum = vec4i(0, 0, 0, 0);",
    "    var sample_y = 0;",
    "    loop {",
    "      if (sample_y >= 4) { break; }",
    "      var sample_x = 0;",
    "      loop {",
    "        if (sample_x >= 4) { break; }",
    "        let destination = pixel * 64 + vec2i(8 + sample_x * 16, 8 + sample_y * 16);",
    "        let source_fixed = affine_inverse_coordinate(input.matrix, input.translation, destination);",
    "        let source = vec2i(affine_fixed_floor(source_fixed.x), affine_fixed_floor(source_fixed.y));",
    "        if (source.x >= 0 && source.y >= 0 && source.x < dimensions.x && source.y < dimensions.y) {",
    "          sum = sum + vec4i(textureLoad(layer_texture, source, 0) * 255.0 + vec4f(0.5));",
    "        }",
    "        sample_x = sample_x + 1;",
    "      }",
    "      sample_y = sample_y + 1;",
    "    }",
    "    let averaged = (sum + vec4i(8, 8, 8, 8)) / vec4i(16, 16, 16, 16);",
    "    let clipped = (averaged * clip_alpha + vec4i(127, 127, 127, 127)) / vec4i(255, 255, 255, 255);",
    "    return vec4f(clipped) / 255.0;",
    "  }",
    "  let dimensions = vec2i(textureDimensions(layer_texture));",
    "  if (pixel.x < 0 || pixel.y < 0 || pixel.x >= dimensions.x || pixel.y >= dimensions.y) { return vec4f(0.0); }",
    "  let sampled = vec4i(textureLoad(layer_texture, pixel, 0) * 255.0 + vec4f(0.5));",
    "  let opacity = i32(input.opacity * 255.0 + 0.5);",
    "  let coverage = (opacity * clip_alpha + 127) / 255;",
    "  let effective_alpha = (sampled.a * coverage + 127) / 255;",
    "  let premultiplied = vec4i((sampled.r * coverage + 127) / 255, (sampled.g * coverage + 127) / 255,",
    "    (sampled.b * coverage + 127) / 255, effective_alpha);",
    "  return vec4f(premultiplied) / 255.0;",
    "}",
  ].join("\n");
  const ensureWebGPUShaderModule = () => {
    if (webGPUShaderModule) return webGPUShaderModule;
    if (!webGPUDevice || typeof webGPUDevice.createShaderModule !== "function") return null;
    webGPUShaderModule = webGPUDevice.createShaderModule({ code: webGPUFillShader });
    return webGPUShaderModule;
  };
  const ensureWebGPUFillPipeline = () => {
    if (webGPUFillPipeline) return webGPUFillPipeline;
    if (!webGPUDevice || typeof webGPUDevice.createShaderModule !== "function" ||
        typeof webGPUDevice.createRenderPipeline !== "function") return null;
    if (!webGPUFormat) {
      const gpu = globalThis.navigator && globalThis.navigator.gpu;
      if (!gpu || typeof gpu.getPreferredCanvasFormat !== "function") return null;
      webGPUFormat = gpu.getPreferredCanvasFormat();
    }
    const module = ensureWebGPUShaderModule();
    if (!module) return null;
    webGPUFillPipeline = webGPUDevice.createRenderPipeline({
      layout: "auto",
      vertex: { module, entryPoint: "vs", buffers: [{ arrayStride: 72, attributes: [
        { shaderLocation: 0, offset: 0, format: "float32x2" },
        { shaderLocation: 1, offset: 8, format: "float32x4" },
        { shaderLocation: 2, offset: 24, format: "sint32x4" },
        { shaderLocation: 3, offset: 40, format: "sint32x4" },
        { shaderLocation: 4, offset: 56, format: "uint32" },
        { shaderLocation: 5, offset: 60, format: "sint32" },
        { shaderLocation: 6, offset: 64, format: "uint32x2" },
      ] }] },
      fragment: { module, entryPoint: "fs", targets: [{ format: webGPUFormat, blend: {
        color: { srcFactor: "one", dstFactor: "one-minus-src-alpha" },
        alpha: { srcFactor: "one", dstFactor: "one-minus-src-alpha" },
      } }] },
      primitive: { topology: "triangle-list" },
    });
    return webGPUFillPipeline;
  };
  const ensureWebGPUCompositePipeline = () => {
    if (webGPUCompositePipeline) return webGPUCompositePipeline;
    if (!webGPUDevice || typeof webGPUDevice.createShaderModule !== "function" ||
        typeof webGPUDevice.createRenderPipeline !== "function") return null;
    if (!webGPUFormat) {
      const gpu = globalThis.navigator && globalThis.navigator.gpu;
      if (!gpu || typeof gpu.getPreferredCanvasFormat !== "function") return null;
      webGPUFormat = gpu.getPreferredCanvasFormat();
    }
    const module = ensureWebGPUShaderModule();
    if (!module) return null;
    webGPUCompositePipeline = webGPUDevice.createRenderPipeline({
      layout: "auto",
      vertex: { module, entryPoint: "composite_vs", buffers: [{ arrayStride: 56, attributes: [
        { shaderLocation: 0, offset: 0, format: "float32x2" },
        { shaderLocation: 1, offset: 8, format: "float32x2" },
        { shaderLocation: 2, offset: 16, format: "float32" },
        { shaderLocation: 3, offset: 20, format: "uint32x2" },
        { shaderLocation: 4, offset: 28, format: "sint32x4" },
        { shaderLocation: 5, offset: 44, format: "sint32x2" },
        { shaderLocation: 6, offset: 52, format: "uint32" },
      ] }] },
      fragment: { module, entryPoint: "composite_fs", targets: [{ format: webGPUFormat, blend: {
        color: { srcFactor: "one", dstFactor: "one-minus-src-alpha" },
        alpha: { srcFactor: "one", dstFactor: "one-minus-src-alpha" },
      } }] },
      primitive: { topology: "triangle-list" },
    });
    return webGPUCompositePipeline;
  };
  const ensureWebGPUSwapchain = (window) => {
    if (!window || !webGPUDevice) return null;
    if (!window.gpuCanvas) {
      const documentRef = (window.canvas && window.canvas.ownerDocument) || globalThis.document;
      if (!documentRef || typeof documentRef.createElement !== "function") return null;
      const canvas = documentRef.createElement("canvas");
      if (!canvas || typeof canvas.getContext !== "function") return null;
      canvas.setAttribute("data-tetra-surface-webgpu", String(window.handle));
      canvas.setAttribute("aria-hidden", "true");
      canvas.tabIndex = -1;
      canvas.width = window.width; canvas.height = window.height;
      if (canvas.style) {
        canvas.style.cssText = window.canvas.style && window.canvas.style.cssText || "";
        canvas.style.display = "none";
        canvas.style.pointerEvents = "none";
      }
      const context = canvas.getContext("webgpu");
      if (!context || typeof context.configure !== "function" || typeof context.getCurrentTexture !== "function") return null;
      const parent = window.canvas.parentNode;
      if (!parent || typeof parent.insertBefore !== "function") return null;
      parent.insertBefore(canvas, window.canvas.nextSibling);
      window.gpuCanvas = canvas;
      window.gpuContext = context;
    }
    if (window.gpuCanvas.width !== window.width || window.gpuCanvas.height !== window.height) {
      window.gpuCanvas.width = window.width; window.gpuCanvas.height = window.height;
    }
    if (!webGPUFormat) {
      const gpu = globalThis.navigator && globalThis.navigator.gpu;
      if (!gpu || typeof gpu.getPreferredCanvasFormat !== "function") return null;
      webGPUFormat = gpu.getPreferredCanvasFormat();
    }
    const configuration = { device: webGPUDevice, format: webGPUFormat, alphaMode: "premultiplied" };
    const textureUsage = globalThis.GPUTextureUsage;
    if (textureUsage && textureUsage.RENDER_ATTACHMENT && textureUsage.COPY_SRC) {
      configuration.usage = textureUsage.RENDER_ATTACHMENT | textureUsage.COPY_SRC;
    }
    window.gpuContext.configure(configuration);
    return window.gpuContext;
  };
  const prepareWebGPUFillFrame = (window, packet) => {
    webGPUDecodeStage = "frame";
    if (webGPUState !== "ready" || !webGPUDevice || !packet || packet.commandCount < 1 || packet.commandCount > 256) return null;
    const primitives = [];
    const layers = [{ opacity: 255, operations: [] }];
    const layerStack = [0];
    const opacityScopes = [];
    const affineScopes = [];
    const clipStack = [];
    const roundedClips = [];
    const clipRecords = [];
    const gradientRecords = [];
    const glyphRecords = [];
    const shadowRecords = [];
    const imageRecords = [];
    let glyphInstances = 0;
    let glyphPixels = 0;
    let shadowSamples = 0;
    let pathSamples = 0;
    let affineSamples = 0;
    let affineSourcePixels = 0;
    const layerBytes = window.width * window.height * 4;
    if (!Number.isSafeInteger(layerBytes) || layerBytes <= 0 || layerBytes > 64 * 1024 * 1024) return null;
    const appendPrimitive = (primitive) => {
      const primitiveIndex = primitives.length;
      primitives.push(primitive);
      const operations = layers[layerStack[layerStack.length - 1]].operations;
      const previous = operations.length === 0 ? null : operations[operations.length - 1];
      if (previous && previous.kind === 0 && previous.first + previous.count === primitiveIndex) previous.count++;
      else operations.push({ kind: 0, first: primitiveIndex, count: 1 });
    };
    let clip = { left: 0, top: 0, right: window.width, bottom: window.height };
    let transformScale = 65536, translationX = 0, translationY = 0;
    const scale = packet.scale26_6;
    if (scale <= 0 || scale > 1024) return null;
    const deviceFixed = (value) => {
      const scaled = value * scale;
      if (!Number.isSafeInteger(scaled) || scaled % 64 !== 0) return null;
      const fixed = scaled / 64;
      return fixed >= -2147483648 && fixed <= 2147483647 ? fixed : null;
    };
    const alignedDeviceFixed = (value) => {
      const fixed = deviceFixed(value);
      return fixed !== null && fixed % 64 === 0 ? fixed : null;
    };
    const checkedI32Add = (...values) => {
      let result = 0;
      for (const value of values) result += value;
      return Number.isSafeInteger(result) && result >= -2147483648 && result <= 2147483647 ? result : null;
    };
    const multiplyFixed16 = (value, amount) => {
      if (!Number.isInteger(value) || !Number.isInteger(amount)) return null;
      const high = Math.trunc(amount / 256), low = amount % 256;
      const lowProduct = Math.trunc(value * low / 256);
      const combined = value * high + lowProduct;
      if (!Number.isSafeInteger(combined)) return null;
      const result = Math.trunc(combined / 256);
      return result >= -2147483648 && result <= 2147483647 ? result : null;
    };
    const transformPosition = (value, translation) => {
      const scaled = multiplyFixed16(value, transformScale);
      return scaled === null ? null : checkedI32Add(scaled, translation);
    };
    const transformSize = (value) => multiplyFixed16(value, transformScale);
    const devicePositionX = (value) => {
      const transformed = transformPosition(value, translationX);
      return transformed === null ? null : deviceFixed(transformed);
    };
    const devicePositionY = (value) => {
      const transformed = transformPosition(value, translationY);
      return transformed === null ? null : deviceFixed(transformed);
    };
    const deviceSize = (value) => {
      const transformed = transformSize(value);
      return transformed === null ? null : deviceFixed(transformed);
    };
    const alignedDeviceSize = (value) => {
      const fixed = deviceSize(value);
      return fixed !== null && fixed % 64 === 0 ? fixed : null;
    };
    const alignedDevicePositionX = (value) => {
      const fixed = devicePositionX(value);
      return fixed !== null && fixed % 64 === 0 ? fixed : null;
    };
    const alignedDevicePositionY = (value) => {
      const fixed = devicePositionY(value);
      return fixed !== null && fixed % 64 === 0 ? fixed : null;
    };
    const checkedAffineLayer = (a, b, c, d, translateX, translateY, left, top, right, bottom) => {
      for (const field of [a, b, c, d]) {
        if (!Number.isInteger(field) || field < -1048576 || field > 1048576) return null;
      }
      if (translateX === -2147483648 || translateY === -2147483648 ||
          !Number.isInteger(left) || !Number.isInteger(top) || !Number.isInteger(right) || !Number.isInteger(bottom) ||
          left < 0 || top < 0 || right > window.width || bottom > window.height || left >= right || top >= bottom) return null;
      const scaledA = Math.trunc(a / 256), scaledB = Math.trunc(b / 256);
      const scaledC = Math.trunc(c / 256), scaledD = Math.trunc(d / 256);
      const determinant = scaledA * scaledD - scaledB * scaledC;
      if (!Number.isSafeInteger(determinant) || determinant === 0 || Math.abs(determinant) > 8388607) return null;
      const sampleLeft = left * 64 + 8, sampleTop = top * 64 + 8;
      const sampleRight = (right - 1) * 64 + 56, sampleBottom = (bottom - 1) * 64 + 56;
      for (const destinationX of [sampleLeft, sampleRight]) {
        for (const destinationY of [sampleTop, sampleBottom]) {
          const relativeX = destinationX - translateX, relativeY = destinationY - translateY;
          if (relativeX < -2147483648 || relativeX > 2147483647 ||
              relativeY < -2147483648 || relativeY > 2147483647) return null;
          const xFirst = scaledD * relativeX, xSecond = scaledC * relativeY;
          const yFirst = -scaledB * relativeX, ySecond = scaledA * relativeY;
          if (xFirst < -2147483648 || xFirst > 2147483647 || xSecond < -2147483648 || xSecond > 2147483647 ||
              yFirst < -2147483648 || yFirst > 2147483647 || ySecond < -2147483648 || ySecond > 2147483647) return null;
          const numeratorX = xFirst - xSecond;
          const numeratorY = yFirst + ySecond;
          if (!Number.isSafeInteger(numeratorX) || !Number.isSafeInteger(numeratorY) ||
              numeratorX < -2147483648 || numeratorX > 2147483647 ||
              numeratorY < -2147483648 || numeratorY > 2147483647) return null;
          const wholeX = Math.trunc(numeratorX / determinant) * 256;
          const wholeY = Math.trunc(numeratorY / determinant) * 256;
          const fractionX = Math.trunc((numeratorX % determinant) * 256 / determinant);
          const fractionY = Math.trunc((numeratorY % determinant) * 256 / determinant);
          if (wholeX < -2147483648 || wholeX > 2147483647 ||
              wholeY < -2147483648 || wholeY > 2147483647) return null;
          const sourceX = wholeX + fractionX, sourceY = wholeY + fractionY;
          if (!Number.isSafeInteger(sourceX) || !Number.isSafeInteger(sourceY) ||
              sourceX < -2147483648 || sourceX > 2147483647 ||
              sourceY < -2147483648 || sourceY > 2147483647) return null;
        }
      }
      const samples = (right - left) * (bottom - top) * 16;
      if (!Number.isSafeInteger(samples) || samples <= 0 || affineSamples > 64 * 1024 * 1024 - samples) return null;
      affineSamples += samples;
      return { matrix: [a, b, c, d], translation: [translateX, translateY] };
    };
    const decodePathPayload = (payload, command, stroke) => {
      const resources = packet.resources;
      const fixedX = readI32(packet.view, payload), fixedY = readI32(packet.view, payload + 4);
      const fixedWidth = readI32(packet.view, payload + 8), fixedHeight = readI32(packet.view, payload + 12);
      const fixedRight = checkedI32Add(fixedX, fixedWidth), fixedBottom = checkedI32Add(fixedY, fixedHeight);
      const pathMode = readI32(packet.view, payload + 13 * 4);
      if (!resources || resources.imageBytes < 0 || resources.imageBytes > 16 * 1024 * 1024 ||
          fixedWidth <= 0 || fixedWidth > 2097152 || fixedHeight <= 0 || fixedHeight > 2097152 ||
          fixedRight === null || fixedBottom === null ||
          (stroke ? pathMode <= 0 || pathMode > 65536 : pathMode !== 1 && pathMode !== 2) ||
          readI32(packet.view, payload + 16 * 4) <= 0 || readI32(packet.view, payload + 17 * 4) <= 0) return null;
      let entry = -1;
      for (let resource = 0; resource < resources.imageCount; resource++) {
        const candidate = resources.imageEntriesPtr + resource * resources.imageStride * 4;
        let matches = readI32(packet.view, candidate + 14 * 4) === 2;
        for (let hash = 0; hash < 8; hash++) {
          if (readI32(packet.view, candidate + hash * 4) !== readI32(packet.view, payload + (4 + hash) * 4)) matches = false;
        }
        if (matches) { entry = candidate; break; }
      }
      if (entry < 0) return null;
      webGPUDecodeStage = "path-resource:" + command;
      const sourceStart = readI32(packet.view, entry + 12 * 4), sourceLength = readI32(packet.view, entry + 13 * 4);
      if (sourceStart < 0 || sourceStart % 4 !== 0 || sourceLength < 32 || sourceLength % 4 !== 0 ||
          sourceStart > resources.imageBytes - sourceLength) return null;
      const sourceWords = sourceLength / 4;
      const pathWord = (index) => readI32(packet.view, resources.imagePixelsPtr + sourceStart + index * 4);
      const commandCount = pathWord(6);
      const viewRight = checkedI32Add(pathWord(2), pathWord(4)), viewBottom = checkedI32Add(pathWord(3), pathWord(5));
      webGPUDecodeStage = "path-header:" + command + ":" + sourceWords + ":" + commandCount;
      if (sourceWords > 512 || pathWord(0) !== 826429524 || pathWord(1) !== 1 || pathWord(7) !== sourceWords ||
          commandCount <= 0 || commandCount > 64 || pathWord(4) <= 0 || pathWord(5) <= 0 ||
          viewRight === null || viewBottom === null || pathWord(2) !== readI32(packet.view, payload + 14 * 4) ||
          pathWord(3) !== readI32(packet.view, payload + 15 * 4) || pathWord(4) !== readI32(packet.view, payload + 16 * 4) ||
          pathWord(5) !== readI32(packet.view, payload + 17 * 4)) return null;
      let at = 8;
      let flattenedSegments = 0;
      for (let pathCommand = 0; pathCommand < commandCount; pathCommand++) {
        webGPUDecodeStage = "path-command:" + command + ":" + pathCommand + ":" + at;
        if (at > sourceWords - 2) return null;
        const pathOpcode = pathWord(at), argumentCount = pathWord(at + 1);
        const expectedArguments = pathOpcode === 1 || pathOpcode === 2 ? 2 : pathOpcode === 3 ? 4 :
          pathOpcode === 4 ? 6 : pathOpcode === 6 ? 0 : -1;
        if (expectedArguments < 0 || argumentCount !== expectedArguments || pathCommand === 0 && pathOpcode !== 1 ||
            at > sourceWords - 2 - argumentCount) return null;
        if (pathOpcode === 1 || pathOpcode === 2) {
          const pointX = pathWord(at + 2), pointY = pathWord(at + 3);
          if (pointX < pathWord(2) || pointX > viewRight || pointY < pathWord(3) || pointY > viewBottom) return null;
        }
        flattenedSegments += pathOpcode === 3 || pathOpcode === 4 ? 16 : pathOpcode === 2 || pathOpcode === 6 ? 1 : 0;
        at += 2 + argumentCount;
      }
      if (at !== sourceWords) return null;
      const shapeLeft = alignedDevicePositionX(fixedX), shapeTop = alignedDevicePositionY(fixedY);
      const shapeRight = alignedDevicePositionX(fixedRight), shapeBottom = alignedDevicePositionY(fixedBottom);
      webGPUDecodeStage = "path-bounds:" + command;
      if (shapeLeft === null || shapeTop === null || shapeRight === null || shapeBottom === null ||
          shapeRight <= shapeLeft || shapeBottom <= shapeTop) return null;
      return { shapeLeft, shapeTop, shapeRight, shapeBottom, sourceStart, sourceWords, pathMode,
        commandCount, flattenedSegments, packedColor: readI32(packet.view, payload + 12 * 4) };
    };
    const snapshotClips = (left, top, right, bottom) => {
      const activeAffine = affineScopes.length === 0 ? null : affineScopes[affineScopes.length - 1];
      const sourceClipStart = activeAffine ? activeAffine.sourceClipStart : 0;
      const sourceClipCount = roundedClips.length - sourceClipStart;
      if (sourceClipStart < 0 || sourceClipCount < 0 || clipRecords.length > 1024 - sourceClipCount) return null;
      const pixelCount = (right - left) * (bottom - top);
      if (!Number.isSafeInteger(pixelCount) || pixelCount < 0) return null;
      let samples = 0;
      for (let clipIndex = sourceClipStart; clipIndex < roundedClips.length; clipIndex++) {
        const activeClip = roundedClips[clipIndex];
        const segments = activeClip.pathSegments || 0;
        const clipSamples = pixelCount * segments * 16;
        if (!Number.isSafeInteger(clipSamples) || clipSamples < 0 ||
            !Number.isSafeInteger(samples + clipSamples)) return null;
        samples += clipSamples;
      }
      if (pathSamples > 64 * 1024 * 1024 - samples) return null;
      pathSamples += samples;
      const start = sourceClipCount === 0 ? 0 : clipRecords.length;
      for (let clipIndex = sourceClipStart; clipIndex < roundedClips.length; clipIndex++) {
        clipRecords.push(roundedClips[clipIndex]);
      }
      return { start, count: sourceClipCount };
    };
    let cursor = 11;
    for (let command = 0; command < packet.commandCount; command++) {
      const opcode = readI32(packet.view, packet.displayWordsPtr + cursor * 4);
      const length = readI32(packet.view, packet.displayWordsPtr + (cursor + 1) * 4);
      webGPUDecodeStage = "opcode:" + opcode + ":" + command;
      const activeAffine = affineScopes.length === 0 ? null : affineScopes[affineScopes.length - 1];
      if (opcode === 1 && length === 12) {
        if (clipStack.length >= 8 || activeAffine && clipStack.length !== activeAffine.saveDepth) return null;
        clipStack.push({ clip: { ...clip }, roundedClipCount: roundedClips.length,
          transformScale, translationX, translationY, layerDepth: layerStack.length });
      } else if (opcode === 2 && length === 12) {
        if (clipStack.length === 0) return null;
        if (activeAffine) {
          if (activeAffine.saveDepth !== clipStack.length || activeAffine.drawCount < 1 || activeAffine.drawCount > 8 ||
              layerStack.length !== activeAffine.layerStackDepthBefore + 1 ||
              layerStack[layerStack.length - 1] !== activeAffine.layer) return null;
          layerStack.pop();
          affineScopes.pop();
          roundedClips.length = activeAffine.sourceClipStart;
        }
        const restored = clipStack.pop();
        if (layerStack.length !== restored.layerDepth) return null;
        clip = restored.clip;
        roundedClips.length = restored.roundedClipCount;
        transformScale = restored.transformScale;
        translationX = restored.translationX;
        translationY = restored.translationY;
      } else if (opcode === 3 && length === 18) {
        const payload = packet.displayWordsPtr + (cursor + 12) * 4;
        const a = readI32(packet.view, payload), b = readI32(packet.view, payload + 4);
        const c = readI32(packet.view, payload + 8), d = readI32(packet.view, payload + 12);
        const nextTranslationX = readI32(packet.view, payload + 16);
        const nextTranslationY = readI32(packet.view, payload + 20);
        const offAxis = b !== 0 || c !== 0 || a <= 0 || d <= 0;
        if (activeAffine && (!offAxis || clipStack.length !== activeAffine.saveDepth + 1 ||
            activeAffine.drawCount >= 8)) return null;
        if (offAxis) {
          if (clipStack.length === 0) return null;
          const layerLeft = Math.max(0, Math.min(window.width, clip.left));
          const layerTop = Math.max(0, Math.min(window.height, clip.top));
          const layerRight = Math.max(0, Math.min(window.width, clip.right));
          const layerBottom = Math.max(0, Math.min(window.height, clip.bottom));
          const capturedClips = layerLeft < layerRight && layerTop < layerBottom
            ? snapshotClips(layerLeft, layerTop, layerRight, layerBottom) : null;
          const affine = checkedAffineLayer(a, b, c, d, nextTranslationX, nextTranslationY,
            layerLeft, layerTop, layerRight, layerBottom);
          const nextLayerCount = layers.length;
          if (!capturedClips || !affine || layers.length >= 9 ||
              layerBytes > Math.floor(64 * 1024 * 1024 / nextLayerCount)) return null;
          const layerIndex = layers.length;
          layers[layerStack[layerStack.length - 1]].operations.push({ kind: 1, layer: layerIndex });
          if (activeAffine) activeAffine.drawCount++;
          layers.push({ opacity: 255, mode: 1, matrix: affine.matrix, translation: affine.translation,
            operations: [], left: layerLeft, top: layerTop, right: layerRight, bottom: layerBottom,
            clipStart: capturedClips.start, clipCount: capturedClips.count });
          affineScopes.push({ saveDepth: clipStack.length, layerStackDepthBefore: layerStack.length,
            layer: layerIndex, drawCount: 0, sourceClipStart: roundedClips.length });
          layerStack.push(layerIndex);
          clip = { left: 0, top: 0, right: window.width, bottom: window.height };
        } else {
          if (a > 1048576 || a !== d) return null;
          const nextScale = multiplyFixed16(transformScale, a);
          const scaledTranslationX = multiplyFixed16(translationX, a);
          const scaledTranslationY = multiplyFixed16(translationY, a);
          const nextX = scaledTranslationX === null ? null : checkedI32Add(scaledTranslationX, nextTranslationX);
          const nextY = scaledTranslationY === null ? null : checkedI32Add(scaledTranslationY, nextTranslationY);
          if (nextScale === null || nextScale <= 0 || nextScale > 1048576 || nextX === null || nextY === null) return null;
          transformScale = nextScale;
          translationX = nextX;
          translationY = nextY;
        }
      } else if (opcode === 4 && length === 16) {
        const payload = packet.displayWordsPtr + (cursor + 12) * 4;
        const fixedX = readI32(packet.view, payload), fixedY = readI32(packet.view, payload + 4);
        const fixedWidth = readI32(packet.view, payload + 8), fixedHeight = readI32(packet.view, payload + 12);
        const fixedRight = fixedX + fixedWidth, fixedBottom = fixedY + fixedHeight;
        const leftFixed = alignedDevicePositionX(fixedX), topFixed = alignedDevicePositionY(fixedY);
        const rightFixed = alignedDevicePositionX(fixedRight), bottomFixed = alignedDevicePositionY(fixedBottom);
        if (fixedWidth <= 0 || fixedHeight <= 0 || fixedRight < -2147483648 || fixedRight > 2147483647 ||
            fixedBottom < -2147483648 || fixedBottom > 2147483647 || leftFixed === null || topFixed === null ||
            rightFixed === null || bottomFixed === null) return null;
        const left = leftFixed / 64, top = topFixed / 64, right = rightFixed / 64, bottom = bottomFixed / 64;
        clip = { left: Math.max(clip.left, left), top: Math.max(clip.top, top),
          right: Math.min(clip.right, right), bottom: Math.min(clip.bottom, bottom) };
      } else if (opcode === 5 && length === 20) {
        if (roundedClips.length >= 8) return null;
        const payload = packet.displayWordsPtr + (cursor + 12) * 4;
        const fixedX = readI32(packet.view, payload), fixedY = readI32(packet.view, payload + 4);
        const fixedWidth = readI32(packet.view, payload + 8), fixedHeight = readI32(packet.view, payload + 12);
        const fixedRight = fixedX + fixedWidth, fixedBottom = fixedY + fixedHeight;
        const leftFixed = alignedDevicePositionX(fixedX), topFixed = alignedDevicePositionY(fixedY);
        const rightFixed = alignedDevicePositionX(fixedRight), bottomFixed = alignedDevicePositionY(fixedBottom);
        if (fixedWidth <= 0 || fixedHeight <= 0 || fixedRight < -2147483648 || fixedRight > 2147483647 ||
            fixedBottom < -2147483648 || fixedBottom > 2147483647 || leftFixed === null || topFixed === null ||
            rightFixed === null || bottomFixed === null) return null;
        const radii = [0, 0, 0, 0], shapeWidth = rightFixed - leftFixed, shapeHeight = bottomFixed - topFixed;
        for (let index = 0; index < 4; index++) {
          const radius = readI32(packet.view, payload + (4 + index) * 4);
          const scaledRadius = alignedDeviceSize(radius);
          if (radius < 0 || scaledRadius === null || scaledRadius > shapeWidth || scaledRadius > shapeHeight) return null;
          radii[index] = scaledRadius;
        }
        roundedClips.push({ bounds: [leftFixed, topFixed, rightFixed, bottomFixed], radii });
        clip = { left: Math.max(clip.left, leftFixed / 64), top: Math.max(clip.top, topFixed / 64),
          right: Math.min(clip.right, rightFixed / 64), bottom: Math.min(clip.bottom, bottomFixed / 64) };
      } else if (opcode === 19 && length === 13) {
        const value = readI32(packet.view, packet.displayWordsPtr + (cursor + 12) * 4);
        if (value < 0 || value > 255 || layerStack.length >= 9) return null;
        const opacityScope = { clip: { ...clip }, roundedClipCount: roundedClips.length,
          transformScale, translationX, translationY, clipStackDepth: clipStack.length };
        if (value === 255) {
          layerStack.push(layerStack[layerStack.length - 1]);
        } else {
          const nextLayerCount = layers.length;
          if (layers.length >= 9 || layerBytes > Math.floor(64 * 1024 * 1024 / nextLayerCount)) return null;
          const layerLeft = Math.max(0, Math.min(window.width, clip.left));
          const layerTop = Math.max(0, Math.min(window.height, clip.top));
          const layerRight = Math.max(0, Math.min(window.width, clip.right));
          const layerBottom = Math.max(0, Math.min(window.height, clip.bottom));
          const capturedClips = layerLeft < layerRight && layerTop < layerBottom
            ? snapshotClips(layerLeft, layerTop, layerRight, layerBottom) : { start: 0, count: 0 };
          if (!capturedClips) return null;
          const layerIndex = layers.length;
          layers[layerStack[layerStack.length - 1]].operations.push({ kind: 1, layer: layerIndex });
          layers.push({ opacity: value, mode: 0, matrix: [65536, 0, 0, 65536], translation: [0, 0],
            operations: [], left: layerLeft, top: layerTop,
            right: layerRight, bottom: layerBottom, clipStart: capturedClips.start, clipCount: capturedClips.count });
          layerStack.push(layerIndex);
        }
        opacityScopes.push(opacityScope);
      } else if (opcode === 20 && length === 12) {
        if (layerStack.length <= 1 || opacityScopes.length === 0) return null;
        const restored = opacityScopes.pop();
        if (clipStack.length !== restored.clipStackDepth) return null;
        layerStack.pop();
        clip = restored.clip;
        roundedClips.length = restored.roundedClipCount;
        transformScale = restored.transformScale;
        translationX = restored.translationX;
        translationY = restored.translationY;
      } else if (opcode === 13 && length === 30) {
        if (gradientRecords.length >= 64) return null;
        const payload = packet.displayWordsPtr + (cursor + 12) * 4;
        const fixedX = readI32(packet.view, payload + 4), fixedY = readI32(packet.view, payload + 8);
        const fixedWidth = readI32(packet.view, payload + 12), fixedHeight = readI32(packet.view, payload + 16);
        const fixedRight = fixedX + fixedWidth, fixedBottom = fixedY + fixedHeight;
        if (readI32(packet.view, payload) !== 2 || fixedWidth <= 0 || fixedHeight <= 0 ||
            fixedRight < -2147483648 || fixedRight > 2147483647 || fixedBottom < -2147483648 ||
            fixedBottom > 2147483647 || readI32(packet.view, payload + 52) !== 1) return null;
        const shapeLeft = alignedDevicePositionX(fixedX), shapeTop = alignedDevicePositionY(fixedY);
        const shapeRight = alignedDevicePositionX(fixedRight), shapeBottom = alignedDevicePositionY(fixedBottom);
        if (shapeLeft === null || shapeTop === null || shapeRight === null || shapeBottom === null) return null;
        const line = [];
        for (let field = 0; field < 4; field++) {
          const raw = readI32(packet.view, payload + (5 + field) * 4);
          const value = field % 2 === 0 ? alignedDevicePositionX(raw) : alignedDevicePositionY(raw);
          if (value === null || value < -16777216 || value > 16777216) return null;
          line.push(value);
        }
        if (line[0] === line[2] && line[1] === line[3]) return null;
        const startRGBA = readI32(packet.view, payload + 36), stop0 = readI32(packet.view, payload + 40);
        const finishRGBA = readI32(packet.view, payload + 44), stop1 = readI32(packet.view, payload + 48);
        if (stop0 < 0 || stop1 > 65536 || stop1 <= stop0) return null;
        const radii = [0, 0, 0, 0], shapeWidth = shapeRight - shapeLeft, shapeHeight = shapeBottom - shapeTop;
        for (let index = 0; index < 4; index++) {
          const radius = readI32(packet.view, payload + (14 + index) * 4);
          const scaledRadius = alignedDeviceSize(radius);
          if (radius < 0 || scaledRadius === null || scaledRadius > shapeWidth || scaledRadius > shapeHeight) return null;
          radii[index] = scaledRadius;
        }
        const left = Math.max(clip.left, shapeLeft / 64), top = Math.max(clip.top, shapeTop / 64);
        const right = Math.min(clip.right, shapeRight / 64), bottom = Math.min(clip.bottom, shapeBottom / 64);
        if (left < 0 || top < 0 || right > window.width || bottom > window.height || left >= right || top >= bottom) return null;
        if (activeAffine) {
          const visiblePixels = (right - left) * (bottom - top);
          if (activeAffine.drawCount >= 8 || !Number.isSafeInteger(visiblePixels) || visiblePixels <= 0 ||
              affineSourcePixels > 64 * 1024 * 1024 - visiblePixels) return null;
          affineSourcePixels += visiblePixels;
          activeAffine.drawCount++;
        }
        const capturedClips = snapshotClips(left, top, right, bottom);
        if (!capturedClips) return null;
        const gradientIndex = gradientRecords.length;
        gradientRecords.push({ line, meta: [startRGBA, finishRGBA, stop0, stop1], opacity: 255 });
        appendPrimitive({ left, top, right, bottom, color: [0, 0, 0, 0],
          bounds: [shapeLeft, shapeTop, shapeRight, shapeBottom], radii, kind: 3, auxiliary: gradientIndex,
          clipStart: capturedClips.start, clipCount: capturedClips.count });
      } else if (opcode === 16 && length >= 27 && (length - 21) % 6 === 0) {
        const resources = packet.resources;
        const payload = packet.displayWordsPtr + (cursor + 12) * 4;
        const glyphCount = readI32(packet.view, payload + 32);
        webGPUDecodeStage = "glyph:" + command + ":" + glyphCount + ":" + glyphRecords.length + ":" + glyphInstances;
        if (!resources || resources.glyphBytes < 0 ||
            resources.glyphBytes > 16 * 1024 * 1024 || glyphCount <= 0 || glyphCount > 512 - glyphRecords.length ||
            length !== 21 + glyphCount * 6) return null;
        if (glyphCount > 512 - glyphInstances) return null;
        if (activeAffine) {
          if (activeAffine.drawCount >= 8) return null;
          activeAffine.drawCount++;
        }
        glyphInstances += glyphCount;
        const runX = readI32(packet.view, payload), runY = readI32(packet.view, payload + 4);
        const runWidth = readI32(packet.view, payload + 8), runHeight = readI32(packet.view, payload + 12);
        const fontID = readI32(packet.view, payload + 16), size26_6 = readI32(packet.view, payload + 20);
        const packedColor = readI32(packet.view, payload + 24);
        const scaledRunY = devicePositionY(runY), scaledRunHeight = deviceSize(runHeight);
        let penX = devicePositionX(runX);
        let penY = scaledRunY === null || scaledRunHeight === null ? null : checkedI32Add(scaledRunY, scaledRunHeight);
        if (runWidth < 0 || runHeight < 0 || checkedI32Add(runX, runWidth) === null ||
            penX === null || penY === null) return null;
        for (let glyph = 0; glyph < glyphCount; glyph++) {
          const glyphPayload = payload + (9 + glyph * 6) * 4;
          const glyphID = readI32(packet.view, glyphPayload);
          webGPUDecodeStage = "glyph-resource:" + command + ":" + glyph + ":" + glyphID;
          let entry = -1;
          for (let resource = 0; resource < resources.glyphCount; resource++) {
            const candidate = resources.glyphEntriesPtr + resource * resources.glyphStride * 4;
            if (readI32(packet.view, candidate) === fontID && readI32(packet.view, candidate + 4) === glyphID &&
                readI32(packet.view, candidate + 8) === size26_6) { entry = candidate; break; }
          }
          if (entry < 0) return null;
          webGPUDecodeStage = "glyph-metadata:" + command + ":" + glyph + ":" + glyphID;
          const width = readI32(packet.view, entry + 12), height = readI32(packet.view, entry + 16);
          const stride = readI32(packet.view, entry + 20), bearingX = readI32(packet.view, entry + 24);
          const bearingY = readI32(packet.view, entry + 28), maskStart = readI32(packet.view, entry + 32);
          const maskLength = readI32(packet.view, entry + 36);
          if (width < 0 || width > 4096 || height < 0 || height > 4096 || stride < width ||
              stride > 16384 || stride * height > maskLength || maskStart < 0 || maskLength < 0 ||
              maskStart > resources.glyphBytes - maskLength) return null;
          webGPUDecodeStage = "glyph-placement:" + command + ":" + glyph + ":" + glyphID;
          const rawOffsetX = readI32(packet.view, glyphPayload + 16), rawOffsetY = readI32(packet.view, glyphPayload + 20);
          const rawBearingX = bearingX * 64, rawBearingY = bearingY * 64;
          const rawMaskWidth = width * 64, rawMaskHeight = height * 64;
          if (!Number.isSafeInteger(rawBearingX) || !Number.isSafeInteger(rawBearingY) ||
              !Number.isSafeInteger(rawMaskWidth) || !Number.isSafeInteger(rawMaskHeight)) return null;
          const offsetX = deviceSize(rawOffsetX), offsetY = deviceSize(rawOffsetY);
          const bearingXFixed = deviceSize(rawBearingX), bearingYFixed = deviceSize(rawBearingY);
          const maskWidthFixed = deviceSize(rawMaskWidth), maskHeightFixed = deviceSize(rawMaskHeight);
          const advanceX = deviceSize(readI32(packet.view, glyphPayload + 8));
          const advanceY = deviceSize(readI32(packet.view, glyphPayload + 12));
          if (offsetX === null || offsetY === null || bearingXFixed === null || bearingYFixed === null ||
              maskWidthFixed === null || maskHeightFixed === null || advanceX === null || advanceY === null) return null;
          const targetLeftFixed = checkedI32Add(penX, offsetX, bearingXFixed);
          const targetTopFixed = checkedI32Add(penY, -offsetY, -bearingYFixed);
          const nextPenX = checkedI32Add(penX, advanceX);
          const nextPenY = checkedI32Add(penY, advanceY);
          if (targetLeftFixed === null || targetTopFixed === null || nextPenX === null || nextPenY === null) return null;
          if (width > 0 && height > 0) {
            const targetLeft = Math.floor(targetLeftFixed / 64), targetTop = Math.floor(targetTopFixed / 64);
            const targetWidth = Math.ceil(maskWidthFixed / 64), targetHeight = Math.ceil(maskHeightFixed / 64);
            const targetRight = checkedI32Add(targetLeft, targetWidth), targetBottom = checkedI32Add(targetTop, targetHeight);
            if (targetWidth <= 0 || targetHeight <= 0 || targetRight === null || targetBottom === null) return null;
            const left = Math.max(clip.left, targetLeft), top = Math.max(clip.top, targetTop);
            const right = Math.min(clip.right, targetRight), bottom = Math.min(clip.bottom, targetBottom);
            if (left < right && top < bottom) {
              webGPUDecodeStage = "glyph-bounds:" + command + ":" + glyph + ":" + clipRecords.length + ":" + roundedClips.length;
              if (left < 0 || top < 0 || right > window.width || bottom > window.height) return null;
              const visiblePixels = (right - left) * (bottom - top);
              if (!Number.isSafeInteger(visiblePixels) || visiblePixels < 0 ||
                  glyphPixels > 64 * 1024 * 1024 - visiblePixels) return null;
              glyphPixels += visiblePixels;
              if (activeAffine) {
                if (affineSourcePixels > 64 * 1024 * 1024 - visiblePixels) return null;
                affineSourcePixels += visiblePixels;
              }
              const capturedClips = snapshotClips(left, top, right, bottom);
              if (!capturedClips) return null;
              const glyphIndex = glyphRecords.length;
              glyphRecords.push({ bounds: [targetLeft, targetTop, targetRight, targetBottom],
                source: [width, height, stride, maskStart], extra: [packedColor, 255, 0, 0] });
              appendPrimitive({ left, top, right, bottom, color: [0, 0, 0, 0],
                bounds: [targetLeft * 64, targetTop * 64, targetRight * 64, targetBottom * 64],
                radii: [0, 0, 0, 0], kind: 4, auxiliary: glyphIndex,
                clipStart: capturedClips.start, clipCount: capturedClips.count });
            }
          }
          penX = nextPenX;
          penY = nextPenY;
        }
      } else if (opcode === 6 && length === 30) {
        webGPUDecodeStage = "path-clip:" + command;
        if (roundedClips.length >= 8 || imageRecords.length >= 64) return null;
        const payload = packet.displayWordsPtr + (cursor + 12) * 4;
        const path = decodePathPayload(payload, command, false);
        if (!path) return null;
        const pathIndex = imageRecords.length;
        imageRecords.push({ bounds: [path.shapeLeft, path.shapeTop, path.shapeRight, path.shapeBottom],
          source: [path.sourceStart, path.sourceWords, path.pathMode, path.commandCount], extra: [0, 255, 0, 0] });
        roundedClips.push({ bounds: [path.shapeLeft, path.shapeTop, path.shapeRight, path.shapeBottom],
          radii: [-1, pathIndex, 0, 0], pathSegments: path.flattenedSegments });
        clip = { left: Math.max(clip.left, path.shapeLeft / 64), top: Math.max(clip.top, path.shapeTop / 64),
          right: Math.min(clip.right, path.shapeRight / 64), bottom: Math.min(clip.bottom, path.shapeBottom / 64) };
      } else if (opcode === 9 && length === 30) {
        webGPUDecodeStage = "path:" + command;
        if (imageRecords.length >= 64) return null;
        const payload = packet.displayWordsPtr + (cursor + 12) * 4;
        const path = decodePathPayload(payload, command, false);
        if (!path) return null;
        const left = Math.max(clip.left, path.shapeLeft / 64), top = Math.max(clip.top, path.shapeTop / 64);
        const right = Math.min(clip.right, path.shapeRight / 64), bottom = Math.min(clip.bottom, path.shapeBottom / 64);
        const samples = (right - left) * (bottom - top) * path.flattenedSegments * 16;
        webGPUDecodeStage = "path-samples:" + command + ":" + samples + ":" + pathSamples;
        if (left < 0 || top < 0 || right > window.width || bottom > window.height || left >= right || top >= bottom ||
            !Number.isSafeInteger(samples) || samples < 0 || pathSamples > 64 * 1024 * 1024 - samples) return null;
        pathSamples += samples;
        if (activeAffine) {
          const visiblePixels = (right - left) * (bottom - top);
          if (activeAffine.drawCount >= 8 || !Number.isSafeInteger(visiblePixels) || visiblePixels <= 0 ||
              affineSourcePixels > 64 * 1024 * 1024 - visiblePixels) return null;
          affineSourcePixels += visiblePixels;
          activeAffine.drawCount++;
        }
        const capturedClips = snapshotClips(left, top, right, bottom);
        if (!capturedClips) return null;
        const pathIndex = imageRecords.length;
        imageRecords.push({ bounds: [path.shapeLeft, path.shapeTop, path.shapeRight, path.shapeBottom],
          source: [path.sourceStart, path.sourceWords, path.pathMode, path.commandCount],
          extra: [path.packedColor, 255, 0, 0] });
        appendPrimitive({ left, top, right, bottom, color: [0, 0, 0, 0],
          bounds: [path.shapeLeft, path.shapeTop, path.shapeRight, path.shapeBottom], radii: [0, 0, 0, 0],
          kind: 7, auxiliary: pathIndex, clipStart: capturedClips.start, clipCount: capturedClips.count });
      } else if (opcode === 12 && length === 30) {
        webGPUDecodeStage = "path-stroke:" + command;
        if (imageRecords.length >= 64) return null;
        const payload = packet.displayWordsPtr + (cursor + 12) * 4;
        const path = decodePathPayload(payload, command, true);
        if (!path) return null;
        const scaledStrokeWidth = deviceSize(path.pathMode);
        if (scaledStrokeWidth === null || scaledStrokeWidth <= 0) return null;
        const halfWidth = Math.floor((scaledStrokeWidth + 1) / 2);
        const expandedLeft = checkedI32Add(path.shapeLeft, -halfWidth);
        const expandedTop = checkedI32Add(path.shapeTop, -halfWidth);
        const expandedRight = checkedI32Add(path.shapeRight, halfWidth);
        const expandedBottom = checkedI32Add(path.shapeBottom, halfWidth);
        if (expandedLeft === null || expandedTop === null || expandedRight === null || expandedBottom === null) return null;
        const left = Math.max(clip.left, Math.floor(expandedLeft / 64));
        const top = Math.max(clip.top, Math.floor(expandedTop / 64));
        const right = Math.min(clip.right, Math.ceil(expandedRight / 64));
        const bottom = Math.min(clip.bottom, Math.ceil(expandedBottom / 64));
        const samples = (right - left) * (bottom - top) * path.flattenedSegments * 16;
        webGPUDecodeStage = "path-stroke-samples:" + command + ":" + samples + ":" + pathSamples;
        if (left < 0 || top < 0 || right > window.width || bottom > window.height || left >= right || top >= bottom ||
            !Number.isSafeInteger(samples) || samples < 0 || pathSamples > 64 * 1024 * 1024 - samples) return null;
        pathSamples += samples;
        if (activeAffine) {
          const visiblePixels = (right - left) * (bottom - top);
          if (activeAffine.drawCount >= 8 || !Number.isSafeInteger(visiblePixels) || visiblePixels <= 0 ||
              affineSourcePixels > 64 * 1024 * 1024 - visiblePixels) return null;
          affineSourcePixels += visiblePixels;
          activeAffine.drawCount++;
        }
        const capturedClips = snapshotClips(left, top, right, bottom);
        if (!capturedClips) return null;
        const pathIndex = imageRecords.length;
        imageRecords.push({ bounds: [path.shapeLeft, path.shapeTop, path.shapeRight, path.shapeBottom],
          source: [path.sourceStart, path.sourceWords, 0, path.commandCount],
          extra: [path.packedColor, 255, halfWidth, path.flattenedSegments] });
        appendPrimitive({ left, top, right, bottom, color: [0, 0, 0, 0],
          bounds: [path.shapeLeft, path.shapeTop, path.shapeRight, path.shapeBottom], radii: [0, 0, 0, 0],
          kind: 8, auxiliary: pathIndex, clipStart: capturedClips.start, clipCount: capturedClips.count });
      } else if (opcode === 17 && length === 30) {
        if (imageRecords.length >= 64) return null;
        const resources = packet.resources;
        const payload = packet.displayWordsPtr + (cursor + 12) * 4;
        const fixedX = readI32(packet.view, payload), fixedY = readI32(packet.view, payload + 4);
        const fixedWidth = readI32(packet.view, payload + 8), fixedHeight = readI32(packet.view, payload + 12);
        const fixedRight = checkedI32Add(fixedX, fixedWidth), fixedBottom = checkedI32Add(fixedY, fixedHeight);
        if (!resources || resources.imageBytes < 0 || resources.imageBytes > 16 * 1024 * 1024 ||
            readI32(packet.view, payload + 16) !== 3 || fixedWidth <= 0 || fixedWidth > 2097152 ||
            fixedHeight <= 0 || fixedHeight > 2097152 || readI32(packet.view, payload + 15 * 4) < 0 ||
            readI32(packet.view, payload + 16 * 4) < 0 || readI32(packet.view, payload + 17 * 4) <= 0 ||
            fixedRight === null || fixedBottom === null) return null;
        let entry = -1;
        for (let resource = 0; resource < resources.imageCount; resource++) {
          const candidate = resources.imageEntriesPtr + resource * resources.imageStride * 4;
          let matches = true;
          for (let hash = 0; hash < 8; hash++) {
            if (readI32(packet.view, candidate + hash * 4) !== readI32(packet.view, payload + (5 + hash) * 4)) matches = false;
          }
          if (matches) { entry = candidate; break; }
        }
        if (entry < 0) return null;
        const sourceWidth = readI32(packet.view, entry + 9 * 4), sourceHeight = readI32(packet.view, entry + 10 * 4);
        const sourceStride = readI32(packet.view, entry + 11 * 4), sourceStart = readI32(packet.view, entry + 12 * 4);
        const sourceLength = readI32(packet.view, entry + 13 * 4), sourceFormat = readI32(packet.view, entry + 14 * 4);
        if (sourceWidth <= 0 || sourceWidth > 32768 || sourceHeight <= 0 || sourceHeight > 32768 ||
            sourceStride < sourceWidth * 4 || sourceStride > 2147483647 ||
            sourceHeight > Math.floor(2147483647 / sourceStride) || sourceStride * sourceHeight > sourceLength ||
            sourceStart < 0 || sourceLength < 0 || sourceStart > resources.imageBytes - sourceLength ||
            sourceWidth !== readI32(packet.view, payload + 13 * 4) ||
            sourceHeight !== readI32(packet.view, payload + 14 * 4) || sourceFormat !== 1) return null;
        const shapeLeft = alignedDevicePositionX(fixedX), shapeTop = alignedDevicePositionY(fixedY);
        const shapeRight = alignedDevicePositionX(fixedRight), shapeBottom = alignedDevicePositionY(fixedBottom);
        if (shapeLeft === null || shapeTop === null || shapeRight === null || shapeBottom === null ||
            shapeRight <= shapeLeft || shapeBottom <= shapeTop) return null;
        const left = Math.max(clip.left, shapeLeft / 64), top = Math.max(clip.top, shapeTop / 64);
        const right = Math.min(clip.right, shapeRight / 64), bottom = Math.min(clip.bottom, shapeBottom / 64);
        if (left < 0 || top < 0 || right > window.width || bottom > window.height || left >= right || top >= bottom) return null;
        const capturedClips = snapshotClips(left, top, right, bottom);
        if (!capturedClips) return null;
        const imageIndex = imageRecords.length;
        imageRecords.push({ bounds: [shapeLeft, shapeTop, shapeRight, shapeBottom],
          source: [sourceWidth, sourceHeight, sourceStride, sourceStart],
          extra: [255, 0, 0, 0] });
        if (activeAffine) {
          const visiblePixels = (right - left) * (bottom - top);
          if (activeAffine.drawCount >= 8 || !Number.isSafeInteger(visiblePixels) || visiblePixels <= 0 ||
              affineSourcePixels > 64 * 1024 * 1024 - visiblePixels) return null;
          affineSourcePixels += visiblePixels;
          activeAffine.drawCount++;
        }
        appendPrimitive({ left, top, right, bottom, color: [0, 0, 0, 0],
          bounds: [shapeLeft, shapeTop, shapeRight, shapeBottom], radii: [0, 0, 0, 0],
          kind: 6, auxiliary: imageIndex, clipStart: capturedClips.start, clipCount: capturedClips.count });
      } else if (opcode === 15 && length === 27) {
        if (shadowRecords.length >= 64) return null;
        const payload = packet.displayWordsPtr + (cursor + 12) * 4;
        const fixedX = readI32(packet.view, payload), fixedY = readI32(packet.view, payload + 4);
        const fixedWidth = readI32(packet.view, payload + 8), fixedHeight = readI32(packet.view, payload + 12);
        const packedColor = readI32(packet.view, payload + 16);
        const offsetX = readI32(packet.view, payload + 20), offsetY = readI32(packet.view, payload + 24);
        const blur = readI32(packet.view, payload + 28), spread = readI32(packet.view, payload + 32);
        const flags = readI32(packet.view, payload + 36), shadowOpacity = readI32(packet.view, payload + 40);
        const scaledBlur = alignedDeviceSize(blur);
        if (fixedWidth <= 0 || fixedHeight <= 0 || blur < 0 || scaledBlur === null || scaledBlur > 1024 ||
            spread < 0 || flags !== 2 || shadowOpacity < 0 || shadowOpacity > 255) return null;
        const transformedX = transformPosition(fixedX, translationX), transformedY = transformPosition(fixedY, translationY);
        const transformedWidth = transformSize(fixedWidth), transformedHeight = transformSize(fixedHeight);
        const transformedOffsetX = transformSize(offsetX), transformedOffsetY = transformSize(offsetY);
        const transformedSpread = transformSize(spread);
        if (transformedWidth === null || transformedWidth <= 0 || transformedHeight === null || transformedHeight <= 0 ||
            transformedOffsetX === null || transformedOffsetY === null || transformedSpread === null) return null;
        const shiftedX = transformedX === null ? null : checkedI32Add(transformedX, transformedOffsetX);
        const shiftedY = transformedY === null ? null : checkedI32Add(transformedY, transformedOffsetY);
        const sourceRight = shiftedX === null ? null : checkedI32Add(shiftedX, transformedWidth);
        const sourceBottom = shiftedY === null ? null : checkedI32Add(shiftedY, transformedHeight);
        const fixedLeft = shiftedX === null ? null : checkedI32Add(shiftedX, -transformedSpread);
        const fixedTop = shiftedY === null ? null : checkedI32Add(shiftedY, -transformedSpread);
        const fixedRight = sourceRight === null ? null : checkedI32Add(sourceRight, transformedSpread);
        const fixedBottom = sourceBottom === null ? null : checkedI32Add(sourceBottom, transformedSpread);
        const leftFixed = fixedLeft === null ? null : alignedDeviceFixed(fixedLeft);
        const topFixed = fixedTop === null ? null : alignedDeviceFixed(fixedTop);
        const rightFixed = fixedRight === null ? null : alignedDeviceFixed(fixedRight);
        const bottomFixed = fixedBottom === null ? null : alignedDeviceFixed(fixedBottom);
        if (leftFixed === null || topFixed === null || rightFixed === null || bottomFixed === null ||
            rightFixed <= leftFixed || bottomFixed <= topFixed) return null;
        const radii = [0, 0, 0, 0], shapeWidth = rightFixed - leftFixed, shapeHeight = bottomFixed - topFixed;
        for (let index = 0; index < 4; index++) {
          const radius = checkedI32Add(readI32(packet.view, payload + (11 + index) * 4), spread);
          const scaledRadius = radius === null ? null : alignedDeviceSize(radius);
          if (radius === null || radius < 0 || scaledRadius === null || scaledRadius > shapeWidth || scaledRadius > shapeHeight) return null;
          radii[index] = scaledRadius;
        }
        const blurRadius = scaledBlur / 64;
        const workLeft = Math.max(leftFixed / 64 - blurRadius, 0);
        const workTop = Math.max(topFixed / 64 - blurRadius, 0);
        const workRight = Math.min(rightFixed / 64 + blurRadius, window.width);
        const workBottom = Math.min(bottomFixed / 64 + blurRadius, window.height);
        const left = Math.max(clip.left, workLeft), top = Math.max(clip.top, workTop);
        const right = Math.min(clip.right, workRight), bottom = Math.min(clip.bottom, workBottom);
        if (left < right && top < bottom) {
          const visiblePixels = (right - left) * (bottom - top);
          if (activeAffine && (activeAffine.drawCount >= 8 || !Number.isSafeInteger(visiblePixels) || visiblePixels <= 0 ||
              affineSourcePixels > 64 * 1024 * 1024 - visiblePixels)) return null;
          const samples = (workRight - workLeft) * (workBottom - workTop) * (blurRadius * 2 + 1) * (blurRadius * 2 + 1);
          if (!Number.isSafeInteger(samples) || samples < 0 || shadowSamples > 64 * 1024 * 1024 - samples) return null;
          shadowSamples += samples;
          if (activeAffine) {
            affineSourcePixels += visiblePixels;
            activeAffine.drawCount++;
          }
          const capturedClips = snapshotClips(left, top, right, bottom);
          if (!capturedClips) return null;
          const shadowIndex = shadowRecords.length;
          shadowRecords.push({ bounds: [leftFixed, topFixed, rightFixed, bottomFixed], radii,
            work: [workLeft, workTop, workRight, workBottom], extra: [packedColor, shadowOpacity, blurRadius, 0] });
          appendPrimitive({ left, top, right, bottom, color: [0, 0, 0, 0],
            bounds: [leftFixed, topFixed, rightFixed, bottomFixed], radii, kind: 5, auxiliary: shadowIndex,
            clipStart: capturedClips.start, clipCount: capturedClips.count });
        }
      } else if ((opcode === 7 && length === 20) || ((opcode === 8 || opcode === 14) && length === 25)) {
        const payload = packet.displayWordsPtr + (cursor + 12) * 4;
        const fixedX = readI32(packet.view, payload), fixedY = readI32(packet.view, payload + 4);
        const fixedWidth = readI32(packet.view, payload + 8), fixedHeight = readI32(packet.view, payload + 12);
        const channelOffset = opcode === 8 || opcode === 14 ? 20 : 16;
        const red = readI32(packet.view, payload + channelOffset), green = readI32(packet.view, payload + channelOffset + 4);
        const blue = readI32(packet.view, payload + channelOffset + 8), alpha = readI32(packet.view, payload + channelOffset + 12);
        const fixedRight = fixedX + fixedWidth, fixedBottom = fixedY + fixedHeight;
        if (fixedWidth <= 0 || fixedHeight <= 0 || fixedRight < -2147483648 || fixedRight > 2147483647 ||
            fixedBottom < -2147483648 || fixedBottom > 2147483647 ||
            red < 0 || red > 255 || green < 0 || green > 255 || blue < 0 || blue > 255 || alpha < 0 || alpha > 255) return null;
        const shapeLeft = alignedDevicePositionX(fixedX), shapeTop = alignedDevicePositionY(fixedY);
        const shapeRight = alignedDevicePositionX(fixedRight), shapeBottom = alignedDevicePositionY(fixedBottom);
        if (shapeLeft === null || shapeTop === null || shapeRight === null || shapeBottom === null) return null;
        const radii = [0, 0, 0, 0];
        let auxiliary = 0;
        if (opcode === 8 || opcode === 14) {
          if (opcode === 8 && readI32(packet.view, payload + 16) !== 1) return null;
          if (opcode === 14) {
            auxiliary = alignedDeviceSize(readI32(packet.view, payload + 16));
            if (auxiliary === null || auxiliary <= 0 || auxiliary > shapeRight - shapeLeft ||
                auxiliary > shapeBottom - shapeTop) return null;
          }
          const shapeWidth = shapeRight - shapeLeft, shapeHeight = shapeBottom - shapeTop;
          for (let index = 0; index < 4; index++) {
            const radius = readI32(packet.view, payload + (9 + index) * 4);
            const scaledRadius = alignedDeviceSize(radius);
            if (radius < 0 || scaledRadius === null || scaledRadius > shapeWidth || scaledRadius > shapeHeight) return null;
            radii[index] = scaledRadius;
          }
        }
        const left = Math.max(clip.left, shapeLeft / 64), top = Math.max(clip.top, shapeTop / 64);
        const right = Math.min(clip.right, shapeRight / 64), bottom = Math.min(clip.bottom, shapeBottom / 64);
        if (left < 0 || top < 0 || right > window.width || bottom > window.height || left >= right || top >= bottom) return null;
        if (activeAffine) {
          const visiblePixels = (right - left) * (bottom - top);
          if (activeAffine.drawCount >= 8 || !Number.isSafeInteger(visiblePixels) || visiblePixels <= 0 ||
              affineSourcePixels > 64 * 1024 * 1024 - visiblePixels) return null;
          affineSourcePixels += visiblePixels;
          activeAffine.drawCount++;
        }
        const color = [red / 255, green / 255, blue / 255, alpha / 255];
        const capturedClips = snapshotClips(left, top, right, bottom);
        if (!capturedClips) return null;
        appendPrimitive({ left, top, right, bottom, color,
          bounds: [shapeLeft, shapeTop, shapeRight, shapeBottom], radii,
          kind: opcode === 8 ? 1 : opcode === 14 ? 2 : 0, auxiliary,
          clipStart: capturedClips.start, clipCount: capturedClips.count });
      } else return null;
      cursor += length;
    }
    if (cursor !== packet.displayWords || layerStack.length !== 1 || opacityScopes.length !== 0 || affineScopes.length !== 0 ||
        clipStack.length !== 0 || primitives.length === 0) return null;
    const stride = 72, vertices = new Uint8Array(primitives.length * 6 * stride), view = new DataView(vertices.buffer);
    let vertex = 0;
    for (const primitive of primitives) {
      const x0 = primitive.left * 2 / window.width - 1, x1 = primitive.right * 2 / window.width - 1;
      const y0 = 1 - primitive.top * 2 / window.height, y1 = 1 - primitive.bottom * 2 / window.height;
      for (const point of [[x0,y0],[x0,y1],[x1,y1],[x0,y0],[x1,y1],[x1,y0]]) {
        const base = vertex * stride;
        view.setFloat32(base, point[0], true); view.setFloat32(base + 4, point[1], true);
        for (let channel = 0; channel < 4; channel++) view.setFloat32(base + 8 + channel * 4, primitive.color[channel], true);
        for (let field = 0; field < 4; field++) view.setInt32(base + 24 + field * 4, primitive.bounds[field], true);
        for (let field = 0; field < 4; field++) view.setInt32(base + 40 + field * 4, primitive.radii[field], true);
        view.setUint32(base + 56, primitive.kind, true);
        view.setInt32(base + 60, primitive.auxiliary, true);
        view.setUint32(base + 64, primitive.clipStart, true);
        view.setUint32(base + 68, primitive.clipCount, true);
        vertex++;
      }
    }
    const compositeStride = 56;
    const composites = layers.length > 1 ? new Uint8Array((layers.length - 1) * 6 * compositeStride) : null;
    if (composites) {
      const compositeView = new DataView(composites.buffer);
      for (let layerIndex = 1; layerIndex < layers.length; layerIndex++) {
        const layer = layers[layerIndex];
        const x0 = layer.left * 2 / window.width - 1, x1 = layer.right * 2 / window.width - 1;
        const y0 = 1 - layer.top * 2 / window.height, y1 = 1 - layer.bottom * 2 / window.height;
        const u0 = layer.left / window.width, u1 = layer.right / window.width;
        const v0 = layer.top / window.height, v1 = layer.bottom / window.height;
        const points = [[x0,y0,u0,v0],[x0,y1,u0,v1],[x1,y1,u1,v1],
          [x0,y0,u0,v0],[x1,y1,u1,v1],[x1,y0,u1,v0]];
        layer.compositeFirstVertex = (layerIndex - 1) * 6;
        for (let pointIndex = 0; pointIndex < points.length; pointIndex++) {
          const base = ((layerIndex - 1) * 6 + pointIndex) * compositeStride;
          const point = points[pointIndex];
          compositeView.setFloat32(base, point[0], true);
          compositeView.setFloat32(base + 4, point[1], true);
          compositeView.setFloat32(base + 8, point[2], true);
          compositeView.setFloat32(base + 12, point[3], true);
          compositeView.setFloat32(base + 16, layer.opacity / 255, true);
          compositeView.setUint32(base + 20, layer.clipStart, true);
          compositeView.setUint32(base + 24, layer.clipCount, true);
          const matrix = layer.matrix || [65536, 0, 0, 65536];
          const translation = layer.translation || [0, 0];
          for (let field = 0; field < 4; field++) compositeView.setInt32(base + 28 + field * 4, matrix[field], true);
          compositeView.setInt32(base + 44, translation[0], true);
          compositeView.setInt32(base + 48, translation[1], true);
          compositeView.setUint32(base + 52, layer.mode || 0, true);
        }
      }
    }
    const clips = new Uint8Array(Math.max(1, clipRecords.length) * 32), clipView = new DataView(clips.buffer);
    for (let index = 0; index < clipRecords.length; index++) {
      const base = index * 32, record = clipRecords[index];
      for (let field = 0; field < 4; field++) clipView.setInt32(base + field * 4, record.bounds[field], true);
      for (let field = 0; field < 4; field++) clipView.setInt32(base + 16 + field * 4, record.radii[field], true);
    }
    const gradients = new Uint8Array(Math.max(1, gradientRecords.length) * 48), gradientView = new DataView(gradients.buffer);
    for (let index = 0; index < gradientRecords.length; index++) {
      const base = index * 48, record = gradientRecords[index];
      for (let field = 0; field < 4; field++) gradientView.setInt32(base + field * 4, record.line[field], true);
      for (let field = 0; field < 4; field++) gradientView.setInt32(base + 16 + field * 4, record.meta[field], true);
      gradientView.setInt32(base + 32, record.opacity, true);
    }
    const glyphs = new Uint8Array(Math.max(1, glyphRecords.length) * 48), glyphView = new DataView(glyphs.buffer);
    for (let index = 0; index < glyphRecords.length; index++) {
      const base = index * 48, record = glyphRecords[index];
      for (let field = 0; field < 4; field++) glyphView.setInt32(base + field * 4, record.bounds[field], true);
      for (let field = 0; field < 4; field++) glyphView.setInt32(base + 16 + field * 4, record.source[field], true);
      for (let field = 0; field < 4; field++) glyphView.setInt32(base + 32 + field * 4, record.extra[field], true);
    }
    const glyphMaskBytes = Math.max(4, (packet.resources.glyphBytes + 3) & ~3);
    const glyphMasks = new Uint8Array(glyphMaskBytes);
    if (packet.resources.glyphBytes > 0) glyphMasks.set(new Uint8Array(packet.view.buffer,
      packet.resources.glyphPixelsPtr, packet.resources.glyphBytes));
    const shadows = new Uint8Array(Math.max(1, shadowRecords.length) * 64), shadowView = new DataView(shadows.buffer);
    for (let index = 0; index < shadowRecords.length; index++) {
      const base = index * 64, record = shadowRecords[index];
      for (let field = 0; field < 4; field++) shadowView.setInt32(base + field * 4, record.bounds[field], true);
      for (let field = 0; field < 4; field++) shadowView.setInt32(base + 16 + field * 4, record.radii[field], true);
      for (let field = 0; field < 4; field++) shadowView.setInt32(base + 32 + field * 4, record.work[field], true);
      for (let field = 0; field < 4; field++) shadowView.setInt32(base + 48 + field * 4, record.extra[field], true);
    }
    const images = new Uint8Array(Math.max(1, imageRecords.length) * 48), imageView = new DataView(images.buffer);
    for (let index = 0; index < imageRecords.length; index++) {
      const base = index * 48, record = imageRecords[index];
      for (let field = 0; field < 4; field++) imageView.setInt32(base + field * 4, record.bounds[field], true);
      for (let field = 0; field < 4; field++) imageView.setInt32(base + 16 + field * 4, record.source[field], true);
      for (let field = 0; field < 4; field++) imageView.setInt32(base + 32 + field * 4, record.extra[field], true);
    }
    const imagePixelBytes = imageRecords.length === 0 ? 4 : Math.max(4, (packet.resources.imageBytes + 3) & ~3);
    const imagePixels = new Uint8Array(imagePixelBytes);
    if (imageRecords.length > 0 && packet.resources.imageBytes > 0) imagePixels.set(new Uint8Array(packet.view.buffer,
      packet.resources.imagePixelsPtr, packet.resources.imageBytes));
    webGPUDecodeStage = "";
    return { vertices, clips, gradients, glyphs, glyphMasks, shadows, images, imagePixels, layers, composites };
  };
  const submitWebGPUFillFrame = (window, frame) => {
    let buffer = null, clipBuffer = null, gradientBuffer = null, glyphBuffer = null, glyphMaskBuffer = null, shadowBuffer = null;
    let imageBuffer = null, imagePixelBuffer = null, compositeBuffer = null;
    const layerTextures = [];
    try {
      const context = ensureWebGPUSwapchain(window), pipeline = ensureWebGPUFillPipeline();
      const usage = globalThis.GPUBufferUsage;
      if (!context || !pipeline || !usage || typeof webGPUDevice.createBuffer !== "function" ||
          typeof webGPUDevice.createBindGroup !== "function" || typeof pipeline.getBindGroupLayout !== "function" ||
          typeof webGPUDevice.createCommandEncoder !== "function" || !webGPUDevice.queue || !frame ||
          !frame.vertices || !frame.clips || !frame.gradients || !frame.glyphs || !frame.glyphMasks || !frame.shadows ||
          !frame.images || !frame.imagePixels || !Array.isArray(frame.layers) || frame.layers.length < 1 || frame.layers.length > 9 ||
          !usage.STORAGE) return false;
      const needsLayers = frame.layers.length > 1;
      const textureUsage = globalThis.GPUTextureUsage;
      const compositePipeline = needsLayers ? ensureWebGPUCompositePipeline() : null;
        if (needsLayers && (!frame.composites || frame.composites.byteLength !== (frame.layers.length - 1) * 6 * 56 ||
          !textureUsage || !textureUsage.TEXTURE_BINDING || !textureUsage.RENDER_ATTACHMENT ||
          typeof webGPUDevice.createTexture !== "function" || typeof webGPUDevice.createSampler !== "function" ||
          !compositePipeline || typeof compositePipeline.getBindGroupLayout !== "function")) return false;
      buffer = webGPUDevice.createBuffer({ label: "tetra-surface-webgpu-vertices",
        size: frame.vertices.byteLength, usage: usage.VERTEX | usage.COPY_DST });
      clipBuffer = webGPUDevice.createBuffer({ label: "tetra-surface-webgpu-clip-records",
        size: frame.clips.byteLength, usage: usage.STORAGE | usage.COPY_DST });
      gradientBuffer = webGPUDevice.createBuffer({ label: "tetra-surface-webgpu-gradient-records",
        size: frame.gradients.byteLength, usage: usage.STORAGE | usage.COPY_DST });
      glyphBuffer = webGPUDevice.createBuffer({ label: "tetra-surface-webgpu-glyph-records",
        size: frame.glyphs.byteLength, usage: usage.STORAGE | usage.COPY_DST });
      glyphMaskBuffer = webGPUDevice.createBuffer({ label: "tetra-surface-webgpu-glyph-masks",
        size: frame.glyphMasks.byteLength, usage: usage.STORAGE | usage.COPY_DST });
      shadowBuffer = webGPUDevice.createBuffer({ label: "tetra-surface-webgpu-shadow-records",
        size: frame.shadows.byteLength, usage: usage.STORAGE | usage.COPY_DST });
      imageBuffer = webGPUDevice.createBuffer({ label: "tetra-surface-webgpu-image-records",
        size: frame.images.byteLength, usage: usage.STORAGE | usage.COPY_DST });
      imagePixelBuffer = webGPUDevice.createBuffer({ label: "tetra-surface-webgpu-image-pixels",
        size: frame.imagePixels.byteLength, usage: usage.STORAGE | usage.COPY_DST });
      if (needsLayers) compositeBuffer = webGPUDevice.createBuffer({ label: "tetra-surface-webgpu-composite-vertices",
        size: frame.composites.byteLength, usage: usage.VERTEX | usage.COPY_DST });
      webGPUDevice.queue.writeBuffer(buffer, 0, frame.vertices);
      webGPUDevice.queue.writeBuffer(clipBuffer, 0, frame.clips);
      webGPUDevice.queue.writeBuffer(gradientBuffer, 0, frame.gradients);
      webGPUDevice.queue.writeBuffer(glyphBuffer, 0, frame.glyphs);
      webGPUDevice.queue.writeBuffer(glyphMaskBuffer, 0, frame.glyphMasks);
      webGPUDevice.queue.writeBuffer(shadowBuffer, 0, frame.shadows);
      webGPUDevice.queue.writeBuffer(imageBuffer, 0, frame.images);
      webGPUDevice.queue.writeBuffer(imagePixelBuffer, 0, frame.imagePixels);
      if (compositeBuffer) webGPUDevice.queue.writeBuffer(compositeBuffer, 0, frame.composites);
      const bindGroup = webGPUDevice.createBindGroup({ layout: pipeline.getBindGroupLayout(0),
        entries: [{ binding: 0, resource: { buffer: clipBuffer } },
          { binding: 1, resource: { buffer: gradientBuffer } },
          { binding: 2, resource: { buffer: glyphBuffer } },
          { binding: 3, resource: { buffer: glyphMaskBuffer } },
          { binding: 4, resource: { buffer: shadowBuffer } },
          { binding: 5, resource: { buffer: imageBuffer } },
          { binding: 6, resource: { buffer: imagePixelBuffer } }] });
      const targetViews = [context.getCurrentTexture().createView()];
      const compositeBindGroups = [null];
      if (needsLayers) {
        for (let layerIndex = 1; layerIndex < frame.layers.length; layerIndex++) {
          const texture = webGPUDevice.createTexture({ label: "tetra-surface-webgpu-opacity-layer-" + layerIndex,
            size: { width: window.width, height: window.height, depthOrArrayLayers: 1 }, format: webGPUFormat,
            usage: textureUsage.RENDER_ATTACHMENT | textureUsage.TEXTURE_BINDING });
          const view = texture.createView();
          layerTextures.push(texture);
          targetViews.push(view);
          compositeBindGroups.push(webGPUDevice.createBindGroup({ layout: compositePipeline.getBindGroupLayout(0),
            entries: [{ binding: 0, resource: { buffer: clipBuffer } },
              { binding: 5, resource: { buffer: imageBuffer } },
              { binding: 6, resource: { buffer: imagePixelBuffer } },
              { binding: 8, resource: view }] }));
        }
      }
      const encoder = webGPUDevice.createCommandEncoder();
      const beginPass = (view, clear) => encoder.beginRenderPass({ colorAttachments: [{
        view, clearValue: { r: 0, g: 0, b: 0, a: 0 }, loadOp: clear ? "clear" : "load", storeOp: "store",
      }] });
      const recordLayer = (layerIndex) => {
        const layer = frame.layers[layerIndex];
        if (!layer || !Array.isArray(layer.operations)) throw new Error("invalid WebGPU opacity layer");
        let fresh = true;
        for (const operation of layer.operations) {
          if (operation && operation.kind === 0) {
            if (!Number.isInteger(operation.first) || !Number.isInteger(operation.count) || operation.first < 0 ||
                operation.count <= 0 || operation.first > frame.vertices.byteLength / (6 * 72) - operation.count)
              throw new Error("invalid WebGPU opacity primitive range");
            const pass = beginPass(targetViews[layerIndex], fresh);
            pass.setPipeline(pipeline); pass.setBindGroup(0, bindGroup); pass.setVertexBuffer(0, buffer);
            pass.draw(operation.count * 6, 1, operation.first * 6); pass.end();
            fresh = false;
          } else if (operation && operation.kind === 1) {
            const child = operation.layer;
            if (!Number.isInteger(child) || child <= layerIndex || child >= frame.layers.length)
              throw new Error("invalid WebGPU opacity child");
            recordLayer(child);
            const pass = beginPass(targetViews[layerIndex], fresh);
            pass.setPipeline(compositePipeline); pass.setBindGroup(0, compositeBindGroups[child]);
            pass.setVertexBuffer(0, compositeBuffer);
            pass.draw(6, 1, frame.layers[child].compositeFirstVertex); pass.end();
            fresh = false;
          } else throw new Error("invalid WebGPU opacity operation");
        }
        if (fresh) {
          const pass = beginPass(targetViews[layerIndex], true);
          pass.end();
        }
      };
      recordLayer(0);
      webGPUDevice.queue.submit([encoder.finish()]);
      if (window.canvas.style) {
        if (window.cpuDisplay === null) window.cpuDisplay = window.canvas.style.display;
        window.canvas.style.display = "none";
      }
      if (window.gpuCanvas.style) window.gpuCanvas.style.display = window.cpuDisplay === null ? "" : window.cpuDisplay;
      window.gpuVisible = true;
      return true;
    } catch (error) {
      webGPUDiagnostic = String(error && error.message || error || "WebGPU frame failed");
      emitWebGPUState();
      return false;
    } finally {
      try { if (buffer && typeof buffer.destroy === "function") buffer.destroy(); } catch (_) {}
      try { if (clipBuffer && typeof clipBuffer.destroy === "function") clipBuffer.destroy(); } catch (_) {}
      try { if (gradientBuffer && typeof gradientBuffer.destroy === "function") gradientBuffer.destroy(); } catch (_) {}
      try { if (glyphBuffer && typeof glyphBuffer.destroy === "function") glyphBuffer.destroy(); } catch (_) {}
      try { if (glyphMaskBuffer && typeof glyphMaskBuffer.destroy === "function") glyphMaskBuffer.destroy(); } catch (_) {}
      try { if (shadowBuffer && typeof shadowBuffer.destroy === "function") shadowBuffer.destroy(); } catch (_) {}
      try { if (imageBuffer && typeof imageBuffer.destroy === "function") imageBuffer.destroy(); } catch (_) {}
      try { if (imagePixelBuffer && typeof imagePixelBuffer.destroy === "function") imagePixelBuffer.destroy(); } catch (_) {}
      try { if (compositeBuffer && typeof compositeBuffer.destroy === "function") compositeBuffer.destroy(); } catch (_) {}
      for (const texture of layerTextures) {
        try { if (texture && typeof texture.destroy === "function") texture.destroy(); } catch (_) {}
      }
    }
  };
  const requestApplicationStep = () => {
    const instance = app(), step = instance && instance.exports && instance.exports.tetra_surface_web_step;
    if (typeof step !== "function" || applicationStepPending) return;
    applicationStepPending = true;
    const run = () => {
      applicationStepPending = false;
      const status = step() | 0;
      if (options && typeof options.onApplicationStep === "function") options.onApplicationStep(status);
      const profile = instance && instance.exports && instance.exports.tetra_surface_web_profile;
      if (options && typeof options.profileSink === "function" && typeof profile === "function") {
        const values = [];
        for (let index = 0; index < 64; index++) {
          const value = profile(index | 0) | 0;
          if (value < 0) break;
          values.push(value);
        }
        try { options.profileSink(values); } catch (_) {}
      }
      const animationActive = instance && instance.exports && instance.exports.tetra_surface_web_animation_active;
      if (status === 0 && typeof animationActive === "function" && (animationActive() | 0) !== 0 &&
          typeof globalThis.requestAnimationFrame === "function") {
        globalThis.requestAnimationFrame(() => requestApplicationStep());
      }
    };
    if (typeof globalThis.queueMicrotask === "function") globalThis.queueMicrotask(run);
    else Promise.resolve().then(run);
  };
  const dataView = () => {
    const instance = app();
    const memory = instance && instance.exports && instance.exports.memory;
    return memory instanceof WebAssembly.Memory ? new DataView(memory.buffer) : null;
  };
  const checkedRange = (ptr, length, alignment = 1) => {
    ptr |= 0; length |= 0;
    const view = dataView();
    if (!view || ptr < 0 || length < 0 || ptr % alignment !== 0 || ptr > view.byteLength - length) return null;
    return { view, ptr, length };
  };
  const readI32 = (view, ptr) => view.getInt32(ptr, true);
  const writeI32 = (view, ptr, value) => view.setInt32(ptr, value | 0, true);
  const settingsKey = (range) => {
    if (!range || range.length < 1 || range.length > 64) return null;
    let key = "";
    for (let index = 0; index < range.length; index++) {
      const value = range.view.getUint8(range.ptr + index);
      const valid = value >= 97 && value <= 122 || value >= 48 && value <= 57 || value === 46 || value === 95 || value === 45;
      if (!valid) return null;
      key += String.fromCharCode(value);
    }
    return "tetra.surface.v2." + key;
  };
  const settingsStorage = () => {
    if (options && options.storage) return options.storage;
    try { return globalThis.localStorage || null; } catch (_) { return null; }
  };
  const storageGet = (storage, key) => storage instanceof Map ? storage.get(key) : storage.getItem(key);
  const storageSet = (storage, key, value) => storage instanceof Map ? storage.set(key, value) : storage.setItem(key, value);
  const encodeSettings = (bytes) => {
    let value = "v2:";
    for (let index = 0; index < bytes.length; index++) value += bytes[index].toString(16).padStart(2, "0");
    return value;
  };
  const decodeSettings = (value) => {
    if (typeof value !== "string" || !value.startsWith("v2:") || ((value.length - 3) & 1) !== 0) return null;
    const length = (value.length - 3) >> 1;
    if (length > MAX_SETTINGS_BYTES) return null;
    const bytes = new Uint8Array(length);
    for (let index = 0; index < length; index++) {
      const pair = value.slice(3 + index * 2, 5 + index * 2);
      if (!/^[0-9a-f]{2}$/.test(pair)) return null;
      bytes[index] = Number.parseInt(pair, 16);
    }
    return bytes;
  };
  const align8 = (value) => (value + 7) & ~7;
  const align16 = (value) => (value + 15) & ~15;
  const align4096 = (value) => (value + 4095) & ~4095;
  const releaseOwnedFrameBlock = (ptr, capacity) => {
    ptr |= 0; capacity |= 0;
    if (ptr <= 0 || capacity <= 0) return;
    activeOwnedFrameBytes = Math.max(0, activeOwnedFrameBytes - capacity);
    freeFrameBlocks.push({ ptr, capacity });
    freeFrameBlocks.sort((left, right) => left.ptr - right.ptr);
    for (let index = 0; index + 1 < freeFrameBlocks.length;) {
      const left = freeFrameBlocks[index], right = freeFrameBlocks[index + 1];
      if (left.ptr + left.capacity === right.ptr) {
        left.capacity += right.capacity; freeFrameBlocks.splice(index + 1, 1);
      } else index++;
    }
  };
  const reserveOwnedFrameLease = (spec, replacedCapacity = 0) => {
    const instance = app(), exports = instance && instance.exports;
    const memory = exports && exports.memory, cursor = exports && exports.__tetra_heap_cursor;
    const stride = spec.width * 4, required = stride * spec.height;
    if (!(memory instanceof WebAssembly.Memory) || !(cursor instanceof WebAssembly.Global) ||
        !Number.isSafeInteger(required) || required <= 0 || required > MAX_OWNED_FRAME_BYTES) return null;
    const capacity = align4096(required);
    if (capacity <= 0 || activeOwnedFrameBytes - (replacedCapacity | 0) > MAX_OWNED_FRAME_BYTES - capacity) return null;
    let blockIndex = -1;
    for (let index = 0; index < freeFrameBlocks.length; index++) {
      if (freeFrameBlocks[index].capacity >= capacity && (blockIndex < 0 || freeFrameBlocks[index].capacity < freeFrameBlocks[blockIndex].capacity)) blockIndex = index;
    }
    let ptr = 0;
    if (blockIndex >= 0) {
      const block = freeFrameBlocks[blockIndex]; ptr = block.ptr;
      if (block.capacity === capacity) freeFrameBlocks.splice(blockIndex, 1);
      else { block.ptr += capacity; block.capacity -= capacity; }
    } else {
      ptr = align16(cursor.value | 0);
      const end = ptr + capacity;
      if (ptr <= 0 || end <= ptr || end > 0x7fffffff) return null;
      if (end > memory.buffer.byteLength) {
        const pages = Math.ceil((end - memory.buffer.byteLength) / 65536);
        try { memory.grow(pages); } catch (_) { return null; }
      }
      cursor.value = end;
    }
    activeOwnedFrameBytes += capacity;
    return { ptr, capacity, stride, owned: true };
  };
  const canvasForWindow = (spec, handle) => {
    if (options && typeof options.createCanvas === "function") return options.createCanvas(spec, handle);
    return options && options.canvas ? options.canvas : null;
  };
  const frameLeaseForWindow = (spec, handle) => {
    if (options && typeof options.createFrameLease === "function") return options.createFrameLease(spec, handle, app());
    if (options && options.frameLease) return options.frameLease;
    return reserveOwnedFrameLease(spec);
  };
  const applyWindowResize = (window, logicalWidth, logicalHeight) => {
    logicalWidth = Math.round(logicalWidth); logicalHeight = Math.round(logicalHeight);
    if (logicalWidth <= 0 || logicalHeight <= 0 || logicalWidth > 8192 || logicalHeight > 8192) return false;
    if (window.leaseActive) { window.pendingResize = { logicalWidth, logicalHeight }; return true; }
    const width26_6 = logicalWidth * 64, height26_6 = logicalHeight * 64;
    const width = Math.floor((width26_6 * window.scale + 4095) / 4096);
    const height = Math.floor((height26_6 * window.scale + 4095) / 4096);
    if (width <= 0 || height <= 0 || width > 8192 || height > 8192) return false;
    let lease = { ptr: window.pixelsPtr, capacity: window.pixelCapacity, stride: window.stride };
    if (lease.stride < width * 4 || lease.capacity < lease.stride * height) {
      const nextSpec = { width, height, width26_6, height26_6, scale: window.scale };
      if (options && typeof options.resizeFrameLease === "function") lease = options.resizeFrameLease(nextSpec, window.handle, app());
      else if (window.frameOwned) lease = reserveOwnedFrameLease(nextSpec, window.pixelCapacity);
      else return false;
    }
    const pixelsPtr = lease && lease.ptr | 0, pixelCapacity = lease && lease.capacity | 0, stride = lease && lease.stride | 0;
    if (!lease || pixelsPtr < 0 || pixelCapacity < stride * height || stride < width * 4 || !checkedRange(pixelsPtr, pixelCapacity, 1)) {
      if (lease && lease.owned === true) releaseOwnedFrameBlock(pixelsPtr, pixelCapacity);
      return false;
    }
    if (window.frameOwned && lease.ptr !== window.pixelsPtr) releaseOwnedFrameBlock(window.pixelsPtr, window.pixelCapacity);
    window.width = width; window.height = height; window.width26_6 = width26_6; window.height26_6 = height26_6;
    window.pixelsPtr = pixelsPtr; window.pixelCapacity = pixelCapacity; window.stride = stride;
    window.frameOwned = lease.owned === true;
    window.canvas.width = width; window.canvas.height = height;
    window.image = window.context.createImageData(width, height);
    if (window.gpuCanvas) {
      window.gpuCanvas.width = width; window.gpuCanvas.height = height;
      window.pendingWebGPUFrame = null;
    }
    queueEvent(window, { kind: 13, code: 0, x: width26_6, y: height26_6, modifiers: 0,
      timestamp: 0, flags: 0, text: new Uint8Array(0) });
    return true;
  };
  const observeWindowResize = (window) => {
    const Observer = options && options.ResizeObserver || globalThis.ResizeObserver;
    if (typeof Observer !== "function") return;
    const observer = new Observer((entries) => {
      const entry = entries && entries[entries.length - 1];
      const rect = entry && entry.contentRect;
      if (!rect) return;
      const logicalWidth = Math.round(rect.width), logicalHeight = Math.round(rect.height);
      if (logicalWidth * 64 === window.width26_6 && logicalHeight * 64 === window.height26_6) return;
      applyWindowResize(window, logicalWidth, logicalHeight);
    });
    if (observer && typeof observer.observe === "function") {
      observer.observe(window.canvas);
      window.resizeObserver = observer;
    }
  };
  const queueEvent = (window, event) => {
    event.serial = eventSerial++;
    if (event.kind === 4 && window.events.length > 0) {
      const tail = window.events[window.events.length - 1];
      if (tail.kind === 4) { window.events[window.events.length - 1] = event; requestApplicationStep(); return; }
    }
    window.events.push(event);
    requestApplicationStep();
  };
  const eventTime = (event) => Math.max(0, Math.min(0x7fffffff, Math.trunc(event.timeStamp || 0)));
  const modifiers = (event) =>
    (event.shiftKey ? 1 : 0) | (event.ctrlKey ? 2 : 0) |
    (event.altKey ? 4 : 0) | (event.metaKey ? 8 : 0);
  const utf8 = (value) => encoder.encode(String(value || ""));
  const attachEvents = (window) => {
    const canvas = window.canvas;
    if (!canvas || typeof canvas.addEventListener !== "function") return;
    const on = (name, listener) => {
      canvas.addEventListener(name, listener);
      window.listeners.push([name, listener]);
    };
    const pointer = (kind) => (event) => {
      const rect = typeof canvas.getBoundingClientRect === "function" ? canvas.getBoundingClientRect() : { left: 0, top: 0 };
      queueEvent(window, { kind, code: event.button | 0,
        x: Math.round(((event.clientX || 0) - rect.left) * 64),
        y: Math.round(((event.clientY || 0) - rect.top) * 64),
        modifiers: modifiers(event), timestamp: eventTime(event), flags: event.pointerId | 0, text: new Uint8Array(0) });
    };
    on("pointerdown", pointer(2));
    on("pointerup", pointer(3));
    on("pointermove", pointer(4));
    on("pointercancel", pointer(5));
    on("keydown", (event) => {
      if ((event.keyCode | 0) === 9 && typeof event.preventDefault === "function") event.preventDefault();
      queueEvent(window, { kind: 6, code: event.keyCode | 0, x: 0, y: 0,
        modifiers: modifiers(event), timestamp: eventTime(event), flags: event.repeat ? 1 : 0, text: new Uint8Array(0) });
    });
    on("keyup", (event) => queueEvent(window, { kind: 7, code: event.keyCode | 0, x: 0, y: 0,
      modifiers: modifiers(event), timestamp: eventTime(event), flags: 0, text: new Uint8Array(0) }));
    on("beforeinput", (event) => {
      if (event.inputType === "insertText" && event.data) queueEvent(window, { kind: 8, code: 0, x: 0, y: 0,
        modifiers: 0, timestamp: eventTime(event), flags: 0, text: utf8(event.data) });
    });
    on("compositionstart", (event) => queueEvent(window, { kind: 9, code: 0, x: 0, y: 0,
      modifiers: 0, timestamp: eventTime(event), flags: 0, text: new Uint8Array(0) }));
    on("compositionupdate", (event) => queueEvent(window, { kind: 10, code: 0, x: 0, y: 0,
      modifiers: 0, timestamp: eventTime(event), flags: 0, text: utf8(event.data) }));
    on("compositionend", (event) => queueEvent(window, { kind: 11, code: 0, x: 0, y: 0,
      modifiers: 0, timestamp: eventTime(event), flags: 0, text: utf8(event.data) }));
    on("focus", (event) => queueEvent(window, { kind: 15, code: 0, x: 0, y: 0,
      modifiers: 0, timestamp: eventTime(event), flags: 0, text: new Uint8Array(0) }));
    on("blur", (event) => queueEvent(window, { kind: 16, code: 0, x: 0, y: 0,
      modifiers: 0, timestamp: eventTime(event), flags: 0, text: new Uint8Array(0) }));
    on("paste", (event) => {
      const text = event.clipboardData && event.clipboardData.getData ? event.clipboardData.getData("text/plain") : "";
      clipboard = utf8(text);
      if (clipboard.length) queueEvent(window, { kind: 8, code: 0, x: 0, y: 0,
        modifiers: 0, timestamp: eventTime(event), flags: 0, text: clipboard });
    });
  };
  const attachLifecycleEvents = (window) => {
    const target = options && options.lifecycleTarget || globalThis;
    if (!target || typeof target.addEventListener !== "function") return;
    const pagehide = (event) => {
      if (window.closeQueued || !windows.has(window.handle)) return;
      window.closeQueued = true;
      queueEvent(window, { kind: 1, code: 0, x: 0, y: 0, modifiers: 0,
        timestamp: eventTime(event || {}), flags: 0, text: new Uint8Array(0) });
    };
    target.addEventListener("pagehide", pagehide);
    window.lifecycleListeners.push([target, "pagehide", pagehide]);
  };

  const validatePacket = (packetPtr, packetLen, expectedWindow) => {
    const range = checkedRange(packetPtr, packetLen, 1);
    if (!range || packetLen < SURFACE_HOST_V2_HEADER_BYTES || packetLen > SURFACE_HOST_V2_MAX_PACKET_BYTES) return null;
    const { view, ptr } = range;
    if (readI32(view, ptr) !== PACKET_MAGIC || readI32(view, ptr + 4) !== 2 ||
        readI32(view, ptr + 8) !== 256 || readI32(view, ptr + 12) !== packetLen ||
        readI32(view, ptr + 16) !== 0 || readI32(view, ptr + 20) !== expectedWindow ||
        readI32(view, ptr + 24) <= 0 || readI32(view, ptr + 44) !== 5) return null;
    if (readI32(view, ptr + 48) !== 0) return null;
    for (let word = 48; word < 64; word++) if (readI32(view, ptr + word * 4) !== 0) return null;
    let expected = 256;
    const sections = [];
    for (let index = 0; index < 5; index++) {
      const offset = readI32(view, ptr + (13 + index * 2) * 4);
      const length = readI32(view, ptr + (14 + index * 2) * 4);
      if (offset !== expected || offset < 0 || length < 0 || (offset & 7) !== 0 || offset > packetLen - length) return null;
      sections.push({ offset, length });
      for (let padding = offset + length; padding < align8(offset + length); padding++)
        if (view.getUint8(ptr + padding) !== 0) return null;
      expected = align8(offset + length);
    }
    if (expected !== packetLen) return null;
    const generation = readI32(view, ptr + 24);
    const display = sections[0], damage = sections[2], metricsSection = sections[3];
    const resourcesSection = sections[1];
    if (display.length < 24 || readI32(view, ptr + display.offset) !== 843859028 ||
        readI32(view, ptr + display.offset + 4) !== 2 || readI32(view, ptr + display.offset + 8) !== generation ||
        readI32(view, ptr + display.offset + 20) !== 0) return null;
    const displayWords = readI32(view, ptr + display.offset + 12);
    const spanWords = readI32(view, ptr + display.offset + 16);
    if (displayWords < 11 || spanWords < 2 || display.length !== 24 + (displayWords + spanWords) * 4) return null;
    const wordsPtr = ptr + display.offset + 24;
    if (readI32(view, wordsPtr) !== 1145850956 || readI32(view, wordsPtr + 4) !== generation ||
        readI32(view, wordsPtr + 8) !== displayWords || readI32(view, wordsPtr + 16) !== 0) return null;
    const commandCount = readI32(view, wordsPtr + 12);
    if (commandCount < 0) return null;
    let commandCursor = 11;
    let promotableLayers = 0;
    for (let command = 0; command < commandCount; command++) {
      if (commandCursor > displayWords - 12) return null;
      const opcode = readI32(view, wordsPtr + commandCursor * 4);
      const recordLength = readI32(view, wordsPtr + (commandCursor + 1) * 4);
      if (recordLength < 12 || recordLength > displayWords - commandCursor) return null;
      if (opcode === 19) promotableLayers++;
      commandCursor += recordLength;
    }
    if (commandCursor !== displayWords) return null;
    const spansPtr = wordsPtr + displayWords * 4;
    const spanCount = readI32(view, spansPtr + 4);
    if (readI32(view, spansPtr) !== 1145850956 || spanCount < 0 || spanWords !== 2 + spanCount * 6) return null;
    let frameResources = null;
    if (resourcesSection.length < 40) return null;
    {
      const resourcesPtr = ptr + resourcesSection.offset;
      const resourceGeneration = readI32(view, resourcesPtr + 8);
      const glyphCount = readI32(view, resourcesPtr + 12);
      const glyphStride = readI32(view, resourcesPtr + 16);
      const imageCount = readI32(view, resourcesPtr + 20);
      const imageStride = readI32(view, resourcesPtr + 24);
      const glyphBytes = readI32(view, resourcesPtr + 28);
      const imageBytes = readI32(view, resourcesPtr + 32);
      if (readI32(view, resourcesPtr) !== RESOURCE_MAGIC || readI32(view, resourcesPtr + 4) !== 2 ||
          resourceGeneration !== generation || glyphCount < 0 || glyphStride !== 11 || imageCount < 0 ||
          imageStride !== 15 || glyphBytes < 0 || imageBytes < 0 || readI32(view, resourcesPtr + 36) !== 0) return null;
      const glyphMetadataBytes = glyphCount * glyphStride * 4;
      const imageMetadataBytes = imageCount * imageStride * 4;
      if (!Number.isSafeInteger(glyphMetadataBytes) || !Number.isSafeInteger(imageMetadataBytes) ||
          40 + glyphMetadataBytes + imageMetadataBytes + glyphBytes + imageBytes !== resourcesSection.length) return null;
      for (let index = 0; index < glyphCount; index++) {
        const entry = resourcesPtr + 40 + index * glyphStride * 4;
        const glyphStart = readI32(view, entry + 8 * 4), glyphLength = readI32(view, entry + 9 * 4);
        if (readI32(view, entry + 10 * 4) !== generation || glyphStart < 0 || glyphLength < 0 ||
            glyphStart > glyphBytes - glyphLength) return null;
      }
      const imagesPtr = resourcesPtr + 40 + glyphMetadataBytes;
      for (let index = 0; index < imageCount; index++) {
        const entry = imagesPtr + index * imageStride * 4;
        const imageStart = readI32(view, entry + 12 * 4), imageLength = readI32(view, entry + 13 * 4);
        if (readI32(view, entry + 8 * 4) !== generation || imageStart < 0 || imageLength < 0 ||
            imageStart > imageBytes - imageLength) return null;
      }
      frameResources = { generation, glyphCount, glyphStride, imageCount, imageStride, glyphBytes, imageBytes,
        glyphEntriesPtr: resourcesPtr + 40, imageEntriesPtr: imagesPtr,
        glyphPixelsPtr: imagesPtr + imageMetadataBytes, imagePixelsPtr: imagesPtr + imageMetadataBytes + glyphBytes };
    }
    if (damage.length < 24 || readI32(view, ptr + damage.offset) !== DAMAGE_MAGIC ||
        readI32(view, ptr + damage.offset + 4) !== 2 || readI32(view, ptr + damage.offset + 8) !== generation) return null;
    const count = readI32(view, ptr + damage.offset + 12);
    const tileSize = readI32(view, ptr + damage.offset + 16);
    if (count < 0 || tileSize !== 64 || damage.length !== 24 + count * 8 || readI32(view, ptr + damage.offset + 20) !== 0) return null;
    let metrics = null;
    if (metricsSection.length !== 0) {
      if (metricsSection.length !== 48) return null;
      const metricsPtr = ptr + metricsSection.offset;
      const flags = readI32(view, metricsPtr + 12);
      if (readI32(view, metricsPtr) !== 844383565 || readI32(view, metricsPtr + 4) !== 2 ||
          readI32(view, metricsPtr + 8) !== generation || flags < 0 || flags > 7 ||
          readI32(view, metricsPtr + 44) !== 0) return null;
      const words = [];
      for (let index = 4; index <= 10; index++) {
        const value = readI32(view, metricsPtr + index * 4);
        if (value < 0) return null;
        words.push(value);
      }
      if ((flags & 1) === 0 && (words[0] !== 0 || words[1] !== 0) ||
          (flags & 2) === 0 && (words[2] !== 0 || words[3] !== 0) ||
          (flags & 4) === 0 && (words[4] !== 0 || words[5] !== 0)) return null;
      metrics = { generation, flags, frameBuildMicros: words[0], rasterMicros: words[1],
        allocationCount: words[2], allocatedBytes: words[3], inputTimestampMS: words[4],
        inputSerial: words[5], workerWakeups: words[6] };
    }
    return { view, ptr, generation, damage, resources: frameResources, promotableLayers, count, tileSize,
      displayWordsPtr: wordsPtr, displayWords, commandCount,
      metrics, width26_6: readI32(view, ptr + 28), height26_6: readI32(view, ptr + 32), scale26_6: readI32(view, ptr + 36) };
  };

  const ACCESSIBILITY_MAGIC = 844644692;
  const accessibilityRoles = new Map([[1, "application"], [2, "toolbar"], [3, "navigation"], [4, "tree"],
    [5, "tablist"], [7, "button"], [8, "textbox"], [9, "combobox"], [10, "menu"], [11, "dialog"],
    [12, "progressbar"], [13, "status"], [14, "tooltip"], [15, "table"], [16, "list"], [17, "alert"]]);
  const parseAccessibility = (payloadPtr, payloadLen) => {
    const payload = checkedRange(payloadPtr, payloadLen | 0, 1);
    if (!payload || payload.length < 32) return null;
    const { view, ptr } = payload;
    const generation = readI32(view, ptr + 8), count = readI32(view, ptr + 12);
    const recordWords = readI32(view, ptr + 16), textOffset = readI32(view, ptr + 20);
    const textLength = readI32(view, ptr + 24), total = readI32(view, ptr + 28);
    if (readI32(view, ptr) !== ACCESSIBILITY_MAGIC || readI32(view, ptr + 4) !== 2 || generation <= 0 ||
        count <= 0 || recordWords !== 24 || textLength < 0 || total !== payload.length ||
        count > Math.floor((payload.length - 32) / 96) || textOffset !== 32 + count * 96 ||
        textOffset > payload.length - textLength) return null;
    const decoder = new TextDecoder("utf-8", { fatal: true });
    const decodeText = (base, field) => {
      const start = readI32(view, base + field), length = readI32(view, base + field + 4);
      if (start === -1 && length === 0) return "";
      if (start < 0 || length < 0 || start > textLength - length) throw new Error("accessibility text range");
      return decoder.decode(new Uint8Array(view.buffer, ptr + textOffset + start, length));
    };
    const nodes = [], keys = new Set();
    let focusedCount = 0;
    try {
      for (let index = 0; index < count; index++) {
        const base = ptr + 32 + index * 96, key = readI32(view, base) + ":" + readI32(view, base + 4);
        const parent = readI32(view, base + 8) + ":" + readI32(view, base + 12);
        const labelledBy = readI32(view, base + 68) + ":" + readI32(view, base + 72);
        const describedBy = readI32(view, base + 76) + ":" + readI32(view, base + 80);
        const flags = readI32(view, base + 20), width = readI32(view, base + 60), height = readI32(view, base + 64);
        if (key === "-1:-1" || keys.has(key) || flags < 0 || flags > 63 || width < 0 || height < 0 ||
            readI32(view, base + 92) !== 0) return null;
        if (flags & 32) focusedCount++;
        if (focusedCount > 1) return null;
        keys.add(key);
        nodes.push({ key, keyHi: readI32(view, base), keyLo: readI32(view, base + 4), parent, role: readI32(view, base + 16), flags, actions: readI32(view, base + 24),
          name: decodeText(base, 28), description: decodeText(base, 36), value: decodeText(base, 44),
          x: readI32(view, base + 52), y: readI32(view, base + 56), width, height, labelledBy, describedBy,
          focusOrder: readI32(view, base + 84), readingOrder: readI32(view, base + 88) });
      }
    } catch (_) { return null; }
    for (const node of nodes) for (const relation of [node.parent, node.labelledBy, node.describedBy])
      if (relation !== "-1:-1" && !keys.has(relation)) return null;
    return { generation, nodes };
  };
  const applyAccessibilityMirror = (window, tree) => {
    var root = window.accessibilityRoot || (options && options.accessibilityRoot);
    const documentRef = (root && root.ownerDocument) || globalThis.document;
    if (!root && documentRef && typeof documentRef.createElement === "function") {
      root = documentRef.createElement("div");
      root.setAttribute("data-tetra-accessibility", String(window.handle));
      if (root.style) {
        root.style.position = "absolute"; root.style.left = "0"; root.style.top = "0";
        root.style.width = "0"; root.style.height = "0"; root.style.pointerEvents = "none";
      }
      if (window.canvas.parentNode && typeof window.canvas.parentNode.appendChild === "function") window.canvas.parentNode.appendChild(root);
      window.accessibilityRootOwned = true;
    }
    if (!root || !documentRef || typeof documentRef.createElement !== "function") return true;
    const elements = new Map();
    let focusedElement = null;
    for (const node of tree.nodes) {
      const element = documentRef.createElement("div"), id = "tetra-a11y-" + window.handle + "-" + node.key.replace(":", "-");
      element.id = id;
      element.setAttribute("data-tetra-key", node.key);
      element.setAttribute("role", accessibilityRoles.get(node.role) || "group");
      if (node.name) element.setAttribute("aria-label", node.name);
      if (node.description) element.setAttribute("aria-description", node.description);
      if (node.value) element.setAttribute("aria-valuetext", node.value);
      if (node.flags & 1) element.setAttribute("aria-hidden", "true");
      if (node.flags & 2) element.setAttribute("aria-disabled", "true");
      if (node.flags & 4) element.setAttribute("aria-selected", "true");
      if (node.flags & 16) element.setAttribute("aria-busy", "true");
      if (node.focusOrder >= 0 && !(node.flags & 2)) element.tabIndex = node.focusOrder;
      if (element.style) {
        element.style.position = "absolute"; element.style.left = node.x / 64 + "px"; element.style.top = node.y / 64 + "px";
        element.style.width = node.width / 64 + "px"; element.style.height = node.height / 64 + "px";
        element.style.opacity = "0"; element.style.pointerEvents = "none";
      }
      if (node.actions > 0 && !(node.flags & 2) && typeof element.addEventListener === "function") element.addEventListener("click", event => {
        if (event && typeof event.preventDefault === "function") event.preventDefault();
        queueEvent(window, { kind: 19, code: node.actions, x: node.keyHi, y: node.keyLo, modifiers: 0,
          timestamp: Math.max(0, Math.floor(event && event.timeStamp || 0)), flags: 0, text: new Uint8Array(0) });
      });
      if (node.focusOrder >= 0 && !(node.flags & 3) && typeof element.addEventListener === "function") element.addEventListener("focus", event => {
        queueEvent(window, { kind: 21, code: 0, x: node.keyHi, y: node.keyLo, modifiers: 0,
          timestamp: Math.max(0, Math.floor(event && event.timeStamp || 0)), flags: 0, text: new Uint8Array(0) });
      });
      if (node.flags & 32) focusedElement = element;
      elements.set(node.key, element);
    }
    for (const node of tree.nodes) {
      const element = elements.get(node.key);
      if (node.labelledBy !== "-1:-1") element.setAttribute("aria-labelledby", elements.get(node.labelledBy).id);
      if (node.describedBy !== "-1:-1") element.setAttribute("aria-describedby", elements.get(node.describedBy).id);
      const parent = elements.get(node.parent);
      if (parent && typeof parent.appendChild === "function") parent.appendChild(element);
    }
    const roots = tree.nodes.filter(node => node.parent === "-1:-1").map(node => elements.get(node.key));
    if (typeof root.replaceChildren === "function") root.replaceChildren(...roots);
    else {
      while (root.firstChild && typeof root.removeChild === "function") root.removeChild(root.firstChild);
      for (const element of roots) if (typeof root.appendChild === "function") root.appendChild(element);
    }
    if (window.canvas && typeof window.canvas.setAttribute === "function" && focusedElement)
      window.canvas.setAttribute("aria-activedescendant", focusedElement.id);
    else if (window.canvas && typeof window.canvas.removeAttribute === "function")
      window.canvas.removeAttribute("aria-activedescendant");
    window.accessibilityRoot = root; window.accessibilityElements = elements;
    return true;
  };

  const imports = {
    __tetra_surface_host_v2_abi_version() { return 2; },
    __tetra_surface_host_v2_window_create(specPtr, specLen, outHandlePtr) {
      const specRange = checkedRange(specPtr, (specLen | 0) * 4, 4);
      const out = checkedRange(outHandlePtr, 4, 4);
      if (!specRange || !out || (specLen | 0) < 8) return STATUS_INVALID;
      const { view, ptr } = specRange;
      const version = readI32(view, ptr), width26_6 = readI32(view, ptr + 4), height26_6 = readI32(view, ptr + 8);
      const scale = readI32(view, ptr + 12), flags = readI32(view, ptr + 16);
      const parent = readI32(view, ptr + 20), titleBytes = readI32(view, ptr + 24), reserved = readI32(view, ptr + 28);
      const titleWords = Math.floor((titleBytes + 2) / 3);
      if (version !== 2 || width26_6 <= 0 || height26_6 <= 0 || scale <= 0 || flags < 0 || parent < 0 || titleBytes < 0 ||
          titleBytes > 767 || reserved !== 0 || (specLen | 0) !== 8 + titleWords) return STATUS_INVALID;
      const title = new Uint8Array(titleBytes);
      for (let index = 0; index < titleWords; index++) {
        const packed = readI32(view, ptr + (8 + index) * 4);
        if (packed < 0 || packed > 0x00ffffff ||
            (index === titleWords - 1 && titleBytes % 3 === 1 && packed > 0xff) ||
            (index === titleWords - 1 && titleBytes % 3 === 2 && packed > 0xffff)) return STATUS_INVALID;
      }
      for (let index = 0; index < titleBytes; index++) title[index] = (readI32(view, ptr + (8 + Math.floor(index / 3)) * 4) >>> ((index % 3) * 8)) & 255;
      try { new TextDecoder("utf-8", { fatal: true }).decode(title); } catch (_) { return STATUS_INVALID; }
      const requestedWidth = Math.floor((width26_6 * scale + 4095) / 4096);
      const requestedHeight = Math.floor((height26_6 * scale + 4095) / 4096);
      if (requestedWidth <= 0 || requestedHeight <= 0 || requestedWidth > 8192 || requestedHeight > 8192) return STATUS_INVALID;
      const handle = nextWindow;
      const requestedSpec = { width: requestedWidth, height: requestedHeight, width26_6, height26_6, scale, flags, parent, title };
      const canvas = canvasForWindow(requestedSpec, handle);
      if (!canvas || typeof canvas.getContext !== "function") return STATUS_UNSUPPORTED;
      const context = canvas.getContext("2d", { alpha: true });
      if (!context || typeof context.createImageData !== "function" || typeof context.putImageData !== "function") return STATUS_UNSUPPORTED;
      canvas.tabIndex = 0;
      if (typeof canvas.setAttribute === "function") canvas.setAttribute("role", "application");
      // The app's first FramePacket is built from the requested logical size.
      // Root measurement belongs to the resize event stream; applying it here
      // makes that already-built packet stale before its first presentation.
      const spec = requestedSpec;
      const { width, height } = spec;
      canvas.width = width; canvas.height = height;
      const frameLease = frameLeaseForWindow(spec, handle);
      const pixelsPtr = frameLease && frameLease.ptr | 0;
      const pixelCapacity = frameLease && frameLease.capacity | 0;
      const stride = frameLease && frameLease.stride | 0;
      if (!frameLease || pixelsPtr < 0 || pixelCapacity < 0 || stride < width * 4 ||
          pixelCapacity < stride * height || !checkedRange(pixelsPtr, pixelCapacity, 1)) {
        if (frameLease && frameLease.owned === true) releaseOwnedFrameBlock(pixelsPtr, pixelCapacity);
        return STATUS_UNSUPPORTED;
      }
      const currentOut = checkedRange(outHandlePtr, 4, 4);
      if (!currentOut) {
        if (frameLease.owned === true) releaseOwnedFrameBlock(pixelsPtr, pixelCapacity);
        return STATUS_STATE;
      }
      let image;
      try { image = context.createImageData(width, height); } catch (_) {
        if (frameLease.owned === true) releaseOwnedFrameBlock(pixelsPtr, pixelCapacity);
        return STATUS_CAPACITY;
      }
      nextWindow++;
      const window = { handle, ...spec, canvas, context, image,
        pixelsPtr, pixelCapacity, stride,
        frameOwned: frameLease.owned === true,
        events: [], listeners: [], lifecycleListeners: [], closeQueued: false,
        leaseActive: false, activeLease: 0, presented: 0, pendingFrame: 0, pendingWebGPUFrame: null,
        gpuCanvas: null, gpuContext: null, gpuVisible: false, cpuDisplay: null, accessibilityGeneration: 0,
        accessibilityRoot: options && options.accessibilityRoot };
      windows.set(handle, window);
      attachEvents(window);
      attachLifecycleEvents(window);
      observeWindowResize(window);
      writeI32(currentOut.view, currentOut.ptr, handle);
      return STATUS_OK;
    },
    __tetra_surface_host_v2_window_destroy(handle) {
      const window = windows.get(handle | 0);
      if (!window) return STATUS_INVALID;
      if (typeof window.canvas.removeEventListener === "function") {
        for (const [name, listener] of window.listeners) if (listener) window.canvas.removeEventListener(name, listener);
      }
      for (const [target, name, listener] of window.lifecycleListeners)
        if (target && typeof target.removeEventListener === "function") target.removeEventListener(name, listener);
      if (window.pendingFrame && typeof globalThis.cancelAnimationFrame === "function") globalThis.cancelAnimationFrame(window.pendingFrame);
      if (window.resizeObserver && typeof window.resizeObserver.disconnect === "function") window.resizeObserver.disconnect();
      if (window.accessibilityRootOwned && window.accessibilityRoot && typeof window.accessibilityRoot.remove === "function") window.accessibilityRoot.remove();
      if (window.gpuCanvas && typeof window.gpuCanvas.remove === "function") window.gpuCanvas.remove();
      if (typeof window.canvas.removeAttribute === "function") window.canvas.removeAttribute("aria-activedescendant");
      if (options && options.removeCanvasOnDestroy === true && typeof window.canvas.remove === "function") window.canvas.remove();
      for (const [id, resource] of resources) if (resource.handle === (handle | 0)) {
        resourceBytes -= resource.bytes.byteLength + resource.metadata.byteLength;
        resources.delete(id);
      }
      if (window.frameOwned) releaseOwnedFrameBlock(window.pixelsPtr, window.pixelCapacity);
      windows.delete(handle | 0);
      return STATUS_OK;
    },
    __tetra_surface_host_v2_wait_events(eventsPtr, eventsLen, requiredPtr, timeoutMS) {
      void timeoutMS;
      const requiredOut = checkedRange(requiredPtr, 4, 4);
      if (!requiredOut) return STATUS_INVALID;
      const queued = [];
      for (const window of windows.values()) for (const event of window.events) queued.push({ window, event });
      let textBytes = 0;
      for (const item of queued) textBytes += item.event.text.length;
      const requiredWords = 8 + queued.length * 12 + Math.floor((textBytes + 2) / 3);
      writeI32(requiredOut.view, requiredOut.ptr, requiredWords);
      const output = checkedRange(eventsPtr, (eventsLen | 0) * 4, 4);
      if (!output) return STATUS_INVALID;
      if ((eventsLen | 0) < requiredWords) return STATUS_CAPACITY;
      const { view, ptr } = output;
      for (let index = 0; index < requiredWords; index++) writeI32(view, ptr + index * 4, 0);
      writeI32(view, ptr, SURFACE_HOST_V2_EVENT_MAGIC); writeI32(view, ptr + 4, 2);
      writeI32(view, ptr + 8, requiredWords); writeI32(view, ptr + 12, queued.length);
      writeI32(view, ptr + 16, textBytes); writeI32(view, ptr + 24, eventSequence++);
      let textOffset = 0;
      for (let index = 0; index < queued.length; index++) {
        const { window, event } = queued[index];
        const base = ptr + (8 + index * 12) * 4;
        const fields = [event.kind, window.handle, event.code, event.x, event.y, event.modifiers,
          event.timestamp, event.flags, event.serial, textOffset, event.text.length, 0];
        for (let field = 0; field < fields.length; field++) writeI32(view, base + field * 4, fields[field]);
        textOffset += event.text.length;
      }
      const textWordBase = ptr + (8 + queued.length * 12) * 4;
      let byteIndex = 0;
      for (const item of queued) for (const value of item.event.text) {
        const wordPtr = textWordBase + Math.floor(byteIndex / 3) * 4;
        const factor = byteIndex % 3 === 0 ? 1 : byteIndex % 3 === 1 ? 256 : 65536;
        writeI32(view, wordPtr, readI32(view, wordPtr) + value * factor);
        byteIndex++;
      }
      for (const window of windows.values()) window.events.length = 0;
      return STATUS_OK;
    },
    __tetra_surface_host_v2_acquire_frame(handle, minimumBytes, outLeasePtr, outLeaseLen) {
      const window = windows.get(handle | 0);
      const out = checkedRange(outLeasePtr, (outLeaseLen | 0) * 4, 4);
      if (!window || !out || (outLeaseLen | 0) < 6 || (minimumBytes | 0) < 0) return STATUS_INVALID;
      if ((minimumBytes | 0) > window.pixelCapacity) return STATUS_CAPACITY;
      if (window.leaseActive) return STATUS_BUSY;
      window.activeLease = window.presented + 1;
      writeI32(out.view, out.ptr, window.activeLease); writeI32(out.view, out.ptr + 4, 0);
      writeI32(out.view, out.ptr + 8, window.pixelsPtr); writeI32(out.view, out.ptr + 12, 0);
      writeI32(out.view, out.ptr + 16, window.pixelCapacity); writeI32(out.view, out.ptr + 20, window.stride);
      window.leaseActive = true;
      emitFrameTiming("acquire");
      return STATUS_OK;
    },
    __tetra_surface_host_v2_cancel_frame(handle, lease) {
      const window = windows.get(handle | 0);
      if (!window || !window.leaseActive || window.activeLease !== (lease | 0)) return STATUS_STATE;
      window.leaseActive = false; window.activeLease = 0;
      if (window.pendingResize) {
        const pending = window.pendingResize; window.pendingResize = null;
        if (!applyWindowResize(window, pending.logicalWidth, pending.logicalHeight)) return STATUS_STATE;
      }
      return STATUS_OK;
    },
    __tetra_surface_host_v2_frame_mapping(handle, lease) {
      const window = windows.get(handle | 0);
      if (!window || !window.leaseActive || window.activeLease !== (lease | 0)) return 0;
      return window.pixelsPtr | 0;
    },
    __tetra_surface_host_v2_resource_upload(handle, metadataPtr, metadataLen, bytesPtr, bytesLen, outResourcePtr) {
      if (!windows.has(handle | 0)) return STATUS_INVALID;
      const metadata = checkedRange(metadataPtr, (metadataLen | 0) * 4, 4);
      const bytes = checkedRange(bytesPtr, bytesLen | 0, 1);
      const out = checkedRange(outResourcePtr, 4, 4);
      if (!metadata || !bytes || !out || bytes.length > 16 * 1024 * 1024) return STATUS_INVALID;
      const retainedBytes = metadata.length + bytes.length;
      if (retainedBytes > 16 * 1024 * 1024 - resourceBytes) return STATUS_CAPACITY;
      const id = nextResource++;
      resources.set(id, { handle: handle | 0, metadata: new Int32Array(metadata.view.buffer.slice(metadata.ptr, metadata.ptr + metadata.length)),
        bytes: new Uint8Array(bytes.view.buffer.slice(bytes.ptr, bytes.ptr + bytes.length)) });
      resourceBytes += retainedBytes;
      writeI32(out.view, out.ptr, id);
      return STATUS_OK;
    },
    __tetra_surface_host_v2_resource_release(handle, resource) {
      const value = resources.get(resource | 0);
      if (!value || value.handle !== (handle | 0)) return STATUS_INVALID;
      resourceBytes -= value.bytes.byteLength + value.metadata.byteLength;
      resources.delete(resource | 0); return STATUS_OK;
    },
    __tetra_surface_host_v2_present_scene() { return STATUS_UNSUPPORTED; },
    __tetra_surface_host_v2_release_swapchain() { return STATUS_OK; },
    __tetra_surface_host_v2_present_damage(handle, packetPtr, packetLen) {
      const window = windows.get(handle | 0);
      const diagnostic = (reason) => {
        if (options && typeof options.diagnosticSink === "function") options.diagnosticSink("present:" + reason);
      };
      if (!window || !window.leaseActive) { diagnostic("state"); return STATUS_STATE; }
      const packet = validatePacket(packetPtr | 0, packetLen | 0, handle | 0);
      if (!packet || !checkedRange(window.pixelsPtr, window.pixelCapacity, 1)) { diagnostic("packet"); return STATUS_INVALID; }
      observeWebGPUFrame(packet);
      const packetWidth = Math.floor((packet.width26_6 * packet.scale26_6 + 4095) / 4096);
      const packetHeight = Math.floor((packet.height26_6 * packet.scale26_6 + 4095) / 4096);
      if (packetWidth !== window.width || packetHeight !== window.height) {
        diagnostic("dimensions:" + packetWidth + "x" + packetHeight + ":" + window.width + "x" + window.height);
        return STATUS_INVALID;
      }
      const webGPUFrame = prepareWebGPUFillFrame(window, packet);
      if (webGPUState === "ready" && !webGPUFrame) {
        const decodeDiagnostic = "unsupported DisplayList at " + (webGPUDecodeStage || "frame");
        if (webGPUDiagnostic !== decodeDiagnostic) {
          webGPUDiagnostic = decodeDiagnostic;
          emitWebGPUState();
        }
      }
      const source = new Uint8Array(packet.view.buffer, window.pixelsPtr, window.pixelCapacity);
      const image = window.image, target = image.data;
      const sourceWords = new Uint32Array(source.buffer, source.byteOffset, source.byteLength >>> 2);
      const targetWords = new Uint32Array(target.buffer, target.byteOffset, target.byteLength >>> 2);
      for (let index = 0; index < packet.count; index++) {
        const tilePtr = packet.ptr + packet.damage.offset + 24 + index * 8;
        const dirtyX = readI32(packet.view, tilePtr) * packet.tileSize;
        const dirtyY = readI32(packet.view, tilePtr + 4) * packet.tileSize;
        const dirtyWidth = Math.min(packet.tileSize, window.width - dirtyX);
        const dirtyHeight = Math.min(packet.tileSize, window.height - dirtyY);
        if (dirtyX < 0 || dirtyY < 0 || dirtyWidth <= 0 || dirtyHeight <= 0) { diagnostic("tile"); return STATUS_INVALID; }
        const sourceStrideWords = window.stride >>> 2;
        for (let y = dirtyY; y < dirtyY + dirtyHeight; y++) {
          let sourceOffset = y * sourceStrideWords + dirtyX;
          let targetOffset = y * window.width + dirtyX;
          const targetEnd = targetOffset + dirtyWidth;
          const unrolledEnd = targetEnd - ((targetEnd - targetOffset) & 3);
          while (targetOffset < unrolledEnd) {
            let sourceWord = sourceWords[sourceOffset++];
            targetWords[targetOffset++] = (sourceWord & 0xff00ff00) | ((sourceWord & 0xff) << 16) | ((sourceWord >>> 16) & 0xff);
            sourceWord = sourceWords[sourceOffset++];
            targetWords[targetOffset++] = (sourceWord & 0xff00ff00) | ((sourceWord & 0xff) << 16) | ((sourceWord >>> 16) & 0xff);
            sourceWord = sourceWords[sourceOffset++];
            targetWords[targetOffset++] = (sourceWord & 0xff00ff00) | ((sourceWord & 0xff) << 16) | ((sourceWord >>> 16) & 0xff);
            sourceWord = sourceWords[sourceOffset++];
            targetWords[targetOffset++] = (sourceWord & 0xff00ff00) | ((sourceWord & 0xff) << 16) | ((sourceWord >>> 16) & 0xff);
          }
          while (targetOffset < targetEnd) {
            const sourceWord = sourceWords[sourceOffset++];
            targetWords[targetOffset++] = (sourceWord & 0xff00ff00) | ((sourceWord & 0xff) << 16) | ((sourceWord >>> 16) & 0xff);
          }
        }
        const right = dirtyX + dirtyWidth, bottom = dirtyY + dirtyHeight;
        if (!window.pendingDamage) window.pendingDamage = { left: dirtyX, top: dirtyY, right, bottom };
        else {
          window.pendingDamage.left = Math.min(window.pendingDamage.left, dirtyX);
          window.pendingDamage.top = Math.min(window.pendingDamage.top, dirtyY);
          window.pendingDamage.right = Math.max(window.pendingDamage.right, right);
          window.pendingDamage.bottom = Math.max(window.pendingDamage.bottom, bottom);
        }
      }
      const present = () => {
        const dirty = window.pendingDamage;
        window.pendingDamage = null;
        const metrics = window.pendingMetrics;
        window.pendingMetrics = null;
        const gpuFrame = window.pendingWebGPUFrame;
        window.pendingWebGPUFrame = null;
        if (dirty) {
          const gpuPresented = gpuFrame && submitWebGPUFillFrame(window, gpuFrame);
          if (!gpuPresented) {
            window.context.putImageData(image, 0, 0, dirty.left, dirty.top, dirty.right - dirty.left, dirty.bottom - dirty.top);
            if (window.gpuVisible) {
              if (window.gpuCanvas && window.gpuCanvas.style) window.gpuCanvas.style.display = "none";
              if (window.canvas.style) window.canvas.style.display = window.cpuDisplay === null ? "" : window.cpuDisplay;
              window.gpuVisible = false;
            }
          }
          if (options && typeof options.onPresent === "function") options.onPresent(handle | 0);
          if (metrics && options && typeof options.frameMetricsSink === "function") {
            const presentedTimestampMS = monotonicTimestampMS();
            const inputToPresentMS = (metrics.flags & 4) !== 0 && metrics.inputTimestampMS > 0 && presentedTimestampMS >= metrics.inputTimestampMS
              ? presentedTimestampMS - metrics.inputTimestampMS : -1;
            try { options.frameMetricsSink(handle | 0, { ...metrics, presentedTimestampMS, inputToPresentMS }); } catch (_) {}
          }
          emitFrameTiming("present");
        }
      };
      window.pendingMetrics = packet.metrics;
      window.pendingWebGPUFrame = webGPUFrame;
      if (window.pendingDamage && options && options.synchronousPresent === true) present();
      else if (window.pendingDamage && typeof globalThis.requestAnimationFrame === "function") {
        if (!window.pendingFrame) window.pendingFrame = globalThis.requestAnimationFrame(() => { window.pendingFrame = 0; present(); });
      } else if (window.pendingDamage) present();
      window.leaseActive = false; window.activeLease = 0; window.presented++;
      if (window.pendingResize) {
        const pending = window.pendingResize; window.pendingResize = null;
        applyWindowResize(window, pending.logicalWidth, pending.logicalHeight);
      }
      return STATUS_OK;
    },
    __tetra_surface_host_v2_set_cursor(handle, cursor) {
      const window = windows.get(handle | 0); if (!window) return STATUS_INVALID;
      const names = ["default", "pointer", "text", "crosshair", "grab", "grabbing", "ew-resize", "ns-resize"];
      if ((cursor | 0) < 0 || (cursor | 0) >= names.length) return STATUS_INVALID;
      if (window.canvas.style) window.canvas.style.cursor = names[cursor | 0];
      return STATUS_OK;
    },
    __tetra_surface_host_v2_clipboard(handle, operation, bytesPtr, bytesLen, requiredPtr) {
      if (!windows.has(handle | 0)) return STATUS_INVALID;
      const required = checkedRange(requiredPtr, 4, 4); if (!required) return STATUS_INVALID;
      if ((operation | 0) === 1) {
        const bytes = checkedRange(bytesPtr, bytesLen | 0, 1); if (!bytes) return STATUS_INVALID;
        clipboard = new Uint8Array(bytes.view.buffer.slice(bytes.ptr, bytes.ptr + bytes.length));
        const text = new TextDecoder().decode(clipboard);
        const api = options && options.clipboard;
        if (api && typeof api.writeText === "function") Promise.resolve(api.writeText(text)).catch(() => {});
        writeI32(required.view, required.ptr, clipboard.length); return STATUS_OK;
      }
      if ((operation | 0) === 2) {
        writeI32(required.view, required.ptr, clipboard.length);
        const out = checkedRange(bytesPtr, bytesLen | 0, 1); if (!out) return STATUS_INVALID;
        if (out.length < clipboard.length) return STATUS_CAPACITY;
        new Uint8Array(out.view.buffer, out.ptr, clipboard.length).set(clipboard); return STATUS_OK;
      }
      return STATUS_UNSUPPORTED;
    },
    __tetra_surface_host_v2_settings(handle, operation, keyPtr, keyLen, bytesPtr, bytesLen, requiredPtr) {
      if (!windows.has(handle | 0)) return STATUS_INVALID;
      const keyRange = checkedRange(keyPtr, keyLen | 0, 1), required = checkedRange(requiredPtr, 4, 4);
      const key = settingsKey(keyRange), storage = settingsStorage();
      if (options && typeof options.settingsSink === "function") options.settingsSink({ handle: handle | 0, operation: operation | 0, key, keyLength: keyLen | 0, byteLength: bytesLen | 0, requiredPtr: requiredPtr | 0, requiredValid: Boolean(required) });
      if (!key || !required || (bytesLen | 0) < 0 || (bytesLen | 0) > MAX_SETTINGS_BYTES) return STATUS_INVALID;
      if (!storage || !(storage instanceof Map) && (typeof storage.getItem !== "function" || typeof storage.setItem !== "function")) return STATUS_UNSUPPORTED;
      if ((operation | 0) === 1) {
        const bytes = checkedRange(bytesPtr, bytesLen | 0, 1); if (!bytes) return STATUS_INVALID;
        try { storageSet(storage, key, encodeSettings(new Uint8Array(bytes.view.buffer, bytes.ptr, bytes.length))); }
        catch (_) { return STATUS_STATE; }
        writeI32(required.view, required.ptr, bytes.length); return STATUS_OK;
      }
      if ((operation | 0) === 2) {
        let encoded;
        try { encoded = storageGet(storage, key); } catch (_) { return STATUS_STATE; }
        if (encoded === undefined || encoded === null) { writeI32(required.view, required.ptr, 0); return STATUS_OK; }
        const saved = decodeSettings(encoded); if (!saved) return STATUS_STATE;
        writeI32(required.view, required.ptr, saved.length);
        const out = checkedRange(bytesPtr, bytesLen | 0, 1); if (!out) return STATUS_INVALID;
        if (out.length < saved.length) return STATUS_CAPACITY;
        new Uint8Array(out.view.buffer, out.ptr, saved.length).set(saved); return STATUS_OK;
      }
      return STATUS_UNSUPPORTED;
    },
    __tetra_surface_host_v2_ime(handle, operation, payloadPtr, payloadLen, textPtr, textLen) {
      const window = windows.get(handle | 0); if (!window) return STATUS_INVALID;
      if (!checkedRange(payloadPtr, (payloadLen | 0) * 4, 4) || !checkedRange(textPtr, textLen | 0, 1)) return STATUS_INVALID;
      if ((operation | 0) === 1 && typeof window.canvas.focus === "function") window.canvas.focus();
      return (operation | 0) >= 0 && (operation | 0) <= 3 ? STATUS_OK : STATUS_UNSUPPORTED;
    },
    __tetra_surface_host_v2_accessibility(handle, generation, payloadPtr, payloadLen) {
      const window = windows.get(handle | 0), payload = checkedRange(payloadPtr | 0, payloadLen | 0, 1);
      const tree = parseAccessibility(payloadPtr | 0, payloadLen | 0);
      if (!window || !payload || !tree || tree.generation !== (generation | 0) || (generation | 0) <= window.accessibilityGeneration) return STATUS_INVALID;
      applyAccessibilityMirror(window, tree);
      window.accessibilityGeneration = generation | 0;
      if (options && typeof options.accessibilitySink === "function")
        options.accessibilitySink(handle | 0, generation | 0, new Uint8Array(payload.view.buffer.slice(payload.ptr, payload.ptr + payload.length)));
      return STATUS_OK;
    },
    __tetra_surface_host_v2_metrics(handle, flags, outPtr, outLen) {
      const window = windows.get(handle | 0), out = checkedRange(outPtr, (outLen | 0) * 4, 4);
      if (!window || !out || (flags | 0) !== 0) return STATUS_INVALID;
      if ((outLen | 0) < 12) return STATUS_CAPACITY;
      const values = [2, window.width26_6, window.height26_6, window.scale, window.width, window.height,
        window.stride, 1, window.presented, window.leaseActive ? 1 : 0, 1, 1];
      for (let index = 0; index < values.length; index++) writeI32(out.view, out.ptr + index * 4, values[index]);
      return STATUS_OK;
    },
  };
  return imports;
}

function resolveSurfaceHostV2(instanceRef, surfaceHostV2) {
  if (!surfaceHostV2) return {};
  if (typeof surfaceHostV2.__tetra_surface_host_v2_abi_version === "function") return surfaceHostV2;
  return createSurfaceHostV2BrowserBridge(instanceRef, surfaceHostV2);
}`
}
