package cmd

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func assertSurfaceMinimalScaffold(t *testing.T, appDir, target, sourceText string) {
	t.Helper()
	for _, rel := range []string{
		"Capsule.t4",
		"src/main.tetra",
		"surface-template.json",
		"README.md",
	} {
		if _, err := os.Stat(filepath.Join(appDir, filepath.FromSlash(rel))); err != nil {
			t.Fatalf("expected scaffold file %s: %v", rel, err)
		}
	}
	capsuleRaw, err := os.ReadFile(filepath.Join(appDir, "Capsule.t4"))
	if err != nil {
		t.Fatal(err)
	}
	capsuleText := string(capsuleRaw)
	for _, want := range []string{
		`capsule PaletteDesk:`,
		`id "tetra://surface-apps/palettedesk"`,
		`entry "src/main.tetra"`,
		`source "src"`,
		`target "` + target + `"`,
		`target "wasm32-web"`,
	} {
		if !strings.Contains(capsuleText, want) {
			t.Fatalf("Capsule.t4 missing %q:\n%s", want, capsuleText)
		}
	}
	for _, want := range []string{
		"func init() -> State",
		"func update(state: inout State, action: Action) -> scene.UpdateResult",
		"func view(state: borrow State, window: inout scene.WindowRuntime) -> Int",
	} {
		if !strings.Contains(sourceText, want) {
			t.Fatalf("src/main.tetra missing %q:\n%s", want, sourceText)
		}
	}
}

func TestNewSurfaceAppGeneratesSurface2Minimal(t *testing.T) {
	t.Parallel()
	testNewSurfaceAppSurface2Template(t, "minimal")
}

func TestNewSurfaceAppGeneratesSurface2Dashboard(t *testing.T) {
	t.Parallel()
	testNewSurfaceAppSurface2Template(t, "dashboard")
}

func TestNewSurfaceAppGeneratesSurface2Settings(t *testing.T) {
	t.Parallel()
	testNewSurfaceAppSurface2Template(t, "settings")
}

func TestNewSurfaceAppGeneratesSurface2Studio(t *testing.T) {
	t.Parallel()
	testNewSurfaceAppSurface2Template(t, "studio")
}

func testNewSurfaceAppSurface2Template(t *testing.T, kind string) {
	t.Helper()
	target, supported := hostTarget()
	if !supported && kind != "studio" {
		t.Skip("host target unsupported")
	}
	dir := t.TempDir()
	appDir := filepath.Join(dir, "Surface"+strings.ReplaceAll(kind, "-", ""))
	if kind == "minimal" {
		appDir = filepath.Join(dir, "PaletteDesk")
	}
	var stdout, stderr bytes.Buffer
	code := runCLI(
		[]string{"new", "surface-app", "--template", kind, appDir},
		&stdout,
		&stderr,
	)
	if code != 0 {
		t.Fatalf(
			"new surface-app %s exit code = %d, stdout=%q stderr=%q",
			kind,
			code,
			stdout.String(),
			stderr.String(),
		)
	}
	metaRaw, err := os.ReadFile(filepath.Join(appDir, "surface-template.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(metaRaw), `"template": "`+kind+`"`) ||
		!strings.Contains(string(metaRaw), `"model": "surface-project-template-v2"`) ||
		!strings.Contains(string(metaRaw), `"canonical_scene_only": true`) {
		t.Fatalf(
			"surface-template.json missing template metadata for %s:\n%s",
			kind,
			string(metaRaw),
		)
	}
	if kind == "studio" && !strings.Contains(string(metaRaw), `"lib.core.text"`) {
		t.Fatalf("studio template metadata omitted text runtime dependency:\n%s", string(metaRaw))
	}
	sourceRaw, err := os.ReadFile(filepath.Join(appDir, "src", "main.tetra"))
	if err != nil {
		t.Fatal(err)
	}
	sourceText := string(sourceRaw)
	if kind == "minimal" {
		assertSurfaceMinimalScaffold(t, appDir, target, sourceText)
	}
	for _, want := range []string{
		"import lib.core.scene as scene",
		"import lib.core.morph as morph",
		"morph.precision_token_table",
		"morph.recipe_draft",
	} {
		if !strings.Contains(sourceText, want) {
			t.Fatalf("%s source missing %q:\n%s", kind, want, sourceText)
		}
	}
	for _, forbidden := range []string{"LegacyBlock", "morph.expand_", "morph.Capsule", "lib.core.block"} {
		if strings.Contains(sourceText, forbidden) {
			t.Fatalf("%s source retained legacy marker %q:\n%s", kind, forbidden, sourceText)
		}
	}
	if kind == "studio" {
		for _, want := range []string{
			"morph.recipe_kind_toolbar()", "morph.recipe_kind_rail()", "morph.recipe_kind_tree()",
			"morph.recipe_kind_tabs()", "morph.recipe_kind_list()",
			"morph.recipe_kind_status()", "Command palette", "Build succeeded",
			"import lib.core.text as text", "editor: text.TextModel", "text.model_insert_bytes",
			"palette_open: Bool", "workspace_width: Int", "case insert_text([]u8)",
			"case undo", "case redo", "match action:", "text.model_undo", "text.model_redo",
			"case backspace",
			"case delete_forward",
			"case move_left(Bool)",
			"case move_right(Bool)",
			"case move_home(Bool)", "case move_end(Bool)", "case insert_newline",
			"text.model_backspace",
			"text.model_delete",
			"text.model_move_left",
			"text.model_move_right",
			"text.model_move_home",
			"text.model_move_end",
			"text.model_insert_string(state.editor, \"\\n\")",
			"scene.draft_text_bytes(window.scene",
			"state.editor.bytes.prefix(text.model_len(state.editor))",
			"kind: editor_kind, action: 2", "kind: morph.recipe_kind_button(), action: 1",
			"func dispatch_editor_action",
			"scene.event_text_start(events, event_index)",
			".window(start, count).copy()",
			"scene.event_kind_key_down()",
			"scene.event_modifier_control()",
			"scene.event_modifier_meta()",
			"import lib.core.surface_host_v2 as host_packet",
			"host_packet.drain_event_packet(events, packet)",
			"case composition_start", "case composition_update([]u8)", "case composition_commit",
			"text.model_composition_begin",
			"text.model_composition_replace_bytes",
			"text.model_composition_commit",
			"func dispatch_next_editor_event",
			"scene.event_prepare_next(events, window.scene",
			"scene.event_mark_route_step_enqueued",
			"scene.event_request_focus(runtime.events, runtime.window.scene", "step.action.lo == 2",
			"import lib.core.surface_loop as surface_loop", "scene.event_finish_batch(events)",
			"scene.event_take_deferred_rebuild_scope(runtime.events)",
			"surface_loop.scheduler_request_frame(runtime.scheduler",
			"func dispatch_host_packet", "host_packet.event_packet_count(packet)",
			"import lib.core.surface_host_runtime_v2 as host_runtime",
			"func wait_and_dispatch_host_packet",
			"host_runtime.wait_events(host_words, required_words, timeout_ms)",
			"host_runtime.wait_events(retry_words, required_words, timeout_ms)",
			"required_words[0] > retry_words.len",
			"func open_studio_window",
			"host_runtime.window_create_configured(spec_words, out_handle",
			"open_studio_window(runtime.spec_words, runtime.handle_words, " +
				"runtime.width_26_6, runtime.height_26_6, runtime.scale_26_6)",
			"scene.window_init(runtime.scene_words, runtime.scene_bytes, runtime.handle)",
			"import lib.core.surface_gpu as gpu",
			"import lib.core.surface_presenter_vulkan_v2 as presenter",
			"func present_studio_frame",
			"gpu_policy: gpu.GpuPolicy",
			"gpu_device: []i32",
			"gpu_command_scratch: []i32",
			"gpu_resource_packet: []i32",
			"gpu_backend: []i32",
			"gpu_probe_metrics: []i32",
			"presenter.render_and_present_auto(\n" +
				"        gpu.gpu_active(policy) || probe_ready, probe_ready, handle,\n" +
				"        width_26_6, height_26_6, scale_26_6, accessibility_generation, " +
				"list, resources, plan,\n" +
				"        hashes, runtime_metrics, allocation_before, allocation_after, " +
				"gpu_command_scratch,",
			"gpu.observe_frame(runtime.gpu_policy",
			"core.surface_v2_vulkan_device_create(runtime.gpu_device)",
			"if runtime.scheduler.animations == 0 && runtime.gpu_policy.state != " +
				"gpu.state_probe_pending():",
			"core.surface_v2_vulkan_device_destroy(runtime.gpu_device)",
			"import lib.core.surface_motion as motion",
			"motion_scheduler: motion.MotionScheduler",
			"motion_overrides: scene.MotionOverrides",
			"motion.start(runtime.motion_scheduler, motion.key(11, 1)",
			"motion.sync_frame_scheduler(runtime.motion_scheduler, runtime.scheduler)",
			"scene.motion_override_put(runtime.motion_overrides, scene.key(11, 1)",
			"scene.display_list_build_animated(runtime.display",
			"allocation_before: []i32", "allocation_after: []i32",
			"surface.allocation_snapshot(runtime.allocation_before)",
			"struct StudioRuntime:",
			"var studio_runtime: StudioRuntime",
			"view_tokens: morph.TokenTable",
			"runtime.view_tokens = morph.precision_token_table(runtime.view_token_words)",
			"func run_studio_application(max_event_batches: Int)", "run_studio_application(-1)",
			"func verify_studio_close_route() -> Bool", "close_result.quit",
			"func verify_studio_keyboard_route() -> Bool", "keyboard_result.revision_lo == 11",
			"func verify_studio_state_round_trip() -> Bool",
			"serialize_studio_state",
			"restore_studio_state",
			"func verify_studio_workspace_surfaces() -> Int",
			"case set_workspace_view(Int)",
			"case resize_workspace(Int)",
			"case scroll_diagnostics(Int)",
			"DASHBOARD", "SETTINGS", "DIAGNOSTICS 5-8 / 16", "scene.event_capture_pointer",
			"copied.diagnostic != scene.error_state()", "selection_after_rejection",
			"func verify_studio_inspector_pointer_route() -> Int",
			"event_prepare_next_with_layout",
			"scene.event_inspector_hit_target_with_layout",
			"struct StudioInspectorController:",
			"inspector_controller: StudioInspectorController",
			"inspector_controller.key_hi",
			"inspector_controller.key_lo",
			"kind: morph.recipe_kind_button(), action: 3",
			"kind: morph.recipe_kind_dialog()",
			"inspector.capture(runtime.inspector_snapshot",
			"func view_with_inspector",
			"inspector.format_snapshot_with_timeline(runtime.inspector_snapshot",
			"inspector.capture_renderer(runtime.inspector_snapshot",
			"Inspector · awaiting committed frame",
			"inspector.timeline_sample_words() * 16",
			"inspector.timeline_push(runtime.inspector_timeline",
			"host_runtime.settings(runtime.handle", "host_runtime.settings_save()",
			"host_runtime.settings_load()",
			"while result == 0", "surface_loop.scheduler_should_wait(runtime.scheduler)",
			"wait_and_dispatch_host_packet(runtime.state, runtime.inspector_controller, " +
				"runtime.window, runtime.layout_cache, runtime.events",
			"present_studio_frame(runtime.handle",
			"host_runtime.window_destroy(runtime.handle)", "event_result.quit",
			"host_runtime.window_metrics_execution_model",
			"host_runtime.execution_model_cooperative()",
			"text_scale_16_16: Int", "case cycle_text_scale", "Action.cycle_text_scale",
			"func sync_studio_text_scale", "runtime.state.text_scale_16_16",
			"var view_focused: scene.Key = scene.event_focused_key(runtime.events)",
			"view_focused = scene.key(7, 1)",
			"view_with_inspector(runtime.state, runtime.inspector_controller.open, " +
				"view_focused, runtime.window, runtime.catalogs, inspector_content.borrow(), " +
				"runtime.view_tokens, runtime.view_layout_words)",
			"scene.window_set_metrics(runtime.window, scene.window_width_26_6(runtime.window), " +
				"scene.window_height_26_6(runtime.window), scene.window_scale_26_6(runtime.window), " +
				"runtime.state.text_scale_16_16)",
			"scene.window_responsive_profile(window)", "scene.window_text_scale_16_16(window)",
			"profile.kind == scene.layout_profile_compact()",
			"scene.draft_layout_constraints",
			"scene.layout_cache_bind",
			"scene.layout_cache_compute",
			"import lib.core.surface_text_frame as text_frame",
			"surface.register_font_pack(text.font_pack_common()",
			"text_frame.build(runtime.text_builder",
			"scene.display_list_build_animated(runtime.display",
		} {
			if !strings.Contains(sourceText, want) {
				t.Fatalf("studio source missing flagship topology %q:\n%s", want, sourceText)
			}
		}
		if strings.Contains(sourceText, "scene.draft_layout(window.scene") {
			t.Fatalf("studio source retained non-executable legacy LayoutProps path:\n%s", sourceText)
		}
		if strings.Contains(sourceText, "inspector_content: borrow []u8, token_words: inout []i32") {
			t.Fatalf("studio view rebuilds the immutable Morph token table on every frame:\n%s", sourceText)
		}
		for _, forbidden := range []string{
			"tetra_surface_web_step",
			"tetra_surface_web_animation_active",
			"tetra_surface_web_profile",
		} {
			if strings.Contains(sourceText, forbidden) {
				t.Fatalf("studio source retained pre-CallABI Web export %q:\n%s", forbidden, sourceText)
			}
		}
	}
	assertSurfaceTemplateSourceHasNoForbiddenRuntime(t, sourceText)
	if !supported {
		output := filepath.Join(dir, "studio-linux-x64")
		buildStudioReleaseForTest(t, appDir, "linux-x64", output, true)
		verifyStudioFrameMemoryEvidence(t, output)
		return
	}
	memo := newCLIBuildMemo(t, appDir)

	stdout.Reset()
	stderr.Reset()
	if code = runCLI([]string{"check", appDir}, &stdout, &stderr); code != 0 {
		t.Fatalf("check %s exit code = %d, stdout=%q stderr=%q",
			kind, code, stdout.String(), stderr.String())
	}

	stdout.Reset()
	stderr.Reset()
	hostOutput := filepath.Join(dir, "surface-"+kind)
	args := []string{"build", "--target", target, "-o", hostOutput}
	if kind == "studio" && target == "linux-x64" {
		args = append(args, "--allocator=arena")
	}
	args = append(args, appDir)
	if code = memo.run(args, &stdout, &stderr); code != 0 {
		t.Fatalf("host build %s exit code = %d, stdout=%q stderr=%q",
			kind, code, stdout.String(), stderr.String())
	}
	hostBinary, err := os.ReadFile(hostOutput)
	if err != nil {
		t.Fatalf("read host binary for %s: %v", kind, err)
	}
	for _, forbidden := range []string{
		"tetra.surface.inspector", "SnapshotFromReportRaw", "LegacyBlock", "ComponentTree",
	} {
		if bytes.Contains(hostBinary, []byte(forbidden)) {
			t.Fatalf("release host binary for %s retained %q", kind, forbidden)
		}
	}
	if kind == "studio" {
		releaseOutput := filepath.Join(dir, "surface-studio-release")
		emitEvidence := target == "linux-x64"
		buildStudioReleaseForTest(t, appDir, target, releaseOutput, emitEvidence)
		t.Run("memory-evidence", func(t *testing.T) {
			if !emitEvidence {
				releaseOutput := filepath.Join(t.TempDir(), "studio-linux-x64")
				buildStudioReleaseForTest(t, appDir, "linux-x64", releaseOutput, true)
				verifyStudioFrameMemoryEvidence(t, releaseOutput)
				return
			}
			verifyStudioFrameMemoryEvidence(t, releaseOutput)
		})
		releaseBinary, readErr := os.ReadFile(releaseOutput)
		if readErr != nil {
			t.Fatalf("read release host binary for %s: %v", kind, readErr)
		}
		for _, forbidden := range []string{
			"draft_studio_inspector_nodes", "initialize_studio_inspector", "prepare_studio_inspector",
			"capture_studio_inspector", "format_snapshot_with_timeline",
			"Inspector · awaiting committed frame", " history=", "src/main.tetra", "node=",
		} {
			if bytes.Contains(releaseBinary, []byte(forbidden)) {
				t.Fatalf("release host binary retained Inspector devtool payload %q", forbidden)
			}
		}
	}

	if kind == "studio" {
		runStudio := func(t *testing.T, display bool) {
			t.Helper()
			checks := `let workspace_verify: Int = verify_studio_workspace_surfaces()
    if workspace_verify != 0:
        return 120 + workspace_verify
    let app_status: Int = 0
    if !verify_studio_close_route():
        return 91
    if !verify_studio_keyboard_route():
        return 92
    if !verify_studio_state_round_trip():
        return 93
    let inspector_verify: Int = verify_studio_inspector_pointer_route()
    if inspector_verify != 0:
        return 100 + inspector_verify`
			if display {
				checks = strings.Replace(
					checks, "let app_status: Int = 0",
					"let app_status: Int = run_studio_application(0)", 1,
				)
				checks = strings.Replace(
					checks, "    let inspector_verify:",
					"    let clipboard_verify: Int = verify_studio_clipboard_effects()\n"+
						"    if clipboard_verify != 0:\n"+
						"        return 70 + clipboard_verify\n"+
						"    let inspector_verify:", 1,
				)
			}
			testSource := strings.Replace(
				sourceText, "let app_status: Int = run_studio_application(-1)", checks, 1,
			)
			if testSource == sourceText {
				t.Fatal("studio production loop entry was not replaceable")
			}
			if display {
				before := "if max_event_batches == 0:\n" +
					"        return shutdown_studio_application(runtime)"
				after := "if max_event_batches == 0:\n" +
					"        runtime.state.revision = runtime.state.revision + 1\n" +
					"        return shutdown_studio_application(runtime)"
				withSave := strings.Replace(testSource, before, after, 1)
				if withSave == testSource {
					t.Fatal("studio shutdown was not replaceable for the settings check")
				}
				testSource = withSave
				// Headless Weston has no wl_seat, so clipboard write rejects with
				// error_unsupported instead of error_state. Accept both rejections.
				clipBefore := "if copied.diagnostic != scene.error_state():"
				clipAfter := "if copied.diagnostic != scene.error_state() && " +
					"copied.diagnostic != scene.error_unsupported():"
				withClip := strings.Replace(testSource, clipBefore, clipAfter, 1)
				if withClip == testSource {
					t.Fatal("studio clipboard check was not replaceable")
				}
				testSource = withClip
			}
			mainPath := filepath.Join(appDir, "src", "main.tetra")
			if err := os.WriteFile(mainPath, []byte(testSource), 0o644); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if err := os.WriteFile(mainPath, sourceRaw, 0o644); err != nil {
					t.Errorf("restore studio source: %v", err)
				}
			})
			var runStdout, runStderr bytes.Buffer
			args := []string{"run", "--target", target}
			if target == "linux-x64" {
				args = append(args, "--allocator=arena")
			}
			code := runCLIWithDeps(
				append(args, appDir), dir,
				cliDeps{buildFile: memo.compile}, &runStdout, &runStderr,
			)
			if code != 0 {
				t.Fatalf(
					"host run studio exit code = %d, stdout=%q stderr=%q",
					code, runStdout.String(), runStderr.String(),
				)
			}
			if display {
				state := filepath.Join(dir, ".tetra-surface-state-v2.tetra.studio.state")
				raw, err := os.ReadFile(state)
				if err != nil || len(raw) == 0 {
					t.Fatalf("studio state in test directory: size=%d error=%v", len(raw), err)
				}
			}
		}
		t.Run("headless", func(t *testing.T) { runStudio(t, false) })
		t.Run("display", func(t *testing.T) {
			if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" ||
				os.Getenv("WAYLAND_DISPLAY") == "" || os.Getenv("XDG_RUNTIME_DIR") == "" {
				t.Skip("real Linux Wayland target unavailable")
			}
			runStudio(t, true)
		})
	} else {
		stdout.Reset()
		stderr.Reset()
		if code = memo.run([]string{"run", "--target", target, appDir},
			&stdout, &stderr); code != 0 {
			t.Fatalf("host run %s exit code = %d, stdout=%q stderr=%q",
				kind, code, stdout.String(), stderr.String())
		}
	}
	stdout.Reset()
	stderr.Reset()
	webOutput := filepath.Join(dir, "surface-"+kind+".wasm")
	if code = runCLI(
		[]string{"build", "--target", "wasm32-web", "-o", webOutput, appDir},
		&stdout,
		&stderr,
	); code != 1 || !strings.Contains(
		stderr.String(),
		missingMemoryCallABIDiagnostic("wasm32-web"),
	) {
		t.Fatalf(
			"Web adapter rejection for %s code=%d stdout=%q stderr=%q",
			kind, code, stdout.String(), stderr.String(),
		)
	}
	if _, err := os.Stat(webOutput); !os.IsNotExist(err) {
		t.Fatalf("rejected Web build for %s emitted %s: %v", kind, webOutput, err)
	}
}

func TestSurfaceStudioWebInteractionTraceRequiresCanonicalAdapter(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	appDir := filepath.Join(dir, "SurfaceStudioWeb")
	var stdout, stderr bytes.Buffer
	if code := runCLI([]string{"new", "surface-app", "--template", "studio", appDir}, &stdout, &stderr); code != 0 {
		t.Fatalf("new Studio exit code = %d, stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	webOutput := filepath.Join(dir, "surface-studio.wasm")
	stdout.Reset()
	stderr.Reset()
	tracePath := filepath.Join(dir, "surface-studio-interaction.json")
	if code := runCLI(
		[]string{"build", "--target", "wasm32-web", "-o", webOutput, appDir},
		&stdout,
		&stderr,
	); code != 1 || !strings.Contains(
		stderr.String(),
		missingMemoryCallABIDiagnostic("wasm32-web"),
	) {
		t.Fatalf(
			"Studio Web adapter rejection code=%d stdout=%q stderr=%q",
			code, stdout.String(), stderr.String(),
		)
	}
	for _, path := range []string{webOutput, tracePath} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("rejected Studio Web interaction emitted %s: %v", path, err)
		}
	}
}

func TestNewSurfaceAppRejectsUnknownTemplateKind(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	var stdout, stderr bytes.Buffer
	code := runCLI(
		[]string{
			"new",
			"surface-app",
			"--template",
			"react-dashboard",
			filepath.Join(dir, "BadApp"),
		},
		&stdout,
		&stderr,
	)
	if code != 2 {
		t.Fatalf(
			"new surface-app exit code = %d, stdout=%q stderr=%q",
			code,
			stdout.String(),
			stderr.String(),
		)
	}
	if !strings.Contains(stderr.String(), "unknown surface app template") {
		t.Fatalf("stderr = %q, want unknown template diagnostic", stderr.String())
	}
}

func TestSurfaceMigrateCheckReportsLegacyAuthoringWithSourceLocations(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeCLIProjectFile(t, dir, "src/main.tetra", `module main
import lib.core.block as block
import lib.core.morph as morph

func main() -> Int:
    let capsule: morph.Capsule = morph.capsule_default()
    let tree: ComponentTree = component_tree_init()
    present_rgba(0, 0, 0, 0)
    return 0
`)
	writeCLIProjectFile(t, dir, "surface-template.json", `{"template":"editor-shell"}`)

	var stdout, stderr bytes.Buffer
	code := runCLI([]string{"surface", "migrate", "--check", dir}, &stdout, &stderr)
	if code != 1 {
		t.Fatalf("surface migrate --check exit code = %d, stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	for _, want := range []string{
		"src/main.tetra:2:1: surface.migrate.block_v1",
		"src/main.tetra:6:18: surface.migrate.morph_v1",
		"src/main.tetra:7:15: surface.migrate.component_tree_v1",
		"src/main.tetra:8:5: surface.migrate.manual_framebuffer",
		"surface-template.json:1:13: surface.migrate.template_v1",
		"5 legacy Surface authoring issue(s)",
	} {
		if !strings.Contains(stdout.String(), want) {
			t.Fatalf("surface migrate output missing %q:\n%s", want, stdout.String())
		}
	}
}

func TestSurfaceMigrateCheckAcceptsGeneratedSurface2Project(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(t.TempDir(), "CleanSurface")
	var stdout, stderr bytes.Buffer
	if code := runCLI([]string{"new", "surface-app", "--template", "minimal", dir}, &stdout, &stderr); code != 0 {
		t.Fatalf("new surface app exit code = %d, stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	stdout.Reset()
	stderr.Reset()
	if code := runCLI([]string{"surface", "migrate", "--check", dir}, &stdout, &stderr); code != 0 {
		t.Fatalf("clean surface migrate --check exit code = %d, stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	if !strings.Contains(stdout.String(), "Surface 2 migration check: clean") {
		t.Fatalf("clean surface migrate output = %q", stdout.String())
	}
}

func assertSurfaceTemplateSourceHasNoForbiddenRuntime(t *testing.T, source string) {
	t.Helper()
	for _, forbidden := range []string{
		"React",
		"Electron",
		"Chromium",
		"DOM",
		"CSS",
		"JavaScript",
		"lib.core.widgets",
		"lib.core.component",
		"Button",
		"Card",
		"TextField",
		"TextBox",
		"platform widget",
		"native widget",
	} {
		if strings.Contains(source, forbidden) {
			t.Fatalf(
				"generated Surface template source contains forbidden runtime/core-widget token %q:\n%s",
				forbidden,
				source,
			)
		}
	}
}
