package compiler_test

import (
	"fmt"
	"maps"
	"slices"
	"testing"
)

func TestGeneratedUnicodeLineBreakReportsExactRow(t *testing.T) {
	t.Parallel()
	all := loadLineBreakCases(t, 768)
	for _, row := range []struct{ first, count, offset int }{
		{128, 48, 41}, {0, 128, 41}, {512, 256, 255},
	} {
		t.Run(fmt.Sprint(row.count), func(t *testing.T) {
			cases := slices.Clone(all[row.first : row.first+row.count])
			cases[row.offset].breaks = slices.Clone(cases[row.offset].breaks)
			cases[row.offset].breaks[0] = !cases[row.offset].breaks[0]
			output, exit := buildAndRunSurfaceText(t, generatedUnicodeLineBreakSource(row.first, cases))
			want := fmt.Sprintf("F%06x000002", row.first+row.offset)
			if exit != 1 || output != want {
				t.Fatalf("output=%q exit=%d; want %q and exit 1", output, exit, want)
			}
		})
	}
}

func TestGeneratedUnicodeBidiReportsExactRow(t *testing.T) {
	t.Parallel()
	const first = 12
	cases := loadBidiCharacterCases(t, first+1)[first:]
	cases[0].levels = slices.Clone(cases[0].levels)
	cases[0].levels[0]++
	output, exit := buildAndRunSurfaceText(t, generatedUnicodeBidiSource(first, cases))
	if exit != 1 || output != "F00000c000002" {
		t.Fatalf("row %d diagnostic changed: output=%q exit=%d", first, output, exit)
	}
}

func TestGeneratedUnicodeGraphemeReportsExactRow(t *testing.T) {
	t.Parallel()
	// The old modulo return code for row 40 was 42, the success status.
	const last = 40
	cases := loadUnicode17GraphemeBreakCases(t)[:last+1]
	cases[last].breaks = maps.Clone(cases[last].breaks)
	cases[last].breaks[0] = !cases[last].breaks[0]
	output, exit := buildAndRunSurfaceText(t, generatedUnicodeGraphemeSource(cases))
	if exit != 1 || output != "F000028000001" {
		t.Fatalf("row %d diagnostic changed: output=%q exit=%d", last, output, exit)
	}
}

func TestOrdinaryPackedLineBreakReportsExactRow(t *testing.T) {
	t.Parallel()
	path := lineBreakConformanceSuite.executable(t)
	const first = 512
	cases := loadLineBreakCases(t, first+256)[first:]
	for _, offset := range []int{41, 255} {
		t.Run(fmt.Sprint(offset), func(t *testing.T) {
			bad := slices.Clone(cases)
			bad[offset].breaks = slices.Clone(bad[offset].breaks)
			bad[offset].breaks[0] = !bad[offset].breaks[0]
			frame := lineBreakConformanceFrame(t, first, bad)
			status := fmt.Sprintf("F%06x000002", first+offset)
			checkUnicodeConformanceFrame(t, path, frame, status, 1)
		})
	}
}

func TestOrdinaryPackedBidiReportsExactRow(t *testing.T) {
	t.Parallel()
	const row = 12
	cases := loadBidiCharacterCases(t, row+1)[row:]
	bad := cases[0]
	bad.levels = slices.Clone(bad.levels)
	bad.levels[0]++
	path := bidiConformanceSuite.executable(t)
	checkUnicodeConformanceFrame(
		t, path, bidiConformanceFrame(t, row, []bidiCharacterCase{bad}), "F00000c000002", 1,
	)
	checkUnicodeRowsPassed(t, path, bidiConformanceFrame(t, row, cases), 1)
}
