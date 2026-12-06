//go:build !linux

package surfacehost

import (
	"errors"
	"net"
)

var errUnixIPCUnsupported = errors.New("authenticated Surface host IPC requires Linux")

func validateUnixSocketDir(string) error                      { return errUnixIPCUnsupported }
func authenticateUnixPeer(*net.UnixConn, uint32) (int, error) { return 0, errUnixIPCUnsupported }
func readUnixRecord(*net.UnixConn, []byte) error              { return errUnixIPCUnsupported }
