//go:build !amd64

package main

import (
	"fmt"
	"runtime"
)

func captureNativeSnapshot() (AMDSnapshot, error) {
	return AMDSnapshot{}, fmt.Errorf(
		"live AMD CPUID capture requires amd64; current architecture is %s",
		runtime.GOARCH,
	)
}
