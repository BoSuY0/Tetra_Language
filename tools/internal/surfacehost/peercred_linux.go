//go:build linux

package surfacehost

import (
	"fmt"
	"io"
	"net"
	"os"
	"syscall"
)

func validateUnixSocketDir(dir string) error {
	info, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || !info.IsDir() || stat.Uid != uint32(os.Geteuid()) || info.Mode().Perm()&0o022 != 0 {
		return fmt.Errorf("Surface host socket directory must be owned by the host user: %s", dir)
	}
	return nil
}

func authenticateUnixPeer(conn *net.UnixConn, uid uint32) (int, error) {
	raw, err := conn.SyscallConn()
	if err != nil {
		return 0, err
	}
	var cred *syscall.Ucred
	var credErr error
	if err := raw.Control(func(fd uintptr) {
		cred, credErr = syscall.GetsockoptUcred(int(fd), syscall.SOL_SOCKET, syscall.SO_PEERCRED)
	}); err != nil {
		return 0, err
	}
	if credErr != nil {
		return 0, credErr
	}
	if cred == nil || cred.Pid <= 0 || cred.Uid != uid {
		return 0, fmt.Errorf("Surface host IPC peer credentials do not match the host user")
	}
	return int(cred.Pid), nil
}

func readUnixRecord(conn *net.UnixConn, data []byte) error {
	// A nil ancillary buffer prevents the receiver from obtaining any file descriptors.
	n, _, flags, _, err := conn.ReadMsgUnix(data, nil)
	if err != nil {
		return err
	}
	if flags&(syscall.MSG_TRUNC|syscall.MSG_CTRUNC) != 0 {
		return ErrInvalidRecord
	}
	if n == 0 {
		return io.EOF
	}
	if n != len(data) {
		return ErrInvalidRecord
	}
	return nil
}
