//go:build linux

package admission

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"golang.org/x/sys/unix"

	verifyexec "tetra_language/tools/internal/verify/exec"
)

// ExactReplayBinding is the frozen controller-side authority for a replay job.
// Neither these identities nor the trace event may come from worker input.
type ExactReplayBinding struct {
	RunKey, Job, Lane                             string
	SourceSHA256, TracePolicySHA256, WorkerSHA256 string
}

// AuthenticatedReplayLifetime joins the peer pidfd captured by reviewed
// transport and the separate post-exec lifetime and image pinned by the
// trusted trace controller. The caller keeps them open through validation.
type AuthenticatedReplayLifetime struct {
	Binding             ExactReplayBinding
	TraceEventSHA256    string
	PeerPIDFD           *os.File
	PostExecPIDFD       *os.File
	PinnedPostExecImage *os.File
}

// ExactReplayProvenance is controller-only. On a successful grant, the broker
// owns Lifetime and must retain it through confirmed exit or lease release.
type ExactReplayProvenance struct {
	Binding          ExactReplayBinding
	TraceEventSHA256 string
	CgroupDevice     uint64
	CgroupInode      uint64
	WorkerDevice     uint64
	WorkerInode      uint64
	Lifetime         *os.File
}

type exactReplayControllerKey struct{}

type exactReplayController struct {
	binding  ExactReplayBinding
	register func(*ActiveExactLeaf) error
	mu       sync.Mutex
	used     bool
}

// WithExactReplayController attaches one trusted registration to one exact
// job's Run context. Registration must return before the command can launch.
// No descriptor is sent to the job by this interface.
func WithExactReplayController(ctx context.Context, binding ExactReplayBinding,
	register func(*ActiveExactLeaf) error,
) (context.Context, error) {
	if register == nil || binding.RunKey == "" || binding.Job == "" || binding.Lane == "" ||
		!replaySHA256(binding.SourceSHA256) || !replaySHA256(binding.TracePolicySHA256) ||
		!replaySHA256(binding.WorkerSHA256) || ctx.Value(exactReplayControllerKey{}) != nil {
		return nil, errors.New("missing or duplicate exact replay controller binding")
	}
	controller := &exactReplayController{binding: binding, register: register}
	return context.WithValue(ctx, exactReplayControllerKey{}, controller), nil
}

// ActiveExactLeaf is an opaque read-only capability for a specific live job
// cgroup. The launcher, not the replay or broker caller, creates and closes it.
type ActiveExactLeaf struct {
	mu      sync.Mutex
	ctx     context.Context
	group   string
	leaf    *os.File
	binding ExactReplayBinding
}

func registerExactReplayLeaf(ctx context.Context, job verifyexec.Job, group string,
	leaf *os.File,
) (*ActiveExactLeaf, error) {
	controller, ok := ctx.Value(exactReplayControllerKey{}).(*exactReplayController)
	if !ok {
		return nil, nil
	}
	binding := controller.binding
	if binding.RunKey != job.RunKey || binding.Job != job.Name || binding.Lane != job.ExactLane {
		return nil, errors.New("exact replay controller binding differs from the admitted job")
	}
	controller.mu.Lock()
	if controller.used {
		controller.mu.Unlock()
		return nil, errors.New("exact replay controller already registered a job")
	}
	controller.used = true
	controller.mu.Unlock()
	lease := &ActiveExactLeaf{ctx: ctx, group: group, leaf: leaf, binding: binding}
	if err := controller.register(lease); err != nil {
		lease.invalidate()
		return nil, err
	}
	return lease, nil
}

func (l *ActiveExactLeaf) invalidate() {
	if l == nil {
		return
	}
	l.mu.Lock()
	l.leaf = nil
	l.mu.Unlock()
}

// ValidateReplay validates the final worker and immediately calls the broker's
// grant under the leaf lifetime lock. The reviewed transport/trace must keep
// the worker at its post-exec rendezvous without re-exec or migration. Grant
// receives the admitted job context and must check it inside the commit. Grant
// must not wait for capacity or the worker, or reenter the leaf. A nil result
// commits ownership of the duplicated lifetime descriptor to the broker.
func (l *ActiveExactLeaf) ValidateReplay(worker AuthenticatedReplayLifetime,
	grant func(context.Context, ExactReplayProvenance) error,
) error {
	if l == nil || grant == nil {
		return errors.New("exact replay leaf or grant is missing")
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.leaf == nil || l.ctx.Err() != nil {
		return errors.New("exact replay leaf is not active")
	}
	if worker.Binding != l.binding || !replaySHA256(worker.TraceEventSHA256) ||
		worker.PeerPIDFD == nil || worker.PostExecPIDFD == nil ||
		worker.PeerPIDFD.Fd() == worker.PostExecPIDFD.Fd() || worker.PinnedPostExecImage == nil {
		return errors.New("exact replay peer or post-exec trace binding is missing or different")
	}
	pid, lifetime, info, err := sameReplayLifetime(worker.PeerPIDFD, worker.PostExecPIDFD)
	if err != nil {
		return err
	}
	defer func() {
		if lifetime != nil {
			lifetime.Close()
		}
	}()
	procDir := filepath.Join("/proc", strconv.Itoa(pid))
	proc, err := unix.Open(procDir, unix.O_PATH|unix.O_DIRECTORY|unix.O_CLOEXEC|unix.O_NOFOLLOW, 0)
	if err != nil {
		return fmt.Errorf("open authenticated replay proc entry: %w", err)
	}
	defer unix.Close(proc)
	original, err := replayFDStat(l.leaf, unix.CGROUP2_SUPER_MAGIC)
	if err != nil {
		return err
	}
	exe, err := checkReplayImage(proc, worker.PinnedPostExecImage, l.binding.WorkerSHA256)
	if err != nil {
		return err
	}
	if err := checkReplayMembership(proc, l.group, original); err != nil {
		return err
	}
	var still unix.Stat_t
	if err := unix.Fstatat(proc, "exe", &still, 0); err != nil || !sameReplayInode(exe, still) {
		return errors.New("replay worker executable changed before grant")
	}
	if l.ctx.Err() != nil || !liveReplayPIDFD(lifetime) || !liveReplayPIDFD(worker.PostExecPIDFD) {
		return errors.New("exact replay job or worker ended before grant")
	}
	proof := ExactReplayProvenance{
		Binding: l.binding, TraceEventSHA256: worker.TraceEventSHA256,
		CgroupDevice: uint64(original.Dev), CgroupInode: original.Ino,
		WorkerDevice: uint64(info.Dev), WorkerInode: info.Ino, Lifetime: lifetime,
	}
	lifetime = nil
	return commitExactReplayGrant(l.ctx, proof, grant)
}

func commitExactReplayGrant(job context.Context, proof ExactReplayProvenance,
	grant func(context.Context, ExactReplayProvenance) error,
) error {
	committed := false
	defer func() {
		if !committed {
			proof.Lifetime.Close()
		}
	}()
	if err := context.Cause(job); err != nil {
		return err
	}
	if err := grant(job, proof); err != nil {
		return err
	}
	committed = true
	return nil
}

func sameReplayLifetime(peer, trace *os.File) (int, *os.File, unix.Stat_t, error) {
	var zero unix.Stat_t
	dup, err := unix.FcntlInt(peer.Fd(), unix.F_DUPFD_CLOEXEC, 0)
	if err != nil {
		return 0, nil, zero, fmt.Errorf("retain replay worker lifetime: %w", err)
	}
	held := os.NewFile(uintptr(dup), "replay-worker-lifetime")
	first, err := replayFDStat(held, unix.PID_FS_MAGIC)
	if err != nil {
		held.Close()
		return 0, nil, zero, err
	}
	second, err := replayFDStat(trace, unix.PID_FS_MAGIC)
	if err != nil || !sameReplayInode(first, second) ||
		!liveReplayPIDFD(held) || !liveReplayPIDFD(trace) {
		held.Close()
		return 0, nil, zero, errors.New("replay peer is not the live post-exec lifetime")
	}
	fdinfo, err := os.ReadFile(filepath.Join("/proc/self/fdinfo", strconv.Itoa(dup)))
	if err != nil {
		held.Close()
		return 0, nil, zero, err
	}
	pid, err := exactReplayProcPID(string(fdinfo))
	if err != nil || pid == os.Getpid() {
		held.Close()
		return 0, nil, zero, errors.New("replay pidfd has no distinct PID in the controller procfs")
	}
	return pid, held, first, nil
}

func exactReplayProcPID(raw string) (int, error) {
	invalid := errors.New("pidfd PID or namespace is missing or invalid")
	var pid, ns int
	for _, line := range strings.Split(raw, "\n") {
		if value, ok := strings.CutPrefix(line, "Pid:"); ok {
			n, err := strconv.Atoi(strings.TrimSpace(value))
			if pid != 0 || err != nil || n <= 1 {
				return 0, invalid
			}
			pid = n
		} else if value, ok := strings.CutPrefix(line, "NSpid:"); ok {
			fields := strings.Fields(value)
			if ns != 0 || len(fields) == 0 {
				return 0, invalid
			}
			n, err := strconv.Atoi(fields[0])
			if err != nil || n <= 1 {
				return 0, invalid
			}
			ns = n
		}
	}
	if pid > 1 && pid == ns {
		return pid, nil
	}
	return 0, invalid
}

func checkReplayImage(proc int, pinned *os.File, digest string) (unix.Stat_t, error) {
	var want, got unix.Stat_t
	if err := unix.Fstat(int(pinned.Fd()), &want); err != nil {
		return got, err
	}
	fd, err := unix.Openat(proc, "exe", unix.O_RDONLY|unix.O_CLOEXEC, 0)
	if err != nil {
		return got, err
	}
	image := os.NewFile(uintptr(fd), "final-replay-executable")
	defer image.Close()
	if err := unix.Fstat(fd, &got); err != nil || !sameReplayInode(want, got) ||
		got.Mode&unix.S_IFMT != unix.S_IFREG || got.Size <= 0 || got.Size > 256<<20 {
		return got, errors.New("replay worker is not the pinned post-exec image")
	}
	hash := sha256.New()
	n, err := io.Copy(hash, io.NewSectionReader(image, 0, got.Size))
	if err != nil || n != got.Size || hex.EncodeToString(hash.Sum(nil)) != digest {
		return got, errors.New("replay image digest does not match the frozen worker")
	}
	return got, nil
}

func checkReplayMembership(proc int, group string, expected unix.Stat_t) error {
	fd, err := unix.Openat(proc, "cgroup", unix.O_RDONLY|unix.O_CLOEXEC|unix.O_NOFOLLOW, 0)
	if err != nil {
		return err
	}
	member := os.NewFile(uintptr(fd), "replay-cgroup")
	defer member.Close()
	raw, err := io.ReadAll(io.LimitReader(member, 4096))
	relative, ours := strings.CutPrefix(group, "/sys/fs/cgroup/")
	if err != nil || !ours || len(raw) == 4096 || string(raw) != "0::/"+relative+"\n" {
		return errors.New("live replay worker is not in the admitted leaf")
	}
	actual, err := os.Open(group)
	if err != nil {
		return err
	}
	defer actual.Close()
	info, err := replayFDStat(actual, unix.CGROUP2_SUPER_MAGIC)
	if err != nil || !sameReplayInode(info, expected) {
		return errors.New("live replay cgroup differs from the retained leaf inode")
	}
	return nil
}

func replayFDStat(f *os.File, kind int64) (unix.Stat_t, error) {
	var stat unix.Stat_t
	var fs unix.Statfs_t
	fd := int(f.Fd())
	if err := unix.Fstatfs(fd, &fs); err != nil || int64(fs.Type) != kind {
		return stat, errors.New("exact replay requires a kernel pidfs or cgroup v2 descriptor")
	}
	err := unix.Fstat(fd, &stat)
	return stat, err
}

func sameReplayInode(a, b unix.Stat_t) bool { return a.Dev == b.Dev && a.Ino == b.Ino }

func liveReplayPIDFD(f *os.File) bool {
	fd := f.Fd()
	if fd > 1<<31-1 {
		return false
	}
	poll := []unix.PollFd{{Fd: int32(fd), Events: unix.POLLIN}}
	n, err := unix.Poll(poll, 0)
	return err == nil && n == 0
}

func replaySHA256(value string) bool {
	if len(value) != 2*sha256.Size || strings.ToLower(value) != value {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil
}
