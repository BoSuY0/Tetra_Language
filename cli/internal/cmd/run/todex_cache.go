package runproc

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	todex "tetra_language/cli/internal/cmd/materialize"
	native "tetra_language/compiler/driver/materialize"
	"tetra_language/compiler/ir/tsir"
)

type nativeCache struct {
	dir, digest string
}

type cachedRun struct {
	path, message, record string
}

func openCache(b *tsir.Bundle, builder *native.Builder, explicitO1 bool) (nativeCache, error) {
	root, err := todex.CacheRoot()
	if err != nil {
		return nativeCache{}, err
	}
	digest := fmt.Sprintf("%x", b.Digest())
	variant := builder.Variant()
	if explicitO1 {
		variant += "-explicit"
	}
	dir := filepath.Join(root, "materialized", digest, variant)
	for _, path := range []string{filepath.Dir(filepath.Dir(dir)), filepath.Dir(dir), dir} {
		if err := os.MkdirAll(path, 0o700); err != nil {
			return nativeCache{}, err
		}
		info, err := os.Lstat(path)
		if err != nil {
			return nativeCache{}, err
		}
		if !info.IsDir() || info.Mode().Perm()&0o077 != 0 {
			return nativeCache{}, fmt.Errorf("Todex: cache directory must be private: %q", path)
		}
	}
	return nativeCache{dir: dir, digest: digest}, nil
}

func (c nativeCache) prepare(
	b *tsir.Bundle, raw []byte, builder *native.Builder, adaptive bool,
) (cachedRun, error) {
	unlock, err := lockCache(c.dir)
	if err != nil {
		return cachedRun{}, err
	}
	defer unlock()
	path, tier := c.cached()
	if adaptive && tier != "pgo" {
		record := filepath.Join(c.dir, "record")
		if err := os.Mkdir(record, 0o700); err == nil {
			run, err := c.record(b, raw, builder, record)
			if err != nil {
				os.RemoveAll(record)
			}
			return run, err
		} else if !os.IsExist(err) {
			return cachedRun{}, err
		}
	}
	if path != "" {
		msg := "Todex cache hit"
		if tier == "pgo" {
			msg += " (-O3 PGO)"
		}
		return cachedRun{path: path, message: msg}, nil
	}
	path, err = c.compile(b, builder, native.ProfileOptions{}, "baseline")
	return cachedRun{path: path, message: "Todex cache miss"}, err
}

func (c nativeCache) record(
	b *tsir.Bundle, raw []byte, builder *native.Builder, dir string,
) (cachedRun, error) {
	if err := os.WriteFile(filepath.Join(dir, "app.tdx"), raw, 0o600); err != nil {
		return cachedRun{}, err
	}
	path := filepath.Join(dir, "instrumented")
	err := builder.Build(context.Background(), b, path,
		native.ProfileOptions{Generate: filepath.Join(dir, "profile")})
	return cachedRun{path: path, record: dir, message: "Todex adaptive launch (-O1)"}, err
}

func (c nativeCache) cached() (path, tier string) {
	f, err := os.Open(filepath.Join(c.dir, "current"))
	if err != nil {
		return "", ""
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, 128))
	if err != nil {
		return "", ""
	}
	fields := strings.Fields(string(raw))
	if len(fields) != 2 || !isDigest(fields[1]) || fields[0] != "pgo" && fields[0] != "baseline" {
		return "", ""
	}
	path = filepath.Join(c.dir, fields[1]+".native")
	digest, err := binaryDigest(path)
	if err != nil || digest != fields[1] {
		return "", ""
	}
	return path, fields[0]
}

// Publish the artifact by content hash first. Publish the receipt last, in one
// rename. Readers of an older receipt can still run the old executable.
func (c nativeCache) compile(
	b *tsir.Bundle, builder *native.Builder, profile native.ProfileOptions, tier string,
) (string, error) {
	out, cleanup, err := c.build(b, builder, profile)
	if err != nil {
		return "", err
	}
	defer cleanup()
	return c.publish(out, tier)
}

func (c nativeCache) build(
	b *tsir.Bundle, builder *native.Builder, profile native.ProfileOptions,
) (string, func(), error) {
	stage, err := os.MkdirTemp(c.dir, ".compile-")
	if err != nil {
		return "", nil, err
	}
	cleanup := func() { os.RemoveAll(stage) }
	out := filepath.Join(stage, "program")
	if err := builder.Build(context.Background(), b, out, profile); err != nil {
		cleanup()
		return "", nil, err
	}
	return out, cleanup, nil
}

func (c nativeCache) publish(out, tier string) (string, error) {
	digest, err := binaryDigest(out)
	if err != nil {
		return "", err
	}
	path := filepath.Join(c.dir, digest+".native")
	if err := os.Rename(out, path); err != nil {
		return "", err
	}
	err = todex.AtomicWrite(filepath.Join(c.dir, "current"), []byte(tier+" "+digest+"\n"), 0o600)
	return path, err
}

func binaryDigest(path string) (string, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return "", err
	}
	const limit = 128 << 20
	if !info.Mode().IsRegular() || info.Size() > limit || info.Mode().Perm()&0o022 != 0 {
		return "", fmt.Errorf("Todex: invalid cached executable at %q", path)
	}
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	got, err := f.Stat()
	if err != nil || !os.SameFile(info, got) {
		return "", fmt.Errorf("Todex: cached executable changed while opening")
	}
	hash := sha256.New()
	n, err := io.Copy(hash, io.LimitReader(f, limit+1))
	if n > limit || err != nil {
		return "", fmt.Errorf("Todex: cannot hash cached executable %q", path)
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

func isDigest(s string) bool {
	if len(s) != 2*sha256.Size {
		return false
	}
	for _, r := range s {
		if !(r >= '0' && r <= '9' || r >= 'a' && r <= 'f') {
			return false
		}
	}
	return true
}
