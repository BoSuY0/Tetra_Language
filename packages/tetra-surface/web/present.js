const webSurfaceFormats = new Map([
  [1, { name: "r8unorm", bytes: 1 }],
  [2, { name: "rg8unorm", bytes: 2 }],
  [4, { name: "rgba8unorm", bytes: 4 }],
  [8, { name: "bgra8unorm", bytes: 4, bgra: true }],
  [16, { name: "rgba8unorm-srgb", bytes: 4 }],
  [32, { name: "bgra8unorm-srgb", bytes: 4, bgra: true }],
  [64, { name: "rgba16float", bytes: 8 }],
  [128, { name: "r32float", bytes: 4, unfilterable: true }],
  [256, { name: "depth16unorm", depth: true }],
  [512, { name: "depth32float", depth: true }],
  [1024, { name: "depth24plus-stencil8", depth: true, stencil: true }],
]);

function webSurfaceCheck(condition, message) {
  if (!condition) throw new RangeError(message);
}

// Read top-down rows. The returned array owns its bytes, so it can outlive a Wasm call.
function webSurfaceCopyPixels(input, width, height, stride, from, to) {
  const source = webSurfaceFormats.get(from), target = webSurfaceFormats.get(to);
  const swap = [4, 8, 16, 32].includes(from) && [4, 8, 16, 32].includes(to);
  webSurfaceCheck(source?.bytes && target?.bytes && (from === to || swap), "pixel format");
  const rowBytes = width * source.bytes;
  webSurfaceCheck(width > 0 && height > 0 && stride >= rowBytes &&
    (height - 1) * stride + rowBytes <= input.length, "pixel rows");
  const pixels = new Uint8Array(rowBytes * height);
  for (let y = 0; y < height; y++) {
    pixels.set(input.subarray(y * stride, y * stride + rowBytes), y * rowBytes);
  }
  if (Boolean(source.bgra) !== Boolean(target.bgra)) {
    for (let i = 0; i < pixels.length; i += 4) {
      const r = pixels[i];
      pixels[i] = pixels[i + 2];
      pixels[i + 2] = r;
    }
  }
  return pixels;
}

const webSurfaceTriangle = /* wgsl */ `
@vertex fn screen(@builtin(vertex_index) i: u32) -> @builtin(position) vec4f {
  let p = vec2f(f32((i << 1u) & 2u), f32(i & 2u));
  return vec4f(p * vec2f(2.0, -2.0) + vec2f(-1.0, 1.0), 0.0, 1.0);
}
`;

function webSurfaceGPU(canvas, gpu, device) {
  const context = canvas.getContext("webgpu");
  if (!context) return null;
  const format = gpu.getPreferredCanvasFormat();
  context.configure({ device, format, alphaMode: "premultiplied" });
  const source = /* wgsl */ `
    struct Viewport { size: vec2f }
    @group(0) @binding(0) var image: texture_2d<f32>;
    @group(0) @binding(1) var<uniform> viewport: Viewport;
    @fragment fn blit(@builtin(position) p: vec4f) -> @location(0) vec4f {
      let size = vec2f(textureDimensions(image));
      return textureLoad(image, vec2i(p.xy / viewport.size * size), 0);
    }
  `;
  const module = device.createShaderModule({ code: webSurfaceTriangle + source });
  const layout = device.createBindGroupLayout({ entries: [
    {
      binding: 0, visibility: GPUShaderStage.FRAGMENT,
      texture: { sampleType: "unfilterable-float" },
    },
    { binding: 1, visibility: GPUShaderStage.FRAGMENT, buffer: { type: "uniform" } },
  ] });
  const pipeline = device.createRenderPipeline({
    layout: device.createPipelineLayout({ bindGroupLayouts: [layout] }),
    vertex: { module, entryPoint: "screen" },
    fragment: { module, entryPoint: "blit", targets: [{ format }] },
  });
  const viewport = device.createBuffer({
    size: 8, usage: GPUBufferUsage.UNIFORM | GPUBufferUsage.COPY_DST,
  });
  let image, width, height;
  const blit = (encoder, view) => {
    device.queue.writeBuffer(viewport, 0, new Float32Array([canvas.width, canvas.height]));
    const group = device.createBindGroup({ layout, entries: [
      { binding: 0, resource: view }, { binding: 1, resource: { buffer: viewport } },
    ] });
    const pass = encoder.beginRenderPass({ colorAttachments: [
      { view: context.getCurrentTexture().createView(), loadOp: "clear", storeOp: "store" },
    ] });
    pass.setPipeline(pipeline);
    pass.setBindGroup(0, group);
    pass.draw(3);
    pass.end();
  };
  return {
    name: "WebGPU", maxSize: device.limits.maxTextureDimension2D, device, blit,
    linear(pixels, w, h) {
      if (!image || width !== w || height !== h) {
        image?.destroy();
        image = device.createTexture({
          size: [w, h], format: "rgba8unorm",
          usage: GPUTextureUsage.COPY_DST | GPUTextureUsage.TEXTURE_BINDING,
        });
        width = w;
        height = h;
      }
      device.queue.writeTexture({ texture: image }, pixels, { bytesPerRow: w * 4 }, [w, h]);
      const encoder = device.createCommandEncoder();
      blit(encoder, image.createView());
      device.queue.submit([encoder.finish()]);
    },
    close() { image?.destroy(); viewport.destroy(); context.unconfigure(); },
  };
}

function webSurfaceGL(canvas) {
  const gl = canvas.getContext("webgl2", { alpha: true, premultipliedAlpha: false });
  if (!gl || gl.isContextLost()) return null;
  const compile = (type, source) => {
    const shader = gl.createShader(type);
    gl.shaderSource(shader, source);
    gl.compileShader(shader);
    const error = gl.getShaderInfoLog(shader);
    if (gl.getShaderParameter(shader, gl.COMPILE_STATUS)) return shader;
    gl.deleteShader(shader);
    throw new Error(error || "WebGL2 shader compilation failed");
  };
  const program = gl.createProgram();
  let vertex, fragment;
  try {
    vertex = compile(gl.VERTEX_SHADER, `#version 300 es
      out vec2 uv;
      void main() {
        uv = vec2(float((gl_VertexID << 1) & 2), float(gl_VertexID & 2));
        gl_Position = vec4(uv * vec2(2.0, -2.0) + vec2(-1.0, 1.0), 0.0, 1.0);
      }`);
    fragment = compile(gl.FRAGMENT_SHADER, `#version 300 es
      precision highp float;
      uniform sampler2D image;
      in vec2 uv;
      out vec4 color;
      void main() { color = texture(image, uv); }`);
    gl.attachShader(program, vertex);
    gl.attachShader(program, fragment);
    gl.linkProgram(program);
    if (!gl.getProgramParameter(program, gl.LINK_STATUS)) {
      throw new Error(gl.getProgramInfoLog(program) || "WebGL2 link failed");
    }
  } catch (error) {
    gl.deleteProgram(program);
    throw error;
  } finally {
    if (vertex) gl.deleteShader(vertex);
    if (fragment) gl.deleteShader(fragment);
  }
  const image = gl.createTexture();
  gl.bindTexture(gl.TEXTURE_2D, image);
  gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_MIN_FILTER, gl.NEAREST);
  gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_MAG_FILTER, gl.NEAREST);
  gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_S, gl.CLAMP_TO_EDGE);
  gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_T, gl.CLAMP_TO_EDGE);
  gl.useProgram(program);
  let width, height;
  function blit(w, h, upload) {
    gl.viewport(0, 0, canvas.width, canvas.height);
    upload(w === width && h === height);
    width = w;
    height = h;
    gl.drawArrays(gl.TRIANGLES, 0, 3);
  }
  return {
    name: "WebGL2", maxSize: gl.getParameter(gl.MAX_TEXTURE_SIZE),
    linear(pixels, w, h) {
      blit(w, h, reuse => {
        if (reuse) {
          gl.texSubImage2D(gl.TEXTURE_2D, 0, 0, 0, w, h, gl.RGBA, gl.UNSIGNED_BYTE, pixels);
        } else {
          gl.texImage2D(gl.TEXTURE_2D, 0, gl.RGBA8, w, h, 0, gl.RGBA, gl.UNSIGNED_BYTE, pixels);
        }
      });
    },
    batch(source) {
      blit(source.width, source.height, reuse => {
        if (reuse) {
          gl.texSubImage2D(gl.TEXTURE_2D, 0, 0, 0, gl.RGBA, gl.UNSIGNED_BYTE, source);
        } else {
          gl.texImage2D(gl.TEXTURE_2D, 0, gl.RGBA8, gl.RGBA, gl.UNSIGNED_BYTE, source);
        }
      });
    },
    close() { gl.deleteTexture(image); gl.deleteProgram(program); },
  };
}

function webSurfaceCanvas(canvas) {
  const context = canvas.getContext("2d");
  if (!context) return null;
  let staging;
  return {
    name: "Canvas2D", maxSize: 4096, context,
    linear(pixels, w, h) {
      const rgba = new Uint8ClampedArray(pixels.buffer, pixels.byteOffset, pixels.byteLength);
      const image = new ImageData(rgba, w, h);
      if (w === canvas.width && h === canvas.height) {
        context.putImageData(image, 0, 0);
      } else {
        staging ??= canvas.ownerDocument.createElement("canvas");
        if (staging.width !== w) staging.width = w;
        if (staging.height !== h) staging.height = h;
        staging.getContext("2d").putImageData(image, 0, 0);
        context.globalCompositeOperation = "copy";
        context.imageSmoothingEnabled = false;
        context.drawImage(staging, 0, 0, canvas.width, canvas.height);
      }
    },
    close() { staging = undefined; },
  };
}
