package buildapi

import (
	"fmt"
	"strings"
)

func (opt BuildOptions) HasNativeLinkInputs() bool {
	return len(opt.Libraries)+len(opt.LibraryPaths)+len(opt.NativeLinkObjects) != 0 ||
		opt.LinkerScript != "" || opt.NoStdlib
}

func (opt BuildOptions) UsesSystemLinker() bool {
	return opt.Linker != "internal" && (opt.Linker != "" || opt.HasNativeLinkInputs())
}

func (opt BuildOptions) ValidateNativeLinkOptions() error {
	switch opt.Linker {
	case "", "internal", "cc", "ld", "lld":
	default:
		return fmt.Errorf("unsupported linker %q; expected internal, lld, ld, or cc", opt.Linker)
	}
	if opt.Linker == "internal" && opt.HasNativeLinkInputs() {
		return fmt.Errorf("native link inputs require a system linker")
	}
	if (opt.Linker != "" || opt.HasNativeLinkInputs()) && opt.Emit != EmitExe &&
		opt.Emit != EmitSharedLib && opt.Emit != EmitBinary {
		return fmt.Errorf("linker options require --emit exe, --emit sharedlib, or --emit bin")
	}
	if opt.Emit == EmitSharedLib && opt.Linker == "internal" {
		return fmt.Errorf("shared libraries require a system linker")
	}
	for _, name := range opt.Libraries {
		if !validLibraryName(name) {
			return fmt.Errorf("invalid library name %q", name)
		}
	}
	for _, paths := range [][]string{opt.LibraryPaths, opt.NativeLinkObjects} {
		for _, name := range paths {
			if strings.TrimSpace(name) == "" || strings.ContainsAny(name, "\x00\r\n") {
				return fmt.Errorf("invalid native link path %q", name)
			}
		}
	}
	if strings.ContainsAny(opt.LinkerScript, "\x00\r\n") {
		return fmt.Errorf("invalid linker script path")
	}
	return nil
}

func validLibraryName(name string) bool {
	if name == "" || name[0] == '-' || name[0] == '.' {
		return false
	}
	for _, c := range name {
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9':
		case c == '_' || c == '-' || c == '+' || c == '.':
		default:
			return false
		}
	}
	return true
}
