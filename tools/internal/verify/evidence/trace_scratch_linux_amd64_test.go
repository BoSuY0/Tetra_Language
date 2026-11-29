//go:build linux && amd64

package evidence

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"tetra_language/tools/internal/verify/maps"
)

func TestTraceScratchRoots(t *testing.T) {
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if os.Getenv("TETRA_SCRATCH_PARENT") == "" {
		cmd := exec.Command(binary, "-test.run=^TestTraceScratchRoots$")
		cmd.Env = append(os.Environ(), "TETRA_SCRATCH_PARENT=1")
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("dedicated tracer: %v: %s", err, output)
		}
		return
	}
	image := t.TempDir()
	tmp, gotmp := t.TempDir(), t.TempDir()
	t.Setenv("TMPDIR", tmp)
	t.Setenv("GOTMPDIR", gotmp)
	t.Setenv("TETRA_SCRATCH_TARGET", "1")
	t.Setenv("TETRA_SCRATCH_EXPECT_TMPDIR", tmp)
	t.Setenv("TETRA_SCRATCH_EXPECT_GOTMPDIR", gotmp)
	for _, root := range []string{tmp, gotmp} {
		if err := os.WriteFile(filepath.Join(root, "existing"), []byte("before"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	var output bytes.Buffer
	report, err := TraceWithOptions([]string{binary, "-test.run=^TestTraceScratchTarget$"},
		&output, &output, TraceOptions{Plain: true, ImageRoot: image})
	if err != nil || !report.Complete || !report.InputsComplete || report.ExitCode != 0 {
		t.Fatalf("scratch trace: %+v, %v, %s", report, err, output.String())
	}
	found := make(map[string]bool)
	var observed []maps.ObservedInput
	for _, item := range report.Paths {
		for _, root := range []string{tmp, gotmp} {
			if item.Path == root {
				t.Fatalf("scratch root was recorded: %+v", item)
			}
			if item.Path == filepath.Join(root, "existing") && item.Operation == "open" {
				found[root] = true
			}
		}
		observed = append(observed, maps.ObservedInput{Operation: item.Operation, Path: item.Path,
			Resolved: item.Resolved, Errno: item.Errno, Ignored: item.Ignored, Snapshot: item.Snapshot})
	}
	if !found[tmp] || !found[gotmp] {
		t.Fatalf("pre-existing scratch entry was not observed: %v", found)
	}
	if err := maps.CheckMutableInputs(image, observed); err != nil {
		t.Fatal(err)
	}
	observation := maps.Observation{TestID: "p/TestA", WorkDir: "p", RecordedRoot: image,
		TestLog: []byte("# test log\n"), ObservedInputs: observed, TestLogComplete: true,
		ModulesComplete: true, ProcessesComplete: true, EnvironmentComplete: true,
		OtherReadsComplete: true, ImmutableInputs: true}
	manifest := maps.ScriptManifest{Schema: "tetra.verify.script-inputs.v1",
		Tests: map[string][]maps.Script{}}
	env := map[string]string{"TMPDIR": tmp, "GOTMPDIR": gotmp}
	first, err := maps.CaptureInputs(image, env, manifest, observation)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tmp, "unread"), []byte("scratch"), 0o600); err != nil {
		t.Fatal(err)
	}
	unchanged, err := maps.CaptureInputs(image, env, manifest, observation)
	if err != nil || first.Digest != unchanged.Digest {
		t.Fatalf("unread scratch entry changed digest: %+v, %v", unchanged, err)
	}
	if err := os.WriteFile(filepath.Join(tmp, "existing"), []byte("after"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := maps.CheckMutableInputs(image, observed); err == nil {
		t.Fatal("changed pre-existing scratch input was accepted")
	}
	second, err := maps.CaptureInputs(image, env, manifest, observation)
	if err != nil || first.Digest == second.Digest {
		t.Fatalf("changed scratch input did not change digest: %+v, %v", second, err)
	}
}

func TestTraceScratchTarget(t *testing.T) {
	if os.Getenv("TETRA_SCRATCH_TARGET") == "" {
		return
	}
	for _, name := range []string{"TMPDIR", "GOTMPDIR"} {
		root, present := os.LookupEnv(name)
		if !present || root != os.Getenv("TETRA_SCRATCH_EXPECT_"+name) {
			t.Fatalf("%s was changed", name)
		}
		if _, err := os.Stat(root); err != nil {
			t.Fatal(err)
		}
		if _, err := os.ReadDir(root); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(filepath.Join(root, "existing"))
		if err != nil || string(data) != "before" {
			t.Fatalf("pre-existing scratch entry: %q, %v", data, err)
		}
	}
}

func TestTraceScratchSymlinkRoot(t *testing.T) {
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if os.Getenv("TETRA_SCRATCH_LINK_PARENT") == "" {
		cmd := exec.Command(binary, "-test.run=^TestTraceScratchSymlinkRoot$")
		cmd.Env = append(os.Environ(), "TETRA_SCRATCH_LINK_PARENT=1")
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("dedicated tracer: %v: %s", err, output)
		}
		return
	}
	image := t.TempDir()
	parent, err := os.MkdirTemp(os.Getenv("GOTMPDIR"), "scratch-link-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(parent) })
	firstRoot, secondRoot := filepath.Join(parent, "first"), filepath.Join(parent, "second")
	for _, root := range []string{firstRoot, secondRoot} {
		if err := os.Mkdir(root, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, "existing"), []byte("before"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	link := filepath.Join(parent, "link")
	if err := os.Symlink(firstRoot, link); err != nil {
		t.Fatal(err)
	}
	root := link + "/"
	t.Setenv("TMPDIR", root)
	t.Setenv("GOTMPDIR", root)
	t.Setenv("TETRA_SCRATCH_EXPECT_TMPDIR", root)
	t.Setenv("TETRA_SCRATCH_EXPECT_GOTMPDIR", root)
	t.Setenv("TETRA_SCRATCH_TARGET", "1")
	var output bytes.Buffer
	report, err := TraceWithOptions([]string{binary, "-test.run=^TestTraceScratchTarget$"},
		&output, &output, TraceOptions{Plain: true, ImageRoot: image})
	if err != nil || !report.Complete || !report.InputsComplete || report.ExitCode != 0 {
		t.Fatalf("scratch symlink trace: %+v, %v, %s", report, err, output.String())
	}
	var observed []maps.ObservedInput
	linkSeen, fileSeen := false, false
	for _, item := range report.Paths {
		if item.Path == link && item.Operation == "symlink" {
			linkSeen = true
		}
		if item.Path == filepath.Join(firstRoot, "existing") && item.Operation == "open" {
			fileSeen = true
		}
		observed = append(observed, maps.ObservedInput{Operation: item.Operation, Path: item.Path,
			Resolved: item.Resolved, Errno: item.Errno, Ignored: item.Ignored, Snapshot: item.Snapshot})
	}
	if !linkSeen || !fileSeen {
		t.Fatalf("scratch symlink or pre-existing file was not recorded: %+v", report.Paths)
	}
	if err := maps.CheckMutableInputs(image, observed); err != nil {
		t.Fatal(err)
	}
	observation := maps.Observation{TestID: "p/TestA", WorkDir: "p", RecordedRoot: image,
		TestLog: []byte("# test log\n"), ObservedInputs: observed, TestLogComplete: true,
		ModulesComplete: true, ProcessesComplete: true, EnvironmentComplete: true,
		OtherReadsComplete: true, ImmutableInputs: true}
	manifest := maps.ScriptManifest{Schema: "tetra.verify.script-inputs.v1",
		Tests: map[string][]maps.Script{}}
	env := map[string]string{"TMPDIR": root, "GOTMPDIR": root}
	first, err := maps.CaptureInputs(image, env, manifest, observation)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(secondRoot, link); err != nil {
		t.Fatal(err)
	}
	if err := maps.CheckMutableInputs(image, observed); err == nil {
		t.Fatal("retargeted scratch symlink was accepted")
	}
	second, err := maps.CaptureInputs(image, env, manifest, observation)
	if err != nil || first.Digest == second.Digest {
		t.Fatalf("retargeted scratch symlink did not change digest: %+v, %v", second, err)
	}
}
