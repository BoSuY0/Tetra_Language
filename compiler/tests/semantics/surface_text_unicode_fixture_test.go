package compiler_test

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"unicode/utf8"

	"tetra_language/compiler/internal/testkit"
)

const (
	unicodeBidiFixture      = "tools/unicodegen/testdata/17.0.0/BidiCharacterTest.txt.gz"
	unicodeLineBreakFixture = "tools/unicodegen/testdata/17.0.0/LineBreakTest.txt.gz"
)

// Ordinary line-break regressions select rows scattered across the whole file.
// Share only the immutable input. A failure control must copy any row it changes.
var officialLineBreakRows struct {
	sync.Once
	cases    []lineBreakCase
	err      error
	identity unicodeFactsDigest
}

var (
	ordinaryBidiRowsMu sync.Mutex
	ordinaryBidiRows   = make(map[string]bidiCharacterCase)
)

func loadLineBreakCases(t *testing.T, maximum int) []lineBreakCase {
	t.Helper()
	return loadLineBreakCasesFor(t, maximum, nil)
}

func loadLineBreakCasesFor(t *testing.T, maximum int, facts *unicodeCheckerFacts) []lineBreakCase {
	t.Helper()
	path := testkit.RepoPath(t, unicodeLineBreakFixture)
	data := &officialLineBreakRows
	data.Do(func() {
		var identity *unicodeFactsDigest
		if facts != nil || (os.Getenv(unicodeFactsDirEnv) != "" &&
			os.Getenv(unicodeFactsAttemptEnv) != "") {
			identity = &data.identity
		}
		data.cases, data.err = readUnicodeFixture(path, 0, parseLineBreakRow, identity)
	})
	if data.err != nil {
		t.Fatal(data.err)
	}
	if facts != nil {
		facts.fixture = data.identity
	}
	if maximum == 0 {
		return data.cases
	}
	if maximum > len(data.cases) {
		t.Fatalf("%s: loaded %d cases, need %d", path, len(data.cases), maximum)
	}
	return data.cases[:maximum:maximum]
}

func loadBidiCharacterCases(t *testing.T, maximum int) []bidiCharacterCase {
	t.Helper()
	return loadBidiCharacterCasesFor(t, maximum, nil)
}

func loadBidiCharacterCasesFor(t *testing.T, maximum int, facts *unicodeCheckerFacts,
) []bidiCharacterCase {
	t.Helper()
	// The ordinary tests need at most 226 of the 91,707 rows.
	path := testkit.RepoPath(t, unicodeBidiFixture)
	var identity *unicodeFactsDigest
	parse := parseBidiCharacterRow
	if facts != nil {
		identity = &facts.fixture
	} else if maximum > 0 {
		parse = parseOrdinaryBidiRow
	}
	cases, err := readUnicodeFixture(path, maximum, parse, identity)
	if err != nil {
		t.Fatal(err)
	}
	return cases
}

func parseOrdinaryBidiRow(line string) (bidiCharacterCase, error) {
	ordinaryBidiRowsMu.Lock()
	defer ordinaryBidiRowsMu.Unlock()
	if row, ok := ordinaryBidiRows[line]; ok {
		return row, nil
	}
	row, err := parseBidiCharacterRow(line)
	if err != nil {
		return row, err
	}
	ordinaryBidiRows[line] = row
	return row, nil
}

func readUnicodeFixture[T any](
	path string, maximum int, parse func(string) (T, error), identity *unicodeFactsDigest,
) ([]T, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	var source io.Reader = file
	if identity != nil {
		raw, err := io.ReadAll(io.LimitReader(file, unicodeFactsFixtureLimit+1))
		if err != nil {
			return nil, err
		}
		if len(raw) > unicodeFactsFixtureLimit {
			return nil, fmt.Errorf("%s: Unicode fixture exceeds evidence limit", path)
		}
		*identity = unicodeDigest(raw)
		source = bytes.NewReader(raw)
	}
	reader, err := gzip.NewReader(source)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	defer reader.Close()
	var rows []T
	scanner := bufio.NewScanner(reader)
	for line := 1; scanner.Scan(); line++ {
		data, _, _ := strings.Cut(scanner.Text(), "#")
		data = strings.TrimSpace(data)
		if data == "" {
			continue
		}
		row, err := parse(data)
		if err != nil {
			return nil, fmt.Errorf("%s:%d (case %d): %w", path, line, len(rows), err)
		}
		rows = append(rows, row)
		if maximum > 0 && len(rows) == maximum {
			return rows, nil
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if maximum > len(rows) {
		return nil, fmt.Errorf("%s: loaded %d cases, need %d", path, len(rows), maximum)
	}
	return rows, nil
}

func parseFixtureScalar(token string) (rune, error) {
	value, err := strconv.ParseUint(token, 16, 32)
	if err != nil || !utf8.ValidRune(rune(value)) {
		return 0, fmt.Errorf("invalid Unicode scalar %q", token)
	}
	return rune(value), nil
}

func parseLineBreakRow(line string) (lineBreakCase, error) {
	tokens := strings.Fields(line)
	var row lineBreakCase
	if len(tokens) < 3 || len(tokens)%2 == 0 || tokens[0] != "×" || tokens[len(tokens)-1] != "÷" {
		return row, fmt.Errorf("expected alternating markers and scalars from × to ÷")
	}
	count := len(tokens) / 2
	row.codepoints = make([]rune, 0, count)
	row.breaks = make([]bool, 0, count+1)
	row.bytes = make([]byte, 0, count)
	for index, token := range tokens {
		if index%2 == 0 {
			if token != "×" && token != "÷" {
				return row, fmt.Errorf("invalid line-break marker %q", token)
			}
			row.breaks = append(row.breaks, token == "÷")
			continue
		}
		cp, err := parseFixtureScalar(token)
		if err != nil {
			return row, err
		}
		row.codepoints = append(row.codepoints, cp)
		row.bytes = utf8.AppendRune(row.bytes, cp)
	}
	return row, nil
}

func parseBidiCharacterRow(line string) (bidiCharacterCase, error) {
	fields := strings.Split(line, ";")
	var row bidiCharacterCase
	if len(fields) != 5 {
		return row, fmt.Errorf("expected five bidi fields, got %d", len(fields))
	}
	scalars := strings.Fields(fields[0])
	for _, token := range scalars {
		cp, err := parseFixtureScalar(token)
		if err != nil {
			return row, err
		}
		row.bytes = utf8.AppendRune(row.bytes, cp)
	}
	var err error
	row.paragraphLevel, err = strconv.Atoi(strings.TrimSpace(fields[1]))
	if err != nil || row.paragraphLevel < 0 || row.paragraphLevel > 2 {
		return row, fmt.Errorf("invalid paragraph direction %q", fields[1])
	}
	row.resolvedLevel, err = strconv.Atoi(strings.TrimSpace(fields[2]))
	if err != nil || row.resolvedLevel < 0 || row.resolvedLevel > 1 {
		return row, fmt.Errorf("invalid resolved paragraph level %q", fields[2])
	}
	row.levels = make([]int, 0, len(scalars))
	visible := 0
	for token := range strings.FieldsSeq(fields[3]) {
		if token == "x" {
			row.levels = append(row.levels, -1)
			continue
		}
		value, err := strconv.ParseUint(token, 10, 8)
		if err != nil || value > 126 {
			return row, fmt.Errorf("invalid bidi level %q", token)
		}
		row.levels = append(row.levels, int(value))
		visible++
	}
	if len(scalars) == 0 || len(row.levels) != len(scalars) {
		return row, fmt.Errorf("%d bidi levels for %d scalars", len(row.levels), len(scalars))
	}
	row.order = make([]int, 0, visible)
	for token := range strings.FieldsSeq(fields[4]) {
		value, err := strconv.Atoi(token)
		if err != nil || value < 0 || value >= len(scalars) || row.levels[value] == -1 {
			return row, fmt.Errorf("invalid visual index %q", token)
		}
		row.order = append(row.order, value)
	}
	if len(row.order) != visible {
		return row, fmt.Errorf("%d visual indices for %d visible scalars", len(row.order), visible)
	}
	return row, nil
}

func TestUnicodeFixtureRejectsMalformedExpectations(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, row string }{
		{"direction", "0061;bad;0;0;0"},
		{"paragraph", "0061;0;bad;0;0"},
		{"level", "0061;0;0;bad;0"},
		{"order", "0061;0;0;0;bad"},
		{"missing-level", "0061 0062;0;0;0;0"},
		{"removed-index", "202A 0061;0;0;x 2;0"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := parseBidiCharacterRow(tc.row); err == nil {
				t.Fatalf("accepted malformed bidi row %q", tc.row)
			}
		})
	}
	for _, tc := range []struct{ name, row string }{
		{"missing-end", "× 0041"},
		{"prohibited-end", "× 0041 ×"},
		{"bad-marker", "× 0041 ? 0042 ÷"},
		{"surrogate", "× D800 ÷"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := parseLineBreakRow(tc.row); err == nil {
				t.Fatalf("accepted malformed line-break row %q", tc.row)
			}
		})
	}
}
