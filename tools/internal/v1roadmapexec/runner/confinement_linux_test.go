//go:build linux && amd64

package runner

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"unsafe"
)

func TestLinuxConfinementPositiveLaunchAndCleanup(t *testing.T) {
	if os.Getenv("TETRA_RUN_CONFINEMENT_ACCEPTANCE") != "1" {
		t.Skip("requires the explicit ext4-prjquota/delegated-cgroup acceptance environment")
	}
	launcherPath := os.Getenv("TETRA_ACCEPTANCE_LAUNCHER")
	if launcherPath == "" {
		t.Fatal("TETRA_ACCEPTANCE_LAUNCHER is required")
	}
	digest, err := DigestRegularExecutable(launcherPath)
	if err != nil {
		t.Fatal(err)
	}
	requiredDigest := func(name string) string {
		value := os.Getenv(name)
		if !lowerHexSHA256(value) {
			t.Fatalf("%s must be a bound lowercase SHA-256", name)
		}
		return value
	}
	binding := ExecutableBindingV1{
		ExecutableID: "v1-roadmap-exec", TargetOS: "linux", TargetArch: "x86_64",
		ObjectSHA256: digest, SourceTreeSHA256: requiredDigest("TETRA_ACCEPTANCE_SOURCE_TREE_SHA256"),
		BuildRecipeSHA256: requiredDigest("TETRA_ACCEPTANCE_BUILD_RECIPE_SHA256"), Format: "ELF_STATIC",
		DependencyObjectIDs: []string{}, SubprocessExecutableIDs: []string{}, ConfigurationObjectIDs: []string{},
		CABundleObjectID: "arch-cloud-image-ca-bundle", CapsuleTreeSHA256: requiredDigest("TETRA_ACCEPTANCE_CAPSULE_TREE_SHA256"),
		ProducerReceiptSHA256: requiredDigest("TETRA_ACCEPTANCE_PRODUCER_RECEIPT_SHA256"),
	}
	workspace := filepath.Join("/srv/tetra", "wk-exe-02-runtime-"+strconv.Itoa(os.Getpid()))
	if err := os.Mkdir(workspace, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(workspace) })
	makeDir := func(relative string) string {
		path := filepath.Join(workspace, relative)
		if err := os.Mkdir(path, 0o700); err != nil {
			t.Fatal(err)
		}
		return path
	}
	rootfs := makeDir("rootfs")
	capsule := makeDir("capsule")
	output := makeDir("output")
	home := makeDir("home")
	temporary := makeDir("tmp")
	cache := makeDir("cache")
	cgroupParent, err := prepareDelegatedCgroupParent()
	if err != nil {
		t.Fatal(err)
	}
	controllers, err := os.ReadFile(filepath.Join(cgroupParent, "cgroup.controllers"))
	if err != nil {
		t.Fatal(err)
	}
	subtree, err := os.ReadFile(filepath.Join(cgroupParent, "cgroup.subtree_control"))
	if err != nil {
		t.Fatal(err)
	}
	mounts, err := readMountInfo()
	if err != nil {
		t.Fatal(err)
	}
	workspaceMount, ok := containingMount(mounts, workspace)
	if !ok {
		t.Fatal("acceptance workspace mount is absent")
	}
	childID := "wk-exe-02-" + strconv.Itoa(os.Getpid())
	plan, err := BuildPlan(Spec{
		ExecutablePath: launcherPath, Binding: binding, Argv: []string{"v1-roadmap-exec", "policy"},
		CacheRoot: cache, SourceDateEpoch: 1, PerProcessNOFILE: 64, PIDs: 32,
	})
	if err != nil {
		t.Fatal(err)
	}
	confinement := ConfinementSpec{
		CgroupParent: cgroupParent, CgroupChildID: childID,
		MemoryMaxBytes: 256 << 20, PIDsMax: 32, PerProcessNOFILE: 64, WallSeconds: 30,
		WorkspaceRoot: workspace, ProjectID: uint32(40000 + os.Getpid()%10000), WorkspaceBytes: 256 << 20,
		RootFS: rootfs, CapsuleRoot: capsule, OutputRoot: output, HomeRoot: home,
		TempRoot: temporary, CacheRoot: cache,
	}
	t.Logf("acceptance_binding source_tree_sha256=%s build_recipe_sha256=%s capsule_tree_sha256=%s producer_receipt_sha256=%s", binding.SourceTreeSHA256, binding.BuildRecipeSHA256, binding.CapsuleTreeSHA256, binding.ProducerReceiptSHA256)
	t.Logf("acceptance_cgroup parent=%s child=%s controllers=%q subtree_control=%q", cgroupParent, childID, strings.TrimSpace(string(controllers)), strings.TrimSpace(string(subtree)))
	t.Logf("acceptance_workspace root=%s device=%s filesystem=%s mount_options=%s super_options=%s project_id=%d bytes=%d", workspace, workspaceMount.source, workspaceMount.filesystem, workspaceMount.mountOptions, workspaceMount.superOptions, confinement.ProjectID, confinement.WorkspaceBytes)
	var stdout, stderr bytes.Buffer
	result, err := Launch(LaunchSpec{
		LauncherPath: launcherPath, LauncherBinding: binding, Plan: plan, Confinement: confinement,
		Stdout: &stdout, Stderr: &stderr,
	})
	if err != nil {
		t.Fatalf("positive confined launch: %v; stderr=%s", err, stderr.String())
	}
	if result.ExitCode != 0 || result.Signal != 0 {
		t.Fatalf("candidate result = %+v; stderr=%s", result, stderr.String())
	}
	if !strings.Contains(stdout.String(), `"schema":"tetra.v1.roadmap-exec-policy.v1"`) {
		t.Fatalf("candidate output is not the bound policy receipt: %s", stdout.String())
	}
	if _, err := os.Stat(filepath.Join(cgroupParent, childID)); !os.IsNotExist(err) {
		t.Fatalf("candidate cgroup survived cleanup: %v", err)
	}
}

func currentUnifiedCgroupPath() (string, error) {
	input, err := os.ReadFile("/proc/self/cgroup")
	if err != nil {
		return "", err
	}
	for _, line := range strings.Split(strings.TrimSpace(string(input)), "\n") {
		if strings.HasPrefix(line, "0::/") {
			return filepath.Join("/sys/fs/cgroup", strings.TrimPrefix(line, "0::/")), nil
		}
	}
	return "", os.ErrNotExist
}

func prepareDelegatedCgroupParent() (string, error) {
	parent, err := currentUnifiedCgroupPath()
	if err != nil {
		return "", err
	}
	controllers, err := os.ReadFile(filepath.Join(parent, "cgroup.controllers"))
	if err != nil {
		return "", err
	}
	if !wordPresent(string(controllers), "memory") || !wordPresent(string(controllers), "pids") {
		return "", fmt.Errorf("delegated parent lacks memory or pids controller")
	}
	controllerLeaf := filepath.Join(parent, "wk-exe-02-controller-"+strconv.Itoa(os.Getpid()))
	if err := os.Mkdir(controllerLeaf, 0o700); err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(controllerLeaf, "cgroup.procs"), []byte(strconv.Itoa(os.Getpid())), 0); err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(parent, "cgroup.subtree_control"), []byte("+memory +pids"), 0); err != nil {
		return "", err
	}
	return parent, nil
}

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

func TestLinuxReadOnlyBindRemountPreservesLockedMountFlags(t *testing.T) {
	t.Parallel()
	flags := readOnlyBindRemountFlags("rw,nosuid,nodev,noexec,relatime")
	for _, required := range []uintptr{syscall.MS_BIND, syscall.MS_REMOUNT, syscall.MS_RDONLY, syscall.MS_NOSUID, syscall.MS_NODEV, syscall.MS_NOEXEC, syscall.MS_RELATIME} {
		if flags&required == 0 {
			t.Fatalf("remount flags %#x omit locked flag %#x", flags, required)
		}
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
