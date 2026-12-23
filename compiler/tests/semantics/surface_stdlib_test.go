package compiler_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	compiler "tetra_language/compiler"
	"tetra_language/compiler/tests/testkit"
)

func surfaceBlockBeautyExamplePaths() []string {
	return []string{
		"examples/apps/surface/block_apps/surface_block_command_palette.tetra",
		"examples/apps/surface/block_apps/surface_block_project_dashboard.tetra",
		"examples/apps/surface/block_apps/surface_block_settings.tetra",
		"examples/apps/surface/block_apps/surface_block_editor_shell.tetra",
		"examples/apps/surface/block_apps/surface_block_glass_panel.tetra",
	}
}

func surfaceMorphRecipeExamplePaths() []string {
	return []string{
		"examples/apps/surface/morph_core/surface_morph_command_palette.tetra",
		"examples/apps/surface/morph_core/surface_morph_project_dashboard.tetra",
		"examples/apps/surface/morph_core/surface_morph_settings.tetra",
		"examples/apps/surface/morph_core/surface_morph_editor_shell.tetra",
		"examples/apps/surface/morph_core/surface_morph_glass_panel.tetra",
	}
}

func surfaceReferenceExamplePaths() []string {
	return []string{
		"examples/apps/surface/reference_core/surface_reference_command_palette.tetra",
		"examples/apps/surface/reference_core/surface_reference_settings.tetra",
		"examples/apps/surface/reference_core/surface_reference_dashboard.tetra",
		"examples/apps/surface/reference_core/surface_reference_editor_shell.tetra",
		"examples/apps/surface/reference_core/surface_reference_file_manager.tetra",
		"examples/apps/surface/reference_core/surface_reference_dialog_notification.tetra",
		"examples/apps/surface/reference_forms/surface_reference_localized_form.tetra",
		"examples/apps/surface/reference_forms/surface_reference_accessibility_form.tetra",
		"examples/apps/surface/reference_forms/surface_reference_multi_window_notes.tetra",
		"examples/apps/surface/reference_forms/surface_reference_migration.tetra",
	}
}

func TestSurfaceCounterExampleLoadsCoreSurfaceAndDrawModules(t *testing.T) {
	t.Parallel()
	entry := testkit.RepoPath(t, "examples", "apps", "surface", "runtime", "surface_counter.tetra")
	world, err := compiler.LoadWorld(entry)
	if err != nil {
		t.Fatalf("LoadWorld(%s): %v", filepath.ToSlash(entry), err)
	}

	for _, module := range []string{"lib.core.surface", "lib.core.draw"} {
		if _, ok := world.ByModule[module]; !ok {
			t.Fatalf("surface counter did not load module %s; modules=%v", module, world.ByModule)
		}
	}

	if _, err := compiler.CheckWorld(world); err != nil {
		t.Fatalf("CheckWorld(surface counter): %v", err)
	}
}

func TestSurfaceComponentCounterExampleLoadsStaticComponentAbilities(t *testing.T) {
	t.Parallel()
	entry := testkit.RepoPath(
		t,
		"examples",
		"apps",
		"surface",
		"runtime",
		"surface_component_counter.tetra",
	)
	world, err := compiler.LoadWorld(entry)
	if err != nil {
		t.Fatalf("LoadWorld(%s): %v", filepath.ToSlash(entry), err)
	}

	for _, module := range []string{"lib.core.surface", "lib.core.draw", "lib.core.component"} {
		if _, ok := world.ByModule[module]; !ok {
			t.Fatalf(
				"surface component counter did not load module %s; modules=%v",
				module,
				world.ByModule,
			)
		}
	}

	if _, err := compiler.CheckWorld(world); err != nil {
		t.Fatalf("CheckWorld(surface component counter): %v", err)
	}
}

func TestSurfaceTextInputExampleLoadsTextBoxComponent(t *testing.T) {
	t.Parallel()
	entry := testkit.RepoPath(t, "examples", "apps", "surface", "runtime", "surface_text_input.tetra")
	world, err := compiler.LoadWorld(entry)
	if err != nil {
		t.Fatalf("LoadWorld(%s): %v", filepath.ToSlash(entry), err)
	}

	for _, module := range []string{"lib.core.surface", "lib.core.draw", "lib.core.component"} {
		if _, ok := world.ByModule[module]; !ok {
			t.Fatalf(
				"surface text input did not load module %s; modules=%v",
				module,
				world.ByModule,
			)
		}
	}

	if _, err := compiler.CheckWorld(world); err != nil {
		t.Fatalf("CheckWorld(surface text input): %v", err)
	}
}

func TestSurfaceTextModuleDefinesProductionTextBufferAPI(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	testkit.WriteFiles(t, tmp, map[string]string{
		"app/main.t4": `module app.main
import lib.core.text as text

func main() -> Int
uses alloc, mem:
    var storage: []u8 = core.make_u8(32)
    var buf: text.TextBuffer = text.buffer_init(storage)
    var cursor: text.TextCursor = text.caret_start(buf)
    var selection: text.TextSelection = text.clear_selection()
    var composition: text.TextComposition = text.composition_clear()
    var bytes: []u8 = core.make_u8(2)
    bytes[0] = 79
    bytes[1] = 75

    let was_empty: Bool = text.is_empty(buf)
    let inserted_bytes: text.TextEditResult = text.insert_bytes(buf, cursor, bytes)
    let inserted_string: text.TextEditResult = text.insert_string(buf, cursor, "!")
    let moved_left: text.TextCursor = text.move_left(buf, cursor)
    let moved_right: text.TextCursor = text.move_right(buf, moved_left)
    let home: text.TextCursor = text.move_home(buf, moved_right)
    var end: text.TextCursor = text.move_end(buf, home)
    selection = text.select_range(buf, 0, text.len_bytes(buf))
    let replaced: text.TextEditResult = text.replace_selection(buf, end, selection, bytes)
    let backed: text.TextEditResult = text.backspace(buf, end, selection)
    let deleted: text.TextEditResult = text.delete(buf, end, selection)
    let cleared: text.TextEditResult = text.buffer_clear(buf)
    let empty_composition = !composition.active && composition.start == 0
    let composition_tail = composition.len == 0 && composition.preview_len == 0
    let composition_clear = empty_composition && composition_tail

    let edits_ok = inserted_bytes.ok && inserted_string.ok && replaced.ok && cleared.ok
    let deletion_ok = backed.error >= 0 && deleted.error >= 0
    if was_empty && edits_ok && deletion_ok && composition_clear:
        let error_sum = text.error_none() + text.error_capacity()
        let range_sum = text.error_invalid_utf8() + text.error_invalid_range()
        return error_sum + range_sum + cursor.byte_index - cursor.byte_index
    return 1
`,
	})

	entry := filepath.Join(tmp, "app", "main.t4")
	world, err := compiler.LoadWorldOpt(entry, compiler.WorldOptions{
		DependencyRoots: []compiler.ModuleRoot{{
			Root: testkit.RepoRoot(t),
		}},
	})
	if err != nil {
		t.Fatalf("LoadWorldOpt: %v", err)
	}
	if _, err := compiler.CheckWorld(world); err != nil {
		t.Fatalf("CheckWorld(lib.core.text consumer): %v", err)
	}
}

func TestSurfaceTextModuleDefinesP09EditingIMEClipboardAPI(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	testkit.WriteFiles(t, tmp, map[string]string{
		"app/main.t4": `module app.main
import lib.core.text as text

func main() -> Int
uses alloc, mem:
    var storage: []u8 = core.make_u8(48)
    var buf: text.TextBuffer = text.buffer_init(storage)
    var cursor: text.TextCursor = text.caret_start(buf)
    var selection: text.TextSelection = text.clear_selection()
    var ascii: []u8 = core.make_u8(5)
    ascii[0] = 72
    ascii[1] = 105
    ascii[2] = 10
    ascii[3] = 79
    ascii[4] = 75
    var invalid: []u8 = core.make_u8(1)
    invalid[0] = 255
    var out: []u8 = core.make_u8(4)
    var paste: []u8 = core.make_u8(2)
    paste[0] = 89
    paste[1] = 111
    let inserted: text.TextEditResult = text.insert_bytes(buf, cursor, ascii)
    selection = text.select_range(buf, 0, 2)
    let copied: text.TextEditResult = text.copy_selection(buf, selection, out)
    let pasted: text.TextEditResult = text.paste_bytes(buf, cursor, selection, paste)
    var composition: text.TextComposition = text.composition_start(cursor)
    let preview: text.TextComposition = text.composition_update(composition, 2)
    let committed_text: text.TextEditResult = text.insert_bytes(buf, cursor, paste)
    let committed: text.TextEditResult = text.composition_commit(composition)
    var cancel_me: text.TextComposition = text.composition_start(cursor)
    let cancelled: text.TextEditResult = text.composition_cancel(cancel_me)
    let invalid_insert: text.TextEditResult = text.insert_bytes(buf, cursor, invalid)
    let lines: Int = text.line_count(buf)

    let edit_ok = inserted.ok && copied.ok && pasted.ok && committed_text.ok
    let composition_ok = committed.ok && cancelled.ok && preview.active
    let invalid_ok = !invalid_insert.ok && invalid_insert.error == text.error_invalid_utf8()
    let copy_ok = lines >= 2 && out[0] == 72 && out[1] == 105
    let flags_ok = !composition.active && !cancel_me.active
    let text_api_ok = text.text_shaping_plan_v1() == 1 && text.multiline_storage_supported()
    let planned_gaps = !text.full_rich_text_supported()
    let unicode_navigation = text.bidi_workspace_supported() && text.default_line_break_supported() && text.full_bidi_supported() && text.full_line_break_supported() && text.grapheme_cluster_caret_supported()
    let lifecycle_ok = edit_ok && composition_ok && invalid_ok && copy_ok
    let storage_ok = flags_ok && text_api_ok && planned_gaps && unicode_navigation
    if lifecycle_ok && storage_ok:
        return 0
    return 1
`,
	})

	entry := filepath.Join(tmp, "app", "main.t4")
	world, err := compiler.LoadWorldOpt(entry, compiler.WorldOptions{
		DependencyRoots: []compiler.ModuleRoot{{
			Root: testkit.RepoRoot(t),
		}},
	})
	if err != nil {
		t.Fatalf("LoadWorldOpt: %v", err)
	}
	if _, err := compiler.CheckWorld(world); err != nil {
		t.Fatalf("CheckWorld(lib.core.text P09 consumer): %v", err)
	}
}

func TestSurfaceProductionToolkitDefinesStyleAndWidgetAPI(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	testkit.WriteFiles(t, tmp, map[string]string{
		"app/main.t4": `module app.main
import lib.core.surface as surface
import lib.core.widgets as widgets
import lib.core.style as style

func main() -> Int
uses alloc, mem:
    let rect: surface.Rect = surface.Rect(x: 0, y: 0, w: 320, h: 240)
    let min_size: surface.Size = surface.Size(w: 16, h: 16)
    let max_size: surface.Size = surface.Size(w: 640, h: 480)
    let theme: style.Theme = style.default_theme()
    let normal_colors = style.style_for_state(theme.button, style.state_normal())
    let focused_colors = style.style_for_state(theme.textbox, style.state_focused())
    let state_primary = style.state_normal() + style.state_focused() + style.state_hovered()
    let state_secondary = style.state_pressed() + style.state_disabled() + style.state_error()
    let state_sum = state_primary + state_secondary

    var text = widgets.Text(rect: rect, role: widgets.role_label(), text_len: 0, status_code: 0)
    var label = widgets.Label(rect: rect, role: widgets.role_label(), text_len: 0, labelled_for: 7)
    var status = widgets.StatusText(rect:rect,role:widgets.role_status(),text_len:0,status_code:0)
    var button = widgets.Button(rect:rect,focused:false,press_count:0,action:widgets.action_save())
    var storage: []u8 = core.make_u8(32)
    var box = widgets.TextBox(rect: rect, focused: false, text_len: 0, caret: 0, buffer: storage)
    let chg = widgets.action_changed()
    var check = widgets.Checkbox(rect:rect,focused:false,checked:false,toggle_count:0,action:chg)
    var row: widgets.Row = widgets.Row(rect: rect, gap: 0)
    var column: widgets.Column = widgets.Column(rect: rect, padding: 0, gap: 0)
    var panel: widgets.Panel = widgets.Panel(rect: rect, padding: 0)
    var stack: widgets.Stack = widgets.Stack(rect: rect, child_count: 0, gap: 0)
    var scroll: widgets.Scroll = widgets.Scroll(rect: rect, content_size: max_size, offset_y: 0)
    var spacer: widgets.Spacer = widgets.Spacer(rect: rect, min_size: min_size)

    let text_ok: Int = widgets.text_init(text, rect, widgets.role_label(), 5)
    let label_ok: Int = widgets.label_init(label, rect, 4, 7)
    let status_ok: Int = widgets.status_text_init(status, rect, 6, 2)
    let button_ok: Int = widgets.button_init(button, rect, widgets.action_save())
    let box_ok: Int = widgets.textbox_init(box, rect, storage)
    let checkbox_ok: Int = widgets.checkbox_init(check, rect, false)
    let toggled: Int = widgets.checkbox_toggle(check)
    let row_ok: Int = widgets.row_init(row, rect, 8)
    let column_ok: Int = widgets.column_init(column, rect, 12, 8)
    let panel_ok: Int = widgets.panel_init(panel, rect, 12)
    let stack_ok: Int = widgets.stack_init(stack, rect, 3, 8)
    let scroll_ok: Int = widgets.scroll_init(scroll, rect, max_size)
    let scrolled: Int = widgets.scroll_set_offset(scroll, 16)
    let spacer_ok: Int = widgets.spacer_init(spacer, rect, min_size)

    let colors_ok = normal_colors.fg.a == 255 && focused_colors.border.a == 255
    if check.checked && toggled == 1 && scrolled == 16 && colors_ok:
        let text_sum = text_ok + label_ok + status_ok + button_ok
        let widget_sum = box_ok + checkbox_ok + row_ok + column_ok
        let layout_sum = panel_ok + stack_ok + scroll_ok + spacer_ok
        return text_sum + widget_sum + layout_sum + theme.padding.left + theme.spacing.x
    return 1
`,
	})

	entry := filepath.Join(tmp, "app", "main.t4")
	world, err := compiler.LoadWorldOpt(entry, compiler.WorldOptions{
		DependencyRoots: []compiler.ModuleRoot{{
			Root: testkit.RepoRoot(t),
		}},
	})
	if err != nil {
		t.Fatalf("LoadWorldOpt: %v", err)
	}
	if _, err := compiler.CheckWorld(world); err != nil {
		t.Fatalf("CheckWorld(lib.core.style/widgets production toolkit consumer): %v", err)
	}
}

func TestSurfaceBlockMinimalExampleLoadsBlockModel(t *testing.T) {
	t.Parallel()
	entry := testkit.RepoPath(
		t,
		"examples",
		"apps",
		"surface",
		"block_core",
		"surface_block_minimal.tetra",
	)
	world, err := compiler.LoadWorld(entry)
	if err != nil {
		t.Fatalf("LoadWorld(%s): %v", filepath.ToSlash(entry), err)
	}

	for _, module := range []string{"lib.core.surface", "lib.core.block"} {
		if _, ok := world.ByModule[module]; !ok {
			t.Fatalf(
				"surface block minimal did not load module %s; modules=%v",
				module,
				world.ByModule,
			)
		}
	}

	if _, err := compiler.CheckWorld(world); err != nil {
		t.Fatalf("CheckWorld(surface block minimal): %v", err)
	}
}

func TestSurfaceBlockModuleDefinesCorePropertySchema(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	testkit.WriteFiles(t, tmp, map[string]string{
		"app/main.t4": `module app.main
import lib.core.surface as surface
import lib.core.block as block

func main() -> Int:
    let rect: surface.Rect = surface.Rect(x: 0, y: 0, w: 320, h: 200)
    let id: block.BlockID = block.id(7)
    let layout: block.LayoutSpec = block.layout_fixed(rect)
    let fill: block.PaintLayer = block.paint_layer_fill(surface.Color(r: 32, g: 48, b: 64, a: 255))
    let paint: block.PaintSpec = block.paint_from_layer(fill)
    let text: block.TextSpec = block.text_label(12, surface.Color(r: 240, g: 244, b: 248, a: 255))
    let image: block.ImageSpec = block.image_none()
    let input: block.InputSpec = block.input_clickable()
    let event: block.EventSpec = block.event_click(block.action_primary())
    let state: block.StateSpec = block.state_interactive()
    let motion: block.MotionSpec = block.motion_fast()
    let a11y: block.AccessibilitySpec = block.accessibility_button(12)
    let asset: block.AssetRef = block.asset_none()
    let props = block.props(layout, paint, text, image, input, event, state, motion, a11y, asset)
    let root: block.LegacyBlock = block.make(id, block.id_none(), props)

    let root_ok = block.id_value(root.id) == 7 && root.props.paint_layers == 1
    let props_ok = root.props.text_len == 12 && root.props.interaction_flags > 0
    if root_ok && props_ok && root.props.motion_ms > 0:
        return 0
    return 1
`,
	})

	entry := filepath.Join(tmp, "app", "main.t4")
	world, err := compiler.LoadWorldOpt(entry, compiler.WorldOptions{
		DependencyRoots: []compiler.ModuleRoot{{
			Root: testkit.RepoRoot(t),
		}},
	})
	if err != nil {
		t.Fatalf("LoadWorldOpt: %v", err)
	}
	if _, err := compiler.CheckWorld(world); err != nil {
		t.Fatalf("CheckWorld(lib.core.block consumer): %v", err)
	}
}

func TestSurfaceMorphV1AuthoringAPIIsRemoved(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	testkit.WriteFiles(t, tmp, map[string]string{
		"app/main.t4": `module app.main
import lib.core.block as block
import lib.core.morph as morph

func main() -> Int:
    let capsule: morph.Capsule = morph.capsule_default()
    let toggle: morph.Affordance = morph.affordance_toggle()
    let navigation: morph.Affordance = morph.affordance_navigation()
    let overlay: morph.Affordance = morph.affordance_overlay()
    let status: morph.Affordance = morph.affordance_status()
    let form_field: morph.Recipe = morph.recipe_form_field()
    let nav_item: morph.Recipe = morph.recipe_nav_item()
    let metric_tile: morph.Recipe = morph.recipe_metric_tile()
    let dialog_panel: morph.Recipe = morph.recipe_dialog_panel()
    let toast: morph.Recipe = morph.recipe_toast_notification()
    let tab: morph.Recipe = morph.recipe_tab_item()
    let row: morph.Recipe = morph.recipe_list_row()
    let expansion: morph.RecipeExpansion = morph.recipe_expansion(form_field, block.id(8))

    let capsule_ok = morph.capsule_valid(capsule)
    let affordances_ok = morph.affordance_valid(toggle) && morph.affordance_valid(navigation)
    let overlays_ok = morph.affordance_valid(overlay) && morph.affordance_valid(status)
    let form_ok = morph.recipe_expands_to_block(form_field)
    let nav_ok = morph.recipe_expands_to_block(nav_item)
    let forms_ok = form_ok && nav_ok
    let tile_ok = morph.recipe_expands_to_block(metric_tile)
    let dialog_ok = morph.recipe_expands_to_block(dialog_panel)
    let tiles_ok = tile_ok && dialog_ok
    let notices_ok = morph.recipe_expands_to_block(toast) && morph.recipe_expands_to_block(tab)
    let list_ok = morph.recipe_expands_to_block(row) && morph.expansion_valid(expansion)
    if capsule_ok && affordances_ok && overlays_ok && forms_ok && tiles_ok && notices_ok && list_ok:
        return 0
    return 1
`,
	})

	entry := filepath.Join(tmp, "app", "main.t4")
	world, err := compiler.LoadWorldOpt(entry, compiler.WorldOptions{
		DependencyRoots: []compiler.ModuleRoot{{
			Root: testkit.RepoRoot(t),
		}},
	})
	if err != nil {
		t.Fatalf("LoadWorldOpt: %v", err)
	}
	if _, err := compiler.CheckWorld(world); err == nil {
		t.Fatal("Morph v1 Capsule consumer unexpectedly passed Surface 2 checking")
	} else if !strings.Contains(err.Error(), "unknown type 'lib.core.morph.Capsule'") {
		t.Fatalf("Morph v1 removal diagnostic changed: %v", err)
	}
}

func TestHistoricalSurfaceMorphRecipeAppsRejectRemovedMorphV1(t *testing.T) {
	t.Parallel()
	for _, rel := range surfaceMorphRecipeExamplePaths() {
		t.Run(rel, func(t *testing.T) {
			entry := testkit.RepoPath(t, filepath.FromSlash(rel))
			raw, err := os.ReadFile(entry)
			if err != nil {
				t.Fatalf("read %s: %v", rel, err)
			}
			text := string(raw)
			for _, want := range []string{
				"import lib.core.morph as morph",
				"morph.recipe_",
				"morph.recipe_expansion",
				"block.tree_add_",
			} {
				if !strings.Contains(text, want) {
					t.Fatalf("%s missing recipe authoring marker %q", rel, want)
				}
			}
			world, err := compiler.LoadWorld(entry)
			if err != nil {
				t.Fatalf("LoadWorld(%s): %v", rel, err)
			}
			for _, module := range []string{"lib.core.surface", "lib.core.block", "lib.core.morph"} {
				if _, ok := world.ByModule[module]; !ok {
					t.Fatalf("%s did not load module %s; modules=%v", rel, module, world.ByModule)
				}
			}
			_, err = compiler.CheckWorld(world)
			if err == nil {
				t.Fatalf("historical Morph v1 fixture %s unexpectedly passed checking", rel)
			}
			want := "unknown function 'lib.core.morph.theme_dark'"
			if strings.HasSuffix(rel, "surface_morph_command_palette.tetra") {
				want = "unknown type 'lib.core.morph.Capsule'"
			}
			if !strings.Contains(err.Error(), want) {
				t.Fatalf("Morph v1 removal diagnostic for %s changed: %v", rel, err)
			}
		})
	}
}

func TestHistoricalSurfaceReferenceAppsRejectRemovedMorphV1(t *testing.T) {
	t.Parallel()
	for _, rel := range surfaceReferenceExamplePaths() {
		t.Run(rel, func(t *testing.T) {
			entry := testkit.RepoPath(t, filepath.FromSlash(rel))
			raw, err := os.ReadFile(entry)
			if err != nil {
				t.Fatalf("read %s: %v", rel, err)
			}
			text := string(raw)
			for _, want := range []string{
				"import lib.core.surface as surface",
				"import lib.core.block as block",
				"import lib.core.morph as morph",
				"morph.recipe_",
				"morph.recipe_expansion",
				"block.tree_add_",
				"morph.accessibility_projection_ok",
				"morph.memory_budget_ok",
			} {
				if !strings.Contains(text, want) {
					t.Fatalf("%s missing reference app marker %q", rel, want)
				}
			}
			if rel != "examples/apps/surface/reference_forms/surface_reference_migration.tetra" &&
				strings.Contains(text, "lib.core.widgets") {
				t.Fatalf("%s imports lib.core.widgets outside migration compatibility example", rel)
			}
			world, err := compiler.LoadWorld(entry)
			if err != nil {
				t.Fatalf("LoadWorld(%s): %v", rel, err)
			}
			for _, module := range []string{"lib.core.surface", "lib.core.block", "lib.core.morph"} {
				if _, ok := world.ByModule[module]; !ok {
					t.Fatalf("%s did not load module %s; modules=%v", rel, module, world.ByModule)
				}
			}
			if rel == "examples/apps/surface/reference_forms/surface_reference_migration.tetra" {
				if _, ok := world.ByModule["lib.core.widgets"]; !ok {
					t.Fatalf(
						"%s did not load migration compatibility module lib.core.widgets; modules=%v",
						rel,
						world.ByModule,
					)
				}
			}
			_, err = compiler.CheckWorld(world)
			if err == nil {
				t.Fatalf("historical Morph v1 fixture %s unexpectedly passed checking", rel)
			}
			if !strings.Contains(err.Error(), "unknown type 'lib.core.morph.Capsule'") {
				t.Fatalf("Morph v1 removal diagnostic for %s changed: %v", rel, err)
			}
		})
	}
}

func TestSurfaceBlockTreeExampleLoadsBlockGraphModel(t *testing.T) {
	t.Parallel()
	entry := testkit.RepoPath(
		t,
		"examples",
		"apps",
		"surface",
		"block_render",
		"surface_block_tree.tetra",
	)
	world, err := compiler.LoadWorld(entry)
	if err != nil {
		t.Fatalf("LoadWorld(%s): %v", filepath.ToSlash(entry), err)
	}

	for _, module := range []string{"lib.core.surface", "lib.core.block"} {
		if _, ok := world.ByModule[module]; !ok {
			t.Fatalf(
				"surface block tree did not load module %s; modules=%v",
				module,
				world.ByModule,
			)
		}
	}

	if _, err := compiler.CheckWorld(world); err != nil {
		t.Fatalf("CheckWorld(surface block tree): %v", err)
	}
}

func TestSurfaceBlockTreeExampleRunsGraphValidation(t *testing.T) {
	t.Parallel()
	entry := testkit.RepoPath(
		t,
		"examples",
		"apps",
		"surface",
		"block_render",
		"surface_block_tree.tetra",
	)
	out := filepath.Join(t.TempDir(), "surface-block-tree")
	if _, err := compiler.BuildFileWithStatsOpt(
		entry,
		out,
		"linux-x64",
		compiler.BuildOptions{Jobs: 1},
	); err != nil {
		t.Fatalf("BuildFileWithStatsOpt(surface block tree): %v", err)
	}
	output, exitCode := testkit.RunBinaryCombined(t, out)
	if exitCode != 0 {
		t.Fatalf("surface block tree exited with %d\n%s", exitCode, output)
	}
}

func TestSurfaceBlockPaintLayersExampleLoadsPaintModel(t *testing.T) {
	t.Parallel()
	entry := testkit.RepoPath(
		t,
		"examples",
		"apps",
		"surface",
		"block_render",
		"surface_block_paint_layers.tetra",
	)
	world, err := compiler.LoadWorld(entry)
	if err != nil {
		t.Fatalf("LoadWorld(%s): %v", filepath.ToSlash(entry), err)
	}

	for _, module := range []string{"lib.core.surface", "lib.core.draw", "lib.core.block"} {
		if _, ok := world.ByModule[module]; !ok {
			t.Fatalf(
				"surface block paint layers did not load module %s; modules=%v",
				module,
				world.ByModule,
			)
		}
	}

	if _, err := compiler.CheckWorld(world); err != nil {
		t.Fatalf("CheckWorld(surface block paint layers): %v", err)
	}
}

func TestSurfaceBlockPaintLayersExampleRunsPaintValidation(t *testing.T) {
	t.Parallel()
	entry := testkit.RepoPath(
		t,
		"examples",
		"apps",
		"surface",
		"block_render",
		"surface_block_paint_layers.tetra",
	)
	out := filepath.Join(t.TempDir(), "surface-block-paint-layers")
	if _, err := compiler.BuildFileWithStatsOpt(
		entry,
		out,
		"linux-x64",
		compiler.BuildOptions{Jobs: 1},
	); err != nil {
		t.Fatalf("BuildFileWithStatsOpt(surface block paint layers): %v", err)
	}
	output, exitCode := testkit.RunBinaryCombined(t, out)
	if exitCode != 0 {
		t.Fatalf("surface block paint layers exited with %d\n%s", exitCode, output)
	}
}

func TestSurfaceBlockTextExampleLoadsTextModel(t *testing.T) {
	t.Parallel()
	entry := testkit.RepoPath(
		t,
		"examples",
		"apps",
		"surface",
		"block_render",
		"surface_block_text.tetra",
	)
	world, err := compiler.LoadWorld(entry)
	if err != nil {
		t.Fatalf("LoadWorld(%s): %v", filepath.ToSlash(entry), err)
	}

	for _, module := range []string{
		"lib.core.surface",
		"lib.core.draw",
		"lib.core.block",
		"lib.core.text",
	} {
		if _, ok := world.ByModule[module]; !ok {
			t.Fatalf(
				"surface block text did not load module %s; modules=%v",
				module,
				world.ByModule,
			)
		}
	}

	if _, err := compiler.CheckWorld(world); err != nil {
		t.Fatalf("CheckWorld(surface block text): %v", err)
	}
}

func TestSurfaceBlockTextExampleRunsTextValidation(t *testing.T) {
	t.Parallel()
	entry := testkit.RepoPath(
		t,
		"examples",
		"apps",
		"surface",
		"block_render",
		"surface_block_text.tetra",
	)
	out := filepath.Join(t.TempDir(), "surface-block-text")
	if _, err := compiler.BuildFileWithStatsOpt(
		entry,
		out,
		"linux-x64",
		compiler.BuildOptions{Jobs: 1},
	); err != nil {
		t.Fatalf("BuildFileWithStatsOpt(surface block text): %v", err)
	}
	output, exitCode := testkit.RunBinaryCombined(t, out)
	if exitCode != 0 {
		t.Fatalf("surface block text exited with %d\n%s", exitCode, output)
	}
}

func TestSurfaceBlockInputExampleLoadsEditableTextModel(t *testing.T) {
	t.Parallel()
	entry := testkit.RepoPath(
		t,
		"examples",
		"apps",
		"surface",
		"block_render",
		"surface_block_input.tetra",
	)
	world, err := compiler.LoadWorld(entry)
	if err != nil {
		t.Fatalf("LoadWorld(%s): %v", filepath.ToSlash(entry), err)
	}

	for _, module := range []string{"lib.core.surface", "lib.core.block", "lib.core.text"} {
		if _, ok := world.ByModule[module]; !ok {
			t.Fatalf(
				"surface block input did not load module %s; modules=%v",
				module,
				world.ByModule,
			)
		}
	}

	if _, err := compiler.CheckWorld(world); err != nil {
		t.Fatalf("CheckWorld(surface block input): %v", err)
	}
}

func TestSurfaceBlockTextSpecDefinesMeasurementFallbackAndCacheAPI(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	testkit.WriteFiles(t, tmp, map[string]string{
		"app/main.t4": `module app.main
import lib.core.surface as surface
import lib.core.draw as draw
import lib.core.block as block
import lib.core.text as text

func main() -> Int
uses alloc, mem:
    let fg: surface.Color = surface.Color(r: 238, g: 242, b: 247, a: 255)
    let ui: Int = block.text_family_ui()
    let align: Int = block.text_align_start()
    let word: Int = block.text_wrap_word()
    let ellipsis: Int = block.text_overflow_ellipsis()
    let spec_flags: Int = block.text_flags(ui, align, word, ellipsis)
    let spec: block.TextSpec = block.TextSpec(
        text_len: 28,
        r: fg.r,
        g: fg.g,
        b: fg.b,
        a: 255,
        font_size: 16,
        font_weight: 600,
        line_height: 20,
        flags: spec_flags,
        placeholder_len: 0,
    )
    let no_wrap: Int = block.text_wrap_none()
    let clip: Int = block.text_overflow_clip()
    let edit_flags: Int = block.text_flags_editable(ui, align, no_wrap, clip)
    let editable: block.TextSpec = block.TextSpec(
        text_len: 4,
        r: fg.r,
        g: fg.g,
        b: fg.b,
        a: 255,
        font_size: 14,
        font_weight: 400,
        line_height: 18,
        flags: edit_flags,
        placeholder_len: 8,
    )
    let measured: surface.Size = block.text_measure(spec, 96)
    let lines: Int = block.text_wrap_line_count(spec, 96)
    let ellipsis_len: Int = block.text_ellipsized_len(spec, 96)
    let fallback_len: Int = block.text_font_fallback_chain_len(spec)
    let glyph_budget: Int = block.text_glyph_cache_budget_bytes()
    let cache_status: Int = block.text_glyph_cache_validate(glyph_budget, 4096, 12)
    var pixels: []u8 = core.make_u8(128 * 64 * 4)
    let surface_ref: surface.Surface = surface.Surface(handle: 0, width: 128, height: 64)
    var frame: surface.Frame = surface.Frame(
        surface: surface_ref,
        width: 128,
        height: 64,
        stride: 128 * 4,
        pixels: pixels,
    )
    var ctx: draw.DrawContext = draw.DrawContext(frame: frame)
    let text_rect: surface.Rect = surface.Rect(x: 8, y: 8, w: measured.w, h: measured.h)
    let char_w: Int = block.text_char_width(spec)
    let line_h: Int = block.text_effective_line_height(spec)
    let render: Int = draw.text_glyph_run(ctx, text_rect, spec.text_len, char_w, line_h, fg)
    var storage: []u8 = core.make_u8(16)
    var input: text.EditableText = text.editable_empty(storage, 6)

    if measured.w == 96 && measured.h >= 20 && lines >= 2 &&
       ellipsis_len > 0 && ellipsis_len < spec.text_len &&
       fallback_len >= 2 && cache_status == block.text_cache_error_ok() &&
       block.text_is_editable(editable) && text.editable_len(input) == 0 &&
       render == draw.text_command_render():
        return 0
    return 1
`,
	})

	entry := filepath.Join(tmp, "app", "main.t4")
	world, err := compiler.LoadWorldOpt(entry, compiler.WorldOptions{
		DependencyRoots: []compiler.ModuleRoot{{
			Root: testkit.RepoRoot(t),
		}},
	})
	if err != nil {
		t.Fatalf("LoadWorldOpt: %v", err)
	}
	if _, err := compiler.CheckWorld(world); err != nil {
		t.Fatalf("CheckWorld(lib.core.block text consumer): %v", err)
	}
}

func TestSurfaceBlockLayoutExampleLoadsLayoutModel(t *testing.T) {
	t.Parallel()
	entry := testkit.RepoPath(
		t,
		"examples",
		"apps",
		"surface",
		"block_core",
		"surface_block_layout.tetra",
	)
	world, err := compiler.LoadWorld(entry)
	if err != nil {
		t.Fatalf("LoadWorld(%s): %v", filepath.ToSlash(entry), err)
	}

	for _, module := range []string{"lib.core.surface", "lib.core.block"} {
		if _, ok := world.ByModule[module]; !ok {
			t.Fatalf(
				"surface block layout did not load module %s; modules=%v",
				module,
				world.ByModule,
			)
		}
	}

	if _, err := compiler.CheckWorld(world); err != nil {
		t.Fatalf("CheckWorld(surface block layout): %v", err)
	}
}

func TestSurfaceBlockLayoutExampleRunsLayoutValidation(t *testing.T) {
	t.Parallel()
	entry := testkit.RepoPath(
		t,
		"examples",
		"apps",
		"surface",
		"block_core",
		"surface_block_layout.tetra",
	)
	out := filepath.Join(t.TempDir(), "surface-block-layout")
	if _, err := compiler.BuildFileWithStatsOpt(
		entry,
		out,
		"linux-x64",
		compiler.BuildOptions{Jobs: 1},
	); err != nil {
		t.Fatalf("BuildFileWithStatsOpt(surface block layout): %v", err)
	}
	output, exitCode := testkit.RunBinaryCombined(t, out)
	if exitCode == 0 {
		t.Fatalf(
			"surface block layout exited with 0, want Surface smoke success exit 1\n%s",
			output,
		)
	}
	if exitCode != 1 {
		t.Fatalf("surface block layout exited with %d, want exit 1\n%s", exitCode, output)
	}
}

func TestSurfaceBlockLayoutSpecDefinesConstraintsAPI(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	testkit.WriteFiles(t, tmp, map[string]string{
		"app/main.t4": `module app.main
import lib.core.surface as surface
import lib.core.block as block

func main() -> Int:
    let root_rect: surface.Rect = surface.Rect(x: 0, y: 0, w: 320, h: 200)
    let child_rect: surface.Rect = surface.Rect(x: 0, y: 0, w: 0, h: 40)
    let fixed: Int = block.layout_size_fixed()
    let fill: Int = block.layout_size_fill()
    let stretch: Int = block.layout_align_stretch()
    let center: Int = block.layout_align_center()
    let start: Int = block.layout_justify_start()
    let between: Int = block.layout_justify_space_between()
    let clip: Int = block.layout_overflow_clip()
    let visible: Int = block.layout_overflow_visible()
    let root_flags: Int = block.layout_pack_flags(12, 8, stretch, start, clip, 0, fixed, fixed)
    let child_flags: Int = block.layout_pack_flags(4, 6, center, between, visible, 1, fill, fixed)
    let root: block.LayoutSpec = block.LayoutSpec(
        mode: block.layout_mode_column(),
        x: root_rect.x,
        y: root_rect.y,
        w: root_rect.w,
        h: root_rect.h,
        min_w: 240,
        min_h: 160,
        max_w: 480,
        max_h: 260,
        flags: root_flags,
    )
    let child: block.LayoutSpec = block.LayoutSpec(
        mode: block.layout_mode_row(),
        x: child_rect.x,
        y: child_rect.y,
        w: child_rect.w,
        h: child_rect.h,
        min_w: 80,
        min_h: 32,
        max_w: 280,
        max_h: 64,
        flags: child_flags,
    )
    let measured: surface.Size = surface.Size(w: 96, h: 20)
    let resolved: surface.Rect = block.layout_resolve_child(root, child, 0, 2, measured)
    let grid: block.LayoutSpec = block.layout_grid(root_rect, 2, 2, 6)
    let grid_cell: surface.Rect = block.layout_resolve_child(root, grid, 1, 4, measured)
    let dock: block.LayoutSpec = block.layout_dock(root_rect, block.layout_dock_top(), 32)
    let docked: surface.Rect = block.layout_resolve_child(root, dock, 0, 1, measured)
    let scroll_rect: surface.Rect = surface.Rect(x: 0, y: 0, w: 120, h: 80)
    let scroll: block.LayoutSpec = block.layout_scroll(scroll_rect, 120, 180, 32)
    let max_offset: Int = block.layout_scroll_max_offset(scroll)
    let resized: block.LayoutSpec = block.layout_resize(root, 480, 260)
    let constraints_ok: Bool = block.layout_validate_constraints(child) == block.layout_error_ok()

    if resolved.w > 0 && grid_cell.w > 0 && docked.h == 32 &&
       max_offset == 100 && resized.w == 480 && constraints_ok:
        return 0
    return 1
`,
	})

	entry := filepath.Join(tmp, "app", "main.t4")
	world, err := compiler.LoadWorldOpt(entry, compiler.WorldOptions{
		DependencyRoots: []compiler.ModuleRoot{{
			Root: testkit.RepoRoot(t),
		}},
	})
	if err != nil {
		t.Fatalf("LoadWorldOpt: %v", err)
	}
	if _, err := compiler.CheckWorld(world); err != nil {
		t.Fatalf("CheckWorld(lib.core.block layout consumer): %v", err)
	}
}

func TestSurfaceBlockLayoutSpecDefinesDensityAndStableRoundingAPI(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	testkit.WriteFiles(t, tmp, map[string]string{
		"app/main.t4": `module app.main
import lib.core.surface as surface
import lib.core.block as block

func main() -> Int:
    let root_rect: surface.Rect = surface.Rect(x: 0, y: 0, w: 320, h: 200)
    let root: block.LayoutSpec = block.layout_column(root_rect, 8)
    let scaled: Int = block.layout_scale_px(3, 1500)
    let rounded: Int = block.layout_stable_round_div(5, 2)
    let resized: block.LayoutSpec = block.layout_resize_density(root, 321, 201, 1500)
    let aspect: block.LayoutSpec = block.layout_aspect_fit(root_rect, 16, 9)
    let density_ok: Bool = block.layout_density_dpi_default() == 96
    let scale_ok: Bool = block.layout_density_scale_default() == 1000

    if density_ok && scale_ok && scaled == 5 && rounded == 3 &&
       resized.w == 482 && resized.h == 302 &&
       aspect.w == 320 && aspect.h == 180:
        return 0
    return 1
`,
	})

	entry := filepath.Join(tmp, "app", "main.t4")
	world, err := compiler.LoadWorldOpt(entry, compiler.WorldOptions{
		DependencyRoots: []compiler.ModuleRoot{{
			Root: testkit.RepoRoot(t),
		}},
	})
	if err != nil {
		t.Fatalf("LoadWorldOpt: %v", err)
	}
	if _, err := compiler.CheckWorld(world); err != nil {
		t.Fatalf("CheckWorld(lib.core.block density layout consumer): %v", err)
	}
}

func TestSurfaceBlockEventsExampleLoadsEventFocusModel(t *testing.T) {
	t.Parallel()
	entry := testkit.RepoPath(
		t,
		"examples",
		"apps",
		"surface",
		"block_core",
		"surface_block_events.tetra",
	)
	world, err := compiler.LoadWorld(entry)
	if err != nil {
		t.Fatalf("LoadWorld(%s): %v", filepath.ToSlash(entry), err)
	}

	for _, module := range []string{"lib.core.surface", "lib.core.block"} {
		if _, ok := world.ByModule[module]; !ok {
			t.Fatalf(
				"surface block events did not load module %s; modules=%v",
				module,
				world.ByModule,
			)
		}
	}

	if _, err := compiler.CheckWorld(world); err != nil {
		t.Fatalf("CheckWorld(surface block events): %v", err)
	}
}

func TestSurfaceBlockEventsExampleRunsEventFocusValidation(t *testing.T) {
	t.Parallel()
	entry := testkit.RepoPath(
		t,
		"examples",
		"apps",
		"surface",
		"block_core",
		"surface_block_events.tetra",
	)
	out := filepath.Join(t.TempDir(), "surface-block-events")
	if _, err := compiler.BuildFileWithStatsOpt(
		entry,
		out,
		"linux-x64",
		compiler.BuildOptions{Jobs: 1},
	); err != nil {
		t.Fatalf("BuildFileWithStatsOpt(surface block events): %v", err)
	}
	output, exitCode := testkit.RunBinaryCombined(t, out)
	if exitCode == 0 {
		t.Fatalf(
			"surface block events exited with 0, want Surface smoke success exit 1\n%s",
			output,
		)
	}
	if exitCode != 1 {
		t.Fatalf("surface block events exited with %d, want exit 1\n%s", exitCode, output)
	}
}

func TestSurfaceBlockEventFocusDefinesRoutingAPI(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	testkit.WriteFiles(t, tmp, map[string]string{
		"app/main.t4": `module app.main
import lib.core.surface as surface
import lib.core.block as block

func main() -> Int
uses alloc, mem:
    let root_rect: surface.Rect = surface.Rect(x: 0, y: 0, w: 320, h: 200)
    let panel_rect: surface.Rect = surface.Rect(x: 16, y: 16, w: 288, h: 168)
    let input_rect: surface.Rect = surface.Rect(x: 24, y: 64, w: 120, h: 44)
    let disabled_rect: surface.Rect = surface.Rect(x: 152, y: 64, w: 120, h: 44)
    let action_rect: surface.Rect = surface.Rect(x: 24, y: 120, w: 120, h: 44)

    var tree: block.BlockTree = block.tree_init(8)
    let root: block.LegacyBlock = block.make(block.id(1), block.id_none(), block.props_default(root_rect))
    let panel: block.LegacyBlock = block.make(block.id(2), block.id(1), block.props_default(panel_rect))
    let p: block.PaintSpec = block.paint_empty()
    let img: block.ImageSpec = block.image_none()
    let st: block.StateSpec = block.state_interactive()
    let fm: block.MotionSpec = block.motion_fast()
    let nm: block.MotionSpec = block.motion_none()
    let ast: block.AssetRef = block.asset_none()
    let primary: Int = block.action_primary()
    let secondary: Int = block.action_secondary()

    let input_color: surface.Color = surface.Color(r: 240, g: 244, b: 248, a: 255)
    let it: block.TextSpec = block.text_label(4, input_color)
    let il: block.LayoutSpec = block.layout_fixed(input_rect)
    let ii: block.InputSpec = block.input_text()
    let ie: block.EventSpec = block.event_text(primary)
    let ia: block.AccessibilitySpec = block.accessibility_text(4)
    let ip = block.props(il, p, it, img, ii, ie, st, fm, ia, ast)
    let input: block.LegacyBlock = block.make(block.id(4), block.id(2), ip)

    let disabled_color: surface.Color = surface.Color(r: 160, g: 170, b: 180, a: 255)
    let dt: block.TextSpec = block.text_label(8, disabled_color)
    let dl: block.LayoutSpec = block.layout_fixed(disabled_rect)
    let di: block.InputSpec = block.input_disabled(block.input_clickable())
    let de: block.EventSpec = block.event_click(primary)
    let da: block.AccessibilitySpec = block.accessibility_button(8)
    let dp = block.props(dl, p, dt, img, di, de, st, nm, da, ast)
    let disabled: block.LegacyBlock = block.make(block.id(5), block.id(2), dp)

    let at: block.TextSpec = block.text_label(6, input_color)
    let al: block.LayoutSpec = block.layout_fixed(action_rect)
    let ai: block.InputSpec = block.input_clickable()
    let ae: block.EventSpec = block.event_click(secondary)
    let aa: block.AccessibilitySpec = block.accessibility_button(6)
    let ap = block.props(al, p, at, img, ai, ae, st, fm, aa, ast)
    let action: block.LegacyBlock = block.make(block.id(6), block.id(2), ap)

    let _root_id: Int = block.tree_add_root(tree, root, root_rect)
    let _panel_id: Int = block.tree_add_child(tree, block.id(1), panel, panel_rect)
    let _input_id: Int = block.tree_add_child(tree, block.id(2), input, input_rect)
    let _disabled_id: Int = block.tree_add_child(tree, block.id(2), disabled, disabled_rect)
    let _action_id: Int = block.tree_add_child(tree, block.id(2), action, action_rect)

    var hit_path: []i32 = core.make_i32(8)
    let hit_len: Int = block.event_hit_test_path(tree, 40, 80, hit_path)
    var dispatch_path: []i32 = core.make_i32(8)
    let dispatch_len: Int = block.event_build_dispatch_path(tree, block.id(4), dispatch_path)
    let focus0: Int = block.id_value(block.focus_order_at(tree, 0))
    let focus1: Int = block.id_value(block.focus_next(tree, block.id(4)))
    let focus_wrap: Int = block.id_value(block.focus_next(tree, block.id(6)))
    let click_kind: Int = block.event_kind_click()
    let text_kind: Int = block.event_kind_text()
    let disabled_status: Int = block.event_dispatch_status(di, click_kind, true)
    let unfocused_text: Int = block.event_dispatch_status(ii, text_kind, false)
    let focused_text: Int = block.event_dispatch_status(ii, text_kind, true)
    let dispatch_target_ok: Bool = dispatch_path[0] == 1 &&
       dispatch_path[1] == 2 && dispatch_path[2] == 4

    if block.event_policy_capture_bubble_direct() > 0 &&
       block.event_kind_pointer_enter() > 0 && block.event_kind_frame() > 0 &&
       hit_len == 3 && hit_path[0] == 1 && hit_path[1] == 2 && hit_path[2] == 4 &&
       dispatch_len == 3 && dispatch_target_ok &&
       focus0 == 4 && focus1 == 6 && focus_wrap == 4 &&
       disabled_status == block.event_route_rejected_disabled() &&
       unfocused_text == block.event_route_rejected_unfocused() &&
       focused_text == block.event_route_delivered():
        return 0
    return 1
`,
	})

	entry := filepath.Join(tmp, "app", "main.t4")
	world, err := compiler.LoadWorldOpt(entry, compiler.WorldOptions{
		DependencyRoots: []compiler.ModuleRoot{{
			Root: testkit.RepoRoot(t),
		}},
	})
	if err != nil {
		t.Fatalf("LoadWorldOpt(lib.core.block event/focus consumer): %v", err)
	}
	if _, err := compiler.CheckWorld(world); err != nil {
		t.Fatalf("CheckWorld(lib.core.block event/focus consumer): %v", err)
	}
}

func TestSurfaceBlockStatesExampleLoadsSelectorResolver(t *testing.T) {
	t.Parallel()
	entry := testkit.RepoPath(
		t,
		"examples",
		"apps",
		"surface",
		"block_core",
		"surface_block_states.tetra",
	)
	world, err := compiler.LoadWorld(entry)
	if err != nil {
		t.Fatalf("LoadWorld(%s): %v", filepath.ToSlash(entry), err)
	}

	for _, module := range []string{"lib.core.surface", "lib.core.block"} {
		if _, ok := world.ByModule[module]; !ok {
			t.Fatalf(
				"surface block states did not load module %s; modules=%v",
				module,
				world.ByModule,
			)
		}
	}

	if _, err := compiler.CheckWorld(world); err != nil {
		t.Fatalf("CheckWorld(surface block states): %v", err)
	}
}

func TestSurfaceBlockStatesExampleRunsStateValidation(t *testing.T) {
	t.Parallel()
	entry := testkit.RepoPath(
		t,
		"examples",
		"apps",
		"surface",
		"block_core",
		"surface_block_states.tetra",
	)
	out := filepath.Join(t.TempDir(), "surface-block-states")
	if _, err := compiler.BuildFileWithStatsOpt(
		entry,
		out,
		"linux-x64",
		compiler.BuildOptions{Jobs: 1},
	); err != nil {
		t.Fatalf("BuildFileWithStatsOpt(surface block states): %v", err)
	}
	output, exitCode := testkit.RunBinaryCombined(t, out)
	if exitCode == 0 {
		t.Fatalf(
			"surface block states exited with 0, want Surface smoke success exit 1\n%s",
			output,
		)
	}
	if exitCode != 1 {
		t.Fatalf("surface block states exited with %d, want exit 1\n%s", exitCode, output)
	}
}

func TestSurfaceBlockStateResolverDefinesGenericAPI(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	testkit.WriteFiles(t, tmp, map[string]string{
		"app/main.t4": `module app.main
import lib.core.block as block

func main() -> Int:
    let active: block.StateSelector = block.state_selector(true, true, true, true, true, true, true)
    let hover: block.StateSelector = block.state_selector_hover()
    let pressed: block.StateSelector = block.state_selector_pressed()
    let disabled: block.StateSelector = block.state_selector_disabled()
    let base: block.StateSpec = block.state_variant(1)
    let pressed_spec: block.StateSpec = block.state_with_selector(pressed, 2)
    let disabled_spec: block.StateSpec = block.state_with_selector(disabled, 3)
    let resolved_pressed: block.StateSpec = block.state_resolve(base, pressed_spec, active)
    let resolved_disabled = block.state_resolve(resolved_pressed, disabled_spec, active)
    let resolved_fill: Int = block.state_resolve_int(10, 20, active, hover)
    let skipped_fill: Int = block.state_resolve_int(10, 30, block.state_selector_none(), hover)

    if block.state_flags(active) == 127 &&
       block.state_selector_matches(active, hover) &&
       block.state_selector_matches(active, pressed) &&
       !block.state_selector_matches(block.state_selector_none(), hover) &&
       block.state_resolver_order_base() == 1 &&
       block.state_resolver_order_variant() == 2 &&
       block.state_resolver_order_hover() == 3 &&
       block.state_resolver_order_pressed() == 4 &&
       block.state_resolver_order_focused() == 5 &&
       block.state_resolver_order_selected() == 6 &&
       block.state_resolver_order_disabled() == 7 &&
       block.state_resolver_order_error() == 8 &&
       block.state_resolver_order_loading() == 9 &&
       block.state_resolver_order_motion() == 10 &&
       resolved_pressed.variant == 2 &&
       resolved_disabled.variant == 3 &&
       resolved_disabled.disabled &&
       resolved_fill == 20 &&
       skipped_fill == 10:
        return 0
    return 1
`,
	})

	entry := filepath.Join(tmp, "app", "main.t4")
	world, err := compiler.LoadWorldOpt(entry, compiler.WorldOptions{
		DependencyRoots: []compiler.ModuleRoot{{
			Root: testkit.RepoRoot(t),
		}},
	})
	if err != nil {
		t.Fatalf("LoadWorldOpt(lib.core.block state resolver consumer): %v", err)
	}
	if _, err := compiler.CheckWorld(world); err != nil {
		t.Fatalf("CheckWorld(lib.core.block state resolver consumer): %v", err)
	}
}

func TestSurfaceBlockMotionExampleLoadsTransitionModel(t *testing.T) {
	t.Parallel()
	entry := testkit.RepoPath(
		t,
		"examples",
		"apps",
		"surface",
		"block_core",
		"surface_block_motion.tetra",
	)
	world, err := compiler.LoadWorld(entry)
	if err != nil {
		t.Fatalf("LoadWorld(%s): %v", filepath.ToSlash(entry), err)
	}

	for _, module := range []string{"lib.core.surface", "lib.core.block"} {
		if _, ok := world.ByModule[module]; !ok {
			t.Fatalf(
				"surface block motion did not load module %s; modules=%v",
				module,
				world.ByModule,
			)
		}
	}

	if _, err := compiler.CheckWorld(world); err != nil {
		t.Fatalf("CheckWorld(surface block motion): %v", err)
	}
}

func TestSurfaceBlockMotionExampleRunsTransitionValidation(t *testing.T) {
	t.Parallel()
	entry := testkit.RepoPath(
		t,
		"examples",
		"apps",
		"surface",
		"block_core",
		"surface_block_motion.tetra",
	)
	out := filepath.Join(t.TempDir(), "surface-block-motion")
	if _, err := compiler.BuildFileWithStatsOpt(
		entry,
		out,
		"linux-x64",
		compiler.BuildOptions{Jobs: 1},
	); err != nil {
		t.Fatalf("BuildFileWithStatsOpt(surface block motion): %v", err)
	}
	output, exitCode := testkit.RunBinaryCombined(t, out)
	if exitCode == 0 {
		t.Fatalf(
			"surface block motion exited with 0, want Surface smoke success exit 1\n%s",
			output,
		)
	}
	if exitCode != 1 {
		t.Fatalf("surface block motion exited with %d, want exit 1\n%s", exitCode, output)
	}
}

func TestSurfaceBlockMotionDefinesTransitionAPI(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	testkit.WriteFiles(t, tmp, map[string]string{
		"app/main.t4": `module app.main
import lib.core.block as block

func main() -> Int:
    let linear: Int = block.motion_ease_linear()
    let motion = block.motion_transition(120, 0, linear, true, true, true, 12, 0, 108)
    let reduced: block.MotionSpec = block.motion_reduced(motion)
    let progress0: Int = block.motion_progress(motion, 0)
    let progress_mid: Int = block.motion_progress(motion, 60)
    let progress_done: Int = block.motion_progress(motion, 120)
    let opacity_mid: Int = block.motion_resolve_opacity(80, 200, motion, 60)
    let color_mid: Int = block.motion_resolve_color_channel(32, 96, motion, 60)
    let tx_mid: Int = block.motion_resolve_translate_x(motion, 60)
    let scale_mid: Int = block.motion_resolve_scale(motion, 60)
    let reduced_progress: Int = block.motion_progress(reduced, 0)

    if block.motion_duration(motion) == 120 &&
       block.motion_delay(motion) == 0 &&
       block.motion_easing(motion) == block.motion_ease_linear() &&
       progress0 == 0 && progress_mid == 500 && progress_done == 1000 &&
       opacity_mid == 140 && color_mid == 64 &&
       tx_mid == 6 && scale_mid == 104 &&
       block.motion_should_schedule(motion, 60) &&
       !block.motion_should_schedule(motion, 120) &&
       block.motion_is_complete(motion, 120) &&
       reduced.reduced && reduced_progress == 1000 &&
       !block.motion_should_schedule(reduced, 0):
        return 0
    return 1
`,
	})

	entry := filepath.Join(tmp, "app", "main.t4")
	world, err := compiler.LoadWorldOpt(entry, compiler.WorldOptions{
		DependencyRoots: []compiler.ModuleRoot{{
			Root: testkit.RepoRoot(t),
		}},
	})
	if err != nil {
		t.Fatalf("LoadWorldOpt(lib.core.block motion consumer): %v", err)
	}
	if _, err := compiler.CheckWorld(world); err != nil {
		t.Fatalf("CheckWorld(lib.core.block motion consumer): %v", err)
	}
}

func TestSurfaceBlockAssetsExampleLoadsAssetPipeline(t *testing.T) {
	t.Parallel()
	entry := testkit.RepoPath(
		t,
		"examples",
		"apps",
		"surface",
		"block_render",
		"surface_block_assets.tetra",
	)
	world, err := compiler.LoadWorld(entry)
	if err != nil {
		t.Fatalf("LoadWorld(%s): %v", filepath.ToSlash(entry), err)
	}

	for _, module := range []string{"lib.core.surface", "lib.core.block"} {
		if _, ok := world.ByModule[module]; !ok {
			t.Fatalf(
				"surface block assets did not load module %s; modules=%v",
				module,
				world.ByModule,
			)
		}
	}

	if _, err := compiler.CheckWorld(world); err != nil {
		t.Fatalf("CheckWorld(surface block assets): %v", err)
	}
}

func TestSurfaceBlockAssetsExampleRunsAssetValidation(t *testing.T) {
	t.Parallel()
	entry := testkit.RepoPath(
		t,
		"examples",
		"apps",
		"surface",
		"block_render",
		"surface_block_assets.tetra",
	)
	out := filepath.Join(t.TempDir(), "surface-block-assets")
	if _, err := compiler.BuildFileWithStatsOpt(
		entry,
		out,
		"linux-x64",
		compiler.BuildOptions{Jobs: 1},
	); err != nil {
		t.Fatalf("BuildFileWithStatsOpt(surface block assets): %v", err)
	}
	output, exitCode := testkit.RunBinaryCombined(t, out)
	if exitCode == 0 {
		t.Fatalf(
			"surface block assets exited with 0, want Surface smoke success exit 1\n%s",
			output,
		)
	}
	if exitCode != 1 {
		t.Fatalf("surface block assets exited with %d, want exit 1\n%s", exitCode, output)
	}
}

func TestSurfaceBlockAssetsDefinesManifestAPI(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	testkit.WriteFiles(t, tmp, map[string]string{
		"app/main.t4": `module app.main
import lib.core.surface as surface
import lib.core.block as block

func main() -> Int:
    let font: block.AssetRef = block.asset_embedded(block.asset_kind_font(), 1, 0, 0, 101)
    let icon: block.AssetRef = block.asset_icon(2, 16, 16, 202)
    let image: block.AssetRef = block.asset_image(3, 48, 32, 303)
    let missing: block.AssetRef = block.asset_missing(block.asset_kind_image(), 9)
    let remote: block.AssetRef = block.asset_remote_url(block.asset_kind_image(), 10)
    let budget: Int = block.asset_cache_budget_bytes()
    let entry_limit: Int = block.asset_cache_entry_limit()
    let manifest: block.AssetManifest = block.asset_manifest(font, icon, image, budget, entry_limit)
    let icon_tint: surface.Color = surface.Color(r: 96, g: 174, b: 244, a: 255)
    let image_tint: surface.Color = surface.Color(r: 255, g: 255, b: 255, a: 255)
    let tinted: block.ImageSpec = block.image_asset_tinted_scaled(icon, 32, 32, icon_tint, 1)
    let scaled: block.ImageSpec = block.image_asset_tinted_scaled(image, 96, 64, image_tint, 2)
    let cache_ok: Bool = block.asset_cache_validate(budget, 4096, 3, 6) == block.asset_error_ok()

    if block.asset_manifest_validate(manifest) == block.asset_error_ok() &&
       block.asset_manifest_hash(manifest) > 0 &&
       block.asset_is_embedded(font) &&
       block.asset_is_local(icon) &&
       block.asset_hash(icon) == 202 &&
       block.asset_width(image) == 48 && block.asset_height(image) == 32 &&
       cache_ok &&
       block.asset_cache_validate(0, 0, 0, 0) == block.asset_error_unbounded_cache() &&
       block.asset_resolve_status(missing) == block.asset_error_missing_fallback() &&
       block.asset_resolve_status(remote) == block.asset_error_network_rejected() &&
       block.asset_diagnostic_missing_asset() > 0 &&
       block.asset_diagnostic_network_rejected() > 0 &&
       tinted.asset_kind == block.asset_kind_icon() &&
       tinted.tint_b == 244 &&
       scaled.width == 96 && scaled.height == 64 && scaled.fit == 2:
        return 0
    return 1
`,
	})

	entry := filepath.Join(tmp, "app", "main.t4")
	world, err := compiler.LoadWorldOpt(entry, compiler.WorldOptions{
		DependencyRoots: []compiler.ModuleRoot{{
			Root: testkit.RepoRoot(t),
		}},
	})
	if err != nil {
		t.Fatalf("LoadWorldOpt(lib.core.block asset consumer): %v", err)
	}
	if _, err := compiler.CheckWorld(world); err != nil {
		t.Fatalf("CheckWorld(lib.core.block asset consumer): %v", err)
	}
}

func TestSurfaceBlockAccessibilityExampleLoadsMetadataModel(t *testing.T) {
	t.Parallel()
	entry := testkit.RepoPath(
		t,
		"examples",
		"apps",
		"surface",
		"block_render",
		"surface_block_accessibility.tetra",
	)
	world, err := compiler.LoadWorld(entry)
	if err != nil {
		t.Fatalf("LoadWorld(%s): %v", filepath.ToSlash(entry), err)
	}

	for _, module := range []string{"lib.core.surface", "lib.core.block"} {
		if _, ok := world.ByModule[module]; !ok {
			t.Fatalf(
				"surface block accessibility did not load module %s; modules=%v",
				module,
				world.ByModule,
			)
		}
	}

	if _, err := compiler.CheckWorld(world); err != nil {
		t.Fatalf("CheckWorld(surface block accessibility): %v", err)
	}
}

func TestSurfaceBlockAccessibilityExampleRunsMetadataValidation(t *testing.T) {
	t.Parallel()
	entry := testkit.RepoPath(
		t,
		"examples",
		"apps",
		"surface",
		"block_render",
		"surface_block_accessibility.tetra",
	)
	out := filepath.Join(t.TempDir(), "surface-block-accessibility")
	if _, err := compiler.BuildFileWithStatsOpt(
		entry,
		out,
		"linux-x64",
		compiler.BuildOptions{Jobs: 1},
	); err != nil {
		t.Fatalf("BuildFileWithStatsOpt(surface block accessibility): %v", err)
	}
	output, exitCode := testkit.RunBinaryCombined(t, out)
	if exitCode == 0 {
		t.Fatalf(
			"surface block accessibility exited with 0, want Surface smoke success exit 1\n%s",
			output,
		)
	}
	if exitCode != 1 {
		t.Fatalf(
			"surface block accessibility exited with %d, want exit 1\n%s",
			exitCode,
			output,
		)
	}
}

func TestSurfaceBlockSystemExampleLoadsHeadlessGoldenModel(t *testing.T) {
	t.Parallel()
	entry := testkit.RepoPath(
		t,
		"examples",
		"apps",
		"surface",
		"block_core",
		"surface_block_system.tetra",
	)
	world, err := compiler.LoadWorld(entry)
	if err != nil {
		t.Fatalf("LoadWorld(%s): %v", filepath.ToSlash(entry), err)
	}

	for _, module := range []string{"lib.core.surface", "lib.core.block"} {
		if _, ok := world.ByModule[module]; !ok {
			t.Fatalf(
				"surface block system did not load module %s; modules=%v",
				module,
				world.ByModule,
			)
		}
	}

	if _, err := compiler.CheckWorld(world); err != nil {
		t.Fatalf("CheckWorld(surface block system): %v", err)
	}
}

func TestSurfaceBlockSystemExampleRunsHeadlessGoldenValidation(t *testing.T) {
	t.Parallel()
	entry := testkit.RepoPath(
		t,
		"examples",
		"apps",
		"surface",
		"block_core",
		"surface_block_system.tetra",
	)
	out := filepath.Join(t.TempDir(), "surface-block-system")
	if _, err := compiler.BuildFileWithStatsOpt(
		entry,
		out,
		"linux-x64",
		compiler.BuildOptions{Jobs: 1},
	); err != nil {
		t.Fatalf("BuildFileWithStatsOpt(surface block system): %v", err)
	}
	output, exitCode := testkit.RunBinaryCombined(t, out)
	if exitCode == 0 {
		t.Fatalf(
			"surface block system exited with 0, want Surface smoke success exit 1\n%s",
			output,
		)
	}
	if exitCode != 1 {
		t.Fatalf("surface block system exited with %d, want exit 1\n%s", exitCode, output)
	}
}

func TestSurfaceBlockExamplesAreBlockOnlyBeautifulScenes(t *testing.T) {
	t.Parallel()
	for _, rel := range surfaceBlockBeautyExamplePaths() {
		rel := rel
		t.Run(filepath.Base(rel), func(t *testing.T) {
			t.Parallel()
			entry := testkit.RepoPath(t, strings.Split(rel, "/")...)
			raw, err := os.ReadFile(entry)
			if err != nil {
				t.Fatalf("read %s: %v", rel, err)
			}
			text := string(raw)
			lower := strings.ToLower(text)
			for _, want := range []string{
				"import lib.core.surface as surface",
				"import lib.core.block as block",
				"theme_dark",
				"theme_light",
				"block.layout_",
				"block.paint_stack",
				"block.text_",
				"block.asset_",
				"block.accessibility_",
				"block.state_selector_hover()",
				"block.state_selector_focused()",
				"block.state_selector_pressed()",
				"block.motion_",
				"scene_checksum",
			} {
				if !strings.Contains(text, want) {
					t.Fatalf("%s missing Block beauty evidence marker %q", rel, want)
				}
			}
			for _, forbidden := range []string{
				"import lib.core.widgets",
				"widgets.",
				"widgets.Button",
				"widgets.TextBox",
				"Button(",
				"TextBox(",
				"Card(",
				"Modal(",
				"react",
				"electron",
				"dom ui",
				"user js",
			} {
				if strings.Contains(text, forbidden) || strings.Contains(lower, forbidden) {
					t.Fatalf("%s contains forbidden non-Block marker %q", rel, forbidden)
				}
			}

			out := filepath.Join(t.TempDir(), strings.TrimSuffix(filepath.Base(rel), ".tetra"))
			stats, err := compiler.BuildFileWithStatsOpt(
				entry, out, "linux-x64", compiler.BuildOptions{Jobs: 1},
			)
			if err != nil {
				t.Fatalf("BuildFileWithStatsOpt(%s): %v", rel, err)
			}
			loaded := make(map[string]bool, len(stats.SourceUnits))
			for _, unit := range stats.SourceUnits {
				loaded[unit.Module] = true
			}
			for _, module := range []string{"lib.core.surface", "lib.core.block"} {
				if !loaded[module] {
					t.Fatalf("%s build did not load module %s", rel, module)
				}
			}
			output, exitCode := testkit.RunBinaryCombined(t, out)
			if exitCode != 0 {
				t.Fatalf("%s exited with %d\n%s", rel, exitCode, output)
			}
		})
	}
}

func TestSurfaceBlockAccessibilityDefinesMetadataAPI(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	testkit.WriteFiles(t, tmp, map[string]string{
		"app/main.t4": `module app.main
import lib.core.block as block

func main() -> Int:
    let label_id: block.BlockID = block.id(3)
    let submit_id: block.BlockID = block.id(4)
    let label: block.AccessibilitySpec = block.accessibility_label_for(4, submit_id)
    let primary: Int = block.action_primary()
    let submit = block.accessibility_button_labelled_by(6, label_id, primary)
    let unnamed: block.AccessibilitySpec = block.accessibility_button(0)

    if block.accessibility_focusable_has_name(submit) &&
       !block.accessibility_focusable_has_name(unnamed) &&
       block.accessibility_relationship_matches(label, submit, label_id, submit_id) &&
       block.accessibility_reading_order_matches(0, 1) &&
       block.accessibility_metadata_claim_scoped(false, false, false) &&
       !block.accessibility_metadata_claim_scoped(true, false, false) &&
       !block.accessibility_screen_reader_claim_allowed(false, true) &&
       block.accessibility_screen_reader_claim_allowed(true, true):
        return 0
    return 1
`,
	})

	entry := filepath.Join(tmp, "app", "main.t4")
	world, err := compiler.LoadWorldOpt(entry, compiler.WorldOptions{
		DependencyRoots: []compiler.ModuleRoot{{
			Root: testkit.RepoRoot(t),
		}},
	})
	if err != nil {
		t.Fatalf("LoadWorldOpt(lib.core.block accessibility consumer): %v", err)
	}
	if _, err := compiler.CheckWorld(world); err != nil {
		t.Fatalf("CheckWorld(lib.core.block accessibility consumer): %v", err)
	}
}

func TestSurfaceBlockEditableTextRejectsBorrowedStorage(t *testing.T) {
	t.Parallel()
	requireSurfaceCheckErrorContains(t, map[string]string{
		"app/main.t4": `module app.main
import lib.core.text as text

func bad_editable(xs: borrow []u8) -> text.EditableText:
    return text.editable_empty(xs.window(0, 2).borrow(), 6)

func main() -> Int:
    return 0
`,
	}, ("borrowed value derived from 'xs' cannot be passed to " +
		"non-borrow parameter 1 of 'lib.core.text.editable_empty'"))
}
