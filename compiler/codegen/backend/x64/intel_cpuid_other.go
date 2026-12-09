//go:build !amd64

package x64

import (
	"fmt"
	"runtime"
)

func captureHostIntelCPUIDSnapshot() (IntelCPUIDSnapshot, error) {
	return IntelCPUIDSnapshot{}, fmt.Errorf(
		"intel target detection: host CPUID capture is unavailable on %s",
		runtime.GOARCH,
	)
}
