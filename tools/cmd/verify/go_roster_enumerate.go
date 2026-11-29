//go:build linux

package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"maps"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"tetra_language/internal/strictjson"
	verifyfull "tetra_language/tools/internal/verify/full"
	"tetra_language/tools/internal/verify/testallplan"
)

type goEnumerationRunner func(context.Context, string, []string, ...string) ([]byte, error)

func enumerateGoRoster(
	root string, args []string, out, diagnostic io.Writer, run goEnumerationRunner,
) int {
	flags := flag.NewFlagSet("enumerate-go-roster", flag.ContinueOnError)
	flags.SetOutput(diagnostic)
	approved := flags.String("approved", "", "independently selected exact Git commit")
	cache := flags.String("toolchain-cache", "", "absolute Go cache with pinned toolchain and archive")
	manifest := flags.String("dependency-manifest", "", "absolute reviewed dependency manifest path")
	manifestSHA := flags.String("dependency-manifest-sha256", "", "independent manifest SHA-256")
	if err := flags.Parse(args); err != nil || flags.NArg() != 0 ||
		!fullObjectID.MatchString(*approved) || !filepath.IsAbs(*cache) {
		fmt.Fprintln(diagnostic, "enumerate-go-roster requires --approved SHA --toolchain-cache DIR")
		return 4
	}
	var provision goRosterProvisionPin
	hasProvision := false
	flags.Visit(func(f *flag.Flag) {
		if f.Name == "dependency-manifest" || f.Name == "dependency-manifest-sha256" {
			hasProvision = true
		}
	})
	if hasProvision {
		provision = goRosterProvisionPin{*manifest, *manifestSHA}
		if !filepath.IsAbs(provision.path) || filepath.Clean(provision.path) != provision.path ||
			!goRosterDigest.MatchString(provision.sha) {
			fmt.Fprintln(diagnostic, "dependency provision requires an absolute --dependency-manifest "+
				"and --dependency-manifest-sha256")
			return 4
		}
	}
	ctx := context.Background()
	enumeration, err := collectGoEnumeration(ctx, root, *approved, *cache, provision, run)
	if err != nil {
		fmt.Fprintln(diagnostic, "Go enumeration proposal unavailable:", err)
		return 2
	}
	if provision.path != "" {
		fmt.Fprintf(diagnostic, "dependency manifest sha256: %s (input, not roster approval)\n",
			provision.sha)
	}
	raw, err := json.MarshalIndent(enumeration, "", "  ")
	if err == nil {
		raw = append(raw, '\n')
		if len(raw) > strictjson.DefaultLimits().MaxInputBytes {
			err = fmt.Errorf("enumeration exceeds the checker input limit")
		} else {
			_, err = out.Write(raw)
		}
	}
	if err != nil {
		fmt.Fprintln(diagnostic, "write Go enumeration proposal:", err)
		return 2
	}
	fmt.Fprintf(diagnostic, "proposal sha256: %x (not approval)\n", sha256.Sum256(raw))
	return 0
}

func collectGoEnumeration(
	ctx context.Context, root, approved, toolchainCache string, pin goRosterProvisionPin,
	run goEnumerationRunner,
) (testallplan.GoRosterEnumeration, error) {
	empty := testallplan.GoRosterEnumeration{}
	if runtime.GOARCH != "amd64" {
		return empty, fmt.Errorf("enumeration requires a native Linux amd64 toolchain")
	}
	contract, err := readFullContract(ctx, root, approved)
	if err != nil {
		return empty, err
	}
	tree := contract.ApprovedTree
	script, err := gitRead(ctx, root, nil, "show", tree+":"+fullRepoGate)
	if err != nil {
		return empty, err
	}
	patterns, err := goEnumerationPatterns(script)
	if err != nil {
		return empty, err
	}
	modulePatterns := make(map[string]string, len(patterns))
	for _, pattern := range patterns {
		dir := "."
		if pattern != "./..." {
			dir = strings.TrimSuffix(strings.TrimPrefix(pattern, "./"), "/...")
		}
		modulePatterns[dir] = pattern
	}
	entries := rosterTreeIndex(contract.treeEntries)
	modules, err := readRosterModules(ctx, root, tree)
	if err != nil {
		return empty, err
	}
	hasProvision := pin.path != ""
	if err := checkGoEnumerationLayout(
		ctx, root, modules, modulePatterns, entries, hasProvision,
	); err != nil {
		return empty, err
	}
	var provision *goRosterProvision
	if hasProvision {
		provision, err = readGoRosterProvision(pin, contract, modules, entries)
		if err != nil {
			return empty, err
		}
		defer provision.bundle.Close()
	}
	goRoot := filepath.Join(toolchainCache, fullToolchainPrefix)
	if resolved, err := filepath.EvalSymlinks(goRoot); err != nil || resolved != goRoot {
		return empty, fmt.Errorf("pinned Go toolchain root is unavailable or contains symlinks")
	}
	archive := filepath.Join(toolchainCache, fullToolchainArchive)
	if err := verifyFullToolchain(ctx, goRoot, archive, fullToolchainArchiveSHA256); err != nil {
		return empty, fmt.Errorf("verify pinned Go toolchain: %w", err)
	}
	scratchParent, err := filepath.Abs(filepath.Join(root, ".cache"))
	if err != nil {
		return empty, err
	}
	if err := os.MkdirAll(scratchParent, 0o700); err != nil {
		return empty, err
	}
	if resolved, err := filepath.EvalSymlinks(scratchParent); err != nil || resolved != scratchParent {
		return empty, fmt.Errorf("Go enumeration scratch path contains symlinks")
	}
	scratch, err := os.MkdirTemp(scratchParent, "enumerate-go-roster-")
	if err != nil {
		return empty, err
	}
	image := filepath.Join(scratch, "source")
	proxy := filepath.Join(scratch, "proxy")
	defer func() {
		_ = setEnumerationTreePermissions(image, 0o700)
		if provision != nil {
			_ = setEnumerationTreePermissions(proxy, 0o700)
			_ = setEnumerationTreePermissions(filepath.Join(scratch, "gomodcache"), 0o700)
		}
		_ = os.RemoveAll(scratch)
	}()
	if err := stageGoEnumerationTree(ctx, root, tree, image, entries); err != nil {
		return empty, err
	}
	if err := setEnumerationTreePermissions(image, 0o500); err != nil {
		return empty, err
	}
	expectedEnv := canonicalGoRosterEnv()
	jobEnv := maps.Clone(expectedEnv)
	jobEnv["GOTOOLCHAIN"] = "local"
	jobEnv["GOROOT"], jobEnv["PATH"] = goRoot, filepath.Join(goRoot, "bin")
	jobEnv["GOPROXY"], jobEnv["GOSUMDB"], jobEnv["GOVCS"] = "off", "off", "*:off"
	var archives []goProvisionArchive
	if provision != nil {
		archives, err = provision.stage(ctx, image, proxy, modules)
		if err != nil {
			return empty, err
		}
		jobEnv["GOPROXY"] = goProvisionProxyURL(proxy)
	}
	jobEnv["GOTELEMETRY"] = "off"
	for _, key := range []string{"HOME", "GOPATH", "GOMODCACHE", "GOCACHE", "GOTMPDIR"} {
		jobEnv[key] = filepath.Join(scratch, strings.ToLower(key))
		if err := os.Mkdir(jobEnv[key], 0o700); err != nil {
			return empty, err
		}
	}
	jobEnv["TMPDIR"] = jobEnv["GOTMPDIR"]
	binary := filepath.Join(goRoot, "bin", "go")
	env := envWith(nil, jobEnv)
	profile, err := observeGoEnumerationEnv(ctx, image, binary, env, expectedEnv, run)
	if err != nil {
		return empty, err
	}
	if err := downloadGoProvisionArchives(ctx, image, binary, env, archives, run); err != nil {
		return empty, err
	}
	proposal := testallplan.GoRosterEnumeration{
		Schema: testallplan.GoRosterEnumerationSchema, ApprovedTree: tree, Tree: tree,
		Profile: contract.Profile, Platform: contract.Platform, Environment: profile,
		Unresolved: []string{},
	}
	for _, pattern := range patterns {
		raw, err := run(ctx, image, env, binary, "list", goEnumerationListFields, pattern)
		if err != nil {
			return empty, fmt.Errorf("Go listing for %q: %w", pattern, err)
		}
		expansion, err := decodeGoEnumeration(raw, image, pattern, entries, modules)
		if err != nil {
			return empty, fmt.Errorf("Go listing for %q: %w", pattern, err)
		}
		proposal.Expansions = append(proposal.Expansions, expansion)
	}
	_, err = goEnumerationUniverse(proposal.Expansions, entries, modules, modulePatterns)
	if err != nil {
		return empty, err
	}
	return proposal, nil
}

func observeGoEnumerationEnv(
	ctx context.Context, image, binary string, env []string, expected map[string]string,
	run goEnumerationRunner,
) (map[string]string, error) {
	keys := []string{"GOOS", "GOARCH", "GOAMD64", "CGO_ENABLED", "GOEXPERIMENT", "GOFLAGS", "GOENV",
		"GOVERSION", "GOTOOLCHAIN", "GOROOT", "GOWORK", "GOPROXY", "GOSUMDB", "GOVCS", "GOMODCACHE"}
	args := append([]string{binary, "env", "-json"}, keys...)
	raw, err := run(ctx, image, env, args...)
	if err != nil {
		return nil, err
	}
	var observed map[string]string
	if err := strictjson.Decode(raw, &observed, strictjson.DefaultLimits()); err != nil {
		return nil, err
	}
	snapshot := maps.Clone(expected)
	for _, key := range keys {
		want, roKey := expected[key], key
		switch key {
		case "GOENV":
			want, roKey = "", ""
		case "GOVERSION":
			want, roKey = expected["GOTOOLCHAIN"], "GOTOOLCHAIN"
		case "GOWORK":
			want, roKey = filepath.Join(image, "go.work"), ""
		case "GOROOT", "GOTOOLCHAIN", "GOPROXY", "GOSUMDB", "GOVCS", "GOMODCACHE":
			want, roKey = environmentValue(env, key), ""
		}
		if value, ok := observed[key]; !ok || value != want {
			return nil, fmt.Errorf("observed Go %s does not match the pinned enumeration profile", key)
		} else if roKey != "" {
			snapshot[roKey] = value
		}
	}
	return snapshot, nil
}

const goEnumerationListFields = "-json=Dir,ImportPath,Module,Match,GoFiles,CgoFiles," +
	"TestGoFiles,XTestGoFiles,Incomplete,Error,DepsErrors"

type goEnumerationListedPackage struct {
	Dir, ImportPath                              string
	Match                                        []string
	GoFiles, CgoFiles, TestGoFiles, XTestGoFiles []string
	Incomplete                                   bool
	Error                                        json.RawMessage
	DepsErrors                                   []json.RawMessage
	Module                                       *struct {
		Path, Dir, GoMod, Version string
		Main                      bool
		Replace                   json.RawMessage
	}
}

func decodeGoEnumeration(
	raw []byte, image, pattern string, entries map[string]verifyfull.TreeEntry,
	modules map[string]string,
) (testallplan.GoPatternExpansion, error) {
	expansion := testallplan.GoPatternExpansion{Pattern: pattern, Errors: []string{}}
	limits := strictjson.DefaultLimits()
	if len(raw) > limits.MaxInputBytes {
		return expansion, fmt.Errorf("Go listing exceeds the input limit")
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	for {
		var frame json.RawMessage
		if err := dec.Decode(&frame); err == io.EOF {
			break
		} else if err != nil {
			return expansion, fmt.Errorf("partial Go list stdout: %w", err)
		}
		var row goEnumerationListedPackage
		if err := strictjson.DecodeExtensible(frame, &row, limits); err != nil {
			return expansion, err
		}
		if row.Incomplete || len(row.Error) != 0 || len(row.DepsErrors) != 0 ||
			!slices.Equal(row.Match, []string{pattern}) || len(row.CgoFiles) != 0 {
			return expansion, fmt.Errorf("incomplete or mismatched Go list package %q", row.ImportPath)
		}
		rel, err := filepath.Rel(image, row.Dir)
		dir := filepath.ToSlash(rel)
		if err != nil || !rosterPath(dir) || row.Dir != filepath.Join(image, dir) {
			return expansion, fmt.Errorf("Go list resolved package outside staged tree: %q", row.Dir)
		}
		mod := dir
		for mod != "." && modules[mod] == "" {
			mod = path.Dir(mod)
		}
		modDir := filepath.Join(image, mod)
		m := row.Module
		if m == nil || !m.Main || m.Version != "" || len(m.Replace) != 0 ||
			m.Path != modules[mod] || m.Dir != modDir || m.GoMod != filepath.Join(modDir, "go.mod") {
			return expansion, fmt.Errorf("Go list resolved package through an unsupported module: %q",
				row.ImportPath)
		}
		pkg := testallplan.GoEnumeratedPackage{Directory: dir, ImportPath: row.ImportPath}
		for i, files := range [][]string{row.GoFiles, row.TestGoFiles, row.XTestGoFiles} {
			for _, file := range files {
				name := path.Join(dir, file)
				entry, ok := entries[name]
				if !ok || path.Base(file) != file || strings.HasSuffix(file, "_test.go") != (i != 0) {
					return expansion, fmt.Errorf("Go list selected unbound source %q", file)
				}
				pkg.Files = append(pkg.Files, testallplan.GoRosterInput{
					Revision: testallplan.Revision{Path: name, OID: entry.OID}, Mode: entry.Mode,
				})
			}
		}
		slices.SortFunc(pkg.Files, func(a, b testallplan.GoRosterInput) int {
			return strings.Compare(a.Path, b.Path)
		})
		expansion.Packages = append(expansion.Packages, pkg)
	}
	slices.SortFunc(expansion.Packages, func(a, b testallplan.GoEnumeratedPackage) int {
		return strings.Compare(a.ImportPath, b.ImportPath)
	})
	return expansion, nil
}
