package command

import (
	"strings"
	"testing"
)

func validBlockBeautySource(extra string) string {
	return ("module examples.apps.surface.block_apps.surface_block_command_palet" +
		"te\n\nimport lib.core.surface as surface\nimport lib.core.bloc" +
		"k as block\n\nfunc theme_dark() -> surface.Color:\n    return " +
		"surface.Color(r: 14, g: 18, b: 22, a: 255)\n\nfunc theme_light" +
		"() -> surface.Color:\n    return surface.Color(r: 248, g: 250," +
		" b: 252, a: 255)\n\nfunc scene_checksum() -> Int:\n    let rec" +
		"t: surface.Rect = surface.Rect(x: 0, y: 0, w: 320, h: 200)\n  " +
		"  let paint: block.PaintSpec = block.paint_stack3(block.paint_" +
		"layer_fill_radius(theme_dark(), 8), block.paint_layer_border(t" +
		"heme_light(), 1, 8), block.paint_layer_shadow(surface.Color(r:" +
		" 0, g: 0, b: 0, a: 80), 14, 0, 6))\n    let text: block.TextSp" +
		"ec = block.text_styled(12, theme_light(), block.text_family_ui" +
		"(), 14, 600, 18, block.text_align_start(), block.text_wrap_non" +
		"e(), block.text_overflow_ellipsis(), 255)\n    let asset: bloc" +
		"k.AssetRef = block.asset_icon(1, 16, 16, 101)\n    let props: " +
		"block.BlockProps = block.props(block.layout_row(rect, 8), pain" +
		"t, text, block.image_asset(asset, 16, 16), block.input_clickab" +
		"le(), block.event_click(block.action_primary()), block.state_i" +
		"nteractive(), block.motion_fast(), block.accessibility_button(" +
		"12), asset)\n    let item: block.Block = block.make(block.id(1" +
		"), block.id_none(), props)\n    let hover: block.StateSelector" +
		" = block.state_selector_hover()\n    let focus: block.StateSel" +
		"ector = block.state_selector_focused()\n    let pressed: block" +
		".StateSelector = block.state_selector_pressed()\n    if block." +
		"id_value(item.id) == 1 && block.state_selector_matches(hover, " +
		"hover) && block.state_selector_matches(focus, focus) && block." +
		"state_selector_matches(pressed, pressed):\n        return bloc" +
		"k.paint_feature_flags(paint) + props.motion_ms + props.accessi" +
		"bility_role\n    return 0\n") + extra
}

func TestValidateExampleSourceRejectsCoreWidgetButtonUsage(t *testing.T) {
	err := validateExampleSource(
		"examples/apps/surface/block_apps/surface_block_command_palette.tetra",
		validBlockBeautySource(`
import lib.core.widgets as widgets

func forbidden() -> Int:
    return widgets.action_save()
`),
	)
	if err == nil || !strings.Contains(err.Error(), "forbidden") {
		t.Fatalf(
			"validateExampleSource widget usage err = %v, want forbidden marker error",
			err,
		)
	}
}

func TestValidateExampleSourceRejectsMissingAccessibilityRoles(t *testing.T) {
	source := strings.ReplaceAll(
		validBlockBeautySource(""),
		"block.accessibility_button(12)",
		"block.accessibility_none()",
	)
	err := validateExampleSource(
		"examples/apps/surface/block_apps/surface_block_command_palette.tetra",
		source,
	)
	if err == nil || !strings.Contains(err.Error(), "accessibility") {
		t.Fatalf(
			"validateExampleSource missing accessibility err = %v, want accessibility error",
			err,
		)
	}
}

func TestValidateExampleSourceRejectsMissingHoverFocusPressedEvidence(t *testing.T) {
	source := strings.ReplaceAll(
		validBlockBeautySource(""),
		"    let pressed: block.StateSelector = block.state_selector_pressed()\n",
		"",
	)
	err := validateExampleSource(
		"examples/apps/surface/block_apps/surface_block_command_palette.tetra",
		source,
	)
	if err == nil || !strings.Contains(err.Error(), "state") {
		t.Fatalf(
			"validateExampleSource missing state err = %v, want state evidence error",
			err,
		)
	}
}

func TestValidateExampleSourceAcceptsBlockOnlyBeautyEvidence(t *testing.T) {
	if err := validateExampleSource(
		"examples/apps/surface/block_apps/surface_block_command_palette.tetra",
		validBlockBeautySource(""),
	); err != nil {
		t.Fatalf("validateExampleSource valid Block-only beauty source: %v", err)
	}
}
