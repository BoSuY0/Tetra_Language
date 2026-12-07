package ecopm

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRegistryRequiresPublisherAndVerifiesArchive(t *testing.T) {
	root := t.TempDir()
	pub, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	const id = "tetra://test/example"
	keys := map[string]string{id: base64.StdEncoding.EncodeToString(pub)}
	server := httptest.NewServer(NewHub(root, "test-token", keys))
	defer server.Close()
	registry, err := OpenRegistry(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	archive := []byte("signed archive")
	release, err := Sign(id, "2.0.0", archive, key)
	if err != nil {
		t.Fatal(err)
	}
	if err := registry.Publish(ctx, "wrong-token", release, archive); err == nil ||
		!strings.Contains(err.Error(), "HTTP 401") {
		t.Fatalf("wrong token was accepted: %v", err)
	}
	_, wrong, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	forged, err := Sign(id, release.Version, archive, wrong)
	if err != nil {
		t.Fatal(err)
	}
	if err := registry.Publish(ctx, "test-token", forged, archive); err == nil ||
		!strings.Contains(err.Error(), "HTTP 403") {
		t.Fatalf("unknown publisher was accepted: %v", err)
	}
	if err := registry.Publish(ctx, "test-token", release, archive); err != nil {
		t.Fatal(err)
	}
	if err := registry.Publish(ctx, "test-token", release, archive); err == nil ||
		!strings.Contains(err.Error(), "HTTP 409") {
		t.Fatalf("published version was replaced: %v", err)
	}
	path := filepath.Join(root, hex.EncodeToString([]byte(id)), release.Version, "package.tdx")
	if err := os.WriteFile(path, []byte("changed archive"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err = registry.Fetch(ctx, release)
	if err == nil || !strings.Contains(err.Error(), "checksum") {
		t.Fatalf("tampered archive was accepted: %v", err)
	}
	if _, err := OpenRegistry("http://registry.example"); err == nil {
		t.Fatal("accepted cleartext HTTP outside loopback")
	}
}
