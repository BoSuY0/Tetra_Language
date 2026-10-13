package elf

import (
	"bytes"
	"fmt"
	"sync"
)

// FrozenLinuxX64V3 owns the exact static ELF bytes that a strict linker path
// inspected. Its copies are diagnostic only; WriteV3 writes the private bytes.
// This type does not establish source, patch, or runtime authority.
type FrozenLinuxX64V3 struct {
	mu      sync.Mutex
	bytes   []byte
	written bool
}

// FreezeLinuxX64V3 renders once. A strict path must first verify source and
// final-link provenance, then inspect this exact rendering before WriteV3.
func FreezeLinuxX64V3(img *Image) (*FrozenLinuxX64V3, error) {
	if img == nil || len(img.Code) == 0 || img.EntryOffset >= uint64(len(img.Code)) {
		return nil, fmt.Errorf("frozen ELF entry is outside Code")
	}
	if len(img.DynamicImports) != 0 || len(img.DynamicCallRelocs) != 0 {
		return nil, fmt.Errorf("frozen ELF has dynamic imports")
	}
	raw, err := renderELF64LinuxX64StaticV3(img)
	if err != nil {
		return nil, err
	}
	return &FrozenLinuxX64V3{bytes: raw}, nil
}

// BytesCopyV3 returns a copy for read-only inspection. Changing it cannot
// change the bytes subsequently written by WriteV3.
func (f *FrozenLinuxX64V3) BytesCopyV3() []byte {
	if f == nil {
		return nil
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return bytes.Clone(f.bytes)
}

// WriteV3 writes the one inspected rendering at most once.
func (f *FrozenLinuxX64V3) WriteV3(path string) error {
	if f == nil {
		return fmt.Errorf("frozen ELF is absent")
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.written || len(f.bytes) == 0 {
		return fmt.Errorf("frozen ELF was already written")
	}
	if err := writeExecutableFile(path, f.bytes); err != nil {
		return err
	}
	f.written = true
	return nil
}
