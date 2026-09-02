package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func repositoryRootForTest(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	return root
}

func repositoryLock(t *testing.T) semanticLock {
	t.Helper()
	lock, err := readSemanticLock(
		filepath.Join(
			repositoryRootForTest(t),
			"docs/contracts/surface/text-semantic-input-lock.v1.json",
		),
	)
	if err != nil {
		t.Fatal(err)
	}
	return lock
}

func TestSemanticLockRequiresExactFrozenBytes(t *testing.T) {
	root := repositoryRootForTest(t)
	filename := filepath.Join(root, "docs/contracts/surface/text-semantic-input-lock.v1.json")
	if _, err := readSemanticLock(filename); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filename)
	if err != nil {
		t.Fatal(err)
	}
	for name, mutate := range map[string]func([]byte) []byte{
		"hash": func(candidate []byte) []byte { candidate[100] ^= 1; return candidate },
		"size": func(candidate []byte) []byte { return append(candidate, '\n') },
	} {
		t.Run(name, func(t *testing.T) {
			candidate := mutate(append([]byte(nil), raw...))
			path := filepath.Join(t.TempDir(), "lock.json")
			if err := os.WriteFile(path, candidate, 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := readSemanticLock(path); err == nil {
				t.Fatal("mutated semantic lock accepted")
			}
		})
	}
}

func TestAcquisitionPolicyRejectsRedirectRepresentationAndClaimDrift(t *testing.T) {
	lock := repositoryLock(t)
	specs, err := sourceSpecifications(lock)
	if err != nil {
		t.Fatal(err)
	}
	if len(specs) != 44 {
		t.Fatalf("got %d acquisition sources", len(specs))
	}
	for _, spec := range specs {
		entry := acquisitionEntry{
			Path: spec.Path, RequestURL: spec.RequestURL, Redirects: append([]string{}, spec.Redirects...),
			FinalURL: spec.FinalURL, HTTPStatus: 200, ContentType: spec.ContentType,
			Representation: spec.Representation, ImmutableClaims: append([]string{}, spec.ImmutableClaims...),
			Bytes: spec.Bytes, SHA256: spec.SHA256,
		}
		if err := verifyAcquisitionEntry(entry, spec); err != nil {
			t.Fatalf("valid %s entry rejected: %v", spec.Path, err)
		}
		for name, mutate := range map[string]func(*acquisitionEntry){
			"representation": func(value *acquisitionEntry) { value.Representation = "RAW_HTTP_BODY_MUTATED" },
			"claim":          func(value *acquisitionEntry) { value.ImmutableClaims = append(value.ImmutableClaims, "unbound=claim") },
			"status":         func(value *acquisitionEntry) { value.HTTPStatus = 206 },
		} {
			t.Run(filepath.ToSlash(spec.Path)+"/"+name, func(t *testing.T) {
				candidate := entry
				candidate.Redirects = append([]string{}, entry.Redirects...)
				candidate.ImmutableClaims = append([]string{}, entry.ImmutableClaims...)
				mutate(&candidate)
				if err := verifyAcquisitionEntry(candidate, spec); err == nil {
					t.Fatal("mutated acquisition entry accepted")
				}
			})
		}
		if spec.URLPolicy == "unicode" {
			candidate := entry
			candidate.Redirects = []string{
				"https://example.invalid/Public/17.0.0/ucd/UnicodeData.txt",
			}
			candidate.FinalURL = candidate.Redirects[0]
			if err := verifyAcquisitionEntry(candidate, spec); err == nil {
				t.Fatal("external Unicode redirect accepted")
			}
		}
	}
}

func TestBundleIsReproducibleAndRejectsMutation(t *testing.T) {
	sections := map[string][]byte{
		"alpha": []byte("one\n"),
		"beta":  []byte("two\n"),
	}
	first, err := buildBundle(unicodeMagic, sections)
	if err != nil {
		t.Fatal(err)
	}
	second, err := buildBundle(unicodeMagic, sections)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(first, second) {
		t.Fatal("bundle generation is not reproducible")
	}
	parsed, err := validateBundleBytes(first, unicodeMagic)
	if err != nil || !bytes.Equal(parsed["alpha"], sections["alpha"]) {
		t.Fatalf("generated bundle did not validate: %v", err)
	}
	mutated := append([]byte(nil), first...)
	offset := binary.LittleEndian.Uint64(mutated[bundleHeader+16 : bundleHeader+24])
	mutated[offset] ^= 1
	if _, err := validateBundleBytes(mutated, unicodeMagic); err == nil {
		t.Fatal("mutated bundle accepted")
	}
	wrongMagic := append([]byte(nil), first...)
	wrongMagic[0] ^= 1
	if _, err := validateBundleBytes(wrongMagic, unicodeMagic); err == nil {
		t.Fatal("wrong bundle magic accepted")
	}
}

func TestUnicodeCompactionPreservesSemanticMissingRows(t *testing.T) {
	raw := []byte("# header\n# @missing: 0000..10FFFF; Other\n0041..005A ; Latin # comment\n")
	compacted, err := compactUnicodeSource("Scripts.txt", raw)
	if err != nil {
		t.Fatal(err)
	}
	if string(compacted) != "@missing;0000..10FFFF;Other\n0041..005A;Latin\n" {
		t.Fatalf("unexpected compact form %q", compacted)
	}
	for name, candidate := range map[string][]byte{
		"CR":        []byte("0041;Latin\r\n"),
		"range":     []byte("110000;Latin\n"),
		"duplicate": []byte("0041;Latin\n0041;Latin\n"),
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := compactUnicodeSource("Scripts.txt", candidate); err == nil {
				t.Fatal("malformed Unicode input accepted")
			}
		})
	}
}

func TestArchiveInspectionRejectsTraversalAndPrefixEscape(t *testing.T) {
	valid := gzipTar(
		t,
		[]tarFixture{
			{name: "source-v1/", kind: tar.TypeDir},
			{name: "source-v1/file.txt", data: []byte("content")},
		},
	)
	inventory, extracted, err := inspectGzipTar(
		valid,
		"source-v1/",
		2,
		map[string]byteIdentity{
			"file.txt": {Path: "file.txt", Bytes: 7, SHA256: digestHex([]byte("content"))},
		},
	)
	if err != nil || string(extracted["file.txt"]) != "content" {
		t.Fatalf("valid archive rejected: %v", err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(inventory, &decoded); err != nil ||
		decoded["schema"] != "tetra.surface.text-tar-inventory.v1" {
		t.Fatalf("invalid archive inventory: %v", err)
	}
	for name, fixture := range map[string][]tarFixture{
		"traversal": {{name: "../escape", data: []byte("x")}},
		"prefix":    {{name: "other/file", data: []byte("x")}},
		"symlink":   {{name: "source-v1/link", kind: tar.TypeSymlink, link: "../../escape"}},
	} {
		t.Run(name, func(t *testing.T) {
			if _, _, err := inspectGzipTar(gzipTar(t, fixture), "source-v1/", 0, nil); err == nil {
				t.Fatal("unsafe archive accepted")
			}
		})
	}
}

type tarFixture struct {
	name string
	kind byte
	data []byte
	link string
}

func gzipTar(t *testing.T, fixtures []tarFixture) []byte {
	t.Helper()
	var output bytes.Buffer
	gzipWriter := gzip.NewWriter(&output)
	tarWriter := tar.NewWriter(gzipWriter)
	for _, fixture := range fixtures {
		kind := fixture.kind
		if kind == 0 {
			kind = tar.TypeReg
		}
		header := &tar.Header{
			Name:     fixture.name,
			Typeflag: kind,
			Mode:     0o644,
			Size:     int64(len(fixture.data)),
			Linkname: fixture.link,
		}
		if kind == tar.TypeDir || kind == tar.TypeSymlink {
			header.Size = 0
		}
		if err := tarWriter.WriteHeader(header); err != nil {
			t.Fatal(err)
		}
		if len(fixture.data) != 0 {
			if _, err := tarWriter.Write(fixture.data); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := tarWriter.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gzipWriter.Close(); err != nil {
		t.Fatal(err)
	}
	return output.Bytes()
}

func TestFontProfileRejectsMalformedFontAndSubtables(t *testing.T) {
	if _, _, err := validatePinnedFont(make([]byte, fontBytes), semanticLock{}); err == nil {
		t.Fatal("malformed pinned font accepted")
	}
	if _, _, err := cmapMappingCount([]byte{0, 13}, 13); err == nil {
		t.Fatal("unlisted cmap format accepted")
	}
	format12 := make([]byte, 28)
	binary.BigEndian.PutUint16(format12[0:2], 12)
	binary.BigEndian.PutUint32(format12[4:8], uint32(len(format12)))
	binary.BigEndian.PutUint32(format12[12:16], 1)
	binary.BigEndian.PutUint32(format12[16:20], 0x42)
	binary.BigEndian.PutUint32(format12[20:24], 0x41)
	if _, _, err := cmapMappingCount(format12, 12); err == nil {
		t.Fatal("reversed cmap range accepted")
	}
	if safeArchiveLink("font/", "font/link", "../../outside", true) {
		t.Fatal("escaping font link accepted")
	}
}

func TestClosedLayoutGrammarRejectsUnlistedFormsAndBadIndices(t *testing.T) {
	for _, allowed := range []struct {
		kind               string
		lookupType, format uint16
	}{
		{"GSUB", 1, 1}, {"GSUB", 1, 2}, {"GSUB", 3, 1}, {"GSUB", 4, 1}, {"GSUB", 6, 2},
		{"GPOS", 2, 2}, {"GPOS", 4, 1}, {"GPOS", 5, 1}, {"GPOS", 6, 1},
	} {
		if !allowedLayoutFormat(allowed.kind, allowed.lookupType, allowed.format) {
			t.Fatalf(
				"listed %s lookup %d format %d rejected",
				allowed.kind,
				allowed.lookupType,
				allowed.format,
			)
		}
	}
	for _, rejected := range []struct {
		kind               string
		lookupType, format uint16
	}{
		{"GSUB", 1, 3}, {"GSUB", 2, 1}, {"GSUB", 6, 1},
		{"GPOS", 2, 1}, {"GPOS", 3, 1}, {"GPOS", 6, 2},
		{"UNKNOWN", 2, 2},
	} {
		if allowedLayoutFormat(rejected.kind, rejected.lookupType, rejected.format) {
			t.Fatalf(
				"unlisted %s lookup %d format %d accepted",
				rejected.kind,
				rejected.lookupType,
				rejected.format,
			)
		}
	}

	classDef := make([]byte, 16)
	binary.BigEndian.PutUint16(classDef[0:2], 2)
	binary.BigEndian.PutUint16(classDef[2:4], 2)
	binary.BigEndian.PutUint16(classDef[4:6], 10)
	binary.BigEndian.PutUint16(classDef[6:8], 20)
	binary.BigEndian.PutUint16(classDef[8:10], 1)
	binary.BigEndian.PutUint16(classDef[10:12], 20)
	binary.BigEndian.PutUint16(classDef[12:14], 30)
	binary.BigEndian.PutUint16(classDef[14:16], 2)
	if _, err := parseClassDef2(classDef, 0, 4); err == nil {
		t.Fatal("overlapping ClassDef ranges accepted")
	}

	langSys := make([]byte, 10)
	binary.BigEndian.PutUint16(langSys[2:4], 0xffff)
	binary.BigEndian.PutUint16(langSys[4:6], 2)
	binary.BigEndian.PutUint16(langSys[6:8], 3)
	binary.BigEndian.PutUint16(langSys[8:10], 3)
	if _, err := parseLangSys(langSys, 0, 8); err == nil {
		t.Fatal("duplicate LangSys feature indices accepted")
	}
}

func TestContractGenerationIsAuthorityBoundAndRuntimeIndependent(t *testing.T) {
	root := repositoryRootForTest(t)
	textDocument, err := os.ReadFile(filepath.Join(root, textArchitecturePath))
	if err != nil {
		t.Fatal(err)
	}
	webDocument, err := os.ReadFile(filepath.Join(root, webArchitecturePath))
	if err != nil {
		t.Fatal(err)
	}
	textPreimage, err := extractPreimage(textDocument, textPreimageSelector)
	if err != nil {
		t.Fatal(err)
	}
	successorDocument, err := os.ReadFile(filepath.Join(root, digestSuccessorPath))
	if err != nil {
		t.Fatal(err)
	}
	textPreimage, err = projectTextPreimage(textPreimage, successorDocument)
	if err != nil {
		t.Fatal(err)
	}
	webPreimage, err := extractPreimage(webDocument, webPreimageSelector)
	if err != nil {
		t.Fatal(err)
	}
	physical, web, a11, runtimeSource, err := buildContractOutputs(
		semanticLock{},
		verifiedInputs{TextPreimage: textPreimage, WebPreimage: webPreimage},
	)
	if err != nil {
		t.Fatal(err)
	}
	for name, raw := range map[string][]byte{"physical": physical, "web": web, "a11": a11} {
		var value any
		if err := json.Unmarshal(raw, &value); err != nil {
			t.Fatalf("%s output is invalid JSON: %v", name, err)
		}
		canonical, err := canonicalJSON(value)
		if err != nil || !bytes.Equal(raw, canonical) {
			t.Fatalf("%s output is not canonical: %v", name, err)
		}
	}
	lower := strings.ToLower(string(runtimeSource))
	for _, forbidden := range []string{"harfbuzz", "freetype", "fontconfig", "pango", "icu", "dlopen", "cgo", "/usr/share/fonts"} {
		if strings.Contains(lower, forbidden) {
			t.Fatalf("runtime source contains forbidden dependency %q", forbidden)
		}
	}
	mutated := append([]byte(nil), textPreimage...)
	mutated[len(mutated)/2] ^= 1
	if _, _, _, _, err := buildContractOutputs(semanticLock{}, verifiedInputs{TextPreimage: mutated, WebPreimage: webPreimage}); err == nil {
		t.Fatal("mutated canonical preimage accepted")
	}
}

func TestContractGenerationRejectsUnprojectedTextAuthority(t *testing.T) {
	const active = "e8f4b5e4a01b474e1cd6a7c264a3dd5bc0bd7af54e0ccf25ea5e4851b29fbda0"
	if textProfileSHA != active {
		t.Fatalf("text profile digest = %s, want V63 %s", textProfileSHA, active)
	}
	root := repositoryRootForTest(t)
	textDocument, err := os.ReadFile(filepath.Join(root, textArchitecturePath))
	if err != nil {
		t.Fatal(err)
	}
	webDocument, err := os.ReadFile(filepath.Join(root, webArchitecturePath))
	if err != nil {
		t.Fatal(err)
	}
	textPreimage, err := extractPreimage(textDocument, textPreimageSelector)
	if err != nil {
		t.Fatal(err)
	}
	webPreimage, err := extractPreimage(webDocument, webPreimageSelector)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, _, _, err := buildContractOutputs(semanticLock{}, verifiedInputs{
		TextPreimage: textPreimage,
		WebPreimage:  webPreimage,
	}); err == nil {
		t.Fatal("unprojected predecessor text authority was accepted as active")
	}
	successorDocument, err := os.ReadFile(filepath.Join(root, digestSuccessorPath))
	if err != nil {
		t.Fatal(err)
	}
	projected, err := projectTextPreimage(textPreimage, successorDocument)
	if err != nil {
		t.Fatal(err)
	}
	if digestHex(projected) != active {
		t.Fatalf("projected text profile digest = %s, want %s", digestHex(projected), active)
	}
	if _, err := projectTextPreimage(projected, successorDocument); err == nil {
		t.Fatal("already projected text authority was accepted as a source preimage")
	}
	mutatedSuccessor := append([]byte(nil), successorDocument...)
	mutatedSuccessor[len(mutatedSuccessor)-1] ^= 1
	if _, err := projectTextPreimage(textPreimage, mutatedSuccessor); err == nil {
		t.Fatal("mutated digest successor authority was accepted")
	}
}

func TestPathSafetyRejectsAliases(t *testing.T) {
	root := t.TempDir()
	if _, err := safeJoin(root, "../escape"); err == nil {
		t.Fatal("parent traversal accepted")
	}
	if _, err := safeJoin(root, "/absolute"); err == nil {
		t.Fatal("absolute path accepted")
	}
	if _, err := safeJoin(root, "valid/path"); err != nil {
		t.Fatal(err)
	}
}
