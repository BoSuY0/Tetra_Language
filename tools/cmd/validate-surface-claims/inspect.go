package main

import (
	"errors"
	"fmt"
	"sort"
	"strings"
)

func inspectSurfaceClaimText(
	root string,
	path string,
	text string,
	evidence surfaceClaimEvidence,
) []surfaceClaimIssue {
	rel := relativeSurfaceClaimPath(root, path)
	var issues []surfaceClaimIssue
	if containsStaleProductionEvidence(text) {
		issues = append(issues, surfaceClaimIssue{
			Path:    rel,
			Line:    lineNumberForSurfaceClaimNeedle(text, "same_commit_validated"),
			Rule:    "stale production evidence claim",
			Snippet: "production_claim=true with same_commit_validated=false",
		})
	}
	for _, clause := range surfaceClaimClauses(text) {
		lower := normalizeSurfaceClaimText(clause.Text)
		if lower == "" || surfaceClaimClauseBoundaryOnly(lower) {
			continue
		}
		issues = append(issues, inspectSurfaceClaimClause(rel, clause, lower, evidence)...)
	}
	return issues
}

func inspectSurfaceClaimClause(
	rel string,
	clause surfaceClaimClause,
	lower string,
	evidence surfaceClaimEvidence,
) []surfaceClaimIssue {
	var issues []surfaceClaimIssue
	nonClaim := surfaceClaimExplicitNonClaimContext(lower)
	snippet := strings.TrimSpace(clause.Text)
	for _, runtime := range []string{"electron", "react", "css"} {
		if containsRuntimeReplacementClaim(lower, runtime) && !nonClaim {
			issues = append(issues, surfaceClaimIssue{
				Path:    rel,
				Line:    clause.Line,
				Rule:    fmt.Sprintf("%s replacement overclaim", surfaceClaimRuntimeLabel(runtime)),
				Snippet: snippet,
			})
		}
	}
	if containsSurfaceQualityClaim(lower) && !evidence.MorphRenderedBeautySameHead && !nonClaim {
		issues = append(issues, surfaceClaimIssue{
			Path:    rel,
			Line:    clause.Line,
			Rule:    "Surface beauty/quality claim without same-commit Morph rendered beauty evidence",
			Snippet: snippet,
		})
	}
	if containsProductionMorphClaim(lower) && !nonClaim && !evidence.MorphRenderedBeautyProduct {
		issues = append(issues, surfaceClaimIssue{
			Path:    rel,
			Line:    clause.Line,
			Rule:    "production Morph overclaim without same-commit Morph rendered beauty product signoff",
			Snippet: snippet,
		})
	}
	if containsTargetProductionClaim(lower, "windows") && !evidence.WindowsProductionTargetHost &&
		!nonClaim {
		issues = append(issues, surfaceClaimIssue{
			Path:    rel,
			Line:    clause.Line,
			Rule:    "Windows Surface production claim without target-host evidence",
			Snippet: snippet,
		})
	}
	if containsTargetProductionClaim(lower, "macos") && !evidence.MacOSProductionTargetHost &&
		!nonClaim {
		issues = append(issues, surfaceClaimIssue{
			Path:    rel,
			Line:    clause.Line,
			Rule:    "macOS Surface production claim without target-host evidence",
			Snippet: snippet,
		})
	}
	if containsGPUProductionClaim(lower) && !nonClaim {
		issues = append(issues, surfaceClaimIssue{
			Path:    rel,
			Line:    clause.Line,
			Rule:    "GPU Surface production claim without evidence",
			Snippet: snippet,
		})
	}
	if containsDocsOnlyProductionClaim(lower) && !nonClaim {
		issues = append(issues, surfaceClaimIssue{
			Path:    rel,
			Line:    clause.Line,
			Rule:    "docs-only Surface production claim",
			Snippet: snippet,
		})
	}
	if containsNativeSurfaceHostPromotionClaim(lower) && !nonClaim &&
		!evidence.NativeSurfaceHostStrict {
		issues = append(issues, surfaceClaimIssue{
			Path:    rel,
			Line:    clause.Line,
			Rule:    "Native Surface Host v1 promotion without strict native-host evidence",
			Snippet: snippet,
		})
	}
	return issues
}

func surfaceClaimClauses(text string) []surfaceClaimClause {
	var clauses []surfaceClaimClause
	lineNo := 1
	for _, line := range strings.SplitAfter(text, "\n") {
		start := 0
		for i, r := range line {
			if r == '.' || r == ';' || r == '!' || r == '?' {
				if chunk := strings.TrimSpace(line[start:i]); chunk != "" {
					clauses = append(clauses, surfaceClaimClause{Text: chunk, Line: lineNo})
				}
				start = i + len(string(r))
			}
		}
		if chunk := strings.TrimSpace(line[start:]); chunk != "" {
			clauses = append(clauses, surfaceClaimClause{Text: chunk, Line: lineNo})
		}
		lineNo += strings.Count(line, "\n")
	}
	return clauses
}

func normalizeSurfaceClaimText(text string) string {
	return strings.ToLower(strings.Join(strings.Fields(text), " "))
}

func surfaceClaimClauseBoundaryOnly(lower string) bool {
	return surfaceClaimClauseSafe(lower) && !surfaceClaimPromotes(lower)
}

func surfaceClaimClauseSafe(lower string) bool {
	return containsAnySubstring(lower, []string{
		"future work",
		"remain future",
		"remains future",
		"unsupported",
		"outside",
		"without",
		"must not",
		"cannot",
		"forbid",
		"forbids",
		"reject",
		"rejected",
		"absent",
		"blocked",
		"blocker",
		"does not",
		"do not",
		"until",
		"requires real",
		"require real",
		"requires target-host",
		"require target-host",
		"only with target",
		"only with real",
		"only after",
		"only when",
		"evidence before",
		"must be false",
		"productionclaim",
		"production_claim\": false",
		"production_claim=false",
		"requires git_head evidence",
	})
}

func surfaceClaimExplicitNonClaimContext(lower string) bool {
	return containsAnySubstring(lower, []string{
		" not ",
		"not ",
		" no ",
		"no ",
		"nonclaim",
		"nonclaims",
		"non-claim",
		"non-goal",
		"must not",
		"cannot",
		"forbid",
		"forbids",
		"reject",
		"rejected",
		"absent",
		"until",
		"does not",
		"do not",
		"only after",
		"only when",
		"must be false",
		"productionclaim",
		"production_claim\": false",
		"production_claim=false",
		"requires git_head evidence",
	})
}

func containsRuntimeReplacementClaim(lower string, runtime string) bool {
	if !containsAnySubstring(lower, []string{"surface", "tetra", "electron/react/css"}) {
		return false
	}
	forms := []string{
		"full " + runtime + " replacement",
		runtime + " replacement",
		"replace " + runtime,
		"replaces " + runtime,
		"replacing " + runtime,
		"replacement for " + runtime,
	}
	if runtime == "electron" || runtime == "react" || runtime == "css" {
		forms = append(forms,
			"replace electron/react/css",
			"replaces electron/react/css",
			"replacing electron/react/css",
			"electron/react/css replacement",
		)
	}
	return containsAnySubstring(lower, forms)
}

func surfaceClaimRuntimeLabel(runtime string) string {
	switch runtime {
	case "css":
		return "CSS"
	case "electron":
		return "Electron"
	case "react":
		return "React"
	default:
		return runtime
	}
}

func containsGPUProductionClaim(lower string) bool {
	return strings.Contains(lower, "surface") &&
		strings.Contains(lower, "gpu") &&
		surfaceClaimPromotes(lower)
}

func containsDocsOnlyProductionClaim(lower string) bool {
	return strings.Contains(lower, "surface") &&
		strings.Contains(lower, "docs-only") &&
		surfaceClaimPromotes(lower)
}

func containsNativeSurfaceHostPromotionClaim(lower string) bool {
	if surfaceClaimArtifactContext(lower) {
		return false
	}
	if !containsNativeSurfaceHostReference(lower) {
		return false
	}
	return surfaceClaimPromotes(lower)
}

func containsNativeSurfaceHostReference(lower string) bool {
	return containsAnySubstring(lower, []string{
		"native surface host",
		"native-host",
		"native host v1",
		"tetra.surface.native-host.v1",
		"linux-x64-native-surface-host-v1",
		"linux-x64-native-host",
	})
}

func containsStaleProductionEvidence(text string) bool {
	compact := compactSurfaceClaimText(text)
	return strings.Contains(compact, `"production_claim":true`) &&
		(strings.Contains(compact, `"same_commit_validated":false`) ||
			strings.Contains(compact, `"stale_evidence":true`))
}

func compactSurfaceClaimText(text string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(text) {
		if r == ' ' || r == '\n' || r == '\r' || r == '\t' {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

func lineNumberForSurfaceClaimNeedle(text string, needle string) int {
	lower := strings.ToLower(text)
	index := strings.Index(lower, strings.ToLower(needle))
	if index < 0 {
		return 1
	}
	return 1 + strings.Count(text[:index], "\n")
}

func containsProductionMorphClaim(lower string) bool {
	if !strings.Contains(lower, "morph") {
		return false
	}
	if containsAnySubstring(lower, []string{
		`"production_claim": true`,
		`"production_claim":true`,
		"production_claim=true",
		"production morph",
		"morph production",
		"production-ready morph",
		"morph production-ready",
		"morph is production-ready",
		"morph is ready for production",
		"morph ready for production",
		"morph production support",
		"production support for morph",
		"production-supported morph",
		"morph production-supported",
		"morph prod_stable_scoped",
	}) {
		return true
	}
	return false
}

func containsSurfaceQualityClaim(lower string) bool {
	if surfaceClaimArtifactContext(lower) {
		return false
	}
	if containsRuntimeQualityClaim(lower, "electron") ||
		containsRuntimeQualityClaim(lower, "react") {
		return true
	}
	if containsPixelPerfectSurfaceClaim(lower) {
		return true
	}
	if containsMorphBeautyClaim(lower) {
		return true
	}
	return false
}

func surfaceClaimArtifactContext(lower string) bool {
	return containsAnySubstring(lower, []string{
		`"path"`,
		`"root"`,
		`"command_line"`,
		"/reports/",
		"reports/",
		"--report-dir",
	})
}

func containsRuntimeQualityClaim(lower string, runtime string) bool {
	if !strings.Contains(lower, runtime) {
		return false
	}
	if !containsAnySubstring(lower, []string{
		runtime + "-quality",
		runtime + " quality",
		runtime + " grade",
		runtime + "-grade",
	}) {
		return false
	}
	return containsAnySubstring(lower, []string{
		"surface",
		"tetra",
		"ui",
		"user interface",
		"app shell",
	})
}

func containsPixelPerfectSurfaceClaim(lower string) bool {
	if !containsAnySubstring(lower, []string{"pixel-perfect", "pixel perfect"}) {
		return false
	}
	return containsAnySubstring(lower, []string{
		"surface",
		"tetra",
		"ui",
		"user interface",
		"morph",
		"rendering",
	})
}

func containsMorphBeautyClaim(lower string) bool {
	if !strings.Contains(lower, "morph") || !strings.Contains(lower, "beauty") {
		return false
	}
	return surfaceClaimPromotes(lower) ||
		containsAnySubstring(lower, []string{
			"beauty is proven",
			"beauty is guaranteed",
			"beauty is ready",
			"beauty layer is proven",
			"beauty layer is ready",
			"can be described as the rendered beauty layer",
			"is the rendered beauty layer",
			"has morph rendered beauty",
			"morph rendered beauty is proven",
			"morph rendered beauty is available",
			"production beauty",
			"product beauty",
		})
}

func containsTargetProductionClaim(lower string, target string) bool {
	return strings.Contains(lower, "surface") &&
		strings.Contains(lower, target) &&
		surfaceClaimPromotes(lower)
}

func surfaceClaimPromotes(lower string) bool {
	return containsAnySubstring(lower, []string{
		"release-ready",
		"release ready",
		"production-supported",
		"production supported",
		"production support",
		"prod_stable_scoped",
		"ready",
	}) ||
		containsSurfaceClaimWord(lower, "current") ||
		containsSurfaceClaimWord(lower, "production") ||
		containsSurfaceClaimWord(lower, "supported")
}

func containsSurfaceClaimWord(lower string, word string) bool {
	for _, field := range strings.FieldsFunc(lower, func(r rune) bool {
		return r < 'a' || r > 'z'
	}) {
		if field == word {
			return true
		}
	}
	return false
}

func containsAnySubstring(text string, needles []string) bool {
	for _, needle := range needles {
		if strings.Contains(text, needle) {
			return true
		}
	}
	return false
}

func surfaceClaimIssuesError(issues []surfaceClaimIssue) error {
	sort.Slice(issues, func(i, j int) bool {
		if issues[i].Path != issues[j].Path {
			return issues[i].Path < issues[j].Path
		}
		if issues[i].Line != issues[j].Line {
			return issues[i].Line < issues[j].Line
		}
		return issues[i].Rule < issues[j].Rule
	})
	const maxIssues = 20
	var b strings.Builder
	fmt.Fprintf(&b, "surface claim validation failed: %d issue(s)", len(issues))
	limit := len(issues)
	if limit > maxIssues {
		limit = maxIssues
	}
	for i := 0; i < limit; i++ {
		issue := issues[i]
		fmt.Fprintf(&b, "; %s:%d: %s", issue.Path, issue.Line, issue.Rule)
		if issue.Snippet != "" {
			fmt.Fprintf(&b, ": %q", trimSurfaceClaimSnippet(issue.Snippet))
		}
	}
	if len(issues) > maxIssues {
		fmt.Fprintf(&b, "; and %d more", len(issues)-maxIssues)
	}
	return errors.New(b.String())
}

func trimSurfaceClaimSnippet(snippet string) string {
	snippet = strings.Join(strings.Fields(snippet), " ")
	if len(snippet) <= 180 {
		return snippet
	}
	return snippet[:177] + "..."
}
