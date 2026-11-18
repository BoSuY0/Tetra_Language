package maps

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func TestObservedPathFingerprints(t *testing.T) {
	for _, tc := range []struct {
		name, operation, path string
		errno                 int
		change                func(*testing.T, string)
	}{
		{"open", "open", "file", 0, func(t *testing.T, dir string) {
			writeObservedFixture(t, filepath.Join(dir, "file"), "changed")
		}},
		{"descriptor read", "read", "file", 0, func(t *testing.T, dir string) {
			writeObservedFixture(t, filepath.Join(dir, "file"), "changed")
		}},
		{"stat", "lookup", "file", 0, func(t *testing.T, dir string) {
			writeObservedFixture(t, filepath.Join(dir, "file"), "changed")
		}},
		{"directory listing", "listing", "listing", 0, func(t *testing.T, dir string) {
			writeObservedFixture(t, filepath.Join(dir, "listing", "new"), "entry")
		}},
		{"absence", "lookup", "missing", int(syscall.ENOENT), func(t *testing.T, dir string) {
			writeObservedFixture(t, filepath.Join(dir, "missing"), "created")
		}},
		{"symlink target content", "open", "link", 0, func(t *testing.T, dir string) {
			writeObservedFixture(t, filepath.Join(dir, "file"), "changed")
		}},
		{"symlink target path", "open", "link", 0, func(t *testing.T, dir string) {
			if err := os.Remove(filepath.Join(dir, "link")); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink("other", filepath.Join(dir, "link")); err != nil {
				t.Fatal(err)
			}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			dir := filepath.Join(root, "pkg")
			if err := os.MkdirAll(filepath.Join(dir, "listing"), 0o700); err != nil {
				t.Fatal(err)
			}
			writeObservedFixture(t, filepath.Join(dir, "file"), "before")
			writeObservedFixture(t, filepath.Join(dir, "other"), "before")
			if err := os.Symlink("file", filepath.Join(dir, "link")); err != nil {
				t.Fatal(err)
			}
			observation := Observation{TestID: "p/TestA", RecordedRoot: root, WorkDir: "pkg",
				TestLog: []byte("# test log\n"), ObservedInputs: []ObservedInput{{
					Operation: tc.operation, Path: filepath.Join(dir, tc.path), Errno: tc.errno,
				}}, TestLogComplete: true, ModulesComplete: true, ProcessesComplete: true,
				EnvironmentComplete: true, OtherReadsComplete: true, ImmutableInputs: true}
			manifest := ScriptManifest{Schema: "tetra.verify.script-inputs.v1",
				Tests: map[string][]Script{}}
			capture := func() InputSet {
				result, err := CaptureInputs(root, map[string]string{}, manifest, observation)
				if err != nil || !result.Complete {
					t.Fatalf("capture: %+v, %v", result, err)
				}
				return result
			}
			first := capture()
			writeObservedFixture(t, filepath.Join(dir, "unrelated"), "unrelated")
			if after := capture(); after.Digest != first.Digest {
				t.Fatal("unrelated file changed the input fingerprint")
			}
			tc.change(t, dir)
			if after := capture(); after.Digest == first.Digest {
				t.Fatal("changed input kept its fingerprint")
			}
		})
	}
}

func TestObservedLookupIgnoresImageIdentityAndTimes(t *testing.T) {
	first, second := t.TempDir(), t.TempDir()
	for _, root := range []string{first, second} {
		if err := os.Mkdir(filepath.Join(root, "pkg"), 0o700); err != nil {
			t.Fatal(err)
		}
		writeObservedFixture(t, filepath.Join(root, "pkg", "file"), "same")
	}
	if err := os.Chtimes(filepath.Join(second, "pkg", "file"), time.Unix(1, 0),
		time.Unix(1, 0)); err != nil {
		t.Fatal(err)
	}
	observation := Observation{TestID: "p/TestA", RecordedRoot: first, WorkDir: "pkg",
		TestLog: []byte("# test log\n"), ObservedInputs: []ObservedInput{{Operation: "lookup",
			Path: filepath.Join(first, "pkg", "file")}}, TestLogComplete: true, ModulesComplete: true,
		ProcessesComplete: true, EnvironmentComplete: true, OtherReadsComplete: true,
		ImmutableInputs: true}
	manifest := ScriptManifest{Schema: "tetra.verify.script-inputs.v1", Tests: map[string][]Script{}}
	a, err := CaptureInputs(first, map[string]string{}, manifest, observation)
	if err != nil {
		t.Fatal(err)
	}
	b, err := CaptureInputs(second, map[string]string{}, manifest, observation)
	if err != nil || a.Digest != b.Digest {
		t.Fatalf("equal lookup inputs in different images: %+v, %+v, %v", a, b, err)
	}
}

func TestObservedImageRootUsesImageIdentity(t *testing.T) {
	first, second := t.TempDir(), t.TempDir()
	input := ObservedInput{Operation: "lookup", Path: first}
	if err := CheckMutableInputs(first, []ObservedInput{input}); err != nil {
		t.Fatalf("image root required an external snapshot: %v", err)
	}
	observation := Observation{TestID: "p/TestA", RecordedRoot: first, WorkDir: "pkg",
		TestLog: []byte("# test log\n"), ObservedInputs: []ObservedInput{input},
		TestLogComplete: true, ModulesComplete: true, ProcessesComplete: true,
		EnvironmentComplete: true, OtherReadsComplete: true, ImmutableInputs: true}
	manifest := ScriptManifest{Schema: "tetra.verify.script-inputs.v1", Tests: map[string][]Script{}}
	a, err := CaptureInputs(first, map[string]string{}, manifest, observation)
	if err != nil {
		t.Fatal(err)
	}
	b, err := CaptureInputs(second, map[string]string{}, manifest, observation)
	if err != nil || a.Digest != b.Digest {
		t.Fatalf("equal image roots produced different fingerprints: %+v, %+v, %v", a, b, err)
	}
}

func TestObservedPathRefusesUnknownState(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "pkg")
	if err := os.MkdirAll(filepath.Join(root, ".cache"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("../.cache/secret", filepath.Join(dir, "link")); err != nil {
		t.Fatal(err)
	}
	observation := Observation{TestID: "p/TestA", RecordedRoot: root, WorkDir: "pkg",
		TestLog: []byte("# test log\n"), ObservedInputs: []ObservedInput{{Operation: "open",
			Path: filepath.Join(dir, "link")}}, TestLogComplete: true, ModulesComplete: true,
		ProcessesComplete: true, EnvironmentComplete: true, OtherReadsComplete: true,
		ImmutableInputs: true}
	manifest := ScriptManifest{Schema: "tetra.verify.script-inputs.v1", Tests: map[string][]Script{}}
	if _, err := CaptureInputs(root, map[string]string{}, manifest, observation); err != nil {
		t.Fatalf("lookup of a symlink into writable scratch: %v", err)
	}
	observation.ObservedInputs[0] = ObservedInput{Operation: "open", Path: filepath.Join(dir, "x"),
		Errno: int(syscall.EACCES)}
	if _, err := CaptureInputs(root, map[string]string{}, manifest, observation); err == nil {
		t.Fatal("accepted an unsupported syscall error")
	}
	observation.InputReasons = []string{"unknown descriptor"}
	if _, err := CaptureInputs(root, map[string]string{}, manifest, observation); err == nil {
		t.Fatal("accepted an observation with a refusal")
	}
}

func TestObservedPathRechecksAnotherImage(t *testing.T) {
	makeImage := func() string {
		root := t.TempDir()
		dir := filepath.Join(root, "pkg")
		if err := os.Mkdir(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		writeObservedFixture(t, filepath.Join(dir, "file"), "same")
		if err := os.Symlink("file", filepath.Join(dir, "link")); err != nil {
			t.Fatal(err)
		}
		return root
	}
	first, second := makeImage(), makeImage()
	observation := Observation{TestID: "p/TestA", RecordedRoot: first, WorkDir: "pkg",
		TestLog: []byte("# test log\n"), ObservedInputs: []ObservedInput{{Operation: "open",
			Path: filepath.Join(first, "pkg", "link")}}, TestLogComplete: true, ModulesComplete: true,
		ProcessesComplete: true, EnvironmentComplete: true, OtherReadsComplete: true,
		ImmutableInputs: true}
	manifest := ScriptManifest{Schema: "tetra.verify.script-inputs.v1", Tests: map[string][]Script{}}
	base, err := CaptureInputs(first, map[string]string{}, manifest, observation)
	if err != nil {
		t.Fatal(err)
	}
	writeObservedFixture(t, filepath.Join(second, "pkg", "unrelated"), "change")
	unchanged, err := CaptureInputs(second, map[string]string{}, manifest, observation)
	if err != nil || unchanged.Digest != base.Digest {
		t.Fatalf("same observed input: %+v, %v", unchanged, err)
	}
	writeObservedFixture(t, filepath.Join(second, "pkg", "file"), "change")
	changed, err := CaptureInputs(second, map[string]string{}, manifest, observation)
	if err != nil || changed.Digest == base.Digest {
		t.Fatalf("changed observed input: %+v, %v", changed, err)
	}
}

func TestObservedExternalFileAndSymlink(t *testing.T) {
	first, second, outside := t.TempDir(), t.TempDir(), t.TempDir()
	file := filepath.Join(outside, "file")
	writeObservedFixture(t, file, "before")
	for _, root := range []string{first, second} {
		if err := os.Mkdir(filepath.Join(root, "pkg"), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(file, filepath.Join(root, "pkg", "link")); err != nil {
			t.Fatal(err)
		}
	}
	manifest := ScriptManifest{Schema: "tetra.verify.script-inputs.v1", Tests: map[string][]Script{}}
	for _, tc := range []struct {
		name, path string
	}{
		{"external file", file},
		{"external symlink target", filepath.Join(first, "pkg", "link")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			writeObservedFixture(t, file, "before")
			observation := Observation{TestID: "p/TestA", RecordedRoot: first, WorkDir: "pkg",
				TestLog: []byte("# test log\n"), ObservedInputs: []ObservedInput{{Operation: "open",
					Path: tc.path}}, TestLogComplete: true, ModulesComplete: true,
				ProcessesComplete: true, EnvironmentComplete: true, OtherReadsComplete: true,
				ImmutableInputs: true}
			a, err := CaptureInputs(first, map[string]string{}, manifest, observation)
			if err != nil {
				t.Fatal(err)
			}
			b, err := CaptureInputs(second, map[string]string{}, manifest, observation)
			if err != nil || a.Digest != b.Digest {
				t.Fatalf("unchanged external input: %+v, %+v, %v", a, b, err)
			}
			writeObservedFixture(t, file, "changed")
			c, err := CaptureInputs(second, map[string]string{}, manifest, observation)
			if err != nil || a.Digest == c.Digest {
				t.Fatalf("changed external input: %+v, %+v, %v", a, c, err)
			}
		})
	}
}

func TestMutableInputSnapshot(t *testing.T) {
	root, outside := t.TempDir(), t.TempDir()
	file := filepath.Join(outside, "input")
	writeObservedFixture(t, file, "before")
	snapshot, err := SnapshotObserved(file, "open", 0)
	if err != nil {
		t.Fatal(err)
	}
	input := ObservedInput{Operation: "open", Path: file, Snapshot: snapshot}
	if err := CheckMutableInputs(root, []ObservedInput{input}); err != nil {
		t.Fatal(err)
	}
	lookup, err := SnapshotObserved(file, "lookup", 0)
	if err != nil || lookup != snapshot {
		t.Fatalf("different operations did not share one path snapshot: %q, %q, %v",
			lookup, snapshot, err)
	}
	second := ObservedInput{Operation: "lookup", Path: file, Snapshot: lookup}
	if err := CheckMutableInputs(root, []ObservedInput{input, second}); err != nil {
		t.Fatal(err)
	}
	second.Errno = int(syscall.ENOENT)
	if err := CheckMutableInputs(root, []ObservedInput{input, second}); err == nil {
		t.Fatal("accepted different outcomes for one mutable path")
	}
	writeObservedFixture(t, file, "change")
	if err := CheckMutableInputs(root, []ObservedInput{input}); err == nil {
		t.Fatal("a changed external input was accepted")
	}
	input.Snapshot = ""
	if err := CheckMutableInputs(root, []ObservedInput{input}); err == nil {
		t.Fatal("an external input without a snapshot was accepted")
	}
}

func TestMutableDirectoryOpenDoesNotBindListing(t *testing.T) {
	root, outside := t.TempDir(), t.TempDir()
	snapshot, err := SnapshotObserved(outside, "open", 0)
	if err != nil {
		t.Fatal(err)
	}
	writeObservedFixture(t, filepath.Join(outside, "created"), "value")
	input := ObservedInput{Operation: "open", Path: outside, Snapshot: snapshot}
	if err := CheckMutableInputs(root, []ObservedInput{input}); err != nil {
		t.Fatalf("opening a directory bound its listing: %v", err)
	}
	input.Operation = "listing"
	if err := CheckMutableInputs(root, []ObservedInput{input}); err == nil {
		t.Fatal("a changed directory listing was accepted")
	}
}

func TestMutableDirectoryUnseenListingError(t *testing.T) {
	root, outside := t.TempDir(), t.TempDir()
	if err := os.Chmod(outside, 0o100); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(outside, 0o700) })
	if _, err := os.ReadDir(outside); err == nil {
		t.Skip("directory permissions do not prevent listing")
	}
	for _, operation := range []string{"lookup", "open"} {
		t.Run(operation, func(t *testing.T) {
			snapshot, err := SnapshotObserved(outside, operation, 0)
			if err != nil {
				t.Fatalf("an unseen listing failed %s: %v", operation, err)
			}
			input := ObservedInput{Operation: operation, Path: outside, Snapshot: snapshot}
			if err := CheckMutableInputs(root, []ObservedInput{input}); err != nil {
				t.Fatalf("an unseen listing refused %s: %v", operation, err)
			}
			input.Operation = "listing"
			if err := CheckMutableInputs(root, []ObservedInput{input}); err == nil {
				t.Fatal("accepted a directory listing that was not captured")
			}
		})
	}
	if _, err := SnapshotObserved(outside, "listing", 0); err == nil {
		t.Fatal("accepted an unreadable directory listing")
	}
}

func TestExecutableSnapshotReusesBoundDigest(t *testing.T) {
	root := t.TempDir()
	file, other := filepath.Join(root, "file"), filepath.Join(root, "other")
	writeObservedFixture(t, file, "value")
	writeObservedFixture(t, other, "value")
	info, err := os.Stat(file)
	if err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256([]byte("value"))
	actual, err := SnapshotExecutable(file, info, fmt.Sprintf("%x", digest))
	if err != nil {
		t.Fatal(err)
	}
	want, err := SnapshotObserved(file, "execute", 0)
	if err != nil || actual != want {
		t.Fatalf("executable snapshot differs: %q, %q, %v", actual, want, err)
	}
	otherInfo, err := os.Stat(other)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := SnapshotExecutable(file, otherInfo, fmt.Sprintf("%x", digest)); err == nil {
		t.Fatal("accepted a different executing inode")
	}
	if _, err := SnapshotExecutable(file, info, "invalid"); err == nil {
		t.Fatal("accepted an invalid digest")
	}
}

func TestObservedExcludedRoots(t *testing.T) {
	root, external := t.TempDir(), t.TempDir()
	roots := []string{filepath.Join(root, ".cache"), filepath.Join(root, ".tetra_cache"),
		filepath.Join(external, "scratch"), filepath.Join(external, "gocache"),
		filepath.Join(external, "modules"), filepath.Join(external, "goroot")}
	var inputs []ObservedInput
	for _, dir := range roots {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(dir, "value")
		writeObservedFixture(t, path, "before")
		inputs = append(inputs, ObservedInput{Operation: "open", Path: path})
	}
	for _, link := range []struct{ name, target string }{
		{"cache-link", ".cache/value"},
		{"scratch-link", filepath.Join(roots[2], "value")},
	} {
		path := filepath.Join(root, link.name)
		if err := os.Symlink(link.target, path); err != nil {
			t.Fatal(err)
		}
		inputs = append(inputs, ObservedInput{Operation: "open", Path: path})
	}
	inputs = append(inputs, ObservedInput{Operation: "open", Path: "/proc/self/status"},
		ObservedInput{Operation: "open", Path: "/sys/kernel/hostname"},
		ObservedInput{Operation: "open", Path: "/dev/null"})
	env := map[string]string{"GOCACHE": roots[3], "GOMODCACHE": roots[4], "GOROOT": roots[5]}
	observation := Observation{TestID: "p/TestA", RecordedRoot: root, WorkDir: "pkg",
		TestLog: []byte("# test log\n"), ObservedInputs: inputs, ExcludedRoots: []string{roots[2]},
		TestLogComplete: true, ModulesComplete: true, ProcessesComplete: true,
		EnvironmentComplete: true, OtherReadsComplete: true, ImmutableInputs: true}
	manifest := ScriptManifest{Schema: "tetra.verify.script-inputs.v1", Tests: map[string][]Script{}}
	before, err := CaptureInputs(root, env, manifest, observation)
	if err != nil {
		t.Fatal(err)
	}
	for _, dir := range roots {
		writeObservedFixture(t, filepath.Join(dir, "value"), "after")
	}
	after, err := CaptureInputs(root, env, manifest, observation)
	if err != nil || before != after {
		t.Fatalf("excluded content changed the map: %+v %+v %v", before, after, err)
	}
	if err := CheckMutableInputs(root, inputs, roots[2:]...); err != nil {
		t.Fatalf("excluded input was snapshotted: %v", err)
	}
	if ExcludedPath(root, roots[0]+"-sibling/file", nil) {
		t.Fatal("a sibling with the same prefix was excluded")
	}
}

func TestEnvironmentExcludedRoots(t *testing.T) {
	for _, tc := range []struct {
		name      string
		env       map[string]string
		toolchain string
		want      []string
	}{
		{"defaults", map[string]string{"HOME": "/home/example"}, "/toolchain",
			[]string{"/home/example/.cache/go-build", "/home/example/go/pkg/mod", "/toolchain"}},
		{"explicit", map[string]string{"GOCACHE": "/cache", "GOMODCACHE": "/modules",
			"GOROOT": "/go"}, "/unused", []string{"/cache", "/modules", "/go"}},
		{"disabled cache", map[string]string{"GOCACHE": "off", "GOPATH": "/first:/second"},
			"/toolchain", []string{"/first/pkg/mod", "/toolchain"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := EnvironmentExcludedRoots(tc.env, tc.toolchain)
			if !equalStrings(got, tc.want) {
				t.Fatalf("roots = %v, want %v", got, tc.want)
			}
		})
	}
}

func writeObservedFixture(t *testing.T, path, data string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
}
