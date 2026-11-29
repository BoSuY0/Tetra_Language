package mutate

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"golang.org/x/sys/unix"

	"tetra_language/tools/internal/verify"
	"tetra_language/tools/internal/verify/slot"
)

// Source identifies a sealed image whose owner keeps it reserved throughout a run.
type Source struct {
	Root  string
	Image slot.Image
}

type privateImage struct {
	root, parent string
	scratch      []string
}

func checkSource(ctx context.Context, source Source) error {
	if !filepath.IsAbs(source.Root) || !source.Image.Sealed || source.Image.Digest == "" {
		return fmt.Errorf("a reserved, identified sealed image is required")
	}
	resolved, err := filepath.EvalSymlinks(source.Root)
	if err != nil || resolved != filepath.Clean(source.Root) {
		return fmt.Errorf("sealed image path must not contain symlinks: %s", source.Root)
	}
	cmd := exec.CommandContext(ctx, "btrfs", "property", "get", "-ts", source.Root, "ro")
	out, err := cmd.CombinedOutput()
	if err != nil || strings.TrimSpace(string(out)) != "ro=true" {
		return fmt.Errorf("image is not a read-only Btrfs subvolume: %s: %v: %s",
			source.Root, err, strings.TrimSpace(string(out)))
	}
	manifest, err := slot.ReadManifest(source.Root)
	if err != nil {
		return err
	}
	if len(source.Image.Exceptions) != len(manifest.WritableInputExceptions) {
		return fmt.Errorf("sealed image is missing writable-input identities")
	}
	for _, path := range manifest.WritableInputExceptions {
		if _, ok := source.Image.Exceptions[path]; !ok {
			return fmt.Errorf("sealed image is missing writable-input identity: %s", path)
		}
	}
	return slot.CheckExceptions(source.Root, source.Image.Exceptions)
}

func checkWorkDir(liveRoot, workDir string) error {
	if !filepath.IsAbs(liveRoot) || !filepath.IsAbs(workDir) {
		return fmt.Errorf("live root and mutation work directory must be absolute")
	}
	cache, err := filepath.EvalSymlinks(filepath.Join(liveRoot, ".cache"))
	if err != nil {
		return err
	}
	work, err := filepath.EvalSymlinks(workDir)
	if err != nil {
		return err
	}
	rel, err := filepath.Rel(cache, work)
	if err != nil || rel == "." || !safeRelative(rel) {
		return fmt.Errorf("mutation work directory must be below the checkout .cache")
	}
	return nil
}

func cloneImage(ctx context.Context, source Source, workDir, slotDir string,
	mutant *Mutant, preSeal verify.PreSeal,
	retryHeadroom func(context.Context, string) error) (privateImage, error) {
	var image privateImage
	checkHeadroom := func(path string) error {
		err := slot.RequireMetadataHeadroom(ctx, path)
		var low *slot.MetadataHeadroomError
		if !errors.As(err, &low) || retryHeadroom == nil {
			return err
		}
		if err := retryHeadroom(ctx, path); err != nil {
			return errors.Join(low, err)
		}
		headroom, measured, err := slot.MetadataHeadroom(ctx, path)
		if err != nil {
			return errors.Join(low, err)
		}
		if !measured {
			return low
		}
		if headroom < 1<<30 {
			return &slot.MetadataHeadroomError{Bytes: headroom}
		}
		return nil
	}
	if err := checkHeadroom(workDir); err != nil {
		return image, err
	}
	parent, err := os.MkdirTemp(workDir, "mutant-")
	if err != nil {
		return image, err
	}
	image = privateImage{root: filepath.Join(parent, "image"), parent: parent}
	cmd := exec.CommandContext(ctx, "btrfs", "subvolume", "snapshot", source.Root, image.root)
	if out, err := cmd.CombinedOutput(); err != nil {
		_ = os.Remove(parent)
		return privateImage{}, fmt.Errorf("private snapshot: %w: %s", err, out)
	}
	if slotDir != "" {
		// Claim a unique name and move without replacing another owner's path.
		placeholder, err := os.MkdirTemp(slotDir, "mutant-")
		if err != nil {
			return image, err
		}
		if err := os.Remove(placeholder); err != nil {
			return image, err
		}
		if err := unix.Renameat2(unix.AT_FDCWD, image.root, unix.AT_FDCWD, placeholder,
			unix.RENAME_NOREPLACE); err != nil {
			return image, fmt.Errorf("place private trust slot: %w", err)
		}
		image.root = placeholder
	}
	manifest, err := slot.ReadManifest(source.Root)
	if err != nil {
		return image, err
	}
	image.scratch = append([]string(nil), manifest.Scratch...)
	// Btrfs represents nested subvolumes as unwritable inode-2 placeholders.
	// Replace only the empty placeholders with private writable subvolumes.
	for _, dir := range manifest.Scratch {
		path := filepath.Join(image.root, dir)
		if err := checkHeadroom(image.root); err != nil {
			return image, err
		}
		if err := os.Remove(path); err != nil {
			return image, fmt.Errorf("remove private scratch placeholder: %w", err)
		}
		cmd := exec.CommandContext(ctx, "btrfs", "subvolume", "create", path)
		if out, err := cmd.CombinedOutput(); err != nil {
			return image, fmt.Errorf("create private scratch: %w: %s", err, out)
		}
	}
	for _, exception := range manifest.WritableInputExceptions {
		if !source.Image.Exceptions[exception].Exists {
			continue
		}
		input, err := regularFile(source.Root, exception)
		if err != nil {
			return image, err
		}
		info, err := os.Stat(input)
		if err != nil {
			return image, err
		}
		raw, err := os.ReadFile(input)
		if err != nil {
			return image, err
		}
		output := filepath.Join(image.root, exception)
		if err := os.MkdirAll(filepath.Dir(output), 0o700); err != nil {
			return image, err
		}
		if err := os.WriteFile(output, raw, info.Mode().Perm()); err != nil {
			return image, err
		}
		if err := os.Chmod(output, info.Mode()); err != nil {
			return image, err
		}
	}
	if err := slot.CheckExceptions(source.Root, source.Image.Exceptions); err != nil {
		return image, err
	}
	if err := slot.CheckExceptions(image.root, source.Image.Exceptions); err != nil {
		return image, err
	}
	if mutant != nil {
		file, err := regularFile(image.root, mutant.Path)
		if err != nil {
			return image, err
		}
		raw, err := os.ReadFile(file)
		if err != nil {
			return image, err
		}
		if mutant.start < 0 || mutant.end > len(raw) || mutant.start >= mutant.end ||
			string(raw[mutant.start:mutant.end]) != mutant.Before {
			return image, fmt.Errorf("mutant does not match sealed source")
		}
		modified := make([]byte, 0, len(raw)+len(mutant.After))
		modified = append(modified, raw[:mutant.start]...)
		modified = append(modified, mutant.After...)
		modified = append(modified, raw[mutant.end:]...)
		if err := os.WriteFile(file, modified, 0); err != nil {
			return image, err
		}
	}
	if preSeal != nil {
		if err := preSeal.Prepare(ctx, image.root); err != nil {
			return image, fmt.Errorf("derive mutant trust: %w", err)
		}
	}
	cmd = exec.CommandContext(ctx, "btrfs", "property", "set", "-ts", image.root, "ro", "true")
	if out, err := cmd.CombinedOutput(); err != nil {
		return image, fmt.Errorf("seal private mutant: %w: %s", err, out)
	}
	return image, nil
}

// SourceCopy preserves the same sealed source bytes while the cold lease ends.
type SourceCopy struct {
	Source   Source
	image    privateImage
	identity string
}

// CopySource copies the reserved image, its exceptions, and caller-supplied
// immutable scratch inputs. A failed partial copy is returned for retention.
func CopySource(ctx context.Context, source Source, liveRoot, workDir, slotDir string,
	prepare verify.PreSeal, checks ...slot.MetadataHeadroomCheck) (*SourceCopy, error) {
	if len(checks) > 1 {
		return nil, fmt.Errorf("only one metadata headroom retry is allowed")
	}
	var retry slot.MetadataHeadroomCheck
	if len(checks) == 1 {
		retry = checks[0]
	}
	if err := checkWorkDir(liveRoot, workDir); err != nil {
		return nil, err
	}
	resolved, err := filepath.EvalSymlinks(slotDir)
	if err != nil || slotDir != filepath.Join(liveRoot, ".cache/v") || resolved != slotDir {
		return nil, fmt.Errorf("source copy requires the checkout's .cache/v")
	}
	if err := checkSource(ctx, source); err != nil {
		return nil, err
	}
	image, err := cloneImage(ctx, source, workDir, slotDir, nil, prepare, retry)
	if image.root == "" {
		return nil, err
	}
	copy := &SourceCopy{Source: Source{Root: image.root, Image: source.Image}, image: image}
	if err == nil {
		copy.identity, err = slot.Identity(ctx, image.root)
	}
	return copy, err
}

// Validate checks the recorded image identity and its scratch subvolumes.
func (copy *SourceCopy) Validate(ctx context.Context) error {
	return slot.ValidateRetainedCleanup(ctx, copy.image.root, copy.identity, copy.image.scratch)
}

// Discard removes only this copy after its jobs are known to be finished.
func (copy *SourceCopy) Discard(ctx context.Context) error {
	if err := copy.Validate(ctx); err != nil {
		return err
	}
	return copy.image.discard(ctx)
}

// discard is called only after all jobs have finished without scope uncertainty.
func (image privateImage) discard(ctx context.Context) error {
	if err := slot.Cleanup(ctx, image.root, image.scratch); err != nil {
		return fmt.Errorf("remove private snapshot %s: %w", image.root, err)
	}
	return os.Remove(image.parent)
}
