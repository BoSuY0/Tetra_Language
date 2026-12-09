# Tetra Language Brand Assets (SVG)

Canonical flat 2D vector logos for **Tetra Language (`T4`)** in a light green-blue
palette. The mark is built on a 60-degree modular grid from four flat geometric
segments representing the four core pillars of the language:

1. `#10b981` (Emerald) — explicit effects and green-path defaults
2. `#14b8a6` (Teal) — ownership, borrowing, and memory islands
3. `#0ea5e9` (Sky) — actors, tasks, and the execution kernel
4. `#2563eb` (Azure) — native execution, linker, and Surface UI

## Files

| Asset | ViewBox | Background | Usage |
| --- | --- | --- | --- |
| `tetra-logo-mark.svg` | `512x512` | Transparent | Primary 2D emblem |
| `tetra-logo-mark-light.svg` | `512x512` | Light card | Avatars, VS Code, app icons |
| `tetra-logo-mark-dark.svg` | `512x512` | Dark card | Dark-theme badges and decks |
| `tetra-logo-mono.svg` | `512x512` | Transparent | Monochrome (`currentColor`) UI |
| `tetra-logo-lockup.svg` | `980x340` | Transparent | Horizontal lockup (light UI) |
| `tetra-logo-lockup-dark.svg` | `980x340` | Transparent | Horizontal lockup (dark UI) |
| `tetra-logo-lockup-light.svg` | `1120x440` | Light card | Standalone framed logo banner |
| `tetra-favicon.svg` | `64x64` | Light `#f8fdff` | Browser favicon (`16px`/`32px`) |

## Theme-aware Markdown snippet

```html
<picture>
  <source media="(prefers-color-scheme: dark)"
    srcset="docs/assets/branding/tetra-logo-lockup-dark.svg">
  <img src="docs/assets/branding/tetra-logo-lockup.svg"
    alt="Tetra Language" width="280">
</picture>
```

## Tetradium Corporation (`tetradium/`)

Parent-organization flat 2D solid-color SVG suite sharing the exact four-color
Tetra palette (`#10b981`, `#14b8a6`, `#0ea5e9`, `#2563eb`) with zero gradients:

| Asset | ViewBox | Background | Usage |
| --- | --- | --- | --- |
| `tetradium/tetradium-logo-mark.svg` | `512x512` | Transparent | Primary 2D emblem |
| `tetradium/tetradium-logo-mark-light.svg` | `512x512` | Light `#f8fdff` | Light app/avatar icon |
| `tetradium/tetradium-logo-mark-dark.svg` | `512x512` | Dark `#0f172a` | Dark-theme icon |
| `tetradium/tetradium-logo-mono.svg` | `512x512` | Transparent | Monochrome (`currentColor`) |
| `tetradium/tetradium-logo-lockup.svg` | `1180x360` | Transparent | Horizontal lockup (light) |
| `tetradium/tetradium-logo-lockup-dark.svg` | `1180x360` | Transparent | Horizontal lockup (dark) |
| `tetradium/tetradium-logo-lockup-light.svg` | `1280x440` | Light card | Framed corporate card |
| `tetradium/tetradium-favicon.svg` | `64x64` | White `#ffffff` | Browser favicon |
