package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"tetra_language/internal/surface2electron"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("surface-electron-package", flag.ContinueOnError)
	flags.SetOutput(stderr)
	archive := flags.String("archive", "", "pinned Electron release zip")
	appRoot := flags.String("app-root", "", "Electron Studio application source root")
	font := flags.String("font", "", "pinned NotoSans-UI font")
	out := flags.String("out", "", "new atomic package directory")
	flags.Usage = func() {
		fmt.Fprintln(stdout, "usage: surface-electron-package --archive FILE --app-root DIR --font FILE --out DIR")
	}
	if err := flags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if flags.NArg() != 0 || strings.TrimSpace(*archive) == "" || strings.TrimSpace(*appRoot) == "" || strings.TrimSpace(*font) == "" || strings.TrimSpace(*out) == "" {
		flags.Usage()
		return 2
	}
	result, err := surface2electron.BuildPackage(surface2electron.PackageSpec{Archive: *archive, AppRoot: *appRoot, Font: *font, OutputDir: *out})
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	fmt.Fprintf(stdout, "packaged %d files / %d bytes; executable=%s app=%s\n", result.FileCount, result.Bytes, result.Executable, result.AppRoot)
	return 0
}
