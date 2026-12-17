package repohealth

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestPathHelpers(t *testing.T) {
	if got := SplitCSV(" compiler, ,tools,, docs "); !reflect.DeepEqual(
		got,
		[]string{"compiler", "tools", "docs"},
	) {
		t.Fatalf("SplitCSV() = %#v", got)
	}
	extensions := ExtensionSet([]string{"go", ".MD", ""})
	if !extensions[".go"] || !extensions[".md"] || len(extensions) != 2 {
		t.Fatalf("ExtensionSet() = %#v", extensions)
	}
	if got := NormalizePaths([]string{"./docs/../docs/spec/", "compiler"}); !reflect.DeepEqual(
		got,
		[]string{"compiler", "docs/spec"},
	) {
		t.Fatalf("NormalizePaths() = %#v", got)
	}
	if !HasPathPrefix("docs/generated/file.json", []string{"docs/generated"}) {
		t.Fatal("expected nested path to match prefix")
	}
	if HasPathPrefix("docs/generatedness/file.json", []string{"docs/generated"}) {
		t.Fatal("unexpected partial segment match")
	}
}

func TestBuildTagHelpers(t *testing.T) {
	got := BuildExprTags("linux && (amd64 || guestviewer) && !race")
	want := []string{"linux", "amd64", "guestviewer", "race"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("BuildExprTags() = %#v, want %#v", got, want)
	}
	if BuildExprHasCustomTag("linux && amd64") {
		t.Fatal("standard platform tags should not be custom")
	}
	if !BuildExprHasCustomTag("linux && guestviewer") {
		t.Fatal("custom opt-in tag should be detected")
	}

	dir := t.TempDir()
	path := filepath.Join(dir, "guest.go")
	writeRepohealthTestFileWithContent(
		t,
		path,
		"//go:build linux && guestviewer\n\npackage main\n",
	)
	if !HasOptInBuildTag(path) {
		t.Fatal("expected custom build tag to be detected")
	}
}

func TestDiscoverFilesSkipsConfiguredDirsAndPaths(t *testing.T) {
	dir := t.TempDir()
	writeRepohealthTestFile(t, dir, "docs/guide.md")
	writeRepohealthTestFile(t, dir, "docs/generated/report.md")
	writeRepohealthTestFile(t, dir, "docs/assets/logo.txt")
	writeRepohealthTestFile(t, dir, "docs/note.txt")

	files, err := DiscoverFiles(dir, DiscoverConfig{
		Roots:        []string{"docs"},
		ExcludeDirs:  StringSet([]string{"generated"}),
		ExcludePaths: NormalizePaths([]string{"docs/assets"}),
		IncludeFile: func(absPath, relPath string) (bool, error) {
			return filepath.Ext(relPath) == ".md", nil
		},
	})
	if err != nil {
		t.Fatalf("DiscoverFiles: %v", err)
	}

	var got []string
	for _, file := range files {
		got = append(got, file.RelPath)
	}
	want := []string{"docs/guide.md"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("files = %#v, want %#v", got, want)
	}
}

func TestDiscoverFilesSkipsDirectoryLinksButKeepsFileLinks(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "source"), []byte("ok"), 0600); err != nil {
		t.Fatal(err)
	}
	for name, target := range map[string]string{"loop": ".", "alias": "source"} {
		if err := os.Symlink(target, filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
	files, err := DiscoverFiles(dir, DiscoverConfig{Roots: []string{"."}})
	if err != nil || len(files) != 2 || files[0].RelPath != "alias" || files[1].RelPath != "source" {
		t.Fatalf("files = %v, err = %v", files, err)
	}
}

func TestDiscoverFilesReportsMissingRoot(t *testing.T) {
	_, err := DiscoverFiles(t.TempDir(), DiscoverConfig{Roots: []string{"missing"}})
	if err == nil {
		t.Fatal("expected missing root error")
	}
}

func TestClassifyPathCoversRepositorySourceFormats(t *testing.T) {
	tests := []struct {
		path string
		want FileClass
	}{
		{"compiler/driver/compiler_facade.go", ClassProduction},
		{"compiler/runtime/actorbroker/native/entry.S", ClassProduction},
		{"cli/internal/cmd/scaffold/templates/app/main.t4.tmpl", ClassProduction},
		{"cli/internal/cmd/smoke.list", ClassWorkflowOrConfig},
		{"examples/drivers/tetra-linux-drv/module/Kbuild", ClassWorkflowOrConfig},
		{"compiler/driver/compiler_suite_test.go", ClassTest},
		{"examples/cli/projects/hello_t4/src/main.t4", ClassProduction},
		{"examples/cli/projects/hello_t4/Tetra.capsule", ClassProduction},
		{"examples/cli/toon/release-summary.toon", ClassProduction},
		{"examples/cli/projects/tetra_control_center/tests/test_backend.py", ClassTest},
		{"examples/cli/projects/tetra_control_center/web/styles.css", ClassProduction},
		{"benchmarks/generic_collections/hash_table.rs", ClassProduction},
		{"benchmarks/techempower/tetra/setup-postgres.sql", ClassScript},
		{"compiler/driver/buildnative/native/surface_host.c", ClassProduction},
		{"tools/native-bootstrap/patches/rust/bootstrap.patch", ClassScript},
		{"go.work.sum", ClassWorkflowOrConfig},
		{".github/workflows/ci.yml", ClassWorkflowOrConfig},
		{".git", ClassWorkflowOrConfig},
		{".gitignore", ClassWorkflowOrConfig},
	}
	for _, tt := range tests {
		got := ClassifyPath(tt.path)
		if got.Class != tt.want {
			t.Fatalf("ClassifyPath(%q) = %q, want %q", tt.path, got.Class, tt.want)
		}
		if !got.Maintained {
			t.Fatalf("ClassifyPath(%q) should be maintained", tt.path)
		}
	}
}

func TestClassifyPathCoversNonBlockingClasses(t *testing.T) {
	tests := []struct {
		path string
		want FileClass
	}{
		{"dumps/tetra-dump.txt", ClassDump},
		{"tetra-compiler/runtime/toolchain.index", ClassGenerated},
		{"packages/tetra-surface/objects/host.o", ClassGenerated},
		{"testdata/selfhost/program.t4src", ClassFixture},
		{"unrecognized.unknown", ClassUnknown},
		{"reports/repo-health/current.json", ClassEvidence},
		{".tmp/reports/full/summary.md", ClassEvidence},
		{"docs/generated/v1_0/web-ui-smoke.json", ClassGenerated},
		{"compiler/frontend/syntax/testdata/parser/positive/core/function.tetra", ClassFixture},
		{"docs/project/archive/old.md", ClassArchive},
		{"vendor/example/module.go", ClassVendorOrExternal},
		{"tools/roadmapexec/capsule/bin/git", ClassVendorOrExternal},
		{"assets/surface/fonts/NotoSans-Regular.ttf", ClassVendorOrExternal},
		{"compiler/runtime/surface_v2/licenses/STB-LICENSE", ClassVendorOrExternal},
		{"examples/cli/projects/control/build/app.wasm", ClassGenerated},
		{"examples/cli/projects/control/tests/__pycache__/test.cpython-314.pyc", ClassGenerated},
		{"coverage.out", ClassEvidence},
		{"tetra", ClassGenerated},
	}
	for _, tt := range tests {
		got := ClassifyPath(tt.path)
		if got.Class != tt.want {
			t.Fatalf("ClassifyPath(%q) = %q, want %q", tt.path, got.Class, tt.want)
		}
		if got.Maintained {
			t.Fatalf("ClassifyPath(%q) should not be maintained", tt.path)
		}
	}
}

func TestMeasureTextFileCountsLineMetrics(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sample.md")
	content := "short\n\n" +
		"this line is deliberately longer than ten characters\n" +
		"ignored line-length: ignore\n"
	writeRepohealthTestFileWithContent(t, path, content)

	got, err := MeasureTextFile(path, 10)
	if err != nil {
		t.Fatal(err)
	}
	if got.PhysicalLines != 4 {
		t.Fatalf("PhysicalLines = %d, want 4", got.PhysicalLines)
	}
	if got.NonBlankLines != 3 {
		t.Fatalf("NonBlankLines = %d, want 3", got.NonBlankLines)
	}
	if got.OverLimitLines != 2 {
		t.Fatalf("OverLimitLines = %d, want 2", got.OverLimitLines)
	}
	if got.ManualIgnores != 1 {
		t.Fatalf("ManualIgnores = %d, want 1", got.ManualIgnores)
	}
}

func TestGoFunctionsReportsSpansAndTests(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "example_test.go")
	writeRepohealthTestFileWithContent(
		t,
		path,
		"package example\n\nfunc TestThing(t *testing.T) {\n\tif false {\n\t}\n}\n",
	)

	got, err := GoFunctions(path, "example_test.go")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("functions = %d, want 1", len(got))
	}
	if got[0].Name != "TestThing" || !got[0].IsTest || got[0].Span != 4 {
		t.Fatalf("unexpected function metric: %#v", got[0])
	}
}

func TestParseChangedLines(t *testing.T) {
	diff := strings.Join([]string{
		"diff --git a/docs/a.md b/docs/a.md",
		"--- a/docs/a.md",
		"+++ b/docs/a.md",
		"@@ -1 +1,2 @@",
		"-old",
		"+new",
		"+second",
		"diff --git a/docs/deleted.md b/docs/deleted.md",
		"--- a/docs/deleted.md",
		"+++ /dev/null",
		"@@ -1 +0,0 @@",
		"-gone",
	}, "\n")

	got, err := ParseChangedLines(diff)
	if err != nil {
		t.Fatal(err)
	}
	want := []ChangedLine{
		{Path: "docs/a.md", Line: 1},
		{Path: "docs/a.md", Line: 2},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ParseChangedLines() = %#v, want %#v", got, want)
	}
}

func TestIsTextLikePath(t *testing.T) {
	if !IsTextLikePath("examples/cli/projects/hello_t4/Tetra.capsule") {
		t.Fatal("expected capsule file to be text-like")
	}
	if !IsTextLikePath(".gitignore") {
		t.Fatal("expected .gitignore to be text-like")
	}
	if IsTextLikePath("docs/assets/logo.png") {
		t.Fatal("expected png to be non-text-like")
	}
}

func writeRepohealthTestFile(t *testing.T, root, rel string) {
	t.Helper()
	writeRepohealthTestFileWithContent(t, filepath.Join(root, rel), "x\n")
}

func writeRepohealthTestFileWithContent(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}
