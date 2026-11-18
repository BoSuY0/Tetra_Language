//go:build !linux || !amd64

package testkit

import (
	"testing"
	"time"
)

func RequireNativeLightSoakV19(t *testing.T, path string, virtualKiB, residentKiB int64,
	deadline time.Duration,
) {
	t.Helper()
	t.Skip("light native soak measurements require linux/amd64")
}
