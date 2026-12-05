package runtimeabi

// LinuxProcessArguments is a private x64 startup record. The kernel or CRT
// owns the vectors and strings. Tetra saves their addresses for process use.
const (
	LinuxProcessArgumentsSymbol = "__tetra_process_arguments"
	LinuxProcessArgcOffset      = 0
	LinuxProcessArgvOffset      = 8
	LinuxProcessEnvpOffset      = 16
	LinuxProcessArgumentsBytes  = 24
)
