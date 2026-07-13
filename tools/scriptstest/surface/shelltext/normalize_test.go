package shelltext

import "testing"

func TestNormalizeJoinsShellContinuationsWithoutChangingTokenOrder(t *testing.T) {
	t.Parallel()

	script := "first --report \\\n  \"$report\"\nsecond\nthird"
	got := Normalize(script)
	if !Contains(got, `first --report "$report"`) {
		t.Fatalf("normalized script lost continued command: %q", got)
	}
	first := Index(got, `first --report "$report"`)
	second := Index(got, "second")
	third := Index(got, "third")
	if first < 0 || second <= first || third <= second {
		t.Fatalf("normalized token order changed: %q", got)
	}
}

func TestNormalizeJoinsAdjacentQuotedRegexFragments(t *testing.T) {
	t.Parallel()

	script := "go test -run 'SurfaceClose|'\\\n'BrowserCleanup|SafeViewLifetime'"
	if !Contains(script, "'SurfaceClose|BrowserCleanup|SafeViewLifetime'") {
		t.Fatalf("normalized script did not join adjacent quoted fragments: %q", Normalize(script))
	}
}

func TestNormalizeTreatsWrappedUsageTextAsEquivalentWhitespace(t *testing.T) {
	t.Parallel()

	script := "Usage: gate [--report-dir DIR]\n  [--source PATH]"
	if !Contains(script, "Usage: gate [--report-dir DIR] [--source PATH]") {
		t.Fatalf("normalized script did not collapse wrapped usage text: %q", Normalize(script))
	}
}

func TestCountCountsEquivalentContinuedCommands(t *testing.T) {
	t.Parallel()

	script := "run --report \\\n  one\nrun --report two"
	if got := Count(script, "run --report"); got != 2 {
		t.Fatalf("continued command count = %d, want 2", got)
	}
}

func TestNormalizeJoinsContinuationInsideQuotedPathWithoutSpace(t *testing.T) {
	t.Parallel()

	script := "source=\"surface_reference_dialog_\\\nnotification.tetra\""
	if !Contains(script, "surface_reference_dialog_notification.tetra") {
		t.Fatalf("normalized quoted path contains a synthetic space: %q", Normalize(script))
	}
}

func TestNormalizeTreatsRedirectionSpacingAsEquivalent(t *testing.T) {
	t.Parallel()

	script := `cat >"$summary_path" <<JSON`
	if !Contains(script, `cat > "$summary_path" <<JSON`) {
		t.Fatalf("normalized redirection kept representation-only spacing: %q", Normalize(script))
	}
}
