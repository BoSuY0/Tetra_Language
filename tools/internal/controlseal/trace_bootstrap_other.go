//go:build !linux || !amd64

package controlseal

// BootstrapProtectedTraceEndpointsV8 fails closed outside the frozen Linux
// x86-64 execution profile.
func BootstrapProtectedTraceEndpointsV8(
	ProtectedTraceBootstrapInputV8,
) (ProtectedTraceBootstrapResultV8, error) {
	return ProtectedTraceBootstrapResultV8{},
		failure("CSE3001", "protected trace bootstrap requires Linux x86-64")
}

func BootstrapProtectedTraceEndpointsV9(
	ProtectedTraceBootstrapInputV9,
) (ProtectedTraceBootstrapResultV9, error) {
	return ProtectedTraceBootstrapResultV9{},
		failure("CSE3001", "C9 protected trace bootstrap requires Linux x86-64")
}

func BootstrapProtectedTraceEndpointsV10(
	ProtectedTraceBootstrapInputV10,
) (ProtectedTraceBootstrapResultV10, error) {
	return ProtectedTraceBootstrapResultV10{},
		failure("CSE3001", "C10 protected trace bootstrap requires Linux x86-64")
}

func BootstrapProtectedTraceEndpointsV11(
	ProtectedTraceBootstrapInputV11,
) (ProtectedTraceBootstrapResultV11, error) {
	return ProtectedTraceBootstrapResultV11{},
		failure("CSE3001", "C11 protected trace bootstrap requires Linux x86-64")
}

func BootstrapProtectedTraceEndpointsV14(
	ProtectedTraceBootstrapInputV14,
) (ProtectedTraceBootstrapResultV14, error) {
	return ProtectedTraceBootstrapResultV14{},
		failure("CSE3001", "C14 protected trace bootstrap requires Linux x86-64")
}

func BootstrapProtectedTraceEndpointsV15(
	ProtectedTraceBootstrapInputV15,
) (ProtectedTraceBootstrapResultV15, error) {
	return ProtectedTraceBootstrapResultV15{},
		failure("CSE3001", "C15 protected trace bootstrap requires Linux x86-64")
}
