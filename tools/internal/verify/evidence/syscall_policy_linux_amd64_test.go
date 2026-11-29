//go:build linux && amd64

package evidence

import (
	"bufio"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
)

func TestSyscallPolicy(t *testing.T) {
	for number, policy := range syscallPolicyTable {
		if policy.name == "" || policy.class > syscallRefuse {
			t.Fatalf("syscall %d has no policy: %+v", number, policy)
		}
		if strings.HasPrefix(policy.name, "reserved_") && policy.class != syscallRefuse {
			t.Fatalf("reserved syscall %d is not refused", number)
		}
	}
	for _, tc := range []struct {
		number uint64
		name   string
		class  uint8
	}{
		{syscall.SYS_OPENAT, "openat", syscallObserve},
		{syscall.SYS_GETDENTS64, "getdents64", syscallObserve},
		{syscall.SYS_CONNECT, "connect", syscallObserve},
		{syscall.SYS_READ, "read", syscallOther},
		{syscall.SYS_MMAP, "mmap", syscallOther},
		{425, "io_uring_setup", syscallRefuse},
		{303, "name_to_handle_at", syscallRefuse},
		{304, "open_by_handle_at", syscallRefuse},
		{syscall.SYS_PTRACE, "ptrace", syscallRefuse},
		{468, "unknown", syscallRefuse},
	} {
		policy := policyForSyscall(tc.number)
		if policy.name != tc.name || policy.class != tc.class {
			t.Errorf("syscall %d: got %+v, want %s/%d", tc.number, policy, tc.name, tc.class)
		}
	}
}

func TestSyscallPolicyMatchesToolchains(t *testing.T) {
	constPattern := regexp.MustCompile(`^\s*SYS_([A-Z0-9_]+)\s*=\s*([0-9]+)\s*$`)
	check := func(path string) int {
		t.Helper()
		file, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		defer file.Close()
		count := 0
		scanner := bufio.NewScanner(file)
		for scanner.Scan() {
			parts := constPattern.FindStringSubmatch(scanner.Text())
			if len(parts) == 0 {
				continue
			}
			number, err := strconv.Atoi(parts[2])
			if err != nil || number >= len(syscallPolicyTable) {
				continue
			}
			count++
			if got, want := syscallPolicyTable[number].name, strings.ToLower(parts[1]); got != want {
				t.Errorf("%s: syscall %d = %q, table = %q", path, number, want, got)
			}
		}
		if err := scanner.Err(); err != nil {
			t.Fatal(err)
		}
		return count
	}
	standard := filepath.Join(runtime.GOROOT(), "src", "syscall", "zsysnum_linux_amd64.go")
	if count := check(standard); count < 303 {
		t.Fatalf("only %d syscall constants checked in %s", count, standard)
	} else {
		t.Logf("standard syscall package: %d names; later constants are not published", count)
	}
	moduleCache := os.Getenv("GOMODCACHE")
	if moduleCache == "" {
		moduleCache = filepath.Join(os.Getenv("HOME"), "go", "pkg", "mod")
	}
	paths, err := filepath.Glob(filepath.Join(moduleCache, "golang.org", "x", "sys@*", "unix",
		"zsysnum_linux_amd64.go"))
	if err != nil {
		t.Fatal(err)
	}
	maxCount := 0
	for _, path := range paths {
		maxCount = max(maxCount, check(path))
	}
	if len(paths) == 0 {
		t.Log("x/sys is not in the module cache")
	} else {
		t.Logf("x/sys: %d cached versions; up to %d table names checked", len(paths), maxCount)
	}
}
