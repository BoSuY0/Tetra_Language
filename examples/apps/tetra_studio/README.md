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

For the web app, open <http://127.0.0.1:8080/> in a Chromium browser with WebGPU and
WebAssembly JavaScript Promise Integration. Set `TETRA_STUDIO_PORT` to use a different port.
The script serves the generated `index.html`, Wasm module, and loader from
`.cache/tetra-studio/web`. The Wasm module includes the WGSL shaders.

Both targets render at the current window's physical resolution. On narrow windows,
the panels stack. Scroll outside the virtual list to move through the workbench.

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

The top bar shows FPS, frame time, resident memory, and the active backend. Use the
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
