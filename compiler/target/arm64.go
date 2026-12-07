package target

func arm64Target(triple string) Target {
	t := Target{
		Triple:                   triple,
		Status:                   StatusSupported,
		OS:                       OSLinux,
		Arch:                     ArchARM64,
		ABI:                      ABIAAPCS64,
		DataModel:                DataModelLP64,
		Format:                   FormatELF,
		RunMode:                  RunModeHostNative,
		PointerWidthBits:         64,
		RegisterWidthBits:        64,
		NativeIntWidthBits:       64,
		Endian:                   EndianLittle,
		StackAlignmentBytes:      16,
		SyscallInstruction:       "svc",
		SyscallNumbering:         "linux-aarch64",
		SyscallArgRegisters:      []string{"x0", "x1", "x2", "x3", "x4", "x5"},
		SyscallErrorRange:        "-4095..-1",
		RuntimeStatus:            "console",
		StdlibStatus:             "portable scalar modules",
		MemoryBuild:              "yes",
		MemoryLower:              "yes",
		MemoryRun:                "host-required",
		MemoryRawDiagnostics:     "partial",
		MemoryAlignmentSemantics: "AAPCS64",
		MemoryRegionLowering:     "none",
		MemoryClaimLevel:         "build_lower_only unless run",
		SupportsReleaseOptimize:  true,
	}
	if triple == "macos-arm64" {
		t.OS, t.Format, t.CollectImports = OSMacOS, FormatMachO, true
		t.SyscallInstruction, t.SyscallNumbering, t.SyscallErrorRange = "", "", ""
		t.SyscallArgRegisters = nil
	}
	return t
}
