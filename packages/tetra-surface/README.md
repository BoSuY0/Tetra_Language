# Tetra Surface

Tetra Surface provides rendering, window, input, and text primitives. On Linux x64,
use `--allocator=global` to build a program that imports `lib.platform.linux`. The
compiler links a pinned native object into the executable. Keep the package next to
the source tree or under `share/tetra` next to an installed compiler.

With `AUTO` on Wayland, a plain UI can use shared memory without a Vulkan loader or GPU.
The Linux host loads Vulkan on first use. Render graphs, X11 and offscreen
rendering need Vulkan 1.3 with dynamic rendering and synchronization2. Windowed Vulkan
mode also needs a graphics/compute queue with presentation support and a swapchain
that accepts image transfers. `AUTO` first opens Wayland and then tries X11.
`HEADLESS` uses the same Vulkan executor without a window. A software Vulkan device
can also run the host. The older Surface scene API keeps its CPU path. Its pipe
presenter is retired; the Phase 9 release script must use its matching historical
Surface package.

## Render graphs

1. Call `linux.open` with a window mode. Read `INFO` for logical size, pixel
   size, device limits, and the monotonic clock. `linux.capabilities` converts the
   same response into `target_caps.TargetCaps`.
2. Use `render_graph.compile` and `render_graph.host_packet` with the same resource
   and access tables. Send the packet with `GRAPH` and a byte budget for each of
   the three flights. Each flight allocates mapped chunks on demand up to the logical
   byte limit. A large upload does not move buffers referenced by recorded commands.
   The host retires cold chunks only after the corresponding fence has completed.
3. Use the schedule position to configure each pass. `pass_at` maps that position
   to the original pass ID. Supply SPIR-V stages, draw or dispatch counts, any
   uniform sizes, and the push constant size. Call `SEAL` once.
4. Call `BEGIN`, upload changed textures and pass data, then call `SUBMIT`. Use
   `CANCEL` to discard a frame before submission. Reuse the same aligned
   `frame_island` request buffer. The host resets a cursor into its mapped frame
   buffer in constant time. It waits for a frame fence before reusing its command
   buffer. Readback, replacement, and teardown can also wait for the GPU.

Color writes use fragment output locations. Sample and backdrop reads use combined
image samplers; storage accesses use storage images. The graph supplies bindings in
descriptor set zero. Uniform buffers use explicit bindings in the same set. Each
pass can use push constants and one optional stream of float vertex attributes.
Provide valid SPIR-V for these bindings and the features the device supports.

To sample a backdrop, render the underlying scene into an offscreen resource first.
Use a distinct output for the pass that samples it. For blur, use passes at decreasing
and increasing sizes. The planner reuses physical slots when their logical resources
have equal descriptors and disjoint lifetimes. Use `LINEAR` on a sampled binding to
request linear filtering. Upload top-down RGBA or BGRA pixels with a row stride. The
host copies the caller's bytes and retains imported textures between frames.

The present resource is a single-sample color image. A windowed submit blits it to
the FIFO swapchain. The host keeps a [present semaphore per swapchain image][semaphores].
On resize, the host replaces the swapchain and scales the image to its new extent.
Rebuild the graph when its own targets must change size. Headless and
windowed clients can use `READ` on a four-channel 8-bit present resource.

## Linux calls

After `open`, most requests are an `i32` array that starts with the operation and
its handle. Pass the exact number of request words. The procedures in
`lib.platform.linux` support byte and word spans. Use one window/render thread.
Call `CLOSE` once per handle. Closing a graph releases its atlases. Closing a window
releases its graphs. No borrowed span remains in use after the call returns.

| Operation | Words after the handle | Input or result |
| --- | --- | --- |
| `INFO` | — | Window, clock, and device data |
| `POLL` | Timeout in ms | — |
| `EVENT` | — | Eight words followed by the payload |
| `CURSOR` | Cursor shape | — |
| `COPY`, `PASTE` | — | Copy takes UTF-8. Paste reports a clipboard event. |
| `IME` | Enabled, cursor, anchor, rectangle (4) | UTF-8 surrounding text |
| `GRAPH` | Scratch byte limit per frame | Compiled plan packet; returns a graph handle |
| `SHADER` | Pass, stage, entry byte count | Entry name then SPIR-V; empty means `main` |
| `PASS` | Pass, flags, x, y, z, push bytes | Vertices and instances, or compute group counts |
| `UNIFORM` | Pass, binding, uniform bytes | — |
| `LINEAR` | Pass, binding | — |
| `VERTEX_LAYOUT` | Pass, stride | Location, float component count, offset per attribute |
| `UPLOAD` | Resource, x, y, width, height, format, stride | Pixel bytes |
| `DATA` | Pass, binding | Uniform bytes, or push constants if binding is -1 |
| `VERTICES` | Pass | Vertex bytes |
| `ATLAS` | Imported texture, entry capacity | Returns an atlas handle |
| `BATCH_ATLAS` | Width, height, entry capacity | Returns a 2D atlas for an adaptive window |
| `PRESENT_BATCH` | Background RGBA | Six vertices per clipped quad, in draw order |
| `FONT` | Face index, pixel size | Font path; returns a font ID |
| `SHAPE` | Font ID and direction | UTF-8 input and a glyph buffer |
| `FLUSH` | — | — |

`INFO` returns backend, logical width and height, pixel width and height, scale in
120ths, refresh in mHz, monotonic ns (two words), maximum texture axis, format mask,
device heap size (two words), closed state, and active swapchain width and height.
An event header contains the kind, four fields, payload size, and monotonic ns
(two words).

`RETRY` is a temporary condition, such as no swapchain image or clipboard serial.
If an event buffer is too small, the host returns `LIMIT` and keeps the event in
the queue. Read its payload size from the header and try again. Pointer coordinates
use 1/256 of a logical pixel. Scroll events carry either that unit or 120 units per
wheel detent. Wayland can report both views of one wheel gesture. Keys carry evdev
codes and XKB keysyms. Text events carry UTF-8. Wayland IME events report preedit
replacement, deletion lengths, and committed text in that order. File drops report
one decoded local path per event.

To shape text, allocate an imported RGBA8 atlas and add a font per run. FreeType packs
coverage and premultiplied color glyphs. HarfBuzz returns visual glyphs, UTF-8 cluster
offsets, advances, bearings, and atlas rectangles. Use `linux_text.visual_metrics`
and `caret_advances` with `text_metrics` for ink bounds, wrapping, and hit testing.
Choose run boundaries and fallback fonts in the caller. `FLUSH` uploads only the
changed atlas region before submission. Linux allocates CPU tiles of 32 × 32 texels
on demand. Each texel uses one coverage byte. Only tiles touched by color glyphs
switch to premultiplied RGBA. Glyph locations stay fixed. The GPU import stays RGBA8.
Replace the atlas when it fills.

## Checks

```sh
bash scripts/dev/bootstrap.sh
bash packages/tetra-surface/tests/check_wayland.sh
VK_DRIVER_FILES=/dev/null bash packages/tetra-surface/tests/check_studio.sh --glyphs
```

The glyph check runs a Wayland batch with an unusable Vulkan loader. It checks text coverage,
emoji size, color and opacity. The graph check compiles SPIR-V fixtures and a Tetra executable with
`--allocator=global`. It checks a headless Vulkan device, X11 fallback, and a nested
Wayland swapchain across a fractional scale change. The golden pixels cover an image
upload, backdrop reads, a blur chain, and color glyphs. The Wayland client presents 10,000
frames. The check allows at most 1 MiB of RSS or peak RSS growth after frame 1,000.
Use `quick` for the same paths without the long run.

The check needs a Vulkan device, `glslangValidator`, `niri`, `Xvfb`,
`dbus-run-session`, Python, Fontconfig, a font with Ukrainian characters, and a
color emoji font. The input fixtures also need a C compiler, `pkg-config`,
`setxkbmap`, `xrdb`, and the Wayland, X11, XInput, XTest, XRandR, Xcursor, XCB, and
xkbcommon development files.

To regenerate the authenticated native objects, run `bash packages/tetra-surface/native/build.sh
host`, and `vulkan` or `fonts` instead of `host` for the other inputs. Each recipe in
`native/recipes` lists the sources, the flags and the result. A program written in Tetra checks
and rewrites the object file. With `--check` the command compares the result with the file in the
repository and changes nothing. Use the Clang version that the checked-in object names,
Vulkan headers, and the Wayland, X11, xkbcommon, HarfBuzz, and FreeType development
files. Bootstrap the compiler after regenerating the object and its hash pins.

A recipe has one step per line. Indented lines continue a step, and `| TEXT` keeps an argument with
spaces in one piece. `$NAME` inserts a variable; `$work` is a private directory and `$cache` holds
downloaded sources.

| Step | Meaning |
| --- | --- |
| `tool NAME: VERSION` | the first line of `NAME --version` must start with this text |
| `set NAME WORDS`, `flags NAME PACKAGES` | a variable, from words or from `pkg-config` |
| `pin FILE SHA256` | the file must have this digest |
| `run COMMAND`, `copy FROM TO` | start a tool, copy a file |
| `shader`, `font`, `header ... end` | write SPIR-V or font tables as a C header |
| `each NAME VALUES ... done` | repeat the lines for every value |
| `canonical FROM TO SYMBOLS` | sort the object and keep only these public symbols |
| `install FROM TO` | update the file in the package, or compare it with `--check` |

To build a compact Linux x64 compiler, run `bash scripts/dev/bootstrap.sh --compact`
with `strip` and `upx` on `PATH`. The script requires a result below 25 MB.

[semaphores]: https://docs.vulkan.org/guide/latest/swapchain_semaphore_reuse.html
