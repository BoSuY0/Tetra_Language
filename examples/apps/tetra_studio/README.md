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

The Linux app needs Vulkan 1.3, a Wayland or X11 session, and Noto Sans, DejaVu Sans,
or Liberation Sans. If more than one Vulkan driver is available, use `VK_DRIVER_FILES`
to select one.

For the web app, open <http://127.0.0.1:8080/> in Firefox or Chromium with WebAssembly
JavaScript Promise Integration. Studio uses WebGPU when available. Otherwise, it uses WebGL2
or Canvas2D to draw the same controls and text at the canvas's physical resolution. The
Liquid Glass and Motion previews use simple translucent shapes in this mode.
Set `TETRA_STUDIO_PORT` to use a different port.
The script serves the generated `index.html`, Wasm module, and loader from
`.cache/tetra-studio/web`. The Wasm module includes the WGSL shaders.

Both targets render at the current window's physical resolution. On narrow windows,
the panels stack. Scroll outside the virtual list to move through the workbench.

## Run one signed bundle on both targets

The checked-in development bundle has SHA-256
`210fac840bdafec2b7bcd57c18e853f4d98b3d56a60ad4a9d0223181869ddf24`.
Native Surface execution requires a local signer. On another machine, build once
with the local development key and use that file for both commands. A different
signer changes the hash. Do not copy signing keys.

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
  select text. Use Ctrl+C, Ctrl+X, and Ctrl+V to copy, cut, and paste. The second field
  edits Markdown and shows the rendered text below it.
- **Layouts:** Drag the center divider. Switch between stacks and a grid. Use the
  wheel, drag the list, or drag its scroll bar. Right-click to jump to the first or
  last of 100,000 rows. The action buttons open a dialog, toast, and context menu.
- **Motion:** Change the signed-distance shape from button to card to island. Turn
  on the droplet and drag it into the shape. Click either slot to move the shared
  card. Click or drag in the spring area while the dot moves, then change its tuning.
- **Liquid Glass:** Drag either lens and change its blur, refraction index, color
  dispersion, rim glow, and corner radius. The scene includes an uploaded color
  texture and an animated light field.

The top bar shows FPS, frame time, memory, and the active backend. Linux reports process
RSS. The browser reports the size of WebAssembly linear memory in MiB. Use the
Light, Dark, and Glass buttons to change the palette. Use **Motion: On** to freeze
the backdrop and reduce motion. Use Tab to focus, Enter to activate, and Esc to
close a dialog or menu. Arrow keys change a focused slider. On the range slider,
hold Shift to change the lower value. Ctrl+Q closes the app.

## Check the build

```sh
bash packages/tetra-ui/shaders/rebuild.sh --check
bash packages/tetra-surface/tests/check_studio.sh
```

The second command uses a private nested Niri compositor under Xvfb. It checks
swapchain pixels across all four tabs, fractional resize, mouse and clipboard input, and a peak
resident memory limit of 40 MiB. It needs Niri, Xvfb, `grim`, `wl-paste`, Python 3,
`dbus-run-session`, a C compiler, and X11/XTest development files. The Vulkan
driver's resident memory counts toward the limit.

To run the memory check with the Intel Vulkan driver on a multi-GPU Linux system:

```sh
VK_DRIVER_FILES=/usr/share/vulkan/icd.d/intel_icd.json \
    bash packages/tetra-surface/tests/check_studio.sh
```

The `TestStudioUsesBrowserHost` test checks Wasm imports, fractional resize, pixels,
text input, and controls in headless Chromium.
`TestStudioFirefoxFallback` checks Firefox with WebGPU disabled. To check WebGL2 in
addition to Canvas2D, run the test on a display with `TETRA_STUDIO_FIREFOX_HEADED=1`.
