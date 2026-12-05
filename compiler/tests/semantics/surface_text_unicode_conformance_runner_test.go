package compiler_test

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/binary"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	compiler "tetra_language/compiler"
	"tetra_language/compiler/internal/testkit"
)

//go:embed testdata/surface_text_unicode_runner.t4
var unicodeConformanceRunner string

//go:embed testdata/surface_text_unicode_status.t4
var unicodeConformanceStatus string

//go:embed testdata/surface_text_unicode_bidi.t4
var unicodeBidiConformance string

//go:embed testdata/surface_text_unicode_line_break.t4
var unicodeLineBreakConformance string

const (
	unicodeConformanceBatchRows  = 4096
	unicodeConformanceBatchBytes = 256 << 10
	unicodeConformanceHeader     = 16
)

type unicodeConformanceSuite struct {
	tag     byte
	total   int
	runner  string
	checker string

	// TestMain owns the executable's directory. Each input still runs in a new process.
	path string
}

var (
	unicodeConformanceBuildMu sync.Mutex
	bidiConformanceSuite      = unicodeConformanceSuite{
		tag:     'B',
		total:   unicode17BidiCharacterCaseCount,
		runner:  "run_packed_bidi",
		checker: unicodeBidiConformance,
	}
	lineBreakConformanceSuite = unicodeConformanceSuite{
		tag:     'L',
		total:   unicode17LineBreakCaseCount,
		runner:  "run_packed_line_break",
		checker: unicodeLineBreakConformance,
	}
)

func (suite *unicodeConformanceSuite) frame(t *testing.T, first, rows int, body []byte) []byte {
	t.Helper()
	return append(suite.frameHeader(t, first, rows, len(body), nil), body...)
}

func (suite *unicodeConformanceSuite) frameHeader(t *testing.T, first, rows, bodyBytes int,
	header []byte) []byte {
	t.Helper()
	if first < 0 || rows <= 0 || rows > unicodeConformanceBatchRows || rows > suite.total-first ||
		bodyBytes == 0 || bodyBytes > unicodeConformanceBatchBytes {
		t.Fatalf("invalid Unicode conformance frame: first=%d rows=%d bytes=%d", first, rows, bodyBytes)
	}
	if header == nil {
		header = make([]byte, 0, unicodeConformanceHeader+bodyBytes)
	}
	header = append(header, suite.tag, '1', '7', '0')
	header = binary.LittleEndian.AppendUint32(header, uint32(first))
	header = binary.LittleEndian.AppendUint32(header, uint32(rows))
	return binary.LittleEndian.AppendUint32(header, uint32(bodyBytes))
}

func (suite *unicodeConformanceSuite) executable(t *testing.T) string {
	t.Helper()
	unicodeConformanceBuildMu.Lock()
	defer unicodeConformanceBuildMu.Unlock()
	if suite.path != "" {
		return suite.path
	}
	root := filepath.Join(surfaceBatchRoot, "unicode-conformance", suite.runner)

	runner := strings.NewReplacer(
		"@STATUS@\n", unicodeConformanceStatus,
		"@TAG@", strconv.Itoa(int(suite.tag)),
		"@ROWS@", strconv.Itoa(suite.total),
		"@RUNNER@", suite.runner,
	).Replace(unicodeConformanceRunner)
	const imports = "module app.main\nimport lib.core.text as text\nimport lib.core.io as io\n\n"
	source := imports + runner + "\n" + suite.checker
	testkit.WriteFiles(t, root, map[string]string{"app/main.t4": source})
	entry := filepath.Join(root, "app", "main.t4")
	out := filepath.Join(root, suite.runner)
	session := compiler.NewIncrementalBuildSession()
	if _, err := session.BuildFileWithStatsOpt(entry,
		out, "linux-x64", compiler.BuildOptions{
			DependencyRoots: []compiler.ModuleRoot{{Root: testkit.RepoRoot(t)}},
			Jobs:            1,
		}); err != nil {
		t.Fatalf("build Unicode conformance program: %v", err)
	}
	suite.path = out
	return suite.path
}

func checkUnicodeConformanceFrame(
	t *testing.T, path string, frame []byte, wantStatus string, wantExit int,
) {
	t.Helper()
	unicodeCheckerCall{}.check(t, path, frame, wantStatus, wantExit)
}

func (call unicodeCheckerCall) check(
	t *testing.T, path string, frame []byte, wantStatus string, wantExit int,
) {
	t.Helper()
	var identity *unicodeCheckerIdentity
	if call.facts != nil {
		var err error
		identity, err = call.prepare(path, frame)
		if err != nil {
			t.Fatal(err)
		}
		defer identity.file.Close()
	}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, path)
	command.Stdin = bytes.NewReader(frame)
	var stdout, stderr bytes.Buffer
	command.Stdout, command.Stderr = &stdout, &stderr
	err := testkit.RunCommandContinuingEvidenceStops(command)
	ctxErr := ctx.Err()
	var exitErr *exec.ExitError
	hasExitError := errors.As(err, &exitErr)
	if identity != nil && (err == nil || hasExitError) {
		if factErr := call.retain(t.Name(), path, identity, frame, wantExit,
			command.ProcessState, ctxErr != nil, stdout.Bytes(), stderr.Len()); factErr != nil {
			t.Errorf("retain Unicode checker evidence: %v", factErr)
		}
	}
	if ctxErr != nil {
		t.Fatalf("Unicode conformance program: %v", ctxErr)
	}
	exit := 0
	if hasExitError {
		exit = exitErr.ExitCode()
	} else if err != nil {
		t.Fatalf("start Unicode conformance program: %v", err)
	}
	status := stdout.String()
	if status == wantStatus && stderr.Len() == 0 && exit == wantExit {
		return
	}
	if row, check, ok := decodeUnicodeConformanceFailure(status); ok {
		t.Fatalf("Unicode conformance rejected row %d at check %d "+
			"(status %q, exit %d, stderr %q); want %q, exit %d",
			row, check, status, exit, stderr.String(), wantStatus, wantExit)
	}
	t.Fatalf("Unicode conformance stdout=%q stderr=%q exit=%d; want %q, empty stderr and exit %d",
		status, stderr.String(), exit, wantStatus, wantExit)
}

func decodeUnicodeConformanceFailure(status string) (row, check uint64, ok bool) {
	if len(status) != 13 || status[0] != 'F' {
		return 0, 0, false
	}
	row, rowErr := strconv.ParseUint(status[1:7], 16, 24)
	check, checkErr := strconv.ParseUint(status[7:13], 16, 24)
	return row, check, rowErr == nil && checkErr == nil
}

func checkGeneratedUnicodeResult(t *testing.T, subject, output string, exit int) {
	t.Helper()
	if output == "" && exit == 42 {
		return
	}
	if row, check, ok := decodeUnicodeConformanceFailure(output); ok && exit == 1 {
		t.Fatalf("%s rejected row %d at check %d", subject, row, check)
	}
	t.Fatalf("%s mismatch: output=%q exit=%d", subject, output, exit)
}

func runUnicodeConformanceBatches(t *testing.T, path string, first, end int,
	frame func(*testing.T, int, int) []byte, facts *unicodeCheckerFacts,
) {
	t.Helper()
	for start := first; start < end; start += unicodeConformanceBatchRows {
		last := min(start+unicodeConformanceBatchRows, end)
		if !t.Run(fmt.Sprintf("%05d-%05d", start, last-1), func(t *testing.T) {
			facts.call("").checkRows(t, path, frame(t, start, last), last-start)
		}) {
			return
		}
	}
}

func checkUnicodeRowsPassed(t *testing.T, path string, frame []byte, rows int) {
	t.Helper()
	unicodeCheckerCall{}.checkRows(t, path, frame, rows)
}

func (call unicodeCheckerCall) checkRows(t *testing.T, path string, frame []byte, rows int) {
	t.Helper()
	call.check(t, path, frame, fmt.Sprintf("P%06x000000", rows), 42)
}

func bidiConformanceFrame(t *testing.T, first int, cases []bidiCharacterCase) []byte {
	t.Helper()
	var body []byte
	for row, c := range cases {
		if len(c.bytes) > 130 || len(c.levels) > 130 || len(c.order) > len(c.levels) ||
			c.paragraphLevel < 0 || c.paragraphLevel > 2 || c.resolvedLevel < 0 || c.resolvedLevel > 1 {
			t.Fatalf("Bidi row %d does not fit its format", first+row)
		}
		body = binary.LittleEndian.AppendUint16(body, uint16(len(c.bytes)))
		body = binary.LittleEndian.AppendUint16(body, uint16(len(c.levels)))
		body = binary.LittleEndian.AppendUint16(body, uint16(len(c.order)))
		body = append(body, byte(c.paragraphLevel), byte(c.resolvedLevel))
		body = append(body, c.bytes...)
		for _, level := range c.levels {
			if level < -1 || level > 254 {
				t.Fatalf("Bidi row %d cannot store level %d", first+row, level)
			}
			body = append(body, byte(level+1))
		}
		for _, index := range c.order {
			if index < 0 || index >= len(c.levels) {
				t.Fatalf("Bidi row %d has invalid order index %d", first+row, index)
			}
			body = append(body, byte(index))
		}
	}
	return bidiConformanceSuite.frame(t, first, len(cases), body)
}

func lineBreakConformanceFrame(t *testing.T, first int, cases []lineBreakCase) []byte {
	t.Helper()
	body := appendLineBreakConformanceRows(t, first, cases, nil)
	return lineBreakConformanceSuite.frame(t, first, len(cases), body)
}

func ordinaryLineBreakConformanceFrame(t *testing.T, first int, cases []lineBreakCase) []byte {
	t.Helper()
	frame := appendLineBreakConformanceRows(t, first, cases, make([]byte, unicodeConformanceHeader))
	header := lineBreakConformanceSuite.frameHeader(t, first, len(cases), len(frame)-
		unicodeConformanceHeader, frame[:0])
	return header[:len(frame)]
}

func appendLineBreakConformanceRows(t *testing.T, first int, cases []lineBreakCase,
	body []byte) []byte {
	t.Helper()
	for row, c := range cases {
		if len(c.bytes) > 285 || len(c.codepoints) > 199 || len(c.breaks) != len(c.codepoints)+1 {
			t.Fatalf("line-break row %d does not fit its format", first+row)
		}
		body = binary.LittleEndian.AppendUint16(body, uint16(len(c.bytes)))
		body = binary.LittleEndian.AppendUint16(body, uint16(len(c.codepoints)))
		body = append(body, c.bytes...)
		for index, allowed := range c.breaks {
			switch {
			case index == len(c.codepoints),
				allowed && index > 0 && isMandatoryLineBreakCodepoint(c.codepoints[index-1]):
				body = append(body, 2)
			case allowed:
				body = append(body, 1)
			default:
				body = append(body, 0)
			}
		}
	}
	return body
}

func checkBidiConformanceFailureStatus(t *testing.T, path string, cases []bidiCharacterCase,
	facts *unicodeCheckerFacts,
) {
	t.Helper()
	// Row 41 used to match the success exit status. Row 255 checks a larger row index.
	for _, index := range []int{41, 255} {
		bad := slices.Clone(cases[:256])
		bad[index].resolvedLevel = 1 - bad[index].resolvedLevel
		status := fmt.Sprintf("F%06x000001", index)
		facts.call(fmt.Sprintf("inline-row-%d", index)).check(
			t, path, bidiConformanceFrame(t, 0, bad), status, 1,
		)
	}
	t.Run("removed-scalar-level", func(t *testing.T) {
		bad := cases[41]
		bad.levels = slices.Clone(bad.levels)
		bad.levels[3] = 0 // The fixture marks this scalar as removed.
		frame := bidiConformanceFrame(t, 40, []bidiCharacterCase{cases[40], bad})
		facts.call("").check(t, path, frame, "F000029000005", 1)
	})
	t.Run("visual-order", func(t *testing.T) {
		bad := cases[255]
		bad.order = slices.Clone(bad.order)
		bad.order[0] = 1
		frame := bidiConformanceFrame(t, 254, []bidiCharacterCase{cases[254], bad})
		facts.call("").check(t, path, frame, "F0000ff000006", 1)
	})
}

func checkLineBreakConformanceFailureStatus(t *testing.T, path string, cases []lineBreakCase,
	facts *unicodeCheckerFacts,
) {
	t.Helper()
	for _, index := range []int{41, 255} {
		bad := slices.Clone(cases[:256])
		bad[index].breaks = slices.Clone(bad[index].breaks)
		bad[index].breaks[0] = !bad[index].breaks[0]
		status := fmt.Sprintf("F%06x000002", index)
		facts.call(fmt.Sprintf("inline-row-%d", index)).check(
			t, path, lineBreakConformanceFrame(t, 0, bad), status, 1,
		)
	}
	frame := lineBreakConformanceFrame(t, 0, cases[:1])
	t.Run("terminal-boundary", func(t *testing.T) {
		bad := slices.Clone(frame)
		bad[len(bad)-1] = 1 // Allowed is different from the required mandatory boundary.
		status := fmt.Sprintf("F000000%06x", len(cases[0].codepoints)+2)
		facts.call("").check(t, path, bad, status, 1)
	})
	for _, control := range []struct {
		name, status string
		change       func([]byte) []byte
	}{
		{"wrong-fixture", "F000000001005", func(frame []byte) []byte { frame[0] = 'B'; return frame }},
		{"oversized", "F000000001006", func(frame []byte) []byte {
			binary.LittleEndian.PutUint32(frame[12:], unicodeConformanceBatchBytes+1)
			return frame
		}},
		{"malformed-row", "F000000001001", func(frame []byte) []byte {
			binary.LittleEndian.PutUint16(frame[unicodeConformanceHeader:], 286)
			return frame
		}},
		{"truncated", "F000000001007", func(frame []byte) []byte { return frame[:len(frame)-1] }},
		{"trailing", "F000000001008", func(frame []byte) []byte { return append(frame, 0) }},
	} {
		t.Run(control.name, func(t *testing.T) {
			facts.call("").check(t, path, control.change(slices.Clone(frame)), control.status, 1)
		})
	}
}
