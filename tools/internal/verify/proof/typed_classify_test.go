package proof

import (
	"encoding/json"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"tetra_language/tools/internal/verify/selector"
)

func TestReflectionIdentifiesBuildResults(t *testing.T) {
	pkg := types.NewPackage("tetra_language/compiler/internal/buildapi", "buildapi")
	stats := types.NewNamed(types.NewTypeName(token.NoPos, pkg, "BuildStats", nil),
		types.NewStruct(nil, nil), nil)
	interfaceType := types.NewInterfaceType(nil, nil).Complete()
	for _, tc := range []struct {
		name         string
		typ          types.Type
		reads, known bool
	}{
		{"ordinary value", types.Typ[types.String], false, true},
		{"build result", stats, true, true},
		{"pointer to build result", types.NewPointer(stats), true, true},
		{"interface", interfaceType, false, false},
		{"slice of build results", types.NewSlice(stats), true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			reads, known := reflectionType(tc.typ, map[types.Type]bool{})
			if reads != tc.reads || known != tc.known {
				t.Fatalf("reads=%t known=%t", reads, known)
			}
		})
	}
}

func TestTypedMethodSignatureIgnoresParameterNames(t *testing.T) {
	signature := func(name string, typ types.Type) *types.Signature {
		parameter := types.NewVar(token.NoPos, nil, name, typ)
		return types.NewSignatureType(nil, nil, nil, types.NewTuple(parameter), nil, false)
	}
	a := signature("", types.Typ[types.Int])
	b := signature("value", types.Typ[types.Int])
	c := signature("value", types.Typ[types.String])
	if methodSignature(a) != methodSignature(b) || methodSignature(a) == methodSignature(c) {
		t.Fatal("method identity must ignore parameter names but retain their types")
	}
}

func TestTypedProcessClassification(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "compiler", "tests", "example")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	source := `package example
type result struct { CacheHits int }
func (r result) read() int { return r.CacheHits }
type reader interface { read() int }
func consume(func()) {}
func flag() { var r result; _ = r.CacheHits }
func TestPlain() { _ = []byte("ok") }
func TestRead() { var r result; _ = r.CacheHits }
func TestMethod() { var r result; _ = r.read() }
func TestValue() { consume(flag) }
func TestDynamic(r reader) { _ = r.read() }
`
	if err := os.WriteFile(filepath.Join(dir, "example_test.go"), []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	name := "tetra_language/compiler/tests/example"
	meta, _ := json.Marshal(listedPackage{Dir: dir, ImportPath: name + " [" + name + ".test]",
		ForTest: name, Name: "example", GoFiles: []string{"example_test.go"}})
	scan, err := NewTypedProcessClassifier(root, meta)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name     string
		complete bool
		process  bool
	}{
		{"TestPlain", true, false},
		{"TestRead", true, true},
		{"TestMethod", true, true},
		{"TestValue", true, true},
		{"TestDynamic", true, true},
		{"TestMissing", false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := scan.Classify("./compiler/tests/example/" + tc.name)
			if got.Complete != tc.complete || got.ProcessBehavior != tc.process {
				t.Fatalf("classification = %+v", got)
			}
		})
	}
}

func TestTypedProcessClassificationReachedObserver(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "compiler", "tests", "memory")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	source := `package memory
func runIsolatedNativeRSSV1() {}
func runTieredSoakRSSV19() { runIsolatedNativeRSSV1() }
func helper() { runIsolatedNativeRSSV1() }
func TestResident() { helper() }
func TestLongRun() { helper(); runTieredSoakRSSV19() }
`
	if err := os.WriteFile(filepath.Join(dir, "memory_test.go"), []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	name := "tetra_language/compiler/tests/memory"
	meta, _ := json.Marshal(listedPackage{Dir: dir, ImportPath: name + " [" + name + ".test]",
		ForTest: name, Name: "memory", GoFiles: []string{"memory_test.go"}})
	scan, err := NewTypedProcessClassifier(root, meta)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ name, class string }{
		{"TestResident", "rss"}, {"TestLongRun", "soak"},
	} {
		got := scan.Classify("./compiler/tests/memory/" + tc.name)
		if !got.Complete || got.Class != tc.class {
			t.Fatalf("%s: classification = %+v", tc.name, got)
		}
	}
}

func TestTypedProcessClassificationRealPackages(t *testing.T) {
	root, listDir := os.Getenv("TETRA_PROCESS_SCAN_ROOT"), os.Getenv("TETRA_PROCESS_LIST_DIR")
	if root == "" || listDir == "" {
		t.Skip("set TETRA_PROCESS_SCAN_ROOT and TETRA_PROCESS_LIST_DIR to measure real packages")
	}
	all, err := selector.Index(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ pkg, listing string }{
		{"./compiler/tests/memory", "memory.json"},
		{"./compiler/tests/semantics", "semantics.json"},
		{"./cli/cmd/tetra", "cli.json"},
		{"./compiler", "compiler.json"},
	} {
		t.Run(tc.listing, func(t *testing.T) {
			raw, err := os.ReadFile(filepath.Join(listDir, tc.listing))
			if err != nil {
				t.Fatal(err)
			}
			scan, err := NewTypedProcessClassifier(root, raw)
			if err != nil {
				t.Fatal(err)
			}
			var total, known, flagged, unknown int
			reasons := map[string]int{}
			for _, test := range all {
				if test.Package != tc.pkg {
					continue
				}
				total++
				got := scan.Classify(test.ID())
				if !got.Complete {
					unknown++
					reasons[got.Reason]++
					continue
				}
				known++
				if got.ProcessBehavior {
					flagged++
				}
			}
			if total == 0 {
				t.Fatal("no tests found")
			}
			t.Logf("%s total=%d classified=%d process=%d unknown=%d old-process=%d", tc.pkg,
				total, known, flagged, unknown, total)
			var names []string
			for reason := range reasons {
				names = append(names, reason)
			}
			sort.Strings(names)
			for _, reason := range names {
				t.Logf("unknown: %d %s", reasons[reason], reason)
			}
		})
	}
}

func TestTypedProcessClassificationRealPackage(t *testing.T) {
	root, listing := os.Getenv("TETRA_PROCESS_SCAN_ROOT"), os.Getenv("TETRA_PROCESS_EXPORT")
	if root == "" || listing == "" {
		t.Skip("set TETRA_PROCESS_SCAN_ROOT and TETRA_PROCESS_EXPORT to measure a real listing")
	}
	raw, err := os.ReadFile(listing)
	if err != nil {
		t.Fatal(err)
	}
	scan, err := NewTypedProcessClassifier(root, raw)
	if err != nil {
		t.Fatal(err)
	}
	id := "./compiler/internal/entryledger/TestProcessBehaviorInventoryIncludesCacheReaders"
	got := scan.Classify(id)
	t.Logf("classification = %+v", got)
	if !got.Complete || got.Class != "ordinary" || got.ProcessBehavior {
		t.Fatalf("classification = %+v", got)
	}
}

func TestTypedProcessHeavySample(t *testing.T) {
	root, listDir, sample := os.Getenv("TETRA_PROCESS_SCAN_ROOT"), os.Getenv("TETRA_PROCESS_LIST_DIR"),
		os.Getenv("TETRA_PROCESS_HEAVY_SAMPLE")
	if root == "" || listDir == "" || sample == "" {
		t.Skip("set the process scan paths to classify the measured heavy sample")
	}
	raw, err := os.ReadFile(sample)
	if err != nil {
		t.Fatal(err)
	}
	var input struct {
		Rows []struct {
			Package, Test   string
			MapComplete     bool
			UntracedSeconds float64
		}
	}
	if err := json.Unmarshal(raw, &input); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{"./compiler/tests/memory": "memory.json",
		"./compiler/tests/semantics": "semantics.json", "./cli/cmd/tetra": "cli.json",
		"./compiler": "compiler.json"}
	scans := map[string]*TypedProcessClassifier{}
	for pkg, file := range files {
		raw, err := os.ReadFile(filepath.Join(listDir, file))
		if err != nil {
			t.Fatal(err)
		}
		scans[pkg], err = NewTypedProcessClassifier(root, raw)
		if err != nil {
			t.Fatal(err)
		}
	}
	counts := map[string]int{}
	for _, row := range input.Rows {
		if strings.Contains(row.Test, "/") {
			counts["subtest-only evidence"]++
			continue
		}
		if !row.MapComplete {
			counts["incomplete map"]++
			continue
		}
		scan := scans[row.Package]
		if scan == nil {
			counts["unknown package"]++
			continue
		}
		got := scan.Classify(row.Package + "/" + row.Test)
		if !got.Complete {
			counts["unknown: "+got.Reason]++
			t.Logf("unknown: %s/%s fresh=%.3fs: %s", row.Package, row.Test,
				row.UntracedSeconds, got.Reason)
		} else if got.ProcessBehavior {
			counts["process behavior"]++
		} else if got.Class == "always" {
			counts["always-run"]++
		} else {
			counts["eligible before cost and replay"]++
			t.Logf("eligible: %s/%s class=%s fresh=%.3fs", row.Package, row.Test,
				got.Class, row.UntracedSeconds)
		}
	}
	t.Logf("sample exclusions: %v", counts)
}
