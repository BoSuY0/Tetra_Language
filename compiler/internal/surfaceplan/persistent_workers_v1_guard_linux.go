//go:build linux

package surfaceplan

import (
	"fmt"
	"math"
	"os"
	"syscall"
)

type surfaceGuardedLaneArenaV1 struct {
	raw    []byte
	usable []byte
}

func newSurfaceGuardedLaneArenaV1(usableBytes uint64) (surfaceGuardedLaneArenaV1, error) {
	if os.Getpagesize() != int(SurfacePageBytesV1) || usableBytes == 0 ||
		usableBytes%SurfacePageBytesV1 != 0 ||
		usableBytes > uint64(math.MaxInt)-2*SurfacePageBytesV1 {
		return surfaceGuardedLaneArenaV1{}, fmt.Errorf(
			"SURFACEWORKER1001 invalid page-rounded lane mapping",
		)
	}
	total := int(usableBytes + 2*SurfacePageBytesV1)
	raw, err := syscall.Mmap(
		-1,
		0,
		total,
		syscall.PROT_NONE,
		syscall.MAP_PRIVATE|syscall.MAP_ANON,
	)
	if err != nil {
		return surfaceGuardedLaneArenaV1{}, fmt.Errorf(
			"SURFACEWORKER1002 guard mapping: %w",
			err,
		)
	}
	start := int(SurfacePageBytesV1)
	end := start + int(usableBytes)
	if err := syscall.Mprotect(raw[start:end], syscall.PROT_READ|syscall.PROT_WRITE); err != nil {
		_ = syscall.Munmap(raw)
		return surfaceGuardedLaneArenaV1{}, fmt.Errorf(
			"SURFACEWORKER1003 usable mapping protection: %w",
			err,
		)
	}
	return surfaceGuardedLaneArenaV1{raw: raw, usable: raw[start:end:end]}, nil
}

func (arena *surfaceGuardedLaneArenaV1) closeV1() error {
	if arena == nil || len(arena.raw) == 0 {
		return fmt.Errorf("SURFACEWORKER1004 missing guarded lane mapping")
	}
	scrubSurfaceBytesV1(arena.usable)
	if err := syscall.Munmap(arena.raw); err != nil {
		return fmt.Errorf("SURFACEWORKER1005 unmap guarded lane: %w", err)
	}
	arena.raw = nil
	arena.usable = nil
	return nil
}
