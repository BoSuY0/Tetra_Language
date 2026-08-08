package release_v030_static

import (
	"testing"

	fixture "tetra_language/tools/scriptstest/release_v030/static/internal/staticfixture"
)

func assertLegacyFileRemoved(t *testing.T, rel, mustUse string) {
	t.Helper()
	fixture.AssertLegacyFileRemoved(t, rel, mustUse)
}

func assertNoLegacyMention(t *testing.T, text, legacy, where string) {
	t.Helper()
	fixture.AssertNoLegacyMention(t, text, legacy, where)
}

func repoRoot(t *testing.T) string {
	t.Helper()
	return fixture.RepoRoot(t)
}

func releaseV030FakeRepo(t *testing.T) string {
	t.Helper()
	return fixture.FakeRepo(t)
}

func releaseV030RunnableFakeRepo(t *testing.T, unstableSeedRows []string) string {
	t.Helper()
	return fixture.RunnableFakeRepo(t, unstableSeedRows)
}

func runReleaseV030Gate(t *testing.T, root string, args ...string) ([]byte, error) {
	t.Helper()
	return fixture.RunGate(t, root, args...)
}

func runReleaseV030RunnableGate(t *testing.T, root, reportDir string) ([]byte, error) {
	t.Helper()
	return fixture.RunRunnableGate(t, root, reportDir)
}

func runReleaseV030RunnableGateWithEnv(
	t *testing.T,
	root, reportDir string,
	env []string,
) ([]byte, error) {
	t.Helper()
	return fixture.RunRunnableGateWithEnv(t, root, reportDir, env)
}

func envHasPrefix(env []string, prefix string) bool {
	return fixture.EnvHasPrefix(env, prefix)
}

func filteredReleaseV030GateEnv() []string {
	return fixture.FilteredGateEnv()
}

func installReleaseV030SummaryEchoingGo(t *testing.T, root string) {
	t.Helper()
	fixture.InstallSummaryEchoingGo(t, root)
}

func installReleaseV030CanonicalArtifactGo(t *testing.T, root string) {
	t.Helper()
	fixture.InstallCanonicalArtifactGo(t, root)
}

func installReleaseV030CIMissingSignoffFailingFinalArtifactHashGo(t *testing.T, root string) {
	t.Helper()
	fixture.InstallCIMissingSignoffFailingFinalArtifactHashGo(t, root)
}

func installReleaseV030FailingFinalArtifactHashGo(t *testing.T, root string) {
	t.Helper()
	fixture.InstallFailingFinalArtifactHashGo(t, root)
}

func installReleaseV030FailingSecurityReviewSha256(t *testing.T, root string) {
	t.Helper()
	fixture.InstallFailingSecurityReviewSha256(t, root)
}

func installReleaseV030PortablePythonCanonicalizers(t *testing.T, root string) string {
	t.Helper()
	return fixture.InstallPortablePythonCanonicalizers(t, root)
}
