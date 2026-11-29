//go:build linux

package mutate

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"tetra_language/tools/internal/verify"
	verifyexec "tetra_language/tools/internal/verify/exec"
)

// This is a same-image proxy, not a measurement of the unwired verify CLI.
func TestWatchPrebuildTimingSample(t *testing.T) {
	if os.Getenv("TETRA_MUTATION_WATCH_SAMPLE") != "1" {
		t.Skip("set TETRA_MUTATION_WATCH_SAMPLE=1 for the timing sample")
	}
	var sources []Source
	var rootOptions Options
	var rootDir string
	for i := 0; i < 3; i++ {
		options, dir := fixture(t)
		if i == 0 {
			rootOptions, rootDir = options, dir
		}
		for _, value := range []string{"false", "true"} {
			if value == "true" {
				file, err := os.OpenFile(filepath.Join(options.Source.Root, "fixture/code.go"),
					os.O_APPEND|os.O_WRONLY, 0)
				if err != nil {
					t.Fatal(err)
				}
				_, err = fmt.Fprintf(file, "// edit %d\n", i+1)
				if closeErr := file.Close(); err != nil || closeErr != nil {
					t.Fatalf("append edit: %v %v", err, closeErr)
				}
			}
			cmd := exec.Command("btrfs", "property", "set", "-ts", options.Source.Root, "ro", value)
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("seal timing image: %v: %s", err, out)
			}
		}
		options.Source.Image.Digest = fmt.Sprintf("timing-edit-%d", i+1)
		sources = append(sources, options.Source)
	}
	live := filepath.Join(rootDir, "watch-timing-live")
	for _, name := range []string{".cache/work", ".cache/gocache", ".cache/gotmp"} {
		if err := os.MkdirAll(filepath.Join(live, name), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	env := replaceEnv(rootOptions.Env, "GOCACHE", filepath.Join(live, ".cache/gocache"))
	env = replaceEnv(env, "GOTMPDIR", filepath.Join(live, ".cache/gotmp"))
	ready, published, done := make(chan struct{}), make(chan Prepared, 1), make(chan error, 1)
	consumed := make(chan struct{})
	ctx, cancel := context.WithCancel(context.Background())
	var selected atomic.Int32
	test := Test{Package: "./fixture", Name: "TestChanged"}
	services := verify.Services{Executor: verifyexec.Direct{}}
	go func() {
		done <- Watch(ctx, WatchOptions{LiveRoot: live, WorkDir: filepath.Join(live, ".cache/work"),
			RunKey: "watch-timing", Tests: []Test{test}, Services: services, Env: env,
			Preempt: func() <-chan struct{} { return make(chan struct{}) },
			Acquire: func(context.Context) (WatchLease, error) {
				return WatchLease{Source: sources[selected.Load()], Release: func() error { return nil }}, nil
			}, Publish: func(ctx context.Context, p Prepared) error {
				published <- p
				select {
				case <-consumed:
					return nil
				case <-ctx.Done():
					return ctx.Err()
				}
			},
			Ready: func() { close(ready) }})
	}()
	defer func() {
		cancel()
		select {
		case err := <-done:
			if !errors.Is(err, context.Canceled) {
				t.Error(err)
			}
		case <-time.After(10 * time.Second):
			t.Error("watch did not stop")
		}
	}()
	select {
	case <-ready:
	case err := <-done:
		t.Fatalf("watch did not start: %v", err)
	case <-time.After(10 * time.Second):
		t.Fatal("watch did not become ready")
	}
	for i := range sources {
		selected.Store(int32(i))
		temp := filepath.Join(live, ".cache/next")
		if err := os.WriteFile(temp, []byte(fmt.Sprintf("// save %d\n", i+1)), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(temp, filepath.Join(live, "edit.go")); err != nil {
			t.Fatal(err)
		}
		var prepared Prepared
		select {
		case prepared = <-published:
		case err := <-done:
			t.Fatalf("watch stopped: %v", err)
		case <-time.After(60 * time.Second):
			t.Fatal("watch did not prepare a binary")
		}
		if prepared.Source.Root != sources[i].Root {
			t.Fatal("prepared image does not match the edit")
		}
		testOptions := Options{Services: services, Env: env, RunKey: "watch-baseline"}
		start := time.Now()
		status, detail, err := runTest(ctx, testOptions, sources[i].Root, test)
		plain := time.Since(start)
		if err != nil || status != "passed" {
			t.Fatalf("plain test: %s %s %v", status, detail, err)
		}
		var output bytes.Buffer
		start = time.Now()
		out, err := services.Executor.Run(ctx, verifyexec.Job{Class: "interactive",
			Argv: []string{prepared.Binaries[test.Package].Path, "-test.run=^TestChanged$", "-test.count=1"},
			Dir:  filepath.Join(sources[i].Root, "fixture"), Env: env, CompilerWeight: 1,
			Stdout: &output, Stderr: &output})
		prebuilt := time.Since(start)
		if err != nil || out.ExitCode != 0 || !bytes.Contains(output.Bytes(), []byte("PASS")) {
			t.Fatalf("prepared test: %v %+v %s", err, out, output.String())
		}
		t.Logf("edit %d: go test=%s, prepared binary=%s, difference=%s",
			i+1, plain, prebuilt, plain-prebuilt)
		if err := prepared.Release(); err != nil {
			t.Fatal(err)
		}
		consumed <- struct{}{}
	}
}
