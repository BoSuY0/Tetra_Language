const webGraph = Object.freeze({
  readSample: 0, readDepth: 1, readStorage: 2, readBackdrop: 3,
  writeColor: 4, writeDepth: 5, writeStorage: 6,
  sample: 1, color: 2, depth: 4, storage: 8, backdrop: 16,
});
const webGraphAccessUsage = [1, 1, 8, 16, 2, 4, 8];
const webGraphDynamicVertices = 64;
const webSurfaceMaxTransfer = 64 * 1024 * 1024;
const webShaderStages = ["vertex", "fragment", "compute"];
const webShaderEntry = "tetra_entry";
const webBindingID = binding => binding.Set * 1000 + binding.Slot;
const webBindingLimit = 4000;

function webSurfaceWords(bytes) {
  webSurfaceCheck(bytes.length % 4 === 0, "word alignment");
  const view = new DataView(bytes.buffer, bytes.byteOffset, bytes.length);
  return Array.from({ length: bytes.length / 4 }, (_, i) => view.getInt32(i * 4, true));
}

// Decode exactly the scheduled packet from lib.engine.render_graph.host_packet.
function readWebSurfaceGraph(input, device) {
  webSurfaceCheck(input.length <= (6 + 4096 * 6 + 32768 * 4) * 4, "graph packet limit");
  const words = webSurfaceWords(input);
  const [magic, passCount, count, slotCount, edges, present] = words;
  webSurfaceCheck(magic === 0x48504753 && passCount > 0 && passCount <= 1024 &&
    count > 0 && count <= 4096 && slotCount >= 0 && slotCount <= count &&
    edges > 0 && edges <= 32768 && present >= 0 && present < count &&
    words.length === 6 + count * 6 + edges * 4, "graph packet header");
  const slots = new Map(), resources = [];
  for (let i = 0, at = 6; i < count; i++, at += 6) {
    const [width, height, samples, code, usage, slot] = words.slice(at, at + 6);
    const format = webSurfaceFormats.get(code);
    const resource = { width, height, samples, code, usage, slot, format, first: -1, last: -1 };
    resources.push(resource);
    if (slot === -2) continue;
    const limit = device.limits.maxTextureDimension2D;
    webSurfaceCheck(width > 0 && height > 0 && width <= limit && height <= limit &&
      (samples === 1 || samples === 4) && format && usage > 0 && (usage & ~31) === 0 &&
      (format.depth ? (usage & ~5) === 0 : (usage & webGraph.depth) === 0) &&
      slot >= -1 && slot < slotCount, "graph texture descriptor");
    if (slot < 0) webSurfaceCheck(samples === 1, "multisample import");
    if (samples > 1) webSurfaceCheck((usage & ~6) === 0, "multisample texture read");
    if (slot >= 0) {
      const previous = slots.get(slot);
      webSurfaceCheck(!previous || ["width", "height", "samples", "usage", "code"].every(
        field => resource[field] === previous[field]), "incompatible graph slot");
      if (!previous) slots.set(slot, resource);
    }
  }
  const passes = Array.from({ length: passCount }, () => []);
  for (let i = 0, at = 6 + count * 6; i < edges; i++, at += 4) {
    const [pass, id, kind, binding] = words.slice(at, at + 4);
    const resource = resources[id], rows = passes[pass];
    webSurfaceCheck(rows && resource && resource.slot !== -2 && kind >= 0 &&
      kind <= webGraph.writeStorage && (resource.usage & webGraphAccessUsage[kind]) &&
      (kind === webGraph.readDepth ? resource.format.depth :
        kind === webGraph.writeDepth || !resource.format.depth), "graph access");
    webSurfaceCheck(kind === webGraph.writeDepth || (binding >= 0 && binding < webBindingLimit),
      "graph access binding");
    if (kind >= webGraph.writeColor) {
      webSurfaceCheck(resource.slot >= 0 && resource.first === -1, "multiple graph writers");
      resource.first = pass;
    }
    resource.last = Math.max(resource.last, pass);
    rows.push({ id, kind, binding });
  }
  for (const [pass, rows] of passes.entries()) {
    for (const { id, kind } of rows) {
      const resource = resources[id];
      webSurfaceCheck(kind >= webGraph.writeColor || resource.slot === -1 ||
        (resource.first >= 0 && resource.first < pass), "graph read before write");
      if (kind === webGraph.readStorage || kind === webGraph.writeStorage) {
        (slots.get(resource.slot) || resource).storage = true;
      }
    }
  }
  const output = resources[present];
  webSurfaceCheck(output.slot >= 0 && output.first >= 0 && output.samples === 1 &&
    (output.usage & webGraph.color), "graph present resource");
  output.last = passes.length;
  const ends = new Map();
  for (const resource of resources.filter(r => r.slot >= 0).sort((a, b) => a.first - b.first)) {
    webSurfaceCheck(resource.first >= 0 && (ends.get(resource.slot) ?? -1) < resource.first,
      "overlapping graph slot lifetimes");
    ends.set(resource.slot, resource.last);
  }
  webSurfaceCheck(slots.size === slotCount, "missing graph slot");
  const allocations = [...slots.values(), ...resources.filter(r => r.slot === -1)];
  const bytes = allocations.reduce((sum, r) => sum + r.width * r.height *
    (r.samples * (r.format.bytes || 4) + (r.storage ? 16 : 0)), 0);
  webSurfaceCheck(bytes <= 512 * 1024 * 1024, "graph texture budget");
  return { resources, slots, passes, present };
}

function webGraphTexture(device, resource) {
  const { width, height, samples, format, usage, slot, storage } = resource;
  let flags = 0;
  if (slot < 0 && !format.depth) flags |= GPUTextureUsage.COPY_DST;
  if ((usage & (webGraph.color | webGraph.depth)) || storage) {
    flags |= GPUTextureUsage.RENDER_ATTACHMENT;
  }
  if (samples === 1 && ((usage & ~webGraph.depth) || storage)) {
    flags |= GPUTextureUsage.TEXTURE_BINDING;
  }
  const texture = device.createTexture({
    size: [width, height], sampleCount: samples, format: format.name, usage: flags,
  });
  return { texture, view: texture.createView(), buffer: null };
}

// The shared graph stores textures. A compute kernel sees each storage texel as vec4<f32>.
// These two GPU passes synchronize that buffer with the texture when a graph edge needs it.
function webGraphStorageTransfer(device, resource) {
  const { width, height, format, allocation } = resource;
  const { buffer, view } = allocation;
  const dims = "vec2u(" + width + "u, " + height + "u)";
  const source = `
    @group(0) @binding(0) var image: texture_2d<f32>;
    @group(0) @binding(1) var<storage, read_write> texels: array<vec4f>;
    @compute @workgroup_size(8, 8)
    fn load(@builtin(global_invocation_id) id: vec3u) {
      if (all(id.xy < ${dims})) {
        texels[id.y * ${width}u + id.x] = textureLoad(image, vec2i(id.xy), 0);
      }
    }`;
  const layout = device.createBindGroupLayout({ entries: [
    {
      binding: 0, visibility: GPUShaderStage.COMPUTE,
      texture: { sampleType: "unfilterable-float" },
    },
    { binding: 1, visibility: GPUShaderStage.COMPUTE, buffer: { type: "storage" } },
  ] });
  const load = device.createComputePipeline({
    layout: device.createPipelineLayout({ bindGroupLayouts: [layout] }),
    compute: { module: device.createShaderModule({ code: source }), entryPoint: "load" },
  });
  const loadGroup = device.createBindGroup({ layout, entries: [
    { binding: 0, resource: view }, { binding: 1, resource: { buffer } },
  ] });
  const blitSource = webSurfaceTriangle + `
    @group(0) @binding(0) var<storage, read> texels: array<vec4f>;
    @fragment fn blit(@builtin(position) p: vec4f) -> @location(0) vec4f {
      return texels[u32(p.y) * ${width}u + u32(p.x)];
    }`;
  const module = device.createShaderModule({ code: blitSource });
  const blit = device.createRenderPipeline({
    layout: "auto", vertex: { module, entryPoint: "screen" },
    fragment: { module, entryPoint: "blit", targets: [{ format: format.name }] },
  });
  const blitGroup = device.createBindGroup({ layout: blit.getBindGroupLayout(0), entries: [
    { binding: 0, resource: { buffer } },
  ] });
  return {
    load(encoder) {
      const pass = encoder.beginComputePass();
      pass.setPipeline(load);
      pass.setBindGroup(0, loadGroup);
      pass.dispatchWorkgroups(Math.ceil(width / 8), Math.ceil(height / 8));
      pass.end();
    },
    store(encoder) {
      const pass = encoder.beginRenderPass({ colorAttachments: [
        { view, loadOp: "clear", storeOp: "store" },
      ] });
      pass.setPipeline(blit);
      pass.setBindGroup(0, blitGroup);
      pass.draw(3);
      pass.end();
    },
  };
}

function webGraphDepthCopy(device, target, source) {
  const code = webSurfaceTriangle + `
    @group(0) @binding(0) var depth: texture_depth_2d;
    @fragment fn copy(@builtin(position) p: vec4f) -> @location(0) f32 {
      return textureLoad(depth, vec2i(p.xy), 0);
    }`;
  const module = device.createShaderModule({ code });
  const pipeline = device.createRenderPipeline({
    layout: "auto", vertex: { module, entryPoint: "screen" },
    fragment: { module, entryPoint: "copy", targets: [{ format: "r32float" }] },
  });
  const sourceView = source.createView({ aspect: "depth-only" });
  const group = device.createBindGroup({ layout: pipeline.getBindGroupLayout(0), entries: [
    { binding: 0, resource: sourceView },
  ] });
  return encoder => {
    const pass = encoder.beginRenderPass({ colorAttachments: [
      { view: target, loadOp: "clear", storeOp: "store" },
    ] });
    pass.setPipeline(pipeline);
    pass.setBindGroup(0, group);
    pass.draw(3);
    pass.end();
  };
}

class WebSurfaceRenderGraph {
  constructor(window, input, scratch, shaders) {
    this.window = window;
    this.device = window.presenter.device;
    this.plan = readWebSurfaceGraph(input, this.device);
    webSurfaceCheck(scratch >= 0 && scratch <= webSurfaceMaxTransfer, "graph frame budget");
    this.scratch = scratch || webSurfaceMaxTransfer;
    this.shaders = shaders;
    this.passes = this.plan.passes.map(rows => ({
      rows, shaders: [], buffers: new Map(), linear: new Set(), flags: 0, count: [3, 1, 1],
      pushBytes: 0, layout: null,
    }));
    this.owned = [];
    this.submissions = 0;
    this.sealed = false;
    this.failed = false;
    this.frame = null;
  }

  passAt(index) {
    const pass = this.passes[index];
    webSurfaceCheck(pass, "graph pass index");
    return pass;
  }

  configure(op, words, bytes) {
    webSurfaceCheck(!this.sealed, "graph already sealed");
    const [, , index, a, b, c, d, e] = words;
    const pass = this.passAt(index);
    switch (op) {
      case 17: {
        webSurfaceCheck(b >= 0 && b <= bytes.length, "graph shader entry length");
        const stage = webShaderStages[a];
        const entry = webSurfaceDecode.decode(b === 0 ? bytes : bytes.subarray(0, b));
        let shader = this.shaders.get(entry);
        if (!shader && b > 0 && !entry.includes(".")) {
          // The shared packet carries a native entry name before its backend bytes.
          // Use only the compiled WGSL bundle, with no translation of those bytes.
          for (const [name, candidate] of this.shaders) {
            if (candidate.Stage !== stage || !name.endsWith("." + entry)) continue;
            webSurfaceCheck(!shader, "ambiguous graph shader entry");
            shader = candidate;
          }
        }
        webSurfaceCheck(shader && shader.Stage === stage, "graph shader");
        pass.shaders[a] = shader;
        break;
      }
      case 18:
        webSurfaceCheck(a >= 0 && (a & ~127) === 0 && b > 0 && c > 0 &&
          d >= 0 && e >= 0 && e <= 128 && e % 4 === 0, "graph pass parameters");
        pass.flags = a;
        pass.count = [b, c, d];
        pass.pushBytes = e;
        break;
      case 19:
        webSurfaceCheck(a >= 0 && a < webBindingLimit && b > 0 && b % 4 === 0 &&
          b <= this.device.limits.maxStorageBufferBindingSize, "graph buffer size");
        pass.buffers.set(a, { size: b });
        break;
      case 20:
        webSurfaceCheck(a >= 0 && a < webBindingLimit, "graph sampler binding");
        pass.linear.add(a);
        break;
      case 21:
        webSurfaceCheck(a > 0 && a % 4 === 0 && a <= this.device.limits.maxVertexBufferArrayStride,
          "graph vertex stride");
        pass.layout = { stride: a, rows: webSurfaceWords(bytes) };
        break;
    }
  }

  own(resource) {
    this.owned.push(resource);
    return resource;
  }

  seal() {
    webSurfaceCheck(!this.sealed && !this.failed, "graph already sealed");
    const { resources, slots } = this.plan;
    const device = this.device;
    for (const r of [...slots.values(), ...resources.filter(r => r.slot === -1)]) {
      r.allocation = webGraphTexture(device, r);
      this.own(r.allocation.texture);
      if (r.storage) {
        const size = r.width * r.height * 16;
        webSurfaceCheck(size <= device.limits.maxStorageBufferBindingSize, "storage texture size");
        r.allocation.buffer = this.own(device.createBuffer({
          size, usage: GPUBufferUsage.STORAGE | GPUBufferUsage.COPY_DST,
        }));
        r.allocation.transfer = webGraphStorageTransfer(device, r);
      }
    }
    for (const r of resources) {
      if (r.slot >= 0) r.allocation = slots.get(r.slot).allocation;
    }
    this.prepareDepthReads();
    for (const pass of this.passes) this.buildPass(pass);
    this.sealed = true;
  }

  prepareDepthReads() {
    const device = this.device;
    for (const rows of this.plan.passes) {
      for (const { kind, id } of rows) {
        if (kind !== webGraph.readDepth) continue;
        const r = this.plan.resources[id];
        if (r.depthView) continue;
        const target = this.own(device.createTexture({
          size: [r.width, r.height], format: "r32float",
          usage: GPUTextureUsage.RENDER_ATTACHMENT | GPUTextureUsage.TEXTURE_BINDING,
        }));
        r.depthView = target.createView();
        r.copyDepth = webGraphDepthCopy(device, r.depthView, r.allocation.texture);
      }
    }
  }

  buildPass(pass) {
    const { device } = this;
    const [vertex, fragment, compute] = pass.shaders;
    const resources = this.plan.resources;
    webSurfaceCheck(compute ? !vertex && !fragment : vertex && fragment, "graph pass stages");
    const color = pass.rows.filter(row => row.kind === webGraph.writeColor);
    const depth = pass.rows.filter(row => row.kind === webGraph.writeDepth);
    webSurfaceCheck(compute ? !color.length && !depth.length :
      color.length === 1 && color[0].binding === 0 && depth.length <= 1, "graph attachments");
    webSurfaceCheck(compute || !pass.rows.some(r => r.kind === webGraph.writeStorage),
      "storage texture write requires a compute pass");
    const inputs = new Map();
    for (const row of pass.rows) {
      if (row.kind === webGraph.writeColor || row.kind === webGraph.writeDepth) continue;
      webSurfaceCheck(!inputs.has(row.binding), "duplicate graph input binding");
      inputs.set(row.binding, row);
    }
    const layout = this.bindings(pass, inputs);
    if (compute) {
      const count = pass.count;
      const limit = device.limits.maxComputeWorkgroupsPerDimension;
      webSurfaceCheck(pass.flags === 0 && count.every(n => n > 0 && n <= limit), "dispatch size");
      pass.pipeline = device.createComputePipeline({
        layout, compute: { module: compute.module, entryPoint: webShaderEntry },
      });
      return;
    }
    pass.color = resources[color[0].id];
    pass.depth = depth.length ? resources[depth[0].id] : null;
    const flags = pass.flags;
    webSurfaceCheck([0, 8, 16, 32].includes(flags & 56) &&
      (!(flags & 6) || pass.depth) && (!(flags & webGraphDynamicVertices) || pass.layout),
      "graphics pass flags");
    if (pass.depth) {
      webSurfaceCheck(["width", "height", "samples"].every(
        field => pass.depth[field] === pass.color[field]), "depth attachment size");
    }
    const blend = flags & 1 ? {
      color: { srcFactor: "one", dstFactor: "one-minus-src-alpha", operation: "add" },
      alpha: { srcFactor: "one", dstFactor: "one-minus-src-alpha", operation: "add" },
    } : undefined;
    const vertexLayout = this.vertexLayout(pass, vertex);
    pass.pipeline = device.createRenderPipeline({
      layout,
      vertex: { module: vertex.module, entryPoint: webShaderEntry, buffers: vertexLayout },
      fragment: { module: fragment.module, entryPoint: webShaderEntry,
        targets: [{ format: pass.color.format.name, blend }] },
      primitive: { topology: ["triangle-list", "line-list", "point-list", "", "triangle-strip"][
        (flags & 56) / 8],
      },
      multisample: { count: pass.color.samples },
      depthStencil: pass.depth ? {
        format: pass.depth.format.name, depthWriteEnabled: Boolean(flags & 4),
        depthCompare: flags & 2 ? "less-equal" : "always",
      } : undefined,
    });
  }

  vertexLayout(pass, shader) {
    const locations = new Map((shader.Inputs || []).filter(i => !i.Builtin).map(
      i => [i.Location || 0, i.Type]));
    if (!locations.size && !pass.layout) return [];
    webSurfaceCheck(pass.layout && pass.layout.rows.length === locations.size * 3,
      "vertex attribute layout");
    const { stride, rows } = pass.layout, attributes = [];
    for (let i = 0; i < rows.length; i += 3) {
      const [shaderLocation, count, offset] = rows.slice(i, i + 3);
      const t = locations.get(shaderLocation);
      const components = ({ vec2: 2, vec3: 3, vec4: 4, "vec3<u32>": 3 })[t] || 1;
      webSurfaceCheck(t && count === components && offset >= 0 && offset % 4 === 0 &&
        offset + 4 * count <= stride, "vertex attribute");
      locations.delete(shaderLocation);
      const format = t === "i32" ? "sint32" :
        t === "u32" || t === "vec3<u32>" ? "uint32" : "float32";
      attributes.push({ shaderLocation, offset, format: format + (count > 1 ? "x" + count : "") });
    }
    return [{ arrayStride: stride, attributes }];
  }

  bindings(pass, inputs) {
    const { device } = this;
    const specs = new Map(), samplers = new Map();
    const visibility = [GPUShaderStage.VERTEX, GPUShaderStage.FRAGMENT, GPUShaderStage.COMPUTE];
    for (const [stage, shader] of pass.shaders.entries()) {
      if (!shader) continue;
      for (const spec of shader.Bindings || []) {
        const id = webBindingID(spec);
        const previous = specs.get(id);
        webSurfaceCheck(!previous || ["Kind", "Type", "Size", "Writable"].every(
          key => previous[key] === spec[key]), "incompatible stage binding");
        specs.set(id, { ...spec, visibility: visibility[stage] | (previous?.visibility || 0) });
      }
      for (const pair of shader.Samples || []) {
        const texture = webBindingID(pair.Texture), sampler = webBindingID(pair.Sampler);
        const linear = pass.linear.has(texture) || pass.linear.has(sampler);
        webSurfaceCheck(!samplers.has(sampler) || samplers.get(sampler) === linear,
          "conflicting filter modes on one sampler");
        samplers.set(sampler, linear);
        const row = inputs.get(texture), format = this.plan.resources[row?.id]?.format;
        webSurfaceCheck(!linear || device.features.has("float32-filterable") ||
          (row?.kind !== webGraph.readDepth && !format?.unfilterable), "format cannot filter");
      }
      if (shader.Push) {
        webSurfaceCheck(pass.pushBytes >= shader.PushBytes, "pass push constant size");
        specs.set(webBindingID(shader.Push), { ...shader.Push, visibility: visibility[stage],
          push: true });
      }
    }
    const layouts = [], bindings = [];
    pass.pushBuffers = [];
    for (const [id, spec] of specs) {
      const row = inputs.get(id);
      const r = row && this.plan.resources[row.id];
      const entry = { binding: spec.Slot, visibility: spec.visibility };
      let resource;
      if (spec.Kind === "texture") {
        webSurfaceCheck([webGraph.readSample, webGraph.readDepth, webGraph.readBackdrop]
          .includes(row?.kind), "missing graph texture binding");
        const unfilterable = !device.features.has("float32-filterable") &&
          (r.format.unfilterable || row.kind === webGraph.readDepth);
        entry.texture = { sampleType: unfilterable ? "unfilterable-float" : "float" };
        resource = row.kind === webGraph.readDepth ? r.depthView : r.allocation.view;
        inputs.delete(id);
      } else if (spec.Kind === "sampler") {
        const linear = samplers.get(id) || pass.linear.has(id);
        entry.sampler = { type: linear ? "filtering" : "non-filtering" };
        const filter = linear ? "linear" : "nearest";
        resource = device.createSampler({ magFilter: filter, minFilter: filter });
      } else {
        const storage = spec.Kind === "storage";
        entry.buffer = { type: storage ? spec.Writable ? "storage" : "read-only-storage" :
          "uniform", minBindingSize: spec.Size };
        if (r) {
          webSurfaceCheck(storage && spec.Type === "vec4" &&
            row.kind === (spec.Writable ? webGraph.writeStorage : webGraph.readStorage),
            "graph storage texture requires a vec4 buffer");
          resource = { buffer: r.allocation.buffer };
          inputs.delete(id);
        } else {
          const desc = spec.push ? { size: Math.max(spec.Size, pass.pushBytes) } :
            pass.buffers.get(id);
          const limit = storage ? device.limits.maxStorageBufferBindingSize :
            device.limits.maxUniformBufferBindingSize;
          webSurfaceCheck(desc && desc.size >= spec.Size && desc.size <= limit,
            "missing pass buffer");
          desc.buffer = this.own(device.createBuffer({
            size: desc.size, usage: GPUBufferUsage.COPY_DST |
              (storage ? GPUBufferUsage.STORAGE : GPUBufferUsage.UNIFORM),
          }));
          if (spec.push) pass.pushBuffers.push(desc.buffer);
          resource = { buffer: desc.buffer };
        }
      }
      (layouts[spec.Set] ??= []).push(entry);
      (bindings[spec.Set] ??= []).push({ binding: spec.Slot, resource });
    }
    webSurfaceCheck(!inputs.size, "graph access has no shader binding");
    const groups = Array.from({ length: layouts.length }, (_, set) =>
      device.createBindGroupLayout({ entries: layouts[set] || [] }));
    pass.groups = groups.map((layout, set) =>
      device.createBindGroup({ layout, entries: bindings[set] || [] }));
    return device.createPipelineLayout({ bindGroupLayouts: groups });
  }

  begin() {
    webSurfaceCheck(this.sealed && !this.failed && !this.frame, "graph frame state");
    this.frame = { uploads: [], writes: [], vertices: new Map(), atlases: new Map(), bytes: 0 };
  }

  reserveFrameBytes(bytes) {
    webSurfaceCheck(this.frame && this.frame.bytes + bytes <= this.scratch,
      "frame transfer budget");
    this.frame.bytes += bytes;
  }

  upload(words, bytes) {
    const [, , id, x, y, width, height, format, stride] = words;
    const r = this.plan.resources[id];
    webSurfaceCheck(r?.slot === -1 && r.format.bytes && x >= 0 && y >= 0 &&
      width > 0 && width <= r.width - x && height > 0 && height <= r.height - y, "texture upload");
    const row = width * r.format.bytes;
    this.reserveFrameBytes(row * height);
    const pixels = webSurfaceCopyPixels(bytes, width, height, stride, format, r.code);
    this.frame.uploads.push({ pixels, row, width, height, x, y, texture: r.allocation.texture });
  }

  write(index, binding, bytes) {
    const pass = this.passAt(index);
    const desc = pass.buffers.get(binding);
    const buffers = binding === -1 ? pass.pushBuffers : [desc?.buffer];
    webSurfaceCheck(buffers?.length && buffers[0] && bytes.length > 0 && bytes.length ===
      (binding === -1 ? pass.pushBytes : desc.size), "pass data size");
    this.reserveFrameBytes(bytes.length);
    this.frame.writes.push({ buffers, data: new Uint8Array(bytes) });
  }

  vertices(index, bytes) {
    const pass = this.passAt(index);
    const stride = pass.layout?.stride;
    const bound = stride * pass.count[0];
    const dynamic = pass.flags & webGraphDynamicVertices;
    webSurfaceCheck(stride && (dynamic ? bytes.length <= bound : bytes.length >= bound) &&
      bytes.length % stride === 0 && bytes.length <= this.device.limits.maxBufferSize,
      "vertex data size");
    this.reserveFrameBytes(bytes.length);
    this.frame.vertices.set(index, new Uint8Array(bytes));
  }

  submit() {
    webSurfaceCheck(this.frame && !this.failed, "no graph frame");
    const { device, frame } = this;
    const vertexBuffers = new Map();
    try {
      for (const [index, pass] of this.passes.entries()) {
        webSurfaceCheck(!pass.layout || frame.vertices.has(index), "missing vertex data");
      }
      for (const [index, bytes] of frame.vertices) {
        const pass = this.passes[index];
        const count = pass.flags & webGraphDynamicVertices ?
          bytes.length / pass.layout.stride : pass.count[0];
        const buffer = device.createBuffer({
          size: Math.max(4, bytes.length), usage: GPUBufferUsage.VERTEX | GPUBufferUsage.COPY_DST,
        });
        vertexBuffers.set(index, { buffer, count });
        if (bytes.length) device.queue.writeBuffer(buffer, 0, bytes);
      }
      for (const u of frame.uploads) {
        device.queue.writeTexture({ texture: u.texture, origin: [u.x, u.y] },
          u.pixels, { bytesPerRow: u.row }, [u.width, u.height]);
      }
      for (const { buffers, data } of frame.writes) {
        for (const buffer of buffers) device.queue.writeBuffer(buffer, 0, data);
      }
      const encoder = device.createCommandEncoder();
      this.encode(encoder, vertexBuffers);
      device.queue.submit([encoder.finish()]);
      for (const [atlas, count] of frame.atlases) atlas.committed(count);
      this.submissions++;
    } finally {
      this.frame = null;
      // Submitted commands hold their own resource references.
      for (const { buffer } of vertexBuffers.values()) buffer.destroy();
    }
  }

  encode(encoder, vertices) {
    const { resources, present } = this.plan;
    const dirty = new Set(), buffered = new Set(), depth = new Set();
    const prepareTexture = id => {
      if (dirty.delete(id)) resources[id].allocation.transfer.store(encoder);
    };
    for (const [index, pass] of this.passes.entries()) {
      for (const { kind, id } of pass.rows) {
        const r = resources[id];
        if (kind === webGraph.readSample || kind === webGraph.readBackdrop) prepareTexture(id);
        if (kind === webGraph.readDepth && !depth.has(id)) {
          r.copyDepth(encoder);
          depth.add(id);
        }
        if (kind === webGraph.readStorage && !buffered.has(id)) {
          r.allocation.transfer.load(encoder);
          buffered.add(id);
        }
        if (kind === webGraph.writeStorage) {
          encoder.clearBuffer(r.allocation.buffer);
          dirty.add(id);
          buffered.add(id);
        }
      }
      this.encodePass(encoder, pass, vertices.get(index));
    }
    prepareTexture(present);
    this.window.presenter.blit(encoder, resources[present].allocation.view);
  }

  encodePass(encoder, pass, vertices) {
    const compute = Boolean(pass.shaders[2]);
    const depth = pass.depth ? {
      view: pass.depth.allocation.view, depthLoadOp: "clear", depthStoreOp: "store",
      depthClearValue: 1,
      ...(pass.depth.format.stencil ? {
        stencilLoadOp: "clear", stencilStoreOp: "store", stencilClearValue: 0,
      } : {}),
    } : undefined;
    const run = compute ? encoder.beginComputePass() : encoder.beginRenderPass({
      colorAttachments: [
        { view: pass.color.allocation.view, loadOp: "clear", storeOp: "store" },
      ],
      depthStencilAttachment: depth,
    });
    run.setPipeline(pass.pipeline);
    for (const [index, group] of pass.groups.entries()) run.setBindGroup(index, group);
    if (compute) run.dispatchWorkgroups(...pass.count);
    else {
      if (vertices) run.setVertexBuffer(0, vertices.buffer);
      run.draw(vertices?.count ?? pass.count[0], pass.count[1]);
    }
    run.end();
  }

  close() {
    this.failed = true;
    this.frame = null;
    for (const resource of this.owned) resource.destroy();
    this.owned.length = 0;
  }
}
