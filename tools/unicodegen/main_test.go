package main

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPinnedUnicode17SourcesAndGeneratedTableAreDeterministic(t *testing.T) {
	root := filepath.Join("..", "..")
	sourceDir := filepath.Join("testdata", unicodeVersion)
	if err := verifyPinnedSources(sourceDir); err != nil {
		t.Fatal(err)
	}
	want, err := generate(sourceDir)
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(root, "lib", "core", "surface", "text.parts", "grapheme_data.tetra"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatal("generated grapheme table is stale; run go run ./tools/unicodegen")
	}
}

func TestPinnedUnicode17BidiAndLineBreakFixturesAreOfficialAndComplete(t *testing.T) {
	tests := []struct {
		name      string
		sha256    string
		minCases  int
		firstLine string
	}{
		{"BidiCharacterTest.txt.gz", "a3e6e905ab5afbe318a96df5401d0372a04cd73ef139ab5e3cf0ae241c255488", 90000, "# BidiCharacterTest-17.0.0.txt"},
		{"LineBreakTest.txt.gz", "e69884e0dde6a8724873f885d68c52dc14518abf9ae4ca9e2283b8773db3b752", 19000, "# LineBreakTest-17.0.0.txt"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			file, err := os.Open(filepath.Join("testdata", unicodeVersion, test.name))
			if err != nil {
				t.Fatal(err)
			}
			decompressed, err := gzip.NewReader(file)
			if err != nil {
				file.Close()
				t.Fatal(err)
			}
			contents, err := io.ReadAll(decompressed)
			decompressed.Close()
			file.Close()
			if err != nil {
				t.Fatal(err)
			}
			if got := fmt.Sprintf("%x", sha256.Sum256(contents)); got != test.sha256 {
				t.Fatalf("decompressed SHA-256 = %s, want %s", got, test.sha256)
			}
			if !strings.HasPrefix(string(contents), test.firstLine) {
				t.Fatalf("fixture does not start with %q", test.firstLine)
			}
			cases := 0
			for _, line := range strings.Split(string(contents), "\n") {
				line = strings.TrimSpace(strings.SplitN(line, "#", 2)[0])
				if line != "" {
					cases++
				}
			}
			if cases < test.minCases {
				t.Fatalf("fixture coverage unexpectedly small: %d", cases)
			}
		})
	}
}

func TestGeneratedUnicode17TablesContainBidiBracketsAndLineBreakData(t *testing.T) {
	generated, err := generate(filepath.Join("testdata", unicodeVersion))
	if err != nil {
		t.Fatal(err)
	}
	for _, symbol := range []string{
		"func unicode_bidi_class(codepoint: Int) -> Int:",
		"func unicode_bidi_bracket(codepoint: Int) -> Int:",
		"func unicode_bidi_bracket_kind(codepoint: Int) -> Int:",
		"func unicode_line_break_property(codepoint: Int) -> Int:",
	} {
		if !bytes.Contains(generated, []byte(symbol)) {
			t.Fatalf("generated Unicode data missing %q", symbol)
		}
	}
}

func TestUnicode17LineBreakKeepsIntentionalUnknownExtendedPictographic(t *testing.T) {
	ranges, err := densePropertyFile(
		filepath.Join("testdata", unicodeVersion, "LineBreak.txt"),
		unicodeLineBreakValues,
		unicodeLineBreakValues["XX"],
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	propertyAt := func(codepoint int) int {
		for _, item := range ranges {
			if codepoint >= item.First && codepoint <= item.Last {
				return item.Value
			}
		}
		return unicodeLineBreakValues["XX"]
	}
	if got := propertyAt(0x1f8ff); got != unicodeLineBreakValues["XX"] {
		t.Fatalf("U+1F8FF line break = %d, want XX", got)
	}
	if got := propertyAt(0x1fffd); got != unicodeLineBreakValues["ID"] {
		t.Fatalf("U+1FFFD line break = %d, want ID", got)
	}
}

func TestGeneratedUnicode17TablesAreMergedAndBounded(t *testing.T) {
	sourceDir := filepath.Join("testdata", unicodeVersion)
	gcbValues := map[string]int{
		"Other": 0, "CR": 1, "LF": 2, "Control": 3, "Extend": 4,
		"ZWJ": 5, "Regional_Indicator": 6, "Prepend": 7, "SpacingMark": 8,
		"L": 9, "V": 10, "T": 11, "LV": 12, "LVT": 13,
	}
	ranges, err := parsePropertyFile(filepath.Join(sourceDir, "GraphemeBreakProperty.txt"), func(fields []string) (int, bool) {
		value, ok := gcbValues[fields[1]]
		return value, ok
	})
	if err != nil {
		t.Fatal(err)
	}
	merged := mergeRanges(ranges)
	if len(merged) >= len(ranges) {
		t.Fatalf("merge did not compact GCB ranges: raw=%d merged=%d", len(ranges), len(merged))
	}
	for i := 1; i < len(merged); i++ {
		if merged[i-1].Last >= merged[i].First {
			t.Fatalf("overlapping generated ranges at %d: %#v %#v", i, merged[i-1], merged[i])
		}
		if merged[i-1].Value == merged[i].Value && merged[i-1].Last+1 == merged[i].First {
			t.Fatalf("adjacent equal ranges were not merged at %d", i)
		}
	}
}
