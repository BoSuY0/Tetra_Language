package slot

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// PrepareCodeGraphCopy clones a captured index into this image's writable scratch.
// The sealed copy remains part of the full image identity.
func PrepareCodeGraphCopy(ctx context.Context, image string) (string, string, error) {
	if !filepath.IsAbs(image) || filepath.Clean(image) != image {
		return "", "", fmt.Errorf("CodeGraph image path is not absolute and clean")
	}
	resolved, err := filepath.EvalSymlinks(image)
	if err != nil || resolved != image {
		return "", "", fmt.Errorf("CodeGraph image path is unavailable or symbolic")
	}
	output, err := exec.CommandContext(ctx, "btrfs", "property", "get", "-ts", image, "ro").Output()
	if err != nil || strings.TrimSpace(string(output)) != "ro=true" {
		return "", "", fmt.Errorf("CodeGraph requires a sealed Btrfs image")
	}
	source := filepath.Join(image, ".codegraph")
	scratch := filepath.Join(image, ".cache")
	for _, path := range []string{source, scratch} {
		info, err := os.Lstat(path)
		if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return "", "", fmt.Errorf("CodeGraph input or scratch is unavailable: %s", path)
		}
	}
	dest, err := os.MkdirTemp(scratch, "codegraph-run-")
	if err != nil {
		return "", "", err
	}
	copyCmd := exec.CommandContext(ctx, "cp", "-a", "--reflink=always", "--", source+"/.", dest)
	if output, err := copyCmd.CombinedOutput(); err != nil {
		return "", "", fmt.Errorf("clone captured CodeGraph: %w: %s", err,
			strings.TrimSpace(string(output)))
	}
	sourceInfo, sourceErr := os.Lstat(source)
	destInfo, destErr := os.Lstat(dest)
	if sourceErr != nil || destErr != nil || sourceInfo.Mode() != destInfo.Mode() {
		return "", "", fmt.Errorf("CodeGraph copy directory mode differs")
	}
	want, err := Hash(ctx, source, nil)
	if err != nil {
		return "", "", err
	}
	got, err := Hash(ctx, dest, nil)
	if err != nil || got != want {
		return "", "", fmt.Errorf("CodeGraph copy differs from captured input")
	}
	return dest, want, nil
}
