//go:build linux && amd64

package controlseal

func domainVerdictMonotonicNowV3() (uint64, error) {
	return monotonicNowV1()
}
