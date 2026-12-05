package slot

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"tetra_language/tools/internal/verify/filehash"
)

type binaryHashCacheKey struct{}

// WithBinaryHashCache shares named binary reads within a quick request.
// Full image and proof hashes still read every file.
func WithBinaryHashCache(ctx context.Context) context.Context {
	return context.WithValue(ctx, binaryHashCacheKey{}, filehash.NewMemory())
}

// CaptureLive describes an unsealed live tree. The caller must hold the tree lock.
func CaptureLive(ctx context.Context, root string, m Manifest) (Image, error) {
	image := Image{Level: Quick}
	for _, name := range []string{
		"list", "create_image", "scratch", "cache_redirect_setup", "clone", "git_view", "seeds",
		"pre_seal", "seal",
	} {
		image.Phases = append(image.Phases, Phase{Name: name, Started: time.Now()})
	}
	started := time.Now()
	err := identify(ctx, root, m, &image, nil)
	p := Phase{Name: "identity", Started: started, Duration: time.Since(started)}
	if err != nil {
		p.Error = err.Error()
	}
	image.Phases = append(image.Phases, p)
	return image, err
}

// IdentifySealedQuick recomputes the quick identity with its captured dirty
// candidates. The caller must first verify that the image is read-only.
func IdentifySealedQuick(ctx context.Context, root string, m Manifest,
	candidates []string) (Image, error) {
	image := Image{Level: Quick, Sealed: true, QuickCandidates: append([]string{}, candidates...)}
	err := identify(ctx, root, m, &image, candidates)
	return image, err
}

func identify(ctx context.Context, root string, m Manifest, image *Image,
	candidates []string) error {
	exceptions, err := readExceptions(root, m.WritableInputExceptions)
	if err != nil {
		return err
	}
	var base string
	if image.Level == Quick {
		base, err = quickIdentity(ctx, root, m, !image.Sealed, candidates)
	} else if image.Level == Full && image.Sealed {
		base, err = Hash(ctx, root, m.Scratch)
		if err == nil {
			image.GitTree, err = gitTree(ctx, root, exceptions)
		}
	} else {
		return fmt.Errorf("full identity requires a sealed image")
	}
	if err != nil {
		return err
	}
	image.Digest = imageDigest(base, exceptions)
	image.Exceptions = exceptionStates(exceptions)
	return nil
}

func gitOutput(ctx context.Context, root string, args ...string) ([]byte, error) {
	command := append([]string{"-c", "core.fsmonitor=false"}, args...)
	cmd := exec.CommandContext(ctx, "git", command...)
	cmd.Dir = root
	for _, value := range os.Environ() {
		if !strings.HasPrefix(value, "GIT_OPTIONAL_LOCKS=") {
			cmd.Env = append(cmd.Env, value)
		}
	}
	cmd.Env = append(cmd.Env, "GIT_OPTIONAL_LOCKS=0")
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("git %s: %w", strings.Join(args, " "), err)
	}
	return out, nil
}

func dirtyPaths(ctx context.Context, root string, live bool) ([]string, error) {
	var args []string
	if live {
		// The source index can compare ctime; the reflinked view cannot.
		args = append(args, "-c", "core.checkStat=default", "-c", "core.trustctime=true")
	}
	args = append(args, "ls-files", "-z", "--modified", "--deleted", "--others",
		"--exclude-standard")
	raw, err := gitOutput(ctx, root, args...)
	if err != nil {
		return nil, err
	}
	var paths []string
	for _, field := range bytes.Split(raw, []byte{0}) {
		if len(field) != 0 {
			paths = append(paths, string(field))
		}
	}
	return paths, nil
}

func quickIdentity(ctx context.Context, root string, m Manifest, live bool,
	candidates []string) (string, error) {
	tree, err := gitOutput(ctx, root, "rev-parse", "--verify", "HEAD^{tree}")
	if err != nil {
		return "", err
	}
	indexPath, err := gitOutput(ctx, root, "rev-parse", "--git-path", "index")
	if err != nil {
		return "", err
	}
	indexName := strings.TrimSuffix(string(indexPath), "\n")
	if !filepath.IsAbs(indexName) {
		indexName = filepath.Join(root, indexName)
	}
	index, err := os.ReadFile(indexName)
	if err != nil {
		return "", fmt.Errorf("read Git index: %w", err)
	}
	changes, err := dirtyPaths(ctx, root, live)
	if err != nil {
		return "", err
	}
	paths := make(map[string]bool)
	for _, name := range append(changes, candidates...) {
		if name == "" {
			continue
		}
		if !safe(name) {
			return "", fmt.Errorf("unsafe dirty path %q", name)
		}
		insideScratch := false
		for _, sub := range m.Scratch {
			insideScratch = insideScratch || name == sub || strings.HasPrefix(name, sub+"/")
		}
		if !insideScratch {
			paths[name] = true
		}
	}
	// Git normally hides modifications to assume-unchanged and skip-worktree paths.
	flags, err := gitOutput(ctx, root, "ls-files", "-v", "-z")
	if err != nil {
		return "", err
	}
	for _, raw := range bytes.Split(flags, []byte{0}) {
		if len(raw) < 3 || raw[1] != ' ' {
			if len(raw) != 0 {
				return "", fmt.Errorf("invalid Git index flag record")
			}
			continue
		}
		if raw[0] != 'S' && (raw[0] < 'a' || raw[0] > 'z') {
			continue
		}
		name := string(raw[2:])
		if !safe(name) {
			return "", fmt.Errorf("unsafe flagged path %q", name)
		}
		inScratch := false
		for _, sub := range m.Scratch {
			inScratch = inScratch || name == sub || strings.HasPrefix(name, sub+"/")
		}
		if !inScratch {
			paths[name] = true
		}
	}
	for _, seed := range m.Seeds {
		paths[seed.Path] = true
	}
	for _, name := range m.IgnoredInputs {
		paths[name] = true // Missing inputs must also affect the identity.
		p := filepath.Join(root, name)
		if _, e := os.Lstat(p); os.IsNotExist(e) {
			continue
		} else if e != nil {
			return "", e
		}
		if err = filepath.WalkDir(p, func(path string, _ fs.DirEntry, e error) error {
			if e != nil {
				return e
			}
			rel, e := filepath.Rel(root, path)
			if e != nil || !safe(rel) {
				return fmt.Errorf("unsafe ignored input %s", path)
			}
			paths[rel] = true
			return nil
		}); err != nil {
			return "", err
		}
	}
	ordered := make([]string, 0, len(paths))
	for name := range paths {
		ordered = append(ordered, name)
	}
	dirty, err := hashPaths(ctx, root, ordered, true)
	if err != nil {
		return "", err
	}
	indexHash := sha256.Sum256(index)
	value, _ := json.Marshal(struct {
		Schema string `json:"schema"`
		Tree   string `json:"head_tree"`
		Index  string `json:"index_sha256"`
		Dirty  string `json:"dirty_and_named_inputs_sha256"`
	}{"tetra.verify.quick-identity.v1", strings.TrimSpace(string(tree)),
		hex.EncodeToString(indexHash[:]), dirty})
	sum := sha256.Sum256(value)
	return "sha256:" + hex.EncodeToString(sum[:]), nil
}

// hashPaths hashes file bytes concurrently, then folds records in path order.
func hashPaths(ctx context.Context, root string, paths []string,
	allowMissing bool) (string, error) {
	sort.Strings(paths)
	type result struct {
		record []byte
		err    error
	}
	results := make([]result, len(paths))
	jobs := make(chan int)
	var wg sync.WaitGroup
	for i := 0; i < min(8, len(paths)); i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			buf := make([]byte, 32<<10)
			for n := range jobs {
				results[n].record, results[n].err = hashRecord(ctx, root, paths[n], allowMissing, buf)
			}
		}()
	}
	for n := range paths {
		select {
		case jobs <- n:
		case <-ctx.Done():
			close(jobs)
			wg.Wait()
			return "", ctx.Err()
		}
	}
	close(jobs)
	wg.Wait()
	h := sha256.New()
	for _, result := range results {
		if result.err != nil {
			return "", result.err
		}
		_, _ = h.Write(result.record)
	}
	return "sha256:" + hex.EncodeToString(h.Sum(nil)), nil
}

func hashRecord(
	ctx context.Context, root, rel string, allowMissing bool, buf []byte,
) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	path := filepath.Join(root, rel)
	info, err := os.Lstat(path)
	if os.IsNotExist(err) && allowMissing {
		return []byte(fmt.Sprintf("%d:%s:missing:", len(rel), rel)), nil
	}
	if err != nil {
		return nil, err
	}
	var record bytes.Buffer
	fmt.Fprintf(&record, "%d:%s:%d:", len(rel), rel, info.Mode())
	switch {
	case info.Mode()&os.ModeSymlink != 0:
		target, err := os.Readlink(path)
		if err != nil {
			return nil, err
		}
		fmt.Fprintf(&record, "%d:%s", len(target), target)
	case info.Mode().IsRegular():
		if cache, ok := ctx.Value(binaryHashCacheKey{}).(*filehash.Cache); ok &&
			allowMissing && (rel == "tetra" || rel == "t") {
			digest, _, err := cache.Digest(ctx, path)
			if err != nil {
				return nil, err
			}
			current, err := os.Lstat(path)
			if err != nil {
				return nil, err
			}
			before, err := filehash.Identity(info)
			after, currentErr := filehash.Identity(current)
			if err != nil || currentErr != nil || before != after {
				return nil, fmt.Errorf("named binary changed while hashing: %s", rel)
			}
			content, err := hex.DecodeString(digest)
			if err != nil {
				return nil, err
			}
			record.Write(content)
			break
		}
		f, err := os.Open(path)
		if err != nil {
			return nil, err
		}
		digest, err := hashFileContents(ctx, f, buf)
		if err != nil {
			return nil, err
		}
		record.Write(digest)
	}
	return record.Bytes(), nil
}

// hashFileContents closes the file even when cancellation stops the reads.
func hashFileContents(ctx context.Context, file io.ReadCloser, buf []byte) ([]byte, error) {
	hash := sha256.New()
	var readErr error
	for ctx.Err() == nil {
		n, err := file.Read(buf)
		if n > 0 {
			_, _ = hash.Write(buf[:n])
		}
		if err != nil {
			if err != io.EOF {
				readErr = err
			}
			break
		}
	}
	closeErr := file.Close()
	if readErr != nil {
		return nil, readErr
	}
	if closeErr != nil {
		return nil, closeErr
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return hash.Sum(nil), nil
}
