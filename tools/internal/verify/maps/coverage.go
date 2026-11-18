package maps

import (
	"bufio"
	"fmt"
	"io"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

type Reachability struct {
	TestID       string                `json:"test_id"`
	Image        string                `json:"image"`
	SourceDigest string                `json:"source_digest"`
	Reached      map[string]bool       `json:"reached"`
	Complete     bool                  `json:"complete"`
	Observed     *CoverageObservations `json:"observed,omitempty"`
}

// CoverageObservations reports instrumented blocks for diagnostics only. A true
// entry has a positive count. A false entry has an attested negative result.
// An absent entry is unknown. Proofs use Reached instead.
type CoverageObservations struct {
	Files          map[string]bool `json:"files"`
	Functions      map[string]bool `json:"functions"`
	NamedFunctions map[string]bool `json:"named_functions,omitempty"`
}

type CoverageContext struct {
	TestID      string
	Image       string
	Complete    bool
	MatchesPass bool
}

// Coverage consumes a merged set-mode profile from the instrumented rerun and its
// Go children. Uninstrumented functions count as reached. File paths must be mapped
// explicitly to the source inventory, and the collector must attest completeness.
func Coverage(source Sources, profile io.Reader, paths map[string]string,
	context CoverageContext) (Reachability, error) {
	if context.TestID == "" || context.Image == "" || !context.Complete || !context.MatchesPass {
		return Reachability{}, fmt.Errorf("incomplete instrumented rerun")
	}
	covered, observed, err := scanCoverage(source, profile, paths, true)
	if err != nil {
		return Reachability{}, err
	}
	return Reachability{TestID: context.TestID, Image: context.Image, SourceDigest: source.Digest,
		Reached: covered, Complete: true, Observed: &observed}, nil
}

// ObserveCoverage reports positive counts only. It cannot establish a negative
// result or create reachability proof evidence from a diagnostic profile.
func ObserveCoverage(source Sources, profile io.Reader, paths map[string]string) (
	CoverageObservations, error,
) {
	_, observed, err := scanCoverage(source, profile, paths, false)
	return observed, err
}

func scanCoverage(source Sources, profile io.Reader, paths map[string]string,
	complete bool) (map[string]bool, CoverageObservations, error) {
	if source.Digest == "" || len(source.Files) == 0 {
		return nil, CoverageObservations{}, fmt.Errorf("incomplete coverage source inventory")
	}
	covered := make(map[string]bool)
	seen := make(map[string]bool)
	observed := CoverageObservations{Files: make(map[string]bool), Functions: make(map[string]bool),
		NamedFunctions: make(map[string]bool)}
	scanner := bufio.NewScanner(profile)
	scanner.Buffer(make([]byte, 4096), 4*1024*1024)
	if !scanner.Scan() || strings.TrimSpace(scanner.Text()) != "mode: set" {
		return nil, CoverageObservations{}, fmt.Errorf("coverage mode is not set")
	}
	rows := 0
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) != 3 {
			return nil, CoverageObservations{}, fmt.Errorf("invalid coverage record")
		}
		colon := strings.LastIndex(fields[0], ":")
		if colon <= 0 {
			return nil, CoverageObservations{}, fmt.Errorf("invalid coverage location")
		}
		path, ok := paths[fields[0][:colon]]
		file, known := source.Files[path]
		if !ok || !known {
			return nil, CoverageObservations{}, fmt.Errorf("unknown coverage source %s", fields[0][:colon])
		}
		start, end, err := coveragePositions(fields[0][colon+1:])
		if err != nil {
			return nil, CoverageObservations{}, err
		}
		statements, err := strconv.ParseUint(fields[1], 10, 32)
		if err != nil {
			return nil, CoverageObservations{}, fmt.Errorf("invalid statement count")
		}
		count, err := strconv.ParseUint(fields[2], 10, 64)
		if err != nil || count > 1 {
			return nil, CoverageObservations{}, fmt.Errorf("invalid set coverage count")
		}
		// A zero counter cannot speak for uninstrumented code in the same file.
		if count != 0 {
			observed.Files[path] = true
		}
		var overlap []Function
		for _, fn := range file.Functions {
			if start.line <= fn.LastLine && end.line >= fn.FirstLine {
				overlap = append(overlap, fn)
			}
		}
		for _, fn := range overlap {
			if count != 0 && blockInsideFunction(fn, start, end) {
				observed.Functions[fn.ID] = true
				if fn.Name != "" {
					observed.NamedFunctions[path+":"+fn.Name] = true
				}
			}
			if !complete {
				continue
			}
			if start.line == fn.FirstLine && start.col == fn.FirstCol && statements > 0 {
				seen[fn.ID] = true
			}
			if count != 0 || statements == 0 || len(overlap) != 1 {
				covered[fn.ID] = true
			}
		}
		rows++
	}
	if err := scanner.Err(); err != nil {
		return nil, CoverageObservations{}, err
	}
	if rows == 0 {
		return nil, CoverageObservations{}, fmt.Errorf("empty coverage profile")
	}
	if complete {
		for _, file := range source.Files {
			for _, fn := range file.Functions {
				if !seen[fn.ID] {
					covered[fn.ID] = true
				} else if !covered[fn.ID] {
					observed.Functions[fn.ID] = false
				}
			}
		}
	}
	return covered, observed, nil
}

type coveragePosition struct{ line, col int }

func (p coveragePosition) before(other coveragePosition) bool {
	return p.line < other.line || p.line == other.line && p.col < other.col
}

func blockInsideFunction(fn Function, start, end coveragePosition) bool {
	first := coveragePosition{fn.FirstLine, fn.FirstCol}
	last := coveragePosition{fn.LastLine, fn.LastCol + 1}
	return fn.LastCol > 0 && !start.before(first) && start.before(last) && !last.before(end)
}

func coveragePositions(location string) (coveragePosition, coveragePosition, error) {
	parts := strings.Split(location, ",")
	var positions [2]coveragePosition
	if len(parts) != 2 {
		return positions[0], positions[1], fmt.Errorf("invalid coverage range %q", location)
	}
	for i, part := range parts {
		line, col, ok := strings.Cut(part, ".")
		if !ok {
			return positions[0], positions[1], fmt.Errorf("invalid coverage position %q", part)
		}
		lineNum, lineErr := strconv.Atoi(line)
		colNum, colErr := strconv.Atoi(col)
		if lineErr != nil || colErr != nil || lineNum <= 0 || colNum <= 0 {
			return positions[0], positions[1], fmt.Errorf("invalid coverage position %q", part)
		}
		positions[i] = coveragePosition{lineNum, colNum}
	}
	if positions[1].before(positions[0]) {
		return positions[0], positions[1], fmt.Errorf("reversed coverage range")
	}
	return positions[0], positions[1], nil
}

// Instrumentation returns a job description, never starts it. Its caller must use
// the shared machine guard, collect both profiles, and compare its pass to the original.
func Instrumentation(pkg, test, profile, coverDir string) ([]string, []string, error) {
	if pkg == "" || strings.HasPrefix(pkg, "-") || test == "" ||
		!filepath.IsAbs(profile) || !filepath.IsAbs(coverDir) {
		return nil, nil, fmt.Errorf("invalid instrumentation request")
	}
	parts := strings.Split(test, "/")
	for i, part := range parts {
		if part == "" {
			return nil, nil, fmt.Errorf("empty test name segment")
		}
		parts[i] = "^" + regexp.QuoteMeta(part) + "$"
	}
	args := []string{"nice", "-n", "19", "go", "test", "-p=1", "-count=1", "-cover", "-covermode=set",
		"-coverpkg=./compiler/...", "-coverprofile=" + profile, "-run=" + strings.Join(parts, "/"), pkg}
	return args, []string{"GOCOVERDIR=" + coverDir}, nil
}

// Unreached checks only the changed function IDs against the old image's map.
func Unreached(old Sources, reach Reachability, changed []string) bool {
	if !reach.Complete || reach.SourceDigest == "" || reach.SourceDigest != old.Digest ||
		reach.Reached == nil {
		return false
	}
	known := make(map[string]bool)
	for _, file := range old.Files {
		for _, fn := range file.Functions {
			known[fn.ID] = true
		}
	}
	sort.Strings(changed)
	for _, id := range changed {
		if !known[id] || reach.Reached[id] {
			return false
		}
	}
	return true
}
