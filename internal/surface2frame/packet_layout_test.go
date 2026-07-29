package surface2frame

import (
	"errors"
	"testing"
)

func TestDecodeCanonicalLayoutConstraintsTypedAndValidated(t *testing.T) {
	words := canonicalLayoutSceneWords()
	scene, err := decodeScene(words, nil, 1, canonicalSceneVersion)
	if err != nil {
		t.Fatalf("decodeScene canonical layout: %v", err)
	}
	records := scene.RecordsByTag(tagLayoutConstraints)
	if len(records) != 1 {
		t.Fatalf("canonical layout records = %d, want 1", len(records))
	}
	got, ok := records[0].LayoutConstraints()
	if !ok {
		t.Fatal("canonical layout record did not expose its typed value")
	}
	if got.Mode != LayoutGrid || got.X26_6 != -64 || got.Y26_6 != 128 ||
		got.WidthKind != LayoutSizeFill || got.HeightKind != LayoutSizeIntrinsic ||
		got.Width26_6 != 2048 || got.MinWidth26_6 != 320 || got.MaxHeight26_6 != 2048 ||
		got.PaddingRight26_6 != 192 || got.MarginBottom26_6 != -64 ||
		got.JustifyContent != LayoutJustifySpaceBetween || got.OverflowY != LayoutOverflowScroll ||
		got.AspectNumerator != 16 || got.AspectDenominator != 9 || got.ZIndex != 7 ||
		got.GridColumns != 4 || got.GridRow != 2 || got.GridColumnSpan != 2 ||
		got.Dock != LayoutDockRight || got.ScrollY26_6 != 160 || got.Flags != 5 {
		t.Fatalf("typed canonical layout was not lossless: %#v", got)
	}
	styles := scene.RecordsByTag(tagTextStyle)
	if len(styles) != 1 {
		t.Fatalf("canonical text style records = %d, want 1", len(styles))
	}
	style, ok := styles[0].TextStyle()
	if !ok || style.FontStack != 3 || style.Size26_6 != 18*64 || style.Weight != 650 ||
		style.Stretch != 100 || style.Slant != 1 || style.ColorRGBA != 0x11223344 ||
		style.LetterSpacing26_6 != 2 || style.LineHeight26_6 != 24*64 ||
		style.Direction != 1 || style.LanguageRecordOffset != -1 ||
		style.FeatureBits != 5 || style.Flags != 9 {
		t.Fatalf("typed canonical text style was not lossless: %#v ok=%v", style, ok)
	}

	t.Run("invalid enum", func(t *testing.T) {
		bad := append([]int32(nil), words...)
		bad[6+1] = 99
		_, err := decodeScene(bad, nil, 1, canonicalSceneVersion)
		if !errors.Is(err, ErrMalformedScene) {
			t.Fatalf("invalid layout mode error = %v", err)
		}
	})
	t.Run("node typed ref rejects legacy payload word", func(t *testing.T) {
		bad := append([]int32(nil), words...)
		bad[77+7] = 7
		_, err := decodeScene(bad, nil, 1, canonicalSceneVersion)
		if !errors.Is(err, ErrMalformedScene) {
			t.Fatalf("invalid node layout ref error = %v", err)
		}
	})
	t.Run("invalid text style range", func(t *testing.T) {
		bad := append([]int32(nil), words...)
		bad[50+3] = 1001
		_, err := decodeScene(bad, nil, 1, canonicalSceneVersion)
		if !errors.Is(err, ErrMalformedScene) {
			t.Fatalf("invalid text style weight error = %v", err)
		}
	})
	t.Run("node rejects non-style reference", func(t *testing.T) {
		bad := append([]int32(nil), words...)
		bad[77+13] = 6
		_, err := decodeScene(bad, nil, 1, canonicalSceneVersion)
		if !errors.Is(err, ErrMalformedScene) {
			t.Fatalf("invalid node text style ref error = %v", err)
		}
	})
}

func canonicalLayoutSceneWords() []int32 {
	const layoutOffset int32 = 6
	const textStyleOffset int32 = layoutOffset + 44
	const a11yOffset int32 = textStyleOffset + 14
	const nodeOffset int32 = a11yOffset + 13
	words := []int32{
		sceneMagic, canonicalSceneVersion, nodeOffset + 14, 0, 1, 0,
		tagLayoutConstraints,
		LayoutGrid, -64, 128, LayoutSizeFill, LayoutSizeIntrinsic, 2048, 1024,
		320, 192, 4096, 2048, 96, 32,
		64, 128, 192, 256, -32, 16, 48, -64,
		2, 1, 640, LayoutAlignStretch, LayoutAlignCenter, LayoutJustifySpaceBetween,
		LayoutWrapEnabled, LayoutOverflowClip, LayoutOverflowScroll,
		16, 9, 7, 4, 3, 1, 2, 2, 1, LayoutDockRight, 80, 160, 5,
		tagTextStyle, 3, 18 * 64, 650, 100, 1, 0x11223344, 2, 24 * 64, 1, -1, 5, 9, 0,
		tagAccessibility, 0, -1, -1, -1, -1, -1, -1, -1, 0, 0, -1, -1,
		tagNode, 1, 1, -1, -1, -1, -1, layoutOffset, -1, -1, -1, -1, a11yOffset, textStyleOffset,
	}
	return words
}
