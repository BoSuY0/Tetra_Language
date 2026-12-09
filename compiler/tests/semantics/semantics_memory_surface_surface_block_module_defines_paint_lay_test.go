package compiler_test

import (
	"path/filepath"
	"testing"
	compiler "tetra_language/compiler"
	"tetra_language/compiler/tests/testkit"
)

func TestSurfaceBlockModuleDefinesPaintLayerGrammar(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	testkit.WriteFiles(t, tmp, map[string]string{
		"app/main.t4": `module app.main
import lib.core.surface as surface
import lib.core.draw as draw
import lib.core.block as block

func main() -> Int
uses alloc, mem:
    let rect: surface.Rect = surface.Rect(x: 4, y: 4, w: 32, h: 20)
    let bg: surface.Color = surface.Color(r: 20, g: 28, b: 36, a: 255)
    let fill_color: surface.Color = surface.Color(r: 42, g: 108, b: 214, a: 255)
    let hi_color: surface.Color = surface.Color(r: 88, g: 180, b: 132, a: 255)
    let border_color: surface.Color = surface.Color(r: 225, g: 232, b: 240, a: 255)
    let shadow_color: surface.Color = surface.Color(r: 0, g: 0, b: 0, a: 96)
    let outline_color: surface.Color = surface.Color(r: 246, g: 205, b: 92, a: 255)

    let fill: block.PaintLayer = block.paint_layer_fill_radius(fill_color, 8)
    let gradient: block.PaintLayer = block.paint_layer_linear_gradient(fill_color, hi_color, 8)
    let border: block.PaintLayer = block.paint_layer_border(border_color, 1, 8)
    let shadow: block.PaintLayer = block.paint_layer_shadow(shadow_color, 12, 0, 4)
    let outline: block.PaintLayer = block.paint_layer_outline(outline_color, 2, 10)
    let paint: block.PaintSpec = block.paint_stack5(fill, gradient, border, shadow, outline)
    let flags: Int = block.paint_feature_flags(paint)
    let command0: Int = block.paint_resolve_command(paint, 0)
    let command1: Int = block.paint_resolve_command(paint, 1)
    let command2: Int = block.paint_resolve_command(paint, 2)
    let command3: Int = block.paint_resolve_command(paint, 3)
    let command4: Int = block.paint_resolve_command(paint, 4)
    let valid: Int = block.paint_validate_visual_grammar(paint)

    var pixels: []u8 = core.make_u8(32 * 24 * 4)
    let surface_ref: surface.Surface = surface.Surface(handle: 0, width: 32, height: 24)
    var frame: surface.Frame = surface.Frame(
        surface: surface_ref,
        width: 32,
        height: 24,
        stride: 128,
        pixels: pixels,
    )
    var ctx: draw.DrawContext = draw.DrawContext(frame: frame)
    let clear_ok: Int = draw.clear(ctx, bg)
    let shadow_ok: Int = draw.box_shadow_approx(ctx, rect, 8, 12, 0, 4, shadow_color)
    let gradient_ok: Int = draw.linear_gradient_rect(ctx, rect, fill_color, hi_color)
    let fill_ok: Int = draw.rounded_rect(ctx, rect, 8, fill_color)
    let border_ok: Int = draw.rounded_rect_outline(ctx, rect, 8, 1, border_color)

    let blur: block.PaintLayer = block.paint_layer_blur(16)
    let invalid_blur: block.PaintSpec = block.paint_from_layer(blur)
    let blur_status: Int = block.paint_validate(invalid_blur)
    let shadow_drawn: Bool = shadow_ok == draw.paint_command_shadow()
    let gradient_drawn: Bool = gradient_ok == draw.paint_command_gradient()
    let fill_drawn: Bool = fill_ok == draw.paint_command_fill()
    let border_drawn: Bool = border_ok == draw.paint_command_border()

    if valid == block.paint_error_ok() &&
       blur_status == block.paint_error_unsupported_blur() &&
       block.paint_has_feature(flags, block.paint_feature_fill()) &&
       block.paint_has_feature(flags, block.paint_feature_border()) &&
       block.paint_has_feature(flags, block.paint_feature_radius()) &&
       block.paint_has_feature(flags, block.paint_feature_shadow()) &&
       block.paint_has_feature(flags, block.paint_feature_outline()) &&
       block.paint_has_feature(flags, block.paint_feature_gradient()) &&
       command0 == block.paint_command_fill() &&
       command1 == block.paint_command_gradient() &&
       command2 == block.paint_command_border() &&
       command3 == block.paint_command_shadow() &&
       command4 == block.paint_command_outline() &&
       clear_ok == 0 && shadow_drawn && gradient_drawn &&
       fill_drawn && border_drawn:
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
		t.Fatalf("CheckWorld(lib.core.block paint consumer): %v", err)
	}
}
