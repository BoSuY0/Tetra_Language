package goshard

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestDevelopmentResultCache(t *testing.T) {
	t.Setenv("GOWORK", "off")
	t.Setenv("GOFLAGS", "-buildvcs=false")
	t.Setenv("CGO_ENABLED", "0")
	t.Setenv("SHARD_TEST_ENV", "first")
	// Hosted runners export colon-separated lists rooted under /root.
	t.Setenv("PSModulePath", "/root/.local/share/powershell/Modules:/usr/local/share/powershell")
	root := t.TempDir()
	git := exec.Command("git", "init", "--quiet", root)
	if raw, err := git.CombinedOutput(); err != nil {
		t.Fatalf("init fixture Git checkout: %v\n%s", err, raw)
	}
	fixtureFile(t, root, "go.mod", "module example.test/receipt\n\ngo 1.25.0\n")
	fixtureFile(t, root, "shards.json", `{"schema":"tetra.test.go-shard.config.v1",
  "packages":{"example.test/receipt":{"shards":2,"rss_mib":128}}}`)
	fixtureFile(t, root, "testdata/input", "good")
	marker := filepath.Join(t.TempDir(), "calls")
	fixtureFile(t, root, "receipt_test.go", `package receipt
import ("os"; "testing")
func TestInput(t *testing.T) {
  f, err := os.OpenFile(`+strconv.Quote(marker)+`, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
  if err != nil { t.Fatal(err) }
  _, err = f.WriteString("run\n")
  if err != nil { t.Fatal(err) }
  if err := f.Close(); err != nil { t.Fatal(err) }
  b, err := os.ReadFile("testdata/input")
  if err != nil || string(b) != "good" { t.Fatalf("input %q: %v", b, err) }
  if os.Getenv("SHARD_TEST_ENV") == "fail" { t.Fatal("configured failure") }
}
func TestSecond(t *testing.T) {}
`)
	cache := filepath.Join(t.TempDir(), "private-cache")
	opts := Options{
		Root: root, Config: "shards.json", ResultCache: cache, Patterns: []string{"."},
		MaxHeavy: 2, Timeout: time.Minute, Stream: io.Discard, Development: true,
		memoryState: fixtureMemory,
	}
	run := func(warm, cached, wantError bool, calls int) {
		t.Helper()
		opts.CacheResults, opts.Out = warm, t.TempDir()
		if err := Run(opts); (err != nil) != wantError {
			t.Fatalf("cached mode %t: run error %v, want error %t", warm, err, wantError)
		}
		var result runResults
		if err := readJSON(filepath.Join(opts.Out, "results.json"), &result); err != nil {
			t.Fatal(err)
		}
		if result.Cached != cached || len(result.Packages) != 1 ||
			len(result.Packages[0].Tests) != 2 {
			t.Fatalf("cached=%t (want %t), packages=%+v", result.Cached, cached, result.Packages)
		}
		if cached && (len(result.Shards) != 0 || result.Packages[0].Seconds != 0) {
			t.Fatal("cached results claimed fresh measurements")
		}
		if raw, err := os.ReadFile(marker); err != nil || strings.Count(string(raw), "run\n") != calls {
			t.Fatalf("executions %q: %v (want %d)", raw, err, calls)
		}
	}
	run(false, false, false, 1)
	run(true, true, false, 1)
	run(false, false, false, 2) // A saved pass does not bypass a fresh run.

	input := filepath.Join(root, "testdata/input")
	info, err := os.Stat(input)
	if err != nil {
		t.Fatal(err)
	}
	fixtureFile(t, root, "testdata/input", "bad!")
	if err := os.Chtimes(input, info.ModTime(), info.ModTime()); err != nil {
		t.Fatal(err)
	}
	run(true, false, true, 3)
	if _, err := os.Stat(filepath.Join(cache, "result.json")); !os.IsNotExist(err) {
		t.Fatalf("failed run left a result record: %v", err)
	}
	fixtureFile(t, root, "testdata/input", "good")
	run(true, false, false, 4)

	t.Setenv("SHARD_TEST_ENV", "fail")
	run(true, false, true, 5)
	run(true, false, true, 6) // Failures cannot be reused.
}
