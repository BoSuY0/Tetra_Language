package runtimeobjecttrustgen

import (
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
)

func TestRuntimeObjectManifestV1GoListDecoderConsumesTopLevelStreamAndRejectsTail(t *testing.T) {
	raw := []byte(`{"Dir":"/repo/a","Module":{"Path":"tetra_language","Dir":"/repo","Main":true}}
{"Dir":"/repo/b","Module":{"Path":"tetra_language","Dir":"/repo","Main":true}}
`)
	packages, err := decodeGoListPackagesV1(raw)
	if err != nil {
		t.Fatalf("decode top-level stream: %v", err)
	}
	if len(packages) != 2 || packages[0].Dir != "/repo/a" || packages[1].Dir != "/repo/b" {
		t.Fatalf("decoded packages = %#v", packages)
	}
	if _, err := decodeGoListPackagesV1(append(raw, []byte(`{"Dir":`)...)); err == nil {
		t.Fatal("truncated trailing go-list value was accepted")
	}
}

func TestRuntimeObjectManifestV1GoDistributionUsesExactPinnedHostArchive(t *testing.T) {
	wantRaw, err := hex.DecodeString(
		"2b2cfc7148493da5e73981bffbf3353af381d5f93e789c82c79aff64962eb556",
	)
	if err != nil {
		t.Fatal(err)
	}
	want := [32]byte(wantRaw)

	got, err := pinnedGoDistributionArchiveDigestV1("go1.26.3-X:nodwarf5", "linux", "amd64")
	if err != nil {
		t.Fatalf("select exact pinned host archive: %v", err)
	}
	if got != want {
		t.Fatalf("pinned host archive digest = %x, want %x", got, want)
	}

	for _, mismatch := range []struct {
		version string
		goos    string
		goarch  string
	}{
		{version: "go1.26.3", goos: "linux", goarch: "amd64"},
		{version: "go1.26.4-X:nodwarf5", goos: "linux", goarch: "amd64"},
		{version: "go1.26.3-X:nodwarf5", goos: "linux", goarch: "arm64"},
		{version: "go1.26.3-X:nodwarf5", goos: "darwin", goarch: "amd64"},
	} {
		if _, err := pinnedGoDistributionArchiveDigestV1(mismatch.version, mismatch.goos, mismatch.goarch); err == nil {
			t.Fatalf("accepted unpinned Go distribution tuple %#v", mismatch)
		}
	}
}

func TestRuntimeObjectManifestV1LinkerClosureIncludesFinalOrchestrator(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "go.mod")); err != nil {
		t.Fatalf("repository root: %v", err)
	}
	records, err := linkerSourceRecordsV1(root)
	if err != nil {
		t.Fatalf("linker source records: %v", err)
	}
	want := map[string]bool{
		"compiler/internal/linker/runtime_trust_linux_v1.go": false,
		"compiler/internal/linker/linkcore/runtime_trust.go": false,
		"compiler/internal/format/elf/elf.go":                false,
	}
	for _, record := range records {
		if _, exists := want[record.Path]; exists {
			want[record.Path] = true
		}
	}
	for path, found := range want {
		if !found {
			t.Fatalf("linker source closure omitted %q", path)
		}
	}
}
