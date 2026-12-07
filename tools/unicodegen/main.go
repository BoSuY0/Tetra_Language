// Command unicodegen pins Unicode 17 UAX #29 data and emits deterministic,
// merged lookup ranges for lib.core.text. It has no runtime network dependency;
// -sync is an explicit maintainer operation that verifies every downloaded hash.
package main

import (
	"bufio"
	"crypto/sha256"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	compiler "tetra_language/compiler"
)

const unicodeVersion = "17.0.0"
const defaultGraphemePath = "packages/tetra-surface/lib/core/surface/text.parts/grapheme_data.tetra"

type sourceSpec struct {
	Name   string
	URL    string
	SHA256 string
}

var pinnedSources = []sourceSpec{
	{"BidiBrackets.txt", "https://www.unicode.org/Public/17.0.0/ucd/BidiBrackets.txt", "dadbaf38a0d0246e5b805bf8725cb81b7c621f93d030595635f5ba2c2f179428"},
	{"DerivedBidiClass.txt", "https://www.unicode.org/Public/17.0.0/ucd/extracted/DerivedBidiClass.txt", "4867b4b7f0731ed1bfcd34cc6251211ff1542541fce0734b6fbda139ee80b3a4"},
	{"DerivedCoreProperties.txt", "https://www.unicode.org/Public/17.0.0/ucd/DerivedCoreProperties.txt", "24c7fed1195c482faaefd5c1e7eb821c5ee1fb6de07ecdbaa64b56a99da22c08"},
	{"DerivedGeneralCategory.txt", "https://www.unicode.org/Public/17.0.0/ucd/extracted/DerivedGeneralCategory.txt", "d62e5bab70ca74f099343f71224fa051cb1fdd61a1ab45c0488c44cfc0b6102e"},
	{"EastAsianWidth.txt", "https://www.unicode.org/Public/17.0.0/ucd/EastAsianWidth.txt", "ea7ce50f3444a050333448dffef1cadd9325af55cbb764b4a2280faf52170a33"},
	{"GraphemeBreakProperty.txt", "https://www.unicode.org/Public/17.0.0/ucd/auxiliary/GraphemeBreakProperty.txt", "d6b51d1d2ae5c33b451b7ed994b48f1f4dc62b2272a5831e7fd418514a6bae89"},
	{"GraphemeBreakTest.txt", "https://www.unicode.org/Public/17.0.0/ucd/auxiliary/GraphemeBreakTest.txt", "e2d134d2c52919bace503ebb6a551c1855fe1a1faec18478c78fff254a1793ec"},
	{"LICENSE.txt", "https://www.unicode.org/license.txt", "e7a93b009565cfce55919a381437ac4db883e9da2126fa28b91d12732bc53d96"},
	{"LineBreak.txt", "https://www.unicode.org/Public/17.0.0/ucd/LineBreak.txt", "e6a18fa91f8f6a6f8e534b1d3f128c21ada45bfe152eb6b1bcc5e15fd8ac92e6"},
	{"emoji-data.txt", "https://www.unicode.org/Public/17.0.0/ucd/emoji/emoji-data.txt", "2cb2bb9455cda83e8481541ecf5b6dfda66a3bb89efa3fa7c5297eccf607b72b"},
}

var unicodeLineBreakValues = map[string]int{
	"XX": 0, "BK": 1, "CR": 2, "LF": 3, "NL": 4, "SP": 5,
	"ZW": 6, "WJ": 7, "GL": 8, "CB": 9, "BA": 10, "BB": 11,
	"B2": 12, "HY": 13, "CL": 14, "CP": 15, "EX": 16, "IN": 17,
	"NS": 18, "OP": 19, "QU": 20, "IS": 21, "NU": 22, "PO": 23,
	"PR": 24, "SY": 25, "AL": 26, "HL": 27, "ID": 28, "EB": 29,
	"EM": 30, "ZWJ": 31, "CM": 32, "RI": 33, "JL": 34, "JV": 35,
	"JT": 36, "H2": 37, "H3": 38, "AI": 39, "CJ": 40, "SA": 41,
	"SG": 42, "AK": 43, "AP": 44, "AS": 45, "VF": 46, "VI": 47,
	"HH": 48,
}

type unicodeRange struct {
	First int
	Last  int
	Value int
}

func main() {
	var sourceDir string
	var output string
	var syncSources bool
	flag.StringVar(&sourceDir, "source-dir", filepath.FromSlash("tools/unicodegen/testdata/17.0.0"), "directory containing pinned Unicode source files")
	flag.StringVar(&output, "out", filepath.FromSlash(defaultGraphemePath), "generated Tetra output")
	flag.BoolVar(&syncSources, "sync", false, "download pinned sources before generation")
	flag.Parse()

	if syncSources {
		if err := downloadPinnedSources(sourceDir); err != nil {
			fatal(err)
		}
	}
	if err := verifyPinnedSources(sourceDir); err != nil {
		fatal(err)
	}
	generated, err := generate(sourceDir)
	if err != nil {
		fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(output), 0o755); err != nil {
		fatal(err)
	}
	if err := os.WriteFile(output, generated, 0o644); err != nil {
		fatal(err)
	}
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "unicodegen:", err)
	os.Exit(1)
}

func downloadPinnedSources(dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	client := &http.Client{}
	for _, source := range pinnedSources {
		response, err := client.Get(source.URL)
		if err != nil {
			return fmt.Errorf("download %s: %w", source.Name, err)
		}
		if response.StatusCode != http.StatusOK {
			response.Body.Close()
			return fmt.Errorf("download %s: HTTP %s", source.Name, response.Status)
		}
		contents, err := io.ReadAll(io.LimitReader(response.Body, 4<<20))
		response.Body.Close()
		if err != nil {
			return fmt.Errorf("read %s: %w", source.Name, err)
		}
		if got := fmt.Sprintf("%x", sha256.Sum256(contents)); got != source.SHA256 {
			return fmt.Errorf("%s SHA-256 = %s, want %s", source.Name, got, source.SHA256)
		}
		if err := os.WriteFile(filepath.Join(dir, source.Name), contents, 0o644); err != nil {
			return err
		}
	}
	return nil
}

func verifyPinnedSources(dir string) error {
	for _, source := range pinnedSources {
		contents, err := os.ReadFile(filepath.Join(dir, source.Name))
		if err != nil {
			return fmt.Errorf("read pinned %s: %w", source.Name, err)
		}
		if got := fmt.Sprintf("%x", sha256.Sum256(contents)); got != source.SHA256 {
			return fmt.Errorf("%s SHA-256 = %s, want %s", source.Name, got, source.SHA256)
		}
	}
	return nil
}

func generate(dir string) ([]byte, error) {
	gcbValues := map[string]int{
		"Other": 0, "CR": 1, "LF": 2, "Control": 3, "Extend": 4,
		"ZWJ": 5, "Regional_Indicator": 6, "Prepend": 7, "SpacingMark": 8,
		"L": 9, "V": 10, "T": 11, "LV": 12, "LVT": 13,
	}
	gcb, err := parsePropertyFile(filepath.Join(dir, "GraphemeBreakProperty.txt"), func(fields []string) (int, bool) {
		value, ok := gcbValues[fields[1]]
		return value, ok
	})
	if err != nil {
		return nil, err
	}
	bidiValues := map[string]int{
		"L": 0, "R": 1, "AL": 2, "EN": 3, "ES": 4, "ET": 5,
		"AN": 6, "CS": 7, "NSM": 8, "BN": 9, "B": 10, "S": 11,
		"WS": 12, "ON": 13, "LRE": 14, "LRO": 15, "RLE": 16,
		"RLO": 17, "PDF": 18, "LRI": 19, "RLI": 20, "FSI": 21, "PDI": 22,
	}
	bidiDefaults := []unicodeRange{
		{0x0590, 0x05ff, bidiValues["R"]}, {0x0600, 0x07bf, bidiValues["AL"]},
		{0x07c0, 0x085f, bidiValues["R"]}, {0x0860, 0x08ff, bidiValues["AL"]},
		{0x20a0, 0x20cf, bidiValues["ET"]}, {0xfb1d, 0xfb4f, bidiValues["R"]},
		{0xfb50, 0xfdff, bidiValues["AL"]}, {0xfe70, 0xfeff, bidiValues["AL"]},
		{0x10800, 0x10cff, bidiValues["R"]}, {0x10d00, 0x10d3f, bidiValues["AL"]},
		{0x10d40, 0x10ebf, bidiValues["R"]}, {0x10ec0, 0x10eff, bidiValues["AL"]},
		{0x10f00, 0x10f2f, bidiValues["R"]}, {0x10f30, 0x10f6f, bidiValues["AL"]},
		{0x10f70, 0x10fff, bidiValues["R"]}, {0x1e800, 0x1ec6f, bidiValues["R"]},
		{0x1ec70, 0x1ecbf, bidiValues["AL"]}, {0x1ecc0, 0x1ecff, bidiValues["R"]},
		{0x1ed00, 0x1ed4f, bidiValues["AL"]}, {0x1ed50, 0x1edff, bidiValues["R"]},
		{0x1ee00, 0x1eeff, bidiValues["AL"]}, {0x1ef00, 0x1efff, bidiValues["R"]},
	}
	bidi, err := densePropertyFile(filepath.Join(dir, "DerivedBidiClass.txt"), bidiValues, bidiValues["L"], bidiDefaults)
	if err != nil {
		return nil, err
	}
	bracketPairs, bracketKinds, err := parseBidiBrackets(filepath.Join(dir, "BidiBrackets.txt"))
	if err != nil {
		return nil, err
	}
	lineBreak, err := densePropertyFile(filepath.Join(dir, "LineBreak.txt"), unicodeLineBreakValues, unicodeLineBreakValues["XX"], nil)
	if err != nil {
		return nil, err
	}
	generalValues := map[string]int{
		"Cc": 0, "Cf": 0, "Cn": 5, "Co": 0, "Cs": 0,
		"Ll": 0, "Lm": 0, "Lo": 0, "Lt": 0, "Lu": 0,
		"Mc": 4, "Me": 0, "Mn": 3, "Nd": 0, "Nl": 0, "No": 0,
		"Pc": 0, "Pd": 0, "Pe": 0, "Pf": 2, "Pi": 1, "Po": 0, "Ps": 0,
		"Sc": 0, "Sk": 0, "Sm": 0, "So": 0, "Zl": 0, "Zp": 0, "Zs": 0,
	}
	generalCategory, err := densePropertyFile(filepath.Join(dir, "DerivedGeneralCategory.txt"), generalValues, generalValues["Cn"], nil)
	if err != nil {
		return nil, err
	}
	eastAsian, err := parsePropertyFile(filepath.Join(dir, "EastAsianWidth.txt"), func(fields []string) (int, bool) {
		return 1, fields[1] == "F" || fields[1] == "W" || fields[1] == "H"
	})
	if err != nil {
		return nil, err
	}
	extended, err := parsePropertyFile(filepath.Join(dir, "emoji-data.txt"), func(fields []string) (int, bool) {
		return 1, fields[1] == "Extended_Pictographic"
	})
	if err != nil {
		return nil, err
	}
	incbValues := map[string]int{"Consonant": 1, "Linker": 2, "Extend": 3}
	incb, err := parsePropertyFile(filepath.Join(dir, "DerivedCoreProperties.txt"), func(fields []string) (int, bool) {
		if len(fields) < 3 || fields[1] != "InCB" {
			return 0, false
		}
		value, ok := incbValues[fields[2]]
		return value, ok
	})
	if err != nil {
		return nil, err
	}

	var out strings.Builder
	out.WriteString("// Code generated by tools/unicodegen; DO NOT EDIT.\n")
	out.WriteString("// Unicode 17.0.0, UAX #29 extended grapheme cluster data.\n")
	for _, source := range pinnedSources {
		fmt.Fprintf(&out, "// %s SHA-256 %s\n", source.Name, source.SHA256)
	}
	out.WriteString("module lib.core.text\n\n")
	out.WriteString("func unicode_version_major() -> Int:\n    return 17\n\n")
	out.WriteString("func unicode_version_minor() -> Int:\n    return 0\n\n")
	out.WriteString("func unicode_version_patch() -> Int:\n    return 0\n")
	emitLookup(&out, "unicode_grapheme_property", mergeRanges(gcb), 0, false)
	emitLookup(&out, "unicode_extended_pictographic", mergeRanges(extended), 0, true)
	emitLookup(&out, "unicode_incb_property", mergeRanges(incb), 0, false)
	emitLookup(&out, "unicode_bidi_class", bidi, 0, false)
	emitLookup(&out, "unicode_bidi_bracket", bracketPairs, 0, false)
	emitLookup(&out, "unicode_bidi_bracket_kind", bracketKinds, 0, false)
	emitLookup(&out, "unicode_line_break_property", lineBreak, 0, false)
	emitLookup(&out, "unicode_general_category", generalCategory, 5, false)
	emitLookup(&out, "unicode_east_asian", mergeRanges(eastAsian), 0, true)
	formatted, err := compiler.FormatSource(
		[]byte(out.String()),
		filepath.FromSlash(defaultGraphemePath),
	)
	if err != nil {
		return nil, fmt.Errorf("format generated Unicode table: %w", err)
	}
	return formatted, nil
}

func densePropertyFile(path string, values map[string]int, fallback int, defaults []unicodeRange) ([]unicodeRange, error) {
	const scalarLimit = 0x110000
	dense := make([]int, scalarLimit)
	if fallback != 0 {
		for index := range dense {
			dense[index] = fallback
		}
	}
	for _, item := range defaults {
		for codepoint := item.First; codepoint <= item.Last; codepoint++ {
			dense[codepoint] = item.Value
		}
	}
	explicit, err := parsePropertyFile(path, func(fields []string) (int, bool) {
		value, ok := values[fields[1]]
		return value, ok
	})
	if err != nil {
		return nil, err
	}
	for _, item := range explicit {
		for codepoint := item.First; codepoint <= item.Last; codepoint++ {
			dense[codepoint] = item.Value
		}
	}
	ranges := make([]unicodeRange, 0, len(explicit)+len(defaults))
	first := 0
	for first < scalarLimit {
		value := dense[first]
		last := first
		for last+1 < scalarLimit && dense[last+1] == value {
			last++
		}
		if value != fallback {
			ranges = append(ranges, unicodeRange{first, last, value})
		}
		first = last + 1
	}
	return ranges, nil
}

func parseBidiBrackets(path string) ([]unicodeRange, []unicodeRange, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, nil, err
	}
	defer file.Close()
	var pairs []unicodeRange
	var kinds []unicodeRange
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(strings.SplitN(scanner.Text(), "#", 2)[0])
		if line == "" {
			continue
		}
		fields := strings.Split(line, ";")
		if len(fields) != 3 {
			return nil, nil, fmt.Errorf("parse %s: malformed bracket line", path)
		}
		codepoint, err := strconv.ParseInt(strings.TrimSpace(fields[0]), 16, 32)
		if err != nil {
			return nil, nil, err
		}
		pair, err := strconv.ParseInt(strings.TrimSpace(fields[1]), 16, 32)
		if err != nil {
			return nil, nil, err
		}
		kind := 2
		if strings.TrimSpace(fields[2]) == "o" {
			kind = 1
		}
		pairs = append(pairs, unicodeRange{int(codepoint), int(codepoint), int(pair)})
		kinds = append(kinds, unicodeRange{int(codepoint), int(codepoint), kind})
	}
	if err := scanner.Err(); err != nil {
		return nil, nil, err
	}
	return pairs, kinds, nil
}

func parsePropertyFile(path string, selectValue func([]string) (int, bool)) ([]unicodeRange, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	var ranges []unicodeRange
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 4096), 1<<20)
	for scanner.Scan() {
		line := strings.TrimSpace(strings.SplitN(scanner.Text(), "#", 2)[0])
		if line == "" {
			continue
		}
		fields := strings.Split(line, ";")
		for i := range fields {
			fields[i] = strings.TrimSpace(fields[i])
		}
		value, selected := selectValue(fields)
		if !selected {
			continue
		}
		bounds := strings.Split(fields[0], "..")
		first, err := strconv.ParseInt(bounds[0], 16, 32)
		if err != nil {
			return nil, fmt.Errorf("parse %s: %w", path, err)
		}
		last := first
		if len(bounds) == 2 {
			last, err = strconv.ParseInt(bounds[1], 16, 32)
			if err != nil {
				return nil, fmt.Errorf("parse %s: %w", path, err)
			}
		}
		ranges = append(ranges, unicodeRange{int(first), int(last), value})
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	sort.Slice(ranges, func(i, j int) bool { return ranges[i].First < ranges[j].First })
	return ranges, nil
}

func mergeRanges(input []unicodeRange) []unicodeRange {
	if len(input) == 0 {
		return nil
	}
	merged := []unicodeRange{input[0]}
	for _, current := range input[1:] {
		last := &merged[len(merged)-1]
		if current.Value == last.Value && current.First == last.Last+1 {
			last.Last = current.Last
			continue
		}
		merged = append(merged, current)
	}
	return merged
}

func emitLookup(out *strings.Builder, name string, ranges []unicodeRange, fallback int, boolean bool) {
	const chunkSize = 64
	chunks := (len(ranges) + chunkSize - 1) / chunkSize
	returnType := "Int"
	fallbackText := strconv.Itoa(fallback)
	if boolean {
		returnType = "Bool"
		fallbackText = "false"
	}
	fmt.Fprintf(out, "\nfunc %s(codepoint: Int) -> %s:\n", name, returnType)
	if len(ranges) == 0 {
		fmt.Fprintf(out, "    return %s\n", fallbackText)
		return
	}
	for chunk := 0; chunk < chunks-1; chunk++ {
		last := ranges[minInt((chunk+1)*chunkSize, len(ranges))-1].Last
		fmt.Fprintf(out, "    if codepoint <= %d:\n        return %s_%d(codepoint)\n", last, name, chunk)
	}
	fmt.Fprintf(out, "    return %s_%d(codepoint)\n", name, chunks-1)
	for chunk := 0; chunk < chunks; chunk++ {
		start := chunk * chunkSize
		end := minInt(start+chunkSize, len(ranges))
		fmt.Fprintf(out, "\nfunc %s_%d(codepoint: Int) -> %s:\n", name, chunk, returnType)
		for _, item := range ranges[start:end] {
			value := strconv.Itoa(item.Value)
			if boolean {
				value = "true"
			}
			if item.First == item.Last {
				fmt.Fprintf(out, "    if codepoint == %d:\n        return %s\n", item.First, value)
			} else {
				fmt.Fprintf(out, "    if codepoint >= %d && codepoint <= %d:\n        return %s\n", item.First, item.Last, value)
			}
		}
		fmt.Fprintf(out, "    return %s\n", fallbackText)
	}
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
