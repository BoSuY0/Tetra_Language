//go:build linux

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"golang.org/x/mod/module"
	"golang.org/x/mod/sumdb/dirhash"
	modzip "golang.org/x/mod/zip"
)

func TestGoRosterOfflineDependencies(t *testing.T) {
	toolchain := os.Getenv("TETRA_GO_ENUMERATION_TOOLCHAIN_CACHE")
	suffix := strings.TrimSuffix(fullToolchainPrefix, "/")
	if toolchain == "" && strings.HasSuffix(runtime.GOROOT(), suffix) {
		toolchain = filepath.Dir(filepath.Dir(runtime.GOROOT()))
	}
	if toolchain == "" {
		t.Skip("set TETRA_GO_ENUMERATION_TOOLCHAIN_CACHE for the pinned Go distribution")
	}
	root, parent, _, _, _ := enumerationFixture(t)
	for _, name := range []string{"cli/internal/cmd/tetra_lsp_smoke.go",
		"compiler/driver/compiler_evidence_gates.go", "tools/internal/repocmd/validate-test-all-summary/main.go",
		"tools/internal/repocmd/validate-linux-native-targets/main.go"} {
		writeAcceptFile(t, root, name, "//go:build windows\n\npackage unused\n")
	}
	dep := module.Version{Path: "example.test/rosterdep", Version: "v1.0.0"}
	const depMod = "module example.test/rosterdep\n\ngo 1.26.0\n"
	src, proxy := t.TempDir(), t.TempDir()
	writeAcceptFile(t, src, "go.mod", depMod)
	stem := dep.Path + "/@v/" + dep.Version
	writeAcceptFile(t, proxy, stem+".mod", depMod)
	writeAcceptFile(t, proxy, stem+".info", `{"Version":"v1.0.0","Time":"2026-01-01T00:00:00Z"}`)
	zipName := filepath.Join(proxy, stem+".zip")
	writeZip := func(t *testing.T, code string) {
		t.Helper()
		writeAcceptFile(t, src, "dep.go", code)
		file, err := os.Create(zipName)
		if err != nil {
			t.Fatal(err)
		}
		err = modzip.CreateFromDir(file, dep, src)
		if closeErr := file.Close(); err != nil || closeErr != nil {
			t.Fatalf("write module zip: %v, %v", err, closeErr)
		}
	}
	const original = "package rosterdep\nconst Value = 42\n"
	writeZip(t, original)
	zipSum, err := dirhash.HashZip(zipName, dirhash.Hash1)
	if err != nil {
		t.Fatal(err)
	}
	modSum, err := dirhash.Hash1([]string{"go.mod"}, func(string) (io.ReadCloser, error) {
		return io.NopCloser(strings.NewReader(depMod)), nil
	})
	if err != nil {
		t.Fatal(err)
	}
	writeAcceptFile(t, root, "compiler/go.mod", "module example.test/compiler\n\ngo 1.26.0\n"+
		"require "+dep.Path+" "+dep.Version+"\n")
	writeAcceptFile(t, root, "compiler/go.sum", fmt.Sprintf("%s %s %s\n%s %s/go.mod %s\n",
		dep.Path, dep.Version, zipSum, dep.Path, dep.Version, modSum))
	writeAcceptFile(t, root, "compiler/core/import.go",
		"package core\nimport \"example.test/rosterdep\"\nconst value = rosterdep.Value\n")
	approved := quickCommit(t, root, parent)
	tree, manifest, err := fullCommitTree(t.Context(), root, approved)
	if err != nil {
		t.Fatal(err)
	}
	modules, err := readRosterModules(t.Context(), root, tree)
	if err != nil {
		t.Fatal(err)
	}
	proxyURL := (&url.URL{Scheme: "file", Path: proxy}).String()
	const pattern = "./compiler/core"
	fixtureList := func(t *testing.T) ([]byte, string, string, error) {
		t.Helper()
		temp := t.TempDir()
		goRoot := filepath.Join(toolchain, fullToolchainPrefix)
		env := canonicalGoRosterEnv()
		env["GOTOOLCHAIN"] = "local"
		env["GOROOT"], env["GOPROXY"], env["GOVCS"] = goRoot, proxyURL, "*:off"
		env["GOSUMDB"] = "sum.golang.org " + proxyURL + "/sumdb"
		env["GOTELEMETRY"] = "off"
		for _, key := range []string{"HOME", "GOPATH", "GOMODCACHE", "GOCACHE", "GOTMPDIR"} {
			env[key] = filepath.Join(temp, strings.ToLower(key))
			if err := os.Mkdir(env[key], 0o700); err != nil {
				t.Fatal(err)
			}
		}
		env["TMPDIR"] = env["GOTMPDIR"]
		writeAcceptFile(t, env["HOME"], ".config/go/telemetry/mode", "off\n")
		t.Cleanup(func() {
			if err := setEnumerationTreePermissions(env["GOMODCACHE"], 0o700); err != nil {
				t.Errorf("release fixture module cache: %v", err)
			}
		})
		cmd := exec.CommandContext(t.Context(), filepath.Join(goRoot, "bin/go"),
			"list", goEnumerationListFields, pattern)
		cmd.Dir, cmd.Env = root, envWith(nil, env)
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		stdout, err := cmd.Output()
		return stdout, stderr.String(), env["GOMODCACHE"], err
	}
	raw, diagnostic, warmedCache, err := fixtureList(t)
	if err != nil {
		t.Fatalf("offline fixture list: %v: %s", err, diagnostic)
	}
	entries := rosterTreeIndex(manifest.Entries)
	expansion, err := decodeGoEnumeration(raw, root, pattern, entries, modules)
	if err != nil || len(expansion.Packages) != 1 || len(expansion.Packages[0].Files) != 3 {
		t.Fatalf("wrong offline fixture listing: %+v, %v", expansion, err)
	}
	t.Logf("fixture-only file proxy supplied %s with committed checksums", dep)
	t.Run("empty_cache_refuses_despite_ambient_provision", func(t *testing.T) {
		t.Setenv("GOPROXY", proxyURL)
		t.Setenv("GOMODCACHE", warmedCache)
		t.Setenv("GOSUMDB", "sum.golang.org "+proxyURL+"/sumdb")
		var out, diag bytes.Buffer
		var sawDependencyError bool
		run := func(ctx context.Context, dir string, env []string, argv ...string) ([]byte, error) {
			if environmentValue(env, "GOMODCACHE") == warmedCache ||
				environmentValue(env, "GOPROXY") != "off" {
				t.Fatalf("dependency input leaked into isolated enumeration")
			}
			raw, err := runDraftGo(ctx, dir, env, argv...)
			if err == nil && argv[1] == "list" && argv[3] == "./compiler/..." {
				var row goEnumerationListedPackage
				if err := json.Unmarshal(raw, &row); err != nil || !row.Incomplete ||
					len(row.DepsErrors) == 0 || !bytes.Contains(raw, []byte(dep.Path)) ||
					!bytes.Contains(raw, []byte("module lookup disabled by GOPROXY=off")) {
					t.Fatalf("expected incomplete Go stdout for missing dependency: %v: %s", err, raw)
				}
				sawDependencyError = true
				t.Log("Go exited zero but returned Incomplete and DepsErrors")
			}
			return raw, err
		}
		rc := enumerateGoRoster(root, []string{"--approved", approved, "--toolchain-cache", toolchain},
			&out, &diag, run)
		if rc != 2 || out.Len() != 0 || !sawDependencyError ||
			!strings.Contains(diag.String(), "incomplete or mismatched Go list package") {
			t.Fatalf("producer exit %d, stdout %q, diagnostic %q", rc, &out, &diag)
		}
		t.Log(strings.Split(strings.TrimSpace(diag.String()), "\n")[0])
	})
	t.Run("changed_module_archive_fails_committed_checksum", func(t *testing.T) {
		writeZip(t, "package rosterdep\nconst Value = 99\n")
		t.Cleanup(func() { writeZip(t, original) })
		_, diagnostic, _, err := fixtureList(t)
		if err == nil || !strings.Contains(diagnostic, "checksum mismatch") {
			t.Fatalf("changed module archive accepted: %v: %s", err, diagnostic)
		}
	})
	t.Run("changed_module_metadata_fails_committed_checksum", func(t *testing.T) {
		writeAcceptFile(t, proxy, stem+".mod", depMod+"\n// bytes changed\n")
		_, diagnostic, _, err := fixtureList(t)
		if err == nil || !strings.Contains(diagnostic, "checksum mismatch") {
			t.Fatalf("changed module metadata accepted: %v: %s", err, diagnostic)
		}
	})
	if status := quickGit(t, root, "status", "--porcelain"); status != "" {
		t.Fatalf("fixture workspace was changed: %s", status)
	}
}
