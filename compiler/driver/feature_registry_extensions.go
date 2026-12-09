package driver

func additionalFeatures() []FeatureInfo {
	return []FeatureInfo{
		{
			ID:     "stdlib.experimental-mirrors",
			Name:   "Standard-library compatibility mirrors",
			Status: FeatureStatusCurrent,
			Since:  "v0.4.0",
			Scope: ("production compatibility mirrors under lib.experimental.* " +
				"forward to lib.core.* modules for legacy source " +
				"compatibility"),
			Stability: ("current compatibility bridge; stable callers should import " +
				"lib.core.* directly, and no broader host API guarantee is " +
				"implied beyond the mirrored lib.core surface"),
			Docs: []string{
				"docs/spec/standard_library/stdlib.md",
				"docs/spec/standard_library/stdlib_naming_versioning.md",
				"docs/user/platform/standard_library_guide.md",
			},
		},
		{
			ID:     "language.enum-payload-match",
			Name:   "Enum payload constructors and exhaustive match/catch",
			Status: FeatureStatusCurrent,
			Since:  "v0.3.0",
			Scope: ("positional enum payload constructors and payload bindings " +
				"for match/catch/if-let, with exhaustive unguarded enum " +
				"match/catch coverage and stable diagnostics for arity, type," +
				" duplicate, default-order, and payload-syntax errors"),
			Stability: ("cross-module enum constructor/match paths and nested destructuring patterns " +
				"in match are checked and lowered; advanced ADT constructors, richer payload " +
				"algebra, and guard expansion remain future/post-v1"),
			Docs: []string{
				"docs/spec/core/current_supported_surface.md",
				"docs/spec/flow/flow_syntax_v1.md",
				"docs/spec/flow/v0_3_scope.md",
			},
		},
		{
			ID:     "language.protocol-bound-generics-static",
			Name:   "Static protocol-bound generics",
			Status: FeatureStatusCurrent,
			Since:  "v0.3.0",
			Scope: ("generic function type parameters with protocol bounds are " +
				"validated statically during monomorphization, including " +
				"same-module and cross-module impl conformance with " +
				"parameter ownership markers, requirement signature shape, " +
				"and visibility diagnostics"),
			Stability: ("calling protocol requirements through generic bounds specializes " +
				"to a concrete call; static calls do not use witness tables or dynamic dispatch"),
			Docs: []string{
				"docs/spec/core/current_supported_surface.md",
				"docs/spec/flow/v0_3_scope.md",
				"docs/spec/flow/flow_syntax_v1.md",
			},
		},
		{
			ID:     "ui.metadata-v1",
			Name:   "UI metadata v0.4.0 surface",
			Status: FeatureStatusCurrent,
			Since:  "v0.4.0",
			Scope: ("legacy metadata compatibility surface preserving the " +
				"production UI metadata contract for checked view/state " +
				"declarations, deterministic tetra.ui.v0.4.0 JSON, " +
				"browser-backed web command-dispatch runtime artifacts, " +
				"style metadata preview attributes, accessibility metadata " +
				"preview attributes, and native shell command-dispatch text " +
				"plus JSON trace sidecars with deterministic widget-tree " +
				"artifacts"),
			Stability: ("current metadata plus wasm32-web command dispatch covered " +
				"by post-v0.4 Web UI runtime smoke and native shell command " +
				"dispatch/widget-tree traces for lowered scalar state " +
				"operations; it is not the new Tetra Surface runtime, not " +
				"the pure-Tetra component model, and not a basis for new " +
				"Surface host claims; style and accessibility metadata are " +
				"preview attributes only, while executable Linux-x64 native " +
				"runtime evidence is tracked by ui.native-runtime"),
			Docs: []string{
				"docs/spec/core/current_supported_surface.md",
				"docs/spec/ui/ui_v1.md",
				"docs/spec/ui/ui_v0.4.0.md",
				"docs/spec/policy/v1_feature_status.md",
				"docs/user/surface/wasm_ui_guide.md",
			},
		},
		{
			ID:     "ui.toolkit-core",
			Name:   "UI Toolkit Core contract runtime",
			Status: FeatureStatusCurrent,
			Since:  "v0.4.0",
			Scope: ("production platform-independent UI Toolkit Core contract " +
				"for tetra.ui.toolkit.v1 with widget model, layout model, " +
				"style model, accessibility model, event model, state " +
				"binding model, widget tree construction, layout measurement " +
				"and placement, event dispatch, state binding/update, focus " +
				"traversal, timer/async command/redraw/error recovery " +
				"evidence, deterministic compiler .ui.toolkit.json emission, " +
				"and validator-gated runtime trace artifacts"),
			Stability: ("current toolkit core only; validators reject metadata-only, " +
				"preview-only, runtime-less, native-shell sidecar-only, " +
				"web-only, docs-only, build-only, fake/mock/placeholder " +
				"evidence, and this does not claim GTK/Qt/OS platform " +
				"backend production, Windows/macOS GUI production, or full " +
				"cross-platform UI"),
			Docs: []string{
				"docs/spec/core/current_supported_surface.md",
				"docs/spec/ui/ui_toolkit_core.md",
				"docs/spec/ui/ui_v0.4.0.md",
			},
		},
		{
			ID:     "ui.surface-core",
			Name:   "Tetra Surface core",
			Status: FeatureStatusCurrent,
			Since:  "surface-v1",
			Scope: ("surface-v1-linux-web current release scope: pure-Tetra UI, " +
				"tiny Surface Host ABI, software RGBA framebuffer " +
				"presentation, owned/copy-safe event and text buffers, " +
				"developer fast rebuild evidence through tetra surface dev, " +
				"static Surface inspector report evidence, and release " +
				"evidence for headless, linux-x64 real-window, and " +
				"wasm32-web browser-canvas targets"),
			Stability: ("current only for the bounded Surface v1 linux/web release " +
				"scope; macOS, Windows, wasm32-wasi UI, GPU rendering, " +
				"platform widgets, DOM/user-JS app logic, dynamic " +
				"trait-object widgets, witness-table component dispatch, and " +
				"rich text editor claims remain unsupported or future work"),
			Docs: []string{
				"docs/release/v1_0/v1_0_scope_decisions.md",
				"docs/spec/surface/surface_v1.md",
				"docs/user/surface/surface_guide.md",
				"docs/release/surface/surface_v1_release_contract.md",
				"docs/release/surface/surface_v1_release_notes.md",
				"docs/release/surface/surface_v1_release_audit.md",
			},
		},
		{
			ID:     "ui.surface-block-system",
			Name:   "Tetra Surface Block System",
			Status: FeatureStatusExperimental,
			Scope: ("Block-first Surface architecture implementation track with " +
				"`lib.core.block` data model support for Block as the core " +
				"Surface primitive for layout, paint, text, assets, " +
				"input/events, states, motion, and accessibility; existing " +
				"Button/Card/TextField-like helpers are " +
				"recipes/compatibility over Block rather than core widget " +
				"primitives; scoped `tetra.surface.block-system.gate.v1` " +
				"reports include `block_system.memory_budget` evidence under " +
				"reports/surface-block/p18-budget"),
			Stability: ("experimental and not current Surface v1 production support, " +
				"with same-commit target evidence for headless, linux-x64 " +
				"real-window, and wasm32-web browser-canvas Block-system " +
				"reports, validators, artifact hashes, and release-gate " +
				"integration; not production support and no production Block " +
				"claim, Electron, React, DOM, CSS runtime, user JavaScript, " +
				"Chromium, platform-native widget, GPU renderer, or " +
				"cross-platform desktop replacement claim is implied"),
			Docs: []string{
				"docs/spec/core/current_supported_surface.md",
				"docs/spec/surface/surface_v1.md",
				"docs/user/surface/surface_guide.md",
				"docs/user/reference/examples_index.md",
				"docs/release/surface/surface_v1_release_contract.md",
				"docs/release/surface/surface_v1_release_notes.md",
				"docs/release/surface/surface_v1_release_audit.md",
			},
		},
		{
			ID:     "ui.surface-morph-capsule",
			Name:   "Tetra Surface Morph Capsule",
			Status: FeatureStatusExperimental,
			Scope: ("experimental Morph Capsule authoring layer over the Surface " +
				"Block System; `lib.core.morph` defines scoped capsule " +
				"tokens, materials, seven affordances, state lenses, motion " +
				"presets, and eleven recipes that expand into Block graph " +
				"evidence for five " +
				"`examples/apps/surface/morph_core/surface_morph_*.tetra` " +
				"reference apps; the recipe layer expands into Block and " +
				"never promotes Button/Card/TextField-style helpers to core " +
				"primitives; `tetra.surface.morph.gate.v1` records " +
				"deterministic headless same-commit Morph reports plus " +
				"artifact hashes and validates " +
				"`tetra.surface.token-graph.contract.v1` scoped token graph " +
				"diagnostics plus P08 recipe expansion evidence"),
			Stability: ("experimental evidence layer and not Surface v1 production " +
				"support; Morph does not add core widget primitives, " +
				"platform widgets, CSS cascade, DOM app logic, " +
				"React/Electron runtime, GPU renderer, or cross-target " +
				"desktop replacement support"),
			Docs: []string{
				"docs/spec/surface/morph/surface_morph.md",
				"docs/spec/surface/surface_token_graph.md",
				"docs/spec/core/current_supported_surface.md",
				"docs/user/surface/surface_guide.md",
				"docs/user/reference/examples_index.md",
				"docs/user/surface/surface_morph_recipe_cookbook.md",
				"docs/user/platform/standard_library_guide.md",
				"docs/release/surface/surface_v1_release_contract.md",
				"docs/release/surface/surface_v1_release_notes.md",
			},
		},
		{
			ID:     "ui.surface-headless",
			Name:   "Headless Tetra Surface runtime",
			Status: FeatureStatusCurrent,
			Since:  "surface-v1",
			Scope: ("release-test target for deterministic Surface runtime, " +
				"text/input, toolkit, accessibility, artifact-hash, and " +
				"validator evidence under surface-v1-linux-web"),
			Stability: ("current as a release evidence target, not as an end-user " +
				"platform claim; reports are validated by strict Surface v1 " +
				"release validators and artifact hashes"),
			Docs: []string{
				"docs/spec/surface/surface_v1.md",
				"docs/user/surface/surface_guide.md",
				"docs/release/surface/surface_v1_release_contract.md",
			},
		},
		{
			ID:     "ui.surface-linux-x64",
			Name:   "Linux-x64 Tetra Surface host",
			Status: FeatureStatusCurrent,
			Since:  "surface-v1",
			Scope: ("current linux-x64-release-window-v1 Surface target using " +
				"Wayland shm RGBA real-window evidence, native event pump, " +
				"text input, clipboard, IME/composition trace, toolkit, " +
				"accessibility bridge evidence, linux-app-shell-subset-v1, " +
				"electron-feature-ledger-v1 rows for app menu, lifecycle, " +
				"multi-window, clipboard, IME, accessibility bridge, scoped " +
				"crash/error reporting adapters, and blocked-pass " +
				"dialog/file picker/notification/tray/deep-link nonclaims, " +
				"plus surface-security-permission-v1 default-deny " +
				"filesystem/network policy, capability-checked IPC/process " +
				"boundaries, scoped clipboard policy, local hashed " +
				"asset/font/image safety, surface-performance-budget-v1 " +
				"local " +
				"startup/frame/memory/cache/framebuffer/binary-size/CPU-proxy" +
				" evidence, and surface-dev-workflow-v1 fast rebuild " +
				"developer workflow evidence"),
			Stability: ("current only for the proven linux-x64 real-window release " +
				"path, bounded app-shell feature ledger, scoped security " +
				"permission model, local deterministic performance budget " +
				"report, and fast rebuild developer workflow; no GTK, Qt, " +
				"platform widget, metadata sidecar playback, macOS, Windows, " +
				"unrestricted filesystem/network, remote asset fetch, " +
				"tray/notification/file-picker/dialog support, official " +
				"benchmark result, unsupported Electron speed comparison, " +
				"hot reload, Electron dev server, React Fast Refresh, or " +
				"broad Electron shell parity claim is implied"),
			Docs: []string{
				"docs/spec/surface/surface_v1.md",
				"docs/user/surface/surface_guide.md",
				"docs/release/surface/surface_v1_release_contract.md",
			},
		},
		{
			ID:     "ui.surface-dev-workflow-v1",
			Name:   "Tetra Surface developer fast loop",
			Status: FeatureStatusCurrent,
			Since:  "surface-v1",
			Scope: ("`tetra surface dev` emits tetra.surface.dev-workflow.v1 / " +
				"surface-dev-workflow-v1 evidence for linux-x64 build-cache " +
				"fast rebuilds, including initial build, warm-cache rebuild, " +
				"token-change, recipe-change, source-change, source " +
				"diagnostics, and artifact hashes"),
			Stability: ("current developer workflow evidence only; the loop is " +
				"documented as fast rebuild and may require process restart; " +
				"it is not a hot reload, Electron dev server, React Fast " +
				"Refresh, DOM-authored app UI reload, or full IDE server " +
				"claim"),
			Docs: []string{
				"docs/spec/policy/cli_contracts.md",
				"docs/spec/surface/surface_v1.md",
				"docs/user/surface/surface_guide.md",
				"docs/release/surface/surface_v1_release_contract.md",
				"docs/release/surface/surface_v1_release_notes.md",
			},
		},
		{
			ID:     "ui.surface-inspector-v1",
			Name:   "Tetra Surface inspector",
			Status: FeatureStatusCurrent,
			Since:  "surface-v1",
			Scope: ("tools/cmd/surface-inspector emits " +
				"tetra.surface.inspector.v1 / surface-inspector-v1 static " +
				"tool reports from validated Surface runtime reports, " +
				"exposing Block tree, Morph tokens, layout, paint, " +
				"accessibility, event routes, focus state, perf counters, " +
				"source locations, hidden-state scan results, JSON evidence, " +
				"and optional static HTML report"),
			Stability: ("current inspector evidence only; it is a static report tool " +
				"and not browser devtools, React devtools, DOM runtime UI, " +
				"hidden app state, an interactive runtime inspector, or a " +
				"substitute for target-host accessibility evidence"),
			Docs: []string{
				"docs/spec/policy/cli_contracts.md",
				"docs/spec/surface/surface_v1.md",
				"docs/spec/core/current_supported_surface.md",
				"docs/user/surface/surface_guide.md",
				"docs/release/surface/surface_v1_release_contract.md",
				"docs/release/surface/surface_v1_release_notes.md",
				"docs/release/surface/surface_v1_release_audit.md",
			},
		},
		{
			ID:     "ui.surface-project-templates-v1",
			Name:   "Tetra Surface project templates",
			Status: FeatureStatusCurrent,
			Since:  "surface-v1",
			Scope: ("`tetra new surface-app --template <kind>` generates " +
				"Block/Morph Surface app projects for command palette, " +
				"settings, dashboard, editor shell, multi-window notes, and " +
				"web-canvas starts; surface-template-smoke-v1 evidence " +
				"checks, builds, runs, inspects, visually tests, and " +
				"packages generated app paths without React, Electron, " +
				"DOM-authored app UI trees, CSS runtime, user JavaScript app " +
				"logic, core widget primitives, or platform widgets"),
			Stability: ("current onboarding template evidence for the bounded " +
				"Surface v1 Linux/web scope; templates are not a broad " +
				"Electron/React/CSS replacement claim and do not promote " +
				"Morph beyond the validated experimental authoring layer " +
				"over Block"),
			Docs: []string{
				"docs/spec/policy/cli_contracts.md",
				"docs/spec/surface/surface_v1.md",
				"docs/spec/core/current_supported_surface.md",
				"docs/user/surface/surface_guide.md",
				"docs/user/surface/surface_cookbook.md",
				"docs/user/reference/examples_index.md",
				"docs/release/surface/surface_v1_release_contract.md",
				"docs/release/surface/surface_v1_release_notes.md",
			},
		},
		{
			ID:     "ui.surface-reference-app-suite-v1",
			Name:   "Tetra Surface reference app suite",
			Status: FeatureStatusCurrent,
			Since:  "surface-v1",
			Scope: ("surface-reference-app-suite-v1 evidence covers ten polished " +
				"Block/Morph reference app shapes: command palette, settings," +
				" dashboard, editor shell, file manager/list-detail, " +
				"dialog/notification, localized form, accessibility-heavy " +
				"form, multi-window notes, and widgets-to-Morph migration " +
				"compatibility. Each app compiles, runs, uses stable Morph " +
				"recipes that resolve to Block, and records headless, " +
				"linux-x64 real-window, and wasm32-web browser-canvas visual," +
				" interaction, accessibility, performance, token/theme, " +
				"layout, and artifact-hash evidence."),
			Stability: ("current product-shape evidence for the bounded Surface v1 " +
				"Linux/web scope; this is not a broad Electron shell parity " +
				"claim, not a React runtime, not a CSS cascade runtime, not " +
				"DOM-authored app UI, and widget compatibility is limited to " +
				"the migration example."),
			Docs: []string{
				"docs/spec/surface/surface_v1.md",
				"docs/spec/core/current_supported_surface.md",
				"docs/user/surface/surface_guide.md",
				"docs/user/reference/examples_index.md",
				"docs/release/surface/surface_v1_release_contract.md",
				"docs/release/surface/surface_v1_release_notes.md",
			},
		},
		{
			ID:     "ui.surface-packaging-v1",
			Name:   "Tetra Surface packaging and update story",
			Status: FeatureStatusCurrent,
			Since:  "surface-v1",
			Scope: ("surface-package-v1 evidence packages the command-palette " +
				"reference app and product-slice studio-shell flagship " +
				"source as linux-x64 and wasm32-web tar.gz artifacts, " +
				"records surface-app-package-v1 manifests, local asset " +
				"hashes, installed linux-x64 binary execution, web bundle " +
				"HTML/wasm/compiler-owned loader output, and a hash-pinned " +
				"update channel manifest"),
			Stability: ("current packaging evidence for the bounded Surface v1 " +
				"Linux/web scope; signing, notarization, automatic runtime " +
				"update, network update, Electron runtime, React runtime, " +
				"CSS cascade runtime, DOM-authored app UI tree, remote asset " +
				"fetch, and user JavaScript app logic remain explicit " +
				"nonclaims"),
			Docs: []string{
				"docs/spec/surface/surface_v1.md",
				"docs/spec/core/current_supported_surface.md",
				"docs/user/surface/surface_guide.md",
				"docs/release/surface/surface_v1_release_contract.md",
				"docs/release/surface/surface_v1_release_notes.md",
			},
		},
		{
			ID:     "ui.surface-crash-reporting-v1",
			Name:   "Tetra Surface crash recovery and error reporting",
			Status: FeatureStatusCurrent,
			Since:  "surface-v1",
			Scope: ("surface-crash-report-v1 evidence records bounded linux-x64 " +
				"command failure, host crash diagnostic capture, local " +
				"ring-buffer trace/log collection, redacted " +
				"tetra.surface.diagnostic.v1 artifacts, and scoped " +
				"restart/recovery evidence for the command-palette reference " +
				"app"),
			Stability: ("current diagnostic evidence for the bounded Surface v1 " +
				"Linux/web scope; diagnostics are local-only and redacted, " +
				"and validators reject user data leaks, network upload, " +
				"docs-only crash claims, Electron crash reporter dependency, " +
				"and restart claims without before/report/after evidence"),
			Docs: []string{
				"docs/spec/surface/surface_v1.md",
				"docs/spec/core/current_supported_surface.md",
				"docs/user/surface/surface_guide.md",
				"docs/release/surface/surface_v1_release_contract.md",
				"docs/release/surface/surface_v1_release_notes.md",
			},
		},
		{
			ID:     "ui.surface-i18n-v1",
			Name:   "Tetra Surface internationalization and localization",
			Status: FeatureStatusCurrent,
			Since:  "surface-v1",
			Scope: ("surface-i18n-v1 evidence records bounded string tables, " +
				"locale selection, fallback from uk-UA to en-US, missing-key " +
				"diagnostics, deterministic formatting hooks, localized-form " +
				"reference app execution, and RTL placeholder nonclaim " +
				"evidence"),
			Stability: ("current localization evidence for the bounded Surface v1 " +
				"Linux/web scope; it is not full ICU, full bidi shaping, RTL " +
				"production text layout, platform locale dependency, " +
				"third-party intl runtime, or a general Unicode text engine " +
				"claim"),
			Docs: []string{
				"docs/spec/surface/surface_v1.md",
				"docs/spec/core/current_supported_surface.md",
				"docs/user/surface/surface_guide.md",
				"docs/release/surface/surface_v1_release_contract.md",
				"docs/release/surface/surface_v1_release_notes.md",
			},
		},
		{
			ID:     "ui.surface-widget-migration-v1",
			Name:   "Tetra Surface widget migration compatibility",
			Status: FeatureStatusCurrent,
			Since:  "surface-v1",
			Scope: ("surface-widget-migration-v1 evidence keeps lib.core.widgets " +
				"supported as a Surface v1 compatibility layer, records the " +
				"exact release widget set, proves Panel/Button/TextBox " +
				"equivalence rows against Morph recipes that resolve to " +
				"Block, runs the migration reference app, and records Block " +
				"as the only core primitive"),
			Stability: ("current migration evidence for the bounded Surface v1 " +
				"Linux/web scope; it is not a future core widget primitive " +
				"promotion, not a breaking API change, not a docs-only " +
				"migration claim, and not a platform toolkit/runtime claim"),
			Docs: []string{
				"docs/spec/surface/surface_v1.md",
				"docs/spec/core/current_supported_surface.md",
				"docs/user/surface/surface_guide.md",
				"docs/release/surface/surface_v1_release_contract.md",
				"docs/release/surface/surface_v1_release_notes.md",
			},
		},
		{
			ID:     "ui.surface-web-wasm",
			Name:   "WASM web Tetra Surface",
			Status: FeatureStatusCurrent,
			Since:  "surface-v1",
			Scope: ("current wasm32-web-browser-canvas-release-v1 Surface target " +
				"with compiler-owned browser boot, DOM host canvas only, " +
				"browser canvas RGBA presentation/readback, browser input, " +
				"clipboard, composition, accessibility snapshot, " +
				"accessibility mirror evidence, and " +
				"tetra.surface.browser-surface.v1 report evidence"),
			Stability: ("current only for pure-Tetra apps running through the tiny " +
				"Surface Host ABI; DOM-authored app UI trees, React, user " +
				"JavaScript app logic, metadata-only UI sidecars, Node-only " +
				"promotion, and arbitrary browser widget claims are rejected " +
				"by validators"),
			Docs: []string{
				"docs/spec/surface/surface_v1.md",
				"docs/user/surface/surface_guide.md",
				"docs/release/surface/surface_v1_release_contract.md",
			},
		},
		{
			ID:     "ui.surface-component-model",
			Name:   "Tetra Surface component model",
			Status: FeatureStatusCurrent,
			Since:  "surface-v1",
			Scope: ("component-tree-api release subset where ordinary Tetra " +
				"structs use `lib.core.component`, helper-owned parent/child " +
				"links, stable ids, layout helpers, hit testing, focus " +
				"routing, root-to-leaf dispatch paths, and no manual " +
				"app-side tree bookkeeping"),
			Stability: ("current for the static release subset only; dynamic " +
				"trait-object child lists, witness-table component dispatch, " +
				"arbitrary reactive frameworks, and platform-native " +
				"component trees remain future work"),
			Docs: []string{
				"docs/spec/surface/surface_v1.md",
				"docs/user/surface/surface_guide.md",
				"docs/release/surface/surface_v1_release_contract.md",
			},
		},
		{
			ID:     "ui.surface-toolkit-v1",
			Name:   "Tetra Surface toolkit v1",
			Status: FeatureStatusCurrent,
			Since:  "surface-v1",
			Scope: ("production-widgets-v1 release subset in `lib.core.widgets`: " +
				"Text, Label, StatusText, Button, TextBox, Checkbox, Row, " +
				"Column, Panel, Stack, Scroll, and Spacer over the " +
				"ComponentTree helper API"),
			Stability: ("current for the release widget subset with owned/copy-safe " +
				"state and no magical widgets, platform widgets, DOM UI, " +
				"user JS, or demo-local widget structs; broader widget " +
				"libraries remain post-release work"),
			Docs: []string{
				"docs/spec/surface/surface_v1.md",
				"docs/user/surface/surface_guide.md",
				"docs/user/reference/examples_index.md",
				"docs/release/surface/surface_v1_release_notes.md",
			},
		},
		{
			ID:     "ui.surface-text-input-v1",
			Name:   "Tetra Surface text/input v1",
			Status: FeatureStatusCurrent,
			Since:  "surface-v1",
			Scope: ("production-text-input-v1 baseline covering UTF-8 byte " +
				"storage, invalid UTF-8 rejection, multiline byte storage, " +
				"caret, selection, selection clipboard transfer, clipboard " +
				"read/write, IME/composition trace, focused TextBox routing, " +
				"host-boundary copy semantics, settings/editor reference " +
				"traces, and scoped shaping-plan evidence"),
			Stability: ("current for the bounded Surface v1 text/input baseline; " +
				"full rich text, full bidi shaping, grapheme-cluster caret " +
				"movement, IDE-grade editing, arbitrary native text controls," +
				" and full Unicode editor semantics remain unsupported in " +
				"this release"),
			Docs: []string{
				"docs/spec/surface/surface_v1.md",
				"docs/user/surface/surface_guide.md",
				"docs/user/reference/examples_index.md",
				"docs/release/surface/surface_v1_release_notes.md",
			},
		},
		{
			ID:     "ui.surface-accessibility-v1",
			Name:   "Tetra Surface accessibility v1",
			Status: FeatureStatusCurrent,
			Since:  "surface-v1",
			Scope: ("platform-bridge-v1 accessibility for supported targets: " +
				"metadata tree exported through the Linux accessibility " +
				"bridge/probe path and wasm32-web browser accessibility " +
				"snapshot/mirror"),
			Stability: ("current for supported targets only; metadata-only reports, " +
				"DOM/ARIA claims without compiler-owned mirror evidence, " +
				"screen-reader claims, macOS/Windows accessibility, and full " +
				"AT-SPI claims remain unsupported without separate proof"),
			Docs: []string{
				"docs/spec/surface/surface_v1.md",
				"docs/user/surface/surface_guide.md",
				"docs/user/reference/examples_index.md",
				"docs/release/surface/surface_v1_release_notes.md",
			},
		},
		{
			ID:     "ui.surface-minimal-toolkit",
			Name:   "Tetra Surface minimal widget toolkit",
			Status: FeatureStatusExperimental,
			Scope: ("historical minimal-widgets-v1 evidence absorbed by " +
				"ui.surface-toolkit-v1; retained for backward report " +
				"references and regression evidence"),
			Stability: ("absorbed by ui.surface-toolkit-v1 and not a public current " +
				"release API; reports remain experimental historical " +
				"evidence and must not claim production toolkit support"),
			Docs: []string{
				"docs/spec/surface/surface_v1.md",
				"docs/user/surface/surface_guide.md",
				"docs/user/reference/examples_index.md",
			},
		},
		{
			ID:     "ui.surface-toolkit-reuse-v1",
			Name:   "Tetra Surface toolkit reuse v1",
			Status: FeatureStatusExperimental,
			Scope: ("historical toolkit-reuse-v1 multi-form evidence absorbed by " +
				"ui.surface-toolkit-v1; retained for backward report " +
				"references and regression evidence"),
			Stability: ("absorbed by ui.surface-toolkit-v1 and not a public current " +
				"release API; reports remain experimental historical " +
				"evidence and must not claim production toolkit support"),
			Docs: []string{
				"docs/spec/surface/surface_v1.md",
				"docs/user/surface/surface_guide.md",
				"docs/user/reference/examples_index.md",
			},
		},
		{
			ID:     "ui.surface-accessibility-metadata-tree-v1",
			Name:   "Tetra Surface accessibility metadata tree v1",
			Status: FeatureStatusExperimental,
			Scope: ("internal layer under ui.surface-accessibility-v1; retained " +
				"as historical metadata-tree evidence for roles, labels, " +
				"values, states, bounds, relationships, focus order, reading " +
				"order, actions, snapshots, and status updates"),
			Stability: ("internal layer under ui.surface-accessibility-v1 and not a " +
				"public production accessibility claim by itself; " +
				"metadata-only evidence must not claim platform " +
				"accessibility, DOM/ARIA, screen-reader, or full AT-SPI " +
				"support"),
			Docs: []string{
				"docs/spec/surface/surface_v1.md",
				"docs/user/surface/surface_guide.md",
				"docs/user/reference/examples_index.md",
			},
		},
		{
			ID:     "ui.surface-macos-x64",
			Name:   "macOS Surface host",
			Status: FeatureStatusUnsupported,
			Scope: ("unsupported for Surface v1; no production target evidence " +
				"exists for macOS real-window Surface; " +
				"tetra.surface.target-host-status.v1 records UNSUPPORTED " +
				"nonclaim evidence"),
			Stability: ("no production target evidence in surface-v1-linux-web and " +
				"no current macOS Surface support claim; build-only macOS " +
				"artifacts do not promote Surface runtime support"),
			Docs: []string{
				"docs/spec/surface/surface_v1.md",
				"docs/release/surface/surface_v1_release_contract.md",
			},
		},
		{
			ID:     "ui.surface-windows-x64",
			Name:   "Windows Surface host",
			Status: FeatureStatusUnsupported,
			Scope: ("unsupported for Surface v1; no production target evidence " +
				"exists for Windows real-window Surface; " +
				"tetra.surface.target-host-status.v1 records UNSUPPORTED " +
				"nonclaim evidence"),
			Stability: ("no production target evidence in surface-v1-linux-web and " +
				"no current Windows Surface support claim; build-only " +
				"Windows artifacts do not promote Surface runtime support"),
			Docs: []string{
				"docs/spec/surface/surface_v1.md",
				"docs/release/surface/surface_v1_release_contract.md",
			},
		},
		{
			ID:     "ui.surface-wasm32-wasi",
			Name:   "WASI Surface UI runtime",
			Status: FeatureStatusUnsupported,
			Scope: ("unsupported for Surface v1; wasm32-wasi has no Surface UI " +
				"runtime production target evidence"),
			Stability: ("no production target evidence in surface-v1-linux-web and " +
				"no current wasm32-wasi Surface UI support claim"),
			Docs: []string{
				"docs/spec/surface/surface_v1.md",
				"docs/release/surface/surface_v1_release_contract.md",
			},
		},
		{
			ID:     "wasm.runtime-execution",
			Name:   "WASM runtime execution",
			Status: FeatureStatusCurrent,
			Since:  "v0.4.0",
			Scope: ("production WASI runner execution through wasmtime or the " +
				"Node WASI fallback plus browser-backed wasm32-web execution " +
				"through discovered Chromium-compatible runners"),
			Stability: ("current runner-backed WASM runtime support with explicit " +
				"missing-runner diagnostics; browser UI command dispatch " +
				"evidence remains separated from Linux-x64 native UI runtime " +
				"evidence"),
			Docs: []string{
				"docs/spec/core/current_supported_surface.md",
				"docs/backend/wasm_backend_plan.md",
				"docs/user/surface/wasm_ui_guide.md",
			},
		},
		{
			ID:     "compiler.full-v1-feature-ledger",
			Name:   "Executable full-v1 feature ledger",
			Status: FeatureStatusExperimental,
			Scope: ("docs/contracts/compiler/full-v1-feature-ledger.v1.json is the " +
				"machine-readable projection of " +
				"docs/schemas/release/v1-scope.v1.json, with exact owner, " +
				"source, command, artifact, target-tier, and residual-nonclaim " +
				"bindings for every typed v1 scope row"),
			Stability: ("enumeration and command binding only; every row remains " +
				"OPEN until its successor evidence is accepted, and the ledger " +
				"does not promote language.full-v1-guarantees"),
			Docs: []string{
				"docs/spec/flow/v1_scope.md",
			},
		},
		{
			ID:        "language.full-v1-guarantees",
			Name:      "Full v1.0 language guarantees",
			Status:    FeatureStatusPlanned,
			Scope:     "complete v1.0 release contract after mandatory release-gate evidence",
			Stability: "future label while repository remains on the v0.4.0 profile",
			Docs: []string{
				"docs/release/v1_0/v1_0_scope_decisions.md",
				"docs/spec/core/current_supported_surface.md",
				"docs/spec/flow/v1_scope.md",
			},
		},
		{
			ID:     "language.full-first-class-callables",
			Name:   "Full first-class callable/function-value semantics",
			Status: FeatureStatusCurrent,
			Since:  "v0.4.0",
			Scope: ("production first-class callable/function-value semantics " +
				"for safe by-value captures: the bounded fnptr fast path " +
				"remains for up to eight environment slots, and larger " +
				"immutable Int/Bool/String/simple-aggregate captures use a " +
				"fixed 4-slot callable handle for local storage, mutable " +
				"local reassignment, returns, same-module global snapshots, " +
				"struct fields, enum payloads, synchronous callback " +
				"arguments, cross-module returned values, aliases, generated " +
				".t4i function-typed parameter local-alias return metadata, " +
				"and generated .t4i metadata"),
			Stability: ("current v0.4.0 safe-capture model with explicit escape " +
				"classification and stable JSON diagnostics for mutable " +
				"by-reference captures including callable mutable-capture " +
				"global-escape and callable mutable-capture heap-escape, " +
				"callable pointer/resource capture escape, function-typed " +
				"storage/return unsupported capture rejection, captured " +
				"callable/function-typed parameter global-storage escape, " +
				"unsupported function-value escape outside the fnptr ABI, " +
				"unsupported function-value call, capturing closure raw-ptr " +
				"escape, captured closure explicit type-arg rejection, " +
				"function-typed explicit type-arg rejection, generic closure " +
				"capture and generic callback-closure capture rejection, " +
				"generic closure pointer/direct-call rejection, " +
				"thread-boundary callable escape, imported mutable " +
				"function-typed global boundary, imported mutable " +
				"global-data ABI gaps, and unsupported dynamic/generic " +
				"callable movement"),
			Docs: []string{
				"docs/spec/core/current_supported_surface.md",
				"docs/spec/policy/v1_feature_status.md",
				"docs/release/v0_4/v0_4_0_callable_evidence_map.md",
			},
		},
		{
			ID:     "eco.distributed-network",
			Name:   "Distributed EcoNet and production publishing",
			Status: FeatureStatusPostV1,
			Scope: ("distributed EcoNet, production TetraHub publishing, global " +
				"trust scoring, proof-carrying capsules"),
			Stability: "deferred post-v1 unless explicitly promoted",
			Docs: []string{
				"docs/release/v1_0/v1_0_scope_decisions.md",
				"docs/spec/core/current_supported_surface.md",
				"docs/release/policy/post_v1_promotion_checklist.md",
			},
		},
		{
			ID:     "actors.distributed-runtime",
			Name:   "Distributed actor runtime for Linux x64",
			Status: FeatureStatusCurrent,
			Since:  "v0.4.0",
			Scope: ("production Linux-x64 distributed actor runtime path with " +
				"actornet loopback TCP broker, distributed node identity, " +
				"remote actor handles, network mailbox send/receive for i32, " +
				"tagged, and typed frames, missing-node failure/status " +
				"propagation, compatibility with existing task cancel/join " +
				"handles, and scoped actor runtime foundation gate evidence " +
				"through tetra.actor.production_foundation.v1"),
			Stability: ("current Linux-x64 runtime/lowering slice with executable " +
				"tetra.actors.distributed-runtime.v1 smoke evidence, " +
				"tetra.actor.production_foundation.v1 gate evidence from " +
				"actor-runtime-foundation-linux-x64-gate.sh, and strict " +
				"validator rejection for transport-only or fake reports; " +
				"non-Linux-x64 targets, non-Linux distributed runtime, " +
				"distributed zero-copy transfer, cluster membership, " +
				"reconnect/retry production, formal race proof, " +
				"multi-threaded scheduling, and broader " +
				"structured-concurrency guarantees remain outside this claim"),
			Docs: []string{
				"docs/release/v1_0/v1_0_scope_decisions.md",
				"docs/spec/core/current_supported_surface.md",
				"docs/spec/runtime/actors.md",
				"docs/user/platform/async_actors_guide.md",
				"docs/design/actor_region_transfer.md",
				"docs/audits/runtime/actors/actor-runtime-production-boundary-v1.md",
				"docs/checklists/actors_linux_smoke.md",
				"docs/checklists/actors_platform_smoke.md",
			},
		},
		{
			ID:     "ui.native-runtime",
			Name:   "Linux-x64 native UI runtime",
			Status: FeatureStatusCurrent,
			Since:  "v0.4.0",
			Scope: ("production Linux-x64 native UI runtime path that loads the " +
				"checked tetra.ui.v0.4.0/native-shell widget tree, creates " +
				"native runtime widget instances with IDs, hierarchy, bounds," +
				" text/value, enabled, and visible state, dispatches " +
				"click/activate events to lowered command operations, " +
				"propagates state and widget updates, records lifecycle " +
				"close, and reports negative invalid widget, malformed " +
				"metadata, unsupported event, and command failure cases"),
			Stability: ("current Linux-x64 deterministic native runtime slice with " +
				"executable tetra.ui.native-runtime.v1 smoke evidence and " +
				"strict validator rejection for metadata-only, web-only, " +
				"native-shell sidecar-only, fake, mock, or placeholder " +
				"evidence; macOS/Windows, GTK/Qt/OS widget backend claims, " +
				"platform accessibility integration, and broad " +
				"input/change/focus behavior remain outside this claim until " +
				"host-native reports exist"),
			Docs: []string{
				"docs/spec/core/current_supported_surface.md",
				"docs/spec/ui/ui_v1.md",
				"docs/spec/ui/ui_v0.4.0.md",
				"docs/user/surface/wasm_ui_guide.md",
			},
		},
		{
			ID:     "ui.platform-runtime",
			Name:   "Cross-platform UI runtime promotion gate",
			Status: FeatureStatusExperimental,
			Since:  "v0.4.0",
			Scope: ("tetra.ui.platform-runtime.v1 full-platform UI runtime " +
				"promotion gate for Linux, Windows, macOS, and Web evidence; " +
				"Windows/macOS require real Windows/macOS target-host " +
				"reports before they can count as production UI runtime " +
				"targets"),
			Stability: ("not production until the full-platform UI runtime promotion " +
				"gate passes with real Windows/macOS target-host reports and " +
				"rejects metadata-only, runtime-less, build-only, " +
				"sidecar-only, fake/mock/placeholder, and startup_failure " +
				"evidence as blockers rather than platform runtime proof"),
			Docs: []string{
				"docs/spec/core/current_supported_surface.md",
				"docs/spec/ui/ui_v1.md",
				"docs/user/surface/wasm_ui_guide.md",
			},
		},
	}
}
