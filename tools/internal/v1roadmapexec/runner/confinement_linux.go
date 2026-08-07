//go:build linux && amd64

package runner

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
)

type mountInfo struct {
	target       string
	source       string
	filesystem   string
	mountOptions string
	superOptions string
}

// ProbeConfinement is read-only. It proves that all required Linux primitives
// are exposed to the current controller; uncertainty fails closed.
func ProbeConfinement(spec ConfinementSpec) error {
	if err := ValidateConfinementSpec(spec); err != nil {
		return err
	}
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		return &codedError{"CONFINEMENT_UNAVAILABLE", "WK-EXE-02 confinement is bound to linux-x64"}
	}
	if os.Geteuid() != 0 {
		value, err := os.ReadFile("/proc/sys/kernel/unprivileged_userns_clone")
		if err != nil || strings.TrimSpace(string(value)) != "1" {
			return &codedError{"CONFINEMENT_UNAVAILABLE", "unprivileged user namespaces are unavailable"}
		}
	}
	mounts, err := readMountInfo()
	if err != nil {
		return &codedError{"CONFINEMENT_UNAVAILABLE", err.Error()}
	}
	cgroupMount, ok := containingMount(mounts, spec.CgroupParent)
	if !ok || cgroupMount.filesystem != "cgroup2" {
		return &codedError{"CONFINEMENT_UNAVAILABLE", "cgroup parent is not on cgroup v2"}
	}
	controllers, err := os.ReadFile(filepath.Join(spec.CgroupParent, "cgroup.controllers"))
	if err != nil || !wordPresent(string(controllers), "memory") || !wordPresent(string(controllers), "pids") {
		return &codedError{"CONFINEMENT_UNAVAILABLE", "delegated cgroup lacks memory or pids controller"}
	}
	subtree, err := os.ReadFile(filepath.Join(spec.CgroupParent, "cgroup.subtree_control"))
	if err != nil || !wordPresent(string(subtree), "memory") || !wordPresent(string(subtree), "pids") {
		return &codedError{"CONFINEMENT_UNAVAILABLE", "delegated cgroup has not enabled memory and pids subtree controllers"}
	}
	if err := syscall.Access(spec.CgroupParent, 2); err != nil {
		return &codedError{"CONFINEMENT_UNAVAILABLE", "cgroup parent is not delegated writable authority"}
	}
	workspaceMount, ok := containingMount(mounts, spec.WorkspaceRoot)
	if !ok || (workspaceMount.filesystem != "xfs" && workspaceMount.filesystem != "ext4") {
		return &codedError{"CONFINEMENT_UNAVAILABLE", "workspace filesystem lacks supported project-quota enforcement"}
	}
	options := workspaceMount.mountOptions + "," + workspaceMount.superOptions
	if !optionPresent(options, "prjquota") && !optionPresent(options, "pquota") {
		return &codedError{"CONFINEMENT_UNAVAILABLE", "project quotas are not enabled on the workspace mount"}
	}
	for _, namespace := range []string{"user", "mnt", "pid", "net"} {
		if _, err := os.Lstat(filepath.Join("/proc/self/ns", namespace)); err != nil {
			return &codedError{"CONFINEMENT_UNAVAILABLE", "required namespace handle is unavailable: " + namespace}
		}
	}
	return nil
}

func readMountInfo() ([]mountInfo, error) {
	file, err := os.Open("/proc/self/mountinfo")
	if err != nil {
		return nil, err
	}
	defer file.Close()
	var result []mountInfo
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 4096), 1<<20)
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		separator := -1
		for index, field := range fields {
			if field == "-" {
				separator = index
				break
			}
		}
		if separator < 6 || separator+3 >= len(fields) {
			return nil, fmt.Errorf("malformed mountinfo row")
		}
		result = append(result, mountInfo{
			target: decodeMountInfoPath(fields[4]), filesystem: fields[separator+1], source: decodeMountInfoPath(fields[separator+2]),
			mountOptions: fields[5], superOptions: fields[separator+3],
		})
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return result, nil
}

func containingMount(mounts []mountInfo, target string) (mountInfo, bool) {
	clean := filepath.Clean(target)
	var best mountInfo
	found := false
	for _, mount := range mounts {
		prefix := filepath.Clean(mount.target)
		if clean != prefix && !strings.HasPrefix(clean, prefix+string(filepath.Separator)) {
			continue
		}
		if !found || len(prefix) > len(best.target) {
			best = mount
			found = true
		}
	}
	return best, found
}

func decodeMountInfoPath(value string) string {
	replacer := strings.NewReplacer("\\040", " ", "\\011", "\t", "\\012", "\n", "\\134", "\\")
	return replacer.Replace(value)
}

func wordPresent(value, want string) bool {
	for _, field := range strings.Fields(value) {
		if field == want {
			return true
		}
	}
	return false
}

func optionPresent(value, want string) bool {
	for _, field := range strings.Split(value, ",") {
		if field == want {
			return true
		}
	}
	return false
}

func parseUintFile(path string) (uint64, error) {
	input, err := os.ReadFile(path)
	if err != nil {
		return 0, err
	}
	return strconv.ParseUint(strings.TrimSpace(string(input)), 10, 64)
}
