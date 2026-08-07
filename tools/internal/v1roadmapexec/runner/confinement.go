package runner

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type ReadOnlyMount struct {
	Source string `json:"source"`
	Target string `json:"target"`
}

// ConfinementSpec names every mandatory enforcement owner. Zero values do not
// select a weaker mode; they fail before candidate creation.
type ConfinementSpec struct {
	CgroupParent     string          `json:"cgroup_parent"`
	CgroupChildID    string          `json:"cgroup_child_id"`
	MemoryMaxBytes   uint64          `json:"memory_max_bytes"`
	PIDsMax          uint64          `json:"pids_max"`
	PerProcessNOFILE uint64          `json:"per_process_nofile"`
	WallSeconds      uint64          `json:"wall_seconds"`
	WorkspaceRoot    string          `json:"workspace_root"`
	ProjectID        uint32          `json:"project_id"`
	WorkspaceBytes   uint64          `json:"workspace_bytes"`
	RootFS           string          `json:"rootfs"`
	CapsuleRoot      string          `json:"capsule_root"`
	InputMounts      []ReadOnlyMount `json:"input_mounts"`
	OutputRoot       string          `json:"output_root"`
	HomeRoot         string          `json:"home_root"`
	TempRoot         string          `json:"temp_root"`
	CacheRoot        string          `json:"cache_root"`
	EnableBrokerFD3  bool            `json:"enable_broker_fd3"`
	EnablePolicyFD4  bool            `json:"enable_policy_fd4"`
}

func ValidateConfinementSpec(spec ConfinementSpec) error {
	if spec.MemoryMaxBytes == 0 || spec.PIDsMax == 0 || spec.PerProcessNOFILE == 0 || spec.WallSeconds == 0 ||
		spec.ProjectID == 0 || spec.WorkspaceBytes == 0 || spec.CgroupChildID == "" ||
		strings.ContainsAny(spec.CgroupChildID, "/\x00") || spec.CgroupChildID == "." || spec.CgroupChildID == ".." {
		return &codedError{"CONFINEMENT_UNAVAILABLE", "cgroup, quota, memory, pid and descriptor enforcement are mandatory"}
	}
	if spec.PIDsMax > 512 || spec.PerProcessNOFILE > 1024 || spec.WallSeconds > 43200 {
		return &codedError{"CONFINEMENT_UNAVAILABLE", "P44 process limits exceed the closed profile"}
	}
	paths := []struct {
		name  string
		value string
	}{
		{"cgroup parent", spec.CgroupParent}, {"workspace", spec.WorkspaceRoot},
		{"rootfs", spec.RootFS}, {"capsule", spec.CapsuleRoot},
		{"output", spec.OutputRoot}, {"home", spec.HomeRoot},
		{"tmp", spec.TempRoot}, {"cache", spec.CacheRoot},
	}
	for _, row := range paths {
		if !filepath.IsAbs(row.value) {
			return &codedError{"CONFINEMENT_UNAVAILABLE", row.name + " must be absolute"}
		}
		if err := rejectSymlinkComponents(row.value); err != nil {
			return &codedError{"CONFINEMENT_UNAVAILABLE", fmt.Sprintf("%s is not a symlink-free existing path: %v", row.name, err)}
		}
		info, err := os.Lstat(row.value)
		if err != nil || !info.IsDir() {
			return &codedError{"CONFINEMENT_UNAVAILABLE", row.name + " must be an existing directory"}
		}
	}
	for _, row := range []struct {
		name  string
		value string
	}{
		{"rootfs", spec.RootFS}, {"output", spec.OutputRoot}, {"home", spec.HomeRoot},
		{"tmp", spec.TempRoot}, {"cache", spec.CacheRoot},
	} {
		if !pathWithin(spec.WorkspaceRoot, row.value) {
			return &codedError{"CONFINEMENT_UNAVAILABLE", row.name + " must be contained by the project-quota workspace"}
		}
	}
	seenTargets := make(map[string]struct{}, len(spec.InputMounts))
	for _, mount := range spec.InputMounts {
		if !filepath.IsAbs(mount.Source) || !strings.HasPrefix(mount.Target, "/inputs/") || filepath.Clean(mount.Target) != mount.Target {
			return &codedError{"CONFINEMENT_UNAVAILABLE", "input mounts require absolute sources and canonical /inputs targets"}
		}
		if err := rejectSymlinkComponents(mount.Source); err != nil {
			return &codedError{"CONFINEMENT_UNAVAILABLE", "input source contains a symlink"}
		}
		if _, duplicate := seenTargets[mount.Target]; duplicate {
			return &codedError{"CONFINEMENT_UNAVAILABLE", "input mount targets must be unique"}
		}
		seenTargets[mount.Target] = struct{}{}
	}
	return nil
}

func pathWithin(root, candidate string) bool {
	cleanRoot := filepath.Clean(root)
	cleanCandidate := filepath.Clean(candidate)
	return cleanCandidate == cleanRoot || strings.HasPrefix(cleanCandidate, cleanRoot+string(filepath.Separator))
}
