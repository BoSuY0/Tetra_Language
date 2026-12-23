package release_v10

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"runtime/debug"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"

	"tetra_language/tools/internal/releasefixture"
)

const (
	ilbSchemaName = "tetra.v1.authority-line-length-bindings.v1"
	ilbSchemaPath = "docs/contracts/release/" +
		"v1-authority-line-length-bindings.v1.schema.json"
	ilbSchemaSHA256 = "d87afadcc47ab8d57ee2f61c4bf52159" +
		"bb5e1f317a97ed1d05aa3de84deea9e7"
	ilbRegistryPath = "docs/contracts/release/" +
		"v1-authority-block-registry.v1.json"
	ilbMaxInstanceBytes   = 4_194_304
	ilbMaxDocumentBytes   = 8_388_608
	ilbMaxBindings        = 2_048
	ilbMaxDocuments       = 64
	ilbMaxRegistryEntries = 256
	ilbMaxAggregateBytes  = 67_108_864
	ilbMaxIJSONInteger    = uint64(9_007_199_254_740_991)
	ilbSchemaBytes        = 12_680
	ilbRangeCount         = 682
	ilbScalarCount        = 143_414
	ilbRangeBytes         = 5_456
	ilbFramedBytes        = 5_514
	ilbMaxNonstarters     = 30
)

var ilbReadBuildInfo = debug.ReadBuildInfo

type ilbNormalizationRange struct {
	start rune
	end   rune
}

type ilbNormalizationProfile struct {
	ranges []ilbNormalizationRange
}

type ilbResourceLimits struct {
	maxDocuments      int
	maxBindings       int
	maxAggregateBytes int
}

var ilbDefaultResourceLimits = ilbResourceLimits{
	maxDocuments: ilbMaxDocuments, maxBindings: ilbMaxBindings,
	maxAggregateBytes: ilbMaxAggregateBytes,
}

type ilbInstance struct {
	Schema                   string         `json:"schema"`
	ContractVersion          int            `json:"contract_version"`
	RegistryGeneration       int            `json:"registry_generation"`
	AuthorityRegistryBinding ilbFileBinding `json:"authority_registry_binding"`
	SchemaBinding            ilbFileBinding `json:"schema_binding"`
	MaxVisibleCodePoints     int            `json:"max_visible_code_points"`
	DocumentCount            int            `json:"document_count"`
	BindingCount             int            `json:"binding_count"`
	Documents                []ilbDocument  `json:"documents"`
	Bindings                 []ilbBinding   `json:"bindings"`
}

type ilbFileBinding struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
}

type ilbDocument struct {
	Path           string `json:"path"`
	DocumentSHA256 string `json:"document_sha256"`
	DocumentBytes  int    `json:"document_bytes"`
	LineCount      int    `json:"line_count"`
	BindingCount   int    `json:"binding_count"`
}

type ilbBinding struct {
	Path                   string   `json:"path"`
	DocumentSHA256         string   `json:"document_sha256"`
	AuthorityEntryIDSHA256 string   `json:"authority_entry_id_sha256"`
	SelectorLines          []string `json:"selector_lines"`
	LineNumber             int      `json:"line_number"`
	VisibleCodePoints      int      `json:"visible_code_points"`
	LineSHA256LF           string   `json:"line_sha256_lf"`
	ContentRole            string   `json:"content_role"`
}

type ilbRegistryEntry struct {
	AuthorityClass string         `json:"authority_class"`
	EntryIDSHA256  string         `json:"entry_id_sha256"`
	FenceInfo      string         `json:"fence_info"`
	Lifecycle      string         `json:"lifecycle"`
	Path           string         `json:"path"`
	SelectorLines  []string       `json:"selector_lines"`
	Verification   map[string]any `json:"verification"`
}

type ilbFixture struct {
	root        string
	document    string
	instanceRaw []byte
	registryRaw []byte
	schemaRaw   []byte
}

func TestAuthorityLineLengthBindingIndependentRawReplay(t *testing.T) {
	fixture := newILBFixture(t)
	if err := ilbReplay(
		fixture.root, fixture.instanceRaw, fixture.registryRaw, fixture.schemaRaw,
	); err != nil {
		t.Fatalf("positive independent replay: %v", err)
	}
}

func TestAuthorityLineLengthBindingIndependentRejectsSchemaSubstitution(
	t *testing.T,
) {
	fixture := newILBFixture(t)
	substitutedSchema := []byte("{}")
	value := ilbMustObject(t, fixture.instanceRaw)
	binding := value["schema_binding"].(map[string]any)
	binding["sha256"] = ilbSHA(substitutedSchema)
	instance := ilbMustCanonical(t, value)

	if err := ilbReplay(
		fixture.root,
		instance,
		fixture.registryRaw,
		substitutedSchema,
	); err == nil {
		t.Fatal("consistent line-binding schema substitution escaped independent replay")
	}
}

func TestAuthorityLineLengthBindingIndependentRejectsDuplicateSelectors(
	t *testing.T,
) {
	fixture := newILBFixture(t)
	value := ilbMustObject(t, fixture.registryRaw)
	entry := value["entries"].([]any)[0].(map[string]any)
	selector := entry["selector_lines"].([]any)[0].(string)
	entry["selector_lines"] = []any{selector, selector}
	entry["entry_id_sha256"] = ilbEntryID(
		entry["path"].(string),
		[]string{selector, selector},
	)

	if _, err := ilbRegistryEntries(ilbMustCanonical(t, value)); err == nil {
		t.Fatal("duplicate selector lines escaped independent registry replay")
	}
}

func TestAuthorityLineLengthBindingIndependentRejectsNFDDocument(t *testing.T) {
	selector := "schema=tetra.test.authority.v1"
	entry := ilbRegistryEntry{
		AuthorityClass: "CANONICAL_PREIMAGE",
		EntryIDSHA256:  ilbEntryID("docs/nfd.md", []string{selector}),
		FenceInfo:      "text",
		Lifecycle:      "LIVE_REQUIRED",
		Path:           "docs/nfd.md",
		SelectorLines:  []string{selector},
	}
	raw := []byte("# Cafe\u0301\n\n```text\n" + selector + "\nshort\n```\n")
	if _, _, err := ilbScanDocument(entry.Path, raw, []ilbRegistryEntry{entry}); err == nil {
		t.Fatal("NFD source document escaped independent raw replay")
	}
}

func TestAuthorityLineLengthBindingIndependentRestrictedNPSS(t *testing.T) {
	profile := ilbLoadNormalizationProfile(t)
	if len(profile.ranges) != ilbRangeCount {
		t.Fatalf("range count = %d", len(profile.ranges))
	}
	cases := map[string]string{
		"post-13":       "x\U000105d2\u0307\n",
		"nonstarter-31": "2" + strings.Repeat("\u0308", 31) + "\n",
		"nfd":           "e\u0301\n",
		"bidi":          "x\u202ey\n",
		"private":       "x\ue000y\n",
		"control":       "x\ty\n",
	}
	for name, text := range cases {
		t.Run(name, func(t *testing.T) {
			if err := profile.validateDocument([]byte(text)); err == nil {
				t.Fatal("restricted-NPSS mutation escaped independent replay")
			}
		})
	}
	accepted := "2" + strings.Repeat("\u0308", 30) + "\n"
	if err := profile.validateDocument([]byte(accepted)); err != nil {
		t.Fatalf("exactly 30 nonstarters rejected: %v", err)
	}
	witness := "\U000105d2\u0307"
	switch norm.Version {
	case "13.0.0", "15.0.0":
		if norm.NFC.String(witness) != witness {
			t.Fatal("pre-UCD16 ambient witness unexpectedly composes")
		}
	default:
		t.Fatalf("unlocked normalization table version: %s", norm.Version)
	}
}

func TestAuthorityLineLengthBindingIndependentSourceLockClosure(t *testing.T) {
	fixture := newILBFixture(t)
	if err := ilbValidateSourceLockBytes(fixture.root); err != nil {
		t.Fatalf("exact source-lock bytes rejected: %v", err)
	}
	if err := os.WriteFile(
		filepath.Join(fixture.root, "tools/go.mod"),
		[]byte("module substituted\n"),
		0o644,
	); err != nil {
		t.Fatal(err)
	}
	if err := ilbValidateSourceLockBytes(fixture.root); err == nil {
		t.Fatal("mutated source-lock bytes escaped independent replay")
	}

	original := ilbReadBuildInfo
	t.Cleanup(func() { ilbReadBuildInfo = original })
	module := &debug.Module{
		Path: "golang.org/x/text", Version: "v0.40.0",
		Sum:     "h1:Ub2Z6/xjgF1WrYQz2nuITOEegKFtiIy+rieRJ5lHZKs=",
		Replace: &debug.Module{Path: "./local-x-text", Version: "(devel)"},
	}
	ilbReadBuildInfo = func() (*debug.BuildInfo, bool) {
		return &debug.BuildInfo{Deps: []*debug.Module{module}}, true
	}
	if err := ilbValidateBuildInfo(); err == nil {
		t.Fatal("local x/text replacement escaped independent build replay")
	}
}

func TestAuthorityLineLengthBindingIndependentNormalizationMutationMatrix(
	t *testing.T,
) {
	raw, err := fs.ReadFile(releasefixture.Archive(t, "authority"), ilbSchemaPath)
	if err != nil {
		t.Fatal(err)
	}
	value, err := ilbDecodeJCSValue(raw, 262_144)
	if err != nil {
		t.Fatal(err)
	}
	profile := value.(map[string]any)["x-tetra-normalization-profile"].(map[string]any)
	for _, field := range []string{
		"excluded_scalar_count", "range_sha256", "ranges_u32be_base64",
	} {
		candidate := make(map[string]any, len(profile))
		for key, item := range profile {
			candidate[key] = item
		}
		candidate[field] = "0"
		if _, err := ilbParseNormalizationProfile(candidate); err == nil {
			t.Fatalf("normalization mutation accepted: %s", field)
		}
	}
	candidate := make(map[string]any, len(profile)-1)
	for key, item := range profile {
		if key != "source_files" {
			candidate[key] = item
		}
	}
	if _, err := ilbParseNormalizationProfile(candidate); err == nil {
		t.Fatal("normalization field omission was accepted")
	}
	encoded, err := json.Marshal(profile)
	if err != nil {
		t.Fatal(err)
	}
	var sourceLock map[string]any
	decoder := json.NewDecoder(bytes.NewReader(encoded))
	decoder.UseNumber()
	if err := decoder.Decode(&sourceLock); err != nil {
		t.Fatal(err)
	}
	sourceLock["go_normalizer"].(map[string]any)["vcs_commit"] = "0"
	if _, err := ilbParseNormalizationProfile(sourceLock); err == nil {
		t.Fatal("normalization nested source-lock mutation was accepted")
	}
}

func TestAuthorityLineLengthBindingOfficialUCD13NormalizationCorpus(
	t *testing.T,
) {
	source := os.Getenv("TETRA_UCD13_NORMALIZATION_TEST")
	if source == "" {
		t.Skip("one-off official-corpus evidence requires an explicit path")
	}
	capture, err := ilbCaptureExternalEvidence(source, 3_000_000, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := ilbValidateExternalEvidenceReceipt(
		capture, source, 2_571_216,
		"d60ee55dd9169444652e48d337109cc814ecc59a9d3122eedddf7de388f2e01d",
	); err != nil {
		t.Fatal(err)
	}
	raw := capture.raw
	cases := 0
	part := ""
	partCounts := map[string]int{}
	for lineNumber, rawLine := range bytes.Split(raw, []byte("\n")) {
		line := strings.TrimSpace(strings.SplitN(string(rawLine), "#", 2)[0])
		if strings.HasPrefix(line, "@Part") {
			part = line
			partCounts[part] = 0
			continue
		}
		if line == "" {
			continue
		}
		fields := strings.Split(line, ";")
		if len(fields) < 5 {
			t.Fatalf("normalization row %d is malformed", lineNumber+1)
		}
		columns := make([]string, 5)
		for index := range columns {
			columns[index] = ilbNormalizationColumn(t, fields[index], lineNumber+1)
		}
		c1, c2, c3, c4, c5 := columns[0], columns[1], columns[2], columns[3], columns[4]
		if norm.NFC.String(c1) != c2 || norm.NFC.String(c2) != c2 ||
			norm.NFC.String(c3) != c2 || norm.NFC.String(c4) != c4 ||
			norm.NFC.String(c5) != c4 || norm.NFD.String(c1) != c3 ||
			norm.NFD.String(c2) != c3 || norm.NFD.String(c3) != c3 ||
			norm.NFD.String(c4) != c5 || norm.NFD.String(c5) != c5 {
			t.Fatalf("NFC/NFD conformance differs at row %d", lineNumber+1)
		}
		for _, column := range columns {
			if norm.NFKC.String(column) != c4 || norm.NFKD.String(column) != c5 {
				t.Fatalf("NFKC/NFKD conformance differs at row %d", lineNumber+1)
			}
		}
		cases++
		partCounts[part]++
	}
	if cases != 18_853 {
		t.Fatalf("normalization case count = %d", cases)
	}
	wantParts := map[string]int{
		"@Part0": 25, "@Part1": 16_908, "@Part2": 1_744, "@Part3": 176,
	}
	if !reflect.DeepEqual(partCounts, wantParts) {
		t.Fatalf("normalization part counts = %#v", partCounts)
	}
}

type ilbExternalEvidenceCapture struct {
	resolvedPath string
	raw          []byte
	sha256       string
}

func ilbCaptureExternalEvidence(
	path string,
	maximum int,
	observer func() error,
) (ilbExternalEvidenceCapture, error) {
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return ilbExternalEvidenceCapture{}, err
	}
	resolved, err = filepath.Abs(resolved)
	if err != nil {
		return ilbExternalEvidenceCapture{}, err
	}
	raw, err := ilbReadRegularObserved(
		filepath.Dir(resolved), filepath.Base(resolved), maximum, observer,
	)
	if err != nil {
		return ilbExternalEvidenceCapture{}, err
	}
	return ilbExternalEvidenceCapture{
		resolvedPath: resolved, raw: raw, sha256: ilbSHA(raw),
	}, nil
}

func ilbValidateExternalEvidenceReceipt(
	capture ilbExternalEvidenceCapture,
	recordedPath string,
	expectedBytes int,
	expectedSHA256 string,
) error {
	resolved, err := filepath.EvalSymlinks(recordedPath)
	if err != nil {
		return err
	}
	resolved, err = filepath.Abs(resolved)
	if err != nil {
		return err
	}
	if resolved != capture.resolvedPath {
		return errors.New("external evidence receipt path differs from opened path")
	}
	if len(capture.raw) != expectedBytes || capture.sha256 != expectedSHA256 {
		return errors.New("external evidence receipt artifact identity differs")
	}
	return nil
}

func TestAuthorityLineLengthBindingExternalEvidenceReceiptMutationMatrix(
	t *testing.T,
) {
	directory := t.TempDir()
	target := filepath.Join(directory, "NormalizationTest.txt")
	if err := os.WriteFile(target, []byte("stable"), 0o644); err != nil {
		t.Fatal(err)
	}
	capture, err := ilbCaptureExternalEvidence(target, 64, nil)
	if err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(directory, "other.txt")
	if err := os.WriteFile(alias, capture.raw, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := ilbValidateExternalEvidenceReceipt(
		capture, alias, len(capture.raw), capture.sha256,
	); err == nil {
		t.Fatal("different recorded corpus path was accepted")
	}
	moved := target + ".original"
	_, err = ilbCaptureExternalEvidence(target, 64, func() error {
		if renameErr := os.Rename(target, moved); renameErr != nil {
			return renameErr
		}
		return os.WriteFile(target, []byte("stable"), 0o644)
	})
	if err == nil {
		t.Fatal("external corpus replacement during capture was accepted")
	}
}

func ilbLoadNormalizationProfile(t *testing.T) *ilbNormalizationProfile {
	t.Helper()
	raw, err := fs.ReadFile(releasefixture.Archive(t, "authority"), ilbSchemaPath)
	if err != nil {
		t.Fatal(err)
	}
	value, err := ilbDecodeJCSValue(raw, 262_144)
	if err != nil {
		t.Fatal(err)
	}
	profile, err := ilbParseNormalizationProfile(
		value.(map[string]any)["x-tetra-normalization-profile"],
	)
	if err != nil {
		t.Fatal(err)
	}
	return profile
}

func ilbNormalizationColumn(t *testing.T, field string, lineNumber int) string {
	t.Helper()
	var output strings.Builder
	for _, scalar := range strings.Fields(field) {
		value, err := strconv.ParseUint(scalar, 16, 32)
		if err != nil || value > utf8.MaxRune || value >= 0xd800 && value <= 0xdfff {
			t.Fatalf("normalization scalar differs at row %d", lineNumber)
		}
		output.WriteRune(rune(value))
	}
	return output.String()
}

func TestAuthorityLineLengthBindingIndependentPrintableASCIIJCS(t *testing.T) {
	raw, err := ilbCanonical(map[string]any{"value": `<>&"\`})
	if err != nil {
		t.Fatal(err)
	}
	want := []byte(`{"value":"<>&\"\\"}`)
	if !bytes.Equal(raw, want) {
		t.Fatalf("printable-ASCII JCS differs:\n got %s\nwant %s", raw, want)
	}
	decoded, err := ilbDecodeJCSValue(want, 128)
	if err != nil {
		t.Fatalf("printable-ASCII JCS replay: %v", err)
	}
	if decoded.(map[string]any)["value"] != `<>&"\` {
		t.Fatal("printable-ASCII JCS value changed during replay")
	}
}

func TestAuthorityLineLengthBindingIndependentRejectsRegistryEntryCapPlusOne(
	t *testing.T,
) {
	entries := make([]any, 257)
	for index := range entries {
		path := fmt.Sprintf("docs/historical-%03d.md", index)
		selector := fmt.Sprintf("schema=tetra.test.historical.%03d", index)
		entries[index] = map[string]any{
			"authority_class": "CANONICAL_PREIMAGE",
			"entry_id_sha256": ilbEntryID(path, []string{selector}),
			"fence_info":      "text",
			"lifecycle":       "HISTORICAL_PROHIBITED",
			"path":            path,
			"selector_lines":  []any{selector},
			"verification":    map[string]any{"mode": "FIXTURE"},
		}
	}
	raw := ilbMustCanonical(t, map[string]any{
		"entries": entries, "registry_generation": "4",
	})
	if _, err := ilbRegistryEntries(raw); err == nil ||
		!strings.Contains(err.Error(), "registry entry limit") {
		t.Fatalf("registry cap+1 did not fail at its construction boundary: %v", err)
	}
}

func TestAuthorityLineLengthBindingIndependentRejectsDocumentCapBeforeReads(
	t *testing.T,
) {
	entries := make([]ilbRegistryEntry, ilbMaxDocuments+1)
	for index := range entries {
		path := fmt.Sprintf("docs/not-created-%03d.md", index)
		selector := fmt.Sprintf("schema=tetra.test.missing.%03d", index)
		entries[index] = ilbRegistryEntry{
			AuthorityClass: "CANONICAL_PREIMAGE",
			EntryIDSHA256:  ilbEntryID(path, []string{selector}),
			FenceInfo:      "text",
			Lifecycle:      "LIVE_REQUIRED",
			Path:           path,
			SelectorLines:  []string{selector},
		}
	}
	if _, _, err := ilbReconstruct(t.TempDir(), entries); err == nil ||
		!strings.Contains(err.Error(), "document path limit") {
		t.Fatalf("document cap+1 reached a file read instead of failing early: %v", err)
	}
}

func TestAuthorityLineLengthBindingIndependentRejectsBindingCapPlusOne(
	t *testing.T,
) {
	selector := "schema=tetra.test.binding-cap.v1"
	path := "docs/binding-cap.md"
	entry := ilbRegistryEntry{
		AuthorityClass: "CANONICAL_PREIMAGE",
		EntryIDSHA256:  ilbEntryID(path, []string{selector}),
		FenceInfo:      "text",
		Lifecycle:      "LIVE_REQUIRED",
		Path:           path,
		SelectorLines:  []string{selector},
	}
	var raw strings.Builder
	raw.WriteString("```text\n")
	raw.WriteString(selector)
	raw.WriteByte('\n')
	for index := 0; index < ilbMaxBindings+1; index++ {
		fmt.Fprintf(&raw, "%04d=%s\n", index, strings.Repeat("x", 101))
	}
	raw.WriteString("```\n")
	_, _, err := ilbScanDocument(
		path, []byte(raw.String()), []ilbRegistryEntry{entry},
	)
	if err == nil || !strings.Contains(err.Error(), "binding limit") {
		t.Fatalf("binding cap+1 was accumulated instead of rejected: %v", err)
	}
}

func TestAuthorityLineLengthBindingIndependentRejectsAggregateByteCapPlusOne(
	t *testing.T,
) {
	root := t.TempDir()
	entries := make([]ilbRegistryEntry, 0, 2)
	totalBytes := 0
	for index := 0; index < 2; index++ {
		path := fmt.Sprintf("docs/aggregate-%d.md", index)
		selector := fmt.Sprintf("schema=tetra.test.aggregate.%d", index)
		raw := []byte("```text\n" + selector + "\n" +
			fmt.Sprintf("%d=%s\n", index, strings.Repeat("x", 101)) + "```\n")
		ilbWrite(t, root, path, raw)
		totalBytes += len(raw)
		entries = append(entries, ilbRegistryEntry{
			AuthorityClass: "CANONICAL_PREIMAGE",
			EntryIDSHA256:  ilbEntryID(path, []string{selector}),
			FenceInfo:      "text",
			Lifecycle:      "LIVE_REQUIRED",
			Path:           path,
			SelectorLines:  []string{selector},
		})
	}
	limits := ilbDefaultResourceLimits
	limits.maxAggregateBytes = totalBytes - 1
	if _, _, err := ilbReconstructWithLimits(root, entries, limits); err == nil ||
		!strings.Contains(err.Error(), "aggregate byte limit") {
		t.Fatalf("aggregate cap+1 was read or accumulated instead of rejected: %v", err)
	}
}

func TestAuthorityLineLengthBindingIndependentRejectsPathIdentitySubstitution(
	t *testing.T,
) {
	root := t.TempDir()
	relative := "docs/identity.md"
	target := filepath.Join(root, filepath.FromSlash(relative))
	ilbWrite(t, root, relative, []byte("trusted\n"))
	_, err := ilbReadRegularObserved(root, relative, 1_024, func() error {
		if err := os.Rename(target, target+".captured"); err != nil {
			return err
		}
		return os.WriteFile(target, []byte("substitute\n"), 0o644)
	})
	if err == nil || !strings.Contains(err.Error(), "identity substitution") {
		t.Fatalf("path identity substitution escaped retained-descriptor replay: %v", err)
	}
}

func TestAuthorityLineLengthBindingIndependentMutationMatrix(t *testing.T) {
	instanceMutations := map[string]func(*testing.T, []byte) []byte{
		"duplicate JSON key": func(_ *testing.T, raw []byte) []byte {
			return bytes.Replace(raw, []byte(`"schema":`),
				[]byte(`"schema":"substituted","schema":`), 1)
		},
		"terminal LF": func(_ *testing.T, raw []byte) []byte {
			return append(append([]byte(nil), raw...), '\n')
		},
		"non JCS order": func(_ *testing.T, raw []byte) []byte {
			return append([]byte(" "), raw...)
		},
		"wrong line": func(_ *testing.T, raw []byte) []byte {
			return ilbReplaceNumber(raw, `"line_number":5`, `"line_number":6`)
		},
		"wrong role": func(_ *testing.T, raw []byte) []byte {
			return bytes.Replace(raw, []byte("CANONICAL_PREIMAGE_ROW"),
				[]byte("SECURITY_GRAPH_PROJECTION_ROW"), 1)
		},
		"wrong LF hash": func(_ *testing.T, raw []byte) []byte {
			return ilbMutateHexField(raw, "line_sha256_lf")
		},
		"wrong document digest": func(_ *testing.T, raw []byte) []byte {
			return ilbMutateHexField(raw, "document_sha256")
		},
		"duplicate binding": func(t *testing.T, raw []byte) []byte {
			value := ilbMustObject(t, raw)
			bindings := value["bindings"].([]any)
			value["bindings"] = append(bindings, bindings[0])
			value["binding_count"] = json.Number("3")
			documents := value["documents"].([]any)
			documents[0].(map[string]any)["binding_count"] = json.Number("3")
			return ilbMustCanonical(t, value)
		},
		"reordered bindings": func(t *testing.T, raw []byte) []byte {
			value := ilbMustObject(t, raw)
			bindings := value["bindings"].([]any)
			bindings[0], bindings[1] = bindings[1], bindings[0]
			return ilbMustCanonical(t, value)
		},
		"out of I JSON": func(_ *testing.T, raw []byte) []byte {
			return ilbReplaceNumber(raw, `"line_number":5`,
				`"line_number":9007199254740992`)
		},
		"null": func(_ *testing.T, raw []byte) []byte {
			return ilbReplaceNumber(raw, `"line_number":5`, `"line_number":null`)
		},
	}
	for name, mutate := range instanceMutations {
		t.Run("instance "+name, func(t *testing.T) {
			fixture := newILBFixture(t)
			candidate := mutate(t, fixture.instanceRaw)
			if err := ilbReplay(
				fixture.root, candidate, fixture.registryRaw, fixture.schemaRaw,
			); err == nil {
				t.Fatal("instance mutation escaped independent replay")
			}
		})
	}

	registryMutations := map[string]func(*testing.T, []byte) []byte{
		"wrong derived ID": func(_ *testing.T, raw []byte) []byte {
			return ilbMutateHexField(raw, "entry_id_sha256")
		},
		"role substitution": func(_ *testing.T, raw []byte) []byte {
			return bytes.Replace(raw, []byte("CANONICAL_PREIMAGE"),
				[]byte("SECURITY_GRAPH_PROJECTION"), 1)
		},
		"tombstone made owner": func(_ *testing.T, raw []byte) []byte {
			return bytes.Replace(raw, []byte("LIVE_REQUIRED"),
				[]byte("HISTORICAL_PROHIBITED"), 1)
		},
		"wrong fence": func(_ *testing.T, raw []byte) []byte {
			return bytes.Replace(raw, []byte(`"fence_info":"text"`),
				[]byte(`"fence_info":"json"`), 1)
		},
		"duplicate key": func(_ *testing.T, raw []byte) []byte {
			return bytes.Replace(raw, []byte(`"entries":`),
				[]byte(`"entries":[],"entries":`), 1)
		},
	}
	for name, mutate := range registryMutations {
		t.Run("registry "+name, func(t *testing.T) {
			fixture := newILBFixture(t)
			if err := ilbReplay(
				fixture.root, fixture.instanceRaw, mutate(t, fixture.registryRaw),
				fixture.schemaRaw,
			); err == nil {
				t.Fatal("registry mutation escaped independent replay")
			}
		})
	}

	documentMutations := map[string]func([]byte) []byte{
		"before bound block": func(raw []byte) []byte {
			return append([]byte("inserted\n"), raw...)
		},
		"inside bound block": func(raw []byte) []byte {
			return bytes.Replace(raw, []byte("payload="), []byte("payloae="), 1)
		},
		"after bound block": func(raw []byte) []byte {
			return append(append([]byte(nil), raw...), []byte("after\n")...)
		},
		"inserted blank line": func(raw []byte) []byte {
			return bytes.Replace(raw, []byte("# Example\n"), []byte("# Example\n\n"), 1)
		},
		"CR": func(raw []byte) []byte {
			return bytes.Replace(raw, []byte("\n"), []byte("\r\n"), 1)
		},
		"BOM": func(raw []byte) []byte {
			return append([]byte{0xef, 0xbb, 0xbf}, raw...)
		},
		"no final LF": func(raw []byte) []byte {
			return bytes.TrimSuffix(raw, []byte("\n"))
		},
		"unbound sibling": func(raw []byte) []byte {
			return append(append([]byte(nil), raw...), bytes.Repeat([]byte("z"), 101)...)
		},
	}
	for name, mutate := range documentMutations {
		t.Run("document "+name, func(t *testing.T) {
			fixture := newILBFixture(t)
			path := filepath.Join(fixture.root, filepath.FromSlash(fixture.document))
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, mutate(raw), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := ilbReplay(
				fixture.root, fixture.instanceRaw, fixture.registryRaw,
				fixture.schemaRaw,
			); err == nil {
				t.Fatal("document mutation escaped independent replay")
			}
		})
	}

	t.Run("document symlink", func(t *testing.T) {
		fixture := newILBFixture(t)
		target := filepath.Join(fixture.root, filepath.FromSlash(fixture.document))
		real := target + ".real"
		if err := os.Rename(target, real); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(real, target); err != nil {
			t.Fatal(err)
		}
		if err := ilbReplay(
			fixture.root, fixture.instanceRaw, fixture.registryRaw, fixture.schemaRaw,
		); err == nil {
			t.Fatal("symlink escaped independent replay")
		}
	})
}

func newILBFixture(t *testing.T) ilbFixture {
	t.Helper()
	root := t.TempDir()
	documentPath := "docs/architecture/example_v1.md"
	selector := "schema=tetra.test.authority.v1"
	firstLong := "payload=" + strings.Repeat("x", 104)
	secondLong := "second=" + strings.Repeat("y", 105)
	documentRaw := []byte("# Example\n\n```text\n" + selector + "\n" +
		firstLong + "\n" + secondLong + "\n```\n")
	ilbWrite(t, root, documentPath, documentRaw)
	entryID := ilbEntryID(documentPath, []string{selector})
	registryValue := map[string]any{
		"entries": []any{map[string]any{
			"authority_class": "CANONICAL_PREIMAGE",
			"entry_id_sha256": entryID,
			"fence_info":      "text",
			"lifecycle":       "LIVE_REQUIRED",
			"path":            documentPath,
			"selector_lines":  []any{selector},
			"verification":    map[string]any{"mode": "FIXTURE"},
		}},
		"registry_generation": "4",
	}
	registryRaw := ilbMustCanonical(t, registryValue)
	schemaRaw, err := fs.ReadFile(releasefixture.Archive(t, "authority"), ilbSchemaPath)
	if err != nil {
		t.Fatal(err)
	}
	for _, relative := range []string{"tools/go.mod", "tools/go.sum"} {
		raw, readErr := os.ReadFile(filepath.Join(
			repoRoot(t), filepath.FromSlash(relative),
		))
		if readErr != nil {
			t.Fatal(readErr)
		}
		ilbWrite(t, root, relative, raw)
	}
	documentDigest := ilbSHA(documentRaw)
	instance := ilbInstance{
		Schema: ilbSchemaName, ContractVersion: 1, RegistryGeneration: 4,
		MaxVisibleCodePoints: 100,
		AuthorityRegistryBinding: ilbFileBinding{
			Path: ilbRegistryPath, SHA256: ilbSHA(registryRaw),
		},
		SchemaBinding: ilbFileBinding{Path: ilbSchemaPath, SHA256: ilbSHA(schemaRaw)},
		DocumentCount: 1, BindingCount: 2,
		Documents: []ilbDocument{{
			Path: documentPath, DocumentSHA256: documentDigest,
			DocumentBytes: len(documentRaw), LineCount: 7, BindingCount: 2,
		}},
		Bindings: []ilbBinding{
			{
				Path: documentPath, DocumentSHA256: documentDigest,
				AuthorityEntryIDSHA256: entryID, SelectorLines: []string{selector},
				LineNumber: 5, VisibleCodePoints: utf8.RuneCountInString(firstLong),
				LineSHA256LF: ilbSHA([]byte(firstLong + "\n")),
				ContentRole:  "CANONICAL_PREIMAGE_ROW",
			},
			{
				Path: documentPath, DocumentSHA256: documentDigest,
				AuthorityEntryIDSHA256: entryID, SelectorLines: []string{selector},
				LineNumber: 6, VisibleCodePoints: utf8.RuneCountInString(secondLong),
				LineSHA256LF: ilbSHA([]byte(secondLong + "\n")),
				ContentRole:  "CANONICAL_PREIMAGE_ROW",
			},
		},
	}
	encoded, err := json.Marshal(instance)
	if err != nil {
		t.Fatal(err)
	}
	decoder := json.NewDecoder(bytes.NewReader(encoded))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		t.Fatal(err)
	}
	instanceRaw, err := ilbCanonical(value)
	if err != nil {
		t.Fatal(err)
	}
	return ilbFixture{root, documentPath, instanceRaw, registryRaw, schemaRaw}
}

func ilbReplay(root string, instanceRaw, registryRaw, schemaRaw []byte) error {
	instanceValue, err := ilbDecodeJCSValue(instanceRaw, ilbMaxInstanceBytes)
	if err != nil {
		return err
	}
	instanceObject, ok := instanceValue.(map[string]any)
	if !ok || !ilbExactKeys(instanceObject, []string{
		"authority_registry_binding", "binding_count", "bindings",
		"contract_version", "document_count", "documents",
		"max_visible_code_points", "registry_generation", "schema", "schema_binding",
	}) {
		return errors.New("line instance top-level closure differs")
	}
	if _, err := ilbDecodeJCSValue(registryRaw, 262_144); err != nil {
		return fmt.Errorf("line registry JCS: %w", err)
	}
	schemaValue, err := ilbDecodeJCSValue(schemaRaw, 262_144)
	if err != nil {
		return fmt.Errorf("line schema JCS: %w", err)
	}
	if len(schemaRaw) != ilbSchemaBytes || ilbSHA(schemaRaw) != ilbSchemaSHA256 {
		return errors.New("line schema exact versioned identity differs")
	}
	schemaObject, ok := schemaValue.(map[string]any)
	if !ok || schemaObject["$id"] != ilbSchemaName+".schema.json" ||
		schemaObject["$schema"] != "https://json-schema.org/draft/2020-12/schema" ||
		schemaObject["additionalProperties"] != false || schemaObject["type"] != "object" {
		return errors.New("line schema semantics differ")
	}
	profile, err := ilbParseNormalizationProfile(
		schemaObject["x-tetra-normalization-profile"],
	)
	if err != nil {
		return err
	}
	if err := ilbValidateSourceLockBytes(root); err != nil {
		return err
	}
	var instance ilbInstance
	if err := ilbStrictDecode(instanceRaw, &instance); err != nil {
		return err
	}
	if instance.Schema != ilbSchemaName || instance.ContractVersion != 1 ||
		instance.RegistryGeneration != 4 || instance.MaxVisibleCodePoints != 100 ||
		instance.DocumentCount != len(instance.Documents) ||
		instance.BindingCount != len(instance.Bindings) ||
		len(instance.Documents) < 1 || len(instance.Documents) > ilbMaxDocuments ||
		len(instance.Bindings) < 1 || len(instance.Bindings) > ilbMaxBindings ||
		instance.AuthorityRegistryBinding.Path != ilbRegistryPath ||
		instance.AuthorityRegistryBinding.SHA256 != ilbSHA(registryRaw) ||
		instance.SchemaBinding.Path != ilbSchemaPath ||
		instance.SchemaBinding.SHA256 != ilbSHA(schemaRaw) {
		return errors.New("line instance constants, counts, or file bindings differ")
	}
	entries, err := ilbRegistryEntries(registryRaw)
	if err != nil {
		return err
	}
	expectedDocuments, expectedBindings, err := ilbReconstructProfile(
		root, entries, profile,
	)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(instance.Documents, expectedDocuments) ||
		!reflect.DeepEqual(instance.Bindings, expectedBindings) {
		return errors.New("line binding ordered raw replay differs")
	}
	return nil
}

func ilbParseNormalizationProfile(value any) (*ilbNormalizationProfile, error) {
	profile, ok := value.(map[string]any)
	if !ok || !ilbExactKeys(profile, []string{
		"allowed_general_category_prefixes", "allowed_line_framing_code_points",
		"allowed_space_code_points", "excluded_derived_property",
		"excluded_range_count", "excluded_ranges", "excluded_scalar_count",
		"framed_bytes",
		"framed_domain", "framed_sha256", "framed_version", "go_normalizer",
		"max_consecutive_nonstarters", "normalization_form", "profile_id",
		"range_bytes", "range_count", "range_encoding", "range_sha256",
		"ranges_u32be_base64", "scalar_count", "source_files",
		"stream_safe_decomposition_form", "unicode_version",
	}) {
		return nil, errors.New("line normalization profile closure differs")
	}
	if !reflect.DeepEqual(profile["allowed_general_category_prefixes"],
		[]any{"L", "M", "N", "P", "S"}) ||
		!ilbSingleNumberArrayEquals(profile["allowed_line_framing_code_points"], 10) ||
		!ilbSingleNumberArrayEquals(profile["allowed_space_code_points"], 32) ||
		profile["excluded_derived_property"] != "Default_Ignorable_Code_Point" ||
		!ilbNumberEquals(profile["excluded_range_count"], 8) ||
		!reflect.DeepEqual(profile["excluded_ranges"], []any{
			[]any{json.Number("847"), json.Number("847")},
			[]any{json.Number("4447"), json.Number("4448")},
			[]any{json.Number("6068"), json.Number("6069")},
			[]any{json.Number("6155"), json.Number("6157")},
			[]any{json.Number("12644"), json.Number("12644")},
			[]any{json.Number("65024"), json.Number("65039")},
			[]any{json.Number("65440"), json.Number("65440")},
			[]any{json.Number("917760"), json.Number("917999")},
		}) || !ilbNumberEquals(profile["excluded_scalar_count"], 266) ||
		!ilbNumberEquals(profile["framed_bytes"], ilbFramedBytes) ||
		profile["framed_domain"] != "TETRA-AUTHORITY-DOCUMENT-REPERTOIRE-V1" ||
		profile["framed_sha256"] !=
			"765e6a5abb625f98b3922d206246ca7454a78ea123d00c8cc1c99a959fb3317f" ||
		profile["framed_version"] != "UCD-13.0.0" ||
		!ilbNumberEquals(profile["max_consecutive_nonstarters"], ilbMaxNonstarters) ||
		profile["normalization_form"] != "NFC" ||
		profile["profile_id"] != "tetra.unicode.restricted-npss.ucd13.v1" ||
		!ilbNumberEquals(profile["range_bytes"], ilbRangeBytes) ||
		!ilbNumberEquals(profile["range_count"], ilbRangeCount) ||
		profile["range_encoding"] !=
			"CONCAT_U32BE_START_INCLUSIVE_U32BE_END_INCLUSIVE" ||
		profile["range_sha256"] !=
			"191bc5a3694bb6173cd3617bbfd4650a1160299aab2f908c382b58f77dce1d5b" ||
		!ilbNumberEquals(profile["scalar_count"], ilbScalarCount) ||
		profile["stream_safe_decomposition_form"] != "NFKD" ||
		profile["unicode_version"] != "13.0.0" {
		return nil, errors.New("line normalization profile constants differ")
	}
	if err := ilbValidateGoNormalizer(profile["go_normalizer"]); err != nil {
		return nil, err
	}
	if err := ilbValidateNormalizationSources(profile["source_files"]); err != nil {
		return nil, err
	}
	encoded, ok := profile["ranges_u32be_base64"].(string)
	if !ok {
		return nil, errors.New("line normalization range encoding differs")
	}
	rawRanges, err := base64.StdEncoding.Strict().DecodeString(encoded)
	if err != nil || base64.StdEncoding.EncodeToString(rawRanges) != encoded ||
		len(rawRanges) != ilbRangeBytes || ilbSHA(rawRanges) !=
		"191bc5a3694bb6173cd3617bbfd4650a1160299aab2f908c382b58f77dce1d5b" {
		return nil, errors.New("line normalization range bytes differ")
	}
	ranges := make([]ilbNormalizationRange, 0, ilbRangeCount)
	scalarCount := 0
	for offset := 0; offset < len(rawRanges); offset += 8 {
		start := binary.BigEndian.Uint32(rawRanges[offset : offset+4])
		end := binary.BigEndian.Uint32(rawRanges[offset+4 : offset+8])
		if start > end || end > utf8.MaxRune || (start <= 0xdfff && end >= 0xd800) ||
			(len(ranges) > 0 && start <= uint32(ranges[len(ranges)-1].end)+1) {
			return nil, errors.New("line normalization range structure differs")
		}
		ranges = append(ranges, ilbNormalizationRange{rune(start), rune(end)})
		scalarCount += int(end-start) + 1
	}
	if len(ranges) != ilbRangeCount || scalarCount != ilbScalarCount {
		return nil, errors.New("line normalization range cardinality differs")
	}
	framed := append([]byte("TETRA-AUTHORITY-DOCUMENT-REPERTOIRE-V1\x00"),
		[]byte("UCD-13.0.0\x00")...)
	var counts [8]byte
	binary.BigEndian.PutUint32(counts[:4], uint32(len(ranges)))
	binary.BigEndian.PutUint32(counts[4:], uint32(scalarCount))
	framed = append(framed, counts[:]...)
	framed = append(framed, rawRanges...)
	if len(framed) != ilbFramedBytes || ilbSHA(framed) !=
		"765e6a5abb625f98b3922d206246ca7454a78ea123d00c8cc1c99a959fb3317f" {
		return nil, errors.New("line normalization framed digest differs")
	}
	return &ilbNormalizationProfile{ranges: ranges}, nil
}

func ilbValidateGoNormalizer(value any) error {
	goNormalizer, ok := value.(map[string]any)
	if !ok || !ilbExactKeys(goNormalizer, []string{
		"go_mod_sum", "info_bytes", "info_sha256", "minimum_table_version",
		"mod_bytes", "mod_sha256", "module", "module_sum", "origin",
		"source_lock_files", "source_lock_paths", "vcs_commit", "vcs_origin",
		"vcs_ref", "vcs_time",
		"version", "zip_bytes", "zip_sha256",
	}) || goNormalizer["go_mod_sum"] !=
		"h1:hpnzDAfGV753zIKo+wk3u1bVKCGPbrnF7+7LBF/UHVY=" ||
		!ilbNumberEquals(goNormalizer["info_bytes"], 191) ||
		goNormalizer["info_sha256"] !=
			"fc11b65b2ba549dd6031a1ae6b39c2f22885800167138fdb8b83c6ae65e2c384" ||
		goNormalizer["minimum_table_version"] != "13.0.0" ||
		!ilbNumberEquals(goNormalizer["mod_bytes"], 190) ||
		goNormalizer["mod_sha256"] !=
			"e69fb09b14637cab6245a1253c22d80121b79d9fe3ddd19b558629e15baadaf3" ||
		goNormalizer["module"] != "golang.org/x/text" ||
		goNormalizer["module_sum"] !=
			"h1:Ub2Z6/xjgF1WrYQz2nuITOEegKFtiIy+rieRJ5lHZKs=" ||
		goNormalizer["origin"] !=
			"https://proxy.golang.org/golang.org/x/text/@v/v0.40.0.zip" ||
		!ilbSourceLockRowsEqual(goNormalizer["source_lock_files"]) ||
		!reflect.DeepEqual(goNormalizer["source_lock_paths"],
			[]any{"tools/go.mod", "tools/go.sum"}) ||
		goNormalizer["vcs_commit"] != "724af9c35838492dcaacc1ac51a8a0187c994c54" ||
		goNormalizer["vcs_origin"] != "https://go.googlesource.com/text" ||
		goNormalizer["vcs_ref"] != "refs/tags/v0.40.0" ||
		goNormalizer["vcs_time"] != "2026-07-08T15:41:08Z" ||
		goNormalizer["version"] != "v0.40.0" ||
		!ilbNumberEquals(goNormalizer["zip_bytes"], 7_015_236) ||
		goNormalizer["zip_sha256"] !=
			"07757384728d0f52dd85c1f3f163405e6396b2b0fb7eb7d6b610f2a711d69ee3" ||
		(norm.Version != "13.0.0" && norm.Version != "15.0.0") {
		return errors.New("line Go normalizer source lock differs")
	}
	return nil
}

func ilbSourceLockRowsEqual(value any) bool {
	rows, ok := value.([]any)
	if !ok || len(rows) != 2 {
		return false
	}
	expected := []struct {
		path   string
		bytes  int
		digest string
	}{
		{"tools/go.mod", 1_455,
			"3c7e1ae9a830d1c5e1b9e0418ad417e1ae8d5398d32cf8de9153b01c124ed2fe"},
		{"tools/go.sum", 11_061,
			"8adc321847da97bf6af186cfdd2ba0ad79c5b4643d3940af7f20766db0bff769"},
	}
	for index, want := range expected {
		row, rowOK := rows[index].(map[string]any)
		if !rowOK || !ilbExactKeys(row, []string{"bytes", "path", "sha256"}) ||
			!ilbNumberEquals(row["bytes"], want.bytes) || row["path"] != want.path ||
			row["sha256"] != want.digest {
			return false
		}
	}
	return true
}

func ilbValidateBuildInfo() error {
	info, ok := ilbReadBuildInfo()
	if !ok || info == nil {
		return errors.New("line x/text executable build information absent")
	}
	matched := 0
	for _, dependency := range info.Deps {
		if dependency == nil || dependency.Path != "golang.org/x/text" {
			continue
		}
		matched++
		if dependency.Version != "v0.40.0" ||
			dependency.Sum != "h1:Ub2Z6/xjgF1WrYQz2nuITOEegKFtiIy+rieRJ5lHZKs=" ||
			dependency.Replace != nil {
			return errors.New("line x/text executable build identity differs")
		}
	}
	if matched != 1 {
		return errors.New("line x/text executable dependency count differs")
	}
	return nil
}

func ilbValidateSourceLockBytes(root string) error {
	expected := []struct {
		path   string
		bytes  int
		digest string
	}{
		{"tools/go.mod", 1_455,
			"3c7e1ae9a830d1c5e1b9e0418ad417e1ae8d5398d32cf8de9153b01c124ed2fe"},
		{"tools/go.sum", 11_061,
			"8adc321847da97bf6af186cfdd2ba0ad79c5b4643d3940af7f20766db0bff769"},
	}
	for _, want := range expected {
		raw, err := ilbReadRegular(root, want.path, want.bytes)
		if err != nil || len(raw) != want.bytes || ilbSHA(raw) != want.digest {
			return fmt.Errorf("line source-lock bytes differ: %s", want.path)
		}
	}
	return nil
}

func ilbValidateNormalizationSources(value any) error {
	sources, ok := value.(map[string]any)
	if !ok || !ilbExactKeys(sources, []string{
		"derived_age", "derived_core_properties", "normalization_test", "unicode_data",
	}) {
		return errors.New("line normalization source closure differs")
	}
	expected := map[string]struct {
		name   string
		bytes  int
		digest string
	}{
		"derived_age": {"DerivedAge", 122_399,
			"e779a443d3aa2a3166a15becaa2b737c922480e32c0453d5956093633555078f"},
		"derived_core_properties": {"DerivedCoreProperties", 1_010_458,
			"a5d45f59b39deaab3c72ce8c1a2e212a5e086dff11b1f9d5bb0e352642e82248"},
		"normalization_test": {"NormalizationTest", 2_571_216,
			"d60ee55dd9169444652e48d337109cc814ecc59a9d3122eedddf7de388f2e01d"},
		"unicode_data": {"UnicodeData", 1_851_767,
			"bdbffbbfc8ad4d3a6d01b5891510458f3d36f7170422af4ea2bed3211a73e8bb"},
	}
	for key, want := range expected {
		row, ok := sources[key].(map[string]any)
		if !ok || !ilbExactKeys(row, []string{"bytes", "sha256", "url"}) ||
			!ilbNumberEquals(row["bytes"], want.bytes) || row["sha256"] != want.digest ||
			row["url"] != "https://www.unicode.org/Public/13.0.0/ucd/"+want.name+".txt" {
			return fmt.Errorf("line normalization source differs: %s", key)
		}
	}
	return nil
}

func ilbNumberEquals(value any, expected int) bool {
	number, ok := value.(json.Number)
	if !ok {
		return false
	}
	parsed, err := strconv.Atoi(number.String())
	return err == nil && parsed == expected
}

func ilbSingleNumberArrayEquals(value any, expected int) bool {
	array, ok := value.([]any)
	return ok && len(array) == 1 && ilbNumberEquals(array[0], expected)
}

func (profile *ilbNormalizationProfile) contains(character rune) bool {
	if profile == nil {
		return false
	}
	index := sort.Search(len(profile.ranges), func(index int) bool {
		return profile.ranges[index].end >= character
	})
	return index < len(profile.ranges) && profile.ranges[index].start <= character
}

func (profile *ilbNormalizationProfile) validateDocument(raw []byte) error {
	if profile == nil || !utf8.Valid(raw) {
		return errors.New("line normalization profile is unavailable")
	}
	nonstarters := 0
	for _, character := range string(raw) {
		if character == '\n' {
			nonstarters = 0
			continue
		}
		if !profile.contains(character) {
			return errors.New("line scalar is outside restricted NPSS")
		}
		for _, decomposed := range norm.NFKD.String(string(character)) {
			if norm.NFKD.PropertiesString(string(decomposed)).CCC() == 0 {
				nonstarters = 0
			} else {
				nonstarters++
				if nonstarters > ilbMaxNonstarters {
					return errors.New("line document is not stream-safe")
				}
			}
		}
	}
	if !norm.NFC.IsNormal(raw) {
		return errors.New("line document is not NFC")
	}
	return nil
}

func ilbRegistryEntries(raw []byte) ([]ilbRegistryEntry, error) {
	value, err := ilbDecodeJCSValue(raw, 262_144)
	if err != nil {
		return nil, err
	}
	root, ok := value.(map[string]any)
	if !ok || root["registry_generation"] != "4" {
		return nil, errors.New("line registry generation differs")
	}
	rawEntries, ok := root["entries"].([]any)
	if !ok {
		return nil, errors.New("line registry entries differ")
	}
	if len(rawEntries) > ilbMaxRegistryEntries {
		return nil, errors.New("line registry entry limit exceeded")
	}
	for _, rawEntry := range rawEntries {
		entry, ok := rawEntry.(map[string]any)
		if !ok || !ilbExactKeys(entry, []string{
			"authority_class", "entry_id_sha256", "fence_info", "lifecycle",
			"path", "selector_lines", "verification",
		}) {
			return nil, errors.New("line registry entry closure differs")
		}
	}
	encoded, err := json.Marshal(root["entries"])
	if err != nil {
		return nil, err
	}
	var entries []ilbRegistryEntry
	if err := ilbStrictDecode(encoded, &entries); err != nil {
		return nil, err
	}
	result := make([]ilbRegistryEntry, 0, len(entries))
	ids := map[string]bool{}
	for _, entry := range entries {
		if entry.Lifecycle != "LIVE_REQUIRED" {
			continue
		}
		role := ilbRole(entry.AuthorityClass)
		if role == "" || entry.FenceInfo != "text" || !ilbSafePath(entry.Path) ||
			len(entry.SelectorLines) < 1 || len(entry.SelectorLines) > 4 ||
			ilbEntryID(entry.Path, entry.SelectorLines) != entry.EntryIDSHA256 ||
			ids[entry.EntryIDSHA256] {
			return nil, errors.New("line registry membership differs")
		}
		for _, selector := range entry.SelectorLines {
			if selector == "" || len(selector) > 160 || !ilbASCII(selector) {
				return nil, errors.New("line registry selector differs")
			}
		}
		selectorSet := make(map[string]struct{}, len(entry.SelectorLines))
		for _, selector := range entry.SelectorLines {
			if _, exists := selectorSet[selector]; exists {
				return nil, errors.New("line registry selector duplicates")
			}
			selectorSet[selector] = struct{}{}
		}
		ids[entry.EntryIDSHA256] = true
		result = append(result, entry)
	}
	if len(result) == 0 {
		return nil, errors.New("line registry has no live entries")
	}
	return result, nil
}

func ilbReconstruct(
	root string,
	entries []ilbRegistryEntry,
) ([]ilbDocument, []ilbBinding, error) {
	return ilbReconstructWithLimitsProfile(
		root, entries, ilbDefaultResourceLimits, nil,
	)
}

func ilbReconstructWithLimits(
	root string,
	entries []ilbRegistryEntry,
	limits ilbResourceLimits,
) ([]ilbDocument, []ilbBinding, error) {
	return ilbReconstructWithLimitsProfile(root, entries, limits, nil)
}

func ilbReconstructProfile(
	root string,
	entries []ilbRegistryEntry,
	profile *ilbNormalizationProfile,
) ([]ilbDocument, []ilbBinding, error) {
	return ilbReconstructWithLimitsProfile(
		root, entries, ilbDefaultResourceLimits, profile,
	)
}

func ilbReconstructWithLimitsProfile(
	root string,
	entries []ilbRegistryEntry,
	limits ilbResourceLimits,
	profile *ilbNormalizationProfile,
) ([]ilbDocument, []ilbBinding, error) {
	if limits.maxDocuments < 1 || limits.maxDocuments > ilbMaxDocuments ||
		limits.maxBindings < 1 || limits.maxBindings > ilbMaxBindings ||
		limits.maxAggregateBytes < 1 ||
		limits.maxAggregateBytes > ilbMaxAggregateBytes {
		return nil, nil, errors.New("line replay resource limits differ")
	}
	byPath := map[string][]ilbRegistryEntry{}
	for _, entry := range entries {
		if _, exists := byPath[entry.Path]; !exists && len(byPath) >= limits.maxDocuments {
			return nil, nil, errors.New("line document path limit exceeded before reads")
		}
		byPath[entry.Path] = append(byPath[entry.Path], entry)
	}
	paths := make([]string, 0, len(byPath))
	for path := range byPath {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	documents := make([]ilbDocument, 0, len(paths))
	bindings := make([]ilbBinding, 0)
	aggregateBytes := 0
	for _, path := range paths {
		remainingBytes := limits.maxAggregateBytes - aggregateBytes
		if remainingBytes < 1 {
			return nil, nil, errors.New("line aggregate byte limit exceeded before read")
		}
		readLimit := ilbMaxDocumentBytes
		if remainingBytes < readLimit {
			readLimit = remainingBytes
		}
		raw, err := ilbReadRegular(root, path, readLimit)
		if err != nil {
			if readLimit < ilbMaxDocumentBytes {
				return nil, nil, fmt.Errorf("line aggregate byte limit exceeded: %w", err)
			}
			return nil, nil, err
		}
		aggregateBytes += len(raw)
		remainingBindings := limits.maxBindings - len(bindings)
		document, rows, err := ilbScanDocumentWithLimitProfile(
			path, raw, byPath[path], remainingBindings, profile,
		)
		if err != nil {
			return nil, nil, err
		}
		if document != nil {
			documents = append(documents, *document)
			bindings = append(bindings, rows...)
		}
	}
	if len(documents) == 0 || len(bindings) == 0 ||
		len(documents) > limits.maxDocuments || len(bindings) > limits.maxBindings ||
		aggregateBytes > limits.maxAggregateBytes {
		return nil, nil, errors.New("line replay cardinality differs")
	}
	return documents, bindings, nil
}

func ilbScanDocument(
	path string,
	raw []byte,
	entries []ilbRegistryEntry,
) (*ilbDocument, []ilbBinding, error) {
	return ilbScanDocumentWithLimit(path, raw, entries, ilbMaxBindings)
}

func ilbScanDocumentWithLimit(
	path string,
	raw []byte,
	entries []ilbRegistryEntry,
	bindingLimit int,
) (*ilbDocument, []ilbBinding, error) {
	return ilbScanDocumentWithLimitProfile(
		path, raw, entries, bindingLimit, nil,
	)
}

func ilbScanDocumentWithLimitProfile(
	path string,
	raw []byte,
	entries []ilbRegistryEntry,
	bindingLimit int,
	profile *ilbNormalizationProfile,
) (*ilbDocument, []ilbBinding, error) {
	if bindingLimit < 0 || bindingLimit > ilbMaxBindings {
		return nil, nil, errors.New("line binding limit differs")
	}
	if len(raw) == 0 || len(raw) > ilbMaxDocumentBytes || !utf8.Valid(raw) ||
		bytes.HasPrefix(raw, []byte{0xef, 0xbb, 0xbf}) ||
		bytes.Contains(raw, []byte("\r")) || !bytes.HasSuffix(raw, []byte("\n")) {
		return nil, nil, errors.New("line document framing differs")
	}
	if profile == nil {
		if !norm.NFC.IsNormal(raw) {
			return nil, nil, errors.New("line document is not NFC")
		}
	} else if err := profile.validateDocument(raw); err != nil {
		return nil, nil, err
	}
	lines := bytes.SplitAfter(raw, []byte("\n"))
	lines = lines[:len(lines)-1]
	type fence struct{ first, last int }
	fences := []fence{}
	opener := -1
	for index, line := range lines {
		if opener < 0 && bytes.Equal(line, []byte("```text\n")) {
			opener = index
		} else if opener >= 0 && bytes.Equal(line, []byte("```\n")) {
			fences = append(fences, fence{opener + 1, index})
			opener = -1
		} else if opener >= 0 && (bytes.HasPrefix(line, []byte("```")) ||
			bytes.HasPrefix(line, []byte("~~~"))) {
			return nil, nil, errors.New("line document nested fence")
		}
	}
	if opener >= 0 {
		return nil, nil, errors.New("line document unterminated fence")
	}
	owners := map[int]ilbRegistryEntry{}
	for _, entry := range entries {
		matches := []fence{}
		for _, current := range fences {
			for offset := current.first; offset+len(entry.SelectorLines) <= current.last; offset++ {
				match := true
				for selectorIndex, selector := range entry.SelectorLines {
					if !bytes.Equal(lines[offset+selectorIndex], []byte(selector+"\n")) {
						match = false
					}
				}
				if match {
					matches = append(matches, current)
				}
			}
		}
		if len(matches) != 1 {
			return nil, nil, errors.New("line selector cardinality differs")
		}
		for index := matches[0].first; index < matches[0].last; index++ {
			if prior, ok := owners[index]; ok && prior.EntryIDSHA256 != entry.EntryIDSHA256 {
				return nil, nil, errors.New("line selector ownership overlaps")
			}
			owners[index] = entry
		}
	}
	digest := ilbSHA(raw)
	bindings := []ilbBinding{}
	for index, framed := range lines {
		visible := utf8.RuneCount(bytes.TrimSuffix(framed, []byte("\n")))
		if visible <= 100 {
			continue
		}
		owner, ok := owners[index]
		if !ok {
			return nil, nil, errors.New("line overlength row is unbound")
		}
		if len(bindings) >= bindingLimit {
			return nil, nil, errors.New("line binding limit exceeded during construction")
		}
		bindings = append(bindings, ilbBinding{
			Path: path, DocumentSHA256: digest,
			AuthorityEntryIDSHA256: owner.EntryIDSHA256,
			SelectorLines:          append([]string(nil), owner.SelectorLines...),
			LineNumber:             index + 1, VisibleCodePoints: visible,
			LineSHA256LF: ilbSHA(framed), ContentRole: ilbRole(owner.AuthorityClass),
		})
	}
	if len(bindings) == 0 {
		return nil, nil, nil
	}
	return &ilbDocument{
		Path: path, DocumentSHA256: digest, DocumentBytes: len(raw),
		LineCount: len(lines), BindingCount: len(bindings),
	}, bindings, nil
}

func ilbDecodeJCSValue(raw []byte, maximum int) (any, error) {
	if len(raw) == 0 || len(raw) > maximum || bytes.HasPrefix(raw, []byte{0xef, 0xbb, 0xbf}) ||
		bytes.Contains(raw, []byte("\r")) || bytes.HasSuffix(raw, []byte("\n")) {
		return nil, errors.New("JCS framing differs")
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	value, err := ilbDecodeValue(decoder, 0)
	if err != nil {
		return nil, err
	}
	if token, err := decoder.Token(); err != io.EOF || token != nil {
		return nil, errors.New("JCS trailing token")
	}
	canonical, err := ilbCanonical(value)
	if err != nil || !bytes.Equal(canonical, raw) {
		return nil, errors.New("JCS canonical bytes differ")
	}
	return value, nil
}

func ilbDecodeValue(decoder *json.Decoder, depth int) (any, error) {
	if depth > 16 {
		return nil, errors.New("JCS depth exceeds limit")
	}
	token, err := decoder.Token()
	if err != nil {
		return nil, err
	}
	switch typed := token.(type) {
	case json.Delim:
		switch typed {
		case '{':
			value := map[string]any{}
			for decoder.More() {
				keyToken, err := decoder.Token()
				if err != nil {
					return nil, err
				}
				key, ok := keyToken.(string)
				if !ok || value[key] != nil {
					return nil, errors.New("JCS duplicate or non-string key")
				}
				item, err := ilbDecodeValue(decoder, depth+1)
				if err != nil {
					return nil, err
				}
				value[key] = item
			}
			if closer, err := decoder.Token(); err != nil || closer != json.Delim('}') {
				return nil, errors.New("JCS object closer differs")
			}
			return value, nil
		case '[':
			value := []any{}
			for decoder.More() {
				item, err := ilbDecodeValue(decoder, depth+1)
				if err != nil {
					return nil, err
				}
				value = append(value, item)
			}
			if closer, err := decoder.Token(); err != nil || closer != json.Delim(']') {
				return nil, errors.New("JCS array closer differs")
			}
			return value, nil
		}
	case nil:
		return nil, errors.New("JCS null is forbidden")
	case json.Number:
		text := typed.String()
		if strings.ContainsAny(text, ".eE-") {
			return nil, errors.New("JCS nonnegative integer required")
		}
		value, err := strconv.ParseUint(text, 10, 64)
		if err != nil || value > ilbMaxIJSONInteger {
			return nil, errors.New("JCS integer outside I-JSON")
		}
		return typed, nil
	case bool, string:
		return typed, nil
	}
	return nil, fmt.Errorf("JCS token type forbidden: %T", token)
}

func ilbCanonical(value any) ([]byte, error) {
	var output bytes.Buffer
	if err := ilbWriteCanonical(&output, value); err != nil {
		return nil, err
	}
	return output.Bytes(), nil
}

func ilbWriteCanonical(output *bytes.Buffer, value any) error {
	switch typed := value.(type) {
	case bool:
		if typed {
			output.WriteString("true")
		} else {
			output.WriteString("false")
		}
	case string:
		if err := ilbWritePrintableASCIIString(output, typed); err != nil {
			return err
		}
	case json.Number:
		text := typed.String()
		if strings.ContainsAny(text, ".eE-") {
			return errors.New("JCS number differs")
		}
		value, err := strconv.ParseUint(text, 10, 64)
		if err != nil || value > ilbMaxIJSONInteger {
			return errors.New("JCS integer differs")
		}
		output.WriteString(text)
	case int:
		if typed < 0 || uint64(typed) > ilbMaxIJSONInteger {
			return errors.New("JCS integer differs")
		}
		output.WriteString(strconv.Itoa(typed))
	case []any:
		output.WriteByte('[')
		for index, item := range typed {
			if index > 0 {
				output.WriteByte(',')
			}
			if err := ilbWriteCanonical(output, item); err != nil {
				return err
			}
		}
		output.WriteByte(']')
	case map[string]any:
		keys := make([]string, 0, len(typed))
		for key := range typed {
			if !ilbASCII(key) {
				return errors.New("JCS object key is not printable ASCII")
			}
			keys = append(keys, key)
		}
		sort.Strings(keys)
		output.WriteByte('{')
		for index, key := range keys {
			if index > 0 {
				output.WriteByte(',')
			}
			if err := ilbWritePrintableASCIIString(output, key); err != nil {
				return err
			}
			output.WriteByte(':')
			if err := ilbWriteCanonical(output, typed[key]); err != nil {
				return err
			}
		}
		output.WriteByte('}')
	default:
		return fmt.Errorf("JCS value forbidden: %T", value)
	}
	return nil
}

func ilbWritePrintableASCIIString(output *bytes.Buffer, value string) error {
	output.WriteByte('"')
	for _, octet := range []byte(value) {
		if octet < 0x20 || octet > 0x7e {
			return errors.New("JCS string is not printable ASCII")
		}
		if octet == '"' || octet == '\\' {
			output.WriteByte('\\')
		}
		output.WriteByte(octet)
	}
	output.WriteByte('"')
	return nil
}

func ilbStrictDecode(raw []byte, target any) error {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	decoder.UseNumber()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	if token, err := decoder.Token(); err != io.EOF || token != nil {
		return errors.New("strict JSON trailing token")
	}
	return nil
}

func ilbEntryID(path string, selectors []string) string {
	var preimage bytes.Buffer
	preimage.WriteString("TETRA_AUTHORITY_BLOCK_ENTRY_V1\x00")
	_ = binary.Write(&preimage, binary.BigEndian, uint32(len(path)))
	preimage.WriteString(path)
	_ = binary.Write(&preimage, binary.BigEndian, uint32(len(selectors)))
	for _, selector := range selectors {
		_ = binary.Write(&preimage, binary.BigEndian, uint32(len(selector)))
		preimage.WriteString(selector)
	}
	return ilbSHA(preimage.Bytes())
}

func ilbReadRegular(root, relative string, maximum int) ([]byte, error) {
	return ilbReadRegularObserved(root, relative, maximum, nil)
}

func ilbReadRegularObserved(
	root string,
	relative string,
	maximum int,
	beforePathRevalidation func() error,
) ([]byte, error) {
	if !ilbSafePath(relative) {
		return nil, errors.New("unsafe line document path")
	}
	if maximum < 1 || maximum > ilbMaxDocumentBytes {
		return nil, errors.New("line document read limit differs")
	}
	absoluteRoot, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	rootFD, err := syscall.Open(
		absoluteRoot,
		syscall.O_RDONLY|syscall.O_CLOEXEC|syscall.O_DIRECTORY|
			syscall.O_NOFOLLOW|syscall.O_NONBLOCK,
		0,
	)
	if err != nil {
		return nil, fmt.Errorf("line root descriptor: %w", err)
	}
	fds := []int{rootFD}
	defer func() {
		for index := len(fds) - 1; index >= 0; index-- {
			if fds[index] >= 0 {
				_ = syscall.Close(fds[index])
			}
		}
	}()
	var rootIdentity syscall.Stat_t
	if err := syscall.Fstat(rootFD, &rootIdentity); err != nil ||
		rootIdentity.Mode&syscall.S_IFMT != syscall.S_IFDIR {
		return nil, errors.New("line root descriptor identity differs")
	}
	parts := strings.Split(relative, "/")
	identities := make([]syscall.Stat_t, 0, len(parts))
	for index, part := range parts {
		flags := syscall.O_RDONLY | syscall.O_CLOEXEC | syscall.O_NOFOLLOW |
			syscall.O_NONBLOCK
		if index < len(parts)-1 {
			flags |= syscall.O_DIRECTORY
		}
		fd, err := syscall.Openat(fds[len(fds)-1], part, flags, 0)
		if err != nil {
			return nil, fmt.Errorf("line descriptor walk %s: %w", relative, err)
		}
		fds = append(fds, fd)
		var identity syscall.Stat_t
		if err := syscall.Fstat(fd, &identity); err != nil {
			return nil, fmt.Errorf("line descriptor stat %s: %w", relative, err)
		}
		if identity.Dev != rootIdentity.Dev {
			return nil, fmt.Errorf("line document crosses filesystem: %s", relative)
		}
		if index < len(parts)-1 {
			if identity.Mode&syscall.S_IFMT != syscall.S_IFDIR {
				return nil, fmt.Errorf("line path component is not a directory: %s", relative)
			}
		} else if err := ilbRequireBoundedRegular(&identity, maximum); err != nil {
			return nil, fmt.Errorf("line document is not bounded regular: %w", err)
		}
		identities = append(identities, identity)
	}
	finalIndex := len(fds) - 1
	finalFD := fds[finalIndex]
	file := os.NewFile(uintptr(finalFD), relative)
	if file == nil {
		return nil, errors.New("line final descriptor is invalid")
	}
	fds[finalIndex] = -1
	defer file.Close()
	before := identities[len(identities)-1]
	raw, err := io.ReadAll(io.LimitReader(file, int64(maximum)+1))
	if err != nil {
		return nil, fmt.Errorf("line descriptor read: %w", err)
	}
	var after syscall.Stat_t
	if err := syscall.Fstat(finalFD, &after); err != nil {
		return nil, fmt.Errorf("line descriptor post-stat: %w", err)
	}
	if !ilbStableRegularIdentity(&before, &after) || len(raw) < 1 ||
		len(raw) > maximum || int64(len(raw)) != after.Size {
		return nil, errors.New("line document content or descriptor identity drifted")
	}
	if beforePathRevalidation != nil {
		if err := beforePathRevalidation(); err != nil {
			return nil, fmt.Errorf("line capture probe: %w", err)
		}
	}
	if err := ilbVerifyDescriptorChain(
		rootFD, parts, identities, rootIdentity.Dev,
	); err != nil {
		return nil, fmt.Errorf("line path identity substitution: %w", err)
	}
	var rootAfter syscall.Stat_t
	if err := syscall.Fstat(rootFD, &rootAfter); err != nil ||
		rootAfter.Dev != rootIdentity.Dev || rootAfter.Ino != rootIdentity.Ino ||
		rootAfter.Mode != rootIdentity.Mode {
		return nil, errors.New("line root descriptor identity drifted")
	}
	return raw, nil
}

func ilbVerifyDescriptorChain(
	rootFD int,
	parts []string,
	expected []syscall.Stat_t,
	rootDevice uint64,
) error {
	parentFD := rootFD
	opened := make([]int, 0, len(parts))
	defer func() {
		for index := len(opened) - 1; index >= 0; index-- {
			_ = syscall.Close(opened[index])
		}
	}()
	for index, part := range parts {
		flags := syscall.O_RDONLY | syscall.O_CLOEXEC | syscall.O_NOFOLLOW |
			syscall.O_NONBLOCK
		if index < len(parts)-1 {
			flags |= syscall.O_DIRECTORY
		}
		fd, err := syscall.Openat(parentFD, part, flags, 0)
		if err != nil {
			return err
		}
		opened = append(opened, fd)
		var actual syscall.Stat_t
		if err := syscall.Fstat(fd, &actual); err != nil {
			return err
		}
		if actual.Dev != rootDevice || actual.Dev != expected[index].Dev ||
			actual.Ino != expected[index].Ino || actual.Mode != expected[index].Mode {
			return errors.New("descriptor chain identity differs")
		}
		parentFD = fd
	}
	return nil
}

func ilbRequireBoundedRegular(identity *syscall.Stat_t, maximum int) error {
	if identity.Mode&syscall.S_IFMT != syscall.S_IFREG || identity.Size < 1 ||
		identity.Size > int64(maximum) {
		return errors.New("regular descriptor size or type differs")
	}
	return nil
}

func ilbStableRegularIdentity(before, after *syscall.Stat_t) bool {
	return before.Dev == after.Dev && before.Ino == after.Ino &&
		before.Mode == after.Mode && before.Nlink == after.Nlink &&
		before.Size == after.Size && before.Mtim == after.Mtim &&
		before.Ctim == after.Ctim
}

func ilbSafePath(value string) bool {
	if value == "" || len(value) > 256 || strings.HasPrefix(value, "/") ||
		strings.Contains(value, "\\") || !ilbASCII(value) {
		return false
	}
	for _, part := range strings.Split(value, "/") {
		if part == "" || part == "." || part == ".." {
			return false
		}
	}
	return true
}

func ilbASCII(value string) bool {
	for _, character := range value {
		if character < 0x20 || character > 0x7e {
			return false
		}
	}
	return true
}

func ilbRole(class string) string {
	return map[string]string{
		"CANONICAL_PREIMAGE":          "CANONICAL_PREIMAGE_ROW",
		"SECURITY_GRAPH_PROJECTION":   "SECURITY_GRAPH_PROJECTION_ROW",
		"SECURITY_DEPENDENCY_BINDING": "SECURITY_DEPENDENCY_BINDING_ROW",
	}[class]
}

func ilbExactKeys(value map[string]any, keys []string) bool {
	if len(value) != len(keys) {
		return false
	}
	for _, key := range keys {
		if _, ok := value[key]; !ok {
			return false
		}
	}
	return true
}

func ilbMustObject(t *testing.T, raw []byte) map[string]any {
	t.Helper()
	value, err := ilbDecodeJCSValue(raw, ilbMaxInstanceBytes)
	if err != nil {
		t.Fatal(err)
	}
	return value.(map[string]any)
}

func ilbMustCanonical(t *testing.T, value any) []byte {
	t.Helper()
	raw, err := ilbCanonical(value)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func ilbMutateHexField(raw []byte, field string) []byte {
	needle := []byte(`"` + field + `":"`)
	index := bytes.Index(raw, needle)
	if index < 0 {
		return raw
	}
	index += len(needle)
	result := append([]byte(nil), raw...)
	if result[index] == '0' {
		result[index] = '1'
	} else {
		result[index] = '0'
	}
	return result
}

func ilbReplaceNumber(raw []byte, old, replacement string) []byte {
	return bytes.Replace(raw, []byte(old), []byte(replacement), 1)
}

func ilbWrite(t *testing.T, root, relative string, raw []byte) {
	t.Helper()
	target := filepath.Join(root, filepath.FromSlash(relative))
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, raw, 0o644); err != nil {
		t.Fatal(err)
	}
}

func ilbSHA(raw []byte) string {
	digest := sha256.Sum256(raw)
	return hex.EncodeToString(digest[:])
}
