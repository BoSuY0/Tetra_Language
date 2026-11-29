//go:build linux

package goshard

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"tetra_language/tools/internal/verify/admission"
	verifyexec "tetra_language/tools/internal/verify/exec"
	"tetra_language/tools/internal/verify/slot"
)

type parityModule struct{ seeded bool }

func (p parityModule) Prepare(_ context.Context, root string) error {
	if err := os.WriteFile(filepath.Join(root, "go.mod"),
		[]byte("module parity.test/format\n\ngo 1.25.0\n"), 0o600); err != nil {
		return err
	}
	if !p.seeded {
		return nil
	}
	file, err := os.OpenFile(filepath.Join(root, "macho/macho_test.go"), os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	_, err = file.WriteString("\nfunc TestParitySeededFailure(t *testing.T) { t.Fatal(\"seeded\") }\n")
	return errors.Join(err, file.Close())
}

// This compares small real packages on one task-owned, sealed full image. The
// source is a repository subdirectory so it does not run a cold repository gate.
func TestSameImageParityRealAdmission(t *testing.T) {
	testSameImageParity(t, false)
}

func TestSameImageParitySeededFailure(t *testing.T) {
	testSameImageParity(t, true)
}

func testSameImageParity(t *testing.T, seeded bool) {
	t.Helper()
	source := os.Getenv("TETRA_PARITY_SOURCE")
	if source == "" || os.Getenv("TETRA_ADMISSION_INTEGRATION") != "1" {
		t.Skip("set TETRA_PARITY_SOURCE and TETRA_ADMISSION_INTEGRATION=1")
	}
	if !filepath.IsAbs(source) {
		t.Fatal("parity source must be absolute")
	}
	executor, err := admission.New(admission.Config{})
	if err != nil || executor.Limitation() != "" {
		t.Fatalf("cgroup executor unavailable: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	parent := t.TempDir()
	imageDir := filepath.Join(parent, "image")
	manifest := slot.Manifest{Schema: "tetra.verify.slot-manifest.v1"}
	image, captureErr := slot.Capture(ctx, source, imageDir, manifest,
		parityModule{seeded: seeded}, slot.Full)
	if image.Created {
		id, idErr := slot.Identity(context.Background(), imageDir)
		if idErr != nil {
			t.Fatalf("slot identity unavailable; image retained: %v", idErr)
		}
		t.Cleanup(func() {
			current, err := slot.Identity(context.Background(), imageDir)
			if err != nil || current != id {
				t.Errorf("slot ownership changed; image retained: %v", err)
				return
			}
			if err := slot.Cleanup(context.Background(), imageDir, manifest.Scratch); err != nil {
				t.Errorf("slot cleanup: %v", err)
			}
		})
	}
	if captureErr != nil {
		t.Fatal(captureErr)
	}
	if err := image.RequireFull(); err != nil {
		t.Fatal(err)
	}
	env := envWith(os.Environ(), map[string]string{"GOWORK": "off"})
	patterns := []string{"./elf", "./macho", "./pe"}
	var plain bytes.Buffer
	args := append([]string{"go", "test", "-json", "-p=1", "-count=1", "-timeout=1m"},
		patterns...)
	out, err := executor.Run(ctx, verifyexec.Job{Name: "plain parity", Class: "merge", Dir: imageDir,
		Argv: args, Env: env, CompilerWeight: 1, MemoryMiB: 1024, Stdout: &plain, Stderr: &plain})
	if err != nil || (out.ExitCode != 0) != seeded {
		t.Fatalf("plain go test: outcome=%+v err=%v output=%s", out, err, plain.String())
	}
	options := Options{Root: imageDir, Out: filepath.Join(parent, "shards"), Patterns: patterns,
		MaxHeavy: 2, Timeout: time.Minute, Executor: executor, Class: "merge", Env: env,
		Stream: io.Discard, memoryState: fixtureMemory}
	packages, err := listPackages(ctx, imageDir, patterns, options)
	if err != nil {
		t.Fatal(err)
	}
	options.PackageCPUBudgets = make(map[string]float64)
	for _, pkg := range packages {
		options.PackageCPUBudgets[pkg.ImportPath] = 60
	}
	options.RequireCPUBudget = true
	if err := Run(options); (err != nil) != seeded {
		t.Fatalf("shard error=%v seeded=%v", err, seeded)
	}
	var results runResults
	var listed testsFile
	if err := readJSON(filepath.Join(options.Out, "results.json"), &results); err != nil {
		t.Fatal(err)
	}
	if err := readJSON(filepath.Join(options.Out, "tests.json"), &listed); err != nil {
		t.Fatal(err)
	}
	want := make(map[string]string)
	wantTop := make(map[string]bool)
	scanner := bufio.NewScanner(&plain)
	scanner.Buffer(make([]byte, 4096), 16*1024*1024)
	for scanner.Scan() {
		var event struct{ Action, Package, Test string }
		if json.Unmarshal(scanner.Bytes(), &event) != nil || event.Test == "" ||
			(event.Action != "pass" && event.Action != "fail" && event.Action != "skip") {
			continue
		}
		key := event.Package + "/" + event.Test
		want[key] = event.Action
		if !strings.Contains(event.Test, "/") {
			wantTop[key] = true
		}
	}
	if err := scanner.Err(); err != nil {
		t.Fatal(err)
	}
	got := make(map[string]string)
	gotTop := make(map[string]bool)
	for pkg, names := range listed.Packages {
		for _, name := range names {
			gotTop[pkg+"/"+name] = true
		}
	}
	for _, pkg := range results.Packages {
		for _, test := range pkg.Tests {
			got[pkg.ImportPath+"/"+test.Name] = test.Outcome
		}
	}
	if len(wantTop) == 0 || !reflect.DeepEqual(wantTop, gotTop) || !reflect.DeepEqual(want, got) {
		t.Fatalf("same-image parity differs: top=%v vs %v, results=%v vs %v",
			wantTop, gotTop, want, got)
	}
	failures := 0
	for key, action := range want {
		if action == "fail" {
			failures++
			if !seeded || !strings.HasSuffix(key, "/TestParitySeededFailure") {
				t.Fatalf("unexpected failing test: %s", key)
			}
		}
	}
	if seeded && failures != 1 {
		t.Fatalf("seeded failures=%d, want 1", failures)
	}
	t.Logf("image=%s tree=%s: %d top-level and %d terminal outcomes match",
		image.Digest, image.GitTree, len(wantTop), len(want))
}
