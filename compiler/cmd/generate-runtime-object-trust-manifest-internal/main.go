package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"tetra_language/compiler/runtimeobjecttrustgen"
)

const (
	linuxOutputV1     = "compiler/internal/runtimeobjecttrust/generated_linux_x64_v1.go"
	denialOutputV1    = "compiler/internal/runtimeobjecttrust/generated_denials_v1.go"
	inventoryOutputV1 = "docs/contracts/runtime/runtime-object-trust-manifest.v1.json"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	flags := flag.NewFlagSet("generate-runtime-object-trust-manifest", flag.ContinueOnError)
	target := flags.String("target", "", "positive target")
	denialTargets := flags.String("denial-targets", "", "comma-separated denial targets")
	outGo := flags.String("out-go", "", "generated Go output")
	inventory := flags.String("inventory", "", "generated inventory output")
	if err := flags.Parse(os.Args[1:]); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("runtime trust generator: unexpected positional arguments")
	}
	positive := *target == "linux-x64" && *denialTargets == "" &&
		filepath.ToSlash(*outGo) == linuxOutputV1 && filepath.ToSlash(*inventory) == inventoryOutputV1
	denial := *target == "" &&
		*denialTargets == "macos-x64,windows-x64,wasm32-wasi,wasm32-web" &&
		filepath.ToSlash(*outGo) == denialOutputV1 && *inventory == ""
	if !positive && !denial {
		return fmt.Errorf("runtime trust generator: arguments do not match an exact v1 generation mode")
	}
	root, err := os.Getwd()
	if err != nil {
		return err
	}
	if _, err := os.Stat(filepath.Join(root, "go.mod")); err != nil {
		return fmt.Errorf("runtime trust generator: repository root required: %w", err)
	}
	bundle, err := runtimeobjecttrustgen.BuildBundleV1(root)
	if err != nil {
		return err
	}
	if positive {
		goBytes, err := runtimeobjecttrustgen.RenderLinuxGoV1(bundle)
		if err != nil {
			return err
		}
		inventoryBytes, err := runtimeobjecttrustgen.RenderInventoryV1(bundle)
		if err != nil {
			return err
		}
		if err := writeExactV1(root, linuxOutputV1, goBytes); err != nil {
			return err
		}
		return writeExactV1(root, inventoryOutputV1, inventoryBytes)
	}
	goBytes, err := runtimeobjecttrustgen.RenderDenialsGoV1(bundle)
	if err != nil {
		return err
	}
	return writeExactV1(root, denialOutputV1, goBytes)
}

func writeExactV1(root, relative string, raw []byte) error {
	absolute := filepath.Join(root, filepath.FromSlash(relative))
	if err := os.MkdirAll(filepath.Dir(absolute), 0o755); err != nil {
		return err
	}
	temporary, err := os.CreateTemp(filepath.Dir(absolute), ".rtm-v1-*")
	if err != nil {
		return err
	}
	temporaryName := temporary.Name()
	remove := true
	defer func() {
		if remove {
			_ = os.Remove(temporaryName)
		}
	}()
	if err := temporary.Chmod(0o644); err != nil {
		_ = temporary.Close()
		return err
	}
	if _, err := temporary.Write(raw); err != nil {
		_ = temporary.Close()
		return err
	}
	if err := temporary.Sync(); err != nil {
		_ = temporary.Close()
		return err
	}
	if err := temporary.Close(); err != nil {
		return err
	}
	if err := os.Rename(temporaryName, absolute); err != nil {
		return err
	}
	remove = false
	return nil
}
