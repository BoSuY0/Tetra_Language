package surfacetextabi

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/internal/contractpath"
)

func repositoryAuthorities(t *testing.T) ([]byte, []byte, []byte, []byte) {
	t.Helper()
	root := filepath.Clean(filepath.Join("..", "..", ".."))
	textDocument, err := os.ReadFile(
		filepath.Join(root, "docs", "architecture", "surface_text_editing_v1.md"),
	)
	if err != nil {
		t.Fatal(err)
	}
	webDocument, err := os.ReadFile(
		filepath.Join(root, "docs", "architecture", "surface_web_semantic_mirror_v1.md"),
	)
	if err != nil {
		t.Fatal(err)
	}
	successorDocument, err := os.ReadFile(
		filepath.Join(
			root,
			"docs",
			"architecture",
			"shared_runtime_digest_cascade_authority_successor_v1.md",
		),
	)
	if err != nil {
		t.Fatal(err)
	}
	privacySuccessorDocument, err := os.ReadFile(
		filepath.Join(
			root,
			"docs",
			"architecture",
			"surface_text_privacy_descriptor_successor_v1.md",
		),
	)
	if err != nil {
		t.Fatal(err)
	}
	return contractpath.Legacy("surface_text_editing_v1.md", textDocument),
		contractpath.Legacy("surface_web_semantic_mirror_v1.md", webDocument),
		successorDocument, privacySuccessorDocument
}

func TestGenerateContractsReproducesFrozenAuthority(t *testing.T) {
	textDocument, webDocument, successorDocument, privacyDocument := repositoryAuthorities(t)
	first, err := GenerateContracts(
		textDocument, webDocument, successorDocument, privacyDocument,
	)
	if err != nil {
		t.Fatal(err)
	}
	second, err := GenerateContracts(
		textDocument, webDocument, successorDocument, privacyDocument,
	)
	if err != nil {
		t.Fatal(err)
	}
	for name, pair := range map[string][2][]byte{
		"physical": {first.PhysicalABI, second.PhysicalABI},
		"web":      {first.WebABI, second.WebABI},
		"a11":      {first.A11Profile, second.A11Profile},
		"runtime":  {first.RuntimeGo, second.RuntimeGo},
	} {
		if !bytes.Equal(pair[0], pair[1]) {
			t.Fatalf("%s output is not reproducible", name)
		}
	}
	if len(first.TextPreimage) != TextPreimageBytes ||
		shaHex(first.TextPreimage) != TextPreimageSHA256 {
		t.Fatal("text preimage identity mismatch")
	}
	if len(first.WebPreimage) != WebPreimageBytes ||
		shaHex(first.WebPreimage) != WebPreimageSHA256 {
		t.Fatal("web preimage identity mismatch")
	}
	if !bytes.Contains(
		first.RuntimeGo,
		[]byte("const SurfacePrivacyContextSymbolV1 = \"__tetra_surface_text_privacy_context_v1\""),
	) {
		t.Fatal("runtime ABI lacks the privacy context loader symbol")
	}
	for name, raw := range map[string][]byte{
		"physical": first.PhysicalABI,
		"web":      first.WebABI,
		"a11":      first.A11Profile,
	} {
		var value any
		if err := json.Unmarshal(raw, &value); err != nil {
			t.Fatalf("%s JSON: %v", name, err)
		}
		canonical, err := CanonicalJSON(value)
		if err != nil || !bytes.Equal(raw, canonical) {
			t.Fatalf("%s JSON is not canonical: %v", name, err)
		}
	}
}

func TestSharedDigestSuccessorProjectsActiveTextProfile(t *testing.T) {
	const (
		predecessor = "32eb15790579ccdf007deaabe7dd14327d79d5280650ea753a19ea3c7f40f09c"
		active      = "e8f4b5e4a01b474e1cd6a7c264a3dd5bc0bd7af54e0ccf25ea5e4851b29fbda0"
	)
	if TextPreimageSHA256 != active {
		t.Fatalf("text profile digest = %s, want V63 %s", TextPreimageSHA256, active)
	}
	textDocument, webDocument, successorDocument, privacyDocument := repositoryAuthorities(t)
	contracts, err := GenerateContracts(
		textDocument, webDocument, successorDocument, privacyDocument,
	)
	if err != nil {
		t.Fatal(err)
	}
	if got := shaHex(contracts.TextPreimage); got != active {
		t.Fatalf("projected text preimage digest = %s, want %s", got, active)
	}
	if _, err := ProjectTextPreimage(contracts.TextPreimage); err == nil {
		t.Fatal("already projected text authority was accepted as a source preimage")
	}
	for name, output := range map[string][]byte{
		"physical ABI": contracts.PhysicalABI,
		"Web ABI":      contracts.WebABI,
		"A11 profile":  contracts.A11Profile,
		"runtime ABI":  contracts.RuntimeGo,
	} {
		if bytes.Contains(output, []byte(predecessor)) {
			t.Fatalf("%s retained predecessor text profile digest", name)
		}
		if !bytes.Contains(output, []byte(active)) {
			t.Fatalf("%s lacks active text profile digest", name)
		}
	}
}

func TestGenerateContractsRejectsAuthorityHashAndFenceMutations(t *testing.T) {
	textDocument, webDocument, successorDocument, privacyDocument := repositoryAuthorities(t)
	mutatedHash := append([]byte(nil), textDocument...)
	mutatedHash[128] ^= 1
	duplicateFence := append([]byte(nil), textDocument...)
	opening := []byte("```text\n" + TextSelector + "\n")
	duplicateFence = append(duplicateFence, opening...)
	carriageReturn := bytes.Replace(textDocument, []byte("\n"), []byte("\r\n"), 1)
	webMutation := append([]byte(nil), webDocument...)
	webMutation[len(webMutation)-2] ^= 1
	successorMutation := append([]byte(nil), successorDocument...)
	successorMutation[len(successorMutation)-2] ^= 1
	privacyMutation := append([]byte(nil), privacyDocument...)
	privacyMutation[len(privacyMutation)-2] ^= 1
	for name, documents := range map[string][4][]byte{
		"text hash":       {mutatedHash, webDocument, successorDocument, privacyDocument},
		"duplicate fence": {duplicateFence, webDocument, successorDocument, privacyDocument},
		"CR":              {carriageReturn, webDocument, successorDocument, privacyDocument},
		"web hash":        {textDocument, webMutation, successorDocument, privacyDocument},
		"successor hash":  {textDocument, webDocument, successorMutation, privacyDocument},
		"privacy hash":    {textDocument, webDocument, successorDocument, privacyMutation},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := GenerateContracts(
				documents[0], documents[1], documents[2], documents[3],
			); err == nil {
				t.Fatal("mutated authority accepted")
			}
		})
	}
}

func TestExtractCanonicalPreimageRejectsAmbiguity(t *testing.T) {
	document := []byte("prefix\n```text\nselector\nvalue|1\n```\n<!-- TETRA-AUTHORITY-DIGEST-V1\n")
	preimage, err := ExtractCanonicalPreimage(document, "selector")
	if err != nil || string(preimage) != "selector\nvalue|1\n" {
		t.Fatalf("unexpected extraction: %q %v", preimage, err)
	}
	for name, candidate := range map[string][]byte{
		"duplicate":   append(append([]byte(nil), document...), document...),
		"no final LF": bytes.Replace(document, []byte("value|1\n```"), []byte("value|1```"), 1),
		"BOM":         append([]byte{0xef, 0xbb, 0xbf}, document...),
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := ExtractCanonicalPreimage(candidate, "selector"); err == nil {
				t.Fatal("ambiguous preimage accepted")
			}
		})
	}
}

func TestUnicodeConformanceAuthorityClosure(t *testing.T) {
	textDocument, _, successorDocument, _ := repositoryAuthorities(t)
	preimage, err := VerifyTextAuthority(textDocument, successorDocument)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := ParseRows(preimage)
	if err != nil {
		t.Fatal(err)
	}
	var manifest []string
	for _, row := range rows {
		if row.Kind == "unicode_file" {
			if len(row.Fields) != 3 || len(row.Fields[2]) != 64 {
				t.Fatalf("malformed Unicode source row: %s", row.Raw)
			}
			manifest = append(manifest, strings.Join(row.Fields, "|")+"\n")
		}
	}
	if len(manifest) != 18 {
		t.Fatalf("got %d Unicode rows", len(manifest))
	}
	sorted := append([]string(nil), manifest...)
	sortStrings(sorted)
	raw := []byte(strings.Join(sorted, ""))
	if len(raw) != 1704 ||
		shaHex(raw) != "32fbfc76a7d2b564e4da2612d5d4e4b3c7051a662d2389bb13130c36e71247e4" {
		t.Fatal("Unicode manifest does not reproduce")
	}
}

func TestFontProfileAuthorityClosure(t *testing.T) {
	textDocument, _, successorDocument, _ := repositoryAuthorities(t)
	preimage, err := VerifyTextAuthority(textDocument, successorDocument)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := ParseRows(preimage)
	if err != nil {
		t.Fatal(err)
	}
	if err := verifySubprofile(rows, "font_profile", FontProfileRows, FontProfileBytes, FontProfileSHA256); err != nil {
		t.Fatal(err)
	}
	records, err := parseRecords(rows)
	if err != nil {
		t.Fatal(err)
	}
	if records["TextChunkV1"].Bytes != 4224 || records["TextPublishedGenerationV1"].Bytes != 384 {
		t.Fatal("record closure drift")
	}
}

func TestRuntimeSourceContainsNoExternalTextEngineOrSystemFontAccess(t *testing.T) {
	textDocument, webDocument, successorDocument, privacyDocument := repositoryAuthorities(t)
	contracts, err := GenerateContracts(
		textDocument, webDocument, successorDocument, privacyDocument,
	)
	if err != nil {
		t.Fatal(err)
	}
	lower := strings.ToLower(string(contracts.RuntimeGo))
	for _, forbidden := range []string{"harfbuzz", "freetype", "pango", "icu", "/usr/share/fonts", "dlopen", "cgo"} {
		if strings.Contains(lower, forbidden) {
			t.Fatalf("runtime ABI source contains forbidden dependency %q", forbidden)
		}
	}
}

func shaHex(data []byte) string {
	digest := sha256.Sum256(data)
	return hex.EncodeToString(digest[:])
}

func sortStrings(values []string) {
	for i := 1; i < len(values); i++ {
		for j := i; j > 0 && values[j] < values[j-1]; j-- {
			values[j], values[j-1] = values[j-1], values[j]
		}
	}
}
