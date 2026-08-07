package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"tetra_language/internal/surface2buildmanifest"
)

func main() {
	producer, err := os.Executable()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Exit(run(os.Args[1:], producer, os.Stdout, os.Stderr))
}

func run(args []string, producerPath string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("surface-electron-build-manifest", flag.ContinueOnError)
	flags.SetOutput(stderr)
	appRoot := flags.String("app-root", "", "bounded Electron application source root")
	electron := flags.String("electron", "", "exact Electron release executable")
	electronVersion := flags.String("electron-version", "", "exact Electron semver")
	out := flags.String("out", "", "canonical output manifest")
	flags.Usage = func() {
		fmt.Fprintln(stdout, "usage: surface-electron-build-manifest --app-root DIR --electron FILE --electron-version X.Y.Z --out FILE")
	}
	if err := flags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if flags.NArg() != 0 || strings.TrimSpace(*appRoot) == "" || strings.TrimSpace(*electron) == "" || strings.TrimSpace(*electronVersion) == "" || strings.TrimSpace(*out) == "" {
		flags.Usage()
		return 2
	}
	appRootAbs, err := filepath.Abs(*appRoot)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	outAbs, err := filepath.Abs(*out)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	relativeOut, err := filepath.Rel(appRootAbs, outAbs)
	if err != nil || relativeOut == "." || (!filepath.IsAbs(relativeOut) && relativeOut != ".." && !strings.HasPrefix(relativeOut, ".."+string(filepath.Separator))) {
		fmt.Fprintln(stderr, "Electron manifest output must stay outside the hashed app root")
		return 1
	}
	entry := filepath.Join(*appRoot, "main.js")
	entryInfo, err := os.Lstat(entry)
	if err != nil || !entryInfo.Mode().IsRegular() || entryInfo.Mode()&os.ModeSymlink != 0 || entryInfo.Size() <= 0 {
		fmt.Fprintln(stderr, "Electron app source entry main.js is missing or invalid")
		return 1
	}
	units, closureSHA, err := surface2buildmanifest.CollectElectronSourceUnits(*appRoot)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	vcs, err := surface2buildmanifest.CaptureVCS(entry)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	manifest, err := surface2buildmanifest.CreateElectron(entry, *electron, *electronVersion, surface2buildmanifest.Provenance{
		CompilerVersion: surface2buildmanifest.ElectronProducerVersionV1, CompilerPath: producerPath,
		SourceClosureSHA256: closureSHA, SourceUnits: units, VCS: vcs,
	})
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	raw, err := surface2buildmanifest.Marshal(manifest)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if err := writeAtomic(*out, raw); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	fmt.Fprintf(stdout, "wrote canonical Electron %s manifest to %s\n", *electronVersion, *out)
	return 0
}

func writeAtomic(path string, raw []byte) error {
	path = filepath.Clean(path)
	if path == "." || filepath.Base(path) == "." {
		return fmt.Errorf("invalid output path")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	temp, err := os.CreateTemp(filepath.Dir(path), ".electron-manifest-*")
	if err != nil {
		return err
	}
	tempPath := temp.Name()
	defer os.Remove(tempPath)
	if err := temp.Chmod(0o600); err != nil {
		_ = temp.Close()
		return err
	}
	if _, err := temp.Write(raw); err != nil {
		_ = temp.Close()
		return err
	}
	if err := temp.Sync(); err != nil {
		_ = temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	return os.Rename(tempPath, path)
}
