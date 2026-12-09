#!/usr/bin/env bash
set -euo pipefail

write_prod_claim_report() {
  local path="$1"
  local git_head="$2"
  local summary
  summary="Scoped Linux/web Surface production claim with explicit Electron, React, CSS, "
  summary+="GPU, accessibility, and cross-platform nonclaims."

  cat > "$path" <<JSON
{
  "schema":"tetra.surface.prod-claim.v1",
  "status":"pass",
  "claim_tier":"PROD_STABLE_SCOPED_LINUX_WEB_APP_UI",
  "scope":"surface-prod-scoped-linux-web",
  "summary":$(json_string "$summary"),
  "producer":"scripts/release/surface/prod-gate.sh",
  "git_head":$(json_string "$git_head"),
  "git_dirty":false,
  "runtime_dependency_policy":{
    "electron":false,
    "chromium_desktop_shell":false,
    "react_runtime":false,
    "dom_ui":false,
    "css_runtime":false,
    "user_js_app_logic":false,
    "platform_widgets":false
  },
  "capabilities":{
    "renderer":"software-rgba",
    "gpu_production":false,
    "cross_platform_desktop_parity":false,
    "accessibility_level":"scoped-platform-bridge-v1",
    "full_accessibility_parity":false
  },
  "supported_targets":[
    {
      "target":"headless",
      "support_level":"test-evidence",
      "evidence":"surface-release-v1/surface-headless-release.json"
    },
    {
      "target":"linux-x64",
      "support_level":"production",
      "evidence":"surface-release-v1/surface-linux-x64-release-window.json"
    },
    {
      "target":"wasm32-web",
      "support_level":"production",
      "evidence":"surface-release-v1/surface-wasm32-web-release-browser.json"
    }
  ],
  "unsupported_targets":["macos-x64","windows-x64","wasm32-wasi"],
  "nonclaims":[
    "not a broad Electron replacement",
    "not cross-platform desktop parity",
    "not GPU production rendering",
    "not full accessibility parity",
    "not a CSS cascade runtime"
  ],
  "target_host_evidence":[
    {
      "target":"linux-x64",
      "host":"linux-x64",
      "level":"target-host",
      "real_window":true,
      "native_input":true,
      "browser_canvas":false,
      "same_commit":true,
      "report":"surface-release-v1/surface-linux-x64-release-window.json"
    },
    {
      "target":"wasm32-web",
      "host":"chromium-linux",
      "level":"browser-canvas",
      "real_window":false,
      "native_input":false,
      "browser_canvas":true,
      "same_commit":true,
      "report":"surface-release-v1/surface-wasm32-web-release-browser.json"
    }
  ],
  "gate_evidence":[
    {
      "name":"surface release state",
      "status":"pass",
      "evidence":"scripts/release/surface/release-gate.sh"
    },
    {
      "name":"renderer backend decision gate",
      "status":"pass",
      "evidence":"tools/internal/repocmd/validate-surface-renderer-report"
    },
    {
      "name":"claim taxonomy negative fixtures",
      "status":"pass",
      "evidence":"tools/validators/surfaceprod/report_test.go"
    },
    {
      "name":"production CI release gate",
      "status":"pass",
      "evidence":"scripts/release/surface/prod-gate.sh"
    }
  ],
  "cases":[
    {
      "name":"fake electron/react/css replacement rejected",
      "kind":"negative",
      "ran":true,
      "pass":true
    },
    {
      "name":"fake cross-platform support rejected",
      "kind":"negative",
      "ran":true,
      "pass":true
    },
    {
      "name":"fake gpu production claim rejected",
      "kind":"negative",
      "ran":true,
      "pass":true
    },
    {
      "name":"gpu production without target-host backend reports rejected",
      "kind":"negative",
      "ran":true,
      "pass":true
    },
    {
      "name":"fake full accessibility parity rejected",
      "kind":"negative",
      "ran":true,
      "pass":true
    },
    {
      "name":"missing target-host evidence rejected",
      "kind":"negative",
      "ran":true,
      "pass":true
    }
  ]
}
JSON
}
