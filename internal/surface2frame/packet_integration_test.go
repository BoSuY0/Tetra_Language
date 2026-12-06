package surface2frame_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"tetra_language/compiler"
	"tetra_language/internal/evidencestop"
	frame "tetra_language/internal/surface2frame"
)

const (
	headerVersion        = 1
	headerSceneOffset    = 10
	headerTextOffset     = 12
	tagNode              = 3
	tagLayoutConstraints = 11
	tagPaintStyle        = 9
	tagAccessibility     = 10
	tagSourceLocation    = 12
	tagTokenProvenance   = 13
	tagTextStyle         = 14
)

const compiledPacketSource = `module app.main
import lib.core.scene as scene

func layout_spec(values: inout []i32, mode: Int, x: Int, y: Int, width_kind: Int, height_kind: Int, width: Int, height: Int, min_width: Int, min_height: Int, max_width: Int, max_height: Int, z: Int) -> scene.LayoutConstraints
uses mem:
    return scene.layout_constraints(values, mode, x, y, width_kind, height_kind, width, height, min_width, min_height, max_width, max_height, 64, 32, 16, 24, 32, 40, -8, 0, 8, -16, 2, 1, 320, scene.layout_align_stretch(), scene.layout_align_center(), scene.layout_justify_space_between(), scene.layout_wrap_enabled(), scene.layout_overflow_clip(), scene.layout_overflow_scroll(), 16, 9, z, 2, 2, 0, 0, 1, 1, scene.layout_dock_fill(), 48, 96, 5)

func main() -> Int
uses alloc, io, mem:
    var words: []i32 = core.make_i32(4096)
    var text_bytes: []u8 = core.make_u8(2048)
    var root_layout_words: []i32 = core.make_i32(scene.layout_constraints_word_count())
    var node_layout_words: []i32 = core.make_i32(scene.layout_constraints_word_count())
    var arena: scene.SceneArena = scene.arena_init_for_window(words, text_bytes, 77)
    if scene.begin_scene(arena) != scene.error_ok():
        return 1

    let root_label: scene.TextRef = scene.draft_text(arena, "Surface root")
    let root_layout: scene.LayoutRef = scene.draft_layout_constraints(arena, layout_spec(root_layout_words, scene.layout_mode_column(), 0, 0, scene.layout_size_fill(), scene.layout_size_fill(), 81920, 51200, 0, 0, 81920, 51200, 0))
    let root: scene.NodeRef = scene.draft_node_resolved(arena, scene.key(1, 10), scene.ref_none(), root_label, scene.paint_none(), root_layout, scene.interaction_none(), scene.state_none(), scene.motion_none(), scene.asset_none(), 6, root_label, scene.text_none(), 0, false)

    let content: scene.TextRef = scene.draft_text(arena, "Привіт, Surface 👋")
    let label: scene.TextRef = scene.draft_text(arena, "Канонічна кнопка")
    let description: scene.TextRef = scene.draft_text(arena, "Точний renderer input")
    let value: scene.TextRef = scene.draft_text(arena, "Увімкнено")
    let paint: scene.PaintRef = scene.draft_paint_style(arena, scene.paint_layer(4, 11, 22, 33, 244, 14, 3, 17, -4, 9), scene.corner_radii(6, 10, 14, 18), scene.gradient_props(2, 0, 0, 6400, 3200, 287454020, 0, 1432778632, 65536, 1), scene.shadow_props(16909060, 5, 7, 19, 3, 2, 224))
    let layout: scene.LayoutRef = scene.draft_layout_constraints(arena, layout_spec(node_layout_words, scene.layout_mode_grid(), 64, 128, scene.layout_size_fixed(), scene.layout_size_intrinsic(), 2048, 512, 320, 192, 4096, 2048, 7))
    let input: scene.InteractionRef = scene.draft_interaction(arena, scene.interaction_props(101, 102, 103, 104, 7, 29, 5, 2, 3, 4))
    let state: scene.StateRef = scene.draft_state(arena, scene.state_props(12, 91, 1234, 5678, 1, 0, 1, 0))
    let motion: scene.MotionRef = scene.draft_motion(arena, scene.motion_props(180, 20, 6, 13, -32, 48, 64, 72, 0, 255))
    var asset_hash: []i32 = core.make_i32(8)
    asset_hash[0] = 1985229328
    asset_hash[1] = 19088743
    asset_hash[2] = 31
    asset_hash[3] = 47
    asset_hash[4] = 63
    asset_hash[5] = 79
    asset_hash[6] = 95
    asset_hash[7] = 111
    let asset: scene.AssetRef = scene.draft_asset(arena, scene.asset_props(3, asset_hash, 96, 96, 5, 8192, 2))
    let accessibility: scene.AccessibilityRef = scene.draft_accessibility(arena, 7, label, description, value, scene.key(1, 10), scene.key(1, 10), 31, false, 4, 9)
    let language: scene.TextRef = scene.draft_text(arena, "uk-UA")
    let text_style: scene.TextStyleRef = scene.draft_text_style(arena, scene.text_style_props(3, 1152, 650, 100, 1, 287454020, 2, 1536, 1, language, 5, 9))
    let node: scene.NodeRef = scene.draft_node_styled_accessible(arena, scene.key(79225, 149120), root, content, paint, layout, input, state, motion, asset, text_style, accessibility)
    let source_path: scene.TextRef = scene.draft_text(arena, "app/main.tetra")
    if scene.node_ref_is_none(node) || scene.draft_source_location(arena, scene.key(79225, 149120), source_path, 27, 9, 1) != scene.error_ok() || scene.draft_token_provenance(arena, scene.key(79225, 149120), 17, 5, 1, 11, 22, 33, 244) != scene.error_ok() || scene.commit_scene(arena) != scene.error_ok():
        return 2

    let resolved: scene.ResolvedScene = scene.resolved_scene(arena)
    let required: Int = scene.frame_packet_required_bytes(arena, resolved)
    if required <= 0:
        return 3
    var packet: []u8 = core.make_u8(required)
    if scene.write_frame_packet(arena, resolved, 81920, 51200, 80, packet) != required:
        return 4
    print(packet)
    return 0
`

const compiledHostPacketSource = `module app.main
import lib.core.surface_host_v2 as host

func main() -> Int
uses alloc, io, mem:
    var display: []u8 = core.make_u8(3)
    display[0] = 11
    display[1] = 12
    display[2] = 13
    var resources: []u8 = core.make_u8(5)
    resources[0] = 21
    resources[4] = 25
    var damage: []u8 = core.make_u8(8)
    damage[0] = 31
    damage[7] = 38
    var metrics: []u8 = core.make_u8(host.metrics_section_required_bytes())
    if host.write_metrics_section(metrics, 70, 7, 4200, 1700, 4, 8192, 700, 33, 2) != metrics.len:
        return 3
    var accessibility: []u8 = core.make_u8(2)
    accessibility[0] = 51
    accessibility[1] = 52
    var hashes: []i32 = core.make_i32(24)
    var index: Int = 0
    while index < hashes.len:
        hashes[index] = 1000 + index
        index = index + 1
    let required: Int = host.packet_required_bytes(display, resources, damage, metrics, accessibility)
    if required <= 0:
        return 1
    var packet: []u8 = core.make_u8(required)
    if host.write_packet(packet, 9, 70, 8192, 5120, 80, 71, display, resources, damage, metrics, accessibility, hashes) != required:
        return 2
    print(packet)
    return 0
`

func TestCompiledTetraHostPacketV2IsConsumedWithoutCopiesOrEnrichment(t *testing.T) {
	raw := compileAndRunPacket(t, "surface_host_v2", compiledHostPacketSource,
		compiler.MemoryRuntimeLegacy)
	decoded, err := frame.DecodeHostPacket(raw)
	if err != nil {
		t.Fatalf("DecodeHostPacket compiled Tetra packet: %v", err)
	}
	if decoded.WindowID != 9 || decoded.Generation != 70 || decoded.AccessibilityGeneration != 71 ||
		!bytes.Equal(decoded.Sections[0], []byte{11, 12, 13}) ||
		!bytes.Equal(decoded.Sections[1], []byte{21, 0, 0, 0, 25}) ||
		!bytes.Equal(decoded.Sections[2], []byte{31, 0, 0, 0, 0, 0, 0, 38}) ||
		decoded.RuntimeMetrics.Generation != 70 || decoded.RuntimeMetrics.AllocatedBytes != 8192 ||
		decoded.Hashes[2][7] != 1023 {
		t.Fatalf("compiled Host ABI v2 packet was not lossless: %#v", decoded)
	}
}

func TestCompiledTetraFramePacketIsConsumedLosslesslyWithoutFilenameBranching(t *testing.T) {
	first := compileAndRunPacket(t, "surface_morph_rendered_studio_shell.tetra",
		compiledPacketSource, compiler.MemoryRuntimeAuto)
	second := compileAndRunPacket(t, "unrelated_surface_source",
		compiledPacketSource, compiler.MemoryRuntimeAuto)
	if !bytes.Equal(first, second) {
		t.Fatal("canonical packet changed when only the source filename changed")
	}

	decoded, err := frame.Decode(first)
	if err != nil {
		limit := len(first)
		if limit > 32 {
			limit = 32
		}
		t.Fatalf("Decode compiled Tetra packet: %v; first bytes=%x", err, first[:limit])
	}
	if decoded.Version != 2 || decoded.WindowID != 77 || decoded.Width26_6 != 81920 ||
		decoded.Height26_6 != 51200 || decoded.Scale26_6 != 80 || decoded.Generation <= 0 {
		t.Fatalf("frame metadata = %#v", decoded)
	}
	if decoded.Scene.Version != 2 || decoded.Scene.NodeCount != 2 {
		t.Fatalf("scene identity = version %d nodes %d", decoded.Scene.Version, decoded.Scene.NodeCount)
	}
	otherWindowRaw := compileAndRunPacket(
		t,
		"other_window",
		strings.Replace(compiledPacketSource, "arena_init_for_window(words, text_bytes, 77)", "arena_init_for_window(words, text_bytes, 78)", 1),
		compiler.MemoryRuntimeAuto,
	)
	otherWindow, err := frame.Decode(otherWindowRaw)
	if err != nil {
		t.Fatalf("Decode other-window packet: %v", err)
	}
	if otherWindow.WindowID != 78 || !equalWords(decoded.Scene.Words, otherWindow.Scene.Words) ||
		!bytes.Equal(decoded.Scene.Text, otherWindow.Scene.Text) {
		t.Fatal("canonical scene payload changed across runtime window/generation identities")
	}
	if !bytes.Contains(decoded.Scene.Text, []byte("Привіт, Surface 👋")) ||
		!bytes.Contains(decoded.Scene.Text, []byte("Точний renderer input")) {
		t.Fatalf("exact UTF-8 text missing from packet: %q", decoded.Scene.Text)
	}

	paint := requireRecordTag(t, decoded, tagPaintStyle)
	if got := paint.Words[1:]; len(got) != 31 || got[0] != 4 || got[1] != 11 ||
		got[8] != -4 || got[10] != 6 || got[13] != 18 || got[14] != 2 || got[24] != 16909060 ||
		got[27] != 19 || got[30] != 224 {
		t.Fatalf("paint style was not lossless: %v", got)
	}
	layouts := decoded.Scene.RecordsByTag(tagLayoutConstraints)
	if len(layouts) != 2 || layouts[1].Words[1] != frame.LayoutGrid || layouts[1].Words[2] != 64 ||
		layouts[1].Words[3] != 128 || layouts[1].Words[4] != frame.LayoutSizeFixed || layouts[1].Words[5] != frame.LayoutSizeIntrinsic || layouts[1].Words[6] != 2048 || layouts[1].Words[43] != 5 {
		t.Fatalf("layout records were not lossless: %#v", layouts)
	}
	typedLayout, ok := layouts[1].LayoutConstraints()
	if !ok || typedLayout.MaxWidth26_6 != 4096 || typedLayout.PaddingBottom26_6 != 40 || typedLayout.MarginBottom26_6 != -16 || typedLayout.AspectNumerator != 16 || typedLayout.ZIndex != 7 {
		t.Fatalf("typed canonical layout decode mismatch: %#v ok=%v", typedLayout, ok)
	}
	style := requireRecordTag(t, decoded, tagTextStyle)
	typedStyle, ok := style.TextStyle()
	if !ok || typedStyle.FontStack != 3 || typedStyle.Size26_6 != 1152 || typedStyle.Weight != 650 ||
		typedStyle.Stretch != 100 || typedStyle.Slant != 1 || typedStyle.ColorRGBA != 287454020 ||
		typedStyle.LetterSpacing26_6 != 2 || typedStyle.LineHeight26_6 != 1536 ||
		typedStyle.Direction != 1 || typedStyle.FeatureBits != 5 || typedStyle.Flags != 9 {
		t.Fatalf("typed canonical text style decode mismatch: %#v ok=%v", typedStyle, ok)
	}
	languageRecords := decoded.Scene.RecordsByTag(1)
	if typedStyle.LanguageRecordOffset < 0 || !bytes.Contains(decoded.Scene.Text, []byte("uk-UA")) || len(languageRecords) < 1 {
		t.Fatalf("canonical text style language was not retained: style=%#v text=%q", typedStyle, decoded.Scene.Text)
	}
	a11y := decoded.Scene.RecordsByTag(tagAccessibility)
	if len(a11y) != 2 || a11y[1].Words[1] != 7 || a11y[1].Words[5] != 1 ||
		a11y[1].Words[6] != 10 || a11y[1].Words[9] != 31 || a11y[1].Words[11] != 4 ||
		a11y[1].Words[12] != 9 {
		t.Fatalf("accessibility record was not lossless: %#v", a11y)
	}
	sources := decoded.Scene.RecordsByTag(tagSourceLocation)
	if len(sources) != 1 || sources[0].Words[1] != 79225 || sources[0].Words[2] != 149120 ||
		sources[0].Words[4] != 27 || sources[0].Words[5] != 9 || sources[0].Words[6] != 1 {
		t.Fatalf("source location was not lossless: %#v", sources)
	}
	tokens := decoded.Scene.RecordsByTag(tagTokenProvenance)
	if len(tokens) != 1 || tokens[0].Words[3] != 17 || tokens[0].Words[4] != 5 ||
		tokens[0].Words[5] != 1 || tokens[0].Words[6] != 11 || tokens[0].Words[9] != 244 {
		t.Fatalf("token provenance was not lossless: %#v", tokens)
	}

	t.Run("truncated", func(t *testing.T) {
		_, err := frame.Decode(first[:len(first)-1])
		if !errors.Is(err, frame.ErrMalformedPacket) {
			t.Fatalf("Decode truncated error = %v", err)
		}
	})
	t.Run("unsupported version", func(t *testing.T) {
		bad := clonePacket(first)
		putHeaderWord(bad, headerVersion, 99)
		_, err := frame.Decode(bad)
		if !errors.Is(err, frame.ErrUnsupportedVersion) {
			t.Fatalf("Decode version error = %v", err)
		}
	})
	t.Run("unknown record tag", func(t *testing.T) {
		bad := clonePacket(first)
		putSceneWord(bad, decoded.Scene.Records[0].Offset, 99)
		_, err := frame.Decode(bad)
		if !errors.Is(err, frame.ErrMalformedScene) {
			t.Fatalf("Decode unknown tag error = %v", err)
		}
	})
	t.Run("parent points into record payload", func(t *testing.T) {
		bad := clonePacket(first)
		nodes := decoded.Scene.RecordsByTag(tagNode)
		putSceneWord(bad, nodes[1].Offset+3, nodes[0].Offset+1)
		_, err := frame.Decode(bad)
		if !errors.Is(err, frame.ErrMalformedScene) {
			t.Fatalf("Decode payload parent error = %v", err)
		}
	})
	t.Run("invalid UTF-8", func(t *testing.T) {
		bad := clonePacket(first)
		textOffset := int(binary.LittleEndian.Uint32(bad[headerTextOffset*4:]))
		bad[textOffset] = 0xff
		_, err := frame.Decode(bad)
		if !errors.Is(err, frame.ErrMalformedScene) {
			t.Fatalf("Decode invalid UTF-8 error = %v", err)
		}
	})
	t.Run("invalid source location", func(t *testing.T) {
		bad := clonePacket(first)
		putSceneWord(bad, sources[0].Offset+4, 0)
		_, err := frame.Decode(bad)
		if !errors.Is(err, frame.ErrMalformedScene) {
			t.Fatalf("Decode invalid source location error = %v", err)
		}
	})
	t.Run("invalid token provenance", func(t *testing.T) {
		bad := clonePacket(first)
		putSceneWord(bad, tokens[0].Offset+10, 1)
		_, err := frame.Decode(bad)
		if !errors.Is(err, frame.ErrMalformedScene) {
			t.Fatalf("Decode invalid token provenance error = %v", err)
		}
	})
}

func requireRecordTag(t *testing.T, decoded frame.FramePacket, tag int32) frame.Record {
	t.Helper()
	records := decoded.Scene.RecordsByTag(tag)
	if len(records) != 1 {
		t.Fatalf("records with tag %d = %d, want 1", tag, len(records))
	}
	return records[0]
}

func clonePacket(packet []byte) []byte {
	return append([]byte(nil), packet...)
}

func putHeaderWord(packet []byte, index int, value int32) {
	binary.LittleEndian.PutUint32(packet[index*4:], uint32(value))
}

func putSceneWord(packet []byte, index int32, value int32) {
	sceneOffset := int(binary.LittleEndian.Uint32(packet[headerSceneOffset*4:]))
	binary.LittleEndian.PutUint32(packet[sceneOffset+int(index)*4:], uint32(value))
}

func equalWords(left, right []int32) bool {
	if len(left) != len(right) {
		return false
	}
	for i := range left {
		if left[i] != right[i] {
			return false
		}
	}
	return true
}

func compileAndRunPacket(
	t *testing.T, sourcePathHint, source string, policy compiler.MemoryRuntimePolicy,
) []byte {
	t.Helper()
	root := repositoryRoot(t)
	dir := filepath.Join(t.TempDir(), sourcePathHint)
	sourceDir := filepath.Join(dir, "app")
	if err := os.MkdirAll(sourceDir, 0o755); err != nil {
		t.Fatalf("create source directory: %v", err)
	}
	entry := filepath.Join(sourceDir, "main.t4")
	if err := os.WriteFile(entry, []byte(source), 0o644); err != nil {
		t.Fatalf("write Tetra source: %v", err)
	}
	out := filepath.Join(dir, "packet-producer")
	if _, err := compiler.BuildFileWithStatsOpt(entry, out, "linux-x64", compiler.BuildOptions{
		DependencyRoots:     []compiler.ModuleRoot{{Root: root}},
		Jobs:                1,
		MemoryRuntimePolicy: policy,
	}); err != nil {
		t.Fatalf("build compiled Tetra packet producer: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, out)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := evidencestop.Run(cmd); err != nil {
		t.Fatalf("run compiled Tetra packet producer: %v; stderr: %s", err, stderr.String())
	}
	raw := stdout.Bytes()
	if len(raw) == 0 {
		t.Fatal("compiled Tetra packet producer emitted no bytes")
	}
	return raw
}

func repositoryRoot(t *testing.T) string {
	t.Helper()
	_, current, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("resolve test source path")
	}
	return filepath.Clean(filepath.Join(filepath.Dir(current), "..", ".."))
}
