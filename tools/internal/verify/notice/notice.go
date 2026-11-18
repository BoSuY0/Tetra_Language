// Package notice stores late-failure notices until a subscriber acknowledges them.
package notice

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"tetra_language/internal/strictjson"
)

const schema = "tetra.verify.notice.v1"

// Notice describes a failure on an image. ChangedFiles gives context, not cause.
type Notice struct {
	Schema       string    `json:"schema"`
	ID           string    `json:"id"`
	Subscriber   string    `json:"subscriber"`
	Image        string    `json:"image"`
	Test         string    `json:"test"`
	Evidence     string    `json:"evidence"`
	ChangedFiles []string  `json:"changed_files"`
	CreatedAt    time.Time `json:"created_at"`
}

// Store uses a directory under the verify cache. IDs and subscribers are hashed
// for file names, so neither can escape that directory.
type Store struct{ Root string }

// Publish persists one notice per subscriber. Retrying the same notice is safe;
// a different notice with the same ID and subscriber is rejected.
func (s Store) Publish(n Notice) error {
	if !filepath.IsAbs(s.Root) {
		return errors.New("notice root must be absolute")
	}
	if err := validate(n); err != nil {
		return err
	}
	n.Schema = schema
	data, err := json.Marshal(n)
	if err != nil {
		return err
	}
	data = append(data, '\n')
	dir := s.subscriberDir(n.Subscriber)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if err := syncDir(s.Root); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".notice-")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err = tmp.Write(data); err == nil {
		err = tmp.Sync()
	}
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	path := filepath.Join(dir, name(n.ID)+".json")
	if err = os.Link(tmpName, path); errors.Is(err, os.ErrExist) {
		old, readErr := os.ReadFile(path)
		if readErr != nil {
			return readErr
		}
		if !bytes.Equal(old, data) {
			return fmt.Errorf("notice %q already exists with different content", n.ID)
		}
		return nil
	}
	if err != nil {
		return err
	}
	return syncDir(dir)
}

// Pending returns every complete notice in a stable order. Corrupt records
// return an error rather than being silently dropped.
func (s Store) Pending(subscriber string) ([]Notice, error) {
	if !filepath.IsAbs(s.Root) {
		return nil, errors.New("notice root must be absolute")
	}
	if subscriber == "" {
		return nil, errors.New("notice subscriber is empty")
	}
	dir := s.subscriberDir(subscriber)
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var notices []Notice
	for _, entry := range entries {
		if !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		if !entry.Type().IsRegular() {
			return nil, fmt.Errorf("notice %q is not a regular file", entry.Name())
		}
		data, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			return nil, err
		}
		var n Notice
		if err := strictjson.DecodeExtensible(data, &n, strictjson.UnlimitedLimits()); err != nil {
			return nil, fmt.Errorf("notice %q: %w", entry.Name(), err)
		}
		if err := validate(n); err != nil || n.Schema != schema || n.Subscriber != subscriber ||
			entry.Name() != name(n.ID)+".json" {
			return nil, fmt.Errorf("notice %q has invalid identity or content", entry.Name())
		}
		notices = append(notices, n)
	}
	sort.Slice(notices, func(i, j int) bool {
		if notices[i].CreatedAt.Equal(notices[j].CreatedAt) {
			return notices[i].ID < notices[j].ID
		}
		return notices[i].CreatedAt.Before(notices[j].CreatedAt)
	})
	return notices, nil
}

// Acknowledge removes one delivered notice. An already absent notice is safe
// to acknowledge again.
func (s Store) Acknowledge(subscriber, id string) error {
	if !filepath.IsAbs(s.Root) {
		return errors.New("notice root must be absolute")
	}
	if subscriber == "" || id == "" {
		return errors.New("notice subscriber and ID must be nonempty")
	}
	dir := s.subscriberDir(subscriber)
	err := os.Remove(filepath.Join(dir, name(id)+".json"))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	return syncDir(dir)
}

// Replay acknowledges only after deliver succeeds. A crash can cause a
// duplicate delivery, but cannot acknowledge an undelivered notice.
func (s Store) Replay(subscriber string, deliver func(Notice) error) error {
	if deliver == nil {
		return errors.New("notice delivery function is nil")
	}
	if err := s.Flush(); err != nil {
		return err
	}
	notices, err := s.Pending(subscriber)
	if err != nil {
		return err
	}
	for _, n := range notices {
		if err := deliver(n); err != nil {
			return err
		}
		if err := s.Acknowledge(subscriber, n.ID); err != nil {
			return err
		}
	}
	return nil
}

func validate(n Notice) error {
	if n.ID == "" || n.Subscriber == "" || n.Image == "" || n.Test == "" ||
		n.Evidence == "" || n.CreatedAt.IsZero() {
		return errors.New("notice ID, subscriber, image, test, evidence and time are required")
	}
	if n.Schema != "" && n.Schema != schema {
		return errors.New("unknown notice schema")
	}
	return nil
}

func (s Store) subscriberDir(subscriber string) string {
	return filepath.Join(s.Root, name(subscriber))
}

func name(value string) string {
	digest := sha256.Sum256([]byte(value))
	return hex.EncodeToString(digest[:])
}

func syncDir(path string) error {
	dir, err := os.Open(path)
	if err != nil {
		return err
	}
	defer dir.Close()
	return dir.Sync()
}
