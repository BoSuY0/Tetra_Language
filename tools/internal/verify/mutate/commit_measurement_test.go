//go:build linux

package mutate

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"tetra_language/tools/internal/verify/slot"
)

// This opt-in measurement reconstructs small packages from read-only Git
// objects. It is separate from the portable behavior tests.
func TestRealCommitMutationMeasurements(t *testing.T) {
	if os.Getenv("TETRA_MUTATION_REAL_SAMPLE") != "1" {
		t.Skip("set TETRA_MUTATION_REAL_SAMPLE=1 for the historical measurement")
	}
	cases := []struct {
		commit, path, pkg, test string
		lines                   []int
		inputs                  []string
	}{
		{"80cb12f6", "tools/internal/islandsdebugcontract/overflow.go",
			"./tools/internal/islandsdebugcontract", "TestValidateOverflowCaseAcceptsLiveTrap",
			[]int{29, 35}, []string{"tools/internal/islandsdebugcontract"}},
		{"56a23324", "internal/strictjson/strictjson.go", "./internal/strictjson",
			"TestDecodeExtensibleUseNumberPreservesUnknownFieldsAndExactNumbers",
			[]int{197, 201}, []string{"internal/strictjson"}},
		{"3a37a635", "internal/outputformat/outputformat.go", "./internal/outputformat",
			"TestWriteStructuredFilesCanonicalJSONKeepsBothPayloadsEquivalent",
			[]int{178, 197}, []string{"internal/outputformat", "internal/strictjson", "internal/toon"}},
	}
	for _, tc := range cases {
		t.Run(tc.commit, func(t *testing.T) {
			options, image := historicalImage(t, tc.commit, tc.path, tc.pkg, tc.inputs)
			test := Test{Package: tc.pkg, Name: tc.test}
			options.Tests, options.Passed = []Test{test}, map[string]bool{test.ID(): true}
			options.Changes = []Change{{Path: tc.path, Lines: tc.lines}}
			start := time.Now()
			status, detail, err := runTest(context.Background(), options, image, test)
			baseline := time.Since(start)
			if err != nil || status != "passed" {
				t.Fatalf("historical baseline: %s %s %v", status, detail, err)
			}
			report, err := Run(context.Background(), options)
			if err != nil || len(report.Trials) == 0 || len(report.Trials) > 3 {
				t.Fatalf("historical mutation: %+v, %v", report, err)
			}
			counts := map[string]int{}
			for _, trial := range report.Trials {
				counts[trial.Status]++
				if trial.Screen != "not screened" || trial.RetainedAt != "" {
					t.Fatalf("unexpected trial: %+v", trial)
				}
				t.Logf("%s:%d %s %q -> %q: %s", trial.Mutant.Path, trial.Mutant.Line,
					trial.Mutant.Kind, trial.Mutant.Before, trial.Mutant.After, trial.Status)
			}
			t.Logf("%s baseline=%s added=%s generated=%d screened=0 caught=%d survived=%d invalid=%d",
				tc.commit, baseline, report.Elapsed, len(report.Trials), counts["caught"],
				counts["survived"], counts["invalid"])
		})
	}
}

func historicalImage(t *testing.T, commit, changed, pkg string, inputs []string) (Options, string) {
	t.Helper()
	options, dir := fixture(t)
	// The first source was created by fixture. A second, independently sealed
	// image contains only historical package inputs and their local dependencies.
	image := filepath.Join(dir, "historical")
	command := func(name string, args ...string) []byte {
		t.Helper()
		cmd := exec.Command(name, args...)
		cmd.Dir = options.LiveRoot
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%s %v: %v: %s", name, args, err, out)
		}
		return out
	}
	command("btrfs", "subvolume", "create", image)
	for _, scratch := range []string{".cache", ".tetra_cache"} {
		command("btrfs", "subvolume", "create", filepath.Join(image, scratch))
	}
	t.Cleanup(func() {
		err := slot.Cleanup(context.Background(), image, []string{".cache", ".tetra_cache"})
		if err != nil {
			t.Error(err)
		}
	})
	write := func(path string, raw []byte) {
		t.Helper()
		dest := filepath.Join(image, path)
		if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(dest, raw, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod", []byte("module tetra_language\n\ngo 1.25\n"))
	write("scripts/ci/verify-slot-manifest.json", []byte(`{"schema":"tetra.verify.slot-manifest.v1",`+
		`"scratch":[".cache",".tetra_cache"]}`))
	args := append([]string{"ls-tree", "-r", "--name-only", commit, "--"}, inputs...)
	paths := strings.Split(strings.TrimSpace(string(command("git", args...))), "\n")
	targetDir := strings.TrimPrefix(pkg, "./") + "/"
	for _, path := range paths {
		if !strings.HasSuffix(path, ".go") || path == changed ||
			(strings.HasSuffix(path, "_test.go") && !strings.HasPrefix(path, targetDir)) {
			continue
		}
		write(path, command("git", "show", commit+":"+path))
	}
	// Reconstruct the parent file, when it existed, then apply this commit's
	// complete replacement inside the private image before sealing it.
	parent := exec.Command("git", "show", commit+"^:"+changed)
	parent.Dir = options.LiveRoot
	if raw, err := parent.Output(); err == nil {
		write(changed, raw)
	}
	write(changed, command("git", "show", commit+":"+changed))
	command("btrfs", "property", "set", "-ts", image, "ro", "true")
	options.Source = Source{Root: image, Image: slot.Image{Sealed: true, Digest: commit}}
	return options, image
}
