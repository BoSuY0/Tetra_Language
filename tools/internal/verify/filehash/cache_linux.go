//go:build linux

// Package filehash caches file digests under complete Linux stat identities.
package filehash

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
	"sort"
	"strings"
	"sync"
	"syscall"
)

const maxEntries = 16384
const maxBytes = 8 << 20

type diskCache struct {
	Schema   string            `json:"schema"`
	Entries  map[string]string `json:"entries"`
	Checksum string            `json:"checksum"`
}

// Cache is an optional performance aid. Missing or damaged cache data is ignored.
type Cache struct {
	path    string
	mu      sync.Mutex
	entries map[string]string
	dirty   map[string]string
}

// NewMemory creates a cache that is private to one verifier process.
func NewMemory() *Cache {
	return &Cache{entries: map[string]string{}, dirty: map[string]string{}}
}

// Open loads a bounded cache from an absolute, task-owned file path.
func Open(path string) (*Cache, error) {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return nil, errors.New("file hash cache path must be absolute and clean")
	}
	info, err := os.Lstat(filepath.Dir(path))
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return nil, errors.New("file hash cache directory is not a real directory")
	}
	c := &Cache{path: path, entries: read(path), dirty: map[string]string{}}
	return c, nil
}

func read(path string) map[string]string {
	empty := map[string]string{}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxBytes {
		return empty
	}
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return empty
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, maxBytes+1))
	var data diskCache
	if err != nil || len(raw) > maxBytes || decodeJSON(raw, &data) != nil ||
		data.Schema != "tetra.verify.file-hashes.v1" || len(data.Entries) > maxEntries {
		return empty
	}
	encoded, err := json.Marshal(data.Entries)
	if err != nil || digest(encoded) != data.Checksum {
		return empty
	}
	for key, value := range data.Entries {
		if len(key) != 64 || len(value) != 64 {
			return empty
		}
		if _, err := hex.DecodeString(key + value); err != nil {
			return empty
		}
	}
	return data.Entries
}

func digest(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

// Identity binds device, inode, ownership, permissions, size and nanosecond times.
func Identity(info os.FileInfo) (string, error) {
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || !info.Mode().IsRegular() {
		return "", errors.New("file identity is unavailable")
	}
	value := fmt.Sprintf("%d:%d:%d:%d:%d:%d:%d:%d:%d:%d:%d", stat.Dev, stat.Ino,
		stat.Mode, stat.Uid, stat.Gid, stat.Nlink, stat.Size, stat.Mtim.Sec, stat.Mtim.Nsec,
		stat.Ctim.Sec, stat.Ctim.Nsec)
	return digest([]byte(value)), nil
}

// Digest verifies the file identity before and after a cached or fresh read.
func (c *Cache) Digest(ctx context.Context, path string) (sum string, cached bool, err error) {
	if err := ctx.Err(); err != nil {
		return "", false, err
	}
	f, err := os.Open(path)
	if err != nil {
		return "", false, err
	}
	defer f.Close()
	before, err := f.Stat()
	if err != nil {
		return "", false, err
	}
	key, err := Identity(before)
	if err != nil {
		return "", false, err
	}
	c.mu.Lock()
	sum, cached = c.entries[key]
	c.mu.Unlock()
	if !cached {
		hash := sha256.New()
		if _, err := io.Copy(hash, &contextReader{ctx: ctx, reader: f}); err != nil {
			return "", false, err
		}
		sum = hex.EncodeToString(hash.Sum(nil))
	}
	after, err := f.Stat()
	if err != nil {
		return "", false, err
	}
	afterKey, err := Identity(after)
	if err != nil || afterKey != key {
		return "", false, errors.New("file changed while hashing")
	}
	current, err := os.Stat(path)
	if err != nil {
		return "", false, err
	}
	currentKey, err := Identity(current)
	if err != nil || currentKey != key {
		return "", false, errors.New("file was replaced while hashing")
	}
	if !cached {
		c.mu.Lock()
		c.entries[key], c.dirty[key] = sum, sum
		c.mu.Unlock()
	}
	return sum, cached, nil
}

type contextReader struct {
	ctx    context.Context
	reader io.Reader
}

func (r *contextReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.reader.Read(p)
}

// Flush atomically merges new identities and keeps the cache below its limit.
func (c *Cache) Flush() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.dirty) == 0 {
		return nil
	}
	lock, err := os.OpenFile(c.path+".lock", os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW, 0o600)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		return err
	}
	defer syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)
	prefix := "." + filepath.Base(c.path) + ".tmp-"
	entriesOnDisk, err := os.ReadDir(filepath.Dir(c.path))
	if err != nil {
		return err
	}
	for _, entry := range entriesOnDisk {
		if strings.HasPrefix(entry.Name(), prefix) && entry.Type().IsRegular() {
			if err := os.Remove(filepath.Join(filepath.Dir(c.path), entry.Name())); err != nil {
				return err
			}
		}
	}
	merged := make(map[string]string, maxEntries)
	keys := make([]string, 0, len(c.dirty))
	for key := range c.dirty {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		if len(merged) == maxEntries {
			break
		}
		merged[key] = c.dirty[key]
	}
	previous := read(c.path)
	keys = keys[:0]
	for key := range previous {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		if len(merged) == maxEntries {
			break
		}
		if _, exists := merged[key]; !exists {
			merged[key] = previous[key]
		}
	}
	entries, err := json.Marshal(merged)
	if err != nil {
		return err
	}
	raw, err := json.Marshal(diskCache{Schema: "tetra.verify.file-hashes.v1",
		Entries: merged, Checksum: digest(entries)})
	if err != nil || len(raw) > maxBytes {
		return errors.New("file hash cache exceeds its bound")
	}
	tmp, err := os.CreateTemp(filepath.Dir(c.path), prefix)
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err = tmp.Write(raw); err == nil {
		err = tmp.Sync()
	}
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if err := os.Rename(tmp.Name(), c.path); err != nil {
		return err
	}
	c.dirty = map[string]string{}
	return nil
}
