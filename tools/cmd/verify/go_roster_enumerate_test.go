//go:build linux

package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"tetra_language/tools/internal/verify/testallplan"
)

func TestEmitGoRosterEnumeration(t *testing.T) {
	cache := os.Getenv("TETRA_GO_ENUMERATION_TOOLCHAIN_CACHE")
	suffix := strings.TrimSuffix(fullToolchainPrefix, "/")
	if cache == "" && strings.HasSuffix(runtime.GOROOT(), suffix) {
		cache = filepath.Dir(filepath.Dir(runtime.GOROOT()))
	}
	if cache == "" {
		t.Skip("set TETRA_GO_ENUMERATION_TOOLCHAIN_CACHE for the pinned Go archive and installation")
	}
	root, prev, _, draft, _ := enumerationFixture(t)
	for _, name := range []string{"cli/internal/cmd/tetra_lsp_smoke.go",
		"compiler/driver/compiler_evidence_gates.go", "tools/internal/repocmd/validate-test-all-summary/main.go",
		"tools/internal/repocmd/validate-linux-native-targets/main.go",
		"tools/internal/repocmd/validate-test-report/main.go",
		"tools/internal/repocmd/validate-test-report/source.go"} {
		writeAcceptFile(t, root, name, "//go:build windows\n\npackage unused\n")
	}
	const external = "lib/external_test.go"
	writeAcceptFile(t, root, external, `package lib_test
import "testing"
func TestExternal(t *testing.T) {}
`)
	const cli = "cli/cmd/tetra/main.go"
	writeAcceptFile(t, root, cli, `package main
func init() { panic("metadata listing must not execute init") }
func main() {}
`)
	const executable = "compiler/core/b.go"
	if err := os.Chmod(filepath.Join(root, executable), 0o755); err != nil {
		t.Fatal(err)
	}
	approved := quickCommit(t, root, prev)
	tree, manifest, err := fullCommitTree(t.Context(), root, approved)
	if err != nil {
		t.Fatal(err)
	}
	entries := rosterTreeIndex(manifest.Entries)
	pin := func(name string) testallplan.GoRosterInput {
		return testallplan.GoRosterInput{
			Revision: testallplan.Revision{Path: name, OID: entries[name].OID},
			Mode:     entries[name].Mode,
		}
	}
	draft.Tree, draft.ApprovedTree = tree, tree
	for i := range draft.Packages {
		pkg := &draft.Packages[i]
		if pkg.Directory == "lib" {
			pkg.Files = append(pkg.Files, pin(external))
			pkg.Cases = append(pkg.Cases, testallplan.GoRosterCase{
				Name: "TestExternal", Assertion: external,
			})
		}
		for j := range pkg.Files {
			pkg.Files[j] = pin(pkg.Files[j].Path)
		}
	}
	writeAcceptFile(t, root, "tools/utility.go", "dirty source must never be read\n")
	writeAcceptFile(t, root, "tools/untracked.go", "untracked source must never be read\n")
	t.Setenv("GOFLAGS", "-tags=windows")
	t.Setenv("GOTOOLCHAIN", "go1.27.0+auto")
	expectedPatterns := []string{"./...", "./compiler/...", "./cli/...", "./tools/..."}
	var listArgs [][]string
	var firstList []byte
	var staged string
	run := func(ctx context.Context, dir string, env []string, argv ...string) ([]byte, error) {
		t.Helper()
		jobChecks := map[string]string{
			"GOTOOLCHAIN": "local", "GOFLAGS": "", "GOPROXY": "off", "GOSUMDB": "off",
			"GOENV": "off", "GOVCS": "*:off", "GOWORK": "auto",
		}
		for key, want := range jobChecks {
			if got := environmentValue(env, key); got != want {
				t.Fatalf("spawned %s=%q, want %q", key, got, want)
			}
		}
		if argv[0] != filepath.Join(cache, fullToolchainPrefix, "bin/go") ||
			!strings.HasPrefix(dir, filepath.Join(root, ".cache")+string(filepath.Separator)) {
			t.Fatalf("unexpected execution boundary: %q in %q", argv, dir)
		}
		info, err := os.Stat(dir)
		if err != nil || info.Mode().Perm() != 0o500 {
			t.Fatalf("source root is not sealed: %v, %v", info, err)
		}
		staged = dir
		var stdout []byte
		if argv[1] != "env" && argv[1] != "list" {
			t.Fatalf("unexpected Go invocation %q", argv)
		}
		stdout, err = runDraftGo(ctx, dir, env, argv...)
		if argv[1] == "list" {
			listArgs = append(listArgs, slices.Clone(argv[1:]))
			if len(listArgs) == 1 {
				firstList = bytes.Clone(stdout)
			}
		}
		t.Logf("actual %v: %d stdout bytes", argv[1:], len(stdout))
		return stdout, err
	}
	args := []string{"--approved", approved, "--toolchain-cache", cache}
	var out, diagnostic bytes.Buffer
	if code := enumerateGoRoster(root, args, &out, &diagnostic, run); code != 0 {
		t.Fatalf("enumeration exit %d: %s", code, &diagnostic)
	}
	if len(listArgs) != len(expectedPatterns) {
		t.Fatalf("Go list invocations: %q", listArgs)
	}
	for i, pattern := range expectedPatterns {
		if !slices.Equal(listArgs[i], []string{"list", goEnumerationListFields, pattern}) {
			t.Fatalf("Go list argv %d: %q", i, listArgs[i])
		}
	}
	if _, err := os.Stat(staged); !os.IsNotExist(err) {
		t.Fatalf("source staging not cleaned: %v", err)
	}
	var proposal testallplan.GoRosterEnumeration
	if err := json.Unmarshal(out.Bytes(), &proposal); err != nil {
		t.Fatal(err)
	}
	if proposal.Schema != testallplan.GoRosterEnumerationSchema ||
		proposal.Tree != tree || proposal.ApprovedTree != tree ||
		!maps.Equal(proposal.Environment, canonicalGoRosterEnv()) ||
		proposal.Unresolved == nil || len(proposal.Unresolved) != 0 {
		t.Fatalf("wrong proposal identity: %+v", proposal)
	}
	var actualSources, packages []string
	for i, expansion := range proposal.Expansions {
		if expansion.Pattern != expectedPatterns[i] || expansion.Errors == nil ||
			len(expansion.Errors) != 0 {
			t.Fatalf("unexpected expansion: %+v", expansion)
		}
		for _, pkg := range expansion.Packages {
			packages = append(packages, pkg.ImportPath)
			for _, file := range pkg.Files {
				if file != pin(file.Path) {
					t.Fatalf("source pin mismatch for %q", file.Path)
				}
				actualSources = append(actualSources, file.Path)
			}
		}
	}
	slices.Sort(actualSources)
	actualSources = slices.Compact(actualSources)
	if !slices.Equal(actualSources, []string{"cli/cmd/tetra/main.go", "compiler/core/a.go",
		"compiler/core/b.go", "lib/arithmetic.go", "lib/arithmetic_test.go", external,
		"root.go", "tools/utility.go"}) ||
		pin(executable).Mode != "100755" {
		t.Fatalf("unexpected sources: %v", actualSources)
	}
	t.Logf("resolved packages: %v; verified active source pins: %v", packages, actualSources)
	t.Run("unchanged_checker_round_trip", func(t *testing.T) {
		digest := fmt.Sprintf("%x", sha256.Sum256(out.Bytes()))
		if diagnostic.String() != "proposal sha256: "+digest+" (not approval)\n" {
			t.Fatalf("wrong proposal message: %s", &diagnostic)
		}
		data := t.TempDir()
		draftBytes, err := json.Marshal(draft)
		if err != nil {
			t.Fatal(err)
		}
		inputs := map[string][]byte{"enumeration.json": out.Bytes(), "draft.json": draftBytes}
		for name, raw := range inputs {
			if err := os.WriteFile(filepath.Join(data, name), raw, 0o600); err != nil {
				t.Fatal(err)
			}
		}
		var summary, diag bytes.Buffer
		rc := reconcileGoRoster(root, []string{
			"--approved", approved, "--head", approved,
			"--enumeration", filepath.Join(data, "enumeration.json"), "--enumeration-sha256", digest,
			"--draft", filepath.Join(data, "draft.json"),
		}, &summary, &diag)
		if rc != 0 || !strings.Contains(summary.String(), "Matched 5 packages (4 build-only)") {
			t.Fatalf("checker exit %d: stdout=%q stderr=%q", rc, &summary, &diag)
		}
	})
	refuses := func(t *testing.T, selected, cache, want string, runner goEnumerationRunner) {
		t.Helper()
		var stdout, diag bytes.Buffer
		rc := enumerateGoRoster(root, []string{"--approved", selected, "--toolchain-cache", cache},
			&stdout, &diag, runner)
		if rc != 2 || stdout.Len() != 0 || !strings.Contains(diag.String(), want) {
			t.Fatalf("exit %d: stdout=%q stderr=%q; want %q", rc, &stdout, &diag, want)
		}
	}
	noGo := func(_ context.Context, _ string, _ []string, argv ...string) ([]byte, error) {
		t.Fatalf("refused input reached Go: %q", argv)
		return nil, nil
	}
	t.Run("untrusted_toolchain_archive", func(t *testing.T) {
		fake := t.TempDir()
		if err := os.MkdirAll(filepath.Join(fake, fullToolchainPrefix), 0o700); err != nil {
			t.Fatal(err)
		}
		writeAcceptFile(t, fake, fullToolchainArchive, "not the pinned distribution\n")
		refuses(t, approved, fake, "archive digest differs", noGo)
	})
	t.Run("reported_go_version_drift", func(t *testing.T) {
		refuses(t, approved, cache, "observed Go GOVERSION", func(
			ctx context.Context, dir string, env []string, argv ...string,
		) ([]byte, error) {
			if argv[1] != "env" {
				t.Fatalf("wrong Go version reached package discovery: %q", argv)
			}
			raw, err := runDraftGo(ctx, dir, env, argv...)
			return bytes.Replace(raw, []byte(`"GOVERSION": "go1.26.5"`),
				[]byte(`"GOVERSION": "go1.27.0"`), 1), err
		})
	})
	modules, err := readRosterModules(t.Context(), root, tree)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, diagnostic string
		edit             func([]byte) []byte
	}{
		{"partial Go list stdout", "partial Go list stdout", func(raw []byte) []byte {
			return append(raw, '\n', '{')
		}},
		{"cross-root package", "outside staged tree", func(raw []byte) []byte {
			return bytes.Replace(raw, []byte(staged), []byte("/unrelated/image"), 1)
		}},
		{"external module", "unsupported module", func(raw []byte) []byte {
			return bytes.Replace(raw, []byte(`"Main": true`), []byte(`"Main": false`), 1)
		}},
		{"dependency discovery error", "incomplete or mismatched", func(raw []byte) []byte {
			return append([]byte(`{"DepsErrors":[{"Err":"unavailable"}],`), raw[1:]...)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			edited := tc.edit(bytes.Clone(firstList))
			if bytes.Equal(edited, firstList) {
				t.Fatal("refusal control did not change recorded stdout")
			}
			if _, err := decodeGoEnumeration(edited, staged, "./...", entries, modules); err == nil ||
				!strings.Contains(err.Error(), tc.diagnostic) {
				t.Fatalf("wrong refusal: %v", err)
			}
		})
	}
	for name, edit := range map[string]func(){
		"tracked_symlink": func() {
			if err := os.Symlink("../root.go", filepath.Join(root, "tools/link.go")); err != nil {
				t.Fatal(err)
			}
		},
		"vendor_layout": func() { writeAcceptFile(t, root, "vendor/modules.txt", "unsupported\n") },
	} {
		t.Run(name, func(t *testing.T) {
			edit()
			changed := quickCommit(t, root, approved)
			refuses(t, changed, cache, "unsupported Go enumeration layout", noGo)
			if name == "tracked_symlink" {
				if err := os.Remove(filepath.Join(root, "tools/link.go")); err != nil {
					t.Fatal(err)
				}
			}
			if name == "vendor_layout" {
				if err := os.Remove(filepath.Join(root, "vendor/modules.txt")); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
	t.Run("archive_export_omission", func(t *testing.T) {
		writeAcceptFile(t, root, ".gitattributes", "/compiler/core/b.go export-ignore\n")
		changed := quickCommit(t, root, approved)
		refuses(t, changed, cache, "Git archive omitted tracked inputs", noGo)
	})
	t.Run("actual_go_list_failure", func(t *testing.T) {
		if err := os.Remove(filepath.Join(root, ".gitattributes")); err != nil {
			t.Fatal(err)
		}
		if err := os.Remove(filepath.Join(root, "tools/untracked.go")); err != nil {
			t.Fatal(err)
		}
		writeAcceptFile(t, root, "tools/utility.go", "package tools\n")
		writeAcceptFile(t, root, "compiler/core/bad.go", "package conflicting\n")
		changed := quickCommit(t, root, approved)
		refuses(t, changed, cache, "found packages", runDraftGo)
	})
}
