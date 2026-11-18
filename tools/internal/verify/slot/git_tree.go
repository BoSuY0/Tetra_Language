package slot

import (
	"bytes"
	"context"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"hash"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

type treeEntry struct {
	name, mode string
	digest     []byte
	directory  bool
}

type treeNode struct {
	dirs    map[string]*treeNode
	entries []treeEntry
}

// LiveTree returns a Git tree only when two complete reads agree. Individual
// files are also checked for replacement or writes while they are read.
func LiveTree(ctx context.Context, root string) (string, error) {
	first, err := gitTree(ctx, root, nil)
	if err != nil {
		return "", err
	}
	second, err := gitTree(ctx, root, nil)
	if err != nil {
		return "", err
	}
	if first != second {
		return "", fmt.Errorf("live tree changed during verification")
	}
	return first, nil
}

func gitTree(ctx context.Context, root string,
	exceptions map[string]exceptionInput) (string, error) {
	format := exec.CommandContext(ctx, "git", "rev-parse", "--show-object-format")
	format.Dir = root
	raw, err := format.Output()
	if err != nil {
		return "", err
	}
	var newHash func() hash.Hash
	switch strings.TrimSpace(string(raw)) {
	case "sha1":
		newHash = sha1.New
	case "sha256":
		newHash = sha256.New
	default:
		return "", fmt.Errorf("unsupported Git object format %q", strings.TrimSpace(string(raw)))
	}
	list := exec.CommandContext(ctx, "git", "ls-files", "--cached", "--others",
		"--exclude-standard", "-z")
	list.Dir = root
	list.Env = append(os.Environ(), "GIT_OPTIONAL_LOCKS=0")
	raw, err = list.Output()
	if err != nil {
		return "", err
	}
	tree := &treeNode{dirs: map[string]*treeNode{}}
	seen := map[string]bool{}
	for _, field := range bytes.Split(raw, []byte{0}) {
		name := string(field)
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		if !safe(name) {
			return "", fmt.Errorf("unsafe tracked path %q", name)
		}
		if err := ctx.Err(); err != nil {
			return "", err
		}
		entry, exists, err := gitBlob(root, name, exceptions, newHash)
		if err != nil {
			return "", err
		}
		if !exists {
			continue
		}
		parts := strings.Split(filepath.ToSlash(name), "/")
		parent := tree
		for _, part := range parts[:len(parts)-1] {
			if parent.dirs[part] == nil {
				parent.dirs[part] = &treeNode{dirs: map[string]*treeNode{}}
			}
			parent = parent.dirs[part]
		}
		entry.name = parts[len(parts)-1]
		parent.entries = append(parent.entries, entry)
	}
	return hex.EncodeToString(tree.digest(newHash)), nil
}

func gitBlob(root, name string, exceptions map[string]exceptionInput,
	newHash func() hash.Hash) (treeEntry, bool, error) {
	var entry treeEntry
	path := filepath.Join(root, name)
	if input, ok := exceptions[name]; ok {
		if !input.state.Exists {
			return entry, false, nil
		}
		entry.mode = "100644"
		if input.state.Mode&0o111 != 0 {
			entry.mode = "100755"
		}
		entry.digest = objectDigest(newHash, "blob", input.data)
		return entry, true, nil
	}
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return entry, false, nil
	}
	if err != nil {
		return entry, false, err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		target, err := os.Readlink(path)
		if err != nil {
			return entry, false, err
		}
		current, err := os.Lstat(path)
		if err != nil || !sameTreeFile(info, current) {
			return entry, false, fmt.Errorf("tree symlink changed while read: %s", name)
		}
		entry.mode = "120000"
		entry.digest = objectDigest(newHash, "blob", []byte(target))
		return entry, true, nil
	}
	if !info.Mode().IsRegular() {
		return entry, false, fmt.Errorf("tracked path is not a file: %s", name)
	}
	entry.mode = "100644"
	if info.Mode().Perm()&0o111 != 0 {
		entry.mode = "100755"
	}
	f, err := os.Open(path)
	if err != nil {
		return entry, false, err
	}
	h := newHash()
	fmt.Fprintf(h, "blob %d\x00", info.Size())
	_, err = io.Copy(h, f)
	after, statErr := f.Stat()
	current, pathErr := os.Lstat(path)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil || statErr != nil || pathErr != nil || !sameTreeFile(info, after) ||
		!sameTreeFile(info, current) {
		return entry, false, fmt.Errorf("tree file changed while read: %s", name)
	}
	entry.digest = h.Sum(nil)
	return entry, true, nil
}

func sameTreeFile(a, b os.FileInfo) bool {
	if a == nil || b == nil || !os.SameFile(a, b) || a.Mode() != b.Mode() ||
		a.Size() != b.Size() || !a.ModTime().Equal(b.ModTime()) {
		return false
	}
	return sameChangeTime(a, b)
}

func objectDigest(newHash func() hash.Hash, kind string, data []byte) []byte {
	h := newHash()
	fmt.Fprintf(h, "%s %d\x00", kind, len(data))
	_, _ = h.Write(data)
	return h.Sum(nil)
}

func (n *treeNode) digest(newHash func() hash.Hash) []byte {
	entries := append([]treeEntry(nil), n.entries...)
	for name, child := range n.dirs {
		entries = append(entries, treeEntry{name: name, mode: "40000", directory: true,
			digest: child.digest(newHash)})
	}
	sort.Slice(entries, func(i, j int) bool {
		left, right := entries[i].name+"\x00", entries[j].name+"\x00"
		if entries[i].directory {
			left = entries[i].name + "/"
		}
		if entries[j].directory {
			right = entries[j].name + "/"
		}
		return left < right
	})
	var body bytes.Buffer
	for _, entry := range entries {
		fmt.Fprintf(&body, "%s %s\x00", entry.mode, entry.name)
		body.Write(entry.digest)
	}
	return objectDigest(newHash, "tree", body.Bytes())
}
