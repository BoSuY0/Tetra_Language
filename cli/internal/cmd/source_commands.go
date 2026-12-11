package cmd

import (
	"fmt"
	"io"
	"path/filepath"
	"regexp"
	"strings"
	"tetra_language/cli/internal/cmd/check"
	"tetra_language/cli/internal/cmd/diagnostic"
	"tetra_language/cli/internal/cmd/doc"
	"tetra_language/cli/internal/cmd/fmt"
	"tetra_language/compiler"
)

func (cli cliInvocation) runDoc(args []string, stdout, stderr io.Writer) int {
	return doc.Run(args, stdout, stderr, doc.Inputs{
		Path:  cli.path,
		Paths: cli.paths,
		DefaultSources: func() ([]string, error) {
			ctx, err := discoverCLIProject(cli.path("."))
			if err != nil || ctx == nil || !ctx.Found {
				return nil, err
			}
			return existingProjectSourcePaths(ctx), nil
		},
		CheckExamples: cli.runDocExamples,
	})
}

func (cli cliInvocation) resolveCheck(input string) (check.Input, error) {
	path, world, project, err := cli.resolveCLIInput(input)
	if err != nil {
		return check.Input{}, err
	}
	if err := validateDiscoveredProjectLock(project, ""); err != nil {
		return check.Input{}, err
	}
	return check.Input{Path: path, World: world, InProject: project != nil}, nil
}

func (cli cliInvocation) runCheck(args []string, stdout, stderr io.Writer) int {
	return check.Run(args, stdout, stderr, cli.workDir, cli.resolveCheck)
}

func (cli cliInvocation) runProve(args []string, stdout, stderr io.Writer) int {
	if len(args) != 1 || args[0] == "--help" || args[0] == "-h" {
		fmt.Fprintln(stderr, "usage: tetra prove <module>")
		if len(args) == 1 {
			return 0
		}
		return 2
	}
	input, err := cli.resolveCheck(args[0])
	var count int
	if err == nil {
		count, err = check.Prove(input)
	}
	if err != nil {
		diagnostic.Write(stderr, "text", err)
		return 1
	}
	fmt.Fprintf(stdout, "Proved %d obligations: %s\n", count, args[0])
	return 0
}

var (
	checkCLIFile                 = check.File
	runFmt                       = fmtcmd.Run
	collectTetraFiles            = fmtcmd.SourceFiles
	isCLIManagedSourceFile       = fmtcmd.IsSourceFile
	writeTargetRuntimeDiagnostic = diagnostic.TargetRuntime
	writeValidationDiagnostic    = diagnostic.Validation
	writeDiagnosticWithHint      = diagnostic.WithHint
	validateDiagnosticsMode      = diagnostic.ValidateMode
	writeDiagnosticObject        = diagnostic.Object
	writeDiagnostic              = diagnostic.Write
)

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
