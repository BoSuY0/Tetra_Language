package command

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"tetra_language/compiler"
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
	got, err := declaredSourceTests(root, []string{"lib", "examples"})
	want := []sourceTest{
		{"examples/first.t4", 0, "first\n第二行"},
		{"examples/first.t4", 1, "same name"},
		{"examples/second.tetra", 0, "same name"},
	}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("declarations=%+v error=%v; want %+v", got, err, want)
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
	if _, err := declaredSourceTests(root, []string{"examples"}); err == nil ||
		!strings.Contains(err.Error(), "symlink") {
		t.Fatalf("symlink error: %v", err)
	}
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	sourceTestWrite(t, root, "examples/malformed.t4", "test \"unfinished\":\n")
	if _, err := declaredSourceTests(root, []string{"examples"}); err == nil ||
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
	selection := &sourceSelection{root, "linux-x64", []string{"examples"}}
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
	if err := validateTestReport(good, selection); err == nil {
		t.Fatal("accepted a stale report after a declaration rename")
	}
}
