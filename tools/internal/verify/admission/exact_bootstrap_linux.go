//go:build linux

package admission

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/sys/unix"
)

var exactBootstrapUsed sync.Map

var exactBootstrapUnit = regexp.MustCompile(`^tetraverify-exact-[A-Za-z0-9]+\.scope$`)
var exactBootstrapLeaf = regexp.MustCompile(`^job-[A-Za-z0-9]+$`)

func claimExactBootstrap(control *os.File) error {
	if control == nil {
		return errors.New("exact bootstrap control socket is missing")
	}
	fd := int(control.Fd())
	unix.CloseOnExec(fd)
	var stat unix.Stat_t
	if err := unix.Fstat(fd, &stat); err != nil || stat.Mode&unix.S_IFMT != unix.S_IFSOCK {
		return errors.New("exact bootstrap control is not a live socket")
	}
	key := [2]uint64{uint64(stat.Dev), stat.Ino}
	if _, loaded := exactBootstrapUsed.LoadOrStore(key, true); loaded {
		return errExactBootstrapUsed
	}
	return nil
}

func authenticateExactBootstrap(lease ExactBootstrapLease) (net.Conn, int, error) {
	inputs := lease.files()
	seen := make(map[uintptr]bool, len(inputs))
	for _, fd := range inputs {
		if fd == nil || seen[fd.Fd()] {
			return nil, 0, errors.New("exact bootstrap descriptors are absent or aliased")
		}
		unix.CloseOnExec(int(fd.Fd()))
		seen[fd.Fd()] = true
	}
	fd := int(lease.Control.Fd())
	kind, err := unix.GetsockoptInt(fd, unix.SOL_SOCKET, unix.SO_TYPE)
	if err != nil || kind != unix.SOCK_SEQPACKET {
		return nil, 0, errors.New("exact bootstrap needs a connected Unix seqpacket socket")
	}
	cred, err := unix.GetsockoptUcred(fd, unix.SOL_SOCKET, unix.SO_PEERCRED)
	peer := os.Getppid()
	if err != nil || cred.Pid <= 1 || int(cred.Pid) != peer || int(cred.Uid) != os.Geteuid() {
		return nil, 0, errors.New("exact bootstrap socket peer is not the live keeper parent")
	}
	parent := "/proc/" + strconv.Itoa(peer)
	interp, err := os.Stat("/usr/bin/python3")
	if err != nil {
		return nil, 0, err
	}
	running, err := os.Stat(parent + "/exe")
	if err != nil || !os.SameFile(interp, running) {
		return nil, 0, errors.New("exact bootstrap parent is not the expected Python interpreter")
	}
	args, err := os.ReadFile(parent + "/cmdline")
	if err != nil {
		return nil, 0, err
	}
	fields := bytes.SplitN(args, []byte{0}, 5)
	if len(fields) < 5 || string(fields[1]) != "-I" || string(fields[2]) != "-B" {
		return nil, 0, errors.New("exact bootstrap parent did not start the isolated keeper source")
	}
	n, ok := strings.CutPrefix(string(fields[3]), "/proc/self/fd/")
	id, err := strconv.ParseUint(n, 10, 31)
	if !ok || err != nil || id < 3 || strconv.FormatUint(id, 10) != n {
		return nil, 0, errors.New("exact bootstrap keeper source is not an inherited script fd")
	}
	opened, err := lease.KeeperSource.Stat()
	if err != nil {
		return nil, 0, err
	}
	parentSource, err := os.Stat(parent + "/fd/" + n)
	if err != nil || !os.SameFile(opened, parentSource) {
		return nil, 0, errors.New("exact bootstrap source descriptor is not the keeper's script")
	}
	source, err := readExactSealed(lease.KeeperSource, 1<<20)
	if err != nil {
		return nil, 0, err
	}
	digest := sha256.Sum256(source)
	if hex.EncodeToString(digest[:]) != lease.Expected.KeeperSourceSHA256 {
		return nil, 0, errors.New("exact bootstrap keeper source differs from frozen source")
	}
	conn, err := net.FileConn(lease.Control)
	if err != nil {
		return nil, 0, err
	}
	if _, ok := conn.(*net.UnixConn); !ok {
		conn.Close()
		return nil, 0, errors.New("exact bootstrap control is not a Unix connection")
	}
	return conn, peer, nil
}

func readExactSealed(f *os.File, max int64) ([]byte, error) {
	const required = unix.F_SEAL_WRITE | unix.F_SEAL_GROW | unix.F_SEAL_SHRINK | unix.F_SEAL_SEAL
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > max {
		return nil, errors.New("exact bootstrap sealed descriptor is not a bounded regular file")
	}
	seals, err := unix.FcntlInt(f.Fd(), unix.F_GET_SEALS, 0)
	if err != nil || seals&required != required {
		return nil, errors.New("exact bootstrap descriptor is not fully write sealed")
	}
	return io.ReadAll(io.NewSectionReader(f, 0, info.Size()))
}

func exactHexDigest(s string) bool {
	if len(s) != 2*sha256.Size || s != strings.ToLower(s) {
		return false
	}
	_, err := hex.DecodeString(s)
	return err == nil
}

func verifyExactBinary(f *os.File, running, expected string) error {
	mode, err := unix.FcntlInt(f.Fd(), unix.F_GETFL, 0)
	if err != nil || mode&unix.O_ACCMODE != unix.O_RDONLY {
		return errors.New("exact verifier descriptor is not read-only")
	}
	stat, err := f.Stat()
	if err != nil || !stat.Mode().IsRegular() || stat.Mode()&0o111 == 0 ||
		stat.Size() <= 0 || stat.Size() > 256<<20 {
		return errors.New("exact verifier descriptor is not a bounded executable")
	}
	runtime, err := os.Stat(running)
	if err != nil || !os.SameFile(stat, runtime) {
		return errors.New("running verifier is not the freshly admitted executable")
	}
	hash := sha256.New()
	n, err := io.Copy(hash, io.NewSectionReader(f, 0, stat.Size()))
	if err != nil || n != stat.Size() || hex.EncodeToString(hash.Sum(nil)) != expected {
		return errors.New("running verifier bytes differ from the admitted executable")
	}
	return nil
}

func exactMonotonicNS() (int64, error) {
	var now unix.Timespec
	err := unix.ClockGettime(unix.CLOCK_MONOTONIC, &now)
	return now.Nano(), err
}

func exactFDPath(f *os.File) string {
	return "/proc/self/fd/" + strconv.FormatUint(uint64(f.Fd()), 10)
}

func exactCgroupDescriptor(f *os.File) (string, error) {
	var fs unix.Statfs_t
	if err := unix.Fstatfs(int(f.Fd()), &fs); err != nil || fs.Type != unix.CGROUP2_SUPER_MAGIC {
		return "", errors.New("exact bootstrap descriptor is not on cgroup v2")
	}
	info, err := f.Stat()
	if err != nil || !info.IsDir() {
		return "", errors.New("exact bootstrap descriptor is not a cgroup directory")
	}
	target, err := os.Readlink(exactFDPath(f))
	if err != nil || filepath.Clean(target) != target ||
		!strings.HasPrefix(target, exactCgroupRoot+"/") {
		return "", errors.New("exact bootstrap cgroup has no live identity")
	}
	resolved, err := os.Stat(target)
	if err != nil || !os.SameFile(info, resolved) {
		return "", errors.New("exact bootstrap cgroup does not match its live identity")
	}
	return target, nil
}

func checkExactBootstrapInode(f *os.File, expected uint64) error {
	var stat unix.Stat_t
	if err := unix.Fstat(int(f.Fd()), &stat); err != nil {
		return err
	}
	if expected == 0 || expected != stat.Ino {
		return errors.New("exact bootstrap control descriptor does not match sealed cgroup identity")
	}
	return nil
}

func exactOwnedBootstrapScope(f *os.File) (string, error) {
	scope, err := exactCgroupDescriptor(f)
	if err != nil {
		return "", err
	}
	uid := strconv.Itoa(os.Geteuid())
	parent := filepath.Join(exactCgroupRoot, "user.slice", "user-"+uid+".slice",
		"user@"+uid+".service", "app.slice")
	if filepath.Dir(scope) != parent || !exactBootstrapUnit.MatchString(filepath.Base(scope)) {
		return "", errors.New("exact bootstrap cgroup is not an owned transient user scope")
	}
	return scope, nil
}

func exactBootstrapHierarchy(l ExactBootstrapLease, scope string) (string, string, error) {
	payload, err := exactCgroupDescriptor(l.Payload)
	if err != nil {
		return "", "", err
	}
	leaf, err := exactCgroupDescriptor(l.Leaf)
	if err != nil {
		return "", "", err
	}
	if payload != filepath.Join(scope, "payload") || filepath.Dir(leaf) != payload ||
		!exactBootstrapLeaf.MatchString(filepath.Base(leaf)) {
		return "", "", errors.New("exact bootstrap hierarchy does not match the owned scope")
	}
	for _, fd := range []*os.File{l.Scope, l.Payload} {
		group := exactFDPath(fd)
		procs, err := readControl(group, "cgroup.procs")
		if err != nil || procs != "" {
			return "", "", errors.New("exact bootstrap has tasks outside its work leaf")
		}
		controllers, err := readControl(group, "cgroup.subtree_control")
		if err != nil || controllers != "cpuset cpu memory" {
			return "", "", errors.New("exact bootstrap scope lacks the exact delegated controls")
		}
	}
	if err := exactCgroupChildren(exactFDPath(l.Scope), "anchor", "payload"); err != nil {
		return "", "", err
	}
	if err := exactCgroupChildren(exactFDPath(l.Payload), filepath.Base(leaf)); err != nil {
		return "", "", err
	}
	anchor := filepath.Join(exactFDPath(l.Scope), "anchor")
	anchorProcs, err := readControl(anchor, "cgroup.procs")
	id, parse := strconv.Atoi(anchorProcs)
	if err != nil || parse != nil || id <= 1 || id == os.Getpid() || id == os.Getppid() {
		return "", "", errors.New("exact bootstrap lacks its dedicated live scope anchor")
	}
	if err := exactCgroupChildren(anchor); err != nil {
		return "", "", err
	}
	group, err := os.ReadFile("/proc/self/cgroup")
	if err != nil {
		return "", "", err
	}
	own := strings.TrimSpace(string(group))
	base := "0::" + scope[len(exactCgroupRoot):]
	if !strings.HasPrefix(own, "0::/") || strings.Contains(own, "\n") ||
		own == base || strings.HasPrefix(own, base+"/") {
		return "", "", errors.New("exact verifier is not outside its workload scope")
	}
	if err := exactCgroupChildren(exactFDPath(l.Leaf)); err != nil {
		return "", "", err
	}
	return payload, leaf, nil
}

func exactCgroupChildren(dir string, names ...string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	expected := make(map[string]bool, len(names))
	for _, name := range names {
		expected[name] = true
	}
	for _, entry := range entries {
		if entry.IsDir() {
			if !expected[entry.Name()] {
				return fmt.Errorf("unplanned exact cgroup child %q", entry.Name())
			}
			delete(expected, entry.Name())
		}
	}
	if len(expected) != 0 {
		return errors.New("required exact cgroup children are missing")
	}
	return nil
}

func releaseExactBootstrap(conn net.Conn, scope string, original os.FileInfo) error {
	_ = conn.Close()
	ctx, cancel := context.WithTimeout(context.Background(), exactCleanupTimeout)
	defer cancel()
	tick := time.NewTicker(10 * time.Millisecond)
	defer tick.Stop()
	keeperGrace := time.After(500 * time.Millisecond)
	for {
		info, err := os.Stat(scope)
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		if err != nil || !os.SameFile(info, original) {
			return errors.Join(ErrScopeUncertain, errors.New("adopted exact scope identity changed"), err)
		}
		select {
		case <-ctx.Done():
			return errors.Join(ErrScopeUncertain, ctx.Err())
		case <-keeperGrace:
			stop := exec.CommandContext(ctx, "/usr/bin/systemctl", "--user", "stop", filepath.Base(scope))
			_ = stop.Run()
		case <-tick.C:
		}
	}
}
