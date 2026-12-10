package driver

import (
	"bytes"
	"debug/elf"
	"encoding/binary"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/compiler/opt/optlevel"
	"tetra_language/compiler/opt/pgo"
)

func TestBuildProfileRoundTrip(t *testing.T) {
	root := t.TempDir()
	const source = `module workload
import mathops

func weight(n: Int) -> Int:
    var result: Int = 0
    if n == 17:
        result = 1
    else:
        result = 2
    return result

func main() -> Int:
    var total: Int = 0
    var n: Int = 0
    while n < 128:
        total = total + weight(n) + mathops.step(n)
        n = n + 1
    return total % 113
`
	writeTestFiles(t, root, map[string]string{
		"workload.tetra": source,
		"mathops.tetra": `module mathops

pub func step(n: Int) -> Int:
    return (((n * 3 + 1) * 3 + 1) * 3 + 1) * 3 + 1
`,
	})
	entry := filepath.Join(root, "workload.tetra")
	counts := filepath.Join(root, "training.pgo")
	plain := BuildOptions{Optimization: optlevel.O2}
	gen := plain
	gen.PGOGenerate = counts
	guide := plain
	guide.PGOUse = counts
	build := func(name string, opt BuildOptions) string {
		t.Helper()
		path := filepath.Join(root, name)
		if _, err := BuildFileWithStatsOpt(entry, path, "linux-x64", opt); err != nil {
			t.Fatal(err)
		}
		return path
	}
	check := func(path string) {
		t.Helper()
		if out, code := runBinary(t, path); code != 94 || out != "" {
			t.Fatalf("%s: exit %d, output %q", filepath.Base(path), code, out)
		}
	}
	baseline := build("plain", plain)
	check(baseline)
	training := build("train", gen)
	if _, err := os.Lstat(counts); !os.IsNotExist(err) {
		t.Fatalf("build created or touched profile: %v", err)
	}
	check(training)
	raw, err := os.ReadFile(counts)
	if err != nil {
		t.Fatal(err)
	}
	mode, err := os.Stat(counts)
	if err != nil || mode.Mode().Perm()&0o077 != 0 {
		t.Fatalf("profile should only be accessible to its owner: %v, %v", mode, err)
	}
	if len(raw) < pgo.HeaderBytes || (len(raw)-pgo.HeaderBytes)%8 != 0 {
		t.Fatalf("invalid profile size: %d", len(raw))
	}
	seen := map[uint64]bool{}
	for i := pgo.HeaderBytes; i < len(raw); i += 8 {
		seen[binary.LittleEndian.Uint64(raw[i:i+8])] = true
	}
	if !seen[1] || !seen[127] || !seen[128] {
		t.Fatalf("profile missed function entries or differently weighted edges: %v", seen)
	}
	if out, code := runBinary(t, training); code != 125 || !strings.Contains(out, "PGO profile") {
		t.Fatalf("training executable did not refuse an existing profile: exit %d, %q", code, out)
	}
	after, err := os.ReadFile(counts)
	if err != nil || !bytes.Equal(raw, after) {
		t.Fatalf("profile changed across refused run: %v", err)
	}
	optimized := build("guided", guide)
	check(optimized)
	image, err := os.ReadFile(optimized)
	if err != nil || bytes.Contains(image, raw[:pgo.HeaderBytes]) {
		t.Fatalf("optimized artifact retained its instrumentation table: %v", err)
	}
	baselineCode := profileELFText(t, baseline)
	// mathops.step is first in the profile's sorted table. Keep the measured
	// branch counts but remove this function's heat to isolate hot inlining.
	if binary.LittleEndian.Uint64(raw[pgo.HeaderBytes:]) != 128 {
		t.Fatal("profile did not count every cross-module call")
	}
	withoutHotCallee := bytes.Clone(raw)
	binary.LittleEndian.PutUint64(withoutHotCallee[pgo.HeaderBytes:], 0)
	cold := guide
	cold.PGOUse = filepath.Join(root, "cold-callee.pgo")
	if err := os.WriteFile(cold.PGOUse, withoutHotCallee, 0o600); err != nil {
		t.Fatal(err)
	}
	coldCallee := build("guided-cold-callee", cold)
	check(coldCallee)
	coldCode := profileELFText(t, coldCallee)
	if bytes.Equal(coldCode, profileELFText(t, optimized)) {
		t.Fatal("callee heat did not change cross-module inlining")
	}
	if bytes.Equal(baselineCode, coldCode) {
		t.Fatal("measured branch counts did not change code layout")
	}
	if !bytes.Equal(baselineCode, profileELFText(t, build("plain-again", plain))) {
		t.Fatal("profile-guided code leaked into the normal object cache")
	}
	writeTestFiles(t, root, map[string]string{
		"workload.tetra": strings.Replace(source, "total % 113", "total % 111", 1),
	})
	staleOutput := filepath.Join(root, "stale")
	_, err = BuildFileWithStatsOpt(entry, staleOutput, "linux-x64", guide)
	if err == nil || !strings.Contains(err.Error(), "profile does not match") {
		t.Fatalf("stale profile accepted: %v", err)
	}
	if _, err := os.Stat(staleOutput); !os.IsNotExist(err) {
		t.Fatalf("stale profile published an executable: %v", err)
	}
}

func profileELFText(t *testing.T, path string) []byte {
	t.Helper()
	image, err := elf.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer image.Close()
	for _, segment := range image.Progs {
		if segment.Type != elf.PT_LOAD || segment.Flags&elf.PF_X == 0 {
			continue
		}
		code, err := io.ReadAll(segment.Open())
		if err != nil {
			t.Fatal(err)
		}
		return code
	}
	t.Fatal("Linux executable has no executable load segment")
	return nil
}
