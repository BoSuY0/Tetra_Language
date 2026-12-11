# Stage A shader contract

`@shader` uses Tetra syntax. The semantic checker builds one RenderIR kernel for each shader.
The host compiler keeps those kernels separate from executable functions. A host can link
kernels into a checked `PassSignature` before it creates attachments or schedules any work.

```tetra
@shader(fragment)
fn tint(@location(0) uv: vec2, @binding(0, 0) image: texture2d,
        @binding(0, 1) filter: sampler, opacity: push<f32>) -> vec4 {
    let color = sample(image, filter, uv)
    if comptime TargetCaps.has_gpu {
        return vec4(color.rgb, color.a * opacity)
    } else {
        return color
    }
}
```

- A vertex shader returns a `vec4` position. To add outputs, return a tuple with the position
  first. The remaining values start at location zero. A fragment shader returns a `vec4` color.
- Compute shaders return `void`. Use `@workgroup_size(x, y, z)` to set the workgroup size.
  The default is `(1, 1, 1)`. Only compute shaders can write to `storage<T>`.
- Valid `@builtin` inputs are `frag_coord: vec4` in fragments, `vertex_index: u32` and
  `instance_index: u32` in vertices, and `global_id: vec3<u32>` in compute.
- The checker assigns unmarked value inputs to free locations in source order. It assigns
  unmarked resource inputs to free bindings in set zero. Explicit attributes reserve slots.
- `uniform<T>` contains one value. `storage<T>` is an indexed array of values. An out-of-range
  read returns zero and an out-of-range write has no effect. The host must avoid data races.
  `push<T>` values share one push block. RenderIR records their aligned byte offsets.
- Shader bodies use immutable locals, `if`, `return`, and compute storage writes. General
  calls, allocation, I/O, actors, exceptions, and loops are outside the Stage A shader subset.
  `fwidth` uses fine derivatives and requires uniform fragment control flow.
- `if comptime` selects a branch before the checker checks its body. Supported fields are
  `TargetCaps.has_gpu`, `has_compute`, `has_simd`, `pixel_format`, and `memory_limit` (bytes).
  Unselected branches have no effect on the kernel. Both branches must parse.

`sample` reads one two-dimensional texture at mip level zero. Bind a completed offscreen
image or backdrop to a texture input as needed. The CPU runner supports normalized coordinates,
edge clamping, and nearest or linear filtering. Set the GPU sampler to the same mode for parity.

## Standalone build

```sh
./tetra build --emit=spirv -o tint.spv tint.tetra
./tetra build --emit=shader-obj --shader-gpu -o tint.o tint.tetra
./tetra build --emit=render-ir -o tint.render.json tint.tetra
```

Use `--shader-entry` if a source file has several shaders and you need one binary or C file.
SPIR-V mode defaults to `--shader-gpu=true`. Set the same capabilities for each build if the
outputs must specialize the same branches. Compiler clients can also check once and pass the
same `renderir.Kernel` to both materializers. The CLI runs `spirv-val` if it is installed.
Native object mode uses a local C11 compiler (`cc`). Use `--emit=shader-c` for a portable
translation unit that you can compile with a different toolchain.

## Native CPU interface

Use `cpuraster.RuntimeHeader` for the host types and `cpuraster.SymbolName` for the entry name.
Link the native object with the C math library. Targets must use 32-bit IEEE floats. The host
supplies buffers in its native byte order.

- Pass resources in RenderIR binding order. Use `Type.Layout` and `Type.Stride` for data
  buffers. A `mat4` uses four consecutive columns. Give each view its real byte or float count.
- The fragment entry fills a linear RGBA32F frame in 2-by-2 pixel quads. The host supplies
  interpolated inputs as packed values in declaration order, excluding builtins.
  `frag_coord` uses pixel centers with `z=0` and `w=1`. At a partial edge quad, helper lanes
  repeat the last interpolated value. Use separate textures and output storage.
- The vertex entry reads packed input values and writes packed position and varying values.
  The compute entry takes workgroup counts and invokes each global ID once.
  The entries return zero on success or `-1` for an invalid buffer or dispatch size.

The headless test compares a compiled CPU image with reference pixels. If Vulkan headers,
a loader, and a Vulkan 1.1 device are available, set `TETRA_SHADER_VULKAN_TEST=1` for
`TestShaderFragmentMaterializers` to render the same kernel offscreen and compare the pixels.
