package ecopm

import (
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"tetra_language/internal/strictjson"
)

// NewHub creates a filesystem-backed TetraHub handler. Publishers must be enrolled by
// the operator. The caller supplies TLS and a private directory with one server instance.
func NewHub(root, token string, keys map[string]string) http.Handler {
	h := &hub{root: root, token: token, keys: keys, uploads: make(chan struct{}, 2)}
	return http.HandlerFunc(h.serve)
}

type hub struct {
	root, token string
	keys        map[string]string
	mu          sync.RWMutex
	uploads     chan struct{}
}

func (h *hub) authorized(req *http.Request) bool {
	auth, found := strings.CutPrefix(req.Header.Get("Authorization"), "Bearer ")
	return found && h.token != "" && subtle.ConstantTimeCompare([]byte(auth), []byte(h.token)) == 1
}

func (h *hub) serve(w http.ResponseWriter, req *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if req.URL.Path == "/v1/login" && req.Method == http.MethodPost {
		if !h.authorized(req) {
			w.WriteHeader(http.StatusUnauthorized)
		} else {
			w.WriteHeader(http.StatusNoContent)
		}
		return
	}
	path, ok := strings.CutPrefix(req.URL.Path, "/v1/packages/")
	encoded, suffix, split := strings.Cut(path, "/")
	if !ok || !split || len(encoded) > 256 {
		http.NotFound(w, req)
		return
	}
	id, err := hex.DecodeString(encoded)
	if err != nil || !ValidID(string(id)) || encoded != strings.ToLower(encoded) {
		http.NotFound(w, req)
		return
	}
	dir := filepath.Join(h.root, encoded)
	switch {
	case suffix == "index" && req.Method == http.MethodGet:
		h.index(w, dir)
	case ValidVersion(suffix) && req.Method == http.MethodGet:
		h.archive(w, req, filepath.Join(dir, suffix, "package.tdx"))
	case ValidVersion(suffix) && req.Method == http.MethodPut:
		h.publish(w, req, dir, string(id), suffix)
	default:
		http.NotFound(w, req)
	}
}

func (h *hub) index(w http.ResponseWriter, dir string) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	releases := make([]Release, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() || !ValidVersion(entry.Name()) {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, entry.Name(), "release.json"))
		var rel Release
		if err != nil || strictjson.NewDecoder(raw, strictjson.DefaultLimits()).Decode(&rel) != nil {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		releases = append(releases, rel)
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(releases)
}

func (h *hub) archive(w http.ResponseWriter, req *http.Request, path string) {
	f, err := os.Open(path)
	if os.IsNotExist(err) {
		http.NotFound(w, req)
		return
	}
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	defer f.Close()
	w.Header().Set("Content-Type", "application/octet-stream")
	http.ServeContent(w, req, "package.tdx", time.Time{}, f)
}

func (h *hub) publish(w http.ResponseWriter, req *http.Request, dir, id, version string) {
	if !h.authorized(req) {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	fields := strings.Fields(req.Header.Get(releaseHeader))
	if len(fields) != 3 {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	rel := Release{ID: id, Version: version, SHA256: fields[0],
		PublicKey: fields[1], Signature: fields[2]}
	if key := h.keys[id]; key == "" || key != rel.PublicKey {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	if err := rel.Verify(); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	select {
	case h.uploads <- struct{}{}:
		defer func() { <-h.uploads }()
	default:
		w.WriteHeader(http.StatusTooManyRequests)
		return
	}
	raw, err := ReadBounded(req.Body, ArchiveLimit)
	if err != nil || Digest(raw) != rel.SHA256 {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	dest := filepath.Join(dir, version)
	if _, err := os.Lstat(dest); !os.IsNotExist(err) {
		w.WriteHeader(http.StatusConflict)
		return
	}
	if err := h.store(dir, dest, raw, rel); err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusCreated)
}

func (h *hub) store(dir, dest string, raw []byte, rel Release) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	stage, err := os.MkdirTemp(dir, ".upload-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	if err := os.WriteFile(filepath.Join(stage, "package.tdx"), raw, 0o600); err != nil {
		return err
	}
	metadata, err := json.Marshal(rel)
	if err != nil {
		return fmt.Errorf("encode release: %w", err)
	}
	if err := os.WriteFile(filepath.Join(stage, "release.json"), metadata, 0o600); err != nil {
		return err
	}
	return os.Rename(stage, dest)
}
