package elf

import (
	"fmt"
	"os"
)

// WriteLinuxX64LifecycleWithDebug writes the exact ordinary lifecycle image
// and a separate file for GDB. Debug metadata cannot change a loaded byte.
func WriteLinuxX64LifecycleWithDebug(path string, img *Image, symbols *DebugInfo) error {
	if img == nil || !img.LifecycleV1 || img.ActorTaskNOBITSV2 != nil ||
		img.Debug != nil || symbols == nil || len(symbols.Functions) == 0 {
		return fmt.Errorf("expected a fixed lifecycle image and separate debug metadata")
	}
	raw, err := renderELF64LinuxX64StaticV3(img)
	if err != nil {
		return err
	}
	layout := LinuxX64LayoutV8(len(img.Code), len(img.RData), len(img.Data), true,
		NOBITSRequest{Size: img.BSSSize, Align: img.BSSAlign})
	sidecar := *img
	sidecar.Debug = symbols
	// appendELFDebug updates the section table fields in its input header.
	// Give it separate storage so the executable keeps its original header.
	debug, err := appendELFDebug(append([]byte(nil), raw...), &sidecar, LinuxX64BaseVaddr,
		layout.CodeOffset, layout.RDataOffset, layout.DataOffset, layout.BSSOffset, nil, 0, 0)
	if err != nil {
		return err
	}
	if err := os.WriteFile(path+".debug", debug, 0o644); err != nil {
		return err
	}
	return writeExecutableFile(path, raw)
}
