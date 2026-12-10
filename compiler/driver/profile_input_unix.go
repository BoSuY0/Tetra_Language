//go:build unix

package driver

import (
	"os"
	"syscall"
)

func openProfileInput(path string) (*os.File, error) {
	// A path swap must not cause a blocking open on a FIFO or follow a symlink.
	return os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
}
