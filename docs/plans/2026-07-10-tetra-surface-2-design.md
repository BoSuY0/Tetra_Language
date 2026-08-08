# Tetra Surface 2 Design

**Status:** Approved on 2026-07-10.

## Objective

Build a direct, lossless Surface UI engine for Linux, web, and deterministic
headless execution. It must deliver modern Electron/React-class visual quality
with bounded memory, event-driven CPU use, no DOM-authored application UI, and
truthful source-to-pixel evidence.

## Decisions

- Authoring uses declarative keyed `init/update/view`, but no Virtual DOM, GC,
  runtime closures, or per-node heap objects.
- One immutable `ResolvedScene` drives layout, pixels, hit testing,
  accessibility, Inspector, and provenance.
- CPU rendering is canonical; lazy Vulkan/WebGPU consume the same DisplayList.
- Canonical appearance never drops effects according to hardware. Effects that
  miss the supported baseline block promotion until optimized.
- `Tetra Precision` supplies typed light/dark/high-contrast tokens and recipes.
- Unicode UI-grade text and plain-text/code editing are core. Rich documents
  are an optional module and do not increase every app's RSS.
- Experimental Block/Morph v1 APIs may break. Historical evidence is not
  accepted as Surface 2 proof.

## Architecture

```text
App state
  -> keyed view / typed actions
  -> Morph expansion
  -> transactional ResolvedScene arenas
  -> keyed diff + text shaping + incremental layout
  -> immutable DisplayList patches
  -> damage-aware FramePlan
  -> tiled CPU or lazy GPU backend
  -> persistent platform swapchain
```

`ApplicationRuntime` owns windows and shared resources. `WindowRuntime` owns
current/draft arenas, interaction state, layout/display caches, damage, and
frame leases. `SceneBuilder` is transaction-scoped. Persistent `Key {hi, lo}`
identifies nodes; typed `{slot, epoch}` references reject stale or cross-window
use. Failed commits keep the previous scene and frame active.

The scene stores exact UTF-8, typed layout constraints, ordered paint layers,
paths/assets, event bindings, variants, motion, and full accessibility values.
Hashes prove content; they never replace content.

## Runtime Behavior

Events are batched and normalized, then routed capture -> target -> bubble.
Semantic state belongs to the app reducer. Focus, hover, pointer capture,
scroll, animation, caret, selection, and composition belong to the runtime.
Unchanged keyed scopes reuse scene, layout, glyph, and DisplayList storage.
Idle windows wait in the host and perform no rebuild, raster, or present work.

Layout uses 26.6 fixed-point logical coordinates and receives intrinsic text
measurements only from `TextSystem`. Text uses pinned fonts, HarfBuzz,
FreeType, bidi, grapheme segmentation, and Unicode line breaking. Assets are
content-addressed, bounded, decoded asynchronously, and SVG is compiled to a
safe path representation at build time.

### Build-time SVG PathBlob contract

The compiler owns a deliberately small static SVG path frontend. It accepts a
single `svg` root with a finite `viewBox` and geometry-only `path` descendants,
normalizes relative, horizontal, vertical, and smooth path operations to
absolute canonical operations, and emits little-endian `PathBlob v1` words in
26.6 fixed point. The blob stores exact move, line, quadratic, cubic, arc, and
close commands plus the source view box; painting remains a scene/DisplayList
concern.

The frontend is bounded by input, element, command, and coordinate limits and
rejects DTD/entities, processing instructions, scripting, event attributes,
external references, CSS, animation, text, images, and transforms. Unsupported
SVG is a build diagnostic rather than a runtime fallback. Linux, Web, and
headless only receive the validated `PathBlob`; no runtime target contains an
XML/SVG parser. The geometry-only compiler frontend was selected over a runtime
SVG library (which would grow RSS and attack surface) and over pre-rasterized
icons (which would lose scale-independent canonical appearance).

The CPU backend uses premultiplied BGRA8, 64x64 damage tiles, analytical
antialiasing, and bounded caches. Host ABI v2 provides multi-window handles,
batched events, resources, versioned frame packets, reusable buffers, damage,
IME, accessibility, and metrics. Linux uses persistent Wayland buffers; web
uses real browser events and dirty/animation-only frame scheduling.

## Product And Quality Boundary

Tetra Studio is the flagship proof: command bar, activity rail, resizable tree,
tabs, UTF-8 editor surface, dashboard, palette, settings, virtualized
diagnostics, menus/modals/toasts, persistence, keyboard/focus, and responsive
compact/medium/expanded layouts.

Every promoted artifact carries:

```text
source SHA -> binary SHA -> runtime trace -> scene SHA
           -> DisplayList SHA -> frame SHA
```

Goldens are captured, approved, and compared separately. Performance reports
contain raw samples and process/environment identity. Synthetic frames,
hardcoded observations, filename branches, manual overlays, and reconstructed
scenes are forbidden from promotion.

## Release Budgets

On the pinned low-tier Linux runner at 1280x800: cold meaningful frame p95 is
at most 150 ms, warm p95 at most 80 ms, idle redraws are zero, idle CPU at most
0.3% of one core, input-to-present p95 at most 20 ms, steady RSS at most 40 MiB,
peak RSS at most 64 MiB, and post-warm 30-minute growth at most 2 MiB.

Surface 2 is complete only when the direct Linux/Web path, Studio, Unicode,
accessibility, visual review, budgets, soak, provenance, and fair Electron
comparison all pass on one clean commit.
