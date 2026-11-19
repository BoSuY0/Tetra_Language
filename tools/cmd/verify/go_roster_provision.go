//go:build linux

package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"golang.org/x/mod/modfile"
	"golang.org/x/mod/module"
	"golang.org/x/mod/sumdb/dirhash"
	modzip "golang.org/x/mod/zip"

	"tetra_language/internal/strictjson"
	verifyfull "tetra_language/tools/internal/verify/full"
)

const (
	goRosterProvisionSchema = "tetra.verify.go-roster-dependencies.v1"
	goRosterProvisionMode   = "canonical-go-list-metadata"
	goRosterManifestMax     = 1 << 20
	goRosterInfoMax         = 64 << 10
)

type goRosterProvisionPin struct {
	path string
	sha  string
}

type goRosterProvision struct {
	Schema       string                 `json:"schema"`
	Commit       string                 `json:"approved_commit"`
	Tree         string                 `json:"approved_tree"`
	Profile      string                 `json:"profile"`
	Platform     string                 `json:"platform"`
	Mode         string                 `json:"mode"`
	Toolchain    string                 `json:"go_version"`
	ToolchainSHA string                 `json:"toolchain_archive_sha256"`
	Revisions    map[string]string      `json:"input_git_blobs"`
	Modules      []goRosterProvisionMod `json:"modules"`

	bundle *os.Root
}

type goRosterProvisionMod struct {
	Path    string `json:"path"`
	Version string `json:"version"`
	Mod     string `json:"mod_sha256"`
	Info    string `json:"info_sha256,omitempty"`
	Zip     string `json:"zip_sha256,omitempty"`
}

type goProvisionArchive struct {
	module.Version
	modSum, zipSum string
}

func readGoRosterProvision(
	pin goRosterProvisionPin, contract fullContract, modules map[string]string,
	entries map[string]verifyfull.TreeEntry,
) (*goRosterProvision, error) {
	dir := filepath.Dir(pin.path)
	if resolved, err := filepath.EvalSymlinks(dir); err != nil || resolved != dir {
		return nil, fmt.Errorf("dependency manifest directory is not a canonical nonsymlink path")
	}
	base, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	var provision goRosterProvision
	defer func() {
		if provision.bundle == nil {
			_ = base.Close()
		}
	}()
	f, err := openGoProvisionFile(base, filepath.Base(pin.path), goRosterManifestMax)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, goRosterManifestMax+1))
	if err != nil || len(raw) > goRosterManifestMax ||
		fmt.Sprintf("%x", sha256.Sum256(raw)) != pin.sha {
		return nil, fmt.Errorf("dependency manifest differs from the independently expected bytes")
	}
	limits := strictjson.DefaultLimits()
	limits.MaxInputBytes = goRosterManifestMax
	if err := strictjson.Decode(raw, &provision, limits); err != nil {
		return nil, fmt.Errorf("invalid dependency manifest: %w", err)
	}
	if provision.Schema != goRosterProvisionSchema || provision.Mode != goRosterProvisionMode ||
		provision.Commit != contract.ApprovedCommit || provision.Tree != contract.ApprovedTree ||
		provision.Profile != contract.Profile || provision.Platform != contract.Platform ||
		provision.Toolchain != canonicalGoRosterEnv()["GOTOOLCHAIN"] ||
		provision.ToolchainSHA != fullToolchainArchiveSHA256 ||
		!maps.Equal(provision.Revisions, goProvisionRevisions(entries, modules)) ||
		len(provision.Modules) == 0 {
		return nil, fmt.Errorf("dependency manifest does not bind the exact canonical Go inputs")
	}
	provision.bundle = base
	return &provision, nil
}

func goProvisionRevisions(
	entries map[string]verifyfull.TreeEntry, modules map[string]string,
) map[string]string {
	revisions := map[string]string{}
	policy := []string{fullTierSource, fullRepoGate, fullWrapper, "go.work", "go.work.sum"}
	for _, name := range policy {
		if entry, ok := entries[name]; ok {
			revisions[name] = entry.OID
		}
	}
	for dir := range modules {
		for _, file := range []string{"go.mod", "go.sum"} {
			name := path.Join(dir, file)
			if entry, ok := entries[name]; ok {
				revisions[name] = entry.OID
			}
		}
	}
	return revisions
}

func (p goRosterProvision) stage(
	ctx context.Context, image, proxy string, workspace map[string]string,
) ([]goProvisionArchive, error) {
	sums, err := goProvisionSums(image, p.Revisions)
	if err != nil {
		return nil, err
	}
	seen := map[module.Version]bool{}
	mainModules := slices.Collect(maps.Values(workspace))
	var archives []goProvisionArchive
	for _, item := range p.Modules {
		mod := module.Version{Path: item.Path, Version: item.Version}
		if err := module.Check(mod.Path, mod.Version); err != nil ||
			module.CanonicalVersion(mod.Version) != mod.Version || seen[mod] ||
			slices.Contains(mainModules, mod.Path) || !goRosterDigest.MatchString(item.Mod) ||
			(item.Zip == "") != (item.Info == "") ||
			(item.Zip != "" && (!goRosterDigest.MatchString(item.Zip) ||
				!goRosterDigest.MatchString(item.Info))) {
			return nil, fmt.Errorf("invalid or duplicate dependency manifest record: %s", mod)
		}
		seen[mod] = true
		mp, _ := module.EscapePath(mod.Path)
		mv, _ := module.EscapeVersion(mod.Version)
		stem := path.Join(mp, "@v", mv)
		target := filepath.Join(proxy, stem)
		if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
			return nil, err
		}
		if err := copyGoProvisionFile(ctx, p.bundle, stem+".mod", target+".mod",
			item.Mod, modzip.MaxGoMod); err != nil {
			return nil, err
		}
		raw, err := os.ReadFile(target + ".mod")
		if err != nil || modfile.ModulePath(raw) != mod.Path {
			return nil, fmt.Errorf("module metadata has wrong module identity: %s", mod)
		}
		modSum, err := dirhash.Hash1([]string{"go.mod"}, func(string) (io.ReadCloser, error) {
			return io.NopCloser(bytes.NewReader(raw)), nil
		})
		modFile := module.Version{Path: mod.Path, Version: mod.Version + "/go.mod"}
		if err != nil || sums[modFile] != modSum {
			return nil, fmt.Errorf("module metadata differs from the committed Go checksum: %s", mod)
		}
		if item.Zip == "" {
			continue
		}
		zipSum := sums[mod]
		if zipSum == "" {
			return nil, fmt.Errorf("no committed Go archive checksum for %s", mod)
		}
		if err := copyGoProvisionFile(ctx, p.bundle, stem+".info", target+".info",
			item.Info, goRosterInfoMax); err != nil {
			return nil, err
		}
		var info struct {
			Version string
			Time    time.Time
		}
		err = strictjson.DecodeExtensibleFile(target+".info", &info, strictjson.DefaultLimits())
		if err != nil || info.Version != mod.Version || info.Time.IsZero() {
			return nil, fmt.Errorf("module info does not describe the pinned version: %s", mod)
		}
		if err := copyGoProvisionFile(ctx, p.bundle, stem+".zip", target+".zip",
			item.Zip, modzip.MaxZipFile); err != nil {
			return nil, err
		}
		archives = append(archives, goProvisionArchive{mod, modSum, zipSum})
	}
	if err := setEnumerationTreePermissions(proxy, 0o500); err != nil {
		return nil, err
	}
	return archives, nil
}

func goProvisionProxyURL(proxy string) string {
	return strings.ReplaceAll((&url.URL{Scheme: "file", Path: proxy}).String(), ",", "%2C")
}

func downloadGoProvisionArchives(
	ctx context.Context, image, binary string, env []string, archives []goProvisionArchive,
	run goEnumerationRunner,
) error {
	if len(archives) == 0 {
		return nil
	}
	args := []string{binary, "mod", "download", "-json"}
	want := make(map[module.Version]goProvisionArchive, len(archives))
	for _, archive := range archives {
		args = append(args, archive.Version.String())
		want[archive.Version] = archive
	}
	raw, err := run(ctx, image, env, args...)
	if err != nil {
		return fmt.Errorf("verify provision archives with pinned Go: %w", err)
	}
	limits := strictjson.DefaultLimits()
	if len(raw) > limits.MaxInputBytes {
		return fmt.Errorf("Go module download output exceeds the input limit")
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	for {
		var frame json.RawMessage
		if err := dec.Decode(&frame); err == io.EOF {
			break
		} else if err != nil {
			return fmt.Errorf("partial Go module download output: %w", err)
		}
		var row struct {
			Path, Version, Sum, GoModSum, Error string
		}
		if err := strictjson.DecodeExtensible(frame, &row, limits); err != nil {
			return err
		}
		mod := module.Version{Path: row.Path, Version: row.Version}
		archive, ok := want[mod]
		if !ok || row.Error != "" || row.Sum != archive.zipSum || row.GoModSum != archive.modSum {
			return fmt.Errorf("Go module download did not match committed checksums for %s", mod)
		}
		delete(want, mod)
	}
	if len(want) != 0 {
		return fmt.Errorf("Go module download omitted provisioned archives")
	}
	return nil
}

func goProvisionSums(image string, revisions map[string]string) (map[module.Version]string, error) {
	sums := map[module.Version]string{}
	for _, name := range slices.Sorted(maps.Keys(revisions)) {
		if name != "go.work.sum" && path.Base(name) != "go.sum" {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(image, name))
		if err != nil {
			return nil, err
		}
		for line := range strings.SplitSeq(string(raw), "\n") {
			fields := strings.Fields(line)
			if len(fields) == 0 {
				continue
			}
			if len(fields) != 3 {
				return nil, fmt.Errorf("invalid Go checksum row in %s", name)
			}
			version := strings.TrimSuffix(fields[1], "/go.mod")
			if module.CanonicalVersion(version) != version || module.Check(fields[0], version) != nil {
				return nil, fmt.Errorf("invalid Go checksum row in %s", name)
			}
			m := module.Version{Path: fields[0], Version: fields[1]}
			sum, h1 := strings.CutPrefix(fields[2], "h1:")
			digest, err := base64.StdEncoding.DecodeString(sum)
			if !h1 || err != nil || len(digest) != sha256.Size ||
				base64.StdEncoding.EncodeToString(digest) != sum || (sums[m] != "" && sums[m] != fields[2]) {
				return nil, fmt.Errorf("invalid or conflicting Go checksum in %s for %s", name, m)
			}
			sums[m] = fields[2]
		}
	}
	return sums, nil
}

func copyGoProvisionFile(
	ctx context.Context, base *os.Root, name, dest string, digest string, limit int64,
) error {
	source, err := openGoProvisionFile(base, "proxy/"+name, limit)
	if err != nil {
		return err
	}
	defer source.Close()
	target, err := os.OpenFile(dest, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o400)
	if err != nil {
		return err
	}
	h := sha256.New()
	reader := io.LimitReader(fullContextReader{ctx, source}, limit+1)
	n, err := io.Copy(io.MultiWriter(target, h), reader)
	closeErr := target.Close()
	if err != nil || closeErr != nil || n <= 0 || n > limit ||
		fmt.Sprintf("%x", h.Sum(nil)) != digest {
		return fmt.Errorf("dependency payload differs from its pinned bytes: %s", name)
	}
	return nil
}

func openGoProvisionFile(base *os.Root, name string, limit int64) (*os.File, error) {
	for dir := path.Dir(name); dir != "."; dir = path.Dir(dir) {
		info, err := base.Lstat(dir)
		if err != nil || !info.IsDir() {
			return nil, fmt.Errorf("no regular dependency provider directory at %s", dir)
		}
	}
	before, err := base.Lstat(name)
	if err != nil || !before.Mode().IsRegular() {
		return nil, fmt.Errorf("no regular dependency input at %s", name)
	}
	f, err := base.OpenFile(name, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, fmt.Errorf("open dependency input %s: %w", name, err)
	}
	info, err := f.Stat()
	if err != nil || !os.SameFile(before, info) || info.Size() <= 0 || info.Size() > limit {
		_ = f.Close()
		return nil, fmt.Errorf("dependency input is not a bounded regular file: %s", name)
	}
	return f, nil
}
