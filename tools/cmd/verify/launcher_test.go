//go:build linux

package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestVerifyLauncherHashesBatchesWithoutChangingFingerprint(t *testing.T) {
	root := t.TempDir()
	source, err := os.ReadFile("../../../scripts/ci/verify")
	if err != nil {
		t.Fatal(err)
	}
	start := bytes.Index(source, []byte("hash_source_paths() {"))
	end := bytes.Index(source, []byte("\nfingerprint() {"))
	if start < 0 || end < start {
		t.Fatal("fingerprint helper is missing")
	}
	var input bytes.Buffer
	for i := 0; i < 260; i++ {
		name := fmt.Sprintf("file %d\nx", i)
		if i != 0 && i != 200 {
			if err := os.WriteFile(filepath.Join(root, name), []byte(name), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		input.WriteString(name + "\x00")
	}
	hash := func(script string) []byte {
		t.Helper()
		cmd := exec.Command("bash", "-eu", "-c", script)
		cmd.Dir, cmd.Stdin = root, bytes.NewReader(input.Bytes())
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("hash failed: %v: %s", err, out)
		}
		return out
	}
	want := hash(`while IFS= read -r -d '' p; do
  if [[ -f "$p" ]]; then sha256sum -- "$p"; else printf 'missing:%s\n' "$p"; fi
done`)
	if !bytes.Equal(want, hash(string(source[start:end])+"\nhash_source_paths")) {
		t.Fatal("batched hash changed bytes, file names, order, or a missing-file marker")
	}
}

func TestVerifyLauncherRejectsStaleBinaryAfterFailedBuild(t *testing.T) {
	launcher, err := os.ReadFile("../../../scripts/ci/verify")
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	write := func(rel string, data []byte, mode os.FileMode) {
		t.Helper()
		path := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, mode); err != nil {
			t.Fatal(err)
		}
	}
	write("scripts/ci/verify", launcher, 0o755)
	write("bin/git", []byte("#!/bin/bash\nprintf 'tools/cmd/verify/source.go\\0'\n"), 0o755)
	write("bin/go", []byte(`#!/bin/bash
set -eu
if [[ $(cat tools/cmd/verify/source.go) != good ]]; then
  echo 'fixture build failed' >&2
  exit 1
fi
while [[ $1 != -o ]]; do shift; done
cat >"$2" <<'EOF'
#!/bin/bash
printf 'fixture verifier: %s\n' "$*"
EOF
chmod +x "$2"
`), 0o755)
	write("tools/cmd/verify/source.go", []byte("good\n"), 0o644)
	run := func(args ...string) (string, int) {
		t.Helper()
		cmd := exec.Command(filepath.Join(root, "scripts/ci/verify"), args...)
		cmd.Dir = root
		cmd.Env = append(os.Environ(), "PATH="+filepath.Join(root, "bin")+":"+os.Getenv("PATH"))
		out, err := cmd.CombinedOutput()
		if cmd.ProcessState == nil {
			t.Fatalf("start fixture launcher: %v", err)
		}
		return string(out), cmd.ProcessState.ExitCode()
	}
	if out, code := run("run"); code != 0 || out != "fixture verifier: run\n" {
		t.Fatalf("initial launch: exit %d, output %q", code, out)
	}
	write("tools/cmd/verify/source.go", []byte("broken\n"), 0o644)
	if out, code := run("run"); code != 2 || !strings.Contains(out, "fixture build failed") ||
		strings.Contains(out, "fixture verifier:") {
		t.Fatalf("launch after a failed build: exit %d, output %q", code, out)
	}
	if out, code := run("show", "receipt"); code != 0 || !strings.Contains(out, "last-good binary") ||
		!strings.Contains(out, "fixture verifier: show receipt") ||
		strings.Contains(out, "fixture build failed") {
		t.Fatalf("show with stale verifier: exit %d, output %q", code, out)
	}
}
