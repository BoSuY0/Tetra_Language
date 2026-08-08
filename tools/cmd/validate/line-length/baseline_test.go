package main

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/tools/internal/repohealth"
)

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
				LineHash: repohealth.HashLine(knownLine),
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
	if loaded.Allowances[0].Path != "docs/a.md" || loaded.Allowances[1].Path != "docs/b.md" {
		t.Fatalf("baseline order is not deterministic: %#v", loaded.Allowances)
	}
}

func TestCompactBaselineMatchesMovedLongLineByFingerprint(t *testing.T) {
	dir := t.TempDir()
	movedLine := strings.Repeat("moved-debt-", 11)
	newLine := strings.Repeat("new-debt-", 13)
	writeFile(
		t,
		dir,
		filepath.Join("docs", "new-location.md"),
		movedLine+"\n"+newLine+"\n",
	)
	baselinePath := filepath.Join(dir, "compact-baseline.json")
	writeCompactLineBaselineFixture(t, baselinePath, compactBaselineFixture{
		Schema:        "tetra.repo-health-baseline.v2",
		PolicyVersion: "2026-06-19",
		Rules: compactBaselineRulesFixture{
			LineLength: compactLineLengthRuleFixture{
				Entries: []compactLineLengthEntryFixture{
					{
						Class:              "documentation",
						ContentFingerprint: repohealth.HashLine(movedLine),
						Occurrences:        1,
						PathHints:          []string{"docs/old-location.md"},
					},
				},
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
	if strings.Contains(stderr.String(), "docs/new-location.md:1:") {
		t.Fatalf("moved baseline debt should not be reported:\n%s", stderr.String())
	}
	if !strings.Contains(stderr.String(), "docs/new-location.md:2: line is 117 chars, max 100") {
		t.Fatalf("changed/new debt should be reported:\n%s", stderr.String())
	}
}

func TestRunWritesCompactBaselineByFingerprint(t *testing.T) {
	dir := t.TempDir()
	duplicateLine := strings.Repeat("duplicate-debt-", 8)
	uniqueLine := strings.Repeat("unique-debt-", 10)
	writeFile(t, dir, filepath.Join("docs", "a.md"), duplicateLine+"\n")
	writeFile(t, dir, filepath.Join("docs", "b.md"), duplicateLine+"\n")
	writeFile(t, dir, filepath.Join("docs", "c.md"), uniqueLine+"\n")
	baselinePath := filepath.Join(dir, "compact-baseline.json")

	var stdout, stderr bytes.Buffer
	exitCode := runLineLength(
		[]string{
			"--root", "docs",
			"--max", "100",
			"--write-baseline", baselinePath,
			"--baseline-schema", "v2",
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

	loaded := readCompactLineBaselineFixture(t, baselinePath)
	if loaded.Schema != "tetra.repo-health-baseline.v2" {
		t.Fatalf("schema = %q", loaded.Schema)
	}
	entries := loaded.Rules.LineLength.Entries
	if len(entries) != 2 {
		t.Fatalf("entries = %d, want 2: %#v", len(entries), entries)
	}
	duplicate := compactEntryByFingerprint(t, entries, repohealth.HashLine(duplicateLine))
	if duplicate.Occurrences != 2 {
		t.Fatalf("duplicate occurrences = %d, want 2", duplicate.Occurrences)
	}
	if strings.Join(duplicate.PathHints, ",") != "docs/a.md,docs/b.md" {
		t.Fatalf("duplicate path hints are not deterministic: %#v", duplicate.PathHints)
	}
	unique := compactEntryByFingerprint(t, entries, repohealth.HashLine(uniqueLine))
	if unique.Occurrences != 1 {
		t.Fatalf("unique occurrences = %d, want 1", unique.Occurrences)
	}
}

func TestConvertLegacyBaselineWritesCompactBaseline(t *testing.T) {
	dir := t.TempDir()
	duplicateLine := strings.Repeat("duplicate-debt-", 8)
	uniqueLine := strings.Repeat("unique-debt-", 10)
	legacyPath := filepath.Join(dir, "legacy-baseline.json")
	compactPath := filepath.Join(dir, "compact-baseline.json")
	writeLineBaseline(t, legacyPath, lineBaselineFile{
		Schema: baselineSchema,
		Max:    100,
		Allowances: []baselineAllowance{
			{
				Path:     "docs/b.md",
				LineHash: repohealth.HashLine(duplicateLine),
				Length:   len(duplicateLine),
				Reason:   "existing debt",
			},
			{
				Path:     "docs/a.md",
				LineHash: repohealth.HashLine(duplicateLine),
				Length:   len(duplicateLine),
				Reason:   "existing debt",
			},
			{
				Path:     "docs/c.md",
				LineHash: repohealth.HashLine(uniqueLine),
				Length:   len(uniqueLine),
				Reason:   "existing debt",
			},
		},
	})

	var stdout, stderr bytes.Buffer
	exitCode := runLineLength(
		[]string{
			"--convert-baseline", legacyPath,
			"--write-baseline", compactPath,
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

	loaded := readCompactLineBaselineFixture(t, compactPath)
	if loaded.Schema != "tetra.repo-health-baseline.v2" {
		t.Fatalf("schema = %q", loaded.Schema)
	}
	entries := loaded.Rules.LineLength.Entries
	if len(entries) != 2 {
		t.Fatalf("entries = %d, want 2: %#v", len(entries), entries)
	}
	duplicate := compactEntryByFingerprint(t, entries, repohealth.HashLine(duplicateLine))
	if duplicate.Occurrences != 2 {
		t.Fatalf("duplicate occurrences = %d, want 2", duplicate.Occurrences)
	}
	if strings.Join(duplicate.PathHints, ",") != "docs/a.md,docs/b.md" {
		t.Fatalf("duplicate path hints are not deterministic: %#v", duplicate.PathHints)
	}
}

func TestCheckBaselineUpdateRejectsGrowth(t *testing.T) {
	dir := t.TempDir()
	knownLine := strings.Repeat("known-debt-", 10)
	newLine := strings.Repeat("new-debt-", 13)
	previousPath := filepath.Join(dir, "previous-baseline.json")
	candidatePath := filepath.Join(dir, "candidate-baseline.json")
	writeLineBaseline(t, previousPath, lineBaselineFile{
		Schema: baselineSchema,
		Max:    100,
		Allowances: []baselineAllowance{
			{
				Path:     "docs/known.md",
				LineHash: repohealth.HashLine(knownLine),
				Length:   len(knownLine),
				Reason:   "existing debt",
			},
		},
	})
	writeLineBaseline(t, candidatePath, lineBaselineFile{
		Schema: baselineSchema,
		Max:    100,
		Allowances: []baselineAllowance{
			{
				Path:     "docs/known.md",
				LineHash: repohealth.HashLine(knownLine),
				Length:   len(knownLine),
				Reason:   "existing debt",
			},
			{
				Path:     "docs/new.md",
				LineHash: repohealth.HashLine(newLine),
				Length:   len(newLine),
				Reason:   "new debt",
			},
		},
	})

	var stdout, stderr bytes.Buffer
	exitCode := runLineLength(
		[]string{
			"--check-baseline-update", previousPath,
			"--baseline", candidatePath,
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
	for _, want := range []string{
		"line length baseline allowances cannot grow",
		"previous allowances: 1",
		"candidate allowances: 2",
		"added fingerprints:",
		repohealth.HashLine(newLine),
	} {
		if !strings.Contains(stderr.String(), want) {
			t.Fatalf("stderr missing %q:\n%s", want, stderr.String())
		}
	}
}

func TestCheckBaselineUpdateReportsDecreaseAndMovedDebt(t *testing.T) {
	dir := t.TempDir()
	movedLine := strings.Repeat("moved-debt-", 10)
	removedLine := strings.Repeat("removed-debt-", 9)
	previousPath := filepath.Join(dir, "previous-baseline.json")
	candidatePath := filepath.Join(dir, "candidate-baseline.json")
	writeLineBaseline(t, previousPath, lineBaselineFile{
		Schema: baselineSchema,
		Max:    100,
		Allowances: []baselineAllowance{
			{
				Path:     "docs/old-location.md",
				LineHash: repohealth.HashLine(movedLine),
				Length:   len(movedLine),
				Reason:   "existing debt",
			},
			{
				Path:     "docs/removed.md",
				LineHash: repohealth.HashLine(removedLine),
				Length:   len(removedLine),
				Reason:   "existing debt",
			},
		},
	})
	writeLineBaseline(t, candidatePath, lineBaselineFile{
		Schema: baselineSchema,
		Max:    100,
		Allowances: []baselineAllowance{
			{
				Path:     "docs/new-location.md",
				LineHash: repohealth.HashLine(movedLine),
				Length:   len(movedLine),
				Reason:   "existing debt",
			},
		},
	})

	var stdout, stderr bytes.Buffer
	exitCode := runLineLength(
		[]string{
			"--check-baseline-update", previousPath,
			"--baseline", candidatePath,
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
	for _, want := range []string{
		"line length baseline update OK",
		"previous allowances: 2",
		"candidate allowances: 1",
		"removed fingerprints:",
		repohealth.HashLine(removedLine),
		"moved fingerprints:",
		"docs/old-location.md",
		"docs/new-location.md",
	} {
		if !strings.Contains(stdout.String(), want) {
			t.Fatalf("stdout missing %q:\n%s", want, stdout.String())
		}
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
				LineHash: repohealth.HashLine(strings.Repeat("x", 101)),
				Length:   101,
				Reason:   "existing debt",
			},
		},
	})

	var stdout, stderr bytes.Buffer
	exitCode := runLineLength(
		[]string{"--root", "docs", "--max", "100", "--strict", "--baseline", baselinePath},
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
	if !strings.Contains(stderr.String(), "strict mode does not allow baseline allowances") {
		t.Fatalf("stderr missing strict baseline error:\n%s", stderr.String())
	}
}

type compactBaselineFixture struct {
	Schema        string                      `json:"schema"`
	PolicyVersion string                      `json:"policy_version"`
	Rules         compactBaselineRulesFixture `json:"rules"`
}

type compactBaselineRulesFixture struct {
	LineLength compactLineLengthRuleFixture `json:"line_length"`
}

type compactLineLengthRuleFixture struct {
	Entries []compactLineLengthEntryFixture `json:"entries"`
}

type compactLineLengthEntryFixture struct {
	Class              string   `json:"class"`
	ContentFingerprint string   `json:"content_fingerprint"`
	Occurrences        int      `json:"occurrences"`
	PathHints          []string `json:"path_hints"`
}

func compactEntryByFingerprint(
	t *testing.T,
	entries []compactLineLengthEntryFixture,
	fingerprint string,
) compactLineLengthEntryFixture {
	t.Helper()
	for _, entry := range entries {
		if entry.ContentFingerprint == fingerprint {
			return entry
		}
	}
	t.Fatalf("missing compact baseline entry for %s in %#v", fingerprint, entries)
	return compactLineLengthEntryFixture{}
}
