package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"tetra_language/internal/toon"
	"tetra_language/tools/internal/toonlegacy"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(arguments []string) error {
	flags := flag.NewFlagSet("toon-migrate", flag.ContinueOnError)
	inputPath := flags.String("in", "", "input path")
	outputPath := flags.String("out", "", "output path")
	inputFormat := flags.String("input-format", "", "legacy-toon or json")
	if err := flags.Parse(arguments); err != nil {
		return err
	}
	if *inputPath == "" || *outputPath == "" {
		return fmt.Errorf("--in and --out are required")
	}
	raw, err := os.ReadFile(*inputPath)
	if err != nil {
		return err
	}
	var canonical []byte
	switch *inputFormat {
	case "legacy-toon":
		canonical, err = toonlegacy.Convert(raw)
	case "json":
		canonical, err = toon.ConvertJSONToTOON(raw, toon.DefaultEncoderOptions())
	default:
		return fmt.Errorf("--input-format must be legacy-toon or json")
	}
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(*outputPath), 0o755); err != nil {
		return err
	}
	temp, err := os.CreateTemp(filepath.Dir(*outputPath), ".toon-migrate-*")
	if err != nil {
		return err
	}
	tempPath := temp.Name()
	defer os.Remove(tempPath)
	if err := temp.Chmod(0o644); err == nil {
		_, err = temp.Write(canonical)
	}
	if err == nil {
		err = temp.Sync()
	}
	if closeErr := temp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(tempPath, *outputPath)
}
