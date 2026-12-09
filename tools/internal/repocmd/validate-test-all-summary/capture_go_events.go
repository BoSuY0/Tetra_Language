//go:build linux

package command

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"strings"

	"tetra_language/internal/strictjson"
)

const canonicalGoMaxIdentities = 100_000

type goEventFact struct {
	starts, ends int
	action       string
	failed       bool
	bad          bool
	offset       int64
	length       int
}

func (f *goEventFact) observe(action string, offset int64, length int) {
	switch action {
	case "start", "run":
		f.starts++
		f.bad = f.bad || f.starts != 1 || f.ends != 0
	case "pass", "fail", "skip":
		f.ends++
		f.bad = f.bad || f.ends != 1 || f.starts != 1
		if f.ends == 1 {
			f.action = action
			f.offset, f.length = offset, length
		}
		f.failed = f.failed || (action == "fail" && f.starts != 0)
	}
}

func (f goEventFact) complete() bool {
	return !f.bad && f.starts == 1 && f.ends == 1
}

type goEventPackageFacts struct {
	goEventFact
	tests   map[string]*goEventFact
	gaps    map[string]bool
	cached  bool
	ranTest bool
}

type canonicalGoFacts map[string]*goEventPackageFacts

func (facts canonicalGoFacts) apply(row *canonicalGoRow, allowPass bool) {
	pkg := facts[row.Package]
	if pkg == nil {
		row.Reason = "package-not-observed"
		return
	}
	fact := &pkg.goEventFact
	if row.Test != "" {
		fact = pkg.tests[row.Test]
		if fact == nil {
			row.Reason = "case-not-observed"
			return
		}
	}
	row.Action = fact.action
	switch {
	case fact.failed:
		row.Status, row.Action = "fail", "fail"
	case pkg.cached:
		row.Reason = "cached-package"
	case !fact.complete() || !pkg.complete():
		row.Reason = "missing-or-conflicting-terminal"
	case fact.action == "skip":
		row.Reason = "observed-skip"
	case row.Test == "" && (row.ResultMode != canonicalGoPackage || !pkg.ranTest):
		row.Reason = "no-named-execution-established-for-package"
	case row.Test != "" && pkg.gaps[row.Test]:
		row.Reason = "incomplete-descendant"
	case allowPass && fact.action == "pass" && pkg.action == "pass":
		row.Status = "pass"
	}
}

func readCanonicalGoStream(path string) (canonicalGoFacts, string, bool) {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return nil, "", false
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, "", false
	}
	defer file.Close()
	opened, err := file.Stat()
	if err != nil || !os.SameFile(info, opened) {
		return nil, "", false
	}
	facts, digest, complete := scanCanonicalGoStream(file)
	after, err := os.Lstat(path)
	if err != nil || !os.SameFile(opened, after) ||
		opened.Size() != after.Size() || !opened.ModTime().Equal(after.ModTime()) {
		return nil, "", false
	}
	return facts, digest, complete
}

func scanCanonicalGoStream(input io.Reader) (canonicalGoFacts, string, bool) {
	hash := sha256.New()
	reader := bufio.NewReaderSize(io.TeeReader(input, hash), 1<<20)
	facts := canonicalGoFacts{}
	complete, discarding, identities := true, false, 0
	var offset int64
	for {
		line, readErr := reader.ReadSlice('\n')
		start := offset
		offset += int64(len(line))
		if errors.Is(readErr, bufio.ErrBufferFull) {
			complete, discarding = false, true
			continue
		}
		if len(line) != 0 && !discarding && !facts.observe(line, &identities, start) {
			complete = false
		}
		discarding = false
		if errors.Is(readErr, io.EOF) {
			complete = complete && len(line) == 0
			break
		}
		if readErr != nil {
			return nil, "", false
		}
	}
	for _, pkg := range facts {
		complete = complete && pkg.complete()
		pkg.gaps = map[string]bool{}
		for name, fact := range pkg.tests {
			complete = complete && fact.complete()
			if fact.complete() && fact.action == "pass" {
				continue
			}
			for i := strings.LastIndexByte(name, '/'); i >= 0; i = strings.LastIndexByte(name, '/') {
				name = name[:i]
				pkg.gaps[name] = true
			}
		}
	}
	return facts, hex.EncodeToString(hash.Sum(nil)), complete && len(facts) != 0
}

func (facts canonicalGoFacts) observe(raw []byte, identities *int, offset int64) bool {
	var event map[string]json.RawMessage
	limits := strictjson.DefaultLimits()
	if strictjson.DecodeExtensible(raw, &event, limits) != nil {
		return false
	}
	values := map[string]string{}
	for key, raw := range event {
		switch key {
		case "Action", "Package", "Test", "Output", "ImportPath":
			var value string
			if len(raw) == 0 || raw[0] != '"' || strictjson.Decode(raw, &value, limits) != nil {
				return false
			}
			values[key] = value
		case "Time", "Elapsed", "FailedBuild", "Key", "Value", "Path":
		default:
			return false
		}
	}
	action, path, test := values["Action"], values["Package"], values["Test"]
	if action == "build-output" || action == "build-fail" {
		return event["ImportPath"] != nil && event["Package"] == nil && event["Test"] == nil
	}
	if !goEventPackage(path) || event["ImportPath"] != nil ||
		(event["Test"] != nil && test == "") {
		return false
	}
	pkg := facts[path]
	if pkg == nil {
		if *identities == canonicalGoMaxIdentities {
			return false
		}
		*identities++
		pkg = &goEventPackageFacts{tests: map[string]*goEventFact{}}
		facts[path] = pkg
	}
	switch action {
	case "output":
		pkg.cached = pkg.cached || (test == "" &&
			strings.HasPrefix(values["Output"], "ok  \t"+path+"\t(cached)"))
		return event["Output"] != nil
	case "pause", "cont", "attr", "artifacts":
		return true
	case "start":
		if test != "" {
			return false
		}
	case "run", "pass", "fail", "skip":
		if (test == "" && action == "run") || (test != "" && !goEventTest(test)) {
			return false
		}
	default:
		return false
	}
	if test == "" {
		pkg.observe(action, offset, len(raw))
		return true
	}
	fact := pkg.tests[test]
	if fact == nil {
		if *identities == canonicalGoMaxIdentities {
			return false
		}
		*identities++
		fact = &goEventFact{}
		pkg.tests[test] = fact
	}
	if pkg.starts != 1 || pkg.ends != 0 {
		fact.bad = true
		return false
	}
	fact.observe(action, offset, len(raw))
	return true
}
