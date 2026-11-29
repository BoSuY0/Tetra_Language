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

func TestTypedLauncherSourceDigest(t *testing.T) {
	original, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "compiler", "internal",
		"testkit", "native_rss_filter_launcher_v10c_linux_amd64.go"))
	if err != nil {
		t.Fatal(err)
	}
	start := bytes.Index(original, []byte("func nativeRSSFilterLauncherWithCallsV19("))
	if start < 0 {
		t.Fatal("launcher is missing")
	}
	function := strings.TrimSpace(string(original[start:]))
	root := t.TempDir()
	dir := filepath.Join(root, "compiler", "internal", "testkit")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	goMod := filepath.Join(root, "go.mod")
	if err := os.WriteFile(goMod, []byte("module tetra_language\n\ngo 1.26\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	source := func(body string) []byte {
		return []byte("package testkit\nimport (\"encoding/binary\"; \"os\"; \"path/filepath\"; " +
			"\"syscall\"; \"testing\")\nconst nativeRSSFilterUnavailableV10c = \"unavailable\"\n" + body +
			"\nfunc TestLauncher(t *testing.T) { " +
			"nativeRSSFilterLauncherWithCallsV19(t, \"x\", \"x\", nil) }\n")
	}
	path := filepath.Join(dir, "launcher.go")
	if err := os.WriteFile(path, source(function), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("go", "list", "-p=1", "-deps", "-export", "-json", ".")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOWORK=off")
	raw, err := cmd.Output()
	if err != nil {
		if exit, ok := err.(*exec.ExitError); ok {
			t.Fatalf("list fixture: %v: %s", err, exit.Stderr)
		}
		t.Fatal(err)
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
		if pkg.Dir == dir {
			pkg.ForTest = pkg.ImportPath
			pkg.ImportPath += " [fixture.test]"
		}
		if err := encoder.Encode(pkg); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		name, body string
		complete   bool
	}{
		{"original", function, true},
		{"edited", strings.Replace(function, "var environment []uint64",
			"var environment []uint64 // changed", 1), false},
		{"renamed", strings.ReplaceAll(function, "nativeRSSFilterLauncherWithProgramV7",
			"otherLauncher"), false},
		{"environment changed", strings.Replace(function, "[]byte(value)",
			"[]byte(value + \"changed\")", 1), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := os.WriteFile(path, source(tc.body), 0o600); err != nil {
				t.Fatal(err)
			}
			scan, err := NewTypedProcessClassifier(root, metadata.Bytes())
			if err != nil {
				t.Fatal(err)
			}
			got := scan.Classify("./compiler/internal/testkit/TestLauncher")
			if got.Complete != tc.complete || !tc.complete && !strings.Contains(got.Reason, "Environ") {
				t.Fatalf("classification = %+v", got)
			}
		})
	}
}
