package ecopm

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"tetra_language/internal/strictjson"
)

const LockSchema = "tetra.eco.resolution.v1"

type Pin struct {
	ID      string   `json:"id"`
	Version string   `json:"version"`
	Origin  string   `json:"origin"`
	SHA256  string   `json:"sha256"`
	Release *Release `json:"release,omitempty"`
	Commit  string   `json:"git_commit,omitempty"`
}

type Lock struct {
	Schema      string `json:"schema"`
	GraphSHA256 string `json:"graph_sha256"`
	Pins        []Pin  `json:"packages"`
}

func DecodeLock(raw []byte) (Lock, bool, error) {
	var header struct{ Schema string }
	if err := strictjson.DecodeExtensible(raw, &header, strictjson.DefaultLimits()); err != nil {
		return Lock{}, false, err
	}
	if header.Schema != LockSchema {
		return Lock{}, false, nil
	}
	var lock Lock
	if err := strictjson.NewDecoder(raw, strictjson.DefaultLimits()).Decode(&lock); err != nil {
		return Lock{}, true, err
	}
	if !strings.HasPrefix(lock.GraphSHA256, "sha256:") ||
		!validHash(strings.TrimPrefix(lock.GraphSHA256, "sha256:"), 32) {
		return Lock{}, true, fmt.Errorf("invalid capsule graph checksum")
	}
	last := ""
	for _, pin := range lock.Pins {
		if !ValidID(pin.ID) || !ValidVersion(pin.Version) || !validHash(pin.SHA256, 32) ||
			pin.ID <= last {
			return Lock{}, true, fmt.Errorf("invalid or unsorted locked package %q", pin.ID)
		}
		last = pin.ID
		if pin.Release == nil {
			if _, _, err := ParseGit(pin.Origin); err != nil || !validGitHash(pin.Commit) {
				return Lock{}, true, fmt.Errorf("invalid Git pin for %s", pin.ID)
			}
			continue
		}
		rel := pin.Release
		if pin.Commit != "" || rel.ID != pin.ID || rel.Version != pin.Version ||
			rel.SHA256 != pin.SHA256 {
			return Lock{}, true, fmt.Errorf("release does not match lock pin for %s", pin.ID)
		}
		if _, err := OpenRegistry(pin.Origin); err != nil {
			return Lock{}, true, err
		}
		if err := rel.Verify(); err != nil {
			return Lock{}, true, err
		}
	}
	return lock, true, nil
}

func (lock Lock) Bytes() ([]byte, error) {
	lock.Schema = LockSchema
	if lock.Pins == nil {
		lock.Pins = []Pin{}
	}
	sort.Slice(lock.Pins, func(i, j int) bool { return lock.Pins[i].ID < lock.Pins[j].ID })
	raw, err := json.MarshalIndent(lock, "", "  ")
	return append(raw, '\n'), err
}

// WriteFile writes a complete file or leaves the old file in place.
func WriteFile(path string, raw []byte, mode os.FileMode) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".tetra-write-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if err := f.Chmod(mode); err != nil {
		_ = f.Close()
		return err
	}
	_, writeErr := f.Write(raw)
	closeErr := f.Close()
	if writeErr != nil {
		return writeErr
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), path)
}
