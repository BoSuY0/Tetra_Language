# Tetra Surface 2 Implementation Plan

**Goal:** Replace every prototype or substituted Surface path with the approved
lossless Linux/Web engine and prove the real product end to end.

**Execution:** Run waves in dependency order with TDD, spec review, code review,
Graphify update, and evidence recording after every wave.

## W00 — Truth Reset And Baseline

- Create durable design/workflow records and preserve current legacy evidence
  only as historical/nonclaim.
- Repair the pre-existing nondeterministic consumed-descendant diagnostic.
- Add negative gates for source-name rendering, Go scene enrichment, manual
  Morph rendering, self-goldens, and hardcoded measured values.
- Verify targeted compiler, Surface, host, runtime-smoke, validator, and CLI
  checks before production code changes.

## W01 — Trusted Runtime Boundary

- Add verified static linking for trusted native archives/objects.
- Specify pointer ownership, borrow duration, callback prohibition, and thread
  rules while keeping user aggregate FFI closed.
- Add compiler-owned static `init/update/view` registration for native and WASM.
- Pin native dependency versions, licenses, manifests, and SBOM inputs.

## W02 — Lossless Scene Core

- Implement application/window runtimes, reusable scene arenas, two-word keys,
  typed epoch handles, immutable generations, and transactional commits.
- Replace compact Block values with typed layout/paint/content/input/state/
  motion/accessibility arena records.
- Unify topology, hit testing, and accessibility projection.
- Add deterministic exact serialization and lossless round-trip tests.

## W03 — App Model, Diff, Events

- Implement typed reducer actions, scoped revisions, and keyed diff.
- Define invalidation for paint, text, layout, events, accessibility, reorder,
  reparent, add, and remove.
- Implement reverse-paint hit testing, capture/target/bubble, pointer capture,
  focus scopes, modal traps, and deferred rebuild.
- Batch/coalesce host events and eliminate idle polling/present.

## W04 — Text, Editor, Layout, Assets

- Integrate HarfBuzz, FreeType, bidi, grapheme, and line-break support with
  pinned Ukrainian-capable fonts and bounded caches.
- Implement IME, clipboard, grapheme selection, undo/redo, multiline/code
  editing, syntax spans, and virtualized lines.
- Complete intrinsic layout, responsive profiles, scrolling, and virtualization.
- Add bounded image codecs and build-time SVG-to-PathBlob conversion.

## W05 — DisplayList And CPU Renderer

- Implement typed contiguous commands, clip chains, transforms, fills, strokes,
  gradients, borders, shadows, glyphs, images, and layers.
- Implement premultiplied BGRA8, analytical AA, 64x64 damage tiles, bounded
  workers/caches, command reuse, and old/new damage union.
- Use the same renderer core for headless and packaged targets.
- Remove placeholder glyph/icon/radius and generic-rectangle fallbacks.

## W06 — Host ABI v2

- Add versioned frame packets, resources, batched events, reusable buffers,
  damage, cursor, IME, accessibility, metrics, and real multi-window handles.
- Move Linux to in-process rendering and persistent Wayland buffers with frame
  callbacks, releases, fractional scale, and presentation timestamps.
- Add real web input/composition and dirty/animation-only scheduling.
- Isolate `present_rgba` in compiled-out-by-default `surface.legacy`.

## W07 — Morph 2 And Tetra Precision

- Replace hash/count tokens with typed `TokenID` tables and the approved
  resolver order.
- Build light, graphite dark, and high-contrast themes with the 4 px rhythm,
  radii 6/10/14, and deterministic motion tokens.
- Implement the production shell, navigation, input, overlay, data, status, and
  feedback recipes with complete state matrices.
- Recipes author scene nodes only; no pixels or hidden application state.

## W08 — Accessibility, I18n, Motion

- Project complete accessibility values/actions/bounds from ResolvedScene.
- Implement Linux AT-SPI and engine-owned browser accessibility mirror.
- Add compiled Ukrainian/English catalogs, plurals, numbers/dates, and an RTL
  conformance locale.
- Implement deterministic animation, interruption, and reduced motion.

## W09 — Lazy GPU

- Implement Vulkan and WebGPU consumers of the same DisplayList.
- Add bounded resources/layers, presentation synchronization, device-loss
  recovery, and CPU/GPU visual-equivalence gates.
- Keep GPU uninitialized for static/small scenes unless measurements prove a
  benefit; never change styling by backend.

## W10 — Tetra Studio

- Build the interactive command bar, activity rail, resizable workspace tree,
  tabs/editor, dashboard, palette, settings, virtualized diagnostics, overlays,
  status, persistence, shortcuts, focus, and responsive profiles.
- Require the real reducer/scene/renderer/a11y path on headless, Linux, and web.
- Reject manual drawing, HTML/SVG overlays, and flagship-specific renderer code.

## W11 — Developer Loop And Migration

- Build a live, compile-time-removable Inspector with node/source/token/layout/
  paint/event/a11y/damage/cache/frame views.
- Add transactional hot reload with schema-checked state migration and safe
  compile-error retention.
- Generate real minimal/dashboard/settings/studio applications.
- Add `tetra surface migrate --check` and remove or demote old self-check apps.

## W12 — Production Evidence

- Separate golden capture, human approval, and comparison.
- Collect real process/runtime samples, provenance, platform traces, visual and
  accessibility matrices, soak results, and low-tier budgets.
- Run a paired fair Electron comparison with identical app shape and assets.
- Rewrite validators around real artifacts and run a clean same-commit final
  audit with no mock, synthetic, manual, wrapper, or substitute path.

## Final Acceptance

Linux and web must pass the direct source-to-pixels path, Tetra Studio,
Unicode/IME, accessibility, responsive visual matrix, CPU/GPU equivalence,
hard RAM/CPU/startup/latency budgets, templates, dev loop, provenance, soak,
human beauty review, and fair Electron comparison on one clean commit.
