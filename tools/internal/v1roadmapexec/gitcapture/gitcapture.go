// Package gitcapture implements the import-only, source-zero-write Git boundary.
package gitcapture

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

type codedError struct{ code, message string }

func (err *codedError) Error() string { return err.code + ": " + err.message }
func (err *codedError) Code() string  { return err.code }

func ErrorCode(err error) string {
	var coded interface{ Code() string }
	if errors.As(err, &coded) {
		return coded.Code()
	}
	return ""
}

type Capture struct {
	GitPath       string
	SourceRoot    string
	SchedulerRoot string
}

type Result struct {
	CapturedHead string
	BundleSHA256 string
	SourceSHA256 string
	BareRoot     string
}

type OverlayEntry struct {
	Path  string
	Mode  string
	Bytes []byte
}

func (capture Capture) Validate() error {
	if !filepath.IsAbs(capture.GitPath) || !filepath.IsAbs(capture.SourceRoot) || !filepath.IsAbs(capture.SchedulerRoot) {
		return &codedError{"BOOTSTRAP_PROFILE_FORBIDDEN", "Git and roots must be explicit absolute paths"}
	}
	source := filepath.Clean(capture.SourceRoot)
	scheduler := filepath.Clean(capture.SchedulerRoot)
	if scheduler == source || strings.HasPrefix(scheduler, source+string(filepath.Separator)) {
		return &codedError{"SOURCE_ROOT_WRITE", "scheduler-owned state cannot be inside the source repository"}
	}
	info, err := os.Lstat(capture.GitPath)
	if err != nil || !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 || info.Mode()&0o111 == 0 {
		return &codedError{"BOOTSTRAP_EXECUTABLE_UNTRUSTED", "Git path is not a regular bound executable"}
	}
	return nil
}

func SnapshotTree(root string) ([32]byte, error) {
	root = filepath.Clean(root)
	type row struct {
		path        string
		mode        fs.FileMode
		size, mtime int64
		content     [32]byte
		link        string
	}
	var rows []row
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if path == root {
			return nil
		}
		relative, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		item := row{path: filepath.ToSlash(relative), mode: info.Mode(), size: info.Size(), mtime: info.ModTime().UnixNano()}
		switch {
		case info.Mode().IsRegular():
			digest, err := digestFile(path)
			if err != nil {
				return err
			}
			item.content = digest
		case info.Mode()&os.ModeSymlink != 0:
			item.link, err = os.Readlink(path)
			if err != nil {
				return err
			}
		case info.IsDir():
		default:
			return fmt.Errorf("source snapshot rejects unsupported mode %s at %s", info.Mode(), relative)
		}
		rows = append(rows, item)
		return nil
	})
	if err != nil {
		return [32]byte{}, err
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].path < rows[j].path })
	preimage := []byte("tetra-source-metadata-snapshot-v1\x00")
	for _, item := range rows {
		preimage = appendFramed(preimage, []byte(item.path))
		var numeric [8]byte
		binary.BigEndian.PutUint64(numeric[:], uint64(item.mode))
		preimage = append(preimage, numeric[:]...)
		binary.BigEndian.PutUint64(numeric[:], uint64(item.size))
		preimage = append(preimage, numeric[:]...)
		binary.BigEndian.PutUint64(numeric[:], uint64(item.mtime))
		preimage = append(preimage, numeric[:]...)
		preimage = append(preimage, item.content[:]...)
		preimage = appendFramed(preimage, []byte(item.link))
	}
	return sha256.Sum256(preimage), nil
}

func (capture Capture) BundleAndImport(ctx context.Context, head, bundlePath, bareRoot string) (Result, error) {
	if err := capture.Validate(); err != nil {
		return Result{}, err
	}
	for _, output := range []string{bundlePath, bareRoot} {
		if !inside(capture.SchedulerRoot, output) || inside(capture.SourceRoot, output) {
			return Result{}, &codedError{"SOURCE_ROOT_WRITE", "bundle and bare repository must be scheduler-owned"}
		}
	}
	before, err := SnapshotTree(capture.SourceRoot)
	if err != nil {
		return Result{}, err
	}
	capturedHead, err := capture.git(ctx, "", "-C", capture.SourceRoot, "rev-parse", "--verify", head+"^{commit}")
	if err != nil {
		return Result{}, err
	}
	capturedHead = strings.TrimSpace(capturedHead)
	if err := os.MkdirAll(filepath.Dir(bundlePath), 0o700); err != nil {
		return Result{}, err
	}
	if _, err := capture.git(ctx, "", "-C", capture.SourceRoot, "bundle", "create", bundlePath, head); err != nil {
		return Result{}, err
	}
	bundleHeads, err := capture.git(ctx, "", "bundle", "list-heads", bundlePath)
	if err != nil || !bundleContainsHead(bundleHeads, capturedHead) {
		return Result{}, &codedError{"GIT_BUNDLE_INVALID", "bundle does not contain the exact captured HEAD"}
	}
	if _, err := capture.git(ctx, "", "bundle", "verify", bundlePath); err != nil {
		return Result{}, &codedError{"GIT_BUNDLE_INVALID", err.Error()}
	}
	if _, err := os.Stat(bareRoot); !os.IsNotExist(err) {
		return Result{}, &codedError{"GIT_IMPORT_MISMATCH", "bare destination must be absent"}
	}
	if _, err := capture.git(ctx, "", "init", "--bare", "--quiet", bareRoot); err != nil {
		return Result{}, err
	}
	if _, err := capture.git(ctx, "", "--git-dir", bareRoot, "fetch", "--no-tags", bundlePath, capturedHead+":refs/heads/baseline-parent"); err != nil {
		return Result{}, &codedError{"GIT_IMPORT_MISMATCH", err.Error()}
	}
	imported, err := capture.git(ctx, "", "--git-dir", bareRoot, "rev-parse", "refs/heads/baseline-parent^{commit}")
	if err != nil || strings.TrimSpace(imported) != capturedHead {
		return Result{}, &codedError{"GIT_IMPORT_MISMATCH", "imported commit differs from captured HEAD"}
	}
	after, err := SnapshotTree(capture.SourceRoot)
	if err != nil {
		return Result{}, err
	}
	if before != after {
		return Result{}, &codedError{"SOURCE_ROOT_DRIFT", "source files or .git metadata changed during capture"}
	}
	bundleDigest, err := digestFile(bundlePath)
	if err != nil {
		return Result{}, err
	}
	return Result{CapturedHead: capturedHead, BundleSHA256: hex.EncodeToString(bundleDigest[:]), SourceSHA256: hex.EncodeToString(before[:]), BareRoot: bareRoot}, nil
}

func (capture Capture) CreateBaselineCommit(ctx context.Context, bareRoot, parent, planAuthority string, overlay []OverlayEntry) (string, error) {
	if err := capture.Validate(); err != nil {
		return "", err
	}
	if !inside(capture.SchedulerRoot, bareRoot) || inside(capture.SourceRoot, bareRoot) {
		return "", &codedError{"SOURCE_ROOT_WRITE", "bare repository must be scheduler-owned"}
	}
	index, err := os.CreateTemp(capture.SchedulerRoot, "baseline-index-")
	if err != nil {
		return "", err
	}
	indexPath := index.Name()
	if err := index.Close(); err != nil {
		return "", err
	}
	if err := os.Remove(indexPath); err != nil {
		return "", err
	}
	defer os.Remove(indexPath)
	if _, err := capture.git(ctx, indexPath, "--git-dir", bareRoot, "read-tree", parent+"^{tree}"); err != nil {
		return "", err
	}
	for _, entry := range overlay {
		if entry.Path == "" || filepath.IsAbs(entry.Path) || strings.Contains(entry.Path, "..") {
			return "", &codedError{"PROTECTED_OVERLAY_MISMATCH", "overlay path is not repository-relative"}
		}
		object, err := capture.gitInput(ctx, indexPath, bareRoot, entry.Bytes, "hash-object", "-w", "--stdin")
		if err != nil {
			return "", err
		}
		mode := entry.Mode
		if mode == "" {
			mode = "100644"
		}
		if _, err := capture.git(ctx, indexPath, "--git-dir", bareRoot, "update-index", "--add", "--cacheinfo", mode+","+strings.TrimSpace(object)+","+entry.Path); err != nil {
			return "", err
		}
	}
	tree, err := capture.git(ctx, indexPath, "--git-dir", bareRoot, "write-tree")
	if err != nil {
		return "", err
	}
	timestampText, err := capture.git(ctx, "", "--git-dir", bareRoot, "show", "-s", "--format=%ct", parent)
	if err != nil {
		return "", err
	}
	timestamp, err := strconv.ParseInt(strings.TrimSpace(timestampText), 10, 64)
	if err != nil || timestamp == 1<<63-1 {
		return "", &codedError{"COMMIT_TREE_INPUT_MISMATCH", "parent timestamp is invalid"}
	}
	message := "tetra v1 roadmap execution baseline\n\nPlan-Authority: " + planAuthority + "\n"
	extraEnv := []string{
		"GIT_AUTHOR_NAME=Tetra Roadmap Executor", "GIT_AUTHOR_EMAIL=roadmap-executor@tetra.invalid",
		"GIT_COMMITTER_NAME=Tetra Roadmap Executor", "GIT_COMMITTER_EMAIL=roadmap-executor@tetra.invalid",
		fmt.Sprintf("GIT_AUTHOR_DATE=%d +0000", timestamp+1), fmt.Sprintf("GIT_COMMITTER_DATE=%d +0000", timestamp+1),
	}
	commit, err := capture.gitWithEnv(ctx, indexPath, extraEnv, "--git-dir", bareRoot, "-c", "commit.gpgSign=false", "-c", "core.hooksPath=/dev/null", "commit-tree", strings.TrimSpace(tree), "-p", parent, "-m", message)
	if err != nil {
		return "", err
	}
	commit = strings.TrimSpace(commit)
	if len(commit) != 40 {
		return "", &codedError{"BASELINE_COMMIT_NONDETERMINISTIC", "commit-tree returned a non-SHA1 object ID"}
	}
	return commit, nil
}

func (capture Capture) git(ctx context.Context, indexPath string, argv ...string) (string, error) {
	return capture.gitWithEnv(ctx, indexPath, nil, argv...)
}

func (capture Capture) gitWithEnv(ctx context.Context, indexPath string, extra []string, argv ...string) (string, error) {
	command := exec.CommandContext(ctx, capture.GitPath, argv...)
	command.Env = capture.environment(indexPath, extra)
	output, err := command.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("capsule git %v: %w: %s", argv, err, output)
	}
	return string(output), nil
}

func (capture Capture) gitInput(ctx context.Context, indexPath, bareRoot string, input []byte, argv ...string) (string, error) {
	arguments := append([]string{"--git-dir", bareRoot}, argv...)
	command := exec.CommandContext(ctx, capture.GitPath, arguments...)
	command.Env = capture.environment(indexPath, nil)
	command.Stdin = bytes.NewReader(input)
	output, err := command.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("capsule git %v: %w: %s", arguments, err, output)
	}
	return string(output), nil
}

func (capture Capture) environment(indexPath string, extra []string) []string {
	home := filepath.Join(capture.SchedulerRoot, "git-home")
	_ = os.MkdirAll(home, 0o700)
	environment := []string{
		"HOME=" + home, "LANG=C.UTF-8", "LC_ALL=C.UTF-8", "TZ=UTC",
		"GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_OPTIONAL_LOCKS=0", "GIT_TERMINAL_PROMPT=0",
		"GIT_CONFIG_COUNT=2", "GIT_CONFIG_KEY_0=core.hooksPath", "GIT_CONFIG_VALUE_0=/dev/null",
		"GIT_CONFIG_KEY_1=commit.gpgSign", "GIT_CONFIG_VALUE_1=false",
	}
	if indexPath != "" {
		environment = append(environment, "GIT_INDEX_FILE="+indexPath)
	}
	environment = append(environment, extra...)
	sort.Strings(environment)
	return environment
}

func inside(root, candidate string) bool {
	root = filepath.Clean(root)
	candidate = filepath.Clean(candidate)
	return candidate == root || strings.HasPrefix(candidate, root+string(filepath.Separator))
}

func appendFramed(output, value []byte) []byte {
	var length [4]byte
	binary.BigEndian.PutUint32(length[:], uint32(len(value)))
	return append(append(output, length[:]...), value...)
}

func digestFile(path string) ([32]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return [32]byte{}, err
	}
	defer file.Close()
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return [32]byte{}, err
	}
	var digest [32]byte
	copy(digest[:], hash.Sum(nil))
	return digest, nil
}

func bundleContainsHead(output, capturedHead string) bool {
	for _, line := range strings.Split(output, "\n") {
		fields := strings.Fields(line)
		if len(fields) == 2 && fields[0] == capturedHead {
			return true
		}
	}
	return false
}
