package main

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"tetra_language/tools/internal/verify/mutate"
)

func TestMutationChangedLines(t *testing.T) {
	diff := "@@ -2,2 +2,3 @@ heading\n-old\n+new\n@@ -8,1 +9,0 @@\n-removed\n" +
		"@@ -12 +12 @@\n-old\n+new\n"
	lines, err := changedLines([]byte(diff))
	if err != nil || !reflect.DeepEqual(lines, []int{2, 3, 4, 12}) {
		t.Fatalf("changed lines = %v, %v", lines, err)
	}
}

func TestMutationChangesUseSealedFilesAndOwnedScope(t *testing.T) {
	root := t.TempDir()
	tools := t.TempDir()
	git := `#!/bin/sh
case "$*" in
  *"--name-only"*) printf 'track.go\0deleted.go\0team/changed.go\0' ;;
  *"ls-files"*) printf 'new.go\0foreign.go\0team/new.go\0' ;;
  *"--unified=0"*) printf '@@ -2 +2,2 @@\n-old\n+new\n+new\n' ;;
  *) exit 1 ;;
esac
`
	if err := os.WriteFile(filepath.Join(tools, "git"), []byte(git), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "new.go"), []byte("one\ntwo"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, "team"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "team/new.go"), []byte("one\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", tools+string(os.PathListSeparator)+os.Getenv("PATH"))
	got, err := mutationChanges(context.Background(), root, []string{"track.go", "new.go"})
	want := []mutate.Change{{Path: "new.go", Lines: []int{1, 2}},
		{Path: "track.go", Lines: []int{2, 3}}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("changes = %#v, %v; want %#v", got, err, want)
	}
	got, err = mutationChanges(context.Background(), root, []string{"team"})
	want = []mutate.Change{{Path: "team/changed.go", Lines: []int{2, 3}},
		{Path: "team/new.go", Lines: []int{1}}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("directory changes = %#v, %v; want %#v", got, err, want)
	}
	for _, path := range []string{"", ".", "../elsewhere", "/absolute", "team/../track.go"} {
		if _, err := mutationChanges(context.Background(), root, []string{path}); err == nil {
			t.Errorf("accepted unsafe owned path %q", path)
		}
	}
}

func TestMutationOptionRequiresExplicitRequest(t *testing.T) {
	ordinary, err := parseOptions([]string{"./x/TestX"})
	if err != nil || ordinary.Mutate {
		t.Fatalf("ordinary request = %+v, %v", ordinary, err)
	}
	optedIn, err := parseOptions([]string{"--mutate", "./x/TestX"})
	if err != nil || !optedIn.Mutate {
		t.Fatalf("opted-in request = %+v, %v", optedIn, err)
	}
}

func TestMutationScopeWarning(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{"ordinary", []string{"run", "TestOne"}, ""},
		{"other command", []string{"show", "--mutate"}, ""},
		{"unqualified", []string{"run", "--mutate", "TestOne"}, "other agents' uncommitted"},
		{"own flag", []string{"run", "--own", "team", "--mutate"}, "limited to --own paths"},
		{"own equals", []string{"run", "--mutate", "--own=team"}, "limited to --own paths"},
		{"missing own", []string{"run", "--own", "--mutate"}, "other agents' uncommitted"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var output bytes.Buffer
			writeMutationScopeWarning(&output, tc.args)
			if tc.want == "" && output.Len() != 0 ||
				tc.want != "" && (!strings.Contains(output.String(), tc.want) ||
					strings.Count(output.String(), "\n") != 1) {
				t.Fatalf("warning = %q", output.String())
			}
		})
	}
}

func TestMutationWarningIsFirstCLIOutput(t *testing.T) {
	binary := os.Getenv("TETRA_VERIFY_WARNING_BINARY")
	if binary == "" {
		t.Skip("set TETRA_VERIFY_WARNING_BINARY to the guarded CLI build")
	}
	t.Setenv("TETRA_VERIFY_ROOT", t.TempDir())
	t.Setenv("TETRA_VERIFY_SUBSCRIBER", "")
	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{"unqualified", []string{"run", "--mutate", "--jsonl"}, "Warning: --mutate"},
		{"own", []string{"run", "--mutate", "--own=team", "--jsonl"},
			"Mutation is limited to --own paths"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			output, err := exec.Command(binary, tc.args...).CombinedOutput()
			if err == nil || !strings.HasPrefix(string(output), tc.want) {
				t.Fatalf("first CLI output = %q; error=%v", output, err)
			}
		})
	}
}
