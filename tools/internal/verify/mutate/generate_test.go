package mutate

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCandidatesOnlyTouchChangedGoLines(t *testing.T) {
	root := t.TempDir()
	source := "package p\nfunc F(x int) int {\n" +
		"if x < 4 { x = x + 1 }\nreturn x\n}\n" +
		"func G(x int) int { return x - 2 }\n"
	if err := os.WriteFile(filepath.Join(root, "file.go"), []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	changes := []Change{{Path: "file.go", Lines: []int{3}}, {Path: "note.txt", Lines: []int{1}}}
	got, unsupported, err := Candidates(root, changes, 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(unsupported) != 1 || unsupported[0] != "note.txt" {
		t.Fatalf("unsupported = %v", unsupported)
	}
	want := map[string]bool{"condition negation": false, "operator swap": false,
		"constant change": false, "statement removal": false}
	boundary, arithmetic := false, false
	for _, mutant := range got {
		if mutant.Line != 3 || mutant.Function != "F" || strings.Contains(mutant.Before, "\n") {
			t.Fatalf("mutation escaped changed line: %+v", mutant)
		}
		want[mutant.Kind] = true
		boundary = boundary || mutant.Before == "<" && mutant.After == "<="
		arithmetic = arithmetic || mutant.Before == "+" && mutant.After == "-"
	}
	for kind, found := range want {
		if !found {
			t.Errorf("missing %s", kind)
		}
	}
	if !boundary || !arithmetic {
		t.Fatalf("missing boundary or arithmetic mutation: %+v", got)
	}
	limited, unsupported, err := Candidates(root, changes, 3)
	if err != nil || len(limited) != 3 || len(unsupported) != 1 {
		t.Fatalf("cap or unsupported = %d, %v, %v", len(limited), unsupported, err)
	}
}

func TestCandidatesRejectEscapingPaths(t *testing.T) {
	root := t.TempDir()
	if err := os.Symlink(t.TempDir(), filepath.Join(root, "link")); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"../file.go", "link/file.go", "/file.go"} {
		if _, _, err := Candidates(root, []Change{{Path: path, Lines: []int{1}}}, 3); err == nil {
			t.Errorf("accepted %s", path)
		}
	}
}

func TestCandidatesIncludePackageConstants(t *testing.T) {
	root := t.TempDir()
	source := "package p\nconst count = 3\nconst enabled = true\nconst label = \"ok\"\n"
	if err := os.WriteFile(filepath.Join(root, "const.go"), []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	got, _, err := Candidates(root, []Change{{Path: "const.go", Lines: []int{2, 3, 4}}}, 10)
	if err != nil || len(got) != 3 {
		t.Fatalf("package constants = %+v, %v", got, err)
	}
	want := []string{"4", "false", `"ok_"`}
	for i, mutant := range got {
		if mutant.Function != "<package>" || mutant.After != want[i] {
			t.Fatalf("constant %d = %+v", i, mutant)
		}
	}
}
