package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestGeneratedHistoricalMachineSnapshotsAreNotMaintained(t *testing.T) {
	cfg := lineConfig{
		Extensions:   map[string]bool{".json": true},
		SkipSuffixes: nil,
	}
	tests := []struct {
		path string
		want bool
	}{
		{"docs/contracts/release/v1-roadmap-proof-cases.v1.json", false},
		{"docs/contracts/release/v1-roadmap-proof-modules.v1.json", false},
		{"docs/contracts/release/v1-roadmap-proof-cases.v2.json", false},
		{"docs/contracts/release/v1-roadmap-proof-modules.v24.json", false},
		{"docs/contracts/release/v1-roadmap-evidence-contracts.v23.json", false},
		{"docs/contracts/release/v1-roadmap-task-io.v24.json", false},
		{"docs/contracts/release/v1-roadmap-coverage.v2.json", false},
		{"docs/release/v1_0/rust-repair-corpus.v1.json", false},
		{"docs/contracts/release/v1-roadmap-proof-cases.v2.schema.json", true},
		{"docs/contracts/release/not-v1-roadmap-proof-cases.v2.json", true},
	}
	for _, test := range tests {
		t.Run(test.path, func(t *testing.T) {
			if got := isMaintainedFile(test.path, cfg); got != test.want {
				t.Fatalf("isMaintainedFile(%q) = %t, want %t", test.path, got, test.want)
			}
		})
	}

	registered := "docs/contracts/release/v1-roadmap-coverage.v2.json"
	cfg.Authority = &authorityLineBindings{
		machineArtifacts: &machineArtifactAuthority{
			byPath: map[string]machineArtifactRow{registered: {Path: registered}},
		},
	}
	if !isMaintainedFile(registered, cfg) {
		t.Fatal("registered machine artifact was excluded in authority mode")
	}
	if !isMaintainedFile("docs/contracts/release/v1-roadmap-task-io.v1.json", cfg) {
		t.Fatal("V1 machine snapshot was excluded in authority mode")
	}
}

func TestDigestBoundWholeFileExceptionDiagnostic(t *testing.T) {
	wantPath := "docs/contracts/release/v1-roadmap-task-graph.v1.json"
	content := "{\n  \"contract\": \"" + strings.Repeat("x", 110) + "\"\n}\n"
	sum := sha256.Sum256([]byte(content))
	prior := digestBoundFileExceptions
	digestBoundFileExceptions = []digestBoundFileException{
		{Path: wantPath, SHA256: hex.EncodeToString(sum[:])},
	}
	t.Cleanup(func() { digestBoundFileExceptions = prior })

	run := func(t *testing.T, path, value string, wantBound bool) {
		t.Helper()
		dir := t.TempDir()
		writeFile(t, dir, filepath.FromSlash(path), value)
		bound, err := digestBoundWholeFile(
			filepath.Join(dir, filepath.FromSlash(path)), path,
		)
		if err != nil {
			t.Fatal(err)
		}
		if bound != wantBound {
			t.Fatalf("digest-bound result = %t, want %t", bound, wantBound)
		}
	}

	run(t, wantPath, content, true)
	mutated := strings.Replace(content, strings.Repeat("x", 110),
		strings.Repeat("y", 110), 1)
	run(t, wantPath, mutated, false)
	wrongPath := "docs/contracts/release/not-authority.json"
	run(t, wrongPath, content, false)
	appended := content + "\"" + strings.Repeat("z", 110) + "\"\n"
	run(t, wantPath, appended, false)
}

func TestDigestBoundCanonicalBlockExceptionDiagnostic(t *testing.T) {
	payload := "schema=test.canonical.v1\n" + strings.Repeat("x", 110) + "\n"
	sum := sha256.Sum256([]byte(payload))
	wantPath := "docs/architecture/surface_execution_and_evidence_v1.md"
	prior := canonicalBlockExceptions
	canonicalBlockExceptions = []canonicalBlockException{
		{
			Path:   wantPath,
			Marker: "schema=test.canonical.v1",
			SHA256: hex.EncodeToString(sum[:]),
		},
	}
	t.Cleanup(func() { canonicalBlockExceptions = prior })

	run := func(t *testing.T, path, content string) []lineViolation {
		t.Helper()
		dir := t.TempDir()
		writeFile(t, dir, filepath.FromSlash(path), content)
		violations, _, err := scanFile(
			filepath.Join(dir, filepath.FromSlash(path)), path,
			lineConfig{Max: 100},
		)
		if err != nil {
			t.Fatal(err)
		}
		return violations
	}

	document := "# Contract\n\n```text\n" + payload + "```\n"
	if violations := run(t, wantPath, document); len(violations) != 0 {
		t.Fatalf("exact canonical block produced violations: %#v", violations)
	}

	mutated := strings.Replace(document, strings.Repeat("x", 110),
		strings.Repeat("y", 110), 1)
	if violations := run(t, wantPath, mutated); len(violations) != 1 ||
		violations[0].Path != wantPath || violations[0].Line != 5 {
		t.Fatalf("digest mutation was not exposed: %#v", violations)
	}

	wrongPath := "docs/architecture/not-the-canonical-contract.md"
	if violations := run(t, wrongPath, document); len(violations) != 1 ||
		violations[0].Path != wrongPath || violations[0].Line != 5 {
		t.Fatalf("path substitution was not exposed: %#v", violations)
	}

	outside := document + strings.Repeat("z", 110) + "\n"
	if violations := run(t, wantPath, outside); len(violations) != 1 ||
		violations[0].Path != wantPath || violations[0].Line != 7 {
		t.Fatalf("line outside the exact block was hidden: %#v", violations)
	}
}

func TestDigestBoundCanonicalBlocksInOneFileDiagnostic(t *testing.T) {
	first := "schema=test.first.v1\n" + strings.Repeat("a", 110) + "\n"
	second := "schema=test.second.v1\n" + strings.Repeat("b", 112) + "\n"
	firstSum := sha256.Sum256([]byte(first))
	secondSum := sha256.Sum256([]byte(second))
	wantPath := "docs/architecture/execution_kernel_v1.md"
	prior := canonicalBlockExceptions
	canonicalBlockExceptions = []canonicalBlockException{
		{
			Path:   wantPath,
			Marker: "schema=test.first.v1",
			SHA256: hex.EncodeToString(firstSum[:]),
		},
		{
			Path:   wantPath,
			Marker: "schema=test.second.v1",
			SHA256: hex.EncodeToString(secondSum[:]),
		},
	}
	t.Cleanup(func() { canonicalBlockExceptions = prior })

	dir := t.TempDir()
	content := "# Contract\n\n```text\n" + first + "```\n\n```text\n" + second + "```\n"
	writeFile(t, dir, filepath.FromSlash(wantPath), content)
	violations, _, err := scanFile(
		filepath.Join(dir, filepath.FromSlash(wantPath)), wantPath,
		lineConfig{Max: 100},
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(violations) != 0 {
		t.Fatalf("exact canonical blocks produced violations: %#v", violations)
	}

	mutated := strings.Replace(content, strings.Repeat("b", 112),
		strings.Repeat("c", 112), 1)
	writeFile(t, dir, filepath.FromSlash(wantPath), mutated)
	violations, _, err = scanFile(
		filepath.Join(dir, filepath.FromSlash(wantPath)), wantPath,
		lineConfig{Max: 100},
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(violations) != 1 || violations[0].Path != wantPath ||
		violations[0].Line != 10 {
		t.Fatalf("second digest mutation was not exposed: %#v", violations)
	}
}

func TestDigestBoundCompositeMarkerDisambiguatesRepeatedSchema(t *testing.T) {
	first := "schema=test.physical.v1\ntarget=first\nshort\n"
	second := "schema=test.physical.v1\ntarget=second\n" +
		strings.Repeat("b", 112) + "\n"
	secondSum := sha256.Sum256([]byte(second))
	wantPath := "docs/architecture/scalar_abi_v1.md"
	prior := canonicalBlockExceptions
	canonicalBlockExceptions = []canonicalBlockException{
		{
			Path:   wantPath,
			Marker: "schema=test.physical.v1\ntarget=second",
			SHA256: hex.EncodeToString(secondSum[:]),
		},
	}
	t.Cleanup(func() { canonicalBlockExceptions = prior })

	dir := t.TempDir()
	content := "# Contract\n\n```text\n" + first + "```\n\n```text\n" +
		second + "```\n"
	writeFile(t, dir, filepath.FromSlash(wantPath), content)
	violations, _, err := scanFile(
		filepath.Join(dir, filepath.FromSlash(wantPath)), wantPath,
		lineConfig{Max: 100},
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(violations) != 0 {
		t.Fatalf("composite marker did not select the second block: %#v", violations)
	}

	mutated := strings.Replace(content, strings.Repeat("b", 112),
		strings.Repeat("c", 112), 1)
	writeFile(t, dir, filepath.FromSlash(wantPath), mutated)
	violations, _, err = scanFile(
		filepath.Join(dir, filepath.FromSlash(wantPath)), wantPath,
		lineConfig{Max: 100},
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(violations) != 1 || violations[0].Path != wantPath ||
		violations[0].Line != 12 {
		t.Fatalf("mutated repeated-schema block was hidden: %#v", violations)
	}
}

func TestRunPassesShortFiles(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, filepath.Join("docs", "guide.md"), "short line\n")

	var stdout, stderr bytes.Buffer
	exitCode := runLineLength(
		[]string{"--root", "docs", "--max", "100"},
		&stdout,
		&stderr,
		dir,
	)
	if exitCode != 0 {
		t.Fatalf(
			"exit = %d, want 0; stdout=%q stderr=%q",
			exitCode,
			stdout.String(),
			stderr.String(),
		)
	}
	if !strings.Contains(stdout.String(), "line length OK") {
		t.Fatalf("stdout = %q", stdout.String())
	}
}

func TestRunReportsLongLine(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, filepath.Join("docs", "guide.md"), strings.Repeat("x", 101)+"\n")

	var stdout, stderr bytes.Buffer
	exitCode := runLineLength(
		[]string{"--root", "docs", "--max", "100"},
		&stdout,
		&stderr,
		dir,
	)
	if exitCode != 1 {
		t.Fatalf(
			"exit = %d, want 1; stdout=%q stderr=%q",
			exitCode,
			stdout.String(),
			stderr.String(),
		)
	}
	if !strings.Contains(
		stderr.String(),
		"docs/guide.md:1: line is 101 chars, max 100",
	) {
		t.Fatalf("stderr missing diagnostic:\n%s", stderr.String())
	}
}

func TestRunSkipsGeneratedAndCachePaths(t *testing.T) {
	dir := t.TempDir()
	longLine := strings.Repeat("x", 140) + "\n"
	writeFile(t, dir, filepath.Join("docs", "generated", "manifest.json"), longLine)
	writeFile(t, dir, filepath.Join("docs", "baselines", "api.json"), longLine)
	writeFile(
		t,
		dir,
		filepath.Join("docs", "benchmarks", "local_report.json"),
		longLine,
	)
	writeFile(t, dir, filepath.Join("docs", "plans", "historical-prompt.md"), longLine)
	writeFile(
		t,
		dir,
		filepath.Join("docs", "release", "v0_4", "data", "scope.json"),
		longLine,
	)
	writeFile(t, dir, filepath.Join(".cache", "generated.md"), longLine)
	writeFile(
		t,
		dir,
		filepath.Join("tools", "cmd", "validate", "line-length", "baseline.json"),
		longLine,
	)
	writeFile(t, dir, filepath.Join("docs", "guide.md"), "short\n")

	var stdout, stderr bytes.Buffer
	exitCode := runLineLength(
		[]string{
			"--root",
			"docs",
			"--root",
			".cache",
			"--root",
			"tools",
			"--max",
			"100",
		},
		&stdout,
		&stderr,
		dir,
	)
	if exitCode != 0 {
		t.Fatalf(
			"exit = %d, want 0; stdout=%q stderr=%q",
			exitCode,
			stdout.String(),
			stderr.String(),
		)
	}
}

func TestRunAllowsURLAndChecksumExceptions(t *testing.T) {
	dir := t.TempDir()
	longURL := "see https://example.com/" + strings.Repeat("a", 110) + "\n"
	longHash := "checksum sha256:" + strings.Repeat(
		"a",
		64,
	) + strings.Repeat(
		"b",
		50,
	) + "\n"
	writeFile(t, dir, filepath.Join("docs", "links.md"), longURL+longHash)

	var stdout, stderr bytes.Buffer
	exitCode := runLineLength(
		[]string{"--root", "docs", "--max", "100"},
		&stdout,
		&stderr,
		dir,
	)
	if exitCode != 0 {
		t.Fatalf(
			"exit = %d, want 0; stdout=%q stderr=%q",
			exitCode,
			stdout.String(),
			stderr.String(),
		)
	}
}

func TestRunAllowsValidJSONDocuments(t *testing.T) {
	value := strings.Repeat("x", 110)
	tests := []struct {
		name    string
		content string
	}{
		{name: "canonical", content: `{"contract":"` + value + `"}`},
		{name: "formatted scalar", content: "{\n  \"contract\": \"" + value + "\"\n}\n"},
		{name: "compact structure", content: `{"contract":{"nested":"` + value + `"}}`},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			writeFile(t, dir, filepath.Join("docs", "contract.json"), test.content)
			var stdout, stderr bytes.Buffer
			exitCode := runLineLength(
				[]string{"--root", "docs", "--max", "100"},
				&stdout,
				&stderr,
				dir,
			)
			if exitCode != 0 {
				t.Fatalf(
					"exit = %d, want 0; stdout=%q stderr=%q",
					exitCode,
					stdout.String(),
					stderr.String(),
				)
			}
		})
	}
}

func TestRunRejectsLongLineInMalformedJSON(t *testing.T) {
	tests := []struct {
		name    string
		content string
	}{
		{
			name: "malformed document",
			content: "{\n  \"contract\": \"" + strings.Repeat("x", 110) +
				"\" trailing\n}\n",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			writeFile(t, dir, filepath.Join("docs", "contract.json"), test.content)
			var stdout, stderr bytes.Buffer
			exitCode := runLineLength(
				[]string{"--root", "docs", "--max", "100"},
				&stdout,
				&stderr,
				dir,
			)
			if exitCode != 1 {
				t.Fatalf(
					"exit = %d, want 1; stdout=%q stderr=%q",
					exitCode,
					stdout.String(),
					stderr.String(),
				)
			}
		})
	}
}

func TestRunAllowsManualIgnoreAndReportsCount(t *testing.T) {
	dir := t.TempDir()
	line := strings.Repeat("x", 110) + " // line-length: ignore\n"
	writeFile(t, dir, filepath.Join("tools", "fixture.go"), "package tools\n"+line)

	var stdout, stderr bytes.Buffer
	exitCode := runLineLength(
		[]string{"--root", "tools", "--max", "100"},
		&stdout,
		&stderr,
		dir,
	)
	if exitCode != 0 {
		t.Fatalf(
			"exit = %d, want 0; stdout=%q stderr=%q",
			exitCode,
			stdout.String(),
			stderr.String(),
		)
	}
	if !strings.Contains(stdout.String(), "manual ignores: 1") {
		t.Fatalf("stdout missing manual ignore count:\n%s", stdout.String())
	}
}

func TestRunAllowsStandaloneIgnoreNextLineAndReportsCount(t *testing.T) {
	dir := t.TempDir()
	content := strings.Join([]string{
		"package tools",
		"    // line-length: ignore-next-line",
		strings.Repeat("x", 110),
		"",
	}, "\n")
	writeFile(t, dir, filepath.Join("tools", "fixture.go"), content)

	var stdout, stderr bytes.Buffer
	exitCode := runLineLength(
		[]string{"--root", "tools", "--max", "100"},
		&stdout,
		&stderr,
		dir,
	)
	if exitCode != 0 {
		t.Fatalf(
			"exit = %d, want 0; stdout=%q stderr=%q",
			exitCode,
			stdout.String(),
			stderr.String(),
		)
	}
	if !strings.Contains(stdout.String(), "manual ignores: 1") {
		t.Fatalf("stdout missing manual ignore count:\n%s", stdout.String())
	}
}

func TestRunIgnoreNextLineAppliesToExactlyOnePhysicalLine(t *testing.T) {
	dir := t.TempDir()
	content := strings.Join([]string{
		"package tools",
		"// line-length: ignore-next-line",
		strings.Repeat("a", 110),
		strings.Repeat("b", 111),
		"",
	}, "\n")
	writeFile(t, dir, filepath.Join("tools", "fixture.go"), content)

	var stdout, stderr bytes.Buffer
	exitCode := runLineLength(
		[]string{"--root", "tools", "--max", "100"},
		&stdout,
		&stderr,
		dir,
	)
	if exitCode != 1 {
		t.Fatalf(
			"exit = %d, want 1; stdout=%q stderr=%q",
			exitCode,
			stdout.String(),
			stderr.String(),
		)
	}
	if strings.Contains(stderr.String(), "tools/fixture.go:3") {
		t.Fatalf("first line after directive must be ignored:\n%s", stderr.String())
	}
	if !strings.Contains(
		stderr.String(),
		"tools/fixture.go:4: line is 111 chars, max 100",
	) {
		t.Fatalf("second line after directive must be reported:\n%s", stderr.String())
	}
	if !strings.Contains(stderr.String(), "manual ignores: 1") {
		t.Fatalf("stderr missing manual ignore count:\n%s", stderr.String())
	}
}

func TestRunIgnoreNextLineDirectiveMustBeStandalone(t *testing.T) {
	dir := t.TempDir()
	content := strings.Join([]string{
		"package tools",
		"// line-length: ignore-next-line with rationale",
		strings.Repeat("x", 110),
		"",
	}, "\n")
	writeFile(t, dir, filepath.Join("tools", "fixture.go"), content)

	var stdout, stderr bytes.Buffer
	exitCode := runLineLength(
		[]string{"--root", "tools", "--max", "100"},
		&stdout,
		&stderr,
		dir,
	)
	if exitCode != 1 {
		t.Fatalf(
			"exit = %d, want 1; stdout=%q stderr=%q",
			exitCode,
			stdout.String(),
			stderr.String(),
		)
	}
	if !strings.Contains(
		stderr.String(),
		"tools/fixture.go:3: line is 110 chars, max 100",
	) {
		t.Fatalf("non-standalone directive hid the next line:\n%s", stderr.String())
	}
	if !strings.Contains(stderr.String(), "manual ignores: 0") {
		t.Fatalf("non-standalone directive was counted:\n%s", stderr.String())
	}
}

func TestRunDanglingIgnoreNextLineDoesNotCrossFiles(t *testing.T) {
	dir := t.TempDir()
	writeFile(
		t,
		dir,
		filepath.Join("tools", "a.go"),
		"package tools\n// line-length: ignore-next-line",
	)
	writeFile(
		t,
		dir,
		filepath.Join("tools", "b.go"),
		"package tools\n"+strings.Repeat("x", 110)+"\n",
	)

	var stdout, stderr bytes.Buffer
	exitCode := runLineLength(
		[]string{"--root", "tools", "--max", "100"},
		&stdout,
		&stderr,
		dir,
	)
	if exitCode != 1 {
		t.Fatalf(
			"exit = %d, want 1; stdout=%q stderr=%q",
			exitCode,
			stdout.String(),
			stderr.String(),
		)
	}
	if !strings.Contains(
		stderr.String(),
		"tools/b.go:2: line is 110 chars, max 100",
	) {
		t.Fatalf("dangling directive hid another file:\n%s", stderr.String())
	}
	if !strings.Contains(stderr.String(), "manual ignores: 1") {
		t.Fatalf("stderr missing dangling directive count:\n%s", stderr.String())
	}
}

func TestBaselineAllowsKnownLongLineButRejectsNewDebt(t *testing.T) {
	dir := t.TempDir()
	knownLine := strings.Repeat("k", 101)
	newLine := strings.Repeat("n", 102)
	writeFile(t, dir, filepath.Join("docs", "known.md"), knownLine+"\n")
	writeFile(t, dir, filepath.Join("docs", "new.md"), newLine+"\n")
	baselinePath := filepath.Join(dir, "baseline.json")
	writeLineBaseline(t, baselinePath, lineBaselineFile{
		Schema: baselineSchema,
		Max:    100,
		Allowances: []baselineAllowance{
			{
				Path:     "docs/known.md",
				LineHash: hashLine(knownLine),
				Length:   101,
				Reason:   "existing debt",
			},
		},
	})

	var stdout, stderr bytes.Buffer
	exitCode := runLineLength(
		[]string{"--root", "docs", "--max", "100", "--baseline", baselinePath},
		&stdout,
		&stderr,
		dir,
	)
	if exitCode != 1 {
		t.Fatalf(
			"exit = %d, want 1; stdout=%q stderr=%q",
			exitCode,
			stdout.String(),
			stderr.String(),
		)
	}
	if strings.Contains(stderr.String(), "docs/known.md") {
		t.Fatalf("known baseline debt should not be reported:\n%s", stderr.String())
	}
	if !strings.Contains(stderr.String(), "docs/new.md:1: line is 102 chars, max 100") {
		t.Fatalf("new debt should be reported:\n%s", stderr.String())
	}
}

func TestRunWritesDeterministicBaseline(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, filepath.Join("docs", "a.md"), strings.Repeat("a", 101)+"\n")
	writeFile(t, dir, filepath.Join("docs", "b.md"), strings.Repeat("b", 102)+"\n")
	baselinePath := filepath.Join(dir, "baseline.json")

	var stdout, stderr bytes.Buffer
	exitCode := runLineLength(
		[]string{"--root", "docs", "--max", "100", "--write-baseline", baselinePath},
		&stdout,
		&stderr,
		dir,
	)
	if exitCode != 0 {
		t.Fatalf(
			"exit = %d, want 0; stdout=%q stderr=%q",
			exitCode,
			stdout.String(),
			stderr.String(),
		)
	}
	loaded := readLineBaselineFixture(t, baselinePath)
	if len(loaded.Allowances) != 2 {
		t.Fatalf("allowances = %d, want 2", len(loaded.Allowances))
	}
	if loaded.Allowances[0].Path != "docs/a.md" ||
		loaded.Allowances[1].Path != "docs/b.md" {
		t.Fatalf("baseline order is not deterministic: %#v", loaded.Allowances)
	}
}

func TestStrictRejectsNonEmptyBaseline(t *testing.T) {
	dir := t.TempDir()
	baselinePath := filepath.Join(dir, "baseline.json")
	writeLineBaseline(t, baselinePath, lineBaselineFile{
		Schema: baselineSchema,
		Max:    100,
		Allowances: []baselineAllowance{
			{
				Path:     "docs/known.md",
				LineHash: hashLine(strings.Repeat("x", 101)),
				Length:   101,
				Reason:   "existing debt",
			},
		},
	})

	var stdout, stderr bytes.Buffer
	exitCode := runLineLength(
		[]string{
			"--root",
			"docs",
			"--max",
			"100",
			"--strict",
			"--baseline",
			baselinePath,
		},
		&stdout,
		&stderr,
		dir,
	)
	if exitCode != 1 {
		t.Fatalf(
			"exit = %d, want 1; stdout=%q stderr=%q",
			exitCode,
			stdout.String(),
			stderr.String(),
		)
	}
	if !strings.Contains(
		stderr.String(),
		"strict mode does not allow baseline allowances",
	) {
		t.Fatalf("stderr missing strict baseline error:\n%s", stderr.String())
	}
}

func TestStrictRejectsWriteBaseline(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, filepath.Join("docs", "guide.md"), strings.Repeat("x", 101)+"\n")
	baselinePath := filepath.Join(dir, "baseline.json")

	var stdout, stderr bytes.Buffer
	exitCode := runLineLength(
		[]string{
			"--root", "docs", "--max", "100", "--strict",
			"--write-baseline", baselinePath,
		},
		&stdout,
		&stderr,
		dir,
	)
	if exitCode != 2 || !strings.Contains(
		stderr.String(),
		"strict mode forbids writing a baseline",
	) {
		t.Fatalf("strict baseline write did not reject: exit=%d stderr=%q",
			exitCode, stderr.String())
	}
	if _, err := os.Stat(baselinePath); !os.IsNotExist(err) {
		t.Fatalf("strict baseline path was created: %v", err)
	}
}

func installStrictAuthorityTestFixture(t *testing.T, root string) {
	t.Helper()
	documentPath := "docs/architecture/test-authority-fixture-v1.md"
	selector := "schema=tetra.test.authority-fixture.v1"
	bound := "payload=" + strings.Repeat("a", 104)
	document := "# Generation 3 authority fixture\n\n```text\n" +
		selector + "\n" + bound + "\n```\n"
	writeFile(t, root, documentPath, document)
	projection := installAuthorityLineBindingFixture(
		t, root, documentPath, selector, document, bound, 5,
	)
	prior := compiledAuthorityLineBindingProjection
	compiledAuthorityLineBindingProjection = projection
	t.Cleanup(func() { compiledAuthorityLineBindingProjection = prior })
}

func writeFile(t *testing.T, root, rel, content string) {
	t.Helper()
	path := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", rel, err)
	}
}

func TestChangedFromReportsOnlyChangedLongLines(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	dir := t.TempDir()
	runLineLengthGit(t, dir, "init")
	runLineLengthGit(t, dir, "config", "user.name", "Line Length Test")
	runLineLengthGit(t, dir, "config", "user.email", "line-length@example.invalid")
	writeFile(
		t,
		dir,
		filepath.Join("docs", "guide.md"),
		strings.Repeat("legacy", 21)+"\nshort\n",
	)
	runLineLengthGit(t, dir, "add", "docs/guide.md")
	runLineLengthGit(t, dir, "commit", "-m", "initial")
	writeFile(
		t,
		dir,
		filepath.Join("docs", "guide.md"),
		strings.Repeat("legacy", 21)+"\n"+strings.Repeat("changed", 16)+"\n",
	)

	var stdout, stderr bytes.Buffer
	exitCode := runLineLength(
		[]string{"--root", "docs", "--max", "100", "--changed-from", "HEAD"},
		&stdout,
		&stderr,
		dir,
	)
	if exitCode != 1 {
		t.Fatalf(
			"exit = %d, want 1; stdout=%q stderr=%q",
			exitCode,
			stdout.String(),
			stderr.String(),
		)
	}
	if strings.Contains(stderr.String(), "docs/guide.md:1:") {
		t.Fatalf("legacy long line should not be reported:\n%s", stderr.String())
	}
	if !strings.Contains(stderr.String(), "docs/guide.md:2: line is 112 chars, max 100") {
		t.Fatalf("changed long line should be reported:\n%s", stderr.String())
	}
}

func runLineLengthGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	command := exec.Command("git", args...)
	command.Dir = dir
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, output)
	}
}

func writeLineBaseline(t *testing.T, path string, baseline lineBaselineFile) {
	t.Helper()
	raw, err := json.Marshal(baseline)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatal(err)
	}
}

func readLineBaselineFixture(t *testing.T, path string) lineBaselineFile {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var baseline lineBaselineFile
	if err := json.Unmarshal(raw, &baseline); err != nil {
		t.Fatal(err)
	}
	return baseline
}
