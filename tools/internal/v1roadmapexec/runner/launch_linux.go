//go:build linux && amd64

package runner

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

const (
	internalPlanFD = 5
	internalGateFD = 6
	internalExecFD = 7
	maxPlanBytes   = 1 << 20

	fsIOCFSGetXAttr    = 0x801c581f
	fsIOCFSSetXAttr    = 0x401c5820
	fsXFlagProjInherit = 0x00000200
	qXSetQLim          = ('X' << 8) + 4
	xqmProjectQuota    = 2
	fsDQBSoft          = 1 << 2
	fsDQBHard          = 1 << 3

	prSetNoNewPrivs       = 38
	prSetSeccomp          = 22
	prCapAmbient          = 47
	prCapAmbientClearAll  = 4
	seccompModeFilter     = 2
	auditArchX8664        = 0xc000003e
	seccompRetKillProcess = 0x80000000
	seccompRetErrno       = 0x00050000
	seccompRetAllow       = 0x7fff0000
	bpfLD                 = 0x00
	bpfW                  = 0x00
	bpfABS                = 0x20
	bpfJMP                = 0x05
	bpfJEQ                = 0x10
	bpfK                  = 0x00
	bpfRET                = 0x06
	atEmptyPath           = 0x1000
	sysExecveatAMD64      = 322
)

type fsXAttr struct {
	XFlags     uint32
	ExtSize    uint32
	Nextents   uint32
	ProjectID  uint32
	CowExtSize uint32
	Pad        [8]byte
}

type fsDiskQuota struct {
	Version      int8
	Flags        int8
	FieldMask    uint16
	ID           uint32
	BlkHardLimit uint64
	BlkSoftLimit uint64
	InoHardLimit uint64
	InoSoftLimit uint64
	BCount       uint64
	ICount       uint64
	ITimer       int32
	BTimer       int32
	IWarns       uint16
	BWarns       uint16
	ITimerHi     int8
	BTimerHi     int8
	RTBTimerHi   int8
	Padding2     int8
	RTBHardLimit uint64
	RTBSoftLimit uint64
	RTBCount     uint64
	RTBTimer     int32
	RTBWarns     uint16
	Padding3     int16
	Padding4     [8]byte
}

type quotaReservation struct {
	quotaDevice string
	targets     []quotaTarget
	projectID   uint32
}

type quotaTarget struct {
	file     *os.File
	original fsXAttr
}

func Launch(spec LaunchSpec) (LaunchResult, error) {
	if err := ProbeConfinement(spec.Confinement); err != nil {
		return LaunchResult{}, err
	}
	if spec.LauncherPath == "" {
		return LaunchResult{}, &codedError{"EXECUTABLE_BINDING_MISMATCH", "launcher binding is required"}
	}
	if err := validateExecutableBinding(spec.LauncherBinding); err != nil {
		return LaunchResult{}, err
	}
	launcherDigest, err := DigestRegularExecutable(spec.LauncherPath)
	if err != nil || launcherDigest != spec.LauncherBinding.ObjectSHA256 {
		return LaunchResult{}, &codedError{"EXECUTABLE_BINDING_MISMATCH", "launcher bytes differ from binding"}
	}
	if err := validateExecutableBinding(spec.Plan.Binding); err != nil {
		return LaunchResult{}, err
	}
	if spec.Plan.Binding.Format == "INTERPRETER" {
		return LaunchResult{}, &codedError{"CONFINEMENT_UNAVAILABLE", "interpreter dispatch requires the WK-EXE-06 descriptor-resolved capsule interpreter"}
	}
	if digest, err := DigestRegularExecutable(spec.Plan.ExecutablePath); err != nil || digest != spec.Plan.Binding.ObjectSHA256 {
		return LaunchResult{}, &codedError{"EXECUTABLE_BINDING_MISMATCH", "candidate bytes differ from plan"}
	}
	if spec.Confinement.EnableBrokerFD3 != (spec.BrokerFD3 != nil) || spec.Confinement.EnablePolicyFD4 != (spec.PolicyFD4 != nil) {
		return LaunchResult{}, &codedError{"CONFINEMENT_UNAVAILABLE", "descriptor capability presence differs from confinement plan"}
	}
	if spec.Plan.PIDs != spec.Confinement.PIDsMax || spec.Plan.PerProcessNOFILE != spec.Confinement.PerProcessNOFILE {
		return LaunchResult{}, &codedError{"CONFINEMENT_UNAVAILABLE", "plan and enforced P44 process limits differ"}
	}

	cgroupPath, err := createCgroup(spec.Confinement)
	if err != nil {
		return LaunchResult{}, err
	}
	quota, err := reserveProjectQuota(spec.Confinement)
	if err != nil {
		_ = cleanupCgroup(cgroupPath)
		return LaunchResult{}, err
	}
	cleanup := func() error {
		cgroupErr := cleanupCgroup(cgroupPath)
		if cgroupErr != nil {
			return cgroupErr
		}
		return quota.release()
	}

	envelope := launchEnvelope{Schema: "tetra.v1.runner-launch-envelope.v1", Plan: spec.Plan, Confinement: spec.Confinement}
	encoded, err := json.Marshal(envelope)
	if err != nil || len(encoded) > maxPlanBytes {
		_ = cleanup()
		return LaunchResult{}, &codedError{"CONFINEMENT_UNAVAILABLE", "launch envelope is invalid or exceeds one MiB"}
	}
	planReader, planWriter, err := os.Pipe()
	if err != nil {
		_ = cleanup()
		return LaunchResult{}, &codedError{"CONFINEMENT_UNAVAILABLE", err.Error()}
	}
	if _, err := planWriter.Write(encoded); err != nil {
		planReader.Close()
		planWriter.Close()
		_ = cleanup()
		return LaunchResult{}, &codedError{"CONFINEMENT_UNAVAILABLE", err.Error()}
	}
	planWriter.Close()
	gateReader, gateWriter, err := os.Pipe()
	if err != nil {
		planReader.Close()
		_ = cleanup()
		return LaunchResult{}, &codedError{"CONFINEMENT_UNAVAILABLE", err.Error()}
	}
	target, err := os.Open(spec.Plan.ExecutablePath)
	if err != nil {
		planReader.Close()
		gateReader.Close()
		gateWriter.Close()
		_ = cleanup()
		return LaunchResult{}, &codedError{"EXECUTABLE_BINDING_MISMATCH", err.Error()}
	}
	devNull, err := os.OpenFile("/dev/null", os.O_RDWR, 0)
	if err != nil {
		planReader.Close()
		gateReader.Close()
		gateWriter.Close()
		target.Close()
		_ = cleanup()
		return LaunchResult{}, &codedError{"CONFINEMENT_UNAVAILABLE", err.Error()}
	}
	fd3 := spec.BrokerFD3
	if fd3 == nil {
		fd3 = devNull
	}
	fd4 := spec.PolicyFD4
	if fd4 == nil {
		fd4 = devNull
	}
	command := exec.Command(spec.LauncherPath, InternalLaunchArg)
	command.Env = []string{"PATH=/nonexistent"}
	command.ExtraFiles = []*os.File{fd3, fd4, planReader, gateReader, target}
	command.Stdout = spec.Stdout
	command.Stderr = spec.Stderr
	command.SysProcAttr = &syscall.SysProcAttr{
		Cloneflags:                 syscall.CLONE_NEWUSER | syscall.CLONE_NEWNS | syscall.CLONE_NEWPID | syscall.CLONE_NEWNET | syscall.CLONE_NEWUTS | syscall.CLONE_NEWIPC,
		UidMappings:                []syscall.SysProcIDMap{{ContainerID: 0, HostID: os.Geteuid(), Size: 1}},
		GidMappings:                []syscall.SysProcIDMap{{ContainerID: 0, HostID: os.Getegid(), Size: 1}},
		GidMappingsEnableSetgroups: false,
		Pdeathsig:                  syscall.SIGKILL,
		Setpgid:                    true,
	}
	if err := command.Start(); err != nil {
		planReader.Close()
		gateReader.Close()
		gateWriter.Close()
		target.Close()
		devNull.Close()
		_ = cleanup()
		return LaunchResult{}, &codedError{"CONFINEMENT_UNAVAILABLE", err.Error()}
	}
	planReader.Close()
	gateReader.Close()
	target.Close()
	devNull.Close()
	if err := os.WriteFile(filepath.Join(cgroupPath, "cgroup.procs"), []byte(strconv.Itoa(command.Process.Pid)), 0); err != nil {
		_ = command.Process.Kill()
		_ = command.Wait()
		gateWriter.Close()
		_ = cleanup()
		return LaunchResult{}, &codedError{"CAPACITY_RESERVATION_RACE", "cannot commit candidate to cgroup: " + err.Error()}
	}
	if _, err := gateWriter.Write([]byte{'G'}); err != nil {
		_ = command.Process.Kill()
		_ = command.Wait()
		gateWriter.Close()
		_ = cleanup()
		return LaunchResult{}, &codedError{"CAPACITY_RESERVATION_RACE", "cannot release committed dispatch gate"}
	}
	gateWriter.Close()
	waitResult := make(chan error, 1)
	go func() { waitResult <- command.Wait() }()
	timer := time.NewTimer(time.Duration(spec.Confinement.WallSeconds) * time.Second)
	var waitErr error
	var timedOut bool
	select {
	case waitErr = <-waitResult:
		if !timer.Stop() {
			select {
			case <-timer.C:
			default:
			}
		}
	case <-timer.C:
		timedOut = true
		_ = os.WriteFile(filepath.Join(cgroupPath, "cgroup.kill"), []byte("1"), 0)
		_ = command.Process.Kill()
		waitErr = <-waitResult
	}
	result := launchResult(waitErr)
	if err := cleanup(); err != nil {
		return result, err
	}
	if timedOut {
		return result, &codedError{"RESOURCE_LIMIT_EXCEEDED", "candidate exceeded its enforced wall-clock limit"}
	}
	return result, nil
}

// InternalLaunchFromFDs runs only inside the namespace clone created by Launch.
func InternalLaunchFromFDs() error {
	planFile := os.NewFile(internalPlanFD, "runner-plan")
	gateFile := os.NewFile(internalGateFD, "runner-gate")
	if planFile == nil || gateFile == nil {
		return &codedError{"CONFINEMENT_UNAVAILABLE", "internal launch descriptors are absent"}
	}
	input, err := io.ReadAll(io.LimitReader(planFile, maxPlanBytes+1))
	if err != nil || len(input) > maxPlanBytes {
		return &codedError{"CONFINEMENT_UNAVAILABLE", "internal launch envelope is unreadable or oversized"}
	}
	decoder := json.NewDecoder(bytes.NewReader(input))
	decoder.DisallowUnknownFields()
	var envelope launchEnvelope
	if err := decoder.Decode(&envelope); err != nil || envelope.Schema != "tetra.v1.runner-launch-envelope.v1" {
		return &codedError{"CONFINEMENT_UNAVAILABLE", "internal launch envelope is invalid"}
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		return &codedError{"CONFINEMENT_UNAVAILABLE", "internal launch envelope has trailing data"}
	}
	if err := ValidateConfinementSpec(envelope.Confinement); err != nil {
		return err
	}
	digest, err := digestFD(internalExecFD)
	if err != nil || digest != envelope.Plan.Binding.ObjectSHA256 {
		return &codedError{"EXECUTABLE_BINDING_MISMATCH", "descriptor-bound executable digest mismatch"}
	}
	gate := make([]byte, 1)
	if _, err := io.ReadFull(gateFile, gate); err != nil || gate[0] != 'G' {
		return &codedError{"CAPACITY_RESERVATION_RACE", "dispatch gate was not committed"}
	}
	limit := &syscall.Rlimit{Cur: envelope.Confinement.PerProcessNOFILE, Max: envelope.Confinement.PerProcessNOFILE}
	if err := syscall.Setrlimit(syscall.RLIMIT_NOFILE, limit); err != nil {
		return &codedError{"CONFINEMENT_UNAVAILABLE", "cannot enforce RLIMIT_NOFILE: " + err.Error()}
	}
	if err := setupMountView(envelope.Confinement); err != nil {
		return err
	}
	if err := setNoNewPrivilegesAndDropCaps(); err != nil {
		return err
	}
	if err := installCandidateSeccomp(); err != nil {
		return err
	}
	_ = syscall.Close(internalPlanFD)
	_ = syscall.Close(internalGateFD)
	if !envelope.Confinement.EnableBrokerFD3 {
		_ = syscall.Close(3)
	}
	if !envelope.Confinement.EnablePolicyFD4 {
		_ = syscall.Close(4)
	}
	for fd := 8; fd < 4096; fd++ {
		_ = syscall.Close(fd)
	}
	return execveat(internalExecFD, envelope.Plan.Argv, envelope.Plan.Environment)
}

func createCgroup(spec ConfinementSpec) (string, error) {
	path := filepath.Join(spec.CgroupParent, spec.CgroupChildID)
	if err := os.Mkdir(path, 0o700); err != nil {
		return "", &codedError{"CONFINEMENT_UNAVAILABLE", "cannot create cgroup child: " + err.Error()}
	}
	fail := func(err error) (string, error) {
		_ = os.Remove(path)
		return "", err
	}
	if err := os.WriteFile(filepath.Join(path, "memory.max"), []byte(strconv.FormatUint(spec.MemoryMaxBytes, 10)), 0); err != nil {
		return fail(&codedError{"CONFINEMENT_UNAVAILABLE", "cannot enforce memory.max: " + err.Error()})
	}
	if err := os.WriteFile(filepath.Join(path, "pids.max"), []byte(strconv.FormatUint(spec.PIDsMax, 10)), 0); err != nil {
		return fail(&codedError{"CONFINEMENT_UNAVAILABLE", "cannot enforce pids.max: " + err.Error()})
	}
	return path, nil
}

func cleanupCgroup(path string) error {
	if path == "" {
		return nil
	}
	if _, err := os.Stat(filepath.Join(path, "cgroup.kill")); err == nil {
		_ = os.WriteFile(filepath.Join(path, "cgroup.kill"), []byte("1"), 0)
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		input, err := os.ReadFile(filepath.Join(path, "cgroup.events"))
		if err != nil || strings.Contains(string(input), "populated 0") {
			break
		}
		if time.Now().After(deadline) {
			return &codedError{"OLD_ROUND_STILL_LIVE", "cgroup remains populated after candidate exit"}
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return &codedError{"OLD_ROUND_STILL_LIVE", "cannot remove empty cgroup: " + err.Error()}
	}
	return nil
}

func reserveProjectQuota(spec ConfinementSpec) (*quotaReservation, error) {
	mounts, err := readMountInfo()
	if err != nil {
		return nil, &codedError{"CONFINEMENT_UNAVAILABLE", err.Error()}
	}
	mount, ok := containingMount(mounts, spec.WorkspaceRoot)
	if !ok {
		return nil, &codedError{"CONFINEMENT_UNAVAILABLE", "workspace mount is absent"}
	}
	if mount.source == "" || !filepath.IsAbs(mount.source) {
		return nil, &codedError{"CONFINEMENT_UNAVAILABLE", "project-quota mount has no absolute backing device"}
	}
	reservation := &quotaReservation{quotaDevice: mount.source, projectID: spec.ProjectID}
	rollbackTargets := func() {
		for index := len(reservation.targets) - 1; index >= 0; index-- {
			target := reservation.targets[index]
			_ = ioctlFSXAttr(target.file.Fd(), fsIOCFSSetXAttr, &target.original)
			_ = target.file.Close()
		}
	}
	for _, targetPath := range []string{spec.WorkspaceRoot, spec.RootFS, spec.OutputRoot, spec.HomeRoot, spec.TempRoot, spec.CacheRoot} {
		targetFile, err := os.Open(targetPath)
		if err != nil {
			rollbackTargets()
			return nil, &codedError{"CONFINEMENT_UNAVAILABLE", err.Error()}
		}
		var original fsXAttr
		if err := ioctlFSXAttr(targetFile.Fd(), fsIOCFSGetXAttr, &original); err != nil {
			targetFile.Close()
			rollbackTargets()
			return nil, &codedError{"CONFINEMENT_UNAVAILABLE", "cannot read project quota identity: " + err.Error()}
		}
		updated := original
		updated.ProjectID = spec.ProjectID
		updated.XFlags |= fsXFlagProjInherit
		if err := ioctlFSXAttr(targetFile.Fd(), fsIOCFSSetXAttr, &updated); err != nil {
			targetFile.Close()
			rollbackTargets()
			return nil, &codedError{"CONFINEMENT_UNAVAILABLE", "cannot assign project quota identity: " + err.Error()}
		}
		reservation.targets = append(reservation.targets, quotaTarget{file: targetFile, original: original})
	}
	if err := setProjectQuotaLimit(mount.source, spec.ProjectID, spec.WorkspaceBytes); err != nil {
		rollbackTargets()
		return nil, &codedError{"CONFINEMENT_UNAVAILABLE", "cannot reserve project quota: " + err.Error()}
	}
	return reservation, nil
}

func (reservation *quotaReservation) release() error {
	if reservation == nil {
		return nil
	}
	limitErr := setProjectQuotaLimit(reservation.quotaDevice, reservation.projectID, 0)
	var restoreErr error
	for index := len(reservation.targets) - 1; index >= 0; index-- {
		target := reservation.targets[index]
		if err := ioctlFSXAttr(target.file.Fd(), fsIOCFSSetXAttr, &target.original); err != nil {
			restoreErr = err
		}
		if err := target.file.Close(); err != nil {
			restoreErr = err
		}
	}
	if limitErr != nil || restoreErr != nil {
		return &codedError{"OLD_ROUND_STILL_LIVE", "project quota release did not restore prior state"}
	}
	return nil
}

func ioctlFSXAttr(fd uintptr, request uintptr, value *fsXAttr) error {
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, fd, request, uintptr(unsafe.Pointer(value)))
	if errno != 0 {
		return errno
	}
	return nil
}

func setProjectQuotaLimit(quotaDevice string, projectID uint32, bytesLimit uint64) error {
	blocks := bytesLimit / 512
	if bytesLimit%512 != 0 {
		blocks++
	}
	quota := fsDiskQuota{Version: 1, Flags: xqmProjectQuota, FieldMask: fsDQBSoft | fsDQBHard, ID: projectID, BlkHardLimit: blocks, BlkSoftLimit: blocks}
	special, err := syscall.BytePtrFromString(quotaDevice)
	if err != nil {
		return err
	}
	command := uintptr((qXSetQLim << 8) | xqmProjectQuota)
	_, _, errno := syscall.Syscall6(syscall.SYS_QUOTACTL, command, uintptr(unsafe.Pointer(special)), uintptr(projectID), uintptr(unsafe.Pointer(&quota)), 0, 0)
	if errno != 0 {
		return errno
	}
	return nil
}

func setupMountView(spec ConfinementSpec) error {
	if err := syscall.Mount("", "/", "", syscall.MS_REC|syscall.MS_PRIVATE, ""); err != nil {
		return &codedError{"CONFINEMENT_UNAVAILABLE", "cannot make mount namespace private: " + err.Error()}
	}
	if err := syscall.Mount("tmpfs", spec.RootFS, "tmpfs", syscall.MS_NOSUID|syscall.MS_NODEV, "mode=0755,size=64m"); err != nil {
		return &codedError{"CONFINEMENT_UNAVAILABLE", "cannot create isolated root: " + err.Error()}
	}
	for _, directory := range []string{"capsule", "inputs", "task/output", "task/home", "task/tmp", "task-cache", "proc", "dev"} {
		if err := os.MkdirAll(filepath.Join(spec.RootFS, directory), 0o755); err != nil {
			return &codedError{"CONFINEMENT_UNAVAILABLE", err.Error()}
		}
	}
	if err := bindMount(spec.CapsuleRoot, filepath.Join(spec.RootFS, "capsule"), true); err != nil {
		return err
	}
	for _, mount := range spec.InputMounts {
		if err := bindMount(mount.Source, filepath.Join(spec.RootFS, strings.TrimPrefix(mount.Target, "/")), true); err != nil {
			return err
		}
	}
	for source, target := range map[string]string{
		spec.OutputRoot: "task/output", spec.HomeRoot: "task/home", spec.TempRoot: "task/tmp", spec.CacheRoot: "task-cache",
	} {
		if err := bindMount(source, filepath.Join(spec.RootFS, target), false); err != nil {
			return err
		}
	}
	if err := syscall.Mount("proc", filepath.Join(spec.RootFS, "proc"), "proc", syscall.MS_NOSUID|syscall.MS_NODEV|syscall.MS_NOEXEC, ""); err != nil {
		return &codedError{"CONFINEMENT_UNAVAILABLE", "cannot mount private proc: " + err.Error()}
	}
	if err := syscall.Mount("tmpfs", filepath.Join(spec.RootFS, "dev"), "tmpfs", syscall.MS_NOSUID|syscall.MS_NOEXEC, "mode=0755,size=1m"); err != nil {
		return &codedError{"CONFINEMENT_UNAVAILABLE", "cannot mount private dev: " + err.Error()}
	}
	for _, device := range []string{"null", "zero", "random", "urandom"} {
		target := filepath.Join(spec.RootFS, "dev", device)
		if file, err := os.OpenFile(target, os.O_CREATE|os.O_RDWR, 0o600); err != nil {
			return &codedError{"CONFINEMENT_UNAVAILABLE", err.Error()}
		} else {
			file.Close()
		}
		if err := bindMount(filepath.Join("/dev", device), target, true); err != nil {
			return err
		}
	}
	if err := remountReadOnly(filepath.Join(spec.RootFS, "proc")); err != nil {
		return err
	}
	if err := remountReadOnly(filepath.Join(spec.RootFS, "dev")); err != nil {
		return err
	}
	if err := remountReadOnly(spec.RootFS); err != nil {
		return err
	}
	if err := syscall.Chroot(spec.RootFS); err != nil {
		return &codedError{"CONFINEMENT_UNAVAILABLE", "cannot chroot isolated mount view: " + err.Error()}
	}
	if err := os.Chdir("/task/output"); err != nil {
		return &codedError{"CONFINEMENT_UNAVAILABLE", err.Error()}
	}
	return nil
}

func remountReadOnly(target string) error {
	if err := syscall.Mount("", target, "", syscall.MS_REMOUNT|syscall.MS_RDONLY, ""); err != nil {
		return &codedError{"CONFINEMENT_UNAVAILABLE", "read-only remount failed for " + target + ": " + err.Error()}
	}
	return nil
}

func bindMount(source, target string, readOnly bool) error {
	info, err := os.Stat(source)
	if err != nil {
		return &codedError{"CONFINEMENT_UNAVAILABLE", err.Error()}
	}
	if info.IsDir() {
		if err := os.MkdirAll(target, 0o755); err != nil {
			return &codedError{"CONFINEMENT_UNAVAILABLE", err.Error()}
		}
	} else {
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return &codedError{"CONFINEMENT_UNAVAILABLE", err.Error()}
		}
		file, err := os.OpenFile(target, os.O_CREATE|os.O_RDWR, 0o600)
		if err != nil {
			return &codedError{"CONFINEMENT_UNAVAILABLE", err.Error()}
		}
		file.Close()
	}
	if err := syscall.Mount(source, target, "", syscall.MS_BIND|syscall.MS_REC, ""); err != nil {
		return &codedError{"CONFINEMENT_UNAVAILABLE", "bind mount failed: " + err.Error()}
	}
	if readOnly {
		mounts, err := readMountInfo()
		if err != nil {
			return &codedError{"CONFINEMENT_UNAVAILABLE", "cannot inspect read-only bind target " + target + ": " + err.Error()}
		}
		mounted, ok := containingMount(mounts, target)
		if !ok || filepath.Clean(mounted.target) != filepath.Clean(target) {
			return &codedError{"CONFINEMENT_UNAVAILABLE", "read-only bind target is absent from mountinfo: " + target}
		}
		if err := syscall.Mount("", target, "", readOnlyBindRemountFlags(mounted.mountOptions), ""); err != nil {
			return &codedError{"CONFINEMENT_UNAVAILABLE", "read-only bind remount failed for " + target + ": " + err.Error()}
		}
	}
	return nil
}

func readOnlyBindRemountFlags(options string) uintptr {
	flags := uintptr(syscall.MS_BIND | syscall.MS_REMOUNT | syscall.MS_RDONLY)
	for option, flag := range map[string]uintptr{
		"nosuid": syscall.MS_NOSUID, "nodev": syscall.MS_NODEV, "noexec": syscall.MS_NOEXEC,
		"noatime": syscall.MS_NOATIME, "nodiratime": syscall.MS_NODIRATIME, "relatime": syscall.MS_RELATIME,
	} {
		if optionPresent(options, option) {
			flags |= flag
		}
	}
	return flags
}

func setNoNewPrivilegesAndDropCaps() error {
	if _, _, errno := syscall.RawSyscall6(syscall.SYS_PRCTL, prSetNoNewPrivs, 1, 0, 0, 0, 0); errno != 0 {
		return &codedError{"CONFINEMENT_UNAVAILABLE", "PR_SET_NO_NEW_PRIVS failed: " + errno.Error()}
	}
	_, _, _ = syscall.RawSyscall6(syscall.SYS_PRCTL, prCapAmbient, prCapAmbientClearAll, 0, 0, 0, 0)
	header := struct{ Version, PID uint32 }{Version: 0x20080522}
	data := [2]struct{ Effective, Permitted, Inheritable uint32 }{}
	if _, _, errno := syscall.RawSyscall(syscall.SYS_CAPSET, uintptr(unsafe.Pointer(&header)), uintptr(unsafe.Pointer(&data[0])), 0); errno != 0 {
		return &codedError{"CONFINEMENT_UNAVAILABLE", "capability drop failed: " + errno.Error()}
	}
	return nil
}

func installCandidateSeccomp() error {
	denied := []uint32{41, 42, 43, 49, 50, 53, 101, 155, 165, 166, 169, 175, 176, 179, 246, 248, 249, 250, 272, 298, 304, 308, 313, 321, 429, 430, 433, 442}
	filters := []syscall.SockFilter{
		{Code: bpfLD | bpfW | bpfABS, K: 4},
		{Code: bpfJMP | bpfJEQ | bpfK, Jt: 1, Jf: 0, K: auditArchX8664},
		{Code: bpfRET | bpfK, K: seccompRetKillProcess},
		{Code: bpfLD | bpfW | bpfABS, K: 0},
	}
	for _, number := range denied {
		filters = append(filters,
			syscall.SockFilter{Code: bpfJMP | bpfJEQ | bpfK, Jt: 0, Jf: 1, K: number},
			syscall.SockFilter{Code: bpfRET | bpfK, K: seccompRetErrno | uint32(syscall.EPERM)},
		)
	}
	filters = append(filters, syscall.SockFilter{Code: bpfRET | bpfK, K: seccompRetAllow})
	program := syscall.SockFprog{Len: uint16(len(filters)), Filter: &filters[0]}
	if _, _, errno := syscall.RawSyscall6(syscall.SYS_PRCTL, prSetSeccomp, seccompModeFilter, uintptr(unsafe.Pointer(&program)), 0, 0, 0); errno != 0 {
		return &codedError{"CONFINEMENT_UNAVAILABLE", "seccomp installation failed: " + errno.Error()}
	}
	return nil
}

func digestFD(fd int) (string, error) {
	duplicate, err := syscall.Dup(fd)
	if err != nil {
		return "", err
	}
	file := os.NewFile(uintptr(duplicate), "bound-executable-digest-copy")
	if file == nil {
		_ = syscall.Close(duplicate)
		return "", errors.New("executable descriptor is absent")
	}
	defer file.Close()
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return "", err
	}
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return "", err
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return "", err
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

func execveat(fd int, argv, environment []string) error {
	if len(argv) == 0 {
		return &codedError{"EXECUTABLE_BINDING_MISMATCH", "argv is empty"}
	}
	argvPointers, err := stringPointers(argv)
	if err != nil {
		return err
	}
	envPointers, err := stringPointers(environment)
	if err != nil {
		return err
	}
	empty, _ := syscall.BytePtrFromString("")
	_, _, errno := syscall.RawSyscall6(sysExecveatAMD64, uintptr(fd), uintptr(unsafe.Pointer(empty)), uintptr(unsafe.Pointer(&argvPointers[0])), uintptr(unsafe.Pointer(&envPointers[0])), atEmptyPath, 0)
	return &codedError{"EXECUTABLE_BINDING_MISMATCH", "execveat failed: " + errno.Error()}
}

func stringPointers(values []string) ([]*byte, error) {
	result := make([]*byte, len(values)+1)
	for index, value := range values {
		pointer, err := syscall.BytePtrFromString(value)
		if err != nil {
			return nil, &codedError{"EXECUTABLE_BINDING_MISMATCH", fmt.Sprintf("string %d contains NUL", index)}
		}
		result[index] = pointer
	}
	return result, nil
}

func launchResult(err error) LaunchResult {
	if err == nil {
		return LaunchResult{ExitCode: 0}
	}
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) {
		return LaunchResult{ExitCode: 125}
	}
	status, ok := exitErr.Sys().(syscall.WaitStatus)
	if !ok {
		return LaunchResult{ExitCode: 125}
	}
	if status.Signaled() {
		return LaunchResult{ExitCode: 128 + int(status.Signal()), Signal: int(status.Signal())}
	}
	return LaunchResult{ExitCode: status.ExitStatus()}
}
