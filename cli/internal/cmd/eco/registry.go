package ecopm

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"tetra_language/internal/strictjson"
)

const ArchiveLimit = 64 << 20

const releaseHeader = "Tetra-Release"

var packageID = regexp.MustCompile(`^tetra://[A-Za-z0-9_-]+(?:/[A-Za-z0-9_-]+)*$`)

func ValidID(id string) bool {
	return len(id) <= 128 && packageID.MatchString(id)
}

type Release struct {
	ID        string `json:"id"`
	Version   string `json:"version"`
	SHA256    string `json:"sha256"`
	PublicKey string `json:"public_key"`
	Signature string `json:"signature"`
}

func Digest(raw []byte) string {
	return fmt.Sprintf("%x", sha256.Sum256(raw))
}

func (r Release) message() []byte {
	return []byte("TetraHub release v1\x00" + r.ID + "\x00" + r.Version + "\x00" + r.SHA256)
}

func Sign(id, version string, archive []byte, key ed25519.PrivateKey) (Release, error) {
	if len(key) != ed25519.PrivateKeySize {
		return Release{}, fmt.Errorf("invalid Ed25519 private key length")
	}
	release := Release{ID: id, Version: version, SHA256: Digest(archive)}
	release.PublicKey = base64.StdEncoding.EncodeToString(key.Public().(ed25519.PublicKey))
	release.Signature = base64.StdEncoding.EncodeToString(ed25519.Sign(key, release.message()))
	return release, release.Verify()
}

func (r Release) Verify() error {
	if !ValidID(r.ID) || !ValidVersion(r.Version) || !validHash(r.SHA256, 32) {
		return fmt.Errorf("invalid release identity, version, or checksum")
	}
	key, err := base64.StdEncoding.Strict().DecodeString(r.PublicKey)
	if err != nil || len(key) != ed25519.PublicKeySize {
		return fmt.Errorf("invalid Ed25519 publisher key for %s", r.ID)
	}
	sig, err := base64.StdEncoding.Strict().DecodeString(r.Signature)
	if err != nil || !ed25519.Verify(key, r.message(), sig) {
		return fmt.Errorf("invalid Ed25519 signature for %s %s", r.ID, r.Version)
	}
	return nil
}

func validHash(text string, size int) bool {
	raw, err := hex.DecodeString(text)
	return err == nil && len(raw) == size && text == strings.ToLower(text)
}

type Registry struct {
	Origin string
	client *http.Client
}

func OpenRegistry(origin string) (*Registry, error) {
	u, err := url.Parse(origin)
	if err != nil || u.Hostname() == "" || u.User != nil || u.ForceQuery || u.RawQuery != "" ||
		u.Fragment != "" || (u.Path != "" && u.Path != "/") {
		return nil, fmt.Errorf("set TETRA_REGISTRY to a registry origin, such as https://hub.example")
	}
	if u.Scheme != "https" && (u.Scheme != "http" || !IsLoopback(u.Hostname())) {
		return nil, fmt.Errorf("TetraHub requires HTTPS except on a loopback IP address")
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	if u.Scheme == "http" {
		transport.Proxy = nil
	}
	return &Registry{
		Origin: strings.TrimSuffix(u.String(), "/"),
		client: &http.Client{
			Transport: transport,
			Timeout:   30 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}, nil
}

func IsLoopback(host string) bool {
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func registryPath(id, suffix string) string {
	return "/v1/packages/" + hex.EncodeToString([]byte(id)) + "/" + url.PathEscape(suffix)
}

func (r *Registry) List(ctx context.Context, id string) ([]Release, error) {
	if !ValidID(id) {
		return nil, fmt.Errorf("invalid capsule ID %q", id)
	}
	raw, missing, err := r.request(ctx, http.MethodGet, registryPath(id, "index"), "", nil, nil)
	if err != nil || missing {
		return nil, err
	}
	var result []Release
	if err := strictjson.NewDecoder(raw, strictjson.DefaultLimits()).Decode(&result); err != nil {
		return nil, fmt.Errorf("invalid TetraHub index for %s: %w", id, err)
	}
	seen := map[string]bool{}
	for _, release := range result {
		if release.ID != id || seen[release.Version] {
			return nil, fmt.Errorf("invalid capsule identity or duplicate version in index for %s", id)
		}
		seen[release.Version] = true
		if err := release.Verify(); err != nil {
			return nil, err
		}
	}
	return result, nil
}

func (r *Registry) Fetch(ctx context.Context, release Release) ([]byte, error) {
	if err := release.Verify(); err != nil {
		return nil, err
	}
	path := registryPath(release.ID, release.Version)
	raw, missing, err := r.request(ctx, http.MethodGet, path, "", nil, nil)
	if err != nil {
		return nil, err
	}
	if missing || Digest(raw) != release.SHA256 {
		return nil, fmt.Errorf("missing archive or checksum mismatch for %s %s",
			release.ID, release.Version)
	}
	return raw, nil
}

func (r *Registry) Login(ctx context.Context, token string) error {
	if token == "" {
		return fmt.Errorf("set TETRA_REGISTRY_TOKEN to a registry token")
	}
	_, missing, err := r.request(ctx, http.MethodPost, "/v1/login", token, nil, nil)
	if missing {
		return fmt.Errorf("TetraHub login endpoint is missing")
	}
	return err
}

func (r *Registry) Publish(ctx context.Context, token string, rel Release, archive []byte) error {
	if err := rel.Verify(); err != nil {
		return err
	}
	if token == "" || len(archive) > ArchiveLimit || Digest(archive) != rel.SHA256 {
		return fmt.Errorf("publishing requires a token and a matching archive at most 64 MiB")
	}
	path := registryPath(rel.ID, rel.Version)
	_, missing, err := r.request(ctx, http.MethodPut, path, token, &rel, archive)
	if missing {
		return fmt.Errorf("TetraHub publish endpoint is missing")
	}
	return err
}

func (r *Registry) request(
	ctx context.Context, method, path, token string, rel *Release, body []byte,
) (raw []byte, missing bool, err error) {
	req, err := http.NewRequestWithContext(ctx, method, r.Origin+path, bytes.NewReader(body))
	if err != nil {
		return nil, false, err
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if rel != nil {
		req.Header.Set(releaseHeader, rel.SHA256+" "+rel.PublicKey+" "+rel.Signature)
		req.Header.Set("Content-Type", "application/octet-stream")
	}
	resp, err := r.client.Do(req)
	if err != nil {
		return nil, false, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil, true, nil
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, false, fmt.Errorf("TetraHub %s %s: HTTP %d", method, path, resp.StatusCode)
	}
	limit := int64(ArchiveLimit)
	if method != http.MethodGet || strings.HasSuffix(path, "/index") {
		limit = 1 << 20
	}
	raw, err = ReadBounded(resp.Body, limit)
	return raw, false, err
}

func ReadBounded(reader io.Reader, limit int64) ([]byte, error) {
	raw, err := io.ReadAll(io.LimitReader(reader, limit+1))
	if err == nil && int64(len(raw)) > limit {
		return nil, fmt.Errorf("input exceeds %d bytes", limit)
	}
	return raw, err
}
