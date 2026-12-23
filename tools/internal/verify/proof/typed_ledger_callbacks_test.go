package proof

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestTypedEntryLedgerCallbacks(t *testing.T) {
	root := t.TempDir()
	ledger := filepath.Join(root, "compiler", "driver", "entryledger")
	if err := os.MkdirAll(ledger, 0o700); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"go.mod": "module tetra_language\n\ngo 1.26\n",
		"compiler/driver/entryledger/ledger.go": `package entryledger
type Build struct{}
func Enabled() bool { return false }
func Unrecordable(string) {}
func CaptureIR(string, any, map[string]string) {}
func BeginBuild(string, string, string, any, bool) *Build { return nil }
func (*Build) Finish(any, error) {}
func (*Build) RecordValue(string, any) {}
`,
		"compiler/driver/dot.go": `package driver
import . "tetra_language/compiler/driver/entryledger"
func dotRecorder() { Unrecordable("x") }
func TestDotUnrecordable() { dotRecorder() }
`,
		"compiler/driver/buildplan/buildplan.go": `package buildplan
func SourceModules(string) []string { return nil }
`,
		"compiler/ir/lower/lower.go": `package lower
type ProgramResult struct { Program struct{}; CacheHits int }
func (r *ProgramResult) ModuleLoweringDigests([]string) (map[string]string, error) {
 _ = r.CacheHits
 return nil, nil
}
`,
		"compiler/driver/fixture.go": `package driver
import (
 "tetra_language/compiler/driver/buildplan"
 "tetra_language/compiler/driver/entryledger"
 "tetra_language/compiler/ir/lower"
)
type state struct { CacheHits int }
var captured state
var escaped *entryledger.Build
var ordinary int
type goodError struct{}
func (goodError) Error() string { return "ok" }
type badError struct{}
func (badError) Error() string { _ = captured.CacheHits; return "bad" }
type badJSON struct{}
func (badJSON) MarshalJSON() ([]byte, error) { _ = captured.CacheHits; return nil, nil }
type errorJSON struct{}
func (errorJSON) MarshalJSON() ([]byte, error) { return nil, badError{} }
type badText struct{}
func (badText) MarshalText() ([]byte, error) { _ = captured.CacheHits; return nil, nil }
type wrapper struct { Values []badText }
func good() {
 b := entryledger.BeginBuild("", "", "", 0, false)
 v := struct{ N int }{1}; e := goodError{}
 if b != nil { defer func() { b.Finish(v, e) }() }
}
func errorCallback() {
 b := entryledger.BeginBuild("", "", "", 0, false); e := badError{}
 if b != nil { defer func() { b.Finish(nil, e) }() }
}
func dynamicError(e error) {
 b := entryledger.BeginBuild("", "", "", 0, false)
 if b != nil { defer func() { b.Finish(nil, e) }() }
}
func jsonCallback() {
 b := entryledger.BeginBuild("", "", "", 0, false); v := badJSON{}
 if b != nil { defer func() { b.Finish(v, nil) }() }
}
func jsonErrorCallback() {
 b := entryledger.BeginBuild("", "", "", 0, false); v := errorJSON{}
 if b != nil { defer func() { b.Finish(v, nil) }() }
}
func optionErrorCallback() {
 b := entryledger.BeginBuild("", "", "", errorJSON{}, false); b.Finish(nil, nil)
}
func textCallback() {
 b := entryledger.BeginBuild("", "", "", 0, false); v := wrapper{}
 b.RecordValue("value", v)
}
func dynamicValue(v any) {
 b := entryledger.BeginBuild("", "", "", 0, false); b.RecordValue("value", v)
}
func leaked() { b := entryledger.BeginBuild("", "", "", 0, false); escaped = b }
func guarded() {
 b := entryledger.BeginBuild("", "", "", 0, false)
 if b != nil { ordinary++; b.RecordValue("value", 1) }
}
func enabled() { if entryledger.Enabled() { entryledger.Unrecordable("x") } }
func enabledWork() { if entryledger.Enabled() { ordinary++ } }
func enabledReceive(ch <-chan string) {
 if entryledger.Enabled() { entryledger.Unrecordable(<-ch) }
}
func enabledVariable() {
 enabled := entryledger.Enabled(); if enabled { entryledger.Unrecordable("x") }
}
func enabledVariableWork() { enabled := entryledger.Enabled(); if enabled { ordinary++ } }
func enabledVariableEscape() {
 enabled := entryledger.Enabled(); if enabled { entryledger.Unrecordable("x") }
 if enabled { ordinary++ }
}
func capture() { entryledger.CaptureIR("", struct{ N int }{1}, nil) }
func captureBad() { entryledger.CaptureIR("", badJSON{}, nil) }
func guardedCapture() {
 v := struct{ N int }{1}
 if entryledger.Enabled() { entryledger.CaptureIR("", v, nil) }
}
func buildFileWithStatsOptAndSingleMemoryRouteV8() {
 outputPath := ""
 loweringResult := &lower.ProgramResult{}
 build := struct { world string }{}
	if entryledger.Enabled() {
		digests, _ := loweringResult.ModuleLoweringDigests(buildplan.SourceModules(build.world))
		entryledger.CaptureIR(outputPath, loweringResult.Program, digests)
	}
}
func TestReviewedGuardCallee() { buildFileWithStatsOptAndSingleMemoryRouteV8() }
func TestGood() { good() }
func TestErrorCallback() { errorCallback() }
func TestDynamicError() { dynamicError(goodError{}) }
func TestJSONCallback() { jsonCallback() }
func TestJSONErrorCallback() { jsonErrorCallback() }
func TestOptionErrorCallback() { optionErrorCallback() }
func TestTextCallback() { textCallback() }
func TestDynamicValue() { dynamicValue(1) }
func TestLeaked() { leaked() }
func TestGuarded() { guarded() }
func TestEnabled() { enabled() }
func TestEnabledWork() { enabledWork() }
func TestEnabledReceive() { enabledReceive(make(chan string)) }
func TestEnabledVariable() { enabledVariable() }
func TestEnabledVariableWork() { enabledVariableWork() }
func TestEnabledVariableEscape() { enabledVariableEscape() }
func TestCapture() { capture() }
func TestCaptureBad() { captureBad() }
func TestGuardedCapture() { guardedCapture() }
`,
	}
	for name, contents := range files {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(root, name)), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, name), []byte(contents), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command("go", "list", "-p=1", "-deps", "-export", "-json", "./compiler/driver")
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "GOWORK=off")
	raw, err := cmd.Output()
	if err != nil {
		t.Fatalf("list fixture: %v", err)
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	var metadata bytes.Buffer
	encoder := json.NewEncoder(&metadata)
	for {
		var pkg listedPackage
		if err := decoder.Decode(&pkg); err == io.EOF {
			break
		} else if err != nil {
			t.Fatal(err)
		}
		if pkg.ImportPath == "tetra_language/compiler/driver" {
			pkg.ForTest = pkg.ImportPath
			pkg.ImportPath += " [fixture.test]"
		}
		if err := encoder.Encode(pkg); err != nil {
			t.Fatal(err)
		}
	}
	scan, err := NewTypedProcessClassifier(root, metadata.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	// The fixture tests callback behavior, not the separately pinned source digest.
	scan.ledgerChecked, scan.ledgerValid = true, true
	for _, tc := range []struct {
		name, reason string
		want         bool
	}{
		{"TestGood", "", true},
		{"TestErrorCallback", "recorder callback Error reads process field CacheHits", false},
		{"TestDynamicError", "recorder callback Error reads process field CacheHits", false},
		{"TestJSONCallback", "recorder callback MarshalJSON reads process field CacheHits", false},
		{"TestJSONErrorCallback", "recorder callback Error reads process field CacheHits", false},
		{"TestOptionErrorCallback", "recorder callback Error reads process field CacheHits", false},
		{"TestTextCallback", "recorder callback MarshalText reads process field CacheHits", false},
		{"TestDynamicValue", "ledger value has an unresolved dynamic type", false},
		{"TestLeaked", "entry ledger export BeginBuild", false},
		{"TestGuarded", "entry ledger export BeginBuild", false},
		{"TestEnabled", "", true}, {"TestEnabledWork", "entry ledger export Enabled", false},
		{"TestEnabledReceive", "entry ledger export Enabled", false},
		{"TestEnabledVariable", "", true},
		{"TestEnabledVariableWork", "entry ledger export Enabled", false},
		{"TestEnabledVariableEscape", "entry ledger export Enabled", false},
		{"TestCapture", "", true},
		{"TestCaptureBad", "recorder callback MarshalJSON reads process field CacheHits", false},
		{"TestGuardedCapture", "", true}, {"TestDotUnrecordable", "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := scan.Classify("./compiler/driver/" + tc.name)
			if got.Complete != tc.want || got.ProcessBehavior ||
				!strings.Contains(got.Reason, tc.reason) {
				t.Fatalf("classification = %+v", got)
			}
		})
	}
	got := scan.Classify("./compiler/driver/TestReviewedGuardCallee")
	if !got.Complete || !got.ProcessBehavior {
		t.Fatalf("reviewed guard callee process observation: %+v", got)
	}
}
