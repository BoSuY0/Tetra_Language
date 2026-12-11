# Browser Surface adapter

Build the app for *wasm32-web*. The compiler emits the app and its ES module loader.
If the app has shader declarations, the Wasm file contains the checked WGSL in
the *tetra.wgsl.v1* custom section. There is no shader fetch or translation at runtime.
The build specializes *TargetCaps* for WebGPU, compute, and RGBA8. The runtime
reports actual device capabilities separately.

~~~sh
./tetra build --target wasm32-web -o path/to/app.wasm path/to/app.t4
~~~

Serve the files from a secure context, such as HTTPS or localhost. Load *app.mjs*
and call *runTetra()* inside a module script. Use *surfaceWeb.canvas* in its options
to use an existing canvas. Otherwise, the host creates a canvas in *surfaceWeb.root*
or the document body. The loader probes WebGPU before the first call to *main*.
Use *readTetraWGSL(module)* to inspect the compiled entries.

## Engine host

Import *lib.platform.web.host* for the browser binding. Use the same *lib.engine*
graph, texture, and layout types as other adapters. Run setup on the first call to
*main*. Once a window opens, the host calls the same entry on each browser animation
frame. Drain events, query the clock, render, and return zero to continue. A
nonzero result stops the clock. Close a window to release its graphs and event
listeners. Do not wait for an event in Wasm.

The browser binding uses the Wasm instance's private linear memory. It does not
carry Linux memory-domain, privacy, or owner-token arguments. Allocate request
and frame buffers during setup and reuse them in the animation callback.

*INFO* reports backend, logical width and height, pixel width and height, scale
in 120ths, refresh in mHz, monotonic ns (two words), maximum texture axis, format
mask, allocated Wasm memory bytes (two words), and frame time in µs. The
*capabilities*, *frame_clock*, and *telemetry* functions read that record.
Rebuild a graph if its offscreen targets must change size after a resize.

Events use eight words, then a UTF-8 payload. The header contains the kind, four
fields, payload size, and monotonic ns (two words). If the buffer is too small,
*EVENT* returns *LIMIT* and keeps the event in the queue.

- Pointer events contain x and y in 1/256 of a CSS pixel, enter state, and held buttons.
  A button event contains the DOM button number, press state, held buttons, and modifiers.
- Wheel events use 1/256 of a CSS pixel. Key events carry a keysym, press state, and
  modifiers. The payload carries the DOM physical key name. Text and IME events use UTF-8.
- *COPY* and *PASTE* use the browser clipboard. Paste and transfer failures arrive as
  events. Browser permission rules still apply. Native browser paste also queues an event.

## Render graph

Pass the output of *graph.host_packet* to *GRAPH*. Use the plan order when configuring
passes. Register each compiled shader by its fully qualified Tetra name. A render pass
has a vertex shader and a fragment shader. A compute pass has a compute shader.
Pass word counts include the operation and handle.

| Operation | Words after the handle | Input |
| --- | --- | --- |
| *GRAPH* | Maximum copied bytes per frame | Compiled graph packet |
| *SHADER* | Pass, stage, zero | Qualified shader name in UTF-8 |
| *PASS* | Pass, flags, x, y, z, push bytes | Vertex and instance counts, or compute group counts |
| *UNIFORM* | Pass, binding, bytes | Declares a uniform or storage buffer |
| *LINEAR* | Pass, binding | Selects linear sampling; the default is nearest |
| *VERTEX_LAYOUT* | Pass, stride | Words: location, component count, and offset per input |
| *UPLOAD* | Resource, x, y, width, height, format, stride | Top-down texture pixels |
| *DATA* | Pass, binding | Buffer bytes, or push bytes if binding is -1 |
| *VERTICES* | Pass | Vertex bytes |
| *PRESENT_LINEAR* | Width, height, format, stride | Top-down RGBA8 or BGRA8 pixels |

Call *SEAL* after configuring the passes. Each frame starts with *BEGIN*. Upload
textures and data, then call *SUBMIT* or *CANCEL*. The host copies data before it
returns from the Wasm import. Imported textures keep their contents across frames.
Use *binding(set, slot)* to select a binding outside set zero. The host creates
the samplers declared in the shader. A *LINEAR* request can name the texture or the
sampler. WebGPU can filter 32-bit float textures only if the device has that feature.

Use a distinct color target to capture the scene for *READ_BACKDROP*. A blur pass
can read that target and write to a second target. When the plan reuses a slot,
the browser reuses its GPU texture. A graph storage edge binds row-major
*storage<vec4>*; each element is one texel. The host copies between the texture and the
buffer on the GPU as the graph needs it. Standalone storage buffers can use any
RenderIR buffer type. Passes produce one color output; only single-sample
targets can be read or presented.

If WebGPU is unavailable, *PRESENT_LINEAR* shows the app's CPU framebuffer through
WebGL2 or Canvas2D. Custom graph passes require WebGPU. The app can select its
existing CPU renderer from runtime *TargetCaps*. The host also accepts a linear
framebuffer on WebGPU, for example a frame drawn by the shared text and UI runtime.

## Check

~~~sh
bash scripts/dev/bootstrap.sh
go test -p 2 ./compiler/codegen/wgsl ./compiler/codegen/backend/wasm32_web \
    -run 'TestMaterialize|TestWebSurfaceRenderGraphAdapter'
~~~

The browser check needs Chromium, Node, and a WebGPU adapter. It verifies the
import allowlist, shader bundle, graph pixels, both fallback modes, HiDPI resize,
pointer drag and click, wheel input, and Cyrillic text and clipboard callbacks.
On Linux systems with multiple drivers, select a Vulkan driver that supports
headless Chromium if the default adapter cannot create a swapchain.
