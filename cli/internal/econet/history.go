package econet

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"tetra_language/cli/internal/cmd/materialize"
	"tetra_language/compiler/ir/tsir"
	"tetra_language/internal/strictjson"
)

const domain = "tetra.eco.commit.v1\x00"

type Revision struct {
	Parents          []string
	Message          string
	Todex, Interface string
	Contract         Contract
	Author           []byte
	Signature        []byte
}

type refs struct {
	Head     string
	Branches map[string]string
}

type History struct {
	dir  string
	key  ed25519.PrivateKey
	refs refs
}

var objectName = regexp.MustCompile(`^[a-f0-9]{64}$`)
var branchName = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9_.-]{0,47}$`)

func OpenHistory(root string, key ed25519.PrivateKey) (*History, error) {
	dir := filepath.Join(root, ".tetra", "eco")
	if err := os.MkdirAll(filepath.Join(dir, "objects"), 0700); err != nil {
		return nil, err
	}
	h := &History{dir: dir, key: key, refs: refs{"main", map[string]string{"main": ""}}}
	raw, err := os.ReadFile(filepath.Join(dir, "refs"))
	if os.IsNotExist(err) {
		return h, nil
	}
	if err != nil {
		return nil, err
	}
	if err := strictjson.Decode(raw, &h.refs, strictjson.DefaultLimits()); err != nil {
		return nil, err
	}
	if _, ok := h.refs.Branches[h.refs.Head]; !ok {
		return nil, fmt.Errorf("invalid HEAD")
	}
	for name, id := range h.refs.Branches {
		if !branchName.MatchString(name) || id != "" && !objectName.MatchString(id) {
			return nil, fmt.Errorf("invalid branch %q", name)
		}
	}
	return h, nil
}

func canonical(v any) []byte {
	raw, err := json.Marshal(v)
	if err != nil {
		panic(err)
	} // All stored types use strings, bytes, maps and slices.
	return raw
}

func (r Revision) signed() []byte {
	r.Signature = nil
	return append([]byte(domain), canonical(r)...)
}

func (r Revision) Signer() string { return fmt.Sprintf("sha256:%x", sha256.Sum256(r.Author)) }

func (h *History) save(next refs) error {
	path := filepath.Join(h.dir, "refs")
	f, err := os.OpenFile(path+".lock", os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	f.Close()
	defer os.Remove(path + ".lock")
	raw, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if os.IsNotExist(err) {
		raw = canonical(refs{"main", map[string]string{"main": ""}})
	}
	if !bytes.Equal(raw, canonical(h.refs)) {
		return fmt.Errorf("branch changed; retry")
	}
	if err := materialize.AtomicWrite(path, canonical(next), 0600); err != nil {
		return err
	}
	h.refs = next
	return nil
}

func (h *History) point(branch, id string) error {
	next := refs{Head: branch, Branches: map[string]string{}}
	for b, v := range h.refs.Branches {
		next.Branches[b] = v
	}
	next.Branches[branch] = id
	return h.save(next)
}

func (h *History) Head() string { return h.refs.Branches[h.refs.Head] }

func (h *History) Resolve(name string) (string, error) {
	if name == "HEAD" {
		name = h.refs.Head
	}
	if id, ok := h.refs.Branches[name]; ok {
		name = id
	}
	if !objectName.MatchString(name) {
		return "", fmt.Errorf("unknown or empty revision %q", name)
	}
	return name, nil
}

func (h *History) Branch(name, from string) error {
	if !branchName.MatchString(name) || name == "HEAD" {
		return fmt.Errorf("invalid branch %q", name)
	}
	id, exists := h.refs.Branches[name]
	if exists && from != "" {
		return fmt.Errorf("branch %s already exists", name)
	}
	if !exists {
		id = h.Head()
	}
	if from != "" {
		base, err := h.Resolve(from)
		if err != nil {
			return err
		}
		if _, err := h.Read(base); err != nil {
			return err
		}
		id = base
	}
	return h.point(name, id)
}

func (h *History) put(raw []byte) error {
	path := filepath.Join(h.dir, "objects", Hash(raw))
	if old, err := os.ReadFile(path); err == nil {
		if !bytes.Equal(old, raw) {
			return fmt.Errorf("corrupt object %s", path)
		}
		return nil
	} else if !os.IsNotExist(err) {
		return err
	}
	return materialize.AtomicWrite(path, raw, 0600)
}

func (h *History) read(id string) ([]byte, error) {
	if !objectName.MatchString(id) {
		return nil, fmt.Errorf("invalid object id")
	}
	f, err := os.Open(filepath.Join(h.dir, "objects", id))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, tsir.MaxBundleSize+1))
	if err != nil {
		return nil, err
	}
	if len(raw) > tsir.MaxBundleSize || Hash(raw) != id {
		return nil, fmt.Errorf("corrupt object %s", id)
	}
	return raw, nil
}

type objectReader func(string) ([]byte, error)

func verified(id string, read objectReader) (Revision, error) {
	var r Revision
	raw, err := read(id)
	if err != nil {
		return r, err
	}
	if err := strictjson.Decode(raw, &r, strictjson.DefaultLimits()); err != nil {
		return r, err
	}
	if !bytes.Equal(canonical(r), raw) || len(r.Parents) > 2 ||
		len(r.Author) != ed25519.PublicKeySize || !ed25519.Verify(r.Author, r.signed(), r.Signature) {
		return r, fmt.Errorf("%s: invalid signed revision", id)
	}
	if _, err := read(r.Interface); err != nil {
		return r, err
	}
	data, err := read(r.Todex)
	if err != nil {
		return r, err
	}
	b, err := tsir.Open(bytes.NewReader(data))
	if err != nil {
		return r, err
	}
	if b.Signer() != sha256.Sum256(r.Author) {
		return r, fmt.Errorf("Todex signer mismatch")
	}
	return r, nil
}

func (h *History) Read(name string) (Revision, error) {
	id, err := h.Resolve(name)
	if err != nil {
		return Revision{}, err
	}
	return verified(id, h.read)
}

func (h *History) Commit(im *Image, message string, merge string) (string, error) {
	r := Revision{Message: message, Todex: Hash(im.Raw), Interface: Hash(im.Interface),
		Contract: im.Contract, Author: h.key.Public().(ed25519.PublicKey)}
	if len(message) > 4096 || strings.TrimSpace(message) == "" {
		return "", fmt.Errorf("expected a commit message (1..4096 bytes)")
	}
	for _, parent := range []string{h.Head(), merge} {
		if parent == "" {
			continue
		}
		prev, err := h.Read(parent)
		if err != nil {
			return "", err
		}
		if prev.Contract.ID != r.Contract.ID {
			return "", fmt.Errorf("different capsule")
		}
		if merge != "" {
			if changes, reject := Diff(prev.Contract, r.Contract); reject {
				return "", fmt.Errorf("unsafe merge: %s", strings.Join(changes, ", "))
			}
		}
		r.Parents = append(r.Parents, parent)
	}
	r.Signature = ed25519.Sign(h.key, r.signed())
	raw := canonical(r)
	for _, obj := range [][]byte{im.Raw, im.Interface, raw} {
		if err := h.put(obj); err != nil {
			return "", err
		}
	}
	id := Hash(raw)
	if _, err := h.Read(id); err != nil {
		return "", err
	}
	return id, h.point(h.refs.Head, id)
}

// Walk also authenticates every reachable revision, not just the tip.
func walk(tip string, read objectReader, visit func(string, Revision) error) error {
	todo := []string{tip}
	seen := map[string]bool{}
	for len(todo) > 0 {
		id := todo[0]
		todo = todo[1:]
		if seen[id] {
			continue
		}
		seen[id] = true
		r, err := verified(id, read)
		if err != nil {
			return err
		}
		if err := visit(id, r); err != nil {
			return err
		}
		todo = append(todo, r.Parents...)
	}
	return nil
}

func (h *History) Log(name string, out io.Writer) error {
	id, err := h.Resolve(name)
	if err != nil {
		return err
	}
	return walk(id, h.read, func(id string, r Revision) error {
		_, err := fmt.Fprintf(out, "%s %q parents=%s\n", id, r.Message, strings.Join(r.Parents, ","))
		return err
	})
}

func (h *History) ancestors(tip string) ([]string, error) {
	var ids []string
	err := walk(tip, h.read, func(id string, _ Revision) error { ids = append(ids, id); return nil })
	return ids, err
}

func (h *History) Merge(name string, resolution *Image) (string, error) {
	id, err := h.Resolve(name)
	if err != nil {
		return "", err
	}
	source, err := h.ancestors(id)
	if err != nil {
		return "", err
	}
	head := h.Head()
	if head == "" {
		return id, h.point(h.refs.Head, id)
	}
	dest, err := h.ancestors(head)
	if err != nil {
		return "", err
	}
	if slices.Contains(dest, id) {
		return head, nil
	}
	if slices.Contains(source, head) {
		a, err := h.Read(head)
		if err != nil {
			return "", err
		}
		b, err := h.Read(id)
		if err != nil {
			return "", err
		}
		if changes, reject := Diff(a.Contract, b.Contract); reject {
			return "", fmt.Errorf("unsafe merge: %s", strings.Join(changes, ", "))
		}
		return id, h.point(h.refs.Head, id)
	}
	if resolution == nil {
		return "", fmt.Errorf("diverged: resolve the source tree and merge --resolved %s", name)
	}
	return h.Commit(resolution, "Merge "+name, id)
}
