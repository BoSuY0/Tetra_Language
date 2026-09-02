//go:build !linux || !amd64

package controlseal

func RunBootstrapCapabilityTransactionV15(
	BootstrapCapabilityTransactionInputV15,
) (BootstrapCapabilityTransactionResultV15, error) {
	return BootstrapCapabilityTransactionResultV15{}, failure(
		"CSE3002",
		"C15 bootstrap capability transaction requires linux-x64",
	)
}
