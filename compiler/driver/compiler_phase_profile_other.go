//go:build !linux

package driver

func readCompilerProcessRSSBytes() (uint64, bool) {
	return 0, false
}
