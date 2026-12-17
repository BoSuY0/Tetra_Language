//go:build linux

package trust

import (
	"bytes"
	"context"
	"crypto/sha256"
	"debug/elf"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"tetra_language/tools/internal/verify/filehash"
)

func digestSystemLink(ctx context.Context, mode, target, resolved string,
	hashes *filehash.Cache) (string, []byte, bool, error) {
	info, err := os.Lstat(resolved)
	if err != nil {
		return "", nil, false, fmt.Errorf("%w: stat system link %s: %v",
			errCacheUnavailable, resolved, err)
	}
	if info.IsDir() {
		data, err := digestTree(ctx, resolved, "system-dir", hashes)
		if err != nil {
			return "", nil, false, err
		}
		h := sha256.New()
		for _, part := range []string{"dir", target, resolved, info.Mode().String()} {
			writePart(h, []byte(part))
		}
		writePart(h, data)
		return mode, h.Sum(nil), true, nil
	}
	if !info.Mode().IsRegular() {
		return "", nil, false, fmt.Errorf("%w: non-regular system link %s (%s)",
			errCacheUnavailable, resolved, info.Mode())
	}
	fileMode, data, regular, err := digestPath(ctx, filepath.Dir(resolved),
		filepath.Base(resolved), "system-file", hashes)
	if err != nil || !regular {
		return "", nil, false, fmt.Errorf("%w: digest system link %s: %v",
			errCacheUnavailable, resolved, err)
	}
	h := sha256.New()
	for _, part := range []string{target, resolved, fileMode} {
		writePart(h, []byte(part))
	}
	writePart(h, data)
	return mode, h.Sum(nil), true, nil
}

// systemInputs binds the dynamic loader and libraries used by the known tools.
// An unresolvable executable or loader override disables trust reuse.
func systemInputs(ctx context.Context, slot string, env, tools []string,
	hashes *filehash.Cache) ([]byte, error) {
	for _, item := range effectiveEnvironment(env) {
		name, value, _ := strings.Cut(item, "=")
		if strings.HasPrefix(name, "LD_") && value != "" {
			return nil, errCacheUnavailable
		}
	}
	paths := map[string]bool{}
	for _, tool := range tools {
		resolved, err := filepath.EvalSymlinks(tool)
		if err != nil {
			return nil, fmt.Errorf("%w: eval tool %s: %v", errCacheUnavailable, tool, err)
		}
		paths[resolved] = true
	}
	gitHelpers, err := os.ReadDir("/usr/lib/git-core")
	if err != nil {
		return nil, fmt.Errorf("%w: read git-core: %v", errCacheUnavailable, err)
	}
	hash := sha256.New()
	files := map[string]bool{}
	for _, item := range gitHelpers {
		path := filepath.Join("/usr/lib/git-core", item.Name())
		info, err := os.Stat(path)
		if errors.Is(err, os.ErrNotExist) {
			target, linkErr := os.Readlink(path)
			if linkErr != nil {
				return nil, fmt.Errorf("%w: git-core %s: %v", errCacheUnavailable, path, err)
			}
			writePart(hash, []byte(item.Name()))
			writePart(hash, []byte("dangling:"+target))
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("%w: git-core %s: %v", errCacheUnavailable, path, err)
		}
		writePart(hash, []byte(item.Name()))
		writePart(hash, []byte(info.Mode().String()))
		if !info.Mode().IsRegular() || info.Mode()&0o111 == 0 {
			continue
		}
		resolved, err := filepath.EvalSymlinks(path)
		if err != nil {
			return nil, fmt.Errorf("%w: git-core eval %s: %v", errCacheUnavailable, path, err)
		}
		files[resolved] = true
	}
	for path := range paths {
		files[path] = true
		file, err := elf.Open(path)
		if err != nil {
			return nil, errCacheUnavailable
		}
		var loader string
		for _, program := range file.Progs {
			if program.Type == elf.PT_INTERP {
				raw, readErr := io.ReadAll(io.LimitReader(program.Open(), 4096))
				if readErr != nil {
					file.Close()
					return nil, errCacheUnavailable
				}
				loader = string(bytes.TrimRight(raw, "\x00"))
			}
		}
		file.Close()
		if loader == "" {
			continue
		}
		if !filepath.IsAbs(loader) || strings.ContainsAny(loader, "\n\r\x00") {
			return nil, errCacheUnavailable
		}
		files[loader] = true
		cmd := exec.CommandContext(ctx, loader, "--list", path)
		cmd.Env = effectiveEnvironment(env)
		out, err := cmd.Output()
		if err != nil || len(out) > 1<<20 || bytes.Contains(out, []byte("not found")) {
			return nil, fmt.Errorf("%w: loader list %s: %v", errCacheUnavailable, path, err)
		}
		for _, line := range strings.Split(string(out), "\n") {
			for _, field := range strings.Fields(line) {
				if filepath.IsAbs(field) {
					files[field] = true
				}
			}
		}
	}
	for _, path := range []string{"/etc/ld.so.cache", "/etc/ld.so.preload"} {
		if _, err := os.Lstat(path); errors.Is(err, os.ErrNotExist) {
			writePart(hash, []byte("missing:"+path))
		} else if err != nil {
			return nil, errCacheUnavailable
		} else {
			files[path] = true
		}
	}
	for _, path := range []string{"/usr/lib/locale", "/usr/share/locale", "/usr/lib/gconv"} {
		if _, err := os.Lstat(path); errors.Is(err, os.ErrNotExist) {
			writePart(hash, []byte("missing:"+path))
			continue
		} else if err != nil {
			return nil, errCacheUnavailable
		}
		value, err := digestTree(ctx, path, "system", hashes)
		if err != nil {
			return nil, err
		}
		writePart(hash, []byte(path))
		writePart(hash, value)
	}
	ordered := make([]string, 0, len(files))
	for path := range files {
		ordered = append(ordered, path)
	}
	sort.Strings(ordered)
	for _, path := range ordered {
		resolved, err := filepath.EvalSymlinks(path)
		if err != nil {
			return nil, errCacheUnavailable
		}
		mode, data, regular, err := digestPath(ctx, filepath.Dir(resolved),
			filepath.Base(resolved), "system", hashes)
		if err != nil || !regular {
			return nil, fmt.Errorf("system generator input unavailable: %s", path)
		}
		writePart(hash, []byte(path))
		writePart(hash, []byte(resolved))
		writePart(hash, []byte(mode))
		writePart(hash, data)
	}
	kernel, err := os.ReadFile("/proc/sys/kernel/osrelease")
	if err != nil {
		return nil, errCacheUnavailable
	}
	writePart(hash, kernel)
	git := exec.CommandContext(ctx, "/usr/bin/git", "config", "--null", "--list", "--show-origin")
	git.Dir, git.Env = slot, effectiveEnvironment(env)
	configuration, err := git.Output()
	if err != nil || len(configuration) > 4<<20 {
		return nil, fmt.Errorf("%w: git config: %v", errCacheUnavailable, err)
	}
	writePart(hash, configuration)
	return hash.Sum(nil), nil
}
