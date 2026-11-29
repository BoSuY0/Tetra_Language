package main

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	compiler "tetra_language/compiler"
	"tetra_language/compiler/internal/entryledger"
)

func TestReplayGlobDirectoryStates(t *testing.T) {
	for _, test := range []struct {
		name   string
		before string
		after  string
	}{
		{"absent stays absent", "absent", "absent"},
		{"empty directory stays present", "directory", "directory"},
		{"regular file stays regular", "regular", "regular"},
		{"absent becomes empty directory", "absent", "directory"},
		{"empty directory disappears", "directory", "absent"},
		{"regular file becomes directory", "regular", "directory"},
		{"directory becomes regular file", "directory", "regular"},
	} {
		t.Run(test.name, func(t *testing.T) {
			image := t.TempDir()
			dir := filepath.Join(image, "parts")
			switch test.after {
			case "directory":
				if err := os.Mkdir(dir, 0o700); err != nil {
					t.Fatal(err)
				}
			case "regular":
				if err := os.WriteFile(dir, nil, 0o600); err != nil {
					t.Fatal(err)
				}
			}
			raw, _ := json.Marshal([]string{})
			build := &entryledger.BuildInput{ImageRoot: "/original", Files: []entryledger.InputFile{
				{Class: "glob-directory", Scope: "image", Path: "parts", Lookup: test.before,
					Digest: entryledger.Digest([]byte(test.before))},
				{Class: "listing", Scope: "image", Path: "parts/*.t4",
					Digest: entryledger.Digest(raw)},
			}}
			paths := replayPaths{root: t.TempDir(), imageRoot: image, build: build}
			err := paths.materialize()
			var changed *changedInputError
			if test.before == test.after && err != nil ||
				test.before != test.after && !errors.As(err, &changed) {
				t.Fatalf("before %s, after %s: %v", test.before, test.after, err)
			}
			if err == nil {
				if err := paths.checkStagedListings(); err != nil {
					t.Fatalf("staged listing: %v", err)
				}
			}
		})
	}
}

func TestReplayRejectsUnrecordedGlobInput(t *testing.T) {
	old := &entryledger.BuildInput{Files: []entryledger.InputFile{
		{Class: "glob-directory", Scope: "image", Path: "parts", Lookup: "directory", Digest: "dir"},
		{Class: "listing", Scope: "image", Path: "parts/*.t4", Digest: "matches"},
	}}
	for _, test := range []struct {
		name  string
		files []entryledger.InputFile
		want  bool
	}{
		{"same", old.Files, true},
		{"unused", nil, true},
		{"new pattern", []entryledger.InputFile{
			{Class: "listing", Scope: "image", Path: "parts/*.tetra", Digest: "matches"}}, false},
		{"changed state", []entryledger.InputFile{
			{Class: "glob-directory", Scope: "image", Path: "parts", Lookup: "absent", Digest: "dir"}},
			false},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := checkObservedGlobs(old, &entryledger.BuildInput{Files: test.files})
			if (err == nil) != test.want {
				t.Fatalf("got %v", err)
			}
		})
	}
	bad := &entryledger.BuildInput{Files: append(old.Files, old.Files[0])}
	if err := checkObservedGlobs(bad, old); err == nil || !strings.Contains(err.Error(), "duplicate") {
		t.Fatalf("duplicate input: %v", err)
	}
}

func TestReplayBindsLookupSource(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "compiler/internal/module/loader.go")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("original"), 0o600); err != nil {
		t.Fatal(err)
	}
	digest := entryledger.Digest([]byte("original"))
	if err := checkLookupSource(root, digest); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("changed"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := checkLookupSource(root, digest); err == nil {
		t.Fatal("accepted a changed lookup source")
	}
	outside := filepath.Join(t.TempDir(), "loader.go")
	if err := os.WriteFile(outside, []byte("original"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, path); err != nil {
		t.Fatal(err)
	}
	if err := checkLookupSource(root, digest); err == nil {
		t.Fatal("accepted a symbolic lookup source")
	}
	entries := []entryledger.Entry{{Test: "a", Build: &entryledger.BuildInput{
		Files: []entryledger.InputFile{{Class: "present"}},
	}}}
	if !needsRecordedLookup(entries, nil) || !needsRecordedLookup(entries, []string{"a"}) ||
		needsRecordedLookup(entries, []string{"b"}) {
		t.Fatal("selected lookup detection failed")
	}
}

func TestReplayTracesRecordedGlobDirectories(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" ||
		runtime.Version() != "go1.26.5-X:nodwarf5" {
		t.Skip("requires the pinned Linux x64 runtime")
	}
	if _, err := exec.LookPath("bwrap"); err != nil {
		t.Skip("bwrap is unavailable")
	}
	image, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	work, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	identity, err := entryledger.CompilerDigest()
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name  string
		state string
		part  bool
	}{
		{"absent", "absent", false},
		{"empty", "directory", false},
		{"regular file", "regular", false},
		{"fragment", "directory", true},
	} {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			input, output := filepath.Join(dir, "main.t4"), filepath.Join(dir, "program")
			parts := filepath.Join(dir, "main.parts")
			source := []byte("module main\nfunc main() -> Int:\n    return 17\n")
			files := []entryledger.InputFile{
				{Class: "compiler", Path: "/proc/self/exe", Digest: identity},
				{Class: "captured", Path: input, Bytes: source, Digest: entryledger.Digest(source)},
				{Class: "glob-directory", Scope: "captured", Path: parts, Lookup: test.state,
					Digest: entryledger.Digest([]byte(test.state))},
			}
			matches := []string{}
			if test.part {
				name := filepath.Join(parts, "extra.t4")
				fragment := []byte("module main\nfunc extra() -> Int:\n    return 23\n")
				files = append(files, entryledger.InputFile{Class: "captured", Path: name,
					Bytes: fragment, Digest: entryledger.Digest(fragment)})
				matches = append(matches, name)
			}
			rawMatches, _ := json.Marshal(matches)
			files = append(files, entryledger.InputFile{Class: "listing", Scope: "captured",
				Path: filepath.Join(parts, "*.t4"), Matches: matches,
				Digest: entryledger.Digest(rawMatches)})
			build := &entryledger.BuildInput{InputPath: input, Output: output, Target: "linux-x64",
				ImageRoot: image, WorkDir: work, GoRuntimeVersion: runtime.Version(),
				ProcessArgs: []string{"original.test"}, Files: files,
				Options: compiler.BuildOptions{Jobs: 1, MemoryRuntimePolicy: compiler.MemoryRuntimeLegacy}}
			ledger := filepath.Join(t.TempDir(), "ledger")
			name := ".ledger.environment-fixture"
			raw, _ := json.Marshal(entryledger.EnvironmentSnapshot{
				Schema: entryledger.EnvironmentSchema, LedgerPath: ledger,
				TestName: "./pkg/TestGlob", TestNameSet: true,
			})
			if err := os.WriteFile(filepath.Join(filepath.Dir(ledger), name), raw, 0o600); err != nil {
				t.Fatal(err)
			}
			build.Environment = &entryledger.EnvironmentReference{
				File: name, Digest: entryledger.Digest(raw),
			}
			entry := entryledger.Entry{Entry: "BuildFileWithStatsOpt", Build: build,
				EnvDigest: entryledger.Digest([]byte("null"))}
			plain := replayPaths{root: t.TempDir(), imageRoot: image, ledger: ledger, build: build}
			if err := plain.materialize(); err != nil {
				t.Fatal(err)
			}
			original, err := replayIsolated(plain, entry)
			if err != nil || original.Error != "" {
				t.Fatalf("baseline: %+v, %v", original, err)
			}
			build.Files = original.Build.Files
			entry.OutputDigests = original.OutputDigests
			traced := replayPaths{root: t.TempDir(), imageRoot: image, ledger: ledger,
				build: build, traced: true}
			if err := traced.materialize(); err != nil {
				t.Fatal(err)
			}
			got, err := replayIsolated(traced, entry)
			if err != nil || !reflect.DeepEqual(got.OutputDigests, original.OutputDigests) {
				t.Fatalf("traced build: %+v, %v", got, err)
			}
		})
	}
}
