package unicodefacts

import (
	"encoding/binary"
	"path"
	"regexp"
	"strconv"
	"strings"
)

const (
	ReceiptSchema  = "tetra.test.unicode-checker-facts.v1"
	WholeFileScope = "whole-file"
	FixtureScope   = "fixture"
	Target         = "linux-x64"
	RunMode        = "run"
	RejectionMode  = "rejection"

	maxCases   = 64
	maxFrame   = 16 + (256 << 10) + 1
	maxReceipt = 384 << 10
	casePrefix = "./compiler/tests/semantics/"
)

var (
	attemptName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$`)
	goCase      = regexp.MustCompile(`^Test[A-Za-z0-9_]+(/[A-Za-z0-9_-]+)*$`)
	callName    = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)
	batchName   = regexp.MustCompile(`^[0-9]{5}-[0-9]{5}$`)
)

type Scope struct {
	Kind                 string
	Attempt              string
	Target               string
	CandidateSHA         string
	CandidateTree        string
	SourceRevisionSHA256 string
	EnvironmentSHA256    string
	Exhaustive           string
	BidiStart            string
	BidiEnd              string
}

type Digest struct {
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

type Case struct {
	Subject string
	ID      string
	Control string
}

type Expectation struct {
	Case        Case
	Mode        string
	FixturePath string
	Fixture     Digest
	Checker     Digest
	Frame       Digest
	Status      string
}

type Binding struct {
	Case    Case
	Scope   Scope
	Receipt Digest
}

type Outcome string

const (
	LocalMatch    Outcome = "LOCAL_MATCH"
	LocalMismatch Outcome = "LOCAL_MISMATCH"
	Incomplete    Outcome = "INCOMPLETE"
)

type Terminal struct {
	Status     string
	Exit       int
	RowOrCount uint32
	Check      uint32
}

type Result struct {
	Case     Case
	Outcome  Outcome
	Reason   string
	Terminal *Terminal
}

func (s Scope) valid() bool {
	oidSize := len(s.CandidateSHA)
	return s.Target == Target && attemptName.MatchString(s.Attempt) &&
		(s.Kind == WholeFileScope && s.Exhaustive == "1" ||
			s.Kind == FixtureScope && s.Exhaustive == "") &&
		s.BidiStart == "" && s.BidiEnd == "" &&
		(oidSize == 40 || oidSize == 64) && hexPin(s.CandidateSHA, oidSize) &&
		hexPin(s.CandidateTree, oidSize) && hexPin(s.SourceRevisionSHA256, 64) &&
		hexPin(s.EnvironmentSHA256, 64)
}

func hexPin(value string, size int) bool {
	if len(value) != size {
		return false
	}
	for _, c := range value {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}

func (d Digest) valid(minimum, maximum int64) bool {
	return d.Size >= minimum && d.Size <= maximum && hexPin(d.SHA256, 64)
}

func (e Expectation) valid(scope Scope) bool {
	test, ok := strings.CutPrefix(e.Case.ID, casePrefix)
	if !ok || len(test) > 200 || !goCase.MatchString(test) ||
		(e.Case.Control != "" && !callName.MatchString(e.Case.Control)) ||
		!e.Fixture.valid(1, 1<<20) || !e.Checker.valid(1, 64<<20) || !e.Frame.valid(0, maxFrame) {
		return false
	}
	switch e.Case.Subject {
	case "bidi", "line-break":
	default:
		return false
	}
	status, ok := parseStatus(e.Status)
	if !ok || !(status.Exit == 42 && e.Mode == RunMode && e.Frame.Size > 16 ||
		status.Exit == 1 && e.Mode == RejectionMode) {
		return false
	}
	if scope.Kind == FixtureScope {
		return len(e.FixturePath) <= 200 && path.IsAbs(e.FixturePath) == false &&
			path.Clean(e.FixturePath) == e.FixturePath && !strings.HasPrefix(e.FixturePath, "../") &&
			strings.HasSuffix(e.FixturePath, ".gz")
	}
	var parent, fixture string
	switch e.Case.Subject {
	case "bidi":
		parent = "TestSurfaceTextUnicode17OfficialBidiCharacterExhaustiveRuntime"
		fixture = "BidiCharacterTest.txt.gz"
	case "line-break":
		parent = "TestSurfaceTextUnicode17OfficialLineBreakExhaustiveRuntime"
		fixture = "LineBreakTest.txt.gz"
	}
	suffix, found := strings.CutPrefix(test, parent+"/")
	if !found || e.FixturePath != "tools/unicodegen/testdata/17.0.0/"+fixture {
		return false
	}
	if e.Mode == RunMode {
		return e.Case.Control == "" && batchName.MatchString(suffix)
	}
	if suffix == "failure-status" {
		return e.Case.Control == "inline-row-41" || e.Case.Control == "inline-row-255"
	}
	if e.Case.Control != "" {
		return false
	}
	switch suffix {
	case "failure-status/removed-scalar-level", "failure-status/visual-order":
		return e.Case.Subject == "bidi"
	case "failure-status/terminal-boundary", "failure-status/wrong-fixture",
		"failure-status/oversized", "failure-status/malformed-row",
		"failure-status/truncated", "failure-status/trailing":
		return e.Case.Subject == "line-break"
	}
	return false
}

func parseStatus(s string) (Terminal, bool) {
	if len(s) != 13 || !hexPin(s[1:], 12) {
		return Terminal{}, false
	}
	row, _ := strconv.ParseUint(s[1:7], 16, 24)
	check, _ := strconv.ParseUint(s[7:], 16, 24)
	result := Terminal{Status: s, RowOrCount: uint32(row), Check: uint32(check)}
	switch {
	case s[0] == 'P' && row >= 1 && row <= 4096 && check == 0:
		result.Exit = 42
	case s[0] == 'F' && check > 0:
		result.Exit = 1
	default:
		return Terminal{}, false
	}
	return result, true
}

func (e Expectation) positiveFrame(scope Scope, frame []byte) bool {
	if e.Mode != RunMode {
		return true
	}
	if len(frame) <= 16 {
		return false
	}
	tag, total := "B170", uint32(91707)
	if e.Case.Subject == "line-break" {
		tag, total = "L170", 19338
	}
	first := binary.LittleEndian.Uint32(frame[4:8])
	rows := binary.LittleEndian.Uint32(frame[8:12])
	size := binary.LittleEndian.Uint32(frame[12:16])
	status, _ := parseStatus(e.Status)
	if string(frame[:4]) != tag || first >= total || rows > total-first ||
		rows != status.RowOrCount || int64(size) != int64(len(frame)-16) || size > 256<<10 {
		return false
	}
	if scope.Kind == WholeFileScope {
		_, name := path.Split(e.Case.ID)
		start, _ := strconv.ParseUint(name[:5], 10, 32)
		last, _ := strconv.ParseUint(name[6:], 10, 32)
		return uint64(first) == start && uint64(first+rows-1) == last
	}
	return true
}
