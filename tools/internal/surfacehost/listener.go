package surfacehost

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
)

func ListenAndServeUnix(ctx context.Context, socketPath string, backend Backend) error {
	socketPath = strings.TrimSpace(socketPath)
	if socketPath == "" {
		return fmt.Errorf("surface host socket path is required")
	}
	if !filepath.IsAbs(socketPath) {
		return fmt.Errorf("surface host socket path must be absolute: %s", socketPath)
	}
	socketDir := filepath.Dir(socketPath)
	if err := os.MkdirAll(socketDir, 0o700); err != nil {
		return err
	}
	if err := validateUnixSocketDir(socketDir); err != nil {
		return err
	}
	addr := net.UnixAddr{Name: socketPath, Net: "unixpacket"}
	listener, err := net.ListenUnix(addr.Net, &addr)
	if err != nil {
		return fmt.Errorf("listen on Surface host socket %s: %w", socketPath, err)
	}
	defer listener.Close()
	if err := os.Chmod(socketPath, 0o600); err != nil {
		return err
	}
	stop := context.AfterFunc(ctx, func() { _ = listener.Close() })
	defer stop()

	uid := uint32(os.Geteuid())
	for {
		conn, err := listener.AcceptUnix()
		if err != nil {
			if ctx.Err() != nil && errors.Is(err, net.ErrClosed) {
				return nil
			}
			return err
		}
		pid, err := authenticateUnixPeer(conn, uid)
		if err != nil {
			_ = conn.Close()
			continue
		}
		if recorder, ok := backend.(AppPIDRecorder); ok {
			recorder.RecordAppPID(pid)
		}
		stopConn := context.AfterFunc(ctx, func() { _ = conn.Close() })
		// A malformed record ends the session. The listener can still accept a new client.
		_ = ServeConn(ctx, conn, backend)
		stopConn()
		_ = conn.Close()
	}
}

func NewBackend(name string) (Backend, error) {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "wayland":
		return NewWaylandBackend()
	default:
		return nil, fmt.Errorf("unsupported Surface host backend %q", name)
	}
}
