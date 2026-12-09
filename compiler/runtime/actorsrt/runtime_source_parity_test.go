package actorsrt

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	selfhostrt "tetra_language/runtime/selfhost"
)

func TestEmbeddedActorRuntimeUsesCanonicalSources(t *testing.T) {
	root := repoRootFromActorsRTTest(t)
	mirrors, err := filepath.Glob(filepath.Join(root, "__rt", "actors_*.tetra"))
	if err != nil || len(mirrors) != 0 {
		t.Fatalf("old runtime source mirrors: %v (%v)", mirrors, err)
	}
	dir := filepath.Join(root, "runtime", "selfhost")
	for _, tc := range []struct{ target, name string }{
		{"linux-x32", "actors_sysv.tetra"}, {"macos-x64", "actors_sysv.tetra"},
		{"linux-x86", "actors_i386.tetra"}, {"windows-x64", "actors_win64.tetra"},
	} {
		t.Run(tc.target, func(t *testing.T) {
			want, err := os.ReadFile(filepath.Join(dir, tc.name))
			if err != nil {
				t.Fatalf("read canonical runtime source: %v", err)
			}
			got, _, err := selfhostrt.CompatibilityActors(tc.target)
			if err != nil || !bytes.Equal(got, want) {
				t.Fatalf("embedded runtime differs from %s: %v", tc.name, err)
			}
		})
	}
	shared, err := os.ReadFile(filepath.Join(dir, "actor_scheduler.tetra"))
	if err != nil {
		t.Fatal(err)
	}
	_, body, _ := bytes.Cut(shared, []byte("\n"))
	for _, target := range []string{"linux-x64", "macos-x64"} {
		source, _, err := selfhostrt.Scheduler(target)
		if err != nil || len(body) == 0 || bytes.Count(source, body) != 1 {
			t.Fatalf("%s must embed exactly one shared scheduler body: %v", target, err)
		}
	}
}

func TestActorRuntimePOCSourcesRemainHistoricalReferences(t *testing.T) {
	root := repoRootFromActorsRTTest(t)
	historical := []string{
		filepath.Join("runtime", "selfhost", "actors_poc_sysv.tetra"),
		filepath.Join("runtime", "selfhost", "actors_poc_win64.tetra"),
	}
	for _, rel := range historical {
		t.Run(rel, func(t *testing.T) {
			raw, err := os.ReadFile(filepath.Join(root, rel))
			if err != nil {
				t.Fatalf("read historical PoC runtime source: %v", err)
			}
			if !bytes.Contains(raw, []byte("actors_poc")) {
				t.Fatalf("%s does not look like a historical actors_poc module", rel)
			}
		})
	}

	productionSelectionFiles := []string{
		filepath.Join("compiler", "driver", "compiler_build_runtime.go"),
		filepath.Join("compiler", "runtime", "actorsrt", "actorsrt_core.go"),
		filepath.Join("runtime", "selfhost", "source.go"),
	}
	for _, rel := range productionSelectionFiles {
		t.Run(rel, func(t *testing.T) {
			raw, err := os.ReadFile(filepath.Join(root, rel))
			if err != nil {
				t.Fatalf("read production runtime selection file: %v", err)
			}
			if bytes.Contains(raw, []byte("actors_poc")) {
				t.Fatalf("%s promotes historical actors_poc runtime into production selection", rel)
			}
		})
	}
}

func repoRootFromActorsRTTest(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatalf("runtime.Caller failed")
	}
	dir := filepath.Dir(file)
	for {
		if _, err := os.Stat(filepath.Join(dir, "__rt")); err == nil {
			if _, err := os.Stat(filepath.Join(dir, "runtime", "selfhost")); err == nil {
				return dir
			}
		}
		if _, err := os.Stat(filepath.Join(dir, "AGENTS.md")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatalf("could not find repo root from %s", file)
		}
		if strings.TrimSpace(parent) == "" {
			t.Fatalf("invalid parent while walking from %s", file)
		}
		dir = parent
	}
}
