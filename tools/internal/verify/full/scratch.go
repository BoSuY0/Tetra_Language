package full

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	verifyexec "tetra_language/tools/internal/verify/exec"
	"tetra_language/tools/internal/verify/slot"
)

type scratchIdentity struct {
	ModuleCache string
	Toolchain   string
}

// scratchDigests includes bytes and modes, not just Go's reported version.
// Symlinks may only point inside one of the two trees whose content is hashed.
func scratchDigests(ctx context.Context, executor verifyexec.Executor, run, image,
	moduleCache string, pinned *os.File, env []string,
) (scratchIdentity, error) {
	var result scratchIdentity
	var output, stderr bytes.Buffer
	deadline, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	outcome, err := executor.Run(deadline, verifyexec.Job{RunKey: run, Name: "go toolchain path",
		Class: "cold", Dir: image, Env: env, Argv: []string{"go", "env", "GOROOT"},
		CompilerWeight: 1, MemoryMiB: 256, CPUBudgetSeconds: 60, Stdout: &output, Stderr: &stderr})
	if err != nil || deadline.Err() != nil || outcome.ExitCode != 0 || outcome.CPUBudgetExceeded {
		return result, errors.Join(errors.New("cannot identify Go toolchain"), err, deadline.Err())
	}
	toolchain := strings.TrimSpace(output.String())
	if !filepath.IsAbs(toolchain) || strings.ContainsAny(toolchain, "\n\r") {
		return result, fmt.Errorf("invalid Go toolchain path: %q", output.String())
	}
	originalModule := moduleCache
	var pinnedRoot string
	if pinned != nil {
		info, err := pinned.Stat()
		if err != nil || !info.IsDir() || toolchain != filepath.Join(moduleCache, ".verify-toolchain") {
			return result, errors.Join(errors.New("invalid pinned Go inputs"), err)
		}
		pinnedRoot = fmt.Sprintf("/proc/self/fd/%d/.", pinned.Fd())
		moduleCache = pinnedRoot
		toolchain = pinnedRoot + "/.verify-toolchain"
	} else {
		toolchain, err = filepath.EvalSymlinks(toolchain)
		if err != nil {
			return result, err
		}
		moduleCache, err = filepath.EvalSymlinks(moduleCache)
		if err != nil {
			return result, err
		}
	}
	moduleResolved, err := filepath.EvalSymlinks(moduleCache)
	if err != nil {
		return result, err
	}
	toolResolved, err := filepath.EvalSymlinks(toolchain)
	if err != nil {
		return result, err
	}
	for _, root := range []string{moduleCache, toolchain} {
		if err := checkScratchLinks(root, []string{moduleResolved, toolResolved}); err != nil {
			return result, err
		}
	}
	result.ModuleCache, err = slot.Hash(ctx, moduleCache, nil)
	if err != nil {
		return result, fmt.Errorf("hash module cache: %w", err)
	}
	result.Toolchain, err = slot.Hash(ctx, toolchain, nil)
	if err != nil {
		return result, fmt.Errorf("hash toolchain: %w", err)
	}
	output.Reset()
	stderr.Reset()
	launcherDeadline, cancelLauncher := context.WithTimeout(ctx, time.Minute)
	defer cancelLauncher()
	outcome, err = executor.Run(launcherDeadline, verifyexec.Job{RunKey: run, Name: "go launcher path",
		Class: "cold", Dir: image, Env: env,
		Argv:           []string{"bash", "-euo", "pipefail", "-c", "command -v go"},
		CompilerWeight: 1, MemoryMiB: 256, CPUBudgetSeconds: 60, Stdout: &output, Stderr: &stderr})
	launcher := strings.TrimSpace(output.String())
	if err != nil || launcherDeadline.Err() != nil || outcome.ExitCode != 0 ||
		outcome.CPUBudgetExceeded ||
		!filepath.IsAbs(launcher) || strings.ContainsAny(launcher, "\n\r") {
		return scratchIdentity{}, errors.Join(errors.New("cannot identify Go launcher"),
			err, launcherDeadline.Err())
	}
	if pinnedRoot != "" {
		if launcher != filepath.Join(originalModule, ".verify-toolchain", "bin", "go") {
			return scratchIdentity{}, errors.New("Go launcher is outside pinned inputs")
		}
		launcher = pinnedRoot + "/.verify-toolchain/bin/go"
	} else {
		launcher, err = filepath.EvalSymlinks(launcher)
		if err != nil {
			return scratchIdentity{}, err
		}
	}
	file, err := os.Open(launcher)
	if err != nil {
		return scratchIdentity{}, err
	}
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		_ = file.Close()
		return scratchIdentity{}, errors.Join(errors.New("Go launcher is not a regular file"), err)
	}
	hash := sha256.New()
	_, _ = fmt.Fprintf(hash, "%s:%d:", result.Toolchain, info.Mode())
	_, err = io.Copy(hash, file)
	closeErr := file.Close()
	if err != nil || closeErr != nil {
		return scratchIdentity{}, errors.Join(err, closeErr)
	}
	result.Toolchain = "sha256:" + hex.EncodeToString(hash.Sum(nil))
	if result.ModuleCache == "" || result.Toolchain == "" {
		return scratchIdentity{}, errors.New("empty scratch digest")
	}
	return result, nil
}

func checkScratchLinks(root string, covered []string) error {
	return filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.Type()&fs.ModeSymlink == 0 {
			if !entry.IsDir() && !entry.Type().IsRegular() {
				return fmt.Errorf("unsupported scratch input: %s", path)
			}
			return nil
		}
		target, err := filepath.EvalSymlinks(path)
		if err != nil {
			return err
		}
		for _, base := range covered {
			rel, relErr := filepath.Rel(base, target)
			if relErr == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
				return nil
			}
		}
		return fmt.Errorf("scratch symlink is outside the hashed trees: %s", path)
	})
}
