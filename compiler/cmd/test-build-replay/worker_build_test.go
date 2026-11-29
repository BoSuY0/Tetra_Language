package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestReplayWorkerRejectsUnisolatedGoDirectories(t *testing.T) {
	if runtime.Version() != "go1.26.5-X:nodwarf5" || runtime.GOOS != "linux" ||
		runtime.GOARCH != "amd64" {
		t.Skip("worker building requires the pinned Linux x86-64 runtime")
	}
	for _, test := range []struct {
		name  string
		value string
	}{
		{"GOCACHE", ""},
		{"GOCACHE", "/outside-the-workspace-cache"},
	} {
		t.Run(test.name+"="+test.value, func(t *testing.T) {
			t.Setenv(test.name, test.value)
			_, _, _, err := buildReplayWorker("/image", "/work")
			if err == nil || !strings.Contains(err.Error(), test.name) {
				t.Fatalf("builder accepted an unsafe %s: %v", test.name, err)
			}
		})
	}
}

func TestRunnerBuiltWorkerMustMatchItsBindings(t *testing.T) {
	root := t.TempDir()
	cache := filepath.Join(root, ".cache")
	if err := os.Mkdir(cache, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "go.work"), []byte("go 1.26.0\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	worker := filepath.Join(cache, "worker")
	if err := os.WriteFile(worker, []byte("worker"), 0o700); err != nil {
		t.Fatal(err)
	}
	old, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(root); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(old) })
	workerDigest, _ := digestFile(worker)
	builderDigest, err := digestFile(filepath.Join(runtime.GOROOT(), "bin", "go"))
	if err != nil {
		t.Fatal(err)
	}
	good := externalWorker{worker, workerDigest, builderDigest}
	for _, tc := range []struct {
		name   string
		change func(*externalWorker)
		ok     bool
	}{
		{"bound", func(*externalWorker) {}, true},
		{"missing worker digest", func(w *externalWorker) { w.digest = "" }, false},
		{"wrong worker digest", func(w *externalWorker) { w.digest = strings.Repeat("0", 64) }, false},
		{"wrong builder digest", func(w *externalWorker) { w.builder = strings.Repeat("0", 64) }, false},
		{"outside cache", func(w *externalWorker) { w.path = filepath.Join(root, "worker") }, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			value := good
			tc.change(&value)
			_, _, _, err := checkExternalWorker(value)
			if (err == nil) != tc.ok {
				t.Fatalf("error = %v, want success %t", err, tc.ok)
			}
		})
	}
}

func TestReplayWorkerOverridesAmbientGoOptions(t *testing.T) {
	got := workerBuildEnvironment([]string{"GOFLAGS=-overlay=untrusted.json", "PATH=/bin",
		"GOFLAGS=bad", "GOCACHEPROG=untrusted", "HOME=/home/user", "TMPDIR=/scratch"},
		map[string]string{"GOFLAGS": "-buildvcs=false", "GOPROXY": "off"})
	joined := strings.Join(got, "\n")
	if strings.Contains(joined, "untrusted") || strings.Contains(joined, "GOFLAGS=bad") ||
		!strings.Contains(joined, "GOFLAGS=-buildvcs=false") ||
		!strings.Contains(joined, "GOPROXY=off") || !strings.Contains(joined, "PATH=/bin") ||
		!strings.Contains(joined, "HOME=/home/user") || !strings.Contains(joined, "TMPDIR=/scratch") {
		t.Fatalf("unexpected build environment: %q", got)
	}
}
