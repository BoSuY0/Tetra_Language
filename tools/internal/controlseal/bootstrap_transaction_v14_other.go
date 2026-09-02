//go:build !linux || !amd64

package controlseal

func RunBootstrapCapabilityTransactionV14(
	BootstrapCapabilityTransactionInputV14,
) (BootstrapCapabilityTransactionResultV14, error) {
	return BootstrapCapabilityTransactionResultV14{}, failure(
		"CSE3002",
		"C14 bootstrap capability transaction requires linux-x64",
	)
}
