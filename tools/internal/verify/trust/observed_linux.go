package trust

import (
	"context"
	"crypto/sha256"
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
	"syscall"
	"time"

	"tetra_language/internal/strictjson"
	"tetra_language/tools/internal/verify/evidence"
	"tetra_language/tools/internal/verify/maps"
)

const ObserveWorkerArg = "_observe_trust"
const observedRoot = "/work"
const observedRecordLimit = 16 << 20
const observedInputLimit = 16000

type observedProof struct {
	Profile string                     `json:"profile"`
	Initial string                     `json:"initial"`
	Output  string                     `json:"output"`
	Inputs  []evidence.PathObservation `json:"inputs"`
}

type profileMount struct{ Host, Guest string }

type observedProfile struct {
	args   []string
	digest string
}

// observationProfile confines the same generator commands for both a new
// observation and a cache check. Unavailable namespace support is a cache miss.
func (d *Deriver) observationProfile(root, result string) (observedProfile, error) {
	const runner = "/usr/bin/bwrap"
	self := filepath.Join(filepath.Dir(result), "verifier")
	worker, err := os.ReadFile("/proc/self/exe")
	if err != nil {
		return observedProfile{}, err
	}
	// Follow the running executable before creating the user namespace. Inside
	// that namespace, the owner's process descriptor may be inaccessible.
	if err := os.WriteFile(self, worker, 0o500); err != nil {
		return observedProfile{}, err
	}
	module, seed, err := modulePaths()
	if err != nil || !filepath.IsAbs(d.GoBinary) || filepath.Base(d.GoBinary) != "go" {
		return observedProfile{}, errCacheUnavailable
	}
	goRoot := filepath.Dir(filepath.Dir(d.GoBinary))
	mounts := []profileMount{{"/usr", "/usr"}, {goRoot, "/go"}, {module, "/modules"},
		{filepath.Join(seed, "cache/download"), "/seed/cache/download"}, {self, "/verifier"}}
	for _, path := range []string{"/etc/ld.so.cache", "/etc/ld.so.preload"} {
		if _, err := os.Stat(path); err == nil {
			mounts = append(mounts, profileMount{path, path})
		} else if !os.IsNotExist(err) {
			return observedProfile{}, err
		}
	}
	args := []string{runner, "--unshare-all", "--die-with-parent", "--cap-drop", "ALL", "--clearenv"}
	for _, mount := range mounts {
		args = append(args, "--ro-bind", mount.Host, mount.Guest)
	}
	for _, link := range []string{"/bin", "/lib", "/lib64"} {
		target, err := filepath.EvalSymlinks(link)
		if err != nil && os.IsNotExist(err) && link == "/lib64" {
			continue
		}
		if err != nil || !strings.HasPrefix(target, "/usr/") {
			return observedProfile{}, errCacheUnavailable
		}
		args = append(args, "--symlink", target, link)
	}
	args = append(args, "--proc", "/proc", "--dev", "/dev", "--chdir", observedRoot)
	env := [][2]string{
		{"PATH", "/go/bin:/usr/bin:/bin"}, {"GOROOT", "/go"}, {"LC_ALL", "C"},
		{"GOENV", "off"}, {"GOTELEMETRY", "off"}, {"GOTOOLCHAIN", "local"},
		{"GOCACHE", "/work/.cache/gocache"}, {"GOTMPDIR", "/work/.cache/gotmp"},
		{"TMPDIR", "/work/.cache/gotmp"}, {"GOMODCACHE", "/modules"},
		{"GOEXPERIMENT", "nodwarf5"}, {"CGO_ENABLED", "0"}, {"GOAMD64", "v1"},
		{"GOFLAGS", "-p=1"}, {"GOPROXY", "off"}, {"GOSUMDB", "off"},
		{"TETRA_STANDALONE_STATIC_V2_SEED_CACHE", "/seed"},
		{"TETRA_STANDALONE_STATIC_V2_GOCACHE", "/work/.cache/gocache"},
	}
	for _, v := range env {
		args = append(args, "--setenv", v[0], v[1])
	}
	digest := sha256.New()
	writePart(digest, []byte("tetra.verify.observed-trust.v1"))
	for _, s := range args {
		if s == self {
			s = "/verifier"
		}
		writePart(digest, []byte(s))
	}
	workerDigest := sha256.Sum256(worker)
	writePart(digest, workerDigest[:])
	for _, path := range []string{runner, "/proc/sys/kernel/osrelease"} {
		raw, err := os.ReadFile(path)
		if err != nil {
			return observedProfile{}, err
		}
		sum := sha256.Sum256(raw)
		writePart(digest, sum[:])
	}
	args = append(args, "--ro-bind", root, observedRoot, "--bind", result, "/proof",
		"--tmpfs", "/work/.cache", "--dir", "/work/.cache/gotmp",
		"--bind", d.GoCache, "/work/.cache/gocache",
		"--tmpfs", "/work/.tetra_cache")
	return observedProfile{args: args, digest: fmt.Sprintf("%x", digest.Sum(nil))}, nil
}

func (p observedProfile) command(mode string) []string {
	return append(append([]string{}, p.args...), "--", "/verifier", ObserveWorkerArg, mode, p.digest)
}

// PrepareObserved may restore results only from complete observations in the
// same confined profile. The original derivation remains the fallback.
func (d *Deriver) PrepareObserved(ctx context.Context, root string) (bool, error) {
	if d.NoCache || d.run != nil || d.GoCache == d.GoTmp {
		return false, nil
	}
	started := time.Now()
	root, err := d.safeSlot(root)
	if err != nil || d.checkGoCache(d.GoCache) != nil || d.checkGoCache(d.GoTmp) != nil {
		return false, nil
	}
	initial, err := readOutputs(root)
	if err != nil {
		return false, nil
	}
	cacheConfig := *d
	cacheConfig.CacheRoot = filepath.Join(d.LiveRoot, ".cache/verify/trust-cache")
	cache, err := cacheConfig.cacheDir()
	if err != nil {
		return false, nil
	}
	tmp, err := os.MkdirTemp(d.GoTmp, "trust-observation-")
	if err != nil {
		return false, nil
	}
	defer os.RemoveAll(tmp)
	result := filepath.Join(tmp, "proof")
	if err := os.Mkdir(result, 0o700); err != nil {
		return false, nil
	}
	profile, err := d.observationProfile(root, result)
	if err != nil {
		return false, nil
	}
	proofPath := filepath.Join(cache, "observed.json")
	report := Derivation{}
	finish := func(values [][]byte, key string, hit bool) (bool, error) {
		err := restoreOutputs(root, cache, key, values)
		if err != nil {
			if errors.Is(err, errRestorePartial) {
				return false, err
			}
			return false, nil
		}
		report.CacheHit, report.InputDigest = hit, key
		report.OutputsDigest = outputsDigest(values)
		report.TotalTime = time.Since(started)
		if d.OnResult != nil {
			d.OnResult(report)
		}
		return true, nil
	}
	raw, proof, err := readObservedProof(proofPath)
	if err == nil && proof.Profile == profile.digest && proof.Initial == outputsDigest(initial) {
		if err := os.WriteFile(filepath.Join(result, "input.json"), raw, 0o600); err != nil {
			return false, nil
		}
		lookup, cancel := context.WithTimeout(ctx, 4*time.Second)
		args := profile.command("check")
		check := exec.CommandContext(lookup, args[0], args[1:]...)
		checkErr := check.Run()
		cancel()
		report.CacheLookupTime = time.Since(started)
		if checkErr == nil {
			key := fmt.Sprintf("%x", sha256.Sum256(raw))
			var accepted bool
			err := withCacheLock(cache, func() error {
				values, found, err := readCache(cache, key)
				if err != nil || !found || outputsDigest(values) != proof.Output {
					return nil
				}
				report.GenerationReason = "complete confined generator inputs match"
				report.FixedPointSkipped = "verified cache entry restored"
				accepted, err = finish(values, key, true)
				return err
			})
			if accepted || err != nil {
				return accepted, err
			}
		}
	}
	if ctx.Err() != nil {
		return false, ctx.Err()
	}
	if err := os.Remove(filepath.Join(result, "input.json")); err != nil && !os.IsNotExist(err) {
		return false, nil
	}
	return d.observeAndStore(ctx, root, tmp, result, cache, profile, initial, finish, &report)
}

func readObservedProof(path string) ([]byte, observedProof, error) {
	var proof observedProof
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, proof, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > observedRecordLimit {
		return nil, proof, errCacheUnavailable
	}
	raw, err := io.ReadAll(io.LimitReader(f, observedRecordLimit+1))
	if err != nil || len(raw) > observedRecordLimit ||
		strictjson.Decode(raw, &proof, strictjson.UnlimitedLimits()) != nil ||
		len(proof.Inputs) == 0 || len(proof.Inputs) > observedInputLimit {
		return nil, proof, errCacheUnavailable
	}
	return raw, proof, nil
}

func (d *Deriver) observeAndStore(ctx context.Context, root, tmp, result, cache string,
	profile observedProfile, initial [][]byte, finish func([][]byte, string, bool) (bool, error),
	report *Derivation,
) (bool, error) {
	view := filepath.Join(tmp, "view")
	dirs := []string{"compiler/internal/runtimeobjecttrust", "docs/contracts/runtime"}
	for _, dir := range dirs {
		source, target := filepath.Join(root, dir), filepath.Join(view, dir)
		if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
			return false, nil
		}
		cp := exec.CommandContext(ctx, "/usr/bin/cp", "-a", "--reflink=always", "--", source, target)
		if err := cp.Run(); err != nil {
			return false, nil
		}
		profile.args = append(profile.args, "--bind", target, filepath.Join(observedRoot, dir))
	}
	env := generatorJobEnvironment(d.GoCache, d.GoTmp)
	observe, cancel := context.WithTimeout(ctx, 65*time.Second)
	defer cancel()
	began := time.Now()
	_, err := d.generateStep(observe, root, profile.command("record"), env)
	report.GenerateTime = time.Since(began)
	if err != nil {
		return false, nil
	}
	before, err := auxiliaryDigest(root, dirs)
	if err != nil {
		return false, nil
	}
	after, err := auxiliaryDigest(view, dirs)
	if err != nil || after != before {
		return false, nil
	}
	raw, proof, err := readObservedProof(filepath.Join(result, "result.json"))
	if err != nil || proof.Profile != profile.digest || proof.Initial != outputsDigest(initial) {
		return false, nil
	}
	for _, output := range outputs {
		path := filepath.Join(view, output)
		if resolved, err := filepath.EvalSymlinks(path); err != nil || resolved != path {
			return false, nil
		}
		if info, err := os.Lstat(path); err != nil || !info.Mode().IsRegular() ||
			info.Size() > maxCacheEntryBytes {
			return false, nil
		}
	}
	values, err := readOutputs(view)
	if err != nil || proof.Output != outputsDigest(values) {
		return false, nil
	}
	key := fmt.Sprintf("%x", sha256.Sum256(raw))
	var accepted bool
	err = withCacheLock(cache, func() error {
		if err := writeCache(cache, key, values); err != nil {
			return nil
		}
		if err := publishObservedProof(cache, raw); err != nil {
			return nil
		}
		report.GenerationReason = "recorded a complete confined generator fixed point"
		accepted, err = finish(values, key, false)
		return err
	})
	return accepted, err
}

func publishObservedProof(cache string, raw []byte) error {
	f, err := os.CreateTemp(cache, ".observed-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(raw)
	if err := errors.Join(err, f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), filepath.Join(cache, "observed.json"))
}

func auxiliaryDigest(root string, dirs []string) (string, error) {
	h := sha256.New()
	for _, dir := range dirs {
		err := filepath.WalkDir(filepath.Join(root, dir), func(path string, e fs.DirEntry,
			err error,
		) error {
			if err != nil {
				return err
			}
			rel, err := filepath.Rel(root, path)
			if err != nil || observedOutput(rel) {
				return err
			}
			info, err := e.Info()
			if err != nil {
				return err
			}
			writePart(h, []byte(rel))
			writePart(h, []byte(info.Mode().String()))
			if e.IsDir() {
				return nil
			}
			if !info.Mode().IsRegular() {
				return errCacheUnavailable
			}
			raw, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			writePart(h, raw)
			return nil
		})
		if err != nil {
			return "", err
		}
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}

func observedOutput(relative string) bool {
	for _, name := range outputs {
		if relative == name {
			return true
		}
	}
	return false
}

// RunObservedWorker runs inside the disposable mount and network namespace.
func RunObservedWorker(args []string) error {
	if len(args) != 2 || len(args[1]) != 64 {
		return errCacheUnavailable
	}
	if dir, err := os.Getwd(); err != nil || dir != observedRoot {
		return errCacheUnavailable
	}
	initial, err := readOutputs(observedRoot)
	if err != nil {
		return err
	}
	if args[0] == "check" {
		_, proof, err := readObservedProof("/proof/input.json")
		if err != nil || proof.Profile != args[1] || proof.Initial != outputsDigest(initial) {
			return errCacheUnavailable
		}
		return checkObservedInputs(proof.Inputs)
	}
	if args[0] != "record" {
		return errCacheUnavailable
	}
	return recordObservedInputs(args[1], initial)
}

func checkObservedInputs(inputs []evidence.PathObservation) error {
	var checked evidence.PathObservation
	for _, input := range inputs {
		if input.Path == checked.Path && input.Errno == checked.Errno &&
			input.Snapshot == checked.Snapshot {
			continue
		}
		snapshot, err := maps.SnapshotObserved(input.Path, input.Operation, input.Errno)
		if err != nil || snapshot != input.Snapshot {
			return fmt.Errorf("observed generator input changed: %s", input.Path)
		}
		checked = input
	}
	return nil
}

func recordObservedInputs(profile string, initial [][]byte) error {
	seen := map[string]evidence.PathObservation{}
	previous := initial
	for pass := 0; pass < 2; pass++ {
		for _, command := range generatorCommands("/go/bin/go") {
			if command[0] == "bash" {
				command[0] = "/usr/bin/bash"
			}
			report, err := evidence.TraceWithOptions(command, os.Stdout, os.Stderr,
				evidence.TraceOptions{ImageRoot: observedRoot})
			if err != nil || !report.Complete || !report.InputsComplete || report.ExitCode != 0 {
				return fmt.Errorf("incomplete generator observation: %v %s %v",
					err, report.Reason, report.InputReasons)
			}
			for _, item := range report.Paths {
				rel, _ := filepath.Rel(observedRoot, item.Path)
				if item.Ignored || maps.ExcludedPath(observedRoot, item.Path, nil) || observedOutput(rel) {
					continue
				}
				if nonLinkScriptDirectory(item) {
					item.Errno = 0
				}
				key := item.Path + "\x00" + item.Operation
				if old, ok := seen[key]; ok && old.Errno != item.Errno {
					return fmt.Errorf("generator input lookup changed: %s", item.Path)
				}
				snapshot, err := maps.SnapshotObserved(item.Path, item.Operation, item.Errno)
				if err != nil || item.Snapshot != "" && item.Snapshot != snapshot {
					return fmt.Errorf("cannot bind observed generator input %s: %v", item.Path, err)
				}
				if old, ok := seen[key]; ok && old.Snapshot != snapshot {
					return fmt.Errorf("generator input snapshot changed: %s", item.Path)
				}
				item.Snapshot = snapshot
				seen[key] = item
			}
		}
		values, err := readOutputs(observedRoot)
		if err != nil {
			return err
		}
		if sameOutputs(previous, values) {
			return writeObservedResult(profile, seen, initial, values)
		}
		previous = values
	}
	return errors.New("observed trust outputs did not reach a fixed point")
}

// Bash resolves the generator script location with readlink on these three
// image directories. An existing real directory binds that negative result.
func nonLinkScriptDirectory(item evidence.PathObservation) bool {
	if item.Operation != "lookup" || item.Errno != int(syscall.EINVAL) {
		return false
	}
	switch item.Path {
	case observedRoot, observedRoot + "/scripts", observedRoot + "/scripts/dev":
		info, err := os.Lstat(item.Path)
		return err == nil && info.IsDir()
	}
	return false
}

func writeObservedResult(profile string, seen map[string]evidence.PathObservation,
	initial, final [][]byte,
) error {
	if len(seen) == 0 || len(seen) > observedInputLimit {
		return errCacheUnavailable
	}
	keys := make([]string, 0, len(seen))
	for k := range seen {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	proof := observedProof{Profile: profile, Initial: outputsDigest(initial),
		Output: outputsDigest(final)}
	for _, k := range keys {
		proof.Inputs = append(proof.Inputs, seen[k])
	}
	if err := checkObservedInputs(proof.Inputs); err != nil {
		return err
	}
	raw, err := json.Marshal(proof)
	if err != nil || len(raw) > observedRecordLimit {
		return errCacheUnavailable
	}
	return writeCacheFile("/proof/result.json", raw)
}
