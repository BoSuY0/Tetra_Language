//go:build linux

package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"

	"tetra_language/tools/internal/verify"
	"tetra_language/tools/internal/verify/admission"
	verifyexec "tetra_language/tools/internal/verify/exec"
	verifyfull "tetra_language/tools/internal/verify/full"
	"tetra_language/tools/internal/verify/slot"
	"tetra_language/tools/internal/verify/trust"
)

type fullExecutor struct {
	inner     verifyexec.Executor
	uncertain atomic.Bool
	module    atomic.Pointer[fullModuleCache]
	// codeGraph prepares the leg's private index copy; nil selects the sealed-image clone.
	codeGraph func(ctx context.Context, image string) (path, digest string, err error)
}

const (
	codeGraphLeg      = "merge.knowledge-graph-baseline"
	codeGraphVariable = "TETRA_VERIFY_CODEGRAPH_COPY"
)

func (e *fullExecutor) Run(ctx context.Context, job verifyexec.Job) (verifyexec.Outcome, error) {
	if module := e.module.Load(); module != nil {
		if err := module.validate(job); err != nil {
			return verifyexec.Outcome{}, err
		}
	}
	var bound []string
	if job.Name == codeGraphLeg {
		prepare := e.codeGraph
		if prepare == nil {
			prepare = slot.PrepareCodeGraphCopy
		}
		// The copy is compared with the captured index before the leg starts;
		// a difference refuses this leg and nothing is launched.
		copyPath, digest, err := prepare(ctx, job.Dir)
		hex, prefixed := strings.CutPrefix(digest, "sha256:")
		if err == nil && (!filepath.IsAbs(copyPath) || !prefixed || len(hex) != 64 ||
			strings.Trim(hex, "0123456789abcdef") != "") {
			err = errors.New("CodeGraph copy has no checked digest")
		}
		if err != nil {
			return verifyexec.Outcome{}, fmt.Errorf("%s refused: %w", codeGraphLeg, err)
		}
		job.Env = envWith(job.Env, map[string]string{codeGraphVariable: copyPath})
		bound = []string{codeGraphVariable + "=" + copyPath,
			"codegraph_copy_digest=" + digest}
		if job.Stdout != nil {
			fmt.Fprintf(job.Stdout, "captured CodeGraph copy: %s\n", digest)
		}
	}
	out, err := e.inner.Run(ctx, job)
	if errors.Is(err, admission.ErrScopeUncertain) {
		e.uncertain.Store(true)
	}
	out.Bound = append(out.Bound, bound...)
	return out, err
}

type fullSlots struct {
	root, moduleSource, goRoot, trustLock string
	archiveDigest                         string
	manifest                              slot.Manifest
	preSeal                               verify.PreSeal
	exact                                 *exactCapture
	executor                              *fullExecutor
	retired                               *retiredCleanups
	// identify is replaceable by a fixture; nil selects the Btrfs identity.
	identify func(ctx context.Context, path string) (string, error)
}

func (p *fullSlots) slotIdentity(ctx context.Context, path string) (string, error) {
	if p.identify != nil {
		return p.identify(ctx, path)
	}
	return slot.Identity(ctx, path)
}

type fullLease struct {
	provider         *fullSlots
	reserved         *reservedSlot
	image            slot.Image
	moduleCreated    bool
	moduleID         string
	exactCheckpoint  string
	exactImageChecks int
	exactTrustPasses int
}

func (l *fullLease) ExactTrustPasses() int { return l.exactTrustPasses }

func (p *fullSlots) Acquire(ctx context.Context, level slot.Level) (verifyfull.SlotLease, error) {
	if level != slot.Full {
		return nil, errors.New("full provider requires a full image")
	}
	if p.executor == nil || p.executor.inner == nil {
		return nil, errors.New("full provider requires a tracked executor")
	}
	if p.exact != nil {
		if p.exact.root != p.root {
			return nil, errors.New("exact capture and provider use different source roots")
		}
		lease, err := p.exact.acquire(ctx, p)
		if err != nil {
			return nil, err
		}
		module, err := newFullModuleCache(lease, p.manifest.Scratch)
		if err != nil {
			return nil, errors.Join(err, lease.reserved.release(false))
		}
		p.executor.module.Store(module)
		return lease, nil
	}
	p.retired = &retiredCleanups{}
	ctx = context.WithValue(ctx, retiredCleanupKey{}, p.retired)
	ctx = slot.WithMetadataHeadroomCheck(ctx, func(ctx context.Context, path string) error {
		return requireImageHeadroom(ctx, p.root, path)
	})
	s, err := reserveFull(ctx, p.root, p.manifest)
	if err != nil {
		return nil, err
	}
	lease := &fullLease{provider: p, reserved: s}
	image, err := slot.Capture(ctx, p.root, s.path, p.manifest, p.preSeal, slot.Full)
	lease.image = image
	if err != nil && !image.Created {
		return nil, errors.Join(err, s.release(true))
	}
	if image.Created {
		s.identity, _ = slot.Identity(context.Background(), s.path)
	}
	if err == nil {
		if s.identity == "" {
			err = errors.New("cannot identify full slot")
		} else {
			err = p.verifyImage(ctx, lease)
		}
	}
	if err == nil {
		err = lease.seedModuleCache(ctx)
	}
	if err == nil {
		err = p.verifyImage(ctx, lease)
	}
	if err == nil {
		var module *fullModuleCache
		module, err = newFullModuleCache(lease, p.manifest.Scratch)
		if err == nil {
			p.executor.module.Store(module)
		}
	}
	if err != nil {
		cleanup := lease.Release(context.Background(), p.executor.uncertain.Load())
		return nil, errors.Join(err, cleanup)
	}
	return lease, nil
}

func (p *fullSlots) ReservationWarnings() []string {
	if p.retired == nil {
		return nil
	}
	return p.retired.wait()
}

func (p *fullSlots) verifyImage(ctx context.Context, current verifyfull.SlotLease) error {
	lease, ok := current.(*fullLease)
	if !ok || lease == nil || lease.provider != p || lease.reserved == nil ||
		lease.reserved.identity == "" {
		return errors.New("full image lease does not belong to this provider")
	}
	if p.exact != nil {
		stage := "verify-initial-image"
		switch lease.exactImageChecks {
		case 0:
		case 1:
			stage = "verify-final-image"
		default:
			return errors.New("unexpected exact image verification")
		}
		if _, err := p.exact.worker(ctx, stage, lease.reserved.identity,
			lease.exactCheckpoint); err != nil {
			return err
		}
		lease.exactImageChecks++
		return nil
	}
	identity, err := slot.Identity(ctx, lease.Path())
	if err != nil || identity != lease.reserved.identity {
		return errors.Join(errors.New("full slot identity changed"), err)
	}
	if err := requireReadOnlySubvolume(ctx, lease.Path()); err != nil {
		return err
	}
	if err := slot.CheckExceptions(lease.Path(), lease.image.Exceptions); err != nil {
		return fmt.Errorf("full slot writable input changed: %w", err)
	}
	if lease.moduleCreated {
		module := filepath.Join(lease.Path(), ".cache", "gomodcache")
		if pinned := p.executor.module.Load(); pinned != nil && pinned.image == lease.Path() {
			before, openErr := pinned.moduleFD.Stat()
			after, statErr := os.Lstat(module)
			if openErr != nil || statErr != nil || !os.SameFile(before, after) {
				return errors.Join(errors.New("full module cache path changed"), openErr, statErr)
			}
		}
		moduleID, err := slot.Identity(ctx, module)
		if err != nil || lease.moduleID == "" || moduleID != lease.moduleID {
			return errors.Join(errors.New("full module cache identity changed"), err)
		}
		if err := requireReadOnlySubvolume(ctx, module); err != nil {
			return err
		}
	}
	if err := trust.RequireLiveStamps(p.root, lease.Path(), p.trustLock); err != nil {
		return err
	}
	tree, err := slot.LiveTree(ctx, p.root)
	if err != nil || tree != lease.image.GitTree {
		return errors.Join(errors.New("live tree differs from the captured full image"), err)
	}
	return nil
}

func (l *fullLease) Path() string      { return l.reserved.path }
func (l *fullLease) Image() slot.Image { return l.image }

func (l *fullLease) SaveTreeManifest(ctx context.Context, runDir string) error {
	if c := l.provider.exact; c != nil {
		if runDir != filepath.Join(c.root, ".cache/verify/runs", c.runKey) {
			return errors.New("exact tree manifest requires the bootstrapped run directory")
		}
		_, err := c.worker(ctx, "record-tree-manifest", l.reserved.identity, l.exactCheckpoint)
		return err
	}
	manifest, err := verifyfull.CaptureTreeManifest(ctx, l.Path(), l.image.GitTree)
	if err != nil {
		return err
	}
	return verifyfull.WriteTreeManifest(runDir, manifest)
}

func (l *fullLease) PinnedModuleCache() *os.File {
	module := l.provider.executor.module.Load()
	if module == nil || module.image != l.Path() {
		return nil
	}
	return module.moduleFD
}

// fullLeaseEnvironment ensures the launcher and its toolchain come from the
// leased module subvolume, rather than the mutable host Go installation.
func fullLeaseEnvironment(current verifyfull.SlotLease, env []string) ([]string, error) {
	lease, ok := current.(*fullLease)
	if !ok || lease == nil || lease.reserved == nil || !lease.moduleCreated ||
		!filepath.IsAbs(lease.Path()) {
		return nil, errors.New("full job environment requires a seeded lease")
	}
	goRoot := filepath.Join(lease.Path(), ".cache", "gomodcache", ".verify-toolchain")
	goBinary := filepath.Join(goRoot, "bin", "go")
	info, err := os.Lstat(goBinary)
	if err != nil || !info.Mode().IsRegular() || info.Mode()&0o111 == 0 {
		return nil, errors.Join(errors.New("sealed Go launcher is unavailable"), err)
	}
	path := ""
	for _, item := range env {
		if key, value, found := strings.Cut(item, "="); found && key == "PATH" {
			path = value
		}
	}
	if path == "" {
		return nil, errors.New("full job environment has no PATH")
	}
	for _, part := range filepath.SplitList(path) {
		if !filepath.IsAbs(part) {
			return nil, errors.New("full job PATH contains a relative directory")
		}
	}
	return envWith(env, map[string]string{
		"PATH":   filepath.Join(goRoot, "bin") + string(os.PathListSeparator) + path,
		"GOROOT": goRoot, "PWD": lease.Path(),
		"TETRA_VERIFY_IMAGE_ROOT": lease.Path(),
		"TETRA_VERIFY_CACHE_ROOT": filepath.Join(lease.Path(), ".cache", "compiler-cache"),
	}), nil
}

func (l *fullLease) seedModuleCache(ctx context.Context) error {
	module := filepath.Join(l.Path(), ".cache", "gomodcache")
	if _, err := os.Lstat(module); !errors.Is(err, os.ErrNotExist) {
		return errors.New("full module cache path already exists")
	}
	if err := slot.CheckMetadataHeadroom(ctx, filepath.Dir(module), nil); err != nil {
		return err
	}
	if err := fullCommand(ctx, "btrfs", "subvolume", "create", module); err != nil {
		return err
	}
	l.moduleCreated = true
	if err := fullCommand(ctx, "cp", "-a", "--reflink=always", "--",
		l.provider.moduleSource+string(os.PathSeparator)+".", module); err != nil {
		return err
	}
	toolchain := filepath.Join(module, ".verify-toolchain")
	if err := fullCommand(ctx, "cp", "-a", "--reflink=always", "--",
		l.provider.goRoot, toolchain); err != nil {
		return err
	}
	if err := fullCommand(ctx, "btrfs", "property", "set", "-ts", module, "ro", "true"); err != nil {
		return err
	}
	digest := l.provider.archiveDigest
	if digest == "" {
		digest = fullToolchainArchiveSHA256
	}
	if err := verifyFullToolchain(ctx, toolchain, filepath.Join(module, fullToolchainArchive),
		digest); err != nil {
		return fmt.Errorf("validate sealed toolchain: %w", err)
	}
	id, err := slot.Identity(ctx, module)
	if err == nil {
		l.moduleID = id
	}
	return err
}

func requireReadOnlySubvolume(ctx context.Context, path string) error {
	out, err := exec.CommandContext(ctx, "btrfs", "property", "get", "-ts", path, "ro").Output()
	if err != nil || strings.TrimSpace(string(out)) != "ro=true" {
		return errors.Join(fmt.Errorf("full input is not read-only: %s", path), err)
	}
	return nil
}

func fullCommand(ctx context.Context, name string, args ...string) error {
	cmd := exec.CommandContext(ctx, name, args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s: %w: %s", name, err, strings.TrimSpace(string(out)))
	}
	return nil
}

func (l *fullLease) Release(ctx context.Context, keep bool) (returnErr error) {
	module := l.provider.executor.module.Load()
	if module != nil && module.image == l.Path() &&
		l.provider.executor.module.CompareAndSwap(module, nil) {
		defer func() { returnErr = errors.Join(returnErr, module.moduleFD.Close()) }()
	}
	if l.provider.executor.uncertain.Load() {
		return l.reserved.release(false)
	}
	if l.provider.exact != nil {
		return l.reserved.release(keep && l.exactImageChecks == 2)
	}
	identity, err := l.provider.slotIdentity(ctx, l.Path())
	if err != nil || identity == "" || identity != l.reserved.identity {
		if keep {
			return l.reserved.release(false)
		}
		return errors.Join(errors.New("full slot identity changed; slot retained"), err,
			l.reserved.release(false))
	}
	if l.moduleCreated {
		module := filepath.Join(l.Path(), ".cache", "gomodcache")
		if err := fullCommand(ctx, "btrfs", "property", "set", "-ts", module, "ro", "false"); err != nil {
			return errors.Join(err, l.reserved.release(false))
		}
	}
	if keep {
		// Every job scope has ended, so the kept tree is idle: it stays for
		// inspection until the next request for this slot retires it. A busy
		// marker here would refuse every later full check.
		return l.reserved.release(true)
	}
	if err := slot.Cleanup(ctx, l.Path(), l.provider.manifest.Scratch); err != nil {
		return errors.Join(err, l.reserved.release(false))
	}
	return l.reserved.release(false)
}
