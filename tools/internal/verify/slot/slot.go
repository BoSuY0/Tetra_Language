// Package slot captures and seals the files used by a verify run.
package slot

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"

	"tetra_language/tools/internal/verify"
)

const btrfsMagic = 0x9123683e
const ficlone = 0x40049409
const manifestPath = "scripts/ci/verify-slot-manifest.json"

type Seed struct {
	Path     string `json:"path"`
	Contents string `json:"contents"`
	Mode     uint32 `json:"mode"`
}

type Writer struct {
	Test   string `json:"test"`
	Reason string `json:"reason"`
}

type PinGroup struct {
	Package     string `json:"package"`
	File        string `json:"file,omitempty"`
	FilePattern string `json:"file_pattern,omitempty"`
}

func (p PinGroup) Matches(pkg, file string) bool {
	if pkg != p.Package {
		return false
	}
	if p.File != "" && file == p.File {
		return true
	}
	matched, err := filepath.Match(p.FilePattern, file)
	return p.FilePattern != "" && err == nil && matched
}

type Manifest struct {
	Schema                  string     `json:"schema"`
	IgnoredInputs           []string   `json:"ignored_inputs"`
	FullIgnoredInputs       []string   `json:"full_ignored_inputs"`
	Scratch                 []string   `json:"scratch"`
	WritableInputExceptions []string   `json:"writable_input_exceptions"`
	Seeds                   []Seed     `json:"seeds"`
	UnsupportedWriters      []Writer   `json:"unsupported_writers"`
	PinGroups               []PinGroup `json:"pin_groups"`
}

type Level string

const (
	Quick Level = "quick"
	Full  Level = "full"
)

// Phase records one capture step, including steps that fail.
type Phase struct {
	Name     string
	Started  time.Time
	Duration time.Duration
	Count    int
	Error    string
}

type Image struct {
	Digest          string
	GitTree         string
	Exceptions      map[string]ExceptionState
	QuickCandidates []string
	Level           Level
	Sealed          bool
	Created         bool
	Phases          []Phase
}

// RequireFull rejects quick identities and unsealed live trees as proof anchors.
func (image Image) RequireFull() error {
	if image.Level != Full || !image.Sealed || image.Digest == "" || image.GitTree == "" {
		return errors.New("a full, sealed image and its Git tree are required")
	}
	return nil
}

func ReadManifest(root string) (Manifest, error) {
	var m Manifest
	raw, err := os.ReadFile(filepath.Join(root, manifestPath))
	if err != nil {
		return m, err
	}
	if err = decodeJSON(raw, &m); err != nil {
		return m, err
	}
	if m.Schema != "tetra.verify.slot-manifest.v1" {
		return m, errors.New("invalid slot manifest schema")
	}
	paths := append(append([]string{}, m.IgnoredInputs...), m.FullIgnoredInputs...)
	paths = append(paths, m.Scratch...)
	for _, p := range paths {
		if !safe(p) {
			return m, fmt.Errorf("unsafe manifest path %q", p)
		}
	}
	for _, s := range m.Seeds {
		if !safe(s.Path) || s.Mode > 0o777 {
			return m, fmt.Errorf("invalid seed %q", s.Path)
		}
	}
	for _, pin := range m.PinGroups {
		if pin.Package == "" || (pin.File == "" && pin.FilePattern == "") {
			return m, errors.New("invalid pin group")
		}
		if pin.FilePattern != "" {
			if _, err := filepath.Match(pin.FilePattern, ""); err != nil {
				return m, fmt.Errorf("invalid pin group pattern: %w", err)
			}
		}
	}
	for _, p := range m.WritableInputExceptions {
		insideScratch := false
		for _, s := range m.Scratch {
			insideScratch = insideScratch || strings.HasPrefix(p, s+string(filepath.Separator))
		}
		if !safe(p) || !insideScratch {
			return m, fmt.Errorf("invalid writable input exception %q", p)
		}
	}
	return m, nil
}

func safe(path string) bool {
	return path != "" && path != "." && !filepath.IsAbs(path) &&
		filepath.Clean(path) == path && path != ".." && !strings.HasPrefix(path, "../")
}

func IsBtrfs(path string) (bool, error) {
	var s syscall.Statfs_t
	if err := syscall.Statfs(path, &s); err != nil {
		return false, err
	}
	return uint64(s.Type) == btrfsMagic, nil
}

// Identity binds cleanup to the subvolume that this runner created.
func Identity(ctx context.Context, path string) (string, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return "", err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return "", fmt.Errorf("slot is not a directory: %s", path)
	}
	// Btrfs numbers subvolume devices again on every mount. Its filesystem ID
	// survives a restart, so markers and records on disk stay valid.
	var fs syscall.Statfs_t
	if err := syscall.Statfs(path, &fs); err != nil {
		return "", err
	}
	cmd := exec.CommandContext(ctx, "btrfs", "inspect-internal", "rootid", path)
	raw, err := cmd.Output()
	if err != nil {
		return "", err
	}
	id := strings.TrimSpace(string(raw))
	if id == "" || strings.Trim(id, "0123456789") != "" {
		return "", fmt.Errorf("invalid Btrfs root ID")
	}
	return fmt.Sprintf("%08x%08x:%s", uint32(fs.Fsid.X__val[0]), uint32(fs.Fsid.X__val[1]), id), nil
}

// Capture creates a new slot. An existing directory is never overwritten.
func Capture(ctx context.Context, root, dest string, m Manifest,
	hook verify.PreSeal, level Level, checks ...MetadataHeadroomCheck) (image Image, err error) {
	image.Level = level
	if len(checks) > 1 {
		return image, errors.New("only one metadata headroom check is allowed")
	}
	var check MetadataHeadroomCheck
	if len(checks) == 1 {
		check = checks[0]
	}
	if level != Quick && level != Full {
		return image, fmt.Errorf("invalid capture level %q", level)
	}
	draft := CaptureDraft{Image: image}
	if err := draft.populate(ctx, root, dest, m, check); err != nil {
		return draft.Image, err
	}
	err = draft.finish(ctx, root, dest, m, hook)
	return draft.Image, err
}

type CaptureDraft struct {
	Image Image
	Paths []string

	candidates []string
}

func PopulateFull(ctx context.Context, root, dest string, m Manifest) (CaptureDraft, error) {
	draft := CaptureDraft{Image: Image{Level: Full}}
	err := draft.populate(ctx, root, dest, m, nil)
	return draft, err
}

func FinishFull(ctx context.Context, root, dest string, m Manifest,
	draft CaptureDraft,
) (Image, error) {
	if draft.Image.Level != Full || !draft.Image.Created || draft.Image.Sealed ||
		draft.Image.Digest != "" || len(draft.Paths) == 0 {
		return Image{}, errors.New("invalid full capture checkpoint")
	}
	for _, path := range draft.Paths {
		if !safe(path) {
			return Image{}, errors.New("unsafe path in full capture checkpoint")
		}
	}
	err := draft.finish(ctx, root, dest, m, nil)
	return draft.Image, err
}

func capturePhase(image *Image) func(string, func() error) error {
	return func(name string, fn func() error) error {
		started := time.Now()
		err := fn()
		p := Phase{Name: name, Started: started, Duration: time.Since(started)}
		if err != nil {
			p.Error = err.Error()
		}
		image.Phases = append(image.Phases, p)
		return err
	}
}

func (draft *CaptureDraft) populate(ctx context.Context, root, dest string, m Manifest,
	check MetadataHeadroomCheck,
) (err error) {
	image := &draft.Image
	level := image.Level
	phase := capturePhase(image)
	var source *sourceBase
	if _, err := os.Lstat(dest); err == nil {
		return fmt.Errorf("slot already exists: %s", dest)
	} else if !os.IsNotExist(err) {
		return err
	}
	if err = phase("list", func() error {
		var e error
		ignored := append([]string{}, m.IgnoredInputs...)
		if level == Full {
			ignored = append(ignored, m.FullIgnoredInputs...)
		}
		draft.Paths, e = files(root, ignored, m.Scratch, m.WritableInputExceptions)
		if e == nil && level == Quick {
			draft.candidates, e = dirtyPaths(ctx, root, true)
			if e == nil && ctx.Value(quickSourceBaseKey{}) == true {
				source = openSourceBase(ctx, root, draft.Paths, m)
			}
		}
		return e
	}); err != nil {
		return err
	}
	if source != nil {
		defer source.lock.Close()
	}
	if err = phase("create_image", func() error {
		if e := os.MkdirAll(filepath.Dir(dest), 0o700); e != nil {
			return e
		}
		if e := CheckMetadataHeadroom(ctx, filepath.Dir(dest), check); e != nil {
			return e
		}
		if source != nil {
			if e := source.snapshot(ctx, dest); e != nil {
				return e
			}
		}
		if source == nil || !source.reused {
			if e := btrfs(ctx, "subvolume", "create", dest); e != nil {
				return e
			}
		}
		image.Created = true
		return nil
	}); err != nil {
		return err
	}
	createdScratch := 0
	err = phase("scratch", func() error {
		for _, sub := range m.Scratch {
			if e := os.MkdirAll(filepath.Dir(filepath.Join(dest, sub)), 0o755); e != nil {
				return e
			}
			path := filepath.Join(dest, sub)
			if source != nil && source.reused {
				// A Btrfs snapshot leaves an empty directory for each nested
				// scratch subvolume. Start with new writable scratch as usual.
				if e := os.Remove(path); e != nil && !os.IsNotExist(e) {
					return e
				}
			}
			if e := btrfs(ctx, "subvolume", "create", path); e != nil {
				return e
			}
			createdScratch++
		}
		return nil
	})
	image.Phases[len(image.Phases)-1].Count = createdScratch
	if err != nil {
		return err
	}
	if err = phase("cache_redirect_setup", func() error {
		for _, sub := range m.Scratch {
			if sub == ".cache" {
				return os.Mkdir(filepath.Join(dest, ".cache", "compiler-cache"), 0o700)
			}
		}
		return nil
	}); err != nil {
		return err
	}
	var cloned int
	err = phase("clone", func() error {
		if source != nil {
			var err error
			cloned, err = source.clone(ctx, root, dest, draft.Paths, m)
			return err
		}
		return copyFiles(ctx, root, dest, draft.Paths)
	})
	image.Phases[len(image.Phases)-1].Count = cloned
	if err != nil {
		return err
	}
	if err = phase("git_view", func() error { return privateGit(ctx, root, dest) }); err != nil {
		return err
	}
	if err = phase("seeds", func() error {
		for _, seed := range m.Seeds {
			p := filepath.Join(dest, seed.Path)
			if e := os.MkdirAll(filepath.Dir(p), 0o755); e != nil {
				return e
			}
			if st, e := os.Lstat(p); e == nil && st.Mode()&os.ModeSymlink != 0 {
				return fmt.Errorf("seed is a symlink: %s", seed.Path)
			} else if e != nil && !os.IsNotExist(e) {
				return e
			}
			if e := os.WriteFile(p, []byte(seed.Contents), fs.FileMode(seed.Mode)); e != nil {
				return e
			}
		}
		return nil
	}); err != nil {
		return err
	}
	return nil
}

func (draft *CaptureDraft) finish(ctx context.Context, root, dest string, m Manifest,
	hook verify.PreSeal,
) (err error) {
	image := &draft.Image
	level := image.Level
	phase := capturePhase(image)
	if err = phase("pre_seal", func() error {
		if hook != nil {
			if e := hook.Prepare(ctx, dest); e != nil {
				return e
			}
		}
		return preserveDirs(root, dest, draft.Paths)
	}); err != nil {
		return err
	}
	if err = phase("seal", func() error {
		return btrfs(ctx, "property", "set", "-ts", dest, "ro", "true")
	}); err != nil {
		return err
	}
	image.Sealed = true
	err = phase("identity", func() error {
		if level == Quick {
			after, e := dirtyPaths(ctx, root, true)
			if e != nil {
				return e
			}
			draft.candidates = append(draft.candidates, after...)
			image.QuickCandidates = append([]string{}, draft.candidates...)
		}
		return identify(ctx, dest, m, image, draft.candidates)
	})
	return err
}

func btrfs(ctx context.Context, args ...string) error {
	cmd := exec.CommandContext(ctx, "btrfs", args...)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("btrfs %s: %w: %s", strings.Join(args, " "), err,
			strings.TrimSpace(string(out)))
	}
	return nil
}

func files(root string, ignored, scratch, exceptions []string) ([]string, error) {
	cmd := exec.Command("git", "ls-files", "-z", "--cached", "--others", "--exclude-standard")
	cmd.Dir = root
	raw, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	set := map[string]bool{}
	for _, field := range bytes.Split(raw, []byte{0}) {
		p := string(field)
		if p == "" {
			continue
		}
		if !safe(p) {
			return nil, fmt.Errorf("unsafe Git path %q", p)
		}
		set[p] = true
	}
	for _, name := range ignored {
		p := filepath.Join(root, name)
		if _, err := os.Lstat(p); os.IsNotExist(err) {
			continue
		} else if err != nil {
			return nil, err
		}
		err = filepath.WalkDir(p, func(path string, d fs.DirEntry, e error) error {
			if e != nil {
				return e
			}
			if !d.IsDir() {
				rel, e := filepath.Rel(root, path)
				if e != nil || !safe(rel) {
					return fmt.Errorf("unsafe ignored input %s", path)
				}
				set[rel] = true
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	paths := make([]string, 0, len(set))
	allowed := map[string]bool{}
	for _, path := range exceptions {
		allowed[path] = true
	}
	for p := range set {
		for _, sub := range scratch {
			if (p == sub || strings.HasPrefix(p, sub+string(filepath.Separator))) && !allowed[p] {
				return nil, fmt.Errorf("input %s overlaps writable scratch", p)
			}
		}
		paths = append(paths, p)
	}
	sort.Strings(paths)
	return paths, nil
}

// copyFiles is for Capture's fresh, private destination. Only these workers
// change it until they join, and paths come from the canonical relative file list.
func copyFiles(ctx context.Context, root, dest string, paths []string) error {
	return copyCapturePaths(ctx, paths, func(path string, parent *captureParent) error {
		return cloneWithParent(root, dest, path, parent)
	})
}

const captureWorkers = 8

func copyCapturePaths(
	ctx context.Context, paths []string, clonePath func(string, *captureParent) error,
) error {
	leaves := make(map[string]bool, len(paths))
	for _, path := range paths {
		if !safe(path) {
			// An alias can conflict with any other planned path. Keep the entire
			// copy eager and let the clone report the same result as before.
			leaves = nil
			break
		}
		leaves[path] = true
	}
	parents := map[string]*captureParent{}
	type cloneJob struct {
		path   string
		parent *captureParent
	}
	jobs := make(chan cloneJob)
	errs := make(chan error, 1)
	var wg sync.WaitGroup
	for i := 0; i < captureWorkers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for job := range jobs {
				if err := clonePath(job.path, job.parent); err != nil {
					select {
					case errs <- fmt.Errorf("capture %s: %w", job.path, err):
					default:
					}
				}
			}
		}()
	}
	for _, path := range paths {
		var parent *captureParent
		if leaves != nil {
			dir := filepath.Dir(path)
			var known bool
			parent, known = parents[dir]
			if !known {
				parent = &captureParent{}
				for ancestor := dir; ancestor != "."; ancestor = filepath.Dir(ancestor) {
					if leaves[ancestor] {
						// A planned leaf could be a symlink. Check the parent
						// again for each clone when such a conflict is possible.
						parent = nil
						break
					}
				}
				parents[dir] = parent
			}
		}
		select {
		case jobs <- cloneJob{path, parent}:
		case <-ctx.Done():
			close(jobs)
			wg.Wait()
			return ctx.Err()
		}
	}
	close(jobs)
	wg.Wait()
	select {
	case err := <-errs:
		return err
	default:
		return nil
	}
}

type captureParent struct {
	once sync.Once
	err  error
}

func (parent *captureParent) initialize(mkdir func() error) error {
	if parent == nil {
		return mkdir()
	}
	parent.once.Do(func() { parent.err = mkdir() })
	return parent.err
}

func clone(root, dest, rel string) error {
	return cloneWithParent(root, dest, rel, nil)
}

func cloneWithParent(root, dest, rel string, parent *captureParent) error {
	src, dst := filepath.Join(root, rel), filepath.Join(dest, rel)
	info, err := os.Lstat(src)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if err = parent.initialize(func() error {
		return os.MkdirAll(filepath.Dir(dst), 0o755)
	}); err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		target, err := os.Readlink(src)
		if err != nil {
			return err
		}
		resolved := filepath.Clean(filepath.Join(filepath.Dir(rel), target))
		if filepath.IsAbs(target) || resolved == ".." || strings.HasPrefix(resolved, "../") {
			return fmt.Errorf("symlink escapes the slot: %s", target)
		}
		return os.Symlink(target, dst)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("input is not a regular file or symlink")
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, info.Mode().Perm())
	if err != nil {
		return err
	}
	defer out.Close()
	if info.Size() > 0 {
		_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, out.Fd(), ficlone, in.Fd())
		if errno != 0 {
			return errno
		}
	}
	mode := info.Mode() & (os.ModePerm | os.ModeSetuid | os.ModeSetgid | os.ModeSticky)
	if err := out.Chmod(mode); err != nil {
		return err
	}
	return os.Chtimes(dst, info.ModTime(), info.ModTime())
}

func preserveDirs(root, dest string, paths []string) error {
	dirs := map[string]bool{}
	for _, path := range paths {
		for dir := filepath.Dir(path); dir != "."; dir = filepath.Dir(dir) {
			dirs[dir] = true
		}
	}
	ordered := make([]string, 0, len(dirs))
	for dir := range dirs {
		ordered = append(ordered, dir)
	}
	sort.Slice(ordered, func(i, j int) bool { return len(ordered[i]) > len(ordered[j]) })
	for _, dir := range ordered {
		info, err := os.Lstat(filepath.Join(root, dir))
		if err != nil {
			return err
		}
		if !info.IsDir() {
			return fmt.Errorf("input directory changed: %s", dir)
		}
		target := filepath.Join(dest, dir)
		mode := info.Mode() & (os.ModePerm | os.ModeSetuid | os.ModeSetgid | os.ModeSticky)
		if err = os.Chmod(target, mode); err != nil {
			return err
		}
		if err = os.Chtimes(target, info.ModTime(), info.ModTime()); err != nil {
			return err
		}
	}
	return nil
}

func privateGit(ctx context.Context, root, dest string) error {
	cmd := exec.CommandContext(ctx, "git", "rev-parse", "--absolute-git-dir", "--git-common-dir")
	cmd.Dir = root
	out, err := cmd.Output()
	if err != nil {
		return err
	}
	parts := strings.Split(strings.TrimSpace(string(out)), "\n")
	if len(parts) != 2 {
		return errors.New("cannot resolve Git directories")
	}
	gitDir, common := parts[0], parts[1]
	if !filepath.IsAbs(common) {
		common = filepath.Join(root, common)
	}
	target := filepath.Join(dest, ".git")
	if err = os.MkdirAll(filepath.Join(target, "objects/info"), 0o755); err != nil {
		return err
	}
	if err = os.MkdirAll(filepath.Join(target, "info"), 0o755); err != nil {
		return err
	}
	for _, entry := range []struct{ base, path string }{
		{gitDir, "HEAD"}, {gitDir, "index"}, {gitDir, "config.worktree"},
		{common, "config"}, {common, "packed-refs"}, {common, "info/exclude"},
		{common, "info/attributes"}, {common, "refs"},
	} {
		src := filepath.Join(entry.base, entry.path)
		if _, err := os.Lstat(src); os.IsNotExist(err) {
			continue
		} else if err != nil {
			return err
		}
		err = filepath.WalkDir(src, func(path string, d fs.DirEntry, e error) error {
			if e != nil {
				return e
			}
			rel, e := filepath.Rel(entry.base, path)
			if e != nil {
				return e
			}
			if d.IsDir() {
				return os.MkdirAll(filepath.Join(target, rel), 0o755)
			}
			return clone(entry.base, target, rel)
		})
		if err != nil {
			return err
		}
	}
	alt := filepath.Join(common, "objects") + "\n"
	alternates := filepath.Join(target, "objects/info/alternates")
	if err = os.WriteFile(alternates, []byte(alt), 0o644); err != nil {
		return err
	}
	for _, setting := range [][]string{{"core.checkStat", "minimal"}, {"core.trustctime", "false"}} {
		c := exec.CommandContext(ctx, "git", "config", "--file", filepath.Join(target, "config"),
			setting[0], setting[1])
		if out, e := c.CombinedOutput(); e != nil {
			return fmt.Errorf("private Git config: %w: %s", e, out)
		}
	}
	return nil
}

// Hash binds paths, modes, symlink targets and file bytes, excluding scratch.
func Hash(ctx context.Context, root string, scratch []string) (string, error) {
	var paths []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		for _, s := range scratch {
			if rel == s {
				return filepath.SkipDir
			}
		}
		if rel != "." {
			paths = append(paths, rel)
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	return hashPaths(ctx, root, paths, false)
}

// Cleanup removes only a caller-owned slot, after all jobs have released it.
func Cleanup(ctx context.Context, path string, scratch []string) error {
	return cleanupMeasured(ctx, path, scratch, nil)
}

func cleanupMeasured(ctx context.Context, path string, scratch []string,
	observe func(string, time.Duration),
) error {
	phase := func(name string, action func() error) error {
		if observe == nil {
			return action()
		}
		started := time.Now()
		err := action()
		observe(name, time.Since(started))
		return err
	}
	if err := phase("unseal", func() error {
		return btrfs(ctx, "property", "set", "-ts", path, "ro", "false")
	}); err != nil {
		return err
	}
	if err := phase("walk and chmod", func() error {
		return filepath.WalkDir(path, func(dir string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if !d.IsDir() {
				return nil
			}
			info, err := d.Info()
			if err != nil {
				return err
			}
			return os.Chmod(dir, info.Mode().Perm()|0o700)
		})
	}); err != nil {
		return err
	}
	// Empty nested subvolumes and remove their mountpoints before their parent.
	if err := phase("scratch removal", func() error {
		for _, sub := range scratch {
			p := filepath.Join(path, sub)
			if _, err := os.Lstat(p); os.IsNotExist(err) {
				continue
			}
			if err := empty(p); err != nil {
				return err
			}
			if err := os.Remove(p); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return err
	}
	if err := phase("image removal", func() error { return empty(path) }); err != nil {
		return err
	}
	return phase("root removal", func() error { return os.Remove(path) })
}

func empty(path string) error {
	entries, err := os.ReadDir(path)
	if err != nil {
		return err
	}
	jobs := make(chan string)
	done := make(chan struct{})
	errs := make(chan error, 1)
	var wg sync.WaitGroup
	var failed sync.Once
	workers := 8
	if os.Getenv("TETRA_VERIFY_SERIAL_CLEANUP") == "1" {
		workers = 1
	}
	for n := 0; n < workers; n++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for name := range jobs {
				if err := os.RemoveAll(filepath.Join(path, name)); err != nil {
					failed.Do(func() { errs <- err; close(done) })
					return
				}
			}
		}()
	}
send:
	for _, entry := range entries {
		select {
		case jobs <- entry.Name():
		case <-done:
			break send
		}
	}
	close(jobs)
	wg.Wait()
	select {
	case err := <-errs:
		return err
	default:
		return nil
	}
}
