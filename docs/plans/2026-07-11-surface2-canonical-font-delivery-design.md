# Surface 2 Canonical Font Delivery Design

## Status and approval basis

This is a concrete subdesign of the already approved Surface 2 plan: canonical
Latin/Cyrillic/Common fonts are compiler-owned, pinned, subsetted, present on
Linux/Web/headless, and lazy script packs do not alter scene semantics.

## Observed constraints

- `assets/surface/fonts/manifest.json` pins the 383,668-byte base UI pack and
  the 214,888-byte Arabic pack with full SHA-256 and OFL provenance.
- The trusted status ABI currently registers only caller-provided font bytes.
- Native Linux and the Web support sidecar are generated independently from
  pinned C/HarfBuzz/FreeType inputs and already publish exact artifact hashes.
- Tetra global strings can carry arbitrary bytes, but generating a multi-MiB
  escaped source file would inflate every app source and duplicate build work.
- Runtime filesystem font lookup would make layout environment-dependent and
  is forbidden by the accepted plan.

## Considered approaches

1. **Escaped font bytes in generated Tetra source.** No compiler change, but it
   creates very large generated sources and copies bytes through application
   memory. Rejected for authoring/build quality and startup RAM.
2. **Runtime filesystem loading.** Small package, but non-deterministic,
   platform-dependent and unavailable to deterministic Web/headless. Rejected.
3. **Compiler-owned embedded packs in the trusted text runtime.** One pinned
   byte identity per target, no application-level byte exposure, no filesystem,
   direct `FontHandle` result, and the same lazy runtime linkage rule as current
   text support. Selected.

## Contract

Add a trusted internal status call:

```text
register_font_pack(pack_id, out_handle_ptr) -> Status
```

- `pack_id=1` is required Common/Latin/Cyrillic; `pack_id=4` is Arabic.
- Unknown IDs return `invalid_argument`; no fallback pack is silently chosen.
- Re-registering an active pack returns the same generation handle and bumps a
  bounded refcount. `release_font` decrements it; stale handles remain rejected.
- Embedded bytes are immutable and never copied into the runtime font cache.
- Caller-provided `register_font(bytes, ...)` remains unchanged for custom
  fonts and ABI tests.
- Public Tetra exposes typed `register_font_pack(Int) -> FontRegistration`; raw
  pack bytes never enter app state.

## Build and provenance

- A deterministic generator converts the two manifest-verified font files into
  one C header used by both native and Web text bridges.
- The header, manifest, font hashes and OFL license become trusted input/SBOM
  records. Any mismatch fails generation or compiler startup verification.
- Linux remains static with no `DT_NEEDED`; Web publishes the updated support
  WASM, loader and manifest atomically as one output generation.
- The text runtime remains lazy: binaries that do not import font-pack/text
  functionality do not link or initialize it.

## Failure and resource behavior

- Maximum two builtin packs and a small bounded refcount; overflow fails before
  mutation.
- Builtin release never unmaps static bytes. Custom fonts retain the existing
  bounded mapped-copy lifecycle.
- Shape/raster use the same handle validation and do not distinguish builtin
  styling or alter canonical layout rules.

## Verification

- Native and Web register the base pack without caller font bytes, shape
  Ukrainian text with no glyph 0, raster a mask, release, and reject stale use.
- Repeated registration/refcount and unknown-pack rollback fixtures.
- Exact source/font/header/artifact hashes in manifests and generated metadata.
- Static Linux executable inspection and atomic Web generation regression.
- Packaged Studio uses the base handle with `TextFrameBuilder`; no handcrafted
  glyph data or missing-text fallback is permitted.
