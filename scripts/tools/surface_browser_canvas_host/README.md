# Surface Browser Canvas Host Internals

This directory contains focused helper modules for
`scripts/tools/surface_browser_canvas_host.mjs`.

Keep the top-level MJS file as the canonical import path for release packages
and smoke runners. Helpers here are implementation details and are copied next
to the entry module when a standalone browser package is assembled.
