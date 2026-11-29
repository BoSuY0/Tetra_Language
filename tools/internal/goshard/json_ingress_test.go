package goshard

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	verifyexec "tetra_language/tools/internal/verify/exec"
)

type ingressExecutor string

func (e ingressExecutor) Run(_ context.Context, job verifyexec.Job) (verifyexec.Outcome, error) {
	if strings.Join(job.Argv[:3], " ") != "go list -json" {
		return verifyexec.Outcome{}, fmt.Errorf("unexpected command %v", job.Argv)
	}
	_, err := fmt.Fprint(job.Stdout, string(e))
	return verifyexec.Outcome{}, err
}

func TestListPackagesAcceptsExtensionsAndRejectsMalformedJSON(t *testing.T) {
	for _, tc := range []struct {
		name, output string
		want         int
		bad          bool
	}{
		{"extension", "{\n" + `"ImportPath":"tetra_language/a","Extra":{"value":"}"}` +
			"\n}" + `{"ImportPath":"tetra_language/b"}` + "\n", 2, false},
		{"malformed", `{"ImportPath":` + "\n", 0, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			items, err := listPackages(context.Background(), t.TempDir(), []string{"./..."},
				Options{Executor: ingressExecutor(tc.output)})
			if (err != nil) != tc.bad || len(items) != tc.want {
				t.Fatalf("packages=%v err=%v", items, err)
			}
		})
	}
}

func TestShardJSONFilesAcceptExtensionsAndRejectMalformedJSON(t *testing.T) {
	for _, tc := range []struct {
		name, data string
		bad        bool
	}{
		{"extension", `{"schema":"tetra.test.go-shard.config.v1","packages":{},"extra":1}`, false},
		{"malformed", `{"schema":`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			path := filepath.Join(root, "config.json")
			if err := os.WriteFile(path, []byte(tc.data), 0o600); err != nil {
				t.Fatal(err)
			}
			var config configFile
			if err := readJSON(path, &config); (err != nil) != tc.bad {
				t.Fatalf("readJSON: %v", err)
			}
			_, err := AuditEnvironmentChanged(root, "config.json", "tetra_language/a")
			if (err != nil) != tc.bad {
				t.Fatalf("audit: %v", err)
			}
		})
	}
}

func TestPinManifestAcceptsExtensionsAndRejectsMalformedJSON(t *testing.T) {
	for _, tc := range []struct {
		name, data string
		bad        bool
	}{
		{"extension", `{"schema":"tetra.verify.slot-manifest.v1","extra":true}`, false},
		{"malformed", `{"schema":`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			dir := filepath.Join(root, "scripts/ci")
			if err := os.MkdirAll(dir, 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "verify-slot-manifest.json"),
				[]byte(tc.data), 0o600); err != nil {
				t.Fatal(err)
			}
			_, err := loadPinGroups(root, goPackage{Dir: root}, nil)
			if (err != nil) != tc.bad {
				t.Fatalf("manifest: %v", err)
			}
		})
	}
}
