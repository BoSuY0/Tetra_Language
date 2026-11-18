//go:build linux

package memory_test

import (
	"fmt"
	"os"
	"strings"
	"syscall"
)

// Linux prctl(2) options. The MMF_DISABLE_THP flag belongs to the process mm:
// fork(2) children inherit it and execve(2) preserves it, so a native child
// started by this helper cannot receive transparent huge pages either.
const (
	islandNativeRowsPRSetTHPDisableV14 = 41
	islandNativeRowsPRGetTHPDisableV14 = 42
)

// islandNativeRowsDisableTHPV14 disables transparent huge pages for the whole
// fresh helper process. It changes page size only; it never changes a count,
// a mapping, or the measured RSS bound.
func islandNativeRowsDisableTHPV14() (string, error) {
	_, _, errno := syscall.RawSyscall6(syscall.SYS_PRCTL,
		islandNativeRowsPRSetTHPDisableV14, 1, 0, 0, 0, 0)
	if errno != 0 {
		return "", fmt.Errorf("prctl(PR_SET_THP_DISABLE): %v", errno)
	}
	got, _, errno := syscall.RawSyscall6(syscall.SYS_PRCTL,
		islandNativeRowsPRGetTHPDisableV14, 0, 0, 0, 0, 0)
	if errno != 0 || got != 1 {
		return "", fmt.Errorf("prctl(PR_GET_THP_DISABLE) = %d, %v", got, errno)
	}
	status, err := os.ReadFile("/proc/self/status")
	if err != nil {
		return "", err
	}
	for _, line := range strings.Split(string(status), "\n") {
		if name, value, ok := strings.Cut(line, ":"); ok && name == "THP_enabled" {
			value = strings.TrimSpace(value)
			if value != "0" {
				return "", fmt.Errorf("THP_enabled=%q after PR_SET_THP_DISABLE", value)
			}
			return "THP_enabled=0", nil
		}
	}
	// Kernels before 5.0 have no status line; PR_GET_THP_DISABLE still proved it.
	return "PR_GET_THP_DISABLE=1", nil
}
