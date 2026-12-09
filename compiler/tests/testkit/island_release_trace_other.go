//go:build !linux || !amd64

package testkit

import "testing"

func RequireIslandNativeReleaseV2(t *testing.T, path string, wantExit int, wantStderr string) {
	t.Helper()
	t.Skip("Island backing release tracing requires linux/amd64")
}

func RequireIslandNativeFatalV2(t *testing.T, path string) {
	t.Helper()
	t.Skip("Island backing release tracing requires linux/amd64")
}
