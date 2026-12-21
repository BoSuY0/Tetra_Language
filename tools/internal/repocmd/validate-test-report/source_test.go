package command

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"tetra_language/compiler"
	"tetra_language/internal/toon"
)

const controlSource = `// test "comment does not run":
func helper() -> Int:
    let text: String = "test \"quoted\""
    return text.len

test "first\n第二行":
    expect true

test "same name":
    expect true
`

const sameCaseSource = `test "same name":
    expect true
`

func sourceTestWrite(t *testing.T, root, name, source string) {
	t.Helper()
	path := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestSourceTestInventoryUsesCompilerDeclarations(t *testing.T) {
	root := t.TempDir()
	sourceTestWrite(t, root, "examples/first.t4", controlSource)
	sourceTestWrite(t, root, "examples/second.tetra", sameCaseSource)
	sourceTestWrite(t, root, "examples/.cache/ignored.t4", "invalid source")
	sourceTestWrite(t, root, "examples/Capsule.t4", "invalid capsule")
	sourceTestWrite(t, root, "examples/Tetra.capsule", "invalid legacy capsule")
	sourceTestWrite(t, root, "lib/main.t4", "func main() -> Int:\n    return 0\n")
	sourceTestWrite(t, root, "compiler/frontend/syntax/testdata/test.t4", sameCaseSource)
	s := sourceSelection{root: root, target: "linux-x64", roots: []string{"lib", "examples"}}
	inv, err := s.inventory()
	if err != nil {
		t.Fatal(err)
	}
	want := []sourceTest{
		{"examples/first.t4", 0, "first\n第二行"},
		{"examples/first.t4", 1, "same name"},
		{"examples/second.tetra", 0, "same name"},
	}
	if !slices.Equal(inv.tests, want) {
		t.Fatalf("declarations=%+v; want %+v", inv.tests, want)
	}
}

func TestSourceTestInventoryRefusesSymlinksAndMalformedSources(t *testing.T) {
	root := t.TempDir()
	sourceTestWrite(t, root, "examples/visible.t4", sameCaseSource)
	sourceTestWrite(t, root, "outside.t4", sameCaseSource)
	link := filepath.Join(root, "examples", "alias.t4")
	if err := os.Symlink(filepath.Join(root, "outside.t4"), link); err != nil {
		t.Fatal(err)
	}
	s := sourceSelection{root: root, target: "linux-x64", roots: []string{"examples"}}
	if _, err := s.inventory(); err == nil ||
		!strings.Contains(err.Error(), "symlink") {
		t.Fatalf("symlink error: %v", err)
	}
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	sourceTestWrite(t, root, "examples/malformed.t4", "test \"unfinished\":\n")
	if _, err := s.inventory(); err == nil ||
		!strings.Contains(err.Error(), "parse source-test input") {
		t.Fatalf("malformed file error: %v", err)
	}
}

func TestSourceTestReportMatchesEveryDeclaration(t *testing.T) {
	root := t.TempDir()
	paths := []string{"examples/first.t4", "examples/second.t4"}
	var rows []compiler.TestRunnerResult
	for _, path := range paths {
		sourceTestWrite(t, root, path, sameCaseSource)
		cases, err := compiler.TestRunnerSources([]byte(sameCaseSource), path)
		if err != nil || len(cases) != 1 {
			t.Fatalf("runner declarations for %s: %d, %v", path, len(cases), err)
		}
		rows = append(rows, cases[0].ResultWithDuration(0, nil, 1))
	}
	if rows[0].FunctionName != rows[1].FunctionName {
		t.Fatal("the independent files did not exercise a real generated name collision")
	}
	s := sourceSelection{root: root, target: "linux-x64", roots: []string{"examples"}}
	selection, err := s.inventory()
	if err != nil {
		t.Fatal(err)
	}
	jsonReport := func(t *testing.T, result []compiler.TestRunnerResult, target string) []byte {
		t.Helper()
		data, err := json.Marshal(compiler.NewTestRunnerReportForTarget(result, target))
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	good := jsonReport(t, rows, "linux-x64")
	if err := validateTestReport(good, selection); err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{`"index":0`, `"exit_code":0`} {
		bad := strings.Replace(string(good), field, strings.TrimSuffix(field, "0")+"null", 1)
		if err := validateTestReport([]byte(bad), selection); err == nil {
			t.Fatalf("accepted null instead of %s", field)
		}
	}
	for _, test := range []struct {
		name string
		data func(*testing.T) []byte
	}{
		{"missing with internally valid counts", func(t *testing.T) []byte {
			return jsonReport(t, rows[:1], "linux-x64")
		}},
		{"duplicate same-file identity", func(t *testing.T) []byte {
			return jsonReport(t, []compiler.TestRunnerResult{rows[0], rows[0]}, "linux-x64")
		}},
		{"reordered", func(t *testing.T) []byte {
			report := compiler.NewTestRunnerReportForTarget(rows, "linux-x64")
			report.Results[0], report.Results[1] = report.Results[1], report.Results[0]
			data, err := json.Marshal(report)
			if err != nil {
				t.Fatal(err)
			}
			return data
		}},
		{"wrong target", func(t *testing.T) []byte {
			return jsonReport(t, rows, "linux-x32")
		}},
		{"passed with non-zero exit", func(t *testing.T) []byte {
			mutated := slices.Clone(rows)
			mutated[0].ExitCode = 1
			return jsonReport(t, mutated, "linux-x64")
		}},
		{"passed with a run error", func(t *testing.T) []byte {
			mutated := slices.Clone(rows)
			mutated[0].Error = "native runner did not complete"
			return jsonReport(t, mutated, "linux-x64")
		}},
		{"real failure does not satisfy positive suite", func(t *testing.T) []byte {
			mutated := slices.Clone(rows)
			mutated[0].Passed = false
			mutated[0].ExitCode = 1
			mutated[0].Error = "exit code 1"
			return jsonReport(t, mutated, "linux-x64")
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			if err := validateTestReport(test.data(t), selection); err == nil {
				t.Fatal("accepted mismatched source-test report")
			}
		})
	}
	sourceTestWrite(t, root, paths[1], strings.Replace(sameCaseSource, "same name", "renamed", 1))
	selection, err = s.inventory()
	if err != nil {
		t.Fatal(err)
	}
	if err := validateTestReport(good, selection); err == nil {
		t.Fatal("accepted a stale report after a declaration rename")
	}
}

func TestSourceSelectionOriginalOrdinals(t *testing.T) {
	root := t.TempDir()
	path := "packages/demo/math.parts/cases.t4"
	sourceTestWrite(t, root, path, `module math
test "first":
    expect true
test "second":
    expect true
bench "timed":
    expect true
test "last":
    expect true
`)
	s := sourceSelection{root: root, target: "linux-x64", roots: []string{"packages"}}
	full, err := s.inventory()
	if err != nil || len(full.tests) != 3 {
		t.Fatalf("full inventory: %+v, %v", full, err)
	}
	s.filter = "^(second|last)$"
	filtered, err := s.inventory()
	if err != nil {
		t.Fatal(err)
	}
	rows := []compiler.TestRunnerResult{
		{Name: "second", Index: 1, Filename: path, FunctionName: "__tetra_test_0_second", Passed: true},
		{Name: "last", Index: 3, Filename: path, FunctionName: "__tetra_test_1_last", Passed: true},
	}
	raw, err := json.Marshal(compiler.NewTestRunnerReportForTarget(rows, s.target))
	if err != nil {
		t.Fatal(err)
	}
	mirror, err := toon.ConvertJSONToTOON(raw, toon.DefaultEncoderOptions())
	if err != nil {
		t.Fatal(err)
	}
	for _, data := range [][]byte{raw, mirror} {
		if err := validateTestReport(data, filtered); err != nil {
			t.Fatal(err)
		}
		if validateTestReport(data, full) == nil || validateTestReport(data, nil) == nil {
			t.Fatal("accepted sparse results without matching filter")
		}
	}
	for _, filter := range []string{"^timed$", "^missing$", "(", "(?i)foo"} {
		s.filter = filter
		if _, err := s.inventory(); err == nil {
			t.Fatalf("accepted empty or unsupported selection %q", filter)
		}
	}
}

func TestSourceRunRejectsDriftAndStaleOutput(t *testing.T) {
	for _, tc := range []struct {
		name, action string
	}{
		{"unchanged", ":"},
		{"body changed", "echo '// changed' >>lib/test.t4"},
		{"added", "cp lib/test.t4 lib/added.t4"},
		{"removed", "mv lib/test.t4 old.t4"},
		{"nonzero exit", "exit 1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			sourceTestWrite(t, root, "lib/test.t4", sameCaseSource)
			s := sourceSelection{
				root: root, target: "linux-x64", roots: []string{"lib"}, filter: "^same name$",
			}
			inv, err := s.inventory()
			if err != nil {
				t.Fatal(err)
			}
			bin := filepath.Join(root, "runner")
			// Every invocation emits a valid report for the original selection.
			script := `#!/bin/sh
set -eu
test "$#" = 6
test "$*" = 'test --require-tests --report=json --target=linux-x64 --run=^same name$ lib'
cat <<'JSON'
{"target":"linux-x64","total":1,"passed":1,"failed":0,"duration_ms":1,
"files":[{"filename":"lib/test.t4","total":1,"passed":1,"failed":0,"duration_ms":1}],
"results":[{"filename":"lib/test.t4","index":0,"name":"same name","passed":true,
"function_name":"__tetra_test_0_same_name","exit_code":0,"duration_ms":1}]}
JSON
` + tc.action + "\n"
			if err := os.WriteFile(bin, []byte(script), 0o700); err != nil {
				t.Fatal(err)
			}
			raw, err := s.run(bin, inv)
			if (err == nil) != (tc.name == "unchanged") || validateTestReport(raw, inv) != nil {
				t.Fatalf("source test run: error=%v output=%s", err, raw)
			}
		})
	}
}
