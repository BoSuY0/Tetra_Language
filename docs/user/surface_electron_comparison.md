# Tetra Surface And Electron: Bounded Product-Slice Comparison

This document explains what the current Tetra Surface product slice can and
cannot claim against an Electron-style desktop app stack.

The claim is intentionally narrow:

> Tetra Surface can ship a bounded Linux/web desktop-style app slice without
> Electron, Chromium as an app runtime, React, DOM-authored application UI, CSS
> runtime, user JavaScript app logic, or platform-native widget UI.

This is not an Electron API compatibility claim, not an all-platform desktop
claim, and not a native-widget parity claim.

## Evidence Boundary

Primary product-slice evidence:

- Flagship source:
  `examples/surface_migration_tetra_control_center.tetra`
- Flagship contract:
  `examples/cli/projects/tetra_control_center/docs/surface-flagship-contract.md`
- Headless runtime:
  `reports/surface-product-slice/flagship/headless-block-system.json`
- Linux real-window runtime:
  `reports/surface-product-slice/flagship/linux-x64-real-window-block-system.json`
- Web browser-canvas runtime:
  `reports/surface-product-slice/flagship/wasm32-web-browser-canvas-block-system.json`
- Developer loop:
  `reports/surface-product-slice/dev-workflow-flagship/surface-dev-workflow.json`
- Package and update story:
  `reports/surface-product-slice/package-flagship-task6/surface-package.json`
- Template onboarding:
  `reports/surface-product-slice/template-smoke-task5/surface-template-smoke.json`

Release-level Surface evidence and nonclaims remain governed by
`docs/release/surface_product_readiness_audit.md`,
`docs/spec/surface/surface_v1.md`, and `docs/spec/core/current_supported_surface.md`.

## Matrix

- **Area:** App UI authoring
  - **Surface status:** Green
  - **Evidence:** Flagship source uses Surface, Block, and Morph directly.
  - **Boundary:** No DOM-authored app UI tree, no React runtime, no CSS runtime, no user JavaScript
    app logic.

- **Area:** Linux windowed app slice
  - **Surface status:** Green
  - **Evidence:** Linux real-window flagship report and app-shell release evidence.
  - **Boundary:** Scoped Linux evidence only; no macOS or Windows production target-host claim.

- **Area:** Web delivery
  - **Surface status:** Green
  - **Evidence:** `wasm32-web` browser-canvas flagship report and package web bundle.
  - **Boundary:** Browser canvas target only; no DOM application UI ownership claim.

- **Area:** Morph recipe evidence
  - **Surface status:** Amber
  - **Evidence:** Morph gate and flagship recipe evidence cover app shell, toolbar, split pane,
    status bar, command item, settings form, log row, empty state, and error panel.
  - **Boundary:** Morph remains bounded evidence over Block, not a promoted production widget
    toolkit.

- **Area:** Product-shaped flagship
  - **Surface status:** Green
  - **Evidence:** Tetra Studio Shell source covers navigation, content panels, command palette,
    settings, logs/output, status bar, dialog row, error/retry surface, and app-shell state.
  - **Boundary:** Helper or web-hosted Control Center sidecars are integration plumbing, not the
    core Surface UI claim.

- **Area:** Developer loop
  - **Surface status:** Green
  - **Evidence:** `tetra.surface.dev-workflow.v1` records initial, warm-cache, token-change,
    recipe-change, and source-change rebuild steps for the flagship source.
  - **Boundary:** Fast rebuild evidence only; no hot reload, React Fast Refresh, or DOM hot-reload
    claim.

- **Area:** Packaging
  - **Surface status:** Green
  - **Evidence:** `tetra.surface.package.v1` records linux-x64 and wasm32-web flagship packages,
    local assets, install/run evidence, web bundle evidence, artifact hashes, and a hash-pinned
    update channel manifest.
  - **Boundary:** Signing, notarization, automatic runtime updates, and network update fetching
    remain nonclaims.

- **Area:** Templates
  - **Surface status:** Green
  - **Evidence:** `studio-shell` template is generated, checked, built, run, inspected, visually
    tested, and packaged by template smoke.
  - **Boundary:** Template packaging is local smoke evidence, not an app-store distribution claim.

- **Area:** Inspector and static evidence
  - **Surface status:** Green
  - **Evidence:** Surface inspector and product gates validate
    Block/Morph/layout/paint/accessibility/event/focus/perf evidence.
  - **Boundary:** Static inspector output is not browser devtools or React devtools.

- **Area:** Accessibility metadata and bridge
  - **Surface status:** Amber
  - **Evidence:** Existing Surface gates record accessibility metadata and scoped bridge evidence
    for supported targets.
  - **Boundary:** Full screen-reader validation remains a nonclaim.

- **Area:** Clipboard and IME
  - **Surface status:** Amber
  - **Evidence:** Linux app-shell ledger carries scoped clipboard and IME evidence.
  - **Boundary:** Cross-platform clipboard/IME parity is outside this slice.

- **Area:** Dialogs, file picker, notifications, tray, deep links
  - **Surface status:** Amber/Red
  - **Evidence:** App-shell ledger uses blocked-pass or nonclaim rows where target evidence is
    absent.
  - **Boundary:** These rows must not be described as supported until target evidence exists.

- **Area:** Crash and error surfaces
  - **Surface status:** Amber
  - **Evidence:** Flagship UI has an error/retry surface, and release smoke records bounded
    crash/error diagnostics for a reference app.
  - **Boundary:** No Electron crash reporter dependency, no network upload, and no full crash
    service claim.

- **Area:** Rich text and bidi
  - **Surface status:** Red NONCLAIM
  - **Evidence:** No product-slice evidence.
  - **Boundary:** No full rich text or full bidi claim.

- **Area:** Native platform widgets
  - **Surface status:** Red NONCLAIM
  - **Evidence:** Surface uses Block/Morph and compatibility widgets only where documented.
  - **Boundary:** No native widget parity claim.

- **Area:** GPU renderer parity
  - **Surface status:** Red NONCLAIM
  - **Evidence:** No product-slice evidence.
  - **Boundary:** No GPU renderer parity claim.

- **Area:** Electron APIs
  - **Surface status:** Red NONCLAIM
  - **Evidence:** No product-slice evidence for Electron API compatibility.
  - **Boundary:** No Electron API compatibility claim.

- **Area:** macOS Surface app
  - **Surface status:** Red NONCLAIM
  - **Evidence:** No product-slice target-host evidence.
  - **Boundary:** No macOS Surface production support is claimed for this slice.

- **Area:** Windows Surface app
  - **Surface status:** Red NONCLAIM
  - **Evidence:** No product-slice target-host evidence.
  - **Boundary:** No Windows Surface production support is claimed for this slice.

- **Area:** Production signing and notarization
  - **Surface status:** Red NONCLAIM
  - **Evidence:** Package report records signing and notarization as nonclaims.
  - **Boundary:** No signing or notarization claim without platform evidence.

- **Area:** Automatic network updates
  - **Surface status:** Red NONCLAIM
  - **Evidence:** Package report records a hash-pinned local update-channel manifest only.
  - **Boundary:** No automatic network updater claim.

## Practical Reading

Use Surface for this slice when the app can live inside the current
Surface-owned UI model: Block/Morph composition, local package assets,
linux-x64 and wasm32-web targets, and explicit nonclaims for unsupported
platform services.

Use Electron or another mature desktop shell when the product needs broad
Electron API compatibility, existing Node/Electron plugin ecosystems, mature
cross-platform native integration, production signing/notarization workflows,
automatic network updates, native widget parity, full rich text, full bidi, or
full screen-reader validation today.

## Guardrails

Public wording should keep these constraints:

- Say "bounded Linux/web app slice" or "bounded Electron alternative".
- Do not say "Electron replacement", "Electron parity", or "Electron API
  compatible".
- Do not say "React replacement" or "CSS replacement"; say the flagship source
  does not use those runtimes.
- Do not promote Morph to production support; describe Morph as bounded recipe
  evidence over Block.
- Keep macOS, Windows, GPU renderer parity, native widgets, rich text, full
  bidi, full screen-reader validation, signing/notarization, and automatic
  network updates as `NONCLAIM` rows until new target evidence exists.
