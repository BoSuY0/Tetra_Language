package full

import (
	"bytes"
	"context"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"tetra_language/internal/strictjson"
)

// TreeEntry stores a Git tree leaf. Path is bytes because Git names need not be UTF-8.
type TreeEntry struct {
	Path []byte `json:"path"`
	Mode string `json:"mode"`
	OID  string `json:"oid"`
}

type TreeManifest struct {
	Schema  string      `json:"schema"`
	Format  string      `json:"format"`
	Entries []TreeEntry `json:"entries"`
}

const treeManifestName = "git-tree-manifest.json"

// CaptureTreeManifest records the paths of a leased image, without writing Git objects.
// The reconstructed tree must be the tree already bound to the image receipt.
func CaptureTreeManifest(ctx context.Context, root, expected string) (TreeManifest, error) {
	var manifest TreeManifest
	git := func(args ...string) ([]byte, error) {
		cmd := exec.CommandContext(ctx, "git", append([]string{"-c", "core.fsmonitor=false"}, args...)...)
		cmd.Dir = root
		cmd.Env = append(os.Environ(), "GIT_OPTIONAL_LOCKS=0")
		return cmd.Output()
	}
	format, err := git("rev-parse", "--show-object-format")
	if err != nil {
		return manifest, err
	}
	manifest = TreeManifest{Schema: "tetra.verify.git-tree-manifest.v1",
		Format: strings.TrimSpace(string(format)), Entries: []TreeEntry{}}
	newHash, err := gitHasher(manifest.Format)
	if err != nil {
		return manifest, err
	}
	raw, err := git("ls-files", "--cached", "--others", "--exclude-standard", "-z")
	if err != nil {
		return manifest, err
	}
	seen := map[string]bool{}
	for _, name := range bytes.Split(raw, []byte{0}) {
		if len(name) == 0 || seen[string(name)] {
			continue
		}
		seen[string(name)] = true
		if !safeTreePath(string(name)) {
			return manifest, fmt.Errorf("unsafe image path %q", name)
		}
		if err := ctx.Err(); err != nil {
			return manifest, err
		}
		path := filepath.Join(root, string(name))
		info, err := os.Lstat(path)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return manifest, err
		}
		entry := TreeEntry{Path: bytes.Clone(name), Mode: "100644"}
		var digest []byte
		if info.Mode()&os.ModeSymlink != 0 {
			target, err := os.Readlink(path)
			if err != nil {
				return manifest, err
			}
			entry.Mode = "120000"
			digest = gitObjectHash(newHash, "blob", []byte(target))
		} else {
			if !info.Mode().IsRegular() {
				return manifest, fmt.Errorf("image path is not a file: %q", name)
			}
			if info.Mode().Perm()&0o111 != 0 {
				entry.Mode = "100755"
			}
			file, err := os.Open(path)
			if err != nil {
				return manifest, err
			}
			h := newHash()
			fmt.Fprintf(h, "blob %d\x00", info.Size())
			_, copyErr := io.Copy(h, file)
			after, statErr := file.Stat()
			closeErr := file.Close()
			if copyErr != nil || statErr != nil || closeErr != nil || !os.SameFile(info, after) ||
				info.Size() != after.Size() || info.Mode() != after.Mode() ||
				!info.ModTime().Equal(after.ModTime()) {
				return manifest, fmt.Errorf("image file changed while read: %q", name)
			}
			digest = h.Sum(nil)
		}
		current, err := os.Lstat(path)
		if err != nil || !os.SameFile(info, current) || info.Mode() != current.Mode() ||
			info.Size() != current.Size() || !info.ModTime().Equal(current.ModTime()) {
			return manifest, fmt.Errorf("image path changed while read: %q", name)
		}
		entry.OID = hex.EncodeToString(digest)
		manifest.Entries = append(manifest.Entries, entry)
	}
	sort.Slice(manifest.Entries, func(i, j int) bool {
		return bytes.Compare(manifest.Entries[i].Path, manifest.Entries[j].Path) < 0
	})
	if err := manifest.Validate(expected); err != nil {
		return TreeManifest{}, err
	}
	return manifest, nil
}

func WriteTreeManifest(dir string, manifest TreeManifest) error {
	data, err := json.Marshal(manifest)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(dir, treeManifestName),
		os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(append(data, '\n'))
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	return err
}

// ReadTreeManifest authenticates every listed path against the receipt's Git tree.
func ReadTreeManifest(dir, expected string) (TreeManifest, error) {
	var manifest TreeManifest
	data, err := os.ReadFile(filepath.Join(dir, treeManifestName))
	if err != nil {
		return manifest, err
	}
	if err := strictjson.DecodeExtensible(data, &manifest, strictjson.UnlimitedLimits()); err != nil {
		return manifest, err
	}
	return manifest, manifest.Validate(expected)
}

type manifestNode struct {
	dirs   map[string]*manifestNode
	leaves map[string]TreeEntry
}

func (m TreeManifest) Validate(expected string) error {
	newHash, err := gitHasher(m.Format)
	if err != nil || m.Schema != "tetra.verify.git-tree-manifest.v1" || m.Entries == nil {
		return errors.New("invalid Git tree manifest")
	}
	root := &manifestNode{dirs: map[string]*manifestNode{}, leaves: map[string]TreeEntry{}}
	for _, entry := range m.Entries {
		name := string(entry.Path)
		digest, err := hex.DecodeString(entry.OID)
		if !safeTreePath(name) || err != nil || len(digest) != newHash().Size() ||
			entry.OID != strings.ToLower(entry.OID) ||
			(entry.Mode != "100644" && entry.Mode != "100755" && entry.Mode != "120000" &&
				entry.Mode != "160000") {
			return fmt.Errorf("invalid Git tree entry %q", name)
		}
		parts := strings.Split(name, "/")
		parent := root
		for _, part := range parts[:len(parts)-1] {
			if _, exists := parent.leaves[part]; exists {
				return fmt.Errorf("Git tree path conflict %q", name)
			}
			if parent.dirs[part] == nil {
				parent.dirs[part] = &manifestNode{dirs: map[string]*manifestNode{},
					leaves: map[string]TreeEntry{}}
			}
			parent = parent.dirs[part]
		}
		last := parts[len(parts)-1]
		if _, exists := parent.leaves[last]; exists || parent.dirs[last] != nil {
			return fmt.Errorf("duplicate or conflicting Git tree path %q", name)
		}
		parent.leaves[last] = entry
	}
	if actual := hex.EncodeToString(root.digest(newHash)); actual != expected {
		return fmt.Errorf("Git tree manifest differs from receipt: got %s", actual)
	}
	return nil
}

func (n *manifestNode) digest(newHash func() hash.Hash) []byte {
	type item struct {
		name, mode string
		digest     []byte
		dir        bool
	}
	var entries []item
	for name, child := range n.dirs {
		entries = append(entries, item{name: name, mode: "40000",
			digest: child.digest(newHash), dir: true})
	}
	for name, leaf := range n.leaves {
		digest, _ := hex.DecodeString(leaf.OID)
		entries = append(entries, item{name: name, mode: leaf.Mode, digest: digest})
	}
	sort.Slice(entries, func(i, j int) bool {
		left, right := entries[i].name+"\x00", entries[j].name+"\x00"
		if entries[i].dir {
			left = entries[i].name + "/"
		}
		if entries[j].dir {
			right = entries[j].name + "/"
		}
		return left < right
	})
	var body bytes.Buffer
	for _, entry := range entries {
		fmt.Fprintf(&body, "%s %s\x00", entry.mode, entry.name)
		body.Write(entry.digest)
	}
	return gitObjectHash(newHash, "tree", body.Bytes())
}

func safeTreePath(path string) bool {
	return path != "" && !strings.ContainsRune(path, '\x00') && !strings.HasPrefix(path, "/") &&
		filepath.ToSlash(filepath.Clean(path)) == path && path != ".." && !strings.HasPrefix(path, "../")
}

func gitHasher(format string) (func() hash.Hash, error) {
	switch format {
	case "sha1":
		return sha1.New, nil
	case "sha256":
		return sha256.New, nil
	default:
		return nil, fmt.Errorf("unsupported Git object format %q", format)
	}
}

func gitObjectHash(newHash func() hash.Hash, kind string, body []byte) []byte {
	h := newHash()
	fmt.Fprintf(h, "%s %d\x00", kind, len(body))
	_, _ = h.Write(body)
	return h.Sum(nil)
}
