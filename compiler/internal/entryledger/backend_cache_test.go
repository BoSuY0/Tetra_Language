package entryledger_test

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	compiler "tetra_language/compiler"
	"tetra_language/internal/compilergate"
)

func TestBackendEditCannotReuseCachedObject(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native Linux x64 build")
	}
	repo, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	backend := filepath.Join(repo, "compiler/internal/backend/x64/emitter.go")
	raw, err := os.ReadFile(backend)
	if err != nil {
		t.Fatal(err)
	}
	marker := "func (e *Emitter) Ret() {\n"
	if strings.Count(string(raw), marker) != 1 {
		t.Fatal("backend mutation point is missing or ambiguous")
	}
	changed := strings.Replace(string(raw), marker, marker+"\te.Buf = append(e.Buf, 0x90)\n", 1)
	changedPath := filepath.Join(dir, "emitter.go")
	if err := os.WriteFile(changedPath, []byte(changed), 0o600); err != nil {
		t.Fatal(err)
	}
	overlay, err := json.Marshal(map[string]any{"Replace": map[string]string{backend: changedPath}})
	if err != nil {
		t.Fatal(err)
	}
	overlayPath := filepath.Join(dir, "overlay.json")
	if err := os.WriteFile(overlayPath, overlay, 0o600); err != nil {
		t.Fatal(err)
	}
	binaries := []string{filepath.Join(dir, "compiler-before"), filepath.Join(dir, "compiler-after")}
	tag, err := compilergate.ChildBuildTag()
	if err != nil {
		t.Fatal(err)
	}
	for index, binary := range binaries {
		args := []string{"build", "-buildvcs=false", "-o", binary}
		if tag != "" {
			args = append(args, "-tags="+tag)
		}
		if index == 1 {
			args = append(args, "-overlay="+overlayPath)
		}
		args = append(args, "./compiler/internal/entryledger/testdata/cacheprobe")
		cmd := exec.Command("go", args...)
		cmd.Dir = repo
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("build compiler %d: %v\n%s", index, err, output)
		}
	}
	root := filepath.Join(dir, "project")
	if err := os.MkdirAll(filepath.Join(root, "app"), 0o700); err != nil {
		t.Fatal(err)
	}
	input := filepath.Join(root, "app/main.t4")
	source := []byte("module app.main\nfun main(): i32 { return 0 }\n")
	if err := os.WriteFile(input, source, 0o600); err != nil {
		t.Fatal(err)
	}
	var outputs [][]byte
	for _, test := range []struct {
		binary int
		hit    bool
	}{
		{0, false}, {0, true}, {1, false}, {1, true},
	} {
		output := filepath.Join(dir, "program")
		cmd := exec.Command(binaries[test.binary], input, output)
		cmd.Env = append(os.Environ(), "TETRA_TEST_ENTRY_LEDGER=")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("compiler %d: %v\n%s", test.binary, err, out)
		}
		var stats compiler.BuildStats
		if err := json.Unmarshal(out, &stats); err != nil {
			t.Fatalf("decode compiler stats %q: %v", out, err)
		}
		if got := len(stats.CacheHits) > 0; got != test.hit {
			t.Fatalf("compiler %d cache hit = %v, want %v: %+v", test.binary, got, test.hit, stats)
		}
		executable, err := os.ReadFile(output)
		if err != nil {
			t.Fatal(err)
		}
		outputs = append(outputs, executable)
	}
	if bytes.Equal(outputs[0], outputs[2]) {
		t.Fatal("backend edit did not change the executable")
	}
}
