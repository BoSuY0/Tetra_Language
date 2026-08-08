package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"syscall"
	"testing"
)

type authorityLineLeaseObservingWriter struct {
	root      string
	buffer    bytes.Buffer
	tokenBusy bool
	rootBusy  bool
	err       error
}

func (writer *authorityLineLeaseObservingWriter) Write(raw []byte) (int, error) {
	if writer.err == nil {
		writer.tokenBusy, writer.rootBusy, writer.err =
			probeAuthorityLineExclusiveLeases(writer.root)
	}
	return writer.buffer.Write(raw)
}

func probeAuthorityLineExclusiveLeases(rootPath string) (bool, bool, error) {
	tokenPath := filepath.Join(
		rootPath,
		filepath.FromSlash(authorityLinePublicationLockPath),
	)
	token, err := os.OpenFile(tokenPath, os.O_RDONLY, 0)
	if err != nil {
		return false, false, err
	}
	defer token.Close()
	tokenErr := syscall.Flock(int(token.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	tokenBusy := tokenErr != nil
	if tokenErr == nil {
		_ = syscall.Flock(int(token.Fd()), syscall.LOCK_UN)
	}
	root, err := os.Open(rootPath)
	if err != nil {
		return false, false, err
	}
	defer root.Close()
	rootErr := syscall.Flock(int(root.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	rootBusy := rootErr != nil
	if rootErr == nil {
		_ = syscall.Flock(int(root.Fd()), syscall.LOCK_UN)
	}
	return tokenBusy, rootBusy, nil
}

func TestStrictAuthorityLineBindingSchemaActivatesFailClosed(t *testing.T) {
	dir := t.TempDir()
	installAuthorityLineSchemaFixture(t, dir)
	writeFile(t, dir, "fixture/guide.md", "short\n")

	var stdout, stderr bytes.Buffer
	exitCode := runLineLength(
		[]string{"--root", "fixture", "--max", "100", "--strict"},
		&stdout,
		&stderr,
		dir,
	)
	if exitCode != 1 || !strings.Contains(stderr.String(), "binding instance") {
		t.Fatalf("missing instance did not fail closed: exit=%d stderr=%q",
			exitCode, stderr.String())
	}
}

func TestStrictAuthorityLineBindingSchemaAbsenceFailsClosed(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, authorityLinePublicationLockPath,
		authorityLinePublicationLockBytes)
	writeFile(t, dir, "fixture/guide.md", "short\n")

	var stdout, stderr bytes.Buffer
	exitCode := runLineLength(
		[]string{"--root", "fixture", "--max", "100", "--strict"},
		&stdout,
		&stderr,
		dir,
	)
	if exitCode != 1 || !strings.Contains(stderr.String(), "authority line schema") {
		t.Fatalf("missing schema did not fail closed: exit=%d stderr=%q",
			exitCode, stderr.String())
	}
}

func TestStrictAuthorityLineBindingRejectsNFDDocument(t *testing.T) {
	dir := t.TempDir()
	path := "fixture/architecture/example_v1.md"
	selector := "schema=tetra.test.authority.v1"
	bound := "payload=" + strings.Repeat("x", 104)
	document := "# e\u0301\n\n```text\n" + selector + "\n" + bound + "\n```\n"
	writeFile(t, dir, path, document)
	projection := installAuthorityLineBindingFixture(
		t, dir, path, selector, document, bound, 5,
	)
	prior := compiledAuthorityLineBindingProjection
	compiledAuthorityLineBindingProjection = projection
	t.Cleanup(func() { compiledAuthorityLineBindingProjection = prior })

	var stdout, stderr bytes.Buffer
	exitCode := runLineLength(
		[]string{"--root", "fixture", "--max", "100", "--strict"},
		&stdout,
		&stderr,
		dir,
	)
	if exitCode != 1 || !strings.Contains(stderr.String(), "NFC") {
		t.Fatalf("NFD document did not fail closed: exit=%d stderr=%q",
			exitCode, stderr.String())
	}
}

func TestAuthorityLineJCSPrintableASCIIIsNotHTMLEscaped(t *testing.T) {
	raw, err := marshalAuthorityLineJCS(map[string]any{
		"selector": `a<>&"\\z`,
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []byte(`{"selector":"a<>&\"\\\\z"}`)
	if !bytes.Equal(raw, want) {
		t.Fatalf("ASCII JCS = %q, want %q", raw, want)
	}
}

func TestAuthorityLineRawScanRejectsBindingLimitDuringConstruction(t *testing.T) {
	path := "fixture/architecture/example_v1.md"
	selector := "schema=tetra.test.authority.v1"
	entry := authorityRegistryLineEntry{
		AuthorityClass: "CANONICAL_PREIMAGE",
		EntryIDSHA256:  deriveAuthorityLineEntryID(path, []string{selector}),
		FenceInfo:      "text",
		Lifecycle:      "LIVE_REQUIRED",
		Path:           path,
		SelectorLines:  []string{selector},
	}
	rows := make([]string, maxAuthorityLineBindings+1)
	for index := range rows {
		rows[index] = strings.Repeat("x", 101)
	}
	raw := []byte("```text\n" + selector + "\n" +
		strings.Join(rows, "\n") + "\n```\n")
	_, _, err := scanAuthorityLineRawDocument(path, raw, []authorityRegistryLineEntry{entry}, 100)
	if err == nil || !strings.Contains(err.Error(), "binding limit") {
		t.Fatalf("binding limit+1 did not reject during scan: %v", err)
	}
}

func TestAuthorityLineReplayRejectsDocumentLimitBeforeFileReads(t *testing.T) {
	entries := make(map[string]authorityRegistryLineEntry, maxAuthorityLineDocuments+1)
	for index := 0; index <= maxAuthorityLineDocuments; index++ {
		path := fmt.Sprintf("fixture/architecture/p%02d.md", index)
		selector := fmt.Sprintf("schema=tetra.test.p%02d.v1", index)
		entry := authorityRegistryLineEntry{
			AuthorityClass: "CANONICAL_PREIMAGE",
			EntryIDSHA256:  deriveAuthorityLineEntryID(path, []string{selector}),
			FenceInfo:      "text",
			Lifecycle:      "LIVE_REQUIRED",
			Path:           path,
			SelectorLines:  []string{selector},
		}
		entries[entry.EntryIDSHA256] = entry
	}
	_, _, _, err := reconstructAuthorityLineBindings(t.TempDir(), entries, 100)
	if err == nil || !strings.Contains(err.Error(), "document limit") {
		t.Fatalf("document limit+1 reached filesystem reads: %v", err)
	}
}

func TestAuthorityLineRegistryRejectsEntryLimitBeforeTraversal(t *testing.T) {
	registry := authorityRegistryLineProjection{
		RegistryGeneration: "3",
		Entries: make(
			[]authorityRegistryLineEntry,
			maxAuthorityLineRegistryRows+1,
		),
	}
	raw, err := json.Marshal(registry)
	if err != nil {
		t.Fatal(err)
	}
	_, err = loadAuthorityLineRegistryEntries(raw)
	if err == nil || !strings.Contains(err.Error(), "entry limit") {
		t.Fatalf("registry entry limit+1 reached traversal: %v", err)
	}
}

func TestAuthorityLineInstanceRejectsAggregateBytesDuringValidation(t *testing.T) {
	documents := make([]authorityLineBindingDocument, 9)
	bindings := make([]authorityLineBinding, 9)
	for index := range documents {
		path := fmt.Sprintf("fixture/architecture/p%02d.md", index)
		digest := strings.Repeat("a", 64)
		documents[index] = authorityLineBindingDocument{
			Path: path, DocumentSHA256: digest,
			DocumentBytes: maxAuthorityLineDocumentBytes,
			LineCount:     1, BindingCount: 1,
		}
		bindings[index] = authorityLineBinding{
			Path: path, DocumentSHA256: digest,
			AuthorityEntryIDSHA256: strings.Repeat("b", 64),
			SelectorLines:          []string{"schema=tetra.test.v1"},
			LineNumber:             1, VisibleCodePoints: 101,
			LineSHA256LF: strings.Repeat("c", 64),
			ContentRole:  authorityLineCanonicalRole,
		}
	}
	instance := authorityLineBindingInstance{
		Schema: authorityLineBindingSchema, ContractVersion: 1,
		RegistryGeneration: 3,
		AuthorityRegistryBinding: authorityLineFileBinding{
			Path:   authorityLineBindingRegistryPath,
			SHA256: strings.Repeat("d", 64),
		},
		SchemaBinding: authorityLineFileBinding{
			Path:   authorityLineBindingSchemaPath,
			SHA256: strings.Repeat("e", 64),
		},
		MaxVisibleCodePoints: 100,
		DocumentCount:        len(documents), BindingCount: len(bindings),
		Documents: documents, Bindings: bindings,
	}
	err := validateAuthorityLineInstance(instance, 100)
	if err == nil || !strings.Contains(err.Error(), "aggregate document bytes") {
		t.Fatalf("aggregate byte limit+1 reached later validation: %v", err)
	}
}

func TestStrictAuthorityLineBindingIsExactAndDisablesBroadFallbacks(t *testing.T) {
	dir := t.TempDir()
	documentPath := "fixture/architecture/example_v1.md"
	selector := "schema=tetra.test.authority.v1"
	bound := "payload=" + strings.Repeat("x", 104)
	siblingURL := "https://example.com/" + strings.Repeat("u", 100)
	document := "# Example\n\n```text\n" + selector + "\n" + bound +
		"\n```\n" + siblingURL + "\n"
	writeFile(t, dir, documentPath, document)
	projection := installAuthorityLineBindingFixture(
		t, dir, documentPath, selector, document, bound, 5,
	)
	prior := compiledAuthorityLineBindingProjection
	compiledAuthorityLineBindingProjection = projection
	t.Cleanup(func() { compiledAuthorityLineBindingProjection = prior })

	var stdout, stderr bytes.Buffer
	exitCode := runLineLength(
		[]string{"--root", "fixture", "--max", "100", "--strict"},
		&stdout,
		&stderr,
		dir,
	)
	if exitCode != 1 || !strings.Contains(stderr.String(), "unbound") {
		t.Fatalf("broad URL fallback survived: exit=%d stderr=%q",
			exitCode, stderr.String())
	}
	if strings.Contains(stderr.String(), documentPath+":5:") {
		t.Fatalf("exact bound row was not exempted: %s", stderr.String())
	}
}

func TestStrictAuthorityLineBindingRejectsDocumentAndProjectionDrift(t *testing.T) {
	for _, mutation := range []string{"document", "projection"} {
		t.Run(mutation, func(t *testing.T) {
			dir := t.TempDir()
			path := "fixture/architecture/example_v1.md"
			selector := "schema=tetra.test.authority.v1"
			bound := strings.Repeat("x", 110)
			document := "```text\n" + selector + "\n" + bound + "\n```\n"
			writeFile(t, dir, path, document)
			projection := installAuthorityLineBindingFixture(
				t, dir, path, selector, document, bound, 3,
			)
			if mutation == "document" {
				writeFile(t, dir, path, "\n"+document)
			} else {
				projection.Bindings[0].LineNumber++
			}
			prior := compiledAuthorityLineBindingProjection
			compiledAuthorityLineBindingProjection = projection
			t.Cleanup(func() { compiledAuthorityLineBindingProjection = prior })

			var stdout, stderr bytes.Buffer
			exitCode := runLineLength(
				[]string{"--root", "fixture", "--max", "100", "--strict"},
				&stdout,
				&stderr,
				dir,
			)
			if exitCode != 1 || !strings.Contains(stderr.String(), "authority line") {
				t.Fatalf("%s drift did not fail closed: exit=%d stderr=%q",
					mutation, exitCode, stderr.String())
			}
		})
	}
}

func TestStrictAuthorityLineBindingMutationMatrix(t *testing.T) {
	mutations := map[string]func(*testing.T, string, string){
		"instance terminal LF": func(t *testing.T, root, _ string) {
			path := filepath.Join(root, filepath.FromSlash(authorityLineBindingInstancePath))
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			writeBytes(t, root, authorityLineBindingInstancePath, append(raw, '\n'))
		},
		"instance duplicate key": func(t *testing.T, root, _ string) {
			path := filepath.Join(root, filepath.FromSlash(authorityLineBindingInstancePath))
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			raw = bytes.Replace(raw, []byte(`"schema":`),
				[]byte(`"schema":"substituted","schema":`), 1)
			writeBytes(t, root, authorityLineBindingInstancePath, raw)
		},
		"instance role": func(t *testing.T, root, _ string) {
			path := filepath.Join(root, filepath.FromSlash(authorityLineBindingInstancePath))
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			raw = bytes.Replace(raw, []byte(authorityLineCanonicalRole),
				[]byte(authorityLineGraphRole), 1)
			writeBytes(t, root, authorityLineBindingInstancePath, raw)
		},
		"schema byte": func(t *testing.T, root, _ string) {
			path := filepath.Join(root, filepath.FromSlash(authorityLineBindingSchemaPath))
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			raw = append([]byte(nil), raw...)
			raw[len(raw)-1] ^= 1
			writeBytes(t, root, authorityLineBindingSchemaPath, raw)
		},
		"registry entry id": func(t *testing.T, root, _ string) {
			path := filepath.Join(root, filepath.FromSlash(authorityLineBindingRegistryPath))
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			needle := []byte(`"entry_id_sha256":"`)
			index := bytes.Index(raw, needle) + len(needle)
			if index < len(needle) {
				t.Fatal("entry ID field absent")
			}
			raw = append([]byte(nil), raw...)
			raw[index] ^= 1
			writeBytes(t, root, authorityLineBindingRegistryPath, raw)
		},
		"document before": func(t *testing.T, root, documentPath string) {
			path := filepath.Join(root, filepath.FromSlash(documentPath))
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			writeBytes(t, root, documentPath, append([]byte("before\n"), raw...))
		},
		"document inside": func(t *testing.T, root, documentPath string) {
			path := filepath.Join(root, filepath.FromSlash(documentPath))
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			raw = bytes.Replace(raw, []byte("xxxxxxxx"), []byte("xxxxxxxy"), 1)
			writeBytes(t, root, documentPath, raw)
		},
		"document CR": func(t *testing.T, root, documentPath string) {
			path := filepath.Join(root, filepath.FromSlash(documentPath))
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			raw = bytes.Replace(raw, []byte("\n"), []byte("\r\n"), 1)
			writeBytes(t, root, documentPath, raw)
		},
		"unbound long sibling": func(t *testing.T, root, documentPath string) {
			path := filepath.Join(root, filepath.FromSlash(documentPath))
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			raw = append(raw, []byte(strings.Repeat("z", 101)+"\n")...)
			writeBytes(t, root, documentPath, raw)
		},
	}
	for name, mutate := range mutations {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			documentPath := "fixture/architecture/example_v1.md"
			selector := "schema=tetra.test.authority.v1"
			bound := strings.Repeat("x", 110)
			document := "```text\n" + selector + "\n" + bound + "\n```\n"
			writeFile(t, dir, documentPath, document)
			projection := installAuthorityLineBindingFixture(
				t, dir, documentPath, selector, document, bound, 3,
			)
			mutate(t, dir, documentPath)
			prior := compiledAuthorityLineBindingProjection
			compiledAuthorityLineBindingProjection = projection
			t.Cleanup(func() { compiledAuthorityLineBindingProjection = prior })
			var stdout, stderr bytes.Buffer
			exitCode := runLineLength(
				[]string{"--root", "fixture", "--max", "100", "--strict"},
				&stdout, &stderr, dir,
			)
			if exitCode != 1 || !strings.Contains(stderr.String(), "authority line") {
				t.Fatalf("mutation was not rejected: exit=%d stderr=%q",
					exitCode, stderr.String())
			}
		})
	}
}

func TestAuthorityLineBindingClosedCaps(t *testing.T) {
	if maxAuthorityLineBindings != 2_048 || maxAuthorityLineDocuments != 64 ||
		maxAuthorityLineInstanceBytes != 4_194_304 ||
		maxAuthorityLineDocumentBytes != 8_388_608 {
		t.Fatal("line-binding v1 caps drifted")
	}
	instance := authorityLineBindingInstance{
		Schema: authorityLineBindingSchema, ContractVersion: 1,
		RegistryGeneration: 3, MaxVisibleCodePoints: 100,
		AuthorityRegistryBinding: authorityLineFileBinding{
			Path: authorityLineBindingRegistryPath, SHA256: strings.Repeat("1", 64),
		},
		SchemaBinding: authorityLineFileBinding{
			Path: authorityLineBindingSchemaPath, SHA256: strings.Repeat("2", 64),
		},
		DocumentCount: 1, BindingCount: maxAuthorityLineBindings + 1,
		Documents: []authorityLineBindingDocument{{
			Path: "fixture/a.md", DocumentSHA256: strings.Repeat("3", 64),
			DocumentBytes: 1, LineCount: 1,
			BindingCount: maxAuthorityLineBindings + 1,
		}},
		Bindings: make([]authorityLineBinding, maxAuthorityLineBindings+1),
	}
	if err := validateAuthorityLineInstance(instance, 100); err == nil {
		t.Fatal("binding limit plus one was accepted")
	}
}

func TestAuthorityLineRestrictedNPSSProfileAndMutationWitnesses(t *testing.T) {
	dir := t.TempDir()
	raw := installAuthorityLineSchemaFixture(t, dir)
	profile, err := validateAuthorityLineSchema(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(profile.Ranges) != authorityLineNormalizationRanges {
		t.Fatalf("normalization ranges = %d", len(profile.Ranges))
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
			if err := profile.validateDocument([]byte(text), name); err == nil {
				t.Fatal("restricted-NPSS mutation was accepted")
			}
		})
	}
	accepted := "2" + strings.Repeat("\u0308", 30) + "\n"
	if err := profile.validateDocument([]byte(accepted), "nonstarter-30"); err != nil {
		t.Fatalf("exactly 30 nonstarters rejected: %v", err)
	}

	var schema map[string]json.RawMessage
	if err := json.Unmarshal(raw, &schema); err != nil {
		t.Fatal(err)
	}
	var profileValue map[string]any
	if err := json.Unmarshal(
		schema["x-tetra-normalization-profile"], &profileValue,
	); err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{
		"excluded_scalar_count", "range_sha256",
	} {
		candidate := make(map[string]any, len(profileValue))
		for key, value := range profileValue {
			candidate[key] = value
		}
		candidate[field] = strings.Repeat("0", 64)
		mutated, err := json.Marshal(candidate)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := parseAuthorityLineNormalization(mutated); err == nil {
			t.Fatalf("normalization provenance mutation accepted: %s", field)
		}
	}
	candidateRaw, err := json.Marshal(profileValue)
	if err != nil {
		t.Fatal(err)
	}
	var sourceLock map[string]any
	if err := json.Unmarshal(candidateRaw, &sourceLock); err != nil {
		t.Fatal(err)
	}
	sourceLock["go_normalizer"].(map[string]any)["zip_sha256"] = strings.Repeat("0", 64)
	mutated, err := json.Marshal(sourceLock)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := parseAuthorityLineNormalization(mutated); err == nil {
		t.Fatal("normalization nested source-lock mutation accepted")
	}
}

func TestAuthorityLinePublicationLockIsHeldAcrossVerdict(t *testing.T) {
	dir, _, projection := installAuthorityLineSuccessfulFixture(t)
	priorProjection := compiledAuthorityLineBindingProjection
	compiledAuthorityLineBindingProjection = projection
	t.Cleanup(func() { compiledAuthorityLineBindingProjection = priorProjection })
	observedBusy := false
	rootObservedBusy := false
	priorHook := authorityLineTestAtVerdict
	authorityLineTestAtVerdict = func() {
		var err error
		observedBusy, rootObservedBusy, err =
			probeAuthorityLineExclusiveLeases(dir)
		if err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() { authorityLineTestAtVerdict = priorHook })
	stdout := &authorityLineLeaseObservingWriter{root: dir}
	var stderr bytes.Buffer
	exitCode := runLineLength(
		[]string{"--root", "fixture", "--max", "100", "--strict"},
		stdout, &stderr, dir,
	)
	if exitCode != 0 || !observedBusy || !rootObservedBusy ||
		!stdout.tokenBusy || !stdout.rootBusy || stdout.err != nil {
		t.Fatalf(
			"dual lease not retained: exit=%d verdict=(%t,%t) "+
				"output=(%t,%t,%v) stderr=%q",
			exitCode, observedBusy, rootObservedBusy, stdout.tokenBusy,
			stdout.rootBusy, stdout.err, stderr.String(),
		)
	}
}

func TestAuthorityLineIdentityUsesSharedUnsignedTimeDomain(t *testing.T) {
	valid := syscall.Stat_t{}
	valid.Mtim.Sec = 0
	valid.Mtim.Nsec = 999_999_999
	valid.Ctim.Sec = 0
	valid.Ctim.Nsec = 0
	identity, err := authorityLineIdentity(valid)
	if err != nil || identity.MtimeSec != 0 ||
		identity.MtimeNsec != 999_999_999 {
		t.Fatalf("valid epoch boundary rejected: identity=%#v err=%v", identity, err)
	}
	for name, mutate := range map[string]func(*syscall.Stat_t){
		"pre-epoch":           func(row *syscall.Stat_t) { row.Mtim.Sec = -1 },
		"negative-nanosecond": func(row *syscall.Stat_t) { row.Mtim.Nsec = -1 },
		"large-nanosecond":    func(row *syscall.Stat_t) { row.Ctim.Nsec = 1_000_000_000 },
	} {
		t.Run(name, func(t *testing.T) {
			candidate := valid
			mutate(&candidate)
			if _, err := authorityLineIdentity(candidate); err == nil ||
				!strings.Contains(err.Error(), "AUTHORITY_TIME_DOMAIN_UNREPRESENTABLE") {
				t.Fatalf("unrepresentable time accepted: %#v err=%v", candidate, err)
			}
		})
	}
}

func TestAuthorityLineTransactionAccumulatorUsesCombinedUniqueBudget(t *testing.T) {
	limits := authorityLineTransactionLimits{Files: 2, Bytes: 3}
	accumulator, err := newAuthorityLineTransactionAccumulator(limits, nil)
	if err != nil {
		t.Fatal(err)
	}
	first := authorityLineCapture{
		Path: "a", Raw: []byte("aa"), SHA256: sha256Hex([]byte("aa")),
	}
	maximum, err := accumulator.maximumFor(first.Path, 8)
	if err != nil || maximum != 3 {
		t.Fatalf("initial remaining budget = %d, %v; want 3", maximum, err)
	}
	if err := accumulator.add(first); err != nil {
		t.Fatal(err)
	}
	if err := accumulator.add(first); err != nil {
		t.Fatalf("exact overlap consumed budget: %v", err)
	}
	second := authorityLineCapture{
		Path: "b", Raw: []byte("b"), SHA256: sha256Hex([]byte("b")),
	}
	maximum, err = accumulator.maximumFor(second.Path, 8)
	if err != nil || maximum != 1 {
		t.Fatalf("remaining budget = %d, %v; want 1", maximum, err)
	}
	if err := accumulator.add(second); err != nil {
		t.Fatal(err)
	}
	if _, err := accumulator.maximumFor("c", 8); err == nil ||
		!strings.Contains(err.Error(), "file count") {
		t.Fatalf("combined count cap plus one accepted: %v", err)
	}

	byteAccumulator, err := newAuthorityLineTransactionAccumulator(
		authorityLineTransactionLimits{Files: 3, Bytes: 2},
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	if err := byteAccumulator.add(first); err != nil {
		t.Fatal(err)
	}
	maximum, err = byteAccumulator.maximumFor("b", 8)
	if err != nil || maximum != 0 {
		t.Fatalf("exhausted byte budget = %d, %v; want zero", maximum, err)
	}
	if err := byteAccumulator.add(second); err == nil ||
		!strings.Contains(err.Error(), "bytes") {
		t.Fatalf("combined byte cap plus one accepted: %v", err)
	}
}

func TestAuthorityLineCombinedBudgetGatesDisjointInventoryBeforeRead(t *testing.T) {
	for _, mode := range []string{"rows", "bytes"} {
		t.Run(mode, func(t *testing.T) {
			dir, documentPath, projection := installAuthorityLineSuccessfulFixture(t)
			priorProjection := compiledAuthorityLineBindingProjection
			compiledAuthorityLineBindingProjection = projection
			t.Cleanup(func() {
				compiledAuthorityLineBindingProjection = priorProjection
			})
			authorityPaths := []string{
				authorityLinePublicationLockPath,
				authorityLineBindingSchemaPath,
				authorityLineGoModPath,
				authorityLineGoSumPath,
				authorityLineBindingInstancePath,
				authorityLineBindingRegistryPath,
				exactFixtureSchemaPath,
				exactFixtureInstancePath,
				machineArtifactSchemaPath,
				machineArtifactInstancePath,
				documentPath,
			}
			authorityBytes := 0
			for _, relative := range authorityPaths {
				metadata, err := os.Stat(filepath.Join(dir, filepath.FromSlash(relative)))
				if err != nil {
					t.Fatal(err)
				}
				authorityBytes += int(metadata.Size())
			}
			priorLimits := authorityLineDefaultTransactionLimits
			limits := authorityLineTransactionLimits{
				Files: len(authorityPaths),
				Bytes: authorityBytes,
			}
			authorityLineDefaultTransactionLimits = limits
			t.Cleanup(func() { authorityLineDefaultTransactionLimits = priorLimits })
			var stdout, stderr bytes.Buffer
			if exitCode := runLineLength(
				[]string{"--root", "fixture", "--max", "100", "--strict"},
				&stdout,
				&stderr,
				dir,
			); exitCode != 0 {
				t.Fatalf("exact combined cap rejected: %d %q", exitCode, stderr.String())
			}
			writeFile(t, dir, "fixture/extra.md", "x")
			if mode == "rows" {
				authorityLineDefaultTransactionLimits.Bytes++
			} else {
				authorityLineDefaultTransactionLimits.Files++
			}
			capturedExtra := false
			priorCaptureHook := authorityLineTestDuringCapture
			authorityLineTestDuringCapture = func(relative string) {
				if relative == "fixture/extra.md" {
					capturedExtra = true
				}
			}
			t.Cleanup(func() { authorityLineTestDuringCapture = priorCaptureHook })
			stdout.Reset()
			stderr.Reset()
			exitCode := runLineLength(
				[]string{"--root", "fixture", "--max", "100", "--strict"},
				&stdout,
				&stderr,
				dir,
			)
			if exitCode != 1 || capturedExtra {
				t.Fatalf(
					"combined %s cap plus one reached read: exit=%d captured=%t err=%q",
					mode,
					exitCode,
					capturedExtra,
					stderr.String(),
				)
			}
			wantDiagnostic := "transaction file bytes"
			if mode == "rows" {
				wantDiagnostic = "transaction file count"
			}
			if !strings.Contains(stderr.String(), wantDiagnostic) {
				t.Fatalf("combined %s diagnostic differs: %q", mode, stderr.String())
			}
		})
	}
}

func TestAuthorityLineBuildInfoRejectsMissingReplaceAndDuplicate(t *testing.T) {
	original := authorityLineReadBuildInfo
	t.Cleanup(func() { authorityLineReadBuildInfo = original })
	valid := &debug.BuildInfo{Deps: []*debug.Module{{
		Path: "golang.org/x/text", Version: "v0.22.0",
		Sum: "h1:bofq7m3/HAFvbF51jz3Q9wLg3jkvSPuiZu/pD1XwgtM=",
	}}}
	tests := map[string]func() (*debug.BuildInfo, bool){
		"missing": func() (*debug.BuildInfo, bool) { return nil, false },
		"replace": func() (*debug.BuildInfo, bool) {
			candidate := *valid
			module := *valid.Deps[0]
			module.Replace = &debug.Module{Path: "./local-x-text", Version: "(devel)"}
			candidate.Deps = []*debug.Module{&module}
			return &candidate, true
		},
		"duplicate": func() (*debug.BuildInfo, bool) {
			candidate := *valid
			candidate.Deps = []*debug.Module{valid.Deps[0], valid.Deps[0]}
			return &candidate, true
		},
		"version": func() (*debug.BuildInfo, bool) {
			candidate := *valid
			module := *valid.Deps[0]
			module.Version = "v0.21.0"
			candidate.Deps = []*debug.Module{&module}
			return &candidate, true
		},
		"sum": func() (*debug.BuildInfo, bool) {
			candidate := *valid
			module := *valid.Deps[0]
			module.Sum = "h1:wrong"
			candidate.Deps = []*debug.Module{&module}
			return &candidate, true
		},
	}
	for name, read := range tests {
		t.Run(name, func(t *testing.T) {
			authorityLineReadBuildInfo = read
			if err := validateAuthorityLineBuildInfo(); err == nil {
				t.Fatal("invalid build information escaped source-lock validation")
			}
		})
	}
	authorityLineReadBuildInfo = func() (*debug.BuildInfo, bool) { return valid, true }
	if err := validateAuthorityLineBuildInfo(); err != nil {
		t.Fatalf("exact x/text build information rejected: %v", err)
	}
}

func TestAuthorityLineSourceLocksRejectInitialAndPostScanDrift(t *testing.T) {
	tests := map[string]struct {
		phase string
		path  string
		bytes string
	}{
		"go-mod-byte": {"initial", authorityLineGoModPath, "module substituted\n"},
		"go-sum-row-removed": {
			"initial", authorityLineGoSumPath,
			"golang.org/x/text v0.22.0/go.mod " +
				"h1:YRoo4H8PVmsu+E3Ou7cqLVH8oXWIHVoX0jqUWALQhfY=\n",
		},
		"unused-require": {
			"initial", authorityLineGoModPath,
			"module tetra_language/tools\n\ngo 1.20\n\n" +
				"require golang.org/x/text v0.22.0\n" +
				"require example.invalid/unused v1.0.0\n",
		},
		"local-replace": {
			"initial", authorityLineGoModPath,
			"module tetra_language/tools\n\ngo 1.20\n\n" +
				"require golang.org/x/text v0.22.0\n" +
				"replace golang.org/x/text => ./local-x-text\n",
		},
		"post-scan": {"post-scan", authorityLineGoModPath, "module substituted\n"},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			dir, _, projection := installAuthorityLineSuccessfulFixture(t)
			priorProjection := compiledAuthorityLineBindingProjection
			compiledAuthorityLineBindingProjection = projection
			t.Cleanup(func() { compiledAuthorityLineBindingProjection = priorProjection })
			mutate := func() {
				writeFile(t, dir, test.path, test.bytes)
			}
			if test.phase == "initial" {
				mutate()
			} else {
				prior := authorityLineTestAfterScan
				authorityLineTestAfterScan = mutate
				t.Cleanup(func() { authorityLineTestAfterScan = prior })
			}
			var stdout, stderr bytes.Buffer
			exitCode := runLineLength(
				[]string{"--root", "fixture", "--max", "100", "--strict"},
				&stdout, &stderr, dir,
			)
			if exitCode != 1 || !strings.Contains(
				strings.ToLower(stderr.String()), "authority",
			) {
				t.Fatalf("source-lock drift accepted: %d %q", exitCode, stderr.String())
			}
		})
	}
}

func TestAuthorityLineRejectsAncestorTransplantAcrossTransaction(t *testing.T) {
	for _, phase := range []string{"after-scan", "between-passes", "restore-before-pass"} {
		t.Run(phase, func(t *testing.T) {
			dir, document, projection := installAuthorityLineSuccessfulFixture(t)
			priorProjection := compiledAuthorityLineBindingProjection
			compiledAuthorityLineBindingProjection = projection
			t.Cleanup(func() { compiledAuthorityLineBindingProjection = priorProjection })
			mutate := func(restore bool) {
				leaf := filepath.Join(dir, filepath.FromSlash(document))
				before, err := os.Stat(leaf)
				if err != nil {
					t.Fatal(err)
				}
				docs := filepath.Join(dir, "fixture")
				original := filepath.Join(dir, "docs.original")
				if err := os.Rename(docs, original); err != nil {
					t.Fatal(err)
				}
				if err := os.Mkdir(docs, 0o755); err != nil {
					t.Fatal(err)
				}
				for _, child := range []string{"architecture"} {
					if err := os.Rename(
						filepath.Join(original, child), filepath.Join(docs, child),
					); err != nil {
						t.Fatal(err)
					}
				}
				after, err := os.Stat(leaf)
				if err != nil || !os.SameFile(before, after) {
					t.Fatal("ancestor transplant did not preserve the governed leaf")
				}
				if restore {
					for _, child := range []string{"architecture"} {
						if err := os.Rename(
							filepath.Join(docs, child), filepath.Join(original, child),
						); err != nil {
							t.Fatal(err)
						}
					}
					if err := os.Remove(docs); err != nil {
						t.Fatal(err)
					}
					if err := os.Rename(original, docs); err != nil {
						t.Fatal(err)
					}
				}
			}
			if phase == "after-scan" {
				prior := authorityLineTestAfterScan
				authorityLineTestAfterScan = func() { mutate(false) }
				t.Cleanup(func() { authorityLineTestAfterScan = prior })
			} else {
				prior := authorityLineTestBetweenFinalPasses
				authorityLineTestBetweenFinalPasses = func() {
					mutate(phase == "restore-before-pass")
				}
				t.Cleanup(func() { authorityLineTestBetweenFinalPasses = prior })
			}
			var stdout, stderr bytes.Buffer
			exitCode := runLineLength(
				[]string{"--root", "fixture", "--max", "100", "--strict"},
				&stdout, &stderr, dir,
			)
			if exitCode != 1 || !strings.Contains(stderr.String(), "authority line") {
				t.Fatalf("ancestor transplant accepted: %d %q", exitCode, stderr.String())
			}
		})
	}
}

func TestAuthorityLineRejectsEmptyDirectorySubstitution(t *testing.T) {
	dir, _, projection := installAuthorityLineSuccessfulFixture(t)
	if err := os.MkdirAll(filepath.Join(dir, "fixture/empty/nested"), 0o755); err != nil {
		t.Fatal(err)
	}
	priorProjection := compiledAuthorityLineBindingProjection
	compiledAuthorityLineBindingProjection = projection
	t.Cleanup(func() { compiledAuthorityLineBindingProjection = priorProjection })
	prior := authorityLineTestAfterScan
	authorityLineTestAfterScan = func() {
		nested := filepath.Join(dir, "fixture/empty/nested")
		if err := os.Rename(nested, nested+".original"); err != nil {
			t.Fatal(err)
		}
		if err := os.Mkdir(nested, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() { authorityLineTestAfterScan = prior })
	var stdout, stderr bytes.Buffer
	exitCode := runLineLength(
		[]string{"--root", "fixture", "--max", "100", "--strict"},
		&stdout, &stderr, dir,
	)
	if exitCode != 1 || !strings.Contains(stderr.String(), "authority line") {
		t.Fatalf("empty directory substitution accepted: %d %q", exitCode, stderr.String())
	}
}

func TestAuthorityLineRootLeaseDefeatsTokenPathSubstitution(t *testing.T) {
	dir, _, projection := installAuthorityLineSuccessfulFixture(t)
	priorProjection := compiledAuthorityLineBindingProjection
	compiledAuthorityLineBindingProjection = projection
	t.Cleanup(func() { compiledAuthorityLineBindingProjection = priorProjection })
	newTokenExclusive := false
	rootExclusiveBlocked := false
	prior := authorityLineTestAfterScan
	authorityLineTestAfterScan = func() {
		parent := filepath.Dir(filepath.Join(
			dir, filepath.FromSlash(authorityLinePublicationLockPath),
		))
		if err := os.Rename(parent, parent+".original"); err != nil {
			t.Fatal(err)
		}
		writeFile(t, dir, authorityLinePublicationLockPath,
			authorityLinePublicationLockBytes)
		token, err := os.Open(filepath.Join(
			dir, filepath.FromSlash(authorityLinePublicationLockPath),
		))
		if err != nil {
			t.Fatal(err)
		}
		defer token.Close()
		if err := syscall.Flock(int(token.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err == nil {
			newTokenExclusive = true
			defer syscall.Flock(int(token.Fd()), syscall.LOCK_UN)
		}
		root, err := os.Open(dir)
		if err != nil {
			t.Fatal(err)
		}
		defer root.Close()
		err = syscall.Flock(int(root.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		rootExclusiveBlocked = err != nil
		if err == nil {
			_ = syscall.Flock(int(root.Fd()), syscall.LOCK_UN)
		}
	}
	t.Cleanup(func() { authorityLineTestAfterScan = prior })
	var stdout, stderr bytes.Buffer
	exitCode := runLineLength(
		[]string{"--root", "fixture", "--max", "100", "--strict"},
		&stdout, &stderr, dir,
	)
	if exitCode != 1 || !newTokenExclusive || !rootExclusiveBlocked ||
		!strings.Contains(stderr.String(), "AUTHORITY_LOCK_NAMESPACE_CHANGED") {
		t.Fatalf("token substitution boundary failed: exit=%d token=%t root=%t err=%q",
			exitCode, newTokenExclusive, rootExclusiveBlocked, stderr.String())
	}
}

func TestAuthorityLinePublicationTokenRejectsRestoredAndLeafSubstitution(
	t *testing.T,
) {
	for _, kind := range []string{"restore-parent", "replace-leaf"} {
		t.Run(kind, func(t *testing.T) {
			dir, _, projection := installAuthorityLineSuccessfulFixture(t)
			priorProjection := compiledAuthorityLineBindingProjection
			compiledAuthorityLineBindingProjection = projection
			t.Cleanup(func() { compiledAuthorityLineBindingProjection = priorProjection })
			prior := authorityLineTestAfterScan
			authorityLineTestAfterScan = func() {
				token := filepath.Join(
					dir, filepath.FromSlash(authorityLinePublicationLockPath),
				)
				if kind == "restore-parent" {
					parent := filepath.Dir(token)
					moved := parent + ".moved"
					if err := os.Rename(parent, moved); err != nil {
						t.Fatal(err)
					}
					if err := os.Rename(moved, parent); err != nil {
						t.Fatal(err)
					}
					return
				}
				moved := token + ".moved"
				if err := os.Rename(token, moved); err != nil {
					t.Fatal(err)
				}
				writeFile(t, dir, authorityLinePublicationLockPath,
					authorityLinePublicationLockBytes)
			}
			t.Cleanup(func() { authorityLineTestAfterScan = prior })
			var stdout, stderr bytes.Buffer
			exitCode := runLineLength(
				[]string{"--root", "fixture", "--max", "100", "--strict"},
				&stdout, &stderr, dir,
			)
			if exitCode != 1 ||
				(!strings.Contains(stderr.String(), "AUTHORITY_LOCK_NAMESPACE_CHANGED") &&
					!strings.Contains(stderr.String(), "authority line")) {
				t.Fatalf("token substitution accepted: %d %q", exitCode, stderr.String())
			}
		})
	}
}

func TestAuthorityLinePublicationTokenRejectsSpecialFilesAndReverseOrder(
	t *testing.T,
) {
	if _, err := advanceAuthorityLineLease(
		authorityLineLeaseNone, authorityLineLeaseRoot,
	); err == nil || !strings.Contains(err.Error(), "AUTHORITY_LOCK_ORDER_VIOLATION") {
		t.Fatal("reverse root/token lease order was accepted")
	}
	for _, kind := range []string{"symlink", "fifo"} {
		t.Run(kind, func(t *testing.T) {
			dir, _, projection := installAuthorityLineSuccessfulFixture(t)
			priorProjection := compiledAuthorityLineBindingProjection
			compiledAuthorityLineBindingProjection = projection
			t.Cleanup(func() { compiledAuthorityLineBindingProjection = priorProjection })
			token := filepath.Join(
				dir, filepath.FromSlash(authorityLinePublicationLockPath),
			)
			original := token + ".original"
			if err := os.Rename(token, original); err != nil {
				t.Fatal(err)
			}
			if kind == "symlink" {
				if err := os.Symlink(filepath.Base(original), token); err != nil {
					t.Fatal(err)
				}
			} else if err := syscall.Mkfifo(token, 0o600); err != nil {
				t.Fatal(err)
			}
			var stdout, stderr bytes.Buffer
			exitCode := runLineLength(
				[]string{"--root", "fixture", "--max", "100", "--strict"},
				&stdout, &stderr, dir,
			)
			if exitCode != 1 || !strings.Contains(stderr.String(), "authority line") {
				t.Fatalf("%s publication token accepted: %d %q",
					kind, exitCode, stderr.String())
			}
		})
	}

	root, err := os.Open("/dev")
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	var metadata syscall.Stat_t
	if err := syscall.Fstat(int(root.Fd()), &metadata); err != nil {
		t.Fatal(err)
	}
	rootIdentity, err := authorityLineIdentity(metadata)
	if err != nil {
		t.Fatal(err)
	}
	reader := &authorityLineRepositoryReader{
		rootFD: int(root.Fd()), rootIdentity: rootIdentity,
	}
	if _, err := reader.captureRole("null", 64, "LEASE_TOKEN"); err == nil {
		t.Fatal("device escaped the shared token capture primitive")
	}
}

func TestAuthorityLineDirectoryAndComponentCapsFailClosed(t *testing.T) {
	tooDeep := strings.Repeat("a/", maxAuthorityLinePathComponents) + "file.md"
	if safeAuthorityInventoryPath(tooDeep) {
		t.Fatal("component cap plus one was accepted")
	}
	countManifest := newAuthorityLineDirectoryAccumulator()
	for index := 0; index < maxAuthorityLineDirectoryRows; index++ {
		countManifest.rows[fmt.Sprintf("d%05d", index)] = authorityLineFileIdentity{}
	}
	if err := countManifest.add(authorityLineDirectoryRow{Path: "overflow"}); err == nil {
		t.Fatal("directory-row cap plus one was accepted")
	}
	byteManifest := newAuthorityLineDirectoryAccumulator()
	byteManifest.pathBytes = maxAuthorityLineDirectoryPathBytes
	if err := byteManifest.add(authorityLineDirectoryRow{Path: "x"}); err == nil {
		t.Fatal("directory-path-byte cap plus one was accepted")
	}
}

func TestAuthorityLineTransactionManifestCrossLanguageGoldenAndMutation(
	t *testing.T,
) {
	root := authorityLineFileIdentity{
		Dev: 1, Ino: 2, Mode: 3, Nlink: 4, Size: 5, UID: 6, GID: 7,
		MtimeNsec: 8, CtimeNsec: 9,
	}
	directory := authorityLineDirectoryRow{
		Path: "d",
		Identity: authorityLineFileIdentity{
			Dev: 10, Ino: 11, Mode: 12, Nlink: 13, Size: 14, UID: 15, GID: 16,
			MtimeNsec: 17, CtimeNsec: 18,
		},
	}
	raw := []byte("x")
	capture := authorityLineCapture{
		Path: "d/f", AncestorPaths: []string{"d"},
		Directories: []authorityLineDirectoryRow{directory},
		Raw:         raw, SHA256: sha256Hex(raw), Role: "SOURCE",
		Identity: authorityLineFileIdentity{
			Dev: 19, Ino: 20, Mode: 21, Nlink: 22, Size: 23, UID: 24, GID: 25,
			MtimeNsec: 26, CtimeNsec: 27,
		},
	}
	captures := map[string]authorityLineCapture{"d/f": capture}
	digest, err := authorityLineTransactionManifestSHA256(
		root, captures, authorityLineInventory{},
	)
	if err != nil {
		t.Fatal(err)
	}
	const expected = "d2d9137143e1c3b96cbadfdffd53591775de5764ab9a1e85037111584b1a1dac"
	if digest != expected {
		t.Fatalf("transaction manifest digest = %s", digest)
	}
	capture.Role = "INVENTORY"
	captures["d/f"] = capture
	mutated, err := authorityLineTransactionManifestSHA256(
		root, captures, authorityLineInventory{},
	)
	if err != nil || mutated == expected {
		t.Fatal("transaction manifest role mutation did not change the digest")
	}
}

func TestAuthorityLinePublicationLockContentionRejectsBusy(t *testing.T) {
	dir, _, projection := installAuthorityLineSuccessfulFixture(t)
	priorProjection := compiledAuthorityLineBindingProjection
	compiledAuthorityLineBindingProjection = projection
	t.Cleanup(func() { compiledAuthorityLineBindingProjection = priorProjection })
	path := filepath.Join(dir, filepath.FromSlash(authorityLinePublicationLockPath))
	file, err := os.OpenFile(path, os.O_RDONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		t.Fatal(err)
	}
	defer syscall.Flock(int(file.Fd()), syscall.LOCK_UN)
	var stdout, stderr bytes.Buffer
	exitCode := runLineLength(
		[]string{"--root", "fixture", "--max", "100", "--strict"},
		&stdout, &stderr, dir,
	)
	if exitCode != 1 || !strings.Contains(stderr.String(), "AUTHORITY_BUSY") {
		t.Fatalf("exclusive contender did not reject: %d %q", exitCode, stderr.String())
	}
}

func TestAuthorityLineFinalInventoryRejectsAllMutationClasses(t *testing.T) {
	tests := map[string]struct {
		between bool
		mutate  func(string, string)
	}{
		"registered": {false, func(root, document string) {
			writeFile(t, root, document, "mutated\n")
		}},
		"unregistered": {false, func(root, _ string) {
			writeFile(t, root, "fixture/extra.md", "changed\n")
		}},
		"added": {false, func(root, _ string) {
			writeFile(t, root, "fixture/added.md", "added\n")
		}},
		"deleted": {false, func(root, _ string) {
			if err := os.Remove(filepath.Join(root, "fixture/extra.md")); err != nil {
				t.Fatal(err)
			}
		}},
		"renamed": {false, func(root, _ string) {
			if err := os.Rename(
				filepath.Join(root, "fixture/extra.md"),
				filepath.Join(root, "fixture/renamed.md"),
			); err != nil {
				t.Fatal(err)
			}
		}},
		"between-passes": {true, func(root, _ string) {
			writeFile(t, root, "fixture/extra.md", "between\n")
		}},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			dir, document, projection := installAuthorityLineSuccessfulFixture(t)
			writeFile(t, dir, "fixture/extra.md", "stable\n")
			priorProjection := compiledAuthorityLineBindingProjection
			compiledAuthorityLineBindingProjection = projection
			t.Cleanup(func() { compiledAuthorityLineBindingProjection = priorProjection })
			if test.between {
				prior := authorityLineTestBetweenFinalPasses
				authorityLineTestBetweenFinalPasses = func() { test.mutate(dir, document) }
				t.Cleanup(func() { authorityLineTestBetweenFinalPasses = prior })
			} else {
				prior := authorityLineTestAfterScan
				authorityLineTestAfterScan = func() { test.mutate(dir, document) }
				t.Cleanup(func() { authorityLineTestAfterScan = prior })
			}
			var stdout, stderr bytes.Buffer
			exitCode := runLineLength(
				[]string{"--root", "fixture", "--max", "100", "--strict"},
				&stdout, &stderr, dir,
			)
			if exitCode != 1 || !strings.Contains(stderr.String(), "authority line") {
				t.Fatalf("inventory mutation accepted: %d %q", exitCode, stderr.String())
			}
		})
	}
}

func TestAuthorityLineReaderRejectsAncestorSubstitution(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "fixture/architecture/input.md", "stable\n")
	reader, err := newAuthorityLineRepositoryReader(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.close()
	prior := authorityLineTestDuringCapture
	authorityLineTestDuringCapture = func(path string) {
		if path != "fixture/architecture/input.md" {
			return
		}
		ancestor := filepath.Join(dir, "fixture/architecture")
		captured := filepath.Join(dir, "fixture/architecture.captured")
		if err := os.Rename(ancestor, captured); err != nil {
			t.Fatal(err)
		}
		writeFile(t, dir, "fixture/architecture/input.md", "stable\n")
	}
	t.Cleanup(func() { authorityLineTestDuringCapture = prior })
	if _, err := reader.capture("fixture/architecture/input.md", 64); err == nil {
		t.Fatal("ancestor substitution was accepted")
	}
}

func TestAuthorityLineInventoryRejectsFIFOAndHardLink(t *testing.T) {
	for _, kind := range []string{"fifo", "hard-link", "lock-hard-link"} {
		t.Run(kind, func(t *testing.T) {
			dir, _, projection := installAuthorityLineSuccessfulFixture(t)
			priorProjection := compiledAuthorityLineBindingProjection
			compiledAuthorityLineBindingProjection = projection
			t.Cleanup(func() { compiledAuthorityLineBindingProjection = priorProjection })
			switch kind {
			case "fifo":
				if err := syscall.Mkfifo(filepath.Join(dir, "fixture/bad.md"), 0o600); err != nil {
					t.Fatal(err)
				}
			case "hard-link":
				writeFile(t, dir, "fixture/extra.md", "stable\n")
				if err := os.Link(
					filepath.Join(dir, "fixture/extra.md"),
					filepath.Join(dir, "fixture/extra-copy.md"),
				); err != nil {
					t.Fatal(err)
				}
			case "lock-hard-link":
				if err := os.Link(
					filepath.Join(dir, filepath.FromSlash(authorityLinePublicationLockPath)),
					filepath.Join(dir, ".workflow/lock-copy"),
				); err != nil {
					t.Fatal(err)
				}
			}
			var stdout, stderr bytes.Buffer
			exitCode := runLineLength(
				[]string{"--root", "fixture", "--max", "100", "--strict"},
				&stdout, &stderr, dir,
			)
			if exitCode != 1 || !strings.Contains(stderr.String(), "authority line") {
				t.Fatalf("%s accepted: %d %q", kind, exitCode, stderr.String())
			}
		})
	}
}

func installAuthorityLineSuccessfulFixture(t *testing.T) (
	string,
	string,
	authorityLineBindingProjection,
) {
	t.Helper()
	dir := t.TempDir()
	documentPath := "fixture/architecture/example_v1.md"
	selector := "schema=tetra.test.authority.v1"
	bound := strings.Repeat("x", 110)
	document := "```text\n" + selector + "\n" + bound + "\n```\n"
	writeFile(t, dir, documentPath, document)
	projection := installAuthorityLineBindingFixture(
		t, dir, documentPath, selector, document, bound, 3,
	)
	return dir, documentPath, projection
}

func installAuthorityLineSchemaFixture(t *testing.T, root string) []byte {
	t.Helper()
	writeBytes(
		t, root, authorityLinePublicationLockPath,
		[]byte(authorityLinePublicationLockBytes),
	)
	_, source, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime caller path unavailable")
	}
	schemaSource := filepath.Clean(filepath.Join(
		filepath.Dir(source), "../../../../", authorityLineBindingSchemaPath,
	))
	schema, err := os.ReadFile(schemaSource)
	if err != nil {
		t.Fatal(err)
	}
	writeBytes(t, root, authorityLineBindingSchemaPath, schema)
	fixtureSources := []string{
		authorityLineGoModPath,
		authorityLineGoSumPath,
		exactFixtureSchemaPath,
		exactFixtureInstancePath,
		machineArtifactSchemaPath,
		machineArtifactInstancePath,
	}
	fixtureSources = append(
		fixtureSources,
		exactFixtureAuthorityProjectionPaths...,
	)
	for _, relative := range fixtureSources {
		sourcePath := filepath.Clean(filepath.Join(
			filepath.Dir(source), "../../../../", relative,
		))
		raw, readErr := os.ReadFile(sourcePath)
		if readErr != nil {
			t.Fatal(readErr)
		}
		writeBytes(t, root, relative, raw)
	}
	return schema
}

func installAuthorityLineBindingFixture(
	t *testing.T,
	root, documentPath, selector, document, bound string,
	lineNumber int,
) authorityLineBindingProjection {
	t.Helper()
	schema := installAuthorityLineSchemaFixture(t, root)
	entryID := deriveAuthorityLineEntryID(documentPath, []string{selector})
	registry, err := marshalAuthorityLineJCS(map[string]any{
		"entries": []any{map[string]any{
			"authority_class": "CANONICAL_PREIMAGE",
			"entry_id_sha256": entryID,
			"fence_info":      "text",
			"lifecycle":       "LIVE_REQUIRED",
			"path":            documentPath,
			"selector_lines":  []any{selector},
		}},
		"registry_generation": "3",
	})
	if err != nil {
		t.Fatal(err)
	}
	writeBytes(t, root, authorityLineBindingRegistryPath, registry)
	documentSum := sha256.Sum256([]byte(document))
	lineSum := sha256.Sum256([]byte(bound + "\n"))
	schemaSum := sha256.Sum256(schema)
	registrySum := sha256.Sum256(registry)
	instance := authorityLineBindingInstance{
		Schema:               authorityLineBindingSchema,
		ContractVersion:      1,
		RegistryGeneration:   3,
		MaxVisibleCodePoints: 100,
		AuthorityRegistryBinding: authorityLineFileBinding{
			Path:   authorityLineBindingRegistryPath,
			SHA256: hex.EncodeToString(registrySum[:]),
		},
		SchemaBinding: authorityLineFileBinding{
			Path:   authorityLineBindingSchemaPath,
			SHA256: hex.EncodeToString(schemaSum[:]),
		},
		DocumentCount: 1,
		BindingCount:  1,
		Documents: []authorityLineBindingDocument{{
			Path: documentPath, DocumentSHA256: hex.EncodeToString(documentSum[:]),
			DocumentBytes: len(document), LineCount: strings.Count(document, "\n"),
			BindingCount: 1,
		}},
		Bindings: []authorityLineBinding{{
			Path: documentPath, DocumentSHA256: hex.EncodeToString(documentSum[:]),
			AuthorityEntryIDSHA256: entryID, SelectorLines: []string{selector},
			LineNumber: lineNumber, VisibleCodePoints: len([]rune(bound)),
			LineSHA256LF: hex.EncodeToString(lineSum[:]),
			ContentRole:  authorityLineCanonicalRole,
		}},
	}
	raw, err := marshalAuthorityLineJCS(instance)
	if err != nil {
		t.Fatal(err)
	}
	writeBytes(t, root, authorityLineBindingInstancePath, raw)
	instanceSum := sha256.Sum256(raw)
	return authorityLineBindingProjection{
		Installed: true, RegistrySHA256: hex.EncodeToString(registrySum[:]),
		SchemaSHA256:   hex.EncodeToString(schemaSum[:]),
		InstanceSHA256: hex.EncodeToString(instanceSum[:]),
		Documents:      instance.Documents, Bindings: instance.Bindings,
	}
}

func writeBytes(t *testing.T, root, relative string, raw []byte) {
	t.Helper()
	target := filepath.Join(root, filepath.FromSlash(relative))
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, raw, 0o644); err != nil {
		t.Fatal(err)
	}
}

func mustJSON(t *testing.T, value any) []byte {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}
