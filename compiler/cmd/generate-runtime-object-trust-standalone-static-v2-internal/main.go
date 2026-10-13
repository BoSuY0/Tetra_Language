package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	// The standalone-static provider replay decodes x86-64 instructions.
	_ "tetra_language/compiler/internal/backend/x64decode/xarchdecoder"
	"tetra_language/compiler/runtimeobjecttrustgen"
)

const (
	standaloneStaticGoOutputV2 = "compiler/internal/runtimeobjecttrust/generated_linux_x64_" +
		"standalone_static_v2.go"
	standaloneStaticInventoryOutputV2 = "docs/contracts/runtime/runtime-object-trust-manifest." +
		"standalone-static.v2.json"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	flags := flag.NewFlagSet(
		"generate-runtime-object-trust-standalone-static-v2",
		flag.ContinueOnError,
	)
	target := flags.String("target", "", "exact positive target")
	goOutput := flags.String("out-go", "", "exact generated Go path")
	inventoryOutput := flags.String("inventory", "", "exact inventory path")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 || *target != "linux-x64" ||
		filepath.ToSlash(*goOutput) != standaloneStaticGoOutputV2 ||
		filepath.ToSlash(*inventoryOutput) != standaloneStaticInventoryOutputV2 {
		return fmt.Errorf("standalone static V2: arguments do not match the two exact output paths")
	}
	root, err := os.Getwd()
	if err != nil {
		return err
	}
	if err := runtimeobjecttrustgen.RequireStandaloneStaticOuterWorkspaceV2(root); err != nil {
		return err
	}
	if err := checkOutputPathsV2(root); err != nil {
		return err
	}
	bundle, err := runtimeobjecttrustgen.BuildStandaloneStaticBundleV2(root)
	if err != nil {
		return err
	}
	if err := runtimeobjecttrustgen.VerifyStandaloneStaticModuleCacheV2(
		root,
		bundle.Closure,
	); err != nil {
		return err
	}
	goBytes, err := runtimeobjecttrustgen.RenderLinuxStandaloneStaticGoV2(bundle)
	if err != nil {
		return err
	}
	inventoryBytes, err := runtimeobjecttrustgen.RenderStandaloneStaticInventoryV2(bundle)
	if err != nil {
		return err
	}
	if err := checkOutputPathsV2(root); err != nil {
		return err
	}
	return writeExactPairV2(root, goBytes, inventoryBytes)
}

func checkOutputPathsV2(root string) error {
	if _, err := os.Stat(filepath.Join(root, "go.work")); err != nil {
		return fmt.Errorf("standalone static V2: repository root required: %w", err)
	}
	for _, relative := range []string{standaloneStaticGoOutputV2, standaloneStaticInventoryOutputV2} {
		current := root
		for _, component := range strings.Split(relative, "/") {
			current = filepath.Join(current, component)
			info, err := os.Lstat(current)
			if os.IsNotExist(err) {
				continue
			}
			if err != nil {
				return err
			}
			if info.Mode()&os.ModeSymlink != 0 {
				return fmt.Errorf("standalone static V2: output path contains a symlink")
			}
		}
	}
	return nil
}

type stagedExactOutputV2 struct {
	path       string
	newPath    string
	oldPath    string
	newBytes   []byte
	oldBytes   []byte
	oldMode    os.FileMode
	newInfo    os.FileInfo
	oldInfo    os.FileInfo
	hadOld     bool
	keepBackup bool
}

func (output *stagedExactOutputV2) cleanup() {
	if output.newPath != "" {
		_ = os.Remove(output.newPath)
	}
	if output.oldPath != "" && !output.keepBackup {
		_ = os.Remove(output.oldPath)
	}
}

func stageExactOutputV2(root, relative string, raw []byte) (stagedExactOutputV2, error) {
	absolute := filepath.Join(root, filepath.FromSlash(relative))
	output := stagedExactOutputV2{path: absolute}
	info, err := os.Lstat(absolute)
	switch {
	case os.IsNotExist(err):
	case err != nil:
		return output, err
	case !info.Mode().IsRegular():
		return output, fmt.Errorf("standalone static V2: output is not a regular file: %s", relative)
	default:
		output.hadOld = true
		output.oldInfo = info
		output.oldMode = info.Mode().Perm()
		output.oldBytes, err = os.ReadFile(absolute)
		if err != nil {
			return output, err
		}
	}
	output.newPath, err = stageExactBytesV2(filepath.Dir(absolute), raw, 0o644)
	if err != nil {
		return output, err
	}
	output.newBytes = append([]byte(nil), raw...)
	output.newInfo, err = os.Lstat(output.newPath)
	if err != nil {
		output.cleanup()
		return stagedExactOutputV2{}, err
	}
	if output.hadOld {
		output.oldPath, err = stageExactBytesV2(filepath.Dir(absolute), output.oldBytes, output.oldMode)
		if err != nil {
			output.cleanup()
			return stagedExactOutputV2{}, err
		}
	}
	return output, nil
}

func stageExactBytesV2(directory string, raw []byte, mode os.FileMode) (string, error) {
	temporary, err := os.CreateTemp(directory, ".rtm-standalone-static-v2-*")
	if err != nil {
		return "", err
	}
	name := temporary.Name()
	if err := temporary.Chmod(mode); err != nil {
		_ = temporary.Close()
		_ = os.Remove(name)
		return "", err
	}
	if _, err := temporary.Write(raw); err != nil {
		_ = temporary.Close()
		_ = os.Remove(name)
		return "", err
	}
	if err := temporary.Sync(); err != nil {
		_ = temporary.Close()
		_ = os.Remove(name)
		return "", err
	}
	if err := temporary.Close(); err != nil {
		_ = os.Remove(name)
		return "", err
	}
	return name, nil
}

func (output *stagedExactOutputV2) stillMatchesOld() error {
	current, err := os.Lstat(output.path)
	if !output.hadOld {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("standalone static V2: output appeared after staging: %s", output.path)
	}
	if err != nil || !current.Mode().IsRegular() || current.Mode().Perm() != output.oldMode ||
		!os.SameFile(current, output.oldInfo) {
		return fmt.Errorf("standalone static V2: output changed after staging: %s", output.path)
	}
	raw, err := os.ReadFile(output.path)
	if err != nil || !bytes.Equal(raw, output.oldBytes) {
		return fmt.Errorf("standalone static V2: output bytes changed after staging: %s", output.path)
	}
	return nil
}

func (output *stagedExactOutputV2) stillMatchesNew() error {
	current, err := os.Lstat(output.path)
	if err != nil || !current.Mode().IsRegular() || current.Mode().Perm() != 0o644 ||
		!os.SameFile(current, output.newInfo) {
		return fmt.Errorf(
			"standalone static V2: published output changed before rollback: %s",
			output.path,
		)
	}
	raw, err := os.ReadFile(output.path)
	if err != nil || !bytes.Equal(raw, output.newBytes) {
		return fmt.Errorf(
			"standalone static V2: published output bytes changed before rollback: %s",
			output.path,
		)
	}
	return nil
}

func (output *stagedExactOutputV2) restoreAfterFailure() error {
	if err := output.stillMatchesNew(); err != nil {
		output.keepBackup = true
		if output.oldPath != "" {
			return fmt.Errorf("%w; recover prior output from %s", err, output.oldPath)
		}
		return err
	}
	if output.hadOld {
		if err := os.Rename(output.oldPath, output.path); err != nil {
			output.keepBackup = true
			return fmt.Errorf(
				"standalone static V2: rollback failed; recover %s from %s: %w",
				output.path,
				output.oldPath,
				err,
			)
		}
		output.oldPath = ""
		return nil
	}
	if err := os.Remove(output.path); err != nil {
		return fmt.Errorf("standalone static V2: rollback failed; remove %s: %w", output.path, err)
	}
	return nil
}

// writeExactPairV2 stages both outputs before publication. The output paths
// are in different directories, so a crash or a concurrent reader can still
// observe one rename before the other. Selection must verify both final pins.
func writeExactPairV2(root string, goRaw, inventoryRaw []byte) error {
	return writeExactPairWithRenameV2(root, goRaw, inventoryRaw, os.Rename)
}

func writeExactPairWithRenameV2(
	root string,
	goRaw, inventoryRaw []byte,
	rename func(string, string) error,
) error {
	goOutput, err := stageExactOutputV2(root, standaloneStaticGoOutputV2, goRaw)
	if err != nil {
		return err
	}
	defer goOutput.cleanup()
	inventoryOutput, err := stageExactOutputV2(root, standaloneStaticInventoryOutputV2, inventoryRaw)
	if err != nil {
		return err
	}
	defer inventoryOutput.cleanup()
	if err := goOutput.stillMatchesOld(); err != nil {
		return err
	}
	if err := inventoryOutput.stillMatchesOld(); err != nil {
		return err
	}
	if err := rename(goOutput.newPath, goOutput.path); err != nil {
		return err
	}
	goOutput.newPath = ""
	if err := inventoryOutput.stillMatchesOld(); err != nil {
		return errors.Join(err, goOutput.restoreAfterFailure())
	}
	if err := rename(inventoryOutput.newPath, inventoryOutput.path); err != nil {
		return errors.Join(err, goOutput.restoreAfterFailure())
	}
	inventoryOutput.newPath = ""
	if err := errors.Join(goOutput.stillMatchesNew(), inventoryOutput.stillMatchesNew()); err != nil {
		return errors.Join(err, inventoryOutput.restoreAfterFailure(), goOutput.restoreAfterFailure())
	}
	return nil
}
