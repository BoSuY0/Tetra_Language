package workflows

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReleasePackagesWorkflowSupportsNonPublishingDryRun(t *testing.T) {
	raw, err := os.ReadFile(
		filepath.Join(repoRoot(t), ".github", "workflows", "release-packages.yml"),
	)
	if err != nil {
		t.Fatalf("read release-packages workflow: %v", err)
	}
	text := string(raw)
	for _, want := range []string{
		"dry_run:",
		"Build packages and release evidence without creating a GitHub",
		"Release, pushing GHCR, or updating Homebrew",
		("RELEASE_DRY_RUN: ${{ github.event_name == 'workflow_dispatch' " +
			"&& inputs.dry_run && 'true' || 'false' }}"),
		"name: Dry-run package proof",
		"if: env.RELEASE_DRY_RUN == 'true'",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("release-packages workflow missing dry-run detail %q", want)
		}
	}

	actorGate := releaseStepWindow(
		text,
		"name: Actor runtime foundation release gate",
		"name: Memory100 prod-stable gate",
	)
	if strings.Contains(actorGate, "RELEASE_DRY_RUN") {
		t.Fatalf("actor runtime foundation gate must still run during release package dry-run")
	}
	for _, externalStep := range []struct {
		name string
		next string
		want string
	}{
		{
			name: "name: Create or update GitHub Release",
			next: "name: Build container image",
			want: "if: env.RELEASE_DRY_RUN != 'true'",
		},
		{
			name: "name: Publish GHCR image",
			next: "name: Update Homebrew tap",
			want: "if: steps.meta.outputs.publish_container == 'true' && env.RELEASE_DRY_RUN != 'true'",
		},
		{
			name: "name: Update Homebrew tap",
			next: "name: release-packages-dry-run-end",
			want: "if: env.UPDATE_HOMEBREW_TAP == 'true' && env.RELEASE_DRY_RUN != 'true'",
		},
	} {
		section := releaseStepWindow(text, externalStep.name, externalStep.next)
		if !strings.Contains(section, externalStep.want) {
			t.Fatalf(
				"release-packages workflow external step %q missing dry-run guard %q",
				externalStep.name,
				externalStep.want,
			)
		}
	}
}

func TestReleasePackagesWorkflowBindsPublishedArtifactsToCurrentCommit(t *testing.T) {
	raw, err := os.ReadFile(
		filepath.Join(repoRoot(t), ".github", "workflows", "release-packages.yml"),
	)
	if err != nil {
		t.Fatalf("read release-packages workflow: %v", err)
	}
	text := string(raw)
	for _, want := range []string{
		"name: tetra-${{ steps.meta.outputs.version }}-${{ github.sha }}-release-packages",
		`existing_target="$(`,
		`gh release view "$version" --json targetCommitish -q .targetCommitish`,
		`if [[ "$existing_target" != "$GITHUB_SHA" ]]; then`,
		`release target $existing_target does not match current commit $GITHUB_SHA`,
		`--target "$GITHUB_SHA"`,
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("release-packages workflow missing same-commit publish guard %q", want)
		}
	}
}

func TestReleasePackagesWorkflowMakesManualContainerPublishOptIn(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(repoRoot(t), ".github", "workflows", "release-packages.yml"))
	if err != nil {
		t.Fatalf("read release-packages workflow: %v", err)
	}
	text := string(raw)
	for _, want := range []string{
		"publish_container:",
		"description: \"Publish the release image to GHCR; tag releases always publish\"",
		"default: false",
			`publish_container="${{ inputs.publish_container }}"`,
			`if [[ "${GITHUB_EVENT_NAME}" != "workflow_dispatch" ]]; then`,
			`publish_container="true"`,
			`echo "publish_container=${publish_container}"`,
			`PUBLISH_CONTAINER="${{ steps.meta.outputs.publish_container }}"`,
		`publish_container = os.environ["PUBLISH_CONTAINER"] == "true"`,
			"Container publishing was not requested for this manual ",
			"workflow run.\\n",
		"if: steps.meta.outputs.publish_container == 'true'",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("release-packages workflow missing manual container publish guard %q", want)
		}
	}
}

func TestReleasePackagesWorkflowSupportsSafeManualDryRun(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(repoRoot(t), ".github", "workflows", "release-packages.yml"))
	if err != nil {
		t.Fatalf("read release-packages workflow: %v", err)
	}
	text := string(raw)
	dispatchSection := releaseStepWindow(text, "workflow_dispatch:", "permissions:")
	dryRunInput := releaseStepWindow(dispatchSection, "dry_run:", "update_homebrew_tap:")
	for _, want := range []string{
		"dry_run:",
		"description: >-",
		"Build packages and release evidence without creating a GitHub",
		"Release, pushing GHCR, or updating Homebrew",
		"required: true",
		"type: boolean",
		"default: true",
	} {
		if !strings.Contains(dryRunInput, want) {
			t.Fatalf("release-packages workflow missing dry_run workflow_dispatch input detail %q", want)
		}
	}
	for _, want := range []string{
		("RELEASE_DRY_RUN: ${{ github.event_name == 'workflow_dispatch' " +
			"&& inputs.dry_run && 'true' || 'false' }}"),
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("release-packages workflow missing dry_run env detail %q", want)
		}
	}

	releaseStep := releaseStepWindow(
		text,
		"name: Create or update GitHub Release",
		"name: Build container image",
	)
	if !strings.Contains(releaseStep, "if: env.RELEASE_DRY_RUN != 'true'") {
		t.Fatalf("GitHub Release publish step must be guarded by non-dry-run env")
	}
	buildStep := releaseStepWindow(text, "name: Build container image", "name: Publish GHCR image")
	if !strings.Contains(buildStep, "if: steps.meta.outputs.publish_container == 'true'") {
		t.Fatalf("container image build step must require publish intent")
	}
	publishStep := releaseStepWindow(text, "name: Publish GHCR image", "name: Update Homebrew tap")
	if !strings.Contains(
		publishStep,
		"if: steps.meta.outputs.publish_container == 'true' && env.RELEASE_DRY_RUN != 'true'",
	) {
		t.Fatalf("container publish step must require publish intent and non-dry-run env")
	}
	homebrewStep := releaseStepWindow(text, "name: Update Homebrew tap", "shell: bash")
	if !strings.Contains(
		homebrewStep,
		"if: env.UPDATE_HOMEBREW_TAP == 'true' && env.RELEASE_DRY_RUN != 'true'",
	) {
		t.Fatalf("Homebrew tap update step must require update intent and non-dry-run metadata output")
	}

	artifactIdx := strings.Index(text, "name: Upload package artifacts")
	releaseIdx := strings.Index(text, "name: Create or update GitHub Release")
	if artifactIdx < 0 || releaseIdx < 0 || artifactIdx > releaseIdx {
		t.Fatalf("package artifacts must upload before publishing")
	}
	artifactStep := releaseStepWindow(
		text,
		"name: Upload package artifacts",
		"name: Create or update GitHub Release",
	)
	if strings.Contains(artifactStep, "dry_run") || strings.Contains(artifactStep, "if:") {
		t.Fatalf("package artifact upload must remain active during dry-run")
	}
	for _, want := range []string{
		"push:",
		"tags:",
		`- "v*.*.*"`,
		("RELEASE_DRY_RUN: ${{ github.event_name == 'workflow_dispatch' " +
			"&& inputs.dry_run && 'true' || 'false' }}"),
			`publish_container="${{ inputs.publish_container }}"`,
			`if [[ "${GITHUB_EVENT_NAME}" != "workflow_dispatch" ]]; then`,
			`publish_container="true"`,
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("release-packages workflow missing tag-push preservation detail %q", want)
		}
	}
}

func TestReleasePackagesWorkflowReleaseNotesDeclarePerformanceNonClaims(t *testing.T) {
	raw, err := os.ReadFile(
		filepath.Join(repoRoot(t), ".github", "workflows", "release-packages.yml"),
	)
	if err != nil {
		t.Fatalf("read release-packages workflow: %v", err)
	}
	text := string(raw)
	for _, want := range []string{
		"No fastest-language, official benchmark, target parity, or broad",
		"zero-cost performance claim is made by these package notes.",
		"Memory production evidence remains Linux-x64 scoped unless a",
		"target-specific runtime gate says otherwise.",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("release-packages workflow release notes missing nonclaim %q", want)
		}
	}
}
