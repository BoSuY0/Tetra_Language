//go:build linux

package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"golang.org/x/mod/module"
	"golang.org/x/mod/sumdb/dirhash"
	modzip "golang.org/x/mod/zip"

	"tetra_language/tools/internal/verify/testallplan"
)

func TestGoRosterPinnedDependencyProvision(t *testing.T) {
	cache := os.Getenv("TETRA_GO_ENUMERATION_TOOLCHAIN_CACHE")
	if cache == "" {
		t.Skip("set TETRA_GO_ENUMERATION_TOOLCHAIN_CACHE for the pinned Go distribution")
	}
	root, parent, _, _, _ := enumerationFixture(t)
	for _, name := range []string{"cli/internal/cmd/tetra_lsp_smoke.go",
		"compiler/driver/compiler_evidence_gates.go", "tools/internal/repocmd/validate-test-all-summary/main.go",
		"tools/internal/repocmd/validate-linux-native-targets/main.go"} {
		writeAcceptFile(t, root, name, "//go:build windows\n\npackage unused\n")
	}
	dep := module.Version{Path: "example.test/CaseDep", Version: "v1.0.0"}
	depMod := "module " + dep.Path + "\n\ngo 1.26.0\n"
	src, bundle := t.TempDir(), t.TempDir()
	const stem = "proxy/example.test/!case!dep/@v/v1.0.0"
	const metadata = "proxy/example.test/!case!dep/@v/v0.9.0"
	info := `{"Version":"v1.0.0","Time":"2026-01-01T00:00:00Z"}`
	writeAcceptFile(t, src, "go.mod", depMod)
	writeAcceptFile(t, bundle, stem+".mod", depMod)
	writeAcceptFile(t, bundle, stem+".info", info)
	writeAcceptFile(t, bundle, metadata+".mod", depMod)
	writeAcceptFile(t, bundle, metadata+".zip", "unlisted bytes")
	zipPath := filepath.Join(bundle, stem+".zip")
	writeZip := func(code string) {
		t.Helper()
		writeAcceptFile(t, src, "dep.go", "package rosterdep\nconst Value = "+code+"\n")
		f, err := os.Create(zipPath)
		if err != nil {
			t.Fatal(err)
		}
		err = modzip.CreateFromDir(f, dep, src)
		if closeErr := f.Close(); err != nil || closeErr != nil {
			t.Fatalf("write module zip: %v / %v", err, closeErr)
		}
	}
	writeZip("42")
	zipSum, err := dirhash.HashZip(zipPath, dirhash.Hash1)
	if err != nil {
		t.Fatal(err)
	}
	modSum, err := dirhash.Hash1([]string{"go.mod"}, func(string) (io.ReadCloser, error) {
		return io.NopCloser(strings.NewReader(depMod)), nil
	})
	if err != nil {
		t.Fatal(err)
	}
	compilerMod := "module example.test/compiler\n\ngo 1.26.0\nrequire " +
		dep.Path + " " + dep.Version + "\n"
	writeAcceptFile(t, root, "compiler/go.mod", compilerMod)
	writeAcceptFile(t, root, "compiler/go.sum", fmt.Sprintf("%s %s %s\n%s %s/go.mod %s\n",
		dep.Path, dep.Version, zipSum, dep.Path, dep.Version, modSum))
	writeAcceptFile(t, root, "go.work.sum", fmt.Sprintf("%s v0.9.0/go.mod %s\n", dep.Path, modSum))
	writeAcceptFile(t, root, "compiler/core/import.go",
		"package core\nimport \""+dep.Path+"\"\nconst value = rosterdep.Value\n")
	approved := quickCommit(t, root, parent)
	pinInputs := func(t *testing.T, approved string, p *goRosterProvision) {
		t.Helper()
		contract, err := readFullContract(t.Context(), root, approved)
		if err != nil {
			t.Fatal(err)
		}
		modules, err := readRosterModules(t.Context(), root, contract.ApprovedTree)
		if err != nil {
			t.Fatal(err)
		}
		p.Commit, p.Tree = approved, contract.ApprovedTree
		p.Profile, p.Platform = contract.Profile, contract.Platform
		p.Revisions = goProvisionRevisions(rosterTreeIndex(contract.treeEntries), modules)
	}
	digest := func(raw []byte) string { return fmt.Sprintf("%x", sha256.Sum256(raw)) }
	read := func(file string) []byte {
		t.Helper()
		raw, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	original := goRosterProvision{
		Schema: goRosterProvisionSchema, Mode: goRosterProvisionMode,
		Toolchain: "go1.26.5", ToolchainSHA: fullToolchainArchiveSHA256,
		Modules: []goRosterProvisionMod{
			{Path: dep.Path, Version: dep.Version, Mod: digest([]byte(depMod)),
				Info: digest([]byte(info)), Zip: digest(read(zipPath))},
			{Path: dep.Path, Version: "v0.9.0", Mod: digest([]byte(depMod))},
		},
	}
	pinInputs(t, approved, &original)
	t.Setenv("GOPROXY", "https://example.invalid")
	t.Setenv("GOMODCACHE", filepath.Join(bundle, "ambient"))
	manifest := filepath.Join(bundle, "manifest.json")
	for _, tc := range []struct {
		name, refusal string
	}{
		{"bound", ""},
		{"partial archive", "invalid or duplicate dependency manifest record"},
		{"wrong tree", "does not bind the exact canonical Go inputs"},
		{"module sums omitted", "does not bind the exact canonical Go inputs"},
		{"wrong toolchain", "does not bind the exact canonical Go inputs"},
		{"wrong mode", "does not bind the exact canonical Go inputs"},
		{"raw manifest drift", "differs from the independently expected bytes"},
		{"duplicate", "invalid or duplicate dependency manifest record"},
		{"nonliteral version", "invalid or duplicate dependency manifest record"},
		{"main module", "invalid or duplicate dependency manifest record"},
		{"unsafe layout", "no regular dependency input"},
		{"module bytes drift", "differs from its pinned bytes"},
		{"wrong module checksum", "differs from the committed Go checksum"},
		{"wrong archive checksum", "checksum mismatch"},
		{"missing relevant archive", "Go listing for"},
		{"wrong replacement", "does not support this Go replacement"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := original
			p.Modules = slices.Clone(original.Modules)
			item := &p.Modules[0]
			revision := approved
			switch tc.name {
			case "partial archive":
				item.Info = ""
			case "wrong tree":
				p.Tree = strings.Repeat("0", len(p.Tree))
			case "module sums omitted":
				pinInputs(t, approved, &p)
				delete(p.Revisions, "compiler/go.sum")
			case "wrong toolchain":
				p.Toolchain = "go1.26.5+auto"
			case "wrong mode":
				p.Mode = "go-test"
			case "duplicate":
				p.Modules = append(p.Modules, *item)
			case "nonliteral version":
				item.Version = "latest"
			case "main module":
				item.Path = "example.test/compiler"
			case "unsafe layout":
				name := filepath.Join(bundle, stem+".mod")
				if err := os.Rename(name, name+".copy"); err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() {
					if err := os.Rename(name+".copy", name); err != nil {
						t.Error(err)
					}
				})
				if err := os.Symlink(filepath.Base(name)+".copy", name); err != nil {
					t.Fatal(err)
				}
			case "module bytes drift", "wrong module checksum":
				changed := depMod + "\n// changed\n"
				writeAcceptFile(t, bundle, stem+".mod", changed)
				t.Cleanup(func() { writeAcceptFile(t, bundle, stem+".mod", depMod) })
				if tc.name == "wrong module checksum" {
					item.Mod = digest([]byte(changed))
				}
			case "wrong archive checksum":
				writeZip("99")
				t.Cleanup(func() { writeZip("42") })
				item.Zip = digest(read(zipPath))
			case "missing relevant archive":
				item.Info, item.Zip = "", ""
			case "wrong replacement":
				writeAcceptFile(t, root, "compiler/go.mod", compilerMod+"replace "+dep.Path+" => ../tools\n")
				revision = quickCommit(t, root, approved)
				pinInputs(t, revision, &p)
			}
			raw, err := json.Marshal(p)
			if err != nil {
				t.Fatal(err)
			}
			sha := digest(raw)
			if tc.name == "raw manifest drift" {
				raw = append(raw, '\n')
			}
			writeAcceptFile(t, bundle, filepath.Base(manifest), string(raw))
			var out, diagnostic bytes.Buffer
			var scratch string
			var commands []string
			run := func(ctx context.Context, dir string, env []string, argv ...string) ([]byte, error) {
				t.Helper()
				scratch = filepath.Dir(dir)
				proxy, err := url.Parse(environmentValue(env, "GOPROXY"))
				if err != nil || proxy.Scheme != "file" || proxy.Host != "" ||
					proxy.Path != filepath.Join(scratch, "proxy") ||
					environmentValue(env, "GOMODCACHE") != filepath.Join(scratch, "gomodcache") ||
					environmentValue(env, "GOSUMDB") != "off" || environmentValue(env, "GOVCS") != "*:off" ||
					strings.Contains(environmentValue(env, "GOPROXY"), "example.invalid") {
					t.Fatalf("nonprivate Go environment: %q / %v", proxy, err)
				}
				mode, err := os.Stat(proxy.Path)
				if err != nil || mode.Mode().Perm() != 0o500 {
					t.Fatalf("Go ran with a mutable proxy: %v", err)
				}
				staged := filepath.Join(scratch, metadata)
				if string(read(staged+".mod")) != depMod {
					t.Fatal("missing metadata-only provision")
				}
				if _, err := os.Lstat(staged + ".zip"); !os.IsNotExist(err) {
					t.Fatalf("copied an unlisted provider file: %v", err)
				}
				commands = append(commands, argv[1])
				download := []string{"mod", "download", "-json", dep.String()}
				if argv[1] == "mod" && !slices.Equal(argv[1:], download) {
					t.Fatalf("not an exact archive download: %v", argv)
				}
				return runDraftGo(ctx, dir, env, argv...)
			}
			args := []string{"--approved", revision, "--toolchain-cache", cache,
				"--dependency-manifest", manifest, "--dependency-manifest-sha256", sha}
			rc := enumerateGoRoster(root, args, &out, &diagnostic, run)
			if scratch != "" {
				if _, err := os.Stat(scratch); !os.IsNotExist(err) {
					t.Fatalf("private cache/proxy was not removed: %v", err)
				}
			}
			if tc.refusal != "" {
				if rc != 2 || out.Len() != 0 || !strings.Contains(diagnostic.String(), tc.refusal) {
					t.Fatalf("wanted %q; got %d: %s %s", tc.refusal, rc, &out, &diagnostic)
				}
				return
			}
			if rc != 0 || !strings.Contains(diagnostic.String(), sha+" (input, not roster approval)") ||
				!slices.Equal(commands, []string{"env", "mod", "list", "list", "list", "list"}) {
				t.Fatalf("provisioned listing: %d %s commands=%v", rc, &diagnostic, commands)
			}
			var proposal testallplan.GoRosterEnumeration
			if err := json.Unmarshal(out.Bytes(), &proposal); err != nil || len(proposal.Expansions) != 4 {
				t.Fatalf("canonical metadata proposal: %+v %v", proposal, err)
			}
		})
	}
}

func TestGoRosterDependencyProvisionNeedsBothPins(t *testing.T) {
	sha := strings.Repeat("a", 64)
	for _, flags := range [][]string{
		{"--dependency-manifest", "/manifest.json"},
		{"--dependency-manifest-sha256", sha},
		{"--dependency-manifest=", "--dependency-manifest-sha256="},
		{"--dependency-manifest", "../manifest.json", "--dependency-manifest-sha256", sha},
	} {
		var out, diagnostic bytes.Buffer
		args := []string{"--approved", strings.Repeat("a", 40), "--toolchain-cache", "/toolchain"}
		rc := enumerateGoRoster("", append(args, flags...), &out, &diagnostic, nil)
		if rc != 4 || out.Len() != 0 ||
			!strings.Contains(diagnostic.String(), "dependency provision requires") {
			t.Fatalf("accepted incomplete manifest pin for %q: %d %s %s", flags, rc, &out, &diagnostic)
		}
	}
}
