package maps

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRecordedInputs(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "pkg"), 0755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(root, "pkg", "module.tetra")
	if err := os.WriteFile(file, []byte("one"), 0600); err != nil {
		t.Fatal(err)
	}
	manifest := ScriptManifest{Schema: "tetra.verify.script-inputs.v1", Tests: map[string][]Script{}}
	observation := Observation{TestID: "p/TestA", WorkDir: "pkg", RecordedRoot: root,
		TestLog: []byte("# test log\ngetenv X\nopen module.tetra\nstat missing\n"),
		Modules: []string{"pkg/module.tetra"}, TestLogComplete: true, ModulesComplete: true,
		ProcessesComplete: true, EnvironmentComplete: true, OtherReadsComplete: true,
		ImmutableInputs: true}
	env := map[string]string{"X": "a"}
	first, err := CaptureInputs(root, env, manifest, observation)
	if err != nil || !first.Complete || first.Digest == "" {
		t.Fatalf("first: %+v, %v", first, err)
	}
	again, err := CaptureInputs(root, env, manifest, observation)
	if err != nil || first != again {
		t.Fatalf("same inputs: %+v, %v", again, err)
	}
	env["X"] = "b"
	changedEnv, err := CaptureInputs(root, env, manifest, observation)
	if err != nil || first.Digest == changedEnv.Digest {
		t.Fatalf("changed environment: %+v, %v", changedEnv, err)
	}
	env["X"] = "a"
	if err := os.WriteFile(file, []byte("two"), 0600); err != nil {
		t.Fatal(err)
	}
	changedFile, err := CaptureInputs(root, env, manifest, observation)
	if err != nil || first.Digest == changedFile.Digest {
		t.Fatalf("changed file: %+v, %v", changedFile, err)
	}
}

func TestInputsMatchAcrossImagesWithIdenticalTrees(t *testing.T) {
	makeImage := func(modified time.Time) string {
		root := t.TempDir()
		listing := filepath.Join(root, "pkg", "listing")
		if err := os.MkdirAll(listing, 0755); err != nil {
			t.Fatal(err)
		}
		for _, path := range []string{
			filepath.Join(root, "pkg", "module.tetra"), filepath.Join(listing, "entry"),
		} {
			if err := os.WriteFile(path, []byte("same"), 0600); err != nil {
				t.Fatal(err)
			}
			if err := os.Chtimes(path, modified, modified); err != nil {
				t.Fatal(err)
			}
		}
		return root
	}
	capture := func(root string) InputSet {
		observation := Observation{TestID: "p/TestA", WorkDir: "pkg", RecordedRoot: root,
			TestLog:         []byte("# test log\nopen module.tetra\nstat listing\n"),
			Modules:         []string{"pkg/module.tetra"},
			TestLogComplete: true, ModulesComplete: true, ProcessesComplete: true,
			EnvironmentComplete: true, OtherReadsComplete: true, ImmutableInputs: true}
		manifest := ScriptManifest{Schema: "tetra.verify.script-inputs.v1",
			Tests: map[string][]Script{}}
		got, err := CaptureInputs(root, map[string]string{}, manifest, observation)
		if err != nil || !got.Complete {
			t.Fatalf("capture: %+v, %v", got, err)
		}
		return got
	}
	first := makeImage(time.Unix(1000, 0))
	base := capture(first)
	if other := capture(makeImage(time.Unix(2000, 0))); base.Digest != other.Digest {
		t.Fatalf("identical trees differ: %s != %s", base.Digest, other.Digest)
	}
	if err := os.WriteFile(filepath.Join(first, "pkg", "listing", "added"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	if changed := capture(first); base.Digest == changed.Digest {
		t.Fatal("a changed directory listing kept its digest")
	}
}

func TestUnknownInputs(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "pkg"), 0755); err != nil {
		t.Fatal(err)
	}
	manifest := ScriptManifest{Schema: "tetra.verify.script-inputs.v1", Tests: map[string][]Script{}}
	valid := Observation{TestID: "p/TestA", WorkDir: "pkg", TestLog: []byte("# test log\n"),
		TestLogComplete: true, ModulesComplete: true, ProcessesComplete: true,
		EnvironmentComplete: true, OtherReadsComplete: true, ImmutableInputs: true}
	for _, tc := range []struct {
		name   string
		change func(*Observation)
	}{
		{"missing module list", func(o *Observation) { o.ModulesComplete = false }},
		{"missing module file", func(o *Observation) { o.Modules = []string{"pkg/missing"} }},
		{"unknown subprocess", func(o *Observation) { o.Processes = []Script{{Executable: "pkg/x"}} }},
		{"incomplete process tracing", func(o *Observation) { o.ProcessesComplete = false }},
		{"incomplete reads", func(o *Observation) { o.OtherReadsComplete = false }},
		{"mutable input", func(o *Observation) { o.ImmutableInputs = false }},
		{"outside image", func(o *Observation) { o.TestLog = []byte("# test log\nopen /etc/passwd\n") }},
		{"scratch", func(o *Observation) { o.Modules = []string{".cache/x"} }},
		{"invalid log", func(o *Observation) { o.TestLog = []byte("# wrong\n") }},
		{"unknown log event", func(o *Observation) { o.TestLog = []byte("# test log\nexec x\n") }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			observation := valid
			tc.change(&observation)
			if _, err := CaptureInputs(root, map[string]string{}, manifest, observation); err == nil {
				t.Fatal("unknown inputs were accepted")
			}
		})
	}
}

func TestListedScriptAndManifest(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "pkg"), 0755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"script", "data"} {
		if err := os.WriteFile(filepath.Join(root, "pkg", name), []byte(name), 0600); err != nil {
			t.Fatal(err)
		}
	}
	manifest, err := ReadScriptManifest(strings.NewReader(
		`{"schema":"tetra.verify.script-inputs.v1",` +
			`"tests":{"p/TestA":[{"executable":"pkg/script","dir":"pkg",` +
			`"args":["--one"],"files":["pkg/data"]}]}}`))
	if err != nil {
		t.Fatal(err)
	}
	obs := Observation{TestID: "p/TestA", WorkDir: "pkg", TestLog: []byte("# test log\n"),
		Processes:       []Script{{Executable: "pkg/script", Dir: "pkg", Args: []string{"--one"}}},
		TestLogComplete: true, ModulesComplete: true, ProcessesComplete: true,
		EnvironmentComplete: true, OtherReadsComplete: true, ImmutableInputs: true}
	if _, err := CaptureInputs(root, map[string]string{}, manifest, obs); err != nil {
		t.Fatal(err)
	}
	obs.Processes[0].Args[0] = "--other"
	if _, err := CaptureInputs(root, map[string]string{}, manifest, obs); err == nil {
		t.Fatal("unlisted arguments were accepted")
	}
}
