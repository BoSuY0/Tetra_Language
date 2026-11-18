package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"tetra_language/tools/internal/verify/admission"
	"tetra_language/tools/internal/verify/filehash"
	"tetra_language/tools/internal/verify/ledger"
	"tetra_language/tools/internal/verify/selector"
	"tetra_language/tools/internal/verify/slot"
)

type sharedExecution struct {
	store  admission.Sharing
	owner  bool
	joined bool
}

// shareKeys bind the complete sealed bytes and the execution environment for
// each fixed slot. Internal slot paths are never omitted from the key.
func shareKeys(ctx context.Context, req spec, image slot.Image, manifest slot.Manifest,
	tests []selector.Test, number int, log *ledger.Writer) ([]string, []string, error) {
	cache, _ := filehash.Open(filepath.Join(req.Root, ".cache/verify/path-file-hashes.json"))
	started := time.Now()
	toolsHash, metadataOnly, err := pathToolsDigestWithCache(ctx, os.Getenv("PATH"), cache)
	_ = log.Append(ledger.TimedEvent{Time: time.Now(), Kind: "share_path_hash",
		Seconds: time.Since(started).Seconds()})
	if err != nil {
		return nil, nil, err
	}
	started = time.Now()
	fullHash, err := slot.Hash(ctx, filepath.Join(req.Root, ".cache/v", strconv.Itoa(number)),
		manifest.Scratch)
	_ = log.Append(ledger.TimedEvent{Time: time.Now(), Kind: "share_image_hash",
		Seconds: time.Since(started).Seconds()})
	if err != nil {
		return nil, nil, err
	}
	executable, err := os.Executable()
	if err != nil {
		return nil, nil, err
	}
	executableHash, err := fileDigest(executable)
	if err != nil {
		return nil, nil, err
	}
	goPath, err := execToolPath("go", os.Getenv("PATH"))
	if err != nil {
		return nil, nil, err
	}
	goRoot := filepath.Dir(filepath.Dir(goPath))
	started = time.Now()
	goTools, goMetadata, err := pathToolsDigestWithCache(ctx,
		filepath.Join(goRoot, "pkg/tool/linux_amd64"), cache)
	_ = log.Append(ledger.TimedEvent{Time: time.Now(), Kind: "share_go_tools_hash",
		Seconds: time.Since(started).Seconds()})
	if err != nil {
		return nil, nil, err
	}
	metadataOnly = append(metadataOnly, goMetadata...)
	if cache != nil {
		_ = cache.Flush()
	}
	limits, err := os.ReadFile("/proc/self/limits")
	if err != nil {
		return nil, nil, err
	}
	kernel, err := os.ReadFile("/proc/sys/kernel/osrelease")
	if err != nil {
		return nil, nil, err
	}
	status, err := processIdentity()
	if err != nil {
		return nil, nil, err
	}
	keys := make([]string, 0, 4)
	for n := 1; n <= 4; n++ {
		value := struct {
			Version, Image, FullImage, Path, Environment, Tools, GoTools, Executable string
			Kernel, Limits, Process                                                  string
			Manifest                                                                 slot.Manifest
			Tests                                                                    []selector.Test
			OwnedPaths                                                               []string
			Budget                                                                   int64
			FailFast                                                                 bool
		}{"tetra.verify.share-key.v1", image.Digest, fullHash,
			filepath.Join(req.Root, ".cache/v", strconv.Itoa(n)),
			environmentDigest(jobEnvironment(req.Root, n)), toolsHash, goTools, executableHash,
			string(kernel), string(limits), status, manifest, tests, req.Options.OwnPaths,
			int64(req.Options.Budget), req.Options.FailFast}
		raw, err := json.Marshal(value)
		if err != nil {
			return nil, nil, err
		}
		sum := sha256.Sum256(raw)
		keys = append(keys, "sha256:"+hex.EncodeToString(sum[:]))
	}
	return keys, metadataOnly, nil
}

func processIdentity() (string, error) {
	raw, err := os.ReadFile("/proc/self/status")
	if err != nil {
		return "", err
	}
	var lines []string
	for _, line := range strings.Split(string(raw), "\n") {
		for _, prefix := range []string{"Uid:", "Gid:", "Groups:", "CapInh:", "CapPrm:",
			"CapEff:", "CapBnd:", "NoNewPrivs:", "Seccomp:", "Cpus_allowed_list:",
			"Mems_allowed_list:"} {
			if strings.HasPrefix(line, prefix) {
				lines = append(lines, line)
			}
		}
	}
	if len(lines) != 11 {
		return "", errors.New("process identity is incomplete")
	}
	return strings.Join(lines, "\n"), nil
}

func execToolPath(name, path string) (string, error) {
	for _, dir := range filepath.SplitList(path) {
		if !filepath.IsAbs(dir) {
			return "", errors.New("relative PATH prevents safe sharing")
		}
		candidate := filepath.Join(dir, name)
		info, err := os.Stat(candidate)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		if info.Mode().IsRegular() && info.Mode()&0o111 != 0 {
			return filepath.EvalSymlinks(candidate)
		}
	}
	return "", fmt.Errorf("PATH does not contain %s", name)
}

type pathTool struct {
	name, candidate, resolved string
	info                      os.FileInfo
	metadataOnly              bool
}

func pathToolsInventory(ctx context.Context, path string) ([]pathTool, []string, error) {
	if os.Getuid() != os.Geteuid() || os.Getgid() != os.Getegid() {
		return nil, nil, errors.New("different real and effective IDs prevent safe sharing")
	}
	seen := map[string]bool{}
	var found []pathTool
	var missing []string
	for _, dir := range filepath.SplitList(path) {
		if !filepath.IsAbs(dir) {
			return nil, nil, errors.New("relative PATH prevents safe sharing")
		}
		entries, err := os.ReadDir(dir)
		if errors.Is(err, os.ErrNotExist) {
			missing = append(missing, dir)
			continue
		}
		if err != nil {
			return nil, nil, err
		}
		for _, entry := range entries {
			if err := ctx.Err(); err != nil {
				return nil, nil, err
			}
			if seen[entry.Name()] {
				continue
			}
			candidate := filepath.Join(dir, entry.Name())
			info, err := os.Stat(candidate)
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			if err != nil {
				return nil, nil, err
			}
			if !info.Mode().IsRegular() || info.Mode()&0o111 == 0 {
				continue
			}
			if err := syscall.Access(candidate, 1); errors.Is(err, syscall.EACCES) {
				continue
			} else if err != nil {
				return nil, nil, err
			}
			readErr := syscall.Access(candidate, 4)
			if readErr != nil && !errors.Is(readErr, syscall.EACCES) {
				return nil, nil, readErr
			}
			resolved, err := filepath.EvalSymlinks(candidate)
			if err != nil {
				return nil, nil, err
			}
			seen[entry.Name()] = true
			found = append(found, pathTool{entry.Name(), candidate, resolved, info, readErr != nil})
		}
	}
	return found, missing, nil
}

// Readable tools bind content. Unreadable executables bind their full stat identity.
func pathToolsDigest(ctx context.Context, path string) (string, error) {
	value, _, err := pathToolsDigestWithCache(ctx, path, nil)
	return value, err
}

func pathToolsDigestWithCache(ctx context.Context, path string,
	cache *filehash.Cache) (string, []string, error) {
	tools, missing, err := pathToolsInventory(ctx, path)
	if err != nil {
		return "", nil, err
	}
	hash := sha256.New()
	for _, dir := range missing {
		fmt.Fprintf(hash, "missing:%s\n", dir)
	}
	digests := map[string]string{}
	var metadataOnly []string
	for _, item := range tools {
		if err := ctx.Err(); err != nil {
			return "", nil, err
		}
		var sum string
		if item.metadataOnly {
			sum, err = filehash.Identity(item.info)
			if err != nil {
				return "", nil, err
			}
			sum = "metadata:" + sum
			metadataOnly = append(metadataOnly, item.candidate)
		} else if value, ok := digests[item.resolved]; ok {
			sum = value
		} else {
			if cache != nil {
				sum, _, err = cache.Digest(ctx, item.resolved)
			} else {
				sum, err = fileDigest(item.resolved)
			}
			if err != nil {
				return "", nil, err
			}
			digests[item.resolved] = sum
		}
		current, err := os.Stat(item.candidate)
		if err != nil {
			return "", nil, fmt.Errorf("PATH tool changed while hashing: %s", item.candidate)
		}
		before, beforeErr := filehash.Identity(item.info)
		after, afterErr := filehash.Identity(current)
		if beforeErr != nil || afterErr != nil || before != after {
			return "", nil, fmt.Errorf("PATH tool changed while hashing: %s", item.candidate)
		}
		fmt.Fprintf(hash, "%q %q %s %s\n", item.name, item.resolved, item.info.Mode(), sum)
	}
	return hex.EncodeToString(hash.Sum(nil)), metadataOnly, nil
}

func fileDigest(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	before, err := f.Stat()
	if err != nil || !before.Mode().IsRegular() {
		return "", fmt.Errorf("tool is not a regular file: %s", path)
	}
	identity, err := filehash.Identity(before)
	if err != nil {
		return "", err
	}
	hash := sha256.New()
	if _, err := io.Copy(hash, f); err != nil {
		return "", err
	}
	after, err := f.Stat()
	if err != nil {
		return "", fmt.Errorf("tool changed while hashing: %s", path)
	}
	afterIdentity, err := filehash.Identity(after)
	if err != nil || afterIdentity != identity {
		return "", fmt.Errorf("tool changed while hashing: %s", path)
	}
	current, err := os.Stat(path)
	if err != nil {
		return "", fmt.Errorf("tool was replaced while hashing: %s", path)
	}
	currentIdentity, err := filehash.Identity(current)
	if err != nil || currentIdentity != identity {
		return "", fmt.Errorf("tool was replaced while hashing: %s", path)
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

func copyResults(source, target string) error {
	return copyRunFile(source, target, "results.jsonl")
}

func copyRunFile(source, target, name string) error {
	in, err := os.OpenFile(filepath.Join(source, name), os.O_RDONLY|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return err
	}
	defer in.Close()
	info, err := in.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return errors.Join(errors.New("run file is not regular"), err)
	}
	out, err := os.OpenFile(filepath.Join(target, name), os.O_CREATE|os.O_EXCL|os.O_WRONLY,
		0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	if err == nil {
		err = out.Sync()
	}
	if closeErr := out.Close(); err == nil {
		err = closeErr
	}
	return err
}

func readJoinedReceipt(root string, view admission.ShareView, tests []selector.Test,
	environments map[string]bool, dir string) (ledger.Receipt, error) {
	var empty ledger.Receipt
	ownerDir, err := runDir(root, view.Run)
	if err != nil {
		return empty, err
	}
	r, err := ledger.ReadReceipt(ownerDir)
	if err != nil || r.Run != view.Run || r.Image != view.Image || r.Status != view.Status ||
		!r.Sealed || !environments[r.EnvironmentDigest] {
		return empty, fmt.Errorf("shared owner receipt does not match its registered work: %v", err)
	}
	actual := map[string]bool{}
	for _, result := range r.Results {
		actual[result.ID] = true
	}
	for _, test := range tests {
		if !actual[test.ID()] {
			return empty, fmt.Errorf("shared owner did not report %s", test.ID())
		}
	}
	if err := copyResults(ownerDir, dir); err != nil &&
		!(errors.Is(err, os.ErrNotExist) && r.Status != "passed" && r.Status != "failed") {
		return empty, err
	}
	if r.ScratchInventory != "" {
		if r.ScratchInventory != "scratch-files.jsonl" {
			return empty, errors.New("shared scratch inventory path is invalid")
		}
		if err := copyRunFile(ownerDir, dir, r.ScratchInventory); err != nil {
			return empty, fmt.Errorf("shared scratch inventory: %w", err)
		}
	}
	return r, nil
}
