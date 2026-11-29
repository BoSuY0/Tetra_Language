package goshard

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	verifyexec "tetra_language/tools/internal/verify/exec"
)

const (
	sealedFixtureLiveA = "./tests/external/TestLiveA"
	sealedFixtureLiveB = "./tests/external/TestLiveB"
	sealedFixtureTiers = `{
	"schema":"tetra.verify.test-tiers.v1","state":"complete",
	"live_only":[
	  {"package":"./tests/external","test":"TestLiveA","reason":"sealed fixture","inputs":["go.mod"]},
	  {"package":"./tests/external","test":"TestLiveB","reason":"sealed fixture","inputs":["go.mod"]}
	],
	"legs":[{"id":"cold.sharded-historical-soaks",
	  "cases":["./compiler/tests/memory/TestParent/exact"]}]
}`
)

func TestSealedExactRequiresManifestIDs(t *testing.T) {
	for _, c := range []struct {
		label, manifest string
		ids             []string
		wantError       bool
	}{
		{"exact set, any order", sealedFixtureTiers,
			[]string{sealedFixtureLiveB, sealedFixtureLiveA}, false},
		{"unlisted", sealedFixtureTiers,
			[]string{sealedFixtureLiveA, "./tests/external/TestOther"}, true},
		{"duplicate", sealedFixtureTiers, []string{sealedFixtureLiveA, sealedFixtureLiveA}, true},
		{"missing", sealedFixtureTiers, []string{sealedFixtureLiveA}, true},
		{"extra", sealedFixtureTiers, []string{sealedFixtureLiveA, sealedFixtureLiveB, "extra"}, true},
		{"regex", sealedFixtureTiers, []string{sealedFixtureLiveA, "./tests/external/TestLive.*"}, true},
		{"nested", sealedFixtureTiers, []string{sealedFixtureLiveA, sealedFixtureLiveB + "/child"}, true},
		{
			"exact memory leaf", sealedFixtureTiers,
			[]string{sealedFixtureLiveA, "./compiler/tests/memory/TestParent/exact"}, true,
		},
		{
			"manifest drift", strings.Replace(sealedFixtureTiers, "TestLiveB", "TestOther", 1),
			[]string{sealedFixtureLiveA, sealedFixtureLiveB}, true,
		},
		{
			"manifest duplicate", strings.Replace(sealedFixtureTiers, "TestLiveB", "TestLiveA", 1),
			[]string{sealedFixtureLiveA, sealedFixtureLiveB}, true,
		},
		{
			"manifest nested", strings.Replace(sealedFixtureTiers, "TestLiveB", "TestLiveB/child", 1),
			[]string{sealedFixtureLiveA, sealedFixtureLiveB + "/child"}, true,
		},
		{
			"manifest memory parent",
			strings.Replace(sealedFixtureTiers, "./tests/external", "./compiler/tests/memory", 1),
			[]string{"./compiler/tests/memory/TestLiveA", sealedFixtureLiveB}, true,
		},
		{
			"manifest extra",
			strings.Replace(
				sealedFixtureTiers, "{\"package\":\"./tests/external\",\"test\":\"TestLiveB\"",
				`{"package":"./tests/external","test":"TestLiveC","reason":"x","inputs":["go.mod"]},`+
					`{"package":"./tests/external","test":"TestLiveB"`, 1),
			[]string{sealedFixtureLiveA, sealedFixtureLiveB}, true,
		},
	} {
		t.Run(c.label, func(t *testing.T) {
			root := t.TempDir()
			fixtureFile(t, root, "scripts/ci/test-tiers.json", c.manifest)
			dirs, err := sealedLiveTests(root, c.ids)
			if (err != nil) != c.wantError {
				t.Fatalf("ids=%v dirs=%v err=%v", c.ids, dirs, err)
			}
			if c.wantError {
				return
			}
			dir := filepath.Join(root, "tests", "external")
			if len(dirs) != 1 || len(dirs[dir]) != 2 {
				t.Fatalf("external package binding: %v", dirs)
			}
		})
	}
}

func TestSealedExactRejectsCrossingTheCallBoundary(t *testing.T) {
	ids := []string{sealedFixtureLiveA, sealedFixtureLiveB}
	for _, c := range []struct {
		name string
		edit func(*Options)
		want string
	}{
		{"no exact work", func(o *Options) { o.ExactMemorySlots = 0 }, "require exact slots"},
		{"no supplied executor", func(o *Options) { o.Executor = nil }, "supplied cold executor"},
		{"not cold", func(o *Options) { o.Class = "interactive" }, "supplied cold executor"},
		{"selection", func(o *Options) { o.Select = "selection.json" }, "selection or proof omissions"},
		{"standalone mask", func(o *Options) { o.ExactMemoryMask = "0" }, "standalone scheduling"},
		{"standalone ready order", func(o *Options) {
			o.ExactReadyFirst = true
		}, "standalone scheduling"},
		{"standalone batch", func(o *Options) { o.BatchBuildOnly = true }, "standalone scheduling"},
		{"no placement", func(o *Options) {}, "explicit placement plan"},
		{"no quiet callback", func(o *Options) {
			o.SealedPlacement, o.PipelineExact = &SealedPlacement{}, true
		}, "outer pre-quiet callback"},
		{"ordinary omission", func(o *Options) { o.Omit = map[string][]string{"p": {"TestA"}} },
			"selection or proof omissions"},
	} {
		t.Run(c.name, func(t *testing.T) {
			opts := Options{ExactMemorySlots: 1, Class: "cold", Executor: verifyexec.Direct{}}
			c.edit(&opts)
			if err := RunSealedExact(opts, ids); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("expected %q, got %v", c.want, err)
			}
		})
	}
}

func TestSealedExactRequiresUnambiguousBinaryDiscovery(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "tests/external")
	entries := []sealedLiveTest{{sealedFixtureLiveA, "TestLiveA"}, {sealedFixtureLiveB, "TestLiveB"}}
	dirs := map[string][]sealedLiveTest{dir: entries}
	pkg := goPackage{ImportPath: "tetra_language/compiler/tests/external", Dir: dir}
	if err := checkSealedLivePackages(dirs, []goPackage{pkg}); err != nil {
		t.Fatal(err)
	}
	for _, packages := range [][]goPackage{
		nil, {pkg, pkg}, {{ImportPath: tetraMemoryPackage, Dir: dir}},
	} {
		if err := checkSealedLivePackages(dirs, packages); err == nil {
			t.Errorf("accepted incorrect package discovery: %+v", packages)
		}
	}
	for _, listed := range [][]string{
		nil, {"TestLiveA"}, {"TestLiveA", "TestLiveB/child"}, {"TestLiveA", "TestLiveB", "TestLiveB"},
	} {
		if _, err := bindSealedLiveNames(listed, entries); err == nil {
			t.Errorf("accepted incorrect discovery: %v", listed)
		}
	}
	names, err := bindSealedLiveNames([]string{"TestLiveB", "TestLiveA", "TestLiveAExtra"}, entries)
	if err != nil || !slices.Equal(names, []string{"TestLiveA", "TestLiveB"}) {
		t.Fatalf("names=%v err=%v", names, err)
	}
}

type sealedUnexpectedExecutor struct{}

func (sealedUnexpectedExecutor) Run(_ context.Context,
	job verifyexec.Job,
) (verifyexec.Outcome, error) {
	if !slices.Contains(job.Argv, "-test.skip=^(TestLiveA)$") {
		return verifyexec.Outcome{}, fmt.Errorf("live-only test was not excluded from the command")
	}
	_, err := io.WriteString(job.Stdout, `{"Action":"run","Test":"TestLiveA/child"}
{"Action":"output","Test":"TestOrdinary","Output":"--- PASS: TestOrdinary (0.00s)\n"}
{"Action":"pass","Test":"TestOrdinary"}
`)
	return verifyexec.Outcome{}, err
}

func TestSealedExactRejectsUnexpectedLiveEventsFromAnotherShard(t *testing.T) {
	out := t.TempDir()
	if err := os.Mkdir(filepath.Join(out, "shards"), 0o700); err != nil {
		t.Fatal(err)
	}
	job := shard{Package: goPackage{ImportPath: "tetra_language/p", Dir: out},
		Names: []string{"TestOrdinary"}, External: []string{"TestLiveA"}}
	opts := Options{Timeout: time.Second, Stream: io.Discard, Executor: sealedUnexpectedExecutor{}}
	result := runShard(t.Context(), out, opts, job)
	if result.Err != nil || !slices.Equal(result.Failures,
		[]string{"live-only test unexpectedly ran in sealed shard: TestLiveA"}) ||
		len(result.Tests) != 1 || result.Tests[0].Name != "TestOrdinary" {
		t.Fatalf("live event should fail without creating a result: %+v", result)
	}
}
