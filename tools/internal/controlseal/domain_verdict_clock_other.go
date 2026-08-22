//go:build !linux || !amd64

package controlseal

func domainVerdictMonotonicNowV3() (uint64, error) {
	return 0, failure("CSE3010", "domain verdict requires Linux x86-64 monotonic authority")
}
