package econet

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"tetra_language/cli/internal/cmd/materialize"
	"tetra_language/internal/strictjson"
)

const packLimit = 64 << 20

func decodePack(raw []byte, p *pack) error {
	limits := strictjson.DefaultLimits()
	limits.MaxStringBytes = 24 << 20
	return strictjson.Decode(raw, p, limits)
}

// One object per hash in a pack, even when branches share parents or ABIs.
type pack struct {
	Tip     string
	Objects map[string][]byte
}

func (h *History) export() (pack, error) {
	p := pack{Tip: h.Head(), Objects: map[string][]byte{}}
	size := 0
	err := walk(p.Tip, h.read, func(id string, r Revision) error {
		for _, k := range []string{id, r.Interface, r.Todex} {
			if p.Objects[k] != nil {
				continue
			}
			raw, err := h.read(k)
			if err != nil {
				return err
			}
			size += len(raw)
			if size > packLimit {
				return fmt.Errorf("history pack too large")
			}
			p.Objects[k] = raw
		}
		return nil
	})
	return p, err
}

func (p pack) check(local, trust string) (map[string]Revision, error) {
	used := map[string]bool{}
	read := func(id string) ([]byte, error) {
		raw, ok := p.Objects[id]
		if !ok || Hash(raw) != id {
			return nil, fmt.Errorf("invalid pack object %s", id)
		}
		used[id] = true
		return raw, nil
	}
	revisions := map[string]Revision{}
	err := walk(p.Tip, read, func(id string, r Revision) error {
		if r.Signer() != local && r.Signer() != trust {
			return fmt.Errorf("untrusted history signer %s", r.Signer())
		}
		if id == p.Tip && trust != "" && r.Signer() != trust {
			return fmt.Errorf("signer pin mismatch")
		}
		revisions[id] = r
		return nil
	})
	if err != nil {
		return nil, err
	}
	if len(used) != len(p.Objects) {
		return nil, fmt.Errorf("unreachable history objects")
	}
	return revisions, nil
}

func (h *History) Sync(ctx context.Context, op, remote, trust string) error {
	local := (Revision{Author: h.key.Public().(ed25519.PublicKey)}).Signer()
	if op == "push" || op == "mirror" {
		p, err := h.export()
		if err != nil {
			return err
		}
		if _, err := p.check(local, trust); err != nil {
			return err
		}
		raw := canonical(p)
		if len(raw) > packLimit {
			return fmt.Errorf("history pack too large")
		}
		_, err = h.transfer(ctx, remote, raw)
		return err
	}
	raw, err := h.transfer(ctx, remote, nil)
	if err != nil {
		return err
	}
	var p pack
	if err := decodePack(raw, &p); err != nil {
		return err
	}
	revs, err := p.check(local, trust)
	if err != nil {
		return err
	}
	if head := h.Head(); head != "" {
		prev, ok := revs[head]
		if !ok {
			return fmt.Errorf("non-fast-forward pull")
		}
		if diff, reject := Diff(prev.Contract, revs[p.Tip].Contract); reject {
			return fmt.Errorf("unsafe pull: %s", strings.Join(diff, ", "))
		}
	}
	for _, data := range p.Objects {
		if err := h.put(data); err != nil {
			return err
		}
	}
	return h.point(h.refs.Head, p.Tip)
}

func readPack(in io.Reader) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(in, packLimit+1))
	if len(b) > packLimit {
		return nil, fmt.Errorf("history pack too large")
	}
	return b, err
}

func (h *History) transfer(ctx context.Context, remote string, send []byte) ([]byte, error) {
	u, err := url.Parse(remote)
	if err != nil {
		return nil, err
	}
	switch u.Scheme {
	case "":
		if send != nil {
			if _, err := os.Lstat(remote); err == nil {
				f, err := os.Open(remote)
				if err != nil {
					return nil, err
				}
				defer f.Close()
				data, err := readPack(f)
				if err != nil {
					return nil, err
				}
				var old, next pack
				if decodePack(data, &old) != nil || decodePack(send, &next) != nil ||
					next.Objects[old.Tip] == nil {
					return nil, fmt.Errorf("refusing to replace unrelated history")
				}
			} else if !os.IsNotExist(err) {
				return nil, err
			}
			return nil, materialize.AtomicWrite(remote, send, 0600)
		}
		f, err := os.Open(remote)
		if err != nil {
			return nil, err
		}
		defer f.Close()
		return readPack(f)
	case "https":
		if u.User != nil {
			return nil, fmt.Errorf("credentials in URL are not supported")
		}
		method := http.MethodGet
		if send != nil {
			method = http.MethodPut
		}
		req, err := http.NewRequestWithContext(ctx, method, remote, bytes.NewReader(send))
		if err != nil {
			return nil, err
		}
		client := http.Client{Timeout: 30 * time.Second}
		client.CheckRedirect = func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		}
		resp, err := client.Do(req)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		if resp.StatusCode/100 != 2 {
			return nil, fmt.Errorf("history endpoint: %s", resp.Status)
		}
		if send != nil {
			return nil, nil
		}
		return readPack(resp.Body)
	case "ssh":
		return h.sftp(ctx, u, send)
	}
	return nil, fmt.Errorf("expected a pack path or https:// or ssh:// endpoint")
}

var sshName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]*$`)
var sshPath = regexp.MustCompile(`^/[A-Za-z0-9_./-]+$`)

func (h *History) sftp(ctx context.Context, u *url.URL, send []byte) ([]byte, error) {
	host := u.Hostname()
	if !sshName.MatchString(host) || !sshPath.MatchString(u.Path) || u.Port() != "" {
		return nil, fmt.Errorf("invalid ssh host or pack path")
	}
	if u.User != nil {
		if _, hasPW := u.User.Password(); hasPW || !sshName.MatchString(u.User.Username()) {
			return nil, fmt.Errorf("invalid ssh user")
		}
		host = u.User.Username() + "@" + host
	}
	dir, err := os.MkdirTemp(h.dir, "sync-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "pack")
	batch := "get " + u.Path + " pack\n"
	if send != nil {
		if err := os.WriteFile(path, send, 0600); err != nil {
			return nil, err
		}
		batch = "put pack " + u.Path + "\n"
	}
	cmd := exec.CommandContext(ctx, "sftp", "-b", "-", "-oStrictHostKeyChecking=yes", host)
	cmd.Dir = dir
	cmd.Stdin = strings.NewReader(batch)
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("ssh history transfer: %w", err)
	}
	if send != nil {
		return nil, nil
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return readPack(f)
}
