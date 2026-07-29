# Surface 2 Canonical Font Delivery Implementation Plan

**Goal:** Deliver pinned canonical font handles to real Surface 2 apps without
filesystem lookup, application byte copies, or platform-dependent fallback.

**Context:** Implements the approved canonical-font requirement and unblocks
the packaged scene → text-frame → DisplayList → presenter path.

**Execution:** Primary agent executes checkpointed TDD batches solo; subagents
are forbidden by the user.

## Task 1 — Freeze the status ABI

- **Files:** `lib/core/surface/surface.tetra`, runtime ABI/semantics/lowering
  tables under `compiler/internal`, native/Web bridge tests.
- **Approach:** Add `register_font_pack(pack_id, out_handle)` with exact two-word
  native signature and typed `FontRegistration` wrapper. Preserve the existing
  byte-registration signature.
- **Verification:** focused runtime ABI, lowering and Web import tests.
- **Done when:** unknown packs fail before output mutation and a valid call is
  lowered identically on Linux/Web.

## Task 2 — Generate one verified builtin-font header

- **Files:** `assets/surface/fonts/manifest.json`, native text generator,
  generated header, font provenance tests.
- **Approach:** Read the manifest, verify full SHA-256/length/license inputs,
  emit deterministic arrays and pack metadata, and include the header in both
  target builds.
- **Verification:** generator determinism/hash tests and manifest validation.
- **Done when:** a byte mutation or manifest mismatch fails generation.

## Task 3 — Implement native lifetime and regenerate Linux object

- **Files:** native Linux bridge, embedded-input verifier, generator exports,
  generated object metadata and trusted input manifest.
- **Approach:** Add immutable builtin slots with bounded refcount and reuse the
  existing generation-handle validation for shape/raster/release.
- **Verification:** register/re-register/release/stale/unknown fixtures; static
  executable inspection; full Surface v2 text object tests.
- **Done when:** Ukrainian shapes and rasters from pack 1 without caller bytes.

## Task 4 — Implement and regenerate Web support runtime

- **Files:** Web text bridge/generator/runtime metadata, JS bounded-copy bridge,
  atomic output manifest tests.
- **Approach:** Export the same status call from the sidecar and forward only
  integer pack ID plus caller-owned output handle.
- **Verification:** real Node/WASM Ukrainian shape+raster and atomic publication
  rollback tests.
- **Done when:** Linux/Web select the same pack semantics and stale behavior.

## Task 5 — Connect packaged Studio

- **Files:** Surface 2 template generator and tests.
- **Approach:** Register base pack once, invoke `TextFrameBuilder`, build layout,
  DisplayList/resources/damage, and pass them to the trusted presenter; release
  on shutdown. All failure paths cancel acquired frames and keep prior scene.
- **Verification:** native/Web template build/run, headless pixels, and real
  target presenter trace.
- **Done when:** Studio text reaches pixels without manual glyph fixtures.

## Task 6 — Checkpoint evidence

- **Files:** `GOAL.md`, `.workflow/surface-2/`, Graphify artifacts.
- **Approach:** Record exact artifact hashes, commands and remaining target gaps.
- **Verification:** affected suites, `jq empty`, `git diff --check`,
  `graphify update .`.
- **Done when:** evidence is current and no font substitute remains in delivery.
