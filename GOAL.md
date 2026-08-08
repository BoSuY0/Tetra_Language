<active_goal_pointer>
Current active goal for this session lives in
`.workflow/tetra-v1-release-state-master-roadmap/GOAL.md`.

The active implementation source is
`docs/plans/2026-07-13-tetra-v1-release-state-master-roadmap.md`.

## Active Goal

The completed line-length limit goal lives in
`.workflow/line-length-limit/GOAL.md`.

The older Morph Rendered Beauty goal text below is preserved as historical
context and is not the active line-length limit goal.
</active_goal_pointer>

- `docs/plans/2026-07-10-tetra-surface-2-design.md`
- `docs/plans/2026-07-10-tetra-surface-2-implementation-plan.md`

Попередні line-length, six-file structure і Morph Rendered Beauty goals є
історичним контекстом. Вони не є активними для цієї гілки. Якщо старі workflow
правила суперечать цьому файлу, `GOAL.md` має пріоритет.

## Mission

Побудувати один прямий production pipeline:

```text
App state
-> declarative keyed view
-> Morph recipes
-> transactional ResolvedScene
-> keyed diff + text + layout
-> DisplayList + damage
-> CPU / lazy GPU renderer
-> Linux/Web host
-> real pixels + accessibility + provenance
```

Surface 2 має візуально конкурувати з якісними Electron/React-застосунками,
але використовувати bounded RAM, не виконувати зайву роботу в idle і не
залежати від DOM-authored application UI.

## Canonical Scope

- Production targets першої хвилі: `linux-x64`, `wasm32-web`, headless.
- Авторинг: keyed `init/update/view` без Virtual DOM і runtime GC.
- Єдина lossless scene для rendering, hit testing, accessibility та Inspector.
- CPU renderer є deterministic baseline; Vulkan/WebGPU вмикаються ліниво.
- Canonical UI не спрощується залежно від hardware.
- Text core: Unicode, Ukrainian, bidi, graphemes, line breaking, IME.
- Plain-text/code editor входить у Surface 2; rich documents є optional module.
- Morph 2 є єдиною design system і реалізує `Tetra Precision`.
- Flagship: справжній інтерактивний Tetra Studio.
- Experimental Block/Morph v1 API можна змінювати несумісно.
- Synthetic, manual, reconstructed або self-golden evidence не може промотувати
  Surface 2.

## Speed-Corrected Execution Policy

Попередній цикл був надто повільним: кожна мікрозміна отримувала окремого
implementer, spec reviewer, code reviewer, повторні handoff-звіти, десятки
повторів тесту та Graphify update. Це давало якість, але процес забирав більше
часу, ніж реалізація.

Відтепер діє такий режим:

1. Робота виконується хвилями `W00`-`W12`, а не мікротасками.
2. Один primary implementer володіє цілою хвилею або великим вертикальним
   slice до інтегрованого checkpoint.
3. Сабагенти використовуються лише коли робота справді незалежна або потрібен
   високоризиковий review. Не створювати агента для звичайного локального fix.
4. Не більше двох активних допоміжних агентів без окремої потреби.
5. TDD залишається обов'язковим для поведінки, але RED/GREEN виконується
   локально в межах wave batch.
6. Під час реалізації запускати вузькі тести. Affected-package, integration,
   Graphify і широкий review запускати один раз на checkpoint хвилі.
7. Один інтегрований spec/code review на wave checkpoint замість двох review
   для кожної мікрозміни.
8. Review findings виправляє той самий implementer одним пакетом. Повторний
   review запускається лише для конкретних блокуючих findings.
9. Agent reports мають бути короткими: changed files, tests, blockers, next.
   Не повторювати план або весь аудит у кожному handoff.
10. Не чекати агента без прогресу довше одного короткого циклу: запросити
    status, забрати task у parent controller або продовжити локально.
11. Не запускати `-count=50/100`, full-suite, soak або expensive benchmark для
    звичайної локальної зміни. Такі перевірки належать phase/final gates.
12. Process artifacts не можуть замінювати product code. Після W00 основний
    час має йти на ResolvedScene, renderer, text, host, Morph і Studio.

Ця оптимізація змінює лише cadence. Вона не послаблює acceptance criteria,
TDD, evidence integrity або фінальну Definition of Done.

## Work Waves

- [x] `W00` Truth reset, green baseline, fail-closed legacy boundary.
- [x] `W01` Trusted native runtime/link boundary і static app convention.
- [x] `W02` Lossless arenas, keys, typed handles, transactional scene.
- [x] `W03` Reducer/actions, keyed diff, events, idle event loop.
- [x] `W04` Unicode text/editor, intrinsic layout, virtualization, assets.
- [ ] `W05` DisplayList і production tiled CPU renderer.
- [x] `W06` Host ABI v2 для headless, Linux Wayland і web.
- [x] `W07` Morph 2 та Tetra Precision component system.
- [ ] `W08` Accessibility, i18n і deterministic motion.
- [x] `W09` Lazy Vulkan/WebGPU та CPU/GPU equivalence.
- [ ] `W10` Інтерактивний Tetra Studio flagship.
- [x] `W11` Inspector, hot reload, templates і migration tooling.
- [ ] `W12` Truthful visual/performance/Electron gates і final promotion.

Хвиля закривається лише після implementation, affected verification,
інтегрованого review та короткого evidence запису. Локальний зелений тест не
закриває хвилю або весь goal.

## Closure Matrix

| Wave | Implementation evidence | Real target evidence | Remaining gate |
| --- | --- | --- | --- |
| W00 | `DONE`: truth reset і fail-closed legacy policy | Validator-backed canonical-root scan | Немає |
| W01 | `DONE`: trusted linking, static app convention, capability-7 status ABI, atomic Web generation, reproducible pinned static text bundle | Web sidecar E2E; static Linux pinned-font shape/raster E2E; no `DT_NEEDED` | Немає |
| W02 | `DONE`: arenas, keys, handles, rollback, lossless serialization, canonical TextStyle, complete layout і єдина scene topology; static app gate відхиляє весь transitive legacy module closure | Headless semantics, FramePacket v2 serialization та generated binary legacy-marker scan | Немає; historical v1 sources лишаються nonclaim fixtures і не входять у Surface 2 delivery |
| W03 | `DONE`: reducer/actions, exact keyed diff, routed events, deferred rebuild and zero-idle scheduler | Deterministic headless; real Chromium 10-second zero frame/acquire/present/rAF; Linux infinite/finite blocking waits survive EINTR | Немає; persistent renderer workers належать W05 |
| W04 | `DONE`: Unicode/editor/layout, deterministic fallback, pinned font packs, full-SHA asset state/cache, bounded native codecs і safe PathBlob frontend | Linux/Web fallback та PNG/JPEG/WebP E2E; Arabic Web shaping; exhaustive Unicode 17; atomic SVG CLI | Немає; combined Web support-sidecar size лишається W12 perf risk, не correctness gap |
| W05 | `INTEGRATION`: typed DisplayList, exact transformed damage, rounded AA/clips, gradients, shadows, generation-bound glyph/image/PathBlob leases, path fill/stroke/clip, nested group opacity, general affine layers, complete wrap/flex layout, committed 64x64 damage tiles, exact row-span coalescing, four-lane cap та exact 1x/1.25x/1.5x/2x device-scale fixtures | Real pinned font проходить committed scene text → HarfBuzz → deduplicated FreeType masks → DisplayList → CPU pixels; disjoint dirty tiles preserve clean gaps; headless uses той самий renderer | Native persistent worker-pool wiring і real idle/wakeup evidence |
| W06 | `DONE`: versioned FramePacket/resources/events/damage/cursor/IME/a11y/metrics, deterministic multi-window headless, compiler-owned Web bridge and freestanding persistent-buffer Wayland Host | Canonical headless pixels; generated loader UTF-8/resize/dirty rAF; real two-window Wayland present/input/IME/clipboard/fractional-scale/presentation feedback; generated Studio acquire→render→present→blocking wait | Немає; renderer worker pool належить W05 |
| W07 | `DONE`: Surface 2-only facade, typed TokenID tables, ordered
  resolver, 20 component-specific canonical recipes, three themes/densities,
  eight states and reduced motion | Ukrainian button → CPU pixels/a11y;
  committed 98-node matrix; v1 consumer rejects | Canonical CPU pipeline and
  real Chromium keyboard focus pixels | Немає; accessibility journeys are W08,
  blind visual approval and performance are W12 |
| W08 | `END_TO_END Web / INTEGRATION Linux`: exact UTF-8 compiled `uk-UA`/`en-US`/RTL catalogs, Ukrainian plurals, allocation-free localized formatting, locale generations, deterministic interruptible scene motion, canonical accessibility packet, reducer-owned scalable typography, responsive Studio, focused engine-owned Web semantic mirror і freestanding Linux AT-SPI object bridge | Real Chromium 320×640 keyboard-driven 100%→200% scene/pixels/a11y journey and canonical `aria-activedescendant`; headless responsive Studio; real AT-SPI bus + libatspi tree/action E2E; real nested Hyprland release Studio at exact 320×640 with PID-bound compact 200% editor bounds `48,216 272×256` across three runs | Real Orca navigation/action journey |
| W09 | `DONE: canonical CPU/lazy Vulkan/WebGPU renderer`: Vulkan covers rounded/gradient/border, generation-bound paths/images/glyphs, scoped and bounded nested PathBlob/rect/rrect clips, nested opacity, exact four-corner blurred shadows through radius 10 plus up to four bounded separable non-affine radius-11..64 shadows, integer scale and arbitrary-affine image/path/glyph/rounded-fill/gradient/border/zero-blur-shadow layers; positive affine blur and a fifth large shadow reject before mutation and render through the same canonical CPU presenter; the portable compiler-owned auto-presenter owns bounded Studio policy/device/scratch, preserves cached CPU fallback, measures one probe only after three animated >8 ms frames, destroys the device for static work and uses explicit fail-closed Web stubs; WebGPU consumes validated bounded nested group-opacity/save/restore with ancestor clips, aligned rounded clips/fills/borders/gradients and up to 64 device-radius-16 shadow records under one 64 MiB work cap, generation-bound glyph/image resources, TPB1 fill/clip/stroke and up to eight sequential root children or eight recursively nested saved arbitrary-affine layers, each retaining destination-space ancestor rect/rounded/TPB1 clips, source-space rect/rounded/TPB1 clips, bounded nested inner and ancestor opacity, rect/rrect/gradient/border/shadow through device radius 16, up to eight ordered mixed image/TPB1/glyph commands, one ordered mixed image/gradient/zero-blur-shadow/border/glyph packet and TPB1 fill/stroke sequences through a lazy engine-owned swapchain with exact device-loss CPU restoration; device-radius-above-16 affine blur fails closed; arbitrary filters are outside the approved opcode baseline and nonzero layer blur/offset fails transactionally | Real RTX 5050 CPU/GPU pixels remain byte-exact for mixed ordered resources/effects including four ordered 8x8 radius-64 halos; real Niri/Wayland proves radius-64 Vulkan present, invalid acquire→cancel and five-radius-64 CPU fallback through reusable leases; compiled Tetra proves saved-affine positive blur selects the CPU backend and matches all 64 reference bytes; a real Studio animated journey proves measured promotion, byte-equivalent probe and static teardown; the same generated Studio source passes Linux and Web lifecycle/IME while static frames remain CPU; controlled Chromium proves the complete 91-command generated Studio packet plus WebGPU command/resource decode, clipping, 64 ordered radius-16 shadows with 65th-record fallback/recovery, two/eight sequential affine layers and two/eight nested matrix layers with ninth-layer fallback/recovery and innermost-first resolves, affine source and ancestor rect/rrect/TPB1 clips, nested inner opacity before affine resolve, ancestor opacity after affine resolve, rect/rrect/gradient/border/DPR-2 zero-blur and radius-16 source-blurred shadows, two ordered affine images, glyph runs, image→glyph, image→TPB1→glyph and image→gradient→zero-blur-shadow→border→glyph mixing plus individual affine TPB1 fill/stroke source passes and one resolve, submission, bounded fallback/recovery, no-double-present and loss fallback; headed Chromium 148 now compiles the real WGSL, matches a 64-byte clip/fill fixture five times, all 1,920,000 bytes of the complete 91-command Studio texture three times (`14a06439`), and a mixed image/gradient/TPB1/group-opacity/arbitrary-affine 64-byte fixture five times; destroying the real device restores exactly one CPU frame; headed Chromium/Wayland matches the compositor-visible GPU canvas pixel-for-pixel across three fresh profiles | Немає |
| W10 | `END_TO_END Web/Linux interaction / INTEGRATION performance`: Studio shell, typed semantic state, canonical initial source owned by the real `TextModel`, bounded versioned persistence, live cache-aware Inspector picker/values, blocking Linux loop і module-global cooperative Web runtime через caller-owned x64 aggregate ABI; Linux Host accepts normalized numeric XKB keysyms | Atomic standalone page; real Chromium IME plus full keyboard editor journey through changed pixels/canonical a11y; Linux/Web settings and Inspector traces; real focused Hyprland palette open/close, 100%→200% persistence, exact compact AT-SPI bounds, owned-source clipboard copy, external Unicode paste and `xdg_toplevel.close` across three runs | Web performance budgets |
| W11 | `DONE`: Surface 2-only templates/migration, transactional canonical Inspector, bounded timeline, compile-time Linux/Web stripping, schema-checked state migration, scoped incremental compiler session and atomic live watch | All four templates build/run; release strips Inspector; real Web candidate preserves state and compile+reload is `496.472 ms`; compile-error rollback/recovery passes | Немає; full screenshot approval matrix belongs W12 |
| W12 | `INTEGRATION`: full provenance CLI plus immutable canonical capture→human approve→read-only compare kernel shared by standalone/`tetra surface golden`; validator-owned approved-bundle verifier | Packet/hash/overflow/symlink/traversal/overwrite/wrong-commit negatives; marker-free truth scan with explicit trusted policy | Clean-commit real-target approval plus visual/perf/soak/Electron promotion matrix |

## Current Progress

- `DONE W03 app/diff/events/idle loop` — typed init/update/view lifecycle,
  scoped actions, exact keyed invalidation, allocation-free patch entries,
  capture/target/bubble, focus/modal/pointer capture and deferred rebuild pass
  consolidated semantics. A real Chromium Studio records zero frames, app
  steps, acquire/present boundaries and pending rAF over ten seconds after its
  first present. Native infinite and finite Host waits block directly in poll,
  survive EINTR and preserve the original deadline. Persistent renderer worker
  ownership remains W05 and no longer blocks W03. Evidence:
  `.workflow/surface-2/verification/W03-final-closure.md`.

- `DONE W06 Host ABI v2` — the 256-byte generation-bound FramePacket, typed
  resources/damage/metrics/accessibility, reusable multi-window handles and
  lossless events pass runtime ABI, lowering and canonical headless rendering.
  The compiler-owned Web bridge passes UTF-8 input, resize, dirty-only rAF and
  real canvas pixels. The complete freestanding Linux Host suite passes
  persistent Wayland buffers/releases, frame/presentation callbacks,
  fractional scale, XKB, pointer/IME/clipboard, disconnect and multi-window.
  Generated Studio passes its direct acquire→render→present→blocking wait
  lifecycle. Persistent renderer workers remain W05. Evidence:
  `.workflow/surface-2/verification/W06-final-closure.md`.

- `DONE W07 Morph 2 / Tetra Precision` — integer TokenID tables and exact
  `base→theme→contrast→density→variant→state→local` resolution pass. All 20
  production recipes author canonical scene records only; the 98-node matrix
  covers light/graphite/high-contrast, three densities, eight states and
  reduced motion. Morph→DisplayList→CPU pixels passes, transitive v1 delivery
  fails closed, and real Chromium keyboard focus changes canonical pixels.
  Human blind review and performance remain W12. Evidence:
  `.workflow/surface-2/verification/W07-final-closure.md`.

- `DONE W11 developer loop/migration` — canonical live Inspector, bounded
  timeline and compile-time release stripping pass. Hot reload is transactional
  and schema-checked: invalid compile/migration retains the active app/state,
  while real Web candidate swap preserves state and currently completes
  compile+reload in `496.472 ms`. Minimal/dashboard/settings/studio templates,
  source-located `migrate --check`, atomic watch generations and dependency
  fingerprints pass. Screenshot approval is W12. Evidence:
  `.workflow/surface-2/verification/W11-final-closure.md`.

- `END_TO_END Web / PARTIAL W08 canonical browser focus` — TAX2 focused bit
  now projects to `aria-activedescendant` on a focusable production canvas
  with `role=application`, retaining keyboard/IME delivery on the canvas.
  attribute. Default focus changes now schedule semantic rebuilds; real
  Chromium confirms `Tab/Shift+Tab` moves `editor → command → editor`, emits
  two presents and changes canvas checksums as Morph focus rings move. Initial
  view and TAX2 now share editor focus in the same first generation. Orca and
  focused Linux shortcut navigation remained at this checkpoint; the later
  real-Hyprland checkpoint closes compact 200% sizing and compositor close.
  Evidence: `.workflow/surface-2/verification/W08-browser-active-descendant.md`.
- `END_TO_END Web / PARTIAL W08 responsive text scale` — production Studio
  persists typed `text_scale_16_16`, routes `Ctrl+Shift+T` through its reducer
  and rebuilds canonical layout/text/DisplayList/frame output. A real Chromium
  `320×640` DPR-1 journey observes a newer present, changed pixels and changed
  editor bounds in the engine-owned accessibility mirror. The RED run also
  caught stale cached dimensions being copied over a real browser resize
  (`studio_web_step=-91`); scale sync now preserves current Host metrics.
  Resize, full 800×600 Chromium IME and all template gates pass. The later
  real-Hyprland checkpoint closes Linux 200%-text/320px; Orca remains open.
  `.workflow/surface-2/verification/W08-responsive-textscale-studio.md`.
- `END_TO_END W08 real Linux AT-SPI object slice` — the freestanding Host now
  returns the complete old-compatible `Cache.GetItems` signature and correctly
  aligned eight-byte empty-array body accepted by the real broker. A bounded
  exact test-owned libatspi application proxy reads the real root and Ukrainian
  button, verifies role/child/focused state, invokes Action and grabs Component
  focus without traversing unrelated desktop applications. The full 27-test
  Linux Host suite, including real Wayland and AT-SPI, passes in `47.699s`.
  Orca and the Linux 320×640/200% journey were the remaining gates at this
  checkpoint; the following real-Hyprland checkpoint closes the compact target.
  Evidence:
  `.workflow/surface-2/verification/W12-interactive-per-action-ack.md`.
- `END_TO_END target W08 Linux compact 200% / W10 shortcuts, clipboard and close` — an
  opt-in gate launches installed Hyprland 0.54.3 as a fresh real Wayland
  compositor and connects the unchanged release Studio through the production
  freestanding Host. Canonical TS2S v2 state starts at 100%, the focused real
  virtual-keyboard protocol opens/closes the palette and persists 200%, and an
  exact PID-bound AT-SPI query observes editor bounds `48,216 272×256`.
  `Ctrl+A/C` publishes the exact multiline editor through a real Wayland data
  source; external `wl-copy` Unicode `Зовнішній буфер 👋` returns through
  `Ctrl+A/V` and the production data-offer FD path. A real compositor close
  then exits Studio cleanly. The trace-free gate passed once in `18.113s` and
  three fresh-compositor runs in `54.815s`. The current niri exact-ID action
  channel remains a documented environment no-op, not a substitute. W08
  remains open for Orca; W10 remains open only for approved Web performance.
  Evidence:
  `.workflow/surface-2/verification/W08-W10-real-hyprland-compact-close.md` and
  `.workflow/surface-2/verification/W08-linux-compact-200-environment-blocker.md`.
- `INTEGRATION W05/W07/W11 deterministic Studio polish` — the real Chromium
  harness now fail-closes on an exact CDP-controlled `800×600` DPR-1 viewport
  and can capture the post-IME production frame without entering the app or
  renderer path. Morph structural surfaces use a typed zero-radius token,
  selected tabs use a quieter standard-contrast surface, graphite layers have
  explicit tonal separation, and Studio exposes clearer project and
  diagnostics hierarchy. Command palette state now creates a canonical Morph
  menu exposed by the browser accessibility mirror instead of merely changing
  button color. Full CPU renderer tests pass in
  `110.051s`; the Studio template host slice and exact-viewport Chromium IME
  path pass. This is a current Web screenshot slice, not the missing
  Linux/Web/headless approval matrix or human visual gate. Evidence:
  `.workflow/surface-2/verification/W05-W07-W11-deterministic-studio-polish.md`.

- `END_TO_END W06/W10 real Chromium IME slice` — production Studio is
  now built as the atomic `wasm32-web` output and runs through the
  compiler-owned loader in installed Chromium 148. The browser runner no longer
  treats `--dump-dom` as an async completion barrier: bounded CDP polling waits
  for the page's explicit exit/error marker. The helper is runner-only and owns
  no application state or rendering. A real CompositionEvent journey now
  advances presents, changes production canvas pixels and emits
  input-correlated MET2 at the fitted viewport. Damage rendering now validates
  the DisplayList once per frame/lane, bounds glyph traversal to the dirty
  span, and evaluates blurred shadows with the exact radius halo. Pixel-exact
  damage-shadow equivalence passes. The latest aligned-shadow/clip checkpoint
  produced two consecutive 800×600 runs at raster `14 ms` and
  input-to-present `33.8–35.1 ms`, improved from the original `23 ms` /
  `49.1 ms` sample but still above the `≤8 ms` / `≤20 ms`
  final gates. Full browser editor/accessibility/performance matrices remain
  open. Evidence:
  `.workflow/surface-2/verification/W06-W10-real-chromium-studio.md`.

- `INTEGRATION W05/W12 named release-WASM profile` — clean timing and 100 μs
  CDP sampling are now separate Chromium scenarios over the same release
  artifact. Compiler-owned `BuildStats` maps exact final function indices back
  to Tetra names without embedding a name section or increasing package bytes.
  Two current clean runs measured `14 ms` raster and `33.8–35.1 ms`
  input-to-present. Exact aligned shadow-mask runs and known-aligned rounded
  clip coverage remove general per-pixel bounds/record checks while preserving
  fractional fallback. All 11 fills are opaque rounded, both shadows are
  aligned, and six tiles already form one coalesced damage rectangle. Final
  performance gates remain open. A constant radius-four blur specialization
  was explicitly rejected after byte-equivalence and real-target validation:
  two Chromium runs stayed at `15–16 ms` raster, so the generic kernel remains.

- `LOCAL W05 shadow scratch ownership` — source-alpha generation no longer
  clears the second caller-owned plane that the horizontal blur immediately
  overwrites. A RED ownership fixture failed before the two dead writes were
  removed; the full CPU renderer suite passes in `110.996s`. Two real Chromium
  correctness runs measured raster `16/20 ms`, so this is not promoted as a
  measured speedup and the `≤8 ms` gate remains open. Evidence:
  `.workflow/surface-2/verification/W05-shadow-scratch-plane-ownership.md`.

- `INTEGRATION W05 blurred-shadow opaque cover` — blurred shadow composite
  skips only the conservative interior span guaranteed to be overwritten by
  the immediately following matching opaque fill. A separated canonical
  reference proves exact BGRA equality; full CPU renderer tests pass in
  `115.873s`. Three real Chromium runs measured raster `14/15/14 ms`, so the
  best checkpoint remains `14 ms` and the `≤8 ms` gate remains open. Evidence:
  `.workflow/surface-2/verification/W05-blurred-shadow-opaque-cover.md`.

- `REJECTED W05 rounded-corner classifier` — an exact sqrt-bypass candidate
  passed an independent old-formula oracle and the full CPU renderer suite,
  but real Chromium measured `14/16/17 ms` and then `15/15/15 ms` after
  removing duplicate arithmetic. It did not beat the retained `14 ms`
  checkpoint, so all candidate production/test code was removed. Evidence:
  `.workflow/surface-2/verification/W05-rounded-corner-classifier-rejected.md`.

- `REJECTED W05 raster locality candidates` — four-column vertical blur
  batching passed exact shadow fixtures but real Chromium measured `15 ms`
  raster; moving opaque run selection out of the inner fill loop also passed
  exact fixtures but measured `15/15 ms`. Aligned square gradient/image
  coverage elision passed nine parity fixtures, but the flagship DisplayList
  contains neither command and stayed at `16/14 ms`. A bounded Newton start
  matched the canonical corner domain exactly but stayed at `14/15 ms` with
  `shape_coverage` still leading. Whole-damage shadow elision passed its exact
  scratch/parity fixture, but the real six-tile Studio span was not contained
  by the safe opaque cover and measured `18/16 ms`. Exact command-delta damage
  and border/shadow perimeter marking passed local fixtures, but the real
  keyboard journey retained exactly `57/57/75/90` tiles because canonical
  focus changes the opaque fill itself. None beats the retained `14 ms`, so
  all six candidates and their tests/APIs were removed. A worker audit also
  confirmed that current lanes share shadow/layer scratch and cannot be safely
  threaded without a new approved static ownership/worker-entry ABI. Evidence:
  `.workflow/surface-2/verification/W05-raster-locality-candidates-rejected.md`.

- `BLOCKED DECISION W05 persistent native worker pool` — the existing
  four-lane renderer API is a sequential partition only: lanes share mutable
  clip, shadow/layer/affine scratch and cache state, while current actor workers
  cannot accept a shared disjoint render job. Concurrent lane calls would race;
  a Host-side C rasterizer or synthetic wake counter would violate the
  canonical/truthful path. The recommended direct design is a usage-scoped
  native pool calling one statically linked Tetra worker entry over immutable
  job views, disjoint pixel spans and preallocated lane-owned scratch/clip/cache.
  This changes compiler/link/runtime ABI and requires explicit user approval
  before implementation. Evidence:
  `.workflow/surface-2/verification/W05-persistent-worker-architecture-blocker.md`.

- `INTEGRATION W05 bounded shadow-mask cache / PARTIAL final performance` —
  the canonical CPU renderer now stores only complete blurred alpha masks in
  caller-owned bounded storage and reuses them across exact geometry matches;
  cache failure changes performance only. A cross-generation edge-damage RED
  proves byte-identical BGRA, a real Chromium keyboard journey reports two
  entries and cumulative hits `1→2→3→6`, and the full CPU renderer suite passes
  in `121.100s`. Studio adds 1 MiB bounded cache storage, retains warm MET2
  `0/0`, and its 542-function frame closure still has zero heap sites. Large
  focus/palette damage remains far above the final `≤8 ms` gate.
  Evidence: `.workflow/surface-2/verification/W05-bounded-shadow-mask-cache.md`.

- `INTEGRATION W05 packed opaque-run batching / PARTIAL final performance` —
  aligned opaque BGRA32 rectangle and rounded-interior runs now write four
  caller-owned words per loop with an exact scalar tail and pre-mutation bounds
  validation. Real release Chromium cold raster improved from `225ms` to
  `176/179ms`; warm raster measured `13/12ms` versus `15ms`. The full CPU
  renderer suite passes in `126.170s`. A cache-store hypothesis did not change
  cold time, and an exact visible-shadow-ring candidate measured worse at
  `184/189ms`; both were removed completely. Cold `≤150ms`, warm
  build+raster `≤8ms`, input-to-present `≤20ms` and native persistent workers
  remain open. Evidence:
  `.workflow/surface-2/verification/W05-packed-opaque-run-batching.md`.

- `INTEGRATION W03/W06 signal-resilient native idle wait` — generated Studio's
  direct infinite Host wait now survives raw `poll(2)` interruption and later
  delivers a real socket HUP as canonical disconnect event; finite waits retain
  their original monotonic deadline across EINTR. The pinned
  freestanding Host object, full native package, real Wayland lifecycle and
  Studio template contract pass. The previous 101-sample root-PID report is
  historical after the sampler moved to mandatory process-group accounting.
  A fresh packaged dirty-commit diagnostic records 41 samples with one process,
  stable `10,473,472 B` aggregate RSS, `13,283,328 B` canonical peak and zero
  CPU tick delta. Clean pinned repetition, compositor close and persistent
  renderer-worker wakeup evidence remain open. Evidence:
  `.workflow/surface-2/verification/W03-W06-linux-blocking-wait-eintr.md`.

- `END_TO_END W10 real focused Wayland interaction` — the
  active niri session still reports `focused-window: null` and its exact-ID
  focus/close actions remain inert, most recently for window `580`. The direct
  target launches a fresh real Hyprland compositor, focuses the exact Studio
  PID/address, drives palette/text-scale/copy/paste through the external
  `virtual-keyboard-unstable-v1` and Wayland data-device protocols, verifies
  exact PID-bound AT-SPI state, and sends `xdg_toplevel.close`; release Studio
  exits cleanly across three runs. No synthetic close, Host action channel,
  cached `wtype` or in-process event injection is used. W10 remains open for
  Web performance. Evidence:
  `.workflow/surface-2/verification/W08-W10-real-hyprland-compact-close.md` and
  `.workflow/surface-2/verification/W10-niri-compositor-close-environment-blocker.md`.

- `LOCAL W09 generation-bound GPU resource prerequisite` — Host ABI v2 now
  serializes and validates typed glyph/image/path metadata and active payload
  prefixes with exact generation identity. Canonical Tetra validation and the
  executable browser Host both fail closed on malformed ranges/generations;
  affected Host and full wasm32 backend suites pass. Production CPU presenter
  integration, real WebGPU/Vulkan execution and pixel equivalence remain open,
  so W09 is not promoted. Evidence:
  `.workflow/surface-2/verification/W09-generation-bound-resource-section.md`.

- `END_TO_END packet / PARTIAL W09 backend` — production CPU presenter,
  headless Host and browser Host now require and carry the same typed resource
  section. Bounded Studio storage serializes exact active glyph/image/path
  payloads without per-frame allocation; real Chromium Studio passes with 19
  glyph commands and raster `15 ms`. CPU remains the active fallback, so real
  WebGPU/Vulkan execution and equivalence remain open. Evidence:
  `.workflow/surface-2/verification/W09-production-resource-packet.md`.

- `INTEGRATION W09 lazy WebGPU lifecycle` — browser Host leaves static frames
  entirely CPU-only, probes one low-power adapter/device only after three
  expensive canonical opacity-layer frames, and returns to CPU without retry
  storms after device loss. Production cooperative and real Chromium static
  Studio remain green. Lifecycle loss is deterministically tested against a
  controlled WebGPU API, so real adapter/shader/presentation/equivalence gates
  remain open. Evidence:
  `.workflow/surface-2/verification/W09-lazy-webgpu-device-lifecycle.md`.

- `INTEGRATION W09 real-browser capability boundary` — production Chromium
  execution no longer passes `--disable-gpu`; focused runner tests and the
  packaged Studio IME journey pass. A localhost secure-context probe exposes
  `navigator.gpu` but no usable adapter/device on this runner, so shaders,
  GPU presentation, equivalence and Vulkan remain explicitly open. Evidence:
  `.workflow/surface-2/verification/W09-real-browser-gpu-capability-boundary.md`.

- `REAL TARGET CAPABILITY / PARTIAL W09 Vulkan backend` — the same Linux
  environment exposes Vulkan 1.4.341, NVIDIA driver 595.71.05 and an RTX 5050
  physical device. A real ten-frame `VK_KHR_wayland_surface` presentation via
  `vkcube --wsi wayland` completes successfully. Therefore W09 is not blocked
  by local Vulkan device/presentation availability; Surface still has no Vulkan
  object, shaders or DisplayList execution, so this is capability evidence only.
  Evidence: `.workflow/surface-2/verification/W09-real-vulkan-capability.md`.

- `LOCAL IMPLEMENTATION W09 compiler-owned Vulkan loader slice` — a trusted
  linux-x64 object now exports typed ABI/probe symbols and carries exactly one
  versioned dynamic import, `libvulkan.so.1:vkEnumerateInstanceVersion`. Its
  Tetra-linked ELF executes the real loader and returns a nonzero API version
  through caller-owned storage. The library is an ELF dependency, but no Vulkan
  API call, instance or device initialization occurs before explicit probe.
  Public delivery wiring, shaders and DisplayList execution remain open.
  Evidence: `.workflow/surface-2/verification/W09-compiler-owned-vulkan-loader.md`.

- `END_TO_END LOADER / PARTIAL W09 renderer` — public
  `core.surface_v2_vulkan_abi_version/probe` now traverses source, semantics,
  lowering, usage planning, compiler-owned object selection, linker and real
  Linux ELF execution. The probe exits `42`; a non-Vulkan app contains no
  Vulkan SONAME, so selection is usage-scoped. Instance/device, shaders,
  swapchain integration and DisplayList pixels remain open. Evidence:
  `.workflow/surface-2/verification/W09-vulkan-public-wiring.md`.

- `END_TO_END DEVICE / PARTIAL W09 renderer` — the trusted runtime now owns one
  bounded Vulkan instance, physical device, graphics queue family, logical
  device and queue behind a generation handle. Real Tetra execution creates the
  RTX 5050 device, rejects duplicate create, waits idle, destroys it and rejects
  stale destroy. Caller memory receives metadata only, never Vulkan pointers.
  No shader, command buffer, surface/swapchain or DisplayList pixels exist yet.
  Evidence: `.workflow/surface-2/verification/W09-vulkan-device-lifecycle.md`.

- `END_TO_END COMMAND / PARTIAL W09 renderer` — device creation now also owns a
  bounded command pool and primary command buffer. Public Tetra execution
  records begin/end, submits to the real graphics queue, waits idle and resets
  the buffer; submit after teardown is rejected. Teardown frees the command
  buffer/pool before device/instance. No shader or render target exists yet.
  Evidence: `.workflow/surface-2/verification/W09-vulkan-command-lifecycle.md`.

- `END_TO_END SHADER MODULE / PARTIAL W09 renderer` — pinned GLSL compute
  source is deterministically compiled to SPIR-V during trusted-object
  generation; source, SPIR-V and final object identities are recorded. Public
  Tetra E2E creates and destroys the real driver shader module and rejects use
  after device teardown. Pipeline, descriptors, dispatch and readback remain
  open. Evidence: `.workflow/surface-2/verification/W09-vulkan-shader-module.md`.

- `END_TO_END GPU WRITE/READBACK / PARTIAL W09 DisplayList` — public Tetra now
  creates a storage buffer, host-visible coherent memory, descriptor layout/set,
  pipeline layout and real compute pipeline; it dispatches the pinned shader,
  waits, verifies GPU-written `0x78563412`, returns it through caller-owned
  storage, resets commands and frees every transient object. The minimal Vulkan
  ABI header is hash-bound with source/SPIR-V/object. This is a real headless GPU
  data path, but not yet canonical DisplayList rendering or pixels. Evidence:
  `.workflow/surface-2/verification/W09-vulkan-compute-readback.md`.

- `END_TO_END 2D BGRA PRIMITIVE / PARTIAL W09 DisplayList` — the public
  usage-scoped runtime now dispatches `8×8` compute workgroups over a bounded
  caller-owned BGRA surface. A real `4×3` RTX run preserves ten clean pixels,
  changes exactly the two pixels in a clipped rect, rejects undersized/invalid
  targets before mutation and rejects use after device teardown. Source,
  shader, minimal header, SPIR-V and object remain reproducibly hash-bound.
  This is real GPU pixel execution, but it is not yet canonical DisplayList
  traversal, persistent target reuse, presentation or CPU/GPU visual parity.
  Evidence: `.workflow/surface-2/verification/W09-vulkan-bgra-fill.md`.

- `END_TO_END CANONICAL OPAQUE-FILL PARITY / PARTIAL W09 backend` —
  `surface_gpu` now preflights a committed canonical DisplayList, rejects every
  unsupported opcode/unaligned or translucent fill before mutation, batches up
  to 256 ordered fill commands into one GPU dispatch and preserves paint order.
  A real two-command overlapping fixture renders byte-for-byte equal packed
  BGRA words on CPU and RTX Vulkan. The RED run also exposed an x64 linker bug:
  trusted-object data bases were concatenated at 8-byte offsets while clang
  emitted aligned `movaps`; every object data base is now 16-byte aligned with
  an exact relocation regression. Persistent GPU objects and the rest of the
  DisplayList/equivalence matrix remain open. Evidence:
  `.workflow/surface-2/verification/W09-vulkan-displaylist-opaque-fill.md`.

- `END_TO_END PERSISTENT PIPELINE / PARTIAL W09 resources` — Vulkan device
  generation now owns one descriptor-set layout, pipeline layout and compute
  pipeline. Shader lifetime ends after pipeline creation; two canonical frames
  reuse the same pipeline. Read-only stats prove `pipeline_creates=1` and
  `dispatches=0→1→2`, reject undersized output and reject stale device state.
  Teardown waits idle then destroys pipeline/layouts before device release. The
  RED compile also exposed a proof mismatch after an inout native slice call:
  PLIR discarded allocation length although the fixed pointer+length ABI cannot
  rebind the caller descriptor. PLIR now invalidates content/alias facts while
  retaining allocation length, with a focused regression and full proof suites.
  Per-size buffer/memory/descriptor-set reuse remains open. Evidence:
  `.workflow/surface-2/verification/W09-vulkan-persistent-pipeline.md`.

- `END_TO_END BOUNDED PERSISTENT TARGET / PARTIAL W09 effects` — device
  generation now owns one mapped host-coherent storage buffer, memory and
  descriptor pool/set for canonical frames. Same/smaller frames reuse capacity;
  growth waits idle, releases the prior target and binds one replacement under
  the existing 64 MiB hard bound. Real stats prove `target_creates=1`,
  `target_reuses=0→1`, capacity `168` for two `4×4` frames, then exactly one
  growth to create count `2`, capacity `360` for `8×8`; the pipeline stays at
  one. Both sizes remain byte-exact with CPU. Device teardown releases target
  before pipeline/device. Remaining primitives and presentation remain open.
  Evidence: `.workflow/surface-2/verification/W09-vulkan-persistent-target.md`.

- `END_TO_END RECT CLIP PARITY / PARTIAL W09 effects` — GPU batch records are
  now typed ten-word commands. Shader invocations apply ordered cumulative
  `clip_rect` intersections before opaque fills; complete-list preflight rejects
  `clip_rrect`, non-translation affine and AA effects before pixel mutation.
  A canonical clip-then-full-fill fixture matches CPU word-for-word on the same
  persistent target. Stats advance to dispatch `4`, target reuse `2`, capacity
  remains `360`. One run crashed inside the system implicit
  `libVkLayer_MESA_device_select` during physical-device enumeration; the next
  eight identical real runs passed, including a five-run sequence. This remains
  a driver/environment reliability risk and does not promote W09. Evidence:
  `.workflow/surface-2/verification/W09-vulkan-rect-clip.md`.

- `END_TO_END SCOPED RECT CLIP PARITY / PARTIAL W09 effects` — the canonical
  Vulkan subset now preserves bounded DisplayList `save/restore` clip scopes.
  A `save → clip_rect → fill → restore → fill` committed list matches the CPU
  renderer for every packed BGRA word. The ninth nested scope returns
  unsupported before caller pixels, target reuse, or dispatch counters change;
  unbalanced committed lists remain rejected by DisplayList validation. Real
  stats reach pipeline `1`, dispatch `5`, target create/reuse `2/3`, capacity
  `360`. Five consecutive parity runs pass; one earlier isolated Mesa
  enumeration crash remains the documented non-promotion driver risk. Evidence:
  `.workflow/surface-2/verification/W09-vulkan-scoped-rect-clip.md`.

- `END_TO_END ALIGNED TRANSLATION PARITY / PARTIAL W09 affine` — identity
  DisplayList transforms with pixel-aligned 26.6 translation now compose in
  paint order and participate in the same bounded `save/restore` stack as rect
  clips. A translated clip/fill followed by scoped restore matches CPU for all
  16 packed BGRA words. Real stats reach pipeline `1`, dispatch `6`, target
  create/reuse `2/4`, capacity `360`. A committed 2× scale list is rejected
  before pixels, target reuse or dispatch change, so this subset cannot be
  mistaken for general affine support. Evidence:
  `.workflow/surface-2/verification/W09-vulkan-aligned-translation.md`.

- `END_TO_END ALIGNED RRECT AA FILL / PARTIAL W09 rounded effects` — batch
  records now preserve four per-corner radii. The pinned compute shader mirrors
  CPU fixed-point center sampling, overflow-bounded integer square root,
  coverage rounding and source-over channel rounding for opaque aligned
  `fill_rrect`. A 4×4 radius-one fixture exercises partial corner alpha and
  matches all CPU BGRA bytes exactly. Stats reach pipeline `1`, dispatch `7`,
  target create/reuse `2/5`, capacity `360`. `clip_rrect`, non-opaque paint and
  non-aligned geometry still fail closed. Evidence:
  `.workflow/surface-2/verification/W09-vulkan-aligned-rrect-fill.md`.

- `END_TO_END ALIGNED RRECT AA CLIP / PARTIAL W09 clips` — batch opcode `7`
  preserves four aligned clip radii. Each shader invocation accumulates clip
  coverage in command order using CPU's exact `(old*shape+127)/255`; bounded
  `save/restore` snapshots coverage together with bounds and translation.
  Subsequent rect/rrect fills use the accumulated coverage through the same
  source-over rounding. A radius-one `clip_rrect → fill_rect` fixture matches
  all CPU BGRA bytes. Stats reach pipeline `1`, dispatch `8`, target
  create/reuse `2/6`, capacity `360`; subpixel-radius clips remain fail-closed.
  Evidence: `.workflow/surface-2/verification/W09-vulkan-aligned-rrect-clip.md`.

- `END_TO_END LINEAR-LIGHT HORIZONTAL GRADIENT / PARTIAL W09 gradients` —
  compact opcode `8` preserves aligned geometry, horizontal endpoints and two
  opaque RGBA stops while requiring canonical stops `0/65536`, repeat mode `1`
  and zero radii. The pinned shader mirrors CPU's 33-anchor sRGB↔linear LUT,
  fixed-point ratio/multiply and channel rounding. Four real samples across a
  4×1 gradient match every CPU BGRA byte. Stats reach pipeline `1`, dispatch
  `9`, target create/reuse `2/7`, capacity `360`; diagonal, rounded, non-opaque
  and custom-stop gradients remain fail-closed. A later final check hit the
  known Mesa enumeration `exit=-1`; three immediate full GPU repeats passed.
  This remains a promotion risk. Evidence:
  `.workflow/surface-2/verification/W09-vulkan-linear-gradient.md`.

- `END_TO_END ALIGNED RRECT BORDER AA / PARTIAL W09 effects` — opcode `9`
  preserves aligned border width, opaque color and four radii. Shader coverage
  is the exact CPU `max(0, outer-inner)` using the already proven integer-sqrt
  rounded coverage, then canonical clip multiplication and source-over
  rounding. A radius-one, one-pixel border fixture matches all CPU BGRA bytes.
  Stats reach pipeline `1`, dispatch `10`, target create/reuse `2/8`, capacity
  `360`. Path AA was not substituted: it remains gated on adding the canonical
  generation-bound `FrameResources/PathBlob` section to the GPU packet.
  Evidence: `.workflow/surface-2/verification/W09-vulkan-rrect-border.md`.

- `INTEGRATION GENERATION-BOUND PATH RESOURCE PACKET / PARTIAL W09 path AA` —
  `pack_path_resources_vulkan` performs a full preflight over path commands,
  resolves exact content hash/generation through canonical `FrameResources`,
  validates PathBlob structure and bounded capacity, then copies canonical words
  into a caller-owned packet. A 22-word triangle blob round-trips exactly;
  stale generation returns `status_state` without changing output. The
  persistent buffer is allocated once during initialization and ownership is
  returned locally before packing; the compiler still cannot prove a pure
  stack inout call for this complex writer. Native shader consumption and path
  AA remain next. Evidence:
  `.workflow/surface-2/verification/W09-vulkan-path-resource-packet.md`.

- `END_TO_END LINE-PATH AA / PARTIAL W09 paths` — generation-bound canonical
  PathBlob words now travel after fixed Vulkan command records and remain
  leased until readback. Native preflight validates packet bounds and the
  line-only Move/Line/Close grammar before dispatch; opcode `10` maps the blob
  through its view box and applies the CPU-identical 4×4 winding coverage,
  clip multiplication and source-over rounding. The exact 2×2 triangle matches
  every CPU BGRA word across five consecutive real Vulkan runs. A newly exposed
  local-PC-relative jump-table relocation defect was removed from this trusted
  bundle by deterministic `-fno-jump-tables`; the pre-fix ELF jumped into the
  middle of an instruction at `0x48539e`. This checkpoint covered only line
  paths; curves are closed by the following checkpoint, while stroke and
  clip-path remain fail-closed. Evidence:
  `.workflow/surface-2/verification/W09-vulkan-line-path-aa.md`.

- `END_TO_END CURVE FILL AA / PARTIAL W09 paths` — opcode `10` now consumes
  the complete CPU-supported fill grammar: Move, Line, Quadratic, Cubic and
  Close. Native preflight accepts exact 2/4/6/0 argument records only; shader
  quadratic and cubic curves use the same 16-step fixed-point de Casteljau
  flattening and winding accumulation as CPU. Separate generation/hash fixtures
  for a quadratic arch and cubic arch match every 2×2 CPU BGRA word across five
  consecutive real Vulkan runs. Arc remains fail-closed in both fill cores;
  path stroke and clip are still open. Evidence:
  `.workflow/surface-2/verification/W09-vulkan-curve-path-aa.md`.

- `END_TO_END CURVE STROKE AA / PARTIAL W09 paths` — opcode `11` preserves
  raw 26.6 stroke width, generation-bound PathBlob offsets and half-width visual
  outsets. Shader segment projection/distance scaling, quadratic/cubic
  flattening and 4×4 samples mirror CPU exactly; a one-pixel cubic stroke
  matches every 2×2 BGRA word across five real NVIDIA Vulkan runs. Two initial
  runs crashed before device creation inside the system implicit
  `libVkLayer_MESA_device_select`; the system manifest's explicit
  `NODEVICE_SELECT=1` disable path produced stable direct-ICD evidence. That
  environment defect remains a promotion risk. Clip-path remains open.
  Evidence: `.workflow/surface-2/verification/W09-vulkan-path-stroke-aa.md`.

- `END_TO_END SCOPED CLIP-PATH AA / PARTIAL W09 resources` — opcode `12`
  multiplies canonical fill-path coverage into the ordered clip mask and narrows
  conservative bounds. The wrapper now separates DisplayList command count
  from packet path count: save/restore carry zero resource words, exact path
  command indices remain bound, depth is capped at eight and unbalanced scopes
  fail before dispatch. Both `clip_path → fill_path` and
  `save → clip → fill → restore → fill` match CPU exactly across five direct
  NVIDIA Vulkan runs. General resources/backends remain open. Evidence:
  `.workflow/surface-2/verification/W09-vulkan-scoped-clip-path-aa.md`.

- `END_TO_END GENERATION-BOUND IMAGE / PARTIAL W09 resources` — generic
  `render_resource_display_list_vulkan` extends the existing resource packet
  with exact generation/full-hash, tight BGRA8 metadata and bounded pixel
  words. Opcode `13` uses canonical center-nearest sampling and premultiplied
  source-over; a 2×2 fixture including half-alpha over a non-zero destination
  matches CPU packed words across five real NVIDIA ICD runs. Native validation
  widens byte-length multiplication before comparison. The historical 64 KiB
  multi-ICD stack failure is closed by the following 128 KiB checkpoint.
  Mixed resources, layers/effects/affine, swapchain, WebGPU and full equivalence
  remain. Evidence:
  `.workflow/surface-2/verification/W09-vulkan-generation-bound-image.md`.

- `END_TO_END TRUSTED-NATIVE STACK / PARTIAL W09 backend` — production and
  embedded/self-host actor runtimes now reserve page-aligned 128 KiB stacks,
  exceeding the observed ~72 KiB multi-ICD Vulkan loader frame. mmap/unmap,
  context offsets, retained-stack telemetry and all SysV/Win64/i386 mirrors are
  synchronized. Five default multi-ICD image parity runs now pass with no
  `VK_DRIVER_FILES`, layer-disable or stack-limit overrides; full compiler
  regression is green. Retained-stack count stays eight, so maximum virtual
  retained reservation becomes 1 MiB. Real RSS/soak must be remeasured in W12;
  this is not a memory-budget promotion. Evidence:
  `.workflow/surface-2/verification/W09-trusted-native-actor-stack.md`.

- `END_TO_END GENERATION-BOUND GLYPH MASK / PARTIAL W09 text` — generic Vulkan
  resources now carry an exact font/glyph/size/generation lease, tight A8 mask,
  bearings and bounded byte range through opcode `14` in the same packet as
  other resources. Canonical RGBA `(80,60,40,128)` over A8 `255/128/64/0` and
  a non-zero destination matches CPU packed BGRA exactly across five default
  multi-ICD runs. A stale lease returns `status_state` before packet/pixel
  mutation. This initial checkpoint covered one pixel-aligned glyph per
  command; the following shaped-run checkpoint closes multi-glyph expansion.
  Transforms and mixed resource lists remain fail-closed. Evidence:
  `.workflow/surface-2/verification/W09-vulkan-generation-bound-glyph-mask.md`.

- `END_TO_END SHAPED MULTI-GLYPH RUN / PARTIAL W09 text` — one canonical
  DisplayList glyph run now expands to bounded ordered opcode-14 raster
  commands while retaining source-command identity. Pen X/Y advances,
  per-glyph offsets, bearings and distinct generation-bound masks are applied
  before one dispatch. A two-glyph run plus overlapping differently colored
  half-alpha run makes paint order observable and matches every CPU BGRA word
  across five default multi-ICD runs. Mixed resource types and scaled/affine
  glyph placement remain fail-closed. Evidence:
  `.workflow/surface-2/verification/W09-vulkan-shaped-multi-glyph-run.md`.

- `END_TO_END MIXED IMAGE+GLYPH RESOURCES / PARTIAL W09 packet` — one typed
  packet now interleaves full-hash images and expanded shaped glyph masks in
  original DisplayList order, using the same bounded storage section and one
  dispatch. Generation 99 proves image→partial-alpha glyph overlay; generation
  100 reverses glyph→opaque image and matches CPU, so resource types are not
  regrouped. Homogeneous image/glyph regressions remain green. PathBlob and
  non-resource scopes are the next mixed-builder extension. Evidence:
  `.workflow/surface-2/verification/W09-vulkan-mixed-image-glyph-resources.md`.

- `END_TO_END MIXED PATH/STATE RESOURCE STREAM / PARTIAL W09 packet` — the
  same typed packet now preserves `save → clip_rect → image → aligned
  translation → PathBlob fill → shaped glyph → restore` source order in one
  Vulkan dispatch. Path records retain exact command identity and canonical
  blob words; bounded grammar, scope balance, clip/translation geometry, fill
  rule and opaque paint are validated before mutation. The overlapping
  anti-aliased fixture matches all CPU packed BGRA words across five default
  multi-ICD runs, and the affected GPU/Vulkan suite passes. Rounded/path clips,
  scaled/general affine resources, layers/effects, swapchain, WebGPU and full
  equivalence remain open. Evidence:
  `.workflow/surface-2/verification/W09-vulkan-mixed-path-resources.md`.

- `END_TO_END MIXED ROUNDED/PATH CLIPS / PARTIAL W09 packet` — the ordered
  resource stream now nests aligned `clip_rrect` and generation-bound
  `clip_path` around image, translated PathBlob fill and shaped glyph commands
  before balanced restore. Both clips reuse already proven Vulkan opcodes and
  canonical records; no backend scene or framebuffer substitute was added.
  The final fixture matches every CPU BGRA word across five default multi-ICD
  runs and the affected GPU/Vulkan suite passes. Scaled/general affine resource
  placement, layers/effects, swapchain, WebGPU and full equivalence remain
  open. Evidence:
  `.workflow/surface-2/verification/W09-vulkan-mixed-clips.md`.

- `END_TO_END CANONICAL GROUP OPACITY / PARTIAL W09 effects` — bounded
  `push_opacity/pop_layer` now encloses translated PathBlob/glyph work in the
  same production Vulkan stream. A four-entry per-invocation stack retains the
  parent pixel plus clip/translation/AA state; pop restores parent state before
  CPU-identical premultiplied composition. The RED→diagnostic→GREEN sequence
  isolated and fixed a one-alpha AA boundary mismatch rather than accepting a
  tolerance. Five default multi-ICD runs, affected GPU/Vulkan tests, native
  tests and deterministic trusted-object regeneration pass. Nested-opacity
  coverage, affine layers, shadows/filters, swapchain, WebGPU and full
  equivalence remain open. Evidence:
  `.workflow/surface-2/verification/W09-vulkan-group-opacity.md`.

- `END_TO_END NESTED GROUP OPACITY / PARTIAL W09 effects` — Tetra preflight,
  trusted native validation and shader local state now share one fixed limit of
  eight nested opacity groups. Five half-opacity groups around translated,
  PathBlob-clipped fill/glyph content match CPU exactly across five real runs;
  a ninth group returns `status_budget` without mutating packet or pixel
  sentinels. Affected/native tests and deterministic regeneration pass. Affine
  layers, shadows/filters, general affine resources, swapchain, WebGPU and full
  equivalence remain open. Evidence:
  `.workflow/surface-2/verification/W09-vulkan-nested-opacity.md`.

- `END_TO_END ZERO-BLUR ROUNDED SHADOW / PARTIAL W09 effects` — the ordered
  mixed Vulkan stream now executes canonical pixel-aligned, common-radius
  rounded shadows with exact color/opacity/offset/spread and blur zero. A
  one-channel diagnostic exposed double rounding (`CPU 41`, `GPU 42`); the
  shader now combines opacity and AA coverage in the same order as CPU rather
  than accepting tolerance. Five real runs, affected/native tests and
  deterministic object generation pass. At this checkpoint blur `64` failed
  before packet/pixel mutation; the bounded blurred-shadow checkpoint below
  supersedes that limitation without introducing a silent downgrade.
  Non-uniform shadows, affine layers/resources, filters, swapchain, WebGPU and
  full equivalence remain open. Evidence:
  `.workflow/surface-2/verification/W09-vulkan-zero-blur-shadow.md`.

- `END_TO_END BOUNDED BLURRED ROUNDED SHADOW / PARTIAL W09 effects` — the
  same canonical opcode now executes CPU-identical separable box blur for
  common-radius aligned shadows from zero through eight pixels. The shader
  preserves CPU work bounds and both horizontal/vertical rounding stages;
  fractional `65/64 px` therefore matches CPU's ceil-to-two behavior exactly.
  A direct malformed native packet with radius nine is rejected before pixel
  mutation, while the public radius-nine scene returns unsupported without
  packet/pixel mutation and can fall back to CPU without changing appearance.
  Focused count-five, affected GPU/Vulkan, native-object and deterministic
  regeneration checks pass. At this checkpoint non-uniform shadows remained;
  the four-corner checkpoint below supersedes that gap. Larger shadows, affine
  layers, filters, swapchain, WebGPU and full equivalence remain open. Evidence:
  `.workflow/surface-2/verification/W09-vulkan-bounded-blurred-shadow.md`.

- `END_TO_END FOUR-CORNER BLURRED SHADOW / PARTIAL W09 effects` — internal
  opcode 17 now carries four independently bounded radii while retaining the
  same canonical DisplayList payload and exact two-pass blur. The integrated
  fractional-blur generation uses `TL=0, TR=1, BR=0, BL=1 px` and matches all
  CPU BGRA words. Seven-bit-per-corner packing is independently bounded by the
  native validator; a packet with bit 28 set is rejected before dispatch and
  pixel mutation. Focused count-five, affected GPU/Vulkan, native object and
  deterministic regeneration checks pass. General affine layers/resources,
  filters, swapchain, WebGPU and full equivalence remain open. Evidence:
  `.workflow/surface-2/verification/W09-vulkan-four-corner-blurred-shadow.md`.

- `END_TO_END SCOPED INTEGER-SCALED RESOURCES / PARTIAL W09 affine` — scoped
  diagonal transforms now carry bounded `1×…8×` scales through Tetra packing,
  independent native validation and shader save/restore state. A production
  `2×` generation scales image, PathBlob clip/fill and glyph sampling together
  and remains byte-exact with CPU. A direct scale-nine packet fails before
  dispatch/pixel mutation. The affected suite exposed a translation-only
  packer still writing zero scale fields; the exact regression failed at
  `exit=37`, was corrected to emit identity scales and now passes. General
  off-axis affine layers, filters, swapchain, WebGPU and full equivalence remain
  open. Evidence:
  `.workflow/surface-2/verification/W09-vulkan-scoped-integer-scale.md`.

- `END_TO_END SCOPED 90° OFF-AXIS IMAGE / PARTIAL W09 affine` — internal
  opcode 18 carries a bounded right-angle matrix and translation while the
  canonical DisplayList remains unchanged. A generation-bound 2×2 BGRA image
  rendered through CPU's offscreen affine layer and Vulkan inverse sampling
  matches every pixel after a scoped clockwise 90° rotation. Invalid matrix
  packets fail native validation without pixel mutation. Debugging also fixed
  public backend routing: stateful image lists now use the canonical mixed
  packet instead of the pure-image fast path. Count-five, affected/native and
  deterministic regeneration checks pass. Arbitrary 4×4-AA rotation/shear,
  multi-command affine layers, filters, swapchain, WebGPU and full equivalence
  remain open. Evidence:
  `.workflow/surface-2/verification/W09-vulkan-off-axis-image.md`.

- `END_TO_END ARBITRARY AFFINE IMAGE AA / PARTIAL W09 layers` — opcode 18 now
  preserves the canonical raw 16.16 matrix instead of reducing it to two
  right-angle cases. Tetra and native preflight independently bound every
  coefficient, reject a zero determinant and retain no-mutation CPU fallback.
  The compute shader inverse-maps sixteen 4×4 subpixel samples per destination
  pixel with CPU-equivalent rounding; a generation-bound sheared BGRA image is
  byte-exact against the canonical CPU affine layer. Focused count-five,
  affected GPU/Vulkan, native validation and deterministic regeneration pass.
  Multi-command affine layers/resources, filters, swapchain, WebGPU and full
  equivalence remain open. Evidence:
  `.workflow/surface-2/verification/W09-vulkan-arbitrary-affine-image.md`.

- `END_TO_END AFFINE IMAGE+GLYPH OFFSCREEN COMPOSITION / PARTIAL W09 layers`
  — the Vulkan shader now owns sixteen bounded premultiplied sample-pixels for
  an active affine scope, paints generation-bound image and shaped glyph
  commands into them in canonical order, and composites their averaged result
  exactly once at restore. This replaces per-command averaging, which is not
  equivalent for overlapping alpha. Native validation independently requires
  balanced depth-eight save/restore, rejects an unclosed affine packet before
  dispatch/pixel mutation and restricts the current affine subset to
  image/glyph plus nested scopes. A sheared image+glyph scene is byte-exact with
  CPU across count-five and affected/native suites; regeneration is stable.
  Affine paths/clips/effects, filters, swapchain, WebGPU and full equivalence
  remain open. Evidence:
  `.workflow/surface-2/verification/W09-vulkan-affine-image-glyph-layer.md`.

- `END_TO_END AFFINE PATHBLOB FILL+CLIP / PARTIAL W09 layers` — generation-
  bound PathBlob fill now rasterizes analytical source-layer coverage into each
  affine sample before ordered glyph composition. Owner-scope clip_path owns a
  separate coverage value for all sixteen samples, so image, fill and glyph
  paint are clipped in source space and resolved only once at restore. Tetra
  and native validation allow clip only at the transform-owning scope; nested
  affine clips fail closed instead of losing save/restore semantics. Real
  sheared `clip_path → image → fill_path → glyph` pixels are byte-exact with
  CPU across count-five and affected/native suites; regeneration is stable.
  Nested affine clips, stroke/primitives/effects, filters, swapchain, WebGPU and
  full equivalence remain open. Evidence:
  `.workflow/surface-2/verification/W09-vulkan-affine-pathblob-layer.md`.

- `END_TO_END AFFINE PATHBLOB STROKE / PARTIAL W09 layers` — stroke_path now
  shares the mixed generation-bound PathBlob packet, keeps its exact 26.6 width
  and evaluates analytical stroke coverage at every inverse-mapped source-
  layer pixel. Coverage multiplies owner-scope affine clip before ordered
  blending with image, fill and glyph samples. A real sheared
  `clip → image → fill → 1px stroke → glyph` frame is byte-exact with CPU;
  count-five, affected/native and deterministic regeneration pass. Affine
  primitives/effects, nested clip stacks, filters, swapchain, WebGPU and full
  equivalence remain open. Evidence:
  `.workflow/surface-2/verification/W09-vulkan-affine-path-stroke.md`.

- `END_TO_END AFFINE ROUNDED FILL / PARTIAL W09 layers` — canonical opaque
  `fill_rrect` now shares the sixteen-sample affine layer and resolves once at
  the owning restore. Private opcode `10` distinguishes its zero-resource
  rounded subtype from generation-bound PathBlob fill. The ordinary
  non-affine `image + fill_rrect` path remains supported and byte-exact with
  CPU; Tetra rejects a genuinely noncanonical rounded AA mode without mutating
  packet or pixels, while trusted native validation independently rejects the
  malformed private subtype. A dedicated bounded fixture avoids growing the
  twelve-generation mixed regression `main`; focused count-five, full affected
  GPU/Vulkan, native tests and deterministic regeneration pass. Affine
  gradients/borders/shadows, nested clip stacks, filters, swapchain, WebGPU and
  full equivalence remain open. Evidence:
  `.workflow/surface-2/verification/W09-vulkan-affine-rounded-fill.md`.

- `END_TO_END AFFINE GRADIENT+BORDER / PARTIAL W09 layers` — canonical opaque
  horizontal linear gradients and rounded borders now paint the same sixteen
  inverse-mapped source-layer samples as the established affine image/path/
  glyph/rounded-fill layer. Gradient interpolation retains the CPU renderer's
  linear-light lookup at the source pixel center; border coverage is the exact
  outer rounded coverage minus its independently rounded inset. The existing
  public DisplayList opcodes remain unchanged and private opcode `18` carries
  only the bounded transform. Dedicated sheared fixtures are byte-exact with
  CPU, the pre-existing non-affine gradient regression remains green, native
  validation passes and generated Vulkan source/object hashes are stable.
  Affine shadows, nested affine clip stacks, filters, swapchain, WebGPU and the
  full equivalence matrix remain open. Evidence:
  `.workflow/surface-2/verification/W09-vulkan-affine-gradient-border.md`.

- `END_TO_END AFFINE ZERO-BLUR SHADOW / PARTIAL W09 layers` — canonical
  rounded shadow opcode `17` now remains in the mixed packet while a balanced
  arbitrary-affine scope owns it. The shader evaluates four-corner source-
  layer shadow coverage for every inverse-mapped sample, applies canonical
  color alpha and opacity, multiplies the sample-local clip, and resolves once
  at restore. A selector defect that routed shadow-only stateful lists into the
  path-only renderer was isolated and fixed at the production API boundary.
  The dedicated sheared fixture passes five repetitions, the complete affected
  GPU/Vulkan slice and native validation; regeneration is stable. Affine blur,
  nested affine clip stacks, filters, swapchain, WebGPU and full equivalence
  remain open. Evidence:
  `.workflow/surface-2/verification/W09-vulkan-affine-shadow.md`.

- `CORRECTNESS FAIL-CLOSED AFFINE BLUR / PARTIAL W09` — a canonical sheared
  radius-2 shadow with offset, spread and asymmetric radii exposed real
  CPU/Vulkan pixel divergence after successful dispatch. Boundary probes
  localized it to affine offscreen resampling: identity blur is byte-exact,
  while the affine sample mask overestimates edge alpha. Two shader-side repair
  hypotheses did not restore parity, so the backend now returns `unsupported`
  before public packet/pixel mutation and trusted native independently rejects
  positive blur inside affine ownership. CPU fallback preserves the canonical
  effect. This is a safety closure, not blurred-affine completion; parity stays
  open. Evidence:
  `.workflow/surface-2/verification/W09-vulkan-affine-blur-fail-closed.md`.

- `END_TO_END NESTED AFFINE PATHBLOB CLIPS / PARTIAL W09` — the mixed Vulkan
  path now owns a bounded `8×16` sample-coverage stack. Each nested save inside
  affine ownership snapshots all sixteen parent coverages; nested clip_path
  multiplies its own source-space coverage, and restore reinstates the exact
  parent values before later paint. The production selector now routes
  transform+PathBlob lists to mixed rendering even without image/glyph
  resources. A generation-117 scene proves nested clip restoration by painting
  only after the nested restore; CPU/Vulkan pixels are byte-exact across five
  runs and affected/native suites. Nested rect/rrect clips, affine blur,
  filters, swapchain, WebGPU and full equivalence remain. Evidence:
  `.workflow/surface-2/verification/W09-vulkan-nested-affine-path-clip.md`.

- `END_TO_END NESTED AFFINE RECT/RRECT CLIPS / PARTIAL W09` — canonical
  `clip_rect` and independently rounded `clip_rrect` now multiply the same
  bounded sixteen-sample source-space coverage used by nested PathBlob clips.
  Save snapshots all sample coverages, nested restore reinstates the parent,
  and later PathBlob paint proves that parent coverage survives both clip
  kinds. Generations 118/119 are byte-exact against CPU on the real RTX path;
  five repetitions, the complete GPU/Vulkan slice, native validation and two
  deterministic object regenerations pass. Affine blur, larger shadows,
  filters, swapchain, WebGPU and full equivalence remain. Evidence:
  `.workflow/surface-2/verification/W09-vulkan-nested-affine-rrect-clip.md`.

- `INTEGRATION WEBGPU ALIGNED-CLIP/FILL SWAPCHAIN / PARTIAL W09` — the browser Host
  now retains validated DisplayList pointer/count metadata, lazily creates an
  engine-owned WebGPU swapchain only after the measured device threshold, and
  decodes balanced opacity, depth-eight save/restore, aligned clip_rect and
  canonical fill_rect into one bounded premultiplied vertex submission. An
  unbalanced stack fails closed to CPU and a following valid frame returns to
  GPU. A supported frame does not double-present through CPU; device loss
  restores the exact original canvas display and the next frame uses CPU.
  Controlled Chromium proves clipped vertices/submission/loss;
  real Chromium Studio remains unchanged on CPU, and the installed adapter's
  `requestDevice` remains unusable, so no real WebGPU pixels or parity are
  claimed. Evidence:
  `.workflow/surface-2/verification/W09-webgpu-aligned-fill-swapchain.md`.

- `END_TO_END VULKAN RADIUS-9 SHADOW / PARTIAL W09` — the bounded non-affine
  shadow path now accepts canonical blur radius 9. A centered rounded 2×2
  source over an 8×8 target exercises the complete clipped halo and remains
  byte-exact against CPU across five real RTX runs. Public blur `577` (ceil
  radius 10) returns unsupported without packet/pixel mutation; trusted native
  independently rejects packed radius 10. The shader algorithm did not change;
  only the proven boundary moved from 8 to 9. Larger radii remain CPU fallback.
  Evidence: `.workflow/surface-2/verification/W09-vulkan-radius-nine-shadow.md`.

- `END_TO_END VULKAN HOST LEASE / INTEGRATION lazy Studio / PARTIAL W09` — a
  trusted presenter now serializes one canonical FramePacket, acquires one
  persistent Wayland mapping and accepts exactly one renderer. Real Niri proves
  Vulkan fill present, invalid DisplayList acquire→cancel and reuse by a
  radius-10 canonical CPU fallback present. The integration exposed and fixed
  a dynamic-linker `DataFuncDisp32` bug where trusted Host jump tables used the
  static code virtual address in a dynamic ELF. wasm32 still rejects the
  Vulkan presenter's raw mapping IR. A target-neutral compiler-owned
  auto-presenter now adds explicit no-mutation Web stubs and narrowly scoped
  raw-mapping trust. Studio owns bounded policy/device/scratch, stays CPU and
  device-free for static frames, and allows one overflow-safe measured probe
  only after three animated frames miss the 8 ms budget. Linux/Web template,
  real Wayland presenter and real Web IME traces pass. A real animated Studio
  promotion and final equivalence remain open. Evidence:
  `.workflow/surface-2/verification/W09-vulkan-host-lease.md` and
  `.workflow/surface-2/verification/W09-lazy-studio-auto-presenter.md`.

- `END_TO_END LINUX/WEB STUDIO MOTION / PARTIAL W09 PROMOTION` — production
  command-palette motion now uses the real kernel monotonic clock on Linux and
  deterministic requestAnimationFrame re-entry on Web. Blocking Studio paces
  frames through Wayland callbacks; an explicit Host `busy=9` distinguishes
  reusable-buffer backpressure from invalid/disconnected `state=6`, preserves
  dirty work and retries without mutation or process exit. A real Niri AT-SPI
  `DoAction` completes while Studio stays alive. Web proves exact
  `0→67→135→203→255` samples, six zero-status application steps and a seventh
  final changed frame with non-empty damage. The native palette workload stayed
  CPU, so measured Vulkan promotion, ≥10% benefit and teardown proof remain
  open. Evidence:
  `.workflow/surface-2/verification/W08-W09-studio-motion-target-pacing.md`.

- `END_TO_END VULKAN RADIUS-10 SHADOW / PARTIAL W09` — canonical non-affine
  fixed-point blur `640` now renders a complete 8x8 halo byte-for-byte equal to
  CPU across five real RTX runs. Public `641` and trusted-native packed `3071`
  reject radius 11 before packet/pixel mutation. The updated boundary passes
  the full GPU/Vulkan slice and three real Niri/Wayland Host-lease journeys;
  two compiler-owned regenerations are identical. Radius >=11 remains CPU
  fallback at this historical checkpoint. The radius-16 separable checkpoint
  below supersedes that residual without weakening the radius-10 evidence.
  Evidence: `.workflow/surface-2/verification/W09-vulkan-radius-ten-shadow.md`.

- `END_TO_END VULKAN SEPARABLE RADIUS-16 SHADOW / PARTIAL W09 PROMOTION` — up
  to four non-affine radius-11..16 shadows use independent bounded horizontal
  mask planes, Vulkan storage barriers and ordered vertical blend, preserving
  CPU rounding byte-for-byte while reducing accepted kernel work from O(r^2)
  to O(r). At this historical radius-16 checkpoint, radius 17, a fifth large shadow, positive affine blur and cumulative
  mapped buffers above 16 MiB fail before mutation and route to canonical CPU.
  Exact
  count-five, full GPU/Vulkan, trusted linker/native, deterministic generation
  and real Niri radius-16 Vulkan→radius-17 CPU fallback passed; the later
  radius-64 truth audit below supersedes that old active bound. Measured Studio
  promotion remains open. Evidence:
  `.workflow/surface-2/verification/W09-vulkan-separable-radius-sixteen-shadow.md`.

- `END_TO_END VULKAN FOUR LARGE SHADOWS / PARTIAL W09` — a durable-truth audit
  found that canonical public/native bounds and the direct real-GPU fixture had
  advanced beyond the older one-shadow evidence. Four ordered radius-64
  shadows remain byte-exact against CPU for all 64 target pixels across five
  RTX runs; the fifth returns unsupported without packet/pixel mutation. Full
  GPU/Vulkan and trusted-native suites pass, and two generator runs retain
  object SHA `839efa31…`. The audit also repaired a stale affine-rounded-fill
  test so its now-supported non-affine list requires parity and its negative
  uses a genuinely unsupported AA mode. More than four shadows, affine blur
  and full WebGPU equivalence remain open. Evidence:
  `.workflow/surface-2/verification/W09-vulkan-four-large-shadows.md`.

- `END_TO_END VULKAN RADIUS-64 TRUTH AUDIT / PARTIAL W09` — source and
  real-target audit found the public packer, trusted native validator, direct
  RTX fixture and real Host lease already cover the canonical CPU maximum
  radius 64, while the closure matrix remained stale at 16. One and four
  ordered radius-64 shadows are byte-exact against CPU across five RTX runs;
  fixed blur 4161 and the fifth radius-64 shadow reject without mutation, and
  the presenter sends the five-shadow list through CPU. The isolated real
  Niri rerun presents radius 64, checks the exact 8252-byte persistent target,
  cancels an invalid lease and preserves one GPU dispatch. No production
  change or artificial RED is claimed. Evidence:
  `.workflow/surface-2/verification/W09-vulkan-radius-sixty-four-truth-audit.md`.

- `END_TO_END VULKAN BOUNDED SHADOW FALLBACK POLICY / PARTIAL W09` — the
  approved separable-shadow addendum explicitly defines excess large shadows
  and positive affine blur as bounded pre-mutation CPU fallbacks, not required
  unbounded Vulkan features. The existing presenter already renders five
  radius-64 shadows through CPU byte-exactly and the real Niri Host lease
  proves that fallback without another GPU dispatch. A new isolated compiled
  Tetra fixture now commits saved-shear positive blur, creates the real Vulkan
  device, observes `backend_cpu` and matches all 64 nonblank bytes against an
  independent CPU render; count-five and the direct public/native no-mutation
  boundary pass. No product/native/shader bound changed. W09 remains open only
  for real WebGPU pixels/full equivalence. Evidence:
  `.workflow/surface-2/verification/W09-vulkan-bounded-shadow-fallback-policy.md`.

- `END_TO_END REAL STUDIO MEASURED PROMOTION / PARTIAL W09 BACKEND` — the
  production palette opacity journey now passes real Niri plus PID-scoped
  AT-SPI actions, three animated CPU frames above 8 ms and exactly one
  byte-equivalent Vulkan probe. Native phase metrics identified uncached mapped
  readback (`87.519 ms`) as the bottleneck; cached-coherent memory preference
  reduced it to `0.431-0.477 ms`. Three consecutive runs measure `36-38 ms`
  Vulkan versus `83-86 ms` CPU, preserve exact damaged bytes, destroy the
  device on the first static frame and expose the subsequent truthful CPU
  renderer in Inspector. The 10% threshold and production workload were not
  weakened. The bounded shadow fallback checkpoint closes the Vulkan
  count/affine policy; W09 remains open for full WebGPU
  resources/pixels/equivalence.
  Evidence:
  `.workflow/surface-2/verification/W09-real-studio-measured-promotion.md`.

- `INTEGRATION WEBGPU ALIGNED ROUNDED FILL/BORDER/NESTED CLIPS / PARTIAL W09` — the lazy browser
  backend now decodes canonical device-pixel-aligned `fill_rrect` into bounded
  72-byte primitive vertices carrying original fixed-point bounds, four radii,
  a flat kind, an auxiliary word and a clip-table range. WGSL repeats the CPU integer-sqrt rounded-
  corner coverage; `border_rrect` uses exact aligned width and outer-minus-inner
  coverage. A bounded read-only table carries at most 1024 exact 32-byte
  bounds/radii records per frame and eight active `clip_rrect` records per
  primitive. Save/restore truncates the active range, shader coverage multiplies
  in command order with CPU rounding, and a ninth active clip fails closed
  before the next valid frame recovers. Empty ranges are canonical `(0,0)`;
  transient vertex/storage buffers are released on success and exception.
  Malformed kind/alignment/overflow/radius/width state fails before submission.
  Controlled Chromium count-five proves exact
  parameters, one draw, no CPU double-present and device-loss restoration; the
  full wasm32 backend and real packaged Studio pass. Later controlled slices
  admit the complete Studio packet, but the installed adapter is still
  unusable, so real WebGPU pixels/equivalence are not claimed. Evidence:
  `.workflow/surface-2/verification/W09-webgpu-rounded-fill.md`.

- `INTEGRATION WEBGPU ALIGNED TWO-STOP GRADIENT_RRECT / PARTIAL W09` — opcode
  `13` now decodes exact aligned shape/vector/radii, packed colors, ordered
  stops, spread mode and bounded opacity into at most 64 separate 48-byte
  storage records while preserving the 72-byte primitive vertex and bounded
  nested clip table. WGSL source mirrors the CPU fixed-16 projection and pinned
  33-anchor linear-light interpolation plus alpha/coverage rounding. Controlled
  Chromium count-five proves exact record bytes/bindings, rounded+clip
  integration, fractional-endpoint CPU fallback, next-frame recovery,
  three-buffer cleanup and no double-present; full wasm32 and packaged Studio
  pass. The controlled device does not compile WGSL, packaged Studio contains
  zero gradient commands, and the installed real adapter remains unusable, so
  real shader compilation/pixels/equivalence are not claimed. Evidence:
  `.workflow/surface-2/verification/W09-webgpu-gradient-rrect.md`.

- `INTEGRATION WEBGPU GENERATION-BOUND DEVICE-SCALED GLYPH MASKS / PARTIAL W09` —
  canonical glyph runs now resolve validated FramePacket entries by exact
  `(font,glyph,size,generation)`, preserve bounded pen advance/offset/bearing
  arithmetic and expand in paint order to at most 512 fixed 48-byte instances.
  The browser copies at most 16 MiB of raw mask bytes into a padded storage
  binding; WGSL source maps device-pixel centers back to the same mask with CPU
  fixed16 nearest sampling and applies canonical clip/color/opacity rounding.
  A separate 64 MiB visible-pixel budget bounds target expansion. Controlled
  Chromium count-five proves scale-1 reuse plus scale-2 `[0,0,4,4]`/
  `[2,0,6,4]` placement from unchanged 2×2 bytes, missing-second-glyph CPU
  fallback, recovery, no double-present and cleanup. Full wasm32 and the
  complete 91-command packaged Studio controlled regression pass. The adapter
  does not compile WGSL or render pixels, so real equivalence is not claimed.
  Evidence: `.workflow/surface-2/verification/W09-webgpu-generation-bound-glyph.md`,
  `.workflow/surface-2/verification/W09-webgpu-device-scale-glyph.md`.

- `INTEGRATION WEBGPU BOUNDED ALIGNED DEVICE-SCALED SHADOW / PARTIAL W09` — canonical
  opcode `15` now admits at most eight exterior shadows with aligned geometry,
  offsets, spread and radii, device blur radius `0..16`, and a 64 MiB
  shader-sample budget. Fixed 64-byte records on binding 4 drive CPU-mirrored
  horizontal-then-vertical integer box-blur rounding and clip-after-blur.
  Controlled Chromium count-five proves DPR-1 and DPR-2 radius-sixteen records,
  two ordered radius-sixteen shadows in one frame, device-radius-seventeen CPU
  fallback, recovery, no double-present and cleanup. Full wasm32, the canonical
  CPU shadow oracle and the complete packaged Studio controlled regression
  pass; the installed adapter remains unusable, so real WGSL compilation,
  pixels and complete equivalence are not claimed. Evidence:
  `.workflow/surface-2/verification/W09-webgpu-aligned-shadow.md`,
  `.workflow/surface-2/verification/W09-webgpu-device-scale-shadow.md`,
  `.workflow/surface-2/verification/W09-webgpu-radius-sixteen-shadow.md`.

- `INTEGRATION WEBGPU GENERATION-BOUND ALIGNED IMAGE / PARTIAL W09` — canonical
  opcode `17` now resolves all eight SHA words against generation-validated
  FramePacket metadata, mirrors CPU image preflight and bounds BGRA8-premultiplied
  upload to 64 fixed 48-byte records plus 16 MiB of bytes. Bindings 5/6 drive
  CPU-mirrored fixed16 pixel-center nearest sampling, rounded clips and opacity.
  Controlled Chromium count-five proves the exact record/all 16 bytes,
  full-hash-miss CPU fallback, recovery, no double-present and eight-buffer
  cleanup. Full wasm32 and packaged Studio pass. A separate controlled DPR-2
  checkpoint proves that this same generation-bound image record and its
  unchanged 2×2 BGRA source map into the exact scaled device bounds. Real WGSL
  compilation/pixels and full equivalence are not claimed. Evidence:
  `.workflow/surface-2/verification/W09-webgpu-generation-bound-image.md` and
  `.workflow/surface-2/verification/W09-webgpu-device-scale-resources.md`.

- `INTEGRATION WEBGPU GENERATION-BOUND PATHBLOB LINE FILL / PARTIAL W09` —
  opcode `9` now resolves exact SHA/generation format-2 metadata and validates
  a bounded word-aligned TPB1 `move/line/close` blob. At most 64 commands, 512
  words, 16 MiB of bytes and 64 MiB of 4×4 subpixel work feed kind 7 through
  the existing 48-byte record/pixel bindings. WGSL source mirrors CPU fixed16
  view-box mapping, nonzero/even-odd winding, clipping and opacity. Controlled
  Chromium count-five proves exact record/header words, hash-miss fallback,
  recovery, no double-present and eight-buffer cleanup; full wasm32 and
  packaged Studio pass. Curves, clip/stroke and real shader pixels/equivalence
  are not claimed. Evidence:
  `.workflow/surface-2/verification/W09-webgpu-pathblob-line-fill.md`.

- `INTEGRATION WEBGPU GENERATION-BOUND PATHBLOB CURVE FILL / PARTIAL W09` —
  the same exact-SHA TPB1 path now admits canonical quadratic/cubic commands
  and mirrors CPU fixed16 de Casteljau flattening at exactly 16 segments per
  curve. Decoder validation requires exact argument counts, rejects arcs and
  unknown commands, and charges the 64 MiB shader-work limit by flattened
  segments instead of raw command count. Controlled Chromium count-five proves
  exact quadratic/cubic records and bytes, one GPU submit without CPU
  double-present, recovery and unchanged eight-buffer cleanup. Full wasm32 and
  real-Chromium production Studio integration pass. Clip/stroke, real WGSL
  compilation/pixels and full equivalence remain open. Evidence:
  `.workflow/surface-2/verification/W09-webgpu-pathblob-curves.md`.

- `INTEGRATION WEBGPU GENERATION-BOUND PATHBLOB CLIP+STROKE / PARTIAL W09` —
  opcode `6` now retains exact-SHA/generation-bound TPB1 paths in the bounded
  active clip stack, scopes them through save/restore and charges their 4×4
  flattened work for every consuming primitive. Opcode `12` shares that
  decoder, validates the canonical positive 26.6 width, expands bounds by the
  exact CPU half-width (including a proven 0.5 px stroke) and emits kind 8.
  WGSL source mirrors the CPU
  scale-reduced segment projection, 16-step quadratic/cubic flattening,
  4×4 coverage, opacity and mixed rounded/path clipping. Controlled Chromium
  count-five proves exact records, clip scoping, zero-width/SHA-miss CPU
  fallback, recovery, no double-present, duplicate-function rejection and
  unchanged eight-buffer cleanup;
  full wasm32 and complete packaged Studio controlled regression pass. The
  adapter does not compile WGSL or render pixels, so real WebGPU equivalence is
  not claimed. Evidence:
  `.workflow/surface-2/verification/W09-webgpu-pathblob-clip-stroke.md`.

- `INTEGRATION WEBGPU SCOPED ALIGNED TRANSLATION / PARTIAL W09` — canonical
  opcode `3` now composes an identity 16.16 matrix plus bounded 26.6
  translation, applies it before device scale to current primitive/resource
  positions and restores it with the save/clip scope. Controlled Chromium
  proves exact translated fill and generation-bound PathBlob records, identity
  restoration, off-axis CPU fallback, next-frame recovery and no
  double-present. Focused count-five, full wasm32 and controlled packaged
  Studio pass. The following checkpoint adds bounded uniform scale;
  general rotation/shear beyond the later single-image affine layer, real WGSL
  compilation/pixels and full equivalence remain open. Evidence:
  `.workflow/surface-2/verification/W09-webgpu-aligned-translation.md`.

- `INTEGRATION WEBGPU BOUNDED UNIFORM TRANSFORM / PARTIAL W09` — canonical
  opcode `3` now composes positive uniform 16.16 scale through `16×` plus
  bounded 26.6 translation in CPU integer order. Positions and vector
  quantities are transformed separately across current clips, primitives,
  gradients, glyphs, images, PathBlob and rounded shadows; save/restore retains
  the complete state. Controlled Chromium proves exact `2×` fill, PathBlob
  stroke and ordered transform records, non-uniform CPU fallback and recovery.
  Focused count-five, full wasm32 and controlled packaged Studio pass.
  General rotation/shear remains open beyond the following single-image affine
  layer; real WGSL pixels and full equivalence remain open. Evidence:
  `.workflow/surface-2/verification/W09-webgpu-uniform-transform.md`.

- `INTEGRATION WEBGPU BOUNDED SAVED AFFINE IMAGE LAYER / PARTIAL W09` — one
  canonical generation-bound image inside `save → arbitrary-affine → aligned
  rect clip → image → restore` now renders into a bounded full-target RGBA8
  layer and resolves once through CPU-mirrored 4×4 destination subpixel inverse
  sampling. The 56-byte composite record carries the exact 16.16 matrix and
  26.6 translation; decoder preflight bounds every WGSL i32 intermediate,
  cumulative layer bytes and 64 MiB of affine samples. Controlled Chromium
  proves source pass then affine resolve, exact matrix/mode records, CPU
  fallback for rounded clips, opacity nesting, a second draw and overflow-risk
  arithmetic, recovery, cleanup and no double-present. Count-five, full wasm32,
  the real CPU/Vulkan affine oracle and complete packaged Studio regression
  pass. No local WGSL validator or usable real adapter exists, so shader
  compilation, pixels and equivalence are not claimed. Evidence:
  `.workflow/surface-2/verification/W09-webgpu-affine-image-layer.md`.

- `INTEGRATION WEBGPU ORDERED MULTI-IMAGE AFFINE LAYER / PARTIAL W09` — the
  same saved affine source layer now admits one through eight ordered
  generation-bound image commands. Adjacent images remain separate exact
  48-byte resource records but merge into one source draw range; restore still
  performs exactly one 4×4 inverse resolve. A separate 64 MiB source-pixel
  budget charges every visible image in addition to the existing affine-sample
  and layer-byte bounds. Controlled Chromium proves two records with the second
  at `[64,0,320,256]`, one 12-vertex source pass, one 6-vertex resolve, ninth-
  image CPU fallback and next-frame recovery. Count-five, full wasm32, the
  CPU/Vulkan affine oracle and complete packaged Studio regression pass. Real
  WGSL compilation/pixels and mixed resource equivalence remain open. Evidence:
  `.workflow/surface-2/verification/W09-webgpu-affine-multi-image-layer.md`.

- `INTEGRATION WEBGPU ORDERED GLYPH AFFINE LAYER / PARTIAL W09` — the saved
  affine source layer now also admits one through eight homogeneous,
  generation-bound glyph-run commands. Glyph masks keep the existing exact
  generation lookup and 48-byte records; each visible glyph charges both the
  glyph-pixel and affine-source budgets. Controlled Chromium proves two runs
  containing four ordered glyph primitives as one 24-vertex source range plus
  one 6-vertex resolve. A ninth run fails closed to CPU and the following valid
  frame recovers WebGPU without a double-present. Count-five, full wasm32, the
  CPU/Vulkan mixed-resource oracle and complete 91-command Studio regression
  pass. Real WGSL compilation/pixels and mixed-resource affine equivalence
  remain open. Evidence:
  `.workflow/surface-2/verification/W09-webgpu-affine-glyph-layer.md`.

- `INTEGRATION WEBGPU MIXED IMAGE+GLYPH AFFINE LAYER / PARTIAL W09` — the same
  bounded affine source layer now accepts image and glyph-run commands in one
  canonical sequence under the shared eight-command cap. The unchanged
  generation-bound image and glyph decoders retain separate metadata/payload
  tables and pixel budgets while sharing the cumulative affine-source budget.
  Controlled Chromium proves image→two glyph primitives as one 18-vertex
  source draw plus one 6-vertex resolve, exact 48/96-byte image/glyph tables,
  four mask bytes, sixteen BGRA image bytes, transient cleanup and no CPU
  double-present. Count-five, full wasm32, the CPU/Vulkan mixed-resource oracle
  and complete 91-command Studio regression pass. Real WGSL
  compilation/pixels, effect mixing and full affine equivalence remain
  open. Evidence:
  `.workflow/surface-2/verification/W09-webgpu-affine-mixed-resource-layer.md`.

- `INTEGRATION WEBGPU PATHBLOB AFFINE FILL/STROKE / PARTIAL W09` — canonical
  generation-bound TPB1 fill and stroke commands now render into the same
  saved affine source layer. Both retain the existing bounded path decoder,
  segment-work accounting, stroke expansion and 48-byte records; visible
  source pixels also charge the shared affine-source cap and commands share
  the eight-draw bound. Controlled Chromium proves one 88-byte TPB1 payload
  with exact fill and stroke source passes, one resolve each, ninth-fill CPU
  fallback and valid-frame recovery. Count-five, full wasm32, the CPU/Vulkan
  affine oracle and complete 91-command Studio regression pass. The mixed
  image/PathBlob/glyph successor below supersedes the packet-mixing residual;
  affine effects and real WGSL pixels remain open. Evidence:
  `.workflow/surface-2/verification/W09-webgpu-affine-pathblob-layer.md`.

- `INTEGRATION WEBGPU MIXED IMAGE+PATHBLOB+GLYPH AFFINE / PARTIAL W09` — a
  truth audit confirms the existing shared affine draw/source budgets already
  accept one ordered generation-bound image, TPB1 fill and two-glyph run in the
  same saved shear layer. Controlled Chromium observes primitive kinds
  `6→7→4`, exact image/PathBlob/glyph tables and payloads, one 24-vertex source
  pass, one resolve, cleanup and no CPU double-present. Count-five, full wasm32,
  the real CPU/Vulkan mixed oracle and complete 91-command Studio regression
  pass. No production feature or artificial RED is claimed. Mixed effects,
  real WGSL pixels and full equivalence remain open. Evidence:
  `.workflow/surface-2/verification/W09-webgpu-affine-mixed-path-resources.md`.

- `INTEGRATION WEBGPU NON-BLUR AFFINE PRIMITIVES / PARTIAL W09` — rect,
  rounded fill, linear gradient, rounded border and zero-blur rounded shadow
  now render in the same bounded affine source layer. Every visible primitive
  charges the shared affine-source cap and common eight-command bound; gradient
  and shadow records retain their existing table/work limits. Controlled
  Chromium proves one source pass plus one resolve for all five kinds, DPR-2
  zero-blur shadow, positive-blur CPU fallback, ninth-fill fallback and
  recovery. Count-five, full wasm32, four CPU/Vulkan affine parity oracles and
  complete 91-command Studio regression pass. The first oracle batch exposed
  a concurrently stale negative; the current externally updated test file was
  rerun in isolation and all four tests pass. Positive affine blur remains
  deliberately fail-closed. Evidence:
  `.workflow/surface-2/verification/W09-webgpu-affine-nonblur-primitives.md`.

- `INTEGRATION WEBGPU AFFINE ROUNDED/PATHBLOB CLIPS / PARTIAL W09` — rounded
  rect and generation-bound TPB1 clips now constrain primitives inside the
  saved affine source layer before its 4×4 inverse resolve. The existing
  depth-eight clip stack, exact TPB1 decoder, segment-work budget and 32-byte
  clip records remain unchanged. Controlled Chromium proves clip range `0/1`,
  one six-vertex clipped source pass and one resolve for both kinds, plus exact
  48-byte PathBlob record and 88-byte payload. Count-five, full wasm32, the
  CPU/Vulkan nested affine-clip oracle and complete 91-command Studio
  regression pass. Ancestor affine clips, opacity nesting, positive blur and
  real WGSL pixels remain open. Evidence:
  `.workflow/surface-2/verification/W09-webgpu-affine-clips.md`.

- `INTEGRATION WEBGPU INNER OPACITY IN AFFINE LAYER / PARTIAL W09` — one or
  more nontrivial opacity groups inside the saved affine scope now composite
  innermost-first into its source layer before the single affine resolve.
  Existing depth-eight/layer-byte limits, premultiplied source-over and clip
  snapshots remain unchanged. Controlled Chromium proves three passes for one
  group, four for depth two, exact composite modes `0→1`, combined-layer-depth
  fallback at the eighth inner group and next-frame recovery. Count-five, full
  wasm32, the CPU/Vulkan mixed affine oracle and complete 91-command Studio
  regression pass. Ancestor opacity around affine, positive blur and real WGSL
  pixels remain open. Evidence:
  `.workflow/surface-2/verification/W09-webgpu-affine-inner-opacity.md`.

- `INTEGRATION WEBGPU ANCESTOR OPACITY AROUND AFFINE / PARTIAL W09` — a saved
  arbitrary-affine source layer may now retain one or more enclosing canonical
  opacity groups as its parent. Restore resolves affine content exactly once
  into the immediate parent; later pops composite those groups innermost-first
  to root with premultiplied source-over. Controlled Chromium proves one and
  two ancestor groups, exact composite modes `0→1`, opacity `128/255`, combined
  depth-nine CPU fallback, next-frame recovery, transient cleanup and no
  double-present. Count-five, full wasm32, the CPU/Vulkan mixed affine oracle
  and complete 91-command Studio regression pass. Ancestor rounded/PathBlob
  clips, positive blur and real WGSL pixels/equivalence remain open.
  Evidence:
  `.workflow/surface-2/verification/W09-webgpu-affine-ancestor-opacity.md`.

- `INTEGRATION WEBGPU AFFINE ANCESTOR CLIPS / PARTIAL W09` — rect bounds and
  rounded/TPB1 clips established before a saved arbitrary-affine transform now
  constrain only its destination resolve; source-space clips established after
  the transform remain on source primitives. An allocation-free prefix/suffix
  cursor preserves both domains in the existing bounded clip array. Controlled
  Chromium proves rect geometry, rounded and TPB1 `composite 0/1` versus
  `source 0/0`, depth-eight admission, ninth-depth CPU fallback, recovery and a
  combined two-opacity/rounded-clip/affine four-pass tree. The full wasm32 gate
  caught and rejected an initial transient `slice()` copy; the final cursor
  passes that allocation regression. Count-five, full wasm32, the CPU/Vulkan
  mixed oracle and complete 91-command Studio regression pass. Positive blur
  and real WGSL pixels/equivalence remain open; arbitrary filters remain
  outside the approved opcode baseline. Evidence:
  `.workflow/surface-2/verification/W09-webgpu-affine-ancestor-clips.md`.

- `INTEGRATION W09 CANONICAL PAINT-LAYER EFFECT BOUNDARY` — the approved
  Surface 2 design/plan and canonical opcode interval `1..20` define no
  arbitrary-filter command. Legacy Block blur remains explicitly unsupported,
  production Morph 2 emits zero layer blur/offset, and a new scene regression
  proves nonzero layer blur returns `error_unsupported` without replacing the
  previously committed DisplayList generation. The affected run also repaired
  a stale glyph fixture by supplying its real intrinsic width. Focused,
  count-five and broad `DisplayList|Block|Morph2` checks pass; `filters` is no
  longer an invented W09 residual. Positive affine-shadow blur and real WebGPU
  pixels/equivalence remain open. Evidence:
  `.workflow/surface-2/verification/W09-no-filter-opcode-boundary.md`.

- `INTEGRATION WEBGPU MIXED AFFINE EFFECTS / PARTIAL W09` — one controlled
  shear packet now proves the production decoder's existing shared affine
  budgets and exact order across `image → gradient → zero-blur shadow → border
  → glyph run`. The five commands expand to six primitives/36 source vertices
  because the run contains two glyphs, followed by one six-vertex resolve.
  Exact image, gradient, shadow and glyph resources, one transient texture,
  cleanup and no CPU double-present pass. The first assertion correctly
  exposed a shadow outside the packet clip; the final visible fixture passes
  focused, count-five, full wasm32, CPU/Vulkan oracle and complete Studio
  regression. This is characterization of existing production behavior, not
  an artificial RED. Real WGSL pixels/equivalence and broader affine layer
  structures remain open. Evidence:
  `.workflow/surface-2/verification/W09-webgpu-affine-mixed-effects.md`.

- `INTEGRATION WEBGPU 64 SHADOW RECORDS / PARTIAL W09` — the non-affine
  aligned shadow table now admits 64 ordered records, matching the bounded
  gradient/image table class, while the existing 256-command, radius-16 and
  cumulative 64 MiB shader-work limits remain unchanged. Controlled Chromium
  proves nine records, the exact 64-record/4096-byte boundary as one
  384-vertex draw, 65th-record CPU fallback and next-frame recovery. Positive
  affine blur was fail-closed at that checkpoint and the affine command cap
  remains eight; the direct blurred-affine successor is recorded below.
  Count-five, full wasm32, the canonical CPU separable-shadow oracle and the
  complete 91-command Studio regression pass. Real WGSL pixels/equivalence and
  broader affine-layer structures remain open. Evidence:
  `.workflow/surface-2/verification/W09-webgpu-sixty-four-shadow-records.md`.

- `INTEGRATION WEBGPU SEQUENTIAL AFFINE LAYERS / PARTIAL W09` — the existing
  root child-layer model now has direct controlled evidence for two and the
  exact maximum eight sequential `save → shear → clip → fill → restore`
  scopes. Two scopes produce two source plus two resolve passes; eight produce
  eight plus eight under the root+8/64 MiB bounds. The ninth scope falls back
  before submission and the next valid frame recovers. Count-five, full
  wasm32, CPU/Vulkan oracle and complete Studio regression pass with exact
  transient cleanup and no CPU double-present. This is characterization, not
  a product rewrite. Nested affine matrix composition is covered by the next
  checkpoint; real WGSL pixels/equivalence remain open. Evidence:
  `.workflow/surface-2/verification/W09-webgpu-sequential-affine-layers.md`.

- `INTEGRATION WEBGPU NESTED AFFINE MATRIX COMPOSITION / PARTIAL W09` — the
  decoder now admits a bounded saved off-axis child inside an active affine
  scope and records that child as one parent operation. Two distinct matrices
  resolve innermost source → outer texture → swapchain; eight nested matrices
  retain the root+8/depth-8/64 MiB contracts, the ninth falls back before
  submission, and the next valid frame recovers. Count-five, full wasm32, the
  real CPU/Vulkan mixed-resource oracle and complete 91-command Studio
  regression pass with exact transient cleanup and no CPU double-present.
  Positive affine blur is covered by the next checkpoint; real WGSL
  pixels/equivalence remain open. Evidence:
  `.workflow/surface-2/verification/W09-webgpu-nested-affine-matrix-composition.md`.

- `INTEGRATION WEBGPU AFFINE BLURRED SHADOW / PARTIAL W09` — a canonical
  positive `shadow_rrect` blur now renders in the saved arbitrary-affine source
  texture before the existing inverse resolve. The shared WGSL kernel retains
  CPU-order horizontal-then-vertical rounding and the existing shadow-work,
  affine source/draw, layer-byte and radius bounds; no alternate shader or CPU
  wrapper was introduced. Controlled Chromium proves the maximum admitted
  device radius 16 as one six-vertex source pass plus one resolve, exact
  bounds/work/record metadata, transient cleanup and no CPU double-present.
  Radius 17 still falls back before submission and later valid frames recover.
  Focused, count-five, full wasm32, CPU/Vulkan oracles and complete Studio
  regression pass. Vulkan positive affine blur and real WGSL
  pixels/equivalence remain open. Evidence:
  `.workflow/surface-2/verification/W09-webgpu-affine-blurred-shadow.md`.

- `INTEGRATION WEBGPU DEVICE-SCALED IMAGE/PATHBLOB / PARTIAL W09` — the
  generation-bound image and shared TPB1 fill/clip/stroke decoder already use
  the common checked FramePacket device-scale mapping. Controlled Chromium
  characterization at DPR 2 proves exact image bounds and unchanged source
  bytes, scaled fill and clip records, and a scaled canonical 1 px stroke with
  `half_width=64`; each frame submits once without a CPU double-present. The
  focused count-five matrix, full wasm32 package and complete packaged Studio
  controlled regression pass. This checkpoint needed no production change and
  therefore claims no artificial RED. Real WGSL compilation/pixels,
  broader/mixed arbitrary-affine sampling and full CPU/WebGPU equivalence remain open.
  Evidence:
  `.workflow/surface-2/verification/W09-webgpu-device-scale-resources.md`.

- `INTEGRATION WEBGPU CANONICAL GROUP OPACITY / PARTIAL W09` — opcode `19/20`
  now builds an ordered offscreen layer tree instead of multiplying opacity
  into each primitive. At most eight nontrivial full-target RGBA8 layers and
  64 MiB cumulative texture bytes are admitted; opacity 255 is safely elided.
  Pop composites premultiplied child pixels once, innermost-first, re-applies
  the ancestor rounded/PathBlob clip snapshot and restores clip/transform/save
  state. Controlled Chromium proves overlapping fills, exact 128/255 composite
  vertices/bindings, nested depth two, ninth-depth CPU fallback, recovery,
  cleanup on injected encoder failure and no double-present. The canonical CPU
  group test, count-five browser matrix, full wasm32 and complete packaged
  Studio controlled regression pass. The adapter does not compile WGSL or
  render pixels, so real group pixels and byte equivalence remain open.
  Evidence: `.workflow/surface-2/verification/W09-webgpu-group-opacity.md`.

- `INTEGRATION COMPLETE PACKAGED STUDIO ON CONTROLLED WEBGPU / PARTIAL W09` —
  the real generated `wasm32-web` Studio now crosses its unchanged lazy policy,
  decodes the complete 91-command command-palette DisplayList and expands it to
  1752 vertices through the production Host bridge. Canonical bounds are 256
  commands, 512 glyph instances, 1024 exact clip records, eight active rounded
  clips and eight device-scaled aligned shadows through device radius 16;
  device radius 17 and every
  other unsupported/budget-overflow case remain CPU fallback. The final frame
  records exactly one controlled WebGPU submit, zero CPU `putImageData` calls
  and one public present. Generated loader GPU options and bounded decoder-stage
  diagnostics are wired end-to-end. Count-two packaged Studio, count-five
  command/resource/PathBlob matrix, full wasm32 and the ordinary real Chromium
  CPU lifecycle pass. The controlled adapter does not compile WGSL or render
  pixels, so real WebGPU equivalence/performance is not claimed. Evidence:
  `.workflow/surface-2/verification/W09-webgpu-production-studio-controlled.md`.

- `DONE W09 REAL WEBGPU STUDIO TEXTURE + WAYLAND PRESENTATION` — headed Chromium 148
  now obtains a real Dawn adapter/device, compiles the production WGSL and
  reads the exact current swapchain texture after the production submit. The
  real path exposed and fixed the reserved WGSL field name `meta`, then exposed
  a 28-byte, one-level rounded-corner mismatch caused by noncanonical combined
  blend rounding. Straight vertex RGBA plus integer fragment premultiply now
  preserves the CPU renderer's independently rounded source/destination terms.
  A clip/fill texture matches all 64 RGBA bytes across five runs; the unchanged
  91-command generated Studio palette matches all 1,920,000 RGBA bytes with
  hash `14a06439` across three real-GPU runs after a reversible
  `100% → 200% → 100%` journey. The harness delays only the real device promise
  and reads the real texture; it does not substitute a controlled adapter or
  renderer. A second real fixture exposed the stale sampler binding rejected by
  Dawn auto-layout; production now binds exactly `0,5,6,8`, and the canonical
  mixed image/gradient/TPB1/group-opacity/arbitrary-affine packet matches all
  64 bytes across five real runs. Destroying the actual device restores the
  original CPU canvas and exactly one CPU frame. A headed Wayland successor
  then matched the visible browser compositor output pixel-for-pixel across
  three fresh Chromium profiles, closing swapchain import/presentation and W09.
  Evidence:
  `.workflow/surface-2/verification/W09-real-webgpu-studio-pixels.md` and
  `.workflow/surface-2/verification/W09-real-webgpu-wayland-presentation.md`.

- `INTEGRATION W06/W12 Linux presentation correlation` — the freestanding Host
  now binds validated MET2 to the exact outstanding `wp_presentation.feedback`
  slot and promotes generation/build/raster/allocation/input/worker fields only
  with that compositor's real presented timestamp. A fixed 18-word metrics
  flag reports available/unavailable correlation without substituting commit
  time; discarded or malformed feedback cannot publish stale data. The pinned
  compiler-owned Host object is regenerated. Real pinned Studio sampling and
  report ingestion remain open. Evidence:
  `.workflow/surface-2/verification/W06-W12-linux-presentation-correlation.md`.

- `INTEGRATION W12 Web latency evidence path` — the production Web runner now
  binds app WASM, compiler-owned loader/text sidecar/generation package and
  runner SHA-256, plus runtime/CPU/workload/dataset/font/release/viewport
  identity. `tetra surface measure web-latency` requires exactly 30 completed,
  root-confined traces with contiguous run indices and computes cold, warm,
  input-to-present and frame-build+raster p95 against the 150/80/20/8 ms
  budgets. The report remains non-promotable: the current runner is a Node
  browser harness, and real pinned browser runs plus Linux presentation and
  allocation evidence are still open. Evidence:
  `.workflow/surface-2/verification/W12-web-latency-aggregation.md`.

- `LOCAL W12 soak validator` — `tetra surface measure soak` now requires a
  phase-bound raw Surface trace with at least 30 minutes of coverage and no
  sampling gap above five intervals. It compares median RSS in minutes 5–10
  with the final five minutes and applies the ≤2 MiB growth budget, while
  remaining non-promotable without a real pinned Studio run. Evidence:
  `.workflow/surface-2/verification/W12-soak-validator.md`.

- `INTEGRATION W12 paired performance identity` — raw capture binds pair, run
  index, workload, variant, dataset/font hashes, viewport and release mode. A
  root-confined comparator requires exactly 30+30 matched reports and computes
  median sampled RSS, peak RSS and duration-normalized CPU ratios. Idle reports
  bind phase explicitly and measured `CLK_TCK` supplies the absolute 0.3%-core
  gate in addition to the relative Electron ratio. The comparator separately
  enforces absolute Surface steady/peak medians at 40/64 MiB. Capture also
  binds a content-hashed release file/directory package; the comparator rejects
  package mutation across runs and evaluates the ≤25% package-size budget. Evidence:
  All 30 runs per variant now require one exact environment, workload,
  action-trace execution, arguments, interval, warmup, maximum duration and
  termination protocol; each Surface/Electron pair also requires identical
  sampling parameters. Idle comparison additionally requires a ≥10-second
  requested window and an observed first→last sample span within ±5% of it, so
  short captures cannot masquerade as long idle evidence. Evidence:
  `.workflow/surface-2/verification/W12-paired-performance-identity.md`,
  `.workflow/surface-2/verification/W12-stable-benchmark-protocol.md`.
  Real pinned runs plus startup/input/presentation/soak remain open.

- `END_TO_END real Chromium editor shortcuts W10` — production Studio now proves
  Ukrainian/emoji IME plus Home/Left/Right selection/Backspace/End/Enter/
  Undo/Redo/command palette/Select All/forward Delete through browser Host
  `CompositionEvent`/`KeyboardEvent`, typed reducer, TextModel, pixels and the
  engine-owned accessibility mirror. The regression also fixed an additive
  palette+Inspector node-count failure (`studio_web_step=-11`). Evidence:
  `.workflow/surface-2/verification/W10-web-editor-shortcut-matrix.md`. The
  corresponding real Wayland shortcut/clipboard/close journey now passes via
  `.workflow/surface-2/verification/W08-W10-real-hyprland-compact-close.md`.

- `INTEGRATION W06/W11 Linux Host identity` — a real Niri run exposed that
  Studio bound its scene to hardcoded window id `1` while Host events use the
  generation-safe handle `65`. Studio now rebinds the empty `WindowRuntime` to
  the exact Host handle before its first scene/event; the packaged window is
  published under the expected PID/title and blocks in Host wait. All four
  templates again pass check/Linux/Web after making Studio catalogs/theme setup
  conditional. Niri IPC cannot close a disposable Alacritty control window in
  this session either, so compositor-close remains environment-blocked rather
  than replaced by `kill`. Evidence:
  `.workflow/surface-2/verification/W06-W11-host-identity-template-regression.md`.

- `END_TO_END W11 structural Web compile` — a production Studio body-structural
  edit now reuses 14 unchanged modules, exact-AST checked functions and
  function-level lowered IR, reducing compile from `4100.691` to six consecutive
  passing measurements of `850.497–934.470 ms`;
  interface drift forces a full recheck, invalid changed bodies fail before
  output replacement, and inferred borrowed returns survive `.t4i` generation.
  Incremental/full ProgramID identity and dependency-aware caller-summary
  propagation have dedicated regressions. Evidence:
  `.workflow/surface-2/verification/W11-structural-incremental-profile.md`.
  The full target screenshot approval matrix remains W12, not W11.

- `INTEGRATION W12 raw performance harness` — the removed hardcoded
  `surface-perf-smoke` has been replaced by the shared
  `internal/surface2performance` Linux procfs/wait4 collector used by both the
  standalone entrypoint and `tetra surface measure`. It
  emits `tetra.surface2.performance.raw.v2`; legacy root-PID `raw.v1` reports
  fail schema validation and are never relabeled. All raw.v2 ingestion uses one
  byte-canonical strict decoder; compact/reordered/duplicate-key reports fail
  even when pairs.v2 contains their exact hash. Shared performance-file reads
  reject symlinks in every path component, bind parent and leaf inode identity
  across an `O_NOFOLLOW` directory-FD read, and enforce the 64 MiB bound again
  on bytes read from that opened regular-file handle. Concurrent parent/leaf
  replacement fails closed rather than switching the evidence corpus.
  Every raw/comparison/soak/Web-latency/freeze output uses one fsynced atomic
  link-if-absent writer; canonical output parents are symlink-free, must already
  exist, and are held by an inode-checked directory FD throughout temp creation,
  publication and fsync. A parent swap after validation fails without publishing
  into either the redirect target or detached original directory. Successful
  reruns cannot replace or redirect captured evidence.
  Each raw report records the exact requested and runtime executable SHA-256, isolated process
  group, per-sample process count, aggregate timestamped RSS/PSS/CPU ticks,
  with checked user+system tick addition at ingestion and comparison,
  combined root wait4/process-group procfs peak RSS,
  kernel/CPU identity and bounded kernel `AT_CLKTCK` from `/proc/self/auxv`
  under method `linux_auxv_at_clktck_v1`, without a PATH-selected `getconf`
  child, plus explicit warmup and provenance-bound sampler SIGTERM.
  The requested maximum measurement duration is stored explicitly rather than
  inferred from scheduler-dependent timestamps.
  It also records `tetra.surface2.performance.sampler.v1`, the resolved sampler
  path and its SHA-256; `freeze-pairs` and `compare` require this identity to
  remain identical across all 60 Surface/Electron captures and re-hash the
  live non-symlink executable before accepting the corpus,
  then atomically publishes only a non-promotable report. A real packaged
  Studio release diagnostic has a `4,609,105 B` package, 41 one-process samples
  with stable `10,473,472 B` aggregate RSS, `13,283,328 B` canonical peak and
  zero CPU tick delta; it remains dirty-commit single-run evidence. The earlier
  101-sample root-only report is historical/nonclaim, not relabeled.
  `tetra build --release --build-manifest` now binds the
  compiler-owned release bit, exact compiler/binary SHA and the 15-unit loaded
  Tetra source closure into every raw report; the current diagnostic embeds
  manifest SHA `56d25d6d...1896`, commit `383384ad...bc1b` and `dirty=true`.
  Manifest builds reject unproven external
  runtime/link objects before compilation; real generated Web Studio binds and
  re-verifies all five generation artifacts. Paired comparison rejects dirty
  or cross-commit inputs. A clean-checkout default-GPU 30+30 capture remains
  required before promotion.
  Missing allocation, input-to-present, presentation and paired Electron
  channels are explicit nonclaims, so this does not yet satisfy the final perf
  gate. Evidence:
  `.workflow/surface-2/verification/W12-raw-performance-harness.md`,
  `.workflow/surface-2/verification/W12-sampler-binary-identity.md`,
  `.workflow/surface-2/verification/W12-linux-auxv-clock-ticks.md`,
  `.workflow/surface-2/verification/W12-cpu-counter-overflow.md`,
  `.workflow/surface-2/verification/W12-performance-parent-symlink.md`,
  `.workflow/surface-2/verification/W12-performance-parent-race.md`,
  `.workflow/surface-2/verification/W12-performance-input-race.md`,
  `.workflow/surface-2/verification/W12-immutable-performance-outputs.md`.

- `INTEGRATION W06/W12 runtime metrics channel` — Host FramePacket metrics are
  no longer opaque: canonical fixed-size `MET2` records carry generation-bound
  timing, allocation, input and worker-wakeup fields. Tetra serialization,
  Go decoding/provenance, Web and the freestanding Linux host reject malformed,
  negative, reserved or cross-generation data before pixel presentation.
  Production Studio/Web presenter now emits current frame-build/raster timing
  and preserves the last routed Host input timestamp/serial through successful
  presentation, then clears it. Web publishes the validated record only at rAF
  presentation with a same-clock input-to-present duration. Evidence:
  `.workflow/surface-2/verification/W06-W12-web-runtime-metrics.md`. The allocation validity bit remains clear
  until a per-frame runtime allocator snapshot exists; missing allocation data
  is therefore still a nonclaim rather than synthetic zero; Linux presentation
  correlation and real 30-run paired evidence remain open.

- `INTEGRATION W05/W12 frame allocation evidence` — release Studio memory
  reporting no longer fails on optimizer pass facts without `site_id`; each
  pass has a stable report identity. Production `view_with_inspector` now
  reuses runtime-owned token/layout scratch instead of two heap allocations per
  frame. A generated release Studio emits validated allocation/memory reports
  plus an exact post-lowering call graph. The `main.build_studio_frame` closure
  reaches 535 compiler functions and zero compiler heap-allocation sites.
  The eight external calls are now inventoried, and allocator-owned native
  text snapshots prove repeated HB shape + FT raster adds zero backing
  allocations/bytes after bounded warm-up (down from 117 before caching).
  Host proof, Web parity and production full-frame wiring remain, so MET2
  allocation validity is still clear rather than a synthetic zero. Evidence:
  `.workflow/surface-2/verification/W05-W12-frame-allocation-evidence.md`.

- `INTEGRATION W12 truthful golden` — static truth inventory has zero blocker
  entries, and `tools/cmd/surface-golden` now consumes only canonical
  FramePacket/HostPacket/BGRA/provenance artifacts through immutable
  `capture → approve → compare` bundles. Approval requires human identity and
  expected frame SHA; compare cannot mutate baseline; traversal, symlinks,
  overwrite, malformed packets and self-derived approval fail closed. Evidence:
  `.workflow/surface-2/verification/W12-truthful-golden-workflow.md`. The shared
  kernel now powers standalone and `tetra surface golden`; validator-owned
  trust revalidates the approved bundle and exact commit. Clean-commit real
  target approval and the final visual/perf/soak/Electron matrix remain open,
  so the current dirty worktree is still non-promotable.

- `END_TO_END Web locale slice W08/W10` — production Studio now owns compiled
  `en-US`/`uk-UA`/`ar-XB` catalogs outside the 14-slot reducer State, dispatches
  typed `cycle_locale`, shapes Arabic through the registered lazy font pack,
  and emits changed pixels plus canonical Arabic accessibility text in a real
  Web journey. All partial font-registration/error branches release acquired
  handles. Evidence:
  `.workflow/surface-2/verification/W08-W10-real-web-rtl-locale.md`. Orca,
  keyboard-only real Wayland and the target screenshot matrix remain open.

- `LOCAL` — створено branch `codex/surface-2` і isolated worktree від
  `383384adc0589d7535fc1e236620b72fdf87bc1b`.
- `LOCAL` — повний Surface audit та approved design/implementation plan
  записані у `docs/plans/2026-07-10-tetra-surface-2-*.md`.
- `LOCAL` — workflow state створено у `.workflow/surface-2/`.
- `LOCAL` — виправлено nondeterministic consumed-descendant diagnostic у
  `compiler/internal/semantics/semantics_memory_resources.go`; original Surface
  regression і два affected semantics packages пройшли.
- `LOCAL` — `W00` завершено: canonical-root/content-bound truth gate знаходить
  14 current legacy markers у шести класах, включно з reconstructed v1
  Inspector, і має порожню verifier-backed producer policy;
  affected compiler/Surface packages, flagship checks і integrated review зелені.
- `INTEGRATION W01` — production native boundary приймає лише compiler-owned
  bundles; unsafe filesystem `.o/.a` ізольовано в test-only option. Static typed
  `init/update/view` convention та capability-7 status ABI мають
  `register/release/shape/raster`, required-size outputs, UTF-8/direction/style
  validation, generation handles і stale rejection. Web ліниво emit-ить pinned
  1,292,589-byte sidecar SHA-256 `30a2e462...128817`, кешує font bytes один раз
  до release і проходить Tetra -> HTTP loader -> HB/FT -> exit 42. App WASM,
  sidecar, loader і hash manifest публікуються транзакційно з manifest-last і
  rollback при injected rename failure.
- `INTEGRATION W02` — Tetra-owned double-bank `SceneArena`, monotonic epochs,
  transactional rollback, `ResolvedScene` leases, exact UTF-8/layout/paint/
  gradient/shadow/input/state/motion/asset/a11y records, canonical serialization,
  єдина lookup/hit/a11y topology та `ApplicationRuntime`/`WindowRuntime` проходять
  full `compiler/tests/semantics`. Canonical `Block` тепер є `scene.NodeRef`
  handle; lossy v1 чітко перейменовано в `LegacyBlock`/nonclaim.
- `DONE W02 legacy topology boundary` — compiler перевіряє не лише прямі
  imports `init/update/view`, а весь reachable Surface 2 module closure.
  Wrapper більше не може транзитивно протягнути `ComponentTree`, compatibility
  widgets, Block/Morph v1, manual draw або `surface.legacy`; diagnostics
  детерміновані та пріоритезують прямий import. Generated template binaries
  не містять `LegacyBlock`/`ComponentTree` markers. Historical v1 modules і
  validators лишаються лише nonclaim migration fixtures поза delivery graph.
- `INTEGRATION W02/W07 text style` — canonical scene format v2 зберігає exact
  font stack, 26.6 size/letter-spacing/line-height, weight/stretch/slant,
  RGBA, direction, language, features і flags у typed `TextStyle` record.
  Node stride 14 lossless посилається на style; commit, diff і DisplayList
  відхиляють stale/type/mismatched styles. Go FramePacket decoder та canonical
  Inspector перевіряють той самий wire record без enrichment. Morph typography
  створює style з typed tokens, застосовує 25–400% scale і збільшує control
  height під 200% line height. Реальний shaping/reflow target journey ще W08.
- `DONE W03` — keyed diff покриває unchanged/add/remove/paint/text/layout/
  event/a11y/state/motion/reorder/reparent. Caller-owned event runtime реалізує
  normalize/coalesce, reverse-paint hit, capture/target/bubble, focus/modal scope,
  pointer capture і deferred rebuild. Dirty-only scheduler має zero idle frame
  allocations; справжній blocking host `wait_events` лишається W06 bridge.
- `INTEGRATION W02/W05 layout` — execution gate більше не відхиляє вже
  реалізовані dock/alignment/non-wrapping flow contracts. Sequential dock
  споживає left/top/right/bottom/fill remaining box у paint order; row/column
  застосовують parent cross-axis alignment та `align_self`; linear flow має
  deterministic justify і flex basis/grow/shrink distribution. Exact geometry
  fixtures та весь `TestSurfaceScene.*Layout` slice зелені. Row і column wrap
  тепер формують natural-size lines, розподіляють grow/shrink та justify лише
  всередині поточної line і застосовують cross-axis align/align-self до її
  максимального cross extent; попередні fail-closed exclusions видалено.
- `DONE W04` — Unicode 17 extended grapheme navigation проходить усі 766
  official GraphemeBreakTest cases; bounded `TextModel` має IME, selection,
  clipboard, undo/redo, lines, syntax spans і virtualization. Native Linux та
  Web мають реальні HB/FT paths; allocation-free layout cache покриває 26.6
  constraints, intrinsic measure, responsive profiles, scroll virtualization і
  reverse-z hit testing. Unicode 17 bidi проходить усі 91,707 official
  BidiCharacterTest cases, а line-break — усі 19,338 official LineBreakTest
  cases; capability flags `full_bidi/full_line_break` тепер правдиво true. Unicode
  generator зберігає intentional raw `XX` для unassigned extended pictographs
  замість blanket Plane-1 `ID`, а LB9 property-sensitive правила використовують
  effective base codepoint без втрати exact scalar storage. Official test
  oracle розрізняє allowed і mandatory break після BK/CR/LF/NL/U+2028/U+2029.
  Caller-owned fallback chain детерміновано обирає перший font, який покриває
  весь cluster, повертає exact `FontHandle` і explicit missing-pack diagnostic.
  Pinned subset manifests містять base Latin/Cyrillic/Common та lazy Arabic
  pack; однаковий fallback trace проходить static Linux і Web, а реальний
  Arabic pack shape-иться без `.notdef` у Web sidecar. Font pack state має
  generation tickets, stale rejection і transactional reload rollback.
- `DONE W04 assets` — новий `lib.core.assets` зберігає повний SHA-256,
  дедуплікує лише за всіма 256 бітами, має bounded caller-owned cache governor,
  async generation tickets, hash-bound commit, frame leases, deterministic LRU
  eviction і rollback зі збереженням ready resource. `ResolvedScene` тепер
  lossless копіює всі вісім SHA-256 words замість 64-bit surrogate; mutation
  вихідного hash buffer після draft не змінює committed scene.
- `DONE W04 codecs/PathBlob` — compiler-owned pinned `stb_image`/libwebp bundle
  надає status-based SHA/probe/decode ABI з byte/dimension/decoded/work limits і
  premultiplied BGRA8. Static Linux executable не має `DT_NEEDED`; packaged Web
  app атомарно публікує 1,426,617-byte support WASM SHA
  `e5ca3494...170c81` і проходить real PNG/JPEG/WebP decode через emitted loader.
  `tetra surface compile-svg` атомарно компілює geometry-only SVG у canonical
  little-endian `TPB1` 26.6 PathBlob; DTD/script/CSS/paint/transform/foreign
  namespace та noncanonical blob words fail-closed. Rejected SVG зберігає
  попередній committed output.
- `INTEGRATION W05 resources` — transactional contiguous typed DisplayList будується напряму з
  `ResolvedScene + LayoutCache + GlyphRunTable`, зберігає exact gradients,
  radii/shadows/borders/assets, owned glyph payload, `NodeRef`, structural hashes
  і keyed spans; z-order та ancestor clips мають regression coverage. Typed
  command headers тепер несуть exact visual bounds, включно із shadow outsets,
  а `FramePlan.build_from_display_diff` dirty-ть union старого й нового keyed
  span замість full viewport; conservative planner видалено. In-process Tetra
  CPU core виконує premultiplied BGRA8, nested rect/rrect clips, per-corner
  analytical AA, rounded borders, двостопові linear-light gradients і bounded
  caller-owned two-plane separable rounded shadow blur. Image commands retain
  all 8 SHA-256 words and exact asset metadata; caller-owned `FrameResources`
  bind glyph masks by font/glyph/26.6-size and images by full hash to the active
  DisplayList generation, with stale/missing leases rejected before pixel
  mutation. CPU compositing covers FreeType masks and premultiplied BGRA8
  images. Canonical TPB1 leases тепер проходять прямий scene → DisplayList →
  CPU pixels path для move/line/quadratic/cubic/close fill, stroke та nested
  clip із 4×4 AA; stroke damage включає half-width outset. SVG arcs build-time
  canonicalize-яться у bounded cubic segments. Nested group opacity композититься
  один раз через caller-owned offscreen scratch; overlap не накопичує alpha як
  per-primitive fallback. Translation та bounded positive axis-aligned scale
  мають fast save/restore path для rect/rrect/clips; skew/rotation і scaled
  resource primitives проходять affine-layer sampling. Committed `FramePlan`
  tiles тепер raster-яться через фізичний root clip; lane partition має 0 idle
  lanes і hard cap 4, а FramePacket-compatible device scale проходить exact
  fixtures для 1×/1.25×/1.5×/2×. Новий caller-owned transactional
  `TextFrameBuilder` копіює exact committed UTF-8, shape-ить pinned font через
  HarfBuzz, додає canonical letter spacing, дедуплікує glyph identity,
  raster-ить FreeType masks у generation-bound leases і напряму живить
  DisplayList/CPU renderer. Capacity failure не змінює попередні runs/resources,
  а non-empty scene text без shaped run тепер fail-closed, а не зникає з pixels.
  Відкритим лишається native persistent pool і real idle/wakeup evidence на
  межі W05/W06.
- `INTEGRATION W06 packet/ABI` — caller-owned Host FramePacket v2 має 256-byte
  header, exact aligned DisplayList/resources/damage/metrics/accessibility
  sections і повні scene/DisplayList/frame SHA-256 hashes. Canonical DisplayList
  та FramePlan damage серіалізуються typed і fail-closed. Compiled Tetra bytes
  напряму декодуються host-side без filename branching/enrichment. Runtime ABI
  фіксує multi-window, batched wait, reusable frame, resources, present_damage,
  cursor, clipboard, IME, accessibility та metrics. Web import selection не
  підтягує v1 і loader вимагає explicit real v2 bridge. Public lowering зберігає
  pointer-only result buffers; `wait_events` має flat packet, required size та
  timeout. Event transport lossless для close/key/українського UTF-8/IME,
  coalesce-ить лише unread pointer motion і напряму наповнює canonical
  `EventRuntime`. Deterministic headless host тепер володіє reusable arenas та
  epoch windows, звіряє serialized/live DisplayList+damage і викликає той самий
  tiled CPU renderer; cross-window/stale/mismatched packet fail-before-mutation.
  Compiler-owned Web host тепер приймає caller-owned reusable BGRA framebuffer,
  fail-closed валідовує canonical packet і padding, батчить real pointer/key/IME
  events та об'єднує кілька dirty tiles в один dirty-only rAF present. Generated
  loader execution з exact UTF-8 `ї`, two-tile BGRA→RGBA, malformed-packet
  retry, `ResizeObserver`-driven 26.6 resize, frame-lease replacement і canonical
  metrics зелене. Browser accessibility target E2E ще відкритий.
- `INTEGRATION W06 Linux` — compiler-owned freestanding Host v2 проходить
  реальний Wayland window/present lifecycle, persistent `wl_shm` leases,
  `wl_buffer.release/destroy`, bounded lossless capacity retry, pointer/button,
  raw keyboard та text-input-v3 Ukrainian UTF-8 wire packets. Resize тепер має
  exact 26.6 semantics і оновлює physical metrics; compositor HUP дає один
  canonical loss event та safe cleanup. Optional compositor protocols тепер
  дають cursor-shape, viewporter/fractional-scale і frame callbacks; XKB keymap
  FD bounded-валідовується через `SCM_RIGHTS`, а `wl_data_device` володіє
  lossless UTF-8 source/transfer FD. External selection має bounded timed pipe,
  1 MiB sentinel і capacity retry без повторного receive. Real two-window
  lifecycle зелений.
  Packaged app acquire/render/present loop is verified. Accessibility target
  journeys are tracked under W08; renderer worker ownership remains W05.
- `INTEGRATION W06 presentation feedback` — optional `wp_presentation` v1/v2
  global bind-иться без системної library; перед `wl_surface.commit` host тримає
  до двох bounded feedback objects відповідно до persistent double buffers.
  `presented` lossless зберігає clock id, 64-bit seconds, nanoseconds, refresh,
  sequence і flags; `discarded` рахується окремо. Metrics flag 1 повертає exact
  ten-word compositor sample, а відсутній protocol лишає нулі й ніколи не
  підміняє timestamp часом commit. Malformed nsec/flags fail-closed. Повна Linux
  Host suite і regenerated freestanding compiler-owned object зелені.
- `INTEGRATION W06 printable XKB` — bounded keymap FD тепер не лише hash-иться:
  freestanding parser читає стандартні physical rows, до двох layout groups і
  чотири Shift/Caps/Level3 levels у fixed per-window table. Key packets несуть
  Unicode scalar для Latin/Ukrainian/Cyrillic та punctuation/`Uxxxx`; canonical
  modifiers точно map-ляться у Shift/Control/Alt/Super bits. Multi-group
  `us→ua`, `й/Й`, `і/І`, `ї/Ї`, `ґ/Ґ`, Caps і fallback navigation мають wire
  fixtures. Dynamic `libxkbcommon` не додано; regenerated compiler-owned object
  і повна Linux Host suite зелені.
- `INTEGRATION W06 direct CLI delivery` — `tetra surface run` більше не
  запускає окремий `tetra-surface-host`, Unix socket або IPC v1 report. Команда
  компілює й напряму виконує binary, у який compiler статично додає trusted Host
  ABI v2 object за фактичними imports. Generic `--surface-host` та
  `--surface-host-report` збережені лише як fail-closed migration diagnostics;
  sidecar launcher/env/socket/process code фізично видалено з CLI. Full
  `cli/cmd/tetra` suite зелений. Packaged app ще має під'єднати canonical
  scene→DisplayList→CPU frame lifecycle до вже in-process Host, тому W06 не DONE.
- `DONE W07 Morph 2 core` — caller-owned typed `TokenTable` використовує
  integer `TokenID`, duplicate/seal/capacity diagnostics і точний resolver
  `base → theme → contrast → density → variant → state → local`. Precision
  constants зафіксовані як 4 px spacing, 6/10/14 px radii та 90/160/240 ms.
  Canonical recipe kinds покривають shell/panel/toolbar/rail/tree/tabs/button/
  textbox/select/menu/dialog/tooltip/toast/table/list/status/progress та
  empty/error/loading; recipe не малює pixels і не зберігає hidden state.
- `DONE W07 visual matrix` — усі 20 recipe kinds мають specific layout,
  action і accessibility-role policies. Committed 98-node fixture проходить
  light/graphite × standard/high-contrast × compact/normal/comfortable ×
  default/hover/pressed/focus/selected/disabled/error/loading; focus ring,
  disabled/loading interaction, semantic loading flag і reduced-motion=0
  перевіряються з canonical scene records. Morph → DisplayList → FramePlan →
  CPU renderer integration slice зелений; legacy Morph v1 removal і real-target
  final blind visual/performance promotion gates remain W12.
- `DONE W07 legacy removal` — public `lib.core.morph` facade містить
  лише Surface 2 typed records та canonical token/recipe fragments. Capsule,
  hash expansion, block projection і direct-pixel symbols фізично відсутні;
  позитивна Morph 2 suite зелена, а v1 consumer має explicit negative
  regression. Historical examples/templates/validators мігруються у W11/W12
  без runtime compatibility path.
- `INTEGRATION W08 i18n/motion core` — `lib.core.i18n` тепер зберігає точні
  UTF-8 catalog bytes і caller-owned key/offset/length records для `uk-UA`,
  `en-US` та RTL `ar-XB`, має explicit missing/capacity diagnostics, runtime
  locale generations, українські one/few/many rules і bounded allocation-free
  number/date formatting включно з NBSP grouping та leap-year validation.
  `lib.core.surface_motion` реалізує caller-owned monotonic scheduler,
  deterministic fixed-point interpolation, retarget from current value,
  generation tracking, capacity/stale-time rejection і immediate reduced
  motion. Bridge: серіалізувати accessibility з `ResolvedScene`, реалізувати
  Web semantic mirror і Linux AT-SPI, а active motion values підключити до
  DisplayList transforms/opacity.
- `INTEGRATION W08 accessibility/motion bridge` — canonical `TAX2` packet
  проєктується лише з committed `ResolvedScene + LayoutCache`, lossless зберігає
  UTF-8 name/description/value, hierarchy, relationships, actions, semantic
  state flags і 26.6 bounds, а short output fail-before-mutation. Browser Host
  v2 строго валідовує той самий 96-byte record ABI та транзакційно будує
  engine-owned ARIA mirror поруч із canvas; malformed newer generation не
  змінює активне дерево. Caller-owned `MotionOverrides` додають canonical
  transform/group-opacity commands до того самого DisplayList і проходять CPU
  pixels. Bridge: Linux AT-SPI та real target accessibility journeys лишають
  W08 відкритою.
- `INTEGRATION W08 Linux accessibility channel` — freestanding Host v2 тепер
  fail-closed перевіряє `TAX2` magic/version/generation, bounded record counts,
  duplicate keys, relationships, UTF-8 ranges, semantic flags і bounds;
  валідний snapshot атомарно копіюється у per-window anonymous mapping з hard
  cap 1 MiB та звільняється разом із window. Malformed/stale generation не
  мутує активний snapshot. Це transport foundation, не AT-SPI claim: D-Bus
  object export та Orca journey все ще відкриті.
- `INTEGRATION W08 accessibility actions` — Host ABI event kind 19 адресує
  semantic node через exact `Key`, а reducer route бере action лише з
  committed accessibility record, не довіряючи host-supplied action code.
  Browser mirror перетворює screen-reader/click activation на той самий bounded
  event packet; disabled nodes не отримують action listener. Internal submit
  перенесено на non-host kind 20, тому lifecycle namespaces не перетинаються.
- `INTEGRATION W08 native AT-SPI transport` — без GLib/libdbus Host має bounded
  Unix D-Bus address parser, `EXTERNAL` auth і binary method-call transport.
  На реальній desktop session він успішно виконує session `Hello`,
  `org.a11y.Bus.GetAddress`, підключається до returned AT-SPI bus і отримує
  accessibility-bus unique name. Реальний `Socket.Embed` на registry root також
  проходить, включно зі зворотним `Application.Id` Properties.Set і exact
  registry object reference. Transport лінивий: до першого accessibility
  publish додатковий fd не відкривається. AT-SPI fd входить у той самий blocking
  `wait_events`; dispatcher обслуговує key-stable Accessible paths, exact UTF-8
  properties, parent/children/application topology, state/relations/interfaces,
  Component geometry та Action metadata/DoAction. Реальний `libatspi` client
  знаходить `Tetra Studio` у desktop registry, читає кнопку `Зібрати` й виконує
  action, який повертається як Host event 19 з exact `Key`. `GrabFocus` і Web
  focus listener використовують окремий Host kind 21; Tetra застосовує focus
  лише через preventable default path із modal/focus-scope validation.
  `serialize_accessibility_payload_with_focus` проєктує runtime-owned focused
  key у TAX2 bit 32, який Linux повертає як `ATSPI_STATE_FOCUSED`; compiler-owned
  object лишається freestanding. Orca та reflow target journeys ще блокують
  закриття W08.
- `END_TO_END Web / INTEGRATION Linux W08 keyboard focus` — bounded focus traversal сортує доступні
  nodes за `tab_index` і stable scene order, пропускає hidden/disabled/outside
  focus/modal scopes та wrap-иться в обох напрямках. Web перехоплює native Tab,
  Linux canonicalize-ить evdev Tab `15 → 9`, а preventable key default виконує
  Tab/Shift+Tab через той самий runtime focus state. Morph не додає Tab stop
  nodes без resolved action. Browser mirror проєктує
  TAX2 focused bit у canvas `aria-activedescendant`, не забираючи native focus
  від keyboard/IME listener. Focus default ставить deferred rebuild при зміні
  key, а Studio declarative view переводить focused editor/command у Morph
  `state_focus`; real Chromium доводить різні focus pixels. Printable
  layout-aware XKB і focused Wayland Studio journey залишаються W06/W10 gate.
- `END_TO_END Web / INTEGRATION W08/W10 responsive Studio` — `WindowRuntime` тепер володіє
  validated logical width/height, 26.6 device scale і reducer-owned 16.16 text
  scale; canonical Host resize/scale events атомарно оновлюють matching window.
  Studio `view` більше не hardcode-ить 800×600: compact/medium/expanded і
  short-height geometry обчислюється з runtime metrics. Реальний template
  двічі commit-ить expanded та 320×640 compact scene; compact editor/tree/status
  лишаються у viewport, а 200% style має 28px text/40px line height і 48px bars.
  Native check/build/run, Web build/Node і affected scene/Morph suites зелені.
  Production reducer тепер перемикає 100%/200% через `Ctrl+Shift+T`; real
  Chromium 320×640 підтверджує нові pixels та canonical a11y bounds. Linux
  resize-driven 200% screenshot і Orca лишаються відкритими.
- `DONE W01 static Linux` — pinned HB 14.2.0 + FT 2.14.3 module list тепер
  повторно включається FreeType без include guard; compiler-owned shim надає
  bounded `strtol` і справжній SysV x86-64 `_setjmp/longjmp` для `cmap`
  validator. Two-pass GNU ld 2.46.0 розв'язує COMDAT groups, після чого
  fail-closed ELF canonicalizer локалізує internal globals, сортує symbols і
  remap-ить relocations. Дві повні генерації з різними temp roots дали
  byte-identical 698,680-byte ET_REL SHA `f05ba8c7...fd284d`, exact 4 exports і
  0 named undefined. Real pinned-font register/shape/raster/release E2E зелений;
  malformed `cmap` не виходить за status ABI; final executable має no dynamic
  section/`DT_NEEDED`.
- `LOCAL baseline closure` — loop scope cleanup тепер prune-ить лише orphaned
  resource metadata, зберігаючи metadata live aliases. Обидва колишні
  `flow fixed point did not converge` regressions, повний
  `compiler/internal/semantics` і повний `go test ./compiler` зелені без
  iteration-cap або diagnostic послаблень.
- `EVIDENCE checkpoint` — Stage 0 full `go test ./compiler` зелений без baseline
  exclusions. W01 affected buildnative/generator/buildruntime/runtimeabi/linker/
  lower/Web/semantics packages і top-level `compiler` зелені; real static
  pinned-font та malformed-cmap E2E зелені; `git diff --check` зелений. Web
  runtime, atomic publication та exhaustive Unicode line-break/bidi лишаються
  чинним W04 evidence; повний W04 closure записаний окремо нижче.
- `EVIDENCE W04 closure` — affected buildnative/buildruntime/runtimeabi/Web
  backend/runtime/surfaceassets packages, весь CLI package, усі compiler
  `TestSurfaceV2*`, narrow asset/font-pack/scene semantics, Node loader execution,
  SVG security/rollback, JSON/JS syntax і `git diff --check` зелені. Старий
  malformed JPEG fixture (`SOS before SOF`) замінено валідним pinned 2x2 sample;
  direct support-WASM regression окремо декодує всі три формати.
- `REVIEW previous checkpoint` — consolidated review не знайшов P0. Blocking findings для
  generic/runtime-object dynamic imports, unsupported layout semantics, legacy
  hit-test ambiguity, z/clips/effect completeness, glyph lifetime, damage bounds
  і Web peak budget виправлені та повторно підтверджені. Web atomic output set і
  native/Web status text ABI тепер реалізовані; static Linux functionality,
  reproducibility і W04 закриті. W05 лишається відкритим через renderer
  completeness, описану у closure matrix.
- `BRIDGE W02/W05/W06` — прибрати окремий `ComponentTree`, перенести DisplayList
  і damage у versioned host FramePacket, після чого під'єднати той самий CPU core
  до headless, persistent Wayland buffers і Web presentation.
- `DONE W11 templates/migration` — `tetra new surface-app` тепер генерує
  лише `minimal`, `dashboard`, `settings`, `studio` через static
  `init/update/view`, canonical `ResolvedScene` і Morph 2 recipes; старий v1 Go
  generator/metadata path видалено. Кожен template проходить `check`, native
  `build`/`run` та `wasm32-web build`. `tetra surface migrate --check` рекурсивно
  й без мутації source видає точні `path:line:column` diagnostics для Block/Morph
  v1, `ComponentTree`, manual framebuffer, `surface.legacy`, compatibility
  widgets і старих template names. Runtime Inspector, transactional hot reload,
  interaction screenshots remain W12; release stripping is verified.
- `DONE W11 canonical Inspector` — production `surface inspect` більше
  не реконструює v1 tree із JSON report: `--frame-packet` проходить строгий
  `surface2frame.Decode`, зберігає exact canonical records, UTF-8 node text,
  typed reference offsets, generation/metrics і packet SHA-256. Старий
  `--report` fail-closed із migration diagnostic. Historical v1 control-center
  self-check вилучено з production smoke list без повернення Morph compatibility;
  `tools/validators/surfaceinspector` і повний `cli/cmd/tetra` suite зелені.
- `DONE W11 reload contract` — static Surface app metadata тепер несе
  deterministic SHA-256 повного nested `State` type/slot layout; native/Web
  `BuildStats` і атомарний Web generation manifest зберігають schema/slot count.
  Caller-owned `lib.core.surface_reload` має double-bank state, monotonic
  tickets, exact-schema compatible copy, explicit changed-schema migration,
  reject/stale rollback і atomic generation commit. Live process/code/scene
  swap та ≤1s target evidence ще не реалізовані, тому це не hot-reload closure.
- `DONE W11 Inspector metadata/stripping` — canonical scene/frame format
  отримав optional exact UTF-8 source-location та typed token-provenance records;
  decoder перевіряє node/text ownership, position, token kind/layer і reserved
  words, а Inspector v2 показує їх напряму. Morph пише provenance лише з
  `recipe_flag_inspector_metadata`, release recipes не мають цього overhead.
  Static Surface app compiler hard-fail-ить Block v1, widgets, `ComponentTree`
  і manual `lib.core.draw`; чотири native release templates не містять Inspector
  або legacy symbols.
- `INTEGRATION W10 Studio state/editor` — `studio` template більше не двовузловий
  smoke: він commit-ить 11 canonical Morph 2 nodes для shell/panel, toolbar,
  activity rail, workspace tree, tabs, focused Unicode editor surface,
  diagnostics, status, command action і toast; typed reducer action змінює
  14-slot semantic `State` містить справжній caller-owned `text.TextModel`,
  workspace/theme/density/locale fields і palette state. Typed reducer виконує
  palette toggle, exact UTF-8 insertion, undo і redo; `view` бере bytes прямо з
  `TextModel`, а committed editor node звіряється з `"Привіт, Surface 👋"`.
  Прихований x64 sret buffer прибрав стару межу
  10 return slots без GC або packing у `Int`. Повна чотирьох-template matrix
  проходить native check/build/run і Web build, а Studio додатково виконується
  через emitted Web loader у Node. Persistence, Host-driven keyboard/IME editor
  trace, Inspector UI і pixels/a11y target trace все ще лишають W10 відкритим.
- `INTEGRATION W03/W10 typed action registry` — static app metadata тепер
  містить ordered action cases, payload slot counts, canonical route IDs
  (`event namespace`, `ordinal + 1`) і окремий SHA-256 action schema. Native
  BuildStats та atomic Web generation manifest публікують count/schema; Studio
  editor/button recipes використовують лише registry-valid IDs. Compiler-owned
  Host dispatcher injection і UTF-8 event payload construction ще відкриті.
- `INTEGRATION W03/W10 Host IME reducer route` — Studio тепер приймає canonical
  `TEV2` packet, fail-closed перевіряє UTF-8, копіює event text у owned typed
  `[]u8` action і проводить `composition_start/update/commit` через focused
  target route та `TextModel`. Route `UpdateResult` накопичує rebuild scope,
  reusable batch завершується, а dirty-only scheduler переходить із clean idle
  до одного requested frame. Morph recipes виправлено з помилкового
  capture-only mask на target phase; окремий regression доводить exact recipe
  action на committed scene. Додано bounded capacity-retry над реальним
  `wait_events`, canonical caller-owned UTF-8 window-spec builder і production
  `open_studio_window`, що проходить через trusted `window_create`. Linux/Web
  однаково відхиляють non-canonical packing, dirty padding, invalid UTF-8 та
  stale generated Host object. Additive epoch-checked `cancel_frame` повертає
  непредставлений mapping у reusable pool після renderer/resource failure і
  не дозволяє stale lease скасувати активний frame. Target-neutral scoped
  presenter створює mapping slice лише всередині canonical runtime function,
  виконує renderer і consume через present/cancel; app code не отримує unsafe
  slice, а Web policy має exact-function negative regression. Compiler-owned
  Web frame arena координується з exported heap cursor, bounded до 64 MiB,
  переживає memory growth і повторно використовує звільнені blocks. Реальний
  compiled Morph fixture проходить scene→layout→DisplayList→damage→presenter→
  dirty-rAF canvas та дає deterministic RGBA SHA-256 `f96bc3df…c47c7`.
  Той самий fixture тепер проходить real Wayland acquire→scoped mapping→CPU
  raster→present_damage→blocking wait→destroy. Mapping core call дозволений
  compiler-ом лише canonical presenter module, а stale/cancelled lease повертає
  null без послаблення загальних raw-memory guards. Studio native/Web містить
  production entry, але його повний packaged event/presenter lifecycle ще
  відкритий.
- `LOCAL W09 lazy policy` — backend-neutral caller-owned state machine тримає
  static/unproven frames на CPU, вимагає measured benefit streak для probe,
  обмежує promoted layers/cache і при device loss очищає GPU state перед CPU
  fallback без зміни scene/layout/effects. Vulkan/WebGPU renderer, shaders,
  presentation та equivalence ще відсутні; W09 не є integration backend.
- `LOCAL W12 provenance` — `tetra surface provenance` хешує exact source,
  packaged binary, dependency manifest, runtime trace, canonical scene,
  DisplayList Host section і presented frame; strict packet identity та всі 24
  Host hash words мають збігтися до atomic report commit. Mutated frame
  fail-closed зберігає попередній report. Clean-commit binding, real captures,
  perf/soak/Electron/human review і видалення v1 gates ще не виконані.
- `INTEGRATION W05/W10 mixed-font pixels` — `TextFrameBuilder` тепер обирає
  fallback на UAX #29 grapheme boundaries, shape-ить максимальні суміжні
  same-font segments і транзакційно створює кілька ordered runs для одного
  keyed node. DisplayList переносить 26.6 advances між runs. Compiler-owned
  Linux/Web bundle містить authenticated lazy 883,008-byte static Noto Emoji
  outline subset для emoji blocks/ZWJ/VS/keycaps/tags; `👩‍💻` static Linux
  shape/raster, Web generation,
  base+Arabic fixture та Studio `"Привіт, Surface 👋"` scene→glyph masks→
  DisplayList→CPU pixels проходять. Morph focus/overlay shadows виправлено на
  canonical outer flag `2`. Bounded real Wayland initial present/destroy також
  проходить; blocking compositor close і target accessibility/
  screenshots лишають W10 відкритим.
- `INTEGRATION W03/W10 close lifecycle` — Host close packet тепер незалежно
  від focus target-иться на canonical scene root, отримує target-phase system
  `ActionId` і доходить до `UpdateResult.quit`; generated Studio виконує цей
  exact drain/route/batch trace. Його reachability виявила Wasm lowering bug:
  попередні call arguments лишалися на operand stack під час `||`. Lowerer
  тепер spill/reload-ить усі arguments для branch-capable expression, focused
  regression і повна native/Web template matrix проходять. Browser `pagehide`
  тепер дає рівно один close step і повністю звільняє Host resources; real
  Wayland compositor close під час blocking wait ще відкритий.
- `INTEGRATION W06/W10 cooperative Web lifecycle` — wasm32 backend тепер
  lossless переносить explicit `@export` names і fail-closed відхиляє collision
  з `memory`/`tetra_main`/heap cursor. Studio зберігає scene, `TextModel`,
  layout/text/DisplayList/frame arenas і scheduler у Tetra module-global
  `StudioRuntime`; JavaScript лише коалесує browser events у один microtask.
  Host metrics word 11 розрізняє blocking Linux та cooperative Web. Реальний
  production 800×600 trace виконує `tetra_main`, український IME batch, один
  exported `tetra_surface_web_step`, дві focused TAX2 generations і другий
  partial-damage canvas frame з іншим SHA. PLIR тепер
  позначає allocation, записаний у поле `inout` aggregate, як escaping/heap,
  тому persistent runtime не може помилково втримати stack storage. Повний
  standalone `.surface.html` входить до атомарної hash-bound Web generation і
  не монтує legacy DOM UI. `pagehide` завершує Tetra-owned runtime зі status
  `1`, видаляє lifecycle listener, a11y mirror і canvas. Versioned `TS2S` state
  відновлюється при init і зберігається через bounded Linux/Web Host settings;
  Web storage переживає recreation bridge, Linux commit є atomic. Після
  incremental renderer/text роботи повний close test займає `8.467s` разом зі
  static build та двома CPU/WASM frames; warm IME step — `139.765ms`, canvas
  present — `1.535ms`. Це ще вище Web warm budget, тому performance лишається
  blocking gap W05/W09/W12, а не прихованим success claim.
- `INTEGRATION W00 compiler baseline repair` — historical Morph v1 приклади
  тепер є exact negative migration fixtures; leaf-granular ownership і
  cross-module actor imports синхронізовані з канонічними контрактами.
  Production privacy checker отримав global inter-SCC fixed point і зберігає
  while-body taint під secret-controlled condition. Повний
  `go test -p 4 ./compiler/... -count=1` пройшов без exclusions/retries;
  `compiler/tests/semantics` завершився за 599.458 с. Compiler baseline етапу 0
  закритий, а наступний bridge — persistent renderer workers та idle/wakeup.
- `INTEGRATION W04/W10 multiline keyboard editor` — focused Morph textbox
  приймає Host key packets для Backspace/Delete, grapheme navigation, Shift
  selection, Enter, undo/redo та command palette. Hard breaks не raster-яться
  як glyphs: text frame формує line offsets, а DisplayList baseline використовує
  line height. Mixed Ukrainian/Arabic regression, affected renderer slice і
  real Web IME→keyboard→three-frame trace проходять; `Ctrl/Cmd+A` також доходить
  через typed Action до grapheme-safe `TextModel` selection. Real Linux
  keyboard-only journey ще відкритий.
- `INTEGRATION W06/W10 bounded persistence` — Host ABI v2 тепер має exact
  seven-slot caller-owned settings channel із 64 KiB limit, fail-closed key
  validation, atomic mode-0600 Linux replacement і version-tagged Web origin
  storage. Studio транзакційно round-trip-ить `TS2S` editor/workspace/theme/
  density/locale state та зберігає його після reducer revision. Real Web
  IME→keyboard trace підтверджує changed pixels і persisted state hash. Цей
  trace також виявив і закрив загальний wasm bump-allocation alignment defect:
  typed allocation після odd-sized byte slice тепер 16-byte aligned.
- `INTEGRATION W10/W11 live Inspector` — caller-owned double-bank snapshot
  транзакційно захоплює canonical scene/layout/DisplayList/event/damage/cache/
  scheduler state. Studio відкриває Inspector через реальний LayoutBox hit,
  перебудовує scene і окремим reverse-paint picker шляхом вибирає навіть
  неінтерактивний workspace node `5:1`, не змінюючи звичайну semantic hit-test
  політику. Generated Studio, semantics/events і реальний Web interaction trace
  зелені. Панель allocation-free форматує реальні key/bounds/source/token/paint/
  a11y/event/damage/cache/frame значення з попередньої committed generation;
  bounded 16-sample timeline з chronological rotation/stale rejection також
  зелений. Release Linux/Web не містить Inspector payload, а runtime-owned
  controller прибрав devtool slots/cases з app schema (14 slots/19 actions).
  Live code swap is now verified; screenshot approval remains W12.
- `INTEGRATION W05/W10 incremental performance` — single-thread CPU path більше
  не replay-ить весь DisplayList для кожного tile; canonical visual bounds
  cull-ять команди, text+a11y diff dirty-ть glyphs, glyph runs зберігають exact
  mask extents, unchanged runs/masks reuse-яться між immutable generations, а
  закритий Inspector не capture-ить frame. Production Web damage зменшився з
  `608×448` до `192×64`, warm step — з `3208ms` до `139.765ms`; full affected
  renderer/text/frame/Morph suite пройшов за `169.532s`. Web ≤80ms, native
  persistent workers і фінальні low-tier gates ще відкриті.
- `INTEGRATION W06/W10 clipboard effects` — `Ctrl/Cmd+C/X/V` проходять через
  typed actions, deferred `UpdateResult.effects`, Host ABI v2 і той самий
  `TextModel` reducer. Production Web trace двічі записує exact
  `"Привіт, Surface 👋"` для Copy/Cut, а Paste відновлює pre-cut pixels;
  default `runTetra` тепер не губить clipboard/storage/settings hooks. Linux
  harness окремо підтверджує owned-source та external-offer FD protocol, а
  no-input Studio fail-иться `STATE` без мутації. Real focused Wayland Studio
  тепер копіює exact canonical multiline `TextModel` у `wl-paste`, приймає
  external Unicode `Зовнішній буфер 👋` від `wl-copy --paste-once` і показує
  exact результат у PID-bound AT-SPI editor.
- `INTEGRATION W11 Inspector timeline/release profile` — caller-owned
  16-sample ring зберігає generation/key/damage/frame counters; production Web
  action `12:1` відкриває 13-node Inspector, публікує formatted `history=` і
  штатно закривається. Exact overflow evidence збільшив bounded scene arena до
  8192 words. `core.surface_inspector_enabled()` fold-иться під час lowering,
  тому `--release` не містить panel/timeline payload, а dev path лишається
  повним. Transactional Web candidate тепер проходить real acquire/raster/
  present у detached root, атомарний swap і rollback для schema/malformed WASM.
  Runtime reload становить `894-973 ms`, але warm dev compile — `3899 ms`,
  тому повний source-to-frame gate і target screenshots ще відкриті.

- `HISTORICAL W11 Web candidate swap / incremental compile PARTIAL` — real
  emitted generations now expose Host `acquire→present` timestamps. Safe
  occlusion of a zero-blur shadow only where the following opaque rrect fully
  overwrites it reduced candidate swap from `1842.948 ms` (`1694.987 ms`
  raster) to `917.265–961.818 ms` (`764.336–782.626 ms` raster), while the
  complete CPU renderer fixture slice remained green. Executable optimizer
  builds omit unused textual before/after IR dumps but retain input/output
  verification, translation validation, proof checks and memory decisions;
  candidate compile fell from about `10.40 s` to `3.87 s`. Exact remaining
  phases are semantics `684 ms`, memory `1136 ms`, lowering/optimization
  `1885 ms`, so full edit→pixels remains `4.83 s` and requires real
  incremental memory/lowering reuse. This checkpoint is superseded by the
  later structural compile and current `496.472 ms` compile+reload closure.
- `END_TO_END W11 same-shape source edit` — compiler-owned dev session parses
  both generations, proves identical source structure outside one unique AST
  string expression, patches only the validated canonical WASM data segment
  and atomically publishes the complete generation. The real Studio label edit
  compiles in `32.913 ms`, reloads in `707.150 ms` and reaches candidate pixels
  in `740.063 ms` with 13 cache hits and zero recompiled modules. Structural,
  annotation, duplicate, comment, escaped and length-changing edits fail closed
  to the dependency-keyed incremental compiler. `tetra surface dev --watch`
  serves a no-store localhost generation, watches project/source/dependency
  roots, records rejected builds without replacing the active manifest and
  recovers on the next valid edit. Dev-only canonical string slots permit a
  length-changing label edit only when the replacement fits bounded slack and
  its `ptr,len` code reference is unique and LEB-width-stable; dense production
  objects reject this path. With exact row-span damage, a real Studio run
  measures `36.945 ms` patch/publish + `676.974 ms` candidate-first-frame
  reload = `713.919 ms`; the real manifest
  watcher path measures `671.437 ms`. General body-only module reuse is
  verified. Later structural Studio edit→pixels and transactional reload close
  W11; target screenshot approval remains W12.
- `END_TO_END W11 function-scoped scalar hot reload` — dev-only WASM now emits
  exact function/ordinal/immediate metadata and fixed-width signed `i32.const`
  slots. Source comparison accepts only one unambiguous numeric AST literal in
  one function; production modules have no patch metadata. The patcher verifies
  the recorded opcode/body bounds, updates both code and metadata for successive
  edits, and the real WebAssembly validator covers negative SLEB values. Two
  successive Studio `workspace_width` generations committed in `196 ms` and
  `60 ms` with `0/13` compiled/cache modules; a real browser accepted the
  resulting candidate at `320×640` with the canonical accessibility tree and
  no startup diagnostic. Arbitrary expression/body changes still fall through
  to the verified compiler and remain above the one-second W11 gate.
- `INTEGRATION W12 substitute removal` — the current truth scan is stored at
  `.workflow/surface-2/verification/W12-truth-reset-current.json`. The old
  report-driven `surface-inspect` executable can no longer reconstruct tree,
  paint or accessibility; its reconstruction API/helpers were deleted and the
  command fail-closes toward canonical frame/Host packets. The deterministic
  `surface-perf-smoke` hardcoded all observations and is now also fail-closed
  pending the pinned raw-sample runner. Five v1 release scripts also fail-close
  instead of writing current-derived goldens or procedural RGBA. Truth blockers
  fell from `14/6` entries/classes to `2/1`; source-filename-specific command
  generation was replaced by the generic snapshot-derived path. The later
  truthful-golden checkpoint physically removed Go scene enrichment, reduced
  the inventory to zero blockers, and added the validator-owned
  `internal/surface2golden` policy. Promotion remains ineligible because this
  implementation worktree is dirty and no clean-commit real-target bundle has
  received human approval.
- `END_TO_END W05 Web warm interaction` — after exact shadow and zero-stroke
  interior elision, the production Studio IME path performs real event routing,
  reducer/text/layout, `192×64` damage raster and changed canvas pixels in
  `53.593 ms`; the test now enforces the approved `≤80 ms` gate. Initial Web
  bootstrap remains `741.342 ms` in this Node/browser harness and stays an
  explicit W12 cold-start gap; native persistent workers/idle proof still keep
  W05 open.
- `INTEGRATION W05 exact damage spans` — multi-tile render no longer expands
  disjoint damage into one bounding rectangle. Canonical renderer coalesces
  only horizontally adjacent tiles on the same row, preserving untouched gaps
  while avoiding per-tile DisplayList replay. A focused regression keeps the
  middle 64px gap byte-exact; full renderer/frame slices pass. The real
  length-changing Studio reload improved to `713.919 ms` source→pixels and
  `497.851 ms` acquire→present. Persistent native threads and zero-idle wakeup
  evidence remain open.
- `END_TO_END W06/W10 responsive Web slice` — the generated browser canvas now
  follows its Surface root, canonical resize/scale packets update
  `WindowRuntime`, and a changed backing size forces exactly one full-damage
  frame before returning to incremental damage. Real `320×640` and `800×600`
  standalone-page captures show the same graphite Studio/Morph/CPU path; the
  automated resize trace proves a full `320×640` repaint. Warm Ukrainian IME
  remains `68.062 ms`, and incremental edit→candidate pixels is `712.410 ms`.
  The measured cold browser responsive present is still about `1.86 s`, so the
  final `≤150 ms` cold gate and human visual review remain open.
- `END_TO_END W05/W06 canonical first-frame dimensions` — synchronous CSS root
  measurement in browser `window_create` previously changed Host metrics before
  Tetra could present its already-built requested-size packet. A real browser
  exposed status `92` / `present:dimensions`; Node fixtures had hidden it.
  `window_create` now preserves the requested logical size for the first frame,
  while `ResizeObserver` delivers CSS size through the canonical resize event.
  Host/loader tests and a real compact `320×640` Studio canvas pass with no
  diagnostic; evidence image is
  `.workflow/surface-2/verification/W11-studio-web-compact.jpg`. Cold `≤150 ms`
  and the complete target/human screenshot matrix remain open.

- `INTEGRATION W05 packed opaque renderer` — the scoped Host frame mapping now
  has aligned byte and i32 views; fully opaque BGRA writes use one packed word,
  while partial AA/compositing stays byte-exact. Conservative clip containment
  and vertical/horizontal opaque rounded bands remove repeated coverage work
  without deleting radii, shadows or clips. Real settled compact profile
  improved from `render/total 278/348 ms` to `138/150 ms`; warm Ukrainian IME
  is `59.402 ms`. Full CPU renderer tests pass in `108.526 s` and the settled
  browser capture is unchanged. W05/W12 stay open because this is one
  responsive-frame sample, not pinned low-tier cold p95, 1280×800, idle or
  worker evidence. The same packed renderer lowers the real transactional
  length-changing edit→candidate frame to `620.350 ms` (`25.278 ms` compile,
  `595.072 ms` reload) while preserving state and first-frame-before-swap.

- `END_TO_END W03/W06 Web zero-idle` — after the production Studio first
  present, a real ten-second wall-clock idle interval records `0` frames, `0`
  application steps, `0` acquire/present boundaries and `0` pending rAF before
  or after. The focused real-runtime test passes in `14.746 s`; no acquire
  boundary also proves no idle Host frame allocation. Native persistent-worker
  sleep/wakeup and pinned low-tier CPU evidence still keep W05 open.

- `END_TO_END Web / INTEGRATION W05/W12 frame allocation telemetry` — the
  pinned Web text runtime now measures actual WASM memory-growth backing events,
  caches generation-bound HB/FT state and exposes the same caller-owned
  four-word snapshot ABI as Linux. The loader uses one persistent 16-byte copy
  buffer. Studio snapshots before view/layout/text; the canonical presenter
  closes the interval after raster and publishes MET2 allocation-valid only on
  a successful monotonic snapshot. Real warm changed Web frames report
  `flags=7`, `0 allocations`, `0 bytes`; the cold frame truthfully reports
  `2 / 131072`. The current 536-function frame closure still has zero compiler
  heap sites, and the freestanding Linux Host object has no undefined allocator
  boundary. Clean pinned multi-run/p95, focused Wayland MET2 and soak remain.

- `INTEGRATION W12 soak gate semantics` — the 30-minute analyzer no longer
  returns success for an over-budget run. A RED 3 MiB growth fixture previously
  printed `validated` and replaced output despite the 2 MiB limit; it now
  returns nonzero before atomic write, while valid 1 MiB growth remains green.
  Real clean-commit pinned 30-minute Studio samples are still required.
  Evidence: `.workflow/surface-2/verification/W12-soak-growth-fail-closed.md`.

- `INTEGRATION W12 paired budget semantics` — 30+30 clean comparison no
  longer succeeds when any required relative/absolute RSS, relative/absolute
  idle CPU or package-size budget is false. Failed budgets return nonzero with
  an exact list before atomic output; the existing passing fixture remains
  green. Real trusted same-hardware Surface/Electron runs remain open.
  The input inventory is now `pairs.v2`: all 60 relative raw.v2 files carry
  exact SHA-256 references checked before decode. A valid-in-isolation RSS edit
  and legacy filenames-only `pairs.v1` both fail before output replacement.
  Trusted `freeze-pairs` now discovers exactly 30+30 bounded raw.v2 files,
  revalidates clean paired/live identities, hashes bytes itself and publishes a
  new manifest atomically without overwrite. Comparison also requires the
  exact compiler-owned indented/newline canonical encoding, rejecting compact,
  reordered or duplicate-key substitutes.
  Evidence: `.workflow/surface-2/verification/W12-paired-budget-fail-closed.md`,
  `.workflow/surface-2/verification/W12-hash-bound-paired-manifest.md`.

- `INTEGRATION W12 paired action-trace artifact` — every raw Linux performance
  run now requires a bounded, strict, byte-canonical regular JSON artifact;
  the runner computes `action_trace_sha256` itself and requires its workload ID
  to match. The repo-owned Studio idle trace is
  `bf272876706fc008b2e39001799ad0040a99c756857589f180020f6845480de2`.
  Comparison
  rejects Surface/Electron pairs whose traces differ even when dataset, fonts,
  viewport, phase and environment match. The affected raw/comparison package
  passes. For the paired idle phase, the runner now acknowledges `3/3` only
  after the exact launch/wait-ready/wait-idle lifecycle survives the declared
  warmup and measured duration; incomplete evidence fails before comparison.
  Idle/soak evidence now requires a bounded canonical app-authored ready record
  before sampling begins; runner timing completes only the final wait step.
  Interactive evidence now embeds all five canonical steps and requires exact
  target-authored receipts for ready, `ctrl+p` presented, `escape` presented
  and close. Modified receipts or embedded steps fail before output. A rebuilt
  real release Surface Studio and default-GPU Electron 42.1.0 each completed
  the exact journey with natural exit through sampler SHA `76b86a23…`:
  Surface used one process / 17,215,488-byte peak RSS; Electron used at most ten
  processes / 739,328,000-byte peak RSS. Both manifests are dirty diagnostics,
  deliberately carry different pair IDs and cannot promote performance.
  Evidence:
  `.workflow/surface-2/verification/W12-paired-action-trace-identity.md`,
  `.workflow/surface-2/verification/W12-interactive-per-action-ack.md`,
  `.workflow/surface-2/verification/W12-surface-interactive-raw-v4.json`,
  `.workflow/surface-2/verification/W12-electron-interactive-default-gpu-v6-raw.json`.

- `INTEGRATION W12 Web latency budget semantics` — a valid identity-bound
  30-trace set can no longer succeed when cold, warm, input-to-present or
  frame-build+raster p95 exceeds its required budget. The command returns
  nonzero with every failed budget before replacing output; the passing trace
  fixture and the full performance package remain green. Real clean-commit
  low-tier browser runs remain open.
  Evidence: `.workflow/surface-2/verification/W12-web-latency-budget-fail-closed.md`.

- `INTEGRATION W12 package/executable identity` — raw evidence now proves the
  measured executable is the exact file package or a regular member of the
  hashed package directory. Paired comparison requires one stable executable
  and build-manifest identity per variant and rejects using the same binary as
  both Surface and Electron. Electron evidence now requires a dedicated
  canonical producer identity and bounded `electron-app/` source closure;
  generic Surface manifests fail closed in both raw sampling and comparison.
  The producer generated a verified manifest for the real cached Electron
  `42.1.0` Linux executable (`210087128` bytes,
  `6d2a2ce754b755637076692a502cd29165d80d1b773d5b5482f4bfccf76a2acf`).
  This provenance fixture is not app-shape/performance evidence; an equivalent
  packaged Studio workload and real 30+30 runs remain open.
  A trusted atomic package builder now safely extracts the pinned runtime,
  rejects traversal/symlink/duplicate/oversize inputs, copies an exact bounded
  app tree plus `NotoSans-UI.ttf`, preserves the Electron executable bit and
  refuses output replacement. A direct non-React parity Studio source now
  mirrors the canonical 1280×800 graphite rail/tree/editor/diagnostics/status
  topology and labels with sandboxed, context-isolated web preferences and no
  remote assets. The real 42.1.0 build contains 81 files / 316,690,850 bytes,
  six manifest source units and source-closure SHA
  `b18a3446a4f601463a8368e4df62d089eb90936891ba04fa83c7b406d58f2a49`.
  A diagnostic `--disable-gpu` launch produced a real niri window titled
  `Tetra Studio` at exactly 1280×800. The flag is an environment workaround
  for broken Wayland Vulkan/Mesa and is not fair performance evidence.
  The producer also re-hashes the complete package after the measured process;
  a real post-launch asset mutation now fails before replacing output.
  Embedded build-manifest identity is canonical-rehashed on capture and
  ingestion, so report edits cannot change VCS/source/output facts behind a
  stale SHA.
  Final paired comparison also re-hashes both live package trees and executable
  files before any ratio calculation, rejecting missing/stale captured artifacts.
  Evidence: `.workflow/surface-2/verification/W12-package-executable-binding.md`,
  `.workflow/surface-2/verification/W12-trusted-electron-manifest-producer.md`,
  `.workflow/surface-2/verification/W12-electron-studio-parity-package.md`,
  `.workflow/surface-2/verification/W12-target-action-ack.md`.

- `INTEGRATION W12 canonical build manifest` — verification now requires the
  exact byte-canonical compiler-owned `Marshal` form after schema validation.
  Unknown fields, alternate encodings and duplicate-field substitutes fail
  before release/binary/output decisions. Linux/Web CLI manifest producers,
  raw performance ingestion and their affected suites pass.
  Input is additionally limited to a non-symlink regular file of at most
  16 MiB before any JSON allocation or provenance decision.
  Evidence: `.workflow/surface-2/verification/W12-canonical-build-manifest.md`.

- `END_TO_END W06/W11 real Web initial viewport / PARTIAL target matrix` —
  Chromium device metrics are now installed before production navigation and
  the helper rejects any canvas backing size that differs from the real
  viewport. The Studio damage plan covers the canonical `1280x800@2x` maximum
  (1000 tiles), while its existing 8192-byte section buffer remains sufficient.
  Real `1280x800`, default `800x600`, and compact `320x640`/200%-text journeys
  pass; the expanded screenshot is current and crisp rather than a stretched
  `800x461` frame. This is not visual approval or a performance pass: the
  expanded interaction measured 33.8ms input-to-present and 14+15ms
  build/raster.
  Evidence: `.workflow/surface-2/verification/W06-W11-real-browser-initial-viewport.md`.

## Hard Constraints

- `END_TO_END W11 Web reload correctness / STRUCTURAL PERF PASS` — candidate
  generation uses an isolated presentation root, exact State schema gate and
  first-frame-before-swap commit. Schema/instantiate failures preserve active
  generation, root and persisted UTF-8 state. Real emitted-generation test
  passes. An explicit caller-owned incremental session reuses verified IR only
  for modules with unchanged source and public contracts; interface drift
  invalidates the whole world. The fail-closed same-shape data edit reaches
  pixels in `713.919 ms`; the same proven path also accepts bounded
  length-changing literals without adding slack to production objects. Live
  manifest polling reaches pixels in `671.437 ms`. This proves the approved
  gate for that edit class. Function-scoped unambiguous scalar code edits also
  pass successively in `196/60 ms` through dev-only exact metadata. This is not
  the structural substitute: the real arbitrary view-body edit independently
  compiles in `850.497–934.470 ms` across six consecutive runs. The full target
  screenshot matrix remains.

- Завжди спілкуватися з користувачем українською.
- Не торкатися dirty `main` і шести користувацьких dump deletions.
- Не використовувати destructive Git cleanup.
- Не використовувати `/tmp` для `GOCACHE`.
- Block залишається єдиним core UI primitive; widgets є Morph recipes.
- Не створювати другу design system поряд із Morph.
- Не називати mock, wrapper, screenshot, metadata або validator output
  реалізацією requested product path.
- Не заявляти Windows/macOS production support у цьому release scope.
- Не заявляти Electron/GPU/accessibility parity без real target evidence.
- Якщо одна й та сама реалізаційна гіпотеза провалилась двічі, записати blocker
  і змінити підхід, а не запускати третю косметичну варіацію.

## Verification Cadence

Під час wave implementation:

- focused unit/Tetra check;
- affected package test;
- `git diff --check`.

На wave checkpoint:

- affected integration tests;
- один consolidated review;
- `graphify update .` після implementation code;
- оновлення `## Current Progress` одним evidence рядком.

На final promotion:

- clean same-commit Linux/Web/headless evidence;
- real visual matrix і human beauty review;
- Unicode/IME/accessibility target tests;
- CPU/GPU equivalence;
- low-tier RAM/CPU/startup/input budgets;
- 30-minute soak;
- fair paired Electron comparison;
- повний provenance chain:

```text
source SHA
-> binary SHA
-> runtime trace
-> scene SHA
-> DisplayList SHA
-> frame SHA
```

## Done When

Status `DONE` дозволений лише коли:

- прямий Surface 2 pipeline працює на Linux і Web;
- Tetra Studio є реально інтерактивним;
- український і Unicode text правильні;
- idle не rebuild-ить, не raster-ить і не present-ить;
- CPU/GPU зберігають canonical appearance;
- accessibility bridges працюють;
- templates, Inspector і hot reload працюють;
- hard RAM/CPU/startup/latency gates пройдені;
- усі synthetic/manual promotion paths усунені або категорично заблоковані;
- provenance, visual review, soak і Electron comparison пройдені на одному
  clean commit;
- у delivery path немає mock, generated substitute, wrapper або unapproved
  shortcut.

Якщо будь-який пункт відсутній або не перевірений, фінальний статус має бути
`PARTIAL` або `BLOCKED` із точним residual gap.
