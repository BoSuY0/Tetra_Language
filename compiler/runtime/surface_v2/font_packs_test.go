package surfacev2runtime

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type fontPackManifest struct {
	Schema  string `json:"schema"`
	License struct {
		SPDX   string `json:"spdx"`
		Path   string `json:"path"`
		SHA256 string `json:"sha256"`
	} `json:"license"`
	SubsetTool struct {
		Name            string `json:"name"`
		Version         string `json:"version"`
		WheelSHA256     string `json:"wheel_sha256"`
		SourceDateEpoch int    `json:"source_date_epoch"`
	} `json:"subset_tool"`
	Packs []struct {
		ID            string `json:"id"`
		Required      bool   `json:"required"`
		Lazy          bool   `json:"lazy"`
		Path          string `json:"path"`
		SHA256        string `json:"sha256"`
		Bytes         int    `json:"bytes"`
		Source        string `json:"source"`
		SourceSHA256  string `json:"source_sha256"`
		UnicodeRanges string `json:"unicode_ranges"`
		SubsetCommand string `json:"subset_command"`
	} `json:"packs"`
}

func TestSurfaceV2FontPacksArePinnedSubsettedAndHashBound(t *testing.T) {
	root := filepath.Join("..", "..", "..")
	raw, err := os.ReadFile(filepath.Join(root, "assets", "surface", "fonts", "manifest.json"))
	if err != nil {
		t.Fatalf("read Surface v2 font manifest: %v", err)
	}
	var manifest fontPackManifest
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&manifest); err != nil {
		t.Fatalf("decode Surface v2 font manifest: %v", err)
	}
	if manifest.Schema != "tetra.surface.font-packs.v1" || manifest.License.SPDX != "OFL-1.1-no-RFN" ||
		manifest.SubsetTool.Name != "fonttools" || manifest.SubsetTool.Version != "4.59.1" ||
		manifest.SubsetTool.WheelSHA256 != "57a3708ca6bfccb790f585fa6d8f29432ec329618a09ff94c16bcb3c55994643" ||
		manifest.SubsetTool.SourceDateEpoch != 0 {
		t.Fatalf("Surface v2 font provenance = %#v", manifest)
	}
	assertSurfaceV2ManifestFile(t, root, manifest.License.Path, manifest.License.SHA256, 0)
	if len(manifest.Packs) != 3 {
		t.Fatalf("Surface v2 font pack count = %d, want 3", len(manifest.Packs))
	}
	base, arabic, emoji := manifest.Packs[0], manifest.Packs[1], manifest.Packs[2]
	if base.ID != "common-latin-cyrillic" || !base.Required || base.Lazy ||
		arabic.ID != "arabic" || arabic.Required || !arabic.Lazy ||
		emoji.ID != "emoji-ui" || emoji.Required || !emoji.Lazy || emoji.SubsetCommand == "" {
		t.Fatalf("Surface v2 font pack policy = base %#v arabic %#v emoji %#v", base, arabic, emoji)
	}
	for _, pack := range manifest.Packs {
		if pack.Source == "" || len(pack.SourceSHA256) != 64 || pack.UnicodeRanges == "" {
			t.Fatalf("Surface v2 font pack provenance is incomplete: %#v", pack)
		}
		assertSurfaceV2ManifestFile(t, root, pack.Path, pack.SHA256, pack.Bytes)
	}
	if base.Bytes >= 621572 || arabic.Bytes >= 234892 || emoji.Bytes >= 1000000 {
		t.Fatalf("Surface v2 font packs were not subsetted: base=%d arabic=%d emoji=%d", base.Bytes, arabic.Bytes, emoji.Bytes)
	}
	for _, requiredRange := range []string{"U+200D", "U+FE0E-FE0F", "U+1F000-1FAFF", "U+E0020-E007F"} {
		if !strings.Contains(emoji.UnicodeRanges, requiredRange) {
			t.Fatalf("Surface v2 emoji pack omitted %s: %s", requiredRange, emoji.UnicodeRanges)
		}
	}
}

func assertSurfaceV2ManifestFile(t *testing.T, root, path, wantSHA string, wantBytes int) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(path)))
	if err != nil {
		t.Fatalf("read pinned Surface v2 asset %s: %v", path, err)
	}
	if wantBytes > 0 && len(raw) != wantBytes {
		t.Fatalf("pinned Surface v2 asset %s bytes = %d, want %d", path, len(raw), wantBytes)
	}
	digest := sha256.Sum256(raw)
	if got := hex.EncodeToString(digest[:]); got != wantSHA {
		t.Fatalf("pinned Surface v2 asset %s SHA-256 = %s, want %s", path, got, wantSHA)
	}
}
