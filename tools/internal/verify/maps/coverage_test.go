package maps

import (
	"strings"
	"testing"
)

func TestCoverageFailsClosed(t *testing.T) {
	source := Sources{Digest: "source", Files: map[string]SourceFile{
		"compiler/p.go": {Functions: []Function{
			{ID: "a", FirstLine: 2, FirstCol: 1, LastLine: 4},
			{ID: "b", FirstLine: 5, FirstCol: 1, LastLine: 7},
			{ID: "empty", FirstLine: 8, FirstCol: 1, LastLine: 8},
		}},
	}}
	paths := map[string]string{"module/p.go": "compiler/p.go"}
	for _, tc := range []struct {
		name, profile string
		complete      bool
		matches       bool
		wantError     bool
	}{
		{"valid", "mode: set\nmodule/p.go:2.1,4.2 1 1\n" +
			"module/p.go:5.1,7.2 1 0\nmodule/p.go:8.1,8.1 0 0\n", true, true, false},
		{"empty", "mode: set\n", true, true, true},
		{"mode", "mode: count\nmodule/p.go:2.1,4.2 1 1\n", true, true, true},
		{"unknown file", "mode: set\nunknown:2.1,4.2 1 1\n", true, true, true},
		{"bad count", "mode: set\nmodule/p.go:2.1,4.2 1 2\n", true, true, true},
		{"missing children", "mode: set\nmodule/p.go:2.1,4.2 1 1\n", false, true, true},
		{"rerun differs", "mode: set\nmodule/p.go:2.1,4.2 1 1\n", true, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Coverage(source, strings.NewReader(tc.profile), paths,
				CoverageContext{TestID: "test", Image: "image", Complete: tc.complete,
					MatchesPass: tc.matches})
			if (err != nil) != tc.wantError {
				t.Fatalf("coverage: %+v, %v", got, err)
			}
			if err == nil && (!got.Reached["a"] || got.Reached["b"] || !got.Reached["empty"] ||
				!Unreached(source, got, []string{"b"}) || Unreached(source, got, []string{"a"})) {
				t.Fatalf("unexpected reachability: %+v", got)
			}
		})
	}
}

func TestCoverageAmbiguousSameLineIsReached(t *testing.T) {
	source := Sources{Digest: "source", Files: map[string]SourceFile{
		"compiler/p.go": {Functions: []Function{{ID: "a", FirstLine: 2, FirstCol: 1, LastLine: 2},
			{ID: "b", FirstLine: 2, FirstCol: 10, LastLine: 2}}},
	}}
	reach, err := Coverage(source, strings.NewReader("mode: set\np.go:2.1,2.20 1 0\n"),
		map[string]string{"p.go": "compiler/p.go"}, CoverageContext{TestID: "test",
			Image: "image", Complete: true, MatchesPass: true})
	if err != nil || !reach.Reached["a"] || !reach.Reached["b"] {
		t.Fatalf("ambiguous map: %+v, %v", reach, err)
	}
}

func TestCoverageRequiresEntryBlock(t *testing.T) {
	source := Sources{Digest: "source", Files: map[string]SourceFile{
		"compiler/p.go": {Functions: []Function{{ID: "f", FirstLine: 2, FirstCol: 10, LastLine: 5}}},
	}}
	reach, err := Coverage(source, strings.NewReader("mode: set\np.go:3.1,4.1 1 0\n"),
		map[string]string{"p.go": "compiler/p.go"}, CoverageContext{TestID: "test",
			Image: "image", Complete: true, MatchesPass: true})
	if err != nil || !reach.Reached["f"] {
		t.Fatalf("missing entry block was not treated as reached: %+v, %v", reach, err)
	}
}

func TestCoverageObservationsDistinguishPositiveNegativeAndUnknown(t *testing.T) {
	source := Sources{Digest: "source", Files: map[string]SourceFile{
		"compiler/p.go": {Functions: []Function{
			{ID: "hit", FirstLine: 2, FirstCol: 10, LastLine: 2, LastCol: 14},
			{ID: "ambiguous", FirstLine: 2, FirstCol: 25, LastLine: 2, LastCol: 30},
			{ID: "miss", FirstLine: 3, FirstCol: 10, LastLine: 3, LastCol: 14},
			{ID: "uninstrumented", FirstLine: 4, FirstCol: 10, LastLine: 4, LastCol: 14},
		}},
	}}
	const profile = "mode: set\np.go:2.10,2.15 1 1\np.go:2.11,2.28 1 1\np.go:3.10,3.15 1 0\n"
	paths := map[string]string{"p.go": "compiler/p.go"}
	reach, err := Coverage(source, strings.NewReader(profile), paths, CoverageContext{
		TestID: "test", Image: "image", Complete: true, MatchesPass: true})
	if err != nil || reach.Observed == nil || !reach.Observed.Files["compiler/p.go"] ||
		!reach.Observed.Functions["hit"] || !reach.Reached["ambiguous"] ||
		!reach.Reached["uninstrumented"] || !Unreached(source, reach, []string{"miss"}) {
		t.Fatalf("invalid coverage map: %+v, %v", reach, err)
	}
	hit, known := reach.Observed.Functions["miss"]
	if !known || hit || len(reach.Observed.Functions) != 2 {
		t.Fatalf("ambiguous and uninstrumented functions must stay unknown: %+v", reach.Observed)
	}
	positive, err := ObserveCoverage(source, strings.NewReader(profile), paths)
	if err != nil || len(positive.Functions) != 1 || !positive.Functions["hit"] {
		t.Fatalf("positive-only observation included other outcomes: %+v, %v", positive, err)
	}
	zeros := strings.NewReader("mode: set\np.go:3.10,3.15 1 0\n")
	reach, err = Coverage(source, zeros, paths, CoverageContext{
		TestID: "test", Image: "image", Complete: true, MatchesPass: true})
	if err != nil || len(reach.Observed.Files) != 0 {
		t.Fatalf("one zero counter ruled out a whole file: %+v, %v", reach, err)
	}
}

func TestInstrumentationDoesNotStartWork(t *testing.T) {
	args, env, err := Instrumentation(
		"./compiler/tests/example", "TestA/sub.*", "/cache/p", "/cache/c")
	want := "nice -n 19 go test -p=1 -count=1 -cover -covermode=set " +
		"-coverpkg=./compiler/... -coverprofile=/cache/p -run=^TestA$/^sub\\.\\*$ " +
		"./compiler/tests/example"
	if err != nil || strings.Join(args, " ") != want || len(env) != 1 ||
		env[0] != "GOCOVERDIR=/cache/c" {
		t.Fatalf("job = %q %q, %v", args, env, err)
	}
}
