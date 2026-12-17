//go:build linux

package trust

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"

	"tetra_language/internal/strictjson"
	"tetra_language/tools/internal/verify/filehash"
)

var errCacheUnavailable = errors.New("complete cache inputs are unavailable")
var errRestorePartial = errors.New("cache restore changed part of the slot")
var errCacheNondeterministic = errors.New("identical trust inputs produced different outputs")

const maxCacheEntries = 16
const maxCacheEntryBytes = 8 << 20
const cloneFile = 0x40049409

type cacheEntry struct {
	Schema  string            `json:"schema"`
	Key     string            `json:"key"`
	Digest  string            `json:"outputs_digest"`
	Outputs map[string][]byte `json:"outputs"`
}

// cacheInputs deliberately hashes a superset of the generator's inputs. The
// slot and offline module/toolchain bytes are all bound by content.
func (d *Deriver) cacheInputs(ctx context.Context, slot string, env []string,
	initial [][]byte, hashes *filehash.Cache) (key, base string, err error) {
	goBinary := d.GoBinary
	if !filepath.IsAbs(goBinary) {
		return "", "", errCacheUnavailable
	}
	goBinary, err = filepath.EvalSymlinks(goBinary)
	if err != nil {
		return "", "", errCacheUnavailable
	}
	pathGo, err := exec.LookPath("go")
	if err != nil {
		return "", "", errCacheUnavailable
	}
	pathGo, err = filepath.EvalSymlinks(pathGo)
	if err != nil || pathGo != goBinary {
		return "", "", errCacheUnavailable
	}
	goRoot := filepath.Dir(filepath.Dir(goBinary))
	if info, err := os.Stat(filepath.Join(goRoot, "pkg", "tool")); err != nil || !info.IsDir() {
		return "", "", errCacheUnavailable
	}
	modCache, seed, err := modulePaths()
	if err != nil {
		return "", "", errCacheUnavailable
	}
	baseHash := sha256.New()
	writePart(baseHash, []byte("tetra.verify.trust-inputs.v8"))
	writePart(baseHash, []byte(slot))
	writePart(baseHash, []byte(goBinary))
	self, err := os.Executable()
	if err != nil {
		return "", "", errCacheUnavailable
	}
	tools := []string{self, "/usr/bin/bash", "/usr/bin/env", "/usr/bin/sha256sum",
		"/usr/bin/mktemp", "/usr/bin/mkdir", "/usr/bin/cp", "/usr/bin/unzip",
		"/usr/bin/find", "/usr/bin/wc", "/usr/bin/cmp", "/usr/bin/diff",
		"/usr/bin/cat", "/usr/bin/dirname", "/usr/bin/git"}
	bash, err := exec.LookPath("bash")
	if err != nil {
		return "", "", errCacheUnavailable
	}
	tools = append(tools, bash)
	toolsStarted := time.Now()
	toolsHash := sha256.New()
	for _, tool := range tools {
		resolved, err := filepath.EvalSymlinks(tool)
		if err != nil {
			return "", "", errCacheUnavailable
		}
		mode, digest, regular, err := digestPath(ctx, filepath.Dir(resolved),
			filepath.Base(resolved), "tool", hashes)
		if err != nil || !regular {
			return "", "", errCacheUnavailable
		}
		writePart(toolsHash, []byte(resolved))
		writePart(toolsHash, []byte(mode))
		writePart(toolsHash, digest)
	}
	writePart(baseHash, toolsHash.Sum(nil))
	d.reportInput("executables", toolsHash.Sum(nil), toolsStarted)
	if d.run == nil {
		started := time.Now()
		system, err := systemInputs(ctx, slot, env, tools, hashes)
		if err != nil {
			return "", "", err
		}
		writePart(baseHash, system)
		d.reportInput("system_runtime", system, started)
	}
	envStarted := time.Now()
	envHash := sha256.New()
	for _, variable := range effectiveEnvironment(env) {
		writePart(envHash, []byte(variable))
	}
	writePart(baseHash, envHash.Sum(nil))
	d.reportInput("environment", envHash.Sum(nil), envStarted)
	for _, item := range []struct {
		path string
		kind string
	}{
		{slot, "slot"}, {modCache, "module"}, {filepath.Join(seed, "cache", "download"), "seed"},
		{goRoot, "toolchain"},
	} {
		started := time.Now()
		digest, err := digestTree(ctx, item.path, item.kind, hashes)
		if err != nil {
			return "", "", err
		}
		writePart(baseHash, []byte(item.kind))
		writePart(baseHash, []byte(item.path))
		writePart(baseHash, digest)
		d.reportInput(item.kind, digest, started)
	}
	baseBytes := baseHash.Sum(nil)
	keyHash := sha256.New()
	writePart(keyHash, baseBytes)
	for i, value := range initial {
		writePart(keyHash, []byte(outputs[i]))
		writePart(keyHash, value)
	}
	if d.OnInput != nil {
		d.OnInput("initial_outputs", outputsDigest(initial), 0)
	}
	return hex.EncodeToString(keyHash.Sum(nil)), hex.EncodeToString(baseBytes), nil
}

func (d *Deriver) reportInput(name string, digest []byte, started time.Time) {
	if d.OnInput != nil {
		d.OnInput(name, hex.EncodeToString(digest), time.Since(started))
	}
}

func modulePaths() (string, string, error) {
	module := os.Getenv("GOMODCACHE")
	if module == "" {
		gopath := os.Getenv("GOPATH")
		if gopath == "" {
			home, err := os.UserHomeDir()
			if err != nil {
				return "", "", err
			}
			gopath = filepath.Join(home, "go")
		}
		module = filepath.Join(strings.Split(gopath, string(os.PathListSeparator))[0], "pkg", "mod")
	}
	seed := os.Getenv("TETRA_STANDALONE_STATIC_V2_SEED_CACHE")
	if seed == "" {
		seed = module
	}
	if !filepath.IsAbs(module) || !filepath.IsAbs(seed) {
		return "", "", errCacheUnavailable
	}
	var err error
	module, err = filepath.EvalSymlinks(module)
	if err != nil {
		return "", "", errCacheUnavailable
	}
	seed, err = filepath.EvalSymlinks(seed)
	if err != nil {
		return "", "", errCacheUnavailable
	}
	return module, seed, nil
}

func effectiveEnvironment(env []string) []string {
	values := map[string]string{}
	for _, item := range env {
		if key, _, ok := strings.Cut(item, "="); ok {
			values[key] = item
		}
	}
	result := make([]string, 0, len(values))
	for _, value := range values {
		result = append(result, value)
	}
	sort.Strings(result)
	return result
}

func digestTree(ctx context.Context, root, kind string, hashes *filehash.Cache) ([]byte, error) {
	root, err := filepath.EvalSymlinks(root)
	if err != nil {
		return nil, errCacheUnavailable
	}
	var paths []string
	err = filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		if kind == "slot" && (rel == ".cache" || rel == ".tetra_cache") {
			return filepath.SkipDir
		}
		if kind == "slot" {
			for _, output := range outputs {
				if filepath.ToSlash(rel) == output {
					return nil
				}
			}
		} else if advisoryLock(kind, rel) && !entry.IsDir() {
			return nil
		}
		paths = append(paths, rel)
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(paths)
	type treeEntry struct {
		mode       string
		value      []byte
		hasPayload bool
	}
	results := make([]treeEntry, len(paths))
	jobs := make(chan int)
	workCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	var workers sync.WaitGroup
	var once sync.Once
	var firstErr error
	for range min(8, len(paths)) {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for index := range jobs {
				mode, value, hasPayload, err := digestPath(workCtx, root, paths[index], kind, hashes)
				if err != nil {
					once.Do(func() { firstErr = err; cancel() })
					return
				}
				results[index] = treeEntry{mode: mode, value: value, hasPayload: hasPayload}
			}
		}()
	}
send:
	for index := range paths {
		select {
		case jobs <- index:
		case <-workCtx.Done():
			break send
		}
	}
	close(jobs)
	workers.Wait()
	if firstErr != nil {
		return nil, firstErr
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	hash := sha256.New()
	for i, rel := range paths {
		writePart(hash, []byte(filepath.ToSlash(rel)))
		writePart(hash, []byte(results[i].mode))
		if results[i].hasPayload {
			writePart(hash, results[i].value)
		}
	}
	return hash.Sum(nil), nil
}

func digestPath(ctx context.Context, root, rel, kind string,
	hashes *filehash.Cache) (string, []byte, bool, error) {
	path := filepath.Join(root, rel)
	info, err := os.Lstat(path)
	if err != nil {
		return "", nil, false, err
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return "", nil, false, errCacheUnavailable
	}
	mode := fmt.Sprintf("%s uid=%d gid=%d", info.Mode(), stat.Uid, stat.Gid)
	switch {
	case info.Mode().IsRegular():
		if hashes != nil && kind != "slot" && info.Size() >= 64<<10 {
			before, err := filehash.Identity(info)
			if err != nil {
				return "", nil, false, err
			}
			encoded, _, err := hashes.Digest(ctx, path)
			if err != nil {
				return "", nil, false, err
			}
			after, err := os.Lstat(path)
			if err != nil {
				return "", nil, false, err
			}
			identity, err := filehash.Identity(after)
			if err != nil || identity != before {
				return "", nil, false, fmt.Errorf("trust cache input changed: %s", path)
			}
			value, err := hex.DecodeString(encoded)
			return mode, value, true, err
		}
		file, err := os.Open(path)
		if err != nil {
			return "", nil, false, err
		}
		content := sha256.New()
		_, readErr := io.Copy(content, &contextReader{ctx: ctx, reader: file})
		after, statErr := file.Stat()
		file.Close()
		if readErr != nil || statErr != nil || !os.SameFile(info, after) ||
			info.Size() != after.Size() || info.Mode() != after.Mode() ||
			!info.ModTime().Equal(after.ModTime()) || changedCTime(info, after) {
			return "", nil, false, fmt.Errorf("trust cache input changed while read: %s", path)
		}
		return mode, content.Sum(nil), true, nil
	case info.Mode()&os.ModeSymlink != 0:
		target, err := os.Readlink(path)
		if err != nil {
			return "", nil, false, err
		}
		resolved, err := filepath.EvalSymlinks(path)
		if err != nil {
			if (kind == "system" || kind == "system-dir") && errors.Is(err, os.ErrNotExist) {
				return mode, []byte("dangling:" + target), true, nil
			}
			return "", nil, false, fmt.Errorf("%w: eval symlink %s -> %s: %v",
				errCacheUnavailable, path, target, err)
		}
		inside, err := filepath.Rel(root, resolved)
		if err != nil || inside == ".." || strings.HasPrefix(inside, "../") {
			// Distribution locale trees can link to a system file or directory such as
			// /etc/locale.alias. Bind its identity and contents, not just the link.
			if kind == "system" && err == nil {
				return digestSystemLink(ctx, mode, target, resolved, hashes)
			}
			return "", nil, false, fmt.Errorf("%w: external symlink %s -> %s",
				errCacheUnavailable, path, resolved)
		}
		if kind == "slot" && (inside == ".cache" || strings.HasPrefix(inside, ".cache/") ||
			inside == ".tetra_cache" || strings.HasPrefix(inside, ".tetra_cache/")) ||
			advisoryLock(kind, inside) {
			return "", nil, false, errCacheUnavailable
		}
		return mode, []byte(target), true, nil
	case info.IsDir():
		return mode, nil, false, nil
	default:
		return "", nil, false, errCacheUnavailable
	}
}

func changedCTime(before, after os.FileInfo) bool {
	a, ok := before.Sys().(*syscall.Stat_t)
	if !ok {
		return true
	}
	b, ok := after.Sys().(*syscall.Stat_t)
	return !ok || a.Ctim != b.Ctim
}

func advisoryLock(kind, rel string) bool {
	return strings.HasSuffix(rel, ".lock") &&
		(kind == "seed" || kind == "module" && strings.HasPrefix(rel, "cache/download/"))
}

type contextReader struct {
	ctx    context.Context
	reader io.Reader
}

func (r *contextReader) Read(buffer []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.reader.Read(buffer)
}

func writePart(writer io.Writer, value []byte) {
	var size [8]byte
	binary.BigEndian.PutUint64(size[:], uint64(len(value)))
	_, _ = writer.Write(size[:])
	_, _ = writer.Write(value)
}

func outputsDigest(values [][]byte) string {
	hash := sha256.New()
	for i, value := range values {
		writePart(hash, []byte(outputs[i]))
		writePart(hash, value)
	}
	return hex.EncodeToString(hash.Sum(nil))
}

func (d *Deriver) cacheDir() (string, error) {
	dir := d.CacheRoot
	if dir == "" {
		dir = filepath.Join(d.LiveRoot, ".cache", "verify", "trust-derived-v2")
	}
	if !filepath.IsAbs(dir) || filepath.Clean(dir) != dir {
		return "", errors.New("trust cache path must be absolute and clean")
	}
	root, err := filepath.EvalSymlinks(filepath.Join(d.LiveRoot, ".cache"))
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(root, dir)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, "../") {
		return "", errors.New("trust cache must be inside the repository cache")
	}
	current := root
	for _, part := range strings.Split(rel, string(filepath.Separator)) {
		current = filepath.Join(current, part)
		info, err := os.Lstat(current)
		if errors.Is(err, os.ErrNotExist) {
			if err := os.Mkdir(current, 0o700); err != nil && !errors.Is(err, os.ErrExist) {
				return "", err
			}
			info, err = os.Lstat(current)
		}
		if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return "", errors.New("trust cache has a non-directory or symlinked parent")
		}
	}
	if err := d.checkGoCache(dir); err != nil {
		return "", err
	}
	return dir, nil
}

func readCache(dir, key string) ([][]byte, bool, error) {
	if _, err := os.Lstat(filepath.Join(dir, ".unsafe")); err == nil {
		return nil, false, errCacheNondeterministic
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, false, err
	}
	entryDir := filepath.Join(dir, key)
	info, err := os.Lstat(entryDir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return nil, false, errors.New("trust cache entry is not a directory")
	}
	path := filepath.Join(entryDir, "entry.json")
	info, err = os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxCacheEntryBytes*2 {
		return nil, false, errors.New("trust cache entry is not a bounded regular file")
	}
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return nil, false, err
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, maxCacheEntryBytes*2+1))
	if err != nil || len(raw) > maxCacheEntryBytes*2 {
		return nil, false, errors.New("trust cache entry cannot be read safely")
	}
	var entry cacheEntry
	if err := strictjson.DecodeExtensible(raw, &entry, strictjson.UnlimitedLimits()); err != nil ||
		entry.Schema != "tetra.verify.trust-cache.v2" || entry.Key != key ||
		len(entry.Outputs) != len(outputs) {
		return nil, false, errors.New("trust cache entry is incomplete")
	}
	values := make([][]byte, 0, len(outputs))
	for _, name := range outputs {
		value, ok := entry.Outputs[name]
		if !ok || len(value) == 0 {
			return nil, false, errors.New("trust cache output is incomplete")
		}
		values = append(values, value)
	}
	if outputsDigest(values) != entry.Digest {
		return nil, false, errors.New("trust cache output digest differs")
	}
	_ = os.Chtimes(entryDir, time.Now(), time.Now())
	return values, true, nil
}

func writeCache(dir, key string, values [][]byte) error {
	if _, err := os.Lstat(filepath.Join(dir, ".unsafe")); err == nil {
		return errCacheNondeterministic
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	entry := cacheEntry{Schema: "tetra.verify.trust-cache.v2", Key: key,
		Digest: outputsDigest(values), Outputs: map[string][]byte{}}
	total := 0
	for i, name := range outputs {
		entry.Outputs[name] = values[i]
		total += len(values[i])
	}
	if total > maxCacheEntryBytes {
		return errors.New("derived trust exceeds the cache entry limit")
	}
	raw, err := json.Marshal(entry)
	if err != nil {
		return err
	}
	stage, err := os.MkdirTemp(dir, ".trust-entry-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	for i, value := range values {
		if err := writeCacheFile(filepath.Join(stage, fmt.Sprintf("output-%02d", i)), value); err != nil {
			return err
		}
	}
	if err := writeCacheFile(filepath.Join(stage, "entry.json"), append(raw, '\n')); err != nil {
		return err
	}
	stageDir, err := os.Open(stage)
	if err != nil {
		return err
	}
	err = stageDir.Sync()
	_ = stageDir.Close()
	if err != nil {
		return err
	}
	path := filepath.Join(dir, key)
	if _, err := os.Lstat(path); err == nil {
		prior, ok, readErr := readCache(dir, key)
		if readErr == nil && ok && outputsDigest(prior) != entry.Digest {
			if err := writeCacheFile(filepath.Join(dir, ".unsafe"), []byte(key+"\n")); err != nil {
				if removeErr := os.RemoveAll(path); removeErr != nil {
					return fmt.Errorf("cannot disable inconsistent trust cache: %w", removeErr)
				}
				return err
			}
			return errCacheNondeterministic
		}
		// Replace even a valid metadata entry: a corrupt blob may have caused a miss.
		if err := os.RemoveAll(path); err != nil {
			return err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := os.Rename(stage, path); err != nil {
		return err
	}
	f, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer f.Close()
	if err := f.Sync(); err != nil {
		return err
	}
	return pruneCache(dir, key)
}

func writeCacheFile(path string, value []byte) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(value)
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	return err
}

func withCacheLock(dir string, run func() error) error {
	f, err := os.OpenFile(filepath.Join(dir, ".lock"), os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return errors.New("trust cache lock is not a regular file")
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		return err
	}
	defer syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".trust-entry-") && entry.IsDir() {
			if err := os.RemoveAll(filepath.Join(dir, entry.Name())); err != nil {
				return err
			}
		}
	}
	if err := pruneCache(dir, ""); err != nil {
		return err
	}
	return run()
}

func pruneCache(dir, current string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	type candidate struct {
		name string
		when time.Time
	}
	var candidates []candidate
	for _, entry := range entries {
		name := entry.Name()
		if len(name) != 64 || name == current || !entry.IsDir() {
			continue
		}
		if _, err := hex.DecodeString(name); err != nil || name != strings.ToLower(name) {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		candidates = append(candidates, candidate{name, info.ModTime()})
	}
	sort.Slice(candidates, func(i, j int) bool {
		return candidates[i].when.Before(candidates[j].when)
	})
	limit := maxCacheEntries
	if current != "" {
		limit--
	}
	for len(candidates) > limit {
		if err := os.RemoveAll(filepath.Join(dir, candidates[0].name)); err != nil {
			return err
		}
		candidates = candidates[1:]
	}
	return nil
}

func restoreOutputs(slot, cacheDir, key string, values [][]byte) error {
	temps := make([]string, len(outputs))
	defer func() {
		for _, path := range temps {
			_ = os.Remove(path)
		}
	}()
	for i, name := range outputs {
		path := filepath.Join(slot, name)
		info, err := os.Lstat(path)
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("trust output is not a regular slot file: %s", name)
		}
		current, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		source := filepath.Join(cacheDir, key, fmt.Sprintf("output-%02d", i))
		if bytes.Equal(current, values[i]) {
			if err := checkCachedOutput(source, values[i]); err != nil {
				return err
			}
			continue
		}
		tmp, err := os.CreateTemp(filepath.Dir(path), ".trust-output-")
		if err != nil {
			return err
		}
		tmpName := tmp.Name()
		temps[i] = tmpName
		in, err := os.OpenFile(source, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
		if err == nil {
			var stat os.FileInfo
			stat, err = in.Stat()
			if err == nil && (!stat.Mode().IsRegular() || stat.Size() != int64(len(values[i]))) {
				err = errors.New("cached output is not a bounded regular file")
			}
		}
		if err == nil {
			_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, tmp.Fd(), cloneFile, in.Fd())
			if errno != 0 {
				err = errno
			}
		}
		if in != nil {
			_ = in.Close()
		}
		if err == nil {
			err = tmp.Chmod(info.Mode().Perm())
		}
		if err == nil {
			var cloned []byte
			cloned, err = os.ReadFile(tmpName)
			if err == nil && !bytes.Equal(cloned, values[i]) {
				err = errors.New("reflinked trust output digest differs")
			}
		}
		if err == nil {
			err = tmp.Sync()
		}
		if closeErr := tmp.Close(); err == nil {
			err = closeErr
		}
		if err != nil {
			return err
		}
	}
	for i, name := range outputs {
		if temps[i] == "" {
			continue
		}
		if err := os.Rename(temps[i], filepath.Join(slot, name)); err != nil {
			return fmt.Errorf("%w: %v", errRestorePartial, err)
		}
	}
	return nil
}

func checkCachedOutput(path string, want []byte) error {
	in, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return err
	}
	defer in.Close()
	if info, err := in.Stat(); err != nil || !info.Mode().IsRegular() ||
		info.Size() != int64(len(want)) {
		return errors.New("cached output is not a bounded regular file")
	}
	if raw, err := io.ReadAll(io.LimitReader(in, int64(len(want))+1)); err != nil ||
		!bytes.Equal(raw, want) {
		return errors.New("cached trust output digest differs")
	}
	return nil
}
