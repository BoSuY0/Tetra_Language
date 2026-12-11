package cmd

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"tetra_language/cli/internal/cmd/eco"
	"tetra_language/compiler"
	ctarget "tetra_language/compiler/target"
	"tetra_language/lib"
)

// ---- project.go ----

type cliProjectContext struct {
	Found           bool
	Root            string
	CapsulePath     string
	LockPath        string
	Manifest        capsuleManifest
	Manifests       []capsuleManifest
	EntryPath       string
	SourceRoots     []string
	DependencyRoots []compiler.ModuleRoot
}

var defaultProjectSourceRoots = []string{"src", "ui", "tests", "drivers", "kernel", "game", "."}

func resolveCLIInput(input string) (string, compiler.WorldOptions, *cliProjectContext, error) {
	return defaultCLI().resolveCLIInput(input)
}

func (cli cliInvocation) resolveCLIInput(
	input string,
) (string, compiler.WorldOptions, *cliProjectContext, error) {
	input = cli.path(input)
	start := input
	if start == "" {
		start = cli.workDir
	}
	startDir, err := cliProjectStartDir(start)
	if err != nil {
		return "", compiler.WorldOptions{}, nil, err
	}
	ctx, err := discoverCLIProject(startDir)
	if err != nil {
		return "", compiler.WorldOptions{}, nil, err
	}
	if ctx == nil || !ctx.Found {
		if input == "" {
			input = cli.defaultPath(compiler.DefaultSourceFileName, compiler.LegacySourceFileName)
		}
		return resolveLooseCLIInput(input, startDir)
	}

	projectReference := isProjectReference(input, ctx)
	entry := ctx.EntryPath
	if input != "" && !projectReference {
		entry, err = filepath.Abs(input)
		if err != nil {
			return "", compiler.WorldOptions{}, nil, fmt.Errorf("resolve input path: %w", err)
		}
		raw, readErr := os.ReadFile(entry)
		moduleName := modulePathFromSource(raw)
		if readErr != nil || !fileModuleMatchesProjectSourceRoots(entry, moduleName, ctx) {
			return resolveLooseCLIInput(entry, startDir)
		}
	}

	opt := compiler.WorldOptions{
		Capsule:         rootCapsule(ctx.Manifest),
		Root:            ctx.Root,
		SourceRoots:     append([]string(nil), ctx.SourceRoots...),
		DependencyRoots: append([]compiler.ModuleRoot(nil), ctx.DependencyRoots...),
	}
	return entry, opt, ctx, nil
}

func resolveLooseCLIInput(
	entry string,
	startDir string,
) (string, compiler.WorldOptions, *cliProjectContext, error) {
	roots, err := appendProjectStdlibDependencyRoot(startDir, nil)
	return entry, compiler.WorldOptions{DependencyRoots: roots}, nil, err
}

func resolveCLIProjectInput(input string) (
	string, compiler.WorldOptions, *cliProjectContext, error,
) {
	entry, opt, ctx, err := resolveCLIInput(input)
	if err != nil || strings.TrimSpace(input) == "" || (ctx != nil && ctx.Found) {
		return entry, opt, ctx, err
	}
	startDir, err := cliProjectStartDir(input)
	if err != nil {
		return "", compiler.WorldOptions{}, nil, err
	}
	ctx, err = discoverCLIProject(startDir)
	if err != nil || ctx == nil || !ctx.Found {
		return entry, opt, ctx, err
	}
	opt = compiler.WorldOptions{
		Capsule:         rootCapsule(ctx.Manifest),
		Root:            ctx.Root,
		SourceRoots:     append([]string(nil), ctx.SourceRoots...),
		DependencyRoots: append([]compiler.ModuleRoot(nil), ctx.DependencyRoots...),
	}
	return entry, opt, ctx, nil
}

func isProjectReference(input string, ctx *cliProjectContext) bool {
	if ctx == nil || !ctx.Found || strings.TrimSpace(input) == "" {
		return false
	}
	abs, err := filepath.Abs(input)
	if err != nil {
		return false
	}
	cleanAbs := filepath.Clean(abs)
	if info, err := os.Stat(cleanAbs); err == nil && info.IsDir() {
		return filepath.Clean(ctx.Root) == cleanAbs
	}
	return filepath.Clean(ctx.CapsulePath) == cleanAbs
}

func discoverCLIProject(startDir string) (*cliProjectContext, error) {
	return discoverCLIProjectContext(context.Background(), startDir, false)
}

func discoverCLIProjectContext(
	ctx context.Context, startDir string, offline bool,
) (*cliProjectContext, error) {
	capsulePath, root, ok, err := findProjectCapsule(startDir)
	if err != nil || !ok {
		return &cliProjectContext{}, err
	}
	manifest, err := parseCapsule(capsulePath)
	if err != nil {
		return nil, err
	}
	sourceRoots := projectSourceRoots(manifest)
	entryPath, err := resolveProjectEntry(root, manifest)
	if err != nil {
		return nil, err
	}
	packages, _, _, err := resolveProjectPackages(ctx, root, manifest, false, offline)
	if err != nil {
		return nil, err
	}
	if len(manifest.Services) != 0 {
		if err := resolveServices(root, manifest, packages); err != nil {
			return nil, err
		}
	}
	dependencyRoots, dependencyManifests, err := walkProjectDependencyGraph(
		root,
		manifest,
		map[string]int{root: projectDependencyVisiting},
		[]string{root},
		packages,
	)
	if err != nil {
		return nil, err
	}
	artifactRoots, err := projectArtifactInterfaceRoots(root, manifest.Artifacts)
	if err != nil {
		return nil, err
	}
	if capsuleHasInterfaceArtifacts(manifest.Artifacts) {
		dependencyRoots = nil
	}
	dependencyRoots = append(dependencyRoots, artifactRoots...)
	dependencyRoots, err = appendProjectStdlibDependencyRoot(root, dependencyRoots)
	if err != nil {
		return nil, err
	}
	manifests := append([]capsuleManifest{manifest}, dependencyManifests...)
	delegateForeign(manifest, dependencyRoots)
	// A lock records a resolution, not permission to widen a dependency's scope.
	if err := validateCapsuleGraph(manifests, ""); err != nil {
		return nil, err
	}
	return &cliProjectContext{
		Found:           true,
		Root:            root,
		CapsulePath:     capsulePath,
		LockPath:        findProjectLock(root),
		Manifest:        manifest,
		Manifests:       manifests,
		EntryPath:       entryPath,
		SourceRoots:     sourceRoots,
		DependencyRoots: dependencyRoots,
	}, nil
}

func rootCapsule(m capsuleManifest) *compiler.Capsule {
	return &compiler.Capsule{
		ID: m.ID, Grants: m.Permissions,
		Foreign: m.Policy["unsafe"] != "deny" && !slices.Contains(m.Permissions, "ffi.deny"),
	}
}

func delegateForeign(root capsuleManifest, roots []compiler.ModuleRoot) {
	for _, dep := range roots {
		c := dep.Capsule
		if c == nil {
			continue
		}
		grant := "ffi.allow(" + strconv.Quote(c.ID) + ")"
		c.Foreign = c.Foreign && slices.Contains(root.Permissions, grant)
	}
}

func appendProjectStdlibDependencyRoot(
	projectRoot string,
	roots []compiler.ModuleRoot,
) ([]compiler.ModuleRoot, error) {
	root, err := findRepoRootFrom(projectRoot)
	if err == nil && fileExists(filepath.Join(root, lib.CoreMathPath)) {
		if root == projectRoot {
			return roots, nil
		}
	} else {
		root, err = lib.CoreRoot()
		if err != nil {
			return nil, fmt.Errorf("load standard library: %w", err)
		}
	}
	return append(roots, compiler.ModuleRoot{Root: root, StdlibFallback: true}), nil
}

func findProjectCapsule(startDir string) (string, string, bool, error) {
	dir, err := filepath.Abs(startDir)
	if err != nil {
		return "", "", false, err
	}
	for {
		for _, name := range []string{compiler.CapsuleFileName, compiler.LegacyCapsuleFileName} {
			path := filepath.Join(dir, name)
			if _, err := os.Stat(path); err == nil {
				return path, dir, true, nil
			} else if !os.IsNotExist(err) {
				return "", "", false, err
			}
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", "", false, nil
		}
		dir = parent
	}
}

func findProjectLock(root string) string {
	path := filepath.Join(root, compiler.SemanticLockFileName)
	if _, err := os.Stat(path); err == nil {
		return path
	}
	return ""
}

func cliProjectStartDir(input string) (string, error) {
	if input == "" {
		return os.Getwd()
	}
	abs, err := filepath.Abs(input)
	if err != nil {
		return "", fmt.Errorf("resolve input path: %w", err)
	}
	info, err := os.Stat(abs)
	if err == nil && info.IsDir() {
		return abs, nil
	}
	if err != nil && !os.IsNotExist(err) {
		return "", err
	}
	return filepath.Dir(abs), nil
}

func capsuleHasInterfaceArtifacts(artifacts []capsuleArtifact) bool {
	for _, artifact := range artifacts {
		if artifact.Kind == "interface" {
			return true
		}
	}
	return false
}

func projectArtifactInterfaceRoots(
	root string,
	artifacts []capsuleArtifact,
) ([]compiler.ModuleRoot, error) {
	var roots []compiler.ModuleRoot
	seen := map[string]struct{}{}
	for _, artifact := range artifacts {
		if artifact.Kind != "interface" {
			continue
		}
		relRoot, err := interfaceArtifactSourceRoot(root, artifact.Path)
		if err != nil {
			return nil, err
		}
		if _, ok := seen[relRoot]; ok {
			continue
		}
		seen[relRoot] = struct{}{}
		roots = append(roots, compiler.ModuleRoot{
			Root:        root,
			SourceRoots: []string{relRoot},
		})
	}
	sort.Slice(roots, func(i, j int) bool {
		if roots[i].Root == roots[j].Root {
			return strings.Join(roots[i].SourceRoots, ",") < strings.Join(roots[j].SourceRoots, ",")
		}
		return roots[i].Root < roots[j].Root
	})
	return roots, nil
}

func projectArtifactObjectPaths(
	root string,
	artifacts []capsuleArtifact,
	target string,
) ([]string, error) {
	var paths []string
	for _, artifact := range artifacts {
		if artifact.Kind != "object" {
			continue
		}
		if artifact.Target != "" && target != "" && artifact.Target != target {
			continue
		}
		path := filepath.Join(root, filepath.FromSlash(artifact.Path))
		if _, err := os.Stat(path); err != nil {
			return nil, fmt.Errorf("artifact object %s: %w", artifact.Path, err)
		}
		paths = append(paths, path)
	}
	sort.Strings(paths)
	return paths, nil
}

func interfaceArtifactSourceRoot(root string, relPath string) (string, error) {
	path := filepath.Join(root, filepath.FromSlash(relPath))
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("artifact interface %s: %w", relPath, err)
	}
	moduleName := interfaceArtifactModuleName(raw)
	if moduleName == "" {
		return "", fmt.Errorf("artifact interface %s: missing module declaration", relPath)
	}
	moduleRel := filepath.ToSlash(
		moduleRelPathWithExtension(moduleName, compiler.T4InterfaceExtension),
	)
	cleanRel := filepath.ToSlash(filepath.Clean(relPath))
	if cleanRel != moduleRel && !strings.HasSuffix(cleanRel, "/"+moduleRel) {
		return "", fmt.Errorf(
			"artifact interface %s: module '%s' must be in %s",
			relPath,
			moduleName,
			moduleRel,
		)
	}
	rootRel := strings.TrimSuffix(cleanRel, moduleRel)
	rootRel = strings.TrimSuffix(rootRel, "/")
	if rootRel == "" {
		return ".", nil
	}
	return rootRel, nil
}

func interfaceArtifactModuleName(raw []byte) string {
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "//") || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "module ") {
			name := strings.TrimSpace(strings.TrimPrefix(line, "module "))
			fields := strings.Fields(name)
			if len(fields) == 0 {
				return ""
			}
			return fields[0]
		}
	}
	return ""
}

func resolveProjectEntry(root string, manifest capsuleManifest) (string, error) {
	if manifest.Entry != "" {
		rel, err := cleanProjectRelPath(manifest.Entry)
		if err != nil {
			return "", fmt.Errorf("%s: invalid entry: %w", manifest.Path, err)
		}
		path := filepath.Join(root, filepath.FromSlash(rel))
		if _, err := os.Stat(path); err != nil {
			return "", err
		}
		return path, nil
	}
	for _, rel := range []string{
		compiler.DefaultSourceFileName,
		filepath.ToSlash(filepath.Join("src", compiler.DefaultSourceFileName)),
		compiler.LegacySourceFileName,
		filepath.ToSlash(filepath.Join("src", compiler.LegacySourceFileName)),
	} {
		path := filepath.Join(root, filepath.FromSlash(rel))
		if _, err := os.Stat(path); err == nil {
			return path, nil
		} else if !os.IsNotExist(err) {
			return "", err
		}
	}
	return "", fmt.Errorf(
		"%s: missing project entry (set entry \"src/main.t4\" or add main.t4/src/main.t4)",
		manifest.Path,
	)
}

func projectSourceRoots(manifest capsuleManifest) []string {
	roots := manifest.SourceRoots
	if len(roots) == 0 {
		roots = defaultProjectSourceRoots
	}
	return cleanProjectSourceRoots(roots)
}

func existingProjectSourcePaths(ctx *cliProjectContext) []string {
	if ctx == nil || !ctx.Found {
		return nil
	}
	seen := map[string]struct{}{}
	var paths []string
	for _, root := range ctx.SourceRoots {
		path := ctx.Root
		if root != "" {
			path = filepath.Join(ctx.Root, filepath.FromSlash(root))
		}
		if _, ok := seen[path]; ok {
			continue
		}
		info, err := os.Stat(path)
		if err != nil || !info.IsDir() {
			continue
		}
		seen[path] = struct{}{}
		paths = append(paths, path)
	}
	sort.Strings(paths)
	return paths
}

func validateDiscoveredProjectLock(ctx *cliProjectContext, target string) error {
	if ctx == nil || !ctx.Found || ctx.LockPath == "" {
		return nil
	}
	if err := validateCapsuleGraph(ctx.Manifests, target); err != nil {
		return fmt.Errorf(
			"%s: %w; repair with: %s",
			ctx.LockPath,
			err,
			projectSyncRepairCommand(ctx.Root, target, false),
		)
	}
	raw, err := os.ReadFile(ctx.LockPath)
	if err != nil {
		return fmt.Errorf("%s: %w", ctx.LockPath, err)
	}
	resolution, signed, err := ecopm.DecodeLock(raw)
	if err != nil {
		return fmt.Errorf("%s: %w", ctx.LockPath, err)
	}
	if signed {
		current, err := buildEcoLockWithArtifactHashes(ctx.Manifests)
		if err != nil {
			return err
		}
		if resolution.GraphSHA256 != current.GraphSHA256 {
			return fmt.Errorf("%s: capsule graph changed; run tetra update", ctx.LockPath)
		}
		return nil
	}
	issues, err := checkDeclaredCapsuleArtifacts(ctx.CapsulePath, target, ctx.LockPath, false)
	if err != nil {
		return fmt.Errorf("%s: %w", ctx.LockPath, err)
	}
	if len(issues) > 0 {
		issue := issues[0]
		detail := issue.Detail
		if detail != "" {
			detail = ": " + detail
		}
		repair := "; repair with: " + projectSyncRepairCommand(ctx.Root, target, false)
		if issue.Module != "" {
			return fmt.Errorf(
				"%s: %s for %s at %s%s%s",
				ctx.LockPath,
				issue.Kind,
				issue.Module,
				issue.Path,
				detail,
				repair,
			)
		}
		return fmt.Errorf("%s: %s at %s%s%s", ctx.LockPath, issue.Kind, issue.Path, detail, repair)
	}
	lock, err := decodeEcoLock(raw)
	if err != nil {
		return fmt.Errorf("%s: %w", ctx.LockPath, err)
	}
	current, err := buildEcoLockWithArtifactHashes(ctx.Manifests)
	if err != nil {
		return fmt.Errorf("%s: %w", ctx.LockPath, err)
	}
	if lock.GraphSHA256 != current.GraphSHA256 {
		return fmt.Errorf(
			"%s: project lock is stale: graph_sha256 %s, current %s; repair with: %s",
			ctx.LockPath,
			lock.GraphSHA256,
			current.GraphSHA256,
			projectSyncRepairCommand(ctx.Root, target, false),
		)
	}
	return nil
}

func projectSyncRepairCommand(root string, target string, allTargets bool) string {
	var parts []string
	parts = append(parts, "tetra", "project", "sync")
	if allTargets {
		parts = append(parts, "--all-targets")
	} else if target != "" {
		parts = append(parts, "--target", target)
	}
	if root != "" {
		parts = append(parts, filepath.ToSlash(root))
	}
	return strings.Join(parts, " ")
}

func projectLinkObjects(
	ctx *cliProjectContext,
	target string,
	explicit []string,
) ([]string, error) {
	if ctx == nil || !ctx.Found {
		return append([]string(nil), explicit...), nil
	}
	projectObjects, err := projectArtifactObjectPaths(ctx.Root, ctx.Manifest.Artifacts, target)
	if err != nil {
		return nil, err
	}
	if len(projectObjects) == 0 {
		return append([]string(nil), explicit...), nil
	}
	seen := map[string]struct{}{}
	out := make([]string, 0, len(projectObjects)+len(explicit))
	for _, path := range projectObjects {
		if path == "" {
			continue
		}
		if _, ok := seen[path]; ok {
			continue
		}
		seen[path] = struct{}{}
		out = append(out, path)
	}
	for _, path := range explicit {
		if path == "" {
			continue
		}
		if _, ok := seen[path]; ok {
			continue
		}
		seen[path] = struct{}{}
		out = append(out, path)
	}
	return out, nil
}

const (
	projectDependencyUnvisited = iota
	projectDependencyVisiting
	projectDependencyDone
)

func projectDependencyGraph(
	root string,
	manifest capsuleManifest,
	state map[string]int,
	stack []string,
) ([]compiler.ModuleRoot, []capsuleManifest, error) {
	packages, _, _, err := resolveProjectPackages(context.Background(), root, manifest, false, false)
	if err != nil {
		return nil, nil, err
	}
	return walkProjectDependencyGraph(root, manifest, state, stack, packages)
}

func walkProjectDependencyGraph(
	root string, manifest capsuleManifest, state map[string]int, stack []string,
	packages map[string]projectPackage,
) ([]compiler.ModuleRoot, []capsuleManifest, error) {
	var out []compiler.ModuleRoot
	var manifests []capsuleManifest
	deps := manifest.Dependencies
	for _, s := range manifest.Services {
		deps = append(slices.Clip(deps), capsuleDependency{ID: s.ID, Version: s.Version})
	}
	for _, dep := range deps {
		pkg, ok := packages[dep.ID]
		if !ok {
			return nil, nil, fmt.Errorf("%s: no resolved dependency %s", manifest.Path, dep.ID)
		}
		depRoot, depManifest := pkg.root, pkg.manifest
		switch state[depRoot] {
		case projectDependencyVisiting:
			return nil, nil, fmt.Errorf(
				"%s: capsule dependency cycle: %s",
				manifest.Path,
				describeProjectDependencyCycle(stack, depRoot),
			)
		case projectDependencyDone:
			continue
		}
		state[depRoot] = projectDependencyVisiting
		out = append(out, compiler.ModuleRoot{
			Capsule:     rootCapsule(depManifest),
			Root:        depRoot,
			SourceRoots: projectSourceRoots(depManifest),
		})
		artifactRoots, err := projectArtifactInterfaceRoots(depRoot, depManifest.Artifacts)
		if err != nil {
			return nil, nil, err
		}
		out = append(out, artifactRoots...)
		manifests = append(manifests, depManifest)
		transitiveRoots, transitiveManifests, err := walkProjectDependencyGraph(
			depRoot,
			depManifest,
			state,
			append(stack, depRoot),
			packages,
		)
		if err != nil {
			return nil, nil, err
		}
		out = append(out, transitiveRoots...)
		manifests = append(manifests, transitiveManifests...)
		state[depRoot] = projectDependencyDone
	}
	return out, manifests, nil
}

func describeProjectDependencyCycle(stack []string, repeated string) string {
	start := 0
	for i, root := range stack {
		if root == repeated {
			start = i
			break
		}
	}
	cycle := append([]string(nil), stack[start:]...)
	cycle = append(cycle, repeated)
	for i := range cycle {
		cycle[i] = filepath.ToSlash(cycle[i])
	}
	return strings.Join(cycle, " -> ")
}

func resolveDependencyProjectRoot(root string, depPath string) (string, error) {
	if strings.TrimSpace(depPath) == "" {
		return "", fmt.Errorf("path is empty")
	}
	if strings.Contains(depPath, "\\") {
		return "", fmt.Errorf("path must use forward slashes")
	}
	path := filepath.FromSlash(depPath)
	if !filepath.IsAbs(path) {
		path = filepath.Join(root, path)
	}
	path, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		path = filepath.Dir(path)
	}
	return path, nil
}

func cleanProjectSourceRoots(in []string) []string {
	seen := map[string]struct{}{}
	var out []string
	for _, root := range in {
		rel, err := cleanProjectRelPath(root)
		if err != nil {
			continue
		}
		if rel == "." {
			rel = ""
		}
		if _, ok := seen[rel]; ok {
			continue
		}
		seen[rel] = struct{}{}
		out = append(out, rel)
	}
	return out
}

// ---- project_commands.go ----

func runProject(args []string, stdout io.Writer, stderr io.Writer) int {
	if isHelpArgs(args) {
		fmt.Fprintln(stdout, "usage: tetra project <info|sync|deps> [options]")
		return 0
	}
	if len(args) == 0 {
		fmt.Fprintln(stderr, "project requires a subcommand")
		return 2
	}
	switch args[0] {
	case "info":
		return runProjectInfo(args[1:], stdout, stderr)
	case "sync":
		return runProjectSync(args[1:], stdout, stderr)
	case "deps":
		return runProjectDeps(args[1:], stdout, stderr)
	default:
		fmt.Fprintf(stderr, "unknown project subcommand %q\n", args[0])
		return 2
	}
}

type projectDepsContext struct {
	Root        string
	CapsulePath string
	Manifest    capsuleManifest
}

type projectDepsReport struct {
	Status       string                    `json:"status,omitempty"`
	Root         string                    `json:"root,omitempty"`
	CapsulePath  string                    `json:"capsule_path,omitempty"`
	Dependencies []projectDependencyReport `json:"dependencies"`
}

type projectDependencyReport struct {
	ID           string `json:"id"`
	Version      string `json:"version"`
	Path         string `json:"path,omitempty"`
	ResolvedPath string `json:"resolved_path,omitempty"`
	Status       string `json:"status"`
	Detail       string `json:"detail,omitempty"`
}

func runProjectDeps(args []string, stdout io.Writer, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, "usage: tetra project deps <list|add|remove|check> [options]")
		return 2
	}
	if isHelpArgs(args) {
		fmt.Fprintln(stdout, "usage: tetra project deps <list|add|remove|check> [options]")
		return 0
	}
	switch args[0] {
	case "list":
		return runProjectDepsList(args[1:], stdout, stderr)
	case "add":
		return runProjectDepsAdd(args[1:], stdout, stderr)
	case "remove":
		return runProjectDepsRemove(args[1:], stdout, stderr)
	case "check":
		return runProjectDepsCheck(args[1:], stdout, stderr)
	default:
		fmt.Fprintf(stderr, "unknown project deps command %q\n", args[0])
		return 2
	}
}

func runProjectDepsList(args []string, stdout io.Writer, stderr io.Writer) int {
	fs := flag.NewFlagSet("project deps list", flag.ContinueOnError)
	fs.SetOutput(stderr)
	format := fs.String("format", "text", "output format: text or json")
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if fs.NArg() > 1 {
		fmt.Fprintln(stderr, "project deps list accepts at most one path")
		return 2
	}
	start := "."
	if fs.NArg() == 1 {
		start = fs.Arg(0)
	}
	ctx, err := discoverProjectDepsContext(start)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	report := buildProjectDepsReport(ctx)
	switch *format {
	case "text", "":
		writeProjectDepsText(stdout, report)
		return 0
	case "json":
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(report); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		return 0
	default:
		fmt.Fprintln(stderr, "unsupported --format")
		return 2
	}
}

func runProjectDepsAdd(args []string, stdout io.Writer, stderr io.Writer) int {
	fs := flag.NewFlagSet("project deps add", flag.ContinueOnError)
	fs.SetOutput(stderr)
	pathFlag := fs.String("path", "", "local dependency project path")
	idFlag := fs.String("id", "", "dependency id; defaults to dependency Capsule.t4 id")
	versionFlag := fs.String(
		"version",
		"",
		"dependency version; defaults to dependency Capsule.t4 version",
	)
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if fs.NArg() > 1 {
		fmt.Fprintln(stderr, "project deps add accepts at most one project path")
		return 2
	}
	start := "."
	if fs.NArg() == 1 {
		start = fs.Arg(0)
	}
	ctx, err := discoverProjectDepsContext(start)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	_, depManifest, relPath, err := resolveProjectDependencyAddPath(ctx.Root, *pathFlag)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	id := strings.TrimSpace(*idFlag)
	if id == "" {
		id = depManifest.ID
	}
	id, err = normalizeProjectDependencyID(id)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	version := strings.TrimSpace(*versionFlag)
	if version == "" {
		version = depManifest.Version
	}
	if !isCapsuleSemver(version) {
		fmt.Fprintln(stderr, "project deps add --version must use semver x.y.z")
		return 2
	}
	for _, dep := range ctx.Manifest.Dependencies {
		if dep.ID == id && dep.Version == version {
			fmt.Fprintf(stderr, "duplicate dependency %s %s\n", id, version)
			return 1
		}
	}
	dep := capsuleDependency{ID: id, Version: version, Path: relPath}
	if err := appendDependencyToCapsule(ctx.CapsulePath, dep); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	fmt.Fprintf(stdout, "Added dependency: %s %s %s\n", dep.ID, dep.Version, dep.Path)
	fmt.Fprintf(stdout, "run: %s\n", projectSyncRepairCommand(ctx.Root, "", false))
	return 0
}

func runProjectDepsRemove(args []string, stdout io.Writer, stderr io.Writer) int {
	fs := flag.NewFlagSet("project deps remove", flag.ContinueOnError)
	fs.SetOutput(stderr)
	idFlag := fs.String("id", "", "dependency id")
	versionFlag := fs.String("version", "", "dependency version")
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if fs.NArg() > 1 {
		fmt.Fprintln(stderr, "project deps remove accepts at most one project path")
		return 2
	}
	id, err := normalizeProjectDependencyID(*idFlag)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	version := strings.TrimSpace(*versionFlag)
	if version != "" && !isCapsuleSemver(version) {
		fmt.Fprintln(stderr, "project deps remove --version must use semver x.y.z")
		return 2
	}
	start := "."
	if fs.NArg() == 1 {
		start = fs.Arg(0)
	}
	ctx, err := discoverProjectDepsContext(start)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	var matches []capsuleDependency
	for _, dep := range ctx.Manifest.Dependencies {
		if dep.ID == id && (version == "" || dep.Version == version) {
			matches = append(matches, dep)
		}
	}
	if len(matches) == 0 {
		fmt.Fprintf(stderr, "dependency not found: %s\n", id)
		return 1
	}
	if version == "" && len(matches) > 1 {
		fmt.Fprintf(stderr, "dependency %s has multiple versions; remove requires --version\n", id)
		return 2
	}
	removed, err := removeDependencyFromCapsule(ctx.CapsulePath, id, version)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if removed == 0 {
		fmt.Fprintf(stderr, "dependency not found: %s\n", id)
		return 1
	}
	if version == "" {
		version = matches[0].Version
	}
	fmt.Fprintf(stdout, "Removed dependency: %s %s\n", id, version)
	fmt.Fprintf(stdout, "run: %s\n", projectSyncRepairCommand(ctx.Root, "", false))
	return 0
}

func runProjectDepsCheck(args []string, stdout io.Writer, stderr io.Writer) int {
	fs := flag.NewFlagSet("project deps check", flag.ContinueOnError)
	fs.SetOutput(stderr)
	format := fs.String("format", "text", "output format: text or json")
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if fs.NArg() > 1 {
		fmt.Fprintln(stderr, "project deps check accepts at most one path")
		return 2
	}
	start := "."
	if fs.NArg() == 1 {
		start = fs.Arg(0)
	}
	ctx, err := discoverProjectDepsContext(start)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	report := buildProjectDepsReport(ctx)
	status := "pass"
	var issues []projectDependencyReport
	for _, dep := range report.Dependencies {
		if dep.Status != "ok" {
			status = "fail"
			issues = append(issues, dep)
		}
	}
	if status == "pass" {
		_, depManifests, err := projectDependencyGraph(
			ctx.Root,
			ctx.Manifest,
			map[string]int{ctx.Root: projectDependencyVisiting},
			[]string{ctx.Root},
		)
		if err != nil {
			status = "fail"
			issues = append(issues, projectDependencyReport{Status: "fail", Detail: err.Error()})
		} else {
			manifests := append([]capsuleManifest{ctx.Manifest}, depManifests...)
			if err := validateCapsuleGraph(manifests, ""); err != nil {
				status = "fail"
				issues = append(issues, projectDependencyReport{Status: "fail", Detail: err.Error()})
			}
		}
	}
	report.Status = status
	switch *format {
	case "text", "":
		if status == "pass" {
			fmt.Fprintf(stdout, "Dependencies OK: %d\n", len(report.Dependencies))
			return 0
		}
		writeProjectDependencyIssues(stderr, issues)
		return 1
	case "json":
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(report); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		if status != "pass" {
			return 1
		}
		return 0
	default:
		fmt.Fprintln(stderr, "unsupported --format")
		return 2
	}
}

type projectInfoReport struct {
	Found              bool           `json:"found"`
	Root               string         `json:"root,omitempty"`
	CapsulePath        string         `json:"capsule_path,omitempty"`
	LockPath           string         `json:"lock_path,omitempty"`
	EntryPath          string         `json:"entry_path,omitempty"`
	SourceRoots        []string       `json:"source_roots,omitempty"`
	Targets            []string       `json:"targets,omitempty"`
	DependencyRoots    []string       `json:"dependency_roots,omitempty"`
	ArtifactCounts     map[string]int `json:"artifact_counts,omitempty"`
	DependencyCapsules []string       `json:"dependency_capsules,omitempty"`
}

func runProjectInfo(args []string, stdout io.Writer, stderr io.Writer) int {
	fs := flag.NewFlagSet("project info", flag.ContinueOnError)
	fs.SetOutput(stderr)
	format := fs.String("format", "text", "output format: text or json")
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if fs.NArg() > 1 {
		fmt.Fprintln(stderr, "project info accepts at most one path")
		return 2
	}
	start := "."
	if fs.NArg() == 1 {
		start = fs.Arg(0)
	}
	report, err := buildProjectInfoReport(start)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	switch *format {
	case "text", "":
		if !report.Found {
			fmt.Fprintln(stdout, "Project: not found")
			return 1
		}
		fmt.Fprintf(stdout, "Project root: %s\n", report.Root)
		fmt.Fprintf(stdout, "Capsule: %s\n", report.CapsulePath)
		if report.LockPath != "" {
			fmt.Fprintf(stdout, "Lock: %s\n", report.LockPath)
		}
		fmt.Fprintf(stdout, "Entry: %s\n", report.EntryPath)
		fmt.Fprintf(stdout, "Source roots: %s\n", strings.Join(report.SourceRoots, ", "))
		fmt.Fprintf(stdout, "Targets: %s\n", strings.Join(report.Targets, ", "))
		return 0
	case "json":
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(report); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		if !report.Found {
			return 1
		}
		return 0
	default:
		fmt.Fprintln(stderr, "unsupported --format")
		return 2
	}
}

func runProjectSync(args []string, stdout io.Writer, stderr io.Writer) int {
	fs := flag.NewFlagSet("project sync", flag.ContinueOnError)
	fs.SetOutput(stderr)
	targetFlag := fs.String("target", "", "native target triple for generated .tobj artifacts")
	checkOnly := fs.Bool(
		"check",
		false,
		"dry-run and report pending project lock/artifact changes without writing files",
	)
	allTargets := fs.Bool(
		"all-targets",
		false,
		"sync artifacts for every native target listed in Capsule.t4",
	)
	jobs := fs.Int("jobs", 1, "parallel module build jobs")
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if *targetFlag != "" && *allTargets {
		fmt.Fprintln(stderr, "project sync accepts either --target or --all-targets, not both")
		return 2
	}
	if fs.NArg() > 1 {
		fmt.Fprintln(stderr, "project sync accepts at most one path")
		return 2
	}
	start := "."
	if fs.NArg() == 1 {
		start = fs.Arg(0)
	}
	ctx, err := discoverCLIProject(start)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if ctx == nil || !ctx.Found {
		fmt.Fprintln(stderr, "project capsule not found")
		return 1
	}
	lockPath := filepath.Join(ctx.Root, compiler.SemanticLockFileName)
	if *checkOnly {
		issues, err := checkProjectSync(ctx, *targetFlag, lockPath, *allTargets)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		for i := range issues {
			issues[i].Repair = projectSyncRepairCommand(ctx.Root, *targetFlag, *allTargets)
		}
		if len(issues) > 0 {
			writeArtifactIssues(stdout, issues, true)
			return 1
		}
		fmt.Fprintf(stdout, "Project current: %s\n", ctx.Root)
		return 0
	}
	useArtifactBuilder, err := projectSyncUsesArtifactBuilder(
		ctx.Manifest,
		*targetFlag,
		*allTargets,
	)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if useArtifactBuilder {
		if err := buildCapsuleArtifacts(ctx.CapsulePath, capsuleArtifactBuildOptions{
			Target:     *targetFlag,
			LockPath:   lockPath,
			Jobs:       *jobs,
			AllTargets: *allTargets,
		}); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
	} else {
		manifests, err := parseCapsuleGraphArgs([]string{ctx.CapsulePath})
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		if err := validateCapsuleGraph(manifests, *targetFlag); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		if err := writeEcoLock(lockPath, manifests); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
	}
	fmt.Fprintf(stdout, "Project synced: %s\n", ctx.Root)
	return 0
}

func checkProjectSync(
	ctx *cliProjectContext,
	targetFlag string,
	lockPath string,
	allTargets bool,
) ([]artifactIssue, error) {
	useArtifactBuilder, err := projectSyncUsesArtifactBuilder(ctx.Manifest, targetFlag, allTargets)
	if err != nil {
		return nil, err
	}
	if useArtifactBuilder {
		return checkCapsuleArtifacts(ctx.CapsulePath, targetFlag, lockPath, allTargets)
	}
	manifests, err := parseCapsuleGraphArgs([]string{ctx.CapsulePath})
	if err != nil {
		return nil, err
	}
	if err := validateCapsuleGraph(manifests, targetFlag); err != nil {
		return nil, err
	}
	return checkProjectLockOnly(lockPath, manifests)
}

func projectSyncUsesArtifactBuilder(
	manifest capsuleManifest,
	targetFlag string,
	allTargets bool,
) (bool, error) {
	targets, err := projectSyncNativeArtifactTargets(manifest, targetFlag, allTargets)
	if err != nil {
		return false, err
	}
	return len(targets) > 0, nil
}

func projectSyncNativeArtifactTargets(
	manifest capsuleManifest,
	targetFlag string,
	allTargets bool,
) ([]string, error) {
	return resolveNativeCapsuleTargets(manifest, nativeTargetResolutionOptions{
		TargetFlag: targetFlag,
		AllTargets: allTargets,
	})
}

func isWASMTargetTriple(triple string) bool {
	for _, wasmTriple := range ctarget.WASMTriples() {
		if triple == wasmTriple {
			return true
		}
	}
	return false
}

func checkProjectLockOnly(lockPath string, manifests []capsuleManifest) ([]artifactIssue, error) {
	if _, err := os.Stat(lockPath); err != nil {
		if os.IsNotExist(err) {
			return []artifactIssue{{
				Kind:   "missing lock",
				Path:   filepath.ToSlash(lockPath),
				Detail: "Tetra.lock is required for locked project builds",
			}}, nil
		}
		return nil, err
	}
	raw, err := os.ReadFile(lockPath)
	if err != nil {
		return nil, err
	}
	lock, err := decodeEcoLock(raw)
	if err != nil {
		return []artifactIssue{
			{Kind: "invalid lock", Path: filepath.ToSlash(lockPath), Detail: err.Error()},
		}, nil
	}
	current, err := buildEcoLockWithArtifactHashes(manifests)
	if err != nil {
		return nil, err
	}
	if lock.GraphSHA256 != current.GraphSHA256 {
		return []artifactIssue{{
			Kind: "stale lock",
			Path: filepath.ToSlash(lockPath),
			Detail: fmt.Sprintf(
				"expected graph %s, lock has %s",
				current.GraphSHA256,
				lock.GraphSHA256,
			),
		}}, nil
	}
	return nil, nil
}

func discoverProjectDepsContext(start string) (projectDepsContext, error) {
	startDir, err := cliProjectStartDir(start)
	if err != nil {
		return projectDepsContext{}, err
	}
	capsulePath, root, ok, err := findProjectCapsule(startDir)
	if err != nil {
		return projectDepsContext{}, err
	}
	if !ok {
		return projectDepsContext{}, fmt.Errorf("project capsule not found")
	}
	manifest, err := parseCapsule(capsulePath)
	if err != nil {
		return projectDepsContext{}, err
	}
	return projectDepsContext{Root: root, CapsulePath: capsulePath, Manifest: manifest}, nil
}

func buildProjectDepsReport(ctx projectDepsContext) projectDepsReport {
	report := projectDepsReport{
		Root:         ctx.Root,
		CapsulePath:  ctx.CapsulePath,
		Dependencies: []projectDependencyReport{},
	}
	for _, dep := range ctx.Manifest.Dependencies {
		report.Dependencies = append(report.Dependencies, describeProjectDependency(ctx.Root, dep))
	}
	return report
}

func describeProjectDependency(root string, dep capsuleDependency) projectDependencyReport {
	item := projectDependencyReport{
		ID:      dep.ID,
		Version: dep.Version,
		Path:    dep.Path,
		Status:  "ok",
	}
	if dep.Path == "" {
		item.Status = "missing"
		item.Detail = "dependency has no local path"
		return item
	}
	depRoot, err := resolveDependencyProjectRoot(root, dep.Path)
	if err != nil {
		item.Status = "missing"
		item.Detail = err.Error()
		return item
	}
	item.ResolvedPath = depRoot
	capsulePath, err := findCapsulePath(depRoot)
	if err != nil {
		item.Status = "missing"
		item.Detail = err.Error()
		return item
	}
	manifest, err := parseCapsule(capsulePath)
	if err != nil {
		item.Status = "invalid"
		item.Detail = err.Error()
		return item
	}
	if manifest.ID != dep.ID {
		item.Status = "mismatch"
		item.Detail = fmt.Sprintf("id mismatch: want %s, got %s", dep.ID, manifest.ID)
		return item
	}
	if manifest.Version != dep.Version {
		item.Status = "mismatch"
		item.Detail = fmt.Sprintf(
			"version mismatch: want %s, got %s",
			dep.Version,
			manifest.Version,
		)
		return item
	}
	return item
}

func writeProjectDepsText(w io.Writer, report projectDepsReport) {
	if len(report.Dependencies) == 0 {
		fmt.Fprintln(w, "Dependencies: none")
		return
	}
	fmt.Fprintln(w, "Dependencies:")
	for _, dep := range report.Dependencies {
		path := dep.Path
		if path == "" {
			path = "-"
		}
		fmt.Fprintf(w, "  %s %s %s %s\n", dep.ID, dep.Version, path, dep.Status)
		if dep.Detail != "" {
			fmt.Fprintf(w, "    detail: %s\n", dep.Detail)
		}
	}
}

func writeProjectDependencyIssues(w io.Writer, issues []projectDependencyReport) {
	for _, issue := range issues {
		if issue.ID == "" {
			fmt.Fprintln(w, issue.Detail)
			continue
		}
		path := issue.Path
		if path == "" {
			path = "-"
		}
		if issue.Detail != "" {
			fmt.Fprintf(w, "%s %s %s: %s\n", issue.ID, issue.Version, path, issue.Detail)
		} else {
			fmt.Fprintf(w, "%s %s %s: %s\n", issue.ID, issue.Version, path, issue.Status)
		}
	}
}

func resolveProjectDependencyAddPath(
	root string,
	depPath string,
) (string, capsuleManifest, string, error) {
	depPath = strings.TrimSpace(depPath)
	if depPath == "" {
		return "", capsuleManifest{}, "", fmt.Errorf("project deps add requires --path")
	}
	path := filepath.FromSlash(depPath)
	if !filepath.IsAbs(path) {
		path = filepath.Join(root, path)
	}
	path, err := filepath.Abs(path)
	if err != nil {
		return "", capsuleManifest{}, "", err
	}
	info, err := os.Stat(path)
	if err != nil {
		return "", capsuleManifest{}, "", err
	}
	if !info.IsDir() {
		path = filepath.Dir(path)
	}
	capsulePath, err := findCapsulePath(path)
	if err != nil {
		return "", capsuleManifest{}, "", err
	}
	depRoot := filepath.Dir(capsulePath)
	if filepath.Clean(depRoot) == filepath.Clean(root) {
		return "", capsuleManifest{}, "", fmt.Errorf("project cannot depend on itself")
	}
	manifest, err := parseCapsule(capsulePath)
	if err != nil {
		return "", capsuleManifest{}, "", err
	}
	rel, err := filepath.Rel(root, depRoot)
	if err != nil {
		return "", capsuleManifest{}, "", err
	}
	rel = filepath.ToSlash(filepath.Clean(rel))
	if rel == "." || rel == "" {
		return "", capsuleManifest{}, "", fmt.Errorf("project cannot depend on itself")
	}
	if strings.ContainsAny(rel, " \t\r\n") {
		return "", capsuleManifest{}, "", fmt.Errorf(
			"dependency path %q contains whitespace, which Capsule.t4 deps do not support yet",
			rel,
		)
	}
	return depRoot, manifest, rel, nil
}

func normalizeProjectDependencyID(id string) (string, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return "", fmt.Errorf("dependency id is required")
	}
	if strings.ContainsAny(id, " \t\r\n") {
		return "", fmt.Errorf("dependency id must not contain whitespace")
	}
	if !strings.HasPrefix(id, "tetra://") {
		id = "tetra://" + id
	}
	return id, nil
}

func appendDependencyToCapsule(path string, dep capsuleDependency) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return os.WriteFile(path, appendDependencyText(raw, dep), 0o644)
}

func appendDependencyText(raw []byte, dep capsuleDependency) []byte {
	lines, finalNewline := splitCapsuleText(raw)
	line := formatCapsuleDependencyLine(dep)
	if _, end, indent, ok := findCapsuleDepsSection(lines); ok {
		depIndent := indent + "    "
		lines = append(lines[:end], append([]string{depIndent + line}, lines[end:]...)...)
		return joinCapsuleText(lines, finalNewline)
	}
	if len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) != "" {
		lines = append(lines, "")
	}
	lines = append(lines, "    deps:", "        "+line)
	return joinCapsuleText(lines, true)
}

func removeDependencyFromCapsule(path string, id string, version string) (int, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return 0, err
	}
	text, removed, err := removeDependencyText(path, raw, id, version)
	if err != nil || removed == 0 {
		return removed, err
	}
	return removed, os.WriteFile(path, text, 0o644)
}

func removeDependencyText(path string, raw []byte, id, version string) ([]byte, int, error) {
	lines, finalNewline := splitCapsuleText(raw)
	section := ""
	var out []string
	removed := 0
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "//") || strings.HasPrefix(trimmed, "#") {
			out = append(out, line)
			continue
		}
		if nextSection, ok := capsuleSectionHeader(trimmed); ok {
			section = nextSection
			out = append(out, line)
			continue
		}
		dep, depLine, err := parseDependencyLineForEdit(path, i+1, section, trimmed)
		if err != nil {
			return nil, 0, err
		}
		if depLine && dep.ID == id && (version == "" || dep.Version == version) {
			removed++
			continue
		}
		out = append(out, line)
	}
	return joinCapsuleText(out, finalNewline), removed, nil
}

func parseDependencyLineForEdit(
	path string,
	line int,
	section string,
	trimmed string,
) (capsuleDependency, bool, error) {
	if strings.HasPrefix(trimmed, "dependency ") {
		dep, err := parseCapsuleDependency(
			path,
			line,
			strings.TrimSpace(strings.TrimPrefix(trimmed, "dependency ")),
		)
		return dep, true, err
	}
	if section == "deps" {
		dep, err := parseCapsuleDepsLine(path, line, trimmed)
		return dep, true, err
	}
	return capsuleDependency{}, false, nil
}

func splitCapsuleText(raw []byte) ([]string, bool) {
	text := string(raw)
	finalNewline := strings.HasSuffix(text, "\n")
	text = strings.TrimRight(text, "\n")
	if text == "" {
		return nil, finalNewline
	}
	return strings.Split(text, "\n"), finalNewline
}

func joinCapsuleText(lines []string, finalNewline bool) []byte {
	text := strings.Join(lines, "\n")
	if finalNewline {
		text += "\n"
	}
	return []byte(text)
}

func findCapsuleDepsSection(lines []string) (int, int, string, bool) {
	section := ""
	start := -1
	indent := ""
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "//") || strings.HasPrefix(trimmed, "#") {
			continue
		}
		if nextSection, ok := capsuleSectionHeader(trimmed); ok {
			if section == "deps" {
				return start, i, indent, true
			}
			section = nextSection
			if nextSection == "deps" {
				start = i
				indent = leadingWhitespace(line)
			}
			continue
		}
	}
	if section == "deps" {
		return start, len(lines), indent, true
	}
	return -1, -1, "", false
}

func leadingWhitespace(s string) string {
	i := 0
	for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
		i++
	}
	return s[:i]
}

func formatCapsuleDependencyLine(dep capsuleDependency) string {
	if dep.Path != "" {
		if strings.ContainsAny(dep.Path, " \t\"") {
			return dep.ID + " " + dep.Version + " " + strconv.Quote(dep.Path)
		}
		return dep.ID + " " + dep.Version + " " + dep.Path
	}
	return dep.ID + " " + dep.Version
}

func buildProjectInfoReport(start string) (projectInfoReport, error) {
	ctx, err := discoverCLIProject(start)
	if err != nil {
		return projectInfoReport{}, err
	}
	if ctx == nil || !ctx.Found {
		return projectInfoReport{Found: false}, nil
	}
	report := projectInfoReport{
		Found:              true,
		Root:               ctx.Root,
		CapsulePath:        ctx.CapsulePath,
		LockPath:           ctx.LockPath,
		EntryPath:          ctx.EntryPath,
		SourceRoots:        append([]string(nil), ctx.SourceRoots...),
		Targets:            append([]string(nil), ctx.Manifest.Targets...),
		ArtifactCounts:     map[string]int{},
		DependencyCapsules: []string{},
	}
	for _, root := range ctx.DependencyRoots {
		report.DependencyRoots = append(report.DependencyRoots, root.Root)
	}
	for _, manifest := range ctx.Manifests[1:] {
		report.DependencyCapsules = append(report.DependencyCapsules, manifest.Path)
	}
	for _, artifact := range ctx.Manifest.Artifacts {
		report.ArtifactCounts[artifact.Kind]++
	}
	sort.Strings(report.DependencyRoots)
	sort.Strings(report.DependencyCapsules)
	return report, nil
}
