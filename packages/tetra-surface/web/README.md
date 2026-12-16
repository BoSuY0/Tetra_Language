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

Apps that use *lib.engine.host* select the browser binding on *wasm32-web*.
For direct packet access, import *lib.platform.web.host*. Use the same *lib.engine*
graph, texture, and layout types. Run setup on the first call to *main*. Once a
window opens, the host calls the same entry on each browser animation frame.
Drain events, query the clock, render, and return zero to continue. A nonzero
result stops the clock. Close a window to release its graphs and event listeners.

For an engine loop that calls a blocking frame poll, use
*lib.platform.web.frame_wait.poll(handle)*. The loader defers the next frame
to *requestAnimationFrame* and resumes the same Wasm stack. This mode requires
[WebAssembly JavaScript Promise Integration](https://v8.dev/blog/jspi).
Apps that return to the browser after each frame do not need that feature.

The browser binding uses the Wasm instance's private linear memory. It does not
carry Linux memory-domain, privacy, or owner-token arguments. Allocate request
and frame buffers during setup and reuse them in the animation callback.

*INFO* starts with the shared 16-word window record: backend, logical size,
pixel size, scale in 120ths, refresh in mHz, monotonic ns (two words), maximum
texture axis, format mask, GPU memory budget (two words), closed flag, and
swapchain size. The browser reports an unknown GPU memory budget as zero.
If the buffer has room for 19 words, the host adds frame time in µs and
allocated Wasm memory bytes (two words). The *telemetry* function reads
that extension. Word 20 contains scale in 16.16 format. Word 21 contains flags for
reduced motion (1), the accessibility tree (2), clipboard tickets (4), batch
images (8) and caption caching (16). These word numbers start at 1. Use *dispatch*
to pass an engine packet.
Rebuild a graph if its offscreen targets must change size after a resize.

Events use eight words, then a UTF-8 payload. The header contains the kind, four
fields, payload size, and monotonic ns (two words). If the buffer is too small,
*EVENT* returns *LIMIT* and keeps the event in the queue.

- Pointer events contain x and y in 1/256 of a CSS pixel, enter state, and held buttons.
  A button event contains the shared button code, press state, x, and y in the same units.
- Wheel events use 1/256 of a CSS pixel. Key events carry a keysym, press state, and
  modifiers. The payload carries the DOM physical key name. Text and IME events use UTF-8.
  Editing shortcuts and Ctrl+Q also carry the shared scan code on non-Latin layouts.
- *IME* mirrors the editor's text and selection from UTF-8 byte offsets. The host
  reports a physical delete key once. A virtual delete reports UTF-8 byte counts.
- *COPY* and *PASTE* use the browser clipboard. Paste and transfer failures arrive as
  events. Browser permission rules still apply. If a native paste is already queued,
  *PASTE* uses that text without an extra clipboard read. If the app does not request
  it, the native paste arrives as text input.
- A ticketed copy returns *RETRY* while the browser checks the clipboard request.
  Wait for *COPIED_EVENT* with the same ticket before removing cut text. Cancel
  pending edits when focus, selection or the text revision changes.
- To publish accessible controls, attach *lib.engine.semantics* to a private
  *WORK_BYTES* buffer and start a tree with *begin* each frame. Add parents before
  children and publish after presentation. Use labels, not editable content.
  For a slider, pass *value_text* to announce the displayed units. In the 32-byte
  record, bit 0 of the state word holds selection. The upper bits count UTF-8
  value bytes immediately after the label. Both strings count toward the 8 KiB limit.
  *ACCESS_EVENT* carries the control ID and action (0 focus, 1 activate).

## Render graph

Pass the output of *graph.host_packet* to *GRAPH*. Use the plan order when configuring
passes. Register each compiled shader by its fully qualified Tetra name. A render pass
has a vertex shader and a fragment shader. A compute pass has a compute shader.
Pass word counts include the operation and handle.

| Operation | Words after the handle | Input |
| --- | --- | --- |
| *GRAPH* | Maximum copied bytes per frame | Compiled graph packet |
| *SHADER* | Pass, stage, entry name bytes | UTF-8 entry name; zero uses the entire input |
| *PASS* | Pass, flags, x, y, z, push bytes | Vertex and instance counts, or compute group counts |
| *UNIFORM* | Pass, binding, bytes | Declares a uniform or storage buffer |
| *LINEAR* | Pass, binding | Selects linear sampling; the default is nearest |
| *VERTEX_LAYOUT* | Pass, stride | Words: location, component count, and offset per input |
| *UPLOAD* | Resource, x, y, width, height, format, stride | Top-down texture pixels |
| *DATA* | Pass, binding | Buffer bytes, or push bytes if binding is -1 |
| *VERTICES* | Pass | Vertex bytes |
| *ATLAS* | Imported RGBA8 resource, glyph capacity | None |
| *FONT* | Face zero, pixel size | Built-in font name |
| *SHAPE* | Font handle, text direction | UTF-8 text; output is the shared glyph record |
| *FLUSH* | — | None; queue the atlas upload in the current frame |
| *PRESENT_LINEAR* | Width, height, format, stride | Top-down RGBA8 or BGRA8 pixels |
| *BATCH_ATLAS* | Width, height, glyph capacity | None; create a 2D batch atlas for the window |
| *PRESENT_BATCH* | Background RGBA | 2D batch vertices; the handle selects the batch atlas |
| *BATCH_BACKGROUND* | Width, height, x, y, w, h | RGBA8 pixels for the next batch only |
| *SHAPE_CAPTION* | Font handle, text direction | Like *SHAPE*, for reusable public labels |

Call *SEAL* after configuring the passes. Each frame starts with *BEGIN*. Upload
textures and data, then call *SUBMIT* or *CANCEL*. The host copies data before it
returns from the Wasm import. Imported textures keep their contents across frames.
Use *binding(set, slot)* to select a binding outside set zero. The host creates
the samplers declared in the shader. A *LINEAR* request can name the texture or the
sampler. WebGPU can filter 32-bit float textures only if the device has that feature.

If a shader packet includes a name length, the browser resolves that name in the
compiled WGSL bundle and ignores the bytes that follow it. A short name must be
unique for the given stage. If the name length is zero, use the qualified name.
Vertex outputs use the shared clip coordinates with negative Y at the top.
With *BLEND*, the shader supplies premultiplied color and alpha.
With *DYNAMIC_VERTICES*, the pass count limits the vertex upload. The executor
draws only the vertices supplied for that frame.

*READ_BACKDROP* requires a separate source and destination. If the scene is immutable,
both the blur and the composite can read the scene directly. When the plan reuses a slot,
the browser reuses its GPU texture. A graph storage edge binds row-major
*storage<vec4>*; each element is one texel. The host copies between the texture and the
buffer on the GPU as the graph needs it. Standalone storage buffers can use any
RenderIR buffer type. Passes produce one color output; only single-sample
targets can be read or presented.

Use *lib.platform.web.font.available()* to include the verified Surface text
sidecar. *font.common()* selects its built-in font. *SHAPE* preserves HarfBuzz
clusters and writes FreeType coverage into the atlas. If a frame is canceled,
the next *FLUSH* can upload its glyphs again.

With flag 16, the host can reuse shaped captions up to 96 input bytes and 64 glyphs.
Each atlas holds at most 128 runs and 128 KiB of key and glyph data, excluding JS object
overhead. Keys include the exact bytes, font and direction. Recreating the atlas after
a scale or backend change discards the runs. Keep using *SHAPE* for editable or private
text and on hosts without this flag.

If WebGPU is unavailable, *PRESENT_LINEAR* shows the app's CPU framebuffer through
WebGL2 or Canvas2D. Custom graph passes require WebGPU. A 2D client can also use
*host.new_batch_atlas* and *draw_batch.present_2d*. Both use the same physical-pixel
quad and glyph layout as the graph overlay. This path rasterizes with Canvas2D and
can present the canvas through WebGL2 without reading pixels back to the CPU.
Use *host.batch_background* with the same atlas before presenting the batch.
The image is at most 4096 pixels on each axis. Its destination is in physical
pixels. Only that image scales; foreground quads retain their original resolution.
The host also accepts a linear framebuffer on WebGPU.

## Check

~~~sh
bash scripts/dev/bootstrap.sh
go test -p 2 ./compiler/codegen/wgsl ./compiler/codegen/backend/wasm32_web \
    -run 'TestMaterialize|TestWebSurfaceRenderGraphAdapter|TestStudioUsesBrowserHost'
~~~

The browser check needs Chromium, Node, and a WebGPU adapter. It verifies the
import allowlist, shader bundle, graph pixels, both fallback modes, HiDPI resize,
pointer drag, wheel input, Cyrillic shortcuts and clipboard callbacks, the frame
poll, and the glyph atlas after a canceled frame.
The Studio check uses the same app source as Linux. It renders the four tabs and
checks fractional resize, glyph coverage, slider input, Cyrillic editing, paste,
copy, and the quit shortcut.
`TestStudioFirefoxFallback` checks render, input, and fractional resize in Firefox
with WebGPU disabled. Set `TETRA_STUDIO_FIREFOX_HEADED=1` on a display to check
both WebGL2 and Canvas2D.
On Linux systems with multiple drivers, select a Vulkan driver that supports
headless Chromium if the default adapter cannot create a swapchain. Set
`TETRA_REAL_WEBGPU_SOFTWARE=1` to use SwiftShader for WebGL2 in the adapter tests.

## Rebuild the text runtime

Run `go run ./cmd/gentextweb` from `compiler/runtime/surface_v2` with the tool
versions in `web-text-inputs.json`. Set `TETRA_SURFACE2_WASI_SYSROOT` to use a local
sysroot instead of `/usr/share/wasi-sysroot`. The checked-in module uses Arch's
`wasi-libc 1:0+592+161b3195-1`, `wasi-libc++` and `wasi-libc++abi` at `22.1.0-1`,
and `wasi-compiler-rt 22.1.0-2`. A newer sysroot can add a clock import that the
browser loader rejects. Keep the import allowlist unchanged.
