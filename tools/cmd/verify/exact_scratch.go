//go:build linux

package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	verifyfull "tetra_language/tools/internal/verify/full"
	"tetra_language/tools/internal/verify/slot"
)

func (l *fullLease) ScratchTreeDigests(ctx context.Context, path string, final bool) (
	verifyfull.ScratchIdentity, error,
) {
	result, err := l.exactScratch(ctx, "go-tree-hashes", path, "", final)
	return result.Scratch, err
}

func (l *fullLease) ScratchLauncherDigest(ctx context.Context, path, treeDigest string,
	final bool,
) (string, error) {
	result, err := l.exactScratch(ctx, "go-launcher-hash", path, treeDigest, final)
	return result.Scratch.Toolchain, err
}

func (l *fullLease) exactScratch(ctx context.Context, stage, path, digest string, final bool) (
	exactCaptureResult, error,
) {
	c, pinned := l.provider.exact, l.PinnedModuleCache()
	if c == nil || pinned == nil || l.exactCheckpoint == "" {
		return exactCaptureResult{}, errors.New("exact fingerprinting needs a pinned module lease")
	}
	if final {
		stage = "final-" + stage
	}
	parentFD := fmt.Sprintf("/proc/%d/fd/%d", os.Getpid(), pinned.Fd())
	return c.worker(ctx, stage, l.reserved.identity, l.exactCheckpoint, path, digest, parentFD)
}

func hashExactScratch(ctx context.Context, stage, target, sealed, identity, checkpoint,
	sourceTree string, inputs []string,
) (exactCaptureResult, error) {
	var result exactCaptureResult
	prefix := fmt.Sprintf("/proc/%d/fd/", os.Getppid())
	if len(inputs) != 3 || !strings.HasPrefix(inputs[2], prefix) ||
		strings.Trim(strings.TrimPrefix(inputs[2], prefix), "0123456789") != "" {
		return result, errors.New("exact Go hash worker needs the controller's module pin")
	}
	path, treeDigest, parentFD := inputs[0], inputs[1], inputs[2]
	image, err := readExactSealedImage(sealed, identity, checkpoint, sourceTree)
	if err != nil {
		return result, err
	}
	module := filepath.Join(target, ".cache/gomodcache")
	before, err := slot.Identity(ctx, module)
	if err != nil || before != image.ModuleID {
		return result, errors.Join(errors.New("exact Go hash worker lost the module subvolume"), err)
	}
	if err := requireReadOnlySubvolume(ctx, module); err != nil {
		return result, err
	}
	file, err := os.Open(parentFD)
	if err != nil {
		return result, err
	}
	defer file.Close()
	match := func() error {
		pinned, a := file.Stat()
		visible, b := os.Lstat(module)
		if a != nil || b != nil || !pinned.IsDir() || !os.SameFile(pinned, visible) {
			return errors.Join(errors.New("exact Go hash path differs from its pinned inode"), a, b)
		}
		return nil
	}
	if err := match(); err != nil {
		return result, err
	}
	switch stage {
	case "go-tree-hashes", "final-go-tree-hashes":
		result.Scratch, err = verifyfull.HashScratchTrees(ctx, module, path, file)
	case "go-launcher-hash", "final-go-launcher-hash":
		if !strings.HasPrefix(treeDigest, "sha256:") || len(treeDigest) != len("sha256:")+64 {
			return result, errors.New("exact launcher hash is missing its toolchain tree digest")
		}
		result.Scratch.Toolchain, err = verifyfull.HashScratchLauncher(ctx, module, path,
			treeDigest, file)
	}
	return result, errors.Join(err, match())
}
