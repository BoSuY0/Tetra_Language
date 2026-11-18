package notice

import (
	"bytes"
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

// Failure is a durable late-failure intent for every listed subscriber.
type Failure struct {
	Schema       string    `json:"schema"`
	ID           string    `json:"id"`
	Image        string    `json:"image"`
	Test         string    `json:"test"`
	Evidence     string    `json:"evidence"`
	ChangedFiles []string  `json:"changed_files"`
	CreatedAt    time.Time `json:"created_at"`
	Subscribers  []string  `json:"subscribers"`
}

const failureSchema = "tetra.verify.notice-intent.v1"

// Enqueue persists the whole subscriber set before fan-out. The owner must
// write the failure to its ledger before calling this method.
func (s Store) Enqueue(f Failure) error {
	if !filepath.IsAbs(s.Root) {
		return errors.New("notice root must be absolute")
	}
	if f.ID == "" || f.Image == "" || f.Test == "" || f.Evidence == "" || f.CreatedAt.IsZero() ||
		len(f.Subscribers) == 0 || f.Schema != "" && f.Schema != failureSchema {
		return errors.New("failure intent is incomplete")
	}
	f.Schema = failureSchema
	f.Subscribers = append([]string(nil), f.Subscribers...)
	sort.Strings(f.Subscribers)
	for i, subscriber := range f.Subscribers {
		if subscriber == "" || i > 0 && subscriber == f.Subscribers[i-1] {
			return errors.New("failure intent has an empty or duplicate subscriber")
		}
	}
	raw, err := json.Marshal(f)
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	dir := filepath.Join(s.Root, ".outbox")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if err := syncDir(s.Root); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".intent-")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err = tmp.Write(raw); err == nil {
		err = tmp.Sync()
	}
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	path := filepath.Join(dir, name(f.ID)+".json")
	if err = os.Link(tmp.Name(), path); errors.Is(err, os.ErrExist) {
		old, readErr := os.ReadFile(path)
		if readErr != nil {
			return readErr
		}
		if !bytes.Equal(old, raw) {
			return fmt.Errorf("failure intent %q already has different content", f.ID)
		}
		return nil
	}
	if err != nil {
		return err
	}
	return syncDir(dir)
}

// Flush resumes all durable intents. After a crash, calling it again is safe.
func (s Store) Flush() error { return s.flush(nil) }

func (s Store) flush(afterPublish func()) error {
	if !filepath.IsAbs(s.Root) {
		return errors.New("notice root must be absolute")
	}
	dir := filepath.Join(s.Root, ".outbox")
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		if !entry.Type().IsRegular() {
			return fmt.Errorf("failure intent %q is not a regular file", entry.Name())
		}
		path := filepath.Join(dir, entry.Name())
		raw, err := os.ReadFile(path)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		var f Failure
		err = strictjson.DecodeExtensible(raw, &f, strictjson.UnlimitedLimits())
		if err != nil || f.Schema != failureSchema || f.ID == "" ||
			f.Image == "" || f.Test == "" || f.Evidence == "" || f.CreatedAt.IsZero() ||
			len(f.Subscribers) == 0 || entry.Name() != name(f.ID)+".json" {
			return fmt.Errorf("failure intent %q is incomplete", entry.Name())
		}
		for i, subscriber := range f.Subscribers {
			if subscriber == "" || i > 0 && subscriber <= f.Subscribers[i-1] {
				return fmt.Errorf("failure intent %q has invalid subscribers", entry.Name())
			}
			n := Notice{ID: f.ID, Subscriber: subscriber, Image: f.Image, Test: f.Test,
				Evidence: f.Evidence, ChangedFiles: f.ChangedFiles, CreatedAt: f.CreatedAt}
			if err := s.Publish(n); err != nil {
				return err
			}
			if afterPublish != nil {
				afterPublish()
			}
		}
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		if err := syncDir(dir); err != nil {
			return err
		}
	}
	return nil
}
