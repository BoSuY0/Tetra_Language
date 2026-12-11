# Surface engine core

These Tetra modules provide rendering, scene, geometry, and text primitives. The core
algorithms do not depend on a window or graphics API. Scene and layout coordinates use
the caller's units. Text uses integer subpixel units.

- `lib.engine.target_caps` describes a device and declares `RenderTargetMaterializer`. A backend
  allocates a texture from its descriptor and returns an opaque handle. The caller owns a
  successful handle until it releases it through the same backend.
- `lib.engine.render_graph` uses dense pass and resource IDs. Each logical resource has at most
  one writer. A read without a writer must refer to an import. Use distinct resource IDs for
  feedback, then use the compiled slot IDs to reuse memory. Writes or reads in the same pass
  share an inclusive lifetime boundary, so a backdrop source and its destination never alias.
  The planner rejects cycles before it prunes irrelevant passes. It retains the present target
  until presentation. The caller must prevent overlapping imports of the same physical target.
- `lib.engine.spatial_index` builds a snapshot of axis-aligned bounds in flat Morton order. A
  viewport query reports exact closed-boundary intersections in x and y. A frustum query rejects
  boxes outside any supplied plane, which can retain boxes at oblique corners. Selective queries
  can skip most of the tree. All-hit or heavily overlapping queries can take linear time.
  The prefix index updates extents and finds offsets and ranges in logarithmic time.
- `lib.engine.layout_solver` solves a contiguous row or column of rectangles. Supply reusable
  scratch for the largest child range. Changing a child marks it dirty; mark a box dirty when
  its settings or range change. The solver respects minimum sizes even when content overflows.
- `lib.engine.text_metrics` steps through Unicode graphemes and wraps text at word or caller-set
  breaks. Supply caret advances in logical order from a font or shaper. Whitespace is preserved.
  A hard break has no advance. Soft wraps have upstream and downstream caret positions, and
  colocated carets have a deterministic hit rule. Glyph metrics measure visual runs supplied by
  the caller. Shaping and bidirectional reordering are outside this module.
- `lib.engine.host` opens a window, reads input, loads a graph, and presents frames.
  Keep the caller's aligned work buffer alive and exclusive until the host closes.
  The host owns graph and atlas handles. Input text views expire at the next event.
  Call `presented` after a successful submission. `telemetry` reports FPS over a
  half-second interval, the latest frame interval in ms, resident KiB, and the
  active backend name. The Linux provider reads resident memory. An unavailable
  reading is -1 KiB.
- `lib.engine.draw_batch` clips and packs rounded shapes and shaped text in one
  bounded vertex stream. Keep its work buffer alive until the last frame has
  used it. The host copies the stream on submission. The batch reports overflow
  instead of growing the buffer.

Run the native tests, the 100,000-item demo, and the pinned Unicode 17 grapheme corpus:

```sh
bash scripts/dev/bootstrap.sh
bash packages/tetra-surface/tests/check_engine_core.sh
```

The runner stages source links under `.cache/` because the enclosing Surface capsule lists native
dependencies. It also checks the WASI interfaces. The current WASI backend does not provide the
memory ABI needed to build the heap-allocating demo.
