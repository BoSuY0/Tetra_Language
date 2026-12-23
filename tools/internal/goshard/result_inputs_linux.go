package goshard

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"syscall"

	"tetra_language/internal/strictjson"
)

func lockResultCache(dir string) (*os.File, error) {
	info, err := os.Lstat(dir)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() || info.Mode().Perm() != 0o700 ||
		info.Sys().(*syscall.Stat_t).Uid != uint32(os.Geteuid()) {
		return nil, fmt.Errorf("cache directory must be private and owned by the current user")
	}
	lock, err := os.OpenFile(filepath.Join(dir, "lock"),
		os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0o600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		lock.Close()
		return nil, err
	}
	return lock, nil
}

type resultInputSnapshot struct {
	out  io.Writer
	seen map[string]bool
}

func (s resultInputSnapshot) writeFile(path string) error {
	path = filepath.Clean(path)
	if s.seen[path] {
		return nil
	}
	s.seen[path] = true
	add := func(info os.FileInfo, err error) error {
		if os.IsNotExist(err) {
			fmt.Fprintf(s.out, "missing %q\n", path)
			return nil
		}
		if err != nil {
			return err
		}
		st := info.Sys().(*syscall.Stat_t)
		// ctime catches writes even when a file keeps its size and restores mtime.
		// Read metadata only: the Git checkout includes large release snapshots.
		fmt.Fprintf(s.out, "file %q %d %d %d %d %d %d %v %v\n",
			path, st.Dev, st.Ino, st.Mode, st.Uid, st.Gid, st.Size, st.Mtim, st.Ctim)
		return nil
	}
	info, err := os.Lstat(path)
	if e := add(info, err); e != nil {
		return e
	}
	if err == nil && info.Mode()&os.ModeSymlink != 0 {
		return add(os.Stat(path))
	}
	return nil
}

func resultInputKey(ctx context.Context, root string, opts Options) ([sha256.Size]byte, error) {
	var empty [sha256.Size]byte
	h := sha256.New()
	s := resultInputSnapshot{out: h, seen: map[string]bool{}}
	byName := map[string]string{}
	for _, entry := range jobEnv(opts) {
		name, _, _ := strings.Cut(entry, "=")
		byName[name] = entry
	}
	env := slices.Sorted(maps.Values(byName))
	fmt.Fprintf(h, "%s %q %q %q %s %d %d %d %d %t\n", resultCacheVersion,
		root, opts.Patterns, env, opts.Timeout, opts.MaxHeavy, opts.MaxSlots, opts.LightRSSMiB,
		opts.TestParallel, opts.UseSoakScopes)
	fmt.Fprintf(h, "cpu %d %d\n", runtime.NumCPU(), runtime.GOMAXPROCS(0))
	for _, path := range []string{opts.Config, opts.Durations, opts.SkipInventory} {
		fmt.Fprintf(h, "input %q\n", path)
		if path != "" {
			if err := s.writeFile(defaultFile(root, path)); err != nil {
				return empty, err
			}
		}
	}
	if err := s.checkout(ctx, root, opts); err != nil {
		return empty, err
	}
	if err := s.goInputs(ctx, root, opts); err != nil {
		return empty, err
	}
	if err := s.hostInputs(root, env); err != nil {
		return empty, err
	}
	return [sha256.Size]byte(h.Sum(nil)), nil
}

func (s resultInputSnapshot) checkout(ctx context.Context, root string, opts Options) error {
	for _, flags := range [][]string{
		{"rev-parse", "--show-toplevel"},
		{"rev-parse", "--verify", "HEAD"},
		{"symbolic-ref", "--quiet", "HEAD"},
		{"config", "--null", "--list"},
		{"ls-files", "-z", "--cached", "--others", "--exclude-standard"},
	} {
		output, err := cacheOutput(ctx, root, opts, "git", flags...)
		if (flags[0] == "symbolic-ref" || slices.Contains(flags, "--verify")) && err != nil {
			continue // Detached or unborn HEAD. The other query binds any existing ref.
		}
		if err != nil {
			return err
		}
		fmt.Fprintf(s.out, "git %s %q\n", flags[0], output)
		if slices.Contains(flags, "--show-toplevel") && strings.TrimSpace(string(output)) != root {
			return fmt.Errorf("development cache needs the Git worktree root")
		}
		if flags[0] == "ls-files" {
			for _, raw := range bytes.Split(output, []byte{0}) {
				if len(raw) != 0 {
					if err := s.writeFile(filepath.Join(root, string(raw))); err != nil {
						return err
					}
				}
			}
		}
	}
	// These generated paths can also be read as inputs by Go or script tests.
	for _, path := range []string{"tetra", "graphify-out/graph.json",
		".workflow/tetra-v1-roadmap-ultra-rearchitecture/.authority-publication.v1.lock"} {
		if err := s.writeFile(filepath.Join(root, path)); err != nil {
			return err
		}
	}
	return nil
}

const resultGoFields = "Dir,Module,GoFiles,TestGoFiles,XTestGoFiles,SFiles,SysoFiles," +
	"EmbedFiles,TestEmbedFiles,XTestEmbedFiles"

type resultModule struct {
	GoMod   string
	Replace *resultModule
}

func (s resultInputSnapshot) goInputs(ctx context.Context, root string, opts Options) error {
	data, err := cacheOutput(ctx, root, opts, "go", "env", "-json",
		"CGO_ENABLED", "GOFLAGS", "GOENV", "GOMOD", "GOWORK", "GOROOT", "GOTOOLDIR", "GOVERSION")
	if err != nil {
		return err
	}
	var config struct{ CGO_ENABLED, GOFLAGS, GOENV, GOMOD, GOWORK, GOROOT, GOTOOLDIR string }
	if err := strictjson.DecodeExtensible(data, &config, strictjson.UnlimitedLimits()); err != nil {
		return err
	}
	if config.CGO_ENABLED != "0" || (config.GOFLAGS != "" && config.GOFLAGS != "-buildvcs=false") {
		return fmt.Errorf("result reuse needs a Go build without cgo or custom build flags")
	}
	fmt.Fprintf(s.out, "go env %q\n", data)
	for _, path := range []string{config.GOENV, config.GOMOD, config.GOWORK,
		filepath.Join(config.GOROOT, "bin", "go")} {
		if filepath.IsAbs(path) {
			if err := s.writeFile(path); err != nil {
				return err
			}
		}
	}
	if filepath.IsAbs(config.GOWORK) {
		if err := s.writeFile(config.GOWORK + ".sum"); err != nil {
			return err
		}
	}
	if err := s.pathEntries(config.GOTOOLDIR); err != nil {
		return err
	}
	data, err = cacheOutput(ctx, root, opts, "go",
		append([]string{"list", "-deps", "-test", "-json=" + resultGoFields}, opts.Patterns...)...)
	if err != nil {
		return err
	}
	frames, err := goListFrames(data)
	if err != nil {
		return err
	}
	fmt.Fprintf(s.out, "go inputs %q\n", data)
	for _, frame := range frames {
		var pkg struct {
			Module                                      *resultModule
			Dir                                         string
			GoFiles, TestGoFiles, XTestGoFiles          []string
			SFiles, SysoFiles                           []string
			EmbedFiles, TestEmbedFiles, XTestEmbedFiles []string
		}
		if err := strictjson.DecodeExtensible(frame, &pkg, strictjson.UnlimitedLimits()); err != nil {
			return err
		}
		for mod := pkg.Module; mod != nil; mod = mod.Replace {
			if filepath.IsAbs(mod.GoMod) {
				if err := s.writeFile(mod.GoMod); err != nil {
					return err
				}
				sum := strings.TrimSuffix(mod.GoMod, ".mod") + ".sum"
				if err := s.writeFile(sum); err != nil {
					return err
				}
			}
		}
		for _, file := range slices.Concat(pkg.GoFiles, pkg.TestGoFiles, pkg.XTestGoFiles,
			pkg.SFiles, pkg.SysoFiles, pkg.EmbedFiles, pkg.TestEmbedFiles, pkg.XTestEmbedFiles) {
			if err := s.writeFile(filepath.Join(pkg.Dir, file)); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s resultInputSnapshot) pathEntries(dir string) error {
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return s.writeFile(dir)
	}
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			if err := s.writeFile(filepath.Join(dir, entry.Name())); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s resultInputSnapshot) hostInputs(root string, env []string) error {
	boot, err := os.ReadFile("/proc/sys/kernel/random/boot_id")
	if err != nil {
		return err
	}
	fmt.Fprintf(s.out, "boot %q uid %d gid %d\n", boot, os.Geteuid(), os.Getegid())
	status, err := os.ReadFile("/proc/self/status")
	if err != nil {
		return err
	}
	for _, line := range bytes.Split(status, []byte("\n")) {
		if bytes.HasPrefix(line, []byte("Umask:")) ||
			bytes.HasPrefix(line, []byte("Cpus_allowed_list:")) ||
			bytes.HasPrefix(line, []byte("Mems_allowed_list:")) {
			fmt.Fprintf(s.out, "process %q\n", line)
		}
	}
	binary, err := os.Executable()
	if err != nil {
		return err
	}
	// Keep local approvals tied to the runner and the tools the tests can start.
	path, _ := lookupEnv(env, "PATH")
	for _, dir := range filepath.SplitList(path) {
		if err := s.pathEntries(defaultFile(root, dir)); err != nil {
			return err
		}
	}
	for _, entry := range env {
		_, value, _ := strings.Cut(entry, "=")
		if !filepath.IsAbs(value) || strings.ContainsRune(value, os.PathListSeparator) {
			continue
		}
		info, err := os.Stat(value)
		if err == nil && info.IsDir() {
			continue
		}
		if errors.Is(err, os.ErrPermission) {
			fmt.Fprintf(s.out, "unreadable %q\n", value)
			continue
		}
		if err := s.writeFile(value); err != nil {
			if errors.Is(err, os.ErrPermission) {
				fmt.Fprintf(s.out, "unreadable %q\n", value)
				continue
			}
			return err
		}
	}
	display, _ := lookupEnv(env, "WAYLAND_DISPLAY")
	runtimeDir, _ := lookupEnv(env, "XDG_RUNTIME_DIR")
	if display != "" && (filepath.IsAbs(display) || filepath.IsAbs(runtimeDir)) {
		if err := s.writeFile(defaultFile(runtimeDir, display)); err != nil {
			return err
		}
	}
	return s.writeFile(binary)
}
