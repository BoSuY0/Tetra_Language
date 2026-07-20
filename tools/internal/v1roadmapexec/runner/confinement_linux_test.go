//go:build linux && amd64

package runner

import (
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"unsafe"
)

func TestLinuxConfinementSpecRejectsMissingEnforcementAndSymlinkRoots(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	makeDir := func(name string) string {
		value := filepath.Join(root, name)
		if err := os.Mkdir(value, 0o700); err != nil {
			t.Fatal(err)
		}
		return value
	}
	workspace := makeDir("workspace")
	makeWorkspaceDir := func(name string) string {
		value := filepath.Join(workspace, name)
		if err := os.Mkdir(value, 0o700); err != nil {
			t.Fatal(err)
		}
		return value
	}
	spec := ConfinementSpec{
		CgroupParent: filepath.Join(root, "cgroup"), CgroupChildID: "attempt-1",
		MemoryMaxBytes: 1024, PIDsMax: 4, PerProcessNOFILE: 64, WallSeconds: 1,
		WorkspaceRoot: workspace, ProjectID: 1001, WorkspaceBytes: 4096,
		RootFS: makeWorkspaceDir("rootfs"), CapsuleRoot: makeDir("capsule"),
		OutputRoot: makeWorkspaceDir("output"), HomeRoot: makeWorkspaceDir("home"),
		TempRoot: makeWorkspaceDir("tmp"), CacheRoot: makeWorkspaceDir("cache"),
	}
	if err := os.Mkdir(spec.CgroupParent, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := ValidateConfinementSpec(spec); err != nil {
		t.Fatalf("valid shape rejected: %v", err)
	}

	missingQuota := spec
	missingQuota.ProjectID = 0
	if err := ValidateConfinementSpec(missingQuota); ErrorCode(err) != "CONFINEMENT_UNAVAILABLE" {
		t.Fatalf("missing project quota error = %v", err)
	}
	missingCgroup := spec
	missingCgroup.PIDsMax = 0
	if err := ValidateConfinementSpec(missingCgroup); ErrorCode(err) != "CONFINEMENT_UNAVAILABLE" {
		t.Fatalf("missing pids enforcement error = %v", err)
	}
	missingWall := spec
	missingWall.WallSeconds = 0
	if err := ValidateConfinementSpec(missingWall); ErrorCode(err) != "CONFINEMENT_UNAVAILABLE" {
		t.Fatalf("missing wall enforcement error = %v", err)
	}
	link := filepath.Join(root, "capsule-link")
	if err := os.Symlink(spec.CapsuleRoot, link); err != nil {
		t.Fatal(err)
	}
	symlinked := spec
	symlinked.CapsuleRoot = link
	if err := ValidateConfinementSpec(symlinked); ErrorCode(err) != "CONFINEMENT_UNAVAILABLE" {
		t.Fatalf("symlink root error = %v", err)
	}
}

func TestLinuxConfinementProbeIsEitherEnforceableOrFailsClosed(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	spec := ConfinementSpec{
		CgroupParent: "/sys/fs/cgroup", CgroupChildID: "tetra-probe",
		MemoryMaxBytes: 1024, PIDsMax: 1, PerProcessNOFILE: 32, WallSeconds: 1,
		WorkspaceRoot: root, ProjectID: 1001, WorkspaceBytes: 4096,
		RootFS: root, CapsuleRoot: root, OutputRoot: root,
		HomeRoot: root, TempRoot: root, CacheRoot: root,
	}
	err := ProbeConfinement(spec)
	if err != nil && ErrorCode(err) != "CONFINEMENT_UNAVAILABLE" {
		t.Fatalf("probe returned non-closed error: %v", err)
	}
}

func TestLinuxQuotaABISizesMatchKernelHeaders(t *testing.T) {
	t.Parallel()
	if got := unsafe.Sizeof(fsXAttr{}); got != 28 {
		t.Fatalf("fsxattr size = %d, want 28", got)
	}
	if got := unsafe.Sizeof(fsDiskQuota{}); got != 112 {
		t.Fatalf("fs_disk_quota size = %d, want 112", got)
	}
}

func TestLinuxSeccompDeniesDirectNetworkSocket(t *testing.T) {
	if os.Getenv("TETRA_SECCOMP_HELPER") == "1" {
		if err := setNoNewPrivilegesAndDropCaps(); err != nil {
			t.Fatal(err)
		}
		if err := installCandidateSeccomp(); err != nil {
			t.Fatal(err)
		}
		if fd, err := syscall.Socket(syscall.AF_INET, syscall.SOCK_STREAM, 0); err != syscall.EPERM {
			if err == nil {
				syscall.Close(fd)
			}
			t.Fatalf("socket error = %v, want EPERM", err)
		}
		return
	}
	command := exec.Command(os.Args[0], "-test.run=^TestLinuxSeccompDeniesDirectNetworkSocket$")
	command.Env = append(os.Environ(), "TETRA_SECCOMP_HELPER=1")
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("seccomp helper: %v\n%s", err, output)
	}
}
