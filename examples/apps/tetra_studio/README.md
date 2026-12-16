# Tetra Studio

Tetra Studio is one interactive app for the Surface engine and Tetra UI. It uses
the same Tetra source for its window, input, layout, and shader controls. The
engine host supplies the window, graphics device, clipboard, fonts, and telemetry.

## Build and run

From the repository root, build the compiler once with `bash scripts/dev/bootstrap.sh`.
Then use one command per target. Both commands build `examples/apps/tetra_studio/main.t4`.

```sh
bash examples/apps/tetra_studio/run.sh linux
bash examples/apps/tetra_studio/run.sh web
```

The Linux app needs the Vulkan loader, a Wayland or X11 session, and Noto Sans, DejaVu Sans,
or Liberation Sans. Plain Wayland windows use shared memory. X11 and full Liquid Glass need
a Vulkan 1.3 device. If more than one Vulkan driver is available, use `VK_DRIVER_FILES`
to select one.

For the web app, open <http://127.0.0.1:8080/> in Firefox or Chromium with WebAssembly
JavaScript Promise Integration. Studio uses WebGPU when available. Otherwise, it uses WebGL2
or Canvas2D to draw the same controls and text at the canvas's physical resolution.
In these modes, Tetra samples the light field and lenses on a 256 × 144 grid. All five
optics controls work. The blur and edges differ from the full-resolution shader.
Set `TETRA_STUDIO_PORT` to use a different port.
The script serves the generated `index.html`, Wasm module, and loader from
`.cache/tetra-studio/web`. The Wasm module includes the WGSL shaders.

On narrow windows the panels stack. The section tabs and footer stay visible while
the content scrolls. On touchscreens, swipe vertically to scroll or horizontally
to adjust a slider. To move past the virtual list, scroll outside it or at its edge.

## Run one signed bundle on both targets

The checked-in development bundle has SHA-256
`53e219ce059936a34df015eff2a32dd2a7a967de4ee0c0d54cc380e98be5427e`.
The self-hosted compiler signed it with a temporary development key. Its
signer fingerprint is
`e65a5cbc293ae281527c19b5eb4bf93b47d5bbe155755fb448f88cfb16ee7a3b`.
To use a local signer instead, build once and use that file for both commands.
A different signer changes the hash. Do not copy signing keys.

```sh
app=examples/apps/tetra_studio
mkdir -p .cache/tetra-studio/web
bundle=.cache/tetra-studio/studio.tdx
./tetra build --emit todex -o "$bundle" "$app"
sha256sum "$bundle"
./tetra run "$bundle"
./tetra materialize "$bundle" --target wasm32-web -O2 -o .cache/tetra-studio/web/studio.wasm
python3 -m http.server 8080 --bind 127.0.0.1 --directory .cache/tetra-studio/web
```

To check the same file in nested Wayland, Firefox and Chromium:

```sh
bash packages/tetra-surface/tests/check_studio.sh "$bundle"
TETRA_STUDIO_TODEX="$PWD/$bundle" TETRA_STUDIO_FIREFOX_HEADED=1 \
  go test ./compiler/codegen/backend/wasm32_web -run '^TestStudioTodex$' -count=1
```

## Use the workbench

- **Controls:** Try the button styles and form controls. Drag across a text field to
  select text. Double-click a word or triple-click the line. Use Ctrl+C, Ctrl+X,
  and Ctrl+V to copy, cut, and paste. Ctrl+Z and Ctrl+Y undo and redo edits in the
  current field. The second field previews Markdown. Each field holds 256 UTF-8 bytes.
  The Profile menu changes contrast independently of the selected theme.
- **Layouts:** Drag the center divider. Switch between stacks and a grid. Use the
  wheel, drag the list, or drag its scroll bar. Right-click to jump to the first or
  last of 100,000 rows. The action buttons open a dialog, toast, and context menu.
- **Motion:** Change the signed-distance shape from button to card to island. Turn
  on the droplet and drag it into the shape. Click either slot to move the shared
  card. Click or drag in the spring area while the dot moves, then change its tuning.
- **Liquid Glass:** Drag either lens and change its blur, refraction index, color
  dispersion, rim glow, and corner radius. The scene includes an uploaded color
  texture and an animated light field.

The top bar shows FPS, frame time, memory, and the active backend when space permits.
Linux reports process RSS. The browser reports WebAssembly linear memory in MiB.
When nothing moves, Studio shows **Idle** and refreshes memory about five times a second.
Input wakes the renderer. The browser follows the system motion preference until you
use the motion button. **Motion: Off** holds the current lighting and finishes transitions.
Resuming motion does not advance the animation by the time spent paused.

Use Tab and Shift+Tab to move between groups. Use arrows within a group, Enter to
activate, and Esc to close a dialog or menu. Outside text fields, 1–4 switch sections.
Arrows adjust a slider or move a lens. Hold Shift to change the lower range limit or
move a lens one pixel. In the list, Page Up and Page Down move by a viewport.
Home and End jump to the first and last items. Ctrl+Q closes the app.

Level, Range and the five optics controls share
[Tetra UI parameters](../../../packages/tetra-ui/README.md#interactive-controls).
Page Up and Page Down change a value by ten percentage points. When both range
handles coincide, tap to either side to reopen the interval. The browser announces
the same units as the readout, including the refraction index.

## Check the build

```sh
bash packages/tetra-ui/shaders/rebuild.sh --check
bash packages/tetra-surface/tests/check_studio.sh
```

The second command uses a private nested Niri compositor under Xvfb. It checks
2D and Vulkan pixels, idle reclamation, fractional resize, mouse and clipboard input, and a peak
resident memory limit of 40 MiB. It needs Niri, Xvfb, `grim`, `wl-paste`, Python 3,
`dbus-run-session`, a C compiler, and X11/XTest development files. The Vulkan
driver's pages mapped into the process count toward the limit. The test reports application and
launcher RSS separately. DRM residency can overlap those pages and is not added to RSS.

To test the smaller Levels application without a Vulkan driver:

```sh
VK_DRIVER_FILES=/dev/null bash packages/tetra-surface/tests/check_studio.sh --levels
```

To run the memory check with the Intel Vulkan driver on a multi-GPU Linux system:

```sh
VK_DRIVER_FILES=/usr/share/vulkan/icd.d/intel_icd.json \
    bash packages/tetra-surface/tests/check_studio.sh
```

The `TestStudioUsesBrowserHost` test checks Wasm imports, fractional resize, pixels,
text input, and controls in headless Chromium.
`TestStudioAdaptiveInteraction` checks touch, keyboard navigation, browser accessibility
roles, clipboard responses, undo, contrast, idle redraws and lens pixels. `TestStudioTodex`
runs the browser checks on the materialized bundle.
`TestStudioFirefoxFallback` checks Firefox with WebGPU disabled. To check WebGL2 in
addition to Canvas2D, run the test on a display with `TETRA_STUDIO_FIREFOX_HEADED=1`.

## Rendering measurements

One paired local run compared the previous development bundle (`62b9295475f9`) with
the bundle above. Both used the same machine, headless Chromium, forced Canvas2D,
920 × 584 CSS pixels, scale 1.25 and an optimized Wasm build. Times are changes in
Chromium's main-thread `Performance.TaskDuration`, in milliseconds. A shape is a call
to the text runtime's UTF-8 shaper. The counts exclude hits in the caption cache.

| Workload | Time before | Time after | Shapes before | Shapes after |
| --- | ---: | ---: | ---: | ---: |
| Controls, 1.5 s idle (8 frames) | 81 | 67 | 400 | 24 |
| Drag Level, 90 frames | 907 | 784 | 4,500 | 361 |
| Animated glass, 90 frames | 1,955 | 1,419 | 3,240 | 1 |
| Paused glass, 1.5 s idle (7 frames) | 176 | 56 | 252 | 0 |

After startup, sample Controls, then drag from (50, 421) to (228, 421) in 2-pixel
steps, one per animation frame. Both runs ended at 85%. Open Liquid Glass, wait
700 ms, sample 90 animation frames, then disable motion and wait 420 ms before
the idle sample. The fallback reuses its existing image during idle telemetry updates.
These timings vary with hardware and browser load. They do not measure GPU time.

In a paired run on Linux with Intel graphics, the direct `-O2 --allocator=global` build
reported 32,680 KiB of current RSS on the initial Controls screen with the full graph
and 20,324 KiB with the 2D batch. At the same 640 × 420 slider checkpoint, Levels used
28,800 KiB and 13,536 KiB respectively. These are single snapshots, not peak estimates.
The test also opens Liquid Glass, checks the text after a fractional resize, waits for
graph retirement, then opens Liquid Glass again. The process limit remains 40,960 KiB.

The bundled web font covers Latin and Cyrillic. Some emoji and Japanese characters
still show missing-glyph boxes. Browser checks verify the accessibility tree and input
events. They do not measure spoken output or replace testing on a physical touchscreen.
