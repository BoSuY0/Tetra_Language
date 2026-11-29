// Package answer turns recorded test results into small, structured answers.
package answer

import (
	"bufio"
	"fmt"
	"io"
	"strings"
	"sync"

	"tetra_language/internal/strictjson"
)

const diagnosticLimit = 512

// Failure refers to the complete JSONL log; Summary is a bounded excerpt.
type Failure struct {
	Test      string  `json:"test"`
	Kind      string  `json:"kind"`
	Summary   string  `json:"summary,omitempty"`
	Truncated bool    `json:"truncated,omitempty"`
	Seconds   float64 `json:"seconds,omitempty"`
	Log       string  `json:"log"`
}

type testEvent struct {
	Action  string  `json:"Action"`
	Package string  `json:"Package"`
	Test    string  `json:"Test"`
	Output  string  `json:"Output"`
	Elapsed float64 `json:"Elapsed"`
}

type diagnostic struct {
	text      string
	truncated bool
}

// Stream accepts complete go test -json records in arrival order. Call Accept
// after writing each record to the durable log. emit runs before Accept returns.
type Stream struct {
	mu           sync.Mutex
	log          string
	emit         func(Failure)
	output       map[string]diagnostic
	failed       map[string]bool
	packageFails map[string]bool
}

func NewStream(log string, emit func(Failure)) *Stream {
	return &Stream{log: log, emit: emit, output: map[string]diagnostic{},
		failed: map[string]bool{}, packageFails: map[string]bool{}}
}

// Accept rejects malformed records instead of treating them as successful tests.
func (s *Stream) Accept(line []byte) error {
	var e testEvent
	if err := strictjson.DecodeExtensible(line, &e, strictjson.UnlimitedLimits()); err != nil {
		return fmt.Errorf("invalid test event: %w", err)
	}
	if e.Action == "" || e.Package == "" {
		return fmt.Errorf("test event lacks action or package")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	id := testID(e.Package, e.Test)
	switch e.Action {
	case "output":
		line := strings.TrimSpace(e.Output)
		if line == "" || strings.HasPrefix(line, "=== RUN ") ||
			strings.HasPrefix(line, "=== PAUSE ") || strings.HasPrefix(line, "=== CONT ") ||
			strings.HasPrefix(line, "--- PASS:") || strings.HasPrefix(line, "--- FAIL:") ||
			strings.HasPrefix(line, "--- SKIP:") || line == "FAIL" || line == "PASS" {
			return nil
		}
		d := s.output[id]
		if d.text != "" {
			line = "\n" + line
		}
		remaining := diagnosticLimit - len(d.text)
		if len(line) > remaining {
			line = line[:remaining]
			d.truncated = true
		}
		d.text += line
		s.output[id] = d
	case "fail":
		if s.failed[id] {
			return nil
		}
		s.failed[id] = true
		if e.Test == "" && s.packageFails[e.Package] {
			return nil
		}
		kind := "test"
		if e.Test == "" {
			kind = "package"
		} else {
			s.packageFails[e.Package] = true
			// Parent failures often only repeat a failing subtest. Preserve a
			// parent's own diagnostic when it has one.
			if s.output[id].text == "" {
				for child := range s.failed {
					if strings.HasPrefix(child, id+"/") {
						return nil
					}
				}
			}
		}
		d := s.output[id]
		if s.emit != nil {
			s.emit(Failure{Test: id, Kind: kind, Summary: d.text, Truncated: d.truncated,
				Seconds: e.Elapsed, Log: s.log})
		}
	}
	return nil
}

func testID(pkg, test string) string {
	pkg = strings.TrimPrefix(pkg, "tetra_language/")
	if pkg == "tetra_language" {
		pkg = "."
	} else if !strings.HasPrefix(pkg, "./") {
		pkg = "./" + pkg
	}
	if test == "" {
		return pkg
	}
	return pkg + "/" + test
}

// ReadFailures reads existing events using the same rules as the live stream.
func ReadFailures(r io.Reader, log string) ([]Failure, error) {
	var result []Failure
	s := NewStream(log, func(f Failure) { result = append(result, f) })
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 4096), 4<<20)
	for scanner.Scan() {
		if err := s.Accept(scanner.Bytes()); err != nil {
			return nil, err
		}
	}
	return result, scanner.Err()
}
