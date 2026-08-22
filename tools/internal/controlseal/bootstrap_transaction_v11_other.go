//go:build !linux || !amd64

package controlseal

func RunBootstrapCapabilityTransactionV11(
	BootstrapCapabilityTransactionInputV11,
) (BootstrapCapabilityTransactionResultV11, error) {
	return BootstrapCapabilityTransactionResultV11{}, failure(
		"CSE3002",
		"C11 bootstrap capability transaction requires linux-x64",
	)
}
