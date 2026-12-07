package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"tetra_language/cli/internal/cmd/apidoc"
	"tetra_language/compiler"
	"tetra_language/internal/compilergate"
)

// ---- source_commands.go ----

func (cli cliInvocation) runDoc(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("doc", flag.ContinueOnError)
	fs.SetOutput(stderr)
	outPath := fs.String("o", "", "output markdown path; stdout when empty")
	htmlPath := fs.String("html", "", "also write searchable, standalone HTML")
	diagnostics := fs.String("diagnostics", "text", "diagnostics format: text, json, or toon")
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if !validateDiagnosticsMode(stderr, *diagnostics) {
		return 2
	}
	paths := cli.paths(fs.Args())
	if len(paths) == 0 {
		ctx, err := discoverCLIProject(cli.path("."))
		if err != nil {
			writeDiagnostic(stderr, *diagnostics, err)
			return 1
		}
		if ctx != nil && ctx.Found {
			paths = existingProjectSourcePaths(ctx)
		}
	}
	docs, err := compiler.GenerateAPIDocs(paths)
	if err != nil {
		writeDiagnostic(stderr, *diagnostics, err)
		return 1
	}
	if err := cli.runDocExamples(paths); err != nil {
		writeDiagnostic(stderr, *diagnostics, err)
		return 1
	}
	if *htmlPath != "" {
		if *outPath != "" && filepath.Clean(*htmlPath) == filepath.Clean(*outPath) {
			writeValidationDiagnostic(stderr, *diagnostics, "Markdown and HTML paths must differ")
			return 2
		}
		markup, err := apidoc.HTML(docs)
		if err == nil {
			err = writeAPIDocFile(cli.path(*htmlPath), markup)
		}
		if err != nil {
			writeDiagnostic(stderr, *diagnostics, err)
			return 1
		}
	}
	if *outPath == "" {
		fmt.Fprint(stdout, string(docs))
		return 0
	}
	*outPath = cli.path(*outPath)
	if err := writeAPIDocFile(*outPath, docs); err != nil {
		writeDiagnostic(stderr, *diagnostics, err)
		return 1
	}
	fmt.Fprintf(stdout, "Wrote docs: %s\n", *outPath)
	return 0
}

func writeAPIDocFile(path string, contents []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, contents, 0o644)
}

func (cli cliInvocation) runCheck(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("check", flag.ContinueOnError)
	fs.SetOutput(stderr)
	interfaceOnly := fs.Bool(
		"interface-only",
		false,
		"check interface/API surface without requiring executable output",
	)
	diagnostics := fs.String("diagnostics", "text", "diagnostics format: text, json, or toon")
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if !validateDiagnosticsMode(stderr, *diagnostics) {
		return 2
	}
	input := ""
	if fs.NArg() > 0 {
		input = fs.Arg(0)
	}
	if fs.NArg() > 1 {
		writeValidationDiagnostic(stderr, *diagnostics, "check accepts at most one input path")
		return 2
	}
	requestedInput := input
	input, worldOpt, projectCtx, err := cli.resolveCLIInput(input)
	if err != nil {
		writeDiagnostic(stderr, *diagnostics, err)
		return 1
	}
	if err := validateDiscoveredProjectLock(projectCtx, ""); err != nil {
		writeDiagnostic(stderr, *diagnostics, err)
		return 1
	}
	if err := checkCLIFile(input, worldOpt, !*interfaceOnly); err != nil {
		writeDiagnostic(stderr, *diagnostics, err)
		return 1
	}
	if cli.workDir != "" && projectCtx == nil {
		if requestedInput == "" {
			input = filepath.Base(input)
		} else {
			input = requestedInput
		}
	}
	fmt.Fprintf(stdout, "Checked: %s\n", input)
	return 0
}

func checkCLIFile(input string, worldOpt compiler.WorldOptions, requireMain bool) (err error) {
	lease, err := compilergate.Enter(context.Background(), "cli.check")
	if err != nil {
		return err
	}
	defer lease.Finish(&err)
	world, err := compiler.LoadWorldOpt(input, worldOpt)
	if err != nil {
		return err
	}
	_, err = compiler.CheckWorldOpt(world, compiler.CheckOptions{RequireMain: requireMain})
	return err
}

func runFmt(args []string, stdout io.Writer, stderr io.Writer) int {
	fs := flag.NewFlagSet("fmt", flag.ContinueOnError)
	fs.SetOutput(stderr)
	check := fs.Bool("check", false, "check whether files are formatted")
	write := fs.Bool("write", false, "rewrite files in place")
	diagnostics := fs.String("diagnostics", "text", "diagnostics format: text, json, or toon")
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if !validateDiagnosticsMode(stderr, *diagnostics) {
		return 2
	}
	if *check && *write {
		writeValidationDiagnostic(
			stderr,
			*diagnostics,
			"fmt accepts only one of --check or --write",
		)
		return 2
	}
	paths := fs.Args()
	if len(paths) == 0 {
		writeValidationDiagnostic(stderr, *diagnostics, "fmt requires at least one path")
		return 2
	}
	files, err := collectTetraFiles(paths)
	if err != nil {
		writeDiagnostic(stderr, *diagnostics, err)
		return 1
	}
	if !*check && !*write && len(files) != 1 {
		writeValidationDiagnostic(stderr, *diagnostics, "fmt stdout mode accepts exactly one file")
		return 2
	}
	dirty := false
	for _, path := range files {
		raw, err := os.ReadFile(path)
		if err != nil {
			writeDiagnostic(stderr, *diagnostics, err)
			return 1
		}
		formatted, err := compiler.FormatSource(raw, path)
		if err != nil {
			writeDiagnostic(stderr, *diagnostics, err)
			return 1
		}
		if *check {
			if string(raw) != string(formatted) {
				dirty = true
				if *diagnostics == "json" || *diagnostics == "toon" {
					line, column := firstFormatterDiffPosition(raw, formatted)
					writeDiagnosticObject(stderr, *diagnostics, compiler.Diagnostic{
						Code:     compiler.DiagnosticCodeFormatterCheck,
						Message:  "not formatted",
						File:     path,
						Line:     line,
						Column:   column,
						Severity: "error",
						Hint:     "Run tetra fmt --write to update the file.",
					})
				} else {
					fmt.Fprintf(stderr, "%s: not formatted\n", path)
				}
			}
			continue
		}
		if *write {
			if string(raw) != string(formatted) {
				if err := os.WriteFile(path, formatted, 0o644); err != nil {
					writeDiagnostic(stderr, *diagnostics, err)
					return 1
				}
			}
			continue
		}
		fmt.Fprint(stdout, string(formatted))
	}
	if dirty {
		return 1
	}
	return 0
}

func firstFormatterDiffPosition(raw []byte, formatted []byte) (int, int) {
	line := 1
	column := 1
	limit := len(raw)
	if len(formatted) < limit {
		limit = len(formatted)
	}
	for i := 0; i < limit; i++ {
		if raw[i] != formatted[i] {
			return line, column
		}
		if raw[i] == '\n' {
			line++
			column = 1
			continue
		}
		column++
	}
	return line, column
}

// ---- source_files.go ----

func collectTetraFiles(paths []string) ([]string, error) {
	seen := map[string]struct{}{}
	var files []string
	for _, path := range paths {
		info, err := os.Stat(path)
		if err != nil {
			return nil, err
		}
		if !info.IsDir() {
			if isCLIManagedSourceFile(path) {
				if _, ok := seen[path]; !ok {
					seen[path] = struct{}{}
					files = append(files, path)
				}
			}
			continue
		}
		err = filepath.WalkDir(path, func(p string, d os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				if strings.HasPrefix(d.Name(), ".") && p != path {
					return filepath.SkipDir
				}
				return nil
			}
			if isCLIManagedSourceFile(p) {
				if _, ok := seen[p]; !ok {
					seen[p] = struct{}{}
					files = append(files, p)
				}
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	sort.Strings(files)
	return files, nil
}

func isCLIManagedSourceFile(path string) bool {
	if !compiler.IsSourceFile(path) {
		return false
	}
	base := filepath.Base(path)
	return base != compiler.CapsuleFileName && base != compiler.LegacyCapsuleFileName
}

var moduleDeclRE = regexp.MustCompile(`(?m)^\s*module\s+([A-Za-z0-9_.]+)\s*$`)

func modulePathFromSource(src []byte) string {
	m := moduleDeclRE.FindSubmatch(src)
	if len(m) != 2 {
		return ""
	}
	return string(m[1])
}

func moduleRelPath(module string) string {
	return moduleRelPathWithExtension(module, compiler.T4SourceExtension)
}

func moduleRootFromEntry(entryPath string, module string) (string, error) {
	absEntry, err := filepath.Abs(entryPath)
	if err != nil {
		return "", fmt.Errorf("resolve module root: %w", err)
	}
	root := absEntry
	for range strings.Split(module, ".") {
		root = filepath.Dir(root)
	}
	rel, err := filepath.Rel(root, absEntry)
	if err != nil {
		return "", fmt.Errorf("resolve module root: %w", err)
	}
	if !cliModuleRelPathMatches(module, rel) {
		return "", fmt.Errorf(
			"%s: module '%s' must be in %s (or legacy %s)",
			absEntry,
			module,
			moduleRelPathWithExtension(module, compiler.T4SourceExtension),
			moduleRelPathWithExtension(module, compiler.LegacyTetraSourceExtension),
		)
	}
	return root, nil
}

func moduleRelPathWithExtension(module string, extension string) string {
	return filepath.FromSlash(strings.ReplaceAll(module, ".", "/") + extension)
}

func cliModuleRelPathMatches(module, rel string) bool {
	cleanRel := filepath.Clean(rel)
	for _, ext := range compiler.SourceExtensions() {
		if cleanRel == filepath.Clean(moduleRelPathWithExtension(module, ext)) {
			return true
		}
	}
	return false
}
