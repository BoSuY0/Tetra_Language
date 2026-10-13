//go:build !linux || !amd64

package testkit

import "testing"

func RequireGlobalOwnedNativeReleaseV7(t *testing.T, path string, wantExit int,
	wantBirths uint64,
) {
	t.Helper()
	t.Skip("global-owned provider tracing requires linux/amd64")
}
