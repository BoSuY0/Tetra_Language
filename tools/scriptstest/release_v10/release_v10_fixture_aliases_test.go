package release_v10

import (
	"testing"

	fixture "tetra_language/tools/scriptstest/release_v10/internal/releasefixture"
)

type webSmokeScriptReport = fixture.WebSmokeScriptReport

func releaseV10GateFakeRepo(t *testing.T) string {
	t.Helper()
	return fixture.GateFakeRepo(t)
}

func releaseV10WASISmokeFakeRepo(t *testing.T) string {
	t.Helper()
	return fixture.WASISmokeFakeRepo(t)
}

func releaseV10WebSmokeFakeRepo(t *testing.T) string {
	t.Helper()
	return fixture.WebSmokeFakeRepo(t)
}

func writeToolWrapper(t *testing.T, root, name string) {
	t.Helper()
	fixture.WriteToolWrapper(t, root, name)
}

func writeReleaseV10FakeBrowser(t *testing.T, root, name string) {
	t.Helper()
	fixture.WriteFakeBrowser(t, root, name)
}

func runReleaseV10WebSmoke(t *testing.T, root string, args ...string) ([]byte, error) {
	t.Helper()
	return fixture.RunWebSmoke(t, root, args...)
}

func readWebSmokeReport(t *testing.T, reportPath string) webSmokeScriptReport {
	t.Helper()
	return fixture.ReadWebSmokeReport(t, reportPath)
}
