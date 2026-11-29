//go:build linux

package main

import (
	"fmt"
	"os"
	"syscall"
	"unsafe"
)

func verifySealedImage(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("original image unavailable: %w", err)
	}
	defer f.Close()
	const btrfsGetFlags = 0x80089419
	const btrfsReadOnly = 1 << 1
	var flags uint64
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, f.Fd(), btrfsGetFlags,
		uintptr(unsafe.Pointer(&flags)))
	if errno != 0 || flags&btrfsReadOnly == 0 {
		return fmt.Errorf("original image is not a sealed Btrfs subvolume")
	}
	return nil
}

func verifyNestedImage(path string, info os.FileInfo) error {
	if stat, ok := info.Sys().(*syscall.Stat_t); ok && stat.Ino == 256 {
		return verifySealedImage(path)
	}
	return nil
}
