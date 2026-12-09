package buildnative

import (
	"os/exec"
	"sync"
)

var (
	lldLookupOnce sync.Once
	lldAvailable  bool
	lookPathLLD   = func() (string, error) { return exec.LookPath("ld.lld") }
)

func hasLLD() bool {
	lldLookupOnce.Do(func() {
		_, err := lookPathLLD()
		lldAvailable = err == nil
	})
	return lldAvailable
}

func defaultFreestandingLinker() string {
	if hasLLD() {
		return "ld.lld"
	}
	return "ld"
}

func defaultCCLinkerArgs(target, explicitLinker string) []string {
	switch explicitLinker {
	case "":
		if target == "linux-x64" && hasLLD() {
			return []string{"-fuse-ld=lld"}
		}
	case "ld":
		if target == "linux-x64" {
			return []string{"-fuse-ld=bfd"}
		}
	case "lld":
		return []string{"-fuse-ld=lld"}
	}
	return nil
}
