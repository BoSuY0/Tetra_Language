package doc

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"tetra_language/cli/internal/cmd/apidoc"
	"tetra_language/cli/internal/cmd/diagnostic"
	"tetra_language/compiler"
)

// Inputs resolves project source files and runs documentation examples.
type Inputs struct {
	Path           func(string) string
	Paths          func([]string) []string
	DefaultSources func() ([]string, error)
	CheckExamples  func([]string) error
}

func Run(args []string, stdout, stderr io.Writer, inputs Inputs) int {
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
	if !diagnostic.ValidateMode(stderr, *diagnostics) {
		return 2
	}
	paths := inputs.Paths(fs.Args())
	if len(paths) == 0 {
		var err error
		paths, err = inputs.DefaultSources()
		if err != nil {
			diagnostic.Write(stderr, *diagnostics, err)
			return 1
		}
	}
	docs, err := compiler.GenerateAPIDocs(paths)
	if err != nil {
		diagnostic.Write(stderr, *diagnostics, err)
		return 1
	}
	if err := inputs.CheckExamples(paths); err != nil {
		diagnostic.Write(stderr, *diagnostics, err)
		return 1
	}
	if *htmlPath != "" {
		if *outPath != "" && filepath.Clean(*htmlPath) == filepath.Clean(*outPath) {
			diagnostic.Validation(stderr, *diagnostics, "Markdown and HTML paths must differ")
			return 2
		}
		markup, err := apidoc.HTML(docs)
		if err == nil {
			err = writeAPIDocFile(inputs.Path(*htmlPath), markup)
		}
		if err != nil {
			diagnostic.Write(stderr, *diagnostics, err)
			return 1
		}
	}
	if *outPath == "" {
		fmt.Fprint(stdout, string(docs))
		return 0
	}
	*outPath = inputs.Path(*outPath)
	if err := writeAPIDocFile(*outPath, docs); err != nil {
		diagnostic.Write(stderr, *diagnostics, err)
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
